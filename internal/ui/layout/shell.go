package layout

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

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

// Shell 是应用主窗口骨架：标题栏 + 64px 导航栏 + 模块工作区 + 底部状态栏。
type Shell struct {
	Active ModuleID

	views     [8]ModuleView
	queryView *sql_query.View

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
}

// NewShell 创建主窗口骨架，默认激活工作台模块。
func NewShell() *Shell {
	queryView := sql_query.NewView()
	homeView := home.NewView()
	sshView := ssh_terminal.NewView()
	settingsView := settings.NewView()
	settingsView.SetSSHDownloadPathChanged(sshView.SetDownloadPath)
	settingsView.SetSSHTerminalSettingsChanged(sshView.SetSSHTerminalSettings)
	s := &Shell{
		Active:            ModuleHome,
		queryView:         queryView,
		confirmExitCancel: components.NewButton("取消", "", components.ButtonTonal),
		confirmExitOK:     components.NewButton("退出程序", icons.IconWindowClose, components.ButtonFilled),
		views: [8]ModuleView{
			homeView,
			mssql_profiler.NewView(),
			oracle_profiler.NewView(),
			queryView,
			api_client.NewView(),
			sshView,
			format.NewView(),
			settingsView,
		},
	}
	s.confirmExitEnabled = settingsView.ConfirmOnExit
	s.runtimeCtx, s.runtimeStop = context.WithCancel(context.Background())
	s.runtimeWG.Add(1)
	go func() {
		defer s.runtimeWG.Done()
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			s.runtimeMem.Store(stats.HeapAlloc)
			select {
			case <-s.runtimeCtx.Done():
				return
			case <-ticker.C:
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
	homeView.OnGoAPI = func() { s.Active = ModuleAPI }
	homeView.OnGoSettings = func() { s.Active = ModuleSettings }
	homeView.OnGoTrace = func() { s.Active = ModuleMSSQL }
	homeView.OnGoFormat = func() { s.Active = ModuleFormat }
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
	scale := theme.CurrentUIScale() * theme.CurrentDensityFactor()
	if scale <= 0 {
		scale = 1
	}
	gtx.Metric.PxPerDp *= scale
	gtx.Metric.PxPerSp *= scale
	// 所有导航点击必须先于布局处理，避免同帧内旧/新激活背景同时绘制。
	if !s.confirmExit {
		for i := range s.navClicks {
			if s.navClicks[i].Clicked(gtx) {
				s.Active = ModuleID(i)
			}
		}
	}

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

// vCenterLeft 清除子项的高度约束后，按原始 bounds 将内容垂直居中；
// 水平方向不做任何偏移，保持左对齐。
func vCenterLeft(gtx gio.Context, w gio.Widget) gio.Dimensions {
	bounds := gtx.Constraints.Min
	childGtx := gtx
	childGtx.Constraints.Min.Y = 0

	macro := op.Record(gtx.Ops)
	dims := w(childGtx)
	call := macro.Stop()

	offY := (bounds.Y - dims.Size.Y) / 2
	if offY < 0 {
		offY = 0
	}
	if offY != 0 {
		defer op.Offset(image.Pt(0, offY)).Push(gtx.Ops).Pop()
	}
	call.Add(gtx.Ops)

	width := bounds.X
	if dims.Size.X > width {
		width = dims.Size.X
	}
	height := bounds.Y
	if dims.Size.Y > height {
		height = dims.Size.Y
	}
	return gio.Dimensions{Size: image.Pt(width, height), Baseline: dims.Baseline}
}

// ---------- 顶部标题栏 (36px) ----------

func (s *Shell) layoutTitleBar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(36)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				// 仅左侧标题区参与系统窗口拖动，避免与右侧窗口按钮冲突。
				return s.deco.LayoutMove(gtx, func(gtx gio.Context) gio.Dimensions {
					// 水平保持左对齐，仅在 36dp 高度内做真正的垂直居中。
					return vCenterLeft(gtx, func(gtx gio.Context) gio.Dimensions {
						return s.layoutTitle(gtx, th)
					})
				})
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutWindowControls(gtx, th) }),
		)
	})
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
		width, height := gtx.Dp(44), gtx.Dp(36)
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

// ---------- 主体：64px 导航栏 + 工作区 ----------

func (s *Shell) layoutBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavRail(gtx, th) }),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return s.layoutWorkspace(gtx, th) }),
	)
}

func (s *Shell) layoutNavRail(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(64)
	gtx.Constraints.Max.X = gtx.Constraints.Min.X
	return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical, Spacing: gio.SpaceBetween}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Top: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Vertical, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleHome) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleMSSQL) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleOracle) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleQuery) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleAPI) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleSSH) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleFormat) }),
					)
				})
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return s.layoutNavItem(gtx, th, ModuleSettings)
				})
			}),
		)
	})
}

func (s *Shell) layoutNavItem(gtx gio.Context, th *theme.Theme, id ModuleID) gio.Dimensions {
	meta := moduleMetas[id]
	btn := &s.navClicks[id]
	return btn.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		// 每个导航项固定 64dp 宽；gio.Center 负责整组居中，避免文字左偏。
		gtx.Constraints.Min.X = gtx.Dp(64)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavPill(gtx, th, id, meta) }),
				gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, meta.label)
					lbl.TextSize = unit.Sp(10.5)
					lbl.MaxLines = 1
					if s.Active == id {
						lbl.Color = theme.ColorOnSurface
					} else {
						lbl.Color = theme.ColorOnSurfaceVariant
					}
					return lbl.Layout(gtx)
				}),
			)
		})
	})
}

func (s *Shell) layoutNavPill(gtx gio.Context, th *theme.Theme, id ModuleID, meta moduleMeta) gio.Dimensions {
	width, height := gtx.Dp(48), gtx.Dp(28)
	gtx.Constraints.Min = image.Pt(width, height)
	gtx.Constraints.Max = gtx.Constraints.Min

	draw := func(gtx gio.Context) gio.Dimensions {
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			if s.Active == id {
				return icons.Draw(gtx, meta.icon, theme.ColorOnPrimaryContainer, unit.Dp(18))
			}
			return icons.Draw(gtx, meta.icon, theme.ColorOnSurfaceVariant, unit.Dp(18))
		})
	}

	if s.Active == id {
		// 与原型 .nav-item.active .nav-pill 一致：仅图标 pill 带背景。
		return components.RoundedBackground(gtx, theme.ColorPrimaryContainer, gtx.Dp(14), draw)
	}
	return draw(gtx)
}

func (s *Shell) layoutWorkspace(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Inset{Top: unit.Dp(12), Right: unit.Dp(16), Bottom: unit.Dp(10), Left: unit.Dp(16)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return s.layoutActiveModule(gtx, th)
	})
}

func (s *Shell) layoutActiveModule(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return s.views[s.Active].Layout(gtx, th)
}

// ---------- 底部状态栏 (26px) ----------

func (s *Shell) layoutStatusBar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(26)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return s.layoutStatusBarRow(gtx, th)
			})
		})
	})
}

// layoutStatusBarRow 布局状态栏内容行。左侧状态占满剩余宽度：外层 gio.Center
// 会清空 Min.X，而 Flex 的 SpaceBetween 依赖 mainMin 计算间距（恒为 0），
// 两个 Rigid 子项会粘在中间，因此用 layoutBarRow 的 Flexed(1) 结构把右侧
// 运行信息推到最右。
func (s *Shell) layoutStatusBarRow(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return layoutBarRow(gtx,
		func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, s.activeStatusText())
			lbl.Color = theme.ColorOutline
			lbl.TextSize = unit.Sp(11)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		},
		func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, s.runtimeInfoText(gtx.Now))
			lbl.Color = theme.ColorOutline
			lbl.TextSize = unit.Sp(11)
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
