package main

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/modules/ssh_terminal"
	applayout "db_ops_studio/internal/ui/layout"
	"db_ops_studio/internal/ui/theme"
	"db_ops_studio/internal/version"
)

func init() {
	// 让诊断日志（schema/oracle/editor）头部带上构建标记，
	// 便于核对日志确实来自最新产物而非旧进程。
	diagnostics.SetBuildTag(version.Current)
}

var startupLog *log.Logger

type redrawCoalescer struct {
	pending atomic.Bool
	wake    func()
}

func (c *redrawCoalescer) Request() {
	if c == nil || c.wake == nil {
		return
	}
	if c.pending.CompareAndSwap(false, true) {
		c.wake()
	}
}

func (c *redrawCoalescer) Consume() {
	if c != nil {
		c.pending.Store(false)
	}
}

func initStartupLog() {
	paths := []string{filepath.Join(os.TempDir(), "DBOpsStudio2026", "startup.log")}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		paths = append([]string{filepath.Join(dir, "DBOpsStudio2026", "startup.log")}, paths...)
	}
	for _, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			continue
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			continue
		}
		startupLog = log.New(f, "", log.LstdFlags|log.Lmicroseconds)
		startupLog.Printf("--- startup session %s ---", time.Now().Format(time.RFC3339Nano))
		startupLog.Printf("log.path=%s", path)
		startupLog.Printf("picker.log.path=%s", diagnostics.PickerLogPath())
		startupLog.Printf("go=%s os=%s arch=%s args=%q", runtime.Version(), runtime.GOOS, runtime.GOARCH, os.Args)
		return
	}
	startupLog = log.New(io.Discard, "", 0)
}

func startupf(format string, args ...any) {
	if startupLog != nil {
		startupLog.Printf(format, args...)
	}
}

func main() {
	if ssh_terminal.IsLocalFolderPickerProcess(os.Args[1:]) {
		diagnostics.Pickerf("process.begin role=folder_picker exe=%q args=%q", os.Args[0], os.Args[1:])
		os.Exit(ssh_terminal.RunLocalFolderPickerProcess())
	}
	initStartupLog()
	// Create picker.log at startup so a missing file also reveals that the
	// running executable is older than the diagnostic build.
	diagnostics.Pickerf("process.begin role=gui exe=%q args=%q", os.Args[0], os.Args[1:])
	startupf("main.begin")
	defer func() {
		if recovered := recover(); recovered != nil {
			startupf("main.panic value=%v", recovered)
		}
	}()
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				startupf("window.goroutine.panic value=%v stack=%s", recovered, debug.Stack())
				os.Exit(1)
			}
		}()
		startupf("window.goroutine.begin")
		// 在创建窗口之前恢复上次保存的全局偏好，保证首帧即为目标配色与编辑器默认值。
		prefs := config.LoadAppSettings().WithDefaults()
		mode := theme.ModeDark
		if prefs.Theme == config.ThemeLight {
			mode = theme.ModeLight
		}
		theme.ApplyPreferences(mode, prefs.Accent, prefs.UIScale, prefs.Density, prefs.EditorFont, prefs.EditorFontSize, prefs.EffectiveEditorAutoIndent(), prefs.EditorWordWrap)
		startupf("settings.theme=%s accent=%s scale=%.2f density=%s", prefs.EffectiveTheme(), prefs.EffectiveAccent(), prefs.EffectiveUIScale(), prefs.EffectiveDensity())
		w := new(app.Window)
		w.Option(
			app.Title("DB & Ops Studio "+version.Current),
			app.Size(unit.Dp(1180), unit.Dp(760)),
			app.MinSize(unit.Dp(960), unit.Dp(600)),
			app.Decorated(false), // 使用自绘 36px 标题栏与极简 Windows 三键
		)
		startupf("window.options.ready")
		if err := run(w); err != nil {
			startupf("run.error error=%q", err.Error())
			log.Print(err)
			os.Exit(1)
		}
		startupf("run.done")
		// Gio's Windows osMain blocks forever. Cleanup runs inside run before exit.
		os.Exit(0)
	}()
	startupf("app.main.enter")
	app.Main()
	startupf("app.main.return")
}

func run(w *app.Window) error {
	startupf("run.begin")
	shell := applayout.NewShell()
	// 只有真实运行的程序才允许把堆画像写进 %APPDATA%：测试与 cmd/themecheck 会造出
	// 一批 Shell，采样器逐个落盘会变成往用户目录丢文件。
	shell.EnableHeapProfiles()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shell.Shutdown(ctx); err != nil {
			startupf("shutdown.error error=%q", err.Error())
		}
	}()
	startupf("shell.ready")
	redraw := &redrawCoalescer{wake: w.Invalidate}
	shell.SetInvalidate(redraw.Request)
	shell.OnWindowAction = func(kind string) {
		switch kind {
		case "min":
			w.Perform(system.ActionMinimize)
		case "max":
			w.Perform(system.ActionMaximize)
		case "unmax":
			w.Perform(system.ActionUnmaximize)
		case "close":
			w.Perform(system.ActionClose)
		case "close-confirmed":
			w.Perform(system.ActionClose)
		}
	}

	var ops op.Ops
	var th *theme.Theme
	firstFrame := true
	for {
		switch e := w.Event().(type) {
		case app.FrameEvent:
			// Clear before draining state so a concurrent post always wakes a
			// subsequent frame; clearing after submission could lose that wakeup.
			redraw.Consume()
			// Gio requires system font discovery after the window/app backend has
			// been initialized. Creating the shaper before the first window event
			// produces fallback glyphs with advance but no drawable outlines.
			if th == nil {
				th = theme.New()
				startupf("theme.ready after_first_frame")
			}
			frameStarted := time.Now()
			if firstFrame {
				startupf("first.frame size=%v", e.Size)
				firstFrame = false
			}
			gtx := app.NewContext(&ops, e)
			layoutStarted := time.Now()
			shell.Layout(gtx, th)
			startupf("frame.layout.done elapsed_ms=%d", time.Since(layoutStarted).Milliseconds())
			frameSubmitStarted := time.Now()
			e.Frame(gtx.Ops)
			startupf("frame.submit.done elapsed_ms=%d total_ms=%d", time.Since(frameSubmitStarted).Milliseconds(), time.Since(frameStarted).Milliseconds())
		case app.ConfigEvent:
			shell.SetMaximized(e.Config.Mode == app.Maximized)
			redraw.Request()
		case app.DestroyEvent:
			startupf("destroy error=%v", e.Err)
			return e.Err
		}
	}
}
