package mssql_profiler

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"db_ops_studio/internal/diagnostics"
)

// 采集循环是唯一一个「出错就静静返回」的地方：残缺的跟踪批次和不残缺的
// 长得一模一样，操作员却以为在看全量。下面三道闸门钉住「这一批不完整必须
// 留下痕迹」和「panic 不许带走进程」，两条都是照 oracle_profiler 的既有
// 口径补的——把 rows.Err() 或 recover 摘掉，对应闸门必须变红。

const (
	pollEventOne   = `<event name="sql_batch_completed" timestamp="2026-09-25T10:00:00.001Z"><action name="client_app_name"><value>WardApp.exe</value></action><action name="database_name"><value>His</value></action></event>`
	pollEventTwo   = `<event name="sql_batch_completed" timestamp="2026-09-25T10:00:00.002Z"><action name="client_app_name"><value>WardApp.exe</value></action><action name="database_name"><value>His</value></action></event>`
	pollRingTarget = `<RingBufferTarget><event name="sql_batch_completed" timestamp="2026-09-25T10:00:00.003Z"><action name="client_app_name"><value>WardApp.exe</value></action></event></RingBufferTarget>`
)

type pollScript struct {
	rows      []string
	streamErr error
	queryErr  error
}

type pollDriver struct{ script *pollScript }

func (d pollDriver) Open(string) (driver.Conn, error) { return pollConn{d}, nil }

type pollConn struct{ driver pollDriver }

func (c pollConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("pollConn: Prepare unused")
}
func (c pollConn) Close() error              { return nil }
func (c pollConn) Begin() (driver.Tx, error) { return nil, errors.New("pollConn: Begin unused") }
func (c pollConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	if c.driver.script.queryErr != nil {
		return nil, c.driver.script.queryErr
	}
	return &pollRows{script: c.driver.script}, nil
}

type pollRows struct {
	script *pollScript
	next   int
}

func (r *pollRows) Columns() []string { return []string{"event_data"} }
func (r *pollRows) Close() error      { return nil }
func (r *pollRows) Next(dest []driver.Value) error {
	if r.next >= len(r.script.rows) {
		if err := r.script.streamErr; err != nil {
			r.script.streamErr = nil
			return err
		}
		return io.EOF
	}
	dest[0] = r.script.rows[r.next]
	r.next++
	return nil
}

var pollDriverSeq atomic.Int64

func openPollDB(t *testing.T, script *pollScript) *sql.DB {
	t.Helper()
	name := fmt.Sprintf("mssql-poll-scripted-%d", pollDriverSeq.Add(1))
	sql.Register(name, pollDriver{script})
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// logMark 记下日志当前长度，断言只看这之后追加的字节。MSSQL 取证日志是跨用例
// 追加写的，整文件 Contains 会被上一次运行留下的行喂绿——那就是恒绿闸门。
func logMark(t *testing.T) int64 {
	t.Helper()
	st, err := os.Stat(diagnostics.MSSQLLogPath())
	if err != nil {
		return 0
	}
	return st.Size()
}

func appendedLog(t *testing.T, mark int64) string {
	t.Helper()
	text, err := os.ReadFile(diagnostics.MSSQLLogPath())
	if err != nil {
		t.Fatalf("读 MSSQL 取证日志 %s: %v", diagnostics.MSSQLLogPath(), err)
	}
	if int64(len(text)) < mark {
		return ""
	}
	return string(text[mark:])
}

func requireNewLog(t *testing.T, mark int64, want string) {
	t.Helper()
	if got := appendedLog(t, mark); !strings.Contains(got, want) {
		t.Fatalf("本次运行没写下 %q，追加内容=%q", want, got)
	}
}

func TestPollOnceReportsTruncatedFileStream(t *testing.T) {
	e := NewEngine(EngineConfig{})
	e.session = XEventSessionConfig{Name: "Trace_Guard", Target: XEventTargetEventFile, EventFilePath: `D:\xel\trace*.xel`}.withDefaults()
	e.db = openPollDB(t, &pollScript{
		rows:      []string{pollEventOne, pollEventTwo},
		streamErr: errors.New("network share unavailable"),
	})
	var got int
	e.SetEventHandler(func(TraceEvent) { got++ })

	mark := logMark(t)
	e.pollOnce(context.Background())

	requireNewLog(t, mark, "poll.stream_truncated")
	requireNewLog(t, mark, "network share unavailable")
	// 已读到的部分照常交给界面（下一轮会从头重读、去重表兜底），
	// 这条断言防止有人把「报残缺」改成「丢批次」。
	if got != 2 {
		t.Fatalf("残缺批次仍应推送到已读到的 %d 条，实际 %d", 2, got)
	}
}

func TestPollOnceStopsQuietlyOnCompleteStream(t *testing.T) {
	e := NewEngine(EngineConfig{})
	e.session = XEventSessionConfig{Name: "Trace_Guard", Target: XEventTargetEventFile, EventFilePath: `D:\xel\trace*.xel`}.withDefaults()
	e.db = openPollDB(t, &pollScript{rows: []string{pollEventOne, pollEventTwo}})
	var got int
	e.SetEventHandler(func(TraceEvent) { got++ })

	mark := logMark(t)
	e.pollOnce(context.Background())

	if got != 2 {
		t.Fatalf("完整批次应推送 2 条，实际 %d", got)
	}
	if appended := appendedLog(t, mark); strings.Contains(appended, "poll.stream_truncated") {
		t.Fatalf("完整批次不该记残缺：%q", appended)
	}
}

func TestPollOnceReportsQueryError(t *testing.T) {
	e := NewEngine(EngineConfig{})
	e.session = XEventSessionConfig{Name: "Trace_Guard", Target: XEventTargetEventFile, EventFilePath: `D:\xel\trace*.xel`}.withDefaults()
	e.db = openPollDB(t, &pollScript{queryErr: errors.New("session vanished")})

	mark := logMark(t)
	e.pollOnce(context.Background())

	requireNewLog(t, mark, "poll.query_error")
}

func TestPollOnceSurvivesHandlerPanic(t *testing.T) {
	e := NewEngine(EngineConfig{})
	e.session = XEventSessionConfig{Name: "Trace_Guard"}.withDefaults()
	e.db = openPollDB(t, &pollScript{rows: []string{pollRingTarget}})
	e.SetEventHandler(func(TraceEvent) { panic("ui handler exploded") })

	mark := logMark(t)
	// 采集 goroutine 里的 panic 会直接带走整个应用；pollOnce 必须自己吞下并落日志。
	e.pollOnce(context.Background())

	requireNewLog(t, mark, "poll.panic")
	requireNewLog(t, mark, "ui handler exploded")
}
