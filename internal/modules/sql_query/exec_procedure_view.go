package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"image"
	"image/color"
	"io"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	gio "gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/db"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// execProcParamRow 是参数表格里的一行控件。控件跟着行走，删一行控件一起消失，
// 不会出现「第 3 行的输入框显示第 2 行的值」这种错位。
type execProcParamRow struct {
	param  *execProcParam
	name   components.TextField
	typ    components.TextField
	value  components.TextField
	dir    *components.SelectBox
	box    widget.Bool
	remove *components.IconButton
}

// 参数表的列宽。只有「值」一列是弹性的，其余定宽；表头与数据行共用同一组常量
// 才对得齐。
const (
	execProcNameWidth = unit.Dp(150)
	execProcTypeWidth = unit.Dp(112)
	execProcDirWidth  = unit.Dp(88)
	execProcKickWidth = unit.Dp(28)
	// execProcVisibleRows 是参数表的高度上限，再多就滚动。
	execProcVisibleRows = 6
)

// openExecProcedure 打开弹窗并异步读取形参。
//
// 目录读取失败不挡路：退化成手工填参，并把数据库的原话留在提示条里，用户能自己
// 判断是「没权限」还是「这个过程确实不带参数」。
func (v *View) openExecProcedure(node *SchemaNode) {
	if node == nil || node.Kind != SchemaProcedure || v.execProcOpen {
		return
	}
	profile, databaseName, _, _, err := v.schemaActionTarget(node)
	if err != nil {
		v.setStatus("执行存储过程失败: " + err.Error())
		return
	}
	v.execProcLoadEpoch++
	v.execProcOpen = true
	v.execProcNode = node
	v.execProcProfile = profile
	v.execProcDatabase = databaseName
	v.execProcObject = execProcObjectName(node, profile)
	v.execProcRows = nil
	v.execProcResult = ResultSet{}
	v.execProcOut = ResultSet{}
	v.execProcGrid = nil
	v.execProcOutGrid = nil
	v.execProcError = ""
	v.execProcNote = ""
	v.execProcMessages = ""
	v.execProcFinished = false
	v.execProcElapsed = 0
	v.startExecProcParamLoad()
}

func (v *View) closeExecProcedure() {
	if v.execProcBusy {
		return
	}
	v.execProcLoadEpoch++
	v.execProcOpen = false
	v.execProcNode = nil
	v.execProcProfile = nil
	v.execProcRows = nil
	v.execProcCancel = nil
}

// execProcObjectName 生成调用目标名。各家库的引号规则不同，且 MySQL 的限定名
// 已经带反引号，不能再过一遍通用加引号逻辑，否则双重转义。
func execProcObjectName(node *SchemaNode, profile *config.ConnectionProfile) string {
	schema, object := schemaObjectParts(node)
	if profile == nil {
		return quoteMSSQLIdentifier(object)
	}
	switch profile.Type {
	case config.ProfileMySQL:
		return mysqlQualifiedName(firstNonEmptyString(schema, node.DatabaseOrPayload()), object)
	case config.ProfileOracle:
		if owner := firstNonEmptyString(schema, node.Payload); owner != "" {
			return quoteOracleIdentifier(owner) + "." + quoteOracleIdentifier(object)
		}
		return quoteOracleIdentifier(object)
	case config.ProfilePostgres:
		// PG 的标识符折**小写**（与 Oracle 相反），未加引号建的过程名在这里必须原样
		// 引用；加引号则原样保留。两处都靠 quotePostgresIdentifier 的双写转义。
		if schema != "" {
			return quotePostgresIdentifier(schema) + "." + quotePostgresIdentifier(object)
		}
		return quotePostgresIdentifier(object)
	default:
		if schema != "" {
			return quoteMSSQLIdentifier(schema) + "." + quoteMSSQLIdentifier(object)
		}
		return quoteMSSQLIdentifier(object)
	}
}

func (v *View) startExecProcParamLoad() {
	node := v.execProcNode
	profile := v.execProcProfile
	if node == nil || profile == nil {
		return
	}
	driver, dsn, err := v.buildDSN(profile)
	if err != nil {
		v.execProcError = err.Error()
		return
	}
	v.execProcReading = true
	v.execProcNote = "正在读取参数定义..."
	v.execProcError = ""
	databaseName := v.execProcDatabase
	v.execProcLoadEpoch++
	loadEpoch := v.execProcLoadEpoch
	go func() {
		started := time.Now()
		ctx, cancel := context.WithTimeout(v.lifecycleContext(), execProcedureTimeout)
		defer cancel()
		metas, err := fetchProcedureParameters(ctx, driver, dsn, profile, databaseName, node)
		v.enqueueLoadResult(func() {
			if !v.execProcOpen || v.execProcLoadEpoch != loadEpoch ||
				v.execProcNode != node || v.execProcProfile != profile {
				return
			}
			v.execProcReading = false
			v.execProcNote = ""
			elapsed := time.Since(started)
			if err != nil {
				v.execProcError = "读取参数失败：" + err.Error()
				v.setStatus("读取参数失败 (" + execProcDurationText(elapsed) + ")")
				return
			}
			v.setExecProcParams(metas)
			v.setStatus(fmt.Sprintf("已读取 %d 个参数 (%s)", len(metas), execProcDurationText(elapsed)))
		})
	}()
}

// fetchProcedureParameters 独立成函数，是为了让「读目录」这条路径能在测试里被一个
// 假目标替代，而不必真连数据库。
func fetchProcedureParameters(ctx context.Context, driver, dsn string, profile *config.ConnectionProfile, databaseName string, node *SchemaNode) ([]procParamMeta, error) {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := prepareSchemaActionTarget(ctx, conn, profile, databaseName); err != nil {
		return nil, err
	}
	return readProcedureParameters(ctx, conn, profile.Type, node, databaseName)
}

func (v *View) setExecProcParams(metas []procParamMeta) {
	v.execProcRows = nil
	for _, meta := range metas {
		meta := meta
		v.appendExecProcRow(&meta)
	}
}

func (v *View) appendExecProcRow(meta *procParamMeta) *execProcParamRow {
	row := &execProcParamRow{}
	if meta == nil {
		row.param = &execProcParam{Manual: true, Direction: procParamIn}
	} else {
		row.param = &execProcParam{
			Name:      meta.Name,
			Type:      meta.Type,
			BaseType:  meta.BaseType,
			CharLen:   meta.CharLen,
			Direction: meta.Direction,
		}
	}
	row.name.Placeholder = "参数名"
	row.typ.Placeholder = "类型"
	row.value.Placeholder = "值（留空按 NULL）"
	row.dir = components.NewSelectBox(procParamDirectionLabels, "")
	row.dir.Selected = row.param.Direction
	row.remove = components.NewIconButton(icons.IconX, "删除该参数")
	row.remove.Ghost = true
	v.execProcRows = append(v.execProcRows, row)
	return row
}

func (v *View) addExecProcParam() {
	if v.execProcBusy {
		return
	}
	v.appendExecProcRow(nil)
}

func (v *View) removeExecProcParam(index int) {
	if v.execProcBusy || index < 0 || index >= len(v.execProcRows) {
		return
	}
	v.execProcRows = append(v.execProcRows[:index], v.execProcRows[index+1:]...)
}

func (v *View) execProcParams() []*execProcParam {
	params := make([]*execProcParam, 0, len(v.execProcRows))
	for _, row := range v.execProcRows {
		params = append(params, row.param)
	}
	return params
}

// execProcScriptText 是当前填参状态对应的脚本。预览、复制、送进页签三条路径共用它，
// 于是剪贴板里的文本和真正执行出去的东西不会说两套话。
func (v *View) execProcScriptText() (string, error) {
	if v.execProcProfile == nil || v.execProcNode == nil {
		return "", fmt.Errorf("尚未选择存储过程")
	}
	return execProcedureCall{
		Profile: v.execProcProfile,
		Object:  v.execProcObject,
		Params:  v.execProcParams(),
	}.script()
}

func (v *View) copyExecProcScript(gtx gio.Context) {
	script, err := v.execProcScriptText()
	if err != nil {
		v.execProcError = err.Error()
		return
	}
	gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(script))})
	v.setStatus("已复制执行脚本")
}

// openExecProcInTab 把脚本放进新的查询页签。连接与数据库都按对象树节点带上，
// 否则新页会落在工具栏当前选中的连接上，跑的是别处的同名过程。
func (v *View) openExecProcInTab() {
	if v.execProcProfile == nil || v.execProcNode == nil {
		return
	}
	if msg := validateExecProcParams(v.execProcProfile.Type, v.execProcParams()); msg != "" {
		v.execProcError = msg
		return
	}
	script, err := v.execProcScriptText()
	if err != nil {
		v.execProcError = err.Error()
		return
	}
	page := v.newPage(schemaObjectLeafName(v.execProcNode)+"_exec.sql", script)
	page.Connection = v.execProcNode.Connection
	if page.Connection == "" {
		page.Connection = v.execProcProfile.Name
	}
	page.Database = v.execProcDatabase
	v.syncDatabaseOptions()
	v.syncEnvironmentSelection()
	page.Status = "已生成执行脚本"
	v.execProcOpen = false
	v.setStatus("已在查询页签中打开 " + page.Title)
}

// procedureCaller 是「把这一次弹窗调用跑出去」那一步的注入点，只为闸门而设。
//
// 有了它，测试就能整条走真实接线（UI 线程拍快照 → 执行 → 落历史），而不是在测试里
// 另抄一遍参数拼装：§6.20.14 变异 ⑨ 那一条教训——闸门在自己家里重抄生产接线，
// 生产坏了闸门照绿。签名与 runProcedureCall 逐字相同，所以真函数直接当值传进来。
type procedureCaller func(ctx context.Context, driver, dsn string, profile *config.ConnectionProfile,
	databaseName string, call execProcedureCall, limit int) (execProcedureOutcome, error)

func (v *View) runExecProcedure() {
	v.runExecProcedureWith(runProcedureCall)
}

func (v *View) runExecProcedureWith(run procedureCaller) {
	if v.execProcBusy || v.execProcProfile == nil {
		return
	}
	params := v.execProcParams()
	if msg := validateExecProcParams(v.execProcProfile.Type, params); msg != "" {
		v.execProcError = msg
		v.setStatus("参数校验未通过")
		return
	}
	driver, dsn, err := v.buildDSN(v.execProcProfile)
	if err != nil {
		v.execProcError = err.Error()
		return
	}
	call := execProcedureCall{Profile: v.execProcProfile, Object: v.execProcObject, Params: params}
	objectName := schemaObjectLeafName(v.execProcNode)
	databaseName := v.execProcDatabase
	// 历史那一行的两个输入也在 UI 线程拍成快照：masked() 读的是 param.Value 这些活对象，
	// 协程里回头再读就成了"执行完之后又去看界面"——这会儿用户已经把参数改过了。
	// 建不出脚本（只有"不支持的方言"这一种可能）时**宁可少一行账，也不写一句假脚本**，
	// 所以错误留着往下判，不去挤 execProcError：那一句是给人看的执行报错，账本坏了不该拦执行。
	historyScript, historyScriptErr := call.masked().script()
	historyScope := procedureHistoryScope(v.execProcNode, v.execProcProfile)
	v.execProcBusy = true
	v.execProcError = ""
	v.execProcMessages = ""
	v.execProcFinished = false
	v.setStatus("正在执行 " + objectName + "...")

	ctx, cancel := context.WithTimeout(v.lifecycleContext(), execProcedureTimeout)
	v.execProcCancel = cancel
	go func() {
		started := time.Now()
		outcome, runErr := run(ctx, driver, dsn, call.Profile, databaseName, call, v.queryRowLimit)
		elapsed := time.Since(started)
		canceled := ctx.Err() == context.Canceled
		if historyScriptErr == nil {
			// 取消与失败都照记一行，状态格沿用 queryHistoryRunStatus 那一档：页签被取消的
			// 那次也留下一行"context canceled"，两类动作在这一点上口径必须一致。
			recordSQLHistory(db.KindSQLProcedure, historyScope, historyScript,
				queryHistoryRunStatus(runErr), int64(len(outcome.Result.Rows)), elapsed)
		}
		v.enqueueLoadResult(func() {
			v.execProcBusy = false
			v.execProcCancel = nil
			v.execProcElapsed = elapsed
			v.execProcFinished = true
			if runErr != nil {
				v.execProcGrid = nil
				v.execProcOutGrid = nil
				v.execProcResult = ResultSet{}
				v.execProcOut = ResultSet{}
				if canceled {
					v.execProcMessages = "已取消执行。"
					v.setStatus("已取消执行 " + objectName)
					return
				}
				v.execProcError = runErr.Error()
				v.execProcMessages = runErr.Error()
				v.setStatus("执行失败 (" + execProcDurationText(elapsed) + ")")
				return
			}
			v.execProcResult = outcome.Result
			v.execProcOut = outcome.Out
			v.execProcGrid = execProcGridFor(outcome.Result)
			v.execProcOutGrid = execProcGridFor(outcome.Out)
			v.execProcMessages = execProcMessageText(outcome, elapsed, v.queryRowLimit)
			v.setStatus("已执行 " + objectName)
		})
	}()
}

func (v *View) cancelExecProcedure() {
	if v.execProcCancel != nil {
		v.execProcCancel()
		v.setStatus("正在取消执行...")
	}
}

// execProcMessageText 是执行完落在消息区的那几行。
func execProcMessageText(outcome execProcedureOutcome, elapsed time.Duration, limit int) string {
	lines := []string{"执行完成，耗时 " + execProcDurationText(elapsed) + "。"}
	if len(outcome.Result.Rows) > 0 {
		suffix := ""
		if outcome.Result.Truncated {
			suffix = fmt.Sprintf("（已达 %d 行上限，后续行未读取）", limit)
		}
		lines = append(lines, fmt.Sprintf("结果集 %d 行 %d 列%s。", len(outcome.Result.Rows), len(outcome.Result.Columns), suffix))
	} else {
		lines = append(lines, "该存储过程没有返回结果集。")
	}
	if len(outcome.Out.Rows) > 0 {
		lines = append(lines, fmt.Sprintf("输出参数 %d 个，见「输出参数」表。", len(outcome.Out.Rows)))
	}
	return strings.Join(lines, "\n")
}

func execProcDurationText(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}

// execProcGridFor 把结果集摊成网格模型。单元格直接复用 ResultSet 里的字符串：
// 拷一份等于把已经按行数上限裁过的数据再存一遍。
func execProcGridFor(rs ResultSet) *components.DataGrid {
	if len(rs.Columns) == 0 {
		return nil
	}
	return components.NewDataGrid(execProcGridColumns(rs), execProcGridRows(rs))
}

func execProcGridColumns(rs ResultSet) []components.Column {
	cols := make([]components.Column, 0, len(rs.Columns))
	for _, column := range rs.Columns {
		// 结果网格与输出参数网格共用这份列定义，两处一起开筛选。
		cols = append(cols, components.Column{Title: column.Name, Sortable: true, Filterable: true})
	}
	return cols
}

func execProcGridRows(rs ResultSet) []components.Row {
	rows := make([]components.Row, 0, len(rs.Rows))
	for _, line := range rs.Rows {
		rows = append(rows, components.Row{Cells: line})
	}
	return rows
}

// processExecProcKeys 让 Esc 关掉弹窗，与重命名弹窗同一套手感。
//
// 这里刻意不按焦点过滤：弹窗刚打开时没有任何控件持焦，把 Esc 绑在某个输入框上就
// 成了「先点一下才关得掉」。下拉展开时让位给下拉自己处理，否则一次 Esc 会同时收起
// 下拉和关掉弹窗——Gio 的按键队列是每条过滤器各一份，不是独占的。
func (v *View) processExecProcKeys(gtx gio.Context) {
	if v.execProcDropdownOpen() {
		return
	}
	for {
		e, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			return
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		v.closeExecProcedure()
		return
	}
}

func (v *View) execProcDropdownOpen() bool {
	for _, row := range v.execProcRows {
		if row != nil && row.dir != nil && row.dir.Open() {
			return true
		}
	}
	return false
}

// layoutExecProcModal 渲染弹窗。尺寸 900x660dp，窗口更小时向内收。
// 参数表最多 6 行后滚动，剩下的整块给结果区：把结果挤成三行高的表格，
// 还不如让用户去查询页签里看。
func (v *View) layoutExecProcModal(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	margin := gtx.Dp(unit.Dp(12))
	width := gtx.Dp(unit.Dp(900))
	if max := gtx.Constraints.Max.X - margin*2; max > 0 && width > max {
		width = max
	}
	height := gtx.Dp(unit.Dp(660))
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
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutExecProcHeader(gtx, th) }),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						return gio.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return v.layoutExecProcBody(gtx, th)
						})
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutExecProcFooter(gtx, th) }),
				)
			})
		}),
	)
}

func (v *View) layoutExecProcHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	name := ""
	if v.execProcNode != nil {
		name = schemaNodeDisplayName(v.execProcNode)
		if v.execProcDatabase != "" {
			name = v.execProcDatabase + " / " + name
		}
	}
	v.execProcHeaderClose.Disabled = v.execProcBusy
	return components.Band(gtx, theme.HeaderRowHeight, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return icons.Draw(gtx, icons.IconZap, theme.ColorPrimary, unit.Dp(15))
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(8)}.Layout(gtx, execProcLabel(th, "执行存储过程", theme.ColorOnSurface, theme.FontBody, font.SemiBold, 1).Layout)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				if name == "" {
					return gio.Dimensions{}
				}
				return gio.Inset{Left: unit.Dp(10)}.Layout(gtx, execProcLabel(th, name, theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal, 1).Layout)
			}),
			gio.Flexed(1, execProcSpring),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.execProcHeaderClose.Layout(gtx, th)
			}),
		)
	})
}

// execProcLabel 是弹窗里通用的文本样式。maxLines 传 1 得到单行省略号，
// 传 0 表示按宽度自由折行（消息区要用）。
func execProcLabel(th *theme.Theme, value string, ink color.NRGBA, size unit.Sp, weight font.Weight, maxLines int) material.LabelStyle {
	lbl := material.Body1(th.Theme, value)
	lbl.Color = ink
	lbl.TextSize = size
	lbl.Font.Weight = weight
	lbl.MaxLines = maxLines
	if maxLines != 1 {
		lbl.WrapPolicy = text.WrapWords
	}
	return lbl
}

// execProcSpring 是横向 Flex 里把后续控件顶到右边缘的弹性占位。
//
// 必须是 Flexed 而不是「回报整宽的 Rigid」：Gio 先量完所有 Rigid 才轮到的 Flexed，
// 一个报满整宽的 Rigid 会把后面的按钮塞进 Max.X=0 的约束里，再按它回报的自然宽度
// 摆到容器外面——按钮于是彻底消失，而不是留在右边。
func execProcSpring(gtx gio.Context) gio.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return gio.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Min.Y)}
}

func (v *View) layoutExecProcBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	children := []gio.FlexChild{
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutExecProcTarget(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutExecProcParamHeader(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutExecProcParamTable(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutExecProcBanners(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutExecProcScriptRow(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutExecProcActionRow(gtx, th) }),
	}
	if v.execProcFinished {
		children = append(children,
			gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutExecProcResults(gtx, th) }),
		)
	} else {
		children = append(children, gio.Flexed(1, gio.Spacer{Height: unit.Dp(4)}.Layout))
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
}

func (v *View) layoutExecProcTarget(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.execProcRead.Label = "读取参数"
	if v.execProcReading {
		v.execProcRead.Label = "读取中..."
	}
	v.execProcRead.Disabled = v.execProcReading || v.execProcBusy
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return execProcLabel(th, "存储过程", theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal, 1).Layout(gtx)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(8)}.Layout(gtx, execProcLabel(th, v.execProcObject, theme.ColorOnSurface, theme.FontBody, font.SemiBold, 1).Layout)
		}),
		gio.Flexed(1, execProcSpring),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.execProcRead.Layout(gtx, th)
		}),
	)
}

func (v *View) layoutExecProcParamHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	title := fmt.Sprintf("参数 (%d)", len(v.execProcRows))
	if v.execProcReading {
		title = "参数 (读取中...)"
	}
	v.execProcAdd.Label = "添加参数"
	v.execProcAdd.Kind = components.ButtonText
	v.execProcAdd.Disabled = v.execProcBusy
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return execProcLabel(th, title, theme.ColorOnSurface, theme.FontSmall, font.SemiBold, 1).Layout(gtx)
		}),
		gio.Flexed(1, execProcSpring),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.execProcAdd.Layout(gtx, th)
		}),
	)
}

func (v *View) layoutExecProcParamTable(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if len(v.execProcRows) == 0 {
		if v.execProcReading {
			return gio.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
		}
		body := "该存储过程没有参数，可直接执行。"
		if v.execProcError != "" {
			body = "参数表为空，可点右上角「添加参数」手工填写。"
		}
		return gio.UniformInset(unit.Dp(2)).Layout(gtx, execProcLabel(th, body, theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal, 0).Layout)
	}
	visible := len(v.execProcRows)
	if visible > execProcVisibleRows {
		visible = execProcVisibleRows
	}
	rowHeight := gtx.Dp(execProcRowHeight())
	headerHeight := gtx.Dp(theme.HeaderRowHeight)
	locked := v.execProcBusy
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.layoutExecProcParamHead(gtx, th, headerHeight)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				gtx.Constraints.Min.Y = rowHeight * visible
				gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
				v.execProcList.Axis = gio.Vertical
				// 行内 × 的回调会在 List 遍历途中删掉这一行。本帧的遍历必须走删
				// 之前的快照，否则后面的下标就捅到切片外面去了。
				rows := v.execProcRows
				listStyle := material.List(th.Theme, &v.execProcList)
				listStyle.AnchorStrategy = material.Overlay
				listStyle.Track.Color = theme.ColorSurfaceContainerHigh
				listStyle.Indicator.Color = theme.ColorPrimary
				listStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer
				dims := listStyle.Layout(gtx, len(rows), func(gtx gio.Context, index int) gio.Dimensions {
					return v.layoutExecProcParamRow(gtx, th, rows[index], index, locked, rowHeight)
				})
				dims.Size.X = gtx.Constraints.Max.X
				return dims
			}),
		)
	})
}

// execProcRowHeight 跟输入框走（28dp）而不是表格默认的 26dp：值那一列是输入框，
// 压到 26dp 会把文字顶到边框上。
func execProcRowHeight() unit.Dp {
	return theme.InputHeight
}

func (v *View) layoutExecProcParamHead(gtx gio.Context, th *theme.Theme, height int) gio.Dimensions {
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(execProcHeadCell(th, "参数名", execProcNameWidth)),
			gio.Rigid(execProcHeadCell(th, "类型", execProcTypeWidth)),
			gio.Flexed(1, execProcHeadCell(th, "值", 0)),
			gio.Rigid(execProcHeadCell(th, "方向", execProcDirWidth)),
			gio.Rigid(execProcHeadCell(th, "", execProcKickWidth)),
		)
	})
}

// execProcHeadCell 定宽列把 Min.X 与 Max.X 一起钉住；弹性列（width 传 0）必须把
// Min.X 抬到 Max.X，否则 Gio 按上报尺寸排布，右侧的列会贴回文字尾巴。
func execProcHeadCell(th *theme.Theme, label string, width unit.Dp) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		if width > 0 {
			gtx.Constraints.Min.X = gtx.Dp(width)
			gtx.Constraints.Max.X = gtx.Constraints.Min.X
		} else {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
		}
		lbl := material.Body1(th.Theme, label)
		lbl.Color = theme.ColorOnSurfaceVariant
		lbl.TextSize = theme.FontSmall
		lbl.Font.Weight = font.SemiBold
		lbl.MaxLines = 1
		return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, lbl.Layout)
		})
	}
}

// layoutExecProcParamRow 画一行参数。
//
// 元数据行不给删除，也不给改方向：删一个形参只会让 EXEC 少一个实参，而服务端那句
// 「需要参数 #3」比这里一个置灰的 × 难懂得多。方向属于过程定义，同理。
func (v *View) layoutExecProcParamRow(gtx gio.Context, th *theme.Theme, row *execProcParamRow, index int, locked bool, height int) gio.Dimensions {
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height
	manual := row.param.Manual
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return execProcCellField(gtx, th, &row.name, &row.param.Name, execProcNameWidth, manual, locked)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return execProcCellField(gtx, th, &row.typ, &row.param.Type, execProcTypeWidth, manual, locked)
		}),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return execProcValueCell(gtx, th, row, locked)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return execProcDirCell(gtx, th, row, manual, locked)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			row.remove.Disabled = locked || !manual
			row.remove.OnClick = func() { v.removeExecProcParam(index) }
			gtx.Constraints.Min.X = gtx.Dp(execProcKickWidth)
			gtx.Constraints.Max.X = gtx.Constraints.Min.X
			return gio.Inset{Right: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return row.remove.Layout(gtx, th)
				})
			})
		}),
	)
}

// execProcCellField 画一个定宽单元格。手工行给输入框，元数据行给纯文本：
// 形参名与类型来自过程定义，不该在这个弹窗里被改成另一回事。
func execProcCellField(gtx gio.Context, th *theme.Theme, field *components.TextField, model *string, width unit.Dp, editable, locked bool) gio.Dimensions {
	if width > 0 {
		gtx.Constraints.Min.X = gtx.Dp(width)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
	}
	if !editable {
		return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, execProcLabel(th, *model, theme.ColorOnSurface, theme.FontBody, font.Normal, 1).Layout)
		})
	}
	field.Editor.ReadOnly = locked
	field.Width = 0
	bindExecProcField(gtx, field, model)
	return gio.Inset{Left: unit.Dp(4), Right: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return field.Layout(gtx, th)
	})
}

// bindExecProcField 把输入框与模型值对齐。
//
// 只有「本帧不持焦」才回填模型值：持焦时编辑器里可能挂着输入法还没上屏的组合串，
// 用模型值盖回去等于把用户正在打的字吞掉。
func bindExecProcField(gtx gio.Context, field *components.TextField, model *string) {
	if !gtx.Focused(&field.Editor) {
		if field.Editor.Text() != *model {
			field.Editor.SetText(*model)
		}
		return
	}
	*model = strings.TrimSpace(field.Editor.Text())
}

func execProcValueCell(gtx gio.Context, th *theme.Theme, row *execProcParamRow, locked bool) gio.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	if procIsBitType(procBaseType(row.param)) {
		row.box.Value = row.param.Value == "1"
		label := "false（0）"
		if row.box.Value {
			label = "true（1）"
		}
		ctx := gtx
		if locked {
			// 停用时把整个复选框从输入派发里摘掉，比给 widget.Bool 加一个
			// 「只读」开关更省事，也不会出现按下去了值却不走的中间态。
			ctx = gtx.Disabled()
		}
		return gio.Inset{Left: unit.Dp(6)}.Layout(ctx, func(gtx gio.Context) gio.Dimensions {
			dims := components.CheckBox(gtx, th, &row.box, label, components.CheckBoxStyle{
				Text: theme.ColorOnSurface, TextSize: theme.FontBody,
			})
			if row.box.Value {
				row.param.Value = "1"
			} else {
				row.param.Value = "0"
			}
			return dims
		})
	}
	bindExecProcField(gtx, &row.value, &row.param.Value)
	row.value.Width = 0
	return gio.Inset{Left: unit.Dp(4), Right: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return row.value.Layout(gtx, th)
	})
}

func execProcDirCell(gtx gio.Context, th *theme.Theme, row *execProcParamRow, editable, locked bool) gio.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(execProcDirWidth)
	gtx.Constraints.Max.X = gtx.Constraints.Min.X
	if !editable || locked {
		return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, execProcLabel(th, procParamDirectionLabel(row.param.Direction), theme.ColorOnSurfaceVariant, theme.FontBody, font.Normal, 1).Layout)
		})
	}
	row.dir.Selected = row.param.Direction
	return gio.Inset{Left: unit.Dp(4), Right: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		dims := row.dir.Layout(gtx, th)
		row.param.Direction = procDirectionOfLabel(row.dir.Current())
		return dims
	})
}

func (v *View) layoutExecProcBanners(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.execProcNote == "" && v.execProcError == "" {
		return gio.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
	}
	var children []gio.FlexChild
	if v.execProcNote != "" {
		children = append(children, gio.Rigid(execProcBanner(th, v.execProcNote, theme.ColorWarningContainer, theme.ColorOnWarningContainer)))
	}
	if v.execProcError != "" {
		children = append(children, gio.Rigid(execProcBanner(th, v.execProcError, theme.ColorErrorContainer, theme.ColorOnErrorContainer)))
	}
	return gio.Inset{Top: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
	})
}

// execProcBanner 是弹窗里的整幅提示条。校验与执行错误放这里而不是行内：行内文案会把
// 28dp 的行高撑成两行，表格的节奏就散了。
func execProcBanner(th *theme.Theme, message string, bg, ink color.NRGBA) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx,
				execProcLabel(th, message, ink, theme.FontSmall, font.Normal, 0).Layout)
		})
	}
}

func (v *View) layoutExecProcScriptRow(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	script, err := v.execProcScriptText()
	preview := strings.Join(strings.Fields(script), " ")
	if preview == "" {
		preview = "填写参数后在此预览脚本"
	}
	v.execProcCopy.Disabled = err != nil || v.execProcBusy
	// 剪贴板 op 只认当前帧的 Context，所以回调就地绑到本帧 gtx，而不是在构造时
	// 挂一个拿不到 gtx 的闭包。
	v.execProcCopy.OnClick = func() { v.copyExecProcScript(gtx) }
	v.execProcTabBtn.Disabled = err != nil || v.execProcBusy
	return gio.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, execProcLabel(th, "脚本", theme.ColorOnSurfaceVariant, theme.FontSmall, font.SemiBold, 1).Layout)
				}),
				gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return gio.Center.Layout(gtx, execProcLabel(th, preview, theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal, 1).Layout)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return v.execProcCopy.Layout(gtx, th)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(6), Right: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return v.execProcTabBtn.Layout(gtx, th)
					})
				}),
			)
		})
	})
}

func (v *View) layoutExecProcActionRow(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.execProcRun.Label = "执行"
	if v.execProcBusy {
		v.execProcRun.Label = "执行中..."
	}
	v.execProcRun.Disabled = v.execProcBusy || v.execProcReading
	v.execProcStop.Kind = components.ButtonTonal
	v.execProcStop.Disabled = !v.execProcBusy
	status := v.execProcStatusText()
	return gio.Inset{Top: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.execProcRun.Layout(gtx, th) }),
			gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.execProcStop.Layout(gtx, th) }),
			gio.Flexed(1, execProcSpring),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				if status == "" {
					return gio.Dimensions{}
				}
				return execProcLabel(th, status, theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal, 1).Layout(gtx)
			}),
		)
	})
}

func (v *View) execProcStatusText() string {
	switch {
	case v.execProcReading:
		return "正在读取参数定义..."
	case v.execProcBusy:
		return "正在执行..."
	case v.execProcFinished:
		return "完成 · " + execProcDurationText(v.execProcElapsed)
	default:
		return ""
	}
}

func (v *View) layoutExecProcResults(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	children := []gio.FlexChild{
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return execProcLabel(th, "结果", theme.ColorOnSurface, theme.FontSmall, font.SemiBold, 1).Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
	}
	if v.execProcGrid != nil {
		children = append(children, gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
				v.execProcGrid.Columns = execProcGridColumns(v.execProcResult)
				v.execProcGrid.Rows = execProcGridRows(v.execProcResult)
				return v.execProcGrid.Layout(gtx, th)
			})
		}))
	} else {
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return execProcLabel(th, "该存储过程没有返回结果集。", theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal, 1).Layout(gtx)
		}))
	}
	if v.execProcOutGrid != nil && len(v.execProcOut.Rows) > 0 {
		children = append(children,
			gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return execProcLabel(th, "输出参数", theme.ColorOnSurface, theme.FontSmall, font.SemiBold, 1).Layout(gtx)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				height := gtx.Dp(theme.RowHeight) * (len(v.execProcOut.Rows) + 1)
				gtx.Constraints.Min.Y = height
				gtx.Constraints.Max.Y = height
				return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
					return v.execProcOutGrid.Layout(gtx, th)
				})
			}),
		)
	}
	children = append(children,
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return execProcLabel(th, "消息", theme.ColorOnSurface, theme.FontSmall, font.SemiBold, 1).Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			height := gtx.Dp(unit.Dp(58))
			gtx.Constraints.Min.Y = height
			gtx.Constraints.Max.Y = height
			return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorBorderLight, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx,
					execProcLabel(th, v.execProcMessages, theme.ColorOnSurfaceVariant, theme.FontSmall, font.Normal, 0).Layout)
			})
		}),
	)
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
}

func (v *View) layoutExecProcFooter(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.execProcCloseBtn.Label = "关闭"
	v.execProcCloseBtn.Kind = components.ButtonTonal
	v.execProcCloseBtn.Disabled = v.execProcBusy
	return components.Background(gtx, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Flexed(1, execProcSpring),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Right: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return v.execProcCloseBtn.Layout(gtx, th)
				})
			}),
		)
	})
}
