package main

import (
	"context"
	"log"
	"os"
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

func startupf(format string, args ...any) {
	diagnostics.Startupf(format, args...)
}

// shutdownBudget 是退出时整条清理链的总预算。原来写死 5 秒，而 SSH 每页 Stop 最多
// 2 秒且逐页串行，开两页就可能把预算吃光——此时 shell.Shutdown 在 ctx.Done() 上直接
// 返回，剩下的模块一个都不关。SSH 改成并行停机后按「Oracle 3 秒 + SSH 单页 2 秒 +
// 余量」取 8 秒。这是「窗口已经没了、进程最多再留 8 秒」的上限，不是预期耗时。
const shutdownBudget = 8 * time.Second

func main() {
	// 日志目录要在任何一份日志落笔之前定下来：八份诊断日志都在第一份 logger 的
	// sync.Once 里记住路径，晚一步设置就只能改到剩下的那几份。目录选择器子进程读
	// 的是同一份偏好，所以父子两边解析到同一个 picker.log。
	startupSettings := config.LoadAppSettings()
	diagnostics.SetLogDir(startupSettings.EffectiveLogDir())
	// API 调试日志那一档在调用点判，所以这里只是把偏好搬进进程内真值；
	// 设置页改它不需要重启。
	diagnostics.SetAPIDebugLog(startupSettings.APIDebugLog)
	if ssh_terminal.IsLocalFolderPickerProcess(os.Args[1:]) {
		diagnostics.Pickerf("process.begin role=folder_picker exe=%q args=%q", os.Args[0], os.Args[1:])
		os.Exit(ssh_terminal.RunLocalFolderPickerProcess())
	}
	if ssh_terminal.IsLocalSavePickerProcess(os.Args[1:]) {
		diagnostics.Pickerf("process.begin role=save_picker exe=%q args=%q", os.Args[0], os.Args[1:])
		os.Exit(ssh_terminal.RunLocalSavePickerProcess())
	}
	diagnostics.InitStartupLog()
	startupf("go=%s os=%s arch=%s args=%q", runtime.Version(), runtime.GOOS, runtime.GOARCH, os.Args)
	// 先认领共享配置的写入权，再创建窗口：本地目录选择器子进程在上面已经 return 掉了，
	// 它不写这批文件，也不该来抢这把锁。判据本身不阻塞、不失败——拿不到锁只是把
	// 本进程的「保存」拦下来（见 internal/config/shared_config.go）。
	sharedConfigOwner := config.AcquireSharedConfig()
	startupf("instance.shared_config owner=%v", sharedConfigOwner)
	if !sharedConfigOwner {
		// 这一行是「为什么这个窗口存不上」的现场证据：状态栏那一截提示与保存时的
		// 报错都只说当前状态，日志要能回溯到「第二个实例是哪一刻起来的」。
		diagnostics.Runtimef("instance.shared_config_denied exe=%q pid=%d", os.Args[0], os.Getpid())
	}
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
	shell.SetSharedConfigWritable(config.SharedConfigWritable)
	defer config.ReleaseSharedConfig()
	// 只有真实运行的程序才允许把堆画像写进 %APPDATA%：测试与 cmd/themecheck 会造出
	// 一批 Shell，采样器逐个落盘会变成往用户目录丢文件。
	shell.EnableHeapProfiles()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownBudget)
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
