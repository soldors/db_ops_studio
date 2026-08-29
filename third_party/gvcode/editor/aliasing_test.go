package editor

import (
	"testing"

	"gioui.org/op"
	"gioui.org/text"
	"golang.org/x/image/math/fixed"
)

func mat() op.CallOp {
	m := op.Record(new(op.Ops))
	return m.Stop()
}

// Regression: under the go1.20 language version the range variable is reused
// across iterations, so storing &gl directly made every entry of li.glyphs
// alias the last appended glyph. Each line then rendered only a clone of its
// final glyph (and nothing at all when that glyph was '\n' or a space).
func TestLineAppendStoresDistinctGlyphs(t *testing.T) {
	li := line{}
	li.append(
		text.Glyph{Runes: 1, X: 0, Advance: 10},
		text.Glyph{Runes: 1, X: 10, Advance: 12},
		text.Glyph{Runes: 1, X: 22, Advance: 9},
		text.Glyph{Runes: 1, X: 31, Advance: 7},
	)

	if len(li.glyphs) != 4 {
		t.Fatalf("glyph count = %d, want 4", len(li.glyphs))
	}
	for i, want := range []fixed.Int26_6{0, 10, 22, 31} {
		if li.glyphs[i].X != want {
			t.Fatalf("glyph[%d].X = %v, want %v (aliased storage?)", i, li.glyphs[i].X, want)
		}
	}
}

// Regression: stylingLine reused a single `span` variable while appending
// &span into tp.spans, so all recorded spans aliased the final one and only
// the last styling span of a line was ever painted.
// Regression 2: span.offset was never assigned; since shaper.Shape()
// normalizes each span's path to its own first glyph, every non-leading span
// was painted at the line origin (syntax-highlighted keywords piled up at the
// start of the line).
func TestStylingLineSpansAreIndependent(t *testing.T) {
	line := line{}
	for i := 0; i < 4; i++ {
		g := text.Glyph{Runes: 1, X: fixed.I(10 * i), Advance: 10}
		line.glyphs = append(line.glyphs, &g)
	}
	line.runeOff = 0

	def := mat()
	styled := mat()

	tp := textPainter{
		styles: []*TextStyle{
			{TextRange: TextRange{Start: 1, End: 3}, Color: styled},
		},
	}
	tp.stylingLine(&line, def)

	want := []struct {
		offset, count int
		x             fixed.Int26_6
		fg            op.CallOp
	}{
		{0, 1, fixed.I(0), def},
		{1, 2, fixed.I(10), styled},
		{3, 1, fixed.I(30), def},
	}
	if len(tp.spans) != len(want) {
		t.Fatalf("span count = %d, want %d", len(tp.spans), len(want))
	}
	seen := map[*glyphSpan]bool{}
	total := 0
	for i, s := range tp.spans {
		if seen[s] {
			t.Fatalf("span[%d] aliases an earlier span pointer", i)
		}
		seen[s] = true
		if s.glyphs.Offset != want[i].offset || s.glyphs.Count != want[i].count {
			t.Fatalf("span[%d] = {%d,%d}, want {%d,%d}",
				i, s.glyphs.Offset, s.glyphs.Count, want[i].offset, want[i].count)
		}
		if wantOffset := fixedToFloat(want[i].x - line.xOff); s.offset != wantOffset {
			t.Fatalf("span[%d].offset = %v, want %v (span would paint at line origin)", i, s.offset, wantOffset)
		}
		if s.fg != want[i].fg {
			t.Fatalf("span[%d] has wrong material", i)
		}
		total += s.glyphs.Count
	}
	if total != len(line.glyphs) {
		t.Fatalf("spans cover %d glyphs, want %d", total, len(line.glyphs))
	}
}

// Regression: when the only style of a line starts exactly at the line's
// runeOff, sort.Search returns len(styles) and stylingLine used to take the
// "no styles" early-return, dropping the color for the whole line (e.g. a
// lone WHERE/SELECT keyword at the start of a line).
func TestStylingLineSingleStyleAtLineStart(t *testing.T) {
	line := line{}
	for i := 0; i < 4; i++ {
		g := text.Glyph{Runes: 1, X: fixed.I(10 * i), Advance: 10}
		line.glyphs = append(line.glyphs, &g)
	}
	line.runeOff = 0

	def := mat()
	styled := mat()

	tp := textPainter{
		styles: []*TextStyle{
			{TextRange: TextRange{Start: 0, End: 2}, Color: styled},
		},
	}
	tp.stylingLine(&line, def)

	if len(tp.spans) != 2 {
		t.Fatalf("span count = %d, want 2", len(tp.spans))
	}
	if tp.spans[0].fg != styled || tp.spans[0].glyphs.Offset != 0 || tp.spans[0].glyphs.Count != 2 {
		t.Fatalf("span[0] = %+v, want styled glyphs {0,2}", tp.spans[0])
	}
	if tp.spans[1].fg != def || tp.spans[1].glyphs.Offset != 2 || tp.spans[1].glyphs.Count != 2 {
		t.Fatalf("span[1] = %+v, want default glyphs {2,2}", tp.spans[1])
	}
	if tp.spans[0].offset != 0 || tp.spans[1].offset != float32(20) {
		t.Fatalf("span offsets = %v/%v, want 0/20", tp.spans[0].offset, tp.spans[1].offset)
	}
}
