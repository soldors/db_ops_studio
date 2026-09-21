package components

import (
	"testing"

	"gioui.org/f32"
	gio "gioui.org/layout"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// TestSelectBoxTakesFocusFromEditor 验证下拉框展开期间键盘焦点从编辑器移走。
// 移不走就意味着输入法（IME）的组合串和候选提交会继续写进那个编辑器：
// 用户点着下拉框敲字，字符却出现在 SQL 文档里，即报告的「单选框输入法残留」。
func TestSelectBoxTakesFocusFromEditor(t *testing.T) {
	h := newRouterHarness(t)
	tf := &TextField{Placeholder: "host"}
	sb := NewSelectBox([]string{"MSSQL", "Oracle"}, "")
	sb.Width = unit.Dp(200)

	layout := func(gtx gio.Context) {
		gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return tf.Layout(gtx, h.th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return sb.Layout(gtx, h.th) }),
		)
	}

	rowMidY := func(row int) float32 { return float32(theme.InputHeight) * (float32(row) + 0.5) }
	editorPos := f32.Point{X: 100, Y: rowMidY(0)}
	boxPos := f32.Point{X: 100, Y: rowMidY(1)}

	h.frame(layout)
	h.click(editorPos, layout)
	if !h.router.Source().Focused(&tf.Editor) {
		t.Fatalf("点击输入框后编辑器未获得焦点，用例的几何假设已失效")
	}

	h.click(boxPos, layout)
	src := h.router.Source()
	if !src.Focused(&sb.focusTag) {
		t.Fatalf("下拉展开后焦点未移入 SelectBox：输入法的组合串会继续写进编辑器")
	}
	if src.Focused(&tf.Editor) {
		t.Fatalf("下拉展开后编辑器仍持有焦点")
	}

	// 点击下拉框以外的区域收起菜单：不再注册 focusTag，路由器应收回焦点。
	// （再次点击主区域会被自身的 pass-through dismiss 重新打开，是既有行为。）
	h.click(f32.Point{X: 500, Y: rowMidY(1)}, layout)
	src = h.router.Source()
	if sb.Open() {
		t.Fatalf("点击外部后下拉未收起")
	}
	if src.Focused(&sb.focusTag) {
		t.Fatalf("下拉收起后焦点仍留在 SelectBox 上")
	}
}
