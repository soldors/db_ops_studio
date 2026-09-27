// PostgreSQL 侧的对象树与方言辅助。放在独立文件里是为了让 view.go 的
// 三方言主干保持可读：这里的查询只被 loadNodeChildrenData 的一个分支调用。
package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// quotePostgresIdentifier 一律加双引号：PG 只有加引号才保留大小写，
// 而库名/模式名里带大写是常态，不加引号会被服务端折叠成小写后找不到对象。
func quotePostgresIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

// postgresRegClass 把 schema + 对象名拼成 regclass 接受的带引号限定名。
func postgresRegClass(schema, object string) string {
	if strings.TrimSpace(schema) == "" {
		return quotePostgresIdentifier(object)
	}
	return quotePostgresIdentifier(schema) + "." + quotePostgresIdentifier(object)
}

// postgresSearchPathSQL 把这条连接的非限定名解析到指定 Schema。
// 这是 PG 版的「切换当前库」：PG 连接即定库，SET 换不了库，只能换 Schema。
func postgresSearchPathSQL(schema string) string {
	return "SET search_path TO " + quotePostgresIdentifier(schema) + ";"
}

// postgresNodeSchema 返回节点所属 Schema。对象树把 Schema 同时写进 Payload
// （和 Oracle 一致），所以两者都要看：老页签里可能只剩 Payload。
//
// database 节点必须直接返回空串：它的 Payload 就是库名，而库名一旦顺着退路漏进
// search_path，PG 不会报错、只会让非限定名全部解析不到（§6.14.1 ③）。
// 这一档是「退路永远读不出库名」的最后一道闸，不能靠调用方自觉。
func postgresNodeSchema(node *SchemaNode) string {
	if node == nil {
		return ""
	}
	if node.NodeType == "database" {
		return ""
	}
	if node.Schema != "" {
		return node.Schema
	}
	return node.Payload
}

// isPostgresSystemSchema 是「哪些 Schema 不进对象树」的唯一口径：PG 保留的是
// **字面**前缀 `pg_`（服务端直接拒绝普通用户建这种名字），不是 `pg` 加任意字符。
// 目录查询必须写出与这里等价的条件——见 loadPostgresSchemaList 里 LIKE 通配那一段。
func isPostgresSystemSchema(name string) bool {
	return name == "information_schema" || strings.HasPrefix(name, "pg_")
}

// postgresNodeDatabase 返回节点所属的数据库名。补上 database 层之前建的树、
// 以及连接根节点都是空串，调用方要按「未知归属」处理。
func postgresNodeDatabase(node *SchemaNode) string {
	if node == nil {
		return ""
	}
	return strings.TrimSpace(node.Database)
}

// loadPostgresDatabaseList 列出这条服务器上「当前账号连得进去」的数据库。
//
// 三条过滤条件只写在 SQL 里，Go 侧刻意不建第二份谓词：§6.12 那次 `LIKE 'pg_%'`
// 的根因就是同一件事有两份实现而只有其中一份被验过。
//   - NOT datistemplate：排 template0/template1，它们不该被拿来建业务对象。
//   - datallowconn：列出来却连不进去的库就是一个「点开永远空」的节点，
//     正是这一层要消灭的症状，不能自己再造一个。
//   - has_database_privilege(datname, 'CONNECT')：非超管只看得见进得去的库。
//     这一条同时是连接串侧的诚实口径——能列出就等于能拨通。
func loadPostgresDatabaseList(ctx context.Context, db *sql.DB, root *SchemaNode) error {
	rows, err := db.QueryContext(ctx, `SELECT datname
FROM pg_database
WHERE NOT datistemplate AND datallowconn AND has_database_privilege(datname, 'CONNECT')
ORDER BY datname`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		root.Children = append(root.Children, &SchemaNode{
			Name: name, Kind: SchemaFolder, Loaded: false, NodeType: "database", Payload: name,
			Database: name,
		})
	}
	root.Count = len(root.Children)
	return rows.Err()
}

// loadPostgresSchemaList 只列 node 所属那个库的 Schema（PG 的目录视图是每库一份的）。
//
// 每个 schema 节点都要把所属库写进 Database：表/视图/函数在它下面再展开时靠
// categoryNodes 逐层继承，右键动作与补全才知道该往哪个库拨号（见 §6.14.1 ②）。
// Payload 仍留 Schema 名而不是库名——这一点与 MSSQL 的 loadMSSQLSchemas 相反，
// 因为 postgresNodeSchema 的退路读的就是 Payload，让它有机会读出库名等于给
// search_path 开了个能塞进库名的口子。
//
// 前缀过滤写成 `LIKE 'pg!_%' ESCAPE '!'` 而不是 `LIKE 'pg_%'`：LIKE 里的 `_` 是
// 「任意单字符」通配，后者连 `pgx` 这类**合法的用户 Schema** 一起排掉（`pg_%` 匹配
// p、g、任意字符、剩下任意）。树里静默少一个节点、不报错也没有日志，正是最难查的
// 那一类降级。这里不能改用 `left(nspname, 3)`——那是 PG 10 才有的函数，而 schema
// 与表/视图这一档查询要在更老的服务器上跑得通（`ESCAPE` 是 SQL 标准，各家都认）。
func loadPostgresSchemaList(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	rows, err := db.QueryContext(ctx, `SELECT nspname
FROM pg_namespace
WHERE nspname <> 'information_schema' AND nspname NOT LIKE 'pg!_%' ESCAPE '!'
ORDER BY nspname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 16)
	database := postgresNodeDatabase(node)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaFolder, Loaded: false, NodeType: "schema",
			Payload: name, Database: database, Schema: name,
		})
	}
	return children, rows.Err()
}

// postgresRelationKinds 是「表」与「视图」各自包含的 relkind。
// r 普通表、p 分区主表、f 外部表；v 视图、m 物化视图。
var (
	postgresRelationKindsTable = []string{"'r'", "'p'", "'f'"}
	postgresRelationKindsView  = []string{"'v'", "'m'"}
)

func loadPostgresTables(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	return loadPostgresRelations(ctx, db, node, postgresRelationKindsTable, SchemaTable, "table")
}

func loadPostgresViews(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	return loadPostgresRelations(ctx, db, node, postgresRelationKindsView, SchemaView, "view")
}

func loadPostgresRelations(ctx context.Context, db *sql.DB, node *SchemaNode, relKinds []string,
	kind SchemaKind, nodeType string) ([]*SchemaNode, error) {
	query := fmt.Sprintf(`SELECT c.relname
FROM pg_class c
INNER JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relkind IN (%s)
ORDER BY c.relname`, strings.Join(relKinds, ", "))
	rows, err := db.QueryContext(ctx, query, postgresNodeSchema(node))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 64)
	schema := postgresNodeSchema(node)
	database := postgresNodeDatabase(node)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: kind, Payload: schema, Schema: schema, NodeType: nodeType,
			Database: database,
		})
	}
	return children, rows.Err()
}

// loadPostgresRoutines 列函数（f/a/w）或存储过程（p），并保留
// oid、签名与 prokind，避免同名重载在树里合并后无法稳定查看源码。
// prokind 需要 PG 11+；更早的版本没有存储过程这一档。
func loadPostgresRoutines(ctx context.Context, db *sql.DB, node *SchemaNode, procedures bool) ([]*SchemaNode, error) {
	prokind := `p.prokind IN ('f','a','w')`
	kind := SchemaFunction
	nodeType := "function"
	if procedures {
		prokind = `p.prokind = 'p'`
		kind = SchemaProcedure
		nodeType = "procedure"
	}
	query := fmt.Sprintf(`SELECT p.oid, p.proname, pg_get_function_identity_arguments(p.oid), p.prokind
FROM pg_proc p
INNER JOIN pg_namespace n ON n.oid = p.pronamespace
WHERE n.nspname = $1 AND %s
ORDER BY p.proname, p.oid`, prokind)
	rows, err := db.QueryContext(ctx, query, postgresNodeSchema(node))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 32)
	schema := postgresNodeSchema(node)
	database := postgresNodeDatabase(node)
	for rows.Next() {
		var (
			oid       int64
			name      string
			signature string
			routine   string
		)
		if err := rows.Scan(&oid, &name, &signature, &routine); err != nil {
			return nil, err
		}
		displayName := name
		if strings.TrimSpace(signature) != "" {
			displayName = name + "(" + signature + ")"
		}
		children = append(children, &SchemaNode{
			Name: displayName, Kind: kind, Payload: schema, Schema: schema, NodeType: nodeType,
			Database: database, ObjectID: uint64(oid), RoutineName: name,
			RoutineSignature: signature, RoutineKind: routine,
		})
	}
	return children, rows.Err()
}

func loadPostgresFunctions(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	return loadPostgresRoutines(ctx, db, node, false)
}

func loadPostgresProcedures(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	return loadPostgresRoutines(ctx, db, node, true)
}

// loadPostgresCompletionColumns 取 schema 下全部表的列名，供 SQL 自动补全用。
// 走 information_schema 而不是 pg_attribute：后者要把 attinhcount/表类型过滤
// 抄一遍才能排掉系统列，而补全对性能不敏感。
func loadPostgresCompletionColumns(ctx context.Context, db *sql.DB, schema string) (*sql.Rows, error) {
	return db.QueryContext(ctx, `SELECT TABLE_NAME, COLUMN_NAME
FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA = $1
ORDER BY TABLE_NAME, ORDINAL_POSITION`, schema)
}

// postgresSourceSQL 生成「查看源码」实际发出去的那条查询，由 loadSchemaSource 调用。
// 表没有可用的 DDL 函数（pg_get_create_table 是 PG 16 才有），返回空串让调用方报错，
// 而不是悄悄发一条 MSSQL 的 OBJECT_DEFINITION。
func postgresSourceSQL(node *SchemaNode) string {
	if node == nil {
		return ""
	}
	schema := postgresNodeSchema(node)
	_, object := schemaObjectParts(node)
	if object == "" {
		object = firstNonEmptyString(node.RoutineName, node.Name)
	}
	switch node.Kind {
	case SchemaView:
		return "SELECT pg_get_viewdef('" + escapeSQLString(postgresRegClass(schema, object)) + "'::regclass, true);"
	case SchemaFunction, SchemaProcedure:
		if node.ObjectID > 0 {
			return fmt.Sprintf("SELECT pg_get_functiondef(%d::oid);", node.ObjectID)
		}
		// 兼容旧缓存节点：没有 oid 时按名称和签名筛选，并保留稳定
		// 的 oid 次序，避免同名重载由执行计划随机选择。
		signature := ""
		if strings.TrimSpace(node.RoutineSignature) != "" {
			signature = " AND pg_get_function_identity_arguments(p.oid) = '" +
				escapeSQLString(node.RoutineSignature) + "'"
		}
		return "SELECT pg_get_functiondef(p.oid) FROM pg_proc p INNER JOIN pg_namespace n ON n.oid = p.pronamespace" +
			" WHERE n.nspname = '" + escapeSQLString(schema) + "' AND p.proname = '" + escapeSQLString(object) + "'" +
			signature +
			" ORDER BY p.oid LIMIT 1;"
	}
	return ""
}
