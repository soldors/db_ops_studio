package components

import (
	"hash/fnv"
	"image"
	"sort"
	"strconv"
	"strings"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"

	gio "gioui.org/layout"

	"db_ops_studio/internal/ui/theme"
)

// DataGrid 的排序不改写调用方给的 Rows：网格内部维护一份「视图行号 → g.Rows 下标」
// 的置换，因此 OnRowClick 回调收到的始终是调用方自己那份切片的下标，
// 导出、按 Seq 反查事件等既有语义不受影响。

// headerResizeSlop 是表头列边界两侧可拖动调宽的容差（px），
// 与 boundaryAt 的判定和排序点击区的内缩量共用。
const headerResizeSlop = 6

// SetSort 设置排序列（col < 0 取消排序）与方向，并把视口退回顶部。
func (g *DataGrid) SetSort(col int, asc bool) {
	if col < 0 || col >= len(g.Columns) {
		g.clearSort()
		return
	}
	if g.sorted && g.sortCol == col && g.sortAsc == asc {
		return
	}
	g.sorted = true
	g.sortCol = col
	g.sortAsc = asc
	g.order = nil
	g.sortSig = 0
	// 立刻重排：表头箭头本帧就会变化，若等到下一次 Layout 才重建置换，
	// 同一帧里会出现「新表头 + 旧行序」。
	g.refreshOrder()
	g.ScrollTo(0)
}

// clearSort 退回调用方给定的原始行序。
func (g *DataGrid) clearSort() {
	g.sorted = false
	g.sortCol = -1
	g.sortAsc = true
	g.order = nil
	g.sortSig = 0
}

// SortColumn 返回当前排序列下标，-1 表示未排序。
func (g *DataGrid) SortColumn() int {
	if !g.sorted {
		return -1
	}
	return g.sortCol
}

// SortAscending 报告当前是否升序；未排序时返回 true。
func (g *DataGrid) SortAscending() bool { return !g.sorted || g.sortAsc }

// toggleSort 点击表头：同列在升/降/取消之间循环，换列从升序开始。
func (g *DataGrid) toggleSort(col int) {
	if col < 0 || col >= len(g.Columns) || !g.Columns[col].Sortable {
		return
	}
	switch {
	case g.sortCol != col:
		g.SetSort(col, true)
	case g.sortAsc:
		g.SetSort(col, false)
	default:
		g.SetSort(-1, true)
	}
}

// ensureHeaderClicks 为每列表头懒建点击手势，槽位数与 Columns 对齐。
func (g *DataGrid) ensureHeaderClicks() {
	if len(g.headerClicks) >= len(g.Columns) {
		return
	}
	g.headerClicks = append(g.headerClicks, make([]gesture.Click, len(g.Columns)-len(g.headerClicks))...)
}

// processHeaderSort 处理一列表头的点击排序。
//
// 命中区左右各内缩 headerResizeSlop（与 boundaryAt 的 ±6px 同值），因此列边界那条
// 窄带整个落在表头点击区之外，会下穿到 processHeaderResize 注册的整条拖动带：
// 拖动调宽照旧生效，而且手势不会被两处同时消费——若改用 pointer.PassOp 透传，
// gesture.Click 在「按下与抬起同格」时就会发 KindClick（它不校验拖拽距离），
// 拖完列宽顺带翻了一次排序。
func (g *DataGrid) processHeaderSort(gtx gio.Context, col int) {
	g.ensureHeaderClicks()
	if col < 0 || col >= len(g.headerClicks) {
		return
	}
	click := &g.headerClicks[col]
	width, height := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	if slop := headerResizeSlop * 2; width > slop {
		area := clip.Rect{
			Min: image.Pt(headerResizeSlop, 0),
			Max: image.Pt(width-headerResizeSlop, height),
		}.Push(gtx.Ops)
		event.Op(gtx.Ops, click)
		area.Pop()
	}
	for {
		e, ok := click.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick {
			g.toggleSort(col)
			break
		}
	}
	if click.Hovered() {
		// 排序列表头给手型光标，与拖动列宽的 EastWestResize 区分开。
		pointer.CursorPointer.Add(gtx.Ops)
	}
}

// 排序箭头是表头里的一个独立 Rigid，宽度由下面这两个串决定。
// 列宽测量要预留同样的宽度（见 sortHeaderAllowancePx），所以两处共用常量，
// 不靠字面量互相同步。
const (
	sortArrowAsc  = " ↑"
	sortArrowDesc = " ↓"
)

// sortIndicator 返回排序列标题后缀的箭头，未排序时为空。
func (g *DataGrid) sortIndicator(col int) string {
	if !g.sorted || g.sortCol != col {
		return ""
	}
	if g.sortAsc {
		return sortArrowAsc
	}
	return sortArrowDesc
}

// sortHeaderAllowancePx 是箭头在表头里占的像素宽度，与列无关（表头字体固定），
// 整轮测量算一次即可。
func (g *DataGrid) sortHeaderAllowancePx(gtx gio.Context, th *theme.Theme, ops *op.Ops) int {
	widest := 0
	for _, arrow := range []string{sortArrowAsc, sortArrowDesc} {
		if w := g.measureTextPx(gtx, th, ops, Column{}, arrow, true); w > widest {
			widest = w
		}
	}
	return widest
}

// sortSignature 只取「行数 + 排序列首尾单元格」：调用方要么整份替换 Rows，
// 要么在尾部追加/从头裁剪（跟踪表窗口），这两种变化都能被它抓到，
// 于是每帧的代价是几次字符串拼接，而不是整表比较。
func (g *DataGrid) sortSignature() uint64 {
	var b strings.Builder
	b.WriteString(strconv.Itoa(len(g.Rows)))
	b.WriteByte('|')
	if g.sorted {
		b.WriteString(strconv.Itoa(g.sortCol))
		b.WriteByte('|')
		if g.sortAsc {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	} else {
		b.WriteString("-|1")
	}
	b.WriteByte('|')
	if n := len(g.Rows); n > 0 {
		b.WriteString(g.Rows[0].Cell(g.sortCol))
		b.WriteByte('|')
		b.WriteString(g.Rows[n-1].Cell(g.sortCol))
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(b.String()))
	return h.Sum64()
}

// refreshOrder 重建「视图行号 → Rows 下标」的置换。
//
// 只有排序走指纹门控（refreshSortOrder）：任一列筛选生效时每帧重建（refreshFilteredOrder），
// 因为新流进来的行必须扫过一遍才知道它匹不匹配，指纹省不掉这趟扫描。
func (g *DataGrid) refreshOrder() {
	if !g.FilterActive() {
		g.refreshSortOrder()
		return
	}
	g.refreshFilteredOrder()
}

// refreshSortOrder 是「只排序、不筛选」的快路径：数据与排序状态都没动就沿用上一帧的置换。
func (g *DataGrid) refreshSortOrder() {
	if !g.sorted || g.sortCol < 0 || g.sortCol >= len(g.Columns) || len(g.Rows) < 2 {
		g.order = nil
		return
	}
	sig := g.sortSignature()
	if sig == g.sortSig && len(g.order) == len(g.Rows) {
		return
	}
	order := make([]int, len(g.Rows))
	for i := range order {
		order[i] = i
	}
	col, asc, rows := g.sortCol, g.sortAsc, g.Rows
	sort.SliceStable(order, func(a, b int) bool {
		c := compareCells(rows[order[a]].Cell(col), rows[order[b]].Cell(col))
		if c == 0 {
			return false
		}
		if asc {
			return c < 0
		}
		return c > 0
	})
	g.order = order
	g.sortSig = sig
}

// compareCells 按「空值最后 → 数值 → 忽略大小写的文本」比较两个单元格。
// 表格里存的是展示文本，"1,024"、"312 ms"、"99.9%" 都要按数值排，
// 而 "15:04:05"、"2026-09-21" 这类含日期的串不能按数值截断理解。
func compareCells(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	na, oka := parseCellNumber(a)
	nb, okb := parseCellNumber(b)
	switch {
	case oka && okb:
		if na < nb {
			return -1
		}
		if na > nb {
			return 1
		}
	case oka != okb:
		// 数值列与文本列混排时，数字排在前面，同侧再按文本比。
		if oka {
			return -1
		}
		return 1
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// parseCellNumber 解析「数字主体 + 可选单位」。后缀里再出现数字即判非数值，
// 这样日期、区间、时间串都会落到文本比较上。
func parseCellNumber(raw string) (float64, bool) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, ",", ""))
	if s == "" || strings.ContainsRune(s, ':') {
		return 0, false
	}
	i := 0
	if s[i] == '+' || s[i] == '-' {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	if i == start {
		return 0, false
	}
	for j := i; j < len(s); j++ {
		if s[j] >= '0' && s[j] <= '9' {
			return 0, false
		}
	}
	v, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// visibleCount 是本帧真正渲染的行数。置换为 nil 表示恒等映射——「既没排序也没筛选」
// 的常态因此一分钱分配都不花，代价是所有按下标取行的地方都得问它，不能再看 len(Rows)。
//
// 判据只能是 nil，不能是「长度为 0」：命中 0 行的筛选也产出一条空置换，
// 用长度判定会把「一行都不该画」渲染成「全画」——见 refreshFilteredOrder 末尾那笔。
func (g *DataGrid) visibleCount() int {
	if g.order == nil {
		return len(g.Rows)
	}
	return len(g.order)
}

// dataIndex 把视图行号换成 g.Rows 下标，越界返回 -1。
func (g *DataGrid) dataIndex(view int) int {
	if g.order == nil {
		if view < 0 || view >= len(g.Rows) {
			return -1
		}
		return view
	}
	if view < 0 || view >= len(g.order) {
		return -1
	}
	return g.order[view]
}
