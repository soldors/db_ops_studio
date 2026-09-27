package ssh_terminal

import (
	"context"
	"testing"
	"time"
)

// TestEngineStopGivesUpWithCallersBudget 钉缺陷 ③ 的引擎那一半：run.cancel() 只保证
// 「下一步别开始」，救不了卡在远端读上的那个 goroutine，所以等它退出的 select 必须挂着
// 调用方的 ctx。
//
// 这里的 run.done 永不关闭，等于一个死透的连接。断言的是「Stop 在宽限用完之前就走」，
// 而不是「Stop 花了多久」：抽掉 select 里那条 ctx.Done() 之后要等满 stopWaitGrace 才返回，
// 于是这一条必然红；留着时只等调用方给的 40 毫秒。
func TestEngineStopGivesUpWithCallersBudget(t *testing.T) {
	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()
	run := &engineRun{ctx: runCtx, cancel: runCancel, done: make(chan struct{})}

	e := NewEngine(EngineConfig{Name: "gate", Host: "127.0.0.1", Port: 22, User: "gate"})
	var states []ConnState
	e.OnState = func(s ConnState, _ string) { states = append(states, s) }
	e.mu.Lock()
	e.active = run
	e.started = true
	e.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()

	started := time.Now()
	e.Stop(ctx)
	if elapsed := time.Since(started); elapsed >= stopWaitGrace {
		t.Fatalf("Stop 等了 %v，宽限档是 %v：调用方只给 40 毫秒，卡死的 run 不该把整条关闭链拖住",
			elapsed, stopWaitGrace)
	}
	if runCtx.Err() == nil {
		t.Fatal("Stop 没取消在跑的 run：断开之后远端输出还在往已丢弃的会话里灌")
	}
	if len(states) != 1 || states[0] != StateIdle {
		t.Fatalf("Stop 之后的状态回调=%v，期望恰好一条 StateIdle", states)
	}
}

// TestEngineStopWithoutRunIsNoop 是上一条的负对照护栏：active 为空时不该碰回调，
// 否则「等 run 退出」那一段在没连过的页签上会凭空报一次「已断开」。
func TestEngineStopWithoutRunIsNoop(t *testing.T) {
	e := NewEngine(EngineConfig{Name: "gate", Host: "127.0.0.1", Port: 22, User: "gate"})
	var states []ConnState
	e.OnState = func(s ConnState, _ string) { states = append(states, s) }

	e.Stop(context.Background())

	if len(states) != 0 {
		t.Fatalf("没跑过 run 也发了状态回调：%v", states)
	}
}
