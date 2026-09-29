package oracle_profiler

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/io/clipboard"
	gio "gioui.org/layout"
	"gioui.org/op"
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

const maxEvents = 10000

// View Oracle 跟踪：双模式。
// 方案 B（默认）：本机 TNS 代理捕获——不依赖任何服务端权限，HIS6 的
// tnsnames 指向本机代理，按进程名归因（如 HIS6.exe）。
// 方案 A：服务端轮询——需要目录权限，引擎自动在 GV$/V$ 之间降级。
type View struct {
	Instance   *components.SelectBox
	Mode       *components.SelectBox
	Start      *components.Button
	Pause      *components.Button
	Clear      *components.Button
	Export     *components.Button
	Search     *components.TextField
	Target     *components.TextField
	Port       *components.TextField
	LocalOnly  widget.Bool
	AutoScroll widget.Bool

	Grid       *components.DataGrid
	Events     []TraceEvent
	rowToEvent []int
	// selectedSeq 记住选中的是「哪一条事件」，不是「第几行」。事件表满 maxEvents 后
	// 会从队首裁掉一批，行号当场全体前移；用下标当身份的话，高亮和详情会一起悄悄
	// 跳到另一条 SQL 上，不报错也不报错。SQL 跟踪那边已经是这个做法（selectedSeq）。
	selectedSeq int64
	detailTab   int
	detailTabs  [2]widget.Clickable
	detailCopy  *components.Button
	exportMenu  components.ActionMenu

	proxy           *TNSProxy
	sniff           *Sniffer
	engine          *Engine
	ctx             context.Context
	cancel          context.CancelFunc
	evtCh           chan TraceEvent
	rowsCh          chan []SessionRow
	statusCh        chan string
	pending         []TraceEvent
	mu              sync.Mutex
	invalidate      func()
	paused          bool
	seq             int64
	status          string
	autoInitialized bool
	previous        map[SessionKey]SessionRow
	lastVisibleRows int
	lastEventRows   int
	lastMode        bool
	lastFilterKey   string
	rowsDirty       bool

	// 导出那几格（§6.27）：写出在协程里，UI 线程只读原子量与排空回执。
	// exportRunning／exportCancel 只在 UI 线程动；两个计数是原子量——写它的是协程、读它的是排版那一帧。
	// 刻意**不借**上面那条 v.ctx：那是捕获会话的（startCapture 建、stopCapture 停），共用的话点
	// 「停止」会顺带取消导出，而会话已停时导出拿到的是已取消的 ctx ⇒ 每一次都误报「已取消」。
	exportRunning bool
	exportCancel  context.CancelFunc
	exportWritten atomic.Int64
	exportTotal   atomic.Int64
	// exportResults 容量 1：这一页同一时刻最多一轮导出在飞（startExport 按 exportRunning 挡）。
	// 形状照本页既有的 statusCh（非阻塞送出＋Layout 排空），不是新发明的机制。
	exportResults chan exportReceipt
	// exportWriteOverride 是闸门的失败注入件，生产恒为 nil（见 exportWriteFunc）。
	exportWriteOverride exportWriteFunc

	// 本机别名缓存：localMachineAliases 涉及 DNS 解析与网卡枚举，
	// 不能在每帧 filter() 里重复执行（网络异常时会拖住 UI 帧）。
	localAliases   []string
	localAliasHost string
	localAliasAt   time.Time

	// monitorIntervalMS 是设置项「监控采集间隔」在本模块的读数，只在 startCapture
	// 建引擎时读一次（§6.16 拍板口径 A：正在轮询的会话按原间隔跑完）。
	// 只有「服务端轮询」模式用到它——代理与嗅探模式是事件驱动，没有轮询这回事。
	monitorIntervalMS int
}

// setModeUI 按当前模式重置按钮标签与状态文字。
func (v *View) setModeUI() {
	switch {
	case v.sniffMode():
		if v.sniff == nil {
			v.Start.Label, v.Start.Icon = "开始嗅探", icons.IconPlay
		}
		v.status = "就绪 | 网络嗅探未启动（需管理员）"
	case v.proxyMode():
		if v.proxy == nil {
			v.Start.Label, v.Start.Icon = "启动代理", icons.IconPlay
		}
		v.status = "就绪 | 代理未启动"
	default:
		if v.engine == nil {
			v.Start.Label, v.Start.Icon = "开始跟踪", icons.IconPlay
		}
		v.status = "就绪 | 轮询未启动"
	}
}

// 捕获模式下拉项。
const (
	modeProxy = "TNS 代理捕获（无需权限）"
	modePoll  = "服务端轮询（需目录权限）"
	modeSniff = "网络嗅探（需管理员）"
)

const defaultSniffPort = 1521

// proxyMode 报告当前是否为代理捕获模式。
func (v *View) proxyMode() bool { return v.Mode.Current() == modeProxy }

// sniffMode 报告当前是否为网络嗅探模式。
func (v *View) sniffMode() bool { return v.Mode.Current() == modeSniff }

// StatusText 底部状态栏实时状态。
func (v *View) StatusText() string {
	if v.sniff != nil {
		ipPkts, tcpSeg, portSeg, bytes := v.sniff.Stats()
		return fmt.Sprintf("Oracle | 网络嗅探中 | IP包 %d | TCP段 %d | 命中端口段 %d | 重组 %.0f KB",
			ipPkts, tcpSeg, portSeg, float64(bytes)/1024)
	}
	if strings.TrimSpace(v.status) != "" {
		return "Oracle | " + v.status
	}
	if v.proxy != nil {
		_, bytesFwd, dataPkts, candRuns := v.proxy.Stats()
		return fmt.Sprintf("Oracle | 代理监听中 | 连接 %d | 转发 %.1f KB | DATA包 %d | 候选 %d | 捕获 %d",
			v.proxy.Connections(), float64(bytesFwd)/1024, dataPkts, candRuns, v.proxy.Captured())
	}
	return "Oracle | 就绪 | 代理未启动"
}

// MemoryReport 供 Shell 的运行期内存取证采样调用，只在 UI 线程跑。
func (v *View) MemoryReport() string {
	v.mu.Lock()
	events, pending := len(v.Events), len(v.pending)
	var eventBytes int64
	for i := range v.Events {
		ev := &v.Events[i]
		eventBytes += int64(len(ev.SQLText) + len(ev.Parameters) + len(ev.Message) +
			len(ev.SQLID) + len(ev.Program) + len(ev.Module) + len(ev.Machine) + len(ev.Username))
	}
	v.mu.Unlock()
	var gridBytes int64
	if v.Grid != nil {
		gridBytes = v.Grid.TextBytes()
	}
	return fmt.Sprintf("事件%d 待发%d 事件文本%s 网格文本%s",
		events, pending, diagnostics.HumanBytes(eventBytes), diagnostics.HumanBytes(gridBytes))
}

func NewView() *View {
	v := &View{
		Instance: components.NewSelectBox(nil, icons.IconDatabase),
		Mode:     components.NewSelectBox(nil, icons.IconSearch),
		Start:    components.NewButton("启动代理", icons.IconPlay, components.ButtonFilled),
		Pause:    components.NewButton("暂停", icons.IconPause, components.ButtonTonal),
		Clear:    components.NewButton("清空", icons.IconTrash, components.ButtonTonal),
		Export:   components.NewButton("导出", icons.IconExport, components.ButtonTonal),
		Search:   &components.TextField{Placeholder: "搜索 SQL / 程序 / 服务名", PrefixIcon: icons.IconSearch, Width: unit.Dp(215)},
		Target:   &components.TextField{Placeholder: "目标主机:端口", Width: unit.Dp(170)},
		Port:     &components.TextField{Placeholder: "1521", Width: unit.Dp(84)},
		evtCh:    make(chan TraceEvent, 256), rowsCh: make(chan []SessionRow, 2),
		statusCh:  make(chan string, 8),
		status:    "就绪 | 代理未启动",
		previous:  make(map[SessionKey]SessionRow),
		rowsDirty: true,
		// 容量 1 的用义见字段注释：这一页同一时刻最多一轮导出在飞。
		exportResults: make(chan exportReceipt, 1),
	}
	v.Mode.Options = []string{modeProxy, modePoll, modeSniff}
	v.monitorIntervalMS = config.LoadAppSettings().WithDefaults().EffectiveMonitorIntervalMS()
	v.AutoScroll.Value = true
	v.Grid = components.NewDataGrid(oracleColumns(), nil)
	v.Instance.Highlight = true
	v.detailCopy = components.NewButton("复制", icons.IconExport, components.ButtonTonal)
	v.Grid.OnRowClick = func(index int) {
		if index >= 0 && index < len(v.rowToEvent) {
			v.selectedSeq = v.Events[v.rowToEvent[index]].Seq
		}
	}
	v.Start.OnClick = func() {
		if v.sniffMode() {
			if v.sniff != nil {
				v.stopSniff()
			} else {
				v.startSniff()
			}
			return
		}
		if v.proxyMode() {
			if v.proxy != nil {
				v.stopProxy()
			} else {
				v.startProxy()
			}
			return
		}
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
			if v.proxyMode() {
				v.status = "已暂停 | 代理仍捕获"
			} else {
				v.status = "已暂停 | 后台仍采集"
			}
		} else {
			v.Pause.Label = "暂停"
			v.status = "捕获中"
		}
	}
	v.Clear.OnClick = func() {
		v.Events = v.Events[:0]
		v.pending = v.pending[:0]
		v.selectedSeq = 0
		v.seq = 0
		v.previous = make(map[SessionKey]SessionRow)
		v.Grid.ScrollTo(0)
		v.status = "已清空"
		v.rowsDirty = true
	}
	// 导出菜单与 SQL 跟踪共用 components.ActionMenu：两处以前各写一份，两份都坏过
	// （Oracle 那份被工具栏 Band 裁掉所以整块看不见），成因见 action_menu.go。
	v.Export.OnClick = func() {
		// 忙时这一颗说的就是「取消导出」（§6.27 口径 ⑤），所以它的动作也跟着换：
		// 按钮上写的是什么，点的就是什么——不再让在飞的那一轮被第二次点开菜单。
		if v.exportRunning {
			v.cancelExport()
			return
		}
		v.exportMenu.Toggle()
	}
	for _, f := range exportFormats {
		v.exportMenu.Items = append(v.exportMenu.Items, f.label)
	}
	v.exportMenu.OnSelect = func(i int) { v.startExport(exportFormats[i].ext) }
	v.detailCopy.OnClickContext = func(gtx gio.Context) {
		if ev := v.selectedEvent(); ev != nil {
			gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(v.detailText(*ev)))})
			v.status = "已复制当前详情"
		}
	}
	return v
}

func oracleColumns() []components.Column {
	return []components.Column{
		{Title: "时间", Width: unit.Dp(96), Mono: true, Sortable: true, Filterable: true},
		{Title: "事件", Width: unit.Dp(192), Sortable: true, Filterable: true},
		{Title: "程序", Width: unit.Dp(128), Sortable: true, Filterable: true},
		{Title: "服务", Width: unit.Dp(112), Sortable: true, Filterable: true},
		{Title: "SQL_ID", Width: unit.Dp(128), Mono: true, Sortable: true, Filterable: true},
		{Title: "耗时(ms)", Width: unit.Dp(144), Heat: &components.DurationHeat, Sortable: true, Filterable: true},
		{Title: "SQL 摘要", Flex: 1, Sortable: true, Filterable: true},
	}
}

func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

// SetMonitorInterval 记下设置项「监控采集间隔」（毫秒），下一次点「开始跟踪」建引擎时生效。
// 正在轮询的会话不热改：见 §6.16 拍板口径 A。
func (v *View) SetMonitorInterval(ms int) { v.monitorIntervalMS = ms }

// MonitorIntervalMS 回报本模块下次建引擎会用哪个间隔。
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
	if v.cancel != nil {
		v.cancel()
	}
	v.stopCapture()
	v.stopProxy()
	v.stopSniff()
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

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
	// 模式切换时重置启动按钮状态，避免代理/轮询标签残留。
	if v.lastMode != v.proxyMode() {
		v.lastMode = v.proxyMode()
		v.setModeUI()
	}
	v.drainEvents()
	v.drainRows()
	v.flushPending()
	v.drainExportResults()
	if v.rowsDirty {
		v.refreshRows()
	}
	for {
		select {
		case status := <-v.statusCh:
			v.status = status
		default:
			goto statusDrained
		}
	}
statusDrained:
	// 导出进行中的那一行读数：协程只写原子量，这里（UI 线程）读出来刷那一行（§6.27 口径 ⑦）。
	// 排在 statusCh 之后：捕获状态那一串是事件推出来的，而导出在飞时页脚说的就是进度。
	if v.exportRunning {
		text := exportio.ProgressText(int(v.exportWritten.Load()), int(v.exportTotal.Load()))
		if v.status != text {
			v.status = text
		}
		// 忙时自己排下一次唤醒。这一页今天没有任何自排唤醒：推帧的一直是引擎/代理回调，
		// 而**停止捕获之后没有任何人推帧**——那时导出正在写一万行，这一行百分比会停在
		// 按下那一刻不动，界面整体也不重绘。缺这一句，前六条在界面上读不出来。
		gtx.Execute(op.InvalidateCmd{At: time.Now().Add(100 * time.Millisecond)})
	}
	for i := range v.detailTabs {
		if v.detailTabs[i].Clicked(gtx) {
			v.detailTab = i
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutMain(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutStatus(gtx, th) }),
	)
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
					if v.proxyMode() {
						return gio.Dimensions{}
					}
					v.Instance.Width = unit.Dp(190)
					return v.Instance.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					v.Mode.Width = unit.Dp(190)
					return v.Mode.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if !v.proxyMode() {
						return gio.Dimensions{}
					}
					lbl := material.Body1(th.Theme, "转发目标")
					lbl.Color, lbl.TextSize = theme.ColorOnSurfaceVariant, unit.Sp(10.5)
					return lbl.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if v.proxyMode() {
						return v.Target.Layout(gtx, th)
					}
					return gio.Dimensions{}
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if !v.proxyMode() && !v.sniffMode() {
						return gio.Dimensions{}
					}
					lbl := material.Body1(th.Theme, "监听端口")
					lbl.Color, lbl.TextSize = theme.ColorOnSurfaceVariant, unit.Sp(10.5)
					return lbl.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if !v.proxyMode() && !v.sniffMode() {
						return gio.Dimensions{}
					}
					return v.Port.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Start.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Pause.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Clear.Layout(gtx, th) }),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Search.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if !v.proxyMode() && !v.sniffMode() {
						return components.CheckBox(gtx, th, &v.LocalOnly, "本机", components.CheckBoxStyle{
							Text: theme.ColorOnSurfaceVariant, TextSize: unit.Sp(10.5),
						})
					}
					return gio.Dimensions{}
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(3)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return components.CheckBox(gtx, th, &v.AutoScroll, "滚屏", components.CheckBoxStyle{
						Text: theme.ColorOnSurfaceVariant, TextSize: unit.Sp(10.5),
					})
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Export.Layout(gtx, th) }),
			)
		}),
	)
	if !v.exportMenu.Open() {
		return main
	}
	// 弹层作为 Stack 的第二项、并由 components.ActionMenu 自己 op.Defer 出这一层。
	// 以前这里是把卡片直接录进工具栏 Band 的宏再重放，于是被
	// `clip.Rect{Max: 带子尺寸}` 裁成 44dp 里的一条 —— 表现为「点导出没有下拉框」。
	return gio.Stack{}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions { return main }),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions { return v.exportMenu.Layout(gtx, th) }),
	)
}

// layoutMain 按原型 view-ora 的分屏：表格直接铺在窗口最底色上，
// 下方用 border-t 贴一块检视器，两者都不套卡片。
func (v *View) layoutMain(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Flexed(0.58, func(gtx gio.Context) gio.Dimensions { return v.Grid.Layout(gtx, th) }),
		gio.Flexed(0.42, func(gtx gio.Context) gio.Dimensions { return v.layoutDetail(gtx, th) }),
	)
}

func (v *View) layoutDetail(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutDetailTabs(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutDetailBody(gtx, th) }),
		)
	})
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, 0, dims.Size.X, 1))
	return dims
}

func (v *View) layoutDetailTabs(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	labels := [2]string{"完整 SQL", "连接信息"}
	return components.Band(gtx, theme.PaneTabHeight, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				children := make([]gio.FlexChild, 0, len(labels))
				for i, label := range labels {
					idx := i
					// 循环变量必须逐迭代复制：go.mod 锁定 go 1.20 语言语义，
					// 闭包共享同一个 label，Flex 布局执行时全部读到最后一个值。
					name := label
					children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.detailTabChild(gtx, th, idx, name) }))
				}
				return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, children...)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.detailCopy.Layout(gtx, th) }),
		)
	})
}

func (v *View) detailTabChild(gtx gio.Context, th *theme.Theme, idx int, label string) gio.Dimensions {
	return v.detailTabs[idx].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		// 原型检视器页签：选中项实心蓝底白字，未选中项无底色、弱化文字。
		// 未选中项悬停时补一档 HoverControl 底，否则鼠标划过整条页签带没有反馈。
		bg, fg := color.NRGBA{}, theme.ColorOnSurfaceVariant
		switch {
		case v.detailTab == idx:
			bg, fg = theme.ColorPrimarySolid, theme.ColorOnPrimary
		case v.detailTabs[idx].Hovered():
			bg, fg = theme.ColorHoverControl, theme.ColorOnSurface
		}
		return components.RoundedBackground(gtx, bg, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(theme.Pad10), Right: unit.Dp(theme.Pad10), Top: unit.Dp(theme.Pad4), Bottom: unit.Dp(theme.Pad4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				lbl := material.Body1(th.Theme, label)
				lbl.Color, lbl.TextSize, lbl.MaxLines = fg, theme.FontSmall, 1
				return lbl.Layout(gtx)
			})
		})
	})
}

func (v *View) layoutDetailBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	ev := v.selectedEvent()
	if ev == nil {
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "选择一条捕获记录查看详情")
			lbl.Color = theme.ColorOutline
			lbl.TextSize = theme.FontSmall // material 的 Body1 是 16sp，比详情正文还大一档
			return lbl.Layout(gtx)
		})
	}
	text := v.detailText(*ev)
	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		lbl := material.Body1(th.Theme, text)
		lbl.Color, lbl.TextSize, lbl.MaxLines = theme.ColorOnSurfaceVariant, unit.Sp(11.5), 12
		lbl.Font.Typeface = theme.TypefaceWithCJKFallback("monospace")
		return lbl.Layout(gtx)
	})
}

func (v *View) detailText(ev TraceEvent) string {
	if v.detailTab == 1 {
		return fmt.Sprintf("客户端程序: %s\n客户端地址: %s\n数据库服务: %s\nSQL_ID: %s\n捕获时间: %s\n目标: %s\nBind参数: %s",
			ev.Program, ev.Machine, ev.Service, ev.SQLID, ev.Timestamp.Format("15:04:05"), ev.Message, firstNonEmpty(ev.Parameters, "无绑定参数"))
	}
	if ev.Parameters == "" {
		return ev.SQLText
	}
	return ev.SQLText + "\n\nBind参数: " + ev.Parameters
}

func (v *View) selectedEvent() *TraceEvent {
	if v.selectedSeq == 0 {
		return nil
	}
	for i := range v.Events {
		if v.Events[i].Seq == v.selectedSeq {
			return &v.Events[i]
		}
	}
	// 找不到就是那条事件已经被 maxEvents 裁出窗口了。这里返回 nil 让详情区回到
	// 「选择一条捕获记录」的空态，而不是继续拿着旧下标画另一条的内容。
	return nil
}

func (v *View) filter() FilterState {
	host, _ := os.Hostname()
	f := FilterState{Search: v.Search.Editor.Text(), LocalOnly: v.LocalOnly.Value && !v.proxyMode(), LocalMachine: host, LocalMachines: v.cachedLocalAliases(host)}
	// 代理捕获的事件 Machine 固定为 127.0.0.1（本机回环），纳入本机别名表。
	f.LocalMachines = append(f.LocalMachines, "127.0.0.1", "::1")
	return f
}

// cachedLocalAliases 以主机名为键缓存本机别名表，60 秒刷新一次，
// 避免 filter() 每帧触发 DNS 解析与网卡枚举。
func (v *View) cachedLocalAliases(host string) []string {
	if host == v.localAliasHost && len(v.localAliases) > 0 && time.Since(v.localAliasAt) < time.Minute {
		return v.localAliases
	}
	v.localAliasHost = host
	v.localAliasAt = time.Now()
	v.localAliases = localMachineAliases(host)
	return v.localAliases
}

func (v *View) refreshRows() {
	f := v.filter()
	filterKey := fmt.Sprintf("%t|%s", f.LocalOnly, strings.TrimSpace(f.Search))
	filterChanged := filterKey != v.lastFilterKey
	if filterChanged {
		v.lastFilterKey = filterKey
	}
	v.rowToEvent = v.rowToEvent[:0]
	rows := make([]components.Row, 0, len(v.Events))
	for i, ev := range v.Events {
		if !f.Match(ev) {
			continue
		}
		_, kind := eventStatus(ev)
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
		cells := []string{ev.Timestamp.Format("15:04:05"), ev.EventClass, ev.Program, ev.Service, ev.SQLID, fmt.Sprintf("%.1f", ev.DurationMS), strings.ReplaceAll(ev.SQLText, "\n", " ")}
		rows = append(rows, components.Row{Cells: cells, BadgeKind: []components.BadgeKind{0, badge}, Selected: ev.Seq == v.selectedSeq && v.selectedSeq != 0})
		v.rowToEvent = append(v.rowToEvent, i)
	}
	v.Grid.Rows = rows
	v.rowsDirty = false
	// 筛选结果必须从第一条开始显示，不能继承捕获时的底部滚动位置。
	// 实时新增记录的自动滚屏逻辑仍由 flushPending 单独控制。
	if filterChanged {
		v.Grid.ScrollTo(0)
	}
	if len(rows) != v.lastVisibleRows || len(v.Events) != v.lastEventRows {
		diagnostics.Oraclef("ui.rows_refresh events=%d visible=%d captured=%d", len(v.Events), len(rows), v.proxyCaptured())
		v.lastVisibleRows, v.lastEventRows = len(rows), len(v.Events)
	}
}
func (v *View) proxyCaptured() int64 {
	if v.proxy != nil {
		return v.proxy.Captured()
	}
	return 0
}

// drainRows 消费服务端轮询（方案 A）的会话快照并差分出事件。
func (v *View) drainRows() {
	for {
		select {
		case rows := <-v.rowsCh:
			v.acceptSnapshot(rows)
		default:
			return
		}
	}
}

// acceptSnapshot 差分相邻两次轮询快照，仅把新增/变化落成事件。
func (v *View) acceptSnapshot(rows []SessionRow) {
	current := make(map[SessionKey]SessionRow, len(rows))
	for _, row := range rows {
		current[row.Key()] = row
	}
	events := DiffSnapshots(v.previous, current, time.Now())
	v.previous = current
	for _, ev := range events {
		v.seq++
		ev.Seq = v.seq
		v.pending = append(v.pending, ev)
	}
	if len(events) > 0 {
		v.rowsDirty = true
	}
}

// flushPending 把缓冲事件落进列表（暂停时只累积不显示），并刷新行。
func (v *View) flushPending() {
	if len(v.pending) > maxEvents {
		v.pending = append([]TraceEvent(nil), v.pending[len(v.pending)-maxEvents:]...)
	}
	if v.paused || len(v.pending) == 0 {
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
	v.rowsDirty = true
}

// newEngine 按当前「监控采集间隔」档位建服务端轮询引擎。
//
// 抽出来只为了给闸门一个落点：以前这一格根本没传 Interval（EngineConfig 有这个字段、
// 无人赋值），设置项就是假的——而 startCapture 要先连库，测试进不去。NewEngine 不拨号，
// 所以闸门可以直接 newEngine 再读回 cfg.Interval。
func (v *View) newEngine(p config.ConnectionProfile, service string) *Engine {
	return NewEngine(EngineConfig{
		Host:     p.Host,
		Port:     p.Port,
		Service:  service,
		SID:      p.OracleSID(),
		Program:  config.InternalOracleProgramName,
		User:     p.User,
		Password: p.Password,
		Interval: time.Duration(v.monitorIntervalMS) * time.Millisecond,
	})
}

// startCapture 方案 A：连接数据库并轮询 GV$/V$ 视图。
// 启动时自动探测目录权限并在 GV$/V$ 之间降级；两者都不可读时
// 给出明确的 GRANT 指引。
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
	v.engine = v.newEngine(p, service)
	if err := v.engine.Open(v.ctx); err != nil {
		diagnostics.Oraclef("ui.start.open_error profile=%q error=%q", p.Name, err.Error())
		v.engine = nil
		v.cancel()
		v.cancel = nil
		v.status = "连接失败: " + err.Error()
		return
	}
	gvOK, vOK := v.engine.ProbePrivileges(v.ctx)
	switch {
	case gvOK:
		v.engine.setUseV(false)
		v.status = "跟踪中 | GV$ 视图"
	case vOK:
		v.engine.setUseV(true)
		v.status = "跟踪中 | V$ 视图（无 GV$ 权限，已自动降级）"
	default:
		v.stopCapture()
		v.status = "无目录权限：请 DBA 执行 GRANT SELECT ON SYS.V_$SESSION, SYS.V_$SQL, SYS.V_$SQLTEXT_WITH_NEWLINES TO 本账号"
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
	diagnostics.Oraclef("ui.start.done profile=%q use_v=%t", p.Name, v.engine.UseV())
	v.invalidateFrame()
}

func (v *View) stopCapture() {
	diagnostics.Oraclef("ui.stop.begin engine_present=%t cancel_present=%t", v.engine != nil, v.cancel != nil)
	if v.cancel != nil {
		v.cancel()
	}
	if v.engine != nil {
		if err := v.engine.Close(); err != nil {
			diagnostics.Oraclef("ui.stop.close_error error=%q", err.Error())
		}
	}
	v.engine, v.cancel = nil, nil
	v.Start.Label, v.Start.Icon = "开始跟踪", icons.IconPlay
	v.status = "已停止"
	v.invalidateFrame()
}

func (v *View) pushStatus(status string) {
	select {
	case v.statusCh <- status:
	default:
	}
}

// drainEvents 把代理捕获（方案 B）的 SQL 事件搬进 UI 缓冲（暂停时只累积）。
func (v *View) drainEvents() {
	for {
		select {
		case ev := <-v.evtCh:
			v.seq++
			ev.Seq = v.seq
			v.pending = append(v.pending, ev)
		default:
			return
		}
	}
}

// startProxy 启动本机 TNS 代理：转发目标与监听端口均直接来自输入框，
// 不依赖任何数据库连接配置（代理模式无需与数据库建立连接）。
func (v *View) startProxy() {
	// 解析转发目标（host:port）。
	targetHost, targetPort := "127.0.0.1", 1521
	if s := strings.TrimSpace(v.Target.Editor.Text()); s != "" {
		host, portStr, err := net.SplitHostPort(s)
		if err != nil {
			v.status = "转发目标格式应为 主机:端口，如 192.168.1.100:1521"
			return
		}
		port, perr := strconv.Atoi(portStr)
		if perr != nil || port <= 0 || port > 65535 {
			v.status = "转发端口无效（1-65535）"
			return
		}
		targetHost, targetPort = host, port
	}
	port := 1521
	if s := strings.TrimSpace(v.Port.Editor.Text()); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 || n >= 65536 {
			v.status = "监听端口无效（1-65535）"
			return
		}
		port = n
	}
	diagnostics.Oraclef("ui.start.begin listen=%d target=%s:%d", port, targetHost, targetPort)
	v.evtCh = make(chan TraceEvent, 256)
	proxy, err := StartTNSProxy(TNSProxyConfig{
		ListenPort: port,
		TargetHost: targetHost,
		TargetPort: targetPort,
		Events:     v.evtCh,
		OnEvent:    v.invalidateFrame,
	})
	if err != nil {
		diagnostics.Oraclef("ui.start.error error=%q", err.Error())
		v.status = err.Error()
		return
	}
	v.proxy = proxy
	v.Start.Label, v.Start.Icon = "停止代理", icons.IconStop
	v.status = fmt.Sprintf("代理监听 127.0.0.1:%d → %s:%d | 将 HIS6 的 tnsnames 指向 127.0.0.1:%d 即可捕获", port, targetHost, targetPort, port)
	diagnostics.Oraclef("ui.start.done")
	v.invalidateFrame()
}

func (v *View) stopProxy() {
	diagnostics.Oraclef("ui.stop.begin proxy_present=%t", v.proxy != nil)
	if v.proxy != nil {
		v.proxy.Stop()
	}
	v.proxy = nil
	v.Start.Label, v.Start.Icon = "启动代理", icons.IconPlay
	v.status = "已停止"
	v.invalidateFrame()
}

// startSniff 网络嗅探模式（SQLTracker 同款）：SIO_RCVALL 抓包 + TNS 解析，
// 需要管理员权限；HIS6 零改动。
func (v *View) startSniff() {
	port := defaultSniffPort
	if s := strings.TrimSpace(v.Port.Editor.Text()); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 || n >= 65536 {
			v.status = "监听端口无效（1-65535）"
			return
		}
		port = n
	}
	diagnostics.Oraclef("ui.sniff.begin port=%d", port)
	v.evtCh = make(chan TraceEvent, 256)
	sniff, err := StartSniffer(SnifferConfig{
		ServerPort: port,
		Events:     v.evtCh,
		OnEvent:    v.invalidateFrame,
	})
	if err != nil {
		diagnostics.Oraclef("ui.sniff.error error=%q", err.Error())
		v.status = err.Error()
		return
	}
	v.sniff = sniff
	v.Start.Label, v.Start.Icon = "停止嗅探", icons.IconStop
	ipPkts, tcpSeg, portSeg, _ := sniff.Stats()
	v.status = fmt.Sprintf("网络嗅探中 | 端口 %d | IP包 %d | TCP段 %d | 命中端口段 %d |（SIO_RCVALL，管理员权限）", port, ipPkts, tcpSeg, portSeg)
	diagnostics.Oraclef("ui.sniff.done")
	v.invalidateFrame()
}

func (v *View) stopSniff() {
	diagnostics.Oraclef("ui.sniff.stop begin")
	if v.sniff != nil {
		v.sniff.Stop()
	}
	v.sniff = nil
	v.Start.Label, v.Start.Icon = "开始嗅探", icons.IconPlay
	v.status = "已停止"
	v.invalidateFrame()
}

// exportFormats 是导出菜单的行序：label 进界面，ext 进落盘文件名。
// 与 SQL 跟踪同一份行序，两处菜单现在由同一个 components.ActionMenu 画。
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
// 改动前这一页拿一颗已取消的 ctx 当失败注入件；现在取消是有界面含义的一条真路，
// 两者必须分开，否则「导出失败」与「已取消导出」是同一个接缝，谁坏了都读得出。
type exportWriteFunc func(ctx context.Context, path, ext string, events []TraceEvent, progress exportio.ProgressFunc) error

// snapshotEvents 交出当前事件表一份能独立读完的副本，并且**保住 nil 这一格**：
// 从没捕获过时 `v.Events` 是 nil（落盘是 `null`），点过「清空」之后是 `v.Events[:0]`
// （非 nil 零长，落盘是 `[]`）。顺手用 `append([]TraceEvent(nil), …)` 拷一份会把这两格合并成
// nil——那是改文件内容，而本件只改「什么时候不再往下写」（§6.27 口径 ③）。
func snapshotEvents(events []TraceEvent) []TraceEvent {
	if events == nil {
		return nil
	}
	out := make([]TraceEvent, len(events))
	copy(out, events)
	return out
}

// startExport 在 UI 线程把快照与路径定下来，写交给协程（§6.27 口径 ①②⑤）。
//
// Oracle 这一家不过滤——导出的就是界面上那一串（改动前那句注释就是口径，本件不动它）。
// 快照为什么仍然必须拍：`flushPending` 满一万条时整体换掉底层数组，而导出协程读到一半时
// 「清空」那一颗就在同一个线程上改 `v.Events`。`TraceEvent` 是纯值类型，拷出来就能独立读。
//
// 改之前这里是同步调用（`OnSelect` 直接 `v.export(...)`）：整帧排版被这一次写占住，
// 进度没人读、取消没人接、点第二下也进不来。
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
	path := filepath.Join(dir, "oracle-trace-"+time.Now().Format("20060102-150405")+"."+ext)
	events := snapshotEvents(v.Events)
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
		v.invalidateFrame()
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
// 不是并排长出第二颗）。形状照本页 `v.Start` 在启动／停止之间那一换（`setModeUI` 与 stopCapture）。
func (v *View) setExportBusy(busy bool) {
	if busy {
		v.Export.Label, v.Export.Icon = "取消导出", icons.IconStop
		return
	}
	v.Export.Label, v.Export.Icon = "导出", icons.IconExport
}

// drainExportResults 每帧排空回执，三条终态走同一处还原（§6.27 口径 ②⑤⑥）。
//
// 排法照本页既有的 statusCh 那一段：非阻塞取空为止。成功／失败／已取消若各记一份，
// 漏掉哪一条都会让那颗按钮永久停在「取消导出」上——那比原来那句「点导出没反应」更难解释。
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

func (v *View) layoutStatus(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = gtx.Dp(theme.StatusBarHeight), gtx.Dp(theme.StatusBarHeight)
	dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(theme.Pad12), Right: unit.Dp(theme.Pad12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, v.status)
			lbl.Color, lbl.TextSize, lbl.MaxLines = theme.ColorOnSurfaceVariant, theme.FontCaption, 1
			return lbl.Layout(gtx)
		})
	})
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, 0, dims.Size.X, 1))
	return dims
}

func (v *View) invalidateFrame() {
	if v.invalidate != nil {
		v.invalidate()
	}
}
