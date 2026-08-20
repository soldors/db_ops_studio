package sql_query

import (
	"fmt"
	"strings"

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
	page := v.currentPage()
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							lbl := material.Body1(th.Theme, "SQL 编辑器")
							lbl.Color = theme.ColorOnSurfaceVariant
							lbl.TextSize = unit.Sp(10.5)
							return lbl.Layout(gtx)
						}),
						gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Execute.Layout(gtx, th) }),
						gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							v.CancelQuery.Disabled = !v.queryRunning
							return v.CancelQuery.Layout(gtx, th)
						}),
						gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Format.Layout(gtx, th) }),
					)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							v.Instance.Width = unit.Dp(150)
							return v.Instance.Layout(gtx, th)
						}),
						gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							v.Schema.Width = unit.Dp(100)
							return v.Schema.Layout(gtx, th)
						}),
						gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							text := fmt.Sprintf("%s | UTF-8 | %s", cursorPosition(page), dialectLabel(page.Editor.Text()))
							lbl := material.Body1(th.Theme, text)
							lbl.Color = theme.ColorOutline
							lbl.TextSize = unit.Sp(10)
							return lbl.Layout(gtx)
						}),
					)
				}),
			)
		})
	})
}

func cursorPosition(page *QueryPage) string {
	if page == nil {
		return "行 1, 列 1"
	}
	caret, _ := page.Editor.Selection()
	text := []rune(page.Editor.Text())
	if caret < 0 {
		caret = 0
	}
	if caret > len(text) {
		caret = len(text)
	}
	line := 1
	column := 1
	for _, r := range text[:caret] {
		if r == '\n' {
			line++
			column = 1
		} else {
			column++
		}
	}
	return fmt.Sprintf("行 %d, 列 %d", line, column)
}

func dialectLabel(sqlText string) string {
	if strings.Contains(strings.ToUpper(sqlText), "PL/SQL") {
		return "PL/SQL"
	}
	return "T-SQL"
}
