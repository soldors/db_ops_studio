package sql_query

import "testing"

// TestBuildDisplayRunsSplitsAtNewline 覆盖层 run 不得跨换行：
// 否则同段文字会被 Editor.Regions 拆到多行、被 drawOverlayText 重复绘制。
func TestBuildDisplayRunsSplitsAtNewline(t *testing.T) {
	// 全部视为默认类（无 token），但含换行。
	runs := buildDisplayRuns("aa\nbb", nil, nil)
	if len(runs) != 2 {
		t.Fatalf("expected 2 runs, got %d: %#v", len(runs), runs)
	}
	if runs[0].text != "aa\n" || runs[1].text != "bb" {
		t.Fatalf("unexpected split: %q / %q", runs[0].text, runs[1].text)
	}
	for _, r := range runs {
		// 不允许 run 内部出现「被换行分隔」的中间换行（换行只能是末字符）。
		if i := indexRuneIn(r.text, '\n'); i >= 0 && i != len(r.text)-1 {
			t.Fatalf("run contains interior newline: %q", r.text)
		}
	}
}

// TestBuildDisplayRunsKeywordsWithinLine 关键词 run 在单行内不因换行打断。
func TestBuildDisplayRunsKeywordsWithinLine(t *testing.T) {
	runs := buildDisplayRuns("SELECT * FROM t\nWHERE x=1", nil, nil)
	for _, r := range runs {
		if i := indexRuneIn(r.text, '\n'); i >= 0 && i != len(r.text)-1 {
			t.Fatalf("run spans newline: %q", r.text)
		}
	}
}

func indexRuneIn(s string, r rune) int {
	for i, c := range s {
		if c == r {
			return i
		}
	}
	return -1
}
