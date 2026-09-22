package mssql_profiler

import (
	"strings"
	"testing"
)

func TestRingRetainedBytesCoversHeldSlots(t *testing.T) {
	r := NewRingBuffer(2)
	if got := r.RetainedBytes(); got != 0 {
		t.Fatalf("空队列驻留 = %d, want 0", got)
	}
	a := TraceEvent{Seq: 1, Statement: strings.Repeat("a", 100)}
	b := TraceEvent{Seq: 2, Message: strings.Repeat("b", 200)}
	c := TraceEvent{Seq: 3, RawXML: strings.Repeat("c", 300)}
	if !r.Push(a) || !r.Push(b) {
		t.Fatal("未满的队列拒收了事件")
	}
	held := a.textBytes() + b.textBytes()
	if got := r.RetainedBytes(); got != held {
		t.Fatalf("两条事件的驻留 = %d, want %d", got, held)
	}
	// Pop 只挪 head、不清槽位：文本仍被数组钉住，取证量必须继续算它，
	// 否则日志会低估「消费完也降不下来」的那部分。
	if _, ok := r.Pop(); !ok {
		t.Fatal("Pop 读不到刚写入的事件")
	}
	if got := r.RetainedBytes(); got != held {
		t.Fatalf("Pop 后驻留 = %d, want 仍为 %d", got, held)
	}
	if !r.Push(c) {
		t.Fatal("腾出槽位后仍拒收")
	}
	if got, want := r.RetainedBytes(), b.textBytes()+c.textBytes(); got != want {
		t.Fatalf("覆盖旧槽位后驻留 = %d, want %d", got, want)
	}
	if r.Push(TraceEvent{Seq: 4, Statement: "d"}) {
		t.Fatal("队列已满却收下了新事件，驻留量会虚高")
	}
	if got, want := r.RetainedBytes(), b.textBytes()+c.textBytes(); got != want {
		t.Fatalf("被拒的 Push 改动了驻留 = %d, want %d", got, want)
	}
}

func TestBuildXEventSessionDDL(t *testing.T) {
	ddl := BuildXEventSessionDDL(XEventSessionConfig{Name: "Trace_Dev", RingMaxEvents: 128})
	for _, want := range []string{
		"CREATE EVENT SESSION [Trace_Dev] ON SERVER",
		"sqlserver.sql_batch_completed(SET collect_batch_text = (1) ACTION",
		"sqlserver.rpc_completed(SET collect_statement = (1) ACTION",
		"sqlserver.error_reported",
		"sqlserver.xml_deadlock_report",
		"package0.ring_buffer",
		"max_events_limit = 128",
		"STATE = START",
	} {
		if !strings.Contains(ddl, want) {
			t.Fatalf("DDL missing %q:\n%s", want, ddl)
		}
	}
	unsafe := BuildXEventSessionDDL(XEventSessionConfig{Name: "bad]; DROP EVENT SESSION x --"})
	if strings.Contains(unsafe, "bad]; DROP") {
		t.Fatal("unsafe session name was interpolated")
	}
}

func TestInternalClientAppIsHidden(t *testing.T) {
	for _, app := range []string{"DBOpsStudio2026", "go-mssqldb", "dbopsstudio2026"} {
		if !isInternalClientApp(app) {
			t.Fatalf("expected internal app %q to be hidden", app)
		}
	}
	if isInternalClientApp("His6.exe") {
		t.Fatal("external application must remain visible")
	}
}

func TestParseRingBuffer(t *testing.T) {
	raw := `<RingBufferTarget><event name="sql_batch_completed" timestamp="2026-08-20T15:04:05.123Z">
<data name="duration"><value>250000</value></data>
<data name="cpu_time"><value>12000</value></data>
<data name="logical_reads"><value>6001</value></data>
<action name="client_hostname"><value>DEV-01</value></action>
<action name="client_app_name"><value>DapperApp.exe</value></action>
<action name="database_name"><value>Orders</value></action>
<action name="session_id"><value>57</value></action>
<action name="sql_text"><value>SELECT * FROM Orders</value></action></event></RingBufferTarget>`
	events := ParseRingBuffer(raw)
	if len(events) != 1 {
		t.Fatalf("got %d events", len(events))
	}
	ev := events[0]
	if ev.EventClass != "sql_batch_completed" || ev.DurationMS != 250 || ev.Reads != 6001 || ev.SPID != 57 {
		t.Fatalf("decoded event mismatch: %+v", ev)
	}
	if ev.Status != "SLOW" || ev.App != "DapperApp.exe" || ev.Database != "Orders" {
		t.Fatalf("decoded metadata mismatch: %+v", ev)
	}
}

func TestParseRingBufferPrefersRenderedRPCStatement(t *testing.T) {
	raw := `<RingBufferTarget><event name="rpc_completed" timestamp="2026-08-20T15:04:05.123Z">
<data name="statement"><value>exec proc_timing_new_order @P1 = '123456', @P2 = '01'</value></data>
<action name="sql_text"><value>(@P1 varchar(6),@P2 varchar(2))exec proc_timing_new_order @P1, @P2</value></action>
</event></RingBufferTarget>`
	events := ParseRingBuffer(raw)
	if len(events) != 1 {
		t.Fatalf("got %d events", len(events))
	}
	want := "exec proc_timing_new_order @P1 = '123456', @P2 = '01'"
	if events[0].Statement != want {
		t.Fatalf("RPC statement = %q, want %q", events[0].Statement, want)
	}
}

func TestParseRingBufferCleansChineseHostname(t *testing.T) {
	raw := `<RingBufferTarget><event name="sql_batch_completed" timestamp="2026-08-20T15:04:05.123Z">
<action name="client_hostname"><value>信息科远程171​ </value></action></event></RingBufferTarget>`
	events := ParseRingBuffer(raw)
	if len(events) != 1 {
		t.Fatalf("got %d events", len(events))
	}
	if events[0].Hostname != "信息科远程171" {
		t.Fatalf("hostname = %q, want %q", events[0].Hostname, "信息科远程171")
	}
}

func TestFilterState(t *testing.T) {
	ev := TraceEvent{EventClass: "error_reported", ErrorNo: 208, Severity: 16, Hostname: "DEV-01", App: "DapperApp.exe", Database: "Orders", Message: "Invalid object name", Statement: "SELECT * FROM Missing_Table"}
	if !(FilterState{Hostname: "dev-01", Application: "Dapper", OnlyErrors: true}).Match(ev) {
		t.Fatal("expected error event to match")
	}
	if (FilterState{SlowQueries: true}).Match(ev) {
		t.Fatal("error event should not match slow query filter")
	}
}

func TestFilterStateMatchesChineseHostnameWithXEventPadding(t *testing.T) {
	ev := TraceEvent{EventClass: "sql_batch_completed", Hostname: "信\x00息\x00科\x00远\x00程\x001\x007\x001\u200b"}
	if !(FilterState{Hostname: "信息科远程171"}).Match(ev) {
		t.Fatal("Chinese hostname should match after removing XEvent padding")
	}
	if !(FilterState{Hostname: "信息科远程１７１"}).Match(TraceEvent{Hostname: "信息科远程171"}) {
		t.Fatal("full-width digits in the filter should match the server hostname")
	}
	if (FilterState{Hostname: "信息科远程172"}).Match(ev) {
		t.Fatal("different Chinese hostname must not match")
	}
}
