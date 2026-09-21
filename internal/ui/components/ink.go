package components

import (
	"image"

	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// inkCapSample 用于实测「大写高度」：Gio 的 widget.Label 用字体 ascent+descent 决定盒高，
// 而真正的墨迹只占基线以上的大写/升部那一段——所以「把盒子居中」并不等于「把字居中」，
// 必须先量出这段墨迹有多高，才能把它的光学中心对到行带中心。
const inkCapSample = "H"

// CapHeightPx 实测给定字体与字号下的大写高度（像素）；取不到时返回 0，调用方据此跳过修正。
// 走 probeLineMetric 的缓存，同一（字体, 字号, DPI）在一帧内只会真正 shaping 一次。
func CapHeightPx(gtx gio.Context, th *theme.Theme, f font.Font, size unit.Sp) int {
	if th == nil || size <= 0 {
		return 0
	}
	m := probeLineMetric(gtx, th, f, size, inkCapSample)
	return int(m.inkTopPx + 0.5)
}

// InkCenterShift 返回把内容整体下移（正值）多少像素，才能让墨迹中心落到盒子的几何中心。
// boxH 是内容盒高，baseline 是「盒底到基线」的距离——两者都直接取自 layout.Dimensions，
// 其中 Baseline 正是 Gio 为基线对齐保留的那个量。capH 为 0 时不做修正。
func InkCenterShift(boxH, baseline, capH int) int {
	if capH <= 0 || boxH <= 0 || baseline <= 0 {
		return 0
	}
	return baseline - (boxH-capH)/2
}

// InkCentered 布局 w 并按墨迹中心把它垂直居中：盒子尺寸与位置回报不变，只平移内容，
// 因此外层卡片/行带的高度与相邻行都不受影响。位移量由 w 自己的基线与 capH 算出，
// 换字体、换字号、换 DPI 都不需要重新调参数。
//
// 偏移变换必须在回放宏之前 Push、随后立刻 Pop；若写成 defer，会在内容回放之后才入栈，
// 居中量直接失效。
func InkCentered(gtx gio.Context, capH int, w gio.Widget) gio.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	shift := InkCenterShift(dims.Size.Y, dims.Baseline, capH)
	if shift != 0 {
		trans := op.Offset(image.Pt(0, shift)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		trans.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	return dims
}
