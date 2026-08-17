package components

import (
	"image"
	"image/color"

	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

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

// Card 绘制 M3 卡片：圆角 8dp、表面容器色、1dp OutlineVariant 描边。
func Card(gtx gio.Context, bg, border color.NRGBA, w gio.Widget) gio.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	content := macro.Stop()

	rect := image.Rectangle{Max: dims.Size}
	rr := clip.UniformRRect(rect, gtx.Dp(8))
	defer rr.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, bg)

	path := rr.Path(gtx.Ops)
	stroke := clip.Stroke{Path: path, Width: 1}.Op().Push(gtx.Ops)
	paint.Fill(gtx.Ops, border)
	stroke.Pop() // 必须先弹出描边 clip，否则后续卡片内容会被裁剪到 1px 边框内。

	content.Add(gtx.Ops)

	return dims
}
