package theme

import "image/color"

// M3 暗色高信息密度体系色板。
// 基准：Material Design 3 Dark Scheme (Baseline)，取值与 /doc/index.html 原型完全一致。
var (
	ColorSurface                 = color.NRGBA{R: 0x14, G: 0x12, B: 0x18, A: 0xFF} // #141218
	ColorSurfaceContainerLow     = color.NRGBA{R: 0x1D, G: 0x1B, B: 0x20, A: 0xFF} // #1D1B20
	ColorSurfaceContainer        = color.NRGBA{R: 0x21, G: 0x1F, B: 0x26, A: 0xFF} // #211F26
	ColorSurfaceContainerHigh    = color.NRGBA{R: 0x2B, G: 0x29, B: 0x30, A: 0xFF} // #2B2930
	ColorSurfaceContainerHighest = color.NRGBA{R: 0x36, G: 0x34, B: 0x3B, A: 0xFF} // #36343B
	ColorPrimary                 = color.NRGBA{R: 0xD0, G: 0xBC, B: 0xFF, A: 0xFF} // #D0BCFF
	ColorOnPrimary               = color.NRGBA{R: 0x38, G: 0x1E, B: 0x72, A: 0xFF} // #381E72
	ColorPrimaryContainer        = color.NRGBA{R: 0x4F, G: 0x37, B: 0x8B, A: 0xFF} // #4F378B
	ColorOnPrimaryContainer      = color.NRGBA{R: 0xEA, G: 0xDD, B: 0xFF, A: 0xFF} // #EADDFF
	ColorSecondaryContainer      = color.NRGBA{R: 0x4A, G: 0x44, B: 0x58, A: 0xFF} // #4A4458
	ColorOnSecondaryContainer    = color.NRGBA{R: 0xE8, G: 0xDE, B: 0xF8, A: 0xFF} // #E8DEF8
	ColorOutline                 = color.NRGBA{R: 0x93, G: 0x8F, B: 0x99, A: 0xFF} // #938F99
	ColorOutlineVariant          = color.NRGBA{R: 0x49, G: 0x45, B: 0x4F, A: 0xFF} // #49454F
	ColorOnSurface               = color.NRGBA{R: 0xE6, G: 0xE1, B: 0xE5, A: 0xFF} // #E6E1E5
	ColorOnSurfaceVariant        = color.NRGBA{R: 0xCA, G: 0xC4, B: 0xD0, A: 0xFF} // #CAC4D0
	ColorSuccess                 = color.NRGBA{R: 0xA6, G: 0xE3, B: 0xA1, A: 0xFF} // #A6E3A1
	ColorSuccessContainer        = color.NRGBA{R: 0x1E, G: 0x46, B: 0x20, A: 0xFF} // #1E4620
	ColorOnSuccessContainer      = color.NRGBA{R: 0xC8, G: 0xE6, B: 0xC9, A: 0xFF} // #C8E6C9
	ColorWarning                 = color.NRGBA{R: 0xFF, G: 0xD9, B: 0x66, A: 0xFF} // #FFD966
	ColorError                   = color.NRGBA{R: 0xF2, G: 0xB8, B: 0xB5, A: 0xFF} // #F2B8B5
	ColorErrorContainer          = color.NRGBA{R: 0x8C, G: 0x1D, B: 0x18, A: 0xFF} // #8C1D18
	ColorOnErrorContainer        = color.NRGBA{R: 0xF9, G: 0xDE, B: 0xDC, A: 0xFF} // #F9DEDC
	ColorInfo                    = color.NRGBA{R: 0x89, G: 0xB4, B: 0xFA, A: 0xFF} // #89B4FA
)
