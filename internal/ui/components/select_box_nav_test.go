package components

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// 下拉层的几何：主框 InputHeight 高，弹层紧贴其下，Card 内上下各 4dp 内边距，
// 选项行等高。行下标 i 的中线因此是 28+4+32i+16。
func optionMidY(row int) float32 {
	top := float32(theme.InputHeight) + float32(theme.Pad4)
	return top + float32(theme.DropdownRowHeight)*(float32(row)+0.5)
}

func keyboardSelectBox(th *theme.Theme) (*SelectBox, func(gio.Context)) {
	sb := NewSelectBox([]string{"MSSQL", "Oracle", "MySQL", "MariaDB", "SQLite"}, "")
	sb.Width = unit.Dp(200)
	sb.Selected = 0
	layout := func(gtx gio.Context) { sb.Layout(gtx, th) }
	return sb, layout
}

// TestSelectBoxArrowKeysMoveHighlightWithoutCommitting 锁住方向键的语义：
// 高亮行只是「看哪里」，Selected 才是「值」。按下去就逐个触发 OnChange 的话，
// 扫过一列连接名会把每个都连一遍。
func TestSelectBoxArrowKeysMoveHighlightWithoutCommitting(t *testing.T) {
	h := newRouterHarness(t)
	sb, layout := keyboardSelectBox(h.th)
	changes := 0
	sb.OnChange = func(i int) { changes++ }

	h.click(f32.Pt(100, 14), layout)
	if !sb.Open() {
		t.Fatal("点击主区域未展开下拉，用例的几何假设已失效")
	}
	if sb.Active() != 0 {
		t.Fatalf("展开时高亮应落在当前选中行: active=%d", sb.Active())
	}

	h.pressKey(key.NameDownArrow, layout)
	h.pressKey(key.NameDownArrow, layout)
	if sb.Active() != 2 {
		t.Fatalf("两次下键后高亮应在第 2 行: active=%d", sb.Active())
	}
	if sb.Selected != 0 || changes != 0 {
		t.Fatalf("移动高亮改变了值: selected=%d OnChange=%d 次", sb.Selected, changes)
	}

	h.pressKey(key.NameDownArrow, layout)
	if sb.Active() != 3 {
		t.Fatalf("第三次下键未继续移动: active=%d", sb.Active())
	}
	// 中间帧里高亮换过三次，落定只应发生一次。
	h.pressKey(key.NameReturn, layout)
	if sb.Selected != 3 || changes != 1 {
		t.Fatalf("回车未提交高亮行: selected=%d OnChange=%d 次", sb.Selected, changes)
	}
	if sb.Open() {
		t.Fatal("提交后下拉未收起")
	}
}

// TestSelectBoxCommitsOnEveryActivateKey Windows 主键盘回车上报 NameReturn，
// 小键盘与合成键上报 NameEnter，空格是第三档；三者都必须落定同一行。
func TestSelectBoxCommitsOnEveryActivateKey(t *testing.T) {
	for _, name := range []key.Name{key.NameReturn, key.NameEnter, key.NameSpace} {
		t.Run(string(name), func(t *testing.T) {
			h := newRouterHarness(t)
			sb, layout := keyboardSelectBox(h.th)
			changes := 0
			sb.OnChange = func(i int) { changes++ }

			h.click(f32.Pt(100, 14), layout)
			h.pressKey(name, layout)
			if sb.Selected != 0 || changes != 1 {
				t.Fatalf("%v 未提交当前高亮行: selected=%d OnChange=%d 次", name, sb.Selected, changes)
			}
			if sb.Open() {
				t.Fatalf("%v 提交后下拉未收起", name)
			}
		})
	}
}

// TestSelectBoxKeyboardClampsAtEdgesAndJumps 到端点不回头（菜单不循环是桌面惯例），
// Home/End 直接跳到首末行。
func TestSelectBoxKeyboardClampsAtEdgesAndJumps(t *testing.T) {
	h := newRouterHarness(t)
	sb, layout := keyboardSelectBox(h.th)

	h.click(f32.Pt(100, 14), layout)
	h.pressKey(key.NameUpArrow, layout)
	if sb.Active() != 0 {
		t.Fatalf("首行上键应停在原地: active=%d", sb.Active())
	}
	h.pressKey(key.NameEnd, layout)
	if sb.Active() != 4 {
		t.Fatalf("End 应跳到末行: active=%d", sb.Active())
	}
	h.pressKey(key.NameDownArrow, layout)
	h.pressKey(key.NameDownArrow, layout)
	if sb.Active() != 4 {
		t.Fatalf("末行下键应停在原地: active=%d", sb.Active())
	}
	h.pressKey(key.NameHome, layout)
	if sb.Active() != 0 {
		t.Fatalf("Home 应跳回首行: active=%d", sb.Active())
	}
}

// TestSelectBoxEscapeKeepsValue Esc 只负责收起，值必须保持按下的那一个。
func TestSelectBoxEscapeKeepsValue(t *testing.T) {
	h := newRouterHarness(t)
	sb, layout := keyboardSelectBox(h.th)
	changes := 0
	sb.OnChange = func(i int) { changes++ }

	h.click(f32.Pt(100, 14), layout)
	h.pressKey(key.NameDownArrow, layout)
	h.pressKey(key.NameEscape, layout)

	if sb.Open() {
		t.Fatal("Esc 未收起下拉")
	}
	if sb.Selected != 0 || changes != 0 {
		t.Fatalf("Esc 改掉了值: selected=%d OnChange=%d 次", sb.Selected, changes)
	}
	if h.router.Source().Focused(&sb.focusTag) {
		t.Fatal("收起后焦点仍留在 SelectBox 上，输入法会继续写进下拉框")
	}
}

// TestSelectBoxOpensAtCurrentSelection 展开即高亮当前值：光标什么都不按，
// 直接回车应当保持原值，而不是把第一项顶上去。
func TestSelectBoxOpensAtCurrentSelection(t *testing.T) {
	h := newRouterHarness(t)
	sb, layout := keyboardSelectBox(h.th)
	sb.Selected = 2
	changes := 0
	sb.OnChange = func(i int) { changes++ }

	h.click(f32.Pt(100, 14), layout)
	if sb.Active() != 2 {
		t.Fatalf("展开未高亮当前选中行: active=%d", sb.Active())
	}
	h.pressKey(key.NameReturn, layout)
	if sb.Selected != 2 || changes != 1 {
		t.Fatalf("原样回车改掉了值: selected=%d OnChange=%d 次", sb.Selected, changes)
	}
}

// TestSelectBoxPointerEnterMovesHighlight 鼠标与键盘共用一个高亮。判据是行自身
// 命中区的 Enter 上升沿：指针移入新的一行才改高亮；停在某行不动时不产事件，于是
// 键盘把高亮移走之后不会被鼠标停驻抢回来。
func TestSelectBoxPointerEnterMovesHighlight(t *testing.T) {
	h := newRouterHarness(t)
	sb, layout := keyboardSelectBox(h.th)

	h.click(f32.Pt(100, 14), layout)
	h.queue(pointer.Move, f32.Pt(100, optionMidY(3)), 0)
	h.frame(layout)
	h.frame(layout)
	if sb.Active() != 3 {
		t.Fatalf("指针移入第 3 行未改高亮: active=%d", sb.Active())
	}

	h.pressKey(key.NameDownArrow, layout)
	if sb.Active() != 4 {
		t.Fatalf("键盘未能把高亮从鼠标所在行移开: active=%d", sb.Active())
	}
	// 光标仍停在第 3 行：原地再投一次 Move 不得把高亮拽回去。
	h.queue(pointer.Move, f32.Pt(100, optionMidY(3)), 0)
	h.frame(layout)
	h.frame(layout)
	if sb.Active() != 4 {
		t.Fatalf("鼠标停驻把键盘高亮抢回了第 3 行: active=%d", sb.Active())
	}

	h.queue(pointer.Move, f32.Pt(100, optionMidY(1)), 0)
	h.frame(layout)
	h.frame(layout)
	if sb.Active() != 1 {
		t.Fatalf("指针移入第 1 行未改高亮: active=%d", sb.Active())
	}
}

// TestSelectBoxOptionClickStillCommits 下拉换成 layout.List 之后，行的命中区仍由
// 各行自己的 Clickable 登记，鼠标选择必须照旧落定，且下标就是数据下标。
func TestSelectBoxOptionClickStillCommits(t *testing.T) {
	h := newRouterHarness(t)
	sb, layout := keyboardSelectBox(h.th)
	changes := -1
	sb.OnChange = func(i int) { changes = i }

	h.click(f32.Pt(100, optionMidY(2)), layout)
	if sb.Open() {
		t.Fatal("第 2 行的位置命中了主区域，弹层几何与用例假设不符")
	}
	h.click(f32.Pt(100, 14), layout)
	if !sb.Open() {
		t.Fatal("主区域未展开下拉")
	}
	h.click(f32.Pt(100, optionMidY(2)), layout)
	if sb.Selected != 2 || changes != 2 {
		t.Fatalf("点击第 2 行未选中: selected=%d OnChange=%d", sb.Selected, changes)
	}
	if sb.Open() {
		t.Fatal("选中后下拉未收起")
	}
}

// TestSelectBoxPopupScrollsToRevealActiveRow 选项多于可视高度时列表必须滚动：
// 高亮行落在窗外就把它滚进来，且已经在窗内时不重新对齐（否则每按一次方向键
// 整列都会跳一下）。th.Viewport 未写时按「不限」处理，列表永远不滚。
func TestSelectBoxPopupScrollsToRevealActiveRow(t *testing.T) {
	h := newRouterHarness(t)
	sb := NewSelectBox([]string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"}, "")
	sb.Width = unit.Dp(200)
	layout := func(gtx gio.Context) { sb.Layout(gtx, h.th) }

	// 窗口 240px、状态栏 24px、弹层上方界面 132px → 弹层最多 84px，装得下 2 行半，
	// 12 行必须滚。
	h.th.Viewport = image.Pt(600, 240)
	h.click(f32.Pt(100, 14), layout)
	if sb.optionList.Position.First != 0 {
		t.Fatalf("刚展开就滚动了: first=%d", sb.optionList.Position.First)
	}
	if got := sb.optionList.Position.Count; got >= 12 {
		t.Fatalf("视口已给出却仍未收口: 本帧铺了 %d 行", got)
	}

	h.pressKey(key.NameEnd, layout)
	pos := sb.optionList.Position
	if !(pos.First <= 11 && 11 < pos.First+pos.Count) {
		t.Fatalf("末行高亮却不在可视区: first=%d count=%d", pos.First, pos.Count)
	}
	h.pressKey(key.NameUpArrow, layout)
	if sb.optionList.Position.First != pos.First {
		t.Fatalf("高亮仍在可视区内却重新对齐了: first=%d want=%d", sb.optionList.Position.First, pos.First)
	}

	// 负对照：视口未知（离屏夹具）时高度不限，12 行全部铺出，不该发生滚动。
	h2 := newRouterHarness(t)
	sb2 := NewSelectBox([]string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"}, "")
	sb2.Width = unit.Dp(200)
	layout2 := func(gtx gio.Context) { sb2.Layout(gtx, h2.th) }
	h2.click(f32.Pt(100, 14), layout2)
	h2.pressKey(key.NameEnd, layout2)
	if pos := sb2.optionList.Position; pos.First != 0 || pos.Count < 12 {
		t.Fatalf("视口未知时不该滚动或收口: first=%d count=%d", pos.First, pos.Count)
	}
}

func TestRevealRangeKeepsActiveRowVisible(t *testing.T) {
	cases := []struct {
		name                         string
		active, first, visible, want int
	}{
		{"already visible", 3, 0, 6, 0},
		{"scroll down by one", 6, 0, 6, 1},
		{"scroll to last", 11, 0, 6, 6},
		{"scroll up", 0, 5, 6, 0},
		{"jump far up", 1, 9, 6, 1},
		{"single row window", 5, 0, 1, 5},
		{"no highlight keeps position", -1, 4, 6, 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := revealRange(tc.active, tc.first, tc.visible); got != tc.want {
				t.Fatalf("revealRange(%d,%d,%d)=%d want=%d", tc.active, tc.first, tc.visible, got, tc.want)
			}
		})
	}
}
