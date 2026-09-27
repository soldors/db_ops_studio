package layout

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	gio "gioui.org/layout"

	"db_ops_studio/internal/modules/api_client"
	"db_ops_studio/internal/modules/mssql_profiler"
	"db_ops_studio/internal/modules/oracle_profiler"
	"db_ops_studio/internal/modules/settings"
	"db_ops_studio/internal/modules/sql_query"
	"db_ops_studio/internal/modules/ssh_terminal"
	"db_ops_studio/internal/ui/theme"
)

// recordingView 是一份可断言的模块视图：记下有没有被关、按什么顺序、拿到的是什么样的 ctx。
// 它同时实现 ModuleView 与 ShutdownView；plainView 只实现前者，用来钉「没有清理动作的模块
// 不该出现在关闭计划里」。
type recordingView struct {
	name     string
	err      error
	order    *[]string
	deadline *time.Time
}

func (r *recordingView) Layout(gio.Context, *theme.Theme) gio.Dimensions { return gio.Dimensions{} }

func (r *recordingView) Shutdown(ctx context.Context) error {
	if r.order != nil {
		*r.order = append(*r.order, r.name)
	}
	if r.deadline != nil {
		if d, ok := ctx.Deadline(); ok {
			*r.deadline = d
		} else {
			*r.deadline = time.Time{}
		}
	}
	return r.err
}

type plainView struct{ name string }

func (p plainView) Layout(gio.Context, *theme.Theme) gio.Dimensions { return gio.Dimensions{} }

func shutdownTargetNames(targets []ShutdownView) []string {
	names := make([]string, 0, len(targets))
	for _, target := range targets {
		if view, ok := target.(*recordingView); ok {
			names = append(names, view.name)
			continue
		}
		names = append(names, fmt.Sprintf("%T", target))
	}
	return names
}

// TestShutdownTargetsPlanIsSwitchControlled 是「OFF 什么都不关、ON 一个不少」这一条
// 唯一能钉住的地方：fan-out 跑在退出路径上，没有别的入口能同时断言两档。
func TestShutdownTargetsPlanIsSwitchControlled(t *testing.T) {
	var order []string
	views := []ModuleView{
		plainView{name: "home"},
		&recordingView{name: "mssql", order: &order},
		&recordingView{name: "oracle", order: &order},
		plainView{name: "format"},
		&recordingView{name: "query", order: &order},
	}

	if got := shutdownTargets(views, false); got != nil {
		t.Fatalf("开关关掉时的关闭计划=%v，期望一个都不关", shutdownTargetNames(got))
	}
	got := shutdownTargetNames(shutdownTargets(views, true))
	want := []string{"mssql", "oracle", "query"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("关闭计划=%v，期望按注册顺序 %v（没有清理动作的模块不该混进来）", got, want)
	}
}

// TestNewShellPlansEveryConnectionHolder 从 NewShell 真实注册的八份视图里数关闭计划。
// 这条守的是「日后新增持有连接的模块时漏接 Shutdown」：计划内容写死成模块类型名，
// 少一个就红，而不是拿同一个类型断言算一遍期望值（那样恒绿）。
func TestNewShellPlansEveryConnectionHolder(t *testing.T) {
	s := NewShell()
	got := shutdownTargetNames(shutdownTargets(s.views[:], true))
	want := []string{
		fmt.Sprintf("%T", &mssql_profiler.View{}),
		fmt.Sprintf("%T", &oracle_profiler.View{}),
		fmt.Sprintf("%T", &sql_query.View{}),
		fmt.Sprintf("%T", &api_client.View{}),
		fmt.Sprintf("%T", &ssh_terminal.Workspace{}),
		// settings.View 的 Shutdown 是只查 ctx 的空壳，所以「真正关东西」的是前五档。
		fmt.Sprintf("%T", &settings.View{}),
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("真实关闭计划=%v\n期望=%v", got, want)
	}
}

// TestShutdownCollectsEveryModuleError 对上的是缺陷 ①：Oracle 的 Close 在远端已断时
// 必报错，早退会让后面的 SQL 热池、API 与全部 SSH 会话一个都不关。
func TestShutdownCollectsEveryModuleError(t *testing.T) {
	var order []string
	first := errors.New("oracle: connection closed")
	second := errors.New("ssh: 会话停机失败")
	s := &Shell{views: [8]ModuleView{
		&recordingView{name: "oracle", err: first, order: &order},
		&recordingView{name: "ssh", err: second, order: &order},
	}}

	err := s.Shutdown(context.Background())
	if err == nil {
		t.Fatal("两个模块都报错，汇总结果却是 nil")
	}
	if len(order) != 2 {
		t.Fatalf("只关闭了 %v，期望两个模块都轮到（首个错误就 return 就是缺陷 ①）", order)
	}
	for _, want := range []string{"oracle: connection closed", "ssh: 会话停机失败"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("汇总错误 %q 里少了 %q", err.Error(), want)
		}
	}
	// 错误要带上是谁：这一句会原样进 startup.log，只有一句 "connection closed" 没法定位。
	if !strings.Contains(err.Error(), "recordingView") {
		t.Fatalf("汇总错误 %q 没带模块标识", err.Error())
	}
}

// TestShutdownSwitchOffSkipsModulesButStopsSampler 钉住开关关掉时的两件事：模块一个
// 都不碰，但本进程自己的采样协程必须停——跟着一起跳过就是白漏一个 goroutine。
func TestShutdownSwitchOffSkipsModulesButStopsSampler(t *testing.T) {
	var order []string
	samplerStopped := false
	s := &Shell{
		closeConnsEnabled: func() bool { return false },
		runtimeStop:       func() { samplerStopped = true },
	}
	s.views[0] = &recordingView{name: "mssql", order: &order}

	if err := s.Shutdown(context.Background()); err != nil {
		t.Fatalf("关掉开关后的退出返回错误: %v", err)
	}
	if len(order) != 0 {
		t.Fatalf("开关关掉时仍然关闭了 %v", order)
	}
	if !samplerStopped {
		t.Fatal("开关关掉时采样协程没停：runtimeWG 会漏一个 goroutine")
	}
}

// TestShutdownGivesEachModuleItsOwnBudget 对上缺陷 ② 的后半：一个卡死的模块不该把
// 后面的模块全带走。这里不等满预算，只断言「每个模块拿到的 ctx 带子预算」，
// 所以跑得完也快。
func TestShutdownGivesEachModuleItsOwnBudget(t *testing.T) {
	var first, second time.Time
	s := &Shell{views: [8]ModuleView{
		&recordingView{name: "a", deadline: &first},
		&recordingView{name: "b", deadline: &second},
	}}
	started := time.Now()
	if err := s.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	for name, at := range map[string]time.Time{"第一个": first, "第二个": second} {
		if at.IsZero() {
			t.Fatalf("%s 模块拿到的 ctx 没有超时：一个卡死的模块就能吃光总预算", name)
		}
		if over := at.Sub(started); over < shutdownStageBudget/2 || over > shutdownStageBudget+time.Second {
			t.Fatalf("%s 模块的子预算=%v，期望约 %v", name, over, shutdownStageBudget)
		}
	}
}

// slowView 一直等到自己的 ctx 结束才返回，用来模拟一个卡死在远端读上的模块。
type slowView struct {
	plainView
	delay time.Duration
}

func (v *slowView) Shutdown(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(v.delay):
		return nil
	}
}

// TestShutdownStopsStartingNewWorkAfterBudget 钉住总预算用尽之后的行为：正在阻塞的那一步
// 由子预算兜，但「下一个模块」不许再开始——否则慢网上退出时间会变成模块数 × 子预算。
func TestShutdownStopsStartingNewWorkAfterBudget(t *testing.T) {
	var order []string
	s := &Shell{views: [8]ModuleView{
		&slowView{plainView: plainView{name: "hung"}, delay: 120 * time.Millisecond},
		&recordingView{name: "next", order: &order},
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	if err := s.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("预算用尽后的退出错误=%v，期望 DeadlineExceeded", err)
	}
	for _, name := range order {
		if name == "next" {
			t.Fatal("总预算已经用尽，后面的模块仍开始了关闭动作")
		}
	}
}

// TestShutdownNeverStartsCleanupAfterCallerGaveUp 钉住 select 之后的那次 ctx 复查。
//
// done 与 ctx.Done() 同时就绪时 Go 随机挑一支，挑到 <-done 那一支也会往下走到 fan-out，
// 所以「预算没了就一个都别关」只能靠那次复查兜住。循环 64 轮不是为了跑得快，是为了把这条
// 随机性压成确定的红：抽掉复查后每轮都有约一半概率开始关闭，64 轮全躲过的概率是 2^-64。
func TestShutdownNeverStartsCleanupAfterCallerGaveUp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for i := 0; i < 64; i++ {
		var order []string
		s := &Shell{views: [8]ModuleView{&recordingView{name: "first", order: &order}}}
		if err := s.Shutdown(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("第 %d 轮：退出错误=%v，期望 Canceled", i, err)
		}
		if len(order) != 0 {
			t.Fatalf("第 %d 轮：调用方已经放弃还在关 %v", i, order)
		}
	}
}
