package sql_query

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/widget"

	"db_ops_studio/internal/config"
)

// 本文件是 §6.20 第一批①「执行状态按页签存」的闸门族。
//
// 钉住的缺陷：执行状态原先长在 View 上，是一份共享槽（queryRunning / queryCancel /
// queryPage / queryEpoch）。于是第二个页签点「执行」被函数开头那句
// `if v.queryRunning { return }` **静默吞掉**——不报错、不提示、什么都不做；
// 而工具栏那颗「停止」读的是同一个共享槽，所以它永远看着可点，按下停的是别的页签。
//
// 「还在跑」这一状态由黑洞监听造出来（见 blackholePort）：不猜凭据、不碰真库，
// 跑的仍是真驱动与真 executeQuery，只是那条连接永远连不完。

// blackholePort 返回一个「接得上、答不了」的本地端口：只 Listen 从不 Accept，
// TCP 握手由内核 backlog 完成，驱动的预登录包发出去就没有回音。
func blackholePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("起本地黑洞监听失败: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	_, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("解析监听地址: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("端口号 %q: %v", portStr, err)
	}
	return port
}

// newRunningHarness 起两页签的模块，两页各绑一段可执行 SQL，资产指向黑洞端口。
// 回报的 pages 是 v.pages 的**副本**：closePage 用 `append(v.pages[:i], v.pages[i+1:]...)`
// 原地前移，直接把 v.pages 交出去的话，调用方手里的 pages[0] 会在关页签之后悄悄指向
// 另一个页签（实测过：两条执行的 Duration 一模一样，因为读的是同一个结构体）。
//
// 方言选 MySQL 不是随手挑的：黑洞连接要能被 ctx 掐断，「点停止真的停了这一页」才测得出来。
// 实测（同一夹具、同一端口，取消后多久结束）：
//
//	mysql      ~10ms 结束，回投「查询失败: context canceled」
//	mssql      5s 仍在跑（go-mssqldb 的预登录拨号不响应 ctx）
//	postgresql 5s 仍在跑（lib/pq 同样卡在那次读）
//
// 用 MSSQL 的话，「停止」这一族的断言只能靠 sleep 蒙，回投路径更是根本不执行——
// 那种恒绿闸门留不住。
func newRunningHarness(t *testing.T) (*resultPanelHarness, []*QueryPage) {
	t.Helper()
	config.SetProfiles([]config.ConnectionProfile{{
		Name:     "闸门库",
		Type:     config.ProfileMySQL,
		Host:     "127.0.0.1",
		Port:     blackholePort(t),
		User:     "root",
		Password: "blackhole-not-a-secret",
		Database: "gate",
	}})
	t.Cleanup(func() { config.SetProfiles(nil) })

	h := newQueryHarness(t, 0)
	h.v.addPage()
	h.v.addPage()
	for i, p := range h.v.pages {
		p.Connection = "闸门库"
		p.Database = "gate"
		p.Editor.SetText("SELECT " + strconv.Itoa(i+1) + ";")
	}
	// syncProfiles 在排版里跑，资产列表要落一帧才认得「闸门库」；不 frame 就变成
	// 「请先在设置中维护数据库资产」，那条早退会让下面每条断言都空转。
	h.frame()
	h.frame()
	h.page = h.v.currentPage()
	return h, append([]*QueryPage(nil), h.v.pages...)
}

// revealIn 在给定矩形内扫目标命中区。现有的 reveal 只扫结果框那一带（右下），
// 用它扫工具栏会永远扫不到——扫不到就 t.Fatal，不许把「没找到」当成通过。
func (h *resultPanelHarness) revealIn(click *widget.Clickable, x0, y0, x1, y1 float32) (f32.Point, bool) {
	h.t.Helper()
	for y := y0; y <= y1; y += 3 {
		for x := x0; x <= x1; x += 3 {
			if p := f32.Pt(x, y); h.hover(click, p) {
				return p, true
			}
		}
	}
	return f32.Point{}, false
}

// settle 反复落帧直到条件成立（后台执行的结果只经 enqueueLoadResult 回投，
// 不落帧就永远读不到），返回最终是否成立。
func (h *resultPanelHarness) settle(want func() bool) bool {
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		h.frame()
		if want() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return want()
}

// executePoint 找出工具栏那颗「执行」的真实命中点。
func executePoint(t *testing.T, h *resultPanelHarness) f32.Point {
	t.Helper()
	pt, ok := h.revealIn(h.v.Execute.Clicked(), 8, 40, 320, 260)
	if !ok {
		t.Fatal("工具栏上扫不到「执行」的命中点")
	}
	return pt
}

// TestSecondTabQueryRunsWhileFirstIsRunning 是这一族的主闸门：两个页签并行执行。
//
// 负对照（在源码上实跑过，结果见 DEVELOPMENT.md 第十一节）：把守卫从 `if page.Running`
// 改回全模块一份的 `if v.anyQueryRunning()`，第二次点击就被早退吞掉，这条当场红：
//
//	第二个页签的执行被静默丢弃：pages[0].Running=false
//
// 同一族另外几条的负对照分别是：撤掉代际守卫（M2）红 TestCloseRunningTab、
// cancelQuery 退回「找第一条有 cancel 的执行」（M3）红 TestStopCancelsOnlyCurrentTab、
// 「停止」按钮退回读全模块状态（M4）红 TestStopButtonReflectsCurrentTab、
// 撤掉页签 ID 的单调剂数（M5）红掉这一族 7 条里的 6 条。
func TestSecondTabQueryRunsWhileFirstIsRunning(t *testing.T) {
	h, pages := newRunningHarness(t)
	v := h.v
	if len(pages) != 2 {
		t.Fatalf("夹具页签数 = %d, want 2", len(pages))
	}

	v.switchPage(pages[1].ID)
	h.frame()
	exec := executePoint(t, h)
	h.clickAt(exec)
	if !pages[1].Running {
		t.Fatalf("点「执行」没让这一页进入执行中，status=%q", v.status)
	}
	if pages[1].Epoch == 0 {
		t.Fatal("这一页的执行代际没推进")
	}

	v.switchPage(pages[0].ID)
	h.frame()
	h.clickAt(exec)
	if !pages[0].Running {
		t.Fatalf("第二个页签的执行被静默丢弃：pages[0].Running=false v.status=%q", v.status)
	}
	if got := v.runningPageCount(); got != 2 {
		t.Fatalf("并行执行数 = %d, want 2", got)
	}
	// 每页各说各的：状态写在页签上，不是只写在全局那一句里。
	for i, p := range pages {
		if p.Status != "查询执行中..." {
			t.Errorf("第 %d 页的页内状态 = %q, want 查询执行中...", i, p.Status)
		}
	}
	// 黑洞连接不会自己结束：跑不完就到此为止，收尾交给 t.Cleanup 关监听。
}

// TestSameTabSecondExecuteSaysWhy 守「守卫不再静默」：同一个页签连点两次，
// 第二条不许发出去，但必须留下一句话告诉用户为什么没动。
func TestSameTabSecondExecuteSaysWhy(t *testing.T) {
	h, pages := newRunningHarness(t)
	v := h.v
	v.switchPage(pages[1].ID)
	h.frame()
	exec := executePoint(t, h)

	h.clickAt(exec)
	epoch := pages[1].Epoch
	if !pages[1].Running {
		t.Fatal("第一次执行就没起来，第二次的守卫断言成了空断言")
	}
	v.setStatus("")
	h.clickAt(exec)
	if pages[1].Epoch != epoch {
		t.Fatalf("同页重复执行又发了一条（epoch %d -> %d）", epoch, pages[1].Epoch)
	}
	if !strings.Contains(v.status, "还在执行中") {
		t.Fatalf("同页重复执行没有给出说明：v.status=%q", v.status)
	}
	// 那句话必须同时给出路（切页签并行 / 点停止），否则用户只知道「没反应」。
	if !strings.Contains(v.status, "停止") {
		t.Fatalf("说明里没给出路：v.status=%q", v.status)
	}
}

// TestStopButtonReflectsCurrentTab 钉住那颗按钮的可用性判据：
// 「停的是眼前这一页」，而不是「模块里有任何一页在跑」。
func TestStopButtonReflectsCurrentTab(t *testing.T) {
	h, pages := newRunningHarness(t)
	v := h.v
	exec := executePoint(t, h)

	// ① 没有执行：停用。
	v.switchPage(pages[0].ID)
	h.frame()
	if !v.CancelQuery.Disabled {
		t.Fatal("空闲时「停止」可点")
	}

	// ② 这一页在跑：可用。
	h.clickAt(exec)
	h.frame()
	if v.CancelQuery.Disabled {
		t.Fatal("本页执行中「停止」却是灰的")
	}

	// ③ 在跑的不是眼前这一页：停用。旧实现读共享槽，于是这一档看着可点、
	// 按下停的是别的页签——那才是「点了停的是别人」。
	v.switchPage(pages[1].ID)
	h.frame()
	if !pages[0].Running {
		t.Fatal("前置条件坏了：pages[0] 的执行已经结束")
	}
	if !v.CancelQuery.Disabled {
		t.Fatal("本页没在跑时「停止」仍可点，按下就会停到别的页签")
	}
	// 停用态扫不到命中区（material/gio 的既有效果，仓库里已记过这条坑），
	// 所以这里直接走那颗按钮的回调：证明的是 cancelQuery 自己不会停到别人。
	v.cancelQuery()
	time.Sleep(200 * time.Millisecond)
	h.frame()
	if !pages[0].Running {
		t.Fatal("在没有执行的页签上点「停止」，把别的页签的查询停了")
	}

	// ④ 切回真正在跑的那一页：又可用了（停用不是「一次性的」）。
	v.switchPage(pages[0].ID)
	h.frame()
	if v.CancelQuery.Disabled {
		t.Fatal("切回在跑的那一页后「停止」仍停用")
	}
}

// cancelPoint 找出工具栏「停止」的命中点。
func cancelPoint(t *testing.T, h *resultPanelHarness) f32.Point {
	t.Helper()
	pt, ok := h.revealIn(h.v.CancelQuery.Clicked(), 8, 40, 360, 260)
	if !ok {
		t.Fatal("工具栏上扫不到「停止」的命中点")
	}
	return pt
}

// TestStopCancelsOnlyCurrentTab 是「点了停的是别人」这一半：两页并行时，
// 「停止」只准掐掉眼前这一页，另一页必须还在跑。
func TestStopCancelsOnlyCurrentTab(t *testing.T) {
	h, pages := newRunningHarness(t)
	v := h.v
	exec := executePoint(t, h)

	for _, p := range pages {
		v.switchPage(p.ID)
		h.frame()
		h.clickAt(exec)
	}
	if got := v.runningPageCount(); got != 2 {
		t.Fatalf("前置：并行数 = %d, want 2", got)
	}

	// 「本页没在跑时点停止不许停到别人」那一半由 TestStopButtonReflectsCurrentTab 守；
	// 这里两页都在跑，测的是「停对了那一页」与「没牵连另一页」。
	v.switchPage(pages[1].ID)
	h.frame()
	h.clickAt(cancelPoint(t, h))
	if !h.settle(func() bool { return !pages[1].Running && pages[1].Duration > 0 }) {
		t.Fatal("点「停止」之后眼前这一页的执行一直没结束")
	}
	if !strings.Contains(v.status, "查询失败") {
		t.Fatalf("取消后的反馈 = %q，应说明这条查询失败了", v.status)
	}
	if !pages[0].Running {
		t.Fatal("被取消的执行牵连到了另一页")
	}
	if got := v.runningPageCount(); got != 1 {
		t.Fatalf("只该停掉一页，并行数 = %d, want 1", got)
	}

	// 另一页还能自己停：取消不是「一次性的」，也不共享同一个 cancel。
	v.switchPage(pages[0].ID)
	h.frame()
	if v.CancelQuery.Disabled {
		t.Fatal("切回另一页后「停止」停用，那一页的执行没有自己的取消入口")
	}
	h.clickAt(cancelPoint(t, h))
	if !h.settle(func() bool { return !pages[0].Running }) {
		t.Fatal("第二页的「停止」没结束它自己的执行")
	}
	if got := v.runningPageCount(); got != 0 {
		t.Fatalf("两页都停后并行数 = %d, want 0", got)
	}
}

// TestCloseRunningTabDoesNotSpeakInStatusBar 守代际：关掉一个正在执行的页签，
// 它稍后回来的结果不许写进状态栏（更不许写进一个已被摘掉的页签）。
//
// 「不该写」这类断言最容易恒绿：回投压根没发生，它也是绿的。所以这里同区配一条
// 正对照——另一页不关闭、只点停止，它必须**真的**把 Duration 和失败状态写回去。
// 两条共用同一条回投路径，正对照亮了才说明「关闭那一页没亮」是代际守卫在起作用，
// 而不是黑洞的 cancel 根本不回来。
func TestCloseRunningTabDoesNotSpeakInStatusBar(t *testing.T) {
	h, pages := newRunningHarness(t)
	v := h.v
	exec := executePoint(t, h)

	// ① 关闭正在执行的那一页。
	v.switchPage(pages[0].ID)
	h.frame()
	h.clickAt(exec)
	if !pages[0].Running {
		t.Fatal("前置：这一页没在跑")
	}
	const beforeClose = "查询执行中..."
	pages[0].Status = beforeClose
	v.closePage(pages[0].ID)
	if pages[0].Running {
		t.Fatal("关闭页签没有把它标成不在跑")
	}
	if got := v.runningPageCount(); got != 0 {
		t.Fatalf("关闭后并行数 = %d, want 0", got)
	}

	// ② 正对照：另一页照跑，再用「停止」掐掉。它的回投必须写下 Duration 与失败原因。
	v.switchPage(pages[1].ID)
	h.frame()
	h.clickAt(exec)
	if !pages[1].Running {
		t.Fatal("正对照：第二页没跑起来")
	}
	h.clickAt(cancelPoint(t, h))
	if !h.settle(func() bool { return !pages[1].Running && pages[1].Duration > 0 }) {
		t.Fatal("正对照不亮：取消后的回投没写 Duration，说明这条路径根本没执行，下面的负对照没有意义")
	}
	if !strings.Contains(pages[1].Status, "查询失败") {
		t.Fatalf("正对照的页内状态 = %q，应含取消原因", pages[1].Status)
	}

	// ③ 负对照：第一页的回投比正对照早出发，此刻早已落帧，却什么都没写进去。
	if pages[0].Status != beforeClose {
		t.Fatalf("已关闭页签被迟到的回投改写: %q -> %q", beforeClose, pages[0].Status)
	}
	if pages[0].Duration != 0 {
		t.Fatalf("已关闭页签留下了迟到的耗时 %v", pages[0].Duration)
	}
	if pages[0].Cancel != nil {
		t.Fatal("已关闭页签还留着 cancel，下一次取消会打到这条死执行")
	}
	// 状态栏此刻说的是活着那一页的话。
	if v.status != pages[1].Status {
		t.Fatalf("状态栏 = %q，应与活着的第二页一致 (%q)", v.status, pages[1].Status)
	}
	for _, p := range v.pages {
		if p.ID == pages[0].ID {
			t.Fatalf("页签 %s 没被摘掉", p.ID)
		}
	}
}

// TestShutdownCancelsEveryRunningTab：搬家之后可以同时有多条执行，
// 退出时只停一份共享槽就会把另一条连进程一起带走。
func TestShutdownCancelsEveryRunningTab(t *testing.T) {
	h, pages := newRunningHarness(t)
	v := h.v
	exec := executePoint(t, h)
	for _, p := range pages {
		v.switchPage(p.ID)
		h.frame()
		h.clickAt(exec)
	}
	if got := v.runningPageCount(); got != 2 {
		t.Fatalf("前置：并行数 = %d, want 2", got)
	}

	if err := v.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	for i, p := range pages {
		if p.Running {
			t.Errorf("Shutdown 后第 %d 页仍在执行中", i)
		}
		if p.Cancel != nil {
			t.Errorf("Shutdown 后第 %d 页还留着 cancel", i)
		}
	}
	if got := v.StatusText(); !strings.HasPrefix(got, "就绪") {
		t.Fatalf("Shutdown 后状态栏 = %q，应回到就绪", got)
	}
}

// TestStatusTextCountsRunningTabs 钉住状态栏那句话说得准：几个在跑、是不是眼前这一页。
func TestStatusTextCountsRunningTabs(t *testing.T) {
	h, pages := newRunningHarness(t)
	v := h.v
	if got := v.StatusText(); !strings.HasPrefix(got, "就绪") {
		t.Fatalf("空闲状态栏 = %q", got)
	}
	exec := executePoint(t, h)

	v.switchPage(pages[1].ID)
	h.frame()
	h.clickAt(exec)
	if got := v.StatusText(); !strings.HasPrefix(got, "执行中…") {
		t.Fatalf("本页执行中 = %q", got)
	}

	v.switchPage(pages[0].ID)
	h.frame()
	if got := v.StatusText(); !strings.Contains(got, "另一页签执行中") {
		t.Fatalf("在跑的不是眼前这一页时 = %q", got)
	}

	h.clickAt(exec)
	if got := v.StatusText(); !strings.Contains(got, "2 个页签") {
		t.Fatalf("两页并行时 = %q", got)
	}
}
