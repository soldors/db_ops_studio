package components

import (
	"fmt"
	"image"
	"strconv"
	"testing"

	"gioui.org/f32"
	gio "gioui.org/layout"
	"gioui.org/op"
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

func TestDataGridPagingSlicesPagesAndClamps(t *testing.T) {
	grid := NewDataGrid([]Column{{Title: "v", Width: unit.Dp(60)}}, numberRows(25))
	grid.PageSize = 10
	if got := grid.PageCount(); got != 3 {
		t.Fatalf("PageCount = %d, want 3", got)
	}
	if got := grid.viewCount(); got != 10 {
		t.Fatalf("page 1 viewCount = %d, want 10", got)
	}
	if got := grid.dataIndex(0); got != 0 {
		t.Fatalf("page 1 first data index = %d, want 0", got)
	}
	grid.SetPage(99)
	if grid.Page() != 2 {
		t.Fatalf("SetPage(99) landed on page %d, want clamped to 2", grid.Page())
	}
	if got := grid.viewCount(); got != 5 {
		t.Fatalf("last page viewCount = %d, want 5", got)
	}
	if got := grid.dataIndex(4); got != 24 {
		t.Fatalf("last page last row data index = %d, want 24", got)
	}
	// 结果集收紧后页号自动回落，不需要调用方照看。
	grid.Rows = numberRows(3)
	if got := grid.dataIndex(0); got != 0 {
		t.Fatalf("after Rows shrank, first data index = %d, want page reset to 0", got)
	}
	if grid.Page() != 0 {
		t.Fatalf("after Rows shrank, page = %d, want 0", grid.Page())
	}
}

func TestDataGridSortedPagingMapsViewToData(t *testing.T) {
	grid := NewDataGrid([]Column{{Title: "v", Width: unit.Dp(60), Sortable: true}}, numberRows(25))
	grid.PageSize = 10
	grid.SetSort(0, false)
	grid.SetPage(1)
	// 降序第 11 大的值是 "15"，而它在原表里是第 14 个下标。
	if got := grid.dataIndex(0); got != 14 {
		t.Fatalf("second page first data index = %d, want 14", got)
	}
	if got := grid.Rows[grid.dataIndex(0)].Cell(0); got != "15" {
		t.Fatalf("second page first cell = %q, want 15", got)
	}
}

func TestDataGridLayoutPagerOnlyForMultiplePages(t *testing.T) {
	th := theme.New()
	var ops op.Ops
	gtx := testGtx(&ops, image.Pt(600, 240))
	grid := NewDataGrid([]Column{{Title: "v", Flex: 1}}, numberRows(5))
	grid.PageSize = 10
	if dims := grid.layoutPager(gtx, th); dims.Size.Y != 0 {
		t.Fatalf("pager height = %d for a single page, want 0", dims.Size.Y)
	}
	grid.Rows = numberRows(25)
	dims := grid.layoutPager(gtx, th)
	if want := gtx.Dp(theme.HeaderRowHeight); dims.Size.Y != want {
		t.Fatalf("pager height = %d, want %d", dims.Size.Y, want)
	}
	if got := pagerSummary(2, 3, 11, 20, 25); got != "第 2/3 页 · 第 11–20 行 · 共 25 行" {
		t.Fatalf("pagerSummary = %q", got)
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

// TestDataGridRowClickReportsDataIndex 验证排序与翻页都不改变回调参数语义：
// 四个模块都用它索引自己那份切片。
func TestDataGridRowClickReportsDataIndex(t *testing.T) {
	h := newRouterHarness(t)
	grid := NewDataGrid([]Column{{Title: "v", Flex: 1, Sortable: true}}, numberRows(25))
	grid.PageSize = 10
	var got []int
	grid.OnRowClick = func(index int) { got = append(got, index) }
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }

	grid.SetSort(0, false)
	grid.SetPage(1)
	// 第二页首行是降序第 11 条，即原下标 14。
	rowY := float32(int(theme.HeaderRowHeight+theme.RowHeight/2)) - 1
	for _, y := range []float32{rowY, rowY + float32(theme.RowHeight)} {
		h.click(f32.Point{X: 30, Y: y}, layout)
	}
	want := []int{14, 13}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("row click indices = %v, want %v", got, want)
	}
	for i, row := range grid.Rows {
		if expect := i == 13; row.Selected != expect {
			t.Fatalf("Rows[%d].Selected = %v, want %v", i, row.Selected, expect)
		}
	}
}

// pagerClickAt 在分页条上从左到右逐点试点击，返回第一个把页号从 from 改到 to 的横坐标。
// Chip 宽度由字形决定，测试不猜坐标：这一条上只有上一页/下一页两个可点控件，
// 点完页号变了就是充分判据。
func pagerClickAt(t *testing.T, from, to int) float32 {
	t.Helper()
	for x := float32(10); x <= 140; x += 6 {
		h := newRouterHarness(t)
		grid := NewDataGrid([]Column{{Title: "v", Flex: 1}}, numberRows(25))
		grid.PageSize = 10
		grid.SetPage(from)
		y := float32(h.size.Y - int(theme.HeaderRowHeight)/2)
		h.click(f32.Point{X: x, Y: y}, func(gtx gio.Context) { grid.Layout(gtx, h.th) })
		if grid.Page() == to {
			return x
		}
	}
	t.Fatalf("no click on the pager band moved page %d to %d", from, to)
	return 0
}

func TestDataGridPagerChipsAreClickable(t *testing.T) {
	prev := pagerClickAt(t, 1, 0)
	next := pagerClickAt(t, 1, 2)
	if prev >= next {
		t.Fatalf("prev button at x=%v must sit left of next button at x=%v", prev, next)
	}
}
