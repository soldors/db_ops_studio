package sql_query

import (
	"os"
	"strconv"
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

// 层③：跨帧点击（`input.Router` 合成事件，一次点击的 Press/Release 各占一帧）。
// 这一层量的是三处入口各自的动作面，纯函数与密文那两层都量不到它们：
//   - 工具栏第 7 颗开弹窗，遮罩挡住下面那一层；
//   - 历史行内那颗 ☆ 收一条，且**不连带**开页签、**不关弹窗**（连着收是常态）；
//   - 收藏弹窗点一行开**新页签**，三格作用域都回填（PG 那条断到 `page.Schema`）；
//   - 行内 × 只删那一行，且删完之后同一位置那颗 × 删的是新的那一行（回调按名字绑）；
//   - 重名/超限时报错文案出现、列表长度不变、密文件一个字节都没被改写。
//
// 坐标一律扫出来而不是硬编码：弹窗居中于 1180×760，行高与色板一样会随主题动。

// ---------- 夹具与坐标扫描 ----------

// favoritesSeededHarness 起一个「收藏已经落盘、内存副本也备好了」的视图。
// 顺序要紧：`newToolbarHarness` 自己会把 APPDATA 指到一个新的 temp 目录，
// 种子必须在那之后写（写在前面进的是别的目录，症状是弹窗里读到 0 条）。
// 内存副本单独置好是为了让这一层只量交互——密文通路另有两条闸门管。
func favoritesSeededHarness(t *testing.T, items []SQLFavorite) *completionPopupHarness {
	t.Helper()
	h := newToolbarHarness(t, 1180)
	if err := saveSQLFavorites(items); err != nil {
		t.Fatalf("种子收藏落盘失败: %v", err)
	}
	h.v.favorites = items
	h.v.favoritesLoaded = true
	h.v.favoritesErr = ""
	return h
}

// seedFavoriteProfiles 把「能不能被解出来」这一格摆好：`favoriteMissingAsset` 的判据是
// 资产名解不出 profile，不塞名字的三条夹具会被全部判成孤儿，happy path 就量不到了。
// 用 config.SetProfiles（进程内缓存）而不是真写 app_config.enc；收尾必须复位——
// 这个缓存留给后面的用例就是让它们拿到别人的资产表。
func seedFavoriteProfiles(t *testing.T) {
	t.Helper()
	config.SetProfiles([]config.ConnectionProfile{
		{ID: "fav_ms", Name: "HIS 主库", Type: config.ProfileMSSQL, Host: "10.0.0.1", Port: 1433, User: "sa", Password: "p"},
		{ID: "fav_pg", Name: "HIS PG", Type: config.ProfilePostgres, Host: "10.0.0.2", Port: 5432, User: "postgres", Password: "p"},
		{ID: "fav_my", Name: "HIS MySQL", Type: config.ProfileMySQL, Host: "10.0.0.3", Port: 3306, User: "root", Password: "p"},
	})
	t.Cleanup(func() { config.SetProfiles(nil) })
}

// clickAt 在任意坐标走一次按下/松开（Move/Press/Release 各占一帧，收尾再补两帧）。
// 命中点在工具栏还是在弹窗里对时序没有区别，所以工具栏那颗也走这里。
func (h *completionPopupHarness) clickAt(p f32.Point) {
	h.t.Helper()
	h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Press, Position: p, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: p, Source: pointer.Mouse})
	h.frame()
	h.frame()
}

// scanInDialog 在弹窗矩形内按 given 的 x 区间逐点 Move，直到 want 报告被悬停。
// y 从列表第一行之前一点起扫（弹窗顶在 150，标题带 28 + 内衬 12 + 表头 26 ⇒ 首行 216）。
func (h *completionPopupHarness) scanInDialog(want func() bool, xs func() []float32, yFrom, yTo float32) f32.Point {
	h.t.Helper()
	for y := yFrom; y <= yTo; y += 3 {
		for _, x := range xs() {
			p := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
			h.frame()
			if want() {
				return p
			}
		}
	}
	h.t.Fatal("弹窗里扫不到那个控件的命中点")
	return f32.Point{}
}

// revealFavoriteRow 扫出收藏弹窗列表第 index 行的可点坐标。
// x 只在最左那一格（收藏名 130dp）里走：行宽 444dp，右端 26dp 是那颗 ×，
// 扫到那里点到的就不是「打开这一行」了。
func (h *completionPopupHarness) revealFavoriteRow(index int) f32.Point {
	h.t.Helper()
	return h.scanInDialog(func() bool {
		return len(h.v.favoriteRows) > index && h.v.favoriteRows[index].click.Hovered()
	}, func() []float32 { return ascending(230, 300, 3) }, rowY(0), rowY(5))
}

// revealFavoriteKick 扫出第 index 行行末那颗 × 的命中点。
// x 从列表右内沿倒着走（列表占 222..666，× 那一格是最后 26dp）。
func (h *completionPopupHarness) revealFavoriteKick(index int) f32.Point {
	h.t.Helper()
	return h.scanInDialog(func() bool {
		if len(h.v.favoriteRows) <= index {
			return false
		}
		return h.v.favoriteRows[index].remove.Clicked().Hovered()
	}, func() []float32 { return descending(664, 630, 2) }, rowY(index), rowY(index)+24)
}

// revealHistoryStar 扫出历史弹窗第 index 行行末那颗 ☆ 的命中点。
// 历史列表铺满弹窗（222..958），星标那一格是最后 28dp。
func (h *completionPopupHarness) revealHistoryStar(index int) f32.Point {
	h.t.Helper()
	return h.scanInDialog(func() bool {
		if len(h.v.historyRows) <= index {
			return false
		}
		return h.v.historyRows[index].star.Hovered()
	}, func() []float32 { return descending(955, 930, 2) }, rowY(index), rowY(index)+24)
}

// revealDialogFooter 扫出弹窗底部那一排动作键（取消在左、确认在右）里的一颗。
// 只扫底带（约 540..600）与右半（958 起倒着走），免得整片弹窗重扫一遍上千帧。
func (h *completionPopupHarness) revealDialogFooter(click *widget.Clickable) f32.Point {
	h.t.Helper()
	return h.scanInDialog(click.Hovered, func() []float32 { return descending(956, 700, 3) }, 540, 604)
}

// rowY 返回第 index 行的行顶窗口坐标（y 向下）：弹窗顶 150 + 标题带 28 + 内衬 12 +
// 表头 26，之后每行 26dp。两个弹窗的这一段是同一条结构，所以共用。
func rowY(index int) float32 {
	return float32(150 + 28 + 12 + 26 + 26*index)
}

func ascending(from, to, step float32) []float32 {
	var out []float32
	for x := from; x <= to; x += step {
		out = append(out, x)
	}
	return out
}

func descending(from, to, step float32) []float32 {
	var out []float32
	for x := from; x >= to; x -= step {
		out = append(out, x)
	}
	return out
}

// ---------- 入口 1：工具栏第 7 颗 ----------

// TestFavoritesToolbarOpensAndFormPrefersSelection 走的是「把正在写的这段留起来」那一路：
// 点那颗 → 弹窗开 → 表单里预填的必须是**选区**（与执行/历史同一把尺子，
// `executionSQLScript`），而不是整篇编辑器文本；然后是两种收法（✕ 与 Esc）。
func TestFavoritesToolbarOpensAndFormPrefersSelection(t *testing.T) {
	h := favoritesSeededHarness(t, favoriteFixture())
	seedFavoriteProfiles(t)
	const full = "SELECT 1\nFROM dbo.orders"
	h.page.Editor.SetText(full)
	// SetText 会把选区清掉，所以选区必须在它之后设：选住第二行那 15 个 rune。
	h.page.Editor.SetCaret(24, 9)
	h.frame()

	btn := h.revealButton(h.v.Favorites.Clicked())
	h.clickAt(btn)
	if !h.v.favoritesOpen {
		t.Fatal("点工具栏第 7 颗没开弹窗")
	}
	if got := h.v.favoriteBody.Text(); got != "FROM dbo.orders" {
		t.Fatalf("预填的正文 = %q, want 选区那一段（整篇塞进来等于选区没起作用）", got)
	}
	if got := h.v.favoriteName.Editor.Text(); got != "FROM dbo.orders" {
		t.Fatalf("预填的名字 = %q, want 选区首行", got)
	}
	// 作用域抄的是**页签**那三格，不是工具栏那两个下拉（切过页签后两者并不相同）。
	h.page.Connection, h.page.Database, h.page.Schema = "HIS PG", "hisdb", "ipa"
	h.v.closeFavoriteDialog()
	h.v.openFavoriteDialog()
	if got := favoriteScopeText(h.v.favoriteDraft); got != "HIS PG · hisdb · ipa" {
		t.Fatalf("草稿作用域 = %q, want 页签那三格", got)
	}

	// 弹窗开着时那颗星不该还能被点着：遮罩没有 PassOp，按下会被 scrim 吃掉。
	// 这一条顺手钉「没人日后给弹窗加一层透传」。
	h.clickAt(btn)
	if !h.v.favoritesOpen {
		t.Fatal("弹窗开着时点工具栏把它关了（遮罩漏了输入隔离）")
	}

	closeBtn := h.revealInDialog(h.v.favoriteClose.Clicked())
	h.clickAt(closeBtn)
	if h.v.favoritesOpen {
		t.Fatal("点标题行的 ✕ 没关弹窗")
	}

	h.clickAt(btn)
	if !h.v.favoritesOpen {
		t.Fatal("第二次点没再开起来")
	}
	h.frame()
	h.press(key.NameEscape)
	if h.v.favoritesOpen {
		t.Fatal("Esc 没关收藏弹窗")
	}
}

// ---------- 入口 2：历史行内那颗 ☆ ----------

// TestHistoryStarCollectsThatRowOnly 是这一批唯一钉「点星不算点行」的一条：
// 星标画在整行命中区**里面**，靠 Gio 把按下只派给最前登记的那块区域。
// 先例见 tab_overflow_test.go 的「点 × 顺带切了页签」——那是同一个坑的形状。
func TestHistoryStarCollectsThatRowOnly(t *testing.T) {
	h := newToolbarHarness(t, 1180)
	resetQueryHistory(t)
	recordSQLHistory(db.KindSQLQuery, queryHistoryScope{connection: "HIS 主库"}, "SELECT * FROM orders", "成功", 2, 5*time.Millisecond)
	// 懒加载的前半句：夹具起到现在都没有读过收藏盘（在 NewView 里读的那一档会让
	// 「打开 SQL 查询页」这一次就碰上主密钥，见 ensureSQLFavorites 的注释）。
	if h.v.favoritesLoaded {
		t.Fatal("还没打开历史就已经读了收藏盘")
	}
	h.v.openHistoryDialog()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && len(h.v.historyEntries) == 0 {
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	if len(h.v.historyEntries) != 1 {
		t.Fatalf("前置：历史没读回来（loading=%v）", h.v.historyLoading)
	}
	// 后半句：那一行星标的判定读过一次盘。它是这一路**唯一**的收藏读取来源——
	// 这里没有调过 openFavoriteDialog，读到 true 只能是排版时懒加载起来的。
	if !h.v.favoritesLoaded {
		t.Fatal("历史弹窗那颗星的判定没读过盘（实心判定永远拿不到数据）")
	}

	before := len(h.v.pages)
	star := h.revealHistoryStar(0)
	h.clickAt(star)
	if got := len(h.v.pages); got != before {
		t.Fatalf("点星顺带把那一行开成了新页签：页签数 %d, want %d", got, before)
	}
	if !h.v.historyOpen {
		t.Fatal("收完把历史弹窗关了（连着收几条是这一路的常态）")
	}
	if got := h.v.status; got != "已收藏 SELECT * FROM orders" {
		t.Fatalf("状态栏 = %q", got)
	}
	// 落盘的是密文里那一条，不是内存副本：这一句把「收完就写」与「只改内存」分开。
	onDisk, err := loadSQLFavorites()
	if err != nil {
		t.Fatalf("读回收藏失败: %v", err)
	}
	if len(onDisk) != 1 {
		t.Fatalf("落盘 %d 条, want 1：%+v", len(onDisk), onDisk)
	}
	// 收藏时刻是点下去那一刻的 time.Now，不是夹具里的常量，所以单独断「有值」，
	// 其余五格交给 equalFavorites（把 At 清零只是让它不比这一格）。
	if onDisk[0].At.IsZero() {
		t.Fatal("从历史收进来的那条没记收藏时刻")
	}
	comparable := onDisk[0]
	comparable.At = time.Time{}
	equalFavorites(t, comparable, SQLFavorite{
		Name: "SELECT * FROM orders", Body: "SELECT * FROM orders", Connection: "HIS 主库",
	}, "从历史收进来那条")
	// Database/Schema 恒空是**如实**：`db.HistoryEntry` 里没有这两格（§6.26「顺带查实的一条」）。
	if onDisk[0].Database != "" || onDisk[0].Schema != "" {
		t.Fatalf("历史那一路凭空造出了作用域: %+v", onDisk[0])
	}
	// 星标随之换成实心（判定读的是同一份内存副本，而不是重读盘）。
	if i := sqlFavoriteBodyIndex(h.v.favoriteItemsForStars(), "SELECT * FROM orders"); i < 0 {
		t.Fatal("收完之后的实心判定没命中那一行")
	}

	// 再点一次那一颗：不产生第二条，而是报出已有那条的名字（重名加后缀是
	// 「第一次收」的策略，不是「收了两次」的策略）。
	h.clickAt(star)
	again, err := loadSQLFavorites()
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 1 {
		t.Fatalf("点第二次之后落盘 %d 条, want 1：%+v", len(again), again)
	}
	if got := h.v.status; got != "这段脚本已经在收藏里：SELECT * FROM orders" {
		t.Fatalf("重复收那一行的答复 = %q", got)
	}
}

// ---------- 入口 3：收藏弹窗那一列表 ----------

// TestFavoriteRowOpensNewTabWithAllThreeScopeFields 钉待拍 ⑥：点一行开的是**新页签**，
// 且三格作用域都要回填。`Schema` 是这一条的重点——PG 的页签目标是（库, Schema）两格，
// 只回填连接的那条路会丢 search_path，那段脚本里的非限定表名回到页签后解析到别的 Schema 上。
func TestFavoriteRowOpensNewTabWithAllThreeScopeFields(t *testing.T) {
	h := favoritesSeededHarness(t, favoriteFixture())
	seedFavoriteProfiles(t)
	h.page.Editor.SetText("SELECT 我正在写的东西")
	h.frame()
	h.v.openFavoriteDialog()
	h.frame()

	before := len(h.v.pages)
	current := h.page.Editor.Text()
	row := h.revealFavoriteRow(1)
	h.clickAt(row)

	if got := len(h.v.pages); got != before+1 {
		t.Fatalf("点一行之后页签数 = %d, want %d（新页签）", got, before+1)
	}
	opened := h.v.pages[0]
	want := favoriteFixture()[1]
	if opened.Editor.Text() != want.Body {
		t.Fatalf("新页签的脚本 = %q, want 收藏正文", opened.Editor.Text())
	}
	if opened.Title != want.Name {
		t.Fatalf("新页签标题 = %q, want 收藏名", opened.Title)
	}
	if opened.Connection != want.Connection || opened.Database != want.Database {
		t.Fatalf("新页签作用域 = (%q, %q), want (%q, %q)",
			opened.Connection, opened.Database, want.Connection, want.Database)
	}
	if opened.Schema != want.Schema {
		t.Fatalf("新页签 Schema = %q, want %q（丢了它那段脚本会跑到别的 Schema 上）",
			opened.Schema, want.Schema)
	}
	if opened.Status != "来自查询收藏：在院人数" {
		t.Fatalf("那一页的状态格 = %q", opened.Status)
	}
	if h.v.status != "已在查询页签中打开收藏 在院人数" {
		t.Fatalf("状态栏 = %q", h.v.status)
	}
	if h.page.Editor.Text() != current {
		t.Fatalf("当前页签被覆盖了：%q", h.page.Editor.Text())
	}
	if h.v.favoritesOpen {
		t.Fatal("开成页签之后弹窗没关")
	}
}

// TestFavoriteMissingAssetStillOpensThatTab 钉待拍 ⑦：绑的资产没了**照开**（拒绝打开的话
// 用户连正文都拿不到），但**不自动换资产**——静默把一条 SQL 拨到另一台机器上跑，
// 比打不开严重得多。这里故意塞一个「另一台」，让自动换档有地方可换。
func TestFavoriteMissingAssetStillOpensThatTab(t *testing.T) {
	h := favoritesSeededHarness(t, []SQLFavorite{
		{Name: "孤儿", Body: "SELECT 1", Connection: "已经删掉的资产", Database: "d", Schema: "s"},
	})
	config.SetProfiles([]config.ConnectionProfile{
		{ID: "other", Name: "另一台", Type: config.ProfilePostgres, Host: "10.0.0.9", Port: 5432, User: "u", Password: "p"},
	})
	t.Cleanup(func() { config.SetProfiles(nil) })
	h.page.Connection = "另一台"
	h.frame()
	h.v.openFavoriteDialog()
	h.frame()

	row := h.revealFavoriteRow(0)
	h.clickAt(row)

	opened := h.v.pages[0]
	if opened.Editor.Text() != "SELECT 1" {
		t.Fatalf("正文没打开：%q（拒绝打开等于连正文都拿不到）", opened.Editor.Text())
	}
	if opened.Connection != "已经删掉的资产" {
		t.Fatalf("连接被自动换成了 %q（不许静默把脚本拨到另一台机器上）", opened.Connection)
	}
	const want = "收藏绑的资产「已经删掉的资产」已不存在，请重选连接（正文已打开，未自动换资产）"
	if opened.Status != want {
		t.Fatalf("那一页的状态格 = %q, want 点名那句", opened.Status)
	}
	if h.v.status != want {
		t.Fatalf("状态栏 = %q（那句话要同时落在状态栏，它会被下一次操作冲掉，所以页签里也要有一份）", h.v.status)
	}
	// 反面对照：名字解得出来的那一条不该出现这句话。
	if got := h.v.favoriteMissingAsset(SQLFavorite{Name: "n", Body: "SELECT 1", Connection: "另一台"}); got != "" {
		t.Fatalf("解得出 profile 的那条被判成了孤儿: %q", got)
	}
	if got := h.v.favoriteMissingAsset(SQLFavorite{Name: "n", Body: "SELECT 1"}); got != "" {
		t.Fatalf("没绑资产的那条不该点名: %q", got)
	}
}

// TestFavoriteRowRemoveDeletesOnlyThatRow 钉两件事：行内 × 只删那一行（不是整表、
// 也不是隔壁那一行），且**删完之后同一位置那颗 × 删的是新的那一行**。
// 后半句是「回调按收藏名绑而不是按下标绑」的判别信号：按下标绑的话第二次点到的
// 是旧下标指向的那条，而它已经在第一次里被删掉了。
func TestFavoriteRowRemoveDeletesOnlyThatRow(t *testing.T) {
	h := favoritesSeededHarness(t, favoriteFixture())
	seedFavoriteProfiles(t)
	h.frame()
	h.v.openFavoriteDialog()
	h.frame()

	before := len(h.v.pages)
	kick := h.revealFavoriteKick(1)
	h.clickAt(kick)

	if got := len(h.v.pages); got != before {
		t.Fatalf("点行内 × 顺带开了页签： %d, want %d", got, before)
	}
	if names := favoriteNamesOf(h.v.favorites); names != "住院明细,SlowQuery" {
		t.Fatalf("删完剩下的 = %s, want 只少那一条", names)
	}
	if !h.v.favoritesOpen {
		t.Fatal("删完把弹窗关了（连着删是这一路的常态）")
	}
	if h.v.status != "已删除收藏 在院人数" {
		t.Fatalf("状态栏 = %q", h.v.status)
	}
	onDisk, err := loadSQLFavorites()
	if err != nil {
		t.Fatal(err)
	}
	if names := favoriteNamesOf(onDisk); names != "住院明细,SlowQuery" {
		t.Fatalf("落盘的还是 %s（内存删了没写回）", names)
	}

	// 同一个位置再点一次：现在坐在那儿的是 SlowQuery。
	second := h.revealFavoriteKick(1)
	h.clickAt(second)
	if names := favoriteNamesOf(h.v.favorites); names != "住院明细" {
		t.Fatalf("第二次删掉的是 %s（按下标绑的回调会删错人）", names)
	}
	if h.v.status != "已删除收藏 SlowQuery" {
		t.Fatalf("状态栏 = %q", h.v.status)
	}
	// 全删空之后列表退回占位那一屏，而不是留下一个空行壳。
	h.clickAt(h.revealFavoriteKick(0))
	if len(h.v.favorites) != 0 {
		t.Fatalf("第三条没删掉: %+v", h.v.favorites)
	}
	if names := favoriteNamesOf(mustReloadFavorites(t)); names != "" {
		t.Fatalf("落盘的还剩 %s", names)
	}
}

func favoriteNamesOf(items []SQLFavorite) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, item.Name)
	}
	out := ""
	for i, part := range parts {
		if i > 0 {
			out += ","
		}
		out += part
	}
	return out
}

func mustReloadFavorites(t *testing.T) []SQLFavorite {
	t.Helper()
	items, err := loadSQLFavorites()
	if err != nil {
		t.Fatalf("读回收藏失败: %v", err)
	}
	return items
}

// TestFavoriteDuplicateNameKeepsEverythingUntouched 钉待拍 ④ 的界面形状：重名那一句
// 要出现、列表长度不变、**密文件一个字节都没被改写**，且弹窗不许自己关掉
// （用户得能改名字再点一次）。顺手量「正文为空」那一档与「取消」那颗。
func TestFavoriteDuplicateNameKeepsEverythingUntouched(t *testing.T) {
	h := favoritesSeededHarness(t, favoriteFixture())
	seedFavoriteProfiles(t)
	path := favoritesFilePath(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h.v.openFavoriteDialog()
	h.frame()

	h.v.favoriteName.Editor.SetText("住院明细")
	h.v.favoriteBody.SetText("SELECT 改了 Also 的一段")
	ok := h.revealDialogFooter(h.v.favoriteOK.Clicked())
	h.clickAt(ok)

	if got := h.v.favoriteError; got != "收藏名 住院明细 已经存在，换一个名字再存（同名不覆盖）" {
		t.Fatalf("重名答复 = %q", got)
	}
	if len(h.v.favorites) != 3 {
		t.Fatalf("重名还是加进列表了：%d 条", len(h.v.favorites))
	}
	assertFileBytes(t, path, before)
	if !h.v.favoritesOpen {
		t.Fatal("报错之后弹窗关了，用户没法改名字")
	}

	// 正文为空那一档走同一颗按钮（它是表单路径独有的第三种拒绝）。
	h.v.favoriteBody.SetText("   ")
	h.clickAt(ok)
	if got := h.v.favoriteError; got != "脚本正文不能为空：先在编辑器里写一段，或从查询历史里点那一行的 ☆" {
		t.Fatalf("空正文答复 = %q", got)
	}
	assertFileBytes(t, path, before)

	// 取消那颗：只关弹窗，不改数据。
	cancel := h.revealDialogFooter(h.v.favoriteCancel.Clicked())
	h.clickAt(cancel)
	if h.v.favoritesOpen {
		t.Fatal("点「取消」没关弹窗")
	}
	if len(h.v.favorites) != 3 {
		t.Fatalf("取消顺带改了列表：%d 条", len(h.v.favorites))
	}

	// 换一个名字再点：这一条要真的存进去并写回密文件。
	h.v.openFavoriteDialog()
	h.frame()
	h.v.favoriteName.Editor.SetText("住院明细 二")
	h.v.favoriteBody.SetText("SELECT 2")
	h.clickAt(ok)
	if h.v.favoriteError != "" {
		t.Fatalf("新名字被拒: %q", h.v.favoriteError)
	}
	if len(h.v.favorites) != 4 || h.v.favorites[0].Name != "住院明细 二" {
		t.Fatalf("表单新增没落到最前: %+v", h.v.favorites)
	}
	if h.v.status != "已收藏 住院明细 二：点工具栏的星形可以按名字找回来" {
		t.Fatalf("状态栏 = %q", h.v.status)
	}
	if names := favoriteNamesOf(mustReloadFavorites(t)); names != "住院明细 二,住院明细,在院人数,SlowQuery" {
		t.Fatalf("落盘的是 %s", names)
	}
}

// TestFavoriteLimitRefusesNewRowsInBothPaths 钉待拍 ⑤：满了**拒绝新增**而不是淘汰最旧，
// 两个写入口（表单与历史那颗 ☆）都得是这一档。
func TestFavoriteLimitRefusesNewRowsInBothPaths(t *testing.T) {
	// 夹具按列表真实的排法造：新增是**前置**的，所以下标 0 是最新那条（k199），
	// 队尾（下标 199）是最早的 k0。断言拿「整列逐格相同」当判据，它同时钉住
	// 「没删掉最早那条」和「没把新来的插到头上」两件事。
	full := make([]SQLFavorite, maxSQLFavorites)
	for i := range full {
		n := maxSQLFavorites - 1 - i
		full[i] = SQLFavorite{Name: "k" + strconv.Itoa(n), Body: "SELECT " + strconv.Itoa(n)}
	}
	h := favoritesSeededHarness(t, full)
	h.v.openFavoriteDialog()
	h.frame()
	ok := h.revealDialogFooter(h.v.favoriteOK.Clicked())
	before := favoriteNamesOf(h.v.favorites)
	if !strings.HasPrefix(before, "k199,") || !strings.HasSuffix(before, ",k0") {
		t.Fatalf("前置：夹具不是「最新在前」的形状: %s", before)
	}

	h.v.favoriteName.Editor.SetText("第 201 条")
	h.v.favoriteBody.SetText("SELECT 201")
	h.clickAt(ok)
	if got := h.v.favoriteError; got != "收藏最多 200 条，请先删除不用的" {
		t.Fatalf("满档时表单的答复 = %q", got)
	}
	if names := favoriteNamesOf(h.v.favorites); names != before {
		t.Fatalf("满档时表单路径动了列表（队尾那条是刚被拒的第 201 条？）：\n  现在 = %s\n  原本 = %s", names, before)
	}

	// ☆ 那一路同样拒绝，且报的是同一句。
	h.v.collectHistoryFavorite(db.HistoryEntry{Statement: "SELECT 201", ConnectionID: "HIS 主库"})
	if got := h.v.status; got != "收藏最多 200 条，请先删除不用的" {
		t.Fatalf("满档时 ☆ 的答复 = %q", got)
	}
	if names := favoriteNamesOf(h.v.favorites); names != before {
		t.Fatalf("☆ 在满档时把列表换了人: %s", names)
	}
	if names := favoriteNamesOf(mustReloadFavorites(t)); names != before {
		t.Fatalf("满档时落盘的列表被改写: %s", names)
	}
}

// TestFavoriteTabTitleAvoidsTakenTitles 是页签标题的去重：页签上可能已经开过同名的
// 那一条，也可能有一个手工建的同名页签。
func TestFavoriteTabTitleAvoidsTakenTitles(t *testing.T) {
	v := NewView()
	v.addPage()
	v.pages[0].Title = "住院明细"
	if got := v.favoriteTabTitle("住院明细"); got != "住院明细 (2)" {
		t.Fatalf("同名页签在场时 = %q", got)
	}
	if got := v.favoriteTabTitle("别的内容"); got != "别的内容" {
		t.Fatalf("不冲突时改了名字: %q", got)
	}
	v.addPage()
	// addPage 是**前插**（`newPage` 把新页摆放进 pages[0]），所以这里改 0 号才留得住
	// 上一段那条「住院明细」；写 1 号等于把它替换掉，两档冲突就退化成只剩一档。
	v.pages[0].Title = "住院明细 (2)"
	if got := v.favoriteTabTitle("住院明细"); got != "住院明细 (3)" {
		t.Fatalf("两档都被占时 = %q", got)
	}
}
