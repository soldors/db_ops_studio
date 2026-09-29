package sql_query

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// §6.19.5 闸门：模板匹配真值、展开落点、跨帧按键与鼠标、三条负对照、
// Esc 抑制仍然有效、窄窗下那一排工具栏按钮逐颗可见（现在七颗，§6.26 加了第 7 颗）。

// snippetFixture 是这些闸门共用的模板集：两条 MSSQL 能用的、一条只给 Oracle 的、
// 一条只给 MySQL 的中文缩写。
func snippetFixture() []SQLSnippet {
	return []SQLSnippet{
		{Key: "sf", Title: "取前 100 行", Body: "SELECT TOP 100 * FROM dbo.orders", Dialect: snippetDialectAll},
		{Key: "sfo", Body: "SELECT * FROM dbo.orders", Dialect: snippetDialectMSSQL},
		{Key: "sf_top", Body: "SELECT * FROM orders WHERE ROWNUM <= 10", Dialect: snippetDialectOracle},
		{Key: "住院医嘱", Title: "住院医嘱明细", Body: "SELECT * FROM inpatient_orders", Dialect: snippetDialectMySQL},
	}
}

// candidateKeys 把候选换成缩写序列，失败信息才写得清楚（下标顺序本身就是断言对象）。
func candidateKeys(items []completionItem) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Text)
	}
	return out
}

func equalCandidateKeys(items []completionItem, want []string) bool {
	if len(items) != len(want) {
		return false
	}
	for i := range items {
		if items[i].Text != want[i] {
			return false
		}
	}
	return true
}

// ---------- 闸门 1：matchSnippets 纯函数 ----------

func TestMatchSnippetsRankingAndDialectFilter(t *testing.T) {
	fixture := snippetFixture()
	// 「前缀命中」的那条排在「精确命中」前面，才证得动排序压过列表顺序。
	reordered := append([]SQLSnippet{{Key: "sfa", Body: "SELECT 2"}}, fixture...)
	crowded := make([]SQLSnippet, 0, 6)
	for i := 0; i < 6; i++ {
		crowded = append(crowded, SQLSnippet{Key: fmt.Sprintf("sf%d", i), Body: "SELECT 1"})
	}

	tests := []struct {
		name    string
		items   []SQLSnippet
		prefix  string
		dialect string
		want    []string
	}{
		{"精确排在前面", reordered, "sf", snippetDialectMSSQL, []string{"sf", "sfa", "sfo"}},
		{"mssql 页签挡掉 oracle 模板", fixture, "sf", snippetDialectMSSQL, []string{"sf", "sfo"}},
		{"oracle 页签挡掉 mssql 模板", fixture, "sf", snippetDialectOracle, []string{"sf", "sf_top"}},
		{"未连接时全放行", fixture, "sf", snippetDialectUnknown, []string{"sf", "sfo", "sf_top"}},
		{"空绑定按全部读", []SQLSnippet{{Key: "sf", Body: "SELECT 1"}}, "sf", snippetDialectOracle, []string{"sf"}},
		{"认不出的绑定按全部读", []SQLSnippet{{Key: "sf", Body: "SELECT 1", Dialect: "db2"}}, "sf", snippetDialectMySQL, []string{"sf"}},
		{"中文缩写前缀命中", fixture, "住院", snippetDialectMySQL, []string{"住院医嘱"}},
		{"中文缩写也要看方言", fixture, "住院", snippetDialectMSSQL, nil},
		{"空前缀不投模板", fixture, "", snippetDialectUnknown, nil},
		{"无命中", fixture, "zz", snippetDialectUnknown, nil},
		{"名额上限四条", crowded, "sf", snippetDialectUnknown, []string{"sf0", "sf1", "sf2", "sf3"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := matchSnippets(test.items, test.prefix, test.dialect)
			if len(got) > snippetCandidateLimit {
				t.Fatalf("返回 %d 条，超过名额 %d", len(got), snippetCandidateLimit)
			}
			if !equalCandidateKeys(got, test.want) {
				t.Fatalf("matchSnippets(%q,%q) = %v, want %v", test.prefix, test.dialect, candidateKeys(got), test.want)
			}
			for _, item := range got {
				if !strings.HasPrefix(item.Detail, snippetDetailPrefix) {
					t.Fatalf("候选解释 %q 没带「%s」标记", item.Detail, snippetDetailPrefix)
				}
				if item.Kind != completionSnippet {
					t.Fatalf("候选类型 = %d, want completionSnippet", item.Kind)
				}
			}
		})
	}
	// Detail 的具体形状单独钉一次：上面只验了前缀，而弹层右对齐时被裁掉尾巴的
	// 恰恰是说明那半句。
	plain := matchSnippets(fixture, "sfo", snippetDialectUnknown)
	if len(plain) != 1 || plain[0].Detail != snippetDetailPrefix {
		t.Fatalf("无说明模板的 Detail = %#v, want %q", plain, snippetDetailPrefix)
	}
	withTitle := matchSnippets(fixture, "sf", snippetDialectUnknown)
	if len(withTitle) == 0 || withTitle[0].Detail != "快捷输入 · 取前 100 行" {
		t.Fatalf("带说明模板的 Detail = %#v", withTitle)
	}
	// Text 保留缩写（高亮行、去重、替换范围都按它算），insertText 才是正文。
	if len(withTitle) > 0 && withTitle[0].insertText() != "SELECT TOP 100 * FROM dbo.orders" {
		t.Fatalf("insertText = %q, want 正文", withTitle[0].insertText())
	}
}

// TestSnippetsMatchPrefixOnly 守住「模板不走子序列」：逐字节模糊匹配能从别的串里
// 把缩写拼出来，那样一个「院」字就能把用户本来要打的表名顶掉。
// 判别信号是**同一对串在两个匹配器下的分歧**，不是「没命中」本身——
// 夹具一旦不满足分歧条件，前面的 t.Fatal 会先把这条判为无意义。
func TestSnippetsMatchPrefixOnly(t *testing.T) {
	items := []SQLSnippet{{Key: "住院医嘱", Body: "SELECT 1"}, {Key: "sf", Body: "SELECT 2"}}
	if !fuzzyMatchASCII("住院医嘱", "院医") {
		t.Fatal("夹具失效：逐字节匹配器本来就拼不出「院医」，下面的断言是恒绿的")
	}
	if got := matchSnippets(items, "院医", snippetDialectUnknown); len(got) != 0 {
		t.Fatalf("子序列命中了模板: %v", candidateKeys(got))
	}
	if !fuzzyMatchASCII("sf", "f") {
		t.Fatal("夹具失效：逐字节匹配器本来就拼不出「f」")
	}
	if got := matchSnippets(items, "f", snippetDialectUnknown); len(got) != 0 {
		t.Fatalf("模板被当成子序列命中: %v", candidateKeys(got))
	}
	if got := matchSnippets(items, "住院", snippetDialectUnknown); len(got) != 1 || got[0].Text != "住院医嘱" {
		t.Fatalf("前缀命中失效: %v", candidateKeys(got))
	}
}

// ---------- 闸门 2：展开是替换而不是追加 ----------

func TestAcceptingSnippetReplacesPrefix(t *testing.T) {
	h := newSnippetPopupHarness(t, snippetFixture(), "sf", "")
	h.appendThenStepBack("; -- 结尾")
	page := h.page
	st := &page.Completion
	if st.count == 0 || st.items[0].Kind != completionSnippet {
		t.Fatalf("第一行候选不是模板: %#v", st.items[:st.count])
	}
	if got := st.context.StartRune; got != 0 {
		t.Fatalf("替换起点 = %d, want 0（缩写起始处）", got)
	}
	h.v.acceptCompletion(page, 0)

	want := "SELECT TOP 100 * FROM dbo.orders; -- 结尾"
	if got := page.Editor.Text(); got != want {
		t.Fatalf("展开后的文本 = %q, want %q", got, want)
	}
	start, end := page.Editor.Selection()
	if wantCaret := utf8.RuneCountInString("SELECT TOP 100 * FROM dbo.orders"); start != wantCaret || end != wantCaret {
		t.Fatalf("光标 = (%d,%d), want 正文末尾 %d", start, end, wantCaret)
	}
}

// TestSnippetWithQualifierIsNotOffered 限定符（dbo. / 别名.）下不投模板：
// completionContextAt 把 StartRune 定在点号之后，接受候选会把正文插成
// "dbo.SELECT TOP 100 ..."——一条能敲进文档的垃圾语句。
func TestSnippetWithQualifierIsNotOffered(t *testing.T) {
	v := newTestView()
	page := v.currentPage()
	v.snippets = snippetFixture()
	v.snippetsLoaded = true

	text := "SELECT dbo.sf"
	caret := len([]rune(text))
	page.Editor.SetText(text)
	page.Editor.SetCaret(caret, caret)
	page.Completion.snippets = v.snippets
	page.Completion.snippetDialect = snippetDialectMSSQL
	page.Completion.refresh(text, caret, nil)
	for _, item := range page.Completion.items[:page.Completion.count] {
		if item.Kind == completionSnippet {
			t.Fatalf("限定符后面还在投模板: %#v", item)
		}
	}
}

// ---------- 闸门 4③：模板不许把表名候选挤光 ----------

func TestSnippetsLeaveRoomForTableCandidates(t *testing.T) {
	items := make([]SQLSnippet, 0, 20)
	for i := 0; i < 20; i++ {
		items = append(items, SQLSnippet{Key: fmt.Sprintf("sf%d", i), Body: "SELECT 1"})
	}
	catalog := newCompletionCatalog()
	catalog.addEntities([]string{"sf_orders"})

	state := completionState{snippets: items, snippetDialect: snippetDialectUnknown}
	if !state.refresh("sf", 2, catalog) {
		t.Fatal("补全状态未刷新")
	}
	var snippetCount, tableSeen int
	for _, item := range state.items[:state.count] {
		switch item.Kind {
		case completionSnippet:
			snippetCount++
		case completionTableKind:
			if item.Text == "sf_orders" {
				tableSeen++
			}
		}
	}
	if snippetCount != snippetCandidateLimit {
		t.Fatalf("模板占了 %d 个名额, want %d", snippetCount, snippetCandidateLimit)
	}
	if tableSeen == 0 {
		t.Fatalf("表名候选被模板挤掉了: %v", candidateKeys(state.items[:state.count]))
	}
}

// ---------- 闸门 3 + 4①：跨帧按键、鼠标与方言轴 ----------

// newSnippetPopupHarness 复用补全浮层夹具：逐帧驱动整个模块。items 装进用户级副本，
// text 是编辑器里已经打出的缩写，connection 非空则本页签挂在该资产上（方言轴用）。
func newSnippetPopupHarness(t *testing.T, items []SQLSnippet, text, connection string) *completionPopupHarness {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := newTestView()
	v.addPage()
	v.snippets = items
	v.snippetsLoaded = true
	page := v.currentPage()
	page.Connection = connection
	page.Editor.SetText(text)
	caret := len([]rune(text))
	page.Editor.SetCaret(caret, caret)

	h := &completionPopupHarness{t: t, v: v, page: page, gtx: gio.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{},
	}}
	h.gtx.Source = h.r.Source()
	th := theme.New()
	h.frame = func() {
		h.gtx.Reset()
		h.gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(h.gtx, th)
		h.r.Frame(h.gtx.Ops)
	}
	// 两帧：第一帧让 pendingEditorFocus 落地，第二帧由 refreshCompletion 触发候选。
	h.frame()
	h.frame()
	return h
}

// press 派发一次真实按键（按下、抬起各占一帧，再补一帧让状态落定）。
// 挤进同一次 Queue 会绕过 Clickable/Editor 的跨帧时序。
func (h *completionPopupHarness) press(name key.Name, mods ...key.Modifiers) {
	h.t.Helper()
	var required key.Modifiers
	if len(mods) > 0 {
		required = mods[0]
	}
	h.r.Queue(key.Event{Name: name, Modifiers: required, State: key.Press})
	h.frame()
	h.r.Queue(key.Event{Name: name, Modifiers: required, State: key.Release})
	h.frame()
	h.frame()
}

// appendThenStepBack 往光标处接一段文本，再把光标退回插入点，用来造
// 「缩写后面还有内容」的场景。必须在第一次布局之后调用：gvcode 首次布局会把
// SetCaret 存下的原值按行尾解算掉（探针实测 SetText("sf;")+SetCaret(2,2) 之后
// 光标落在 3），而 Insert/MoveCaret 走的是已成形的 layouter，位置不会漂。
func (h *completionPopupHarness) appendThenStepBack(tail string) {
	h.t.Helper()
	h.page.Editor.Insert(tail)
	back := utf8.RuneCountInString(tail)
	h.page.Editor.MoveCaret(-back, -back)
	h.frame()
	h.frame()
	if caret, _ := h.page.Editor.Selection(); caret != len([]rune(h.page.Editor.Text()))-back {
		h.t.Fatalf("插入后退回的位置 = %d，夹具没铺好", caret)
	}
}

func TestSnippetPopupAndKeyExpansion(t *testing.T) {
	const body = "SELECT TOP 100 *\nFROM dbo.orders"
	tests := []struct {
		name string
		key  key.Name
	}{
		{"Tab", key.NameTab},
		{"Enter", key.NameEnter},
		{"Return", key.NameReturn},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newSnippetPopupHarness(t, []SQLSnippet{{Key: "sf", Title: "取前 100 行", Body: body}}, "sf", "")
			st := &h.page.Completion
			if !st.visible || st.count == 0 {
				t.Fatal("打缩写后弹层没开")
			}
			if st.items[0].Kind != completionSnippet || st.items[0].Text != "sf" {
				t.Fatalf("弹层第一行不是模板: %#v", st.items[0])
			}
			if !strings.HasPrefix(st.items[0].Detail, snippetDetailPrefix) {
				t.Fatalf("第一行没标「快捷输入」: %q", st.items[0].Detail)
			}
			if !h.gtx.Focused(&h.page.Editor) {
				t.Fatal("夹具没把焦点留在编辑器上，按键到不了候选")
			}
			// 缩写后面留一段内容：只测「光标在词尾」的话，追加与替换分不出来。
			h.appendThenStepBack(";")
			if st.count == 0 || st.items[0].Kind != completionSnippet {
				t.Fatalf("补了尾串之后第一行不是模板: %#v", st.items[:st.count])
			}
			h.press(test.key)
			if got := h.page.Editor.Text(); got != body+";" {
				t.Fatalf("按 %s 展开后的文本 = %q, want %q", test.key, got, body+";")
			}
			if st.visible {
				t.Fatal("展开后弹层未收起")
			}
			start, end := h.page.Editor.Selection()
			if want := utf8.RuneCountInString(body); start != want || end != want {
				t.Fatalf("按 %s 后光标 = (%d,%d), want 正文末尾 %d", test.key, start, end, want)
			}
			// 按键不能既触发展开又把自己插进文档（Tab 漏给编辑器就是缩进 + 正文两半）。
			if strings.ContainsRune(h.page.Editor.Text(), '\t') {
				t.Fatal("Tab 既展开了模板又插了缩进")
			}
		})
	}
}

// TestClickingSnippetRowInsertsBody 鼠标走的是同一条接受路径：落进文档的必须是正文，
// 而不是弹层里显示的那个缩写。
func TestClickingSnippetRowInsertsBody(t *testing.T) {
	const body = "SELECT TOP 100 * FROM dbo.orders"
	h := newSnippetPopupHarness(t, []SQLSnippet{{Key: "sf", Body: body}}, "sf", "")
	hit := h.revealRow(0)
	h.r.Queue(pointer.Event{Kind: pointer.Press, Position: hit, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: hit, Source: pointer.Mouse})
	h.frame()
	if got := h.page.Editor.Text(); got != body {
		t.Fatalf("点模板行后的文本 = %q, want 正文 %q", got, body)
	}
}

// TestSnippetDialectFollowsPageProfile 端到端方言轴（负对照①）：页签连的是 MSSQL 时，
// 绑了 Oracle 的那条即使前缀完全吻合也不许出现。撤掉 snippetDialectMatches 的比对，
// 本条第一个红。
func TestSnippetDialectFollowsPageProfile(t *testing.T) {
	before := config.LoadProfiles()
	t.Cleanup(func() { config.SetProfiles(before) })
	config.SetProfiles([]config.ConnectionProfile{
		{Name: "生产镜像", Type: config.ProfileMSSQL, Host: "127.0.0.1"},
	})

	items := []SQLSnippet{
		{Key: "sf", Body: "SELECT TOP 100 * FROM dbo.orders", Dialect: snippetDialectAll},
		{Key: "sfora", Body: "SELECT * FROM orders WHERE ROWNUM <= 10", Dialect: snippetDialectOracle},
	}
	h := newSnippetPopupHarness(t, items, "sf", "生产镜像")
	if got := snippetDialectOf(h.v.profileForPage(h.page)); got != snippetDialectMSSQL {
		t.Fatalf("夹具连的引擎 = %q, want mssql：资产没接上，下面的断言是恒绿的", got)
	}
	st := &h.page.Completion
	if !st.visible || st.count == 0 {
		t.Fatal("方言过滤后弹层直接不开了")
	}
	for _, item := range st.items[:st.count] {
		if item.Kind == completionSnippet && item.Text == "sfora" {
			t.Fatal("MSSQL 页签里出现了绑定 Oracle 的模板")
		}
	}
	if st.items[0].Kind != completionSnippet || st.items[0].Text != "sf" {
		t.Fatalf("绑「全部」的模板没排在第一行: %#v", st.items[0])
	}
}

// ---------- 闸门 5：Esc 抑制不给模板开后门 ----------

func TestEscapeSuppressesSnippetPopup(t *testing.T) {
	h := newSnippetPopupHarness(t, snippetFixture(), "sf", "")
	st := &h.page.Completion
	if !st.visible || st.count == 0 || st.items[0].Kind != completionSnippet {
		t.Fatalf("起手弹层没开或第一行不是模板: visible=%v %#v", st.visible, st.items[0])
	}
	h.press(key.NameEscape)
	if st.visible || st.count != 0 || !st.suppressed {
		t.Fatalf("Esc 后状态 = (visible=%v count=%d suppressed=%v)", st.visible, st.count, st.suppressed)
	}
	// 文本没变的每一帧都不许自己复明（撤掉 suppressed 那段判断，这里第一个红）。
	h.frame()
	h.frame()
	if st.visible || st.count != 0 {
		t.Fatalf("Esc 之后弹层自己复明了: visible=%v count=%d", st.visible, st.count)
	}
	// 抑制不是死态：Ctrl+Space 手动触发要能把模板再请出来。
	h.press(key.NameSpace, key.ModShortcut)
	if !st.visible || st.count == 0 || st.items[0].Kind != completionSnippet {
		t.Fatalf("Ctrl+Space 未能重新唤出模板候选: visible=%v count=%d", st.visible, st.count)
	}
}

// ---------- 闸门 4② + 持久化 ----------

func snippetsFilePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(os.Getenv("APPDATA"), config.AppDirName, sqlSnippetsFileName)
}

// TestSQLSnippetsRoundTripIsEncrypted 存进去读得出来，且落盘的是密文：
// 模板正文里写的是库名、表名、单号，这些是数据不是偏好。
// （0600 权限不在这里断言：Windows 的 Stat 不还原 POSIX 位，测了只能恒绿。）
func TestSQLSnippetsRoundTripIsEncrypted(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)
	want := snippetFixture()
	if err := saveSQLSnippets(want); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	path := snippetsFilePath(t)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"dbo.orders", "ROWNUM", "住院医嘱", "sf_top"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("密文里搜得到明文片段 %q", leak)
		}
	}
	got, err := loadSQLSnippets()
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("读回 %d 条, want %d 条", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 条 = %#v, want %#v", i, got[i], want[i])
		}
	}
	// 文件不存在是「还没有数据」而不是「数据坏了」：不许置错，
	// 否则第一次保存会被自己冻结。
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	missing, err := loadSQLSnippets()
	if err != nil {
		t.Fatalf("文件不存在不该报错: %v", err)
	}
	if len(missing) != 0 {
		t.Fatalf("文件不存在时读到 %d 条", len(missing))
	}
	v := NewView()
	v.addPage()
	if items := v.snippetItems(); len(items) != 0 || v.snippetsErr != "" {
		t.Fatalf("空目录下的首次读取 = (%d 条, err=%q)", len(items), v.snippetsErr)
	}
	v.snippets = upsertSQLSnippet(v.snippets, SQLSnippet{Key: "zz", Body: "SELECT 1"})
	if !v.persistSQLSnippets() {
		t.Fatalf("首次保存被拒: %v", v.snippetsErr)
	}
	if reread, err := loadSQLSnippets(); err != nil || len(reread) != 1 {
		t.Fatalf("首次保存后读回 (%#v, %v)", reread, err)
	}
}

// TestBrokenSnippetStoreRefusesToOverwrite 负对照②：撤掉 persistSQLSnippets 里那道
// 「读失败就不写」，本条会红在「坏文件被覆盖」上。
func TestBrokenSnippetStoreRefusesToOverwrite(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)
	if err := saveSQLSnippets(snippetFixture()); err != nil {
		t.Fatal(err)
	}
	path := snippetsFilePath(t)
	garbage := []byte("这不是密文")
	if err := os.WriteFile(path, garbage, 0o600); err != nil {
		t.Fatal(err)
	}

	v := NewView()
	v.addPage()
	if v.snippetItems() != nil {
		t.Fatal("解密失败后还交出内存副本")
	}
	if v.snippetsErr == "" {
		t.Fatal("解密失败没记下原因")
	}
	// 入口不放行：弹窗打不开，编辑区里也就没有「确认」可按（状态栏在这一步报原因）。
	v.openSnippetDialog()
	if v.snippetOpen {
		t.Fatal("模板读不出来时弹窗还能打开")
	}
	if !strings.Contains(v.status, "快捷输入不可用") {
		t.Fatalf("状态栏没报「快捷输入不可用」: %q", v.status)
	}
	if v.persistSQLSnippets() {
		t.Fatal("读失败期间居然写盘成功")
	}
	assertFileBytes(t, path, garbage)

	// 直接按保存路径再走一遍（模拟调用方漏了 snippetUnavailable 那道守卫）。
	v.snippetOpen = true
	v.snippetKey.Editor.SetText("zz")
	v.snippetBody.SetText("SELECT 1")
	v.saveSnippetFromForm()
	assertFileBytes(t, path, garbage)
}

func assertFileBytes(t *testing.T, path string, want []byte) {
	t.Helper()
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(want) {
		t.Fatalf("文件被写成 %q，用户原有的模板没了", after)
	}
}

// ---------- 校验、预览与增删 ----------

func TestValidateSQLSnippet(t *testing.T) {
	base := []SQLSnippet{{Key: "sf", Body: "SELECT 1", Dialect: snippetDialectAll}}
	const badKey = "缩写只能用字母、数字、下划线或中文（空格、点号、连字符会让补全匹配不到）"
	tests := []struct {
		name      string
		items     []SQLSnippet
		editing   string
		candidate SQLSnippet
		want      string
	}{
		{"通过", base, "", SQLSnippet{Key: "zz", Body: "SELECT 2"}, ""},
		{"改自己不算重名", base, "sf", SQLSnippet{Key: "sf", Body: "SELECT 2"}, ""},
		{"缩写为空", base, "", SQLSnippet{Key: "  ", Body: "SELECT 2"}, "缩写不能为空"},
		{"正文为空", base, "", SQLSnippet{Key: "zz", Body: "   "}, "正文不能为空"},
		{"重名按大小写不敏感", base, "", SQLSnippet{Key: "SF", Body: "SELECT 2"}, "缩写 sf 已经存在"},
		{"含点号", base, "", SQLSnippet{Key: "sf.x", Body: "SELECT 2"}, badKey},
		{"含空格", base, "", SQLSnippet{Key: "sf x", Body: "SELECT 2"}, badKey},
		{"含连字符", base, "", SQLSnippet{Key: "sf-x", Body: "SELECT 2"}, badKey},
		{"中文缩写合法", base, "", SQLSnippet{Key: "住院", Body: "SELECT 2"}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := validateSQLSnippet(test.items, test.editing, test.candidate); got != test.want {
				t.Fatalf("validateSQLSnippet = %q, want %q", got, test.want)
			}
		})
	}
	full := make([]SQLSnippet, maxSQLSnippets)
	for i := range full {
		full[i] = SQLSnippet{Key: fmt.Sprintf("k%d", i), Body: "SELECT 1"}
	}
	if msg := validateSQLSnippet(full, "", SQLSnippet{Key: "new", Body: "SELECT 1"}); msg == "" {
		t.Fatal("到上限还放行新增")
	}
	// 到上限时改现有那条必须仍然可以，否则用户既加不了也改不动。
	if msg := validateSQLSnippet(full, "k0", SQLSnippet{Key: "k0", Body: "SELECT 2"}); msg != "" {
		t.Fatalf("到上限时改现有条目被拒: %q", msg)
	}
}

func TestSnippetUpsertAndRemoveCopyOnWrite(t *testing.T) {
	// 别名引用：每页的 completionState 抄的是同一个切片头。原地搬元素会让另一页
	// 在帧中读到错位的一行，所以增删必须返回新切片。
	original := snippetFixture()
	alias := original[:2]

	next := upsertSQLSnippet(original, SQLSnippet{Key: "sf", Body: "SELECT 9"})
	if original[0].Body != "SELECT TOP 100 * FROM dbo.orders" {
		t.Fatal("upsert 改了入参")
	}
	if next[0].Body != "SELECT 9" || len(next) != len(original) {
		t.Fatalf("upsert 没按缩写覆盖: %#v", next)
	}

	appended := upsertSQLSnippet(original, SQLSnippet{Key: "zz", Body: "SELECT 0"})
	if len(appended) != len(original)+1 || appended[len(appended)-1].Key != "zz" {
		t.Fatalf("新增没落到末尾: %#v", appended)
	}

	removed := removeSQLSnippet(original, "sf")
	if len(removed) != len(original)-1 || removed[0].Key != "sfo" {
		t.Fatalf("删除结果 = %#v", removed)
	}
	if alias[0].Key != "sf" || alias[1].Key != "sfo" {
		t.Fatalf("别名切片被搬动了: %#v", alias)
	}
	if len(removeSQLSnippet(original, "不存在的")) != len(original) {
		t.Fatal("删不存在的缩写改了列表")
	}
}

func TestSnippetPreviewFoldsAndTruncates(t *testing.T) {
	if got := snippetPreview("SELECT  TOP 100\n  FROM dbo.orders"); got != "SELECT TOP 100 FROM dbo.orders" {
		t.Fatalf("折叠结果 = %q", got)
	}
	long := strings.Repeat("查", snippetPreviewRunes+10)
	got := snippetPreview(long)
	if utf8.RuneCountInString(got) != snippetPreviewRunes {
		t.Fatalf("截断后 %d 个 rune, want %d", utf8.RuneCountInString(got), snippetPreviewRunes)
	}
	if !strings.HasSuffix(got, "…") || strings.ContainsRune(got, utf8.RuneError) {
		t.Fatalf("截断把中文劈成了半个序列: %q", got)
	}
}

func TestSnippetDialectOptionRoundTrip(t *testing.T) {
	for i, option := range snippetDialectOptions {
		if got := snippetDialectKeyAt(i); got != option.Key {
			t.Fatalf("下标 %d = %q, want %q", i, got, option.Key)
		}
		if back := snippetDialectOptionIndex(option.Key); back != i {
			t.Fatalf("%q 的下标 = %d, want %d", option.Key, back, i)
		}
	}
	if got := snippetDialectOptionIndex("db2"); got != 0 {
		t.Fatalf("认不出的绑定值没回落到「全部」: %d", got)
	}
	if got := snippetDialectKeyAt(-1); got != snippetDialectAll {
		t.Fatalf("越界下标 = %q, want 全部", got)
	}
	if len(snippetDialectLabels()) != len(snippetDialectOptions) {
		t.Fatal("下拉显示项与选项表条数不符")
	}
}

// ---------- 闸门 6：窄窗第 5 颗按钮 ----------

// newToolbarHarness 逐帧驱动整个模块，窗口固定 width×760（Metric 为 1px/dp）。
func newToolbarHarness(t *testing.T, width int) *completionPopupHarness {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := newTestView()
	h := &completionPopupHarness{t: t, v: v, page: v.currentPage(), gtx: gio.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{},
	}}
	h.gtx.Source = h.r.Source()
	th := theme.New()
	h.frame = func() {
		h.gtx.Reset()
		h.gtx.Constraints = gio.Exact(image.Pt(width, 760))
		v.Layout(h.gtx, th)
		h.r.Frame(h.gtx.Ops)
	}
	h.frame()
	h.frame()
	return h
}

// firstHits 在上半扇窗口里一次遍历扫出多颗按钮的命中点（每帧同时判五颗，
// 免得逐颗重扫整个区域）。扫不到就是被裁掉了。
func (h *completionPopupHarness) firstHits(clicks []*widget.Clickable, width int) []f32.Point {
	h.t.Helper()
	hits := make([]f32.Point, len(clicks))
	found := make([]bool, len(clicks))
	left := len(clicks)
	for y := float32(4); y <= 200 && left > 0; y += 4 {
		for x := float32(4); x <= float32(width)-4 && left > 0; x += 6 {
			p := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
			h.frame()
			for i, click := range clicks {
				if !found[i] && click.Hovered() {
					hits[i], found[i] = p, true
					left--
				}
			}
		}
	}
	if left > 0 {
		h.t.Fatalf("窗宽 %d 下有 %d 颗按钮扫不到命中点（被裁掉了？）", width, left)
	}
	return hits
}

// TestSQLToolbarStaysOneRowWhenNarrow 「查询收藏」是这条工具栏上的第 7 颗
// （第 5 颗是「快捷输入模板」，§6.19；第 6 颗见 §6.20 第 10 行的接线；第 7 颗见 §6.26 待拍 ②）。
// Band 不折行、溢出直接被窗口裁掉，所以加一颗的代价要在这儿量出来：
// 窄档取 `cmd/studio/main.go:115` 的 app.MinSize（960dp），七颗都必须还有命中点，
// 且**七颗的坐标在两档宽度下逐点相同**——左组是 Rigid 左排，任何一次折行、挤位或
// 把执行条撑高（VCenterLeft 居中 ⇒ 带一高 y 就动）都会先撞这条。
// 实测过 720：那一档整条工具栏下移 4px（上面的页签带先折了），低于程序允许的最小
// 窗口宽，不在支持范围内，不作为闸门。
func TestSQLToolbarStaysOneRowWhenNarrow(t *testing.T) {
	names := []string{"执行", "执行计划", "停止", "美化", "快捷输入", "查询历史", "查询收藏"}
	var reference []f32.Point
	for _, width := range []int{1180, 960} {
		h := newToolbarHarness(t, width)
		clicks := []*widget.Clickable{
			h.v.Execute.Clicked(),
			h.v.Plan.Clicked(),
			h.v.CancelQuery.Clicked(),
			h.v.Format.Clicked(),
			h.v.Snippets.Clicked(),
			h.v.History.Clicked(),
			h.v.Favorites.Clicked(),
		}
		hits := h.firstHits(clicks, width)
		for i := 1; i < len(hits); i++ {
			if hits[i].X <= hits[i-1].X {
				t.Fatalf("窗宽 %d 下按钮横向顺序错位: %v", width, hits)
			}
		}
		for i := range hits {
			for j := range hits {
				if diff := hits[i].Y - hits[j].Y; diff > 2 || diff < -2 {
					t.Fatalf("窗宽 %d 下「%s」与「%s」不在同一行: %v vs %v", width, names[i], names[j], hits[i].Y, hits[j].Y)
				}
			}
		}
		if reference == nil {
			reference = hits
			continue
		}
		for i := range hits {
			if hits[i] != reference[i] {
				t.Fatalf("窗宽 %d 下「%s」的位置动了: %v vs 宽窗 %v", width, names[i], hits[i], reference[i])
			}
		}
	}
}
