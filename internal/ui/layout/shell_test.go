package layout

import (
	"image"
	"strings"
	"testing"
	"time"

	gio "gioui.org/layout"
	"gioui.org/op"

	"db_ops_studio/internal/ui/theme"
	"db_ops_studio/internal/version"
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

// TestLayoutBarRowKeepsRightInfoAtEdge 回归：状态栏左侧状态与右侧运行信息
// 曾因 gio.Center 清空 Min.X + Flex SpaceBetween（间距依赖 mainMin，恒为 0）
// 粘连在状态栏中部。现结构要求左侧子项拿到「精确的剩余宽度」，从而把右侧
// 信息推到最右；若结构回退为两个 Rigid（或 SpaceBetween），左侧拿到的将是
// 松弛约束（Min.X == 0），本测试立即失败。
func TestLayoutBarRowKeepsRightInfoAtEdge(t *testing.T) {
	var ops op.Ops
	const rowW, rowH = 1000, 26
	gtx := gio.Context{
		Ops:         &ops,
		Now:         time.Now(),
		Constraints: gio.Constraints{Min: image.Pt(0, rowH), Max: image.Pt(rowW, rowH)},
	}

	var leftMin, leftMax image.Point
	dims := layoutBarRow(gtx,
		func(gtx gio.Context) gio.Dimensions {
			leftMin, leftMax = gtx.Constraints.Min, gtx.Constraints.Max
			return gio.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, rowH)}
		},
		func(gtx gio.Context) gio.Dimensions {
			// 右侧自然宽度 220：Rigid 先于 Flexed 测量，应拿到松弛约束。
			if gtx.Constraints.Min.X != 0 {
				t.Fatalf("right widget should get relaxed main constraints, got Min.X=%d", gtx.Constraints.Min.X)
			}
			return gio.Dimensions{Size: image.Pt(220, rowH)}
		},
	)

	if leftMin.X != rowW-220 || leftMax.X != rowW-220 {
		t.Fatalf("left widget should receive exact remaining width %d, got Min.X=%d Max.X=%d", rowW-220, leftMin.X, leftMax.X)
	}
	if dims.Size.X < rowW {
		t.Fatalf("row should report full width %d, got %d", rowW, dims.Size.X)
	}
}

func TestRuntimeInfoShowsApplicationVersion(t *testing.T) {
	s := &Shell{}
	got := s.runtimeInfoText(time.Now())
	if !strings.Contains(got, "版本 "+version.Current) {
		t.Fatalf("运行信息=%q，未显示应用版本 %q", got, version.Current)
	}
	if strings.Contains(got, "Go ") {
		t.Fatalf("运行信息仍显示 Go 版本：%q", got)
	}
}
