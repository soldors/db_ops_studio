package ssh_terminal

import (
	"context"
	"errors"
	"testing"
)

// TestViewShutdownSkipsCleanupAfterBudget 钉缺陷 ③ 的视图那一半：总预算用完之后不许再
// **开始**新的关闭动作。
//
// transfer.cancel 是这一段唯一能在进程内测到的证据：sftpClient 是真的 *sftp.Client，
// 造不出来也不该造，而它紧随其后的 Close() 正是被跳过的那步该避免的阻塞（在一条死 TCP 上
// 写请求就不会返回了）。两半都断言是为了防「守卫改成无条件早退」——那也会让「预算用尽」
// 这一支看起来是对的。
func TestViewShutdownSkipsCleanupAfterBudget(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	// 预算还在：清理照常开始，且成功返回。
	begun := make(chan struct{}, 1)
	v := NewView()
	v.transfer.cancel = func() { begun <- struct{}{} }
	if err := v.Shutdown(context.Background()); err != nil {
		t.Fatalf("预算内退出应成功，实得 %v", err)
	}
	select {
	case <-begun:
	default:
		t.Fatal("预算还够却没开始清理：开头那道 ctx 检查把正常路径也吃掉了")
	}

	// 预算已经用尽：一步都不许开始，并把 ctx 的错误原样回给调用方。
	again := make(chan struct{}, 1)
	v2 := NewView()
	v2.transfer.cancel = func() { again <- struct{}{} }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := v2.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("预算用尽时的返回=%v，期望 ctx 的错误", err)
	}
	select {
	case <-again:
		t.Fatal("预算用尽后仍开始了清理动作")
	default:
	}
}
