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
	"sync/atomic"
	"time"
	"unicode"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/exportio"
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

	Search              *components.TextField
	AdvancedApp         *components.TextField
	AdvancedHost        *components.TextField
	AdvancedDB          *components.TextField
	AdvancedApply       *components.Button
	AdvancedCancel      *components.Button
	advancedOpen        bool
	advancedDismiss     int
	advancedCardTag     int
	advancedApplication string
	advancedHostname    string
	advancedDatabase    string
	// advancedRightInset 是「高级筛选」那颗按钮到工具栏内容区右沿的固定内衬之和
	// （本按钮 + 两道缝 + 搜索框 + 导出键），面板靠它画在按钮正下方，见 advancedAnchor。
	// 留 0 表示这一帧还没量到——首帧就点开的概率极低（要先有指针事件才可能有点击），
	// 真遇上了面板贴右沿画，就是改之前的样子，不会画到窗口外。
	advancedRightInset int
	// advancedWidths 记下本帧那三颗控件的实测宽度，只喂给上面那个内衬。
	advancedWidths [3]int
	// advancedCardSize 是卡片这一帧实际铺出来的尺寸。面板那块命中区要在铺内容**之前**
	// 就报出矩形，尺寸只能由常量推；这个字段就是那笔推导的收据，
	// advanced_panel_test.go 拿它钉「推出来的高度 == 实测高度」。
	advancedCardSize image.Point
	// LocalOnly 是工具栏的「本机」勾选框，默认勾上：只看这台机器发出的事件。
	// 它取代了原来那一格预填主机名的文本框——那个框既能看清「现在过滤到哪台机器」，
	// 又能改，但改一次要清空重填，而 99% 的操作只有「只看本机 / 全部主机」两档。
	// 与 Oracle 跟踪页的同名控件（oracle_profiler/view.go 的 LocalOnly）同一形状。
	LocalOnly widget.Bool
	// localHostName 在 NewView 里取一次 os.Hostname()：filter() 每帧都跑，
	// 不该为它每帧走一次系统调用。
	localHostName string
	// exportMenu 与 Oracle 跟踪共用 components.ActionMenu：两处「导出」下拉以前
	// 各写一份，两份都坏过，成因见 action_menu.go。
	exportMenu components.ActionMenu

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

	// 导出那几格（§6.27）：写出在协程里，UI 线程只读原子量与排空回执。
	// exportRunning／exportCancel 只在 UI 线程动（与 v.Events 同一纪律）；
	// 两个计数是原子量，因为写它的是协程、读它的是排版那一帧。
	exportRunning bool
	exportCancel  context.CancelFunc
	exportWritten atomic.Int64
	exportTotal   atomic.Int64
	// exportResults 容量 1：这一页同一时刻最多一轮导出在飞（startExport 按 exportRunning 挡），
	// 所以送出时它必然是空的。满了只可能是「页面已经不再排版」＝程序正在退出，那种情况丢掉回执是对的。
	exportResults chan exportReceipt
	// exportWriteOverride 是闸门的失败注入件，生产恒为 nil（见 exportWriteFunc）。
	exportWriteOverride exportWriteFunc

	// chipOrder 是筛选行 chip 的稳定顺序表，宽度指纹与闭包列表共用它。定长数组
	// 让「新增 chip 忘了改 filterChipCount」在编译期就报错，而不是运行时折错行。
	chipOrder [filterChipCount]*components.Chip
	wrapKey   filterWrapKey
	wrapPlan  filterPlan
	wrapFresh bool
	// wrapMeasures 记录实际重新量宽度的次数，回归闸门用它确认同输入不重量。
	wrapMeasures int

	// monitorIntervalMS 是设置项「监控采集间隔」在本模块的读数，只在 startCapture
	// 建引擎时读一次。中途改设置不重建已经在跑的会话（§6.16 拍板口径 A）：
	// ring_buffer 和 MAX_DISPATCH_LATENCY 都是建会话时定下的，热改要么下发一条
	// ALTER EVENT SESSION 要么让这一格变成假值。
	monitorIntervalMS int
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
		TargetDB:       components.NewSelectBox([]string{allDatabasesLabel}, ""),
		Start:          components.NewButton("捕获", icons.IconPlay, components.ButtonFilled),
		Pause:          components.NewButton("暂停", icons.IconPause, components.ButtonTonal),
		Clear:          components.NewButton("清空", icons.IconTrash, components.ButtonTonal),
		Advanced:       components.NewButton("高级筛选", icons.IconSearch, components.ButtonTonal),
		Export:         components.NewButton("导出", icons.IconExport, components.ButtonTonal),
		Search:         &components.TextField{Placeholder: "模糊搜索...", PrefixIcon: icons.IconSearch, Width: unit.Dp(170)},
		AdvancedApp:    &components.TextField{Placeholder: "程序名", PrefixIcon: icons.IconFile, Width: advancedFieldWidth},
		AdvancedHost:   &components.TextField{Placeholder: "IP / 主机名", PrefixIcon: icons.IconServer, Width: advancedFieldWidth},
		AdvancedDB:     &components.TextField{Placeholder: "数据库名", PrefixIcon: icons.IconDatabase, Width: advancedFieldWidth},
		AdvancedApply:  components.NewButton("应用", icons.IconCheck, components.ButtonFilled),
		AdvancedCancel: components.NewButton("取消", icons.IconX, components.ButtonTonal),
		localHostName:  host,
		selected:       -1,
		status:         "就绪 | XEvents 会话未启动",
		rowsDirty:      true,
		// 容量 1 的用义见字段注释：这一页同一时刻最多一轮导出在飞。
		exportResults: make(chan exportReceipt, 1),
	}
	v.monitorIntervalMS = config.LoadAppSettings().WithDefaults().EffectiveMonitorIntervalMS()
	v.LocalOnly.Value = true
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
	v.Advanced.OnClick = func() { v.advancedOpen = !v.advancedOpen; v.exportMenu.Close() }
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
	v.Export.OnClick = func() {
		// 忙时这一颗说的就是「取消导出」（§6.27 口径 ⑤），所以它的动作也跟着换：
		// 按钮上写的是什么，点的就是什么——不再让在飞的那一轮被第二次点开菜单。
		if v.exportRunning {
			v.cancelExport()
			return
		}
		v.exportMenu.Toggle()
		v.advancedOpen = false
	}
	for _, f := range exportFormats {
		v.exportMenu.Items = append(v.exportMenu.Items, f.label)
	}
	v.exportMenu.OnSelect = func(i int) { v.startExport(exportFormats[i].ext) }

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

// SetMonitorInterval 记下设置项「监控采集间隔」（毫秒），下一次点「捕获」建引擎时生效。
// 已经在跑的会话不动它：间隔与配套的 MAX_DISPATCH_LATENCY 都是 CREATE EVENT SESSION
// 那一刻定死的，热改要么得重建会话（丢掉已经采到的事件），要么这一格就是假的。
func (v *View) SetMonitorInterval(ms int) { v.monitorIntervalMS = ms }

// MonitorIntervalMS 回报本模块下次建引擎会用哪个间隔，闸门用它核对
// 「设置里的读数」确实传到了 EngineConfig，而不是只存进了字段。
func (v *View) MonitorIntervalMS() int { return v.monitorIntervalMS }

func (v *View) Shutdown(ctx context.Context) error {
	// 在飞的导出也要掐（§6.27 口径 ②）：留着它，进程退出那一段会一路写完、一路改名，
	// 而界面上那颗「取消导出」早就没了。掐掉之后 WriteAtomic 的失败侧自己把临时件删干净。
	// 刻意**不等**那条协程跑完：退出预算只有几秒，而它下一笔 Sink.Write 就会自己退出。
	if v.exportCancel != nil {
		v.exportCancel()
		v.exportCancel = nil
	}
	v.exportRunning = false
	v.setExportBusy(false)
	v.stopCaptureContext(ctx)
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

func (v *View) filter() FilterState {
	local, host := hostFilters(v.LocalOnly.Value, v.localHostName, v.advancedHostname)
	return FilterState{
		Hostname: host, LocalHost: local, Application: v.advancedApplication, Search: v.Search.Editor.Text(),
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

// syncTargetDatabases 把「目标库」下拉的候选换成这一批事件里真的出现过的库。
// 报回的原话是「下拉只有一个，根据下拉的筛选增加下条件」：改之前它写死一项「全库事件」，
// 而那串字面量恰好就是 filter.go 里「不按库筛」的哨兵，于是这颗控件**永远不会**改变结果
// —— 一个只能选「不筛」的下拉。候选取自留存事件而非 sys.databases：后者要凭据、要在
// 打开这一页就多跑一条查询，而医疗现场的实例常有几百个库，一列全量库名会把要选的那几个埋掉。
//
// 只在 rowsDirty 时跑。那是 v.Events 唯一的变更信号（NewView / Clear / drainPending /
// 行点击都会置位），而同一帧紧跟着的 refreshRows 本来就要把全部事件重排一遍，多这一趟
// 十来个字符串赋值不在同一个量级上。
func (v *View) syncTargetDatabases() {
	if !v.rowsDirty {
		return
	}
	options := databaseOptions(v.Events)
	if sameOptions(options, v.TargetDB.Options) {
		return
	}
	// 按名字找回正在过滤的那一档：按下标恢复会让「新库排到前面」悄悄换掉条件，
	// 用户视角是「我没动它，筛出来的库却变了」。
	picked := v.TargetDB.Current()
	v.TargetDB.Options = options
	v.TargetDB.Selected = 0
	for i, name := range options {
		if name != allDatabasesLabel && strings.EqualFold(name, picked) {
			v.TargetDB.Selected = i
			break
		}
	}
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.syncProfiles()
	v.drainPending()
	v.drainExportResults()
	v.syncTargetDatabases()
	// 导出进行中的那一行读数：协程只写原子量，这里（UI 线程）读出来刷那一行（§6.27 口径 ⑦）。
	if v.exportRunning {
		text := exportio.ProgressText(int(v.exportWritten.Load()), int(v.exportTotal.Load()))
		if v.status != text {
			v.status = text
		}
		// 忙时自己排下一次唤醒。这一页今天没有任何自排唤醒：推帧的一直是引擎回调，
		// 而**停止捕获之后没有任何人推帧**——那时导出正在写一万行，这一行百分比会停在
		// 按下那一刻不动，界面整体也不重绘。缺这一句，前六条在界面上读不出来。
		gtx.Execute(op.InvalidateCmd{At: time.Now().Add(100 * time.Millisecond)})
	}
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
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					// 「本机」这一档默认勾上：只看这台机器发出的事件，去掉勾选才看全部主机。
					// 与 Oracle 跟踪页同名控件同一个形状（复选框＋标签），两页不该长两套。
					return components.CheckBox(gtx, th, &v.LocalOnly, "本机", components.CheckBoxStyle{
						Text: theme.ColorOnSurfaceVariant, TextSize: theme.FontSmall,
					})
				}), gio.Rigid(gio.Spacer{Width: unit.Dp(9)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					dims := v.Advanced.Layout(gtx, th)
					v.advancedWidths[0] = dims.Size.X
					return dims
				}), gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					dims := v.Search.Layout(gtx, th)
					v.advancedWidths[1] = dims.Size.X
					return dims
				}), gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					dims := v.Export.Layout(gtx, th)
					v.advancedWidths[2] = dims.Size.X
					return dims
				}),
			)
		}),
	)
	// 这一排是右对齐的（外层 Flex 用 SpaceBetween，而带子把 Min.X 抬成了 Max.X），
	// 所以「高级筛选」的左沿 = 内容区右沿 − 从它到右沿那几段的宽度。只加它**右边**那几段：
	// 复选框与它之间那格 9dp 内衬在左沿之外，算进来面板就往左跑偏一截。
	// 写在 Flex 之后：Flex 布局期间三格的 dims 就填好了，这里读到的是本帧真值。
	v.advancedRightInset = v.advancedWidths[0] + v.advancedWidths[1] + v.advancedWidths[2] + 2*gtx.Dp(5)
	if v.advancedOpen || v.exportMenu.Open() {
		return gio.Stack{}.Layout(gtx,
			gio.Stacked(func(gtx gio.Context) gio.Dimensions { return main }),
			gio.Stacked(func(gtx gio.Context) gio.Dimensions {
				if v.advancedOpen {
					return v.layoutAdvancedOverlay(gtx, th)
				}
				return v.exportMenu.Layout(gtx, th)
			}),
		)
	}
	return main
}

// layoutAdvancedOverlay 把高级筛选面板画在「高级筛选」那颗按钮的正下方，
// 且不改变工具栏的实测高度。三条形状全部照 components.ActionMenu，
// 不变量的推导（带子重放那道裁剪、defer 先进先出的层序）见 action_menu.go：
//
//	① 收起区走 components.DismissArea 并单独 op.Defer。以前它是整层 pointer.PassOp
//	   包着的一次裸 event.Op，因而继承工具栏 Band 那层 clip.Rect{Max: 带子尺寸}，
//	   被求成交成 44dp 一条——这就是「移出面板点别处不收起，只有点带子里的模糊搜索才收起」。
//	② 卡片自己占一块不透传命中区，内衬与圆角缺口里的按下不会掉进收起区。
//	③ 整层不再套 PassOp，否则弹层覆盖到的位置会穿透点着下面的正文网格。
func (v *View) layoutAdvancedOverlay(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	dismiss := op.Record(gtx.Ops)
	components.DismissArea(gtx, &v.advancedDismiss)
	op.Defer(gtx.Ops, dismiss.Stop())
	v.pollAdvancedDismiss(gtx)

	// 往下不再看 advancedOpen：poll 可能在本帧就把面板关掉，这一帧照样把卡片排一遍，
	// 与 action_menu.go:71-75 同一条口径。诚实记一笔：这条今天并不是必需的——下面那块不透传的
	// 卡片命中区会先拦住落在面板里的按下，收起区收不到它（2026-09-25 把这段改成「收起就早返回」
	// 跑闸门，全绿，见 6.6.3 对照 D1）。留着是让两份弹层不长成两套，而且哪天有人撤走那块命中区，
	// 这里不会再是第二个坑。
	width := gtx.Dp(advancedPanelWidth)
	if max := gtx.Constraints.Max.X; max > 0 && width > max {
		width = max
	}
	height := gtx.Dp(advancedPanelHeight)

	macro := op.Record(gtx.Ops)
	popup := gtx
	popup.Constraints.Min.X, popup.Constraints.Max.X = width, width
	// 高度**不**钉成 Min==Max==那个常量：钉死了卡片就只会被夹成常量说的那个数，
	// 「推导出来的高度 == 内容真实高度」那条对账用例会自我循环变成恒绿。让内容自己铺，
	// 事后拿 cardDims 对账；命中区仍旧用推出来的 height。
	// 无界要写成一个大 Max，不能写 0：这份 vendored Gio 的 Constraints.Constrain 没有
	// 「Max==0 视作无界」那道判断（third_party/gioui/layout/layout.go），Flex 收尾会拿它
	// 夹住总高——写 0 就把卡片夹成 0 高，而 Card 按 dims.Size 裁剪，于是画不出、
	// 里面每一格的命中区也一起没了（2026-09-25 试出来的一次全红）。
	popup.Constraints.Min.Y = 0
	popup.Constraints.Max.Y = advancedPopupMaxHeight
	// 卡片先占一块不透传的命中区，**再**画内容：命中区排在内容之后会把三格与两颗按钮
	// 全吞掉（负对照 D2 红在这条上）。有了这块，落在内衬与圆角缺口里的按下才只撞到卡片、
	// 不掉进收起区；没有它，点面板自己的边就把它收起了。
	area := clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &v.advancedCardTag)
	area.Pop()
	cardDims := components.Card(popup, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: theme.Pad12, Right: theme.Pad12, Top: theme.Pad10, Bottom: theme.Pad10}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.AdvancedApp.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Height: advancedRowGap}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.AdvancedHost.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Height: advancedRowGap}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.AdvancedDB.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Height: advancedButtonGap}.Layout),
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
	v.advancedCardSize = cardDims.Size

	var deferred op.CallOp
	func() {
		m := op.Record(gtx.Ops)
		trans := op.Offset(image.Pt(v.advancedAnchor(width, gtx.Constraints.Max.X), gtx.Dp(advancedOffsetY))).Push(gtx.Ops)
		call.Add(gtx.Ops)
		trans.Pop()
		deferred = m.Stop()
	}()
	op.Defer(gtx.Ops, deferred)
	return gio.Dimensions{}
}

// pollAdvancedDismiss 排空收起区的按下。只认「收起」这一件事：面板里的条件在点
// 「应用」之前不得生效，否则点别处收起会顺带把没提交的条件改进筛选。
func (v *View) pollAdvancedDismiss(gtx gio.Context) {
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &v.advancedDismiss, Kinds: pointer.Press})
		if !ok {
			return
		}
		if _, ok := e.(pointer.Event); ok {
			v.advancedOpen = false
			return
		}
	}
}

// advancedAnchor 是面板左沿相对工具栏内容区左沿的横坐标。
//
// 旧实现是 `Max.X - width`（贴内容区右沿），而「高级筛选」右边还排着搜索框与「导出」，
// 于是面板画到了「导出」底下——用户报的「没有在按钮下方」。往左找那颗按钮的左沿，
// 只需要一个数：按钮到内容区右沿之间那几段的宽度和，它由 layoutToolbarContent
// 每帧实测后填进 v.advancedRightInset（那一排是右对齐的，右沿就是内容区右沿）。
func (v *View) advancedAnchor(width, contentWidth int) int {
	return advancedPanelX(contentWidth-v.advancedRightInset, width, contentWidth)
}

// 高级筛选面板的尺寸。宽度与高度都由内容自己那几档常量推出来，因为卡片那块
// 命中区必须在铺内容**之前**就知道矩形多大（后 push 会盖在行与按钮之上，
// 把它们全吞掉）——与 ActionMenu 用行数推卡片高度同一手法。
// advanced_panel_test.go 里有一道闸门钉「推出来的高度 == 卡片实测高度」。
const (
	// advancedFieldWidth 是面板里那三格输入框的宽度，面板宽度由它推出来：
	// 两者各写一个数，改宽输入框时面板就会露出裁切。
	advancedFieldWidth unit.Dp = 230

	// advancedPanelWidth 不沿用导出菜单的 115dp——那三格输入框会被挤到装不下。
	advancedPanelWidth = advancedFieldWidth + 2*theme.Pad12

	advancedRowGap      unit.Dp = 7
	advancedButtonGap           = theme.Pad10
	advancedPanelInsetY         = theme.Pad10

	advancedPanelHeight = 3*theme.InputHeight + 2*advancedRowGap + advancedButtonGap +
		theme.ButtonHeight + 2*advancedPanelInsetY

	// advancedPopupMaxHeight 是铺内容时「不限量」的写法（像素），不能拿 0 当无界：
	// 见 layoutAdvancedOverlay 里那段注释。
	advancedPopupMaxHeight = 1 << 20

	// advancedOffsetY 与导出菜单取同一档：同一排工具栏上的两份弹层，往下挂的距离
	// 不该是两个各自漂移的数。
	advancedOffsetY = components.ActionMenuOffsetY
)

// advancedPanelX 决定面板的水平落点：与「高级筛选」那颗按钮的左边缘对齐，
// 往右放不下时贴着内容区右沿回收，再放不下就贴左。
//
// 旧实现是 `Max.X - width`（贴内容区右沿）。工具栏里那颗按钮右边还排着搜索框与
// 「导出」，按钮本身又比面板窄得多，于是面板既不在按钮下方、还盖住了「导出」那一列
// ——用户报的「没有在按钮下方」这一句（截图 1.13.0+ui）。
func advancedPanelX(buttonLeft, width, contentWidth int) int {
	x := buttonLeft
	if x+width > contentWidth {
		x = contentWidth - width
	}
	if x < 0 {
		x = 0
	}
	return x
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
		return components.CheckBox(gtx, th, &v.AutoScroll, "滚屏", components.CheckBoxStyle{
			Text: theme.ColorOnSurfaceVariant, TextSize: theme.FontSmall,
		})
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

// newEngine 按当前「监控采集间隔」档位建引擎。抽成方法只为给闸门留一个可点的落点：
// NewEngine 不连库，所以测试能真的建一次引擎、读回 Interval 到底有没有传进去——
// 「设置里改了档」与「引擎按新档跑」之间断掉的那一环就是下面这一格。
func (v *View) newEngine(p config.ConnectionProfile) *Engine {
	return NewEngine(EngineConfig{
		Host:     p.Host,
		Port:     p.Port,
		User:     p.User,
		Password: p.Password,
		Database: p.Database,
		Instance: p.Service,
		Options:  p.Options,
		Interval: time.Duration(v.monitorIntervalMS) * time.Millisecond,
	})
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
	e := v.newEngine(p)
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

// exportFormats 是导出菜单的行序：label 进界面，ext 进落盘文件名。
var exportFormats = []struct {
	label, ext string
}{
	{"JSON", "json"}, {"CSV", "csv"}, {"TRC", "trc"},
}

// exportReceipt 是一次导出写完之后回投给 UI 线程的那一句（§6.27 口径 ⑥）。
//
// cancelled 在**协程里、defer cancel() 之前**判好：分类只看这一颗 ctx 与这一次交回的错。
// 等回执被排空时 ctx 早被 defer 掐掉了，那时再判会把每一次成功都读成「已取消」。
type exportReceipt struct {
	path      string
	err       error
	cancelled bool
}

// exportWrite 是「把这一份事件写到这个路径」那一步：协程与真盘闸门同调它（§6.27 口径 ①③）。
//
// 单开这一颗而不是把这段留在方法里，是为了让闸门能拿着**生产函数**去指定路径、掐 ctx，
// 而不必为了可测性把 UI 线程那一半在测试里重抄一遍（§6.22.7 记过的形状：闸门在自己家里
// 重抄生产接线 ⇒ 生产坏了它照绿）。落盘纪律本身一个字没动——仍是 §6.22.7 那颗
// `exportio.WriteAtomic`：同目录临时件、成功才改名、失败先关句柄再删。
func exportWrite(ctx context.Context, path, ext string, events []TraceEvent, progress exportio.ProgressFunc) error {
	return exportio.WriteAtomic(ctx, path, func(w *exportio.Sink) error {
		switch ext {
		case "json":
			return ExportJSON(w, events, progress)
		case "csv":
			return ExportCSV(w, events, progress)
		default:
			return ExportTRC(w, events, progress)
		}
	})
}

// exportWriteOverride 只给闸门用：替掉「真去写文件」那一段，好在**不借 ctx** 的情况下注入失败。
// 改动前这两页拿一颗已取消的 ctx 当失败注入件；现在取消是有界面含义的一条真路，
// 两者必须分开，否则「导出失败」那一档与「已取消导出」那一档是同一个接缝，谁坏了都读得出。
type exportWriteFunc func(ctx context.Context, path, ext string, events []TraceEvent, progress exportio.ProgressFunc) error

// startExport 在 UI 线程把快照与路径定下来，写交给协程（§6.27 口径 ①②⑤）。
//
// 快照为什么必须在这里拍完：`v.Events` 只由 UI 线程改（`mu` 护的是 `pending`），而
// `drainPending` 满一万条时整体换掉底层数组——协程拿着切片读到一半就被人换走。
// `TraceEvent` 是纯值类型，`append` 出来的那一份就是能独立读完的快照。
//
// 改之前这里是同步调用（`OnSelect` 直接 `v.export(...)`）：整帧排版被这一次写占住，
// 进度没人读、取消没人接、点第二下也进不来——这就是「点导出像卡住了」的那一格。
func (v *View) startExport(ext string) {
	if v.exportRunning {
		// 正常走不到这一句：忙时那一颗按钮已经换成「取消导出」，它的 OnClick 是 cancelExport。
		// 留着这道闸是防第二条来路同时起两轮写（两笔写会各自开一只临时件）。
		return
	}
	dir, err := config.EnsureAppDataDir()
	if err != nil {
		v.status = "导出失败: " + err.Error()
		return
	}
	path := filepath.Join(dir, "trace-"+time.Now().Format("20060102-150405")+"."+ext)
	filter := v.filter()
	events := make([]TraceEvent, 0, len(v.Events))
	for _, ev := range v.Events {
		if filter.Match(ev) {
			events = append(events, ev)
		}
	}
	write := exportWriteFunc(v.exportWriteOverride)
	if write == nil {
		write = exportWrite
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.exportCancel = cancel
	v.exportRunning = true
	v.exportWritten.Store(0)
	v.exportTotal.Store(int64(len(events)))
	v.setExportBusy(true)
	v.status = exportio.ProgressText(0, len(events))
	go func() {
		defer cancel()
		progress := func(rowsDone int) { v.exportWritten.Store(int64(rowsDone)) }
		err := write(ctx, path, ext, events, progress)
		receipt := exportReceipt{path: path, err: err, cancelled: err != nil && ctx.Err() != nil}
		select {
		case v.exportResults <- receipt:
		default:
			// 回执没人收 ⇒ 这一页已经不再排版（程序正在退出）。丢掉它比让协程堵在这里对，
			// 而界面已经不在了，没有一句话需要说。
		}
		if v.invalidate != nil {
			v.invalidate()
		}
	}()
}

// cancelExport 掐掉在飞的那一轮（「取消导出」那一颗的 OnClick）。
//
// 这里不改状态栏：页脚每帧按原子读数刷那一行（见 Layout 里 exportRunning 那一段），
// 在这里 setStatus 下一帧就被覆盖掉。真要说的那一句是完成回执那句「已取消导出」，
// 它来自 drainExportResults——与 SQL 页同一口径。
func (v *View) cancelExport() {
	if v.exportCancel != nil {
		v.exportCancel()
	}
}

// setExportBusy 把「导出」那一颗换成「取消导出」、再换回来（§6.27 口径 ⑤：这一格是**换**标签，
// 不是并排长出第二颗）。换的形状照本页 `v.Start` 在捕获／停止之间那一换（`:1144`／`:1157`）。
func (v *View) setExportBusy(busy bool) {
	if busy {
		v.Export.Label, v.Export.Icon = "取消导出", icons.IconStop
		return
	}
	v.Export.Label, v.Export.Icon = "导出", icons.IconExport
}

// drainExportResults 每帧排空回执，三条终态走同一处还原（§6.27 口径 ②⑤⑥）。
//
// 成功／失败／已取消若各记一份，漏掉哪一条都会让那颗按钮永久停在「取消导出」上——
// 那比原来那句「点导出没反应」更难解释。
func (v *View) drainExportResults() {
	for {
		select {
		case receipt := <-v.exportResults:
			v.exportRunning = false
			// ctx 本体由那条协程的 `defer cancel()` 释放，这里清的是 UI 侧那半只引用：
			// 一轮已经结束，留着它就是一只可以随时掐向空气的把手。
			v.exportCancel = nil
			v.setExportBusy(false)
			switch {
			case receipt.cancelled:
				v.status = "已取消导出"
			case receipt.err != nil:
				v.status = "导出失败: " + receipt.err.Error()
			default:
				v.status = "已导出: " + receipt.path
			}
		default:
			return
		}
	}
}
