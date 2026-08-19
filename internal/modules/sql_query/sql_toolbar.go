package sql_query

import (
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/theme"
)

// layoutSQLToolbar mirrors the compact action strip used by database clients:
// the page tabs stay in the global header while editor actions sit directly
// above the text surface and remain available for the active page.
func (v *View) layoutSQLToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, "SQL 编辑器")
					lbl.Color = theme.ColorOnSurfaceVariant
					lbl.TextSize = unit.Sp(10.5)
					return lbl.Layout(gtx)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Execute.Layout(gtx, th) }),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.CancelQuery.Layout(gtx, th) }),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Format.Layout(gtx, th) }),
					)
				}),
			)
		})
	})
}
