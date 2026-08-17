package mssql_profiler

import "testing"

func TestParseDeadlockReport(t *testing.T) {
	g, err := ParseDeadlockReport(SampleDeadlockReport())
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) != 2 {
		t.Fatalf("nodes = %d, want 2", len(g.Nodes))
	}
	if !g.Nodes[0].IsVictim {
		t.Fatal("process1 should be victim")
	}
	if len(g.Edges) != 1 || g.Edges[0].From != "process2" || g.Edges[0].To != "process1" {
		t.Fatalf("unexpected edges: %+v", g.Edges)
	}
}
