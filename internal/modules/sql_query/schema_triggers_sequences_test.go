package sql_query

import (
	"context"
	"database/sql/driver"
	"os"
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

// §6.21 二期 B 档第一批（触发器＋序列）的闸门。三层：
//
//	① 纯函数：四家的分类文件夹表（MySQL 不画「序列」是这一批唯一的方言差异）；
//	② 脚本化驱动：六个装载器各一条——SQL 里的**分流谓词**与绑定值、节点形状
//	   （Kind／ObjectID／Desc／Badge），以及"MySQL 没有序列"那一格是**报错而不是空目录**；
//	③ 接线扫描：方言 → 装载器的映射（删一个 case 的症状是界面上"打开失败"，只有真机能看出来）。

// TestCategoryNodesCarryTriggersAndSequencesPerDialect：四家的分类表。
func TestCategoryNodesCarryTriggersAndSequencesPerDialect(t *testing.T) {
	schemaNode := &SchemaNode{NodeType: "schema", Payload: "dbo", Name: "dbo"}
	dbNode := &SchemaNode{NodeType: "database", Payload: "sales", Name: "sales"}
	cases := []struct {
		name    string
		typ     config.ProfileType
		node    *SchemaNode
		want    []string
		absent  []string
		payload string
	}{
		{"MSSQL 六档", config.ProfileMSSQL, schemaNode,
			[]string{"表", "视图", "函数", "存储过程", "触发器", "序列"}, nil, "dbo"},
		{"Oracle 六档", config.ProfileOracle, schemaNode,
			[]string{"表", "视图", "函数", "存储过程", "触发器", "序列"}, nil, "dbo"},
		{"PostgreSQL 六档", config.ProfilePostgres, schemaNode,
			[]string{"表", "视图", "函数", "存储过程", "触发器", "序列"}, nil, "dbo"},
		{"MySQL 五档：不画「序列」空目录", config.ProfileMySQL, dbNode,
			[]string{"表", "视图", "函数", "存储过程", "触发器"}, []string{"序列"}, "sales"},
	}
	for _, tc := range cases {
		folders := categoryNodes(tc.node, tc.typ)
		got := make([]string, 0, len(folders))
		for _, folder := range folders {
			got = append(got, folder.Name)
			if folder.Payload != tc.payload {
				t.Errorf("%s：%q 的 Payload = %q, want %q", tc.name, folder.Name, folder.Payload, tc.payload)
			}
			if folder.NodeType == "" || folder.Kind != SchemaFolder || folder.Loaded {
				t.Errorf("%s：%q 的形状不对：%+v", tc.name, folder.Name, folder)
			}
		}
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Fatalf("%s：分类 = %v, want %v", tc.name, got, tc.want)
		}
		for _, name := range tc.absent {
			for _, folder := range folders {
				if folder.Name == name {
					t.Fatalf("%s：不该出现的分类 %q 在表里", tc.name, name)
				}
			}
		}
	}
	// 分类名单与"能不能分页/能不能搜到"那张表必须一致：新两档也要算分类。
	for _, nodeType := range []string{"triggers", "sequences"} {
		if !isSchemaCategoryNode(nodeType) {
			t.Errorf("%q 没被算成分类：它不会走分页，也不会进搜索目标", nodeType)
		}
	}
}

// TestLoadMSSQLTriggersAndSequences：MSSQL 两条。分流谓词是 `parent_class = 1`
// （DDL／服务器级触发器不属于任何 Schema，列在某个 Schema 下会重复出现在每个 Schema 里）。
func TestLoadMSSQLTriggersAndSequences(t *testing.T) {
	page := schemaPage{Limit: 200}
	node := &SchemaNode{Name: "触发器", NodeType: "triggers", Payload: "lingshu", Schema: "dbo"}

	drv, db := openMetadataDB(t, []string{"n", "id"}, []driver.Value{"dbo.trg_orders", int64(7)})
	children, err := loadMSSQLTriggersPage(context.Background(), db, node, page)
	if err != nil {
		t.Fatal(err)
	}
	call := lastCall(t, drv)
	if !strings.Contains(call.query, "sys.triggers") || !strings.Contains(call.query, "parent_class = 1") {
		t.Fatalf("MSSQL 触发器查询形状不对：\n%s", call.query)
	}
	if !strings.Contains(call.query, "s.name = @p1") || !strings.Contains(call.query, "OFFSET @p2 ROWS FETCH NEXT @p3 ROWS ONLY") {
		t.Fatalf("MSSQL 触发器查询的占位符不对：\n%s", call.query)
	}
	if len(call.args) != 3 || call.args[0] != driver.Value("dbo") ||
		call.args[1] != driver.Value(int64(0)) || call.args[2] != driver.Value(int64(201)) {
		t.Fatalf("MSSQL 触发器绑定值 = %v, want [dbo 0 201]", call.args)
	}
	if len(children) != 1 || children[0].Kind != SchemaTrigger || children[0].NodeType != "trigger" || children[0].ObjectID != 7 {
		t.Fatalf("MSSQL 触发器节点形状不对：%+v", children)
	}

	drv, db = openMetadataDB(t, []string{"n", "id"}, []driver.Value{"dbo.seq_orders", int64(9)})
	sequences, err := loadMSSQLSequencesPage(context.Background(), db, node, page)
	if err != nil {
		t.Fatal(err)
	}
	if call := lastCall(t, drv); !strings.Contains(call.query, "sys.sequences") {
		t.Fatalf("MSSQL 序列查询没查 sys.sequences：\n%s", call.query)
	}
	if len(sequences) != 1 || sequences[0].Kind != SchemaSequence || sequences[0].NodeType != "sequence" || sequences[0].ObjectID != 9 {
		t.Fatalf("MSSQL 序列节点形状不对：%+v", sequences)
	}
}

// TestLoadOracleTriggersSplitNonTableByBadge：Oracle 的 `TABLE_NAME` 空值分流——照列，
// 但行右端标「非表」（它们确实属于这个模式，只是不挂在某张表上）。
func TestLoadOracleTriggersSplitNonTableByBadge(t *testing.T) {
	node := &SchemaNode{Name: "触发器", NodeType: "triggers", Payload: "SALES"}
	drv, db := openMetadataDB(t, []string{"n", "t"}, []driver.Value{"TRG_ORDERS", "ORDERS"}, []driver.Value{"TRG_DDL", nil})
	children, err := loadOracleTriggersPage(context.Background(), db, node, schemaPage{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	if call := lastCall(t, drv); !strings.Contains(call.query, "ALL_TRIGGERS") || !strings.Contains(call.query, "OWNER = :1") {
		t.Fatalf("Oracle 触发器查询形状不对：\n%s", call.query)
	}
	if len(children) != 2 {
		t.Fatalf("交回 %d 行, want 2", len(children))
	}
	if children[0].Desc != "ON ORDERS" || children[0].Badge != "" {
		t.Fatalf("表触发器那一行 = %+v, want Desc「ON ORDERS」无徽标", children[0])
	}
	if children[1].Badge != "非表" || children[1].Desc != "" {
		t.Fatalf("非表触发器那一行 = %+v, want 徽标「非表」", children[1])
	}
}

// TestLoadOracleSequencesUsesSequenceOwnerColumn：`ALL_SEQUENCES` 的属主列叫
// `SEQUENCE_OWNER`（不是 OWNER）。写成 OWNER 会 ORA-00904，而这条路径只有在真机上才跑到。
func TestLoadOracleSequencesUsesSequenceOwnerColumn(t *testing.T) {
	node := &SchemaNode{Name: "序列", NodeType: "sequences", Payload: "SALES"}
	drv, db := openMetadataDB(t, []string{"n"}, []driver.Value{"SEQ_ORDERS"})
	children, err := loadOracleSequencesPage(context.Background(), db, node, schemaPage{})
	if err != nil {
		t.Fatal(err)
	}
	call := lastCall(t, drv)
	if !strings.Contains(call.query, "ALL_SEQUENCES") || !strings.Contains(call.query, "SEQUENCE_OWNER = :1") {
		t.Fatalf("Oracle 序列查询的属主列不对（必须是 SEQUENCE_OWNER）：\n%s", call.query)
	}
	if len(call.args) != 1 || call.args[0] != driver.Value("SALES") {
		t.Fatalf("Oracle 序列绑定值 = %v", call.args)
	}
	if len(children) != 1 || children[0].Kind != SchemaSequence {
		t.Fatalf("Oracle 序列节点形状不对：%+v", children)
	}
}

// TestLoadMySQLTriggersCarryTimingEventTable：MySQL 的触发器等宽那一格是
// 「何时·事件·表」，ObjectID 留 0（这一家给不出数值 ID）。
func TestLoadMySQLTriggersCarryTimingEventTable(t *testing.T) {
	node := &SchemaNode{Name: "触发器", NodeType: "triggers", Database: "sales", Payload: "sales"}
	drv, db := openMetadataDB(t, []string{"n", "t", "e", "tb"},
		[]driver.Value{"trg_orders", "BEFORE", "INSERT", "orders"})
	children, err := loadMySQLTriggersPage(context.Background(), db, node, schemaPage{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	if call := lastCall(t, drv); !strings.Contains(call.query, "information_schema.TRIGGERS") || !strings.Contains(call.query, "TRIGGER_SCHEMA = ?") {
		t.Fatalf("MySQL 触发器查询形状不对：\n%s", call.query)
	}
	if len(children) != 1 || children[0].Desc != "BEFORE INSERT ON orders" || children[0].ObjectID != 0 {
		t.Fatalf("MySQL 触发器节点 = %+v, want Desc「BEFORE INSERT ON orders」且 ObjectID 0", children[0])
	}
}

// TestLoadPostgresTriggersAndSequences：PG 两条——触发器排内部触发器（外键的实现细节），
// 序列按 `relkind = 'S'` 认。
func TestLoadPostgresTriggersAndSequences(t *testing.T) {
	node := &SchemaNode{Name: "触发器", NodeType: "triggers", Schema: "sales", Payload: "linghu"}
	drv, db := openMetadataDB(t, []string{"n", "id", "def"},
		[]driver.Value{"orders.trg_audit", int64(42), "CREATE TRIGGER trg_audit AFTER INSERT ON orders ..."})
	children, err := loadPostgresTriggersFor(context.Background(), db, node, schemaPage{})
	if err != nil {
		t.Fatal(err)
	}
	call := lastCall(t, drv)
	if !strings.Contains(call.query, "pg_trigger") || !strings.Contains(call.query, "NOT t.tgisinternal") {
		t.Fatalf("PG 触发器查询没排内部触发器：\n%s", call.query)
	}
	if !strings.Contains(call.query, "pg_get_triggerdef") {
		t.Fatalf("PG 触发器查询没带定义原文：\n%s", call.query)
	}
	if len(children) != 1 || children[0].ObjectID != 42 || !strings.Contains(children[0].Desc, "CREATE TRIGGER") {
		t.Fatalf("PG 触发器节点 = %+v", children[0])
	}

	drv, db = openMetadataDB(t, []string{"n", "id", "d"}, []driver.Value{"orders_id_seq", int64(43), ""})
	sequences, err := loadPostgresSequencesFor(context.Background(), db, node, schemaPage{})
	if err != nil {
		t.Fatal(err)
	}
	if call := lastCall(t, drv); !strings.Contains(call.query, "relkind = 'S'") {
		t.Fatalf("PG 序列查询没按 relkind = 'S' 认：\n%s", call.query)
	}
	if len(sequences) != 1 || sequences[0].Kind != SchemaSequence || sequences[0].ObjectID != 43 || sequences[0].Desc != "" {
		t.Fatalf("PG 序列节点 = %+v", sequences[0])
	}
}

// TestMySQLSequencesCategoryIsAnErrorNotAnEmptyFolder：MySQL 那一格的行为判据——
// 真被问到（旧树缓存/手工构造）时**报错**，而不是静默交回空列表冒充"这个模式没有序列"。
func TestMySQLSequencesCategoryIsAnErrorNotAnEmptyFolder(t *testing.T) {
	v := newTestView()
	p := &config.ConnectionProfile{Name: "mysql-seq", Type: config.ProfileMySQL, Host: "h", Port: 3306, User: "u"}
	_, _, err := v.loadCategoryPageFor(context.Background(), nil,
		&SchemaNode{Name: "序列", NodeType: "sequences", Database: "sales", Payload: "sales"}, p, schemaPage{})
	if err == nil || !strings.Contains(err.Error(), "不支持展开") {
		t.Fatalf("MySQL 的 sequences 节点应当报错，得到 %v", err)
	}
}

// TestCategoryDispatchIsWired 是接线闸门：方言 → 装载器的映射。先例是
// `TestTableChildrenDispatchIsWired`（同为源码扫描）：分类装载要先拨号再分发，
// 离线点不着那几行，而漏一个 case 的症状是界面上「打开失败」。
func TestCategoryDispatchIsWired(t *testing.T) {
	raw, err := os.ReadFile("schema_paging.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	pairs := []struct{ dialect, caseText, loader string }{
		{"SQL Server", `case "triggers":`, "loadMSSQLTriggersPage"},
		{"SQL Server", `case "sequences":`, "loadMSSQLSequencesPage"},
		{"Oracle", `case "triggers":`, "loadOracleTriggersPage"},
		{"Oracle", `case "sequences":`, "loadOracleSequencesPage"},
		{"MySQL", `case "triggers":`, "loadMySQLTriggersPage"},
		{"PostgreSQL", `case "triggers":`, "loadPostgresTriggersFor"},
		{"PostgreSQL", `case "sequences":`, "loadPostgresSequencesFor"},
	}
	for _, pair := range pairs {
		pattern := pair.caseText + "\n\t\t\tchildren, err = " + pair.loader + "(ctx, db, node"
		if !strings.Contains(source, pattern) {
			t.Fatalf("%s 的 %s 没接到 %s（源码里找不到 %q）", pair.dialect, pair.caseText, pair.loader, pattern)
		}
	}
	// 反向：MySQL 那一档**不许**有序列的 case（目录都不画，case 也留着等于给空目录开后门）。
	if strings.Contains(source, "loadMySQLSequences") {
		t.Fatal("MySQL 不该有序列装载器：该引擎没有原生序列对象")
	}
}
