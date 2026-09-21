// Command editorprobe 无头渲染单行编辑器盒并逐像素扫描墨水行，
// 验证文字/占位符/选区相对盒体的垂直居中。仅开发诊断用。
package main

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/app"
	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	gvcode "github.com/oligo/gvcode"
	"github.com/oligo/gvcode/editor"

	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/theme"
)

type scanResult struct {
	inkTop    int
	inkBottom int
	rows      int
}

// classify 返回该像素的类别：0=背景 1=文字/提示 2=选区背景
func classify(c color.RGBA, bg, text, sel color.NRGBA) int {
	dist := func(a color.RGBA, b color.NRGBA) int {
		dr, dg, db := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
		return dr*dr + dg*dg + db*db
	}
	dt, ds := dist(c, text), dist(c, sel)
	dbg := dist(c, bg)
	if dbg <= dt && dbg <= ds {
		return 0
	}
	if ds < dt {
		return 2
	}
	return 1
}

// blendOver 将半透明前景合成到不透明底色上。
func blendOver(src, dst color.NRGBA) color.NRGBA {
	a := float32(src.A) / 255
	return color.NRGBA{
		R: uint8(float32(src.R)*a + float32(dst.R)*(1-a)),
		G: uint8(float32(src.G)*a + float32(dst.G)*(1-a)),
		B: uint8(float32(src.B)*a + float32(dst.B)*(1-a)),
		A: 0xFF,
	}
}

func scanRows(img *image.RGBA, rect image.Rectangle, bg, textC, selC color.NRGBA) scanResult {
	res := scanResult{inkTop: -1, inkBottom: -1}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		hasInk := false
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if classify(img.RGBAAt(x, y), bg, textC, selC) != 0 {
				hasInk = true
				break
			}
		}
		if hasInk {
			if res.inkTop < 0 {
				res.inkTop = y
			}
			res.inkBottom = y
			res.rows++
		}
	}
	return res
}

func render(scale float32, content, hint string, selectAll bool) (*image.RGBA, image.Rectangle) {
	w, err := headless.NewWindow(300, 90)
	if err != nil {
		fmt.Println("FATAL:", err)
		return nil, image.Rectangle{}
	}
	defer w.Release()

	theme.SetMode(theme.ModeDark)
	th := theme.New()
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(300, 90), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
	gtx := app.NewContext(&ops, e)

	// 窗口底色
	paint.Fill(gtx.Ops, theme.ColorSurface)

	// 盒：30dp 高，位于 (20,20)dp
	boxDp := 30
	boxPx := image.Rect(20, 20, 280, 20+int(float32(boxDp)*scale))
	defer clip.Rect(boxPx).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, theme.ColorSurfaceContainerLow)

	// 在盒内布局编辑器（模拟 layoutEditorBox：inset 6dp）
	inset := int(6 * scale)
	availPx := int(float32(boxDp-12) * scale)
	trans := op.Offset(boxPx.Min.Add(image.Pt(inset, inset))).Push(gtx.Ops)
	gtx.Constraints = gio.Constraints{
		Min: image.Pt(0, availPx),
		Max: image.Pt(boxPx.Dx()-2*inset, availPx),
	}
	var ed widget.Editor
	ed.SingleLine = true
	if content != "" {
		ed.SetText(content)
	}
	if selectAll {
		ed.SetCaret(0, len([]rune(content)))
		gtx.Execute(key.FocusCmd{Tag: &ed})
	}
	components.SingleLineEditor(gtx, th, &ed, hint)
	trans.Pop()

	if err := w.Frame(gtx.Ops); err != nil {
		fmt.Println("FATAL frame:", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 300, 90))
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL shot:", err)
	}
	rgba := image.NewRGBA(boxPx)
	for y := boxPx.Min.Y; y < boxPx.Max.Y; y++ {
		for x := boxPx.Min.X; x < boxPx.Max.X; x++ {
			rgba.Set(x, y, img.At(x, y))
		}
	}
	return rgba, boxPx
}

func report(scale float32, name string, content, hint string, selectAll bool) {
	img, boxPx := render(scale, content, hint, selectAll)
	if img == nil {
		return
	}
	boxBg := theme.ColorSurfaceContainerLow
	selC := blendOver(theme.ColorTextSelection, boxBg)
	res := scanRows(img, image.Rect(boxPx.Min.X+2, boxPx.Min.Y+1, boxPx.Max.X-2, boxPx.Max.Y-1),
		boxBg, theme.ColorOnSurface, selC)
	if res.inkTop < 0 {
		fmt.Printf("scale=%.2f %-12s NO INK DETECTED\n", scale, name)
		return
	}
	center := float32(res.inkTop+res.inkBottom) / 2
	boxCenter := float32(boxPx.Min.Y+boxPx.Max.Y) / 2
	fmt.Printf("scale=%.2f %-12s ink=[%d..%d] center=%.1f boxCenter=%.1f dev=%+.1fpx\n",
		scale, name, res.inkTop, res.inkBottom, center, boxCenter, center-boxCenter)
}

func main() {
	for _, s := range []float32{1.0, 1.25, 1.4, 1.45, 1.5} {
		report(s, "text", "dasda", "", false)
		report(s, "hint", "", "请求 URL", false)
		report(s, "selection", "dasda select", "", true)
		reportGvcode(s, true)
		reportGvcode(s, false)
		reportCompletionRow(s, false)
		reportCompletionRow(s, true)
	}
	fmt.Println("done")
}

// reportCompletionRow 复刻补全浮层一行的几何（3dp 上下内缩 + 编辑器字体字号的
// 候选词 + 10.5sp 类型说明，基线对齐），量出墨迹中心相对行带中心的偏差。
// applyShift=true 时套用 components.InkCentered，用于验证修正量。
func reportCompletionRow(scale float32, applyShift bool) {
	w, err := headless.NewWindow(600, 160)
	if err != nil {
		fmt.Println("FATAL:", err)
		return
	}
	defer w.Release()

	theme.SetMode(theme.ModeLight)
	th := theme.New()

	card := image.Rectangle{}
	applied := 0
	const rows = 3
	rowText := [rows]string{"FROM", "FULL JOIN", "flow"}
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(600, 160), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
	gtx := app.NewContext(&ops, e)
	paint.Fill(gtx.Ops, theme.ColorSurface)
	capH := components.CapHeightPx(gtx, th, theme.CurrentEditorFont(), theme.CurrentEditorTextSize())
	// 完整复刻浮层链路：Card → 纵向 Flex → 行 Clickable → Background → Inset → 基线 Flex。
	trans := op.Offset(image.Pt(10, 20)).Push(gtx.Ops)
	gtx.Constraints = gio.Constraints{Max: image.Pt(580, 140)}
	popupGtx := gtx
	width := gtx.Dp(320)
	popupGtx.Constraints.Min = image.Pt(width, 0)
	popupGtx.Constraints.Max = image.Pt(width, gtx.Dp(22*rows+4))
	var clicks [rows]widget.Clickable
	dims := components.Card(popupGtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant,
		func(gtx gio.Context) gio.Dimensions {
			var children [rows]gio.FlexChild
			for i := 0; i < rows; i++ {
				idx := i
				children[i] = gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					bg := theme.ColorSurfaceContainerHigh
					if idx == 0 {
						bg = theme.ColorSecondaryContainer
					}
					return clicks[idx].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
							return gio.Inset{Top: unit.Dp(3), Bottom: unit.Dp(3), Left: unit.Dp(10), Right: unit.Dp(8)}.Layout(gtx,
								func(gtx gio.Context) gio.Dimensions {
									content := func(gtx gio.Context) gio.Dimensions {
										return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Baseline}.Layout(gtx,
											gio.Rigid(func(gtx gio.Context) gio.Dimensions {
												label := material.Body1(th.Theme, rowText[idx])
												label.Font = theme.CurrentEditorFont()
												label.TextSize = theme.CurrentEditorTextSize()
												label.Color = theme.ColorOnSurface
												label.MaxLines = 1
												return label.Layout(gtx)
											}),
											gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
												return gio.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
											}),
											gio.Rigid(func(gtx gio.Context) gio.Dimensions {
												label := material.Body1(th.Theme, "关键字")
												label.Color = theme.ColorOutline
												label.TextSize = unit.Sp(10.5)
												label.MaxLines = 1
												return label.Layout(gtx)
											}),
										)
									}
									var d gio.Dimensions
									if applyShift {
										d = components.InkCentered(gtx, capH, content)
									} else {
										d = content(gtx)
									}
									if applied == 0 {
										applied = components.InkCenterShift(d.Size.Y, d.Baseline, capH)
									}
									return d
								})
						})
					})
				})
			}
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children[:]...)
		})
	trans.Pop()
	card = image.Rect(10, 20, 10+dims.Size.X, 20+dims.Size.Y)
	if err := w.Frame(gtx.Ops); err != nil {
		fmt.Println("FATAL frame:", err)
		return
	}
	img := image.NewRGBA(image.Rect(0, 0, 600, 160))
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL shot:", err)
		return
	}

	bgC := theme.ColorSecondaryContainer
	near := func(c color.RGBA, n color.NRGBA) bool {
		dr, dg, db := int(c.R)-int(n.R), int(c.G)-int(n.G), int(c.B)-int(n.B)
		if dr < 0 {
			dr = -dr
		}
		if dg < 0 {
			dg = -dg
		}
		if db < 0 {
			db = -db
		}
		return dr <= 2 && dg <= 2 && db <= 2
	}
	// 高亮行带：在卡片内取一列无文字的 x，找 SecondaryContainer 的连续段。
	scanX := card.Min.X + 40
	bandTop, bandBot := -1, -1
	for y := card.Min.Y; y < card.Max.Y; y++ {
		if near(img.RGBAAt(scanX, y), bgC) {
			if bandTop < 0 {
				bandTop = y
			}
			bandBot = y
		}
	}
	if bandTop < 0 {
		fmt.Printf("scale=%.2f completion-row NO BAND, card=%v shift=%d\n", scale, card, applied)
		return
	}
	// 墨迹：只取左列候选词，右侧类型标签字号不同会干扰读数。
	// 行带顶边与卡片描边重合，跳过 2px 再扫，否则描边会被当成墨迹。
	inkTop, inkBottom := -1, -1
	for y := bandTop + 2; y <= bandBot; y++ {
		for x := card.Min.X + 2; x < card.Max.X-90; x++ {
			c := img.RGBAAt(x, y)
			dr, dg, db := int(c.R)-int(bgC.R), int(c.G)-int(bgC.G), int(c.B)-int(bgC.B)
			if dr*dr+dg*dg+db*db > 45*45 {
				if inkTop < 0 {
					inkTop = y
				}
				inkBottom = y
				break
			}
		}
	}
	if inkTop < 0 {
		fmt.Printf("scale=%.2f completion-row NO INK, band=[%d..%d] shift=%d\n", scale, bandTop, bandBot, applied)
		return
	}
	inkCenter := float32(inkTop+inkBottom) / 2
	bandCenter := float32(bandTop+bandBot) / 2
	mode := "raw"
	if applyShift {
		mode = "shifted"
	}
	fmt.Printf("scale=%.2f completion-row-%-8s band=[%d..%d] h=%d ink=[%d..%d] above=%d below=%d dev=%+.1fpx capH=%d shift=%+d\n",
		scale, mode, bandTop, bandBot, bandBot-bandTop+1, inkTop, inkBottom,
		inkTop-bandTop, bandBot-inkBottom, inkCenter-bandCenter, capH, applied)
}

// reportGvcode 渲染 gvcode 编辑器（SQL 编辑器同款配置），验证
// 选区背景居中（selectAll=true）与关键字着色（selectAll=false）。
func reportGvcode(scale float32, selectAll bool) {
	w, err := headless.NewWindow(420, 160)
	if err != nil {
		fmt.Println("FATAL:", err)
		return
	}
	defer w.Release()

	theme.SetMode(theme.ModeDark)
	th := theme.New()
	content := "SELECT a FROM t1 WHERE x = 1"

	var img *image.RGBA
	var boxRect image.Rectangle
	// 编辑器跨帧复用（模拟真实应用的长生命周期组件），
	// 第一帧排版后 cellOverflow 才可用，第二帧裁剪放宽生效。
	var ed editor.Editor
	ed.Font = theme.CurrentEditorFont()
	ed.TextSize = theme.CurrentEditorTextSize()
	ed.LineHeight = theme.CurrentEditorLineHeight()
	ed.LineHeightScale = 1
	ed.SetText(content)
	es := gvcode.NewEditor(th.Theme, &ed)
	es.Font = ed.Font
	es.TextSize = ed.TextSize
	es.LineHeight = ed.LineHeight
	es.LineHeightScale = 1
	es.Color = theme.ColorOnSurface
	es.SelectionColor = theme.ColorTextSelection
	es.LineHighlightColor = color.NRGBA{A: 0}

	// 两帧：第一帧注册焦点并排版，第二帧选区背景与放宽裁剪生效。
	for pass := 0; pass < 2; pass++ {
		var ops op.Ops
		e := app.FrameEvent{Size: image.Pt(420, 160), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
		gtx := app.NewContext(&ops, e)

		paint.Fill(gtx.Ops, theme.ColorSurface)
		boxRect = image.Rect(20, 20, 400, 150)
		boxClip := clip.Rect(boxRect).Push(gtx.Ops)
		paint.Fill(gtx.Ops, theme.ColorEditorSurface)
		boxClip.Pop()

		trans := op.Offset(boxRect.Min.Add(image.Pt(12, 12))).Push(gtx.Ops)
		gtx.Constraints = gio.Constraints{Max: image.Pt(380, 120)}

		if pass == 1 && selectAll {
			ed.SetCaret(0, len([]rune(content)))
			gtx.Execute(key.FocusCmd{Tag: &ed})
		}
		// 关键字着色验证：SELECT [0,6) 橙、FROM [9,13) 蓝、WHERE [17,22) 绿
		styleMacro := op.Record(gtx.Ops)
		paint.ColorOp{Color: color.NRGBA{R: 0xE5, G: 0x8F, B: 0x4E, A: 0xFF}}.Add(gtx.Ops)
		orange := styleMacro.Stop()
		styleMacro2 := op.Record(gtx.Ops)
		paint.ColorOp{Color: color.NRGBA{R: 0x89, G: 0xB4, B: 0xFA, A: 0xFF}}.Add(gtx.Ops)
		blue := styleMacro2.Stop()
		styleMacro3 := op.Record(gtx.Ops)
		paint.ColorOp{Color: color.NRGBA{R: 0xA6, G: 0xE3, B: 0xA1, A: 0xFF}}.Add(gtx.Ops)
		green := styleMacro3.Stop()
		ed.UpdateTextStyles([]*editor.TextStyle{
			{TextRange: editor.TextRange{Start: 0, End: 6}, Color: orange},
			{TextRange: editor.TextRange{Start: 9, End: 13}, Color: blue},
			{TextRange: editor.TextRange{Start: 17, End: 22}, Color: green},
		})
		es.Layout(gtx)
		trans.Pop()

		if err := w.Frame(gtx.Ops); err != nil {
			fmt.Println("FATAL frame:", err)
			return
		}
		if pass == 1 {
			img = image.NewRGBA(image.Rect(0, 0, 420, 160))
			if err := w.Screenshot(img); err != nil {
				fmt.Println("FATAL shot:", err)
				return
			}
		}
	}

	rect := boxRect
	bgC := theme.ColorEditorSurface
	selC := blendOver(theme.ColorTextSelection, bgC)
	var inkTop, inkBottom, selTop, selBottom int = -1, -1, -1, -1
	styledRows := map[string][2]int{"orange": {-1, -1}, "blue": {-1, -1}, "green": {-1, -1}}
	kwColors := map[string]color.NRGBA{
		"orange": {R: 0xE5, G: 0x8F, B: 0x4E, A: 0xFF},
		"blue":   {R: 0x89, G: 0xB4, B: 0xFA, A: 0xFF},
		"green":  {R: 0xA6, G: 0xE3, B: 0xA1, A: 0xFF},
	}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		hasInk, hasSel := false, false
		hasKw := map[string]bool{}
		for x := rect.Min.X; x < rect.Max.X; x++ {
			c := img.RGBAAt(x, y)
			switch classify(c, bgC, theme.ColorOnSurface, selC) {
			case 1:
				hasInk = true
			case 2:
				hasSel = true
			}
			for name, kc := range kwColors {
				dr, dg, db := int(c.R)-int(kc.R), int(c.G)-int(kc.G), int(c.B)-int(kc.B)
				if dr*dr+dg*dg+db*db < 900 {
					hasKw[name] = true
				}
			}
		}
		if hasInk {
			if inkTop < 0 {
				inkTop = y
			}
			inkBottom = y
		}
		if hasSel {
			if selTop < 0 {
				selTop = y
			}
			selBottom = y
		}
		for name := range kwColors {
			if hasKw[name] {
				if r := styledRows[name]; r[0] < 0 {
					styledRows[name] = [2]int{y, y}
				} else {
					styledRows[name] = [2]int{r[0], y}
				}
			}
		}
	}
	if inkTop < 0 || selTop < 0 {
		fmt.Printf("scale=%.2f gvcode-selection NO INK (ink=%v sel=%v)\n", scale, inkTop, selTop)
		return
	}
	inkCenter := float32(inkTop+inkBottom) / 2
	selCenter := float32(selTop+selBottom) / 2
	name := "gvcode-selection"
	if !selectAll {
		name = "gvcode-styles"
	}
	fmt.Printf("scale=%.2f %s ink=[%d..%d] sel=[%d..%d] dev=%+.1fpx styled=%v\n",
		scale, name, inkTop, inkBottom, selTop, selBottom, inkCenter-selCenter, styledRows)
}
