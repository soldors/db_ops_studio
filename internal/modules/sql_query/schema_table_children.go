package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"db_ops_studio/internal/config"
)

// 表下子层的节点类型（§6.21 第一期）。三个分类是文件夹（NodeType 分别是 columns／
// indexes／constraints），叶子是 column／index／constraint。**没有把 table 加进
// schemaSearchLoadable**：全局搜索一旦认「表可以往下加载」，就会把所有未加载的表
// 收进 targets 逐表发列查询（§6.21.10 障碍 ③）。搜索不下钻到列/索引，这一条是刻意的。
const (
	schemaNodeColumns = "columns"
	// schemaNodePartitions 是二期 B 档第二批加的表下子层（分区），叶子是 schemaNodePartition。
	schemaNodePartitions = "partitions"
	// schemaNodePartition 只给 MSSQL/Oracle/MySQL 三家：**PG 的分区是真表**，按 "table" 交出去（见
	// schema_table_partitions.go 的文件头）。
	schemaNodePartition   = "partition"
	schemaNodeIndexes     = "indexes"
	schemaNodeConstraints = "constraints"
	schemaNodeColumn      = "column"
	schemaNodeIndex       = "index"
	schemaNodeConstraint  = "constraint"
)

// schemaTableChildrenSupported 报告某个方言的表节点是否已经长出「列／索引／约束」子层。
// 一期按 §6.21.9 的拍板「一家一家长」：**四家全部落地**（2026-09-28，MSSQL→PG→MySQL→Oracle）。
// 再加档就是二期的事了（触发器/序列/物化视图那批），别顺手改别处。
func schemaTableChildrenSupported(typ config.ProfileType) bool {
	switch typ {
	case config.ProfileMSSQL, config.ProfilePostgres, config.ProfileMySQL, config.ProfileOracle:
		return true
	}
	return false
}

// schemaTableChildrenLoadable 报告某个 NodeType 是不是「表下那一层」里的可加载节点。
func schemaTableChildrenLoadable(nodeType string) bool {
	switch nodeType {
	case schemaNodeColumns, schemaNodeIndexes, schemaNodeConstraints, schemaNodePartitions:
		return true
	}
	return false
}

// schemaTableLeafKind 把三个叶子 NodeType 映到 SchemaKind。
func schemaTableLeafKind(nodeType string) SchemaKind {
	switch nodeType {
	case schemaNodeColumn:
		return SchemaColumn
	case schemaNodeIndex:
		return SchemaIndex
	case schemaNodeConstraint:
		return SchemaConstraint
	}
	return SchemaTable
}

// tableChildFolderNodes 建「列／索引／约束」三个分类文件夹。它们沿用库里既有的
// 分类文件夹形状（Loaded=false），所以点击展开走的是同一条 startLoadNode 通路，
// 不需要为表下这一层另写一套交互。
func tableChildFolderNodes(table *SchemaNode) []*SchemaNode {
	if table == nil {
		return nil
	}
	tableName := schemaObjectLeafName(table)
	base := SchemaNode{
		Kind:     SchemaFolder,
		Database: table.DatabaseOrPayload(),
		Schema:   table.Schema,
		Payload:  table.Payload,
		Table:    tableName,
	}
	folders := []*SchemaNode{
		{Name: "列", NodeType: schemaNodeColumns},
		{Name: "索引", NodeType: schemaNodeIndexes},
		{Name: "约束", NodeType: schemaNodeConstraints},
		// 「分区」四家都有：非分区表展开是空目录——与「列/索引/约束」同形（空≠这个对象类型不存在，
		// 那是 MySQL 序列那一格才有的口径）。
		{Name: "分区", NodeType: schemaNodePartitions},
	}
	out := make([]*SchemaNode, 0, len(folders))
	for _, folder := range folders {
		node := base
		node.Name = folder.Name
		node.NodeType = folder.NodeType
		out = append(out, &node)
	}
	return out
}

// mssqlQualifiedTable 交回三段式限定名 `[库].[schema].[表]`，供目录查询过滤用。
// 三段缺一不可：`sys.columns` 是库内视图，而按名字找对象必须连 schema 一起限，
// 否则同名表会串（现场一个库里两张 `orders` 分属 `dbo` 与 `sales` 是常态）。
func mssqlQualifiedTable(node *SchemaNode) (string, error) {
	if node == nil {
		return "", fmt.Errorf("表节点为空")
	}
	database := strings.TrimSpace(node.DatabaseOrPayload())
	schemaName, tableName := schemaObjectParts(node)
	if database == "" || schemaName == "" || tableName == "" {
		return "", fmt.Errorf("表节点缺少库/Schema/表名（库=%q Schema=%q 表=%q）", database, schemaName, tableName)
	}
	return fmt.Sprintf("%s.%s.%s", mssqlBracket(database), mssqlBracket(schemaName), mssqlBracket(tableName)), nil
}

// mssqlBracket 按 T-SQL 规矩加方括号转义（`]` 翻倍）。引号 helper 在仓里已有几份
// （schema_actions.go 与 postgres.go 各一），这一份只服务表下子层的目录查询。
func mssqlBracket(name string) string {
	return "[" + strings.ReplaceAll(name, "]", "]]") + "]"
}

// mssqlColumnType（schema_actions.go）已经是这家方言的类型格式化真值（DDL 导出那一族
// 在用），这里直接复用——同一件事不能有两份实现，否则导出的 DDL 与树上的提示迟早对不上。

// mssqlTableObjectID 在库内按 schema+表名取 object_id。取不到（权限不足、对象已改）
// 时交回 0 并继续：`ObjectID` 在 §6.21 里是**可选加速字段**，不是寻址的唯一依据。
func mssqlTableObjectID(ctx context.Context, db *sql.DB, database, schemaName, tableName string) uint64 {
	query := fmt.Sprintf(`SELECT o.object_id FROM %s.sys.objects o INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id WHERE s.name = @p1 AND o.name = @p2`,
		mssqlBracket(database), mssqlBracket(database))
	var id uint64
	if err := db.QueryRowContext(ctx, query, schemaName, tableName).Scan(&id); err != nil {
		return 0
	}
	return id
}

// loadMSSQLTableChildren 是表节点展开那一档：只交回三个分类文件夹，列/索引/约束
// 各自等到点开才查（三层都是懒的，与既有「分类 → 对象」两层的节奏一致）。
func loadMSSQLTableChildren(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	if _, err := mssqlQualifiedTable(node); err != nil {
		return nil, err
	}
	schemaName, tableName := schemaObjectParts(node)
	objectID := mssqlTableObjectID(ctx, db, strings.TrimSpace(node.DatabaseOrPayload()), schemaName, tableName)
	if objectID != 0 && node.ObjectID == 0 {
		node.ObjectID = objectID
	}
	return tableChildFolderNodes(node), nil
}

// loadMSSQLTableColumns 拉列：名字、类型、可空、column_id。
// ObjectID 记的是 column_id（**表内**作用域），与索引的 index_id 一样只作加速字段。
func loadMSSQLTableColumns(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	database := strings.TrimSpace(node.DatabaseOrPayload())
	schemaName := strings.TrimSpace(node.Schema)
	tableName := strings.TrimSpace(node.Table)
	query := fmt.Sprintf(`SELECT c.name, t.name, c.max_length, c.precision, c.scale, c.is_nullable, c.column_id
FROM %s.sys.columns c
INNER JOIN %s.sys.objects o ON o.object_id = c.object_id
INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id
INNER JOIN %s.sys.types t ON t.user_type_id = c.user_type_id
WHERE s.name = @p1 AND o.name = @p2
ORDER BY c.column_id`, mssqlBracket(database), mssqlBracket(database), mssqlBracket(database), mssqlBracket(database))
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
			maxLength  int64
			precision  int64
			scale      int64
			isNullable bool
			columnID   uint64
		)
		if err := rows.Scan(&name, &typeName, &maxLength, &precision, &scale, &isNullable, &columnID); err != nil {
			return nil, err
		}
		desc := mssqlColumnType(typeName, maxLength, precision, scale)
		if isNullable {
			desc += " · 可空"
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaColumn, NodeType: schemaNodeColumn,
			Desc: desc, ObjectID: columnID,
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, rows.Err()
}

// loadMSSQLTableIndexes 拉索引：名字、类型（聚集/非聚集）、唯一性、主键标记，
// 以及键列清单。键列用 FOR XML PATH 拼（SQL Server 2008 起就有；STRING_AGG 要 2017+，
// 按院采购的现场版本不齐，宁可用老写法）。
func loadMSSQLTableIndexes(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	database := strings.TrimSpace(node.DatabaseOrPayload())
	schemaName := strings.TrimSpace(node.Schema)
	tableName := strings.TrimSpace(node.Table)
	quoted := mssqlBracket(database)
	query := fmt.Sprintf(`SELECT i.name, i.type_desc, i.is_unique, i.is_primary_key, i.index_id,
STUFF((SELECT ',' + c.name FROM %s.sys.index_columns ic
  INNER JOIN %s.sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
  WHERE ic.object_id = i.object_id AND ic.index_id = i.index_id AND ic.is_included_column = 0
  ORDER BY ic.key_ordinal FOR XML PATH(''), TYPE).value('.', 'nvarchar(max)'), 1, 1, '')
FROM %s.sys.indexes i
INNER JOIN %s.sys.objects o ON o.object_id = i.object_id
INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id
WHERE s.name = @p1 AND o.name = @p2 AND i.type > 0 AND i.name IS NOT NULL
ORDER BY i.index_id`, quoted, quoted, quoted, quoted, quoted)
	rows, err := db.QueryContext(ctx, query, schemaName, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 8)
	for rows.Next() {
		var (
			name       string
			typeDesc   string
			isUnique   bool
			isPrimary  bool
			indexID    uint64
			keyColumns string
		)
		if err := rows.Scan(&name, &typeDesc, &isUnique, &isPrimary, &indexID, &keyColumns); err != nil {
			return nil, err
		}
		desc := mssqlIndexDesc(typeDesc, isUnique, isPrimary, keyColumns)
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaIndex, NodeType: schemaNodeIndex,
			Desc: desc, ObjectID: indexID,
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, rows.Err()
}

// mssqlIndexDesc 拼索引行右侧那句摘要：`唯一 · 聚集 · (order_id, seq)`。
func mssqlIndexDesc(typeDesc string, isUnique, isPrimary bool, keyColumns string) string {
	parts := make([]string, 0, 3)
	switch {
	case isPrimary:
		parts = append(parts, "主键")
	case isUnique:
		parts = append(parts, "唯一")
	}
	lower := strings.ToLower(strings.TrimSpace(typeDesc))
	switch {
	case strings.Contains(lower, "clustered") && !strings.Contains(lower, "nonclustered"):
		parts = append(parts, "聚集")
	case strings.Contains(lower, "nonclustered"):
		parts = append(parts, "非聚集")
	}
	if strings.TrimSpace(keyColumns) != "" {
		parts = append(parts, "("+keyColumns+")")
	}
	return strings.Join(parts, " · ")
}

// loadMSSQLTableConstraints 拉三类约束：主键/唯一约束（sys.key_constraints）、
// 外键（sys.foreign_keys）、检查约束（sys.check_constraints），合成一份按类型+名字排序。
func loadMSSQLTableConstraints(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	database := strings.TrimSpace(node.DatabaseOrPayload())
	schemaName := strings.TrimSpace(node.Schema)
	tableName := strings.TrimSpace(node.Table)
	quoted := mssqlBracket(database)
	query := fmt.Sprintf(`SELECT kc.name, CASE kc.type WHEN 'PK' THEN '主键' ELSE '唯一约束' END, kc.object_id, ISNULL(kc.type_desc, '')
FROM %s.sys.key_constraints kc
INNER JOIN %s.sys.objects o ON o.object_id = kc.parent_object_id
INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id
WHERE s.name = @p1 AND o.name = @p2
UNION ALL
SELECT fk.name, '外键', fk.object_id, '→ ' + OBJECT_SCHEMA_NAME(fk.referenced_object_id) + '.' + OBJECT_NAME(fk.referenced_object_id)
FROM %s.sys.foreign_keys fk
INNER JOIN %s.sys.objects o ON o.object_id = fk.parent_object_id
INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id
WHERE s.name = @p1 AND o.name = @p2
UNION ALL
SELECT cc.name, '检查约束', cc.object_id, ISNULL(cc.definition, '')
FROM %s.sys.check_constraints cc
INNER JOIN %s.sys.objects o ON o.object_id = cc.parent_object_id
INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id
WHERE s.name = @p1 AND o.name = @p2
ORDER BY 2, 1`,
		quoted, quoted, quoted,
		quoted, quoted, quoted,
		quoted, quoted, quoted)
	rows, err := db.QueryContext(ctx, query, schemaName, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 8)
	for rows.Next() {
		var (
			name     string
			kind     string
			objectID uint64
			detail   string
		)
		if err := rows.Scan(&name, &kind, &objectID, &detail); err != nil {
			return nil, err
		}
		desc := kind
		if detail = strings.TrimSpace(detail); detail != "" {
			desc += " · " + detail
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaConstraint, NodeType: schemaNodeConstraint,
			Desc: desc, ObjectID: objectID,
			Database: node.Database, Schema: node.Schema, Payload: node.Payload, Table: node.Table,
		})
	}
	return children, rows.Err()
}
