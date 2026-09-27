package oracle_profiler

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
)

// TestViewEngineCarriesMonitorInterval 是 §6.16 里 Oracle 这一侧的那一环：
// EngineConfig.Interval 字段一直存在、也有默认兜底，但视图建引擎时从来没传过，
// 所以设置项改到哪儿都到不了轮询 ticker。删掉 newEngine 里的 Interval 赋值，
// 这一条必须红（引擎会退回默认档 500 毫秒，而不是断言的 2 秒）。
func TestViewEngineCarriesMonitorInterval(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	v.SetMonitorInterval(2000)
	e := v.newEngine(config.ConnectionProfile{Host: "ora-db", Port: 1521}, "ORCL")
	if got := e.cfg.Interval; got != 2*time.Second {
		t.Fatalf("视图建出的引擎间隔=%v，期望 2 秒", got)
	}
	if got := e.cfg.Service; got != "ORCL" {
		t.Fatalf("抽方法时把服务名弄丢了：%q", got)
	}
}

// TestViewMonitorIntervalFollowsPreference 覆盖「没打开过设置中心」的路径：
// NewView 起于持久化档位。默认不勾「本机」之类的不对称问题不在这条范围内。
func TestViewMonitorIntervalFollowsPreference(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	if err := config.SaveAppSettings(config.AppSettings{MonitorIntervalMS: config.IntPtr(5000)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	v := NewView()
	if got := v.MonitorIntervalMS(); got != 5000 {
		t.Fatalf("NewView 读数=%d，期望按偏好起于 5000", got)
	}
	if got := v.newEngine(config.ConnectionProfile{Host: "ora-db"}, "ORCL").cfg.Interval; got != 5*time.Second {
		t.Fatalf("引擎间隔=%v，期望 5 秒", got)
	}
}

// TestNewEngineIntervalDefaultIsConfigured 钉「默认档只有一个值」：这一侧兜底也来自
// config.DefaultMonitorIntervalMS。改成写死的 500*time.Millisecond 再把常量调到别的值，
// 这一条必须红。ticker 拿到 0 会 panic，所以兜底本身必须在。
func TestNewEngineIntervalDefaultIsConfigured(t *testing.T) {
	want := time.Duration(config.DefaultMonitorIntervalMS) * time.Millisecond
	if got := NewEngine(EngineConfig{}).cfg.Interval; got != want {
		t.Fatalf("缺省间隔=%v，期望 config 默认档 %v", got, want)
	}
	if got := NewEngine(EngineConfig{Interval: 2 * time.Second}).cfg.Interval; got != 2*time.Second {
		t.Fatalf("显式间隔被改写成了 %v", got)
	}
}

// TestPollerTicksAtConfiguredInterval 补上最后一段：EngineConfig.Interval → 轮询线程
// 真正拿去建 ticker 的那个值。上面的闸门都停在「字段赋值对了」，而 §6.16 真正的病灶
// 就是「字段存在、没人接」——Oracle 侧曾经连视图都不传 Interval。
//
// 判据用 poller.start 那行取证日志：它和 ticker 现在同读一个 interval 局部变量
// （见 StartPolling），所以这一行写的数字就是轮询用的数字。间隔取 5 秒——闸门等不到
// 第一次跳表，不碰数据库，也不靠 sleep 猜时序。
func TestPollerTicksAtConfiguredInterval(t *testing.T) {
	e := NewEngine(EngineConfig{Interval: 5 * time.Second})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mark := oracleLogMark(t)
	e.StartPolling(ctx, make(chan []SessionRow, 1), false)
	defer e.Stop()

	want := "poller.start interval_ms=5000"
	deadline := time.Now().Add(2 * time.Second)
	for {
		appended := appendedOracleLog(t, mark)
		if strings.Contains(appended, want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("轮询线程没写下 %q，本次追加=%q", want, appended)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// oracleLogMark / appendedOracleLog 照 mssql_profiler 的同名做法：取证日志跨用例追加，
// 整文件 Contains 会被上一次运行留下的行喂绿，所以只看这之后追加的字节。
func oracleLogMark(t *testing.T) int64 {
	t.Helper()
	st, err := os.Stat(diagnostics.OracleLogPath())
	if err != nil {
		return 0
	}
	return st.Size()
}

func appendedOracleLog(t *testing.T, mark int64) string {
	t.Helper()
	text, err := os.ReadFile(diagnostics.OracleLogPath())
	if err != nil {
		t.Fatalf("读 Oracle 取证日志 %s: %v", diagnostics.OracleLogPath(), err)
	}
	if int64(len(text)) < mark {
		return ""
	}
	return string(text[mark:])
}
