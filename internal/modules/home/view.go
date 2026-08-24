// Package home 实现工作台首页：快捷入口 + 连接资产卡片 + 空状态引导。
// 目标是把「启动 → 第一次干活」压缩到一次点击。
package home

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// View 是工作台首页视图。回调由 Shell 注入，用于跨模块导航。
type View struct {
	// OnNewQuery 切到 SQL 查询模块并新建空白页签。
	OnNewQuery func()
	// OnOpenQueryProfile 切到 SQL 查询模块并打开绑定指定资产的页签。
	OnOpenQueryProfile func(profileName string)
	// OnGoSSH / OnGoAPI / OnGoSettings 切换到对应模块。
	OnGoSSH      func()
	OnGoAPI      func()
	OnGoSettings func()

	newQueryBtn *components.IconButton
	sshBtn      *components.IconButton
	settingsBtn *components.IconButton

	cardClicks map[string]*widget.Clickable
	favClicks  map[string]*widget.Clickable
	favs       config.AppSettings // 收藏状态缓存：避免每帧每卡片读盘
	invalidate func()
}

// NewView 创建工作台视图。
func NewView() *View {
	v := &View{
		cardClicks: make(map[string]*widget.Clickable),
		favClicks:  make(map[string]*widget.Clickable),
	}
	v.newQueryBtn = components.NewIconButton(icons.IconPlus, "新建查询")
	v.sshBtn = components.NewIconButton(icons.IconNavSsh, "SSH 终端")
	v.settingsBtn = components.NewIconButton(icons.IconNavSettings, "设置中心")
	v.newQueryBtn.OnClick = func() {
		if v.OnNewQuery != nil {
			v.OnNewQuery()
		}
	}
	v.sshBtn.OnClick = func() {
		if v.OnGoSSH != nil {
			v.OnGoSSH()
		}
	}
	v.settingsBtn.OnClick = func() {
		if v.OnGoSettings != nil {
			v.OnGoSettings()
		}
	}
	// 首帧加载一次收藏状态；此后仅在切换收藏时刷新缓存。
	v.favs = config.LoadAppSettings()
	return v
}

// SetInvalidate 注入重绘回调（收藏切换后立即刷新）。
func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

// StatusText 底部状态栏实时状态：资产与收藏数量。
func (v *View) StatusText() string {
	total := len(config.LoadProfiles())
	if total == 0 {
		return "工作台 | 尚未配置资产，前往设置中心添加"
	}
	fav := len(v.favs.Favorites)
	if fav > 0 {
		return fmt.Sprintf("工作台 | 资产 %d 个 · 收藏 %d 个", total, fav)
	}
	return fmt.Sprintf("工作台 | 资产 %d 个", total)
}

// Layout 渲染工作台。
func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Top: unit.Dp(4), Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutHeader(gtx, th) }),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutCardsArea(gtx, th) }),
			)
		})
	})
}

// ---------- 顶部：标题 + 快捷操作 ----------

func (v *View) layoutHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return components.IconText(gtx, th,
						icons.IconHome, unit.Dp(15), theme.ColorPrimary,
						"工作台", unit.Sp(13.5), theme.ColorOnSurface,
						unit.Dp(8),
					)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(16)}.Layout),
				gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, "从常用资产一键开始，或前往各功能模块")
					lbl.Color = theme.ColorOutline
					lbl.TextSize = unit.Sp(10.5)
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.newQueryBtn.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sshBtn.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.settingsBtn.Layout(gtx, th) }),
			)
		})
	})
}

// ---------- 连接卡片区域 ----------

const (
	homeCardWidth = 236 // dp
	homeCardGap   = 12  // dp
)

func (v *View) layoutCardsArea(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	profiles := config.LoadProfiles()
	if len(profiles) == 0 {
		return v.layoutEmptyState(gtx, th)
	}

	cols := homeColumns(gtx)
	rows := (len(profiles) + cols - 1) / cols

	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		children := make([]gio.FlexChild, 0, rows+2)
		children = append(children,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.sectionLabel(gtx, th, icons.IconDatabase, "全部连接")
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		)
		for r := 0; r < rows; r++ {
			start := r * cols
			end := start + cols
			if end > len(profiles) {
				end = len(profiles)
			}
			rowProfiles := profiles[start:end]
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.layoutCardRow(gtx, th, rowProfiles)
			}))
			if r != rows-1 {
				children = append(children, gio.Rigid(gio.Spacer{Height: unit.Dp(homeCardGap)}.Layout))
			}
		}
		_ = v.favs // 收藏分组在 P1 扩展（置顶排序）
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
	})
}

func (v *View) sectionLabel(gtx gio.Context, th *theme.Theme, icon string, text string) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return icons.Draw(gtx, icon, theme.ColorPrimary, unit.Dp(14))
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, text)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(11.5)
			return lbl.Layout(gtx)
		}),
	)
}

func (v *View) layoutCardRow(gtx gio.Context, th *theme.Theme, profiles []config.ConnectionProfile) gio.Dimensions {
	children := make([]gio.FlexChild, 0, len(profiles)*2)
	for i := range profiles {
		p := profiles[i]
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutConnectionCard(gtx, th, p)
		}))
		if i != len(profiles)-1 {
			children = append(children, gio.Rigid(gio.Spacer{Width: unit.Dp(homeCardGap)}.Layout))
		}
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, children...)
}

// layoutConnectionCard 单张资产卡：引擎图标 + 名称/副标题 + 收藏星标。
// 点击卡片按类型导航：MSSQL/Oracle → 查询模块；SSH → 终端；API → 调试器。
func (v *View) layoutConnectionCard(gtx gio.Context, th *theme.Theme, p config.ConnectionProfile) gio.Dimensions {
	click := v.cardClick(p.ID)
	icon, typeLabel := engineIcon(p.Type)

	width := gtx.Dp(homeCardWidth)
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width

	hovered := click.Hovered()
	bg := theme.ColorSurfaceContainerLow
	border := theme.ColorOutlineVariant
	if hovered {
		bg = theme.ColorSurfaceContainerHighest
		border = theme.ColorPrimary
	}

	if click.Clicked(gtx) {
		switch p.Type {
		case config.ProfileSSH:
			if v.OnGoSSH != nil {
				v.OnGoSSH()
			}
		case config.ProfileAPI:
			if v.OnGoAPI != nil {
				v.OnGoAPI()
			}
		default:
			if v.OnOpenQueryProfile != nil && p.Name != "" {
				v.OnOpenQueryProfile(p.Name)
			}
		}
	}

	return components.Card(gtx, bg, border, func(gtx gio.Context) gio.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(8), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				// 引擎图标 pill。
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					size := gtx.Dp(34)
					gtx.Constraints.Min = image.Pt(size, size)
					gtx.Constraints.Max = gtx.Constraints.Min
					return components.RoundedBackground(gtx, theme.ColorPrimaryContainer, gtx.Dp(9), func(gtx gio.Context) gio.Dimensions {
						return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return icons.Draw(gtx, icon, theme.ColorOnPrimaryContainer, unit.Dp(17))
						})
					})
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout),
				// 名称 + 副标题。
				gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							lbl := material.Body1(th.Theme, p.Name)
							lbl.Color = theme.ColorOnSurface
							lbl.TextSize = unit.Sp(12.5)
							lbl.MaxLines = 1
							return lbl.Layout(gtx)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(3)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							lbl := material.Body1(th.Theme, typeLabel+" · "+cardSubtitle(p))
							lbl.Color = theme.ColorOutline
							lbl.TextSize = unit.Sp(10)
							lbl.MaxLines = 1
							return lbl.Layout(gtx)
						}),
					)
				}),
				// 收藏星标。
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return v.layoutFavStar(gtx, th, p.ID)
				}),
			)
		})
	})
}

// layoutFavStar 收藏切换按钮：已收藏为高亮金星色，未收藏为暗色轮廓。
// 读取走 v.favs 缓存（每帧不读盘）；切换时写盘并刷新缓存。
func (v *View) layoutFavStar(gtx gio.Context, th *theme.Theme, profileID string) gio.Dimensions {
	click := v.favClick(profileID)
	faved := v.favs.IsFavorite(profileID)

	col := theme.ColorOutline
	if faved {
		col = theme.ColorPrimary
	}
	if hovered := click.Hovered(); hovered && !faved {
		col = theme.ColorOnSurfaceVariant
	}

	if click.Clicked(gtx) {
		v.favs = v.favs.ToggleFavorite(profileID)
		if err := config.SaveAppSettings(v.favs); err != nil {
			// 写盘失败时回读真实状态，避免界面与配置不一致。
			v.favs = config.LoadAppSettings()
		}
		if v.invalidate != nil {
			v.invalidate()
		}
	}

	size := gtx.Dp(26)
	gtx.Constraints.Min = image.Pt(size, size)
	gtx.Constraints.Max = gtx.Constraints.Min
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return icons.Draw(gtx, icons.IconStar, col, unit.Dp(15))
		})
	})
}

func (v *View) cardClick(id string) *widget.Clickable {
	c, ok := v.cardClicks[id]
	if !ok {
		c = &widget.Clickable{}
		v.cardClicks[id] = c
	}
	return c
}

func (v *View) favClick(id string) *widget.Clickable {
	c, ok := v.favClicks[id]
	if !ok {
		c = &widget.Clickable{}
		v.favClicks[id] = c
	}
	return c
}

func homeColumns(gtx gio.Context) int {
	avail := gtx.Constraints.Max.X
	cardW := gtx.Dp(homeCardWidth + homeCardGap)
	if cardW <= 0 {
		return 1
	}
	cols := avail / cardW
	if cols < 1 {
		cols = 1
	}
	return cols
}

func (v *View) layoutEmptyState(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
		return gio.Flex{Axis: gio.Vertical, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return icons.Draw(gtx, icons.IconDatabase, theme.ColorOutline, unit.Dp(44))
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				lbl := material.Body1(th.Theme, "还没有连接资产")
				lbl.Color = theme.ColorOnSurfaceVariant
				lbl.TextSize = unit.Sp(13)
				return lbl.Layout(gtx)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				lbl := material.Body1(th.Theme, "先在设置中心添加 MSSQL / Oracle / SSH 资产，再回到这里一键开始")
				lbl.Color = theme.ColorOutline
				lbl.TextSize = unit.Sp(10.5)
				lbl.MaxLines = 2
				return lbl.Layout(gtx)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(18)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				btn := components.NewButton("前往设置中心添加", icons.IconNavSettings, components.ButtonFilled)
				btn.OnClick = func() {
					if v.OnGoSettings != nil {
						v.OnGoSettings()
					}
				}
				return btn.Layout(gtx, th)
			}),
		)
	})
}

// engineIcon 返回资产类型对应的图标与显示名。
func engineIcon(t config.ProfileType) (string, string) {
	switch t {
	case config.ProfileOracle:
		return icons.IconNavOracle, "Oracle"
	case config.ProfileAPI:
		return icons.IconNavApi, "API"
	case config.ProfileSSH:
		return icons.IconNavSsh, "SSH"
	default:
		return icons.IconDatabase, "MSSQL"
	}
}

// cardSubtitle 组装卡片第二行：host[:port] · 库/服务。
func cardSubtitle(p config.ConnectionProfile) string {
	host := p.Host
	if host == "" {
		host = p.BaseURL
	}
	if p.Port > 0 && !strings.Contains(host, "://") {
		host = fmt.Sprintf("%s:%d", host, p.Port)
	}
	detail := p.Database
	if detail == "" && p.Type == config.ProfileOracle {
		detail = p.OracleService()
	}
	if detail != "" {
		return fmt.Sprintf("%s · %s", host, detail)
	}
	return host
}

var _ = op.Offset // 占位：保留 op 导入供后续浮层迭代使用
