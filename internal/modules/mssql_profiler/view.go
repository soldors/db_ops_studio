package mssql_profiler

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gioui.org/io/clipboard"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

const maxVisibleEvents = 10000

// View is the SQL Server XEvents workbench. The event slice is intentionally
// bounded; the engine can continue collecting while the UI is paused.
type View struct {
	Instance   *components.SelectBox
	TargetDB   *components.SelectBox
	Start      *components.Button
	Pause      *components.Button
	Clear      *components.Button
	ResetHost  *components.Button
	ExportJSON *components.Button
	ExportCSV  *components.Button
	ExportTRC  *components.Button

	HostInput *components.TextField
	AppInput  *components.TextField
	Search    *components.TextField

	OnlyErrors  *components.Chip
	Deadlocks   *components.Chip
	Hardcoded   *components.Chip
	Slow        *components.Chip
	HighReads   *components.Chip
	CursorLoop  *components.Chip
	Writes      *components.Chip
	RPC         *components.Chip
	Transaction *components.Chip
	DDL         *components.Chip
	AutoScroll  widget.Bool

	Grid *components.DataGrid

	Events []TraceEvent

	mu          sync.Mutex
	pending     []TraceEvent
	engine      *Engine
	invalidate  func()
	paused      bool
	selected    int
	rowToEvent  []int
	detailTab   int
	detailClick [4]widget.Clickable
	status      string
	seq         int64
}

// NewView creates the tracker view with a small local sample so the layout is
// useful before a SQL Server profile is selected.
func NewView() *View {
	host, _ := os.Hostname()
	v := &View{
		Instance:   components.NewSelectBox(nil, icons.IconDatabase),
		TargetDB:   components.NewSelectBox([]string{"全库事件"}, ""),
		Start:      components.NewButton("捕获", icons.IconPlay, components.ButtonFilled),
		Pause:      components.NewButton("暂停", icons.IconPause, components.ButtonTonal),
		Clear:      components.NewButton("清空", icons.IconTrash, components.ButtonTonal),
		ResetHost:  components.NewButton("本机", icons.IconRefresh, components.ButtonTonal),
		ExportJSON: components.NewButton("JSON", icons.IconExport, components.ButtonTonal),
		ExportCSV:  components.NewButton("CSV", icons.IconExport, components.ButtonTonal),
		ExportTRC:  components.NewButton("TRC", icons.IconExport, components.ButtonTonal),
		HostInput:  &components.TextField{Placeholder: "全部主机", PrefixIcon: icons.IconServer, Width: unit.Dp(150)},
		AppInput:   &components.TextField{Placeholder: "程序名...", PrefixIcon: icons.IconFile, Width: unit.Dp(140)},
		Search:     &components.TextField{Placeholder: "模糊搜索...", PrefixIcon: icons.IconSearch, Width: unit.Dp(170)},
		selected:   -1,
		status:     "就绪 | XEvents 会话未启动",
	}
	v.HostInput.Editor.SetText(host)
	v.Instance.Highlight = true
	v.OnlyErrors = newToggleChip("仅看报错", icons.IconZap, func() {})
	v.Deadlocks = newToggleChip("死锁/阻塞", icons.IconSlash, func() {})
	v.Hardcoded = newToggleChip("硬拼接 SQL", "", func() {})
	v.Slow = newToggleChip(">100ms", icons.IconZap, func() {})
	v.HighReads = newToggleChip("高逻辑读 (>5k)", "", func() {})
	v.CursorLoop = newToggleChip("游标/循环", "", func() {})
	v.Writes = newToggleChip("写操作", "", func() {})
	v.RPC = newToggleChip("RPC 过程", "", func() {})
	v.Transaction = newToggleChip("事务流", "", func() {})
	v.DDL = newToggleChip("DDL 变更", "", func() {})
	v.OnlyErrors.OnClick = func() { v.OnlyErrors.Selected = !v.OnlyErrors.Selected }
	v.Deadlocks.OnClick = func() { v.Deadlocks.Selected = !v.Deadlocks.Selected }
	v.Hardcoded.OnClick = func() { v.Hardcoded.Selected = !v.Hardcoded.Selected }
	v.Slow.OnClick = func() { v.Slow.Selected = !v.Slow.Selected }
	v.HighReads.OnClick = func() { v.HighReads.Selected = !v.HighReads.Selected }
	v.CursorLoop.OnClick = func() { v.CursorLoop.Selected = !v.CursorLoop.Selected }
	v.Writes.OnClick = func() { v.Writes.Selected = !v.Writes.Selected }
	v.RPC.OnClick = func() { v.RPC.Selected = !v.RPC.Selected }
	v.Transaction.OnClick = func() { v.Transaction.Selected = !v.Transaction.Selected }
	v.DDL.OnClick = func() { v.DDL.Selected = !v.DDL.Selected }

	v.Start.OnClick = func() {
		if v.engine != nil && v.engine.Running() {
			v.stopCapture()
			return
		}
		v.startCapture()
	}
	v.Pause.OnClick = func() {
		v.paused = !v.paused
		if v.paused {
			v.Pause.Label = "继续"
			v.status = "已暂停 | 列表冻结，后台仍保留最新事件"
		} else {
			v.Pause.Label = "暂停"
			v.status = "捕获中 | 列表已恢复"
		}
	}
	v.Clear.OnClick = func() {
		v.mu.Lock()
		v.Events = v.Events[:0]
		v.pending = v.pending[:0]
		v.selected = -1
		v.mu.Unlock()
		v.status = "已清空"
	}
	v.ResetHost.OnClick = func() { v.HostInput.Editor.SetText(host) }
	v.ExportJSON.OnClick = func() { v.export("json") }
	v.ExportCSV.OnClick = func() { v.export("csv") }
	v.ExportTRC.OnClick = func() { v.export("trc") }

	v.Grid = components.NewDataGrid(traceColumns(), nil)
	v.Grid.OnRowClick = func(index int) {
		if index >= 0 && index < len(v.rowToEvent) {
			v.selected = v.rowToEvent[index]
		}
	}
	v.Events = sampleEvents(host)
	return v
}

func newToggleChip(label, icon string, fn func()) *components.Chip {
	c := components.NewChip(label, icon)
	c.OnClick = fn
	return c
}

func traceColumns() []components.Column {
	return []components.Column{
		{Title: "#", Width: unit.Dp(42)},
		{Title: "时间", Width: unit.Dp(78)},
		{Title: "事件类型", Width: unit.Dp(132)},
		{Title: "状态", Width: unit.Dp(74)},
		{Title: "耗时(ms)", Width: unit.Dp(70)},
		{Title: "逻辑读", Width: unit.Dp(68)},
		{Title: "SPID", Width: unit.Dp(48)},
		{Title: "数据库", Width: unit.Dp(100)},
		{Title: "应用名", Width: unit.Dp(120)},
		{Title: "SQL 语句 / 错误信息概要", Flex: 1},
	}
}

func sampleEvents(host string) []TraceEvent {
	now := time.Now()
	return []TraceEvent{
		{Seq: 108, Timestamp: now.Add(-5 * time.Second), EventClass: "sql_batch_completed", Status: "OK", DurationMS: 1.2, Reads: 14, SPID: 58, Hostname: host, App: "DapperApp.exe", Database: "db_local_dev", Statement: "SELECT UserID, NickName FROM Users WHERE IsActive = 1"},
		{Seq: 109, Timestamp: now.Add(-4 * time.Second), EventClass: "error_reported", Status: "Msg 208", ErrorNo: 208, Severity: 16, State: 1, SPID: 58, Hostname: host, App: "DapperApp.exe", Database: "db_local_dev", Message: "Invalid object name 'Invalid_Table_Name'.", Statement: "SELECT * FROM Invalid_Table_Name"},
		{Seq: 110, Timestamp: now.Add(-3 * time.Second), EventClass: "sql_batch_completed", Status: "HIGH READS", DurationMS: 18.4, Reads: 18420, SPID: 58, Hostname: host, App: "DapperApp.exe", Database: "db_local_dev", Statement: "SELECT * FROM Orders WHERE OrderDesc LIKE '%urgent%'"},
		{Seq: 111, Timestamp: now.Add(-2 * time.Second), EventClass: "xml_deadlock_report", Status: "DEADLOCK", SPID: 64, Hostname: host, App: "OrderWorker", Database: "db_local_dev", Message: "Deadlock victim SPID: 64, Lock resource: KEY: db_local_dev.dbo.Wallet"},
		{Seq: 112, Timestamp: now.Add(-time.Second), EventClass: "rpc_completed", Status: "SLOW", DurationMS: 342.1, Reads: 4120, SPID: 62, Hostname: host, App: "DapperApp.exe", Database: "db_local_dev", Statement: "EXEC sp_executesql N'UPDATE Orders SET Status = @p0'"},
	}
}

func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

func (v *View) filter() FilterState {
	return FilterState{
		Hostname: v.HostInput.Editor.Text(), Application: v.AppInput.Editor.Text(), Search: v.Search.Editor.Text(),
		Database: v.TargetDB.Current(), OnlyErrors: v.OnlyErrors.Selected, Deadlocks: v.Deadlocks.Selected,
		HardcodedSQL: v.Hardcoded.Selected, SlowQueries: v.Slow.Selected, HighReads: v.HighReads.Selected,
		CursorLoop: v.CursorLoop.Selected, WriteOperation: v.Writes.Selected, RPC: v.RPC.Selected,
		Transaction: v.Transaction.Selected, DDL: v.DDL.Selected,
	}
}

func (v *View) syncProfiles() {
	profiles := config.ProfilesByType(config.ProfileMSSQL)
	names := config.ProfileNames(profiles)
	current := v.Instance.Current()
	v.Instance.Options = names
	if current != "" {
		for i, name := range names {
			if name == current {
				v.Instance.Selected = i
				return
			}
		}
	}
	if v.Instance.Selected >= len(names) {
		v.Instance.Selected = 0
	}
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.syncProfiles()
	v.drainPending()
	v.refreshRows()
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(7)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFilters(gtx, th) }),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions { return v.Grid.Layout(gtx, th) })
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutDetail(gtx, th) }),
	)
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					v.Instance.Width = unit.Dp(240)
					return v.Instance.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout), gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Start.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout), gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Pause.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout), gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Clear.Layout(gtx, th) }),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.HostInput.Layout(gtx, th) }), gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ResetHost.Layout(gtx, th) }), gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.AppInput.Layout(gtx, th) }), gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Search.Layout(gtx, th) }), gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ExportJSON.Layout(gtx, th) }), gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ExportCSV.Layout(gtx, th) }), gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ExportTRC.Layout(gtx, th) }),
			)
		}),
	)
}

func (v *View) layoutFilters(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				chipChild(v.OnlyErrors, th), chipChild(v.Deadlocks, th), chipChild(v.Hardcoded, th), chipChild(v.Slow, th), chipChild(v.HighReads, th), chipChild(v.CursorLoop, th), chipChild(v.Writes, th), chipChild(v.RPC, th), chipChild(v.Transaction, th), chipChild(v.DDL, th),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					v.TargetDB.Width = unit.Dp(120)
					return v.TargetDB.Layout(gtx, th)
				}),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			cb := material.CheckBox(th.Theme, &v.AutoScroll, "滚屏")
			cb.Color, cb.TextSize = theme.ColorOnSurfaceVariant, unit.Sp(11)
			return cb.Layout(gtx)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, v.status)
			lbl.Color, lbl.TextSize, lbl.MaxLines = theme.ColorOutline, unit.Sp(10), 1
			return lbl.Layout(gtx)
		}),
	)
}

func chipChild(c *components.Chip, th *theme.Theme) gio.FlexChild {
	return gio.Rigid(func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Right: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions { return c.Layout(gtx, th) })
	})
}

func (v *View) layoutDetail(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = gtx.Dp(150), gtx.Dp(150)
	return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutDetailTabs(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutDetailBody(gtx, th) }),
		)
	})
}

func (v *View) layoutDetailTabs(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, tabChild(v, 0, "完整 SQL", th), tabChild(v, 1, "错误诊断", th), tabChild(v, 2, "I/O 与执行指标", th), tabChild(v, 3, "上下文", th))
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					btn := components.NewButton("复制", icons.IconExport, components.ButtonTonal)
					if btn.Clicked().Clicked(gtx) {
						if ev := v.selectedEvent(); ev != nil {
							gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(eventText(*ev)))})
						}
					}
					return btn.Layout(gtx, th)
				}),
			)
		})
	})
}

func tabChild(v *View, index int, label string, th *theme.Theme) gio.FlexChild {
	return gio.Rigid(func(gtx gio.Context) gio.Dimensions {
		btn := &v.detailClick[index]
		return btn.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			if btn.Clicked(gtx) {
				v.detailTab = index
			}
			bg, fg := theme.ColorSurfaceContainerHighest, theme.ColorOnSurface
			if v.detailTab == index {
				bg, fg = theme.ColorPrimary, theme.ColorOnPrimary
			}
			return components.RoundedBackground(gtx, bg, gtx.Dp(6), func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, label)
					lbl.Color, lbl.TextSize = fg, unit.Sp(10.5)
					return lbl.Layout(gtx)
				})
			})
		})
	})
}

func (v *View) layoutDetailBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	ev := v.selectedEvent()
	if ev == nil {
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "选择一条事件查看详情")
			lbl.Color = theme.ColorOutline
			return lbl.Layout(gtx)
		})
	}
	text := eventText(*ev)
	switch v.detailTab {
	case 1:
		text = fmt.Sprintf("[SQL Error Reported] Msg: %d | Severity: %d | State: %d\n%s\n排查建议: 检查当前数据库、Schema 前缀与对象名称。", ev.ErrorNo, ev.Severity, ev.State, ev.Message)
	case 2:
		text = fmt.Sprintf("CPU: %d ms\n逻辑读: %d\n逻辑写: %d\n耗时: %.3f ms", ev.CPU, ev.Reads, ev.Writes, ev.DurationMS)
	case 3:
		text = fmt.Sprintf("SPID: %d\n数据库: %s\n登录用户: %s\nHostname: %s\n应用程序: %s", ev.SPID, ev.Database, ev.Username, ev.Hostname, ev.App)
	}
	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		lbl := material.Body1(th.Theme, text)
		lbl.Color, lbl.TextSize, lbl.MaxLines = theme.ColorOnSurfaceVariant, unit.Sp(11.5), 6
		lbl.Font.Typeface = "monospace"
		return lbl.Layout(gtx)
	})
}

func (v *View) selectedEvent() *TraceEvent {
	if v.selected < 0 || v.selected >= len(v.Events) {
		return nil
	}
	return &v.Events[v.selected]
}

func (v *View) drainPending() {
	if v.paused {
		return
	}
	v.mu.Lock()
	pending := append([]TraceEvent(nil), v.pending...)
	v.pending = v.pending[:0]
	v.mu.Unlock()
	for _, ev := range pending {
		v.seq++
		if ev.Seq == 0 {
			ev.Seq = v.seq
		}
		v.Events = append(v.Events, ev)
	}
	if len(v.Events) > maxVisibleEvents {
		v.Events = append([]TraceEvent(nil), v.Events[len(v.Events)-maxVisibleEvents:]...)
	}
	if len(pending) > 0 && v.AutoScroll.Value {
		v.Grid.ScrollToEnd()
	}
}

func (v *View) refreshRows() {
	filter := v.filter()
	v.rowToEvent = v.rowToEvent[:0]
	rows := make([]components.Row, 0, len(v.Events))
	for i, ev := range v.Events {
		if !filter.Match(ev) {
			continue
		}
		status, kind := ClassifyStatus(ev)
		badge := components.BadgeNone
		switch kind {
		case "success":
			badge = components.BadgeSuccess
		case "warning":
			badge = components.BadgeWarning
		case "error", "deadlock":
			badge = components.BadgeError
		}
		cells := []string{fmt.Sprintf("%d", ev.Seq), ev.Timestamp.Format("15:04:05"), ev.EventClass, status, fmt.Sprintf("%.1f", ev.DurationMS), fmt.Sprintf("%d", ev.Reads), fmt.Sprintf("%d", ev.SPID), ev.Database, ev.App, eventText(ev)}
		rows = append(rows, components.Row{Cells: cells, BadgeKind: []components.BadgeKind{0, 0, 0, badge}, Selected: i == v.selected})
		v.rowToEvent = append(v.rowToEvent, i)
	}
	v.Grid.Rows = rows
}

func (v *View) startCapture() {
	profiles := config.ProfilesByType(config.ProfileMSSQL)
	if len(profiles) == 0 || v.Instance.Current() == "" {
		v.status = "未找到 MSSQL 连接配置，请先在设置中心添加连接"
		return
	}
	var p config.ConnectionProfile
	for _, item := range profiles {
		if item.Name == v.Instance.Current() {
			p = item
			break
		}
	}
	if p.Host == "" {
		v.status = "连接配置缺少主机地址"
		return
	}
	e := NewEngine(EngineConfig{Host: p.Host, Port: p.Port, User: p.User, Password: p.Password, Database: p.Database, Instance: p.Service})
	e.SetEventHandler(func(ev TraceEvent) {
		v.mu.Lock()
		if len(v.pending) >= maxVisibleEvents {
			v.pending = v.pending[1:]
		}
		v.pending = append(v.pending, ev)
		v.mu.Unlock()
		if v.invalidate != nil {
			v.invalidate()
		}
	})
	if err := e.StartXEventSession(context.Background()); err != nil {
		v.status = "启动失败: " + err.Error()
		return
	}
	v.engine = e
	v.Start.Label, v.Start.Icon = "停止", icons.IconStop
	v.status = "捕获中 | XEvents ring_buffer 已启动"
}

func (v *View) stopCapture() {
	if v.engine != nil {
		_ = v.engine.StopXEventSession(context.Background())
		v.engine = nil
	}
	v.Start.Label, v.Start.Icon = "捕获", icons.IconPlay
	v.status = "已停止 | XEvents 会话已清理"
}

func (v *View) export(ext string) {
	dir, err := config.EnsureAppDataDir()
	if err != nil {
		v.status = "导出失败: " + err.Error()
		return
	}
	path := filepath.Join(dir, "trace-"+time.Now().Format("20060102-150405")+"."+ext)
	f, err := os.Create(path)
	if err != nil {
		v.status = "导出失败: " + err.Error()
		return
	}
	defer f.Close()
	filter := v.filter()
	events := make([]TraceEvent, 0, len(v.Events))
	for _, ev := range v.Events {
		if filter.Match(ev) {
			events = append(events, ev)
		}
	}
	switch ext {
	case "json":
		err = ExportJSON(f, events)
	case "csv":
		err = ExportCSV(f, events)
	default:
		err = ExportTRC(f, events)
	}
	if err != nil {
		v.status = "导出失败: " + err.Error()
		return
	}
	v.status = "已导出: " + path
}
