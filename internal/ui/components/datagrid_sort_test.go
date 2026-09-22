package components

import (
	"fmt"
	"strconv"
	"testing"

	"gioui.org/f32"
	gio "gioui.org/layout"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

func stringRows(values ...string) []Row {
	rows := make([]Row, len(values))
	for i, v := range values {
		rows[i] = Row{Cells: []string{v}}
	}
	return rows
}

// numberRows 生成 1..n 的单列表格，用于验证视图行号到 Rows 下标的映射。
func numberRows(n int) []Row {
	values := make([]string, n)
	for i := range values {
		values[i] = strconv.Itoa(i + 1)
	}
	return stringRows(values...)
}

func TestParseCellNumber(t *testing.T) {
	for _, tc := range []struct {
		text string
		want float64
		ok   bool
	}{
		{"18", 18, true},
		{"1,240", 1240, true},
		{"812.5", 812.5, true},
		{"-3.25", -3.25, true},
		{"312 ms", 312, true},
		{"99.9%", 99.9, true},
		{"", 0, false},
		{"—", 0, false},
		{"abc", 0, false},
		{"15:04:05", 0, false},
		{"2026-09-21", 0, false},
		{"1.2.3", 0, false},
		{"No value", 0, false},
	} {
		v, ok := parseCellNumber(tc.text)
		if ok != tc.ok || (ok && v != tc.want) {
			t.Fatalf("parseCellNumber(%q) = (%v, %v), want (%v, %v)", tc.text, v, ok, tc.want, tc.ok)
		}
	}
}

func TestCompareCellsOrdersNumbersBeforeTextAndBlanksLast(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2", "10", -1}, // 数值列不能按字面比，否则 "10" 排在 "2" 前面
		{"10", "2", 1},  //
		{"", "x", 1},    // 空值沉底
		{"x", "", -1},   //
		{"Beta", "alpha", 1},
		{"5", "abc", -1}, // 混排列：数字在前
		{"abc", "5", 1},
		{"same", "SAME", 0},
	}
	for _, tc := range cases {
		if got := compareCells(tc.a, tc.b); got != tc.want {
			t.Fatalf("compareCells(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestDataGridSortBuildsPermutationWithoutTouchingRows(t *testing.T) {
	grid := NewDataGrid([]Column{{Title: "v", Width: unit.Dp(60), Sortable: true}}, stringRows("10", "2", "1"))
	grid.SetSort(0, true)

	want := []int{2, 1, 0}
	for view, data := range want {
		if got := grid.dataIndex(view); got != data {
			t.Fatalf("dataIndex(%d) = %d, want %d", view, got, data)
		}
	}
	// Rows 必须保持调用方给的原序：导出与按位置反查外部切片都依赖它。
	for i, v := range []string{"10", "2", "1"} {
		if got := grid.Rows[i].Cell(0); got != v {
			t.Fatalf("Rows[%d] = %q, want %q (sorting must not mutate Rows)", i, got, v)
		}
	}
}

func TestDataGridToggleSortCyclesAscendingDescendingNone(t *testing.T) {
	grid := NewDataGrid([]Column{
		{Title: "a", Width: unit.Dp(60), Sortable: true},
		{Title: "b", Width: unit.Dp(60), Sortable: true},
	}, stringRows("2", "1"))

	grid.toggleSort(1)
	if grid.SortColumn() != 1 || !grid.SortAscending() {
		t.Fatalf("first click = (col %d, asc %v), want (1, true)", grid.SortColumn(), grid.SortAscending())
	}
	grid.toggleSort(1)
	if grid.SortColumn() != 1 || grid.SortAscending() {
		t.Fatalf("second click = (col %d, asc %v), want (1, false)", grid.SortColumn(), grid.SortAscending())
	}
	grid.toggleSort(1)
	if grid.SortColumn() != -1 {
		t.Fatalf("third click left sort on column %d, want cleared", grid.SortColumn())
	}
	// 换列从升序重新开始，而不是沿用上一列的方向。
	grid.toggleSort(0)
	grid.toggleSort(1)
	if grid.SortColumn() != 1 || !grid.SortAscending() {
		t.Fatalf("switching columns = (col %d, asc %v), want (1, true)", grid.SortColumn(), grid.SortAscending())
	}
	// 不可排序的列点击无效果。
	grid.Columns = append(grid.Columns, Column{Title: "c", Width: unit.Dp(60)})
	grid.toggleSort(2)
	if grid.SortColumn() != 1 {
		t.Fatalf("clicking an unsortable column moved the sort to %d", grid.SortColumn())
	}
}

func TestDataGridResortsWhenRowsStreamIn(t *testing.T) {
	grid := NewDataGrid([]Column{{Title: "v", Width: unit.Dp(60), Sortable: true}}, stringRows("5", "3"))
	grid.SetSort(0, false)
	if got := grid.Rows[grid.dataIndex(0)].Cell(0); got != "5" {
		t.Fatalf("first view row = %q, want 5", got)
	}
	// 跟踪表在尾部追加事件：指纹含行数与首尾单元格，因此必须重排。
	grid.Rows = append(grid.Rows, Row{Cells: []string{"9"}})
	grid.refreshOrder()
	if got := grid.Rows[grid.dataIndex(0)].Cell(0); got != "9" {
		t.Fatalf("after streaming in 9, first view row = %q, want 9", got)
	}
}

// TestDataGridSortedViewMapsToData 验证排序只改呈现顺序：视图行号经置换映射回
// 调用方那份 Rows 的下标，逐行都落对。
func TestDataGridSortedViewMapsToData(t *testing.T) {
	grid := NewDataGrid([]Column{{Title: "v", Width: unit.Dp(60), Sortable: true}}, numberRows(25))
	grid.SetSort(0, false)
	// 降序首行是最大值 "25"，它在原表里是最后一个下标。
	if got := grid.dataIndex(0); got != 24 {
		t.Fatalf("first view row data index = %d, want 24", got)
	}
	if got := grid.Rows[grid.dataIndex(0)].Cell(0); got != "25" {
		t.Fatalf("first view row cell = %q, want 25", got)
	}
	if got := grid.dataIndex(24); got != 0 {
		t.Fatalf("last view row data index = %d, want 0", got)
	}
	if got := grid.dataIndex(25); got != -1 {
		t.Fatalf("out of range view row = %d, want -1", got)
	}
}

// TestDataGridHeaderClickSortsAndKeepsResize 同时守住两件事：点表头能排序，
// 拖列边界只调宽、不翻排序。二者共用表头这一条 28dp 的带，是本轮最容易互相踩踏的地方。
func TestDataGridHeaderClickSortsAndKeepsResize(t *testing.T) {
	h := newRouterHarness(t)
	grid := NewDataGrid([]Column{
		{Title: "A", Width: unit.Dp(100), Sortable: true},
		{Title: "B", Width: unit.Dp(100), Sortable: true},
		{Title: "C", Flex: 1},
	}, stringRows("3", "1", "2"))
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	headerY := float32(int(theme.HeaderRowHeight) / 2)

	// A/B 边界在 x=100：拖动带要照常收到按下事件。
	h.dragHorizontal(100, 160, headerY, layout)
	if got := grid.Columns[0].Width; got != unit.Dp(160) {
		t.Fatalf("column A width after drag = %v, want 160", got)
	}
	if got := grid.SortColumn(); got != -1 {
		t.Fatalf("resizing column A also sorted column %d", got)
	}

	// 调宽后 B 列整体右移，中点落在 x=210。
	for step, want := range []struct {
		col int
		asc bool
	}{
		{1, true},
		{1, false},
		{-1, true},
	} {
		h.click(f32.Point{X: 210, Y: headerY}, layout)
		if got := grid.SortColumn(); got != want.col {
			t.Fatalf("click %d sorted column %d, want %d", step+1, got, want.col)
		}
		if got := grid.SortAscending(); got != want.asc {
			t.Fatalf("click %d ascending = %v, want %v", step+1, got, want.asc)
		}
	}
	// 升序后首行是最小值 1，它在原表里是下标 1。
	grid.SetSort(0, true)
	if got := grid.dataIndex(0); got != 1 {
		t.Fatalf("column A ascending first data index = %d, want 1", got)
	}

	// 落在列边界 ±6px 里的点击归调宽所有，不能翻排序：这里正是用户瞄准边界的手位。
	// 调宽后 B 列占 [160,260]，故 162/165 贴左边界、256/263 贴右边界。
	grid.SetSort(-1, true)
	for _, x := range []float32{162, 165, 256, 263} {
		h.click(f32.Point{X: x, Y: headerY}, layout)
		if got := grid.SortColumn(); got != -1 {
			t.Fatalf("click at x=%v (column boundary) sorted column %d", x, got)
		}
	}
}

// TestDataGridRowClickReportsDataIndex 验证排序不改变回调参数语义：
// 四个模块都用它索引自己那份切片。
func TestDataGridRowClickReportsDataIndex(t *testing.T) {
	h := newRouterHarness(t)
	grid := NewDataGrid([]Column{{Title: "v", Flex: 1, Sortable: true}}, numberRows(25))
	var got []int
	grid.OnRowClick = func(index int) { got = append(got, index) }
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }

	grid.SetSort(0, false)
	// 降序后头两行是 "25" 与 "24"，原下标 24 与 23。
	rowY := float32(int(theme.HeaderRowHeight+theme.RowHeight/2)) - 1
	for _, y := range []float32{rowY, rowY + float32(theme.RowHeight)} {
		h.click(f32.Point{X: 30, Y: y}, layout)
	}
	want := []int{24, 23}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("row click indices = %v, want %v", got, want)
	}
	for i, row := range grid.Rows {
		if expect := i == 23; row.Selected != expect {
			t.Fatalf("Rows[%d].Selected = %v, want %v", i, row.Selected, expect)
		}
	}
}
