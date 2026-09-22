package mssql_profiler

import (
	"image"
	"testing"

	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

func offscreenGtx(size image.Point) gio.Context {
	return gio.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: gio.Exact(size),
	}
}

// TestFilterPlanAlwaysFitsTheRow 是窄窗口重叠的回归闸门：实机在窗口 ≈1235px 时
// 「全库事件」下拉被行尾的「滚屏」复选框压住，最大化到 1920px 不复现。根因是写死
// 120dp 的下拉落成 Constraints.Min.X，而 Min 约束在空间不足时不收缩。
// 这里不钉死临界宽度（它随密度、字号与 DPI 移动），而是扫一遍宽度，要求每一行的
// 控件总宽都留在 Flexed(1) 真正拿到的额度里，且一个筛选项都不许丢。
func TestFilterPlanAlwaysFitsTheRow(t *testing.T) {
	v := NewView()
	th := theme.New()
	wrapped := 0
	for width := 700; width <= 2400; width += 10 {
		gtx := offscreenGtx(image.Pt(width, 900))
		plan := v.planFilters(gtx, th)
		if plan.avail <= 0 {
			t.Fatalf("width=%d: 可用宽度 %d 不是正数", width, plan.avail)
		}
		next := 0
		for i, n := range plan.rows {
			sum := 0
			for _, w := range plan.widths[next : next+n] {
				sum += w
			}
			if n > 1 && sum > plan.avail {
				t.Fatalf("width=%d: 第 %d 行 %d 个控件宽 %d, 额度只有 %d", width, i+1, n, sum, plan.avail)
			}
			next += n
		}
		if next != len(plan.widths) {
			t.Fatalf("width=%d: 分行只排了 %d/%d 个控件", width, next, len(plan.widths))
		}
		if len(plan.rows) > 1 {
			wrapped++
		}
	}
	if wrapped == 0 {
		t.Fatal("扫过 700~2400 都没折行，窄窗口仍会重叠")
	}
	// 行数是单调的：窗口变窄只会多折一行，不能来回跳。
	prev := 0
	for width := 2400; width >= 700; width -= 10 {
		gtx := offscreenGtx(image.Pt(width, 900))
		rows := len(v.planFilters(gtx, th).rows)
		if rows < prev {
			t.Fatalf("width=%d: 行数从 %d 掉到 %d，越窄反而越少折行", width, prev, rows)
		}
		prev = rows
	}
}

// TestFilterBandHeightFollowsRows 保证折行后色带跟着长高：Band 是固定高度的铺底，
// 高度不跟着行数算的话第二行会画到色带外，被下一块分区盖住。
func TestFilterBandHeightFollowsRows(t *testing.T) {
	v := NewView()
	th := theme.New()
	wide := v.layoutFilters(offscreenGtx(image.Pt(4000, 900)), th)
	narrow := v.layoutFilters(offscreenGtx(image.Pt(760, 900)), th)
	if want := int(theme.ButtonHeightMini + theme.Pad12); wide.Size.Y != want {
		t.Fatalf("宽窗口色带高 = %d, want %d", wide.Size.Y, want)
	}
	pitch := int(theme.InputHeight + filterRowGap)
	if delta := narrow.Size.Y - wide.Size.Y; delta <= 0 || delta%pitch != 0 {
		t.Fatalf("折行增量 = %d, 应为 %d 的整数倍", delta, pitch)
	}
}

// TestLayoutFiltersDoesNotFireClicks 保证折行多出来的那一遍测量不会误触发筛选：
// 没有人点击，回调一次都不该跑。
func TestLayoutFiltersDoesNotFireClicks(t *testing.T) {
	v := NewView()
	th := theme.New()
	clicks := 0
	v.OnlyErrors.OnClick = func() { clicks++ }
	v.DDL.OnClick = func() { clicks++ }
	for i := 0; i < 3; i++ {
		v.layoutFilters(offscreenGtx(image.Pt(1235, 900)), th)
	}
	if clicks != 0 {
		t.Fatalf("未点击却触发了筛选: %d 次", clicks)
	}
	// 折行的测量与真实排版共用同一份控件状态：下拉的写死宽度仍归原处。
	if v.TargetDB.Width != unit.Dp(120) {
		t.Fatalf("目标库宽度 = %v, want 120dp", v.TargetDB.Width)
	}
}
