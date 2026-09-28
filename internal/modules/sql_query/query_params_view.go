package sql_query

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// §6.20.14「参数化查询」的填值弹窗。
//
// 弹窗而不是一条常驻的参数栏：参数只在"点了执行"之后才有意义，常驻就等于每条语句旁边
// 长期挂着几格输入框，而多数脚本根本没有占位符。同一个位置已有的先例是存储过程弹窗
// （exec_procedure_view.go）——那里也是"点了才问"，且问完就把值交给同一条执行路径。
//
// 值**只留在这个页签的内存里**（QueryPage.ParamValues）：填进去的多半是病人标识、住院号、
// 日期区间这类，而 settings.json 是明文落盘的（§6.17 那一条把隐私写在前面）。
// 页签关掉，值跟着没了。

// queryParamRow 是一格参数的控件。行与控件一一绑死、按 slot.Key 认行，不按切片下标：
// 与模板列表那条口径一样（snippetRow），下标在遍历途中会变。
type queryParamRow struct {
	slot  queryParamSlot
	value components.TextField
	kind  *components.SelectBox
	// model 是这一行的真值，输入框是它的视图（与 execProcParamRow.param.Value 同形）。
	model queryParamValue
}

// 参数表的列宽。只有「值」一列是弹性的，表头与数据行共用同一组常量才对得齐。
const (
	queryParamLabelWidth = unit.Dp(168)
	queryParamKindWidth  = unit.Dp(96)
	// queryParamVisibleRows 是弹窗一屏容得下的行数，再多就在列表里滚。
	queryParamVisibleRows = 8
	// queryParamDialogWidth／Height 是弹窗尺寸，窗口更小则向内收（与另外两块同一条口径）。
	queryParamDialogWidth  = unit.Dp(620)
	queryParamDialogHeight = unit.Dp(420)
)

// openQueryParamDialog 在点击那一刻把格子摊成一排行，并从这一页记得的值回填。
//
// 它排在 beginTabRun **之前**被调用，所以这里不碰 page.Running：用户取消就是什么都没发生。
func (v *View) openQueryParamDialog(req queryRunRequest) {
	v.queryParamsReq = req
	v.queryParamsOpen = true
	v.queryParamsError = ""
	v.queryParamsFocus = true
	v.queryParamsRows = nil
	for _, slot := range queryParamRows(req.slots) {
		row := &queryParamRow{
			slot: slot,
			kind: components.NewSelectBox(queryParamKindLabels, ""),
			// 默认档是文本：那一格发什么由值档决定，默认必须是"所见即所绑"。
			model: queryParamValue{Kind: queryParamKindText},
		}
		row.value.Placeholder = queryParamsPlaceholder(req)
		if remembered, ok := req.page.paramValue(slot.Key); ok {
			row.model = remembered
		}
		row.kind.Selected = clampQueryParamKind(row.model.Kind)
		v.queryParamsRows = append(v.queryParamsRows, row)
	}
	v.queryParamsList.Axis = gio.Vertical
}

// closeQueryParamDialog 收起弹窗，**不**执行任何东西。
func (v *View) closeQueryParamDialog() {
	v.queryParamsOpen = false
	v.queryParamsError = ""
}

// confirmQueryParams 读各行、校验、把值记到页签上，再派发给对应的执行路径。
// 校验不过就不关弹窗也不跑：填错一格该停在这一次执行之前，而不是跑出去一半再报错。
func (v *View) confirmQueryParams() {
	if !v.queryParamsOpen {
		return
	}
	req := v.queryParamsReq
	values := make(map[string]queryParamValue, len(v.queryParamsRows))
	for _, row := range v.queryParamsRows {
		// 从**控件**现读而不是信 row.model：那颗「确认」的 OnClick 是在 Layout 开头
		// 的 processButtons 里排的，比本帧行的排版早一步，model 还停在上一帧的值。
		// 最后一格刚打完字就点确认，少读这一次编辑器就是丢掉那个字。
		row.model = queryParamValue{
			Kind: queryParamKindOfLabel(row.kind.Current()),
			Text: row.value.Editor.Text(),
		}
		values[row.slot.Key] = row.model
	}
	args, err := buildQueryArgs(req.slots, req.stmtCount(), values)
	if err != nil {
		v.queryParamsError = err.Error()
		return
	}
	req.page.rememberParamValues(values)
	req.args = args
	v.queryParamsOpen = false
	v.queryParamsError = ""
	if req.plan != nil {
		v.startPlanRun(req)
		return
	}
	v.startQueryRun(req)
}

// processQueryParamKeys 给这个弹窗配上键盘：Esc 收起，Enter／Return 确认。
//
// Enter 按**焦点在哪个输入框**过滤，不全局收：全局那一档会让下拉展开时选中某一项的
// Enter 同时把整块弹窗确认掉。Esc 反过来不限焦点——弹窗刚打开时可能谁都不持焦，
// 绑在输入框上就成了「先点一下才关得掉」（与 processExecProcKeys 同一条）。
func (v *View) processQueryParamKeys(gtx gio.Context) {
	if v.queryParamDropdownOpen() {
		return
	}
	filters := []event.Filter{key.Filter{Name: key.NameEscape}}
	for _, row := range v.queryParamsRows {
		if row == nil {
			continue
		}
		filters = append(filters,
			key.Filter{Focus: &row.value.Editor, Name: key.NameEnter},
			key.Filter{Focus: &row.value.Editor, Name: key.NameReturn},
		)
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
		case key.NameEscape:
			v.closeQueryParamDialog()
		case key.NameEnter, key.NameReturn:
			v.confirmQueryParams()
		default:
			continue
		}
		// 一次按键只做一件事：确认之后弹窗已关，同一帧再捞到一颗 Enter 会把下一次
		// 执行也派出去（§6.20.3 那族「重复触发」的形状）。
		return
	}
}

func (v *View) queryParamDropdownOpen() bool {
	for _, row := range v.queryParamsRows {
		if row != nil && row.kind != nil && row.kind.Open() {
			return true
		}
	}
	return false
}

// queryParamsPlaceholder 是给那一行的提示：说清"按回车就执行"，因为 Enter 确实会执行。
func queryParamsPlaceholder(req queryRunRequest) string {
	if req.plan != nil {
		return "值（回车取计划）"
	}
	return "值（回车执行）"
}

func clampQueryParamKind(kind int) int {
	if kind < 0 || kind >= len(queryParamKindLabels) {
		return queryParamKindText
	}
	return kind
}

// bindQueryParamRow 把输入框与 model 对齐。
//
// 只有「本帧不持焦」才回填 model 值：持焦时编辑器里可能挂着输入法还没上屏的组合串，
// 用 model 盖回去等于把用户正在打的字吞掉（与 bindExecProcField 同一条 IME 教训）。
// 差别在**这里不 TrimSpace**：文本档的口径是"所见即所绑"，尾随空格是用户填进去的值。
func bindQueryParamRow(gtx gio.Context, row *queryParamRow) {
	if !gtx.Focused(&row.value.Editor) {
		if row.value.Editor.Text() != row.model.Text {
			row.value.Editor.SetText(row.model.Text)
		}
		return
	}
	row.model.Text = row.value.Editor.Text()
}

// layoutQueryParamModal 渲染填值弹窗。
func (v *View) layoutQueryParamModal(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	margin := gtx.Dp(unit.Dp(12))
	width := gtx.Dp(queryParamDialogWidth)
	if max := gtx.Constraints.Max.X - margin*2; max > 0 && width > max {
		width = max
	}
	height := gtx.Dp(queryParamDialogHeight)
	if max := gtx.Constraints.Max.Y - margin*2; max > 0 && height > max {
		height = max
	}
	return gio.Stack{Alignment: gio.Center}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return components.Background(gtx, theme.ColorScrimDialog, func(gtx gio.Context) gio.Dimensions {
				return gio.Dimensions{Size: gtx.Constraints.Max}
			})
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min = image.Pt(width, height)
			gtx.Constraints.Max = gtx.Constraints.Min
			return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutQueryParamHeader(gtx, th) }),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						return gio.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return v.layoutQueryParamList(gtx, th)
						})
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutQueryParamFooter(gtx, th) }),
				)
			})
		}),
	)
}

func (v *View) layoutQueryParamHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	rows := len(v.queryParamsRows)
	hint := "脚本里有 " + strconv.Itoa(rows) + " 处占位符：值走参数绑定，语句文本一个字都不改"
	if v.queryParamsReq.plan != nil {
		hint = "取计划也要填值：" + strconv.Itoa(rows) + " 处占位符，EXPLAIN 按绑定值估行数"
	}
	return components.Band(gtx, theme.HeaderRowHeight, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return icons.Draw(gtx, icons.IconSearch, theme.ColorPrimary, unit.Dp(15))
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(8)}.Layout(gtx, queryParamLabel(th, "查询参数", theme.ColorOnSurface, theme.FontBody, font.SemiBold).Layout)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				lbl := queryParamLabel(th, hint, theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal)
				lbl.MaxLines = 1
				return gio.Inset{Left: unit.Dp(10)}.Layout(gtx, lbl.Layout)
			}),
			gio.Flexed(1, queryParamSpring),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.queryParamsHeaderClose.Layout(gtx, th) }),
		)
	})
}

func (v *View) layoutQueryParamList(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutQueryParamHead(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				rows := v.queryParamsRows
				listStyle := material.List(th.Theme, &v.queryParamsList)
				listStyle.AnchorStrategy = material.Overlay
				listStyle.Track.Color = theme.ColorSurfaceContainerHigh
				listStyle.Indicator.Color = theme.ColorPrimary
				listStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer
				dims := listStyle.Layout(gtx, len(rows), func(gtx gio.Context, index int) gio.Dimensions {
					height := gtx.Dp(theme.RowHeight)
					gtx.Constraints.Min.Y = height
					gtx.Constraints.Max.Y = height
					return v.layoutQueryParamRow(gtx, th, rows[index], index)
				})
				dims.Size.X = gtx.Constraints.Max.X
				return dims
			}),
		)
	})
}

func (v *View) layoutQueryParamHead(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	height := gtx.Dp(theme.HeaderRowHeight)
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(queryParamHeadCell(th, "占位符", queryParamLabelWidth)),
			gio.Rigid(queryParamHeadCell(th, "值档", queryParamKindWidth)),
			gio.Flexed(1, queryParamHeadCell(th, "值", 0)),
		)
	})
}

// queryParamHeadCell 定宽列把 Min.X 与 Max.X 一起钉住；弹性列（width 传 0）必须把
// Min.X 抬到 Max.X，否则右侧那一列会贴回文字尾巴（与 snippetHeadCell 同一条）。
func queryParamHeadCell(th *theme.Theme, label string, width unit.Dp) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		return queryParamCell(th, label, theme.ColorOnSurfaceVariant, width, font.SemiBold)(gtx)
	}
}

func (v *View) layoutQueryParamRow(gtx gio.Context, th *theme.Theme, row *queryParamRow, index int) gio.Dimensions {
	bindQueryParamRow(gtx, row)
	if v.queryParamsFocus && index == 0 {
		// 焦点给第一格值：弹窗的意义就是让人打字，还要先点一下输入框是多余的。
		// 必须**与编辑器同帧**发命令——刚打开时这一格还没登记焦点过滤器，提前发会被
		// 判定为「目标不可见」而丢掉（与 Layout 末尾 pendingEditorFocus 同一条）。
		v.queryParamsFocus = false
		gtx.Execute(key.FocusCmd{Tag: &row.value.Editor})
	}
	isNull := row.model.Kind == queryParamKindNull
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(queryParamCell(th, row.slot.dialogLabel(), theme.ColorOnSurface, queryParamLabelWidth, font.SemiBold)),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(queryParamKindWidth)
			gtx.Constraints.Max.X = gtx.Dp(queryParamKindWidth)
			row.kind.Selected = clampQueryParamKind(row.model.Kind)
			return gio.Inset{Left: unit.Dp(4), Right: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				dims := row.kind.Layout(gtx, th)
				// 读值在 Layout **之后**：下拉这一帧刚把 Selected 改掉。
				row.model.Kind = queryParamKindOfLabel(row.kind.Current())
				return dims
			})
		}),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			// NULL 档把值框转只读而不是撤掉它：撤掉的那一格会连"这一行原本填过什么"
			// 一起看不见，切回文本档时内容还在却对不上刚才的空白，比灰着更能解释自己。
			row.value.Editor.ReadOnly = isNull
			row.value.Width = 0
			return gio.Inset{Left: unit.Dp(4), Right: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return row.value.Layout(gtx, th)
			})
		}),
	)
}

func (v *View) layoutQueryParamFooter(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		children := []gio.FlexChild{
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				lbl := queryParamLabel(th, "空着就是空串，不是 NULL；要 NULL 请把那一行的值档改成 NULL。值只记在本页签的内存里，不写进设置文件。",
					theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal)
				lbl.MaxLines = 2
				return gio.Inset{Bottom: unit.Dp(8)}.Layout(gtx, lbl.Layout)
			}),
		}
		if v.queryParamsError != "" {
			err := material.Body1(th.Theme, v.queryParamsError)
			err.Color = theme.ColorError
			err.TextSize = theme.FontSmall
			err.MaxLines = 3
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Bottom: unit.Dp(8)}.Layout(gtx, err.Layout)
			}))
		}
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Flexed(1, queryParamSpring),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.queryParamsCancel.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.queryParamsOK.Layout(gtx, th) }),
			)
		}))
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
	})
}

// queryParamCell 是一格文字。MaxLines=1 让超长的占位符原文收进省略号而不是把行撑高。
func queryParamCell(th *theme.Theme, value string, ink color.NRGBA, width unit.Dp, weight font.Weight) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		if width > 0 {
			gtx.Constraints.Min.X = gtx.Dp(width)
			gtx.Constraints.Max.X = gtx.Dp(width)
		} else {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
		}
		return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := queryParamLabel(th, value, ink, theme.FontSmall, weight)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		})
	}
}

func queryParamLabel(th *theme.Theme, value string, ink color.NRGBA, size unit.Sp, weight font.Weight) material.LabelStyle {
	lbl := material.Body1(th.Theme, value)
	lbl.Color = ink
	lbl.TextSize = size
	lbl.Font.Weight = weight
	return lbl
}

// queryParamSpring 是横向 Flex 里把后续控件顶到右边缘的弹性占位：必须是 Flexed 而不是
// 「回报整宽的 Rigid」，否则按钮会被塞进 Max.X=0 的约束里（同 snippetSpring）。
func queryParamSpring(gtx gio.Context) gio.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return gio.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Min.Y)}
}
