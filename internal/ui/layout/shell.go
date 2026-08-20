package layout

import (
	"image"
	"image/color"

	"gioui.org/f32"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/modules/api_client"
	"db_ops_studio/internal/modules/mssql_profiler"
	"db_ops_studio/internal/modules/oracle_profiler"
	"db_ops_studio/internal/modules/settings"
	"db_ops_studio/internal/modules/sql_query"
	"db_ops_studio/internal/modules/ssh_terminal"

	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// ModuleID 是 6 大核心模块的路由 ID。
type ModuleID uint8

const (
	ModuleMSSQL ModuleID = iota
	ModuleOracle
	ModuleQuery
	ModuleAPI
	ModuleSSH
	ModuleSettings
)

type moduleMeta struct {
	label  string
	title  string
	icon   string
	status string
}

var moduleMetas = [...]moduleMeta{
	{label: "SQL跟踪", title: "SQL Server 实时跟踪", icon: icons.IconNavTrace, status: "已捕获 1,420 条事件 | 绑定连接: 生产-ERP主库"},
	{label: "Oracle", title: "Oracle 性能与会话跟踪", icon: icons.IconNavOracle, status: "会话总数: 48 (活动: 3) | 绑定连接: 核心-账务库"},
	{label: "SQL查询", title: "SQL 查询与分析器", icon: icons.IconNavQuery, status: "就绪 | 绑定数据源: 生产-ERP主库 (MSSQL) | 方言: T-SQL"},
	{label: "API调试", title: "REST API 接口调试", icon: icons.IconNavApi, status: "环境: PROD_GATEWAY | 响应就绪"},
	{label: "SSH终端", title: "SSH 远程终端 & SFTP", icon: icons.IconNavSsh, status: "连接正常 | 绑定主机: 生产-Node01 | 延迟: 2ms"},
	{label: "设置配置", title: "全局连接与凭据配置中心", icon: icons.IconNavSettings, status: "配置中心 | 凭据存储状态: 本地加密已生效 (AES-GCM)"},
}

// Shell 是应用主窗口骨架：标题栏 + 64px 导航栏 + 模块工作区 + 底部状态栏。
type Shell struct {
	Active ModuleID

	views     [6]ModuleView
	queryView *sql_query.View

	// OnWindowAction 由 main 注入 app.Window.Perform 动作。
	OnWindowAction func(kind string)

	maximized bool

	// deco 提供标题栏拖动 (ActionMove) 支持。
	deco widget.Decorations

	navClicks          [6]widget.Clickable
	minClick, maxClick widget.Clickable
	closeClick         widget.Clickable
}

// NewShell 创建主窗口骨架，默认激活 SQL Server 跟踪模块。
func NewShell() *Shell {
	queryView := sql_query.NewView()
	return &Shell{
		Active:    ModuleMSSQL,
		queryView: queryView,
		views: [6]ModuleView{
			mssql_profiler.NewView(),
			oracle_profiler.NewView(),
			queryView,
			api_client.NewView(),
			ssh_terminal.NewView(),
			settings.NewView(),
		},
	}
}

// SetInvalidate wires the application window's redraw callback into the SQL
// query view so background metadata loads render as soon as they finish.
func (s *Shell) SetInvalidate(fn func()) {
	if s.queryView != nil {
		s.queryView.SetInvalidate(fn)
	}
}

func (s *Shell) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// 所有导航点击必须先于布局处理，避免同帧内旧/新激活背景同时绘制。
	for i := range s.navClicks {
		if s.navClicks[i].Clicked(gtx) {
			s.Active = ModuleID(i)
		}
	}

	return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutTitleBar(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return s.layoutBody(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutStatusBar(gtx, th) }),
		)
	})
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
			"DB & Ops Studio 2026 - ["+moduleMetas[s.Active].title+"]", unit.Sp(12), theme.ColorOnSurface,
			unit.Dp(8),
		)
	})
}

func (s *Shell) layoutWindowControls(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutWindowButton(gtx, th, &s.minClick, "min") }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutWindowButton(gtx, th, &s.maxClick, "max") }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutWindowButton(gtx, th, &s.closeClick, "close") }),
	)
}

func (s *Shell) layoutWindowButton(gtx gio.Context, th *theme.Theme, btn *widget.Clickable, kind string) gio.Dimensions {
	if btn.Clicked(gtx) && s.OnWindowAction != nil {
		switch kind {
		case "max":
			if s.maximized {
				s.maximized = false
				s.OnWindowAction("unmax")
			} else {
				s.maximized = true
				s.OnWindowAction("max")
			}
		case "min", "close":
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
			bg = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x14} // rgba(255,255,255,0.08)
			iconCol = theme.ColorOnSurface
		}

		return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return drawWindowControlIcon(gtx, kind, iconCol)
			})
		})
	})
}

func drawWindowControlIcon(gtx gio.Context, kind string, col color.NRGBA) gio.Dimensions {
	size := gtx.Dp(10)
	scale := float32(size) / 10.0
	// 三个窗口控制图标统一使用 0.4 细描边，保证视觉粗细一致。
	strokeWidth := float32(0.4)

	var p clip.Path
	p.Begin(gtx.Ops)
	switch kind {
	case "min":
		p.MoveTo(f32.Pt(0, 5*scale))
		p.LineTo(f32.Pt(10*scale, 5*scale))
	case "max":
		p.MoveTo(f32.Pt(1*scale, 1*scale))
		p.LineTo(f32.Pt(9*scale, 1*scale))
		p.LineTo(f32.Pt(9*scale, 9*scale))
		p.LineTo(f32.Pt(1*scale, 9*scale))
		p.Close()
		p.MoveTo(f32.Pt(2*scale, 2*scale))
		p.LineTo(f32.Pt(8*scale, 2*scale))
		p.LineTo(f32.Pt(8*scale, 8*scale))
		p.LineTo(f32.Pt(2*scale, 8*scale))
		p.Close()
	case "close":
		p.MoveTo(f32.Pt(1*scale, 0))
		p.LineTo(f32.Pt(0, 1*scale))
		p.LineTo(f32.Pt(4*scale, 5*scale))
		p.LineTo(f32.Pt(0, 9*scale))
		p.LineTo(f32.Pt(1*scale, 10*scale))
		p.LineTo(f32.Pt(5*scale, 6*scale))
		p.LineTo(f32.Pt(9*scale, 10*scale))
		p.LineTo(f32.Pt(10*scale, 9*scale))
		p.LineTo(f32.Pt(6*scale, 5*scale))
		p.LineTo(f32.Pt(10*scale, 1*scale))
		p.LineTo(f32.Pt(9*scale, 0))
		p.LineTo(f32.Pt(5*scale, 4*scale))
		p.Close()
	}
	defer clip.Stroke{Path: p.End(), Width: strokeWidth * scale}.Op().Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, col)

	return gio.Dimensions{Size: image.Pt(gtx.Dp(10), gtx.Dp(10))}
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
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleMSSQL) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleOracle) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleQuery) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleAPI) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return s.layoutNavItem(gtx, th, ModuleSSH) }),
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
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, moduleMetas[s.Active].status)
						lbl.Color = theme.ColorOutline
						lbl.TextSize = unit.Sp(11)
						return lbl.Layout(gtx)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, "纯 Go 编译 (Gio 渲染引擎) | Windows 7 原生 D3D11 硬件加速 | 内存: 22.4 MB")
						lbl.Color = theme.ColorOutline
						lbl.TextSize = unit.Sp(11)
						return lbl.Layout(gtx)
					}),
				)
			})
		})
	})
}
