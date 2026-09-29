package sql_query

import (
	"context"
	"gioui.org/f32"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
)

// 本文件是「执行反馈」这一族的闸门：结果是不是全量（截断标记）、写语句改了几行、
// 以及在什么条件下这些反馈真的能被用户看见。三条都属于「文档以为已经做对了」的
// 那类缺陷——单测只调 applyResult/只调纯函数，屏幕上却什么也不显示。

// TestTruncatedMarkerSurvivesLayoutFrame 是截断标记的回归闸门。
//
// 页签文案每帧由 layoutResultBand 重写，而 applyResult 只在结果落地时写一次。
// 旧实现两处各算各的：applyResult 带 `·已截断`、layoutResultBand 不带，于是
// 标记活不过一帧，屏幕上从来没出现过；只调 applyResult 的那条单测照样绿。
// 这条闸门必须**走一帧真实排版**才算数。
//
// ⚠ 夹具必须把 page.Status 写上：`resultActivated()` 判的是「页内有没有状态可看」，
// 状态为空时结果框整块不排版，layoutResultBand 也不会跑——那样断言就成了假绿
// （第一版就是这么写的，负对照当场把它戳穿：把标签改回旧写法它照样 PASS）。
func TestTruncatedMarkerSurvivesLayoutFrame(t *testing.T) {
	h := newQueryHarness(t, 1)
	h.v.applyResult(h.page, ResultSet{
		Columns:   []ResultColumn{{Name: "n", Type: "INT"}},
		Rows:      [][]string{{"1"}},
		Truncated: true,
	})
	h.page.Status = executionStatusText(ResultSet{Columns: []ResultColumn{{Name: "n"}}, Rows: [][]string{{"1"}}},
		executionSummary{Statements: 1}, 12*time.Millisecond)
	h.frame() // 关键：结果框真的排了版，layoutResultBand 会在这里重写标签
	if got := h.v.ResultTab.Label; got != "结果集 1 (1 行·已截断)" {
		t.Fatalf("排版后页签标题=%q，截断标记被覆写掉了", got)
	}

	// 反向：未截断的结果不许长出标记（否则「都带标记」跟「都不带」一样没用）。
	h.v.applyResult(h.page, ResultSet{
		Columns: []ResultColumn{{Name: "n", Type: "INT"}},
		Rows:    [][]string{{"1"}},
	})
	h.frame()
	if got := h.v.ResultTab.Label; got != "结果集 1 (1 行)" {
		t.Fatalf("未截断结果的页签标题=%q，不该带截断标记", got)
	}
}

// TestExecutionStatusTextReportsRowsAffected 锁住写语句的影响行数在文案里存在。
//
// 影响行数原先在 executeQuery 里就被 `_` 接掉，整条链路上只有这个字符串能证明
// 它活着；所以这里按「有没有 DML / 几条语句 / 有没有结果列」逐档断文案。
func TestExecutionStatusTextReportsRowsAffected(t *testing.T) {
	withCols := ResultSet{Columns: []ResultColumn{{Name: "n"}}, Rows: [][]string{{"1"}, {"2"}}}
	noCols := ResultSet{}

	cases := []struct {
		name    string
		rs      ResultSet
		summary executionSummary
		want    string
	}{
		{
			name:    "单条 UPDATE 报影响行数",
			rs:      noCols,
			summary: executionSummary{Statements: 1, DML: 1, RowsAffected: 3},
			want:    "执行成功: 影响 3 行，耗时 12 ms",
		},
		{
			name:    "多条写语句带条数",
			rs:      noCols,
			summary: executionSummary{Statements: 2, DML: 2, RowsAffected: 7},
			want:    "执行成功: 2 条语句，影响 7 行，耗时 12 ms",
		},
		{
			name:    "纯 DDL 不报影响 0 行",
			rs:      noCols,
			summary: executionSummary{Statements: 1},
			want:    "执行成功: 耗时 12 ms",
		},
		{
			name:    "单条查询保持原样",
			rs:      withCols,
			summary: executionSummary{Statements: 1},
			want:    "查询成功: 2 行，1 列，耗时 12 ms",
		},
		{
			name:    "混合脚本两个数都报",
			rs:      withCols,
			summary: executionSummary{Statements: 3, DML: 1, RowsAffected: 3},
			want:    "查询成功: 3 条语句，2 行，1 列（其中 1 条写语句影响 3 行），耗时 12 ms",
		},
	}
	for _, tc := range cases {
		got := executionStatusText(tc.rs, tc.summary, 12*time.Millisecond)
		if got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}

	// 反向兜底：写语句的文案里必须出现「影响」，丢掉影响行数的实现不能靠改措辞蒙混过关。
	if got := executionStatusText(noCols, executionSummary{Statements: 1, DML: 1, RowsAffected: 5}, time.Second); !strings.Contains(got, "影响 5 行") {
		t.Fatalf("写语句文案里没有影响行数: %q", got)
	}
}

func TestExecutionStatusTextUsesDisplayedResultSet(t *testing.T) {
	results := []ResultSet{
		{
			Columns: []ResultColumn{{Name: "first"}},
			Rows:    [][]string{{"1"}},
		},
		{
			Columns: []ResultColumn{{Name: "second"}, {Name: "extra"}},
			Rows:    [][]string{{"2", "x"}, {"3", "y"}},
		},
	}
	got := executionStatusTextForResults(results,
		executionSummary{Statements: 1, ResultSets: 2}, 12*time.Millisecond)
	want := "查询成功: 2 个结果集，1 条语句，当前显示 1 行，1 列，耗时 12 ms"
	if got != want {
		t.Fatalf("多结果集状态 = %q, want %q", got, want)
	}
}

// TestDialectLabelFollowsConnectionNotText 锁住「方言由连接决定」。
//
// 旧实现 dialectLabel(sqlText) 只看文本里有没有 "PL/SQL"，其余一律 "T-SQL"，
// 于是 MySQL 连接的执行条显示「T-SQL」。这条闸门同时钉住未连接那一档不再
// 假装成某个方言。
func TestDialectLabelFollowsConnectionNotText(t *testing.T) {
	cases := []struct {
		name string
		p    *config.ConnectionProfile
		want string
	}{
		{"mssql", &config.ConnectionProfile{Type: config.ProfileMSSQL}, "T-SQL"},
		{"oracle", &config.ConnectionProfile{Type: config.ProfileOracle}, "PL/SQL"},
		{"mysql", &config.ConnectionProfile{Type: config.ProfileMySQL}, "MySQL"},
		{"postgres", &config.ConnectionProfile{Type: config.ProfilePostgres}, "PostgreSQL"},
		{"认不出的类型", &config.ConnectionProfile{Type: config.ProfileType("db2")}, "SQL"},
		{"未连接", nil, "未连接"},
	}
	for _, tc := range cases {
		if got := dialectLabelForProfile(tc.p); got != tc.want {
			t.Errorf("%s: 方言标签=%q, want %q", tc.name, got, tc.want)
		}
	}
	// 在册的数据库类型不允许落到通用的 "SQL"：那一档是「不知道是什么方言」的意思，
	// 出现在工具栏上就说明新加的方言漏了这一处 switch。
	for _, typ := range config.DatabaseProfileTypes {
		if got := dialectLabelForProfile(&config.ConnectionProfile{Type: typ}); got == "SQL" || got == "未连接" {
			t.Errorf("%s 的方言标签落到了 %q", typ, got)
		}
	}
}

// TestResultFooterKeepsStatusVisibleWithRows 锁住「反馈与统计同时可见」。
//
// 旧实现里两者互斥（有结果行就只画统计），而这个模块没有 toast，于是
// 「已导出: 路径」「·已截断」这类反馈在有结果时彻底看不见。
func TestResultFooterKeepsStatusVisibleWithRows(t *testing.T) {
	// 用真实页签对象（NewView 造的那种）而不是手搭的结构体：Grid 等字段由
	// newPage 初始化，手搭一份既容易漏字段，也证明不了生产路径的形状。
	h := newQueryHarness(t, 1)
	page := h.page
	page.ResultRows = 42
	page.Duration = 12 * time.Millisecond
	page.Status = "已导出: C:/Users/x/Downloads/query_1.csv"

	left, right := resultFooterText(page)
	if !strings.Contains(left, "已导出") {
		t.Fatalf("有结果行时左端没给状态反馈: left=%q", left)
	}
	if !strings.Contains(right, "共 42 行") {
		t.Fatalf("有结果行时右端没给行数统计: right=%q", right)
	}

	// 无结果行时右端不重复「共 0 行」；无状态时退回纯统计，保持既有观感。
	page.ResultRows = 0
	page.Status = "执行成功: 耗时 3 ms"
	if l, r := resultFooterText(page); l != page.Status || r != "" {
		t.Fatalf("无结果行时 footer = (%q, %q)，期望 (%q, \"\")", l, r, page.Status)
	}
	page.Status = ""
	page.ResultRows = 7
	if l, r := resultFooterText(page); !strings.Contains(l, "共 7 行") || r != "" {
		t.Fatalf("无状态时 footer = (%q, %q)，期望左端是行数统计", l, r)
	}
}

// TestMessageTabSelectionFollowsShowMessage 的说明见下。
//
// TestExportXLEscapesUntrustedCells 是导出转义的闸门。
//
// 结果集里的文本来自数据库，是不可信输入；XLS 走的是「HTML 表格改名成 .xls」这条
// 老路，不转义时一个含 `</td>` 的值就能破表、`<script>` 能注入标签。旧实现直接
// 拼 `"<td>" + cell + "</td>"`。
func TestExportXLEscapesUntrustedCells(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.xls")
	page := &QueryPage{Grid: components.NewDataGrid(nil, nil)}
	page.Grid.Columns = []components.Column{{Title: "a<b"}, {Title: "n"}}
	page.Grid.Rows = []components.Row{
		{Cells: []string{"safe", "1"}},
		{Cells: []string{"x</td></tr><tr><td>injected", "2"}},
		{Cells: []string{"a & b", "3"}},
	}

	if err := exportResultXLS(context.Background(), path, page, nil); err != nil {
		t.Fatalf("exportResultXLS: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)

	// 注入尝试必须以转义形式落盘，不能作为标签出现。
	if strings.Contains(out, "</td></tr><tr><td>injected") {
		t.Fatal("单元格内容未被转义，`</td>` 直接进了 HTML 结构")
	}
	if !strings.Contains(out, "&lt;/td&gt;") {
		t.Fatalf("转义后的单元格没出现: %s", out)
	}
	if strings.Contains(out, "a<b") || !strings.Contains(out, "a&lt;b") {
		t.Fatalf("列名未转义: %s", out)
	}
	if !strings.Contains(out, "a &amp; b") {
		t.Fatalf("`&` 未转义: %s", out)
	}
	// 结构完好：3 行数据 + 1 行表头 = 4 个 </tr>，容器只有一个 </table>。
	if got := strings.Count(out, "</tr>"); got != 4 {
		t.Fatalf("</tr> 数量 = %d, want 4（表格结构被单元格内容破坏了）", got)
	}
	if got := strings.Count(out, "</table>"); got != 1 {
		t.Fatalf("</table> 数量 = %d, want 1", got)
	}
}

// TestExportTargetPathAvoidsOverwrite 锁住「导出不覆盖已有文件」。
//
// 文件名只到秒（query_<unix>.<ext>），同一秒里连续导出两次会撞名；而「再导一次」
// 的语义就是「拿新数据」，静默盖掉前一份最不该发生。与 SFTP 下载同一条规矩。
func TestExportTargetPathAvoidsOverwrite(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1770000000, 0)

	first := exportTargetPath(dir, "CSV", "", now)
	if !strings.HasSuffix(first, "query_1770000000.csv") {
		t.Fatalf("首个导出路径 = %q", first)
	}
	if err := os.WriteFile(first, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	second := exportTargetPath(dir, "CSV", "", now)
	if second == first {
		t.Fatalf("同名时仍返回原路径 %q，会覆盖已有文件", second)
	}
	if !strings.HasSuffix(second, "query_1770000000_1.csv") {
		t.Fatalf("重名时的路径 = %q，期望追加编号", second)
	}
	// 扩展名大小写归一：格式选择器给的是大写，落盘一律小写。
	if got := exportTargetPath(dir, "XLSX", "", now); !strings.HasSuffix(got, ".xlsx") {
		t.Fatalf("扩展名未归一: %q", got)
	}
}

// TestNormalizeSchemaPathIgnoresFolderCounts 锁住刷新前后的路径可比性。
//
// 分类文件夹名里带对象计数（`表 (Tables - 12)`，schema_tree.go 的 AddTable/AddView
// 每次都会重写 Name），刷新前后同一条路径在字符串上并不相等；不归一化就会出现
// 「刷新后表数从 12 变 13，原先展开的那一支认不出来」。
func TestNormalizeSchemaPathIgnoresFolderCounts(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"/本机", "/本机"},
		{"/本机/MyDB/dbo", "/本机/MyDB/dbo"},
		{"/本机/MyDB/dbo/表 (Tables - 12)", "/本机/MyDB/dbo/表"},
		{"/本机/MyDB/dbo/视图 (Views - 3)", "/本机/MyDB/dbo/视图"},
		// 名字里本来就有括号和数字、但不是计数后缀的，不许被误伤。
		{"/本机/MyDB/dbo/orders (2024)", "/本机/MyDB/dbo/orders (2024)"},
		{"/本机/MyDB/dbo/t2 (x - 7)", "/本机/MyDB/dbo/t2"},
	}
	for _, tc := range cases {
		if got := normalizeSchemaPath(tc.in); got != tc.want {
			t.Errorf("normalizeSchemaPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// 同一棵树，刷新前是 12 张表、刷新后是 13 张：路径归一化后必须仍然指到同一个节点。
	before := NewSchemaTree()
	before.AddFolder("本机", true).AddFolder("MyDB", true).AddFolder("dbo", true).AddFolder("表 (Tables - 12)", true)
	after := NewSchemaTree()
	folder := after.AddFolder("本机", true).AddFolder("MyDB", true).AddFolder("dbo", true).AddFolder("表 (Tables - 13)", true)
	folder.AddTable("orders")

	const recorded = "/本机/MyDB/dbo/表 (Tables - 12)"
	if node, real := schemaNodeAtPath(before, recorded); node == nil || real != recorded {
		t.Fatalf("刷新前找不到自己记下的路径: node=%v real=%q", node, real)
	}
	node, real := schemaNodeAtPath(after, recorded)
	if node == nil {
		t.Fatal("表数从 12 变 13 之后，原先展开的那一支认不出来了")
	}
	if real != "/本机/MyDB/dbo/表 (Tables - 13)" {
		t.Fatalf("匹配到的真实路径 = %q，应回报刷新后的原名", real)
	}
}

// TestCollectExpandedSchemaPathsKeepsScope 覆盖恢复清单的收集口径。
//
// 只收「整条祖先链都展开」的节点：父节点没展开时它下面的展开标记在界面上不可见，
// 一起拉回来既白花元数据查询、又不会让用户看到任何变化。
func TestCollectExpandedSchemaPathsKeepsScope(t *testing.T) {
	root := NewSchemaTree()
	hidden := root.AddFolder("未展开的连接", false) // 连接本身没展开
	hidden.AddFolder("隐藏的库", true)            // 它下面的展开标记不可见
	open := root.AddFolder("本机", true)
	db := open.AddFolder("MyDB", true)
	db.AddFolder("dbo", true)     // 展开可见 → 要收
	db.AddFolder("tempdb", false) // 收起 → 不收

	got := collectExpandedSchemaPaths(root)
	if len(got) != 3 {
		t.Fatalf("收集到 %d 条，期望 3 条：%v", len(got), got)
	}
	for _, want := range []string{"/本机", "/本机/MyDB", "/本机/MyDB/dbo"} {
		if _, ok := got[want]; !ok {
			t.Errorf("缺少 %q：%v", want, got)
		}
	}
	if _, ok := got["/未展开的连接/隐藏的库"]; ok {
		t.Error("收了父分支未展开的隐藏节点")
	}
	if _, ok := got["/本机/MyDB/tempdb"]; ok {
		t.Error("收了已收起的节点")
	}

	// 父路径解析：第一层返回根（""），根用于判定「对象确实没了」。
	if got := schemaPathParent("/本机/MyDB"); got != "/本机" {
		t.Errorf("schemaPathParent(/本机/MyDB) = %q", got)
	}
	if got := schemaPathParent("/本机"); got != "" {
		t.Errorf("schemaPathParent(/本机) = %q, want \"\"", got)
	}
}

// TestRefreshKeepsExpandedBranchesInsteadOfResettingTree 是 D5 的行为闸门。
//
// 旧实现把 schemaRoot 整个换成连接列表：用户刷一次要从连接一路点回目标表。
// 这条闸门要求刷新**记下**展开过的路径并立刻用它重新拉取，同时树仍按当前资产
// 列表重建（新增/删除的资产要立刻反映出来）。
func TestRefreshKeepsExpandedBranchesInsteadOfResettingTree(t *testing.T) {
	h := newQueryHarness(t, 1)
	config.SetProfiles([]config.ConnectionProfile{{Name: "本机", Type: config.ProfileMSSQL, Host: "127.0.0.1"}})
	t.Cleanup(func() { config.SetProfiles(nil) })

	// 手工造一棵「用户已经展开到表文件夹」的树（连接 → 库 → 架构 → 表）。
	root := NewSchemaTree()
	conn := root.AddFolder("本机", true)
	conn.Connection, conn.Loaded, conn.NodeType = "本机", true, "connection"
	db := conn.AddFolder("MyDB", true)
	db.Connection, db.Loaded, db.NodeType = "本机", true, "database"
	schema := db.AddFolder("dbo", true)
	schema.Connection, schema.Loaded, schema.NodeType = "本机", true, "schema"
	tables := schema.AddFolder("表 (Tables - 12)", true)
	tables.Connection, tables.Loaded, tables.NodeType = "本机", true, "tables"
	tables.AddTable("orders")
	h.v.schemaRoot = root
	h.v.loading = map[string]bool{}

	h.v.startRefresh()

	// ① 展开过的路径必须被记下来（旧实现这里整棵树直接丢掉）。
	for _, path := range []string{"/本机", "/本机/MyDB", "/本机/MyDB/dbo", "/本机/MyDB/dbo/表 (Tables - 12)"} {
		if _, ok := h.v.reexpand[path]; !ok {
			t.Errorf("刷新没记下展开路径 %q：%v", path, h.v.reexpand)
		}
	}
	// ② 树按当前资产列表重建，而不是变成空树。
	if len(h.v.schemaRoot.Children) != 1 || h.v.schemaRoot.Children[0].Name != "本机" {
		t.Fatalf("刷新后连接列表 = %d 项", len(h.v.schemaRoot.Children))
	}
	// ③ 最浅的那一层已经在重新拉取（逐层恢复的第一层）。
	if !h.v.loading["/本机"] {
		t.Fatalf("刷新后没有重新拉取展开过的连接：loading=%v", h.v.loading)
	}
	// ④ 刷新状态在进行中（树右上角的加载指示靠它）。
	if !h.v.refreshing {
		t.Error("刷新期间 refreshing 应为真")
	}
}

// TestRefreshClearsPendingWhenConnectionIsGone 覆盖「刷新期间资产被删/加载不起来」
// 的收尾：不清理的话刷新状态永远悬着，加载指示再也回不去。
func TestRefreshClearsPendingWhenConnectionIsGone(t *testing.T) {
	h := newQueryHarness(t, 1)
	config.SetProfiles(nil)
	t.Cleanup(func() { config.SetProfiles(nil) })
	h.v.loading = map[string]bool{}

	// 记下的路径指向一条已经不在资产列表里的连接。
	h.v.reexpand = map[string]struct{}{"/已删除的连接/MyDB": {}}
	h.v.refreshing = true
	h.v.resumeSchemaReexpand()

	if len(h.v.reexpand) != 0 {
		t.Fatalf("找不到的分支没有被清理：%v", h.v.reexpand)
	}
	if h.v.refreshing {
		t.Error("没有可恢复的分支时 refreshing 应回到假")
	}
}

// TestResultTabsSelectionFollowsShowMessage 是「执行消息」页签选中态的闸门。
//
// 原先只有 applyResult 写过一次选中态（结果集 true / 消息 false），点「执行消息」
// 只翻 page.ShowMessage 而两个 Selected 都不动 —— 那个页签的选中态从来没亮过，
// 用户看不出自己切没切过去。
func TestResultTabsSelectionFollowsShowMessage(t *testing.T) {
	h := newQueryHarness(t, 1)
	h.v.applyResult(h.page, ResultSet{
		Columns: []ResultColumn{{Name: "n", Type: "INT"}},
		Rows:    [][]string{{"1"}},
	})
	h.page.Status = executionStatusText(ResultSet{Columns: []ResultColumn{{Name: "n"}}, Rows: [][]string{{"1"}}},
		executionSummary{Statements: 1}, 3*time.Millisecond)
	h.frame()
	if !h.v.ResultTab.Selected || h.v.MessageTab.Selected {
		t.Fatalf("结果落地后选中态 = (结果集 %v, 消息 %v)，期望 (true, false)", h.v.ResultTab.Selected, h.v.MessageTab.Selected)
	}

	h.page.ShowMessage = true
	h.frame()
	if h.v.ResultTab.Selected || !h.v.MessageTab.Selected {
		t.Fatalf("切到执行消息后选中态 = (结果集 %v, 消息 %v)，期望 (false, true)", h.v.ResultTab.Selected, h.v.MessageTab.Selected)
	}
}

// TestExportClickLeavesVisiblePath 把「点导出」整条链钉住：真实点击 → 落盘 →
// 反馈写进页内状态 → 有结果行时仍排在页脚左端，并且第二次点击同样有反应。
//
// 这一族原有的两条闸门各管一段，中间那一段没人站岗：footer 那条用手写的 page.Status
// 测纯函数，导出那两条直接调 exportResultCSV/exportTargetPath。于是「点导出没反应」这条
// 实机报回来的缺陷，两套单测全绿——真实链路缺的是「点击把状态写进去」这一段，
// 而用户跑的那版恰好又被 D7 的互斥吃掉（有结果行时只画统计，见 resultFooterText 注释）。
// 所以这条闸门必须走 pointer 事件，也必须走排版后的 footer。
func TestExportClickLeavesVisiblePath(t *testing.T) {
	// Windows 上 os.UserHomeDir() 读的是 USERPROFILE，导出目录就是它下面的 Downloads。
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	h := newQueryHarness(t, 1)
	h.runQuery()
	if h.page.ResultRows == 0 {
		t.Fatal("夹具没有结果行，D7 的互斥条件不成立，这条闸门会假绿")
	}

	pt, ok := h.reveal(h.v.ExportResult.Clicked())
	if !ok {
		t.Fatal("结果框条带上扫不到导出按钮的命中点")
	}
	first := waitForExportStatus(t, h, pt)

	// 页脚报的那个路径必须真的存在——「提示成功但文件不在」比不提示更糟。
	if _, err := os.Stat(first); err != nil {
		t.Fatalf("页脚报的路径落不了地: %v", err)
	}
	raw, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "ID,NAME") {
		t.Fatalf("导出内容没有表头: %q", raw)
	}

	// 有结果行时，反馈与统计必须同时给出来（D7 那个互斥就是在这里被打破的）。
	left, right := resultFooterText(h.page)
	if !strings.Contains(left, "已导出: ") {
		t.Fatalf("有结果行时页脚左端没给导出反馈: left=%q", left)
	}
	if !strings.Contains(right, "共 2 行") {
		t.Fatalf("导出反馈把行数统计挤掉了: right=%q", right)
	}

	// 第二次点击：exportRunning 只在 drainExportResults 里复位，漏掉一次就会永远
	// 走函数开头那句静默 return——那才是字面意义上的「点导出没反应」。
	second := waitForExportStatus(t, h, pt)
	if second == first {
		t.Fatalf("第二次点击仍指向同一份文件 %q，导出状态没有复位", second)
	}
	matches, err := filepath.Glob(filepath.Join(home, "Downloads", "query_*.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 2 {
		t.Fatalf("Downloads 里的导出文件 = %v，期望两份", matches)
	}
}

// waitForExportStatus 等一次「无前缀」的导出反馈落地（单份结果的口径）。
func waitForExportStatus(t *testing.T, h *resultPanelHarness, pt f32.Point) string {
	return waitForExportText(t, h, pt, "已导出: ")
}

// waitForExportText 在真实排版下点一次导出，等反馈落地并回报页脚给出的路径。
// prefix 是成功文案的整段前缀：多结果集那一批把反馈改成了「已导出（结果集 2/2）: 」，
// 前缀写死成一条就等于只测得中单份结果那种。
// 导出是后台协程，完成时点不确定，所以按截止时间内反复落帧（drainExportResults
// 只在 View.Layout 里跑，不落帧就永远读不到结果）。
func waitForExportText(t *testing.T, h *resultPanelHarness, pt f32.Point, prefix string) string {
	t.Helper()
	before := h.page.Status
	h.clickAt(pt)
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		h.frame()
		status := h.page.Status
		if !h.v.exportRunning && strings.HasPrefix(status, prefix) && status != before {
			return strings.TrimPrefix(status, prefix)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("点击导出后没有等到导出反馈：exportRunning=%v status=%q want 前缀 %q",
		h.v.exportRunning, h.page.Status, prefix)
	return ""
}
