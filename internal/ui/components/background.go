package components

import (
	"image"
	"image/color"

	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// OptionVisual 返回一个「可选条目」（下拉候选、右键菜单项、列表行、多选卡片）在
// 静止 / 悬停 / 选中三态下的底色与文字色，全程序共用这一份判定。
//
// 静止档取 SurfaceContainerLow 而不是宿主卡片的颜色：让行永远比它所在的浮层底色
// 低一档，悬停色才在任何宿主上都拉得开。直接沿用卡片色时，浅色主题下
// HoverControl(#E2E8F0) 与卡片 SurfaceContainerHigh(#E8EDF3) 只差 6/5/3 个通道，
// 鼠标划过等于没有反馈——这正是「有些地方有悬停、有些地方看不见悬停」的根因。
//
// 选中档走主题色系 PrimaryContainer/OnPrimaryContainer；中性色 SecondaryContainer
// 不再充当选中底，否则「选中」在蓝色和灰蓝色之间随模块漂移。DataGrid 的结果集选中格
// 也在这一档（原来是一层主色蒙色 token，浅底上淡得像中性灰，2026-09-23 并进来后
// 那个 token 已撤，程序里只此一档选中色）。
func OptionVisual(selected, hovered bool) (bg, fg color.NRGBA) {
	switch {
	case selected:
		return theme.ColorPrimaryContainer, theme.ColorOnPrimaryContainer
	case hovered:
		return theme.ColorHoverControl, theme.ColorOnSurface
	}
	return theme.ColorSurfaceContainerLow, theme.ColorOnSurfaceVariant
}

// OptionBar 在条目左侧画 3dp 主色条，标记「指针/键盘当前停在这一行」。与 DataGrid
// 的选中条同一 token，宽度同一常量。
func OptionBar(gtx gio.Context, height int) {
	FillRect(gtx, theme.ColorPrimary, image.Rect(0, 0, gtx.Dp(theme.ActiveBarWidth), height))
}

// Background 先绘制背景色，再绘制前景 widget。
// 背景尺寸与前景 widget 最终尺寸完全一致，不会溢出。
func Background(gtx gio.Context, col color.NRGBA, w gio.Widget) gio.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	content := macro.Stop()

	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, col)
	content.Add(gtx.Ops)

	return dims
}

// RoundedBackground 先绘制指定圆角半径的背景，再绘制前景 widget。
func RoundedBackground(gtx gio.Context, col color.NRGBA, radius int, w gio.Widget) gio.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	content := macro.Stop()

	rect := image.Rectangle{Max: dims.Size}
	defer clip.UniformRRect(rect, radius).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, col)
	content.Add(gtx.Ops)

	return dims
}

// RoundedBordered 绘制圆角矩形的填充与 1px 描边（导航激活项、聚焦控件）。
// 两个 clip 必须在加入内容前弹出，否则内容会被裁剪到描边环内。
func RoundedBordered(gtx gio.Context, bg, border color.NRGBA, radius int, w gio.Widget) gio.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	content := macro.Stop()

	rect := image.Rectangle{Max: dims.Size}
	rr := clip.UniformRRect(rect, radius)
	defer rr.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, bg)

	path := rr.Path(gtx.Ops)
	stroke := clip.Stroke{Path: path, Width: 1}.Op().Push(gtx.Ops)
	paint.Fill(gtx.Ops, border)
	stroke.Pop()

	content.Add(gtx.Ops)
	return dims
}

// VCenterLeft 保留当前交叉轴最小约束（整条色带的高度），同时把内容垂直居中、
// 水平左对齐。gio.Center 会把 Min 清零，色带背景就会被压到文字高度；而单行 Flex
// 会把 Min 传给子项，文字又变成顶对齐。这里清掉子项的 Min 再手动偏移。
func VCenterLeft(gtx gio.Context, w gio.Widget) gio.Dimensions {
	bounds := gtx.Constraints.Min
	childGtx := gtx
	childGtx.Constraints.Min.Y = 0

	macro := op.Record(gtx.Ops)
	dims := w(childGtx)
	call := macro.Stop()

	offY := (bounds.Y - dims.Size.Y) / 2
	if offY < 0 {
		offY = 0
	}
	if offY != 0 {
		defer op.Offset(image.Pt(0, offY)).Push(gtx.Ops).Pop()
	}
	call.Add(gtx.Ops)

	width, height := bounds.X, bounds.Y
	if dims.Size.X > width {
		width = dims.Size.X
	}
	if dims.Size.Y > height {
		height = dims.Size.Y
	}
	return gio.Dimensions{Size: image.Pt(width, height), Baseline: dims.Baseline + offY}
}

// Band 绘制原型中的横向色带：固定高度、整条铺底、底边 1px 细线，
// 内容左右留 Pad12 并垂直居中（对应 h-11 border-b bg-darkops-surface px-3）。
// 工具栏、页签栏、面板小标题都用它，保证各模块的分区节奏一致。
func Band(gtx gio.Context, height unit.Dp, bg color.NRGBA, content gio.Widget) gio.Dimensions {
	dims := Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(height)
		if gtx.Constraints.Max.Y != 0 && gtx.Constraints.Max.Y < gtx.Constraints.Min.Y {
			gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
		}
		if gtx.Constraints.Max.X > 0 {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
		}
		return gio.Inset{Left: theme.Pad12, Right: theme.Pad12}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return VCenterLeft(gtx, content)
		})
	})
	FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, dims.Size.Y-1, dims.Size.X, dims.Size.Y))
	return dims
}

// FillRect 在当前坐标空间绘制一个纯色矩形：不参与测量、不改变布局尺寸。
// 用于原型中的 1px 分隔线（header border-b / aside border-r / footer border-t）、
// 选中行左侧 3px 品牌条，以及行内热力条的填充。
func FillRect(gtx gio.Context, col color.NRGBA, rect image.Rectangle) {
	paint.FillShape(gtx.Ops, col, clip.Rect(rect).Op())
}

// Card 绘制 M3 卡片：圆角 8dp、表面容器色、1dp OutlineVariant 描边。
func Card(gtx gio.Context, bg, border color.NRGBA, w gio.Widget) gio.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	content := macro.Stop()

	rect := image.Rectangle{Max: dims.Size}
	rr := clip.UniformRRect(rect, gtx.Dp(theme.RadiusLg))
	defer rr.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, bg)

	path := rr.Path(gtx.Ops)
	stroke := clip.Stroke{Path: path, Width: 1}.Op().Push(gtx.Ops)
	paint.Fill(gtx.Ops, border)
	stroke.Pop() // 必须先弹出描边 clip，否则后续卡片内容会被裁剪到 1px 边框内。

	content.Add(gtx.Ops)

	return dims
}
