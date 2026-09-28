package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// 本文件是 §6.20 第 1 项「会话模式」的闸门族。
//
// 这一族钉的是「一个页签一条物理连接」这句话到底兑现了多少。它的缺陷形状全都**不报错**：
//
//  1. 连接没跨点击留住 ⇒ 临时表、`ALTER SESSION SET NLS_*` 这类会话级状态莫名其妙地没了，
//     症状是"上一句还建了 #t，这一句说对象不存在"。
//  2. 连接留得太狠 ⇒ 换资产、换目标库之后语句还发到上一条连接上（跑的是另一个库），
//     或失败的、被取消的那一次留着一条状态不明的连接（下一次执行撞上 broken pipe）。
//  3. 收尾没收干净 ⇒ 用户脚本里一句没 COMMIT 的 BEGIN 带着行锁空闲到档位到点，
//     现场读到的就是"没人动，临床查询却被挡住了十分钟"。
//  4. 簿记跑到 UI 线程上 ⇒ 拨号占着锁时工具栏读编号、关页签都在等锁，
//     症状不是"这一页还在连"而是"整个窗口钉住"（§6.20.3 实测黑洞拨号 5 秒不响应 ctx）。
//
// 三条纪律贯穿全族：
//   - **连接数与语句序列都按可核对的量来**（记账驱动按物理连接编号，
//     断的是"第几次执行落在第几条连接上、发出去的是哪句话"），不靠"应该复用了吧"；
//   - 会话级状态（临时表、真库 SPID）本批一次真库都没连过，一律不在这族里断，
//     记在 §10.3 实机条目里；
//   - 「不保持」那一档（idle=0）与本轮之前的行为逐句可比，所以它有独立的负向断言
//     （不问答、不发安全网、每次多一条连接）。

// ---------------------------------------------------------------------------
// 记账驱动：按物理连接编号，于是"是不是同一条连接"有证据
// ---------------------------------------------------------------------------

// sessGateStmt 是测试自己发的那一句。带 /*gate*/ 前缀是为了让它与拨号期那三句
// （作用域、问会话编号、安全网）在记账序列里一眼分得开。
const sessGateStmt = "/*gate*/ SELECT 1"

type sessCall struct {
	conn int // 第几条物理连接（拨号次序）
	op   string
	sql  string
	// args 是**驱动本体收到**的那一份（含 Ordinal 与 Name）。§6.20.14 的边界闸门全读它：
	// 参数是不是按语句对齐、名字有没有带上、值有没有被抄进文本，只有在这里才量得到。
	args []driver.NamedValue
}

type sessRecorder struct {
	mu     sync.Mutex
	dials  int
	closes int
	calls  []sessCall
	// identities 把「问会话编号那一句」映射成一个整数。真库回的是整数（@@SPID、
	// CONNECTION_ID()、pg_backend_pid()），这一族要断的正是"扫进 any 再 fmt.Sprint"
	// 那条通路，回字符串就测不到它。
	identities map[string]int64
	failOn     string
	blockOn    string
	release    chan struct{}
	// failErrOn／failErr 是 setFailOn 的"回吐一个指定错误值"版本：编号那一族要的正是
	// **驱动本体的错误类型**（errors.New 身上取不到任何编号），注入点只有这一处。
	failErrOn string
	failErr   error
}

func (r *sessRecorder) note(q string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failOn != "" && strings.Contains(q, r.failOn)
}

// failFor 命中时把注入的那个错误值**原样**交回，不再包一层 fmt：
// 包一层就等于替测试把 errors.As 那条链先走了一遍，生产里取不到编号的缺陷会被盖住。
func (r *sessRecorder) failFor(q string) (error, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failErr != nil && r.failErrOn != "" && strings.Contains(q, r.failErrOn) {
		return r.failErr, true
	}
	return nil, false
}

func (r *sessRecorder) blocked(q string) bool {
	r.mu.Lock()
	hit := r.blockOn != "" && strings.Contains(q, r.blockOn)
	r.mu.Unlock()
	if hit {
		<-r.release
	}
	return hit
}

// record 记下「第几条物理连接上发了这句话」，连同驱动本体收到的那一份值。
// 所有计数类断言都从这段序列出发。
func (r *sessRecorder) record(op, q string, conn int, args []driver.NamedValue) {
	// 复制一份：database/sql 允许在调用返回后复用那个切片，攥着原切片读到的是下一次的值。
	var kept []driver.NamedValue
	if len(args) > 0 {
		kept = append([]driver.NamedValue(nil), args...)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, sessCall{conn: conn, op: op, sql: q, args: kept})
}

// argsFor 回吐发过这句话的每一次调用各带了哪些值（按调用次序，未调用则回 nil）。
// 断"参数按语句对齐""值没有进文本"都只能从这份出发，语句序列里看不到值。
func (r *sessRecorder) argsFor(q string) [][]driver.NamedValue {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out [][]driver.NamedValue
	for _, c := range r.calls {
		if c.sql == q {
			out = append(out, c.args)
		}
	}
	return out
}

// renderDriverArg 把驱动收到的一枚值摊成 `名字#序(类型)值` 一段。
// 类型也进文本，是因为"绑成 string 还是 int64／time.Time"正是这一族要断的东西之一：
// 只比值的话 "7"（文本档）与 7（数值档）打印出来一模一样。
// "值有没有被抄进语句文本"不靠这份渲染断，靠逐字节比对记录下来的那句原文。
func renderDriverArg(v driver.NamedValue) string {
	return fmt.Sprintf("%s#%d(%T)%v", v.Name, v.Ordinal, v.Value, v.Value)
}

// renderDriverArgs 摊成一个调用的全部值；空切片回 <无值>，
// 与"发出去了但一个值都没带"这两种形状要分得开。
func renderDriverArgs(args []driver.NamedValue) string {
	if len(args) == 0 {
		return "<无值>"
	}
	parts := make([]string, 0, len(args))
	for _, a := range args {
		parts = append(parts, renderDriverArg(a))
	}
	return strings.Join(parts, " ")
}

func (r *sessRecorder) dialCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dials
}

// liveConns 是"服务端此刻还挂着几条这个工具开着的连接"——会话模式最贵的那笔开销
// 就是这个数，所以它也是这一族用得最多的判据。
func (r *sessRecorder) liveConns() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dials - r.closes
}

// countWith 数几句：话里含这段子串的调用有几个。
func (r *sessRecorder) countWith(substr string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, c := range r.calls {
		if strings.Contains(c.sql, substr) {
			n++
		}
	}
	return n
}

// sequence 按发出去的次序回吐所有语句。次序类断言（安全网在用户那句之后）只能看整段序列，
// 计数看不出发反了。
func (r *sessRecorder) sequence() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.calls))
	for _, c := range r.calls {
		out = append(out, c.sql)
	}
	return out
}

// connsFor 报告发过这句话的物理连接号（按次序）。两次执行落在同一个号上才是"同一条连接"。
func (r *sessRecorder) connsFor(q string) []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []int
	for _, c := range r.calls {
		if c.sql == q {
			out = append(out, c.conn)
		}
	}
	return out
}

// setFailOn／setBlockOn 换注入：留着上一条的失败或阻塞会串到后面的断言上。
func (r *sessRecorder) setFailOn(q string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failOn = q
}

func (r *sessRecorder) setBlockOn(q string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.blockOn = q
}

// setFailErrOn 让含 q 的那一句回吐 err 本体（编号那一族要的是驱动的错误类型）。
// 与 setFailOn 一样是"换注入"：不清掉会串到后面的断言上。
func (r *sessRecorder) setFailErrOn(q string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failErrOn, r.failErr = q, err
}

func (r *sessRecorder) releaseAll() { close(r.release) }

type sessDriver struct{ rec *sessRecorder }

func (d *sessDriver) Open(string) (driver.Conn, error) {
	d.rec.mu.Lock()
	d.rec.dials++
	seq := d.rec.dials
	d.rec.mu.Unlock()
	return &sessConn{rec: d.rec, seq: seq}, nil
}

type sessConn struct {
	rec *sessRecorder
	seq int
}

// Prepare 故意报错：只走上下文路径才说明交出去的就是这一条连接，
// 而不是 database/sql 悄悄降级到它自己另开的一条（同 exec_plan_test.go 那条纪律）。
func (c *sessConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("闸门驱动不支持 Prepare")
}

func (c *sessConn) Close() error {
	c.rec.mu.Lock()
	c.rec.closes++
	c.rec.mu.Unlock()
	return nil
}

// Begin 与 BeginTx 一起给：database/sql 在驱动实现了 ConnBeginTx 时优先走后者
// （ctxDriverBegin），留着前者只为满足 driver.Conn 那个接口，行为与后者一致。
//
// 这一族以前把 Begin 写成"闸门驱动不支持事务"：事务模式（§6.20.9）的口径 3
// 要断的正是"begin 之后用户那句仍然发在**同一条物理连接**上"，而一句报错的 Begin
// 只能证到"报错了"。所以这里给一个真的、会记账的 Tx。
func (c *sessConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *sessConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	c.rec.record("begin", txBeginMark, c.seq, nil)
	if c.rec.note(txBeginMark) {
		return nil, fmt.Errorf("闸门注入的失败: %s", txBeginMark)
	}
	return &sessTx{rec: c.rec, seq: c.seq}, nil
}

// txBeginMark／txCommitMark／txRollbackMark 是记进语句序列里的那三个标记。
// 用一个能被 countWith／setFailOn 点名的固定串，事务那几条闸门就不必去猜驱动发了什么。
const (
	txBeginMark    = "/*tx*/ BEGIN"
	txCommitMark   = "/*tx*/ COMMIT"
	txRollbackMark = "/*tx*/ ROLLBACK"
)

type sessTx struct {
	rec *sessRecorder
	seq int
}

func (t *sessTx) Commit() error {
	return t.end(txCommitMark)
}

func (t *sessTx) Rollback() error {
	return t.end(txRollbackMark)
}

func (t *sessTx) end(mark string) error {
	t.rec.record("tx", mark, t.seq, nil)
	if t.rec.note(mark) {
		return fmt.Errorf("闸门注入的失败: %s", mark)
	}
	return nil
}

func (c *sessConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	c.rec.record("exec", q, c.seq, args)
	if c.rec.blocked(q) {
		return driver.RowsAffected(0), nil
	}
	if err, ok := c.rec.failFor(q); ok {
		return nil, err
	}
	if c.rec.note(q) {
		return nil, fmt.Errorf("闸门注入的失败: %s", q)
	}
	return driver.RowsAffected(0), nil
}

func (c *sessConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	c.rec.record("query", q, c.seq, args)
	if err, ok := c.rec.failFor(q); ok {
		return nil, err
	}
	if c.rec.note(q) {
		return nil, fmt.Errorf("闸门注入的失败: %s", q)
	}
	return c.rec.rowsFor(q), nil
}

func (r *sessRecorder) rowsFor(q string) *sessRows {
	r.mu.Lock()
	id, ok := r.identities[q]
	r.mu.Unlock()
	if ok {
		return &sessRows{cols: []string{"id"}, vals: []driver.Value{id}}
	}
	return &sessRows{cols: []string{"v"}, vals: []driver.Value{q}}
}

type sessRows struct {
	cols []string
	vals []driver.Value
	done bool
}

func (r *sessRows) Columns() []string { return r.cols }

func (r *sessRows) Close() error { return nil }

func (r *sessRows) Next(dest []driver.Value) error {
	if r.done || len(dest) == 0 {
		return io.EOF
	}
	r.done = true
	copy(dest, r.vals)
	return nil
}

// ---------------------------------------------------------------------------
// 夹具
// ---------------------------------------------------------------------------

type sessFixture struct {
	v       *View
	page    *QueryPage
	rec     *sessRecorder
	driver  string
	dsn     string
	profile *config.ConnectionProfile
}

// newSessFixture 起一条"页签 + 记账驱动"的最小现场。
//
// 走 `&View{}` 而不是 NewView：这一族量的是会话簿记，不需要页签列表、对象树与排版；
// NewView 那套（读偏好、起队列）会把这些闸门变成"顺带也在测启动路径"。
// UI 线程那条点击链路另有两条闸门走真夹具（TestClickExecuteTakesSessionAtClickTime）。
//
// dsn 里刻意放一个假口令：这一族有好几条断言要证明"连接串不落进内存里的会话、
// 也不落进任何日志"，那三样都得拿它去比对。
func newSessFixture(t *testing.T, typ config.ProfileType, idleSec int) *sessFixture {
	t.Helper()
	closeLoggersForTest(t)
	rec := &sessRecorder{identities: map[string]int64{}, release: make(chan struct{})}
	for _, pt := range []config.ProfileType{
		config.ProfileMSSQL, config.ProfileMySQL, config.ProfilePostgres, config.ProfileOracle,
	} {
		if stmt := sessionIdentitySQL(pt); stmt != "" {
			rec.identities[stmt] = 57
		}
	}
	name := fmt.Sprintf("sql-query-sess-%d", scriptedDriverID.Add(1))
	sql.Register(name, &sessDriver{rec: rec})
	f := &sessFixture{
		v:       &View{sessionIdleSec: idleSec},
		page:    &QueryPage{ID: "gate-page"},
		rec:     rec,
		driver:  name,
		dsn:     "user=gate;password=gate-not-a-secret;host=127.0.0.1",
		profile: &config.ConnectionProfile{Name: "闸门库", Type: typ},
	}
	t.Cleanup(func() {
		// 收尾必关：空闲计时器是挂在时间上的，不关的话它会在测试结束之后
		// 继续往一条没人用的连接上动手。
		f.v.dropSession(f.page.sess, "test_end")
	})
	return f
}

// exec 按用户点一次「执行」的样子走完整链路：先在 UI 线程的位置取会话，再用它。
// sessionFor 与 withSessionConn 之间那条"谁调谁"的次序就是生产代码的次序，
// 这一族不另抄一份判断。参数类型是 sessionExecer 而不是 *sql.Conn 同理——
// 事务开着时交出来的那条"连接"其实是 Tx，夹具跟着生产换形状，不在测试里另立一套。
func (f *sessFixture) exec(ctx context.Context, scope string, use func(sessionExecer) error) error {
	sess := f.v.sessionFor(f.page, f.driver, f.dsn, f.profile, scope)
	return withSessionConn(ctx, sess, f.driver, f.dsn, f.profile, scope, use)
}

func (f *sessFixture) execText(ctx context.Context, scope, stmt string) error {
	return f.exec(ctx, scope, func(conn sessionExecer) error {
		_, err := conn.ExecContext(ctx, stmt)
		return err
	})
}

// waitUntil 轮询一个条件，用于"某件事得等一会儿才发生"的断言（计时器、后台收尾）。
// 轮询而不是定长 sleep：定长的要么太松（拖慢全量闸门）要么太紧（偶发红）。
func waitUntil(d time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(d)
	for {
		if cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// ---------------------------------------------------------------------------
// 第一层：纯函数——发什么、怎么叫、什么算同一条会话
// ---------------------------------------------------------------------------

// TestSessionIdentitySQLPerDialect 钉住「问服务端要我这一条会话的编号」那四句。
// 挑的是**只读本会话**的那一族写法：现场常用的只读账号未必有 PROCESS／
// SELECT ANY DICTIONARY，而这一格读不到就不显示，不该因为权限把一次正常执行说成失败。
func TestSessionIdentitySQLPerDialect(t *testing.T) {
	cases := []struct {
		typ  config.ProfileType
		want string
	}{
		{config.ProfileMSSQL, "SELECT @@SPID"},
		{config.ProfileMySQL, "SELECT CONNECTION_ID()"},
		{config.ProfilePostgres, "SELECT pg_backend_pid()"},
		{config.ProfileOracle, "SELECT SYS_CONTEXT('USERENV','SID') FROM DUAL"},
		{config.ProfileType("unknown"), ""},
	}
	for _, tc := range cases {
		if got := sessionIdentitySQL(tc.typ); got != tc.want {
			t.Errorf("类型 %s 的问法=%q，期望 %q", tc.typ, got, tc.want)
		}
	}
	// 跨用户／要字典权限的那几种写法不许漂回来：它们会把这一格变成"没权限就永远空着"。
	for _, typ := range []config.ProfileType{config.ProfileMSSQL, config.ProfileMySQL, config.ProfilePostgres, config.ProfileOracle} {
		stmt := strings.ToLower(sessionIdentitySQL(typ))
		for _, banned := range []string{"sp_who", "v$session", "innodb_trx", "sys.dm_exec_sessions", "pg_stat_activity"} {
			if strings.Contains(stmt, banned) {
				t.Errorf("类型 %s 的会话编号问法改成了跨用户读法 %q（要额外权限，且未必读得到自己）", typ, stmt)
			}
		}
	}
}

// TestSessionGuardRollbackPerDialect 钉安全网那一句。只有 MSSQL 需要包判据：
// 没有活动事务时裸 `ROLLBACK TRANSACTION` 会报 3903，那会把一次已经成功的执行拖成收尾失败。
func TestSessionGuardRollbackPerDialect(t *testing.T) {
	if got := sessionGuardRollbackSQL(config.ProfileMSSQL); !strings.Contains(got, "@@TRANCOUNT") ||
		!strings.Contains(strings.ToUpper(got), "ROLLBACK") {
		t.Errorf("MSSQL 的安全网缺 @@TRANCOUNT 判据: %q（裸 ROLLBACK 在无事务时报 3903）", got)
	}
	for _, typ := range []config.ProfileType{config.ProfileMySQL, config.ProfilePostgres, config.ProfileOracle} {
		got := sessionGuardRollbackSQL(typ)
		if strings.ToUpper(got) != "ROLLBACK" {
			t.Errorf("类型 %s 的安全网=%q，期望恰好一句裸 ROLLBACK（这三家无事务时是空操作）", typ, got)
		}
	}
	if got := sessionGuardRollbackSQL(config.ProfileType("unknown")); got != "" {
		t.Errorf("认不出的类型不该发安全网，got %q", got)
	}
}

// TestSessionIDLabelUsesServerVocabulary 钉工具栏那一格的叫法：各家服务端叫什么的，
// 界面就跟着叫什么——用户拿着这个数字去 sp_who2 或 pg_stat_activity 才对得上号。
func TestSessionIDLabelUsesServerVocabulary(t *testing.T) {
	cases := []struct {
		typ  config.ProfileType
		id   string
		want string
	}{
		{config.ProfileMSSQL, "57", "SPID 57"},
		{config.ProfilePostgres, "57", "PID 57"},
		{config.ProfileOracle, "57", "SID 57"},
		{config.ProfileMySQL, "57", "连接号 57"},
		{config.ProfileType("unknown"), "57", "会话 57"},
		{config.ProfileMSSQL, "", ""},
	}
	for _, tc := range cases {
		if got := sessionIDLabel(tc.typ, tc.id); got != tc.want {
			t.Errorf("类型 %s 编号 %q 的标签=%q，期望 %q", tc.typ, tc.id, got, tc.want)
		}
	}
}

// TestSessionDSNHashIsNotTheDSN 钉"连接串不留原文"。DSN 带口令，而这一族里它会被
// 存进会话字段、会被拼进日志键——所以存的是摘要，且摘要本身不可逆。
func TestSessionDSNHashIsNotTheDSN(t *testing.T) {
	const dsn = "user=gate;password=gate-not-a-secret;host=127.0.0.1"
	sum := sessionDSNHash("mssql", dsn)
	if len(sum) != 64 {
		t.Fatalf("摘要长度=%d，期望 sha256 的 64 位十六进制", len(sum))
	}
	for _, banned := range []string{"gate-not-a-secret", "password", "127.0.0.1", "user="} {
		if strings.Contains(strings.ToLower(sum), strings.ToLower(banned)) {
			t.Fatalf("摘要里出现了连接串片段 %q", banned)
		}
	}
	if sum != sessionDSNHash("mssql", dsn) {
		t.Fatal("同一个输入两次摘要不同，matches 会每次执行都重拨")
	}
	if sum == sessionDSNHash("mysql", dsn) {
		t.Error("换驱动没换摘要：同一串连在两种引擎上会被误判成同一条会话")
	}
	if sum == sessionDSNHash("mssql", dsn+";app=other") {
		t.Error("改连接串没换摘要：用户改了端口／库而界面继续用旧连接")
	}
}

// TestPageSessionMatchesIdentity 钉"什么算同一条会话"。少一项的症状都是
// "查询发到一条不是用户以为的那条连接上"，所以每一项都要单独翻得动。
func TestPageSessionMatchesIdentity(t *testing.T) {
	const (
		driverName = "mssql"
		dsn        = "user=gate;password=x"
		name       = "闸门库"
		scope      = "gate"
	)
	newSess := func() *pageSession {
		return &pageSession{
			driver: driverName, dsnHash: sessionDSNHash(driverName, dsn),
			profileName: name, profileType: config.ProfileMSSQL, scope: scope,
		}
	}
	if !newSess().matches(driverName, dsn, name, config.ProfileMSSQL, scope) {
		t.Fatal("完全相同的一项都不认，会话模式等于没开")
	}
	cases := []struct {
		what                    string
		driver, dsn2, name2, s2 string
		typ2                    config.ProfileType
	}{
		{"换驱动", "mysql", dsn, name, scope, config.ProfileMSSQL},
		{"改连接串", driverName, dsn + ";port=1434", name, scope, config.ProfileMSSQL},
		{"换资产", driverName, dsn, "另一个库", scope, config.ProfileMSSQL},
		{"换连接类型", driverName, dsn, name, scope, config.ProfileMySQL},
		{"换目标库", driverName, dsn, name, "别的库", config.ProfileMSSQL},
	}
	for _, tc := range cases {
		if newSess().matches(tc.driver, tc.dsn2, tc.name2, tc.typ2, tc.s2) {
			t.Errorf("%s 之后仍认作同一条会话（会复用错的那一条连接）", tc.what)
		}
	}
	closed := newSess()
	closed.closed.Store(true)
	if closed.matches(driverName, dsn, name, config.ProfileMSSQL, scope) {
		t.Error("已经关掉的会话又被认作可复用（症状是拿一条已释放的连接去执行）")
	}
	var nilSess *pageSession
	if nilSess.matches(driverName, dsn, name, config.ProfileMSSQL, scope) {
		t.Error("nil 会话不该 matches")
	}
}

// TestSessionKeyOmitsDSN 钉日志那一行能出现什么。
func TestSessionKeyOmitsDSN(t *testing.T) {
	s := &pageSession{profileName: "闸门库", dsnHash: sessionDSNHash("mssql", "password=gate-not-a-secret")}
	key := s.sessionKey()
	if !strings.HasPrefix(key, "闸门库/") {
		t.Errorf("日志键里没有资产名，多条会话分不出谁是谁: %q", key)
	}
	if strings.Contains(key, "gate-not-a-secret") || strings.Contains(key, "password") {
		t.Errorf("日志键泄漏连接串内容: %q", key)
	}
	if len(key) > 64 {
		t.Errorf("日志键过长（摘要该截断）: %q", key)
	}
	var nilSess *pageSession
	if got := nilSess.sessionKey(); got != "none" {
		t.Errorf("nil 会话的键=%q，期望 \"none\"（日志不能 panic）", got)
	}
}

// ---------------------------------------------------------------------------
// 第二层：会话簿记——拨几次、留不留、什么时候收
// ---------------------------------------------------------------------------

// TestSessionDialsOncePerTab 是这一族的主闸门：两次执行共用一条物理连接。
//
// 三句只在拨号时发的话各数一次，是"真的复用了"而不是"看起来复用了"的证据：
// 作用域那一句、问编号那一句、以及每次收尾都要发的安全网。
// 负对照：withSessionConn 改回 withScopedConn，这一条同时红在拨号数、USE 次数与问编号次数。
func TestSessionDialsOncePerTab(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	for i := 0; i < 2; i++ {
		if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
			t.Fatalf("第 %d 次执行失败: %v", i+1, err)
		}
	}
	if got := f.rec.dialCount(); got != 1 {
		t.Fatalf("两次执行拨了 %d 次，会话模式下应当只拨一次", got)
	}
	if got := f.rec.liveConns(); got != 1 {
		t.Fatalf("服务端此刻挂着 %d 条连接，期望 1", got)
	}
	if got := f.rec.countWith("USE [gate]"); got != 1 {
		t.Fatalf("作用域那一句发了 %d 次，期望只在拨号后发一次（复用路径每次多付一个往返）", got)
	}
	if got := f.rec.countWith("@@SPID"); got != 1 {
		t.Fatalf("问会话编号发了 %d 次，期望只在拨号后问一次", got)
	}
	if got := f.rec.countWith(sessGateStmt); got != 2 {
		t.Fatalf("用户那句发了 %d 次，期望两次执行各一次", got)
	}
	if got := f.rec.countWith(sessionGuardRollbackSQL(config.ProfileMSSQL)); got != 2 {
		t.Fatalf("安全网发了 %d 次，期望每次成功收尾各一次", got)
	}
	got := f.rec.connsFor(sessGateStmt)
	if len(got) != 2 || got[0] != got[1] {
		t.Fatalf("两次执行落在物理连接 %v 上，期望同一条", got)
	}
	typ, id := sessionIdentity(f.page)
	if typ != config.ProfileMSSQL || id != "57" {
		t.Fatalf("工具栏该读到 MSSQL/57，got %q/%q（整数扫描到 any 再 fmt.Sprint 那条通路断了）", typ, id)
	}
}

// TestSessionRedialsWhenIdentityChanges 钉另一半：身份任一项变了就重拨，
// 而且旧的那一条要关掉——留着它，服务端那条会话还挂着上一个目标库的作用域。
func TestSessionRedialsWhenIdentityChanges(t *testing.T) {
	cases := []struct {
		name   string
		scope  string
		mutate func(f *sessFixture)
	}{
		{"换目标库", "other", nil},
		{"改连接串", "gate", func(f *sessFixture) { f.dsn += ";port=1434" }},
		{"换资产", "gate", func(f *sessFixture) { f.profile.Name = "另一个库" }},
		{"换连接类型", "gate", func(f *sessFixture) { f.profile.Type = config.ProfileMySQL }},
		{"换驱动", "gate", func(f *sessFixture) { f.driver = f.driver + "-2" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSessFixture(t, config.ProfileMSSQL, 600)
			if tc.mutate != nil {
				// 「换驱动」那一条要有个第二条可注册的假驱动，名字不同即可（Open 走同一个记账）。
				if tc.name == "换驱动" {
					sql.Register(f.driver+"-2", &sessDriver{rec: f.rec})
				}
			}
			if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
				t.Fatalf("第一次执行失败: %v", err)
			}
			first := f.page.sess
			if tc.mutate != nil {
				tc.mutate(f)
			}
			if err := f.execText(context.Background(), tc.scope, sessGateStmt); err != nil {
				t.Fatalf("变更后那次执行失败: %v", err)
			}
			if got := f.rec.dialCount(); got != 2 {
				t.Fatalf("%s 之后拨号数=%d，期望重拨成 2（旧连接被当成可复用的了）", tc.name, got)
			}
			if f.page.sess == first {
				t.Fatalf("%s 之后仍复用同一个会话对象，matches 那五项没有一项认得这个变化", tc.name)
			}
			if !first.closed.Load() {
				t.Errorf("%s 之后旧会话还挂着：服务端那条连接仍带着上一个目标库的作用域", tc.name)
			}
			if got := f.rec.liveConns(); got != 1 {
				t.Errorf("%s 之后服务端挂着 %d 条，期望旧的关掉只剩 1", tc.name, got)
			}
		})
	}
}

// TestFailedRunDropsSession 钉口径 3：报错那一次不留会话。
//
// 不自动重试也不留着的理由写在 session.go 头上：ctx 取消或语句报错之后
// database/sql 把那条专用连接判死还是留着取决于驱动，而本批一次真库都没连过、验不了。
// 用一次重拨换掉"第二下点执行报 broken pipe"。
func TestFailedRunDropsSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	f.rec.setFailOn(sessGateStmt)
	err := f.execText(context.Background(), "gate", sessGateStmt)
	if err == nil || !strings.Contains(err.Error(), "闸门注入的失败") {
		t.Fatalf("失败那次没把驱动的错误透出来: %v", err)
	}
	if got := f.rec.liveConns(); got != 0 {
		t.Errorf("执行失败之后服务端还挂着 %d 条连接（下一次点执行会撞状态不明的旧连接）", got)
	}
	if got := f.rec.countWith("ROLLBACK"); got != 0 {
		t.Errorf("失败那次发了 %d 句安全网：这一档根本不该留会话，发它只是多一次往返", got)
	}
	f.rec.setFailOn("")
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("下一次执行失败: %v", err)
	}
	if got := f.rec.dialCount(); got != 2 {
		t.Errorf("失败之后的下一次没重拨（拨号数=%d）", got)
	}
}

// TestCanceledRunDropsSession 钉口径 3 的另一半：**语句没报错**但这一次被取消了
// （「停止」或超时看门狗），同样不留会话。
//
// 摘掉 withSessionConn 里的 `&& ctx.Err() == nil` 只红这一条——它是独立覆盖面，
// 不是上一条的重复：上一条的 keep 由 err 决定，这一条的 keep 只由 ctx 决定。
func TestCanceledRunDropsSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := f.exec(ctx, "gate", func(conn sessionExecer) error {
		if _, e := conn.ExecContext(ctx, sessGateStmt); e != nil {
			return e
		}
		// 语句成功，随后这一页被"停止"：收尾时必须认得出"这次执行不干净"。
		cancel()
		return nil
	})
	if err != nil {
		t.Fatalf("被取消的执行返回了错误 %v（夹具本身不期望错误）", err)
	}
	if got := f.rec.liveConns(); got != 0 {
		t.Fatalf("取消之后服务端还挂着 %d 条连接：被掐断的那条状态不明，下一次执行会撞上它", got)
	}
	if got := f.rec.countWith("ROLLBACK"); got != 0 {
		t.Errorf("取消那次还发了安全网 %d 句——连接都不要了，回滚交给服务端随断连做", got)
	}
}

// TestIdleOffRunsOnOneShotConn 钉「不保持」＝本项之前的行为，逐句可比。
//
// 三条"一次都不该有"的断言才是这一条的用处：不建会话对象、不问答、不发安全网，
// 而每次执行多一条连接。只断"能跑"的话，这一条与上面那几条同形。
func TestIdleOffRunsOnOneShotConn(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, config.SessionIdleOff)
	for i := 0; i < 2; i++ {
		if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
			t.Fatalf("第 %d 次执行失败: %v", i+1, err)
		}
	}
	if got := f.rec.dialCount(); got != 2 {
		t.Errorf("「不保持」两次的拨号数=%d，期望 2（每次一条）", got)
	}
	if got := f.rec.liveConns(); got != 0 {
		t.Errorf("「不保持」收尾后服务端还挂着 %d 条，期望 0", got)
	}
	if got := f.rec.countWith("USE [gate]"); got != 2 {
		t.Errorf("「不保持」的作用域句数=%d，期望每次一条各发一次", got)
	}
	if got := f.rec.countWith("@@SPID"); got != 0 {
		t.Errorf("「不保持」还去问了会话编号 %d 次：那条连接出函数就丢，问了也没人用", got)
	}
	if got := f.rec.countWith("ROLLBACK"); got != 0 {
		t.Errorf("「不保持」还发了安全网 %d 次：断连本身就是回滚", got)
	}
	if f.page.sess != nil {
		t.Errorf("「不保持」也给页签挂了会话对象，与「每次执行一条、用完就丢」矛盾")
	}
	if typ, id := sessionIdentity(f.page); typ != "" || id != "" {
		t.Errorf("「不保持」的工具栏读数=%q/%q，期望两个都空", typ, id)
	}
}

// TestIdleReaperClosesIdleSession 钉口径 2 的正面：空闲到点就回收。
// 档位取 1 秒——这是这一档的最小粒度（档位按秒），也是能在闸门里等的量。
func TestIdleReaperClosesIdleSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 1)
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !waitUntil(3*time.Second, func() bool { return f.rec.liveConns() == 0 }) {
		t.Fatalf("空闲到点没回收，服务端仍挂着 %d 条", f.rec.liveConns())
	}
	typ, id := sessionIdentity(f.page)
	if id != "" {
		t.Errorf("会话回收后工具栏还画着编号 %q/%q：那是指向不存在对象的号码", typ, id)
	}
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("回收之后那次执行失败: %v", err)
	}
	if got := f.rec.dialCount(); got != 2 {
		t.Errorf("回收之后没重拨（拨号数=%d）", got)
	}
}

// TestIdleReaperSkipsBusyRun 钉口径 2 的反面，也是这一族最贵的一条：
// **到点时正在跑的那一条不许被回收掐断**。现场一条几分钟的报表在 1 秒档上
// 被自己的看门狗关掉连接，症状是"跑一半报 broken pipe"。
//
// 形状必须摆对才量得到 busy 那一支：回收表是收尾时（giveBack）挂上的，所以**第一次执行
// 要先正常结束**，让那张表在第二次执行进行中间到点。只起一条被阻塞的执行（这一条最初的
// 写法）表根本还没挂上，`if s.busy` 那一支永远不会走到——把整支变异掉闸门照样全绿，
// 是变异轮实测出来的（"驱动里阻塞 + 跨过档位"看起来在测，其实什么都没测）。
func TestIdleReaperSkipsBusyRun(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 1)
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("第一次执行失败: %v", err)
	}
	f.rec.setBlockOn(sessGateStmt)
	done := make(chan error, 1)
	go func() { done <- f.execText(context.Background(), "gate", sessGateStmt) }()
	// 等到第二句真的进到驱动里（记账已落），此刻 busy 一定已经由 borrow 落下。
	if !waitUntil(3*time.Second, func() bool { return f.rec.countWith(sessGateStmt) == 2 }) {
		t.Fatal("前置：第二次执行没起来，busy 那一支无从走到")
	}
	// 跨过第一次收尾挂上的那一档：回收器到点见 busy，只能退让。
	time.Sleep(1600 * time.Millisecond)
	if f.page.sess.closed.Load() {
		t.Fatal("正在跑的那一条被空闲回收掐断了（会话被标成已关闭）")
	}
	if got := f.rec.liveConns(); got != 1 {
		t.Fatalf("正在跑的那一条被回收关掉了连接（服务端剩 %d 条）", got)
	}
	f.rec.releaseAll()
	if err := <-done; err != nil {
		t.Fatalf("解阻塞之后那次执行失败: %v", err)
	}
	if !waitUntil(3*time.Second, func() bool { return f.rec.liveConns() == 0 }) {
		t.Fatalf("收尾之后没重新挂表，到点仍不回收（服务端挂着 %d 条）", f.rec.liveConns())
	}
}

// TestArmIdleOnZeroSecNeverFiresImmediately 钉 armIdleLocked 里 `sec <= 0` 那道兜底。
// 「不保持」那一档正常不会走到这里（sessionFor 根本不建会话），所以这一条量的不是产品路径，
// 而是 time.AfterFunc 的语义：收到 0 就是"马上响"，响起来会把用户手上那条连接当场关掉。
// 档位是活字段（谁将来把它接到会话上都有可能），所以这一句必须在这里挡住。
func TestArmIdleOnZeroSecNeverFiresImmediately(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	sess := f.page.sess
	sess.idleSec.Store(0)
	sess.giveBack(true) // 挂表那一步读到 0
	time.Sleep(250 * time.Millisecond)
	if sess.closed.Load() {
		t.Fatal("档位为 0 时挂出了一个立刻到点的计时器，正在用的连接被自己关掉")
	}
	if got := f.rec.liveConns(); got != 1 {
		t.Errorf("服务端挂着 %d 条，期望仍是 1", got)
	}
}

// TestGuardRollbackSentAfterKeptRun 钉安全网那一句**发了**、且发的正是本方言那一句。
//
// 另一件本来想在这里钉的事钉不了：它用 context.Background 发而不是那次执行的 ctx。
// keep 的判据是 `err == nil && ctx.Err() == nil`，所以"留着会话"那一次 ctx 必然没被取消，
// 两种写法在真实路径上给出一样的读数——那条断言会恒绿，故不写在这里（session.go 的注释
// 与 §6.20.8 各留了一句说明）。
func TestGuardRollbackSentAfterKeptRun(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	guard := sessionGuardRollbackSQL(config.ProfileMSSQL)
	if got := f.rec.countWith(guard); got != 1 {
		t.Fatalf("安全网发了 %d 次（%q），期望恰好一次：留着的事务带锁没人收，或每次多付一个往返", got, guard)
	}
	if got := f.rec.countWith("ROLLBACK TRANSACTION"); got != 1 {
		t.Errorf("发出去的 ROLLBACK 次数=%d，期望走的是带 @@TRANCOUNT 判据那一句", got)
	}
	// 安全网在用户那句之后：先发语句、后回滚，反了就是在回滚用户刚做完的事。
	seq := f.rec.sequence()
	guardAt, stmtAt := -1, -1
	for i, s := range seq {
		if strings.Contains(s, guard) {
			guardAt = i
		}
		if strings.Contains(s, sessGateStmt) {
			stmtAt = i
		}
	}
	if stmtAt < 0 || guardAt < 0 || guardAt < stmtAt {
		t.Errorf("发话次序不对（用户那句在 %d、安全网在 %d）：%v", stmtAt, guardAt, seq)
	}
}

// TestDropWhileBusyClosesAtGiveBack 钉 dropSession 的 busy 分支：正被一次执行用着的连接
// 不许在 UI 线程上硬抢（那会与另一头的读取并发），而是落标记、等 giveBack 自己收。
//
// 这条与 TestDropSessionNeverWaitsForDialingLock 合起来才是「关页签与退出永不阻塞」：
// 一个管"锁拿到了但连接正被用着"，一个管"锁被别人拿着"。
func TestDropWhileBusyClosesAtGiveBack(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := f.v.sessionFor(f.page, f.driver, f.dsn, f.profile, "gate")
	f.page.sess = sess
	if _, err := sess.borrow(context.Background(), f.driver, f.dsn, sessionContextSQL(f.profile, "gate")); err != nil {
		t.Fatalf("borrow: %v", err)
	}
	f.v.dropSession(sess, "page_closed")
	if sess.closed.Load() {
		t.Error("正被一次执行用着的连接被当场关掉（另一头正在读它）")
	}
	if !sess.closing.Load() {
		t.Fatal("busy 分支没落「该关了」的标记")
	}
	sess.giveBack(true) // 那一次执行是干净的：正常情况下该留下会话挂回收表
	if !sess.closed.Load() {
		t.Error("执行收尾时没按标记把连接放掉，服务端留下一条没人认领的会话")
	}
	if got := f.rec.liveConns(); got != 0 {
		t.Errorf("收尾后服务端仍挂着 %d 条", got)
	}
}

// TestIdentityQueryFailureStillKeepsSession 钉"读不到编号不影响执行"。
// 这一格是给人拿着数字去服务端日志对号用的；Oracle 账号未必有 SYS_CONTEXT 的权限，
// PG 之外的驱动也可能不认那一句——失败必须换回空串而不是把一次成功的执行说成失败。
func TestIdentityQueryFailureStillKeepsSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	f.rec.setFailOn("@@SPID")
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("问编号失败被当成了执行失败: %v", err)
	}
	if typ, id := sessionIdentity(f.page); id != "" {
		t.Errorf("问编号失败却留下了读数 %q/%q", typ, id)
	}
	if got := f.rec.liveConns(); got != 1 {
		t.Fatalf("问编号失败把会话也丢了（服务端挂着 %d 条）：这一条与执行成败无关", got)
	}
	f.rec.setFailOn("")
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("第二次执行失败: %v", err)
	}
	if got := f.rec.dialCount(); got != 1 {
		t.Errorf("问编号失败那次之后重拨了（拨号数=%d），期望仍复用同一条", got)
	}
}

// TestScopeFailureDropsSession 钉"作用域切不过去就等于这条会话不可信"：
// 立刻关掉，且**不发用户那句**（发到默认库里去比报错坏得多）。
func TestScopeFailureDropsSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	f.rec.setFailOn("USE [gate]")
	err := f.execText(context.Background(), "gate", sessGateStmt)
	if err == nil || !strings.Contains(err.Error(), "USE [gate]") {
		t.Fatalf("作用域失败没透出来: %v", err)
	}
	if got := f.rec.countWith(sessGateStmt); got != 0 {
		t.Errorf("切不过作用域却仍把用户那句发出去了 %d 次（会跑在默认库里）", got)
	}
	if got := f.rec.liveConns(); got != 0 {
		t.Errorf("作用域失败后还挂着 %d 条带着半个作用域的会话", got)
	}
	f.rec.setFailOn("")
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("下一次执行失败: %v", err)
	}
	if got := f.rec.dialCount(); got != 2 {
		t.Errorf("下一次没重拨（拨号数=%d）", got)
	}
}

// TestPlanPathSharesTabSession 钉两条路径共用同一条页签会话：点一下「执行计划」
// 不该换连接——否则这一页刚建好的临时表、刚 SET 过的会话状态就莫名其妙地没了。
//
// 顺带钉 §6.20.6 那条"收尾排 defer"的桩在这里第一次真的承重：会话模式下这条连接
// 出函数不丢，SHOWPLAN 关不掉的症状是这一页之后每一次执行都只返回一串计划文本。
func TestPlanPathSharesTabSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	req, err := planRequestFor(f.profile, "SELECT id FROM orders;")
	if err != nil {
		t.Fatalf("planRequestFor: %v", err)
	}
	sess := f.v.sessionFor(f.page, f.driver, f.dsn, f.profile, "gate")
	results, err := f.v.executePlan(context.Background(), sess, f.driver, f.dsn, req, f.profile, "gate", 1000)
	if err != nil {
		t.Fatalf("取计划失败: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("取计划没拿到结果集")
	}
	if got := f.rec.countWith(mssqlShowPlanOff); got != 1 {
		t.Fatalf("收尾那句 SHOWPLAN OFF 发了 %d 次：连接留着，漏发就是这一页之后每次都只出计划", got)
	}
	if got := f.rec.dialCount(); got != 1 {
		t.Fatalf("取计划拨了 %d 次", got)
	}
	// 再走一次普通执行：拨号数不动才算"两条路径共用一条会话"。
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("取计划之后那次执行失败: %v", err)
	}
	if got := f.rec.dialCount(); got != 1 {
		t.Fatalf("取计划与执行之间重拨了（拨号数=%d），期望仍是 1", got)
	}
	plan := f.rec.connsFor(mssqlShowPlanOff)
	run := f.rec.connsFor(sessGateStmt)
	if len(plan) != 1 || len(run) != 1 || plan[0] != run[0] {
		t.Errorf("取计划收尾在连接 %v、执行在 %v，期望同一条", plan, run)
	}
}

// TestClickPlanTakesSessionAtClickTime 钉「执行计划」也走这一页的会话，而且和「执行」一样
// 在 UI 线程点击那一刻认领。上一条是端到端地比较两条路径的拨号数，这一条钉的是认领本身：
// 把 runPlan 里那句 sessionFor 换成传 nil，上一条仍会是绿的（它自己造的会话），
// 而界面上"点计划与点执行是同一条连接"这句话就只剩注释在说。
func TestClickPlanTakesSessionAtClickTime(t *testing.T) {
	h, page := newPlanHarness(t, config.ProfileMSSQL, closedPort(t), "SELECT 1;")
	v := h.v
	v.SetSessionIdleSec(600)
	if page.sess != nil {
		t.Fatal("前置：还没点执行计划就有会话")
	}
	h.clickAt(planPoint(t, h))
	sess := page.sess
	if sess == nil {
		t.Fatal("点「执行计划」没给这一页认领会话（计划与执行各走一条连接）")
	}
	if sess.profileName != "闸门库-"+t.Name() {
		t.Errorf("会话认的资产=%q，期望这一页绑的那个", sess.profileName)
	}
	if got := int(sess.idleSec.Load()); got != 600 {
		t.Errorf("会话登记的档位=%d，期望跟着这一次点击快照的 600", got)
	}
	// 端口是关着的：那一次取计划必然拨不通。这一条断的是"失败没把这一页钉死"——
	// 下一次点还要认领同一条会话（拨号失败时手里没有任何连接资源，所以口径 3 的
	// "报错不留会话"在这里是空转；留下空壳、下一次原地重拨，是更少的状态）。
	// 「切不过作用域」「语句报错」那两种真的握着连接的失败各由
	// TestScopeFailureDropsSession／TestFailedRunDropsSession 钉。
	h.clickAt(planPoint(t, h))
	if page.sess != sess {
		t.Errorf("拨不通之后页签上的会话被换成了另一条 %v，期望仍是同一条空壳", page.sess.sessionKey())
	}
}

// TestSessionIdentityReadsWithoutLocking 钉第 4 类缺陷：拨号占着锁时，
// UI 线程每帧要读的那一格编号不能等锁。这条与下一条都是白盒——
// 端到端要在闸门里等一条真拨不动的连接，不如把"锁被占住"直接造出来。
func TestSessionIdentityReadsWithoutLocking(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := f.v.sessionFor(f.page, f.driver, f.dsn, f.profile, "gate")
	sess.id.Store("57")
	sess.mu.Lock() // 模拟拨号正在里面
	defer sess.mu.Unlock()

	got := make(chan string, 1)
	go func() {
		_, id := sessionIdentity(f.page)
		got <- id
	}()
	select {
	case id := <-got:
		if id != "57" {
			t.Errorf("锁被占住时读到的编号=%q，期望照读原子副本", id)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("sessionIdentity 等在一把拨号占住的锁上：整个窗口会因此钉住")
	}
}

// TestDropSessionNeverWaitsForDialingLock 钉同一类缺陷的写侧：关页签与 Shutdown
// 撞上正拨号的会话时只落标记，不排队等锁；锁交出来之后 borrow 按标记把连接放掉，
// 而不是交给用户一条没人认领的会话。
func TestDropSessionNeverWaitsForDialingLock(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := f.v.sessionFor(f.page, f.driver, f.dsn, f.profile, "gate")
	f.page.sess = sess
	sess.mu.Lock() // 模拟拨号正在里面

	dropped := make(chan time.Duration, 1)
	go func() {
		started := time.Now()
		f.v.dropSession(sess, "page_closed")
		dropped <- time.Since(started)
	}()
	select {
	case elapsed := <-dropped:
		if elapsed > 200*time.Millisecond {
			t.Fatalf("dropSession 等了 %v，它等在了锁上（关页签会冻住整个窗口）", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("dropSession 被拨号那把锁堵死了")
	}
	if sess.closed.Load() {
		t.Error("锁还没交出来就宣称已关闭")
	}
	if !sess.closing.Load() {
		t.Fatal("没落「该关了」的标记：这条连接拨完就没人认领了")
	}
	sess.mu.Unlock()

	if _, err := sess.borrow(context.Background(), f.driver, f.dsn, ""); err == nil {
		t.Error("带着「该关了」标记的会话仍交出连接")
	}
	if !sess.closed.Load() {
		t.Error("borrow 收尾时没按标记把连接放掉")
	}
	if got := f.rec.liveConns(); got != 0 {
		t.Errorf("最终服务端还挂着 %d 条没人认领的连接", got)
	}
}

// TestClosePageDropsTabSession 钉"页签关掉，会话跟着走"：断连本身就是回滚，
// 而留一条没人认领的会话到空闲档到点是更坏的选择。
func TestClosePageDropsTabSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	sess := f.page.sess
	f.v.pages = []*QueryPage{f.page}
	f.v.activePage = 0
	f.v.closePage(f.page.ID)
	if !sess.closed.Load() {
		t.Error("关页签没关掉它的会话")
	}
	if got := f.rec.liveConns(); got != 0 {
		t.Errorf("关页签之后服务端还挂着 %d 条", got)
	}
	if f.page.sess != nil {
		t.Error("页签上还留着那条已关掉的会话")
	}
}

// TestShutdownDropsAllSessions 钉 §6.15「退出时关闭所有连接」补上的那一条：
// 查询页那条热池之外的真实会话也要在退出时收掉。空闲计时器是挂在时间上的，
// 不关的话它会在窗口关闭之后继续响。
func TestShutdownDropsAllSessions(t *testing.T) {
	h, page := newPlanHarness(t, config.ProfileMSSQL, closedPort(t), "SELECT 1;")
	v := h.v
	v.SetSessionIdleSec(600)
	sess := &pageSession{profileName: "闸门库", profileType: config.ProfileMSSQL}
	sess.idleSec.Store(600)
	page.sess = sess
	if err := v.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if !sess.closed.Load() {
		t.Fatal("Shutdown 没关掉页签那条会话（退出时留着一条真连接＝§6.15 那一档漏了查询页）")
	}
}

// TestToolbarStatusShowsAndHidesSession 钉界面上那一格：有编号才多画一段，
// 没有就不画（画一个空 "SPID" 比不画更坏）。原来那两段（光标位置、方言）不许被挤掉。
func TestToolbarStatusShowsAndHidesSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	text := sqlToolbarStatusText(f.page, f.profile)
	if !strings.Contains(text, "SPID 57") {
		t.Errorf("工具栏没画会话编号: %q", text)
	}
	if !strings.Contains(text, "T-SQL") || !strings.Contains(text, "行 1, 列 1") {
		t.Errorf("加会话编号时把原有的方言或光标挤掉了: %q", text)
	}
	f.v.dropSession(f.page.sess, "test")
	after := sqlToolbarStatusText(f.page, f.profile)
	if strings.Contains(after, "SPID") {
		t.Errorf("会话已关却还画着编号: %q", after)
	}
	// 「不保持」那一档：从来没有编号。
	off := newSessFixture(t, config.ProfileMSSQL, config.SessionIdleOff)
	if err := off.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if got := sqlToolbarStatusText(off.page, off.profile); strings.Contains(got, "SPID") {
		t.Errorf("「不保持」那一档画出了会话编号: %q", got)
	}
}

// ---------------------------------------------------------------------------
// 第三层：档位快照与点击链路接线
// ---------------------------------------------------------------------------

// TestClickExecuteTakesSessionAtClickTime 钉"页签会话这件事真的接在点「执行」上"。
//
// sessionFor 只在 UI 线程调用，所以那一格指针在点击返回时就必须已经挂上——
// 不必等那条执行跑完（黑洞端口上它也跑不完）。这一条同时钉的是 runQuery 里
// 那句 `sess := v.sessionFor(...)`：把它删掉、或改回把 page 传进协程，
// 这里读到的是 nil。
func TestClickExecuteTakesSessionAtClickTime(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMSSQL, config.QueryTimeoutUnlimited, "SELECT 1;")
	v := h.v
	v.SetSessionIdleSec(600)
	if page.sess != nil {
		t.Fatal("前置：还没点执行就有会话")
	}
	h.clickAt(executePoint(t, h))
	if !page.Running {
		t.Fatalf("点「执行」没跑起来: %q", v.status)
	}
	sess := page.sess
	if sess == nil {
		t.Fatal("点「执行」没给这一页认领会话（会话模式在真实点击路径上没接上）")
	}
	if sess.profileName != "闸门库-"+t.Name() {
		t.Errorf("会话认的资产=%q，期望这一页绑的那个", sess.profileName)
	}
	if got := int(sess.idleSec.Load()); got != 600 {
		t.Errorf("会话登记的档位=%d，期望跟着这一次点击快照的 600", got)
	}
}

// TestClickExecuteWithIdleOffTakesNoSession 钉另一头：选了「不保持」时
// 点击路径一个会话对象都不造（不是造了再关掉）。
func TestClickExecuteWithIdleOffTakesNoSession(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMSSQL, config.QueryTimeoutUnlimited, "SELECT 1;")
	v := h.v
	v.SetSessionIdleSec(config.SessionIdleOff)
	h.clickAt(executePoint(t, h))
	if !page.Running {
		t.Fatalf("点「执行」没跑起来: %q", v.status)
	}
	if page.sess != nil {
		t.Error("「不保持」那一档也给页签挂了会话对象")
	}
}

// TestIdleSettingChangeDoesNotDisconnectLiveSession 钉快照口径的**这一族版本**：
// 改档位不没收用户正在用的那条连接，只影响下一次点击走哪条路。
//
// 改档与熔断行数、超时档同一类症状：当场生效的话，用户正在读的临时表会在
// 他改完一个下拉之后消失。
func TestIdleSettingChangeDoesNotDisconnectLiveSession(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	sess := f.page.sess
	f.v.SetSessionIdleSec(config.SessionIdleOff)
	if got := int(sess.idleSec.Load()); got != 600 {
		t.Errorf("改档位把手上那条会话的档位也改了（%d）：它会在用户读结果时提前被回收", got)
	}
	if got := f.rec.liveConns(); got != 1 {
		t.Errorf("改档位当场断连（服务端挂着 %d 条）", got)
	}
	// 下一次点击按新档位走旧路：多一条连接、不再问答。
	if err := f.execText(context.Background(), "gate", sessGateStmt); err != nil {
		t.Fatalf("改档之后那次执行失败: %v", err)
	}
	if got := f.rec.dialCount(); got != 2 {
		t.Errorf("改成「不保持」之后没退回旧路（拨号数=%d）", got)
	}
	if got := f.rec.countWith("@@SPID"); got != 1 {
		t.Errorf("问答次数=%d，期望只有建会话那一次", got)
	}
}

// TestNewViewTakesSessionIdleFromPreferences 钉启动那一次读盘：档位从偏好来，
// 三种取值各有归宿——没设置过→默认档，显式 0→不保持，手改成的负数→回落默认档。
// 删掉 NewView 里那一行读数，起手就是 0＝「不保持」，这一族的全部好处静默失效。
func TestNewViewTakesSessionIdleFromPreferences(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	if got := NewView().sessionIdleSec; got != config.DefaultSessionIdleSec {
		t.Fatalf("无偏好文件时起手档位=%d，期望默认 %d", got, config.DefaultSessionIdleSec)
	}
	if err := config.SaveAppSettings(config.AppSettings{SessionIdleSec: config.IntPtr(config.SessionIdleOff)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	if got := NewView().sessionIdleSec; got != config.SessionIdleOff {
		t.Fatalf("显式「不保持」没读进来，起手档位=%d", got)
	}
	if err := config.SaveAppSettings(config.AppSettings{SessionIdleSec: config.IntPtr(-5)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	if got := NewView().sessionIdleSec; got != config.DefaultSessionIdleSec {
		t.Fatalf("手改的负数应回落到默认档，起手档位=%d", got)
	}
}
