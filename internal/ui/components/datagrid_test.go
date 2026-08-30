package components

import (
	"fmt"
	"image"
	"testing"

	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

func TestDataGridKeepsFlexColumnsVisible(t *testing.T) {
	grid := NewDataGrid(
		[]Column{
			{Title: "#", Width: unit.Dp(40)},
			{Title: "Name", Flex: 1},
			{Title: "Value", Flex: 1},
		},
		[]Row{{Cells: []string{"1", "alpha", "beta"}}},
	)
	th := theme.New()
	var ops op.Ops
	gtx := gio.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: gio.Exact(image.Pt(800, 300)),
	}

	if dims := grid.layoutHeader(gtx, th); dims.Size.X != 800 {
		t.Fatalf("header width = %d, want 800", dims.Size.X)
	}
	if dims := grid.layoutRow(gtx, th, 0); dims.Size.X != 800 || dims.Size.Y != 28 {
		t.Fatalf("row size = %v, want (800, 28)", dims.Size)
	}

	cellWidths := make([]int, len(grid.Columns))
	cellGtx := gio.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: gio.Exact(image.Pt(800, 34)),
	}
	grid.layoutCells(cellGtx, th, func(gtx gio.Context, index int) gio.Dimensions {
		cellWidths[index] = gtx.Constraints.Max.X
		return gio.Dimensions{Size: gtx.Constraints.Min}
	})
	if cellWidths[0] != 40 || cellWidths[1] != 380 || cellWidths[2] != 380 {
		t.Fatalf("unexpected cell widths: %v", cellWidths)
	}
}

func TestDataGridAllocatesScrollableWidthForManyFlexColumns(t *testing.T) {
	grid := NewDataGrid(
		[]Column{{Title: "#", Width: unit.Dp(40)}, {Title: "A", Flex: 1}, {Title: "B", Flex: 1}},
		nil,
	)
	gtx := gio.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: gio.Exact(image.Pt(800, 300))}
	if got := grid.gridContentWidth(gtx); got != 320 {
		t.Fatalf("content width = %d, want 320 minimum pixels", got)
	}

	grid.Columns = append(grid.Columns, Column{Title: "C", Flex: 1}, Column{Title: "D", Flex: 1})
	if got := grid.gridContentWidth(gtx); got != 600 {
		t.Fatalf("content width = %d, want 600 minimum pixels", got)
	}
}

func TestCopySelectionTextUsesSpacesForWholeRows(t *testing.T) {
	row := Row{Cells: []string{"26144", "01G", "1", "0"}}
	if got := copySelectionText(row, 0, true); got != "26144 01G 1 0" {
		t.Fatalf("whole-row copy = %q, want space-separated values", got)
	}
	if got := copySelectionText(row, 2, false); got != "1" {
		t.Fatalf("cell copy = %q, want %q", got, "1")
	}
}

func TestDataGridPositionAfterRowsChange(t *testing.T) {
	grid := NewDataGrid([]Column{{Title: "value", Flex: 1}}, nil)
	th := theme.New()
	var ops op.Ops
	gtx := gio.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: gio.Exact(image.Pt(500, 300)),
	}
	makeRows := func(n int) []Row {
		rows := make([]Row, n)
		for i := range rows {
			rows[i] = Row{Cells: []string{fmt.Sprintf("%d", i)}}
		}
		return rows
	}
	grid.Rows = makeRows(100)
	grid.ScrollToEnd()
	grid.Layout(gtx, th)
	grid.Rows = makeRows(0)
	grid.Layout(gtx, th)
	grid.Rows = makeRows(1)
	grid.Layout(gtx, th)
	if grid.list.Position.Offset < 0 {
		t.Fatalf("row offset remained negative after refill: %+v", grid.list.Position)
	}
	if grid.list.Position.First < 0 || grid.list.Position.First >= len(grid.Rows) {
		t.Fatalf("refilled row is outside the list position: %+v", grid.list.Position)
	}
}
