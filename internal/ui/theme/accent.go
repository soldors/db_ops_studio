package theme

import (
	"image/color"
	"strings"
)

// accentTone 是一个强调色在各模式下的完整取值组：
//   - dark/light：品牌主色（图标、边框、激活标记、图表描边）
//   - darkSolid：实心主按钮底色，必须保证 OnPrimary 白字达到 WCAG AA
//   - container/onContainer：品牌色调容器与其中文字（徽章、激活导航底）
type accentTone struct {
	dark      color.NRGBA
	darkSolid color.NRGBA
	light     color.NRGBA

	darkContainer    color.NRGBA
	darkOnContainer  color.NRGBA
	lightContainer   color.NRGBA
	lightOnContainer color.NRGBA
}

// accentTones 与重构原型 complete_suite.html 的 Tailwind 色阶一一对应：
// 深色取 500 档、实心取 600 档、容器取 900/100 档；默认强调色为 blue（#3B82F6）。
var accentTones = map[string]accentTone{
	"blue": {
		dark:             color.NRGBA{R: 0x3B, G: 0x82, B: 0xF6, A: 0xFF},
		darkSolid:        color.NRGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0xFF},
		light:            color.NRGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0xFF},
		darkContainer:    color.NRGBA{R: 0x1E, G: 0x3A, B: 0x5F, A: 0xFF},
		darkOnContainer:  color.NRGBA{R: 0x60, G: 0xA5, B: 0xFA, A: 0xFF},
		lightContainer:   color.NRGBA{R: 0xDB, G: 0xEA, B: 0xFE, A: 0xFF},
		lightOnContainer: color.NRGBA{R: 0x1E, G: 0x40, B: 0xAF, A: 0xFF},
	},
	"teal": {
		dark:             color.NRGBA{R: 0x06, G: 0xB6, B: 0xD4, A: 0xFF},
		darkSolid:        color.NRGBA{R: 0x0E, G: 0x74, B: 0x90, A: 0xFF},
		light:            color.NRGBA{R: 0x0E, G: 0x74, B: 0x90, A: 0xFF},
		darkContainer:    color.NRGBA{R: 0x0A, G: 0x2E, B: 0x38, A: 0xFF},
		darkOnContainer:  color.NRGBA{R: 0x67, G: 0xE8, B: 0xF9, A: 0xFF},
		lightContainer:   color.NRGBA{R: 0xCF, G: 0xFA, B: 0xFE, A: 0xFF},
		lightOnContainer: color.NRGBA{R: 0x15, G: 0x5E, B: 0x75, A: 0xFF},
	},
	"green": {
		dark:             color.NRGBA{R: 0x10, G: 0xB9, B: 0x81, A: 0xFF},
		darkSolid:        color.NRGBA{R: 0x04, G: 0x78, B: 0x57, A: 0xFF},
		light:            color.NRGBA{R: 0x04, G: 0x78, B: 0x57, A: 0xFF},
		darkContainer:    color.NRGBA{R: 0x0F, G: 0x2E, B: 0x23, A: 0xFF},
		darkOnContainer:  color.NRGBA{R: 0x6E, G: 0xE7, B: 0xB7, A: 0xFF},
		lightContainer:   color.NRGBA{R: 0xD1, G: 0xFA, B: 0xE5, A: 0xFF},
		lightOnContainer: color.NRGBA{R: 0x06, G: 0x5F, B: 0x46, A: 0xFF},
	},
	"orange": {
		dark:             color.NRGBA{R: 0xF5, G: 0x9E, B: 0x0B, A: 0xFF},
		darkSolid:        color.NRGBA{R: 0xB4, G: 0x53, B: 0x09, A: 0xFF},
		light:            color.NRGBA{R: 0xB4, G: 0x53, B: 0x09, A: 0xFF},
		darkContainer:    color.NRGBA{R: 0x33, G: 0x24, B: 0x0A, A: 0xFF},
		darkOnContainer:  color.NRGBA{R: 0xFC, G: 0xD3, B: 0x4D, A: 0xFF},
		lightContainer:   color.NRGBA{R: 0xFE, G: 0xF3, B: 0xC7, A: 0xFF},
		lightOnContainer: color.NRGBA{R: 0x92, G: 0x40, B: 0x0E, A: 0xFF},
	},
	"rose": {
		dark:             color.NRGBA{R: 0xFB, G: 0x71, B: 0x85, A: 0xFF},
		darkSolid:        color.NRGBA{R: 0xE1, G: 0x1D, B: 0x48, A: 0xFF},
		light:            color.NRGBA{R: 0xBE, G: 0x12, B: 0x3C, A: 0xFF},
		darkContainer:    color.NRGBA{R: 0x3B, G: 0x11, B: 0x19, A: 0xFF},
		darkOnContainer:  color.NRGBA{R: 0xFD, G: 0xA4, B: 0xAF, A: 0xFF},
		lightContainer:   color.NRGBA{R: 0xFF, G: 0xE4, B: 0xE6, A: 0xFF},
		lightOnContainer: color.NRGBA{R: 0x9F, G: 0x12, B: 0x39, A: 0xFF},
	},
	"purple": {
		dark:             color.NRGBA{R: 0xA7, G: 0x8B, B: 0xFA, A: 0xFF},
		darkSolid:        color.NRGBA{R: 0x7C, G: 0x3A, B: 0xED, A: 0xFF},
		light:            color.NRGBA{R: 0x6D, G: 0x28, B: 0xD9, A: 0xFF},
		darkContainer:    color.NRGBA{R: 0x24, G: 0x1A, B: 0x45, A: 0xFF},
		darkOnContainer:  color.NRGBA{R: 0xC4, G: 0xB5, B: 0xFD, A: 0xFF},
		lightContainer:   color.NRGBA{R: 0xED, G: 0xE9, B: 0xFE, A: 0xFF},
		lightOnContainer: color.NRGBA{R: 0x5B, G: 0x21, B: 0xB6, A: 0xFF},
	},
}

const defaultAccent = "blue"

func normalizeAccent(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "purple":
		return "purple"
	case "teal":
		return "teal"
	case "green":
		return "green"
	case "orange":
		return "orange"
	case "rose":
		return "rose"
	default:
		return defaultAccent
	}
}

func accentToneOf(accent string) accentTone {
	return accentTones[normalizeAccent(accent)]
}

// AccentColor 返回强调色的主色档（图标/边框/激活标记）。
func AccentColor(mode Mode, accent string) color.NRGBA {
	tone := accentToneOf(accent)
	if mode == ModeLight {
		return tone.light
	}
	return tone.dark
}

// AccentSolidColor 返回实心主按钮底色档，保证白字对比度达标。
func AccentSolidColor(mode Mode, accent string) color.NRGBA {
	tone := accentToneOf(accent)
	if mode == ModeLight {
		return tone.light
	}
	return tone.darkSolid
}

// paletteOf 在基础色板上替换品牌色族，其余语义色（表面/状态/边框/中性容器）
// 保持不变：SecondaryContainer 始终是中性容器，需要品牌调的地方用 PrimaryContainer。
func paletteOf(m Mode, accent string) Palette {
	p := basePaletteOf(m)
	if accent == defaultAccent {
		// 默认强调色即色板基线：直接返回，避免派生近似造成色值漂移。
		return p
	}
	tone := accentToneOf(accent)

	primary, solid, container, onContainer := tone.dark, tone.darkSolid, tone.darkContainer, tone.darkOnContainer
	hl, subtle, selected, heat, sel := uint8(0x29), uint8(0x1A), uint8(0x3D), uint8(0x4D), uint8(0x99)
	if m == ModeLight {
		primary, solid, container, onContainer = tone.light, tone.light, tone.lightContainer, tone.lightOnContainer
		hl, subtle, selected, heat, sel = 0x1F, 0x14, 0x33, 0x33, 0x59
	}

	p.Primary = primary
	p.PrimarySolid = solid
	p.PrimaryBorder = WithAlpha(primary, 0x4D)
	p.OnPrimary = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	p.PrimaryContainer = container
	p.OnPrimaryContainer = onContainer
	p.PrimaryHighlight = WithAlpha(primary, hl)
	p.PrimarySubtle = WithAlpha(primary, subtle)
	p.PrimarySelected = WithAlpha(primary, selected)
	p.PrimaryHeat = WithAlpha(primary, heat)
	p.TextSelection = WithAlpha(solid, sel)
	return p
}
