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
	if c.Closeable && c.closeClick.Clicked(gtx) && c.OnClose != nil {
		c.OnClose()
		return gio.Dimensions{}
	}
	if c.click.Clicked(gtx) && c.OnClick != nil {
		c.OnClick()
	}

	bg := theme.ColorSurfaceContainerLow
	fg := theme.ColorOnSurfaceVariant
	if c.Selected {
		bg = theme.ColorSecondaryContainer
		fg = theme.ColorOnSecondaryContainer
	}

	return c.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(26)
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y

		return RoundedBackground(gtx, bg, gtx.Dp(6), func(gtx gio.Context) gio.Dimensions {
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
								lbl.TextSize = unit.Sp(11)
								return lbl.Layout(gtx)
							}
							return IconText(gtx, th, c.Icon, unit.Dp(13), fg, c.Label, unit.Sp(11), fg, unit.Dp(6))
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
		})
	})
}

// ChipForeground 返回 Chip 当前配色，供外部绘制关闭按钮时保持一致。
func (c *Chip) ChipForeground() color.NRGBA {
	if c.Selected {
		return theme.ColorOnSecondaryContainer
	}
	return theme.ColorOnSurfaceVariant
}
