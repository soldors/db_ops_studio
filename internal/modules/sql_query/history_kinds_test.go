package sql_query

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/db"
)

// #208「历史只记查询页签的执行」的闸门。补上两类动作之后，账本上多的是 **kind**，
// 不是列，也不是弹窗里的筛选器（口径见 §6.26.3）。四层：
//   ① 纯函数：kind → 前缀／提示语、前缀与预览的拼接位置、四家的作用域三格、计划的行数口径、
//      抹值脚本与不抹值脚本那一对；
//   ② 真 SQLite：三类动作被同一份名单读回来、按 id 倒序混排、名单只给一类时仍筛得动
//      （这张表是共享的，别的模块读的是它自己那份名单，不是第二条读路）、
//      「清空」只清这一页的三类（别的模块的账本一行都不许动）；
//   ③ 接线：`startPlanRun` 落的是**用户写的那段脚本**而不是 EXPLAIN/SHOWPLAN 的加工品，
//      `runExecProcedureWith` 落的是抹值脚本、而交给执行的那一份仍带真值；
//   ④ 跨帧点击：弹窗里三类并列读得回来，点存储过程那一行开出的页签带着「值没记下来」那句提示。
//
// ③ 为什么必须用注入点：「账本里那一句」与「发出去那一句」是不是同一份输入，是这一项
// 全部的所在。所以只替掉 `runProcedureCall` 那一颗，前面拍快照、后面落账都走真函数
// （§6.20.14 变异 ⑨ 那条教训：闸门在自己家里重抄生产接线 ⇒ 生产坏了闸门照绿）。

// ---------------------------------------------------------------------------
// 第一层：纯函数
// ---------------------------------------------------------------------------

func TestHistoryActionPrefixPerKind(t *testing.T) {
	if got := historyActionPrefix(db.HistoryEntry{Kind: db.KindSQLQuery}); got != "" {
		t.Fatalf("普通查询的前缀 = %q，want 空串（九成行都挂个「（查询）」是噪声）", got)
	}
	if got := historyActionPrefix(db.HistoryEntry{Kind: db.KindSQLPlan}); got != "（计划）" {
		t.Fatalf("取计划的前缀 = %q", got)
	}
	if got := historyActionPrefix(db.HistoryEntry{Kind: db.KindSQLProcedure}); got != "（过程）" {
		t.Fatalf("存储过程的前缀 = %q", got)
	}
	// 认不出的 kind 交回空串，而不是把标记顶到界面上：那两类是别的模块的账本，
	// 而旧库里留下的行只有 sql_query。
	for _, kind := range []db.HistoryKind{db.KindAPI, db.KindProfiler, db.HistoryKind("没见过的标记")} {
		if got := historyActionPrefix(db.HistoryEntry{Kind: kind}); got != "" {
			t.Fatalf("kind %q 的前缀 = %q，want 空串", kind, got)
		}
	}
}

func TestHistoryOpenHintPerKind(t *testing.T) {
	if got := historyOpenHint(db.HistoryEntry{Kind: db.KindSQLQuery}); got != "" {
		t.Fatalf("普通查询开页签的提示 = %q，want 空串", got)
	}
	if plan := historyOpenHint(db.HistoryEntry{Kind: db.KindSQLPlan}); !strings.Contains(plan, "并没有执行") {
		t.Fatalf("取计划的提示没说明「这一行不是跑过的语句」：%q", plan)
	}
	proc := historyOpenHint(db.HistoryEntry{Kind: db.KindSQLProcedure})
	// 这一句必须同时说到"值不入库"和"把 ? 换掉"：只说"来自存储过程"的话，用户会直接
	// 点执行，而那一句在四家库里都是一个语法错误。
	if !strings.Contains(proc, "参数值") || !strings.Contains(proc, "?") {
		t.Fatalf("存储过程的提示缺了「值没记下来／把 ? 换掉」：%q", proc)
	}
	for _, kind := range []db.HistoryKind{db.KindAPI, db.HistoryKind("没见过的标记")} {
		if got := historyOpenHint(db.HistoryEntry{Kind: kind}); got != "" {
			t.Fatalf("kind %q 的提示 = %q，want 空串", kind, got)
		}
	}
}

// TestHistoryStatementCellPutsPrefixOutsidePreview 钉的是拼接位置：前缀必须在预览那颗
// 函数**外面**。写成 `preview(prefix + statement)` 的症状是长语句把前缀挤出截断窗口，
// 列表上就看不出这一行是计划还是查询了。
func TestHistoryStatementCellPutsPrefixOutsidePreview(t *testing.T) {
	long := "SELECT " + strings.Repeat("x", 300)
	cell := historyStatementCell(db.HistoryEntry{Kind: db.KindSQLPlan, Statement: long}, 96)
	// 前缀不吃语句的 96 rune 预算：预览正好截到 96 rune（含 "SELECT " 那 7 个）+ 省略号。
	if want := "（计划）SELECT " + strings.Repeat("x", 89) + "…"; cell != want {
		t.Fatalf("长语句的格子 = %q，want %q", cell, want)
	}
	if got := historyStatementCell(db.HistoryEntry{Kind: db.KindSQLQuery, Statement: "SELECT 1"}, 96); got != "SELECT 1" {
		t.Fatalf("查询那一档的格子 = %q，want 只有语句", got)
	}
	if got := historyStatementCell(db.HistoryEntry{Kind: db.KindSQLProcedure, Statement: "\n\n"}, 96); got != "（过程）（空语句）" {
		t.Fatalf("空语句的格子 = %q", got)
	}
	// 截断按 rune：中文切在半字上是乱码，而前缀也是中文，两处都要算对。
	if got := historyStatementCell(db.HistoryEntry{Kind: db.KindSQLPlan, Statement: "一二三四五六七八"}, 4); got != "（计划）一二三四…" {
		t.Fatalf("中文截断 = %q", got)
	}
}

// TestProcedureHistoryScopePerDialect 钉的是「弹窗那一次执行连的是哪儿」那三格。
// 四家的第三层不一样，混填的代价各家不同但都不响：PG 把库名送进 search_path
// （§6.14.1 ③）、Oracle 凭空造出一个连不上的"库"、MySQL 多出一格根本不存在的层次。
func TestProcedureHistoryScopePerDialect(t *testing.T) {
	mssql := procedureHistoryScope(&SchemaNode{Name: "p_orders", Kind: SchemaProcedure,
		Database: "sales", Schema: "dbo"}, &config.ConnectionProfile{Type: config.ProfileMSSQL, Name: "门资产"})
	if mssql.connection != "门资产" || mssql.database != "sales" || mssql.schema != "dbo" {
		t.Fatalf("MSSQL = %+v，want 三格各自填", mssql)
	}
	// PG：Database 那格是库、Schema 那格才是 search_path，Payload 是它的退路。
	pg := procedureHistoryScope(&SchemaNode{Name: "p_orders", Kind: SchemaProcedure, NodeType: "procedure",
		Database: "hisdb", Schema: "", Payload: "his_schema"}, &config.ConnectionProfile{Type: config.ProfilePostgres, Name: "PG"})
	if pg.database != "hisdb" || pg.schema != "his_schema" {
		t.Fatalf("PG = 库 %q Schema %q，want hisdb／his_schema（两格同填就是把库名当 search_path）",
			pg.database, pg.schema)
	}
	// PG 的 database 节点：Payload 就是库名，退路读它必须由 postgresNodeSchema 那道守卫拦住。
	pgRoot := procedureHistoryScope(&SchemaNode{Name: "postgres", NodeType: "database",
		Database: "postgres", Payload: "postgres"}, &config.ConnectionProfile{Type: config.ProfilePostgres, Name: "PG"})
	if pgRoot.schema != "" {
		t.Fatalf("PG 库节点开出来的 Schema = %q，want 空串（库名进了 search_path 就是不响的缺陷）", pgRoot.schema)
	}
	// Oracle 没有库这一层：owner 落在 Schema，库那一格留空。
	ora := procedureHistoryScope(&SchemaNode{Name: "P_ORDERS", Kind: SchemaProcedure,
		Schema: "", Payload: "HIS_OWNER"}, &config.ConnectionProfile{Type: config.ProfileOracle, Name: "ORCL"})
	if ora.database != "" || ora.schema != "HIS_OWNER" {
		t.Fatalf("Oracle = 库 %q Schema %q，want 空／HIS_OWNER（把 owner 塞进库那格＝开出一个连不上的库）",
			ora.database, ora.schema)
	}
	// MySQL 的 catalog 就是库，没有第二层。
	my := procedureHistoryScope(&SchemaNode{Name: "p_orders", Kind: SchemaProcedure,
		Database: "sales", Schema: "sales"}, &config.ConnectionProfile{Type: config.ProfileMySQL, Name: "MY"})
	if my.database != "sales" || my.schema != "" {
		t.Fatalf("MySQL = 库 %q Schema %q，want sales／空", my.database, my.schema)
	}
	// 没有节点／没有资产时不编名字。
	if got := procedureHistoryScope(nil, &config.ConnectionProfile{Type: config.ProfileMSSQL, Name: "门资产"}); got.database != "" || got.schema != "" || got.connection != "门资产" {
		t.Fatalf("空节点 = %+v，want 只有资产名那一格", got)
	}
	if got := procedureHistoryScope(&SchemaNode{Database: "sales", Schema: "dbo"}, nil); got.connection != "sales" || got.database != "sales" {
		t.Fatalf("没有资产 = %+v，want 连接那格按库兜底", got)
	}
}

func TestPlanResultRowsSumsEverySet(t *testing.T) {
	if got := planResultRows(nil); got != 0 {
		t.Fatalf("没有计划 = %d 行", got)
	}
	if got := planResultRows([]ResultSet{{Columns: []ResultColumn{{Name: "a"}}}}); got != 0 {
		t.Fatalf("一份空计划 = %d 行", got)
	}
	if got := planResultRows([]ResultSet{
		{Rows: [][]string{{"1"}, {"2"}}},
		{Rows: [][]string{{"3"}}},
	}); got != 3 {
		t.Fatalf("两份计划合计 = %d，want 3（多语句脚本的计划是好几份）", got)
	}
}

// ---------------------------------------------------------------------------
// 抹值脚本：四家各一份期望表 + 「不抹值那份真的带着值」这条负对照
// ---------------------------------------------------------------------------

// procScriptFixture 是四家共用的一份填参状态：一格中文带引号的 IN、一格留空的 OUT、
// 一格带引号的 IN OUT。值刻意选成**中文 + 单引号 + 一段可检索的尾巴**：纯 ASCII 的 `7`
// 在"抹值实现其实把整段实参列表删掉了"这种变异下也会照样"不含值"；而带引号那一格
// 必须走转义（`'` 写成两枚），所以检索用的那一截取引号**之后**的尾巴——它两边都在。
func procScriptFixture(typ config.ProfileType, object string) execProcedureCall {
	var params []*execProcParam
	switch typ {
	case config.ProfileOracle:
		params = []*execProcParam{
			{Name: "P_ID", Type: "VARCHAR2(32)", BaseType: "varchar2", CharLen: 32, Direction: procParamIn, Value: "住院号-000123"},
			{Name: "P_TAG", Type: "VARCHAR2(20)", BaseType: "varchar2", CharLen: 20, Direction: procParamInOut, Value: "回'写-8675309"},
			{Name: "P_OUT", Type: "VARCHAR2(20)", BaseType: "varchar2", CharLen: 20, Direction: procParamOut},
		}
	default:
		params = []*execProcParam{
			{Name: "p_id", Type: "varchar(32)", BaseType: "varchar", CharLen: 32, Direction: procParamIn, Value: "住院号-000123"},
			{Name: "p_cnt", Type: "int", BaseType: "int", Direction: procParamOut},
			{Name: "p_tag", Type: "nvarchar(20)", BaseType: "nvarchar", CharLen: 20, Direction: procParamInOut, Value: "回'写-8675309"},
		}
	}
	if typ == config.ProfileMSSQL {
		params[0].Name = "@id"
		params[1].Name = "cnt"
		params[2].Name = "note"
	}
	return execProcedureCall{Profile: &config.ConnectionProfile{Type: typ}, Object: object, Params: params}
}

func TestMaskedProcedureScriptHidesValuesInEveryDialect(t *testing.T) {
	cases := []struct {
		typ      config.ProfileType
		object   string
		wantMask string
	}{
		{
			typ:    config.ProfileMSSQL,
			object: "[dbo].[p_orders]",
			wantMask: "DECLARE @cnt int;\n" +
				"DECLARE @note nvarchar(20) = ?;\n" +
				"EXEC [dbo].[p_orders] @id = ?, @cnt = @cnt OUTPUT, @note = @note OUTPUT;\n" +
				"SELECT N'cnt' AS [参数], CONVERT(nvarchar(max), @cnt) AS [值]\n" +
				"UNION ALL\n" +
				"SELECT N'note' AS [参数], CONVERT(nvarchar(max), @note) AS [值];",
		},
		{
			typ:    config.ProfileMySQL,
			object: "`sales`.`p_orders`",
			wantMask: "SET @P_SP_OUT_3 = ?;\n" +
				"CALL `sales`.`p_orders`(?, @P_SP_OUT_2, @P_SP_OUT_3);\n" +
				"SELECT @P_SP_OUT_2 AS `p_cnt`, @P_SP_OUT_3 AS `p_tag`;",
		},
		{
			typ:    config.ProfileOracle,
			object: `"SALES"."P_ORDERS"`,
			wantMask: "DECLARE\n" +
				"  V_OUT_1 VARCHAR2(20) := ?;\n" +
				"  V_OUT_2 VARCHAR2(20);\n" +
				"BEGIN\n" +
				`  "SALES"."P_ORDERS"("P_ID" => ?, "P_TAG" => V_OUT_1, "P_OUT" => V_OUT_2);` + "\n" +
				"END;",
		},
		{
			// OUT 位在 PG 是 `NULL::类型`（手册建议：绑定到 OUT 的实参不求值），
			// 不是 ?——那一格本来就不带用户填的值。
			typ:      config.ProfilePostgres,
			object:   `"sales"."p_orders"`,
			wantMask: `CALL "sales"."p_orders"(?::varchar(32), NULL::int, ?::nvarchar(20));`,
		},
	}
	for _, tc := range cases {
		call := procScriptFixture(tc.typ, tc.object)
		masked, err := call.masked().script()
		if err != nil {
			t.Fatalf("%s 抹值脚本: %v", tc.typ, err)
		}
		if masked != tc.wantMask {
			t.Fatalf("%s 抹值脚本 =\n%q\nwant\n%q", tc.typ, masked, tc.wantMask)
		}
		unmasked, err := call.script()
		if err != nil {
			t.Fatalf("%s 原脚本: %v", tc.typ, err)
		}
		// 负对照：不抹那一份**必须**带值。少了这一句，"两条路径都抹了值"（真执行也发 ?）
		// 这种实现照样全绿——而那才是这一项最贵的错。
		// 第二枚取引号之后的尾巴（`回'写-8675309` 转义成 `''` 之后这一段照样在）。
		for _, secret := range []string{"住院号-000123", "写-8675309"} {
			if !strings.Contains(unmasked, secret) {
				t.Fatalf("%s 的原脚本里没有 %q（负对照失效，抹值断言也就没牙）：%q", tc.typ, secret, unmasked)
			}
			if strings.Contains(masked, secret) {
				t.Fatalf("%s 的抹值脚本漏了 %q：%q", tc.typ, secret, masked)
			}
		}
		// 骨架不许被抹：行数一致 + 限定名与形参名两边都在。
		if got, want := strings.Count(masked, "\n"), strings.Count(unmasked, "\n"); got != want {
			t.Fatalf("%s 抹值之后行数变了：%d vs %d\n%s\n---\n%s", tc.typ, got, want, masked, unmasked)
		}
		for _, skeleton := range []string{"p_orders", "P_ORDERS", "@id", "P_ID", "p_cnt", "P_SP_OUT_2"} {
			if strings.Contains(unmasked, skeleton) && !strings.Contains(masked, skeleton) {
				t.Fatalf("%s 抹值时把骨架 %q 一起抹掉了：%q", tc.typ, skeleton, masked)
			}
		}
		// ? 的个数 = 带值的入参个数（IN 与 IN OUT），OUT 位一个都不该有。
		if got := strings.Count(masked, procedureHistoryMask); got != 2 {
			t.Fatalf("%s 的 ? 有 %d 个，want 2（两个带值的入参）：%q", tc.typ, got, masked)
		}
	}
}

// TestMaskedProcedureCallDoesNotTouchOriginal 钉 `masked()` 是值接收者那一步：
// 拍历史快照不许把弹窗自己要用的那份改了。写成指针接收者的症状是界面报「执行成功」、
// 服务端收到的是一串 ?。
func TestMaskedProcedureCallDoesNotTouchOriginal(t *testing.T) {
	call := procScriptFixture(config.ProfileMSSQL, "[dbo].[p_orders]")
	_ = call.masked()
	if call.hideValues {
		t.Fatal("masked() 改了原对象（值接收者被写成了指针接收者）")
	}
	if !call.masked().hideValues {
		t.Fatal("masked() 没打开开关")
	}
	unmasked, err := call.script()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(unmasked, procedureHistoryMask) {
		t.Fatalf("原脚本被带上了 ?：%q", unmasked)
	}
}

// ---------------------------------------------------------------------------
// 第二层：真 SQLite——同一份名单读与清
// ---------------------------------------------------------------------------

// TestHistoryKindsShareOneLedger 三类动作写进同一张表、被同一份名单读回来，
// 而且按 id 倒序混排（不是按 kind 聚在一起——列表是"最近做过什么"，不是按动作归档）。
func TestHistoryKindsShareOneLedger(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	resetQueryHistory(t)

	recordSQLHistory(db.KindSQLQuery, queryHistoryScope{connection: "闸门库", database: "sales"},
		"SELECT 1", "成功", 1, time.Millisecond)
	recordSQLHistory(db.KindSQLPlan, queryHistoryScope{connection: "闸门库", database: "sales", schema: "dbo"},
		"SELECT 2", "成功", 2, time.Millisecond)
	recordSQLHistory(db.KindSQLProcedure, queryHistoryScope{connection: "闸门库", schema: "dbo"},
		"EXEC [dbo].[p] @id = ?", "成功", 3, time.Millisecond)

	entries, err := queryHistoryEntries(queryHistoryLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("读到 %d 条，want 3（三类动作共用一份名单）：%+v", len(entries), entries)
	}
	for i, want := range []db.HistoryKind{db.KindSQLProcedure, db.KindSQLPlan, db.KindSQLQuery} {
		if entries[i].Kind != want {
			t.Fatalf("第 %d 行的 kind = %q，want %q（倒序混排）", i, entries[i].Kind, want)
		}
	}
	// 三格各自归位：kind 换了列序没换，而"库与 Schema 写反"在这种实现里是自洽的。
	if entries[1].DatabaseName != "sales" || entries[1].SchemaName != "dbo" {
		t.Fatalf("计划那行的两格 = %q/%q，want sales/dbo", entries[1].DatabaseName, entries[1].SchemaName)
	}
	if entries[0].DatabaseName != "" || entries[0].SchemaName != "dbo" {
		t.Fatalf("过程那行的两格 = %q/%q，want 空/dbo", entries[0].DatabaseName, entries[0].SchemaName)
	}

	// 名单只给一类时仍要筛得动：这张表是**共享**的，别的模块将来读的是它自己那份名单，
	// 而不是另一颗函数——所以这里没有第二条读路，只有同一颗函数换一种名单。
	store, openErr := openQueryHistory()
	if store == nil {
		t.Fatalf("单例没打开: %s", openErr)
	}
	only, err := store.QueryKinds([]db.HistoryKind{db.KindSQLPlan}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(only) != 1 || only[0].Statement != "SELECT 2" || only[0].SchemaName != "dbo" {
		t.Fatalf("只读 sql_plan = %+v，want 一条且带 Schema 那一格", only)
	}
	if got, err := store.QueryKinds(nil, 10); err != nil || got != nil {
		t.Fatalf("空名单 = %+v / %v，want nil／无错（漏掉 WHERE 就是整表）", got, err)
	}

	// 每一类都能被这份名单清掉：漏一类的症状是"点了清空、列表空了、关掉再开又冒出来几行"。
	if err := clearQueryHistory(); err != nil {
		t.Fatal(err)
	}
	if entries, err := queryHistoryEntries(queryHistoryLimit); err != nil || len(entries) != 0 {
		t.Fatalf("清空之后还剩 %d 条 / %v", len(entries), err)
	}
}

// TestClearQueryHistoryLeavesOtherLedgers 钉"清空"的边界：这张表是**共享**的
// （api／profiler 两类常量早就在，只是目前没有读者），SQL 查询那一页的按钮只能清自己
// 那三类。越权清掉的不是"用户的垃圾"，是别的模块的账本。
func TestClearQueryHistoryLeavesOtherLedgers(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	resetQueryHistory(t)

	recordSQLHistory(db.KindAPI, queryHistoryScope{connection: "接口"}, "GET /patients", "成功", 0, time.Millisecond)
	recordSQLHistory(db.KindSQLQuery, queryHistoryScope{connection: "闸门库"}, "SELECT 1", "成功", 1, time.Millisecond)
	recordSQLHistory(db.KindSQLPlan, queryHistoryScope{connection: "闸门库"}, "SELECT 2", "成功", 1, time.Millisecond)
	recordSQLHistory(db.KindSQLProcedure, queryHistoryScope{connection: "闸门库"}, "EXEC p(?)", "成功", 1, time.Millisecond)

	entries, err := queryHistoryEntries(queryHistoryLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("列表读到 %d 条，want 3（别的模块那一行不许出现在这一页）：%+v", len(entries), entries)
	}
	if err := clearQueryHistory(); err != nil {
		t.Fatal(err)
	}
	path, err := config.FilePath(historyFileName)
	if err != nil {
		t.Fatal(err)
	}
	store, err := db.OpenHistoryStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	rest, err := store.QueryKinds([]db.HistoryKind{db.KindAPI}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 1 || rest[0].Statement != "GET /patients" {
		t.Fatalf("清空之后 API 那一行 = %+v，want 原样留着", rest)
	}
	// 空名单是空操作，不是"清整表"。
	if n, err := store.ClearKinds(nil); err != nil || n != 0 {
		t.Fatalf("空名单清了 %d 行 / %v，want 0／无错", n, err)
	}
	if rest, err := store.QueryKinds([]db.HistoryKind{db.KindAPI}, 10); err != nil || len(rest) != 1 {
		t.Fatalf("空名单那一次把 API 的行删了：%+v / %v", rest, err)
	}
}

// ---------------------------------------------------------------------------
// 第三层：接线
// ---------------------------------------------------------------------------

// TestPlanRunRecordsUserScriptNotExplain 走真的 `startPlanRun`（页签、会话、协程、回投全在），
// 断言落库那一句是**用户写的脚本**：不带 EXPLAIN 那层加工，也不带 USE 那句切库。
// 只测 recordSQLHistory 本体证不到这一条——"落哪一句"就是接线本身。
func TestPlanRunRecordsUserScriptNotExplain(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	resetQueryHistory(t)

	rec := &planRecorder{}
	driver := registerPlanDriver(t, rec)
	h := newQueryHarness(t, 1)
	t.Cleanup(func() { h.v.dropSession(h.page.sess, "test_end") })
	profile := &config.ConnectionProfile{Name: "计划闸门库", Type: config.ProfileMySQL}
	const script = "SELECT n FROM patients WHERE mrn = '住院号-000123';\nSELECT 2;"
	// 两格填成不同的名字：这一条钉的是"哪一格交给哪一列"，同值时写反了照样对得上。
	h.page.Database = "门库"
	h.page.Schema = "门Schema"

	req, err := planRequestFor(profile, script)
	if err != nil {
		t.Fatal(err)
	}
	h.v.startPlanRun(queryRunRequest{
		page: h.page, profile: profile, scope: "gate", driver: driver, dsn: "user=gate",
		script: sqlScript{Text: script}, plan: &req,
	})
	if !waitTabIdle(t, h) {
		t.Fatal("取计划没在 5 秒内结束")
	}

	entries, err := queryHistoryEntries(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("落库 %d 条，want 1：%+v", len(entries), entries)
	}
	entry := entries[0]
	if entry.Kind != db.KindSQLPlan {
		t.Fatalf("kind = %q，want sql_plan", entry.Kind)
	}
	if entry.Statement != script {
		t.Fatalf("落库语句 = %q，want 用户写的那段（含分号与换行的原文）", entry.Statement)
	}
	for _, product := range []string{"EXPLAIN", "SHOWPLAN", "USE "} {
		if strings.Contains(entry.Statement, product) {
			t.Fatalf("落库语句混进了计划加工品 %q：%q", product, entry.Statement)
		}
	}
	if entry.ConnectionID != "计划闸门库" || entry.DatabaseName != "门库" || entry.SchemaName != "门Schema" {
		t.Fatalf("作用域 = %+v，want 计划闸门库／门库／门Schema", entry)
	}
	// 行数格走的是 planResultRows：两条语句各回一份计划、每份一行 ⇒ 2，而不是"影响行数"。
	if entry.RowsAffected != 2 {
		t.Fatalf("行数 = %d，want 2", entry.RowsAffected)
	}
	if entry.Status != "成功" {
		t.Fatalf("状态 = %q（列表那格的红字判据认这一串，改成别的就把一次成功的取计划画成失败）", entry.Status)
	}
	// 负对照：发出去的那一句确实是加工过的计划语句——否则上面那条"没混进 EXPLAIN"
	// 只是因为整条路根本没跑起来而空转。
	if seq := strings.Join(rec.sequence(), "\n"); !strings.Contains(seq, "EXPLAIN SELECT n FROM patients") {
		t.Fatalf("驱动没收到 EXPLAIN 那一句：%s", seq)
	}

	// 失败那一档照记一行，状态格沿用公共那颗 queryHistoryRunStatus（与查询页签同口径，
	// 不特设"取计划失败"这种新文案）。
	failDriver := registerPlanDriver(t, &planRecorder{failOn: "SELECT n FROM patients"})
	badReq, err := planRequestFor(profile, script)
	if err != nil {
		t.Fatal(err)
	}
	h.v.startPlanRun(queryRunRequest{
		page: h.page, profile: profile, scope: "gate", driver: failDriver, dsn: "user=gate",
		script: sqlScript{Text: script}, plan: &badReq,
	})
	if !waitTabIdle(t, h) {
		t.Fatal("失败那次取计划没在 5 秒内结束")
	}
	entries, err = queryHistoryEntries(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("失败那次没落库（读到 %d 条）：%+v", len(entries), entries)
	}
	if entries[0].Status == "成功" || !strings.Contains(entries[0].Status, "取计划失败") {
		t.Fatalf("失败那次的状态 = %q，want 驱动给的原文", entries[0].Status)
	}
	if entries[0].Kind != db.KindSQLPlan || entries[0].Statement != script {
		t.Fatalf("失败那行 = %+v，want 同一类动作、同一段脚本", entries[0])
	}
}

// waitTabIdle 落帧等到这一页不再"执行中"。回投排在落账之后（生产代码里那一句
// recordSQLHistory 在 enqueueLoadResult 之前），所以这一句返回时账已经落了。
func waitTabIdle(t *testing.T, h *resultPanelHarness) bool {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && h.page.Running {
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	return !h.page.Running
}

// fakeProcedureRunner 是 `runProcedureCall` 的替身：把收到的那一份调用记下来，
// 按调用方指定的形状返回（结果集／错误／等到 ctx 取消为止）。
type fakeProcedureRunner struct {
	mu       sync.Mutex
	got      execProcedureCall
	database string
	err      error
	outcome  execProcedureOutcome
	// waitForCancel 让假执行器卡在 ctx 上直到被取消，返回的就是 ctx.Err()——取消那一档
	// 要的形状（真库里"取消"落到驱动的方式各家不同，这一档只问接线）。
	waitForCancel bool
	started       chan struct{}
}

func (f *fakeProcedureRunner) run(ctx context.Context, driver, dsn string, profile *config.ConnectionProfile,
	databaseName string, call execProcedureCall, limit int) (execProcedureOutcome, error) {
	f.mu.Lock()
	f.got = call
	f.database = databaseName
	f.mu.Unlock()
	if f.waitForCancel {
		if f.started != nil {
			close(f.started)
		}
		<-ctx.Done()
		return execProcedureOutcome{}, ctx.Err()
	}
	return f.outcome, f.err
}

func (f *fakeProcedureRunner) snapshot() (execProcedureCall, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.got, f.database
}

// newProcedureHistoryView 起一个"弹窗已开好、参数已填"的 View，但不碰排版：
// 这一族量的是接线（拍快照 → 执行 → 落账），布局层由 exec_procedure_test.go 那几族守。
func newProcedureHistoryView(t *testing.T) *View {
	t.Helper()
	v := NewView()
	v.execProcOpen = true
	v.execProcProfile = &config.ConnectionProfile{Type: config.ProfileMSSQL, Name: "过程闸门库",
		Host: "127.0.0.1", Port: 1433, User: "gate", Password: "gate-not-a-secret", Database: "sales"}
	v.execProcNode = &SchemaNode{Name: "p_orders", Kind: SchemaProcedure, Database: "sales", Schema: "dbo"}
	v.execProcObject = "[dbo].[p_orders]"
	v.execProcDatabase = "sales"
	v.setExecProcParams([]procParamMeta{
		{Name: "@id", Type: "varchar(32)", BaseType: "varchar", CharLen: 32, Direction: procParamIn},
		{Name: "cnt", Type: "int", BaseType: "int", Direction: procParamOut},
	})
	v.execProcRows[0].param.Value = "住院号-000123"
	return v
}

// awaitHistoryRows 等协程把账落够 want 行（写在 enqueueLoadResult **之前**，所以这里
// 不需要排空回投队列）。按"够几行"等而不是"有没有行"：同一个用例里连着点两次时，
// 后一次轮询会先读到前一次那一行，症状是"取消那档读成了失败那档的状态"。
func awaitHistoryRows(t *testing.T, want int) []db.HistoryEntry {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var entries []db.HistoryEntry
	for time.Now().Before(deadline) {
		entries, _ = queryHistoryEntries(10)
		if len(entries) >= want {
			return entries
		}
		time.Sleep(5 * time.Millisecond)
	}
	return entries
}

// TestProcedureDialogRecordsMaskedRowWhileExecutingRealValues 是本项的核心一条：
// 同一次点击产生**两份**脚本——交给执行的那一份带真值，落进账本的那一份只有 ?。
// 假执行器只替掉 runProcedureCall 那一颗，前面的快照与后面的落账都走真函数。
func TestProcedureDialogRecordsMaskedRowWhileExecutingRealValues(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	resetQueryHistory(t)
	closeLoggersForTest(t)

	v := newProcedureHistoryView(t)
	fake := &fakeProcedureRunner{outcome: execProcedureOutcome{Result: ResultSet{
		Columns: []ResultColumn{{Name: "a"}}, Rows: [][]string{{"1"}, {"2"}, {"3"}},
	}}}
	v.runExecProcedureWith(fake.run)
	if !v.execProcBusy {
		t.Fatal("前置：执行没进入忙态（根本没走到协程）")
	}
	entries := awaitHistoryRows(t, 1)
	if len(entries) != 1 {
		t.Fatalf("落库 %d 条，want 1：%+v", len(entries), entries)
	}
	entry := entries[0]
	if entry.Kind != db.KindSQLProcedure {
		t.Fatalf("kind = %q，want sql_procedure", entry.Kind)
	}
	if !strings.Contains(entry.Statement, "?") || strings.Contains(entry.Statement, "住院号-000123") {
		t.Fatalf("账本里那一句没抹值：%q", entry.Statement)
	}
	// 抹的是值，不是形状：EXEC 那一行与形参名必须还在。
	if !strings.Contains(entry.Statement, "EXEC [dbo].[p_orders] @id = ?") {
		t.Fatalf("抹值脚本的骨架变了：%q", entry.Statement)
	}
	if entry.Status != "成功" || entry.RowsAffected != 3 {
		t.Fatalf("状态/行数 = %q / %d，want 成功／3（结果集行数）", entry.Status, entry.RowsAffected)
	}
	if entry.ConnectionID != "过程闸门库" || entry.DatabaseName != "sales" || entry.SchemaName != "dbo" {
		t.Fatalf("作用域 = %+v，want 过程闸门库／sales／dbo", entry)
	}
	if strings.Contains(entry.Statement, "gate-not-a-secret") {
		t.Fatalf("连接串漏进账本：%q", entry.Statement)
	}
	// 另一侧：执行收到的是**没抹值**的那一份，而且值一字不差——这就是"账本≠执行"的分叉。
	gotCall, gotDatabase := fake.snapshot()
	if gotCall.hideValues {
		t.Fatalf("交给执行的脚本被抹了值（界面报成功、服务端收到 ?）：%+v", gotCall.Params)
	}
	unmasked, err := gotCall.script()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(unmasked, "住院号-000123") {
		t.Fatalf("执行那一份里没有真值：%q", unmasked)
	}
	if gotCall.Object != "[dbo].[p_orders]" || gotDatabase != "sales" {
		t.Fatalf("执行收到对象 %q／库 %q，want [dbo].[p_orders]／sales", gotCall.Object, gotDatabase)
	}
}

// TestProcedureDialogRecordsFailureAndCancelRow：失败与被取消的执行都要留下一行，
// 状态格用公共那颗 `queryHistoryRunStatus`——查询页签的取消留的就是错误原文，
// 三类动作在这一点上口径必须一致（不特设「已取消」这种第二套文案）。
func TestProcedureDialogRecordsFailureAndCancelRow(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	resetQueryHistory(t)
	closeLoggersForTest(t)

	failed := newProcedureHistoryView(t)
	failedRun := &fakeProcedureRunner{err: errors.New("ORA-06502: 数字溢出")}
	failed.runExecProcedureWith(failedRun.run)
	entries := awaitHistoryRows(t, 1)
	if len(entries) != 1 {
		t.Fatalf("失败那次落了 %d 条，want 1（记账与执行结果无关）：%+v", len(entries), entries)
	}
	if entries[0].Status != "ORA-06502: 数字溢出" {
		t.Fatalf("失败状态 = %q，want 错误原文", entries[0].Status)
	}
	if entries[0].Kind != db.KindSQLProcedure || !strings.Contains(entries[0].Statement, "?") {
		t.Fatalf("失败那行的 kind/语句 = %q / %q", entries[0].Kind, entries[0].Statement)
	}

	// 取消那一档：假执行器卡到 ctx 取消为止，用户点的那颗「取消」走真路径掐它。
	canceled := newProcedureHistoryView(t)
	started := make(chan struct{})
	canceledRun := &fakeProcedureRunner{waitForCancel: true, started: started}
	canceled.runExecProcedureWith(canceledRun.run)
	<-started
	canceled.cancelExecProcedure()
	entries = awaitHistoryRows(t, 2)
	if len(entries) != 2 {
		t.Fatalf("取消那次落了 %d 条，want 累计 2：%+v", len(entries), entries)
	}
	if entries[0].Status != queryHistoryRunStatus(context.Canceled) {
		t.Fatalf("取消那行的状态 = %q，want 与查询页签同一句（%q）",
			entries[0].Status, queryHistoryRunStatus(context.Canceled))
	}
	if entries[0].Kind != db.KindSQLProcedure {
		t.Fatalf("取消那行的 kind = %q", entries[0].Kind)
	}
	// 取消那一档的行数格是 0：假执行器没返回结果集，而"没结果"不等于"没记账"。
	if entries[0].RowsAffected != 0 {
		t.Fatalf("取消那行的行数 = %d，want 0", entries[0].RowsAffected)
	}
}

// ---------------------------------------------------------------------------
// 第四层：跨帧点击
// ---------------------------------------------------------------------------

// revealHistoryRowAt 扫出弹窗列表里第 index 行的可点坐标。
//
// 弹窗宽 760、高 460，居中于 1180×760 的窗口；列表体在标题带（约 44dp）之下、内衬 12dp
// 之后，再往下 40dp 是表头带，第一行在表头之下。行号做成参数是 #208 带来的：这一批
// 列表里同时有查询／计划／过程三行，只点第一行的闸门证明不了"每一类都开得住"。
// `history_test.go` 里的 `revealHistoryRow` 现在只是它的第一行别名。
func (h *completionPopupHarness) revealHistoryRowAt(index int) f32.Point {
	h.t.Helper()
	if index < 0 || index >= len(h.v.historyRows) {
		h.t.Fatalf("弹窗里没有第 %d 行（共 %d 行）", index, len(h.v.historyRows))
	}
	const cx, cy = 1180 / 2, 760 / 2
	// 只把**行指针**提到循环外：historyRow.click 是 widget.Clickable 值字段，
	// 抄一份 click 出来就脱离了布局里那颗真正的控件，Hovered() 永远假。
	// 切片元素是 *historyRow，ensureHistoryRows 扩容时不会换掉已有的行，所以指针稳定。
	row := h.v.historyRows[index]
	for y := float32(cy - 460/2 + 90); y < float32(cy+460/2-40); y += 4 {
		for x := float32(cx - 760/2 + 40); x < float32(cx+760/2-40); x += 8 {
			p := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
			h.frame()
			if row.click.Hovered() {
				return p
			}
		}
	}
	h.t.Fatalf("弹窗列表里扫不到第 %d 行的命中点", index)
	return f32.Point{}
}

// TestHistoryDialogOpensRowsByKind：三类动作并列在弹窗里，点存储过程那一行开出的页签
// **必须**带着"参数值不入库"那句提示，点计划那一行带的是"当时并没有执行"。
//
// 这一条为什么不能只靠纯函数：页签上的脚本是带 ? 的，而那一句跑不通——界面上唯一的
// 说明就是状态格那句提示。少了提示的症状是"开出来的页签看着就像当时跑过的那句"，
// 用户点执行才收到一句语法错误（§6.26.3 口径 4）。
func TestHistoryDialogOpensRowsByKind(t *testing.T) {
	h := newToolbarHarness(t, 1180)
	resetQueryHistory(t)
	recordSQLHistory(db.KindSQLQuery, queryHistoryScope{connection: "查询闸门库", database: "sales"},
		"SELECT 1", "成功", 1, time.Millisecond)
	recordSQLHistory(db.KindSQLPlan, queryHistoryScope{connection: "计划闸门库", database: "sales"},
		"SELECT 2", "成功", 1, time.Millisecond)
	recordSQLHistory(db.KindSQLProcedure, queryHistoryScope{connection: "过程闸门库", database: "sales", schema: "dbo"},
		"EXEC [dbo].[p_orders] @id = ?", "成功", 3, time.Millisecond)

	h.v.openHistoryDialog()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && len(h.v.historyEntries) < 3 {
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	if len(h.v.historyEntries) != 3 {
		t.Fatalf("弹窗读到 %d 条（loading=%v err=%q）：%+v",
			len(h.v.historyEntries), h.v.historyLoading,
			firstNonEmptyString(h.v.historyErr, queryHistoryLastError()), h.v.historyEntries)
	}

	before := len(h.v.pages)
	row := h.revealHistoryRowAt(0)
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Press, Position: row, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: row, Source: pointer.Mouse})
	h.frame()
	h.frame()
	if got := len(h.v.pages); got != before+1 {
		t.Fatalf("点过程那一行之后页签数 = %d，want %d", got, before+1)
	}
	loaded := h.v.pages[0]
	if loaded.Editor.Text() != "EXEC [dbo].[p_orders] @id = ?" {
		t.Fatalf("开出来的脚本 = %q", loaded.Editor.Text())
	}
	if !strings.Contains(loaded.Status, "参数值不入库") {
		t.Fatalf("状态格没说明值没记下来：%q", loaded.Status)
	}
	if loaded.Connection != "过程闸门库" || loaded.Database != "sales" || loaded.Schema != "dbo" {
		t.Fatalf("开出来的作用域 = %q/%q/%q，want 过程闸门库/sales/dbo",
			loaded.Connection, loaded.Database, loaded.Schema)
	}
	if h.v.historyOpen {
		t.Fatal("载入之后弹窗没关")
	}

	// 计划那一行：提示说的是"当时并没有执行"，不是"值没记下来"。
	h.v.openHistoryDialog()
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && len(h.v.historyRows) < 3 {
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	if len(h.v.historyRows) < 2 {
		t.Fatalf("重开弹窗只剩 %d 行：%+v", len(h.v.historyRows), h.v.historyEntries)
	}
	planRow := h.revealHistoryRowAt(1)
	planBefore := len(h.v.pages)
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Press, Position: planRow, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: planRow, Source: pointer.Mouse})
	h.frame()
	h.frame()
	if got := len(h.v.pages); got != planBefore+1 {
		t.Fatalf("点计划那一行之后页签数 = %d，want %d", got, planBefore+1)
	}
	planPage := h.v.pages[0]
	if planPage.Editor.Text() != "SELECT 2" {
		t.Fatalf("计划那一行开出来的脚本 = %q", planPage.Editor.Text())
	}
	if !strings.Contains(planPage.Status, "并没有执行") {
		t.Fatalf("计划那一行的提示 = %q，want 说明当时没跑过", planPage.Status)
	}
	if strings.Contains(planPage.Status, "参数值") {
		t.Fatalf("计划那一行套了过程的提示：%q", planPage.Status)
	}
}
