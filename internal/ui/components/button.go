package components

import (
	"image/color"

	"gioui.org/font"
	"gioui.org/io/key"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/theme"
)

// releaseClickFocus 在消费掉一次点击后把键盘焦点交还给路由器。
//
// Gio 的 widget.Clickable 在鼠标按下时执行 key.FocusCmd 抢走焦点，而它自己的键盘
// 分支又把落在焦点上的 Return/Space 折算成一次点击。本项目的回车与空格是 SQL 编辑
// 器、终端和结果网格的内容键，于是「点一下新建标签页再按回车」每按一次就多建一个
// 页签。这里不改 vendored Gio（去掉那次 FocusCmd 会连带改变指针派发，影响面远超
// 本问题），只在动作控件消费点击的同一帧放弃焦点。
//
// 键盘激活本身保留：焦点经 FocusCmd 等其它途径落到控件时，Return/Space 仍然生效。
func releaseClickFocus(gtx gio.Context) {
	gtx.Execute(key.FocusCmd{Tag: nil})
}

// ButtonKind 区分原型中的 .btn-filled 与 .btn-tonal。
type ButtonKind uint8

const (
	ButtonFilled ButtonKind = iota
	ButtonTonal
	// ButtonText is a transparent text-only action button.
	ButtonText
)

// Button 是带可选 Lucide 前缀图标的 M3 按钮。
type Button struct {
	click   widget.Clickable
	Label   string
	Icon    string
	Kind    ButtonKind
	OnClick func()
	// OnClickContext is useful for actions that need the current frame
	// context, such as clipboard or invalidate commands. It takes precedence
	// over OnClick when set.
	OnClickContext func(gio.Context)
}

// NewButton 创建按钮。icon 传空字符串表示纯文本按钮。
func NewButton(label, icon string, kind ButtonKind) *Button {
	return &Button{Label: label, Icon: icon, Kind: kind}
}

func (b *Button) Clicked() *widget.Clickable { return &b.click }

func (b *Button) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if b.click.Clicked(gtx) {
		releaseClickFocus(gtx)
		if b.OnClickContext != nil {
			b.OnClickContext(gtx)
		} else if b.OnClick != nil {
			b.OnClick()
		}
	}
	if b.Kind == ButtonText {
		return b.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			// 文字按钮平时完全不铺底，鼠标经过必须浮出一档底色：它是这几类按钮里
			// 唯一「看不出自己可点」的。实心档不补悬停底色——两套色板的 PrimarySolid
			// 同为 #2563EB，没有更亮的一档可用，硬造一个色值会破坏 token 清单。
			hoverBg := color.NRGBA{}
			if b.click.Hovered() {
				hoverBg = theme.ColorHoverControl
			}
			return RoundedBackground(gtx, hoverBg, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(4), Right: unit.Dp(4), Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, b.Label)
					lbl.Color = theme.ColorPrimary
					lbl.TextSize = theme.FontSmall
					return lbl.Layout(gtx)
				})
			})
		})
	}
	return b.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(theme.ButtonHeight)
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y

		fg := theme.ColorOnPrimary
		if b.Kind == ButtonTonal {
			fg = theme.ColorOnSurface
		}

		content := func(gtx gio.Context) gio.Dimensions {
			// gio.Center 负责在按钮高度内整体垂直居中（Flex Middle 只对齐子项，不填充容器余量）。
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(theme.Pad12), Right: unit.Dp(theme.Pad12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					if b.Icon == "" {
						lbl := material.Body1(th.Theme, b.Label)
						lbl.Color = fg
						lbl.TextSize = theme.FontBody
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}
					return IconText(gtx, th, b.Icon, unit.Dp(14), fg, b.Label, theme.FontBody, fg, unit.Dp(6))
				})
			})
		}

		radius := gtx.Dp(theme.RadiusSm)
		if b.Kind == ButtonTonal {
			// 原型 .btn-tonal：bg-darkops-card + 1px border-darkops-border。
			// 悬停换成列表行同一档 HoverControl，比容器色拉开得更多。
			bg := theme.ColorSurfaceContainer
			if b.click.Hovered() {
				bg = theme.ColorHoverControl
			}
			return RoundedBordered(gtx, bg, theme.ColorOutlineVariant, radius, content)
		}
		// 实心档必须用 PrimarySolid（#2563EB）才保证白字过 WCAG AA。
		return RoundedBackground(gtx, theme.ColorPrimarySolid, radius, content)
	})
}
