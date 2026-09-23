package components

import "testing"

// heatFill 的两条判定单独成函数，就是为了能在这里按数字过板：柱长比例、告警档、
// 以及「量程给不出来时宁可不画」。这些规则原先只藏在 HeatCell 的绘制里，
// 改错了要等到看像素才会发现。

func TestHeatFillTiersUseTheFixedRange(t *testing.T) {
	const eps = 1e-4
	reads := Heat{Max: 10000, Warn: 5000}

	// 0 落到「最小可见柱」地板：一整列都没有读数时也要留出可比对的起点，
	// 但比例不能为负，也不能满格。
	if ratio, warn := heatFill(0, reads); warn || ratio < heatMinRatio-eps || ratio > heatMinRatio+eps {
		t.Fatalf("0 读数得到 ratio=%v warn=%t，want 夹在地板值 %v 且不告警", ratio, warn, heatMinRatio)
	}
	if ratio, warn := heatFill(4999, reads); warn || ratio < 0.4999-eps || ratio > 0.4999+eps {
		t.Fatalf("4999 得到 ratio=%v warn=%t，want 略低于半格且不告警", ratio, warn)
	}
	// 阈值本身算告警（>= 而非 >）：筛选侧那句「高逻辑读 (>5k)」在 filter.go 里
	// 用的就是 value >= ReadsThreshold，热力条不能在同一列上给出另一套边界。
	if ratio, warn := heatFill(5000, reads); !warn {
		t.Fatalf("5000 恰好压在告警档上却没变琥珀：ratio=%v warn=%t", ratio, warn)
	} else if ratio < 0.5-eps || ratio > 0.5+eps {
		t.Fatalf("告警档落在 %v，不在半格上——与耗时档的视觉语义脱钩了", ratio)
	}
	if ratio, warn := heatFill(10000, reads); !warn || ratio != 1 {
		t.Fatalf("满量程得到 ratio=%v warn=%t，want 满格且告警", ratio, warn)
	}
	// 超量程夹到 1：柱不能画出卡片外，也不能把「更慢」画成「长到看不全」。
	if ratio, _ := heatFill(99999, reads); ratio != 1 {
		t.Fatalf("超量程 ratio=%v，want 夹到 1", ratio)
	}

	// 量程缺失就留空条：调用方给不出 Max 时画一根随机长度的柱，
	// 比不画更容易让人误读成「这一列有可比的大小」。
	if ratio, warn := heatFill(4242, Heat{}); ratio != 0 || warn {
		t.Fatalf("Max<=0 时得到 ratio=%v warn=%t，want 空条且不告警", ratio, warn)
	}
}

// 跨预设不变量：所有热力条列的告警档都该在「半格前后」出现。
// 耗时档 800/1500≈53%、逻辑读档 5000/10000=50% 是同一视觉语义；
// 以后再接热力列若把 Warn 设成 90%，柱要长满才变琥珀，等于没有预警。
func TestHeatPresetsWarnAroundHalfFill(t *testing.T) {
	presets := map[string]Heat{
		"duration": DurationHeat,
		"reads":    {Max: 10000, Warn: 5000},
	}
	for name, h := range presets {
		if h.Max <= 0 || h.Warn <= 0 {
			t.Fatalf("%s 预设量程不完整：%+v", name, h)
		}
		if ratio := float32(h.Warn) / float32(h.Max); ratio < 0.45 || ratio > 0.6 {
			t.Fatalf("%s 预设的告警档落在 %v，离半格太远", name, ratio)
		}
		if _, warn := heatFill(h.Warn, h); !warn {
			t.Fatalf("%s 预设的 Warn 自己没触发告警档", name)
		}
		if _, warn := heatFill(h.Warn-1, h); warn {
			t.Fatalf("%s 预设还没到 Warn 就变琥珀了", name)
		}
	}
}
