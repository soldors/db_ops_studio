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

	rs, summary, err := v.executeQuery(context.Background(), nil, driverName, "dsn", "SELECT 1; UPDATE t SET x = 1; SELECT 2;", &prof, "", 0)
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

	execution, summary, err := v.executeQuery(context.Background(), nil, driverName, "dsn", "EXEC p_orders;", &prof, "", 0)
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
