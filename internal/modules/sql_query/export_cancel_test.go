package sql_query

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"db_ops_studio/internal/ui/components"
)

// 本文件是 §6.20.20（#7 最后一格：写出阶段可取消）的闸门。
//
// 分层照仓里那条纪律：G3/G4/G5 打真写出函数，G7/G8 才上界面，G6 打分类纯函数。
// 原先排在前面的 G1／G2 打的是 helper 本体，§6.22.5 ① 把那颗 helper 抽成共用包之后
// 跟着实现搬进 `internal/exportio/write_atomic_test.go`（闸门归实现的家）。
// G8 与 G3 是**配对**的——一条证"点了会掐 ctx"，一条证"掐了就不落盘"，
// 缺任一条另一条都恒绿（§6.20.12「cancel 与判据必须一起改」的同一条纪律）。

// exportCancelFixture 是 n 行两列的结果集，三条真写出函数都吃它。
func exportCancelFixture(n int) *QueryPage {
	page := &QueryPage{Grid: components.NewDataGrid(nil, nil)}
	page.Grid.Columns = []components.Column{{Title: "id"}, {Title: "name"}}
	rows := make([]components.Row, 0, n)
	for i := 0; i < n; i++ {
		rows = append(rows, components.Row{Cells: []string{strconv.Itoa(i + 1), "行"}})
	}
	page.Grid.Rows = rows
	return page
}

// listDir 列出目录里的文件名，供"什么都没留下／只剩一份"这类判据。
func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读目录 %s: %v", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// pumpUntil 落帧直到 cond 成立。导出跑在协程里，而完成回执只在 View.Layout 的
// drainExportResults 里被消费——不落帧就永远读不到结果（与 waitForExportText 同一条理由）。
func pumpUntil(h *resultPanelHarness, cond func() bool) bool {
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		h.frame()
		if cond() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// G3：掐了就不落盘——三格式各一档，用真写出函数。
//
// 三条判据缺一条都不算证到：交回的是 ctx 的错（而不是"写完但没改名"）、进度**停在**掐那一行
// （而不是继续写完再报错）、目标目录连临时件都没有（而不是留下一半）。
// XLSX 那一档另钉口径 ② 的可见变化：不再校验后缀（旧实现 f.SaveAs 会报
// unsupported workbook file format），与 CSV／XLS 同一口径。
func TestWriteOutStopsRightAfterCancel(t *testing.T) {
	type writerFn func(context.Context, string, *QueryPage, exportProgressFunc) error
	page := exportCancelFixture(5)
	run := func(t *testing.T, label string, write writerFn) {
		t.Helper()
		dir := t.TempDir()
		target := filepath.Join(dir, label)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		var seen []int
		progress := func(done int) {
			seen = append(seen, done)
			if done == 2 {
				cancel()
			}
		}
		err := write(ctx, target, page, progress)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("%s 取消后交回 err = %v，期望 context.Canceled", label, err)
		}
		if len(seen) != 2 || seen[0] != 1 || seen[1] != 2 {
			t.Fatalf("%s 进度落在 %v，期望停在 [1 2]：取消之后一行都不该再写出去", label, seen)
		}
		if left := listDir(t, dir); len(left) != 0 {
			t.Fatalf("%s 取消后目录里剩 %v，期望一个文件都没有（含临时件）", label, left)
		}
	}
	for _, tc := range []struct {
		label string
		write writerFn
	}{
		{"a.csv", exportResultCSV},
		{"b.xls", exportResultXLS},
		{"c.xlsx", exportResultXLSX},
	} {
		tc := tc
		t.Run(tc.label, func(t *testing.T) { run(t, tc.label, tc.write) })
	}

	// XLSX 子档：后缀不是 .xlsx 也照写，写出来的仍是 xlsx 容器（zip 的魔数是 PK）。
	dir := t.TempDir()
	odd := filepath.Join(dir, "操作员改的名字.dat")
	if err := exportResultXLSX(context.Background(), odd, exportCancelFixture(2), nil); err != nil {
		t.Fatalf("非 .xlsx 后缀写出失败: %v", err)
	}
	raw, err := os.ReadFile(odd)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 2 || !bytes.HasPrefix(raw, []byte("PK")) {
		t.Fatalf("写出的不是 xlsx 容器，前两字节 = %q", raw)
	}
}

// G9：取消排在**最后一次**回调之后（行全写完了、还没落盘）⇒ 三格式都不许把这一份顶到目标位。
//
// 这一条是变异当场抓出来的，不是先想到的：M2（删掉「行写完、Flush 之前」那道检查）第一版
// **全绿**——G3 的取消排在第 2 行，被循环里那道检查接住，永远走不到落盘前那一道，
// 于是那一道当时是**没有闸门覆盖**的代码。把取消改到 done==rows 那一格，循环检查此后
// 再生效的机会是零（后面没有下一轮了），只有落盘前那一道拦得住；三格式各跑一次，
// 顺带把 XLS 补齐成与 CSV／XLSX 同形（它当时压根没有这一道）。
//
// 判据与 G3 同三条，只是"停在第 2 行"换成"回调报满 rows"：进度不是取消判据，
// 行确实都写进了缓冲；拦得住的是**落不落盘**。
func TestCancelAfterLastRowStillBlocksLanding(t *testing.T) {
	type writerFn func(context.Context, string, *QueryPage, exportProgressFunc) error
	const rows = 4
	page := exportCancelFixture(rows)
	for _, tc := range []struct {
		label string
		write writerFn
	}{
		{"a.csv", exportResultCSV},
		{"b.xls", exportResultXLS},
		{"c.xlsx", exportResultXLSX},
	} {
		t.Run(tc.label, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, tc.label)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var seen []int
			progress := func(done int) {
				seen = append(seen, done)
				if done == rows {
					cancel()
				}
			}
			err := tc.write(ctx, target, page, progress)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("%s 行写完才取消，交回 err = %v，期望 context.Canceled（落盘前那道没拦住）", tc.label, err)
			}
			if len(seen) != rows {
				t.Fatalf("%s 回调 %d 次 %v，期望报满 %d 次：这一档掐的是落盘，不是写出", tc.label, len(seen), seen, rows)
			}
			if left := listDir(t, dir); len(left) != 0 {
				t.Fatalf("%s 行写完才取消，目录里剩 %v，期望一个文件都没有（含临时件）", tc.label, left)
			}
		})
	}
}

// G4：ctx 一进函数就是取消态 ⇒ 一次早退，排在临时件之前。
//
// 这一条要能证伪"早退没写在前面"那种改动，所以目标路径的**父目录故意不存在**：
// 少了那道早退就会先去 probe/CreateTemp，交回的是"找不到路径"而不是 context.Canceled。
// （只看"目录里没文件"证不到这一条——临时件建了又删，目录照样空。）
func TestWriteOutWithCancelledContextCreatesNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	defer cancel()
	base := t.TempDir()
	for _, tc := range []struct {
		label string
		write func(context.Context, string, *QueryPage, exportProgressFunc) error
	}{
		{"a.csv", exportResultCSV},
		{"b.xls", exportResultXLS},
		{"c.xlsx", exportResultXLSX},
	} {
		tc := tc
		t.Run(tc.label, func(t *testing.T) {
			target := filepath.Join(base, "没有这一层", tc.label)
			err := tc.write(ctx, target, exportCancelFixture(3), nil)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("%s 起手就是取消态时交回 err = %v，期望 context.Canceled（早退排在临时件之前）", tc.label, err)
			}
			if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("%s 起手就是取消态却落了文件: %v", tc.label, err)
			}
		})
	}
}

// G5：取消不许在 TMP 里留下 excelize 的溢出缓冲件。
//
// 这条原先只是**从库源码读来**的一句话：StreamWriter 的缓冲越过 StreamChunkSize(16MB)
// 会在 os.TempDir 落一个 excelize-* 文件，而清掉它的那一手是 File.Close——挂在
// `defer f.Close()` 上。这里把 TMP 挪进可数的目录、让行数越过那一档，并在回调里要求
// 中途**真的出现**过溢出件（正对照），收尾再要求目录空：撤掉 defer f.Close() 就红。
func TestExportXLSXCancelLeavesNoTempBufferFile(t *testing.T) {
	// 观察目录与目标目录都在 t.Setenv 之前建好：临时目录落在哪儿跟着 TMP 走。
	watch, err := os.MkdirTemp("", "export-xlsx-watch")
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.MkdirTemp("", "export-xlsx-out")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(watch)
		_ = os.RemoveAll(out)
	})
	t.Setenv("TMP", watch)
	t.Setenv("TMPDIR", watch)

	// 单元格按 excelize 的 TotalCellChars(32767) 截断，取一档刚好在它之下的中文格：
	// 一个汉字在 XML 里占 3 字节，26000 字 ≈ 78KB 一行，260 行越过 16MB 那一档。
	const rows = 260
	page := &QueryPage{Grid: components.NewDataGrid(nil, nil)}
	page.Grid.Columns = []components.Column{{Title: "note"}}
	cell := strings.Repeat("长", 26000)
	for i := 0; i < rows; i++ {
		page.Grid.Rows = append(page.Grid.Rows, components.Row{Cells: []string{cell}})
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sawSpill := false
	doneAt := 0
	progress := func(done int) {
		doneAt = done
		if sawSpill {
			cancel()
			return
		}
		// 越过后每一行都看一眼，直到真的出现溢出件为止。
		if names, err := os.ReadDir(watch); err == nil {
			for _, e := range names {
				if strings.HasPrefix(e.Name(), "excelize-") {
					sawSpill = true
				}
			}
		}
	}
	err = exportResultXLSX(ctx, filepath.Join(out, "big.xlsx"), page, progress)
	if !sawSpill {
		t.Fatalf("整轮都没在 %s 里出现 excelize-* 溢出件（写到第 %d 行，err=%v）：夹具不够大，这条闸门是空的", watch, doneAt, err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("取消后交回 err = %v，期望 context.Canceled（写到第 %d 行）", err, doneAt)
	}
	if left := listDir(t, watch); len(left) != 0 {
		t.Fatalf("取消后 TMP 里剩 %v，期望空（defer f.Close() 才是清它的那一手）", left)
	}
	if left := listDir(t, out); len(left) != 0 {
		t.Fatalf("取消后目标目录里剩 %v，期望空", left)
	}
}

// G6：口径 ③ 的分类——"已取消"与"已导出／导出失败"不许互相串。
//
// 五个格子各对应一种会被误报的现场：
//   - 「落盘之后才点取消」必须是**已导出**：屏幕上真有那一份，说成已取消是在骗操作员
//     （§6.20.16 取证 2「取消 ≠ 换地方写」那条纪律的另一半）。
//   - 「磁盘错、没点过取消」必须是**导出失败**：只看 err 不看 ctx 会把它报成已取消，
//     操作员以为是自己手滑。
//   - 「磁盘错、恰好也点了取消」按取消报：操作员那一下是原因的第一候选，两种文案
//     都不会让他以为文件已经好了。
func TestExportReceiptClassification(t *testing.T) {
	diskErr := errors.New("write /z: no space left on device")
	live, liveCancel := context.WithCancel(context.Background())
	defer liveCancel()
	stopped, stopCancel := context.WithCancel(context.Background())
	stopCancel()
	defer stopCancel()

	cases := []struct {
		name string
		ctx  context.Context
		err  error
		want bool
	}{
		{"写出中被掐", stopped, context.Canceled, true},
		{"落盘之后才点取消", stopped, nil, false},
		{"真失败：磁盘错，没点过取消", live, diskErr, false},
		{"真失败：磁盘错，恰好也点了取消", stopped, diskErr, true},
		{"顺利写完", live, nil, false},
	}
	for _, tc := range cases {
		tc := tc
		if got := exportWasInterrupted(tc.ctx, tc.err); got != tc.want {
			t.Fatalf("%s: exportWasInterrupted = %v，期望 %v", tc.name, got, tc.want)
		}
	}
}

// G7：取消入口只在写出阶段出现（口径 ①），且那一格是**换成**它、不是并排长出两颗。
//
// 负对照要防的是本仓记过的那条：控件不再排版时它最后一次悬停的电平会留着
// （result_panel_test.go 里 reveal 上面那段警告），拿它当"不在了"的证据是假证据。
// 所以"写出阶段扫不到导出"用的是一把**从没悬停过导出**的新夹具，正对照（同一扫描函数
// 找得到停止那颗）紧跟在后面。
func TestStopButtonAppearsOnlyWhileWriting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	h := newQueryHarness(t, 1)
	h.runQuery()

	if _, ok := h.reveal(h.v.CancelExport.Clicked()); ok {
		t.Fatal("空闲时扫到了「取消导出」：它只该在写出阶段出现")
	}

	h.v.exportRunning = true
	h.v.exportPicking.Store(true)
	defer func() {
		h.v.exportRunning = false
		h.v.exportPicking.Store(false)
	}()
	h.frame()
	if _, ok := h.reveal(h.v.CancelExport.Clicked()); ok {
		t.Fatal("保存框还开着就换成了「取消导出」：那一段的 Cancel 是操作系统窗口自己的（未闭合 ②）")
	}
	pickPt, ok := h.reveal(h.v.ExportResult.Clicked())
	if !ok {
		t.Fatal("保存框阶段扫不到「导出」那颗")
	}
	// 保存框阶段点「导出」：改动前是一句都不说，本批补成"还在等保存框"（取证 6）。
	h.clickAt(pickPt)
	if got := h.page.Status; got != "上一次导出还在等保存框" {
		t.Fatalf("保存框阶段点导出的页脚 = %q，期望「上一次导出还在等保存框」", got)
	}

	h.v.exportPicking.Store(false)
	h.frame()
	if _, ok := h.reveal(h.v.CancelExport.Clicked()); !ok {
		t.Fatal("写出阶段扫不到「取消导出」")
	}

	// 「导出」那颗此时必须不在——单独一把新夹具：上面那一步已经把它的悬停电平置过位。
	h2 := newQueryHarness(t, 1)
	h2.runQuery()
	h2.v.exportRunning = true
	h2.frame()
	if _, ok := h2.reveal(h2.v.ExportResult.Clicked()); ok {
		t.Fatal("写出阶段仍扫得到「导出」：那一格应整颗换成停止，不是并排长出两颗")
	}
	if _, ok := h2.reveal(h2.v.CancelExport.Clicked()); !ok {
		t.Fatal("上一条的正对照：写出阶段应扫得到「取消导出」")
	}
}

// G8：点下那颗停止真的掐了 ctx，回执按已取消，且状态位与把手都复位。
//
// 走的是 exportResult→协程→格式分派→写出→回执→drainExportResults **整条**生产路，
// 只把"真去写文件"换成一颗会等 ctx 的注入件（先例 ChooseSaveFile、schemaSearchLoadOverride）。
// 注入件等的是 ctx 而不是信号量：点了没掐就是永远回不来，页脚也就永远等不到那一句。
func TestStopClickCancelsInFlightExport(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	h := newQueryHarness(t, 1)
	h.runQuery()
	outDir := t.TempDir()
	chosen := filepath.Join(outDir, "在飞的这份.csv")
	h.v.ChooseSaveFile = func(string, string) (string, error) { return chosen, nil }

	var (
		gotFormat, gotPath string
		exportedCtx        context.Context
		entered            = make(chan struct{})
		release            = make(chan struct{})
		enterOnce          sync.Once
		releaseOnce        sync.Once
	)
	releaseAll := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseAll()
	h.v.exportWriteOverride = func(ctx context.Context, format, path string, page *QueryPage, progress exportProgressFunc) error {
		gotFormat, gotPath, exportedCtx = format, path, ctx
		enterOnce.Do(func() { close(entered) })
		select {
		case <-ctx.Done():
			// 真写出函数在这一位上交回的就是 ctx 的错，注入件照同一形状。
			return ctx.Err()
		case <-release:
			return nil
		}
	}
	defer func() { h.v.exportWriteOverride = nil }()

	pt, ok := h.reveal(h.v.ExportResult.Clicked())
	if !ok {
		t.Fatal("扫不到导出按钮命中点")
	}
	h.clickAt(pt)
	select {
	case <-entered:
	case <-time.After(8 * time.Second):
		t.Fatal("没进写出那一步：注入件没被调用，导出没走到生产分派")
	}
	if gotFormat != "CSV" || gotPath != chosen {
		t.Fatalf("写出那一步领到 (format=%q, path=%q)，期望 (CSV, %q)", gotFormat, gotPath, chosen)
	}
	if h.v.exportPicking.Load() {
		t.Fatal("已经在写了，页脚却还挂着「在等保存框」")
	}
	spt, ok := h.reveal(h.v.CancelExport.Clicked())
	if !ok {
		t.Fatal("写出阶段扫不到「取消导出」")
	}
	h.clickAt(spt)

	if !pumpUntil(h, func() bool {
		return !h.v.exportRunning && strings.HasPrefix(h.page.Status, "已取消导出")
	}) {
		releaseAll()
		t.Fatalf("点了停止没等到「已取消导出」：exportRunning=%v status=%q exportWritten=%d",
			h.v.exportRunning, h.page.Status, h.v.exportWritten.Load())
	}
	releaseAll()

	if exportedCtx == nil || exportedCtx.Err() == nil {
		t.Fatal("回执都落地了，那颗 ctx 却还没被掐：停止点的是空气")
	}
	if h.v.exportRunning {
		t.Fatal("取消后 exportRunning 没复位")
	}
	if h.v.exportCancel != nil {
		t.Fatal("取消后 exportCancel 没清：留着一只可以掐向空气的把手")
	}
	if strings.Contains(h.page.Status, "%") {
		t.Fatalf("收尾后页脚还挂着百分比: %q", h.page.Status)
	}
	if left := listDir(t, outDir); len(left) != 0 {
		t.Fatalf("中止后目标目录里剩 %v，期望空", left)
	}
}
