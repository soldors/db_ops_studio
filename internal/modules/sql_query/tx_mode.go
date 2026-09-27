package sql_query

import (
	"context"
	"fmt"

	"db_ops_studio/internal/config"
)

// §6.20 第 1 项剩下的那一半：「事务模式」。第二批②（§6.20.8）把前提做齐了
// ——一条页签独占的物理连接、一个服务端给的编号、一句会话级回滚安全网——这一批把它
// 接成一个用户能用的动作：改一批数据、看一眼结果、再决定要不要留下它。
//
// 五条口径：
//
//  1. **事务开在页签上，不开在窗口上**。与执行状态、会话连接同一个落点（§6.20.3 搬家、
//     §6.20.8 独占连接），一次只有一层：不做保存点、不做嵌套、不做自动重开。
//     多的是形状而不是省事——两套并存的"这一页有没有未提交的东西"必然过几轮长出一深一浅。
//  2. **begin 语句由驱动本体发**（见 pageSession.beginTx）：本工具不自己拼一句方言 BEGIN。
//  3. **开着事务时，执行走那条 Tx 而不是那条 conn**：走 conn 本机实测**不报错**（那句
//     照发到同一条物理连接上），但它落在 Tx 的簿记之外，而"结束事务"这个动作只有 Tx 有；
//     一次被驱动判死的语句因此会永久堵在 `Conn.closemu` 上（实测细节见 sessionExecer）。
//     两条路径共用一个 sessionExecer 接缝，而不是两套执行器。
//  4. **开着事务时不撤会话、不发回滚安全网、不挂空闲回收**（giveBack 里那一段）。
//     安全网会把用户正攒着的那批改动当场吐掉；回收掐掉带事务的连接等于悄悄回滚，
//     而界面上那格「未提交」还亮着——这两条都是现场没法事后追查的形状。
//  5. **begin／提交／回滚都不可取消**，且**目标变更时拒绝而不是换连接**。COMMIT 发出去
//     之后再掐它，结果是不可知的；把"未提交的那一批"换到一条新连接上就等于回滚。
//     两边都把话说清，不静默。
//
// 三句话在这里没有代码，只有断言与文档，因为它们由各后端自己决定：开着事务时「执行计划」
// 也在同一条 Tx 里跑（MSSQL 对"事务内改 SHOWPLAN"给什么话，见 §10.3 实机待验那条）。

// txNeedsSessionText 是「页签保持连接」选了「不保持」时点事务那颗的答复。
// 这一档给不出"跨点击活着的事务"：每次执行结束就断连，服务端随断连回滚，
// 用户点了提交而东西早就没了，是这个组合里最坏的一种误导。
const txNeedsSessionText = "「页签保持连接」当前是「不保持」，事务要跨点击活着才有意义：" +
	"可在设置中心「数据库与查询 → 页签保持连接」选一个档位"

// txOpenStatusText 是事务开起来之后那一格的话。要带上"接下来这一次执行还在事务里"，
// 因为用户的下一步一定是跑那句 UPDATE，而界面此刻唯一的提示是一颗按钮换了名字。
const txOpenStatusText = "事务已开始：接下来的执行都在这条连接的事务里，" +
	"点「提交」留下、点「回滚」撤销；关页签或退出会撤销"

// txCommitDoneText／txRollbackDoneText 分开写：提交与回滚在用户心里是两个结果，
// 合成一句"事务已结束"就读不出刚才那批数据到底留下了没有。
const (
	txCommitDoneText   = "事务已提交：这一批改动已经写入数据库"
	txRollbackDoneText = "事务已回滚：这一批改动没有写入数据库"
)

// txSessionLostText 是提交／回滚失败之后的话。口径 5 的落点：失败之后这条会话被关掉，
// 必须说明"服务端那边的结果要去库里查"，否则用户会以为回滚失败等于改动还在等着被提交。
const txSessionLostText = "事务收尾失败，这条会话已作废：服务端的结果未知，请连库确认；" +
	"下一次执行会重拨一条干净的连接"

// txBusyGuardText 是事务动作还在路上时重复点击的答复。三颗按钮都不置灰
// （禁用态的控件照样登记命中区，点下去什么都不发生也不留一句话），所以这句要有。
const txBusyGuardText = "上一个事务动作还在结束途中，请等它完成"

// txNoTxText 是"这一页没有开着的事务"却点了提交／回滚。正常排版走不到这里
// （没开事务时那两颗根本不在屏幕上），留着是因为闸门要能指名这一档：
// 走到这里就说明"屏幕上画了什么"与"会话里是什么状态"脱了节。
const txNoTxText = "这一页没有开着的事务"

// syncTxState 把会话里的真值抄回页签上的可见副本。**只在 UI 线程调用**。
//
// 为什么是"抄"而不是"记"：事务结束有四条路（提交、回滚、会话被关掉、那次执行连带把
// 会话放掉），逐条去改 page.TxOpen 必然漏一条，漏掉的那一条画出来的就是一格
// 指着已结束事务的「未提交」。这里每次回投都从原子的 txActive 读一次，
// 少一处真值，也少一类"界面比服务端乐观"的缺陷。
func (v *View) syncTxState(page *QueryPage) {
	if page == nil {
		return
	}
	page.TxOpen = page.sess.txActive()
}

// txTarget 把"这一次动作要发到哪条连接上"那一段算好：解析目标、拼 DSN、按页签收会话。
// 与 runQuery／runPlan 同一套顺序，因此"守卫的次序"只有一处真值：
// 先答"没有资产"、再答"连接信息读不出来"、最后才碰连接。
//
// 返回的 refuse 非空时调用方只需 setStatus(refuse)：这里不写状态栏，是为了让
// 「守卫之后还要不要把这一页标成忙」这个问题只由调用方回答一次。
func (v *View) txTarget(page *QueryPage) (driver, dsn string, p *config.ConnectionProfile, scope string, sess *pageSession, refuse string) {
	p = v.profileForPage(page)
	if p == nil {
		return "", "", nil, "", nil, "请先在设置中维护数据库资产"
	}
	target := resolveExecTarget(p, page)
	profile := target.Profile
	scope = target.Scope
	driver, dsn, err := v.buildDSN(&profile)
	if err != nil {
		return "", "", nil, "", nil, "连接信息错误: " + err.Error()
	}
	sess = v.sessionFor(page, driver, dsn, &profile, scope)
	if sess == nil {
		// sessionFor 返回 nil 有三种意思（没有页签归属、档位选了「不保持」），
		// 而 beginTxMode 已经把「不保持」那一档在前面挡掉了。走到这里就是"这一页
		// 认不出该用哪条会话"，那一格宁可回一句实话也不要拨一条没人认领的连接。
		return "", "", nil, "", nil, "这一页还没有可用的会话连接"
	}
	return driver, dsn, &profile, scope, sess, ""
}

// beginTxMode 是「事务」那颗的入口（只在 UI 线程调用）。
//
// 守卫的顺序是读出来的一句话一句话排出来的，不是随便挑的：
// 「正在忙」在「正在跑查询」前面，因为重复点击要答得比跨页签的口径更具体；
// 「档位不保持」在解析目标之前，因为那一档连"发到哪条连接"都不用问。
func (v *View) beginTxMode() {
	page := v.currentPage()
	if page == nil {
		return
	}
	if page.TxBusy {
		v.setStatus(txBusyGuardText)
		return
	}
	if page.Running {
		// 与「执行」「执行计划」共用那一句常量（见 runningTabGuardText）：三颗按钮
		// 的守卫是同一个口径，抄三份就会过几轮改出一深一浅两套说法。
		v.setStatus(runningTabGuardText)
		return
	}
	if page.TxOpen {
		v.setStatus("这一页已经在事务里了")
		return
	}
	if v.sessionIdleSec == config.SessionIdleOff {
		v.setStatus(txNeedsSessionText)
		return
	}
	driver, dsn, p, scope, sess, refuse := v.txTarget(page)
	if refuse != "" {
		v.setStatus(refuse)
		return
	}
	page.TxBusy = true
	v.setStatus("正在开始事务...")
	go func(page *QueryPage, sess *pageSession, driver, dsn string, p *config.ConnectionProfile, scope string) {
		// 两条 ctx 不是手滑：ctx 管"拨号那一段能不能取消"，liveFor 会成为这条 Tx
		// 自己的 ctx 而 Tx 没有换 ctx 的方法，一次定终身（详见 pageSession.beginTx）。
		// 传"这一次点击"那条的话，症状是每次点「提交」都拿到 context canceled。
		ctx, cancel := context.WithCancel(v.lifecycleContext())
		defer cancel()
		err := sess.beginTx(ctx, v.lifecycleContext(), driver, dsn, sessionContextSQL(p, scope))
		v.enqueueLoadResult(func() {
			page.TxBusy = false
			v.syncTxState(page)
			if err != nil {
				v.setStatus("开始事务失败: " + err.Error())
				page.Status = v.status
				return
			}
			v.setStatus(txOpenStatusText)
			page.Status = v.status
		})
	}(page, sess, driver, dsn, p, scope)
}

// commitTxMode／rollbackTxMode 是「提交」「回滚」两颗。走同一条 finishTx，
// 差别只在那个布尔量——而两份"点下去之后界面说什么"的文案分开写（见上面那两条常量）。
func (v *View) commitTxMode()   { v.finishTx(true) }
func (v *View) rollbackTxMode() { v.finishTx(false) }

// finishTx 收尾一条事务。口径 5：这一步不可取消——「停止」停的是执行，
// 它不接这一族的 ctx（beginTabRun 那条闭包只交给查询），所以这里没有可被掐断的东西。
func (v *View) finishTx(commit bool) {
	page := v.currentPage()
	if page == nil {
		return
	}
	if page.TxBusy {
		v.setStatus(txBusyGuardText)
		return
	}
	if page.Running {
		// 还有一条查询在飞：此刻提交，提交的是"那条查询改完之前"还是"之后"的状态，
		// 谁也说不上。这一守卫与「停止」停不掉提交是同一条纪律的两面。
		v.setStatus(runningTabGuardText)
		return
	}
	sess := page.sess
	if !sess.txActive() {
		v.setStatus(txNoTxText)
		return
	}
	page.TxBusy = true
	v.setStatus(txEndingText(commit))
	go func(page *QueryPage, sess *pageSession, commit bool) {
		err := sess.endTx(commit)
		v.enqueueLoadResult(func() {
			page.TxBusy = false
			v.syncTxState(page)
			if err != nil {
				v.setStatus(txEndFailureText(commit, err))
				page.Status = v.status
				return
			}
			if commit {
				v.setStatus(txCommitDoneText)
			} else {
				v.setStatus(txRollbackDoneText)
			}
			page.Status = v.status
		})
	}(page, sess, commit)
}

func txEndingText(commit bool) string {
	if commit {
		return "正在提交..."
	}
	return "正在回滚..."
}

// txEndFailureText 不跟着成功那一档共用一句：提交失败与回滚失败之后用户要做的
// 下一件事完全不同（前者要去库里查那批数据到底在不在，后者只是没撤销干净）。
func txEndFailureText(commit bool, err error) string {
	verb := "回滚"
	if commit {
		verb = "提交"
	}
	return fmt.Sprintf("%s失败: %s；%s", verb, err.Error(), txSessionLostText)
}
