package settings

import (
	"image"
	"testing"
	"time"

	layout "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

func TestSSHFolderPickerIsAsyncAndFillsPath(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	started := make(chan struct{})
	release := make(chan struct{})
	v.sshFolder.choose = func() (string, error) {
		close(started)
		<-release
		return `C:\picked\downloads`, nil
	}

	start := time.Now()
	v.openSSHFolderPicker()
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("打开 SSH 目录选择器阻塞了调用方 %v", elapsed)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("SSH 目录选择任务未启动")
	}
	close(release)

	deadline := time.After(time.Second)
	for v.sshFolder.isOpen() {
		v.sshFolder.drain(v.setStatus)
		select {
		case <-time.After(time.Millisecond):
		case <-deadline:
			t.Fatal("SSH 目录选择结果未返回")
		}
	}
	if got := v.sshDownloadPath.Editor.Text(); got != `C:\picked\downloads` {
		t.Fatalf("SSH 下载路径未回填，内容=%q", got)
	}
}

func TestSSHFolderPickerButtonIsHandledBeforeLayout(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.switchCategory(CategoryGlobal)
	v.selectSettingsNode(nodeSSHDownloadPath)
	if got, want := v.sshBrowseFolderBtn.Icon, icons.IconFolder; got != want {
		t.Fatalf("SSH 目录按钮图标=%q，期望=%q", got, want)
	}
	if got, want := v.sshBrowseFolderBtn.Hint, "选择 SSH 下载目录"; got != want {
		t.Fatalf("SSH 目录按钮提示=%q，期望=%q", got, want)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	v.sshFolder.choose = func() (string, error) {
		close(started)
		<-release
		return "", nil
	}
	if v.sshBrowseFolderBtn.OnClick != nil {
		t.Fatal("SSH 目录按钮不应在 IconButton.Layout 内执行回调")
	}

	v.sshBrowseFolderBtn.Clicked().Click()
	v.processButtons(layout.Context{})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("SSH 目录按钮点击未在统一按钮处理阶段启动任务")
	}
	close(release)
}

func TestSSHDownloadPathPersistsAndNotifies(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	var notified string
	v.SetSSHDownloadPathChanged(func(path string) { notified = path })
	v.sshDownloadPath.Editor.SetText(`C:\Downloads\DBOpsStudio`)

	gtx := layout.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(640, 80)),
	}
	v.layoutSSHDownloadPath(gtx, theme.New())

	if got := v.settings.SSHDownloadPath; got != `C:\Downloads\DBOpsStudio` {
		t.Fatalf("SSH 下载路径设置=%q", got)
	}
	if notified != `C:\Downloads\DBOpsStudio` {
		t.Fatalf("SSH 下载路径通知=%q", notified)
	}
	loaded := config.LoadAppSettings()
	if loaded.SSHDownloadPath != `C:\Downloads\DBOpsStudio` {
		t.Fatalf("持久化 SSH 下载路径=%q", loaded.SSHDownloadPath)
	}
}

func TestSSHDownloadPathUsesHalfAvailableWidth(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	gtx := layout.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(640, 80)),
	}
	dims := v.layoutSSHDownloadPath(gtx, theme.New())

	if got, want := dims.Size.X, 320; got != want {
		t.Fatalf("SSH 下载路径行宽度=%d，期望当前可用宽度的一半=%d", got, want)
	}
}

func TestSSHTerminalSettingsChangedSendsCurrentAndUpdatedValues(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	var gotFont string
	var gotSize float32
	var gotBackground string
	var gotHighlight bool
	v.SetSSHTerminalSettingsChanged(func(font string, size float32, background string, highlight bool) {
		gotFont, gotSize, gotBackground, gotHighlight = font, size, background, highlight
	})
	if gotFont != config.DefaultSSHTerminalFont || gotSize != config.DefaultSSHTerminalFontSize ||
		gotBackground != config.SSHTerminalBackgroundFollow || !gotHighlight {
		t.Fatalf("initial SSH terminal settings=(%q,%v,%q,%v)", gotFont, gotSize, gotBackground, gotHighlight)
	}

	v.settings.SSHTerminalFont = "JetBrains Mono"
	v.settings.SSHTerminalFontSize = 18
	v.settings.SSHTerminalBackground = config.SSHTerminalBackgroundLight
	v.settings.SSHTerminalHighlight = config.BoolPtr(false)
	v.applyRuntimeSettings()
	if gotFont != "JetBrains Mono" || gotSize != 18 ||
		gotBackground != config.SSHTerminalBackgroundLight || gotHighlight {
		t.Fatalf("updated SSH terminal settings=(%q,%v,%q,%v)", gotFont, gotSize, gotBackground, gotHighlight)
	}
	// 复选框回读的是设置里的值：applyRuntimeSettings 之后不能还留着旧的勾选。
	if v.sshTerminalHighlight.Value {
		t.Fatalf("本地着色复选框=%v，期望跟随偏好关闭", v.sshTerminalHighlight.Value)
	}
}

func TestSSHTerminalBackgroundColorsUseTerminalPalette(t *testing.T) {
	original := theme.CurrentMode()
	defer theme.SetMode(original)

	theme.SetMode(theme.ModeDark)
	if bg, fg := sshTerminalBackgroundColors(config.SSHTerminalBackgroundDark); bg != theme.DarkPalette().TerminalSurface || fg != theme.DarkPalette().OnSurface {
		t.Fatalf("dark SSH terminal colors=(%v,%v)", bg, fg)
	}
	theme.SetMode(theme.ModeLight)
	if bg, fg := sshTerminalBackgroundColors(config.SSHTerminalBackgroundLight); bg != theme.LightPalette().TerminalSurface || fg != theme.LightPalette().OnSurface {
		t.Fatalf("light SSH terminal colors=(%v,%v)", bg, fg)
	}
	if bg, fg := sshTerminalBackgroundColors(config.SSHTerminalBackgroundFollow); bg != theme.ColorTerminalSurface || fg != theme.ColorOnSurface {
		t.Fatalf("follow SSH terminal colors=(%v,%v), want current theme", bg, fg)
	}
}

func TestConfirmOnExitUsesHalfAvailableWidth(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	gtx := layout.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(640, 80)),
	}
	dims := v.layoutConfirmOnExit(gtx, theme.New())

	if got, want := dims.Size.X, 320; got != want {
		t.Fatalf("退出确认行宽度=%d，期望当前可用宽度的一半=%d", got, want)
	}
}

func TestSettingsDetailItemWidthUsesUnifiedWidthAndOverflow(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.switchCategory(CategoryGlobal)

	for _, testCase := range []struct {
		name         string
		size         image.Point
		wantOverflow bool
	}{
		{name: "default-width viewport", size: image.Pt(1000, 700), wantOverflow: false},
		{name: "narrow viewport", size: image.Pt(640, 400), wantOverflow: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			var detailLength int
			for _, node := range []settingsNodeID{nodeTheme, nodeFont, nodeExitConfirm, nodeSSHTerminalFont, nodeSSHTerminalFontSize, nodeSSHTerminalBackground, nodeSSHTerminalHighlight, nodeSSHDownloadPath, nodeConfigDir, nodeLogPath, nodeAPIDebugLog} {
				v.selectSettingsNode(node)
				v.settingsDetailHList.ScrollTo(0)
				v.settingsDetailList.ScrollTo(0)
				gtx := layout.Context{
					Ops:         new(op.Ops),
					Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
					Constraints: layout.Exact(testCase.size),
				}
				v.layoutSettingsDetail(gtx, theme.New())

				gotLength := v.settingsDetailHList.Position.Length
				if gotLength <= 0 {
					t.Fatalf("节点 %d 详情宽度无效=%d", node, gotLength)
				}
				if detailLength == 0 {
					detailLength = gotLength
				} else if gotLength != detailLength {
					t.Fatalf("节点 %d 详情宽度不统一，实际=%d，首项=%d", node, gotLength, detailLength)
				}
				gotOverflow := v.settingsDetailHList.Position.OffsetLast < 0
				if gotOverflow != testCase.wantOverflow {
					t.Fatalf("节点 %d 横向溢出=%t，期望=%t，position=%+v", node, gotOverflow, testCase.wantOverflow, v.settingsDetailHList.Position)
				}
				wantVerticalOverflow := testCase.wantOverflow && (node == nodeTheme || node == nodeFont || groupOfNode(node) == nodeSSH)
				gotVerticalOverflow := v.settingsDetailList.Position.OffsetLast < 0
				if gotVerticalOverflow != wantVerticalOverflow {
					t.Fatalf("节点 %d 纵向溢出=%t，期望=%t，position=%+v", node, gotVerticalOverflow, wantVerticalOverflow, v.settingsDetailList.Position)
				}
			}
		})
	}
}
