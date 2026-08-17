package ssh_terminal

import (
	"image/color"
	"strings"
)

// Cell 是字符网格缓冲区中的一个单元格。
type Cell struct {
	Rune rune
	Fg   color.NRGBA
	Bg   color.NRGBA
}

// TerminalGrid 是终端字符网格缓冲区（对标 Xshell 的文本重绘模型）。
type TerminalGrid struct {
	cols, rows int
	cells      [][]Cell
	cursorX    int
	cursorY    int
}

// NewTerminalGrid 创建 rows x cols 字符网格。
func NewTerminalGrid(cols, rows int) *TerminalGrid {
	g := &TerminalGrid{cols: cols, rows: rows}
	g.cells = make([][]Cell, rows)
	for i := range g.cells {
		g.cells[i] = make([]Cell, cols)
	}
	return g
}

// WriteString 写入文本，支持 '\n' 换行与简单回退。
func (g *TerminalGrid) WriteString(s string, fg, bg color.NRGBA) {
	for _, r := range s {
		switch r {
		case '\n':
			g.cursorY++
			g.cursorX = 0
		case '\r':
			g.cursorX = 0
		case '\b':
			if g.cursorX > 0 {
				g.cursorX--
			}
		default:
			if g.cursorY >= g.rows {
				g.scrollUp()
				g.cursorY = g.rows - 1
			}
			if g.cursorX >= g.cols {
				g.cursorX = 0
				g.cursorY++
				if g.cursorY >= g.rows {
					g.scrollUp()
					g.cursorY = g.rows - 1
				}
			}
			g.cells[g.cursorY][g.cursorX] = Cell{Rune: r, Fg: fg, Bg: bg}
			g.cursorX++
		}
	}
}

func (g *TerminalGrid) scrollUp() {
	copy(g.cells, g.cells[1:])
	g.cells[g.rows-1] = make([]Cell, g.cols)
}

// Lines 返回逐行文本与每行默认前景色，供 Gio 视口绘制。
func (g *TerminalGrid) Lines() []string {
	lines := make([]string, g.rows)
	for y := range g.cells {
		var b strings.Builder
		for x := 0; x < g.cols; x++ {
			c := g.cells[y][x]
			if c.Rune == 0 {
				b.WriteByte(' ')
			} else {
				b.WriteRune(c.Rune)
			}
		}
		lines[y] = strings.TrimRight(b.String(), " ")
	}
	return lines
}
