package oracle_profiler

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// CGO_ENABLED=0 ⇒ 闸门跑不了 -race，这里用「同时在解析器里的操作数」把互斥这一
// 不变量直接编码成断言：只要 withParser 里的 parserMu 拿掉了，两个方向的泵就会
// 让计数爬到 2 以上，测试立刻变红，不依赖竞态检测器。
func TestWithParserSerializesConcurrentOps(t *testing.T) {
	pc := &proxyConn{id: 1}
	var inFlight, maxSeen int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 40; j++ {
				pc.withParser(func() {
					cur := atomic.AddInt32(&inFlight, 1)
					for {
						prev := atomic.LoadInt32(&maxSeen)
						if cur <= prev || atomic.CompareAndSwapInt32(&maxSeen, prev, cur) {
							break
						}
					}
					time.Sleep(time.Millisecond)
					atomic.AddInt32(&inFlight, -1)
				})
			}
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt32(&maxSeen); got > 1 {
		t.Fatalf("withParser 让 %d 个解析操作同时进入了共享的 tnsParser，parserMu 没起作用", got)
	}
}

// 旁路解析面对生产客户端的任意字节：feed/detectRedirect 里越界 panic 不能掀掉
// 整个桌面程序，也不能把 parserMu 永久锁死（下一次解析会在 Lock 上挂住）。
func TestWithParserSwallowsPanicAndReleasesLock(t *testing.T) {
	pc := &proxyConn{id: 2}

	reached := false
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("withParser 把解析器的 panic 抛给了调用方（会连带崩掉转发协程与整个程序）：%v", r)
			}
		}()
		pc.withParser(func() { panic("malformed TNS packet") })
		reached = true
	}()
	if !reached {
		t.Fatal("panic 逃出了 withParser，其后语句未执行")
	}

	done := make(chan struct{})
	go func() {
		pc.withParser(func() {})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("panic 之后 parserMu 没释放，后续解析会永久死锁")
	}
}
