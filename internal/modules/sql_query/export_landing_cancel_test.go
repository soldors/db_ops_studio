package sql_query

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"db_ops_studio/internal/exportio"
)

// 本文件是 §6.20.21 的闸门：把导出的取消边界从"行写完、Flush 之前"推到**改名之前**。
//
// §6.20.20 留下的未闭合 ① 写的是"`Flush` 之后那一段（zip／Sync／改名）停不下来"。
// 闭完之后取消时机一共有四格，各由一条闸门钉住——这不是重复设防，而是 §6.20.20 那条
// M2 全绿的教训（同族检查排在不同格时，只有最先接住的那道有覆盖）的正用：把取消的**时机**
// 当参数一排，才知道每一道归谁管。
//
//	第 1 行 → G3（循环里那道）
//	最后一次回调 → G9（各格式 Flush 之前那道）
//	闭包顺利返回之后 → G11（helper 排在 Sync 之前那道，现在 exportio 家）
//	zip 段写到一半 → G10（sink 本体，现在 exportio 家）＋ G12（生产落盘那一步真经过它）
//
// §6.22.5 ① 把 helper 抽成共用包 `internal/exportio` 之后，G1／G2／G10／G11／G14 跟着实现
// 搬进那一家的 `write_atomic_test.go`（闸门归实现的家）；这一家留下的是**格式函数与界面**那几条
// （G3～G9）、"真 XLSX 的 zip 段确实经过那颗 sink"（G12）以及"三处接线文本没走偏"（G13）。
// 两个跟踪页各自的接线与"掐了不落盘"由 mssql_profiler／oracle_profiler 家钉（同批新增）。
//
// 三条都是进程内、不连库、不需要凭据。

// countingWriter 让闸门能在**写入笔数**这一格上掐取消：zip 段没有逐行接缝，要停在
// "写到一半"就只能按笔数走。它套在 sink **外面**，所以拦下后面那些笔的仍是生产那颗 sink。
type countingWriter struct {
	w      io.Writer
	after  int
	cancel func()
	calls  int
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	if err != nil {
		return n, err
	}
	c.calls++
	if c.calls == c.after {
		c.cancel()
	}
	return n, err
}

// G12：真 XLSX 的 zip 段写到一半掐 ⇒ **那一笔之后一笔都没再落下去**，而且一份都不落盘。
//
// 这一条证的不是 sink 会不会拦（exportio 家的 G10 证了），而是**生产的落盘那一步真的经过它**：
// 闭包调的是与生产同一颗 `writeWorkbookTo`，交给它的是 helper 给的真 sink，
// 计数器只插在中间负责"第 after 笔之后掐取消"（§6.20.21「两边同调」那条）。
//
// 两趟跑，缺任一趟这条判据都能恒绿：
//   - **A 趟（不掐）是正对照**：量出 zip 段总共落多少笔，并要求它**多于** after——
//     不然"掐在第 3 笔"可能压根就在末尾，B 趟的"之后再没落笔"就是白说的。
//     （这一趟就是 §6.20.20 那条 M2 全绿的反面用法：先证明那一格真的存在，再在它上面下判据。）
//   - **B 趟（掐在第 after 笔）**：`calls` 必须**停在** after（掐了之后一笔都没再落下去）、
//     交回的错按 `exportWasInterrupted` 分类成"被中止"、目标目录一个文件都没有。
//
// 为什么 A 趟不可省：只有 B 趟的话，"把 sink 里那道 ctx 检查删掉"这一颗变异照样全绿——
// 内容会整本写完、`writeWorkbookTo` 顺利返回、然后被 helper 的尾检查接住，三条判据一条都翻不了。
// 尾检查那一格归 exportio 家的 G11，这一条必须把"停在第几笔"当成自己的判据。
func TestXLSXLandingStageCancelStopsTheZipCopy(t *testing.T) {
	const after = 3

	// A 趟：不掐，量出 zip 段总共落几笔。
	//
	// 这一趟不是走过场——它当场把这一档的坐标改写过：20 行的工作簿总共只落 **2** 笔
	// （archive/zip 把 deflate 攒到末尾才冲出去，实测 300 行 3 笔、2000 行 7 笔、2 万行 52 笔），
	// 按"第 3 笔之后掐"来排的话那一格压根不存在，B 趟的三条判据会全绿地挂在空气上。
	// 所以夹具取 2000 行，并额外要求总笔数比掐点位**多出两笔**以上，留出演化余量。
	dirA := t.TempDir()
	totalA := xlsxLandingWrites(t, dirA, "book.xlsx")
	if totalA < after+2 {
		t.Fatalf("zip 段不掐只落 %d 笔，掐点位排在第 %d 笔之后没有「写到一半」可验——判据会恒绿", totalA, after)
	}
	if left := listDir(t, dirA); len(left) != 1 || left[0] != "book.xlsx" {
		t.Fatalf("A 趟（不掐）目录里剩 %v，期望只剩目标一份", left)
	}

	// B 趟：掐在第 after 笔。
	dirB := t.TempDir()
	target := filepath.Join(dirB, "book.xlsx")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	counter := &countingWriter{after: after, cancel: cancel}
	err := exportio.WriteAtomic(ctx, target, func(w *exportio.Sink) error {
		counter.w = w
		return writeWorkbookTo(newExportWorkbook(2000), counter)
	})
	if err == nil {
		t.Fatal("zip 段中途掐了 ctx，exportio.WriteAtomic 却报成功（sink 没拦住 zip）")
	}
	if !exportWasInterrupted(ctx, err) {
		t.Fatalf("交回的错分类成「真失败」（err=%v），期望分类成「被中止」", err)
	}
	if counter.calls > after {
		t.Fatalf("掐在第 %d 笔，之后仍有笔落下去（总笔数 = %d）——zip 段没被 sink 拦住", after, counter.calls)
	}
	if counter.calls < after {
		t.Fatalf("zip 段只落了 %d 笔就到头（掐点位 = %d），B 趟没跑到那一格", counter.calls, after)
	}
	if left := listDir(t, dirB); len(left) != 0 {
		t.Fatalf("zip 段取消后目录里剩 %v，期望空（目标与临时件都不许留）", left)
	}
}

// xlsxLandingWrites 把一本工作簿经生产那颗 helper 落一次盘（不掐），返回 sink 接到的笔数。
// A 趟用它量总数；B 趟自己内联跑，因为它要多断"停在第几笔"。
func xlsxLandingWrites(t *testing.T, dir, name string) int {
	t.Helper()
	f := newExportWorkbook(2000)
	defer f.Close()
	counter := &countingWriter{after: 1 << 30} // 大到掐不到，只当计数器用
	err := exportio.WriteAtomic(context.Background(), filepath.Join(dir, name), func(w *exportio.Sink) error {
		counter.w = w
		return writeWorkbookTo(f, counter)
	})
	if err != nil {
		t.Fatalf("不掐的那一趟写出失败: %v", err)
	}
	return counter.calls
}

// newExportWorkbook 造一本 rows 行的工作簿：够让 zip 段落多笔，又不至于像 G5 那样吃时间。
func newExportWorkbook(rows int) *excelize.File {
	f := excelize.NewFile()
	for r := 1; r <= rows; r++ {
		cell, err := excelize.CoordinatesToCellName(1, r)
		if err != nil {
			continue
		}
		if err := f.SetCellValue("Sheet1", cell, "行 "+cell); err != nil {
			continue
		}
	}
	return f
}

// G13：接线闸门——三家落盘那一步都必须交回**helper 给的那只 sink**，而不是自己开目标文件。
//
// 边界照仓里那两条先例（`TestTableChildrenDispatchIsWired`、
// `TestEveryPageClauseCallSiteProbesOneRowBeyond`）写死：这一条只钉**接线文本**，
// "掐了到底落不落盘"由 exportio 家的 G10／G11 与本家的 G12 负责。它补的是那几条都够不着的一格——它们都
// 在 helper／sink 层，没有一条会去调 `exportResultXLSX` 的真闭包，所以把 XLSX 落盘改成
// `f.SaveAs(path)`（就地写、绕过 sink）在**取消那三条判据**上是看不见的：界面上则是"取消照样出半份文件"。
//
// 这句口径是变异 M5 当场收窄的，不是想当然：实跑里 M5 除本条之外还红了 G3，但红的**只有**
// G3 那句「后缀不是 .xlsx 也照写」（`export_cancel_test.go:201: 非 .xlsx 后缀写出失败:
// unsupported workbook file format`），三个取消子档 a.csv／b.xls／c.xlsx **全 PASS**
// ——第 2 行的取消被循环里那道检查接住，永远走不到 SaveAs。所以"行为闸门看不见"要说准：
// 看见 SaveAs 回来的是后缀校验那一条既有断言，看不见的是取消那一格；那一格只有这条接线闸门
// 与 G12 说得上话。
func TestExportLandingGoesThroughTheSink(t *testing.T) {
	raw, err := os.ReadFile("view.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)

	// 三家都把 ctx 递给那颗共用的 helper：`exportio.WriteAtomic(ctx, path, func(w *exportio.Sink) error {`。
	if got := strings.Count(source, "exportio.WriteAtomic(ctx, path, func(w *exportio.Sink) error {"); got != 3 {
		t.Fatalf("三家经由 sink 落盘的接线数 = %d，期望 3（少一家就是那一家的取消又停不住）", got)
	}
	// XLSX 那一步交的是 helper 给的那只 w，不是它自己另开的手。
	if !strings.Contains(source, "writeWorkbookTo(f, w)") {
		t.Fatal(`XLSX 落盘那一步没把 sink 交给 writeWorkbookTo（源码里找不到 "writeWorkbookTo(f, w)")`)
	}
	// 旧的两种形状都不许回来：不带 ctx 的 helper、以及就地的 SaveAs。
	for _, gone := range []string{"exportio.WriteAtomic(path, ", ".SaveAs("} {
		if strings.Contains(source, gone) {
			t.Fatalf("view.go 里仍能找到 %q——那条路不经 sink，取消停不住", gone)
		}
	}
}
