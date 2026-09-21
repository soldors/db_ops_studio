package components

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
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
// 点击主区域展开下拉列表，点击列表项完成选择并收起。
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
	OnOpen       func()
	open         bool
	optionClicks []widget.Clickable
	dismissTag   int
	// focusTag 在下拉展开期间持有键盘焦点。不接管的话焦点会留在上一个编辑器
	// 里，输入法也仍是中文模式，用户点着下拉框敲的字（含 IME 组合串和候选
	// 提交）会全部落回那个编辑器，表现为「下拉框里打字，字跑到 SQL 文档里」。
	// 收起后不再注册该过滤器，路由器会自动收回焦点（keyQueue.Frame）。
	focusTag int
}

func NewSelectBox(options []string, icon string) *SelectBox {
	return &SelectBox{Options: options, Icon: icon}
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
func (s *SelectBox) Close() { s.open = false }

// Open reports whether the option popup is currently visible.
func (s *SelectBox) Open() bool { return s.open }

func (s *SelectBox) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if s.open {
		for {
			e, ok := gtx.Event(pointer.Filter{Target: &s.dismissTag, Kinds: pointer.Press})
			if !ok {
				break
			}
			if _, ok := e.(pointer.Event); ok {
				s.open = false
			}
		}
	}
	// 先处理下拉项点击，再处理主区域点击，避免同帧状态不一致。
	s.ensureOptionClicks(len(s.Options))
	for i := range s.Options {
		if s.optionClicks[i].Clicked(gtx) {
			s.Selected = i
			s.open = false
			if s.OnChange != nil {
				s.OnChange(i)
			}
		}
	}
	if s.click.Clicked(gtx) && len(s.Options) > 0 {
		s.open = !s.open
		if s.open && s.OnOpen != nil {
			s.OnOpen()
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

func (s *SelectBox) layoutMain(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return s.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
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
}

func (s *SelectBox) layoutDropdown(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = 0
	if s.Width > 0 {
		gtx.Constraints.Min.X = gtx.Dp(s.Width)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
	}
	return Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Spacer{Height: unit.Dp(4)}.Layout(gtx)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx, s.optionChildren(th)...)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Spacer{Height: unit.Dp(4)}.Layout(gtx)
			}),
		)
	})
}

func (s *SelectBox) layoutDropdownOverlay(gtx gio.Context, th *theme.Theme, offsetY, mainWidth int) gio.Dimensions {
	if !s.open {
		return gio.Dimensions{}
	}
	// Register a pass-through full-area listener so a click elsewhere closes
	// the menu without preventing the underlying button or editor from acting.
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &s.dismissTag)
	// 下拉列表宽度与主选择框保持一致。
	if mainWidth > 0 {
		gtx.Constraints.Min.X = mainWidth
		gtx.Constraints.Max.X = mainWidth
	}
	// 先录制下拉列表原始绘制指令。
	macro := op.Record(gtx.Ops)
	if s.Width > 0 {
		gtx.Constraints.Min.X = gtx.Dp(s.Width)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
	}
	s.layoutDropdown(gtx, th)
	dropdown := macro.Stop()

	// 将“偏移后的下拉列表”再包一层宏，并通过 op.Defer 延迟到当前帧最后绘制，
	// 这样它不会被后续表单字段覆盖。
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

func (s *SelectBox) optionChildren(th *theme.Theme) []gio.FlexChild {
	children := make([]gio.FlexChild, 0, len(s.Options))
	for i := range s.Options {
		idx := i
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			selected := idx == s.Selected
			bg := theme.ColorSurfaceContainerLow
			fg := theme.ColorOnSurfaceVariant
			if selected {
				bg = theme.ColorPrimaryContainer
				fg = theme.ColorOnPrimaryContainer
			}
			return s.optionClicks[idx].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				// 强制选项行占满整个下拉框宽度，背景不再随文本长度变化。
				if gtx.Constraints.Max.X > 0 {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
				}
				return Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, s.Options[idx])
						lbl.Color = fg
						lbl.TextSize = unit.Sp(11.5)
						lbl.MaxLines = 1
						return lbl.Layout(gtx)
					})
				})
			})
		}))
	}
	return children
}

func (s *SelectBox) ensureOptionClicks(n int) {
	if len(s.optionClicks) >= n {
		return
	}
	s.optionClicks = append(s.optionClicks, make([]widget.Clickable, n-len(s.optionClicks))...)
}

// SelectBoxSize 返回固定宽度 SelectBox 的像素尺寸，便于外部做对齐。
func (s *SelectBox) SelectBoxSize(gtx gio.Context) image.Point {
	if s.Width <= 0 {
		return image.Point{}
	}
	return image.Pt(gtx.Dp(s.Width), gtx.Dp(theme.InputHeight))
}
