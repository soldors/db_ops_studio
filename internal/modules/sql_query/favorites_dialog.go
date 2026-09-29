package sql_query

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"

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

// §6.26「SQL 侧查询收藏」的弹窗与三处入口。
//
// 外壳照快捷输入模板那一副（`snippet_dialog.go`：700×460dp、左列表右表单），
// 但**动作面不同**：模板有「编辑一条」，收藏没有——收藏名是唯一键，改名要动
// 判重键与行内回调绑的那个键，收益却只是省一次「删了再收」。所以行内只有两颗：
// 点整行 = 开成新页签，点 × = 删掉这一条。新增走右边那块表单。
//
// 三个入口：
//  1. 工具栏第 7 颗 IconStar：开/收本弹窗（待拍 ②）；
//  2. 查询历史每一行右侧那颗 ☆：一行收一条，名字取首行预览（`collectHistoryFavorite`，
//     画在 `history_dialog.go`）；
//  3. 本弹窗右边的表单：新增时**预填当前页签**要收的那一段（选区优先，与执行／
//     历史同一把尺子，`executionSQLScript`），名字可改。

// favoriteRow 是收藏列表一行的控件。行内动作一律按**收藏名**定位：删掉一条会让
// 后面全部前移，按下标绑定的回调会在同一次遍历里捅到别的行上（`snippet_dialog.go:26`
// 那条同一口径）。
type favoriteRow struct {
	click  widget.Clickable
	remove *components.IconButton
}

// 列表的定宽列；弹性列是正文预览，它吃掉剩下的一切。
const (
	favoriteNameColumn  = unit.Dp(130)
	favoriteScopeColumn = unit.Dp(150)
	favoriteTimeColumn  = unit.Dp(84)
	favoriteKickColumn  = unit.Dp(26)
	favoriteFormWidth   = unit.Dp(280)
)

// processFavoriteKeys：Esc 关弹窗。表单里那块正文编辑器要能打字，所以这里只认 Esc
// 一条，且按下去时不碰编辑器自己的按键（与模板弹窗同一套手感）。
func (v *View) processFavoriteKeys(gtx gio.Context) {
	for {
		e, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			return
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		v.closeFavoriteDialog()
		return
	}
}

func (v *View) toggleFavoriteDialog() {
	if v.favoritesOpen {
		v.closeFavoriteDialog()
		return
	}
	v.openFavoriteDialog()
}

func (v *View) openFavoriteDialog() {
	if v.favoritesOpen {
		return
	}
	v.ensureSQLFavorites()
	if v.favoriteUnavailable() {
		return
	}
	v.favoritesOpen = true
	v.favoriteError = ""
	v.resetFavoriteForm()
}

func (v *View) closeFavoriteDialog() {
	v.favoritesOpen = false
	v.favoriteError = ""
}

// resetFavoriteForm 把表单填成「现在这一页要收的这一段」：正文取选区或全文，
// 名字取首行预览，作用域抄当前页签那三格。
//
// 为什么预填而不是空着：这一路的目的就是「把正在写的这段留起来」，让用户从空白
// 开始抄一遍等于没有这个入口。为什么抄页签而不是抄下拉：页签那三格才是**这段脚本
// 跑在哪个作用域**，下拉是此刻的视线所在，两者在用户切过页签后并不相同。
func (v *View) resetFavoriteForm() {
	page := v.currentPage()
	draft := SQLFavorite{At: time.Now()}
	if page != nil {
		draft.Body = executionSQLScript(page).Text
		draft.Connection = page.Connection
		draft.Database = page.Database
		draft.Schema = page.Schema
	}
	v.favoriteDraft = draft
	v.favoriteName.Editor.SetText(favoriteDefaultName(draft.Body))
	v.favoriteBody.SetText(draft.Body)
}

// favoriteForm 读出表单当前的内容，作用域沿用打开弹窗时抄下的那三格（界面上只读）。
func (v *View) favoriteForm() SQLFavorite {
	return SQLFavorite{
		Name:       strings.TrimSpace(v.favoriteName.Editor.Text()),
		Body:       v.favoriteBody.Text(),
		Connection: v.favoriteDraft.Connection,
		Database:   v.favoriteDraft.Database,
		Schema:     v.favoriteDraft.Schema,
		At:         time.Now(),
	}
}

// saveFavoriteFromForm 校验并落盘。成功后表单重新取当前页签那一段：留着刚存的名字，
// 下一次「确认」会撞在自己刚起的那个名字上，而那是最容易被读成 bug 的一句报错。
func (v *View) saveFavoriteFromForm() {
	if !v.favoritesOpen {
		return
	}
	v.ensureSQLFavorites()
	if v.favoriteUnavailable() {
		return
	}
	candidate := v.favoriteForm()
	if msg := validateSQLFavorite(v.favorites, candidate); msg != "" {
		v.favoriteError = msg
		return
	}
	v.favorites = addSQLFavorite(v.favorites, candidate)
	v.favoriteError = ""
	if !v.persistSQLFavorites() {
		return
	}
	v.setStatus("已收藏 " + candidate.Name + "：点工具栏的星形可以按名字找回来")
	v.resetFavoriteForm()
}

// deleteFavorite 按名字删掉一条并写回。
func (v *View) deleteFavorite(name string) {
	v.ensureSQLFavorites()
	if v.favoriteUnavailable() {
		return
	}
	before := len(v.favorites)
	v.favorites = removeSQLFavorite(v.favorites, name)
	if len(v.favorites) == before {
		return
	}
	if !v.persistSQLFavorites() {
		return
	}
	v.setStatus("已删除收藏 " + name)
}

// collectHistoryFavorite 是历史行内那颗 ☆ 的动作：把那一行的脚本直接收进收藏，
// 名字取首行预览。选这一颗的位置的理由在 §6.26 待拍 ②：「从历史里挑一条留起来」
// 是收藏最高频的来源，要先开收藏弹窗再手抄一遍正文等于没有入口。
//
// 收完**不关弹窗**：连着收几条是这一路的常态，每收一条就要重新点开、重新等一次
// 读盘，那不如没有这个按钮。星标随之换成实心（`sqlFavoriteBodyIndex` 读的是同一份
// 内存副本），用户点一下就知道这行已经留住了。
func (v *View) collectHistoryFavorite(entry db.HistoryEntry) {
	v.ensureSQLFavorites()
	if v.favoriteUnavailable() {
		return
	}
	name := favoriteDefaultName(entry.Statement)
	if i := sqlFavoriteBodyIndex(v.favorites, entry.Statement); i >= 0 {
		// 已经收过：把那条的名字报出来，而不是再存一条同名后缀的副本。
		v.setStatus("这段脚本已经在收藏里：" + v.favorites[i].Name)
		return
	}
	candidate := SQLFavorite{
		// 自动命名没有「改一个字」的机会，所以重名在这里加后缀而不是报错：
		// 两段首行相同的历史是常态，报一句「名字已存在」是把死路留给用户。
		Name:       uniqueSQLFavoriteName(v.favorites, name),
		Body:       entry.Statement,
		Connection: entry.ConnectionID,
		Database:   "",
		Schema:     "",
		At:         time.Now(),
	}
	if msg := validateSQLFavorite(v.favorites, candidate); msg != "" {
		v.setStatus(msg)
		return
	}
	v.favorites = addSQLFavorite(v.favorites, candidate)
	if !v.persistSQLFavorites() {
		return
	}
	v.setStatus("已收藏 " + candidate.Name)
}

// openFavoriteInPage 把一条收藏开成**新页签**（待拍 ⑥）：不覆盖当前页签，
// 用户正在写的东西不该因为点了一下收藏就没了——与 `loadHistoryEntry` 同一条理由。
//
// 三格作用域都要回填，包括 `Schema`：PG 的页签目标是（库, Schema）两格（§6.14.1 ③），
// 只回填连接的那条路会丢 search_path，那段脚本里的非限定表名回到页签后解析到别的
// Schema 上。历史那一路有这个已知缺口（本笔不顺手改，见 §6.26「顺带查实的一条」），
// 收藏这一路不能带上它。
func (v *View) openFavoriteInPage(favorite SQLFavorite) {
	missing := v.favoriteMissingAsset(favorite)
	page := v.newPage(v.favoriteTabTitle(favorite.Name), favorite.Body)
	if favorite.Connection != "" {
		page.Connection = favorite.Connection
	}
	if favorite.Database != "" {
		page.Database = favorite.Database
	}
	page.Schema = favorite.Schema
	v.syncDatabaseOptions()
	v.syncEnvironmentSelection()
	// 待拍 ⑦：绑的资产没了也照开（拒绝打开的话用户连正文都拿不到），但**不自动换
	// 资产**——静默把一条 SQL 拨到另一台机器上跑，比打不开严重得多。
	page.Status = "来自查询收藏：" + favorite.Name
	if missing != "" {
		// 这一句同时落在状态栏与那一页的状态格里：状态栏会被下一次操作冲掉，
		// 而这一页签是用户要拿去执行的那个。
		page.Status = missing
	}
	v.closeFavoriteDialog()
	if missing != "" {
		v.setStatus(missing)
		return
	}
	v.setStatus("已在查询页签中打开收藏 " + favorite.Name)
}

// favoriteMissingAsset 检查这条收藏绑的资产还在不在，返回要点名的那句话（"" 表示没问题）。
//
// 判据是**资产名解不出 profile**，不是「页签连不上」：连接失败有它自己的报错，
// 这里只管「设置里那个名字已经被人删掉了」这一种。
func (v *View) favoriteMissingAsset(favorite SQLFavorite) string {
	if favorite.Connection == "" || v.profileByName(favorite.Connection) != nil {
		return ""
	}
	return "收藏绑的资产「" + favorite.Connection + "」已不存在，请重选连接（正文已打开，未自动换资产）"
}

// favoriteTabTitle 用收藏名做标题，且不重复。收藏名之间按判重键不会撞，
// 但页签上可能已经开过同名的那一条，也可能有一个手工建的同名页签。
func (v *View) favoriteTabTitle(name string) string {
	taken := make(map[string]bool, len(v.pages))
	for _, page := range v.pages {
		taken[page.Title] = true
	}
	if !taken[name] {
		return name
	}
	for i := 2; ; i++ {
		candidate := name + " (" + strconv.Itoa(i) + ")"
		if !taken[candidate] {
			return candidate
		}
	}
}

func (v *View) ensureFavoriteRows(n int) {
	if len(v.favoriteRows) >= n {
		v.favoriteRows = v.favoriteRows[:n]
		return
	}
	for len(v.favoriteRows) < n {
		v.favoriteRows = append(v.favoriteRows, &favoriteRow{
			remove: components.NewIconButton(icons.IconX, "删除这条收藏"),
		})
	}
}

func (v *View) layoutFavoriteModal(gtx gio.Context, th *theme.Theme) gio.Dimensions {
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
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFavoriteHeader(gtx, th) }),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						return gio.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return v.layoutFavoriteBody(gtx, th)
						})
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFavoriteFooter(gtx, th) }),
				)
			})
		}),
	)
}

func (v *View) layoutFavoriteHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	hint := "已存 " + strconv.Itoa(len(v.favorites)) + " 条：点一行开成新页签（连同当时那个库与 Schema）"
	return components.Band(gtx, theme.HeaderRowHeight, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return icons.Draw(gtx, icons.IconStar, theme.ColorPrimary, unit.Dp(15))
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(8)}.Layout(gtx, favoriteLabel(th, "查询收藏", theme.ColorOnSurface, theme.FontBody, font.SemiBold).Layout)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				lbl := favoriteLabel(th, hint, theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal)
				lbl.MaxLines = 1
				return gio.Inset{Left: unit.Dp(10)}.Layout(gtx, lbl.Layout)
			}),
			gio.Flexed(1, favoriteSpring),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.favoriteClose.Layout(gtx, th) }),
		)
	})
}

func (v *View) layoutFavoriteBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.ensureFavoriteRows(len(v.favorites))
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutFavoriteList(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return gio.Spacer{Width: unit.Dp(12)}.Layout(gtx) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFavoriteForm(gtx, th) }),
	)
}

func (v *View) layoutFavoriteList(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if len(v.favorites) == 0 {
		return v.layoutFavoriteEmptyList(gtx, th)
	}
	// 两份快照：行内 × 的回调会在 List 遍历途中删掉一条，本帧剩下的行必须按删之前
	// 的下标走完（与模板列表、执行存储过程弹窗的参数表同一条口径）。
	items := v.favorites
	rows := v.favoriteRows
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFavoriteListHead(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				listStyle := material.List(th.Theme, &v.favoriteList)
				listStyle.AnchorStrategy = material.Overlay
				listStyle.Track.Color = theme.ColorSurfaceContainerHigh
				listStyle.Indicator.Color = theme.ColorPrimary
				listStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer
				dims := listStyle.Layout(gtx, len(items), func(gtx gio.Context, index int) gio.Dimensions {
					return v.layoutFavoriteRow(gtx, th, items[index], rows[index])
				})
				dims.Size.X = gtx.Constraints.Max.X
				return dims
			}),
		)
	})
}

// layoutFavoriteEmptyList 是零条收藏时的占位。整块边框留着，是为了让这一列的宽度
// 与有内容时一致——否则第一次打开弹窗会看到表单横向跳一下。
func (v *View) layoutFavoriteEmptyList(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.UniformInset(unit.Dp(10)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "还没有收藏。\n\n右边那块已经填好当前页签要收的这一段，\n改个名字点「确认」就存下来；\n查询历史里每一行右侧那颗 ☆ 可以一行收一条。")
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = theme.FontSmall
			return lbl.Layout(gtx)
		})
	})
}

func (v *View) layoutFavoriteListHead(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	height := gtx.Dp(theme.RowHeight)
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(favoriteHeadCell(th, "收藏名", favoriteNameColumn)),
			gio.Rigid(favoriteHeadCell(th, "作用域", favoriteScopeColumn)),
			gio.Rigid(favoriteHeadCell(th, "收藏于", favoriteTimeColumn)),
			gio.Flexed(1, favoriteHeadCell(th, "正文", 0)),
			gio.Rigid(favoriteHeadCell(th, "", favoriteKickColumn)),
		)
	})
}

// favoriteHeadCell 定宽列把 Min.X 与 Max.X 一起钉住；弹性列（width 传 0）必须把
// Min.X 抬到 Max.X，否则 Gio 按子项回报尺寸排布，右侧的列会贴回文字尾巴
// （与 `snippetHeadCell` 同一条，`snippet_dialog.go:311-315`）。
func favoriteHeadCell(th *theme.Theme, label string, width unit.Dp) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		lbl := favoriteLabel(th, label, theme.ColorOnSurfaceVariant, theme.FontSmall, font.SemiBold)
		lbl.MaxLines = 1
		if width > 0 {
			gtx.Constraints.Min.X = gtx.Dp(width)
			gtx.Constraints.Max.X = gtx.Dp(width)
			return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(4)}.Layout(gtx, lbl.Layout)
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(4)}.Layout(gtx, lbl.Layout)
	}
}

func (v *View) layoutFavoriteRow(gtx gio.Context, th *theme.Theme, favorite SQLFavorite, row *favoriteRow) gio.Dimensions {
	height := gtx.Dp(theme.RowHeight)
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height
	// 一条按下会**同时**进父子两块的 Clickable（Gio 只在有人设 Grab 时才独占，见
	// `io/pointer/doc.go` 的 Disambiguation），所以「点 × 不顺便开页签」必须在代码里排。
	// 这里不能像历史那一行那样写成 `if 内 / else if 外`：那颗 × 是 components.IconButton，
	// 它在自己的 Layout 里排空按下并触发 OnClick，排版前先去读它等于把那颗按钮吞掉
	// （连「焦点归还原持有者」一起丢）。于是整行的按下先攒进 clicked，等本行排版完
	// （× 在这期间通过 OnClick 报过话）再决定要不要开页签。
	deleted := false
	// 回调按名字绑，且每帧重绑：切片删过之后，留在旧闭包里的下标指向的是另一条。
	row.remove.OnClick = func() {
		deleted = true
		v.deleteFavorite(favorite.Name)
	}
	// Clicked 必须在 Layout **之前**读（`history_dialog.go:337-339` 那条同一口径）：
	// Clickable.Layout 内部第一件事就是把本帧的点击事件排空、且忽略返回值。
	clicked := row.click.Clicked(gtx)
	dims := row.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		// 悬停电平在绘制回调里读：Clickable.Layout 先排空本帧事件才调闭包，闭包外
		// 读到的是上一帧的真值，底色会慢一帧（`home/view.go:613-620` 同一口径）。
		bg, ink := components.OptionVisual(false, row.click.Hovered())
		return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(favoriteCell(th, favorite.Name, ink, favoriteNameColumn, font.SemiBold)),
				gio.Rigid(favoriteCell(th, favoriteScopeText(favorite), theme.ColorOnSurfaceVariant, favoriteScopeColumn, font.Normal)),
				gio.Rigid(favoriteCell(th, favoriteTimeLabel(favorite), theme.ColorOnSurfaceVariant, favoriteTimeColumn, font.Normal)),
				gio.Flexed(1, favoriteCell(th, favoritePreview(favorite.Body), theme.ColorOutline, 0, font.Normal)),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Right: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return row.remove.Layout(gtx, th)
					})
				}),
			)
		})
	})
	if clicked && !deleted {
		v.openFavoriteInPage(favorite)
	}
	return dims
}

// favoriteCell 是列表的一格，MaxLines=1 让超长内容收进省略号而不是把行撑高。
func favoriteCell(th *theme.Theme, value string, ink color.NRGBA, width unit.Dp, weight font.Weight) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		if width > 0 {
			gtx.Constraints.Min.X = gtx.Dp(width)
			gtx.Constraints.Max.X = gtx.Dp(width)
		} else {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
		}
		return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := favoriteLabel(th, value, ink, theme.FontSmall, weight)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		})
	}
}

func (v *View) layoutFavoriteForm(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	width := gtx.Dp(favoriteFormWidth)
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(favoriteFormLabel(th, "收藏名（唯一键，重名不覆盖）")),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.favoriteName.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
		gio.Rigid(favoriteFormLabel(th, "打开时回填的作用域")),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFavoriteScope(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
		gio.Rigid(favoriteFormLabel(th, "正文（带占位符原样存，参数值不落盘）")),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutFavoriteEditor(gtx, th) }),
	)
}

// layoutFavoriteScope 是那一格只读的草稿作用域。做成文本而不是三颗下拉：这一路要的
// 是「留住我现在这个作用域」，能在弹窗里改作用域的话，用户改完看到的那一格和
// 点「确认」之后落盘的那一份就不是同一个东西了（要换就回编辑器换页签的连接）。
func (v *View) layoutFavoriteScope(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	height := gtx.Dp(22)
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := favoriteLabel(th, favoriteScopeText(v.favoriteDraft), theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal)
			lbl.MaxLines = 1
			return gio.Center.Layout(gtx, lbl.Layout)
		})
	})
}

// layoutFavoriteEditor 是那块多行正文框。高度由外层的 Flexed 给；纵向内缩要吃掉
// 降部，所以留给编辑器的裁剪带高就是框高减去这道内缩（见 SingleLineEditor 的记录）。
func (v *View) layoutFavoriteEditor(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.favoriteBody.SingleLine = false
	components.KeepFocusHome(gtx, &v.favoriteBody)
	ed := material.Editor(th.Theme, &v.favoriteBody, "SELECT TOP 100 * FROM dbo.orders")
	ed.Color = theme.ColorOnSurface
	ed.HintColor = theme.ColorOutline
	ed.SelectionColor = theme.ColorTextSelection
	ed.Font = theme.CurrentEditorFont()
	ed.TextSize = theme.CurrentEditorTextSize()
	ed.LineHeight = theme.CurrentEditorLineHeight()
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.UniformInset(unit.Dp(theme.Pad6)).Layout(gtx, ed.Layout)
	})
}

func (v *View) layoutFavoriteFooter(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		children := []gio.FlexChild{}
		if message := firstNonEmptyString(v.favoriteError, v.favoritesErr); message != "" {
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
				gio.Flexed(1, favoriteSpring),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.favoriteCancel.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.favoriteOK.Layout(gtx, th) }),
			)
		}))
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
	})
}

func favoriteLabel(th *theme.Theme, value string, ink color.NRGBA, size unit.Sp, weight font.Weight) material.LabelStyle {
	lbl := material.Body1(th.Theme, value)
	lbl.Color = ink
	lbl.TextSize = size
	lbl.Font.Weight = weight
	return lbl
}

// favoriteFormLabel 是编辑区上方那行小字。它必须返回 Rigid 用的 gio.Widget，
// 而不是自己布局——Flex 的子项槽位要的是函数。
func favoriteFormLabel(th *theme.Theme, value string) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		lbl := favoriteLabel(th, value, theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal)
		lbl.MaxLines = 1
		return gio.Inset{Bottom: unit.Dp(3)}.Layout(gtx, lbl.Layout)
	}
}

// favoriteSpring 是横向 Flex 里把后续控件顶到右边缘的弹性占位：必须是 Flexed 而不是
// 「回报整宽的 Rigid」，否则按钮会被塞进 Max.X=0 的约束里（`snippet_dialog.go` 末尾
// 那条 snippetSpring 的记录同一口径）。
func favoriteSpring(gtx gio.Context) gio.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return gio.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Min.Y)}
}
