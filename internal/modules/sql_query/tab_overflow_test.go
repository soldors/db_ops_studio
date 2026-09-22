package sql_query

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// TestTabOverflowClosesOnOutsidePress 「显示所有页签」浮层打开时，
// 点击浮层以外区域（如编辑器区）必须收起。
func TestTabOverflowClosesOnOutsidePress(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := newTestView()
	v.addPage()
	v.addPage()
	v.tabOverflowOpen = true

	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{},
	}
	th := theme.New()
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}

	frame() // 注册全区域按下监听

	pt := f32.Pt(700, 500) // 浮层以外的编辑器区域
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
		pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse},
	)
	frame()

	if v.tabOverflowOpen {
		t.Fatal("点击浮层外部后菜单未收起")
	}
}

// TestTabOverflowStaysOpenWhenNoPress 未发生按下时不自行收起。
func TestTabOverflowStaysOpenWhenNoPress(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := newTestView()
	v.addPage()
	v.tabOverflowOpen = true

	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{},
	}
	th := theme.New()
	for i := 0; i < 3; i++ {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}
	if !v.tabOverflowOpen {
		t.Fatal("无按下时菜单不应自行收起")
	}
}

// TestTabOverflowItemClickIsNotBlockedByDismissTarget 菜单项位于全屏关闭
// 监听之上时，点击第一项仍应切换页签，而不是只触发外部关闭。
func TestTabOverflowItemClickIsNotBlockedByDismissTarget(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := newTestView()
	v.addPage()
	v.addPage()
	// Page IDs are time-based in production and can collide on the coarse test
	// clock. Give this interaction test stable IDs so it only exercises input
	// routing and not page identity generation.
	for i, page := range v.pages {
		oldID := page.ID
		page.ID = fmt.Sprintf("test-page-%d", i)
		if chip := v.pageChips[oldID]; chip != nil {
			delete(v.pageChips, oldID)
			v.pageChips[page.ID] = chip
		}
	}
	v.tabOverflowOpen = true

	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{},
	}
	th := theme.New()
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}

	frame()
	// The overflow card hangs below the 36dp tab band, so its rows start at
	// y≈36 and each is ~27dp tall: the second row spans roughly 90..117 for
	// this viewport. The first row is the currently active page and would
	// correctly leave the active index unchanged.
	pt := f32.Pt(970, 100)
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
		pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse},
	)
	frame()

	if v.activePage != 2 {
		t.Fatalf("菜单项点击后 activePage = %d, want 2", v.activePage)
	}
	if v.tabOverflowOpen {
		t.Fatal("菜单项点击后仍保持打开")
	}
}

// tabOverflowHarness 逐帧驱动模块布局。真实鼠标的一次点击总是跨帧的：按下之后窗口
// 先重绘一帧，松开才到。上面三个用例把按下与松开塞进同一帧，恰好绕过了这条时序，
// 所以「点条目不切页签」这种只在跨帧时才暴露的缺陷必须另立夹具。
type tabOverflowHarness struct {
	t     *testing.T
	v     *View
	r     input.Router
	gtx   gio.Context
	frame func()
}

func newTabOverflowHarness(t *testing.T, pages int) *tabOverflowHarness {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := newTestView()
	for i := 1; i < pages; i++ {
		v.addPage()
	}
	// 页签 ID 按 time.Now().UnixNano 生成，测试时钟够粗时几页会撞成同一个 ID，
	// switchPage 只认第一个匹配，切换结果看着像偏了一格。这里换成确定性的 ID，
	// 用例只验输入路由，不验 ID 生成。
	for i, page := range v.pages {
		oldID := page.ID
		page.ID = fmt.Sprintf("harness-page-%d", i)
		if chip := v.pageChips[oldID]; chip != nil {
			delete(v.pageChips, oldID)
			v.pageChips[page.ID] = chip
		}
	}
	v.tabOverflowOpen = true

	h := &tabOverflowHarness{t: t, v: v, gtx: gio.Context{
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
	h.frame()
	return h
}

// revealRow 用 Move 事件扫出浮层第 row 行的可命中坐标。浮层右对齐挂在页签带下方，
// 具体落点随侧栏宽度与行高变化，硬编码坐标迟早被布局改动推翻。
func (h *tabOverflowHarness) revealRow(row int) f32.Point {
	h.t.Helper()
	for x := float32(950); x <= 1178; x += 6 {
		for y := float32(37); y <= 400; y += 3 {
			pt := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Position: pt, Source: pointer.Mouse})
			h.frame()
			if len(h.v.tabOverflowClicks) > row && h.v.tabOverflowClicks[row].Hovered() {
				return pt
			}
		}
	}
	h.t.Fatalf("浮层第 %d 行没有任何可命中的坐标", row)
	return f32.Point{}
}

// TestTabOverflowItemClickAcrossFramesSwitchesPage 按下浮层条目时不能把它关掉：
// 关掉之后条目命中区随浮层消失，松开落空，页签永远切不过去。
func TestTabOverflowItemClickAcrossFramesSwitchesPage(t *testing.T) {
	h := newTabOverflowHarness(t, 3)
	hit := h.revealRow(1)

	h.r.Queue(pointer.Event{
		Kind: pointer.Press, Position: hit, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary,
	})
	h.frame()
	if !h.v.tabOverflowOpen {
		t.Fatalf("按下条目当帧浮层就被收起，松开无处可落: hit=%v", hit)
	}

	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: hit, Source: pointer.Mouse})
	h.frame()
	if h.v.activePage != 1 {
		t.Fatalf("跨帧点击条目后 activePage = %d, want 1", h.v.activePage)
	}
	if h.v.tabOverflowOpen {
		t.Fatal("跨帧点击条目后浮层未收起")
	}
}

// TestTabOverflowItemHoverReportsRow 鼠标划过条目要让该行的 Clickable 报悬停——
// 条目底色就以它为准。
func TestTabOverflowItemHoverReportsRow(t *testing.T) {
	h := newTabOverflowHarness(t, 3)
	hit := h.revealRow(1)

	if !h.v.tabOverflowClicks[1].Hovered() {
		t.Fatalf("指针停在第 1 行上时该行未报悬停: hit=%v", hit)
	}
	if h.v.tabOverflowClicks[0].Hovered() {
		t.Fatal("悬停电平串行了：第 0 行也报悬停")
	}

	// 移到浮层以外的空白处，悬停必须落下，否则底色会钉在最后一行。
	h.r.Queue(pointer.Event{Kind: pointer.Move, Position: hit.Add(f32.Pt(0, 300)), Source: pointer.Mouse})
	h.frame()
	if h.v.tabOverflowClicks[1].Hovered() {
		t.Fatal("指针离开后第 1 行仍报悬停")
	}
}

// revealClose 从浮层右边缘往左扫，扫到第 row 行「×」的命中点。方向与 revealRow
// 相反（× 在行末），且要整行的 Clickable 同时报悬停才算数：× 的命中区嵌在整行里，
// 两者必然同时命中，只认 × 才排掉「扫到了行末的空隙」。
func (h *tabOverflowHarness) revealClose(row int) f32.Point {
	h.t.Helper()
	for y := float32(37); y <= 400; y += 3 {
		for x := float32(1178); x >= 950; x -= 4 {
			pt := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Position: pt, Source: pointer.Mouse})
			h.frame()
			if len(h.v.tabOverflowCloseClicks) > row && h.v.tabOverflowCloseClicks[row].Hovered() &&
				h.v.tabOverflowClicks[row].Hovered() {
				// 「贴右端」是这条闸门的重点：Flexed 的标题一旦按自然宽度回报，
				// 「×」就会被拽回文字后面，命中点跟着左移（见 3.9 的 Flex 回报不变量）。
				if x := pt.X; x < 1178-40 {
					h.t.Fatalf("第 %d 行的关闭按钮没贴着浮层右端: 最右命中点 x=%v", row, x)
				}
				return pt
			}
		}
	}
	h.t.Fatalf("浮层第 %d 行的关闭按钮没有任何可命中的坐标", row)
	return f32.Point{}
}

// clickCrossFrames 按真实时序重放一次点击：按下与松开之间隔一帧重绘。
func (h *tabOverflowHarness) clickCrossFrames(pt f32.Point) {
	h.r.Queue(pointer.Event{
		Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary,
	})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse})
	h.frame()
}

// TestTabOverflowCloseRemovesThatTabOnly 行末的「×」只关自己那一行：按下归 × 的
// 命中区，整行不会顺带切页签；关掉后浮层留着，便于连续清理标签。
func TestTabOverflowCloseRemovesThatTabOnly(t *testing.T) {
	h := newTabOverflowHarness(t, 3)
	v := h.v
	victim := v.pages[2].ID
	before := v.activePage
	hit := h.revealClose(2)

	h.clickCrossFrames(hit)

	if len(v.pages) != 2 {
		t.Fatalf("点 × 后剩余 %d 页, want 2", len(v.pages))
	}
	for i, page := range v.pages {
		if page.ID == victim {
			t.Fatalf("关掉的不是第 2 行，剩余第 %d 页仍是它", i)
		}
	}
	if v.activePage != before {
		t.Fatalf("点 × 顺带切了页签: activePage %d -> %d", before, v.activePage)
	}
	if !v.tabOverflowOpen {
		t.Fatal("关掉一个标签后浮层被收起，连续清理就得反复重开")
	}
	if _, ok := v.pageChips[victim]; ok {
		t.Fatal("页签已关闭但 pageChips 里还留着它的 chip")
	}
}

// TestTabOverflowCloseWithUnsavedSQLAsksConfirm 「×」必须走页签上那个「×」同一条
// askClosePage：编辑器里有内容时先弹确认，不能悄悄丢掉用户的 SQL。确认框要独占
// 屏幕，浮层当帧就得撤——它是延迟绘制的真命中区，压在弹窗上会跟「确认关闭」抢按下。
func TestTabOverflowCloseWithUnsavedSQLAsksConfirm(t *testing.T) {
	h := newTabOverflowHarness(t, 2)
	v := h.v
	victim := v.pages[1].ID
	v.pages[1].Editor.SetText("SELECT 1")
	hit := h.revealClose(1)

	h.clickCrossFrames(hit)

	if !v.confirmClose {
		t.Fatal("编辑器有内容时点 × 没有弹确认框")
	}
	if len(v.pages) != 2 {
		t.Fatalf("确认框还没应答页签就被关掉了: 剩余 %d 页", len(v.pages))
	}
	if v.pendingCloseID != victim {
		t.Fatalf("待确认的页签不对: %q, want %q", v.pendingCloseID, victim)
	}
	if v.tabOverflowOpen {
		t.Fatal("确认框弹出后浮层仍开着，两层会抢按下")
	}
}
