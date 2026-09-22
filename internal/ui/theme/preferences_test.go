package theme

import (
	"testing"

	"gioui.org/unit"
)

// TestScaleMetricsKeepsFontLadder 锁定「密度不缩放字号」这条不变量。
//
// unit 层用 math.Round 把 sp 直接落成整像素当作 PxPerEm，所以密度因子一旦乘进
// PxPerSp，整条字号阶梯会集体掉一档（表格 12px→11px、编辑器 13px→12px），
// 100% 屏上的小字号中文因此发虚。紧凑档只应压缩间距。
func TestScaleMetricsKeepsFontLadder(t *testing.T) {
	savedScale, savedDensity := currentUIScale, currentDensity
	defer func() { currentUIScale, currentDensity = savedScale, savedDensity }()

	for _, tc := range []struct {
		name    string
		uiScale float32
		density string
		pxDp    float32
		pxSp    float32
		tablePx int // FontTable 11.5sp 的落点
	}{
		{"舒适", 1, "comfortable", 1, 1, 12},
		{"紧凑只压间距", 1, "compact", 0.92, 1, 12},
		{"宽松只放间距", 1, "spacious", 1.08, 1, 12},
		{"缩放同时作用于间距与字号", 1.25, "compact", 1.15, 1.25, 14},
	} {
		SetUIScale(tc.uiScale)
		SetDensity(tc.density)
		m := ScaleMetrics(unit.Metric{PxPerDp: 1, PxPerSp: 1})
		if !near(m.PxPerDp, tc.pxDp) || !near(m.PxPerSp, tc.pxSp) {
			t.Fatalf("%s: PxPerDp=%.4f PxPerSp=%.4f，期望 %.4f/%.4f", tc.name, m.PxPerDp, m.PxPerSp, tc.pxDp, tc.pxSp)
		}
		if got := m.Sp(FontTable); got != tc.tablePx {
			t.Fatalf("%s: 11.5sp 落成 %dpx，期望 %dpx", tc.name, got, tc.tablePx)
		}
	}
}

// TestScaleMetricsKeepsZeroMetric 保证 headless 渲染的零值度量仍是 0：
// 像素闸门依赖 unit 层的 nonZero 把 0 兜底成 1 px/dp，一旦乘出非零值，
// themecheck 的采样坐标会整体漂移。
func TestScaleMetricsKeepsZeroMetric(t *testing.T) {
	savedScale, savedDensity := currentUIScale, currentDensity
	defer func() { currentUIScale, currentDensity = savedScale, savedDensity }()
	SetUIScale(1.25)
	SetDensity("compact")
	if m := ScaleMetrics(unit.Metric{}); m.PxPerDp != 0 || m.PxPerSp != 0 {
		t.Fatalf("零值度量被乘成了 %v", m)
	}
}

func near(v, want float32) bool {
	return v-want < 0.001 && want-v < 0.001
}
