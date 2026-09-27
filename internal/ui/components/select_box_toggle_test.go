package components

import "testing"

// 点主选择框是「切换」：展开状态下再点必须收起。展开那一下同时命中了透传的整窗收起区
// （它盖在工具栏带子之上、与主框重叠），如果收起区抢先 Close，随后读 s.click.Clicked()
// 时 open 已经是 false，就会走「未开→开」把弹层又弹回来——收起那条分支永远走不到。
func TestSelectBoxClickHeaderTogglesClosed(t *testing.T) {
	h := newRouterHarness(t)
	f := newDismissFixture(h.th)
	h.frame(f.layout)
	f.open(t, h)
	if !f.box.Open() {
		t.Fatal("前置失败：下拉没展开")
	}
	h.click(f.boxCenter(), f.layout)
	if f.box.Open() {
		t.Fatal("再次点击主选择框没收起下拉（关了又开，切换失效）")
	}
}

// 正对照：收起状态下点主框仍然展开，且能连点两下走完「开→关→开」，证明切换没被改成
// 只开不关或只关不开。
func TestSelectBoxHeaderClickOpensAfterClose(t *testing.T) {
	h := newRouterHarness(t)
	f := newDismissFixture(h.th)
	h.frame(f.layout)
	box := f.boxCenter()
	f.open(t, h)
	h.click(box, f.layout) // 关
	if f.box.Open() {
		t.Fatal("第二次点击应收起下拉")
	}
	h.click(box, f.layout) // 再开
	if !f.box.Open() {
		t.Fatal("第三次点击应重新展开下拉")
	}
}
