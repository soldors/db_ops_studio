package components

import (
	"fmt"
	"image"
	"sort"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// DataGrid 的列筛选：右键表头 → 该列下方弹一块覆盖层面板 → 输入即生效。
//
// 三条不变量与排序同构，也是这套代码全部复杂度的来源：
//  1. Rows 永不被改写。筛选只产出一份「视图行号 → Rows 下标」的置换，
//     所以导出、按位置反查调用方自己那份切片、OnRowClick 回调参数全部照旧。
//  2. 凡「按行数」做事的地方一律走 visibleCount()，不能再看 len(Rows)：
//     筛选生效时视图行数少于数据行数，用错就会把视口停在被筛掉的区间上。
//  3. 标记只改表头底边那条线：不占宽度（排序箭头挤掉列名那一笔已经付过学费，
//     见 §3.7），不改标题颜色（主色标题 + 箭头是「排序列」独占的语言）。

// filterTarget 是一列筛选在本帧的匹配形态：列下标 + 归一化后的查询串。
type filterTarget struct {
	col   int
	query string
}

// normalizeQuery 把用户输入折成匹配用的形态：去首尾空白、丢掉千分位逗号、ASCII 小写。
//
// 逗号要在查询侧一起丢，否则照着屏幕敲「1,240」的人永远筛不中——热力条画的是
// 「1,240」而单元格文本是「1240.0」，两侧的逗号数量本来就不一致（见 matchCellFold）。
// 大小写只折 ASCII A–Z：带重音的拉丁与西里尔两侧都不折叠，逐字节比。不对称才是真坑
// （查询侧 strings.ToLower 过、数据侧没过，等于让这类字符无论怎么敲都筛不中）。
func normalizeQuery(raw string) string {
	raw = strings.TrimSpace(raw)
	buf := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		if c := raw[i]; c != ',' {
			buf = append(buf, lowerASCII(c))
		}
	}
	return string(buf)
}

func lowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

// matchCellFold 报告 query 是否作为子串出现在 cell 里，忽略大小写与千分位逗号。
// query 必须是 normalizeQuery 过的（无逗号、已小写）。逐字节双指针，零分配。
//
// 跳逗号只在 cell 侧：查询侧的逗号已经被 normalizeQuery 丢掉，所以每遇到一个逗号
// 就推进 cell 指针而不动 query 指针。「1240.0」筛「1,24」与「1240」都命中。
func matchCellFold(cell, query string) bool {
	if query == "" {
		return true
	}
	for start := 0; start < len(cell); start++ {
		i, matched := start, 0
		for matched < len(query) && i < len(cell) {
			for i < len(cell) && cell[i] == ',' {
				i++
			}
			if i >= len(cell) || lowerASCII(cell[i]) != query[matched] {
				break
			}
			i++
			matched++
		}
		if matched == len(query) {
			return true
		}
	}
	return false
}

// SetFilter 设置某列的筛选原文（空串等于清除该列），并把视口退回顶部。
// 条件是「原样」存的：面板重开时输入框要回填用户敲过的那串字，包括大小写与逗号。
//
// 不在这里重建置换：条件生效/失效下一帧由 refreshOrder 统一处理，本帧的行序保持
// 上一帧的样子。编辑器每敲一个字都会换来新的一帧，所以这一帧的滞后看不出来，
// 而在布局中途换掉置换会让已经算好的行数与实际画出的行对不上。
func (g *DataGrid) SetFilter(col int, text string) {
	if col < 0 || col >= len(g.Columns) {
		return
	}
	if normalizeQuery(text) == "" {
		g.clearFilter(col)
		return
	}
	if g.filters == nil {
		g.filters = make(map[int]string, 1)
	}
	if g.filters[col] == text {
		return
	}
	g.filters[col] = text
	g.dropOrder()
	g.ScrollTo(0)
}

// clearFilter 撤掉一列的条件，其余列不动。
func (g *DataGrid) clearFilter(col int) {
	if len(g.filters) == 0 {
		return
	}
	if _, ok := g.filters[col]; !ok {
		return
	}
	delete(g.filters, col)
	g.dropOrder()
	g.ScrollTo(0)
}

// ClearFilters 撤掉全部列筛选。换结果集时必须调用（与 SetSort(-1, true) 并排写在
// sql_query 的 applyResult 里）：列名与列数都会变，留着旧列的条件既没有意义，
// 又会把新结果的第一行藏起来。
func (g *DataGrid) ClearFilters() {
	// 换结果集时两块浮层都得收：它们各自记着的列号属于上一份数据，列数一样时
	// 越界判定拦不住，菜单会继续朝着一列语义无关的新列名画下去。
	g.CloseFilter()
	g.headerMenu.Close()
	if len(g.filters) == 0 {
		return
	}
	g.filters = nil
	g.dropOrder()
	g.ScrollTo(0)
}

// dropOrder 让置换作废，下一帧按新的条件/排序重建。
func (g *DataGrid) dropOrder() {
	g.order = nil
	g.sortSig = 0
}

// FilterActive 报告是否有列筛选生效。宿主用它决定结果带要不要改成「共 M 行 · 命中 N」。
func (g *DataGrid) FilterActive() bool { return len(g.filters) > 0 }

// FilterCount 返回生效的筛选列数（面板决定「清除全部 (k)」这颗按钮出不出现）。
func (g *DataGrid) FilterCount() int { return len(g.filters) }

// FilterText 返回某列的筛选原文，不生效的列返回空串。
func (g *DataGrid) FilterText(col int) string { return g.filters[col] }

// VisibleRows 返回当前视图会渲染的行数：没有筛选时等于 len(Rows)。
func (g *DataGrid) VisibleRows() int { return g.visibleCount() }

// columnFiltered 报告该列是否有生效条件（表头底边要画主色短带）。
func (g *DataGrid) columnFiltered(col int) bool {
	_, ok := g.filters[col]
	return ok
}

// refreshFilteredOrder 生成「先筛后排」的置换：order 直接承载它。
//
// 每帧重建，不做指纹门控：新流进来的行必须扫过一遍才知道它匹不匹配，指纹省不掉
// 这趟扫描，能省的只有置换本身的分配——底层数组挂在 orderBuf 上跨帧复用。
func (g *DataGrid) refreshFilteredOrder() {
	targets := g.collectFilters()
	if len(targets) == 0 {
		// 条件全落在已经不存在的列上（宿主换列没清）：本帧按无筛选走，
		// collectFilters 已把它们摘掉，下一帧就是干净的排序快路径。
		g.refreshSortOrder()
		return
	}
	visible := g.orderBuf[:0]
	for i := range g.Rows {
		if rowMatches(g.Rows[i], targets) {
			visible = append(visible, i)
		}
	}
	if g.sorted && g.sortCol >= 0 && g.sortCol < len(g.Columns) && len(visible) > 1 {
		col, asc, rows := g.sortCol, g.sortAsc, g.Rows
		sort.SliceStable(visible, func(a, b int) bool {
			c := compareCells(rows[visible[a]].Cell(col), rows[visible[b]].Cell(col))
			if c == 0 {
				return false
			}
			if asc {
				return c < 0
			}
			return c > 0
		})
	}
	g.orderBuf = visible
	// nil 置换是「恒等映射」的哨兵（见 visibleCount），而 orderBuf 从没分配过时
	// visible 恰好就是 nil：命中 0 行会被读成「全命中」，整张表原样画出来。
	// 所以这里必须把它换成一块非 nil 的空置换。
	if visible == nil {
		visible = []int{}
	}
	g.order = visible
	// 指纹跟着作废：条件撤掉之后排序快路径必须重算，不能拿这份短置换当全表置换用。
	g.sortSig = 0
}

// collectFilters 把 filters 摊平成每帧复用的匹配清单，顺手摘掉失效的条件：
// 列已经不存在（宿主换了列定义却没清筛选）或归一化后为空的，都不能再参与匹配。
func (g *DataGrid) collectFilters() []filterTarget {
	g.filterScan = g.filterScan[:0]
	for col, raw := range g.filters {
		if col < 0 || col >= len(g.Columns) {
			delete(g.filters, col)
			continue
		}
		query := normalizeQuery(raw)
		if query == "" {
			delete(g.filters, col)
			continue
		}
		g.filterScan = append(g.filterScan, filterTarget{col: col, query: query})
	}
	return g.filterScan
}

// rowMatches 报告一行是否留下：多列之间是「与」，与所有表格软件的列筛选一致。
func rowMatches(row Row, targets []filterTarget) bool {
	for _, t := range targets {
		if !matchCellFold(row.Cell(t.col), t.query) {
			return false
		}
	}
	return true
}

// ensureFilterTags 按列懒建右键命中区的标签，槽位数与 Columns 对齐。
// 先扩容再取地址：append 会换底层数组，提前拿的 *int 会指向被丢弃的旧数组。
func (g *DataGrid) ensureFilterTags() {
	if len(g.filterPanel.tags) >= len(g.Columns) {
		return
	}
	g.filterPanel.tags = append(g.filterPanel.tags, make([]int, len(g.Columns)-len(g.filterPanel.tags))...)
}

// processHeaderRightClick 登记该列表头格子的右键命中区，命中后在本列下方弹动作菜单
// （菜单里第二行才是筛选面板，见 datagrid_header_menu.go）。
//
// 必须用 pointer.PassOp：这一格同时服务左键排序（processHeaderSort）与列边界拖动
// （processHeaderResize），不透传就会截断其中一路。右键本身与它们无冲突——
// gesture.Click 与 gesture.Drag 都只认 ButtonPrimary（vendored Gio 的
// gesture/gesture.go:234、:408），既不翻排序也不调宽。
func (g *DataGrid) processHeaderRightClick(gtx gio.Context, col int) {
	g.ensureFilterTags()
	if col < 0 || col >= len(g.filterPanel.tags) {
		return
	}
	tag := &g.filterPanel.tags[col]
	area := clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	pass.Pop()
	area.Pop()
	for {
		e, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press})
		if !ok {
			return
		}
		pe, ok := e.(pointer.Event)
		if !ok || !pe.Buttons.Contain(pointer.ButtonSecondary) {
			continue
		}
		g.openHeaderMenu(gtx, col)
		return
	}
}

// openFilterPanel 把面板挪到这一列下方，并回填该列已有的条件原文。
func (g *DataGrid) openFilterPanel(col int) {
	panel := &g.filterPanel
	// 互斥：菜单是面板的上一层（第一行「复制列名」、第二行进的就是这里），
	// 走进来的时候菜单该已经收了；留着的话 Esc 与点别处都只关得掉一块。
	// 诚实记一笔：这一行今天不承重——ActionMenu 的契约是「回调时已收起」
	// （layoutAt 先 m.Close() 再 OnSelect），撤掉它跑 §6.18 闸门全绿（2026-09-27 对照 B2）。
	// 留着是把「同帧只有一块浮层」这条不变式写在代码里，与 action_menu.go:87-91 同一口径。
	g.headerMenu.Close()
	panel.col = col
	panel.editor.SetText(g.FilterText(col))
	// 光标落到文本末尾：回填之后接着打字，而不是从第一个字符前插。
	n := panel.editor.Len()
	panel.editor.SetCaret(n, n)
	panel.open = true
}

// CloseFilter 收起面板，条件一律保留——收起的是这块浮层，不是筛选本身。
// 要清条件得用面板里的「清除本列」。
func (g *DataGrid) CloseFilter() {
	g.filterPanel.open = false
}

// processFilterDismiss 处理「点面板外即收起」。放在 Layout 最前面判定：同一次右键
// 按下会既命中「面板外」又命中另一列的表头，先收后开才落在「面板跟着这一次右键换列」
// 上，反过来就会刚弹出来就被自己关掉。
func (g *DataGrid) processFilterDismiss(gtx gio.Context) {
	if !g.filterPanel.open {
		return
	}
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &g.filterPanel.dismissTag, Kinds: pointer.Press})
		if !ok {
			return
		}
		if _, ok := e.(pointer.Event); !ok {
			continue
		}
		g.CloseFilter()
		return
	}
}

// layoutFilterOverlay 录制面板内容并 op.Defer 到本帧最后绘制：它要压在表头、行与
// 横向滚动条之上，又不能参与布局尺寸（否则面板一出现就把表格挤矮一截）。
func (g *DataGrid) layoutFilterOverlay(gtx gio.Context, th *theme.Theme) {
	panel := &g.filterPanel
	if !panel.open {
		return
	}
	if panel.col >= len(g.Columns) {
		g.CloseFilter()
		return
	}
	// 「点面板外收起」这块透传区必须登记在录制宏之外：宏会把命中链的起点重置回根区域，
	// 面板里的控件不是它的后代，点在输入框或按钮上的按下走不到这里（SelectBox 同式）。
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &panel.dismissTag)

	width := g.filterPanelWidth(gtx, panel.col)
	height := g.filterPanelHeight(gtx, th)
	left := g.columnLeftPx(gtx, panel.col)
	// 右端夹进窗口：贴在靠右的列上时面板不能垂出网格外面，那部分是看不着也滚不到的。
	if max := g.viewportW - width; left > max {
		left = max
	}
	if left < 0 {
		left = 0
	}
	top := gtx.Dp(theme.HeaderRowHeight)

	child := gtx
	child.Constraints.Min = image.Pt(width, height)
	child.Constraints.Max = image.Pt(width, height)
	macro := op.Record(gtx.Ops)
	g.layoutFilterPanel(child, th)
	call := macro.Stop()

	// 再包一层「偏移后的宏」并 Defer：偏移写在第二次录制内部，命中区才跟着一起挪。
	var deferred op.CallOp
	func() {
		m := op.Record(gtx.Ops)
		trans := op.Offset(image.Pt(left, top)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		trans.Pop()
		deferred = m.Stop()
	}()
	op.Defer(gtx.Ops, deferred)
}

// filterPanelWidth 取 max(200dp, 该列宽)：窄列装不下输入框和两颗按钮，
// 而宽列里面板比它服务的那一格还窄会显得莫名其妙。
func (g *DataGrid) filterPanelWidth(gtx gio.Context, col int) int {
	width := gtx.Dp(theme.FilterPanelMinWidth)
	if colWidths := g.columnPixelWidths(gtx); col < len(colWidths) && colWidths[col] > width {
		width = colWidths[col]
	}
	if viewport := g.viewportW; viewport > 0 && width > viewport {
		width = viewport
	}
	return width
}

// filterPanelHeight 是面板的自然高度；超过可用高度时压缩，而不是垂出窗口。
func (g *DataGrid) filterPanelHeight(gtx gio.Context, th *theme.Theme) int {
	h := gtx.Dp(theme.Pad6*2 + theme.FilterTitleHeight + theme.FilterRowGap*2 + theme.InputHeight + theme.ButtonHeight)
	// 组件拿不到自己相对窗口的位置，只能按「整窗高 − 上方必然要经过的那几行界面」估算，
	// 与 SelectBox.popupLimit 同一口径；离屏测量（th.Viewport 未写）时不限高。
	if th == nil || th.Viewport.Y <= 0 {
		return h
	}
	limit := th.Viewport.Y - gtx.Dp(theme.DropdownAnchorReserve+theme.StatusBarHeight)
	// 下限留「标题带 + 动作带」：窗口矮到这个份上，输入框再挤掉就没法看清在筛哪一列了。
	if floor := gtx.Dp(theme.Pad6*2 + theme.FilterTitleHeight + theme.FilterRowGap*2 + theme.ButtonHeight); limit < floor {
		limit = floor
	}
	if h > limit {
		return limit
	}
	return h
}

// columnLeftPx 返回某列左沿在网格坐标系里的像素位置（已扣掉横向滚动偏移），
// 面板用它把自己钉在所属表头那一格下面——列宽变了或表格横滚了都跟着走。
func (g *DataGrid) columnLeftPx(gtx gio.Context, col int) int {
	widths := g.columnPixelWidths(gtx)
	left := 0
	for i := 0; i < col && i < len(widths); i++ {
		left += widths[i]
	}
	return left - int(g.hOffset)
}

// layoutFilterPanel 自上而下三带：小标题（列名 · 命中 N / M 行）、输入框、动作。
func (g *DataGrid) layoutFilterPanel(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	panel := &g.filterPanel
	// 整块面板先占一个不透传的命中区：录制宏把命中链重置回根区域，宏外登记的
	// dismissTag 因此不是面板的后代，但面板内没有控件的那几点（内边距、带间距）
	// 会让顶层命中落回 dismissTag，于是「点面板自己的空白」也把它收起了。
	// 这里不读事件，只要它在宏内登记成功，面板覆盖范围内就不会再走到收起区。
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &panel.cardTag)
	area.Pop()
	// 展开期间每帧持有焦点：不抢焦点，中文输入法的组合串就会打给上一个输入框
	// （§3.13 那条 IME 教训），而 FocusCmd 必须与可聚焦过滤器同帧发出才不被收回。
	gtx.Execute(key.FocusCmd{Tag: &panel.editor})
	return Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(theme.Pad8), Right: unit.Dp(theme.Pad8), Top: unit.Dp(theme.Pad6), Bottom: unit.Dp(theme.Pad6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return g.layoutFilterTitle(gtx, th)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Spacer{Height: unit.Dp(theme.FilterRowGap)}.Layout(gtx)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return g.layoutFilterEditor(gtx, th)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Spacer{Height: unit.Dp(theme.FilterRowGap)}.Layout(gtx)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return g.layoutFilterActions(gtx, th)
				}),
			)
		})
	})
}

func (g *DataGrid) layoutFilterTitle(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(theme.FilterTitleHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	lbl := material.Body1(th.Theme, g.FilterSummary())
	lbl.TextSize = theme.FontLabel
	lbl.Color = theme.ColorOnSurfaceVariant
	lbl.MaxLines = 1
	return gio.Center.Layout(gtx, lbl.Layout)
}

// FilterSummary 是面板小标题那一句：`列名 · 命中 N / M 行`，没有条件时只报列名。
func (g *DataGrid) FilterSummary() string {
	col := g.filterPanel.col
	if col < 0 || col >= len(g.Columns) {
		return ""
	}
	title := g.Columns[col].Title
	if !g.FilterActive() {
		return title
	}
	return fmt.Sprintf("%s · 命中 %d / %d 行", title, g.VisibleRows(), len(g.Rows))
}

// layoutFilterEditor 先排输入框再读它的事件：Gio 的 Editor.Layout 会把队列里剩下的
// 事件一律排空丢弃（vendored widget/editor.go 的 Layout 开头那个循环），
// 顺序颠倒过来就再也收不到 ChangeEvent 与 SubmitEvent。
func (g *DataGrid) layoutFilterEditor(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(theme.InputHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	// Submit 必须显式开：widget.Editor 的 Submit 是零值 false，而关掉它的后果不是
	// 「Enter 没反应」而是「Enter 往条件里塞了一个空格」——SingleLine 的编辑器把
	// "\n" 换成 " " 插进去（vendored widget/editor.go 的 command 分支），
	// 用户按回车收起面板，条件却悄悄变了。
	g.filterPanel.editor.Submit = true
	row := func(gtx gio.Context) gio.Dimensions {
		return RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(theme.Pad6), Right: unit.Dp(theme.Pad6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return SingleLineEditor(gtx, th, &g.filterPanel.editor, "筛选本列…")
			})
		})
	}
	g.processFilterKeys(gtx)
	return row(gtx)
}

// processFilterKeys 读输入框的事件：敲进去的字立刻生效（无「确认」这颗按钮），
// Enter 只负责收起面板，Esc 收起且条件不变。
func (g *DataGrid) processFilterKeys(gtx gio.Context) {
	panel := &g.filterPanel
	col := panel.col
	for {
		e, ok := panel.editor.Update(gtx)
		if !ok {
			break
		}
		switch e.(type) {
		case widget.ChangeEvent:
			g.SetFilter(col, panel.editor.Text())
		case widget.SubmitEvent:
			g.CloseFilter()
			return
		}
	}
	for {
		e, ok := gtx.Event(key.Filter{Focus: &panel.editor, Name: key.NameEscape})
		if !ok {
			return
		}
		ke, ok := e.(key.Event)
		if ok && ke.State == key.Press {
			g.CloseFilter()
			return
		}
	}
}

// layoutFilterActions 是底部动作带。两颗都是「清除」，没有主操作：条件在输入时就生效了。
// 标签都不在 §3.10.3 的白名单里（取消/关闭/确认/应用/保存），图标按同一口径配 IconX。
func (g *DataGrid) layoutFilterActions(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	panel := &g.filterPanel
	col := panel.col
	clear := &panel.clear
	clear.Label = "清除本列"
	clear.Icon = icons.IconX
	clear.Kind = ButtonTonal
	clear.OnClick = func() {
		g.clearFilter(col)
		panel.editor.SetText("")
	}
	children := []gio.FlexChild{
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return clear.Layout(gtx, th) }),
	}
	// 「清除全部」只在多列互筛时才出现：只筛一列的情况下它与「清除本列」是同一件事。
	if k := g.FilterCount(); k > 1 {
		clearAll := &panel.clearAll
		clearAll.Label = fmt.Sprintf("清除全部 (%d)", k)
		clearAll.Icon = icons.IconX
		clearAll.Kind = ButtonTonal
		clearAll.OnClick = func() {
			g.ClearFilters()
			panel.editor.SetText("")
		}
		children = append(children,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Spacer{Width: unit.Dp(theme.Pad12)}.Layout(gtx)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return clearAll.Layout(gtx, th) }),
		)
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
}

// paintFilterBand 把该列表头底边那条 1px 分隔线盖成主色短带。
// 带子从底边往上覆盖 FilterBandHeight 个像素，把灰线整个压住，不留半像素毛边。
func (g *DataGrid) paintFilterBand(gtx gio.Context, size image.Point) {
	band := gtx.Dp(theme.FilterBandHeight)
	if band < 1 {
		band = 1
	}
	if size.Y < band {
		band = size.Y
	}
	if size.X <= 0 || band <= 0 {
		return
	}
	FillRect(gtx, theme.ColorPrimary, image.Rect(0, size.Y-band, size.X, size.Y))
}
