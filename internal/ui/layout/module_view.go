package layout

import (
	"context"
	gio "gioui.org/layout"

	"db_ops_studio/internal/ui/theme"
)

// ModuleView 是 6 大模块统一视图接口。
// Phase 4 每个模块在 internal/modules/<module>/view.go 中实现该接口。
type ModuleView interface {
	Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions
}

type ShutdownView interface {
	Shutdown(context.Context) error
}

// MemoryView 由愿意在内存取证日志里报出自身体量的模块视图实现。
// 只在 UI 线程、每 2 秒被调一次，所以只许读模块自己的字段，且不能改动任何状态。
type MemoryView interface {
	MemoryReport() string
}
