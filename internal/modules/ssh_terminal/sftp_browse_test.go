package ssh_terminal

import (
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/ui/theme"
)

// 这一批闸门覆盖 SFTP 浏览的模型层（排序 / 过滤 / 多选 / 面包屑 / 传输读数），
// 以及四个必须跨帧注入事件的交互：底部操作栏的位置、上传行留在列表上方、
// Ctrl 加选、点列头换排序。

// testWinW / testWinH 是夹具窗口尺寸。Metric 用 PxPerDp=1，因此 1dp==1px，
// 下面的扫描坐标可以直接当作 dp 读。
const (
	testWinW = 1180
	testWinH = 760
)

// parentEntry 是列表首行「..」。
func parentEntry(dir string) sftpEntryUI {
	return sftpEntryUI{entry: FileEntry{Name: "..", IsDir: true}, path: parentOf(dir)}
}

func sftpRow(name, path string, size int64, mod time.Time, isDir bool) sftpEntryUI {
	return sftpEntryUI{entry: FileEntry{Name: name, Size: size, ModTime: mod, IsDir: isDir}, path: path}
}

// sftpTestRows 是三行可控数据：两个文件一个目录，其中一个文件是前年的。
func sftpTestRows() []sftpEntryUI {
	base := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	return []sftpEntryUI{
		sftpRow("app.log", "/home/demo/app.log", 100, base.AddDate(0, 0, 5), false),
		sftpRow("media", "/home/demo/media", 0, base.AddDate(0, 0, 9), true),
		sftpRow("readme.md", "/home/demo/readme.md", 5000, base.AddDate(-2, 0, -30), false),
	}
}

func sftpTestEntries() []FileEntry {
	rows := sftpTestRows()
	out := make([]FileEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.entry)
	}
	return out
}

func TestSortSFTPEntriesByColumn(t *testing.T) {
	cases := []struct {
		name string
		key  sftpSortKey
		asc  bool
		want []string
	}{
		// 目录恒在前：按大小倒排时若让 size=0 的目录混进文件堆里，
		// 「先进目录再找文件」这条动线就断了。
		{name: "name asc", key: sftpSortName, asc: true, want: []string{"media", "app.log", "readme.md"}},
		{name: "name desc", key: sftpSortName, asc: false, want: []string{"media", "readme.md", "app.log"}},
		{name: "size asc", key: sftpSortSize, asc: true, want: []string{"media", "app.log", "readme.md"}},
		{name: "size desc", key: sftpSortSize, asc: false, want: []string{"media", "readme.md", "app.log"}},
		// 日期：readme.md 是前年的。按「月-日」串比会把它排进今年的日期里。
		{name: "date asc", key: sftpSortDate, asc: true, want: []string{"media", "readme.md", "app.log"}},
		{name: "date desc", key: sftpSortDate, asc: false, want: []string{"media", "app.log", "readme.md"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ents := sftpTestEntries()
			sortSFTPEntries(ents, tc.key, tc.asc)
			for i, want := range tc.want {
				if ents[i].Name != want {
					t.Fatalf("sort(asc=%t) 第 %d 行=%q, want %q（全序=%v）", tc.asc, i, ents[i].Name, want, entryNames(ents))
				}
			}
		})
	}
}

func entryNames(ents []FileEntry) []string {
	out := make([]string, 0, len(ents))
	for _, e := range ents {
		out = append(out, e.Name)
	}
	return out
}

func TestRebuildSFTPViewFiltersAndPrunesSelection(t *testing.T) {
	v := NewView()
	v.sftpDir = "/home/demo"
	v.sftpEntries = sftpTestRows()
	v.sftpSelected["/home/demo/app.log"] = true
	v.sftpAnchor = 1
	v.rebuildSFTPView()

	if got := len(v.sftpView); got != 4 {
		t.Fatalf("无过滤时行数=%d, want 4（含 .. 行）", got)
	}
	if v.sftpView[0].entry.Name != ".." {
		t.Fatal("首行不再是 ..：过滤后无法回到上级目录")
	}

	v.applySFTPFilter(".md")
	if got := len(v.sftpView); got != 2 {
		t.Fatalf("过滤 .md 后行数=%d, want 2（.. + readme.md）", got)
	}
	// 被过滤掉的行必须同时离开选择集：批量删除不能碰到用户看不见的行。
	if len(v.sftpSelected) != 0 {
		t.Fatalf("看不见的选中项未被剔除：%v", v.sftpSelected)
	}
	if v.sftpAnchor != -1 {
		t.Fatalf("锚点越界未复位：%d", v.sftpAnchor)
	}

	v.applySFTPFilter("LOG")
	if got := len(v.sftpView); got != 2 {
		t.Fatalf("大写过滤串应等价=%d, want 2（.. + app.log）", got)
	}
	if got := selectedPaths(v); len(got) != 0 {
		t.Fatalf("过滤后残留选中项=%v", got)
	}

	v.applySFTPFilter("")
	if got := len(v.sftpView); got != 4 {
		t.Fatalf("清空过滤后行数=%d, want 4", got)
	}
}

func TestSelectSFTPRowModifiers(t *testing.T) {
	v := NewView()
	v.sftpDir = "/home/demo"
	v.sftpEntries = sftpTestRows()
	v.rebuildSFTPView()

	v.selectSFTPRow(1, false, false)
	if got := selectedPaths(v); len(got) != 1 || got[0] != "/home/demo/app.log" {
		t.Fatalf("普通点击选中=%v", got)
	}

	v.selectSFTPRow(3, true, false)
	if got := len(v.sftpSelected); got != 2 {
		t.Fatalf("Ctrl 加选后=%d 项, want 2", got)
	}
	v.selectSFTPRow(3, true, false)
	if got := len(v.sftpSelected); got != 1 {
		t.Fatalf("Ctrl 再点应取消=%d 项, want 1", got)
	}

	// 锚点仍在第 1 行，Shift 应当连选 1..3。
	v.selectSFTPRow(1, false, false)
	v.selectSFTPRow(3, false, true)
	if got := len(v.sftpSelected); got != 3 {
		t.Fatalf("Shift 连选=%d 项, want 3 (%v)", got, selectedPaths(v))
	}

	// 反向连选：锚点在下、点击在上，覆盖同一段。
	v.clearSFTPSelection()
	v.selectSFTPRow(3, false, false)
	v.selectSFTPRow(2, false, true)
	if got := len(v.sftpSelected); got != 2 {
		t.Fatalf("反向 Shift 连选=%d 项, want 2", got)
	}

	// 点 .. 行清空选择：它不是一个可选中的条目，删掉上级目录更是事故。
	v.selectSFTPRow(0, false, false)
	if got := len(v.sftpSelected); got != 0 {
		t.Fatalf("点击 .. 后仍留有 %d 项选中", got)
	}
	if v.sftpAnchor != -1 {
		t.Fatalf("点击 .. 后锚点未复位：%d", v.sftpAnchor)
	}
}

func selectedPaths(v *View) []string {
	out := make([]string, 0, len(v.sftpSelected))
	for _, ui := range v.sftpView {
		if v.sftpSelected[ui.path] {
			out = append(out, ui.path)
		}
	}
	return out
}

func TestToggleSelectAllSkipsParentRow(t *testing.T) {
	v := NewView()
	v.sftpDir = "/home/demo"
	v.sftpEntries = sftpTestRows()
	v.rebuildSFTPView()

	v.toggleSelectAll()
	if got := len(v.sftpSelected); got != 3 {
		t.Fatalf("全选=%d 项, want 3", got)
	}
	if v.sftpSelected[v.sftpView[0].path] {
		t.Fatal("全选把 .. 行也选了：删除会打到上级目录")
	}
	v.toggleSelectAll()
	if got := len(v.sftpSelected); got != 0 {
		t.Fatalf("第二次点全选应清空=%d", got)
	}
}

func TestSFTPSelectionSummaryWording(t *testing.T) {
	rows := sftpTestRows()
	if got := sftpSelectionSummary(nil); !strings.Contains(got, "Ctrl") {
		t.Fatalf("空选提示=%q, want 说明多选手势", got)
	}
	if got := sftpSelectionSummary(rows[:1]); got != "已选中: app.log" {
		t.Fatalf("单项摘要=%q", got)
	}
	got := sftpSelectionSummary(rows)
	if !strings.Contains(got, "已选中 3 项") {
		t.Fatalf("多项摘要=%q, want 含项数", got)
	}
	// 合计只算文件字节：目录的 Size 是目录项表块大小，算进去会让人以为它有数据。
	if !strings.Contains(got, humanSize(5100)) {
		t.Fatalf("多项摘要=%q, want 合计 %s", got, humanSize(5100))
	}
}

func TestApplySFTPSortFlipsDirection(t *testing.T) {
	v := NewView()
	v.sftpDir = "/home/demo"
	v.sftpEntries = sftpTestRows()
	v.rebuildSFTPView()
	v.sftpList.Position.First = 3

	v.applySFTPSort(sftpSortSize)
	if v.sftpSort != sftpSortSize || !v.sftpSortAsc {
		t.Fatalf("首次点「大小」应为升序，得到 key=%d asc=%t", v.sftpSort, v.sftpSortAsc)
	}
	if v.sftpList.Position.First != 0 {
		t.Fatal("换排序后滚动位置未归零：用户会看不到排完的第一行")
	}
	// 目录恒在前，第 1 行永远是 media：比对要看整列顺序，
	// 只盯第 1 行会把「文件段翻了」误判成「没翻」。
	before := strings.Join(viewNames(v.sftpView), ",")
	v.applySFTPSort(sftpSortSize)
	if v.sftpSortAsc {
		t.Fatalf("同列再点应翻转为降序，asc=%t", v.sftpSortAsc)
	}
	if got := strings.Join(viewNames(v.sftpView), ","); got == before {
		t.Fatalf("翻转后可见行仍是 %q：排序只改了状态，没重排可见行", got)
	} else if want := "..,media,readme.md,app.log"; got != want {
		t.Fatalf("大小降序后的可见行=%q, want %q", got, want)
	}
	v.applySFTPSort(sftpSortDate)
	if v.sftpSort != sftpSortDate || !v.sftpSortAsc {
		t.Fatal("点另一列应从升序重新开始")
	}
}

func TestRemotePathSegments(t *testing.T) {
	cases := []struct {
		dir    string
		labels []string
		paths  []string
	}{
		{dir: "/home/demo/logs", labels: []string{"/", "home", "demo", "logs"},
			paths: []string{"/", "/home", "/home/demo", "/home/demo/logs"}},
		{dir: "/", labels: []string{"/"}, paths: []string{"/"}},
		{dir: "/home/", labels: []string{"/", "home"}, paths: []string{"/", "/home"}},
		{dir: "data", labels: []string{"data"}, paths: []string{"data"}},
	}
	for _, tc := range cases {
		got := remotePathSegments(tc.dir)
		if len(got) != len(tc.labels) {
			t.Fatalf("remotePathSegments(%q)=%v, want %v", tc.dir, crumbLabels(got), tc.labels)
		}
		for i := range got {
			if got[i].label != tc.labels[i] {
				t.Fatalf("remotePathSegments(%q)[%d].label=%q, want %q", tc.dir, i, got[i].label, tc.labels[i])
			}
			if got[i].path != tc.paths[i] {
				t.Fatalf("remotePathSegments(%q)[%d].path=%q, want %q", tc.dir, i, got[i].path, tc.paths[i])
			}
		}
	}
}

func crumbLabels(crumbs []sftpCrumb) []string {
	out := make([]string, 0, len(crumbs))
	for _, c := range crumbs {
		out = append(out, c.label)
	}
	return out
}

func TestFitTrailingCrumbs(t *testing.T) {
	// 全部放得下：一段都不藏。
	if got := fitTrailingCrumbs([]int{40, 40, 40}, 200, 6, 16); got != 0 {
		t.Fatalf("够用时的起始段=%d, want 0", got)
	}
	// 只放得下最后两段（40+6+40+16=102 ≤ 108 < 154）。
	if got := fitTrailingCrumbs([]int{40, 40, 40}, 108, 6, 16); got != 1 {
		t.Fatalf("紧张时的起始段=%d, want 1", got)
	}
	// 连一段都放不下时也只留最后一段：藏掉当前目录就没有意义了。
	if got := fitTrailingCrumbs([]int{40, 40, 40}, 20, 6, 16); got != 2 {
		t.Fatalf("极窄时的起始段=%d, want 2", got)
	}
	if got := fitTrailingCrumbs(nil, 100, 6, 16); got != 0 {
		t.Fatalf("空路径=%d, want 0", got)
	}
	// 额度刚好够全部段落时不该白藏一段（16+40+6+40+6+40 = 148）。
	if got := fitTrailingCrumbs([]int{40, 40, 40}, 148, 6, 16); got != 0 {
		t.Fatalf("恰好够用时的起始段=%d, want 0", got)
	}
}

func TestFormatEntryTime(t *testing.T) {
	now := time.Date(2026, 9, 22, 10, 30, 0, 0, time.UTC)
	if got := formatEntryTime(time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC), now); got != "01-02 03:04" {
		t.Fatalf("当年日期=%q, want 01-02 03:04", got)
	}
	if got := formatEntryTime(time.Date(2024, 12, 31, 23, 59, 0, 0, time.UTC), now); got != "2024-12-31" {
		t.Fatalf("跨年日期=%q, want 2024-12-31", got)
	}
	if got := formatEntryTime(time.Time{}, now); got != "" {
		t.Fatalf("零值时间=%q, want 空", got)
	}
}

func TestSFTPTransferReadings(t *testing.T) {
	now := time.Date(2026, 9, 22, 10, 30, 0, 0, time.UTC)
	// 刚起步：既没有速度也没有剩余时间，写出 0 B/s 会让人以为链路断了。
	if got := sftpTransferRate(0, 1000, now, now); got != "" {
		t.Fatalf("done=0 时速率=%q, want 空", got)
	}
	if got := sftpTransferRate(100, 1000, now.Add(-200*time.Millisecond), now); got != "" {
		t.Fatalf("起步 200ms 时速率=%q, want 空", got)
	}
	rate := sftpTransferRate(5<<20, 10<<20, now.Add(-5*time.Second), now)
	if !strings.Contains(rate, "/s") || !strings.Contains(rate, "剩") {
		t.Fatalf("速率=%q, want 含单位与剩余时间", rate)
	}
	// 传完的一刻不再报剩余时间。
	if got := sftpTransferRate(10<<20, 10<<20, now.Add(-5*time.Second), now); strings.Contains(got, "剩") {
		t.Fatalf("完成时速率=%q, want 不含剩余时间", got)
	}

	tr := sftpTransfer{
		kind: xferDownload, name: "app.log", total: 10 << 20, done: 5 << 20,
		active: true, startedAt: now.Add(-5 * time.Second), index: 2, count: 5,
	}
	line := sftpTransferText(tr, now)
	for _, want := range []string{"下载中", "2/5", "app.log"} {
		if !strings.Contains(line, want) {
			t.Fatalf("传输条文案=%q, want 含 %q", line, want)
		}
	}
	tr.kind = xferUpload
	tr.active = false
	tr.err = "permission denied"
	if line := sftpTransferText(tr, now); !strings.Contains(line, "上传失败") {
		t.Fatalf("失败文案=%q, want 标明上传失败", line)
	}
	// 单项队列不该出现「1/1」这种噪声。
	tr.index, tr.count = 1, 1
	if line := sftpTransferText(tr, now); strings.Contains(line, "1/1") {
		t.Fatalf("单项文案=%q, want 不显示 1/1", line)
	}

	// 进度比例夹在 0~1：换项那一帧的回调可能报出比 total 大的 done，进度条会画到框外。
	if r := sftpTransferRatio(sftpTransfer{total: 10, done: 30}); r != 1 {
		t.Fatalf("超量进度比例=%v, want 1", r)
	}
	if r := sftpTransferRatio(sftpTransfer{total: 0, done: 5}); r != 0 {
		t.Fatalf("total=0 比例=%v, want 0", r)
	}
	if r := sftpTransferRatio(sftpTransfer{total: 100, done: 25}); r != 0.25 {
		t.Fatalf("比例=%v, want 0.25", r)
	}
}

// TestDrainXferTicksTracksQueueItem 批量传输条在换项时的三件事：进度与计时起点
// 一起归零、序号跟上、上一次被取消的传输迟到时不能改当前传输的状态。
// 少了最后一条，取消后仍在收尾的旧 goroutine 会把新传输的进度条拽回去。
func TestDrainXferTicksTracksQueueItem(t *testing.T) {
	v := &View{xferCh: make(chan xferTickMsg, 4)}
	base := time.Date(2026, 9, 22, 10, 0, 0, 0, time.UTC)
	v.nowFn = func() time.Time { return base.Add(30 * time.Second) }
	v.transfer = sftpTransfer{
		id: 3, kind: xferDownload, active: true, name: "app.log",
		index: 1, count: 2, done: 40, total: 100, startedAt: base,
	}

	v.xferCh <- xferTickMsg{id: 2, done: 999, total: 999}
	v.xferCh <- xferTickMsg{id: 3, name: "media", total: 500, index: 2, count: 2}
	v.drainXferTicks()

	if v.transfer.name != "media" || v.transfer.index != 2 {
		t.Fatalf("换项后传输条=%q 第 %d 项", v.transfer.name, v.transfer.index)
	}
	if v.transfer.done != 0 || v.transfer.total != 500 {
		t.Fatalf("换项后进度=%d/%d, want 0/500", v.transfer.done, v.transfer.total)
	}
	if !v.transfer.startedAt.Equal(base.Add(30 * time.Second)) {
		t.Fatalf("换项后计时起点=%v, want 本帧时间", v.transfer.startedAt)
	}
	if !v.transfer.active {
		t.Fatal("旧传输的消息把当前传输判成了结束")
	}

	v.xferQueueMu.Lock()
	v.xferCh <- xferTickMsg{id: 3, final: true, err: "permission denied"}
	v.xferQueueMu.Unlock()
	v.drainXferTicks()
	if v.transfer.active {
		t.Fatal("收尾消息没有结束传输")
	}
	if !strings.Contains(v.transientMsg, "第 2/2 项失败") {
		t.Fatalf("批量失败提示=%q, want 指出是第几项", v.transientMsg)
	}
}

// TestSFTPDeleteConfirmWording 删除确认要说清「删的是什么」。目录连内容一起删是
// 这次刻意对齐 WinSCP / FileZilla 的行为，与旧版「文件夹必须为空」正好相反，
// 措辞没跟上就会让人以为删不掉。
func TestSFTPDeleteConfirmWording(t *testing.T) {
	rows := sftpTestRows() // app.log 文件 / media 目录 / readme.md 文件
	if got := sftpDeleteConfirmMessage(nil); !strings.Contains(got, "没有选中") {
		t.Fatalf("空选删除文案=%q", got)
	}
	if got := sftpDeleteConfirmMessage(rows[:1]); got != "确定删除文件“app.log”吗？" {
		t.Fatalf("单文件删除文案=%q", got)
	}
	if got := sftpDeleteConfirmMessage(rows[1:2]); !strings.Contains(got, "全部内容") {
		t.Fatalf("目录删除文案=%q, want 说明会连同内容一起删", got)
	}
	got := sftpDeleteConfirmMessage(rows)
	if !strings.Contains(got, "3 个项目") || !strings.Contains(got, "1 个文件夹") {
		t.Fatalf("批量删除文案=%q, want 项数与其中目录数", got)
	}
}

// TestSFTPDeleteDialogCarriesWholeSelection 确认弹窗必须带走整个选择集：
// 只塞一项的话，批量删除会静默漏掉其余的行。
func TestSFTPDeleteDialogCarriesWholeSelection(t *testing.T) {
	v := NewView()
	v.sftpClient = &SFTPEngine{}
	v.sftpDir = "/home/demo"
	v.sftpEntries = sftpTestRows()
	v.rebuildSFTPView()
	v.selectSFTPRow(1, false, false)
	v.selectSFTPRow(2, true, false)

	v.openSFTPActionDialog(sftpActionDelete)
	if !v.sftpActionModal.Visible {
		t.Fatal("删除确认弹窗未打开")
	}
	if got := len(v.sftpActionTargets); got != 2 {
		t.Fatalf("弹窗带了 %d 项, want 2", got)
	}
}

func TestRemoteUploadTargetAvoidsExistingRemoteName(t *testing.T) {
	taken := map[string]bool{"/home/demo/app.log": true, "/home/demo/app (1).log": true}
	exists := func(p string) bool { return taken[p] }

	got, renamed := remoteUploadTarget("/home/demo", "app.log", exists)
	if !renamed {
		t.Fatal("同名远端文件未被避让：上传会静默覆盖对方内容")
	}
	if want := "/home/demo/app (2).log"; got != want {
		t.Fatalf("避让后的目标=%q, want %q", got, want)
	}
	if got, renamed := remoteUploadTarget("/home/demo", "new.txt", exists); renamed || got != "/home/demo/new.txt" {
		t.Fatalf("无冲突时目标=%q renamed=%t", got, renamed)
	}
}

// ---------- 跨帧点击交互 ----------

// sftpHarness 是「面板打开 + 列表已就位」的可点击环境。
type sftpHarness struct {
	v     *View
	r     *input.Router
	frame func()
	// now 是注入事件的单调时间戳。gio 的 gesture.Click 用 e.Time 判断双击
	// （doubleClickDuration=500ms），不带时间戳的合成事件全部落在同一时刻，
	// 第二次起点就被永远算成双击——所以每次探测都必须跳过这个窗口。
	now time.Duration
}

// sftpClickGap 比 gesture.Click 的双击窗口多 1ms，保证相邻两次探测互不相干。
const sftpClickGap = 501 * time.Millisecond

func newSFTPHarness(t *testing.T) *sftpHarness {
	t.Helper()
	// 本地目录/文件选择器会弹真窗口，测试里一律换成空实现：扫描命中点时
	// 一旦碰到「选择目录」那颗按钮，进程就会停在 Win32 对话框里。
	noop := func() (string, error) { return "", errors.New("测试内不弹选择器") }
	v, r, frame := newSFTPFrame(t)
	v.chooseFile = noop
	v.chooseFolder = noop
	v.sftpOpen = true
	v.sftpClient = &SFTPEngine{}
	v.sftpDir = "/home/demo"
	v.sftpHomeDir = "/home/demo"
	v.sftpEntries = sftpTestRows()
	v.rebuildSFTPView()
	frame()
	return &sftpHarness{v: v, r: r, frame: frame}
}

// newSFTPFrame 与 newTestView 的区别只有 Metric：这里 PxPerDp=1，dp 与像素一比一，
// 抽屉才有真实的 320dp 宽度。用零值 Metric 时所有 dp 尺寸都会塌成 0 像素，
// 命中区宽为 0，扫描永远扫不到行。
func newSFTPFrame(t *testing.T) (*View, *input.Router, func()) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	// 扫描会点到顶部那颗「展开大视图」，它落一条 SSH 诊断日志，日志句柄就在本夹具
	// 的临时目录里被打开且不再关闭 —— Windows 上 t.TempDir() 的收尾删除会因此失败。
	// 这个句柄本就是留给测试关的。
	t.Cleanup(diagnostics.CloseSSHLogger)
	v := NewView()

	var r input.Router
	th := theme.New()
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(testWinW, testWinH))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}
	return v, &r, frame
}

// click 注入一次独立的单击：按下与松开之间隔着一次重绘，时间戳跳过双击窗口。
// 把 Press+Release 塞进同一帧的夹具测不出「按下那一帧界面自己撤掉了命中区」这类缺陷。
func (h *sftpHarness) click(x, y int, mods key.Modifiers) {
	h.step(x, y, mods, sftpClickGap)
}

// dblClick 在双击窗口内连点同一位置两次。
func (h *sftpHarness) dblClick(x, y int) {
	h.step(x, y, 0, sftpClickGap)
	h.step(x, y, 0, 10*time.Millisecond)
}

func (h *sftpHarness) step(x, y int, mods key.Modifiers, dt time.Duration) {
	h.now += dt
	pt := f32.Pt(float32(x), float32(y))
	h.r.Queue(pointer.Event{
		Kind: pointer.Press, Position: pt, Source: pointer.Mouse,
		Buttons: pointer.ButtonPrimary, Modifiers: mods, Time: h.now,
	})
	h.frame()
	h.r.Queue(pointer.Event{
		Kind: pointer.Release, Position: pt, Source: pointer.Mouse,
		Modifiers: mods, Time: h.now,
	})
	h.frame()
}

// scan 自上而下、自左而右扫一片区域，返回第一个让 mark 成立的坐标。
// 可点坐标一律由扫描得到：把几何写进断言，布局一改就会假绿或假红。
// reset 在每次探测前把界面拨回已知的干净状态。
func (h *sftpHarness) scan(x0, x1, y0, y1, step int, reset func(), mark func() bool) (image.Point, bool) {
	for y := y0; y <= y1; y += step {
		for x := x0; x <= x1; x += step {
			if reset != nil {
				reset()
				h.frame()
			}
			h.click(x, y, 0)
			if mark() {
				return image.Pt(x, y), true
			}
		}
	}
	return image.Point{}, false
}

// resetChrome 抹掉探测留下的副作用。扫描区域覆盖了面包屑与顶部按钮，点到就会
// 发起一次异步列目录：后台那条结果落地后会把夹具行清掉，所以每探测一次都把列表
// 状态按回去，并丢掉通道里等着被消费的陈旧结果（不然它会在下一帧撤走刚恢复的行）。
func (h *sftpHarness) resetChrome() {
	h.v.sftpDir = "/home/demo"
	h.v.sftpErr = ""
	h.v.sftpLoading = false
	h.v.sftpEntries = sftpTestRows()
	h.v.clearSFTPSelection()
	h.v.rebuildSFTPView()
	// 顶部工具栏里那颗「SFTP 面板」开关也在扫描范围内：点一下就整个收掉，
	// 后面每一格都扫不到东西。探测前把面板状态按回夹具设定。
	h.v.sftpOpen = true
	h.v.sftpMax = false
	select {
	case <-h.v.listCh:
	default:
	}
	h.v.sftpActionModal.Hide()
	h.v.sftpActionKind = sftpActionNone
	h.v.sftpActionBusy = false
	h.v.localPickerOpen = false
	h.v.transfer = sftpTransfer{}
}

// 抽屉在窗口右侧，宽 sftpDrawerW dp（夹具 PxPerDp=1，故等于像素）。
// 扫描一律用这整个横向范围：行命中区铺满抽屉，而底部动作栏的按钮贴在右缘，
// 用「扫到的行的 x」当边界会把按钮扫掉。
const (
	drawerX0 = testWinW - sftpDrawerW
	drawerX1 = testWinW - 4
)

// TestSFTPActionBarSitsBelowList 是用户那条要求的闸门：选中后的动作行必须在列表
// 下方。做法是先扫出列表行的上下边界，再验证「能打开动作弹窗」的命中点落在列表
// 下沿之下，并且列表之上没有任何一处能打开它（负对照）。
func TestSFTPActionBarSitsBelowList(t *testing.T) {
	h := newSFTPHarness(t)
	rows := h.rowHits()
	top, bottom := rowsBand(rows)
	if bottom == 0 {
		t.Fatal("面板里扫不到可选中的文件行：列表没有渲染出来")
	}

	withSelection := func() {
		h.resetChrome()
		h.v.sftpSelected = map[string]bool{"/home/demo/app.log": true}
	}
	modalUp := func() bool { return h.v.sftpActionModal.Visible }

	below, ok := h.scan(drawerX0, drawerX1, bottom+1, testWinH-2, 6, withSelection, modalUp)
	if !ok {
		t.Fatalf("列表下方（y>%d）扫不到任何动作按钮：动作栏没有挪到底部", bottom)
	}
	if above, ok := h.scan(drawerX0, drawerX1, 2, top-1, 6, withSelection, modalUp); ok {
		t.Fatalf("列表上方 y=%d 处仍能打开动作弹窗：动作栏没挪干净", above.Y)
	}
	t.Logf("列表行占 y=%d..%d，动作栏命中于 (%d,%d)", top, bottom, below.X, below.Y)
}

// TestSFTPCtrlClickAddsToSelection 验证修饰键多选真的走通了事件链路：
// Gio 的 Windows 驱动在按下/松开时一并上报 Modifiers，所以这套多选不需要键盘焦点，
// 不会跟终端抢按键。
func TestSFTPCtrlClickAddsToSelection(t *testing.T) {
	h := newSFTPHarness(t)
	rows := h.rowHits()
	first, second, ok := twoRows(rows)
	if !ok {
		t.Fatalf("只扫到 %d 行，凑不出两次不同的选中", len(rows))
	}

	h.resetChrome()
	h.frame()
	h.click(first.X, first.Y, 0)
	if got := selectedPaths(h.v); len(got) != 1 || got[0] != first.path {
		t.Fatalf("普通单击选中=%v, want [%s]", got, first.path)
	}
	h.click(second.X, second.Y, key.ModCtrl)
	if got := len(h.v.sftpSelected); got != 2 {
		t.Fatalf("Ctrl 加选后=%d 项, want 2（%v）", got, selectedPaths(h.v))
	}
	// 再来一次 Ctrl 点同一行应当把它从选择集里摘掉。
	h.click(second.X, second.Y, key.ModCtrl)
	if got := selectedPaths(h.v); len(got) != 1 || got[0] != first.path {
		t.Fatalf("Ctrl 再点应取消该行, 得到=%v", got)
	}
	// 不带修饰键的点击重新变成单选：批量操作不会误伤上一批选择。
	h.click(second.X, second.Y, 0)
	if got := selectedPaths(h.v); len(got) != 1 || got[0] != second.path {
		t.Fatalf("普通点击应改为单选, 得到=%v", got)
	}
}

// TestSFTPDoubleClickOpensFolder 双击目录行才进入目录，单击只选中。
// 时间戳落在双击窗口内才会被 gesture.Click 连起来，这也是夹具里 click 每次跳过
// 500ms 的原因。
func TestSFTPDoubleClickOpensFolder(t *testing.T) {
	h := newSFTPHarness(t)
	rows := h.rowHits()
	dir, ok := rows["/home/demo/media"]
	if !ok {
		t.Fatalf("没扫到目录行：%v", rows)
	}
	h.resetChrome()
	h.frame()
	seq := h.v.listSeq
	h.click(dir.X, dir.Y, 0)
	if h.v.listSeq != seq {
		t.Fatal("单击目录就发起了列目录：手滑一下就会把人带进别的目录")
	}
	h.dblClick(dir.X, dir.Y)
	if h.v.listSeq == seq {
		t.Fatal("双击目录没有进入该目录")
	}
}

// TestSFTPHeaderClickResorts 点列头要就地换排序，不发网络请求。
// 判据用 sftpSortAsc 翻转：整个面板里只有列头会改这个字段。
func TestSFTPHeaderClickResorts(t *testing.T) {
	h := newSFTPHarness(t)
	rows := h.rowHits()
	_, bottom := rowsBand(rows)

	reset := func() {
		h.resetChrome()
		h.v.sftpSort = sftpSortName
		h.v.sftpSortAsc = true
		h.v.rebuildSFTPView()
	}
	head, ok := h.scan(drawerX0, drawerX1, 2, bottom-1, 6, reset, func() bool {
		return !h.v.sftpSortAsc
	})
	if !ok {
		t.Fatal("列表上方扫不到可点击的列头：表头没有渲染或没有命中区")
	}

	// 扫描过程中已经点过一次列头，先复位到已知状态再取「点之前」的顺序；
	// 在扫描收尾的状态上取快照，比对的是翻转后的顺序，永远看不出排序有没有落到列表上。
	reset()
	h.frame()
	before := strings.Join(viewNames(h.v.sftpView), ",")
	seq := h.v.listSeq

	h.click(head.X, head.Y, 0)
	if h.v.sftpSortAsc {
		t.Fatal("点列头后方向未翻转")
	}
	if h.v.listSeq != seq {
		t.Fatal("点列头发起了一次列目录请求：排序是本地的，不该打网络")
	}
	// 目录恒在前，所以「名称降序」只把文件段倒过来。
	if got := strings.Join(viewNames(h.v.sftpView), ","); got == before {
		t.Fatalf("点 (%d,%d) 翻转了排序状态却没换可见行顺序：排序只改了字段，没重排列表", head.X, head.Y)
	} else if want := "..,media,readme.md,app.log"; got != want {
		t.Fatalf("名称降序后的可见行=%q, want %q", got, want)
	}
}

// TestSFTPLocalPathStaysAboveList 上传那一行（本地路径 + 选择文件 / 选择目录 + 上传）
// 留在列表上方，只有作用于选中行的动作栏挪到底部。扫描区间刻意取「列表上沿之上」：
// 这一行要是被挪回底部，区间里就再也扫不到能聚焦编辑器的坐标，闸门随即变红——
// 区间本身就是一条反向断言，不必再补一次全窗口扫描。
// 判据用焦点而不是「点开了什么」：面板里只有这一格是文本编辑器。
func TestSFTPLocalPathStaysAboveList(t *testing.T) {
	h := newSFTPHarness(t)
	h.v.localPath.Editor.SetText("")
	top, bottom := rowsBand(h.rowHits())
	if bottom == 0 {
		t.Fatal("面板里扫不到可选中的文件行：列表没有渲染出来")
	}
	for y := 2; y < top; y += 4 {
		for x := drawerX0; x <= drawerX1; x += 6 {
			h.resetChrome()
			h.frame()
			h.click(x, y, 0)
			if !h.r.Source().Focused(&h.v.localPath.Editor) {
				continue
			}
			h.r.Queue(key.EditEvent{Text: "x"})
			h.frame()
			if got := h.v.localPath.Editor.Text(); got != "x" {
				t.Fatalf("本地路径输入框拿到焦点却没吃到文本，内容=%q（命中于 %d,%d）", got, x, y)
			}
			t.Logf("列表行占 y=%d..%d，本地路径输入框命中于 (%d,%d)", top, bottom, x, y)
			return
		}
	}
	t.Fatalf("列表上方（y<%d）扫不到本地路径输入框：上传行又被挪到列表下面了", top)
}

// ---------- 夹具用的扫描与坐标工具 ----------

// rowHit 是一行被扫到的坐标与它对应的条目路径。
type rowHit struct {
	path string
	image.Point
}

// rowHits 扫遍抽屉，记下每一行第一个能把它单选出来的坐标。
// 只认「恰好选中一项」：全选按钮一次给三项，列头一次改排序，都不算行。
func (h *sftpHarness) rowHits() map[string]rowHit {
	hits := map[string]rowHit{}
	for y := 2; y <= testWinH-2; y += 6 {
		for x := drawerX0; x <= drawerX1; x += 6 {
			h.resetChrome()
			h.frame()
			h.click(x, y, 0)
			paths := selectedPaths(h.v)
			if len(paths) != 1 {
				continue
			}
			if _, seen := hits[paths[0]]; !seen {
				hits[paths[0]] = rowHit{path: paths[0], Point: image.Pt(x, y)}
			}
		}
	}
	return hits
}

func rowsBand(rows map[string]rowHit) (top, bottom int) {
	top, bottom = 0, 0
	for _, r := range rows {
		if top == 0 || r.Y < top {
			top = r.Y
		}
		if r.Y > bottom {
			bottom = r.Y
		}
	}
	return top, bottom
}

// twoRows 取两行，按界面从上到下排。
func twoRows(rows map[string]rowHit) (first, second rowHit, ok bool) {
	ordered := make([]rowHit, 0, len(rows))
	for _, r := range rows {
		if r.path != parentOf("/home/demo") { // 「..」点了不算选中
			ordered = append(ordered, r)
		}
	}
	if len(ordered) < 2 {
		return rowHit{}, rowHit{}, false
	}
	for i := range ordered {
		for j := i + 1; j < len(ordered); j++ {
			if ordered[j].Y < ordered[i].Y {
				ordered[i], ordered[j] = ordered[j], ordered[i]
			}
		}
	}
	return ordered[0], ordered[1], true
}

func viewNames(view []sftpEntryUI) []string {
	out := make([]string, 0, len(view))
	for _, ui := range view {
		out = append(out, ui.entry.Name)
	}
	return out
}
