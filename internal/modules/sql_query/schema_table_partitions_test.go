package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"strings"
	"testing"
)

// §6.21 二期 B 档第二批（分区）的闸门。三层与第一批（触发器/序列）同形：
//
//	① 纯函数：三条「翻成人话」的翻译器——Oracle 的内部字面量、MSSQL 的边界方向、
//	   MySQL 的「方式 · 边界」。翻译错的症状是**读反**（RANGE LEFT/RIGHT 搞混）或
//	   露出一串 SQL 源码，界面上都不报错；
//	② 脚本化驱动：四个装载器各一条——查询形状、绑定值、节点形状，外加 PG 的能力表
//	   短路（这台服务器不到 10 就**一条查询都不发**，不是发出去等报错）；
//	③ 接线扫描在 `TestTableChildrenDispatchIsWired`（已补四行），不在这里重复。

// TestMSSQLPartitionBoundaryText：`boundary_value_on_right` 决定边界值是区间**起点**
// 还是**终点**。不写清方向，用户看到 `2024-01-01` 会按自己习惯的那一种读，一半的库上读反。
func TestMSSQLPartitionBoundaryText(t *testing.T) {
	cases := []struct {
		boundary   sql.NullString
		valueRight sql.NullBool
		want       string
	}{
		{sql.NullString{}, sql.NullBool{}, "无边界值（第一区）"},
		// 第一区左连接不到 prv，边界是空串也是同一档。
		{sql.NullString{String: "   ", Valid: true}, sql.NullBool{Bool: true, Valid: true}, "无边界值（第一区）"},
		{sql.NullString{String: " 2024-01-01 ", Valid: true}, sql.NullBool{Bool: true, Valid: true}, "边界 2024-01-01（区间起点）"},
		{sql.NullString{String: "100", Valid: true}, sql.NullBool{Bool: false, Valid: true}, "边界 100（区间终点）"},
		// 左连接不到分区函数时 boundary_value_on_right 是 NULL：按 RANGE LEFT（终点）读，
		// 与 SQL Server 自己的默认值一致。
		{sql.NullString{String: "100", Valid: true}, sql.NullBool{}, "边界 100（区间终点）"},
	}
	for _, tc := range cases {
		if got := mssqlPartitionBoundaryText(tc.boundary, tc.valueRight); got != tc.want {
			t.Fatalf("mssqlPartitionBoundaryText(%+v, %+v) = %q, want %q", tc.boundary, tc.valueRight, got, tc.want)
		}
	}
}

// TestOracleHighValueText：`ALL_TAB_PARTITIONS.HIGH_VALUE` 是 Oracle 的内部字面量形态。
// 翻不动的**原样交回**——猜错比不猜更坏（§6.21.26 那条「宁可不猜」的同一条）。
func TestOracleHighValueText(t *testing.T) {
	cases := []struct{ raw, want string }{
		{"", ""},
		{"   ", ""},
		{"MAXVALUE", "MAXVALUE"},
		{" MAXVALUE ", "MAXVALUE"},
		{"DEFAULT", "DEFAULT"},
		{"TO_DATE(' 2024-01-01 00:00:00', 'SYYYY-MM-DD HH24:MI:SS', 'NLS_CALENDAR=GREGORIAN')", "2024-01-01 00:00:00"},
		{"TO_TIMESTAMP(' 2024-01-01 00:00:00.000000', 'SYYYY-MM-DD HH24:MI:SS.FF', 'NLS_CALENDAR=GREGORIAN')", "2024-01-01 00:00:00.000000"},
		{"100", "100"},
		{"'X'", "'X'"},
		// 只认第一个引号段：格式串缺了也能拿到日期那一半。
		{"TO_DATE('2024-01-01')", "2024-01-01"},
		// 半截的（引号只开不收）原样交回，不许 panic 也不许猜。
		{"TO_DATE('2024-01-01", "TO_DATE('2024-01-01"},
		{"TO_DATE(", "TO_DATE("},
	}
	for _, tc := range cases {
		if got := oracleHighValueText(tc.raw); got != tc.want {
			t.Fatalf("oracleHighValueText(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

// TestMySQLPartitionDescText：MySQL 的边界写在 `PARTITION_DESCRIPTION` 里，
// HASH/KEY 那两档没有边界描述，只写方式。
func TestMySQLPartitionDescText(t *testing.T) {
	cases := []struct {
		method string
		desc   sql.NullString
		want   string
	}{
		{"RANGE", sql.NullString{String: "100", Valid: true}, "RANGE · 边界 100"},
		{"RANGE", sql.NullString{String: " 100 ", Valid: true}, "RANGE · 边界 100"},
		{"HASH", sql.NullString{}, "HASH"},
		{"KEY", sql.NullString{String: "", Valid: true}, "KEY"},
	}
	for _, tc := range cases {
		if got := mysqlPartitionDescText(tc.method, tc.desc); got != tc.want {
			t.Fatalf("mysqlPartitionDescText(%q, %+v) = %q, want %q", tc.method, tc.desc, got, tc.want)
		}
	}
}

// TestLoadMSSQLTablePartitions：两条查询——先按 (Schema, 表) 补 object_id，再按它列分区。
// 目录 SQL 里三张表名就是方案点名的三张（`sys.partitions` / `sys.partition_schemes` /
// `sys.partition_range_values`），另加 `i.index_id IN (0, 1)`：非聚集索引各有一份自己的
// 分区行，不滤的话同一张表的分区会翻好几倍。
func TestLoadMSSQLTablePartitions(t *testing.T) {
	drv, db := openTableChildDB(t,
		scriptedResultSet{columns: []string{"object_id"}, rows: [][]driver.Value{{int64(7)}}},
		scriptedResultSet{
			columns: []string{"number", "boundary", "value_right"},
			rows: [][]driver.Value{
				{int64(1), nil, true},
				{int64(2), "2024-01-01", true},
			},
		})
	node := &SchemaNode{Name: "dbo.orders", Kind: SchemaTable, NodeType: "table", Database: "ERP", Schema: "dbo", Table: "orders", Payload: "ERP"}

	children, err := loadMSSQLTablePartitions(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadMSSQLTablePartitions: %v", err)
	}
	calls := drv.recorded()
	if len(calls) != 2 {
		t.Fatalf("驱动器收到 %d 条查询，期望 2（object_id 补查 + 分区查询）：%+v", len(calls), calls)
	}
	if !strings.Contains(calls[0].query, "[ERP].sys.objects") {
		t.Fatalf("第一条不是 object_id 补查：%s", calls[0].query)
	}
	call := calls[1]
	for _, fragment := range []string{"[ERP].sys.partitions", "[ERP].sys.partition_schemes", "[ERP].sys.partition_range_values", "i.index_id IN (0, 1)", "ORDER BY p.partition_number"} {
		if !strings.Contains(call.query, fragment) {
			t.Fatalf("MSSQL 分区查询缺 %q：\n%s", fragment, call.query)
		}
	}
	if len(call.args) != 1 || call.args[0] != driver.Value(int64(7)) {
		t.Fatalf("MSSQL 分区查询绑定值 = %v, want [7]（object_id）", call.args)
	}
	if len(children) != 2 {
		t.Fatalf("分区数 = %d，期望 2：%+v", len(children), children)
	}
	if children[0].Name != "第 1 区" || children[0].Desc != "无边界值（第一区）" {
		t.Fatalf("第一区那一行 = %q / %q", children[0].Name, children[0].Desc)
	}
	if children[1].Name != "第 2 区" || children[1].Desc != "边界 2024-01-01（区间起点）" {
		t.Fatalf("第二区那一行 = %q / %q", children[1].Name, children[1].Desc)
	}
	for _, child := range children {
		if child.Kind != SchemaPartition || child.NodeType != schemaNodePartition {
			t.Fatalf("分区行的 Kind/NodeType = %d/%q，期望 SchemaPartition/%q", child.Kind, child.NodeType, schemaNodePartition)
		}
		if child.Table != "orders" || child.Schema != "dbo" || child.Database != "ERP" {
			t.Fatalf("分区行丢了定位三元组：%+v", child)
		}
	}
}

// TestLoadOracleTablePartitions：一条查询，属主/表名各绑一格；HIGH_VALUE 走翻译器。
func TestLoadOracleTablePartitions(t *testing.T) {
	drv, db := openMetadataDB(t, []string{"name", "high"},
		[]driver.Value{"P2024", "TO_DATE(' 2024-01-01 00:00:00', 'SYYYY-MM-DD HH24:MI:SS', 'NLS_CALENDAR=GREGORIAN')"},
		[]driver.Value{"PMAX", "MAXVALUE"})
	node := &SchemaNode{Name: "ORDERS", Kind: SchemaTable, NodeType: "table", Schema: "SALES", Table: "ORDERS", Payload: "SALES"}

	children, err := loadOracleTablePartitions(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadOracleTablePartitions: %v", err)
	}
	call := lastCall(t, drv)
	for _, fragment := range []string{"ALL_TAB_PARTITIONS", "TABLE_OWNER = :1", "TABLE_NAME = :2", "ORDER BY PARTITION_POSITION"} {
		if !strings.Contains(call.query, fragment) {
			t.Fatalf("Oracle 分区查询缺 %q：\n%s", fragment, call.query)
		}
	}
	if len(call.args) != 2 || call.args[0] != driver.Value("SALES") || call.args[1] != driver.Value("ORDERS") {
		t.Fatalf("Oracle 分区查询绑定值 = %v, want [SALES ORDERS]", call.args)
	}
	if len(children) != 2 {
		t.Fatalf("分区数 = %d，期望 2", len(children))
	}
	if children[0].Name != "P2024" || children[0].Desc != "2024-01-01 00:00:00" {
		t.Fatalf("第一个分区 = %q / %q", children[0].Name, children[0].Desc)
	}
	if children[1].Desc != "MAXVALUE" {
		t.Fatalf("末区描述 = %q，want MAXVALUE（原样）", children[1].Desc)
	}
	if children[0].Kind != SchemaPartition || children[0].Table != "ORDERS" || children[0].Schema != "SALES" {
		t.Fatalf("分区行形状不对：%+v", children[0])
	}
}

// TestLoadOracleTablePartitionsRejectsHalfQualifiedNode：Schema/表名缺一段就**不发查询**——
// `ALL_TAB_PARTITIONS` 少了属主那一格会把整库同名的表混在一起。
func TestLoadOracleTablePartitionsRejectsHalfQualifiedNode(t *testing.T) {
	drv, db := openMetadataDB(t, []string{"name", "high"})
	_, err := loadOracleTablePartitions(context.Background(), db, &SchemaNode{Name: "ORDERS", Kind: SchemaTable, NodeType: "table"})
	if err == nil {
		t.Fatal("缺 Schema 时应当报错")
	}
	if got := len(drv.recorded()); got != 0 {
		t.Fatalf("缺定位时发了 %d 条查询，期望 0", got)
	}
}

// TestLoadMySQLTablePartitions：MySQL 的库名走 mysqlObjectDatabase（Database 优先、
// 退 Payload）；`PARTITION_NAME IS NOT NULL` 是「这张表没分区」与「这张表不存在」的分界线。
func TestLoadMySQLTablePartitions(t *testing.T) {
	drv, db := openMetadataDB(t, []string{"name", "method", "desc"},
		[]driver.Value{"p0", "RANGE", "100"},
		[]driver.Value{"pmax", "RANGE", "MAXVALUE"},
		[]driver.Value{"ph", "HASH", nil})
	node := &SchemaNode{Name: "orders", Kind: SchemaTable, NodeType: "table", Database: "sales", Table: "orders", Payload: "sales"}

	children, err := loadMySQLTablePartitions(context.Background(), db, node)
	if err != nil {
		t.Fatalf("loadMySQLTablePartitions: %v", err)
	}
	call := lastCall(t, drv)
	for _, fragment := range []string{"information_schema.PARTITIONS", "TABLE_SCHEMA = ?", "TABLE_NAME = ?", "PARTITION_NAME IS NOT NULL", "ORDER BY PARTITION_ORDINAL_POSITION"} {
		if !strings.Contains(call.query, fragment) {
			t.Fatalf("MySQL 分区查询缺 %q：\n%s", fragment, call.query)
		}
	}
	if len(call.args) != 2 || call.args[0] != driver.Value("sales") || call.args[1] != driver.Value("orders") {
		t.Fatalf("MySQL 分区查询绑定值 = %v, want [sales orders]", call.args)
	}
	wantDesc := []string{"RANGE · 边界 100", "RANGE · 边界 MAXVALUE", "HASH"}
	if len(children) != len(wantDesc) {
		t.Fatalf("分区数 = %d，期望 %d", len(children), len(wantDesc))
	}
	for i, want := range wantDesc {
		if children[i].Desc != want {
			t.Fatalf("第 %d 个分区说明 = %q，want %q", i, children[i].Desc, want)
		}
		if children[i].Kind != SchemaPartition || children[i].Table != "orders" || children[i].Database != "sales" {
			t.Fatalf("第 %d 个分区行形状不对：%+v", i, children[i])
		}
	}
}

// TestLoadPostgresTablePartitionsLeavesCarryTableShape：PG 的叶子按**表节点**交出去
// （声明式分区就是子表），于是"叶子自己又是分区表"交给树递归，装载器不做递归查询。
// 节点自带 ObjectID 时跳过补查——只发一条查询。
func TestLoadPostgresTablePartitionsLeavesCarryTableShape(t *testing.T) {
	drv, db := openMetadataDB(t, []string{"name", "oid", "relkind"},
		[]driver.Value{"orders_2024_01", int64(16001), "r"},
		[]driver.Value{"orders_2024_02", int64(16002), "p"})
	node := &SchemaNode{Name: "orders", Kind: SchemaTable, NodeType: "table", Database: "lingshu", Schema: "sales", Table: "orders", Payload: "lingshu", ObjectID: 16384}

	children, err := loadPostgresTablePartitions(context.Background(), db, node, 16)
	if err != nil {
		t.Fatalf("loadPostgresTablePartitions: %v", err)
	}
	call := lastCall(t, drv)
	if !strings.Contains(call.query, "pg_inherits") || !strings.Contains(call.query, "i.inhparent = $1") ||
		!strings.Contains(call.query, "c.relispartition") {
		t.Fatalf("PG 分区查询形状不对：\n%s", call.query)
	}
	if len(call.args) != 1 || call.args[0] != driver.Value(int64(16384)) {
		t.Fatalf("PG 分区查询绑定值 = %v, want [16384]（父表 oid）", call.args)
	}
	if len(children) != 2 {
		t.Fatalf("分区数 = %d，期望 2", len(children))
	}
	for i, want := range []struct {
		name  string
		oid   uint64
		badge string
	}{{"orders_2024_01", 16001, ""}, {"orders_2024_02", 16002, postgresBadgePartitionedTable}} {
		child := children[i]
		if child.Name != want.name || child.ObjectID != want.oid || child.Badge != want.badge {
			t.Fatalf("第 %d 个分区 = %q/oid=%d/徽标=%q，want %q/%d/%q", i, child.Name, child.ObjectID, child.Badge, want.name, want.oid, want.badge)
		}
		if child.Kind != SchemaTable || child.NodeType != "table" {
			t.Fatalf("第 %d 个分区应当按表节点交出去（Kind/NodeType = %d/%q）", i, child.Kind, child.NodeType)
		}
		if child.Database != "lingshu" || child.Schema != "sales" {
			t.Fatalf("第 %d 个分区丢了（库, Schema）：%+v", i, child)
		}
	}
}

// TestLoadPostgresTablePartitionsBelow10FiresNoQuery：能力表说这台服务器不到 PG 10，
// 就**一条查询都不发**（9.x 的 pg_inherits 装的是老式继承的子表，不是分区）。
func TestLoadPostgresTablePartitionsBelow10FiresNoQuery(t *testing.T) {
	drv, db := openMetadataDB(t, []string{"name", "oid", "relkind"})
	node := &SchemaNode{Name: "orders", Kind: SchemaTable, NodeType: "table", Schema: "sales", Table: "orders"}
	children, err := loadPostgresTablePartitions(context.Background(), db, node, 9)
	if err != nil {
		t.Fatalf("低版本不该报错（目录空着与「这张表没有分区」同表现）：%v", err)
	}
	if len(children) != 0 {
		t.Fatalf("低版本交回 %d 行，期望空", len(children))
	}
	if got := len(drv.recorded()); got != 0 {
		t.Fatalf("低版本发了 %d 条查询，期望 0", got)
	}
}

// TestPostgresTableOIDLooksUpBySchemaAndName：表节点没带 oid 时的补查（老树/搜索结果建出来的
// 节点都走这一支）。查错 Schema 会拿到同名的别的表，展开出的是别人家的分区。
func TestPostgresTableOIDLooksUpBySchemaAndName(t *testing.T) {
	drv, db := openMetadataDB(t, []string{"oid"}, []driver.Value{int64(7788)})
	oid, err := postgresTableOID(context.Background(), db, "sales", "orders")
	if err != nil {
		t.Fatalf("postgresTableOID: %v", err)
	}
	if oid != 7788 {
		t.Fatalf("oid = %d, want 7788", oid)
	}
	call := lastCall(t, drv)
	if !strings.Contains(call.query, "pg_namespace") || !strings.Contains(call.query, "n.nspname = $1") || !strings.Contains(call.query, "c.relname = $2") {
		t.Fatalf("补查 oid 的 SQL 形状不对：\n%s", call.query)
	}
	if len(call.args) != 2 || call.args[0] != driver.Value("sales") || call.args[1] != driver.Value("orders") {
		t.Fatalf("绑定值 = %v, want [sales orders]", call.args)
	}

	// 缺 Schema 时不发查询：`relname` 在整库里不唯一。
	drv2, db2 := openMetadataDB(t, []string{"oid"}, []driver.Value{int64(1)})
	if _, err := postgresTableOID(context.Background(), db2, "", "orders"); err == nil {
		t.Fatal("缺 Schema 时应当报错")
	}
	if got := len(drv2.recorded()); got != 0 {
		t.Fatalf("缺 Schema 时发了 %d 条查询，期望 0", got)
	}
}
