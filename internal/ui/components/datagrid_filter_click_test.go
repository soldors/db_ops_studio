package components

import (
	"fmt"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	gio "gioui.org/layout"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// 列筛选的交互闸门：真实 input.Router 逐帧驱动，右键与打字都走事件通道。
//
// 这里守的是纯函数层证不到的四件事：
//   - 右键那一下会不会被「点面板外收起」那块区域自己吃掉（弹出即关闭）；
//   - 输入框拿不拿得到键盘焦点（拿不到就是中文输入法打到上一个输入框，§3.13）；
//   - 「收起浮层」与「撤掉条件」是不是两件事；
//   - 面板里的按钮点下去收不收得起。
//
// 可点坐标一律由 token 推出（1px==1dp），不硬编码像素。

func filterCols() []Column {
	return []Column{
		{Title: "#", Width: unit.Dp(40), Mono: true},
		{Title: "名称", Width: unit.Dp(140), Sortable: true, Filterable: true},
		{Title: "类型", Width: unit.Dp(140), Sortable: true, Filterable: true},
		{Title: "目标地址", Flex: 1, Sortable: true, Filterable: true},
	}
}

// filterClickFixture 起一张 4 行 4 列的表，形状取自设置页那张。
func filterClickFixture(t *testing.T) (*routerHarness, *DataGrid, func(gio.Context)) {
	t.Helper()
	h := newRouterHarness(t)
	rows := []Row{
		{Cells: []string{"1", "wallets", "MSSQL", "10.0.0.1:1433"}},
		{Cells: []string{"2", "orders", "ORACLE", "10.0.0.2:1521"}},
		{Cells: []string{"3", "sessions", "SSH", "10.0.0.3:22"}},
		{Cells: []string{"4", "billing", "MSSQL", "10.0.0.4:1433"}},
	}
	grid := NewDataGrid(filterCols(), rows)
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	return h, grid, layout
}

// 列水平边界：显式宽度 40/140/140，Flex 列吃掉剩下的 280（夹具窗口 600 宽，
// 网格从 x=0 起画——排序闸门里同一套算法已经标定过）。
var filterColStart = []float32{0, 40, 180, 320}
var filterColWidth = []float32{40, 140, 140, 280}

// headerX 返回第 col 列表头格子的水平中心。
func headerX(col int) float32 { return filterColStart[col] + filterColWidth[col]/2 }

// headerY 是表头带（28dp）的垂直中心。
const headerY = float32(int(theme.HeaderRowHeight) / 2)

// rowY 返回第 i 个视图行的垂直中心。
func rowY(i int) float32 {
	return float32(int(theme.HeaderRowHeight)+i*int(theme.RowHeight)+int(theme.RowHeight)/2) - 1
}

// filterPanelBandY 是面板底部动作带的垂直中心。面板顶在表头下沿，自然高
// = Pad6*2 + FilterTitleHeight + FilterRowGap*2 + InputHeight + ButtonHeight，
// 动作带坐在底部 Pad6 之上，故中心 = top + height - Pad6 - ButtonHeight/2。
func filterPanelBandY() int {
	top := int(theme.HeaderRowHeight)
	h := int(theme.Pad6*2 + theme.FilterTitleHeight + theme.FilterRowGap*2 + theme.InputHeight + theme.ButtonHeight)
	return top + h - int(theme.Pad6) - int(theme.ButtonHeight)/2
}

// filterPanelX0/X1 是面板的水平占位：贴在列 1 左沿 x=40，宽 max(200dp, 140dp)=200。
const (
	filterPanelX0 = 40
	filterPanelX1 = 240
)

// openFilterPanelAt 走完整的两步路径打开某列面板：右键表头弹菜单 → 点第二行
// 「筛选本列」→ 等输入框真的持有键盘焦点。
//
// §6.18 之前这条是右键一步到位，改成两步是因为右键现在弹的是动作菜单。
// 焦点没落下来就直接打字，测到的是「编辑器没焦点」而不是「组件没接住字」，
// 所以这里把它做成所有打字类闸门的前置条件。
func openFilterPanelAt(t *testing.T, h *routerHarness, grid *DataGrid, layout func(gio.Context), col int) *DataGrid {
	t.Helper()
	openHeaderMenuAt(t, h, grid, layout, col)
	h.click(f32.Point{X: headerMenuX(col), Y: headerMenuRowY(1)}, layout)
	if !grid.filterPanel.open {
		t.Fatalf("右键后经菜单点「筛选本列」没弹出面板（列 %d）", col)
	}
	if !h.waitFocus(&grid.filterPanel.editor, layout) {
		t.Fatalf("面板输入框没拿到键盘焦点（列 %d）", col)
	}
	return grid
}

// TestFilterHeaderRightClickOpensPanelViaMenu 是这条路径的两步版（原名
// …RightClickOpensPanel，§6.18 把右键改成先弹菜单，断言随之改成经菜单落定而不是删掉）。
// 守的还是同一件事：面板会不会在弹出后的下一帧被自己那次的按下关掉——现在这段风险
// 落在「菜单活过四帧」＋「从菜单进的面板活过四帧」两段上。
func TestFilterHeaderRightClickOpensPanelViaMenu(t *testing.T) {
	h, grid, layout := filterClickFixture(t)

	openFilterPanelAt(t, h, grid, layout, 1)
	for i := 0; i < 4; i++ {
		h.frame(layout)
		if !grid.filterPanel.open {
			t.Fatalf("面板在弹出后第 %d 帧被自己关掉：链路上某一环的收起区抢吃到了弹出那次按下", i+1)
		}
	}
	if grid.headerMenu.Open() {
		t.Fatal("进面板之后菜单还压在上面")
	}

	// 负对照：两步走完之后，右键链路仍然不该翻排序、也不该调列宽。
	if got := grid.SortColumn(); got != -1 {
		t.Fatalf("右键把排序带到了列 %d", got)
	}
	if got := grid.Columns[1].Width; got != unit.Dp(140) {
		t.Fatalf("右键把列 1 的宽度改成了 %v", got)
	}
}

// TestFilterHeaderMenuSwitchesPanelColumn 面板跟着最新一次落定的动作走（原名
// TestFilterHeaderRightClickSwitchesColumn：换列现在要经菜单点一次「筛选本列」）。
// 在另一列上开菜单不该把面板留在原来那一列，也不该两块浮层同时开着。
func TestFilterHeaderMenuSwitchesPanelColumn(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	openFilterPanelAt(t, h, grid, layout, 1)

	openHeaderMenuAt(t, h, grid, layout, 2)
	if grid.filterPanel.open {
		t.Fatal("换列右键后面板与菜单同时开着")
	}
	h.click(f32.Point{X: headerMenuX(2), Y: headerMenuRowY(1)}, layout)
	if !grid.filterPanel.open {
		t.Fatal("经菜单换列时面板没弹出：收起与重开的顺序反了")
	}
	if got := grid.filterPanel.col; got != 2 {
		t.Fatalf("面板服务列 = %d, want 2", got)
	}
	h.frame(layout)
	if !grid.filterPanel.open || grid.filterPanel.col != 2 {
		t.Fatalf("下一帧 open=%t col=%d, want true/2", grid.filterPanel.open, grid.filterPanel.col)
	}
}

// TestFilterLeftClickDoesNotOpenPanel 左键只做排序，不弹面板也不弹菜单。
func TestFilterLeftClickDoesNotOpenPanel(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	h.click(f32.Point{X: headerX(1), Y: headerY}, layout)
	if grid.filterPanel.open {
		t.Fatal("左键弹出了筛选面板")
	}
	if grid.headerMenu.Open() {
		t.Fatal("左键弹出了表头菜单（右键专属的浮层漏给了主键）")
	}
	if got := grid.SortColumn(); got != 1 {
		t.Fatalf("左键没排序：SortColumn = %d, want 1", got)
	}
}

// TestFilterUnfilterableColumnIgnoresRightClick 序号列没登记右键命中区，按下去
// 不该有任何反应（面板开到没开的列上，标题与宽度都会错位）。
func TestFilterUnfilterableColumnIgnoresRightClick(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	h.rightClick(f32.Point{X: headerX(0), Y: headerY}, layout)
	if grid.filterPanel.open {
		t.Fatal("不可筛选的序号列弹出了面板")
	}
	h.frame(layout)
	h.frame(layout)
	if grid.filterPanel.open {
		t.Fatal("序号列的面板延迟一帧才出现：命中区没被 Filterable 关住")
	}
}

// TestFilterTypingFiltersLive 是「输入即生效」：逐字经 key.EditEvent 打进输入框，
// 每字过一次 router.Frame；Rows 始终 4 行，视图行数跟着变。
func TestFilterTypingFiltersLive(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	openFilterPanelAt(t, h, grid, layout, 1)
	editor := &grid.filterPanel.editor
	if got := editor.Text(); got != "" {
		t.Fatalf("在无条件列上打开面板，输入框却已有 %q", got)
	}

	h.typeText(editor, "wal", layout)
	if !grid.FilterActive() {
		t.Fatal("敲了三个字而筛选没生效：ChangeEvent 没被读到")
	}
	if got := grid.FilterText(1); got != "wal" {
		t.Fatalf("FilterText = %q, want wal", got)
	}
	h.frame(layout)
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("VisibleRows = %d, want 1（4 行里只有 wallets 含 wal）", got)
	}
	if got := grid.Rows[grid.dataIndex(0)].Cell(1); got != "wallets" {
		t.Fatalf("留下的那行名称 = %q, want wallets", got)
	}
	if len(grid.Rows) != 4 {
		t.Fatalf("Rows 被改写了：len = %d, want 4", len(grid.Rows))
	}

	// 继续打字收窄到 0 命中：视图必须空掉，而不是退回「全命中」。
	h.typeText(editor, "lets9", layout)
	h.frame(layout)
	if got := grid.VisibleRows(); got != 0 {
		t.Fatalf("收窄到 wallets9 后 VisibleRows = %d, want 0", got)
	}
}

// TestFilterPanelSurvivesClicksInsideIt 面板内的按下不该把它收起：收起区登记在录制宏
// 之外，面板里的控件不是它的后代（SelectBox 同一手法，这里对筛选面板独立再证一次）。
func TestFilterPanelSurvivesClicksInsideIt(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	openFilterPanelAt(t, h, grid, layout, 1)
	editor := &grid.filterPanel.editor
	h.typeText(editor, "wal", layout)
	h.frame(layout)

	// 点在输入框自己身上：面板顶(28) + 标题带(20) + 间距(6) + Pad6，再取 InputHeight 中点。
	editorY := int(theme.HeaderRowHeight+theme.Pad6+theme.FilterTitleHeight+theme.FilterRowGap) + int(theme.InputHeight)/2
	h.click(f32.Point{X: (filterPanelX0 + filterPanelX1) / 2, Y: float32(editorY)}, layout)
	h.frame(layout)
	if !grid.filterPanel.open {
		t.Fatal("点面板内的输入框把面板收起了")
	}
	if got := grid.FilterText(1); got != "wal" {
		t.Fatalf("点面板内还改写了条件：%q", got)
	}
}

// TestFilterClickOutsideDismissesKeepingConditionViaMenu 「收起这块浮层」与「撤掉条件」
// 是两件事：点面板外只收起浮层，筛掉的行仍然筛着。（原名去掉 ViaMenu：进入面板的方式
// 在 §6.18 从右键一步变成右键＋菜单两步，这条断言本身没变。）
func TestFilterClickOutsideDismissesKeepingConditionViaMenu(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	openFilterPanelAt(t, h, grid, layout, 1)
	h.typeText(&grid.filterPanel.editor, "wal", layout)
	h.frame(layout)
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("VisibleRows = %d, want 1", got)
	}

	// 网格右端空白行：x=580 远在面板右界 240 之外，y 落在第一行上。
	h.click(f32.Point{X: 580, Y: rowY(0)}, layout)
	if grid.filterPanel.open {
		t.Fatal("点面板外没收起面板")
	}
	if !grid.FilterActive() || grid.FilterText(1) != "wal" {
		t.Fatal("点面板外把条件一起撤了")
	}
	h.frame(layout)
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("收起后 VisibleRows = %d, want 1", got)
	}

	// 再走一遍右键 → 菜单 → 「筛选本列」：条件原文回填，用户接着改而不是重打一遍。
	openFilterPanelAt(t, h, grid, layout, 1)
	if got := grid.filterPanel.editor.Text(); got != "wal" {
		t.Fatalf("重开面板输入框回填 %q, want wal", got)
	}
}

// TestFilterEnterClosesKeepingCondition Enter 收起面板、条件保留、输入框内容不动。
//
// 主键盘回车上报 key.NameReturn、小键盘与合成键上报 key.NameEnter，两颗都要收：
// 只接一颗的话，另一颗会走编辑器的 command 分支往条件里插一个换行（SingleLine
// 把 "\n" 换成 " "），于是「按回车收起」变成「按回车改了条件」。
func TestFilterEnterClosesKeepingCondition(t *testing.T) {
	for _, name := range []key.Name{key.NameEnter, key.NameReturn} {
		h, grid, layout := filterClickFixture(t)
		openFilterPanelAt(t, h, grid, layout, 1)
		h.typeText(&grid.filterPanel.editor, "wal", layout)
		h.frame(layout)
		if got := grid.VisibleRows(); got != 1 {
			t.Fatalf("%v: VisibleRows = %d, want 1", name, got)
		}

		h.pressKey(name, layout)
		h.frame(layout)
		if grid.filterPanel.open {
			t.Fatalf("%v 没收起面板", name)
		}
		if !grid.FilterActive() || grid.FilterText(1) != "wal" {
			t.Fatalf("%v 之后条件变了：active=%t text=%q", name, grid.FilterActive(), grid.FilterText(1))
		}
		if got := grid.filterPanel.editor.Text(); got != "wal" {
			t.Fatalf("%v 改写了输入框内容：%q（多出来的空格会一起进条件）", name, got)
		}
		h.frame(layout)
		if got := grid.VisibleRows(); got != 1 {
			t.Fatalf("%v 收起后 VisibleRows = %d, want 1", name, got)
		}
	}
}

// TestFilterEscapeClosesKeepingCondition Esc 收起面板且条件一律不动。
func TestFilterEscapeClosesKeepingCondition(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	openFilterPanelAt(t, h, grid, layout, 1)
	h.typeText(&grid.filterPanel.editor, "wal", layout)
	h.frame(layout)

	h.pressKey(key.NameEscape, layout)
	h.frame(layout)
	if grid.filterPanel.open {
		t.Fatal("Esc 没收起面板")
	}
	if !grid.FilterActive() || grid.FilterText(1) != "wal" {
		t.Fatal("Esc 把条件撤了")
	}
	if got := grid.filterPanel.editor.Text(); got != "wal" {
		t.Fatalf("Esc 改写了输入框：%q", got)
	}
	h.frame(layout)
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("Esc 之后 VisibleRows = %d, want 1", got)
	}
}

// TestFilterClearColumnButton 面板底部的「清除本列」点得动，而且只清这一列。
// 坐标不硬编码：在动作带那一条 y 上扫过去，取第一个真的把本列条件清掉的 x。
func TestFilterClearColumnButton(t *testing.T) {
	band := filterPanelBandY()
	for x := filterPanelX0 + 4; x <= filterPanelX1-4; x += 4 {
		h, grid, layout := filterClickFixture(t)
		grid.SetFilter(2, "MSSQL") // 另一列同时开着：才看得出「本列」没有越界
		openFilterPanelAt(t, h, grid, layout, 1)
		h.typeText(&grid.filterPanel.editor, "wal", layout)
		h.frame(layout)

		h.click(f32.Point{X: float32(x), Y: float32(band)}, layout)
		if grid.FilterText(1) != "" {
			continue
		}
		if got := grid.FilterText(2); got != "MSSQL" {
			t.Fatalf("「清除本列」把没碰过的列 2 的 %q 一起清了（命中于 x=%d）", got, x)
		}
		if got := grid.FilterCount(); got != 1 {
			t.Fatalf("FilterCount = %d, want 1", got)
		}
		if got := grid.filterPanel.editor.Text(); got != "" {
			t.Fatalf("清除后输入框还剩 %q, want 空", got)
		}
		if !grid.filterPanel.open {
			t.Fatalf("点面板内的按钮把面板收起了（命中于 x=%d）", x)
		}
		h.frame(layout)
		// 只剩「类型含 MSSQL」：wallets 与 billing 两行。
		if got := grid.VisibleRows(); got != 2 {
			t.Fatalf("清除本列后 VisibleRows = %d, want 2", got)
		}
		t.Logf("「清除本列」命中于 x=%d, y=%d", x, band)
		return
	}
	t.Fatalf("在动作带 y=%d 的 x=%d..%d 区间里扫不到「清除本列」按钮", band, filterPanelX0+4, filterPanelX1-4)
}

// TestFilterClearAllButtonOnlyForMultipleColumns 「清除全部」只在多列互筛时出现：
// 只筛一列时它与「清除本列」是同一件事，两颗并排等于让人猜哪颗不一样。
//
// 静止态用按钮结构体是否被排过版来判（k==1 时那条分支根本不构造这颗按钮），
// 生效态再用命中区扫描证明它真的点得动、且一次撤掉两列。
func TestFilterClearAllButtonOnlyForMultipleColumns(t *testing.T) {
	band := filterPanelBandY()

	h, grid, layout := filterClickFixture(t)
	openFilterPanelAt(t, h, grid, layout, 1)
	h.typeText(&grid.filterPanel.editor, "wal", layout)
	for i := 0; i < 3; i++ {
		h.frame(layout)
	}
	if got := grid.filterPanel.clear.Label; got != "清除本列" {
		t.Fatalf("「清除本列」标签 = %q", got)
	}
	if got := grid.filterPanel.clearAll.Label; got != "" {
		t.Fatalf("只筛一列时出现了「清除全部」（标签 %q）", got)
	}
	// 单列时整条动作带里最右那颗按钮就是「清除本列」：它右边到面板右界之间不该
	// 还有点得动的东西——点那里只会落在面板外的空白上（这里 x 仍在面板内，不该收起）。
	h.click(f32.Point{X: filterPanelX1 - 6, Y: float32(band)}, layout)
	// 面板内、单按钮右侧的那一点什么都没有：既不收起、也不清条件、也不换列。
	if !grid.filterPanel.open || !grid.FilterActive() || grid.filterPanel.col != 1 {
		t.Fatalf("点单列面板右侧空白处之后 open=%t active=%t col=%d", grid.filterPanel.open, grid.FilterActive(), grid.filterPanel.col)
	}

	// 两列：第二颗出现，且一次撤干净。
	h2, grid2, layout2 := filterClickFixture(t)
	grid2.SetFilter(2, "MSSQL")
	openFilterPanelAt(t, h2, grid2, layout2, 1)
	h2.typeText(&grid2.filterPanel.editor, "wal", layout2)
	h2.frame(layout2)
	if got := grid2.filterPanel.clearAll.Label; got != "清除全部 (2)" {
		t.Fatalf("双列筛选时「清除全部」标签 = %q, want 清除全部 (2)", got)
	}
	for x := filterPanelX0 + 4; x <= filterPanelX1-4; x += 4 {
		h3, grid3, layout3 := filterClickFixture(t)
		grid3.SetFilter(2, "MSSQL")
		openFilterPanelAt(t, h3, grid3, layout3, 1)
		h3.typeText(&grid3.filterPanel.editor, "wal", layout3)
		h3.frame(layout3)
		h3.click(f32.Point{X: float32(x), Y: float32(band)}, layout3)
		if grid3.FilterActive() {
			continue
		}
		h3.frame(layout3)
		if got := grid3.VisibleRows(); got != 4 {
			t.Fatalf("「清除全部」后 VisibleRows = %d, want 4", got)
		}
		t.Logf("「清除全部」命中于 x=%d, y=%d，比「清除本列」更靠右", x, band)
		return
	}
	t.Fatalf("双列筛选时在动作带 y=%d 上扫不到「清除全部」", band)
}

// TestFilterSelectedRowFilteredOutStillWorks 选中的行被筛掉之后不能再拿旧视图下标
// 去索引它：点击回调仍然回报 Rows 下标，选中态落在视图里真正那一行。
func TestFilterSelectedRowFilteredOutStillWorks(t *testing.T) {
	h, grid, layout := filterClickFixture(t)
	var clicked []int
	grid.OnRowClick = func(i int) { clicked = append(clicked, i) }

	h.click(f32.Point{X: headerX(1), Y: rowY(0)}, layout)
	if len(clicked) != 1 || clicked[0] != 0 {
		t.Fatalf("第一行点击回调 = %v, want [0]", clicked)
	}

	// 用条件把刚选中的 wallets 筛掉。
	grid.SetFilter(1, "order")
	for i := 0; i < 3; i++ {
		h.frame(layout)
	}
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("VisibleRows = %d, want 1", got)
	}
	h.click(f32.Point{X: headerX(1), Y: rowY(0)}, layout)
	if got := clicked[len(clicked)-1]; got != 1 {
		t.Fatalf("筛选后点视图第一行回调 = %d, want 1（Rows 下标）", got)
	}
	if !grid.Rows[1].Selected || grid.Rows[0].Selected {
		t.Fatal("筛选之后选中态落错了行")
	}
}

// TestFilterMarkerDoesNotChangeColumnWidths 生效标记只改表头底边那条带，不吃列宽：
// 同一份 gtx 下筛选前后的逐列像素宽度必须逐格相同。
//
// 这条是「标记不加图标、不改标题字号」那笔决策的机器化表达：只要有人往表头
// 里塞一个漏斗字形，这里就会变红——排序箭头挤掉列名那一笔已经付过学费（§3.7）。
func TestFilterMarkerDoesNotChangeColumnWidths(t *testing.T) {
	h, grid, _ := filterClickFixture(t)
	var captured gio.Context
	layout := func(gtx gio.Context) { captured = gtx; grid.Layout(gtx, h.th) }
	h.frame(layout)
	before := append([]int(nil), grid.columnPixelWidths(captured)...)
	if len(before) != len(filterCols()) {
		t.Fatalf("逐列宽度回报 %d 个, want %d", len(before), len(filterCols()))
	}

	openFilterPanelAt(t, h, grid, layout, 1)
	h.typeText(&grid.filterPanel.editor, "wal", layout)
	grid.CloseFilter() // 收起面板，条件留着——标记要看的正是这个状态
	h.frame(layout)
	if !grid.columnFiltered(1) {
		t.Fatal("表头短带没生效：columnFiltered 没报出该列")
	}
	after := append([]int(nil), grid.columnPixelWidths(captured)...)
	if fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("筛选标记改了列宽：%v -> %v", before, after)
	}
}
