package ssh_terminal

import (
	"image/color"
	"strings"
)

// 终端网格的初始配色：与 Dark Ops 重构原型的工业黑终端一致
// （bg #050608 / 正文 zinc-300）。View 在首帧和设置变化时会按
// SSH 终端背景模式同步默认前景/背景色，ANSI 0-15 那 16 档也跟着背景的
// 明暗切换（见 palette.go 的 ansiBase）。
var (
	termDefaultFg = color.NRGBA{R: 0xD4, G: 0xD4, B: 0xD8, A: 0xFF} // #D4D4D8
	termDefaultBg = color.NRGBA{R: 0x05, G: 0x06, B: 0x08, A: 0xFF} // #050608
)

// 单元格属性位。
const (
	attrBold uint8 = 1 << iota
	attrUnderline
	attrInverse
)

// Cell 是字符网格中的一个单元格。
type Cell struct {
	Rune rune
	Fg   color.NRGBA
	Bg   color.NRGBA
	Attr uint8
}

// Run 是一行中连续同样式文本的合并片段。
type Run struct {
	Text     string
	Fg, Bg   color.NRGBA
	Attr     uint8
	StartCol int // 起始列号（供选区按列切片）
}

// MaxScrollback 回滚缓冲上限（行）。
const MaxScrollback = 5000

// TerminalGrid 是 VT/xterm 终端字符网格：
// 主屏 + 备用屏双缓冲、DECSTBM 滚动区、5000 行回滚、DECAWM 延迟换行。
// 非并发安全：仅允许引擎输出 goroutine 单线程写入，
// 视图读取需通过 View 层的锁或同帧约束保证（见 view.go 的 drain 设计）。
type TerminalGrid struct {
	cols, rows int

	mainLines [][]Cell // 主屏
	altLines  [][]Cell // 备用屏（top/vim 等）
	inAlt     bool

	scrollback [][]Cell // 仅主屏滚动时收集

	scrollTop, scrollBottom int

	cursorX, cursorY       int
	savedMainX, savedMainY int // ESC 7
	savedAltX, savedAltY   int
	pendingWrap            bool

	autoWrap      bool // DECAWM
	cursorVisible bool // DECSET 25
	appCursorKeys bool // DECSET 1：方向键发送 SS3 序列
	bracketPaste  bool // DECSET 2004：粘贴包裹模式

	fg, bg color.NRGBA

	// defaultFg/defaultBg 是终端主题的默认前景色与背景色；fg/bg 保存
	// 当前 SGR 状态，可能被 ANSI 颜色临时覆盖。
	defaultFg, defaultBg color.NRGBA
	attr                 uint8

	// scheme 是 ANSI 0-15 的配色档，随默认背景的明暗切换（见 SetDefaultColors）。
	scheme termScheme

	// localHighlight 开启渲染期的本地着色层（见 term_highlight.go）。
	// 默认关闭：着色是视图层的偏好，由 View 每帧按设置写入。
	localHighlight bool

	// OnRespond 主机查询应答出口（CPR 等），由 View 接线到 PTY stdin。
	OnRespond func(string)
}

// NewTerminalGrid 创建 cols x rows 网格，默认主屏、全屏滚动区。
func NewTerminalGrid(cols, rows int) *TerminalGrid {
	if cols < 2 {
		cols = 2
	}
	if rows < 2 {
		rows = 2
	}
	g := &TerminalGrid{
		cols:          cols,
		rows:          rows,
		autoWrap:      true,
		cursorVisible: true,
		fg:            termDefaultFg,
		bg:            termDefaultBg,
		defaultFg:     termDefaultFg,
		defaultBg:     termDefaultBg,
		scheme:        schemeForBackground(termDefaultBg),
	}
	g.mainLines = g.allocLines()
	g.altLines = g.allocLines()
	g.resetMargins()
	return g
}

func (g *TerminalGrid) allocLines() [][]Cell {
	lines := make([][]Cell, g.rows)
	for i := range lines {
		lines[i] = g.blankLine()
	}
	return lines
}

func (g *TerminalGrid) blankLine() []Cell {
	line := make([]Cell, g.cols)
	for i := range line {
		line[i] = Cell{Rune: ' ', Fg: g.fg, Bg: g.bg}
	}
	return line
}

func (g *TerminalGrid) resetMargins() {
	g.scrollTop = 0
	g.scrollBottom = g.rows - 1
}

func (g *TerminalGrid) curLines() *[][]Cell {
	if g.inAlt {
		return &g.altLines
	}
	return &g.mainLines
}

func (g *TerminalGrid) blankCell() Cell {
	return Cell{Rune: ' ', Fg: g.fg, Bg: g.bg}
}

// ---------- termSink 实现 ----------

// Print 在光标处打印 rune（含 DECAWM 延迟自动换行语义：
// 写满最后一列时光标视觉钉在行尾并置 pending 标记，
// 下一个可打印字符才真正换行/滚动，与 xterm 行为一致）。
func (g *TerminalGrid) Print(r rune) {
	lines := *g.curLines()
	if g.pendingWrap {
		g.pendingWrap = false
		g.cursorX = 0
		g.Index()
		lines = *g.curLines() // 滚动可能替换底层数组
	}
	if g.cursorY >= g.rows {
		g.clampCursorY()
	}
	if g.cursorX > g.cols-1 {
		g.cursorX = g.cols - 1
	}
	lines[g.cursorY][g.cursorX] = Cell{Rune: r, Fg: g.fg, Bg: g.bg, Attr: g.attr}
	if g.cursorX >= g.cols-1 {
		if g.autoWrap {
			g.pendingWrap = true
		}
	} else {
		g.cursorX++
	}
}

func (g *TerminalGrid) Bell() {}

func (g *TerminalGrid) Backspace() {
	g.pendingWrap = false
	if g.cursorX > 0 {
		g.cursorX--
	}
}

func (g *TerminalGrid) HorizontalTab() {
	g.pendingWrap = false
	next := (g.cursorX/8 + 1) * 8
	if next >= g.cols {
		next = g.cols - 1
	}
	g.cursorX = next
}

func (g *TerminalGrid) CarriageReturn() {
	g.pendingWrap = false
	g.cursorX = 0
}

// LineFeed 即 IND（索引）：向下移动或在区域底部触发区域上滚。
// PTY 的 ONLCR 已由服务端把 \n 转为 \r\n，此处保持纯索引语义。
func (g *TerminalGrid) LineFeed() {
	g.pendingWrap = false
	g.Index()
}

func (g *TerminalGrid) Index() {
	if g.cursorY == g.scrollBottom {
		g.scrollRegionUp(1)
	} else if g.cursorY < g.rows-1 {
		g.cursorY++
	}
	g.clampCursorY()
}

func (g *TerminalGrid) NextLine() {
	g.CarriageReturn()
	g.Index()
}

func (g *TerminalGrid) ReverseIndex() {
	g.pendingWrap = false
	if g.cursorY == g.scrollTop {
		g.scrollRegionDown(1)
	} else if g.cursorY > 0 {
		g.cursorY--
	}
}

func (g *TerminalGrid) SaveCursor() {
	if g.inAlt {
		g.savedAltX, g.savedAltY = g.cursorX, g.cursorY
	} else {
		g.savedMainX, g.savedMainY = g.cursorX, g.cursorY
	}
}

func (g *TerminalGrid) RestoreCursor() {
	if g.inAlt {
		g.cursorX, g.cursorY = clampInt(g.savedAltX, 0, g.cols-1), clampInt(g.savedAltY, 0, g.rows-1)
	} else {
		g.cursorX, g.cursorY = clampInt(g.savedMainX, 0, g.cols-1), clampInt(g.savedMainY, 0, g.rows-1)
	}
	g.pendingWrap = false
}

// FullReset 对应 ESC c（RIS）：清双屏、复位全部状态；保留回滚历史。
func (g *TerminalGrid) FullReset() {
	g.fg, g.bg, g.attr = g.defaultFg, g.defaultBg, 0
	g.mainLines = g.allocLines()
	g.altLines = g.allocLines()
	g.inAlt = false
	g.scrollback = g.scrollback[:0]
	g.resetMargins()
	g.cursorX, g.cursorY = 0, 0
	g.pendingWrap = false
	g.autoWrap = true
	g.cursorVisible = true
	g.appCursorKeys = false
	g.bracketPaste = false
}

func (g *TerminalGrid) SetTitle(string) {}

// SetLocalHighlight 开关渲染期本地着色（提示符与关键字）。只影响读取路径上的
// run 切分，不改动网格里的单元格颜色，所以关掉即恢复远端原样、无需重绘历史。
func (g *TerminalGrid) SetLocalHighlight(on bool) { g.localHighlight = on }

// SetDefaultColors 更新终端主题的默认前景色和背景色，并按新背景的明暗
// 切换 ANSI 0-15 的配色档（浅底用浅档，深底用深档）。
// 已经写入网格的默认色与基础色同步换档，明确由 256 色/真彩色设置的颜色保持不变。
func (g *TerminalGrid) SetDefaultColors(fg, bg color.NRGBA) {
	scheme := schemeForBackground(bg)
	if g.defaultFg == fg && g.defaultBg == bg && g.scheme == scheme {
		return
	}
	oldFg, oldBg, oldScheme := g.defaultFg, g.defaultBg, g.scheme
	g.defaultFg, g.defaultBg, g.scheme = fg, bg, scheme
	// 换档时把旧的 0-15 搬到新档的同槽位：浅底留着深板那套粉彩，ls 的目录色
	// 与可执行文件色就几乎看不见；深底留着浅板的深色则沉成一团。
	var remap map[color.NRGBA]color.NRGBA
	if oldScheme != scheme {
		newBase := scheme.base16()
		remap = make(map[color.NRGBA]color.NRGBA, 16)
		for i, c := range oldScheme.base16() {
			// 先到先得：深档的 0-7 与 8-15 有多对同色（它用加粗而不是换色做「亮色」），
			// 让普通档先落位，SGR 32 这类常见码才会搬到浅档的绿而不是亮绿。
			if _, seen := remap[c]; !seen {
				remap[c] = newBase[i]
			}
		}
	}
	mapColor := func(c, oldDef, newDef color.NRGBA) color.NRGBA {
		if c == oldDef {
			return newDef
		}
		if next, ok := remap[c]; ok {
			return next
		}
		return c
	}
	replaceLine := func(line []Cell) {
		for x := range line {
			line[x].Fg = mapColor(line[x].Fg, oldFg, fg)
			line[x].Bg = mapColor(line[x].Bg, oldBg, bg)
		}
	}
	replace := func(lines [][]Cell) {
		for y := range lines {
			replaceLine(lines[y])
		}
	}
	replace(g.mainLines)
	replace(g.altLines)
	for i := range g.scrollback {
		replaceLine(g.scrollback[i])
	}
	g.fg = mapColor(g.fg, oldFg, fg)
	g.bg = mapColor(g.bg, oldBg, bg)
}

// OnRespond 由视图注入：主机查询（CPR 等）的应答出口，写入 PTY stdin。
// 为 nil 时应答静默丢弃。
func (g *TerminalGrid) Respond(s string) {
	if g.OnRespond != nil {
		g.OnRespond(s)
	}
}

// SetMode 处理 DECSET(?n h)/DECRST(?n l)。
func (g *TerminalGrid) SetMode(mode int, enable bool) {
	switch mode {
	case 1:
		g.appCursorKeys = enable
	case 7:
		g.autoWrap = enable
		if !enable {
			g.pendingWrap = false
		}
	case 25:
		g.cursorVisible = enable
	case 47:
		g.useAltScreen(enable, false)
	case 1047:
		g.useAltScreen(enable, enable) // 关闭时先清备用屏
	case 1049:
		g.useAltScreen(enable, false)
		if enable {
			g.SaveCursor()
		} else {
			g.RestoreCursor()
		}
	case 2004:
		g.bracketPaste = enable
	}
}

func (g *TerminalGrid) useAltScreen(enter, clearOnExit bool) {
	if enter == g.inAlt {
		return
	}
	if !enter && clearOnExit {
		g.clearLines(&g.altLines)
	}
	g.inAlt = enter
	g.pendingWrap = false
	g.resetMargins()
	g.cursorX, g.cursorY = 0, 0
}

func (g *TerminalGrid) clearLines(target *[][]Cell) {
	*target = g.allocLines()
}

// CSI 派发：实现光标移动、擦除、插入删除、滚动与 SGR。
func (g *TerminalGrid) CSI(private byte, params []int, final byte) {
	if private != 0 && private != '?' {
		return // '>' '=' '<' 私有序列忽略
	}
	switch final {
	case 'A': // CUU
		g.cursorY -= paramOr(params, 0, 1)
		g.clampCursorY()
	case 'B': // CUD
		g.cursorY += paramOr(params, 0, 1)
		g.clampCursorY()
	case 'C': // CUF
		g.pendingWrap = false
		g.cursorX += paramOr(params, 0, 1)
		g.clampCursorX()
	case 'D': // CUB
		g.pendingWrap = false
		g.cursorX -= paramOr(params, 0, 1)
		g.clampCursorX()
	case 'E': // CNL
		g.cursorY += paramOr(params, 0, 1)
		g.clampCursorY()
		g.cursorX = 0
		g.pendingWrap = false
	case 'F': // CPL
		g.cursorY -= paramOr(params, 0, 1)
		g.clampCursorY()
		g.cursorX = 0
		g.pendingWrap = false
	case 'G', '`': // CHA/HPA
		g.pendingWrap = false
		g.cursorX = clampInt(paramOr(params, 0, 1)-1, 0, g.cols-1)
	case 'H', 'f': // CUP/HVP
		g.pendingWrap = false
		g.cursorY = clampInt(paramOr(params, 0, 1)-1, 0, g.rows-1)
		g.cursorX = clampInt(paramOr(params, 1, 1)-1, 0, g.cols-1)
	case 'd': // VPA
		g.pendingWrap = false
		g.cursorY = clampInt(paramOr(params, 0, 1)-1, 0, g.rows-1)
	case 'J':
		g.eraseDisplay(paramOr(params, 0, 0))
	case 'K':
		g.eraseLine(paramOr(params, 0, 0))
	case 'L':
		g.insertLines(paramOr(params, 0, 1))
	case 'M':
		g.deleteLines(paramOr(params, 0, 1))
	case 'P':
		g.deleteChars(paramOr(params, 0, 1))
	case '@':
		g.insertChars(paramOr(params, 0, 1))
	case 'X': // ECH
		n := paramOr(params, 0, 1)
		end := clampInt(g.cursorX+n, 0, g.cols)
		for x := g.cursorX; x < end; x++ {
			(*g.curLines())[g.cursorY][x] = g.blankCell()
		}
	case 'S':
		g.scrollRegionUp(paramOr(params, 0, 1))
	case 'T':
		g.scrollRegionDown(paramOr(params, 0, 1))
	case 'm':
		g.applySGR(params)
	case 'n': // DSR
		switch paramOr(params, 0, 0) {
		case 5:
			g.Respond("\x1b[0n")
		case 6:
			g.Respond("\x1b[" + itoa(g.cursorY+1) + ";" + itoa(g.cursorX+1) + "R")
		}
	case 'r': // DECSTBM
		top := paramOr(params, 0, 1) - 1
		bottom := paramOr(params, 1, g.rows) - 1
		if top < 0 {
			top = 0
		}
		if bottom > g.rows-1 {
			bottom = g.rows - 1
		}
		if top < bottom {
			g.scrollTop, g.scrollBottom = top, bottom
			g.cursorX, g.cursorY = 0, g.scrollTop
			g.pendingWrap = false
		}
	case 's':
		g.SaveCursor()
	case 'u':
		g.RestoreCursor()
	case 'h', 'l':
		// 非 private 的 ANSI 模式（IRM 等）暂不支持，安全忽略。
	}
}

// ---------- 擦除 / 插入删除 / 滚动 ----------

func (g *TerminalGrid) eraseDisplay(mode int) {
	lines := *g.curLines()
	switch mode {
	case 0: // 光标到末尾
		g.eraseLineRange(g.cursorX, g.cols)
		for y := g.cursorY + 1; y < g.rows; y++ {
			g.fillBlanks(lines[y], 0, g.cols)
		}
	case 1: // 开头到光标（含光标）
		for y := 0; y < g.cursorY; y++ {
			g.fillBlanks(lines[y], 0, g.cols)
		}
		g.eraseLineRange(0, g.cursorX+1)
	case 2, 3: // 整屏（3 额外清回滚）
		for y := range lines {
			g.fillBlanks(lines[y], 0, g.cols)
		}
		if mode == 3 && !g.inAlt {
			g.scrollback = g.scrollback[:0]
		}
	}
}

func (g *TerminalGrid) eraseLine(mode int) {
	switch mode {
	case 0:
		g.eraseLineRange(g.cursorX, g.cols)
	case 1:
		g.eraseLineRange(0, g.cursorX+1)
	case 2:
		g.eraseLineRange(0, g.cols)
	}
}

func (g *TerminalGrid) eraseLineRange(from, to int) {
	if from < 0 {
		from = 0
	}
	if to > g.cols {
		to = g.cols
	}
	if from >= to || g.cursorY < 0 || g.cursorY >= g.rows {
		return
	}
	g.fillBlanks((*g.curLines())[g.cursorY], from, to)
}

func (g *TerminalGrid) fillBlanks(line []Cell, from, to int) {
	blank := g.blankCell()
	for x := from; x < to; x++ {
		line[x] = blank
	}
}

// insertLines 在光标行插入 n 个空行，区域内底部行被挤出丢弃。
func (g *TerminalGrid) insertLines(n int) {
	if g.cursorY < g.scrollTop || g.cursorY > g.scrollBottom {
		return
	}
	lines := *g.curLines()
	for i := 0; i < n; i++ {
		blank := g.blankLine()
		copy(lines[g.cursorY:g.scrollBottom], lines[g.cursorY+1:g.scrollBottom+1])
		lines[g.scrollBottom] = blank
	}
}

// deleteLines 删除光标起 n 行，区域内底部补空行。
func (g *TerminalGrid) deleteLines(n int) {
	if g.cursorY < g.scrollTop || g.cursorY > g.scrollBottom {
		return
	}
	lines := *g.curLines()
	for i := 0; i < n; i++ {
		copy(lines[g.cursorY:g.scrollBottom], lines[g.cursorY+1:g.scrollBottom+1])
		lines[g.scrollBottom] = g.blankLine()
	}
}

func (g *TerminalGrid) deleteChars(n int) {
	line := (*g.curLines())[g.cursorY]
	for x := g.cursorX; x < g.cols; x++ {
		src := x + n
		if src >= g.cols {
			line[x] = g.blankCell()
		} else {
			line[x] = line[src]
		}
	}
}

func (g *TerminalGrid) insertChars(n int) {
	line := (*g.curLines())[g.cursorY]
	for x := g.cols - 1; x >= g.cursorX; x-- {
		src := x - n
		if src < g.cursorX {
			line[x] = g.blankCell()
		} else {
			line[x] = line[src]
		}
	}
}

// scrollRegionUp 区域内上滚 n 行；全屏上滚且为主屏时推入回滚缓冲。
func (g *TerminalGrid) scrollRegionUp(n int) {
	full := g.scrollTop == 0 && g.scrollBottom == g.rows-1
	lines := *g.curLines()
	for i := 0; i < n; i++ {
		if full && !g.inAlt {
			g.pushScrollback(lines[0])
		}
		copy(lines[g.scrollTop:g.scrollBottom], lines[g.scrollTop+1:g.scrollBottom+1])
		lines[g.scrollBottom] = g.blankLine()
	}
}

// scrollRegionDown 区域内下滚 n 行。
func (g *TerminalGrid) scrollRegionDown(n int) {
	lines := *g.curLines()
	for i := 0; i < n; i++ {
		copy(lines[g.scrollTop+1:g.scrollBottom+1], lines[g.scrollTop:g.scrollBottom])
		lines[g.scrollTop] = g.blankLine()
	}
}

func (g *TerminalGrid) pushScrollback(line []Cell) {
	const maxColsKeep = 512 // 限制回滚行宽度，防止异常宽行撑爆内存
	keep := line
	if len(keep) > maxColsKeep {
		keep = keep[:maxColsKeep]
	}
	cp := make([]Cell, len(keep))
	copy(cp, keep)
	g.scrollback = append(g.scrollback, cp)
	if len(g.scrollback) > MaxScrollback {
		g.scrollback = g.scrollback[len(g.scrollback)-MaxScrollback:]
	}
}

// ---------- SGR 颜色 ----------

// applySGR 处理 SGR 参数序列，支持 38/48 扩展色并消耗其附加参数。
func (g *TerminalGrid) applySGR(params []int) {
	for i := 0; i < len(params); i++ {
		v := params[i]
		if v < 0 {
			v = 0
		}
		switch {
		case v == 0:
			g.fg, g.bg, g.attr = g.defaultFg, g.defaultBg, 0
		case v == 1:
			g.attr |= attrBold
		case v == 4:
			g.attr |= attrUnderline
		case v == 7:
			g.attr |= attrInverse
		case v == 21 || v == 22:
			g.attr &^= attrBold
		case v == 24:
			g.attr &^= attrUnderline
		case v == 27:
			g.attr &^= attrInverse
		case v >= 30 && v <= 37:
			g.fg = g.scheme.color(v - 30)
		case v == 38 || v == 48:
			col, consumed := g.extendedColor(params[i:])
			if consumed > 0 {
				i += consumed
				if v == 38 {
					g.fg = col
				} else {
					g.bg = col
				}
			}
		case v == 39:
			g.fg = g.defaultFg
		case v >= 40 && v <= 47:
			g.bg = g.scheme.color(v - 40)
		case v == 49:
			g.bg = g.defaultBg
		case v >= 90 && v <= 97:
			g.fg = g.scheme.color(v - 90 + 8)
		case v >= 100 && v <= 107:
			g.bg = g.scheme.color(v - 100 + 8)
		}
	}
}

// extendedColor 解析 38;5;n / 38;2;r;g;b，返回颜色与其额外消耗的参数个数。
func (g *TerminalGrid) extendedColor(rest []int) (color.NRGBA, int) {
	if len(rest) < 2 {
		return g.defaultFg, 0
	}
	switch rest[1] {
	case 5:
		if len(rest) >= 3 {
			idx := rest[2]
			if idx < 0 {
				idx = 0
			}
			if idx > 255 {
				idx = 255
			}
			return g.scheme.color(idx), 2
		}
	case 2:
		if len(rest) >= 5 {
			r := clampInt(rest[2], 0, 255)
			green := clampInt(rest[3], 0, 255)
			b := clampInt(rest[4], 0, 255)
			return color.NRGBA{R: uint8(r), G: uint8(green), B: uint8(b), A: 0xFF}, 4
		}
	}
	return g.defaultFg, 0
}

// ---------- 尺寸与视图输出 ----------

// Resize 调整网格尺寸：内容顶部对齐保留，光标与滚动区收敛到界内。
func (g *TerminalGrid) Resize(cols, rows int) {
	cols = clampInt(cols, 2, 1024)
	rows = clampInt(rows, 2, 512)
	if cols == g.cols && rows == g.rows {
		return
	}
	g.mainLines = g.resizeLines(g.mainLines, cols, rows)
	g.altLines = g.resizeLines(g.altLines, cols, rows)
	g.cols, g.rows = cols, rows
	g.resetMargins()
	g.cursorX = clampInt(g.cursorX, 0, cols-1)
	g.cursorY = clampInt(g.cursorY, 0, rows-1)
	g.pendingWrap = false
}

func (g *TerminalGrid) resizeLines(lines [][]Cell, cols, rows int) [][]Cell {
	oldRows := len(lines)
	var out [][]Cell
	if cap(lines) >= rows {
		out = lines[:rows]
		// Drop references to rows removed by a shrink so a later frame does not
		// retain the old terminal surface unnecessarily.
		for i := rows; i < oldRows; i++ {
			lines[i] = nil
		}
		for i := oldRows; i < rows; i++ {
			out[i] = nil
		}
	} else {
		out = make([][]Cell, rows)
		copy(out, lines)
	}

	for y := 0; y < rows; y++ {
		if y >= oldRows || out[y] == nil {
			out[y] = g.blankLineForSize(cols)
			continue
		}
		row := out[y]
		oldLen := len(row)
		if cap(row) < cols {
			fresh := make([]Cell, cols)
			copy(fresh, row)
			row = fresh
		} else {
			row = row[:cols]
		}
		for x := oldLen; x < cols; x++ {
			row[x] = g.blankCell()
		}
		out[y] = row
	}
	return out
}

func (g *TerminalGrid) blankLineForSize(cols int) []Cell {
	line := make([]Cell, cols)
	for i := range line {
		line[i] = g.blankCell()
	}
	return line
}

// TotalRows 返回「回滚缓冲 + 当前屏」总行数（备用屏无回滚概念）。
func (g *TerminalGrid) TotalRows() int {
	if g.inAlt {
		return g.rows
	}
	return len(g.scrollback) + g.rows
}

// ScrollbackLen 返回回滚缓冲行数。
func (g *TerminalGrid) ScrollbackLen() int { return len(g.scrollback) }

// VisibleRows 返回自底部向上 offset 行开始、共 count 行的样式化文本。
// offset=0 表示跟随实时底部。返回行数可能小于 count（内容不足时）。
// 本地着色开关打开时在这里追加一层 run 切分，网格内的单元格始终是远端原样。
func (g *TerminalGrid) VisibleRows(offset, count int) []([]Run) {
	if count <= 0 {
		return nil
	}
	total := g.TotalRows()
	start := total - offset - count
	if start < 0 {
		start = 0
	}
	out := make([]([]Run), 0, count)
	for gi := start; gi < total && gi < start+count; gi++ {
		var line []Cell
		if g.inAlt || gi < len(g.scrollback) {
			if g.inAlt {
				line = g.altLines[gi]
			} else {
				line = g.scrollback[gi]
			}
		} else {
			line = g.mainLines[gi-len(g.scrollback)]
		}
		runs := buildRuns(line, g.scheme)
		if g.localHighlight {
			runs = highlightRuns(runs, g.defaultFg, g.scheme)
		}
		out = append(out, runs)
	}
	return out
}

// buildRuns 将一行单元格合并为同样式 run；行尾空白截断；
// attrInverse 在此烘焙为前后景互换，简化视图绘制。
func buildRuns(line []Cell, scheme termScheme) []Run {
	runs := make([]Run, 0, 8)
	lastEnd := 0
	flush := func(end int) {
		seg := line[lastEnd:end]
		text := strings.TrimRight(stringOf(seg), " ")
		if text == "" {
			return
		}
		runs = append(runs, makeRun(text, seg[0], lastEnd, scheme))
	}
	for x := 1; x <= len(line); x++ {
		if x == len(line) || styleKey(line[x]) != styleKey(line[x-1]) {
			flush(x)
			if x < len(line) {
				lastEnd = x
			}
		}
	}
	// 全空行也要产出空 run 以保持行结构（调用方按高度画行）。
	if len(runs) == 0 {
		fg, bg := termDefaultFg, termDefaultBg
		if len(line) > 0 {
			fg, bg = line[0].Fg, line[0].Bg
		}
		runs = append(runs, Run{Text: "", Fg: fg, Bg: bg})
	}
	return runs
}

// makeRun 生成渲染 run：反显在此交换前后景，加粗按配色档做提亮/压暗。
func makeRun(text string, c Cell, startCol int, scheme termScheme) Run {
	fg, bg := c.Fg, c.Bg
	if c.Attr&attrInverse != 0 {
		fg, bg = bg, fg
	}
	if c.Attr&attrBold != 0 {
		fg = scheme.bold(fg)
	}
	return Run{Text: text, Fg: fg, Bg: bg, Attr: c.Attr, StartCol: startCol}
}

// styleKey 是单元格样式分组键：仅包含影响视觉样式的字段，
// 不含字符本身（否则无法合并同样式连续文本）；
// 反显已折算进前后景参与分组。
func styleKey(c Cell) uint64 {
	fg, bg := c.Fg, c.Bg
	attr := int(c.Attr) & int(attrBold|attrUnderline)
	if c.Attr&attrInverse != 0 {
		fg, bg = bg, fg
		attr |= 1 << 8 // 反显标记位（超出 uint8 位域，避免与常规属性冲突）
	}
	return uint64(fg.R)<<56 | uint64(fg.G)<<48 | uint64(fg.B)<<40 |
		uint64(bg.R)<<32 | uint64(bg.G)<<24 | uint64(bg.B)<<16 |
		uint64(attr)<<8
}

func stringOf(cells []Cell) string {
	var b strings.Builder
	b.Grow(len(cells))
	for _, c := range cells {
		if c.Rune == 0 {
			b.WriteByte(' ')
		} else {
			b.WriteRune(c.Rune)
		}
	}
	return b.String()
}

// ---------- 只读访问器（视图层使用） ----------

func (g *TerminalGrid) Cols() int            { return g.cols }
func (g *TerminalGrid) Rows() int            { return g.rows }
func (g *TerminalGrid) CursorX() int         { return g.cursorX }
func (g *TerminalGrid) CursorY() int         { return g.cursorY }
func (g *TerminalGrid) CursorVisible() bool  { return g.cursorVisible }
func (g *TerminalGrid) AppCursorKeys() bool  { return g.appCursorKeys }
func (g *TerminalGrid) BracketedPaste() bool { return g.bracketPaste }
func (g *TerminalGrid) InAltScreen() bool    { return g.inAlt }

// ---------- 工具 ----------

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func (g *TerminalGrid) clampCursorX() { g.cursorX = clampInt(g.cursorX, 0, g.cols-1) }
func (g *TerminalGrid) clampCursorY() { g.cursorY = clampInt(g.cursorY, 0, g.rows-1) }
