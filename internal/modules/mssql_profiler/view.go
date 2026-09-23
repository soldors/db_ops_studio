package mssql_profiler

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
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

const maxVisibleEvents = 10000

// View is the SQL Server XEvents workbench. The event slice is intentionally
// bounded; the engine can continue collecting while the UI is paused.
type View struct {
	Instance *components.SelectBox
	TargetDB *components.SelectBox
	Start    *components.Button
	Pause    *components.Button
	Clear    *components.Button
	Advanced *components.Button
	Export   *components.Button

	HostInput           *components.TextField
	Search              *components.TextField
	AdvancedApp         *components.TextField
	AdvancedHost        *components.TextField
	AdvancedDB          *components.TextField
	AdvancedApply       *components.Button
	AdvancedCancel      *components.Button
	advancedOpen        bool
	exportOpen          bool
	advancedDismiss     int
	exportDismiss       int
	advancedApplication string
	advancedHostname    string
	advancedDatabase    string
	exportClicks        [3]widget.Clickable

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

	mu             sync.Mutex
	pending        []TraceEvent
	engine         *Engine
	invalidate     func()
	paused         bool
	selected       int
	selectedSeq    int64
	rowToEvent     []int
	detailTab      int
	detailClick    [4]widget.Clickable
	detailCopy     *components.Button
	status         string
	seq            int64
	profileName    string
	filterKey      string
	logFilterKey   string
	logEventRows   int
	logVisibleRows int
	logSelectedSeq int64
	logGridKey     string
	rowsDirty      bool

	// chipOrder 是筛选行 chip 的稳定顺序表，宽度指纹与闭包列表共用它。定长数组
	// 让「新增 chip 忘了改 filterChipCount」在编译期就报错，而不是运行时折错行。
	chipOrder [filterChipCount]*components.Chip
	wrapKey   filterWrapKey
	wrapPlan  filterPlan
	wrapFresh bool
	// wrapMeasures 记录实际重新量宽度的次数，回归闸门用它确认同输入不重量。
	wrapMeasures int
}

// StatusText 底部状态栏实时状态（捕获/暂停/停止与绑定资产）。
func (v *View) StatusText() string {
	if strings.TrimSpace(v.status) != "" {
		return "SQL跟踪 | " + v.status
	}
	if v.profileName != "" {
		return "SQL跟踪 | 就绪 | 绑定资产: " + v.profileName
	}
	return "SQL跟踪 | 就绪 | XEvents 会话未启动"
}

// MemoryReport 供 Shell 的运行期内存取证采样调用，只在 UI 线程跑。
// 可能同时存在三份持有：环形队列槽位、UI 事件表、网格单元格。后两者大体共用字符串
// （`eventText` 在没有 message 时直接返回 `ev.Statement`），所以两列接近相等说明只有
// 一份内容、两份切片头；差出去的那部分才是网格自己另外格式化出来的文本。
func (v *View) MemoryReport() string {
	v.mu.Lock()
	events, pending := len(v.Events), len(v.pending)
	var eventBytes int64
	for i := range v.Events {
		eventBytes += v.Events[i].textBytes()
	}
	engine := v.engine
	v.mu.Unlock()
	var gridBytes int64
	if v.Grid != nil {
		gridBytes = v.Grid.TextBytes()
	}
	dedup, dedupBytes, ringLen, ringBytes, emitted := 0, int64(0), 0, int64(0), int64(0)
	if engine != nil {
		dedup, dedupBytes = engine.MemStat()
		ringLen, ringBytes = engine.Ring.Len(), engine.Ring.RetainedBytes()
		emitted = engine.sequence.Load()
	}
	return fmt.Sprintf("事件%d 待发%d 事件文本%s 网格文本%s 去重键%d 去重文本%s 环形%d/%d 环形驻留%s 已发出%d",
		events, pending, diagnostics.HumanBytes(eventBytes), diagnostics.HumanBytes(gridBytes),
		dedup, diagnostics.HumanBytes(dedupBytes),
		ringLen, RingCapacity, diagnostics.HumanBytes(ringBytes), emitted)
}

// NewView creates the tracker view with a small local sample so the layout is
// useful before a SQL Server profile is selected.
func NewView() *View {
	host, _ := os.Hostname()
	v := &View{
		Instance:       components.NewSelectBox(nil, icons.IconDatabase),
		TargetDB:       components.NewSelectBox([]string{"全库事件"}, ""),
		Start:          components.NewButton("捕获", icons.IconPlay, components.ButtonFilled),
		Pause:          components.NewButton("暂停", icons.IconPause, components.ButtonTonal),
		Clear:          components.NewButton("清空", icons.IconTrash, components.ButtonTonal),
		Advanced:       components.NewButton("高级筛选", icons.IconSearch, components.ButtonTonal),
		Export:         components.NewButton("导出", icons.IconExport, components.ButtonTonal),
		HostInput:      &components.TextField{Placeholder: "全部主机", PrefixIcon: icons.IconServer, SuffixIcon: icons.IconRefresh, Width: unit.Dp(150)},
		Search:         &components.TextField{Placeholder: "模糊搜索...", PrefixIcon: icons.IconSearch, Width: unit.Dp(170)},
		AdvancedApp:    &components.TextField{Placeholder: "程序名", PrefixIcon: icons.IconFile, Width: unit.Dp(230)},
		AdvancedHost:   &components.TextField{Placeholder: "IP / 主机名", PrefixIcon: icons.IconServer, Width: unit.Dp(230)},
		AdvancedDB:     &components.TextField{Placeholder: "数据库名", PrefixIcon: icons.IconDatabase, Width: unit.Dp(230)},
		AdvancedApply:  components.NewButton("应用", icons.IconCheck, components.ButtonFilled),
		AdvancedCancel: components.NewButton("取消", icons.IconX, components.ButtonTonal),
		selected:       -1,
		status:         "就绪 | XEvents 会话未启动",
		rowsDirty:      true,
	}
	v.HostInput.Editor.SetText(host)
	// Stream tracking starts with automatic follow enabled. Rows are always
	// kept in chronological order (oldest at the top, newest at the bottom).
	v.AutoScroll.Value = true
	v.Instance.Highlight = true
	v.Instance.OnChange = func(index int) {
		if index >= 0 && index < len(v.Instance.Options) {
			v.profileName = v.Instance.Options[index]
		}
	}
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
	v.chipOrder = [filterChipCount]*components.Chip{
		v.OnlyErrors, v.Deadlocks, v.Hardcoded, v.Slow, v.HighReads,
		v.CursorLoop, v.Writes, v.RPC, v.Transaction, v.DDL,
	}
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
		v.selectedSeq = 0
		v.mu.Unlock()
		// A new capture after clearing starts from the first row again.
		v.Grid.ScrollTo(0)
		v.status = "已清空"
		v.rowsDirty = true
	}
	v.HostInput.OnSuffixClick = func() {
		h, _ := os.Hostname()
		v.HostInput.Editor.SetText(h)
	}
	v.Advanced.OnClick = func() { v.advancedOpen = !v.advancedOpen; v.exportOpen = false }
	v.AdvancedApply.OnClick = func() {
		v.advancedApplication = strings.TrimSpace(v.AdvancedApp.Editor.Text())
		v.advancedHostname = strings.TrimSpace(v.AdvancedHost.Editor.Text())
		v.advancedDatabase = strings.TrimSpace(v.AdvancedDB.Editor.Text())
		v.advancedOpen = false
		// Filter changes always restart the result view from the first row.
		// New events are handled separately by drainPending and never reverse
		// the chronological order of the stream.
		v.Grid.ScrollTo(0)
	}
	v.AdvancedCancel.OnClick = func() { v.advancedOpen = false }
	v.Export.OnClick = func() { v.exportOpen = !v.exportOpen; v.advancedOpen = false }

	v.Grid = components.NewDataGrid(traceColumns(), nil)
	v.detailCopy = components.NewButton("复制", icons.IconExport, components.ButtonTonal)
	v.detailCopy.OnClickContext = func(gtx gio.Context) {
		if ev := v.selectedEvent(); ev != nil {
			gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(v.detailText(*ev)))})
			v.status = "已复制当前详情"
			diagnostics.MSSQLf("detail.copy seq=%d selected_index=%d tab=%d visible_rows=%d event_rows=%d", ev.Seq, v.selected, v.detailTab, len(v.Grid.Rows), len(v.Events))
		} else {
			diagnostics.MSSQLf("detail.copy ignored selected_seq=%d selected_index=%d visible_rows=%d event_rows=%d", v.selectedSeq, v.selected, len(v.Grid.Rows), len(v.Events))
		}
	}
	v.Grid.OnRowClick = func(index int) {
		if index >= 0 && index < len(v.rowToEvent) {
			eventIndex := v.rowToEvent[index]
			v.selected = eventIndex
			if eventIndex >= 0 && eventIndex < len(v.Events) {
				v.selectedSeq = v.Events[eventIndex].Seq
			} else {
				v.selectedSeq = 0
			}
			v.rowsDirty = true
		}
	}
	return v
}

func newToggleChip(label, icon string, fn func()) *components.Chip {
	c := components.NewChip(label, icon)
	c.OnClick = fn
	return c
}

// ReadsHeat 是「逻辑读」列的热力条量程。告警档不新发明数字：它就是筛选芯片
// 「高逻辑读 (>5k)」用的那个阈值（见 filter.go 的 withDefaults），预设与它放在同一个包、
// 由 heat_test.go 钉成同一个数，才不会长成两串各自漂移的字面量。
// 满格取 Warn 的 2 倍，让告警那一档恰好落在热力条半格——与耗时档 800/1500≈53% 同一视觉语义；
// 量程以上的大扫描就是要柱子顶满，它在排障时是刺眼的那一条。单位串留空：表头已写着「逻辑读」。
var ReadsHeat = components.Heat{Max: 10000, Warn: 5000}

// traceColumns 全部可排序：跟踪表是排障现场，「按耗时降序找最慢的那几条」
// 与「按逻辑读定位大扫描」是最高频的动作，比保持采集顺序更有用。
// 除「#」以外的列同时可筛选（右键表头）：跟踪表自带的高级筛选是「一次配好、整场跟踪生效」，
// 列筛选补的是「扫到一条可疑的，立刻只看它这一类」。
func traceColumns() []components.Column {
	return []components.Column{
		{Title: "#", Width: unit.Dp(40), Sortable: true},
		{Title: "时间", Width: unit.Dp(96), Mono: true, Sortable: true, Filterable: true},
		{Title: "事件类型", Width: unit.Dp(128), Sortable: true, Filterable: true},
		{Title: "状态", Width: unit.Dp(80), Sortable: true, Filterable: true},
		{Title: "耗时(ms)", Width: unit.Dp(144), Heat: &components.DurationHeat, Sortable: true, Filterable: true},
		// 原来的 112dp 放不下：热力条本体 112dp（theme.HeatBarWidth），单元格左右各让出
		// Pad8，可用宽度只剩 96dp，条会被裁剪切掉。装下它只需 128dp，这里取 144dp
		// 与「耗时(ms)」列同宽——两列都是热力条列，宽度不一致会让表头看着像随手定的。
		{Title: "逻辑读", Width: unit.Dp(144), Mono: true, Heat: &ReadsHeat, Sortable: true, Filterable: true},
		{Title: "SPID", Width: unit.Dp(64), Mono: true, Sortable: true, Filterable: true},
		{Title: "数据库", Width: unit.Dp(112), Sortable: true, Filterable: true},
		{Title: "应用名", Width: unit.Dp(120), Sortable: true, Filterable: true},
		{Title: "SQL 语句 / 错误信息概要", Flex: 1, Sortable: true, Filterable: true},
	}
}

func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

func (v *View) Shutdown(ctx context.Context) error {
	v.stopCaptureContext(ctx)
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

func (v *View) filter() FilterState {
	host := strings.TrimSpace(v.advancedHostname)
	if host == "" {
		host = strings.TrimSpace(v.HostInput.Editor.Text())
	}
	return FilterState{
		Hostname: host, Application: v.advancedApplication, Search: v.Search.Editor.Text(),
		Database: v.TargetDB.Current(), DatabaseFilter: v.advancedDatabase, OnlyErrors: v.OnlyErrors.Selected, Deadlocks: v.Deadlocks.Selected,
		HardcodedSQL: v.Hardcoded.Selected, SlowQueries: v.Slow.Selected, HighReads: v.HighReads.Selected,
		CursorLoop: v.CursorLoop.Selected, WriteOperation: v.Writes.Selected, RPC: v.RPC.Selected,
		Transaction: v.Transaction.Selected, DDL: v.DDL.Selected,
	}
}

func (v *View) syncProfiles() {
	profiles := config.ProfilesByType(config.ProfileMSSQL)
	names := config.ProfileNames(profiles)
	current := v.profileName
	if current == "" {
		current = v.Instance.Current()
	}
	v.Instance.Options = names
	if len(names) == 0 {
		v.Instance.Selected = -1
		v.profileName = ""
		return
	}
	if current != "" {
		for i, name := range names {
			if name == current {
				v.Instance.Selected = i
				v.profileName = name
				return
			}
		}
	}
	if v.Instance.Selected < 0 || v.Instance.Selected >= len(names) {
		v.Instance.Selected = 0
	}
	v.profileName = names[v.Instance.Selected]
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.syncProfiles()
	v.drainPending()
	if v.rowsDirty || v.filterKey != fmt.Sprintf("%+v", v.filter()) || v.logSelectedSeq != v.selectedSeq {
		v.refreshRows()
	}
	dims := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFilters(gtx, th) }),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			// 原型 view-sql 的表格直接落在窗口最底色上，只靠 divide-y 分隔，
			// 不再套一层卡片，避免表头与行底色被卡片表面盖掉。
			return v.Grid.Layout(gtx, th)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutDetail(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutResultStatus(gtx, th) }),
	)
	position := v.Grid.ListPosition()
	gridKey := fmt.Sprintf("rows=%d before_end=%t first=%d offset=%d count=%d length=%d", len(v.Grid.Rows), position.BeforeEnd, position.First, position.Offset, position.Count, position.Length)
	if gridKey != v.logGridKey {
		diagnostics.MSSQLf("ui.grid_position %s", gridKey)
		v.logGridKey = gridKey
	}
	return dims
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Band(gtx, theme.ToolbarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return v.layoutToolbarContent(gtx, th)
	})
}

func (v *View) layoutToolbarContent(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	main := gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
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
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Advanced.Layout(gtx, th) }), gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Search.Layout(gtx, th) }), gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Export.Layout(gtx, th) }),
			)
		}),
	)
	if v.advancedOpen || v.exportOpen {
		return gio.Stack{}.Layout(gtx,
			gio.Stacked(func(gtx gio.Context) gio.Dimensions { return main }),
			gio.Stacked(func(gtx gio.Context) gio.Dimensions {
				if v.advancedOpen {
					return v.layoutAdvancedOverlay(gtx, th)
				}
				return v.layoutExportOverlay(gtx, th)
			}),
		)
	}
	return main
}

// layoutAdvancedOverlay renders the advanced filter panel without changing
// the toolbar's measured height. Pointer events are passed through so a click
// on another control can both dismiss the panel and activate that control.
func (v *View) layoutAdvancedOverlay(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &v.advancedDismiss)
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &v.advancedDismiss, Kinds: pointer.Press})
		if !ok {
			break
		}
		if _, ok := e.(pointer.Event); ok {
			v.advancedOpen = false
		}
	}
	width := gtx.Dp(250)
	if width > gtx.Constraints.Max.X {
		width = gtx.Constraints.Max.X
	}
	popup := gtx
	popup.Constraints.Min.X, popup.Constraints.Max.X = width, width
	macro := op.Record(gtx.Ops)
	components.Card(popup, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.AdvancedApp.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Height: unit.Dp(7)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.AdvancedHost.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Height: unit.Dp(7)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.AdvancedDB.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.AdvancedCancel.Layout(gtx, th) }),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.AdvancedApply.Layout(gtx, th) }),
					)
				}),
			)
		})
	})
	call := macro.Stop()
	var deferred op.CallOp
	func() {
		m := op.Record(gtx.Ops)
		x := gtx.Constraints.Max.X - width
		if x < 0 {
			x = 0
		}
		trans := op.Offset(image.Pt(x, gtx.Dp(34))).Push(gtx.Ops)
		call.Add(gtx.Ops)
		trans.Pop()
		deferred = m.Stop()
	}()
	op.Defer(gtx.Ops, deferred)
	return gio.Dimensions{}
}

func (v *View) layoutExportOverlay(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &v.exportDismiss)
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &v.exportDismiss, Kinds: pointer.Press})
		if !ok {
			break
		}
		if _, ok := e.(pointer.Event); ok {
			v.exportOpen = false
		}
	}
	labels := [3]string{"JSON", "CSV", "TRC"}
	exts := [3]string{"json", "csv", "trc"}
	width := gtx.Dp(115)
	popup := gtx
	popup.Constraints.Min.X, popup.Constraints.Max.X = width, width
	macro := op.Record(gtx.Ops)
	components.Card(popup, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				children := make([]gio.FlexChild, 0, len(labels))
				for i := range labels {
					idx := i
					children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if v.exportClicks[idx].Clicked(gtx) {
							v.exportOpen = false
							v.export(exts[idx])
						}
						return v.exportClicks[idx].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							// 静止档比卡片低一档、悬停档用 HoverControl：整卡同色时鼠标划过没有反馈。
							bg, ink := components.OptionVisual(false, v.exportClicks[idx].Hovered())
							return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
								return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(7), Bottom: unit.Dp(7)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
									lbl := material.Body1(th.Theme, labels[idx])
									lbl.Color, lbl.TextSize = ink, unit.Sp(11.5)
									return lbl.Layout(gtx)
								})
							})
						})
					}))
				}
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
		)
	})
	call := macro.Stop()
	var deferred op.CallOp
	func() {
		m := op.Record(gtx.Ops)
		x := gtx.Constraints.Max.X - width
		if x < 0 {
			x = 0
		}
		trans := op.Offset(image.Pt(x, gtx.Dp(34))).Push(gtx.Ops)
		call.Add(gtx.Ops)
		trans.Pop()
		deferred = m.Stop()
	}()
	op.Defer(gtx.Ops, deferred)
	return gio.Dimensions{}
}

// 筛选项排布的缝与行高：chip 之间由 filterInset 提供，filterColGap 是留给行尾
// 复选框的最小呼吸缝，filterRowGap 是折行后的行距，一行的高度取最高控件 InputHeight。
const (
	filterInset  = theme.Pad4
	filterColGap = theme.Pad8
	filterRowGap = theme.Pad4
)

// filterChipCount 是筛选行左侧 chip 的个数，宽度指纹按它定长。
const filterChipCount = 10

// filterWrapKey 是排布方案的输入：只有它变了才重新量自然宽度。
// NaturalWidths 要为每个控件跑一遍无限约束下的文本排版，跟踪页流式刷新时每秒
// 三十帧，11 个控件量两遍纯属白烧 CPU。字号/密度走 PxPerSp、PxPerDp 进来，
// 主题指针进来是为了换肤后重建捕获了旧 th 的闭包。
type filterWrapKey struct {
	theme   *theme.Theme
	minX    int
	maxX    int
	pxPerDp float32
	pxPerSp float32
	labels  [filterChipCount]string
	marks   [filterChipCount]bool
	target  string
	auto    bool
}

// filterPlan 是筛选行的排布方案：每行放几个控件、色带多高，外加量到的自然宽度。
type filterPlan struct {
	rows   []int
	height unit.Dp
	kids   []gio.Widget
	check  gio.Widget
	widths []int
	avail  int
}

// planFilters 先按无限宽度量一遍筛选项和行尾复选框，再按当前可用宽度贪心分行。
//
// 目标库下拉写死 120dp，select_box.go 会把它落成 Constraints.Min.X，而 Min 约束在
// 空间不足时不收缩：单行硬排时 chip 总宽一旦超过 Flexed(1) 的额度，下拉就横过去
// 盖住行尾的「滚屏」。色带内容区是色带宽减左右 Pad12；gio.Flex 先排 Rigid 才轮到
// Flexed(1)，所以复选框的自然宽度也要量一次才知道左块真正的额度，filterColGap 是
// 额外预留的缝，保证一行放满时下拉也不会贴上复选框。
func (v *View) planFilters(gtx gio.Context, th *theme.Theme) filterPlan {
	key := v.filterWrapKey(gtx, th)
	if v.wrapFresh && v.wrapKey == key {
		return v.wrapPlan
	}
	v.wrapMeasures++
	kids := v.filterWidgets(th)
	check := func(gtx gio.Context) gio.Dimensions {
		cb := material.CheckBox(th.Theme, &v.AutoScroll, "滚屏")
		cb.Color, cb.TextSize = theme.ColorOnSurfaceVariant, theme.FontSmall
		return cb.Layout(gtx)
	}
	widths := components.NaturalWidths(gtx, kids)
	checkW := components.NaturalWidths(gtx, []gio.Widget{check})[0]
	avail := gtx.Constraints.Max.X - 2*gtx.Dp(theme.Pad12) - gtx.Dp(filterColGap) - checkW
	rows := components.PackRows(widths, avail)
	// 单行时保持原来的 34dp；每多一行按「一行控件高 + 行距」加高，色带才不会盖住第二行。
	height := theme.ButtonHeightMini + theme.Pad12
	if extra := len(rows) - 1; extra > 0 {
		height += (theme.InputHeight + filterRowGap) * unit.Dp(extra)
	}
	plan := filterPlan{rows: rows, height: height, kids: kids, check: check, widths: widths, avail: avail}
	v.wrapKey, v.wrapPlan, v.wrapFresh = key, plan, true
	return plan
}

// filterWrapKey 取出排布方案的全部输入。构造它只是十次字符串赋值加一次 Current()，
// 比量一遍 11 个控件的文本排版便宜几个数量级，所以每帧都算不可惜。
func (v *View) filterWrapKey(gtx gio.Context, th *theme.Theme) filterWrapKey {
	key := filterWrapKey{
		theme:   th,
		minX:    gtx.Constraints.Min.X,
		maxX:    gtx.Constraints.Max.X,
		pxPerDp: gtx.Metric.PxPerDp,
		pxPerSp: gtx.Metric.PxPerSp,
		target:  v.TargetDB.Current(),
		auto:    v.AutoScroll.Value,
	}
	for i, chip := range v.chipOrder {
		key.labels[i], key.marks[i] = chip.Label, chip.Selected
	}
	return key
}

func (v *View) layoutFilters(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	plan := v.planFilters(gtx, th)
	return components.Band(gtx, plan.height, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return layoutFilterRows(gtx, plan.kids, plan.rows)
			}),
			gio.Rigid(plan.check),
		)
	})
}

// filterWidgets 给出筛选行的全部左侧控件（筛选项 + 目标库下拉），顺序即排布顺序。
// 同一个闭包会被走两遍：先以禁用事件源量自然宽度，再在真实布局里排版一次。
func (v *View) filterWidgets(th *theme.Theme) []gio.Widget {
	kids := make([]gio.Widget, 0, len(v.chipOrder)+1)
	for _, chip := range v.chipOrder {
		chip := chip
		kids = append(kids, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Right: filterInset}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return chip.Layout(gtx, th)
			})
		})
	}
	kids = append(kids, func(gtx gio.Context) gio.Dimensions {
		v.TargetDB.Width = unit.Dp(120)
		return v.TargetDB.Layout(gtx, th)
	})
	return kids
}

// layoutFilterRows 按 rows 给出的每行个数，把 kids 排成一到多行。
func layoutFilterRows(gtx gio.Context, kids []gio.Widget, rows []int) gio.Dimensions {
	children := make([]gio.FlexChild, 0, len(rows)*2-1)
	next := 0
	for i, n := range rows {
		if i > 0 {
			children = append(children, gio.Rigid(gio.Spacer{Height: filterRowGap}.Layout))
		}
		first, end := next, next+n
		if end > len(kids) {
			end = len(kids)
		}
		next = end
		row := make([]gio.FlexChild, 0, end-first)
		for _, w := range kids[first:end] {
			row = append(row, gio.Rigid(w))
		}
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, row...)
		}))
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
}

// layoutResultStatus mirrors the SQL query result footer: capture state is
// kept with the result stream instead of competing for space in the filter
// row above the grid.
func (v *View) layoutResultStatus(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(theme.StatusBarHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(theme.Pad12), Right: unit.Dp(theme.Pad12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, v.status)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = theme.FontCaption
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		})
	})
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, 0, dims.Size.X, 1))
	return dims
}

func (v *View) layoutDetail(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = gtx.Dp(150), gtx.Dp(150)
	dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutDetailTabs(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutDetailBody(gtx, th) }),
		)
	})
	// 原型检视器是贴在表格下方的分屏面板：border-t，而不是浮动卡片。
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, 0, dims.Size.X, 1))
	return dims
}

func (v *View) layoutDetailTabs(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Band(gtx, theme.PaneTabHeight, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, tabChild(v, 0, "完整 SQL", th), tabChild(v, 1, "错误诊断", th), tabChild(v, 2, "I/O 与执行指标", th), tabChild(v, 3, "上下文", th))
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.detailCopy.Layout(gtx, th)
			}),
		)
	})
}

func tabChild(v *View, index int, label string, th *theme.Theme) gio.FlexChild {
	return gio.Rigid(func(gtx gio.Context) gio.Dimensions {
		btn := &v.detailClick[index]
		// Process the click immediately before drawing the button. The
		// clickable is laid out exactly once below, avoiding a second event
		// read that could defer the visible tab change by one frame.
		if btn.Clicked(gtx) {
			v.detailTab = index
			gtx.Execute(op.InvalidateCmd{})
		}
		return btn.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			// 原型检视器页签：选中项实心蓝底白字，未选中项无底色、弱化文字。
			// 未选中项悬停时要浮出 HoverControl 底，否则鼠标经过整条页签带毫无反馈。
			bg, fg := color.NRGBA{}, theme.ColorOnSurfaceVariant
			switch {
			case v.detailTab == index:
				bg, fg = theme.ColorPrimarySolid, theme.ColorOnPrimary
			case btn.Hovered():
				bg, fg = theme.ColorHoverControl, theme.ColorOnSurface
			}
			return components.RoundedBackground(gtx, bg, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(theme.Pad10), Right: unit.Dp(theme.Pad10), Top: unit.Dp(theme.Pad4), Bottom: unit.Dp(theme.Pad4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, label)
					lbl.Color, lbl.TextSize = fg, theme.FontSmall
					lbl.MaxLines = 1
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
			lbl.TextSize = theme.FontSmall // material 的 Body1 是 16sp，比详情正文还大一档
			return lbl.Layout(gtx)
		})
	}
	// Gio's text shaper does not render tab/control runes as whitespace and
	// shows them as square replacement glyphs. Keep the original text for
	// clipboard export, but normalize only the visual copy for the detail pane.
	text := displayDetailText(v.detailText(*ev))
	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		lbl := material.Body1(th.Theme, text)
		lbl.Color, lbl.TextSize, lbl.MaxLines = theme.ColorOnSurfaceVariant, unit.Sp(11.5), 6
		lbl.Font.Typeface = theme.TypefaceWithCJKFallback("monospace")
		return lbl.Layout(gtx)
	})
}

// displayDetailText converts control whitespace into characters that Gio can
// render consistently. SQL captured from Extended Events commonly contains
// tabs for indentation; those tabs must remain intact in the copied payload.
func displayDetailText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		switch r {
		case '\n':
			b.WriteByte('\n')
		case '\t':
			b.WriteString("    ")
		default:
			if unicode.IsControl(r) {
				b.WriteByte(' ')
				continue
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (v *View) detailText(ev TraceEvent) string {
	switch v.detailTab {
	case 1:
		return fmt.Sprintf("[SQL Error Reported] Msg: %d | Severity: %d | State: %d\n%s\n排查建议: 检查当前数据库、Schema 前缀与对象名称。", ev.ErrorNo, ev.Severity, ev.State, ev.Message)
	case 2:
		return fmt.Sprintf("CPU: %d ms\n逻辑读: %d\n逻辑写: %d\n耗时: %.3f ms", ev.CPU, ev.Reads, ev.Writes, ev.DurationMS)
	case 3:
		return fmt.Sprintf("SPID: %d\n数据库: %s\n登录用户: %s\nHostname: %s\n应用程序: %s", ev.SPID, ev.Database, ev.Username, ev.Hostname, ev.App)
	default:
		return eventText(ev)
	}
}

func (v *View) selectedEvent() *TraceEvent {
	if v.selectedSeq != 0 {
		for i := range v.Events {
			if v.Events[i].Seq == v.selectedSeq {
				v.selected = i
				return &v.Events[i]
			}
		}
		return nil
	}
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
	hadEvents := len(v.Events) > 0
	for _, ev := range pending {
		// The engine sequence restarts when a capture session is recreated.
		// Keep the view sequence monotonic so the selected event identity stays
		// unique while the bounded event window is trimmed.
		if ev.Seq <= v.seq {
			v.seq++
			ev.Seq = v.seq
		} else {
			v.seq = ev.Seq
		}
		v.Events = append(v.Events, ev)
	}
	if len(v.Events) > maxVisibleEvents {
		v.Events = append([]TraceEvent(nil), v.Events[len(v.Events)-maxVisibleEvents:]...)
	}
	if len(pending) > 0 {
		v.rowsDirty = true
	}
	if len(pending) > 0 && hadEvents {
		if v.AutoScroll.Value {
			// Once the initial batch has been shown from the top, follow later
			// streaming batches at the bottom when auto-scroll is enabled.
			v.Grid.ScrollToEnd()
		}
	}
}

func (v *View) refreshRows() {
	filter := v.filter()
	key := fmt.Sprintf("%+v", filter)
	if v.filterKey != "" && v.filterKey != key {
		// Every filter change starts at the first result row. Streaming follow
		// is handled only when new events are drained below.
		v.Grid.ScrollTo(0)
	}
	v.filterKey = key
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
		selected := i == v.selected
		if v.selectedSeq != 0 {
			selected = ev.Seq == v.selectedSeq
		}
		rows = append(rows, components.Row{Cells: cells, BadgeKind: []components.BadgeKind{0, 0, 0, badge}, Selected: selected})
		v.rowToEvent = append(v.rowToEvent, i)
	}
	v.Grid.Rows = rows
	v.rowsDirty = false
	if v.logFilterKey != key || v.logEventRows != len(v.Events) || v.logVisibleRows != len(rows) || v.logSelectedSeq != v.selectedSeq {
		diagnostics.MSSQLf("ui.rows_refresh events=%d visible=%d filter=%q selected_seq=%d selected_index=%d", len(v.Events), len(rows), key, v.selectedSeq, v.selected)
		v.logFilterKey = key
		v.logEventRows = len(v.Events)
		v.logVisibleRows = len(rows)
		v.logSelectedSeq = v.selectedSeq
	}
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
	v.stopCaptureContext(context.Background())
}

func (v *View) stopCaptureContext(ctx context.Context) {
	if v.engine != nil {
		_ = v.engine.StopXEventSession(ctx)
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
