package sql_query

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/key"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/db"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// §6.20 表第 10 行「查询历史」的弹窗（接线见 history.go）。
//
// 与快捷输入模板（§6.19）同形：工具栏上一颗图标按钮开弹窗，弹窗里一份列表。
// 但**动作面刻意不同**：历史是只读的账本，所以列表里没有"编辑/删除单条"，
// 只有两件事——**点一行 → 把那一段脚本开成一个新页签**（不覆盖当前页签，
// 免得把用户正在写的东西冲掉），以及**清空**（两段式确认，删了找不回来）。

// historyRow 是历史列表一行的控件。行内动作按**下标**定位是安全的：
// 这份列表在弹窗打开期间只会被"清空"整体换掉（那时行控件也一起重建）。
//
// star 是 §6.26 那一颗「收进收藏」。它是行内动作，所以判定收没收过按**语句原文**
// （`sqlFavoriteBodyIndex`）而不是按下标或按行控件：下标在清空、重读、翻页之后会换人，
// 而行控件本来就跟着 entries 复用。
type historyRow struct {
	click widget.Clickable
	star  widget.Clickable
}

// 列表的定宽列；弹性列是语句预览，它吃掉剩下的一切。
const (
	historyTimeColumn     = unit.Dp(96)
	historyStatusColumn   = unit.Dp(120)
	historyRowsColumn     = unit.Dp(64)
	historyDurationColumn = unit.Dp(72)
	historyStarColumn     = unit.Dp(28)
)

// historyLoadResult 是后台读历史的结果（读盘在协程里做，回收在 Layout 里做）。
type historyLoadResult struct {
	entries []db.HistoryEntry
	err     string
}

// processHistoryKeys：Esc 关弹窗。列表里没有下拉、没有编辑器，所以只要这一条。
func (v *View) processHistoryKeys(gtx gio.Context) {
	for {
		e, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			return
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		v.closeHistoryDialog()
		return
	}
}

func (v *View) toggleHistoryDialog() {
	if v.historyOpen {
		v.closeHistoryDialog()
		return
	}
	v.openHistoryDialog()
}

func (v *View) openHistoryDialog() {
	if v.historyOpen {
		return
	}
	v.historyOpen = true
	v.historyErr = ""
	v.historyClearArmed = false
	v.historyEntries = nil
	v.historyLoading = true
	v.startHistoryLoad()
}

func (v *View) closeHistoryDialog() {
	v.historyOpen = false
	v.historyClearArmed = false
	v.historyLoading = false
	v.historyEntries = nil
}

// startHistoryLoad 在协程里读一次历史：SQLite 读两百行是毫秒级，但它在 UI 线程上
// 就是白掉一帧，而且库被另一个实例锁住时可能等上一会儿——按仓里既有口径走 channel。
func (v *View) startHistoryLoad() {
	go func() {
		entries, err := queryHistoryEntries(queryHistoryLimit)
		result := historyLoadResult{entries: entries}
		if err != nil {
			result.err = err.Error()
		}
		select {
		case v.historyLoads <- result:
			if v.invalidate != nil {
				v.invalidate()
			}
		case <-v.lifecycleContext().Done():
		}
	}()
}

// drainHistoryLoads 把后台读回来的历史并入视图（Layout 每帧调用）。
func (v *View) drainHistoryLoads() {
	for {
		select {
		case result := <-v.historyLoads:
			v.historyLoading = false
			if result.err != "" {
				v.historyErr = "读取历史失败: " + result.err
				v.historyEntries = nil
				continue
			}
			v.historyErr = ""
			v.historyEntries = result.entries
		default:
			return
		}
	}
}

// loadHistoryEntry 把一条历史开成**新页签**：不覆盖当前页签，用户正在写的东西不该
// 因为点了一下历史就没了。连接与库跟那条历史走，回到当时的上下文。
func (v *View) loadHistoryEntry(entry db.HistoryEntry) {
	title := v.historyTabTitle(entry)
	page := v.newPage(title, entry.Statement)
	if entry.ConnectionID != "" {
		page.Connection = entry.ConnectionID
	}
	// 库与 Schema 也照那条历史回填（§6.26.1 未闭合 ② 点名的就是这一格）：PG 的
	// search_path 住在 `page.Schema` 上，只回填连接等于把「这段脚本里的非限定名当时
	// 解析到哪个 Schema」丢掉——数据对、执行对，但开出来的页签跑的是另一个库里的同名表。
	// 空串刻意**不写**：那是「用户当时没选，按资产默认」，写进去会把页签钉成一个显式的空选择。
	if entry.DatabaseName != "" {
		page.Database = entry.DatabaseName
	}
	if entry.SchemaName != "" {
		page.Schema = entry.SchemaName
	}
	v.syncDatabaseOptions()
	v.syncEnvironmentSelection()
	page.Status = "来自查询历史：" + historyTimeLabel(entry) + historyScopeSuffix(entry) + historyOpenHint(entry)
	v.closeHistoryDialog()
	v.setStatus("已在查询页签中打开 " + page.Title)
}

// historyTabTitle 起一个不与现有页签重名的标题。历史条目本身没有名字，
// 用「历史_时:分:秒」当标题；同一秒里连开两条时补一个序号。
func (v *View) historyTabTitle(entry db.HistoryEntry) string {
	base := "历史_"
	if entry.CreatedAt.IsZero() {
		base += strconv.Itoa(int(entry.ID))
	} else {
		base += entry.CreatedAt.Format("150405")
	}
	title := base + ".sql"
	taken := make(map[string]bool, len(v.pages))
	for _, page := range v.pages {
		taken[page.Title] = true
	}
	if !taken[title] {
		return title
	}
	for i := 2; ; i++ {
		candidate := base + "_" + strconv.Itoa(i) + ".sql"
		if !taken[candidate] {
			return candidate
		}
	}
}

// clearHistory 清空查询历史。两段式：第一次按把按钮改成"再点一次"，
// 第二次才真删——历史删了找不回来，而这个按钮就在列表顶上。
func (v *View) clearHistory() {
	if !v.historyClearArmed {
		v.historyClearArmed = true
		v.setStatus("再点一次「清空历史」才会删除全部记录")
		return
	}
	v.historyClearArmed = false
	if err := clearQueryHistory(); err != nil {
		v.historyErr = "清空历史失败: " + err.Error()
		v.setStatus(v.historyErr)
		return
	}
	v.historyEntries = nil
	v.setStatus("已清空查询历史")
}

func (v *View) ensureHistoryRows(n int) {
	if len(v.historyRows) >= n {
		v.historyRows = v.historyRows[:n]
		return
	}
	for len(v.historyRows) < n {
		v.historyRows = append(v.historyRows, &historyRow{})
	}
}

func (v *View) layoutHistoryModal(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	margin := gtx.Dp(unit.Dp(12))
	width := gtx.Dp(unit.Dp(760))
	if max := gtx.Constraints.Max.X - margin*2; max > 0 && width > max {
		width = max
	}
	height := gtx.Dp(unit.Dp(460))
	if max := gtx.Constraints.Max.Y - margin*2; max > 0 && height > max {
		height = max
	}
	return gio.Stack{Alignment: gio.Center}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return components.Background(gtx, theme.ColorScrimDialog, func(gtx gio.Context) gio.Dimensions {
				return gio.Dimensions{Size: gtx.Constraints.Max}
			})
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min = image.Pt(width, height)
			gtx.Constraints.Max = gtx.Constraints.Min
			return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutHistoryHeader(gtx, th) }),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						return gio.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return v.layoutHistoryList(gtx, th)
						})
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutHistoryFooter(gtx, th) }),
				)
			})
		}),
	)
}

func (v *View) layoutHistoryHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	hint := "最近 " + strconv.Itoa(len(v.historyEntries)) + " 条（最多 " + strconv.Itoa(queryHistoryLimit) + " 条）：点一行把那段脚本开成新页签，行末 ☆ 收进收藏"
	if v.historyLoading {
		hint = "正在读取历史…"
	}
	return components.Band(gtx, theme.HeaderRowHeight, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return icons.Draw(gtx, icons.IconHistory, theme.ColorPrimary, unit.Dp(15))
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(8)}.Layout(gtx, historyLabel(th, "查询历史", theme.ColorOnSurface, theme.FontBody, font.SemiBold).Layout)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				lbl := historyLabel(th, hint, theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal)
				lbl.MaxLines = 1
				return gio.Inset{Left: unit.Dp(10)}.Layout(gtx, lbl.Layout)
			}),
			gio.Flexed(1, historySpring),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.historyClose.Layout(gtx, th) }),
		)
	})
}

func (v *View) layoutHistoryList(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if len(v.historyEntries) == 0 {
		return v.layoutHistoryEmptyList(gtx, th)
	}
	v.ensureHistoryRows(len(v.historyEntries))
	items := v.historyEntries
	rows := v.historyRows
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutHistoryListHead(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				listStyle := material.List(th.Theme, &v.historyList)
				listStyle.AnchorStrategy = material.Overlay
				listStyle.Track.Color = theme.ColorSurfaceContainerHigh
				listStyle.Indicator.Color = theme.ColorPrimary
				listStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer
				dims := listStyle.Layout(gtx, len(items), func(gtx gio.Context, index int) gio.Dimensions {
					return v.layoutHistoryRow(gtx, th, items[index], rows[index])
				})
				dims.Size.X = gtx.Constraints.Max.X
				return dims
			}),
		)
	})
}

func (v *View) layoutHistoryEmptyList(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	message := "还没有查询历史。\n\n执行一条脚本、查看执行计划或调用一次存储过程，这里就会出现一行：\n点它能把那段脚本重新开成一个新页签。"
	if v.historyLoading {
		message = "正在读取历史…"
	}
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.UniformInset(unit.Dp(10)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, message)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = theme.FontSmall
			return lbl.Layout(gtx)
		})
	})
}

func (v *View) layoutHistoryListHead(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Band(gtx, theme.RowHeight, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(historyHeadCell(th, "时间", historyTimeColumn)),
			gio.Rigid(historyHeadCell(th, "连接", historyStatusColumn)),
			gio.Rigid(historyHeadCell(th, "状态", historyStatusColumn)),
			gio.Rigid(historyHeadCell(th, "行数", historyRowsColumn)),
			gio.Rigid(historyHeadCell(th, "耗时", historyDurationColumn)),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				lbl := historyLabel(th, "语句", theme.ColorOnSurfaceVariant, theme.FontSmall, font.SemiBold)
				lbl.MaxLines = 1
				return gio.Inset{Left: unit.Dp(8)}.Layout(gtx, lbl.Layout)
			}),
			// 表头那一格是空的，但宽度必须与行末那颗星同档（historyStarColumn）：
			// 少这一格，弹性列会把星挤出弹窗右边界，而它读起来像"历史不能收收藏"。
			gio.Rigid(historyHeadCell(th, "", historyStarColumn)),
		)
	})
}

func historyHeadCell(th *theme.Theme, label string, width unit.Dp) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.X = gtx.Dp(width)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		lbl := historyLabel(th, label, theme.ColorOnSurfaceVariant, theme.FontSmall, font.SemiBold)
		lbl.MaxLines = 1
		return lbl.Layout(gtx)
	}
}

func (v *View) layoutHistoryRow(gtx gio.Context, th *theme.Theme, entry db.HistoryEntry, row *historyRow) gio.Dimensions {
	statusInk := theme.ColorOnSurface
	if entry.Status != "" && entry.Status != "成功" {
		statusInk = theme.ColorError
	}
	// Clicked 必须在 Layout **之前**读：Clickable.Layout 内部第一件事就是把本帧的
	// 点击事件排空（它忽略返回值），写在闭包里读到的永远是 false
	// ——与快捷输入模板列表那一行同一个写法（snippet_dialog.go:335）。
	//
	// 星那颗排在整行那颗**之前**判，且整行那颗走 `else if`：一条按下会**同时**进
	// 父子两块的 Clickable（Gio 的消歧规则只在一个设了 Grab 时才独占，见
	// `io/pointer/doc.go` 的 Disambiguation 一节），所以「点星不算点行」不是命中区
	// 自己保证的，是这里用 if/else 排出来的先后——与页签浮层那一行同一形状
	// （`view.go:4596`）。写成两条独立 if 的症状是「收完收藏还顺手开了个页签」，
	// 由 `TestHistoryStarCollectsThatRowOnly` 钉住。
	if row.star.Clicked(gtx) {
		v.collectHistoryFavorite(entry)
	} else if row.click.Clicked(gtx) {
		v.loadHistoryEntry(entry)
	}
	return row.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		bg := theme.ColorSurfaceContainer
		if row.click.Hovered() {
			bg = theme.ColorHoverControl
		}
		return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
			return components.Band(gtx, theme.RowHeight, bg, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
					gio.Rigid(historyBodyCell(th, historyTimeLabel(entry), theme.ColorOnSurfaceVariant, historyTimeColumn)),
					gio.Rigid(historyBodyCell(th, entry.ConnectionID, theme.ColorOnSurfaceVariant, historyStatusColumn)),
					gio.Rigid(historyBodyCell(th, historyStatusLabel(entry, 14), statusInk, historyStatusColumn)),
					gio.Rigid(historyBodyCell(th, historyRowsLabel(entry), theme.ColorOnSurfaceVariant, historyRowsColumn)),
					gio.Rigid(historyBodyCell(th, historyDurationLabel(entry), theme.ColorOnSurfaceVariant, historyDurationColumn)),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						return gio.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							lbl := historyLabel(th, historyStatementCell(entry, queryHistoryPreviewRunes), theme.ColorOnSurface, theme.FontSmall, font.Normal)
							lbl.MaxLines = 1
							return lbl.Layout(gtx)
						})
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						// 这颗星画在 `row.click` 的命中区**里面**（一列一格，跟着行走）。
						// 光靠命中区分不开父子——按下会同时进两块的 Clickable，互斥是
						// 排版前那条 `if star / else if row` 排的（见本函数开头）。
						// 闸门是 `TestHistoryStarCollectsThatRowOnly`：点星之后页签数不许动。
						width := gtx.Dp(historyStarColumn)
						gtx.Constraints.Min.X = width
						gtx.Constraints.Max.X = width
						return row.star.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							// 悬停与收藏两档都在闭包里读：Clickable.layout 先排空本帧事件
							// 再调闭包，闭包外读到的是上一帧的真值，悬停底色会慢一帧
							// （`home/view.go:613-620` 那条同一口径）。
							bg, ink := favoriteStarTier(row.star.Hovered(), sqlFavoriteBodyIndex(v.favoriteItemsForStars(), entry.Statement) >= 0)
							return components.RoundedBordered(gtx, bg, color.NRGBA{}, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
								return gio.UniformInset(unit.Dp(5)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
									return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
										return icons.Draw(gtx, icons.IconStar, ink, unit.Dp(13))
									})
								})
							})
						})
					}),
				)
			})
		})
	})
}

func historyBodyCell(th *theme.Theme, value string, ink color.NRGBA, width unit.Dp) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.X = gtx.Dp(width)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		lbl := historyLabel(th, value, ink, theme.FontSmall, font.Normal)
		lbl.MaxLines = 1
		return lbl.Layout(gtx)
	}
}

func (v *View) layoutHistoryFooter(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	clearLabel := "清空历史"
	if v.historyClearArmed {
		clearLabel = "再点一次确认清空"
	}
	v.historyClearBtn.Label = clearLabel
	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		children := []gio.FlexChild{}
		if message := firstNonEmptyString(v.historyErr, queryHistoryLastError()); message != "" {
			lbl := material.Body1(th.Theme, message)
			lbl.Color = theme.ColorError
			lbl.TextSize = theme.FontSmall
			lbl.MaxLines = 2
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Bottom: unit.Dp(8)}.Layout(gtx, lbl.Layout)
			}))
		}
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.historyClearBtn.Layout(gtx, th) }),
				gio.Flexed(1, historySpring),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.historyCloseBtn.Layout(gtx, th) }),
			)
		}))
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
	})
}

func historyLabel(th *theme.Theme, value string, ink color.NRGBA, size unit.Sp, weight font.Weight) material.LabelStyle {
	lbl := material.Body1(th.Theme, value)
	lbl.Color = ink
	lbl.TextSize = size
	lbl.Font.Weight = weight
	return lbl
}

func historySpring(gtx gio.Context) gio.Dimensions {
	return gio.Spacer{}.Layout(gtx)
}
