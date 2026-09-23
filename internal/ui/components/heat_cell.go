package components

import (
	"image"
	"math"
	"strconv"
	"strings"

	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/theme"
)

// Heat 描述 DataGrid 中一个"数值 + 行内热力条"列的绘制参数。
// Max 是归一化上限，由使用方给出**固定量程**（<=0 时画空条）；按当前结果集
// 最大值归一会让每根条随新事件跳动，流式表因此不能那么算。
// Warn 是切换到琥珀告警档的阈值（<=0 表示不分级）；Unit 是数值后缀。
type Heat struct {
	Max  float64
	Warn float64
	Unit string
}

// DurationHeat 是耗时列的默认档位：1500ms 满格，>800ms 转琥珀告警档，
// 与原型 createOraRow 的 durationPct / durColor 规则一致。固定量程是为了
// 让流式刷新的柱长可比——按结果集最大值归一会让每根条随新事件跳动。
var DurationHeat = Heat{Max: 1500, Warn: 800, Unit: " ms"}

// heatMinRatio 是原型 Math.max(6, pct) 的最小可见柱宽。
const heatMinRatio = float32(0.06)

// ParseHeatValue 把单元格文本解析为热力条数值；千分位与空格会被忽略，
// 非数值文本（空串、"—" 等）返回 false，调用方退化为普通文本单元格。
func ParseHeatValue(text string) (float64, bool) {
	trimmed := strings.NewReplacer(",", "", " ", "").Replace(text)
	v, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// formatHeatValue 按原型样式渲染数值：整值加千分位，亚百位保留一位小数。
func formatHeatValue(value float64) string {
	whole := math.Trunc(value)
	digits := strconv.FormatInt(int64(math.Abs(whole)), 10)
	if value < 0 {
		digits = "-" + digits
	}
	var grouped strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(r)
	}
	if whole == value {
		return grouped.String()
	}
	frac := strconv.FormatFloat(value-whole, 'f', 1, 64)
	if strings.HasPrefix(frac, "-") {
		frac = frac[1:]
	}
	return grouped.String() + strings.TrimPrefix(frac, "0")
}

// heatFill 是热力条的两条判定，与绘制分开以便直接断言：填充比例夹在「最小可见柱」
// 与满格之间，warn 决定用主色还是琥珀档。Max<=0 时留空条——调用方给不出量程就不该画柱。
func heatFill(value float64, h Heat) (ratio float32, warn bool) {
	if h.Max > 0 {
		ratio = float32(value / h.Max)
		if ratio > 1 {
			ratio = 1
		}
		if ratio < heatMinRatio {
			ratio = heatMinRatio
		}
	}
	return ratio, h.Warn > 0 && value >= h.Warn
}

// HeatCell 绘制原型 w-28 h-5 的行内热力条：卡片底 + 1px 细描边 + 按比例填充，
// 等宽数字压在填充之上，数值刷新时不左右抖动。
func HeatCell(gtx gio.Context, th *theme.Theme, value float64, h Heat) gio.Dimensions {
	ratio, warn := heatFill(value, h)

	size := image.Pt(gtx.Dp(theme.HeatBarWidth), gtx.Dp(theme.HeatBarHeight))
	return RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant,
		gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min = size
			gtx.Constraints.Max = size
			// 内容在 RoundedBordered 的圆角 clip 内绘制，填充右端因此被自然裁齐。
			fill := theme.ColorPrimaryHeat
			if warn {
				fill = theme.ColorWarningHeat
			}
			FillRect(gtx, fill, image.Rect(0, 0, int(float32(size.X)*ratio), size.Y))

			lbl := material.Body1(th.Theme, formatHeatValue(value)+h.Unit)
			lbl.TextSize = theme.FontSmall
			lbl.Font = theme.CurrentEditorFont()
			lbl.MaxLines = 1
			lbl.Color = theme.ColorOnSurface
			if warn {
				lbl.Color = theme.ColorOnWarningContainer
				lbl.Font.Weight = font.Bold
			}
			return gio.Inset{Left: unit.Dp(theme.Pad6), Right: unit.Dp(theme.Pad4)}.Layout(gtx, lbl.Layout)
		})
}
