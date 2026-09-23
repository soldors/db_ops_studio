package components

import (
	"fmt"
	"strconv"
	"testing"

	"gioui.org/unit"
)

// filterFixture 是一张单列表：values 里每个字符串一行。
func filterFixture(values ...string) *DataGrid {
	rows := make([]Row, len(values))
	for i, v := range values {
		rows[i] = Row{Cells: []string{v}}
	}
	return NewDataGrid([]Column{{Title: "v", Width: unit.Dp(80), Filterable: true}}, rows)
}

// TestNormalizeQuery 覆盖查询侧的三步归一化：去空白、丢千分位逗号、只折 ASCII 大小写。
//
// 逗号那一笔是产品口径（§6.10 决策 ②b 选了 B）：屏幕上热力条画的是「1,240」而单元格
// 文本是「1240.0」，两侧逗号数量本来就不一致，照着显示出来的字敲进去却筛不中，
// 用户只会认为筛选是坏的。非 ASCII 一律不折叠是负对照：一旦查询侧折叠而数据侧不折叠，
// 这类字符无论怎么敲都筛不中，那种不对称比「不折叠」难查得多。
func TestNormalizeQuery(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
	}{
		{"  wallets  ", "wallets"},
		{"WAL LET", "wal let"},      // 只去首尾空白，中间的空格是内容
		{"1,240", "1240"},           // 千分位逗号整个丢掉
		{",,,", ""},                 // 只敲逗号等于没有条件
		{"ABC", "abc"},              // ASCII 大写折成小写
		{"ÄÖÜ", "ÄÖÜ"},              // 非 ASCII 一个字节都不动
		{"ü", "ü"},                  //
		{"ROBÔ", "robÔ"},            // 非 ASCII 段保持原字节，同一串里只有 ASCII 段被折叠
		{"1,2,3", "123"},            // 多个逗号全丢
		{"　fullwidth", "fullwidth"}, // 全角空格也算首尾空白（TrimSpace 走 unicode.IsSpace）
		{"OK\n", "ok"},              // 换行属于首尾空白
		{"1,240.5", "1240.5"},       //
		{" -3", "-3"},               //
		{"99.9%", "99.9%"},          //
		{"SPID 54", "spid 54"},      //
		{"ÉLYÉE", "ÉlyÉe"},          // 混合串里只有 ASCII 段被折叠——非 ASCII 两侧都不动，故永不出现「一侧折一侧没折」
		{" 1,240 ", "1240"},         // 先 trim 再丢逗号
		{"\t1,2\t", "12"},           // 制表符同样算首尾空白
	} {
		if got := normalizeQuery(tc.raw); got != tc.want {
			t.Fatalf("normalizeQuery(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

// TestMatchCellFold 是匹配器本体：子串、忽略大小写、跳过单元格里的千分位逗号。
//
// 每一行都排除一种「看着也对」的实现：
//   - 只跳 cell 侧逗号：查询侧已经归一化过，两侧都跳会把查询指针也推走；
//   - 大小写只折 ASCII：与 normalizeQuery 同一口径，两侧对称；
//   - 空查询命中一切：没有条件的行不该被摘掉（这条判错会让清空筛选后的表格空掉）。
func TestMatchCellFold(t *testing.T) {
	// 契约：query 必须是 normalizeQuery 过的。原样大写串进来就是不命中，
	// 而上面那行 "WALLETS" / "wal" 能过靠的是数据侧折叠——两侧不对称才是真坑，
	// 所以折叠只放在查询侧一次，比对时只折数据侧。
	if matchCellFold("wallets", "WAL") {
		t.Fatal("matchCellFold must not fold the query side itself")
	}
	for _, tc := range []struct {
		cell, query string
		want        bool
	}{
		{"wallets", "let", true},
		{"wallets", "WAL", true}, // 归一化后就是 "wal"
		{"wallets", "wal", true},
		{"WALLETS", "wal", true},  // 数据侧大写要吃掉
		{"wallets", "wal ", true}, // 首尾空白在归一化时就没了，不构成额外条件
		{"1240.0", "1240", true},
		{"1,240", "1240", true}, // 单元格带逗号
		{"1240", "1240", true},  // 单元格不带逗号（查询侧的逗号已被丢掉）
		{"1,240.0", "1240.0", true},
		{"1240.0", "12400", false}, // 跳逗号不能把小数点也跳掉
		{"9,999", "99", true},
		{"", "", true},
		{"anything", "", true}, // 空查询命中一切
		{"", "x", false},       //
		{"ABC", "abc", true},   //
		{"ü", "ü", true},       // 非 ASCII 逐字节相等才算命中
		{"Ü", "ü", false},      // 负对照：非 ASCII 两侧都不折叠，不对称才不会伪装成「偶尔能中」
		{"ROBÔ", "rob", true},  // 同一串里 ASCII 折、非 ASCII 不折
		{"SQL:BatchCompleted", "batch", true},
		{"SELECT TOP 1", "top 1", true},
		{"SELECT TOP 1", "top1", false}, // 中间空格是内容，不会被吃掉
	} {
		if got := matchCellFold(tc.cell, normalizeQuery(tc.query)); got != tc.want {
			t.Fatalf("matchCellFold(%q, normalizeQuery(%q)) = %t, want %t", tc.cell, tc.query, got, tc.want)
		}
	}
}

// TestSetFilterStateRoundTrip 钉住筛选状态机的口径：原文存取、空串即清除、
// 「收起面板 ≠ 清除条件」。
func TestSetFilterStateRoundTrip(t *testing.T) {
	grid := filterFixture("wallets", "orders", "sessions")

	if grid.FilterActive() || grid.FilterCount() != 0 || grid.VisibleRows() != 3 {
		t.Fatalf("fresh grid = active %t count %d visible %d, want false/0/3",
			grid.FilterActive(), grid.FilterCount(), grid.VisibleRows())
	}

	// 存的是原文：面板重开时输入框要回填用户敲过的那串字（含大小写与逗号）。
	grid.SetFilter(0, " WAL,lets ")
	if got := grid.FilterText(0); got != " WAL,lets " {
		t.Fatalf("FilterText = %q, want the raw text back", got)
	}
	if !grid.FilterActive() || grid.FilterCount() != 1 {
		t.Fatalf("after SetFilter active = %t count = %d, want true/1", grid.FilterActive(), grid.FilterCount())
	}
	if !grid.columnFiltered(0) || grid.columnFiltered(1) {
		t.Fatal("columnFiltered must be per column")
	}

	// 空白/只含逗号的输入等于没有条件：必须落到「清除」而不是「命中 0 行」。
	grid.SetFilter(0, " , ")
	if grid.FilterActive() {
		t.Fatal("a comma-only query must clear the filter, not match nothing")
	}
	grid.SetFilter(0, "wal")
	if got := grid.VisibleRows(); got != 3 {
		t.Fatalf("VisibleRows before the next refreshOrder = %d, want 3 (permutation rebuilt next frame)", got)
	}
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("VisibleRows after refreshOrder = %d, want 1", got)
	}

	// CloseFilter 只收起浮层，条件一律保留。
	grid.CloseFilter()
	if !grid.FilterActive() || grid.FilterText(0) != "wal" {
		t.Fatal("CloseFilter must keep the condition")
	}

	// ClearFilters 一次撤干净，撤完行数回到 len(Rows)。
	grid.SetFilter(0, "zzz")
	grid.ClearFilters()
	if grid.FilterActive() || grid.FilterCount() != 0 || grid.VisibleRows() != 3 {
		t.Fatalf("after ClearFilters active=%t count=%d visible=%d, want false/0/3",
			grid.FilterActive(), grid.FilterCount(), grid.VisibleRows())
	}
}

// TestSetFilterIgnoresBadColumn 越界列号必须原样丢掉：调用方（含测试夹具以外的四个模块）
// 在换列定义的瞬间可能拿到旧下标，这里若 panic 就是整个界面崩掉。
func TestSetFilterIgnoresBadColumn(t *testing.T) {
	grid := filterFixture("a", "b")
	for _, col := range []int{-1, 1, 99} {
		grid.SetFilter(col, "a")
	}
	if grid.FilterActive() {
		t.Fatal("out-of-range columns must not create a filter")
	}
	// 直接往 map 里塞一条越界条件，模拟「宿主换列没清」：collectFilters 要摘掉它，
	// 而不是让筛选永远卡在一个不存在的列上。
	grid.filters = map[int]string{7: "a", -1: "b", 0: " "}
	grid.dropOrder()
	if got := len(grid.collectFilters()); got != 0 {
		t.Fatalf("collectFilters kept %d entries, want 0 (stale and empty conditions dropped)", got)
	}
	if grid.FilterActive() {
		t.Fatal("collectFilters must prune the map, not just the flat copy")
	}
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 2 {
		t.Fatalf("VisibleRows with only stale conditions = %d, want 2 (identity)", got)
	}
}

// TestFilterPermutationMapsToData 验证筛选不改写 Rows，只产出置换：
// 视图行号经 dataIndex 落回调用方自己那份切片的下标。
func TestFilterPermutationMapsToData(t *testing.T) {
	values := []string{"a1", "b2", "a3", "c4", "a5"}
	grid := filterFixture(values...)
	grid.SetFilter(0, "a")
	grid.refreshOrder()

	if got := grid.VisibleRows(); got != 3 {
		t.Fatalf("VisibleRows = %d, want 3", got)
	}
	for view, want := range []int{0, 2, 4} {
		if got := grid.dataIndex(view); got != want {
			t.Fatalf("dataIndex(%d) = %d, want %d", view, got, want)
		}
	}
	if got := grid.dataIndex(3); got != -1 {
		t.Fatalf("dataIndex past the filtered view = %d, want -1", got)
	}
	// Rows 必须保持调用方给的原序：导出与按位置反查外部切片都依赖它。
	for i, v := range values {
		if got := grid.Rows[i].Cell(0); got != v {
			t.Fatalf("Rows[%d] = %q, want %q (filtering must not mutate Rows)", i, got, v)
		}
	}
}

// TestFilterStreamsNewRowsIn 对应跟踪表：筛选生效时新行仍然流得进来。
// 这就是「置换每帧重建、不做指纹门控」的理由——指纹省不掉整表扫描，
// 而按指纹缓存会把新行一直挡在视图外。
func TestFilterStreamsNewRowsIn(t *testing.T) {
	grid := filterFixture("ok", "deadlock", "ok")
	grid.SetFilter(0, "dead")
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("VisibleRows = %d, want 1", got)
	}
	grid.Rows = append(grid.Rows, Row{Cells: []string{"deadlock"}})
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 2 {
		t.Fatalf("VisibleRows after a matching row streamed in = %d, want 2", got)
	}
	grid.Rows = append(grid.Rows, Row{Cells: []string{"ok"}})
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 2 {
		t.Fatalf("VisibleRows after a non-matching row streamed in = %d, want 2", got)
	}
}

// TestFilterDropsRowStreamedOut 与上一条对称：撤掉一行后置换要变短，
// 否则视口会停在已经不存在的行上（layoutRow 的 ensure 越界）。
func TestFilterDropsRowStreamedOut(t *testing.T) {
	grid := filterFixture("a", "b", "a")
	grid.SetFilter(0, "a")
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 2 {
		t.Fatalf("VisibleRows = %d, want 2", got)
	}
	grid.Rows = grid.Rows[:2]
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("VisibleRows after trimming data = %d, want 1", got)
	}
	if got := grid.dataIndex(0); got != 0 {
		t.Fatalf("dataIndex(0) = %d, want 0", got)
	}
}

// TestFilterIsANDAcrossColumns 多列之间是「与」，与所有表格软件的列筛选一致。
func TestFilterIsANDAcrossColumns(t *testing.T) {
	grid := NewDataGrid([]Column{
		{Title: "db", Width: unit.Dp(80), Filterable: true},
		{Title: "spid", Width: unit.Dp(80), Filterable: true},
	}, []Row{
		{Cells: []string{"master", "54"}},
		{Cells: []string{"msdb", "54"}},
		{Cells: []string{"master", "60"}},
	})
	grid.SetFilter(0, "master")
	grid.SetFilter(1, "54")
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("two-column AND = %d rows, want 1", got)
	}
	if got := grid.Rows[grid.dataIndex(0)].Cell(1); got != "54" {
		t.Fatalf("surviving row spid = %q, want 54", got)
	}
	// 撤掉一列，另一列继续生效。
	grid.clearFilter(1)
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 2 {
		t.Fatalf("after clearing column 1 = %d rows, want 2", got)
	}
	if got := grid.FilterCount(); got != 1 {
		t.Fatalf("FilterCount = %d, want 1", got)
	}
}

// TestFilterComposesWithSort 筛完还要排：置换承载的是「先筛后排」的结果，
// 点表头排序与按列名导出都建立在它之上。
func TestFilterComposesWithSort(t *testing.T) {
	grid := filterFixture("10", "2", "a", "1", "b")
	grid.SetSort(0, true)
	grid.SetFilter(0, "")
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 5 {
		t.Fatalf("VisibleRows without filter = %d, want 5", got)
	}
	// 「1」「10」「2」留下（含字符 1/2 的都不匹配 a、b——这里用数字前缀更直观）
	grid.SetFilter(0, "1")
	grid.SetSort(0, false)
	grid.refreshOrder()
	want := []string{"10", "1"}
	got := make([]string, 0, len(want))
	for view := range want {
		got = append(got, grid.Rows[grid.dataIndex(view)].Cell(0))
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("descending order over the filtered view = %v, want %v", got, want)
	}
	// 撤掉筛选后必须回到整表排序置换，不能拿短置换当全表置换用。
	grid.ClearFilters()
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 5 {
		t.Fatalf("VisibleRows after ClearFilters = %d, want 5", got)
	}
	if first := grid.Rows[grid.dataIndex(0)].Cell(0); first != "b" {
		t.Fatalf("first view row after clearing = %q, want b (descending, text after numbers)", first)
	}
}

// TestFilterSummary 面板小标题那一句的三种形态：没有条件、只有一列、命中数为 0。
func TestFilterSummary(t *testing.T) {
	grid := filterFixture("wallets", "orders")
	grid.filterPanel.col = 0
	if got := grid.FilterSummary(); got != "v" {
		t.Fatalf("FilterSummary with no filter = %q, want %q", got, "v")
	}
	grid.SetFilter(0, "wal")
	grid.refreshOrder()
	if got := grid.FilterSummary(); got != "v · 命中 1 / 2 行" {
		t.Fatalf("FilterSummary = %q, want %q", got, "v · 命中 1 / 2 行")
	}
	grid.SetFilter(0, "zzz")
	grid.refreshOrder()
	if got := grid.FilterSummary(); got != "v · 命中 0 / 2 行" {
		t.Fatalf("zero-hit FilterSummary = %q, want %q", got, "v · 命中 0 / 2 行")
	}
	// 面板指向一个已经不存在的列时不能 panic（宿主换了列定义的那一刻）。
	grid.filterPanel.col = 42
	if got := grid.FilterSummary(); got != "" {
		t.Fatalf("FilterSummary on a missing column = %q, want empty", got)
	}
}

// TestFilterZeroHitRendersNoRows 命中 0 行是正常状态而不是错误状态：
// visibleCount 为 0，dataIndex 全部越界，Rows 一行都不少。
func TestFilterZeroHitRendersNoRows(t *testing.T) {
	grid := filterFixture("wallets", "orders")
	grid.SetFilter(0, "zzz")
	grid.refreshOrder()
	// 置换必须是「非 nil 的空切片」：nil 是恒等映射的哨兵，命中 0 行若留下 nil，
	// visibleCount 就读成 len(Rows)，界面于是画出「筛完一行没有，但整张表还在」。
	if grid.order == nil {
		t.Fatal("a zero-hit filter must install a non-nil empty permutation")
	}
	if got := grid.VisibleRows(); got != 0 {
		t.Fatalf("VisibleRows = %d, want 0", got)
	}
	if got := grid.dataIndex(0); got != -1 {
		t.Fatalf("dataIndex(0) = %d, want -1", got)
	}
	if len(grid.Rows) != 2 {
		t.Fatalf("Rows len = %d, want 2", len(grid.Rows))
	}
	// 「命中 0」之后改回能命中的条件，置换要重新长回来（不是一次性状态）。
	grid.SetFilter(0, "wal")
	grid.refreshOrder()
	if got := grid.VisibleRows(); got != 1 {
		t.Fatalf("VisibleRows after fixing the query = %d, want 1", got)
	}
}

// TestDataGridRowHelperSanity 保证上面所有断言真的在比行文本而不是比零值。
func TestDataGridRowHelperSanity(t *testing.T) {
	rows := numberRows(3)
	if got := rows[2].Cell(0); got != "3" {
		t.Fatalf("numberRows(3)[2] = %q, want 3", got)
	}
	if got := (Row{}).Cell(9); got != "" {
		t.Fatalf("Row.Cell out of range = %q, want empty", got)
	}
	if got := strconv.Itoa(0); got != "0" {
		t.Fatalf("strconv unusable: %q", got)
	}
}
