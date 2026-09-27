package sql_query

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
)

// §6.20 第 1 项的「会话模式」。这一族要修的形状在取证那一行就写清了：`executeQuery`
// 每次点「执行」都 `sql.Open` → `Conn` → 出函数 `Close()`（见 withScopedConn），于是
//
//   - `#temp` 表、`CREATE TEMP TABLE`、`ALTER SESSION SET NLS_*`、`SET DATEFORMAT`
//     这类**会话级状态跨点击留不住**，第二下点执行就已经换了一条连接；
//   - 每次执行都重新登录一次（本机几毫秒，远端几十毫秒到几秒）；
//   - 想按服务端会话去查自己那条连接（`sp_who2`／`pg_stat_activity`）没有稳定身份可读。
//
// 四条口径：
//
//  1. **一个页签一条物理连接**，与执行状态一样按页签存（§6.20.3 那次「状态搬家」是它的前置）。
//     切页签、改 SQL、反复执行都不重拨；换资产、改连接串、换目标库/Schema 才重拨
//     （判据就是 matches 那四项，少一项的症状都是"查询发到一条不是用户以为的那条连接上"）。
//  2. **没有执行的时候才计时**：连接空闲满一个档位才回收（默认 10 分钟），正在跑的那一条
//     不会被回收手掐断。这一条是「现场挂着五六个页签、而按院采购的许可可能按会话计数」
//     与「临时表要跨点击活着」之间的折衷，两头都在设置里给得出话。
//  3. **失败的那一次不留会话**：取消、超时、执行报错三种收尾都把会话关掉，下一次点执行重拨。
//     理由不是省事——ctx 取消之后 `database/sql` 把那条专用连接判死还是留着，取决于驱动，
//     而本批一次真库都没连过、验不了。用一次重拨换掉"第二下点执行报 broken pipe"。
//  4. **不保持（idle=0）就是本项之前的行为**：每次执行结束断开，残留事务由服务端随断连回滚。
//     留着这一档是因为持久会话不是纯收益，现场要能一句话关掉它。
//
// 事务模式（用户显式 BEGIN／提交／回滚）是这一批的**下一档**，落地记录在 §6.20.9：
// 它要新增工具栏动作按钮，而那一族的排布只有真机判得（§6.20.7 实机待验第 ③ 条同一条理由）。
// 这一批先把它的前提做出来——会话级回滚安全网（见 sessionGuardRollbackSQL），以及"一条连接、
// 一个可报名字"的那个身份。锁内那两个事务方法（beginTx／endTx）也在这里，因为事务必须开在
// 这条页签独占的连接上；界面上那一颗颗按钮与它们的话术在 tx_mode.go。

// pageSession 是一个页签独占的那条物理连接。
//
// 线程纪律（与 §6.20.3 那次「执行状态搬家」同一条）：`page.sess` 这个指针**只在 UI 线程读写**——
// 点「执行」那一刻由 sessionFor 取好会话，再把指针当参数带进协程；协程只碰 borrow／giveBack，
// 不再回头改页签上的字段。关页签与 Shutdown 也都在 UI 线程，所以「谁写这个指针」只有一处。
//
// `mu` 只护连接资源本身（`db`/`conn`/计时器）。**UI 线程一律不许排队等这把锁**：
// 拨号在它里面，而 §6.20.3 实测 MSSQL／PG 对黑洞端口的预登录拨号 5 秒不响应 ctx。
// 因此界面上要读的那两样（工具栏的会话编号、"该不该关掉"的标记）走原子，不抢锁。
type pageSession struct {
	mu sync.Mutex

	// 这四样是「这条会话属于谁」的身份，建好之后不变；变了就重拨（见 matches）。
	// 里面**没有连接串**：DSN 带口令，不该在内存里以明文多活一份，也不该出现在任何日志里。
	driver      string
	dsnHash     string
	profileName string
	profileType config.ProfileType
	scope       string

	db   *sql.DB
	conn *sql.Conn
	// id 是给工具栏那一格读的会话编号副本，closing 是「已经没人认领这条会话了，
	// 拿到锁就关」。这两样放原子而不是放进 mu，是因为**拨号会长时间持有 mu**：
	// §6.20.3 实测 MSSQL／PG 对黑洞端口的预登录拨号 5 秒不响应 ctx，而工具栏每帧要读
	// 一次编号、关页签与 Shutdown 也要碰这条会话。它们若去抢那把锁，症状就不是
	// "这一页还在连"而是"整个窗口钉住"——界面线程等一把拨号占住的锁，等多久没人知道。
	//
	// 读侧因此一律不抢锁：id 只在拨号成功与关闭时写（都在锁里），读到旧值的最坏结果
	// 是那一格晚一帧显示；写侧（closing）拿不到锁或对方正忙时只落一个标记，
	// 由 borrow／giveBack 在收尾时按它把连接放掉。
	id      atomic.Value // string
	closing atomic.Bool
	// busy 表示这条连接此刻正在被一次执行使用，空闲回收不许动它。
	busy bool
	// tx 是这一页显式开着的那条事务（§6.20 第 1 项的「事务模式」那一半）。
	// 与 conn 一样只在 mu 里读写；界面上那一格读的是下面那份原子副本。
	tx *sql.Tx
	// txOpen 是 tx 的原子副本，理由与 id 同一条：工具栏每帧要读「未提交」，
	// 而这一把锁可能正被一次拨号或一条 Begin/Commit 占着。写它的三处（beginTx／
	// endTxLocked／closeLocked）都已经在这把锁里。giveBack 里事务那一段**不写它**——
	// Go 1.20 的 *sql.Tx 没有"还在不在"的可读判据，在那里清状态等于猜。
	txOpen atomic.Bool
	// closed 是"这条会话的连接资源已经放掉"。它是 atomic 而不是普通 bool：
	// matches（判"还能不能复用"）在锁**外**读它——那一条判据读的是身份四项，
	// 为它去抢一把正被拨号占住的锁不值当，而 -race 之外的场合"锁外读 bool"看着也没错。
	closed atomic.Bool
	idle   *time.Timer
	// idleSec 是挂计时器时用的那一档：每次收尾挂表时按它对表，不回头读 View 的活字段
	// （与超时档位同一条快照纪律——设置在排版里改、回收在计时器里跑）。
	// 它是原子而不是普通 int：sessionFor 在 UI 线程上改档（复用路径每次执行都改一次），
	// 而读它的是计时器回调，两边都不该为这一个小整数去抢那把可能被拨号占住的锁。
	idleSec atomic.Int64
}

// sessionExecer 是执行路径真正需要的那两个方法。`*sql.Conn` 与 `*sql.Tx` 都满足它，
// 于是"这一句发在连接上"与"这一句发在事务里"走的是同一条代码路径，而不是两套执行器。
//
// 事务开着时必须交 Tx，不能图省事继续交 conn。**本机实测**（go1.20 ＋ 一台只回
// driver.ErrBadConn 的记录型假驱动）：
//   - 走 `Conn.ExecContext` 不报错、语句照发到同一条物理连接上；可一旦那一句被驱动判死
//     （用户点「停止」、超时看门狗、断线），database/sql 的收尾会去 `Conn.close(err)`，
//     而 `Conn.BeginTx` 替那条 Tx 持有的 `closemu` 读锁只有事务结束才放 ⇒
//     **这一次 ExecContext 永远不返回**：执行协程泄漏、页签停在「执行中」，
//     而此后每条收尾路都只拿到 "sql: connection is already closed"。
//   - 走 `Tx.ExecContext` 立刻返回 `driver: bad connection`，事务自己结束，连接放得掉。
//
// 一句话：这一条断的不是"另一条路会报错"，而是**"结束事务"这个动作必须留在执行路径上**。
type sessionExecer interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
}

// sessionDSNHash 取连接串的摘要而不是原文。摘要只用来判「连接串变了没有」，
// 日志里也只打它的前 8 位（不可逆，也不含口令）。
func sessionDSNHash(driver, dsn string) string {
	sum := sha256.Sum256([]byte(driver + "\x00" + dsn))
	return hex.EncodeToString(sum[:])
}

// matches 报告「这条会话还能给这一次执行用吗」。
func (s *pageSession) matches(driver, dsn, profileName string, typ config.ProfileType, scope string) bool {
	if s == nil || s.closed.Load() {
		return false
	}
	return s.driver == driver && s.dsnHash == sessionDSNHash(driver, dsn) &&
		s.profileName == profileName && s.profileType == typ && s.scope == scope
}

// sessionKey 给日志用的一小段身份：资产名 + 不可逆摘要前缀。
func (s *pageSession) sessionKey() string {
	if s == nil {
		return "none"
	}
	hash := s.dsnHash
	if len(hash) > 8 {
		hash = hash[:8]
	}
	return fmt.Sprintf("%s/%s", s.profileName, hash)
}

// sessionFor 取（必要时新建）这一页该用的那条会话。**只在 UI 线程调用**：
// 它写 page.sess，而那个指针的写方只许有这一处（见 pageSession 的线程纪律）。
//
// 返回 nil 有三种意思，且都指向同一条出路"这一次按旧路走"：这一页没有页签归属、
// 认不出资产身份、或档位选了「不保持」。第三种因此不需要 withSessionConn 再判一次档位
// ——判定只在这里做一次快照，与熔断行数、超时档同一条纪律。
//
// 这里不拨号：点「执行」但连接信息读不出来的那些路径不该先付一次登录。
func (v *View) sessionFor(page *QueryPage, driver, dsn string, p *config.ConnectionProfile, scope string) *pageSession {
	if page == nil || p == nil || v.sessionIdleSec == config.SessionIdleOff {
		return nil
	}
	sess := page.sess
	if sess.matches(driver, dsn, p.Name, p.Type, scope) {
		// 档位可能在这一档之间被改过：复用路径也按当前设置登记，回收才按最新那一档走。
		// 只写原子，不抢锁——这把锁可能正被一条拨号占着（见 dropSession）。
		sess.idleSec.Store(int64(v.sessionIdleSec))
		return sess
	}
	if sess != nil {
		// 身份变了：先把旧的关掉。留着它的代价不是内存，是那条会话在服务端还挂着
		// 上一个目标库的作用域，直到空闲档到点为止。
		v.dropSession(sess, "target_changed")
	}
	fresh := &pageSession{
		driver:      driver,
		dsnHash:     sessionDSNHash(driver, dsn),
		profileName: p.Name,
		profileType: p.Type,
		scope:       scope,
	}
	fresh.idleSec.Store(int64(v.sessionIdleSec))
	page.sess = fresh
	return fresh
}

// sessionIdentityConflict 报告「这一页挂着未提交事务，而这一次点击的目标与那条会话不是
// 同一个」。**只在 UI 线程调用**，且不抢锁：txActive 与 closed 都是原子，身份五项里
// 除了 closed 全是建好之后不再改的字段。
//
// 这一判存在的理由是一条具体的数据损失：sessionFor 在身份变化时会 dropSession 旧的再重拨，
// 而自动提交那一路"丢掉旧会话"丢掉的只是空转的连接；事务开着时同一段代码丢掉的是
// 用户改了还没提交的那一批——服务端随断连回滚，界面上一个字都不会说。
// 宁可拒绝这一次点击，让它把话说清。
func (v *View) sessionIdentityConflict(page *QueryPage, driver, dsn string, p *config.ConnectionProfile, scope string) bool {
	if page == nil || p == nil {
		return false
	}
	sess := page.sess
	if !sess.txActive() {
		return false
	}
	return !sess.matches(driver, dsn, p.Name, p.Type, scope)
}

// borrow 必要时拨号、把作用域切好，然后交出那条连接。
//
// 拨号用调用方给的 ctx（一次执行的那条），所以「黑洞端口」那一族闸门在这里的形状和
// 以前完全一致：连接阶段本身可被取消，也可被超时看门狗放掉。
func (s *pageSession) borrow(ctx context.Context, driver, dsn, scopeSQL string) (sessionExecer, error) {
	if s == nil {
		return nil, fmt.Errorf("页签没有会话")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureLocked(ctx, driver, dsn, scopeSQL); err != nil {
		return nil, err
	}
	s.busy = true
	// 事务开着就把 Tx 交出去。走 conn 也"能用"（本机实测不报错，见 sessionExecer 那段），
	// 但那一句落在 Tx 的簿记之外，而一次被驱动判死的语句会因此永久堵在 Conn.closemu 上。
	// 交出去之后两条路径共用同一个 sessionExecer，"这一句发在事务里"因此不需要第二套执行器。
	if s.tx != nil {
		return s.tx, nil
	}
	return s.conn, nil
}

// ensureLocked 把连接拨到"可用"：必要时拨号、切作用域、读服务端编号。
//
// 拆出来只为了事务那一族——beginTx 要在**同一把锁里**接着调 BeginTx，
// 而 borrow 自己就带着这把锁，事务那侧再调一次就是自死锁。
// 拨号那一段的语义一字未改（含 closing 标记的让路），所以 §6.20.8 那族闸门照旧。
func (s *pageSession) ensureLocked(ctx context.Context, driver, dsn, scopeSQL string) error {
	if s.closed.Load() {
		return sql.ErrConnDone
	}
	if s.conn == nil {
		db, err := sql.Open(driver, dsn)
		if err != nil {
			return err
		}
		// 一条会话对应服务端的一个连接：上限钉死 1，不给连接池留第二次登录的位置。
		db.SetMaxOpenConns(1)
		conn, err := db.Conn(ctx)
		if err != nil {
			_ = db.Close()
			return err
		}
		s.db = db
		s.conn = conn
		diagnostics.Schemaf("sess.dial %s", s.sessionKey())
		if scopeSQL != "" {
			if _, err := conn.ExecContext(ctx, scopeSQL); err != nil {
				// 作用域切不过去就等于这条会话不可信：立刻关掉，别让它带着半个作用域留下。
				s.closeLocked("scope_failed")
				return err
			}
		}
		s.id.Store(readSessionIdentity(ctx, conn, s.profileType))
		if s.closing.Load() {
			// 拨号这段时间里页签被关掉、或整窗在退出（dropSession 拿不到这把锁，
			// 只落了标记）。这条连接不是用户要的那一条了：当场放掉，别让它在服务端
			// 挂成一个没人认领的会话——那正是「按会话计许可」最怕的形状。
			s.closeLocked("dropped_while_dialing")
			return sql.ErrConnDone
		}
	}
	// 复用路径不重发作用域那一句：scope 已经在 matches 的身份里，换了就得重拨，
	// 重发一次只是把每次执行多付一个往返写进常态。
	return nil
}

// beginTx 在这一页的会话上开一条事务。调用方是协程（拨号与 Begin 都是往返），
// 页签上的可见状态由回投去同步 page.TxOpen，这里只管锁内的真值。
//
// **begin 语句由驱动本体发**，本工具不自己拼一句方言 BEGIN。四家驱动在这一步**形状完全不同**
// （本轮从 go.mod 钉的四个版本源码读出来的，不是猜的）：go-mssqldb v1.7.2 走 TDS 的
// BeginXact 请求（带隔离级 header，服务端回 envBeginTran 环境令牌，**没有文本语句**）；
// lib/pq v1.10.9 发文本 `BEGIN READ WRITE`；go-sql-driver/mysql v1.8.1 发
// `START TRANSACTION`；**go-ora v2.8.19 一个字节都不发**——只把连接上的 `autoCommit`
// 翻成 false 就返回，真正的往返在 Commit/Rollback（TNS 操作码 0xE/0xF）。
// 自己拼一句 BEGIN 就要抄这张四行表，而它**在 Oracle 上根本没有可拼的东西**——
// 抄出来的第二真值正是 [[db-driver-type-mapping]] 记过的形状。
//
// 两个 ctx 不是手滑写重复了，是 Go 1.20 的 database/sql 只给了这一个形状：
//   - `ctx` 只管**拨号那一段**（黑洞端口上实测 5 秒不认账的那一段，能取消的就这一段）；
//   - `liveFor` 会成为这条 Tx 自己的 ctx，而 `Tx` 没有任何换 ctx 的方法
//     （sql.go:2164-2521 那 20 个方法、公开的 12 个里，没有一个是读或换 ctx 的），一次定终身。
//     `Tx.Commit()` 第一件事就是查这条 ctx（sql.go:2246-2253）：已经完事就直接返回
//     ctx.Err() 并把事务回滚掉。所以这里绝不能传"这一次点击"的那条 ctx——
//     begin 的协程一结束它就随 defer cancel 作废，之后每次点「提交」都会拿到
//     "context canceled"，而界面上那格「未提交」是真的。调用方给 lifecycle ctx，
//     含义是"活着直到退出程序"，退出时它作废，那时提交失败也正是我们要的结果。
//
// 失败时**不撤会话**：口径 3 说的是"已经拨通之后那一次执行干不干净"，而 Begin 失败
// 只有两种结果——要么事务没开起来（连接状态与进来时一样），要么驱动把连接判死了
// （database/sql 会自行丢弃它，下一次 ensureLocked 重拨）。两种都不需要在这里额外做什么。
func (s *pageSession) beginTx(ctx, liveFor context.Context, driver, dsn, scopeSQL string) error {
	if s == nil {
		return fmt.Errorf("页签没有会话")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureLocked(ctx, driver, dsn, scopeSQL); err != nil {
		return err
	}
	if s.tx != nil {
		return fmt.Errorf("这一页已经有一条开着的事务")
	}
	tx, err := s.conn.BeginTx(liveFor, nil)
	if err != nil {
		return err
	}
	s.tx = tx
	s.txOpen.Store(true)
	// 事务开着就不许空闲回收动手：那十分钟里用户改的东西会被服务端悄悄吐掉。
	// 这里 Stop 的是"上一次收尾挂上的那一颗"。它**不是那道挡得住回收的防御**——
	// 真正的防御是回收回调里那句 tx 判据（`reap` 走不到 closeLocked）：把这里的 Stop
	// 整段撤掉，本族 21 条闸门实测全绿（到点那一次照样被 tx 判据挡住，事务结束时
	// endTx 又重挂一颗）。留着它省不下任何用户可感的东西，只省一次空转的回调，
	// 但它让"回收为什么不会掐到事务"这件事有两个落点，而不是只靠一个回调里的判断。
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
	diagnostics.Schemaf("sess.tx_begin %s", s.sessionKey())
	return nil
}

// endTx 收尾一条事务：commit=true 提交，false 回滚。
//
// **不可取消**：调用方给的是 lifecycle ctx，不是"停止"或超时看门狗那条。
// COMMIT 发出去之后再掐它，结果是不可知的（服务端可能已经收下），
// 而界面上没有任何一句话能说清"我点了停止，那批数据到底写进去没有"。
// 让「停止」在这一步保持停用、让那两颗按钮在协程回来前不可点，比给一个假的下半脚安全。
func (s *pageSession) endTx(commit bool) error {
	if s == nil {
		return fmt.Errorf("页签没有会话")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.endTxLocked(commit)
}

func (s *pageSession) endTxLocked(commit bool) error {
	if s.tx == nil {
		return fmt.Errorf("这一页没有开着的事务")
	}
	tx := s.tx
	var err error
	if commit {
		err = tx.Commit()
	} else {
		err = tx.Rollback()
	}
	// 无论成败都把状态清掉：database/sql 在 Commit/Rollback 之后就把这条 Tx 判成
	// 已完成，重试第二次只会拿到 ErrTxDone，而不是"再把那批写一次"。留着"未提交"
	// 那一格反而会指着一条已经结束的事务。
	s.tx = nil
	s.txOpen.Store(false)
	if err != nil {
		// 提交或回滚失败 ⇒ 这条连接的状态不可知（提交失败尤其如此）。按口径 3 处理：
		// 不留会话，下一次点执行重拨一条干净的。
		s.closeLocked("tx_end_failed")
		diagnostics.Schemaf("sess.tx_%s_failed %s err=%v", txVerbLabel(commit), s.sessionKey(), err)
		return err
	}
	diagnostics.Schemaf("sess.tx_%s %s", txVerbLabel(commit), s.sessionKey())
	s.armIdleLocked()
	return nil
}

func txVerbLabel(commit bool) string {
	if commit {
		return "commit"
	}
	return "rollback"
}

// txActive 报告这一页此刻是不是挂着未提交的事务。UI 线程专用：只读原子，不抢锁。
func (s *pageSession) txActive() bool {
	if s == nil {
		return false
	}
	return s.txOpen.Load()
}

// txStateOf 把页签上的两个布尔量折成工具栏与状态栏要的那一句。
// 抽成纯函数是为了让「未提交那一格只在事务开着时出现」「两颗按钮只在事务开着时出现」
// 这两条能在不排版的情况下断言——它们在空态里压根不排版，像素闸门够不着。
func txStateOf(txOpen, txBusy bool) string {
	switch {
	case txBusy:
		return "事务处理中"
	case txOpen:
		return "未提交"
	}
	return ""
}

// txGuardRefusal 是"这一页挂着未提交事务，而这个动作会把它换掉或丢掉"时的那句话。
// 口径：宁可拒绝一次动作，也不悄悄把用户改的数据吐掉——静默回滚的症状是"我明明提交了
// 一部分，怎么全没了"，而这句话在现场是没法事后追查的。
func txGuardRefusal(action string) string {
	return "这一页有未提交的事务，先点「提交」或「回滚」再" + action
}

// giveBack 收尾。keep=false（取消／超时／报错那一次，口径 3）直接关掉；
// keep=true 时先给一次会话级回滚的安全网，再按档位挂空闲回收。
//
// 事务开着时这一条改道：不关会话、不发安全网、不挂回收（见下面那段）。
func (s *pageSession) giveBack(keep bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.busy = false
	if s.closed.Load() {
		return
	}
	if s.closing.Load() {
		// 页签被关掉或整窗在退出：dropSession 当时要么抢不到锁（正拨号），要么见着 busy
		// 不敢关，两条都把它交到这里来收。事务也一样放掉——用户已经把这一页关了。
		s.closeLocked("page_dropped")
		return
	}
	if s.tx != nil {
		// 事务开着：这一次失败**不撤会话**——撤了就没有「回滚」的对象，用户在那之前
		// 写进去的东西跟着连接一起没了，而这正是事务模式要避免的形状。
		// 也不发安全网（那一句会当场把用户正攒着的那批改动吐掉，
		// 而"点回滚之前先看一眼错误"是这个模式存在的全部理由），也不挂回收计时器。
		//
		// 这里**不追问"那条事务还在不在"**：Go 1.20 的 `Tx` 没有可读的判据
		// （sql.go:2164-2521 那 20 个方法里 `isDone` 是私有的，公开的 12 个只有
		// Commit／Rollback 与 Prepare／Stmt／Exec／Query／QueryRow 那一族，问不出"还在不在"，
		// 而拿 Rollback 去探会把还活着的事务当场撤掉）。四家后端在这里也不一样——
		// PG 报错后事务进 aborted 状态（还能 Rollback、不能再用），MSSQL 看错误等级。
		// 所以不猜：界面继续报「未提交」，定案交给下一次点「提交」/「回滚」——
		// 真已经被服务端带走了，endTxLocked 就拿得到明确失败，并按 txSessionLostText
		// 作废这条会话。「先看一下错误再决定回滚」这条主用途不受影响。
		if !keep {
			diagnostics.Schemaf("sess.run_failed_in_tx %s", s.sessionKey())
		}
		return
	}
	if !keep {
		s.closeLocked("run_failed")
		return
	}
	if guard := sessionGuardRollbackSQL(s.profileType); guard != "" {
		// 安全网只在「保持」这一档才需要：不保持时连接随执行结束就关，服务端自己回滚，
		// 那正是本项之前的行为。保持时若无人回滚，用户脚本里那句没 COMMIT 的 BEGIN
		// 会带着行锁空闲到档位到点——现场那侧读到的就是"没人动，临床查询却被挡住了十分钟"。
		// ctx 用 Background 而不是那次执行的：取消之后那条已经废了，而这一句必须发出去。
		s.execGuardLocked(guard)
	}
	s.armIdleLocked()
}

// execGuardLocked 发安全网那一句。错误一律不看：它只是一条"如果开着事务就回滚"，
// 发不出去的最坏结果与今天不保持那一档时断连回滚失败是同一件事，
// 而在这里报错会把一次已经成功的执行说成失败。
func (s *pageSession) execGuardLocked(stmt string) {
	if s.conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), sessionGuardTimeout)
	defer cancel()
	_, _ = s.conn.ExecContext(ctx, stmt)
}

// sessionGuardTimeout 给安全网那一句的时间上限。它只是一条 IF/ROLLBACK，正常在毫秒级；
// 上限存在的理由是"别让它把收尾挂住"——挂在一条已经不服务的连接上时，
// 让驱动自己去决定等多久是不可控的。
const sessionGuardTimeout = 5 * time.Second

// armIdleLocked 挂（或换）空闲回收的计时器。
//
// 只在「保持」那一档才走到这里：选了「不保持」时 sessionFor 根本不建会话（返回 nil，
// 由 withSessionConn 退回一次性连接的旧路），所以 sec<=0 在这里是一道"到点也没人挂表"的
// 兜底——档位是活字段（复用路径每次执行改一次），万一读到 0 也不该 panic 出一个
// 立刻到点的计时器（time.AfterFunc 收到 0 就是"马上响"，会把正在用的连接当场关掉）。
func (s *pageSession) armIdleLocked() {
	sec := int(s.idleSec.Load())
	if sec <= 0 || s.closed.Load() {
		return
	}
	if s.idle != nil {
		s.idle.Stop()
	}
	s.idle = time.AfterFunc(time.Duration(sec)*time.Second, s.reap)
}

// reap 是空闲回收那颗计时器到点后的动作：正在用、或正挂着未提交事务的连接都不许动。
//
// 单独成一个方法只为一件事：`Timer.Stop()` 挡不住**已经 fired** 的回调（它可能正好
// 卡在等这把锁上，Stop 返不返都无所谓），所以「事务开着时回收必须让路」这条判据
// 没法靠摆时间赛跑来钉。闸门直接调这个方法，就是"回收器已经在路上、事务在这之前
// 一刻被点开"那个竞态的形状。
//
// 但这一句 tx 判据是本族**唯一**挡得住回收的防御，别把它读成"还有另一道"：把 beginTx
// 里那句 `idle.Stop()` 整段撤掉，本族 21 条闸门实测全绿（变异见 §6.20.9 的表）——到点那
// 一次照样被这里挡住，事务结束时 endTx 又重挂一颗表。§6.20.7 那条「两条防御各配一道
// 闸门」在这个形状上照办不了：Stop 省下的只是一次空转的回调，它不为任何用户可感的行为
// 承重，所以也不给它编一道闸门。
func (s *pageSession) reap() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() {
		return
	}
	if s.busy {
		// 到点时这一页还在跑：什么都不做。这里不重排队——执行结束时 giveBack 一定会
		// 重新挂一次表（保持）或把连接关掉（不保持），在这里再挂一个只是让一次长跑
		// 变成每档一次的空转。
		return
	}
	if s.tx != nil {
		// 到点时这一页挂着未提交的事务：回收**不许**动手。症状说清——掐掉一条带事务的
		// 连接＝服务端把用户改的东西吐掉，而界面上那格「未提交」直到下一次回投之前还亮着。
		return
	}
	s.closeLocked("idle")
}

// closeLocked 释放连接资源。调用方必须持有 mu。
func (s *pageSession) closeLocked(reason string) {
	if s.conn == nil && s.db == nil && s.closed.Load() {
		return
	}
	s.closed.Store(true)
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
	// 编号跟着连接一起作废：SPID 是那条会话的号码，会话没了还把它画在工具栏上，
	// 读到的就是一个指向不存在对象的号码。「未提交」那一格同理——事务是跟着连接走的，
	// 连接放掉了还报"未提交"，指的就是一个已经结束的事务。
	s.id.Store("")
	tx, conn, db := s.tx, s.conn, s.db
	s.tx, s.conn, s.db = nil, nil, nil
	s.txOpen.Store(false)
	if tx != nil {
		// 事务还开着就把连接指针丢掉，会**漏一条服务端会话**：`DB.Close()` 只关"空闲"
		// 连接（Go 1.20 sql.go:886-891 那个循环遍历的是 freeConn），被一条未结束 Tx 锁住
		// 的那条它碰都不碰，而 Tx 没有 finalizer（整个 sql.go 里 SetFinalizer 零命中）。
		// 放着不管＝那条会话在服务端挂到进程退出为止，正是「按会话计许可」最怕的形状。
		// 所以顺序必须是先结束事务、再关连接，不能反。反了的形状本机实测过（同一台假驱动）：
		// `conn.Close()` 不是"关掉一条还在用的连接"，是**永远堵在那里**——BeginTx 替那条 Tx
		// 持着的 `closemu` 读锁只有事务结束才放，而驱动侧连一个字节都收不到，
		// 后面的 `db.Close()` 也就永远走不到。回滚才是解开这把锁的那一步。
		//
		// 但 `Tx.Rollback()` 是一次网络往返且**不接受 ctx**（sql.go:2313 → withLock 里
		// 直接发），而 closeLocked 有三条来自 UI 线程的调用路（关页签、换目标、退出），
		// 本族那条"UI 线程一律不许等这把锁"的纪律在这里同样成立。于是把这三样资源整个
		// 交给一条收尾协程：调用方拿到的已经是"这条会话不算数了"（closed 置了、指针清了），
		// 回滚何时到、连接何时关不再影响任何能被读到的状态。
		// 退出程序时这条协程可能跑不完——那时进程没了，套接字随内核关掉，服务端照例回滚，
		// 与「不保持」那一档断连回滚是同一个结局。
		go releaseTxSession(tx, conn, db)
	} else {
		releaseConnSession(conn, db)
	}
	diagnostics.Schemaf("sess.close %s reason=%s", s.sessionKey(), reason)
}

// releaseConnSession 关掉连接资源。错误一律不看：这里已经在放资源，
// 报出来的错没有接收方，而把它返出去会让一次已经成功的执行变成"收尾失败"。
func releaseConnSession(conn *sql.Conn, db *sql.DB) {
	if conn != nil {
		_ = conn.Close()
	}
	if db != nil {
		_ = db.Close()
	}
}

// releaseTxSession 结束事务后再放连接。见 closeLocked 里那个顺序。
func releaseTxSession(tx *sql.Tx, conn *sql.Conn, db *sql.DB) {
	_ = tx.Rollback()
	releaseConnSession(conn, db)
}

// dropSession 关掉一条会话（目标变更、页签关闭、退出）。
//
// 这一句**不许阻塞在 UI 线程上**，所以它不排队等锁：
// 锁被拨号占住（黑洞端口上实测可达几十秒）、或这条连接正被一次执行用着时，
// 它只落一个「该关了」的标记就返回，由 borrow／giveBack 在收尾时按标记放掉连接。
// 抢得到锁且没人正忙，才当场关。
func (v *View) dropSession(sess *pageSession, reason string) {
	if sess == nil {
		return
	}
	if !sess.mu.TryLock() {
		sess.closing.Store(true)
		diagnostics.Schemaf("sess.close_pending %s reason=%s", sess.sessionKey(), reason)
		return
	}
	defer sess.mu.Unlock()
	if sess.busy {
		// 正执行到一半：这里 conn.Close() 会与另一头的读取抢同一条连接，
		// 而那次执行无论成败都会走 giveBack——交给它关，语义一样，少一处并发。
		sess.closing.Store(true)
		diagnostics.Schemaf("sess.close_pending %s reason=%s", sess.sessionKey(), reason)
		return
	}
	sess.closeLocked(reason)
}

// dropPageSession 在页签被关掉时摘掉它那条会话。关页签不询问服务端也不回滚：
// 断连本身就是回滚（与「不保持」那一档同一条语义），而这里连"要不要保留"都没法问——
// 用户已经把这页关了。
func (v *View) dropPageSession(page *QueryPage) {
	if page == nil || page.sess == nil {
		return
	}
	if page.TxOpen {
		// 未提交的那一批跟着这一页一起没了。这里不问、不弹窗、也不改主意，只留一句日志：
		// 现场说"我改的东西不见了"时，取证要能分辨这是关页签关掉的，还是提交失败丢掉的
		// （后者的 tag 是 sess.tx_commit_failed）。§6.20.2 待拍 ⑥ 那条"本路线不新增
		// 删除/确认类动作"在这里同样成立：补一道确认只是把用户已经做完的决定问第二遍。
		diagnostics.Schemaf("sess.tx_dropped_with_page %s", page.sess.sessionKey())
	}
	v.dropSession(page.sess, "page_closed")
	page.sess = nil
}

// dropAllSessions 收回所有页签的会话，由 Shutdown 调用。
func (v *View) dropAllSessions() {
	for _, p := range v.pages {
		v.dropPageSession(p)
	}
}

// sessionIdentity 给工具栏那一格读数：会话没了就返回空编号。
// 它在 UI 线程每帧取一次，所以**只读原子副本、不抢那条会话的锁**——拨号会长时间持锁
// （见 id 字段的注释），在这里抢锁的症状不是"这一页还在连"而是整个窗口卡住。
// 会话关闭时 closeLocked 把副本写成空串，所以这里连 closed 都不用看；
// profileType 建好之后不再改，与 idleSec／dsnHash 那几项同一条"身份不变"的规矩。
func sessionIdentity(page *QueryPage) (config.ProfileType, string) {
	if page == nil || page.sess == nil {
		return "", ""
	}
	s := page.sess
	id, _ := s.id.Load().(string)
	return s.profileType, id
}

// sessionIdentitySQL 是「问服务端要我这一条会话的编号」那一句，逐方言一份。
//
// 四句都只读**自己那一条**后端，不需要任何跨用户权限——这一点是特意挑的：
// `sp_who2`、`v$session`、`information_schema.INNODB_TRX` 那类读法要 PROCESS／
// SELECT ANY DICTIONARY，现场常用的只读账号未必有，而这一格读不到就不显示，
// 不该因为权限而把一次正常执行说成失败。
func sessionIdentitySQL(typ config.ProfileType) string {
	switch typ {
	case config.ProfileMSSQL:
		return "SELECT @@SPID"
	case config.ProfileMySQL:
		return "SELECT CONNECTION_ID()"
	case config.ProfilePostgres:
		return "SELECT pg_backend_pid()"
	case config.ProfileOracle:
		return "SELECT SYS_CONTEXT('USERENV','SID') FROM DUAL"
	}
	return ""
}

// readSessionIdentity 在拨号之后读一次会话编号。任何失败都换回空串而不是错误：
// 这一格是给人拿着数字去服务端日志里对号用的，读不到不影响执行本身。
//
// 扫描目标是 `any` 而不是 string：@@SPID／CONNECTION_ID()／pg_backend_pid() 回整数，
// SYS_CONTEXT 回字符串，四家都要能接住，而 `database/sql` 对 `*any` 是原样赋值。
func readSessionIdentity(ctx context.Context, conn *sql.Conn, typ config.ProfileType) string {
	stmt := sessionIdentitySQL(typ)
	if stmt == "" || conn == nil {
		return ""
	}
	var raw any
	if err := conn.QueryRowContext(ctx, stmt).Scan(&raw); err != nil {
		diagnostics.Schemaf("sess.identity_unavailable type=%s err=%v", typ, err)
		return ""
	}
	if raw == nil {
		return ""
	}
	return fmt.Sprint(raw)
}

// sessionGuardRollbackSQL 是「这次执行结束时如果服务端还开着事务，把它回滚」那一句。
//
// 只有 MSSQL 需要包一层判据：没有活动事务时裸 `ROLLBACK TRANSACTION` 会报错（3903），
// 那会把一次已经成功的执行拖成"收尾失败"。另外三家裸 `ROLLBACK` 在无事务时是无害的空操作
// （PG 只发一条 warning，不是 error；Oracle 无待提交事务时不报错）。
//
// 这一句只在**非事务模式**下该发，而调用点已经是那条判据了：giveBack 在 `s.tx != nil`
// 时直接 return，走不到这里。这不是巧合——「开始事务」之后到点自动回滚就是替用户做决定，
// 用户在那之前写进去的那一批会当场没了。事务开着时的三条（不撤会话、不发安全网、
// 不挂回收）在 giveBack 里一起讲。
func sessionGuardRollbackSQL(typ config.ProfileType) string {
	switch typ {
	case config.ProfileMSSQL:
		return "IF @@TRANCOUNT > 0 ROLLBACK TRANSACTION"
	case config.ProfileMySQL, config.ProfilePostgres, config.ProfileOracle:
		return "ROLLBACK"
	}
	return ""
}

// sessionIDLabel 把「服务端那侧的名字 + 编号」拼成工具栏那一格的文字。
// 各家叫法不同（SPID／PID／SID／连接号），界面跟着服务端叫，用户拿着这个数字去
// `sp_who2` 或 `pg_stat_activity` 才对得上号。没有编号时返回空串（那一格整段不显示）。
func sessionIDLabel(typ config.ProfileType, id string) string {
	if id == "" {
		return ""
	}
	switch typ {
	case config.ProfileMSSQL:
		return "SPID " + id
	case config.ProfilePostgres:
		return "PID " + id
	case config.ProfileOracle:
		return "SID " + id
	case config.ProfileMySQL:
		return "连接号 " + id
	}
	return "会话 " + id
}

// withSessionConn 是执行与取计划两条路径的连接入口。
//
// sess 由 UI 线程在点下去那一刻按页签收好（sessionFor），这里只管用它：
// nil 就是"这一页此刻不该有会话"——没有页签归属、认不出资产身份、或档位选了「不保持」，
// 三种都退回 withScopedConn 那条一次性的旧路（＝本项之前的行为）。
//
// 两条路径共用这一份，与 withScopedConn 同一条理由：作用域与收尾的口径只在这里说一次。
func withSessionConn(ctx context.Context, sess *pageSession, driver, dsn string,
	p *config.ConnectionProfile, scope string, use func(exec sessionExecer) error) error {
	if sess == nil {
		return withScopedConn(ctx, driver, dsn, p, scope, use)
	}
	conn, err := sess.borrow(ctx, driver, dsn, sessionContextSQL(p, scope))
	if err != nil {
		return err
	}
	err = use(conn)
	// keep 判的是"这一次执行干不干净"：ctx 被取消（停止或超时）或语句报错时不留会话（口径 3）。
	// 这里读 ctx.Err() 而不是页签的 Running：回投与页签状态归 UI 线程，这一步还在协程里。
	sess.giveBack(err == nil && ctx.Err() == nil)
	return err
}
