package db

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // 纯 Go SQLite 驱动，零 CGO
)

// HistoryKind 表示历史记录类型。
type HistoryKind string

const (
	KindSQLQuery HistoryKind = "sql_query"
	KindAPI      HistoryKind = "api"
	KindProfiler HistoryKind = "profiler"
)

// HistoryEntry 是写入 history.db 的通用历史记录。
type HistoryEntry struct {
	ID           int64
	Kind         HistoryKind
	ConnectionID string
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
func OpenHistoryStore(path string) (*HistoryStore, error) {
	if path == "" {
		return nil, fmt.Errorf("db: history 路径为空")
	}
	sqlDB, err := sql.Open("sqlite", path)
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
    statement     TEXT    NOT NULL DEFAULT '',
    status        TEXT    NOT NULL DEFAULT '',
    rows_affected INTEGER NOT NULL DEFAULT 0,
    duration_ms   INTEGER NOT NULL DEFAULT 0,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_history_kind_created ON history(kind, created_at DESC);
`
	_, err := h.db.Exec(schema)
	return err
}

// Insert 写入一条历史记录。
func (h *HistoryStore) Insert(e HistoryEntry) error {
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now()
	}
	_, err := h.db.Exec(
		`INSERT INTO history (kind, connection_id, statement, status, rows_affected, duration_ms, created_at)
 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		string(e.Kind), e.ConnectionID, e.Statement, e.Status, e.RowsAffected, e.DurationMs, e.CreatedAt,
	)
	return err
}

// Query 按类型倒序查询最近 limit 条记录。
func (h *HistoryStore) Query(kind HistoryKind, limit int) ([]HistoryEntry, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := h.db.Query(
		`SELECT id, kind, connection_id, statement, status, rows_affected, duration_ms, created_at
 FROM history WHERE kind = ? ORDER BY id DESC LIMIT ?`,
		string(kind), limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []HistoryEntry
	for rows.Next() {
		var e HistoryEntry
		if err := rows.Scan(
			&e.ID, &e.Kind, &e.ConnectionID, &e.Statement, &e.Status, &e.RowsAffected, &e.DurationMs, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// Close 关闭底层 SQLite 连接。
func (h *HistoryStore) Close() error {
	if h == nil || h.db == nil {
		return nil
	}
	return h.db.Close()
}
