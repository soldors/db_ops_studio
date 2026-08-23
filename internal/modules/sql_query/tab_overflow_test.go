package sql_query

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// TestTabOverflowClosesOnOutsidePress 「显示所有页签」浮层打开时，
// 点击浮层以外区域（如编辑器区）必须收起。
func TestTabOverflowClosesOnOutsidePress(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := NewView()
	v.addPage()
	v.addPage()
	v.tabOverflowOpen = true

	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{},
	}
	th := theme.New()
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}

	frame() // 注册全区域按下监听

	pt := f32.Pt(700, 500) // 浮层以外的编辑器区域
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
		pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse},
	)
	frame()

	if v.tabOverflowOpen {
		t.Fatal("点击浮层外部后菜单未收起")
	}
}

// TestTabOverflowStaysOpenWhenNoPress 未发生按下时不自行收起。
func TestTabOverflowStaysOpenWhenNoPress(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := NewView()
	v.addPage()
	v.tabOverflowOpen = true

	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{},
	}
	th := theme.New()
	for i := 0; i < 3; i++ {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}
	if !v.tabOverflowOpen {
		t.Fatal("无按下时菜单不应自行收起")
	}
}
