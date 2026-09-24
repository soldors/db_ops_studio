package sql_query

import (
	"fmt"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/theme"
)

// layoutSQLToolbar mirrors the compact action strip used by database clients:
// the page tabs stay in the global header while editor actions sit directly
// above the text surface and remain available for the active page.
func (v *View) layoutSQLToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	page := v.currentPage()
	return components.Band(gtx, theme.ExecBarHeight, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return v.layoutSQLToolbarContent(gtx, th, page)
	})
}

func (v *View) layoutSQLToolbarContent(gtx gio.Context, th *theme.Theme, page *QueryPage) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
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
					text := fmt.Sprintf("%s | UTF-8 | %s", cursorPosition(page), dialectLabelForProfile(v.profileForPage(page)))
					lbl := material.Body1(th.Theme, text)
					lbl.Color = theme.ColorOutline
					lbl.TextSize = unit.Sp(10)
					return lbl.Layout(gtx)
				}),
			)
		}),
	)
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

// dialectLabelForProfile 按**连接类型**给方言名。
//
// 旧实现是 dialectLabel(sqlText)：只看文本里有没有 "PL/SQL"，其余一律报 "T-SQL"，
// 于是 MySQL 连接的工具栏显示「T-SQL」——方言由连接决定，不由用户写的字决定。
// 顺带把「连接还没选」这一档显式画成占位符，而不是假装成 T-SQL。
func dialectLabelForProfile(p *config.ConnectionProfile) string {
	if p == nil {
		return "未连接"
	}
	switch p.Type {
	case config.ProfileOracle:
		return "PL/SQL"
	case config.ProfileMySQL:
		return "MySQL"
	case config.ProfileMSSQL:
		return "T-SQL"
	case config.ProfilePostgres:
		return "PostgreSQL"
	default:
		return "SQL"
	}
}
