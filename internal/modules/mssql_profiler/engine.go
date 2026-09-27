// Package mssql_profiler 实现模块 1：SQL Server XEvents 实时跟踪。
// 驱动：github.com/microsoft/go-mssqldb (纯 Go TDS 协议，零 CGO)。
package mssql_profiler

import (
	"context"
	"database/sql"
	"encoding/xml"
	"fmt"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"

	_ "github.com/microsoft/go-mssqldb" // 纯 Go MSSQL 驱动
)

const (
	// RingCapacity 是客户端无锁环形队列容量。
	RingCapacity = 50000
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
	// DispatchLatency 故意不在这里兜默认：它由轮询间隔推导（dispatchLatencyFor），
	// 而 0 是 SQL Server 的合法值「尽快派发」。原来那两条分支（<=0 给 3 秒、<1 秒夹到 1 秒）
	// 合起来的效果是：用户把间隔调到 100/200/500 毫秒，服务端照旧憋 3 秒才派事件——
	// 低档位看着就是假的。那条夹取也不是服务端的约束，只是为了护住 DDL 里的整除格式化。
	if !c.CaptureSQLText {
		c.CaptureSQLText = true
	}
	if !c.CaptureStatements {
		c.CaptureStatements = true
	}
	return c
}

// dispatchLatencyFor 给一个轮询间隔配上该用的 MAX_DISPATCH_LATENCY。
//
// 这两个值必须成对下发：事件在服务端**最多可以憋这么久**才落进 ring_buffer，客户端问得
// 再快，看到的仍是 latency 秒前的世界。SQL Server 只接受整秒，所以亚秒档统一落到 0
// （尽快派发）而不是 1 秒——留着「<1 秒 ⇒ 1 秒」那条夹取，等于让 100/200/500 毫秒三档
// 全都白设。
func dispatchLatencyFor(interval time.Duration) time.Duration {
	if interval < time.Second {
		return 0
	}
	return interval.Truncate(time.Second)
}

// EngineConfig 是 SQL Server 连接配置。Options 原样带着资产上登记的连接级参数
// （目前只有 SSL 那几个键），不带它的话「连接配了加密、跟踪却走明文」是一条
// 不报错的分叉——连接串必须与设置中心、SQL 查询共用同一份实现。
type EngineConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	Instance string
	Options  map[string]string
	// Interval 是轮询 ring_buffer 的间隔，来自设置项「监控采集间隔」。0 走默认档。
	// 与 Oracle 侧的 EngineConfig.Interval 同名同义，两个引擎共用同一份偏好值。
	Interval time.Duration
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
	// 与 Oracle 侧的构造函数同形：间隔缺省时回配置里的默认档，而不是就地写一个字面量。
	// 非要有个值是因为 ticker 拿到 0 会 panic。
	if cfg.Interval <= 0 {
		cfg.Interval = time.Duration(config.DefaultMonitorIntervalMS) * time.Millisecond
	}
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

// BuildDSN 生成 go-mssqldb 连接串。实例名之外的部分完全交给 config 那一处真值，
// 包括 SSL 键「未启用就整段省略」的规则。
func (e *Engine) BuildDSN() string {
	return config.MSSQLDSNWithInstance(config.ConnectionProfile{
		Host:     e.cfg.Host,
		Port:     e.cfg.Port,
		User:     e.cfg.User,
		Password: e.cfg.Password,
		Database: e.cfg.Database,
		Options:  e.cfg.Options,
	}, e.cfg.Instance)
}

// OpenConnection 打开一条纯 Go TDS 连接。
func (e *Engine) OpenConnection(ctx context.Context) (*sql.DB, error) {
	return sql.Open("sqlserver", e.BuildDSN())
}

// startSessionConfig 把会话设置与轮询间隔配成一对：MAX_DISPATCH_LATENCY 由 Interval
// 推导（见 dispatchLatencyFor），两者永远一起下发到同一条 CREATE EVENT SESSION。
//
// 抽成方法是因为 StartXEventSession 要先连真库、闸门进不去，而「只改了客户端 ticker、
// 服务端照旧憋几秒才派事件」正是这一项最容易做歪的地方（§6.16.1）。
// 自己取锁：session 会在 StartXEventSession 的成功路径上被改写。
func (e *Engine) startSessionConfig() XEventSessionConfig {
	e.mu.Lock()
	defer e.mu.Unlock()
	cfg := e.session.withDefaults()
	cfg.DispatchLatency = dispatchLatencyFor(e.cfg.Interval)
	return cfg
}

// StartXEventSession 创建服务端临时 XEvent 会话：
// ring_buffer 内存目标 + sql_batch_completed / rpc_completed / xml_deadlock_report。
func (e *Engine) StartXEventSession(ctx context.Context) error {
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return nil
	}
	e.mu.Unlock()
	cfg := e.startSessionConfig()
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
	// 原来这里是 time.NewTicker(time.Second / RefreshFPS)——一个后端采集频率钉在 UI
	// 帧率常量上，等于 33 毫秒一询，而每询都把整个 ring_buffer 的 XML 全量读回。
	// e.cfg.Interval 在 NewEngine 里已经兜过默认档，这里不再判 0（ticker 拿到 0 会 panic）。
	ticker := time.NewTicker(e.cfg.Interval)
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
	// 采集跑在独立 goroutine 里：这里的任何 panic 都会带走整个应用，
	// 而 Oracle 侧的同位置早有 recover 兜底，MSSQL 是唯一的例外。
	defer func() {
		if recovered := recover(); recovered != nil {
			diagnostics.MSSQLf("poll.panic value=%v stack=%s", recovered, debug.Stack())
		}
	}()
	e.mu.Lock()
	db, sess := e.db, e.session
	e.mu.Unlock()
	if db == nil {
		return
	}
	name := sess.Name
	var events []TraceEvent
	if sess.Target == XEventTargetEventFile && sess.EventFilePath != "" {
		rows, err := db.QueryContext(ctx, `SELECT CAST(event_data AS nvarchar(max))
FROM sys.fn_xe_file_target_read_file(@p1, NULL, NULL, NULL)`, sess.EventFilePath)
		if err != nil {
			diagnostics.MSSQLf("poll.query_error path=%q error=%v", sess.EventFilePath, err)
			return
		}
		defer rows.Close()
		// fn_xe_file_target_read_file 是流式表值函数：.xel 被别的会话占用或
		// 网络盘抖动时 Next 会提前结束，不查 rows.Err() 就把残缺批次当完整批次
		// 推给界面，操作员看到的是一份「没有别的死锁」的假象。
		scanErrs := 0
		for rows.Next() {
			var raw string
			if err := rows.Scan(&raw); err != nil {
				scanErrs++
				continue
			}
			events = append(events, ParseRingBuffer("<RingBufferTarget>"+raw+"</RingBufferTarget>")...)
		}
		if err := rows.Err(); err != nil || scanErrs > 0 {
			// 残缺批次照常推送：下一轮会从头重读，去重表让补上的事件不重复出现。
			// 这里只负责把「这一批不完整」记进审计日志，不改变可见结果。
			diagnostics.MSSQLf("poll.stream_truncated path=%q events=%d scan_errors=%d error=%v",
				sess.EventFilePath, len(events), scanErrs, err)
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
		ev.Hostname = stripInvisible(fields["client_hostname"])
		ev.App = fields["client_app_name"]
		ev.Database = stripInvisible(fields["database_name"])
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
