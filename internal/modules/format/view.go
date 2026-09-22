// Package format 实现独立「格式化」模块：粘贴文本，选格式（自动/SQL/JSON/XML）
// 一键美化，与 SQL 查询模块同级的导航栏入口。
package format

import (
	"fmt"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/textformat"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// View 是格式化模块视图。
type View struct {
	editor widget.Editor
	// kindChips 平铺的格式选择按钮（非下拉）：自动识别 / SQL / JSON / XML。
	kindChips [4]*components.Chip
	kindIdx   int

	formatBtn *components.Button
	copyBtn   *components.Button
	clearBtn  *components.Button

	status     string
	statusErr  bool
	invalidate func()
}

var formatKindLabels = [...]string{"自动识别", "SQL", "JSON", "XML"}

// NewView 创建格式化视图。
func NewView() *View {
	v := &View{}
	for i, label := range formatKindLabels {
		idx := i
		chip := components.NewChip(label, "")
		chip.OnClick = func() {
			v.kindIdx = idx
			if v.invalidate != nil {
				v.invalidate()
			}
		}
		v.kindChips[idx] = chip
	}
	v.formatBtn = components.NewButton("格式化", icons.IconCode, components.ButtonFilled)
	v.formatBtn.OnClick = v.doFormat
	v.copyBtn = components.NewButton("复制结果", icons.IconCopy, components.ButtonTonal)
	v.copyBtn.OnClickContext = v.copyFormatted
	v.clearBtn = components.NewButton("清空", icons.IconTrash, components.ButtonTonal)
	v.clearBtn.OnClick = func() {
		v.editor.SetText("")
		v.status = ""
		v.statusErr = false
	}
	return v
}

// SetInvalidate 注入重绘回调。
func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

// StatusText 底部状态栏实时状态。
func (v *View) StatusText() string {
	if strings.TrimSpace(v.status) != "" {
		return "格式化 | " + v.status
	}
	return "格式化 | 就绪 · 粘贴文本后选择格式"
}

// kind 返回当前选择的目标格式。
func (v *View) kind() textformat.Kind {
	switch v.kindIdx {
	case 1:
		return textformat.SQL
	case 2:
		return textformat.JSON
	case 3:
		return textformat.XML
	default:
		return textformat.Auto
	}
}

// doFormat 对编辑器内容执行格式化，结果回填并给出状态反馈。
func (v *View) doFormat() {
	text := v.editor.Text()
	out, used, err := textformat.Format(v.kind(), text, textformat.IndentDefault)
	if err != nil {
		v.status = used.Label() + " 格式化失败: " + err.Error()
		v.statusErr = true
		if v.invalidate != nil {
			v.invalidate()
		}
		return
	}
	v.editor.SetText(out)
	if n := len([]rune(out)); n > 0 {
		v.editor.SetCaret(n, n)
	}
	v.status = "已格式化为 " + used.Label()
	v.statusErr = false
	if v.invalidate != nil {
		v.invalidate()
	}
}

// copyFormatted 一次性完成「格式化 + 复制」：按当前所选格式在内存中格式化，
// 结果回填编辑器并写入系统剪贴板；失败则报带行号的错误且不动原文。
func (v *View) copyFormatted(gtx gio.Context) {
	text := v.editor.Text()
	if strings.TrimSpace(text) == "" {
		v.status = "内容为空，无需复制"
		v.statusErr = true
		if v.invalidate != nil {
			v.invalidate()
		}
		return
	}
	out, used, err := textformat.Format(v.kind(), text, textformat.IndentDefault)
	if err != nil {
		v.status = used.Label() + " 格式化失败: " + err.Error()
		v.statusErr = true
		if v.invalidate != nil {
			v.invalidate()
		}
		return
	}
	gtx.Execute(clipboard.WriteCmd{
		Type: "application/text",
		Data: io.NopCloser(strings.NewReader(out)),
	})
	v.editor.SetText(out)
	if n := len([]rune(out)); n > 0 {
		v.editor.SetCaret(n, n)
	}
	v.status = fmt.Sprintf("已格式化为 %s 并复制 (%d 行)", used.Label(), strings.Count(out, "\n")+1)
	v.statusErr = false
	if v.invalidate != nil {
		v.invalidate()
	}
}

// Layout 渲染格式化界面：通栏工具条 + 面板标题条 + 铺满的编辑区，
// 与原型 view-format 一致——扁平色带，不套卡片。
func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutEditor(gtx, th) }),
		)
	})
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Band(gtx, theme.ToolbarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return v.layoutToolbarContent(gtx, th)
	})
}

func (v *View) layoutToolbarContent(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.IconText(gtx, th,
				icons.IconCode, unit.Dp(15), theme.ColorPrimary,
				"格式化", unit.Sp(13.5), theme.ColorOnSurface,
				unit.Dp(8),
			)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(16)}.Layout),
		// 平铺格式选择：无下拉浮层，点击即选中，不存在「点其他处不收回」。
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return v.layoutKindChip(gtx, th, 0)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return v.layoutKindChip(gtx, th, 1)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return v.layoutKindChip(gtx, th, 2)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return v.layoutKindChip(gtx, th, 3)
				}),
			)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.formatBtn.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.copyBtn.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.clearBtn.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "粘贴 SQL / JSON / XML 文本，选格式后一键美化")
			lbl.Color = theme.ColorOutline
			lbl.TextSize = unit.Sp(10.5)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
	)
}

// layoutKindChip 渲染单个格式选项 Chip，选中态高亮。
func (v *View) layoutKindChip(gtx gio.Context, th *theme.Theme, idx int) gio.Dimensions {
	chip := v.kindChips[idx]
	if chip == nil {
		return gio.Dimensions{}
	}
	chip.Selected = v.kindIdx == idx
	return chip.Layout(gtx, th)
}

// layoutPaneHeader 是原型面板的 h-8 小标题条：左侧标题，右侧状态或字符计数。
func (v *View) layoutPaneHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	right := fmt.Sprintf("%d 字符", len([]rune(v.editor.Text())))
	col := theme.ColorOnSurfaceVariant
	if v.status != "" {
		right = v.status
		if v.statusErr {
			col = theme.ColorError
		} else {
			col = theme.ColorSuccess
		}
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "格式化文本")
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = theme.FontSmall
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, right)
			lbl.Color = col
			lbl.TextSize = theme.FontSmall
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
	)
}

func (v *View) layoutEditor(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.Band(gtx, theme.PaneTabHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
				return v.layoutPaneHeader(gtx, th)
			})
		}),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return components.Background(gtx, theme.ColorEditorSurface, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{
					Top: theme.Pad12, Bottom: theme.Pad12, Left: theme.Pad12, Right: theme.Pad12,
				}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					v.editor.WrapPolicy = theme.CurrentEditorWrapPolicy()
					v.editor.HorizontalScroll = !theme.CurrentEditorWordWrap()
					ed := material.Editor(th.Theme, &v.editor, "")
					components.KeepFocusHome(gtx, &v.editor)
					ed.Font = theme.CurrentEditorFont()
					ed.TextSize = theme.CurrentEditorTextSize()
					ed.LineHeight = theme.CurrentEditorLineHeight()
					ed.LineHeightScale = 1
					ed.Color = theme.ColorOnSurface
					ed.CaretColor = theme.ColorPrimary
					ed.HintColor = theme.ColorOutline
					return ed.Layout(gtx)
				})
			})
		}),
	)
}
