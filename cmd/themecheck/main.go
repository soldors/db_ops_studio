// Command themecheck 用 gpu/headless 离屏渲染主窗口 Shell，
// 采样关键区域像素并对照当前主题色板，验证深/浅主题真实渲染结果。
// 仅用于开发验证，不属于交付产物。
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	"gioui.org/app"
	"gioui.org/gpu/headless"
	"gioui.org/op"
	"gioui.org/unit"

	applayout "db_ops_studio/internal/ui/layout"
	"db_ops_studio/internal/ui/theme"
)

func hx(c color.NRGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func renderShell(mode theme.Mode) *image.RGBA {
	theme.SetMode(mode)
	w, err := headless.NewWindow(1180, 760)
	if err != nil {
		fmt.Println("FATAL: headless NewWindow:", err)
		os.Exit(1)
	}
	defer w.Release()

	th := theme.New()
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(1180, 760), Metric: unit.Metric{}}
	gtx := app.NewContext(&ops, e)
	shell := applayout.NewShell()
	shell.Layout(gtx, th)

	if err := w.Frame(&ops); err != nil {
		fmt.Println("FATAL: headless Frame:", err)
		os.Exit(1)
	}
	img := image.NewRGBA(image.Rect(0, 0, 1180, 760))
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL: headless Screenshot:", err)
		os.Exit(1)
	}
	return img
}

func check(img *image.RGBA, name string, x, y int, wantHex string) {
	c := img.RGBAAt(x, y)
	got := fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
	var w struct{ R, G, B uint8 }
	fmt.Sscanf(wantHex, "#%02X%02X%02X", &w.R, &w.G, &w.B)
	ok := abs(int(c.R)-int(w.R)) <= 2 && abs(int(c.G)-int(w.G)) <= 2 && abs(int(c.B)-int(w.B)) <= 2
	status := "PASS"
	if !ok {
		status = "FAIL"
	}
	fmt.Printf("[%s] %-10s (%4d,%3d) got=%s want=%s\n", status, name, x, y, got, wantHex)
}

func save(dir, name string, img image.Image) {
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		return
	}
	defer f.Close()
	_ = png.Encode(f, img)
}

func main() {
	outDir := os.TempDir()

	// ---- 深色 ----
	dark := renderShell(theme.ModeDark)
	dp := theme.DarkPalette()
	check(dark, "titlebar", 295, 18, hx(dp.SurfaceContainerLow))
	check(dark, "nav-rail", 32, 418, hx(dp.SurfaceContainerLow))
	check(dark, "statusbar", 590, 746, hx(dp.SurfaceContainerLow))
	check(dark, "workspace", 1172, 266, hx(dp.Surface))
	check(dark, "card", 200, 300, hx(dp.SurfaceContainer))
	save(outDir, "themecheck-dark.png", dark)

	// ---- 浅色 ----
	light := renderShell(theme.ModeLight)
	lp := theme.LightPalette()
	check(light, "titlebar", 295, 18, hx(lp.SurfaceContainerLow))
	check(light, "nav-rail", 32, 418, hx(lp.SurfaceContainerLow))
	check(light, "statusbar", 590, 746, hx(lp.SurfaceContainerLow))
	check(light, "workspace", 1172, 266, hx(lp.Surface))
	check(light, "card", 200, 300, hx(lp.SurfaceContainer))
	save(outDir, "themecheck-light.png", light)

	fmt.Println("done, png saved to", outDir)
}
