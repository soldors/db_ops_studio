package components

import (
	"image"

	gio "gioui.org/layout"
	"gioui.org/op"
)

// NaturalWidths 在无限宽约束下量出每个控件的自然宽度（像素）。
//
// 测量必须走 gtx.Disabled()：空事件源既不投递事件也不执行命令，所以这一遍不会把
// chip 的点击消费掉，也不会让复选框把布尔值翻两次。真实布局随后只跑一次，
// 一次点击仍然只被消费一次。
//
// 上限必须是有限大值：Gio 把 Constraints.Max 为 0 当作零宽裁剪，那样量出来全是 0。
func NaturalWidths(gtx gio.Context, ws []gio.Widget) []int {
	widths := make([]int, len(ws))
	var scratch op.Ops
	for i, w := range ws {
		scratch.Reset()
		mgtx := gtx.Disabled()
		mgtx.Ops = &scratch
		mgtx.Constraints = gio.Constraints{Max: image.Pt(measureUnbounded, measureUnbounded)}
		widths[i] = w(mgtx).Size.X
	}
	return widths
}

// PackRows 贪心分行，返回每行放的控件个数（顺序与 widths 一致，恒不为空）。
//
// 单个控件比一行还宽时它独占一行：此时它仍然按自然宽度绘制，宁可让一行超出额度，
// 也不折叠或藏掉筛选项——折行的目的是不再有控件互相盖住。
func PackRows(widths []int, avail int) []int {
	if len(widths) == 0 {
		return []int{0}
	}
	if avail <= 0 {
		// 宽度未知（无界布局、离屏渲染）：保持折行前的单行行为。
		return []int{len(widths)}
	}
	rows := []int{0}
	used := 0
	for _, w := range widths {
		if rows[len(rows)-1] > 0 && used+w > avail {
			rows = append(rows, 0)
			used = 0
		}
		rows[len(rows)-1]++
		used += w
	}
	return rows
}
