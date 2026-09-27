package components

import (
	"fmt"
	"testing"

	"gioui.org/f32"
	gio "gioui.org/layout"

	"db_ops_studio/internal/ui/theme"
)

// 表头右键菜单的交互闸门（§6.18）。
//
// 这一批守的是纯函数与单元测试给不出的四件事：
//   - 右键那一下会不会被菜单自己的收起区吃掉（弹出即关闭，与筛选面板同一坑）；
//   - 两块浮层是不是真的互斥（菜单与面板同时开着时，Esc 与点别处只关得掉一块）；
//   - 点第一行回报的列名是不是被右键那一列的 Title（而不是别的列、不是单元格值）；
//   - 浮层出现前后表格几何有没有变（挤矮一截在窄结果集上看着像掉了行）。
//
// 剪贴板真值不在这里：headless 下 clipboard.WriteCmd 不落系统剪贴板，
// 闸门只能证明「交给它的那串字是列名」，"粘出来确实是列名" 归 §10.3 实机。

// 菜单几何（夹具 1px==1dp）：卡片顶在表头下沿，宽 ActionMenuWidth，上下各 Pad4
// 内衬，行高 DropdownRowHeight 且无间距 ⇒ 第 idx 行的中心 = 表头高 + Pad4 +
// idx*行高 + 行高/2。水平取该列左沿（无横滚时等于 filterColStart），右端夹进视口。
func headerMenuRowY(idx int) float32 {
	return float32(int(theme.HeaderRowHeight+theme.Pad4) + idx*int(theme.DropdownRowHeight) + int(theme.DropdownRowHeight)/2)
}

func headerMenuX(col int) float32 {
	left := int(filterColStart[col])
	if max := 600 - int(ActionMenuWidth); left > max {
		left = max
	}
	return float32(left + int(ActionMenuWidth)/2)
}

// openHeaderMenuAt 右键打开某列的表头菜单，并空转四帧确认它没有当场把自己关掉。
// 与 openFilterPanelAt 同样是前置条件而不是断言：收起区若在同一帧接住弹出那次的
// 按下，后面每一条闸门都会以「菜单没开」失败，读起来像别的缺陷。
func openHeaderMenuAt(t *testing.T, h *routerHarness, grid *DataGrid, layout func(gio.Context), col int) {
	t.Helper()
	h.rightClick(f32.Point{X: headerX(col), Y: headerY}, layout)
	if !grid.headerMenu.Open() {
		t.Fatalf("右键列 %d 表头没弹出动作菜单", col)
	}
	for i := 0; i < 4; i++ {
		h.frame(layout)
		if !grid.headerMenu.Open() {
			t.Fatalf("菜单在弹出后第 %d 帧被自己关掉：弹出那次的按下同时命中了收起区", i+1)
		}
	}
	if got := grid.headerMenuCol; got != col {
		t.Fatalf("菜单服务列 = %d, want %d", got, col)
	}
}

// TestHeaderMenuItemsShape 是「几行、什么字」的单一真值。
func TestHeaderMenuItemsShape(t *testing.T) {
	cases := []struct {
		name string
		col  Column
		want []string
	}{
		{"可筛选列两行，复制在前", Column{Title: "名称", Filterable: true, Sortable: true}, []string{"复制列名", "筛选本列"}},
		{"只开筛选也给两行", Column{Title: "类型", Filterable: true}, []string{"复制列名", "筛选本列"}},
		{"不可筛选不给行", Column{Title: "#", Width: 40}, nil},
		{"只开排序不给行", Column{Title: "耗时", Sortable: true}, nil},
	}
	for _, c := range cases {
		got := headerMenuItems(c.col)
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s: headerMenuItems = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestHeaderMenuRightClickOpensMenuNotPanel 右键一步到的是菜单，不再是面板。
// 顺带钉住两条「右键不该碰」的既有事实：不翻排序、不调列宽。
func TestHeaderMenuRightClickOpensMenuNotPanel(t *testing.T) {
	h, grid, layout := filterClickFixture(t)

	h.rightClick(f32.Point{X: headerX(1), Y: headerY}, layout)
	if !grid.headerMenu.Open() {
		t.Fatal("右键表头没弹出菜单")
	}
	if grid.filterPanel.open {
		t.Fatal("右键表头仍然一步弹出筛选面板：菜单被绕过了")
	}
	if got := grid.headerMenu.Items; len(got) != 2 || got[0] != "复制列名" || got[1] != "筛选本列" {
		t.Fatalf("菜单行 = %v, want [复制列名 筛选本列]", got)
	}
	for i := 0; i < 4; i++ {
		h.frame(layout)
		if !grid.headerMenu.Open() {
			t.Fatalf("菜单在弹出后第 %d 帧被自己关掉", i+1)
		}
	}
	if got := grid.SortColumn(); got != -1 {
		t.Fatalf("右键把排序带到了列 %d", got)
	}
	if got := grid.Columns[1].Width; got != 140 {
		t.Fatalf("右键把列 1 的宽度改成了 %v", got)
	}
}

// TestHeaderMenuCopyRowReportsTitle 点第一行：回调拿到的是被右键那一列的标题原样，
// 而且菜单收起。这是「复制列名」整条需求唯一的自动化落点。
func TestHeaderMenuCopyRowReportsTitle(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	var copied []string
	grid.OnColumnCopy = func(name string) { copied = append(copied, name) }
	openHeaderMenuAt(t, h, grid, layout, 2)

	h.click(f32.Point{X: headerMenuX(2), Y: headerMenuRowY(0)}, layout)
	if got := fmt.Sprint(copied); got != "[类型]" {
		t.Fatalf("OnColumnCopy = %s, want [类型]（列 2 的 Title 原样，不加引号与前缀）", got)
	}
	if grid.headerMenu.Open() {
		t.Fatal("点了菜单行而菜单还开着")
	}
	if grid.filterPanel.open {
		t.Fatal("点「复制列名」把筛选面板一起弹开了")
	}
}

// TestHeaderMenuCopyFollowsRightClickedColumn 三列各右键一次，回报的必须是各自的列名。
// 只测一列的话，「菜单记住是哪一列」这件事在任何一列上都能蒙过去。
func TestHeaderMenuCopyFollowsRightClickedColumn(t *testing.T) {
	for _, col := range []int{1, 2, 3} {
		h, grid, layout := filterClickFixture(t)
		var copied []string
		grid.OnColumnCopy = func(name string) { copied = append(copied, name) }
		openHeaderMenuAt(t, h, grid, layout, col)
		h.click(f32.Point{X: headerMenuX(col), Y: headerMenuRowY(0)}, layout)
		if want := grid.Columns[col].Title; len(copied) != 1 || copied[0] != want {
			t.Fatalf("右键列 %d 后复制得到 %v, want [%s]", col, copied, want)
		}
	}
}

// TestHeaderMenuFilterRowOpensPanelOnThatColumn 点第二行进面板，且面板服务的是
// 刚才被右键那一列；已有条件照旧回填（用户接着改而不是重打）。
func TestHeaderMenuFilterRowOpensPanelOnThatColumn(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	grid.SetFilter(2, "SSH") // 先给一列挂上条件，才看得出回填有没有跟对列
	openHeaderMenuAt(t, h, grid, layout, 2)

	h.click(f32.Point{X: headerMenuX(2), Y: headerMenuRowY(1)}, layout)
	if !grid.filterPanel.open {
		t.Fatal("点「筛选本列」没弹出面板")
	}
	if grid.headerMenu.Open() {
		t.Fatal("面板弹出而菜单还压在上面")
	}
	if got := grid.filterPanel.col; got != 2 {
		t.Fatalf("面板服务列 = %d, want 2", got)
	}
	if got := grid.filterPanel.editor.Text(); got != "SSH" {
		t.Fatalf("面板输入框回填 %q, want SSH", got)
	}
}

// TestHeaderMenuAndPanelMutuallyExclusive 两块浮层同帧只能有一块开着：
// 面板开着时右键另一列，只剩菜单；从菜单进面板，菜单收起。
func TestHeaderMenuAndPanelMutuallyExclusive(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	openFilterPanelAt(t, h, grid, layout, 1)
	if !grid.filterPanel.open {
		t.Fatal("前置条件坏了：面板没开")
	}

	h.rightClick(f32.Point{X: headerX(2), Y: headerY}, layout)
	if !grid.headerMenu.Open() {
		t.Fatal("面板开着时右键另一列没弹出菜单")
	}
	if grid.filterPanel.open {
		t.Fatal("菜单弹出而筛选面板没收：两块浮层会叠在一起，此时 Esc 只关得掉看得见的那块")
	}
	if got := grid.filterPanel.col; got != 1 {
		t.Fatalf("菜单还没被点，面板就被挪到了列 %d, want 仍记着 1", got)
	}
	h.frame(layout)
	if !grid.headerMenu.Open() || grid.filterPanel.open {
		t.Fatalf("下一帧 menu=%t panel=%t, want true/false", grid.headerMenu.Open(), grid.filterPanel.open)
	}
}

// TestHeaderMenuClickOutsideDismissesKeepingCondition 点菜单外只收起菜单，
// 已生效的条件一个字不动。
func TestHeaderMenuClickOutsideDismissesKeepingCondition(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	openFilterPanelAt(t, h, grid, layout, 1)
	h.typeText(&grid.filterPanel.editor, "wal", layout)
	h.frame(layout)
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("VisibleRows = %d, want 1", got)
	}

	openHeaderMenuAt(t, h, grid, layout, 2)
	// y=200 在四行数据（止于 28+4*26=132）之下的空白区，x=580 在 115dp 宽菜单之外。
	h.click(f32.Point{X: 580, Y: 200}, layout)
	if grid.headerMenu.Open() {
		t.Fatal("点菜单外没收起菜单")
	}
	if !grid.FilterActive() || grid.FilterText(1) != "wal" {
		t.Fatalf("收起菜单把条件一起撤了：active=%t text=%q", grid.FilterActive(), grid.FilterText(1))
	}
	h.frame(layout)
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("收起菜单后 VisibleRows = %d, want 1", got)
	}
}

// TestHeaderMenuUnfilterableColumnGivesNothing 「#」序号列保持现状：右键既不弹面板
// 也不弹菜单（datagram_filter_click_test.go 里那条既有断言的菜单版补集）。
func TestHeaderMenuUnfilterableColumnGivesNothing(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	h.rightClick(f32.Point{X: headerX(0), Y: headerY}, layout)
	if grid.headerMenu.Open() {
		t.Fatal("不可筛选的序号列弹出了菜单")
	}
	if grid.filterPanel.open {
		t.Fatal("不可筛选的序号列弹出了面板")
	}
	if got := grid.headerMenu.Items; len(got) != 0 {
		t.Fatalf("序号列给菜单塞了行：%v", got)
	}
	h.frame(layout)
	h.frame(layout)
	if grid.headerMenu.Open() {
		t.Fatal("序号列的菜单延迟一帧才出现：命中区没被 Filterable 关住")
	}
}

// TestHeaderMenuDoesNotChangeGeometry 菜单出现与收起前后，逐列像素宽、表头高、
// 可见行数全等：浮层不进布局尺寸。
//
// 与 TestFilterMarkerDoesNotChangeColumnWidths 同一手法，但那是「表头画一条带」，
// 这是「多一块 deferred 卡片」——后者才真有可能把行带挤矮。
func TestHeaderMenuDoesNotChangeGeometry(t *testing.T) {
	h, grid, _ := filterClickFixture(t)
	var captured gio.Context
	layout := func(gtx gio.Context) { captured = gtx; grid.Layout(gtx, h.th) }
	h.frame(layout)
	beforeW := append([]int(nil), grid.columnPixelWidths(captured)...)
	beforeRows := grid.VisibleRows()

	openHeaderMenuAt(t, h, grid, layout, 2)
	afterW := append([]int(nil), grid.columnPixelWidths(captured)...)
	if fmt.Sprint(afterW) != fmt.Sprint(beforeW) {
		t.Fatalf("菜单弹出改了列宽：%v -> %v", beforeW, afterW)
	}
	if got := grid.VisibleRows(); got != beforeRows {
		t.Fatalf("菜单弹出把行带挤矮了：VisibleRows %d -> %d", beforeRows, got)
	}
	if got := captured.Constraints.Max.Y; got != 240 {
		t.Fatalf("夹具窗口高度变了：%d, want 240", got)
	}

	grid.headerMenu.Close()
	h.frame(layout)
	restored := append([]int(nil), grid.columnPixelWidths(captured)...)
	if fmt.Sprint(restored) != fmt.Sprint(beforeW) {
		t.Fatalf("菜单收起后列宽没回到原样：%v -> %v", beforeW, restored)
	}
}

// TestHeaderMenuKeepsSelectedCell 右键表头、点菜单行、点别处收起，全程都不该抹掉
// 格级选中，因为那个选中格是用户下一步按 Ctrl+C 的唯一依据，而
// clearSelectionIfUnfocused 每帧都在看网格是否持焦。
//
// 这里原本写的理由是「菜单行是 widget.Clickable，不领键盘焦点」——取证证伪了：
// vendored widget/button.go:157-160 让每一颗 Clickable 在鼠标**按下**那一步就发出
// key.FocusCmd 抢焦，所以这条闸门是真的会红（撤掉菜单存续期间那道每帧
// FocusCmd{gridTag} 即红，2026-09-27 对照 C1）。它守的是行为，不是某条已成立的性质。
func TestHeaderMenuKeepsSelectedCell(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	var copied []string
	grid.OnColumnCopy = func(name string) { copied = append(copied, name) }

	// 先点一格把键盘焦点落到网格上（没有焦点，选中档本来就会被抹掉，测不出菜单的责任）。
	h.click(f32.Point{X: headerX(1), Y: rowY(1)}, layout)
	h.frame(layout)
	if !selTier(grid, 1, 1, 1) {
		t.Fatal("前置条件坏了：点了一格而它不在选中档")
	}

	openHeaderMenuAt(t, h, grid, layout, 2)
	if !selTier(grid, 1, 1, 1) {
		t.Fatal("右键表头开菜单把格级选中抹掉了")
	}
	h.click(f32.Point{X: headerMenuX(2), Y: headerMenuRowY(0)}, layout)
	if len(copied) != 1 {
		t.Fatalf("菜单第一行没回调：%v", copied)
	}
	if !selTier(grid, 1, 1, 1) {
		t.Fatal("点「复制列名」把格级选中抹掉了（焦点不该换主人）")
	}
}
