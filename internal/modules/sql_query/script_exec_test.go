package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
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
	got := splitSQLStatements("SELECT 1; /* comment; still comment */ UPDATE t SET note = 'a; b';\nSELECT [dbo].[Order;Detail];")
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

	rs, summary, err := v.executeQuery(context.Background(), driverName, "dsn", "SELECT 1; UPDATE t SET x = 1; SELECT 2;", &prof, "", 0)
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
