package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
)

// §6.21 二期 B 档第二批：分区（§6.21.15 ① 的「第二批」，方案里就写着"贵一档、单独一笔"）。
//
// **层级与方案有一处出入，理由写在这里**：方案把 MSSQL 那一格写成 `sys.partition_schemes`
// 两张目录（读起来像"库级的分区方案列表"），落地改成**四家同形的表下「分区」子层**：
// ① MSSQL 的分区方案/函数是**库级对象**，树上没有库级的对象槽（连接 → 库 → Schema → 分类），
// 挂在 Schema 下会在每个 Schema 里重复出现；② 用户实际要问的是"**这张表**怎么分的"，
// 四家给同一个位置更省心。MSSQL 的两张三指目录照方案用上了——它们本来就在这条按表的
// 查询里（`sys.partitions` 拿分区号、`sys.partition_schemes`/`sys.partition_range_values`
// 拿边界值），方案点名的不是"列表形态"而是"这两条目录"。
//
// 身份键：分区行按 (库, Schema, 表, 分区名) 定位，复用一期已经落地的 `Table` 那一格
// （§6.21.15 ⑥ 说"分区要先把身份键扩成路径元组"——那一格一期就扩好了，这一笔直接用）。
//
// 四家的形状差异（都写进各自的装载器里）：
//   - MSSQL/Oracle/MySQL：分区是**表的一部分**，行是叶子（`SchemaPartition`），不可再展开；
//   - PG：分区是**真表**（声明式分区就是子表），行按表节点交出去（`SchemaTable`）——于是
//     "叶子分区本身可能又是分区表"这件事由**树自己递归**解决，不需要递归查询。
//
// PG < 10 没有声明式分区（`relispartition` 是 10 才有的列）：能力表说不能做就不发查询，
// 目录空着（与"这张表没有分区"同一个表现）。

// loadMSSQLTablePartitions 列一张表的分区：分区号 + 边界值。
//
// 取的是堆／聚集索引那一档（`index_id IN (0,1)`）——非聚集索引各有一份自己的分区行，
// 混进来会让同一张表的分区翻好几倍。
func loadMSSQLTablePartitions(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	database := strings.TrimSpace(node.DatabaseOrPayload())
	schemaName, tableName := schemaObjectParts(node)
	if database == "" || schemaName == "" || tableName == "" {
		return nil, mssqlTableQualifierError(database, schemaName, tableName)
	}
	objectID := mssqlTableObjectID(ctx, db, database, schemaName, tableName)
	if objectID == 0 {
		return nil, fmt.Errorf("取不到 %s.%s 的 object_id（权限不足或对象已改）", schemaName, tableName)
	}
	query := fmt.Sprintf(`SELECT p.partition_number, CONVERT(NVARCHAR(200), prv.value), pf.boundary_value_on_right
FROM %s.sys.partitions p
INNER JOIN %s.sys.indexes i ON i.object_id = p.object_id AND i.index_id = p.index_id
LEFT JOIN %s.sys.partition_schemes ps ON ps.data_space_id = i.data_space_id
LEFT JOIN %s.sys.partition_functions pf ON pf.function_id = ps.function_id
LEFT JOIN %s.sys.partition_range_values prv ON prv.function_id = pf.function_id AND prv.boundary_id = p.partition_number - 1
WHERE p.object_id = @p1 AND i.index_id IN (0, 1)
ORDER BY p.partition_number`,
		mssqlBracket(database), mssqlBracket(database), mssqlBracket(database), mssqlBracket(database), mssqlBracket(database))
	rows, err := db.QueryContext(ctx, query, objectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 16)
	for rows.Next() {
		var (
			number     int
			boundary   sql.NullString
			valueRight sql.NullBool
		)
		if err := rows.Scan(&number, &boundary, &valueRight); err != nil {
			return nil, err
		}
		child := tablePartitionNode(node, fmt.Sprintf("第 %d 区", number))
		child.Desc = mssqlPartitionBoundaryText(boundary, valueRight)
		children = append(children, child)
	}
	return children, rows.Err()
}

// mssqlPartitionBoundaryText 把边界值翻成人话。`boundary_value_on_right` 决定这个值是
// **区间的起点**还是**终点**（RANGE RIGHT 的边界是"从这个值开始"，RANGE LEFT 是"到这个值为止"）：
// 不写清方向，用户看到 `2024-01-01` 会按自己习惯的那一种读，一半的库上会读反。
func mssqlPartitionBoundaryText(boundary sql.NullString, valueRight sql.NullBool) string {
	if !boundary.Valid || strings.TrimSpace(boundary.String) == "" {
		return "无边界值（第一区）"
	}
	value := strings.TrimSpace(boundary.String)
	if valueRight.Valid && valueRight.Bool {
		return "边界 " + value + "（区间起点）"
	}
	return "边界 " + value + "（区间终点）"
}

// loadOracleTablePartitions 列一张表的分区：分区名 + HIGH_VALUE 原文翻出来的边界值。
//
// `HIGH_VALUE` 在 `ALL_TAB_PARTITIONS` 里是 **`LONG` 类型**（不是字符串），值是 Oracle
// 内部的字面量形态——日期写成 `TO_DATE(' 2024-01-01 00:00:00', 'SYYYY-MM-DD HH24:MI:SS', …)`，
// 数字就是裸数字，没有上界的那一区写 `MAXVALUE`。翻译交给 `oracleHighValueText`（纯函数），
// **翻不动就原样显示**：猜错比不猜更坏。
func loadOracleTablePartitions(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	schemaName, tableName := schemaObjectParts(node)
	if schemaName == "" || tableName == "" {
		return nil, fmt.Errorf("分区节点缺少 Schema/表名（Schema=%q 表=%q）", schemaName, tableName)
	}
	rows, err := db.QueryContext(ctx, `SELECT PARTITION_NAME, HIGH_VALUE
FROM ALL_TAB_PARTITIONS
WHERE TABLE_OWNER = :1 AND TABLE_NAME = :2
ORDER BY PARTITION_POSITION`, schemaName, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 16)
	for rows.Next() {
		var (
			name      string
			highValue string
		)
		if err := rows.Scan(&name, &highValue); err != nil {
			return nil, err
		}
		child := tablePartitionNode(node, name)
		child.Desc = oracleHighValueText(highValue)
		children = append(children, child)
	}
	return children, rows.Err()
}

// oracleHighValueText 把 Oracle 的内部字面量形态翻成人话：
//
//	MAXVALUE                                        → MAXVALUE（原样，它本来就是人话）
//	TO_DATE(' 2024-01-01 00:00:00', 'SYYYY-…', …)   → 2024-01-01 00:00:00
//	TO_TIMESTAMP(' 2024-01-01 00:00:00.000', …)     → 2024-01-01 00:00:00.000
//	100 / 'X' / 别的形态                             → 原样交回（**不猜**）
//
// 只认"第一个单引号段"；里头那个前导空格是 Oracle 自己带的，去掉。
func oracleHighValueText(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	upper := strings.ToUpper(text)
	if upper == "MAXVALUE" || upper == "DEFAULT" {
		return text
	}
	if !strings.HasPrefix(upper, "TO_DATE(") && !strings.HasPrefix(upper, "TO_TIMESTAMP(") {
		return text
	}
	start := strings.Index(text, "'")
	if start < 0 {
		return text
	}
	end := strings.Index(text[start+1:], "'")
	if end < 0 {
		return text
	}
	value := text[start+1 : start+1+end]
	return strings.TrimSpace(value)
}

// loadMySQLTablePartitions 列一张表的分区：分区名 + 分区方式与边界描述。
//
// MySQL 的分区没有独立的"边界值"列，边界写在 `PARTITION_DESCRIPTION` 里（RANGE 是上界
// 字面量、LIST 是值清单、HASH/KEY 为空），配合 `PARTITION_METHOD` 读才是完整的。
func loadMySQLTablePartitions(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	database := mysqlObjectDatabase(node)
	_, tableName := schemaObjectParts(node)
	if database == "" || tableName == "" {
		return nil, fmt.Errorf("分区节点缺少库/表名（库=%q 表=%q）", database, tableName)
	}
	rows, err := db.QueryContext(ctx, `SELECT PARTITION_NAME, PARTITION_METHOD, PARTITION_DESCRIPTION
FROM information_schema.PARTITIONS
WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? AND PARTITION_NAME IS NOT NULL
ORDER BY PARTITION_ORDINAL_POSITION`, database, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 16)
	for rows.Next() {
		var (
			name        string
			method      string
			description sql.NullString
		)
		if err := rows.Scan(&name, &method, &description); err != nil {
			return nil, err
		}
		child := tablePartitionNode(node, name)
		child.Desc = mysqlPartitionDescText(method, description)
		children = append(children, child)
	}
	return children, rows.Err()
}

// mysqlPartitionDescText 拼「方式 ＋ 边界」两段；HASH/KEY 这类没有边界描述的分区只写方式。
func mysqlPartitionDescText(method string, description sql.NullString) string {
	method = strings.TrimSpace(method)
	if description.Valid && strings.TrimSpace(description.String) != "" {
		return method + " · 边界 " + strings.TrimSpace(description.String)
	}
	return method
}

// loadPostgresTablePartitions 列一张表的分区（声明式）。
//
// 两条口径：
//   - **按父表 oid 查**（`pg_inherits.inhparent`）：节点上没有 oid 时先按 (schema, 表) 补一次；
//   - 只认 `relispartition`（10+ 才有这一列）⇒ 能力表说这台服务器不到 10 就不发查询，
//     交回空表——`pg_inherits` 在 9.x 上也存在，但那里装的是**老式继承**的子表，不是分区。
//
// 叶子分区按**表节点**交出去（Kind=SchemaTable）：它本身就是一张表，能继续展开看自己的
// 列/索引/约束/分区——方案里那句"叶子分区本身可能又是分区表"就交给树自己递归。
func loadPostgresTablePartitions(ctx context.Context, db *sql.DB, node *SchemaNode, major int) ([]*SchemaNode, error) {
	if !capabilityFor(ServerInfo{Family: config.ProfilePostgres, Major: major}, capDeclarativePartitions) {
		diagnostics.Schemaf("partitions.skip dialect=postgres major=%d reason=no_declarative_partitioning", major)
		return []*SchemaNode{}, nil
	}
	schemaName, tableName := schemaObjectParts(node)
	parentOID := node.ObjectID
	if parentOID == 0 {
		oid, err := postgresTableOID(ctx, db, schemaName, tableName)
		if err != nil {
			return nil, err
		}
		parentOID = oid
	}
	rows, err := db.QueryContext(ctx, `SELECT c.relname, c.oid, c.relkind
FROM pg_inherits i
INNER JOIN pg_class c ON c.oid = i.inhrelid
WHERE i.inhparent = $1 AND c.relispartition
ORDER BY c.relname`, int64(parentOID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	schema := postgresNodeSchema(node)
	database := postgresNodeDatabase(node)
	children := make([]*SchemaNode, 0, 16)
	for rows.Next() {
		var (
			name    string
			oid     int64
			relkind string
		)
		if err := rows.Scan(&name, &oid, &relkind); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaTable, NodeType: "table", ObjectID: uint64(oid),
			Payload: schema, Schema: schema, Database: database,
			Badge: postgresRelationBadge(relkind),
		})
	}
	return children, rows.Err()
}

// postgresTableOID 按 (Schema, 表) 取 oid（表节点上没带 oid 时的补查）。
func postgresTableOID(ctx context.Context, db *sql.DB, schemaName, tableName string) (uint64, error) {
	if schemaName == "" || tableName == "" {
		return 0, fmt.Errorf("表节点缺少 Schema/表名（Schema=%q 表=%q）", schemaName, tableName)
	}
	var oid uint64
	row := db.QueryRowContext(ctx, `SELECT c.oid
FROM pg_class c
INNER JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relname = $2`, schemaName, tableName)
	if err := row.Scan(&oid); err != nil {
		return 0, err
	}
	return oid, nil
}

// tablePartitionNode 造一行分区叶子：定位三元组沿用父表的（一期那张 `Table` 那一格）。
func tablePartitionNode(table *SchemaNode, name string) *SchemaNode {
	return &SchemaNode{
		Name: name, Kind: SchemaPartition, NodeType: schemaNodePartition,
		Payload: table.Payload, Database: table.DatabaseOrPayload(), Schema: table.Schema,
		Table: schemaObjectLeafName(table),
	}
}

// mssqlTableQualifierError 是 MSSQL 那两个装载器共用的"定位不全"报错（与
// mssqlQualifiedTable 的措辞保持一致）。
func mssqlTableQualifierError(database, schemaName, tableName string) error {
	return fmt.Errorf("表节点缺少库/Schema/表名（库=%q Schema=%q 表=%q）", database, schemaName, tableName)
}
