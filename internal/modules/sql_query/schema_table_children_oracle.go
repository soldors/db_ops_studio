package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// 表下子层的 Oracle 那一份（§6.21 一期第四切片，最后一家）。与前几家的差别：
//   - Oracle 的「Schema」是 **OWNER**（用户），树上那一层就是它 ⇒ 目录查询一律
//     `OWNER = :1 AND TABLE_NAME = :2`，占位符是 `:1/:2`（仓里既有 Oracle 装载器同款）；
//   - 目录视图用 `ALL_*`（受权限过滤、只列当前用户看得见的对象），不用 `DBA_*`（要额外授权）；
//   - **`OBJECT_ID` 重建即变**（§6.21.2）：这一格照填、只作展示与加速，**不做身份**。

// oracleTableQualifier 交回 (OWNER, 表名) 两段。OWNER 在 Schema 格上（树里那一层就是它），
// Payload 兜底；缺任一段都不发查询。
func oracleTableQualifier(node *SchemaNode) (string, string, error) {
	if node == nil {
		return "", "", fmt.Errorf("表节点为空")
	}
	owner := strings.TrimSpace(node.Schema)
	if owner == "" {
		owner = strings.TrimSpace(node.DatabaseOrPayload())
	}
	tableName := strings.TrimSpace(node.Table)
	if tableName == "" {
		tableName = strings.TrimSpace(node.Name)
	}
	if owner == "" || tableName == "" {
		return "", "", fmt.Errorf("表节点缺少 OWNER/表名（OWNER=%q 表=%q）", owner, tableName)
	}
	return owner, tableName, nil
}

// loadOracleTableChildren 展开表：探一次 `OBJECT_ID`（可选加速字段，取不到不阻断），
// 再把三个分类文件夹交出去。
func loadOracleTableChildren(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	owner, tableName, err := oracleTableQualifier(node)
	if err != nil {
		return nil, err
	}
	var objectID uint64
	row := db.QueryRowContext(ctx, `SELECT OBJECT_ID FROM ALL_OBJECTS WHERE OWNER = :1 AND OBJECT_NAME = :2 AND OBJECT_TYPE = 'TABLE'`, owner, tableName)
	if err := row.Scan(&objectID); err == nil && objectID != 0 && node.ObjectID == 0 {
		node.ObjectID = objectID
	}
	return tableChildFolderNodes(node), nil
}

// oracleColumnType 拼列类型。Oracle 把长度与精度拆在四列里，这里按类型分档：
// 字符类取 `CHAR_LENGTH`（字符语义，`DATA_LENGTH` 是字节）、`NUMBER` 按精度/小数位、
// 其余（DATE／CLOB／TIMESTAMP(6) 这类 `DATA_TYPE` 自带全部信息的）原样交回。
func oracleColumnType(dataType string, dataLength, charLength, precision, scale int64) string {
	name := strings.ToUpper(strings.TrimSpace(dataType))
	switch name {
	case "VARCHAR2", "NVARCHAR2", "CHAR", "NCHAR":
		length := charLength
		if length <= 0 {
			length = dataLength
		}
		if length > 0 {
			return fmt.Sprintf("%s(%d)", name, length)
		}
		return name
	case "NUMBER":
		switch {
		case precision > 0 && scale > 0:
			return fmt.Sprintf("NUMBER(%d,%d)", precision, scale)
		case precision > 0:
			return fmt.Sprintf("NUMBER(%d)", precision)
		}
		return "NUMBER"
	}
	return dataType
}

// loadOracleTableColumns 拉列：名字、类型、可空、COLUMN_ID、默认值。
func loadOracleTableColumns(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	owner, tableName, err := oracleTableQualifier(node)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT COLUMN_NAME, DATA_TYPE, DATA_LENGTH, CHAR_LENGTH, DATA_PRECISION, DATA_SCALE, NULLABLE, COLUMN_ID, DATA_DEFAULT
FROM ALL_TAB_COLUMNS
WHERE OWNER = :1 AND TABLE_NAME = :2
ORDER BY COLUMN_ID`, owner, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 32)
	for rows.Next() {
		var (
			name       string
			dataType   string
			dataLength sql.NullInt64
			charLength sql.NullInt64
			precision  sql.NullInt64
			scale      sql.NullInt64
			nullable   string
			columnID   uint64
			defaultVal sql.NullString
		)
		if err := rows.Scan(&name, &dataType, &dataLength, &charLength, &precision, &scale, &nullable, &columnID, &defaultVal); err != nil {
			return nil, err
		}
		desc := oracleColumnType(dataType, dataLength.Int64, charLength.Int64, precision.Int64, scale.Int64)
		if strings.EqualFold(strings.TrimSpace(nullable), "Y") {
			desc += " · 可空"
		}
		if def := strings.TrimSpace(defaultVal.String); def != "" {
			desc += " · 默认 " + def
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaColumn, NodeType: schemaNodeColumn,
			Desc: desc, ObjectID: columnID,
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, rows.Err()
}

// oracleIndexDesc 拼索引行摘要。Oracle 的 `ALL_INDEXES` 不标「这是主键」（主键在约束那边），
// 所以这里只有「唯一 ＋ 非 NORMAL 的类型 ＋ 键列」；`UNIQUENESS` 只有 UNIQUE/NONUNIQUE 两值。
func oracleIndexDesc(uniqueness, indexType, keyColumns string) string {
	parts := make([]string, 0, 3)
	if strings.EqualFold(strings.TrimSpace(uniqueness), "UNIQUE") {
		parts = append(parts, "唯一")
	}
	if t := strings.TrimSpace(indexType); t != "" && !strings.EqualFold(t, "NORMAL") {
		parts = append(parts, t)
	}
	if strings.TrimSpace(keyColumns) != "" {
		parts = append(parts, "("+keyColumns+")")
	}
	return strings.Join(parts, " · ")
}

// loadOracleTableIndexes 拉索引：`ALL_INDEXES` 取名字/唯一性/类型，`ALL_IND_COLUMNS`
// 按键位聚合键列（两查一拼，与前几家的"一行一列要聚合"同形）。
func loadOracleTableIndexes(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	owner, tableName, err := oracleTableQualifier(node)
	if err != nil {
		return nil, err
	}
	keyColumns := make(map[string][]string, 8)
	colRows, err := db.QueryContext(ctx, `SELECT INDEX_NAME, COLUMN_NAME FROM ALL_IND_COLUMNS WHERE TABLE_OWNER = :1 AND TABLE_NAME = :2 ORDER BY INDEX_NAME, COLUMN_POSITION`, owner, tableName)
	if err != nil {
		return nil, err
	}
	for colRows.Next() {
		var indexName, columnName string
		if err := colRows.Scan(&indexName, &columnName); err != nil {
			_ = colRows.Close()
			return nil, err
		}
		keyColumns[indexName] = append(keyColumns[indexName], columnName)
	}
	if err := colRows.Err(); err != nil {
		_ = colRows.Close()
		return nil, err
	}
	_ = colRows.Close()

	rows, err := db.QueryContext(ctx, `SELECT INDEX_NAME, UNIQUENESS, INDEX_TYPE FROM ALL_INDEXES WHERE TABLE_OWNER = :1 AND TABLE_NAME = :2 ORDER BY INDEX_NAME`, owner, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 8)
	for rows.Next() {
		var indexName, uniqueness, indexType string
		if err := rows.Scan(&indexName, &uniqueness, &indexType); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: indexName, Kind: SchemaIndex, NodeType: schemaNodeIndex,
			Desc:     oracleIndexDesc(uniqueness, indexType, strings.Join(keyColumns[indexName], ",")),
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, rows.Err()
}

// oracleConstraintKind 把 `ALL_CONSTRAINTS.CONSTRAINT_TYPE` 翻成人话。
// P/U/R/C 是四类常规约束；V/O（视图上的 with check option／read only）原样带字母，
// 免得把不认识的东西硬塞进"检查约束"里。
func oracleConstraintKind(contype string) string {
	switch strings.ToUpper(strings.TrimSpace(contype)) {
	case "P":
		return "主键"
	case "U":
		return "唯一约束"
	case "R":
		return "外键"
	case "C":
		return "检查约束"
	}
	return "约束 " + strings.ToUpper(strings.TrimSpace(contype))
}

// loadOracleTableConstraints 拉约束：`ALL_CONSTRAINTS` 取类型与检查条件，
// 自连接把外键的**被引用表**带出来（`R_CONSTRAINT_NAME` 指回同视图里那一行），
// `ALL_CONS_COLUMNS` 按键位聚合本侧列名。
func loadOracleTableConstraints(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	owner, tableName, err := oracleTableQualifier(node)
	if err != nil {
		return nil, err
	}
	constraintColumns := make(map[string][]string, 8)
	colRows, err := db.QueryContext(ctx, `SELECT CONSTRAINT_NAME, COLUMN_NAME FROM ALL_CONS_COLUMNS WHERE OWNER = :1 AND TABLE_NAME = :2 ORDER BY CONSTRAINT_NAME, POSITION`, owner, tableName)
	if err != nil {
		return nil, err
	}
	for colRows.Next() {
		var constraintName, columnName string
		if err := colRows.Scan(&constraintName, &columnName); err != nil {
			_ = colRows.Close()
			return nil, err
		}
		constraintColumns[constraintName] = append(constraintColumns[constraintName], columnName)
	}
	if err := colRows.Err(); err != nil {
		_ = colRows.Close()
		return nil, err
	}
	_ = colRows.Close()

	rows, err := db.QueryContext(ctx, `SELECT c.CONSTRAINT_NAME, c.CONSTRAINT_TYPE, c.SEARCH_CONDITION, rc.TABLE_NAME
FROM ALL_CONSTRAINTS c
LEFT JOIN ALL_CONSTRAINTS rc ON rc.OWNER = c.R_OWNER AND rc.CONSTRAINT_NAME = c.R_CONSTRAINT_NAME
WHERE c.OWNER = :1 AND c.TABLE_NAME = :2
ORDER BY c.CONSTRAINT_TYPE, c.CONSTRAINT_NAME`, owner, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 8)
	for rows.Next() {
		var (
			name      string
			contype   string
			condition sql.NullString
			refTable  sql.NullString
		)
		if err := rows.Scan(&name, &contype, &condition, &refTable); err != nil {
			return nil, err
		}
		desc := oracleConstraintKind(contype)
		columns := strings.Join(constraintColumns[name], ",")
		switch strings.ToUpper(strings.TrimSpace(contype)) {
		case "R":
			if columns != "" {
				desc += " · " + columns
			}
			if ref := strings.TrimSpace(refTable.String); ref != "" {
				desc += " → " + ref
			}
		default:
			if columns != "" {
				desc += " · (" + columns + ")"
			} else if cond := strings.TrimSpace(condition.String); cond != "" {
				desc += " · " + cond
			}
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaConstraint, NodeType: schemaNodeConstraint,
			Desc:     desc,
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, rows.Err()
}
