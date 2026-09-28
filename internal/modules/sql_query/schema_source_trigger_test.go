package sql_query

import (
	"context"
	"database/sql/driver"
	"image"
	"reflect"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// §6.21.30 触发器「查看源码」（四家）的闸门。
//
// 这一批的形状是「一条既有通路 ＋ 三个各家的坑」：MSSQL 走的是视图/例程那句
// `OBJECT_DEFINITION(OBJECT_ID(@p1))`，触发器本来就归它管，**新代码一行都没加**；
// 另三家各有一处会读错东西的坑，闸门按坑来分：
//   - Oracle：`schemaObjectKeyword` 缺 TRIGGER 档 ⇒ 落进 default 变成 'TABLE'，
//     GET_DDL 交回一张同名表的结构（不报错，内容错）。
//   - MySQL：`mysqlShowCreateSQL` 缺 TRIGGER 档 ⇒ 发出 `SHOW CREATE TABLE`；
//     补上档位还不够，`SHOW CREATE TRIGGER` 的正文列叫 `SQL Statement`，而**第 2 列是
//     sql_mode**，按位置取会把会话变量当成源码交回。
//   - PG：`pg_get_triggerdef` 要按 oid——触发器名只在**表内**唯一，模式里可以撞名。

func TestSchemaObjectKeywordCoversSourceKinds(t *testing.T) {
	// 只有会发源码查询的种类各有自己的关键字；其余落 default（TABLE）。
	// 序列那一档随 §6.21.31 补上：Oracle 对它同样走 GET_DDL，缺档位会读到一张同名表。
	for _, tc := range []struct {
		kind SchemaKind
		want string
	}{
		{SchemaView, "VIEW"},
		{SchemaFunction, "FUNCTION"},
		{SchemaProcedure, "PROCEDURE"},
		{SchemaTrigger, "TRIGGER"},
		{SchemaSequence, "SEQUENCE"},
		{SchemaTable, "TABLE"},
		{SchemaColumn, "TABLE"},
		{SchemaIndex, "TABLE"},
		{SchemaConstraint, "TABLE"},
		{SchemaPartition, "TABLE"},
	} {
		if got := schemaObjectKeyword(tc.kind); got != tc.want {
			t.Errorf("kind %d keyword = %q, want %q", tc.kind, got, tc.want)
		}
	}
}

func TestPostgresTriggerSourceQueryUsesOID(t *testing.T) {
	node := &SchemaNode{Name: "orders.trg_audit", Kind: SchemaTrigger, Schema: "sales", Payload: "sales", ObjectID: 88}
	if got := postgresSourceSQL(node); got != "SELECT pg_get_triggerdef(88::oid);" {
		t.Fatalf("trigger source query = %q", got)
	}
	// 没有 oid 时**不许**按名字问：`orders.trg_audit` 与 `items.trg_audit` 在同一个
	// 模式里是合法的，按名问会拿到随机那张表的那个触发器，而它看起来像一份正常源码。
	noID := &SchemaNode{Name: "orders.trg_audit", Kind: SchemaTrigger, Schema: "sales", Payload: "sales"}
	if got := postgresSourceSQL(noID); got != "" {
		t.Fatalf("无 oid 的触发器不该生成查询, got %q", got)
	}
}

func TestMySQLShowCreateSQLForTrigger(t *testing.T) {
	want := "SHOW CREATE TRIGGER `sales`.`trg_audit`"
	if got := mysqlShowCreateSQL(SchemaTrigger, "sales", "trg_audit"); got != want {
		t.Fatalf("show create SQL = %q, want %q", got, want)
	}
}

// TestLoadSchemaSourceTriggerDispatchesByDialect 测的是**动作层**（loadSchemaSource），
// 不是 SQL 生成器：#104 那一次的教训就是生成器有闸门而调用方没有分支。
// 四家各一条，MySQL 那一条同时钉"取哪一列"——语句对了、列取错，交回的是一句 sql_mode。
func TestLoadSchemaSourceTriggerDispatchesByDialect(t *testing.T) {
	v := newTestView()
	ctx := context.Background()
	const body = "CREATE TRIGGER `trg_audit` AFTER UPDATE ON `sales`.`orders` FOR EACH ROW BEGIN SET @x = 1; END"
	cases := []struct {
		name     string
		profile  *config.ConnectionProfile
		node     *SchemaNode
		columns  []string
		row      []driver.Value
		contains []string
		args     []driver.Value
	}{
		{
			// MSSQL 走既有那一句：这一段的意义是"触发器不需要新代码"，
			// 一旦有人为它另开一条查询，这条会先红。
			name:     "mssql 复用 OBJECT_DEFINITION",
			profile:  &config.ConnectionProfile{Type: config.ProfileMSSQL},
			node:     &SchemaNode{Name: "trg_audit", Kind: SchemaTrigger, Schema: "sales", Payload: "sales"},
			columns:  []string{""},
			row:      []driver.Value{"CREATE TRIGGER sales.trg_audit ON sales.orders FOR UPDATE AS BEGIN SELECT 1 END"},
			contains: []string{"OBJECT_DEFINITION(OBJECT_ID(@p1))"},
			args:     []driver.Value{"sales.trg_audit"},
		},
		{
			name:     "oracle 用 TRIGGER 而不是 TABLE",
			profile:  &config.ConnectionProfile{Type: config.ProfileOracle},
			node:     &SchemaNode{Name: "TRG_AUDIT", Kind: SchemaTrigger, Schema: "SCOTT", Payload: "SCOTT"},
			columns:  []string{"ddl"},
			row:      []driver.Value{"CREATE OR REPLACE TRIGGER \"SCOTT\".\"TRG_AUDIT\" AFTER UPDATE ON \"ORDERS\" ..."},
			contains: []string{"DBMS_METADATA.GET_DDL(:1, :2, :3)"},
			args:     []driver.Value{"TRIGGER", "TRG_AUDIT", "SCOTT"},
		},
		{
			name:    "mysql 认 SQL Statement 那一列",
			profile: &config.ConnectionProfile{Type: config.ProfileMySQL},
			node:    &SchemaNode{Name: "trg_audit", Kind: SchemaTrigger, Database: "sales", Payload: "sales"},
			// 第 2 列 sql_mode 故意填一句"看着就像正文"的值：按位置取就中计。
			columns:  []string{"Trigger", "sql_mode", "SQL Statement", "Character_set_client", "Collation_connection", "Database Collation"},
			row:      []driver.Value{"trg_audit", "NO_ZERO_DATE,NO_ZERO_IN_DATE", body, "utf8mb4", "utf8mb4_0900_ai_ci", "utf8mb4_0900_ai_ci"},
			contains: []string{"SHOW CREATE TRIGGER"},
		},
		{
			name:     "postgres 按 oid 问触发器定义",
			profile:  &config.ConnectionProfile{Type: config.ProfilePostgres},
			node:     &SchemaNode{Name: "orders.trg_audit", Kind: SchemaTrigger, Schema: "sales", Payload: "sales", ObjectID: 88},
			columns:  []string{"pg_get_triggerdef"},
			row:      []driver.Value{"CREATE TRIGGER trg_audit AFTER UPDATE ON sales.orders FOR EACH ROW EXECUTE FUNCTION sales.audit()"},
			contains: []string{"pg_get_triggerdef(88::oid)"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			drv, driverName := openMetadataDriver(t, tc.columns, tc.row)
			got, err := v.loadSchemaSource(ctx, tc.node, tc.profile, "", driverName, "")
			if err != nil {
				t.Fatalf("loadSchemaSource: %v", err)
			}
			call := lastCall(t, drv)
			for _, fragment := range tc.contains {
				if !strings.Contains(call.query, fragment) {
					t.Fatalf("%s 源码查询缺 %q:\n%s", tc.name, fragment, call.query)
				}
			}
			if len(tc.args) > 0 && !reflect.DeepEqual(call.args, tc.args) {
				t.Fatalf("%s 绑定参数 = %v, want %v", tc.name, call.args, tc.args)
			}
			if tc.name == "mysql 认 SQL Statement 那一列" {
				// 这一条是 MySQL 那一路的正身：交回的必须是触发器正文，
				// 而不是同一段结果里的 sql_mode（它非空，所以"非空即成功"那道判断挡不住）。
				if got != body {
					t.Fatalf("mysql 触发器源码 = %q, want 正文 %q", got, body)
				}
			} else if strings.TrimSpace(got) == "" {
				t.Fatalf("%s 返回空源码", tc.name)
			}
		})
	}
}

// TestLoadSchemaSourceTriggerRejectsUnknownDialect 是同一条链的负对照：认不出的方言
// 不能把触发器名兜底塞进 MSSQL 的 OBJECT_DEFINITION，也不许悄悄发出任何一条 SQL。
func TestLoadSchemaSourceTriggerRejectsUnknownDialect(t *testing.T) {
	v := newTestView()
	drv, driverName := openMetadataDriver(t, []string{""}, []driver.Value{"不该被读到"})
	profile := &config.ConnectionProfile{Type: config.ProfileType("db2")}
	node := &SchemaNode{Name: "trg_audit", Kind: SchemaTrigger, Schema: "sales"}
	if _, err := v.loadSchemaSource(context.Background(), node, profile, "", driverName, ""); err == nil {
		t.Fatal("未知方言的触发器源码不该返回成功")
	} else if !strings.Contains(err.Error(), "不支持的数据库类型") {
		t.Fatalf("err = %v，want 说不支持方言", err)
	}
	if calls := drv.recorded(); len(calls) != 0 {
		t.Fatalf("未知方言仍发出了 %d 条查询: %v", len(calls), calls)
	}
}

// TestTriggerMenuCarriesSourceAction 钉菜单层：触发器有「查看源码」，而它的四个
// 叶子邻居（列／索引／约束／分区）没有——它们是表的组成部分，没有独立源码。
// 序列随 §6.21.31 也进了同一档，所以这一条的负对照只剩那四个叶子。
func TestTriggerMenuCarriesSourceAction(t *testing.T) {
	t.Cleanup(func() { config.SetProfiles(nil) })
	config.SetProfiles(nil)
	v := newTestView()
	for _, tc := range []struct {
		kind SchemaKind
		want []string
	}{
		{SchemaTrigger, []string{"复制名称", "查看详情", "查看源码"}},
		{SchemaSequence, []string{"复制名称", "查看详情", "查看源码"}},
		{SchemaColumn, []string{"复制名称", "查看详情"}},
		{SchemaIndex, []string{"复制名称", "查看详情"}},
		{SchemaConstraint, []string{"复制名称", "查看详情"}},
		{SchemaPartition, []string{"复制名称", "查看详情"}},
	} {
		v.schemaMenuNode = &SchemaNode{Kind: tc.kind}
		items := v.schemaMenuItems()
		got := make([]string, len(items))
		for i, item := range items {
			got[i] = item.label
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("kind %d 菜单 = %v, want %v", tc.kind, got, tc.want)
		}
	}
}

// TestTriggerSourceActionIsWired 是接线闸门：菜单第三项点下去必须走到
// startSchemaSourceView，而不是悄悄落回「复制名称」或什么都不做。
// 这里刻意不配资产：目标解析在拨号之前就失败，那条原话（「请先在设置中维护数据库
// 资产」）既是路由证据，又保证测试不会在收尾时留一条真连接。
func TestTriggerSourceActionIsWired(t *testing.T) {
	t.Cleanup(func() { config.SetProfiles(nil) })
	config.SetProfiles(nil)
	v := newTestView()
	node := &SchemaNode{Name: "trg_audit", Kind: SchemaTrigger, Schema: "sales", Payload: "sales"}
	v.handleSchemaMenuAction(gio.Context{Ops: new(op.Ops), Metric: unit.Metric{}}, "source", node, "root/连接/DB/sales/触发器/trg_audit")
	if !strings.Contains(v.status, "读取源码失败") {
		t.Fatalf("状态 = %q, want 走到源码读取那条动作", v.status)
	}
	if v.schemaDetailOpen {
		t.Fatal("点「查看源码」却开了详情弹窗")
	}
}

// TestTriggerMenuSourceItemClick 用真 input.Router 跨帧点第三项：
// 「点浮层条目只关菜单不选条目」是这个仓反复栽过的形状。
func TestTriggerMenuSourceItemClick(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)
	// 端口 1：真被拨到也立刻拒绝，测试不会挂在连接上。
	config.SetProfiles([]config.ConnectionProfile{{
		ID: "p1", Name: "测试连接", Type: config.ProfileMSSQL, Host: "127.0.0.1", Port: 1,
	}})
	t.Cleanup(func() { config.SetProfiles(nil) })

	v := newTestView()
	th := theme.New()
	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}
	v.syncProfiles()

	trigger := &SchemaNode{Name: "trg_audit", Kind: SchemaTrigger, NodeType: "trigger",
		Connection: "测试连接", Database: "DB", Schema: "sales", Payload: "sales", ObjectID: 7}
	category := &SchemaNode{
		Name: "触发器", Kind: SchemaFolder, NodeType: "triggers", Loaded: true, Expanded: true,
		Connection: "测试连接", Database: "DB", Schema: "sales", Payload: "sales",
		Count: 1, Desc: schemaDescOnline, Children: []*SchemaNode{trigger},
	}
	schema := &SchemaNode{Name: "sales", Kind: SchemaFolder, NodeType: "schema", Loaded: true, Expanded: true,
		Connection: "测试连接", Database: "DB", Payload: "sales", Children: []*SchemaNode{category}}
	db := &SchemaNode{Name: "DB", Kind: SchemaFolder, NodeType: "database", Loaded: true, Expanded: true,
		Connection: "测试连接", Children: []*SchemaNode{schema}}
	conn := &SchemaNode{Name: "测试连接", Kind: SchemaFolder, NodeType: "connection", Connection: "测试连接",
		Loaded: true, Expanded: true, Children: []*SchemaNode{db}}
	v.schemaRoot = &SchemaNode{Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true, Children: []*SchemaNode{conn}}
	v.loading = map[string]bool{}
	frame()

	path := ""
	for _, row := range v.schemaRows {
		if row.node == trigger {
			path = row.path
			break
		}
	}
	if path == "" {
		t.Fatalf("触发器节点没有出现在行表里：%v", schemaPaths(v))
	}
	idx := -1
	for i, row := range v.schemaRows {
		if row.path == path {
			idx = i
			break
		}
	}
	rowH := v.schemaRowHeightAt(idx)
	rowTop := v.schemaListOriginY + v.schemaRowMenuY(path, gtx)
	clickPt := f32.Pt(24, float32(rowTop+rowH/2))
	r.Queue(
		pointer.Event{Kind: pointer.Move, PointerID: 7, Source: pointer.Mouse, Position: clickPt, Time: time.Second * 9},
		pointer.Event{Kind: pointer.Press, PointerID: 7, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: clickPt, Time: time.Second * 10},
		pointer.Event{Kind: pointer.Release, PointerID: 7, Source: pointer.Mouse, Position: clickPt, Time: time.Second*10 + time.Millisecond},
	)
	frame()
	if !v.schemaMenuOpen || v.schemaMenuNode != trigger {
		t.Fatalf("右键触发器没开出菜单：open=%t node=%p", v.schemaMenuOpen, v.schemaMenuNode)
	}
	if items := v.schemaMenuItems(); len(items) != 3 || items[2].action != "source" {
		t.Fatalf("触发器菜单 = %+v，want 三项且末项是查看源码", items)
	}

	// 第三项的落点：`layoutSchemaMenu` 里 padding 2dp ＋ Inset.Top 2dp ⇒ 首项从 +4 起，
	// 每格 itemH 30dp（Metric 是 PxPerDp=1，Dp 与 px 同数），取格心 15。
	// 17 是**别处**那条首项闸门用的数（它落在首格 [4,34) 里）——按 17 步进点第三格
	// 会点到 +46，那其实是第二项「查看详情」，症状是"菜单收起了但什么都没读"。
	menuPt := f32.Pt(float32(v.schemaMenuX+20), float32(v.schemaMenuY+4+30*2+15))
	r.Queue(pointer.Event{Kind: pointer.Move, PointerID: 8, Source: pointer.Mouse, Position: menuPt, Time: time.Second * 20})
	frame()
	r.Queue(
		pointer.Event{Kind: pointer.Press, PointerID: 8, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: menuPt, Time: time.Second*20 + time.Millisecond},
		pointer.Event{Kind: pointer.Release, PointerID: 8, Source: pointer.Mouse, Position: menuPt, Time: time.Second*20 + 2*time.Millisecond},
	)
	frame()

	if v.schemaMenuOpen {
		t.Fatal("点了「查看源码」之后菜单没收起")
	}
	if v.schemaDetailOpen {
		t.Fatal("点到的是第二格「查看详情」：第三格的落点算错了")
	}
	// 走到动作层才有的两种文案之一（读到／读失败）；「已复制对象名称」说明点到的
	// 其实是第一格，空文案说明这一格压根没登记命中区。
	if !strings.Contains(v.status, "源码") {
		t.Fatalf("状态 = %q, want 提到源码读取", v.status)
	}
}
