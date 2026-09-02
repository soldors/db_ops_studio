package components

import (
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/theme"
)

// ButtonKind 区分原型中的 .btn-filled 与 .btn-tonal。
type ButtonKind uint8

const (
	ButtonFilled ButtonKind = iota
	ButtonTonal
	// ButtonText is a transparent text-only action button.
	ButtonText
)

// Button 是带可选 Lucide 前缀图标的 M3 按钮。
type Button struct {
	click   widget.Clickable
	Label   string
	Icon    string
	Kind    ButtonKind
	OnClick func()
	// OnClickContext is useful for actions that need the current frame
	// context, such as clipboard or invalidate commands. It takes precedence
	// over OnClick when set.
	OnClickContext func(gio.Context)
}

// NewButton 创建按钮。icon 传空字符串表示纯文本按钮。
func NewButton(label, icon string, kind ButtonKind) *Button {
	return &Button{Label: label, Icon: icon, Kind: kind}
}

func (b *Button) Clicked() *widget.Clickable { return &b.click }

func (b *Button) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if b.click.Clicked(gtx) {
		if b.OnClickContext != nil {
			b.OnClickContext(gtx)
		} else if b.OnClick != nil {
			b.OnClick()
		}
	}
	if b.Kind == ButtonText {
		return b.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(4), Right: unit.Dp(4), Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				lbl := material.Body1(th.Theme, b.Label)
				lbl.Color = theme.ColorPrimary
				lbl.TextSize = unit.Sp(11.5)
				return lbl.Layout(gtx)
			})
		})
	}
	return b.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(30)
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y

		bg := theme.ColorPrimary
		fg := theme.ColorOnPrimary
		if b.Kind == ButtonTonal {
			bg = theme.ColorSurfaceContainerHighest
			fg = theme.ColorOnSurface
		}

		return RoundedBackground(gtx, bg, gtx.Dp(15), func(gtx gio.Context) gio.Dimensions {
			// gio.Center 负责在 30dp 高度内整体垂直居中（Flex Middle 只对齐子项，不填充容器余量）。
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(14)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					if b.Icon == "" {
						lbl := material.Body1(th.Theme, b.Label)
						lbl.Color = fg
						lbl.TextSize = unit.Sp(11.5)
						return lbl.Layout(gtx)
					}
					return IconText(gtx, th, b.Icon, unit.Dp(13), fg, b.Label, unit.Sp(11.5), fg, unit.Dp(6))
				})
			})
		})
	})
}
