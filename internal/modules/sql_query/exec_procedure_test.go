package sql_query

import (
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

func TestMSSQLProcedureScriptKeepsDeclareExecSelectInOneBatch(t *testing.T) {
	call := execProcedureCall{
		Profile: &config.ConnectionProfile{Type: config.ProfileMSSQL},
		Object:  "[dbo].[p_orders]",
		Params: []*execProcParam{
			{Name: "@id", Type: "int", BaseType: "int", Direction: procParamIn, Value: "7"},
			{Name: "count", Type: "int", BaseType: "int", Direction: procParamOut},
			{Name: "note", Type: "nvarchar(20)", BaseType: "nvarchar", CharLen: 20, Direction: procParamInOut, Value: "回'写"},
		},
	}
	want := strings.Join([]string{
		"DECLARE @count int;",
		"DECLARE @note nvarchar(20) = N'回''写';",
		"EXEC [dbo].[p_orders] @id = 7, @count = @count OUTPUT, @note = @note OUTPUT;",
		"SELECT N'count' AS [参数], CONVERT(nvarchar(max), @count) AS [值]",
		"UNION ALL",
		"SELECT N'note' AS [参数], CONVERT(nvarchar(max), @note) AS [值];",
	}, "\n")
	script, err := call.script()
	if err != nil {
		t.Fatal(err)
	}
	if script != want {
		t.Fatalf("script =\n%q\nwant\n%q", script, want)
	}
	// 回读那条 SELECT 必须是批次里最后的语句：读取端据此把它和过程自己的行集分开，
	// 顺序一变就认错主结果。
	if strings.LastIndex(script, "SELECT N'") < strings.LastIndex(script, "EXEC ") {
		t.Fatalf("回读 SELECT 不在 EXEC 之后: %q", script)
	}
}

// T-SQL 的 OUTPUT 形参是双向的：目录只能告诉我们是 OUT，用户在 OUT 行填了初值
// 就必须带进过程（实机上是拿不到的，症状是「填了值过程里读到 NULL」）。留空时保持
// 裸 DECLARE，别把「没填」变成一次显式 NULL 赋值。
func TestMSSQLOutParamSeedsDeclareOnlyWhenFilled(t *testing.T) {
	call := execProcedureCall{
		Profile: &config.ConnectionProfile{Type: config.ProfileMSSQL},
		Object:  "[dbo].[p_orders]",
		Params: []*execProcParam{
			{Name: "seeded", Type: "int", BaseType: "int", Direction: procParamOut, Value: "21"},
			{Name: "blank", Type: "nvarchar(20)", BaseType: "nvarchar", CharLen: 20, Direction: procParamOut},
		},
	}
	want := strings.Join([]string{
		"DECLARE @seeded int = 21;",
		"DECLARE @blank nvarchar(20);",
		"EXEC [dbo].[p_orders] @seeded = @seeded OUTPUT, @blank = @blank OUTPUT;",
		"SELECT N'seeded' AS [参数], CONVERT(nvarchar(max), @seeded) AS [值]",
		"UNION ALL",
		"SELECT N'blank' AS [参数], CONVERT(nvarchar(max), @blank) AS [值];",
	}, "\n")
	script, err := call.script()
	if err != nil {
		t.Fatal(err)
	}
	if script != want {
		t.Fatalf("script =\n%q\nwant\n%q", script, want)
	}
}

func TestMySQLProcedureScriptRoutesOutParamsThroughSessionVars(t *testing.T) {
	call := execProcedureCall{
		Profile: &config.ConnectionProfile{Type: config.ProfileMySQL},
		Object:  "`sales`.`p_orders`",
		Params: []*execProcParam{
			{Name: "p_id", Type: "int", BaseType: "int", Direction: procParamIn, Value: "7"},
			{Name: "p_cnt", Type: "int", BaseType: "int", Direction: procParamOut},
			{Name: "p_tag", Type: "varchar(10)", BaseType: "varchar", CharLen: 10, Direction: procParamInOut, Value: "ab"},
		},
	}
	want := "SET @P_SP_OUT_3 = 'ab';\n" +
		"CALL `sales`.`p_orders`(7, @P_SP_OUT_2, @P_SP_OUT_3);\n" +
		"SELECT @P_SP_OUT_2 AS `p_cnt`, @P_SP_OUT_3 AS `p_tag`;"
	script, err := call.script()
	if err != nil {
		t.Fatal(err)
	}
	if script != want {
		t.Fatalf("script = %q, want %q", script, want)
	}
}

func TestOracleProcedureScriptUsesLocalVarsButExecutesWithBinds(t *testing.T) {
	call := execProcedureCall{
		Profile: &config.ConnectionProfile{Type: config.ProfileOracle},
		Object:  `"SALES"."P_ORDERS"`,
		Params: []*execProcParam{
			{Name: "P_ID", Type: "NUMBER", BaseType: "number", Direction: procParamIn, Value: "7"},
			{Name: "P_TAG", Type: "VARCHAR2(20)", BaseType: "varchar2", CharLen: 20, Direction: procParamInOut, Value: "ab"},
			{Name: "P_OUT", Type: "VARCHAR2(20)", BaseType: "varchar2", CharLen: 20, Direction: procParamOut},
		},
	}
	want := "DECLARE\n" +
		"  V_OUT_1 VARCHAR2(20) := 'ab';\n" +
		"  V_OUT_2 VARCHAR2(20);\n" +
		"BEGIN\n" +
		`  "SALES"."P_ORDERS"("P_ID" => 7, "P_TAG" => V_OUT_1, "P_OUT" => V_OUT_2);` + "\n" +
		"END;"
	script, err := call.script()
	if err != nil {
		t.Fatal(err)
	}
	if script != want {
		t.Fatalf("script =\n%q\nwant\n%q", script, want)
	}
	// 弹窗执行的那一段走绑定变量，否则 go-ora 拿不回 OUT 值；复制/送进页签的那一份
	// 走局部变量，否则贴到 SQL*Plus 里根本跑不了。两条路径必须同时成立。
	block, binds, err := call.oracleBlock()
	if err != nil {
		t.Fatal(err)
	}
	if len(binds) != 2 || binds[0].slot != 1 || binds[1].slot != 2 {
		t.Fatalf("binds = %+v", binds)
	}
	if !strings.Contains(block, `"P_TAG" => :1`) || !strings.Contains(block, `"P_OUT" => :2`) {
		t.Fatalf("执行块未使用绑定变量: %q", block)
	}
	if strings.Contains(script, "=> :") {
		t.Fatalf("复制出去的脚本混进了绑定占位符: %q", script)
	}
}

func TestExecProcLiteralByType(t *testing.T) {
	tests := []struct {
		name        string
		profile     config.ProfileType
		noBackslash bool
		param       *execProcParam
		want        string
	}{
		{"空值按 NULL", config.ProfileMSSQL, false, &execProcParam{Name: "a", BaseType: "varchar"}, "NULL"},
		{"宽文本加 N 前缀", config.ProfileMSSQL, false, &execProcParam{Name: "a", BaseType: "nvarchar", Value: "中文"}, "N'中文'"},
		{"普通文本不加 N", config.ProfileMSSQL, false, &execProcParam{Name: "a", BaseType: "varchar", Value: "abc"}, "'abc'"},
		{"单引号翻倍", config.ProfileMySQL, false, &execProcParam{Name: "a", BaseType: "varchar", Value: "it's"}, "'it''s'"},
		// MySQL 默认档里反斜杠转义下一字节，所以必须翻倍；NO_BACKSLASH_ESCAPES 档反过来，
		// 在那里翻倍就是往库里写两个。档位由执行它的那条会话的 @@sql_mode 定。
		{"MySQL 默认档翻倍反斜杠", config.ProfileMySQL, false, &execProcParam{Name: "a", BaseType: "varchar", Value: `C:\new`}, `'C:\\new'`},
		{"MySQL 特殊档原样留反斜杠", config.ProfileMySQL, true, &execProcParam{Name: "a", BaseType: "varchar", Value: `C:\new`}, `'C:\new'`},
		// 另外三家的字符串字面量不吃反斜杠：改成"也翻倍"就是把对的写成错的（§6.20.13）。
		{"MSSQL 不动反斜杠", config.ProfileMSSQL, false, &execProcParam{Name: "a", BaseType: "nvarchar", Value: `C:\new`}, `N'C:\new'`},
		{"Oracle 不动反斜杠", config.ProfileOracle, false, &execProcParam{Name: "a", BaseType: "varchar2", Value: `C:\new`}, `'C:\new'`},
		{"日期字面量", config.ProfileOracle, false, &execProcParam{Name: "a", BaseType: "date", Value: "2024-01-31"}, "DATE '2024-01-31'"},
		{"时间戳走 TO_DATE", config.ProfileOracle, false, &execProcParam{Name: "a", BaseType: "timestamp", Value: "2024-01-31 13:45:00"}, "TO_DATE('2024-01-31 13:45:00', 'YYYY-MM-DD HH24:MI:SS')"},
		{"布尔用 TRUE", config.ProfileOracle, false, &execProcParam{Name: "a", BaseType: "boolean", Value: "1"}, "TRUE"},
		{"布尔用 1", config.ProfileMSSQL, false, &execProcParam{Name: "a", BaseType: "bit", Value: "true"}, "1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := execProcLiteral(tc.profile, tc.param, tc.noBackslash)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("literal = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidateExecProcParamsReportsFirstProblem(t *testing.T) {
	tests := []struct {
		name     string
		profile  config.ProfileType
		params   []*execProcParam
		contains string
	}{
		{"缺名字", config.ProfileMSSQL, []*execProcParam{{Type: "int", BaseType: "int"}}, "未命名"},
		{"名字里有分隔符", config.ProfileMSSQL, []*execProcParam{{Name: "a b", Type: "int", BaseType: "int"}}, "只能使用字母"},
		{"类型串想越狱", config.ProfileMSSQL, []*execProcParam{{Name: "a", Type: "int; DROP TABLE t", BaseType: "int"}}, "无法用于声明变量"},
		{"数值填了文本", config.ProfileMSSQL, []*execProcParam{{Name: "a", Type: "int", BaseType: "int", Value: "1; DROP TABLE t"}}, "无法解析"},
		{"超长", config.ProfileMSSQL, []*execProcParam{{Name: "a", Type: "nvarchar(3)", BaseType: "nvarchar", CharLen: 3, Value: "abcd"}}, "最长 3"},
		{"出参没类型", config.ProfileMSSQL, []*execProcParam{{Name: "a", BaseType: "int", Direction: procParamOut}}, "需要填写类型"},
		{"日期格式不对", config.ProfileOracle, []*execProcParam{{Name: "a", Type: "DATE", BaseType: "date", Value: "31/01/2024"}}, "2024-01-31"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			msg := validateExecProcParams(tc.profile, tc.params)
			if !strings.Contains(msg, tc.contains) {
				t.Fatalf("校验提示 = %q, 期望包含 %q", msg, tc.contains)
			}
		})
	}
	if msg := validateExecProcParams(config.ProfileMSSQL, []*execProcParam{
		{Name: "@id", Type: "int", BaseType: "int", Value: "7"},
		{Name: "note", Type: "nvarchar(20)", BaseType: "nvarchar", CharLen: 20, Direction: procParamInOut, Value: "回'写"},
	}); msg != "" {
		t.Fatalf("合法参数被拒: %q", msg)
	}
}

func TestExecProcObjectNameQuotesPerDialect(t *testing.T) {
	node := func(p config.ProfileType) *SchemaNode {
		switch p {
		case config.ProfileMySQL:
			return &SchemaNode{Name: "p_orders", Kind: SchemaProcedure, Database: "sales"}
		case config.ProfileOracle:
			return &SchemaNode{Name: "P_ORDERS", Kind: SchemaProcedure, Payload: "SALES"}
		case config.ProfilePostgres:
			return &SchemaNode{Name: "p_orders", Kind: SchemaProcedure, Database: "sales", Schema: "sales"}
		default:
			return &SchemaNode{Name: "p_orders", Kind: SchemaProcedure, Database: "sales", Schema: "dbo"}
		}
	}
	tests := []struct {
		profile config.ProfileType
		want    string
	}{
		{config.ProfileMySQL, "`sales`.`p_orders`"},
		{config.ProfileOracle, `"SALES"."P_ORDERS"`},
		// PG 走双引号（与 Oracle 同字符、折叠方向相反），以前落 default 会被包成 [方括号]。
		{config.ProfilePostgres, `"sales"."p_orders"`},
		{config.ProfileMSSQL, "[dbo].[p_orders]"},
	}
	for _, tc := range tests {
		p := &config.ConnectionProfile{Type: tc.profile}
		if got := execProcObjectName(node(tc.profile), p); got != tc.want {
			t.Fatalf("%s 目标名 = %q, want %q", tc.profile, got, tc.want)
		}
	}
	// PG 的 schema 缺一格时不补空引用（`""."p"` 是语法错），只引用过程名。
	pg := &config.ConnectionProfile{Type: config.ProfilePostgres}
	if got := execProcObjectName(&SchemaNode{Name: "p_orders", Kind: SchemaProcedure}, pg); got != `"p_orders"` {
		t.Fatalf("无 schema 的 PG 目标名 = %q", got)
	}
}

func TestNarrowMySQLOutParamsMatchesOtherDialectShape(t *testing.T) {
	wide := ResultSet{
		Columns: []ResultColumn{{Name: "p_cnt"}, {Name: "p_tag"}},
		Rows:    [][]string{{"12", ""}},
	}
	got := narrowMySQLOutParams(wide)
	if len(got.Columns) != 2 || got.Columns[0].Name != "参数" || got.Columns[1].Name != "值" {
		t.Fatalf("columns = %+v", got.Columns)
	}
	want := [][]string{{"p_cnt", "12"}, {"p_tag", "NULL"}}
	if len(got.Rows) != len(want) {
		t.Fatalf("rows = %+v, want %+v", got.Rows, want)
	}
	for i := range want {
		if got.Rows[i][0] != want[i][0] || got.Rows[i][1] != want[i][1] {
			t.Fatalf("rows = %+v, want %+v", got.Rows, want)
		}
	}
}

// execProcUIHarness 用真实 input.Router 逐帧驱动弹窗布局。离屏 Context 没有事件源，
// 「点了 × 结果整张表没了」「右侧按钮没贴边」这类问题只有走路由器才测得出来。
type execProcUIHarness struct {
	t     *testing.T
	v     *View
	r     input.Router
	gtx   gio.Context
	frame func()
}

func newExecProcUIHarness(t *testing.T, metas []procParamMeta) *execProcUIHarness {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := newTestView()
	h := &execProcUIHarness{t: t, v: v, gtx: gio.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}}
	// 命中树与焦点队列都长在 Router 身上，Source 与 Frame 必须是同一个实例。
	h.gtx.Source = h.r.Source()
	th := theme.New()
	h.frame = func() {
		h.gtx.Reset()
		h.gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(h.gtx, th)
		h.r.Frame(h.gtx.Ops)
	}
	v.execProcOpen = true
	v.execProcProfile = &config.ConnectionProfile{Type: config.ProfileMSSQL, Name: "本地"}
	v.execProcNode = &SchemaNode{Name: "p_orders", Kind: SchemaProcedure, Database: "sales", Schema: "dbo"}
	v.execProcObject = "[dbo].[p_orders]"
	v.setExecProcParams(metas)
	h.frame()
	h.frame()
	if !v.execProcOpen {
		t.Fatal("弹窗未打开")
	}
	if len(v.execProcRows) != len(metas) {
		t.Fatalf("行数 = %d, want %d", len(v.execProcRows), len(metas))
	}
	return h
}

// revealKick 扫出第 row 行删除按钮命中区的中心坐标。按钮位置由弹性列推出来，把坐标
// 写死会随任何一次布局改动失效；取中心而不是首个命中点，是因为上下平移一整行时只有
// 中心能准确落到邻居行的同一列上。
func (h *execProcUIHarness) revealKick(row int) f32.Point {
	h.t.Helper()
	kick := h.v.execProcRows[row].remove
	for x := float32(700); x <= 1140; x += 4 {
		first, last := float32(-1), float32(-1)
		for y := float32(60); y <= 640; y += 2 {
			p := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
			h.frame()
			if !kick.Clicked().Hovered() {
				continue
			}
			if first < 0 {
				first = y
			}
			last = y
		}
		if first >= 0 {
			return f32.Pt(x, (first+last)/2)
		}
	}
	h.t.Fatalf("第 %d 行的删除按钮没有可命中的坐标", row)
	return f32.Point{}
}

// clickAt 把按下与松开分两帧投递：Clickable 要看到跨帧的 Press→Release 才算一次点击。
func (h *execProcUIHarness) clickAt(p f32.Point) {
	h.t.Helper()
	h.r.Queue(pointer.Event{Kind: pointer.Press, Position: p, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: p, Source: pointer.Mouse})
	h.frame()
	h.frame()
}

// execProcCardRight 是 1180x760 视口下弹窗卡片的右边界：宽 900dp，水平居中。
const execProcCardRight = 1040

// revealFromRight 从窗口右缘向左扫，返回第一个能命中该控件的坐标。右对齐的控件离
// 右缘最近，反向扫描比整窗遍历快一个量级。
func (h *execProcUIHarness) revealFromRight(clickable func() *widget.Clickable) (f32.Point, bool) {
	for x := float32(1139); x >= 150; x -= 10 {
		for y := float32(55); y <= 705; y += 8 {
			p := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
			h.frame()
			if clickable().Hovered() {
				return p, true
			}
		}
	}
	return f32.Point{}, false
}

// TestExecProcedureEdgeControlsStayInsideCard 贴在行右侧的控件必须落在卡片以内。
// 弹性占位写成「回报整宽的 Rigid」时，按钮会被推到卡片裁剪之外：看不见，也点不到。
func TestExecProcedureEdgeControlsStayInsideCard(t *testing.T) {
	h := newExecProcUIHarness(t, []procParamMeta{
		{Name: "id", Type: "int", BaseType: "int"},
	})
	probes := []struct {
		name string
		fn   func() *widget.Clickable
	}{
		{"标题栏关闭", h.v.execProcHeaderClose.Clicked},
		{"读取参数", h.v.execProcRead.Clicked},
		{"底部关闭", h.v.execProcCloseBtn.Clicked},
	}
	for _, probe := range probes {
		p, ok := h.revealFromRight(probe.fn)
		if !ok {
			t.Fatalf("%s 在弹窗里没有任何可命中坐标", probe.name)
		}
		if int(p.X) > execProcCardRight {
			t.Fatalf("%s 落在卡片右缘之外: x=%v, 卡片右边=%d", probe.name, p.X, execProcCardRight)
		}
	}
}

// TestExecProcedureRowKickDeletesOnlyThatRow 手工行的 × 只删自己那一行，也不顺手
// 关掉弹窗。
func TestExecProcedureRowKickDeletesOnlyThatRow(t *testing.T) {
	h := newExecProcUIHarness(t, []procParamMeta{
		{Name: "id", Type: "int", BaseType: "int"},
	})
	h.v.appendExecProcRow(nil)
	h.v.appendExecProcRow(nil)
	h.frame()
	h.frame()
	if got := len(h.v.execProcRows); got != 3 {
		t.Fatalf("初始行数 = %d, want 3", got)
	}

	hit := h.revealKick(1)
	// 值列是唯一的弹性列。把它换成定宽，× 就会贴回文字尾巴；左边界取窗口宽度的
	// 四分之三，弹性布局正常时远在这之后，列一塌就必然越界。
	if hit.X < 900 {
		t.Fatalf("删除按钮没有贴在行右侧: x = %v", hit.X)
	}
	h.clickAt(hit)

	if got := len(h.v.execProcRows); got != 2 {
		t.Fatalf("点击 × 后行数 = %d, want 2", got)
	}
	if !h.v.execProcOpen {
		t.Fatal("点击行内 × 顺带关掉了弹窗")
	}
	if h.v.execProcRows[0].param.Name != "id" {
		t.Fatalf("元数据行被误删: %+v", h.v.execProcRows[0].param)
	}
	if !h.v.execProcRows[1].param.Manual {
		t.Fatal("剩下的手工行不是原来的第三行")
	}
}

// TestExecProcedureMetadataRowKickIsInert 形参名与方向属于过程定义，删掉只会让调用
// 少一个实参。元数据行的 × 必须保持不可点，而不是点下去再等服务器报错。
func TestExecProcedureMetadataRowKickIsInert(t *testing.T) {
	h := newExecProcUIHarness(t, []procParamMeta{
		{Name: "id", Type: "int", BaseType: "int"},
		{Name: "cnt", Type: "int", BaseType: "int", Direction: procParamOut},
	})
	h.v.appendExecProcRow(nil)
	h.v.appendExecProcRow(nil)
	h.frame()
	h.frame()
	if !h.v.execProcRows[0].remove.Disabled {
		t.Fatal("元数据行的删除按钮未被停用")
	}
	if h.v.execProcRows[2].remove.Disabled {
		t.Fatal("手工行的删除按钮被误停用")
	}
	// 停用中的按钮不收悬停，探不出自己的命中区。所以用两条手工行的命中中心定出行距，
	// 再把同一个 x 按行距平移到元数据行的中心——这打中的确实是那一列的那一行。
	upper := h.revealKick(2)
	lower := h.revealKick(3)
	pitch := lower.Y - upper.Y
	if pitch <= 0 {
		t.Fatalf("两条手工行的命中中心没有上下排开: upper=%v lower=%v", upper, lower)
	}
	for _, row := range []int{1, 0} {
		p := f32.Pt(upper.X, upper.Y-float32(2-row)*pitch)
		h.clickAt(p)
		if got := len(h.v.execProcRows); got != 4 {
			t.Fatalf("点第 %d 行（元数据行）的 × 后行数变成 %d, want 4 (hit=%v)", row, got, p)
		}
	}
	// 同一列的落点确实能删行，否则上面两次「没删掉」只是没点到。
	h.clickAt(upper)
	if got := len(h.v.execProcRows); got != 3 {
		t.Fatalf("落点校验失败：手工行的 × 也删不掉，行数 = %d", got)
	}
}

// TestExecProcedureEscapeClosesDialogUnlessRunning Esc 是弹窗的键盘出口，但执行中
// 必须无效——把窗口关掉而后台还在写结果队列，是最难复现的一类崩溃。
func TestExecProcedureEscapeClosesDialogUnlessRunning(t *testing.T) {
	h := newExecProcUIHarness(t, []procParamMeta{
		{Name: "id", Type: "int", BaseType: "int"},
	})
	h.v.execProcBusy = true
	h.frame()
	h.r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	h.frame()
	if !h.v.execProcOpen {
		t.Fatal("执行中按 Esc 关掉了弹窗")
	}

	h.v.execProcBusy = false
	h.frame()
	h.r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	h.frame()
	if h.v.execProcOpen {
		t.Fatal("按 Esc 未关闭弹窗")
	}
	if h.v.execProcModal.Visible {
		t.Fatal("弹窗关闭后遮罩仍在")
	}
}
