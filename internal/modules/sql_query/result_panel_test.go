package sql_query

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// resultPanelHarness 用真实 input.Router 逐帧驱动整个 SQL 查询模块。
// 结果框的「隐藏 / 收起」改的是纵向分区，读字段值证明不了屏幕上真没了，
// 只能拿指针命中当证据——所以这里所有断言都建立在「某个坐标点得到/点不到」上。
type resultPanelHarness struct {
	t     *testing.T
	v     *View
	page  *QueryPage
	r     input.Router
	gtx   gio.Context
	frame func()
}

const (
	resultWinW = 1180
	resultWinH = 760
)

func newResultPanelHarness(t *testing.T) *resultPanelHarness {
	t.Helper()
	return newQueryHarness(t, 1)
}

// newQueryHarness 逐帧驱动整个模块，pages 是起手页签数（0 = 进入模块后的空态）。
func newQueryHarness(t *testing.T, pages int) *resultPanelHarness {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := NewView()
	for i := 0; i < pages; i++ {
		v.addPage()
	}
	h := &resultPanelHarness{t: t, v: v, page: v.currentPage(), gtx: gio.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{},
	}}
	h.gtx.Source = h.r.Source()
	th := theme.New()
	h.frame = func() {
		h.gtx.Reset()
		h.gtx.Constraints = gio.Exact(image.Pt(resultWinW, resultWinH))
		v.Layout(h.gtx, th)
		h.r.Frame(h.gtx.Ops)
	}
	// 两帧：第一帧让 newPage 挂起的 pendingEditorFocus 落地，第二帧进稳定态。
	h.frame()
	h.frame()
	t.Cleanup(h.settleOpenRuns)
	return h
}

// settleOpenRuns 在收尾处掐掉本用例里还在跑的执行，并等它们把历史那一行落完。
//
// 为什么这一句非做不可：一次执行的那一行账写在**执行协程**里，而这一族用例的前提
// 常常就是"回来时用例已经结束了"——`TestPlanButtonStaysClickableWhileQueryRuns` 点完
// 执行立刻断状态栏就返回，两秒后拨号失败才落下那一行。用例一结束 `t.Setenv` 把
// APPDATA 换成**下一条**用例的临时目录 ⇒ 迟到的那一行落进别人的账本，把后面按条数
// 断言的用例读成 2 条（实测：`-run 'TestPlanButtonStays…|TestHistoryDialogEscapeAndClear$'`
// 这一对稳定撞）。与 §6.20.19「端口计数不可归因」是同一个形状。
//
// 等的是取消而不是 8 秒超时：黑洞端口上取消几百毫秒内到账（见 settleQuiet 那句实测）。
// 收尾里只许 Errorf——`t.Fatalf` 在用例结束之后调用会伪装成 panic。
func (h *resultPanelHarness) settleOpenRuns() {
	for _, page := range h.v.pages {
		if page.Running && page.Cancel != nil {
			page.Cancel()
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		running := false
		for _, page := range h.v.pages {
			if page.Running {
				running = true
			}
		}
		if !running {
			return
		}
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	h.t.Error("收尾 5 秒内没等完在跑的执行：迟到的那一行历史会落进下一条用例的账本")
}

// runQuery 走一遍「查询完成」真正留下的痕迹：结果集 + 页内状态。
func (h *resultPanelHarness) runQuery() {
	h.t.Helper()
	h.v.applyResult(h.page, ResultSet{
		Columns: []ResultColumn{{Name: "ID"}, {Name: "NAME"}},
		Rows:    [][]string{{"1", "a"}, {"2", "b"}},
	})
	h.page.Status = "查询成功: 2 行，2 列，耗时 12 ms"
	h.page.Duration = 0
	h.frame()
	h.frame()
}

func TestResultNextSwitchesDisplayedResultSet(t *testing.T) {
	h := newResultPanelHarness(t)
	h.v.applyResults(h.page, []ResultSet{
		{
			Columns: []ResultColumn{{Name: "first"}},
			Rows:    [][]string{{"1"}},
		},
		{
			Columns: []ResultColumn{{Name: "second"}},
			Rows:    [][]string{{"2"}, {"3"}},
		},
	})
	h.page.Status = "查询成功: 2 个结果集"
	h.frame()
	h.frame()

	if len(h.page.ResultSets) != 2 || h.page.ActiveResultSet != 0 {
		t.Fatalf("初始结果集状态 = (%d, %d), want (2, 0)", len(h.page.ResultSets), h.page.ActiveResultSet)
	}
	if got := h.page.Grid.Rows[0].Cells[1]; got != "1" {
		t.Fatalf("默认显示结果集 = %q, want 1", got)
	}

	point, ok := h.sweep(h.v.ResultNext.Clicked())
	if !ok {
		t.Fatal("结果集切换按钮没有可命中的坐标")
	}
	h.clickAt(point)

	if h.page.ActiveResultSet != 1 {
		t.Fatalf("点击后活动结果集 = %d, want 1", h.page.ActiveResultSet)
	}
	if got := h.page.Grid.Rows[0].Cells[1]; got != "2" {
		t.Fatalf("点击后显示结果集 = %q, want 2", got)
	}
	h.frame()
	if got := h.v.ResultTab.Label; got != "结果集 2/2 (2 行)" {
		t.Fatalf("切换后的页签标题 = %q", got)
	}
}

// resetPage 把这一页退回刚新建的样子。
func (h *resultPanelHarness) resetPage() {
	h.t.Helper()
	h.page.Status = ""
	h.v.applyResult(h.page, ResultSet{})
	h.frame()
	h.frame()
}

func (h *resultPanelHarness) hover(click *widget.Clickable, p f32.Point) bool {
	h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
	h.frame()
	return click.Hovered()
}

// reveal 从窗口右下角往左上扫，扫到目标控件的命中点就停。
// 坐标写死进断言会随布局改动全盘失效（本包补全浮层的闸门同一教训）。
// 注意别用 Hovered() 判「控件不在了」：控件不再被布局时它最后一次的电平会留着，
// 只有真实按下/松开才会暴露「这块命中区已经不存在」。
func (h *resultPanelHarness) reveal(click *widget.Clickable) (f32.Point, bool) {
	h.t.Helper()
	for y := float32(resultWinH - 6); y >= 160; y -= 6 {
		for x := float32(resultWinW - 4); x >= 880; x -= 8 {
			if p := f32.Pt(x, y); h.hover(click, p) {
				return p, true
			}
		}
	}
	return f32.Point{}, false
}

// revealAtX 沿已知 x 做一维纵向扫描。结果框条带是满宽的、按钮组右对齐，
// 收起/展开只把条带整体上下搬，横向坐标可以复用。
func (h *resultPanelHarness) revealAtX(click *widget.Clickable, x float32) (f32.Point, bool) {
	h.t.Helper()
	for y := float32(resultWinH - 6); y >= 160; y -= 6 {
		p := f32.Point{X: x, Y: y}
		if h.hover(click, p) {
			return p, true
		}
	}
	return f32.Point{}, false
}

// sweep 在整扇窗口里扫一个命中点，扫到就停。
//
// reveal / revealAtX 都只盯右半边（导出与收起排在那儿），而结果集导航排在条带**左端**，
// 且左端起点会随对象浏览器宽度、页签文案长度、结果集份数（下拉只在 ≥2 份时出现）
// 一起移动——把 x 上限写死成某个数，下一批布局改动就会让闸门「扫不到」而不是「坏了」。
func (h *resultPanelHarness) sweep(click *widget.Clickable) (f32.Point, bool) {
	h.t.Helper()
	for y := float32(resultWinH - 6); y >= 160; y -= 6 {
		for x := float32(8); x <= float32(resultWinW)-6; x += 6 {
			if p := f32.Pt(x, y); h.hover(click, p) {
				return p, true
			}
		}
	}
	return f32.Point{}, false
}

// clickAt 按「Move→帧、Press→帧、Release→帧」重放一次真实鼠标点击。
// 压在同一帧里会绕过 Clickable 的跨帧时序，测不出「按下时界面已经变了」这类缺陷。
func (h *resultPanelHarness) clickAt(p f32.Point) {
	h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Press, Position: p, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: p, Source: pointer.Mouse})
	h.frame()
	h.frame()
}

// setRatio 直接拨编辑器/结果框的占比并落帧。拖动类断言每轮都从同一个已知比例起手，
// 免得某次拖动撞上 520dp 上限后，后续「值没变」其实是「不能再变」。
func (h *resultPanelHarness) setRatio(ratio float32) {
	h.t.Helper()
	h.v.splitterValue = ratio
	h.frame()
	h.frame()
	if got := h.v.splitterValue; got < ratio-0.01 || got > ratio+0.01 {
		h.t.Fatalf("比例 %v 在当前窗口高度下放不下，落点 %v", ratio, got)
	}
}

// dragDown 从 p 起手向下拖 dist 像素后松手。
func (h *resultPanelHarness) dragDown(p f32.Point, dist float32) {
	h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Press, Position: p, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	h.frame()
	for i := 1; i <= 4; i++ {
		at := f32.Pt(p.X, p.Y+dist*float32(i)/4)
		h.r.Queue(pointer.Event{Kind: pointer.Move, Position: at, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
		h.frame()
	}
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: f32.Pt(p.X, p.Y+dist), Source: pointer.Mouse})
	h.frame()
}

// TestResultPanelHiddenUntilQuery 新建查询页不给结果框，跑完查询才出现。
// 断言用「同一个坐标点得到/点不到导出按钮」，而不是读字段：字段为假但界面上还
// 画着一条空结果框，正是要防的那种错。
func TestResultPanelHiddenUntilQuery(t *testing.T) {
	h := newResultPanelHarness(t)
	v, page := h.v, h.page

	exportClicks := 0
	v.ExportResult.OnClick = func() { exportClicks++ }

	if page.resultActivated() {
		t.Fatal("新建页的 resultActivated 已经为真，后面的断言没有意义")
	}
	h.runQuery()
	where, ok := h.reveal(v.ExportResult.Clicked())
	if !ok {
		t.Fatal("查询完成后界面上找不到导出按钮，结果框没有回来")
	}
	h.clickAt(where)
	if exportClicks != 1 {
		t.Fatalf("导出按钮点不到: 命中点=%v clicks=%d", where, exportClicks)
	}

	// 退回新建态：同一个点必须落空，说明结果框真的从屏幕上消失了。
	h.resetPage()
	h.clickAt(where)
	if exportClicks != 1 {
		t.Fatalf("新建页仍在原位置画着结果框: 命中点=%v clicks=%d, want 1", where, exportClicks)
	}
	if page.resultActivated() {
		t.Fatal("清空页内状态后 resultActivated 仍为真")
	}
}

// TestResultPanelCollapseToggleKeepsExpandReachable 收起按钮挨着导出，点一下折掉
// 表格（条带整体下移、编辑器拿到全部空间），再点一下恢复原比例。
// 条带必须始终留在屏幕上：整块藏起来就没有再展开的入口了。
func TestResultPanelCollapseToggleKeepsExpandReachable(t *testing.T) {
	h := newResultPanelHarness(t)
	v := h.v

	h.runQuery()
	toggle, ok := h.reveal(v.resultCollapse.Clicked())
	if !ok {
		t.Fatal("结果框里找不到收起按钮")
	}
	// 收起按钮排在导出按钮右边。
	export, ok := h.reveal(v.ExportResult.Clicked())
	if !ok {
		t.Fatal("结果框里找不到导出按钮")
	}
	if toggle.X <= export.X {
		t.Fatalf("收起按钮不在导出右边: toggle.x=%v export.x=%v", toggle.X, export.X)
	}
	if icon := v.resultCollapse.Icon; icon != icons.IconChevronDown {
		t.Fatalf("展开态的按钮图标 = %q, want %q", icon, icons.IconChevronDown)
	}

	before := v.splitterValue
	h.clickAt(toggle)
	if !v.resultCollapsed {
		t.Fatal("点击收起按钮没有收起结果框")
	}
	if v.resultCollapse.Icon != icons.IconChevronUp {
		t.Fatalf("收起态的按钮图标 = %q, want %q", v.resultCollapse.Icon, icons.IconChevronUp)
	}
	expanded, ok := h.revealAtX(v.resultCollapse.Clicked(), toggle.X)
	if !ok {
		t.Fatal("收起后条带连同展开按钮一起消失了，用户再也展不开")
	}
	if expanded.Y <= toggle.Y {
		t.Fatalf("收起后条带没有下移（表格没被折掉）: 收起前 y=%v 收起后 y=%v", toggle.Y, expanded.Y)
	}
	if v.splitterValue != before {
		t.Fatalf("收起态改动了拖动比例，展开后回不到原状: %v -> %v", before, v.splitterValue)
	}

	h.clickAt(expanded)
	if v.resultCollapsed {
		t.Fatal("点击展开按钮没有展开结果框")
	}
	restored, ok := h.revealAtX(v.resultCollapse.Clicked(), toggle.X)
	if !ok {
		t.Fatal("展开后找不到收起按钮")
	}
	if dy := restored.Y - toggle.Y; dy > 6 || dy < -6 {
		t.Fatalf("展开后条带没回到原位: 原 y=%v 现 y=%v", toggle.Y, restored.Y)
	}
}

// TestSplitterDeadWhenResultPanelHidden 结果框不在屏幕上时，那条可拖的分隔带也必须
// 一起消失——留着它等于在编辑器中间横一条拖不出任何东西的带子，看着像界面坏了。
func TestSplitterDeadWhenResultPanelHidden(t *testing.T) {
	h := newResultPanelHarness(t)
	v := h.v

	h.runQuery()
	// 先把比例拨到 0.5 再量条带：标定循环里每次拖动都会把比例拨回 0.5，
	// 量到的命中点必须对应同一个比例，否则 dy 一路都在偏移。
	h.setRatio(0.5)
	band, ok := h.reveal(v.ExportResult.Clicked())
	if !ok {
		t.Fatal("结果框没画出来，量不到分隔带位置")
	}
	// 分隔带紧贴条带上沿（条带 32dp，按钮 28dp 居中，所以命中窗落在条带上沿附近）。
	// 每次拖动前都把比例拨回 0.5：编辑器高度上限是 520dp，一旦某次拖动把它顶到
	// 上限，之后再怎么拖都不再改变 splitterValue，负对照就会假绿。
	live := false
	for dy := float32(-6); dy >= -36; dy -= 6 {
		h.setRatio(0.5)
		h.dragDown(f32.Pt(band.X, band.Y+dy), 60)
		if v.splitterValue > 0.5 {
			live = true
			break
		}
	}
	if !live {
		t.Fatal("展开态下也拖不动分隔带，命中点没找对，后面的负对照不成立")
	}
	// 标定那一下把比例拖走了、条带也跟着下移：拨回 0.5 重量位置，否则负对照扫的
	// 是编辑器区域，无论结果框在不在都拖不动，等于什么都没测。
	h.setRatio(0.5)
	band, ok = h.reveal(v.ExportResult.Clicked())
	if !ok {
		t.Fatal("标定后找不到结果框条带")
	}

	h.resetPage()
	// 新建页里整块区域都归编辑器：贴着条带上沿的那一带不能再响应拖动。
	for dy := float32(-6); dy >= -36; dy -= 6 {
		h.setRatio(0.5)
		h.dragDown(f32.Pt(band.X, band.Y+dy), 60)
		if got := v.splitterValue; got != 0.5 {
			t.Fatalf("结果框隐藏后仍有可拖的分隔带: y=%v splitter 0.5 -> %v", band.Y+dy, got)
		}
	}
}
