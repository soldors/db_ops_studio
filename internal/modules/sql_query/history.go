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

// queryHistoryScope 是一次执行要落库的「作用域三格」：资产名／库／Schema。
//
// 收成一个小结构体而不是三根并列的 string 参数：这条路上本来就有连接／语句／状态三根
// string，再加两根同型的只会让「库与 Schema 扫反」这种错在测试里看不出来——而这里扫反的
// 代价是把一条 SQL 拨到另一个 Schema 上跑（§6.26.1 未闭合 ② 的原话）。
type queryHistoryScope struct {
	connection string
	database   string
	schema     string
}

// queryHistoryScopeFor 在 **UI 线程**上拍下这三格（协程里不许再回读页签，见 startQueryRun
// 那条纪律）。库与 Schema 取页签上那两格的原样：空表示用户没选，开回来的页签同样留空、
// 按资产默认；连接那一格沿用 queryHistoryConnection 的兜底（资产名优先，没资产时退回执行作用域）。
func queryHistoryScopeFor(profile *config.ConnectionProfile, execScope, database, schema string) queryHistoryScope {
	return queryHistoryScope{
		connection: queryHistoryConnection(profile, execScope),
		database:   strings.TrimSpace(database),
		schema:     strings.TrimSpace(schema),
	}
}

// recordSQLHistory 记一次动作。statement 是那次动作对应的脚本原文。
//
// kind 由调用方给（执行／取计划／存储过程），这颗函数只管落一行，不去猜是谁叫的它——
// 「谁在什么时候记哪一类账」是接线，接线归各自的闸门钉（见 history_test.go 那三条）。
//
// 这一函数在**执行协程**里调用（不是 UI 线程）：SQLite 写一行几毫秒，放在 UI 线程
// 上就是白掉一帧。它**自带开合**——写一行就关，不在进程里长期占着 history.db：
// **句柄开着的时间越短越好**（两份产物共用同一个库；Windows 上留一个开着的句柄还会让
// 临时目录删不掉——全量测试里正是这条：跑完查询的用例没等执行协程结束，残留的句柄
// 让 `t.TempDir` 清理报 "being used by another process"）。
// 读那一侧（弹窗）仍用单例，见 openQueryHistory。
func recordSQLHistory(kind db.HistoryKind, scope queryHistoryScope, statement, status string, rows int64, duration time.Duration) {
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
		Kind:         kind,
		ConnectionID: scope.connection,
		DatabaseName: scope.database,
		SchemaName:   scope.schema,
		Statement:    truncateHistoryStatement(statement),
		Status:       status,
		RowsAffected: rows,
		DurationMs:   duration.Milliseconds(),
		CreatedAt:    time.Now(),
	}
	err = store.Insert(entry)
	_ = store.Close()
	if err != nil {
		diagnostics.Schemaf("sql_query.history.insert.failed connection=%q error=%v", scope.connection, err)
		setQueryHistoryError(err.Error())
		return
	}
	setQueryHistoryError("")
}

// sqlHistoryKinds 是 SQL 查询这一页在账本上的全部三类动作。**读与清都只有这一份名单**：
// 「清空历史」那颗按钮清掉的必须正是列表里显示的那些，多清是越权（别的模块的账本），
// 少清就是「点了清空、列表空了、关掉再开又冒出来几行」——同一份名单两头用，两边不会各说一套。
var sqlHistoryKinds = []db.HistoryKind{
	db.KindSQLQuery,
	db.KindSQLPlan,
	db.KindSQLProcedure,
}

// queryHistoryEntries 读最近 limit 条（UI 线程用它，但不在 UI 线程调用——见 openQueryHistory 的调用方）。
func queryHistoryEntries(limit int) ([]db.HistoryEntry, error) {
	store, openErr := openQueryHistory()
	if store == nil {
		return nil, fmt.Errorf("%s", openErr)
	}
	return store.QueryKinds(sqlHistoryKinds, limit)
}

// clearQueryHistory 清空查询历史（执行／取计划／存储过程三类一起清）。
func clearQueryHistory() error {
	store, openErr := openQueryHistory()
	if store == nil {
		return fmt.Errorf("%s", openErr)
	}
	_, err := store.ClearKinds(sqlHistoryKinds)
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

// historyStatementCell 是历史列表里「语句」那一格的完整文字：动作前缀拼在预览**前面**。
//
// 单独成一颗函数只为一个理由：前缀在跨帧点击层看不到像素，能断言的形状就是这颗函数的
// 返回值。拼在外面而不是改 `historyStatementPreview`，因为那颗与「查询收藏」共用
// （sql_favorites.go:175），改它会连带改收藏那一列；而且前缀必须恒在，不能被截断吃掉。
func historyStatementCell(entry db.HistoryEntry, maxRunes int) string {
	return historyActionPrefix(entry) + historyStatementPreview(entry.Statement, maxRunes)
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

// historyScopeSuffix 是把一条历史开成页签时补在状态格那一句：只报回带了值的那几格。
//
// 老记录（§6.20.19 那一版建的库，那时还没有作用域两列）两格全空 ⇒ 交回**空串**，
// 不许留「（作用域：）」这种看着像界面坏掉的话。
func historyScopeSuffix(entry db.HistoryEntry) string {
	parts := make([]string, 0, 2)
	for _, part := range []string{entry.DatabaseName, entry.SchemaName} {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "（作用域：" + strings.Join(parts, " · ") + "）"
}

// historyActionPrefix 是列表那一行「语句」格前面的标签：只有取计划与存储过程两类需要，
// 普通查询**不加前缀**（历史库里九成的行是它，给它们统一挂一个「（查询）」是纯噪声）。
//
// 认不出的 kind（以及 §6.20.19 那一版留下的、kind 就是 sql_query 的旧行）一律交回空串：
// 列表不该为一个读不懂的标记把整行文字往后挤。
func historyActionPrefix(entry db.HistoryEntry) string {
	switch entry.Kind {
	case db.KindSQLPlan:
		return "（计划）"
	case db.KindSQLProcedure:
		return "（过程）"
	default:
		return ""
	}
}

// historyOpenHint 是把一条历史开成页签时补在状态格最后那句「这一行当时是什么动作」。
//
// 存储过程那一档必须把「值没记下来」写在脸上：落库的脚本里那些 `?` 是刻意留的洞
// （参数值按 §6.20.19 口径 1 一次都不落盘），不说明的话，用户会以为开出来的页签
// 就是当时跑过的那一句，直接点执行——而 `?` 在四家库里都是一个响亮的语法错误。
func historyOpenHint(entry db.HistoryEntry) string {
	switch entry.Kind {
	case db.KindSQLPlan:
		return "（取自执行计划：当时那条脚本并没有执行）"
	case db.KindSQLProcedure:
		return "（取自存储过程调用：参数值不入库，把 ? 换成实际值再执行）"
	default:
		return ""
	}
}

// procedureHistoryScope 把「存储过程弹窗那一次执行」连的位置拍成作用域三格。
//
// 弹窗不挂在页签上，所以这三格来自对象树节点，而各家「节点下面那一层是什么」并不一样：
//   - PG：库在 `node.Database` 上、Schema 才是 search_path，两格分开填（与页签同一口径，
//     混填就是把库名送进 search_path——§6.14.1 ③ 那条静默缺陷）；
//   - Oracle：根本没有库这一层，owner 就是它的作用域，库那一格**留空**——把 owner 塞进
//     库那格，开出来的页签就带着一个谁也连不上的"库"；
//   - MySQL：catalog 就是库，没有第二层，Schema 那一格留空；
//   - MSSQL：库＋Schema 两格都真存在，各自填各自。
func procedureHistoryScope(node *SchemaNode, profile *config.ConnectionProfile) queryHistoryScope {
	if node == nil {
		return queryHistoryScopeFor(profile, "", "", "")
	}
	database, schema := strings.TrimSpace(node.DatabaseOrPayload()), strings.TrimSpace(node.Schema)
	if profile != nil {
		switch profile.Type {
		case config.ProfilePostgres:
			database, schema = postgresNodeDatabase(node), postgresNodeSchema(node)
		case config.ProfileOracle:
			database = ""
			if schema == "" {
				schema = strings.TrimSpace(node.Payload)
			}
		case config.ProfileMySQL:
			schema = ""
		}
	}
	// execScope 那一位只在**没有资产名**时兜底当连接格用（queryHistoryConnection 的规矩），
	// 弹窗这里能拿到的最像"连的是哪儿"的就是库那一格。
	return queryHistoryScopeFor(profile, database, database, schema)
}

// planResultRows 是一次取计划落进「行数」格的那个数：各份计划的行数总和。
//
// 用它而不是 `summary.RowsAffected` 那一类"影响行数"，是因为计划根本没有影响行数——
// 这一格给的是「这次点出来多少行计划」。单份计划时它与状态栏那句「执行计划: N 行」
// 是同一个数，两条文案不该各数一遍。
func planResultRows(results []ResultSet) int64 {
	var total int64
	for _, set := range results {
		total += int64(len(set.Rows))
	}
	return total
}
