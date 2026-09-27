// Package oracle_profiler implements Oracle session monitoring and targeted
// diagnostics without requiring an Oracle Client/OCI installation.
package oracle_profiler

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"

	_ "github.com/sijms/go-ora/v2"
)

type EngineConfig struct {
	Host     string
	Port     int
	Service  string
	User     string
	Password string
	SID      string
	Program  string
	Interval time.Duration
}

type Engine struct {
	cfg           EngineConfig
	mu            sync.RWMutex
	conn          *sql.DB
	stopCh        chan struct{}
	stopOnce      sync.Once
	stopDone      chan struct{}
	pollerStarted chan struct{}
	startOnce     sync.Once
	pollerOnce    sync.Once
	calls         sync.WaitGroup
	closed        bool
	selfInstID    int
	selfSID       int
	selfSerial    int
	selfMachine   string
	visLimited    int32 // 原子标志：GV$SESSION 无可见会话而 GV$SQL 大量存在（目录权限缺失）
	useV          int32 // 原子标志：无 GV$ 权限时自动降级使用 V$ 视图（单实例）
	onRows        func([]SessionRow)
	onErr         func(error)
}

// UseV 报告当前是否以 V$ 视图轮询（无 GV$ 权限时的自动降级）。
func (e *Engine) UseV() bool { return atomic.LoadInt32(&e.useV) == 1 }

func (e *Engine) setUseV(v bool) {
	if v {
		atomic.StoreInt32(&e.useV, 1)
	} else {
		atomic.StoreInt32(&e.useV, 0)
	}
}

// ProbePrivileges 探测目录权限：分别试读 GV$SESSION 与 V$SESSION 各一行。
// gvOK 表示拥有 GV$（RAC 全局）权限；vOK 表示至少拥有 V$（单实例）权限。
func (e *Engine) ProbePrivileges(ctx context.Context) (gvOK, vOK bool) {
	db, ok := e.acquireDB()
	if !ok {
		return false, false
	}
	defer e.releaseDB()
	var one int
	if err := db.QueryRowContext(ctx, "SELECT 1 FROM gv$session WHERE ROWNUM = 1").Scan(&one); err == nil {
		gvOK = true
	}
	if err := db.QueryRowContext(ctx, "SELECT 1 FROM v$session WHERE ROWNUM = 1").Scan(&one); err == nil {
		vOK = true
	}
	diagnostics.Oraclef("engine.probe_privileges gv=%t v=%t", gvOK, vOK)
	return gvOK, vOK
}

func NewEngine(cfg EngineConfig) *Engine {
	if cfg.Port == 0 {
		cfg.Port = 1521
	}
	if cfg.Interval <= 0 {
		// 默认档只有 config.DefaultMonitorIntervalMS 一处真值：写死字面量的话，
		// 设置里改默认档时这边会悄悄留在旧值上（SQL 跟踪那侧已经是这个写法）。
		cfg.Interval = time.Duration(config.DefaultMonitorIntervalMS) * time.Millisecond
	}
	return &Engine{cfg: cfg, stopCh: make(chan struct{}), stopDone: make(chan struct{}), pollerStarted: make(chan struct{})}
}

func (e *Engine) BuildDSN() string {
	u := &url.URL{Scheme: "oracle"}
	host := e.cfg.Host
	if e.cfg.Port != 0 {
		host = fmt.Sprintf("%s:%d", host, e.cfg.Port)
	}
	u.Host = host
	u.Path = strings.TrimPrefix(e.cfg.Service, "/")
	if e.cfg.User != "" {
		u.User = url.UserPassword(e.cfg.User, e.cfg.Password)
	}
	q := url.Values{}
	program := e.cfg.Program
	if program == "" {
		program = config.InternalOracleProgramName
	}
	q.Set("PROGRAM", program)
	if e.cfg.SID != "" {
		q.Set("SID", e.cfg.SID)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func (e *Engine) Open(ctx context.Context) error {
	diagnostics.Oraclef("engine.open.begin host=%q port=%d service=%q sid=%q program=%q", e.cfg.Host, e.cfg.Port, e.cfg.Service, e.cfg.SID, e.cfg.Program)
	conn, err := sql.Open("oracle", e.BuildDSN())
	if err != nil {
		diagnostics.Oraclef("engine.open.sql_open_error error=%q", err.Error())
		return err
	}
	// Keep one physical Oracle session.  Besides reducing session churn this
	// makes the SID captured below the same SID used by the polling queries,
	// which is important when filtering the profiler's own activity.
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	conn.SetConnMaxIdleTime(2 * time.Minute)
	if err := conn.PingContext(ctx); err != nil {
		diagnostics.Oraclef("engine.open.ping_error error=%q dsn=%q", err.Error(), redactDSN(e.BuildDSN()))
		_ = conn.Close()
		return err
	}
	e.mu.Lock()
	e.conn = conn
	e.closed = false
	e.mu.Unlock()
	// Mark the physical session explicitly. PROGRAM is driver/listener
	// dependent, while MODULE/ACTION are stable values visible in GV$SESSION.
	if _, err := conn.ExecContext(ctx, `BEGIN DBMS_APPLICATION_INFO.SET_MODULE(:1, :2); END;`, config.InternalOracleProgramName, "oracle-profiler"); err != nil {
		diagnostics.Oraclef("self_session.set_module_error error=%q", err.Error())
	}
	e.loadSelfSession(ctx)
	diagnostics.Oraclef("engine.open.done dsn=%q", redactDSN(e.BuildDSN()))
	return nil
}

func (e *Engine) loadSelfSession(ctx context.Context) {
	db := e.db()
	if db == nil {
		return
	}
	var inst, sid, serial sql.NullInt64
	var machine sql.NullString
	err := db.QueryRowContext(ctx, `SELECT inst_id, sid, serial#, machine FROM gv$session WHERE sid = TO_NUMBER(SYS_CONTEXT('USERENV','SID')) AND ROWNUM = 1`).Scan(&inst, &sid, &serial, &machine)
	if err != nil {
		diagnostics.Oraclef("self_session.lookup_error error=%q", err.Error())
		return
	}
	e.selfInstID, e.selfSID, e.selfSerial = int(inst.Int64), int(sid.Int64), int(serial.Int64)
	e.selfMachine = machine.String
	diagnostics.Oraclef("self_session.loaded inst_id=%d sid=%d serial=%d machine=%q", e.selfInstID, e.selfSID, e.selfSerial, e.selfMachine)
}

// PollerDone is useful to callers that need to observe orderly shutdown in
// tests or diagnostics without touching internal synchronization.
func (e *Engine) PollerDone() <-chan struct{} { return e.stopDone }

func (e *Engine) Close() error {
	diagnostics.Oraclef("engine.close.begin")
	e.Stop()
	// Stop only guarantees that the periodic poller exited. A manual refresh
	// can still be inside database/sql, so wait for every in-flight operation
	// before closing the physical connection.
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()
	e.calls.Wait()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.conn == nil {
		return nil
	}
	err := e.conn.Close()
	e.conn = nil
	diagnostics.Oraclef("engine.close.done error=%v", err)
	return err
}

func (e *Engine) acquireDB() (*sql.DB, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.conn == nil || e.closed {
		return nil, false
	}
	e.calls.Add(1)
	return e.conn, true
}

func (e *Engine) releaseDB() { e.calls.Done() }

func (e *Engine) SetHandlers(onRows func([]SessionRow), onErr func(error)) {
	e.onRows, e.onErr = onRows, onErr
}
func (e *Engine) db() *sql.DB { e.mu.RLock(); defer e.mu.RUnlock(); return e.conn }

// sessionVisibilityLimited 判定「会话视图不可见」：主查询（GV$SESSION）
// 一行未得而最近 SQL 缓存仍有可观行数。生产上几乎总是账号缺少
// SYS.GV_$SESSION / V_$SESSION 的 SELECT 权限（GV$SQL 却单独授过）。
func sessionVisibilityLimited(primaryRows, recentRows int) bool {
	return primaryRows == 0 && recentRows > 20
}

// SessionVisibilityLimited 报告是否已判定会话视图不可见。
// 此时机器名/程序名/SID 归因全部缺失，「本机」过滤退化为仅放行
// 无机器名的 SQL 缓存行，无法区分本机与远端程序。
func (e *Engine) SessionVisibilityLimited() bool {
	return atomic.LoadInt32(&e.visLimited) == 1
}

// markVisibilityLimited 首次判定受限时置位并写一条带修复建议的诊断日志。
func (e *Engine) markVisibilityLimited(recentRows int, host string) {
	if !atomic.CompareAndSwapInt32(&e.visLimited, 0, 1) {
		return
	}
	diagnostics.Oraclef("poll.session_visibility_limited gv_session_rows=0 recent_rows=%d host=%q hint=%q",
		recentRows, host,
		"请 DBA 执行 GRANT SELECT ON SYS.GV_$SESSION 与 SYS.V_$SESSION TO 本账号（或 GRANT SELECT_CATALOG_ROLE）；否则无法识别机器名/程序名/SID，本机跟踪不可用")
}

func (e *Engine) PollSessions(ctx context.Context, localOnly bool) ([]SessionRow, error) {
	started := time.Now()
	db, ok := e.acquireDB()
	if !ok {
		diagnostics.Oraclef("poll.error reason=connection_closed")
		return nil, fmt.Errorf("oracle connection is not open")
	}
	defer e.releaseDB()
	host, _ := os.Hostname()
	diagnostics.Oraclef("poll.begin local_only=%t host=%q use_v=%t", localOnly, host, e.UseV())
	where := "1=1"
	args := make([]any, 0, 1)
	selfBind := fmt.Sprintf(":%d", len(args)+1)
	args = append(args, config.InternalOracleProgramName)
	where += " AND UPPER(NVL(s.program, '')) NOT LIKE UPPER(" + selfBind + ") || '%'"
	// Some Oracle listeners/drivers normalize PROGRAM and expose the
	// executable name instead.  MODULE/ACTION are also set by the driver or
	// deployment wrapper, so exclude the internal marker in all three fields.
	moduleBind := fmt.Sprintf(":%d", len(args)+1)
	actionBind := fmt.Sprintf(":%d", len(args)+2)
	args = append(args, config.InternalOracleProgramName, config.InternalOracleProgramName)
	where += " AND UPPER(NVL(s.module, '')) NOT LIKE UPPER(" + moduleBind + ") || '%'"
	where += " AND UPPER(NVL(s.action, '')) NOT LIKE UPPER(" + actionBind + ") || '%'"
	if e.selfSID > 0 {
		sidBind := fmt.Sprintf(":%d", len(args)+1)
		args = append(args, e.selfSID)
		where += " AND s.sid <> " + sidBind
	}
	// 方案 A 权限自动降级：无 GV$ 权限时自动改用 V$ 视图（单实例足够）。
	buildQuery := func() string {
		sessTable, sqlTable := "gv$session", "gv$sql"
		instSel, joinInst := "s.inst_id", "q.inst_id = s.inst_id AND "
		if e.UseV() {
			sessTable, sqlTable = "v$session", "v$sql"
			instSel, joinInst = "0 AS inst_id", ""
		}
		return `SELECT ` + instSel + `, s.sid, s.serial#, s.status, s.username, s.machine,
       s.program, s.module, s.action, s.service_name, s.event, s.wait_class,
       s.state, s.seconds_in_wait, s.blocking_instance, s.blocking_session,
       s.sql_id, s.sql_child_number, s.last_call_et, s.sql_exec_start,
       q.cpu_time, q.elapsed_time, q.buffer_gets, q.disk_reads,
       q.rows_processed, q.plan_hash_value, q.sql_fulltext
  FROM ` + sessTable + ` s
  LEFT JOIN ` + sqlTable + ` q ON ` + joinInst + `q.sql_id = s.sql_id
                     AND q.child_number = NVL(s.sql_child_number, 0)
 WHERE ` + where + ` AND s.type = 'USER'
 ORDER BY 1, 2`
	}
	rows, err := db.QueryContext(ctx, buildQuery(), args...)
	if err != nil {
		diagnostics.Oraclef("poll.primary_error local_only=%t elapsed_ms=%d error=%q", localOnly, time.Since(started).Milliseconds(), err.Error())
		if !e.UseV() {
			// GV$ 不可读（通常 ORA-00942 目录权限缺失）：自动降级 V$ 重试一次。
			e.setUseV(true)
			diagnostics.Oraclef("poll.degrade_v$ retry=true")
			rows, err = db.QueryContext(ctx, buildQuery(), args...)
		}
		if err != nil {
			return e.pollSessionsFallback(ctx, localOnly, host)
		}
	}
	defer rows.Close()
	result, scanErr := scanSessions(rows)
	diagnostics.Oraclef("poll.scan local_only=%t rows=%d error=%v", localOnly, len(result), scanErr)
	if scanErr != nil {
		return nil, scanErr
	}
	primaryRows := len(result)
	result = e.removeSelfSessions(result)
	// GV$SESSION only exposes the statement currently running. Fast SQL can
	// finish between two 500 ms polls, so also read the recent SQL cache.
	if !localOnly || host != "" {
		recent, recentErr := e.pollRecentSQL(ctx, false, host)
		if recentErr != nil {
			diagnostics.Oraclef("poll.recent_error error=%q", recentErr.Error())
		} else {
			if sessionVisibilityLimited(primaryRows, len(recent)) {
				e.markVisibilityLimited(len(recent), host)
			}
			seen := make(map[string]struct{}, len(result))
			for _, row := range result {
				if row.SQLID != "" {
					seen[row.SQLID] = struct{}{}
				}
			}
			for _, row := range recent {
				if _, ok := seen[row.SQLID]; ok && row.SID != 0 {
					continue
				}
				result = append(result, row)
			}
			diagnostics.Oraclef("poll.recent_done rows=%d total=%d", len(recent), len(result))
		}
	}
	if localOnly {
		before := len(result)
		result = filterLocalRows(result, append(localMachineAliases(host), e.selfMachine)...)
		diagnostics.Oraclef("poll.local_filter host=%q self_machine=%q before=%d after=%d", host, e.selfMachine, before, len(result))
	}
	diagnostics.Oraclef("poll.done local_only=%t rows=%d elapsed_ms=%d error=%v", localOnly, len(result), time.Since(started).Milliseconds(), scanErr)
	return result, scanErr
}

func (e *Engine) pollRecentSQL(ctx context.Context, localOnly bool, host string) ([]SessionRow, error) {
	db, ok := e.acquireDB()
	if !ok {
		return nil, fmt.Errorf("oracle connection is not open")
	}
	defer e.releaseDB()
	started := time.Now()
	where := `q.last_active_time >= SYSDATE - (15 / 86400)
   AND q.sql_id IS NOT NULL
   AND (s.program IS NULL OR UPPER(s.program) NOT LIKE UPPER(:1) || '%')
   AND (s.module IS NULL OR UPPER(s.module) NOT LIKE UPPER(:2) || '%')
   AND (s.action IS NULL OR UPPER(s.action) NOT LIKE UPPER(:3) || '%')`
	args := []any{config.InternalOracleProgramName, config.InternalOracleProgramName, config.InternalOracleProgramName}
	sqlTable, sessTable := "gv$sql", "gv$session"
	instSel, joinInst := "q.inst_id", "s.inst_id = q.inst_id AND "
	if e.UseV() {
		sqlTable, sessTable = "v$sql", "v$session"
		instSel, joinInst = "0 AS inst_id", ""
	}
	q := `SELECT ` + instSel + `,
       NVL(s.sid, 0), NVL(s.serial#, 0), NVL(s.status, 'INACTIVE'),
       NVL(s.username, q.parsing_schema_name), NVL(s.machine, ''),
       NVL(s.program, ''), NVL(s.module, ''), NVL(s.action, ''),
       NVL(s.service_name, ''), NVL(s.event, ''), NVL(s.wait_class, ''),
       NVL(s.state, ''), NVL(s.seconds_in_wait, 0),
       NVL(s.blocking_instance, 0), NVL(s.blocking_session, 0),
       q.sql_id, q.child_number, q.last_active_time,
       q.cpu_time, q.elapsed_time, q.buffer_gets, q.disk_reads,
       q.rows_processed, q.plan_hash_value, q.sql_fulltext
  FROM ` + sqlTable + ` q
  LEFT JOIN ` + sessTable + ` s ON ` + joinInst + `
                         (s.sql_id = q.sql_id OR s.prev_sql_id = q.sql_id)
 WHERE ` + where + `
    ORDER BY q.last_active_time DESC`
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]SessionRow, 0, 32)
	seen := make(map[string]struct{})
	for rows.Next() {
		var r SessionRow
		var status, username, machine, program, module, action, service, eventName, waitClass, state, sqlID, sqlText sql.NullString
		var seconds sql.NullFloat64
		var sid, serial, blockingInst, blockingSID, child sql.NullInt64
		var lastActive sql.NullTime
		var cpuUS, elapsedUS, bufferGets, diskReads, rowsProcessed, planHash sql.NullInt64
		if err := rows.Scan(&r.InstID, &sid, &serial, &status, &username, &machine, &program, &module, &action, &service, &eventName, &waitClass, &state, &seconds, &blockingInst, &blockingSID, &sqlID, &child, &lastActive, &cpuUS, &elapsedUS, &bufferGets, &diskReads, &rowsProcessed, &planHash, &sqlText); err != nil {
			return nil, err
		}
		r.SID, r.Serial = int(sid.Int64), int(serial.Int64)
		r.Status = status.String
		if r.Status == "" || r.Status == "INACTIVE" {
			r.Status = "COMPLETED"
		}
		r.Username, r.Machine, r.Program = username.String, machine.String, program.String
		r.Module, r.Action, r.ServiceName = module.String, action.String, service.String
		r.WaitEvent, r.WaitClass, r.State = eventName.String, waitClass.String, state.String
		r.SecondsInWait = seconds.Float64
		r.BlockingInstance, r.BlockingSID = int(blockingInst.Int64), int(blockingSID.Int64)
		r.SQLID, r.ChildNumber, r.SQLText = sqlID.String, int(child.Int64), sqlText.String
		r.LastActiveTime = lastActive.Time
		if cpuUS.Valid {
			r.CPUUS = cpuUS.Int64
		}
		if elapsedUS.Valid {
			r.ElapsedUS = elapsedUS.Int64
			r.LastCallET = elapsedUS.Int64 / 1000000
		}
		if bufferGets.Valid {
			r.BufferGets = bufferGets.Int64
		}
		if diskReads.Valid {
			r.DiskReads = diskReads.Int64
		}
		if rowsProcessed.Valid {
			r.RowsProcessed = rowsProcessed.Int64
		}
		if planHash.Valid {
			r.PlanHashValue = planHash.Int64
		}
		if r.SQLID == "" {
			continue
		}
		r.SyntheticKey = fmt.Sprintf("sql:%d:%s:%d", r.InstID, r.SQLID, r.ChildNumber)
		if _, exists := seen[r.SyntheticKey]; exists {
			continue
		}
		seen[r.SyntheticKey] = struct{}{}
		if e.isSelfRow(r) {
			continue
		}
		result = append(result, r)
	}
	diagnostics.Oraclef("poll.recent_query elapsed_ms=%d rows=%d", time.Since(started).Milliseconds(), len(result))
	return result, rows.Err()
}

func (e *Engine) pollSessionsFallback(ctx context.Context, localOnly bool, host string) ([]SessionRow, error) {
	db, ok := e.acquireDB()
	if !ok {
		return nil, fmt.Errorf("oracle connection is not open")
	}
	defer e.releaseDB()
	where := "s.type = 'USER'"
	args := make([]any, 0, 1)
	selfBind := fmt.Sprintf(":%d", len(args)+1)
	args = append(args, config.InternalOracleProgramName)
	where += " AND UPPER(NVL(s.program, '')) NOT LIKE UPPER(" + selfBind + ") || '%'"
	moduleBind := fmt.Sprintf(":%d", len(args)+1)
	actionBind := fmt.Sprintf(":%d", len(args)+2)
	args = append(args, config.InternalOracleProgramName, config.InternalOracleProgramName)
	where += " AND UPPER(NVL(s.module, '')) NOT LIKE UPPER(" + moduleBind + ") || '%'"
	where += " AND UPPER(NVL(s.action, '')) NOT LIKE UPPER(" + actionBind + ") || '%'"
	if e.selfSID > 0 {
		sidBind := fmt.Sprintf(":%d", len(args)+1)
		args = append(args, e.selfSID)
		where += " AND s.sid <> " + sidBind
	}
	rows, err := db.QueryContext(ctx, `SELECT s.sid, s.serial#, s.status, s.username, s.machine, s.program,
       s.module, s.action, s.service_name, s.event, s.wait_class, s.state,
       s.seconds_in_wait, s.blocking_session, s.sql_id, s.sql_child_number, s.last_call_et
  FROM v$session s WHERE `+where+` ORDER BY s.sid`, args...)
	if err != nil {
		diagnostics.Oraclef("poll.fallback_error error=%q", err.Error())
		return nil, err
	}
	defer rows.Close()
	result := make([]SessionRow, 0)
	for rows.Next() {
		var r SessionRow
		var status string
		var username, machine, program, module, action, service, eventName, waitClass, state, sqlID, child, blocking sql.NullString
		var seconds, lastCall sql.NullFloat64
		if err := rows.Scan(&r.SID, &r.Serial, &status, &username, &machine, &program, &module, &action, &service, &eventName, &waitClass, &state, &seconds, &blocking, &sqlID, &child, &lastCall); err != nil {
			return nil, err
		}
		r.Status, r.Username, r.Machine, r.Program = status, username.String, machine.String, program.String
		r.Module, r.Action, r.ServiceName, r.WaitEvent, r.WaitClass, r.State = module.String, action.String, service.String, eventName.String, waitClass.String, state.String
		r.SecondsInWait, r.LastCallET, r.SQLID = seconds.Float64, int64(lastCall.Float64), sqlID.String
		if child.Valid {
			_, _ = fmt.Sscan(child.String, &r.ChildNumber)
		}
		if blocking.Valid {
			_, _ = fmt.Sscan(blocking.String, &r.BlockingSID)
		}
		result = append(result, r)
	}
	return e.removeSelfSessions(result), rows.Err()
}

func filterLocalRows(rows []SessionRow, aliases ...string) []SessionRow {
	allowed := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		if strings.TrimSpace(alias) != "" {
			allowed = append(allowed, alias)
		}
	}
	if len(allowed) == 0 {
		return rows
	}
	out := rows[:0]
	for _, row := range rows {
		// SQL-cache rows may not have a live GV$SESSION record. Keep these
		// unknown-source rows visible; they cannot be classified as remote.
		if row.Machine == "" || sameMachineAny(row.Machine, allowed) {
			out = append(out, row)
		}
	}
	return out
}

func oracleMachinePredicate(column, bind string) string {
	value := "LOWER(NVL(" + column + ", ''))"
	host := "LOWER(" + bind + ")"
	return "(" + value + " = " + host + " OR " + value + " LIKE " + host + " || '.%' OR " + value + " LIKE '%.' || " + host + ")"
}

func (e *Engine) removeSelfSessions(rows []SessionRow) []SessionRow {
	if len(rows) == 0 {
		return rows
	}
	out := rows[:0]
	removed := 0
	for _, row := range rows {
		self := e.isSelfRow(row)
		if self {
			removed++
			continue
		}
		out = append(out, row)
	}
	if removed > 0 {
		diagnostics.Oraclef("poll.self_filtered rows=%d", removed)
	}
	return out
}

func (e *Engine) isSelfRow(row SessionRow) bool {
	marker := strings.ToUpper(config.InternalOracleProgramName)
	if e.selfSID > 0 && row.SID == e.selfSID && (e.selfInstID == 0 || row.InstID == e.selfInstID) {
		return true
	}
	for _, value := range []string{row.Program, row.Module, row.Action} {
		if strings.Contains(strings.ToUpper(value), marker) {
			return true
		}
	}
	sqlText := strings.ToUpper(row.SQLText)
	// Last-resort defense for installations where V$SESSION.PROGRAM is
	// rewritten by a proxy and the current SID cannot be resolved.
	// V$ 降级模式下轮询语句引用的是 V$ 视图，同样需要拦截。
	return strings.Contains(sqlText, "GV$SESSION") ||
		strings.Contains(sqlText, "GV$SQL") ||
		strings.Contains(sqlText, "V$SESSION") ||
		strings.Contains(sqlText, "V$SQL") ||
		strings.Contains(sqlText, "DBMS_APPLICATION_INFO.SET_MODULE")
}

func scanSessions(rows *sql.Rows) ([]SessionRow, error) {
	result := make([]SessionRow, 0)
	for rows.Next() {
		var r SessionRow
		var status, username, machine, program, module, action, service, eventName, waitClass, state, sqlID, sqlText sql.NullString
		var seconds, lastCall sql.NullFloat64
		var blockingInst, blockingSID, child sql.NullInt64
		var cpuUS, elapsedUS, bufferGets, diskReads, rowsProcessed, planHash sql.NullInt64
		var execStart sql.NullTime
		if err := rows.Scan(&r.InstID, &r.SID, &r.Serial, &status, &username, &machine, &program, &module, &action, &service, &eventName, &waitClass, &state, &seconds, &blockingInst, &blockingSID, &sqlID, &child, &lastCall, &execStart, &cpuUS, &elapsedUS, &bufferGets, &diskReads, &rowsProcessed, &planHash, &sqlText); err != nil {
			return nil, err
		}
		r.Status, r.Username, r.Machine, r.Program = status.String, username.String, machine.String, program.String
		r.Module, r.Action, r.ServiceName = module.String, action.String, service.String
		r.WaitEvent, r.WaitClass, r.State, r.SQLID, r.SQLText = eventName.String, waitClass.String, state.String, sqlID.String, sqlText.String
		r.SecondsInWait, r.LastCallET = seconds.Float64, int64(lastCall.Float64)
		r.BlockingInstance, r.BlockingSID, r.ChildNumber = int(blockingInst.Int64), int(blockingSID.Int64), int(child.Int64)
		if cpuUS.Valid {
			r.CPUUS = cpuUS.Int64
		}
		if elapsedUS.Valid {
			r.ElapsedUS = elapsedUS.Int64
		}
		if bufferGets.Valid {
			r.BufferGets = bufferGets.Int64
		}
		if diskReads.Valid {
			r.DiskReads = diskReads.Int64
		}
		if rowsProcessed.Valid {
			r.RowsProcessed = rowsProcessed.Int64
		}
		if planHash.Valid {
			r.PlanHashValue = planHash.Int64
		}
		if execStart.Valid {
			r.SQLExecStart = execStart.Time
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func (e *Engine) StartPolling(ctx context.Context, sink chan<- []SessionRow, localOnly bool) {
	e.pollerOnce.Do(func() {
		e.startOnce.Do(func() { close(e.pollerStarted) })
		go func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					diagnostics.Oraclef("poller.panic value=%v stack=%s", recovered, debug.Stack())
				}
			}()
			defer close(e.stopDone)
			// interval 只取一次：取证日志里的 interval_ms= 和下面 ticker 用的必须是
			// 同一个表达式，否则闸门验的是一个值、轮询跑的是另一个值。
			interval := e.cfg.Interval
			diagnostics.Oraclef("poller.start interval_ms=%d local_only=%t goroutines=%d", interval.Milliseconds(), localOnly, runtime.NumGoroutine())
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					diagnostics.Oraclef("poller.stop reason=context_done")
					return
				case <-e.stopCh:
					diagnostics.Oraclef("poller.stop reason=stop_requested")
					return
				case <-ticker.C:
					rows, err := e.PollSessions(ctx, localOnly)
					if err != nil {
						if e.onErr != nil {
							func() {
								defer func() {
									if r := recover(); r != nil {
										diagnostics.Oraclef("handler.error_panic value=%v stack=%s", r, debug.Stack())
									}
								}()
								e.onErr(err)
							}()
						}
						continue
					}
					if e.onRows != nil {
						func() {
							defer func() {
								if r := recover(); r != nil {
									diagnostics.Oraclef("handler.rows_panic value=%v stack=%s", r, debug.Stack())
								}
							}()
							e.onRows(rows)
						}()
					}
					select {
					case sink <- rows:
					default:
					}
				}
			}
		}()
	})
}

func (e *Engine) Stop() {
	e.stopOnce.Do(func() { close(e.stopCh) })
	select {
	case <-e.pollerStarted:
	default:
		return
	}
	select {
	case <-e.stopDone:
		diagnostics.Oraclef("poller.stop.wait_done")
	case <-time.After(3 * time.Second):
		diagnostics.Oraclef("poller.stop.wait_timeout")
	}
}

func redactDSN(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		return "<invalid dsn>"
	}
	if u.User != nil {
		if user := u.User.Username(); user != "" {
			u.User = url.User(user)
		}
	}
	return u.String()
}

func (e *Engine) KillSession(ctx context.Context, instID, sid, serial int, immediate bool) error {
	db := e.db()
	if db == nil {
		return fmt.Errorf("oracle connection is not open")
	}
	sqlText := fmt.Sprintf("ALTER SYSTEM KILL SESSION '%d,%d'", sid, serial)
	if instID > 0 {
		sqlText = fmt.Sprintf("ALTER SYSTEM KILL SESSION '%d,%d,@%d'", sid, serial, instID)
	}
	if immediate {
		sqlText += " IMMEDIATE"
	}
	_, err := db.ExecContext(ctx, sqlText)
	return err
}

func (e *Engine) SetSessionTrace(ctx context.Context, instID, sid, serial int, enable, waits, binds bool) error {
	db := e.db()
	if db == nil {
		return fmt.Errorf("oracle connection is not open")
	}
	if enable {
		w, b := "FALSE", "FALSE"
		if waits {
			w = "TRUE"
		}
		if binds {
			b = "TRUE"
		}
		stmt := fmt.Sprintf("BEGIN DBMS_MONITOR.SESSION_TRACE_ENABLE(:1, :2, %s, %s); END;", w, b)
		_, err := db.ExecContext(ctx, stmt, sid, serial)
		return err
	}
	_, err := db.ExecContext(ctx, `BEGIN DBMS_MONITOR.SESSION_TRACE_DISABLE(:1, :2); END;`, sid, serial)
	return err
}

func (e *Engine) Set10046Trace(ctx context.Context, sid, serial int, enable bool) error {
	return e.SetSessionTrace(ctx, 0, sid, serial, enable, true, false)
}

func (e *Engine) DisplayCursor(ctx context.Context, sqlID string, child int) (string, error) {
	db := e.db()
	if db == nil {
		return "", fmt.Errorf("oracle connection is not open")
	}
	rows, err := db.QueryContext(ctx, `SELECT plan_table_output FROM TABLE(DBMS_XPLAN.DISPLAY_CURSOR(:1, :2, 'ALLSTATS LAST +PEEKED_BINDS'))`, sqlID, child)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return "", err
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String(), rows.Err()
}

func (e *Engine) CurrentSQLText(ctx context.Context, sqlID string) (string, error) {
	db := e.db()
	if db == nil {
		return "", fmt.Errorf("oracle connection is not open")
	}
	var text sql.NullString
	err := db.QueryRowContext(ctx, `SELECT SQL_FULLTEXT FROM V$SQL WHERE SQL_ID = :1 AND ROWNUM = 1`, sqlID).Scan(&text)
	return text.String, err
}
