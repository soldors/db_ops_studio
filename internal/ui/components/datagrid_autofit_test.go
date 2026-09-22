package components

import (
	"image"
	"strconv"
	"strings"
	"testing"

	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// newAutoFitGrid 复刻 SQL 查询结果集的列结构：序号列固定，数据列既不给 Width
// 也不给 Flex，即进入自适应模式。rows 里的单元格不含序号列。
func newAutoFitGrid(titles []string, rows ...[]string) *DataGrid {
	cols := make([]Column, 0, len(titles)+1)
	cols = append(cols, Column{Title: "#", Width: unit.Dp(40), Mono: true})
	for _, title := range titles {
		cols = append(cols, Column{Title: title})
	}
	gridRows := make([]Row, 0, len(rows))
	for i, cells := range rows {
		gridRows = append(gridRows, Row{Cells: append([]string{strconv.Itoa(i + 1)}, cells...)})
	}
	return NewDataGrid(cols, gridRows)
}

// testGtx 构造离屏布局上下文：PxPerDp=1 让 dp 与 px 同值，断言可直接读常量。
func testGtx(ops *op.Ops, size image.Point) gio.Context {
	return gio.Context{
		Ops:         ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: gio.Exact(size),
	}
}

func layoutOnce(t *testing.T, grid *DataGrid, th *theme.Theme, size image.Point) {
	t.Helper()
	var ops op.Ops
	grid.Layout(testGtx(&ops, size), th)
}

func TestAutoColumnFitsContentAndCapsAtMaxWidth(t *testing.T) {
	th := theme.New()
	grid := newAutoFitGrid([]string{"name", "note"},
		[]string{"ab", strings.Repeat("wide", 120)},
	)
	layoutOnce(t, grid, th, image.Pt(900, 200))

	if got := grid.resolvedWidth(0); got != unit.Dp(40) {
		t.Fatalf("固定列被自适应逻辑改写: %v", got)
	}
	narrow, wide := grid.autoWidths[1], grid.autoWidths[2]
	if narrow >= wide {
		t.Fatalf("长内容列应更宽: 短=%v 长=%v", narrow, wide)
	}
	if narrow > theme.ColumnMaxWidth {
		t.Fatalf("短内容列不应超过上限: %v", narrow)
	}
	if wide != theme.ColumnMaxWidth {
		t.Fatalf("超长内容应停在上限 %v，实际 %v", theme.ColumnMaxWidth, wide)
	}
}

func TestAutoColumnHonoursPerColumnMaxWidth(t *testing.T) {
	th := theme.New()
	grid := NewDataGrid(
		[]Column{{Title: "brief", MaxWidth: unit.Dp(120)}, {Title: "roomy"}},
		[]Row{{Cells: []string{strings.Repeat("w", 200), strings.Repeat("w", 200)}}},
	)
	layoutOnce(t, grid, th, image.Pt(900, 200))
	if got := grid.autoWidths[0]; got != unit.Dp(120) {
		t.Fatalf("列级上限未生效: %v, want 120", got)
	}
	if got := grid.autoWidths[1]; got != theme.ColumnMaxWidth {
		t.Fatalf("未指定上限的列应取全局上限: %v, want %v", got, theme.ColumnMaxWidth)
	}
}

func TestAutoColumnFallsBackToMinWidth(t *testing.T) {
	th := theme.New()
	grid := NewDataGrid([]Column{{Title: "x"}}, []Row{{Cells: []string{""}}})
	layoutOnce(t, grid, th, image.Pt(400, 100))
	if got := grid.autoWidths[0]; got != theme.ColumnMinWidth {
		t.Fatalf("空内容列应落在下限 %v，实际 %v", theme.ColumnMinWidth, got)
	}
}

func TestAutoColumnWidensForLongHeader(t *testing.T) {
	th := theme.New()
	short := newAutoFitGrid([]string{"id"}, []string{"1"})
	long := newAutoFitGrid([]string{"visitor_first_entry_page_url"}, []string{"1"})
	layoutOnce(t, short, th, image.Pt(600, 200))
	layoutOnce(t, long, th, image.Pt(600, 200))
	if long.autoWidths[1] <= short.autoWidths[1] {
		t.Fatalf("表头更长的列应更宽: 短=%v 长=%v", short.autoWidths[1], long.autoWidths[1])
	}
}

// TestSortableAutoColumnReservesSortArrow 钉住「点表头排序后列名被挤成省略号」。
// 箭头在表头里是一个 Rigid，标题是 Flexed(1) 所以先被压：SQL 结果集里
// patient_type_id 排序后显示成 "patient_typ…"，就是列宽只按标题量、没给箭头留位子。
// 预留量与渲染共用 sortArrowAsc/Desc 两个串，闸门量的就是实际画出去的那一格。
func TestSortableAutoColumnReservesSortArrow(t *testing.T) {
	th := theme.New()
	const title = "patient_type_id"
	grid := NewDataGrid([]Column{{Title: title, Sortable: true}}, []Row{{Cells: []string{"01"}}})
	plain := NewDataGrid([]Column{{Title: title}}, []Row{{Cells: []string{"01"}}})
	size := image.Pt(600, 200)
	layoutOnce(t, grid, th, size)
	layoutOnce(t, plain, th, size)

	var ops op.Ops
	gtx := testGtx(&ops, size)
	titlePx := grid.measureTextPx(gtx, th, &ops, grid.Columns[0], title, true)
	arrowPx := grid.sortHeaderAllowancePx(gtx, th, &ops)
	if arrowPx <= 0 {
		t.Fatalf("箭头宽度测成 %d，shaper 不可用？", arrowPx)
	}
	// 排序那一帧标题实际能用上的宽度 = 列宽 − 左右内缩 − 箭头，必须放得下整个列名。
	if got := gtx.Dp(grid.autoWidths[0]) - 2*gtx.Dp(theme.Pad8) - arrowPx; got < titlePx {
		t.Fatalf("排序列表头放不下列名: 可用=%d 标题=%d 列宽=%d 箭头=%d",
			got, titlePx, gtx.Dp(grid.autoWidths[0]), arrowPx)
	}
	// 多出来的宽度恰好是一格箭头，不让每列都白胖一截。
	if got, want := gtx.Dp(grid.autoWidths[0])-gtx.Dp(plain.autoWidths[0]), arrowPx; got != want {
		t.Fatalf("可排序列只比不可排序列宽 %d px, want 箭头宽度 %d px", got, want)
	}
	// 点下去不能引起整表重排：位子早就留好了。
	before := grid.autoWidths[0]
	grid.SetSort(0, true)
	layoutOnce(t, grid, th, size)
	if grid.autoWidths[0] != before {
		t.Fatalf("排序后列宽跳变: %v -> %v", before, grid.autoWidths[0])
	}
}

func TestAutoColumnHeatWidthFollowsBar(t *testing.T) {
	th := theme.New()
	grid := NewDataGrid(
		[]Column{{Title: "duration(ms)", Heat: &DurationHeat}},
		[]Row{{Cells: []string{"18"}}},
	)
	layoutOnce(t, grid, th, image.Pt(400, 100))
	// 热力条列的宽度由条本身决定：至少容下 112dp 的条加左右内缩，且不越过上限。
	if min, got := theme.HeatBarWidth+2*theme.Pad8, grid.autoWidths[0]; got < min || got > theme.ColumnMaxWidth {
		t.Fatalf("热力条列宽应落在 [%v, %v]，实际 %v", min, theme.ColumnMaxWidth, got)
	}
}

// TestAutoWidthRecalculationTrigger 锁定"指纹"这条唯一的测量闸门：
// 只有影响列宽的输入变化时才允许重算，否则结果集逐帧刷新会重排整表文本。
func TestAutoWidthRecalculationTrigger(t *testing.T) {
	grid := newAutoFitGrid([]string{"note"}, []string{"one"})
	cases := []struct {
		name    string
		mutate  func()
		changes bool
	}{
		{"相同内容重复布局", func() {}, false},
		{"等长替换", func() { grid.Rows[0].Cells[1] = "two" }, true},
		{"行新增", func() { grid.Rows = append(grid.Rows, Row{Cells: []string{"2", "xx"}}) }, true},
		{"内容变长", func() { grid.Rows[0].Cells[1] = strings.Repeat("w", 60) }, true},
		{"列标题改名", func() { grid.Columns[1].Title = "changed" }, true},
		{"上限调整", func() { grid.Columns[1].MaxWidth = unit.Dp(150) }, true},
	}
	prevSig := grid.autoSignature()
	for _, tc := range cases {
		tc.mutate()
		sig := grid.autoSignature()
		if changed := sig != prevSig; changed != tc.changes {
			t.Fatalf("%s: 指纹变化判定为 %v，期望 %v", tc.name, changed, tc.changes)
		}
		prevSig = sig
	}
}

// TestAutoColumnRemeasuresEqualLengthContent 是等长替换盲区的闸门：同样 20 字节，
// 一列 "M" 比一列 "i" 宽好几倍，旧实现只把长度入指纹就会漏掉重测、列宽偏窄一档。
func TestAutoColumnRemeasuresEqualLengthContent(t *testing.T) {
	th := theme.New()
	grid := NewDataGrid([]Column{{Title: "v"}}, []Row{{Cells: []string{strings.Repeat("M", 20)}}})
	layoutOnce(t, grid, th, image.Pt(400, 100))
	wide := grid.autoWidths[0]
	grid.Rows[0].Cells[0] = strings.Repeat("i", 20)
	layoutOnce(t, grid, th, image.Pt(400, 100))
	narrow := grid.autoWidths[0]
	// 两端都得落在上下限之间，否则这个断言量的其实是夹取而不是重测。
	if narrow <= theme.ColumnMinWidth || wide >= theme.ColumnMaxWidth {
		t.Fatalf("样本宽度落点不合适: 宽=%v 窄=%v 区间=[%v,%v]", wide, narrow, theme.ColumnMinWidth, theme.ColumnMaxWidth)
	}
	if narrow >= wide {
		t.Fatalf("等长的窄内容没有触发重测: %v -> %v", wide, narrow)
	}
}

// TestMeasuredHeaderIsNarrowerThanCell 表头用 10sp 半粗、正文用 11.5sp，
// 同一串文本的宽度不可互换，否则测量会系统性偏窄或偏宽。
func TestMeasuredHeaderIsNarrowerThanCell(t *testing.T) {
	th := theme.New()
	grid := newAutoFitGrid([]string{"column_title"}, []string{"x"})
	var ops op.Ops
	gtx := testGtx(&ops, image.Pt(600, 200))
	text := "column_title"
	header := grid.measureTextPx(gtx, th, &ops, grid.Columns[1], text, true)
	cell := grid.measureTextPx(gtx, th, &ops, grid.Columns[1], text, false)
	if header <= 0 || cell <= 0 {
		t.Fatalf("文本测量返回零宽: header=%d cell=%d（shaper 不可用？）", header, cell)
	}
	if header >= cell {
		t.Fatalf("同一文本的表头宽度 %d 应小于正文宽度 %d", header, cell)
	}
}

func TestResolvedWidthPrecedence(t *testing.T) {
	grid := NewDataGrid([]Column{
		{Title: "fixed", Width: unit.Dp(70)},
		{Title: "flex", Flex: 1},
		{Title: "auto"},
	}, nil)
	grid.autoWidths = []unit.Dp{0, 0, 90}
	if got := grid.resolvedWidth(0); got != unit.Dp(70) {
		t.Fatalf("固定列应返回 Width，实际 %v", got)
	}
	if got := grid.resolvedWidth(1); got != 0 {
		t.Fatalf("弹性列宽度交给 Flex 分配，应返回 0，实际 %v", got)
	}
	if got := grid.resolvedWidth(2); got != unit.Dp(90) {
		t.Fatalf("自适应列应返回测量缓存，实际 %v", got)
	}
	grid.autoWidths = nil
	if got := grid.resolvedWidth(2); got != theme.ColumnMinWidth {
		t.Fatalf("未测量的自适应列应按下限保底，实际 %v", got)
	}
}

// TestAutoColumnContentWidthEnablesScroll 结果集比视口宽时必须把内容宽度撑到
// 列宽之和，横向滚动与拖动命中区才会跟着走；否则列会被挤进视口而看不清。
func TestAutoColumnContentWidthEnablesScroll(t *testing.T) {
	th := theme.New()
	grid := newAutoFitGrid([]string{"a", "b"},
		[]string{strings.Repeat("w", 200), strings.Repeat("w", 200)},
	)
	size := image.Pt(200, 200)
	layoutOnce(t, grid, th, size)

	var ops op.Ops
	gtx := testGtx(&ops, size)
	want := 0
	for i := range grid.Columns {
		want += gtx.Dp(grid.resolvedWidth(i))
	}
	if grid.contentW != want {
		t.Fatalf("内容宽度 = %d, want 列宽之和 %d", grid.contentW, want)
	}
	for i, w := range grid.columnPixelWidths(gtx) {
		if got, exp := w, gtx.Dp(grid.resolvedWidth(i)); got != exp {
			t.Fatalf("第 %d 列像素宽 = %d, want %d", i, got, exp)
		}
	}
}

// TestAutoColumnDragPinsWidth 覆盖用户诉求的最后一环：拖动表头边界即可改列宽，
// 且拖动起点取的是测量宽度（旧代码从固定值起算会让列在按下瞬间跳变），
// 拖动后该列转为固定宽度，不再被后续结果集重排。
func TestAutoColumnDragPinsWidth(t *testing.T) {
	h := newRouterHarness(t)
	grid := newAutoFitGrid([]string{"name", "note"},
		[]string{"ab", strings.Repeat("wide", 40)},
	)
	layout := func(gtx gio.Context) { grid.Layout(gtx, h.th) }
	h.frame(layout)

	// 序号列 40dp + name 列测量宽度，即第一条可拖动边界。
	start := grid.autoWidths[1]
	boundary := float32(40) + float32(start)
	h.dragHorizontal(boundary, boundary+100, float32(theme.HeaderRowHeight)/2, layout)

	manual := grid.Columns[1].Width
	if manual <= 0 {
		t.Fatalf("拖动后未写入固定列宽: %+v", grid.Columns[1])
	}
	if got, want := float32(manual), float32(start)+100; got < want-1 || got > want+1 {
		t.Fatalf("拖动后列宽 = %v, 期望约 %v（起点应为测量宽度 %v，而非固定的 140）", got, want, start)
	}
	if grid.Columns[1].Flex != 0 {
		t.Fatalf("拖动不应改动弹性标记: %v", grid.Columns[1].Flex)
	}

	// 边界必须跟着新列宽走，否则同一根线会被判给相邻列。
	var ops op.Ops
	gtx := testGtx(&ops, h.size)
	if col, ok := grid.boundaryAt(gtx, float32(40)+float32(manual)); !ok || col != 1 {
		t.Fatalf("新边界未跟随列宽: col=%d ok=%v", col, ok)
	}

	// 换一批更长的数据后，手动宽度保持不变。
	grid.Rows = []Row{{Cells: []string{"1", strings.Repeat("z", 300), "x"}}}
	h.frame(layout)
	if got := grid.resolvedWidth(1); got != manual {
		t.Fatalf("拖动后新结果集改写了手动列宽: %v != %v", got, manual)
	}
}

// TestAutoColumnSamplesOnlyHeadRows 结果集可达数万行，采样上限必须生效，
// 否则每次刷新都要为整表文本付一次排版代价。
func TestAutoColumnSamplesOnlyHeadRows(t *testing.T) {
	th := theme.New()
	long := strings.Repeat("w", 200)
	head := NewDataGrid([]Column{{Title: "v"}}, []Row{{Cells: []string{long}}})
	layoutOnce(t, head, th, image.Pt(400, 100))

	grid := NewDataGrid([]Column{{Title: "v"}}, nil)
	for i := 0; i < autoFitSampleRows; i++ {
		grid.Rows = append(grid.Rows, Row{Cells: []string{"narrow"}})
	}
	if got := grid.autoFitSample(); got != autoFitSampleRows {
		t.Fatalf("单列采样行数应为上限 %d，实际 %d", autoFitSampleRows, got)
	}
	// 采样之外的超长行不参与测量。
	grid.Rows = append(grid.Rows, Row{Cells: []string{long}})
	layoutOnce(t, grid, th, image.Pt(400, 100))
	if grid.autoWidths[0] >= head.autoWidths[0] {
		t.Fatalf("采样外的长行影响了列宽: %v >= %v", grid.autoWidths[0], head.autoWidths[0])
	}
}

// TestAutoFitSampleSharesBudgetAcrossColumns 上百列的结果集必须分摊排版预算，
// 且只有自适应列吃预算——固定/弹性列本来就不测量。
func TestAutoFitSampleSharesBudgetAcrossColumns(t *testing.T) {
	wide := make([]Column, 0, 100)
	for i := 0; i < 100; i++ {
		wide = append(wide, Column{Title: "c"})
	}
	grid := NewDataGrid(wide, make([]Row, 500))
	if got, want := grid.autoFitSample(), autoFitBudget/100; got != want {
		t.Fatalf("100 个自适应列的采样行数 = %d, want 预算分摊 %d", got, want)
	}
	if got, want := 100*grid.autoFitSample(), autoFitBudget; got > want {
		t.Fatalf("总排版次数 %d 超出预算 %d", got, want)
	}

	mixed := make([]Column, 0, 70)
	for i := 0; i < 60; i++ {
		mixed = append(mixed, Column{Title: "fix", Width: unit.Dp(60)})
	}
	mixed = append(mixed, Column{Title: "flex", Flex: 1})
	for i := 0; i < 10; i++ {
		mixed = append(mixed, Column{Title: "auto"})
	}
	if got := NewDataGrid(mixed, make([]Row, 500)).autoFitSample(); got != autoFitSampleRows {
		t.Fatalf("固定/弹性列被算进了预算分摊: %d", got)
	}
}

func TestFlexColumnsStillShareRemainingSpace(t *testing.T) {
	th := theme.New()
	grid := NewDataGrid(
		[]Column{{Title: "#", Width: unit.Dp(40)}, {Title: "A", Flex: 1}, {Title: "B", Flex: 3}},
		[]Row{{Cells: []string{"1", "a", "b"}}},
	)
	size := image.Pt(840, 200)
	layoutOnce(t, grid, th, size)
	if grid.contentW != 840 {
		t.Fatalf("弹性列内容宽度 = %d, want 视口 840", grid.contentW)
	}
	var ops op.Ops
	widths := grid.columnPixelWidths(testGtx(&ops, size))
	if widths[0] != 40 || widths[1] != 200 || widths[2] != 600 {
		t.Fatalf("弹性列宽度分配 = %v, want [40 200 600]", widths)
	}
}
