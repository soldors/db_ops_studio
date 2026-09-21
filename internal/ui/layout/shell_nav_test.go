package layout

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// navHarness 用真实的 input.Router 驱动 Shell，逐帧投递指针事件，验证「点击导航项
// 能否切换模块」。离屏 layout.Context 没有事件源，抓不到「某个视图的命中区盖住导航栏」
// 这类缺陷，所以交互回归必须走路由器。
type navHarness struct {
	t      *testing.T
	shell  *Shell
	th     *theme.Theme
	router input.Router
	ops    op.Ops
	ppd    float32
	step   time.Duration
}

func newNavHarness(t *testing.T) *navHarness {
	h := &navHarness{t: t, shell: NewShell(), th: theme.New()}
	scale := theme.CurrentUIScale() * theme.CurrentDensityFactor()
	if scale <= 0 {
		scale = 1
	}
	h.ppd = scale
	return h
}

// frame 复刻 app.window 的每帧顺序：先让布局消费上一帧路由来的事件，再把本帧的
// 命中区交给路由器。PxPerDp 传 1，因为 Shell.Layout 会再乘一次全局缩放/密度系数，
// 窗口像素尺寸按同一系数换算。
func (h *navHarness) frame() {
	h.ops.Reset()
	gtx := gio.Context{
		Ops:         &h.ops,
		Source:      h.router.Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: gio.Exact(image.Pt(int(1180*h.ppd), int(760*h.ppd))),
		Now:         time.Now().Add(h.step),
	}
	h.step += 16 * time.Millisecond
	h.shell.Layout(gtx, h.th)
	h.router.Frame(&h.ops)
}

// navCenterPx 返回第 i 个导航项中心的窗口像素坐标。设置项被 SpaceBetween 推到底部，
// 其余项从标题栏下方按 40dp 尺寸 + 6dp 间距依次排布。
func (h *navHarness) navCenterPx(i int) f32.Point {
	const winH = 760
	var ydp float32
	if i == int(ModuleSettings) {
		ydp = winH - float32(theme.StatusBarHeight) - float32(theme.Pad8) - float32(theme.NavItemSize)/2
	} else {
		ydp = float32(theme.TitleBarHeight) + float32(theme.Pad8) +
			float32(i)*(float32(theme.NavItemSize)+6) + float32(theme.NavItemSize)/2
	}
	return f32.Point{
		X: float32(theme.NavRailWidth) / 2 * h.ppd,
		Y: ydp * h.ppd,
	}
}

func (h *navHarness) queue(k pointer.Kind, p f32.Point, buttons pointer.Buttons) {
	h.router.Queue(pointer.Event{
		Kind:      k,
		Source:    pointer.Mouse,
		PointerID: 1,
		Time:      h.step,
		Buttons:   buttons,
		Position:  p,
	})
}

// moveTo 把光标移到第 i 个导航项中心，返回它是否进入了命中区。
func (h *navHarness) moveTo(i int) bool {
	h.queue(pointer.Move, h.navCenterPx(i), 0)
	h.frame()
	return h.shell.navClicks[i].Hovered()
}

// clickNav 走完整一次真实点击：移动进入 → 按下 → 抬起，每步单独成帧。
// input.Router 只接受 Move/Press/Release/Scroll，Enter/Leave 由它按命中区自行推导。
func (h *navHarness) clickNav(i int) {
	if !h.moveTo(i) {
		h.t.Fatalf("点击导航项 %d：光标未进入命中区，命中区被遮挡或几何假设失效", i)
	}
	p := h.navCenterPx(i)
	h.queue(pointer.Press, p, pointer.ButtonPrimary)
	h.frame()
	h.queue(pointer.Release, p, 0)
	// 抬起产生的点击在下一帧被 Shell 轮询消费。
	h.frame()
	h.frame()
}

// hoverMask 返回 8 个导航项的 hover 位图，用于失败时定位是哪一块命中区失聪。
func (s *Shell) hoverMask() string {
	var b [8]byte
	for i := range s.navClicks {
		if s.navClicks[i].Hovered() {
			b[i] = '1'
		} else {
			b[i] = '0'
		}
	}
	return string(b[:])
}

// TestNavItemsReachableFromEveryModule 守住「视图吞掉指针输入」这类缺陷：任何模块
// 处于激活状态时，8 个导航项都必须能被光标命中。表格等组件若把 event.Op 落在没有
// 裁剪的根区域上，就会以整窗面积盖住更先注册的导航栏，使界面看起来完全卡死。
func TestNavItemsReachableFromEveryModule(t *testing.T) {
	for m := ModuleHome; m <= ModuleSettings; m++ {
		h := newNavHarness(t)
		h.shell.Active = m
		h.frame()
		for i := 0; i < len(h.shell.navClicks); i++ {
			if !h.moveTo(i) {
				t.Errorf("激活模块 %d 时导航项 %d 无法命中，hover 掩码=%s", m, i, h.shell.hoverMask())
			}
		}
	}
}

// TestNavClickSwitchesModules 回归用户报告的「点 SQL跟踪后再点 Oracle跟踪就卡死」：
// 从任意模块出发，点击导航项都必须切换 Active。
func TestNavClickSwitchesModules(t *testing.T) {
	cases := []struct{ from, to ModuleID }{
		{ModuleHome, ModuleMSSQL},
		{ModuleMSSQL, ModuleOracle},
		{ModuleOracle, ModuleMSSQL},
		{ModuleMSSQL, ModuleHome},
		{ModuleOracle, ModuleSettings},
		{ModuleQuery, ModuleOracle},
	}
	for _, tc := range cases {
		h := newNavHarness(t)
		h.shell.Active = tc.from
		h.frame()

		h.clickNav(int(tc.to))

		if h.shell.Active != tc.to {
			t.Fatalf("起点=%d 点击导航项 %d：Active 仍为 %d，hover 掩码=%s，点击丢失",
				tc.from, tc.to, h.shell.Active, h.shell.hoverMask())
		}
	}
}

// TestNavClicksSurviveRepeatedSwitches 连续往返切换跟踪模块，命中区不得在某次切换后失聪。
func TestNavClicksSurviveRepeatedSwitches(t *testing.T) {
	h := newNavHarness(t)
	h.frame()
	for round := 0; round < 3; round++ {
		for _, id := range []ModuleID{ModuleMSSQL, ModuleOracle, ModuleHome} {
			h.clickNav(int(id))
			if h.shell.Active != id {
				t.Fatalf("第 %d 轮点击 %d 后 Active=%d，hover 掩码=%s",
					round, id, h.shell.Active, h.shell.hoverMask())
			}
		}
	}
}
