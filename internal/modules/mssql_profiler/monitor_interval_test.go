package mssql_profiler

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// 这一组闸门管的是设置项「监控采集间隔」在 SQL 跟踪这边的两半：客户端多久问一次
// （ticker），以及服务端最多憋多久才派事件（MAX_DISPATCH_LATENCY）。只改前者的话
// 100/200 毫秒档是假的——事件仍按整秒派发，界面上看不出差别。方案见 DEVELOPMENT.md §6.16。

func TestMonitorIntervalDispatchLatencyTiers(t *testing.T) {
	cases := []struct {
		interval time.Duration
		want     time.Duration
	}{
		{100 * time.Millisecond, 0},
		{200 * time.Millisecond, 0},
		{500 * time.Millisecond, 0},
		{time.Second, time.Second},
		{1500 * time.Millisecond, time.Second},
		{2 * time.Second, 2 * time.Second},
		{5 * time.Second, 5 * time.Second},
	}
	for _, c := range cases {
		if got := dispatchLatencyFor(c.interval); got != c.want {
			t.Fatalf("间隔 %v ⇒ 派发延迟 %v，期望 %v", c.interval, got, c.want)
		}
	}
}

// TestStartSessionConfigPairsDispatchLatency 钉的是「成对下发」那一句：
// startSessionConfig 里删掉 DispatchLatency 赋值，2 秒档会退回零值 0，DDL 里的
// "0 SECONDS" 与断言不符必须红。
//
// 2 秒这一档专门挑出来当反证：0 是亚秒档的**正确**值，所以只测 100 毫秒档的话，
// 「忘了配对」和「配对成 0」长得一样，那条闸门是恒绿的。
func TestStartSessionConfigPairsDispatchLatency(t *testing.T) {
	cases := []struct {
		interval time.Duration
		seconds  int
	}{
		{100 * time.Millisecond, 0},
		{500 * time.Millisecond, 0},
		{time.Second, 1},
		{2 * time.Second, 2},
		{5 * time.Second, 5},
	}
	for _, c := range cases {
		e := NewEngine(EngineConfig{Interval: c.interval})
		cfg := e.startSessionConfig()
		if cfg.DispatchLatency != time.Duration(c.seconds)*time.Second {
			t.Fatalf("间隔 %v ⇒ 会话派发延迟 %v，期望 %d 秒", c.interval, cfg.DispatchLatency, c.seconds)
		}
		want := fmt.Sprintf("MAX_DISPATCH_LATENCY = %d SECONDS", c.seconds)
		if ddl := BuildXEventSessionDDL(cfg); !strings.Contains(ddl, want) {
			t.Fatalf("间隔 %v 的 DDL 里没有 %q：\n%s", c.interval, want, ddl)
		}
	}
}

// TestNewEngineMonitorIntervalFallback 记下 ticker 为什么必须有兜底：time.NewTicker
// 拿到 0 直接 panic，而「没传间隔」是引擎零值的正常形态。默认值只认 config 那一处。
func TestNewEngineMonitorIntervalFallback(t *testing.T) {
	want := time.Duration(config.DefaultMonitorIntervalMS) * time.Millisecond
	for _, cfg := range []EngineConfig{{}, {Interval: -time.Second}} {
		if got := NewEngine(cfg).cfg.Interval; got != want {
			t.Fatalf("缺省间隔=%v，期望 config 默认档 %v", got, want)
		}
	}
	if got := NewEngine(EngineConfig{Interval: 2 * time.Second}).cfg.Interval; got != 2*time.Second {
		t.Fatalf("显式间隔被改写成了 %v", got)
	}
}

// TestViewEngineUsesMonitorInterval 覆盖从设置到引擎之间那一步传递：以前没有这一步，
// 所以设置项只能停在偏好文件里。删掉 newEngine 里的 Interval 赋值，这一条必须红
// （引擎会退回默认档 500 毫秒，不是断言的 2 秒）。
func TestViewEngineUsesMonitorInterval(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	v.SetMonitorInterval(2000)
	if got := v.newEngine(config.ConnectionProfile{Host: "ward-db"}).cfg.Interval; got != 2*time.Second {
		t.Fatalf("视图建出的引擎间隔=%v，期望 2 秒", got)
	}
}

// TestViewMonitorIntervalFollowsPreference 是「用户从没打开过设置中心」那条路径：
// NewView 必须按持久化档位起步，否则第一次点捕获用的还是编译期默认值。
func TestViewMonitorIntervalFollowsPreference(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	if err := config.SaveAppSettings(config.AppSettings{MonitorIntervalMS: config.IntPtr(5000)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	v := NewView()
	if got := v.MonitorIntervalMS(); got != 5000 {
		t.Fatalf("NewView 读数=%d，期望按偏好起于 5000", got)
	}
	if got := v.newEngine(config.ConnectionProfile{Host: "ward-db"}).cfg.Interval; got != 5*time.Second {
		t.Fatalf("引擎间隔=%v，期望 5 秒", got)
	}
}
