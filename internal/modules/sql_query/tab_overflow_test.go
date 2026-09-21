package sql_query

import (
	"fmt"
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

// TestTabOverflowItemClickIsNotBlockedByDismissTarget 菜单项位于全屏关闭
// 监听之上时，点击第一项仍应切换页签，而不是只触发外部关闭。
func TestTabOverflowItemClickIsNotBlockedByDismissTarget(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := NewView()
	v.addPage()
	v.addPage()
	// Page IDs are time-based in production and can collide on the coarse test
	// clock. Give this interaction test stable IDs so it only exercises input
	// routing and not page identity generation.
	for i, page := range v.pages {
		oldID := page.ID
		page.ID = fmt.Sprintf("test-page-%d", i)
		if chip := v.pageChips[oldID]; chip != nil {
			delete(v.pageChips, oldID)
			v.pageChips[page.ID] = chip
		}
	}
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

	frame()
	// The overflow card hangs below the 36dp tab band, so its rows start at
	// y≈36 and each is ~27dp tall: the second row spans roughly 90..117 for
	// this viewport. The first row is the currently active page and would
	// correctly leave the active index unchanged.
	pt := f32.Pt(970, 100)
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
		pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse},
	)
	frame()

	if v.activePage != 2 {
		t.Fatalf("菜单项点击后 activePage = %d, want 2", v.activePage)
	}
	if v.tabOverflowOpen {
		t.Fatal("菜单项点击后仍保持打开")
	}
}
