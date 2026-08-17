package oracle_profiler

import (
	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// View 是模块 2 的 Gio 视图，布局对标 /doc/index.html 的 tab-oracle。
type View struct {
	Instance   *components.SelectBox
	Refresh    *components.Button
	Trace10046 *components.Button
	Kill       *components.Button
	Search     *components.TextField
	TopSQL     *components.Button

	Grid *components.DataGrid
}

// NewView 创建带原型示例数据的模块视图。
func NewView() *View {
	v := &View{
		Instance: components.NewSelectBox([]string{
			"核心-账务库 (10.0.0.8:1521/ORCL)",
			"备用-分析库 (10.0.0.9:1521/ORCL)",
		}, icons.IconDatabase),
		Refresh:    components.NewButton("刷新会话流", icons.IconRefresh, components.ButtonFilled),
		Trace10046: components.NewButton("开启 10046 Trace", icons.IconZap, components.ButtonTonal),
		Kill:       components.NewButton("Kill Session", icons.IconSlash, components.ButtonTonal),
		Search:     &components.TextField{Placeholder: "过滤 SID / 用户...", PrefixIcon: icons.IconSearch, Width: unit.Dp(140)},
		TopSQL:     components.NewButton("Top SQL 汇总", "", components.ButtonTonal),
	}
	v.Instance.Highlight = true
	v.Grid = components.NewDataGrid(
		[]components.Column{
			{Title: "SID,SERIAL#", Width: unit.Dp(96)},
			{Title: "状态", Width: unit.Dp(84)},
			{Title: "用户名", Width: unit.Dp(90)},
			{Title: "等待事件 (Wait Event)", Flex: 1},
			{Title: "耗时", Width: unit.Dp(60)},
		},
		[]components.Row{
			{Cells: []string{"142, 5912", "ACTIVE", "CRM_APP", "db file sequential read", "1.4s"}, BadgeKind: []components.BadgeKind{components.BadgeNone, components.BadgeSuccess, components.BadgeNone, components.BadgeNone, components.BadgeNone}, Selected: true},
			{Cells: []string{"88, 12001", "LOCKED", "BILLING", "enq: TX - row lock contention", "45.2s"}, BadgeKind: []components.BadgeKind{components.BadgeNone, components.BadgeError, components.BadgeNone, components.BadgeNone, components.BadgeNone}},
			{Cells: []string{"204, 332", "INACTIVE", "SYS", "SQL*Net message from client", "0.1s"}, BadgeKind: []components.BadgeKind{components.BadgeNone, components.BadgeInfo, components.BadgeNone, components.BadgeNone, components.BadgeNone}},
		},
	)
	return v
}

func (v *View) syncProfiles() {
	v.Instance.Options = config.ProfileNames(config.ProfilesByType(config.ProfileOracle))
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
					v.Instance.Width = unit.Dp(250)
					return v.Instance.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Refresh.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Trace10046.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Kill.Layout(gtx, th) }),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Search.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.TopSQL.Layout(gtx, th) }),
			)
		}),
	)
}

func (v *View) layoutBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Flexed(0.45, func(gtx gio.Context) gio.Dimensions {
			return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
							return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, "活动会话 (Active V$SESSION - 4)")
								lbl.Color = theme.ColorOnSurface
								lbl.TextSize = unit.Sp(12)
								lbl.Font.Weight = font.SemiBold
								return lbl.Layout(gtx)
							})
						})
					}),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.Grid.Layout(gtx, th) }),
				)
			})
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout),
		gio.Flexed(0.55, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutSQL(gtx, th) }),
				gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutPlan(gtx, th) }),
			)
		}),
	)
}

func (v *View) layoutSQL(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, "当前执行 SQL (SQL_ID: 8q3v5p0m4x9zy)")
						lbl.Color = theme.ColorOnSurface
						lbl.TextSize = unit.Sp(12)
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					})
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, `SELECT c.cust_name, SUM(o.order_amount)
  FROM customers c
  JOIN orders o ON c.cust_id = o.cust_id
 WHERE o.order_date >= TRUNC(SYSDATE) - 30
 GROUP BY c.cust_name FOR UPDATE;`)
					lbl.Color = theme.ColorOnSurfaceVariant
					lbl.TextSize = unit.Sp(12)
					return lbl.Layout(gtx)
				})
			}),
		)
	})
}

func (v *View) layoutPlan(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, "Explain Plan (执行计划树)")
						lbl.Color = theme.ColorOnSurface
						lbl.TextSize = unit.Sp(12)
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					})
				})
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				gtx.Constraints.Min.Y = gtx.Dp(100)
				return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, `0 | SELECT STATEMENT (Optimizer=ALL_ROWS, Cost=452, Bytes=80K)
1 |   HASH GROUP BY
2 |     NESTED LOOPS
3 |       TABLE ACCESS FULL (CUSTOMERS)
4 |       INDEX RANGE SCAN (IDX_ORDERS_DATE)`)
					lbl.Color = theme.ColorOnSurfaceVariant
					lbl.TextSize = unit.Sp(11)
					return lbl.Layout(gtx)
				})
			}),
		)
	})
}
