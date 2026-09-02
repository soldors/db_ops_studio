package editor

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
)

func TestReplaceAllKeepsCaretAndIMEOffsetsInRange(t *testing.T) {
	e := &Editor{}
	e.SetText("one two one")
	e.Font.Typeface = "Consolas"
	e.TextSize = unit.Sp(12)
	gtx := layout.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{
			Min: image.Pt(0, 0),
			Max: image.Pt(640, 200),
		},
	}
	e.Layout(gtx, text.NewShaper())
	// The IME range is normally maintained inside the current document. Keep
	// it at the document end so the test exercises reverse replacement with a
	// valid precondition.
	e.ime.start = e.Len()
	e.ime.end = e.Len()

	count := e.ReplaceAll([]TextRange{{Start: 0, End: 3}, {Start: 8, End: 11}}, "longer")
	if count != 2 {
		t.Fatalf("ReplaceAll count = %d, want 2", count)
	}
	if got := e.Text(); got != "longer two longer" {
		t.Fatalf("replaced text = %q, want longer two longer", got)
	}
	if start, end := e.Selection(); start < 0 || end < 0 || start > e.Len() || end > e.Len() {
		t.Fatalf("selection = (%d, %d) is outside text length %d", start, end, e.Len())
	}
	if e.ime.start < 0 || e.ime.end < 0 || e.ime.start > e.Len() || e.ime.end > e.Len() {
		t.Fatalf("IME range = (%d, %d) is outside text length %d", e.ime.start, e.ime.end, e.Len())
	}
}
