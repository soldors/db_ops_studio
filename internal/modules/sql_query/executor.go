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
	// Truncated 表示读取在达到行数上限时被主动中止，数据库后面还有行没取。
	// 界面靠它把「已截断」写进状态栏和页签标题，避免把前 N 行当成全量结果。
	Truncated bool
	// Statement 是产生这个结果集的语句在**本次脚本**里的序号（1 基；0 = 来源未知，
	// 例如测试夹具或单结果包装器直接构造的 ResultSet）。
	Statement int
	// StatementText 是那条语句的一行摘要，由 statementPreview 生成，长度有上限。
	// 一次执行里同一条语句可以产出多个结果集，所以「序号」才是身份，摘要只用于读。
	StatementText string
}

// executionResult keeps every tabular result produced by one script. The
// embedded ResultSet retains the historical "last result" behavior for
// callers that only need one result; the UI uses Results to expose all sets.
type executionResult struct {
	ResultSet
	Results []ResultSet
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
	return readSQLResult(rows, 0)
}

// readSQLResult reads the first tabular result returned by database/sql.
// Some drivers emit an empty result set before the actual SELECT (for example
// after a session/database command), and some populate metadata only after
// the first Next call. Both cases must be handled before creating scan targets.
//
// limit 大于 0 时是最多取回的行数，取满即中止读取并置 Truncated；0 表示不限。
func readSQLResult(rows *sql.Rows, limit int) (ResultSet, error) {
	results, err := readSQLResults(rows, limit)
	if err != nil {
		return ResultSet{}, err
	}
	if len(results) == 0 {
		return ResultSet{}, nil
	}
	return results[0], nil
}

func readSQLResults(rows *sql.Rows, limit int) ([]ResultSet, error) {
	var (
		sawRowsWithoutColumns bool
		emptyResult           *ResultSet
		results               []ResultSet
	)
	for {
		names, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		types, _ := rows.ColumnTypes()
		columnCount := maxInt(len(names), len(types))

		// Metadata can be lazy. If it is currently empty, advance once and
		// re-read it while the cursor is positioned on the first row.
		if columnCount == 0 {
			if !rows.Next() {
				if err := rows.Err(); err != nil {
					return nil, err
				}
				if !rows.NextResultSet() {
					break
				}
				continue
			}
			sawRowsWithoutColumns = true
			names, _ = rows.Columns()
			types, _ = rows.ColumnTypes()
			columnCount = maxInt(len(names), len(types))
			if columnCount == 0 {
				return nil, fmt.Errorf("数据库驱动返回了行数据，但没有返回查询列信息")
			}
			rs := makeResultSetColumns(names, types, columnCount)
			if err := appendCurrentRow(rows, &rs, columnCount); err != nil {
				return nil, err
			}
			if err := appendRemainingRows(rows, &rs, columnCount, limit); err != nil {
				return nil, err
			}
			results = append(results, normalizeResultSet(rs))
		} else {
			rs := makeResultSetColumns(names, types, columnCount)
			if err := appendRemainingRows(rows, &rs, columnCount, limit); err != nil {
				return nil, err
			}
			rs = normalizeResultSet(rs)
			if len(rs.Rows) > 0 {
				results = append(results, rs)
			} else {
				// SQL Server may emit an empty tabular result before the
				// actual SELECT. Keep only the last empty set as fallback.
				copy := rs
				emptyResult = &copy
			}
		}
		if !rows.NextResultSet() {
			break
		}
	}
	if len(results) == 0 && emptyResult != nil {
		results = append(results, *emptyResult)
	}
	if len(results) == 0 && sawRowsWithoutColumns {
		return nil, fmt.Errorf("数据库驱动返回了行数据，但没有返回查询列信息")
	}
	return results, nil
}

func makeResultSetColumns(names []string, types []*sql.ColumnType, n int) ResultSet {
	rs := ResultSet{Columns: make([]ResultColumn, n)}
	for i := 0; i < n; i++ {
		if i < len(names) {
			rs.Columns[i].Name = names[i]
		}
		if i < len(types) {
			rs.Columns[i].Type = types[i].DatabaseTypeName()
			if rs.Columns[i].Name == "" {
				rs.Columns[i].Name = types[i].Name()
			}
		}
		if rs.Columns[i].Name == "" {
			rs.Columns[i].Name = fmt.Sprintf("列%d", i+1)
		}
	}
	return rs
}

func appendCurrentRow(rows *sql.Rows, rs *ResultSet, n int) error {
	raw := make([]any, n)
	scan := make([]any, n)
	for i := range raw {
		scan[i] = &raw[i]
	}
	if err := rows.Scan(scan...); err != nil {
		return err
	}
	line := make([]string, n)
	for i, v := range raw {
		line[i] = sqlValueString(v)
	}
	rs.Rows = append(rs.Rows, line)
	return nil
}

func appendRemainingRows(rows *sql.Rows, rs *ResultSet, n, limit int) error {
	for rows.Next() {
		// 取满后停在「已经多拿到一行」的位置上：Truncated 因此是证据而不是猜测，
		// 恰好等于上限的结果集不会被误报成截断。剩下的行交给 rows.Close() 处置。
		if limit > 0 && len(rs.Rows) >= limit {
			rs.Truncated = true
			return nil
		}
		if err := appendCurrentRow(rows, rs, n); err != nil {
			return err
		}
	}
	return rows.Err()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// normalizeResultSet guarantees that every row has exactly the same number of
// cells as the column model, even when a driver returns incomplete metadata.
func normalizeResultSet(rs ResultSet) ResultSet {
	columnCount := len(rs.Columns)
	for _, row := range rs.Rows {
		columnCount = maxInt(columnCount, len(row))
	}
	if columnCount == 0 {
		return rs
	}
	for len(rs.Columns) < columnCount {
		rs.Columns = append(rs.Columns, ResultColumn{Name: fmt.Sprintf("列%d", len(rs.Columns)+1)})
	}
	for i := range rs.Columns {
		if rs.Columns[i].Name == "" {
			rs.Columns[i].Name = fmt.Sprintf("列%d", i+1)
		}
	}
	for i := range rs.Rows {
		if len(rs.Rows[i]) < columnCount {
			rs.Rows[i] = append(rs.Rows[i], make([]string, columnCount-len(rs.Rows[i]))...)
		} else if len(rs.Rows[i]) > columnCount {
			rs.Rows[i] = rs.Rows[i][:columnCount]
		}
	}
	return rs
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
