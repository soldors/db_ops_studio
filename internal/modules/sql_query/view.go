package sql_query

import (
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"image/color"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// View 是模块 3 的 Gio 视图，布局对标 /doc/index.html 的 tab-query。
type View struct {
	Instance *components.SelectBox
	Schema   *components.SelectBox
	QueryTab *components.Chip
	NewTab   *components.Chip
	Execute  *components.Button
	Plan     *components.Button
	Format   *components.Button

	Editor widget.Editor

	ResultTab    *components.Chip
	MessageTab   *components.Chip
	ExportResult *components.Button

	Grid *components.DataGrid
}

// NewView 创建带原型示例数据的模块视图。
func NewView() *View {
	v := &View{
		Instance: components.NewSelectBox([]string{
			"生产-ERP主库 (MSSQL)",
			"核心-账务库 (Oracle 19c)",
		}, icons.IconDatabase),
		Schema:   components.NewSelectBox([]string{"dbo", "sys"}, ""),
		QueryTab: components.NewChip("Query_ERP.sql", icons.IconNavQuery),
		NewTab:   components.NewChip("", icons.IconPlus),
		Execute:  components.NewButton("执行 (F5)", icons.IconPlay, components.ButtonFilled),
		Plan:     components.NewButton("解释计划", icons.IconZap, components.ButtonTonal),
		Format:   components.NewButton("美化", icons.IconSparkles, components.ButtonTonal),

		ResultTab:    components.NewChip("结果集 1 (1,024 行)", ""),
		MessageTab:   components.NewChip("执行消息", ""),
		ExportResult: components.NewButton("导出", icons.IconExport, components.ButtonTonal),
	}
	v.Instance.Highlight = true
	v.QueryTab.Selected = true
	v.ResultTab.Selected = true

	v.Editor = widget.Editor{SingleLine: false}
	v.Editor.SetText(`SELECT u.id, u.username, u.email, COUNT(o.id) AS total_orders
FROM app_users u
LEFT JOIN app_orders o ON u.id = o.user_id
WHERE u.status = 'ACTIVE' AND u.created_at >= '2026-01-01'
GROUP BY u.id, u.username, u.email ORDER BY total_orders DESC;`)

	v.Grid = components.NewDataGrid(
		[]components.Column{
			{Title: "#", Width: unit.Dp(40)},
			{Title: "ID (int)", Width: unit.Dp(70)},
			{Title: "USERNAME", Flex: 1},
			{Title: "EMAIL", Flex: 1},
			{Title: "TOTAL_ORDERS", Width: unit.Dp(90)},
			{Title: "STATUS", Width: unit.Dp(70)},
		},
		[]components.Row{
			{Cells: []string{"1", "10001", "alex_developer", "alex@cloud.corp", "152", "ACTIVE"}, BadgeKind: []components.BadgeKind{components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeSuccess}},
			{Cells: []string{"2", "10002", "sarah_dba", "sarah@cloud.corp", "98", "ACTIVE"}, BadgeKind: []components.BadgeKind{components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeSuccess}, Selected: true},
			{Cells: []string{"3", "10003", "michael_ops", "m_ops@internal.net", "44", "ACTIVE"}, BadgeKind: []components.BadgeKind{components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeSuccess}},
		},
	)
	return v
}

func (v *View) syncProfiles() {
	v.Instance.Options = config.ProfileNames(config.ProfilesByTypes(config.ProfileMSSQL, config.ProfileOracle))
	if v.Instance.Selected >= len(v.Instance.Options) {
		v.Instance.Selected = 0
	}
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.syncProfiles()
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutBody(gtx, th) }),
	)
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					v.Instance.Width = unit.Dp(210)
					return v.Instance.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					v.Schema.Width = unit.Dp(100)
					return v.Schema.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.QueryTab.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.NewTab.Layout(gtx, th) }),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Execute.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Plan.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Format.Layout(gtx, th) }),
			)
		}),
	)
}

func (v *View) layoutBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSchemaTree(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutEditorAndResult(gtx, th) }),
	)
}

func (v *View) layoutSchemaTree(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.X = gtx.Dp(190)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Spacing: gio.SpaceBetween}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, "对象浏览器")
								lbl.Color = theme.ColorOnSurface
								lbl.TextSize = unit.Sp(12)
								return lbl.Layout(gtx)
							}),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return icons.Draw(gtx, icons.IconRefresh, theme.ColorOnSurfaceVariant, unit.Dp(13))
							}),
						)
					})
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.schemaNode(gtx, th, "▾", icons.IconFolder, "表 (Tables - 42)", true)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.schemaNode(gtx, th, "", icons.IconTable, "app_users", false)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.schemaNode(gtx, th, "", icons.IconTable, "app_orders", false)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.schemaNode(gtx, th, "", icons.IconTable, "sys_config", false)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.schemaNode(gtx, th, "▸", icons.IconFolder, "视图 (Views - 12)", false)
					}),
				)
			}),
		)
	})
}

func (v *View) schemaNode(gtx gio.Context, th *theme.Theme, expander, icon, name string, active bool) gio.Dimensions {
	return components.Background(gtx, schemaNodeColor(active), func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if expander != "" {
						lbl := material.Body1(th.Theme, expander)
						lbl.Color = theme.ColorOnSurfaceVariant
						return lbl.Layout(gtx)
					}
					return gio.Spacer{Width: unit.Dp(10)}.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					iconCol := theme.ColorOnSurfaceVariant
					textCol := theme.ColorOnSurfaceVariant
					if active {
						iconCol = theme.ColorPrimary
						textCol = theme.ColorPrimary
					}
					return components.IconText(gtx, th, icon, unit.Dp(13), iconCol, name, unit.Sp(11), textCol, unit.Dp(6))
				}),
			)
		})
	})
}

func schemaNodeColor(active bool) color.NRGBA {
	if active {
		return color.NRGBA{R: 0xD0, G: 0xBC, B: 0xFF, A: 0x1F}
	}
	return theme.ColorSurfaceContainerLow
}

func (v *View) layoutEditorAndResult(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutEditor(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutResult(gtx, th) }),
	)
}

func (v *View) layoutEditor(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(150)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	return components.Card(gtx, color.NRGBA{R: 0x0D, G: 0x0C, B: 0x11, A: 0xFF}, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, "1\n2\n3\n4\n5")
						lbl.Color = theme.ColorOutline
						lbl.TextSize = unit.Sp(11)
						return lbl.Layout(gtx)
					})
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					ed := material.Editor(th.Theme, &v.Editor, "")
					ed.TextSize = unit.Sp(12.5)
					ed.Color = theme.ColorOnSurface
					return ed.Layout(gtx)
				})
			}),
		)
	})
}

func (v *View) layoutResult(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
									gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ResultTab.Layout(gtx, th) }),
									gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
									gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.MessageTab.Layout(gtx, th) }),
								)
							}),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
									gio.Rigid(func(gtx gio.Context) gio.Dimensions {
										lbl := material.Body1(th.Theme, "耗时: 14.2ms")
										lbl.Color = theme.ColorOutline
										lbl.TextSize = unit.Sp(11)
										return lbl.Layout(gtx)
									}),
									gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
									gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ExportResult.Layout(gtx, th) }),
								)
							}),
						)
					})
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.Grid.Layout(gtx, th) }),
		)
	})
}
