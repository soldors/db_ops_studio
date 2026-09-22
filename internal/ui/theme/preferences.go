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
	// cjkTextFallback 追加在每条字族查询的末尾。Consolas、monospace 这类不含汉字的字族
	// 会让 fontscan 自己找一个中文字体，中文 Windows 上给的是 SimSun——go-text 的
	// ParseTTC 会把集合里每个面都 NewFont 一遍、而 NewFont 一次性解析整张 glyf，
	// 于是 17.5MB 的 simsun.ttc 变成 ~35MB 常驻（探针实测，且永不归还）。补一个
	// 界面侧已经驻留的名字就免掉这一笔。必须是带 "UI" 的那个：写成 "Microsoft YaHei"
	// 会落到 msyh.ttc 的第 0 面，同一个文件再解析一遍，反而多花 36.8MB。
	cjkTextFallback = "Microsoft YaHei UI"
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

// TypefaceWithCJKFallback 把一个字族拼成带汉字兜底的查询：排在第一位的始终是用户要的那个，
// 拉丁字符用的字体因此完全不变，只有前面的族都盖不住某个字形时才轮到雅黑。
// 可重复调用——已经带兜底的字符串不会再追加一次。
func TypefaceWithCJKFallback(family string) font.Typeface {
	if family = strings.TrimSpace(family); family == "" {
		family = defaultEditorTypeface
	}
	if strings.Contains(strings.ToLower(family), strings.ToLower(cjkTextFallback)) {
		return font.Typeface(family)
	}
	return font.Typeface(family + ", " + cjkTextFallback)
}

// CurrentEditorFont 返回当前编辑器字体。
func CurrentEditorFont() font.Font {
	return font.Font{
		Typeface: TypefaceWithCJKFallback(currentEditorTypeface),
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
