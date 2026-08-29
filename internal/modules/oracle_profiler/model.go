package oracle_profiler

import (
	"sort"
	"time"
)

// SessionKey uniquely identifies a server session, including RAC instance.
type SessionKey struct {
	InstID int
	SID    int
	Serial int
	Token  string // non-empty for SQL-cache events without a live SID
}

// SessionRow is a normalized GV$SESSION/GV$SQL snapshot.
type SessionRow struct {
	InstID           int
	SID              int
	Serial           int
	Status           string
	Username         string
	Machine          string
	Program          string
	Module           string
	Action           string
	ServiceName      string
	WaitEvent        string
	WaitClass        string
	State            string
	SecondsInWait    float64
	BlockingInstance int
	BlockingSID      int
	SQLID            string
	ChildNumber      int
	LastCallET       int64
	CPUUS            int64
	ElapsedUS        int64
	BufferGets       int64
	DiskReads        int64
	RowsProcessed    int64
	PlanHashValue    int64
	SQLText          string
	SQLExecStart     time.Time
	LastActiveTime   time.Time
	TraceEnabled     bool
	SyntheticKey     string
}

func (s SessionRow) Key() SessionKey {
	if s.SyntheticKey != "" {
		return SessionKey{InstID: s.InstID, Token: s.SyntheticKey}
	}
	return SessionKey{InstID: s.InstID, SID: s.SID, Serial: s.Serial}
}

// TraceEvent is the immutable row displayed by the Oracle trace grid.
type TraceEvent struct {
	Seq         int64
	Timestamp   time.Time
	EventClass  string
	Status      string
	DurationMS  float64
	CPUMS       float64
	Reads       int64
	DiskReads   int64
	Rows        int64
	InstID      int
	SID         int
	Serial      int
	ChildNumber int
	SQLID       string
	Username    string
	Machine     string
	Program     string
	Module      string
	Action      string
	Service     string
	WaitEvent   string
	WaitClass   string
	BlockingSID int
	Database    string
	SQLText     string
	// Parameters contains decoded Oracle bind parameters when the TNS/TTC
	// payload exposes an unambiguous value; unknown values are marked as such.
	Parameters string
	Message    string
	PlanHash   int64
	Trace      bool
}

func eventFromSession(s SessionRow, class string, now time.Time) TraceEvent {
	status := s.Status
	if s.BlockingSID != 0 {
		status = "BLOCKED"
	}
	if status == "" {
		status = "ACTIVE"
	}
	return TraceEvent{
		Timestamp: now, EventClass: class, Status: status,
		DurationMS: float64(s.LastCallET) * 1000, CPUMS: float64(s.CPUUS) / 1000,
		Reads: s.BufferGets, DiskReads: s.DiskReads, Rows: s.RowsProcessed,
		InstID: s.InstID, SID: s.SID, Serial: s.Serial, ChildNumber: s.ChildNumber, SQLID: s.SQLID,
		Username: s.Username, Machine: s.Machine, Program: s.Program,
		Module: s.Module, Action: s.Action, Service: s.ServiceName,
		WaitEvent: s.WaitEvent, WaitClass: s.WaitClass, BlockingSID: s.BlockingSID,
		SQLText: s.SQLText, PlanHash: s.PlanHashValue, Trace: s.TraceEnabled,
	}
}

func sessionChanged(a, b SessionRow) bool {
	return a.Status != b.Status || a.SQLID != b.SQLID || a.ChildNumber != b.ChildNumber ||
		a.WaitEvent != b.WaitEvent || a.WaitClass != b.WaitClass || a.BlockingInstance != b.BlockingInstance ||
		a.BlockingSID != b.BlockingSID || a.LastCallET != b.LastCallET || a.CPUUS != b.CPUUS ||
		a.BufferGets != b.BufferGets || a.DiskReads != b.DiskReads || a.RowsProcessed != b.RowsProcessed ||
		a.TraceEnabled != b.TraceEnabled || a.SQLText != b.SQLText || !a.LastActiveTime.Equal(b.LastActiveTime)
}

// DiffSnapshots emits only new or changed sessions, avoiding a duplicate row
// every poll while still surfacing SQL, wait and blocking transitions quickly.
func DiffSnapshots(previous, current map[SessionKey]SessionRow, now time.Time) []TraceEvent {
	events := make([]TraceEvent, 0, len(current))
	for key, row := range current {
		old, ok := previous[key]
		if !ok {
			events = append(events, eventFromSession(row, "SESSION_STARTED", now))
			continue
		}
		if !sessionChanged(old, row) {
			continue
		}
		class := "SESSION_UPDATED"
		if old.SQLID != row.SQLID || old.ChildNumber != row.ChildNumber {
			class = "SQL_CHANGED"
		} else if old.BlockingSID != row.BlockingSID || old.WaitEvent != row.WaitEvent {
			class = "WAIT_CHANGED"
		}
		events = append(events, eventFromSession(row, class, now))
	}
	for key, old := range previous {
		if _, ok := current[key]; ok {
			continue
		}
		events = append(events, eventFromSession(old, "SESSION_ENDED", now))
	}
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].InstID != events[j].InstID {
			return events[i].InstID < events[j].InstID
		}
		if events[i].SID != events[j].SID {
			return events[i].SID < events[j].SID
		}
		return events[i].Serial < events[j].Serial
	})
	return events
}
