package sql_query

import (
	"strings"
	"testing"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/textformat"
)

// closeLoggersForTest 释放所有诊断日志句柄（schema + editor）**与历史库句柄**，
// 避免 t.TempDir 清理时文件被占用。关闭后同进程内后续写入会被 log 包
// 静默丢弃，对断言无影响。
//
// 历史库（§6.20 第 10 行）接上之后也进了这一族：跑过一条查询的用例会在自己的
// APPDATA 里留下一个开着的 history.db，Windows 上不关就删不掉那个 temp 目录
// （症状是 FAIL 在 `TempDir RemoveAll cleanup: ... being used by another process`，
// 与断言无关）。生产路径的关闭在 View.Shutdown 里，这里只管测试收尾。
func closeLoggersForTest(t *testing.T) {
	t.Helper()
	diagnostics.CloseSchemaLogger()
	diagnostics.CloseEditorLogger()
	closeQueryHistory()
	t.Cleanup(diagnostics.CloseSchemaLogger)
	t.Cleanup(diagnostics.CloseEditorLogger)
	t.Cleanup(closeQueryHistory)
}

// closeSchemaLogForTest 释放诊断日志句柄，避免 t.TempDir 清理时文件被占用。
// 关闭后同进程内后续写入会被 log 包静默丢弃，对断言无影响。
func closeSchemaLogForTest(t *testing.T) {
	t.Helper()
	diagnostics.CloseSchemaLogger()
	diagnostics.CloseEditorLogger()
	t.Cleanup(diagnostics.CloseSchemaLogger)
	t.Cleanup(diagnostics.CloseEditorLogger)
}

// newTestView 构造一个「已经开着一页」的视图。模块进入时不再自带页签，
// 而绝大多数用例量的就是有一页时的行为；直接 NewView() 再 currentPage()
// 会拿到 nil。空态本身要用例请继续用 NewView()。
func newTestView() *View {
	v := NewView()
	v.addPage()
	return v
}

// ---------- 语法高亮分词 ----------

// tokensOf 按**无方言上下文**（generic）分词：本文件这几条量的是词法本身
// （字符串/注释/数字/引用标识符的边界），与用谁家的关键字表无关；方言轴那几条
// 在 highlight_dialect_test.go 里。
func tokensOf(text string) []hlToken { return highlightTokens(text, textformat.SQLDialectGeneric) }

func TestHighlightTokensClassesAndOffsets(t *testing.T) {
	text := "中文 select 'a''b' -- 注释\n42.5 [Column]"
	toks := tokensOf(text)

	var kw, str, com, num bool
	for _, tk := range toks {
		seg := string([]rune(text)[tk.start:tk.end])
		switch {
		case seg == "select" && tk.class == hlKeyword:
			kw = true
		case strings.HasPrefix(seg, "'a''b'") && tk.class == hlString:
			str = true
		case strings.HasPrefix(seg, "-- 注释") && tk.class == hlComment:
			com = true
		case seg == "42.5" && tk.class == hlNumber:
			num = true
		}
		if strings.Contains(seg, "[Column]") {
			t.Fatalf("[Column] 不应着色: %+v", tk)
		}
	}
	if !kw || !str || !com || !num {
		t.Fatalf("类别缺失 kw=%v str=%v com=%v num=%v toks=%+v", kw, str, com, num, toks)
	}
}

func TestHighlightTokensQuotedIdentHidesKeyword(t *testing.T) {
	text := `select "select" from t`
	toks := tokensOf(text)
	for _, tk := range toks {
		seg := strings.ToLower(string([]rune(text)[tk.start:tk.end]))
		if tk.class == hlKeyword && seg == `"select"` {
			t.Fatal("引用标识符内的关键字被误着色")
		}
	}
}

func TestClassifyIdentTableAndFunc(t *testing.T) {
	tables := map[string]struct{}{"orders": {}}
	if got := classifyIdent("Orders", false, tables); got != hlTable {
		t.Fatalf("Orders => %v, want hlTable", got)
	}
	if got := classifyIdent("dbo.Orders", false, tables); got != hlTable {
		t.Fatalf("dbo.Orders => %v, want hlTable（末段匹配）", got)
	}
	if got := classifyIdent("COUNT", true, nil); got != hlFunc {
		t.Fatalf("COUNT( => %v, want hlFunc", got)
	}
	if got := classifyIdent("customer_name", false, tables); got != hlIdent {
		t.Fatalf("未知标识符 => %v, want hlIdent", got)
	}
}

func TestBuildDisplayRunsCoversAllRunesWithTableColor(t *testing.T) {
	text := "SELECT * FROM Orders WHERE id=1"
	toks := highlightTokens(text, textformat.SQLDialectGeneric)
	runs := buildDisplayRuns(text, toks, map[string]struct{}{"orders": {}})

	// 覆盖完整性：run 长度之和等于全文 rune 数。
	total := 0
	for _, r := range runs {
		total += len([]rune(r.text))
	}
	if total != len([]rune(text)) {
		t.Fatalf("run 覆盖 %d 字符, 全文 %d", total, len([]rune(text)))
	}

	foundTable := false
	for _, r := range runs {
		if strings.EqualFold(r.text, "Orders") {
			if r.class != hlTable {
				t.Fatalf("表名未按 hlTable 着色: %+v", r)
			}
			foundTable = true
		}
		if r.class == hlKeyword && strings.Contains(r.text, "SELECT") {
			// 关键字类别保持
			continue
		}
	}
	if !foundTable {
		t.Fatal("未找到 Orders 的独立 run")
	}
}

// ---------- 页签顺序与库节点建页 ----------

func TestNewPagePrependsNewestFirst(t *testing.T) {
	v := newTestView()
	v.addPage() // Query2.sql
	v.addPage() // Query3.sql
	if v.activePage != 0 {
		t.Fatalf("activePage = %d, want 0", v.activePage)
	}
	if v.pages[0].Title != "Query3.sql" {
		t.Fatalf("最新页签应在首位: pages[0]=%q", v.pages[0].Title)
	}
	if len(v.pages) < 3 || v.pages[len(v.pages)-1].Title != "Query1.sql" {
		t.Fatalf("初始页签应沉底: %v", v.pages)
	}
	// 再关闭首位后，次新页签自然上移。
	v.closePage(v.pages[0].ID)
	if v.activePage != 0 || v.pages[0].Title != "Query2.sql" {
		t.Fatalf("关闭后定位异常: active=%d first=%q", v.activePage, v.pages[0].Title)
	}
}

// TestSelectDatabaseNodeDoesNotTouchCurrentPage 单击库节点仅记录作用域：
// 当前页签的连接/库保持不变，也不新建页签。
func TestSelectDatabaseNodeDoesNotTouchCurrentPage(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeSchemaLogForTest(t)
	v := newTestView()
	prof := config.ConnectionProfile{
		ID: "p1", Name: "核心-账务库", Type: config.ProfileOracle,
		User: "scott", Service: "ORCL",
	}
	config.SetProfiles([]config.ConnectionProfile{prof})
	v.instanceReal = []string{prof.Name}
	v.Instance.Options = []string{profileDisplayLabel(prof)}
	v.Instance.Selected = 0
	v.schemaRoot = NewSchemaTree()

	page0 := v.currentPage()
	page0.Connection = prof.Name
	page0.Database = "SCOTT" // 既有页签已有绑定

	node := &SchemaNode{NodeType: "schema", Name: "FORD", Payload: "FORD", Connection: prof.Name}
	pagesBefore := len(v.pages)
	v.selectDatabaseNode(node, "/核心-账务库/FORD")

	if len(v.pages) != pagesBefore {
		t.Fatalf("单击库节点不应新建页签: %d -> %d", pagesBefore, len(v.pages))
	}
	if page0.Database != "SCOTT" || page0.Connection != prof.Name {
		t.Fatalf("当前页签被劫持: conn=%q db=%q", page0.Connection, page0.Database)
	}
	if v.activeScope.Database != "FORD" || v.activeScope.Connection != prof.Name {
		t.Fatalf("作用域未记录: %+v", v.activeScope)
	}
	if v.selectedTreePath == "" {
		t.Fatal("选中高亮路径未设置")
	}
	if !strings.Contains(v.status, "FORD") {
		t.Fatalf("状态提示未包含选中库: %q", v.status)
	}
}

// TestSyncDatabaseOptionsKeepsPendingScope 回归核心缺陷：
// syncDatabaseOptions 每帧执行，曾把 page.Database 回写进 activeScope，
// 导致单击选中的库在点「新建」前就被工具栏旧值冲掉。
func TestSyncDatabaseOptionsKeepsPendingScope(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeSchemaLogForTest(t)
	v := newTestView()
	prof := config.ConnectionProfile{
		ID: "p1", Name: "本机", Type: config.ProfileMSSQL,
		Host: "127.0.0.1", Port: 1433, User: "sa",
	}
	config.SetProfiles([]config.ConnectionProfile{prof})
	v.instanceReal = []string{prof.Name}
	v.Instance.Options = []string{profileDisplayLabel(prof)}
	v.Instance.Selected = 0

	page := v.currentPage()
	page.Connection = prof.Name
	page.Database = "DBTEST" // 工具栏当前值

	conn := &SchemaNode{Name: prof.Name, NodeType: "connection", Connection: prof.Name}
	for _, s := range []string{"IcsHis6", "DBTEST"} {
		conn.Children = append(conn.Children, &SchemaNode{
			Name: s, Kind: SchemaFolder, NodeType: "database", Payload: s, Connection: prof.Name,
		})
	}
	root := NewSchemaTree()
	root.Children = append(root.Children, conn)
	v.schemaRoot = root

	ford := &SchemaNode{NodeType: "database", Name: "IcsHis6", Payload: "IcsHis6", Connection: prof.Name}
	v.selectDatabaseNode(ford, "/root/本机/IcsHis6")

	// 模拟真实应用：选中后到点击「新建」之间会经过多帧同步。
	v.syncDatabaseOptions()
	v.syncDatabaseOptions()

	if v.activeScope.Database != "IcsHis6" {
		t.Fatalf("待建作用域被每帧同步冲掉: %+v", v.activeScope)
	}
	if page.Database != "DBTEST" {
		t.Fatalf("当前页签库被改写: %q", page.Database)
	}

	// 点「新建」：应绑定 IcsHis6。
	v.addPage()
	if v.pages[0].Database != "IcsHis6" {
		t.Fatalf("新页签绑定 = %q, want IcsHis6", v.pages[0].Database)
	}
}

// TestAddPageBindsSelectedScope 点击「新建」时按选中作用域建页，
// 且不影响既有页签的绑定；工具栏联动到新页签的目标库。
func TestAddPageBindsSelectedScope(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeSchemaLogForTest(t)
	v := newTestView()
	prof := config.ConnectionProfile{
		ID: "p1", Name: "核心-账务库", Type: config.ProfileOracle,
		User: "scott", Service: "ORCL",
	}
	config.SetProfiles([]config.ConnectionProfile{prof})
	v.instanceReal = []string{prof.Name}
	v.Instance.Options = []string{profileDisplayLabel(prof)}
	v.Instance.Selected = 0

	page0 := v.currentPage()
	page0.Connection = prof.Name
	page0.Database = "SCOTT"

	v.activeScope.Connection = prof.Name
	v.activeScope.Database = "FORD"
	v.addPage()

	if len(v.pages) != 2 {
		t.Fatalf("页签数 = %d, want 2", len(v.pages))
	}
	np := v.pages[0]
	if np.Database != "FORD" || np.Connection != prof.Name {
		t.Fatalf("新页签绑定异常: conn=%q db=%q", np.Connection, np.Database)
	}
	if v.activePage != 0 {
		t.Fatal("新页签应为活动页")
	}
	if page0.Database != "SCOTT" {
		t.Fatalf("既有页签被改写: %q", page0.Database)
	}
	if v.Schema.Current() != "FORD" {
		t.Fatalf("工具栏联动库 = %q, want FORD", v.Schema.Current())
	}
	// 作用域一次性消费：新建后清除，避免影响后续无选择的新建。
	if v.activeScope.Database != "" || v.activeScope.Connection != "" {
		t.Fatalf("作用域未清除: %+v", v.activeScope)
	}
	if v.selectedTreePath != "" {
		t.Fatalf("选中高亮未清除: %q", v.selectedTreePath)
	}
}

// TestNewTabDoesNotPrefillStatement 钉住「选中对象后点新建不生成语句」。四类节点
// （表/视图/函数/存储过程）曾共用同一条 SELECT 模板填进新页签，对后两类必然是错的
// ——存储过程不是能 FROM 的关系——而且错得很像对的，用户得先删干净再写。
// 页签按对象命名、连接与库继承这两件事要留着，语句不要。
func TestNewTabDoesNotPrefillStatement(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	for _, kind := range []string{"table", "view", "function", "procedure"} {
		v := NewView()
		v.activeScope = activeScope{
			Connection: "本机-MSSQL", Database: "IcsHis6", Schema: "dbo",
			Table: "Prc_pivas_fee", ObjType: kind,
		}
		v.addPage()
		page := v.currentPage()
		if page == nil {
			t.Fatalf("%s: 没有新建页签", kind)
		}
		if got := page.Editor.Text(); got != "" {
			t.Errorf("%s: 新建页签被预填了 %q，四类对象都不该生成语句", kind, got)
		}
		if page.Title != "Prc_pivas_fee" {
			t.Errorf("%s: 页签名 = %q, want Prc_pivas_fee", kind, page.Title)
		}
		if page.Connection != "本机-MSSQL" || page.Database != "IcsHis6" {
			t.Errorf("%s: 作用域未继承: conn=%q db=%q", kind, page.Connection, page.Database)
		}
	}
}
