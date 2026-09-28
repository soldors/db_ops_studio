package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"db_ops_studio/internal/config"
)

// §6.21 二期 B 档第一批：触发器与序列（§6.21.15 ①「B 档「新分类 + 新查询」」）。
//
// 四个分类扩展成六个：`categoryNodes` 里多出「触发器」「序列」。**MySQL 不画「序列」**——
// 该引擎没有原生序列对象（§6.21.18「明确不做」那一条：界面明写不支持，也不画空目录）。
//
// 各家的"分流"口径（§6.21.4 点过名的两处，都在这里落地）：
//   - MSSQL：`sys.triggers.parent_class = 1` 才是**表触发器**；`parent_class = 0` 是数据库／
//     服务器级 DDL 触发器，它们不属于任何 Schema，列在某个 Schema 下会重复出现在每个
//     Schema 里 ⇒ 不列（不是漏，是归属不成立）。
//   - Oracle：`ALL_TRIGGERS` 里 `TABLE_NAME` 为空的是 模式级／包体级触发器；它们**确实属于
//     这个模式**，所以照列，但行右端标一个「非表」徽标——不标的话用户会以为它挂在某张表上。
//   - PG：`NOT tgisinternal` 排掉外键等内部触发器（那是约束的实现细节，不是用户建的触发器）。
//
// 身份键照 §6.21.2 那张可得性表：MSSQL `object_id`、PG `oid` 真填；**Oracle 不给数值身份**
// （object_id 重建即变，要用得再去 ALL_OBJECTS 捞一条，本批不捞）；**MySQL 给不出**（0）。
// 本文件把四家的装载器放在一处（而不是像表下子层那样按方言分文件）：它们是同一批
// 计划里的两条目录，合在一起才看得出"四家各自怎么分流"。

// loadMSSQLTriggersPage 列一个 schema 下的表触发器。
func loadMSSQLTriggersPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 32)
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	query := fmt.Sprintf(`SELECT s.name + '.' + t.name, t.object_id
FROM %s.sys.triggers t
INNER JOIN %s.sys.schemas s ON s.schema_id = t.schema_id
WHERE t.parent_class = 1`, quoted, quoted)
	args := make([]interface{}, 0, 4)
	if node.Schema != "" {
		query += ` AND s.name = @p1`
		args = append(args, node.Schema)
	}
	query += ` ORDER BY t.name`
	clause, pageArgs := pageClause(config.ProfileMSSQL, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			name     string
			objectID int64
		)
		if err := rows.Scan(&name, &objectID); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaTrigger, NodeType: "trigger", ObjectID: uint64(objectID),
			Payload: node.Payload, Database: node.DatabaseOrPayload(), Schema: node.Schema,
		})
	}
	return children, rows.Err()
}

// loadMSSQLSequencesPage 列一个 schema 下的序列。
func loadMSSQLSequencesPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 32)
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	query := fmt.Sprintf(`SELECT s.name + '.' + q.name, q.object_id
FROM %s.sys.sequences q
INNER JOIN %s.sys.schemas s ON s.schema_id = q.schema_id`, quoted, quoted)
	args := make([]interface{}, 0, 4)
	if node.Schema != "" {
		query += ` WHERE s.name = @p1`
		args = append(args, node.Schema)
	}
	query += ` ORDER BY q.name`
	clause, pageArgs := pageClause(config.ProfileMSSQL, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			name     string
			objectID int64
		)
		if err := rows.Scan(&name, &objectID); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaSequence, NodeType: "sequence", ObjectID: uint64(objectID),
			Payload: node.Payload, Database: node.DatabaseOrPayload(), Schema: node.Schema,
		})
	}
	return children, rows.Err()
}

// loadOracleTriggersPage 列一个模式下的触发器。`TABLE_NAME` 为空的是模式级／包体级触发器，
// 照列但标「非表」（见文件头）。
func loadOracleTriggersPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 32)
	args := []interface{}{node.Payload}
	query := `SELECT TRIGGER_NAME, TABLE_NAME FROM ALL_TRIGGERS WHERE OWNER = :1`
	clause, pageArgs := pageClause(config.ProfileOracle, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			name  string
			table sql.NullString
		)
		if err := rows.Scan(&name, &table); err != nil {
			return nil, err
		}
		trigger := &SchemaNode{
			Name: name, Kind: SchemaTrigger, NodeType: "trigger", Connection: node.Connection,
			Payload: node.Payload, Database: node.DatabaseOrPayload(), Schema: node.Schema,
		}
		if table.Valid && strings.TrimSpace(table.String) != "" {
			trigger.Desc = "ON " + strings.TrimSpace(table.String)
		} else {
			trigger.Badge = "非表"
		}
		children = append(children, trigger)
	}
	return children, rows.Err()
}

// loadOracleSequencesPage 列一个模式下的序列。
//
// 注意列名：`ALL_SEQUENCES` 的属主列叫 **`SEQUENCE_OWNER`**，不是别的视图那样的 `OWNER`
// （写成 OWNER 会直接 ORA-00904，而这条查询平时只在真机上跑，只有实机能撞出来）。
func loadOracleSequencesPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 32)
	args := []interface{}{node.Payload}
	query := `SELECT SEQUENCE_NAME FROM ALL_SEQUENCES WHERE SEQUENCE_OWNER = :1`
	clause, pageArgs := pageClause(config.ProfileOracle, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaSequence, NodeType: "sequence", Connection: node.Connection,
			Payload: node.Payload, Database: node.DatabaseOrPayload(), Schema: node.Schema,
		})
	}
	return children, rows.Err()
}

// loadMySQLTriggersPage 列一个库下的触发器。MySQL 给不出数值对象 ID（§6.21.2），ObjectID 留 0。
// 行右端带上「何时·事件·表」三段，这是这一家目录里现成最有用的一列。
func loadMySQLTriggersPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	database := mysqlObjectDatabase(node)
	query := `SELECT TRIGGER_NAME, ACTION_TIMING, EVENT_MANIPULATION, EVENT_OBJECT_TABLE
FROM information_schema.TRIGGERS
WHERE TRIGGER_SCHEMA = ?`
	args := []interface{}{database}
	clause, pageArgs := pageClause(config.ProfileMySQL, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 32)
	for rows.Next() {
		var (
			name   string
			timing string
			event  string
			table  string
		)
		if err := rows.Scan(&name, &timing, &event, &table); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaTrigger, NodeType: "trigger",
			Payload: database, Database: database,
			Desc: strings.TrimSpace(timing + " " + event + " ON " + table),
		})
	}
	return children, rows.Err()
}

// loadPostgresTriggersFor 列一个 Schema 下的触发器（排掉内部触发器）。
func loadPostgresTriggersFor(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	query := `SELECT c.relname || '.' || t.tgname, t.oid, pg_get_triggerdef(t.oid)
FROM pg_trigger t
INNER JOIN pg_class c ON c.oid = t.tgrelid
INNER JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND NOT t.tgisinternal`
	args := []interface{}{postgresNodeSchema(node)}
	clause, pageArgs := pageClause(config.ProfilePostgres, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPostgresNamedObjects(rows, node, SchemaTrigger, "trigger")
}

// loadPostgresSequencesFor 列一个 Schema 下的序列（`relkind = 'S'`）。
func loadPostgresSequencesFor(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	query := `SELECT c.relname, c.oid, ''
FROM pg_class c
INNER JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relkind = 'S'`
	args := []interface{}{postgresNodeSchema(node)}
	clause, pageArgs := pageClause(config.ProfilePostgres, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPostgresNamedObjects(rows, node, SchemaSequence, "sequence")
}

// scanPostgresNamedObjects 收 PostgreSQL 那两条新目录的共同形状：名字、oid、一行说明
// （触发器是 `pg_get_triggerdef` 原文；序列没有说明，交回空串）。顺序与两条查询里的
// ORDER BY 一致，都不在这里再排一次。
func scanPostgresNamedObjects(rows *sql.Rows, node *SchemaNode, kind SchemaKind, nodeType string) ([]*SchemaNode, error) {
	schema := postgresNodeSchema(node)
	database := postgresNodeDatabase(node)
	children := make([]*SchemaNode, 0, 32)
	for rows.Next() {
		var (
			name     string
			oid      int64
			descText string
		)
		if err := rows.Scan(&name, &oid, &descText); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: kind, NodeType: nodeType, ObjectID: uint64(oid),
			Payload: schema, Schema: schema, Database: database,
			Desc: strings.TrimSpace(descText),
		})
	}
	return children, rows.Err()
}
