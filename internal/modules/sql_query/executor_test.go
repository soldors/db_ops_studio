package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sync/atomic"
	"testing"
)

var scriptedDriverID atomic.Uint64

func TestReadSQLResultSkipsColumnlessResultSet(t *testing.T) {
	tracker := &scriptedRowsTracker{}
	rows := openScriptedRows(t, tracker, []scriptedResultSet{
		{},
		{
			columns: []string{"id", "name"},
			types:   []string{"INT", "NVARCHAR"},
			rows:    [][]driver.Value{{int64(7), "alice"}},
		},
	})

	got, err := readSQLResult(rows, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertResultSet(t, got, []string{"id", "name"}, [][]string{{"7", "alice"}})
	if tracker.nextResultCalls != 1 {
		t.Fatalf("NextResultSet calls = %d, want 1", tracker.nextResultCalls)
	}
}

func TestReadSQLResultSkipsEmptyTabularResultSet(t *testing.T) {
	tracker := &scriptedRowsTracker{}
	rows := openScriptedRows(t, tracker, []scriptedResultSet{
		{columns: []string{"message"}, types: []string{"NVARCHAR"}},
		{
			columns: []string{"database_id", "database_name"},
			types:   []string{"INT", "NVARCHAR"},
			rows:    [][]driver.Value{{int64(5), "app_db"}},
		},
	})

	got, err := readSQLResult(rows, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertResultSet(t, got, []string{"database_id", "database_name"}, [][]string{{"5", "app_db"}})
	if tracker.nextResultCalls != 1 {
		t.Fatalf("NextResultSet calls = %d, want 1", tracker.nextResultCalls)
	}
}

func TestReadSQLResultReturnsLastEmptyTabularResultSet(t *testing.T) {
	tracker := &scriptedRowsTracker{}
	rows := openScriptedRows(t, tracker, []scriptedResultSet{
		{columns: []string{"ignored"}, types: []string{"INT"}},
		{columns: []string{"final_id", "final_name"}, types: []string{"INT", "NVARCHAR"}},
	})

	got, err := readSQLResult(rows, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertResultSet(t, got, []string{"final_id", "final_name"}, nil)
	if tracker.nextResultCalls != 1 {
		t.Fatalf("NextResultSet calls = %d, want 1", tracker.nextResultCalls)
	}
}

func TestReadSQLResultStopsReadingAtRowLimit(t *testing.T) {
	scripted := func() []scriptedResultSet {
		return []scriptedResultSet{{
			columns: []string{"id"},
			types:   []string{"INT"},
			rows: [][]driver.Value{
				{int64(1)}, {int64(2)}, {int64(3)}, {int64(4)}, {int64(5)},
			},
		}}
	}

	for _, tc := range []struct {
		name          string
		limit         int
		wantRows      int
		wantServed    int // 驱动实际交出的行数：熔断必须发生在读取阶段
		wantTruncated bool
	}{
		{name: "不限", limit: 0, wantRows: 5, wantServed: 5},
		{name: "上限小于行数", limit: 2, wantRows: 2, wantServed: 3, wantTruncated: true},
		{name: "上限正好等于行数", limit: 5, wantRows: 5, wantServed: 5},
		{name: "上限大于行数", limit: 9, wantRows: 5, wantServed: 5},
		{name: "上限一行", limit: 1, wantRows: 1, wantServed: 2, wantTruncated: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tracker := &scriptedRowsTracker{}
			rows := openScriptedRows(t, tracker, scripted())

			got, err := readSQLResult(rows, tc.limit)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Rows) != tc.wantRows {
				t.Fatalf("行数=%d，期望 %d", len(got.Rows), tc.wantRows)
			}
			if got.Truncated != tc.wantTruncated {
				t.Fatalf("Truncated=%v，期望 %v", got.Truncated, tc.wantTruncated)
			}
			if tracker.rowsServed != tc.wantServed {
				t.Fatalf("驱动交出 %d 行，期望 %d 行", tracker.rowsServed, tc.wantServed)
			}
		})
	}
}

func assertResultSet(t *testing.T, got ResultSet, wantColumns []string, wantRows [][]string) {
	t.Helper()
	names := make([]string, len(got.Columns))
	for i := range got.Columns {
		names[i] = got.Columns[i].Name
	}
	if !reflect.DeepEqual(names, wantColumns) {
		t.Fatalf("columns = %#v, want %#v", names, wantColumns)
	}
	if !reflect.DeepEqual(got.Rows, wantRows) {
		t.Fatalf("rows = %#v, want %#v", got.Rows, wantRows)
	}
}

type scriptedResultSet struct {
	columns []string
	types   []string
	rows    [][]driver.Value
}

type scriptedRowsTracker struct {
	nextResultCalls int
	// rowsServed 记驱动真正交出的行数，用来证明熔断发生在读取阶段而不是读完再丢。
	rowsServed int
}

type scriptedDriver struct {
	sets    []scriptedResultSet
	tracker *scriptedRowsTracker
}

func (d *scriptedDriver) Open(string) (driver.Conn, error) {
	return &scriptedConn{sets: d.sets, tracker: d.tracker}, nil
}

type scriptedConn struct {
	sets    []scriptedResultSet
	tracker *scriptedRowsTracker
}

func (c *scriptedConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("Prepare is not supported")
}

func (c *scriptedConn) Close() error { return nil }

func (c *scriptedConn) Begin() (driver.Tx, error) {
	return nil, errors.New("Begin is not supported")
}

func (c *scriptedConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &scriptedRows{sets: c.sets, tracker: c.tracker}, nil
}

type scriptedRows struct {
	sets     []scriptedResultSet
	tracker  *scriptedRowsTracker
	setIndex int
	rowIndex int
}

func (r *scriptedRows) Columns() []string {
	if r.setIndex >= len(r.sets) {
		return nil
	}
	return r.sets[r.setIndex].columns
}

func (r *scriptedRows) Close() error { return nil }

func (r *scriptedRows) Next(dest []driver.Value) error {
	if r.setIndex >= len(r.sets) || r.rowIndex >= len(r.sets[r.setIndex].rows) {
		return io.EOF
	}
	copy(dest, r.sets[r.setIndex].rows[r.rowIndex])
	r.rowIndex++
	r.tracker.rowsServed++
	return nil
}

func (r *scriptedRows) HasNextResultSet() bool {
	return r.setIndex+1 < len(r.sets)
}

func (r *scriptedRows) NextResultSet() error {
	r.tracker.nextResultCalls++
	if !r.HasNextResultSet() {
		return io.EOF
	}
	r.setIndex++
	r.rowIndex = 0
	return nil
}

func (r *scriptedRows) ColumnTypeDatabaseTypeName(index int) string {
	if r.setIndex >= len(r.sets) || index >= len(r.sets[r.setIndex].types) {
		return ""
	}
	return r.sets[r.setIndex].types[index]
}

func openScriptedRows(t *testing.T, tracker *scriptedRowsTracker, sets []scriptedResultSet) *sql.Rows {
	t.Helper()
	driverName := fmt.Sprintf("sql-query-scripted-%d", scriptedDriverID.Add(1))
	sql.Register(driverName, &scriptedDriver{sets: sets, tracker: tracker})
	db, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	rows, err := db.QueryContext(context.Background(), "ignored")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rows.Close() })
	return rows
}
