package layout

import (
	"image"
	"testing"

	gio "gioui.org/layout"
	"gioui.org/op"

	"db_ops_studio/internal/ui/theme"
)

// TestShellLayoutSmoke 使用离屏 layout.Context 渲染 6 个模块视图，
// 用于捕获布局阶段 panic 与空尺寸回归。
func TestShellLayoutSmoke(t *testing.T) {
	th := theme.New()
	shell := NewShell()
	var ops op.Ops

	gtx := gio.Context{
		Ops:         &ops,
		Constraints: gio.Exact(image.Pt(1180, 760)),
	}

	for _, id := range []ModuleID{
		ModuleMSSQL, ModuleOracle, ModuleQuery, ModuleAPI, ModuleSSH, ModuleSettings,
	} {
		shell.Active = id
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("module %d layout panic: %v", id, r)
				}
			}()
			dims := shell.Layout(gtx, th)
			if dims.Size.X <= 0 || dims.Size.Y <= 0 {
				t.Fatalf("module %d returned empty dimensions: %v", id, dims.Size)
			}
		}()
	}
}
