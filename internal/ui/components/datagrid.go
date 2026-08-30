package components

import (
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"io"
	"strings"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/theme"
)

// Column 定义 DataGrid 列。Width > 0 为固定列宽，Flex > 0 为弹性列。
type Column struct {
	Title string
	Width unit.Dp
	Flex  float32
}

// Row 是 DataGrid 的一行。Cells 数量应与列数一致。
type Row struct {
	Cells     []string
	BadgeKind []BadgeKind // 与 Cells 等长；0 表示普通文本，负数表示表头
	Selected  bool
}

// DataGrid 基于 gio.List 实现仅渲染可见行的高密度只读表格。
type DataGrid struct {
	Columns []Column
	Rows    []Row
	// OnRowClick 设置后，表格行变为可点击行。
	OnRowClick func(index int)
	// OnCellCopy 在用户选中单元格并按 Ctrl+C 后回调。
	OnCellCopy func(value string)

	list             widget.List
	hScroll          widget.Scrollbar
	hOffset          float32
	contentW         int
	viewportW        int
	rowClicks        []widget.Clickable
	cellGestures     [][]gesture.Click
	gridTag          int
	selectedRow      int
	selectedCol      int
	selectedWholeRow bool
	headerTag        int
	headerDrag       gesture.Drag
	resizeCol        int
	resizeStartX     float32
	resizeStartW     unit.Dp
	scrollEndPending bool
	lastRowCount     int
}

// centeredCell keeps the full grid-cell bounds while laying out its content
// with unconstrained vertical minimums, then centers that content explicitly.
// Gio labels otherwise honor the row's exact height constraint as their own
// text box, which makes the glyphs appear top-aligned in compact rows.
func centeredCell(gtx gio.Context, w gio.Widget) gio.Dimensions {
	width, height := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	childGtx := gtx
	childGtx.Constraints.Min.X = 0
	childGtx.Constraints.Min.Y = 0
	macro := op.Record(gtx.Ops)
	dims := w(childGtx)
	call := macro.Stop()
	y := (height - dims.Size.Y) / 2
	if y < 0 {
		y = 0
	}
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return gio.Dimensions{
		Size:     image.Pt(width, height),
		Baseline: dims.Baseline + y,
	}
}

func NewDataGrid(columns []Column, rows []Row) *DataGrid {
	return &DataGrid{
		Columns:     columns,
		Rows:        rows,
		list:        widget.List{List: gio.List{Axis: gio.Vertical}},
		selectedRow: -1,
		selectedCol: -1,
		resizeCol:   -1,
	}
}

func (g *DataGrid) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// DataGrid 必须是垂直滚动列表；默认 gio.List.Axis 是 Horizontal。
	g.list.Axis = gio.Vertical
	g.syncRowPosition()

	// 点击处理必须先于行布局，保证同帧内选中态一致。
	if g.OnRowClick != nil {
		g.ensureRowClicks(len(g.Rows))
		for i := range g.Rows {
			if g.rowClicks[i].Clicked(gtx) {
				// Update the visual selection before laying out rows. The callback
				// may update the owner's selection, but that state is only reflected
				// in Rows after the next refresh.
				for j := range g.Rows {
					g.Rows[j].Selected = j == i
				}
				g.OnRowClick(i)
			}
		}
	}
	event.Op(gtx.Ops, &g.gridTag)
	g.processKeyboard(gtx)

	listStyle := material.List(th.Theme, &g.list)
	listStyle.AnchorStrategy = material.Overlay
	listStyle.Track.Color = theme.ColorSurfaceContainerHigh
	listStyle.Indicator.Color = theme.ColorPrimary
	listStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer

	g.viewportW = gtx.Constraints.Max.X
	if g.viewportW < 1 {
		g.viewportW = gtx.Constraints.Min.X
	}
	g.contentW = g.gridContentWidth(gtx)
	if g.contentW < g.viewportW {
		g.contentW = g.viewportW
	}
	if g.contentW <= g.viewportW {
		g.hOffset = 0
	}
	maxOffset := float32(g.contentW - g.viewportW)
	if g.hOffset > maxOffset {
		g.hOffset = maxOffset
	}
	if g.hOffset < 0 {
		g.hOffset = 0
	}

	start, end := float32(0), float32(1)
	if g.contentW > g.viewportW {
		start = g.hOffset / float32(g.contentW)
		end = (g.hOffset + float32(g.viewportW)) / float32(g.contentW)
		if end > 1 {
			end = 1
		}
	}
	hScrollStyle := material.Scrollbar(th.Theme, &g.hScroll)
	hScrollStyle.Track.Color = theme.ColorSurfaceContainerHigh
	hScrollStyle.Indicator.Color = theme.ColorPrimary
	hScrollStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer
	var hDistance float32
	dims := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return g.layoutHorizontal(gtx, func(gtx gio.Context) gio.Dimensions {
				return g.layoutHeader(gtx, th)
			}, g.viewportW, g.contentW)
		}),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			if g.scrollEndPending {
				// Keep short result sets anchored at the top. Only enable the
				// end anchor once rows exceed the visible viewport.
				rowHeight := gtx.Dp(28)
				if rowHeight <= 0 {
					rowHeight = 28
				}
				if len(g.Rows)*rowHeight > gtx.Constraints.Max.Y {
					g.list.ScrollToEnd = true
					g.list.Position.BeforeEnd = false
				} else {
					g.list.ScrollToEnd = false
					g.list.ScrollTo(0)
				}
				g.scrollEndPending = false
			}
			return listStyle.Layout(gtx, len(g.Rows), func(gtx gio.Context, index int) gio.Dimensions {
				return g.layoutHorizontal(gtx, func(gtx gio.Context) gio.Dimensions {
					return g.layoutRow(gtx, th, index)
				}, g.viewportW, g.contentW)
			})
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if g.contentW <= g.viewportW {
				return gio.Dimensions{}
			}
			dims := hScrollStyle.Layout(gtx, gio.Horizontal, start, end)
			hDistance = g.hScroll.ScrollDistance()
			return dims
		}),
	)
	if hDistance != 0 {
		g.hOffset += hDistance * float32(g.contentW)
		if g.hOffset < 0 {
			g.hOffset = 0
		}
		if g.hOffset > maxOffset {
			g.hOffset = maxOffset
		}
	}
	return dims
}

// syncRowPosition repairs the persistent list state when a filtered result
// changes size. Gio's list keeps its Position between frames; after an empty
// result it can retain a negative Offset, which puts newly returned rows
// outside the viewport even though Rows is non-empty.
func (g *DataGrid) syncRowPosition() {
	rowCount := len(g.Rows)
	if rowCount == 0 {
		g.list.ScrollToEnd = false
		g.scrollEndPending = false
		g.list.ScrollTo(0)
		g.lastRowCount = 0
		return
	}

	if g.lastRowCount == 0 {
		if g.list.ScrollToEnd {
			// Re-enter the end-anchor from a clean position. The list will
			// resolve the actual last visible row during its next Layout.
			g.list.Position.First = 0
			g.list.Position.Offset = 0
			g.list.Position.BeforeEnd = false
		} else {
			g.list.ScrollTo(0)
		}
	} else if g.list.Position.First >= rowCount || g.list.Position.Offset < 0 {
		if g.list.ScrollToEnd && !g.list.Position.BeforeEnd {
			g.list.Position.First = 0
			g.list.Position.Offset = 0
		} else {
			g.list.ScrollTo(0)
		}
	}
	g.lastRowCount = rowCount
}

func (g *DataGrid) layoutHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			g.processHeaderResize(gtx)
			// 不能用 gio.Center 包裹整行，否则 Flex 列会按自然宽度布局，
			// 结果集的弹性列会被压成 0，只剩固定的序号列可见。
			if gtx.Constraints.Max.X > 0 {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
			}
			return g.layoutCells(gtx, th, func(gtx gio.Context, i int) gio.Dimensions {
				lbl := material.Body1(th.Theme, g.Columns[i].Title)
				lbl.Color = theme.ColorOnSurfaceVariant
				lbl.TextSize = unit.Sp(11)
				lbl.Font.Weight = font.SemiBold
				lbl.MaxLines = 1
				return g.gridCell(gtx, i, gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, lbl.Layout))
			})
		})
	})
}

func (g *DataGrid) processHeaderResize(gtx gio.Context) {
	for {
		e, ok := g.headerDrag.Update(gtx.Metric, gtx.Source, gesture.Horizontal)
		if !ok {
			break
		}
		switch e.Kind {
		case pointer.Press:
			col, ok := g.boundaryAt(gtx, e.Position.X)
			if ok {
				g.resizeCol = col
				g.resizeStartX = e.Position.X
				g.resizeStartW = g.Columns[col].Width
				if g.resizeStartW <= 0 {
					g.resizeStartW = unit.Dp(140)
				}
			}
		case pointer.Drag:
			if g.resizeCol >= 0 && g.resizeCol < len(g.Columns) {
				width := float32(gtx.Dp(g.resizeStartW)) + e.Position.X - g.resizeStartX
				minWidth := float32(gtx.Dp(56))
				if width < minWidth {
					width = minWidth
				}
				g.Columns[g.resizeCol].Width = unit.Dp(width / gtx.Metric.PxPerDp)
				g.Columns[g.resizeCol].Flex = 0
			}
		case pointer.Release, pointer.Cancel:
			g.resizeCol = -1
		}
	}
	event.Op(gtx.Ops, &g.headerTag)
	g.headerDrag.Add(gtx.Ops)
	if g.resizeCol >= 0 {
		pointer.CursorEastWestResize.Add(gtx.Ops)
	}
}

func (g *DataGrid) boundaryAt(gtx gio.Context, x float32) (int, bool) {
	widths := g.columnPixelWidths(gtx)
	position := float32(0)
	for i, width := range widths[:len(widths)-1] {
		position += float32(width)
		if x >= position-6 && x <= position+6 {
			return i, true
		}
	}
	return -1, false
}

func (g *DataGrid) processKeyboard(gtx gio.Context) {
	for {
		e, ok := gtx.Event(
			key.FocusFilter{Target: &g.gridTag},
			key.Filter{Focus: &g.gridTag, Name: "C", Required: key.ModShortcut},
		)
		if !ok {
			break
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press || g.selectedRow < 0 || g.selectedCol < 0 || g.selectedRow >= len(g.Rows) {
			continue
		}
		if ke.Modifiers.Contain(key.ModShortcut) && ke.Name == "C" {
			value := copySelectionText(g.Rows[g.selectedRow], g.selectedCol, g.selectedWholeRow)
			gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(value))})
			if g.OnCellCopy != nil {
				g.OnCellCopy(value)
			}
		}
	}
}

func copySelectionText(row Row, col int, wholeRow bool) string {
	if wholeRow {
		return strings.Join(row.Cells, " ")
	}
	return row.Cell(col)
}

func (g *DataGrid) layoutHorizontal(gtx gio.Context, w gio.Widget, viewportWidth, contentWidth int) gio.Dimensions {
	if viewportWidth <= 0 || contentWidth <= 0 {
		return w(gtx)
	}
	childGtx := gtx
	childGtx.Constraints.Min.X = contentWidth
	childGtx.Constraints.Max.X = contentWidth
	macro := op.Record(gtx.Ops)
	dims := w(childGtx)
	call := macro.Stop()
	defer clip.Rect{Max: image.Pt(viewportWidth, dims.Size.Y)}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(-int(g.hOffset), 0)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return gio.Dimensions{Size: image.Pt(viewportWidth, dims.Size.Y), Baseline: dims.Baseline}
}

func (g *DataGrid) gridContentWidth(gtx gio.Context) int {
	width := 0
	hasFlex := false
	for _, col := range g.Columns {
		if col.Width > 0 {
			width += gtx.Dp(col.Width)
			continue
		}
		if col.Flex > 0 {
			hasFlex = true
			// Flex columns need a real minimum width. Without this, a wide
			// result set (for example SELECT *) compresses every field into
			// the row-number column's remaining pixels.
			width += gtx.Dp(unit.Dp(140))
		}
	}
	if hasFlex && width == 0 {
		return gtx.Constraints.Max.X
	}
	if width == 0 {
		return gtx.Constraints.Max.X
	}
	return width
}

func (g *DataGrid) columnPixelWidths(gtx gio.Context) []int {
	widths := make([]int, len(g.Columns))
	totalFixed := 0
	totalFlex := float32(0)
	for i, col := range g.Columns {
		if col.Width > 0 {
			widths[i] = gtx.Dp(col.Width)
			totalFixed += widths[i]
		} else if col.Flex > 0 {
			totalFlex += col.Flex
		}
	}
	remaining := g.contentW - totalFixed
	if remaining < 0 {
		remaining = 0
	}
	for i, col := range g.Columns {
		if col.Width <= 0 && col.Flex > 0 && totalFlex > 0 {
			widths[i] = int(float32(remaining) * col.Flex / totalFlex)
		}
	}
	return widths
}

func (g *DataGrid) layoutRow(gtx gio.Context, th *theme.Theme, index int) gio.Dimensions {
	row := g.Rows[index]
	gtx.Constraints.Min.Y = gtx.Dp(28)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y

	bg := theme.ColorSurfaceContainer
	if row.Selected {
		bg = theme.ColorPrimaryHighlight
	}

	rowWidget := func(gtx gio.Context) gio.Dimensions {
		if g.OnRowClick == nil {
			g.ensureCellGestures(len(g.Rows), len(g.Columns))
		}
		return Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
			// 与表头保持同一横向约束，让每个结果列参与剩余空间分配。
			if gtx.Constraints.Max.X > 0 {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
			}
			return g.layoutCells(gtx, th, func(gtx gio.Context, i int) gio.Dimensions {
				if g.OnRowClick == nil {
					g.processCellGesture(gtx, index, i)
				}
				cell := func(gtx gio.Context) gio.Dimensions {
					return centeredCell(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							if len(row.BadgeKind) > i && row.BadgeKind[i] != BadgeNone {
								return gio.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
									return (Badge{Text: row.Cell(i), Kind: row.BadgeKind[i]}).Layout(gtx, th)
								})
							}
							lbl := material.Body1(th.Theme, row.Cell(i))
							lbl.Color = theme.ColorOnSurface
							lbl.TextSize = unit.Sp(11.5)
							lbl.MaxLines = 1
							return lbl.Layout(gtx)
						})
					})
				}
				if g.selectedRow == index && (g.selectedWholeRow || g.selectedCol == i) {
					return g.gridCell(gtx, i, Background(gtx, theme.ColorPrimarySelected, cell))
				}
				return g.gridCell(gtx, i, cell(gtx))
			})
		})
	}

	if g.OnRowClick == nil {
		return rowWidget(gtx)
	}
	g.ensureRowClicks(len(g.Rows))
	return g.rowClicks[index].Layout(gtx, rowWidget)
}

// gridCell adds the restrained separators used by SSMS-style result grids.
// The content is already laid out before the lines are painted, so the lines
// never affect column sizing or text alignment.
func (g *DataGrid) gridCell(gtx gio.Context, column int, dims gio.Dimensions) gio.Dimensions {
	line := theme.ColorOutlineVariant
	line.A = 0x58
	if column < len(g.Columns)-1 && dims.Size.X > 0 {
		paint.FillShape(gtx.Ops, line, clip.Rect{
			Min: image.Pt(dims.Size.X-1, 0),
			Max: image.Pt(dims.Size.X, dims.Size.Y),
		}.Op())
	}
	if dims.Size.Y > 0 {
		paint.FillShape(gtx.Ops, line, clip.Rect{
			Min: image.Pt(0, dims.Size.Y-1),
			Max: image.Pt(dims.Size.X, dims.Size.Y),
		}.Op())
	}
	return dims
}

// ScrollTo 将指定行滚动到可视区域顶部。
func (g *DataGrid) ScrollTo(index int) {
	// Clear the end-anchor first. Gio keeps ScrollToEnd as a persistent list
	// mode; leaving it enabled makes short result sets appear at the bottom
	// even after a caller requests the first row.
	g.list.ScrollToEnd = false
	g.scrollEndPending = false
	g.list.ScrollTo(index)
}

// ScrollToEnd 将列表滚动到底部，适合新增行后让新行可见且保留上方行。
func (g *DataGrid) ScrollToEnd() {
	g.scrollEndPending = true
}

// ListPosition returns the current virtual-list viewport. It is useful to
// coordinate an owner that rebuilds Rows while the grid keeps scroll state.
func (g *DataGrid) ListPosition() gio.Position {
	return g.list.Position
}

func (g *DataGrid) ensureRowClicks(n int) {
	if len(g.rowClicks) >= n {
		return
	}
	g.rowClicks = append(g.rowClicks, make([]widget.Clickable, n-len(g.rowClicks))...)
}

func (g *DataGrid) ensureCellGestures(rows, cols int) {
	if rows < 0 {
		rows = 0
	}
	if cols < 0 {
		cols = 0
	}
	if len(g.cellGestures) < rows {
		g.cellGestures = append(g.cellGestures, make([][]gesture.Click, rows-len(g.cellGestures))...)
	}
	for i := 0; i < rows; i++ {
		if len(g.cellGestures[i]) < cols {
			g.cellGestures[i] = append(g.cellGestures[i], make([]gesture.Click, cols-len(g.cellGestures[i]))...)
		}
	}
}

func (g *DataGrid) processCellGesture(gtx gio.Context, row, col int) {
	if row < 0 || row >= len(g.cellGestures) || col < 0 || col >= len(g.cellGestures[row]) {
		return
	}
	click := &g.cellGestures[row][col]
	// Each cell owns its input area. This keeps selection correct when the
	// result grid is horizontally scrolled, without manual offset conversion.
	defer clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, click)
	for {
		e, ok := click.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind != gesture.KindPress && e.Kind != gesture.KindClick {
			continue
		}
		g.selectedRow = row
		g.selectedCol = col
		g.selectedWholeRow = col == 0 && e.NumClicks >= 2
		gtx.Execute(key.FocusCmd{Tag: &g.gridTag})
	}
}

func (g *DataGrid) layoutCells(gtx gio.Context, th *theme.Theme, cell func(gio.Context, int) gio.Dimensions) gio.Dimensions {
	children := make([]gio.FlexChild, 0, len(g.Columns))
	for i, col := range g.Columns {
		idx := i
		widthDp := col.Width
		cellWidget := func(gtx gio.Context) gio.Dimensions { return cell(gtx, idx) }
		if col.Flex > 0 {
			children = append(children, gio.Flexed(col.Flex, cellWidget))
		} else {
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				// widthDp 必须在循环体内复制，避免闭包捕获最后一个列定义。
				width := gtx.Dp(widthDp)
				if width > 0 {
					gtx.Constraints.Min.X = width
					gtx.Constraints.Max.X = gtx.Constraints.Min.X
				}
				return cellWidget(gtx)
			}))
		}
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
}

func (r Row) Cell(i int) string {
	if i < 0 || i >= len(r.Cells) {
		return ""
	}
	return r.Cells[i]
}
