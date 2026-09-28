package sql_query

// 本文件是 §6.20.13（MySQL 值转义洞）的闸门族。
//
// 三条判据方向各不相同，一条都不能省：
//   - 反算器 readMySQLLiteral：期望表和替换规则若共享同一个「我以为 MySQL 怎么读」的错起点，
//     两边一起错就是全绿。反算是唯一能把断言拉回客观的读法。
//   - 生产代码里的第二个读者 splitSQLStatementsDialect：它按字符串边界切语句，
//     边界一错的症状不是"值不对"而是"少执行／多执行一条"。
//   - 旧写法（只翻引号的 escapeSQLString）当正对照：不然"新写法其实没变"也能全绿。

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

	"db_ops_studio/internal/config"
)

// ---------------------------------------------------------------------------
// 反算器：按 MySQL **读**字面量的规矩把 '…' 读回值
// ---------------------------------------------------------------------------

// readMySQLLiteral 的读法抄 go-sql-driver/mysql@v1.8.1 的 escapeBytesBackslash
// （utils.go:646-686 实际会发出去的那七个：\0 \n \r \Z \' \" \\），其余按手册补齐
// （\b \t \e，以及「\% \_ 保留反斜杠、其余序列丢掉反斜杠」两档——那两档驱动不发、
// 只有手册发，所以是 §10.3 ⑯ 第①项要真机确认的部分）。
//
// 返回 ok=false 表示这个字面量在服务器眼里不闭合：默认档里收尾引号被前面的反斜杠吃掉了。
// 这正是本批修的那个洞的形状——症状不是报错，是后半段整条落进字符串里。
func readMySQLLiteral(lit string, noBackslash bool) (string, bool) {
	if len(lit) < 2 || lit[0] != '\'' || lit[len(lit)-1] != '\'' {
		return "", false
	}
	body := lit[1 : len(lit)-1]
	var out strings.Builder
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case c == '\'':
			if i+1 < len(body) && body[i+1] == '\'' {
				out.WriteByte('\'')
				i++
				continue
			}
			return "", false // 收尾引号已被剥掉，正文里落单的引号说明提前闭合了
		case c == '\\':
			if noBackslash {
				out.WriteByte(c)
				continue
			}
			if i+1 >= len(body) {
				return "", false // 这一枚反斜杠吃掉的正是收尾引号
			}
			i++
			switch body[i] {
			case '0':
				out.WriteByte(0)
			case 'n':
				out.WriteByte('\n')
			case 'r':
				out.WriteByte('\r')
			case 'Z':
				out.WriteByte(0x1a)
			case 'b':
				out.WriteByte('\b')
			case 't':
				out.WriteByte('\t')
			case 'e':
				out.WriteByte(0x1b)
			case '\'', '"', '\\':
				out.WriteByte(body[i])
			case '%', '_':
				out.WriteByte('\\')
				out.WriteByte(body[i])
			default:
				out.WriteByte(body[i])
			}
		default:
			out.WriteByte(c)
		}
	}
	return out.String(), true
}

// oldEscaperSurvives 判「只翻引号」的旧写法能不能被默认档的 MySQL 原样读回：
// 只有当值里每一枚反斜杠后面都跟着 % 或 _（手册里那两档保留反斜杠）时才成立。
// 这一条判据本身就是缺陷的范围——它把"哪些值会静默写坏"说成了一句可核对的话。
func oldEscaperSurvives(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] != '\\' {
			continue
		}
		if i+1 >= len(value) || (value[i+1] != '%' && value[i+1] != '_') {
			return false
		}
		i++
	}
	return true
}

// mysqlLiteralCases 是「界面上填什么值」的一档表，覆盖 §6.20.13 闸门计划点名的七类形状。
var mysqlLiteralCases = []struct {
	name  string
	value string
}{
	{"无特殊字符", "plain text"},
	{"单引号", "it's a test"},
	{"结尾单个反斜杠", `abc\`},
	{"中间反斜杠", `C:\new_york`},
	{"未知转义序列", `a\xb`},
	{"反斜杠成对", `a\\b`},
	{"原文里已有的真控制字符", "line1\nline2\ttabbed\x00nul\x1a"},
	{"LIKE 通配前带反斜杠", `100\% \_x`},
	{"中文与反斜杠混排", `门诊\复诊 中文`},
	{"双引号", `say "hi"`},
	{"反斜杠紧跟单引号", `x\'y`},
	{"只有反斜杠", `\`},
}

// TestMySQLLiteralRoundTripsOnBothModes 断「填进去的串」和「服务器读到的串」是同一个，
// 两档各跑一遍。这是修完之后唯一要紧的正面结论。
func TestMySQLLiteralRoundTripsOnBothModes(t *testing.T) {
	for _, noBackslash := range []bool{false, true} {
		mode := "默认档"
		if noBackslash {
			mode = "NO_BACKSLASH_ESCAPES"
		}
		t.Run(mode, func(t *testing.T) {
			for _, tc := range mysqlLiteralCases {
				t.Run(tc.name, func(t *testing.T) {
					lit := "'" + escapeMySQLLiteral(tc.value, noBackslash) + "'"
					got, ok := readMySQLLiteral(lit, noBackslash)
					if !ok {
						t.Fatalf("字面量 %s 读成不闭合，值本应是 %q", lit, tc.value)
					}
					if got != tc.value {
						t.Fatalf("%s 读回 %q, want %q", lit, got, tc.value)
					}
				})
			}
		})
	}
}

// TestLegacyQuoteOnlyEscaperBreaksOnBackslash 拿旧写法当正对照，并把缺陷的范围钉在闸门里：
// 含反斜杠的值一律读不回原值，不含的（以及只有 \% \_ 的）一律读得回。
// 两个方向都要断——只断"旧的会坏"，反算器整个读不动也能全绿。
func TestLegacyQuoteOnlyEscaperBreaksOnBackslash(t *testing.T) {
	for _, tc := range mysqlLiteralCases {
		t.Run(tc.name, func(t *testing.T) {
			lit := "'" + escapeSQLString(tc.value) + "'"
			got, ok := readMySQLLiteral(lit, false)
			if oldEscaperSurvives(tc.value) {
				if !ok || got != tc.value {
					t.Fatalf("旧写法本该读得回 %q（字面量 %s），实际 got=%q ok=%v", tc.value, lit, got, ok)
				}
				return
			}
			if ok && got == tc.value {
				t.Fatalf("缺陷没被钉住：旧写法 %s 竟读回了原值 %q", lit, got)
			}
			t.Logf("旧写法 %s 读成 got=%q ok=%v（值本应是 %q）", lit, got, ok, tc.value)
		})
	}
}

// TestReadMySQLLiteralPinsServerSideReadings 单独钉反算器本身：反算器和 escaper 出自同一个人
// （也就是同一个误解）之手，只用回环断言的话两边一起错就看不出来。下面给的是手写的字面量
// 与"服务器应当读到什么"，逐格对得上手册与驱动那份转义表。
func TestReadMySQLLiteralPinsServerSideReadings(t *testing.T) {
	// unterminated 记的是"这个字面量在服务器眼里根本不闭合"那一档，其余格子都要读得回来。
	tests := []struct {
		lit          string
		noBackslash  bool
		want         string
		unterminated bool
		why          string
	}{
		{lit: `'a\\b'`, want: `a\b`, why: `驱动发 \\，读回一个反斜杠（§10.3 ⑯ 第①项的真机口径）`},
		{lit: `'a\xb'`, want: `axb`, why: "手册：其余序列 the backslash is ignored"},
		{lit: `'a\%'`, want: `a\%`, why: `手册：\% 与 \_ 保留反斜杠（给 LIKE 留的）`},
		{lit: `'abc\'`, unterminated: true, why: "收尾引号被反斜杠吃掉 ⇒ 字面量不闭合，就是缺陷第三档"},
		{lit: `'C:\new'`, want: "C:\new", why: "不翻反斜杠时 \\n 真的变成换行"},
		{lit: `'C:\new'`, noBackslash: true, want: `C:\new`, why: "NO_BACKSLASH_ESCAPES 档里反斜杠只是普通字符"},
		{lit: `'it''s'`, noBackslash: true, want: "it's", why: "翻倍引号这一档两档同形，改强就是把对的写成错的"},
		{lit: `'a\0b'`, want: "a\x00b", why: `驱动发的 \0`},
		{lit: `'a\Zb'`, want: "a\x1ab", why: `驱动发的 \Z 读成 0x1a`},
		{lit: `'a\"b'`, want: `a"b`, why: `驱动发的 \"`},
		{lit: `'x''y'`, want: `x'y`, why: "翻倍引号"},
		{lit: `'x' y'`, unterminated: true, why: "正文里落单的引号 ⇒ 提前闭合，形状不对"},
	}
	for _, tc := range tests {
		name := tc.lit
		if tc.noBackslash {
			name += " @NO_BACKSLASH_ESCAPES"
		}
		t.Run(name, func(t *testing.T) {
			got, ok := readMySQLLiteral(tc.lit, tc.noBackslash)
			if ok == tc.unterminated {
				t.Fatalf("%s ok = %v, want %v（%s）", tc.lit, ok, !tc.unterminated, tc.why)
			}
			if tc.unterminated {
				return
			}
			if got != tc.want {
				t.Fatalf("%s 读成 %q, want %q（%s）", tc.lit, got, tc.want, tc.why)
			}
		})
	}
}

// TestMysqlNoBackslashFromModeReadsTheModeString 单独钉"档位判据"这颗纯函数。
// 它和调用点那道闸门（TestRunProcedureMySQLEscapesPerOwnSessionMode）必须分开：
// 只留后者，"判据取反"和"根本不读会话"这两处坏法红的是同一批子用例，
// 下一批想删掉哪一半都看不出区别。
func TestMysqlNoBackslashFromModeReadsTheModeString(t *testing.T) {
	tests := []struct {
		mode string
		want bool
	}{
		{"", false},
		{"STRICT_TRANS_TABLES,NO_ZERO_DATE", false},
		{"ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION", false},
		{"NO_BACKSLASH_ESCAPES", true},
		{"ANSI_QUOTES,NO_BACKSLASH_ESCAPES,STRICT_TRANS_TABLES", true},
		{"no_backslash_escapes", true},
		{"No_Backslash_Escapes", true},
		// 名字差一截的其它模式不许被认成这一档：认错了就是拿默认档的转义发给另一台服务器。
		{"NO_BACKSLASH", false},
		{"NO_ZERO_DATE", false},
	}
	for _, tc := range tests {
		got := mysqlNoBackslashFromMode(tc.mode)
		if got != tc.want {
			t.Errorf("mysqlNoBackslashFromMode(%q) = %v, want %v", tc.mode, got, tc.want)
		}
	}
}

// ---------------------------------------------------------------------------
// 第二个读者：本包生产代码里的切分器
// ---------------------------------------------------------------------------

// mysqlProbeScript 拼一条与 mysqlScript 同形的三语句脚本，字面量用给定的那一档转义。
// 真执行发的是三条独立语句、不经切分器，但「送进页签」那一份要过它 ⇒ 转义档与切分档
// 不一致时，症状从"值不对"升级成"少执行一条"。§6.20.13 口径 2 的全部理由就在这一条上。
func mysqlProbeScript(body string) string {
	return "SET @x = '" + body + "';\nCALL `sales`.`p_orders`(@x);\nSELECT @x AS `p_tag`;"
}

func TestMySQLSplitterAgreesWithDefaultModeEscaping(t *testing.T) {
	value := `abc\`

	stats := splitSQLStatementsDialect(mysqlProbeScript(escapeMySQLLiteral(value, false)), sqlDialectMySQL)
	if len(stats) != 3 {
		t.Fatalf("默认档转义的脚本被切成 %d 条，want 3：%q", len(stats), stats)
	}
	if !strings.HasPrefix(stats[0], "SET @x = '") {
		t.Fatalf("第一条不是那条 SET：%q", stats[0])
	}
	// 切分器切出来的那一段字面量，按默认档读回来必须正是用户填的值：
	// 这一条把"escaper 对"和"切分器认为它对"这两件事接上，两边不再各说各话。
	literal := strings.TrimSuffix(strings.TrimPrefix(stats[0], "SET @x = "), ";")
	if got, ok := readMySQLLiteral(literal, false); !ok || got != value {
		t.Fatalf("第一条里的字面量 %s 读成 %q ok=%v, want %q", literal, got, ok, value)
	}

	// 把文本路径也改成分档（在 NO_BACKSLASH_ESCAPES 的服务器上就是这一份）⇒ 切分器按
	// 默认档把收尾引号当内容吃掉，三条塌成一条。这一条是"文本路径不许跟着分档"的证据。
	broken := splitSQLStatementsDialect(mysqlProbeScript(escapeMySQLLiteral(value, true)), sqlDialectMySQL)
	if len(broken) == 3 {
		t.Fatalf("分档那份字面量居然还切成 3 条，正对照失效：%q", broken)
	}
	t.Logf("分档那份切成 %d 条（默认档的切分器读不到收尾引号）：%q", len(broken), broken)
}

// TestMySQLProcedureScriptStaysOnDefaultMode 钉文本路径：预览／复制／送进页签共用的一份
// 结构上就没有档位这一格（execProcedureCall 不带模式），所以它永远按默认档。
// 断"逐字等于默认档的脚本"而不是断"它没去读会话"——后者没有可观测面。
func TestMySQLProcedureScriptStaysOnDefaultMode(t *testing.T) {
	call := execProcedureCall{
		Profile: &config.ConnectionProfile{Type: config.ProfileMySQL},
		Object:  "`sales`.`p_orders`",
		Params: []*execProcParam{
			{Name: "p_id", Type: "int", BaseType: "int", Direction: procParamIn, Value: "7"},
			{Name: "p_cnt", Type: "int", BaseType: "int", Direction: procParamOut},
			{Name: "p_tag", Type: "varchar(20)", BaseType: "varchar", CharLen: 20, Direction: procParamInOut, Value: `C:\new`},
		},
	}
	script, err := call.script()
	if err != nil {
		t.Fatal(err)
	}
	want := "SET @P_SP_OUT_3 = 'C:\\\\new';\n" +
		"CALL `sales`.`p_orders`(7, @P_SP_OUT_2, @P_SP_OUT_3);\n" +
		"SELECT @P_SP_OUT_2 AS `p_cnt`, @P_SP_OUT_3 AS `p_tag`;"
	if script != want {
		t.Fatalf("script =\n%q\nwant\n%q", script, want)
	}
	if parts := splitSQLStatementsDialect(script, sqlDialectMySQL); len(parts) != 3 {
		t.Fatalf("脚本自己过切分器切成 %d 条，want 3：%q", len(parts), parts)
	}
}

// TestMySQLProcedureScriptPreservesEveryBackslashShape 把上面那条的逐字比对换成"整族值都要读得回来"：
// 弹窗「在查询页签中打开」那一份要过切分器，所以这里走的是完整链路——填值 → 生成脚本 →
// 本包切分器切开 → 按默认档读回。中间任何一环按另一套假设解读字符串边界，红的是"值读不回来"，
// 与真机上看到的症状同形，而不是某一次字符串比对。
func TestMySQLProcedureScriptPreservesEveryBackslashShape(t *testing.T) {
	for _, tc := range mysqlLiteralCases {
		if strings.TrimSpace(tc.value) == "" {
			continue // 空值按 NULL 走，压根不生成字面量
		}
		t.Run(tc.name, func(t *testing.T) {
			call := execProcedureCall{
				Profile: &config.ConnectionProfile{Type: config.ProfileMySQL},
				Object:  "`sales`.`p_orders`",
				Params: []*execProcParam{
					{Name: "p_tag", Type: "varchar(200)", BaseType: "varchar", CharLen: 200,
						Direction: procParamInOut, Value: tc.value},
				},
			}
			script, err := call.script()
			if err != nil {
				t.Fatal(err)
			}
			parts := splitSQLStatementsDialect(script, sqlDialectMySQL)
			// IN OUT 那一档要三条：SET 初值、CALL、回读。条数一少就是切分器把收尾引号吃掉了。
			if len(parts) != 3 {
				t.Fatalf("脚本被切成 %d 条，want 3（SET／CALL／回读）：%q", len(parts), parts)
			}
			literal := strings.TrimSuffix(strings.TrimPrefix(parts[0], "SET @P_SP_OUT_1 = "), ";")
			got, ok := readMySQLLiteral(literal, false)
			if !ok {
				t.Fatalf("字面量 %s 在默认档里不闭合，值本应是 %q", literal, tc.value)
			}
			if got != tc.value {
				t.Fatalf("%s 读回 %q, want %q", literal, got, tc.value)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 调用点：runProcedureMySQL 真的去读自己那条会话的档位
// ---------------------------------------------------------------------------

type mylRecorder struct {
	mu      sync.Mutex
	calls   []string
	mode    string
	modeErr error
}

func (r *mylRecorder) record(op, query string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, op+":"+query)
}

func (r *mylRecorder) sequence() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

type mylDriver struct{ rec *mylRecorder }

func (d *mylDriver) Open(string) (driver.Conn, error) { return &mylConn{rec: d.rec}, nil }

type mylConn struct{ rec *mylRecorder }

// Prepare／Begin 故意报错：档位必须由交出去的那条连接读出来，而不是 database/sql 另开一条
// 它自己的连接——那正是"按会话分档"这句话的空转形状。
func (c *mylConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("闸门驱动不支持 Prepare")
}

func (c *mylConn) Close() error { return nil }

func (c *mylConn) Begin() (driver.Tx, error) {
	return nil, errors.New("闸门驱动不支持事务")
}

func (c *mylConn) ExecContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	_ = ctx
	c.rec.record("E", query)
	return driver.RowsAffected(0), nil
}

func (c *mylConn) QueryContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	_ = ctx
	c.rec.record("Q", query)
	if query == "SELECT @@sql_mode" {
		if c.rec.modeErr != nil {
			return nil, c.rec.modeErr
		}
		return &mylRows{cols: []string{"@@sql_mode"}, vals: []driver.Value{c.rec.mode}}, nil
	}
	return &mylRows{cols: []string{"Echo"}, vals: []driver.Value{query}}, nil
}

type mylRows struct {
	cols []string
	vals []driver.Value
	done bool
}

func (r *mylRows) Columns() []string { return r.cols }

func (r *mylRows) Close() error { return nil }

func (r *mylRows) Next(dest []driver.Value) error {
	if r.done || len(dest) == 0 {
		return io.EOF
	}
	r.done = true
	copy(dest, r.vals)
	return nil
}

func (r *mylRows) ColumnTypeDatabaseTypeName(int) string { return "VARCHAR" }

type mylFixture struct {
	conn *sql.Conn
	rec  *mylRecorder
}

// newMySQLLiteralFixture 拿一条**独占**的连接：档位是会话级的，共用连接池的话
// "读到的是执行它那条会话的档位"这句话就测不出来。
func newMySQLLiteralFixture(t *testing.T, mode string, modeErr error) *mylFixture {
	t.Helper()
	rec := &mylRecorder{mode: mode, modeErr: modeErr}
	name := fmt.Sprintf("sql-query-mysql-literal-%d", scriptedDriverID.Add(1))
	sql.Register(name, &mylDriver{rec: rec})
	db, err := sql.Open(name, "dsn")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &mylFixture{conn: conn, rec: rec}
}

// mylProcedureCall 是一条 IN／OUT／INOUT 各占一档的 MySQL 调用，文本形参的值里带反斜杠：
// 只有那一档会走到转义，另外两档用来证明分档没把回读通道碰坏。
func mylProcedureCall() execProcedureCall {
	return execProcedureCall{
		Profile: &config.ConnectionProfile{Type: config.ProfileMySQL},
		Object:  "`sales`.`p_orders`",
		Params: []*execProcParam{
			{Name: "p_id", Type: "int", BaseType: "int", Direction: procParamIn, Value: "7"},
			{Name: "p_cnt", Type: "int", BaseType: "int", Direction: procParamOut},
			{Name: "p_tag", Type: "varchar(20)", BaseType: "varchar", CharLen: 20, Direction: procParamInOut, Value: `C:\new`},
		},
	}
}

// runAndFetchSet 走真执行那一条链路，返回发出去的 SET（INOUT 的初值就写在那一句里）与完整序列。
func (f *mylFixture) runAndFetchSet(t *testing.T) (string, []string) {
	t.Helper()
	if _, err := runProcedureMySQL(context.Background(), f.conn, mylProcedureCall(), 100); err != nil {
		t.Fatalf("runProcedureMySQL: %v", err)
	}
	seq := f.rec.sequence()
	for _, line := range seq {
		if strings.HasPrefix(line, "E:SET ") {
			return line, seq
		}
	}
	t.Fatalf("没发出 SET 语句，实际序列：%q", seq)
	return "", seq
}

func TestRunProcedureMySQLEscapesPerOwnSessionMode(t *testing.T) {
	tests := []struct {
		name string
		mode string
		want string
	}{
		{
			name: "默认档翻倍反斜杠",
			mode: "ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE",
			want: "E:SET @P_SP_OUT_3 = 'C:\\\\new'",
		},
		{
			name: "特殊档不翻倍",
			mode: "NO_BACKSLASH_ESCAPES,STRICT_TRANS_TABLES",
			want: "E:SET @P_SP_OUT_3 = 'C:\\new'",
		},
		{
			name: "档位大小写混着写也认",
			mode: "no_backslash_escapes",
			want: "E:SET @P_SP_OUT_3 = 'C:\\new'",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newMySQLLiteralFixture(t, tc.mode, nil)
			got, seq := f.runAndFetchSet(t)
			if got != tc.want {
				t.Fatalf("SET =\n%s\nwant\n%s", got, tc.want)
			}
			// 档位读在写之前，且只读一次：读晚了就是拿上一条语句之后的模式转义下一条，
			// 读多次则是每次执行都多一个往返。
			if !strings.HasPrefix(seq[0], "Q:SELECT @@sql_mode") {
				t.Fatalf("第一条发出去的不是 SELECT @@sql_mode，实际序列：%q", seq)
			}
			if n := countModeReads(seq); n != 1 {
				t.Fatalf("@@sql_mode 读了 %d 次，want 1：%q", n, seq)
			}
		})
	}
}

func countModeReads(seq []string) int {
	var n int
	for _, line := range seq {
		if line == "Q:SELECT @@sql_mode" {
			n++
		}
	}
	return n
}

// TestRunProcedureMySQLFallsBackToDefaultModeWhenProbeFails 探测失败不许把一次能跑的执行拖红：
// MySQL 默认 sql_mode 本来就不含 NO_BACKSLASH_ESCAPES，按默认档发出去是对的。
func TestRunProcedureMySQLFallsBackToDefaultModeWhenProbeFails(t *testing.T) {
	closeLoggersForTest(t)
	f := newMySQLLiteralFixture(t, "", errors.New("拿不到 sql_mode"))
	got, seq := f.runAndFetchSet(t)
	if want := "E:SET @P_SP_OUT_3 = 'C:\\\\new'"; got != want {
		t.Fatalf("SET =\n%s\nwant\n%s", got, want)
	}
	var called bool
	for _, line := range seq {
		if strings.HasPrefix(line, "Q:CALL ") {
			called = true
		}
	}
	// 探测失败之后 CALL 照旧发出去，而不是半路返回。
	if !called {
		t.Fatalf("档位读不到就不执行了：%q", seq)
	}
}

// TestRunProcedureMySQLStillReadsOutParams 保证这批没把回读通道碰坏：两个出参都要出现在
// 回读那条 SELECT 的列里、且只发一条，回读表仍是「参数 / 值」两列那个形状。
func TestRunProcedureMySQLStillReadsOutParams(t *testing.T) {
	f := newMySQLLiteralFixture(t, "STRICT_TRANS_TABLES", nil)
	outcome, err := runProcedureMySQL(context.Background(), f.conn, mylProcedureCall(), 100)
	if err != nil {
		t.Fatal(err)
	}
	var readbacks []string
	for _, line := range f.rec.sequence() {
		if strings.HasPrefix(line, "Q:SELECT @P_SP_OUT_") {
			readbacks = append(readbacks, line)
		}
	}
	if len(readbacks) != 1 {
		t.Fatalf("回读发了 %d 条，want 1：%q", len(readbacks), readbacks)
	}
	if !strings.Contains(readbacks[0], "AS `p_cnt`") || !strings.Contains(readbacks[0], "AS `p_tag`") {
		t.Fatalf("回读没带上两个出参：%q", readbacks[0])
	}
	if got := fmt.Sprint(columnNames(outcome.Out)); got != "[参数 值]" {
		t.Fatalf("回读表列 = %s, want [参数 值]", got)
	}
}
