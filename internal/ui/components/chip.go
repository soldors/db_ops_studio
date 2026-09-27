package components

import (
	"image"
	"image/color"

	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// Chip 是过滤条件 / Tab / 快捷命令使用的紧凑组件。
type Chip struct {
	click      widget.Clickable
	closeClick widget.Clickable
	Label      string
	Icon       string
	Selected   bool
	Dashed     bool
	Closeable  bool
	// Busy 在标签右侧画一颗品牌色圆点：页签级执行状态（§6.20 第一批①）之后，
	// 状态栏那句「执行中…（N 个页签）」说不出是**哪几个**在跑，只能由页签自己指。
	Busy    bool
	OnClick func()
	OnClose func()
}

func NewChip(label, icon string) *Chip {
	return &Chip{Label: label, Icon: icon}
}

func (c *Chip) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if c.Closeable && c.closeClick.Clicked(gtx) {
		releaseClickFocus(gtx)
		if c.OnClose != nil {
			c.OnClose()
			return gio.Dimensions{}
		}
	}
	if c.click.Clicked(gtx) {
		releaseClickFocus(gtx)
		if c.OnClick != nil {
			c.OnClick()
		}
	}

	bg := color.NRGBA{}
	fg := theme.ColorOnSurfaceVariant
	border := theme.ColorOutlineVariant
	if c.Selected {
		// 原型品牌描边胶囊：bg-blue-600/20 + border-blue-500/30 + text-blue-400。
		bg = theme.ColorPrimarySubtle
		fg = theme.ColorOnPrimaryContainer
		border = theme.ColorPrimaryBorder
	}
	if c.click.Hovered() && bg.A == 0 {
		bg = theme.ColorHoverControl
	}

	return c.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(theme.ButtonHeightMini)
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y

		content := func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				left, right := unit.Dp(10), unit.Dp(10)
				if c.Closeable {
					right = unit.Dp(4)
				}
				return gio.Inset{Left: left, Right: right}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if c.Icon == "" {
								lbl := material.Body1(th.Theme, c.Label)
								lbl.Color = fg
								lbl.TextSize = theme.FontSmall
								return lbl.Layout(gtx)
							}
							return IconText(gtx, th, c.Icon, unit.Dp(13), fg, c.Label, theme.FontSmall, fg, unit.Dp(6))
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if !c.Busy {
								return gio.Dimensions{}
							}
							return BusyDot(gtx, theme.ColorPrimary)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if !c.Closeable {
								return gio.Dimensions{}
							}
							return gio.Spacer{Width: unit.Dp(4)}.Layout(gtx)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if !c.Closeable {
								return gio.Dimensions{}
							}
							return c.closeClick.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
								return icons.Draw(gtx, icons.IconX, fg, unit.Dp(11))
							})
						}),
					)
				})
			})
		}
		return RoundedBordered(gtx, bg, border, gtx.Dp(theme.RadiusSm), content)
	})
}

// BusyDot 画一颗 6dp 实心圆点，左侧带 6dp 间隔，并原样回报这两段宽度。
// 必须回报尺寸：调用方都是 gio.Flex，它按子项回报的尺寸累加摆放，
// 零回报的点会叠在后面的「×」上而不是把它推开。高度只回报圆点本身，
// 交给外层 Flex 的 Middle 对齐做垂直居中。
// 页签条上的 Chip 与「显示所有标签」浮层的行都用它，两处对「谁在跑」的说法要一致。
func BusyDot(gtx gio.Context, col color.NRGBA) gio.Dimensions {
	dot, gap := gtx.Dp(6), gtx.Dp(6)
	defer op.Offset(image.Pt(gap, 0)).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, col, clip.Ellipse(image.Rectangle{Max: image.Pt(dot, dot)}).Op(gtx.Ops))
	return gio.Dimensions{Size: image.Pt(dot+gap, dot)}
}

// Clicked 与 CloseClicked 暴露两块命中区，供测试扫描真实坐标（与 Button.Clicked 同一约定）：
// 页签的「+」和「×」都是 Chip，拿不到命中区就只能直接调回调，而那证明不了屏幕上真点得到。
func (c *Chip) Clicked() *widget.Clickable { return &c.click }

func (c *Chip) CloseClicked() *widget.Clickable { return &c.closeClick }

// ChipForeground 返回 Chip 当前配色，供外部绘制关闭按钮时保持一致。
func (c *Chip) ChipForeground() color.NRGBA {
	if c.Selected {
		return theme.ColorOnPrimaryContainer
	}
	return theme.ColorOnSurfaceVariant
}
