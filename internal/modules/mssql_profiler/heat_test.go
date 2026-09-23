package mssql_profiler

import (
	"testing"

	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// 逻辑读热力条的告警档必须是筛选芯片「高逻辑读 (>5k)」用的那个数，而不是
// 另一串看着顺眼的字面量。两处各自漂移的后果是：柱子已经变琥珀，
// 那个芯片却还把它筛成"正常"——同一列在同一屏上给出两个结论。
func TestReadsHeatSharesTheFilterThreshold(t *testing.T) {
	want := FilterState{}.withDefaults().ReadsThreshold
	if int64(ReadsHeat.Warn) != want {
		t.Fatalf("ReadsHeat.Warn = %v, want 筛选默认阈值 %d", ReadsHeat.Warn, want)
	}
	if ReadsHeat.Max != 2*ReadsHeat.Warn {
		t.Fatalf("满格 %v 不是告警档 %v 的 2 倍：柱子在半格处变琥珀这一视觉语义断了",
			ReadsHeat.Max, ReadsHeat.Warn)
	}
	// 单位串留空：列头已写着「逻辑读」，柱子上再压一个后缀就把等宽数字挤出台。
	if ReadsHeat.Unit != "" {
		t.Fatalf("ReadsHeat.Unit = %q，want 空串", ReadsHeat.Unit)
	}
}

// 热力条列要放得下条本体：单元格左右各让出 Pad8 之后，剩余宽度不能小于
// theme.HeatBarWidth。沿用原来的 112dp 时可用宽度只剩 96dp，条会被裁剪切掉，
// 而像素闸门只截一屏、未必看得到这一列。
func TestHeatColumnsFitTheBar(t *testing.T) {
	fit := theme.HeatBarWidth + 2*theme.Pad8
	var widths []unit.Dp
	for _, col := range traceColumns() {
		if col.Heat == nil {
			continue
		}
		if col.Width < fit {
			t.Fatalf("热力列 %q 宽 %vdp，装不下热力条（条 %vdp + 两侧各 %vdp = %vdp 起）",
				col.Title, float32(col.Width), float32(theme.HeatBarWidth), float32(theme.Pad8), float32(fit))
		}
		if col.Flex != 0 {
			t.Fatalf("热力列 %q 同时带 Flex，宽度由弹性分配决定，定宽的条放不下", col.Title)
		}
		widths = append(widths, col.Width)
	}
	if len(widths) != 2 {
		t.Fatalf("跟踪表热力列数 = %d, want 2（耗时(ms) 与逻辑读）", len(widths))
	}
	// 「两列同宽」不是算式要求（128dp 就够），是与耗时列对齐：两列都是热力条列，
	// 宽度不一致会让表头看着像随手定的。
	if widths[0] != widths[1] {
		t.Fatalf("两个热力列宽不一致：%vdp vs %vdp", float32(widths[0]), float32(widths[1]))
	}
}
