package sql_query

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	material "gioui.org/widget/material"

	gvEditor "github.com/oligo/gvcode/editor"

	"db_ops_studio/internal/ui/theme"
)

// 语法着色采用「隐形编辑器 + 彩色覆盖文字」方案：
// widget.Editor 的文字设为全透明（光标与选区经 vendored 扩展的独立
// caretMaterial 保持可见），本文件基于 Editor.Regions() 的可见几何，
// 按 token 类型用真实字色逐段重绘全部文本。
// 覆盖层字体必须与编辑器一致（Consolas 12.5sp），
// 且每段以自身 Region 包围盒定位，保证与光标像素级对齐。

type hlClass uint8

const (
	hlIdent hlClass = iota // 普通文本/标识符
	hlKeyword
	hlString
	hlComment
	hlNumber
	hlTable // 命中补全目录的表名/视图名
	hlFunc  // 后随 "(" 的函数调用
)

// hlToken 的 start/end 为 rune 偏移（与 Editor.Regions 对齐）。
type hlToken struct {
	start, end int
	class      hlClass
}

// 字形配色：Dark Ops 色系（无泛紫），深浅两套分别在编辑器表面 #08090D / #FFFFFF
// 上调校，全部字色对各自背景的文字对比度 ≥ 4.5:1。
type hlPalette struct {
	keyword, str, comment, number, table, fn color.NRGBA
}

var (
	hlPaletteDark = hlPalette{
		keyword: color.NRGBA{R: 0x60, G: 0xA5, B: 0xFA, A: 0xFF}, // blue-400 关键字
		str:     color.NRGBA{R: 0x6E, G: 0xE7, B: 0xB7, A: 0xFF}, // emerald-300 字符串
		comment: color.NRGBA{R: 0x64, G: 0x74, B: 0x8B, A: 0xFF}, // slate-500 注释
		number:  color.NRGBA{R: 0xFD, G: 0xBA, B: 0x74, A: 0xFF}, // orange-300 数字
		table:   color.NRGBA{R: 0x22, G: 0xD3, B: 0xEE, A: 0xFF}, // cyan-400 表名/视图
		fn:      color.NRGBA{R: 0xFA, G: 0xCC, B: 0x15, A: 0xFF}, // yellow-400 函数
	}
	hlPaletteLight = hlPalette{
		keyword: color.NRGBA{R: 0x1D, G: 0x4E, B: 0xD8, A: 0xFF}, // blue-700
		str:     color.NRGBA{R: 0x04, G: 0x78, B: 0x57, A: 0xFF}, // emerald-700
		comment: color.NRGBA{R: 0x64, G: 0x74, B: 0x8B, A: 0xFF}, // slate-500
		number:  color.NRGBA{R: 0xB4, G: 0x53, B: 0x09, A: 0xFF}, // amber-700
		table:   color.NRGBA{R: 0x0E, G: 0x74, B: 0x90, A: 0xFF}, // cyan-700
		fn:      color.NRGBA{R: 0xA1, G: 0x62, B: 0x07, A: 0xFF}, // yellow-700
	}
)

var hlKeywords = map[string]bool{
	"SELECT": true, "FROM": true, "WHERE": true, "AND": true, "OR": true,
	"NOT": true, "IN": true, "LIKE": true, "BETWEEN": true, "IS": true,
	"NULL": true, "EXISTS": true, "AS": true, "ON": true, "JOIN": true,
	"INNER": true, "LEFT": true, "RIGHT": true, "FULL": true, "OUTER": true,
	"CROSS": true, "GROUP": true, "ORDER": true, "BY": true, "HAVING": true,
	"ASC": true, "DESC": true, "LIMIT": true, "OFFSET": true, "TOP": true,
	"DISTINCT": true, "UNION": true, "ALL": true, "ANY": true, "SOME": true,
	"INSERT": true, "INTO": true, "VALUES": true, "UPDATE": true, "SET": true,
	"DELETE": true, "MERGE": true, "USING": true, "WITH": true,
	"CASE": true, "WHEN": true, "THEN": true, "ELSE": true, "END": true,
	"EXEC": true, "EXECUTE": true, "DECLARE": true, "BEGIN": true,
	"COMMIT": true, "ROLLBACK": true, "TRANSACTION": true,
	"ALTER": true, "SESSION": true, "CURRENT_SCHEMA": true, "SYSTEM": true,
	"USE": true, "GO": true, "TRUNCATE": true, "TABLE": true, "VIEW": true,
	"INDEX": true, "PROCEDURE": true, "FUNCTION": true, "RETURNING": true,
}

// highlightTokens 将 SQL 文本切分为带类别的 token（rune 偏移）。
// 字符串 ” 转义、-- 与 /* */ 注释、"…"/[…] 引用标识符均正确跳过；
// 表名与函数调用在 buildDisplayRuns 阶段结合补全目录二次分类。
func highlightTokens(text string) []hlToken {
	rs := []rune(text)
	n := len(rs)
	tokens := make([]hlToken, 0, 32)

	appendTok := func(start, end int, class hlClass) {
		if end > start {
			tokens = append(tokens, hlToken{start: start, end: end, class: class})
		}
	}

	i := 0
	wordStart := -1
	flushWord := func(end int) {
		if wordStart >= 0 && end > wordStart {
			class := hlIdent
			if hlKeywords[strings.ToUpper(string(rs[wordStart:end]))] {
				class = hlKeyword
			}
			appendTok(wordStart, end, class)
		}
		wordStart = -1
	}

	for i < n {
		r := rs[i]
		switch {
		case r == '-' && i+1 < n && rs[i+1] == '-':
			flushWord(i)
			j := i
			for j < n && rs[j] != '\n' {
				j++
			}
			appendTok(i, j, hlComment)
			i = j
		case r == '/' && i+1 < n && rs[i+1] == '*':
			flushWord(i)
			j := i + 2
			for j+1 < n && !(rs[j] == '*' && rs[j+1] == '/') {
				j++
			}
			if j+1 < n {
				j += 2
			} else {
				j = n
			}
			appendTok(i, j, hlComment)
			i = j
		case r == '\'':
			flushWord(i)
			j := i + 1
			for j < n {
				if rs[j] == '\'' {
					if j+1 < n && rs[j+1] == '\'' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			appendTok(i, minInt(j, n), hlString)
			i = j
		case r == '"' || r == '[':
			// 引用标识符：内容保持默认色，但必须整体跳过，
			// 防止其中的关键字被误着色。
			flushWord(i)
			closeCh := ']'
			if r == '"' {
				closeCh = '"'
			}
			j := i + 1
			for j < n && rs[j] != closeCh {
				j++
			}
			if j < n {
				j++
			}
			i = j
		case r >= '0' && r <= '9' || (r == '.' && i+1 < n && rs[i+1] >= '0' && rs[i+1] <= '9'):
			flushWord(i)
			j := i
			for j < n && (rs[j] >= '0' && rs[j] <= '9' || rs[j] == '.') {
				j++
			}
			appendTok(i, j, hlNumber)
			i = j
		case r == '_' || r == '#' || r == '$' || r >= 0x80 ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			if wordStart < 0 {
				wordStart = i
			}
			i++
		default:
			flushWord(i)
			i++
		}
	}
	flushWord(n)
	return tokens
}

// classifyIdent 对标识符做二级分类：命中补全目录的表/视图 → hlTable，
// 后随 "(" → hlFunc。tables 为小写实体名集合。
func classifyIdent(word string, nextIsParen bool, tables map[string]struct{}) hlClass {
	if tables != nil {
		lower := strings.ToLower(word)
		if _, ok := tables[lower]; ok {
			return hlTable
		}
		if idx := strings.LastIndexByte(lower, '.'); idx >= 0 {
			if _, ok := tables[lower[idx+1:]]; ok {
				return hlTable
			}
		}
	}
	if nextIsParen {
		return hlFunc
	}
	return hlIdent
}

// displayRun 是覆盖层的一次独立绘制单元：
// 相邻同类 token 与其间的普通文本合并为整段，减少 Region 查询次数。
type displayRun struct {
	start, end int
	class      hlClass
	text       string
}

// buildDisplayRuns 把 token 列表展开为覆盖 [0,len) 的连续 run 序列；
// 表名/函数的二级分类在此结合目录完成。
func buildDisplayRuns(text string, toks []hlToken, tables map[string]struct{}) []displayRun {
	rs := []rune(text)
	n := len(rs)
	if n == 0 {
		return nil
	}
	classes := make([]hlClass, n)

	for _, tk := range toks {
		class := tk.class
		if class == hlIdent && tk.end > tk.start {
			nextParen := false
			for j := tk.end; j < n; j++ {
				r := rs[j]
				if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
					continue
				}
				nextParen = r == '('
				break
			}
			class = classifyIdent(string(rs[tk.start:tk.end]), nextParen, tables)
		}
		for i := tk.start; i < tk.end && i < n; i++ {
			classes[i] = class
		}
	}

	runs := make([]displayRun, 0, 16)
	start := 0
	for i := 1; i <= n; i++ {
		// 任何 run 不得跨换行：遇到 \n 强制断开，否则一条跨行 run 会被
		// Editor.Regions 拆成多个 region，而 drawOverlayText 会把整段多行
		// run.text 画到每个 region 所在行上，造成「回车行和新行文字相同」的复制。
		if i == n || classes[i] != classes[start] || rs[i-1] == '\n' {
			runs = append(runs, displayRun{
				start: start, end: i, class: classes[start],
				text: string(rs[start:i]),
			})
			start = i
		}
	}
	return runs
}

func hlRunColor(class hlClass, th *theme.Theme) color.NRGBA {
	palette := hlPaletteDark
	if !theme.IsDark() {
		palette = hlPaletteLight
	}
	switch class {
	case hlKeyword:
		return palette.keyword
	case hlString:
		return palette.str
	case hlComment:
		return palette.comment
	case hlNumber:
		return palette.number
	case hlTable:
		return palette.table
	case hlFunc:
		return palette.fn
	default:
		return theme.ColorOnSurface
	}
}

// paintSyntaxHighlights 以彩色文字覆盖当前页签编辑器。
// 编辑器自身文字为全透明；必须在编辑器 Layout 之后的同坐标系内调用
// （Stack 后位），此时 Editor.Regions 反映的是最新一帧的布局几何。
func (v *View) paintSyntaxHighlights(gtx gio.Context, th *theme.Theme, page *QueryPage) {
	if page == nil || page.Editor.Len() == 0 {
		return
	}
	// The overlay is drawn after widget.Editor, so keep it inside the same
	// viewport when a line is partially scrolled out of view.
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	text := page.Editor.Text()
	if text != v.hlText {
		v.hlTokens = highlightTokens(text)
		v.hlText = text
	}

	var tables map[string]struct{}
	prof := v.profileForPage(page)
	cat := v.currentCompletionCatalog(page)
	catKey := completionCatalogKey(prof, page.Database) + "\x00" + strconv.FormatUint(cat.Version(), 10)
	if catKey != v.hlCatKey {
		v.hlCatKey = catKey
		v.hlTables = cat.EntitySet()
	}
	tables = v.hlTables

	runs := buildDisplayRuns(text, v.hlTokens, tables)
	regions := make([]gvEditor.Region, 0, 4)

	v.visLines = v.visLines[:0]
	for _, run := range runs {
		col := hlRunColor(run.class, th)
		regions = regions[:0]
		regions = page.Editor.Regions(run.start, run.end, regions)
		for _, rg := range regions {
			v.visLines = collectVisibleLines(v.visLines, rg)
			v.drawOverlayText(gtx, th, run.text, rg, col)
		}
	}
}

// drawOverlayText 使用编辑器 region 的真实基线绘制覆盖文字，避免额外
// 的网格吸附把文字从选区/当前行单元中抬高或压低。
func (v *View) drawOverlayText(gtx gio.Context, th *theme.Theme, content string, rg gvEditor.Region, col color.NRGBA) {
	if content == "" || rg.Bounds.Empty() {
		return
	}
	// 防御：仅当 run 在换行后仍有内容（真正跨行）才记录/裁剪；
	// 以 \n 结尾的单行 run（如 "中文\n"）是正常的，不触发。
	// A run may contain the line terminator that caused buildDisplayRuns to
	// split it. The editor region is for the preceding line, so the terminator
	// must not create a second line inside the overlay label.
	content = strings.TrimRight(content, "\r\n")
	if content == "" || strings.TrimSpace(content) == "" {
		return
	}
	baselineY := rg.Bounds.Max.Y - rg.Baseline

	// Do not measure the label with the editor's exact viewport constraints.
	// That makes Label.Layout stretch the label to the full editor height and
	// turns Dimensions.Baseline into a viewport-relative value. Each token then
	// lands at a different Y depending on its glyph metrics. A small, fixed line
	// cell gives every token the same baseline contract as widget.Editor.
	labelGtx := gtx
	labelGtx.Constraints.Min = image.Point{}
	maxWidth := gtx.Constraints.Max.X
	if want := rg.Bounds.Dx() + gtx.Dp(4); want > maxWidth {
		maxWidth = want
	}
	if maxWidth < 1 {
		maxWidth = 1
	}
	lineHeight := gtx.Sp(editorLinePitch)
	if lineHeight < rg.Bounds.Dy() {
		lineHeight = rg.Bounds.Dy()
	}
	labelGtx.Constraints.Max = image.Pt(maxWidth, lineHeight)

	measure := op.Record(gtx.Ops)
	lbl := material.Body1(th.Theme, content)
	lbl.Font = font.Font{Typeface: "Consolas"}
	lbl.TextSize = editorTextSize
	lbl.LineHeight = editorLinePitch
	lbl.LineHeightScale = 1
	lbl.MaxLines = 1
	lbl.WrapPolicy = text.WrapWords
	lbl.Color = col
	dims := lbl.Layout(labelGtx)
	measure.Stop()

	offsetY := baselineY - dims.Baseline
	macro := op.Record(gtx.Ops)
	offset := op.Offset(image.Pt(rg.Bounds.Min.X, offsetY)).Push(gtx.Ops)
	lbl.Layout(labelGtx)
	offset.Pop()
	macro.Stop().Add(gtx.Ops)
}
