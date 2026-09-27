package layout

import (
	"testing"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
)

// TestShellFansMonitorIntervalToBothProfilers 钉住「一格管两个监控页」。
// 两段下发都要验：
//   - NewShell 里注册回调时立即下发的那一次——用户从没进过设置中心时，两个跟踪页
//     也必须按持久化档位建引擎；
//   - 之后的一次改档。两个视图的 NewView 自己也会读偏好，所以只断言第一段的话，
//     「两页里少接一页」会被另一页掩盖（§6.16 之前的 Oracle 侧正是这个状态：
//     EngineConfig.Interval 字段存在、从没人赋值）。第二段只能经回调到达。
//
// 「设置页改了会调这个回调」由 settings 包的
// TestMonitorIntervalSelectPersistsAndNotifies 证明，两条接起来才是完整链路。
func TestShellFansMonitorIntervalToBothProfilers(t *testing.T) {
	// 先碰一次诊断日志：它是个 sync.Once 单例，句柄一旦开在哪个目录就不搬家。
	// NewShell 会起 2 秒采样协程写这行日志，若让它在我们重定向 APPDATA 之后才初始化，
	// t.TempDir 的清理就撞在开着的文件句柄上——用例红在清理，不是红在断言。
	diagnostics.RuntimeLogPath()
	t.Setenv("APPDATA", t.TempDir())
	if err := config.SaveAppSettings(config.AppSettings{MonitorIntervalMS: config.IntPtr(2000)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	s := NewShell()

	assertBoth := func(stage string, want int) {
		t.Helper()
		if got := s.mssqlView.MonitorIntervalMS(); got != want {
			t.Fatalf("%s：SQL 跟踪读数=%d，期望 %d（接线丢了会停在默认档 %d）",
				stage, got, want, config.DefaultMonitorIntervalMS)
		}
		if got := s.oracleView.MonitorIntervalMS(); got != want {
			t.Fatalf("%s：Oracle 跟踪读数=%d，期望 %d（这一页在 §6.16 之前从没被接线）",
				stage, got, want)
		}
	}
	assertBoth("NewShell 之后", 2000)
	s.applyMonitorInterval(1000)
	assertBoth("改档之后", 1000)
}
