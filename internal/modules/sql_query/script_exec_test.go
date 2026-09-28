package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"db_ops_studio/internal/config"
)

var batchDriverID atomic.Uint64

func TestExecutionSQLTextPrefersSelection(t *testing.T) {
	v := newTestView()
	page := v.currentPage()
	page.Editor.SetText("SELECT 1;\nSELECT 2;")
	page.Editor.SetCaret(10, 19)

	if got := executionSQLText(page); got != "SELECT 2;" {
		t.Fatalf("execution text = %q, want SELECT 2;", got)
	}
}

// TestExecutionSQLScriptPutsSelectionOnEditorRuler 钉「报出的行号＝用户正看着的行号」。
//
// 选区执行时送出去的只是全文中间裁下来的一截，所以行列必须按**全文**数（Source 当标尺）、
// 再加上起点（Base）。把 Source 整格丢掉是最顺手的一种改歪：Text 自己从 0 数起，
// 屏幕上第 5 行会报成第 1 行——比不报更糟，因为它是错的而不是缺的，而这一条正是那一次的证据。
//
// 每格的行列都是按下面那段字面一行行数出来的；编辑器给的又是 rune 下标，
// 而偏移量是字节的（第 5 行里有个中文「中」），两套单位就靠这一条对齐。
func TestExecutionSQLScriptPutsSelectionOnEditorRuler(t *testing.T) {
	// 行号栏数出来：1 空、2 空、3 注释、4 SELECT a、5 带缩进的中文那句、6 SELECT 4。
	const full = "\n\n--注释\nSELECT a;\n  SELECT 中;\nSELECT 4;"
	cases := []struct {
		name       string
		caretStart int
		caretEnd   int
		wantText   string
		wantBase   int
		wantLine   int
		wantColumn int
	}{
		{
			// rune 17..28 = 第 5 行整行，含打头两个空格；Text 裁掉空白，Base 仍指向 'S'。
			name: "选中缩进的一行", caretStart: 17, caretEnd: 28,
			wantText: "SELECT 中;", wantBase: 23, wantLine: 5, wantColumn: 3,
		},
		{
			name: "选中最后一行", caretStart: 29, caretEnd: 38,
			wantText: "SELECT 4;", wantBase: 35, wantLine: 6, wantColumn: 1,
		},
		{
			// 没有选区 ⇒ 跑全文，起点是打头那两个 '\n'：第一句在**第 3 行**，不是第 1 行。
			name: "无选区跑全文", caretStart: 0, caretEnd: 0,
			wantText: "--注释\nSELECT a;\n  SELECT 中;\nSELECT 4;",
			wantBase: 2, wantLine: 3, wantColumn: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := newTestView()
			page := v.currentPage()
			page.Editor.SetText(full)
			page.Editor.SetCaret(tc.caretStart, tc.caretEnd)

			script := executionSQLScript(page)
			if script.Text != tc.wantText {
				t.Fatalf("Text = %q, want %q", script.Text, tc.wantText)
			}
			if script.Source != full {
				t.Errorf("Source 不是编辑器全文，行列的标尺换人了")
			}
			if script.Base != tc.wantBase {
				t.Errorf("Base = %d, want %d（rune 下标没有换成字节？）", script.Base, tc.wantBase)
			}
			if _, end := page.Editor.Selection(); end > 0 {
				// 前置：夹具确实给了选区，否则这一格测的是全文档那条分支。
				if script.Source == "" {
					t.Fatal("前置：编辑器没交出选区")
				}
			}
			if line, column := script.lineCol(0); line != tc.wantLine || column != tc.wantColumn {
				t.Errorf("第一句的行列 = %d:%d, want %d:%d", line, column, tc.wantLine, tc.wantColumn)
			}
		})
	}
}

// TestLineColumnAtCountsLinesTheWayTheGutterDoes 钉换算本身，三件事各一件：
// 只认 LF、CRLF 不受影响、列按 rune 数。
//
// 「只认 LF」是**跟行号栏比对**出来的，不是想当然：gvcode 的行模型
// （third_party/gvcode/buffer/line.go 的 lineBreak）与本仓行号栏（view.go:5223、
// view.go:5299 的 strings.Count(content, "\n")+1）都只数 '\n'。把孤立 CR 也算一行，
// 从记事本粘进来的脚本就会行行错位。
func TestLineColumnAtCountsLinesTheWayTheGutterDoes(t *testing.T) {
	cases := []struct {
		name              string
		text              string
		offset            int
		wantLine, wantCol int
	}{
		{"行首", "SELECT 1;\nSELECT 2;", 10, 2, 1},
		{"首行中间", "SELECT 1;\nSELECT 2;", 7, 1, 8},
		{"整个文档第 0 字节", "SELECT 1;", 0, 1, 1},
		// 从 Windows 记事本粘出来的脚本常留单个 CR：行号栏不认，这里也不能认。
		{"孤立 CR 不算换行", "SELECT 1\rSELECT 2", 11, 1, 12},
		// CRLF 每个里正好含一个 LF，所以照常换行，而列不会把那个 '\r' 算进去。
		{"CRLF 算一行", "SELECT 1;\r\nSELECT 2;", 11, 2, 1},
		// 中文列：按字节数会报成第 19 列，按 rune 数是第 15 列。
		{"列按 rune 数", "SELECT '中文' ; SELECT 3;", 18, 1, 15},
		{"越界向后夹取", "a\nb", 99, 2, 2},
		{"越界向前夹取", "a\nb", -5, 1, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line, col := lineColumnAt(tc.text, tc.offset)
			if line != tc.wantLine || col != tc.wantCol {
				t.Errorf("lineColumnAt(%q, %d) = %d:%d, want %d:%d",
					tc.text, tc.offset, line, col, tc.wantLine, tc.wantCol)
			}
		})
	}
}

func TestSplitSQLStatementsKeepsEmbeddedSemicolons(t *testing.T) {
	got := splitSQLStatements("SELECT 1; /* comment; still comment */ UPDATE t SET note = 'a; b';\nSELECT [dbo].[Order;Detail];", false)
	want := []string{
		"SELECT 1",
		"/* comment; still comment */ UPDATE t SET note = 'a; b'",
		"SELECT [dbo].[Order;Detail]",
	}
	if len(got) != len(want) {
		t.Fatalf("statement count = %d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("statement %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// PostgreSQL 的过程体写在 $$…$$ / $tag$…$tag$ 里，体末的分号是过程体自己的。
// 少这一档不会报错，而是把 CREATE FUNCTION 从中间劈成两条都执行不了的语句——
// 用户看到的是「语法错误」，脚本本身却是好的。
func TestSplitSQLStatementsKeepsDollarQuotedBodies(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "匿名美元引用",
			text: "CREATE FUNCTION add_contact() RETURNS trigger AS $$ BEGIN UPDATE t SET n = n + 1; RETURN NEW; END; $$ LANGUAGE plpgsql;SELECT 2;",
			want: []string{
				"CREATE FUNCTION add_contact() RETURNS trigger AS $$ BEGIN UPDATE t SET n = n + 1; RETURN NEW; END; $$ LANGUAGE plpgsql",
				"SELECT 2",
			},
		},
		{
			name: "带标签的美元引用",
			text: "CREATE PROCEDURE p() AS $body$ SELECT ';'; $body$;SELECT 2;",
			want: []string{"CREATE PROCEDURE p() AS $body$ SELECT ';'; $body$", "SELECT 2"},
		},
		{
			name: "标签内的另一种引用不闭合外层",
			text: "SELECT $outer$ a $$ b; c $outer$ FROM t;SELECT 2;",
			want: []string{"SELECT $outer$ a $$ b; c $outer$ FROM t", "SELECT 2"},
		},
		{
			name: "占位符不是开串",
			text: "SELECT $1, $2 FROM t WHERE a = $1;SELECT 2;",
			want: []string{"SELECT $1, $2 FROM t WHERE a = $1", "SELECT 2"},
		},
		{
			name: "未闭合时保留整段尾巴",
			text: "SELECT 1;CREATE FUNCTION f() AS $$ BEGIN SELECT 1;",
			want: []string{"SELECT 1", "CREATE FUNCTION f() AS $$ BEGIN SELECT 1;"},
		},
	}
	for _, tc := range cases {
		got := splitSQLStatements(tc.text, false)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: 条数 = %d, want %d (%q)", tc.name, len(got), len(tc.want), got)
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("%s: 第 %d 条 = %q, want %q", tc.name, i, got[i], tc.want[i])
			}
		}
	}
}

// 反引号是 MySQL 的引用标识符。库里真有 `订单;明细` 这样的表名，
// 少了这一档就是把一条 SELECT 劈成两条。
func TestSplitSQLStatementsKeepsBacktickIdentifiers(t *testing.T) {
	got := splitSQLStatements("SELECT `a;b`, `c``d` FROM `订单;明细`;SELECT 2;", false)
	want := []string{"SELECT `a;b`, `c``d` FROM `订单;明细`", "SELECT 2"}
	if len(got) != len(want) {
		t.Fatalf("条数 = %d, want %d (%q)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 条 = %q, want %q", i, got[i], want[i])
		}
	}
}

// TestSplitSQLStatementsMySQLComments 守的是「注释被当成语句执行」这条路：
// # 只在 MySQL 里是行注释，不认它的话 `# 先别删; TRUNCATE TABLE T;` 里的分号会断句，
// 被注释掉的那条 DDL 会真的发往服务器。反斜杠同理——MySQL 里 'a\';' 的引号属于字符串。
// 负对照在同一格里：非 MySQL 档必须反过来，把 # 当普通字符、把反斜杠当字面量，
// 否则 MSSQL 的 #temp 和 PG 的 'a\' 会被粘成一条语句。
func TestSplitSQLStatementsMySQLComments(t *testing.T) {
	mysqlCases := []struct {
		name, text string
		want       []string
	}{
		{
			name: "井号注释里的分号不断句",
			text: "# 先别删; TRUNCATE TABLE HIS_TMP;\nSELECT 1;",
			want: []string{"# 先别删; TRUNCATE TABLE HIS_TMP;\nSELECT 1"},
		},
		{
			name: "反斜杠转义的引号不结束字符串",
			text: `SELECT 'a\'; DROP TABLE T; --', 2;`,
			want: []string{`SELECT 'a\'; DROP TABLE T; --', 2`},
		},
	}
	for _, tc := range mysqlCases {
		got := splitSQLStatements(tc.text, true)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: 条数 = %d, want %d (%q)", tc.name, len(got), len(tc.want), got)
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("%s: 第 %d 条 = %q, want %q", tc.name, i, got[i], tc.want[i])
			}
		}
	}

	// 非 MySQL 档：# 是 T-SQL 临时表名的一部分，反斜杠在 PG 里是字面量。
	// 这两条要是也被 MySQL 的行为覆盖，说明方言闸门没生效。
	got := splitSQLStatements("SELECT * FROM #tmp;SELECT 2;", false)
	if len(got) != 2 || got[0] != "SELECT * FROM #tmp" {
		t.Fatalf("MSSQL 的 #temp 被当成行注释了: %q", got)
	}
	got = splitSQLStatements(`SELECT 'a\'; SELECT 2;`, false)
	if len(got) != 2 || got[0] != `SELECT 'a\'` {
		t.Fatalf("PG/MSSQL 的反斜杠被当成转义符粘串了: %q", got)
	}
}

func TestSplitSQLStatementsHandlesDialectBatchTerminators(t *testing.T) {
	t.Run("mssql GO and repeat count", func(t *testing.T) {
		text := "SELECT 1\nGO\nSELECT 2\nGO 2 -- repeat\n"
		got := splitSQLStatementsForProfile(text, config.ProfileMSSQL)
		want := []string{"SELECT 1", "SELECT 2", "SELECT 2"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("GO batches = %#v, want %#v", got, want)
		}
	})

	t.Run("oracle slash terminates plsql block", func(t *testing.T) {
		text := "BEGIN\n  NULL;\nEND;\n/\nSELECT 1;"
		got := splitSQLStatementsForProfile(text, config.ProfileOracle)
		want := []string{"BEGIN\n  NULL;\nEND;", "SELECT 1"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Oracle batches = %#v, want %#v", got, want)
		}
	})

	t.Run("mysql delimiter directive", func(t *testing.T) {
		text := "DELIMITER $$\n" +
			"CREATE PROCEDURE p() BEGIN SELECT 1; SELECT 2; END$$\n" +
			"DELIMITER ;\nSELECT 3;"
		got := splitSQLStatementsForProfile(text, config.ProfileMySQL)
		want := []string{
			"CREATE PROCEDURE p() BEGIN SELECT 1; SELECT 2; END",
			"SELECT 3",
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("MySQL delimiter batches = %#v, want %#v", got, want)
		}
	})
}

// ---------------------------------------------------------------------------
// §6.20.11：切分器交回偏移量
// ---------------------------------------------------------------------------

// assertSpanStarts 钉每条 span 的 Start **指得回原文**：按 Start 与 Text 的长度回切一段，
// 必须逐字节等于 Text。这一条与下面的行列表是两种独立读法——表是人手算的，
// 这条是机器拿原文比对的；只写后者，"行列恰好对但起点偏一格"仍能过（因为两边都用同一个错起点）。
func assertSpanStarts(t *testing.T, text string, sp statementSpan, n int) {
	t.Helper()
	if sp.Start < 0 || sp.Start+len(sp.Text) > len(text) {
		t.Fatalf("第 %d 条 Start=%d 越界（原文长 %d，文本 %q）", n, sp.Start, len(text), sp.Text)
	}
	if got := text[sp.Start : sp.Start+len(sp.Text)]; got != sp.Text {
		t.Fatalf("第 %d 条的 Start=%d 回切出来是 %q，不是 %q", n, sp.Start, got, sp.Text)
	}
}

// TestSplitSQLStatementSpansLocateEveryStatement 是偏移量这一档的主闸门：一段多行、
// 带行注释/块注释/引用标识符的脚本，每条语句的起点要落在**它自己的第一个非空白字节**上。
//
// 行列用 lineColumnAt 现算再比对，是因为手数字节偏移会把这些用例本身写错；
// 每格的行列是按原文一行行数出来的，与用户看着行号栏数出来的是同一个动作。
func TestSplitSQLStatementSpansLocateEveryStatement(t *testing.T) {
	text := "--注释\n" +
		"SELECT '订单' ; EXEC p;\n" +
		"\n" +
		"/* 块\n   里的分号 ; 不算 */ UPDATE T SET A = 1;\n" +
		"SELECT [订单;号] FROM T2;"
	cases := []struct {
		want         string
		line, column int
	}{
		// 行注释跟着第一条语句走，所以起点仍在第 1 行行首。
		{"--注释\nSELECT '订单'", 1, 1},
		// 同一行的第二句：列要落在 E 上，不是"整行第 1 列"，也不是按字节数出来的 19。
		{"EXEC p", 2, 15},
		// 前面空了一行，起点是块注释的 '/'，落在第 4 行行首。
		{"/* 块\n   里的分号 ; 不算 */ UPDATE T SET A = 1", 4, 1},
		// 块注释自己占了 4、5 两行，所以最后一句在第 6 行。
		{"SELECT [订单;号] FROM T2", 6, 1},
	}
	got := splitSQLStatementSpansForProfile(text, config.ProfileMSSQL)
	if len(got) != len(cases) {
		t.Fatalf("条数 = %d, want %d (%q)", len(got), len(cases), got)
	}
	for i, tc := range cases {
		if got[i].Text != tc.want {
			t.Errorf("第 %d 条文本 = %q, want %q", i+1, got[i].Text, tc.want)
			continue
		}
		assertSpanStarts(t, text, got[i], i+1)
		if line, column := lineColumnAt(text, got[i].Start); line != tc.line || column != tc.column {
			t.Errorf("第 %d 条「%s」的起点行列 = %d:%d, want %d:%d",
				i+1, tc.want, line, column, tc.line, tc.column)
		}
	}
}

// spanAt 是测试表的一行：语句文本，加人手按原文数出来的行列。
type spanAt struct {
	Text         string
	line, column int
}

// TestSplitSQLStatementSpansAreRelativeToTheTextGiven 钉"偏移一律相对调用方给的那段文本"。
//
// 切分器内部会 TrimSpace，所以起点必须把打头那段空白加回来（lead）。生产路径上送进来的
// 本来就已经是裁过的（sqlScript.Text 由 executionSQLScript 裁），这一档看着像防御性代码，
// 但它是这个函数的**契约**：契约没有闸门，下一次接线（错误高亮要按同一套偏移画框）
// 就会拿一个"只对裁过的文本成立"的性质去喂未裁的文本。
func TestSplitSQLStatementSpansAreRelativeToTheTextGiven(t *testing.T) {
	text := "\n\n  SELECT 1; SELECT 2;"
	want := []spanAt{
		{Text: "SELECT 1", line: 3, column: 3},
		{Text: "SELECT 2", line: 3, column: 13},
	}
	got := splitSQLStatementSpansForProfile(text, config.ProfileMSSQL)
	if len(got) != len(want) {
		t.Fatalf("条数 = %d, want %d (%q)", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Text != w.Text {
			t.Fatalf("第 %d 条 = %q, want %q", i+1, got[i].Text, w.Text)
		}
		assertSpanStarts(t, text, got[i], i+1)
		if line, column := lineColumnAt(text, got[i].Start); line != w.line || column != w.column {
			t.Errorf("第 %d 条「%s」的起点行列 = %d:%d, want %d:%d",
				i+1, w.Text, line, column, w.line, w.column)
		}
	}
}

// TestSplitSQLStatementSpansSurviveBatchDirectives 钉这一档真正的陷阱：**批分隔符会把整行
// 字节丢掉**，所以起点不能按「上一条起点 + 上一条长度 + 分隔符」累加。
//
// 三例各吃一种丢字：GO 占一行、`/` 占一行、DELIMITER 占一行（而且 $$ 那两个字节也不进文本）。
// 用累加法实现时，第一例之后的每一格都会往前偏；本文件的文本都不长，偏出去的格读数面上完全
// 合理（仍是"第 3 行"这类），只有行列表能发现。GO 2 那档还额外钉住"重复批次报同一个起点"——
// 那是同一批文本重跑，行列相同才是诚实的读数。
func TestSplitSQLStatementSpansSurviveBatchDirectives(t *testing.T) {
	cases := []struct {
		name    string
		profile config.ProfileType
		text    string
		want    []spanAt
	}{
		{
			name:    "GO 吃掉一整行",
			profile: config.ProfileMSSQL,
			text:    "SELECT 1\nGO\n\n  SELECT 2\nGO 2\n",
			want: []spanAt{
				{Text: "SELECT 1", line: 1, column: 1},
				{Text: "SELECT 2", line: 4, column: 3},
				{Text: "SELECT 2", line: 4, column: 3},
			},
		},
		{
			name:    "Oracle 的斜杠吃掉一整行",
			profile: config.ProfileOracle,
			text:    "BEGIN\n  NULL;\nEND;\n/\n\nSELECT 3;",
			want: []spanAt{
				{Text: "BEGIN\n  NULL;\nEND;", line: 1, column: 1},
				{Text: "SELECT 3", line: 6, column: 1},
			},
		},
		{
			name:    "MySQL 的 DELIMITER 吃掉一整行",
			profile: config.ProfileMySQL,
			text:    "DELIMITER $$\nCREATE PROCEDURE p() BEGIN SELECT 1; SELECT 2; END$$\nDELIMITER ;\nSELECT 3;",
			want: []spanAt{
				{Text: "CREATE PROCEDURE p() BEGIN SELECT 1; SELECT 2; END", line: 2, column: 1},
				{Text: "SELECT 3", line: 4, column: 1},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := splitSQLStatementSpansForProfile(tc.text, tc.profile)
			if len(got) != len(tc.want) {
				t.Fatalf("条数 = %d, want %d (%q)", len(got), len(tc.want), got)
			}
			for i, w := range tc.want {
				if got[i].Text != w.Text {
					t.Fatalf("第 %d 条 = %q, want %q", i+1, got[i].Text, w.Text)
				}
				assertSpanStarts(t, tc.text, got[i], i+1)
				if line, column := lineColumnAt(tc.text, got[i].Start); line != w.line || column != w.column {
					t.Errorf("第 %d 条「%s」的起点行列 = %d:%d, want %d:%d",
						i+1, w.Text, line, column, w.line, w.column)
				}
			}
			// 只交回文本的那一层必须与 span 层一一对应：取计划与其余调用方靠它，
			// 两半改歪一个就会出现"界面报的条数与执行的不是同一批"。
			var texts []string
			for _, sp := range got {
				texts = append(texts, sp.Text)
			}
			if !reflect.DeepEqual(splitSQLStatementsForProfile(tc.text, tc.profile), texts) {
				t.Errorf("文本层与 span 层不同源：%q vs %q", splitSQLStatementsForProfile(tc.text, tc.profile), texts)
			}
		})
	}
}

func TestStatementKindUsesDialectAwareCommentsAndKeywords(t *testing.T) {
	cases := []struct {
		name    string
		dialect sqlDialect
		stmt    string
		want    sqlStatementKind
	}{
		{
			name:    "mysql hash comment still reaches select",
			dialect: sqlDialectMySQL,
			stmt:    "# comment; UPDATE t SET x = 1\nSELECT 1",
			want:    sqlStatementQuery,
		},
		{
			name:    "mssql hash temp table is not a comment",
			dialect: sqlDialectMSSQL,
			stmt:    "SELECT * FROM #tmp",
			want:    sqlStatementQuery,
		},
		{
			name:    "cte update is dml",
			dialect: sqlDialectPostgres,
			stmt:    "WITH cte AS (SELECT 1) UPDATE t SET x = 1",
			want:    sqlStatementDML,
		},
		{
			name:    "cte returning is query",
			dialect: sqlDialectPostgres,
			stmt:    "WITH cte AS (SELECT 1) DELETE FROM t RETURNING id",
			want:    sqlStatementQuery,
		},
		{
			name:    "exec and call expose result sets",
			dialect: sqlDialectMSSQL,
			stmt:    "EXEC dbo.p_orders",
			want:    sqlStatementQuery,
		},
		{
			name:    "call exposes result sets",
			dialect: sqlDialectMySQL,
			stmt:    "CALL p_orders()",
			want:    sqlStatementQuery,
		},
		{
			name:    "ddl is not dml",
			dialect: sqlDialectOracle,
			stmt:    "CREATE TABLE t (id NUMBER)",
			want:    sqlStatementDDL,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := statementKindOfDialect(tc.stmt, tc.dialect); got != tc.want {
				t.Fatalf("statement kind = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDollarQuoteTagAtRecognisesOpeners(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"$$ x", "$$"},
		{"$body$ x", "$body$"},
		{"$_a1$ x", "$_a1$"},
		{"$1 x", ""},   // 位置参数
		{"$1$ x", ""},  // 全是数字的标签在 PG 里不合法，留给 $1 这类占位符
		{"$tag x", ""}, // 没有闭合的 $
		{"$", ""},
		{"$  x$", ""},
	}
	for _, tc := range cases {
		if got := dollarQuoteTagAt(tc.text, 0); got != tc.want {
			t.Fatalf("dollarQuoteTagAt(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
	// 只有落在 `$` 上的起点才算开串。
	if got := dollarQuoteTagAt("a$$b", 1); got != "$$" {
		t.Fatalf("offset 1 = %q, want $$", got)
	}
	if got := dollarQuoteTagAt("a$$b", 0); got != "" {
		t.Fatalf("offset 0 = %q, want empty", got)
	}
}

func TestExecuteQueryRunsEveryStatementAndReturnsLastResult(t *testing.T) {
	v := newTestView()
	prof := config.ConnectionProfile{Type: config.ProfileMSSQL}
	driverName, drv := registerBatchDriver(map[string][]scriptedResultSet{
		"SELECT 1": {{
			columns: []string{"n"},
			types:   []string{"INT"},
			rows:    [][]driver.Value{{int64(1)}},
		}},
		"SELECT 2": {{
			columns: []string{"n"},
			types:   []string{"INT"},
			rows:    [][]driver.Value{{int64(2)}},
		}},
	}, map[string]int64{
		"UPDATE t SET x = 1": 3,
	})

	rs, summary, err := v.executeQuery(context.Background(), nil, driverName, "dsn",
		sqlScript{Text: "SELECT 1; UPDATE t SET x = 1; SELECT 2;"}, &prof, "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Statements != 3 {
		t.Fatalf("statement count = %d, want 3", summary.Statements)
	}
	// DML 的影响行数必须一路活着到调用方：它原先在 executeQuery 里被 `_` 丢掉，
	// 于是 UPDATE 之后界面上永远看不到「影响 N 行」。
	if summary.DML != 1 || summary.RowsAffected != 3 {
		t.Fatalf("DML 计数 = (%d 条, %d 行), want (1, 3)", summary.DML, summary.RowsAffected)
	}
	if got := strings.Join(drv.calls(), " | "); got != "Q:SELECT 1 | E:UPDATE t SET x = 1 | Q:SELECT 2" {
		t.Fatalf("calls = %q", got)
	}
	if len(rs.Rows) != 1 || len(rs.Columns) != 1 || rs.Rows[0][0] != "2" {
		t.Fatalf("result set = %#v", rs)
	}
}

func TestExecuteQueryPreservesMultipleResultSets(t *testing.T) {
	v := newTestView()
	prof := config.ConnectionProfile{Type: config.ProfileMSSQL}
	driverName, drv := registerBatchDriver(map[string][]scriptedResultSet{
		"EXEC p_orders": {
			{
				columns: []string{"id"},
				types:   []string{"INT"},
				rows:    [][]driver.Value{{int64(1)}},
			},
			{
				columns: []string{"name"},
				types:   []string{"NVARCHAR"},
				rows:    [][]driver.Value{{"second"}},
			},
		},
	}, nil)

	execution, summary, err := v.executeQuery(context.Background(), nil, driverName, "dsn",
		sqlScript{Text: "EXEC p_orders;"}, &prof, "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if summary.ResultSets != 2 || len(execution.Results) != 2 {
		t.Fatalf("result sets = summary %d / execution %d, want 2 / 2", summary.ResultSets, len(execution.Results))
	}
	if got := execution.Results[0].Rows[0][0]; got != "1" {
		t.Fatalf("first result = %q, want 1", got)
	}
	if got := execution.Results[1].Rows[0][0]; got != "second" {
		t.Fatalf("second result = %q, want second", got)
	}
	// ResultSet is kept as the compatibility field for old callers and remains
	// the last result; the UI consumes Results and starts at index 0.
	if got := execution.ResultSet.Rows[0][0]; got != "second" {
		t.Fatalf("compatibility result = %q, want second", got)
	}
	if got := strings.Join(drv.calls(), " | "); got != "Q:EXEC p_orders" {
		t.Fatalf("calls = %q", got)
	}
}

func registerBatchDriver(queryResults map[string][]scriptedResultSet, execResults map[string]int64) (string, *batchDriver) {
	drv := &batchDriver{
		queryResults: queryResults,
		execResults:  execResults,
	}
	driverName := fmt.Sprintf("sql-query-batch-%d", batchDriverID.Add(1))
	sql.Register(driverName, drv)
	return driverName, drv
}

type batchDriver struct {
	mu           sync.Mutex
	queryResults map[string][]scriptedResultSet
	execResults  map[string]int64
	callLog      []string
}

func (d *batchDriver) calls() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.callLog...)
}

func (d *batchDriver) Open(string) (driver.Conn, error) {
	return &batchConn{driver: d}, nil
}

type batchConn struct {
	driver *batchDriver
}

func (c *batchConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("prepare not supported")
}

func (c *batchConn) Close() error { return nil }

func (c *batchConn) Begin() (driver.Tx, error) { return nil, fmt.Errorf("begin not supported") }

func (c *batchConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	_ = ctx
	_ = args
	c.driver.mu.Lock()
	c.driver.callLog = append(c.driver.callLog, "Q:"+query)
	c.driver.mu.Unlock()
	sets, ok := c.driver.queryResults[query]
	if !ok {
		return nil, fmt.Errorf("unexpected query: %s", query)
	}
	return &scriptedRows{sets: sets, tracker: &scriptedRowsTracker{}}, nil
}

func (c *batchConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	_ = ctx
	_ = args
	c.driver.mu.Lock()
	c.driver.callLog = append(c.driver.callLog, "E:"+query)
	c.driver.mu.Unlock()
	if affected, ok := c.driver.execResults[query]; ok {
		return driver.RowsAffected(affected), nil
	}
	return nil, fmt.Errorf("unexpected exec: %s", query)
}
