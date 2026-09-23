// Package home implements the workbench (原型 view-bench): 全局态势、阻塞链、
// 纳管资产矩阵与本次会话事件流。Navigation remains owned by layout.Shell.
package home

import (
	"fmt"
	"image/color"
	"time"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// feedRows 是审计流一屏内画多少条。刻意不做内滚：外层已经整页滚动，再套一层
// 列表就是拿两个滚动区抢同一个滚轮（见 3.12 的嵌套滚动记录）。多出来的报数不报内容。
const feedRows = 6

// assetCols 是资产矩阵一行几张卡，对应原型 grid-cols-4。
const assetCols = 4

// View 是工作台。它只读别的模块交上来的快照，不持有任何采集器。
type View struct {
	OnNewQuery         func()
	OnOpenQueryProfile func(string)
	OnGoSSH            func()
	OnGoSettings       func()
	OnGoTrace          func()
	OnGoOracleTrace    func()
	OnGoFormat         func()
	// OnToggleFavorite 传资产 ID；收藏是「工作台置顶展示」的既有语义
	// （config.AppSettings.Favorites），不是这一屏新造的概念。
	OnToggleFavorite func(string)
	// OnReload 让 Shell 重算一次快照并回报结果。刻意不叫「巡检」：它不碰数据库，
	// 名字许诺了做不到的事就会变成假话。
	OnReload func()

	body       widget.List
	refresh    *components.Button
	manage     *components.Button
	goMSSQL    *components.IconButton
	goOracle   *components.IconButton
	launches   [4]*widget.Clickable
	assets     map[string]*assetActions
	snapshot   Snapshot
	reloadNote string
	invalidate func()
}

// assetActions 是一张卡上的收藏星与动作。按资产 ID 缓存而不是每帧新建：Clickable
// 的手势状态按地址配对，帧帧换地址就点不动（见 3.12 的 themeCard 教训）。
// 所以 OnClick 也在建好时一次写定，不在布局里逐帧改。
type assetActions struct {
	star     *widget.Clickable
	query    *components.Button
	trace    *components.Button
	terminal *components.Button
}

func NewView() *View {
	v := &View{
		assets: map[string]*assetActions{},
	}
	v.body.Axis = gio.Vertical
	v.refresh = components.NewButton("刷新", icons.IconRefresh, components.ButtonTonal)
	v.refresh.OnClick = v.reload
	v.manage = components.NewButton("管理全部资产", icons.IconNavSettings, components.ButtonTonal)
	v.manage.OnClick = func() {
		if v.OnGoSettings != nil {
			v.OnGoSettings()
		}
	}
	v.goMSSQL = components.NewIconButton(icons.IconNavTrace, "转至 SQL 跟踪")
	v.goMSSQL.OnClick = func() {
		if v.OnGoTrace != nil {
			v.OnGoTrace()
		}
	}
	v.goOracle = components.NewIconButton(icons.IconNavOracle, "进入 TNS 跟踪")
	v.goOracle.OnClick = func() {
		if v.OnGoOracleTrace != nil {
			v.OnGoOracleTrace()
		}
	}
	for i := range v.launches {
		v.launches[i] = &widget.Clickable{}
	}
	return v
}

func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

// SetSnapshot 收下 Shell 每帧（限流后）算好的一份只读快照。
func (v *View) SetSnapshot(s Snapshot) { v.snapshot = s }

// SnapshotForTest 给闸门读回当前快照；产品代码不读它。
func (v *View) SnapshotForTest() Snapshot { return v.snapshot }

func (v *View) StatusText() string {
	s := v.snapshot
	monitored, idle := healthCounts(s.Assets)
	if len(s.Assets) == 0 {
		return "工作台 | 尚未配置资产，前往设置中心添加"
	}
	return fmt.Sprintf("工作台 | 纳管资产 %d 个（监控中 %d · 未监控 %d）· 已连接会话 %d 个",
		len(s.Assets), monitored, idle, s.Sessions)
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return v.body.Layout(gtx, 1, func(gtx gio.Context, _ int) gio.Dimensions {
			return gio.Inset{Left: theme.Pad16, Right: theme.Pad16, Top: theme.Pad12, Bottom: theme.Pad16}.Layout(gtx,
				func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutPosture(gtx, th) }),
						gio.Rigid(gio.Spacer{Height: theme.Pad12}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutChains(gtx, th) }),
						gio.Rigid(gio.Spacer{Height: theme.Pad12}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutAssets(gtx, th) }),
						gio.Rigid(gio.Spacer{Height: theme.Pad12}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutLaunchAndFeed(gtx, th) }),
					)
				})
		})
	})
}

// reload 记一次刷新动作并留一句可核对的结果。
func (v *View) reload() {
	at := time.Now()
	v.reloadNote = "快照已刷新 " + at.Format("15:04:05")
	if v.OnReload != nil {
		v.OnReload()
	}
	if v.invalidate != nil {
		v.invalidate()
	}
}

// ---------------------------------------------------------------------------
// ① 全局态势栏
// ---------------------------------------------------------------------------

func (v *View) layoutPosture(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return v.panel(gtx, th, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: theme.Pad12, Right: theme.Pad12, Top: theme.Pad10, Bottom: theme.Pad10}.Layout(gtx,
			func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutPills(gtx, th) }),
					gio.Rigid(gio.Spacer{Height: theme.Pad10}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutMetrics(gtx, th) }),
				)
			})
	})
}

func (v *View) layoutPills(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	s := v.snapshot
	monitored, idle := healthCounts(s.Assets)
	favorites := 0
	for _, a := range s.Assets {
		if a.Favorite {
			favorites++
		}
	}
	pills := []components.Badge{
		{Text: fmt.Sprintf("%d 监控中", monitored), Kind: components.BadgeSuccess},
		{Text: fmt.Sprintf("%d 未监控", idle), Kind: components.BadgeNone},
		{Text: fmt.Sprintf("%d 终端会话", s.Sessions), Kind: components.BadgeInfo},
	}
	children := make([]gio.FlexChild, 0, len(pills)*2+4)
	children = append(children,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.IconText(gtx, th, icons.IconServer, unit.Dp(15), theme.ColorPrimary,
				"纳管态势", theme.FontLabel, theme.ColorOnSurface, unit.Dp(7))
		}),
		gio.Rigid(gio.Spacer{Width: theme.Pad12}.Layout),
	)
	for i, pill := range pills {
		i, pill := i, pill
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions { return pill.Layout(gtx, th) }))
		if i < len(pills)-1 {
			children = append(children, gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout))
		}
	}
	children = append(children,
		// 不留这道缝，最后一枚徽章会和右侧摘要粘成一句「0 终端会话资产 3 个」。
		gio.Rigid(gio.Spacer{Width: theme.Pad12}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			note := v.reloadNote
			if note == "" {
				note = fmt.Sprintf("资产 %d 个 · 收藏 %d 个", len(s.Assets), favorites)
			}
			return v.label(gtx, th, note, theme.FontCaption, theme.ColorOutline)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.refresh.Layout(gtx, th) }),
	)
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
}

// metricSpec 是一张指标卡的内容。Value 为空即「未采集」——本期没有任何
// CPU / IOPS / QPS 采集器（见 6.8 第 3 节第 1 条），所以宁可空着也不写演示数字。
type metricSpec struct {
	icon, label, value, sub string
	alert                   bool
}

func (v *View) metricSpecs() []metricSpec {
	s := v.snapshot
	assets := len(s.Assets)
	captured := s.MSSQLEvents + s.OracleEvents
	blocking := len(s.Chains)
	// 「未采集」只出现在大数字位那一处，副行只写原因。两处都写就成了
	// 「未采集 / 未采集 · 先去跟踪」，读起来像布局坏掉而不是没数据。
	specs := []metricSpec{
		{icon: icons.IconNavTrace, label: "本次会话捕获事件", sub: fmt.Sprintf("SQL 跟踪 %d · TNS 跟踪 %d", s.MSSQLEvents, s.OracleEvents)},
		{icon: icons.IconNavSsh, label: "已连接终端会话", value: fmt.Sprintf("%d", s.Sessions), sub: "只数 SSH，程序不主动探测数据库连通性"},
		{icon: icons.IconDatabase, label: "纳管资产", value: fmt.Sprintf("%d", assets), sub: "收藏的资产排在矩阵前面"},
		{icon: icons.IconSlash, label: "活跃阻塞与死锁", sub: ""},
	}
	if captured > 0 {
		specs[0].value = fmt.Sprintf("%d", captured)
	} else if s.MSSQLRunning || s.OracleRunning {
		// 计数器从引擎启动那刻起算，所以在跑而还没捕到东西时，0 是一句真话。
		specs[0].value = "0"
	} else {
		specs[0].sub = "先在跟踪模块开始捕获"
	}
	if assets == 0 {
		specs[2].sub = "设置中心里还没有资产"
	}
	switch {
	case blocking > 0:
		specs[3].value = fmt.Sprintf("%d", blocking)
		specs[3].sub = "点开下方看板看是谁挡住谁"
		specs[3].alert = true
	case !s.MSSQLRunning && !s.OracleRunning:
		specs[3].sub = "SQL 跟踪与 TNS 跟踪都没在运行"
	default:
		// 两路跟踪都在跑才算得出「0 条」这个真话；没跑就只能报未采集。
		specs[3].value = "0"
		specs[3].sub = "两路跟踪都在跑，此刻没有阻塞链"
	}
	return specs
}

func (v *View) layoutMetrics(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	specs := v.metricSpecs()
	children := make([]gio.FlexChild, 0, len(specs)*2-1)
	for i, spec := range specs {
		i, spec := i, spec
		children = append(children, gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.metricCard(gtx, th, spec) }))
		if i < len(specs)-1 {
			children = append(children, gio.Rigid(gio.Spacer{Width: theme.Pad12}.Layout))
		}
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, children...)
}

func (v *View) metricCard(gtx gio.Context, th *theme.Theme, spec metricSpec) gio.Dimensions {
	bg, border := theme.ColorSurfaceContainer, theme.ColorOutlineVariant
	if spec.alert {
		bg = theme.ColorErrorContainer
		border = theme.WithAlpha(theme.ColorError, 0x66)
	}
	return components.RoundedBordered(gtx, bg, border, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: theme.Pad10, Right: theme.Pad10, Top: theme.Pad10, Bottom: theme.Pad10}.Layout(gtx,
			func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return components.IconText(gtx, th, spec.icon, unit.Dp(13), theme.ColorOutline,
							spec.label, theme.FontCaption, theme.ColorOutline, unit.Dp(6))
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.metricValue(gtx, th, spec) }),
					gio.Rigid(gio.Spacer{Height: unit.Dp(2)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.label(gtx, th, spec.sub, theme.FontCaption, theme.ColorOutline)
					}),
				)
			})
	})
}

// metricValue 在有值时给大数字，没值时给一句「未采集」。两档刻意共用同一行高，
// 否则四张卡的下沿会错位，看起来像布局坏了。
func (v *View) metricValue(gtx gio.Context, th *theme.Theme, spec metricSpec) gio.Dimensions {
	if spec.value == "" {
		return v.label(gtx, th, "未采集", theme.FontSmall, theme.ColorOutline)
	}
	valueColor := theme.ColorOnSurface
	if spec.alert {
		valueColor = theme.ColorOnErrorContainer
	}
	lbl := material.H4(th.Theme, spec.value)
	lbl.Color = valueColor
	lbl.TextSize = theme.FontMetric
	lbl.MaxLines = 1
	return lbl.Layout(gtx)
}

// ---------------------------------------------------------------------------
// ② 阻塞与死锁看板（只读 + 跳转；KILL 一期不做，见 6.8 拍板第 3 条）
// ---------------------------------------------------------------------------

func (v *View) layoutChains(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	s := v.snapshot
	border := theme.ColorOutlineVariant
	if len(s.Chains) > 0 {
		border = theme.WithAlpha(theme.ColorError, 0x66)
	}
	return v.panel(gtx, th, theme.ColorSurfaceContainerLow, border, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.chainHeader(gtx, th, len(s.Chains)) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: theme.Pad12, Right: theme.Pad12, Top: theme.Pad10, Bottom: theme.Pad10}.Layout(gtx,
					func(gtx gio.Context) gio.Dimensions { return v.chainBody(gtx, th, s) })
			}),
		)
	})
}

func (v *View) chainHeader(gtx gio.Context, th *theme.Theme, count int) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.IconText(gtx, th, icons.IconSlash, unit.Dp(14), theme.ColorPrimary,
				"活跃阻塞与死锁链", theme.FontSmall, theme.ColorOnSurface, unit.Dp(7))
		}),
		gio.Rigid(gio.Spacer{Width: theme.Pad8}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.Badge{Text: fmt.Sprintf("%d 条", count), Kind: components.BadgeNone}.Layout(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Width: theme.Pad8}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return v.label(gtx, th, "只读看板：终止会话这类破坏性动作不在工作台", theme.FontCaption, theme.ColorOutline)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.goMSSQL.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.goOracle.Layout(gtx, th) }),
	)
}

func (v *View) chainBody(gtx gio.Context, th *theme.Theme, s Snapshot) gio.Dimensions {
	if len(s.Chains) == 0 {
		note := "本次快照没有阻塞链。"
		if !s.MSSQLRunning && !s.OracleRunning {
			note = "未采集：SQL 跟踪与 TNS 跟踪都没在运行，此刻看不到阻塞关系。"
		}
		return v.label(gtx, th, note, theme.FontSmall, theme.ColorOutline)
	}
	children := make([]gio.FlexChild, 0, len(s.Chains))
	for _, chain := range ChainOrder(s.Chains) {
		chain := chain
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.chainRow(gtx, th, chain) }))
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
}

func (v *View) chainRow(gtx gio.Context, th *theme.Theme, chain Chain) gio.Dimensions {
	source := "ORACLE"
	kind := components.BadgeWarning
	if chain.Source == ChainMSSQL {
		source = "MSSQL"
		kind = components.BadgeError
	}
	return gio.Inset{Top: unit.Dp(0), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, gtx.Dp(theme.RadiusSm),
			func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: theme.Pad10, Right: theme.Pad10, Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx,
					func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
									gio.Rigid(func(gtx gio.Context) gio.Dimensions {
										return components.Badge{Text: source, Kind: kind}.Layout(gtx, th)
									}),
									gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
									gio.Rigid(func(gtx gio.Context) gio.Dimensions {
										return v.label(gtx, th, chain.Instance, theme.FontSmall, theme.ColorOnSurface)
									}),
									gio.Flexed(1, gio.Spacer{}.Layout),
									gio.Rigid(func(gtx gio.Context) gio.Dimensions {
										return v.label(gtx, th, chain.WaitText, theme.FontSmall, theme.ColorError)
									}),
								)
							}),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return v.label(gtx, th, "阻塞源 "+chain.Root, theme.FontCaption, theme.ColorOnSurfaceVariant)
							}),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.chainVictims(gtx, th, chain.Victims) }),
						)
					})
			})
	})
}

func (v *View) chainVictims(gtx gio.Context, th *theme.Theme, victims []string) gio.Dimensions {
	if len(victims) == 0 {
		return v.label(gtx, th, "被阻塞会话：本次快照未给出", theme.FontCaption, theme.ColorOutline)
	}
	rest := victims
	if len(rest) > 3 {
		rest = append(append([]string{}, rest[:3]...), fmt.Sprintf("另有 %d 条", len(victims)-3))
	}
	children := make([]gio.FlexChild, 0, len(rest))
	for _, victim := range rest {
		victim := victim
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.label(gtx, th, "└ "+victim, theme.FontCaption, theme.ColorOnSurfaceVariant)
		}))
	}
	return gio.Inset{Left: unit.Dp(12), Top: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
	})
}

// ---------------------------------------------------------------------------
// ③ 纳管资产矩阵
// ---------------------------------------------------------------------------

func (v *View) layoutAssets(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	s := v.snapshot
	return v.panel(gtx, th, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: theme.Pad12, Right: theme.Pad12, Top: theme.Pad10, Bottom: theme.Pad10}.Layout(gtx,
			func(gtx gio.Context) gio.Dimensions {
				cards := assetOrder(s.Assets)
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return components.IconText(gtx, th, icons.IconDatabase, unit.Dp(14), theme.ColorPrimary,
									"常用纳管资产", theme.FontSmall, theme.ColorOnSurface, unit.Dp(7))
							}),
							gio.Rigid(gio.Spacer{Width: theme.Pad8}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return v.label(gtx, th, fmt.Sprintf("( %d 个资产 · %d 个已接入监控 )",
									len(cards), countMonitored(cards)), theme.FontCaption, theme.ColorOutline)
							}),
							// 弹簧必须是 Spacer：Flex 按子件回报的宽度推进，回报 0 的空占位
							// 会让这颗按钮静默贴回左边那句「(N 个资产 · M 个已接入监控)」。
							gio.Flexed(1, gio.Spacer{}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.manage.Layout(gtx, th) }),
						)
					}),
					gio.Rigid(gio.Spacer{Height: theme.Pad10}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.assetGrid(gtx, th, cards) }),
				)
			})
	})
}

func countMonitored(cards []AssetCard) int {
	n, _ := healthCounts(cards)
	return n
}

// assetGrid 一行最多 assetCols 张，最后一行补空位：不补的话两张卡会被 Flexed
// 拉成半屏宽，同一张矩阵出现两种卡宽。
func (v *View) assetGrid(gtx gio.Context, th *theme.Theme, cards []AssetCard) gio.Dimensions {
	if len(cards) == 0 {
		return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, gtx.Dp(theme.RadiusSm),
			func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: theme.Pad12, Top: theme.Pad16, Bottom: theme.Pad16}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return v.label(gtx, th, "还没有纳管资产。点右上角「管理全部资产」去设置中心添加数据库、SSH 或 API 凭据。",
						theme.FontSmall, theme.ColorOutline)
				})
			})
	}
	children := make([]gio.FlexChild, 0, (len(cards)+assetCols-1)/assetCols)
	for start := 0; start < len(cards); start += assetCols {
		start := start
		end := start + assetCols
		if end > len(cards) {
			end = len(cards)
		}
		row := cards[start:end]
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			cells := make([]gio.FlexChild, 0, assetCols*2)
			for i := 0; i < assetCols; i++ {
				if i < len(row) {
					card := row[i]
					cells = append(cells, gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.assetCard(gtx, th, card) }))
				} else {
					cells = append(cells, gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return gio.Dimensions{} }))
				}
				if i < assetCols-1 {
					cells = append(cells, gio.Rigid(gio.Spacer{Width: theme.Pad12}.Layout))
				}
			}
			return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, cells...)
		}))
		if end < len(cards) {
			children = append(children, gio.Rigid(gio.Spacer{Height: theme.Pad12}.Layout))
		}
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
}

func (v *View) assetCard(gtx gio.Context, th *theme.Theme, card AssetCard) gio.Dimensions {
	actions := v.assetWidgets(card)
	bg, border := theme.ColorSurfaceContainer, theme.ColorOutlineVariant
	if card.Monitored {
		border = theme.WithAlpha(theme.ColorSuccess, 0x66)
	}
	return components.RoundedBordered(gtx, bg, border, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: theme.Pad10, Right: theme.Pad10, Top: theme.Pad10, Bottom: theme.Pad10}.Layout(gtx,
			func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.assetHead(gtx, th, card, actions) }),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.label(gtx, th, card.Address, theme.FontCaption, theme.ColorOutline)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.assetStatus(gtx, th, card) }),
					gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.assetFoot(gtx, th, card, actions) }),
				)
			})
	})
}

func (v *View) assetHead(gtx gio.Context, th *theme.Theme, card AssetCard, actions *assetActions) gio.Dimensions {
	if actions.star.Clicked(gtx) {
		if v.OnToggleFavorite != nil {
			v.OnToggleFavorite(card.ID)
		}
	}
	starCol := theme.ColorOutline
	if card.Favorite {
		starCol = theme.ColorPrimary
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return actions.star.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				// 内衬撑出 22dp 见方：14dp 的星贴在名字左边，指头落在两像素缝里
				// 就不算点它，收藏成了整页最难点中的动作。悬停底色同时补上
				// 「这颗星是可以点的」这条反馈。
				bg := color.NRGBA{}
				if actions.star.Hovered() {
					bg = theme.ColorHoverControl
				}
				return components.RoundedBordered(gtx, bg, color.NRGBA{}, gtx.Dp(theme.RadiusSm),
					func(gtx gio.Context) gio.Dimensions {
						return gio.Inset{Left: unit.Dp(4), Right: unit.Dp(4), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx,
							func(gtx gio.Context) gio.Dimensions {
								return icons.Draw(gtx, icons.IconStar, starCol, unit.Dp(14))
							})
					})
			})
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, card.Name)
			lbl.Color = theme.ColorOnSurface
			lbl.TextSize = theme.FontSmall
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.Badge{Text: card.Engine, Kind: components.BadgeNone}.Layout(gtx, th)
		}),
	)
}

// assetStatus 是卡上那条替代原型水位条的真话。水位要 CPU/内存采样，本期没有采集器，
// 所以这里给的是「有没有人在用它」——这三态全都来自别的模块已经持有的状态。
func (v *View) assetStatus(gtx gio.Context, th *theme.Theme, card AssetCard) gio.Dimensions {
	dot, fg := theme.ColorOutline, theme.ColorOutline
	if card.Monitored {
		dot, fg = theme.ColorSuccess, theme.ColorOnSurface
	}
	text := card.Status
	if text == "" {
		text = "未监控"
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return icons.Draw(gtx, icons.IconCheck, dot, unit.Dp(10)) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return v.label(gtx, th, text, theme.FontCaption, fg)
		}),
	)
}

func (v *View) assetFoot(gtx gio.Context, th *theme.Theme, card AssetCard, actions *assetActions) gio.Dimensions {
	children := []gio.FlexChild{gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
		return v.label(gtx, th, assetFootNote(card), theme.FontCaption, theme.ColorOutline)
	})}
	// 每张卡只给两个动作：查询对四类资产都有意义，第二个按类型给真正能到的地方。
	children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
		return actions.query.Layout(gtx, th)
	}))
	switch card.Type {
	case config.ProfileSSH:
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return actions.terminal.Layout(gtx, th)
		}))
	case config.ProfileMSSQL, config.ProfileOracle:
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return actions.trace.Layout(gtx, th)
		}))
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
}

func assetFootNote(card AssetCard) string {
	switch card.Type {
	case config.ProfileSSH:
		return "SSH 主机"
	case config.ProfileAPI:
		return "API 端点"
	case config.ProfileOracle:
		return "Oracle 实例"
	case config.ProfileMySQL:
		return "MySQL 实例"
	case config.ProfileMSSQL:
		return "SQL Server 实例"
	}
	if card.Monitored {
		return "监控中"
	}
	return "未监控"
}

// assetWidgets 按资产 ID 建一次卡片动作。OnClick 在建好时就写定：卡片身份在缓存
// 生命周期内不变，逐帧重新赋值会让按钮看起来「点了没反应」。
func (v *View) assetWidgets(card AssetCard) *assetActions {
	if a, ok := v.assets[card.ID]; ok {
		return a
	}
	name := card.Name
	a := &assetActions{
		star:     &widget.Clickable{},
		query:    components.NewButton("查询", "", components.ButtonText),
		trace:    components.NewButton("跟踪", "", components.ButtonText),
		terminal: components.NewButton("终端", "", components.ButtonText),
	}
	a.query.OnClick = func() {
		if v.OnOpenQueryProfile != nil {
			v.OnOpenQueryProfile(name)
		}
	}
	a.trace.OnClick = func() {
		if card.Type == config.ProfileOracle {
			if v.OnGoOracleTrace != nil {
				v.OnGoOracleTrace()
			}
			return
		}
		if v.OnGoTrace != nil {
			v.OnGoTrace()
		}
	}
	a.terminal.OnClick = func() {
		if v.OnGoSSH != nil {
			v.OnGoSSH()
		}
	}
	if v.assets == nil {
		v.assets = map[string]*assetActions{}
	}
	v.assets[card.ID] = a
	return a
}

// ---------------------------------------------------------------------------
// ④ 发射台 + 本次会话事件流
// ---------------------------------------------------------------------------

func (v *View) layoutLaunchAndFeed(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Flexed(5, func(gtx gio.Context) gio.Dimensions { return v.layoutLaunchpad(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: theme.Pad12}.Layout),
		gio.Flexed(7, func(gtx gio.Context) gio.Dimensions { return v.layoutFeed(gtx, th) }),
	)
}

type launchSpec struct {
	icon  string
	title string
	sub   string
	run   func()
}

func (v *View) layoutLaunchpad(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	launches := []launchSpec{
		{icon: icons.IconPlus, title: "新建 SQL 查询", sub: "打开空白查询编辑器", run: v.OnNewQuery},
		{icon: icons.IconNavOracle, title: "打开 TNS 跟踪", sub: "Oracle 会话与等待事件", run: v.OnGoOracleTrace},
		{icon: icons.IconNavSsh, title: "SSH 终端", sub: "多标签会话与 SFTP", run: v.OnGoSSH},
		{icon: icons.IconSparkles, title: "文本 / JSON 格式化", sub: "整理 SQL、JSON 或 XML", run: v.OnGoFormat},
	}
	return v.panel(gtx, th, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: theme.Pad12, Right: theme.Pad12, Top: theme.Pad10, Bottom: theme.Pad10}.Layout(gtx,
			func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return components.IconText(gtx, th, icons.IconZap, unit.Dp(14), theme.ColorPrimary,
							"运维快捷入口", theme.FontSmall, theme.ColorOnSurface, unit.Dp(7))
					}),
					gio.Rigid(gio.Spacer{Height: theme.Pad10}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.launchGrid(gtx, th, launches) }),
				)
			})
	})
}

func (v *View) launchGrid(gtx gio.Context, th *theme.Theme, launches []launchSpec) gio.Dimensions {
	children := make([]gio.FlexChild, 0, 3)
	for row := 0; row*2 < len(launches); row++ {
		row := row
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			cells := []gio.FlexChild{
				gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.launchTile(gtx, th, row*2, launches[row*2]) }),
				gio.Rigid(gio.Spacer{Width: theme.Pad8}.Layout),
				gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.launchTile(gtx, th, row*2+1, launches[row*2+1]) }),
			}
			return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, cells...)
		}))
		if row*2+2 < len(launches) {
			children = append(children, gio.Rigid(gio.Spacer{Height: theme.Pad8}.Layout))
		}
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
}

func (v *View) launchTile(gtx gio.Context, th *theme.Theme, index int, spec launchSpec) gio.Dimensions {
	click := v.launches[index]
	if click.Clicked(gtx) {
		if spec.run != nil {
			spec.run()
		}
	}
	bg := theme.ColorSurfaceContainer
	if click.Hovered() {
		bg = theme.ColorHoverControl
	}
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.RoundedBordered(gtx, bg, theme.ColorOutlineVariant, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(9), Right: unit.Dp(9), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx,
				func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return icons.Draw(gtx, spec.icon, theme.ColorPrimary, unit.Dp(16))
						}),
						gio.Rigid(gio.Spacer{Width: unit.Dp(9)}.Layout),
						gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
							return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions {
									lbl := material.Body1(th.Theme, spec.title)
									lbl.Color = theme.ColorOnSurface
									lbl.TextSize = theme.FontSmall
									lbl.MaxLines = 1
									return lbl.Layout(gtx)
								}),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions {
									return v.label(gtx, th, spec.sub, theme.FontCaption, theme.ColorOutline)
								}),
							)
						}),
					)
				})
		})
	})
}

func (v *View) layoutFeed(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	s := v.snapshot
	return v.panel(gtx, th, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: theme.Pad12, Right: theme.Pad12, Top: theme.Pad10, Bottom: theme.Pad10}.Layout(gtx,
			func(gtx gio.Context) gio.Dimensions {
				children := []gio.FlexChild{
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return components.IconText(gtx, th, icons.IconFile, unit.Dp(14), theme.ColorPrimary,
									"本次会话的排查事件", theme.FontSmall, theme.ColorOnSurface, unit.Dp(7))
							}),
							gio.Rigid(gio.Spacer{Width: theme.Pad8}.Layout),
							gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
								return v.label(gtx, th, "只存在内存里：退出程序即清空，未写入 history.db",
									theme.FontCaption, theme.ColorOutline)
							}),
						)
					}),
					gio.Rigid(gio.Spacer{Height: theme.Pad8}.Layout),
				}
				feed := s.Feed
				if len(feed) == 0 {
					children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.label(gtx, th, "本次会话还没有捕获到事件。开始 SQL 跟踪、TNS 跟踪或发送一次 API 请求后，这里会按时间倒序列出来。",
							theme.FontSmall, theme.ColorOutline)
					}))
				}
				shown := len(feed)
				if shown > feedRows {
					shown = feedRows
				}
				for i := 0; i < shown; i++ {
					i := i
					children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.feedRow(gtx, th, feed[i])
					}))
				}
				if len(feed) > shown {
					children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.label(gtx, th, fmt.Sprintf("另有 %d 条更早的事件", len(feed)-shown),
							theme.FontCaption, theme.ColorOutline)
					}))
				}
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
			})
	})
}

func (v *View) feedRow(gtx gio.Context, th *theme.Theme, ev FeedEvent) gio.Dimensions {
	badgeKind := components.BadgeInfo
	if !ev.OK {
		badgeKind = components.BadgeError
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.label(gtx, th, ev.At.Format("15:04:05"), theme.FontCaption, theme.ColorOutline)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.Badge{Text: ev.Badge, Kind: badgeKind}.Layout(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, ev.Text)
			lbl.Color = theme.ColorOnSurface
			lbl.TextSize = theme.FontCaption
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.label(gtx, th, ev.Detail, theme.FontCaption, theme.ColorOnSurfaceVariant)
		}),
	)
}

// ---------------------------------------------------------------------------
// 公共小件
// ---------------------------------------------------------------------------

// panel 是分区卡的壳：只画底与描边，标题由调用方自己排（原型的 h-9 标题条
// 在这一版里换成了正文里的一行图标标题，避免再叠一层 border-b）。
func (v *View) panel(gtx gio.Context, th *theme.Theme, bg, border color.NRGBA, body gio.Widget) gio.Dimensions {
	return components.Card(gtx, bg, border, body)
}

func (v *View) label(gtx gio.Context, th *theme.Theme, text string, size unit.Sp, col color.NRGBA) gio.Dimensions {
	lbl := material.Body1(th.Theme, text)
	lbl.Color = col
	lbl.TextSize = size
	lbl.MaxLines = 1
	return lbl.Layout(gtx)
}
