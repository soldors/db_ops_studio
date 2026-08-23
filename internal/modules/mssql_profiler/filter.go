package mssql_profiler

import (
	"regexp"
	"strconv"
	"strings"
)

// FilterState mirrors the three quick-filter groups in SQL跟踪.html.
type FilterState struct {
	Hostname       string
	RemoteHost     string
	Application    string
	Search         string
	Database       string
	DatabaseFilter string
	OnlyErrors     bool
	Deadlocks      bool
	HardcodedSQL   bool
	SlowQueries    bool
	HighReads      bool
	CursorLoop     bool
	WriteOperation bool
	RPC            bool
	Transaction    bool
	DDL            bool
	SlowThreshold  float64
	ReadsThreshold int64
}

func (f FilterState) withDefaults() FilterState {
	if f.SlowThreshold <= 0 {
		f.SlowThreshold = 100
	}
	if f.ReadsThreshold <= 0 {
		f.ReadsThreshold = 5000
	}
	return f
}

var hardcodedLiteral = regexp.MustCompile(`(?i)\b(?:where|values|set)\b[^;\r\n]*(?:'[^']*'|\b\d{2,}\b)`)

// Match applies all active filters. Multiple chips are combined with AND;
// within one semantic category the event must satisfy the selected chip.
func (f FilterState) Match(ev TraceEvent) bool {
	f = f.withDefaults()
	host := strings.TrimSpace(strings.ToLower(f.Hostname))
	if host != "" && !strings.Contains(strings.ToLower(ev.Hostname), host) {
		return false
	}
	remote := strings.TrimSpace(strings.ToLower(f.RemoteHost))
	if remote != "" && !strings.Contains(strings.ToLower(ev.Hostname), remote) {
		return false
	}
	app := strings.TrimSpace(strings.ToLower(f.Application))
	if app != "" && !strings.Contains(strings.ToLower(ev.App), app) {
		return false
	}
	db := strings.TrimSpace(strings.ToLower(f.Database))
	if db != "" && db != "全库事件" && !strings.EqualFold(ev.Database, f.Database) {
		return false
	}
	dbFilter := strings.TrimSpace(strings.ToLower(f.DatabaseFilter))
	if dbFilter != "" && !strings.Contains(strings.ToLower(ev.Database), dbFilter) {
		return false
	}
	search := strings.TrimSpace(strings.ToLower(f.Search))
	if search != "" {
		all := strings.Join([]string{ev.Statement, ev.Message, ev.App, ev.Database, ev.EventClass, strconv.Itoa(ev.SPID)}, " ")
		if !strings.Contains(strings.ToLower(all), search) {
			return false
		}
	}
	if f.OnlyErrors && (ev.EventClass != "error_reported" && ev.Severity <= 10 && ev.ErrorNo == 0) {
		return false
	}
	if f.Deadlocks && ev.EventClass != "xml_deadlock_report" && !strings.Contains(strings.ToLower(ev.Message+" "+ev.Statement), "deadlock") {
		return false
	}
	if f.HardcodedSQL && !hardcodedLiteral.MatchString(ev.Statement) {
		return false
	}
	if f.SlowQueries && ev.DurationMS <= f.SlowThreshold {
		return false
	}
	if f.HighReads && ev.Reads <= f.ReadsThreshold {
		return false
	}
	if f.CursorLoop && !containsAny(ev.Statement, "cursor", "fetch", "while", "loop") {
		return false
	}
	if f.WriteOperation && !containsAny(ev.Statement, "insert", "update", "delete", "merge") {
		return false
	}
	if f.RPC && ev.EventClass != "rpc_completed" && !strings.Contains(strings.ToLower(ev.Statement), "exec ") {
		return false
	}
	if f.Transaction && !containsAny(ev.Statement, "begin", "commit", "rollback", "save transaction") {
		return false
	}
	if f.DDL && !containsAny(ev.Statement, "create", "alter", "drop", "truncate") {
		return false
	}
	return true
}

func containsAny(text string, values ...string) bool {
	text = strings.ToLower(text)
	for _, value := range values {
		if strings.Contains(text, value) {
			return true
		}
	}
	return false
}

// ClassifyStatus maps an event to the row badge used by the Gio table.
func ClassifyStatus(ev TraceEvent) (string, string) {
	status := strings.TrimSpace(ev.Status)
	if status == "" {
		status = "OK"
	}
	switch {
	case ev.EventClass == "xml_deadlock_report" || strings.EqualFold(status, "DEADLOCK"):
		return "DEADLOCK", "deadlock"
	case ev.EventClass == "error_reported" || ev.ErrorNo > 0 || ev.Severity > 10:
		return status, "error"
	case ev.DurationMS > 100 || strings.EqualFold(status, "SLOW") || strings.EqualFold(status, "HIGH READS"):
		return status, "warning"
	default:
		return status, "success"
	}
}
