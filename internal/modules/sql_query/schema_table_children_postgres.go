package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// 表下子层的 PostgreSQL 那一份（§6.21 一期第二家）。与 MSSQL 同形：表节点下挂
// 「列／索引／约束」三个分类文件夹，点开各自查目录；身份键按作用域填
// （表＝pg_class.oid、列＝attnum、索引＝索引关系的 oid、约束＝pg_constraint.oid）。
//
// 与 MSSQL 的两处差别值得写下来：
//   - 占位符是 `$1/$2`（lib/pq），不是 `@p1`；
//   - 类型名交给服务端 `format_type()` 打，不在客户端重写一份（`character varying(50)`
//     这类名字是服务端口径，客户端拼一份迟早对不上）。
const (
	postgresConstraintPrimary = "p"
	postgresConstraintUnique  = "u"
	postgresConstraintForeign = "f"
	postgresConstraintCheck   = "c"
	postgresConstraintExclude = "x"
	postgresConstraintTrigger = "t"
)

// postgresTableQualifier 交回 (schema, table) 两段；缺任何一段都不发查询——
// PG 的目录按「当前库 + schema + 名字」定位，少了 schema 会跨 schema 读错表。
func postgresTableQualifier(node *SchemaNode) (string, string, error) {
	if node == nil {
		return "", "", fmt.Errorf("表节点为空")
	}
	schemaName := strings.TrimSpace(postgresNodeSchema(node))
	tableName := strings.TrimSpace(node.Name)
	if schemaName == "" || tableName == "" {
		return "", "", fmt.Errorf("表节点缺少 Schema/表名（Schema=%q 表=%q）", schemaName, tableName)
	}
	return schemaName, tableName, nil
}

// loadPostgresTableChildren 展开表：先取一次 oid（可选加速字段，取不到不阻断），
// 再把三个分类文件夹交出去。
func loadPostgresTableChildren(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	schemaName, tableName, err := postgresTableQualifier(node)
	if err != nil {
		return nil, err
	}
	var oid uint64
	row := db.QueryRowContext(ctx, `SELECT c.oid
FROM pg_catalog.pg_class c
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relname = $2`, schemaName, tableName)
	if err := row.Scan(&oid); err == nil && oid != 0 && node.ObjectID == 0 {
		node.ObjectID = oid
	}
	return tableChildFolderNodes(node), nil
}

// loadPostgresTableColumns 拉列：名字、服务端格式化的类型、可空、attnum、默认值。
func loadPostgresTableColumns(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	schemaName, tableName := strings.TrimSpace(node.Schema), strings.TrimSpace(node.Table)
	query := `SELECT a.attname,
       pg_catalog.format_type(a.atttypid, a.atttypmod),
       a.attnotnull,
       a.attnum,
       COALESCE(pg_catalog.pg_get_expr(d.adbin, d.adrelid), '')
FROM pg_catalog.pg_attribute a
INNER JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
LEFT JOIN pg_catalog.pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
WHERE n.nspname = $1 AND c.relname = $2 AND a.attnum > 0 AND NOT a.attisdropped
ORDER BY a.attnum`
	rows, err := db.QueryContext(ctx, query, schemaName, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 32)
	for rows.Next() {
		var (
			name       string
			typeName   string
			notNull    bool
			attNum     uint64
			defaultVal string
		)
		if err := rows.Scan(&name, &typeName, &notNull, &attNum, &defaultVal); err != nil {
			return nil, err
		}
		desc := typeName
		if !notNull {
			desc += " · 可空"
		}
		if def := strings.TrimSpace(defaultVal); def != "" {
			desc += " · 默认 " + def
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaColumn, NodeType: schemaNodeColumn,
			Desc: desc, ObjectID: attNum,
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, rows.Err()
}

// loadPostgresTableIndexes 拉索引：名字、唯一/主键标记、键列清单、索引关系 oid。
// 键列用 `unnest(indkey)` 按下标顺序取（表达式列 attnum=0 直接跳过）。
func loadPostgresTableIndexes(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	schemaName, tableName := strings.TrimSpace(node.Schema), strings.TrimSpace(node.Table)
	query := `SELECT ic.relname, i.indisunique, i.indisprimary, ic.oid,
       COALESCE((SELECT string_agg(a.attname, ',' ORDER BY k.ord)
                 FROM unnest(i.indkey) WITH ORDINALITY AS k(attnum, ord)
                 INNER JOIN pg_catalog.pg_attribute a
                         ON a.attrelid = i.indrelid AND a.attnum = k.attnum
                 WHERE k.attnum > 0), '')
FROM pg_catalog.pg_index i
INNER JOIN pg_catalog.pg_class ic ON ic.oid = i.indexrelid
INNER JOIN pg_catalog.pg_class c ON c.oid = i.indrelid
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relname = $2
ORDER BY ic.relname`
	rows, err := db.QueryContext(ctx, query, schemaName, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 8)
	for rows.Next() {
		var (
			name     string
			unique   bool
			primary  bool
			indexOID uint64
			keyCols  string
		)
		if err := rows.Scan(&name, &unique, &primary, &indexOID, &keyCols); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaIndex, NodeType: schemaNodeIndex,
			Desc: postgresIndexDesc(unique, primary, keyCols), ObjectID: indexOID,
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, rows.Err()
}

// postgresIndexDesc 拼索引行右侧那句摘要。PG 的索引不标「聚集」（它不按存储聚簇，
// `CLUSTER` 只是一次性的重排），所以这里只有「主键／唯一 ＋ 键列」两段。
func postgresIndexDesc(unique, primary bool, keyColumns string) string {
	parts := make([]string, 0, 2)
	switch {
	case primary:
		parts = append(parts, "主键")
	case unique:
		parts = append(parts, "唯一")
	}
	if strings.TrimSpace(keyColumns) != "" {
		parts = append(parts, "("+keyColumns+")")
	}
	return strings.Join(parts, " · ")
}

// postgresConstraintKind 把 pg_constraint.contype 翻成人话。
func postgresConstraintKind(contype string) string {
	switch strings.TrimSpace(contype) {
	case postgresConstraintPrimary:
		return "主键"
	case postgresConstraintUnique:
		return "唯一约束"
	case postgresConstraintForeign:
		return "外键"
	case postgresConstraintCheck:
		return "检查约束"
	case postgresConstraintExclude:
		return "排他约束"
	case postgresConstraintTrigger:
		return "触发器约束"
	}
	return "约束"
}

// loadPostgresTableConstraints 拉约束：类型、定义（服务端 `pg_get_constraintdef` 原文）、oid。
func loadPostgresTableConstraints(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	schemaName, tableName := strings.TrimSpace(node.Schema), strings.TrimSpace(node.Table)
	query := `SELECT con.conname, con.contype, COALESCE(pg_catalog.pg_get_constraintdef(con.oid, true), ''), con.oid
FROM pg_catalog.pg_constraint con
INNER JOIN pg_catalog.pg_class c ON c.oid = con.conrelid
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relname = $2
ORDER BY con.conname`
	rows, err := db.QueryContext(ctx, query, schemaName, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 8)
	for rows.Next() {
		var (
			name     string
			contype  string
			def      string
			objectID uint64
		)
		if err := rows.Scan(&name, &contype, &def, &objectID); err != nil {
			return nil, err
		}
		desc := postgresConstraintKind(contype)
		if d := strings.TrimSpace(def); d != "" {
			desc += " · " + d
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaConstraint, NodeType: schemaNodeConstraint,
			Desc: desc, ObjectID: objectID,
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, rows.Err()
}
