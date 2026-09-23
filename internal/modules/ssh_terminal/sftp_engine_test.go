package ssh_terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

func TestRemoteRelativePath(t *testing.T) {
	cases := []struct {
		name    string
		root    string
		target  string
		want    string
		wantErr bool
	}{
		{name: "absolute child", root: "/home/demo", target: "/home/demo/logs/app.log", want: "logs/app.log"},
		{name: "root", root: "/", target: "/", want: "."},
		{name: "root child", root: "/", target: "/etc/hosts", want: "etc/hosts"},
		{name: "relative child", root: ".", target: "pkg/data", want: "pkg/data"},
		{name: "outside absolute", root: "/home/demo", target: "/home/other/file", wantErr: true},
		{name: "absolute from relative root", root: ".", target: "/etc/hosts", wantErr: true},
		{name: "outside relative", root: ".", target: "../file", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := remoteRelativePath(tc.root, tc.target)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("remoteRelativePath(%q, %q) returned %q without an error", tc.root, tc.target, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("remoteRelativePath(%q, %q) returned error: %v", tc.root, tc.target, err)
			}
			if got != tc.want {
				t.Fatalf("remoteRelativePath(%q, %q) = %q, want %q", tc.root, tc.target, got, tc.want)
			}
		})
	}
}

// TestJoinRemoteNeverDoublesSlash 根目录本身带尾斜杠，拼接时不能再插一个：
// "//etc" 在 SFTP 里是一个空路径段，部分服务端直接回 Failure。
func TestJoinRemoteNeverDoublesSlash(t *testing.T) {
	cases := []struct{ dir, name, want string }{
		{dir: "/home/demo", name: "media", want: "/home/demo/media"},
		{dir: "/home/demo/", name: "media", want: "/home/demo/media"},
		{dir: "/", name: "etc", want: "/etc"},
		{dir: "", name: "etc", want: "/etc"},
	}
	for _, tc := range cases {
		if got := joinRemote(tc.dir, tc.name); got != tc.want {
			t.Fatalf("joinRemote(%q, %q)=%q, want %q", tc.dir, tc.name, got, tc.want)
		}
	}
}

// TestDeleteOrderRemovesDeepestFirst SFTP 协议没有递归删除，只能自己排「最里面的先删」。
// 依赖 Walk 的字典序不够：/home/demo/a 与 /home/demo/a/b/c.log 之间会插进 /home/demo/a2，
// 于是 a 会在它的子目录之前被删掉，服务端回 Failure，删除半途而废。
func TestDeleteOrderRemovesDeepestFirst(t *testing.T) {
	targets := []deleteTarget{
		{path: "/home/demo", isDir: true},
		{path: "/home/demo/a", isDir: true},
		{path: "/home/demo/a/b", isDir: true},
		{path: "/home/demo/a/b/c.log", isDir: false},
		{path: "/home/demo/a2", isDir: true},
		{path: "/home/demo/app.log", isDir: false},
	}
	want := []string{
		"/home/demo/a/b/c.log",
		"/home/demo/a/b",
		"/home/demo/app.log",
		"/home/demo/a2",
		"/home/demo/a",
		"/home/demo",
	}
	got := deleteOrder(targets)
	if len(got) != len(want) {
		t.Fatalf("删除队列长度=%d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].path != want[i] {
			t.Fatalf("删除顺序第 %d 项=%q, want %q", i, got[i].path, want[i])
		}
	}
	// 是父项排在自己的每一个子项之后，而不只是恰好等于上面这份期望。
	pos := map[string]int{}
	for i, tgt := range got {
		pos[tgt.path] = i
	}
	for _, outer := range targets {
		for _, inner := range targets {
			if strings.HasPrefix(inner.path, outer.path+"/") && pos[outer.path] < pos[inner.path] {
				t.Fatalf("%q 排在它的子项 %q 之前：父目录非空，删不掉", outer.path, inner.path)
			}
		}
	}
	// isDir 决定发 FXP_RMDIR 还是 FXP_REMOVE，排序不能被丢掉。
	for _, tgt := range got {
		if tgt.path == "/home/demo/a/b/c.log" || tgt.path == "/home/demo/app.log" {
			if tgt.isDir {
				t.Fatalf("%q 的 isDir 被改成了 true", tgt.path)
			}
			continue
		}
		if !tgt.isDir {
			t.Fatalf("%q 的 isDir 丢了：会用删文件的请求去删目录", tgt.path)
		}
	}
	// 原切片顺序不能被动过：调用方拿的是 Walk 的收集结果。
	if targets[0].path != "/home/demo" {
		t.Fatal("deleteOrder 改了传入的切片")
	}
}

// TestLocalTreeSizeSumsRegularFiles 目录上传的总字节数是进度条的分母。
// 只算常规文件：目录项的大小是目录表占的块，加进去会让进度一上来就走不完。
func TestLocalTreeSizeSumsRegularFiles(t *testing.T) {
	root := filepath.Join(t.TempDir(), "tree")
	for _, tc := range []struct{ rel, content string }{
		{"a.txt", "123"},
		{"sub/b.log", "12345"},
		{"sub/deep/c.bin", "1234567"},
	} {
		p := filepath.Join(root, filepath.FromSlash(tc.rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(tc.content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "sub", "empty"), 0o700); err != nil {
		t.Fatal(err)
	}

	total, err := localTreeSize(root)
	if err != nil {
		t.Fatalf("localTreeSize: %v", err)
	}
	if want := int64(3 + 5 + 7); total != want {
		t.Fatalf("目录合计字节=%d, want %d", total, want)
	}
	// 单个文件走同一个入口（上传队列不区分目录与文件）。
	if total, err := localTreeSize(filepath.Join(root, "a.txt")); err != nil || total != 3 {
		t.Fatalf("单文件字节=%d, err=%v, want 3", total, err)
	}
	// 路径不存在必须报错：返回 0 会让进度条永远停在 0/0 而不报失败。
	if _, err := localTreeSize(filepath.Join(root, "missing")); err == nil {
		t.Fatal("不存在的目录未返回错误")
	}
}

func TestLocalEntryNameRejectsPathTraversal(t *testing.T) {
	for _, name := range []string{"", ".", "..", "../secret", `..\secret`, "/etc/passwd"} {
		if got, err := localEntryName(name); err == nil || got != "" {
			t.Fatalf("localEntryName(%q) = %q, %v; want rejection", name, got, err)
		}
	}
	for _, name := range []string{"app.log", "中文.sql", "report 2026.txt"} {
		got, err := localEntryName(name)
		if err != nil || got != name {
			t.Fatalf("localEntryName(%q) = %q, %v; want unchanged name", name, got, err)
		}
	}
}

func TestRemoteChildPathRejectsNestedNames(t *testing.T) {
	for _, name := range []string{"", ".", "..", "../secret", `..\secret`, "/etc/passwd", "a\x00b"} {
		if got, err := remoteChildPath("/home/tester", name); err == nil || got != "" {
			t.Fatalf("remoteChildPath(%q) = %q, %v; want rejection", name, got, err)
		}
	}
	for _, name := range []string{"notes.txt", "新目录", "report 2026.log"} {
		got, err := remoteChildPath("/home/tester", name)
		if err != nil || got != "/home/tester/"+name {
			t.Fatalf("remoteChildPath(%q) = %q, %v; want child path", name, got, err)
		}
	}
}

func TestSFTPActionDialogPrefillsRenameName(t *testing.T) {
	v := NewView()
	v.sftpClient = &SFTPEngine{}
	target := sftpEntryUI{
		entry: FileEntry{Name: "old-name.txt"},
		path:  "/home/tester/old-name.txt",
	}
	v.sftpView = []sftpEntryUI{parentEntry("/home/tester"), target}
	v.sftpSelected[target.path] = true

	v.openSFTPActionDialog(sftpActionRename)
	if !v.sftpActionModal.Visible {
		t.Fatal("重命名弹窗未打开")
	}
	if got := v.sftpActionName.Editor.Text(); got != "old-name.txt" {
		t.Fatalf("重命名默认名称=%q, want old-name.txt", got)
	}
	line, col := v.sftpActionName.Editor.CaretPos()
	if line != 0 || col != len([]rune("old-name.txt")) {
		t.Fatalf("重命名光标位置=(%d,%d), want (0,text end)", line, col)
	}
}

func TestSFTPDeleteDialogRequiresSelection(t *testing.T) {
	v := NewView()
	v.sftpClient = &SFTPEngine{}
	v.openSFTPActionDialog(sftpActionDelete)
	if v.sftpActionModal.Visible {
		t.Fatal("未选中项目时不应打开删除确认弹窗")
	}
	if got := v.transientMsg; got != "请先单击选中一个文件或文件夹" {
		t.Fatalf("未选中删除提示=%q", got)
	}
}

func TestSFTPActionResultQueueKeepsNewest(t *testing.T) {
	v := &View{sftpActionCh: make(chan sftpActionResult, 1)}
	v.enqueueSFTPActionResult(sftpActionResult{id: 1, name: "old"})
	v.enqueueSFTPActionResult(sftpActionResult{id: 2, name: "new"})
	got := <-v.sftpActionCh
	if got.id != 2 || got.name != "new" {
		t.Fatalf("queued action result=%#v, want newest result", got)
	}
}

func TestSFTPActionLabels(t *testing.T) {
	cases := []struct {
		kind  sftpActionKind
		title string
		verb  string
		label string
	}{
		{sftpActionCreateFile, "新建文件", "新建文件", "创建"},
		{sftpActionCreateFolder, "新建文件夹", "新建文件夹", "创建"},
		{sftpActionDelete, "确认删除", "删除", "删除"},
		{sftpActionRename, "重命名", "重命名", "重命名"},
	}
	for _, tc := range cases {
		if got := sftpActionTitle(tc.kind); got != tc.title {
			t.Errorf("sftpActionTitle(%d)=%q, want %q", tc.kind, got, tc.title)
		}
		if got := sftpActionVerb(tc.kind); got != tc.verb {
			t.Errorf("sftpActionVerb(%d)=%q, want %q", tc.kind, got, tc.verb)
		}
		if got := sftpActionConfirmLabel(tc.kind); got != tc.label {
			t.Errorf("sftpActionConfirmLabel(%d)=%q, want %q", tc.kind, got, tc.label)
		}
	}
}

func TestConfiguredDownloadRootIgnoresSharedUploadPath(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	configured := filepath.Join(t.TempDir(), "downloads")
	v := NewView()
	v.configuredDownloadPath = configured
	v.localPath.Editor.SetText(filepath.Join(t.TempDir(), "upload.tar.gz"))

	if got := v.configuredDownloadRoot(); got != configured {
		t.Fatalf("configuredDownloadRoot() = %q, want %q", got, configured)
	}
}

func TestConfiguredDownloadRootFallsBackToGlobalDefault(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.configuredDownloadPath = ""

	want := downloadDirPath()
	if got := v.configuredDownloadRoot(); got != want {
		t.Fatalf("configuredDownloadRoot() = %q, want %q", got, want)
	}
}

func TestNewViewUsesConfiguredSSHDownloadPath(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	configured := filepath.Join(t.TempDir(), "incoming")
	if err := config.SaveAppSettings(config.AppSettings{SSHDownloadPath: configured}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}

	v := NewView()
	if got := v.localPath.Editor.Text(); got != configured {
		t.Fatalf("SFTP 本地路径=%q, want configured path %q", got, configured)
	}
}

func TestResolveDownloadDestinationCreatesMissingDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "deleted", "downloads")
	got, renamed, err := resolveDownloadDestination(root, "report.txt")
	if err != nil {
		t.Fatalf("resolveDownloadDestination: %v", err)
	}
	if renamed {
		t.Fatal("new target should not be renamed")
	}
	if want := filepath.Join(root, "report.txt"); got != want {
		t.Fatalf("destination = %q, want %q", got, want)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		t.Fatalf("download directory was not created: info=%v err=%v", info, err)
	}
}

func TestResolveDownloadDestinationAvoidsExistingFile(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"DbOpsStudio.exe", "DbOpsStudio (1).exe"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("occupied"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got, renamed, err := resolveDownloadDestination(root, "DbOpsStudio.exe")
	if err != nil {
		t.Fatalf("resolveDownloadDestination: %v", err)
	}
	if !renamed {
		t.Fatal("existing target should be renamed")
	}
	if want := filepath.Join(root, "DbOpsStudio (2).exe"); got != want {
		t.Fatalf("destination = %q, want %q", got, want)
	}
}

func TestResolveDownloadDestinationAvoidsExistingDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "logs"), 0o700); err != nil {
		t.Fatal(err)
	}

	got, renamed, err := resolveDownloadDestination(root, "logs")
	if err != nil {
		t.Fatalf("resolveDownloadDestination: %v", err)
	}
	if !renamed {
		t.Fatal("existing directory should be renamed")
	}
	if want := filepath.Join(root, "logs (1)"); got != want {
		t.Fatalf("destination = %q, want %q", got, want)
	}
}

func TestDownloadNameWithSuffixKeepsExtension(t *testing.T) {
	if got := downloadNameWithSuffix("archive.tar.gz", 2); got != "archive.tar (2).gz" {
		t.Fatalf("downloadNameWithSuffix = %q", got)
	}
	if got := downloadNameWithSuffix(".bashrc", 1); got != ".bashrc (1)" {
		t.Fatalf("downloadNameWithSuffix hidden file = %q", got)
	}
}

func TestCopyAwareHonorsCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reader := strings.NewReader("should not be read")
	var dst strings.Builder
	err := copyAware(ctx, &dst, reader)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("copyAware returned %v, want context.Canceled", err)
	}
	if dst.Len() != 0 {
		t.Fatalf("copyAware wrote %d bytes after cancellation", dst.Len())
	}
}

func TestProgressWriterReportsPartialAndFinalBytes(t *testing.T) {
	var dst strings.Builder
	var progress []string
	pw := &progressWriter{
		w:     &dst,
		total: 5,
		fn:    func(done, total int64) { progress = append(progress, formatProgress(done, total)) },
	}
	if _, err := io.WriteString(pw, "hello"); err != nil {
		t.Fatal(err)
	}
	if dst.String() != "hello" {
		t.Fatalf("writer output = %q, want hello", dst.String())
	}
	if len(progress) != 1 || progress[0] != "5/5" {
		t.Fatalf("progress = %v, want [5/5]", progress)
	}
}

func TestSFTPResultQueueKeepsNewestResult(t *testing.T) {
	v := &View{listCh: make(chan sftpListResult, 1)}
	v.enqueueSFTPResult(sftpListResult{seq: 1, dir: "/old"})
	v.enqueueSFTPResult(sftpListResult{seq: 2, dir: "/new"})

	got := <-v.listCh
	if got.seq != 2 || got.dir != "/new" {
		t.Fatalf("queued result = %#v, want newest result", got)
	}
}

func TestSFTPResultQueueDoesNotLetOldResultReplaceNewer(t *testing.T) {
	v := &View{listCh: make(chan sftpListResult, 1)}
	v.enqueueSFTPResult(sftpListResult{seq: 10, dir: "/new"})
	v.enqueueSFTPResult(sftpListResult{seq: 3, dir: "/old"})

	got := <-v.listCh
	if got.seq != 10 || got.dir != "/new" {
		t.Fatalf("queued result = %#v, want newer result to remain", got)
	}
}

func TestSFTPMaxToggleInvalidatesWithoutRefreshing(t *testing.T) {
	v := NewView()
	v.sftpOpen = true
	v.sftpEntries = []sftpEntryUI{{entry: FileEntry{Name: "report.txt"}, path: "/report.txt"}}
	v.listSeq = 7
	invalidations := 0
	v.SetInvalidate(func() { invalidations++ })

	v.toggleSFTPMax()

	if !v.sftpMax {
		t.Fatal("large view was not enabled")
	}
	if v.listSeq != 7 {
		t.Fatalf("large-view toggle changed list sequence to %d", v.listSeq)
	}
	if invalidations != 1 {
		t.Fatalf("invalidations=%d, want 1", invalidations)
	}

	v.toggleSFTPMax()
	if v.sftpMax {
		t.Fatal("large view was not disabled")
	}
	if v.listSeq != 7 {
		t.Fatalf("second large-view toggle changed list sequence to %d", v.listSeq)
	}
	if invalidations != 2 {
		t.Fatalf("invalidations after second toggle=%d, want 2", invalidations)
	}
}

func TestSFTPRowClickableIsLazilyAllocatedByPath(t *testing.T) {
	v := NewView()
	if got := len(v.rowClicks); got != 0 {
		t.Fatalf("initial row click states=%d, want 0", got)
	}

	first := v.sftpRowClickable("/first")
	second := v.sftpRowClickable("/second")
	if first == second {
		t.Fatal("different SFTP paths share one clickable state")
	}
	if got := len(v.rowClicks); got != 2 {
		t.Fatalf("row click states=%d, want 2", got)
	}
	if got := v.sftpRowClickable("/first"); got != first {
		t.Fatal("row clickable state was not reused for the same path")
	}
}

func TestSortSFTPEntriesDirectoriesFirst(t *testing.T) {
	entries := []FileEntry{
		{Name: "z.txt"},
		{Name: "beta", IsDir: true},
		{Name: "Alpha", IsDir: true},
		{Name: "a.txt"},
	}
	sortSFTPEntries(entries, sftpSortName, true)
	want := []string{"Alpha", "beta", "a.txt", "z.txt"}
	for i, name := range want {
		if entries[i].Name != name {
			t.Fatalf("sorted entry %d=%q, want %q", i, entries[i].Name, name)
		}
	}
}

func TestXferQueuePreservesFinalMessage(t *testing.T) {
	v := &View{xferCh: make(chan xferTickMsg, 1)}
	v.enqueueXferTick(xferTickMsg{id: 7, done: 1, total: 10})
	v.enqueueXferTick(xferTickMsg{id: 7, done: 9, total: 10})
	v.enqueueXferTick(xferTickMsg{id: 7, final: true})

	got := <-v.xferCh
	if got.id != 7 || !got.final {
		t.Fatalf("queued transfer message = %#v, want final message", got)
	}
}

func TestXferQueueIgnoresLateOlderTransfer(t *testing.T) {
	v := &View{xferCh: make(chan xferTickMsg, 1)}
	v.enqueueXferTick(xferTickMsg{id: 8, final: true})
	v.enqueueXferTick(xferTickMsg{id: 7, done: 10, total: 10})

	got := <-v.xferCh
	if got.id != 8 || !got.final {
		t.Fatalf("queued transfer message = %#v, want newer final message", got)
	}
}

func formatProgress(done, total int64) string {
	return fmt.Sprintf("%d/%d", done, total)
}
