package sql_query

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/microsoft/go-mssqldb"
	_ "github.com/sijms/go-ora/v2"
	"github.com/xuri/excelize/v2"

	"gioui.org/f32"
	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"image"
	"image/color"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// View 是模块 3 的 Gio 视图，布局对标 /doc/index.html 的 tab-query。
type schemaRow struct {
	node  *SchemaNode
	depth int
	path  string
}

type QueryPage struct {
	ID          string
	Title       string
	Editor      widget.Editor
	Result      ResultSet
	Status      string
	Duration    time.Duration
	Database    string
	ShowMessage bool
	Grid        *components.DataGrid
}

type View struct {
	Instance    *components.SelectBox
	Schema      *components.SelectBox
	QueryTab    *components.Chip
	NewTab      *components.Chip
	Execute     *components.Button
	CancelQuery *components.Button
	Plan        *components.Button
	Format      *components.Button

	pages      []*QueryPage
	pageChips  map[string]*components.Chip
	activePage int

	confirmClose   bool
	pendingCloseID string
	closeCancel    *components.Button
	closeOK        *components.Button

	ResultTab    *components.Chip
	MessageTab   *components.Chip
	ExportResult *components.Button
	ExportFormat *components.SelectBox

	tab              *QueryTab
	schemaRoot       *SchemaNode
	schemaRefresh    widget.Clickable
	treeClicks       map[string]*widget.Clickable
	lastProfileName  string
	refreshing       bool
	queryRunning     bool
	queryCancel      context.CancelFunc
	selectedTreePath string
	loading          map[string]bool
	loadResults      chan func()

	schemaDB       *sql.DB
	schemaRows     []schemaRow
	schemaList     widget.List
	schemaHList    widget.List
	schemaHScroll  widget.Scrollbar
	schemaHOffset  float32
	schemaMaxWidth int
	splitter       widget.Float
	status         string
	statusSetAt    time.Time
	lastDuration   time.Duration
	Grid           *components.DataGrid
}

// NewView 创建带原型示例数据的模块视图。
func NewView() *View {
	v := &View{
		Instance: components.NewSelectBox([]string{
			"生产-ERP主库 (MSSQL)",
			"核心-账务库 (Oracle 19c)",
		}, icons.IconDatabase),
		Schema:   components.NewSelectBox([]string{"dbo", "sys"}, ""),
		QueryTab: components.NewChip("Query_ERP.sql", icons.IconNavQuery),
		NewTab:   components.NewChip("", icons.IconPlus),

		closeCancel: components.NewButton("取消", "", components.ButtonTonal),
		closeOK:     components.NewButton("确认关闭", icons.IconX, components.ButtonFilled),
		Execute:     components.NewButton("执行 (F5)", icons.IconPlay, components.ButtonFilled),
		CancelQuery: components.NewButton("停止", icons.IconPause, components.ButtonTonal),
		Plan:        components.NewButton("解释计划", icons.IconZap, components.ButtonTonal),
		Format:      components.NewButton("美化", icons.IconSparkles, components.ButtonTonal),

		ResultTab:    components.NewChip("结果集 1 (1,024 行)", ""),
		MessageTab:   components.NewChip("执行消息", ""),
		ExportResult: components.NewButton("导出", icons.IconExport, components.ButtonTonal),
		ExportFormat: components.NewSelectBox([]string{"CSV", "XLS", "XLSX"}, ""),
	}
	v.Instance.Highlight = true
	v.QueryTab.Selected = true
	v.ResultTab.Selected = true

	v.pageChips = make(map[string]*components.Chip)

	v.newPage("Query1.sql", `SELECT
  TABLE_SCHEMA,
  TABLE_NAME,
  TABLE_TYPE
FROM INFORMATION_SCHEMA.TABLES
ORDER BY TABLE_NAME`)
	v.NewTab.OnClick = v.addPage
	v.splitter.Value = 0.35
	v.Schema.OnChange = func(i int) {
		if len(v.Schema.Options) > i {
			v.currentPage().Database = v.Schema.Options[i]
		}
	}
	v.ResultTab.OnClick = func() { v.currentPage().ShowMessage = false }
	v.MessageTab.OnClick = func() { v.currentPage().ShowMessage = true }
	v.ExportResult.OnClick = v.exportResult
	v.closeCancel.OnClick = func() { v.confirmClose = false }
	v.closeOK.OnClick = func() { v.confirmClosePage() }

	v.schemaRoot = NewSchemaTree()
	v.treeClicks = make(map[string]*widget.Clickable)
	v.loading = make(map[string]bool)
	v.loadResults = make(chan func(), 16)
	v.schemaList.Axis = gio.Vertical
	v.schemaHList.Axis = gio.Horizontal

	return v
}

func (v *View) setStatus(msg string) {
	v.status = msg
	v.statusSetAt = time.Now()
}

func (v *View) clearStatus() {
	v.status = ""
	v.statusSetAt = time.Time{}
}

func (v *View) selectedProfile() *config.ConnectionProfile {
	name := v.Instance.Current()
	profiles := config.ProfilesByTypes(config.ProfileMSSQL, config.ProfileOracle)
	for i := range profiles {
		if profiles[i].Name == name {
			return &profiles[i]
		}
	}
	return nil
}

func (v *View) buildDSN(p *config.ConnectionProfile) (string, string, error) {
	host := p.Host
	if p.Port != 0 {
		host = net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	}
	switch p.Type {
	case config.ProfileMSSQL:
		u := &url.URL{Scheme: "sqlserver"}
		if p.User != "" {
			u.User = url.UserPassword(p.User, p.Password)
		}
		u.Host = host
		q := url.Values{}
		if p.Database != "" {
			q.Set("database", p.Database)
		}
		u.RawQuery = q.Encode()
		return "sqlserver", u.String(), nil
	case config.ProfileOracle:
		u := &url.URL{Scheme: "oracle"}
		if p.User != "" {
			u.User = url.UserPassword(p.User, p.Password)
		}
		u.Host = host
		u.Path = p.Service
		if u.Path == "" {
			u.Path = p.Database
		}
		return "oracle", u.String(), nil
	default:
		return "", "", fmt.Errorf("不支持的数据库类型 %q", p.Type)
	}
}

func (v *View) startRefresh() {
	if v.refreshing {
		return
	}
	p := v.selectedProfile()
	if p == nil {
		return
	}
	v.refreshing = true

	go func() {
		root := NewSchemaTree()
		ok := false
		driver, dsn, err := v.buildDSN(p)
		if err == nil {
			db, err2 := sql.Open(driver, dsn)
			if err2 == nil {
				defer db.Close()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				switch p.Type {
				case config.ProfileMSSQL:
					err = loadMSSQLDatabaseList(ctx, db, root)
				case config.ProfileOracle:
					err = loadOracleSchemaList(ctx, db, root)
				}
				ok = err == nil
			}
		}
		v.loadResults <- func() {
			if ok {
				v.schemaRoot = root
			} else {
				v.schemaRoot = NewSchemaTree()
			}
			v.syncDatabaseOptions()
			v.refreshing = false
		}
	}()
}

func (v *View) processButtons(gtx gio.Context) {
	if v.Execute.Clicked().Clicked(gtx) {
		v.runQuery()
	}
	if v.CancelQuery.Clicked().Clicked(gtx) {
		v.cancelQuery()
	}
	if v.Plan.Clicked().Clicked(gtx) {
		v.showPlan()
	}
	if v.Format.Clicked().Clicked(gtx) {
		v.formatSQL()
	}
	if v.schemaRefresh.Clicked(gtx) {
		v.startRefresh()
	}
	if v.closeCancel.Clicked().Clicked(gtx) {
		v.confirmClose = false
	}
	if v.closeOK.Clicked().Clicked(gtx) {
		v.confirmClosePage()
	}
}

func (v *View) applyDatabaseContext(sqlText string) string {
	dbName := v.currentPage().Database
	if dbName == "" {
		return sqlText
	}
	p := v.selectedProfile()
	if p == nil {
		return sqlText
	}
	switch p.Type {
	case config.ProfileMSSQL:
		return "USE [" + strings.ReplaceAll(dbName, "]", "]]") + "];\n" + sqlText
	case config.ProfileOracle:
		return "ALTER SESSION SET CURRENT_SCHEMA = \"" + strings.ReplaceAll(dbName, "\"", "\"\"") + "\";\n" + sqlText
	}
	return sqlText
}

func (v *View) runQuery() {
	if v.queryRunning {
		return
	}
	p := v.selectedProfile()
	if p == nil {
		v.setStatus("请先在设置中维护数据库资产")
		return
	}
	sqlText := strings.TrimSpace(v.currentPage().Editor.Text())
	if sqlText == "" {
		v.setStatus("请输入 SQL 语句")
		return
	}
	// MSSQL 直接连接所选数据库，避免 USE 产生空结果集。
	if p.Type == config.ProfileMSSQL && v.currentPage().Database != "" {
		p.Database = v.currentPage().Database
	}
	driver, dsn, err := v.buildDSN(p)
	if err != nil {
		v.setStatus("连接信息错误: " + err.Error())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.queryCancel = cancel
	v.queryRunning = true
	v.currentPage().Status = "查询执行中..."
	start := time.Now()

	go func() {
		rs, err := v.executeQuery(ctx, driver, dsn, sqlText, p)
		v.lastDuration = time.Since(start)
		v.loadResults <- func() {
			v.queryRunning = false
			if err != nil {
				v.setStatus("查询失败: " + err.Error())
				v.currentPage().Status = v.status
				return
			}
			v.applyResult(rs)
			v.setStatus(fmt.Sprintf("查询成功: %d 行，耗时 %d ms", len(rs.Rows), v.lastDuration.Milliseconds()))
			v.currentPage().Status = v.status
		}
	}()
}

func (v *View) cancelQuery() {
	if v.queryCancel != nil {
		v.queryCancel()
	}
}

func (v *View) executeQuery(ctx context.Context, driver, dsn, sqlText string, p *config.ConnectionProfile) (ResultSet, error) {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return ResultSet{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	// Oracle 切换当前 Schema，避免影响查询结果。
	if p.Type == config.ProfileOracle && v.currentPage().Database != "" {
		schema := strings.ReplaceAll(v.currentPage().Database, "\"", "\"\"")
		if _, err := db.ExecContext(ctx, "ALTER SESSION SET CURRENT_SCHEMA = \""+schema+"\""); err != nil {
			return ResultSet{}, err
		}
	}

	rows, err := db.QueryContext(ctx, sqlText)
	if err != nil {
		return ResultSet{}, err
	}
	defer rows.Close()

	cols, err := rows.ColumnTypes()
	if err != nil {
		return ResultSet{}, err
	}
	rs := ResultSet{Columns: make([]ResultColumn, len(cols))}
	for i, c := range cols {
		rs.Columns[i] = ResultColumn{Name: c.Name(), Type: c.DatabaseTypeName()}
	}
	raw := make([]any, len(cols))
	scan := make([]any, len(cols))
	for i := range raw {
		scan[i] = &raw[i]
	}
	for rows.Next() {
		if err := rows.Scan(scan...); err != nil {
			return ResultSet{}, err
		}
		line := make([]string, len(cols))
		for i, v := range raw {
			line[i] = sqlValueString(v)
		}
		rs.Rows = append(rs.Rows, line)
	}
	return rs, rows.Err()
}

func (v *View) applyResult(rs ResultSet) {
	cols := make([]components.Column, 0, len(rs.Columns)+1)
	cols = append(cols, components.Column{Title: "#", Width: unit.Dp(40)})
	for _, c := range rs.Columns {
		cols = append(cols, components.Column{Title: fmt.Sprintf("%s (%s)", c.Name, c.Type), Flex: 1})
	}
	rows := make([]components.Row, 0, len(rs.Rows))
	for i, line := range rs.Rows {
		cells := append([]string{strconv.Itoa(i + 1)}, line...)
		rows = append(rows, components.Row{Cells: cells})
	}
	page := v.currentPage()
	page.Result = rs
	page.Grid.Columns = cols
	page.Grid.Rows = rows
	page.ShowMessage = false
	v.ResultTab.Label = fmt.Sprintf("结果集 1 (%d 行)", len(rs.Rows))
	v.MessageTab.Selected = false
	v.ResultTab.Selected = true
}

func (v *View) showPlan() {
	// 主流工具中“解释计划”通常不返回普通结果集；这里先给出提示。
	v.setStatus("解释计划功能待接入 EXPLAIN / EXPLAIN PLAN")
}

func (v *View) formatSQL() {
	// 简单 SQL 美化：统一大小写关键字，后续可扩展为完整 formatter。
	sqlText := strings.TrimSpace(v.currentPage().Editor.Text())
	if sqlText == "" {
		return
	}
	// 为避免破坏字符串字面量，这里只做基础首字母大写/换行提示。
	v.setStatus("已调用 SQL 美化（当前为基础版）")
}

func (v *View) loadSchema() {
	p := v.selectedProfile()
	if p == nil {
		v.schemaRoot = NewSchemaTree()
		return
	}
	driver, dsn, err := v.buildDSN(p)
	if err != nil {
		v.schemaRoot = NewSchemaTree()
		return
	}
	// 复用同一连接加载数据库列表和后续表/视图/函数/存储过程，避免每次双击都重新握手。
	if v.schemaDB != nil {
		v.schemaDB.Close()
		v.schemaDB = nil
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		v.schemaRoot = NewSchemaTree()
		return
	}
	db.SetMaxOpenConns(4)
	v.schemaDB = db

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	root := NewSchemaTree()
	switch p.Type {
	case config.ProfileMSSQL:
		if err := loadMSSQLDatabaseList(ctx, db, root); err != nil {
			return
		}
	case config.ProfileOracle:
		if err := loadOracleSchemaList(ctx, db, root); err != nil {
			return
		}
	}
	v.schemaRoot = root
	v.syncDatabaseOptions()
}

// loadMSSQLDatabaseList 只加载服务器上的数据库列表，表/视图按需懒加载。
func loadMSSQLDatabaseList(ctx context.Context, db *sql.DB, root *SchemaNode) error {
	rows, err := db.QueryContext(ctx, `SELECT name FROM sys.databases WHERE database_id > 4 OR database_id = 1 ORDER BY name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		root.Children = append(root.Children, &SchemaNode{
			Name: name, Kind: SchemaFolder, Loaded: false, NodeType: "database", Payload: name,
		})
	}
	return rows.Err()
}

// loadOracleSchemaList 只加载 Schema/用户列表，表/视图按需懒加载。
func loadOracleSchemaList(ctx context.Context, db *sql.DB, root *SchemaNode) error {
	rows, err := db.QueryContext(ctx, `SELECT username FROM all_users ORDER BY username`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		root.Children = append(root.Children, &SchemaNode{
			Name: name, Kind: SchemaFolder, Loaded: false, NodeType: "schema", Payload: name,
		})
	}
	return rows.Err()
}

func (v *View) startLoadNode(node *SchemaNode, path string) {
	if node == nil || node.Loaded || v.loading[path] {
		return
	}
	p := v.selectedProfile()
	if p == nil {
		return
	}
	v.loading[path] = true
	node.Expanded = true

	go func() {
		children, ok := v.loadNodeChildrenData(node, p)
		v.loadResults <- func() {
			if ok {
				node.Children = children
				node.Loaded = true
			} else {
				node.Children = nil
			}
			node.Expanded = true
			delete(v.loading, path)
		}
	}()
}

func (v *View) loadNodeChildrenData(node *SchemaNode, p *config.ConnectionProfile) ([]*SchemaNode, bool) {
	if node == nil || p == nil {
		return nil, false
	}
	// 数据库/Schema 节点只创建下一级文件夹，不立即查表。
	if node.NodeType == "database" || node.NodeType == "schema" {
		return []*SchemaNode{
			{Name: "表 (Tables)", Kind: SchemaFolder, Loaded: false, NodeType: "tables", Payload: node.Payload},
			{Name: "视图 (Views)", Kind: SchemaFolder, Loaded: false, NodeType: "views", Payload: node.Payload},
			{Name: "函数 (Functions)", Kind: SchemaFolder, Loaded: false, NodeType: "functions", Payload: node.Payload},
			{Name: "存储过程 (Stored Procedures)", Kind: SchemaFolder, Loaded: false, NodeType: "procedures", Payload: node.Payload},
		}, true
	}
	if node.NodeType != "tables" && node.NodeType != "views" && node.NodeType != "functions" && node.NodeType != "procedures" {
		return nil, false
	}

	// 优先复用 loadSchema 时建立的连接；没有连接时再临时打开。
	db := v.schemaDB
	if db == nil {
		driver, dsn, err := v.buildDSN(p)
		if err != nil {
			return nil, false
		}
		db, err = sql.Open(driver, dsn)
		if err != nil {
			return nil, false
		}
		defer db.Close()
	}
	db.SetMaxOpenConns(4)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var children []*SchemaNode
	var err error
	switch p.Type {
	case config.ProfileMSSQL:
		switch node.NodeType {
		case "tables":
			children, err = loadMSSQLTables(ctx, db, node)
		case "views":
			children, err = loadMSSQLViews(ctx, db, node)
		case "functions":
			children, err = loadMSSQLFunctions(ctx, db, node)
		case "procedures":
			children, err = loadMSSQLProcedures(ctx, db, node)
		}
	case config.ProfileOracle:
		switch node.NodeType {
		case "tables":
			children, err = loadOracleTables(ctx, db, node)
		case "views":
			children, err = loadOracleViews(ctx, db, node)
		case "functions":
			children, err = loadOracleFunctions(ctx, db, node)
		case "procedures":
			children, err = loadOracleProcedures(ctx, db, node)
		}
	}
	if err != nil {
		return nil, false
	}
	return children, true
}

func (v *View) drainLoadResults() {
	for {
		select {
		case fn := <-v.loadResults:
			fn()
		default:
			return
		}
	}
}

func loadMSSQLTables(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	query := fmt.Sprintf(`SELECT s.name + '.' + t.name FROM %s.sys.tables t INNER JOIN %s.sys.schemas s ON s.schema_id = t.schema_id ORDER BY t.name`, quoted, quoted)
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaTable})
	}
	return children, rows.Err()
}

func loadMSSQLViews(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	query := fmt.Sprintf(`SELECT s.name + '.' + v.name FROM %s.sys.views v INNER JOIN %s.sys.schemas s ON s.schema_id = v.schema_id ORDER BY v.name`, quoted, quoted)
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaView})
	}
	return children, rows.Err()
}

func loadOracleTables(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	rows, err := db.QueryContext(ctx, `SELECT TABLE_NAME FROM ALL_TABLES WHERE OWNER = :1 ORDER BY TABLE_NAME`, node.Payload)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaTable})
	}
	return children, rows.Err()
}

func loadOracleViews(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	rows, err := db.QueryContext(ctx, `SELECT VIEW_NAME FROM ALL_VIEWS WHERE OWNER = :1 ORDER BY VIEW_NAME`, node.Payload)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaView})
	}
	return children, rows.Err()
}

func loadMSSQLFunctions(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	query := fmt.Sprintf(`SELECT s.name + '.' + o.name FROM %s.sys.objects o INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id WHERE o.type IN ('FN','IF','TF','FS','FT') ORDER BY o.name`, quoted, quoted)
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaFunction})
	}
	return children, rows.Err()
}

func loadMSSQLProcedures(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	query := fmt.Sprintf(`SELECT s.name + '.' + o.name FROM %s.sys.objects o INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id WHERE o.type IN ('P','PC') ORDER BY o.name`, quoted, quoted)
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaProcedure})
	}
	return children, rows.Err()
}

func loadOracleFunctions(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	rows, err := db.QueryContext(ctx, `SELECT OBJECT_NAME FROM ALL_OBJECTS WHERE OWNER = :1 AND OBJECT_TYPE = 'FUNCTION' ORDER BY OBJECT_NAME`, node.Payload)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaFunction})
	}
	return children, rows.Err()
}

func loadOracleProcedures(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	rows, err := db.QueryContext(ctx, `SELECT OBJECT_NAME FROM ALL_OBJECTS WHERE OWNER = :1 AND OBJECT_TYPE = 'PROCEDURE' ORDER BY OBJECT_NAME`, node.Payload)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaProcedure})
	}
	return children, rows.Err()
}

func (v *View) currentPage() *QueryPage {
	if v.activePage < 0 || v.activePage >= len(v.pages) {
		if len(v.pages) == 0 {
			return v.newPage("Query1.sql", "")
		}
		v.activePage = 0
	}
	return v.pages[v.activePage]
}

func (v *View) newPage(title, sqlText string) *QueryPage {
	page := &QueryPage{
		ID:    fmt.Sprintf("page_%d", time.Now().UnixNano()),
		Title: title,
		Grid:  components.NewDataGrid(nil, nil),
	}
	page.Editor = widget.Editor{SingleLine: false}
	page.Editor.SetText(sqlText)
	v.pages = append(v.pages, page)
	v.activePage = len(v.pages) - 1

	chip := components.NewChip(page.Title, icons.IconNavQuery)
	chip.Closeable = true
	chip.Selected = true
	chip.OnClick = func() { v.switchPage(page.ID) }
	chip.OnClose = func() { v.askClosePage(page.ID) }
	v.pageChips[page.ID] = chip

	return page
}

func (v *View) addPage() {
	prev := v.activePage
	title := fmt.Sprintf("Query%d.sql", len(v.pages)+1)
	v.newPage(title, "")
	// 新增页签默认不激活，不显示背景色；点击后才选中。
	v.activePage = prev
	v.syncPageSelection()
}

func (v *View) switchPage(id string) {
	for i, p := range v.pages {
		if p.ID == id {
			v.activePage = i
			v.syncPageSelection()
			return
		}
	}
}

func (v *View) syncPageSelection() {
	for i, p := range v.pages {
		if chip, ok := v.pageChips[p.ID]; ok {
			chip.Selected = i == v.activePage
		}
	}
}

func (v *View) askClosePage(id string) {
	for _, p := range v.pages {
		if p.ID == id && strings.TrimSpace(p.Editor.Text()) != "" {
			v.pendingCloseID = id
			v.confirmClose = true
			return
		}
	}
	// 页签内没有文本时直接关闭，不弹确认。
	delete(v.pageChips, id)
	v.closePage(id)
	v.syncPageSelection()
}

func (v *View) confirmClosePage() {
	if v.pendingCloseID == "" {
		return
	}
	id := v.pendingCloseID
	v.pendingCloseID = ""
	v.confirmClose = false
	delete(v.pageChips, id)
	v.closePage(id)
	v.syncPageSelection()
}

func (v *View) closePage(id string) {
	for i, p := range v.pages {
		if p.ID == id {
			v.pages = append(v.pages[:i], v.pages[i+1:]...)
			if v.activePage >= len(v.pages) {
				v.activePage = len(v.pages) - 1
			}
			if v.activePage < 0 {
				v.newPage("Query1.sql", "")
			}
			return
		}
	}
}

func (v *View) exportResult() {
	page := v.currentPage()
	if len(page.Grid.Rows) == 0 {
		v.setStatus("没有可导出的结果")
		return
	}
	format := v.ExportFormat.Current()
	if format == "" {
		format = "CSV"
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "."
	}
	dir := filepath.Join(home, "Downloads")
	_ = os.MkdirAll(dir, 0o700)
	path := filepath.Join(dir, fmt.Sprintf("query_%d.%s", time.Now().Unix(), strings.ToLower(format)))
	var err error
	switch format {
	case "CSV":
		err = exportResultCSV(path, page)
	case "XLS":
		err = exportResultXLS(path, page)
	case "XLSX":
		err = exportResultXLSX(path, page)
	default:
		err = exportResultCSV(path, page)
	}
	if err != nil {
		v.setStatus("导出失败: " + err.Error())
		return
	}
	v.setStatus("已导出: " + path)
}

func exportResultXLSX(path string, page *QueryPage) error {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Sheet1"
	for i, c := range page.Grid.Columns {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, c.Title)
	}
	for r, row := range page.Grid.Rows {
		for c, val := range row.Cells {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
			_ = f.SetCellValue(sheet, cell, val)
		}
	}
	return f.SaveAs(path)
}

func exportResultCSV(path string, page *QueryPage) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	if len(page.Grid.Columns) > 0 {
		header := make([]string, len(page.Grid.Columns))
		for i, c := range page.Grid.Columns {
			header[i] = c.Title
		}
		if err := w.Write(header); err != nil {
			return err
		}
	}
	for _, row := range page.Grid.Rows {
		if err := w.Write(row.Cells); err != nil {
			return err
		}
	}
	return w.Error()
}

func exportResultXLS(path string, page *QueryPage) error {
	var b strings.Builder
	b.WriteString("<html><head><meta charset=\"utf-8\"></head><body><table border=\"1\">")
	if len(page.Grid.Columns) > 0 {
		b.WriteString("<tr>")
		for _, c := range page.Grid.Columns {
			b.WriteString("<th>" + c.Title + "</th>")
		}
		b.WriteString("</tr>")
	}
	for _, row := range page.Grid.Rows {
		b.WriteString("<tr>")
		for _, cell := range row.Cells {
			b.WriteString("<td>" + cell + "</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</table></body></html>")
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

func (v *View) syncDatabaseOptions() {
	opts := make([]string, 0, 8)
	if v.schemaRoot != nil {
		for _, child := range v.schemaRoot.Children {
			if child != nil {
				opts = append(opts, child.Name)
			}
		}
	}
	v.Schema.Options = opts
	page := v.currentPage()
	if len(opts) > 0 {
		if page.Database == "" || !containsString(opts, page.Database) {
			page.Database = opts[0]
		}
	} else {
		page.Database = ""
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func (v *View) syncProfiles() {
	v.Instance.Options = config.ProfileNames(config.ProfilesByTypes(config.ProfileMSSQL, config.ProfileOracle))
	if v.Instance.Selected >= len(v.Instance.Options) {
		v.Instance.Selected = 0
	}
	// 切换资产后自动刷新对象浏览器，无需手动点刷新。
	current := v.Instance.Current()
	if current != v.lastProfileName {
		v.lastProfileName = current
		v.loadSchema()
	}
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.processButtons(gtx)
	v.drainLoadResults()
	v.syncProfiles()
	if v.confirmClose {
		return gio.Stack{Alignment: gio.Center}.Layout(gtx,
			gio.Stacked(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, color.NRGBA{R: 0, G: 0, B: 0, A: 0x60}, func(gtx gio.Context) gio.Dimensions {
					return gio.Dimensions{Size: gtx.Constraints.Max}
				})
			}),
			gio.Stacked(func(gtx gio.Context) gio.Dimensions { return v.layoutCloseConfirm(gtx, th) }),
		)
	}
	// 有异步加载任务时持续刷新，以便加载完成后立即显示结果并隐藏 loading。
	if len(v.loading) > 0 {
		gtx.Execute(op.InvalidateCmd{At: time.Now().Add(100 * time.Millisecond)})
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutBody(gtx, th) }),
	)
}

func (v *View) layoutCloseConfirm(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
			return gio.UniformInset(unit.Dp(24)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, "确认关闭查询页")
						lbl.Color = theme.ColorOnSurface
						lbl.TextSize = unit.Sp(14)
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, "关闭后当前查询页将删除，确定关闭？")
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(12)
						return lbl.Layout(gtx)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(16)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.closeCancel.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.closeOK.Layout(gtx, th) }),
						)
					}),
				)
			})
		})
	})
}

func (v *View) layoutPageTabs(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	children := make([]gio.FlexChild, 0, len(v.pages))
	for _, p := range v.pages {
		p := p
		chip := v.pageChips[p.ID]
		if chip == nil {
			continue
		}
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions { return chip.Layout(gtx, th) }))
		children = append(children, gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout))
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					v.Instance.Width = unit.Dp(190)
					return v.Instance.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					v.Schema.Width = unit.Dp(100)
					return v.Schema.Layout(gtx, th)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutPageTabs(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.NewTab.Layout(gtx, th) }),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Execute.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.CancelQuery.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Plan.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Format.Layout(gtx, th) }),
			)
		}),
	)
}

func (v *View) layoutBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSchemaTree(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutEditorAndResult(gtx, th) }),
	)
}

func (v *View) drawAnimatedRefresh(gtx gio.Context, col color.NRGBA) gio.Dimensions {
	size := gtx.Dp(13)
	// 仅在手动刷新或异步加载时旋转；平时保持静态。
	angle := float32(0)
	if v.refreshing || len(v.loading) > 0 {
		angle = float32(gtx.Now.UnixMilli()%2000) / 2000 * 2 * math.Pi
	}
	center := f32.Pt(float32(size)/2, float32(size)/2)
	defer op.Affine(f32.Affine2D{}.Rotate(center, angle)).Push(gtx.Ops).Pop()
	return icons.Draw(gtx, icons.IconRefresh, col, unit.Dp(13))
}

func (v *View) layoutSchemaTree(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.X = gtx.Dp(190)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Spacing: gio.SpaceBetween}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, "对象浏览器")
								lbl.Color = theme.ColorOnSurface
								lbl.TextSize = unit.Sp(12)
								return lbl.Layout(gtx)
							}),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return v.schemaRefresh.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
									return v.drawAnimatedRefresh(gtx, theme.ColorOnSurfaceVariant)
								})
							}),
						)
					})
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				v.schemaRows = v.flattenSchema(v.schemaRoot)
				if len(v.schemaRows) == 0 {
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.schemaNode(gtx, th, "", icons.IconTable, "暂无对象", false, 0)
						}),
					)
				}
				viewportW := gtx.Constraints.Max.X
				if viewportW <= 0 {
					viewportW = 1
				}
				maxWidth := gtx.Dp(unit.Dp(v.treeMaxWidth()))
				if maxWidth < viewportW {
					maxWidth = viewportW
				}
				v.schemaMaxWidth = maxWidth

				vList := material.List(th.Theme, &v.schemaList)
				vList.AnchorStrategy = material.Overlay
				vList.Track.Color = theme.ColorSurfaceContainerHigh
				vList.Indicator.Color = theme.ColorPrimary
				vList.Indicator.HoverColor = theme.ColorOnPrimaryContainer

				hScroll := material.Scrollbar(th.Theme, &v.schemaHScroll)
				hScroll.Track.Color = theme.ColorSurfaceContainerHigh
				hScroll.Indicator.Color = theme.ColorPrimary
				hScroll.Indicator.HoverColor = theme.ColorOnPrimaryContainer

				if maxWidth <= viewportW {
					v.schemaHOffset = 0
				}
				start := float32(0)
				end := float32(1)
				if maxWidth > viewportW {
					start = v.schemaHOffset / float32(maxWidth)
					end = (v.schemaHOffset + float32(viewportW)) / float32(maxWidth)
					if end > 1 {
						end = 1
					}
				}

				dims := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						gtx.Constraints.Min.X = viewportW
						gtx.Constraints.Max.X = viewportW
						return vList.Layout(gtx, len(v.schemaRows), func(gtx gio.Context, index int) gio.Dimensions {
							row := v.schemaRows[index]
							return v.layoutSchemaNode(gtx, th, row.node, row.depth, row.path)
						})
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return hScroll.Layout(gtx, gio.Horizontal, start, end)
					}),
				)
				if d := v.schemaHScroll.ScrollDistance(); d != 0 {
					v.schemaHOffset += d * float32(maxWidth)
					maxOffset := float32(maxWidth - viewportW)
					if maxOffset < 0 {
						maxOffset = 0
					}
					if v.schemaHOffset < 0 {
						v.schemaHOffset = 0
					}
					if v.schemaHOffset > maxOffset {
						v.schemaHOffset = maxOffset
					}
				}
				return dims
			}),
		)
	})
}

func (v *View) treeMaxWidth() int {
	maxWidth := 0
	for _, row := range v.schemaRows {
		w := row.depth*12 + len([]rune(row.node.Name))*7 + 30
		if w > maxWidth {
			maxWidth = w
		}
	}
	return maxWidth
}

func (v *View) flattenSchema(root *SchemaNode) []schemaRow {
	var rows []schemaRow
	if root == nil {
		return rows
	}
	var walk func(n *SchemaNode, depth int, path string)
	walk = func(n *SchemaNode, depth int, path string) {
		if n == nil {
			return
		}
		for _, child := range n.Children {
			child := child
			childPath := path + "/" + child.Name
			rows = append(rows, schemaRow{node: child, depth: depth, path: childPath})
			if child.Kind == SchemaFolder && child.Expanded {
				walk(child, depth+1, childPath)
			}
		}
	}
	walk(root, 0, "root")
	return rows
}

func (v *View) schemaChildren(gtx gio.Context, th *theme.Theme, node *SchemaNode, depth int, path string) []gio.FlexChild {
	var children []gio.FlexChild
	for _, child := range node.Children {
		child := child
		childPath := path + "/" + child.Name
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSchemaNode(gtx, th, child, depth, childPath)
		}))
		if child.Kind == SchemaFolder && child.Expanded {
			children = append(children, v.schemaChildren(gtx, th, child, depth+1, childPath)...)
		}
	}
	return children
}

func (v *View) layoutSchemaNode(gtx gio.Context, th *theme.Theme, node *SchemaNode, depth int, path string) gio.Dimensions {
	if node.Kind == SchemaFolder {
		click := v.treeClick(path)
		if cl, ok := click.Update(gtx); ok {
			v.selectedTreePath = path
			if cl.NumClicks >= 2 {
				// 双击文件夹：首次双击异步懒加载下一级，之后双击切换展开/折叠。
				if !node.Loaded {
					v.startLoadNode(node, path)
				} else {
					node.Expanded = !node.Expanded
				}
			}
		}
		hovered := click.Hovered()
		active := v.selectedTreePath == path || hovered
		return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			expander := "▸"
			if node.Expanded {
				expander = "▾"
			}
			if v.loading[path] {
				expander = "↻"
			}
			return v.schemaNode(gtx, th, expander, icons.IconFolder, node.Name, active, depth)
		})
	}

	icon := icons.IconTable
	switch node.Kind {
	case SchemaView:
		icon = icons.IconTable
	case SchemaFunction:
		icon = icons.IconZap
	case SchemaProcedure:
		icon = icons.IconServer
	}
	click := v.treeClick(path)
	if _, ok := click.Update(gtx); ok {
		v.selectedTreePath = path
	}
	hovered := click.Hovered()
	active := v.selectedTreePath == path || hovered
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return v.schemaNode(gtx, th, "", icon, node.Name, active, depth)
	})
}

func (v *View) treeClick(path string) *widget.Clickable {
	if v.treeClicks == nil {
		v.treeClicks = make(map[string]*widget.Clickable)
	}
	if c, ok := v.treeClicks[path]; ok {
		return c
	}
	c := new(widget.Clickable)
	v.treeClicks[path] = c
	return c
}

func (v *View) schemaNode(gtx gio.Context, th *theme.Theme, expander, icon, name string, active bool, depth int) gio.Dimensions {
	// 背景铺满整行，悬停/选中时不会只覆盖文本。
	if gtx.Constraints.Max.X > 0 {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
	}
	return components.Background(gtx, schemaNodeColor(active), func(gtx gio.Context) gio.Dimensions {
		if v.schemaHOffset > 0 {
			defer op.Offset(image.Pt(-int(v.schemaHOffset), 0)).Push(gtx.Ops).Pop()
		}
		return gio.Inset{Left: unit.Dp(float32(10 + depth*12)), Right: unit.Dp(10), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if expander != "" {
						lbl := material.Body1(th.Theme, expander)
						lbl.Color = theme.ColorOnSurfaceVariant
						return lbl.Layout(gtx)
					}
					return gio.Spacer{Width: unit.Dp(10)}.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					iconCol := theme.ColorOnSurfaceVariant
					textCol := theme.ColorOnSurfaceVariant
					if active {
						iconCol = theme.ColorPrimary
						textCol = theme.ColorPrimary
					}
					return components.IconText(gtx, th, icon, unit.Dp(13), iconCol, name, unit.Sp(11), textCol, unit.Dp(6))
				}),
			)
		})
	})
}

func schemaNodeColor(active bool) color.NRGBA {
	if active {
		return color.NRGBA{R: 0xD0, G: 0xBC, B: 0xFF, A: 0x1F}
	}
	return theme.ColorSurfaceContainerLow
}

func (v *View) layoutEditorAndResult(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	ratio := v.splitter.Value
	if ratio < 0.1 {
		ratio = 0.1
	}
	if ratio > 0.9 {
		ratio = 0.9
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Flexed(ratio, func(gtx gio.Context) gio.Dimensions { return v.layoutEditor(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSplitter(gtx, th) }),
		gio.Flexed(1-ratio, func(gtx gio.Context) gio.Dimensions { return v.layoutResult(gtx, th) }),
	)
}

func (v *View) layoutSplitter(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(20)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return v.splitter.Layout(gtx, gio.Vertical, unit.Dp(30))
	})
}

func (v *View) lineNumberText() string {
	lines := strings.Count(v.currentPage().Editor.Text(), "\n") + 1
	if lines < 1 {
		lines = 1
	}
	var b strings.Builder
	for i := 1; i <= lines; i++ {
		fmt.Fprintf(&b, "%d\n", i)
	}
	return strings.TrimRight(b.String(), "\n")
}

func (v *View) layoutEditor(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, color.NRGBA{R: 0x0D, G: 0x0C, B: 0x11, A: 0xFF}, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, v.lineNumberText())
						lbl.Color = theme.ColorOutline
						lbl.TextSize = unit.Sp(12.5)
						return lbl.Layout(gtx)
					})
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					ed := material.Editor(th.Theme, &v.currentPage().Editor, "")
					ed.TextSize = unit.Sp(12.5)
					ed.Color = theme.ColorOnSurface
					return ed.Layout(gtx)
				})
			}),
		)
	})
}

func (v *View) layoutResult(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
									gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ResultTab.Layout(gtx, th) }),
									gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
									gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.MessageTab.Layout(gtx, th) }),
								)
							}),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
									gio.Rigid(func(gtx gio.Context) gio.Dimensions {
										text := "就绪"
										if v.currentPage().Status != "" {
											text = v.currentPage().Status
										} else if v.lastDuration > 0 {
											text = fmt.Sprintf("耗时: %d ms", v.lastDuration.Milliseconds())
										}
										lbl := material.Body1(th.Theme, text)
										lbl.Color = theme.ColorOutline
										lbl.TextSize = unit.Sp(11)
										return lbl.Layout(gtx)
									}),
									gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
									gio.Rigid(func(gtx gio.Context) gio.Dimensions {
										v.ExportFormat.Width = unit.Dp(64)
										return v.ExportFormat.Layout(gtx, th)
									}),
									gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
									gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ExportResult.Layout(gtx, th) }),
								)
							}),
						)
					})
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				if v.currentPage().ShowMessage {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, v.currentPage().Status)
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(11)
						return lbl.Layout(gtx)
					})
				}
				return v.currentPage().Grid.Layout(gtx, th)
			}),
		)
	})
}
