// Package oracle_profiler 实现模块 2：Oracle 动态视图与会话性能。
// 驱动：github.com/sijms/go-ora/v2 (纯 Go，免除 Oracle Client / OCI 依赖)。
package oracle_profiler

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"time"

	_ "github.com/sijms/go-ora/v2"
)

// SessionRow 对应 V$SESSION 轮询结果。
type SessionRow struct {
	SID           int
	Serial        int
	Status        string
	Username      string
	Machine       string
	Program       string
	WaitEvent     string
	SecondsInWait float64
	BlockingSID   int
	SQLID         string
}

// EngineConfig 是 Oracle 连接配置。
type EngineConfig struct {
	Host     string
	Port     int
	Service  string
	User     string
	Password string
}

// Engine 是 Oracle 会话轮询引擎。
type Engine struct {
	cfg    EngineConfig
	conn   *sql.DB
	stopCh chan struct{}
}

// NewEngine 创建引擎并自动确定本机 hostname，用于默认 machine 过滤。
func NewEngine(cfg EngineConfig) *Engine {
	return &Engine{cfg: cfg, stopCh: make(chan struct{})}
}

// BuildDSN 生成 go-ora 纯 Go 连接串。
func (e *Engine) BuildDSN() string {
	u := &url.URL{Scheme: "oracle"}
	host := e.cfg.Host
	if e.cfg.Port != 0 {
		host = fmt.Sprintf("%s:%d", host, e.cfg.Port)
	}
	if e.cfg.User != "" {
		u.User = url.UserPassword(e.cfg.User, e.cfg.Password)
	}
	u.Host = host
	u.Path = e.cfg.Service
	return u.String()
}

// Open 打开纯 Go Oracle 连接。
func (e *Engine) Open(ctx context.Context) error {
	conn, err := sql.Open("oracle", e.BuildDSN())
	if err != nil {
		return err
	}
	e.conn = conn
	return nil
}

// Close 释放连接。
func (e *Engine) Close() error {
	if e.conn != nil {
		return e.conn.Close()
	}
	return nil
}

// PollSessions 查询 V$SESSION 与关联动态视图。
// 默认 WHERE machine = 本机主机名，localOnly=false 时切换全局全库监听。
func (e *Engine) PollSessions(ctx context.Context, localOnly bool) ([]SessionRow, error) {
	host, _ := os.Hostname()
	where := "1=1"
	args := []any{}
	if localOnly && host != "" {
		where = "s.machine = :1"
		args = append(args, host)
	}
	q := `
SELECT s.sid, s.serial#, s.status, s.username, s.machine, s.program,
       s.event, s.seconds_in_wait, s.blocking_session, s.sql_id
  FROM v$session s
 WHERE ` + where + `
 ORDER BY s.sid`
	rows, err := e.conn.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SessionRow
	for rows.Next() {
		var r SessionRow
		var blocking sql.NullInt64
		var wait sql.NullFloat64
		if err := rows.Scan(&r.SID, &r.Serial, &r.Status, &r.Username, &r.Machine, &r.Program, &r.WaitEvent, &wait, &blocking, &r.SQLID); err != nil {
			return nil, err
		}
		r.BlockingSID = int(blocking.Int64)
		r.SecondsInWait = wait.Float64
		out = append(out, r)
	}
	return out, rows.Err()
}

// StartPolling 启动 1 秒轮询 goroutine，结果写入 sink 通道。
func (e *Engine) StartPolling(ctx context.Context, sink chan<- []SessionRow, localOnly bool) {
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-e.stopCh:
				return
			case <-t.C:
				if e.conn == nil {
					continue
				}
				rows, err := e.PollSessions(ctx, localOnly)
				if err != nil {
					continue
				}
				select {
				case sink <- rows:
				default:
				}
			}
		}
	}()
}

// Stop 停止轮询。
func (e *Engine) Stop() {
	select {
	case <-e.stopCh:
	default:
		close(e.stopCh)
	}
}

// KillSession 执行 ALTER SYSTEM KILL SESSION。
func (e *Engine) KillSession(ctx context.Context, sid, serial int, immediate bool) error {
	sqlText := fmt.Sprintf("ALTER SYSTEM KILL SESSION '%d,%d'", sid, serial)
	if immediate {
		sqlText += " IMMEDIATE"
	}
	_, err := e.conn.ExecContext(ctx, sqlText)
	return err
}

// Set10046Trace 开启或关闭指定会话的 10046 Trace。
func (e *Engine) Set10046Trace(ctx context.Context, sid, serial int, enable bool) error {
	level := "0"
	if enable {
		level = "12"
	}
	_, err := e.conn.ExecContext(ctx,
		"BEGIN sys.dbms_system.set_ev(?, ?, 10046, ?, ''); END;",
		sid, serial, level,
	)
	return err
}
