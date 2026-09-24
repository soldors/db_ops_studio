package mssql_profiler

import "testing"

func TestDisplayDetailTextNormalizesSQLControlWhitespace(t *testing.T) {
	got := displayDetailText("SELECT 1\r\n\tFROM dbo.Users\r\n\x00WHERE id = 1")
	want := "SELECT 1\n    FROM dbo.Users\n WHERE id = 1"
	if got != want {
		t.Fatalf("display text = %q, want %q", got, want)
	}
}

func TestSelectedEventUsesStableSequenceAfterWindowTrim(t *testing.T) {
	v := NewView()
	v.Events = []TraceEvent{
		{Seq: 10, Statement: "old"},
		{Seq: 11, Statement: "selected"},
	}
	v.selected = 1
	v.selectedSeq = 11

	// The bounded event window drops the first event while the selected event
	// remains in the window at a new slice index.
	v.Events = []TraceEvent{
		{Seq: 11, Statement: "selected"},
		{Seq: 12, Statement: "new"},
	}
	got := v.selectedEvent()
	if got == nil || got.Seq != 11 || got.Statement != "selected" {
		t.Fatalf("selected event = %#v, want sequence 11", got)
	}
	if v.selected != 0 {
		t.Fatalf("selected index = %d, want 0 after re-indexing", v.selected)
	}
}

func TestRefreshRowsMarksStableSelectedEvent(t *testing.T) {
	v := NewView()
	// 不再需要先把主机名清空：这两条合成事件没有 client_hostname，
	// 「本机」默认勾着也照样留在列表里（豁免规则见 filter.go 的 localMachineMatch，
	// 由 host_filter_test.go 正面钉住）。
	v.Events = []TraceEvent{
		{Seq: 20, Statement: "first"},
		{Seq: 21, Statement: "selected"},
	}
	v.selectedSeq = 21
	v.refreshRows()
	if len(v.Grid.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(v.Grid.Rows))
	}
	if v.Grid.Rows[0].Selected {
		t.Fatal("first row should not be selected")
	}
	if !v.Grid.Rows[1].Selected {
		t.Fatal("selected event row should remain selected")
	}
}
