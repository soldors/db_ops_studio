package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"

	"db_ops_studio/internal/config"
)

// 本文件是 §6.20 第一批④「执行计划一键入口」的闸门族。
//
// 钉住的是三条「不会报错、只会读错」的形状：
//
//  1. 取计划把语句**执行**了。MySQL/PG 加了 ANALYZE、或 MSSQL 忘了关 SHOWPLAN，
//     症状都不是报错而是一条 UPDATE 真的改了行 / 之后每次执行都只返回一串文本。
//     所以这一族断的是**发出去的语句序列**（逐字），不是返回值。
//  2. 拿不到计划却什么都没发生。Oracle 没有只读的估计划写法，拒绝必须写在状态栏里，
//     并且**同步返回**——不许进执行中、不许推动代际、不许留下页内残影。
//     （现场可能是慢链路或被防火墙挡住的端口，那时"拒绝"要转十几秒圈。）
//  3. 半个计划。脚本里有一条 USE / SET / DDL 时不许跳过它取其余几条，
//     因为被跳过的那一条会改变后面那条的计划。
//
// 三层：纯函数（planRequestFor / planStatusText）、驱动层（executePlan 发的语句序列）、
// 点击链路（工具栏那颗按钮到状态栏与页签状态）。
//
// 负对照（都在源码上实跑过，结果见 DEVELOPMENT.md §6.20.6）：把 `EXPLAIN ` 前缀去掉、
// 把 Setup/Teardown 收成空、把收尾的 context.Background() 换回被掐断的 ctx、
// 把 Oracle 的早退挪到拨号之后，各自红掉对应的哪一条。

// ---------------------------------------------------------------------------
// 记账驱动：把每条语句按「exec / query + 当时 ctx 有没有被掐断」记下来
// ---------------------------------------------------------------------------

type planCall struct {
	op  string // "exec" / "query"
	sql string
	// canceled 是驱动方法被调用那一刻 ctx.Err() 是否已非空。收尾那句要不要用
	// context.Background() 发，只有这个字段能证明——见 TestExecutePlanTeardownIgnoresCanceledContext。
	canceled bool
}

type planRecorder struct {
	mu      sync.Mutex
	calls   []planCall
	failOn  string             // query 命中这条子串就返回错误
	onQuery func(query string) // 在返回错误之前跑，用来在脚本中途掐掉 ctx
}

func (r *planRecorder) record(op, query string, ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, planCall{op: op, sql: query, canceled: ctx.Err() != nil})
}

// sequence 是发出去的话，逐字带顺序。
func (r *planRecorder) sequence() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.calls))
	for _, c := range r.calls {
		out = append(out, c.op+" "+c.sql)
	}
	return out
}

func (r *planRecorder) lastCall() (planCall, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.calls) == 0 {
		return planCall{}, false
	}
	return r.calls[len(r.calls)-1], true
}

// queryFailure 报告这条 query 该不该失败。钩子在锁外跑：它要做的是 cancel，
// 拿着锁去 cancel 会把记账自己的调用堵死。
func (r *planRecorder) queryFailure(query string) error {
	r.mu.Lock()
	failOn, hook := r.failOn, r.onQuery
	r.mu.Unlock()
	var err error
	if failOn != "" && strings.Contains(query, failOn) {
		err = errors.New("闸门注入的取计划失败")
	}
	if hook != nil {
		hook(query)
	}
	return err
}

type planRecordingDriver struct{ rec *planRecorder }

func (d *planRecordingDriver) Open(string) (driver.Conn, error) {
	return &planRecordingConn{rec: d.rec}, nil
}

type planRecordingConn struct{ rec *planRecorder }

// Prepare 故意报错：只走上下文路径才说明 withScopedConn 交出去的那条连接被真的用上了，
// 而不是 database/sql 悄悄降级到另一条它自己开的连接。
func (c *planRecordingConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("闸门驱动不支持 Prepare")
}

func (c *planRecordingConn) Close() error { return nil }

func (c *planRecordingConn) Begin() (driver.Tx, error) {
	return nil, errors.New("闸门驱动不支持事务")
}

func (c *planRecordingConn) ExecContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.rec.record("exec", query, ctx)
	return driver.RowsAffected(0), nil
}

func (c *planRecordingConn) QueryContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.rec.record("query", query, ctx)
	if err := c.rec.queryFailure(query); err != nil {
		return nil, err
	}
	return &planEchoRows{query: query}, nil
}

// planEchoRows 把发出去的那句话原样吐回一格：断言「发出去的是 EXPLAIN…」而
// 「来源标的是用户写的那条」时，两边都读得到。
type planEchoRows struct {
	query string
	done  bool
}

func (r *planEchoRows) Columns() []string { return []string{"Query Plan"} }

func (r *planEchoRows) Close() error { return nil }

func (r *planEchoRows) Next(dest []driver.Value) error {
	if r.done || len(dest) == 0 {
		return io.EOF
	}
	r.done = true
	dest[0] = r.query
	return nil
}

func (r *planEchoRows) ColumnTypeDatabaseTypeName(int) string { return "NVARCHAR" }

func registerPlanDriver(t *testing.T, rec *planRecorder) string {
	t.Helper()
	name := fmt.Sprintf("sql-query-plan-%d", scriptedDriverID.Add(1))
	sql.Register(name, &planRecordingDriver{rec: rec})
	return name
}

// ---------------------------------------------------------------------------
// 第一层：纯函数——发什么、拒绝什么、说什么
// ---------------------------------------------------------------------------

func sameStrings(got, want []string) bool {
	if len(got) == 0 && len(want) == 0 {
		return true
	}
	return reflect.DeepEqual(got, want)
}

// TestPlanRequestForDialects 钉住「每种方言发出去的话」。这张表是这一族的全部口径：
// 前缀加没加、加了几次、SHOWPLAN 开没开、关没关、哪些语句被放进来。
func TestPlanRequestForDialects(t *testing.T) {
	cases := []struct {
		name                 string
		profile              *config.ConnectionProfile
		text                 string
		wantErrContains      string
		wantSetup, wantDown  []string
		wantRun, wantOrigins []string
	}{
		{
			name:        "MySQL 逐条加 EXPLAIN，且不带 ANALYZE",
			profile:     &config.ConnectionProfile{Type: config.ProfileMySQL},
			text:        "SELECT * FROM orders; UPDATE t SET a = 1;",
			wantRun:     []string{"EXPLAIN SELECT * FROM orders", "EXPLAIN UPDATE t SET a = 1"},
			wantOrigins: []string{"SELECT * FROM orders", "UPDATE t SET a = 1"},
		},
		{
			name:        "PostgreSQL 同理，且 CTE 算 SELECT",
			profile:     &config.ConnectionProfile{Type: config.ProfilePostgres},
			text:        "WITH cte AS (SELECT id FROM t) SELECT * FROM cte;",
			wantRun:     []string{"EXPLAIN WITH cte AS (SELECT id FROM t) SELECT * FROM cte"},
			wantOrigins: []string{"WITH cte AS (SELECT id FROM t) SELECT * FROM cte"},
		},
		{
			name:        "SQL Server 语句原样发，靠会话级 SHOWPLAN 开关",
			profile:     &config.ConnectionProfile{Type: config.ProfileMSSQL},
			text:        "SELECT 1;",
			wantSetup:   []string{"SET SHOWPLAN_TEXT ON"},
			wantDown:    []string{"SET SHOWPLAN_TEXT OFF"},
			wantRun:     []string{"SELECT 1"},
			wantOrigins: []string{"SELECT 1"},
		},
		{
			name:            "Oracle 明确拒绝并说出理由",
			profile:         &config.ConnectionProfile{Type: config.ProfileOracle},
			text:            "SELECT 1 FROM dual;",
			wantErrContains: "plan_table",
		},
		{
			name:            "认不出的方言不猜机制",
			profile:         &config.ConnectionProfile{Type: config.ProfileType("db2")},
			text:            "SELECT 1;",
			wantErrContains: "执行计划按方言走",
		},
		{
			name:            "没有资产时不报空指针",
			profile:         nil,
			text:            "SELECT 1;",
			wantErrContains: "请先在设置中维护数据库资产",
		},
		{
			name:            "空文本单独说",
			profile:         &config.ConnectionProfile{Type: config.ProfileMySQL},
			text:            "   ;  ; ",
			wantErrContains: "请输入 SQL 语句",
		},
		{
			name:            "会话语句整段拒绝",
			profile:         &config.ConnectionProfile{Type: config.ProfileMSSQL},
			text:            "USE ERP; SELECT 1;",
			wantErrContains: "第 1 条语句",
		},
		{
			name:            "DDL 整段拒绝",
			profile:         &config.ConnectionProfile{Type: config.ProfileMySQL},
			text:            "SELECT 1; CREATE TABLE t (a int);",
			wantErrContains: "第 2 条语句",
		},
		{
			name:            "已经手打了 EXPLAIN 就不套第二层",
			profile:         &config.ConnectionProfile{Type: config.ProfilePostgres},
			text:            "EXPLAIN SELECT 1;",
			wantErrContains: "本身已经是取计划的语句",
		},
		{
			name:            "没写完的 WITH 取不到计划",
			profile:         &config.ConnectionProfile{Type: config.ProfilePostgres},
			text:            "WITH cte AS (",
			wantErrContains: "还没写到主干语句",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := planRequestFor(tc.profile, tc.text)
			if tc.wantErrContains != "" {
				if err == nil {
					t.Fatalf("期望报错，实际拿到 %+v", req)
				}
				if !strings.Contains(err.Error(), tc.wantErrContains) {
					t.Fatalf("报错文案 = %q，应含 %q", err.Error(), tc.wantErrContains)
				}
				// 整段拒绝：报错时一条都不许发出去。留下半份 Run 就是「部分成功」，
				// 而部分成功正是这一族排除掉的口径。
				if len(req.Run) != 0 || len(req.Origins) != 0 {
					t.Fatalf("拒绝后仍给出了待发语句：Run=%#v Origins=%#v", req.Run, req.Origins)
				}
				return
			}
			if err != nil {
				t.Fatalf("planRequestFor: %v", err)
			}
			if !sameStrings(req.Setup, tc.wantSetup) {
				t.Errorf("Setup = %#v, want %#v", req.Setup, tc.wantSetup)
			}
			if !sameStrings(req.Teardown, tc.wantDown) {
				t.Errorf("Teardown = %#v, want %#v", req.Teardown, tc.wantDown)
			}
			if !sameStrings(req.Run, tc.wantRun) {
				t.Errorf("Run = %#v, want %#v", req.Run, tc.wantRun)
			}
			if !sameStrings(req.Origins, tc.wantOrigins) {
				t.Errorf("Origins = %#v, want %#v", req.Origins, tc.wantOrigins)
			}
			// 「绝不执行」这一条不只靠文案：ANALYZE 会让 EXPLAIN 真跑语句。
			for _, stmt := range req.Run {
				if strings.Contains(strings.ToUpper(stmt), "ANALYZE") {
					t.Errorf("发出去的语句里带 ANALYZE（会真的执行）：%q", stmt)
				}
				if strings.Count(strings.ToUpper(stmt), "EXPLAIN ") > 1 {
					t.Errorf("前缀被加了两遍：%q", stmt)
				}
			}
		})
	}
}

// TestPlanStatusTextShapes 钉状态栏文案。多条计划那句必须指回导航，否则用户会以为
// 「计划就显示这么长」。
func TestPlanStatusTextShapes(t *testing.T) {
	sets := func(n int, rows int) []ResultSet {
		out := make([]ResultSet, 0, n)
		for i := 0; i < n; i++ {
			rs := ResultSet{Columns: []ResultColumn{{Name: "Query Plan"}}}
			for r := 0; r < rows; r++ {
				rs.Rows = append(rs.Rows, []string{"plan line"})
			}
			out = append(out, rs)
		}
		return out
	}
	const d = 5 * time.Millisecond

	if got := planStatusText(planModeExplain, 3, nil, d); got !=
		"执行计划: 3 条语句都没有返回计划，耗时 5 ms（EXPLAIN 估算，语句未执行）" {
		t.Fatalf("零份计划的文案 = %q", got)
	}
	if got := planStatusText(planModeExplain, 1, sets(1, 4), d); got !=
		"执行计划: 4 行，耗时 5 ms（EXPLAIN 估算，语句未执行）" {
		t.Fatalf("单份计划的文案 = %q", got)
	}
	multi := planStatusText(planModeShowPlan, 3, sets(3, 2), d)
	for _, want := range []string{"3 条语句", "3 份计划", "Alt+←→", "SET SHOWPLAN_TEXT，语句未执行"} {
		if !strings.Contains(multi, want) {
			t.Errorf("多份计划的文案 %q 缺 %q", multi, want)
		}
	}
	// 「语句未执行」不是装饰：这一句是用户判断「我有没有把生产库改了一遍」的唯一依据。
	if !strings.Contains(planStatusText(planModeExplain, 1, sets(1, 1), d), "未执行") {
		t.Error("文案没交代语句没执行")
	}
	if !strings.Contains(planTruncatedText(), "上限") {
		t.Errorf("截断提示 = %q", planTruncatedText())
	}
}

// ---------------------------------------------------------------------------
// 第二层：executePlan 实际发出去的顺序
// ---------------------------------------------------------------------------

// TestExecutePlanShowPlanSequence 是这一族的主闸门：一次取计划到底发了哪几句话、
// 按什么顺序发。缺陷形状是「少发收尾」和「前缀加了两遍」，都只在序列上看得见。
//
// req 由 planRequestFor 现算而不是手搭：手搭的话，这条闸门只测 executePlan 一半，
// 「planRequestFor 忘了填 Setup」这类缺陷就只剩纯函数那层在守（实测过：手搭版本对
// 该变异毫无反应）。这里要的是整条链子一起红。
func TestExecutePlanShowPlanSequence(t *testing.T) {
	h := newQueryHarness(t, 0)
	rec := &planRecorder{}
	profile := &config.ConnectionProfile{Type: config.ProfileMSSQL}
	req, err := planRequestFor(profile, "SELECT * FROM orders; UPDATE t SET a = 1;")
	if err != nil {
		t.Fatal(err)
	}
	results, err := h.v.executePlan(context.Background(), nil, registerPlanDriver(t, rec), "",
		req, profile, "ERP", 0)
	if err != nil {
		t.Fatalf("executePlan: %v（发出序列=%#v）", err, rec.sequence())
	}

	want := []string{
		// 先把这条连接切到页签选中的库，再开 SHOWPLAN：反过来会让计划按登录默认库算。
		"exec USE [ERP];",
		"exec SET SHOWPLAN_TEXT ON",
		"query SELECT * FROM orders",
		"query UPDATE t SET a = 1",
		"exec SET SHOWPLAN_TEXT OFF",
	}
	if !sameStrings(rec.sequence(), want) {
		t.Fatalf("发出序列 =\n%#v\nwant\n%#v", rec.sequence(), want)
	}
	if len(results) != 2 {
		t.Fatalf("结果份数 = %d, want 2", len(results))
	}
	for i, rs := range results {
		if got, wantRow := rs.Rows[0][0], req.Run[i]; got != wantRow {
			t.Errorf("第 %d 份计划内容 = %q, want %q", i+1, got, wantRow)
		}
		if rs.Statement != i+1 {
			t.Errorf("第 %d 份计划的来源语句序号 = %d", i+1, rs.Statement)
		}
		if rs.StatementText != statementPreview(req.Origins[i]) {
			t.Errorf("第 %d 份计划的来源摘要 = %q, want %q", i+1, rs.StatementText, statementPreview(req.Origins[i]))
		}
	}
}

// TestExecutePlanExplainPrefixesEachStatement 管 MySQL/PG 那一档：前缀逐条加一次，
// 而且**来源标的仍是用户写的那条**——「这是哪条语句的计划」不能被工具自己加的前缀占掉。
func TestExecutePlanExplainPrefixesEachStatement(t *testing.T) {
	h := newQueryHarness(t, 0)
	rec := &planRecorder{}
	profile := &config.ConnectionProfile{Type: config.ProfileMySQL, Database: "gate"}
	req, err := planRequestFor(profile, "SELECT 1; SELECT 2;")
	if err != nil {
		t.Fatal(err)
	}
	results, err := h.v.executePlan(context.Background(), nil, registerPlanDriver(t, rec), "",
		req, profile, "gate", 0)
	if err != nil {
		t.Fatalf("executePlan: %v", err)
	}
	want := []string{"exec USE `gate`;", "query EXPLAIN SELECT 1", "query EXPLAIN SELECT 2"}
	if !sameStrings(rec.sequence(), want) {
		t.Fatalf("发出序列 = %#v, want %#v", rec.sequence(), want)
	}
	if len(results) != 2 {
		t.Fatalf("结果份数 = %d, want 2", len(results))
	}
	if results[0].StatementText != "SELECT 1" {
		t.Fatalf("来源摘要 = %q, want 用户写的那条", results[0].StatementText)
	}
}

// TestExecutePlanTeardownIgnoresCanceledContext 钉住收尾那句怎么发：
// 中途连接被掐断（取消、网络断）时，收尾也必须发出去，而且不能跟着那个已经作废的 ctx 发。
// 今天这条连接出函数就丢，OFF 看着多余；但 §6.20.2 ② 已拍板「每页签独占一条物理连接」，
// 那一天漏掉收尾会让之后每一次执行都只返回计划。
//
// 两条断言都有牙：收尾用回 ctx 时，要么根本没落到驱动（sequence 里没有 OFF），
// 要么落到驱动时 canceled=true——两种都红。
func TestExecutePlanTeardownIgnoresCanceledContext(t *testing.T) {
	h := newQueryHarness(t, 0)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	rec := &planRecorder{failOn: "UPDATE t SET a = 2"}
	rec.onQuery = func(query string) {
		if strings.Contains(query, "UPDATE") {
			cancel()
		}
	}
	req := planRequest{
		Mode:     planModeShowPlan,
		Setup:    []string{mssqlShowPlanOn},
		Teardown: []string{mssqlShowPlanOff},
		Run:      []string{"SELECT 1", "UPDATE t SET a = 2"},
		Origins:  []string{"SELECT 1", "UPDATE t SET a = 2"},
	}
	results, err := h.v.executePlan(ctx, nil, registerPlanDriver(t, rec), "", req,
		&config.ConnectionProfile{Type: config.ProfileMSSQL}, "ERP", 0)
	if err == nil {
		t.Fatal("注入的失败被吞掉了，下面的收尾断言成了空断言")
	}
	// 部分成功不是这一族的口径：报错时结果也不许留下半份计划。
	if results != nil {
		t.Fatalf("取计划失败仍返回了 %d 份计划", len(results))
	}
	last, ok := rec.lastCall()
	if !ok || last.sql != mssqlShowPlanOff || last.op != "exec" {
		t.Fatalf("第二条语句失败后没收尾（最后一步=%+v，序列=%#v）", last, rec.sequence())
	}
	if last.canceled {
		t.Fatalf("收尾跟着已取消的 ctx 发出去了，等于没发：%#v", rec.sequence())
	}
	if got := strings.Count(strings.Join(rec.sequence(), "\n"), mssqlShowPlanOff); got != 1 {
		t.Fatalf("收尾发了 %d 次, want 1", got)
	}
}

// ---------------------------------------------------------------------------
// 第三层：点击链路
// ---------------------------------------------------------------------------

// closedPort 要一个「确定没人监听」的端口：Listen 拿到一个空闲端口后立刻 Close。
//
// 这一族本来想拿「端口有没有被握过手」当「拒绝发生得早不早」的证据，实测证不成：
// revealIn 找命中点时要把工具栏那一排逐个悬停扫过去，而「美化」那颗的 OnHover 回调是
// markCompletionsStale + scheduleCompletionWarm（view.go:143-150），warm 自己就按页签
// 资产起一条后台连接去列表（栈：runCompletionWarm → buildCompletionSchemaFromProfile →
// schemaSnapshot → mysql.NewConnector）。于是端口计数把补全的拨号也算进来，
// 「这颗按钮拨了号」和「这颗按钮没拨号」两边都归因不到这颗按钮上。
//
// 换成能归因的三样：这一页同不同意执行（Running）、代际动没动（Epoch）、
// 状态栏说的是哪句。端口选「没人监听」，于是万一拒绝挪到拨号之后，回来的是
// 一句 dial 失败文案，恰好被状态断言抓个正着。
func closedPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("取空闲端口失败: %v", err)
	}
	_, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("解析监听地址: %v", err)
	}
	var port int
	if _, err := fmt.Sscanf(portStr, "%d", &port); err != nil {
		t.Fatalf("端口号 %q: %v", portStr, err)
	}
	_ = ln.Close()
	return port
}

// newPlanHarness 起一页签的模块，资产指向调用方给的端口。方言与端口都由调用方给：
// 这一族要同时跑「黑洞端口上真的跑起来」和「拒绝那条根本不碰端口」两种形状。
//
// 资产名带测试名：config.SetProfiles 是进程级全局，前一条闸门留下的后台 goroutine
// （没跑完的执行、延后触发的补全 warm）会重新解析资产，撞名就会串到本条闸门身上。
func newPlanHarness(t *testing.T, profileType config.ProfileType, port int, sqlText string) (*resultPanelHarness, *QueryPage) {
	t.Helper()
	name := "闸门库-" + t.Name()
	config.SetProfiles([]config.ConnectionProfile{{
		Name:     name,
		Type:     profileType,
		Host:     "127.0.0.1",
		Port:     port,
		User:     "gate",
		Password: "gate-not-a-secret",
		Database: "gate",
	}})
	t.Cleanup(func() { config.SetProfiles(nil) })

	h := newQueryHarness(t, 0)
	h.v.addPage()
	page := h.v.currentPage()
	page.Connection = name
	page.Database = "gate"
	page.Editor.SetText(sqlText)
	// syncProfiles 在排版里跑，资产列表要落一帧才认得这个页签绑的资产名；不 frame 就会
	// 一路走到「请先在设置中维护数据库资产」那条早退，下面的断言全部空转。
	h.frame()
	h.frame()
	return h, page
}

// planPoint 找出工具栏那颗「执行计划」的真实命中点。
func planPoint(t *testing.T, h *resultPanelHarness) f32.Point {
	t.Helper()
	pt, ok := h.revealIn(h.v.Plan.Clicked(), 8, 40, 400, 260)
	if !ok {
		t.Fatal("工具栏上扫不到「执行计划」的命中点")
	}
	return pt
}

// settleQuiet 落够一段时间，用来给「另一种写法会在后台把状态改掉」留出到账的机会。
// 300ms 是黑洞端口上那条取消在 8s 超时里实测到账的量级，这里留一个数量级余量。
func settleQuiet(h *resultPanelHarness) {
	h.t.Helper()
	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		h.frame()
		time.Sleep(10 * time.Millisecond)
	}
}

// TestPlanClickRunsOnCurrentTabAndStops 点下那颗按钮的完整生命周期：
// 这一页进入执行中 → 「停止」掐得掉它 → 回来的是「执行计划失败」。
//
// 中段那句是关键：runPlan 若忘了把 cancel 挂到页签上，「停止」就没有可停的东西，
// 这一页会永远停在「执行计划中」——黑洞端口正是用来把这种残留逼出来的。
func TestPlanClickRunsOnCurrentTabAndStops(t *testing.T) {
	h, page := newPlanHarness(t, config.ProfileMySQL, blackholePort(t), "SELECT 1;")
	v := h.v
	h.clickAt(planPoint(t, h))
	if !page.Running {
		t.Fatalf("点「执行计划」没让这一页进入执行中，status=%q", v.status)
	}
	if page.Status != "执行计划中..." {
		t.Errorf("页内状态 = %q, want 执行计划中...", page.Status)
	}
	if page.Epoch == 0 {
		t.Error("取计划没推进这一页的执行代际，关页签后迟到的回投就没人挡")
	}
	if page.Cancel == nil {
		t.Fatal("这一页的执行没登记自己的取消句柄，「停止」停不了它")
	}
	h.clickAt(cancelPoint(t, h))
	if !h.settle(func() bool { return !page.Running && page.Duration > 0 }) {
		t.Fatal("点「停止」没能停掉这一页的取计划（黑洞端口上它永远跑不完）")
	}
	if !strings.Contains(v.status, "执行计划失败") {
		t.Fatalf("取消后的反馈 = %q，应说明这次取计划失败了", v.status)
	}
}

// TestPlanButtonStaysClickableWhileQueryRuns 钉两件事：这颗按钮**不置灰**，
// 而按下去会说出为什么没动——与 §6.20 第 2 项修掉的那个静默丢弃同一条口径。
func TestPlanButtonStaysClickableWhileQueryRuns(t *testing.T) {
	h, page := newPlanHarness(t, config.ProfileMySQL, blackholePort(t), "SELECT 1;")
	v := h.v
	h.clickAt(executePoint(t, h))
	if !page.Running {
		t.Fatal("前置：这一页的查询没在跑，后面的守卫断言成了空断言")
	}
	epoch := page.Epoch
	h.frame()
	if v.Plan.Disabled {
		t.Fatal("执行中把「查看执行计划」置灰了：本仓库的口径是拒绝要说出来，不是把按钮变灰")
	}
	v.setStatus("")
	h.clickAt(planPoint(t, h))
	if page.Epoch != epoch {
		t.Fatalf("查询在跑时又发了一条取计划（epoch %d -> %d）", epoch, page.Epoch)
	}
	if v.status != runningTabGuardText {
		t.Fatalf("守卫文案 = %q, want 与「执行」共用同一句 %q", v.status, runningTabGuardText)
	}
	if page.Status != "查询执行中..." {
		t.Errorf("守卫把页内状态改写了: %q", page.Status)
	}
}

// TestOraclePlanRefusalIsSynchronous 是「拒绝要便宜」：Oracle 那一档为一个根本拿不到的
// 计划不该去开一条连接（现场可能是慢链路或被防火墙挡住的端口，症状是点了转十几秒圈）。
// 立即断 Running/Epoch 不给调度窗口，再用 settleQuiet 等一段：那之后状态栏还必须是
// 那句拒绝，否则就是后台的 dial 失败回来改了口。
func TestOraclePlanRefusalIsSynchronous(t *testing.T) {
	h, page := newPlanHarness(t, config.ProfileOracle, closedPort(t), "SELECT 1 FROM dual;")
	v := h.v
	h.clickAt(planPoint(t, h))
	if page.Running {
		t.Fatal("Oracle 的取计划被拒绝了，这一页却进入了执行中")
	}
	if page.Epoch != 0 {
		t.Fatalf("拒绝也推进了代际（epoch=%d）", page.Epoch)
	}
	settleQuiet(h)
	if !strings.HasPrefix(v.status, "执行计划: ") {
		t.Fatalf("状态栏 = %q，应以「执行计划: 」开头（若成了「执行计划失败: dial …」说明拒绝挪到了拨号之后）", v.status)
	}
	for _, want := range []string{"plan_table", "DBMS_XPLAN"} {
		if !strings.Contains(v.status, want) {
			t.Errorf("拒绝文案没说清这一档为什么没有一键，缺 %q：%q", want, v.status)
		}
	}
	// 页内状态不许留下「执行计划中」的残影，否则结果框会亮着却什么都没有。
	if strings.Contains(page.Status, "执行计划中") {
		t.Fatalf("页内状态残留: %q", page.Status)
	}
}

// TestEmptyPlanScriptRefusesSynchronously 空文本同理：不进执行中，且说的还是那句提示。
func TestEmptyPlanScriptRefusesSynchronously(t *testing.T) {
	h, page := newPlanHarness(t, config.ProfileMySQL, closedPort(t), "  ")
	v := h.v
	h.clickAt(planPoint(t, h))
	if page.Running {
		t.Fatal("空脚本被当成一次执行发了出去")
	}
	settleQuiet(h)
	if got := v.status; got != "执行计划: 请输入 SQL 语句" {
		t.Fatalf("状态栏 = %q", got)
	}
	if page.Epoch != 0 {
		t.Fatalf("空脚本推进了代际（epoch=%d）", page.Epoch)
	}
}
