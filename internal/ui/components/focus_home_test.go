package components

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	gio "gioui.org/layout"
	"gioui.org/widget"

	"db_ops_studio/internal/ui/theme"
)

// TestClickReturnsFocusToLastEditor 鼠标点过动作控件后，键盘焦点要回到最近持焦的
// 输入框。Gio 的 Clickable 在按下时抢焦点，旧实现只是在消费点击的那一帧把焦点清空，
// 于是工具栏的执行/停止/导出点一次之后 F5、Ctrl+Space 全无接收者，必须先再点一下
// 编辑器才恢复。归还对象由 KeepFocusHome 逐帧登记，所以两个输入框时归还有焦点的那个。
func TestClickReturnsFocusToLastEditor(t *testing.T) {
	h := newRouterHarness(t)
	var first, second widget.Editor
	clicks := 0
	btn := NewButton("执行", "", ButtonFilled)
	btn.OnClick = func() { clicks++ }

	// grant 在按钮的布局回调里发 FocusCmd，因为 FocusCmd 要求目标本帧已注册键盘输入。
	var grant event.Tag
	field := func(ed *widget.Editor) gio.Widget {
		return func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(theme.InputHeight)
			gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
			return SingleLineEditor(gtx, h.th, ed, "")
		}
	}
	layout := func(gtx gio.Context) {
		gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(field(&first)),
			gio.Rigid(field(&second)),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				if grant != nil {
					gtx.Execute(key.FocusCmd{Tag: grant})
				}
				return btn.Layout(gtx, h.th)
			}),
		)
	}

	grant = &first
	h.frame(layout)
	grant = &second
	h.frame(layout)
	if !h.router.Source().Focused(&second) {
		t.Fatal("用例失效：焦点命令没把键盘焦点交给第二个输入框")
	}
	if h.router.Source().Focused(&first) {
		t.Fatal("用例失效：焦点同时落在两个输入框上")
	}

	grant = nil
	// 按钮排在两行 28dp 输入框之下。
	h.click(f32.Pt(10, 70), layout)

	if clicks != 1 {
		t.Fatalf("鼠标点击未触发按钮: %d 次", clicks)
	}
	if !h.router.Source().Focused(&second) {
		t.Fatal("点击按钮后键盘焦点没有回到原输入框，F5 一类快捷键会无人接收")
	}
	if h.router.Source().Focused(&btn.click) {
		t.Fatal("点击按钮后焦点仍留在按钮上，回车会重复触发动作")
	}
	if h.router.Source().Focused(&first) {
		t.Fatal("焦点回到了早已失焦的输入框，而不是最近持焦的那个")
	}
}

// TestFocusHomeIgnoresUnfocusedEditors 归还目标只能是本帧真正持焦的输入框：输入框每帧
// 都会排队布局，无条件登记的话，排在持焦者之后的无关输入框会把目标刷掉。
func TestFocusHomeIgnoresUnfocusedEditors(t *testing.T) {
	h := newRouterHarness(t)
	var owner, bystander widget.Editor
	clicks := 0
	btn := NewButton("导出", "", ButtonTonal)
	btn.OnClick = func() { clicks++ }

	var grant event.Tag
	field := func(ed *widget.Editor) gio.Widget {
		return func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(theme.InputHeight)
			gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
			return SingleLineEditor(gtx, h.th, ed, "")
		}
	}
	layout := func(gtx gio.Context) {
		gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(field(&owner)),
			gio.Rigid(field(&bystander)),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				if grant != nil {
					gtx.Execute(key.FocusCmd{Tag: grant})
				}
				return btn.Layout(gtx, h.th)
			}),
		)
	}

	grant = &owner
	h.frame(layout)
	grant = nil
	h.frame(layout)
	// bystander 排在 owner 之后且从不持焦，不该改写归还目标。
	h.frame(layout)

	h.click(f32.Pt(10, 70), layout)
	if clicks != 1 {
		t.Fatalf("鼠标点击未触发按钮: %d 次", clicks)
	}
	if !h.router.Source().Focused(&owner) {
		t.Fatal("焦点没有回到持焦的输入框：要么根本没归还，要么被排在后面、从不持焦的 bystander 截走")
	}
}
