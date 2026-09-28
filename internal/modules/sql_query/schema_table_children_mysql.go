package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// 表下子层的 MySQL 那一份（§6.21 一期第三切片）。与前两家的差别：
//   - MySQL 没有 Schema 层，库就是 schema ⇒ 目录查询一律 `TABLE_SCHEMA = ? AND TABLE_NAME = ?`，
//     不需要把库名插进目录前缀（也就不需要那一侧的反引号转义）；
//   - 类型串直接用服务端的 `COLUMN_TYPE`（`varchar(50)`／`int unsigned`／`enum('a','b')`
//     就是它在客户端该有的样子），与 PG 那条"交给权威方"同一纪律；
//   - **MySQL 给不出数值对象 ID**（§6.21.2 那张可得性表的结论）⇒ 表/索引/约束的 `ObjectID`
//     一律 0：详情弹窗本来就在 0 时整行不画，列仍然有 `ORDINAL_POSITION` 可当表内序号。

// mysqlTableQualifier 交回 (库, 表) 两段。MySQL 的表节点不带 Schema，库在 Database/Payload 上。
func mysqlTableQualifier(node *SchemaNode) (string, string, error) {
	if node == nil {
		return "", "", fmt.Errorf("表节点为空")
	}
	database := strings.TrimSpace(node.DatabaseOrPayload())
	tableName := strings.TrimSpace(node.Table)
	if tableName == "" {
		tableName = strings.TrimSpace(node.Name)
	}
	if database == "" || tableName == "" {
		return "", "", fmt.Errorf("表节点缺少库/表名（库=%q 表=%q）", database, tableName)
	}
	return database, tableName, nil
}

// loadMySQLTableChildren 展开表：只交回三个分类文件夹。
// 与前两家不同，这里**不发任何查询**——MySQL 没有 object_id 可取，探一次也是白探。
func loadMySQLTableChildren(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	if _, _, err := mysqlTableQualifier(node); err != nil {
		return nil, err
	}
	return tableChildFolderNodes(node), nil
}

// loadMySQLTableColumns 拉列：名字、COLUMN_TYPE、可空、ORDINAL_POSITION、默认值、EXTRA。
func loadMySQLTableColumns(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	database, tableName, err := mysqlTableQualifier(node)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, ORDINAL_POSITION,
       COALESCE(COLUMN_DEFAULT, ''), COALESCE(EXTRA, '')
FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
ORDER BY ORDINAL_POSITION`, database, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 32)
	for rows.Next() {
		var (
			name       string
			columnType string
			nullable   string
			ordinal    uint64
			defaultVal string
			extra      string
		)
		if err := rows.Scan(&name, &columnType, &nullable, &ordinal, &defaultVal, &extra); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaColumn, NodeType: schemaNodeColumn,
			Desc:     mysqlColumnDesc(columnType, nullable, defaultVal, extra),
			ObjectID: ordinal,
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, rows.Err()
}

// mysqlColumnDesc 拼列行右侧那句摘要：`varchar(50) · 可空 · 默认 ” · 自增`。
// EXTRA 是 MySQL 的杂项字段（auto_increment / DEFAULT_GENERATED / on update …），
// 只挑两样对排查有用的翻出来，其余原样带过——不猜。
func mysqlColumnDesc(columnType, nullable, defaultVal, extra string) string {
	parts := []string{strings.TrimSpace(columnType)}
	if strings.EqualFold(strings.TrimSpace(nullable), "YES") {
		parts = append(parts, "可空")
	}
	if def := strings.TrimSpace(defaultVal); def != "" {
		parts = append(parts, "默认 "+def)
	}
	lowerExtra := strings.ToLower(strings.TrimSpace(extra))
	if strings.Contains(lowerExtra, "auto_increment") {
		parts = append(parts, "自增")
	}
	if strings.Contains(lowerExtra, "on update") {
		parts = append(parts, "更新时刷新")
	}
	return strings.Join(parts, " · ")
}

// loadMySQLTableIndexes 拉索引：`STATISTICS` 是**一行一列**，按索引名聚合键列。
// MySQL 没有索引编号（§6.21.2）⇒ `ObjectID` 留 0；主键在这里的名字恒为 `PRIMARY`。
func loadMySQLTableIndexes(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	database, tableName, err := mysqlTableQualifier(node)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT INDEX_NAME, NON_UNIQUE, SEQ_IN_INDEX, COLUMN_NAME, INDEX_TYPE
FROM information_schema.STATISTICS
WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
ORDER BY INDEX_NAME, SEQ_IN_INDEX`, database, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type indexAgg struct {
		unique    bool
		indexType string
		columns   []string
	}
	order := make([]string, 0, 8)
	byName := make(map[string]*indexAgg, 8)
	for rows.Next() {
		var (
			indexName  string
			nonUnique  int64
			seq        int64
			columnName string
			indexType  string
		)
		if err := rows.Scan(&indexName, &nonUnique, &seq, &columnName, &indexType); err != nil {
			return nil, err
		}
		agg := byName[indexName]
		if agg == nil {
			agg = &indexAgg{unique: nonUnique == 0, indexType: indexType}
			byName[indexName] = agg
			order = append(order, indexName)
		}
		if strings.TrimSpace(columnName) != "" {
			agg.columns = append(agg.columns, columnName)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	children := make([]*SchemaNode, 0, len(order))
	for _, name := range order {
		agg := byName[name]
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaIndex, NodeType: schemaNodeIndex,
			Desc:     mysqlIndexDesc(name, agg.unique, agg.indexType, strings.Join(agg.columns, ",")),
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, nil
}

// mysqlIndexDesc 拼索引行摘要。主键的判据是名字恒为 `PRIMARY`（MySQL 的既有约定，
// information_schema 里没有"这是主键"的布尔位）；FULLTEXT/SPATIAL 才写类型，
// 普通 BTREE 不写（那是默认档，写出来只会占地方）。
func mysqlIndexDesc(indexName string, unique bool, indexType, keyColumns string) string {
	parts := make([]string, 0, 3)
	switch {
	case strings.EqualFold(indexName, "PRIMARY"):
		parts = append(parts, "主键")
	case unique:
		parts = append(parts, "唯一")
	}
	switch strings.ToUpper(strings.TrimSpace(indexType)) {
	case "FULLTEXT":
		parts = append(parts, "全文")
	case "SPATIAL":
		parts = append(parts, "空间")
	}
	if strings.TrimSpace(keyColumns) != "" {
		parts = append(parts, "("+keyColumns+")")
	}
	return strings.Join(parts, " · ")
}

// mysqlConstraintKind 把 `TABLE_CONSTRAINTS.CONSTRAINT_TYPE` 翻成人话。
func mysqlConstraintKind(constraintType string) string {
	switch strings.ToUpper(strings.TrimSpace(constraintType)) {
	case "PRIMARY KEY":
		return "主键"
	case "UNIQUE":
		return "唯一约束"
	case "FOREIGN KEY":
		return "外键"
	case "CHECK":
		return "检查约束"
	}
	return "约束"
}

// loadMySQLTableConstraints 拉约束：`TABLE_CONSTRAINTS` 一份就够（5.7 起就有），
// 外键的目标表/列从 `KEY_COLUMN_USAGE` 带出来，用 `GROUP_CONCAT` 聚成一行。
// **不查 `CHECK_CONSTRAINTS`**：那是 8.0 才有的表，5.7 上会直接报"表不存在"。
func loadMySQLTableConstraints(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	database, tableName, err := mysqlTableQualifier(node)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT tc.CONSTRAINT_NAME, tc.CONSTRAINT_TYPE,
       COALESCE(GROUP_CONCAT(DISTINCT CONCAT(kcu.COLUMN_NAME, '→', kcu.REFERENCED_TABLE_NAME, '(', kcu.REFERENCED_COLUMN_NAME, ')')
              ORDER BY kcu.ORDINAL_POSITION SEPARATOR ', '), '')
FROM information_schema.TABLE_CONSTRAINTS tc
LEFT JOIN information_schema.KEY_COLUMN_USAGE kcu
       ON kcu.CONSTRAINT_SCHEMA = tc.CONSTRAINT_SCHEMA
      AND kcu.CONSTRAINT_NAME = tc.CONSTRAINT_NAME
      AND kcu.TABLE_NAME = tc.TABLE_NAME
WHERE tc.TABLE_SCHEMA = ? AND tc.TABLE_NAME = ?
GROUP BY tc.CONSTRAINT_NAME, tc.CONSTRAINT_TYPE
ORDER BY tc.CONSTRAINT_TYPE, tc.CONSTRAINT_NAME`, database, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 8)
	for rows.Next() {
		var (
			name    string
			contype string
			detail  string
		)
		if err := rows.Scan(&name, &contype, &detail); err != nil {
			return nil, err
		}
		desc := mysqlConstraintKind(contype)
		if d := strings.TrimSpace(detail); d != "" {
			desc += " · " + d
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaConstraint, NodeType: schemaNodeConstraint,
			Desc:     desc,
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, rows.Err()
}
