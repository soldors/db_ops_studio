package ssh_terminal

import "image/color"

// ansiPalette 是 xterm 256 色板：0-15 采用与 UI 原型同源的
// Catppuccin Mocha 系配色，16-231 为标准 6x6x6 色立方，
// 232-255 为灰阶，均按公式生成。
var ansiPalette [256]color.NRGBA

func init() {
	base := []color.NRGBA{
		hex(0x45, 0x47, 0x5A), // 0  black (surface1)
		hex(0xF3, 0x8B, 0xA8), // 1  red
		hex(0xA6, 0xE3, 0xA1), // 2  green
		hex(0xF9, 0xE2, 0xAF), // 3  yellow
		hex(0x89, 0xB4, 0xFA), // 4  blue
		hex(0xF5, 0xC2, 0xE7), // 5  pink
		hex(0x94, 0xE2, 0xD5), // 6  teal
		hex(0xBA, 0xC2, 0xDE), // 7  white (subtext1)
		hex(0x58, 0x5B, 0x70), // 8  bright black (overlay0)
		hex(0xF3, 0x8B, 0xA8), // 9  bright red
		hex(0xA6, 0xE3, 0xA1), // 10 bright green
		hex(0xF9, 0xE2, 0xAF), // 11 bright yellow
		hex(0x89, 0xB4, 0xFA), // 12 bright blue
		hex(0xF5, 0xC2, 0xE7), // 13 bright pink
		hex(0x94, 0xE2, 0xD5), // 14 bright teal
		hex(0xA6, 0xAD, 0xC0), // 15 bright white (subtext0)
	}
	copy(ansiPalette[:16], base)

	// 16-231：6x6x6 色立方。
	steps := [6]uint8{0x00, 0x5F, 0x87, 0xAF, 0xD7, 0xFF}
	idx := 16
	for r := 0; r < 6; r++ {
		for g := 0; g < 6; g++ {
			for b := 0; b < 6; b++ {
				ansiPalette[idx] = color.NRGBA{R: steps[r], G: steps[g], B: steps[b], A: 0xFF}
				idx++
			}
		}
	}

	// 232-255：24 级灰阶。
	for i := 0; i < 24; i++ {
		v := uint8(8 + i*10)
		ansiPalette[232+i] = color.NRGBA{R: v, G: v, B: v, A: 0xFF}
	}
}

// paletteColor 返回 256 色板中的颜色（越界收敛到界内）。
func paletteColor(idx int) color.NRGBA {
	if idx < 0 {
		idx = 0
	}
	if idx > 255 {
		idx = 255
	}
	return ansiPalette[idx]
}

// SGR 加粗提亮系数：对基础色做线性增亮，视觉上近似亮色变体。
var boldLUT [256]uint8

func init() {
	for i := 0; i < 256; i++ {
		v := i*7/10 + i*3/10 + 55 // ≈ v + 55，封顶 255
		if v > 255 {
			v = 255
		}
		boldLUT[i] = uint8(v)
	}
}

// bolden 返回加粗渲染用的提亮色。
func bolden(c color.NRGBA) color.NRGBA {
	return color.NRGBA{R: boldLUT[c.R], G: boldLUT[c.G], B: boldLUT[c.B], A: 0xFF}
}

func hex(r, g, b uint8) color.NRGBA {
	return color.NRGBA{R: r, G: g, B: b, A: 0xFF}
}
