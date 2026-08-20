package components

import (
	"image"
	"image/color"

	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// IconButton is a compact toolbar action. Hint is rendered as a small
// non-interactive tooltip while the pointer is over the button.
type IconButton struct {
	click    widget.Clickable
	Icon     string
	Hint     string
	Disabled bool
	// Ghost keeps the compact control transparent until it is hovered.
	// It is used by secondary controls such as the schema tree actions.
	Ghost   bool
	OnClick func()
}

func NewIconButton(icon, hint string) *IconButton {
	return &IconButton{Icon: icon, Hint: hint}
}

func (b *IconButton) Clicked() *widget.Clickable { return &b.click }

func (b *IconButton) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if !b.Disabled && b.click.Clicked(gtx) && b.OnClick != nil {
		b.OnClick()
	}
	if !b.Disabled {
		pointer.CursorPointer.Add(gtx.Ops)
	}
	return gio.Stack{}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return b.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				size := gtx.Dp(30)
				if b.Ghost {
					size = gtx.Dp(26)
				}
				gtx.Constraints.Min = image.Pt(size, size)
				gtx.Constraints.Max = gtx.Constraints.Min
				bg := theme.ColorSurfaceContainerHighest
				fg := theme.ColorOnSurfaceVariant
				if b.Disabled {
					if b.Ghost {
						bg = color.NRGBA{}
					} else {
						bg = theme.ColorSurfaceContainerLow
					}
					fg = theme.ColorOutline
				} else if b.Ghost {
					bg = color.NRGBA{}
					if b.click.Hovered() {
						bg = color.NRGBA{R: 0xD0, G: 0xBC, B: 0xFF, A: 0x24}
						fg = theme.ColorPrimary
					}
				} else if b.click.Hovered() {
					bg = color.NRGBA{R: 0xD0, G: 0xBC, B: 0xFF, A: 0x24}
					fg = theme.ColorPrimary
				}
				return RoundedBackground(gtx, bg, gtx.Dp(6), func(gtx gio.Context) gio.Dimensions {
					return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return icons.Draw(gtx, b.Icon, fg, unit.Dp(15))
					})
				})
			})
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			if b.Disabled || !b.click.Hovered() || b.Hint == "" {
				return gio.Dimensions{}
			}
			defer pointer.PassOp{}.Push(gtx.Ops).Pop()
			macro := op.Record(gtx.Ops)
			label := material.Body1(th.Theme, b.Hint)
			label.Color = theme.ColorOnSurface
			label.TextSize = unit.Sp(10)
			label.MaxLines = 1
			dims := Card(gtx, theme.ColorSurfaceContainerHighest, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, label.Layout)
			})
			call := macro.Stop()
			x := (gtx.Constraints.Max.X - dims.Size.X) / 2
			if x < 0 {
				x = 0
			}
			defer op.Offset(image.Pt(x, -dims.Size.Y-gtx.Dp(4))).Push(gtx.Ops).Pop()
			call.Add(gtx.Ops)
			return gio.Dimensions{}
		}),
	)
}
