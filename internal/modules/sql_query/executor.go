package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
)

// ResultColumn 是查询结果列描述。
type ResultColumn struct {
	Name string
	Type string
}

// ResultSet 是查询返回的只读结果集。
type ResultSet struct {
	Columns []ResultColumn
	Rows    [][]string
}

// QueryTab 对应一个查询 Tab：独占一条 *sql.Conn。
type QueryTab struct {
	mu     sync.Mutex
	db     *sql.DB
	conn   *sql.Conn
	cancel context.CancelFunc
	Title  string
	SQL    string
	Result ResultSet
}

// NewQueryTab 创建查询 Tab。
func NewQueryTab(title, sqlText string) *QueryTab {
	return &QueryTab{Title: title, SQL: sqlText}
}

// Open 为当前 Tab 独占一条连接。一个 Tab 后续可对应不同数据源。
func (t *QueryTab) Open(driverName, dsn string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.conn != nil {
		t.conn.Close()
	}
	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return err
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		db.Close()
		return err
	}
	t.db = db
	t.conn = conn
	return nil
}

// Execute 在独占连接上执行查询；context.WithCancel 支持毫秒级安全中止。
func (t *QueryTab) Execute(ctx context.Context, query string) (ResultSet, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	ctx, cancel := context.WithCancel(ctx)
	t.cancel = cancel
	defer cancel()

	if t.conn == nil {
		return ResultSet{}, sql.ErrConnDone
	}
	rows, err := t.conn.QueryContext(ctx, query)
	if err != nil {
		return ResultSet{}, err
	}
	defer rows.Close()

	cols, err := rows.ColumnTypes()
	if err != nil {
		return ResultSet{}, err
	}
	rs := ResultSet{Columns: make([]ResultColumn, len(cols))}
	for i, c := range cols {
		rs.Columns[i] = ResultColumn{Name: c.Name(), Type: c.DatabaseTypeName()}
	}

	raw := make([]any, len(cols))
	scan := make([]any, len(cols))
	for i := range raw {
		scan[i] = &raw[i]
	}
	for rows.Next() {
		if err := rows.Scan(scan...); err != nil {
			return ResultSet{}, err
		}
		line := make([]string, len(cols))
		for i, v := range raw {
			line[i] = sqlValueString(v)
		}
		rs.Rows = append(rs.Rows, line)
	}
	return rs, rows.Err()
}

// Cancel 毫秒级中止当前查询。
func (t *QueryTab) Cancel() {
	t.mu.Lock()
	cancel := t.cancel
	t.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Close 归还/关闭独占连接。
func (t *QueryTab) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.conn != nil {
		t.conn.Close()
	}
	if t.db != nil {
		return t.db.Close()
	}
	return nil
}

func sqlValueString(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}
