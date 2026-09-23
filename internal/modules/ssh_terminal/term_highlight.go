package ssh_terminal

import (
	"image/color"
	"regexp"
	"sort"
	"unicode/utf8"
)

// 终端本地着色层。
//
// Debian 的 root 默认 PS1 是 `\u@\h:\w\$ `，不带任何转义序列，登录横幅同样是纯文本，
// 于是「ANSI 通路完好」和「整片黑字」可以同时成立。这里在渲染前补一层本地颜色：
// 行首的提示符形态取蓝，其余按关键字取红/黄/绿——做法对齐 SecureCRT / Xshell 的
// 关键字高亮与 MobaXterm 的彩色提示符。
//
// 三条边界：
//   - 只动「远端没设过色」的 run（前景仍是终端默认前景色）。`ls --color`、gcc 诊断、
//     vim 这些自带 SGR 的输出永远优先，本地猜测不改写它们；
//   - 颜色一律取 palette.go 的 ANSI 基础槽位，于是深/浅两档自动跟着终端背景换档，
//     且终端里的红绿黄和 `ls` 自己发的红绿黄同色，不新造第三种颜色；
//   - 只切分 run，不改文本也不改起始列，按列切片的选区不受影响。

// 高亮取用的 ANSI 基础色槽位（0 黑 1 红 2 绿 3 黄 4 蓝）。
const (
	hlSlotPrompt  = 4 // 浅档即 UI 主色 Primary
	hlSlotError   = 1
	hlSlotSuccess = 2
	hlSlotWarning = 3
)

var (
	// promptRe 认 bash 家族的提示符前缀：`user@host:path#`、`user@host ~$`、
	// `[root@host dir]#`。行尾那个空格可有可无——buildRuns 会把行尾空白截掉，
	// 光标停在提示符后面时串里已经没有空格了。
	promptRe = regexp.MustCompile(`^((?:[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+[: ][^\s\]]*|\[[^\s\]]+@[^\s\]]+ [^\]]*\])[#$%])(\s|$)`)

	// 关键字三档。整词匹配（`\b`），所以 "token" 里的 ok、"inactive" 里的 active
	// 都不会被染上；大小写不敏感，`FAILED`/`Failed`/`failed` 同一档。
	errorRe   = regexp.MustCompile(`(?i)\b(?:errors?|fail(?:s|ed|ing|ure|ures)?|fatal|panic|exception|traceback|aborted|denied|critical|emergency|segfault|core dumped|not found|no such file)\b`)
	warningRe = regexp.MustCompile(`(?i)\b(?:warnings?|warn|deprecated)\b`)
	successRe = regexp.MustCompile(`(?i)\b(?:ok|okay|passed|pass|success(?:ful|fully)?|enabled|active|listening|started|online|healthy|running)\b`)
)

// hlRule 是一条「正则 → 色槽」。数组顺序即优先级：同一段文字上先列出的规则胜出，
// 所以错误压在成功之上（`started, 0 failed` 这类混合句里 failed 仍是红的）。
type hlRule struct {
	re   *regexp.Regexp
	slot int
}

var hlRules = []hlRule{
	{re: errorRe, slot: hlSlotError},
	{re: warningRe, slot: hlSlotWarning},
	{re: successRe, slot: hlSlotSuccess},
}

// hlSpan 是一段待着色的文字区间（字节偏移，半开区间）。
type hlSpan struct {
	start, end int
	slot       int
	prompt     bool
}

// highlightRuns 对一行的 run 序列做本地着色。没有可着色的内容时原样返回、不分配。
func highlightRuns(runs []Run, defaultFg color.NRGBA, scheme termScheme) []Run {
	var out []Run
	for i, r := range runs {
		segs := highlightSplit(r, defaultFg, scheme)
		if segs == nil {
			if out != nil {
				out = append(out, r)
			}
			continue
		}
		if out == nil {
			out = make([]Run, 0, len(runs)+4)
			out = append(out, runs[:i]...)
		}
		out = append(out, segs...)
	}
	if out == nil {
		return runs
	}
	return out
}

// highlightSplit 把一个 run 切成「原色 + 着色」若干段；无需改动时返回 nil。
func highlightSplit(r Run, defaultFg color.NRGBA, scheme termScheme) []Run {
	// 反显在 makeRun 里已经把前后景换过，此时 Fg 是原背景色而不是 defaultFg，
	// 于是状态栏这类整行反显的内容天然落在外面。
	if r.Text == "" || r.Fg != defaultFg {
		return nil
	}
	spans := highlightSpans(r)
	if len(spans) == 0 {
		return nil
	}
	out := make([]Run, 0, 2*len(spans)+1)
	pos := 0 // 已产出的字节偏移
	emit := func(end int, span *hlSpan) {
		if end <= pos {
			return
		}
		head := r.Text[pos:end]
		startCol := r.StartCol + utf8.RuneCountInString(r.Text[:pos])
		nr := Run{Text: head, Fg: r.Fg, Bg: r.Bg, Attr: r.Attr, StartCol: startCol}
		if span != nil {
			nr.Fg = highlightColor(*span, scheme)
			if span.prompt {
				nr.Attr |= attrBold
			}
		}
		out = append(out, nr)
		pos = end
	}
	for _, s := range spans {
		emit(s.start, nil)
		span := s
		emit(s.end, &span)
	}
	emit(len(r.Text), nil)
	return out
}

// highlightSpans 按优先级收集一个 run 上待着色的区间，返回互不重叠、按起点排序的列表。
func highlightSpans(r Run) []hlSpan {
	var spans []hlSpan
	used := 0 // 提示符占掉的字节末尾：关键字不许再伸进提示符里
	if r.StartCol == 0 {
		if m := promptRe.FindStringSubmatchIndex(r.Text); m != nil {
			// m[2]:m[3] 是第一组（提示符本体），后面的空格/行尾保持原色。
			spans = append(spans, hlSpan{start: m[2], end: m[3], slot: hlSlotPrompt, prompt: true})
			used = m[3]
		}
	}
	for _, rule := range hlRules {
		for _, m := range rule.re.FindAllStringIndex(r.Text, -1) {
			if m[0] < used || m[1] <= m[0] {
				continue
			}
			spans = append(spans, hlSpan{start: m[0], end: m[1], slot: rule.slot})
		}
	}
	if len(spans) == 0 {
		return nil
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	// 规则之间也可能撞车（例如同一词同时落在两张表里），先到先得。
	kept := spans[:0]
	end := 0
	for _, s := range spans {
		if s.start < end {
			continue
		}
		kept = append(kept, s)
		end = s.end
	}
	return kept
}

// highlightColor 取该区间在配色档下的实际颜色。提示符按加粗档处理，与远端发
// `SGR 1;34` 的观感一致：深档提亮、浅档压暗（见 palette.go 的 boldLUT）。
func highlightColor(span hlSpan, scheme termScheme) color.NRGBA {
	c := scheme.color(span.slot)
	if span.prompt {
		return scheme.bold(c)
	}
	return c
}
