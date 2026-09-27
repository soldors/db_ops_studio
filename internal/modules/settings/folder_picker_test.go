package settings

import (
	"errors"
	"testing"
	"time"
)

// waitPickerResult 把一帧的回收循环收成一个有超时的等待：drain 是非阻塞的，
// 结果没回来时这里就转圈，超时即失败，不会把测试挂死。
func waitPickerResult(t *testing.T, p *folderPicker, v *View) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for p.isOpen() {
		p.drain(v.setStatus)
		select {
		case <-time.After(time.Millisecond):
		case <-deadline:
			t.Fatal("目录选择结果未返回")
		}
	}
}

func newTestFolderView(t *testing.T) *View {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	return NewView()
}

// TestFolderPickersShareOneNativeModal 钉的是「抽成共用接线」换来的那条规则：
// 一个模态挂着的时候，另一行点开了也不能起第二个 chooseLocalFolder。
// 两行各抄一遍接线时这条根本不存在，所以这一条不能只测 SSH 那一行。
func TestFolderPickersShareOneNativeModal(t *testing.T) {
	v := newTestFolderView(t)
	releaseA := make(chan struct{})
	var aStarted, bStarted, bRan = make(chan struct{}), make(chan struct{}), make(chan struct{})
	a := v.registerFolderPicker(newFolderPicker("row_a", "A 目录", nil))
	b := v.registerFolderPicker(newFolderPicker("row_b", "B 目录", nil))
	a.choose = func() (string, error) {
		close(aStarted)
		<-releaseA
		return `C:\picked\a`, nil
	}
	b.choose = func() (string, error) {
		close(bStarted)
		bRan <- struct{}{}
		return `C:\picked\b`, nil
	}

	a.begin(v.invalidate, v.setStatus)
	select {
	case <-aStarted:
	case <-time.After(time.Second):
		t.Fatal("A 行没有启动选择任务")
	}
	if !v.folderPickerBusy() {
		t.Fatal("A 的模态挂着时 folderPickerBusy=false，两行会各起一个原生模态")
	}

	b.begin(v.invalidate, v.setStatus)
	select {
	case <-bStarted:
		t.Fatal("A 的模态还挂着，B 行却起了第二个原生选择器")
	case <-time.After(50 * time.Millisecond):
	}
	if b.isOpen() {
		t.Fatal("被挡下的 B 行仍记着 open，按钮会一直禁用")
	}

	close(releaseA)
	waitPickerResult(t, a, v)
	if v.folderPickerBusy() {
		t.Fatal("A 的结果已回收但 busy 仍为真")
	}

	b.begin(v.invalidate, v.setStatus)
	select {
	case <-bStarted:
	case <-time.After(time.Second):
		t.Fatal("A 关闭后 B 行仍不能启动，conflict 判据卡住了")
	}
	<-bRan
	waitPickerResult(t, b, v)
}

// TestFolderPickerDrainAppliesReportsAndCancel 一次跑完三条出口：回填、失败文案、
// 取消不动已填的值。三条都是原来 SSH 接线里的行为，抽公共类型时一条都不能丢。
func TestFolderPickerDrainAppliesReportsAndCancel(t *testing.T) {
	v := newTestFolderView(t)
	var applied []string
	p := v.registerFolderPicker(newFolderPicker("row_a", "A 目录", func(path string) {
		applied = append(applied, path)
	}))

	p.choose = func() (string, error) { return `C:\picked\a`, nil }
	p.begin(v.invalidate, v.setStatus)
	waitPickerResult(t, p, v)
	if got := v.status; got != "正在选择 A 目录…" {
		t.Fatalf("回填成功会改写状态栏，最后状态=%q（回填本身不该报结论，落偏好那一半由各自的行给）", got)
	}
	if len(applied) != 1 || applied[0] != `C:\picked\a` {
		t.Fatalf("回填=%q，期望一次 C:\\picked\\a", applied)
	}

	pickErr := errors.New("用户取消")
	p.choose = func() (string, error) { return "", pickErr }
	p.begin(v.invalidate, v.setStatus)
	waitPickerResult(t, p, v)
	if got := v.status; got != "选择 A 目录失败: 用户取消" {
		t.Fatalf("失败状态栏=%q", got)
	}
	if len(applied) != 1 {
		t.Fatalf("出错却仍然回填了：%q", applied)
	}

	// 空路径 + 无错误 = 取消：已填的值必须原样留着。
	p.choose = func() (string, error) { return "", nil }
	p.begin(v.invalidate, v.setStatus)
	waitPickerResult(t, p, v)
	if len(applied) != 1 {
		t.Fatalf("取消后仍回填：%q", applied)
	}
	if got := v.status; got != "正在选择 A 目录…" {
		t.Fatalf("取消不该改状态栏，实际=%q", got)
	}
}

// TestFolderPickerBeginDoesNotBlockCaller 钉的是「不能在 Layout 调用栈里启动原生模态」
// 这条老约束在公共类型里仍然成立：begin 必须立刻返回。
func TestFolderPickerBeginDoesNotBlockCaller(t *testing.T) {
	v := newTestFolderView(t)
	release := make(chan struct{})
	started := make(chan struct{})
	p := v.registerFolderPicker(newFolderPicker("row_a", "A 目录", nil))
	p.choose = func() (string, error) {
		close(started)
		<-release
		return "", nil
	}
	defer close(release)
	began := time.Now()
	p.begin(v.invalidate, v.setStatus)
	if elapsed := time.Since(began); elapsed > 100*time.Millisecond {
		t.Fatalf("begin 阻塞了调用方 %v，原生模态会拖死当前帧", elapsed)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("任务没有在后台启动")
	}
}
