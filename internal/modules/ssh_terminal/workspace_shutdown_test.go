package ssh_terminal

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestShutdownTabsRunsPagesInParallel 对上缺陷 ② 的主因：串行停机时 N 页的耗时是
// N × 单页，开几个 SSH 页签就能把退出预算吃光，后面的模块一个都关不到。
//
// 判据用「同时在停的页数」而不是只看墙钟：串行时峰值恒为 1，并行时等于页数，
// 这一条不受机器快慢影响。墙钟再补一条上界，防的是「并发了但后面又排队等了一次」。
func TestShutdownTabsRunsPagesInParallel(t *testing.T) {
	const perTab = 120 * time.Millisecond
	var mu sync.Mutex
	var running, peak int
	var done []int

	mk := func(index int) func(context.Context) error {
		return func(context.Context) error {
			mu.Lock()
			running++
			if running > peak {
				peak = running
			}
			mu.Unlock()
			time.Sleep(perTab)
			mu.Lock()
			running--
			done = append(done, index)
			mu.Unlock()
			return nil
		}
	}
	stops := []func(context.Context) error{mk(0), mk(1), mk(2)}

	started := time.Now()
	if err := shutdownTabsConcurrently(context.Background(), stops); err != nil {
		t.Fatalf("三页都停机成功，却返回错误: %v", err)
	}
	elapsed := time.Since(started)

	mu.Lock()
	defer mu.Unlock()
	if peak != 3 {
		t.Fatalf("同时在停的页数=%d，期望 3（=1 就是退回逐页串行）", peak)
	}
	if elapsed >= 2*perTab {
		t.Fatalf("三页停机耗时 %v，单页 %v：仍然像串行", elapsed, perTab)
	}
	if len(done) != 3 {
		t.Fatalf("只停掉了 %v，三页都要轮到", done)
	}
}

// TestShutdownTabsCollectsEveryPageError 保证一页停机失败不影响其余页，且错误按下标
// 归位：汇总顺序与页签顺序一致，不看得到调度，日志才有可比性。
func TestShutdownTabsCollectsEveryPageError(t *testing.T) {
	first := errors.New("第一页失败")
	third := errors.New("第三页失败")
	var calls int32
	stops := []func(context.Context) error{
		func(context.Context) error { atomic.AddInt32(&calls, 1); return first },
		func(context.Context) error { atomic.AddInt32(&calls, 1); return nil },
		func(context.Context) error { atomic.AddInt32(&calls, 1); return third },
	}

	err := shutdownTabsConcurrently(context.Background(), stops)
	if err == nil {
		t.Fatal("两页报错，汇总结果却是 nil")
	}
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Fatalf("只停了 %d 页，期望三页都轮到", got)
	}
	text := err.Error()
	if !strings.Contains(text, "第一页失败") || !strings.Contains(text, "第三页失败") {
		t.Fatalf("汇总错误 %q 少了一页的信息", text)
	}
	if strings.Index(text, "第一页失败") > strings.Index(text, "第三页失败") {
		t.Fatalf("汇总错误顺序颠倒了: %q", text)
	}
}

// TestShutdownTabsHonoursCallerContext 是并行化之后仍然要成立的那一条：预算已经用完时，
// 每一页自己得放手（View.Shutdown 开头查 ctx）。这里传一个已经取消的 ctx，
// 断言三页都拿到过它，而不是被谁吃掉。
func TestShutdownTabsHonoursCallerContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	seen := make([]bool, 3)
	var mu sync.Mutex
	stops := make([]func(context.Context) error, 3)
	for i := range stops {
		i := i
		stops[i] = func(got context.Context) error {
			mu.Lock()
			seen[i] = got.Err() != nil
			mu.Unlock()
			return nil
		}
	}
	if err := shutdownTabsConcurrently(ctx, stops); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	for i, ok := range seen {
		if !ok {
			t.Fatalf("第 %d 页拿到的 ctx 没有带上调用方的取消", i+1)
		}
	}
}

// TestWorkspaceShutdownWithNoTabsIsNoop 钉住空工作台不报错——退出时用户可能一页都没开。
func TestWorkspaceShutdownWithNoTabsIsNoop(t *testing.T) {
	w := NewWorkspace()
	if err := w.Shutdown(context.Background()); err != nil {
		t.Fatalf("没有页签时的退出返回错误: %v", err)
	}
}
