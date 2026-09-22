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

// TestPlanFiltersCachesMeasurement 钉住测量缓存。流式跟踪页每秒重排三十帧，
// 输入没变就不许再把 11 个控件按无限宽度量一遍——那正是本轮加给页面的每帧开销。
// 另一半同样重要：任何会改变自然宽度或可用额度的输入都必须让缓存失效，否则
// 窗口拉窄、chip 改名后仍按旧分行排版，又回到下拉被复选框压住的老问题。
func TestPlanFiltersCachesMeasurement(t *testing.T) {
	v := NewView()
	th := theme.New()
	gtx := offscreenGtx(image.Pt(1235, 900))

	plan := v.planFilters(gtx, th)
	if v.wrapMeasures != 1 {
		t.Fatalf("首次排布重量了 %d 次，应为 1 次", v.wrapMeasures)
	}
	for i := 0; i < 5; i++ {
		v.layoutFilters(gtx, th)
	}
	if v.wrapMeasures != 1 {
		t.Fatalf("输入未变却重量了 %d 次", v.wrapMeasures-1)
	}
	if again := v.planFilters(gtx, th); len(again.rows) != len(plan.rows) || again.height != plan.height {
		t.Fatalf("缓存命中却换了方案：%v/%v → %v/%v", plan.rows, plan.height, again.rows, again.height)
	}

	steps := []struct {
		name   string
		mutate func()
	}{
		{"筛选项改名", func() { v.OnlyErrors.Label = "仅看报错（含死锁）" }},
		{"目标库文本变长", func() {
			v.TargetDB.Options = append(v.TargetDB.Options, "核心-账务库只读副本")
			v.TargetDB.Selected = len(v.TargetDB.Options) - 1
		}},
	}
	for _, step := range steps {
		before := v.wrapMeasures
		step.mutate()
		v.planFilters(gtx, th)
		if v.wrapMeasures != before+1 {
			t.Fatalf("%s: 重量次数 %d → %d，缓存没失效", step.name, before, v.wrapMeasures)
		}
	}

	// 窗口宽度走的是同一套输入：换了就必须重量，且窄窗口要多折行。
	before := v.wrapMeasures
	v.planFilters(offscreenGtx(image.Pt(900, 900)), th)
	if v.wrapMeasures != before+1 {
		t.Fatal("窗口变窄后没有重量")
	}
	narrow := v.planFilters(offscreenGtx(image.Pt(900, 900)), th)
	wide := v.planFilters(offscreenGtx(image.Pt(2400, 900)), th)
	if len(narrow.rows) < len(wide.rows) {
		t.Fatalf("窄窗口 %d 行 < 宽窗口 %d 行，缓存串了", len(narrow.rows), len(wide.rows))
	}
}
