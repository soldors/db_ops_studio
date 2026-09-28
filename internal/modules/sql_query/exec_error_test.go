package sql_query

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/lib/pq"
	mssql "github.com/microsoft/go-mssqldb"
	oraNetwork "github.com/sijms/go-ora/v2/network"

	"db_ops_studio/internal/config"
)

// 本文件是 §6.20 第 3 项「错误定位」里不依赖切分器偏移的那一半（口径见 exec_error.go 抬头）。
//
// 缺陷形状只有一个：`return err` 那一行把已经算出来的三样东西丢了。但它红的方式有三种，
// 三种都要有闸门，因为每一种的修法不一样：
//
//  1. 定位信息根本没往上传 ⇒ 屏幕上只剩驱动原文，长脚本里读不出断在哪一条。
//  2. 往上**包了一层**，于是所有拿错误值做判断的地方开始改口：`err == nil`（收尾留不留会话）、
//     `errors.Is`（取消与超时那两条）、以及把 err 打进日志的那几处。所以这一族有一半在钉
//     "包装没改变任何判断"，而不只是在钉"文案变好了"。
//  3. 编号是从驱动身上取的 ⇒ 取值表一旦抄错（方法名、值/指针接收者、版本升级改了形状），
//     闸门要当场红。所以这里一律用**驱动本体的错误类型**，不自造带同名方法的假错误。
//
// 另有一条覆盖面边界写在第四层：黑洞端口那条点击链路在**连接期**就失败，一条语句都没发出去，
// 所以它只能断反面（不许凭空长出定位信息），证不到"定位信息真的一路走到了状态栏"那根接线。
// 接线那一句改前改后产出的字符串逐字节相同，任何输出断言都分不开——已记进 §10.3。

// ---------------------------------------------------------------------------
// 第一层：说什么话
// ---------------------------------------------------------------------------

// TestExecutionFailureTextShapes 钉那一行的四种读法，以及三条"刻意不说"的判据。
func TestExecutionFailureTextShapes(t *testing.T) {
	cases := []struct {
		name string
		fail statementFailure
		want string
	}{
		{
			name: "只有一条语句：不报序号、不报摘要",
			fail: statementFailure{ordinal: 1, total: 1, preview: "SELECT * FROM T"},
			want: "查询失败: boom",
		},
		{
			// 带编号的两例都用**驱动本体的错误类型**，不用 errors.New：循环里有一句前置
			// 在核对「这一例写的 code 真的能从 err 身上取到」，抄一个取不到的编号就地红。
			name: "只有一条语句但取得到编号",
			fail: statementFailure{
				ordinal: 1, total: 1, preview: "SELECT * FROM T", code: "257",
				err: mssql.Error{Number: 257, Message: "Incorrect syntax near 'X'."},
			},
			want: "查询失败 [257]: mssql: Incorrect syntax near 'X'.",
		},
		{
			name: "长脚本里断在中间",
			fail: statementFailure{
				ordinal: 2, total: 3, executed: 1, preview: "UPDATE T SET A = 1", code: "208",
				err: mssql.Error{Number: 208, Message: "Invalid object name 'T'."},
			},
			want: "查询失败 [208]: 第 2/3 条「UPDATE T SET A = 1」，前面 1 条已执行 · mssql: Invalid object name 'T'.",
		},
		{
			// 编号不一定长数字：PG 那一格是 SQLSTATE。
			name: "PG 的编号是五个字符",
			fail: statementFailure{
				ordinal: 1, total: 2, preview: "SELECT * FROM t", code: "42P01",
				err: &pq.Error{Code: "42P01", Message: `relation "t" does not exist`},
			},
			want: "查询失败 [42P01]: 第 1/2 条「SELECT * FROM t」 · pq: relation \"t\" does not exist",
		},
		{
			name: "断在第一条：不说「前面 0 条已执行」",
			fail: statementFailure{ordinal: 1, total: 3, executed: 0, preview: "SELECT 1"},
			want: "查询失败: 第 1/3 条「SELECT 1」 · boom",
		},
		{
			name: "开着事务时那几条还没落盘",
			fail: statementFailure{ordinal: 3, total: 4, executed: 2, preview: "DELETE FROM T", uncommitted: true},
			want: "查询失败: 第 3/4 条「DELETE FROM T」，前面 2 条已执行（未提交） · boom",
		},
		{
			name: "取不到编号就不出现空括号",
			fail: statementFailure{ordinal: 2, total: 2, executed: 1, preview: "SELECT 2"},
			want: "查询失败: 第 2/2 条「SELECT 2」，前面 1 条已执行 · boom",
		},
		{
			name: "没有摘要时不画一对空引号",
			fail: statementFailure{ordinal: 2, total: 2, executed: 1},
			want: "查询失败: 第 2/2 条，前面 1 条已执行 · boom",
		},
		{
			// 行列排在摘要之后、"前面 N 条"之前：夹在「第 2/3 条」与引号中间会把两个
			// 限定语挤成一串括号，读起来分不清哪个是语句号。
			name: "多行脚本里报出行与列",
			fail: statementFailure{
				ordinal: 2, total: 3, executed: 1, preview: "SELECT * FROM T",
				line: 12, column: 5,
			},
			want: "查询失败: 第 2/3 条「SELECT * FROM T」（第 12 行第 5 列），前面 1 条已执行 · boom",
		},
		{
			name: "起点在第 1 行就只报列",
			fail: statementFailure{
				ordinal: 2, total: 3, executed: 1, preview: "SELECT * FROM T",
				line: 1, column: 11,
			},
			want: "查询失败: 第 2/3 条「SELECT * FROM T」（第 11 列），前面 1 条已执行 · boom",
		},
		{
			// 从行首开始的一句：列恒为 1，说了等于没说，所以只报行。
			name: "起点在第 1 列就只报行",
			fail: statementFailure{
				ordinal: 2, total: 3, executed: 1, preview: "SELECT * FROM T",
				line: 7, column: 1,
			},
			want: "查询失败: 第 2/3 条「SELECT * FROM T」（第 7 行），前面 1 条已执行 · boom",
		},
		{
			// 换算不出来（line 为 0）时整段不出现，与 code 为空不画 `[]` 同一档。
			name: "行列没算出来就不出现",
			fail: statementFailure{
				ordinal: 2, total: 3, executed: 1, preview: "SELECT * FROM T",
				line: 0, column: 0,
			},
			want: "查询失败: 第 2/3 条「SELECT * FROM T」，前面 1 条已执行 · boom",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.fail.err
			if err == nil {
				err = errors.New("boom")
			}
			f := tc.fail
			f.err = err
			if f.code != "" && databaseErrorCode(err) != f.code {
				t.Fatalf("前置：这一例把 code 写成 %q，但 err 身上取不到它", f.code)
			}
			if got := executionFailureText(&f); got != tc.want {
				t.Errorf("executionFailureText =\n  %q\n期望\n  %q", got, tc.want)
			}
		})
	}
	// 错误值为空时不该产出一句"查询失败: "打头的光杆文案（调用方在这里没有别的可说）。
	if got := executionFailureText(nil); got != "" {
		t.Errorf("executionFailureText(nil) = %q, want 空串", got)
	}
}

// TestSingleStatementFailureLineIsByteIdentical 钉「常见情形一个字都不变」。
//
// 绝大多数点击是单条语句或选区执行，而那一格只有 MaxLines=1 一行。这一条不是风格要求：
// 拿本轮之前那一句的拼法（"查询失败: " + err.Error()）现算一遍再逐字节比，
// 才挡得住"给最常见的情形加前缀"这种顺手的改动。
//
// 载体上**带着**行列而文案一个字不变，是这一批新加的判据（§6.20.10 口径 2）：
// 一条语句就是整个编辑器，行列只是把用户正看着的那几行复述一遍。所以这里必须填
// line/column，只填零的话这一条退化成上一条闸门的副本，证不到"单条那一档不看行列"。
func TestSingleStatementFailureLineIsByteIdentical(t *testing.T) {
	for _, msg := range []string{"boom", "pq: relation \"t\" does not exist", "context canceled"} {
		err := errors.New(msg)
		old := "查询失败: " + err.Error()
		f := &statementFailure{ordinal: 1, total: 1, executed: 0, preview: statementPreview(msg),
			line: 7, column: 3, err: err}
		if got := executionFailureText(f); got != old {
			t.Errorf("单条语句的文案变了:\n  现在 %q\n  以前 %q", got, old)
		}
	}
}

// TestStatementLocationTextShapes 钉那一小截的四种读法与一条反面。
//
// 反面（第 1 行／第 1 列不说）是这一档的全部取舍：页脚只有一行，而四家驱动的脚本
// 十有八九从第 1 行开始，报出来就是把两个字的信息量摊到零。
func TestStatementLocationTextShapes(t *testing.T) {
	cases := []struct {
		line, column int
		want         string
	}{
		{1, 1, ""},
		{1, 11, "第 11 列"},
		{7, 1, "第 7 行"},
		{12, 5, "第 12 行第 5 列"},
		// 换算不出来：整段不出现，而不是补一个"第 0 行"。
		{0, 0, ""},
		{0, 9, ""},
		{-1, -1, ""},
	}
	for _, tc := range cases {
		if got := statementLocationText(tc.line, tc.column); got != tc.want {
			t.Errorf("statementLocationText(%d, %d) = %q, want %q", tc.line, tc.column, got, tc.want)
		}
	}
}

// TestUnwrappedErrorFallsBackToOldLine 钉"没有载体时原样说话"。
// 取计划、建表语句、重命名那一族都不经 executeQuery 的循环，它们必须一个字都不受这一批影响。
func TestUnwrappedErrorFallsBackToOldLine(t *testing.T) {
	err := errors.New("读取源码失败")
	if got := executionFailureText(fmt.Errorf("包一层: %w", err)); got != "查询失败: 包一层: 读取源码失败" {
		t.Errorf("无载体时的回退 = %q", got)
	}
}

// ---------------------------------------------------------------------------
// 第二层：编号从哪儿来（用驱动本体的类型，不自造假错误）
// ---------------------------------------------------------------------------

// TestDatabaseErrorCodeAgainstRealDriverErrors 把四家驱动的Error类型各摆一个真的进来。
//
// 为什么不用自造的"带同名方法的假错误"：那只能证明我的接口签名自洽，证明不了
// v1.7.2 的 mssql.Error 真的满足它。方法改名、接收者从值改成指针、或者像 go-ora 那样
// 干脆没有访问器，都只是"取值表抄错"这一类，只有拿真类型跑才算证过。
func TestDatabaseErrorCodeAgainstRealDriverErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		// mssql.Error 是**值类型**（不是指针）：这一例同时钉住"值接收者也能被 errors.As 命中"。
		{"mssql", mssql.Error{Number: 257, Message: "Incorrect syntax near 'X'."}, "257"},
		{"mssql 包在 fmt 里仍然取到", fmt.Errorf("执行语句: %w", mssql.Error{Number: 102}), "102"},
		{"pq", &pq.Error{Severity: "ERROR", Code: "42P01", Message: `relation "t" does not exist`}, "42P01"},
		// 空 Code：pq 在非服务端错误上会给空串，画成 [] 就是凭空多一对括号。
		{"pq 空编号", &pq.Error{Message: "driver: bad connection"}, ""},
		// 这两家的编号本来就在文本里，所以这里必须是空串（见下一条闸门的反向证据）。
		{"mysql 不重复报", &mysqlDriver.MySQLError{Number: 1146, SQLState: [5]byte{'4', '2', 'S', '0', '2'}, Message: "Table 'db.t' doesn't exist"}, ""},
		{"oracle 不重复报", &oraNetwork.OracleError{ErrCode: 942, ErrMsg: "ORA-00942: table or view does not exist"}, ""},
		{"网络错误没有编号", errors.New("dial tcp 127.0.0.1:1: connectex: refused"), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := databaseErrorCode(tc.err); got != tc.want {
				t.Errorf("databaseErrorCode(%T) = %q, want %q", tc.err, got, tc.want)
			}
		})
	}
}

// TestErrorCodePremisesHoldOnDriverText 钉上面那条判据赖以成立的**四条前提**。
//
// 这一条比取值本身重要：整个"只给 MSSQL/PG 补编号"的决定，靠的是「前两家 Error() 里没有编号、
// 后两家有」。哪天驱动升级把编号写进了文本，这里就红，而那时该做的显然是**撤掉这一处提取**
// 而不是让用户看到两遍同一个数。反过来，若前两家哪天改了访问器让取号失效，上一条会红。
func TestErrorCodePremisesHoldOnDriverText(t *testing.T) {
	mssqlText := mssql.Error{Number: 257, Message: "Incorrect syntax near 'X'."}.Error()
	if strings.Contains(mssqlText, "257") {
		t.Errorf("前提变了：mssql 的 Error() 现在自带编号（%q），这一处提取该撤", mssqlText)
	}
	pqText := (&pq.Error{Code: "42P01", Message: `relation "t" does not exist`}).Error()
	if strings.Contains(pqText, "42P01") {
		t.Errorf("前提变了：pq 的 Error() 现在自带 SQLSTATE（%q），这一处提取该撤", pqText)
	}
	mysqlText := (&mysqlDriver.MySQLError{Number: 1146, SQLState: [5]byte{'4', '2', 'S', '0', '2'}, Message: "Table 'db.t' doesn't exist"}).Error()
	if !strings.Contains(mysqlText, "1146") || !strings.Contains(mysqlText, "42S02") {
		t.Errorf("前提变了：mysql 的 Error() 不再带编号（%q），这一家要补提取", mysqlText)
	}
	oracleText := (&oraNetwork.OracleError{ErrCode: 942, ErrMsg: "ORA-00942: table or view does not exist"}).Error()
	if !strings.Contains(oracleText, "ORA-00942") {
		t.Errorf("前提变了：go-ora 的 Error() 不再带 ORA 编号（%q），这一家要补提取", oracleText)
	}
}

// ---------------------------------------------------------------------------
// 第三层：定位信息真的从执行循环里长出来
// ---------------------------------------------------------------------------

// runFailureScript 按生产的那条路跑一段脚本：UI 线程位置上取会话，协程里跑 executeQuery。
func runFailureScript(t *testing.T, f *sessFixture, sess *pageSession, sqlText string) error {
	t.Helper()
	_, _, err := f.v.executeQuery(context.Background(), sess, f.driver, f.dsn,
		sqlScript{Text: sqlText}, f.profile, "gate", 0, nil)
	return err
}

// TestExecuteQueryFailureCarriesStatementPosition 是这一族的主闸门：三句脚本断在第二句，
// 传回调用方的那个 error 身上要带着序号、总数、已执行条数与摘要。
//
// 同一个函数里还钉三条"包装不许改变判断"的既有行为：Error() 仍是驱动原文（日志与
// `%v` 的读法不变）、Unwrap() 交回原错（errors.Is 那条路没被截断）、
// 失败那一次的收尾仍然不留会话（withSessionConn 判的是 err == nil，包一层不该让它变成非错）。
func TestExecuteQueryFailureCarriesStatementPosition(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	f.rec.setFailOn("BOOM")
	sess := f.v.sessionFor(f.page, f.driver, f.dsn, f.profile, "gate")

	err := runFailureScript(t, f, sess, "SELECT 1; BOOM; SELECT 2;")
	if err == nil {
		t.Fatal("第二句没被脚本判失败，这一族前置就断了")
	}
	var fail *statementFailure
	if !errors.As(err, &fail) {
		t.Fatalf("回传的是 %T，没有定位信息: %v", err, err)
	}
	if fail.ordinal != 2 || fail.total != 3 {
		t.Errorf("断点 = 第 %d/%d 条，期望 2/3", fail.ordinal, fail.total)
	}
	if fail.executed != 1 {
		t.Errorf("失败前已执行 %d 条，期望 1（第一句 SELECT 1 是干净返回的）", fail.executed)
	}
	if fail.preview != "BOOM" {
		t.Errorf("摘要 = %q, want BOOM", fail.preview)
	}
	// 行列走的是**载体**而不是文案：换算错了这里先红，不必等到那一长串拼合断言。
	if fail.line != 1 || fail.column != 11 {
		t.Errorf("断点行列 = %d:%d，want 1:11（BOOM 在单行脚本的第 11 列）", fail.line, fail.column)
	}
	// 编号取不到：这是注入的 Go 错误，不是服务端错误。取不到时必须整段不出现，
	// 而不是造一个 0 号——"错误 0"在现场读起来像真的编号。
	if fail.code != "" {
		t.Errorf("无编号的错误取出了编号 %q", fail.code)
	}
	if fail.uncommitted {
		t.Error("没开事务却报了未提交")
	}

	// 断点之后的语句一条都不发：这条与「取计划整段拒绝」同一条口径，
	// 半执行状态在医疗现场没法解释。
	if got := f.rec.countWith("SELECT 2"); got != 0 {
		t.Errorf("失败之后还发了 %d 次 SELECT 2", got)
	}

	// 三条"包装不改变判断"：
	if fail.Error() != "闸门注入的失败: BOOM" {
		t.Errorf("Error() 不再等于驱动原文: %q", fail.Error())
	}
	if !errors.Is(err, fail.Unwrap()) {
		t.Error("Unwrap() 没交回原错，errors.Is 那条路被截断了")
	}
	if got := f.rec.liveConns(); got != 0 {
		t.Errorf("失败那一次之后服务端还挂着 %d 条会话，期望 0（收尾 keep 判据被包装改动了）", got)
	}

	text := executionFailureText(err)
	// 「第 11 列」是手数出来的：脚本一行，`BOOM` 从字节 10 起，1 基即 11。行不出现是
	// 因为第 1 行等于默认值（见 statementLocationText）。这一格从 §6.20.10 起才有，
	// 所以两条断点闸门都要把它一起钉住，否则删掉 view.go 里那句 lineCol 也没人红。
	if want := "查询失败: 第 2/3 条「BOOM」（第 11 列），前面 1 条已执行 · 闸门注入的失败: BOOM"; text != want {
		t.Errorf("状态栏那一行 =\n  %q\n期望\n  %q", text, want)
	}
	if !strings.HasPrefix(text, "查询失败") {
		t.Error("这一行不再以「查询失败」打头，页签状态与既有判据的读法都变了")
	}
}

// TestExecuteQueryFailureCarriesDriverErrorCode 补上"编号那一格真的被填了"这一根接线。
//
// 为什么上一闸门证不到它：注入的是一个 Go 错误，`code` 本来就该是空串，所以把
// view.go 里那句 `code: databaseErrorCode(err)` 整行删掉，上一闸门照样绿。这一条改用
// **服务端错误本体**（mssql.Error 值类型，与真库回上来的形状一致）从驱动层注进去，
// 于是编号要经过「驱动 → database/sql → 循环 → 载体 → 那一行」整条路才到得了断言。
func TestExecuteQueryFailureCarriesDriverErrorCode(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	f.rec.setFailErrOn("BOOM", mssql.Error{Number: 8152, Message: "String or binary data would be truncated."})
	sess := f.v.sessionFor(f.page, f.driver, f.dsn, f.profile, "gate")

	err := runFailureScript(t, f, sess, "SELECT 1; BOOM; SELECT 2;")
	var fail *statementFailure
	if !errors.As(err, &fail) {
		t.Fatalf("回传的是 %T，没有定位信息", err)
	}
	if fail.code != "8152" {
		t.Errorf("服务端编号没跟着走到界面上：code = %q, want 8152", fail.code)
	}
	// Error() 仍是驱动原文 ⇒ 日志与 %v 那一读法没被定位信息污染。
	if fail.Error() != "mssql: String or binary data would be truncated." {
		t.Errorf("Error() 变了: %q", fail.Error())
	}
	want := "查询失败 [8152]: 第 2/3 条「BOOM」（第 11 列），前面 1 条已执行 · mssql: String or binary data would be truncated."
	if got := executionFailureText(err); got != want {
		t.Errorf("状态栏那一行 =\n  %q\n期望\n  %q", got, want)
	}
	// 错误本体是值类型：As 命中它靠的是"值也满足接口"，这条在第二层已经钉过，
	// 这里再钉一次它**穿过了 database/sql**（驱动层回 error 接口时值会被装箱，装箱不丢方法）。
	if got := databaseErrorCode(err); got != "8152" {
		t.Errorf("从整条包装链上取编号 = %q, want 8152", got)
	}
}

// 这一族上面三条用的都是**一行**脚本，行号恒为 1、按口径不出现，所以把
// `line, column := script.lineCol(span.Start)` 那一行整行删掉它们也只会红在"列"那一格。
// 这一条改多行脚本，并且**从页签编辑器取快照**（executionSQLScript），
// 于是行号要走完「编辑器全文 → Base+Start → 载体 → 那一行」才是断言里的那个数。
func TestExecuteQueryFailureCarriesStatementLine(t *testing.T) {
	// 行号栏数出来：1 空行、2 注释、3 SELECT、4 空行、5 UPDATE 与 BOOM 同行。
	const full = "\n-- 前置注释\nSELECT 1;\n\nUPDATE T SET A = 1; BOOM;\n"
	// 第 5 行那两个空格也要一起算：Base 少一个字节，列就会差一格，而行号看不出来。
	const line5Start, line5End = 19, 44

	cases := []struct {
		name         string
		caretStart   int
		caretEnd     int
		wantOrdinal  int
		wantTotal    int
		wantExecuted int
	}{
		{name: "整篇执行", wantOrdinal: 3, wantTotal: 3, wantExecuted: 2},
		// 只选中第 5 行那一句：条数变了，但行号必须是同一个 5——用户找的是屏幕上那一行，
		// 不是"本次脚本里的第几行"。这里也是最容易做歪的一档：丢掉 Source 就报成第 1 行。
		{name: "选区执行", caretStart: line5Start, caretEnd: line5End,
			wantOrdinal: 2, wantTotal: 2, wantExecuted: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSessFixture(t, config.ProfileMSSQL, 600)
			f.page.Editor.SetText(full)
			if tc.caretStart != tc.caretEnd {
				f.page.Editor.SetCaret(tc.caretStart, tc.caretEnd)
			}
			f.rec.setFailOn("BOOM")
			sess := f.v.sessionFor(f.page, f.driver, f.dsn, f.profile, "gate")
			script := executionSQLScript(f.page)
			if script.Text == "" {
				t.Fatal("前置：编辑器快照是空的")
			}

			_, _, err := f.v.executeQuery(context.Background(), sess, f.driver, f.dsn,
				script, f.profile, "gate", 0, nil)
			var fail *statementFailure
			if !errors.As(err, &fail) {
				t.Fatalf("回传的是 %T，没有定位信息: %v", err, err)
			}
			if fail.ordinal != tc.wantOrdinal || fail.total != tc.wantTotal {
				t.Errorf("断点 = 第 %d/%d 条，want %d/%d",
					fail.ordinal, fail.total, tc.wantOrdinal, tc.wantTotal)
			}
			if fail.executed != tc.wantExecuted {
				t.Errorf("失败前已执行 %d 条，want %d", fail.executed, tc.wantExecuted)
			}
			if fail.line != 5 || fail.column != 21 {
				t.Errorf("断点行列 = %d:%d, want 5:21（BOOM 在第 5 行第 21 列）", fail.line, fail.column)
			}
			want := fmt.Sprintf("查询失败: 第 %d/%d 条「BOOM」（第 5 行第 21 列），前面 %d 条已执行 · 闸门注入的失败: BOOM",
				tc.wantOrdinal, tc.wantTotal, tc.wantExecuted)
			if got := executionFailureText(err); got != want {
				t.Errorf("状态栏那一行 =\n  %q\n期望\n  %q", got, want)
			}
		})
	}
}

// TestStatementPositionSharesOneNumbering 钉两处编号同源：
// 结果集上的「来自语句 N」（attachStatementOrigin）与失败时的「第 N/M 条」用的是同一套
// 1 基语句序号，所以两侧都要**读到那个数**才算比过。
//
// 不同源的症状是"下拉说这份结果来自语句 1，而状态栏说断在第 2 条"读不出是同一批；
// 而一边 0 基一边 1 基这种最可能的改法，只数驱动调用次数是量不出来的。
func TestStatementPositionSharesOneNumbering(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)

	// 先跑一条两句都成功的：第二句在结果集记账里是「语句 2」。
	exec, summary, err := f.v.executeQuery(context.Background(), nil, f.driver, f.dsn,
		sqlScript{Text: "SELECT first_col; SELECT second_col;"}, f.profile, "gate", 0, nil)
	if err != nil {
		t.Fatalf("前置执行失败: %v", err)
	}
	if summary.ResultSets != 2 || len(exec.Results) != 2 {
		t.Fatalf("结果集数 = 摘要 %d / 实际 %d，want 2/2", summary.ResultSets, len(exec.Results))
	}
	if got := exec.Results[1].Statement; got != 2 {
		t.Fatalf("第二句的结果集标成「语句 %d」，want 2（这一句的编号体系与失败序号要同源）", got)
	}
	if got := exec.Results[1].StatementText; got != "SELECT second_col" {
		t.Errorf("来源摘要 = %q, want SELECT second_col", got)
	}

	// 再在同一条驱动上跑同一批语句、把第二句换成会失败的：失败序号也要是 2。
	f.rec.setFailOn("BOOM")
	_, _, err = f.v.executeQuery(context.Background(), nil, f.driver, f.dsn,
		sqlScript{Text: "SELECT first_col; BOOM;"}, f.profile, "gate", 0, nil)
	var fail *statementFailure
	if !errors.As(err, &fail) {
		t.Fatalf("回传的是 %T，没有定位信息", err)
	}
	if fail.ordinal != exec.Results[1].Statement {
		t.Errorf("同一句在两侧编号不同：结果集记「语句 %d」，失败报「第 %d 条」",
			exec.Results[1].Statement, fail.ordinal)
	}
	// 第一句干净返回过，两侧都该认出它是语句 1。
	if got := f.rec.countWith("SELECT first_col"); got != 2 {
		t.Errorf("第一句一共执行了 %d 次，期望 2（两次脚本各一次）", got)
	}
	if fail.executed != 1 {
		t.Errorf("失败前已执行 %d 条，want 1", fail.executed)
	}
}

// TestFailureSaysUncommittedOnlyWhileTxOpen 钉事务模式那一句读数：
// 同一段脚本、同一个断点，开着事务时要说「未提交」，事务提交完之后就不要再说了。
//
// 判据是"这批改动还能不能整批撤掉"——现场决定的是下一步点「回滚」还是重来一遍。
func TestFailureSaysUncommittedOnlyWhileTxOpen(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := sessBegin(t, f)
	f.rec.setFailOn("BOOM")

	err := runFailureScript(t, f, sess, "SELECT 1; BOOM;")
	text := executionFailureText(err)
	if !strings.Contains(text, "前面 1 条已执行（未提交）") {
		t.Errorf("开着事务失败时没说未提交: %q", text)
	}
	if !strings.Contains(text, "第 2/2 条「BOOM」") {
		t.Errorf("开着事务失败时定位信息丢了: %q", text)
	}
	// 口径 4：事务开着时失败不撤会话，否则「回滚」就没有对象了。
	if !sess.txActive() {
		t.Error("失败之后事务标记灭了，那一批改动在界面上变成无从提交也无从回滚")
	}

	if err := sess.endTx(false); err != nil {
		t.Fatalf("回滚失败: %v", err)
	}
	after := executionFailureScriptAgainstClosedTx(t, f)
	if strings.Contains(after, "未提交") {
		t.Errorf("事务已经回滚完还在说未提交: %q", after)
	}
}

// executionFailureScriptAgainstClosedTx 在事务已经收掉的那条会话上再跑一次同样的脚本。
// 单独一个函数是因为会话对象要复用：新建夹具会连会话一起是新的，比不出"同一条页签"。
func executionFailureScriptAgainstClosedTx(t *testing.T, f *sessFixture) string {
	t.Helper()
	f.v.sessionFor(f.page, f.driver, f.dsn, f.profile, "gate")
	sess := f.page.sess
	if sess == nil {
		t.Fatal("前置：回滚之后这条页签没有会话了")
	}
	err := runFailureScript(t, f, sess, "SELECT 1; BOOM;")
	var fail *statementFailure
	if !errors.As(err, &fail) {
		t.Fatalf("回传的是 %T，没有定位信息", err)
	}
	return executionFailureText(err)
}

// ---------------------------------------------------------------------------
// 第四层：连接期失败不许被说成语句期失败（点击链路）
// ---------------------------------------------------------------------------

// TestClickConnectionFailureInventsNoStatementPosition 是这一族唯一走真点击的一条，
// 而它断的是**反面**：黑洞端口上失败发生在拨号那一步，一条语句都没发出去，所以那一行
// 既不能有「第 N/M 条」，也不能有摘要引号与「前面几条已执行」。
//
// 两条连接档位各跑一遍，因为那一次失败根本不在同一条路上：「不保持」走 withScopedConn
// （`db.Conn` 就失败），挂着会话走 withSessionConn（borrow 里拨号/问身份就失败）。
// 只跑前一档的话，"把包装从语句循环挪到会话那一层"这种改法当场绿——实测过，
// 只改 withSessionConn 时这一条要在 600 那一档才红。
//
// 这条为什么只能断反面（写在这里，免得下次再猜一遍）：定位载体只由 executeQuery 的
// 语句循环产出，而这条链路上根本没有服务端错误可取——没有凭据、也不该造一个假 MySQL 服务端。
// 于是"接线"（runQuery 的失败分支改走 executionFailureText）在这条路上**产出的字符串
// 与改之前逐字节相同**，任何输出断言都分不开两种写法。那一段目前只有编译期与实机能证，
// 已记进 §10.3「多语句脚本撞服务端错误」那一组。
func TestClickConnectionFailureInventsNoStatementPosition(t *testing.T) {
	for _, lane := range []struct {
		name string
		idle int
	}{
		{"不保持会话", config.SessionIdleOff},
		{"页签挂着会话", 600},
	} {
		t.Run(lane.name, func(t *testing.T) {
			// 方言选 MySQL 不是随手挑的：这一族要真的等到「停止」把这一页放回来，
			// 而 §6.20.3 量过 mssql/pq 在预登录拨号上不响应 ctx（黑洞上 5 秒都不回）。
			h, page := newPlanHarness(t, config.ProfileMySQL, blackholePort(t), "SELECT 1; SELECT 2;")
			v := h.v
			v.SetSessionIdleSec(lane.idle)
			t.Cleanup(func() { _ = v.Shutdown(context.Background()) })
			h.clickAt(executePoint(t, h))
			if !page.Running {
				t.Fatalf("前置：点「执行」没让这一页跑起来，status=%q", v.status)
			}
			// 前置之二：这一档走的必须是预期的那条路，否则两档测的是同一条，
			// 上面那句注释就成了空头承诺。
			if gotSession := page.sess != nil; gotSession == (lane.idle == config.SessionIdleOff) {
				t.Fatalf("前置：档位 %d 却得到 sess=%v，这一档没走到预期的那条连接路", lane.idle, gotSession)
			}
			h.clickAt(cancelPoint(t, h))
			if !h.settle(func() bool { return !page.Running && page.Duration > 0 }) {
				t.Fatal("点「停止」之后这一页的执行一直没结束")
			}
			if !strings.HasPrefix(v.status, "查询失败: ") {
				t.Errorf("取消后的那一行不再以「查询失败: 」打头: %q", v.status)
			}
			for _, banned := range []string{"第 ", "条「", "前面", "查询失败 [", "（未提交）",
				// 行列那一档的两个记号。「第 」本来已经盖住「第 N 行」，这里再钉一次
				// 是因为改了措辞（"行/列"换成"Line/Col"之类）时前者会漏。
				"行第", "列）", "行）"} {
				if strings.Contains(v.status, banned) {
					t.Errorf("一条连接期失败被报出了语句定位信息（含 %q）: %q", banned, v.status)
				}
			}
			// 驱动原文还在：这一行不能说完了定位就把原因丢了。
			if !strings.Contains(v.status, "cancel") {
				t.Errorf("取消这件事把原因丢了: %q", v.status)
			}
			if page.Status != v.status {
				t.Errorf("页签状态与全局状态不同源: %q / %q", page.Status, v.status)
			}
		})
	}
}

// TestStatementFailureKeepsLegacyCallersHappy 钉两件"没人会因为改坏了而报错"的事：
// %v 与 Error() 读出来的仍是驱动原文（日志那几处照旧），以及 errors.Is 那条链没被截断。
func TestStatementFailureKeepsLegacyCallersHappy(t *testing.T) {
	inner := fmt.Errorf("第 %d 条失败", 7)
	fail := &statementFailure{ordinal: 7, total: 9, executed: 6, preview: "SELECT 7", err: inner}
	if got := fmt.Sprintf("%v", fail); got != "第 7 条失败" {
		t.Errorf("%%v 的读法变了: %q", got)
	}
	if got := fail.Error(); got != inner.Error() {
		t.Errorf("Error() 不再等于原错: %q vs %q", got, inner.Error())
	}
	// errors.Is 走的是 Unwrap 链，不是 Error() 文本：这条是上一条的形状保证。
	sentinel := errors.New("sentinel")
	chained := &statementFailure{err: fmt.Errorf("wrap: %w", sentinel)}
	if !errors.Is(chained, sentinel) {
		t.Error("穿过包装找不到原错")
	}
}
