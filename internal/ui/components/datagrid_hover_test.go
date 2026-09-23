package components

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// 结果网格的悬停档。这套夹具的几何与 cmd/themecheck 的 cellSelectionShot 同一算法
// （表头 HeaderRowHeight，其下每行 RowHeight），像素闸门与进程内闸门因此量的是同一个坐标。

// hoverFixture 是一张没有 OnRowClick 的结果网格：三列定宽 40/200/120，三行数据。
func hoverFixture() *DataGrid {
	return NewDataGrid(
		[]Column{
			{Title: "#", Width: unit.Dp(40)},
			{Title: "name", Width: unit.Dp(200)},
			{Title: "value", Width: unit.Dp(120)},
		},
		[]Row{
			{Cells: []string{"1", "wallets", "18"}},
			{Cells: []string{"2", "inventory", "1240"}},
			{Cells: []string{"3", "orders", "812.5"}},
		},
	)
}

// colMidX 返回第 i 列的水平中心；列宽 40/200/120 依次紧邻排布。
func colMidX(i int) float32 {
	edges := []int{0, 40, 240, 360}
	return float32(edges[i]+edges[i+1]) / 2
}

// rowMidY 返回第 i 行（视图位置）的垂直中心。
func rowMidY(i int) float32 {
	h := float32(theme.HeaderRowHeight)
	r := float32(theme.RowHeight)
	return h + float32(i)*r + r/2
}

func move(h *routerHarness, grid *DataGrid, x, y float32) {
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	h.queue(pointer.Move, f32.Point{X: x, Y: y}, 0)
	h.frame(layout)
}

func TestCellPaintTiers(t *testing.T) {
	selBg, selFg, selFill := cellPaint(true, false)
	hovBg, hovFg, hovFill := cellPaint(false, true)
	_, idleFg, idleFill := cellPaint(false, false)

	if !selFill || !hovFill {
		t.Fatalf("选中/悬停两档都该铺底：sel=%t hover=%t", selFill, hovFill)
	}
	if idleFill {
		t.Fatal("静止档不该铺底：铺了就等于整表刷成一片色")
	}
	if selBg == hovBg {
		t.Fatalf("选中档与悬停档同色（%v），指针划过的格子分不出「哪一格被选中」", selBg)
	}
	// 指针划过已经选中的那一格时，取的必须还是选中档。
	if bg, fg, fill := cellPaint(true, true); !fill || bg != selBg || fg != selFg {
		t.Fatalf("选中+悬停同格取到 %v/%v，want 选中档 %v/%v", bg, fg, selBg, selFg)
	}
	// 墨色只在选中档变：悬停改字色会让整表在鼠标底下闪动。
	if hovFg != idleFg {
		t.Fatalf("悬停档改了墨色（%v vs 静止 %v）", hovFg, idleFg)
	}
	// 两档底色都必须来自 OptionVisual，站点不再自行挑 token。
	if want, _ := OptionVisual(false, true); hovBg != want {
		t.Fatalf("悬停底色 %v 不是 OptionVisual 的悬停档 %v", hovBg, want)
	}
	if want, _ := OptionVisual(true, false); selBg != want {
		t.Fatalf("选中底色 %v 不是 OptionVisual 的选中档 %v", selBg, want)
	}
}

// 指针进格才亮、出格就退，且只亮那一格——「别顺手把整行刷成悬停色」这句
// 就是这个断言。它同时是坐标配错的探测器：读错槽位时邻格/别行会跟着亮。
func TestDataGridCellHoverFollowsPointer(t *testing.T) {
	h := newRouterHarness(t)
	grid := hoverFixture()
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	h.frame(layout) // 先注册本帧命中区

	move(h, grid, colMidX(1), rowMidY(1))

	if _, _, fill := grid.cellState(1, 1, 1); !fill {
		t.Fatal("指针停在 (视图行1, 列1) 上，这一格却没进悬停档")
	}
	for _, other := range []struct{ view, col int }{
		{1, 0}, {1, 2}, // 同一行的左右邻格
		{0, 1}, {2, 1}, // 同一列的上下两行
	} {
		if _, _, fill := grid.cellState(other.view, other.view, other.col); fill {
			t.Fatalf("指针不在 (视图行%d, 列%d) 上，它却亮了", other.view, other.col)
		}
	}

	// 换格：前一格必须退回静止档（gesture.Click 收到 Leave）。不清的话整表会糊成一片灰，
	// 而且这条比「亮起来」更容易被漏掉——漏掉后界面看着仍然能用。
	move(h, grid, colMidX(2), rowMidY(0))
	if _, _, fill := grid.cellState(1, 1, 1); fill {
		t.Fatal("指针已移走，(视图行1, 列1) 还停在悬停档")
	}
	if _, _, fill := grid.cellState(0, 0, 2); !fill {
		t.Fatal("指针移到 (视图行0, 列2) 却没进悬停档")
	}
}

// 点中之后的那一帧，指针仍在同一格上：选中档必须压过悬停档。
func TestDataGridSelectionOutranksHover(t *testing.T) {
	h := newRouterHarness(t)
	grid := hoverFixture()
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	h.frame(layout)
	h.click(f32.Point{X: colMidX(1), Y: rowMidY(1)}, layout)

	if _, _, fill := grid.cellState(1, 1, 1); !fill {
		t.Fatal("点中之后这一格反而没有底色了")
	}
	bg, fg, _ := grid.cellState(1, 1, 1)
	wantBg, wantFg := OptionVisual(true, false)
	if bg != wantBg || fg != wantFg {
		t.Fatalf("选中+悬停同格取到 %v/%v，want 选中档 %v/%v", bg, fg, wantBg, wantFg)
	}
	// 同格的邻格仍停在静止档，说明铺底范围是一格而不是一行。
	if _, _, fill := grid.cellState(1, 1, 2); fill {
		t.Fatal("选中把同行右邻格一起刷了")
	}
}

// 排序之后：悬停跟着**屏幕位置**走，选中跟着**数据下标**走。两者用的下标体系不同，
// cellState 是唯一入口，走错任何一边都会把高亮刷到另一条记录上。
func TestDataGridHoverTracksVisualRowWhenSorted(t *testing.T) {
	h := newRouterHarness(t)
	grid := hoverFixture()
	grid.Columns[0].Sortable = true
	grid.SetSort(0, false) // 降序：视图行 0 是数据行 2
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	h.frame(layout)

	move(h, grid, colMidX(1), rowMidY(0))

	if _, _, fill := grid.cellState(2, 0, 1); !fill {
		t.Fatal("排序后指针停在最上面那一行，它却没进悬停档")
	}
	if _, _, fill := grid.cellState(1, 1, 1); fill {
		t.Fatal("悬停按数据下标判到了别的行：视图行 1 上没有指针")
	}
}

// 挂了 OnRowClick 的表在行一级铺底，格级悬停必须恒为静止档——
// 否则同一张表会同时出现行灰带与格灰块两套语言。
func TestDataGridRowClickGridHasNoCellHover(t *testing.T) {
	h := newRouterHarness(t)
	grid := hoverFixture()
	grid.OnRowClick = func(int) {}
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	h.frame(layout)

	move(h, grid, colMidX(1), rowMidY(1))

	for view := 0; view < 3; view++ {
		for col := 0; col < 3; col++ {
			if _, _, fill := grid.cellState(view, view, col); fill {
				t.Fatalf("整行可点的网格在 (行%d, 列%d) 上铺了格级底色", view, col)
			}
		}
	}
	if !grid.rowClicks[1].Hovered() {
		t.Fatal("格级悬停没做，行级悬停却也没了：这条表等于完全没有指针反馈")
	}
}
