package components

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
)

// §6.11 的闸门：格级选中跟着键盘焦点走——焦点在网格就留着，焦点走了就抹掉。
// 夹具几何沿用 datagrid_hover_test.go（colMidX / rowMidY 与 cmd/themecheck 同算法）。

// clickCellFrames 手工铺开一次点击：Move / Press / Release 各占一帧，且**不**跑其后的空帧。
// 不能用 h.click——它末尾那两帧空转会把「点中那一帧」这个观测点吃掉，而「刚点中的格子
// 当场不被抹掉」正是这里要钉的东西。
func clickCellFrames(h *routerHarness, grid *DataGrid, layout func(gio.Context), view, col int) {
	p := f32.Point{X: colMidX(col), Y: rowMidY(view)}
	h.queue(pointer.Move, p, 0)
	h.frame(layout)
	h.queue(pointer.Press, p, pointer.ButtonPrimary)
	h.frame(layout)
	h.queue(pointer.Release, p, 0)
	h.frame(layout)
}

// parkPointer 把指针挪到所有格子之外：下面的用例在判「这一格回到静止档」时，指针必须
// 不在格子上，否则悬停档一样铺底，fill 就成了恒真的假信号。
func parkPointer(h *routerHarness, layout func(gio.Context)) {
	h.queue(pointer.Move, f32.Point{X: 400, Y: 220}, 0)
	h.frame(layout)
}

// selTier 报告这一格是否走在**选中档**上。不能只看 fill：指针还停在格子上时悬停档
// 同样铺底，用 fill 判「选中还在不在」等于恒真。选中与悬停两档底色不同（那条由
// TestCellPaintTiers 钉住），比色才能把两者分开。
func selTier(grid *DataGrid, data, view, col int) bool {
	wantBg, wantFg := OptionVisual(true, false)
	bg, fg, fill := grid.cellState(data, view, col)
	return fill && bg == wantBg && fg == wantFg
}

// claimFocusLayout 模拟「用户点了网格里别的控件（SQL 编辑器）」：widget.Editor 在点击
// 那帧就是这样把键盘焦点抢过去的。这里只要焦点真的换了主人，不必真造一个编辑器。
func claimFocusLayout(h *routerHarness, grid *DataGrid, tag *int) func(gio.Context) {
	return func(gtx gio.Context) {
		gtx.Execute(key.FocusCmd{Tag: tag})
		grid.Layout(gtx, h.th)
	}
}

func pressCtrlC(h *routerHarness, layout func(gio.Context)) {
	h.router.Queue(key.Event{Name: "C", State: key.Press, Modifiers: key.ModShortcut})
	h.frame(layout)
	h.router.Queue(key.Event{Name: "C", State: key.Release, Modifiers: key.ModShortcut})
	h.frame(layout)
}

// 点中一格：赋值当帧、以及焦点真正落进网格之后的下一帧，都必须在。
//
// 当帧那一段是「清除不能把刚点中的格子抹掉」的唯一证据。方案文档原本为此预留了一道
// 单帧闩（理由是 FocusCmd 排在帧末才处理），实测把它拆掉这段仍然是绿的：路由器对
// 同帧的 FocusCmd 走立即生效路径，Focused 在赋值那一帧末尾就已经是真——所以闩没留，
// 这条断言留着。
//
// 下一帧那一段同时是后面两条的前提：焦点信号要是假的（根本没落进网格），
// 「失焦清除」与「换格」两条就都成了恒绿的空话。
func TestCellSelectionSurvivesTheClickThatTookFocus(t *testing.T) {
	h := newRouterHarness(t)
	grid := hoverFixture()
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	h.frame(layout)

	clickCellFrames(h, grid, layout, 1, 1)
	if !selTier(grid, 1, 1, 1) {
		t.Fatal("点中一格，同一帧就把选中清掉了：focusLanded 那道闩没起作用")
	}
	h.frame(layout)
	if !selTier(grid, 1, 1, 1) {
		t.Fatal("下一帧选中就没了：键盘焦点根本没落到网格上，或者清除判据写反了")
	}
}

// 焦点走到别的控件 ⇒ 那一格回到静止档，且状态本身也被清（不是只藏颜色）。
// 负对照：去掉清除 ⇒ 这条红，正是报回的那个现象。
func TestCellSelectionClearsWhenFocusLeavesGrid(t *testing.T) {
	h := newRouterHarness(t)
	grid := hoverFixture()
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	h.frame(layout)
	clickCellFrames(h, grid, layout, 1, 1)
	h.frame(layout)
	if !selTier(grid, 1, 1, 1) {
		t.Fatal("前提不成立：焦点还没走，选中就已经消失了")
	}

	editor := 0
	h.frame(claimFocusLayout(h, grid, &editor))
	h.frame(layout)
	parkPointer(h, layout)

	if _, _, fill := grid.cellState(1, 1, 1); fill {
		t.Fatal("焦点已经离开网格，那一格还铺着底：用户会以为 Ctrl+C 还能复制")
	}
	if grid.selectedRow >= 0 || grid.selectedCol >= 0 || grid.selectedWholeRow {
		t.Fatalf("只清了画的一面，状态还在（row=%d col=%d whole=%t）",
			grid.selectedRow, grid.selectedCol, grid.selectedWholeRow)
	}
}

// 焦点一直在网格内换格子：旧格回静止档，新格进选中档。这条钉的是「清除不能顺手把
// 刚点的那格也清掉」，也是现有 TestDataGridSelectionOutranksHover 测不到的那一半——
// 它只测同格，测不出换格。
func TestSecondCellClickMovesSelectionWithinGrid(t *testing.T) {
	h := newRouterHarness(t)
	grid := hoverFixture()
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	h.frame(layout)
	clickCellFrames(h, grid, layout, 1, 1)
	h.frame(layout)

	clickCellFrames(h, grid, layout, 0, 2)
	if !selTier(grid, 0, 0, 2) {
		t.Fatal("点了第二格，它却没进选中档")
	}
	h.frame(layout)
	if _, _, fill := grid.cellState(1, 1, 1); fill {
		t.Fatal("焦点始终在网格内，旧格却还亮着：两格同时宣称被选中")
	}
	if !selTier(grid, 0, 0, 2) {
		t.Fatal("换格之后焦点仍在网格上，新格却被失焦清除抹掉了")
	}
}

// 焦点在网格上时，Ctrl+C 必须拿得到选中格的值——这是复制链路第一次有闸门。
// 注意：§6.11 表里第 4 行（「失焦清除后按 Ctrl+C 无值可复制」）**不是**本笔的负对照，
// 旧代码同样复制不出来（按键本来就路由不到网格），拿它当闸门会是一条恒绿的空话。
// 它只是「焦点是复制的前提」这条既有事实的验证，故只保留能翻转的那一半。
func TestCtrlCCopiesTheSelectedCellWhileGridHasFocus(t *testing.T) {
	h := newRouterHarness(t)
	grid := hoverFixture()
	var copied []string
	grid.OnCellCopy = func(value string) { copied = append(copied, value) }
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	h.frame(layout)
	clickCellFrames(h, grid, layout, 1, 1)
	h.frame(layout)

	pressCtrlC(h, layout)
	if len(copied) != 1 || copied[0] != "inventory" {
		t.Fatalf("焦点在网格、选中格在第 2 行 name 列，Ctrl+C 却给出 %q", copied)
	}
}
