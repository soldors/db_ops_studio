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

	got, err := readSQLResult(rows)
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

	got, err := readSQLResult(rows)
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

	got, err := readSQLResult(rows)
	if err != nil {
		t.Fatal(err)
	}
	assertResultSet(t, got, []string{"final_id", "final_name"}, nil)
	if tracker.nextResultCalls != 1 {
		t.Fatalf("NextResultSet calls = %d, want 1", tracker.nextResultCalls)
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
