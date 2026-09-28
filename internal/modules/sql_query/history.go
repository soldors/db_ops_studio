package sql_query

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/db"
	"db_ops_studio/internal/diagnostics"
)

// 查询历史（§6.20 表第 10 行＝路线 #10）。
//
// `internal/db/history.go` 那份 SQLite 引擎在树里放了很久，但**零生产调用点**
// （本文档第二节技术栈表那句「有库无接线」、§6.15 的「没在关的东西」都记着它）。
// 这一批把它接上，只做一件最小的实事：**每次在查询页签里执行完一条脚本，落一行**。
//
// 三条口径先写在脸上：
//  1. **落的是编辑器里那段脚本原文**（选区或全文），**不是**把参数值填进去之后的 SQL。
//     参数化的值按 §6.20.14 的隐私口径只活在页签内存里，一次都不落盘——历史库与它同一条规矩。
//  2. **写失败不打断执行**：查询成功就是成功，历史写不进去（磁盘满、库被别的实例锁住）
//     只记诊断日志，并在弹窗顶上把那句话显示出来。不能因为"记账失败"把一次成功的查询报成失败。
//  3. **退出时关库**：§6.15 那张表里「SQLite 历史库」原本记在"没在关的东西"里（死代码无所谓），
//     接上之后它必须进 Shutdown，否则 Windows 上会留一个占着 history.db 的句柄。

const (
	// queryHistoryLimit 是弹窗一次读回来的条数上限（也是弹窗列表的长度上限）。
	queryHistoryLimit = 200
	// queryHistoryStatementLimit 是落库语句的长度上限（rune）。超长的脚本截断并留标记：
	// 这个库是"找回我刚才那条查询"用的，不是脚本仓库——真长脚本应当存成模板（§6.19）。
	queryHistoryStatementLimit = 4000
	// queryHistoryPreviewRunes 是列表里那一行的预览长度。
	queryHistoryPreviewRunes = 96
)

// queryHistoryStore 是 history.db 的进程内单例。**懒打开**：一次查询都没跑过、
// 也没点开过历史弹窗的会话，不碰这个文件（也就不会在 APPDATA 里凭空建库）。
var queryHistoryStore struct {
	mu    sync.Mutex
	store *db.HistoryStore
	path  string
	err   string
}

// openQueryHistory 打开（必要时创建）历史库；失败时返回错误原文，并把它留在
// queryHistoryStore.err 里给界面看。第二次调用沿用第一次的结果，不反复重试。
func openQueryHistory() (*db.HistoryStore, string) {
	queryHistoryStore.mu.Lock()
	defer queryHistoryStore.mu.Unlock()
	if queryHistoryStore.store != nil {
		return queryHistoryStore.store, ""
	}
	if queryHistoryStore.err != "" {
		return nil, queryHistoryStore.err
	}
	path, err := config.FilePath(historyFileName)
	if err != nil {
		queryHistoryStore.err = err.Error()
		return nil, queryHistoryStore.err
	}
	store, err := db.OpenHistoryStore(path)
	if err != nil {
		queryHistoryStore.err = err.Error()
		diagnostics.Schemaf("sql_query.history.open.failed path=%q error=%v", path, err)
		return nil, queryHistoryStore.err
	}
	queryHistoryStore.store = store
	queryHistoryStore.path = path
	return store, ""
}

// historyFileName 是历史库的文件名（与配置、密钥同目录，见第〇节）。
const historyFileName = "history.db"

// queryHistoryLastError 交回最近一次历史库操作的错误原文（"" 表示一切正常）。
func queryHistoryLastError() string {
	queryHistoryStore.mu.Lock()
	defer queryHistoryStore.mu.Unlock()
	return queryHistoryStore.err
}

func setQueryHistoryError(message string) {
	queryHistoryStore.mu.Lock()
	defer queryHistoryStore.mu.Unlock()
	queryHistoryStore.err = message
}

// recordQueryHistory 记一次执行。statement 是编辑器里那段脚本原文。
//
// 这一函数在**执行协程**里调用（不是 UI 线程）：SQLite 写一行几毫秒，放在 UI 线程
// 上就是白掉一帧。它**自带开合**——写一行就关，不在进程里长期占着 history.db：
// **句柄开着的时间越短越好**（两份产物共用同一个库；Windows 上留一个开着的句柄还会让
// 临时目录删不掉——全量测试里正是这条：跑完查询的用例没等执行协程结束，残留的句柄
// 让 `t.TempDir` 清理报 "being used by another process"）。
// 读那一侧（弹窗）仍用单例，见 openQueryHistory。
func recordQueryHistory(connection, statement, status string, rows int64, duration time.Duration) {
	path, err := config.FilePath(historyFileName)
	if err != nil {
		setQueryHistoryError(err.Error())
		return
	}
	store, err := db.OpenHistoryStore(path)
	if err != nil {
		// 打不开多半是"目录已经没了"（收尾期落进来的写）或权限问题：记诊断 + 留给弹窗显示，
		// **不打断执行**（这条是 §6.20.19 的口径 2）。
		diagnostics.Schemaf("sql_query.history.open.failed path=%q error=%v", path, err)
		setQueryHistoryError(err.Error())
		return
	}
	entry := db.HistoryEntry{
		Kind:         db.KindSQLQuery,
		ConnectionID: connection,
		Statement:    truncateHistoryStatement(statement),
		Status:       status,
		RowsAffected: rows,
		DurationMs:   duration.Milliseconds(),
		CreatedAt:    time.Now(),
	}
	err = store.Insert(entry)
	_ = store.Close()
	if err != nil {
		diagnostics.Schemaf("sql_query.history.insert.failed connection=%q error=%v", connection, err)
		setQueryHistoryError(err.Error())
		return
	}
	setQueryHistoryError("")
}

// queryHistoryEntries 读最近 limit 条（UI 线程用它，但不在 UI 线程调用——见 openQueryHistory 的调用方）。
func queryHistoryEntries(limit int) ([]db.HistoryEntry, error) {
	store, openErr := openQueryHistory()
	if store == nil {
		return nil, fmt.Errorf("%s", openErr)
	}
	return store.Query(db.KindSQLQuery, limit)
}

// clearQueryHistory 清空查询历史。
func clearQueryHistory() error {
	store, openErr := openQueryHistory()
	if store == nil {
		return fmt.Errorf("%s", openErr)
	}
	_, err := store.Clear(db.KindSQLQuery)
	return err
}

// closeQueryHistory 由 Shutdown 调用：关掉句柄并允许下次重新打开。
func closeQueryHistory() {
	queryHistoryStore.mu.Lock()
	store := queryHistoryStore.store
	queryHistoryStore.store = nil
	queryHistoryStore.path = ""
	queryHistoryStore.mu.Unlock()
	if store != nil {
		_ = store.Close()
	}
}

// queryHistoryConnection 是历史里「连接」那一格：优先记资产名（用户认得的那个），
// 没有资产时退回库/schema 作用域，两者都没有就留空——不编一个假名字出来。
func queryHistoryConnection(profile *config.ConnectionProfile, scope string) string {
	if profile != nil && strings.TrimSpace(profile.Name) != "" {
		return profile.Name
	}
	return strings.TrimSpace(scope)
}

// queryHistoryRunStatus 是落库的 status：成功写「成功」，失败写错误原文。
// 与界面那句 `executionFailureText` 不同——那是给人读的整句，这一格是账本上的标记。
func queryHistoryRunStatus(err error) string {
	if err == nil {
		return "成功"
	}
	message := strings.TrimSpace(err.Error())
	if message == "" {
		return "失败"
	}
	runes := []rune(message)
	if len(runes) > 200 {
		message = string(runes[:200]) + "…"
	}
	return message
}

// truncateHistoryStatement 截断超长脚本并留一个看得见的尾巴。
func truncateHistoryStatement(statement string) string {
	runes := []rune(strings.TrimSpace(statement))
	if len(runes) <= queryHistoryStatementLimit {
		return string(runes)
	}
	return string(runes[:queryHistoryStatementLimit]) + "\n…（已截断）"
}

// historyStatementPreview 取列表里那一行的预览：第一条非空行、去过空白、截到 maxRunes。
func historyStatementPreview(statement string, maxRunes int) string {
	for _, line := range strings.Split(statement, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		runes := []rune(line)
		if len(runes) > maxRunes {
			return string(runes[:maxRunes]) + "…"
		}
		return line
	}
	return "（空语句）"
}

// historyStatusLabel 把库里的 status 串变成列表上那一格。存的是执行状态原文
// （「成功」或失败消息），这里只做长度收口。
func historyStatusLabel(entry db.HistoryEntry, maxRunes int) string {
	status := strings.TrimSpace(entry.Status)
	if status == "" {
		status = "未知"
	}
	runes := []rune(status)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "…"
	}
	return status
}

// historyDurationLabel 是列表上的耗时格：毫秒以下也给一个看得懂的下限。
func historyDurationLabel(entry db.HistoryEntry) string {
	if entry.DurationMs <= 0 {
		return "<1 ms"
	}
	return fmt.Sprintf("%d ms", entry.DurationMs)
}

// historyRowsLabel 是列表上的行数格：0 行与"没读行数"（非 DML、无结果集）在这里
// 都是 0，不编一个"未知"出来——库里存的就是这个数。
func historyRowsLabel(entry db.HistoryEntry) string {
	return fmt.Sprintf("%d 行", entry.RowsAffected)
}

// historyTimeLabel 是列表上的时间格。
func historyTimeLabel(entry db.HistoryEntry) string {
	if entry.CreatedAt.IsZero() {
		return "—"
	}
	return entry.CreatedAt.Format("01-02 15:04:05")
}
