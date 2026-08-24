package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	applayout "db_ops_studio/internal/ui/layout"
	"db_ops_studio/internal/ui/theme"
)

// buildTag 是交付构建的可见版本标记：显示在窗口标题末尾，
// 用于确认运行的是最新产物（每次交付手动递增）。
const buildTag = "20260824l"

func init() {
	// 让诊断日志（schema/oracle/editor）头部带上构建标记，
	// 便于核对日志确实来自最新产物而非旧进程。
	diagnostics.SetBuildTag(buildTag)
}

var startupLog *log.Logger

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
	initStartupLog()
	startupf("main.begin")
	defer func() {
		if recovered := recover(); recovered != nil {
			startupf("main.panic value=%v", recovered)
		}
	}()
	// Gio 窗口必须在 app.Main 事件循环内创建。
	// Windows 上 Gio 自动启用 Direct3D 11 硬件加速管线。
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				startupf("window.goroutine.panic value=%v", recovered)
			}
		}()
		startupf("window.goroutine.begin")
		// 在创建窗口之前恢复上次保存的全局偏好（浅色/深色主题），
		// 保证首帧即为目标配色。
		if s := config.LoadAppSettings(); s.Theme == config.ThemeLight {
			theme.UseLight()
			startupf("settings.theme=light")
		} else {
			theme.UseDark()
			startupf("settings.theme=dark")
		}
		// 在创建窗口之前先初始化主题（触发系统字体扫描），这样首帧可以立即
		// 渲染，避免窗口先显示出来再白屏一两秒。
		th := theme.New()
		startupf("theme.ready")

		w := new(app.Window)
		w.Option(
			app.Title("DB & Ops Studio 2026 "+buildTag),
			app.Size(unit.Dp(1180), unit.Dp(760)),
			app.MinSize(unit.Dp(960), unit.Dp(600)),
			app.Decorated(false), // 使用自绘 36px 标题栏与极简 Windows 三键
		)
		startupf("window.options.ready")
		if err := run(w, th); err != nil {
			startupf("run.error error=%q", err.Error())
			log.Print(err)
			return
		}
		startupf("run.done")
		os.Exit(0)
	}()
	startupf("app.main.enter")
	app.Main()
	startupf("app.main.return")
}

func run(w *app.Window, th *theme.Theme) error {
	startupf("run.begin")
	shell := applayout.NewShell()
	startupf("shell.ready")
	shell.SetInvalidate(w.Invalidate)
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
	firstFrame := true
	for {
		switch e := w.Event().(type) {
		case app.FrameEvent:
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
			w.Invalidate()
		case app.DestroyEvent:
			startupf("destroy error=%v", e.Err)
			return e.Err
		}
	}
}
