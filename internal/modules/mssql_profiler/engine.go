// Package mssql_profiler 实现模块 1：SQL Server XEvents 实时跟踪。
// 驱动：github.com/microsoft/go-mssqldb (纯 Go TDS 协议，零 CGO)。
package mssql_profiler

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"sync/atomic"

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
	EventClass string
	Status     string
	DurationMS float64
	CPU        int64
	Reads      int64
	Writes     int64
	SPID       int
	App        string
	Database   string
	Statement  string
}

// RingBuffer 是单生产者/单消费者无锁环形队列。
// 网络采集 goroutine 为唯一生产者，UI drain goroutine 为唯一消费者。
type RingBuffer struct {
	buf      []TraceEvent
	capacity uint64
	head     atomic.Uint64
	tail     atomic.Uint64
}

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
	r.buf[tail%r.capacity] = ev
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
	cfg  EngineConfig
	Ring *RingBuffer
}

// NewEngine 创建采集引擎与 50,000 条无锁环形队列。
func NewEngine(cfg EngineConfig) *Engine {
	return &Engine{cfg: cfg, Ring: NewRingBuffer(RingCapacity)}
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
	// TODO(Phase 4 联调): 在目标实例执行 CREATE EVENT SESSION 与 ALTER EVENT SESSION ... STATE=START。
	return nil
}
