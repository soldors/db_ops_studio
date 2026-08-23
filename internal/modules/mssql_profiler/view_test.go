package mssql_profiler

import "testing"

func TestDisplayDetailTextNormalizesSQLControlWhitespace(t *testing.T) {
	got := displayDetailText("SELECT 1\r\n\tFROM dbo.Users\r\n\x00WHERE id = 1")
	want := "SELECT 1\n    FROM dbo.Users\n WHERE id = 1"
	if got != want {
		t.Fatalf("display text = %q, want %q", got, want)
	}
}
