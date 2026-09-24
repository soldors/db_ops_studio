package mssql_profiler

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/widget"

	"db_ops_studio/internal/ui/theme"
)

// 2026-09-25 实机二次报回：「按钮的背景还是没去掉，再排查一下」。
//
// 组件层那四条闸门（`components/checkbox_focus_test.go`）驱动的是颗**孤立的**勾选框，跟它长在
// 哪一带里无关；而用户截图里那颗「滚屏」是**筛选带的行尾**（`view.go:739` 的 `gio.Rigid(plan.check)`，
// 由 `layoutFilters` 排在 `Band` 里），顶部工具栏那颗「本机」又在另一带（`view.go:467`）。
// 这一条走真实视图端到端：指针移进命中区、按下、松开，再问路由器焦点到底在谁身上——
// 「封装里归还了」与「屏幕上这一格真没焦点」之间隔着一整条带子接线，只有真视图量得到。
//
// 顺带排掉一个看着像根因的东西：`planFilters` 同一帧里把那颗勾选框排版**两遍**（先
// `components.NaturalWidths` 量宽、再真的画），会不会归还命令落在被丢弃的那一遍里？
// 不会——`NaturalWidths` 走的是 `gtx.Disabled()`（`wrap.go:22`），禁用上下文里事件不投递、
// 命令也不执行，所以那两遍里只有真排版那一遍会翻值、会抢焦点、也才会归还。
//
// 指针**不挪开**：用户报的正是「按下去、取消勾选、手还没离开那一格」那一刻的画面。悬停与持焦在
// vendored material 里是同一条判据（`checkbox.go:38`），所以这个形状既最接近报回现场，
// 也钉住了「归还焦点之后那一圈到底还画不画」这一句。
func TestToolbarScrollCheckboxDoesNotKeepFocus(t *testing.T) {
	h := newToolbarHarness(t)
	h.clickAndCheckNoFocus("滚屏", h.v.AutoScroll.Hovered, &h.v.AutoScroll)
}

func TestToolbarLocalMachineCheckboxDoesNotKeepFocus(t *testing.T) {
	h := newToolbarHarness(t)
	h.clickAndCheckNoFocus("本机", h.v.LocalOnly.Hovered, &h.v.LocalOnly)
}

// clickAndCheckNoFocus 点一下那颗勾选框，断言两件事：值真的翻了（点着了），
// 且点击之后焦点**没有**留在它身上（留着就是那一圈背景的成因）。
func (h *toolbarHarness) clickAndCheckNoFocus(name string, hovered func() bool, b *widget.Bool) {
	h.t.Helper()
	p := h.revealInBands(name, hovered)
	before := b.Value
	h.click(p)
	if !hovered() {
		h.t.Fatalf("点完之后指针已不在「%s」上（%v），这一条测的就不是用户那一刻的画面", name, p)
	}
	if b.Value == before {
		h.t.Fatalf("点「%s」(%v) 之后值没翻（前后都是 %v）：根本没点着，焦点断言不作数", name, p, before)
	}
	if h.gtx.Focused(b) {
		h.t.Errorf("点完「%s」之后焦点仍留在勾选框上——material 把持焦当悬停画（checkbox.go:38），那一圈背景就是这么来的", name)
	}
}

// revealInBands 从窗口右沿逐格扫到正文上方，扫出那颗勾选框真正点得着的落点。
//
// 不复用 `reveal`：那一颗「滚屏」不住顶部工具栏带里，它在**筛选带**的行尾
// （`view.go:739` 的 `gio.Rigid(plan.check)`，由 `layoutFilters` 排在 `Band` 里），
// 纵向落在顶部带以下。落点也不能写死：色带高度按筛选项是否折行变（`planFilters`
// 里每多一行加一档），行宽又跟着字号走。扫不到直接 fatal，不留假绿的余地。
func (h *toolbarHarness) revealInBands(name string, hovered func() bool) f32.Point {
	h.t.Helper()
	for y := 10; y <= 260; y += 6 {
		for x := menuWindow - int(theme.Pad12) - 2; x >= 40; x -= 6 {
			p := f32.Pt(float32(x), float32(y))
			h.move(p)
			if hovered() {
				return p
			}
		}
	}
	h.t.Fatalf("整窗右半扫不到「%s」的命中区（y∈[10,260]、x∈[40,%d]）：它没进布局，或者根本点不着", name, menuWindow-int(theme.Pad12))
	return f32.Point{}
}
