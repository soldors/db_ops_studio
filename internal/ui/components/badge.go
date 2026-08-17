package components

import (
	"gioui.org/font"
	"image/color"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/theme"
)

// BadgeKind 对应原型中的 success / warning / error / info 状态徽章。
type BadgeKind uint8

const (
	BadgeNone BadgeKind = iota
	BadgeSuccess
	BadgeWarning
	BadgeError
	BadgeInfo
)

// Badge 是表格与状态区域使用的小型状态徽章。
type Badge struct {
	Text string
	Kind BadgeKind
}

func (b Badge) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	bg, fg := badgeColors(b.Kind)
	return RoundedBackground(gtx, bg, gtx.Dp(4), func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(6), Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, b.Text)
			lbl.Color = fg
			lbl.TextSize = unit.Sp(10)
			lbl.Font.Weight = font.SemiBold
			return lbl.Layout(gtx)
		})
	})
}

func badgeColors(kind BadgeKind) (color.NRGBA, color.NRGBA) {
	switch kind {
	case BadgeSuccess:
		return theme.ColorSuccessContainer, theme.ColorOnSuccessContainer
	case BadgeWarning:
		return color.NRGBA{R: 0xFF, G: 0xD9, B: 0x66, A: 0x33}, theme.ColorWarning
	case BadgeError:
		return theme.ColorErrorContainer, theme.ColorOnErrorContainer
	case BadgeInfo:
		return color.NRGBA{R: 0x89, G: 0xB4, B: 0xFA, A: 0x33}, theme.ColorInfo
	default:
		return theme.ColorSurfaceContainerHigh, theme.ColorOnSurfaceVariant
	}
}
