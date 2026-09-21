package components

import (
	"image/color"

	gio "gioui.org/layout"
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
	OnClick    func()
	OnClose    func()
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
