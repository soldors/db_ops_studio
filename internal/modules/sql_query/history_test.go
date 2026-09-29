package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/widget"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/db"
)

// §6.20 表第 10 行「查询历史」的闸门。三层：
//   ① 纯函数（预览、截断、各格文案、状态与连接的取值）；
//   ② 真 SQLite（t.TempDir 里的 history.db：写进去读得回来、清空真的清掉、
//      **参数值不落盘**——这一条是本项的隐私口径，见 §6.20.14）；
//   ③ 跨帧点击（工具栏那颗开弹窗、点一行开新页签、Esc 关、两段式清空）。
// 另有一条「记账失败不打断执行」：把 APPDATA 指到一个不是目录的路径上，
// 查询本身仍要成功，库打不开的事实留在模块状态里给弹窗显示。

// resetQueryHistory 把模块级的历史单例恢复成"没打开过"。
// 这个单例是**进程级**的：一条用例把 APPDATA 指到坏路径之后，后面所有用例都会
// 读到那份错误结论，所以每条碰它的用例都要在开头复位、在收尾关掉。
func resetQueryHistory(t *testing.T) {
	t.Helper()
	closeQueryHistory()
	queryHistoryStore.mu.Lock()
	queryHistoryStore.err = ""
	queryHistoryStore.mu.Unlock()
	t.Cleanup(func() { closeQueryHistory() })
}

func TestHistoryPureFunctionLabels(t *testing.T) {
	if got := historyStatementPreview("  \n\t\n SELECT 1\nSELECT 2", 40); got != "SELECT 1" {
		t.Fatalf("预览 = %q，want 第一条非空行", got)
	}
	if got := historyStatementPreview("中文语句很长很长很长", 4); got != "中文语句…" {
		t.Fatalf("预览截断 = %q（必须按 rune 切，不能劈出半个字）", got)
	}
	if got := historyStatementPreview("\n\n", 10); got != "（空语句）" {
		t.Fatalf("空语句预览 = %q", got)
	}
	long := strings.Repeat("a", queryHistoryStatementLimit+10)
	got := truncateHistoryStatement(long)
	if len([]rune(got)) != queryHistoryStatementLimit+len([]rune("\n…（已截断）")) {
		t.Fatalf("截断后长度 = %d", len([]rune(got)))
	}
	if !strings.HasSuffix(got, "（已截断）") {
		t.Fatalf("截断没有留标记：%q", got[len(got)-12:])
	}
	if short := truncateHistoryStatement("  SELECT 1  "); short != "SELECT 1" {
		t.Fatalf("短语句被改动：%q", short)
	}

	entry := db.HistoryEntry{Status: "成功", RowsAffected: 3, DurationMs: 12, CreatedAt: time.Date(2026, 9, 28, 10, 30, 5, 0, time.Local)}
	if got := historyStatusLabel(entry, 10); got != "成功" {
		t.Fatalf("状态 = %q", got)
	}
	if got := historyRowsLabel(entry); got != "3 行" {
		t.Fatalf("行数 = %q", got)
	}
	if got := historyDurationLabel(entry); got != "12 ms" {
		t.Fatalf("耗时 = %q", got)
	}
	if got := historyDurationLabel(db.HistoryEntry{}); got != "<1 ms" {
		t.Fatalf("零耗时的文案 = %q（不该是 0 ms 这种读不出差别的写法）", got)
	}
	if got := historyTimeLabel(entry); got != "09-28 10:30:05" {
		t.Fatalf("时间 = %q", got)
	}
	if got := historyTimeLabel(db.HistoryEntry{}); got != "—" {
		t.Fatalf("零值时间的文案 = %q", got)
	}
	// 失败那一格是红色墨（列表里唯一一处红），所以截断也要走同一条函数。
	failed := db.HistoryEntry{Status: strings.Repeat("x", 8)}
	if got := historyStatusLabel(failed, 3); got != "xxx…" {
		t.Fatalf("状态截断 = %q", got)
	}
}

func TestQueryHistoryConnectionAndStatus(t *testing.T) {
	profile := &config.ConnectionProfile{Name: "HIS 主库"}
	if got := queryHistoryConnection(profile, "sales"); got != "HIS 主库" {
		t.Fatalf("有资产名时 = %q，want 资产名优先", got)
	}
	if got := queryHistoryConnection(nil, "sales"); got != "sales" {
		t.Fatalf("没有资产时 = %q，want 作用域兜底", got)
	}
	if got := queryHistoryConnection(&config.ConnectionProfile{Name: "  "}, "  "); got != "" {
		t.Fatalf("两者都空时 = %q，want 空串（不编假名字）", got)
	}
	if got := queryHistoryRunStatus(nil); got != "成功" {
		t.Fatalf("成功状态 = %q", got)
	}
	if got := queryHistoryRunStatus(fmt.Errorf("")); got != "失败" {
		t.Fatalf("空错误消息 = %q", got)
	}
	longErr := fmt.Errorf("%s", strings.Repeat("e", 300))
	if got := queryHistoryRunStatus(longErr); len([]rune(got)) != 201 {
		t.Fatalf("超长错误消息没截断：%d", len([]rune(got)))
	}
}

// TestQueryHistoryScopeForSnapshotsThreeCells 是 #207 的作用域快照闸门。
//
// 连接那一格有兜底（没资产时退回执行作用域），库与 Schema **刻意不兜底**：那两格空
// 代表「用户当时没选，按资产默认」，拿执行作用域去填它就是凭空造一个选择，开回来的
// 页签会显示一条用户从没选过的库名。
func TestQueryHistoryScopeForSnapshotsThreeCells(t *testing.T) {
	got := queryHistoryScopeFor(&config.ConnectionProfile{Name: "HIS 主库"}, "sales", " 门库 ", " 门Schema ")
	if got.connection != "HIS 主库" || got.database != "门库" || got.schema != "门Schema" {
		t.Fatalf("快照 = %+v，want 资产名／去空白的两格", got)
	}
	got = queryHistoryScopeFor(nil, "sales", "", "")
	if got.connection != "sales" || got.database != "" || got.schema != "" {
		t.Fatalf("没资产时 = %+v，want 连接退回作用域、另两格保持空", got)
	}
	// 库里填的默认库**不该**被当成页签作用域落库：那是这条连接的常量，每条历史都写它
	// 就等于把「用户选了哪一格」这个信息淹死在一堆重复值里。
	got = queryHistoryScopeFor(&config.ConnectionProfile{Name: " ", Database: "资产默认库"}, "", "", "")
	if got.connection != "" || got.database != "" || got.schema != "" {
		t.Fatalf("空白资产名／未选两格 = %+v，want 三格全空（不编假名字、不填默认库）", got)
	}
}

// TestHistoryScopeSuffixLabels 钉的是状态格那句作用域尾巴。老记录两格全空 ⇒ 空串：
// 留下「（作用域：）」这种话，界面看着像坏了。
func TestHistoryScopeSuffixLabels(t *testing.T) {
	if got := historyScopeSuffix(db.HistoryEntry{}); got != "" {
		t.Fatalf("老记录（两格全空）= %q，want 空串", got)
	}
	if got := historyScopeSuffix(db.HistoryEntry{DatabaseName: "  "}); got != "" {
		t.Fatalf("只有空白 = %q，want 空串", got)
	}
	if got := historyScopeSuffix(db.HistoryEntry{DatabaseName: "sales"}); got != "（作用域：sales）" {
		t.Fatalf("只带库 = %q", got)
	}
	if got := historyScopeSuffix(db.HistoryEntry{SchemaName: "ops"}); got != "（作用域：ops）" {
		t.Fatalf("只带 Schema = %q", got)
	}
	if got := historyScopeSuffix(db.HistoryEntry{DatabaseName: "sales", SchemaName: "ops"}); got != "（作用域：sales · ops）" {
		t.Fatalf("两格都带 = %q", got)
	}
}

// TestLoadHistoryEntryDoesNotBlankInheritedScope 是老记录那一档：一条**没有作用域**的
// 历史开成新页签时，不许把页签从 newPage 继承来的那一格抹成显式的空选择。
//
// 直接调生产那颗 `loadHistoryEntry` 而不是跨帧点行：「谁来调它」已由
// TestHistoryToolbarOpensDialogAndLoadsEntry 钉住，这里量的是它内部那两道空值守卫。
func TestLoadHistoryEntryDoesNotBlankInheritedScope(t *testing.T) {
	v := newTestView()
	// newPage 把 `v.Schema.Current()` 抄进 page.Database（view.go:3297）——这一格非空
	// 才让「无条件写空串」这种实现变得看得见：写之前它是继承值，写之后就没了。
	v.Schema.Options = []string{"继承库"}
	v.Schema.Selected = 0
	if got := v.Schema.Current(); got != "继承库" {
		t.Fatalf("前置：夹具没把工具栏那一格立起来（Current = %q）", got)
	}

	before := len(v.pages)
	v.loadHistoryEntry(db.HistoryEntry{
		ID:        7,
		Kind:      db.KindSQLQuery,
		Statement: "SELECT 1",
		CreatedAt: time.Now(),
	})
	if len(v.pages) != before+1 {
		t.Fatalf("页签数 = %d，want %d", len(v.pages), before+1)
	}
	loaded := v.pages[0]
	if loaded.Database != "继承库" {
		t.Fatalf("老记录开出来的页签库 = %q，want 保留继承值（空串不该覆盖它）", loaded.Database)
	}
	if loaded.Schema != "" {
		t.Fatalf("老记录开出来的页签 Schema = %q，want 空", loaded.Schema)
	}
	if strings.Contains(loaded.Status, "作用域") {
		t.Fatalf("老记录的状态格出现了作用域字样：%q（看着像界面坏掉）", loaded.Status)
	}
}

// TestHistoryStoreRoundTrip 走真 SQLite：写进去的字段读回来一字不差，
// 清空真的清掉（两段式确认的第二步调的就是它）。
func TestHistoryStoreRoundTrip(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	resetQueryHistory(t)

	// 两格的夹具**刻意不对称**：一条只填库、另一条只填 Schema。两格同形（都空或都填
	// 同名值）时「把这两列写反／扫反」的变异是恒绿的——写侧与读侧共用那份列序常量，
	// 两边一起错就自洽，只有值本身能指出哪一格是哪一格（§6.20.19 那条同一口径）。
	recordSQLHistory(db.KindSQLQuery, queryHistoryScope{connection: "HIS 主库", database: "sales"},
		"SELECT * FROM orders WHERE id = $1", "成功", 7, 12*time.Millisecond)
	recordSQLHistory(db.KindSQLQuery, queryHistoryScope{schema: "archive"},
		"BROKEN", "失败: 语法错误", 0, 0)

	entries, err := queryHistoryEntries(queryHistoryLimit)
	if err != nil {
		t.Fatalf("queryHistoryEntries: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("读回 %d 条，want 2：%+v", len(entries), entries)
	}
	// 倒序：最近一条在前。
	if entries[0].Statement != "BROKEN" || entries[0].Status != "失败: 语法错误" {
		t.Fatalf("最新一条 = %+v", entries[0])
	}
	if entries[0].DatabaseName != "" || entries[0].SchemaName != "archive" {
		t.Fatalf("只填 Schema 那条往返 = 库 %q Schema %q，want 空/archive",
			entries[0].DatabaseName, entries[0].SchemaName)
	}
	latest := entries[1]
	if latest.ConnectionID != "HIS 主库" || latest.RowsAffected != 7 || latest.DurationMs != 12 {
		t.Fatalf("字段往返 = %+v", latest)
	}
	if latest.DatabaseName != "sales" || latest.SchemaName != "" {
		t.Fatalf("只填库那条往返 = 库 %q Schema %q，want sales/空",
			latest.DatabaseName, latest.SchemaName)
	}
	if latest.CreatedAt.IsZero() {
		t.Fatal("时间戳没落库")
	}
	if latest.Kind != db.KindSQLQuery {
		t.Fatalf("kind = %q", latest.Kind)
	}
	// 落盘位置就是配置目录下的 history.db（第〇节：两个产物共用同一个数据目录）。
	dir, err := config.AppDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, historyFileName)); err != nil {
		t.Fatalf("history.db 没落盘: %v", err)
	}

	if err := clearQueryHistory(); err != nil {
		t.Fatalf("clearQueryHistory: %v", err)
	}
	entries, err = queryHistoryEntries(queryHistoryLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("清空之后还剩 %d 条", len(entries))
	}
}

// TestHistoryStoreMigratesLegacySchema 是「补列那一步跑得通」的唯一经验证据：用户机器
// 上那份 history.db 是 §6.20.19 那一版建的，只有七列，而 `CREATE TABLE IF NOT EXISTS`
// 对**存在**的表是空操作、不会补列。这里先手写一张旧形状的真表灌一行，再交给
// OpenHistoryStore 打开——它必须补上两列、老行读得回来、新行写得进去、再开一次不炸。
//
// 顺带证伪两件「注释里写着对」的事：
//   - `pragma_table_info` 在当前这颗纯 Go SQLite 驱动里**真的可用**（不可用时补列直接
//     报错，症状是历史从此不再记账，而界面只顶着一句读不懂的话）；
//   - ALTER 给已存在的行填的是 DEFAULT 空串而不是 NULL（NULL 扫进 Go 的 string 会报错，
//     症状是"升级之后历史列表整片打不开"）。
func TestHistoryStoreMigratesLegacySchema(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, historyFileName)
	const legacyDDL = `
CREATE TABLE history (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    kind          TEXT    NOT NULL,
    connection_id TEXT    NOT NULL DEFAULT '',
    statement     TEXT    NOT NULL DEFAULT '',
    status        TEXT    NOT NULL DEFAULT '',
    rows_affected INTEGER NOT NULL DEFAULT 0,
    duration_ms   INTEGER NOT NULL DEFAULT 0,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO history (kind, connection_id, statement, status, rows_affected, duration_ms, created_at)
VALUES ('sql_query', '老库留下的那条', 'SELECT 1', '成功', 1, 3, '2026-09-20 08:00:00');
`
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(legacyDDL); err != nil {
		_ = raw.Close()
		t.Fatalf("造旧库失败: %v", err)
	}
	// 负对照：夹具确实是**没有那两列**的旧形状。少了这一句，表本来就有两列时这条
	// 迁移闸门照样全绿——那等于什么都没测。
	if _, err := raw.Exec(
		`INSERT INTO history (kind, database_name, statement) VALUES ('sql_query', 'x', 'SELECT 2')`); err == nil {
		_ = raw.Close()
		t.Fatal("夹具造出来的旧库已经有 database_name 列（负对照失效，测不到迁移）")
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("关掉造库句柄: %v", err)
	}

	store, err := db.OpenHistoryStore(path)
	if err != nil {
		t.Fatalf("打开旧库失败（补列那一步没跑通）: %v", err)
	}
	entries, err := store.QueryKinds([]db.HistoryKind{db.KindSQLQuery}, 10)
	if err != nil {
		_ = store.Close()
		t.Fatalf("老库读不回来: %v", err)
	}
	if len(entries) != 1 {
		_ = store.Close()
		t.Fatalf("读到 %d 条，want 1：%+v", len(entries), entries)
	}
	if entries[0].Statement != "SELECT 1" || entries[0].ConnectionID != "老库留下的那条" {
		_ = store.Close()
		t.Fatalf("老行读回来 = %+v", entries[0])
	}
	if entries[0].DatabaseName != "" || entries[0].SchemaName != "" {
		_ = store.Close()
		t.Fatalf("老行的两格 = %q / %q，want 空串（ALTER 补的默认值）",
			entries[0].DatabaseName, entries[0].SchemaName)
	}
	// 写侧：缺列时这一句必报 `no such column: database_name`。
	if err := store.Insert(db.HistoryEntry{Kind: db.KindSQLQuery, ConnectionID: "新的一条",
		DatabaseName: "sales", SchemaName: "ops", Statement: "SELECT 2",
		Status: "成功", RowsAffected: 2, DurationMs: 4}); err != nil {
		_ = store.Close()
		t.Fatalf("补列之后仍然写不进去: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("关掉第一次的句柄: %v", err)
	}

	// 幂等：SQLite 没有 ADD COLUMN IF NOT EXISTS，全靠那枚列名探针。探针失效时
	// 的症状是"这一次能用、重启之后历史彻底读不出来"，所以第二次打开必须独立验。
	again, err := db.OpenHistoryStore(path)
	if err != nil {
		t.Fatalf("第二次打开失败（补列不幂等）: %v", err)
	}
	defer again.Close()
	entries, err = again.QueryKinds([]db.HistoryKind{db.KindSQLQuery}, 10)
	if err != nil {
		t.Fatalf("重开之后读不回来: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("重开读到 %d 条，want 2：%+v", len(entries), entries)
	}
	if entries[0].DatabaseName != "sales" || entries[0].SchemaName != "ops" {
		t.Fatalf("新写的两格 = %q / %q，want sales / ops", entries[0].DatabaseName, entries[0].SchemaName)
	}
}

// TestQueryHistoryRecordsParametersNotValues 是本项的隐私口径闸门（§6.20.14）：
// 参数化的值只活在页签内存里，**历史库落的是编辑器里那段脚本原文**。
// 这里直接断言"库里存的是带占位符的那一段、且值一个字都没有"。
func TestQueryHistoryRecordsParametersNotValues(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	resetQueryHistory(t)

	// 编辑器里那段脚本（用户在页签里看到的就是它），值只在弹窗里存在过。
	const editorText = "SELECT * FROM patients WHERE mrn = $1"
	const secret = "住院号-000123"
	recordSQLHistory(db.KindSQLQuery, queryHistoryScope{connection: "HIS 主库"}, editorText, "成功", 1, time.Millisecond)

	entries, err := queryHistoryEntries(queryHistoryLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("读回 %d 条", len(entries))
	}
	if entries[0].Statement != editorText {
		t.Fatalf("落库语句 = %q，want 编辑器原文", entries[0].Statement)
	}
	if strings.Contains(entries[0].Statement, secret) {
		t.Fatalf("参数值进了历史库：%q", entries[0].Statement)
	}
}

// TestQueryHistoryWriteFailureDoesNotAbortRun：库打不开（这里把 APPDATA 指到一个
// **文件**上，MkdirAll 必失败）时，查询本身仍要成功，事实留在模块状态里给弹窗显示。
func TestQueryHistoryWriteFailureDoesNotAbortRun(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPDATA", blocker)
	resetQueryHistory(t)

	recordSQLHistory(db.KindSQLQuery, queryHistoryScope{connection: "HIS 主库"}, "SELECT 1", "成功", 0, time.Millisecond)
	if message := queryHistoryLastError(); message == "" {
		t.Fatal("库打不开时没有留下任何说明（静默失败）")
	}
	if _, err := queryHistoryEntries(10); err == nil {
		t.Fatal("库打不开时读历史没有报错")
	}
}

// ---------- 跨帧点击 ----------

// TestHistoryToolbarOpensDialogAndLoadsEntry：点工具栏那颗 → 弹窗开 → 列表里有那条
// 历史 → 点那一行 → 开成**新页签**（当前页签的文本不许被动到）。
func TestHistoryToolbarOpensDialogAndLoadsEntry(t *testing.T) {
	// 顺序要紧：夹具构造里会 closeLoggersForTest（它顺手关掉历史库句柄），
	// 所以种子数据必须在夹具**之后**写——写在前面会被那次收尾关掉、再按夹具自己的
	// APPDATA 重新开一个空库，症状是"弹窗里读到 0 条"。
	h := newToolbarHarness(t, 1180)
	resetQueryHistory(t)
	// 三格都填、且填成互不相同的名字：只断「连接回来了」会让「库与 Schema 写反」
	// 这种实现照样通过（同一条理由见上面往返用例的夹具口径）。
	recordSQLHistory(db.KindSQLQuery, queryHistoryScope{connection: "HIS 主库", database: "sales", schema: "archive"},
		"SELECT * FROM orders", "成功", 2, 5*time.Millisecond)
	page := h.page
	page.Editor.SetText("SELECT 现在写的这一条")
	h.frame()

	openBtn := h.revealButton(h.v.History.Clicked())
	h.clickToolbar(openBtn)
	if !h.v.historyOpen {
		t.Fatal("点「查询历史」没有开弹窗")
	}
	// 读历史在协程里，落帧几轮等它回投（与导出/搜索那几条同一形状）。
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && len(h.v.historyEntries) == 0 {
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	if len(h.v.historyEntries) != 1 {
		// 把"没读到"和"读失败"分开报：前者是慢，后者要看到库的原话。
		t.Fatalf("弹窗里读到 %d 条历史（loading=%v err=%q）：%+v",
			len(h.v.historyEntries), h.v.historyLoading, firstNonEmptyString(h.v.historyErr, queryHistoryLastError()), h.v.historyEntries)
	}

	before := len(h.v.pages)
	row := h.revealHistoryRow()
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Press, Position: row, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: row, Source: pointer.Mouse})
	h.frame()
	h.frame()
	if got := len(h.v.pages); got != before+1 {
		t.Fatalf("点历史行之后页签数 = %d，want %d", got, before+1)
	}
	loaded := h.v.pages[0]
	if loaded.Editor.Text() != "SELECT * FROM orders" {
		t.Fatalf("新页签里的脚本 = %q", loaded.Editor.Text())
	}
	if loaded.Connection != "HIS 主库" {
		t.Fatalf("新页签的连接 = %q，want 历史里那条", loaded.Connection)
	}
	// #207 的那一格：PG 的 search_path 落在 page.Schema 上，回填漏了这一格的症状是
	// 「换了个库之后所有非限定名都查不到」，而界面看着一切正常（§6.14.1 ③）。
	if loaded.Database != "sales" {
		t.Fatalf("新页签的库 = %q，want 历史里那条", loaded.Database)
	}
	if loaded.Schema != "archive" {
		t.Fatalf("新页签的 Schema = %q，want 历史里那条（这一格漏填＝PG 丢 search_path）", loaded.Schema)
	}
	if page.Editor.Text() != "SELECT 现在写的这一条" {
		t.Fatalf("当前页签被改动了：%q", page.Editor.Text())
	}
	if h.v.historyOpen {
		t.Fatal("载入之后弹窗没关")
	}
}

// TestHistoryDialogEscapeAndClear：Esc 关弹窗；「清空历史」是两段式——第一下只改口，
// 第二下才真删。只断"删掉了"会让"一下点就删"的实现也过。
func TestHistoryDialogEscapeAndClear(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	resetQueryHistory(t)

	h := newToolbarHarness(t, 1180)
	h.v.openHistoryDialog()
	if !h.v.historyOpen {
		t.Fatal("openHistoryDialog 没开")
	}
	// 先落一帧：Esc 的过滤器是在 Layout 里登记的，事件必须在它登记之后才排得上队
	// （未登记时排进去的按键被路由直接丢掉，症状是"按了没反应"）。
	h.frame()
	h.press(key.NameEscape)
	if h.v.historyOpen {
		t.Fatal("Esc 没关掉查询历史弹窗")
	}

	recordSQLHistory(db.KindSQLQuery, queryHistoryScope{connection: "HIS 主库"}, "SELECT 1", "成功", 0, time.Millisecond)
	h.v.openHistoryDialog()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && len(h.v.historyEntries) == 0 {
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	h.frame()
	clearBtn := h.revealInDialog(h.v.historyClearBtn.Clicked())
	h.clickToolbar(clearBtn)
	if !h.v.historyClearArmed {
		t.Fatal("第一下点「清空历史」没有被判成待确认")
	}
	entries, err := queryHistoryEntries(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("第一下就把历史删了（应当只改口）：%d 条 %+v", len(entries), entries)
	}
	h.clickToolbar(clearBtn)
	if h.v.historyClearArmed {
		t.Fatal("第二下之后仍处于待确认")
	}
	entries, err = queryHistoryEntries(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("第二下之后还剩 %d 条", len(entries))
	}
}

// ---------- 工具栏命中区 ----------

// revealButton 用 Move 事件扫出工具栏上一颗按钮真正可点的窗口坐标。
// 与 firstHits 同一条思路，但一次只找一颗、且按窗口右边界收口（这一批新加的那颗
// 在左组最右端，扫宽了会撞到右组的资产下拉）。
func (h *completionPopupHarness) revealButton(click *widget.Clickable) f32.Point {
	h.t.Helper()
	for y := float32(4); y <= 200; y += 4 {
		for x := float32(4); x <= 1180-4; x += 6 {
			p := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
			h.frame()
			if click.Hovered() {
				return p
			}
		}
	}
	h.t.Fatal("工具栏上扫不到那颗按钮的命中点")
	return f32.Point{}
}

// clickToolbar 在给定坐标上走一次按下/松开。时序与 clickAt 完全一致（工具栏与弹窗
// 里的控件对帧的要求没有区别），所以这里只做别名，不再抄第二遍那段排队代码。
func (h *completionPopupHarness) clickToolbar(p f32.Point) {
	h.clickAt(p)
}

// revealInDialog 在弹窗矩形里扫出一颗控件的命中点。弹窗 760×460 居中于 1180×760，
// 扫描范围就是这块矩形；弹窗开着时工具栏那颗会被遮罩挡住，扫不到是正常的。
func (h *completionPopupHarness) revealInDialog(click *widget.Clickable) f32.Point {
	h.t.Helper()
	for y := float32(150); y <= 610; y += 4 {
		for x := float32(210); x <= 970; x += 6 {
			p := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
			h.frame()
			if click.Hovered() {
				return p
			}
		}
	}
	h.t.Fatal("弹窗里扫不到那颗控件的命中点")
	return f32.Point{}
}

// revealHistoryRow 扫出弹窗列表里第一行的可点坐标（弹窗居中，行在列表顶端）。
// 行号那一档在 #208 里泛化成了 `revealHistoryRowAt`（history_kinds_test.go），这里只做别名，
// 不再抄第二遍那段扫描范围——两遍抄出来的矩形会各自漂。
func (h *completionPopupHarness) revealHistoryRow() f32.Point {
	h.t.Helper()
	return h.revealHistoryRowAt(0)
}

// TestQueryRunRecordsHistoryRow 是这一批的**接线闸门**：走一次真的 startQueryRun
// （页签、会话、执行协程、回投全都在），断言历史库里落下的正是编辑器那段脚本原文
// 与页签连的那个资产名。只测 recordSQLHistory 本体是不够的——"谁在什么时候调它"
// 才是接线，而 `req.script.Text` 是编辑器原文（不是把参数值填进去之后的 SQL）。
func TestQueryRunRecordsHistoryRow(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	resetQueryHistory(t)

	rec := &sessRecorder{identities: map[string]int64{}, release: make(chan struct{})}
	for _, pt := range []config.ProfileType{
		config.ProfileMSSQL, config.ProfileMySQL, config.ProfilePostgres, config.ProfileOracle,
	} {
		if stmt := sessionIdentitySQL(pt); stmt != "" {
			rec.identities[stmt] = 57
		}
	}
	driver := fmt.Sprintf("sql-query-history-%d", scriptedDriverID.Add(1))
	sql.Register(driver, &sessDriver{rec: rec})

	h := newQueryHarness(t, 1)
	t.Cleanup(func() { h.v.dropSession(h.page.sess, "test_end") })
	profile := &config.ConnectionProfile{Name: "历史闸门库", Type: config.ProfileMySQL}
	const script = "SELECT n FROM patients WHERE mrn = ?"
	// 页签上那两格填成**两个不同的名字**：这一条钉的是「谁把哪一格交给谁」，
	// 两格同值时「实参写反」这种变异读回来照样对得上。
	h.page.Database = "门库"
	h.page.Schema = "门Schema"

	h.v.startQueryRun(queryRunRequest{
		page:    h.page,
		profile: profile,
		scope:   "gate",
		driver:  driver,
		dsn:     "user=gate;password=gate-not-a-secret;host=127.0.0.1",
		script:  sqlScript{Text: script},
	})
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && h.page.Running {
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	if h.page.Running {
		t.Fatal("执行没在 5 秒内结束")
	}

	entries, err := queryHistoryEntries(10)
	if err != nil {
		t.Fatalf("读历史: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("执行完一次落了 %d 条历史，want 1：%+v", len(entries), entries)
	}
	entry := entries[0]
	if entry.Statement != script {
		t.Fatalf("落库语句 = %q，want 编辑器原文 %q", entry.Statement, script)
	}
	if entry.ConnectionID != "历史闸门库" {
		t.Fatalf("落库连接 = %q，want 页签连的资产名", entry.ConnectionID)
	}
	if entry.DatabaseName != "门库" || entry.SchemaName != "门Schema" {
		t.Fatalf("落库作用域 = 库 %q Schema %q，want 页签上那两格门库／门Schema",
			entry.DatabaseName, entry.SchemaName)
	}
	if strings.Contains(entry.Statement, "gate-not-a-secret") {
		t.Fatalf("连接串或参数值进了历史：%q", entry.Statement)
	}
}

// TestShutdownClosesHistoryDB：接上历史库之后它必须进 Shutdown 那条链（§6.15）。
// 这里断的是"句柄真的关了"，并顺手证明关掉之后还能重新打开（下次启动照常）。
func TestShutdownClosesHistoryDB(t *testing.T) {
	// 夹具自己会把 APPDATA 指到一个新的 temp 目录，所以顺序必须是"先起夹具、
	// 再往它的目录里写"——反过来写进的是另一个目录，重开后读到的是空库。
	h := newQueryHarness(t, 1)
	resetQueryHistory(t)
	recordSQLHistory(db.KindSQLQuery, queryHistoryScope{connection: "HIS 主库"}, "SELECT 1", "成功", 0, time.Millisecond)
	if _, err := queryHistoryEntries(1); err != nil {
		t.Fatalf("前置：库没打开: %v", err)
	}
	if err := h.v.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	queryHistoryStore.mu.Lock()
	open := queryHistoryStore.store != nil
	queryHistoryStore.mu.Unlock()
	if open {
		t.Fatal("Shutdown 之后历史库的句柄还开着（Windows 上会占着 history.db）")
	}
	// 重新打开：关的是这一次的句柄，不是把功能永久关掉。
	entries, err := queryHistoryEntries(10)
	if err != nil {
		t.Fatalf("Shutdown 之后重新打开失败: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("重开后读到 %d 条，want 1（数据该还在）", len(entries))
	}
}
