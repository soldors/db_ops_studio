package theme

import (
	"gioui.org/font"
	"gioui.org/text"
	"gioui.org/unit"
	"strings"
)

const (
	defaultUIScale = float32(1)
	defaultDensity = "comfortable"
	// Normal application controls use a shared sans-serif family with Windows
	// CJK fallbacks so mixed Chinese and Latin text keeps one visual style.
	defaultUIFontTypeface = "Segoe UI, Microsoft YaHei UI, Microsoft YaHei, sans-serif"
	defaultEditorTypeface = "Consolas"
	defaultEditorFontSize = float32(12.5)
	densityCompactFactor  = float32(0.92)
	densitySpaciousFactor = float32(1.08)
)

var (
	currentAccent           = defaultAccent
	currentUIScale          = defaultUIScale
	currentDensity          = defaultDensity
	currentEditorTypeface   = defaultEditorTypeface
	currentEditorFontSize   = defaultEditorFontSize
	currentEditorAutoIndent = true
	currentEditorWordWrap   = false
)

// ApplyPreferences 批量应用运行时偏好并立即同步当前配色。
func ApplyPreferences(mode Mode, accent string, uiScale float32, density, editorFont string, editorFontSize float32, autoIndent, wordWrap bool) {
	if mode != ModeDark && mode != ModeLight {
		mode = ModeDark
	}
	currentMode = mode
	currentAccent = normalizeAccent(accent)
	SetUIScale(uiScale)
	SetDensity(density)
	SetEditorFont(editorFont)
	SetEditorFontSize(editorFontSize)
	SetEditorAutoIndent(autoIndent)
	SetEditorWordWrap(wordWrap)
	applyPalette(paletteOf(currentMode, currentAccent))
}

// CurrentAccent 返回当前强调色方案。
func CurrentAccent() string { return currentAccent }

// SetAccent 切换强调色并立即生效。
func SetAccent(accent string) {
	currentAccent = normalizeAccent(accent)
	applyCurrentPalette()
}

func applyCurrentPalette() {
	applyPalette(paletteOf(currentMode, currentAccent))
}

// CurrentUIScale 返回界面缩放倍数。
func CurrentUIScale() float32 { return currentUIScale }

// SetUIScale 设置界面缩放倍数。
func SetUIScale(scale float32) {
	if scale <= 0 {
		scale = defaultUIScale
	}
	currentUIScale = scale
}

// CurrentDensity 返回界面密度。
func CurrentDensity() string { return currentDensity }

// SetDensity 设置界面密度。
func SetDensity(density string) {
	switch density {
	case "compact", "spacious":
		currentDensity = density
	default:
		currentDensity = defaultDensity
	}
}

// CurrentDensityFactor 返回界面密度对应的缩放因子。
func CurrentDensityFactor() float32 {
	switch currentDensity {
	case "compact":
		return densityCompactFactor
	case "spacious":
		return densitySpaciousFactor
	default:
		return 1
	}
}

// ScaleMetrics 按当前偏好换算一帧的度量，供根布局调用。
//
// 密度只压缩间距（PxPerDp），界面缩放同时压缩间距与字号（PxPerSp）：unit 层用
// math.Round 把 sp 落成整像素并直接当作 PxPerEm，所以密度因子一旦乘进 PxPerSp，
// 整条字号阶梯会集体掉一档（表格 12px→11px、编辑器 13px→12px），小字号中文直接发虚。
func ScaleMetrics(m unit.Metric) unit.Metric {
	scale := currentUIScale
	if scale <= 0 {
		scale = defaultUIScale
	}
	m.PxPerDp *= scale * CurrentDensityFactor()
	m.PxPerSp *= scale
	return m
}

// CurrentEditorFont 返回当前编辑器字体。
func CurrentEditorFont() font.Font {
	return font.Font{
		Typeface: font.Typeface(currentEditorTypeface),
		Style:    font.Regular,
		Weight:   font.Normal,
	}
}

// CurrentUIFont 返回按钮、标签和普通单行输入框使用的界面字体。
// 代码编辑器仍使用 CurrentEditorFont 的可配置等宽字体。
func CurrentUIFont() font.Font {
	return font.Font{
		Typeface: font.Typeface(defaultUIFontTypeface),
		Style:    font.Regular,
		Weight:   font.Normal,
	}
}

// SetEditorFont 设置编辑器字体。
func SetEditorFont(typeface string) {
	if typeface = strings.TrimSpace(typeface); typeface == "" {
		typeface = defaultEditorTypeface
	}
	currentEditorTypeface = typeface
}

// CurrentEditorTextSize 返回编辑器字号。
func CurrentEditorTextSize() unit.Sp { return unit.Sp(currentEditorFontSize) }

// SetEditorFontSize 设置编辑器字号。
func SetEditorFontSize(size float32) {
	if size <= 0 {
		size = defaultEditorFontSize
	}
	currentEditorFontSize = size
}

// CurrentEditorLineHeight 返回编辑器行高。
func CurrentEditorLineHeight() unit.Sp {
	return unit.Sp(currentEditorFontSize * 1.2)
}

// CurrentEditorAutoIndent 报告是否启用自动缩进。
func CurrentEditorAutoIndent() bool { return currentEditorAutoIndent }

// SetEditorAutoIndent 设置自动缩进。
func SetEditorAutoIndent(enabled bool) { currentEditorAutoIndent = enabled }

// CurrentEditorWordWrap 报告是否启用自动换行。
func CurrentEditorWordWrap() bool { return currentEditorWordWrap }

// SetEditorWordWrap 设置自动换行。
func SetEditorWordWrap(enabled bool) { currentEditorWordWrap = enabled }

// CurrentEditorWrapPolicy 返回编辑器换行策略。
func CurrentEditorWrapPolicy() text.WrapPolicy {
	if currentEditorWordWrap {
		return text.WrapWords
	}
	return text.WrapHeuristically
}
