package ssh_terminal

import (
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

	"db_ops_studio/internal/ui/theme"
)

// newTestView 搭建带输入路由的视图测试环境（%APPDATA% 重定向）。
func newTestView(t *testing.T) (*View, *input.Router, func()) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	var r input.Router
	th := theme.New()
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}
	return v, &r, frame
}

// clickAt 注入一次完整的鼠标左键点击。
func clickAt(r *input.Router, x, y int) {
	pt := f32.Pt(float32(x), float32(y))
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
		pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse},
	)
}

// TestMacroChipClickWhenDisconnected 点击宏命令 Chip 在未连接时应给出提示
// （回归防护：Clickable 输入 tag 必须跨帧稳定）。
func TestMacroChipClickWhenDisconnected(t *testing.T) {
	v, r, frame := newTestView(t)

	frame() // 第 1 帧：注册区域并武装过滤器
	clicked := false
	for y := 640; y <= 745 && !clicked; y += 6 {
		for x := 70; x <= 400 && !clicked; x += 10 {
			clickAt(r, x, y)
			frame()
			if strings.Contains(v.transientMsg, "未连接") {
				clicked = true
			}
		}
	}
	if !clicked {
		t.Fatal("遍历宏命令栏后未触发未连接提示：宏 Chip 不可点击")
	}
}

// TestConnectButtonWithoutProfiles 无资产时点击「连接」应提示先配置。
func TestConnectButtonWithoutProfiles(t *testing.T) {
	v, r, frame := newTestView(t)

	frame()
	hit := false
	for y := 2; y <= 30; y += 5 {
		for x := 244; x <= 320; x += 8 {
			clickAt(r, x, y)
			frame()
			if strings.Contains(v.transientMsg, "SSH 主机凭据") {
				hit = true
				break
			}
		}
		if hit {
			break
		}
	}
	if !hit {
		t.Fatal("无资产时点击连接未给出引导提示")
	}
}

func TestMeasureCellIgnoresViewportMinimum(t *testing.T) {
	v := NewView()
	th := theme.New()
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: gio.Constraints{
			Min: image.Pt(1180, 760),
			Max: image.Pt(1180, 760),
		},
	}

	v.measureCell(gtx, th)
	cols := gtx.Constraints.Max.X / maxInt(v.cellW, 1)
	rows := gtx.Constraints.Max.Y / maxInt(v.lineH, 1)
	if cols <= 10 || rows <= 5 {
		t.Fatalf("terminal cell measurement still uses viewport minimum: cell=%dx%d grid=%dx%d", v.cellW, v.lineH, cols, rows)
	}
}

func TestTerminalClickFocusesInput(t *testing.T) {
	v, r, frame := newTestView(t)

	frame()
	clickAt(r, 500, 300)
	frame()
	if !r.Source().Focused(&v.inputTag) {
		t.Fatal("点击终端区域后未获得键盘焦点")
	}
}

func TestSFTPLocalPathClickFocusesEditor(t *testing.T) {
	v, r, frame := newTestView(t)
	v.sftpOpen = true
	v.sftpMax = true
	v.localPath.Editor.SetText("")

	frame()
	for y := 45; y <= 180; y += 5 {
		for x := 20; x <= 900; x += 10 {
			clickAt(r, x, y)
			frame()
			if r.Source().Focused(&v.localPath.Editor) {
				r.Queue(key.EditEvent{Text: "x"})
				frame()
				if v.localPath.Editor.Text() != "x" {
					t.Fatalf("SFTP 本地路径输入框获得焦点后未接收文本，内容=%q", v.localPath.Editor.Text())
				}
				return
			}
		}
	}
	t.Fatal("点击 SFTP 本地路径输入框后未获得编辑器焦点")
}

func TestLocalFilePickerDoesNotBlockCaller(t *testing.T) {
	v := NewView()
	started := make(chan struct{})
	release := make(chan struct{})
	v.chooseFile = func() (string, error) {
		close(started)
		<-release
		return `C:\picked\file.txt`, nil
	}

	start := time.Now()
	v.openLocalPathPicker(localPickerFile)
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("打开本地文件选择器阻塞了调用方 %v", elapsed)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("本地目录选择任务未启动")
	}
	close(release)

	deadline := time.After(time.Second)
	for {
		v.drainLocalPathResults()
		if !v.localPickerOpen {
			if v.localPath.Editor.Text() != `C:\picked\file.txt` {
				t.Fatalf("选择文件结果未回填，内容=%q", v.localPath.Editor.Text())
			}
			return
		}
		select {
		case <-time.After(time.Millisecond):
		case <-deadline:
			t.Fatal("本地目录选择结果未返回")
		}
	}
}

func TestLocalFolderPickerUsesFolderSelector(t *testing.T) {
	v := NewView()
	v.chooseFolder = func() (string, error) {
		return `C:\picked`, nil
	}
	v.openLocalPathPicker(localPickerFolder)
	deadline := time.After(time.Second)
	for v.localPickerOpen {
		v.drainLocalPathResults()
		select {
		case <-time.After(time.Millisecond):
		case <-deadline:
			t.Fatal("本地目录选择结果未返回")
		}
	}
	if got := v.localPath.Editor.Text(); got != `C:\picked` {
		t.Fatalf("选择目录结果未回填，内容=%q", got)
	}
}

func TestCursorBlinkAlternatesAndSchedulesNextFrame(t *testing.T) {
	v := NewView()
	base := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	now := base
	v.nowFn = func() time.Time { return now }
	gtx := gio.Context{Ops: new(op.Ops)}

	if !v.cursorBlinkOn(gtx) {
		t.Fatal("光标重置后首帧应可见")
	}
	now = base.Add(cursorBlinkInterval - time.Millisecond)
	if !v.cursorBlinkOn(gtx) {
		t.Fatal("光标在半周期内不应提前隐藏")
	}
	now = base.Add(cursorBlinkInterval)
	if v.cursorBlinkOn(gtx) {
		t.Fatal("光标到达半周期后应隐藏")
	}
	now = base.Add(2 * cursorBlinkInterval)
	if !v.cursorBlinkOn(gtx) {
		t.Fatal("光标到达完整周期后应重新显示")
	}
}

func TestCursorIsRenderedOutsideTerminalRows(t *testing.T) {
	v := NewView()
	rows := [][]Run{{{Text: "prompt"}}}
	children := v.rowChildren(gio.Context{}, theme.New(), rows, 18)
	if got, want := len(children), len(rows); got != want {
		t.Fatalf("终端光标不应作为额外行参与布局，children=%d，期望=%d", got, want)
	}
}

func TestCursorUsesThinFontHeightBar(t *testing.T) {
	gtx := gio.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	linePitch := 20
	barWidth := maxInt(gtx.Dp(unit.Dp(1)), 1)
	barHeight := clampInt(gtx.Sp(termFontSize), 1, linePitch)

	if barWidth != 1 {
		t.Fatalf("光标宽度=%dpx，期望 1px", barWidth)
	}
	if barHeight != int(termFontSize) {
		t.Fatalf("光标高度=%dpx，期望字号高度=%dpx", barHeight, int(termFontSize))
	}
	if barHeight >= linePitch {
		t.Fatalf("光标高度=%dpx 不应占满行高=%dpx", barHeight, linePitch)
	}
}

func TestTerminalThemeFollowsCurrentPalette(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	original := theme.CurrentMode()
	defer theme.SetMode(original)

	v := NewView()
	theme.SetMode(theme.ModeLight)
	v.syncTerminalTheme()
	if v.grid.fg != theme.ColorOnSurface || v.grid.bg != theme.ColorTerminalSurface {
		t.Fatalf("light terminal colors=(%v,%v), want=(%v,%v)", v.grid.fg, v.grid.bg, theme.ColorOnSurface, theme.ColorTerminalSurface)
	}

	theme.SetMode(theme.ModeDark)
	v.syncTerminalTheme()
	if v.grid.fg != theme.ColorOnSurface || v.grid.bg != theme.ColorTerminalSurface {
		t.Fatalf("dark terminal colors=(%v,%v), want=(%v,%v)", v.grid.fg, v.grid.bg, theme.ColorOnSurface, theme.ColorTerminalSurface)
	}
}

func TestTerminalCursorColorFollowsTheme(t *testing.T) {
	original := theme.CurrentMode()
	defer theme.SetMode(original)

	theme.SetMode(theme.ModeLight)
	if got := terminalCursorColor(); got != theme.ColorOnSurface {
		t.Fatalf("light cursor color=%v, want theme foreground=%v", got, theme.ColorOnSurface)
	}

	theme.SetMode(theme.ModeDark)
	if got := terminalCursorColor(); got != theme.ColorOnSurface {
		t.Fatalf("dark cursor color=%v, want theme foreground=%v", got, theme.ColorOnSurface)
	}
}

func TestSSHTerminalSettingsUseConfiguredFontSizeAndBackground(t *testing.T) {
	original := theme.CurrentMode()
	defer theme.SetMode(original)

	v := NewView()
	v.measuredFor = struct{}{}
	v.cellW = 11
	v.lineH = 20
	v.SetSSHTerminalSettings("JetBrains Mono", 18, "light")

	if v.terminalFont != "JetBrains Mono" {
		t.Fatalf("terminal font=%q", v.terminalFont)
	}
	if v.effectiveTerminalFontSize() != unit.Sp(18) {
		t.Fatalf("terminal font size=%v", v.effectiveTerminalFontSize())
	}
	if v.measuredFor != nil || v.cellW != 0 || v.lineH != 0 {
		t.Fatalf("font/size change did not invalidate measurement cache: measured=%v cell=%d line=%d", v.measuredFor, v.cellW, v.lineH)
	}
	if got := v.terminalBackgroundColor(); got != theme.LightPalette().TerminalSurface {
		t.Fatalf("light terminal background=%v, want %v", got, theme.LightPalette().TerminalSurface)
	}
	if got := v.terminalForegroundColor(); got != theme.LightPalette().OnSurface {
		t.Fatalf("light terminal foreground=%v, want %v", got, theme.LightPalette().OnSurface)
	}
	if got := v.grid.fg; got != theme.LightPalette().OnSurface {
		t.Fatalf("grid foreground=%v, want %v", got, theme.LightPalette().OnSurface)
	}
	if got := v.grid.bg; got != theme.LightPalette().TerminalSurface {
		t.Fatalf("grid background=%v, want %v", got, theme.LightPalette().TerminalSurface)
	}
}

func TestSSHTerminalFollowBackgroundTracksTheme(t *testing.T) {
	original := theme.CurrentMode()
	defer theme.SetMode(original)

	v := NewView()
	theme.SetMode(theme.ModeLight)
	v.SetSSHTerminalSettings("Consolas", 13, "follow")
	if got := v.terminalBackgroundColor(); got != theme.LightPalette().TerminalSurface {
		t.Fatalf("follow light background=%v, want %v", got, theme.LightPalette().TerminalSurface)
	}
	if got := v.terminalForegroundColor(); got != theme.LightPalette().OnSurface {
		t.Fatalf("follow light foreground=%v, want %v", got, theme.LightPalette().OnSurface)
	}

	theme.SetMode(theme.ModeDark)
	if got := v.terminalBackgroundColor(); got != theme.DarkPalette().TerminalSurface {
		t.Fatalf("follow dark background=%v, want %v", got, theme.DarkPalette().TerminalSurface)
	}
}

// TestTerminalAnsiSchemeTracksEveryBackgroundMode 三种「SSH 终端背景」设置都得
// 配上与之同档的 ANSI 基础色：follow 跟随全局主题，dark/light 固定，
// 只要落到浅色终端表面上就必须换浅档，否则 ls --color 的目录色会糊在白底里。
func TestTerminalAnsiSchemeTracksEveryBackgroundMode(t *testing.T) {
	original := theme.CurrentMode()
	defer theme.SetMode(original)

	for _, tc := range []struct {
		name    string
		mode    theme.Mode
		setting string
		want    termScheme
	}{
		{"follow-dark", theme.ModeDark, "follow", schemeDark},
		{"follow-light", theme.ModeLight, "follow", schemeLight},
		{"force-dark-on-light-ui", theme.ModeLight, "dark", schemeDark},
		{"force-light-on-dark-ui", theme.ModeDark, "light", schemeLight},
	} {
		theme.SetMode(tc.mode)
		v := NewView()
		v.SetSSHTerminalSettings("Consolas", 13, tc.setting)
		v.syncTerminalTheme()
		if got := v.grid.scheme; got != tc.want {
			t.Fatalf("%s: ANSI 档位=%v，期望 %v", tc.name, got, tc.want)
		}
	}
}

// TestKeyTranslation 覆盖常用按键 → PTY 字节序列的映射。
func TestKeyTranslation(t *testing.T) {
	cases := []struct {
		name      key.Name
		mods      key.Modifiers
		appCursor bool
		inAlt     bool
		want      string
	}{
		{name: key.NameReturn, want: "\r"},
		{name: key.NameTab, want: "\t"},
		{name: key.NameEscape, want: "\x1b"},
		{name: key.NameDeleteBackward, want: "\x7f"},
		{name: key.NameDeleteForward, want: "\x1b[3~"},
		{name: key.NameUpArrow, want: "\x1b[A"},
		{name: key.NameUpArrow, appCursor: true, want: "\x1bOA"},
		{name: key.NameHome, want: "\x1b[H"},
		{name: key.NameHome, appCursor: true, want: "\x1bOH"},
		{name: key.NamePageDown, want: "\x1b[6~"},
		{mods: key.ModCtrl, name: "C", want: "\x03"},
		{mods: key.ModCtrl, name: "D", want: "\x04"},
		{mods: key.ModCtrl, name: key.NameLeftArrow, want: "\x1bb"},
	}
	for _, c := range cases {
		ev := key.Event{Name: c.name, Modifiers: c.mods, State: key.Press}
		act := translateKey(ev, c.appCursor, false, c.inAlt)
		if string(act.bytes) != c.want {
			t.Fatalf("%q (mods=%x app=%v) => %q, want %q", c.name, c.mods, c.appCursor, act.bytes, c.want)
		}
	}
	// 有选区时 Ctrl+C 应复制而非发送 SIGINT。
	ev := key.Event{Name: "C", Modifiers: key.ModCtrl, State: key.Press}
	if act := translateKey(ev, false, true, false); !act.copySel {
		t.Fatal("有选区时 Ctrl+C 应触发复制")
	}
	// Release 状态不产生输出。
	ev = key.Event{Name: key.NameReturn, State: key.Release}
	if act := translateKey(ev, false, false, false); len(act.bytes) != 0 {
		t.Fatal("Release 不应发送字节")
	}
}
