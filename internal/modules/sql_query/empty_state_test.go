package sql_query

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/widget"

	"db_ops_studio/internal/ui/theme"
)

// 空态闸门：进入 SQL 查询不再自带页签，关掉最后一个页签也不再被自动补一个。
//
// 判据一律取「页签栏那一行扫不扫得到某个控件的命中点」，而不是只读 v.pages：
// 字段为 0 但屏幕上还画着一条页签/编辑器，正是要防的那种错。反过来，只用「扫不到」
// 做判据也不行——控件不再被布局时 gesture.Click 的悬停电平会留着（见 6.3.2），
// 所以负对照只用在**从没被划过**的控件上（如「显示所有标签」箭头），划过之后要验
// 「真的没了」就改看别的从没划过的控件。

const tabBarScanMaxY = float32(theme.TabBarHeight) - 4

// sweepTopBar 在页签栏那一行从左往右扫目标控件的命中点。x 上限按目标实际落点收窄：
// 负对照要把整行扫完，范围越宽越慢。
func (h *resultPanelHarness) sweepTopBar(click *widget.Clickable, xMax float32) (f32.Point, bool) {
	h.t.Helper()
	for y := float32(4); y <= tabBarScanMaxY; y += 2 {
		for x := float32(4); x <= xMax; x += 4 {
			if p := f32.Pt(x, y); h.hover(click, p) {
				return p, true
			}
		}
	}
	return f32.Point{}, false
}

// TestModuleOpensWithoutAnyTab 新建视图不带页签，且整模块布局不会偷偷补一页。
func TestModuleOpensWithoutAnyTab(t *testing.T) {
	if got := len(NewView().pages); got != 0 {
		t.Fatalf("NewView 自带 %d 个页签, want 0", got)
	}
	h := newQueryHarness(t, 0)
	if got := len(h.v.pages); got != 0 {
		t.Fatalf("布局两帧后页签数变成 %d, want 0（某条布局路径又在建页签）", got)
	}
	if got := len(h.v.pageChips); got != 0 {
		t.Fatalf("空态还留着 %d 个页签 chip", got)
	}
	// 箭头在空态里从没被划过，所以「扫不到」是真判据：它不该出现在页签栏右端。
	if _, ok := h.sweepTopBar(h.v.TabOverflow.Clicked(), float32(resultWinW)); ok {
		t.Fatalf("空态仍画出了「显示所有标签」按钮")
	}
	// 「+」必须还在，否则空态就是死路。
	if _, ok := h.sweepTopBar(h.v.NewTab.Clicked(), 600); !ok {
		t.Fatalf("空态里找不到「+」按钮的命中点")
	}
}

// TestPlusButtonReopensATabFromEmptyState 空态点「+」重新开一页，页签栏随之回到界面上。
func TestPlusButtonReopensATabFromEmptyState(t *testing.T) {
	h := newQueryHarness(t, 0)
	plus, ok := h.sweepTopBar(h.v.NewTab.Clicked(), 600)
	if !ok {
		t.Fatal("找不到「+」按钮的命中点")
	}
	h.clickAt(plus)
	if got := len(h.v.pages); got != 1 {
		t.Fatalf("点「+」后页签数 = %d, want 1", got)
	}
	if h.v.currentPage() == nil {
		t.Fatal("点「+」后 currentPage 仍为空")
	}
	// 页签回来了，「显示所有标签」也该重新可点（它此前从未划过，判据干净）。
	if _, ok := h.sweepTopBar(h.v.TabOverflow.Clicked(), float32(resultWinW)); !ok {
		t.Fatalf("新建页签后「显示所有标签」按钮没回到界面上")
	}
}

// TestClosingLastTabLeavesEmptyBackground 关掉唯一一个页签后停在空态，不再被补一页。
func TestClosingLastTabLeavesEmptyBackground(t *testing.T) {
	h := newQueryHarness(t, 1)
	page := h.v.currentPage()
	chip := h.v.pageChips[page.ID]
	if chip == nil {
		t.Fatal("起手页签没有对应的 chip")
	}
	closeAt, ok := h.sweepTopBar(chip.CloseClicked(), 600)
	if !ok {
		t.Fatal("找不到页签「×」的命中点，后面的负对照不成立")
	}
	h.clickAt(closeAt)
	if got := len(h.v.pages); got != 0 {
		t.Fatalf("关掉唯一一个页签后还剩 %d 页, want 0", got)
	}
	if _, alive := h.v.pageChips[page.ID]; alive {
		t.Fatalf("页签 %s 的 chip 没被回收", page.ID)
	}
	// 再跑几帧：任何一条布局路径偷偷补页，这里就会长大。
	h.frame()
	h.frame()
	if got := len(h.v.pages); got != 0 {
		t.Fatalf("空态下又长出 %d 个页签", got)
	}
	// 那个「×」已被划过，不能拿它的悬停电平判「不在了」；改看从未划过的箭头。
	if _, ok := h.sweepTopBar(h.v.TabOverflow.Clicked(), float32(resultWinW)); ok {
		t.Fatalf("关掉最后一个页签后「显示所有标签」按钮还画在页签栏上")
	}
	if _, ok := h.sweepTopBar(h.v.NewTab.Clicked(), 600); !ok {
		t.Fatalf("关掉最后一个页签后「+」也找不到了，用户无法回到工作台")
	}
}
