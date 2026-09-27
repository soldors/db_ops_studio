package config

import (
	"testing"
)

// TestMonitorIntervalDefaultsAndFloor 钉住这一项的三条读数：没设置过走默认档、
// 低于最低档也走默认档（这个值要拿去建 ticker，0 会 panic）、以及显式档位原样读回。
func TestMonitorIntervalDefaultsAndFloor(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	if got := LoadAppSettings().WithDefaults().EffectiveMonitorIntervalMS(); got != DefaultMonitorIntervalMS {
		t.Fatalf("未设置时间隔=%d，期望默认 %d", got, DefaultMonitorIntervalMS)
	}
	// WithDefaults 必须把它补成显式值：设置行拿 nil 与「未设置」分不清，
	// 会把下拉显示的默认档当成「和偏好不一致」反复回写。
	if LoadAppSettings().WithDefaults().MonitorIntervalMS == nil {
		t.Fatal("WithDefaults 没把 monitor_interval_ms 补齐成显式值")
	}
	for _, ms := range []int{0, -5, MinMonitorIntervalMS - 1} {
		if got := (AppSettings{MonitorIntervalMS: IntPtr(ms)}).EffectiveMonitorIntervalMS(); got != DefaultMonitorIntervalMS {
			t.Fatalf("%d 毫秒低于最低档，应回默认档，实得 %d", ms, got)
		}
	}
	if err := SaveAppSettings(AppSettings{MonitorIntervalMS: IntPtr(2000)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	if got := LoadAppSettings().EffectiveMonitorIntervalMS(); got != 2000 {
		t.Fatalf("落盘后读回=%d，期望 2000", got)
	}
}
