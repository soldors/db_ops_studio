package oracle_profiler

import (
	"context"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gioui.org/io/clipboard"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

const maxEvents = 10000

type View struct {
	Instance   *components.SelectBox
	Start      *components.Button
	Pause      *components.Button
	Clear      *components.Button
	Refresh    *components.Button
	Trace10046 *components.Button
	Kill       *components.Button
	Export     *components.Button
	Search     *components.TextField
	LocalOnly  widget.Bool
	AutoScroll widget.Bool

	Grid         *components.DataGrid
	Events       []TraceEvent
	rowToEvent   []int
	selected     int
	detailTab    int
	detailTabs   [5]widget.Clickable
	detailCopy   *components.Button
	exportOpen   bool
	exportClicks [3]widget.Clickable

	engine          *Engine
	ctx             context.Context
	cancel          context.CancelFunc
	rowsCh          chan []SessionRow
	statusCh        chan string
	pending         []TraceEvent
	mu              sync.Mutex
	invalidate      func()
	paused          bool
	autoInitialized bool
	seq             int64
	previous        map[SessionKey]SessionRow
	status          string
	planText        string
	planSQLID       string
	planLoading     bool
	traceEnabled    bool
	lastVisibleRows int
	lastEventRows   int
}

// StatusText 底部状态栏实时状态（跟踪/暂停与绑定资产）。
func (v *View) StatusText() string {
	if strings.TrimSpace(v.status) != "" {
		return "Oracle | " + v.status
	}
	return "Oracle | 就绪 | 会话未跟踪"
}

func NewView() *View {
	v := &View{
		Instance:   components.NewSelectBox(nil, icons.IconDatabase),
		Start:      components.NewButton("开始跟踪", icons.IconPlay, components.ButtonFilled),
		Pause:      components.NewButton("暂停", icons.IconPause, components.ButtonTonal),
		Clear:      components.NewButton("清空", icons.IconTrash, components.ButtonTonal),
		Refresh:    components.NewButton("刷新", icons.IconRefresh, components.ButtonTonal),
		Trace10046: components.NewButton("开启 Trace", icons.IconZap, components.ButtonTonal),
		Kill:       components.NewButton("Kill Session", icons.IconSlash, components.ButtonTonal),
		Export:     components.NewButton("导出", icons.IconExport, components.ButtonTonal),
		Search:     &components.TextField{Placeholder: "搜索 SQL / SID / 用户 / 等待事件", PrefixIcon: icons.IconSearch, Width: unit.Dp(245)},
		rowsCh:     make(chan []SessionRow, 2), statusCh: make(chan string, 8), selected: -1, status: "就绪 | Oracle 跟踪未启动",
		previous: make(map[SessionKey]SessionRow), planText: "选择会话后加载执行计划",
	}
	// Oracle environments are commonly remote. Default to all sessions so a
	// remote application is not accidentally hidden by the local-host filter.
	v.LocalOnly.Value = true
	v.AutoScroll.Value = true
	v.Grid = components.NewDataGrid(oracleColumns(), nil)
	v.Instance.Highlight = true
	v.detailCopy = components.NewButton("复制", icons.IconExport, components.ButtonTonal)
	v.Grid.OnRowClick = func(index int) {
		if index >= 0 && index < len(v.rowToEvent) {
			v.selected = v.rowToEvent[index]
		}
	}
	v.Start.OnClick = func() {
		if v.engine != nil {
			v.stopCapture()
		} else {
			v.startCapture()
		}
	}
	v.Pause.OnClick = func() {
		v.paused = !v.paused
		if v.paused {
			v.Pause.Label = "继续"
			v.status = "已暂停 | 后台仍采集"
		} else {
			v.Pause.Label = "暂停"
			v.status = "跟踪中"
		}
	}
	v.Clear.OnClick = func() {
		v.Events = v.Events[:0]
		v.pending = v.pending[:0]
		v.selected = -1
		v.seq = 0
		v.previous = make(map[SessionKey]SessionRow)
		v.Grid.ScrollTo(0)
		v.status = "已清空"
	}
	v.Refresh.OnClick = func() { v.refreshOnce() }
	v.Trace10046.OnClick = func() { v.toggleTrace() }
	v.Kill.OnClick = func() { v.killSelected() }
	v.Export.OnClick = func() { v.exportOpen = !v.exportOpen }
	v.detailCopy.OnClickContext = func(gtx gio.Context) {
		if ev := v.selectedEvent(); ev != nil {
			gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(v.detailText(*ev)))})
			v.status = "已复制当前详情"
		}
	}
	return v
}

func oracleColumns() []components.Column {
	return []components.Column{{Title: "时间", Width: unit.Dp(78)}, {Title: "事件", Width: unit.Dp(118)}, {Title: "状态", Width: unit.Dp(80)}, {Title: "耗时(ms)", Width: unit.Dp(84)}, {Title: "SID,SERIAL#", Width: unit.Dp(104)}, {Title: "SQL_ID", Width: unit.Dp(100)}, {Title: "用户名", Width: unit.Dp(100)}, {Title: "等待事件", Width: unit.Dp(190)}, {Title: "程序", Width: unit.Dp(150)}, {Title: "SQL 摘要", Flex: 1}}
}

func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

func (v *View) syncProfiles() {
	profiles := config.ProfilesByType(config.ProfileOracle)
	names := config.ProfileNames(profiles)
	current := v.Instance.Current()
	v.Instance.Options = names
	if len(names) == 0 {
		v.Instance.Selected = -1
		return
	}
	for i, name := range names {
		if name == current {
			v.Instance.Selected = i
			return
		}
	}
	if v.Instance.Selected < 0 || v.Instance.Selected >= len(names) {
		v.Instance.Selected = 0
	}
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.syncProfiles()
	v.drainRows()
	for {
		select {
		case status := <-v.statusCh:
			v.status = status
		default:
			goto statusDrained
		}
	}
statusDrained:
	for i := range v.detailTabs {
		if v.detailTabs[i].Clicked(gtx) {
			v.detailTab = i
			if i == 4 {
				v.loadPlan()
			}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(7)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutMain(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutStatus(gtx, th) }),
	)
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	main := gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					v.Instance.Width = unit.Dp(245)
					return v.Instance.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout), gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Start.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout), gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Pause.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout), gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Refresh.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout), gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Trace10046.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout), gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Kill.Layout(gtx, th) }),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Search.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					cb := material.CheckBox(th.Theme, &v.LocalOnly, "本机")
					cb.Color, cb.TextSize = theme.ColorOnSurfaceVariant, unit.Sp(10.5)
					return cb.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(3)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					cb := material.CheckBox(th.Theme, &v.AutoScroll, "滚屏")
					cb.Color, cb.TextSize = theme.ColorOnSurfaceVariant, unit.Sp(10.5)
					return cb.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Export.Layout(gtx, th) }),
			)
		}),
	)
	if !v.exportOpen {
		return main
	}
	return gio.Stack{}.Layout(gtx, gio.Stacked(func(gtx gio.Context) gio.Dimensions { return main }), gio.Stacked(func(gtx gio.Context) gio.Dimensions { return v.layoutExportMenu(gtx, th) }))
}

func (v *View) layoutExportMenu(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	labels, exts := [3]string{"JSON", "CSV", "TRC"}, [3]string{"json", "csv", "trc"}
	p := gtx
	p.Constraints.Min.X, p.Constraints.Max.X = gtx.Dp(110), gtx.Dp(110)
	m := op.Record(gtx.Ops)
	components.Card(p, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		children := make([]gio.FlexChild, 0, 3)
		for i := range labels {
			idx := i
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				if v.exportClicks[idx].Clicked(gtx) {
					v.exportOpen = false
					v.export(exts[idx])
				}
				return v.exportClicks[idx].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(7), Bottom: unit.Dp(7)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, labels[idx])
						lbl.Color = theme.ColorOnSurface
						lbl.TextSize = unit.Sp(11)
						return lbl.Layout(gtx)
					})
				})
			}))
		}
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
	})
	call := m.Stop()
	defer op.Offset(image.Pt(gtx.Constraints.Max.X-gtx.Dp(110), gtx.Dp(34))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return gio.Dimensions{}
}

func (v *View) layoutMain(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Flexed(0.58, func(gtx gio.Context) gio.Dimensions {
			return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions { return v.Grid.Layout(gtx, th) })
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Flexed(0.42, func(gtx gio.Context) gio.Dimensions { return v.layoutDetail(gtx, th) }),
	)
}

func (v *View) layoutDetail(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutDetailTabs(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutDetailBody(gtx, th) }),
		)
	})
}

func (v *View) layoutDetailTabs(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	labels := [5]string{"完整 SQL", "执行指标", "等待与阻塞", "会话上下文", "执行计划"}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			children := make([]gio.FlexChild, 0, len(labels))
			for i, label := range labels {
				idx := i
				children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.detailTabChild(gtx, th, idx, label) }))
			}
			return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, children...)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.detailCopy.Layout(gtx, th) }),
	)
}

func (v *View) detailTabChild(gtx gio.Context, th *theme.Theme, idx int, label string) gio.Dimensions {
	return v.detailTabs[idx].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		bg, fg := theme.ColorSurfaceContainerHighest, theme.ColorOnSurface
		if v.detailTab == idx {
			bg, fg = theme.ColorPrimary, theme.ColorOnPrimary
		}
		return components.RoundedBackground(gtx, bg, gtx.Dp(6), func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(9), Right: unit.Dp(9), Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				lbl := material.Body1(th.Theme, label)
				lbl.Color, lbl.TextSize = fg, unit.Sp(10.5)
				return lbl.Layout(gtx)
			})
		})
	})
}

func (v *View) layoutDetailBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	ev := v.selectedEvent()
	if ev == nil {
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "选择一条会话事件查看详情")
			lbl.Color = theme.ColorOutline
			return lbl.Layout(gtx)
		})
	}
	text := v.detailText(*ev)
	if v.detailTab == 4 {
		text = v.planText
	}
	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		lbl := material.Body1(th.Theme, text)
		lbl.Color, lbl.TextSize, lbl.MaxLines = theme.ColorOnSurfaceVariant, unit.Sp(11.5), 12
		lbl.Font.Typeface = "monospace"
		return lbl.Layout(gtx)
	})
}

func (v *View) detailText(ev TraceEvent) string {
	switch v.detailTab {
	case 1:
		return fmt.Sprintf("SQL_ID: %s\nChild: %d\n耗时: %.1f ms\nCPU: %.1f ms\n逻辑读: %d\n物理读: %d\n处理行数: %d\nPlan Hash: %d", ev.SQLID, ev.ChildNumber, ev.DurationMS, ev.CPUMS, ev.Reads, ev.DiskReads, ev.Rows, ev.PlanHash)
	case 2:
		return fmt.Sprintf("状态: %s\n等待事件: %s\n等待类别: %s\n阻塞 SID: %d\n实例: %d", ev.Status, ev.WaitEvent, ev.WaitClass, ev.BlockingSID, ev.InstID)
	case 3:
		return fmt.Sprintf("SID: %d\nSERIAL#: %d\n实例: %d\n用户名: %s\n机器: %s\n程序: %s\n模块: %s\n动作: %s\n服务: %s", ev.SID, ev.Serial, ev.InstID, ev.Username, ev.Machine, ev.Program, ev.Module, ev.Action, ev.Service)
	default:
		return ev.SQLText
	}
}

func (v *View) selectedEvent() *TraceEvent {
	if v.selected < 0 || v.selected >= len(v.Events) {
		return nil
	}
	return &v.Events[v.selected]
}

func (v *View) filter() FilterState {
	host, _ := os.Hostname()
	return FilterState{Search: v.Search.Editor.Text(), LocalOnly: v.LocalOnly.Value, LocalMachine: host, LocalMachines: localMachineAliases(host)}
}

func (v *View) refreshRows() {
	f := v.filter()
	v.rowToEvent = v.rowToEvent[:0]
	rows := make([]components.Row, 0, len(v.Events))
	for i, ev := range v.Events {
		if !f.Match(ev) {
			continue
		}
		status, kind := eventStatus(ev)
		badge := components.BadgeInfo
		if kind == "success" {
			badge = components.BadgeSuccess
		}
		if kind == "warning" {
			badge = components.BadgeWarning
		}
		if kind == "error" {
			badge = components.BadgeError
		}
		cells := []string{ev.Timestamp.Format("15:04:05"), ev.EventClass, status, fmt.Sprintf("%.1f", ev.DurationMS), fmt.Sprintf("%d,%d", ev.SID, ev.Serial), ev.SQLID, ev.Username, ev.WaitEvent, ev.Program, strings.ReplaceAll(ev.SQLText, "\n", " ")}
		rows = append(rows, components.Row{Cells: cells, BadgeKind: []components.BadgeKind{0, 0, badge}, Selected: i == v.selected})
		v.rowToEvent = append(v.rowToEvent, i)
	}
	v.Grid.Rows = rows
	if len(rows) != v.lastVisibleRows || len(v.Events) != v.lastEventRows {
		diagnostics.Oraclef("ui.rows_refresh events=%d visible=%d local_only=%t", len(v.Events), len(rows), v.LocalOnly.Value)
		v.lastVisibleRows, v.lastEventRows = len(rows), len(v.Events)
	}
}

func (v *View) drainRows() {
	for {
		select {
		case rows := <-v.rowsCh:
			v.acceptSnapshot(rows)
		default:
			v.refreshRows()
			return
		}
	}
}

func (v *View) acceptSnapshot(rows []SessionRow) {
	current := make(map[SessionKey]SessionRow, len(rows))
	for _, row := range rows {
		current[row.Key()] = row
	}
	events := DiffSnapshots(v.previous, current, time.Now())
	v.previous = current
	if len(events) == 0 {
		v.refreshRows()
		return
	}
	for _, ev := range events {
		v.seq++
		ev.Seq = v.seq
		v.pending = append(v.pending, ev)
	}
	if len(v.pending) > maxEvents {
		v.pending = append([]TraceEvent(nil), v.pending[len(v.pending)-maxEvents:]...)
	}
	if v.paused {
		return
	}
	v.Events = append(v.Events, v.pending...)
	v.pending = v.pending[:0]
	if len(v.Events) > maxEvents {
		v.Events = append([]TraceEvent(nil), v.Events[len(v.Events)-maxEvents:]...)
	}
	if v.AutoScroll.Value && v.autoInitialized {
		v.Grid.ScrollToEnd()
	}
	v.autoInitialized = true
	v.refreshRows()
}

func (v *View) startCapture() {
	profiles := config.ProfilesByType(config.ProfileOracle)
	name := v.Instance.Current()
	var p config.ConnectionProfile
	for _, item := range profiles {
		if item.Name == name {
			p = item
			break
		}
	}
	if p.Host == "" {
		v.status = "未找到 Oracle 连接配置，请先在设置中心添加连接"
		return
	}
	service := p.OracleService()
	diagnostics.Oraclef("ui.start.begin profile=%q host=%q port=%d service=%q", p.Name, p.Host, p.Port, service)
	v.ctx, v.cancel = context.WithCancel(context.Background())
	v.engine = NewEngine(EngineConfig{Host: p.Host, Port: p.Port, Service: service, SID: p.OracleSID(), Program: config.InternalOracleProgramName, User: p.User, Password: p.Password})
	if err := v.engine.Open(v.ctx); err != nil {
		diagnostics.Oraclef("ui.start.open_error profile=%q error=%q", p.Name, err.Error())
		v.engine = nil
		v.cancel()
		v.cancel = nil
		v.status = "连接失败: " + err.Error()
		return
	}
	v.engine.SetHandlers(func([]SessionRow) { v.invalidateFrame() }, func(err error) {
		v.pushStatus("轮询失败: " + err.Error())
		v.invalidateFrame()
	})
	// Always collect the complete stream. The 本机 checkbox is a client-side
	// view filter, so toggling it takes effect immediately without restarting
	// the poller or discarding rows because Oracle MACHINE uses another format.
	v.engine.StartPolling(v.ctx, v.rowsCh, false)
	v.Start.Label, v.Start.Icon = "停止", icons.IconStop
	v.status = "跟踪中 | GV$SESSION / GV$SQL"
	diagnostics.Oraclef("ui.start.done profile=%q", p.Name)
	v.invalidateFrame()
}

func (v *View) stopCapture() {
	diagnostics.Oraclef("ui.stop.begin engine_present=%t cancel_present=%t", v.engine != nil, v.cancel != nil)
	if v.cancel != nil {
		v.cancel()
		diagnostics.Oraclef("ui.stop.context_cancelled")
	}
	if v.engine != nil {
		if err := v.engine.Close(); err != nil {
			diagnostics.Oraclef("ui.stop.close_error error=%q", err.Error())
		}
	}
	v.engine, v.cancel = nil, nil
	v.Start.Label, v.Start.Icon = "开始跟踪", icons.IconPlay
	v.status = "已停止"
	diagnostics.Oraclef("ui.stop.done")
}
func (v *View) refreshOnce() {
	if v.engine == nil {
		v.status = "请先开始跟踪"
		return
	}
	engine := v.engine
	ctx := v.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		rows, err := engine.PollSessions(ctx, false)
		if err != nil {
			v.pushStatus("刷新失败: " + err.Error())
			diagnostics.Oraclef("ui.refresh.error error=%q", err.Error())
			v.invalidateFrame()
			return
		}
		select {
		case v.rowsCh <- rows:
		default:
		}
		v.invalidateFrame()
	}()
}

func (v *View) pushStatus(status string) {
	select {
	case v.statusCh <- status:
	default:
	}
}

func (v *View) toggleTrace() {
	ev := v.selectedEvent()
	if ev == nil || v.engine == nil {
		v.status = "请先选择会话并开始跟踪"
		return
	}
	enable := !ev.Trace
	if err := v.engine.SetSessionTrace(context.Background(), ev.InstID, ev.SID, ev.Serial, enable, true, false); err != nil {
		v.status = "Trace 操作失败: " + err.Error()
		return
	}
	v.traceEnabled = enable
	if enable {
		v.Trace10046.Label = "停止 Trace"
		v.status = "已开启会话 Trace"
	} else {
		v.Trace10046.Label = "开启 Trace"
		v.status = "已停止会话 Trace"
	}
}

func (v *View) loadPlan() {
	ev := v.selectedEvent()
	if ev == nil || ev.SQLID == "" || v.engine == nil || v.planLoading || v.planSQLID == ev.SQLID {
		return
	}
	v.planLoading = true
	v.planSQLID = ev.SQLID
	v.planText = "正在加载执行计划..."
	go func(sqlID string, child int) {
		text, err := v.engine.DisplayCursor(context.Background(), sqlID, child)
		if err != nil {
			v.planText = "执行计划加载失败: " + err.Error()
		} else if strings.TrimSpace(text) == "" {
			v.planText = "未找到当前 SQL 的执行计划"
		} else {
			v.planText = text
		}
		v.planLoading = false
		v.invalidateFrame()
	}(ev.SQLID, ev.ChildNumber)
}
func (v *View) killSelected() {
	ev := v.selectedEvent()
	if ev == nil || v.engine == nil {
		v.status = "请先选择会话并开始跟踪"
		return
	}
	if err := v.engine.KillSession(context.Background(), ev.InstID, ev.SID, ev.Serial, true); err != nil {
		v.status = "Kill 失败: " + err.Error()
		return
	}
	v.status = fmt.Sprintf("已请求 Kill SID %d", ev.SID)
}

func (v *View) export(ext string) {
	dir, err := config.EnsureAppDataDir()
	if err != nil {
		v.status = "导出失败: " + err.Error()
		return
	}
	path := filepath.Join(dir, "oracle-trace-"+time.Now().Format("20060102-150405")+"."+ext)
	f, err := os.Create(path)
	if err != nil {
		v.status = "导出失败: " + err.Error()
		return
	}
	defer f.Close()
	var exportErr error
	switch ext {
	case "json":
		exportErr = ExportJSON(f, v.Events)
	case "csv":
		exportErr = ExportCSV(f, v.Events)
	default:
		exportErr = ExportTRC(f, v.Events)
	}
	if exportErr != nil {
		v.status = "导出失败: " + exportErr.Error()
		return
	}
	v.status = "已导出: " + path
}

func (v *View) layoutStatus(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = gtx.Dp(24), gtx.Dp(24)
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, v.status)
			lbl.Color, lbl.TextSize, lbl.MaxLines = theme.ColorOnSurfaceVariant, unit.Sp(10), 1
			return lbl.Layout(gtx)
		})
	})
}
func (v *View) invalidateFrame() {
	if v.invalidate != nil {
		v.invalidate()
	}
}
