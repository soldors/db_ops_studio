package ssh_terminal

import (
	"image/color"
	"strings"
	"testing"
	"unicode/utf8"

	"db_ops_studio/internal/ui/theme"
)

// hlLine 把一整行未着色的文本走一遍本地着色，等价于视图看到的一行。
func hlLine(text string, scheme termScheme) []Run {
	return highlightRuns(
		[]Run{{Text: text, Fg: termDefaultFg, Bg: termDefaultBg, StartCol: 0}},
		termDefaultFg, scheme)
}

// tinted 挑出前景被本地着色改过的那几段，剩下的仍是默认色。
func tinted(runs []Run) []Run {
	var out []Run
	for _, r := range runs {
		if r.Fg != termDefaultFg {
			out = append(out, r)
		}
	}
	return out
}

// tintedTexts 按出现顺序给出着色段的文字，便于整表比对。
func tintedTexts(runs []Run) []string {
	pieces := tinted(runs)
	out := make([]string, len(pieces))
	for i, r := range pieces {
		out[i] = r.Text
	}
	return out
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestPromptHighlightForms 认下 bash / Debian / Fedora 常见的几种提示符形态，
// 并拒绝「像提示符但其实不是」的行——提示符只在 StartCol==0 处判定。
func TestPromptHighlightForms(t *testing.T) {
	yes := []struct {
		line, prompt string
	}{
		{"root@DESKTOP-7D8BTBD:~# ls", "root@DESKTOP-7D8BTBD:~#"},
		{"user@host:/var/log$ tail", "user@host:/var/log$"},
		{"[root@ip-10-0-0-5 ~]# exit", "[root@ip-10-0-0-5 ~]#"},
		// 光标紧跟提示符时 buildRuns 已把行尾空格截掉，$ 落在串尾。
		{"root@host:~#", "root@host:~#"},
		{"alice@box % make", "alice@box %"},
	}
	for _, tc := range yes {
		runs := hlLine(tc.line, schemeDark)
		got := tinted(runs)
		if len(got) == 0 || got[0].Text != tc.prompt {
			t.Fatalf("%q 没认出提示符 %q，着色段=%q", tc.line, tc.prompt, tintedTexts(runs))
		}
		if want := schemeDark.bold(schemeDark.color(hlSlotPrompt)); got[0].Fg != want {
			t.Fatalf("%q 提示符色=%v，期望深档蓝加粗 %v", tc.line, got[0].Fg, want)
		}
		if got[0].Attr&attrBold == 0 {
			t.Fatalf("%q 提示符未加粗，attr=%x", tc.line, got[0].Attr)
		}
		if got[0].StartCol != 0 {
			t.Fatalf("%q 提示符 StartCol=%d，期望 0", tc.line, got[0].StartCol)
		}
	}

	no := []string{
		"# just a comment",
		"echo root@host:~# hi", // 提示符不在行首
		"total 12",             // 无 @ 的普通输出
		"drwxr-xr-x 2 root root 4096",
		"visitor@:~# 缺主机名", // 主机名为空不是提示符
		"root@host:~& ls",  // 结尾不是 # $ %
		"cd src/app",       // 路径行但不是提示符
	}
	for _, line := range no {
		if got := tinted(hlLine(line, schemeDark)); len(got) != 0 {
			t.Fatalf("%q 不该着色，着色段=%q", line, tintedTexts(hlLine(line, schemeDark)))
		}
	}
}

// TestKeywordHighlightSlots 检查三档关键字各自取用的色槽。
func TestKeywordHighlightSlots(t *testing.T) {
	cases := []struct {
		line string
		want []string
		slot int
	}{
		{"configure: error: no such file or directory", []string{"error", "no such file"}, hlSlotError},
		{"FAILED: compile", []string{"FAILED"}, hlSlotError},
		{"job aborted, permission denied", []string{"aborted", "denied"}, hlSlotError},
		{"core dumped by pid 1234", []string{"core dumped"}, hlSlotError},
		{"grep: panic in worker", []string{"panic"}, hlSlotError},
		{"warning: deprecated API used", []string{"warning", "deprecated"}, hlSlotWarning},
		{"3 warnings generated", []string{"warnings"}, hlSlotWarning},
		{"systemd-journald.service - OK", []string{"OK"}, hlSlotSuccess},
		{"backup completed successfully", []string{"successfully"}, hlSlotSuccess},
		{"nginx (active) listening 0.0.0.0:80", []string{"active", "listening"}, hlSlotSuccess},
		{"tests passed", []string{"passed"}, hlSlotSuccess},
	}
	for _, tc := range cases {
		runs := hlLine(tc.line, schemeDark)
		got := tinted(runs)
		texts := tintedTexts(runs)
		if !sameStrings(texts, tc.want) {
			t.Fatalf("%q 着色段=%q，期望 %q", tc.line, texts, tc.want)
		}
		wantColor := schemeDark.color(tc.slot)
		for _, r := range got {
			if r.Fg != wantColor {
				t.Fatalf("%q 的 %q 颜色=%v，期望槽 %d 的 %v", tc.line, r.Text, r.Fg, tc.slot, wantColor)
			}
			if r.Attr&attrBold != 0 {
				t.Fatalf("%q 的 %q 不该加粗（只有提示符加粗），attr=%x", tc.line, r.Text, r.Attr)
			}
		}
	}
}

// TestKeywordRequiresWordBoundary 是这层最容易出事的地方：子串命中会把大量普通
// 输出染成红红绿绿。token / inactive / passive 这类词必须原样留着。
func TestKeywordRequiresWordBoundary(t *testing.T) {
	lines := []string{
		"tokens=8 inactive passphrase",
		"fakefailure fakepass",
		"unlock blocker undecided",
		"uninstalled unregistered",
		"0 errors 0 warnings", // 数字+复数仍算命中，见下面单独断言
	}
	for _, line := range lines[:4] {
		if got := tinted(hlLine(line, schemeDark)); len(got) != 0 {
			t.Fatalf("%q 不该着色，着色段=%q", line, tintedTexts(hlLine(line, schemeDark)))
		}
	}
	if texts := tintedTexts(hlLine(lines[4], schemeDark)); !sameStrings(texts, []string{"errors", "warnings"}) {
		t.Fatalf("%q 着色段=%q，期望 errors/warnings", lines[4], texts)
	}
}

// TestPromptShieldsKeywordsInsideIt 用户名本身可能是关键字（pass@host），
// 提示符占掉的区间不能让关键字再伸进来，否则半截提示符变绿。
func TestPromptShieldsKeywordsInsideIt(t *testing.T) {
	runs := hlLine("pass@host:~# ls", schemeDark)
	texts := tintedTexts(runs)
	if !sameStrings(texts, []string{"pass@host:~#"}) {
		t.Fatalf("着色段=%q，期望只有提示符", texts)
	}
	if got := runs[0].Fg; got != schemeDark.bold(schemeDark.color(hlSlotPrompt)) {
		t.Fatalf("提示符色=%v", got)
	}
}

// TestHighlightLeavesRemoteColorsAlone 是这层的边界：远端发过 SGR 的 run 一律不动。
// 反显（makeRun 已前后景互换）也落在外面，状态栏那种整行反显不会被涂蓝。
func TestHighlightLeavesRemoteColorsAlone(t *testing.T) {
	for _, fg := range []color.NRGBA{schemeDark.color(1), schemeDark.color(196), color.NRGBA{R: 9, G: 9, B: 9, A: 0xFF}} {
		runs := highlightRuns([]Run{{
			Text: "root@host:~# error failed", Fg: fg, Bg: termDefaultBg, StartCol: 0,
		}}, termDefaultFg, schemeDark)
		if len(runs) != 1 || runs[0].Fg != fg {
			t.Fatalf("远端色 %v 被改写：%+v", fg, runs)
		}
	}
	// 反显行：前景已是背景色，不再是 defaultFg。
	inverse := highlightRuns([]Run{{
		Text: "root@host:~# error", Fg: termDefaultBg, Bg: termDefaultFg, Attr: attrBold, StartCol: 0,
	}}, termDefaultFg, schemeDark)
	if len(inverse) != 1 || inverse[0].Fg != termDefaultBg {
		t.Fatalf("反显行被着色：%+v", inverse)
	}
}

// TestHighlightPreservesTextAndColumns 切分只许改前景：文本拼回去必须完全相等，
// StartCol 必须是「列」而不是字节偏移（中文行最能暴露这个换算）。
func TestHighlightPreservesTextAndColumns(t *testing.T) {
	const src = "root@host:~# 编译失败 error：未找到 ok"
	runs := hlLine(src, schemeDark)
	var b strings.Builder
	col := 0
	for i, r := range runs {
		b.WriteString(r.Text)
		if r.StartCol != col {
			t.Fatalf("第 %d 段 %q StartCol=%d，期望 %d", i, r.Text, r.StartCol, col)
		}
		col += utf8.RuneCountInString(r.Text)
		if r.Bg != termDefaultBg {
			t.Fatalf("第 %d 段背景被改成 %v", i, r.Bg)
		}
		if r.Text == "" {
			t.Fatalf("第 %d 段是空 run，会把选区切出问题", i)
		}
	}
	if got := b.String(); got != src {
		t.Fatalf("拼回去=%q，期望 %q", got, src)
	}
	if col != utf8.RuneCountInString(src) {
		t.Fatalf("总列数 %d，期望 %d", col, utf8.RuneCountInString(src))
	}
}

// TestNoMatchLineIsReturnedUntouched 绝大多数输出里没有关键字：
// 未命中的行必须原样返回（连切片都不换），否则每帧都在白分配。
func TestNoMatchLineIsReturnedUntouched(t *testing.T) {
	runs := []Run{{Text: "total 48", Fg: termDefaultFg, Bg: termDefaultBg, StartCol: 0}}
	got := highlightRuns(runs, termDefaultFg, schemeDark)
	if len(got) != 1 || &got[0] != &runs[0] {
		t.Fatalf("未命中行被复制/切分：%+v", got)
	}
}

// TestHighlightTiersFollowScheme 深浅两档各取各自色板：终端背景换档时，
// 本地着色也得跟着换，否则浅底上留着深档粉彩就看不见（见 palette.go 的注释）。
func TestHighlightTiersFollowScheme(t *testing.T) {
	for _, s := range []termScheme{schemeDark, schemeLight} {
		runs := hlLine("root@host:~# error warning ok", s)
		want := []color.NRGBA{
			s.bold(s.color(hlSlotPrompt)),
			s.color(hlSlotError),
			s.color(hlSlotWarning),
			s.color(hlSlotSuccess),
		}
		got := tinted(runs)
		if len(got) != len(want) {
			t.Fatalf("档 %v 着色 %d 段，期望 %d：%+v", s, len(got), len(want), got)
		}
		for i, r := range got {
			if r.Fg != want[i] {
				t.Fatalf("档 %v 第 %d 段 %q 色=%v，期望 %v", s, i, r.Text, r.Fg, want[i])
			}
		}
	}
	// 浅档还得能看见：本地着色只取基础槽位，靠 palette 的对比度闸门就够。
	surface := theme.LightPalette().TerminalSurface
	for _, slot := range []int{hlSlotPrompt, hlSlotError, hlSlotWarning, hlSlotSuccess} {
		plain := schemeLight.color(slot)
		if r := contrastRatio(plain, surface); r < 4.0 {
			t.Fatalf("浅档槽位 %d %v 对终端表面只有 %.2f:1", slot, plain, r)
		}
		// 提示符走加粗档，浅档的加粗是压暗，不能被洗淡。
		if r := contrastRatio(schemeLight.bold(plain), surface); r < 4.0 {
			t.Fatalf("浅档槽位 %d 加粗后 %v 对终端表面只有 %.2f:1", slot, schemeLight.bold(plain), r)
		}
	}
}

// TestHighlightSpansNeverOverlap 跨规则去重的前提：产出的区间两两不交且按列递增。
// 一行里同时有提示符和多档关键字时最容易看出问题。
func TestHighlightSpansNeverOverlap(t *testing.T) {
	lines := []string{
		"root@host:~# configure: error: no such file",
		"[user@build ~]$ make 2>&1 | tee log: FAILED warning OK",
		"service started, 0 failed, 3 warnings, status active listening",
		"ok error warning failed passed deprecated",
	}
	for _, line := range lines {
		pieces := tinted(hlLine(line, schemeDark))
		prevEnd := 0
		for _, r := range pieces {
			if r.StartCol < prevEnd {
				t.Fatalf("%q 着色区间重叠：%q", line, strings.Join(tintedTexts(pieces), "|"))
			}
			prevEnd = r.StartCol + utf8.RuneCountInString(r.Text)
		}
	}
}

// TestGridLocalHighlightToggle 验证接线：开关默认关闭（历史断言不受影响），
// 打开后同一份网格内容立刻带上本地色，关掉又回到远端原样——着色不落进单元格。
func TestGridLocalHighlightToggle(t *testing.T) {
	g, p := newTestGrid(60, 5)
	p.Feed([]byte("root@host:~# error\r\n"))

	if got := g.VisibleRows(0, g.rows)[0]; len(got) != 1 || tinted(got) != nil {
		t.Fatalf("默认应关闭本地着色：%+v", got)
	}
	g.SetLocalHighlight(true)
	texts := tintedTexts(g.VisibleRows(0, g.rows)[0])
	if !sameStrings(texts, []string{"root@host:~#", "error"}) {
		t.Fatalf("开启后着色段=%q", texts)
	}
	if got := g.mainLines[0][0].Fg; got != termDefaultFg {
		t.Fatalf("单元格颜色被本地着色改写：%v", got)
	}
	g.SetLocalHighlight(false)
	if got := g.VisibleRows(0, g.rows)[0]; len(got) != 1 {
		t.Fatalf("关闭后仍带着色：%+v", got)
	}
}
