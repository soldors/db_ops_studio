package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"db_ops_studio/internal/config"
)

// ---------- 纯函数层 ----------

// TestSchemaPathSegmentKeepsSiblingKindsApart 钉住 §6.21.10 障碍 ④：
// 同一张表下一个叫 `idx_a` 的列与一个叫 `idx_a` 的索引是常态，而 v.loading／
// treeClicks／schemaRowH 全按路径做键 ⇒ 表下三类叶子的路径段必须带节点种类。
// 同时钉住**别的种类路径不变**（既有测试与 selectedTreePath 都按老格式写）。
func TestSchemaPathSegmentKeepsSiblingKindsApart(t *testing.T) {
	col := &SchemaNode{Name: "idx_a", Kind: SchemaColumn, NodeType: schemaNodeColumn}
	idx := &SchemaNode{Name: "idx_a", Kind: SchemaIndex, NodeType: schemaNodeIndex}
	con := &SchemaNode{Name: "idx_a", Kind: SchemaConstraint, NodeType: schemaNodeConstraint}
	segCol, segIdx, segCon := schemaPathSegment(col), schemaPathSegment(idx), schemaPathSegment(con)
	if segCol == segIdx || segCol == segCon || segIdx == segCon {
		t.Fatalf("三类同名叶子的路径段撞了: %q / %q / %q", segCol, segIdx, segCon)
	}
	if !strings.HasPrefix(segCol, schemaNodeColumn+":") {
		t.Fatalf("列节点的路径段 = %q，期望带种类前缀", segCol)
	}
	// 老种类逐字不变：表/视图/文件夹仍只用名字。
	for _, node := range []*SchemaNode{
		{Name: "dbo.orders", Kind: SchemaTable, NodeType: "table"},
		{Name: "active_orders", Kind: SchemaView, NodeType: "views"},
		{Name: "表", Kind: SchemaFolder, NodeType: "tables"},
	} {
		if got := schemaPathSegment(node); got != node.Name {
			t.Fatalf("%s 的路径段 = %q，期望就是名字 %q", node.NodeType, got, node.Name)
		}
	}
}

// TestTableChildFolderNodesCarryTableContext 四个分类文件夹要带齐
// （库, Schema, 表）三元组——目录查询按它定位，少一样就只能全库扫。
func TestTableChildFolderNodesCarryTableContext(t *testing.T) {
	table := &SchemaNode{
		Name: "dbo.orders", Kind: SchemaTable, NodeType: "table",
		Database: "ERP", Schema: "dbo", Payload: "ERP",
	}
	folders := tableChildFolderNodes(table)
	if len(folders) != 4 {
		t.Fatalf("文件夹数 = %d，期望 4", len(folders))
	}
	// 「分区」是二期 B 档第二批加的第四档（PG 的叶子按表交出去，但文件夹四家都有）。
	wantTypes := []string{schemaNodeColumns, schemaNodeIndexes, schemaNodeConstraints, schemaNodePartitions}
	wantNames := []string{"列", "索引", "约束", "分区"}
	for i, folder := range folders {
		if folder.NodeType != wantTypes[i] || folder.Name != wantNames[i] {
			t.Fatalf("第 %d 个文件夹 = %q/%q，期望 %q/%q", i, folder.NodeType, folder.Name, wantTypes[i], wantNames[i])
		}
		if folder.Table != "orders" || folder.Schema != "dbo" || folder.Database != "ERP" {
			t.Fatalf("第 %d 个文件夹丢了定位三元组: 表=%q Schema=%q 库=%q", i, folder.Table, folder.Schema, folder.Database)
		}
		if folder.Kind != SchemaFolder {
			t.Fatalf("分类文件夹的 Kind = %d，期望 SchemaFolder（沿用既有展开通路）", folder.Kind)
		}
	}
}

// TestSchemaTableChildrenSupportedDialects 钉住「一家一家长」的进度：**四家全部落地**
// （§6.21 一期四条切片，2026-09-28）。再加档就是二期的事（触发器/序列/物化视图那批）。
func TestSchemaTableChildrenSupportedDialects(t *testing.T) {
	for _, typ := range []config.ProfileType{
		config.ProfileMSSQL, config.ProfilePostgres, config.ProfileMySQL, config.ProfileOracle,
	} {
		if !schemaTableChildrenSupported(typ) {
			t.Fatalf("%v 的表下子层应当已支持", typ)
		}
	}
	// 认不出的引擎类型（配置文件被改坏/未来新增）一律不报支持——负对照那一条靠它兜底。
	if schemaTableChildrenSupported(config.ProfileType("weird-db")) {
		t.Fatal("未知引擎类型不该报支持")
	}
}

// TestTableChildrenLoadableButNotSearchable 是 §6.21.10 障碍 ③ 的闸门：
// 表下这三类**点得开**（loader 名单里有），但**全局搜索不下钻**（search 名单里没有）。
// 两份名单一旦被合并，每搜一次都会给所有未加载的表发列查询。
func TestTableChildrenLoadableButNotSearchable(t *testing.T) {
	for _, nodeType := range []string{"table", schemaNodeColumns, schemaNodeIndexes, schemaNodeConstraints, schemaNodePartitions} {
		if !schemaNodeTypeLoadable(nodeType) {
			t.Fatalf("%q 应当点得开（loader 名单）", nodeType)
		}
		if schemaSearchLoadable(nodeType) {
			t.Fatalf("%q 不该进搜索名单：会让搜索给每张未加载的表发一条列查询", nodeType)
		}
	}
	// 老类型两边都在，别在重构里把搜索名单削薄了。
	for _, nodeType := range []string{"connection", "database", "schema", "tables", "views", "functions", "procedures"} {
		if !schemaNodeTypeLoadable(nodeType) || !schemaSearchLoadable(nodeType) {
			t.Fatalf("%q 应当同时出现在两份名单里", nodeType)
		}
	}
}

// TestSchemaNodeHasChildrenCoversFoldersAndTables 展开判据：文件夹与表节点都能展开，
// 叶子不能（叶子有 Expanded 也不该往下走）。
func TestSchemaNodeHasChildrenCoversFoldersAndTables(t *testing.T) {
	cases := []struct {
		node *SchemaNode
		want bool
	}{
		{&SchemaNode{Kind: SchemaFolder}, true},
		{&SchemaNode{Kind: SchemaTable}, true},
		{&SchemaNode{Kind: SchemaColumn}, false},
		{&SchemaNode{Kind: SchemaIndex}, false},
		{&SchemaNode{Kind: SchemaConstraint}, false},
		// 分区行是叶子：MSSQL/Oracle/MySQL 的分区不是独立对象，展开它没有下家
		// （PG 的叶子按表节点交出去，那一条 Kind 是 SchemaTable，走上一条）。
		{&SchemaNode{Kind: SchemaPartition}, false},
		{&SchemaNode{Kind: SchemaView}, false},
		{nil, false},
	}
	for _, tc := range cases {
		if got := schemaNodeHasChildren(tc.node); got != tc.want {
			t.Fatalf("schemaNodeHasChildren(%v) = %t, want %t", tc.node, got, tc.want)
		}
	}
}

// TestMSSQLQualifiedTableQuotesThreeParts 目录查询靠三段式限定名定位：库名里带 `]`
// 要翻倍，缺任何一段都要报错（宁可不发查询，也不要发一条读错库的）。
func TestMSSQLQualifiedTableQuotesThreeParts(t *testing.T) {
	node := &SchemaNode{Name: "dbo.orders", Kind: SchemaTable, NodeType: "table", Database: "ER]P", Schema: "dbo"}
	got, err := mssqlQualifiedTable(node)
	if err != nil {
		t.Fatalf("mssqlQualifiedTable: %v", err)
	}
	if got != "[ER]]P].[dbo].[orders]" {
		t.Fatalf("限定名 = %q，期望 [ER]]P].[dbo].[orders]", got)
	}
	// Schema 字段为空但名字自带 `dbo.` 前缀：schemaObjectParts 会把它拆出来 ⇒ 合法。
	fromName, err := mssqlQualifiedTable(&SchemaNode{Name: "dbo.orders", Kind: SchemaTable, Database: "ERP"})
	if err != nil {
		t.Fatalf("名字自带 Schema 前缀时不该报错: %v", err)
	}
	if fromName != "[ERP].[dbo].[orders]" {
		t.Fatalf("名字里拆出的限定名 = %q", fromName)
	}
	for _, bad := range []*SchemaNode{
		{Name: "orders", Kind: SchemaTable},                           // 只有叶子名：没库、也没 Schema
		{Name: "", Kind: SchemaTable, Database: "ERP", Schema: "dbo"}, // 没对象名
		{Name: "dbo.orders", Kind: SchemaTable},                       // 没库
	} {
		if _, err := mssqlQualifiedTable(bad); err == nil {
			t.Fatalf("节点 %+v 缺定位信息，mssqlQualifiedTable 应当报错", bad)
		}
	}
}

func TestMSSQLIndexDesc(t *testing.T) {
	cases := []struct {
		typeDesc        string
		unique, primary bool
		keys, want      string
	}{
		{"CLUSTERED", false, true, "id", "主键 · 聚集 · (id)"},
		{"NONCLUSTERED", true, false, "a,b", "唯一 · 非聚集 · (a,b)"},
		{"NONCLUSTERED", false, false, "", "非聚集"},
	}
	for _, tc := range cases {
		if got := mssqlIndexDesc(tc.typeDesc, tc.unique, tc.primary, tc.keys); got != tc.want {
			t.Fatalf("mssqlIndexDesc(%q,%t,%t,%q) = %q, want %q", tc.typeDesc, tc.unique, tc.primary, tc.keys, got, tc.want)
		}
	}
}

// TestSchemaObjectIDLabelNamesItsScope 号的作用域要写在脸上：列是表内序号、
// 索引是表内序号、表与约束才是库内 object_id（§6.21.2）。
func TestSchemaObjectIDLabelNamesItsScope(t *testing.T) {
	for kind, want := range map[SchemaKind]string{
		SchemaTable:      "object_id",
		SchemaConstraint: "object_id",
		SchemaColumn:     "column_id（表内）",
		SchemaIndex:      "index_id（表内）",
		SchemaView:       "",
	} {
		if got := schemaObjectIDLabel(kind); got != want {
			t.Fatalf("schemaObjectIDLabel(%d) = %q, want %q", kind, got, want)
		}
	}
}

// ---------- 加载器层：脚本化驱动 ----------

var tableChildDriverID atomic.Uint64

// tableChildDriver 按「第几次查询」回不同的结果集，并把每条 SQL 与绑定值记下来。
// 对象树的目录 SQL 跑不了真库，把「发出去的是什么」钉住是唯一可核对的证据。
type tableChildDriver struct {
	mu    sync.Mutex
	calls []recordedCall
	sets  []scriptedResultSet
}

func (d *tableChildDriver) Open(string) (driver.Conn, error) { return &tableChildConn{driver: d}, nil }

func (d *tableChildDriver) record(query string, args []driver.NamedValue) int {
	values := make([]driver.Value, 0, len(args))
	for _, arg := range args {
		values = append(values, arg.Value)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, recordedCall{query: query, args: values})
	return len(d.calls) - 1
}

func (d *tableChildDriver) recorded() []recordedCall {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]recordedCall(nil), d.calls...)
}

type tableChildConn struct{ driver *tableChildDriver }

func (c *tableChildConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("prepare not supported")
}
func (c *tableChildConn) Close() error              { return nil }
func (c *tableChildConn) Begin() (driver.Tx, error) { return nil, fmt.Errorf("begin not supported") }

func (c *tableChildConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	index := c.driver.record(query, args)
	if index >= len(c.driver.sets) {
		return &scriptedRows{tracker: &scriptedRowsTracker{}}, nil
	}
	return &scriptedRows{sets: []scriptedResultSet{c.driver.sets[index]}, tracker: &scriptedRowsTracker{}}, nil
}

func openTableChildDB(t *testing.T, sets ...scriptedResultSet) (*tableChildDriver, *sql.DB) {
	t.Helper()
	drv := &tableChildDriver{sets: sets}
	name := fmt.Sprintf("sql-query-tablechild-%d", tableChildDriverID.Add(1))
	sql.Register(name, drv)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return drv, db
}

func ordersTableNode() *SchemaNode {
	return &SchemaNode{Name: "dbo.orders", Kind: SchemaTable, NodeType: "table", Database: "ERP", Schema: "dbo", Payload: "ERP"}
}

// TestLoadMSSQLTableChildrenReturnsFoldersAndFillsObjectID：展开表只回三个分类
// 文件夹（列/索引/约束各自懒加载），顺带把 object_id 填进表节点。
func TestLoadMSSQLTableChildrenReturnsFoldersAndFillsObjectID(t *testing.T) {
	drv, db := openTableChildDB(t, scriptedResultSet{
		columns: []string{"object_id"}, rows: [][]driver.Value{{int64(12345)}},
	})
	node := ordersTableNode()
	children, err := loadMSSQLTableChildren(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadMSSQLTableChildren: %v", err)
	}
	if len(children) != 4 {
		t.Fatalf("子节点数 = %d，期望 4 个分类文件夹", len(children))
	}
	if node.ObjectID != 12345 {
		t.Fatalf("表节点 ObjectID = %d，期望 12345", node.ObjectID)
	}
	queries := drv.recorded()
	if len(queries) != 1 {
		t.Fatalf("驱动器收到 %d 条查询，期望 1（取 object_id）", len(queries))
	}
	if !strings.Contains(queries[0].query, "[ERP].sys.objects") || !strings.Contains(queries[0].query, "s.name = @p1") {
		t.Fatalf("取 object_id 的 SQL 形状不对: %q", queries[0].query)
	}
	if len(queries[0].args) != 2 || queries[0].args[0] != "dbo" || queries[0].args[1] != "orders" {
		t.Fatalf("绑定值 = %v，期望 [dbo orders]", queries[0].args)
	}
}

// TestLoadMSSQLTableColumnsCarriesTypeAndNullability：列节点要带类型与可空，
// 且类型串是复用 mssqlColumnType 出来的那一份（与 DDL 导出同源）。
func TestLoadMSSQLTableColumnsCarriesTypeAndNullability(t *testing.T) {
	drv, db := openTableChildDB(t, scriptedResultSet{
		columns: []string{"name", "type", "max_length", "precision", "scale", "is_nullable", "column_id"},
		rows: [][]driver.Value{
			{"order_id", "int", int64(4), int64(10), int64(0), false, int64(1)},
			{"note", "nvarchar", int64(100), int64(0), int64(0), true, int64(2)},
			{"payload", "varchar", int64(-1), int64(0), int64(0), true, int64(3)},
		},
	})
	node := &SchemaNode{Name: "订单明细", Kind: SchemaTable, NodeType: "table", Database: "ERP", Schema: "dbo", Table: ""}
	node.Table = "订单明细"
	children, err := loadMSSQLTableColumns(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadMSSQLTableColumns: %v", err)
	}
	if len(children) != 3 {
		t.Fatalf("列数 = %d，期望 3", len(children))
	}
	wantDesc := []string{"int", "nvarchar(50) · 可空", "varchar(MAX) · 可空"}
	for i, child := range children {
		if child.Kind != SchemaColumn || child.NodeType != schemaNodeColumn {
			t.Fatalf("第 %d 列的 Kind/NodeType = %d/%q", i, child.Kind, child.NodeType)
		}
		if child.Desc != wantDesc[i] {
			t.Fatalf("第 %d 列的说明 = %q，期望 %q", i, child.Desc, wantDesc[i])
		}
		if child.Table != "订单明细" || child.Schema != "dbo" || child.Database != "ERP" {
			t.Fatalf("第 %d 列丢了定位三元组: %+v", i, child)
		}
	}
	if children[0].ObjectID != 1 || children[2].ObjectID != 3 {
		t.Fatalf("列号没进 ObjectID: %d / %d", children[0].ObjectID, children[2].ObjectID)
	}
	queries := drv.recorded()
	if len(queries) != 1 || !strings.Contains(queries[0].query, "[ERP].sys.columns") {
		t.Fatalf("列查询形状不对: %+v", queries)
	}
	if len(queries[0].args) != 2 || queries[0].args[0] != "dbo" || queries[0].args[1] != "订单明细" {
		t.Fatalf("列查询绑定值 = %v，期望 [dbo 订单明细]", queries[0].args)
	}
}

// TestLoadMSSQLTableIndexesAndConstraints：索引与约束各回各的形状。
func TestLoadMSSQLTableIndexesAndConstraints(t *testing.T) {
	drv, db := openTableChildDB(t,
		scriptedResultSet{
			columns: []string{"name", "type_desc", "is_unique", "is_primary_key", "index_id", "keys"},
			rows: [][]driver.Value{
				{"PK_orders", "CLUSTERED", true, true, int64(1), "order_id"},
				{"IX_orders_note", "NONCLUSTERED", false, false, int64(2), "note"},
			},
		},
		scriptedResultSet{
			columns: []string{"name", "kind", "object_id", "detail"},
			rows: [][]driver.Value{
				{"CK_note", "检查约束", int64(77), "([note] IS NOT NULL)"},
				{"FK_customer", "外键", int64(78), "→ dbo.customer"},
			},
		},
	)
	table := ordersTableNode()
	table.Table = "orders"

	indexes, err := loadMSSQLTableIndexes(context.Background(), db, table)
	if err != nil {
		t.Fatalf("loadMSSQLTableIndexes: %v", err)
	}
	if len(indexes) != 2 || indexes[0].Kind != SchemaIndex || indexes[0].NodeType != schemaNodeIndex {
		t.Fatalf("索引节点形状不对: %+v", indexes)
	}
	if indexes[0].Desc != "主键 · 聚集 · (order_id)" || indexes[1].Desc != "非聚集 · (note)" {
		t.Fatalf("索引说明 = %q / %q", indexes[0].Desc, indexes[1].Desc)
	}
	if indexes[1].ObjectID != 2 {
		t.Fatalf("index_id 没进 ObjectID: %d", indexes[1].ObjectID)
	}

	constraints, err := loadMSSQLTableConstraints(context.Background(), db, table)
	if err != nil {
		t.Fatalf("loadMSSQLTableConstraints: %v", err)
	}
	if len(constraints) != 2 || constraints[0].Kind != SchemaConstraint {
		t.Fatalf("约束节点形状不对: %+v", constraints)
	}
	if constraints[0].Desc != "检查约束 · ([note] IS NOT NULL)" || constraints[1].Desc != "外键 · → dbo.customer" {
		t.Fatalf("约束说明 = %q / %q", constraints[0].Desc, constraints[1].Desc)
	}
	if constraints[0].ObjectID != 77 {
		t.Fatalf("约束 object_id 没进 ObjectID: %d", constraints[0].ObjectID)
	}

	queries := drv.recorded()
	if len(queries) != 2 {
		t.Fatalf("驱动器收到 %d 条查询，期望 2", len(queries))
	}
	if !strings.Contains(queries[0].query, "FOR XML PATH") || !strings.Contains(queries[1].query, "sys.key_constraints") {
		t.Fatalf("索引/约束查询形状不对: %q / %q", queries[0].query, queries[1].query)
	}
	if !strings.Contains(queries[1].query, "UNION ALL") {
		t.Fatalf("约束查询应当把三类约束合起来: %q", queries[1].query)
	}
}

// TestLoadMSSQLTableChildrenRejectsIncompleteNode：定位信息不全时**不发查询**，
// 直接报错让界面上是「打开失败」而不是一张空表。
func TestLoadMSSQLTableChildrenRejectsIncompleteNode(t *testing.T) {
	drv, db := openTableChildDB(t)
	if _, err := loadMSSQLTableChildren(context.Background(), db, &SchemaNode{Name: "orders", Kind: SchemaTable, NodeType: "table"}); err == nil {
		t.Fatal("缺库/Schema 时应当报错")
	}
	if got := len(drv.recorded()); got != 0 {
		t.Fatalf("定位信息不全却发了 %d 条查询", got)
	}
}

// TestSchemaAllowsOnlyMSSQLToExpandTables 是「接线」这一层的闸门：同一份
// NodeType 白名单下，MSSQL 的表能拿到子节点，别的方言走 default 报错（不再是
// 静默「加载成功但 0 个子节点」）。
func TestSchemaAllowsOnlyMSSQLToExpandTables(t *testing.T) {
	v := newTestView()
	table := ordersTableNode()
	table.Connection = "ms"
	_, _, _, loadErr := v.loadNodeChildrenData(context.Background(), table, nil, schemaPage{})
	if loadErr == nil {
		t.Fatal("没有资产时不该报成功")
	}
	if !schemaNodeTypeLoadable("table") {
		t.Fatal("表节点应当可加载")
	}
}

// ---------- PostgreSQL 那一份（§6.21 一期第二切片） ----------

func TestPostgresIndexDescAndConstraintKind(t *testing.T) {
	for _, tc := range []struct {
		unique, primary bool
		keys, want      string
	}{
		{false, true, "order_id", "主键 · (order_id)"},
		{true, false, "a,b", "唯一 · (a,b)"},
		{false, false, "", ""},
	} {
		if got := postgresIndexDesc(tc.unique, tc.primary, tc.keys); got != tc.want {
			t.Fatalf("postgresIndexDesc(%t,%t,%q) = %q, want %q", tc.unique, tc.primary, tc.keys, got, tc.want)
		}
	}
	for _, tc := range []struct{ contype, want string }{
		{"p", "主键"},
		{"u", "唯一约束"},
		{"f", "外键"},
		{"c", "检查约束"},
		{"x", "排他约束"},
		{"t", "触发器约束"},
		{"?", "约束"},
	} {
		if got := postgresConstraintKind(tc.contype); got != tc.want {
			t.Fatalf("postgresConstraintKind(%q) = %q, want %q", tc.contype, got, tc.want)
		}
	}
}

// TestPostgresTableQualifierRejectsIncomplete：PG 的目录按「当前库 + Schema + 名字」定位，
// 少了 Schema 会跨 schema 读错表 ⇒ 宁可报错也不要发一条读错表的查询。
func TestPostgresTableQualifierRejectsIncomplete(t *testing.T) {
	schemaName, tableName, err := postgresTableQualifier(&SchemaNode{Name: "users", Schema: "public"})
	if err != nil || schemaName != "public" || tableName != "users" {
		t.Fatalf("qualifier = (%q,%q,%v)，期望 (public,users,nil)", schemaName, tableName, err)
	}
	for _, bad := range []*SchemaNode{
		{Name: "users"},    // 没 Schema
		{Schema: "public"}, // 没表名
		{Name: "dbo.users", Schema: "", NodeType: "table", Payload: ""}, // Payload 也空 ⇒ 仍缺 Schema
	} {
		if _, _, err := postgresTableQualifier(bad); err == nil {
			t.Fatalf("节点 %+v 缺定位信息，postgresTableQualifier 应当报错", bad)
		}
	}
}

// pgTableNode 造一个 PG 表节点：Schema 走 Schema 字段，名字是裸 relname（与
// loadPostgresRelations 的产出同形）。
func pgTableNode() *SchemaNode {
	return &SchemaNode{Name: "users", Kind: SchemaTable, NodeType: "table",
		Database: "app", Schema: "public", Payload: "public", Table: "users"}
}

func TestLoadPostgresTableChildrenReturnsFoldersAndFillsOID(t *testing.T) {
	drv, db := openTableChildDB(t, scriptedResultSet{
		columns: []string{"oid"}, rows: [][]driver.Value{{int64(16384)}},
	})
	node := pgTableNode()
	children, err := loadPostgresTableChildren(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadPostgresTableChildren: %v", err)
	}
	if len(children) != 4 {
		t.Fatalf("子节点数 = %d，期望 4 个分类文件夹", len(children))
	}
	if node.ObjectID != 16384 {
		t.Fatalf("表节点 ObjectID = %d，期望 16384", node.ObjectID)
	}
	queries := drv.recorded()
	if len(queries) != 1 {
		t.Fatalf("驱动器收到 %d 条查询，期望 1", len(queries))
	}
	if !strings.Contains(queries[0].query, "pg_catalog.pg_class") || !strings.Contains(queries[0].query, "n.nspname = $1") {
		t.Fatalf("取 oid 的 SQL 形状不对: %q", queries[0].query)
	}
	if len(queries[0].args) != 2 || queries[0].args[0] != "public" || queries[0].args[1] != "users" {
		t.Fatalf("绑定值 = %v，期望 [public users]", queries[0].args)
	}
}

func TestLoadPostgresTableColumnsFormatsTypeAndNullability(t *testing.T) {
	drv, db := openTableChildDB(t, scriptedResultSet{
		columns: []string{"name", "type", "notnull", "attnum", "default"},
		rows: [][]driver.Value{
			{"id", "integer", true, int64(1), "nextval('users_id_seq'::regclass)"},
			{"nick", "character varying(50)", false, int64(2), ""},
			{"meta", "jsonb", false, int64(3), "'{}'::jsonb"},
		},
	})
	node := pgTableNode()
	children, err := loadPostgresTableColumns(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadPostgresTableColumns: %v", err)
	}
	if len(children) != 3 {
		t.Fatalf("列数 = %d，期望 3", len(children))
	}
	wantDesc := []string{
		"integer · 默认 nextval('users_id_seq'::regclass)",
		"character varying(50) · 可空",
		"jsonb · 可空 · 默认 '{}'::jsonb",
	}
	for i, child := range children {
		if child.Kind != SchemaColumn || child.NodeType != schemaNodeColumn {
			t.Fatalf("第 %d 列的 Kind/NodeType = %d/%q", i, child.Kind, child.NodeType)
		}
		if child.Desc != wantDesc[i] {
			t.Fatalf("第 %d 列的说明 = %q，期望 %q", i, child.Desc, wantDesc[i])
		}
		if child.Table != "users" || child.Schema != "public" || child.Database != "app" {
			t.Fatalf("第 %d 列丢了定位三元组: %+v", i, child)
		}
	}
	if children[0].ObjectID != 1 || children[2].ObjectID != 3 {
		t.Fatalf("attnum 没进 ObjectID: %d / %d", children[0].ObjectID, children[2].ObjectID)
	}
	queries := drv.recorded()
	if len(queries) != 1 || !strings.Contains(queries[0].query, "pg_catalog.pg_attribute") ||
		!strings.Contains(queries[0].query, "format_type") {
		t.Fatalf("列查询形状不对: %+v", queries)
	}
	if len(queries[0].args) != 2 || queries[0].args[0] != "public" || queries[0].args[1] != "users" {
		t.Fatalf("列查询绑定值 = %v，期望 [public users]", queries[0].args)
	}
}

func TestLoadPostgresTableIndexesAndConstraints(t *testing.T) {
	drv, db := openTableChildDB(t,
		scriptedResultSet{
			columns: []string{"name", "unique", "primary", "oid", "keys"},
			rows: [][]driver.Value{
				{"users_pkey", true, true, int64(20001), "id"},
				{"users_nick_idx", false, false, int64(20002), "nick,id"},
			},
		},
		scriptedResultSet{
			columns: []string{"name", "contype", "def", "oid"},
			rows: [][]driver.Value{
				{"users_pkey", "p", "PRIMARY KEY (id)", int64(30001)},
				{"users_dept_fkey", "f", "FOREIGN KEY (dept_id) REFERENCES dept(id)", int64(30002)},
				{"users_nick_check", "c", "CHECK ((nick <> ''::text))", int64(30003)},
			},
		},
	)
	node := pgTableNode()

	indexes, err := loadPostgresTableIndexes(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadPostgresTableIndexes: %v", err)
	}
	if len(indexes) != 2 || indexes[0].Kind != SchemaIndex {
		t.Fatalf("索引节点形状不对: %+v", indexes)
	}
	if indexes[0].Desc != "主键 · (id)" || indexes[1].Desc != "(nick,id)" {
		t.Fatalf("索引说明 = %q / %q", indexes[0].Desc, indexes[1].Desc)
	}
	if indexes[1].ObjectID != 20002 {
		t.Fatalf("索引 oid 没进 ObjectID: %d", indexes[1].ObjectID)
	}

	constraints, err := loadPostgresTableConstraints(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadPostgresTableConstraints: %v", err)
	}
	if len(constraints) != 3 || constraints[0].Kind != SchemaConstraint {
		t.Fatalf("约束节点形状不对: %+v", constraints)
	}
	wantDesc := []string{
		"检查约束 · CHECK ((nick <> ''::text))",
		"外键 · FOREIGN KEY (dept_id) REFERENCES dept(id)",
		"主键 · PRIMARY KEY (id)",
	}
	for _, want := range wantDesc {
		found := false
		for _, child := range constraints {
			if child.Desc == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("约束说明里缺 %q：%+v", want, constraints)
		}
	}
	if constraints[0].ObjectID == 0 {
		t.Fatal("约束 oid 没进 ObjectID")
	}

	queries := drv.recorded()
	if len(queries) != 2 {
		t.Fatalf("驱动器收到 %d 条查询，期望 2", len(queries))
	}
	if !strings.Contains(queries[0].query, "unnest(i.indkey)") || !strings.Contains(queries[1].query, "pg_constraint") {
		t.Fatalf("索引/约束查询形状不对: %q / %q", queries[0].query, queries[1].query)
	}
}

// TestTableChildrenDispatchIsWired 是**接线闸门**：钉住「哪一家的哪一类节点接的是哪颗
// 加载器」。为什么用源码扫描而不是行为断言——loadNodeChildrenData 要先拨号再分发
// （metadataDBFor 在前），离线点不着那四行，而删掉一个 case 的症状是界面上「打开失败」，
// 只有真机能看出来。先例：primary_ink_gate_test.go 也是源码扫描。
//
// 它的**边界**要写清：只证明接线文本在，不证明加载器行为对——行为由各自的驱动闸门负责；
// 也不防「case 里换了别的加载器」以外的逻辑改动（那要真机或新的注入点）。
func TestTableChildrenDispatchIsWired(t *testing.T) {
	raw, err := os.ReadFile("view.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	pairs := []struct{ dialect, caseText, loader, args string }{
		{"SQL Server", `case "table":`, "loadMSSQLTableChildren", ""},
		{"SQL Server", "case schemaNodeColumns:", "loadMSSQLTableColumns", ""},
		{"SQL Server", "case schemaNodeIndexes:", "loadMSSQLTableIndexes", ""},
		{"SQL Server", "case schemaNodeConstraints:", "loadMSSQLTableConstraints", ""},
		{"PostgreSQL", `case "table":`, "loadPostgresTableChildren", ""},
		{"PostgreSQL", "case schemaNodeColumns:", "loadPostgresTableColumns", ""},
		{"PostgreSQL", "case schemaNodeIndexes:", "loadPostgresTableIndexes", ""},
		{"PostgreSQL", "case schemaNodeConstraints:", "loadPostgresTableConstraints", ""},
		{"MySQL", `case "table":`, "loadMySQLTableChildren", ""},
		{"MySQL", "case schemaNodeColumns:", "loadMySQLTableColumns", ""},
		{"MySQL", "case schemaNodeIndexes:", "loadMySQLTableIndexes", ""},
		{"MySQL", "case schemaNodeConstraints:", "loadMySQLTableConstraints", ""},
		{"Oracle", `case "table":`, "loadOracleTableChildren", ""},
		// 二期 B 档第二批（分区）：四家的表下都多了一档，接错了在界面上是「打开失败」。
		{"SQL Server", "case schemaNodePartitions:", "loadMSSQLTablePartitions", ""},
		{"Oracle", "case schemaNodePartitions:", "loadOracleTablePartitions", ""},
		{"MySQL", "case schemaNodePartitions:", "loadMySQLTablePartitions", ""},
		// PG 的分区装载器多一个 major 形参（能力表分档），args 单独给。
		{"PostgreSQL", "case schemaNodePartitions:", "loadPostgresTablePartitions", ", v.serverMajorFor(p)"},
		{"Oracle", "case schemaNodeColumns:", "loadOracleTableColumns", ""},
		{"Oracle", "case schemaNodeIndexes:", "loadOracleTableIndexes", ""},
		{"Oracle", "case schemaNodeConstraints:", "loadOracleTableConstraints", ""},
	}
	for _, pair := range pairs {
		pattern := pair.caseText + "\n\t\t\tchildren, err = " + pair.loader + "(ctx, db, node" + pair.args + ")"
		if !strings.Contains(source, pattern) {
			t.Fatalf("%s 的 %s 没接到 %s（源码里找不到 %q）", pair.dialect, pair.caseText, pair.loader, pattern)
		}
	}
}

// ---------- MySQL 那一份（§6.21 一期第三切片） ----------

func TestMySQLColumnDesc(t *testing.T) {
	for _, tc := range []struct {
		columnType, nullable, def, extra, want string
	}{
		{"int(11)", "NO", "", "auto_increment", "int(11) · 自增"},
		{"varchar(50)", "YES", "", "", "varchar(50) · 可空"},
		{"timestamp", "NO", "CURRENT_TIMESTAMP", "DEFAULT_GENERATED on update CURRENT_TIMESTAMP", "timestamp · 默认 CURRENT_TIMESTAMP · 更新时刷新"},
		{"enum('a','b')", "YES", "a", "", "enum('a','b') · 可空 · 默认 a"},
	} {
		if got := mysqlColumnDesc(tc.columnType, tc.nullable, tc.def, tc.extra); got != tc.want {
			t.Fatalf("mysqlColumnDesc(%q,%q,%q,%q) = %q, want %q", tc.columnType, tc.nullable, tc.def, tc.extra, got, tc.want)
		}
	}
}

func TestMySQLIndexDescAndConstraintKind(t *testing.T) {
	for _, tc := range []struct {
		name, indexType string
		unique          bool
		keys, want      string
	}{
		{"PRIMARY", "BTREE", true, "id", "主键 · (id)"},
		{"idx_nick", "BTREE", false, "nick", "(nick)"},
		{"uq_code", "BTREE", true, "code", "唯一 · (code)"},
		{"ft_body", "FULLTEXT", false, "body", "全文 · (body)"},
		{"sp_geo", "SPATIAL", false, "geo", "空间 · (geo)"},
	} {
		if got := mysqlIndexDesc(tc.name, tc.unique, tc.indexType, tc.keys); got != tc.want {
			t.Fatalf("mysqlIndexDesc(%q,%t,%q,%q) = %q, want %q", tc.name, tc.unique, tc.indexType, tc.keys, got, tc.want)
		}
	}
	for _, tc := range []struct{ contype, want string }{
		{"PRIMARY KEY", "主键"},
		{"UNIQUE", "唯一约束"},
		{"FOREIGN KEY", "外键"},
		{"CHECK", "检查约束"},
		{"?", "约束"},
	} {
		if got := mysqlConstraintKind(tc.contype); got != tc.want {
			t.Fatalf("mysqlConstraintKind(%q) = %q, want %q", tc.contype, got, tc.want)
		}
	}
}

// TestMySQLTableQualifierRejectsIncomplete：MySQL 的目录按 (库, 表) 定位（没有 Schema 段）——
// 缺任一段就不发查询；另外**展开表不发任何探测查询**（MySQL 没有 object_id 可取）。
func TestMySQLTableQualifierRejectsIncomplete(t *testing.T) {
	database, tableName, err := mysqlTableQualifier(&SchemaNode{Name: "orders", Database: "shop", Table: "orders"})
	if err != nil || database != "shop" || tableName != "orders" {
		t.Fatalf("qualifier = (%q,%q,%v)，期望 (shop,orders,nil)", database, tableName, err)
	}
	// Table 为空时用 Name 兜底（树里种出来的节点两处都有，动作层造的只有 Name）。
	if _, name, err := mysqlTableQualifier(&SchemaNode{Name: "orders", Database: "shop"}); err != nil || name != "orders" {
		t.Fatalf("Name 兜底失败: name=%q err=%v", name, err)
	}
	for _, bad := range []*SchemaNode{
		{Name: "orders"},   // 没库
		{Database: "shop"}, // 既没有 Table 也没有 Name ⇒ 没表名
	} {
		if _, _, err := mysqlTableQualifier(bad); err == nil {
			t.Fatalf("节点 %+v 缺定位信息，mysqlTableQualifier 应当报错", bad)
		}
	}

	drv, db := openTableChildDB(t)
	if _, err := loadMySQLTableChildren(context.Background(), db, &SchemaNode{Name: "orders", Database: "shop", Table: "orders"}); err != nil {
		t.Fatalf("loadMySQLTableChildren: %v", err)
	}
	if got := len(drv.recorded()); got != 0 {
		t.Fatalf("展开 MySQL 表发了 %d 条查询，期望 0（没有 object_id 可探）", got)
	}
}

func TestLoadMySQLTableColumnsCarriesTypeNullabilityAndExtra(t *testing.T) {
	drv, db := openTableChildDB(t, scriptedResultSet{
		columns: []string{"name", "type", "nullable", "ordinal", "default", "extra"},
		rows: [][]driver.Value{
			{"id", "int(11)", "NO", int64(1), "", "auto_increment"},
			{"nick", "varchar(50)", "YES", int64(2), "", ""},
			{"created", "timestamp", "NO", int64(3), "CURRENT_TIMESTAMP", "DEFAULT_GENERATED"},
		},
	})
	node := &SchemaNode{Name: "orders", Kind: SchemaTable, NodeType: "table",
		Database: "shop", Payload: "shop", Table: "orders"}
	children, err := loadMySQLTableColumns(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadMySQLTableColumns: %v", err)
	}
	if len(children) != 3 {
		t.Fatalf("列数 = %d，期望 3", len(children))
	}
	wantDesc := []string{"int(11) · 自增", "varchar(50) · 可空", "timestamp · 默认 CURRENT_TIMESTAMP"}
	for i, child := range children {
		if child.Kind != SchemaColumn || child.NodeType != schemaNodeColumn {
			t.Fatalf("第 %d 列的 Kind/NodeType = %d/%q", i, child.Kind, child.NodeType)
		}
		if child.Desc != wantDesc[i] {
			t.Fatalf("第 %d 列的说明 = %q，期望 %q", i, child.Desc, wantDesc[i])
		}
		if child.Table != "orders" || child.Database != "shop" {
			t.Fatalf("第 %d 列丢了定位信息: %+v", i, child)
		}
	}
	if children[0].ObjectID != 1 || children[2].ObjectID != 3 {
		t.Fatalf("ORDINAL_POSITION 没进 ObjectID: %d / %d", children[0].ObjectID, children[2].ObjectID)
	}
	queries := drv.recorded()
	if len(queries) != 1 || !strings.Contains(queries[0].query, "information_schema.COLUMNS") {
		t.Fatalf("列查询形状不对: %+v", queries)
	}
	if len(queries[0].args) != 2 || queries[0].args[0] != "shop" || queries[0].args[1] != "orders" {
		t.Fatalf("列查询绑定值 = %v，期望 [shop orders]", queries[0].args)
	}
}

// TestLoadMySQLTableIndexesAggregatesPerIndex：STATISTICS 是**一行一列**，加载器要按
// 索引名聚合（顺序按 INDEX_NAME），主键认 `PRIMARY` 这个名字。
func TestLoadMySQLTableIndexesAggregatesPerIndex(t *testing.T) {
	drv, db := openTableChildDB(t, scriptedResultSet{
		columns: []string{"name", "non_unique", "seq", "column", "type"},
		rows: [][]driver.Value{
			{"PRIMARY", int64(0), int64(1), "id", "BTREE"},
			{"idx_nick", int64(1), int64(1), "nick", "BTREE"},
			{"idx_nick", int64(1), int64(2), "id", "BTREE"},
			{"ft_body", int64(1), int64(1), "body", "FULLTEXT"},
		},
	})
	node := &SchemaNode{Name: "orders", Kind: SchemaTable, NodeType: "table",
		Database: "shop", Payload: "shop", Table: "orders"}
	children, err := loadMySQLTableIndexes(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadMySQLTableIndexes: %v", err)
	}
	if len(children) != 3 {
		t.Fatalf("索引数 = %d，期望 3（一行一列要聚合成一条）", len(children))
	}
	wantDesc := []string{"主键 · (id)", "(nick,id)", "全文 · (body)"}
	wantName := []string{"PRIMARY", "idx_nick", "ft_body"}
	for i, child := range children {
		if child.Name != wantName[i] || child.Desc != wantDesc[i] {
			t.Fatalf("第 %d 条索引 = %q/%q，期望 %q/%q", i, child.Name, child.Desc, wantName[i], wantDesc[i])
		}
		if child.Kind != SchemaIndex || child.NodeType != schemaNodeIndex {
			t.Fatalf("第 %d 条的 Kind/NodeType = %d/%q", i, child.Kind, child.NodeType)
		}
	}
	if children[0].ObjectID != 0 {
		t.Fatalf("MySQL 没有索引编号，ObjectID 应当是 0，实际 %d", children[0].ObjectID)
	}
	queries := drv.recorded()
	if len(queries) != 1 || !strings.Contains(queries[0].query, "information_schema.STATISTICS") {
		t.Fatalf("索引查询形状不对: %+v", queries)
	}
}

// TestLoadMySQLTableConstraintsDoesNotTouchCheckConstraints：约束只查 TABLE_CONSTRAINTS
// （5.7 就有），**不查 CHECK_CONSTRAINTS**（8.0 才有的表，5.7 上会直接报「表不存在」）。
func TestLoadMySQLTableConstraintsDoesNotTouchCheckConstraints(t *testing.T) {
	drv, db := openTableChildDB(t, scriptedResultSet{
		columns: []string{"name", "type", "detail"},
		rows: [][]driver.Value{
			{"orders_ibfk_1", "FOREIGN KEY", "dept_id→dept(id)"},
			{"PRIMARY", "PRIMARY KEY", ""},
			{"uq_code", "UNIQUE", ""},
		},
	})
	node := &SchemaNode{Name: "orders", Kind: SchemaTable, NodeType: "table",
		Database: "shop", Payload: "shop", Table: "orders"}
	children, err := loadMySQLTableConstraints(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadMySQLTableConstraints: %v", err)
	}
	if len(children) != 3 {
		t.Fatalf("约束数 = %d，期望 3", len(children))
	}
	wantDesc := map[string]string{
		"PRIMARY":       "主键",
		"uq_code":       "唯一约束",
		"orders_ibfk_1": "外键 · dept_id→dept(id)",
	}
	for _, child := range children {
		if child.Kind != SchemaConstraint {
			t.Fatalf("约束节点形状不对: %+v", child)
		}
		if want := wantDesc[child.Name]; child.Desc != want {
			t.Fatalf("约束 %q 的说明 = %q，期望 %q", child.Name, child.Desc, want)
		}
	}
	queries := drv.recorded()
	if len(queries) != 1 {
		t.Fatalf("驱动器收到 %d 条查询，期望 1", len(queries))
	}
	if !strings.Contains(queries[0].query, "information_schema.TABLE_CONSTRAINTS") {
		t.Fatalf("约束查询没走 TABLE_CONSTRAINTS: %q", queries[0].query)
	}
	if strings.Contains(queries[0].query, "CHECK_CONSTRAINTS") {
		t.Fatalf("约束查询碰了 8.0 才有的 CHECK_CONSTRAINTS（5.7 上会报「表不存在」）: %q", queries[0].query)
	}
	if !strings.Contains(queries[0].query, "GROUP_CONCAT") || !strings.Contains(queries[0].query, "KEY_COLUMN_USAGE") {
		t.Fatalf("外键详情没走 KEY_COLUMN_USAGE＋GROUP_CONCAT: %q", queries[0].query)
	}
}

// ---------- Oracle 那一份（§6.21 一期第四切片，最后一家） ----------

func TestOracleColumnType(t *testing.T) {
	for _, tc := range []struct {
		dataType                                 string
		dataLength, charLength, precision, scale int64
		want                                     string
	}{
		{"VARCHAR2", 100, 100, 0, 0, "VARCHAR2(100)"},
		{"VARCHAR2", 4000, 1000, 0, 0, "VARCHAR2(1000)"},
		{"NVARCHAR2", 80, 40, 0, 0, "NVARCHAR2(40)"},
		{"CHAR", 10, 10, 0, 0, "CHAR(10)"},
		{"NUMBER", 22, 0, 10, 0, "NUMBER(10)"},
		{"NUMBER", 22, 0, 10, 2, "NUMBER(10,2)"},
		{"NUMBER", 22, 0, 0, 0, "NUMBER"},
		{"DATE", 7, 0, 0, 0, "DATE"},
		{"TIMESTAMP(6)", 11, 0, 0, 6, "TIMESTAMP(6)"},
		{"CLOB", 4000, 0, 0, 0, "CLOB"},
	} {
		if got := oracleColumnType(tc.dataType, tc.dataLength, tc.charLength, tc.precision, tc.scale); got != tc.want {
			t.Fatalf("oracleColumnType(%q,%d,%d,%d,%d) = %q, want %q", tc.dataType, tc.dataLength, tc.charLength, tc.precision, tc.scale, got, tc.want)
		}
	}
}

func TestOracleIndexDescAndConstraintKind(t *testing.T) {
	for _, tc := range []struct {
		uniqueness, indexType, keys, want string
	}{
		{"UNIQUE", "NORMAL", "ORDER_ID", "唯一 · (ORDER_ID)"},
		{"NONUNIQUE", "NORMAL", "NOTE", "(NOTE)"},
		{"NONUNIQUE", "BITMAP", "FLAG", "BITMAP · (FLAG)"},
	} {
		if got := oracleIndexDesc(tc.uniqueness, tc.indexType, tc.keys); got != tc.want {
			t.Fatalf("oracleIndexDesc(%q,%q,%q) = %q, want %q", tc.uniqueness, tc.indexType, tc.keys, got, tc.want)
		}
	}
	for _, tc := range []struct{ contype, want string }{
		{"P", "主键"},
		{"U", "唯一约束"},
		{"R", "外键"},
		{"C", "检查约束"},
		{"V", "约束 V"},
	} {
		if got := oracleConstraintKind(tc.contype); got != tc.want {
			t.Fatalf("oracleConstraintKind(%q) = %q, want %q", tc.contype, got, tc.want)
		}
	}
}

// TestOracleTableQualifierRejectsIncomplete：OWNER 在 Schema 格上（兜底 Payload），
// 缺任一段都不发查询。
func TestOracleTableQualifierRejectsIncomplete(t *testing.T) {
	owner, tableName, err := oracleTableQualifier(&SchemaNode{Name: "ORDERS", Schema: "SCOTT", Table: "ORDERS"})
	if err != nil || owner != "SCOTT" || tableName != "ORDERS" {
		t.Fatalf("qualifier = (%q,%q,%v)，期望 (SCOTT,ORDERS,nil)", owner, tableName, err)
	}
	if owner, _, err := oracleTableQualifier(&SchemaNode{Name: "ORDERS", Payload: "HR", Schema: ""}); err != nil || owner != "HR" {
		t.Fatalf("Payload 兜底失败: owner=%q err=%v", owner, err)
	}
	for _, bad := range []*SchemaNode{
		{Name: "ORDERS"},  // 没 OWNER
		{Schema: "SCOTT"}, // 既没有 Table 也没有 Name
	} {
		if _, _, err := oracleTableQualifier(bad); err == nil {
			t.Fatalf("节点 %+v 缺定位信息，oracleTableQualifier 应当报错", bad)
		}
	}
}

func TestLoadOracleTableChildrenReturnsFoldersAndFillsObjectID(t *testing.T) {
	drv, db := openTableChildDB(t, scriptedResultSet{
		columns: []string{"object_id"}, rows: [][]driver.Value{{int64(7788)}},
	})
	node := &SchemaNode{Name: "ORDERS", Kind: SchemaTable, NodeType: "table", Schema: "SCOTT", Payload: "SCOTT", Table: "ORDERS"}
	children, err := loadOracleTableChildren(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadOracleTableChildren: %v", err)
	}
	if len(children) != 4 {
		t.Fatalf("子节点数 = %d，期望 4", len(children))
	}
	if node.ObjectID != 7788 {
		t.Fatalf("表节点 ObjectID = %d，期望 7788", node.ObjectID)
	}
	queries := drv.recorded()
	if len(queries) != 1 || !strings.Contains(queries[0].query, "ALL_OBJECTS") {
		t.Fatalf("取 object_id 的 SQL 形状不对: %+v", queries)
	}
	if len(queries[0].args) != 2 || queries[0].args[0] != "SCOTT" || queries[0].args[1] != "ORDERS" {
		t.Fatalf("绑定值 = %v，期望 [SCOTT ORDERS]", queries[0].args)
	}
}

func TestLoadOracleTableColumnsTypeNullabilityAndDefault(t *testing.T) {
	drv, db := openTableChildDB(t, scriptedResultSet{
		columns: []string{"name", "type", "data_length", "char_length", "precision", "scale", "nullable", "column_id", "default"},
		rows: [][]driver.Value{
			{"ORDER_ID", "NUMBER", int64(22), nil, int64(10), int64(0), "N", int64(1), nil},
			{"NOTE", "VARCHAR2", int64(400), int64(100), nil, nil, "Y", int64(2), "'无备注'"},
			{"CREATED", "DATE", int64(7), nil, nil, nil, "N", int64(3), "SYSDATE"},
		},
	})
	node := &SchemaNode{Name: "ORDERS", Kind: SchemaTable, NodeType: "table", Schema: "SCOTT", Payload: "SCOTT", Table: "ORDERS"}
	children, err := loadOracleTableColumns(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadOracleTableColumns: %v", err)
	}
	if len(children) != 3 {
		t.Fatalf("列数 = %d，期望 3", len(children))
	}
	wantDesc := []string{"NUMBER(10)", "VARCHAR2(100) · 可空 · 默认 '无备注'", "DATE · 默认 SYSDATE"}
	for i, child := range children {
		if child.Desc != wantDesc[i] {
			t.Fatalf("第 %d 列的说明 = %q，期望 %q", i, child.Desc, wantDesc[i])
		}
		if child.Kind != SchemaColumn || child.Table != "ORDERS" || child.Schema != "SCOTT" {
			t.Fatalf("第 %d 列的形状不对: %+v", i, child)
		}
	}
	if children[0].ObjectID != 1 || children[2].ObjectID != 3 {
		t.Fatalf("COLUMN_ID 没进 ObjectID: %d / %d", children[0].ObjectID, children[2].ObjectID)
	}
	queries := drv.recorded()
	if len(queries) != 1 || !strings.Contains(queries[0].query, "ALL_TAB_COLUMNS") {
		t.Fatalf("列查询形状不对: %+v", queries)
	}
}

// TestLoadOracleTableIndexesAndConstraints：索引与约束各自两查一拼（键列/列名在
// `ALL_IND_COLUMNS`／`ALL_CONS_COLUMNS` 里，按键位聚合）。
func TestLoadOracleTableIndexesAndConstraints(t *testing.T) {
	drv, db := openTableChildDB(t,
		scriptedResultSet{ // ALL_IND_COLUMNS
			columns: []string{"index", "column"},
			rows: [][]driver.Value{
				{"PK_ORDERS", "ORDER_ID"},
				{"IX_ORDERS_NOTE", "NOTE"},
				{"IX_ORDERS_NOTE", "ORDER_ID"},
			},
		},
		scriptedResultSet{ // ALL_INDEXES
			columns: []string{"index", "uniqueness", "type"},
			rows: [][]driver.Value{
				{"IX_ORDERS_NOTE", "NONUNIQUE", "NORMAL"},
				{"PK_ORDERS", "UNIQUE", "NORMAL"},
			},
		},
		scriptedResultSet{ // ALL_CONS_COLUMNS
			columns: []string{"constraint", "column"},
			rows: [][]driver.Value{
				{"CK_NOTE", "NOTE"},
				{"FK_DEPT", "DEPT_ID"},
			},
		},
		scriptedResultSet{ // ALL_CONSTRAINTS（含自连接带出的被引用表）
			columns: []string{"name", "type", "condition", "ref_table"},
			rows: [][]driver.Value{
				{"CK_NOTE", "C", "NOTE IS NOT NULL", nil},
				{"FK_DEPT", "R", nil, "DEPT"},
			},
		},
	)
	node := &SchemaNode{Name: "ORDERS", Kind: SchemaTable, NodeType: "table", Schema: "SCOTT", Payload: "SCOTT", Table: "ORDERS"}

	indexes, err := loadOracleTableIndexes(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadOracleTableIndexes: %v", err)
	}
	if len(indexes) != 2 {
		t.Fatalf("索引数 = %d，期望 2", len(indexes))
	}
	// ALL_INDEXES 按名字排序：IX_ORDERS_NOTE 在前。
	if indexes[0].Name != "IX_ORDERS_NOTE" || indexes[0].Desc != "(NOTE,ORDER_ID)" {
		t.Fatalf("第 0 条索引 = %q/%q", indexes[0].Name, indexes[0].Desc)
	}
	if indexes[1].Name != "PK_ORDERS" || indexes[1].Desc != "唯一 · (ORDER_ID)" {
		t.Fatalf("第 1 条索引 = %q/%q", indexes[1].Name, indexes[1].Desc)
	}

	constraints, err := loadOracleTableConstraints(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadOracleTableConstraints: %v", err)
	}
	if len(constraints) != 2 {
		t.Fatalf("约束数 = %d，期望 2", len(constraints))
	}
	wantDesc := map[string]string{
		"CK_NOTE": "检查约束 · (NOTE)",
		"FK_DEPT": "外键 · DEPT_ID → DEPT",
	}
	for _, child := range constraints {
		if child.Kind != SchemaConstraint {
			t.Fatalf("约束节点形状不对: %+v", child)
		}
		if want := wantDesc[child.Name]; child.Desc != want {
			t.Fatalf("约束 %q 的说明 = %q，期望 %q", child.Name, child.Desc, want)
		}
	}

	queries := drv.recorded()
	if len(queries) != 4 {
		t.Fatalf("驱动器收到 %d 条查询，期望 4", len(queries))
	}
	if !strings.Contains(queries[0].query, "ALL_IND_COLUMNS") || !strings.Contains(queries[2].query, "ALL_CONS_COLUMNS") {
		t.Fatalf("键列/列名查询形状不对: %q / %q", queries[0].query, queries[2].query)
	}
	if !strings.Contains(queries[3].query, "LEFT JOIN ALL_CONSTRAINTS") {
		t.Fatalf("外键的被引用表没走自连接: %q", queries[3].query)
	}
	if len(queries[1].args) != 2 || queries[1].args[0] != "SCOTT" || queries[1].args[1] != "ORDERS" {
		t.Fatalf("索引查询绑定值 = %v，期望 [SCOTT ORDERS]", queries[1].args)
	}
}
