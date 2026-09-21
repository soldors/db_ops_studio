// Package home implements the dashboard entry page.
package home

import (
	"fmt"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// View is the dashboard. Navigation remains owned by layout.Shell.
type View struct {
	OnNewQuery         func()
	OnOpenQueryProfile func(string)
	OnGoSSH            func()
	OnGoAPI            func()
	OnGoSettings       func()
	OnGoTrace          func()
	OnGoFormat         func()

	newConnection *components.Button
	newQueryBtn   *components.IconButton
	sshBtn        *components.IconButton
	settingsBtn   *components.IconButton
	newQuery      *components.Button
	trace         *components.Button
	format        *components.Button
	quickClicks   [3]widget.Clickable
	invalidate    func()
}

func NewView() *View {
	v := &View{
		newConnection: components.NewButton("新建连接", icons.IconPlus, components.ButtonTonal),
		newQueryBtn:   components.NewIconButton(icons.IconPlus, "新建查询"),
		sshBtn:        components.NewIconButton(icons.IconNavSsh, "SSH 终端"),
		settingsBtn:   components.NewIconButton(icons.IconNavSettings, "设置中心"),
		newQuery:      components.NewButton("新建 SQL 查询", icons.IconPlus, components.ButtonFilled),
		trace:         components.NewButton("启动抓包跟踪", icons.IconNavTrace, components.ButtonTonal),
		format:        components.NewButton("文本 / JSON 格式化", icons.IconCode, components.ButtonTonal),
	}
	v.newConnection.OnClick = func() {
		if v.OnGoSettings != nil {
			v.OnGoSettings()
		}
	}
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
	v.newQuery.OnClick = func() {
		if v.OnNewQuery != nil {
			v.OnNewQuery()
		}
	}
	v.trace.OnClick = func() {
		if v.OnGoTrace != nil {
			v.OnGoTrace()
		}
	}
	v.format.OnClick = func() {
		if v.OnGoFormat != nil {
			v.OnGoFormat()
		}
	}
	return v
}

func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

func (v *View) StatusText() string {
	profiles := config.LoadProfiles()
	if len(profiles) == 0 {
		return "工作台 | 尚未配置资产，前往设置中心添加"
	}
	return fmt.Sprintf("工作台 | 连接资产 %d 个 · 已连接会话 0 个", len(profiles))
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTitle(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Top: theme.Pad16, Bottom: theme.Pad16, Left: theme.Pad16, Right: theme.Pad16}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutMetrics(gtx, th) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(16)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutMainPanels(gtx, th) }),
						gio.Rigid(gio.Spacer{Height: unit.Dp(16)}.Layout),
						gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutHistory(gtx, th) }),
					)
				})
			}),
		)
	})
}

// layoutTitle 是原型工作台顶栏：border-b bg-darkops-surface p-3。
func (v *View) layoutTitle(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Band(gtx, theme.ToolbarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.IconText(gtx, th, icons.IconHome, unit.Dp(15), theme.ColorPrimary, "工作台", unit.Sp(13.5), theme.ColorOnSurface, unit.Dp(8))
			}),
			gio.Rigid(gio.Spacer{Width: unit.Dp(16)}.Layout),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				lbl := material.Body1(th.Theme, "从常用功能一键开始，或前往各功能模块")
				lbl.Color = theme.ColorOutline
				lbl.TextSize = theme.FontLabel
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
}

func (v *View) layoutMetrics(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	setMinHeight(&gtx, gtx.Dp(84))
	profiles := config.LoadProfiles()
	drivers := map[config.ProfileType]bool{}
	for _, p := range profiles {
		drivers[p.Type] = true
	}
	items := []struct{ icon, label, value string }{{icons.IconDatabase, "连接资产", fmt.Sprintf("%d", len(profiles))}, {icons.IconNetwork, "已连接会话", "0"}, {icons.IconCode, "驱动类型", fmt.Sprintf("%d", len(drivers))}}
	children := make([]gio.FlexChild, 0, len(items)*2)
	for i, item := range items {
		item := item
		children = append(children, gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.metricCard(gtx, th, item.icon, item.label, item.value) }))
		if i < len(items)-1 {
			children = append(children, gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout))
		}
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, children...)
}

// metricCard 对应原型 KPI 卡：bg-darkops-card rounded-lg p-2.5，
// 上方 10.5sp 弱色标签、下方 20sp 粗体数值。
func (v *View) metricCard(gtx gio.Context, th *theme.Theme, icon, label, value string) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: theme.Pad10, Right: theme.Pad10, Top: theme.Pad10, Bottom: theme.Pad10}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return components.IconText(gtx, th, icon, unit.Dp(14), theme.ColorOutline, label, theme.FontLabel, theme.ColorOutline, unit.Dp(6))
				}),
				gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					lbl := material.H4(th.Theme, value)
					lbl.Color = theme.ColorOnSurface
					lbl.TextSize = theme.FontMetric
					return lbl.Layout(gtx)
				}))
		})
	})
}

func (v *View) layoutMainPanels(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	height := gtx.Dp(214)
	if gtx.Constraints.Max.Y > 0 && height > gtx.Constraints.Max.Y {
		height = gtx.Constraints.Max.Y
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Flexed(2, func(gtx gio.Context) gio.Dimensions {
			setFixedHeight(&gtx, height)
			return v.quickStart(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			setFixedHeight(&gtx, height)
			return v.commonActions(gtx, th)
		}),
	)
}

// panel 对应原型的分区卡：bg-darkops-surface border rounded-xl，
// 顶部 h-9 px-3 border-b 标题条，正文 p-3。
func (v *View) panel(gtx gio.Context, th *theme.Theme, icon, title string, body gio.Widget) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Band(gtx, theme.TabBarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					return components.IconText(gtx, th, icon, unit.Dp(14), theme.ColorPrimary, title, theme.FontSmall, theme.ColorOnSurface, unit.Dp(7))
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: theme.Pad12, Right: theme.Pad12, Top: theme.Pad12, Bottom: theme.Pad12}.Layout(gtx, body)
			}),
		)
	})
}

func (v *View) quickStart(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return v.panel(gtx, th, icons.IconSparkles, "快速开始", func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical, Spacing: gio.SpaceBetween}.Layout(gtx, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.quickItem(gtx, th, 0, icons.IconPlus, "新建 SQL 查询", "打开一个空白查询编辑器")
		}), gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.quickItem(gtx, th, 1, icons.IconNavTrace, "启动抓包跟踪", "监控 SQL Server 实时活动")
		}), gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.quickItem(gtx, th, 2, icons.IconCode, "文本 / JSON 格式化", "整理 SQL、JSON 或 XML 内容")
		}))
	})
}

func (v *View) quickItem(gtx gio.Context, th *theme.Theme, index int, icon, title, subtitle string) gio.Dimensions {
	click := &v.quickClicks[index]
	if click.Clicked(gtx) {
		switch index {
		case 0:
			if v.OnNewQuery != nil {
				v.OnNewQuery()
			}
		case 1:
			if v.OnGoTrace != nil {
				v.OnGoTrace()
			}
		case 2:
			if v.OnGoFormat != nil {
				v.OnGoFormat()
			}
		}
	}
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		// 快捷入口是「一次性动作」而不是有当前值的选项，所以没有选中档，只有悬停档；
		// 底色沿用卡片档，悬停换成列表行同一个 HoverControl。
		bg := theme.ColorSurfaceContainer
		if click.Hovered() {
			bg = theme.ColorHoverControl
		}
		return components.RoundedBackground(gtx, bg, gtx.Dp(6), func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(9), Bottom: unit.Dp(9)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, gio.Rigid(func(gtx gio.Context) gio.Dimensions { return icons.Draw(gtx, icon, theme.ColorPrimary, unit.Dp(17)) }), gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout), gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, title)
						lbl.Color = theme.ColorOnSurface
						lbl.TextSize = unit.Sp(11.5)
						return lbl.Layout(gtx)
					}), gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, subtitle)
						lbl.Color = theme.ColorOutline
						lbl.TextSize = unit.Sp(9.5)
						return lbl.Layout(gtx)
					}))
				}))
			})
		})
	})
}

func (v *View) commonActions(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return v.panel(gtx, th, icons.IconZap, "常用操作", func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical, Spacing: gio.SpaceBetween}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.newConnection.Layout(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.newQuery.Layout(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.trace.Layout(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.format.Layout(gtx, th) }),
		)
	})
}

func setMinHeight(gtx *gio.Context, height int) {
	if gtx.Constraints.Max.Y > 0 && height > gtx.Constraints.Max.Y {
		height = gtx.Constraints.Max.Y
	}
	gtx.Constraints.Min.Y = height
}

func setFixedHeight(gtx *gio.Context, height int) {
	setMinHeight(gtx, height)
	gtx.Constraints.Max.Y = height
}

func (v *View) layoutHistory(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return v.panel(gtx, th, icons.IconFile, "历史查询", func(gtx gio.Context) gio.Dimensions {
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "暂无近期慢 SQL / 异常记录")
			lbl.Color = theme.ColorOutline
			lbl.TextSize = unit.Sp(11)
			return lbl.Layout(gtx)
		})
	})
}
