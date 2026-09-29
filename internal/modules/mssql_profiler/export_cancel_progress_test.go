package mssql_profiler

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/exportio"
	"db_ops_studio/internal/ui/icons"
)

// §6.27 本件给这一页装的是「取消导出」与逐行进度。这些闸门要钉的是七条口径里界面上那五条
// （①UI 线程定快照与路径、②每轮自己的 ctx、⑤那颗按钮是换上去的、⑥回执三档分类、⑦页脚读数
// 与自排唤醒），②③④ 三条约由 exportio 家与本包的写出闸门管。
//
// 接缝为什么是 `exportWriteOverride` 而不是「一颗已经取消的 ctx」：改动前这一页没有取消入口，
// 测试借 ctx 当失败注入件（见 export_landing_test.go 的旧注释）。现在取消是界面上的一条真路，
// 「导出失败」与「已取消导出」必须能分别从两个接缝走到，否则同一颗开关既当注入件又当被测对象，
// 谁坏了都读得出。要真的落盘那几档，override 只**延迟**，写仍交回生产函数 `exportWrite`。

// exportReceiptGate 是「协程进到写那一段了」的握手件：闸门等它关上门再动手（掐取消、改事件表），
// 这样每一步都发生在写真的在飞的时候，而不是靠 sleep 猜。
type exportReceiptGate struct {
	entered chan struct{}
	once    sync.Once
}

func newExportGate() *exportReceiptGate {
	return &exportReceiptGate{entered: make(chan struct{})}
}

func (g *exportReceiptGate) enter() { g.once.Do(func() { close(g.entered) }) }

// waitEntered 等那条协程真的进了写这一段；预算内没进到就是这一页没起协程（口径 ① 的反面）。
func (g *exportReceiptGate) waitEntered(t *testing.T) {
	t.Helper()
	select {
	case <-g.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("startExport 之后协程没进到写那一段——这一页还在同步导出？")
	}
}

// settleExport 反复排空回执直到那一轮落定。
//
// 这里直接调 `drainExportResults` 而不是排版：本文件要钉的是「回执 → 终态文案／按钮还原」那一段，
// 「Layout 每帧排空」由 TestMSSQLExportCancelButtonIsTheSameButton 钉（那条只走 frame，不碰这颗）。
func settleExport(t *testing.T, v *View) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		v.drainExportResults()
		if !v.exportRunning {
			return v.status
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("导出没在 3 秒内落定，状态栏 = %q", v.status)
	return ""
}

func progressFixture() *View {
	v := mssqlExportFixture()
	v.Events = []TraceEvent{
		{Seq: 1, Timestamp: time.Now(), EventClass: "sql_batch_completed", Status: "ok", DurationMS: 250.5, SPID: 54, Database: "HIS", Statement: "SELECT SLOW"},
		{Seq: 2, Timestamp: time.Now(), EventClass: "sql_batch_completed", Status: "ok", DurationMS: 3.25, SPID: 55, Database: "HIS", Statement: "SELECT FAST"},
	}
	return v
}

// 三档终态走同一处还原（口径 ⑥）：失败／已取消／晚到的取消仍算成功。
//
// 第三档不是凑数：分类那句 `err != nil && ctx.Err() != nil` 少了前半截，每一次「写完才掐」都会
// 报成「已取消导出」；少了后半截，取消会报成「导出失败: context canceled」。两半各管一格，
// 而这两格在真机上都会发生（磁盘满＋用户正好点了取消）。
func TestMSSQLExportReceiptClassifiesThreeWays(t *testing.T) {
	redirectAppData(t)
	sweepExportTemps(t)
	t.Cleanup(func() { sweepExportTemps(t) })

	for _, tc := range []struct {
		name    string
		cancels bool
		after   func(ctx context.Context) error
		want    string
	}{
		{
			name:    "写出交回错而 ctx 还活着 ⇒ 导出失败",
			cancels: false,
			after:   func(ctx context.Context) error { return errors.New("磁盘已满") },
			want:    "导出失败: 磁盘已满",
		},
		{
			name:    "掐了、写这一侧也停了 ⇒ 已取消导出",
			cancels: true,
			after: func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			},
			want: "已取消导出",
		},
		{
			name:    "掐晚了、这一份照样落完 ⇒ 已导出",
			cancels: true,
			after: func(ctx context.Context) error {
				<-ctx.Done()
				return nil
			},
			want: "已导出: ",
		},
	} {
		v := progressFixture()
		g := newExportGate()
		v.exportWriteOverride = func(ctx context.Context, path, ext string, events []TraceEvent, p exportio.ProgressFunc) error {
			g.enter()
			return tc.after(ctx)
		}
		v.startExport("json")
		// 忙时页脚与按钮：按下那一刻就该有读数，而不是等写完成。
		if got := v.Export.Label; got != "取消导出" {
			t.Fatalf("%s：忙时按钮标签 = %q，期望「取消导出」", tc.name, got)
		}
		if v.Export.Icon != icons.IconStop {
			t.Fatalf("%s：忙时按钮图标没换成 IconStop", tc.name)
		}
		if !strings.HasPrefix(v.status, "正在导出") {
			t.Fatalf("%s：按下那一刻状态栏 = %q，期望以「正在导出」开头", tc.name, v.status)
		}
		if !strings.Contains(v.status, "0/2 行") {
			t.Fatalf("%s：分母没取过滤后的事件数: %q", tc.name, v.status)
		}

		g.waitEntered(t)
		if tc.cancels {
			v.cancelExport()
		}
		status := settleExport(t, v)
		if !strings.HasPrefix(status, tc.want) {
			t.Fatalf("%s：终态 = %q，期望以 %q 开头", tc.name, status, tc.want)
		}
		if v.exportRunning {
			t.Fatalf("%s：落定后 exportRunning 仍为真", tc.name)
		}
		if v.exportCancel != nil {
			t.Fatalf("%s：落定后 UI 侧还留着把手 exportCancel（可以再掐向空气）", tc.name)
		}
		if v.Export.Label != "导出" || v.Export.Icon != icons.IconExport {
			t.Fatalf("%s：落定后按钮没换回「导出」（现在是 %q）", tc.name, v.Export.Label)
		}
	}
}

// 取消确实走到**真盘**那一侧（口径 ①②）：override 只等到掐掉，写的这一程还是生产函数。
//
// 判据落在目录上而不是文案上：把 startExport 递给写手的那颗 ctx 换成 context.Background()，
// 状态栏照样会报「已取消导出」（override 交回了 ctx.Err()），但那一轮取消拦不住落盘——
// 界面上「点了要停下」这一格就还是假的。所以这一条同时盯「没有新增文件」与「没有临时件」。
func TestMSSQLExportCancelStopsTheRealWriter(t *testing.T) {
	redirectAppData(t)
	sweepExportTemps(t)
	t.Cleanup(func() { sweepExportTemps(t) })

	before := exportArtifacts(t)
	v := progressFixture()
	g := newExportGate()
	v.exportWriteOverride = func(ctx context.Context, path, ext string, events []TraceEvent, p exportio.ProgressFunc) error {
		g.enter()
		<-ctx.Done()
		return exportWrite(ctx, path, ext, events, p)
	}
	v.startExport("json")
	g.waitEntered(t)
	v.cancelExport()
	if status := settleExport(t, v); status != "已取消导出" {
		t.Fatalf("取消档终态 = %q", status)
	}
	after := exportArtifacts(t)
	if len(after) != len(before) {
		t.Fatalf("取消之后目录里多了 %d 份（取消前 %d 份）——那一轮写没被掐住", len(after), len(before))
	}
	if left := tempArtifacts(t); len(left) != 0 {
		t.Fatalf("取消档留下临时件: %v", left)
	}
}

// 快照隔离（口径 ①）：按下那一刻过滤后的那一份才是导出的内容，之后界面上发生什么都不改它。
//
// 这一格里 UI 线程会做三件真会发生的事：先**就地**改一格（`Clear` 那颗是 `v.Events = v.Events[:0]`
// 再 append，写的就是同一块底层数组），再整片换掉底层数组（`drainPending` 满一万条那一档），
// 最后追加一条。只验后两档抓不到「没拷」这件事：Go 在调用点就把切片头拷给了参数，
// 之后换数组只影响 `v.Events` 这个名字、不影响那块数组——变异体「把 `v.Events` 直接递给写手」
// 因此能躲过（§6.27 变异 campaign 实测：那颗跑绿了）。就地改格子动的正是同一块内存，
// 没拷的那一份就会把改后的读到盘里。
func TestMSSQLExportLandsTheSnapshotNotTheLiveTable(t *testing.T) {
	redirectAppData(t)
	sweepExportTemps(t)
	t.Cleanup(func() { sweepExportTemps(t) })

	v := progressFixture()
	g := newExportGate()
	release := make(chan struct{})
	v.exportWriteOverride = func(ctx context.Context, path, ext string, events []TraceEvent, p exportio.ProgressFunc) error {
		g.enter()
		select {
		case <-release:
		case <-ctx.Done():
		}
		return exportWrite(ctx, path, ext, events, p)
	}
	v.startExport("json")
	g.waitEntered(t)
	// 一、就地改：写手若与界面共用同一块底层数组，这一格就渗进落盘的那一份。
	v.Events[0].Statement = "SELECT IN-PLACE"
	// 二、整片换成一条对不上的事件（换底层数组），三、再追加两条。
	v.Events = []TraceEvent{{Seq: 99, Timestamp: time.Now(), EventClass: "sql_batch_completed", Status: "ok", Statement: "SELECT MUTATED"}}
	v.Events = append(v.Events, TraceEvent{Seq: 100, Timestamp: time.Now(), EventClass: "sql_batch_completed", Status: "ok", Statement: "SELECT ALSO"})
	close(release)

	status := settleExport(t, v)
	if !strings.HasPrefix(status, "已导出: ") {
		t.Fatalf("快照档终态 = %q", status)
	}
	path := strings.TrimPrefix(status, "已导出: ")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读落盘的那份 %s: %v", path, err)
	}
	got := string(raw)
	for _, want := range []string{"SELECT SLOW", "SELECT FAST"} {
		if !strings.Contains(got, want) {
			t.Fatalf("落盘的那份里没有快照里的 %q:\n%s", want, got)
		}
	}
	for _, gone := range []string{"SELECT IN-PLACE", "SELECT MUTATED", "SELECT ALSO"} {
		if strings.Contains(got, gone) {
			t.Fatalf("落盘的那份读到了写入之后才出现在界面上的 %q——快照没 isolate:\n%s", gone, got)
		}
	}
}

// 分母与分子都取**过滤后**的那一份（口径 ①⑦）：勾上「>100ms」后一万条里只剩三条时，
// 进度要报 x/3，落盘的也该只有那三条。
func TestMSSQLExportProgressCountsFilteredSubset(t *testing.T) {
	redirectAppData(t)
	sweepExportTemps(t)
	t.Cleanup(func() { sweepExportTemps(t) })

	v := progressFixture()
	v.Slow.Selected = true
	v.startExport("json")
	if got := v.exportTotal.Load(); got != 1 {
		t.Fatalf("exportTotal = %d，期望过滤后 1 条（只有 >100ms 那一条）", got)
	}
	status := settleExport(t, v)
	if !strings.HasPrefix(status, "已导出: ") {
		t.Fatalf("终态 = %q", status)
	}
	if got := v.exportWritten.Load(); got != v.exportTotal.Load() {
		t.Fatalf("写完之后分子 = %d、分母 = %d，应相等（分子不动就是进度条停在那一刻）", got, v.exportTotal.Load())
	}
	raw, err := os.ReadFile(strings.TrimPrefix(status, "已导出: "))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "SELECT SLOW") || strings.Contains(string(raw), "SELECT FAST") {
		t.Fatalf("落盘的不是过滤后的那一子集:\n%s", raw)
	}
}

// 忙时那颗按钮点的就是取消（口径 ⑤），并且回执真的由排版排空——这两条只在真事件路由下暴露。
//
// 覆盖的两处接线：`OnClick` 的分支（从前忙时它还是 Toggle，等于第二次点开菜单）、
// `Layout` 里那句 `drainExportResults`（本文件其余几条直接排空，证不到这一句在不在）。
// 菜单那一行 → startExport 的接线由 export_menu_test.go 钉，这里不调那颗以免把两条判据搅在一处。
func TestMSSQLExportCancelButtonIsTheSameButton(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	v.Events = progressFixture().Events
	g := newExportGate()
	v.exportWriteOverride = func(ctx context.Context, path, ext string, events []TraceEvent, p exportio.ProgressFunc) error {
		g.enter()
		<-ctx.Done()
		return exportWrite(ctx, path, ext, events, p)
	}

	before := exportArtifacts(t)
	export := h.revealExport()
	h.openMenu(export)
	v.exportMenu.OnSelect(0) // 第 0 行＝JSON；这一行的接线另有闸门
	g.waitEntered(t)

	if v.Export.Label != "取消导出" {
		t.Fatalf("导出在飞时按钮标签 = %q，期望「取消导出」", v.Export.Label)
	}
	// 标签换了，命中区也换了（那颗按钮变宽），所以重新扫一次落点而不是沿用 export。
	cancelPoint := h.reveal("取消导出", h.v.Export.Clicked().Hovered)
	h.click(cancelPoint)
	// 落定只能靠排版：本条要钉的就是 Layout 每帧那句排空在不在，所以这里一次都不碰 drainExportResults。
	settleByFrames(t, h)
	if v.status != "已取消导出" {
		t.Fatalf("点完那颗按钮之后没落到「已取消导出」（当前 %q）——OnClick 的忙分支或排版里的排空断了一处", v.status)
	}
	if v.Export.Label != "导出" {
		t.Fatalf("取消之后按钮没换回「导出」（%q）", v.Export.Label)
	}
	if got := exportArtifacts(t); len(got) != len(before) {
		t.Fatalf("跨帧点取消却多写了 %d 份文件", len(got)-len(before))
	}
}

// settleByFrames 只排版、不直接排空：等谁的状态就得由谁来说——这一条钉的是「Layout 每帧排空回执」。
func settleByFrames(t *testing.T, h *toolbarHarness) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for h.v.exportRunning && time.Now().Before(deadline) {
		h.frame()
		time.Sleep(time.Millisecond)
	}
	if h.v.exportRunning {
		t.Fatal("点完之后那一轮始终没落定：Layout 里那句 drainExportResults 还在吗？")
	}
	h.frame()
}

// 一轮在飞时第二条来路起不动第二笔写（口径 ② 的另一半：一轮只有一只把手）。
//
// 界面正常走不到这一格（忙时那颗按钮已经换成「取消导出」），留着它是防另一条来路同时起两轮写
// ——两笔写会各自开一只临时件，后改名的那份把前一份盖掉。正因为界面上走不到，它必须有一条
// 直接调 `startExport` 两次的闸门；否则这道闸坏了也没人知道，而它坏掉的形状是「静默覆盖上一份」。
func TestMSSQLExportRefusesSecondStartWhileBusy(t *testing.T) {
	redirectAppData(t)
	sweepExportTemps(t)
	t.Cleanup(func() { sweepExportTemps(t) })

	v := progressFixture()
	g := newExportGate()
	var mu sync.Mutex
	started := 0
	v.exportWriteOverride = func(ctx context.Context, path, ext string, events []TraceEvent, p exportio.ProgressFunc) error {
		mu.Lock()
		started++
		mu.Unlock()
		g.enter()
		<-ctx.Done()
		return ctx.Err()
	}
	v.startExport("json")
	g.waitEntered(t)
	v.startExport("csv") // 第二条来路：必须被挡在门外，连路径都不该定
	v.startExport("trc")
	// 这道闸坏掉的形状是「另起一笔写」，而那笔写活在协程里——**没有正面事件可等**，所以判据
	// 只能是一段有界的稳定窗：窗外仍数到 1 才算挡住。§6.27 变异 campaign 实测过这一点——
	// 只数一次时「撤掉守卫」那颗变异体靠调度运气跑绿（Oracle 家绿的、MSSQL 家红的），
	// 数一次等于拿运气当证据。会起的正面档排在下面那条正对照里。
	stable := time.Now().Add(300 * time.Millisecond)
	for {
		mu.Lock()
		got := started
		mu.Unlock()
		if got != 1 {
			t.Fatalf("在飞时又起了 %d 笔写，期望 1（两轮并写会互相盖掉目标）", got)
		}
		if !time.Now().Before(stable) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	v.cancelExport()
	if status := settleExport(t, v); status != "已取消导出" {
		t.Fatalf("终态 = %q", status)
	}

	// 正对照：闸门会在落定之后放开——否则这条判据就等价于「这一页永远只导一次」。
	ran := false
	v.exportWriteOverride = func(ctx context.Context, path, ext string, events []TraceEvent, p exportio.ProgressFunc) error {
		ran = true
		return errors.New("second round")
	}
	v.startExport("csv")
	settleExport(t, v)
	if !ran {
		t.Fatal("落定之后再点导出起不了第二轮（那道闸把门焊死了）")
	}
}

// 退出把在飞的那一轮掐掉（口径 ②）。
//
// 判据不是「状态栏写了什么」——Shutdown 之后没人排版，那一行永远不会被读到。这里读的是协程
// 手里那颗 ctx 真的关了：留着它，进程退出那一段会一路写完、一路改名。
// 刻意**不等**那条协程（退出预算只有几秒），所以闸门自己等到 override 交回为止。
func TestMSSQLShutdownCancelsInFlightExport(t *testing.T) {
	redirectAppData(t)
	sweepExportTemps(t)
	t.Cleanup(func() { sweepExportTemps(t) })

	before := exportArtifacts(t)
	v := progressFixture()
	g := newExportGate()
	finished := make(chan error, 1)
	v.exportWriteOverride = func(ctx context.Context, path, ext string, events []TraceEvent, p exportio.ProgressFunc) error {
		g.enter()
		<-ctx.Done()
		err := exportWrite(ctx, path, ext, events, p)
		finished <- err
		return err
	}
	v.startExport("json")
	g.waitEntered(t)

	done := make(chan error, 1)
	go func() { done <- v.Shutdown(context.Background()) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Shutdown 交回错: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown 卡在在飞的导出上了（口径 ② 是掐掉，不是等它跑完）")
	}

	select {
	case err := <-finished:
		if err == nil {
			t.Fatal("Shutdown 之后那一轮写竟顺利落完——在飞的导出没被掐")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("协程没在 ctx 关掉之后收尾")
	}
	if got := exportArtifacts(t); len(got) != len(before) {
		t.Fatalf("退出档留下 %d 份额外文件", len(got)-len(before))
	}
	if v.exportCancel != nil {
		t.Fatal("Shutdown 之后 UI 侧还留着 exportCancel 这只把手")
	}
}

// 页脚读数与自排唤醒都排在 `if v.exportRunning` 这一格里（口径 ⑦）。
//
// 为什么这一条只能读源码：`op.InvalidateCmd` 吃的是窗口那侧的帧循环，离线没有排版循环可 wake
// （同一形状的先例见 sql_query/schema_search_throttle_test.go 末尾那段「覆盖面边界」）。
// 「真的会再醒一次、百分比真的在动」留 §10.3 实机那一条。这里钉的是它**在不在守卫里**：
// 挪到守卫外就是每帧自排唤醒（不忙也转），读块而不是数出现次数正是为了抓这一种。
func TestMSSQLExportProgressBlockIsGuarded(t *testing.T) {
	raw, err := os.ReadFile("view.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	if got := strings.Count(source, "v.drainExportResults()"); got != 1 {
		t.Fatalf("排版每帧排空回执的接线数 = %d，期望 1（Layout 里没有这一句，进度与终态都读不出来）", got)
	}
	block := guardedBlock(t, layoutBody(t, source), "if v.exportRunning {")
	for _, want := range []string{"exportio.ProgressText(", "op.InvalidateCmd{At:"} {
		if !strings.Contains(block, want) {
			t.Fatalf("读数那一格不含 %q——它是被挪出 `if v.exportRunning` 守卫了，还是整块删了？\n%s", want, block)
		}
	}
	// 唤醒必须带 At：裸 InvalidateCmd 会让这一页在忙时 100% 占满帧循环。
	if strings.Contains(block, "op.InvalidateCmd{}") {
		t.Fatalf("那一格里出现了裸 InvalidateCmd（每帧自醒）:\n%s", block)
	}
	// 自排唤醒的那一格只在这一页有（口径 ⑦ 只属于导出进行中）。
	if got := strings.Count(source, "op.InvalidateCmd{At: time.Now().Add(100 * time.Millisecond)}"); got != 1 {
		t.Fatalf("导出中的自排唤醒数 = %d，期望 1", got)
	}
}

// layoutBody 交出 `func (v *View) Layout(...)` 那一个函数的函数体。
//
// 为什么要先切片：`if v.exportRunning {` 在这一页出现两次（`OnClick` 里那一颗是「忙时就改成掐」，
// Layout 里这一颗是「忙就刷读数＋自排唤醒」），不切片的话 guardedBlock 抓到的是前面那一块。
// 结尾按**行首**的 `}` 收：gofmt 保证嵌套的花括号都带缩进，顶格那一个是函数自己的。
func layoutBody(t *testing.T, source string) string {
	t.Helper()
	i := strings.Index(source, "func (v *View) Layout(")
	if i < 0 {
		t.Fatal("源码里找不到 Layout 函数")
	}
	rest := source[i:]
	j := strings.Index(rest, "\n}\n")
	if j < 0 {
		t.Fatal("Layout 函数没有顶格收口")
	}
	return rest[:j+2]
}

// guardedBlock 交出 marker 那一颗 if 的整块（从 `{` 到与之配对的 `}`）。
//
// 只数配对的花括号、不解析语法：块里没有字符串或注释带花括号（写死在这条判据上，
// 块内容一改就要重看），换成别的块用之前先确认这一点。
func guardedBlock(t *testing.T, source, marker string) string {
	t.Helper()
	i := strings.Index(source, marker)
	if i < 0 {
		t.Fatalf("源码里找不到 %q", marker)
	}
	open := i + len(marker) - 1
	depth := 0
	for k := open; k < len(source); k++ {
		switch source[k] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return source[i : k+1]
			}
		}
	}
	t.Fatalf("%q 那一块没有闭合", marker)
	return ""
}

// 三格式都从这一页的 startExport 走得通（口径 ③ 的接线：progress 不是只挂在 JSON 上）。
// 走协程与真盘，落点由页脚那一句给回。
func TestMSSQLExportAllThreeFormatsThroughPage(t *testing.T) {
	redirectAppData(t)
	sweepExportTemps(t)
	t.Cleanup(func() { sweepExportTemps(t) })
	dir, err := config.EnsureAppDataDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{"json", "csv", "trc"} {
		v := progressFixture()
		v.startExport(ext)
		status := settleExport(t, v)
		if !strings.HasPrefix(status, "已导出: ") {
			t.Fatalf("%s 走页面这条路没落盘: %q", ext, status)
		}
		path := strings.TrimPrefix(status, "已导出: ")
		if filepath.Dir(path) != dir {
			t.Fatalf("%s 落在了 %s，期望导出目录 %s", ext, filepath.Dir(path), dir)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		if !strings.Contains(string(raw), "SELECT SLOW") {
			t.Fatalf("%s 落的那份没有事件正文（%d 字节）", ext, len(raw))
		}
		if got := v.exportWritten.Load(); got != 2 || v.exportTotal.Load() != 2 {
			t.Fatalf("%s 写完之后分子/分母 = %d/%d，期望 2/2", ext, got, v.exportTotal.Load())
		}
	}
}
