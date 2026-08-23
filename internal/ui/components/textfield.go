package components

import (
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// TextField 是带可选前缀图标的 M3 输入框。
type TextField struct {
	Editor        widget.Editor
	Placeholder   string
	PrefixIcon    string
	SuffixIcon    string
	Width         unit.Dp
	SuffixClick   widget.Clickable
	OnSuffixClick func()
}

func (t *TextField) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// 设置中心/工具栏的输入框全部按单行文本处理，避免多行编辑器在固定高度内不显示内容。
	t.Editor.SingleLine = true

	gtx.Constraints.Min.Y = gtx.Dp(30)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	if t.Width > 0 {
		gtx.Constraints.Min.X = gtx.Dp(t.Width)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
	}
	if t.SuffixClick.Clicked(gtx) && t.OnSuffixClick != nil {
		t.OnSuffixClick()
	}

	return Card(gtx, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if t.PrefixIcon == "" {
							return gio.Dimensions{}
						}
						return icons.Draw(gtx, t.PrefixIcon, theme.ColorOutline, unit.Dp(13))
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if t.PrefixIcon == "" {
							return gio.Dimensions{}
						}
						return gio.Spacer{Width: unit.Dp(6)}.Layout(gtx)
					}),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						ed := material.Editor(th.Theme, &t.Editor, t.Placeholder)
						ed.TextSize = unit.Sp(11.5)
						ed.LineHeight = unit.Sp(13) // 与 13dp 前缀图标同高
						ed.Color = theme.ColorOnSurface
						ed.HintColor = theme.ColorOutline
						return ed.Layout(gtx)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if t.SuffixIcon == "" {
							return gio.Dimensions{}
						}
						return t.SuffixClick.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(1)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
								return icons.Draw(gtx, t.SuffixIcon, theme.ColorOutline, unit.Dp(14))
							})
						})
					}),
				)
			})
		})
	})
}
