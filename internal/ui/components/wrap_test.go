package components

import (
	"image"
	"reflect"
	"testing"

	"gioui.org/f32"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/theme"
)

func TestPackRows(t *testing.T) {
	cases := []struct {
		name   string
		widths []int
		avail  int
		want   []int
	}{
		{"一行放得下", []int{10, 10, 10}, 40, []int{3}},
		{"刚好放满不再折", []int{10, 10, 10}, 30, []int{3}},
		{"放不下才断行", []int{10, 10, 10}, 25, []int{2, 1}},
		{"控件比一行还宽时独占一行", []int{50, 10}, 30, []int{1, 1}},
		{"额度未知时保持单行", []int{10, 10}, 0, []int{2}},
		{"没有控件也占一行", nil, 100, []int{0}},
	}
	for _, c := range cases {
		if got := PackRows(c.widths, c.avail); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: PackRows(%v, %d) = %v, want %v", c.name, c.widths, c.avail, got, c.want)
		}
	}
}

func TestPackRowsKeepsEveryControlAndFits(t *testing.T) {
	widths := []int{40, 7, 120, 33, 90, 12, 60, 120, 5, 88}
	for avail := 1; avail <= 700; avail++ {
		rows := PackRows(widths, avail)
		placed := 0
		for _, n := range rows {
			sum := 0
			for _, w := range widths[placed : placed+n] {
				sum += w
			}
			if n > 1 && sum > avail {
				t.Fatalf("avail=%d: 一行 %d 宽 %d 放不下", avail, n, sum)
			}
			placed += n
		}
		if placed != len(widths) {
			t.Fatalf("avail=%d: 只排了 %d/%d 个控件", avail, placed, len(widths))
		}
	}
}

func TestNaturalWidthsIgnoresParentConstraint(t *testing.T) {
	th := theme.New()
	var ops op.Ops
	gtx := gio.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	chip := NewChip("游标循环慢语句", "")
	long := NewChip("游标循环慢语句游标循环慢语句", "")
	widgets := []gio.Widget{
		func(gtx gio.Context) gio.Dimensions { return chip.Layout(gtx, th) },
		func(gtx gio.Context) gio.Dimensions { return long.Layout(gtx, th) },
	}
	// 父级只给 10px：量的仍是自然宽度，否则量出来全是下限值，折行判定就废了。
	gtx.Constraints = gio.Exact(image.Pt(10, 40))
	narrow := NaturalWidths(gtx, widgets)
	gtx.Constraints = gio.Exact(image.Pt(2000, 40))
	wide := NaturalWidths(gtx, widgets)
	if !reflect.DeepEqual(narrow, wide) {
		t.Fatalf("自然宽度随父约束变化: %v vs %v", narrow, wide)
	}
	if wide[0] <= 0 || wide[1] <= wide[0] {
		t.Fatalf("宽度不随文本增长: %v", wide)
	}
}

// TestNaturalWidthsDoNotStealClicks 用真实 Router 逐帧验证：折行判定要先量一遍宽度，
// 这一遍不能把鼠标的按下/抬起消费掉。判据不是「点击有没有生效」——落在哪一遍都算
// 生效——而是「生效的是不是真实排版那一遍」，所以按 op 流指针认路，不看事件源。
func TestNaturalWidthsDoNotStealClicks(t *testing.T) {
	h := newRouterHarness(t)
	chip := NewChip("滚屏", "")
	clicks, firedInMeasure, measuring := 0, 0, false
	chip.OnClick = func() {
		clicks++
		if measuring {
			firedInMeasure++
		}
	}
	widgets := []gio.Widget{
		func(gtx gio.Context) gio.Dimensions {
			measuring = gtx.Ops != &h.ops
			return chip.Layout(gtx, h.th)
		},
	}
	layout := func(gtx gio.Context) {
		NaturalWidths(gtx, widgets)
		widgets[0](gtx)
	}
	h.click(f32.Point{X: 10, Y: 11}, layout)
	if clicks != 1 {
		t.Fatalf("点击次数 = %d, want 1", clicks)
	}
	if firedInMeasure != 0 {
		t.Fatalf("有 %d 次点击落在测量那一遍，真实排版收不到", firedInMeasure)
	}
}

// TestNaturalWidthsDoNotDoubleToggle 是同一判定的另一侧：复选框被点一次只翻一次值，
// 而且不能翻在测量那一遍——量一次宽度就把勾选状态改了，界面上就是「点了没反应」。
func TestNaturalWidthsDoNotDoubleToggle(t *testing.T) {
	h := newRouterHarness(t)
	var state widget.Bool
	state.Value = true
	widgets := []gio.Widget{
		func(gtx gio.Context) gio.Dimensions {
			return material.CheckBox(h.th.Theme, &state, "滚屏").Layout(gtx)
		},
	}
	layout := func(gtx gio.Context) {
		before := state.Value
		if got := NaturalWidths(gtx, widgets)[0]; got <= 0 {
			h.t.Fatalf("复选框宽度 = %d", got)
		}
		if state.Value != before {
			h.t.Error("勾选值在测量那一遍被改了")
		}
		widgets[0](gtx)
	}
	h.click(f32.Point{X: 6, Y: 10}, layout)
	if state.Value {
		t.Fatal("一次点击没有改掉勾选值")
	}
}
