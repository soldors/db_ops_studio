package components

import (
	"image/color"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/theme"
)

// Chip 是过滤条件 / Tab / 快捷命令使用的紧凑组件。
type Chip struct {
	click    widget.Clickable
	Label    string
	Icon     string
	Selected bool
	Dashed   bool
	OnClick  func()
}

func NewChip(label, icon string) *Chip {
	return &Chip{Label: label, Icon: icon}
}

func (c *Chip) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if c.click.Clicked(gtx) && c.OnClick != nil {
		c.OnClick()
	}
	return c.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(26)
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y

		bg := theme.ColorSurfaceContainerLow
		fg := theme.ColorOnSurfaceVariant
		if c.Selected {
			bg = theme.ColorSecondaryContainer
			fg = theme.ColorOnSecondaryContainer
		}

		return RoundedBackground(gtx, bg, gtx.Dp(6), func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					if c.Icon == "" {
						lbl := material.Body1(th.Theme, c.Label)
						lbl.Color = fg
						lbl.TextSize = unit.Sp(11)
						return lbl.Layout(gtx)
					}
					return IconText(gtx, th, c.Icon, unit.Dp(13), fg, c.Label, unit.Sp(11), fg, unit.Dp(6))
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
