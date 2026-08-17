package mssql_profiler

import (
	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// View 是模块 1 的 Gio 视图，布局 1:1 对标 /doc/index.html 的 tab-mssql。
type View struct {
	Instance  *components.SelectBox
	Start     *components.Button
	Pause     *components.Button
	Clear     *components.Button
	Search    *components.TextField
	ExportTRC *components.Button

	FilterSPID     *components.Chip
	FilterDuration *components.Chip
	FilterDatabase *components.Chip
	FilterAdvanced *components.Chip
	AutoScroll     widget.Bool

	Grid *components.DataGrid

	Events []TraceEvent
	seq    int64
}

// NewView 创建带原型示例数据的模块视图。
func NewView() *View {
	v := &View{
		Instance: components.NewSelectBox([]string{
			"生产-ERP主库 (localhost\\SQLEXPRESS)",
			"预发-OrderDB (10.0.0.5:1433)",
		}, icons.IconDatabase),
		Start:     components.NewButton("跟踪中", icons.IconPlay, components.ButtonFilled),
		Pause:     components.NewButton("暂停", icons.IconPause, components.ButtonTonal),
		Clear:     components.NewButton("清空", icons.IconTrash, components.ButtonTonal),
		Search:    &components.TextField{Placeholder: "即时全文检索...", PrefixIcon: icons.IconSearch, Width: unit.Dp(140)},
		ExportTRC: components.NewButton("导出 TRC", icons.IconExport, components.ButtonTonal),

		FilterSPID:     components.NewChip("SPID: 54", icons.IconX),
		FilterDuration: components.NewChip("耗时 > 50ms", icons.IconX),
		FilterDatabase: components.NewChip("库: ERP_PROD", icons.IconX),
		FilterAdvanced: components.NewChip("高级过滤", icons.IconPlus),
	}
	v.Instance.Highlight = true
	v.FilterSPID.Selected = true
	v.FilterDuration.Selected = true
	v.FilterDatabase.Selected = true

	v.Grid = components.NewDataGrid(
		[]components.Column{
			{Title: "#", Width: unit.Dp(44)},
			{Title: "EventClass", Width: unit.Dp(140)},
			{Title: "状态", Width: unit.Dp(62)},
			{Title: "耗时(ms)", Width: unit.Dp(68)},
			{Title: "CPU", Width: unit.Dp(42)},
			{Title: "Reads", Width: unit.Dp(58)},
			{Title: "Writes", Width: unit.Dp(52)},
			{Title: "SPID", Width: unit.Dp(44)},
			{Title: "应用程序", Width: unit.Dp(110)},
			{Title: "数据库", Width: unit.Dp(80)},
			{Title: "执行语句 / RPC 批处理", Flex: 1},
		},
		[]components.Row{
			{Cells: []string{"1041", "SQL:BatchCompleted", "OK", "1.2", "0", "14", "0", "54", "OrderSyncService", "ERP_PROD", "SELECT id, status FROM sys_orders WHERE is_del = 0"}, BadgeKind: []components.BadgeKind{components.BadgeNone, components.BadgeNone, components.BadgeSuccess, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone}},
			{Cells: []string{"1042", "RPC:Completed", "SLOW", "340.5", "310", "4,120", "12", "89", "ReportWorkerJob", "ERP_PROD", "EXEC sp_executesql N'SELECT * FROM v_sales_stats WHERE c_date >= @dt'"}, BadgeKind: []components.BadgeKind{components.BadgeNone, components.BadgeNone, components.BadgeWarning, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone}, Selected: true},
			{Cells: []string{"1043", "SQL:BatchCompleted", "OK", "8.0", "10", "86", "4", "54", "OrderSyncService", "ERP_PROD", "UPDATE app_wallet SET balance = balance - 100 WHERE uid = 9021"}, BadgeKind: []components.BadgeKind{components.BadgeNone, components.BadgeNone, components.BadgeSuccess, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone, components.BadgeNone}},
		},
	)
	return v
}

func (v *View) syncProfiles() {
	v.Instance.Options = config.ProfileNames(config.ProfilesByType(config.ProfileMSSQL))
	if v.Instance.Selected >= len(v.Instance.Options) {
		v.Instance.Selected = 0
	}
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.syncProfiles()
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFilters(gtx, th) }),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
				return v.Grid.Layout(gtx, th)
			})
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutDetail(gtx, th) }),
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
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Start.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Pause.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Clear.Layout(gtx, th) }),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Search.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ExportTRC.Layout(gtx, th) }),
			)
		}),
	)
}

func (v *View) layoutFilters(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.FilterSPID.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.FilterDuration.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.FilterDatabase.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.FilterAdvanced.Layout(gtx, th) }),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			cb := material.CheckBox(th.Theme, &v.AutoScroll, "自动滚屏")
			cb.Color = theme.ColorOnSurfaceVariant
			cb.TextSize = unit.Sp(11)
			return cb.Layout(gtx)
		}),
	)
}

func (v *View) layoutDetail(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Spacing: gio.SpaceBetween}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, "格式化 T-SQL 详情 (SPID: 89)")
								lbl.Color = theme.ColorPrimary
								lbl.TextSize = unit.Sp(12)
								lbl.Font.Weight = font.SemiBold
								return lbl.Layout(gtx)
							}),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, "Reads: 4,120 | CPU: 310ms")
								lbl.Color = theme.ColorOutline
								lbl.TextSize = unit.Sp(11)
								return lbl.Layout(gtx)
							}),
						)
					})
				})
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				gtx.Constraints.Min.Y = gtx.Dp(100)
				return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, "EXEC sp_executesql N'SELECT * FROM v_sales_stats WITH(NOLOCK) WHERE c_date >= @dt', N'@dt date', @dt='2026-08-01';")
					lbl.Color = theme.ColorOnSurfaceVariant
					lbl.TextSize = unit.Sp(12)
					return lbl.Layout(gtx)
				})
			}),
		)
	})
}
