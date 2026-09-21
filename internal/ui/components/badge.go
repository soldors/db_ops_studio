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
	bg, fg, border := badgeColors(b.Kind)
	return RoundedBordered(gtx, bg, border, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(6), Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, b.Text)
			lbl.Color = fg
			lbl.TextSize = theme.FontCaption
			lbl.Font.Weight = font.SemiBold
			// 状态徽章是短词，永远单行：宽度不足时截断而不是折行。
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		})
	})
}

// badgeColors 返回徽章的底色、字色与同色系 hairline 描边。
// 描边取状态主色 20% 透明，对应原型 border-emerald-500/20 一类的写法。
func badgeColors(kind BadgeKind) (bg, fg, border color.NRGBA) {
	switch kind {
	case BadgeSuccess:
		return theme.ColorSuccessContainer, theme.ColorOnSuccessContainer, theme.WithAlpha(theme.ColorSuccess, 0x33)
	case BadgeWarning:
		return theme.ColorWarningContainer, theme.ColorOnWarningContainer, theme.WithAlpha(theme.ColorWarning, 0x33)
	case BadgeError:
		return theme.ColorErrorContainer, theme.ColorOnErrorContainer, theme.WithAlpha(theme.ColorError, 0x33)
	case BadgeInfo:
		return theme.ColorInfoContainer, theme.ColorOnInfoContainer, theme.WithAlpha(theme.ColorInfo, 0x33)
	default:
		return theme.ColorSurfaceContainerHigh, theme.ColorOnSurfaceVariant, theme.ColorOutlineVariant
	}
}
