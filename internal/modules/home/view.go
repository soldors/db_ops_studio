// Package home implements the workbench (原型 view-bench): 全局态势、阻塞链、
// 纳管资产矩阵与本次会话事件流。Navigation remains owned by layout.Shell.
package home

import (
	"fmt"
	"image/color"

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
	// OnGoTrace / OnGoOracleTrace 的参数是要拨到哪个资产上（空串＝只切模块、不动选择）。
	// 只有资产卡上那两个「跟踪」给得出这个名字；看板级的两枚图标按钮跨两个来源，
	// 没有「这一条链属于哪台」可带，因此一律传空。
	OnGoTrace       func(string)
	OnGoOracleTrace func(string)
	OnGoFormat      func()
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
	invalidate func()
}

// assetActions 是一张卡上的收藏星与动作。按资产 ID 缓存而不是每帧新建：Clickable
// 的手势状态按地址配对，帧帧换地址就点不动（见 3.12 的 themeCard 教训）。
// 缓存的只是控件身份，动作**目标**在点击时按当前快照现查——资产改名后，
// 闭包里烘焙下来的旧名字会把「查询」送到一个已经不存在的资产上。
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
			v.OnGoTrace("")
		}
	}
	v.goOracle = components.NewIconButton(icons.IconNavOracle, "进入 TNS 跟踪")
	v.goOracle.OnClick = func() {
		if v.OnGoOracleTrace != nil {
			v.OnGoOracleTrace("")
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

// MemoryReport 供 Shell 的运行期内存取证采样调用，只在 UI 线程跑，且只读自己的字段。
// 工作台每 2 秒重折一份快照（资产上百个时含整份 Profile 列表重扫），这件事在日志里
// 原本是隐身的：归属只收实现了 MemoryView 的模块，而 home 恰好没实现。
// 文本量按字节近似，切片的头（每格 24 字节那类）不在这里报——那是 3.17 的活儿。
func (v *View) MemoryReport() string {
	s := v.snapshot
	var text int
	for _, c := range s.Assets {
		text += len(c.Name) + len(c.Address) + len(c.Engine) + len(c.Status) + len(c.ID)
	}
	for _, c := range s.Chains {
		text += len(c.Instance) + len(c.Root) + len(c.WaitText)
		for _, victim := range c.Victims {
			text += len(victim)
		}
	}
	for _, e := range s.Feed {
		text += len(e.Text) + len(e.Detail) + len(e.Badge)
	}
	return fmt.Sprintf("快照资产%d 链%d 事件%d 文本%db", len(s.Assets), len(s.Chains), len(s.Feed), text)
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

// reload 让 Shell 重折一份快照。它的反馈就是态势栏那句「快照 HH:MM:SS」往前走，
// 所以这里不再另留一句话——顶掉常驻摘要的代价是资产数与收藏数看不见。
func (v *View) reload() {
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
			return v.label(gtx, th, postureNote(s), theme.FontCaption, theme.ColorOutline)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.refresh.Layout(gtx, th) }),
	)
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
}

// postureNote 是态势栏右端那句常驻摘要。快照时刻必须常态显示：限流是两秒一次，
// 站在这屏前看到的本来就不是「此刻」，把时刻藏起来才会让人以为它在实时跳。
// 「刷新」按钮的反馈也因此不需要单独一句话——点下去这串时刻就会往前走。
func postureNote(s Snapshot) string {
	favorites := 0
	for _, a := range s.Assets {
		if a.Favorite {
			favorites++
		}
	}
	// 零值时刻不能印成「快照 00:00:00」：那既不像没折过快照，又像折过一次午夜的老快照。
	taken := "时刻未知"
	if !s.TakenAt.IsZero() {
		taken = s.TakenAt.Format("15:04:05")
	}
	return fmt.Sprintf("资产 %d 个 · 收藏 %d 个 · 快照 %s", len(s.Assets), favorites, taken)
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

// metricValue 在有值时给大数字，没值时给一句「未采集」。两档占的是同一格高：
// 四张卡排在一条横向 Flex 里，只有大数字那一行会换字号，行高一差整排的下沿就错开，
// 看着像布局坏了（实机报的正是这个）。
func (v *View) metricValue(gtx gio.Context, th *theme.Theme, spec metricSpec) gio.Dimensions {
	if spec.value != "" {
		return metricNumber(th, spec.value, spec.alert).Layout(gtx)
	}
	// 「未采集」是 11sp，直接画只有大数字的一半高，于是把它撑进同一格再垂直居中。
	// 行高就地量而不写死 dp：字号跟着 UIScale/textScale 走，写死的数在放大档下会
	// 把数字夹掉。探针走的是同一个 metricNumber，录制完即丢弃，量到的就是画的那一档。
	macro := op.Record(gtx.Ops)
	line := metricNumber(th, "0", false).Layout(gtx).Size.Y
	macro.Stop()
	gtx.Constraints.Min.Y = line
	return components.VCenterLeft(gtx, func(gtx gio.Context) gio.Dimensions {
		return v.label(gtx, th, "未采集", theme.FontSmall, theme.ColorOutline)
	})
}

// metricNumber 是 KPI 大数字那一档。字族、字号、行数只在这里定一次：「未采集」要撑到
// 它的行高，两处的设置一旦分叉，撑出来的格子就不是屏上真正画出来的那一档。
func metricNumber(th *theme.Theme, text string, alert bool) material.LabelStyle {
	lbl := material.H4(th.Theme, text)
	lbl.Color = theme.ColorOnSurface
	if alert {
		lbl.Color = theme.ColorOnErrorContainer
	}
	lbl.TextSize = theme.FontMetric
	lbl.MaxLines = 1
	return lbl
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
									// 实例名走 Flexed：Oracle 那条拼的是「SID · 程序名 · 机器名」，
									// 程序名一长就上百像素。让步的必须是它（自带省略号），红色
									// 等待时长只能待在 Rigid 里独占自然宽度——它排在名字后面时
									// 拿到的 Max.X 已被前面吃光，Gio 把字形整串丢掉却照样回报自然
									// 宽度，于是这一行什么都不画，界面看起来就是「这条链没有等待
									// 时长」。themecheck 的 chain-wait 用红像素的最右列盯这件事。
									gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
										return v.label(gtx, th, chain.Instance, theme.FontSmall, theme.ColorOnSurface)
									}),
									gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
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
					// 补位格也要回报整份宽度：这一处它排在行尾，回报 0 暂时不出事，
					// 但「Flexed 里 return 空 Dimensions」正是上面那颗按钮跑偏的写法，
					// 别在同一份代码里留两种弹簧。
					cells = append(cells, gio.Flexed(1, gio.Spacer{}.Layout))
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

// starTier 是收藏星的墨色与底色三档（普通 / 悬停 / 已收藏）。抽成纯函数是为了让
// 闸门能直接断「悬停档非空、且与卡底和收藏档都不同」——只断「底色非空」的话，
// 顺手取一个容器色也能过，而用户要的「划过就有背景」恰恰是那一档得看得见。
// 悬停档与 DataGrid 行、启动格、页签浮层同用 ColorHoverControl，全页一个手势语言。
func starTier(hovered, favorite bool) (bg, ink color.NRGBA) {
	ink = theme.ColorOutline
	if favorite {
		// 收藏档走主色**墨**档而不是 ColorPrimary：同一个 IconStar 字形下，
		// Primary 在卡底上只有 5.00/4.72，比未收藏的 Outline 灰（5.74/5.58）还暗，
		// 收藏与否就读反了。这是 2026-09-23 抬灰档带出来的反转，见 3.21。
		ink = theme.ColorOnPrimaryContainer
	}
	if hovered {
		bg = theme.ColorHoverControl
	}
	return bg, ink
}

func (v *View) assetHead(gtx gio.Context, th *theme.Theme, card AssetCard, actions *assetActions) gio.Dimensions {
	if actions.star.Clicked(gtx) {
		if v.OnToggleFavorite != nil {
			v.OnToggleFavorite(card.ID)
		}
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return actions.star.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				// 内衬撑出 22dp 见方：14dp 的星贴在名字左边，指头落在两像素缝里
				// 就不算点它，收藏成了整页最难点中的动作。悬停底色同时补上
				// 「这颗星是可以点的」这条反馈。
				// Hovered() 必须在绘制闭包里读：Clickable.layout 先排空本帧事件再调闭包，
				// 在闭包外读到的是上一帧的真值，底色就会慢一帧。
				starBG, starCol := starTier(actions.star.Hovered(), card.Favorite)
				return components.RoundedBordered(gtx, starBG, color.NRGBA{}, gtx.Dp(theme.RadiusSm),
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
	case config.ProfilePostgres:
		return "PostgreSQL 实例"
	case config.ProfileMSSQL:
		return "SQL Server 实例"
	}
	if card.Monitored {
		return "监控中"
	}
	return "未监控"
}

// assetWidgets 按资产 ID 建一次卡片动作。建好时就写定 OnClick，但**目标**留到点击
// 那一刻才按当前快照现查：缓存的是控件身份，不是资产身份。改名或换类型后 ID 不变，
// 把 Name/Type 烘焙进闭包就等于让「查询」一直送到那个已经不存在的名字上。
func (v *View) assetWidgets(card AssetCard) *assetActions {
	if a, ok := v.assets[card.ID]; ok {
		return a
	}
	id := card.ID
	a := &assetActions{
		star:     &widget.Clickable{},
		query:    components.NewButton("查询", "", components.ButtonText),
		trace:    components.NewButton("跟踪", "", components.ButtonText),
		terminal: components.NewButton("终端", "", components.ButtonText),
	}
	a.query.OnClick = func() {
		current, ok := v.assetByID(id)
		if !ok || v.OnOpenQueryProfile == nil {
			return
		}
		v.OnOpenQueryProfile(current.Name)
	}
	a.trace.OnClick = func() {
		current, ok := v.assetByID(id)
		if !ok {
			return
		}
		if current.Type == config.ProfileOracle {
			if v.OnGoOracleTrace != nil {
				v.OnGoOracleTrace(current.Name)
			}
			return
		}
		if v.OnGoTrace != nil {
			v.OnGoTrace(current.Name)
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
	v.assets[id] = a
	return a
}

// assetByID 从当前快照里按 ID 取一张卡。点击回调只认 ID：快照每两秒重折一次，
// 名字、类型、监控态都可能已经变了。
func (v *View) assetByID(id string) (AssetCard, bool) {
	for _, card := range v.snapshot.Assets {
		if card.ID == id {
			return card, true
		}
	}
	return AssetCard{}, false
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
		// 发射台这一格和看板级的图标按钮都不带资产名：用户点的是「去打跟踪」，
		// 不是「去看这一台」，替他改下拉里的选择属于越权。
		{icon: icons.IconNavOracle, title: "打开 TNS 跟踪", sub: "Oracle 会话与等待事件", run: func() {
			if v.OnGoOracleTrace != nil {
				v.OnGoOracleTrace("")
			}
		}},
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
				shown, hidden := feedWindow(len(feed), feedRows)
				for i := 0; i < shown; i++ {
					i := i
					children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.feedRow(gtx, th, feed[i])
					}))
				}
				if hidden > 0 {
					children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.label(gtx, th, fmt.Sprintf("另有 %d 条更早的事件", hidden),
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
