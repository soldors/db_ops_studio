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
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/modules/home"
	"db_ops_studio/internal/modules/mssql_profiler"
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
	return grab(w, &ops)
}

// grab 把一帧排版指令交给 headless 窗口渲染，并回读整窗像素。
func grab(w *headless.Window, ops *op.Ops) *image.RGBA {
	if err := w.Frame(ops); err != nil {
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

// 下拉夹具的几何。unit.Metric{} 让 1dp == 1px，所以行的坐标能从尺寸常量直接算，
// 不必把像素位置硬编码进断言。
const (
	ladderBoxX = 40
	ladderBoxY = 40
	ladderBoxW = 240
	// 采样取行右端空白：文字只有三个汉字，最右侧必定是纯底色。
	ladderX = ladderBoxX + ladderBoxW - 20
)

// ladderRowY 返回第 i 行下拉候选的垂直中心。弹层贴在主控件正下方
// （offsetY == 主控件高），卡片上下各 4dp 内边距，行高等于 DropdownRowHeight。
func ladderRowY(i int) int {
	rowH := int(theme.DropdownRowHeight)
	return ladderBoxY + int(theme.InputHeight) + 4 + i*rowH + rowH/2
}

// dropdownLadderShots 打开一只四行下拉（Selected=3），返回「指针停在第 2 行」与
// 「指针移到第 0 行」两帧的真实渲染结果。
//
// headless 窗口自己没有输入通道，所以这里挂一个进程内 input.Router：命中区随帧
// 登记，合成的指针事件才有地方落，行的悬停电平才会真的把那一档底色画出来。
//
// 第二帧特意移到另一行而不是移出弹层：下拉的底色跟的是「高亮行」，而高亮行在指针
// 移开后是留在原地的（原生下拉如此，Enter 落定的也必须是画出来的那一行）。真正
// 需要像素证明的是底色会跟着指针走、并且会从上一行退掉。
func dropdownLadderShots(w *headless.Window, th *theme.Theme, mode theme.Mode) (overRow2, overRow0 *image.RGBA) {
	theme.SetMode(mode)
	sb := components.NewSelectBox([]string{"选项甲", "选项乙", "选项丙", "选项丁"}, "")
	sb.Selected = 3
	sb.Width = unit.Dp(ladderBoxW)
	var r input.Router

	frame := func(events ...event.Event) *image.RGBA {
		for _, e := range events {
			r.Queue(e)
		}
		var ops op.Ops
		gtx := app.NewContext(&ops, app.FrameEvent{Size: image.Pt(screenW, screenH), Metric: unit.Metric{}})
		gtx.Source = r.Source()
		gtx.Constraints = gio.Exact(image.Pt(screenW, screenH))
		components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(ladderBoxX), Top: unit.Dp(ladderBoxY)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return sb.Layout(gtx, th)
			})
		})
		r.Frame(&ops)
		return grab(w, &ops)
	}
	mouse := func(kind pointer.Kind, x, y int) pointer.Event {
		ev := pointer.Event{Kind: kind, Position: f32.Pt(float32(x), float32(y)), Source: pointer.Mouse}
		if kind == pointer.Press {
			ev.Buttons = pointer.ButtonPrimary
		}
		return ev
	}

	frame()
	// 主区域一次完整的按下-抬起才展开下拉；零按键的鼠标事件会被 gesture.Click 丢掉。
	center := f32.Point{X: float32(ladderBoxX + ladderBoxW/2), Y: float32(ladderBoxY + int(theme.InputHeight)/2)}
	frame(
		mouse(pointer.Press, int(center.X), int(center.Y)),
		mouse(pointer.Release, int(center.X), int(center.Y)),
	)
	frame() // 展开后补一帧：候选行的命中区到这次布局才登记
	frame(mouse(pointer.Move, ladderX, ladderRowY(2)))
	overRow2 = frame()
	frame(mouse(pointer.Move, ladderX, ladderRowY(0)))
	overRow0 = frame()
	return overRow2, overRow0
}

// 勾选框夹具的几何：一行输入框 + 一行勾选框，1dp == 1px。
const (
	haloX = 40
	haloY = 40
	// 椭圆直径 26dp×4/3 ≈ 34px，扫描盒留 2px 余量。
	haloSpan = 36
	// haloRingMinDiff 是「这一格真的在重画」的门槛（反向用：见 checkableRingShots）。
	// 勾选框的墨色是 ContrastBg，落在纯底上实测差 40 以上；抗锯齿边缘只有个位数，
	// 所以 8 既不会被 AA 噪声当成「画了东西」，也不会放过「整格根本没画」。
	haloRingMinDiff = 8
	// haloMaxAllowedDiff 是「一圈都没画」的容差：撤掉那三行落笔之后，悬停帧/持焦帧与
	// 静止帧在这 36×36 盒子里应当逐通道相同；留 2 给取整噪声，真画出 27% 蒙色时差值是 40 起。
	haloMaxAllowedDiff = 2
)

// checkableRingShots 渲染勾选框五帧：静止、指针压在框上（不按下）、键盘持焦、勾上、取消勾选。
//
// 这一档存在的理由是用户第二次报回的那句话——「按钮的背景还是没去掉，再排查一下」。第一版只
// 收回了焦点，可 vendored material 那一圈是**悬停与持焦共用**的落笔（`checkbox.go:38` 把
// `Hovered() || gtx.Focused(...)` 一起喂给绘制层），手还压在那一格上时圈照样画。四帧就是把
// 那三种「指针/焦点都在场」的状态逐个量一遍：都应当与静止帧完全相同。
//
// 静止帧与「勾上」帧的色差同时充当**反恒绿夹具**：那 36×36 盒子里必须真画出勾（差值过
// `haloRingMinDiff`），否则「三帧都相同」这句就是空的——勾没画、框没排版，采样点自然处处相同。
func checkableRingShots(w *headless.Window, th *theme.Theme, mode theme.Mode) (idle, hover, focused, on, off *image.RGBA, sawOn, sawOff bool, bad string) {
	theme.SetMode(mode)
	var (
		editor widget.Editor
		box    widget.Bool
		r      input.Router
		grant  event.Tag
	)
	editor.SetText("SELECT 1")
	row1Y := haloY + int(theme.InputHeight)
	frame := func(events ...event.Event) *image.RGBA {
		for _, e := range events {
			r.Queue(e)
		}
		var ops op.Ops
		gtx := app.NewContext(&ops, app.FrameEvent{Size: image.Pt(screenW, screenH), Metric: unit.Metric{}})
		gtx.Source = r.Source()
		gtx.Constraints = gio.Exact(image.Pt(screenW, screenH))
		components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(haloX), Top: unit.Dp(haloY)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						gtx.Constraints.Min.Y = gtx.Dp(theme.InputHeight)
						gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
						return components.SingleLineEditor(gtx, th, &editor, "")
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if grant != nil {
							gtx.Execute(key.FocusCmd{Tag: grant})
						}
						return components.CheckBox(gtx, th, &box, "滚屏", components.CheckBoxStyle{})
					}),
				)
			})
		})
		r.Frame(&ops)
		return grab(w, &ops)
	}
	mouse := func(kind pointer.Kind, x, y int) pointer.Event {
		ev := pointer.Event{Kind: kind, Position: f32.Pt(float32(x), float32(y)), Source: pointer.Mouse}
		if kind == pointer.Press {
			ev.Buttons = pointer.ButtonPrimary
		}
		return ev
	}
	away := func() *image.RGBA { return frame(mouse(pointer.Move, screenW-10, screenH-10)) }
	settle := func(tag event.Tag) {
		grant = tag
		frame()
		frame()
		grant = nil
	}
	at := [2]int{haloX + 12, row1Y + 12}

	frame() // 登记命中区
	settle(&editor)
	idle = away()

	// 悬停帧：命中区是这一帧登记的，Enter 要到下一帧才投递，所以移过去之后再补一帧取图。
	// **不按下**——按下去就把勾打上了，那一帧量的不再是不改状态的悬停。
	frame(mouse(pointer.Move, at[0], at[1]))
	hover = frame()
	// 夹具自己先报信：这两条不成立就说明指针没压在框上或者状态被改过，
	// 下面的「与静止帧相同」全是空断言（恒绿比红更糟）。
	if !box.Hovered() {
		bad = "悬停帧里指针没压在勾选框上，量错了"
		return
	}
	if box.Value {
		bad = "悬停帧不该改状态：勾选框已经被这一趟点过了"
		return
	}
	away()

	settle(&box)
	focused = away()

	settle(&editor)
	frame(mouse(pointer.Press, at[0], at[1]))
	frame(mouse(pointer.Release, at[0], at[1]))
	on = away()
	sawOn = box.Value
	frame(mouse(pointer.Press, at[0], at[1]))
	frame(mouse(pointer.Release, at[0], at[1]))
	off = away()
	sawOff = !box.Value
	return
}

// maxDiff 在矩形里找两帧按通道色差最大的那一点。采样点不写死：环到底落在椭圆的
// 哪一侧取决于图标实测尺寸，猜一个坐标很可能扫在图标笔画上（两帧同色，断言恒绿）。
func maxDiff(a, b *image.RGBA, x0, y0, x1, y1 int) (int, int, int) {
	best, bx, by := -1, 0, 0
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			d := abs(int(p.R) - int(q.R))
			if v := abs(int(p.G) - int(q.G)); v > d {
				d = v
			}
			if v := abs(int(p.B) - int(q.B)); v > d {
				d = v
			}
			if d > best {
				best, bx, by = d, x, y
			}
		}
	}
	return bx, by, best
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

// checkDistinct 断言同一坐标在两帧里不是同一个颜色：档位之间要真的拉开，
// 换强调色也要真的换。比的是同一个像素位置，排版差异不会混进来。
// 半透明档算不出期望十六进制，这是唯一能表达「这一档跟着主题走」的断言形状。
func checkDistinct(a, b *image.RGBA, name string, x, ya, yb int) {
	ca, cb := hexAt(a, x, ya), hexAt(b, x, yb)
	status := "PASS"
	if ca == cb {
		status = "FAIL"
		failures++
	}
	fmt.Printf("[%s] %-10s (%4d,%3d|%3d) a=%s b=%s want 不同\n", status, name, x, ya, yb, ca, cb)
}

// checkTierDiffers 断言同一张截图里两个坐标画的不是同一个颜色。逐点 check 钉的是
// 「这一处是它那一档的 token」，两档 token 万一收敛成同一个值，三处照样全过——
// 而用户说的「层次感」恰恰是靠不相等成立的，所以这里比的是画出来的像素本身。
func checkTierDiffers(img *image.RGBA, name string, ax, ay, bx, by int) {
	ca, cb := hexAt(img, ax, ay), hexAt(img, bx, by)
	status := "PASS"
	if ca == cb {
		status = "FAIL"
		failures++
	}
	fmt.Printf("[%s] %-10s (%4d,%3d)=%s vs (%4d,%3d)=%s want 不同\n", status, name, ax, ay, ca, bx, by, cb)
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
		// 量程直接取产品那一串（mssql_profiler.ReadsHeat），闸门不另抄一份数字：
		// 抄了就变成「闸门过而界面用了另一个阈值」的老问题。
		{Title: "逻辑读", Width: unit.Dp(144), Mono: true, Heat: &mssql_profiler.ReadsHeat},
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

// benchChainColW 是 bench-chain 那一屏给工作台留的列宽。刻意比整窗窄得多：
// 这一屏只回答一个问题——实例名长到放不下时，让步的是不是它。
const benchChainColW = 620

// benchChainTextY0/Y1 是探测窗的纵界，圈住链条第一行的文字带。定标过程见调用处。
const (
	benchChainTextY0 = 196
	benchChainTextY1 = 244
)

// renderBenchChains 单独渲染工作台，并把链的实例名与根会话拉到很长。
// 红色等待时长一旦被挤进 Max.X=0 就一个字都不画（Gio 把标签夹进约束后仍然回报
// 自然宽度，位置于是落到卡片裁剪区之外），界面看起来就像「这条链没有等待时长」——
// 而整窗截图里名字没那么长，永远看不见这件事。
func renderBenchChains(w *headless.Window, th *theme.Theme) *image.RGBA {
	theme.SetMode(theme.ModeDark)
	theme.SetAccent(config.AccentBlue)
	view := home.NewView()
	view.SetSnapshot(home.Snapshot{
		TakenAt:       time.Now(),
		MSSQLRunning:  true,
		OracleRunning: true,
		Chains: []home.Chain{{
			Source:   home.ChainOracle,
			Instance: "PROD-CLUSTER-01 · " + strings.Repeat("账务核心实例", 12),
			Root:     "SID 54 · " + strings.Repeat("OrderSyncService", 10),
			Wait:     90,
			WaitText: "最长挂起 90 s",
			Victims:  []string{"SID 8 等待 enq: TX · 90 s"},
		}},
	})
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(screenW, screenH), Metric: unit.Metric{}}
	gtx := app.NewContext(&ops, e)
	components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(screenW - benchChainColW)}.Layout(gtx,
			func(gtx gio.Context) gio.Dimensions { return view.Layout(gtx, th) })
	})
	if err := w.Frame(&ops); err != nil {
		fmt.Println("FATAL: headless Frame(bench-chain):", err)
		os.Exit(1)
	}
	img := image.NewRGBA(image.Rect(0, 0, screenW, screenH))
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL: headless Screenshot(bench-chain):", err)
		os.Exit(1)
	}
	return img
}

// rightmostErrorInk 报告 [0,x1)×[y0,y1) 里最靠右的红色主导笔画落在哪一列，
// 找不到返回 -1。判据与 hasPrimaryInk 同理：小字号抗锯齿后达不到 ColorError 的
// ±2 容差，只能按色相主导。x1 由调用方卡在卡片右边框之内——那一道边框是主色
// 0x66 蒙色，逐行都能过 +40 这道闸，不设上界就永远返回边框自己的列号。
func rightmostErrorInk(img *image.RGBA, x1, y0, y1 int) int {
	best := -1
	for y := y0; y < y1; y++ {
		for x := x1 - 1; x > best; x-- {
			c := img.RGBAAt(x, y)
			if int(c.R) > int(c.G)+40 && int(c.R) > int(c.B)+40 {
				best = x
				break
			}
		}
	}
	return best
}

// hasPrimaryInk 报告矩形 [x0,x1)×[y0,y1) 内是否存在主色笔画。
// 不能按色值精确比对：10sp 的表头字形笔画只有一两个像素宽，抗锯齿后最饱和的
// 采样点永远碰不到容差 ±2。这里改用色相主导判据，两侧的实际取值与余量是：
// 已排序表头用 OnPrimaryContainer #60A5FA（蓝减红 154、蓝减绿 85，余量 104/55），
// 未排序表头的弱化灰是 #8291A7（蓝减红 37、蓝减绿 22，余量 13/8）。
//
// ⚠ 未排序那一侧的余量只有 13/8：把弱化档再往亮里抬、或把它调得更偏蓝，都会让
// 这条断言**静默翻转**成 unsorted_header_ink=true，而报错只说 want true/false。
// 改 ColorOutline 之前请先按这两个差值代一遍，见 palette.go 的 Outline 注释。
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

// renderSortGrid 单独渲染一张排序表：4 行、按序号列升序。布局不带内缩，
// 表头坐标可直接由 token 推出。被排序的列特意选最窄的 40dp 序号列：
// 箭头要在标题已经排满的情况下仍然画得出来。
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

// 列筛选闸门的几何：与设置页同形状的三列可筛表（序号列不开）。
// 全部由列宽与 token 推出，不硬编码像素。
const (
	filterHeaderX   = 110 // 列 1（名称）表头中心：右键点这里
	filterBandLineY = int(theme.HeaderRowHeight) - 1
	filterCol1Right = 40 + 140 - 1 // 列 1 最后一个像素：生效短带的右缘应当落在这
	// 面板内一块必定只有卡片底色的点：左内缩 Pad8 之外、标题带与输入框之间那 6px 缝。
	filterPanelX = 40 + 4
	filterPanelY = int(theme.HeaderRowHeight) + int(theme.Pad6+theme.FilterTitleHeight) + int(theme.FilterRowGap)/2
	// 行分隔线只在「这一行真的画了」时才存在，所以它是「只画命中行」的像素证据。
	// 横坐标取弹性列中段：那里既没有字形也没有面板，两种帧里都只会是底色或那条线。
	filterRowLineX  = 600
	filterRow0LineY = int(theme.HeaderRowHeight) + int(theme.RowHeight) - 1
	filterRow1LineY = int(theme.HeaderRowHeight) + 2*int(theme.RowHeight) - 1
	// 表头右键菜单（§6.18）里「筛选本列」那一行的中心：菜单贴在列 1 左沿 x=40、
	// 宽 ActionMenuWidth 且无行间距，第 idx 行中心 = 表头高 + Pad4 + idx*行高 + 行高/2。
	// 右键现在开的是菜单，面板要再点一次才出现，所以这一屏的链路多一跳。
	filterMenuX    = 40 + int(components.ActionMenuWidth)/2
	filterMenuRowY = int(theme.HeaderRowHeight+theme.Pad4) + 1*int(theme.DropdownRowHeight) + int(theme.DropdownRowHeight)/2
)

func filterCols() []components.Column {
	return []components.Column{
		{Title: "#", Width: unit.Dp(40), Mono: true},
		{Title: "名称", Width: unit.Dp(140), Sortable: true, Filterable: true},
		{Title: "类型", Width: unit.Dp(140), Sortable: true, Filterable: true},
		{Title: "目标地址", Flex: 1, Sortable: true, Filterable: true},
	}
}

// renderFilterGrid 用进程内 input.Router 真的右键一次、真的点一次菜单行、真的逐字打三个字，再回读像素。
//
// 这里不走任何测试后门：filterPanel 与 headerMenu 都是 components 包的私有状态，外部唯一能碰到的
// 就是事件通道。于是这一屏顺带证明了「右键 → 动作菜单 → 筛选面板」这条两跳链路在真渲染里也走得通，
// 而不只是在单元测试的合成 gtx 里。filtered=false 是同一夹具的静止态，
// 两处对照才能证明主色短带只属于生效列，而不是整条表头本来就是主色。
func renderFilterGrid(w *headless.Window, th *theme.Theme, filtered bool) *image.RGBA {
	rows := []components.Row{
		{Cells: []string{"1", "wallets", "MSSQL", "10.0.0.1:1433"}},
		{Cells: []string{"2", "orders", "ORACLE", "10.0.0.2:1521"}},
		{Cells: []string{"3", "sessions", "SSH", "10.0.0.3:22"}},
		{Cells: []string{"4", "billing", "MSSQL", "10.0.0.4:1433"}},
	}
	grid := components.NewDataGrid(filterCols(), rows)
	theme.SetMode(theme.ModeDark)
	var r input.Router

	frame := func(events ...event.Event) *image.RGBA {
		for _, e := range events {
			r.Queue(e)
		}
		var ops op.Ops
		gtx := app.NewContext(&ops, app.FrameEvent{Size: image.Pt(screenW, screenH), Metric: unit.Metric{}})
		gtx.Source = r.Source()
		gtx.Constraints = gio.Exact(image.Pt(screenW, screenH))
		components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
			return grid.Layout(gtx, th)
		})
		r.Frame(&ops)
		return grab(w, &ops)
	}
	click := func(kind pointer.Kind, buttons pointer.Buttons) event.Event {
		return pointer.Event{Kind: kind, Source: pointer.Mouse, PointerID: 1, Buttons: buttons, Position: f32.Pt(filterHeaderX, float32(int(theme.HeaderRowHeight)/2))}
	}
	at := func(kind pointer.Kind, buttons pointer.Buttons, x, y int) event.Event {
		return pointer.Event{Kind: kind, Source: pointer.Mouse, PointerID: 1, Buttons: buttons, Position: f32.Pt(float32(x), float32(y))}
	}

	img := frame()
	for i := 0; i < 2; i++ {
		img = frame()
	}
	if !filtered {
		return img
	}
	frame(click(pointer.Move, 0))
	frame(click(pointer.Press, pointer.ButtonSecondary))
	frame(click(pointer.Release, 0))
	// 右键那一下现在落在动作菜单上：把指针挪到第二行「筛选本列」，走完一次
	// 按下-抬起，面板才出现。少这一跳，下面三条 filter-* 断言读到的是空表底。
	frame(at(pointer.Move, 0, filterMenuX, filterMenuRowY))
	frame(at(pointer.Press, pointer.ButtonPrimary, filterMenuX, filterMenuRowY))
	frame(at(pointer.Release, 0, filterMenuX, filterMenuRowY))
	// 面板的 key.FocusCmd 要等一帧才被路由器处理，之后才轮到逐字打字。
	for i := 0; i < 3; i++ {
		frame()
	}
	for i, ch := range "wal" {
		frame(key.EditEvent{Range: key.Range{Start: i, End: i}, Text: string(ch)})
	}
	for i := 0; i < 3; i++ {
		img = frame()
	}
	return img
}

// 结果网格选中格的几何。1px==1dp，所以行/列的像素位置能从尺寸 token 直接算：
// 表头在 inset 之上占 HeaderRowHeight，其后每行 RowHeight。
// 采样取「name」列右端空白，那里必定是纯底色，不会混进字形抗锯齿。
const (
	cellGridLeft = 20
	cellGridTop  = 20
	cellNumW     = 40
	cellNameW    = 200
)

func cellRowY(i int) int {
	return cellGridTop + int(theme.HeaderRowHeight) + i*int(theme.RowHeight) + int(theme.RowHeight)/2
}

// cellSampleX 返回 name 列内、距其右端 20px 的采样横坐标。
func cellSampleX() int { return cellGridLeft + cellNumW + cellNameW - 20 }

// cellSelectionShot 把指针移到结果网格第 1 行 name 列，返回两帧整窗像素：
// 停在格上（悬停档）与点下之后（选中档）。
//
// 「悬停/选中跟不跟随主题色」这句只有像素能回答：token 读对了、色板两两拉开了，
// 都不等于屏幕上真画出那一档底色。这里挂一只进程内 input.Router 合成真实移动与
// 按下-抬起（headless 窗口自己没有输入通道），让组件走它自己的档位判定路径。
func cellSelectionShot(w *headless.Window, th *theme.Theme) (hover, selected *image.RGBA) {
	cols := []components.Column{
		{Title: "#", Width: unit.Dp(cellNumW), Mono: true},
		{Title: "name", Width: unit.Dp(cellNameW)},
		{Title: "value", Width: unit.Dp(120)},
	}
	rows := []components.Row{
		{Cells: []string{"1", "wallets", "18"}},
		{Cells: []string{"2", "inventory", "1240"}},
		{Cells: []string{"3", "orders", "812.5"}},
	}
	grid := components.NewDataGrid(cols, rows)
	var r input.Router

	frame := func(events ...event.Event) *image.RGBA {
		for _, e := range events {
			r.Queue(e)
		}
		var ops op.Ops
		gtx := app.NewContext(&ops, app.FrameEvent{Size: image.Pt(screenW, screenH), Metric: unit.Metric{}})
		gtx.Source = r.Source()
		gtx.Constraints = gio.Exact(image.Pt(screenW, screenH))
		components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Top: unit.Dp(cellGridTop), Left: unit.Dp(cellGridLeft)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return grid.Layout(gtx, th)
			})
		})
		r.Frame(&ops)
		return grab(w, &ops)
	}
	mouse := func(kind pointer.Kind, x, y int) pointer.Event {
		ev := pointer.Event{Kind: kind, Position: f32.Pt(float32(x), float32(y)), Source: pointer.Mouse}
		if kind == pointer.Press {
			ev.Buttons = pointer.ButtonPrimary
		}
		return ev
	}

	x, y := cellSampleX(), cellRowY(1)
	frame()
	hover = frame(mouse(pointer.Move, x, y))
	frame(mouse(pointer.Press, x, y))
	return hover, frame(mouse(pointer.Release, x, y))
}

// 页签胶囊三态夹具的几何。1px==1dp，三颗胶囊竖排共用同一个采样横坐标。
const (
	tabBoxX = 40
	tabBoxY = 40
	tabGap  = 6
	// 采样落在胶囊左侧 10dp 内边距里，那里必定是纯底，不会混进字形与 1px 描边。
	tabSampleX = tabBoxX + 8
)

// tabRowY 返回第 i 行页签的垂直中心。Chip 把自己的高度钉在 ButtonHeightMini。
func tabRowY(i int) int {
	return tabBoxY + i*(int(theme.ButtonHeightMini)+tabGap) + int(theme.ButtonHeightMini)/2
}

// tabStripTiers 渲染三颗竖排的页签胶囊：第 0 颗选中、指针停在第 1 颗上、第 2 颗静止，
// 一帧里同屏摆出页签的三档底色。SQL 查询页签与 SSH 会话页签用的都是 components.Chip，
// 所以这一张同时是两处页签栏的对照。
//
// 竖排而不是横排：胶囊宽度随主机名长度变，横排时第二、三颗的采样横坐标算不出来；
// 竖排三颗共用同一个 x，行高由组件自己钉死。
func tabStripTiers(w *headless.Window, th *theme.Theme) *image.RGBA {
	chips := []*components.Chip{
		components.NewChip("web-01", ""),
		components.NewChip("web-02", ""),
		components.NewChip("web-03", ""),
	}
	chips[0].Selected = true
	for _, c := range chips {
		c.Closeable = true
	}
	var r input.Router

	frame := func(events ...event.Event) *image.RGBA {
		for _, e := range events {
			r.Queue(e)
		}
		var ops op.Ops
		gtx := app.NewContext(&ops, app.FrameEvent{Size: image.Pt(screenW, screenH), Metric: unit.Metric{}})
		gtx.Source = r.Source()
		gtx.Constraints = gio.Exact(image.Pt(screenW, screenH))
		components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(tabBoxX), Top: unit.Dp(tabBoxY)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				children := make([]gio.FlexChild, 0, len(chips)*2)
				for _, c := range chips {
					chip := c
					children = append(children,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return chip.Layout(gtx, th) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(tabGap)}.Layout),
					)
				}
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
			})
		})
		r.Frame(&ops)
		return grab(w, &ops)
	}

	frame() // 先登记命中区，悬停事件才有地方落
	return frame(pointer.Event{
		Kind: pointer.Move, Position: f32.Pt(float32(tabSampleX), float32(tabRowY(1))), Source: pointer.Mouse,
	})
}

// busyDotStrip 竖排两颗一模一样的页签胶囊：上面那颗 Busy=true，下面那颗静止。
// 标签文字、可关闭、选中态全部对齐，两行唯一的差别就是那颗执行中圆点——
// 于是「静止那行同一坐标必须是纯底」成了现成的负对照，不用另起一帧。
//
// SQL 查询页签与 SSH 会话页签共用 components.Chip，这张同时是两处的现场。
func busyDotStrip(w *headless.Window, th *theme.Theme) *image.RGBA {
	chips := []*components.Chip{
		components.NewChip("web-01", ""),
		components.NewChip("web-01", ""),
	}
	chips[0].Busy = true
	for _, c := range chips {
		c.Closeable = true
	}
	var r input.Router
	var ops op.Ops
	gtx := app.NewContext(&ops, app.FrameEvent{Size: image.Pt(screenW, screenH), Metric: unit.Metric{}})
	gtx.Source = r.Source()
	gtx.Constraints = gio.Exact(image.Pt(screenW, screenH))
	components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(tabBoxX), Top: unit.Dp(tabBoxY)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			children := make([]gio.FlexChild, 0, len(chips)*2)
			for _, c := range chips {
				chip := c
				children = append(children,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return chip.Layout(gtx, th) }),
					gio.Rigid(gio.Spacer{Height: unit.Dp(tabGap)}.Layout),
				)
			}
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
		})
	})
	r.Frame(&ops)
	return grab(w, &ops)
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

// hexSpan 在一行上统计接近 wantHex 的像素，返回最左、最右与总数；没有则 first/last 为 -1。
// 页签胶囊把内容画满整条约束宽度（回报的却是自然宽度），所以「第几颗的第几像素」
// 这类坐标不可靠，能可靠的是「这一行上有几个品牌色像素、在不在那里」。
func hexSpan(img *image.RGBA, y int, wantHex string) (first, last, n int) {
	first, last = -1, -1
	for x := 0; x < img.Bounds().Dx(); x++ {
		if matchesHex(img, x, y, wantHex) {
			if first < 0 {
				first = x
			}
			last = x
			n++
		}
	}
	return first, last, n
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

// matchesHex 按 ±2 容差比对某个像素与目标十六进制，判据与 check 一致。
func matchesHex(img *image.RGBA, x, y int, wantHex string) bool {
	var want struct{ R, G, B uint8 }
	fmt.Sscanf(wantHex, "#%02X%02X%02X", &want.R, &want.G, &want.B)
	c := img.RGBAAt(x, y)
	return abs(int(c.R)-int(want.R)) <= 2 && abs(int(c.G)-int(want.G)) <= 2 && abs(int(c.B)-int(want.B)) <= 2
}

// firstRowBelow 从 (x,y0) 往下找第一行匹配 wantHex 的纵坐标，找不到返回 -1。
func firstRowBelow(img *image.RGBA, x, y0 int, wantHex string) int {
	for y := y0; y < img.Bounds().Dy(); y++ {
		if matchesHex(img, x, y, wantHex) {
			return y
		}
	}
	return -1
}

// lastRowAbove 从 (x,y0) 往上找第一行匹配 wantHex 的纵坐标，找不到返回 -1。
func lastRowAbove(img *image.RGBA, x, y0 int, wantHex string) int {
	for y := y0; y >= 0; y-- {
		if matchesHex(img, x, y, wantHex) {
			return y
		}
	}
	return -1
}

// runsNotAt 在第 y 行扫出「不是这个颜色」的连续区段，丢掉窄于 minW 的碎段。
// 用来把一排卡片按列切开：卡与卡之间是工作区底色，卡内部无论压着字还是图标都不是它。
func runsNotAt(img *image.RGBA, y int, notHex string, minW int) [][2]int {
	var runs [][2]int
	start := -1
	for x := 0; x <= img.Bounds().Dx(); x++ {
		gap := x == img.Bounds().Dx() || matchesHex(img, x, y, notHex)
		if !gap {
			if start < 0 {
				start = x
			}
			continue
		}
		if start >= 0 && x-start >= minW {
			runs = append(runs, [2]int{start, x - 1})
		}
		start = -1
	}
	return runs
}

// checkMetricRowEdges 量「纳管态势」那一排四张卡的上下沿是不是各自成一条直线。
// 四张卡排在一条横向 Flex 里，各量各的多高占多高：「未采集」那一档只有 11sp，
// 比大数字的 20sp 矮一截，于是两头的卡比中间两张短了 13 像素——布局回报里看不出来，
// 用户看到的是「4 个卡片高度不一致」（2026-09-23 实机报的正是这一条）。
// 锚点沿用逐点采样已经标定过的首卡内部一点 (250,160)：那一行横切过去，面板底色
// （这一排坐在 SurfaceContainerLow 那层里，卡与卡之间、卡的上下都是它）把四张卡切成
// 四段；再沿每段列心上下找最近的一行面板底色，就是这张卡的边。
func checkMetricRowEdges(img *image.RGBA, name, gapHex string) {
	const (
		anchorY  = 160
		minCardW = 120 // 一张卡约 265 宽；碎段一律不当卡
	)
	runs := runsNotAt(img, anchorY, gapHex, minCardW)
	if len(runs) != 4 {
		failures++
		fmt.Printf("[FAIL] %-10s 在 y=%d 只认出 %d 张卡，期望 4 张：%v\n", name, anchorY, len(runs), runs)
		return
	}
	tops, bottoms := make([]int, 0, 4), make([]int, 0, 4)
	for _, r := range runs {
		cx := (r[0] + r[1]) / 2
		tops = append(tops, lastRowAbove(img, cx, anchorY, gapHex))
		bottoms = append(bottoms, firstRowBelow(img, cx, anchorY, gapHex))
	}
	ok := true
	for i := range tops {
		if tops[i] != tops[0] || bottoms[i] != bottoms[0] {
			ok = false
		}
	}
	status := "PASS"
	if !ok {
		status = "FAIL"
		failures++
	}
	fmt.Printf("[%s] %-10s 上沿=%v 下沿=%v want 各成一条直线\n", status, name, tops, bottoms)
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

// ---- 单行输入框的拉丁降部 ----
//
// 编辑器把自己裁在调用方给的那条「高度带」里（vendored widget/text.go 的
// calculateViewSize：viewSize = Constraints.Constrain(内容高)），fork 又在
// VerticalOffset 之前推 clip，向下居中还会再啃掉带底几像素。所以「28dp 盒 +
// 上下各 6dp 内缩」传给编辑器的可画高度只剩 16dp，而本 UI 字体的拉丁墨水约
// 1.5em——用户在设置中心看到的「文本框内的英文下半部被挡住了」就是这一条。
//
// 判据用像素而不是几何：同字族、同字号、给足高度的裸编辑器画出多少行墨水，
// 框里就该有多少行。两次测量走同一个取样窗（相对文字起点同一段列、上下各让
// 2px），窗口不一致时参照多扫的字形会被误读成「盒里少了一行」。
// 负对照是旧几何，它必须仍然少几行——一个测不出已知缺陷的判据等于没有判据。

// fieldInkBand 在 scale 缩放下渲染一格输入框，返回盒体矩形与框内墨迹行。
// legacy=true 复刻修复前的形状（28dp 盒 + 上下各 6dp 内缩），只作对照用。
func fieldInkBand(w *headless.Window, th *theme.Theme, scale float32, content string, legacy bool) (image.Rectangle, int, int, int) {
	var ops op.Ops
	e := app.FrameEvent{
		Size:   image.Pt(screenW, screenH),
		Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale},
	}
	gtx := app.NewContext(&ops, e)
	paint.Fill(gtx.Ops, theme.ColorSurfaceContainer)

	origin := image.Pt(int(20*scale), int(20*scale))
	trans := op.Offset(origin).Push(gtx.Ops)
	gtx.Constraints.Max = image.Pt(int(300*scale), int(60*scale))
	var dims gio.Dimensions
	if legacy {
		gtx.Constraints.Min.Y = gtx.Dp(theme.InputHeight)
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
		gtx.Constraints.Min.X = gtx.Dp(240)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		var ed widget.Editor
		ed.SetText(content)
		dims = components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant,
			gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Top: unit.Dp(6), Right: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(6)}.Layout(gtx,
					func(gtx gio.Context) gio.Dimensions {
						return components.SingleLineEditor(gtx, th, &ed, "")
					})
			})
	} else {
		tf := components.TextField{Width: unit.Dp(240)}
		tf.Editor.SetText(content)
		dims = tf.Layout(gtx, th)
	}
	trans.Pop()

	img := grab(w, gtx.Ops)
	box := image.Rect(origin.X, origin.Y, origin.X+dims.Size.X, origin.Y+dims.Size.Y)
	// 文字从盒左边 6dp 内缩之后起笔。
	top, bot, rows := inkBand(img, inkWindow(box.Min.X+gtx.Dp(unit.Dp(6)), box.Min.Y, box.Max.Y, scale))
	return box, top, bot, rows
}

// refInkBand 给足高度、用同一字族同一字号画同一段文字，量出的就是「这串字自然
// 有多少行墨水」。它的文字起点与 fieldInkBand 的框内文字对齐在同一列。
func refInkBand(w *headless.Window, th *theme.Theme, scale float32, content string) (int, int, int) {
	var ops op.Ops
	e := app.FrameEvent{
		Size:   image.Pt(screenW, screenH),
		Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale},
	}
	gtx := app.NewContext(&ops, e)
	paint.Fill(gtx.Ops, theme.ColorSurfaceContainer)

	origin := image.Pt(int(20*scale), int(20*scale))
	trans := op.Offset(origin).Push(gtx.Ops)
	gtx.Constraints.Max = image.Pt(int(300*scale), int(60*scale))
	var ed widget.Editor
	ed.SingleLine = true
	ed.SetText(content)
	me := material.Editor(th.Theme, &ed, "")
	me.Font = theme.CurrentUIFont()
	me.TextSize = unit.Sp(12.5)
	me.Color = theme.ColorOnSurface
	me.Layout(gtx)
	trans.Pop()

	img := grab(w, gtx.Ops)
	return inkBand(img, inkWindow(origin.X, origin.Y, origin.Y+int(60*scale), scale))
}

// inkWindow 是两套测量共用的取样窗：横向从文字起笔后 3px 起、宽 110dp，纵向上下
// 各让 2px 躲开盒的描边与圆角。
func inkWindow(textStartX, top, bottom int, scale float32) image.Rectangle {
	x0 := textStartX + 3
	return image.Rect(x0, top+2, x0+int(110*scale), bottom-2)
}

// inkBand 返回矩形内「与底色有任何差别」的行首、行尾与行数。阈值放到单通道 4/255：
// 真被裁掉的行一个像素都不存在，只是抗锯齿太淡的行仍然数得到。
func inkBand(img *image.RGBA, rect image.Rectangle) (top, bot, rows int) {
	bg := theme.ColorSurfaceContainer
	top, bot = -1, -1
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if abs(int(c.R)-int(bg.R)) > 4 || abs(int(c.G)-int(bg.G)) > 4 || abs(int(c.B)-int(bg.B)) > 4 {
				if top < 0 {
					top = y
				}
				bot = y
				rows++
				break
			}
		}
	}
	return top, bot, rows
}

func checkFieldDescenders(w *headless.Window, th *theme.Theme) {
	// 钉死一档：墨迹判据比的是「与底色有差别」，两档下文字与底色的明暗关系相反，
	// 跟着上一屏残留的模式走会让这条闸门随机化。
	theme.SetMode(theme.ModeLight)
	const content = "pgsql" // p/g/q 三个降部字母，缺哪一行都数得出来
	for _, scale := range []float32{1.0, 1.25, 1.4, 1.45, 1.5, 1.75, 2.0} {
		_, _, want := refInkBand(w, th, scale, content)
		box, top, bot, got := fieldInkBand(w, th, scale, content, false)
		status := "PASS"
		if got != want {
			status = "FAIL"
			failures++
		}
		fmt.Printf("[%s] %-10s scale=%.2f 盒高=%dpx 墨迹=[%d..%d] 行数=%d want=%d\n",
			status, "field-ink", scale, box.Dy(), top-box.Min.Y, bot-box.Min.Y, got, want)
	}
	// 负对照：旧几何在 1.40/1.50/2.00 恰好装得下，拿它当对照等于什么都没断言，
	// 所以只跑确实会裁的 1.00 与 1.45。
	for _, scale := range []float32{1.0, 1.45} {
		_, _, want := refInkBand(w, th, scale, content)
		_, _, _, got := fieldInkBand(w, th, scale, content, true)
		status := "PASS"
		if got >= want {
			status = "FAIL"
			failures++
		}
		fmt.Printf("[%s] %-10s scale=%.2f 旧几何行数=%d want<%d(裸参照)\n",
			status, "field-ink-ctl", scale, got, want)
	}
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
	// Shell 构造设置视图时按持久化偏好覆写全局配色，本机「设置 → 强调色」选中的
	// 颜色于是会把整套断言染成别的色相。像素对照的是色板基线，强调色也必须钉回基线。
	theme.SetAccent(config.AccentBlue)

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

	// ---- 分层的可见性：导航条 / 工作区 / 卡片，三层两两不能同色 ----
	// 上面那 18 条逐点比对钉住的是「每一处画的是它那一档的 token」。可两档 token 一旦
	// 收敛成同一个值，三处照样全过，而「分层」这件事从头到尾就是靠不相等成立的。
	// 坐标沿用上面已经定过标的三处，亮暗各 3 对。
	for _, shot := range []struct {
		mode string
		img  *image.RGBA
	}{{"dark", dark}, {"light", light}} {
		checkTierDiffers(shot.img, shot.mode+":low-work", 295, 18, 1172, 266)
		checkTierDiffers(shot.img, shot.mode+":work-card", 1172, 266, 250, 160)
		checkTierDiffers(shot.img, shot.mode+":low-card", 295, 18, 250, 160)
	}

	// ---- 纳管态势四张卡的上下沿 ----
	// 这一屏的 Shell 里没有任何跟踪在跑，于是四张卡正好是「两格未采集 + 两格有数字」——
	// 四种全有数字时这条断言是空的，这一屏恰好不是。
	for _, shot := range []struct {
		mode string
		img  *image.RGBA
		pane color.NRGBA
	}{{"dark", dark, dp.SurfaceContainerLow}, {"light", light, lp.SurfaceContainerLow}} {
		checkMetricRowEdges(shot.img, shot.mode+":kpi-edge", hx(shot.pane))
	}

	// ---- 行内热力条 / 选中行样式 ----
	grid := renderGrid(w, th)
	gp := theme.DarkPalette()
	check(grid, "header-bg", 1100, 30, hx(gp.SurfaceContainerLow))
	check(grid, "row-bg", 1100, 61, hx(gp.Surface))
	check(grid, "bar-empty", 480, 61, hx(gp.SurfaceContainer))
	checkDiffers(grid, "bar-fill", 376, 61, hx(gp.SurfaceContainer))
	checkDiffers(grid, "warn-fill", 376, 113, hx(gp.SurfaceContainer))
	check(grid, "sel-bar", 21, 87, hx(gp.Primary))
	// ---- 逻辑读热力条：固定量程在屏幕上的四条后果 ----
	// 这一列的柱子起点 516（列左 508 + 单元格 Pad8）、宽 112，行 0/1/2 分别是
	// 142 / 32400 / 9120。四条各自排除一种「看着也对」的算法：
	// 地板值——一列里最小的读数也要看得见柱子；不铺满——短值不能顶到右端；
	// 夹量程——超出 Max 的大扫描画到满格为止；近满——9120 按固定量程铺到 91%，
	// 按结果集最大值归一只有 28%，于是 x=600 那一点就是两种算法的分水岭。
	checkDiffers(grid, "reads-floor", 520, 61, hx(gp.SurfaceContainer))
	check(grid, "reads-rest", 620, 61, hx(gp.SurfaceContainer))
	checkDiffers(grid, "reads-clamped", 620, 87, hx(gp.SurfaceContainer))
	checkDiffers(grid, "reads-near-full", 600, 113, hx(gp.SurfaceContainer))
	save(outDir, "grid-heat.png", grid)

	// ---- 结果集自适应列宽 ----
	auto := renderAutoGrid(w, th)
	// 序号列固定 40 + 短内容列落到下限 + 长内容列停在上限，分隔线右端即列宽之和。
	edge := int(theme.ColumnMinWidth) + int(theme.ColumnMaxWidth) + 40 - 1
	headerLine := int(theme.HeaderRowHeight) - 1
	// 表头横线走 BorderLight 档（与外框同色），不再与行分隔线的 OutlineVariant 混用。
	if got := rightmostAt(auto, headerLine, screenW-1, hx(gp.BorderLight)); abs(got-edge) > 2 {
		failures++
		fmt.Printf("[FAIL] %-10s (%4d,%3d) got=%d want~=%d\n", "af-edge", edge, headerLine, got, edge)
	} else {
		fmt.Printf("[PASS] %-10s (%4d,%3d) got=%d want~=%d\n", "af-edge", edge, headerLine, got, edge)
	}
	save(outDir, "grid-autofit.png", auto)

	// ---- 列排序标记 ----
	// 排序列表头改主色并带箭头；未排序时整条表头都不该出现主色笔画。
	sortedShot := renderSortGrid(w, th, true)
	plainShot := renderSortGrid(w, th, false)
	sortInk := hasPrimaryInk(sortedShot, 0, screenW, 0, int(theme.HeaderRowHeight))
	plainInk := hasPrimaryInk(plainShot, 0, screenW, 0, int(theme.HeaderRowHeight))
	if !sortInk || plainInk {
		failures++
		fmt.Printf("[FAIL] %-10s sorted_header_ink=%t unsorted_header_ink=%t, want true/false\n", "sort-ink", sortInk, plainInk)
	} else {
		fmt.Printf("[PASS] %-10s sorted_header_ink=true unsorted_header_ink=false\n", "sort-ink")
	}
	save(outDir, "grid-sort.png", sortedShot)

	// ---- 列筛选：右键弹面板、生效短带、只画命中行 ----
	// 每一处正面断言都配一帧静止态对照，挡的都是「看着也对」的回归：
	// 短带只属于生效那一列（右邻列仍是 BorderLight，否则是整条表头变色）；
	// 静止态同一坐标必须是 BorderLight（否则主色来自别处，短带断言恒绿）；
	// 短带右缘就是该列最后一像素（标记若占宽，右缘会跟着列一起右移——排序箭头那一笔的学费）；
	// 面板出现处静止态必须是 Surface（否则那块底色本来就在那儿）。
	// 「命中 1 行」在像素上的全部后果就是第 2 行的分隔线不再画：第 1 行必须还在，
	// 两条一起才排除掉「一行都不画」这种同样让第 2 条线消失的走法。
	filteredShot := renderFilterGrid(w, th, true)
	plainFilterShot := renderFilterGrid(w, th, false)
	check(filteredShot, "filter-band", filterHeaderX, filterBandLineY, hx(gp.Primary))
	check(filteredShot, "filter-band-r", filterCol1Right+11, filterBandLineY, hx(gp.BorderLight))
	check(plainFilterShot, "filter-band-off", filterHeaderX, filterBandLineY, hx(gp.BorderLight))
	if got := rightmostAt(filteredShot, filterBandLineY, screenW-1, hx(gp.Primary)); abs(got-filterCol1Right) > 1 {
		failures++
		fmt.Printf("[FAIL] %-10s 短带右缘=%4d want~=%d\n", "filter-w", got, filterCol1Right)
	} else {
		fmt.Printf("[PASS] %-10s 短带右缘=%4d want~=%d\n", "filter-w", got, filterCol1Right)
	}
	check(filteredShot, "filter-panel", filterPanelX, filterPanelY, hx(gp.SurfaceContainerHigh))
	check(plainFilterShot, "filter-panel-off", filterPanelX, filterPanelY, hx(gp.Surface))
	checkDiffers(plainFilterShot, "filter-row1-seed", filterRowLineX, filterRow1LineY, hx(gp.Surface))
	check(filteredShot, "filter-row1-gone", filterRowLineX, filterRow1LineY, hx(gp.Surface))
	checkDiffers(filteredShot, "filter-row0-kept", filterRowLineX, filterRow0LineY, hx(gp.Surface))
	save(outDir, "grid-filter.png", filteredShot)

	// ---- 结果网格的选中档：与全程序同一对 token，且随强调色一起换 ----
	// 2026-09-23 之前这格用单层 PrimarySelected（主色 20% 蒙色、文字不动），浅底上蒙完
	// 只剩一点蓝味，用户视角就是「选中色没跟主题色」。改成 OptionVisual 的选中档之后
	// 底色是不透明 token，可以按十六进制精确比对（半透明叠加才只能 checkDiffers）。
	// 绿强调色那两组是这条断言的正面证据：期望值取自「切换强调色之后的当前色板」，
	// 组件若把选中色写死，蓝组会过而绿组必红。
	for _, tc := range []struct {
		name   string
		mode   theme.Mode
		accent string
	}{
		{"dark-blue", theme.ModeDark, config.AccentBlue},
		{"light-blue", theme.ModeLight, config.AccentBlue},
		{"dark-green", theme.ModeDark, config.AccentGreen},
		{"light-green", theme.ModeLight, config.AccentGreen},
	} {
		theme.SetMode(tc.mode)
		theme.SetAccent(tc.accent)
		hoverShot, shot := cellSelectionShot(w, th)
		sel, _ := components.OptionVisual(true, false)
		check(shot, tc.name+":cell-sel", cellSampleX(), cellRowY(1), hx(sel))
		// 两条负对照：一次点选只标记一格，同行右邻与同列上行都须留在表面色上。
		check(shot, tc.name+":cell-right", cellSampleX()+120, cellRowY(1), hx(theme.ColorSurface))
		check(shot, tc.name+":cell-rest", cellSampleX(), cellRowY(0), hx(theme.ColorSurface))
		// 悬停档同一片几何上重走一遍：指针还没按下，格底就该是 HoverControl。
		hov, _ := components.OptionVisual(false, true)
		check(hoverShot, tc.name+":cell-hover", cellSampleX(), cellRowY(1), hx(hov))
		// 同样两条负对照——「只刷一格、不刷整行」是这一档全部的争议所在，
		// 而它只有像素能证：底色一错，肉眼在整屏灰里分不出来。
		check(hoverShot, tc.name+":cell-hover-right", cellSampleX()+120, cellRowY(1), hx(theme.ColorSurface))
		check(hoverShot, tc.name+":cell-hover-below", cellSampleX(), cellRowY(0), hx(theme.ColorSurface))
		if tc.name == "light-green" {
			save(outDir, "grid-cell-selected.png", shot)
			save(outDir, "grid-cell-hover.png", hoverShot)
		}
	}
	theme.SetAccent(config.AccentBlue)

	// ---- 列表行三态（OptionVisual）真像素验证 ----
	// 「鼠标经过要有背景」是一句只有画面能证明的话：色板两两拉开、站点读了悬停电平，
	// 都不等于屏幕上真画出了一档底色。这里用进程内 input.Router 合成指针移动，
	// 把下拉展开后逐帧渲染成像素，再采样行的右端空白处。
	for _, tc := range []struct {
		name string
		mode theme.Mode
		pal  theme.Palette
	}{
		{"dark", theme.ModeDark, theme.DarkPalette()},
		{"light", theme.ModeLight, theme.LightPalette()},
	} {
		hoverShot, movedShot := dropdownLadderShots(w, th, tc.mode)
		check(hoverShot, tc.name+":row-base", ladderX, ladderRowY(0), hx(tc.pal.SurfaceContainerLow))
		check(hoverShot, tc.name+":row-hover", ladderX, ladderRowY(2), hx(tc.pal.HoverControl))
		check(hoverShot, tc.name+":row-sel", ladderX, ladderRowY(3), hx(tc.pal.PrimaryContainer))
		// 指针换行：上一行必须退回静止档，否则整列会糊成一片悬停色。
		check(movedShot, tc.name+":row-leave", ladderX, ladderRowY(2), hx(tc.pal.SurfaceContainerLow))
		check(movedShot, tc.name+":row-follow", ladderX, ladderRowY(0), hx(tc.pal.HoverControl))
		if tc.mode == theme.ModeLight {
			save(outDir, "dropdown-hover.png", hoverShot)
		}
	}

	// ---- 勾选框那一圈背景：任何指针状态下都不许出现 ----
	// 用户第二次报回「按钮的背景还是没去掉」之后，这一档的量法从「焦点收回来了没有」改成
	// 「悬停帧／持焦帧／取消勾选帧与静止帧是不是逐像素相同」。四帧里必须**没有一帧**画圈，
	// 而「没有一帧画圈」这句话单独看是恒绿的（整格没排版也满足），所以第一条断言是反向的
	// 对照：静止帧与勾上帧在这 36×36 盒子里必须差出勾来，差不到门槛就整组跳过并记 FAIL。
	for _, tc := range []struct {
		name string
		mode theme.Mode
	}{
		{"halo-dark", theme.ModeDark},
		{"halo-light", theme.ModeLight},
	} {
		idle, hover, focused, on, off, sawOn, sawOff, bad := checkableRingShots(w, th, tc.mode)
		x0, y0 := haloX, haloY+int(theme.InputHeight)
		x1, y1 := x0+haloSpan, y0+haloSpan
		if bad == "" && (!sawOn || !sawOff) {
			bad = fmt.Sprintf("点完两下勾=%t→%t，期望 true→false：点击根本没落在勾选框上", sawOn, sawOff)
		}
		_, _, drawn := maxDiff(idle, on, x0, y0, x1, y1)
		if bad == "" && drawn < haloRingMinDiff {
			bad = fmt.Sprintf("勾上帧与静止帧整盒只差 %d(<%d)：勾选框没排版或采样盒子没盖住它，后面的「没画圈」会是空断言",
				drawn, haloRingMinDiff)
		}
		if bad != "" {
			failures++
			fmt.Printf("[FAIL] %-10s 夹具不成立：%s\n", tc.name+":setup", bad)
			continue
		}
		fmt.Printf("[PASS] %-10s 整盒最大色差=%d：勾真的画在这一格里\n", tc.name+":drawn", drawn)
		for _, c := range []struct {
			suffix string
			frame  *image.RGBA
		}{
			{"ring-hover", hover},
			{"ring-focus", focused},
			{"ring-uncheck", off},
		} {
			x, y, d := maxDiff(idle, c.frame, x0, y0, x1, y1)
			if d > haloMaxAllowedDiff {
				failures++
				fmt.Printf("[FAIL] %-10s (%4d,%3d) 与静止帧差 %d(>%d)：这一圈又画出来了\n",
					tc.name+":"+c.suffix, x, y, d, haloMaxAllowedDiff)
				continue
			}
			fmt.Printf("[PASS] %-10s 整盒与静止帧最大差 %d(<=%d)\n", tc.name+":"+c.suffix, d, haloMaxAllowedDiff)
		}
		if tc.mode == theme.ModeLight {
			save(outDir, "checkbox-hover.png", hover)
			save(outDir, "checkbox-checked.png", on)
		}
	}

	// ---- 页签胶囊三档底色（SQL 页签 / SSH 会话页签共用 components.Chip）----
	// SSH 会话页签 2026-09-23 挂在这只胶囊上，于是它成了「选中档跟不跟随强调色」的
	// 第二处现场。和结果网格那档不同，页签选中底是品牌 10% 蒙色（半透明），算不出
	// 期望十六进制，所以正面证据只能靠「与静止档不同」＋「换强调色后与上一帧不同」。
	tabBlue := map[theme.Mode]*image.RGBA{}
	for _, tc := range []struct {
		name string
		mode theme.Mode
	}{
		{"tab-dark", theme.ModeDark},
		{"tab-light", theme.ModeLight},
	} {
		theme.SetMode(tc.mode)
		theme.SetAccent(config.AccentBlue)
		pal := theme.DarkPalette()
		if tc.mode == theme.ModeLight {
			pal = theme.LightPalette()
		}
		shot := tabStripTiers(w, th)
		checkDiffers(shot, tc.name+":sel", tabSampleX, tabRowY(0), hx(pal.SurfaceContainerLow))
		check(shot, tc.name+":hover", tabSampleX, tabRowY(1), hx(pal.HoverControl))
		// 负对照：静止那颗仍留在带底色上（悬停不串行），且选中档与悬停档不是同一色。
		check(shot, tc.name+":idle", tabSampleX, tabRowY(2), hx(pal.SurfaceContainerLow))
		checkDistinct(shot, shot, tc.name+":tiers", tabSampleX, tabRowY(0), tabRowY(1))
		tabBlue[tc.mode] = shot
		if tc.mode == theme.ModeDark {
			save(outDir, "tab-strip-tiers.png", shot)
		}
	}
	for _, tc := range []struct {
		name string
		mode theme.Mode
	}{
		{"tab-dark", theme.ModeDark},
		{"tab-light", theme.ModeLight},
	} {
		theme.SetMode(tc.mode)
		theme.SetAccent(config.AccentGreen)
		shot := tabStripTiers(w, th)
		checkDistinct(tabBlue[tc.mode], shot, tc.name+":sel-accent", tabSampleX, tabRowY(0), tabRowY(0))
	}
	theme.SetAccent(config.AccentBlue)

	// ---- 页签上的执行中圆点（§6.20 第一批①：状态栏说不出「哪几页」在跑）----
	// 圆点是实心品牌色，算得出期望十六进制；两张胶囊同框，静止那张就是现成的负对照。
	// 断言形状是「这一行上有几个品牌色像素」而不是「第几像素是什么颜色」：
	// Chip 把内容画满整条约束宽度（回报的却是自然宽度），写死的横坐标会随排版漂走。
	// 光读 page.Running 证明不了屏幕上真有个点，所以这一档只能在像素上钉。
	busyBlue := map[theme.Mode]*image.RGBA{}
	busyCx := map[theme.Mode]int{}
	for _, tc := range []struct {
		name string
		mode theme.Mode
	}{
		{"busy-dark", theme.ModeDark},
		{"busy-light", theme.ModeLight},
	} {
		theme.SetMode(tc.mode)
		theme.SetAccent(config.AccentBlue)
		shot := busyDotStrip(w, th)
		primary := hx(theme.ColorPrimary)
		yBusy, yIdle := tabRowY(0), tabRowY(1)
		first, last, n := hexSpan(shot, yBusy, primary)
		// 6dp 圆点的实心芯：两端各被抗锯齿吃掉约 1px，实测 4 个。
		if n < 4 || n > 8 {
			failures++
			fmt.Printf("[FAIL] %-10s 执行中那一行扫不到 6dp 圆点: 像素数=%d 区间=[%d,%d] want≈6 want=%s\n",
				tc.name+":dot", n, first, last, primary)
			continue
		}
		fmt.Printf("[PASS] %-10s 圆点跨 x∈[%d,%d] 实心像素=%d want≈6\n", tc.name+":dot", first, last, n)
		iFirst, iLast, iN := hexSpan(shot, yIdle, primary)
		if iN != 0 {
			failures++
			fmt.Printf("[FAIL] %-10s 静止那颗上也扫到 %d 个品牌色像素，区间=[%d,%d]：圆点串到没在跑的页签上了\n",
				tc.name+":idle", iN, iFirst, iLast)
		} else {
			fmt.Printf("[PASS] %-10s 静止那一行品牌色像素=0\n", tc.name+":idle")
		}
		cx := (first + last) / 2
		// 换强调色必须真的换色：圆点取的是 theme.ColorPrimary，不是硬编码的 #3B82F6。
		// 与上一档比的是同一个像素位置，排版差异不会混进来。
		busyBlue[tc.mode] = shot
		busyCx[tc.mode] = cx
		if tc.mode == theme.ModeDark {
			save(outDir, "tab-busy-dot.png", shot)
		}
	}
	for _, tc := range []struct {
		name string
		mode theme.Mode
	}{
		{"busy-dark", theme.ModeDark},
		{"busy-light", theme.ModeLight},
	} {
		if busyBlue[tc.mode] == nil {
			continue // 上一档就没扫到圆点，这里不比
		}
		theme.SetMode(tc.mode)
		theme.SetAccent(config.AccentGreen)
		shot := busyDotStrip(w, th)
		checkDistinct(busyBlue[tc.mode], shot, tc.name+":dot-accent", busyCx[tc.mode], tabRowY(0), tabRowY(0))
	}
	theme.SetAccent(config.AccentBlue)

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

	// ---- 工作台阻塞链：长实例名不许把红色等待时长顶出卡片 ----
	// 探测窗按实测定：卡片体内过得了色相判据的只有两处——左侧的 Oracle 徽标
	// （右缘 x=89）与「最长挂起 90 s」（x∈[515,581]，y∈[211,222]）。x 上界取 600
	// 把 x=603 的右边框关在外面（那道框是主色 0x66 蒙色，逐行都红），y∈[196,244)
	// 把 y=164/y=279 两道横边框关在外面。
	// 于是「最靠右的红像素」就是这一行的健康度：修复态 581，实例名退回 Rigid 的
	// 回归态整串红字一个像素都不画，探测值退回徽标的 89。阈值 560 两侧都有余量。
	chainShot := renderBenchChains(w, th)
	save(outDir, "bench-chain.png", chainShot)
	chainInk := rightmostErrorInk(chainShot, benchChainColW-20, benchChainTextY0, benchChainTextY1)
	chainStatus := "PASS"
	if chainInk < benchChainColW-60 {
		chainStatus = "FAIL"
		failures++
	}
	fmt.Printf("[%s] %-10s 红字右缘=%4d want∈[%d,%d)\n", chainStatus, "chain-wait", chainInk, benchChainColW-60, benchChainColW-20)

	checkFieldDescenders(w, th)

	if failures > 0 {
		fmt.Printf("FAILED: %d 项像素采样不符\n", failures)
		os.Exit(1)
	}
	fmt.Println("done, png saved to", outDir)
}
