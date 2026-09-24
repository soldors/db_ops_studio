package mssql_profiler

import (
	"testing"

	"gioui.org/f32"

	"db_ops_studio/internal/ui/theme"
)

// 2026-09-24 实机报回：「sql 查询的高级筛选按钮，点击之后的下拉框，没有在按钮下方。
// 鼠标移出下拉框，点击其他位置不会消失，只有点击模糊搜索才会消失。」
// 附 1.13.0+ui 截图：面板贴在**窗口右沿**（盖住「导出」那一列），而「高级筛选」在它左边
// 两格的位置；点正文区它不动，点带子里的搜索框才关。
//
// 这三条与 6.6.1 那三条症状**不是同一个根因**，别当成 ActionMenu 那一条的复发：
// 这一份的收起区继承的是工具栏带子那层裁剪，所以「带子里点得动、带子以下点不动」——
// 用户看到的「只有点模糊搜索才消失」正是这个形状。下面按三条报回各钉一层。

// openAdvanced 真的点「高级筛选」把面板开起来，然后把指针移开。
func (h *toolbarHarness) openAdvanced() f32.Point {
	h.t.Helper()
	btn := h.reveal("高级筛选", h.v.Advanced.Clicked().Hovered)
	if !h.v.advancedOpen {
		h.click(btn)
	}
	if !h.v.advancedOpen {
		h.t.Fatalf("点「高级筛选」(%v) 没展开面板", btn)
	}
	idle := f32.Pt(200, 600)
	h.move(idle)
	if !h.v.advancedOpen {
		h.t.Fatal("指针一离开按钮面板就收起了，弹层根本没机会画出来")
	}
	return btn
}

// focusedField 报告三格里哪一格拿到了键盘焦点（0=没有）。用焦点而不是自报的矩形当判据：
// 焦点只有「那一格真的画在那儿、而且真接住了这次按下」才会出现。
func (h *toolbarHarness) focusedField() int {
	h.t.Helper()
	src := h.r.Source()
	switch {
	case src.Focused(&h.v.AdvancedApp.Editor):
		return 1
	case src.Focused(&h.v.AdvancedHost.Editor):
		return 2
	case src.Focused(&h.v.AdvancedDB.Editor):
		return 3
	}
	return 0
}

// findAdvancedField 在「按钮那一列、带子以下」找面板第一格输入框的命中点。
// 从右往左、从上往下扫，返回的是靠近该格**左上角**的一个点，后面的用例要在它左边再退几步。
//
// 每一发探针都可能因为「那里根本没有面板」而落进整窗收起区、把面板当场收起；那样
// 后面的探针就全在点空白，失败信息会指错方向。所以每轮先确认面板还开着，关了就地重开。
func (h *toolbarHarness) findAdvancedField(btn f32.Point) (f32.Point, bool) {
	h.t.Helper()
	for y := float32(theme.ToolbarHeight) + 2; y <= float32(theme.ToolbarHeight)+60; y += 5 {
		for dx := float32(30); dx >= -30; dx -= 5 {
			if !h.v.advancedOpen {
				h.click(btn)
				if !h.v.advancedOpen {
					h.t.Fatalf("探针扫到 (%.0f,%.0f) 时面板已经关了，点按钮也重不开——先查开关链路", btn.X, y)
				}
			}
			p := f32.Pt(btn.X+dx, y)
			h.click(p)
			if h.focusedField() == 1 {
				return p, true
			}
		}
	}
	return f32.Point{}, false
}

// revealIn 在给定矩形里从右往左、从上往下扫出一颗控件的命中点。
// 弹层里的位置由面板自己那套尺寸常量决定，写死坐标在别的缩放档下就扫不到（同一口径
// 见 export_menu_test.go 的 reveal，那里限死在工具栏那一条带子里）。
func (h *toolbarHarness) revealIn(name string, x0, x1, y0, y1 int, hovered func() bool) f32.Point {
	h.t.Helper()
	for y := y0; y <= y1; y += 4 {
		for x := x1; x >= x0; x -= 4 {
			p := f32.Pt(float32(x), float32(y))
			h.move(p)
			if hovered() {
				return p
			}
		}
	}
	h.t.Fatalf("区域 x∈[%d,%d] y∈[%d,%d] 扫不到「%s」的命中区", x0, x1, y0, y1, name)
	return f32.Point{}
}

// 报回的第一句：面板不在按钮下方。判据是「在按钮那一列、带子以下点一下，面板第一格
// 『程序名』真的接到焦点」——画在窗口右沿时，按钮那一列点下去只会点到正文网格。
func TestMSSQLAdvancedPanelSitsUnderItsButton(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	btn := h.openAdvanced()
	if h.focusedField() != 0 {
		t.Fatal("夹具刚开始「程序名」就带着焦点，后面的判据不作数")
	}
	field, ok := h.findAdvancedField(btn)
	if !ok {
		t.Fatalf("「高级筛选」按钮 (x=%.0f) 左右 ±30px、带子以下 2~60px 内点不到面板第一格「程序名」"+
			"——面板没画在按钮下方（报回的第一句）", btn.X)
	}
	if !v.advancedOpen {
		t.Fatalf("点面板自己的输入框 (%v) 把它收起了，字还没打就没了", field)
	}
	v.AdvancedApp.Editor.SetText("HIS6.exe")
	if v.AdvancedHost.Editor.Text() != "" || v.AdvancedDB.Editor.Text() != "" {
		t.Fatal("「程序名」那格的字串到了别格")
	}
}

// slideLeft 从一个**已经悬停**的点按 1px 往左退，退到悬停消失为止，返回最后一个还悬停的 x，
// 也就是那颗控件命中区的左沿。revealIn 的 4px 步长够找着控件，钉不住 12px 的内衬差。
func (h *toolbarHarness) slideLeft(hovered func() bool, from f32.Point, floor int) int {
	h.t.Helper()
	last := int(from.X)
	for x := int(from.X); x >= floor; x-- {
		h.move(f32.Pt(float32(x), from.Y))
		if !hovered() {
			return last
		}
		last = x
	}
	h.t.Fatalf("从 (%.0f,%.0f) 往左退到 x=%d 悬停都没消失，量不到命中区左沿", from.X, from.Y, floor)
	return 0
}

// 面板要与按钮**左边缘**对齐，不是「大概在那一片」。判据取卡片底部那颗「取消」：
// 它所在那一行用 SpaceBetween，所以它贴着卡片内容区的左沿，左沿 = 面板左沿 + 内衬 Pad12。
// 两次悬停扫描求差，能钉住「把按钮左边那格内衬也算进锚点」这一类错——旧算法多算了
// 复选框与按钮之间那 9dp，面板整体左偏 9px：肉眼看不出，但点上去就是不在按钮下面。
func TestMSSQLAdvancedPanelAlignsWithItsButtonLeftEdge(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	btn := h.openAdvanced()
	btnLeft := h.slideLeft(v.Advanced.Clicked().Hovered, btn, int(btn.X)-120)
	x0, x1 := btnLeft-40, btnLeft+120
	cancel := h.revealIn("取消", x0, x1, 150, 200, v.AdvancedCancel.Clicked().Hovered)
	cancelLeft := h.slideLeft(v.AdvancedCancel.Clicked().Hovered, cancel, btnLeft-20)
	if got, want := cancelLeft-btnLeft, int(theme.Pad12); got < want-1 || got > want+1 {
		t.Fatalf("「取消」的左沿比「高级筛选」的左沿靠右 %dpx，而卡片左内衬是 %dpx："+
			"面板没与按钮左边缘对齐（±1 是两次夹取的和）", got, want)
	}
}

// 报回的第二句：移出面板点别处不收起，只有点模糊搜索才收起。两个落点都要覆盖：
// 带子里的空白（旧实现**恰好**只有这一类收得掉）与带子以下的正文区（报回的那一类）。
func TestMSSQLAdvancedPanelDismissesOutsidePopup(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	for _, tc := range []struct {
		name string
		at   func() f32.Point
	}{
		{"工具栏带子里的空白", func() f32.Point { return f32.Pt(float32(menuWindow/2), 22) }},
		{"表格区（带子以下）", func() f32.Point { return f32.Pt(float32(menuWindow/2), 400) }},
	} {
		h.openAdvanced()
		before := v.advancedHostname
		p := tc.at()
		h.click(p)
		if v.advancedOpen {
			t.Fatalf("面板展开后点%s (%.0f,%.0f) 没有收起——正是报回的那句：只有点带子里的控件才关",
				tc.name, p.X, p.Y)
		}
		// 收起只是不收起了，不能顺带把没点「应用」的条件生效。
		if v.advancedHostname != before {
			t.Fatalf("点%s 收起面板却把筛选条件改了：(%q → %q)", tc.name, before, v.advancedHostname)
		}
	}
}

// 卡片自己的内衬与圆角缺口不该把面板收起：那圈内衬里没有控件，按下要是越过卡片就会
// 掉进整窗收起区，表现为「点面板自己的边也把它收起了」（与 ActionMenu 的 cardTag 同一
// 条不变量，见 action_menu.go）。
//
// 探针取底部那一行「取消」「应用」之间的空档：那里在卡片矩形之内、却不在任何控件上。
// 落点本身先用悬停反验一遍——不然探针其实点在按钮上，这条就变成恒绿的了。
func TestMSSQLAdvancedPanelCardPaddingKeepsItOpen(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	btn := h.openAdvanced()
	x0, x1 := int(btn.X)-120, int(btn.X)+200
	cancel := h.revealIn("取消", x0, x1, 150, 200, v.AdvancedCancel.Clicked().Hovered)
	pad := f32.Pt(cancel.X+20, cancel.Y)
	h.move(pad)
	if v.AdvancedCancel.Clicked().Hovered() || v.AdvancedApply.Clicked().Hovered() {
		t.Fatalf("探针 (%v) 还压在「取消/应用」某一颗上，测不到卡片内衬", pad)
	}
	if !v.advancedOpen {
		t.Fatal("只是把指针挪到面板内衬上，面板就收起了")
	}
	h.click(pad)
	if h.focusedField() != 0 {
		t.Fatalf("探针 (%v) 落在某一格输入框上了，测不到卡片内衬", pad)
	}
	if !v.advancedOpen {
		t.Fatalf("点面板自己的内衬 (%v) 把它收起了——卡片没有一块不透传的命中区", pad)
	}
	// 收起之外还不能顺手办事：点空档不该把没提交的条件生效。
	if v.advancedApplication != "" || v.advancedHostname != "" || v.advancedDatabase != "" {
		t.Fatalf("点面板内衬却触发了「应用」：%+v", v.filter())
	}
}

// 面板与导出菜单互斥：开一个必须收另一个，否则两份弹层叠在一起。
// 这条走的是视图自己写的 OnClick（view.go:243/255），不是靠收起区碰运气。
func TestMSSQLAdvancedPanelAndExportMenuAreMutuallyExclusive(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	btn := h.openAdvanced()
	export := h.revealExport()
	h.click(export)
	if v.advancedOpen {
		t.Fatal("点「导出」之后高级筛选面板还开着，两份弹层会叠在一起")
	}
	if !v.exportMenu.Open() {
		t.Fatal("点「导出」没展开菜单")
	}
	idle := f32.Pt(200, 600)
	h.move(idle)
	h.click(btn)
	if v.exportMenu.Open() {
		t.Fatal("点「高级筛选」之后导出菜单还开着")
	}
	if !v.advancedOpen {
		t.Fatal("点「高级筛选」没展开面板")
	}
}

// 面板里的两颗按钮必须真的办事：点「应用」把三格的条件生效并收起，点「取消」只收起、
// 不生效。这条钉的是弹层内的点击链路本身（按下要落到那颗按钮上），与上面几条不同源——
// 上面几条坏在收起区，这一条坏在卡片命中区压住内容、或者按钮压根没画出来。
// 落点用悬停扫出来，不写死坐标（同一口径见 revealIn）。
func TestMSSQLAdvancedPanelApplyAndCancelThroughClick(t *testing.T) {
	t.Run("应用", func(t *testing.T) {
		h := newToolbarHarness(t)
		v := h.v
		btn := h.openAdvanced()
		v.AdvancedApp.Editor.SetText("HIS6.exe")
		v.AdvancedDB.Editor.SetText("HIS")
		apply := h.revealIn("应用", int(btn.X)-40, int(btn.X)+200, 150, 200, v.AdvancedApply.Clicked().Hovered)
		h.click(apply)
		if v.advancedOpen {
			t.Fatalf("点「应用」(%v) 没收起面板", apply)
		}
		if got, want := v.advancedApplication, "HIS6.exe"; got != want {
			t.Fatalf("点「应用」没把「程序名」生效：got %q want %q——只关面板不办事", got, want)
		}
		if got, want := v.advancedDatabase, "HIS"; got != want {
			t.Fatalf("点「应用」没把「数据库名」生效：got %q want %q", got, want)
		}
		if f := v.filter(); f.Application != "HIS6.exe" || f.DatabaseFilter != "HIS" {
			t.Fatalf("条件没进筛选状态：%+v", f)
		}
	})
	t.Run("取消", func(t *testing.T) {
		h := newToolbarHarness(t)
		v := h.v
		btn := h.openAdvanced()
		v.AdvancedApp.Editor.SetText("HIS6.exe")
		cancel := h.revealIn("取消", int(btn.X)-120, int(btn.X)+120, 150, 200, v.AdvancedCancel.Clicked().Hovered)
		h.click(cancel)
		if v.advancedOpen {
			t.Fatalf("点「取消」(%v) 没收起面板", cancel)
		}
		if v.advancedApplication != "" || v.advancedDatabase != "" {
			t.Fatalf("点「取消」却把没提交的条件生效了：%q / %q", v.advancedApplication, v.advancedDatabase)
		}
	})
}

// advancedPanelX 的水平落点：与按钮左边缘对齐，但不得越出内容区右沿。
// 纯函数那一层钉的是「贴右沿时往回收」这条夹取，接线那一层由上面的行为用例钉
// （只测返回值、调用处把参数传错仍然全绿，是 6.6.1 记过的那个盲区）。
func TestAdvancedPanelXClampsToContent(t *testing.T) {
	panel := int(advancedPanelWidth)
	cases := []struct {
		name       string
		buttonLeft int
		content    int
		want       int
	}{
		{"常规：与按钮左沿齐平", 600, 1000, 600},
		{"按钮贴右沿：往回收，右边缘不出内容区", 900, 1000, 1000 - panel},
		{"更极端：仍不得为负", 1200, 1000, 1000 - panel},
		{"内容区比面板还窄：贴左而不是负数", 100, 200, 0},
	}
	for _, tc := range cases {
		if got := advancedPanelX(tc.buttonLeft, panel, tc.content); got != tc.want {
			t.Fatalf("%s: advancedPanelX(%d, %d, %d) = %d, want %d",
				tc.name, tc.buttonLeft, panel, tc.content, got, tc.want)
		}
	}
	if got := advancedPanelX(600, 1200, 1000); got < 0 {
		t.Fatalf("面板比内容区还宽时落点成了负数 %d，左边会被裁", got)
	}
}

// 面板宽度必须装得下它自己那三格输入框加两侧内衬，不能沿用导出菜单的 115dp。
func TestAdvancedPanelWidthFitsItsFields(t *testing.T) {
	min := int(advancedFieldWidth) + 2*int(theme.Pad12)
	if int(advancedPanelWidth) < min {
		t.Fatalf("面板宽 %vdp，装不下 %vdp 的输入框加两侧 %vdp 内衬（要 %vdp 起）",
			float32(advancedPanelWidth), float32(advancedFieldWidth), float32(theme.Pad12), min)
	}
}

// 卡片那块命中区要在铺内容**之前**就报出矩形（后 push 会盖在行与按钮之上、把它们全吞掉），
// 所以面板尺寸只能由常量推。这条钉的是那笔推导的收据：常量算出来的尺寸必须等于卡片这一帧
// 真的铺出来的尺寸。不然改一次行距、加一格控件，面板底部那一条就悄悄跑出了命中区，
// 上面那条「点内衬不收起」会在没人重跑的地方失效。
//
// 夹具的 PxPerDp 是 1，所以 dp 与 px 在这里同一个数（与 export_menu_test.go 同一口径）。
func TestAdvancedPanelHeightMatchesItsContent(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	h.openAdvanced()
	if v.advancedCardSize.X == 0 || v.advancedCardSize.Y == 0 {
		t.Fatal("面板这一帧没铺出尺寸，advancedCardSize 还是零值——推导没有收据")
	}
	if got, want := v.advancedCardSize.Y, int(advancedPanelHeight); got != want {
		t.Fatalf("常量推出面板高 %ddp，卡片实际铺出 %dpx：那块命中区已经盖不住内容了", want, got)
	}
	if got, want := v.advancedCardSize.X, int(advancedPanelWidth); got != want {
		t.Fatalf("常量推出面板宽 %ddp，卡片实际铺出 %dpx", want, got)
	}
}
