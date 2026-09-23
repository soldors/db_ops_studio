package components

import (
	"image"
	"image/color"

	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// IconButton is a compact toolbar action. Hint is rendered as a small
// non-interactive tooltip while the pointer is over the button.
type IconButton struct {
	click    widget.Clickable
	Icon     string
	Hint     string
	Disabled bool
	// Ghost keeps the compact control transparent until it is hovered.
	// It is used by secondary controls such as the schema tree actions.
	Ghost bool
	// Active keeps the hovered emphasis on a toggle control, so that a
	// switched-on state is readable without the pointer being over it.
	Active  bool
	OnClick func()
}

func NewIconButton(icon, hint string) *IconButton {
	return &IconButton{Icon: icon, Hint: hint}
}

func (b *IconButton) Clicked() *widget.Clickable { return &b.click }

func (b *IconButton) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if !b.Disabled && b.click.Clicked(gtx) {
		releaseClickFocus(gtx)
		if b.OnClick != nil {
			b.OnClick()
		}
	}
	if !b.Disabled {
		pointer.CursorPointer.Add(gtx.Ops)
	}
	return gio.Stack{}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return b.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				size := gtx.Dp(theme.IconButtonSize)
				if b.Ghost {
					size = gtx.Dp(26)
				}
				gtx.Constraints.Min = image.Pt(size, size)
				gtx.Constraints.Max = gtx.Constraints.Min
				bg := theme.ColorSurfaceContainerHighest
				fg := theme.ColorOnSurfaceVariant
				if b.Disabled {
					if b.Ghost {
						bg = color.NRGBA{}
					} else {
						bg = theme.ColorSurfaceContainerLow
					}
					fg = theme.ColorDisabled
				} else if b.Ghost {
					bg = color.NRGBA{}
					if b.click.Hovered() {
						bg = theme.ColorPrimaryHighlight
						fg = theme.ColorPrimary
					}
				} else if b.click.Hovered() {
					bg = theme.ColorPrimaryHighlight
					fg = theme.ColorPrimary
				} else if b.Active {
					bg = theme.ColorPrimaryHighlight
					fg = theme.ColorPrimary
				}
				return RoundedBackground(gtx, bg, gtx.Dp(6), func(gtx gio.Context) gio.Dimensions {
					return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return icons.Draw(gtx, b.Icon, fg, unit.Dp(15))
					})
				})
			})
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			if b.Disabled || !b.click.Hovered() || b.Hint == "" {
				return gio.Dimensions{}
			}
			defer pointer.PassOp{}.Push(gtx.Ops).Pop()
			macro := op.Record(gtx.Ops)
			label := material.Body1(th.Theme, b.Hint)
			label.Color = theme.ColorOnSurface
			label.TextSize = unit.Sp(10)
			label.MaxLines = 1
			dims := Card(gtx, theme.ColorSurfaceContainerHighest, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, label.Layout)
			})
			call := macro.Stop()
			// 提示卡绘制被父级 Card 的圆角裁剪包住时会整体不可见
			// （SQL 工具栏等场景）。这里把「偏移+内容」录进外层宏，
			// 用 op.Defer 推迟到整帧末尾执行，逃出所有局部裁剪。
			//
			// 注意坐标基准：此 Stacked 的原点即图标左上角，
			// Constraints.Max 是父容器尺寸而非图标尺寸，
			// 水平居中必须按图标自身宽度计算，否则提示会飘到很远。
			iconSize := gtx.Dp(30)
			if b.Ghost {
				iconSize = gtx.Dp(26)
			}
			x := (iconSize - dims.Size.X) / 2
			if x < 0 {
				x = 0 // 提示比图标宽时左对齐图标起点
			}
			outer := op.Record(gtx.Ops)
			offset := op.Offset(image.Pt(x, iconSize+gtx.Dp(4))).Push(gtx.Ops)
			call.Add(gtx.Ops)
			offset.Pop()
			op.Defer(gtx.Ops, outer.Stop())
			return gio.Dimensions{}
		}),
	)
}
