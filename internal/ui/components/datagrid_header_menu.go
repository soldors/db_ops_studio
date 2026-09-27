package components

import (
	"image"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	gio "gioui.org/layout"

	"db_ops_studio/internal/ui/theme"
)

// 表头右键菜单的行文字。顺序是口径的一部分：第一行是这条右键的新增理由（复制列名），
// 第二行是它顶掉的老动作（右键原本一步就到筛选面板，现在要多点一下）。
const (
	headerMenuCopyColumn   = "复制列名"
	headerMenuFilterColumn = "筛选本列"
)

// headerMenuItems 决定一列的表头右键菜单给几行、给什么文字。
//
// 不可筛选的列返回空：它的右键命中区压根没登记（layoutHeader 只在 Filterable 为真时
// 调 processHeaderRightClick），所以生产路径上这条分支今天走不到。留着是要守住
// 「行数与列的能力同源」：哪天有人把登记条件从 Filterable 挪出来（§6.18.3 里那
// 「另一档做法」），菜单也只会退成零行，而不是在一列筛不动的列上端出「筛选本列」。
func headerMenuItems(col Column) []string {
	if !col.Filterable {
		return nil
	}
	return []string{headerMenuCopyColumn, headerMenuFilterColumn}
}

// openHeaderMenu 把菜单挪到这一列下方。
//
// 这里是直接置开而不是 Toggle：右键是「指哪一列」的手势，面板或菜单已经开着时再右键
// 另一列，应当换列而不是把当前那块收掉。收起由 Layout 开头那两道 dismiss 判定负责，
// 它们排在本次按下之前，所以同一次右键只会经历「收起 → 换列重开」一遍。
func (g *DataGrid) openHeaderMenu(gtx gio.Context, col int) {
	if col < 0 || col >= len(g.Columns) {
		return
	}
	items := headerMenuItems(g.Columns[col])
	if len(items) == 0 {
		return
	}
	// 互斥：面板还开着时右键另一列，先把面板收掉。诚实记一笔——撤掉这一行跑 §6.18
	// 闸门全绿（2026-09-27 对照 B1）：同一次右键的按下早已命中面板的整窗收起区，
	// processFilterDismiss 排在 Layout 开头，面板在那之前就关了。留着是把不变式写进代码。
	g.CloseFilter()
	// 记下开菜单之前键盘焦点在不在网格上：菜单行落定之后要按它决定焦点还给谁，
	// 而那时网格的持焦状态已经被菜单行抢走了。
	g.headerMenuHadGridFocus = gtx.Focused(&g.gridTag)
	g.headerMenu.Items = items
	g.headerMenuCol = col
	g.headerMenu.show()
}

// processHeaderMenuDismiss 是「点菜单外即收起」的判定，必须排在 layoutHeader 之前。
// 理由与筛选面板同一条：换列那一次右键既命中整窗收起区、又命中另一列的表头，
// 先收后开才落在「菜单跟着这一次右键换列」上，反过来菜单会刚重开就被同一帧关掉。
//
// 复用 ActionMenu 自己那份收起判定（同一个 tag、同一个循环），没有另写一套：
// 两块判定各读一次事件队列，先到那一步才算数；本帧已经收过之后 open 为假，
// 帧末的 layoutAt 就不会再判第二次。
func (g *DataGrid) processHeaderMenuDismiss(gtx gio.Context) {
	if !g.headerMenu.Open() {
		return
	}
	g.headerMenu.processDismiss(gtx)
}

// layoutHeaderMenuOverlay 把菜单画在被右键那一列的正下方。
//
// 与筛选面板同一条几何：左沿取该列左沿（已扣横滚），右端夹进视口，顶边贴在表头下沿。
// 浮层不进布局尺寸，所以它出现与收起前后列宽、表头高、行数一概不变。
func (g *DataGrid) layoutHeaderMenuOverlay(gtx gio.Context, th *theme.Theme) {
	if !g.headerMenu.Open() {
		return
	}
	if g.headerMenuCol >= len(g.Columns) {
		g.headerMenu.Close()
		return
	}
	// OnSelect 每帧重绑一次，为的是把本帧的 gtx 带进回调：剪贴板只能经 gtx.Execute
	// 发出去，而 ActionMenu 的回调签名里没有 gtx。赋值排在本帧第一次消费点击之前
	// （它在 layoutAt 内部），所以不存在「带着上一帧的闭包被点中」的窗口。
	menu := &g.headerMenu
	menu.OnSelect = func(idx int) { g.onHeaderMenuSelect(gtx, idx) }
	left := g.columnLeftPx(gtx, g.headerMenuCol)
	if max := g.viewportW - gtx.Dp(ActionMenuWidth); left > max {
		left = max
	}
	if left < 0 {
		left = 0
	}
	at := image.Point{X: left, Y: gtx.Dp(theme.HeaderRowHeight)}
	menu.layoutAt(gtx, th, &at)
	// 菜单开着期间每帧把键盘焦点按回网格。Gio 的 widget.Clickable 在鼠标**按下**那一步
	// 就执行 key.FocusCmd 抢走焦点（vendored widget/button.go:157-160），而这块浮层是
	// 网格自己的临时件、行也只由指针驱动（ActionMenu 没有键盘激活），焦点不该换主人：
	// 一旦落到行上，clearSelectionIfUnfocused 就在下一帧把格级选中抹掉，而那个选中格
	// 是用户按 Ctrl+C 的唯一依据。开菜单前网格不持焦则一步都不做，不抢编辑器的焦点。
	if g.headerMenuHadGridFocus {
		gtx.Execute(key.FocusCmd{Tag: &g.gridTag})
	}
}

// onHeaderMenuSelect 落地菜单的某一行动作。调用时菜单已经收起（ActionMenu 的约定）。
//
// 剪贴板写在组件里而不是交给宿主：这条右键要给的是五张表，宿主侧只该差一句状态栏
// 文案。宿主拿到的回调参数就是它刚复制出去的那串字，与 OnCellCopy 同一形状。
func (g *DataGrid) onHeaderMenuSelect(gtx gio.Context, idx int) {
	col := g.headerMenuCol
	if col < 0 || col >= len(g.Columns) {
		return
	}
	items := g.headerMenu.Items
	if idx < 0 || idx >= len(items) {
		return
	}
	// 按行文字而不是按序号分派：序号与文字的对应关系只由 headerMenuItems 一处定义，
	// 这里再抄一遍顺序就成了第二份真值，加第三行时会先在这里静默走错档。
	switch items[idx] {
	case headerMenuCopyColumn:
		name := g.Columns[col].Title
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(name))})
		if g.OnColumnCopy != nil {
			g.OnColumnCopy(name)
		}
	case headerMenuFilterColumn:
		// 面板自己每帧会把焦点要过去（layoutFilterPanel 里的 FocusCmd），这里不抢它的。
		g.openFilterPanel(col)
		return
	}
	// 键盘焦点归位，形状照 #29 给 Button / IconButton 定下的那一份（components/button.go:18-41）：
	// 开菜单前网格持焦就还给它（用户下一步多半就是对着那一格按 Ctrl+C），否则交回
	// KeepFocusHome 记着的输入框。
	//
	// 诚实记一笔：这一步今天不承重——同一帧里 layoutHeaderMenuOverlay 末尾那道
	// FocusCmd{gridTag} 排在它后面，后发的命令赢，所以整块撤掉后选中格闸门仍全绿
	// （2026-09-27 对照 C2；承重的是那道每帧命令，对照 C1 会红）。留着有两个理由：
	// else 分支（网格本来不持焦）在 headless 夹具里没有别的可聚焦目标，证不到不等于不该有；
	// 而且哪天「菜单期间每帧抢回焦点」被撤走，这里不至于成了第二个坑。
	if g.headerMenuHadGridFocus {
		gtx.Execute(key.FocusCmd{Tag: &g.gridTag})
	} else {
		releaseClickFocus(gtx)
	}
}
