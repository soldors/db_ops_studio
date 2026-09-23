package layout

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/modules/api_client"
	"db_ops_studio/internal/modules/format"
	"db_ops_studio/internal/modules/home"
	"db_ops_studio/internal/modules/mssql_profiler"
	"db_ops_studio/internal/modules/oracle_profiler"
	"db_ops_studio/internal/modules/settings"
	"db_ops_studio/internal/modules/sql_query"
	"db_ops_studio/internal/modules/ssh_terminal"

	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
	"db_ops_studio/internal/version"
)

// ModuleID 是 8 大核心模块的路由 ID。
type ModuleID uint8

const (
	ModuleHome ModuleID = iota
	ModuleMSSQL
	ModuleOracle
	ModuleQuery
	ModuleAPI
	ModuleSSH
	ModuleFormat
	ModuleSettings
)

type moduleMeta struct {
	label  string
	title  string
	icon   string
	status string
}

var moduleMetas = [...]moduleMeta{
	{label: "工作台", title: "工作台", icon: icons.IconHome, status: "工作台 | 从常用资产一键开始"},
	{label: "SQL跟踪", title: "SQL Server 实时跟踪", icon: icons.IconNavTrace, status: "就绪 | XEvents 会话未启动"},
	{label: "Ora跟踪", title: "Oracle 性能与会话跟踪", icon: icons.IconNavOracle, status: "会话总数: 48 (活动: 3) | 绑定连接: 核心-账务库"},
	{label: "SQL查询", title: "SQL 查询与分析器", icon: icons.IconNavQuery, status: "就绪 | 绑定数据源: 生产-ERP主库 (MSSQL) | 方言: T-SQL"},
	{label: "API调试", title: "REST API 接口调试", icon: icons.IconNavApi, status: "环境: PROD_GATEWAY | 响应就绪"},
	{label: "SSH终端", title: "SSH 远程终端 & SFTP", icon: icons.IconNavSsh, status: "连接正常 | 绑定主机: 生产-Node01 | 延迟: 2ms"},
	{label: "格式化", title: "文本格式化", icon: icons.IconCode, status: "就绪 | 支持 SQL / JSON / XML | 自动识别"},
	{label: "设置配置", title: "全局连接与凭据配置中心", icon: icons.IconNavSettings, status: "配置中心 | 凭据存储状态: 本地加密已生效 (AES-GCM)"},
}

// Shell 是应用主窗口骨架：40dp 标题栏 + 52dp 导航栏 + 模块工作区 + 24dp 状态栏。
// 所有尺寸引用 theme 的 Desktop Compact 令牌（见 internal/ui/theme/size.go）。
type Shell struct {
	Active ModuleID

	views     [8]ModuleView
	queryView *sql_query.View

	// 工作台那一屏要跨模块读数，所以留这几份带类型的引用：装配快照的活儿归
	// Shell（组合根），home 因此可以一直只认 home.Snapshot，不认识任何引擎。
	homeView     *home.View
	mssqlView    *mssql_profiler.View
	oracleView   *oracle_profiler.View
	apiView      *api_client.View
	sshWorkspace *ssh_terminal.Workspace
	// benchAt 是上一次折快照的时刻，用来限流：LoadAppSettings 每次调用都读文件，
	// 逐帧折快照会把 IO 摊到每一帧上。
	benchAt time.Time

	// OnWindowAction 由 main 注入 app.Window.Perform 动作。
	OnWindowAction func(kind string)
	invalidate     func()

	maximized          bool
	confirmExit        bool
	confirmExitEnabled func() bool

	// deco 提供标题栏拖动 (ActionMove) 支持。
	deco widget.Decorations

	navClicks          [8]widget.Clickable
	minClick, maxClick widget.Clickable
	closeClick         widget.Clickable
	confirmExitModal   components.ModalDialog
	confirmExitCancel  *components.Button
	confirmExitOK      *components.Button

	// 底部状态栏右侧运行信息缓存（2 秒节流）。
	runtimeInfo string
	runtimeAt   time.Time
	runtimeCtx  context.Context
	runtimeStop context.CancelFunc
	runtimeMem  atomic.Uint64
	runtimeWG   sync.WaitGroup

	// runtimeReport 是 UI 线程采到的各模块存活字节归属，采样 goroutine 只读它。
	// 两边都是原子交接：模块的页签/事件切片只由布局线程保护，跨线程读会 racing。
	runtimeReport atomic.Value
	runtimeSnap   time.Time
	runtimeStart  time.Time
	// heapProfileBytes 是上一份堆画像落盘时的 heap，heapProfiles 记已经落了几份。
	// 都在采样 goroutine 上读写，用原子即可。heapProfilesOn 是总开关，见 EnableHeapProfiles。
	heapProfileBytes atomic.Int64
	heapProfiles     atomic.Int32
	heapProfilesOn   atomic.Bool
}

// runtimeSampleInterval 是堆指标的采样周期：状态栏的运行信息靠它刷新，取证日志
// 也按同一节奏写一行。
const runtimeSampleInterval = 2 * time.Second

// NewShell 创建主窗口骨架，默认激活工作台模块。
func NewShell() *Shell {
	queryView := sql_query.NewView()
	homeView := home.NewView()
	sshView := ssh_terminal.NewWorkspace()
	mssqlView := mssql_profiler.NewView()
	oracleView := oracle_profiler.NewView()
	apiView := api_client.NewView()
	settingsView := settings.NewView()
	settingsView.SetSSHDownloadPathChanged(sshView.SetDownloadPath)
	settingsView.SetSSHTerminalSettingsChanged(sshView.SetSSHTerminalSettings)
	settingsView.SetQueryRowLimitChanged(queryView.SetQueryRowLimit)
	s := &Shell{
		Active:            ModuleHome,
		queryView:         queryView,
		homeView:          homeView,
		mssqlView:         mssqlView,
		oracleView:        oracleView,
		apiView:           apiView,
		sshWorkspace:      sshView,
		confirmExitCancel: components.NewButton("取消", icons.IconX, components.ButtonTonal),
		confirmExitOK:     components.NewButton("确认", icons.IconCheck, components.ButtonFilled),
		views: [8]ModuleView{
			homeView,
			mssqlView,
			oracleView,
			queryView,
			apiView,
			sshView,
			format.NewView(),
			settingsView,
		},
	}
	s.confirmExitEnabled = settingsView.ConfirmOnExit
	s.runtimeCtx, s.runtimeStop = context.WithCancel(context.Background())
	// 必须在起采样 goroutine 前赋值：它立刻采一次，晚一步既是数据竞争也让首行 up= 失真。
	s.runtimeStart = time.Now()
	s.runtimeWG.Add(1)
	go func() {
		defer s.runtimeWG.Done()
		ticker := time.NewTicker(runtimeSampleInterval)
		defer ticker.Stop()
		s.sampleRuntimeMemory()
		for {
			select {
			case <-s.runtimeCtx.Done():
				return
			case <-ticker.C:
				s.sampleRuntimeMemory()
			}
		}
	}()
	// 工作台跨模块导航回调。
	homeView.OnNewQuery = func() {
		s.Active = ModuleQuery
		queryView.OpenBlankQuery()
	}
	homeView.OnOpenQueryProfile = func(profileName string) {
		s.Active = ModuleQuery
		queryView.OpenWithProfile(profileName)
	}
	homeView.OnGoSSH = func() { s.Active = ModuleSSH }
	homeView.OnGoSettings = func() { s.Active = ModuleSettings }
	// 带名字时先把目标模块的实例下拉拨过去再切页：用户在资产卡上点「跟踪」，
	// 指的就是这一台。只改选择，不启动跟踪。空名字（看板级图标按钮、发射台）
	// 则纯切页，UseProfile 收到空串直接返回假，不动用户已有的选择。
	homeView.OnGoTrace = func(profileName string) {
		s.mssqlView.UseProfile(profileName)
		s.Active = ModuleMSSQL
	}
	homeView.OnGoOracleTrace = func(profileName string) {
		s.oracleView.UseProfile(profileName)
		s.Active = ModuleOracle
	}
	homeView.OnGoFormat = func() { s.Active = ModuleFormat }
	homeView.OnToggleFavorite = s.toggleAssetFavorite
	homeView.OnReload = func() { s.syncWorkbench(time.Now(), true) }
	// 头一帧就把快照折好：home 只认 Snapshot，装配晚了状态栏第一句就是空的。
	s.syncWorkbench(time.Now(), true)
	s.confirmExitCancel.OnClick = func() {
		s.confirmExit = false
		if s.invalidate != nil {
			s.invalidate()
		}
	}
	s.confirmExitOK.OnClick = func() {
		s.confirmExit = false
		if s.OnWindowAction != nil {
			s.OnWindowAction("close-confirmed")
		}
	}
	return s
}

// sampleRuntimeMemory 读一次堆指标：状态栏取 HeapAlloc，取证日志把「进程向系统
// 要了多少」和「堆里活着多少」分开记下，再附上 UI 线程采到的存活字节归属。
// 状态栏显示的一直是 HeapAlloc（基线也一样），所以任务管理器更高时先看 sys 那列。
func (s *Shell) sampleRuntimeMemory() {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	s.runtimeMem.Store(stats.HeapAlloc)
	attribution := ""
	if text, ok := s.runtimeReport.Load().(string); ok {
		attribution = text
	}
	pauseMS := 0.0
	if stats.NumGC > 0 {
		pauseMS = float64(stats.PauseNs[(stats.NumGC+255)%256]) / float64(time.Millisecond)
	}
	memLimit := "off"
	if limit := os.Getenv("GOMEMLIMIT"); limit != "" {
		memLimit = limit
	}
	// GC 姿态只可能来自环境变量：全仓库没调过 SetGCPercent/SetMemoryLimit，而 go1.20 的 runtime/debug 没有读回接口。
	gcTuned := os.Getenv("GOGC")
	if gcTuned == "" {
		gcTuned = "default(100)"
	}
	diagnostics.Runtimef("up=%s heap=%s inuse=%s heapSys=%s idle=%s sys=%s nextGC=%s objs=%d totalAlloc=%s stackSys=%s | gc num=%d pause=%.2fms gogc=%s memlimit=%s | goroutines=%d | %s",
		time.Since(s.runtimeStart).Truncate(time.Second),
		diagnostics.HumanBytes(int64(stats.HeapAlloc)),
		diagnostics.HumanBytes(int64(stats.HeapInuse)),
		diagnostics.HumanBytes(int64(stats.HeapSys)),
		diagnostics.HumanBytes(int64(stats.HeapIdle)),
		diagnostics.HumanBytes(int64(stats.Sys)),
		diagnostics.HumanBytes(int64(stats.NextGC)),
		stats.HeapObjects,
		diagnostics.HumanBytes(int64(stats.TotalAlloc)),
		diagnostics.HumanBytes(int64(stats.StackSys)),
		stats.NumGC, pauseMS, gcTuned, memLimit,
		runtime.NumGoroutine(),
		attribution,
	)
	s.maybeWriteHeapProfile(stats.HeapAlloc)
}

const (
	// heapProfileTrigger 定在 128MB：这个量级以下靠归属日志就够说得清，而实测一次
	// 26165 行 × 169 列的查询会把 heap 从 60MB 直接抬到 406MB。
	heapProfileTrigger = 128 << 20
	// heapProfileMax 限定一次运行最多落几份堆画像：每份都要遍历整堆，百毫秒量级。
	heapProfileMax = 3
)

// maybeWriteHeapProfile 是采样器走的自动路径：只有开过 EnableHeapProfiles 的 Shell 才落盘。
// 落下来的画像按调用栈归类存活字节，用来回答归属日志对不上的那部分到底在哪。
func (s *Shell) maybeWriteHeapProfile(heap uint64) {
	if !s.heapProfilesOn.Load() {
		return
	}
	s.writeHeapProfileIfNeeded(heap)
}

// EnableHeapProfiles 打开堆画像的自动落盘。只有真正跑起来的程序该开：测试和
// cmd/themecheck 会造出一批 Shell，每个的采样器都会往用户目录丢文件。
func (s *Shell) EnableHeapProfiles() { s.heapProfilesOn.Store(true) }

// writeHeapProfileIfNeeded 判一次要不要落堆画像，越线且没封顶才落，返回路径（没落返回空串）。
// 每份画像要遍历整堆，所以越过阈值只落头一份，之后每要求 heap 再涨一半才落下一份，
// 一次运行封顶三份——免得一个大结果把整堆反复扫完。
func (s *Shell) writeHeapProfileIfNeeded(heap uint64) string {
	if heap < heapProfileTrigger || s.heapProfiles.Load() >= heapProfileMax {
		return ""
	}
	if last := s.heapProfileBytes.Load(); last > 0 && int64(heap) < last+last/2 {
		return ""
	}
	s.heapProfileBytes.Store(int64(heap))
	s.heapProfiles.Add(1)
	tag := fmt.Sprintf("up%ds-%dmb", int(time.Since(s.runtimeStart).Seconds()), heap>>20)
	path, err := diagnostics.WriteHeapProfile(tag)
	if err != nil {
		diagnostics.Runtimef("堆画像写入失败：%v", err)
		return ""
	}
	diagnostics.Runtimef("堆画像已落盘：%s（heap=%s，第%d/%d份）",
		path, diagnostics.HumanBytes(int64(heap)), s.heapProfiles.Load(), heapProfileMax)
	return path
}

// snapshotMemoryAttribution 每 2 秒在 UI 线程收一次各模块的存活字节归属。
// 必须在布局线程跑：模块的页签表和事件表只由布局线程保护，采样 goroutine 直接
// 读它们就是数据竞争。它只读不改状态，代价是 O(存活条目数) 的整数加法。
func (s *Shell) snapshotMemoryAttribution(now time.Time) {
	if !s.runtimeSnap.IsZero() && now.Sub(s.runtimeSnap) < runtimeSampleInterval {
		return
	}
	s.runtimeSnap = now
	var b strings.Builder
	fmt.Fprintf(&b, "活动=%s", moduleMetas[s.Active].label)
	for i, view := range s.views {
		reporter, ok := view.(MemoryView)
		if !ok {
			continue
		}
		fmt.Fprintf(&b, " | [%s] %s", moduleMetas[i].label, reporter.MemoryReport())
	}
	s.runtimeReport.Store(b.String())
}

// SetInvalidate wires the application window's redraw callback into views
// with background work so their async results render as soon as they finish.
func (s *Shell) SetInvalidate(fn func()) {
	s.invalidate = fn
	for i := range s.views {
		if v, ok := s.views[i].(interface{ SetInvalidate(func()) }); ok {
			v.SetInvalidate(fn)
		}
	}
	if s.queryView != nil {
		s.queryView.SetInvalidate(fn)
	}
}

// SetMaximized synchronizes the custom title-bar icon with the native window
// state, including maximize/restore gestures handled by Windows itself.
func (s *Shell) SetMaximized(maximized bool) {
	s.maximized = maximized
}

func (s *Shell) Shutdown(ctx context.Context) error {
	if s.runtimeStop != nil {
		s.runtimeStop()
	}
	done := make(chan struct{})
	go func() {
		s.runtimeWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	for _, view := range s.views {
		if shutdown, ok := view.(ShutdownView); ok {
			if err := shutdown.Shutdown(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Shell) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// 每帧将当前全局色板同步到 material 调色板，主题切换后立即生效。
	theme.SyncMaterial(th.Theme)
	// 根上下文是全仓库唯一拿到窗口尺寸的地方（app.NewContext 把约束设成窗口像素），
	// 覆盖层组件要靠它限制自身高度。
	if gtx.Constraints.Max.Y > 0 {
		th.Viewport = gtx.Constraints.Max
	}
	// 密度只压缩间距、不缩放字号，详见 theme.ScaleMetrics：把 0.92 乘进 PxPerSp 会让
	// 整条字号阶梯集体掉一档，实测每字墨量少 15%~20%，正是「界面发虚」的来源。
	gtx.Metric = theme.ScaleMetrics(gtx.Metric)
	s.snapshotMemoryAttribution(gtx.Now)
	// 所有导航点击必须先于布局处理，避免同帧内旧/新激活背景同时绘制。
	if !s.confirmExit {
		for i := range s.navClicks {
			if s.navClicks[i].Clicked(gtx) {
				s.Active = ModuleID(i)
				// 切页即作废限流时钟：在别的模块里度过的这几秒，不该让工作台
				// 继续挂着上一趟的旧数据。
				s.benchAt = time.Time{}
			}
		}
	}
	s.syncWorkbench(gtx.Now, false)

	base := func(gtx gio.Context) gio.Dimensions {
		return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutTitleBar(gtx, th) }),
				gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return s.layoutBody(gtx, th) }),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutStatusBar(gtx, th) }),
			)
		})
	}
	if !s.confirmExit {
		s.confirmExitModal.Visible = false
		return base(gtx)
	}
	s.confirmExitModal.Visible = true
	return gio.Stack{}.Layout(gtx,
		gio.Expanded(func(gtx gio.Context) gio.Dimensions {
			return base(gtx.Disabled())
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return s.confirmExitModal.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return s.layoutExitConfirm(gtx, th)
			})
		}),
	)
}

// ---------- 顶部标题栏 (40dp) ----------

func (s *Shell) layoutTitleBar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(theme.TitleBarHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				// 仅左侧标题区参与系统窗口拖动，避免与右侧窗口按钮冲突。
				return s.deco.LayoutMove(gtx, func(gtx gio.Context) gio.Dimensions {
					// 水平保持左对齐，仅在标题栏高度内做真正的垂直居中。
					return components.VCenterLeft(gtx, func(gtx gio.Context) gio.Dimensions {
						return s.layoutTitle(gtx, th)
					})
				})
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutWindowControls(gtx, th) }),
		)
	})
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, dims.Size.Y-1, dims.Size.X, dims.Size.Y))
	return dims
}

func (s *Shell) layoutTitle(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.IconText(
			gtx, th,
			icons.IconLogo, unit.Dp(16), theme.ColorPrimary,
			"DB & Ops Studio - ["+moduleMetas[s.Active].title+"]", unit.Sp(12), theme.ColorOnSurface,
			unit.Dp(8),
		)
	})
}

func (s *Shell) layoutWindowControls(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutWindowButton(gtx, th, &s.minClick, "min") }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			kind := "max"
			if s.maximized {
				kind = "unmax"
			}
			return s.layoutWindowButton(gtx, th, &s.maxClick, kind)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutWindowButton(gtx, th, &s.closeClick, "close") }),
	)
}

func (s *Shell) layoutWindowButton(gtx gio.Context, th *theme.Theme, btn *widget.Clickable, kind string) gio.Dimensions {
	if btn.Clicked(gtx) && s.OnWindowAction != nil {
		switch kind {
		case "max", "unmax":
			if s.maximized {
				s.maximized = false
				s.OnWindowAction("unmax")
			} else {
				s.maximized = true
				s.OnWindowAction("max")
			}
		case "min", "close":
			if kind == "close" {
				if s.confirmExit {
					break
				}
				if s.confirmExitEnabled != nil && s.confirmExitEnabled() {
					s.confirmExit = true
					if s.invalidate != nil {
						s.invalidate()
					}
					break
				}
			}
			s.OnWindowAction(kind)
		}
	}
	return btn.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		width, height := gtx.Dp(44), gtx.Dp(theme.TitleBarHeight)
		gtx.Constraints.Min = image.Pt(width, height)
		gtx.Constraints.Max = gtx.Constraints.Min

		hovered := btn.Hovered()
		iconCol := theme.ColorOnSurfaceVariant
		bg := color.NRGBA{}
		switch {
		case hovered && kind == "close":
			bg = color.NRGBA{R: 0xC4, G: 0x2B, B: 0x1C, A: 0xFF} // #C42B1C
			iconCol = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
		case hovered:
			bg = theme.ColorHoverControl
			iconCol = theme.ColorOnSurface
		}

		return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return drawWindowControlIcon(gtx, kind, iconCol)
			})
		})
	})
}

func (s *Shell) layoutExitConfirm(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(24), Right: unit.Dp(24), Top: unit.Dp(20), Bottom: unit.Dp(20)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, "确认退出")
					lbl.Color = theme.ColorOnSurface
					lbl.TextSize = unit.Sp(15)
					lbl.Font.Weight = font.SemiBold
					return lbl.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, "确定要关闭 DB & Ops Studio 吗？")
					lbl.Color = theme.ColorOnSurfaceVariant
					lbl.TextSize = unit.Sp(12)
					return lbl.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Height: unit.Dp(18)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.confirmExitCancel.Layout(gtx, th) }),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.confirmExitOK.Layout(gtx, th) }),
					)
				}),
			)
		})
	})
}

func drawWindowControlIcon(gtx gio.Context, kind string, col color.NRGBA) gio.Dimensions {
	icon := icons.IconWindowMinimize
	switch kind {
	case "max":
		icon = icons.IconWindowMaximize
	case "unmax":
		icon = icons.IconWindowRestore
	case "close":
		icon = icons.IconWindowClose
	}
	return icons.Draw(gtx, icon, col, unit.Dp(16))
}

// ---------- 主体：52dp 导航栏 + 工作区 ----------

func (s *Shell) layoutBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavRail(gtx, th) }),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return s.layoutWorkspace(gtx, th) }),
	)
}

func (s *Shell) layoutNavRail(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(theme.NavRailWidth)
	gtx.Constraints.Max.X = gtx.Constraints.Min.X
	dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Top: unit.Dp(theme.Pad8), Bottom: unit.Dp(theme.Pad8)}.Layout(gtx,
			func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical, Spacing: gio.SpaceBetween}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return s.layoutNavGroup(gtx, th, ModuleHome, ModuleMSSQL, ModuleOracle,
							ModuleQuery, ModuleAPI, ModuleSSH, ModuleFormat)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return s.layoutNavGroup(gtx, th, ModuleSettings)
					}),
				)
			})
	})
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(dims.Size.X-1, 0, dims.Size.X, dims.Size.Y))
	return dims
}

// layoutNavGroup 纵向排列一组导航项，项间距 6dp（原型 space-y-1.5）。
func (s *Shell) layoutNavGroup(gtx gio.Context, th *theme.Theme, ids ...ModuleID) gio.Dimensions {
	children := make([]gio.FlexChild, 0, len(ids)*2)
	for i, id := range ids {
		moduleID := id
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return s.layoutNavItem(gtx, th, moduleID)
		}))
		if i != len(ids)-1 {
			children = append(children, gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout))
		}
	}
	return gio.Flex{Axis: gio.Vertical, Alignment: gio.Middle}.Layout(gtx, children...)
}

// layoutNavItem 单个导航项：40x40 图标+文字方块，激活项带品牌底色与 30% 品牌描边。
func (s *Shell) layoutNavItem(gtx gio.Context, th *theme.Theme, id ModuleID) gio.Dimensions {
	meta := moduleMetas[id]
	btn := &s.navClicks[id]
	return btn.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		size := gtx.Dp(theme.NavItemSize)
		gtx.Constraints.Min = image.Pt(size, size)
		gtx.Constraints.Max = gtx.Constraints.Min

		active := s.Active == id
		fg := theme.ColorOutline
		switch {
		case active:
			fg = theme.ColorOnPrimaryContainer
		case btn.Hovered():
			fg = theme.ColorOnSurface
		}

		content := func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical, Alignment: gio.Middle}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return icons.Draw(gtx, meta.icon, fg, unit.Dp(theme.NavIconSize))
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(2)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, meta.label)
						lbl.TextSize = theme.FontNavLabel
						lbl.MaxLines = 1
						lbl.Color = fg
						return lbl.Layout(gtx)
					}),
				)
			})
		}

		radius := gtx.Dp(theme.RadiusSm)
		switch {
		case active:
			return components.RoundedBordered(gtx, theme.ColorPrimarySubtle, theme.ColorPrimaryBorder, radius, content)
		case btn.Hovered():
			// 导航条底色是 SurfaceContainerLow，SurfaceContainer 在浅色板与它只差
			// 14/10/9 个通道，鼠标划过近乎看不见；与列表行、标题栏按钮统一走 HoverControl。
			return components.RoundedBackground(gtx, theme.ColorHoverControl, radius, content)
		default:
			return content(gtx)
		}
	})
}

func (s *Shell) layoutWorkspace(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return s.layoutActiveModule(gtx, th)
}

func (s *Shell) layoutActiveModule(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return s.views[s.Active].Layout(gtx, th)
}

// ---------- 底部状态栏 (24dp) ----------

func (s *Shell) layoutStatusBar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(theme.StatusBarHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		// components.VCenterLeft 保留整条 24dp 高度（gio.Center 会把背景压到文字高度），
		// 同时把文字垂直居中。
		return components.VCenterLeft(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(theme.Pad12), Right: unit.Dp(theme.Pad12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return s.layoutStatusBarRow(gtx, th)
			})
		})
	})
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, 0, dims.Size.X, 1))
	return dims
}

// layoutStatusBarRow 布局状态栏内容行：左侧状态占满剩余宽度，右侧运行信息贴右边缘。
func (s *Shell) layoutStatusBarRow(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return layoutBarRow(gtx,
		func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, s.activeStatusText())
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = theme.FontLabel
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		},
		func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, s.runtimeInfoText(gtx.Now))
			lbl.Color = theme.ColorOutline
			lbl.TextSize = theme.FontLabel
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		},
	)
}

// layoutBarRow 左侧占满剩余宽度、右侧固定宽度的通用状态行布局。
// Rigid 右项先于 Flexed 左项测量（Gio Flex 语义），右侧保持自然宽度。
func layoutBarRow(gtx gio.Context, left, right gio.Widget) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Flexed(1, left),
		gio.Rigid(right),
	)
}

// StatusProvider 由模块可选实现：向底部状态栏提供实时状态文本。
// 未实现或返回空串时，回退到 moduleMetas 中的默认描述。
type StatusProvider interface {
	StatusText() string
}

func (s *Shell) activeStatusText() string {
	if sp, ok := s.views[s.Active].(StatusProvider); ok {
		if t := strings.TrimSpace(sp.StatusText()); t != "" {
			return t
		}
	}
	return moduleMetas[s.Active].status
}

// runtimeInfoText 右侧运行信息：应用版本 / 平台 / 实测内存。
// 2 秒节流刷新，避免每帧 ReadMemStats 触发 STW。
func (s *Shell) runtimeInfoText(now time.Time) string {
	if s.runtimeInfo == "" || now.Sub(s.runtimeAt) >= 2*time.Second {
		s.runtimeInfo = fmt.Sprintf("版本 %s | %s/%s | 内存 %.1f MB",
			version.Current,
			runtime.GOOS, runtime.GOARCH,
			float64(s.runtimeMem.Load())/(1024*1024))
		s.runtimeAt = now
	}
	return s.runtimeInfo
}
