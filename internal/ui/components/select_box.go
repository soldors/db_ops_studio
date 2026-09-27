package components

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"image"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// SelectBox 对应原型中的 Iconized Select Box：
// [ 前缀矢量图标 + 实例名称 + 下拉三角箭头 ]。
// 点击主区域展开下拉列表，点击列表项完成选择并收起；展开期间方向键/Home/End
// 移动高亮行，回车或空格落定，Esc 原样收起。
type SelectBox struct {
	click     widget.Clickable
	Options   []string
	Selected  int
	Icon      string
	Highlight bool
	Width     unit.Dp
	OnChange  func(index int)
	// OnOpen is called after the popup is opened. Owners can use it to close
	// sibling selectors so only one menu remains active at a time.
	OnOpen func()
	open   bool
	// active 是下拉中高亮的行下标，-1 表示未展开。它只决定“看哪一行”，
	// Selected 才决定值：方向键扫过一整列不应该逐个触发 OnChange。
	active       int
	optionClicks []widget.Clickable
	// wasHovered 与 optionClicks 一一对应，记住上一行的悬停电平，于是高亮只认
	// “指针移入某行”的上升沿。直接用电平（Hovered()）会被鼠标停驻钉死：鼠标停在
	// 第 3 行时按方向键移走高亮，下一帧 Hovered() 又把它拽回去，像是方向键失灵。
	wasHovered []bool
	// extraFrame 要求展开后补一帧：行的命中区到这次布局才登记，光标下那一行得等
	// 下一次 input.Router.Frame 才产 Enter，不补这一帧高亮就追不上鼠标。
	extraFrame bool
	// optionList 只在选项多过可视高度时滚动；行高固定，可视行数是整数除法。
	optionList gio.List
	// reveal 要求下一帧把高亮行滚进可视区（展开、按键、鼠标移入都会置位）。
	reveal bool

	dismissTag int
	// mainSize 记录主选择框（header）本帧的像素尺寸，供下一帧 processDismiss 判断
	// 「这一下按没按在主框上」。收起区是一块透传的整窗大矩形，与主框重叠，所以主框
	// 那一下会同时进收起区；不加这道判断的话，按下那一帧被收起区 Close，抬起那一帧
	// s.click.Clicked() 才为真、见 open 已 false 就又 openPopup 回来，切换失效。
	mainSize image.Point
	// cardTag 是弹层卡片自身的不透传命中区，只为挡住 dismissTag：卡片里没落在任何行上
	// 的那几像素（上下 Pad4 内衬、圆角缺口）否则会一路落进整窗的收起区。
	cardTag int
	// focusTag 在下拉展开期间持有键盘焦点。不接管的话焦点会留在上一个编辑器
	// 里，输入法也仍是中文模式，用户点着下拉框敲的字（含 IME 组合串和候选
	// 提交）会全部落回那个编辑器，表现为「下拉框里打字，字跑到 SQL 文档里」。
	// 收起后不再注册该过滤器，路由器会自动收回焦点（keyQueue.Frame）。
	focusTag int
}

func NewSelectBox(options []string, icon string) *SelectBox {
	return &SelectBox{Options: options, Icon: icon, active: -1}
}

func (s *SelectBox) Current() string {
	if len(s.Options) == 0 {
		return ""
	}
	if s.Selected < 0 || s.Selected >= len(s.Options) {
		return s.Options[0]
	}
	return s.Options[s.Selected]
}

// Close closes the option popup. The owning view can call it when another
// control receives focus or a pointer press occurs outside this SelectBox.
func (s *SelectBox) Close() {
	s.open = false
	s.active = -1
	// 收起后行的命中区就没了，Hovered() 再也收不到 Leave，电平会卡在最后一行。
	// 不重置的话，下次展开时即使光标正压在某一行上也不会有上升沿，高亮追不上鼠标。
	for i := range s.wasHovered {
		s.wasHovered[i] = false
	}
}

// Open reports whether the option popup is currently visible.
func (s *SelectBox) Open() bool { return s.open }

// Active reports the highlighted option row, or -1 while the popup is closed.
func (s *SelectBox) Active() int {
	if !s.open {
		return -1
	}
	return s.active
}

// Clicked 交出主选择框的 Clickable，与 Button.Clicked() 同形，供调用方扫出自己的
// 命中区。只许读它的悬停电平：Clicked(gtx) 会把事件排空，抢在 Layout 之前调就让
// 下拉打不开了。
func (s *SelectBox) Clicked() *widget.Clickable { return &s.click }

func (s *SelectBox) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	s.ensureRows(len(s.Options))
	if s.open {
		s.processDismiss(gtx)
	}
	// 先处理下拉项点击，再处理主区域点击，避免同帧状态不一致。
	// Clicked() 顺带排空了各行的 Enter/Leave，所以下面读 Hovered() 才是本帧的真值。
	for i := range s.Options {
		if s.optionClicks[i].Clicked(gtx) {
			s.choose(i)
		}
	}
	if s.click.Clicked(gtx) && len(s.Options) > 0 {
		if s.open {
			s.Close()
		} else {
			s.openPopup()
		}
	}

	if s.open {
		s.processKeys(gtx)
		// 指针移入某行 = 高亮那一行。必须在 Stack 绘制之前算完，否则本帧画出来的
		// 还是上一行。
		if s.trackHover() || s.extraFrame {
			s.extraFrame = false
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	// 展开期间持有键盘焦点。必须与 FocusCmd 同帧注册，否则路由器在
	// keyQueue.Frame 里发现该 tag 没有可聚焦处理器，会立刻把焦点收回。
	if s.open {
		for {
			if _, ok := gtx.Event(key.FocusFilter{Target: &s.focusTag}); !ok {
				break
			}
		}
		gtx.Execute(key.FocusCmd{Tag: &s.focusTag})
	}

	// 使用 Stack：主选择框决定组件高度；下拉列表以 overlay 方式绘制，
	// 不会把下方字段挤走。
	var mainDims gio.Dimensions
	return gio.Stack{}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			mainDims = s.layoutMain(gtx, th)
			return mainDims
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return s.layoutDropdownOverlay(gtx, th, mainDims.Size.Y, mainDims.Size.X)
		}),
	)
}

func (s *SelectBox) processDismiss(gtx gio.Context) {
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &s.dismissTag, Kinds: pointer.Press})
		if !ok {
			return
		}
		ev, ok := e.(pointer.Event)
		if !ok {
			continue
		}
		// 落在主选择框内的那一下按下的确会同时命中这块透传收起区，但它不是「点外面」：
		// 它属于主框的 toggle。若在这里 Close，主框的 Clicked() 要到抬起那一帧才为真，
		// 那时 open 已经是 false，就会走「未开→开」把弹层又弹回来，收起那条分支永远
		// 走不到（点主框关不掉下拉）。所以只排空事件、不改状态，把这一帧交给下面的 toggle。
		if ev.Position.X >= 0 && ev.Position.Y >= 0 &&
			int(ev.Position.X) < s.mainSize.X && int(ev.Position.Y) < s.mainSize.Y {
			continue
		}
		s.Close()
		return
	}
}

func (s *SelectBox) openPopup() {
	s.open = true
	s.active = s.Selected
	if s.active < 0 || s.active >= len(s.Options) {
		s.active = 0
	}
	s.reveal = true
	s.extraFrame = true
	if s.OnOpen != nil {
		s.OnOpen()
	}
}

// choose 是唯一的落定路径：鼠标点选项与回车/空格高亮行走同一条。
func (s *SelectBox) choose(i int) {
	s.Selected = i
	s.Close()
	if s.OnChange != nil {
		s.OnChange(i)
	}
}

func (s *SelectBox) commitActive() {
	if s.active < 0 || s.active >= len(s.Options) {
		s.Close()
		return
	}
	s.choose(s.active)
}

func (s *SelectBox) setActive(i int) {
	if len(s.Options) == 0 {
		return
	}
	if i < 0 {
		i = 0
	}
	if i > len(s.Options)-1 {
		i = len(s.Options) - 1
	}
	if s.active == i {
		return
	}
	s.active = i
	s.reveal = true
}

// selectBoxKeys 是下拉展开时接管的按键。主键盘回车在 Windows 上上报
// key.NameReturn、小键盘/合成键上报 key.NameEnter，两者都要收。
var selectBoxKeys = []key.Name{
	key.NameDownArrow, key.NameUpArrow, key.NameHome, key.NameEnd,
	key.NameEnter, key.NameReturn, key.NameSpace, key.NameEscape,
}

func (s *SelectBox) processKeys(gtx gio.Context) {
	filters := make([]event.Filter, 0, len(selectBoxKeys))
	for _, name := range selectBoxKeys {
		filters = append(filters, key.Filter{Focus: &s.focusTag, Name: name})
	}
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameDownArrow:
			s.setActive(s.active + 1)
		case key.NameUpArrow:
			s.setActive(s.active - 1)
		case key.NameHome:
			s.setActive(0)
		case key.NameEnd:
			s.setActive(len(s.Options) - 1)
		case key.NameEnter, key.NameReturn, key.NameSpace:
			s.commitActive()
		case key.NameEscape:
			s.Close()
		}
	}
}

// trackHover 把指针移入某行的瞬间认成高亮变化，返回本帧是否需要重绘。
// 行的命中区由该行的 Clickable 自己登记，这里只读它的悬停电平并挑上升沿——
// 不在弹层上另起一块命中区：录制宏（op.Record/CallOp）会把指针收集器的节点链
// 重置回根区域，宏外登记的 tag 不是行的祖先，实测行内的任何指针事件都到不了它。
func (s *SelectBox) trackHover() bool {
	changed := false
	for i := range s.Options {
		hovered := s.optionClicks[i].Hovered()
		if hovered && !s.wasHovered[i] {
			s.setActive(i)
			changed = true
		}
		s.wasHovered[i] = hovered
	}
	return changed
}

func (s *SelectBox) layoutMain(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	dims := s.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		if s.open {
			// 持有焦点的 tag 必须本帧既有可聚焦过滤器、又有输入区，否则
			// keyQueue.Frame 会判定它不可见并收回焦点。这里借用 click 已经
			// 建立的那块命中区，不额外新增区域。
			event.Op(gtx.Ops, &s.focusTag)
		}
		gtx.Constraints.Min.Y = gtx.Dp(theme.InputHeight)
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
		if s.Width > 0 {
			gtx.Constraints.Min.X = gtx.Dp(s.Width)
			gtx.Constraints.Max.X = gtx.Constraints.Min.X
		}

		border := theme.ColorOutlineVariant
		iconCol := theme.ColorOnSurfaceVariant
		if s.Highlight {
			border = theme.ColorPrimary
			iconCol = theme.ColorPrimary
		}

		return Card(gtx, theme.ColorSurfaceContainerLow, border, func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
							if s.Icon == "" {
								lbl := material.Body1(th.Theme, s.Current())
								lbl.Color = theme.ColorOnSurface
								lbl.TextSize = unit.Sp(11.5)
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							}
							return IconText(gtx, th, s.Icon, unit.Dp(16), iconCol, s.Current(), unit.Sp(11.5), theme.ColorOnSurface, unit.Dp(6))
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return gio.Spacer{Width: unit.Dp(6)}.Layout(gtx)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return icons.Draw(gtx, icons.IconChevronDown, theme.ColorOutline, unit.Dp(13))
						}),
					)
				})
			})
		})
	})
	s.mainSize = dims.Size
	return dims
}

func (s *SelectBox) layoutDropdown(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = 0
	if s.Width > 0 {
		gtx.Constraints.Min.X = gtx.Dp(s.Width)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
	}
	pad := gtx.Dp(theme.Pad4)
	rowH := gtx.Dp(theme.DropdownRowHeight)
	height := len(s.Options)*rowH + 2*pad
	if limit := s.popupLimit(gtx, th); limit > 0 && height > limit {
		height = limit
	}
	// 窗口够高不等于可以铺满：几十行的下拉铺成一整屏，鼠标扫过去比滚动定位更慢。
	if max := int(theme.DropdownMaxRows)*rowH + 2*pad; height > max {
		height = max
	}
	if min := 2*pad + rowH; height < min {
		height = min
	}
	s.optionList.Axis = gio.Vertical
	if s.reveal {
		s.revealActive(gtx, height-2*pad)
		s.reveal = false
	}
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height

	// 卡片自身先占一块不透传命中区：整窗的收起区登记在弹层之前（不是卡片的祖先），
	// 但卡片里没有行的那几像素——上下 Pad4 内衬、圆角缺口——按下会越过收起区一路落到
	// 根区域，于是「点下拉自己的内衬」也把它收起了。这里不读事件，只要挡住：
	// 与列筛选面板的 cardTag 同一手法（datagrid_filter.go:406-413）。
	width := gtx.Constraints.Max.X
	if width <= 0 {
		width = gtx.Constraints.Min.X
	}
	area := clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.cardTag)
	area.Pop()

	return Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Spacer{Height: unit.Dp(4)}.Layout(gtx)
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return s.optionList.Layout(gtx, len(s.Options), func(gtx gio.Context, i int) gio.Dimensions {
					return s.layoutOption(gtx, th, i)
				})
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Spacer{Height: unit.Dp(4)}.Layout(gtx)
			}),
		)
	})
}

// popupLimit 返回下拉层可用的最大高度（像素），0 表示不限。
// 覆盖层拿不到自己相对窗口的位置——Gio 的 layout.Context 只有父级压下来的
// 约束，而工具栏那一行会把 Max.Y 压成行高，量不出离窗口底还剩多少——所以只能
// 按「整窗高 − 状态栏 − 弹层上方必然要经过的那几行界面」估算。少减一项就会像
// 修复前那样：弹层顶部本来就在窗口往下 112dp 处，却按「窗高 − 状态栏」取高，
// 底部垂出窗口一截，垂出去的那几行无论怎么滚都进不来。th.Viewport 未写
// （离屏夹具）时保持旧的不限行为。
func (s *SelectBox) popupLimit(gtx gio.Context, th *theme.Theme) int {
	if th == nil || th.Viewport.Y <= 0 {
		return 0
	}
	limit := th.Viewport.Y - gtx.Dp(theme.StatusBarHeight+theme.DropdownAnchorReserve)
	// 窗口比预留还矮时不能退回「不限」：那会把弹层铺成整列、几乎全部垂出窗口。
	// 收成一行的下限，layoutDropdown 的 min 兜底保证至少露出当前项。
	if floor := gtx.Dp(2*theme.Pad4 + theme.DropdownRowHeight); limit < floor {
		return floor
	}
	return limit
}

// revealActive 把高亮行滚进可视区。只在高亮确实落在窗外时改 Position，
// 否则连续按方向键会把每一行依次钉到列表顶部，看起来像在整列抖动。
func (s *SelectBox) revealActive(gtx gio.Context, viewH int) {
	rowH := gtx.Dp(theme.DropdownRowHeight)
	if rowH <= 0 || s.active < 0 {
		return
	}
	visible := viewH / rowH
	if visible < 1 {
		visible = 1
	}
	pos := s.optionList.Position
	pos.First = revealRange(s.active, pos.First, visible)
	pos.Offset = 0
	pos.BeforeEnd = true
	s.optionList.Position = pos
}

// revealRange 返回让第 active 行完整落入可视区的首行下标。
func revealRange(active, first, visible int) int {
	if active < 0 {
		return first
	}
	if active < first {
		return active
	}
	if active >= first+visible {
		return active - visible + 1
	}
	return first
}

// layoutOption 绘制一行选项。行高固定，鼠标命中区与 pointer.Enter 命中区
// 共用同一块矩形。
func (s *SelectBox) layoutOption(gtx gio.Context, th *theme.Theme, idx int) gio.Dimensions {
	rowH := gtx.Dp(theme.DropdownRowHeight)
	gtx.Constraints.Min.Y = rowH
	gtx.Constraints.Max.Y = rowH
	// 强制选项行占满整个下拉框宽度，背景不再随文本长度变化。
	if gtx.Constraints.Max.X > 0 {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
	}

	selected := idx == s.Selected
	hovered := idx == s.active
	bg, fg := OptionVisual(selected, hovered)

	dims := s.optionClicks[idx].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, s.Options[idx])
					lbl.Color = fg
					lbl.TextSize = unit.Sp(11.5)
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				})
			})
		})
	})

	// 高亮行的左侧品牌条与 DataGrid 的选中条同一token。
	if hovered {
		OptionBar(gtx, dims.Size.Y)
	}
	return dims
}

// optionVisual 的三档配色已提升为 components.OptionVisual（background.go）：
// 下拉框、右键菜单、候选浮层、列表行现在共用同一份静止/悬停/选中判定。

func (s *SelectBox) layoutDropdownOverlay(gtx gio.Context, th *theme.Theme, offsetY, mainWidth int) gio.Dimensions {
	if !s.open {
		return gio.Dimensions{}
	}
	// Register a pass-through full-area listener so a click elsewhere closes
	// the menu without preventing the underlying button or editor from acting.
	// 这块区域必须和弹层一样走 op.Defer：选择框住在工具栏的 Band 里，而 Band/Card 先把内容
	// 录进宏、再套 clip.Rect{Max: 容器尺寸} 重放（background.go:46-56），命中区是按重放时
	// 那道裁剪量出来的——光把矩形铺大没用，它照样被求交成工具栏那 44dp 一条。点在带子以下
	// 的空白因此根本不产生 Press，表现为「移出选择框、点界面别处，下拉不收起」。
	dismiss := op.Record(gtx.Ops)
	s.layoutDismissArea(gtx)
	op.Defer(gtx.Ops, dismiss.Stop())
	// 下拉列表宽度与主选择框保持一致。
	if mainWidth > 0 {
		gtx.Constraints.Min.X = mainWidth
		gtx.Constraints.Max.X = mainWidth
	}
	// 先录制下拉列表原始绘制指令。
	macro := op.Record(gtx.Ops)
	s.layoutDropdown(gtx, th)
	dropdown := macro.Stop()

	// 将“偏移后的下拉列表”再包一层宏，并通过 op.Defer 延迟到当前帧最后绘制，
	// 这样它不会被后续表单字段覆盖。defer 先进先出，弹层因此排在收起区之后＝更上层，
	// 点行上、点卡片内衬都先撞上卡片自己的命中区，不会掉进收起区。
	var deferred op.CallOp
	func() {
		m := op.Record(gtx.Ops)
		trans := op.Offset(image.Pt(0, offsetY)).Push(gtx.Ops)
		dropdown.Add(gtx.Ops)
		trans.Pop()
		deferred = m.Stop()
	}()
	op.Defer(gtx.Ops, deferred)

	// 下拉层不参与父级布局尺寸计算。
	return gio.Dimensions{}
}

// layoutDismissArea 铺一块覆盖整窗的透传命中区，接住「落在弹层之外」的按下。
// 矩形只能往大了铺：组件量不到自己相对窗口的位置（同 popupLimit），而这块区域的原点
// 在选择框左上角，往左上还有一段窗口是负坐标。多铺的部分纯透传，挡不到任何控件——
// Gio 自己那块根区域用的同样是 ±1e6 的矩形。矩形本体抽到 action_menu.go 与命令
// 菜单共用：两处踩的是同一道工具栏裁剪，抄两份就会漂移。
func (s *SelectBox) layoutDismissArea(gtx gio.Context) {
	DismissArea(gtx, &s.dismissTag)
}

func (s *SelectBox) ensureRows(n int) {
	if d := n - len(s.optionClicks); d > 0 {
		s.optionClicks = append(s.optionClicks, make([]widget.Clickable, d)...)
		s.wasHovered = append(s.wasHovered, make([]bool, d)...)
	}
}

// SelectBoxSize 返回固定宽度 SelectBox 的像素尺寸，便于外部做对齐。
func (s *SelectBox) SelectBoxSize(gtx gio.Context) image.Point {
	if s.Width <= 0 {
		return image.Point{}
	}
	return image.Pt(gtx.Dp(s.Width), gtx.Dp(theme.InputHeight))
}
