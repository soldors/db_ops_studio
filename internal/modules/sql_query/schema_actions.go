package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"image"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/theme"
)

// openSchemaRename opens a small modal editor for the leaf object name. The
// schema prefix is kept by the object tree and is never editable here.
func (v *View) openSchemaRename(gtx gio.Context, node *SchemaNode, path string) {
	if node == nil || node.Kind == SchemaFolder || v.schemaRenameBusy {
		return
	}
	v.schemaRenameNode = node
	v.schemaRenamePath = path
	v.schemaRenameError = ""
	v.schemaRenameName.Editor.ReadOnly = false
	v.schemaRenameName.Editor.SetText(schemaObjectLeafName(node))
	nameLen := v.schemaRenameName.Editor.Len()
	v.schemaRenameName.Editor.SetCaret(nameLen, nameLen)
	v.schemaRenameOpen = true
	gtx.Execute(key.FocusCmd{Tag: &v.schemaRenameName.Editor})
}

func (v *View) closeSchemaRename() {
	if v.schemaRenameBusy {
		return
	}
	v.schemaRenameOpen = false
	v.schemaRenameNode = nil
	v.schemaRenamePath = ""
	v.schemaRenameError = ""
}

// processSchemaRenameKeys handles modal-only keyboard commands before the
// editor consumes normal text input.
func (v *View) processSchemaRenameKeys(gtx gio.Context) {
	filters := []event.Filter{
		key.Filter{Focus: &v.schemaRenameName.Editor, Name: key.NameEscape},
		key.Filter{Focus: &v.schemaRenameName.Editor, Name: key.NameEnter},
		key.Filter{Focus: &v.schemaRenameName.Editor, Name: key.NameReturn},
	}
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			v.closeSchemaRename()
		case key.NameEnter, key.NameReturn:
			v.saveSchemaRename()
		}
	}
}

func (v *View) layoutSchemaRenameModal(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Stack{Alignment: gio.Center}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return components.Background(gtx, theme.ColorScrimDialog, func(gtx gio.Context) gio.Dimensions {
				return gio.Dimensions{Size: gtx.Constraints.Max}
			})
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			v.schemaRenameName.Editor.ReadOnly = v.schemaRenameBusy
			v.schemaRenameSave.Label = "保存"
			if v.schemaRenameBusy {
				v.schemaRenameSave.Label = "保存中..."
			}
			return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
				return gio.UniformInset(unit.Dp(24)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							lbl := material.Body1(th.Theme, "重命名对象")
							lbl.Color = theme.ColorOnSurface
							lbl.TextSize = unit.Sp(14)
							lbl.Font.Weight = font.SemiBold
							return lbl.Layout(gtx)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							// 确认框印**完整限定名**（§6.21 待拍 ⑥）：下面那格只能改叶子名，
							// 而这句让人看清动的到底是哪个库、哪个 Schema 下的哪一个。
							lbl := material.Body1(th.Theme, v.schemaQualifiedLabel(v.schemaRenameNode))
							lbl.Color = theme.ColorOnSurfaceVariant
							lbl.TextSize = unit.Sp(12)
							return lbl.Layout(gtx)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							lbl := material.Body1(th.Theme, "请输入新的名称")
							lbl.Color = theme.ColorOnSurfaceVariant
							lbl.TextSize = unit.Sp(12)
							return lbl.Layout(gtx)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.schemaRenameName.Layout(gtx, th)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							message := v.schemaRenameError
							if message == "" && v.schemaRenameBusy {
								message = "正在保存，请稍候..."
							}
							if message == "" {
								return gio.Dimensions{Size: image.Pt(0, gtx.Dp(16))}
							}
							lbl := material.Body1(th.Theme, message)
							lbl.Color = theme.ColorError
							lbl.TextSize = unit.Sp(11)
							return lbl.Layout(gtx)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.schemaRenameCancel.Layout(gtx, th) }),
								gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.schemaRenameSave.Layout(gtx, th) }),
							)
						}),
					)
				})
			})
		}),
	)
}

func (v *View) saveSchemaRename() {
	if v.schemaRenameBusy {
		return
	}
	node := v.schemaRenameNode
	if node == nil {
		v.closeSchemaRename()
		return
	}
	newName := strings.TrimSpace(v.schemaRenameName.Editor.Text())
	if newName == "" {
		v.schemaRenameError = "名称不能为空"
		return
	}
	oldName := schemaObjectLeafName(node)
	if newName == oldName {
		v.schemaRenameError = "新名称与当前名称相同"
		return
	}
	profile, databaseName, driver, dsn, err := v.schemaActionTarget(node)
	if err != nil {
		v.schemaRenameError = err.Error()
		return
	}
	if isOracleRoutineRename(node, profile) {
		v.startSchemaRenameJob(node, newName, profile, databaseName, func(ctx context.Context) error {
			return renameOracleRoutine(ctx, driver, dsn, profile, databaseName, node, newName)
		})
		return
	}
	sqlText, err := schemaRenameSQL(node, newName, profile)
	if err != nil {
		v.schemaRenameError = err.Error()
		return
	}
	v.startSchemaRenameJob(node, newName, profile, databaseName, func(ctx context.Context) error {
		return executeSchemaAction(ctx, driver, dsn, profile, databaseName, sqlText)
	})
}

func (v *View) startSchemaRenameJob(node *SchemaNode, newName string, profile *config.ConnectionProfile, databaseName string, action func(context.Context) error) {
	v.schemaRenameBusy = true
	v.schemaRenameError = ""
	v.setStatus("正在重命名 " + node.Name + "...")
	oldPath := v.schemaRenamePath
	oldNodeName := node.Name
	go func() {
		ctx, cancel := context.WithTimeout(v.lifecycleContext(), 20*time.Second)
		defer cancel()
		err := action(ctx)
		v.enqueueLoadResult(func() {
			v.schemaRenameBusy = false
			if err != nil {
				v.schemaRenameError = err.Error()
				v.setStatus("重命名失败: " + err.Error())
				return
			}
			node.Name = schemaRenamedNodeName(node, newName, profile)
			newPath := replaceSchemaPathLeaf(oldPath, oldNodeName, node.Name)
			if v.selectedTreePath == oldPath {
				v.selectedTreePath = newPath
			}
			if v.schemaMenuPath == oldPath {
				v.schemaMenuPath = newPath
			}
			delete(v.treeClicks, oldPath)
			delete(v.schemaRightClicks, oldPath)
			v.schemaRenameOpen = false
			v.schemaRenameNode = nil
			v.schemaRenamePath = ""
			v.schemaRenameError = ""
			v.setStatus("已重命名为 " + node.Name)
		})
	}()
}

func (v *View) startSchemaDDLExport(node *SchemaNode) {
	if node == nil || node.Kind != SchemaTable || v.schemaDDLRunning {
		return
	}
	profile, databaseName, driver, dsn, err := v.schemaActionTarget(node)
	if err != nil {
		v.setStatus("生成建表语句失败: " + err.Error())
		return
	}
	v.schemaDDLRunning = true
	v.setStatus("正在生成 " + node.Name + " 建表语句...")
	go func(node *SchemaNode, profile *config.ConnectionProfile, databaseName, driver, dsn string) {
		ctx, cancel := context.WithTimeout(v.lifecycleContext(), 20*time.Second)
		defer cancel()
		ddl, err := v.generateTableDDL(ctx, node, profile, databaseName, driver, dsn)
		v.enqueueLoadResult(func() {
			v.schemaDDLRunning = false
			if err != nil {
				v.setStatus("生成建表语句失败: " + err.Error())
				return
			}
			page := v.newPage(schemaObjectLeafName(node)+"_DDL.sql", ddl)
			page.Connection = node.Connection
			if page.Connection == "" {
				page.Connection = profile.Name
			}
			v.applyNodeScopeToPage(page, node)
			v.syncDatabaseOptions()
			v.syncEnvironmentSelection()
			page.Status = "已生成建表语句"
			v.setStatus("已生成 " + node.Name + " 建表语句")
		})
	}(node, profile, databaseName, driver, dsn)
}

// startSchemaSourceView loads the actual object definition first, then puts
// the returned source into a new SQL editor page. The metadata SELECT is an
// implementation detail and is never shown to the user as editor content.
func (v *View) startSchemaSourceView(node *SchemaNode) {
	if node == nil || node.Kind == SchemaFolder || v.schemaSourceRunning {
		return
	}
	profile, databaseName, driver, dsn, err := v.schemaActionTarget(node)
	if err != nil {
		v.setStatus("读取源码失败: " + err.Error())
		return
	}
	v.schemaSourceRunning = true
	v.setStatus("正在读取 " + node.Name + " 源码...")
	go func(node *SchemaNode, profile *config.ConnectionProfile, databaseName, driver, dsn string) {
		ctx, cancel := context.WithTimeout(v.lifecycleContext(), 20*time.Second)
		defer cancel()
		source, err := v.loadSchemaSource(ctx, node, profile, databaseName, driver, dsn)
		v.enqueueLoadResult(func() {
			v.schemaSourceRunning = false
			if err != nil {
				v.setStatus("读取源码失败: " + err.Error())
				return
			}
			page := v.newPage(schemaObjectLeafName(node)+"_source.sql", source)
			page.Connection = node.Connection
			if page.Connection == "" {
				page.Connection = profile.Name
			}
			v.applyNodeScopeToPage(page, node)
			v.syncDatabaseOptions()
			v.syncEnvironmentSelection()
			page.Status = "已加载完整源码"
			v.setStatus("已加载 " + node.Name + " 完整源码")
		})
	}(node, profile, databaseName, driver, dsn)
}

func (v *View) loadSchemaSource(ctx context.Context, node *SchemaNode, p *config.ConnectionProfile, databaseName, driver, dsn string) (string, error) {
	if node == nil || p == nil {
		return "", fmt.Errorf("源码目标无效")
	}
	schema, object := schemaObjectParts(node)
	if object == "" {
		return "", fmt.Errorf("对象名称为空")
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return "", err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if err := prepareSchemaActionTarget(ctx, conn, p, databaseName); err != nil {
		return "", err
	}

	var row *sql.Row
	var source string
	switch p.Type {
	case config.ProfileMSSQL:
		if node.Kind == SchemaSequence {
			// 序列没有"定义原文"这一列，交回的是从 `sys.sequences` 那几格参数拼出的
			// CREATE SEQUENCE（§6.21.31）。数据库走树上那一格，不是页签当前库——
			// 元数据连接池可能停在别的库上。
			if strings.TrimSpace(schema) == "" {
				return "", fmt.Errorf("MSSQL 序列缺少 Schema")
			}
			database := firstNonEmptyString(node.DatabaseOrPayload(), databaseName)
			return loadMSSQLSequenceDefinition(ctx, conn, database, schema, object)
		}
		qualified := object
		if schema != "" {
			qualified = schema + "." + object
		}
		// OBJECT_DEFINITION returns the complete stored definition. Bind the
		// object name so brackets and apostrophes cannot corrupt the query.
		row = conn.QueryRowContext(ctx, `SELECT OBJECT_DEFINITION(OBJECT_ID(@p1))`, qualified)
	case config.ProfileOracle:
		if schema == "" {
			schema = node.Payload
		}
		if schema == "" {
			return "", fmt.Errorf("Oracle 对象缺少 Owner")
		}
		row = conn.QueryRowContext(ctx, `SELECT DBMS_METADATA.GET_DDL(:1, :2, :3) FROM DUAL`, schemaObjectKeyword(node.Kind), strings.ToUpper(object), strings.ToUpper(schema))
	case config.ProfileMySQL:
		if node.Kind == SchemaSequence {
			// 这一家**没有序列对象**（§6.21.26 连目录都不画），所以这里不发任何 SQL。
			// 落到下面那条通用通路会发出 `SHOW CREATE TABLE`，名字撞上某张表时读到的
			// 就是那张表的结构——与 §6.21.30 给触发器补档位时除掉的是同一种病。
			return "", fmt.Errorf("MySQL 没有序列对象，无法读取源码")
		}
		database := firstNonEmptyString(databaseName, node.DatabaseOrPayload())
		if database == "" {
			return "", fmt.Errorf("MySQL 对象缺少数据库名称")
		}
		source, err = loadMySQLCreateDefinition(ctx, conn, mysqlShowCreateSQL(node.Kind, database, object))
		if err != nil {
			return "", err
		}
	case config.ProfilePostgres:
		if node.Kind == SchemaSequence {
			// 能力表说这台不到 10 就**一条查询都不发**（`pg_sequence` 是 10 才有的目录），
			// 与 §6.21.27 的声明式分区同一口径；版本从手上这条连接读，不能用
			// `ensureServerInfo`（池被 `SetMaxOpenConns(1)` 占满，再要一条就是死锁）。
			if !capabilityFor(v.serverInfoOnConn(ctx, conn, p), capSequenceSource) {
				return "", fmt.Errorf("PostgreSQL 10 以下没有 pg_sequence 目录，读不出序列定义")
			}
			sequenceSchema := firstNonEmptyString(schema, postgresNodeSchema(node))
			return loadPostgresSequenceDefinition(ctx, conn, sequenceSchema, object)
		}
		// 视图走 pg_get_viewdef、函数与存储过程走 pg_get_functiondef，都是单列单行，
		// 所以和 MSSQL/Oracle 共用下面的 row.Scan 那一路。
		sqlText := postgresSourceSQL(node)
		if sqlText == "" {
			return "", fmt.Errorf("PostgreSQL %s 没有可用的源码查询", schemaObjectKeyword(node.Kind))
		}
		row = conn.QueryRowContext(ctx, sqlText)
	default:
		return "", fmt.Errorf("不支持的数据库类型 %q", p.Type)
	}
	if p.Type != config.ProfileMySQL {
		var value any
		if err := row.Scan(&value); err != nil {
			return "", err
		}
		source = databaseTextValue(value)
	}
	source = strings.TrimSpace(source)
	if source == "" {
		return "", fmt.Errorf("数据库未返回 %s.%s 的完整源码", schema, object)
	}
	return source, nil
}

// schemaSourceSupportedDialect 就是上面那个 switch 的定义域，右键菜单据此决定要不要
// 给「查看源码」。接入一家新方言的源码查询时记得同时在这里加一档。
func schemaSourceSupportedDialect(typ config.ProfileType) bool {
	switch typ {
	case config.ProfileMSSQL, config.ProfileOracle, config.ProfileMySQL, config.ProfilePostgres:
		return true
	}
	return false
}

// schemaRenameSupportedDialect 是 `schemaRenameSQL` 那个 switch 的定义域。
//
// **2026-09-28（三期）起它与 DDL 那一格分开**：两处历史上是同三家成对出现，PG 的重命名
// 先落地，于是它们在这一家上分岔了——合成一个函数就会让「导出表结构」跟着亮起来，
// 而 `generateTableDDL` 还没有 PG 分支，点开只报「不支持的数据库类型」（§6.12.8 收掉过的形状）。
func schemaRenameSupportedDialect(typ config.ProfileType) bool {
	switch typ {
	case config.ProfileMSSQL, config.ProfileOracle, config.ProfileMySQL, config.ProfilePostgres:
		return true
	}
	return false
}

// schemaDDLSupportedDialect 是 `generateTableDDL` 那个 switch 的定义域。
// 三期两半都落地之后它和重命名又回到同一组方言上——但**仍然是两个函数**：
// 它们分过岔（PG 的重命名先落），而且下次再有谁先落一半，同样的分岔还会出现。
func schemaDDLSupportedDialect(typ config.ProfileType) bool {
	switch typ {
	case config.ProfileMSSQL, config.ProfileOracle, config.ProfileMySQL, config.ProfilePostgres:
		return true
	}
	return false
}

// schemaNodeProfile 找出对象树节点归属的资产：先看节点自己记录的连接名，再看当前
// 页签，最后退回工具栏选中的资产。右键菜单和动作执行共用这一条链，两处不能各查各的。
func (v *View) schemaNodeProfile(node *SchemaNode) *config.ConnectionProfile {
	if node != nil {
		if p := v.profileByName(node.Connection); p != nil {
			return p
		}
	}
	return v.profileForPage(v.currentPage())
}

// schemaNodeTableExpandable 报告这个表节点现在能不能展开出「列／索引／约束」。
// 判据落在资产引擎上（一期只有 MSSQL），不落在节点上：同一棵树里可能挂着不同引擎的
// 连接，按节点自身判会让别的方言也长出箭头。
func (v *View) schemaNodeTableExpandable(node *SchemaNode) bool {
	if node == nil || node.Kind != SchemaTable {
		return false
	}
	p := v.schemaNodeProfile(node)
	if p == nil {
		return false
	}
	return schemaTableChildrenSupported(p.Type)
}

func (v *View) schemaActionTarget(node *SchemaNode) (*config.ConnectionProfile, string, string, string, error) {
	if node == nil {
		return nil, "", "", "", fmt.Errorf("对象不存在")
	}
	p := v.schemaNodeProfile(node)
	if p == nil {
		return nil, "", "", "", fmt.Errorf("请先在设置中维护数据库资产")
	}
	profile := *p
	databaseName := node.DatabaseOrPayload()
	switch profile.Type {
	case config.ProfileOracle:
		// Oracle 的「作用域」是 Schema 而不是库：用 ALTER SESSION 切。
		// 绝不能退回 profile.Database。
		if node.Schema != "" {
			databaseName = node.Schema
		}
	case config.ProfilePostgres:
		// PG 同上，只是切法是 search_path。这里必须走 postgresNodeSchema 而不是
		// 「node.Schema 非空才用它」：新加的库节点 Payload 就是库名，而它 Schema
		// 那一格是空的——条件式判断会把库名原样送进 search_path，PG 对认不出的
		// 项不报错也不提示，之后所有非限定名都解析不到（§6.14.1 ③）。
		databaseName = postgresNodeSchema(node)
	default:
		if databaseName == "" {
			databaseName = profile.Database
		}
	}
	if profile.Type == config.ProfilePostgres {
		// PG 的目录视图是每库一份的，动作必须连到节点所属的那个库：在 lingshu 库里点
		// 视图「查看源码」而查询发往 postgres 库，pg_get_viewdef 的 regclass 会去解析
		// 另一个库里的同名对象——读到别的库的定义比直接报错更坏（§6.14.1 ③）。
		// 上面那一格（databaseName）仍然是 Schema：它只喂 search_path，不收库名。
		if db := postgresNodeDatabase(node); db != "" {
			profile.Database = db
		}
	}
	if profile.Type == config.ProfileMSSQL {
		// Login against the profile's default database, then switch to the
		// database selected in the object browser on the same connection.
		profile.Database = ""
	} else if profile.Type == config.ProfileMySQL && databaseName != "" {
		// MySQL selects the catalog during login; bind actions to the
		// database represented by the clicked object tree node.
		profile.Database = databaseName
	} else if profile.Type == config.ProfileOracle && isOracleNonSchemaTarget(databaseName, &profile) {
		databaseName = ""
	}
	driver, dsn, err := v.buildDSN(&profile)
	if err != nil {
		return nil, "", "", "", err
	}
	return &profile, databaseName, driver, dsn, nil
}

func isOracleRoutineRename(node *SchemaNode, p *config.ConnectionProfile) bool {
	return p != nil && p.Type == config.ProfileOracle && node != nil &&
		(node.Kind == SchemaProcedure || node.Kind == SchemaFunction)
}

// renameOracleRoutine implements rename for standalone Oracle procedures and
// functions. Oracle has no direct RENAME statement for these object kinds, so
// the source is recreated under the new name, validated, and only then is the
// old object dropped.
func renameOracleRoutine(ctx context.Context, driver, dsn string, p *config.ConnectionProfile, databaseName string, node *SchemaNode, newName string) error {
	if p == nil || node == nil {
		return fmt.Errorf("Oracle 重命名目标无效")
	}
	schema, oldName := schemaObjectParts(node)
	if schema == "" {
		schema = node.Payload
	}
	if schema == "" || oldName == "" {
		return fmt.Errorf("Oracle 对象缺少 Owner 或名称")
	}
	objectType := schemaObjectKeyword(node.Kind)
	storedNewName := strings.ToUpper(strings.TrimSpace(newName))
	if storedNewName == "" {
		return fmt.Errorf("名称不能为空")
	}

	db, err := sql.Open(driver, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := prepareSchemaActionTarget(ctx, conn, p, databaseName); err != nil {
		return err
	}

	var existing int
	err = conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM ALL_OBJECTS WHERE OWNER = :1 AND OBJECT_NAME = :2 AND OBJECT_TYPE = :3`, strings.ToUpper(schema), storedNewName, objectType).Scan(&existing)
	if err != nil {
		return err
	}
	if existing > 0 {
		return fmt.Errorf("Oracle 对象 %s.%s 已存在", schema, storedNewName)
	}

	rows, err := conn.QueryContext(ctx, `SELECT TEXT FROM ALL_SOURCE WHERE OWNER = :1 AND NAME = :2 AND TYPE = :3 ORDER BY LINE`, strings.ToUpper(schema), strings.ToUpper(oldName), objectType)
	if err != nil {
		return err
	}
	var source strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			rows.Close()
			return err
		}
		source.WriteString(line)
		if !strings.HasSuffix(line, "\n") {
			source.WriteByte('\n')
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if strings.TrimSpace(source.String()) == "" {
		return fmt.Errorf("未找到 Oracle %s %s 的源码", objectType, oldName)
	}
	renamedSource, err := renameOracleRoutineSource(source.String(), objectType, oldName, storedNewName)
	if err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, oracleRoutineCreateSQL(renamedSource)); err != nil {
		return err
	}

	var status string
	err = conn.QueryRowContext(ctx, `SELECT STATUS FROM ALL_OBJECTS WHERE OWNER = :1 AND OBJECT_NAME = :2 AND OBJECT_TYPE = :3`, strings.ToUpper(schema), storedNewName, objectType).Scan(&status)
	if err != nil {
		return err
	}
	if !strings.EqualFold(status, "VALID") {
		return fmt.Errorf("新 Oracle %s 编译状态为 %s，已保留旧对象", objectType, status)
	}
	dropSQL := "DROP " + objectType + " " + quoteOracleIdentifier(schema) + "." + quoteOracleIdentifier(oldName)
	_, err = conn.ExecContext(ctx, dropSQL)
	return err
}

func renameOracleRoutineSource(source, objectType, oldName, newName string) (string, error) {
	keyword := strings.ToUpper(strings.TrimSpace(objectType))
	if keyword != "PROCEDURE" && keyword != "FUNCTION" {
		return "", fmt.Errorf("Oracle 例程类型无效: %q", objectType)
	}
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == "" || newName == "" {
		return "", fmt.Errorf("Oracle 例程名称不能为空")
	}
	nameExpr := regexp.QuoteMeta(oldName)
	patterns := []string{
		`(?is)\b` + keyword + `\s+(?:(?:"[^"]+"|[A-Za-z0-9_$#]+)\s*\.\s*)?"` + nameExpr + `"`,
		`(?is)\b` + keyword + `\s+(?:(?:"[^"]+"|[A-Za-z0-9_$#]+)\s*\.\s*)?` + nameExpr + `\b`,
	}
	for _, expression := range patterns {
		pattern := regexp.MustCompile(expression)
		loc := pattern.FindStringIndex(source)
		if loc == nil {
			continue
		}
		match := source[loc[0]:loc[1]]
		dot := strings.LastIndex(match, ".")
		tokenStart := dot + 1
		for tokenStart < len(match) && (match[tokenStart] == ' ' || match[tokenStart] == '\t') {
			tokenStart++
		}
		if tokenStart < len(match) && match[tokenStart] == '"' {
			closeQuote := strings.IndexByte(match[tokenStart+1:], '"')
			if closeQuote < 0 {
				return "", fmt.Errorf("Oracle 例程声明名称格式无效")
			}
			closeQuote += tokenStart + 1
			replacement := match[:tokenStart] + `"` + escapeOracleIdentifier(newName) + `"` + match[closeQuote+1:]
			return source[:loc[0]] + replacement + source[loc[1]:], nil
		}
		nameIndex := strings.LastIndex(strings.ToLower(match), strings.ToLower(oldName))
		if nameIndex < 0 {
			continue
		}
		replacement := match[:nameIndex] + newName + match[nameIndex+len(oldName):]
		return source[:loc[0]] + replacement + source[loc[1]:], nil
	}
	return "", fmt.Errorf("未找到 Oracle %s %s 的声明", keyword, oldName)
}

func oracleRoutineCreateSQL(source string) string {
	trimmed := strings.TrimSpace(source)
	if regexp.MustCompile(`(?is)^CREATE\s+(?:OR\s+REPLACE\s+)?(?:EDITIONABLE\s+|NONEDITIONABLE\s+)?(?:PROCEDURE|FUNCTION)\b`).MatchString(trimmed) {
		return trimmed
	}
	return "CREATE OR REPLACE " + trimmed
}

func executeSchemaAction(ctx context.Context, driver, dsn string, p *config.ConnectionProfile, databaseName, statement string) error {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := prepareSchemaActionTarget(ctx, conn, p, databaseName); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, statement)
	return err
}

func prepareSchemaActionTarget(ctx context.Context, conn *sql.Conn, p *config.ConnectionProfile, databaseName string) error {
	if p == nil || conn == nil {
		return fmt.Errorf("数据库连接无效")
	}
	stmt := sessionContextSQL(p, databaseName)
	if stmt == "" {
		return nil
	}
	_, err := conn.ExecContext(ctx, stmt)
	return err
}

func schemaRenameSQL(node *SchemaNode, newName string, p *config.ConnectionProfile) (string, error) {
	if node == nil || node.Kind == SchemaFolder {
		return "", fmt.Errorf("该节点不支持重命名")
	}
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return "", fmt.Errorf("名称不能为空")
	}
	if p == nil {
		return "", fmt.Errorf("数据库类型未知")
	}
	schema, oldName := schemaObjectParts(node)
	switch p.Type {
	case config.ProfileMSSQL:
		oldQualified := oldName
		if schema != "" {
			oldQualified = schema + "." + oldName
		}
		return "EXEC sys.sp_rename @objname = N'" + escapeSQLString(oldQualified) + "', @newname = N'" + escapeSQLString(newName) + "', @objtype = N'OBJECT';", nil
	case config.ProfileOracle:
		switch node.Kind {
		case SchemaTable, SchemaView:
			// 末尾不能有分号：这句是 conn.ExecContext 原样发出的（executeSchemaAction），
			// go-ora 不去分号，带着它 Oracle 直接回 ORA-00911。同一条 ExecContext 路径上
			// 的 sessionContextSQL 也是刻意不带分号的。MSSQL/MySQL 分支保留分号，那两家
			// 驱动容忍它。
			return `RENAME "` + escapeOracleIdentifier(oldName) + `" TO "` + escapeOracleIdentifier(newName) + `"`, nil
		default:
			return "", fmt.Errorf("Oracle 存储过程或函数需要通过源码重建后重命名")
		}
	case config.ProfileMySQL:
		if node.Kind != SchemaTable && node.Kind != SchemaView {
			return "", fmt.Errorf("MySQL 存储过程或函数不支持直接重命名")
		}
		database := node.DatabaseOrPayload()
		oldQualified := mysqlQualifiedName(database, oldName)
		newQualified := mysqlQualifiedName(database, newName)
		return "RENAME TABLE " + oldQualified + " TO " + newQualified + ";", nil
	case config.ProfilePostgres:
		// PG 的标识符折**小写**，而我们一律**加引号**发出（postgresRegClass 就是那个形状）：
		// 引号里的大小写原样保留，所以用户敲什么名字，服务器上就是什么名字——界面与库一致，
		// 不需要另做大小写折叠（与 Oracle 的 ToUpper 相反）。
		// 不带末尾分号：这一句是 conn.ExecContext 原样发出的（executeSchemaAction），
		// 而 PG 那条 SET search_path（postgresSearchPathSQL）也不带——两处形状保持一致。
		qualified := postgresRegClass(schema, oldName)
		switch node.Kind {
		case SchemaTable:
			return "ALTER TABLE " + qualified + " RENAME TO " + quotePostgresIdentifier(newName), nil
		case SchemaView:
			// **物化视图不能用 ALTER VIEW 改**：PG 会回「… is not a view」。树上它们并进了
			// 「视图」分类，只能靠徽标认出来（§6.21.15 A 档）——这一条是徽标那批的连带收益。
			keyword := "VIEW"
			if strings.TrimSpace(node.Badge) == postgresBadgeMaterializedView {
				keyword = "MATERIALIZED VIEW"
			}
			return "ALTER " + keyword + " " + qualified + " RENAME TO " + quotePostgresIdentifier(newName), nil
		case SchemaProcedure, SchemaFunction:
			// 重载必须带签名，否则服务器回「function name is not unique」——PG 独有的一格，
			// 别家的重命名语句里没有参数表（签名从树上带下来，见 SchemaNode.RoutineSignature）。
			keyword := "FUNCTION"
			if node.Kind == SchemaProcedure {
				keyword = "PROCEDURE"
			}
			signature := strings.TrimSpace(node.RoutineSignature)
			return "ALTER " + keyword + " " + qualified + "(" + signature + ") RENAME TO " + quotePostgresIdentifier(newName), nil
		default:
			return "", fmt.Errorf("PostgreSQL 只支持重命名表、视图与函数／存储过程")
		}
	default:
		return "", fmt.Errorf("不支持的数据库类型 %q", p.Type)
	}
}

func schemaRenamedNodeName(node *SchemaNode, newName string, p *config.ConnectionProfile) string {
	if node == nil {
		return newName
	}
	if p != nil && p.Type == config.ProfileMSSQL {
		if schema, _ := schemaObjectParts(node); schema != "" {
			return schema + "." + newName
		}
	}
	if isOracleRoutineRename(node, p) {
		return strings.ToUpper(newName)
	}
	// PG 的例程节点标签是「名字(签名)」：重命名之后签名不许丢，否则下一次右键
	// 「查看源码/重命名」会按一个不存在的名字去问服务器（PG 允许重载，名字本身
	// 不足以定位）。名字的**大小写**原样保留：我们的 ALTER 是加引号发出的。
	if p != nil && p.Type == config.ProfilePostgres {
		if node != nil && (node.Kind == SchemaProcedure || node.Kind == SchemaFunction) {
			if signature := strings.TrimSpace(node.RoutineSignature); signature != "" {
				return newName + "(" + signature + ")"
			}
		}
	}
	return newName
}

func replaceSchemaPathLeaf(path, oldName, newName string) string {
	oldSuffix := "/" + oldName
	if strings.HasSuffix(path, oldSuffix) {
		return strings.TrimSuffix(path, oldSuffix) + "/" + newName
	}
	return path
}

func schemaObjectParts(node *SchemaNode) (schema, object string) {
	if node == nil {
		return "", ""
	}
	schema = strings.TrimSpace(node.Schema)
	object = strings.TrimSpace(node.Name)
	// PostgreSQL overloaded routines use Name as the visible label
	// (for example, refresh_orders(integer)) but actions must target the
	// server-side identifier only. Keep the signature in the tree label and
	// use RoutineName for SQL/object lookup.
	if routineName := strings.TrimSpace(node.RoutineName); routineName != "" {
		object = routineName
	}
	if schema != "" {
		prefix := schema + "."
		if len(object) > len(prefix) && strings.EqualFold(object[:len(prefix)], prefix) {
			object = object[len(prefix):]
		}
		return schema, object
	}
	if dot := strings.IndexByte(object, '.'); dot > 0 && dot < len(object)-1 {
		return strings.TrimSpace(object[:dot]), strings.TrimSpace(object[dot+1:])
	}
	return "", object
}

func schemaObjectLeafName(node *SchemaNode) string {
	_, object := schemaObjectParts(node)
	return object
}

// schemaNodeDisplayName is the short label used by the object browser.
// Metadata for MSSQL keeps the qualified name (for example, dbo.orders) so
// actions can still target the correct schema; the tree already displays the
// schema as its parent node, so only the object leaf is shown here.
func schemaNodeDisplayName(node *SchemaNode) string {
	if node == nil {
		return ""
	}
	if node.Kind == SchemaFolder {
		return node.Name
	}
	if strings.TrimSpace(node.RoutineName) != "" {
		return node.Name
	}
	return schemaObjectLeafName(node)
}

func escapeSQLString(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

// escapeMySQLLiteral 按 MySQL 字符串字面量的规矩转义，档位由连接自己那一次 @@sql_mode 决定。
//
// 默认档里反斜杠转义下一字节：只翻倍单引号会让 'abc\' 连收尾引号一起吃掉，还会把 C:\new_york 静默读成
// 「C:＋换行＋ew_york」。NO_BACKSLASH_ESCAPES 档正好反过来 —— 在那里翻倍反斜杠就是往库里写两个。
func escapeMySQLLiteral(value string, noBackslashEscapes bool) string {
	if !noBackslashEscapes {
		value = strings.ReplaceAll(value, `\`, `\\`)
	}
	return strings.ReplaceAll(value, "'", "''")
}

func mysqlNoBackslashFromMode(mode string) bool {
	return strings.Contains(strings.ToUpper(mode), "NO_BACKSLASH_ESCAPES")
}

func escapeOracleIdentifier(value string) string {
	return strings.ReplaceAll(value, `"`, `""`)
}

func quoteOracleIdentifier(value string) string {
	return `"` + escapeOracleIdentifier(value) + `"`
}

func quoteMySQLIdentifier(value string) string {
	return "`" + strings.ReplaceAll(value, "`", "``") + "`"
}

func mysqlQualifiedName(database, object string) string {
	qualified := quoteMySQLIdentifier(object)
	if strings.TrimSpace(database) != "" {
		qualified = quoteMySQLIdentifier(database) + "." + qualified
	}
	return qualified
}

type mssqlColumnDefinition struct {
	name       string
	typeName   string
	maxLength  int64
	precision  int64
	scale      int64
	nullable   bool
	identity   bool
	seed       sql.NullString
	increment  sql.NullString
	defaultSQL sql.NullString
}

type mssqlPrimaryKey struct {
	name    string
	columns []string
}

func (v *View) generateTableDDL(ctx context.Context, node *SchemaNode, p *config.ConnectionProfile, databaseName, driver, dsn string) (string, error) {
	if node == nil || node.Kind != SchemaTable {
		return "", fmt.Errorf("只有表对象支持导出表结构")
	}
	if p == nil {
		return "", fmt.Errorf("数据库类型未知")
	}
	schema, object := schemaObjectParts(node)
	if object == "" {
		return "", fmt.Errorf("表名称为空")
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return "", err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if err := prepareSchemaActionTarget(ctx, conn, p, databaseName); err != nil {
		return "", err
	}

	switch p.Type {
	case config.ProfileMSSQL:
		return generateMSSQLTableDDL(ctx, conn, schema, object)
	case config.ProfileOracle:
		return generateOracleTableDDL(ctx, conn, object, schema)
	case config.ProfileMySQL:
		database := firstNonEmptyString(databaseName, node.DatabaseOrPayload())
		if database == "" {
			return "", fmt.Errorf("MySQL 表缺少数据库名称")
		}
		return loadMySQLCreateDefinition(ctx, conn, mysqlShowCreateSQL(SchemaTable, database, object))
	case config.ProfilePostgres:
		return generatePostgresTableDDL(ctx, conn, schema, object)
	default:
		return "", fmt.Errorf("不支持的数据库类型 %q", p.Type)
	}
}

func generateMSSQLTableDDL(ctx context.Context, conn *sql.Conn, schema, object string) (string, error) {
	if schema == "" {
		schema = "dbo"
	}
	rows, err := conn.QueryContext(ctx, `
SELECT c.name, ty.name, c.max_length, c.precision, c.scale,
       c.is_nullable, c.is_identity,
       CONVERT(varchar(50), ic.seed_value),
       CONVERT(varchar(50), ic.increment_value),
       dc.definition
FROM sys.columns c
JOIN sys.tables tb ON tb.object_id = c.object_id
JOIN sys.schemas s ON s.schema_id = tb.schema_id
JOIN sys.types ty ON ty.user_type_id = c.user_type_id
LEFT JOIN sys.identity_columns ic
       ON ic.object_id = c.object_id AND ic.column_id = c.column_id
LEFT JOIN sys.default_constraints dc
       ON dc.parent_object_id = c.object_id AND dc.parent_column_id = c.column_id
WHERE s.name = @p1 AND tb.name = @p2
ORDER BY c.column_id`, schema, object)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var columns []mssqlColumnDefinition
	for rows.Next() {
		var col mssqlColumnDefinition
		if err := rows.Scan(&col.name, &col.typeName, &col.maxLength, &col.precision, &col.scale, &col.nullable, &col.identity, &col.seed, &col.increment, &col.defaultSQL); err != nil {
			return "", err
		}
		columns = append(columns, col)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(columns) == 0 {
		return "", fmt.Errorf("未找到表 %s.%s", schema, object)
	}

	pk, err := loadMSSQLPrimaryKey(ctx, conn, schema, object)
	if err != nil {
		return "", err
	}
	lines := make([]string, 0, len(columns)+1)
	for _, col := range columns {
		line := "    " + quoteMSSQLIdentifier(col.name) + " " + mssqlColumnType(col.typeName, col.maxLength, col.precision, col.scale)
		if col.identity {
			seed, increment := "1", "1"
			if col.seed.Valid && strings.TrimSpace(col.seed.String) != "" {
				seed = strings.TrimSpace(col.seed.String)
			}
			if col.increment.Valid && strings.TrimSpace(col.increment.String) != "" {
				increment = strings.TrimSpace(col.increment.String)
			}
			line += " IDENTITY(" + seed + "," + increment + ")"
		}
		if col.nullable {
			line += " NULL"
		} else {
			line += " NOT NULL"
		}
		if col.defaultSQL.Valid && strings.TrimSpace(col.defaultSQL.String) != "" {
			line += " DEFAULT " + strings.TrimSpace(col.defaultSQL.String)
		}
		lines = append(lines, line)
	}
	if pk.name != "" && len(pk.columns) > 0 {
		quotedColumns := make([]string, len(pk.columns))
		for i, column := range pk.columns {
			quotedColumns[i] = quoteMSSQLIdentifier(column)
		}
		lines = append(lines, "    CONSTRAINT "+quoteMSSQLIdentifier(pk.name)+" PRIMARY KEY ("+strings.Join(quotedColumns, ", ")+")")
	}
	return "CREATE TABLE " + quoteMSSQLIdentifier(schema) + "." + quoteMSSQLIdentifier(object) + " (\n" + strings.Join(lines, ",\n") + "\n);", nil
}

func loadMSSQLPrimaryKey(ctx context.Context, conn *sql.Conn, schema, object string) (mssqlPrimaryKey, error) {
	rows, err := conn.QueryContext(ctx, `
SELECT i.name, c.name, ic.key_ordinal
FROM sys.indexes i
JOIN sys.index_columns ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id
JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
JOIN sys.tables tb ON tb.object_id = i.object_id
JOIN sys.schemas s ON s.schema_id = tb.schema_id
WHERE s.name = @p1 AND tb.name = @p2 AND i.is_primary_key = 1
ORDER BY ic.key_ordinal`, schema, object)
	if err != nil {
		return mssqlPrimaryKey{}, err
	}
	defer rows.Close()
	var pk mssqlPrimaryKey
	for rows.Next() {
		var name, column string
		var ordinal int64
		if err := rows.Scan(&name, &column, &ordinal); err != nil {
			return mssqlPrimaryKey{}, err
		}
		if pk.name == "" {
			pk.name = name
		}
		pk.columns = append(pk.columns, column)
	}
	return pk, rows.Err()
}

func generateOracleTableDDL(ctx context.Context, conn *sql.Conn, object, schema string) (string, error) {
	if schema == "" {
		return "", fmt.Errorf("Oracle 表缺少 Schema")
	}
	row := conn.QueryRowContext(ctx, `SELECT DBMS_METADATA.GET_DDL('TABLE', :1, :2) FROM DUAL`, strings.ToUpper(object), strings.ToUpper(schema))
	var value any
	if err := row.Scan(&value); err != nil {
		return "", err
	}
	ddl := databaseTextValue(value)
	if strings.TrimSpace(ddl) == "" {
		return "", fmt.Errorf("未生成表 %s.%s 的建表语句", schema, object)
	}
	return strings.TrimSpace(ddl), nil
}

func databaseTextValue(value any) string {
	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return value
	case []byte:
		return string(value)
	default:
		return fmt.Sprint(value)
	}
}

func mysqlShowCreateSQL(kind SchemaKind, database, object string) string {
	objectType := "TABLE"
	switch kind {
	case SchemaView:
		objectType = "VIEW"
	case SchemaFunction:
		objectType = "FUNCTION"
	case SchemaProcedure:
		objectType = "PROCEDURE"
	case SchemaTrigger:
		// 没有这一档，触发器会带着自己的名字发出 `SHOW CREATE TABLE`（下面的默认档），
		// 名字撞上某张表时读到的就是那张表的结构（§6.21.30）。
		objectType = "TRIGGER"
	}
	return "SHOW CREATE " + objectType + " " + mysqlQualifiedName(database, object)
}

// loadMySQLCreateDefinition handles the different SHOW CREATE result shapes:
// tables/views return the DDL in column 2, routines return it in the column
// whose name starts with Create, and triggers name it "SQL Statement".
func loadMySQLCreateDefinition(ctx context.Context, conn *sql.Conn, statement string) (string, error) {
	rows, err := conn.QueryContext(ctx, statement)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return "", err
	}
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return "", err
		}
		return "", fmt.Errorf("MySQL 未返回对象源码")
	}
	values := make([]any, len(columns))
	scanArgs := make([]any, len(values))
	for i := range values {
		scanArgs[i] = &values[i]
	}
	if err := rows.Scan(scanArgs...); err != nil {
		return "", err
	}
	for i, column := range columns {
		name := strings.ToLower(strings.TrimSpace(column))
		// 触发器是这一家里唯一没有 `Create …` 列的 SHOW CREATE 形状：它的正文列叫
		// `SQL Statement`，而**第 2 列是 sql_mode**。不认列名就走到下面的按位置取，
		// 交回的是 `NO_ZERO_DATE,…` 这类会话变量——页签有内容、状态栏说成功，
		// 但用户读到的不是触发器定义（§6.21.30）。
		if strings.HasPrefix(name, "create ") || name == "sql statement" {
			return databaseTextValue(values[i]), rows.Err()
		}
	}
	if len(values) > 1 {
		return databaseTextValue(values[1]), rows.Err()
	}
	return "", fmt.Errorf("MySQL 未返回对象源码列")
}

func quoteMSSQLIdentifier(value string) string {
	return "[" + strings.ReplaceAll(value, "]", "]]") + "]"
}

// ---- 对象详情（只读） ----
//
// 一期最小的「查看详情」：印完整限定名与身份字段。它**不发任何 SQL**——所有字段都
// 取自节点自己，所以未连接、别的方言、甚至离线时都能开。

func (v *View) openSchemaDetails(gtx gio.Context, node *SchemaNode) {
	if node == nil || node.Kind == SchemaFolder {
		return
	}
	v.schemaDetailNode = node
	v.schemaDetailOpen = true
	gtx.Execute(key.FocusCmd{Tag: &v.schemaDetailModalTag})
}

func (v *View) closeSchemaDetails() {
	v.schemaDetailOpen = false
	v.schemaDetailNode = nil
}

// processSchemaDetailKeys 只认 Esc：这是个只读弹窗，没有输入框。
func (v *View) processSchemaDetailKeys(gtx gio.Context) {
	filters := []event.Filter{key.Filter{Focus: &v.schemaDetailModalTag, Name: key.NameEscape}}
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if ke.Name == key.NameEscape {
			v.closeSchemaDetails()
		}
	}
}

// schemaKindLabel 是对象详情里「类型」那一行，也当对象树的类型话术。
func schemaKindLabel(kind SchemaKind) string {
	switch kind {
	case SchemaTable:
		return "表"
	case SchemaView:
		return "视图"
	case SchemaFunction:
		return "函数"
	case SchemaProcedure:
		return "存储过程"
	case SchemaColumn:
		return "列"
	case SchemaIndex:
		return "索引"
	case SchemaConstraint:
		return "约束"
	case SchemaPartition:
		return "分区"
	case SchemaTrigger:
		return "触发器"
	case SchemaSequence:
		return "序列"
	}
	return "文件夹"
}

// schemaObjectIDLabel 说明 ObjectID 那一格是**什么作用域**的号：表与约束是库内
// object_id，列与索引是表内序号（column_id／index_id）。不写清作用域，用户会拿它
// 当全局唯一键去跨库对（§6.21.2 那张按方言可得性表的结论）。
func schemaObjectIDLabel(kind SchemaKind) string {
	switch kind {
	case SchemaColumn:
		return "column_id（表内）"
	case SchemaIndex:
		return "index_id（表内）"
	case SchemaTable, SchemaConstraint, SchemaTrigger, SchemaSequence:
		return "object_id"
	}
	return ""
}

// schemaQualifiedLabel 交回印给人看的完整限定名。表下的子节点要把父表带上
// （`[ERP].[dbo].[orders].[order_id]`）——只印 `order_id` 等于没说这是哪张表的。
func (v *View) schemaQualifiedLabel(node *SchemaNode) string {
	if node == nil {
		return ""
	}
	profile := v.schemaNodeProfile(node)
	schemaName := strings.TrimSpace(node.Schema)
	object := strings.TrimSpace(node.Name)
	if table := strings.TrimSpace(node.Table); table != "" {
		object = table + "." + object
	} else if s, leaf := schemaObjectParts(node); s != "" && leaf != "" {
		schemaName, object = s, leaf
	}
	parts := make([]string, 0, 3)
	if database := strings.TrimSpace(node.DatabaseOrPayload()); database != "" && schemaName != "" {
		parts = append(parts, database)
	}
	if schemaName != "" {
		parts = append(parts, schemaName)
	}
	parts = append(parts, object)
	return v.quoteObjectNameForProfile(strings.Join(parts, "."), profile)
}

// schemaDetailRows 组装「标签 → 值」若干行：先身份、再位置、最后备注。
func (v *View) schemaDetailRows(node *SchemaNode) [][2]string {
	if node == nil {
		return nil
	}
	rows := [][2]string{
		{"类型", schemaKindLabel(node.Kind)},
		{"限定名", v.schemaQualifiedLabel(node)},
	}
	if table := strings.TrimSpace(node.Table); table != "" {
		rows = append(rows, [2]string{"所属表", table})
	}
	if database := strings.TrimSpace(node.DatabaseOrPayload()); database != "" {
		rows = append(rows, [2]string{"库", database})
	}
	if schemaName := strings.TrimSpace(node.Schema); schemaName != "" {
		rows = append(rows, [2]string{"Schema", schemaName})
	}
	if connection := strings.TrimSpace(node.Connection); connection != "" {
		rows = append(rows, [2]string{"连接", connection})
	}
	if label := schemaObjectIDLabel(node.Kind); label != "" && node.ObjectID != 0 {
		rows = append(rows, [2]string{label, strconv.FormatUint(node.ObjectID, 10)})
	}
	if desc := strings.TrimSpace(node.Desc); desc != "" {
		rows = append(rows, [2]string{"说明", desc})
	}
	return rows
}

func (v *View) layoutSchemaDetailsModal(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	rows := v.schemaDetailRows(v.schemaDetailNode)
	return gio.Stack{Alignment: gio.Center}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return components.Background(gtx, theme.ColorScrimDialog, func(gtx gio.Context) gio.Dimensions {
				return gio.Dimensions{Size: gtx.Constraints.Max}
			})
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			// 限宽：不限的话长限定名会把卡片撑到整窗宽。
			if max := gtx.Dp(unit.Dp(460)); gtx.Constraints.Max.X > max {
				gtx.Constraints.Max.X = max
			}
			return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
				return gio.UniformInset(unit.Dp(24)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					children := []gio.FlexChild{
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							lbl := material.Body1(th.Theme, "对象详情")
							lbl.Color = theme.ColorOnSurface
							lbl.TextSize = unit.Sp(14)
							lbl.Font.Weight = font.SemiBold
							return lbl.Layout(gtx)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
					}
					for _, row := range rows {
						row := row
						children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return layoutSchemaDetailRow(gtx, th, row[0], row[1])
						}))
					}
					children = append(children,
						gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.schemaDetailClose.Layout(gtx, th) }),
							)
						}),
					)
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
				})
			})
		}),
	)
}

func layoutSchemaDetailRow(gtx gio.Context, th *theme.Theme, label, value string) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Baseline}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(unit.Dp(84))
			gtx.Constraints.Max.X = gtx.Dp(unit.Dp(84))
			lbl := material.Body1(th.Theme, label)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(12)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, value)
			lbl.Color = theme.ColorOnSurface
			lbl.TextSize = unit.Sp(12)
			return lbl.Layout(gtx)
		}),
	)
}

func mssqlColumnType(typeName string, maxLength, precision, scale int64) string {
	name := strings.ToLower(strings.TrimSpace(typeName))
	switch name {
	case "varchar", "char", "varbinary", "binary":
		if maxLength < 0 {
			return name + "(MAX)"
		}
		return fmt.Sprintf("%s(%d)", name, maxLength)
	case "nvarchar", "nchar":
		if maxLength < 0 {
			return name + "(MAX)"
		}
		return fmt.Sprintf("%s(%d)", name, maxLength/2)
	case "decimal", "numeric":
		return fmt.Sprintf("%s(%d,%d)", name, precision, scale)
	case "datetime2", "datetimeoffset", "time":
		return fmt.Sprintf("%s(%d)", name, scale)
	default:
		return typeName
	}
}
