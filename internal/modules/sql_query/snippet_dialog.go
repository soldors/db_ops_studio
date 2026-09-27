package sql_query

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/key"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// §6.19「快捷输入模板」的入口状态机与配置弹窗。
//
// 弹窗而不是设置中心：模板是用户数据不是偏好，而且配完就要回编辑器试打缩写，
// 隔着一个设置页等于让人跳一次。

// snippetRow 是模板列表一行的控件。行内动作一律按**缩写**定位：删掉一条会让后面全部
// 前移，按下标绑定的回调会在同一次遍历里捅到别的行上。
type snippetRow struct {
	click  widget.Clickable
	remove *components.IconButton
}

// 列表的定宽列。弹性列是正文预览，它吃掉剩下的一切。
const (
	snippetKeyColumn   = unit.Dp(96)
	snippetTitleColumn = unit.Dp(120)
	snippetKickColumn  = unit.Dp(26)
	snippetFormWidth   = unit.Dp(272)
)

// snippetPreviewRunes 是列表里正文预览的截断宽度（rune）。
const snippetPreviewRunes = 42

// snippetDialectLabels 把方言选项换成下拉的显示项，顺序即下标。
func snippetDialectLabels() []string {
	labels := make([]string, 0, len(snippetDialectOptions))
	for _, option := range snippetDialectOptions {
		labels = append(labels, option.Label)
	}
	return labels
}

// snippetPreview 把多行正文压成列表里的一行：折叠空白、按 rune 截断。
// 按字节切会在中文正文里劈出半个 UTF-8 序列，那一行直接变成乱码。
func snippetPreview(body string) string {
	oneLine := strings.Join(strings.Fields(body), " ")
	if utf8.RuneCountInString(oneLine) <= snippetPreviewRunes {
		return oneLine
	}
	return string([]rune(oneLine)[:snippetPreviewRunes-1]) + "…"
}

// toggleSnippetDialog 是工具栏那颗按钮的动作。已打开时再点一次是收起，
// 与那颗按钮「开关」的形状一致（结果框收起/展开那颗同理）。
func (v *View) toggleSnippetDialog() {
	if v.snippetOpen {
		v.closeSnippetDialog()
		return
	}
	v.openSnippetDialog()
}

func (v *View) openSnippetDialog() {
	v.ensureSQLSnippets()
	if v.snippetUnavailable() {
		return
	}
	v.snippetOpen = true
	v.snippetError = ""
	v.resetSnippetForm()
}

func (v *View) closeSnippetDialog() {
	v.snippetOpen = false
	v.snippetError = ""
}

func (v *View) resetSnippetForm() {
	v.snippetEditing = ""
	v.snippetKey.Editor.SetText("")
	v.snippetTitle.Editor.SetText("")
	v.snippetBody.SetText("")
	v.snippetDialect.Selected = 0
}

// loadSnippetIntoForm 把一条模板回填到编辑区：点列表行的就是这个意思，
// 回填之后接着改而不是清空重来。
func (v *View) loadSnippetIntoForm(snippet SQLSnippet) {
	v.snippetEditing = snippet.Key
	v.snippetKey.Editor.SetText(snippet.Key)
	v.snippetTitle.Editor.SetText(snippet.Title)
	v.snippetBody.SetText(snippet.Body)
	v.snippetDialect.Selected = snippetDialectOptionIndex(snippetBinding(snippet))
	v.snippetError = ""
}

// snippetForm 读出编辑区当前的内容。正文**原样取**（不 TrimSpace）：展开后光标停在
// 正文末尾，多留一个换行就是编辑器里多一行，这里替用户裁一下等于悄悄改了它的数据。
func (v *View) snippetForm() SQLSnippet {
	return SQLSnippet{
		Key:     strings.TrimSpace(v.snippetKey.Editor.Text()),
		Title:   strings.TrimSpace(v.snippetTitle.Editor.Text()),
		Body:    v.snippetBody.Text(),
		Dialect: snippetDialectKeyAt(v.snippetDialect.Selected),
	}
}

// saveSnippetFromForm 校验并落盘。成功后把编辑区清空回「新增」档：留着 editingKey 的话，
// 用户接着打下一条会在原地覆盖上一条。
func (v *View) saveSnippetFromForm() {
	if !v.snippetOpen {
		return
	}
	v.ensureSQLSnippets()
	if v.snippetUnavailable() {
		return
	}
	candidate := v.snippetForm()
	if msg := validateSQLSnippet(v.snippets, v.snippetEditing, candidate); msg != "" {
		v.snippetError = msg
		return
	}
	v.snippets = upsertSQLSnippet(v.snippets, candidate)
	v.snippetError = ""
	if !v.persistSQLSnippets() {
		return
	}
	v.setStatus("已保存快捷输入 " + candidate.Key + "：在编辑器里打 " + candidate.Key + " 按 Tab 展开")
	v.resetSnippetForm()
}

// deleteSnippet 删掉一条模板并写回。删的正是编辑区里那条时把表单清掉，
// 否则下一次「确认」会把刚删的那条又写回去。
func (v *View) deleteSnippet(key string) {
	v.ensureSQLSnippets()
	if v.snippetUnavailable() {
		return
	}
	before := len(v.snippets)
	v.snippets = removeSQLSnippet(v.snippets, key)
	if len(v.snippets) == before {
		return
	}
	if v.snippetEditing != "" && equalFoldASCII(v.snippetEditing, key) {
		v.resetSnippetForm()
	}
	if !v.persistSQLSnippets() {
		return
	}
	v.setStatus("已删除快捷输入 " + key)
}

// processSnippetKeys 让 Esc 关掉弹窗，与存储过程弹窗同一套手感。
//
// 刻意不按焦点过滤：弹窗刚打开时没有任何控件持焦，把 Esc 绑在某个输入框上就成了
// 「先点一下才关得掉」。下拉展开时让位给它自己处理，否则一次 Esc 既收下拉又关弹窗。
//
// 不给 Enter 配「确认」：正文是多行编辑器，回车是它的内容键；绑成保存等于用户每敲
// 一行就落一次密文盘。
func (v *View) processSnippetKeys(gtx gio.Context) {
	if v.snippetDialect.Open() {
		return
	}
	for {
		e, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			return
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		v.closeSnippetDialog()
		return
	}
}

func (v *View) ensureSnippetRows(n int) {
	for len(v.snippetRows) < n {
		remove := components.NewIconButton(icons.IconTrash, "删除这条模板")
		remove.Ghost = true
		v.snippetRows = append(v.snippetRows, &snippetRow{remove: remove})
	}
	if len(v.snippetRows) > n {
		v.snippetRows = v.snippetRows[:n]
	}
}

// layoutSnippetModal 渲染配置弹窗：700x460dp，窗口更小则向内收。
func (v *View) layoutSnippetModal(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	margin := gtx.Dp(unit.Dp(12))
	width := gtx.Dp(unit.Dp(700))
	if max := gtx.Constraints.Max.X - margin*2; max > 0 && width > max {
		width = max
	}
	height := gtx.Dp(unit.Dp(460))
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
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSnippetHeader(gtx, th) }),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						return gio.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return v.layoutSnippetBody(gtx, th)
						})
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSnippetFooter(gtx, th) }),
				)
			})
		}),
	)
}

func (v *View) layoutSnippetHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	hint := "已配 " + strconv.Itoa(len(v.snippets)) + " 条：在编辑器里打缩写，按 Tab 或 Enter 整段展开"
	return components.Band(gtx, theme.HeaderRowHeight, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return icons.Draw(gtx, icons.IconZap, theme.ColorPrimary, unit.Dp(15))
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(8)}.Layout(gtx, snippetLabel(th, "快捷输入模板", theme.ColorOnSurface, theme.FontBody, font.SemiBold).Layout)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				lbl := snippetLabel(th, hint, theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal)
				lbl.MaxLines = 1
				return gio.Inset{Left: unit.Dp(10)}.Layout(gtx, lbl.Layout)
			}),
			gio.Flexed(1, snippetSpring),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.snippetClose.Layout(gtx, th) }),
		)
	})
}

func (v *View) layoutSnippetBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.ensureSnippetRows(len(v.snippets))
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutSnippetList(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return gio.Spacer{Width: unit.Dp(12)}.Layout(gtx) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSnippetForm(gtx, th) }),
	)
}

func (v *View) layoutSnippetList(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if len(v.snippets) == 0 {
		return v.layoutSnippetEmptyList(gtx, th)
	}
	// 两份快照：行内 × 的回调会在 List 遍历途中删掉一条，本帧剩下的行必须按删之前的
	// 下标走完（与执行存储过程弹窗的参数表同一条口径）。
	items := v.snippets
	rows := v.snippetRows
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSnippetListHead(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				listStyle := material.List(th.Theme, &v.snippetList)
				listStyle.AnchorStrategy = material.Overlay
				listStyle.Track.Color = theme.ColorSurfaceContainerHigh
				listStyle.Indicator.Color = theme.ColorPrimary
				listStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer
				dims := listStyle.Layout(gtx, len(items), func(gtx gio.Context, index int) gio.Dimensions {
					return v.layoutSnippetRow(gtx, th, items[index], rows[index])
				})
				dims.Size.X = gtx.Constraints.Max.X
				return dims
			}),
		)
	})
}

// layoutSnippetEmptyList 是零条模板时的占位。整块边框留着，是为了让这一列的宽度
// 与有内容时一致——否则第一次打开弹窗会看到表单横向跳一下。
func (v *View) layoutSnippetEmptyList(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.UniformInset(unit.Dp(10)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "还没有模板。\n\n右边填一条缩写和正文，点「确认」保存，\n再回编辑器里打那个缩写就能按 Tab 展开。")
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = theme.FontSmall
			return lbl.Layout(gtx)
		})
	})
}

func (v *View) layoutSnippetListHead(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	height := gtx.Dp(theme.HeaderRowHeight)
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(snippetHeadCell(th, "缩写", snippetKeyColumn)),
			gio.Rigid(snippetHeadCell(th, "说明", snippetTitleColumn)),
			gio.Flexed(1, snippetHeadCell(th, "正文", 0)),
			gio.Rigid(snippetHeadCell(th, "", snippetKickColumn)),
		)
	})
}

// snippetHeadCell 定宽列把 Min.X 与 Max.X 一起钉住；弹性列（width 传 0）必须把
// Min.X 抬到 Max.X，否则 Gio 按子项回报尺寸排布，右侧的列会贴回文字尾巴。
func snippetHeadCell(th *theme.Theme, label string, width unit.Dp) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		dims := snippetCell(th, label, theme.ColorOnSurfaceVariant, width, font.SemiBold)(gtx)
		return dims
	}
}

func (v *View) layoutSnippetRow(gtx gio.Context, th *theme.Theme, snippet SQLSnippet, row *snippetRow) gio.Dimensions {
	height := gtx.Dp(theme.RowHeight)
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height
	// 回调按缩写绑，且每帧重绑：切片删过之后，留在旧闭包里的下标指向的是另一条。
	row.remove.OnClick = func() { v.deleteSnippet(snippet.Key) }
	if row.click.Clicked(gtx) {
		v.loadSnippetIntoForm(snippet)
	}
	selected := v.snippetEditing != "" && equalFoldASCII(v.snippetEditing, snippet.Key)
	bg, ink := components.OptionVisual(selected, row.click.Hovered())
	return row.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(snippetCell(th, snippet.Key, ink, snippetKeyColumn, font.SemiBold)),
				gio.Rigid(snippetCell(th, snippet.Title, theme.ColorOnSurfaceVariant, snippetTitleColumn, font.Normal)),
				gio.Flexed(1, snippetCell(th, snippetPreview(snippet.Body), theme.ColorOutline, 0, font.Normal)),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Right: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return row.remove.Layout(gtx, th)
					})
				}),
			)
		})
	})
}

// snippetCell 是列表的一格，MaxLines=1 让超长内容收进省略号而不是把行撑高。
func snippetCell(th *theme.Theme, value string, ink color.NRGBA, width unit.Dp, weight font.Weight) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		if width > 0 {
			gtx.Constraints.Min.X = gtx.Dp(width)
			gtx.Constraints.Max.X = gtx.Dp(width)
		} else {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
		}
		return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := snippetLabel(th, value, ink, theme.FontSmall, weight)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		})
	}
}

func (v *View) layoutSnippetForm(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	width := gtx.Dp(snippetFormWidth)
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(snippetFormLabel(th, "缩写")),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.snippetKey.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
		gio.Rigid(snippetFormLabel(th, "说明")),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.snippetTitle.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
		gio.Rigid(snippetFormLabel(th, "适用方言")),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			v.snippetDialect.Width = snippetFormWidth
			return v.snippetDialect.Layout(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
		gio.Rigid(snippetFormLabel(th, "正文（Tab 展开时整段落进编辑器）")),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutSnippetEditor(gtx, th) }),
	)
}

// layoutSnippetEditor 是那块多行正文框。高度由外层的 Flexed 给；纵向内缩要吃掉
// 降部，所以留给编辑器的裁剪带高就是框高减去这道内缩（见 SingleLineEditor 的记录）。
func (v *View) layoutSnippetEditor(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.snippetBody.SingleLine = false
	components.KeepFocusHome(gtx, &v.snippetBody)
	ed := material.Editor(th.Theme, &v.snippetBody, "SELECT TOP 100 * FROM dbo.orders")
	ed.Color = theme.ColorOnSurface
	ed.HintColor = theme.ColorOutline
	ed.SelectionColor = theme.ColorTextSelection
	ed.Font = theme.CurrentEditorFont()
	ed.TextSize = theme.CurrentEditorTextSize()
	ed.LineHeight = theme.CurrentEditorLineHeight()
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Top: unit.Dp(theme.Pad6), Right: unit.Dp(theme.Pad6), Bottom: unit.Dp(theme.Pad6), Left: unit.Dp(theme.Pad6)}.Layout(gtx, ed.Layout)
	})
}

func (v *View) layoutSnippetFooter(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		children := []gio.FlexChild{}
		if v.snippetError != "" {
			lbl := material.Body1(th.Theme, v.snippetError)
			lbl.Color = theme.ColorError
			lbl.TextSize = theme.FontSmall
			lbl.MaxLines = 2
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Bottom: unit.Dp(8)}.Layout(gtx, lbl.Layout)
			}))
		}
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Flexed(1, snippetSpring),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.snippetCancel.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.snippetOK.Layout(gtx, th) }),
			)
		}))
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
	})
}

func snippetLabel(th *theme.Theme, value string, ink color.NRGBA, size unit.Sp, weight font.Weight) material.LabelStyle {
	lbl := material.Body1(th.Theme, value)
	lbl.Color = ink
	lbl.TextSize = size
	lbl.Font.Weight = weight
	return lbl
}

// snippetFormLabel 是编辑区上方那行小字。它必须返回 Rigid 用的 gio.Widget，
// 而不是自己布局——Flex 的子项槽位要的是函数。
func snippetFormLabel(th *theme.Theme, value string) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		lbl := snippetLabel(th, value, theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal)
		return gio.Inset{Bottom: unit.Dp(3)}.Layout(gtx, lbl.Layout)
	}
}

// snippetSpring 是横向 Flex 里把后续控件顶到右边缘的弹性占位：必须是 Flexed 而不是
// 「回报整宽的 Rigid」，否则按钮会被塞进 Max.X=0 的约束里、再按自然宽度摆到容器外面
// （与 execProcSpring 同一条口径）。
func snippetSpring(gtx gio.Context) gio.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return gio.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Min.Y)}
}
