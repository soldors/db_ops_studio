package sql_query

import (
	"context"
	"fmt"
	"time"
)

// §6.20 第 2 项的后半「查询超时」。两条口径都是从 §6.20.3 那段驱动实测里长出来的：
//
//  1. **超时落在自己的等待上**。不能写成「给 ctx 加个 deadline 就完事」：MSSQL 与 PG
//     对黑洞端口的预登录拨号 5 秒都不响应 ctx（§6.20.3 那张表），deadline 只约束
//     驱动肯认账的那一段。所以到点之后由本工具自己把这一页从「执行中」放回来，
//     **不等那条协程结束**；它之后真回来，那份结果由执行代际丢掉。
//  2. **超时与「停止」共用同一条取消通路**（§6.20.1 第 2 条的硬约束）。看门狗调的就是
//     `page.Cancel` 那个闭包本身，不另建第二套取消真值——否则「取消」和「超时」
//     会在同一个页签上各说各话。
//
// 一次执行 = 一个页签的一次点击，多语句脚本也算一次：界面上「在转圈」的是这一页，
// 拆成逐条 deadline 反而让「总共等了多久」这个问题没有答案。

// tabRun 是一次页签级执行的簿记：取消通路、执行代际、以及那条看门狗。
// 由 beginTabRun 一次建好，执行协程与看门狗都只读它，不往字段里写。
type tabRun struct {
	// page 是这一次执行属于哪一页；放回来时改的就是它的三份状态。
	page *QueryPage
	// ctx 交给 executeQuery / executePlan，watchdog 到点先取消它。
	ctx context.Context
	// cancel 与 page.Cancel 是同一个闭包：这就是「不另建取消通路」那条约束的形状。
	cancel context.CancelFunc
	// epoch 是这次执行领到的代际；回投与看门狗都按它对一次账。
	epoch uint64
	// watchdog 为 nil 表示这一档不超时（设置里选了「不超时」）。
	watchdog *time.Timer
	timeout  time.Duration
}

// beginTabRun 开一次页签级执行：绑 ctx→page.Cancel、推进代际、置 Running，
// 再按当前超时档挂上看门狗。「执行」与「执行计划」两条路径共用这一份，不是省事：
// 只挂在一边，另一边就是那条「点了计划、页签永远转圈」的老路。
//
// 档位读的是 v.queryTimeoutSec 的内存副本，与熔断行数同一条纪律：设置在排版里改，
// 执行在协程里跑，快照取在启动这一刻，所以改档位只影响下一次点击。
func (v *View) beginTabRun(page *QueryPage, runningText string) *tabRun {
	ctx, cancel := context.WithCancel(v.lifecycleContext())
	page.Cancel = cancel
	page.Epoch++
	page.Running = true
	page.Status = runningText
	run := &tabRun{page: page, ctx: ctx, cancel: cancel, epoch: page.Epoch}
	if sec := v.queryTimeoutSec; sec > 0 {
		run.timeout = time.Duration(sec) * time.Second
		// 到点先走既有通路取消，再把「放回来」这件事排进 UI 队列而不是就地改字段：
		// 页签那三份状态只允许 UI 线程读写，与结果回投同一套线程纪律，不新增锁。
		run.watchdog = time.AfterFunc(run.timeout, func() {
			cancel()
			v.enqueueLoadResult(func() { v.releaseTimedOutRun(run) })
		})
	}
	return run
}

// finish 撤看门狗并交还 ctx。仍然由创建它的那条协程调用（谁创建谁释放）。
// 超时那一档 cancel 已被看门狗调过，这里再调一次是幂等的。
func (r *tabRun) finish() {
	if r.watchdog != nil {
		r.watchdog.Stop()
	}
	r.cancel()
}

// releaseTimedOutRun 到点把这一页放回来。只在 UI 线程执行（经 enqueueLoadResult 投递）。
func (v *View) releaseTimedOutRun(run *tabRun) {
	page := run.page
	// 这两句守卫就是「超时与正常回投互斥」的全部机制，不需要另设一个「已完成」标志：
	// 两条回调排的是同一条队列，先后唯一。执行回来得更早时它已清掉 Running，这里让路；
	// 看门狗先排进来，就由这里说话，并用下面推进的代际让那份迟到的回投作废。
	if !page.Running || run.epoch != page.Epoch {
		return
	}
	page.Epoch++
	page.Running = false
	page.Cancel = nil
	// 与两条正常回投同一句：超时那一路 giveBack 拿到的是 keep=false，非事务模式的会话
	// 当场作废（口径 3），事务模式的会话留着（口径 4）。「未提交」那一格该不该还在，
	// 由会话的原子副本回答一次，不由这里猜。
	v.syncTxState(page)
	// Duration 刻意不写：屏幕上留着的是上一次的结果，页脚那句「耗时」还指着它；
	// 把这次的等待时长塞进去，读到的就是「这条查询 60 秒出结果」这种假话。
	v.setStatus(queryTimeoutText(run.timeout))
	page.Status = v.status
}

// queryTimeoutText 一句里要有三样：等了多久、这一页现在的处境、去哪儿改这个数。
// 「服务端可能仍在执行」不是免责套话，是 §6.20.3 量出来的事实——驱动不认 ctx 的那段路，
// 我们只能不再等，不能保证对面也停了。
func queryTimeoutText(timeout time.Duration) string {
	return fmt.Sprintf("执行超时：等待 %d 秒未返回，已不再等这条执行；服务端可能仍在跑，"+
		"档位可在设置中心「执行超时」调整", int(timeout/time.Second))
}
