package sql_query

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/key"

	"db_ops_studio/internal/ui/theme"
)

// 本文件是 §6.20 第一批②「多结果集直接导航」的闸门：下拉候选文本、来源语句摘要、
// 环绕切换、快捷键、逐份导出的命名，以及「只有一份结果时这颗下拉根本不该存在」。

// navTwoSets 造一次「两条语句、各产出一份结果」的落地状态。
// 语句序号写进 ResultSet 的方式与执行路径（attachStatementOrigin）一致，
// 这样下拉与状态栏里的「语句 1/2」是被同一条产出路径喂出来的，不是夹具手抄的。
func navTwoSets() []ResultSet {
	sets := []ResultSet{
		{Columns: []ResultColumn{{Name: "first"}}, Rows: [][]string{{"1"}}},
		{Columns: []ResultColumn{{Name: "second"}}, Rows: [][]string{{"2"}, {"3"}}},
	}
	attachStatementOrigin(sets[0:1], 1, "SELECT * FROM orders;")
	attachStatementOrigin(sets[1:2], 2, "SELECT\n  id, name\nFROM patients\nWHERE active = 1;")
	return sets
}

// TestStatementPreviewFoldsWhitespaceAndCaps 钉住来源摘要的两件事：折成一行、有上限。
func TestStatementPreviewFoldsWhitespaceAndCaps(t *testing.T) {
	if got := statementPreview("  select   1 ;\n"); got != "select 1" {
		t.Fatalf("折行+去尾分号 = %q, want %q", got, "select 1")
	}
	if got := statementPreview("   \n\t ;  "); got != "" {
		t.Fatalf("只剩空白与分号 = %q, want 空串", got)
	}
	long := "select " + strings.Repeat("a", 100)
	got := statementPreview(long)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("超长摘要没有省略号: %q", got)
	}
	// 上限按 rune 数，省略号在截断之后才加：断言的是「正文 ≤ 上限」而不是整串长度。
	body := strings.TrimSuffix(got, "…")
	if n := len([]rune(body)); n != statementPreviewRunes {
		t.Fatalf("正文长度 = %d, want %d", n, statementPreviewRunes)
	}
	// 中文语句按码位截断，不能按字节把一个字劈开（劈开会出乱码，而下拉是单行标签）。
	if cn := statementPreview("选择 " + strings.Repeat("患者", 60)); !utf8.ValidString(cn) {
		t.Fatalf("中文摘要被按字节劈开: %q", cn)
	}
}

// TestAttachStatementOriginNumbersByStatement 钉住「记的是语句序号」这条身份口径：
// 同一条语句产出的多份结果共享序号，不同语句的不能串号。
func TestAttachStatementOriginNumbersByStatement(t *testing.T) {
	sets := []ResultSet{
		{Columns: []ResultColumn{{Name: "a"}}},
		{Columns: []ResultColumn{{Name: "b"}}},
	}
	attachStatementOrigin(sets, 3, "select 1 union select 2")
	for i, s := range sets {
		if s.Statement != 3 {
			t.Fatalf("第 %d 份结果的语句序号 = %d, want 3（同一条语句的产出必须同号）", i, s.Statement)
		}
		if s.StatementText != "select 1 union select 2" {
			t.Fatalf("第 %d 份结果的摘要 = %q", i, s.StatementText)
		}
	}
	// 空产出不能 panic，也不该被写成 0 号以外的任何东西。
	attachStatementOrigin(nil, 1, "select 1")
}

// TestShiftResultSetWraps 环绕口径：上一/下一都要能翻过两端，越界的当前下标按 0 起算。
func TestShiftResultSetWraps(t *testing.T) {
	cases := []struct {
		index, total, delta, want int
	}{
		{0, 3, 1, 1},
		{2, 3, 1, 0},
		{0, 3, -1, 2},
		{1, 3, -1, 0},
		{1, 3, 4, 2},  // delta 超过份数：按 total 取模，不能越界
		{1, 3, -4, 0}, // 负方向同理
		{7, 3, 1, 1},  // 当前下标越界（换页签/重跑之后残留）：从 0 起步
		{0, 1, 1, 0},  // 只有一份：原地
		{0, 0, 1, 0},  // 没有结果集：0，由调用方挡住
		{-1, 2, 1, 1}, // 负下标同样按 0 起算
	}
	for _, c := range cases {
		if got := shiftResultSet(c.index, c.total, c.delta); got != c.want {
			t.Fatalf("shiftResultSet(%d,%d,%d) = %d, want %d", c.index, c.total, c.delta, got, c.want)
		}
	}
}

// TestResultSetOptionTextCarriesOrigin 下拉里每一行说的是哪一份、几行、出自第几条语句。
func TestResultSetOptionTextCarriesOrigin(t *testing.T) {
	sets := []queryResultView{
		{Result: ResultSet{Columns: []ResultColumn{{Name: "a"}}, Statement: 1, StatementText: "SELECT * FROM orders"}, Rows: 23},
		{Result: ResultSet{Columns: []ResultColumn{{Name: "b"}}, Statement: 1, StatementText: "SELECT * FROM orders", Truncated: true}, Rows: 5000},
		{Result: ResultSet{Columns: []ResultColumn{{Name: "c"}}}, Rows: 1},
	}
	opts := resultSetOptions(sets)
	if len(opts) != 3 {
		t.Fatalf("候选行数 = %d, want 3", len(opts))
	}
	if want := "结果集 1 · 语句 1：SELECT * FROM orders（23 行）"; opts[0] != want {
		t.Fatalf("第 1 行 = %q, want %q", opts[0], want)
	}
	// 「已截断」必须跟着进候选：熔断掉的那一份与完整的一份不是一回事。
	if want := "结果集 2 · 语句 1：SELECT * FROM orders（5000 行·已截断）"; opts[1] != want {
		t.Fatalf("第 2 行 = %q, want %q", opts[1], want)
	}
	// 来源未知（Statement==0）不能凭空造一个「语句 0」。
	if want := "结果集 3（1 行）"; opts[2] != want {
		t.Fatalf("无来源时 = %q, want %q", opts[2], want)
	}
}

// TestResultSetSwitchTextReportsTarget 状态栏那句切换反馈：报落到哪一份、几行、出自哪条语句。
// 有耗时的地方就不该有耗时：耗时属于那一次执行，与看第几份无关。
func TestResultSetSwitchTextReportsTarget(t *testing.T) {
	sets := []queryResultView{
		{Result: ResultSet{Statement: 1, StatementText: "select 1"}, Rows: 2},
		{Result: ResultSet{Statement: 2, Truncated: true}, Rows: 9},
	}
	if got := resultSetSwitchText(0, sets); got != "已显示结果集 1/2（2 行），来自语句 1：select 1" {
		t.Fatalf("切换文案 = %q", got)
	}
	if got := resultSetSwitchText(1, sets); got != "已显示结果集 2/2（9 行·已截断），来自语句 2" {
		t.Fatalf("无摘要时的切换文案 = %q", got)
	}
	if got := resultSetSwitchText(5, sets); got != "" {
		t.Fatalf("越界下标 = %q, want 空串（不该写出一句假反馈）", got)
	}
	// 只有一份结果时这条路径不该被走到（按钮禁用、下拉不画）；纯函数自己也要给得出空。
	if got := resultSetSwitchText(0, nil); got != "" {
		t.Fatalf("空结果集 = %q, want 空串", got)
	}
}

// TestExportSetNaming 逐份导出的文件名后缀与状态栏标注：同一判据（少于两份都不报），
// 且后缀必须与防覆盖编号 `_1` 不同形。
func TestExportSetNaming(t *testing.T) {
	if got := exportSetSuffix(3, 2); got != "_set2" {
		t.Fatalf("后缀 = %q, want _set2", got)
	}
	for _, c := range []struct {
		total, ordinal int
	}{
		{1, 1}, {0, 0}, {3, 0}, {2, -1},
	} {
		if got := exportSetSuffix(c.total, c.ordinal); got != "" {
			t.Fatalf("exportSetSuffix(%d,%d) = %q, want 空串", c.total, c.ordinal, got)
		}
	}
	if got := exportSetLabel(3, 2); got != "结果集 2/3" {
		t.Fatalf("标注 = %q, want 结果集 2/3", got)
	}
	if got := exportSetLabel(3, 4); got != "" {
		t.Fatalf("序号越界的标注 = %q, want 空串（宁可少说一句也不能报出「结果集 4/3」）", got)
	}
	if got := exportDoneText("结果集 2/2", `C:\x\q.csv`); got != `已导出（结果集 2/2）: C:\x\q.csv` {
		t.Fatalf("成功文案 = %q", got)
	}
	if got := exportDoneText("", `C:\x\q.csv`); got != `已导出: C:\x\q.csv` {
		t.Fatalf("单份结果的成功文案 = %q, want 与改动前逐字相同", got)
	}

	// 文件名：后缀进在秒级时间戳之后、防覆盖编号之前，两处编号因此不同形。
	dir := t.TempDir()
	now := time.Unix(1700000000, 0)
	base := filepath.Base(exportTargetPath(dir, "CSV", "", now))
	if base != "query_1700000000.csv" {
		t.Fatalf("空后缀的文件名 = %q, want query_1700000000.csv", base)
	}
	if got := filepath.Base(exportTargetPath(dir, "CSV", exportSetSuffix(2, 2), now)); got != "query_1700000000_set2.csv" {
		t.Fatalf("带后缀的文件名 = %q, want query_1700000000_set2.csv", got)
	}
}

// navHarness 铺一个「刚跑完一次两条语句、各产出一份结果」的页签。
//
// page.Status 必须写：结果框整条带子的可见性由它决定（`resultActivated()` 就是
// `Status != ""`，见 view.go:140）。只调 applyResults 的夹具屏幕上根本没有结果框，
// 后面每一条点击断言都会扫空——而且扫空的形状与「控件没画」一模一样，容易当成缺陷。
func navHarness(t *testing.T) *resultPanelHarness {
	t.Helper()
	h := newQueryHarness(t, 1)
	h.v.applyResults(h.page, navTwoSets())
	h.page.Status = "查询成功: 2 个结果集，耗时 12 ms"
	h.frame()
	h.frame()
	if !h.page.resultActivated() || len(h.page.ResultSets) != 2 || h.page.ActiveResultSet != 0 {
		t.Fatalf("夹具没铺好: activated=%v sets=%d active=%d",
			h.page.resultActivated(), len(h.page.ResultSets), h.page.ActiveResultSet)
	}
	return h
}

// TestResultSetDropdownOpensAndPicks 整条点击链：真实按下展开下拉 → 点第二行 →
// 活动结果集、表格里显示的列、页签标题、状态栏四处一起跟上。
func TestResultSetDropdownOpensAndPicks(t *testing.T) {
	h := navHarness(t)

	at, ok := h.sweep(h.v.ResultSetSel.Clicked())
	if !ok {
		t.Fatal("结果框条带上扫不到结果集下拉的命中区")
	}
	h.clickAt(at)
	if !h.v.ResultSetSel.Open() {
		t.Fatal("点主选择框没展开下拉")
	}
	if got := h.v.ResultSetSel.Options[1]; !strings.Contains(got, "语句 2") || !strings.Contains(got, "id, name") {
		t.Fatalf("第二行候选 = %q，没有报出来源语句", got)
	}
	pickResultSet(h, at, 1)

	if got := h.page.ActiveResultSet; got != 1 {
		t.Fatalf("点候选之后活动结果集 = %d, want 1", got)
	}
	if got := h.page.Grid.Rows[0].Cells[1]; got != "2" {
		t.Fatalf("屏幕上显示的仍是 %q, want 2（第二份结果的第一行）", got)
	}
	if got := h.v.ResultTab.Label; got != "结果集 2/2 (2 行)" {
		t.Fatalf("页签标题 = %q", got)
	}
	if got := h.page.Status; got != "已显示结果集 2/2（2 行），来自语句 2：SELECT id, name FROM patients WHERE active = 1" {
		t.Fatalf("状态栏 = %q", got)
	}
}

// TestResultSetDropdownHighlightsSelectedRow 两件事：
//   - 下拉展开时高亮行必须就是正在显示的那一份：「看第几行」与「当前是哪一份」错位的
//     话，回车会切到另一份去。
//   - 再点一次主选择框要收起（toggle）。这一条把 §6.20.5 记的那个既有缺陷钉住：本页
//     曾在 View.Layout 开头铺过一块页级透传收起区，它**没有**「按下落在主框内就不算点
//     外面」那道豁免（SelectBox 自己的收起区有，见 select_box.go processDismiss），于是
//     按下那一帧先把弹层关掉，抬起那一帧主框的 Clicked() 再判一次「未开→开」把弹层弹
//     回来——点已展开的下拉关不掉。页级那块收起区与 SelectBox 自带的整窗收起区重复，
//     删除它才是修法（负对照：把那段补回来，本条立刻红在「没收起下拉」上）。
func TestResultSetDropdownHighlightsSelectedRow(t *testing.T) {
	h := navHarness(t)

	at, ok := h.sweep(h.v.ResultSetSel.Clicked())
	if !ok {
		t.Fatal("扫不到结果集下拉")
	}
	h.clickAt(at)
	if got := h.v.ResultSetSel.Active(); got != h.page.ActiveResultSet {
		t.Fatalf("展开时高亮行 = %d, 活动结果集 = %d", got, h.page.ActiveResultSet)
	}
	h.clickAt(at) // 收起
	if h.v.ResultSetSel.Open() {
		t.Fatal("再点一次主选择框没收起下拉")
	}
}

// TestResultSetNavButtonsWrapByClick 上一/下一都点得到，并且能从第一份环绕到最后一份。
func TestResultSetNavButtonsWrapByClick(t *testing.T) {
	h := navHarness(t)

	next, ok := h.sweep(h.v.ResultNext.Clicked())
	if !ok {
		t.Fatal("扫不到「下一个结果集」按钮")
	}
	prev, ok := h.sweep(h.v.ResultPrev.Clicked())
	if !ok {
		t.Fatal("扫不到「上一个结果集」按钮")
	}
	if prev.X >= next.X {
		t.Fatalf("上一个按钮排在下一个按钮右边: prev.x=%.0f next.x=%.0f", prev.X, next.X)
	}

	// 从第一份按「上一个」：环绕到最后一份，而不是原地不动。
	h.clickAt(prev)
	if got := h.page.ActiveResultSet; got != 1 {
		t.Fatalf("首份按上一个后活动结果集 = %d, want 1（环绕）", got)
	}
	h.clickAt(next)
	if got := h.page.ActiveResultSet; got != 0 {
		t.Fatalf("尾份按下一个后活动结果集 = %d, want 0（环绕）", got)
	}
	if got := h.page.Grid.Rows[0].Cells[1]; got != "1" {
		t.Fatalf("环绕回第一份后屏上显示 = %q, want 1", got)
	}
}

// TestResultSetAltArrowChord 快捷键走真实按键派发，且**不要求编辑器持焦**：
// 用户点完表格里某一格之后焦点就在网格上。
func TestResultSetAltArrowChord(t *testing.T) {
	h := navHarness(t)

	h.pressKey(key.NameRightArrow, key.ModAlt)
	if got := h.page.ActiveResultSet; got != 1 {
		t.Fatalf("Alt+→ 后活动结果集 = %d, want 1", got)
	}
	h.pressKey(key.NameLeftArrow, key.ModAlt)
	if got := h.page.ActiveResultSet; got != 0 {
		t.Fatalf("Alt+← 后活动结果集 = %d, want 0", got)
	}
	// 纯 Ctrl+→ 不该被这条键位吃掉（那是编辑器的按词移动）。
	h.pressKey(key.NameRightArrow, key.ModCtrl)
	if got := h.page.ActiveResultSet; got != 0 {
		t.Fatalf("Ctrl+→ 竟切换了结果集 = %d, want 0（必须留给编辑器）", got)
	}
	// 裸方向键同理。
	h.pressKey(key.NameLeftArrow, key.Modifiers(0))
	if got := h.page.ActiveResultSet; got != 0 {
		t.Fatalf("裸 ← 竟切换了结果集 = %d, want 0", got)
	}
}

// TestResultSetControlsAbsentForSingleSet 只有一份结果时：下拉不画（结构上动不了的
// 死控件）、两颗箭头标成禁用且点了没反应。判据用真实按下，不用 Hovered()——控件不再
// 被布局时最后一次的悬停电平会留着（见 result_panel_test.go 的 reveal 注释）。
//
// 那两颗禁用旗标要单独断言：IconButton.Layout 即便禁用**照样**登记命中区（只是不吃
// Clicked()、不换手型光标、走 ColorDisabled 上色），所以「点了没反应」这一条证不到
// 它——把 `< 2` 改成别的数，上面那几条仍全绿（实测过）。禁用旗标是这三颗控件唯一的
// 「现在动不了」提示，漏掉它用户看到的就是两颗能点却什么都不做的箭头。
func TestResultSetControlsAbsentForSingleSet(t *testing.T) {
	h := navHarness(t)
	sets := navTwoSets()
	dropdown, ok := h.sweep(h.v.ResultSetSel.Clicked())
	if !ok {
		t.Fatal("两份结果时扫不到结果集下拉，后面的负对照不成立")
	}
	nav, ok := h.sweep(h.v.ResultNext.Clicked())
	if !ok {
		t.Fatal("两份结果时扫不到导航按钮")
	}
	if h.v.ResultPrev.Disabled || h.v.ResultNext.Disabled {
		t.Fatal("两份结果时导航按钮已经是禁用态，下面的单份对照没有区分度")
	}

	h.v.applyResults(h.page, sets[:1])
	h.frame()
	h.frame()
	if h.page.ActiveResultSet != 0 {
		t.Fatalf("重跑后活动结果集 = %d, want 0", h.page.ActiveResultSet)
	}
	if !h.v.ResultPrev.Disabled || !h.v.ResultNext.Disabled {
		t.Fatalf("单份结果时导航按钮没标禁用: prev=%v next=%v",
			h.v.ResultPrev.Disabled, h.v.ResultNext.Disabled)
	}
	h.clickAt(dropdown)
	if h.v.ResultSetSel.Open() {
		t.Fatal("只有一份结果时下拉仍被画在屏幕上并可展开")
	}
	h.clickAt(nav)
	if h.page.ActiveResultSet != 0 {
		t.Fatalf("只有一份结果时导航按钮仍能把活动格切走: %d", h.page.ActiveResultSet)
	}
	if got := h.page.Status; strings.Contains(got, "已显示结果集") {
		t.Fatalf("单份结果不该写出切换反馈: %q", got)
	}

	// 再回到两份：旗标必须自己跟上（每帧从当前页派生，不是点击处一次记账）。
	h.v.applyResults(h.page, sets)
	h.frame()
	h.frame()
	if h.v.ResultPrev.Disabled || h.v.ResultNext.Disabled {
		t.Fatalf("回到两份结果后导航按钮仍禁用: prev=%v next=%v",
			h.v.ResultPrev.Disabled, h.v.ResultNext.Disabled)
	}
}

// TestResultSetDropdownClosesOnOutsidePress 展开后点界面别处必须收起——
// 这条与 §6.6.3「命中区继承容器裁剪」是同一个坑，新格子得自己站一遍岗。
func TestResultSetDropdownClosesOnOutsidePress(t *testing.T) {
	h := navHarness(t)

	at, ok := h.sweep(h.v.ResultSetSel.Clicked())
	if !ok {
		t.Fatal("扫不到结果集下拉")
	}
	h.clickAt(at)
	if !h.v.ResultSetSel.Open() {
		t.Fatal("夹具没展开下拉")
	}
	// 编辑器区域：离条带足够远，且那里没有别的弹层。
	blank := f32.Pt(at.X+300, 200)
	h.clickAt(blank)
	if h.v.ResultSetSel.Open() {
		t.Fatal("点界面别处没收起结果集下拉")
	}
}

// TestResultSetDropdownClosesSiblings 四格下拉互斥：展开任一格，另三格必须收起。
// 配对用「导出格式」而不是「实例」：Instance/Schema 的候选每帧由 syncProfiles /
// syncDatabaseOptions 从资产同步（空 APPDATA 的夹具里是空的，而 SelectBox 的
// `len(s.Options) > 0` 让空候选的主框按下去根本不展开），ExportFormat 的三档是
// NewView 里写死的，可以直接点。
func TestResultSetDropdownClosesSiblings(t *testing.T) {
	h := navHarness(t)

	format, ok := h.sweep(h.v.ExportFormat.Clicked())
	if !ok {
		t.Fatal("扫不到导出格式下拉")
	}
	h.clickAt(format)
	if !h.v.ExportFormat.Open() {
		t.Fatal("点导出格式下拉主框没展开")
	}
	sel, ok := h.sweep(h.v.ResultSetSel.Clicked())
	if !ok {
		t.Fatal("扫不到结果集下拉")
	}
	h.clickAt(sel)
	if !h.v.ResultSetSel.Open() {
		t.Fatal("点结果集下拉主框没展开")
	}
	if h.v.ExportFormat.Open() {
		t.Fatal("展开结果集下拉时没把导出格式下拉一起收起（两层的弹层会叠着）")
	}
	// 反方向同理。
	h.clickAt(format)
	if !h.v.ExportFormat.Open() {
		t.Fatal("点回导出格式下拉没展开")
	}
	if h.v.ResultSetSel.Open() {
		t.Fatal("展开导出格式下拉时没把结果集下拉一起收起")
	}
}

// TestExportFollowsActiveResultSet 导出口径不变（**导出＝屏幕上这一份**），这一批只补命名：
// 切到第二份再点导出，落盘的是第二份的内容、文件名带 _set2、状态栏报出「结果集 2/2」。
func TestExportFollowsActiveResultSet(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	h := navHarness(t)

	dropdown, ok := h.sweep(h.v.ResultSetSel.Clicked())
	if !ok {
		t.Fatal("扫不到结果集下拉")
	}
	pickResultSet(h, dropdown, 1)

	export, ok := h.reveal(h.v.ExportResult.Clicked())
	if !ok {
		t.Fatal("扫不到导出按钮")
	}
	path := waitForExportText(t, h, export, "已导出（结果集 2/2）: ")
	if !strings.Contains(filepath.Base(path), "_set2") {
		t.Fatalf("第二份结果导出的文件名没带序号: %q", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("状态栏报的路径落不了地: %v", err)
	}
	body := string(raw)
	if !strings.Contains(body, "second") || strings.Contains(body, "first") {
		t.Fatalf("导出内容不是屏幕上那一份: %q", body)
	}
	matches, err := filepath.Glob(filepath.Join(home, "Downloads", "query_*.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("Downloads 里的导出文件 = %v, want 一份", matches)
	}
}

// pressKey 派发一次真实按键（按下+抬起各占一帧）。按键筛选器要用**上一帧**登记的
// 那一份，所以每次按键前后都落帧。
func (h *resultPanelHarness) pressKey(name key.Name, mods key.Modifiers) {
	h.t.Helper()
	h.r.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press})
	h.frame()
	h.r.Queue(key.Event{Name: name, Modifiers: mods, State: key.Release})
	h.frame()
	h.frame()
}

// pickResultSet 从主选择框正下方逐格往下点，点到活动结果集变成 want 为止。
// 弹层行高与偏移都是 token，但命中点落在框内哪一像素是扫出来的，按公式算首行中心
// 会跟着夹具里的 PxPerDp 一起偏（同一口径见 target_db_test.go 的 pickTargetDatabase）。
func pickResultSet(h *resultPanelHarness, at f32.Point, want int) {
	h.t.Helper()
	if h.page.ActiveResultSet == want {
		h.t.Fatalf("夹具没铺好：还没点值就已经是第 %d 份，这条断言会恒绿", want)
	}
	options := len(h.v.ResultSetSel.Options)
	last := at.Y + float32(theme.InputHeight+2*theme.Pad4) + float32(options)*float32(theme.DropdownRowHeight)
	for y := at.Y + 10; y <= last; y += 6 {
		if !h.v.ResultSetSel.Open() {
			h.clickAt(at)
			if !h.v.ResultSetSel.Open() {
				h.t.Fatalf("点 (%v) 打不开结果集下拉", at)
			}
		}
		h.clickAt(f32.Pt(at.X, y))
		if h.page.ActiveResultSet == want {
			if h.v.ResultSetSel.Open() {
				h.t.Fatal("落定之后下拉没收起来")
			}
			return
		}
	}
	h.t.Fatalf("在 x=%.0f、y∈[%.0f,%.0f] 内点不到第 %d 份结果（共 %d 行）",
		at.X, at.Y+10, last, want, options)
}
