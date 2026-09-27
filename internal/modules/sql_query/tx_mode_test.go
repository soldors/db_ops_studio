package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"

	"db_ops_studio/internal/config"
)

// 本文件是 §6.20 第 1 项剩下的那一半「事务模式」的闸门族（口径见 tx_mode.go 抬头）。
//
// 这一族的缺陷形状，一半跟数据有关、一半跟"界面上说的话"有关：
//
//  1. 语句发在 conn 而不是 Tx 上 ⇒ **不报错**（本机实测，见 sessionExecer 那段），但那一句落在
//     Tx 的簿记之外：它不进"提交／回滚"这一批，而一次被驱动判死的语句会永久堵在
//     `Conn.closemu` 上——症状是页签停在「执行中」再也回不来，比报错坏。
//  2. 收尾把带事务的连接撤掉／发了回滚安全网／被空闲回收掐断 ⇒ 用户改了还没提交的那一批
//     没了，而界面上一个字都不说。这三条都在"失败那一次"和"到点那一次"上，
//     用户在正常路径上永远看不见。
//  3. 目标变更时按旧路"关掉旧的再重拨" ⇒ 换资产那一下顺带回滚，事后没法追查。
//  4. 关掉带事务的会话时只丢指针 ⇒ **漏一条服务端会话**（Go 1.20 的 DB.Close 只关空闲连接，
//     Tx 又没有 finalizer），按院采购的许可按会话计数，这一条比内存贵。
//  5. 界面上「未提交」那一格指着一条已经结束的事务 ⇒ 用户以为还有东西没落库。
//
// 三层各管一段：纯函数管"说什么"，白盒管"发出去的是什么、连接还剩几条"，
// 点击链路只管"守卫真的接在那颗按钮上"——因为 `buildDSN` 把驱动名钉死在四家真驱动上
// （view.go:752 那一段），假驱动进不了点击链路，**成功路径白盒是唯一可达的形状**，
// 这一点在每条点击闸门的抬头里都写明，不含糊成"整族都走真链路"。

// ---------------------------------------------------------------------------
// 第一层：说什么话
// ---------------------------------------------------------------------------

// TestTxStateOfOnlyThreeShapes 钉那一格的三档，以及"忙压过未提交"这一条优先序。
//
// 忙档必须赢：正在提交的那几百毫秒里说"未提交"，是把一桩还没定的事说成已定——
// 用户读到这句话会去点别的，而那一刻点什么都要被拒绝。
func TestTxStateOfOnlyThreeShapes(t *testing.T) {
	cases := []struct {
		txOpen, txBusy bool
		want           string
	}{
		{false, false, ""},
		{true, false, "未提交"},
		{false, true, "事务处理中"},
		{true, true, "事务处理中"},
	}
	for _, tc := range cases {
		if got := txStateOf(tc.txOpen, tc.txBusy); got != tc.want {
			t.Errorf("txStateOf(%v, %v) = %q，期望 %q", tc.txOpen, tc.txBusy, got, tc.want)
		}
	}
	// 空态必须是空串而不是"无事务"：那一格的规矩是"没有就不画"（与 §6.20.8 的会话编号同一条）。
	if txStateOf(false, false) != "" {
		t.Error("事务没开时那一格画出了字")
	}
}

// TestToolbarStatusTxSegmentIsAnAppend 钉工具栏那一串的新增段：位置、内容，以及
// "事务没开时与本轮之前逐字节相同"。
//
// 逐字节相同这一条只能这么断：拿"把新增段整段删掉"跟没有事务时的那一串比。
// 只断"不含未提交"的话，多插一个空格、或者把会话编号挤没了都照样绿。
func TestToolbarStatusTxSegmentIsAnAppend(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	noTx := sqlToolbarStatusText(f.page, f.profile)
	if strings.Contains(noTx, "未提交") || strings.Contains(noTx, "事务") {
		t.Fatalf("事务没开时那一串里出现了事务字样: %q", noTx)
	}
	if !strings.Contains(noTx, "SPID 57") {
		t.Fatalf("前置：这一串里没有会话编号，比不出位置: %q", noTx)
	}

	f.page.TxOpen = true
	opened := sqlToolbarStatusText(f.page, f.profile)
	if got := strings.Replace(opened, " | 未提交", "", 1); got != noTx {
		t.Errorf("多出「未提交」时改动了别的地方：\n  没有事务: %q\n  现在:     %q → 去掉那一段是 %q", noTx, opened, got)
	}
	if strings.Index(opened, "未提交") > strings.Index(opened, "SPID") {
		t.Errorf("「未提交」排到了会话编号后面，读的人先看到一个拿去对号的数字: %q", opened)
	}

	f.page.TxBusy = true
	busy := sqlToolbarStatusText(f.page, f.profile)
	if got := strings.Replace(busy, " | 事务处理中", "", 1); got != noTx {
		t.Errorf("忙档也改动了别的地方: %q", busy)
	}
	if strings.Contains(busy, "未提交") {
		t.Errorf("正在提交的同时还报「未提交」: %q", busy)
	}
}

// TestTxWordsNameTheirOwnOutcome 钉四句文案各自说得出自己的结局。
// 这一族的文案是用户唯一的依据：提交与回滚在他心里是两个结果，
// 合成一句"事务已结束"就读不出那批数据到底留下了没有。
func TestTxWordsNameTheirOwnOutcome(t *testing.T) {
	if txEndingText(true) == txEndingText(false) {
		t.Error("「正在提交」与「正在回滚」是同一句话")
	}
	if txCommitDoneText == txRollbackDoneText {
		t.Error("提交与回滚的收尾文案相同")
	}
	for _, tc := range []struct {
		text  string
		words []string
	}{
		{txCommitDoneText, []string{"提交", "已经写入"}},
		{txRollbackDoneText, []string{"回滚", "没有写入"}},
		{txNeedsSessionText, []string{"不保持", "页签保持连接", "设置中心"}},
		{txOpenStatusText, []string{"事务已开始", "接下来的执行", "提交", "回滚"}},
		{txSessionLostText, []string{"结果未知", "下一次执行"}},
		{txGuardRefusal("执行查询"), []string{"未提交", "提交", "回滚", "执行查询"}},
	} {
		for _, w := range tc.words {
			if !strings.Contains(tc.text, w) {
				t.Errorf("文案 %q 缺 %q", tc.text, w)
			}
		}
		if strings.Contains(tc.text, "%!") {
			t.Errorf("文案里有没填上的格式动词: %q", tc.text)
		}
	}

	// 失败那一句要把动词、驱动回的原话、和"接下来去哪儿查"三样一起给：
	// 提交失败与回滚失败之后用户要做的事完全不同，共用一句就读不出该去查哪一批。
	commitText := txEndFailureText(true, fmt.Errorf("连接被服务端切断"))
	rollText := txEndFailureText(false, fmt.Errorf("连接被服务端切断"))
	if !strings.HasPrefix(commitText, "提交失败") || !strings.HasPrefix(rollText, "回滚失败") {
		t.Errorf("收尾失败那一句没点名是哪个动作失败: %q / %q", commitText, rollText)
	}
	if !strings.Contains(commitText, "连接被服务端切断") {
		t.Errorf("收尾失败那一句把驱动的原话吞了: %q", commitText)
	}
	if !strings.Contains(commitText, txSessionLostText) {
		t.Errorf("收尾失败那一句没交代这条会话已作废: %q", commitText)
	}

	// 日志里的动词与界面上的说法同源（一份取值表，两处读）。
	if txVerbLabel(true) != "commit" || txVerbLabel(false) != "rollback" {
		t.Error("事务收尾的日志动词与 commit/rollback 对不上")
	}
}

// ---------------------------------------------------------------------------
// 第二层：白盒——发出去的是什么、连接还剩几条
//
// 这一层走的是 session_test.go 那套记账驱动。点不了真链路（见本文件抬头），
// 但 1、2、4、5 四类形状只有在这里量得到。
// ---------------------------------------------------------------------------

// sessBegin 是"这一页真的把事务开起来了"那一步的前置。
//
// liveFor 用 context.Background() 而不是可取消的那条，是承重的：Go 1.20 的 Tx 一旦
// 自己的 ctx 作废就会 awaitDone → 自动回滚（sql.go:2164-2176）。真回滚的话，
// "我们那句收尾回滚"与"标准库替我们回滚"在记账序列里同形，闸门就归因不到被测对象上
// （见 [[gate-evidence-attribution]]）。生产代码传的是 lifecycle ctx，只在退出时作废。
func sessBegin(t *testing.T, f *sessFixture) *pageSession {
	t.Helper()
	sess := f.v.sessionFor(f.page, f.driver, f.dsn, f.profile, "gate")
	if sess == nil {
		t.Fatal("前置：档位不是「保持」，这一族开不出事务")
	}
	live := context.Background()
	if err := sess.beginTx(live, live, f.driver, f.dsn, sessionContextSQL(f.profile, "gate")); err != nil {
		t.Fatalf("beginTx: %v", err)
	}
	return sess
}

// TestBeginTxKeepsOneConnAndSendsDriverBegin 钉开事务那一下：一条新连接都不许多，
// begin 那句话由驱动本体发，界面侧的「未提交」跟着真值亮。
func TestBeginTxKeepsOneConnAndSendsDriverBegin(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := sessBegin(t, f)
	if got := f.rec.dialCount(); got != 1 {
		t.Errorf("开事务拨了 %d 次，期望复用已有的那一条（多拨一次就是另一条会话）", got)
	}
	if got := f.rec.liveConns(); got != 1 {
		t.Errorf("服务端挂着 %d 条连接，期望 1", got)
	}
	if got := f.rec.countWith(txBeginMark); got != 1 {
		t.Errorf("记账序列里的 begin 句数=%d，期望恰好一次: %v", got, f.rec.sequence())
	}
	if !sess.txActive() {
		t.Error("beginTx 成功却没把「未提交」点亮")
	}
	if !f.page.sess.txActive() {
		t.Error("页签上那条会话不是刚开事务的那条")
	}
	// 本工具不自己拼方言 BEGIN：发出去的那句必须出自驱动本体，
	// 也就是记账驱动在 BeginTx 里落的那一个标记，而不是任何 "BEGIN TRANSACTION" 字面量。
	for _, q := range f.rec.sequence() {
		if strings.Contains(strings.ToUpper(q), "BEGIN TRANSACTION") {
			t.Errorf("自己拼了一句方言 BEGIN（%q）：那一抄就是第二份取值表", q)
		}
	}
}

// TestStatementsGoThroughTxNotConnWhileOpen 是口径 3 的主闸门：开着事务时执行走那条 Tx，
// 而且**同一条物理连接**——两件事必须同时成立，缺一边都不是"用户的那一句"。
//
// 把 borrow 里 `if s.tx != nil { return s.tx }` 那一支摘掉，这一条当场红。红的是**类型**，
// 不是"报错了"：本机实测（go1.20 ＋ 记录型假驱动）走 conn 那句**照发照成功**，
// 只有当它被驱动判死（取消、超时后驱动自己放弃、断线）时才暴露真症状——那一次
// `Conn.ExecContext` 永远不返回，细节记在 sessionExecer 的注释里。
// 所以这一支断的是"执行路径上留着'结束事务'这个动作"，而不是"另一条路会报错"。
func TestStatementsGoThroughTxNotConnWhileOpen(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := sessBegin(t, f)

	// 接缝两侧各自交出什么：事务开着是 *sql.Tx，没开是 *sql.Conn。
	exec, err := sess.borrow(context.Background(), f.driver, f.dsn, sessionContextSQL(f.profile, "gate"))
	if err != nil {
		t.Fatalf("borrow: %v", err)
	}
	if _, ok := exec.(*sql.Tx); !ok {
		t.Fatalf("事务开着时交出去的是 %T，不是 *sql.Tx：那一句落在 Tx 的簿记之外，见 sessionExecer", exec)
	}
	sess.giveBack(true)

	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("开着事务时执行失败: %v", err)
	}
	dials := f.rec.connsFor(txBeginMark)
	runs := f.rec.connsFor(sessGateStmt)
	if len(dials) != 1 || len(runs) != 1 {
		t.Fatalf("记账序列不对: begin=%v stmt=%v seq=%v", dials, runs, f.rec.sequence())
	}
	if dials[0] != runs[0] {
		t.Errorf("用户那句发在第 %d 条连接上，begin 在第 %d 条：不是同一条物理连接，临时表与未提交的改动都不在它上面",
			runs[0], dials[0])
	}
	if got := f.rec.liveConns(); got != 1 {
		t.Errorf("服务端挂着 %d 条，期望仍是一条", got)
	}
	if !sess.txActive() {
		t.Error("一次干净的执行之后「未提交」被灭掉了：那批改动还在服务端等着提交")
	}
}

// TestNoGuardRollbackWhileTxOpen 钉口径 4 的第二条：开着事务时**不发**回滚安全网。
// 发了的话，用户正攒着的那一批当场吐掉，而这正是这个模式要避免的形状。
// 该发的对照在 TestGuardRollbackSentAfterKeptRun（非事务那一档）。
func TestNoGuardRollbackWhileTxOpen(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := sessBegin(t, f)
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if got := f.rec.countWith("ROLLBACK"); got != 0 {
		t.Errorf("事务开着时收尾发了 %d 句回滚（安全网或驱动回滚）: %v", got, f.rec.sequence())
	}
	if !sess.txActive() {
		t.Error("收尾之后「未提交」灭了")
	}
}

// TestFailedRunInTxKeepsSession 钉口径 4 的第一条：那一次执行**失败**也不撤会话。
// 撤了就没有「回滚」的对象，用户在那之前写进去的东西跟着连接一起没了。
//
// 这一条与 TestFailedRunDropsSession（非事务那一档，失败必须撤）是同一条判据的两面，
// 分开写是因为把它们合在一条里，变异时容易只红一半。
func TestFailedRunInTxKeepsSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := sessBegin(t, f)
	f.rec.setFailOn(sessGateStmt)
	err := f.execText(context.Background(), "gate", sessGateStmt)
	if err == nil || !strings.Contains(err.Error(), "闸门注入的失败") {
		t.Fatalf("失败那次没把驱动的错误透出来: %v", err)
	}
	f.rec.setFailOn("")
	if got := f.rec.liveConns(); got != 1 {
		t.Errorf("执行失败之后服务端只剩 %d 条：会话被撤了，用户那批改动跟着连接没了", got)
	}
	if !sess.txActive() {
		t.Error("执行失败之后「未提交」灭了，而事务还在服务端等着回滚")
	}
	if got := f.rec.countWith("ROLLBACK"); got != 0 {
		t.Errorf("失败那次还发了回滚 %d 句: %v", got, f.rec.sequence())
	}
	// 会话还能继续用：下一次执行落在同一条连接上。
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("失败之后的下一次执行失败: %v", err)
	}
	if got := f.rec.dialCount(); got != 1 {
		t.Errorf("重拨了（拨号数=%d）：换连接等于回滚", got)
	}
}

// TestReaperSkipsTxSession 钉"已经 fired 的回收回调不许动带事务的连接"。
// 这一句 tx 判据是回收不让路**唯一**有闸门的落点：beginTx 里那句 idle.Stop() 撤掉之后
// 本族 21 条全绿（变异实测），因为到点那一次照样被下面这句挡住。见 pageSession.reap 的抬头。
//
// 直接调 reap() 就是"计时器已经在路上、事务在这之前一刻被点开"那个竞态的形状：
// Timer.Stop 挡不住一个已经 fired、正卡在等锁上的回调。摆时间赛跑钉不住它。
//
// 后半段是防恒绿的对照：把 tx 判据之外的一切照样走一遍，回收必须真的关连接，
// 否则"不关"这个断言在一条根本不工作的回收器上也成立。
func TestReaperSkipsTxSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := sessBegin(t, f)
	sess.reap()
	if sess.closed.Load() {
		t.Fatal("空闲回收掐掉了一条带未提交事务的连接：服务端把用户改的东西吐掉了，界面上那格「未提交」还亮着")
	}
	if got := f.rec.liveConns(); got != 1 {
		t.Errorf("回收之后服务端剩 %d 条，期望 1", got)
	}
	if !sess.txActive() {
		t.Error("回收把「未提交」也一并清了")
	}

	// 对照：同一形状但没有事务，reap() 必须当场关掉。
	g := newSessFixture(t, config.ProfileMSSQL, 600)
	if err := g.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	g.page.sess.reap()
	if !g.page.sess.closed.Load() {
		t.Fatal("对照失效：没有事务时 reap() 也没关连接，上面那条「不关」的断言什么也没钉住")
	}
	if got := g.rec.liveConns(); got != 0 {
		t.Errorf("对照：服务端仍挂着 %d 条", got)
	}
}

// TestCommitAndRollbackSendTheirOwnVerb 钉收尾两颗各发各的那一句，并且之后
// 重新挂上空闲回收（口径 4 里"不挂回收"只到事务结束为止，结束之后就该照档位收了）。
func TestCommitAndRollbackSendTheirOwnVerb(t *testing.T) {
	// 提交这一档。
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := sessBegin(t, f)
	// 档位先改到 1 秒再收尾：armIdleLocked 读的是挂表那一刻的快照（见它的抬头），
	// 反过来做（先收尾再改档）测的就是"没重新挂表"，而那不是本条要断的方向。
	sess.idleSec.Store(1)
	if err := sess.endTx(true); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if got := f.rec.countWith(txCommitMark); got != 1 {
		t.Errorf("提交句数=%d，期望恰好一次: %v", got, f.rec.sequence())
	}
	if got := f.rec.countWith(txRollbackMark); got != 0 {
		t.Errorf("点提交却发了一句回滚: %v", f.rec.sequence())
	}
	if sess.txActive() {
		t.Error("提交成功却还报「未提交」")
	}
	if got := f.rec.liveConns(); got != 1 {
		t.Errorf("提交之后连接被当成失败撤了（服务端剩 %d 条）：那一次执行是干净的", got)
	}
	if err := sess.endTx(false); err == nil {
		t.Fatal("已经提交完还能再收尾一次：Tx 该是 nil 了")
	}
	// 收尾之后重新挂表：到点就该回收。
	if !waitUntil(3*time.Second, func() bool { return f.rec.liveConns() == 0 }) {
		t.Errorf("提交之后没重新挂空闲回收，到点仍不关（服务端挂着 %d 条）", f.rec.liveConns())
	}

	// 回滚这一档另起一条，免得两档共用一段记账。
	g := newSessFixture(t, config.ProfileMSSQL, 600)
	gsess := sessBegin(t, g)
	if err := gsess.endTx(false); err != nil {
		t.Fatalf("回滚失败: %v", err)
	}
	if got := g.rec.countWith(txRollbackMark); got != 1 {
		t.Errorf("回滚句数=%d，期望恰好一次: %v", got, g.rec.sequence())
	}
	if got := g.rec.countWith(txCommitMark); got != 0 {
		t.Errorf("点回滚却发了一句提交: %v", g.rec.sequence())
	}
	if gsess.txActive() {
		t.Error("回滚成功却还报「未提交」")
	}
}

// TestTxBeginFailureKeepsSessionAndClearsFlag 钉 begin 失败那一档：错误照实透出去、
// 「未提交」不亮、但这条会话**不撤**（连接状态与进来时一样，撤它只是多付一次登录）。
func TestTxBeginFailureKeepsSessionAndClearsFlag(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("前置执行失败: %v", err)
	}
	sess := f.page.sess
	f.rec.setFailOn(txBeginMark)
	live := context.Background()
	err := sess.beginTx(live, live, f.driver, f.dsn, sessionContextSQL(f.profile, "gate"))
	f.rec.setFailOn("")
	if err == nil || !strings.Contains(err.Error(), txBeginMark) {
		t.Fatalf("begin 失败没把驱动的原话透出来: %v", err)
	}
	if sess.txActive() {
		t.Error("begin 失败却把「未提交」点亮了：界面上有一批不存在的东西等着提交")
	}
	if got := f.rec.liveConns(); got != 1 {
		t.Errorf("begin 失败把会话撤了（服务端剩 %d 条）：这一次什么都没改，不该多付一次登录", got)
	}
}

// TestEndTxFailureDropsSession 钉口径 5 的另一半：提交／回滚**失败**之后这条会话作废。
// 状态已经不可知（尤其提交失败），留着它就是拿一条不知道有没有那批改动的连接继续跑。
func TestEndTxFailureDropsSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := sessBegin(t, f)
	f.rec.setFailOn(txCommitMark)
	err := sess.endTx(true)
	f.rec.setFailOn("")
	if err == nil {
		t.Fatal("提交失败被吞掉了")
	}
	if sess.txActive() {
		t.Error("收尾失败之后还报「未提交」：指着的是一条已经结束的事务")
	}
	if got := f.rec.liveConns(); got != 0 {
		t.Errorf("收尾失败之后服务端仍挂着 %d 条：那条连接的状态没人知道", got)
	}
	// 下一次执行重拨一条干净的。
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("作废之后那次执行失败: %v", err)
	}
	if got := f.rec.dialCount(); got != 2 {
		t.Errorf("收尾失败之后没重拨（拨号数=%d）", got)
	}
}

// TestClosingTxSessionRollsBackThenClosesConn 钉第 4 类形状：关掉一条带事务的会话，
// 顺序必须是"先结束事务、再关连接"，而且这一族动作**不能把 UI 线程挂住**。
//
// 反序或漏掉前者就是漏一条服务端会话：Go 1.20 的 DB.Close 只遍历 freeConn
// （sql.go:886-891），被未完成 Tx 锁住的那条它碰都不碰，而 Tx 没有 finalizer。
// 按院采购的许可按会话计数，这条比内存贵。
func TestClosingTxSessionRollsBackThenClosesConn(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := sessBegin(t, f)
	f.v.dropSession(sess, "page_closed")
	// 交给收尾协程之后，UI 线程这一侧立刻能读到的是"这条会话不算数了"。
	if !sess.closed.Load() {
		t.Error("dropSession 之后 closed 没落下：页签还认这条会话")
	}
	if sess.txActive() {
		t.Error("会话已关却还报「未提交」")
	}
	if !waitUntil(3*time.Second, func() bool { return f.rec.liveConns() == 0 }) {
		t.Fatalf("带事务的会话没放掉连接（服务端挂着 %d 条）：那条会话会挂到进程退出为止", f.rec.liveConns())
	}
	seq := f.rec.sequence()
	if f.rec.countWith(txRollbackMark) != 1 {
		t.Errorf("收尾回滚句数=%d，期望恰好一次: %v", f.rec.countWith(txRollbackMark), seq)
	}
	if f.rec.countWith(txCommitMark) != 0 {
		t.Errorf("关会话时被当成提交：用户没点提交，那批改动不该写进库: %v", seq)
	}
	// 顺序也钉得住，但钉法要说清：把 releaseTxSession 里那两行换过来（先关连接再回滚），
	// 红的不是"回滚数不到"，而是上面那句 liveConns 等不到 0——`conn.Close()` 会永久堵在
	// Conn.closemu 上（BeginTx 替那条 Tx held 的读锁只有事务结束才放；本机实测，见 sessionExecer）。
	// 这里再看一眼"回滚之后没有别的语句"——那是一段执行被掐在两件事中间。
	for i, q := range seq {
		if q == txRollbackMark {
			for _, later := range seq[i+1:] {
				if strings.Contains(later, sessGateStmt) {
					t.Errorf("收尾回滚之后又发了语句 %q: %v", later, seq)
				}
			}
		}
	}
}

// TestSessionIdentityConflictNeedsBothHalves 钉"换目标时拒绝而不是换连接"那一条判据：
// 只有"事务开着"与"身份不匹配"**同时**成立才算冲突。
//
// 少了前者，档位切换、换库这类正常动作全被拒（这一守卫就成了挡路）；
// 少了后者，就是那条数据损失的路径。
func TestSessionIdentityConflictNeedsBothHalves(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := f.v.sessionFor(f.page, f.driver, f.dsn, f.profile, "gate")
	if f.v.sessionIdentityConflict(f.page, f.driver, f.dsn, f.profile, "gate") {
		t.Error("没有事务时不该报冲突：换目标只是换连接")
	}
	live := context.Background()
	if err := sess.beginTx(live, live, f.driver, f.dsn, sessionContextSQL(f.profile, "gate")); err != nil {
		t.Fatalf("beginTx: %v", err)
	}
	if f.v.sessionIdentityConflict(f.page, f.driver, f.dsn, f.profile, "gate") {
		t.Error("同一目标、事务开着，也不算冲突：那一次执行就该发在这条连接上")
	}
	// 只有作用域这一项变了也算冲突：换库等于换一条会话。
	if !f.v.sessionIdentityConflict(f.page, f.driver, f.dsn, f.profile, "别的库") {
		t.Error("换了目标库却没报冲突：这一次执行会把未提交的那一批换掉")
	}
	if !f.v.sessionIdentityConflict(f.page, f.driver, f.dsn,
		&config.ConnectionProfile{Name: "另一台库", Type: config.ProfileMSSQL}, "gate") {
		t.Error("换了资产却没报冲突")
	}
	// 会话已经没了就没有可丢的东西（nil 那条路必须回 false，否则每次执行都被拒）。
	g := newSessFixture(t, config.ProfileMSSQL, 600)
	if g.v.sessionIdentityConflict(g.page, g.driver, g.dsn, g.profile, "gate") {
		t.Error("页签没有会话时也报冲突")
	}
	if g.v.sessionIdentityConflict(nil, g.driver, g.dsn, g.profile, "gate") {
		t.Error("nil 页签报冲突")
	}
}

// TestSyncTxStateCopiesFromSession 钉"抄而不是记"：页签上那一格永远从会话里的真值读，
// 手工喂一个假的 true 也会被下一次的同步清掉。
//
// 这一条量的正是那条最常见的漏改：事务结束有五条路（提交、回滚、收尾失败、会话被关、
// 连接被驱动判死），逐条去记得改 page.TxOpen 必然漏一条。
func TestSyncTxStateCopiesFromSession(t *testing.T) {
	v := &View{}
	noSess := &QueryPage{ID: "p", TxOpen: true}
	v.syncTxState(noSess) // 没有会话：既不能 panic，也得把格子判成"没事务"
	if noSess.TxOpen {
		t.Error("没有会话却报未提交")
	}
	v.syncTxState(nil) // 关页签之后的空指针不能 panic

	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := sessBegin(t, f)
	f.page.TxOpen = false
	v = f.v
	v.syncTxState(f.page)
	if !f.page.TxOpen {
		t.Error("会话里有事务而页签上没抄过来：那一排按钮不会换成「提交」「回滚」")
	}
	if err := sess.endTx(false); err != nil {
		t.Fatalf("回滚: %v", err)
	}
	f.page.TxOpen = true // 模拟"记得改"的那条路漏了一次反向的清标
	v.syncTxState(f.page)
	if f.page.TxOpen {
		t.Error("事务已经结束而页签上还报「未提交」")
	}
}

// ---------------------------------------------------------------------------
// 第三层：点击链路——守卫真的接在那颗按钮上
// ---------------------------------------------------------------------------

// txPoint 找出工具栏那颗「事务」的真实命中点。x 上限给到 700：这一族排在「停止」后面，
// 左端还会随前面几颗的文案宽度一起挪（与 planPoint 同一条教训）。
func txPoint(t *testing.T, h *resultPanelHarness) f32.Point {
	t.Helper()
	pt, ok := h.revealIn(h.v.TxStart.Clicked(), 8, 40, 700, 260)
	if !ok {
		t.Fatal("工具栏上扫不到「事务」的命中点")
	}
	return pt
}

// staleTxSession 造一条"挂着未提交事务、而身份与这一次点击不同"的会话。
// 白盒构造不是为了省事：点击链路上开不出真事务（buildDSN 钉死真驱动），
// 而这一族要钉的是守卫读不读这一格，不是事务开不开得起来。
func staleTxSession() *pageSession {
	s := &pageSession{
		driver:      "闸门那边的一条旧连接",
		dsnHash:     "0000000000000000",
		profileName: "别的库",
		profileType: config.ProfileMSSQL,
		scope:       "别的库",
	}
	s.txOpen.Store(true)
	return s
}

// TestClickTxWithIdleOffRefusesWithoutDialing 钉「不保持」那一档点事务的答复：
// 说的是这一档的出路（去哪儿改），而且**一次拨号都不发起**。
//
// 端口是黑洞，所以"先拨再拒"那一档的形状是 TxBusy 永远真、状态栏永远停在
// "正在开始事务..."——这一条把它当场区别开。
func TestClickTxWithIdleOffRefusesWithoutDialing(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMSSQL, config.QueryTimeoutUnlimited, "SELECT 1;")
	v := h.v
	v.SetSessionIdleSec(config.SessionIdleOff)
	h.clickAt(txPoint(t, h))
	if v.status != txNeedsSessionText {
		t.Fatalf("「不保持」那一档点事务的答复不对: %q", v.status)
	}
	if page.TxBusy {
		t.Error("被拒绝的一次点击把这一页标成了「事务动作在飞」")
	}
	if page.sess != nil {
		t.Error("「不保持」那一档为一次被拒绝的点击建了会话对象")
	}
}

// TestClickTxWhileInFlightRefusesSecondClick 钉"点了之后到回来之前"那一段：
// 第二下不静默，页面上那颗也**不换名字**（换名只看 TxOpen，而此刻 begin 还没成）。
//
// 这一条同时钉的是 begin 不占执行那一个槽（page.Running 必须仍是 false）：
// 把"开事务"报成"有一条语句在执行中"，用户会去点「停止」，而那里没有可停的东西。
func TestClickTxWhileInFlightRefusesSecondClick(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMSSQL, config.QueryTimeoutUnlimited, "SELECT 1;")
	v := h.v
	v.SetSessionIdleSec(600)
	pt := txPoint(t, h)
	h.clickAt(pt)
	if !page.TxBusy {
		t.Fatalf("点「事务」没把这一页标成动作在飞: %q", v.status)
	}
	if page.TxOpen {
		t.Error("begin 还在黑洞端口上挂着，这一页就报「未提交」了")
	}
	if page.Running {
		t.Error("开事务占了执行那一个槽：「停止」与超时看门狗都不接这一族")
	}
	h.clickAt(pt)
	if v.status != txBusyGuardText {
		t.Fatalf("第二下点事务的答复不对: %q", v.status)
	}
	if !page.TxBusy {
		t.Error("重复点击把在飞的标记清了：下一次真回投会把这一页标成没结束的动作")
	}
}

// TestClickTxWhileThisTabIsRunning 钉跨页签口径在这一族的落点：这一页正在跑查询时
// 点事务，答复是"这一页在跑"，而不是排到"这一页没有会话／没有资产"那一条更没用的话。
func TestClickTxWhileThisTabIsRunning(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMSSQL, config.QueryTimeoutUnlimited, "SELECT 1;")
	v := h.v
	v.SetSessionIdleSec(600)
	h.clickAt(executePoint(t, h))
	if !page.Running {
		t.Fatalf("前置：这一页没跑起来: %q", v.status)
	}
	h.clickAt(txPoint(t, h))
	if v.status != runningTabGuardText {
		t.Fatalf("这一页在跑时点事务的答复不对: %q", v.status)
	}
	if page.TxBusy {
		t.Error("被拒绝的一次点击把事务那一格标成了在飞")
	}
}

// TestClickTxSwapsToCommitAndRollback 钉排布口径：**换两颗，不长三颗**。
//
// 「事务」那颗在已经开着事务的时候还亮着、点下去只得到一句"这一页已经在事务里了"，
// 那是 §6.20 第 2 项那个"点了没反应"的另一种写法。这里钉的不是"屏幕上少了一颗"
// （Hovered() 的电平在控件不再被布局之后会留着，判"不在了"不可信，见 reveal 的抬头），
// 而是**同一块坐标现在点到的是哪一颗**：那块地方原来是「事务」，喂上 TxOpen 之后
// 必须换成「提交」，否则 beginTxMode 就会跑起来、状态栏停到"正在开始事务..."。
//
// 后半段（点「提交」得到 txNoTxText）钉的是那颗按钮的 OnClick 真的接在 finishTx 上。
// 它不是整条成功链路的证据：页签上的 TxOpen 是喂进去的，而 finishTx 读的是会话里的真值
// （没有会话 ⇒ txActive false），成功路径的闸门全在第二层。
func TestClickTxSwapsToCommitAndRollback(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMSSQL, config.QueryTimeoutUnlimited, "SELECT 1;")
	v := h.v
	v.SetSessionIdleSec(600)
	start := txPoint(t, h)

	page.TxOpen = true
	h.frame()
	commit, ok := h.revealIn(v.TxCommit.Clicked(), 8, 40, 700, 260)
	if !ok {
		t.Fatal("页签报「未提交」时工具栏没画出「提交」")
	}
	if _, ok := h.revealIn(v.TxRollback.Clicked(), 8, 40, 700, 260); !ok {
		t.Fatal("页签报「未提交」时工具栏没画出「回滚」")
	}
	// 「事务」让出来的那一格正是「提交」占的：两颗都是两个汉字，同一 Flex 槽位。
	h.clickAt(start)
	if strings.Contains(v.status, "正在开始事务") {
		t.Fatalf("那块地方还归「事务」：三颗并排长出来了（status=%q）", v.status)
	}
	if v.status != txNoTxText {
		t.Fatalf("点了原「事务」的位置，答复不是「提交」那颗的: %q", v.status)
	}
	h.clickAt(commit)
	if v.status != txNoTxText {
		t.Fatalf("点「提交」的答复不对: %q", v.status)
	}
	if page.TxBusy {
		t.Error("这一页没有事务却把动作标成了在飞：那两颗按钮会一直拒到底")
	}
}

// TestExecuteAndPlanRefusedWhenTxTargetChanged 钉第 3 类形状在**点击链路**上的落点：
// 挂着未提交事务而目标变了时，「执行」与「执行计划」两颗都拒绝，
// 并且**不动那条旧会话**（动了就等于回滚，界面上什么都没说）。
//
// 守卫必须排在 sessionFor 之前——把它挪到之后，旧会话会先被 dropSession 关掉，
// 这一条读到的就是 closed 为真。
func TestExecuteAndPlanRefusedWhenTxTargetChanged(t *testing.T) {
	for _, tc := range []struct {
		name   string
		click  func(t *testing.T, h *resultPanelHarness) f32.Point
		action string
	}{
		{"执行", executePoint, "执行查询"},
		{"执行计划", planPoint, "取执行计划"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, page := newTimeoutHarness(t, config.ProfileMSSQL, config.QueryTimeoutUnlimited, "SELECT 1;")
			v := h.v
			v.SetSessionIdleSec(600)
			stale := staleTxSession()
			page.sess = stale
			h.clickAt(tc.click(t, h))
			// 这四条用 Errorf 不用 Fatalf：状态那句是"守卫在不在"，后三条是"守卫排在哪"。
			// 把守卫挪到 sessionFor 之后时四条会一起红，而只有先判状态就把测试停掉的话，
			// 次序那一条永远读不到——只剩一条"答复不对"，看不出是被换掉了还是被挪后了。
			if want := txGuardRefusal(tc.action); v.status != want {
				// 空串是"这一次点击一路走到了 beginTabRun"：那里只写 page.Status，
				// v.status 要等后台结果回投才动，所以它在断言这一刻本来就是空的。
				t.Errorf("答复不对: %q，期望 %q", v.status, want)
			}
			if page.Running {
				t.Error("被拒绝的一次点击还是把这一页标成了执行中")
			}
			if stale.closed.Load() {
				t.Fatal("旧会话被关掉了：服务端随断连回滚，用户改了没提交的那一批就这么没了")
			}
			if page.sess != stale {
				t.Error("页签的会话被换成了另一条，未提交的那一批跟着连接丢了")
			}
		})
	}
}
