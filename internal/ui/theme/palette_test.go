package theme

import "testing"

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
