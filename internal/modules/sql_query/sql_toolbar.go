package sql_query

import (
	"fmt"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/theme"
)

// layoutSQLToolbar mirrors the compact action strip used by database clients:
// the page tabs stay in the global header while editor actions sit directly
// above the text surface and remain available for the active page.
func (v *View) layoutSQLToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	page := v.currentPage()
	return components.Band(gtx, theme.ExecBarHeight, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return v.layoutSQLToolbarContent(gtx, th, page)
	})
}

func (v *View) layoutSQLToolbarContent(gtx gio.Context, th *theme.Theme, page *QueryPage) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Execute.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					// 挨着「执行」放，因为这两个是同一类动作（都要连库、都按页签跑），
					// 而区别全在文案里：这一颗不执行语句，只拿估算计划（§6.20 第 5 项）。
					// 执行中也不置灰：置灰是「静默拒绝」的另一种写法，
					// 而这一族的口径是点了要说出为什么没动（见 runPlan 里那条守卫）。
					return v.Plan.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					// 「停止」只看**眼前这一页**在不在跑。搬家前它读的是全窗口那一份
					// queryRunning，于是别的页签在跑时这一页的停止也是亮的，点了停的是别人。
					v.CancelQuery.Disabled = page == nil || !page.Running
					return v.CancelQuery.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					// 「事务模式」（§6.20 第 1 项剩下的那一半）：同一屏只画一到两颗。
					// 没开事务时是「事务」；开着时它**换成**「提交」「回滚」，不是并排
					// 长出三颗——并排的坏处不是宽度，是"事务"那颗在已经开着事务的时候
					// 还是亮的，而它点了只会得到一句"这一页已经在事务里了"。
					//
					// 两颗都不置灰：禁用态的 IconButton/Button 照样登记命中区，
					// 灰掉就等于把 §6.20 第 2 项刚修掉的「点了没反应」再犯一遍。
					// 守卫与它们各自那句话在 tx_mode.go。
					if page != nil && page.TxOpen {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.TxCommit.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(2)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.TxRollback.Layout(gtx, th) }),
						)
					}
					return v.TxStart.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Format.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					// 「快捷输入模板」（§6.19）：配的是用户的模板，与连不连库无关，
					// 所以它排在美化后面、不跟着执行/停止那一组走状态——执行中也照常可点，
					// 打开弹窗不影响正在跑的查询。
					return v.Snippets.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					// 「查询历史」（§6.20 表第 10 行）：与模板同一条理由——它是本地账本，
					// 打开它不碰数据库，也不该跟着执行状态置灰。
					return v.History.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					// 「查询收藏」（§6.26）：第七颗，与模板／历史同一族——读的是本地密文件，
					// 打开它不碰数据库，所以执行中照样可点（口径同 `snippets.go` 那颗）。
					// 代价写在闸门里：这条 Band 不折行，多一颗就多 30dp，窄档要逐颗量命中点
					// （`TestSQLToolbarStaysOneRowWhenNarrow`）。
					return v.Favorites.Layout(gtx, th)
				}),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					v.Instance.Width = unit.Dp(150)
					return v.Instance.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					v.Schema.Width = unit.Dp(100)
					return v.Schema.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, sqlToolbarStatusText(page, v.profileForPage(page)))
					lbl.Color = theme.ColorOutline
					lbl.TextSize = unit.Sp(10)
					return lbl.Layout(gtx)
				}),
			)
		}),
	)
}

// sqlToolbarStatusText 是工具栏右端那一格：光标位置、编码、方言，加上这一页当前
// 那条会话在服务侧的编号（§6.20 第 1 项），再加以事务状态（§6.20 第 1 项剩下的那一半）。
//
// 会话与事务那两段**只在有内容的时候出现**：没执行过、或设置里选了「不保持」，这里就与
// 本项之前一字不差——那一格宁可空着，也不要报一个指向不存在会话的号码，或一句"未提交"
// 指着一条已经结束的事务。抽成函数（而不是拼在排版里）是为了让闸门能逐方言断言
// 那一段的前缀与缺省形状——它们在空态里压根不排版，像素闸门够不着。
func sqlToolbarStatusText(page *QueryPage, p *config.ConnectionProfile) string {
	text := fmt.Sprintf("%s | UTF-8 | %s", cursorPosition(page), dialectLabelForProfile(p))
	if page != nil {
		// 事务那一段排在会话编号**前面**：它是"这一页现在有东西还没落库"这句话，
		// 读的人要先听到它，再去看那个拿去对号的 SPID。忙档（正在提交/正在回滚）报
		// "事务处理中"而不是"未提交"，因为那一次点击的结局还没定，
		// 此时说"未提交"是把未定的话说成已定。
		if seg := txStateOf(page.TxOpen, page.TxBusy); seg != "" {
			text += " | " + seg
		}
	}
	typ, id := sessionIdentity(page)
	if label := sessionIDLabel(typ, id); label != "" {
		return text + " | " + label
	}
	return text
}

func cursorPosition(page *QueryPage) string {
	if page == nil {
		return "行 1, 列 1"
	}
	caret, _ := page.Editor.Selection()
	text := []rune(page.Editor.Text())
	if caret < 0 {
		caret = 0
	}
	if caret > len(text) {
		caret = len(text)
	}
	line := 1
	column := 1
	for _, r := range text[:caret] {
		if r == '\n' {
			line++
			column = 1
		} else {
			column++
		}
	}
	return fmt.Sprintf("行 %d, 列 %d", line, column)
}

// dialectLabelForProfile 按**连接类型**给方言名。
//
// 旧实现是 dialectLabel(sqlText)：只看文本里有没有 "PL/SQL"，其余一律报 "T-SQL"，
// 于是 MySQL 连接的工具栏显示「T-SQL」——方言由连接决定，不由用户写的字决定。
// 顺带把「连接还没选」这一档显式画成占位符，而不是假装成 T-SQL。
func dialectLabelForProfile(p *config.ConnectionProfile) string {
	if p == nil {
		return "未连接"
	}
	switch p.Type {
	case config.ProfileOracle:
		return "PL/SQL"
	case config.ProfileMySQL:
		return "MySQL"
	case config.ProfileMSSQL:
		return "T-SQL"
	case config.ProfilePostgres:
		return "PostgreSQL"
	default:
		return "SQL"
	}
}
