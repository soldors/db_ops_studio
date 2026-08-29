package components

import (
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"db_ops_studio/internal/ui/theme"
)

// ModalDialog draws a full-viewport scrim and a centered modal content widget.
// The scrim owns a non-pass-through pointer target so input cannot reach the
// page below the modal.
type ModalDialog struct {
	Visible  bool
	scrimTag struct{}
}

// Show makes the modal visible.
func (m *ModalDialog) Show() {
	m.Visible = true
}

// Hide makes the modal invisible.
func (m *ModalDialog) Hide() {
	m.Visible = false
}

// Layout renders the scrim first and the modal content above it.
func (m *ModalDialog) Layout(gtx gio.Context, content gio.Widget) gio.Dimensions {
	if !m.Visible {
		return gio.Dimensions{}
	}

	return gio.Stack{Alignment: gio.Center}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			size := gtx.Constraints.Max
			if size.X <= 0 || size.Y <= 0 {
				size = gtx.Constraints.Min
			}

			area := clip.Rect{Max: size}.Push(gtx.Ops)
			event.Op(gtx.Ops, &m.scrimTag)

			// Do not use pointer.PassOp here. The scrim must block pointer input
			// from reaching controls in the page below the modal.
			for {
				_, ok := gtx.Event(pointer.Filter{
					Target: &m.scrimTag,
					Kinds: pointer.Press | pointer.Release | pointer.Cancel |
						pointer.Scroll | pointer.Drag | pointer.Move | pointer.Enter | pointer.Leave,
				})
				if !ok {
					break
				}
			}

			paint.Fill(gtx.Ops, theme.ColorScrimDialog)
			area.Pop()
			return gio.Dimensions{Size: size}
		}),
		gio.Stacked(content),
	)
}
