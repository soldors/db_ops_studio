package components

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// 实机报回（2026-09-24）：SQL 跟踪的「导出」下拉展开后，把鼠标移出弹层、点界面别处
// 它不收起，鼠标划过条目只有一片中性灰；Ora 跟踪的「导出」点开根本没有下拉框。
// 两处各自手写过一份弹层，所以连坏法都不一样。夹具必须照真实形状搭：弹层住在工具栏
// Band 录进宏的内容里，换成裸 Flex 就复现不出「被带子裁掉」这一类缺陷
// （同一条口径见 select_box_dismiss_test.go 顶部）。

type actionMenuFixture struct {
	menu   *ActionMenu
	export *Button
	body   *Button
	layout func(gio.Context)
	// 以下坐标都是窗口像素，第一帧之后才有真实尺寸。
	exportCenter  func() f32.Point
	rowCenter     func(int) f32.Point
	cardPadTop    func() f32.Point // 卡片顶部 4dp 内衬，不落在任何行上
	blankBelow    func() f32.Point // 工具栏以下的空白：报回的那一条
	bodyCenter    func() f32.Point // 工具栏以下的不透明控件
	insideBandGap func() f32.Point // 带子里、弹层左边的空白（修复前后都收，对照组）
	cardPadBottom func() f32.Point // 卡片底部 4dp 内衬，不落在任何行上
	moveBodyUnder func()           // 把正文按钮挪到弹层底下（且与内衬同一格），测「弹层不透传」
	inPopup       func(f32.Point) bool
	inBody        func(f32.Point) bool
}

// bandWindow 是夹具的窗口宽：与 routerHarness 默认尺寸一致，弹层右对齐后
// 左边仍留出可点的空白。
const bandWindow = 600

func newActionMenuFixture(th *theme.Theme) actionMenuFixture {
	m := &ActionMenu{Items: []string{"JSON", "CSV", "TRC"}}
	export := NewButton("导出", "", ButtonTonal)
	export.OnClick = m.Toggle
	body := NewButton("正文动作", "", ButtonTonal)
	var exportSize, bodySize gio.Dimensions
	bodyLead, bodyTop := 0, 0

	layout := func(gtx gio.Context) {
		gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return Band(gtx, theme.ToolbarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					main := gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Flexed(1, gio.Spacer{}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							exportSize = export.Layout(gtx, th)
							return exportSize
						}),
					)
					if !m.Open() {
						return main
					}
					return gio.Stack{}.Layout(gtx,
						gio.Stacked(func(gtx gio.Context) gio.Dimensions { return main }),
						gio.Stacked(func(gtx gio.Context) gio.Dimensions { return m.Layout(gtx, th) }),
					)
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if bodyLead > 0 {
							return gio.Spacer{Width: unit.Dp(bodyLead)}.Layout(gtx)
						}
						return gio.Dimensions{}
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return gio.Inset{Top: unit.Dp(bodyTop)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							bodySize = body.Layout(gtx, th)
							return bodySize
						})
					}),
				)
			}),
		)
	}

	// Band 左右 Pad12 内缩、内容垂直居中；弹层右端对齐内容区、往下 ActionMenuOffsetY。
	menuLeft := func() float32 {
		return float32(int(theme.Pad12) + (bandWindow - int(theme.Pad12)*2 - int(ActionMenuWidth)))
	}
	menuTop := func() float32 {
		return float32(int(theme.ToolbarHeight)-exportSize.Size.Y)/2 + float32(ActionMenuOffsetY)
	}
	menuSize := func() float32 {
		return float32(len(m.Items))*float32(theme.DropdownRowHeight) + 2*float32(theme.Pad4)
	}
	f := actionMenuFixture{menu: m, export: export, body: body, layout: layout}
	f.exportCenter = func() f32.Point {
		return f32.Point{
			X: float32(bandWindow-int(theme.Pad12)) - float32(exportSize.Size.X)/2,
			Y: float32(int(theme.ToolbarHeight)-exportSize.Size.Y)/2 + float32(exportSize.Size.Y)/2,
		}
	}
	f.rowCenter = func(i int) f32.Point {
		return f32.Point{
			X: menuLeft() + float32(ActionMenuWidth)/2,
			Y: menuTop() + float32(theme.Pad4) + float32(i)*float32(theme.DropdownRowHeight) + float32(theme.DropdownRowHeight)/2,
		}
	}
	f.cardPadTop = func() f32.Point { return f32.Point{X: menuLeft() + float32(ActionMenuWidth)/2, Y: menuTop() + 2} }
	f.blankBelow = func() f32.Point {
		return f32.Point{X: 300, Y: float32(int(theme.ToolbarHeight) + bodySize.Size.Y/2)}
	}
	f.bodyCenter = func() f32.Point {
		return f32.Point{X: float32(bodyLead) + float32(bodySize.Size.X)/2, Y: float32(int(theme.ToolbarHeight) + bodyTop + bodySize.Size.Y/2)}
	}
	f.insideBandGap = func() f32.Point { return f32.Point{X: menuLeft() - 20, Y: 12} }
	f.cardPadBottom = func() f32.Point {
		return f32.Point{X: menuLeft() + float32(ActionMenuWidth)/2, Y: menuTop() + menuSize() - 2}
	}
	// 正文按钮挪到弹层正下方：横向落在卡片里、纵向正好压住底部那一 4dp 内衬。
	// 内衬是卡片上唯一不落在行上的位置，所以「卡片命中区挡不挡下面控件」只有
	// 这一格测得出来——落点在行上时，行自己的命中区就在最上层，撤掉卡片那块也照样全绿。
	f.moveBodyUnder = func() {
		bodyLead = int(menuLeft()) + 10
		bodyTop = int(f.cardPadBottom().Y) - int(theme.ToolbarHeight) - bodySize.Size.Y/2
	}
	f.inPopup = func(p f32.Point) bool {
		left, top := menuLeft(), menuTop()
		return p.X >= left && p.X <= left+float32(ActionMenuWidth) &&
			p.Y >= top && p.Y <= top+menuSize()
	}
	f.inBody = func(p f32.Point) bool {
		left, top := float32(bodyLead), float32(int(theme.ToolbarHeight)+bodyTop)
		return p.X >= left && p.X <= left+float32(bodySize.Size.X) &&
			p.Y >= top && p.Y <= top+float32(bodySize.Size.Y)
	}
	return f
}

// open 走一遍真实的「点导出展开」路径，并断言展开成功。
func (f actionMenuFixture) open(t *testing.T, h *routerHarness) {
	t.Helper()
	h.frame(f.layout)
	p := f.exportCenter()
	h.click(p, f.layout)
	if !f.menu.Open() {
		t.Fatalf("点「导出」(%v) 没展开菜单", p)
	}
}

// TestActionMenuOpensAndDrawsRowsBelowToolbar 报回的第二条：Ora 跟踪点导出没有下拉框。
// 根因是弹层被工具栏 Band 的裁剪吃掉，所以这里验的不是「状态为开」而是
// 「垂到带子以下的那两行真的点得着」——画不出来的东西也点不着。
func TestActionMenuOpensAndDrawsRowsBelowToolbar(t *testing.T) {
	h := newRouterHarness(t)
	f := newActionMenuFixture(h.th)
	f.open(t, h)
	got := -1
	f.menu.OnSelect = func(i int) { got = i }
	// 第 2 行中心在 y≈126，远在工具栏（0..44）以下。
	row := f.rowCenter(2)
	h.click(row, f.layout)
	if got != 2 {
		t.Fatalf("点带子以下的第 2 行没落定（OnSelect 收到 %d），弹层又被裁回工具栏里了", got)
	}
	if f.menu.Open() {
		t.Fatal("落定之后菜单没收起来")
	}
}

// TestActionMenuDismissBelowToolbarBand 报回的第一条：移出弹层后点界面别处必须收起。
func TestActionMenuDismissBelowToolbarBand(t *testing.T) {
	h := newRouterHarness(t)
	f := newActionMenuFixture(h.th)
	f.open(t, h)
	p := f.blankBelow()
	h.click(p, f.layout)
	if f.menu.Open() {
		t.Fatalf("点工具栏以下的空白 (%.0f,%.0f) 菜单未收起", p.X, p.Y)
	}
}

// TestActionMenuDismissOverBodyButton 同一条根因的另一种落点：带子以下的不透明控件。
// 收起区是透传的，所以那一下也必须真的落到按钮上，而不是只关掉菜单。
func TestActionMenuDismissOverBodyButton(t *testing.T) {
	h := newRouterHarness(t)
	f := newActionMenuFixture(h.th)
	f.open(t, h)
	clicked := 0
	f.body.OnClick = func() { clicked++ }
	p := f.bodyCenter()
	h.click(p, f.layout)
	if clicked == 0 {
		t.Fatalf("坐标 (%.0f,%.0f) 没点到正文按钮，夹具的几何假设已失效", p.X, p.Y)
	}
	if f.menu.Open() {
		t.Fatalf("点正文按钮 (%.0f,%.0f) 菜单未收起", p.X, p.Y)
	}
}

// TestActionMenuDismissInsideBand 对照组：点工具栏带子里、弹层左边的空白。
// 这一条修复前后都是绿的（旧实现的收起区恰好只剩带子那一条），留着它是为了把
// 「不收起」的成因钉在裁剪上，而不是钉在「根本没登记收起区」上。
func TestActionMenuDismissInsideBand(t *testing.T) {
	h := newRouterHarness(t)
	f := newActionMenuFixture(h.th)
	f.open(t, h)
	p := f.insideBandGap()
	h.click(p, f.layout)
	if f.menu.Open() {
		t.Fatalf("点带子里、弹层外的空白 (%.0f,%.0f) 菜单未收起", p.X, p.Y)
	}
}

// TestActionMenuClickOnCardPaddingKeepsItOpen 浮层自己的内衬不是「点外面」。
// 少了卡片那块不透传命中区，点菜单自己的边也会把它收起。
func TestActionMenuClickOnCardPaddingKeepsItOpen(t *testing.T) {
	h := newRouterHarness(t)
	f := newActionMenuFixture(h.th)
	f.open(t, h)
	got := -1
	f.menu.OnSelect = func(i int) { got = i }
	p := f.cardPadTop()
	h.click(p, f.layout)
	if !f.menu.Open() {
		t.Fatalf("点浮层自己的内衬 (%.0f,%.0f) 把菜单收起了", p.X, p.Y)
	}
	if got != -1 {
		t.Fatalf("点内衬却落定了动作 %d", got)
	}
}

// TestActionMenuPopupBlocksBodyButton 弹层覆盖到的那一格必须停在浮层自己身上：
// 把正文按钮挪到弹层底部内衬的正下方，点那一格既不该触发按钮，也不该收起菜单。
// 少了卡片的不透传命中区，这一笔会一路掉进按钮（旧 MSSQL 实现把整块弹层都
// 套在 pointer.PassOp 里，正是这个形状）。落点刻意选在内衬而不是行上，理由见
// newActionMenuFixture 里 moveBodyUnder 的注释。
func TestActionMenuPopupBlocksBodyButton(t *testing.T) {
	h := newRouterHarness(t)
	f := newActionMenuFixture(h.th)
	f.open(t, h)
	f.moveBodyUnder()
	h.frame(f.layout)
	clicked := 0
	f.body.OnClick = func() { clicked++ }
	p := f.cardPadBottom()
	if !f.inPopup(p) || !f.inBody(p) {
		t.Fatalf("夹具没搭对：落点 (%.0f,%.0f) 需要同时在弹层矩形和正文按钮矩形里", p.X, p.Y)
	}
	h.click(p, f.layout)
	if clicked != 0 {
		t.Fatalf("点弹层覆盖到的位置 (%.0f,%.0f) 还点着了下面的按钮——卡片命中区没挡住", p.X, p.Y)
	}
	if !f.menu.Open() {
		t.Fatalf("点弹层覆盖到的位置把菜单收起了，同样说明命中区没挡在卡片上")
	}
}

// TestActionMenuRowHoverUsesThemeSelectionTier 报回的第一条后半句：滑过的底色是灰的。
// 指针停在第 1 行时，该行必须铺到主题选中档而不是中性悬停档；浅色板里
// HoverControl 与卡片描边同色，用它当高亮等于没有高亮。
func TestActionMenuRowHoverUsesThemeSelectionTier(t *testing.T) {
	defer theme.SetMode(theme.CurrentMode())
	for _, mode := range []theme.Mode{theme.ModeDark, theme.ModeLight} {
		theme.SetMode(mode)
		h := newRouterHarness(t)
		f := newActionMenuFixture(h.th)
		f.open(t, h)
		row := f.rowCenter(1)
		h.queue(pointer.Move, row, 0)
		h.frame(f.layout)
		h.frame(f.layout)

		want, _ := OptionVisual(true, false)
		if got := f.menu.rowBgs[1]; got != want {
			t.Fatalf("%v 主题下第 1 行底色 = %v, want 主题选中档 %v", mode, got, want)
		}
		if got := f.menu.rowBgs[1]; got == theme.ColorHoverControl {
			t.Fatalf("%v 主题下第 1 行还是中性悬停档 %v，划过去是一片灰", mode, got)
		}
		// 只亮指针那一行：漏了 Leave 会整列糊成同色。
		for _, other := range []int{0, 2} {
			if got := f.menu.rowBgs[other]; got != theme.ColorSurfaceContainerLow {
				t.Fatalf("%v 主题下第 %d 行没被指针指着，底色却是 %v", mode, other, got)
			}
		}
	}
}

// TestActionMenuRowVisualTiersDiffer 两档底色必须拉开，且高亮档来自主题色系。
// 与上一条的分工：这条不需要帧，改色板或把高亮档退回中性色时先在这里红。
func TestActionMenuRowVisualTiersDiffer(t *testing.T) {
	defer theme.SetMode(theme.CurrentMode())
	for _, mode := range []theme.Mode{theme.ModeDark, theme.ModeLight} {
		theme.SetMode(mode)
		idle, idleInk := actionMenuRowVisual(false)
		hot, hotInk := actionMenuRowVisual(true)
		if idle == hot {
			t.Fatalf("%v 主题下静止档与高亮档同色 %v", mode, idle)
		}
		if hot != theme.ColorPrimaryContainer || hotInk != theme.ColorOnPrimaryContainer {
			t.Fatalf("%v 主题下高亮档 = %v/%v, want %v/%v（高亮必须走主题色容器）",
				mode, hot, hotInk, theme.ColorPrimaryContainer, theme.ColorOnPrimaryContainer)
		}
		if hot == theme.ColorSecondaryContainer || hot == theme.ColorHoverControl {
			t.Fatalf("%v 主题下高亮档退回中性色 %v", mode, hot)
		}
		if idleInk == hotInk {
			t.Fatalf("%v 主题下两档墨色相同 %v，只看文字分不出指针在哪", mode, idleInk)
		}
	}
}
