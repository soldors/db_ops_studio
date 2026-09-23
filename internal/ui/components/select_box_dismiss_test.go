package components

import (
	"testing"

	"gioui.org/f32"
	gio "gioui.org/layout"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// 实机报回：SQL 跟踪 / Oracle 跟踪的实例下拉展开后，把鼠标移出选择框、点界面别处，
// 下拉不收起。只有点在工具栏那一条带子里才收。
//
// 根因不在「点到的那个控件把命中截断了」（裸 Flex 夹具里三条收起用例实测都收得掉），
// 而在 **收起用的那块命中区被工具栏的容器裁了**：`Band` / `Card` 先把内容录进宏、再
// `clip.Rect{Max: dims.Size}.Push` 重放（`background.go:46-56`），于是宏里那次
// `event.Op(&dismissTag)` 的命中区只剩工具栏那 44dp 高的一条。弹层自己是靠 `op.Defer`
// 逃出这道裁剪的（所以它画得比工具栏高），dismiss 没跟着逃。
// 同一条裁剪也吃掉了弹层下半部的行命中区：落在带子以下的那些行点了没反应。
//
// 夹具必须是「工具栏 Band + 下面正文区」这个样子，换成裸 Flex 复现不出来。

// dismissLead 是正文区里按钮前的空档：按钮要挪到弹层覆盖范围（x<252）以外，
// 否则「点弹层外面的空白」和「点按钮」会撞成同一个落点。
const dismissLead = 400

type dismissFixture struct {
	box    *SelectBox
	body   *Button
	layout func(gio.Context)
	// 各落点均为窗口像素坐标，第一帧之后才有真实尺寸。
	boxCenter    func() f32.Point
	blankBelow   func() f32.Point // 工具栏以下的空白：报回的那一条
	bodyButton   func() f32.Point // 工具栏以下的不透明控件
	optionRow    func(int) f32.Point
	popupPadding func() f32.Point // 弹层卡片自己的顶部内衬（不在任何行上）
}

func newDismissFixture(th *theme.Theme) dismissFixture {
	sb := NewSelectBox([]string{"本机", "远程 A", "远程 B"}, "")
	sb.Width = unit.Dp(240)
	below := NewButton("导出", "", ButtonFilled)
	var boxSize, belowSize gio.Dimensions
	layout := func(gtx gio.Context) {
		gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return Band(gtx, theme.ToolbarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							boxSize = sb.Layout(gtx, th)
							return boxSize
						}),
					)
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return gio.Spacer{Width: unit.Dp(dismissLead)}.Layout(gtx)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						belowSize = below.Layout(gtx, th)
						return belowSize
					}),
				)
			}),
		)
	}
	// Band 左右 Pad12 内缩、内容垂直居中；正文区从 ToolbarHeight 那一行开始。
	boxTop := func() float32 {
		return float32(int(theme.ToolbarHeight)-boxSize.Size.Y) / 2
	}
	f := dismissFixture{
		box:    sb,
		body:   below,
		layout: layout,
		boxCenter: func() f32.Point {
			return f32.Point{
				X: float32(theme.Pad12) + float32(boxSize.Size.X/2),
				Y: boxTop() + float32(boxSize.Size.Y/2),
			}
		},
		blankBelow: func() f32.Point {
			return f32.Point{X: 560, Y: float32(int(theme.ToolbarHeight) + belowSize.Size.Y/2)}
		},
		bodyButton: func() f32.Point {
			return f32.Point{
				X: float32(dismissLead + belowSize.Size.X/2),
				Y: float32(int(theme.ToolbarHeight) + belowSize.Size.Y/2),
			}
		},
	}
	// 弹层钉在主区域下沿：卡片顶 = 主区域顶 + 主区域高；卡片有 Pad4 上下内衬，行高固定。
	f.popupPadding = func() f32.Point {
		return f32.Point{X: f.boxCenter().X, Y: boxTop() + float32(boxSize.Size.Y+int(theme.Pad4)/2)}
	}
	f.optionRow = func(i int) f32.Point {
		top := boxTop() + float32(boxSize.Size.Y+int(theme.Pad4))
		return f32.Point{
			X: f.boxCenter().X,
			Y: top + float32(i)*float32(theme.DropdownRowHeight) + float32(theme.DropdownRowHeight)/2,
		}
	}
	return f
}

// openPopup 走一遍真实的「点主区域展开」路径，并断言展开成功。
func (f dismissFixture) open(t *testing.T, h *routerHarness) f32.Point {
	t.Helper()
	box := f.boxCenter()
	h.click(box, f.layout)
	if !f.box.Open() {
		t.Fatalf("点击主区域 (%.0f,%.0f) 没展开下拉，夹具的几何假设已失效", box.X, box.Y)
	}
	return box
}

// TestSelectBoxDismissInsideToolbarBand 对照组：点工具栏带子里的空白。这条修复前后都是绿的，
// 它是「dismiss 命中区只剩那条带子」的证据——同一个动作，出了带子就不灵。
func TestSelectBoxDismissInsideToolbarBand(t *testing.T) {
	h := newRouterHarness(t)
	f := newDismissFixture(h.th)
	h.frame(f.layout)
	box := f.open(t, h)
	h.click(f32.Point{X: 560, Y: box.Y}, f.layout)
	if f.box.Open() {
		t.Fatal("点工具栏带子里的空白未收起下拉")
	}
}

// TestSelectBoxDismissBelowToolbarBand 报回的那一条：点工具栏以下的空白。
func TestSelectBoxDismissBelowToolbarBand(t *testing.T) {
	h := newRouterHarness(t)
	f := newDismissFixture(h.th)
	h.frame(f.layout)
	f.open(t, h)
	p := f.blankBelow()
	h.click(p, f.layout)
	if f.box.Open() {
		t.Fatalf("点工具栏以下的空白 (%.0f,%.0f) 下拉未收起", p.X, p.Y)
	}
}

// TestSelectBoxDismissOverBodyButton 同一条根因的另一种落点：带子以下的不透明控件。
// 先确认真点着了那颗按钮，否则「没收起」可能只是「根本没命中」。
func TestSelectBoxDismissOverBodyButton(t *testing.T) {
	h := newRouterHarness(t)
	f := newDismissFixture(h.th)
	h.frame(f.layout)
	f.open(t, h)
	clicked := 0
	f.body.OnClick = func() { clicked++ }
	p := f.bodyButton()
	h.click(p, f.layout)
	if clicked == 0 {
		t.Fatalf("坐标 (%.0f,%.0f) 没点到正文区的按钮，夹具的几何假设已失效", p.X, p.Y)
	}
	if f.box.Open() {
		t.Fatalf("点正文区的按钮 (%.0f,%.0f) 下拉未收起", p.X, p.Y)
	}
}

// TestSelectBoxOptionRowBelowBandCommits 弹层垂到带子以下时，那些行也必须点得着。
// 同一道裁剪把它们一起裁掉了：画得出、点不动。行落在按钮上方时还得挡住下面那颗按钮。
func TestSelectBoxOptionRowBelowBandCommits(t *testing.T) {
	h := newRouterHarness(t)
	f := newDismissFixture(h.th)
	h.frame(f.layout)
	f.open(t, h)
	changed := -1
	f.box.OnChange = func(i int) { changed = i }
	clicked := 0
	f.body.OnClick = func() { clicked++ }
	// 第 2 行的中心在 y=120，远在工具栏（0..44）以下。
	row := f.optionRow(2)
	h.click(row, f.layout)
	if changed != 2 {
		t.Fatalf("点带子以下的第 2 行没落定（OnChange 收到 %d），下拉行点不动", changed)
	}
	if f.box.Open() {
		t.Fatal("落定后下拉仍未收起")
	}
	if clicked != 0 {
		t.Fatal("点弹层里的行还顺带点着了下面那颗按钮")
	}
}

// TestSelectBoxClickOnPopupPaddingKeepsItOpen 浮层自己的内衬不是「点外面」：
// 卡片顶部的 Pad4 那一条既不落在行上、也不落在控件上，命中必须落在浮层自己身上。
// 与筛选面板同一口径（宏内要铺一块不透传的卡片命中区）。
func TestSelectBoxClickOnPopupPaddingKeepsItOpen(t *testing.T) {
	h := newRouterHarness(t)
	f := newDismissFixture(h.th)
	h.frame(f.layout)
	f.open(t, h)
	pad := f.popupPadding()
	h.click(pad, f.layout)
	if !f.box.Open() {
		t.Fatalf("点浮层自己的内衬 (%.0f,%.0f) 把下拉收起了", pad.X, pad.Y)
	}
	if f.box.Active() < 0 {
		t.Fatal("点内衬还改掉了高亮行")
	}
}
