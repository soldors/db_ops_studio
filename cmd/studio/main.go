package main

import (
	"log"
	"os"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/unit"

	applayout "db_ops_studio/internal/ui/layout"
	"db_ops_studio/internal/ui/theme"
)

func main() {
	// Gio 窗口必须在 app.Main 事件循环内创建。
	// Windows 上 Gio 自动启用 Direct3D 11 硬件加速管线。
	go func() {
		w := new(app.Window)
		w.Option(
			app.Title("DB & Ops Studio 2026"),
			app.Size(unit.Dp(1180), unit.Dp(760)),
			app.MinSize(unit.Dp(960), unit.Dp(600)),
			app.Decorated(false), // 使用自绘 36px 标题栏与极简 Windows 三键
		)
		if err := run(w); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

func run(w *app.Window) error {
	th := theme.New()
	shell := applayout.NewShell()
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
		}
	}

	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			shell.Layout(gtx, th)
			e.Frame(gtx.Ops)
		case app.ConfigEvent:
			shell.SetMaximized(e.Config.Mode == app.Maximized)
			w.Invalidate()
		case app.DestroyEvent:
			return e.Err
		}
	}
}
