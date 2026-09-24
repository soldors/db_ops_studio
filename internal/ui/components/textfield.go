package components

import (
	"gioui.org/io/key"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// TextField 是带可选前缀图标的 M3 输入框。
type TextField struct {
	Editor        widget.Editor
	Placeholder   string
	PrefixIcon    string
	SuffixIcon    string
	Width         unit.Dp
	SuffixClick   widget.Clickable
	OnSuffixClick func()
}

func (t *TextField) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// 设置中心/工具栏的输入框全部按单行文本处理，避免多行编辑器在固定高度内不显示内容。
	t.Editor.SingleLine = true

	gtx.Constraints.Min.Y = gtx.Dp(theme.InputHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	if t.Width > 0 {
		gtx.Constraints.Min.X = gtx.Dp(t.Width)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
	}
	if t.SuffixClick.Clicked(gtx) {
		// 尾部图标（清空/搜索）按下时 Gio 会把键盘焦点从输入框挪到图标上，回车会
		// 再次触发图标动作；这里把焦点直接还给输入框本身。
		gtx.Execute(key.FocusCmd{Tag: &t.Editor})
		if t.OnSuffixClick != nil {
			t.OnSuffixClick()
		}
	}

	// 原型输入框：bg-darkops-card + 1px border-darkops-border + rounded(4dp)。
	// 纵向不做内缩：整格高就是编辑器的可画高度（见 SingleLineEditor 的裁剪说明），
	// 上下各抠 6dp 会把 28dp 格压成 16dp，拉丁字母的降部正好落在那条线以下。
	return RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Right: unit.Dp(6), Left: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if t.PrefixIcon == "" {
						return gio.Dimensions{}
					}
					return icons.Draw(gtx, t.PrefixIcon, theme.ColorOutline, unit.Dp(13))
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if t.PrefixIcon == "" {
						return gio.Dimensions{}
					}
					return gio.Spacer{Width: unit.Dp(6)}.Layout(gtx)
				}),
				gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
					return SingleLineEditor(gtx, th, &t.Editor, t.Placeholder)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if t.SuffixIcon == "" {
						return gio.Dimensions{}
					}
					return t.SuffixClick.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(1)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return icons.Draw(gtx, t.SuffixIcon, theme.ColorOutline, unit.Dp(14))
						})
					})
				}),
			)
		})
	})
}
