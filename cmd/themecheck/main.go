// Command themecheck 用 gpu/headless 离屏渲染主窗口 Shell，
// 采样关键区域像素并对照当前主题色板，验证深/浅主题真实渲染结果；
// 同时导出 8 个模块的整窗截图，供与 HTML 原型逐屏比对。
// 仅用于开发验证，不属于交付产物。
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/app"
	"gioui.org/gpu/headless"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/components"
	applayout "db_ops_studio/internal/ui/layout"
	"db_ops_studio/internal/ui/theme"
)

const (
	screenW = 1180
	screenH = 760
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

var failures int

// render 复用同一个 headless 窗口与 Shell 实例渲染一帧并回读像素。
func render(w *headless.Window, shell *applayout.Shell, th *theme.Theme, mode theme.Mode, active applayout.ModuleID) *image.RGBA {
	// 模块视图初始化时会按持久化偏好覆写全局配色，因此每帧布局前重设模式。
	theme.SetMode(mode)
	shell.Active = active
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(screenW, screenH), Metric: unit.Metric{}}
	gtx := app.NewContext(&ops, e)
	shell.Layout(gtx, th)

	if err := w.Frame(&ops); err != nil {
		fmt.Println("FATAL: headless Frame:", err)
		os.Exit(1)
	}
	img := image.NewRGBA(image.Rect(0, 0, screenW, screenH))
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
		failures++
	}
	fmt.Printf("[%s] %-10s (%4d,%3d) got=%s want=%s\n", status, name, x, y, got, wantHex)
}

func hexAt(img *image.RGBA, x, y int) string {
	c := img.RGBAAt(x, y)
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// checkDiffers 断言该像素不等于给定颜色。半透明叠加（热力条填充、选中行底）
// 在 Gio 中按线性光合成，结果十六进制无法预先算准，只能验证"确实画上了"。
func checkDiffers(img *image.RGBA, name string, x, y int, notHex string) {
	got := hexAt(img, x, y)
	status := "PASS"
	if got == notHex {
		status = "FAIL"
		failures++
	}
	fmt.Printf("[%s] %-10s (%4d,%3d) got=%s want!=%s\n", status, name, x, y, got, notHex)
}

// renderGrid 用原型样例数据单独渲染一张跟踪表，验证行内热力条、
// 选中行 3px 品牌条与等宽数值列的真实渲染结果。
func renderGrid(w *headless.Window, th *theme.Theme) *image.RGBA {
	heat := components.DurationHeat
	cols := []components.Column{
		{Title: "#", Width: unit.Dp(40)},
		{Title: "时间", Width: unit.Dp(96), Mono: true},
		{Title: "事件类型", Width: unit.Dp(128)},
		{Title: "状态", Width: unit.Dp(80)},
		{Title: "耗时(ms)", Width: unit.Dp(144), Heat: &heat},
		{Title: "逻辑读", Width: unit.Dp(112), Mono: true},
		{Title: "SQL 语句 / 错误信息概要", Flex: 1},
	}
	rows := []components.Row{
		{Cells: []string{"1", "10:14:02.102", "SQL:BatchCompleted", "OK", "18", "142", "SELECT TOP 1 balance FROM dbo.wallets WHERE user_id = 9021;"}},
		{Cells: []string{"2", "10:14:03.480", "Lock:Deadlock", "DEADLOCK", "1240", "32400", "UPDATE dbo.inventory SET reserved_stock = reserved_stock + 1"}, Selected: true},
		{Cells: []string{"3", "10:14:04.020", "RPC:Completed", "OK", "812.5", "9120", "EXEC dbo.sp_who @onlyactive = 1"}},
	}
	grid := components.NewDataGrid(cols, rows)

	theme.SetMode(theme.ModeDark)
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(screenW, screenH), Metric: unit.Metric{}}
	gtx := app.NewContext(&ops, e)
	components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Top: unit.Dp(20), Left: unit.Dp(20), Right: unit.Dp(20)}.Layout(gtx,
			func(gtx gio.Context) gio.Dimensions { return grid.Layout(gtx, th) })
	})

	if err := w.Frame(&ops); err != nil {
		fmt.Println("FATAL: headless Frame(grid):", err)
		os.Exit(1)
	}
	img := image.NewRGBA(image.Rect(0, 0, screenW, screenH))
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL: headless Screenshot(grid):", err)
		os.Exit(1)
	}
	return img
}

// renderAutoGrid 用一批宽度差异极大的模拟结果集渲染自适应列，验证"短列落到下限、
// 长列停在上限并由省略号截断"的几何结果。表格分隔线正好画到列宽之和，
// 因此可以按像素核对右端，而不必依赖字体的具体度量。
func renderAutoGrid(w *headless.Window, th *theme.Theme) *image.RGBA {
	cols := []components.Column{
		{Title: "#", Width: unit.Dp(40), Mono: true},
		{Title: "s"},
		{Title: "remark"},
	}
	rows := []components.Row{
		{Cells: []string{"1", "a", "备注备注备注" + strings.Repeat("很长的说明文本", 60)}},
		{Cells: []string{"2", "b", "短"}},
	}
	grid := components.NewDataGrid(cols, rows)

	theme.SetMode(theme.ModeDark)
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(screenW, screenH), Metric: unit.Metric{}}
	gtx := app.NewContext(&ops, e)
	components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return grid.Layout(gtx, th)
	})

	if err := w.Frame(&ops); err != nil {
		fmt.Println("FATAL: headless Frame(autofit):", err)
		os.Exit(1)
	}
	img := image.NewRGBA(image.Rect(0, 0, screenW, screenH))
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL: headless Screenshot(autofit):", err)
		os.Exit(1)
	}
	return img
}

// hasPrimaryInk 报告矩形 [x0,x1)×[y0,y1) 内是否存在主色笔画。
// 不能按 #3B82F6 精确比对：10sp 的表头字形笔画只有一两个像素宽，抗锯齿后最饱和的
// 采样点大约是 #326fd4，永远碰不到容差 ±2。这里改用色相主导判据，而未排序表头的
// Outline 灰 #475569 连同它向背景的淡出（蓝减红不超过 34）都进不来。
func hasPrimaryInk(img *image.RGBA, x0, x1, y0, y1 int) bool {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if int(c.B) > int(c.R)+50 && int(c.B) > int(c.G)+30 {
				return true
			}
		}
	}
	return false
}

// renderSortGrid 单独渲染一张排序 + 分页的结果表：4 行、每页 2 行、按序号列升序。
// 布局不带内缩，表头与分页条的坐标可直接由 token 推出。被排序的列特意选最窄的
// 40dp 序号列：箭头要在标题已经排满的情况下仍然画得出来。
func renderSortGrid(w *headless.Window, th *theme.Theme, sorted bool) *image.RGBA {
	cols := []components.Column{
		{Title: "#", Width: unit.Dp(40), Mono: true, Sortable: true},
		{Title: "名称", Flex: 1, Sortable: true},
		{Title: "耗时(ms)", Width: unit.Dp(144), Heat: &components.DurationHeat, Sortable: true},
	}
	rows := []components.Row{
		{Cells: []string{"1", "wallets", "18"}},
		{Cells: []string{"2", "inventory", "1240"}, Selected: true},
		{Cells: []string{"3", "orders", "812.5"}},
		{Cells: []string{"4", "sessions", "7"}},
	}
	grid := components.NewDataGrid(cols, rows)
	grid.PageSize = 2
	if sorted {
		grid.SetSort(0, true)
	}

	theme.SetMode(theme.ModeDark)
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(screenW, screenH), Metric: unit.Metric{}}
	gtx := app.NewContext(&ops, e)
	components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return grid.Layout(gtx, th)
	})

	if err := w.Frame(&ops); err != nil {
		fmt.Println("FATAL: headless Frame(sort):", err)
		os.Exit(1)
	}
	img := image.NewRGBA(image.Rect(0, 0, screenW, screenH))
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL: headless Screenshot(sort):", err)
		os.Exit(1)
	}
	return img
}

// rightmostAt 在一行上从右往左找第一个接近 wantHex 的像素，返回其横坐标；找不到返回 -1。
func rightmostAt(img *image.RGBA, y, fromX int, wantHex string) int {
	var want struct{ R, G, B uint8 }
	fmt.Sscanf(wantHex, "#%02X%02X%02X", &want.R, &want.G, &want.B)
	for x := fromX; x >= 0; x-- {
		c := img.RGBAAt(x, y)
		if abs(int(c.R)-int(want.R)) <= 2 && abs(int(c.G)-int(want.G)) <= 2 && abs(int(c.B)-int(want.B)) <= 2 {
			return x
		}
	}
	return -1
}

// leftmostAt 从 fromX 向右找第一个接近 wantHex 的像素，返回其横坐标；找不到返回 -1。
func leftmostAt(img *image.RGBA, y, fromX int, wantHex string) int {
	var want struct{ R, G, B uint8 }
	fmt.Sscanf(wantHex, "#%02X%02X%02X", &want.R, &want.G, &want.B)
	for x := fromX; x < img.Bounds().Dx(); x++ {
		c := img.RGBAAt(x, y)
		if abs(int(c.R)-int(want.R)) <= 2 && abs(int(c.G)-int(want.G)) <= 2 && abs(int(c.B)-int(want.B)) <= 2 {
			return x
		}
	}
	return -1
}

// rightmostBright 在 [0, x1) 内从右往左找第一个笔画色像素（平均通道 >0x70），
// 用于定位一行里最靠右的图标/文字；面板底与色带底的平均通道 <0x20，不会误判。
func rightmostBright(img *image.RGBA, y, x1 int) int {
	for x := x1 - 1; x >= 0; x-- {
		c := img.RGBAAt(x, y)
		if int(c.R)+int(c.G)+int(c.B) > 3*0x70 {
			return x
		}
	}
	return -1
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

	w, err := headless.NewWindow(screenW, screenH)
	if err != nil {
		fmt.Println("FATAL: headless NewWindow:", err)
		os.Exit(1)
	}
	defer w.Release()

	th := theme.New()
	shell := applayout.NewShell()

	// ---- 深色骨架采样 ----
	dark := render(w, shell, th, theme.ModeDark, applayout.ModuleHome)
	dp := theme.DarkPalette()
	check(dark, "titlebar", 295, 18, hx(dp.SurfaceContainerLow))
	check(dark, "tb-border", 295, 39, hx(dp.OutlineVariant))
	check(dark, "nav-rail", 32, 418, hx(dp.SurfaceContainerLow))
	check(dark, "nav-border", 51, 418, hx(dp.OutlineVariant))
	check(dark, "sb-border", 590, 736, hx(dp.OutlineVariant))
	check(dark, "statusbar", 590, 746, hx(dp.SurfaceContainerLow))
	check(dark, "sb-fill", 590, 759, hx(dp.SurfaceContainerLow))
	check(dark, "workspace", 1172, 266, hx(dp.Surface))
	check(dark, "card", 250, 160, hx(dp.SurfaceContainer))
	save(outDir, "themecheck-dark.png", dark)

	// ---- 浅色骨架采样 ----
	light := render(w, shell, th, theme.ModeLight, applayout.ModuleHome)
	lp := theme.LightPalette()
	check(light, "titlebar", 295, 18, hx(lp.SurfaceContainerLow))
	check(light, "tb-border", 295, 39, hx(lp.OutlineVariant))
	check(light, "nav-rail", 32, 418, hx(lp.SurfaceContainerLow))
	check(light, "nav-border", 51, 418, hx(lp.OutlineVariant))
	check(light, "sb-border", 590, 736, hx(lp.OutlineVariant))
	check(light, "statusbar", 590, 746, hx(lp.SurfaceContainerLow))
	check(light, "sb-fill", 590, 759, hx(lp.SurfaceContainerLow))
	check(light, "workspace", 1172, 266, hx(lp.Surface))
	check(light, "card", 250, 160, hx(lp.SurfaceContainer))
	save(outDir, "themecheck-light.png", light)

	// ---- 行内热力条 / 选中行样式 ----
	grid := renderGrid(w, th)
	gp := theme.DarkPalette()
	check(grid, "header-bg", 1100, 30, hx(gp.SurfaceContainerLow))
	check(grid, "row-bg", 1100, 61, hx(gp.Surface))
	check(grid, "bar-empty", 480, 61, hx(gp.SurfaceContainer))
	checkDiffers(grid, "bar-fill", 376, 61, hx(gp.SurfaceContainer))
	checkDiffers(grid, "warn-fill", 376, 113, hx(gp.SurfaceContainer))
	check(grid, "sel-bar", 21, 87, hx(gp.Primary))
	save(outDir, "grid-heat.png", grid)

	// ---- 结果集自适应列宽 ----
	auto := renderAutoGrid(w, th)
	// 序号列固定 40 + 短内容列落到下限 + 长内容列停在上限，分隔线右端即列宽之和。
	edge := int(theme.ColumnMinWidth) + int(theme.ColumnMaxWidth) + 40 - 1
	headerLine := int(theme.HeaderRowHeight) - 1
	if got := rightmostAt(auto, headerLine, screenW-1, hx(gp.OutlineVariant)); abs(got-edge) > 2 {
		failures++
		fmt.Printf("[FAIL] %-10s (%4d,%3d) got=%d want~=%d\n", "af-edge", edge, headerLine, got, edge)
	} else {
		fmt.Printf("[PASS] %-10s (%4d,%3d) got=%d want~=%d\n", "af-edge", edge, headerLine, got, edge)
	}
	save(outDir, "grid-autofit.png", auto)

	// ---- 列排序标记与分页条 ----
	// 排序与分页都是新画的带：表头排序列改主色、底部分页条 28dp 且页码右对齐。
	// 分页条是视口级导航，纵向 Flex 里排在 Flexed 列表之后，因此落在窗口底边。
	sortedShot := renderSortGrid(w, th, true)
	plainShot := renderSortGrid(w, th, false)
	pagerTop := screenH - int(theme.HeaderRowHeight)
	check(sortedShot, "pager-line", 600, pagerTop, hx(gp.OutlineVariant))
	check(sortedShot, "pager-bg", 600, pagerTop+13, hx(gp.SurfaceContainerLow))
	pagerMid := pagerTop + int(theme.HeaderRowHeight)/2
	// 10sp 的页码文本很细，单条扫描线可能正好落在笔画间隙里，按整带取最右笔画。
	ink := -1
	for y := pagerTop + 4; y < pagerTop+int(theme.HeaderRowHeight)-4; y++ {
		if x := rightmostBright(sortedShot, y, screenW-1); x > ink {
			ink = x
		}
	}
	gap := screenW - 1 - ink
	status := "PASS"
	if ink < 0 || gap > 12 {
		status = "FAIL"
		failures++
	}
	fmt.Printf("[%s] %-10s (%4d,%3d) 距右边界 %4dpx want<=12\n", status, "pager-sum", ink, pagerMid, gap)
	// 排序列的表头改主色；未排序时整条表头都不该出现主色笔画。
	sortInk := hasPrimaryInk(sortedShot, 0, screenW, 0, int(theme.HeaderRowHeight))
	plainInk := hasPrimaryInk(plainShot, 0, screenW, 0, int(theme.HeaderRowHeight))
	if !sortInk || plainInk {
		failures++
		fmt.Printf("[FAIL] %-10s sorted_header_ink=%t unsorted_header_ink=%t, want true/false\n", "sort-ink", sortInk, plainInk)
	} else {
		fmt.Printf("[PASS] %-10s sorted_header_ink=true unsorted_header_ink=false\n", "sort-ink")
	}
	save(outDir, "grid-sort.png", sortedShot)

	// ---- 全模块深色截图：与 HTML 原型逐屏比对 ----
	for _, m := range []struct {
		id   applayout.ModuleID
		name string
	}{
		{applayout.ModuleHome, "home"},
		{applayout.ModuleMSSQL, "mssql"},
		{applayout.ModuleOracle, "oracle"},
		{applayout.ModuleQuery, "query"},
		{applayout.ModuleAPI, "api"},
		{applayout.ModuleSSH, "ssh"},
		{applayout.ModuleFormat, "format"},
		{applayout.ModuleSettings, "settings"},
	} {
		img := render(w, shell, th, theme.ModeDark, m.id)
		if m.name == "query" {
			// 对象浏览器标题行的刷新/收起按钮必须贴在面板右端。gio.Flex 按子项「回报的尺寸」
			// 累加摆放位置，回报 0 宽的占位会把分配到的空间吞掉，按钮于是静默贴回标题后面——
			// 除整窗渲染外没有别的闸门能发现。
			const headerY = 58
			border := leftmostAt(img, headerY, 100, hx(dp.OutlineVariant))
			glyph := rightmostBright(img, headerY, border)
			status := "PASS"
			if border < 0 || glyph < 0 || border-glyph > 30 {
				status = "FAIL"
				failures++
			}
			fmt.Printf("[%s] %-10s panelBorder=%4d iconRight=%4d 间距=%4d want<=30\n", status, "panel-act", border, glyph, border-glyph)
		}
		save(outDir, "module-"+m.name+".png", img)
	}

	if failures > 0 {
		fmt.Printf("FAILED: %d 项像素采样不符\n", failures)
		os.Exit(1)
	}
	fmt.Println("done, png saved to", outDir)
}
