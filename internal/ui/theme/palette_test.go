package theme

import (
	"image/color"
	"math"
	"testing"
)

func TestSetModeSwitchesPalette(t *testing.T) {
	orig := CurrentMode()
	defer SetMode(orig)

	UseDark()
	dark := ColorSurface
	if !IsDark() {
		t.Fatalf("UseDark 后 IsDark() = false")
	}

	UseLight()
	if IsDark() {
		t.Fatalf("UseLight 后 IsDark() = true")
	}
	light := ColorSurface

	if dark == light {
		t.Fatalf("浅色 Surface 与深色 Surface 相同: %v", light)
	}
	if light != LightPalette().Surface {
		t.Fatalf("浅色 Surface = %v, 期望 %v", light, LightPalette().Surface)
	}

	// 切回深色后必须完整还原基线色板。
	UseDark()
	if ColorSurface != DarkPalette().Surface {
		t.Fatalf("切回深色后 Surface 未还原")
	}
	if ColorSurfaceContainerHighest != DarkPalette().SurfaceContainerHighest {
		t.Fatalf("切回深色后 SurfaceContainerHighest 未还原")
	}
	if ColorEditorSurface != DarkPalette().EditorSurface {
		t.Fatalf("切回深色后 EditorSurface 未还原")
	}
	if ColorTerminalSurface != DarkPalette().TerminalSurface {
		t.Fatalf("切回深色后 TerminalSurface 未还原")
	}
}

func TestTerminalSurfaceIsIndustrialBlack(t *testing.T) {
	dark := DarkPalette()
	light := LightPalette()

	wantDark := color.NRGBA{R: 0x05, G: 0x06, B: 0x08, A: 0xFF}
	if dark.TerminalSurface != wantDark {
		t.Fatalf("深色 TerminalSurface=%v，期望工业黑 %v", dark.TerminalSurface, wantDark)
	}
	if dark.TerminalSurface.R >= dark.Surface.R {
		t.Fatalf("终端表面应比窗口底色更暗一档，避免与编辑器同色: terminal=%v surface=%v", dark.TerminalSurface, dark.Surface)
	}
	// 浅色模式下的终端使用冷灰表面，不退化为纯白刺眼底。
	if light.TerminalSurface.A != 0xFF || light.TerminalSurface == (color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}) {
		t.Fatalf("浅色模式 TerminalSurface=%v，应为冷灰而非纯白", light.TerminalSurface)
	}
	if r := contrastRatio(light.OnSurface, light.TerminalSurface); r < 7 {
		t.Fatalf("浅色终端正文对比度 %.2f < 7", r)
	}
	if r := contrastRatio(dark.OnSurface, dark.TerminalSurface); r < 7 {
		t.Fatalf("深色终端正文对比度 %.2f < 7", r)
	}
}

// TestDefaultAccentKeepsBasePalette 锁定品牌基线：默认强调色 blue 必须与
// DarkPalette()/LightPalette() 逐字段一致，防止 accent.go 派生逻辑重新引入
// 旧版泛紫或让原型色值漂移。
func TestDefaultAccentKeepsBasePalette(t *testing.T) {
	if got := paletteOf(ModeDark, defaultAccent); got != DarkPalette() {
		t.Fatalf("深色默认色板被强调色派生改写:\ngot  %+v\nwant %+v", got, DarkPalette())
	}
	if got := paletteOf(ModeLight, defaultAccent); got != LightPalette() {
		t.Fatalf("浅色默认色板被强调色派生改写:\ngot  %+v\nwant %+v", got, LightPalette())
	}
}

// TestAccentSolidButtonsKeepReadableText 要求每个强调色的实心按钮底与
// OnPrimary 文字对比度不低于 WCAG AA 4.5:1。
func TestAccentSolidButtonsKeepReadableText(t *testing.T) {
	for name := range accentTones {
		for _, mode := range []Mode{ModeDark, ModeLight} {
			p := paletteOf(mode, name)
			if r := contrastRatio(p.OnPrimary, p.PrimarySolid); r < 4.5 {
				t.Fatalf("强调色 %s/%v 实心按钮对比度 %.2f < 4.5 (bg=%v fg=%v)",
					name, mode, r, p.PrimarySolid, p.OnPrimary)
			}
		}
	}
}

func contrastRatio(fg, bg color.NRGBA) float64 {
	r := (lum(fg) + 0.05) / (lum(bg) + 0.05)
	if r < 1 {
		r = 1 / r
	}
	return r
}

func lum(c color.NRGBA) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

func TestDerivedColorsFollowMode(t *testing.T) {
	orig := CurrentMode()
	defer SetMode(orig)

	UseLight()
	lp := LightPalette()
	if ColorScrimDialog != lp.ScrimDialog || ColorHoverControl != lp.HoverControl ||
		ColorPrimaryHighlight != lp.PrimaryHighlight || ColorTextSelection != lp.TextSelection ||
		ColorWarningContainer != lp.WarningContainer {
		t.Fatalf("浅色派生色未随模式切换")
	}

	UseDark()
	dp := DarkPalette()
	if ColorScrimDialog != dp.ScrimDialog || ColorHoverControl != dp.HoverControl ||
		ColorPrimaryHighlight != dp.PrimaryHighlight || ColorTextSelection != dp.TextSelection ||
		ColorWarningContainer != dp.WarningContainer {
		t.Fatalf("深色派生色未随模式切换")
	}
}

func TestSetModeInvalidFallsBackToDark(t *testing.T) {
	orig := CurrentMode()
	defer SetMode(orig)

	SetMode(Mode(99))
	if CurrentMode() != ModeDark {
		t.Fatalf("非法 Mode 未回退为 ModeDark")
	}
}
