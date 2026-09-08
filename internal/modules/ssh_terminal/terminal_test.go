package ssh_terminal

import (
	"image/color"
	"strings"
	"testing"
)

func newTestGrid(cols, rows int) (*TerminalGrid, *vtParser) {
	g := NewTerminalGrid(cols, rows)
	return g, NewVTParser(g)
}

func screenText(g *TerminalGrid) []string {
	out := make([]string, 0, g.rows)
	for _, runs := range g.VisibleRows(0, g.rows) {
		var b strings.Builder
		for _, r := range runs {
			b.WriteString(r.Text)
		}
		out = append(out, b.String())
	}
	return out
}

func runsText(runs []Run) string {
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

func TestParserPlainText(t *testing.T) {
	g, p := newTestGrid(20, 5)
	p.Feed([]byte("hello"))
	if got := strings.TrimRight(screenText(g)[0], " "); got != "hello" {
		t.Fatalf("got %q", got)
	}
	p.Feed([]byte("\r\nworld"))
	if got := strings.TrimRight(screenText(g)[1], " "); got != "world" {
		t.Fatalf("line2 = %q", got)
	}
	if g.cursorX != 5 || g.cursorY != 1 {
		t.Fatalf("cursor (%d,%d)", g.cursorX, g.cursorY)
	}
}

func TestParserUTF8SplitFeed(t *testing.T) {
	g, p := newTestGrid(20, 3)
	src := []byte("中文AB")
	// 逐字节喂入，验证 UTF-8 残余聚合。
	for _, b := range src {
		p.Feed([]byte{b})
	}
	if got := screenText(g)[0]; !strings.HasPrefix(got, "中文AB") {
		t.Fatalf("got %q", got)
	}
}

func TestSGRColorsAndReset(t *testing.T) {
	g, p := newTestGrid(40, 3)
	p.Feed([]byte("\x1b[31mR\x1b[0mW\x1b[1;32mG"))
	line := g.mainLines[0]
	if line[0].Fg != paletteColor(1) {
		t.Fatalf("red fg = %v", line[0].Fg)
	}
	if line[1].Fg != termDefaultFg {
		t.Fatalf("reset fg = %v", line[1].Fg)
	}
	wantGreen := paletteColor(2)
	if line[2].Fg != wantGreen || line[2].Attr&attrBold == 0 {
		t.Fatalf("bold green cell: fg=%v attr=%x", line[2].Fg, line[2].Attr)
	}
	// 渲染 run 应对加粗做提亮。
	p.Feed([]byte("\r\n\x1b[1;32mB"))
	run := g.VisibleRows(0, g.rows)[1][0]
	if run.Text != "B" || run.Fg == wantGreen {
		t.Fatalf("render run should brighten bold text: %+v", run)
	}
}

func TestSetDefaultColorsUpdatesExistingDefaultsAndReset(t *testing.T) {
	g, p := newTestGrid(20, 3)
	p.Feed([]byte("A"))

	fg := color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xFF}
	bg := color.NRGBA{R: 0x65, G: 0x43, B: 0x21, A: 0xFF}
	g.SetDefaultColors(fg, bg)

	if got := g.mainLines[0][0].Fg; got != fg {
		t.Fatalf("existing default foreground=%v, want %v", got, fg)
	}
	if got := g.mainLines[0][0].Bg; got != bg {
		t.Fatalf("existing default background=%v, want %v", got, bg)
	}
	if got := g.fg; got != fg {
		t.Fatalf("active default foreground=%v, want %v", got, fg)
	}
	if got := g.bg; got != bg {
		t.Fatalf("active default background=%v, want %v", got, bg)
	}

	p.Feed([]byte("\x1b[31mR\x1b[0mD"))
	line := g.mainLines[0]
	if line[1].Fg != paletteColor(1) {
		t.Fatalf("explicit ANSI foreground=%v, want red", line[1].Fg)
	}
	if line[2].Fg != fg || line[2].Bg != bg {
		t.Fatalf("SGR reset colors=(%v,%v), want (%v,%v)", line[2].Fg, line[2].Bg, fg, bg)
	}
}

func TestSGR256Color(t *testing.T) {
	g, p := newTestGrid(20, 3)
	p.Feed([]byte("\x1b[38;5;196mX")) // 索引色
	if got := g.mainLines[0][0].Fg; got != paletteColor(196) {
		t.Fatalf("256color fg = %v", got)
	}
	p.Feed([]byte("\x1b[48;2;10;20;30mY")) // 真彩色背景
	bg := g.mainLines[0][1].Bg
	if bg.R != 10 || bg.G != 20 || bg.B != 30 {
		t.Fatalf("truecolor bg = %v", bg)
	}
}

func TestCursorMovementAndErase(t *testing.T) {
	g, p := newTestGrid(20, 5)
	p.Feed([]byte("ABCDEF"))
	p.Feed([]byte("\x1b[2;3H")) // 行 2 列 3
	if g.cursorY != 1 || g.cursorX != 2 {
		t.Fatalf("CUP (%d,%d)", g.cursorX, g.cursorY)
	}
	p.Feed([]byte("\x1b[K")) // 清除光标到行尾
	row := screenText(g)[1]
	if strings.TrimSpace(row) != "" && row[:2] == "BC" {
		t.Fatalf("EL0 failed: %q", row)
	}
}

func TestAutoWrapDeferred(t *testing.T) {
	g, p := newTestGrid(4, 3)
	p.Feed([]byte("ABCDEFGH")) // 8 字符在 4 列网格换两行
	lines := screenText(g)
	if lines[0] != "ABCD" || lines[1] != "EFGH" {
		t.Fatalf("wrap: %q %q", lines[0], lines[1])
	}
	// 延迟换行：打满一行后光标视觉钉在行尾（x=cols-1），等待下一字符。
	if g.cursorY != 1 || g.cursorX != 3 || !g.pendingWrap {
		t.Fatalf("deferred state y=%d x=%d pending=%v", g.cursorY, g.cursorX, g.pendingWrap)
	}
	p.Feed([]byte("I"))
	if g.cursorY != 2 || g.cursorX != 1 {
		t.Fatalf("after wrap char y=%d x=%d", g.cursorY, g.cursorX)
	}
}

func TestScrollbackOnFullScroll(t *testing.T) {
	g, p := newTestGrid(10, 3)
	for i := 0; i < 7; i++ {
		p.Feed([]byte("L" + string(rune('0'+i)) + "\r\n"))
	}
	// 屏高 3：L0/L1/L2 先落屏，其后每次 \r\n 触底滚动推入回滚。
	if g.ScrollbackLen() != 5 {
		t.Fatalf("scrollback=%d, want 5", g.ScrollbackLen())
	}
	rows := g.VisibleRows(0, 3) // 跟随底部：[L5, L6, 空]
	if got := runsText(rows[1]); !strings.Contains(got, "L6") {
		t.Fatalf("row above bottom should hold L6, got %q", got)
	}
	// 回看一行：窗口应为 [L4, L5, L6]。
	up := g.VisibleRows(1, 3)
	if len(up) != 3 {
		t.Fatalf("scrollback view rows=%d", len(up))
	}
	if got := runsText(up[0]); !strings.Contains(got, "L4") {
		t.Fatalf("scrollback offset=1 first row should be L4, got %q", got)
	}
}

func TestAltScreenSwitch(t *testing.T) {
	g, p := newTestGrid(10, 3)
	p.Feed([]byte("MAIN"))
	p.Feed([]byte("\x1b[?1049h")) // 进入备用屏
	p.Feed([]byte("\x1b[2JALT"))
	if !g.InAltScreen() {
		t.Fatal("should be in alt screen")
	}
	if got := strings.Join(screenText(g), "|"); !strings.Contains(got, "ALT") || strings.Contains(got, "MAIN") {
		t.Fatalf("alt content wrong: %q", got)
	}
	p.Feed([]byte("\x1b[?1049l")) // 返回主屏
	if g.InAltScreen() {
		t.Fatal("should be back on main")
	}
	if got := strings.Join(screenText(g), "|"); !strings.Contains(got, "MAIN") {
		t.Fatalf("main content lost: %q", got)
	}
}

func TestScrollRegionTopVim(t *testing.T) {
	g, p := newTestGrid(10, 5)
	// 模拟 vim：设置滚动区为第 2-4 行，然后在底部区域滚动。
	p.Feed([]byte("\x1b[2;4r"))
	if g.scrollTop != 1 || g.scrollBottom != 3 {
		t.Fatalf("region %d-%d", g.scrollTop, g.scrollBottom)
	}
	p.Feed([]byte("\x1b[4;1H")) // 光标到区域底
	p.Feed([]byte("\n\n\n"))    // 连续 LF 应触发区域内上滚，第 1、5 行不动
	first := screenText(g)[0]
	fifth := screenText(g)[4]
	if strings.TrimSpace(first) != "" {
		t.Fatalf("row1 should stay blank: %q", first)
	}
	if strings.TrimSpace(fifth) != "" {
		t.Fatalf("row5 should stay blank: %q", fifth)
	}
}

func TestCPRResponse(t *testing.T) {
	g := NewTerminalGrid(20, 5)
	resp := ""
	g.OnRespond = func(s string) { resp = s }
	p := NewVTParser(g)
	p.Feed([]byte("\x1b[5;7H"))
	p.Feed([]byte("\x1b[6n"))
	if resp != "\x1b[5;7R" {
		t.Fatalf("CPR = %q", resp)
	}
}

func TestUnknownSequencesSwallowed(t *testing.T) {
	g, p := newTestGrid(30, 5)
	p.Feed([]byte("\x1b[?9999h\x1b]110;\x07\x1bP+q544e\x1b\\OK"))
	text := strings.Join(screenText(g), "|")
	if !strings.Contains(text, "OK") {
		t.Fatalf("unknown sequences corrupted stream: %q", text)
	}
	if strings.Contains(text, "9999") || strings.Contains(text, "544e") {
		t.Fatalf("sequence bytes leaked to screen: %q", text)
	}
}

func TestResizePreservesContent(t *testing.T) {
	g, p := newTestGrid(20, 5)
	p.Feed([]byte("HELLO"))
	g.Resize(10, 3)
	if g.cols != 10 || g.rows != 3 {
		t.Fatalf("size %dx%d", g.cols, g.rows)
	}
	if got := strings.TrimRight(screenText(g)[0], " "); got != "HELLO" {
		t.Fatalf("content lost after resize: %q", got)
	}
}

func TestResizeClearsCellsAddedAfterShrink(t *testing.T) {
	g, p := newTestGrid(4, 2)
	p.Feed([]byte("ABCD"))
	g.Resize(2, 1)
	g.Resize(4, 2)

	if got := strings.TrimRight(screenText(g)[0], " "); got != "AB" {
		t.Fatalf("content after shrink and expand=%q, want AB", got)
	}
	if got := screenText(g)[1]; strings.Trim(got, " ") != "" {
		t.Fatalf("new row contains stale content=%q", got)
	}
	if got := screenText(g)[0][2:]; strings.Trim(got, " ") != "" {
		t.Fatalf("new columns contain stale content=%q", got)
	}
}

func TestModesExposed(t *testing.T) {
	g, p := newTestGrid(10, 3)
	p.Feed([]byte("\x1b[?25l\x1b[?1h\x1b[?2004h"))
	if g.CursorVisible() || !g.AppCursorKeys() || !g.BracketedPaste() {
		t.Fatal("mode flags wrong")
	}
	p.Feed([]byte("\x1b[?25h\x1b[?1l"))
	if !g.CursorVisible() || g.AppCursorKeys() {
		t.Fatal("mode reset wrong")
	}
}

func TestPaletteBounds(t *testing.T) {
	for i := -5; i <= 300; i++ {
		c := paletteColor(i)
		if c.A != 0xFF {
			t.Fatalf("paletteColor(%d) alpha != opaque", i)
		}
	}
	// 16 应是色立方起点 (0x00,0x00,0x00)；231 是 (0xFF,0xFF,0xFF)；
	// 232 灰阶起点 8；255 灰阶终点 238。
	if paletteColor(16) != (color.NRGBA{A: 0xFF}) {
		t.Fatalf("cube start = %v", paletteColor(16))
	}
	if got := paletteColor(255); got.R != 238 || got.G != 238 || got.B != 238 {
		t.Fatalf("gray end = %v", got)
	}
}
