package components

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	gio "gioui.org/layout"
)

// pressEnter 投递一次完整的回车按下/抬起。主键盘回车在 Windows 上上报的是
// key.NameReturn（`app/os_windows.go` 的 VK_RETURN 分支），Clickable 过滤的正是它。
func (h *routerHarness) pressEnter(layout func(gio.Context)) {
	h.router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	h.frame(layout)
	h.router.Queue(key.Event{Name: key.NameReturn, State: key.Release})
	h.frame(layout)
	h.frame(layout)
}

// TestActionButtonPointerClickDoesNotStealKeyFocus 锁住动作控件的一条契约：
// 鼠标点过一次之后，回车不得再触发同一次点击。
//
// Gio 的 widget.Clickable 在鼠标按下时执行 key.FocusCmd 抢走键盘焦点，并把落在
// 焦点上的 Return/Space 折算成一次点击。SQL 编辑器里回车是内容键，于是「点新建
// 标签页 → 按回车」每按一次多建一个页签；工具栏的执行/停止/导出同理。
func TestActionButtonPointerClickDoesNotStealKeyFocus(t *testing.T) {
	t.Run("Chip", func(t *testing.T) {
		h := newRouterHarness(t)
		clicks := 0
		chip := NewChip("新建", "")
		chip.OnClick = func() { clicks++ }
		layout := func(gtx gio.Context) { chip.Layout(gtx, h.th) }

		h.click(f32.Pt(10, 13), layout)
		if clicks != 1 {
			t.Fatalf("鼠标点击未触发 Chip: %d 次", clicks)
		}
		if h.router.Source().Focused(&chip.click) {
			t.Fatal("鼠标点击让 Chip 抢走了键盘焦点，回车会被折算成第二次点击")
		}
		h.pressEnter(layout)
		if clicks != 1 {
			t.Fatalf("鼠标点击后回车又触发了 Chip: %d 次", clicks)
		}
	})

	t.Run("Button", func(t *testing.T) {
		h := newRouterHarness(t)
		clicks := 0
		btn := NewButton("执行", "", ButtonFilled)
		btn.OnClick = func() { clicks++ }
		layout := func(gtx gio.Context) { btn.Layout(gtx, h.th) }

		h.click(f32.Pt(10, 13), layout)
		if clicks != 1 {
			t.Fatalf("鼠标点击未触发 Button: %d 次", clicks)
		}
		if h.router.Source().Focused(&btn.click) {
			t.Fatal("鼠标点击让 Button 抢走了键盘焦点，回车会被折算成第二次点击")
		}
		h.pressEnter(layout)
		if clicks != 1 {
			t.Fatalf("鼠标点击后回车又触发了 Button: %d 次", clicks)
		}
	})
}

// TestActionButtonKeyboardActivationStillWorks 修复不能顺手废掉真正的键盘激活：
// 焦点经其它途径落到控件时，回车仍要能触发点击。
func TestActionButtonKeyboardActivationStillWorks(t *testing.T) {
	h := newRouterHarness(t)
	clicks := 0
	chip := NewChip("新建", "")
	chip.OnClick = func() { clicks++ }
	layout := func(gtx gio.Context) {
		gtx.Execute(key.FocusCmd{Tag: &chip.click})
		chip.Layout(gtx, h.th)
	}

	h.frame(layout)
	if !h.router.Source().Focused(&chip.click) {
		t.Fatal("用例失效：焦点命令未把键盘焦点交给 Chip")
	}
	h.pressEnter(layout)
	if clicks != 1 {
		t.Fatalf("焦点在控件上时回车应触发一次: %d 次", clicks)
	}
}
