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
