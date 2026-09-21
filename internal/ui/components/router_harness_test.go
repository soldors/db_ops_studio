package components

import (
	"image"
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

// routerHarness 用真实 input.Router 逐帧驱动组件布局。离屏 layout.Context
// 没有事件源，抓不到焦点转移，也走不完拖拽手势，所以交互层回归都必须经这里。
type routerHarness struct {
	t      *testing.T
	router input.Router
	ops    op.Ops
	step   time.Duration
	th     *theme.Theme
	size   image.Point
}

func newRouterHarness(t *testing.T) *routerHarness {
	return &routerHarness{t: t, th: theme.New(), size: image.Pt(600, 240)}
}

func (h *routerHarness) frame(layout func(gio.Context)) {
	h.ops.Reset()
	gtx := gio.Context{
		Ops:         &h.ops,
		Source:      h.router.Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: gio.Exact(h.size),
		Now:         time.Now().Add(h.step),
	}
	h.step += 16 * time.Millisecond
	layout(gtx)
	h.router.Frame(&h.ops)
}

func (h *routerHarness) queue(k pointer.Kind, p f32.Point, buttons pointer.Buttons) {
	h.router.Queue(pointer.Event{
		Kind:      k,
		Source:    pointer.Mouse,
		PointerID: 1,
		Time:      h.step,
		Buttons:   buttons,
		Position:  p,
	})
}

// click 在目标点按下并抬起，随后的空帧让被点控件有机会执行 FocusCmd。
func (h *routerHarness) click(p f32.Point, layout func(gio.Context)) {
	h.queue(pointer.Move, p, 0)
	h.frame(layout)
	h.queue(pointer.Press, p, pointer.ButtonPrimary)
	h.frame(layout)
	h.queue(pointer.Release, p, 0)
	h.frame(layout)
	h.frame(layout)
}

// pressKey 投递一次按下/抬起。主键盘回车上报 key.NameReturn，小键盘与合成键
// 上报 key.NameEnter，控件必须两者都收。
func (h *routerHarness) pressKey(name key.Name, layout func(gio.Context)) {
	h.router.Queue(key.Event{Name: name, State: key.Press})
	h.frame(layout)
	h.router.Queue(key.Event{Name: name, State: key.Release})
	h.frame(layout)
}

// dragHorizontal 在 y 高度上从 fromX 按下、水平拖到 toX 后抬起。
// 中间必须投递过渡点，否则手势会被判定为单击而不会产生 Drag 事件。
func (h *routerHarness) dragHorizontal(fromX, toX, y float32, layout func(gio.Context)) {
	const steps = 4
	h.queue(pointer.Move, f32.Point{X: fromX, Y: y}, 0)
	h.frame(layout)
	h.queue(pointer.Press, f32.Point{X: fromX, Y: y}, pointer.ButtonPrimary)
	h.frame(layout)
	for i := 1; i <= steps; i++ {
		x := fromX + (toX-fromX)*float32(i)/steps
		h.queue(pointer.Move, f32.Point{X: x, Y: y}, pointer.ButtonPrimary)
		h.frame(layout)
	}
	h.queue(pointer.Release, f32.Point{X: toX, Y: y}, 0)
	h.frame(layout)
}
