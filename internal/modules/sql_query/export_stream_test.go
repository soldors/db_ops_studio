package sql_query

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if err := writeResultXLSHTML(&rec, page); err != nil {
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
	if err := exportResultXLS(path, page); err != nil {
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
	if err := writeResultXLSHTML(failing, page); !errors.Is(err, boom) {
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
	if err := writeResultXLSHTML(&rec, page); err != nil {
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

	if err := exportResultXLSX(path, page); err != nil {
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
	if err := exportResultXLSX(path, page); err != nil {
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
	if err := exportResultXLSX(path2, page2); err != nil {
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
