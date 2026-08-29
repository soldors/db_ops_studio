package editor

import (
	"image"
	"math"
	"sort"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
)

// calculateViewSize determines the size of the current visible content,
// ensuring that even if there is no text content, some space is reserved
// for the caret.
func (e *textView) calculateViewSize(gtx layout.Context) image.Point {
	base := e.dims.Size
	if caretWidth := gtx.Dp(e.CaretWidth); base.X < caretWidth {
		base.X = caretWidth
	}
	return gtx.Constraints.Constrain(base)
}

func (e *textView) layoutText(shaper *text.Shaper) {
	//e.layoutByParagraph(shaper, &it)
	e.dims = e.layouter.Layout(shaper, &e.params, e.TabWidth, e.WrapLine)
}

// PaintText clips and paints the visible text glyph outlines using the provided
// material to fill the glyphs.
func (e *textView) PaintText(gtx layout.Context, material op.CallOp, textStyles []*TextStyle) {
	e.paintStats = paintStats{}
	m := op.Record(gtx.Ops)
	viewport := image.Rectangle{
		Min: e.scrollOff,
		Max: e.viewSize.Add(e.scrollOff),
	}
	e.paintStats.viewport = viewport

	tp := textPainter{
		viewport: viewport,
		styles:   textStyles,
	}

	for _, line := range e.layouter.lines {
		if line.descent.Ceil()+line.yOff < viewport.Min.Y {
			continue
		}
		if line.yOff-line.ascent.Floor() > viewport.Max.Y {
			break
		}

		tp.paintLine(gtx, e.shaper, line, material)
		e.paintStats.lines++
		e.paintStats.glyphs += len(line.glyphs)
		e.paintStats.spans += len(tp.spans)
		for _, span := range tp.spans {
			if span.fg == (op.CallOp{}) {
				e.paintStats.zeroSpans++
			}
		}
	}

	call := m.Stop()
	e.paintStats.callRecorded = call != (op.CallOp{})
	viewport.Min = viewport.Min.Add(tp.padding.Min)
	viewport.Max = viewport.Max.Add(tp.padding.Max)
	e.paintStats.padding = tp.padding
	defer clip.Rect(viewport.Sub(e.scrollOff)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// PaintSelection clips and paints the visible text selection rectangles using
// the provided material to fill the rectangles.
func (e *textView) PaintSelection(gtx layout.Context, material op.CallOp) {
	docViewport := image.Rectangle{Max: e.viewSize}.Add(e.scrollOff)
	e.regions = e.layouter.locate(docViewport, e.caret.start, e.caret.end, e.regions)
	//log.Println("regions count: ", len(e.regions), e.regions)
	expandEmptyRegion := len(e.regions) > 1

	// 先完成行格展开与墨水居中修正，再求出实际绘制范围：首/末行的行格
	// 允许越出编辑器视口（文字墨水不会高于首行行格顶），避免视口把选区
	// 裁剪成上下不对称的形状、破坏视觉居中。
	selBounds := e.growSelBounds(len(e.regions))
	minY, maxY := 0, e.viewSize.Y
	for i, region := range e.regions {
		b := e.adjustPadding(region.Bounds)
		// 墨水居中修正：把围绕字体盒展开的行格上移 inkShift，
		// 使选区背景的视觉中心对齐文字墨水带的中心。
		if s := e.layouter.inkShift; s != 0 {
			b.Min.Y -= s
			b.Max.Y -= s
		}
		if b.Min.Y < minY {
			minY = b.Min.Y
		}
		if b.Max.Y > maxY {
			maxY = b.Max.Y
		}
		selBounds[i] = b
	}

	defer clip.Rect(image.Rectangle{
		Min: image.Pt(0, minY),
		Max: image.Pt(e.viewSize.X, maxY),
	}).Push(gtx.Ops).Pop()
	for i := range e.regions {
		bounds := selBounds[i]
		if expandEmptyRegion && bounds.Dx() <= 0 {
			bounds.Max.X += gtx.Dp(unit.Dp(2))
		}
		area := clip.Rect(bounds).Push(gtx.Ops)
		material.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		area.Pop()
	}
}

// growSelBounds 复用容量，返回长度为 n 的选区边界切片。
func (e *textView) growSelBounds(n int) []image.Rectangle {
	if cap(e.selBounds) < n {
		e.selBounds = make([]image.Rectangle, n)
	}
	return e.selBounds[:n]
}

// paintRegions clips and paints the visible text rectangles using
// the provided material to fill the rectangles. Regions passed in should be constrained
// in the viewport.
func (e *textView) PaintRegions(gtx layout.Context, regions []Region, material op.CallOp) {
	localViewport := image.Rectangle{Max: e.viewSize}
	defer clip.Rect(localViewport).Push(gtx.Ops).Pop()
	for _, region := range regions {
		area := clip.Rect(e.adjustPadding(region.Bounds)).Push(gtx.Ops)
		material.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		area.Pop()
	}
}

// caretCurrentLine returns the current paragraph that the carent is in.
// Only the start position is checked.
func (e *textView) caretCurrentLine() (start combinedPos, end combinedPos) {
	caretStart := e.closestToRune(e.caret.start)
	if len(e.layouter.lineRanges) <= 0 {
		return caretStart, caretStart
	}

	lineIdx := sort.Search(len(e.layouter.lineRanges), func(i int) bool {
		rng := e.layouter.lineRanges[i]
		return rng.endY >= caretStart.y
	})

	// No exsiting lines found.
	if lineIdx == len(e.layouter.lineRanges) {
		return caretStart, caretStart
	}

	line := e.layouter.lineRanges[lineIdx]
	start = e.closestToXY(line.startX, line.startY)
	end = e.closestToXY(line.endX, line.endY)

	return
}

// paintLineHighlight clips and paints the visible line that the caret is in when there is no
// text selected.
func (e *textView) paintLineHighlight(gtx layout.Context, material op.CallOp) {
	if e.caret.start != e.caret.end {
		return
	}

	start, end := e.caretCurrentLine()
	if start == (combinedPos{}) || end == (combinedPos{}) {
		return
	}

	bounds := image.Rectangle{Min: image.Point{X: 0, Y: start.y - start.ascent.Ceil()},
		Max: image.Point{X: gtx.Constraints.Max.X, Y: end.y + end.descent.Ceil()}}.Sub(e.scrollOff)

	area := clip.Rect(e.adjustPadding(bounds)).Push(gtx.Ops)
	material.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	area.Pop()
}

func (e *textView) PaintLineNumber(gtx layout.Context, lt *text.Shaper, material op.CallOp) layout.Dimensions {
	m := op.Record(gtx.Ops)
	viewport := image.Rectangle{
		Min: e.scrollOff,
		Max: e.viewSize.Add(e.scrollOff),
	}

	dims := paintLineNumber(gtx, lt, e.params, viewport, e.layouter.lineRanges, material)
	call := m.Stop()

	rect := viewport.Sub(e.scrollOff)
	rect.Max.X = dims.Size.X
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)

	return dims
}

// PaintCaret clips and paints the caret rectangle, adding material immediately
// before painting to set the appropriate paint material.
func (e *textView) PaintCaret(gtx layout.Context, material op.CallOp) {
	carWidth2 := gtx.Dp(e.CaretWidth)
	caretPos, carAsc, carDesc := e.CaretInfo()

	carRect := image.Rectangle{
		Min: caretPos.Sub(image.Pt(carWidth2, carAsc)),
		Max: caretPos.Add(image.Pt(carWidth2, carDesc)),
	}
	cl := image.Rectangle{Max: e.viewSize}
	carRect = cl.Intersect(carRect)
	if !carRect.Empty() {
		cell := e.adjustPadding(carRect)
		// 与选区背景/行高亮带共用墨水居中修正，保证光标与两者
		// 垂直对齐（同一行盒基准，避免焦点指示元素错位）。
		if s := e.layouter.inkShift; s != 0 {
			cell.Min.Y -= s
			cell.Max.Y -= s
		}
		defer clip.Rect(cell).Push(gtx.Ops).Pop()
		material.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
	}
}

func (e *textView) CaretInfo() (pos image.Point, ascent, descent int) {
	caretStart := e.closestToRune(e.caret.start)

	ascent = caretStart.ascent.Ceil()
	descent = caretStart.descent.Ceil()

	pos = image.Point{
		X: caretStart.x.Round(),
		Y: caretStart.y,
	}
	pos = pos.Sub(e.scrollOff)
	return
}

// adjustPadding adjusts the vertical padding of a bounding box around the texts.
// This improves the visual effects of selected texts, or any other texts to be highlighted.
func (e *textView) adjustPadding(bounds image.Rectangle) image.Rectangle {
	if e.lineHeight <= 0 {
		e.lineHeight = e.calcLineHeight()
	}

	if e.lineHeight.Ceil() <= bounds.Dy() {
		return bounds
	}

	leading := e.lineHeight.Ceil() - bounds.Dy()
	adjust := int(math.Round(float64(float32(leading) / 2.0)))

	bounds.Min.Y -= adjust
	bounds.Max.Y += leading - adjust
	return bounds
}
