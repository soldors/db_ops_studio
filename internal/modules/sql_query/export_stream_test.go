package sql_query

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"db_ops_studio/internal/ui/components"
)

// chunkRecorder 是「写了几次、每次多大、第 N 次要不要失败」的记录型落点。
//
// 用它而不是字节缓冲：这一批要证的是**写出时机**（流式）而不是字节内容，
// 字节内容另有字面量比。旧实现（strings.Builder + os.WriteFile）在这里只会有
// 一次 Write，所以"写次数"能把两种实现分开。
type chunkRecorder struct {
	chunks [][]byte
	failAt int   // 第 N 次 Write 返回错误（1 起数）；0 表示不失败
	err    error // failAt 命中时返回的错误
}

func (r *chunkRecorder) Write(p []byte) (int, error) {
	r.chunks = append(r.chunks, append([]byte(nil), p...))
	if r.failAt > 0 && len(r.chunks) == r.failAt {
		return 0, r.err
	}
	return len(p), nil
}

func (r *chunkRecorder) String() string {
	var b strings.Builder
	for _, c := range r.chunks {
		b.Write(c)
	}
	return b.String()
}

// xlsHTMLFixture 是三行的固定夹具（含注入尝试），期望字节在下面逐字写出。
func xlsHTMLFixture() *QueryPage {
	page := &QueryPage{Grid: components.NewDataGrid(nil, nil)}
	page.Grid.Columns = []components.Column{{Title: "a<b"}, {Title: "n"}}
	page.Grid.Rows = []components.Row{
		{Cells: []string{"safe", "1"}},
		{Cells: []string{"x</td></tr><tr><td>injected", "2"}},
		{Cells: []string{"a & b", "3"}},
	}
	return page
}

const xlsHTMLFixtureBytes = `<html><head><meta http-equiv="Content-Type" content="text/html; charset=utf-8"></head><body><table border="1">` +
	`<tr><th>a&lt;b</th><th>n</th></tr>` +
	`<tr><td>safe</td><td>1</td></tr>` +
	`<tr><td>x&lt;/td&gt;&lt;/tr&gt;&lt;tr&gt;&lt;td&gt;injected</td><td>2</td></tr>` +
	`<tr><td>a &amp; b</td><td>3</td></tr>` +
	`</table></body></html>`

// TestExportXLSHTMLStreamsRowsAndEscapes 一次钉三件事：写出时机（逐行）、
// 交付字节（与旧实现逐字节相同，含转义）、以及写错误能不能浮出来。
//
// 旧实现把整张表拼进 strings.Builder 再 os.WriteFile：导出期峰值等于文件大小，
// 而且**没有任何写失败能发生**（Builder 永不报错）。改成流式之后这两条都变了，
// 所以各要一条判据。
func TestExportXLSHTMLStreamsRowsAndEscapes(t *testing.T) {
	page := xlsHTMLFixture()

	var rec chunkRecorder
	if err := writeResultXLSHTML(context.Background(), &rec, page, nil); err != nil {
		t.Fatalf("writeResultXLSHTML: %v", err)
	}

	// ① 逐行写出：每行至少 <tr>、单元格若干、</tr> 三次写；整份一次写出的实现
	// 在这里只有 1 次。
	if len(rec.chunks) < 3*len(page.Grid.Rows) {
		t.Fatalf("写次数 = %d，期望 ≥ %d（每行至少三次）：内容是一次写出的，不是流式",
			len(rec.chunks), 3*len(page.Grid.Rows))
	}

	// ② 交付字节与旧实现逐字节相同。
	if got := rec.String(); got != xlsHTMLFixtureBytes {
		t.Fatalf("输出与旧实现不一致：\n got=%q\nwant=%q", got, xlsHTMLFixtureBytes)
	}

	// ③ 落盘那一层写的是同一份字节（防止文件层自己另有一份拼法）。
	path := filepath.Join(t.TempDir(), "out.xls")
	if err := exportResultXLS(context.Background(), path, page, nil); err != nil {
		t.Fatalf("exportResultXLS: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != xlsHTMLFixtureBytes {
		t.Fatalf("落盘内容与内存写出不一致：%q", raw)
	}

	// ④ 写错误必须浮出来（新属性：旧实现这一层永不可能失败）。
	boom := errors.New("boom")
	failing := &chunkRecorder{failAt: 3, err: boom}
	if err := writeResultXLSHTML(context.Background(), failing, page, nil); !errors.Is(err, boom) {
		t.Fatalf("第 3 次写失败时返回的 err = %v，期望 %v", err, boom)
	}
}

// TestExportXLSHTMLLargeGridWritesBoundedChunks 是大夹具下的同一件事：
// 单次写入不许随结果集大小长起来。
func TestExportXLSHTMLLargeGridWritesBoundedChunks(t *testing.T) {
	page := &QueryPage{Grid: components.NewDataGrid(nil, nil)}
	page.Grid.Columns = []components.Column{{Title: "id"}, {Title: "name"}, {Title: "note"}}
	rows := make([]components.Row, 5000)
	for i := range rows {
		rows[i] = components.Row{Cells: []string{
			"1000000000", "张三丰", "一条足够长的说明文本，用来把单行体积顶到两位数字节",
		}}
	}
	page.Grid.Rows = rows

	var rec chunkRecorder
	if err := writeResultXLSHTML(context.Background(), &rec, page, nil); err != nil {
		t.Fatalf("writeResultXLSHTML: %v", err)
	}
	if len(rec.chunks) < 3*len(rows) {
		t.Fatalf("写次数 = %d，期望 ≥ %d", len(rec.chunks), 3*len(rows))
	}
	maxChunk := 0
	for _, c := range rec.chunks {
		if len(c) > maxChunk {
			maxChunk = len(c)
		}
	}
	// 单个单元格最长的也就几十字节；一次写出整份会是 1MB 量级。
	if maxChunk > 4096 {
		t.Fatalf("单次写入 %d 字节：写出时机不是逐行，峰值会随结果集长起来", maxChunk)
	}
}

// TestExportXLSXRoundTripPreservesCells 把导出的 xlsx **读回来**逐格比。
//
// 这条路此前一条内容断言都没有（view_test.go 那两条只写了个假文件），所以
// 换成 StreamWriter 时"忘了 Flush""写成了别的格子""把数字样文本转成了数字"
// 都能悄悄过去。判据分三层：读回的值、截断口径、以及存储形式（内联字符串，
// 也就是这一批省内存的那一格）。
func TestExportXLSXRoundTripPreservesCells(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.xlsx")
	long := strings.Repeat("长", 40000)
	page := &QueryPage{Grid: components.NewDataGrid(nil, nil)}
	page.Grid.Columns = []components.Column{{Title: "ID"}, {Title: "名称"}, {Title: "备注"}}
	page.Grid.Rows = []components.Row{
		{Cells: []string{"007", "张三", " 前后空格 "}},
		{Cells: []string{"2", "李四", "x</td><script>"}},
		{Cells: []string{"3", "王五", long}},
	}

	if err := exportResultXLSX(context.Background(), path, page, nil); err != nil {
		t.Fatalf("exportResultXLSX: %v", err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("导出的 xlsx 读不开（Flush 漏了就是这种症状）: %v", err)
	}
	defer f.Close()
	rows, err := f.GetRows("Sheet1")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("读回 %d 行，期望 4（表头 + 3 行数据）", len(rows))
	}
	want := [][]string{
		{"ID", "名称", "备注"},
		{"007", "张三", " 前后空格 "},
		{"2", "李四", "x</td><script>"},
		{"3", "王五", long},
	}
	for r := range want {
		if len(rows[r]) != 3 {
			t.Fatalf("第 %d 行读回 %d 格，期望 3：%q", r+1, len(rows[r]), rows[r])
		}
		for c := range want[r] {
			got := rows[r][c]
			if r == 3 && c == 2 {
				// 超长单元格按 excelize 的 TotalCellChars（32767 rune）截断，
				// 新旧两条路的截断点是同一个函数，这里把口径钉住。
				if utf8.RuneCountInString(got) != 32767 {
					t.Fatalf("超长单元格截断后 %d rune，期望 32767", utf8.RuneCountInString(got))
				}
				continue
			}
			if got != want[r][c] {
				t.Fatalf("第 %d 行第 %d 格 = %q，期望 %q", r+1, c+1, got, want[r][c])
			}
		}
	}

	// 存储形式：内联字符串（t="inlineStr"）才是流式那一格；退回共享字符串表
	// 意味着内存又随整表长回去。同时钉住"数字样文本仍是文本"（007 不是 7）。
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var sheetXML string
	for _, zf := range zr.File {
		if zf.Name != "xl/worksheets/sheet1.xml" {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		sheetXML = string(b)
	}
	if sheetXML == "" {
		t.Fatal("xlsx 里找不到 xl/worksheets/sheet1.xml")
	}
	if !strings.Contains(sheetXML, `t="inlineStr"`) {
		t.Fatal("工作表里没有内联字符串：写回共享字符串表就失去了这批的内存收益")
	}
	if !strings.Contains(sheetXML, ">007<") || strings.Contains(sheetXML, "<v>7</v>") {
		t.Fatal("数字样文本被转成了数字（007 应当仍是文本）")
	}
}

// TestExportXLSXKeepsRowAlignment 钉两处边界：没有表头列时不凭空写第一行，
// 以及空行跳过之后后面的行仍落在自己的行号上（行号由每行自己的单元格引用决定）。
func TestExportXLSXKeepsRowAlignment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "no-header.xlsx")
	page := &QueryPage{Grid: components.NewDataGrid(nil, nil)}
	page.Grid.Rows = []components.Row{{Cells: []string{"a", "b"}}}
	if err := exportResultXLSX(context.Background(), path, page, nil); err != nil {
		t.Fatalf("exportResultXLSX: %v", err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := f.GetCellValue("Sheet1", "A1"); got != "" {
		t.Fatalf("没有列名时 A1 = %q，期望空", got)
	}
	if got, _ := f.GetCellValue("Sheet1", "A2"); got != "a" {
		t.Fatalf("没有列名时首行数据 A2 = %q，期望 a", got)
	}
	_ = f.Close()

	path2 := filepath.Join(t.TempDir(), "gap.xlsx")
	page2 := &QueryPage{Grid: components.NewDataGrid(nil, nil)}
	page2.Grid.Columns = []components.Column{{Title: "c1"}, {Title: "c2"}}
	page2.Grid.Rows = []components.Row{
		{Cells: nil}, // 空行：不占位，也不许让后面的行整体上移
		{Cells: []string{"a", "b"}},
	}
	if err := exportResultXLSX(context.Background(), path2, page2, nil); err != nil {
		t.Fatalf("exportResultXLSX: %v", err)
	}
	f2, err := excelize.OpenFile(path2)
	if err != nil {
		t.Fatal(err)
	}
	defer f2.Close()
	if got, _ := f2.GetCellValue("Sheet1", "A2"); got != "" {
		t.Fatalf("空行那一行 A2 = %q，期望空", got)
	}
	if got, _ := f2.GetCellValue("Sheet1", "A3"); got != "a" {
		t.Fatalf("空行之后首行数据 A3 = %q，期望 a", got)
	}
}

// ---------- #7 剩余：保存框与逐行进度 ----------

func TestExportDefaultNameAndSuffixRoundTrip(t *testing.T) {
	now := time.Unix(1770000000, 0)
	if got := exportDefaultName("XLSX", "", now); got != "query_1770000000.xlsx" {
		t.Fatalf("无后缀的预填名 = %q", got)
	}
	withSuffix := exportDefaultName("CSV", "_set2", now)
	if withSuffix != "query_1770000000_set2.csv" {
		t.Fatalf("带后缀的预填名 = %q", withSuffix)
	}
	// 兜底路径要能从预填名里把 set 后缀取回来（否则「保存框起不来」时同一秒两次导出会撞名）。
	if got := suffixOfName(withSuffix); got != "_set2" {
		t.Fatalf("suffixOfName(%q) = %q，期望 _set2", withSuffix, got)
	}
	if got := suffixOfName(exportDefaultName("CSV", "", now)); got != "" {
		t.Fatalf("无后缀时 suffixOfName = %q，期望空", got)
	}
}

func TestExportProgressText(t *testing.T) {
	cases := []struct {
		done, total int
		want        string
	}{
		{0, 0, "正在导出…"},
		{0, 3, "正在导出… 0%（0/3 行）"},
		{1, 3, "正在导出… 33%（1/3 行）"},
		// 口径 ④：行写完之后不再挂 100%——zip＋改名那一段停不下来，挂着百分比看着像卡死。
		{3, 3, "正在写入磁盘…"},
		{9, 3, "正在写入磁盘…"}, // 越界的读数按写完算，不画 300%
		{-1, 3, "正在导出… 0%（0/3 行）"},
	}
	for _, tc := range cases {
		if got := exportProgressText(tc.done, tc.total); got != tc.want {
			t.Fatalf("exportProgressText(%d,%d) = %q，期望 %q", tc.done, tc.total, got, tc.want)
		}
	}
}

// TestExportWritersReportEveryRow：三种格式都要逐行回调（进度条才不是摆设）。
func TestExportWritersReportEveryRow(t *testing.T) {
	page := &QueryPage{Grid: components.NewDataGrid(nil, nil)}
	page.Grid.Columns = []components.Column{{Title: "id"}, {Title: "name"}}
	page.Grid.Rows = []components.Row{
		{Cells: []string{"1", "a"}},
		{Cells: []string{"2", "b"}},
		{Cells: []string{"3", "c"}},
	}
	dir := t.TempDir()
	run := func(label string, fn func(context.Context, string, exportProgressFunc) error) []int {
		var seen []int
		if err := fn(context.Background(), filepath.Join(dir, label), func(done int) { seen = append(seen, done) }); err != nil {
			t.Fatalf("%s 导出失败: %v", label, err)
		}
		return seen
	}
	for _, tc := range []struct {
		label string
		fn    func(context.Context, string, exportProgressFunc) error
	}{
		{"a.csv", func(ctx context.Context, p string, progress exportProgressFunc) error {
			return exportResultCSV(ctx, p, page, progress)
		}},
		{"b.xls", func(ctx context.Context, p string, progress exportProgressFunc) error {
			return exportResultXLS(ctx, p, page, progress)
		}},
		{"c.xlsx", func(ctx context.Context, p string, progress exportProgressFunc) error {
			return exportResultXLSX(ctx, p, page, progress)
		}},
	} {
		seen := run(tc.label, tc.fn)
		if len(seen) != len(page.Grid.Rows) {
			t.Fatalf("%s 回调 %d 次，期望 %d 次（每行一次）", tc.label, len(seen), len(page.Grid.Rows))
		}
		for i, done := range seen {
			if done != i+1 {
				t.Fatalf("%s 第 %d 次回调报 %d，期望 %d", tc.label, i+1, done, i+1)
			}
		}
	}
}

// TestExportUsesSaveDialogTargetAndRemembersDir：保存框选中哪儿就写哪儿，并把目录记下来。
func TestExportUsesSaveDialogTargetAndRemembersDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	h := newQueryHarness(t, 1)
	h.runQuery()
	if len(h.page.Grid.Rows) == 0 {
		t.Fatal("夹具没有结果行，这条闸门会假绿")
	}
	chosen := filepath.Join(t.TempDir(), "选中的名字.csv")
	h.v.ChooseSaveFile = func(defaultDir, defaultName string) (string, error) {
		if !strings.HasPrefix(defaultName, "query_") || !strings.HasSuffix(defaultName, ".csv") {
			t.Errorf("预填名 = %q，期望 query_*.csv 形状", defaultName)
		}
		return chosen, nil
	}
	pt, ok := h.reveal(h.v.ExportResult.Clicked())
	if !ok {
		t.Fatal("扫不到导出按钮命中点")
	}
	got := waitForExportStatus(t, h, pt)
	if got != chosen {
		t.Fatalf("页脚报的路径 = %q，期望保存框选中的 %q", got, chosen)
	}
	if _, err := os.Stat(chosen); err != nil {
		t.Fatalf("保存框给的路径上没有文件: %v", err)
	}
	if last := h.v.lastExportDir(); last != filepath.Dir(chosen) {
		t.Fatalf("记住的导出目录 = %q，期望 %q", last, filepath.Dir(chosen))
	}
	// 兜底目录（~/Downloads）不该同时落一份：那等于绕开用户的选择。
	matches, _ := filepath.Glob(filepath.Join(home, "Downloads", "query_*.csv"))
	if len(matches) != 0 {
		t.Fatalf("保存框之外还写了 %v", matches)
	}
}

// TestExportCancelledWritesNothing：取消就是取消——不偷偷写到默认目录，exportRunning 要复位。
func TestExportCancelledWritesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	h := newQueryHarness(t, 1)
	h.runQuery()
	h.v.ChooseSaveFile = func(string, string) (string, error) { return "", nil }
	pt, ok := h.reveal(h.v.ExportResult.Clicked())
	if !ok {
		t.Fatal("扫不到导出按钮命中点")
	}
	if got := waitForExportText(t, h, pt, "已取消导出"); got != "" {
		t.Fatalf("取消后的状态尾巴 = %q，期望空", got)
	}
	if matches, _ := filepath.Glob(filepath.Join(home, "Downloads", "query_*")); len(matches) != 0 {
		t.Fatalf("取消却落了文件: %v", matches)
	}
	// 取消之后还能再导：exportRunning 没被卡住。
	if h.v.exportRunning {
		t.Fatal("取消后 exportRunning 没复位")
	}
}

// TestExportFallsBackWhenPickerUnavailable：选择器起不来（非 Windows 桩/辅助进程失败）⇒
// 退回老行为写到 ~/Downloads，而不是把一次导出变成一句报错。
func TestExportFallsBackWhenPickerUnavailable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	h := newQueryHarness(t, 1)
	h.runQuery()
	h.v.ChooseSaveFile = func(string, string) (string, error) { return "", errors.New("stub: 没有原生选择器") }
	pt, ok := h.reveal(h.v.ExportResult.Clicked())
	if !ok {
		t.Fatal("扫不到导出按钮命中点")
	}
	got := waitForExportStatus(t, h, pt)
	if !strings.Contains(got, "Downloads") {
		t.Fatalf("兜底路径 = %q，期望落在 Downloads 下", got)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatalf("兜底路径上没有文件: %v", err)
	}
}

// TestExportProgressLineFollowsWrittenRows：导出进行中页脚那一行要跟着原子读数走——
// 保存框还在前台时说"请选择保存位置…"，开始写之后逐行进百分比。
//
// 这一格只能注入读数来测：协程写多少行不归测试摆布（等真的写完，状态已经翻成完成回执了），
// 所以注入的是**输入**（三个原子量 + exporting/picking 两个旗标），被验的是 View.Layout
// 里那段刷新读法本身。断言打在 page.Status 上，和操作员看到的是同一个字段。
func TestExportProgressLineFollowsWrittenRows(t *testing.T) {
	h := newQueryHarness(t, 1)
	h.runQuery()
	page := h.page
	h.v.exportRunning = true
	h.v.exportTarget = page
	h.v.exportTotal.Store(4)
	defer func() {
		h.v.exportRunning = false
		h.v.exportTarget = nil
		h.v.exportPicking.Store(false)
	}()

	h.v.exportWritten.Store(2)
	h.frame()
	if got := page.Status; got != "正在导出… 50%（2/4 行）" {
		t.Fatalf("写到一半的页脚 = %q，期望 50%%（2/4 行）", got)
	}
	h.v.exportWritten.Store(4)
	h.frame()
	// 写完的那一档不再挂 100%（口径 ④）：页脚要说的是"还在落盘"，不是"最后一行"。
	if got := page.Status; got != "正在写入磁盘…" {
		t.Fatalf("写完的页脚 = %q，期望「正在写入磁盘…」", got)
	}
	// 保存框还在前台：百分比让位给"请选择保存位置…"，别让 0% 看着像卡住。
	h.v.exportPicking.Store(true)
	h.frame()
	if got := page.Status; got != "请选择保存位置…" {
		t.Fatalf("保存框开着时的页脚 = %q", got)
	}
}
