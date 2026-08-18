package components

import (
	"gioui.org/font"
	"image/color"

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

	list      widget.List
	rowClicks []widget.Clickable
}

func NewDataGrid(columns []Column, rows []Row) *DataGrid {
	return &DataGrid{
		Columns: columns,
		Rows:    rows,
		list:    widget.List{List: gio.List{Axis: gio.Vertical}},
	}
}

func (g *DataGrid) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// DataGrid 必须是垂直滚动列表；默认 gio.List.Axis 是 Horizontal。
	g.list.Axis = gio.Vertical

	// 点击处理必须先于行布局，保证同帧内选中态一致。
	if g.OnRowClick != nil {
		g.ensureRowClicks(len(g.Rows))
		for i := range g.Rows {
			if g.rowClicks[i].Clicked(gtx) {
				g.OnRowClick(i)
			}
		}
	}

	listStyle := material.List(th.Theme, &g.list)
	listStyle.AnchorStrategy = material.Overlay
	listStyle.Track.Color = theme.ColorSurfaceContainerHigh
	listStyle.Indicator.Color = theme.ColorPrimary
	listStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer

	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return g.layoutHeader(gtx, th) }),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return listStyle.Layout(gtx, len(g.Rows), func(gtx gio.Context, index int) gio.Dimensions {
				return g.layoutRow(gtx, th, index)
			})
		}),
	)
}

func (g *DataGrid) layoutHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return g.layoutCells(gtx, th, func(gtx gio.Context, i int) gio.Dimensions {
					lbl := material.Body1(th.Theme, g.Columns[i].Title)
					lbl.Color = theme.ColorOnSurfaceVariant
					lbl.TextSize = unit.Sp(11)
					lbl.Font.Weight = font.SemiBold
					lbl.MaxLines = 1
					return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, lbl.Layout)
				})
			})
		})
	})
}

func (g *DataGrid) layoutRow(gtx gio.Context, th *theme.Theme, index int) gio.Dimensions {
	row := g.Rows[index]
	gtx.Constraints.Min.Y = gtx.Dp(34)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y

	bg := theme.ColorSurfaceContainer
	if row.Selected {
		bg = color.NRGBA{R: 0xD0, G: 0xBC, B: 0xFF, A: 0x24}
	}

	rowWidget := func(gtx gio.Context) gio.Dimensions {
		return Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return g.layoutCells(gtx, th, func(gtx gio.Context, i int) gio.Dimensions {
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
			})
		})
	}

	if g.OnRowClick == nil {
		return rowWidget(gtx)
	}
	g.ensureRowClicks(len(g.Rows))
	return g.rowClicks[index].Layout(gtx, rowWidget)
}

// ScrollTo 将指定行滚动到可视区域顶部。
func (g *DataGrid) ScrollTo(index int) {
	g.list.ScrollTo(index)
}

// ScrollToEnd 将列表滚动到底部，适合新增行后让新行可见且保留上方行。
func (g *DataGrid) ScrollToEnd() {
	g.list.ScrollToEnd = true
	g.list.Position.BeforeEnd = false
}

func (g *DataGrid) ensureRowClicks(n int) {
	if len(g.rowClicks) >= n {
		return
	}
	g.rowClicks = append(g.rowClicks, make([]widget.Clickable, n-len(g.rowClicks))...)
}

func (g *DataGrid) layoutCells(gtx gio.Context, th *theme.Theme, cell func(gio.Context, int) gio.Dimensions) gio.Dimensions {
	children := make([]gio.FlexChild, 0, len(g.Columns))
	for i, col := range g.Columns {
		idx := i
		cellWidget := func(gtx gio.Context) gio.Dimensions { return cell(gtx, idx) }
		if col.Flex > 0 {
			children = append(children, gio.Flexed(col.Flex, cellWidget))
		} else {
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				width := gtx.Dp(col.Width)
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
