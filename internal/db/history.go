package db

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite" // 纯 Go SQLite 驱动，零 CGO
)

// HistoryKind 表示历史记录类型。
type HistoryKind string

const (
	KindSQLQuery HistoryKind = "sql_query"
	// KindSQLPlan／KindSQLProcedure 是 SQL 查询模块另外两个动作（取执行计划、
	// 存储过程弹窗里点执行）。它们与 KindSQLQuery **同库同表同列**，界面上也是同一份
	// 列表——kind 在这里只回答「这一行是哪一种动作留下的」，不承担分页或筛选。
	KindSQLPlan      HistoryKind = "sql_plan"
	KindSQLProcedure HistoryKind = "sql_procedure"
	KindAPI          HistoryKind = "api"
	KindProfiler     HistoryKind = "profiler"
)

// HistoryEntry 是写入 history.db 的通用历史记录。
type HistoryEntry struct {
	ID           int64
	Kind         HistoryKind
	ConnectionID string
	// DatabaseName／SchemaName 是执行那一刻页签上那两格的原文（空 = 用户没选，
	// 按资产默认）。它们进库只为一件事：PG 的 search_path 落在 `page.Schema` 上，
	// 不记就等于「从历史开出来的页签把那条脚本里的非限定名解析到别的 Schema」
	// ——§6.26.1 未闭合 ② 点名的就是这一格。
	DatabaseName string
	SchemaName   string
	Statement    string
	Status       string
	RowsAffected int64
	DurationMs   int64
	CreatedAt    time.Time
}

// HistoryStore 封装纯 Go SQLite 历史记录引擎。
type HistoryStore struct {
	db *sql.DB
}

// OpenHistoryStore 打开（必要时创建）SQLite 历史库并确保 schema 存在。
//
// DSN 里带一个 busy_timeout：两份产物（x64/x86）共用 %APPDATA% 下同一个 history.db
// （见第〇节），一边在写、另一边正好也在写时，SQLite 的默认忙等时间是 **0**，
// 后来者会立刻拿到 SQLITE_BUSY 而不是等一等。5 秒足够让"偶尔同时写一行"退化成
// 一次可忽略的停顿，而不是一次看得见的"历史写不进去"。
func OpenHistoryStore(path string) (*HistoryStore, error) {
	if path == "" {
		return nil, fmt.Errorf("db: history 路径为空")
	}
	sqlDB, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	// SQLite 在 Windows 上需要避免连接数过多导致锁库。
	sqlDB.SetMaxOpenConns(1)

	store := &HistoryStore{db: sqlDB}
	if err := store.ensureSchema(); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return store, nil
}

func (h *HistoryStore) ensureSchema() error {
	const schema = `
CREATE TABLE IF NOT EXISTS history (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    kind          TEXT    NOT NULL,
    connection_id TEXT    NOT NULL DEFAULT '',
    database_name TEXT    NOT NULL DEFAULT '',
    schema_name   TEXT    NOT NULL DEFAULT '',
    statement     TEXT    NOT NULL DEFAULT '',
    status        TEXT    NOT NULL DEFAULT '',
    rows_affected INTEGER NOT NULL DEFAULT 0,
    duration_ms   INTEGER NOT NULL DEFAULT 0,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_history_kind_created ON history(kind, created_at DESC);
`
	if _, err := h.db.Exec(schema); err != nil {
		return err
	}
	return h.ensureScopeColumns()
}

// historyScopeColumns 是后补的那两列：列名 → 建它的那句 ALTER。
var historyScopeColumns = []struct{ name, ddl string }{
	{"database_name", `ALTER TABLE history ADD COLUMN database_name TEXT NOT NULL DEFAULT ''`},
	{"schema_name", `ALTER TABLE history ADD COLUMN schema_name TEXT NOT NULL DEFAULT ''`},
}

// ensureScopeColumns 给**已经存在**的老库补上作用域那两列。
//
// `CREATE TABLE IF NOT EXISTS` 对存在的表是空操作，不会补列；而 INSERT/SELECT 都点名
// 这两列 ⇒ 漏了这一步，每一次写历史都报 `no such column: database_name`，症状是
// 「历史从此不再记账」（口径 2 让它不打断执行，所以界面上只剩弹窗顶上一句读不懂的话）。
// 用户机器上那份 history.db 是 §6.20.19 那一版建的，这一步不是可选项。
func (h *HistoryStore) ensureScopeColumns() error {
	present, err := h.columnNames()
	if err != nil {
		return err
	}
	for _, column := range historyScopeColumns {
		if present[column.name] {
			continue
		}
		if _, err := h.db.Exec(column.ddl); err != nil {
			return fmt.Errorf("history: 补列 %s: %w", column.name, err)
		}
	}
	return nil
}

// columnNames 交回 history 表现有的列名集合。走 `pragma_table_info` 的具名列而不是
// `PRAGMA table_info` 的下标：后者的列序是 SQLite 版本相关的。
func (h *HistoryStore) columnNames() (map[string]bool, error) {
	rows, err := h.db.Query(`SELECT name FROM pragma_table_info('history')`)
	if err != nil {
		return nil, fmt.Errorf("history: 读表结构: %w", err)
	}
	defer rows.Close()
	present := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		present[name] = true
	}
	return present, rows.Err()
}

// historyColumnList 是除主键外的全部列，顺序即写侧与读侧共同的顺序。
// 两边共用这一份常量：各抄一份的代价是改一列要记得改两处。
const historyColumnList = "kind, connection_id, database_name, schema_name, statement, status, rows_affected, duration_ms, created_at"

// Insert 写入一条历史记录。
func (h *HistoryStore) Insert(e HistoryEntry) error {
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now()
	}
	_, err := h.db.Exec(
		`INSERT INTO history (`+historyColumnList+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		string(e.Kind), e.ConnectionID, e.DatabaseName, e.SchemaName, e.Statement, e.Status, e.RowsAffected, e.DurationMs, e.CreatedAt,
	)
	return err
}

// QueryKinds 一次读回**多个类型**混排的最近 limit 条：按 id 倒序，kind 之间的先后
// 就是时间先后（id 是 AUTOINCREMENT，同一进程内单调）。
//
// SQL 侧那三种动作（执行／取计划／存储过程）在界面上是同一份账本，读的一侧必须一次
// 读全：分开读就得在弹窗里加筛选器，而「找回我刚才那条」最怕的就是东西还在、列表里看不见。
// kinds 为空时**不发查询**也不报错——那是调用方没决定要读什么，不是数据库的问题。
func (h *HistoryStore) QueryKinds(kinds []HistoryKind, limit int) ([]HistoryEntry, error) {
	if len(kinds) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 100
	}
	args := make([]interface{}, 0, len(kinds)+1)
	for _, kind := range kinds {
		args = append(args, string(kind))
	}
	args = append(args, limit)
	rows, err := h.db.Query(
		`SELECT id, `+historyColumnList+`
 FROM history WHERE kind IN (`+historyPlaceholders(len(kinds))+`) ORDER BY id DESC LIMIT ?`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []HistoryEntry
	for rows.Next() {
		var e HistoryEntry
		// 下面的字段序必须与 historyColumnList 一致。只断「读回来一条和写进去一样」
		// 抓不住扫反——写侧与读侧共用那份常量，两边一起错就自洽——所以那层闸门靠
		// 夹具的不对称：一格有值、另一格为空。
		if err := rows.Scan(
			&e.ID, &e.Kind, &e.ConnectionID, &e.DatabaseName, &e.SchemaName,
			&e.Statement, &e.Status, &e.RowsAffected, &e.DurationMs, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// ClearKinds 删掉这几个类型的全部记录，返回删除条数。
//
// 「清空历史」是操作员自己按的，不是淘汰策略：这里不做保留窗口、不做部分删除——
// 按类型整段清掉，语义与界面上那颗按钮一字对应。**按钮清的是 SQL 侧那三种动作**，
// 所以调用方传进来的必须是它自己读的那几类：清单里出现别的模块的账本，是越权删除。
// kinds 为空时一句 DELETE 都不发（`IN ()` 不是合法 SQL，而「什么都不清」才是它的本意）。
func (h *HistoryStore) ClearKinds(kinds []HistoryKind) (int64, error) {
	if len(kinds) == 0 {
		return 0, nil
	}
	args := make([]interface{}, 0, len(kinds))
	for _, kind := range kinds {
		args = append(args, string(kind))
	}
	result, err := h.db.Exec(
		`DELETE FROM history WHERE kind IN (`+historyPlaceholders(len(kinds))+`)`,
		args...,
	)
	if err != nil {
		return 0, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		// 删是删掉了，只是数不上来。这里不把一次成功的清空报成失败。
		return 0, nil
	}
	return affected, nil
}

// historyPlaceholders 生成 n 个 `?`，逗号分隔——IN (...) 的实参一律走绑定，
// kind 的取值再奇怪也拼不进 SQL。
func historyPlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	marks := make([]string, 0, n)
	for i := 0; i < n; i++ {
		marks = append(marks, "?")
	}
	return strings.Join(marks, ", ")
}

// Close 关闭底层 SQLite 连接。
func (h *HistoryStore) Close() error {
	if h == nil || h.db == nil {
		return nil
	}
	return h.db.Close()
}
