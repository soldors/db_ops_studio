// Package mssql_profiler 实现模块 1：SQL Server XEvents 实时跟踪。
// 驱动：github.com/microsoft/go-mssqldb (纯 Go TDS 协议，零 CGO)。
package mssql_profiler

import (
	"context"
	"database/sql"
	"encoding/xml"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"db_ops_studio/internal/config"

	_ "github.com/microsoft/go-mssqldb" // 纯 Go MSSQL 驱动
)

const (
	// RingCapacity 是客户端无锁环形队列容量。
	RingCapacity = 50000
	// RefreshFPS 是 Gio 视口节流刷新率。
	RefreshFPS = 30
)

// TraceEvent 是 profiler 视口中的一条抓取事件。
type TraceEvent struct {
	Seq        int64
	Timestamp  time.Time
	EventClass string
	Status     string
	DurationMS float64
	CPU        int64
	Reads      int64
	Writes     int64
	SPID       int
	Hostname   string
	App        string
	Database   string
	Username   string
	ErrorNo    int
	Severity   int
	State      int
	Message    string
	Statement  string
	RawXML     string
}

// RingBuffer 是单生产者/单消费者无锁环形队列。
// 网络采集 goroutine 为唯一生产者，UI drain goroutine 为唯一消费者。
type RingBuffer struct {
	buf      []TraceEvent
	capacity uint64
	head     atomic.Uint64
	tail     atomic.Uint64
	// retained 是槽位里当前还挂着的文本字节数。Pop 只挪 head、不清槽位，所以
	// 已消费事件的字符串会继续被数组钉住；这个量就是那部分驻留的大小。
	retained atomic.Int64
}

// textBytes 汇总一条事件持有的文本字节，仅用于内存取证。
func (ev TraceEvent) textBytes() int64 {
	return int64(len(ev.EventClass) + len(ev.Status) + len(ev.Hostname) + len(ev.App) +
		len(ev.Database) + len(ev.Username) + len(ev.Message) + len(ev.Statement) + len(ev.RawXML))
}

// RetainedBytes 返回环形数组当前钉住的文本字节数（含已消费但尚未被覆盖的槽位）。
func (r *RingBuffer) RetainedBytes() int64 { return r.retained.Load() }

// NewRingBuffer 创建容量为 capacity 的环形队列。
func NewRingBuffer(capacity int) *RingBuffer {
	if capacity <= 0 {
		capacity = RingCapacity
	}
	return &RingBuffer{buf: make([]TraceEvent, capacity), capacity: uint64(capacity)}
}

// Push 写入事件；队列满时丢弃最旧? 不，返回 false，由调用方决定丢新或丢旧。
func (r *RingBuffer) Push(ev TraceEvent) bool {
	head := r.head.Load()
	tail := r.tail.Load()
	if tail-head >= r.capacity {
		return false
	}
	slot := tail % r.capacity
	r.retained.Add(ev.textBytes() - r.buf[slot].textBytes())
	r.buf[slot] = ev
	r.tail.Store(tail + 1)
	return true
}

// Pop 读取并移除最旧事件。
func (r *RingBuffer) Pop() (TraceEvent, bool) {
	head := r.head.Load()
	tail := r.tail.Load()
	if head == tail {
		return TraceEvent{}, false
	}
	ev := r.buf[head%r.capacity]
	r.head.Store(head + 1)
	return ev, true
}

// Drain 将当前所有事件按序交给 fn 消费。
func (r *RingBuffer) Drain(fn func(TraceEvent)) int {
	n := 0
	for {
		ev, ok := r.Pop()
		if !ok {
			break
		}
		fn(ev)
		n++
	}
	return n
}

// Len 返回当前待消费事件数。
func (r *RingBuffer) Len() int {
	head := r.head.Load()
	tail := r.tail.Load()
	return int(tail - head)
}

// XEventAction 是创建临时 XEvent 会话时必带的 Action 字段。
type XEventAction struct {
	ClientHostname bool
	ClientAppName  bool
	SessionID      bool
	DatabaseName   bool
}

// XEventTarget controls where the server-side session publishes events.
// RingBuffer is the default because it keeps the tracker self-contained and
// avoids a file lifecycle on developer machines.
type XEventTarget string

const (
	XEventTargetRingBuffer XEventTarget = "ring_buffer"
	XEventTargetEventFile  XEventTarget = "event_file"
)

// XEventSessionConfig contains the safe, bounded server session settings.
type XEventSessionConfig struct {
	Name              string
	Target            XEventTarget
	RingMaxMemoryKB   int
	RingMaxEvents     int
	EventFilePath     string
	DispatchLatency   time.Duration
	CaptureSQLText    bool
	CaptureStatements bool
}

func (c XEventSessionConfig) withDefaults() XEventSessionConfig {
	if c.Name == "" {
		c.Name = "DBOpsStudio_Trace"
	}
	if c.Target == "" {
		c.Target = XEventTargetRingBuffer
	}
	if c.RingMaxMemoryKB <= 0 {
		c.RingMaxMemoryKB = 1024
	}
	if c.RingMaxEvents <= 0 {
		c.RingMaxEvents = RingCapacity
	}
	if c.DispatchLatency <= 0 {
		c.DispatchLatency = 3 * time.Second
	}
	if c.DispatchLatency < time.Second {
		c.DispatchLatency = time.Second
	}
	if !c.CaptureSQLText {
		c.CaptureSQLText = true
	}
	if !c.CaptureStatements {
		c.CaptureStatements = true
	}
	return c
}

// EngineConfig 是 SQL Server 连接配置。
type EngineConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	Instance string
}

// Engine 是 XEvents 采集引擎。
type Engine struct {
	cfg       EngineConfig
	Ring      *RingBuffer
	session   XEventSessionConfig
	onEvent   func(TraceEvent)
	mu        sync.Mutex
	db        *sql.DB
	cancel    context.CancelFunc
	running   bool
	sequence  atomic.Int64
	seen      map[string]struct{}
	seenOrder []string
}

// NewEngine 创建采集引擎与 50,000 条无锁环形队列。
func NewEngine(cfg EngineConfig) *Engine {
	return &Engine{cfg: cfg, Ring: NewRingBuffer(RingCapacity), session: XEventSessionConfig{}.withDefaults(), seen: make(map[string]struct{})}
}

// SetEventHandler receives decoded events from the capture loop. The handler
// is called by the polling goroutine and must not block on GUI layout.
func (e *Engine) SetEventHandler(fn func(TraceEvent)) { e.mu.Lock(); e.onEvent = fn; e.mu.Unlock() }

// Running reports whether the server session and polling loop are active.
func (e *Engine) Running() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.running }

// MemStat 给运行期内存取证采样用：去重索引的条目数与它钉住的键文本字节数。
// eventKey 里拼了整条 Statement 与 Message，所以这一列是「清列表、停会话都不会掉」的那部分驻留。
func (e *Engine) MemStat() (dedupEntries int, dedupBytes int64) {
	e.mu.Lock()
	dedupEntries = len(e.seen)
	for key := range e.seen {
		dedupBytes += int64(len(key))
	}
	e.mu.Unlock()
	return dedupEntries, dedupBytes
}

// SessionConfig returns a copy of the active XEvents session configuration.
func (e *Engine) SessionConfig() XEventSessionConfig {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.session
}

var safeIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_@$#-]{0,127}$`)

func normalizedSessionName(name string) string {
	if !safeIdentifier.MatchString(name) {
		return "DBOpsStudio_Trace"
	}
	return name
}

func quoteIdentifier(name string) string {
	name = normalizedSessionName(name)
	return "[" + strings.ReplaceAll(name, "]", "]]") + "]"
}

// BuildXEventSessionDDL creates a self-contained CREATE/START batch. It is
// deliberately generated from a validated identifier so profile names never
// become executable SQL.
func BuildXEventSessionDDL(cfg XEventSessionConfig) string {
	cfg = cfg.withDefaults()
	cfg.Name = normalizedSessionName(cfg.Name)
	name := quoteIdentifier(cfg.Name)
	actions := "sqlserver.client_app_name, sqlserver.client_hostname, sqlserver.database_name, sqlserver.session_id, sqlserver.username"
	if cfg.CaptureSQLText {
		actions += ", sqlserver.sql_text"
	}
	eventOptions := fmt.Sprintf("ACTION (%s)", actions)
	batchEventOptions := "SET collect_batch_text = (1) " + eventOptions
	rpcEventOptions := "SET collect_statement = (1) " + eventOptions
	batch := fmt.Sprintf(`
IF EXISTS (SELECT 1 FROM sys.server_event_sessions WHERE name = N'%s')
BEGIN
    IF EXISTS (SELECT 1 FROM sys.dm_xe_sessions WHERE name = N'%s')
        ALTER EVENT SESSION %s ON SERVER STATE = STOP;
    DROP EVENT SESSION %s ON SERVER;
END;
CREATE EVENT SESSION %s ON SERVER
ADD EVENT sqlserver.sql_batch_completed(%s),
ADD EVENT sqlserver.rpc_completed(%s),
ADD EVENT sqlserver.error_reported(%s),
ADD EVENT sqlserver.xml_deadlock_report
ADD TARGET package0.ring_buffer(SET max_memory = %d, max_events_limit = %d)
WITH (MAX_MEMORY = %d KB, EVENT_RETENTION_MODE = ALLOW_SINGLE_EVENT_LOSS,
      MAX_DISPATCH_LATENCY = %d SECONDS, TRACK_CAUSALITY = ON, STARTUP_STATE = OFF);
ALTER EVENT SESSION %s ON SERVER STATE = START;`,
		cfg.Name, cfg.Name, name, name, name,
		batchEventOptions, rpcEventOptions,
		"ACTION (sqlserver.client_app_name, sqlserver.client_hostname, sqlserver.database_name, sqlserver.session_id, sqlserver.username)",
		cfg.RingMaxMemoryKB, cfg.RingMaxEvents, cfg.RingMaxMemoryKB,
		int(cfg.DispatchLatency/time.Second), name)
	if cfg.Target == XEventTargetEventFile && cfg.EventFilePath != "" {
		file := strings.ReplaceAll(cfg.EventFilePath, "'", "''")
		batch = strings.Replace(batch, "ADD TARGET package0.ring_buffer(SET max_memory = "+strconv.Itoa(cfg.RingMaxMemoryKB)+", max_events_limit = "+strconv.Itoa(cfg.RingMaxEvents)+")", "ADD TARGET package0.event_file(SET filename = N'"+file+"', max_file_size = 50, max_rollover_files = 4)", 1)
	}
	return strings.TrimSpace(batch)
}

// BuildDSN 生成 go-mssqldb 连接串。
func (e *Engine) BuildDSN() string {
	u := &url.URL{Scheme: "sqlserver"}
	host := e.cfg.Host
	if e.cfg.Port != 0 {
		host = fmt.Sprintf("%s:%d", host, e.cfg.Port)
	}
	if e.cfg.User != "" {
		u.User = url.UserPassword(e.cfg.User, e.cfg.Password)
	}
	u.Host = host
	q := u.Query()
	if e.cfg.Database != "" {
		q.Set("database", e.cfg.Database)
	}
	if e.cfg.Instance != "" {
		q.Set("instance", e.cfg.Instance)
	}
	q.Set("app name", config.InternalMSSQLAppName)
	u.RawQuery = q.Encode()
	return u.String()
}

// OpenConnection 打开一条纯 Go TDS 连接。
func (e *Engine) OpenConnection(ctx context.Context) (*sql.DB, error) {
	return sql.Open("sqlserver", e.BuildDSN())
}

// StartXEventSession 创建服务端临时 XEvent 会话：
// ring_buffer 内存目标 + sql_batch_completed / rpc_completed / xml_deadlock_report。
func (e *Engine) StartXEventSession(ctx context.Context) error {
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return nil
	}
	cfg := e.session.withDefaults()
	e.mu.Unlock()
	db, err := e.OpenConnection(ctx)
	if err != nil {
		return err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return err
	}
	if _, err := db.ExecContext(ctx, BuildXEventSessionDDL(cfg)); err != nil {
		db.Close()
		return err
	}
	loopCtx, cancel := context.WithCancel(ctx)
	e.mu.Lock()
	e.db, e.cancel, e.running = db, cancel, true
	e.session = cfg
	e.mu.Unlock()
	go e.pollRingBuffer(loopCtx)
	return nil
}

// StopXEventSession stops and removes the temporary session. It is idempotent.
func (e *Engine) StopXEventSession(ctx context.Context) error {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return nil
	}
	db, cancel, cfg := e.db, e.cancel, e.session
	e.running = false
	e.db, e.cancel = nil, nil
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if db == nil {
		return nil
	}
	defer db.Close()
	name := quoteIdentifier(cfg.Name)
	_, err := db.ExecContext(ctx, fmt.Sprintf(`
IF EXISTS (SELECT 1 FROM sys.dm_xe_sessions WHERE name = N'%s')
    ALTER EVENT SESSION %s ON SERVER STATE = STOP;
IF EXISTS (SELECT 1 FROM sys.server_event_sessions WHERE name = N'%s')
    DROP EVENT SESSION %s ON SERVER;`, cfg.Name, name, cfg.Name, name))
	return err
}

func (e *Engine) pollRingBuffer(ctx context.Context) {
	ticker := time.NewTicker(time.Second / RefreshFPS)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.pollOnce(ctx)
		}
	}
}

func (e *Engine) pollOnce(ctx context.Context) {
	e.mu.Lock()
	db, name := e.db, e.session.Name
	e.mu.Unlock()
	if db == nil {
		return
	}
	var events []TraceEvent
	if e.session.Target == XEventTargetEventFile && e.session.EventFilePath != "" {
		rows, err := db.QueryContext(ctx, `SELECT CAST(event_data AS nvarchar(max))
FROM sys.fn_xe_file_target_read_file(@p1, NULL, NULL, NULL)`, e.session.EventFilePath)
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var raw string
			if rows.Scan(&raw) == nil {
				events = append(events, ParseRingBuffer("<RingBufferTarget>"+raw+"</RingBufferTarget>")...)
			}
		}
	} else {
		var raw string
		err := db.QueryRowContext(ctx, `SELECT CAST(t.target_data AS nvarchar(max))
FROM sys.dm_xe_session_targets AS t
JOIN sys.dm_xe_sessions AS s ON s.address = t.event_session_address
WHERE s.name = @p1 AND t.target_name = N'ring_buffer'`, name).Scan(&raw)
		if err != nil || strings.TrimSpace(raw) == "" {
			return
		}
		events = ParseRingBuffer(raw)
	}
	for _, ev := range events {
		// Do not surface SQL generated by this application itself (metadata
		// loading, schema refreshes, XEvent polling and query-page commands).
		// Keep this guard in the engine so filtered events never enter the UI
		// queue or the deduplication index.
		if isInternalClientApp(ev.App) {
			continue
		}
		key := eventKey(ev)
		e.mu.Lock()
		_, exists := e.seen[key]
		if !exists {
			e.seen[key] = struct{}{}
			e.seenOrder = append(e.seenOrder, key)
			if len(e.seenOrder) > RingCapacity*2 {
				for _, old := range e.seenOrder[:RingCapacity] {
					delete(e.seen, old)
				}
				e.seenOrder = append([]string(nil), e.seenOrder[RingCapacity:]...)
			}
		}
		handler := e.onEvent
		e.mu.Unlock()
		if exists {
			continue
		}
		ev.Seq = e.sequence.Add(1)
		if handler != nil {
			handler(ev)
		} else {
			e.Ring.Push(ev)
		}
	}
}

func eventKey(ev TraceEvent) string {
	return fmt.Sprintf("%s|%s|%d|%s|%s", ev.Timestamp.UTC().Format(time.RFC3339Nano), ev.EventClass, ev.SPID, ev.Statement, ev.Message)
}

func isInternalClientApp(app string) bool {
	switch strings.ToLower(strings.TrimSpace(app)) {
	case strings.ToLower(config.InternalMSSQLAppName), "go-mssqldb":
		return true
	default:
		return false
	}
}

type ringValue struct {
	Text  string `xml:",chardata"`
	Inner string `xml:",innerxml"`
}

type ringField struct {
	Name  string    `xml:"name,attr"`
	Value ringValue `xml:"value"`
}

type ringEvent struct {
	Name      string      `xml:"name,attr"`
	Timestamp string      `xml:"timestamp,attr"`
	Data      []ringField `xml:"data"`
	Actions   []ringField `xml:"action"`
	Raw       string      `xml:",innerxml"`
}

type ringTarget struct {
	Events []ringEvent `xml:"event"`
}

// ParseRingBuffer decodes the XML target without requiring a complete SQL AST.
func ParseRingBuffer(raw string) []TraceEvent {
	var target ringTarget
	if err := xml.Unmarshal([]byte(raw), &target); err != nil {
		return nil
	}
	result := make([]TraceEvent, 0, len(target.Events))
	for _, item := range target.Events {
		fields := make(map[string]string, len(item.Data)+len(item.Actions))
		for _, f := range append(item.Data, item.Actions...) {
			value := strings.TrimSpace(f.Value.Text)
			if value == "" {
				value = strings.TrimSpace(f.Value.Inner)
			}
			fields[f.Name] = value
		}
		statement := first(fields, "sql_text", "batch_text", "statement")
		switch item.Name {
		case "rpc_completed":
			// sql_text is often the parameter declaration/template for RPCs,
			// while collect_statement contains the rendered call with values.
			statement = first(fields, "statement", "batch_text", "sql_text")
		case "sql_batch_completed":
			statement = first(fields, "batch_text", "statement", "sql_text")
		}
		ev := TraceEvent{EventClass: item.Name, Status: "OK", Statement: statement, Message: fields["message"], RawXML: item.Raw}
		if ts, err := time.Parse(time.RFC3339Nano, item.Timestamp); err == nil {
			ev.Timestamp = ts
		}
		ev.Hostname = cleanHostname(fields["client_hostname"])
		ev.App = fields["client_app_name"]
		ev.Database = fields["database_name"]
		ev.Username = fields["username"]
		ev.SPID = parseInt(first(fields, "session_id", "spid"))
		ev.DurationMS = parseFloat(fields["duration"]) / 1000
		ev.CPU = int64(parseInt(first(fields, "cpu_time", "cpu"))) / 1000
		ev.Reads = int64(parseInt(first(fields, "logical_reads", "reads")))
		ev.Writes = int64(parseInt(first(fields, "writes", "logical_writes")))
		ev.ErrorNo = parseInt(first(fields, "error_number", "error_no"))
		ev.Severity = parseInt(fields["severity"])
		ev.State = parseInt(fields["state"])
		if ev.EventClass == "error_reported" {
			ev.Status = fmt.Sprintf("Msg %d", ev.ErrorNo)
			if ev.Message == "" {
				ev.Message = ev.Statement
			}
		}
		if ev.EventClass == "xml_deadlock_report" {
			ev.Status = "DEADLOCK"
		}
		if ev.DurationMS > 100 {
			ev.Status = "SLOW"
		}
		if ev.Reads > 5000 && ev.Status == "OK" {
			ev.Status = "HIGH READS"
		}
		result = append(result, ev)
	}
	return result
}

func first(fields map[string]string, keys ...string) string {
	for _, k := range keys {
		if fields[k] != "" {
			return fields[k]
		}
	}
	return ""
}
func parseInt(s string) int       { n, _ := strconv.Atoi(strings.TrimSpace(s)); return n }
func parseFloat(s string) float64 { n, _ := strconv.ParseFloat(strings.TrimSpace(s), 64); return n }
