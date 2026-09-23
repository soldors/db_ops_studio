package ssh_terminal

import (
	"image/color"
	"math"
)

// termScheme 是 ANSI 0-15 的配色档位。终端按自己背景的明暗选档，
// 16-255（色立方 + 灰阶）是公式产物、两档共用——主流终端都不改写高 240 色。
type termScheme uint8

const (
	schemeDark termScheme = iota
	schemeLight
)

// lightSchemeLuminance 是选档阈值：背景相对亮度不低于它就用浅档色板。
// 两个内置终端表面分别是 #050608（0.003）与 #EFF2F7（0.86），落在两侧。
const lightSchemeLuminance = 0.45

// ansiBase 是两套 ANSI 基础色，槽位含义按终端惯例：
// 0 黑 1 红 2 绿 3 黄 4 蓝 5 品红 6 青 7 白，8-15 为对应的「亮色」。
//
// 深档沿用与 UI 原型同源的 Catppuccin Mocha 粉彩。那套颜色不能拿去配浅底：
// 它是为 #050608 调的，放到浅色终端表面 #EFF2F7 上，绿（#A6E3A1）和青
// （#94E2D5）的对比度掉到 1.2 以下，ls --color 的目录色、可执行文件色几乎看不见。
// 浅档因此取 UI 浅色板自己的强调色族（Error/Success/Warning/Primary/Purple/Cyan），
// 亮色档取同族 on-container 的深一档，于是终端里的红/蓝和界面上的徽标、状态色同色，
// 且除「亮黑=次要灰」外 16 档全部 ≥4.2:1。
//
// 浅档里「亮色」= 更深而非更亮：白底上更亮就是更看不见，
// 7/15 两档中性色同理压成中灰/深灰，宁可让 SGR 47 的白底变成灰底。
var ansiBase = [2][16]color.NRGBA{
	{ // schemeDark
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
	},
	{ // schemeLight
		hex(0x33, 0x41, 0x55), // 0  black  (slate-700)
		hex(0xDC, 0x26, 0x26), // 1  red    (Error)
		hex(0x04, 0x78, 0x57), // 2  green  (emerald-700)
		hex(0xB4, 0x53, 0x09), // 3  yellow (Warning)
		hex(0x25, 0x63, 0xEB), // 4  blue   (Primary)
		hex(0x7C, 0x3A, 0xED), // 5  magenta(Purple)
		hex(0x0E, 0x74, 0x90), // 6  cyan   (cyan-700)
		hex(0x64, 0x74, 0x8B), // 7  white  (slate-500)
		hex(0x94, 0xA3, 0xB8), // 8  bright black (固定 slate-400：终端 16 色是独立色表，此槽位有 ≥2.0 的显式豁免，不跟 theme.Outline 一起抬)
		hex(0x99, 0x1B, 0x1B), // 9  bright red   (OnErrorContainer)
		hex(0x06, 0x5F, 0x46), // 10 bright green (OnSuccessContainer)
		hex(0x92, 0x40, 0x0E), // 11 bright yellow(OnWarningContainer)
		hex(0x1E, 0x40, 0xAF), // 12 bright blue  (OnPrimaryContainer)
		hex(0x5B, 0x21, 0xB6), // 13 bright magenta(violet-800)
		hex(0x07, 0x59, 0x85), // 14 bright cyan  (OnInfoContainer)
		hex(0x47, 0x55, 0x69), // 15 bright white (OnSurfaceVariant)
	},
}

// cubePalette 是 xterm 的 16-255：前 216 个为 6x6x6 色立方，后 24 个为灰阶。
var cubePalette [240]color.NRGBA

func init() {
	steps := [6]uint8{0x00, 0x5F, 0x87, 0xAF, 0xD7, 0xFF}
	idx := 0
	for r := 0; r < 6; r++ {
		for g := 0; g < 6; g++ {
			for b := 0; b < 6; b++ {
				cubePalette[idx] = color.NRGBA{R: steps[r], G: steps[g], B: steps[b], A: 0xFF}
				idx++
			}
		}
	}
	for i := 0; i < 24; i++ {
		v := uint8(8 + i*10)
		cubePalette[216+i] = color.NRGBA{R: v, G: v, B: v, A: 0xFF}
	}
}

// color 返回该档位下索引对应的颜色（越界收敛到 0-255）。
func (s termScheme) color(idx int) color.NRGBA {
	if idx < 0 {
		idx = 0
	}
	if idx > 255 {
		idx = 255
	}
	if idx < 16 {
		return ansiBase[s][idx]
	}
	return cubePalette[idx-16]
}

// base16 返回该档的 0-15 基础表，主题切换时按它把已写入网格的颜色搬到新档。
func (s termScheme) base16() [16]color.NRGBA { return ansiBase[s] }

// schemeForBackground 按终端背景的明暗选出 ANSI 档位。
// 三种「SSH 终端背景」设置（跟随/深色/浅色）都会经这里，无需额外的配色开关。
func schemeForBackground(bg color.NRGBA) termScheme {
	if relativeLuminance(bg) >= lightSchemeLuminance {
		return schemeLight
	}
	return schemeDark
}

// relativeLuminance 是 WCAG 的相对亮度（sRGB 解码到线性光后加权求和）。
func relativeLuminance(c color.NRGBA) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 0xFF
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// boldLUT 是加粗时的逐通道变换：深档提亮（视觉上近似亮色变体），浅档压暗。
// 浅底只能压暗——沿用提亮会把本就没多少余量的绿/青洗成不可见。
var boldLUT [2][256]uint8

func init() {
	for i := 0; i < 256; i++ {
		v := i*7/10 + i*3/10 + 55 // ≈ v + 55，封顶 255
		if v > 255 {
			v = 255
		}
		boldLUT[0][i] = uint8(v)
		boldLUT[1][i] = uint8(i * 2 / 3)
	}
}

// bold 返回该档位下加粗文字的渲染色。
func (s termScheme) bold(c color.NRGBA) color.NRGBA {
	lut := &boldLUT[s]
	return color.NRGBA{R: lut[c.R], G: lut[c.G], B: lut[c.B], A: 0xFF}
}

func hex(r, g, b uint8) color.NRGBA {
	return color.NRGBA{R: r, G: g, B: b, A: 0xFF}
}
