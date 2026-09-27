package components

import (
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/theme"
)

// 导出菜单这类「一颗按钮点开一列动作」的弹层尺寸。宽与行高对齐下拉框，
// 两处宿主（SQL 跟踪 / Ora 跟踪）因此不可能再各画出一个尺寸不同的菜单。
const (
	ActionMenuWidth    unit.Dp = 115
	ActionMenuOffsetY  unit.Dp = 34
	ActionMenuTextSize unit.Sp = 11.5
)

// ActionMenu 是一颗按钮点开的一列命令（跟踪页的「导出 → JSON/CSV/TRC」）。
// 与 SelectBox 的区别是它没有「当前值」：每一行都是一次动作，落定即收起。
//
// 收起区、卡片命中区、弹层逃出裁剪这三件事照 select_box.go 的同一套做法来。
// 这两处菜单此前各写一份，两份都坏：MSSQL 那份把弹层 op.Defer 出了工具栏 Band
// 的裁剪所以看得见，但收起区只是 `event.Op` 登记在原点上的零面积命中点，
// 点界面别处永远不产生 Press；Oracle 那份连 Defer 都没有，整块弹层被
// Band 的 `clip.Rect{Max: 带子尺寸}` 裁成 44dp 里的一条，点开像没反应。
type ActionMenu struct {
	// Items 是每行的文字。
	Items []string
	// OnSelect 在某一行动作被点中后调用，调用时菜单已经收起。
	OnSelect func(index int)

	open       bool
	clicks     []widget.Clickable
	dismissTag int
	cardTag    int
	// rowBgs 记下最近一帧每行真正铺到的底色。生产路径不读它，但闸门需要把
	// 「挑了哪一档」和「画出来的是哪一档」钉在一起：只看 actionMenuRowVisual
	// 的返回值，改坏 layoutRow 里那次传参会全绿。
	rowBgs []color.NRGBA
}

// Open 报告弹层当前是否展开。
func (m *ActionMenu) Open() bool { return m.open }

// Toggle 是宿主按钮 OnClick 的入口。
func (m *ActionMenu) Toggle() { m.open = !m.open }

// show 无条件展开，供「由命中区而不是按钮点开」的宿主用（DataGrid 的表头右键菜单：
// 右键是「指哪一列」的手势，重复右键应当换列而不是把已开的菜单收掉）。
// 不导出——包外两位宿主都是按钮点开的形状，Toggle 才是它们要的那个动作。
func (m *ActionMenu) show() { m.open = true }

// Close 收起弹层。宿主打开别的浮层时要把这一份关掉，否则两个弹层叠在一起。
func (m *ActionMenu) Close() { m.open = false }

// Layout 把弹层画在「本层右端对齐、往下 ActionMenuOffsetY」处。它不参与父级
// 测量、恒返回零尺寸，宿主把它当作 gio.Stack 的第二个 Stacked 项即可。
//
// 调用顺序有前提：宿主的 Button.Layout 必须先跑完（OnClick 里 Toggle）。
// Button 在自身布局里就消费点击，所以「点导出」这一帧的 Toggle 发生在收起区
// 登记之前，不会被自己刚建立的收起区当成一次外部点击而当场关掉。
func (m *ActionMenu) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return m.layoutAt(gtx, th, nil)
}

// layoutAt 是两处落点的共同实现。anchor 非 nil 时卡片左上角落在父级坐标系的那一点
// 上（单位 px），而不是「右端对齐、往下 ActionMenuOffsetY」——DataGrid 的表头右键菜单
// 要跟着被右键那一列走。刻意不导出：两位在别的包里的宿主用的都是无锚点那一档，
// 加参数就等于改它们的调用点，而这一档行为要求逐字节不变。
//
// 锚点只往左夹、不往右夹：菜单贴在靠右的列上时不能垂出网格，那部分看不着也滚不到，
// 与 layoutFilterOverlay 对面板做的事同形。
func (m *ActionMenu) layoutAt(gtx gio.Context, th *theme.Theme, anchor *image.Point) gio.Dimensions {
	m.ensureRows(len(m.Items))
	if m.open {
		m.processDismiss(gtx)
	}
	// 即使收起区刚在本帧把它关掉，也要把行的点击队列排空，与 mssql_profiler 的
	// layoutAdvancedOverlay 同一条口径。诚实记一笔：这条今天并不是必需的——下面 layoutCard
	// 那块不透传的卡片命中区排在行之前，落在行上的按下到不了收起区（2026-09-25 把这段改成
	// 「收起就早返回」跑闸门，全绿，见 6.6.3 对照 D1）。留着是让两份弹层不长成两套，
	// 而且哪天有人撤走那块命中区，这里不会再是第二个坑。
	for i := range m.Items {
		if m.clicks[i].Clicked(gtx) {
			m.Close()
			if m.OnSelect != nil {
				m.OnSelect(i)
			}
		}
	}
	if !m.open || len(m.Items) == 0 {
		return gio.Dimensions{}
	}

	width := gtx.Dp(ActionMenuWidth)
	if max := gtx.Constraints.Max.X; max > 0 && width > max {
		width = max
	}
	// 收起区与弹层分两次 op.Defer：defer 是先进先出，先登记的收起区先执行＝更下层，
	// 弹层后执行＝更上层。两块都必须 defer：它们住在工具栏 Band 录进宏的内容里，
	// 而 Band 重放时套了 `clip.Rect{Max: 带子尺寸}`，命中区会按那道裁剪求交
	// （同一根因与推导见 select_box.go 的 layoutDropdownOverlay）。
	dismiss := op.Record(gtx.Ops)
	DismissArea(gtx, &m.dismissTag)
	op.Defer(gtx.Ops, dismiss.Stop())

	macro := op.Record(gtx.Ops)
	m.layoutCard(gtx, th, width)
	call := macro.Stop()

	var deferred op.CallOp
	func() {
		m := op.Record(gtx.Ops)
		x, y := gtx.Constraints.Max.X-width, gtx.Dp(ActionMenuOffsetY)
		if anchor != nil {
			x, y = anchor.X, anchor.Y
			if max := gtx.Constraints.Max.X - width; x > max {
				x = max
			}
		}
		if x < 0 {
			x = 0
		}
		trans := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		trans.Pop()
		deferred = m.Stop()
	}()
	op.Defer(gtx.Ops, deferred)
	return gio.Dimensions{}
}

func (m *ActionMenu) processDismiss(gtx gio.Context) {
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &m.dismissTag, Kinds: pointer.Press})
		if !ok {
			return
		}
		if _, ok := e.(pointer.Event); ok {
			m.Close()
			return
		}
	}
}

func (m *ActionMenu) layoutCard(gtx gio.Context, th *theme.Theme, width int) gio.Dimensions {
	pad := gtx.Dp(theme.Pad4)
	rowH := gtx.Dp(theme.DropdownRowHeight)
	height := len(m.Items)*rowH + 2*pad
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = height, height

	// 卡片自己占一块不透传命中区：内衬与圆角缺口里没有行，按下若越过卡片
	// 就会掉进整窗收起区，表现为「点菜单自己的边也把它收起了」。
	area := clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &m.cardTag)
	area.Pop()

	return Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(gio.Spacer{Height: theme.Pad4}.Layout),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				children := make([]gio.FlexChild, 0, len(m.Items))
				for i := range m.Items {
					idx := i
					children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return m.layoutRow(gtx, th, idx)
					}))
				}
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
			}),
			gio.Rigid(gio.Spacer{Height: theme.Pad4}.Layout),
		)
	})
}

func (m *ActionMenu) layoutRow(gtx gio.Context, th *theme.Theme, idx int) gio.Dimensions {
	rowH := gtx.Dp(theme.DropdownRowHeight)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = rowH, rowH
	// 行必须铺满整宽，否则底色只到文字末尾，鼠标划过像一小块补丁。
	if gtx.Constraints.Max.X > 0 {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
	}
	return m.clicks[idx].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		// Layout 先排空本帧事件再调绘制回调，这里读 Hovered() 才是本帧真值。
		bg, ink := actionMenuRowVisual(m.clicks[idx].Hovered())
		m.rowBgs[idx] = bg
		return Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, m.Items[idx])
					lbl.Color, lbl.TextSize, lbl.MaxLines = ink, ActionMenuTextSize, 1
					return lbl.Layout(gtx)
				})
			})
		})
	})
}

// actionMenuRowVisual 是一行的底色与墨色。命令菜单没有「当前值」要区分，所以
// 指针停住的那一项直接取选中档：悬停档 HoverControl 在浅色彩色板里与卡片描边同色
// （#E2E8F0）、与卡片底 SurfaceContainerHigh 只差 6 个通道，整行铺成底色时读起来
// 就是「划过一片灰、认不出主题色」（2026-09-24 实机报回）。选中档是主题色系容器，
// 两套色板都过对比度闸门。
func actionMenuRowVisual(hovered bool) (bg, ink color.NRGBA) {
	if hovered {
		return OptionVisual(true, false)
	}
	return OptionVisual(false, false)
}

func (m *ActionMenu) ensureRows(n int) {
	if d := n - len(m.clicks); d > 0 {
		m.clicks = append(m.clicks, make([]widget.Clickable, d)...)
		m.rowBgs = append(m.rowBgs, make([]color.NRGBA, d)...)
	}
}

// DismissArea 铺一块覆盖整窗的透传命中区，接住「落在弹层之外」的按下。
// 矩形只能往大了铺：组件量不到自己相对窗口的位置，而这块区域的原点在宿主控件
// 左上角，往左上还有一段窗口是负坐标。多铺的部分纯透传，挡不到任何控件
// （与 SelectBox 的 layoutDismissArea 同一手法，见 select_box.go:506-516）。
//
// 导出给模块层用：凡是「自己写弹层、又要点别处收起」的浮层都必须走这一份，
// 各抄一次就会漂移——工具栏 Band 那层裁剪把整窗矩形求交成 44dp 一条，正是
// 高级筛选面板「只有点带子里的控件才收起」的成因（见 mssql_profiler/view.go）。
// 调用方仍要自己把这块区域包进一次 op.Defer，理由见 select_box.go:472-475。
func DismissArea(gtx gio.Context, tag *int) {
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Min: image.Pt(-1e6, -1e6), Max: image.Pt(1e6, 1e6)}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	area.Pop()
	pass.Pop()
}
