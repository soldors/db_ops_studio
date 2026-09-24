// Command editorprobe 无头渲染单行编辑器盒并逐像素扫描墨水行，
// 验证文字/占位符相对盒体的垂直居中。仅开发诊断用。
//
// 局限：gioui.org/gpu/headless 的 Window 只把 ops 交给 GPU 画一遍，不跑 input
// 事件路由，因此本命令里所有 key.FocusCmd 都是空操作，gtx.Focused(tag) 恒为假。
// widget.Editor 的选区背景与光标都要求焦点（paintSelection 非焦点直接 return），
// 所以这两样在这里量不到；需要跨帧事件时用 internal/ui/components 里的
// input.Router 夹具（router_harness_test.go），或落到实机验收。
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

// dumpFields 把真实输入框的两种可读状态（正文 / 空态占位符）按 6 倍放大存成
// PNG，用来看正文是否落在整格正中、降部是否完整。选区与光标见文件头的局限说明：
// 无头窗口拿不到焦点，这两样画不出来。
func dumpFields(scale float32) {
	const zoom = 6
	w, err := headless.NewWindow(420, 280)
	if err != nil {
		fmt.Println("FATAL:", err)
		return
	}
	defer w.Release()
	theme.SetMode(theme.ModeLight)
	th := theme.New()

	names := []string{"field-text", "field-hint"}
	var tfs [2]components.TextField
	for i, name := range names {
		tfs[i].Width = unit.Dp(240)
		if name == "field-hint" {
			tfs[i].Placeholder = "例如：生产-ERP主库"
		} else {
			tfs[i].Editor.SetText("pgsql")
		}
	}
	boxes := make([]image.Rectangle, len(names))

	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(420, 280), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
	gtx := app.NewContext(&ops, e)
	paint.Fill(gtx.Ops, theme.ColorSurface)
	for i := range tfs {
		y0 := int(float32(10+i*36) * scale)
		trans := op.Offset(image.Pt(int(20*scale), y0)).Push(gtx.Ops)
		gtx.Constraints = gio.Constraints{Min: image.Point{}, Max: image.Pt(int(300*scale), int(60*scale))}
		dims := tfs[i].Layout(gtx, th)
		trans.Pop()
		boxes[i] = image.Rect(int(20*scale), y0, int(20*scale)+dims.Size.X, y0+dims.Size.Y)
	}
	if err := w.Frame(&ops); err != nil {
		fmt.Println("FATAL frame:", err)
		return
	}
	img := image.NewRGBA(image.Rect(0, 0, 420, 280))
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL shot:", err)
		return
	}
	for i, box := range boxes {
		res := scanInk(img, inkWindow(box.Min.X+int(6*scale), box.Min.Y, box.Max.Y, scale), theme.ColorSurfaceContainer)
		fmt.Printf("%-13s 盒高=%2dpx 墨迹=[%+d..%+d] 高=%2dpx\n",
			names[i], box.Dy(), res.inkTop-box.Min.Y, res.inkBottom-box.Min.Y, res.rows)
		crop := image.Rect(box.Min.X, box.Min.Y, box.Min.X+int(120*scale), box.Max.Y)
		out := image.NewRGBA(image.Rect(0, 0, crop.Dx()*zoom, crop.Dy()*zoom))
		b := out.Bounds()
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				out.Set(x, y, img.At(crop.Min.X+x/zoom, crop.Min.Y+y/zoom))
			}
		}
		path := filepath.Join(os.TempDir(), fmt.Sprintf("%s-%.2f.png", names[i], scale))
		f, err := os.Create(path)
		if err != nil {
			fmt.Println("save failed:", err)
			continue
		}
		_ = png.Encode(f, out)
		f.Close()
		fmt.Println("saved", path, "box=", box)
	}
}

// fieldScan 渲染一格「盒子 + 单行编辑器」并量出框内墨迹行。盒子怎么搭由调用方
// 给，这样真实 components.TextField 与负对照「旧几何」走同一套测量代码。
// 盒自身有 1px 描边，扫时上下各让开 2px、左侧从文字起点之后开始，免得把描边当成墨迹。
func fieldScan(scale float32, box func(gtx gio.Context, th *theme.Theme) gio.Dimensions) (image.Rectangle, scanResult) {
	w, err := headless.NewWindow(420, 280)
	if err != nil {
		fmt.Println("FATAL:", err)
		return image.Rectangle{}, scanResult{}
	}
	defer w.Release()

	theme.SetMode(theme.ModeLight)
	th := theme.New()
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(420, 280), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
	gtx := app.NewContext(&ops, e)
	paint.Fill(gtx.Ops, theme.ColorSurfaceContainer)

	x0, y0 := int(20*scale), int(20*scale)
	trans := op.Offset(image.Pt(x0, y0)).Push(gtx.Ops)
	gtx.Constraints = gio.Constraints{Min: image.Point{}, Max: image.Pt(int(300*scale), int(60*scale))}
	dims := box(gtx, th)
	trans.Pop()

	img := image.NewRGBA(image.Rect(0, 0, 420, 280))
	if err := w.Frame(gtx.Ops); err != nil {
		fmt.Println("FATAL frame:", err)
		return image.Rectangle{}, scanResult{}
	}
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL shot:", err)
		return image.Rectangle{}, scanResult{}
	}
	boxPx := image.Rect(x0, y0, x0+dims.Size.X, y0+dims.Size.Y)
	// 文字从盒左边 6dp 内缩之后起笔；纵向上下各让 2px 躲开描边。
	textStartX := boxPx.Min.X + int(6*scale)
	scan := inkWindow(textStartX, boxPx.Min.Y, boxPx.Max.Y, scale)
	return boxPx, scanInk(img, scan, theme.ColorSurfaceContainer)
}

// inkWindow 给出「相对文字起点」的取样窗：横向从笔起 3px 到 110px，纵向上下各让
// 2px。盒与参照必须走同一个窗口，否则参照多扫的那几个字形（长串里括号的顶弧）会
// 被当成「盒里少了一行」。
func inkWindow(textStartX, top, bottom int, scale float32) image.Rectangle {
	x0 := textStartX + 3
	return image.Rect(x0, top+2, x0+int(110*scale), bottom-2)
}

func textFieldScan(scale float32, content string) (image.Rectangle, scanResult) {
	return fieldScan(scale, func(gtx gio.Context, th *theme.Theme) gio.Dimensions {
		tf := components.TextField{Width: unit.Dp(240)}
		tf.Editor.SetText(content)
		return tf.Layout(gtx, th)
	})
}

// legacyFieldScan 是负对照：28dp 盒 + 上下各 6dp 内缩，也就是修复前 TextField 的
// 形状。它必须被这套测量判成「被裁」，否则说明测量对真实缺陷不敏感。
func legacyFieldScan(scale float32, content string) (image.Rectangle, scanResult) {
	return fieldScan(scale, func(gtx gio.Context, th *theme.Theme) gio.Dimensions {
		var ed widget.Editor
		ed.SetText(content)
		gtx.Constraints.Min.Y = gtx.Dp(theme.InputHeight)
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
		gtx.Constraints.Min.X = gtx.Dp(240)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant,
			gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Top: unit.Dp(6), Right: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(6)}.Layout(gtx,
					func(gtx gio.Context) gio.Dimensions {
						return components.SingleLineEditor(gtx, th, &ed, "")
					})
			})
	})
}

// refEditorScan 是同字号、同字族、给足高度的裸编辑器：它给出的就是「这串字自然
// 有多少行墨水」，textFieldScan 少掉的行就是被裁掉的。
func refEditorScan(scale float32, content string) scanResult {
	w, err := headless.NewWindow(420, 280)
	if err != nil {
		fmt.Println("FATAL:", err)
		return scanResult{}
	}
	defer w.Release()

	theme.SetMode(theme.ModeLight)
	th := theme.New()
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(420, 280), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
	gtx := app.NewContext(&ops, e)
	paint.Fill(gtx.Ops, theme.ColorSurfaceContainer)

	var ed widget.Editor
	ed.SingleLine = true
	ed.SetText(content)
	trans := op.Offset(image.Pt(int(20*scale), int(20*scale))).Push(gtx.Ops)
	gtx.Constraints = gio.Constraints{Min: image.Point{}, Max: image.Pt(int(300*scale), int(60*scale))}
	me := material.Editor(th.Theme, &ed, "")
	me.Font = theme.CurrentUIFont()
	me.TextSize = unit.Sp(12.5)
	me.Color = theme.ColorOnSurface
	me.Layout(gtx)
	trans.Pop()

	img := image.NewRGBA(image.Rect(0, 0, 420, 280))
	if err := w.Frame(gtx.Ops); err != nil {
		fmt.Println("FATAL frame:", err)
		return scanResult{}
	}
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL shot:", err)
		return scanResult{}
	}
	// 参照同样从「内容顶边下方 2px」起扫，与盒内窗口对齐。
	res := scanInk(img, inkWindow(int(20*scale), int(20*scale), int(80*scale), scale), theme.ColorSurfaceContainer)
	// 换算成「相对编辑器自身顶边」，与盒内读数同一坐标系。
	res.inkTop -= int(20 * scale)
	res.inkBottom -= int(20 * scale)
	return res
}

// reportField 把真实输入框与负对照「旧几何」（修复前的 28dp 盒 + 上下各 6dp
// 内缩）放在同一把尺下比：参照是裸编辑器，它给的是「这串字自然有多少行墨水」，
// 盒里少掉的行就是被裁掉的。旧几何必须报「被裁」，否则这把尺不灵。
func reportField(scale float32, content string) {
	ref := refEditorScan(scale, content)
	for _, c := range []struct {
		name string
		scan func(float32, string) (image.Rectangle, scanResult)
	}{{"输入框", textFieldScan}, {"旧几何(对照)", legacyFieldScan}} {
		box, res := c.scan(scale, content)
		flag := "完整"
		if res.rows < ref.rows {
			flag = fmt.Sprintf("被裁 %d 行", ref.rows-res.rows)
		}
		fmt.Printf("%-14s scale=%.2f %-28s 自然=%2dpx[%+d..%+d] 盒高=%2dpx 墨迹=[%+d..%+d] 高=%2dpx 下隙=%dpx → %s\n",
			c.name, scale, content, ref.rows, ref.inkTop, ref.inkBottom, box.Dy(),
			res.inkTop-box.Min.Y, res.inkBottom-box.Min.Y, res.rows,
			box.Max.Y-1-res.inkBottom, flag)
	}
}

// scanInk 返回矩形内「与底色有任何差别」的行（首行/末行/计数）。阈值放到
// 单通道 4/255：这样「被裁掉」与「只是抗锯齿太淡」能分开——真被裁的行是
// 一个像素都不存在的，太淡的行仍然数得到。
func scanInk(img *image.RGBA, rect image.Rectangle, bg color.NRGBA) scanResult {
	res := scanResult{inkTop: -1, inkBottom: -1}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			p := img.RGBAAt(x, y)
			d := func(a, b uint8) int {
				if a > b {
					return int(a - b)
				}
				return int(b - a)
			}
			if d(p.R, bg.R) > 4 || d(p.G, bg.G) > 4 || d(p.B, bg.B) > 4 {
				if res.inkTop < 0 {
					res.inkTop = y
				}
				res.inkBottom = y
				res.rows++
				break
			}
		}
	}
	return res
}

// labelRef 在足够高的带里画一段 material 文字，作为「这串字自然有多少行墨迹」
// 的参照。底色铺成下拉/输入框的容器色，扫到的就只剩字形。
func labelRef(scale float32, content string, size unit.Sp) scanResult {
	w, err := headless.NewWindow(420, 280)
	if err != nil {
		fmt.Println("FATAL:", err)
		return scanResult{}
	}
	defer w.Release()

	theme.SetMode(theme.ModeLight)
	th := theme.New()
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(420, 280), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
	gtx := app.NewContext(&ops, e)
	paint.Fill(gtx.Ops, theme.ColorSurfaceContainerLow)

	trans := op.Offset(image.Pt(int(20*scale), int(20*scale))).Push(gtx.Ops)
	gtx.Constraints = gio.Constraints{Min: image.Point{}, Max: image.Pt(int(240*scale), int(100*scale))}
	lbl := material.Body1(th.Theme, content)
	lbl.Color = theme.ColorOnSurface
	lbl.TextSize = size
	lbl.MaxLines = 1
	lbl.Layout(gtx)
	trans.Pop()

	img := image.NewRGBA(image.Rect(0, 0, 420, 280))
	if err := w.Frame(gtx.Ops); err != nil {
		fmt.Println("FATAL frame:", err)
		return scanResult{}
	}
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL shot:", err)
		return scanResult{}
	}
	return scanInk(img, image.Rect(int(20*scale)+2, 0, int(150*scale), 280), theme.ColorSurfaceContainerLow)
}

// selectScan 渲染真实 components.SelectBox 的关闭态，量显示文字的墨迹行与盒高。
func selectScan(scale float32, content string) (image.Rectangle, scanResult) {
	w, err := headless.NewWindow(420, 280)
	if err != nil {
		fmt.Println("FATAL:", err)
		return image.Rectangle{}, scanResult{}
	}
	defer w.Release()

	theme.SetMode(theme.ModeLight)
	th := theme.New()
	var ops op.Ops
	e := app.FrameEvent{Size: image.Pt(420, 280), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
	gtx := app.NewContext(&ops, e)
	paint.Fill(gtx.Ops, theme.ColorSurfaceContainerLow)

	sb := components.NewSelectBox([]string{content}, "")
	x0, y0 := int(20*scale), int(20*scale)
	trans := op.Offset(image.Pt(x0, y0)).Push(gtx.Ops)
	gtx.Constraints = gio.Constraints{Min: image.Point{}, Max: image.Pt(int(240*scale), int(60*scale))}
	dims := sb.Layout(gtx, th)
	trans.Pop()

	img := image.NewRGBA(image.Rect(0, 0, 420, 280))
	if err := w.Frame(gtx.Ops); err != nil {
		fmt.Println("FATAL frame:", err)
		return image.Rectangle{}, scanResult{}
	}
	if err := w.Screenshot(img); err != nil {
		fmt.Println("FATAL shot:", err)
		return image.Rectangle{}, scanResult{}
	}
	box := image.Rect(x0, y0, x0+dims.Size.X, y0+dims.Size.Y)
	// 卡片有 1px 描边与 8dp 圆角：上下各让 2px 躲开横边，左边从描边与圆角之后起扫。
	scan := image.Rect(box.Min.X+int(8*scale), box.Min.Y+2, box.Min.X+int(140*scale), box.Max.Y-2)
	return box, scanInk(img, scan, theme.ColorSurfaceContainerLow)
}

// reportSelect 对比「同字号裸 label 的自然墨迹」与 SelectBox 实际画出的墨迹。
func reportSelect(scale float32, content string) {
	ref := labelRef(scale, content, unit.Sp(11.5))
	box, res := selectScan(scale, content)
	flag := "完整"
	if res.rows < ref.rows {
		flag = fmt.Sprintf("被裁 %d 行", ref.rows-res.rows)
	}
	fmt.Printf("下拉 scale=%.2f %-28s 自然=%2dpx 盒高=%2dpx 墨迹=[%+d..%+d] 高=%2dpx → %s\n",
		scale, content, ref.rows, box.Dy(), res.inkTop-box.Min.Y, res.inkBottom-box.Min.Y, res.rows, flag)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "imgs" {
		dumpFields(1.45)
		return
	}
	fieldsOnly := len(os.Args) > 1 && os.Args[1] == "fields"
	for _, s := range []float32{1.0, 1.25, 1.4, 1.45, 1.5, 1.75, 2.0} {
		for _, txt := range []string{"pgsql", "postgres", "PostgreSQL (Pure Go / lib/pq)", "例如：生产-ERP主库"} {
			reportField(s, txt)
		}
	}
	for _, s := range []float32{1.0, 1.25, 1.45, 1.5, 1.75, 2.0} {
		for _, txt := range []string{"pgsql", "PostgreSQL (Pure Go / lib/pq)", "例如：生产-ERP主库"} {
			reportSelect(s, txt)
		}
	}
	if fieldsOnly {
		fmt.Println("done")
		return
	}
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
					// 第 0 行按选中档铺底：扫描时它就是行带参照，其余行走静止档。
					bg, _ := components.OptionVisual(idx == 0, false)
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

	bgC, _ := components.OptionVisual(true, false)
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
	// 高亮行带：在卡片内取一列无文字的 x，找选中档的连续段。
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
		e := app.FrameEvent{Size: image.Pt(420, 280), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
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
