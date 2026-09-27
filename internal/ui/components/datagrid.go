package components

import (
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"image/color"
	"io"
	"strings"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/theme"
)

// Column 定义 DataGrid 列。Width > 0 为固定列宽，Flex > 0 为弹性列，
// 两者都不设时为自适应列：宽度按内容测量，落在
// [theme.ColumnMinWidth, MaxWidth] 区间，超出上限的部分由单元格省略号呈现，
// 用户拖动表头边界后即把该列改写为固定宽度。
type Column struct {
	Title string
	Width unit.Dp
	Flex  float32
	// MaxWidth 覆盖自适应列的宽度上限，0 表示取 theme.ColumnMaxWidth。
	// 仅对自适应列有意义。
	MaxWidth unit.Dp
	// Mono 为 true 时该列用等宽字体渲染，保证数值逐位对齐。
	Mono bool
	// Heat 非空时该列渲染为"数值 + 行内热力条"（原型 .metric-bar）。
	Heat *Heat
	// Sortable 为 true 时点击该列表头可按本列排序（升 → 降 → 取消）。
	// 排序只改变视图顺序，Rows 与调用方自己的下标始终不变。
	Sortable bool
	// Filterable 为 true 时右键该列表头会弹出动作菜单（复制列名 / 筛选本列）。
	// 与 Sortable 同形：只改变视图顺序与可见行数，Rows、列宽与导出都不受影响。
	// 默认关闭——序号列那类「显示行号而不是数据」的列既筛不动也没有列名可复制。
	Filterable bool
}

// autoFit 报告该列是否处于自适应宽度模式。
func (c Column) autoFit() bool {
	return c.Width <= 0 && c.Flex <= 0
}

// maxAutoWidth 返回自适应列的上限宽度。
func (c Column) maxAutoWidth() unit.Dp {
	if c.MaxWidth > 0 {
		return c.MaxWidth
	}
	return theme.ColumnMaxWidth
}

// Row 是 DataGrid 的一行。Cells 数量应与列数一致。
type Row struct {
	Cells     []string
	BadgeKind []BadgeKind // 与 Cells 等长；0 表示普通文本，负数表示表头
	Selected  bool
}

// DataGrid 基于 gio.List 实现仅渲染可见行的高密度只读表格。
// 支持列排序（Column.Sortable）与列筛选（Column.Filterable）；两者都只改变视图，
// 不打乱调用方传入的 Rows，点击与复制回调拿到的始终是 Rows 的原始下标。
// 筛选生效时视图行数少于 Rows，凡是「按行数」做事的地方都必须走 visibleCount()，
// 否则视口会停在被筛掉的区间上。
type DataGrid struct {
	Columns []Column
	Rows    []Row
	// OnRowClick 设置后，表格行变为可点击行。回调参数是 Rows 下标。
	OnRowClick func(index int)
	// OnCellCopy 在用户选中单元格并按 Ctrl+C 后回调。
	OnCellCopy func(value string)
	// OnColumnCopy 在用户从表头右键菜单里点「复制列名」后回调，参数是该列标题原样。
	// 刻意不复用 OnCellCopy：宿主给它的文案是「已复制字段结果」，混用会让状态栏
	// 说不清刚才复制的到底是格子的值还是列名。
	OnColumnCopy func(name string)

	list             widget.List
	hScroll          widget.Scrollbar
	hOffset          float32
	contentW         int
	viewportW        int
	rowClicks        []widget.Clickable
	cellGestures     [][]gesture.Click
	gridTag          int
	selectedRow      int
	selectedCol      int
	selectedWholeRow bool
	headerTag        int
	headerDrag       gesture.Drag
	headerClicks     []gesture.Click
	resizeCol        int
	resizeStartX     float32
	resizeStartW     unit.Dp
	scrollEndPending bool
	lastRowCount     int
	// autoWidths 缓存自适应列本帧的列宽（含单元格内边距），下标与 Columns 对齐。
	autoWidths []unit.Dp
	// autoSig 是上次测量时的输入指纹，用于跳过重复的整表文本测量。
	autoSig uint64
	// sorted 为 false 时按 Rows 原序渲染；置真后 sortCol/sortAsc 才有效，
	// 这样零值 DataGrid 也不会莫名奇妙排到第 0 列。
	sorted  bool
	sortCol int
	sortAsc bool
	// order 是「视图位置 → Rows 下标」的置换，未排序时为 nil。
	order []int
	// sortSig 是上次重建置换时的输入指纹，用于跳过重复排序。
	sortSig uint64
	// filters 是「列下标 → 筛选原文」，只含已生效的列。存原文而不是归一化结果，
	// 是因为重新打开面板时输入框要回填用户敲过的那串字（含逗号与大小写）。
	filters map[int]string
	// filterScan 是 filters 本帧的扁平副本（列下标 + 归一化查询串）。逐行判定走它
	// 而不是 map：每行 range 一次 map 就要新建一次迭代器，而筛选是每帧
	// 「行数 × 活跃列」的热路径。
	filterScan []filterTarget
	// orderBuf 是置换的底层数组，跨帧复用。筛选生效时置换每帧重建（见 refreshOrder
	// 的注释），复用让它落在零分配上；代价是按行数留一块 int 切片（1 万行 ≈ 80KB）。
	orderBuf []int
	// colWidthBuf 缓存本帧各列的像素宽度（列边界命中与筛选浮层定位共用），
	// 跨帧复用底层数组，所以每列都必须落值。
	colWidthBuf []int
	// filterPanel 是列筛选浮层的运行时状态，见 datagrid_filter.go。
	filterPanel filterPanelState
	// headerMenu 是表头右键弹出的那块动作菜单，见 datagrid_header_menu.go。
	// 与筛选面板互斥：两块浮层同时开着，面板的输入框还持着焦而 Esc 仍活着，
	// 用户按一次 Esc 只会关掉看得见的那一块。
	headerMenu ActionMenu
	// headerMenuCol 是菜单当前服务哪一列，位置每帧按该列的列宽与横滚算，不缓存。
	headerMenuCol int
	// headerMenuHadGridFocus 记住「右键弹菜单那一刻，网格是不是持焦」。
	// vendored widget/button.go:157-160 让每一颗 widget.Clickable 在**按下**时
	// 就发出 key.FocusCmd 抢走键盘焦点，于是「点复制列名」这一下会把焦点从网格
	// 格级选中那里挪走，clearSelectionIfUnfocused 在下一帧就把选中抹掉。这里 latch
	// 住原主，菜单存续期间每帧把焦点要回来（见 datagrid_header_menu.go）。
	headerMenuHadGridFocus bool
}

// filterPanelState 是列筛选浮层（表头右键弹出那块）的运行时状态。
type filterPanelState struct {
	open   bool
	col    int // 面板当前服务哪一列；位置每帧按该列的列宽与横滚算，不缓存
	editor widget.Editor
	// dismissTag 是「点面板外即收起」的整片透传区标签。
	dismissTag int
	// cardTag 是面板自身那一块的命中区。没有它，点在面板内边距（内缩 Pad8/Pad6）
	// 上的按下会穿过空白落到 dismissTag 上——浮层刚被自己收到的那次按下关掉，
	// 用户视角就是「点了一下面板边框它就没了」。
	cardTag int
	// tags 按列登记表头右键命中区，槽位数与 Columns 对齐（与 headerClicks 同一手法：
	// append 会换底层数组，取地址前必须先扩到位）。
	tags []int
	// clear / clearAll 常驻而非每帧新建：Clickable 要跨帧活着才收得到一次完整点击。
	clear    Button
	clearAll Button
}

// cellPaint 返回结果网格一格的底色、文字色与「要不要铺底」。三档的优先级是
// 选中 > 悬停 > 静止：选中格是全表最强标记，指针再划过它也不能被中性灰盖掉。
// 底色一律走 OptionVisual，站点不再自行挑 token；静止档刻意不铺底，
// 让表格能嵌在任何宿主表面上（原型 tbody 直接落在 bg 上）。
func cellPaint(selected, hovered bool) (bg, fg color.NRGBA, fill bool) {
	switch {
	case selected:
		bg, fg = OptionVisual(true, false)
		return bg, fg, true
	case hovered:
		bg, _ = OptionVisual(false, true)
		return bg, theme.ColorOnSurface, true
	}
	return color.NRGBA{}, theme.ColorOnSurface, false
}

// cellState 收拢「这一格该铺哪一档」的两处输入：选中按 Rows 下标判（它跟着数据走，
// 排序后仍是同一格被选中），悬停按视图槽位判（它跟着屏幕上那块几何位置走）。
// 两者下标体系不同，混用就会在排序之后把高亮刷到别的行上，所以只留这一个入口。
// 挂了 OnRowClick 的表不分配 cellGestures，于是悬停恒为 false——那类表在行一级铺底。
func (g *DataGrid) cellState(index, view, col int) (bg, fg color.NRGBA, fill bool) {
	selected := g.selectedRow == index && (g.selectedWholeRow || g.selectedCol == col)
	return cellPaint(selected, g.cellHovered(view, col))
}

// centeredCell keeps the full grid-cell bounds while laying out its content
// with unconstrained vertical minimums, then centers that content explicitly.
// Gio labels otherwise honor the row's exact height constraint as their own
// text box, which makes the glyphs appear top-aligned in compact rows.
func centeredCell(gtx gio.Context, w gio.Widget) gio.Dimensions {
	width, height := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	childGtx := gtx
	childGtx.Constraints.Min.X = 0
	childGtx.Constraints.Min.Y = 0
	macro := op.Record(gtx.Ops)
	dims := w(childGtx)
	call := macro.Stop()
	y := (height - dims.Size.Y) / 2
	if y < 0 {
		y = 0
	}
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return gio.Dimensions{
		Size:     image.Pt(width, height),
		Baseline: dims.Baseline + y,
	}
}

func NewDataGrid(columns []Column, rows []Row) *DataGrid {
	g := &DataGrid{
		Columns:       columns,
		Rows:          rows,
		list:          widget.List{List: gio.List{Axis: gio.Vertical}},
		selectedRow:   -1,
		selectedCol:   -1,
		resizeCol:     -1,
		headerMenuCol: -1,
	}
	g.clearSort()
	return g
}

func (g *DataGrid) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// DataGrid 必须是垂直滚动列表；默认 gio.List.Axis 是 Horizontal。
	g.list.Axis = gio.Vertical
	// 自适应列宽必须先于内容宽度确定：表头、行与拖动命中区共用同一份测量结果。
	g.refreshAutoWidths(gtx, th)
	// 置换必须先于任何按下标取行的代码重建：点击处理、行布局与选中态共用它。
	g.refreshOrder()
	// 收起筛选浮层的判定放在最前：同一次右键按下会既命中「面板外」又命中另一列的
	// 表头，先收后开才落在「面板跟着这一次右键换列」上，反过来就会被自己关掉。
	g.processFilterDismiss(gtx)
	// 菜单用同一条「先收后开」纪律，且必须排在 layoutHeader 之前：它自己的收起判定
	// 排在帧末的 layoutAt 里，而表头右键在那之前就已经把 open 置真了——顺序反了的话，
	// 换列右键会先重开菜单、再被同一帧的收起区当成一次外部点击当场关掉。
	g.processHeaderMenuDismiss(gtx)
	views := g.visibleCount()
	g.syncRowPosition()

	// 点击处理必须先于行布局，保证同帧内选中态一致。
	if g.OnRowClick != nil {
		g.ensureRowClicks(views)
		for i := 0; i < views; i++ {
			if !g.rowClicks[i].Clicked(gtx) {
				continue
			}
			// 视图行号 → Rows 下标：调用方用回调参数索引自己那份切片，
			// 排序只能改变呈现顺序，不能改变它拿到的下标。
			data := g.dataIndex(i)
			if data < 0 {
				continue
			}
			// Update the visual selection before laying out rows. The callback
			// may update the owner's selection, but that state is only reflected
			// in Rows after the next refresh.
			for j := range g.Rows {
				g.Rows[j].Selected = j == data
			}
			g.OnRowClick(data)
		}
	}
	// gridTag 只服务于键盘焦点。裸 event.Op 会把命中区绑定到当前的根区域（整窗），
	// 而它比导航栏更晚注册、又不是 pass-through，会截断命中测试，使视图一旦包含
	// 表格就吞掉导航栏/标题栏的全部指针事件。限定在表格自身范围内才与视觉一致。
	focusArea := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &g.gridTag)
	focusArea.Pop()
	g.processKeyboard(gtx)

	listStyle := material.List(th.Theme, &g.list)
	listStyle.AnchorStrategy = material.Overlay
	listStyle.Track.Color = theme.ColorSurfaceContainerHigh
	listStyle.Indicator.Color = theme.ColorPrimary
	listStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer

	g.viewportW = gtx.Constraints.Max.X
	if g.viewportW < 1 {
		g.viewportW = gtx.Constraints.Min.X
	}
	g.contentW = g.gridContentWidth(gtx)
	if g.contentW < g.viewportW {
		g.contentW = g.viewportW
	}
	if g.contentW <= g.viewportW {
		g.hOffset = 0
	}
	maxOffset := float32(g.contentW - g.viewportW)
	if g.hOffset > maxOffset {
		g.hOffset = maxOffset
	}
	if g.hOffset < 0 {
		g.hOffset = 0
	}

	start, end := float32(0), float32(1)
	if g.contentW > g.viewportW {
		start = g.hOffset / float32(g.contentW)
		end = (g.hOffset + float32(g.viewportW)) / float32(g.contentW)
		if end > 1 {
			end = 1
		}
	}
	hScrollStyle := material.Scrollbar(th.Theme, &g.hScroll)
	hScrollStyle.Track.Color = theme.ColorSurfaceContainerHigh
	hScrollStyle.Indicator.Color = theme.ColorPrimary
	hScrollStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer
	var hDistance float32
	dims := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return g.layoutHorizontal(gtx, func(gtx gio.Context) gio.Dimensions {
				return g.layoutHeader(gtx, th)
			}, g.viewportW, g.contentW)
		}),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			if g.scrollEndPending {
				// Keep short result sets anchored at the top. Only enable the
				// end anchor once rows exceed the visible viewport.
				rowHeight := gtx.Dp(theme.RowHeight)
				if rowHeight <= 0 {
					rowHeight = int(theme.RowHeight)
				}
				if views*rowHeight > gtx.Constraints.Max.Y {
					g.list.ScrollToEnd = true
					g.list.Position.BeforeEnd = false
				} else {
					g.list.ScrollToEnd = false
					g.list.ScrollTo(0)
				}
				g.scrollEndPending = false
			}
			return listStyle.Layout(gtx, views, func(gtx gio.Context, index int) gio.Dimensions {
				return g.layoutHorizontal(gtx, func(gtx gio.Context) gio.Dimensions {
					return g.layoutRow(gtx, th, index)
				}, g.viewportW, g.contentW)
			})
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if g.contentW <= g.viewportW {
				return gio.Dimensions{}
			}
			dims := hScrollStyle.Layout(gtx, gio.Horizontal, start, end)
			hDistance = g.hScroll.ScrollDistance()
			return dims
		}),
	)
	if hDistance != 0 {
		g.hOffset += hDistance * float32(g.contentW)
		if g.hOffset < 0 {
			g.hOffset = 0
		}
		if g.hOffset > maxOffset {
			g.hOffset = maxOffset
		}
	}
	// 列筛选浮层排在最后绘制（内部 op.Defer），才不会被表头、行与横向滚动条盖住。
	g.layoutFilterOverlay(gtx, th)
	// 表头菜单与面板互斥，同帧只可能有一块开着，所以两者的先后只影响谁在上面，
	// 不影响可见行为；排在面板之后是为了与「后开的压在上面」这条直觉一致。
	g.layoutHeaderMenuOverlay(gtx, th)
	g.clearSelectionIfUnfocused(gtx)
	return dims
}

// clearSelectionIfUnfocused 在网格不持有键盘焦点的那一帧抹掉格级选中。
// 格级选中唯一的消费者是 Ctrl+C，而它挂在 key.Filter{Focus: &g.gridTag} 上：焦点一旦
// 落到编辑器或别的控件，复制路径当场失效，屏幕上那块主色底就成了没有任何功能跟着的残影。
//
// 这里不需要「本帧刚点中」那道闩：点格子时发的 FocusCmd 走的是立即生效路径（路由器在
// e==nil 时把新状态并入 changes[0]，而 Source.Focused 读的正是 changes[0]），所以赋值
// 那一帧末尾 Focused 已经是真。这条不是推断——把闩拆掉后四条闸门仍然全绿，且实测在同帧
// 先让别的控件领走自己的 key.FocusEvent 也拦不住它立即生效。
func (g *DataGrid) clearSelectionIfUnfocused(gtx gio.Context) {
	if gtx.Focused(&g.gridTag) {
		return
	}
	g.selectedRow = -1
	g.selectedCol = -1
	g.selectedWholeRow = false
}

// 自适应列宽最多测量前 autoFitSampleRows 行：更长的值一律以省略号呈现，
// 抽样足以定出宽度档位，而整表文本排版的代价会随结果集线性增长。
const autoFitSampleRows = 200

// autoFitBudget 限制一轮测量的总排版次数。SELECT * 可能一次给出上百列，
// 逐列扫满 200 行会让结果集落地那一帧明显卡顿，因此列数越多每列分到的行越少。
const autoFitBudget = 4000

// measureUnbounded 是文本测量用的"无限宽"上限。Gio 把约束 Max 为 0 解释成
// 零宽裁剪，因此不能直接传空约束，否则所有测量结果都是 0。
const measureUnbounded = 1 << 20

// refreshAutoWidths 在影响自适应列宽的输入发生变化时重新测量，避免每帧重排文本。
func (g *DataGrid) refreshAutoWidths(gtx gio.Context, th *theme.Theme) {
	sig := g.autoSignature()
	if sig == g.autoSig && len(g.autoWidths) == len(g.Columns) {
		return
	}
	g.autoSig = sig
	g.autoWidths = make([]unit.Dp, len(g.Columns))
	sample := g.autoFitSample()
	var scratch op.Ops
	arrowPx := g.sortHeaderAllowancePx(gtx, th, &scratch)
	for i := range g.Columns {
		if !g.Columns[i].autoFit() {
			continue
		}
		scratch.Reset()
		g.autoWidths[i] = g.measureColumn(gtx, th, i, &scratch, sample, arrowPx)
	}
}

// autoSignature 汇总所有影响自适应列宽的输入：列定义与采样单元格的内容。
// 指纹逐字节混合，所以「等长但字形更宽」的替换（20 个 M 换成 20 个 i）也会重测；
// 代价是一遍纯字节扫描，比排版便宜三个数量级，而漏掉重测的代价是列宽长期偏窄一档。
// 长度也要单独入指纹，否则跨行的字节流拼接会让 ["ab","c"] 与 ["a","bc"] 撞成同一个值。
func (g *DataGrid) autoSignature() uint64 {
	const (
		offset64 = uint64(14695981039346656037)
		prime64  = uint64(1099511628211)
	)
	var h uint64 = offset64
	mix := func(v uint64) { h = (h ^ v) * prime64 }
	mix(uint64(len(g.Columns)))
	mix(uint64(len(g.Rows)))
	sample := g.autoFitSample()
	for i := range g.Columns {
		col := g.Columns[i]
		if !col.autoFit() {
			continue
		}
		for b := 0; b < len(col.Title); b++ {
			mix(uint64(col.Title[b]))
		}
		mix(uint64(col.MaxWidth))
		if col.Mono {
			mix(1)
		}
		if col.Heat != nil {
			mix(2)
		}
		if col.Sortable {
			// 可排序列要为箭头预留宽度，这个开关本身也影响列宽。
			mix(3)
		}
		for r := 0; r < sample; r++ {
			cell := g.Rows[r].Cell(i)
			mix(uint64(len(cell)))
			for b := 0; b < len(cell); b++ {
				mix(uint64(cell[b]))
			}
		}
	}
	return h
}

// TextBytes 汇总网格当前持有的单元格文本字节数，只给内存取证日志用。
// 它分不清哪些字符串与别处共享（结果集和网格就共用同一批），所以跨模块相加会重复计入。
func (g *DataGrid) TextBytes() int64 {
	var n int64
	for _, row := range g.Rows {
		for _, cell := range row.Cells {
			n += int64(len(cell))
		}
	}
	return n
}

// autoFitSample 给出本轮每列最多采样的行数。测量与指纹必须共用它，否则指纹
// 覆盖不到的行改动会被漏掉。
func (g *DataGrid) autoFitSample() int {
	rows := autoFitSampleRows
	auto := 0
	for i := range g.Columns {
		if g.Columns[i].autoFit() {
			auto++
		}
	}
	if auto > 0 && autoFitBudget/auto < rows {
		rows = autoFitBudget / auto
	}
	if rows < 1 {
		rows = 1
	}
	if len(g.Rows) < rows {
		rows = len(g.Rows)
	}
	return rows
}

// measureColumn 按"表头与采样单元格中最宽者 + 左右内边距"给出列宽，
// 并夹在 [ColumnMinWidth, MaxWidth] 内。sample 是本轮采样的行数。
// arrowPx 是排序箭头的宽度：可排序列把它算进表头那一侧，标题与箭头才同时放得下。
func (g *DataGrid) measureColumn(gtx gio.Context, th *theme.Theme, index int, ops *op.Ops, sample, arrowPx int) unit.Dp {
	col := g.Columns[index]
	pad := gtx.Dp(theme.Pad8) * 2
	textPx := g.measureTextPx(gtx, th, ops, col, col.Title, true)
	if col.Sortable {
		textPx += arrowPx
	}
	if col.Heat != nil {
		// 热力条列的宽度由条本身决定，与数值文本长度无关；条宽之外仍留单元格内边距，
		// 否则 112dp 的条会在 8dp 内缩后压到相邻列上。
		if w := gtx.Dp(theme.HeatBarWidth); w > textPx {
			textPx = w
		}
	}
	limit := gtx.Dp(col.maxAutoWidth())
	for r := 0; r < sample; r++ {
		if w := g.measureTextPx(gtx, th, ops, col, g.Rows[r].Cell(index), false); w > textPx {
			textPx = w
		}
		// 已经顶到上限：继续扫描只会得到同一个结果。
		if textPx+pad >= limit {
			break
		}
	}
	width := textPx + pad
	if min := gtx.Dp(theme.ColumnMinWidth); width < min {
		width = min
	}
	if width > limit {
		width = limit
	}
	// 用 PxToDp 而不是除以 PxPerDp：离屏渲染的 Metric 允许为零，直接除会得到 Inf 宽度。
	return gtx.Metric.PxToDp(width)
}

// measureTextPx 在一条独立的 op 流上按自然宽度排版一次文本，只取像素宽度。
// 上限必须是有限大值：Gio 把 Max 为 0 当作零宽裁剪，会让所有测量返回 0。
func (g *DataGrid) measureTextPx(gtx gio.Context, th *theme.Theme, ops *op.Ops, col Column, text string, header bool) int {
	mgtx := gtx
	mgtx.Ops = ops
	mgtx.Constraints = gio.Constraints{Max: image.Pt(measureUnbounded, measureUnbounded)}
	lbl := material.Body1(th.Theme, text)
	lbl.MaxLines = 1
	if header {
		// 表头比正文小一号并加粗，宽度需按表头自己的字体测量。
		lbl.TextSize = theme.FontLabel
		lbl.Font.Weight = font.SemiBold
	} else {
		lbl.TextSize = theme.FontTable
		if col.Mono {
			lbl.Font = theme.CurrentEditorFont()
		}
	}
	return lbl.Layout(mgtx).Size.X
}

// resolvedWidth 返回某列本帧占用的宽度（dp）；弹性列返回 0，由 Flex 分配剩余空间。
func (g *DataGrid) resolvedWidth(index int) unit.Dp {
	if index < 0 || index >= len(g.Columns) {
		return 0
	}
	col := g.Columns[index]
	if col.Width > 0 {
		return col.Width
	}
	if !col.autoFit() {
		return 0
	}
	if index < len(g.autoWidths) && g.autoWidths[index] > 0 {
		return g.autoWidths[index]
	}
	// 尚未测量（例如直接调用宽度函数的测试）：按下限保底，避免出现 0 宽列。
	return theme.ColumnMinWidth
}

// syncRowPosition repairs the persistent list state when a filtered result
// changes size. Gio's list keeps its Position between frames; after an empty
// result it can retain a negative Offset, which puts newly returned rows
// outside the viewport even though Rows is non-empty.
//
// 行数取 visibleCount 而不是 len(Rows)：筛选同样会让「列表记住的视口」落在视图之外，
// 症状与换结果集时一模一样。
func (g *DataGrid) syncRowPosition() {
	rowCount := g.visibleCount()
	if rowCount == 0 {
		g.list.ScrollToEnd = false
		g.scrollEndPending = false
		g.list.ScrollTo(0)
		g.lastRowCount = 0
		return
	}

	if g.lastRowCount == 0 {
		if g.list.ScrollToEnd {
			// Re-enter the end-anchor from a clean position. The list will
			// resolve the actual last visible row during its next Layout.
			g.list.Position.First = 0
			g.list.Position.Offset = 0
			g.list.Position.BeforeEnd = false
		} else {
			g.list.ScrollTo(0)
		}
	} else if g.list.Position.First >= rowCount || g.list.Position.Offset < 0 {
		if g.list.ScrollToEnd && !g.list.Position.BeforeEnd {
			g.list.Position.First = 0
			g.list.Position.Offset = 0
		} else {
			g.list.ScrollTo(0)
		}
	}
	g.lastRowCount = rowCount
}

func (g *DataGrid) layoutHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(theme.HeaderRowHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	return Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		g.processHeaderResize(gtx)
		// 不能用 gio.Center 包裹整行，否则 Flex 列会按自然宽度布局，
		// 结果集弹性列会被压成 0，只剩固定的序号列可见。
		if gtx.Constraints.Max.X > 0 {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
		}
		return g.layoutCells(gtx, th, func(gtx gio.Context, i int) gio.Dimensions {
			if g.Columns[i].Sortable {
				g.processHeaderSort(gtx, i)
			}
			if g.Columns[i].Filterable {
				g.processHeaderRightClick(gtx, i)
			}
			sorted := g.sorted && g.sortCol == i
			lbl := material.Body1(th.Theme, g.Columns[i].Title)
			if sorted {
				// 排序列用「主色墨」标出方向，其余表头保持 Outline 灰。
				// 这里必须走 OnPrimaryContainer 而不是 Primary：Primary 是**填充色**
				// （#3B82F6 设计给实心按钮配白字），拿它当文字在表头底上只有 4.67:1，
				// 比弱化档的灰还淡——2026-09-23 抬灰档之后出现的就是这个反转。
				// OnPrimaryContainer 在表头底上 6.75（深）/ 7.41（浅），重新压过灰档。
				lbl.Color = theme.ColorOnPrimaryContainer
			} else {
				lbl.Color = theme.ColorOutline
			}
			lbl.TextSize = theme.FontLabel
			lbl.Font.Weight = font.SemiBold
			lbl.MaxLines = 1
			content := lbl.Layout
			if sorted {
				// 箭头单独占一格：窄列（如 64dp 的 SPID）标题被截断时，
				// 排序方向仍然看得见——把箭头并进标题文本会被省略号一起吃掉。
				arrow := material.Body1(th.Theme, g.sortIndicator(i))
				arrow.Color = theme.ColorOnPrimaryContainer
				arrow.TextSize = theme.FontLabel
				arrow.Font.Weight = font.SemiBold
				arrow.MaxLines = 1
				content = func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Flexed(1, lbl.Layout),
						gio.Rigid(arrow.Layout),
					)
				}
			}
			inset := gio.Inset{Left: unit.Dp(theme.Pad8), Right: unit.Dp(theme.Pad8)}
			// 表头这条横线是网格与外框相接的边界，用与外框同档的 BorderLight；行分隔线
			// 走另一档（五成强度 OutlineVariant），两者混用会让表头看着像又一行数据。
			dims := g.gridCell(gtx, centeredCell(gtx, func(gtx gio.Context) gio.Dimensions {
				return inset.Layout(gtx, content)
			}), theme.ColorBorderLight)
			if g.columnFiltered(i) {
				// 生效标记只改这条线，不改标题颜色、不加图标：主色标题 + 箭头是
				// 「排序列」独占的语言，两态叠在同一列时各自留痕才互不冒充。
				g.paintFilterBand(gtx, dims.Size)
			}
			return dims
		})
	})
}

func (g *DataGrid) processHeaderResize(gtx gio.Context) {
	for {
		e, ok := g.headerDrag.Update(gtx.Metric, gtx.Source, gesture.Horizontal)
		if !ok {
			break
		}
		switch e.Kind {
		case pointer.Press:
			g.beginHeaderResize(gtx, e.Position.X)
		case pointer.Drag:
			if g.resizeCol >= 0 && g.resizeCol < len(g.Columns) {
				width := float32(gtx.Dp(g.resizeStartW)) + e.Position.X - g.resizeStartX
				minWidth := float32(gtx.Dp(theme.ColumnMinWidth))
				if width < minWidth {
					width = minWidth
				}
				g.Columns[g.resizeCol].Width = gtx.Metric.PxToDp(int(width))
			}
		case pointer.Release, pointer.Cancel:
			g.resizeCol = -1
		}
	}
	event.Op(gtx.Ops, &g.headerTag)
	g.headerDrag.Add(gtx.Ops)
	if g.resizeCol >= 0 {
		pointer.CursorEastWestResize.Add(gtx.Ops)
	}
}

// beginHeaderResize 命中列边界后进入拖拽，并把当前宽度记为拖拽起点。
// 自适应列的宽度不写在 Column.Width 里，必须从测量缓存取值，否则一拖就会
// 从保底宽度重新开始，列宽在按下瞬间跳变。
func (g *DataGrid) beginHeaderResize(gtx gio.Context, x float32) {
	col, ok := g.boundaryAt(gtx, x)
	if !ok {
		return
	}
	g.resizeCol = col
	g.resizeStartX = x
	g.resizeStartW = g.resolvedWidth(col)
	if g.resizeStartW <= 0 {
		g.resizeStartW = theme.FlexMinWidth
	}
}

func (g *DataGrid) boundaryAt(gtx gio.Context, x float32) (int, bool) {
	// 空结果集的表头带照样会被排版（新页签跑一条失败 SQL 时就是这种形态），
	// 而 widths 的长度跟着 Columns 走：不挡住的话 widths[:len(widths)-1] 就是
	// [: -1]，一次点击直接把进程带走。
	widths := g.columnPixelWidths(gtx)
	if len(widths) < 2 {
		return -1, false
	}
	position := float32(0)
	for i, width := range widths[:len(widths)-1] {
		position += float32(width)
		if x >= position-headerResizeSlop && x <= position+headerResizeSlop {
			return i, true
		}
	}
	return -1, false
}

func (g *DataGrid) processKeyboard(gtx gio.Context) {
	for {
		e, ok := gtx.Event(
			key.FocusFilter{Target: &g.gridTag},
			key.Filter{Focus: &g.gridTag, Name: "C", Required: key.ModShortcut},
		)
		if !ok {
			break
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press || g.selectedRow < 0 || g.selectedCol < 0 || g.selectedRow >= len(g.Rows) {
			continue
		}
		if ke.Modifiers.Contain(key.ModShortcut) && ke.Name == "C" {
			value := copySelectionText(g.Rows[g.selectedRow], g.selectedCol, g.selectedWholeRow)
			gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(value))})
			if g.OnCellCopy != nil {
				g.OnCellCopy(value)
			}
		}
	}
}

func copySelectionText(row Row, col int, wholeRow bool) string {
	if wholeRow {
		return strings.Join(row.Cells, " ")
	}
	return row.Cell(col)
}

func (g *DataGrid) layoutHorizontal(gtx gio.Context, w gio.Widget, viewportWidth, contentWidth int) gio.Dimensions {
	if viewportWidth <= 0 || contentWidth <= 0 {
		return w(gtx)
	}
	childGtx := gtx
	childGtx.Constraints.Min.X = contentWidth
	childGtx.Constraints.Max.X = contentWidth
	macro := op.Record(gtx.Ops)
	dims := w(childGtx)
	call := macro.Stop()
	defer clip.Rect{Max: image.Pt(viewportWidth, dims.Size.Y)}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(-int(g.hOffset), 0)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return gio.Dimensions{Size: image.Pt(viewportWidth, dims.Size.Y), Baseline: dims.Baseline}
}

func (g *DataGrid) gridContentWidth(gtx gio.Context) int {
	width := 0
	for i, col := range g.Columns {
		if fixed := gtx.Dp(g.resolvedWidth(i)); fixed > 0 {
			width += fixed
			continue
		}
		if col.Flex > 0 {
			// Flex columns need a real minimum width. Without this, a wide
			// result set (for example SELECT *) compresses every field into
			// the row-number column's remaining pixels.
			width += gtx.Dp(theme.FlexMinWidth)
		}
	}
	if width == 0 {
		return gtx.Constraints.Max.X
	}
	return width
}

func (g *DataGrid) columnPixelWidths(gtx gio.Context) []int {
	if len(g.colWidthBuf) < len(g.Columns) {
		g.colWidthBuf = make([]int, len(g.Columns))
	}
	widths := g.colWidthBuf[:len(g.Columns)]
	totalFixed := 0
	totalFlex := float32(0)
	for i, col := range g.Columns {
		if fixed := gtx.Dp(g.resolvedWidth(i)); fixed > 0 {
			widths[i] = fixed
			totalFixed += fixed
			continue
		}
		// 缓冲跨帧复用，所以每个下标都必须落值：弹性列先记 0，第二轮再按剩余空间填。
		widths[i] = 0
		if col.Flex > 0 {
			totalFlex += col.Flex
		}
	}
	remaining := g.contentW - totalFixed
	if remaining < 0 {
		remaining = 0
	}
	for i, col := range g.Columns {
		if col.Width <= 0 && col.Flex > 0 && totalFlex > 0 {
			widths[i] = int(float32(remaining) * col.Flex / totalFlex)
		}
	}
	return widths
}

// layoutRow 的 index 是「视图行号」；行内容、选中态与回调都用它换算出的 Rows 下标，
// 手势槽位则保持按视图行号分配。
func (g *DataGrid) layoutRow(gtx gio.Context, th *theme.Theme, view int) gio.Dimensions {
	index := g.dataIndex(view)
	if index < 0 {
		return gio.Dimensions{}
	}
	row := g.Rows[index]
	gtx.Constraints.Min.Y = gtx.Dp(theme.RowHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y

	rowWidget := func(gtx gio.Context) gio.Dimensions {
		if g.OnRowClick == nil {
			g.ensureCellGestures(g.visibleCount(), len(g.Columns))
		}
		divider := theme.ColorOutlineVariant
		divider.A = 0x80 // 原型 divide-darkops-border/50：行分隔线只用五成强度
		body := func(gtx gio.Context) gio.Dimensions {
			// 与表头保持同一横向约束，让每个结果列参与剩余空间分配。
			if gtx.Constraints.Max.X > 0 {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
			}
			return g.layoutCells(gtx, th, func(gtx gio.Context, i int) gio.Dimensions {
				if g.OnRowClick == nil {
					g.processCellGesture(gtx, view, index, i)
				}
				// 选中格走 OptionVisual 的选中档：底色与文字色一对，都跟强调色走。
				// 原来是单层主色 20% 蒙色、文字不动，浅底上蒙完只剩一点蓝味，看着像
				// 中性灰高亮，和下拉候选/菜单项/列表行的选中档也对不上。
				// 行带（row.Selected）与悬停刻意比它弱：「哪一格被选中」是全表最强标记。
				cellBg, cellFg, fill := g.cellState(index, view, i)
				cell := func(gtx gio.Context) gio.Dimensions {
					return centeredCell(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Inset{Left: unit.Dp(theme.Pad8), Right: unit.Dp(theme.Pad8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							if len(row.BadgeKind) > i && row.BadgeKind[i] != BadgeNone {
								return gio.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
									return (Badge{Text: row.Cell(i), Kind: row.BadgeKind[i]}).Layout(gtx, th)
								})
							}
							if i < len(g.Columns) && g.Columns[i].Heat != nil {
								if v, isNum := ParseHeatValue(row.Cell(i)); isNum {
									return HeatCell(gtx, th, v, *g.Columns[i].Heat)
								}
							}
							lbl := material.Body1(th.Theme, row.Cell(i))
							lbl.Color = cellFg
							lbl.TextSize = theme.FontTable
							if i < len(g.Columns) && g.Columns[i].Mono {
								lbl.Font = theme.CurrentEditorFont()
							}
							lbl.MaxLines = 1
							return lbl.Layout(gtx)
						})
					})
				}
				if fill {
					return g.gridCell(gtx, Background(gtx, cellBg, cell), divider)
				}
				return g.gridCell(gtx, cell(gtx), divider)
			})
		}
		// 原型 tbody 不画行底色，直接落在父容器表面上，只用 divide-y 分隔；
		// 只有悬停与选中行才需要填充，普通行留空可让表格嵌在任何容器中。
		var dims gio.Dimensions
		switch {
		case row.Selected:
			dims = Background(gtx, theme.ColorPrimaryHighlight, body)
		case view < len(g.rowClicks) && g.rowClicks[view].Hovered():
			dims = Background(gtx, theme.ColorHoverControl, body)
		default:
			dims = body(gtx)
		}
		if row.Selected {
			// 原型 .row-selected 的 border-left: 3px solid #3b82f6。
			FillRect(gtx, theme.ColorPrimary, image.Rect(0, 0, gtx.Dp(theme.ActiveBarWidth), dims.Size.Y))
		}
		return dims
	}

	if g.OnRowClick == nil {
		return rowWidget(gtx)
	}
	g.ensureRowClicks(g.visibleCount())
	return g.rowClicks[view].Layout(gtx, rowWidget)
}

// gridCell 画原型表格的分隔线：divide-y 只在单元格底边落 1px，不画竖线。
// 列之间靠留白与对齐分隔，竖线会把界面切回 SSMS 式的密集网格。
// 线在内容布局完成后绘制，不影响列宽测量与文字对齐。
func (g *DataGrid) gridCell(gtx gio.Context, dims gio.Dimensions, line color.NRGBA) gio.Dimensions {
	if dims.Size.Y > 0 {
		paint.FillShape(gtx.Ops, line, clip.Rect{
			Min: image.Pt(0, dims.Size.Y-1),
			Max: image.Pt(dims.Size.X, dims.Size.Y),
		}.Op())
	}
	return dims
}

// ScrollTo 将指定行滚动到可视区域顶部。
func (g *DataGrid) ScrollTo(index int) {
	// Clear the end-anchor first. Gio keeps ScrollToEnd as a persistent list
	// mode; leaving it enabled makes short result sets appear at the bottom
	// even after a caller requests the first row.
	g.list.ScrollToEnd = false
	g.scrollEndPending = false
	g.list.ScrollTo(index)
}

// ScrollToEnd 将列表滚动到底部，适合新增行后让新行可见且保留上方行。
func (g *DataGrid) ScrollToEnd() {
	g.scrollEndPending = true
}

// ListPosition returns the current virtual-list viewport. It is useful to
// coordinate an owner that rebuilds Rows while the grid keeps scroll state.
func (g *DataGrid) ListPosition() gio.Position {
	return g.list.Position
}

func (g *DataGrid) ensureRowClicks(n int) {
	if len(g.rowClicks) >= n {
		return
	}
	g.rowClicks = append(g.rowClicks, make([]widget.Clickable, n-len(g.rowClicks))...)
}

func (g *DataGrid) ensureCellGestures(rows, cols int) {
	if rows < 0 {
		rows = 0
	}
	if cols < 0 {
		cols = 0
	}
	if len(g.cellGestures) < rows {
		g.cellGestures = append(g.cellGestures, make([][]gesture.Click, rows-len(g.cellGestures))...)
	}
	for i := 0; i < rows; i++ {
		if len(g.cellGestures[i]) < cols {
			g.cellGestures[i] = append(g.cellGestures[i], make([]gesture.Click, cols-len(g.cellGestures[i]))...)
		}
	}
}

// cellHovered 报告「屏幕上这一格」当前有没有指针。槽位是视图行号，与 processCellGesture
// 分配手势用的同一套下标——所以排序换了 Rows 下标也不会把高亮挪到别的行上。
func (g *DataGrid) cellHovered(slot, col int) bool {
	if slot < 0 || slot >= len(g.cellGestures) || col < 0 || col >= len(g.cellGestures[slot]) {
		return false
	}
	return g.cellGestures[slot][col].Hovered()
}

// processCellGesture 的 slot 是视图行号（手势按槽位分配），row 是对应的 Rows 下标。
func (g *DataGrid) processCellGesture(gtx gio.Context, slot, row, col int) {
	if slot < 0 || slot >= len(g.cellGestures) || col < 0 || col >= len(g.cellGestures[slot]) {
		return
	}
	click := &g.cellGestures[slot][col]
	// Each cell owns its input area. This keeps selection correct when the
	// result grid is horizontally scrolled, without manual offset conversion.
	defer clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, click)
	for {
		e, ok := click.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind != gesture.KindPress && e.Kind != gesture.KindClick {
			continue
		}
		g.selectedRow = row
		g.selectedCol = col
		g.selectedWholeRow = col == 0 && e.NumClicks >= 2
		gtx.Execute(key.FocusCmd{Tag: &g.gridTag})
	}
}

func (g *DataGrid) layoutCells(gtx gio.Context, th *theme.Theme, cell func(gio.Context, int) gio.Dimensions) gio.Dimensions {
	children := make([]gio.FlexChild, 0, len(g.Columns))
	for i, col := range g.Columns {
		idx := i
		widthDp := g.resolvedWidth(i)
		cellWidget := func(gtx gio.Context) gio.Dimensions { return cell(gtx, idx) }
		if col.Flex > 0 {
			children = append(children, gio.Flexed(col.Flex, cellWidget))
		} else {
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				// widthDp 必须在循环体内复制，避免闭包捕获最后一个列定义。
				width := gtx.Dp(widthDp)
				if width > 0 {
					// 自适应与固定列都把单元格钉死在该宽度，超出部分由
					// widget.Label 的 MaxLines=1 + 省略号截断。
					gtx.Constraints.Min.X = width
					gtx.Constraints.Max.X = width
				}
				return cellWidget(gtx)
			}))
		}
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
}

func (r Row) Cell(i int) string {
	if i < 0 || i >= len(r.Cells) {
		return ""
	}
	return r.Cells[i]
}
