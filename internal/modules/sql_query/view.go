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
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/microsoft/go-mssqldb"
	_ "github.com/sijms/go-ora/v2"
	"github.com/xuri/excelize/v2"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"image"
	"image/color"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/textformat"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// editorTextSize 是 SQL 编辑器、行号栏与补全浮层共用的字号；
// editorLinePitch 是共用的行距（行号对齐、悬停行带、补全锚定均依赖它），
// 两者必须同时作用于编辑器与行号栏，任何调整需保持成对。
const (
	editorTextSize  = unit.Sp(12.5)
	editorLinePitch = unit.Sp(19)
	// 编辑器列上边缘的内边距：行号栏与编辑器文字基线共享同一行 Flex，
	// 但编辑器列有 Top 内边距，导致行号栏原点比编辑器原点高 editorInsetTop。
	editorInsetTop = unit.Dp(8)
)

type schemaRow struct {
	node  *SchemaNode
	depth int
	path  string
}

type activeScope struct {
	Connection string
	Database   string
	Schema     string
	Table      string
	ObjType    string
}

type QueryPage struct {
	ID            string
	Title         string
	Connection    string
	Editor        widget.Editor
	Result        ResultSet
	Status        string
	Duration      time.Duration
	Database      string
	ShowMessage   bool
	Grid          *components.DataGrid
	EditorVScroll widget.Scrollbar
	EditorHScroll widget.Scrollbar
	Completion    completionState
}

type View struct {
	Instance    *components.SelectBox
	Schema      *components.SelectBox
	QueryTab    *components.Chip
	NewTab      *components.Chip
	Execute     *components.IconButton
	CancelQuery *components.IconButton
	Format      *components.IconButton

	hlText   string
	hlTokens []hlToken
	hlCatKey string
	hlTables map[string]struct{}

	// 可见行几何缓存：由着色层每帧从 Editor.Regions 提取，
	// 行号栏与当前行高亮带共用（一帧滞后，视觉无感）。
	visLines []visLine

	// 行号栏诊断：仅当关键几何量变化时打印一次，避免刷屏。
	gutterSig     string
	gutterDrawSig string

	// ---- 当前行高亮 ----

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
	TabOverflow  *components.IconButton

	tab                 *QueryTab
	schemaRoot          *SchemaNode
	schemaRefresh       *components.IconButton
	schemaCollapse      *components.IconButton
	schemaSearch        components.TextField
	schemaSearchLast    string
	schemaSearchLoading bool
	treeClicks          map[string]*widget.Clickable
	lastProfileName     string
	instanceReal        []string // 与 Instance.Options 平行的真实资产名（菜单项带引擎类型后缀）
	refreshing          bool
	queryRunning        bool
	exportRunning       bool
	queryCancel         context.CancelFunc
	selectedTreePath    string
	loading             map[string]bool
	loadResults         chan func()
	exportResults       chan exportCompletion
	completionCatalogs  map[string]*completionCatalog
	aliasRequests       chan aliasParseRequest
	aliasResults        chan aliasParseResult

	schemaDBMu            sync.Mutex
	schemaDBs             map[string]*sql.DB
	schemaRows            []schemaRow
	schemaList            widget.List
	schemaHList           widget.List
	schemaHScroll         widget.Scrollbar
	schemaHOffset         float32
	schemaMaxWidth        int
	schemaWidth           float32
	schemaCollapsed       bool
	schemaSplitterDrag    gesture.Drag
	schemaSplitterHover   bool
	schemaSplitterActive  bool
	schemaSplitterStartX  float32
	schemaSplitterStartW  float32
	splitterDrag          gesture.Drag
	splitterValue         float32
	splitterStartValue    float32
	splitterStartY        float32
	splitterTotalH        float32
	splitterActive        bool
	splitterHover         bool
	splitterTag           int
	dismissTag            int
	completionDismissTag  int
	tabOverflowDismissTag int
	tabOverflowOpen       bool
	tabOverflowClicks     []widget.Clickable
	activeScope           activeScope
	status                string
	statusSetAt           time.Time
	lastDuration          time.Duration
	Grid                  *components.DataGrid
	invalidate            func()
}

type exportCompletion struct {
	page *QueryPage
	path string
	err  error
}

// NewView 创建带原型示例数据的模块视图。
func NewView() *View {
	v := &View{
		Instance: components.NewSelectBox(nil, icons.IconDatabase),
		Schema:   components.NewSelectBox(nil, ""),
		QueryTab: components.NewChip("Query_ERP.sql", icons.IconNavQuery),
		NewTab:   components.NewChip("", icons.IconPlus),

		closeCancel: components.NewButton("取消", "", components.ButtonTonal),
		closeOK:     components.NewButton("确认关闭", icons.IconX, components.ButtonFilled),
		Execute:     components.NewIconButton(icons.IconPlay, "执行 (F5)"),
		CancelQuery: components.NewIconButton(icons.IconStop, "停止"),
		Format:      components.NewIconButton(icons.IconSparkles, "美化 SQL"),

		ResultTab:    components.NewChip("结果集 1 (1,024 行)", ""),
		MessageTab:   components.NewChip("执行消息", ""),
		ExportResult: components.NewButton("导出", icons.IconExport, components.ButtonTonal),
		ExportFormat: components.NewSelectBox([]string{"CSV", "XLS", "XLSX"}, ""),
		TabOverflow:  components.NewIconButton(icons.IconChevronDown, "显示所有查询标签"),
	}
	v.Instance.Highlight = true
	v.QueryTab.Selected = true
	v.ResultTab.Selected = true

	v.pageChips = make(map[string]*components.Chip)

	v.newPage("Query1.sql", "")
	v.NewTab.OnClick = v.addPage
	v.TabOverflow.OnClick = func() { v.tabOverflowOpen = !v.tabOverflowOpen }
	v.schemaSearch = components.TextField{Placeholder: "筛选对象...", PrefixIcon: icons.IconSearch, Width: unit.Dp(166)}
	v.schemaRefresh = components.NewIconButton(icons.IconRefresh, "刷新对象树")
	v.schemaCollapse = components.NewIconButton(icons.IconCollapse, "收起对象资源管理器")
	v.schemaRefresh.Ghost = true
	v.schemaCollapse.Ghost = true
	v.schemaRefresh.OnClick = v.startRefresh
	v.schemaCollapse.OnClick = v.toggleSchemaPanel
	// Environment selectors share one compact toolbar. Opening one closes its
	// sibling (and the export selector) so menus never overlap or remain stale.
	v.Instance.OnOpen = func() {
		v.Schema.Close()
		v.ExportFormat.Close()
	}
	v.Schema.OnOpen = func() {
		v.Instance.Close()
		v.ExportFormat.Close()
	}
	v.Execute.OnClick = v.runQuery
	v.CancelQuery.OnClick = v.cancelQuery
	v.Format.OnClick = v.formatSQL
	v.Execute.Ghost = true
	v.CancelQuery.Ghost = true
	v.Format.Ghost = true
	// Give the SQL editor the larger initial area; the result pane remains
	// available below and can still be resized with the divider.
	v.splitterValue = 0.70
	v.schemaWidth = 245
	v.activeScope.Connection = v.currentProfileName()
	v.Schema.OnChange = func(i int) {
		if len(v.Schema.Options) > i {
			page := v.currentPage()
			page.Database = v.Schema.Options[i]
			v.activeScope.Connection = page.Connection
			v.activeScope.Database = page.Database
			page.Completion.visible = false
			page.Completion.count = 0
			if p := v.profileForPage(page); p != nil {
				v.startCompletionColumnLoad(p, page.Database, v.completionCatalog(p, page.Database))
			}
		}
	}
	v.Instance.OnChange = func(i int) {
		if i < len(v.instanceReal) {
			page := v.currentPage()
			page.Connection = v.instanceReal[i]
			page.Database = ""
			v.activeScope.Connection = page.Connection
			v.activeScope.Database = ""
			v.loadSchema()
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
	v.exportResults = make(chan exportCompletion, 4)
	v.completionCatalogs = make(map[string]*completionCatalog)
	v.aliasRequests = make(chan aliasParseRequest, 1)
	v.aliasResults = make(chan aliasParseResult, 4)
	v.schemaList.Axis = gio.Vertical
	v.schemaHList.Axis = gio.Horizontal
	go v.runAliasParser()

	return v
}

func (v *View) setStatus(msg string) {
	v.status = msg
	v.statusSetAt = time.Now()
}

// SetInvalidate injects the window-level redraw callback. Gio does not
// automatically emit a FrameEvent when a background goroutine finishes, so
// async database metadata must explicitly invalidate the window.
func (v *View) SetInvalidate(fn func()) {
	v.invalidate = fn
}

func (v *View) enqueueLoadResult(fn func()) {
	v.loadResults <- fn
	if v.invalidate != nil {
		v.invalidate()
	}
}

func (v *View) clearStatus() {
	v.status = ""
	v.statusSetAt = time.Time{}
}

func (v *View) selectedProfile() *config.ConnectionProfile {
	return v.profileByName(v.currentProfileName())
}

func (v *View) profileForPage(page *QueryPage) *config.ConnectionProfile {
	if page != nil && page.Connection != "" {
		if profile := v.profileByName(page.Connection); profile != nil {
			return profile
		}
	}
	return v.selectedProfile()
}

func (v *View) profileByName(name string) *config.ConnectionProfile {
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
		q.Set("app name", config.InternalMSSQLAppName)
		u.RawQuery = q.Encode()
		return "sqlserver", u.String(), nil
	case config.ProfileOracle:
		u := &url.URL{Scheme: "oracle"}
		if p.User != "" {
			u.User = url.UserPassword(p.User, p.Password)
		}
		u.Host = host
		if service := p.OracleService(); service != "" {
			u.Path = strings.Trim(service, "/")
		}
		q := url.Values{}
		q.Set("PROGRAM", config.InternalOracleProgramName)
		if sid := p.OracleSID(); sid != "" {
			q.Set("SID", sid)
		}
		u.RawQuery = q.Encode()
		return "oracle", u.String(), nil
	default:
		return "", "", fmt.Errorf("不支持的数据库类型 %q", p.Type)
	}
}

func (v *View) startRefresh() {
	if v.refreshing {
		return
	}
	// Refresh resets the browser to the connection list. Connections remain
	// closed until the user explicitly opens one by double-clicking it.
	v.schemaRoot = v.newConnectionSchemaRoot()
	v.closeSchemaDBs()
	for path := range v.loading {
		delete(v.loading, path)
	}
	v.syncDatabaseOptions()
}

func (v *View) processButtons(gtx gio.Context) {
	if v.closeCancel.Clicked().Clicked(gtx) {
		v.confirmClose = false
	}
	if v.closeOK.Clicked().Clicked(gtx) {
		v.confirmClosePage()
	}
}

func (v *View) collapseSchema() {
	var walk func(*SchemaNode)
	walk = func(node *SchemaNode) {
		if node == nil {
			return
		}
		if node != v.schemaRoot {
			node.Expanded = false
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(v.schemaRoot)
}

func (v *View) toggleSchemaPanel() {
	v.schemaCollapsed = !v.schemaCollapsed
	if v.schemaCollapsed {
		v.schemaCollapse.Icon = icons.IconExpand
		v.schemaCollapse.Hint = "展开对象资源管理器"
	} else {
		v.schemaCollapse.Icon = icons.IconCollapse
		v.schemaCollapse.Hint = "收起对象资源管理器"
	}
}

func (v *View) applyDatabaseContext(sqlText string) string {
	dbName := v.currentPage().Database
	if dbName == "" {
		return sqlText
	}
	p := v.profileForPage(v.currentPage())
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
	page := v.currentPage()
	p := v.profileForPage(page)
	if p == nil {
		v.setStatus("请先在设置中维护数据库资产")
		return
	}
	sqlText := strings.TrimSpace(page.Editor.Text())
	if sqlText == "" {
		v.setStatus("请输入 SQL 语句")
		return
	}
	databaseName := page.Database
	queryProfile := *p
	if p.Type == config.ProfileMSSQL {
		// SQL Server 的 database 参数属于登录阶段目标库；部分账号
		// 只能登录默认库，目标查询库应在同一连接内用 USE 切换。
		if databaseName == "" {
			databaseName = p.Database
		}
		queryProfile.Database = ""
	}
	if p.Type == config.ProfileOracle && isOracleNonSchemaTarget(databaseName, p) {
		// 服务名/SID 不是可切换的 Schema：置空以跳过 ALTER SESSION，
		// 让查询运行在登录用户默认 Schema 下。
		databaseName = ""
	}
	driver, dsn, err := v.buildDSN(&queryProfile)
	if err != nil {
		v.setStatus("连接信息错误: " + err.Error())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.queryCancel = cancel
	v.queryRunning = true
	page.Status = "查询执行中..."
	start := time.Now()

	go func(page *QueryPage, profile *config.ConnectionProfile, databaseName string) {
		rs, err := v.executeQuery(ctx, driver, dsn, sqlText, profile, databaseName)
		duration := time.Since(start)
		v.enqueueLoadResult(func() {
			v.queryRunning = false
			page.Duration = duration
			if err != nil {
				v.setStatus("查询失败: " + err.Error())
				page.Status = v.status
				return
			}
			v.applyResult(page, rs)
			v.setStatus(fmt.Sprintf("查询成功: %d 行，%d 列，耗时 %d ms", len(rs.Rows), len(rs.Columns), duration.Milliseconds()))
			page.Status = v.status
		})
	}(page, &queryProfile, databaseName)
}

func (v *View) cancelQuery() {
	if v.queryCancel != nil {
		v.queryCancel()
	}
}

func (v *View) executeQuery(ctx context.Context, driver, dsn, sqlText string, p *config.ConnectionProfile, databaseName string) (ResultSet, error) {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return ResultSet{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		return ResultSet{}, err
	}
	defer conn.Close()

	// SQL Server 登录时不能保证目标数据库对当前账号可直接打开。
	// 先连接用户默认库，再在同一连接上切换到查询页选择的数据库，
	// 避免登录阶段因目标库权限/默认库配置导致查询根本没有结果。
	if p.Type == config.ProfileMSSQL && databaseName != "" {
		if _, err := conn.ExecContext(ctx, mssqlUseDatabaseSQL(databaseName)); err != nil {
			return ResultSet{}, err
		}
	}

	// Oracle 切换当前 Schema，避免影响查询结果。
	if p.Type == config.ProfileOracle && databaseName != "" {
		schema := strings.ReplaceAll(databaseName, "\"", "\"\"")
		if _, err := conn.ExecContext(ctx, "ALTER SESSION SET CURRENT_SCHEMA = \""+schema+"\""); err != nil {
			return ResultSet{}, err
		}
	}

	rows, err := conn.QueryContext(ctx, sqlText)
	if err != nil {
		return ResultSet{}, err
	}
	defer rows.Close()
	return readSQLResult(rows)
}

func mssqlUseDatabaseSQL(databaseName string) string {
	return "USE [" + strings.ReplaceAll(databaseName, "]", "]]") + "];"
}

// isOracleNonSchemaTarget 报告给定“库名”实为服务名/SID 而非可切换的
// Schema。设置中心会把 Oracle 服务名写入 Database 字段，历史页签可能
// 仍带着该值；此时不应发出 ALTER SESSION。
func isOracleNonSchemaTarget(dbName string, p *config.ConnectionProfile) bool {
	target := strings.ToUpper(strings.TrimSpace(dbName))
	if target == "" {
		return true
	}
	if p == nil {
		return false
	}
	if svc := strings.ToUpper(strings.TrimSpace(p.OracleService())); svc != "" && svc == target {
		return true
	}
	if sid := strings.ToUpper(strings.TrimSpace(p.OracleSID())); sid != "" && sid == target {
		return true
	}
	if d := strings.ToUpper(strings.TrimSpace(p.Database)); d != "" && d == target {
		return true
	}
	return false
}

func (v *View) applyResult(page *QueryPage, rs ResultSet) {
	rs = normalizeResultSet(rs)
	cols := make([]components.Column, 0, len(rs.Columns)+1)
	cols = append(cols, components.Column{Title: "#", Width: unit.Dp(40)})
	for _, c := range rs.Columns {
		cols = append(cols, components.Column{Title: c.Name, Flex: 1})
	}
	rows := make([]components.Row, 0, len(rs.Rows))
	for i, line := range rs.Rows {
		cells := append([]string{strconv.Itoa(i + 1)}, line...)
		rows = append(rows, components.Row{Cells: cells})
	}
	page.Result = rs
	page.Grid.Columns = cols
	page.Grid.Rows = rows
	page.ShowMessage = false
	v.ResultTab.Label = fmt.Sprintf("结果集 1 (%d 行)", len(rs.Rows))
	v.MessageTab.Selected = false
	v.ResultTab.Selected = true
}

// formatSQL 美化当前页签 SQL：关键字大写、主子句换行、WHERE/SELECT 列表缩进。
// 光标按原 rune 偏移尽量回位。
func (v *View) formatSQL() {
	page := v.currentPage()
	sqlText := page.Editor.Text()
	if strings.TrimSpace(sqlText) == "" {
		v.setStatus("请输入 SQL 语句")
		return
	}
	caretStart, _ := page.Editor.Selection()
	formatted := textformat.FormatSQL(sqlText)
	page.Editor.SetText(formatted)
	if n := len([]rune(formatted)); caretStart >= 0 && caretStart <= n {
		page.Editor.SetCaret(caretStart, caretStart)
	} else {
		page.Editor.SetCaret(n, n)
	}
	v.setStatus("SQL 已美化")
}

func (v *View) loadSchema() {
	v.closeSchemaDBs()
	v.schemaRoot = v.newConnectionSchemaRoot()
	v.syncDatabaseOptions()
}

func (v *View) newConnectionSchemaRoot() *SchemaNode {
	root := NewSchemaTree()
	for _, profile := range config.ProfilesByTypes(config.ProfileMSSQL, config.ProfileOracle) {
		root.Children = append(root.Children, v.connectionNode(&profile))
	}
	root.Count = len(root.Children)
	return root
}

func (v *View) closeSchemaDBs() {
	v.schemaDBMu.Lock()
	defer v.schemaDBMu.Unlock()
	for name, db := range v.schemaDBs {
		if db != nil {
			_ = db.Close()
		}
		delete(v.schemaDBs, name)
	}
}

func (v *View) schemaDBFor(profile *config.ConnectionProfile) (*sql.DB, error) {
	if profile == nil {
		return nil, fmt.Errorf("missing connection profile")
	}
	name := profile.Name
	v.schemaDBMu.Lock()
	defer v.schemaDBMu.Unlock()
	if v.schemaDBs == nil {
		v.schemaDBs = make(map[string]*sql.DB)
	}
	if db := v.schemaDBs[name]; db != nil {
		diagnostics.Schemaf("db.cache_hit connection=%q type=%s", name, profile.Type)
		return db, nil
	}
	started := time.Now()
	driver, dsn, err := v.buildDSN(profile)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	// Metadata queries are short and read-only. Keep a small warm pool so
	// expanding sibling nodes does not perform a new login handshake.
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(15 * time.Minute)
	v.schemaDBs[name] = db
	diagnostics.Schemaf("db.pool_created connection=%q type=%s elapsed_ms=%d", name, profile.Type, time.Since(started).Milliseconds())
	return db, nil
}

func (v *View) connectionNode(p *config.ConnectionProfile) *SchemaNode {
	name := v.currentProfileName()
	if p != nil && p.Name != "" {
		name = p.Name
	}
	return &SchemaNode{
		ID: fmt.Sprintf("connection:%s", name), Name: name, Kind: SchemaFolder,
		Loaded: false, Expanded: false, Online: false, NodeType: "connection", Payload: name,
		Connection: name, Desc: "未打开",
	}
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
			Database: name,
		})
	}
	root.Count = len(root.Children)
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
			Schema: name,
		})
	}
	root.Count = len(root.Children)
	return rows.Err()
}

func (v *View) startLoadNode(node *SchemaNode, path string) {
	if node == nil || node.Loaded || v.loading[path] {
		return
	}
	p := v.profileByName(node.Connection)
	if p == nil {
		p = v.selectedProfile()
	}
	if p == nil {
		return
	}
	started := time.Now()
	diagnostics.Schemaf("expand.begin path=%q type=%s node=%q connection=%q loaded=%t expanded=%t", path, node.NodeType, node.Name, p.Name, node.Loaded, node.Expanded)
	v.loading[path] = true
	node.Expanded = true
	profile := *p

	go func() {
		workerStarted := time.Now()
		children, ok := v.loadNodeChildrenData(node, &profile)
		diagnostics.Schemaf("expand.worker.done path=%q type=%s ok=%t children=%d elapsed_ms=%d", path, node.NodeType, ok, len(children), time.Since(workerStarted).Milliseconds())
		v.enqueueLoadResult(func() {
			if ok {
				assignSchemaConnection(children, node.Connection)
				node.Children = children
				node.Loaded = true
				node.Count = len(children)
				node.Online = true
				node.Desc = "在线"
				node.Expanded = true
				v.registerCompletionEntities(&profile, node, children)
				// A connection expansion is the source of the database/schema
				// options shown in the SQL toolbar. Refresh them in the same UI
				// frame as the tree data so the selector becomes usable immediately.
				v.syncDatabaseOptions()
			} else {
				node.Children = nil
				node.Online = false
				node.Desc = "打开失败"
				node.Expanded = false
			}
			delete(v.loading, path)
			diagnostics.Schemaf("expand.ui.done path=%q type=%s ok=%t children=%d total_ms=%d", path, node.NodeType, ok, len(node.Children), time.Since(started).Milliseconds())
		})
	}()
}

type schemaSearchUpdate struct {
	node     *SchemaNode
	children []*SchemaNode
}

// maybeStartGlobalSchemaSearch eagerly indexes unloaded branches in the
// background when the user starts filtering. The UI remains responsive and
// the existing tree renderer still decides which matching branches to show.
func (v *View) maybeStartGlobalSchemaSearch() {
	query := strings.TrimSpace(v.schemaSearch.Editor.Text())
	if query == "" {
		v.schemaSearchLast = ""
		v.schemaSearchLoading = false
		return
	}
	if query == v.schemaSearchLast {
		return
	}
	v.schemaSearchLast = query
	v.schemaSearchLoading = true
	root := v.schemaRoot
	profile := v.selectedProfile()
	if root == nil || profile == nil {
		v.schemaSearchLoading = false
		return
	}
	profileCopy := *profile
	go func(query string, root *SchemaNode, profile *config.ConnectionProfile) {
		updates := make([]schemaSearchUpdate, 0, 64)
		var walk func(*SchemaNode)
		walk = func(node *SchemaNode) {
			if node == nil {
				return
			}
			if node.NodeType != "connection" && !node.Loaded &&
				(node.NodeType == "database" || node.NodeType == "schema" ||
					node.NodeType == "tables" || node.NodeType == "views" ||
					node.NodeType == "functions" || node.NodeType == "procedures") {
				children, ok := v.loadNodeChildrenData(node, profile)
				if !ok {
					return
				}
				updates = append(updates, schemaSearchUpdate{node: node, children: children})
				for _, child := range children {
					walk(child)
				}
				return
			}
			for _, child := range node.Children {
				walk(child)
			}
		}
		walk(root)
		v.enqueueLoadResult(func() {
			if v.schemaRoot == root && v.schemaSearchLast == query {
				for _, update := range updates {
					if update.node == nil {
						continue
					}
					update.node.Children = update.children
					update.node.Loaded = true
					update.node.Expanded = true
					update.node.Count = len(update.children)
					v.registerCompletionEntities(profile, update.node, update.children)
				}
			}
			if v.schemaSearchLast == query {
				v.schemaSearchLoading = false
			}
		})
	}(query, root, &profileCopy)
}

func completionCatalogKey(profile *config.ConnectionProfile, database string) string {
	if profile == nil {
		return database
	}
	return profile.Name + "\x00" + normalizeIdentifier(database)
}

func (v *View) completionCatalog(profile *config.ConnectionProfile, database string) *completionCatalog {
	key := completionCatalogKey(profile, database)
	catalog := v.completionCatalogs[key]
	if catalog == nil {
		catalog = newCompletionCatalog()
		v.completionCatalogs[key] = catalog
	}
	return catalog
}

func (v *View) currentCompletionCatalog(page *QueryPage) *completionCatalog {
	if page == nil {
		return newCompletionCatalog()
	}
	return v.completionCatalog(v.profileForPage(page), page.Database)
}

func (v *View) registerCompletionEntities(profile *config.ConnectionProfile, node *SchemaNode, children []*SchemaNode) {
	if node == nil || (node.NodeType != "tables" && node.NodeType != "views") {
		return
	}
	names := make([]string, 0, len(children))
	for _, child := range children {
		if child != nil && child.Name != "" {
			names = append(names, child.Name)
		}
	}
	catalog := v.completionCatalog(profile, node.Payload)
	catalog.addEntities(names)
	v.startCompletionColumnLoad(profile, node.Payload, catalog)
}

func (v *View) startCompletionColumnLoad(profile *config.ConnectionProfile, database string, catalog *completionCatalog) {
	if profile == nil || catalog == nil || catalog.loading || catalog.loaded || time.Now().Before(catalog.retryAt) {
		return
	}
	catalog.loading = true
	profileCopy := *profile
	go func() {
		columns, err := v.loadCompletionColumns(&profileCopy, database)
		v.enqueueLoadResult(func() {
			catalog.loading = false
			if err != nil {
				// A temporary connection or metadata permission failure must not
				// permanently disable object completion for this database.
				catalog.retryAt = time.Now().Add(3 * time.Second)
				return
			}
			catalog.loaded = true
			names := make([]string, 0, len(columns))
			for name := range columns {
				names = append(names, name)
			}
			sort.Strings(names)
			catalog.addEntities(names)
			catalog.addColumns(columns)
		})
	}()
}

func (v *View) loadCompletionColumns(profile *config.ConnectionProfile, database string) (map[string][]string, error) {
	started := time.Now()
	if profile == nil {
		diagnostics.Schemaf("completion_metadata.skip reason=missing_profile")
		return nil, fmt.Errorf("missing connection profile")
	}
	connectionProfile := *profile
	if connectionProfile.Type == config.ProfileMSSQL {
		// Keep the login on the user's default database; the metadata query below
		// qualifies the selected catalog explicitly.
		connectionProfile.Database = ""
	}
	db, err := v.schemaDBFor(&connectionProfile)
	if err != nil {
		diagnostics.Schemaf("completion_metadata.pool_error connection=%q database=%q error=%q elapsed_ms=%d", profile.Name, database, err.Error(), time.Since(started).Milliseconds())
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	columns := make(map[string][]string)
	var rows *sql.Rows
	switch profile.Type {
	case config.ProfileMSSQL:
		conn, err := db.Conn(ctx)
		if err != nil {
			return nil, err
		}
		defer conn.Close()
		if database != "" {
			if _, err := conn.ExecContext(ctx, mssqlUseDatabaseSQL(database)); err != nil {
				return nil, err
			}
		}
		rows, err = conn.QueryContext(ctx, `SELECT s.name + '.' + o.name, c.name
FROM sys.objects o
INNER JOIN sys.schemas s ON s.schema_id = o.schema_id
INNER JOIN sys.columns c ON c.object_id = o.object_id
WHERE o.type IN ('U', 'V')
ORDER BY s.name, o.name, c.column_id`)
	case config.ProfileOracle:
		rows, err = db.QueryContext(ctx, `SELECT TABLE_NAME, COLUMN_NAME FROM ALL_TAB_COLUMNS WHERE OWNER = :1 ORDER BY TABLE_NAME, COLUMN_ID`, database)
	default:
		return nil, fmt.Errorf("unsupported database type")
	}
	if err != nil {
		diagnostics.Schemaf("completion_metadata.query_error connection=%q database=%q error=%q elapsed_ms=%d", profile.Name, database, err.Error(), time.Since(started).Milliseconds())
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			return nil, err
		}
		columns[table] = append(columns[table], column)
	}
	err = rows.Err()
	diagnostics.Schemaf("completion_metadata.done connection=%q database=%q tables=%d elapsed_ms=%d error=%v", profile.Name, database, len(columns), time.Since(started).Milliseconds(), err)
	return columns, err
}

func (v *View) loadNodeChildrenData(node *SchemaNode, p *config.ConnectionProfile) ([]*SchemaNode, bool) {
	started := time.Now()
	if node == nil || p == nil {
		diagnostics.Schemaf("metadata.skip reason=missing_node_or_profile")
		return nil, false
	}
	if node.NodeType != "connection" && node.NodeType != "database" && node.NodeType != "schema" &&
		node.NodeType != "tables" && node.NodeType != "views" &&
		node.NodeType != "functions" && node.NodeType != "procedures" {
		return nil, false
	}

	// Reuse a warm metadata pool for the whole connection branch. Opening a
	// fresh sql.DB for every tree node repeats the database login handshake and
	// is the main reason expansion felt slower than DBX.
	db, err := v.schemaDBFor(p)
	if err != nil {
		diagnostics.Schemaf("metadata.pool_error connection=%q type=%s error=%q elapsed_ms=%d", p.Name, p.Type, err.Error(), time.Since(started).Milliseconds())
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var children []*SchemaNode
	switch p.Type {
	case config.ProfileMSSQL:
		switch node.NodeType {
		case "connection":
			loaded := *node
			loaded.Children = nil
			err = loadMSSQLDatabaseList(ctx, db, &loaded)
			children = loaded.Children
		case "database":
			children, err = loadMSSQLSchemas(ctx, db, node)
		case "schema":
			children = categoryNodes(node)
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
		case "connection":
			loaded := *node
			loaded.Children = nil
			err = loadOracleSchemaList(ctx, db, &loaded)
			children = loaded.Children
		case "schema":
			children = categoryNodes(node)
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
		diagnostics.Schemaf("metadata.query_error connection=%q node=%q type=%s error=%q elapsed_ms=%d", p.Name, node.Name, node.NodeType, err.Error(), time.Since(started).Milliseconds())
		return nil, false
	}
	diagnostics.Schemaf("metadata.query_done connection=%q node=%q type=%s children=%d elapsed_ms=%d", p.Name, node.Name, node.NodeType, len(children), time.Since(started).Milliseconds())
	return children, true
}

func assignSchemaConnection(children []*SchemaNode, connection string) {
	for _, child := range children {
		if child == nil {
			continue
		}
		child.Connection = connection
		assignSchemaConnection(child.Children, connection)
	}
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

func (v *View) runAliasParser() {
	for request := range v.aliasRequests {
		v.aliasResults <- aliasParseResult{
			page:    request.page,
			version: request.version,
			aliases: parseSQLAliases(request.text),
		}
	}
}

func (v *View) scheduleAliasParse(page *QueryPage, text string) {
	if page == nil {
		return
	}
	page.Completion.aliasVersion++
	request := aliasParseRequest{page: page, version: page.Completion.aliasVersion, text: text}
	// Keep only the newest editor snapshot. Alias extraction is advisory and a
	// stale intermediate document should never hold up the input frame.
	select {
	case <-v.aliasRequests:
	default:
	}
	select {
	case v.aliasRequests <- request:
	default:
	}
}

func (v *View) drainAliasResults() {
	for {
		select {
		case result := <-v.aliasResults:
			if result.page != nil && result.page.Completion.aliasVersion == result.version {
				result.page.Completion.aliases = result.aliases
				result.page.Completion.aliasApplied = result.version
			}
		default:
			return
		}
	}
}

func (v *View) completionWorkPending() bool {
	for _, page := range v.pages {
		if page != nil && page.Completion.aliasApplied != page.Completion.aliasVersion {
			return true
		}
	}
	for _, catalog := range v.completionCatalogs {
		if catalog != nil && catalog.loading {
			return true
		}
	}
	return false
}

func loadMSSQLTables(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	query := fmt.Sprintf(`SELECT s.name + '.' + t.name FROM %s.sys.tables t INNER JOIN %s.sys.schemas s ON s.schema_id = t.schema_id`, quoted, quoted)
	if node.Schema != "" {
		query += ` WHERE s.name = @p1`
	}
	query += ` ORDER BY t.name`
	var rows *sql.Rows
	var err error
	if node.Schema != "" {
		rows, err = db.QueryContext(ctx, query, node.Schema)
	} else {
		rows, err = db.QueryContext(ctx, query)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaTable, Payload: node.Payload, NodeType: "table", Database: node.DatabaseOrPayload(), Schema: node.Schema})
	}
	return children, rows.Err()
}

func categoryNodes(node *SchemaNode) []*SchemaNode {
	database, schema := node.Database, node.Schema
	if database == "" && node.NodeType == "database" {
		database = node.Payload
	}
	if schema == "" && node.NodeType == "schema" {
		schema = node.Payload
	}
	payload := database
	if payload == "" {
		payload = schema
	}
	return []*SchemaNode{
		{Name: "表", Kind: SchemaFolder, Loaded: false, NodeType: "tables", Payload: payload, Database: database, Schema: schema},
		{Name: "视图", Kind: SchemaFolder, Loaded: false, NodeType: "views", Payload: payload, Database: database, Schema: schema},
		{Name: "函数", Kind: SchemaFolder, Loaded: false, NodeType: "functions", Payload: payload, Database: database, Schema: schema},
		{Name: "存储过程", Kind: SchemaFolder, Loaded: false, NodeType: "procedures", Payload: payload, Database: database, Schema: schema},
	}
}

func loadMSSQLSchemas(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	database := node.Payload
	quoted := "[" + strings.ReplaceAll(database, "]", "]]") + "]"
	query := fmt.Sprintf(`SELECT name FROM %s.sys.schemas WHERE name NOT IN ('guest','INFORMATION_SCHEMA','sys') ORDER BY name`, quoted)
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 16)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaFolder, Loaded: false, NodeType: "schema",
			Payload: database, Database: database, Schema: name,
		})
	}
	return children, rows.Err()
}

func loadMSSQLViews(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	query := fmt.Sprintf(`SELECT s.name + '.' + v.name FROM %s.sys.views v INNER JOIN %s.sys.schemas s ON s.schema_id = v.schema_id`, quoted, quoted)
	if node.Schema != "" {
		query += ` WHERE s.name = @p1`
	}
	query += ` ORDER BY v.name`
	var rows *sql.Rows
	var err error
	if node.Schema != "" {
		rows, err = db.QueryContext(ctx, query, node.Schema)
	} else {
		rows, err = db.QueryContext(ctx, query)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaView, Payload: node.Payload, NodeType: "view", Database: node.DatabaseOrPayload(), Schema: node.Schema})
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
		children = append(children, &SchemaNode{Name: name, Kind: SchemaTable, Payload: node.Payload, NodeType: "table", Database: node.DatabaseOrPayload(), Schema: node.Schema})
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
		children = append(children, &SchemaNode{Name: name, Kind: SchemaView, Payload: node.Payload, NodeType: "view", Database: node.DatabaseOrPayload(), Schema: node.Schema})
	}
	return children, rows.Err()
}

func loadMSSQLFunctions(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	query := fmt.Sprintf(`SELECT s.name + '.' + o.name FROM %s.sys.objects o INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id WHERE o.type IN ('FN','IF','TF','FS','FT')`, quoted, quoted)
	if node.Schema != "" {
		query += ` AND s.name = @p1`
	}
	query += ` ORDER BY o.name`
	var rows *sql.Rows
	var err error
	if node.Schema != "" {
		rows, err = db.QueryContext(ctx, query, node.Schema)
	} else {
		rows, err = db.QueryContext(ctx, query)
	}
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
	query := fmt.Sprintf(`SELECT s.name + '.' + o.name FROM %s.sys.objects o INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id WHERE o.type IN ('P','PC')`, quoted, quoted)
	if node.Schema != "" {
		query += ` AND s.name = @p1`
	}
	query += ` ORDER BY o.name`
	var rows *sql.Rows
	var err error
	if node.Schema != "" {
		rows, err = db.QueryContext(ctx, query, node.Schema)
	} else {
		rows, err = db.QueryContext(ctx, query)
	}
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
		ID:         fmt.Sprintf("page_%d", time.Now().UnixNano()),
		Title:      title,
		Connection: v.currentProfileName(),
		Database:   v.Schema.Current(),
		Grid:       components.NewDataGrid(nil, nil),
	}
	page.Grid.OnCellCopy = func(string) {
		v.setStatus("已复制字段结果")
		page.Status = v.status
	}
	page.Editor = widget.Editor{SingleLine: false, HorizontalScroll: true}
	page.Editor.SelectionLineHeight = true
	page.Editor.CaretLineHeight = true
	page.Editor.SetText(sqlText)
	// 新页签插入队首并立即激活：标签再多也始终在第一位可见。
	v.pages = append([]*QueryPage{page}, v.pages...)
	v.activePage = 0

	chip := components.NewChip(page.Title, icons.IconNavQuery)
	chip.Closeable = true
	chip.Selected = true
	chip.OnClick = func() { v.switchPage(page.ID) }
	chip.OnClose = func() { v.askClosePage(page.ID) }
	v.pageChips[page.ID] = chip

	return page
}

// nextQueryTitle 生成不与现有页签冲突的 QueryN.sql 标题。
func nextQueryTitle(pages []*QueryPage) string {
	maxN := 0
	for _, p := range pages {
		var n int
		if _, err := fmt.Sscanf(p.Title, "Query%d.sql", &n); err == nil && n > maxN {
			maxN = n
		}
	}
	return fmt.Sprintf("Query%d.sql", maxN+1)
}

func (v *View) addPage() {
	title := nextQueryTitle(v.pages)
	sqlText := ""
	if v.activeScope.Table != "" {
		title = v.activeScope.Table
		name := v.activeScope.Table
		if v.activeScope.Schema != "" && !strings.Contains(name, ".") {
			name = v.activeScope.Schema + "." + name
		}
		sqlText = "SELECT TOP 100 * FROM " + v.quoteObjectName(name)
	}
	page := v.newPage(title, sqlText)
	scopeApplied := false
	if v.activeScope.Connection != "" {
		page.Connection = v.activeScope.Connection
	}
	if v.activeScope.Database != "" {
		page.Database = v.activeScope.Database
		scopeApplied = true
	}
	v.syncDatabaseOptions()
	v.syncPageSelection()
	v.syncEnvironmentSelection()
	diagnostics.Schemaf("add_page title=%q conn=%q db=%q scope_applied=%t scope=%+v schema_options=%v selected=%d current=%q",
		page.Title, page.Connection, page.Database, scopeApplied, v.activeScope,
		v.Schema.Options, v.Schema.Selected, v.Schema.Current())
	// 作用域一次性消费：避免残留选中影响后续无选择的「新建」。
	if scopeApplied {
		v.activeScope = activeScope{}
		v.selectedTreePath = ""
	}
}

func (v *View) switchPage(id string) {
	for i, p := range v.pages {
		if p.ID == id {
			v.activePage = i
			v.syncPageSelection()
			v.syncDatabaseOptions()
			v.syncEnvironmentSelection()
			return
		}
	}
}

// OpenBlankQuery 供工作台调用：切到查询模块并新建空白页签。
func (v *View) OpenBlankQuery() {
	v.activeScope = activeScope{}
	v.addPage()
	if v.invalidate != nil {
		v.invalidate()
	}
}

// StatusText 底部状态栏实时状态：执行态 + 绑定数据源 + 页签数。
func (v *View) StatusText() string {
	state := "就绪"
	if v.queryRunning {
		state = "执行中…"
	}
	conn := v.currentProfileName()
	ds := "未绑定数据源"
	if conn != "" {
		ds = conn
		if page := v.currentPage(); page != nil && page.Database != "" {
			ds += " · " + page.Database
		}
	}
	return fmt.Sprintf("%s | 数据源: %s | 页签 %d", state, ds, len(v.pages))
}

// OpenWithProfile 供工作台调用：新建页签并绑定指定资产（按真实资产名）。
func (v *View) OpenWithProfile(profileName string) {
	v.syncProfiles()
	found := false
	for _, real := range v.instanceReal {
		if real == profileName {
			found = true
			break
		}
	}
	if !found {
		return
	}
	v.activeScope = activeScope{Connection: profileName}
	v.addPage()
	if v.invalidate != nil {
		v.invalidate()
	}
}

func (v *View) syncEnvironmentSelection() {
	page := v.currentPage()
	if page == nil {
		return
	}
	if page.Connection != "" {
		for i, real := range v.instanceReal {
			if real == page.Connection {
				v.Instance.Selected = i
				break
			}
		}
	}
	if page.Database != "" {
		for i, option := range v.Schema.Options {
			if option == page.Database {
				v.Schema.Selected = i
				break
			}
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
	if v.exportRunning {
		return
	}
	page := v.currentPage()
	if len(page.Grid.Rows) == 0 {
		v.setStatus("没有可导出的结果")
		page.Status = v.status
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
	exportPage := snapshotExportPage(page)
	targetPage := page
	v.exportRunning = true
	v.setStatus("正在导出...")
	page.Status = v.status
	go func(page, target *QueryPage, format, path string) {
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
		v.exportResults <- exportCompletion{page: target, path: path, err: err}
	}(exportPage, targetPage, format, path)
}

func (v *View) drainExportResults() {
	for {
		select {
		case result := <-v.exportResults:
			v.exportRunning = false
			if result.err != nil {
				v.setStatus("导出失败: " + result.err.Error())
			} else {
				v.setStatus("已导出: " + result.path)
			}
			if result.page != nil {
				result.page.Status = v.status
			}
		default:
			return
		}
	}
}

func snapshotExportPage(page *QueryPage) *QueryPage {
	snapshot := &QueryPage{Grid: components.NewDataGrid(nil, nil)}
	if page == nil || page.Grid == nil {
		return snapshot
	}
	snapshot.Grid.Columns = append([]components.Column(nil), page.Grid.Columns...)
	snapshot.Grid.Rows = make([]components.Row, len(page.Grid.Rows))
	for i, row := range page.Grid.Rows {
		snapshot.Grid.Rows[i] = components.Row{
			Cells:     append([]string(nil), row.Cells...),
			BadgeKind: append([]components.BadgeKind(nil), row.BadgeKind...),
			Selected:  row.Selected,
		}
	}
	return snapshot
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
	page := v.currentPage()
	connectionName := v.currentProfileName()
	if page != nil && page.Connection != "" {
		connectionName = page.Connection
	}
	opts := make([]string, 0, 8)
	seen := make(map[string]struct{}, 8)
	if v.schemaRoot != nil {
		for _, connection := range v.schemaRoot.Children {
			if connection == nil || connection.NodeType != "connection" {
				continue
			}
			if connectionName != "" && connection.Name != connectionName && connection.Connection != connectionName {
				continue
			}
			for _, child := range connection.Children {
				if child != nil && (child.NodeType == "database" || child.NodeType == "schema") {
					if child.Name == "" {
						continue
					}
					if _, ok := seen[child.Name]; ok {
						continue
					}
					seen[child.Name] = struct{}{}
					opts = append(opts, child.Name)
				}
			}
		}
	}
	// Keep a page's saved target visible while its connection branch is still
	// loading. Once metadata arrives, the real list replaces this placeholder.
	if page != nil && page.Database != "" && !containsString(opts, page.Database) {
		opts = append(opts, page.Database)
	}
	if len(opts) == 0 && page != nil {
		// 仅 MSSQL 可用 profile.Database 兜底——Oracle 的该字段存的是
		// 服务名而非 Schema，注入会让 ALTER SESSION / 对象过滤全部失效。
		if profile := v.profileForPage(page); profile != nil && profile.Database != "" &&
			profile.Type == config.ProfileMSSQL {
			opts = append(opts, profile.Database)
			page.Database = profile.Database
		}
	}
	// Oracle：把登录用户的同名 Schema 排到首位，作为默认查询目标。
	if page != nil {
		if profile := v.profileForPage(page); profile != nil &&
			profile.Type == config.ProfileOracle && strings.TrimSpace(profile.User) != "" {
			want := strings.ToUpper(strings.TrimSpace(profile.User))
			for i, opt := range opts {
				if strings.ToUpper(opt) == want && i > 0 {
					opts[0], opts[i] = opts[i], opts[0]
					break
				}
			}
		}
	}
	v.Schema.Options = opts
	if page == nil {
		return
	}
	if len(opts) > 0 {
		if page.Database == "" {
			page.Database = opts[0]
		}
	} else {
		page.Database = ""
	}
	if v.Schema.Selected >= len(v.Schema.Options) {
		v.Schema.Selected = 0
	}
	v.syncEnvironmentSelection()
	// 注意：这里绝不能把 page.Database 回写进 activeScope——
	// activeScope 现在承载「用户单击库节点后的待新建作用域」，
	// 本函数每帧执行，回写会立刻冲掉用户刚选中的库
	// （症状：选中后点「新建」绑定的是工具栏旧值）。
	if p := v.profileForPage(page); p != nil && page.Database != "" {
		catalog := v.completionCatalog(p, page.Database)
		v.startCompletionColumnLoad(p, page.Database, catalog)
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
	profiles := config.ProfilesByTypes(config.ProfileMSSQL, config.ProfileOracle)
	reals := make([]string, len(profiles))
	displays := make([]string, len(profiles))
	for i, p := range profiles {
		reals[i] = p.Name
		displays[i] = profileDisplayLabel(p)
	}
	if strings.Join(reals, "|") != strings.Join(v.instanceReal, "|") {
		cur := v.currentProfileName()
		v.instanceReal = reals
		v.Instance.Options = displays
		// 尽量保持原选择。
		idx := 0
		for i, r := range reals {
			if r == cur {
				idx = i
				break
			}
		}
		v.Instance.Selected = idx
	} else {
		// 名称未变但类型后缀可能变化（资产编辑），刷新显示串。
		v.Instance.Options = displays
	}
	if v.Instance.Selected >= len(v.Instance.Options) {
		v.Instance.Selected = 0
	}
	// 切换资产后自动刷新对象浏览器，无需手动点刷新。
	current := v.currentProfileName()
	if current != v.lastProfileName {
		v.lastProfileName = current
		v.activeScope.Connection = current
		v.loadSchema()
	}
}

// profileDisplayLabel 数据源菜单显示串：真实名 + 引擎类型，
// 让 Oracle / MSSQL 资产在菜单中一目了然。
func profileDisplayLabel(p config.ConnectionProfile) string {
	switch p.Type {
	case config.ProfileOracle:
		return p.Name + " · Oracle"
	default:
		return p.Name + " · MSSQL"
	}
}

// currentProfileName 返回工具栏当前选中的真实资产名。
func (v *View) currentProfileName() string {
	if v.Instance.Selected >= 0 && v.Instance.Selected < len(v.instanceReal) {
		return v.instanceReal[v.Instance.Selected]
	}
	return ""
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// A SelectBox is rendered in a local overlay, so it cannot observe a
	// pointer press outside its own bounds. The page-level pass-through target
	// closes the export menu whenever another control receives a press.
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &v.dismissTag)
	if v.ExportFormat.Open() || v.Instance.Open() || v.Schema.Open() {
		for {
			e, ok := gtx.Event(pointer.Filter{Target: &v.dismissTag, Kinds: pointer.Press})
			if !ok {
				break
			}
			if _, ok := e.(pointer.Event); ok {
				v.ExportFormat.Close()
				v.Instance.Close()
				v.Schema.Close()
			}
		}
	}
	v.processButtons(gtx)
	v.processEditorShortcuts(gtx, v.currentPage())
	// 「显示所有页签」浮层打开时，在根布局注册全区域按下监听：
	// 点击浮层以外的任何位置（编辑器/对象树/结果集…）都会收起。
	// PassOp 保证该按下的原始语义（如切换其他页签）不受影响。
	if v.tabOverflowOpen {
		defer pointer.PassOp{}.Push(gtx.Ops).Pop()
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &v.tabOverflowDismissTag)
		for {
			e, ok := gtx.Event(pointer.Filter{Target: &v.tabOverflowDismissTag, Kinds: pointer.Press})
			if !ok {
				break
			}
			if _, ok := e.(pointer.Event); ok {
				v.tabOverflowOpen = false
			}
		}
	}
	v.drainLoadResults()
	v.drainExportResults()
	v.drainAliasResults()
	v.syncProfiles()
	// Keep the environment indicator bound to the active tab even when the
	// object browser finishes loading metadata asynchronously.
	v.syncDatabaseOptions()
	if v.confirmClose {
		return gio.Stack{Alignment: gio.Center}.Layout(gtx,
			gio.Stacked(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorScrimOverlay, func(gtx gio.Context) gio.Dimensions {
					return gio.Dimensions{Size: gtx.Constraints.Max}
				})
			}),
			gio.Stacked(func(gtx gio.Context) gio.Dimensions { return v.layoutCloseConfirm(gtx, th) }),
		)
	}
	// 有异步加载任务时持续刷新，以便加载完成后立即显示结果并隐藏 loading。
	if v.queryRunning || v.exportRunning || len(v.loading) > 0 || v.schemaSearchLoading || v.completionWorkPending() {
		gtx.Execute(op.InvalidateCmd{At: time.Now().Add(100 * time.Millisecond)})
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutBody(gtx, th) }),
	)
}

func (v *View) processEditorShortcuts(gtx gio.Context, page *QueryPage) {
	if page == nil {
		return
	}
	for {
		e, ok := gtx.Event(key.Filter{Focus: &page.Editor, Name: key.NameF5})
		if !ok {
			break
		}
		ke, ok := e.(key.Event)
		if ok && ke.State == key.Press {
			v.runQuery()
		}
	}
	// Shift 切换输入法可能残留半提交的 IME 组合状态，表现为
	// 「文字卡在界面上且无法删除」。Shift 释放时若文本含非 ASCII
	//（说明确有中文输入场景），以当前文本重建编辑器内部缓冲并把
	// 光标归位到文末，彻底清掉残留。
	for {
		e, ok := gtx.Event(key.Filter{Focus: &page.Editor, Name: key.NameShift})
		if !ok {
			break
		}
		if ke, isKey := e.(key.Event); isKey && ke.State == key.Release &&
			hasNonASCII(page.Editor.Text()) {
			txt := page.Editor.Text()
			page.Editor.SetText(txt)
			n := len([]rune(txt))
			page.Editor.SetCaret(n, n)
		}
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func hasNonASCII(s string) bool {
	for _, r := range s {
		if r >= 0x80 {
			return true
		}
	}
	return false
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
	return gio.Stack{}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.NewTab.Layout(gtx, th) }),
					gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutTabList(gtx, th) }),
					gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.TabOverflow.Layout(gtx, th) }),
				)
			})
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions { return v.layoutTabOverflow(gtx, th) }),
	)
}

func (v *View) layoutTabList(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	max := gtx.Constraints.Max.X
	macro := op.Record(gtx.Ops)
	dims := v.layoutPageTabs(gtx, th)
	call := macro.Stop()
	if max <= 0 {
		return dims
	}
	defer clip.Rect{Max: image.Pt(max, dims.Size.Y)}.Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return gio.Dimensions{Size: image.Pt(max, dims.Size.Y), Baseline: dims.Baseline}
}

func (v *View) layoutTabOverflow(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if !v.tabOverflowOpen || len(v.pages) == 0 {
		return gio.Dimensions{}
	}
	if len(v.tabOverflowClicks) < len(v.pages) {
		v.tabOverflowClicks = append(v.tabOverflowClicks, make([]widget.Clickable, len(v.pages)-len(v.tabOverflowClicks))...)
	}
	width := gtx.Dp(230)
	if width > gtx.Constraints.Max.X {
		width = gtx.Constraints.Max.X
	}
	popup := gtx
	popup.Constraints.Min.X = width
	popup.Constraints.Max.X = width
	macro := op.Record(gtx.Ops)
	components.Card(popup, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		children := make([]gio.FlexChild, 0, len(v.pages))
		for i, page := range v.pages {
			idx := i
			page := page
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				if v.tabOverflowClicks[idx].Clicked(gtx) {
					v.switchPage(page.ID)
					v.tabOverflowOpen = false
				}
				return v.tabOverflowClicks[idx].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					bg := theme.ColorSurfaceContainerHigh
					if idx == v.activePage {
						bg = theme.ColorSecondaryContainer
					}
					return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
						return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return components.IconText(gtx, th, icons.IconNavQuery, unit.Dp(13), theme.ColorOnSurfaceVariant, page.Title, unit.Sp(11), theme.ColorOnSurface, unit.Dp(6))
						})
					})
				})
			}))
		}
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
	})
	call := macro.Stop()
	// The toolbar is followed by the SQL action row in the parent Flex. Defer
	// the popup so it is composited above that row, matching the SelectBox
	// overlay behavior and keeping the menu fully visible.
	var deferred op.CallOp
	func() {
		m := op.Record(gtx.Ops)
		trans := op.Offset(image.Pt(gtx.Constraints.Max.X-width, gtx.Dp(30))).Push(gtx.Ops)
		call.Add(gtx.Ops)
		trans.Pop()
		deferred = m.Stop()
	}()
	op.Defer(gtx.Ops, deferred)
	return gio.Dimensions{}
}

func (v *View) layoutBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	children := []gio.FlexChild{
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSchemaTree(gtx, th) }),
	}
	if !v.schemaCollapsed {
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSchemaSplitterSpacer(gtx)
		}))
	}
	children = append(children, gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
			gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSQLToolbar(gtx, th) }),
			gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutEditorAndResult(gtx, th) }),
		)
	}))
	return gio.Stack{}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, children...)
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			if v.schemaCollapsed {
				return gio.Dimensions{Size: gtx.Constraints.Max}
			}
			return v.layoutSchemaSplitterOverlay(gtx)
		}),
	)
}

func (v *View) layoutSchemaSplitterSpacer(gtx gio.Context) gio.Dimensions {
	width := gtx.Dp(8)
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width
	return gio.Dimensions{Size: image.Pt(width, gtx.Constraints.Max.Y)}
}

func (v *View) layoutSchemaSplitterOverlay(gtx gio.Context) gio.Dimensions {
	width := gtx.Constraints.Max.X
	height := gtx.Constraints.Max.Y
	metric := gtx.Metric
	boundary := gtx.Dp(unit.Dp(v.schemaWidth)) + gtx.Dp(4)
	hitHalf := gtx.Dp(4)
	if hitHalf < 1 {
		hitHalf = 1
	}
	if boundary < hitHalf {
		boundary = hitHalf
	}
	if boundary+hitHalf > width {
		boundary = width - hitHalf
	}

	// The event target lives in the body coordinate system, which does not
	// move when schemaWidth changes. This prevents the local pointer position
	// from jumping as the splitter is dragged.
	defer clip.Rect{Min: image.Pt(boundary-hitHalf, 0), Max: image.Pt(boundary+hitHalf, height)}.Push(gtx.Ops).Pop()
	v.schemaSplitterDrag.Add(gtx.Ops)
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &v.schemaSplitterDrag, Kinds: pointer.Enter | pointer.Move | pointer.Leave})
		if !ok {
			break
		}
		if pe, ok := e.(pointer.Event); ok {
			v.schemaSplitterHover = pe.Kind != pointer.Leave
		}
	}
	for {
		e, ok := v.schemaSplitterDrag.Update(metric, gtx.Source, gesture.Horizontal)
		if !ok {
			break
		}
		switch e.Kind {
		case pointer.Press:
			v.schemaSplitterActive = true
			v.schemaSplitterStartX = e.Position.X
			v.schemaSplitterStartW = v.schemaWidth
		case pointer.Drag:
			if v.schemaSplitterActive {
				v.schemaWidth = v.schemaSplitterStartW + (e.Position.X-v.schemaSplitterStartX)/metric.PxPerDp
				if v.schemaWidth < 160 {
					v.schemaWidth = 160
				}
				if v.schemaWidth > 480 {
					v.schemaWidth = 480
				}
			}
		case pointer.Release, pointer.Cancel:
			v.schemaSplitterActive = false
		}
	}

	if v.schemaSplitterActive {
		pointer.CursorColResize.Add(gtx.Ops)
	} else if v.schemaSplitterHover {
		defer clip.Rect{Min: image.Pt(boundary-hitHalf, 0), Max: image.Pt(boundary+hitHalf, height)}.Push(gtx.Ops).Pop()
		pointer.CursorColResize.Add(gtx.Ops)
	}
	line := theme.ColorOutlineVariant
	if v.schemaSplitterActive {
		line = theme.ColorPrimary
	}
	lineHeight := gtx.Dp(28)
	if lineHeight > height {
		lineHeight = height
	}
	if lineHeight > 0 {
		x := boundary - gtx.Dp(1)
		y := (height - lineHeight) / 2
		defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
		defer clip.Rect{Max: image.Pt(gtx.Dp(2), lineHeight)}.Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, line)
	}
	return gio.Dimensions{Size: image.Pt(width, height)}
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
		if v.schemaCollapsed {
			width := gtx.Dp(26)
			height := gtx.Constraints.Max.Y
			gtx.Constraints.Min.X = width
			gtx.Constraints.Max.X = width
			gtx.Constraints.Min.Y = 0
			gtx.Constraints.Max.Y = height
			// Keep the panel's full height while the only visible control stays
			// at the top and retains its normal compact hit target.
			v.schemaCollapse.Layout(gtx, th)
			return gio.Dimensions{Size: image.Pt(width, height)}
		}
		width := v.schemaWidth
		if width < 160 {
			width = 160
		}
		if width > 480 {
			width = 480
		}
		gtx.Constraints.Min.X = gtx.Dp(unit.Dp(width))
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		searchWidth := width - 20
		if searchWidth < 120 {
			searchWidth = 120
		}
		v.schemaSearch.Width = unit.Dp(searchWidth)
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
							gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, "连接")
								lbl.Color = theme.ColorOnSurface
								lbl.TextSize = unit.Sp(12)
								return lbl.Layout(gtx)
							}),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
									gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.schemaRefresh.Layout(gtx, th) }),
									gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.schemaCollapse.Layout(gtx, th) }),
								)
							}),
						)
					})
				})
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(8), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return v.schemaSearch.Layout(gtx, th)
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				v.maybeStartGlobalSchemaSearch()
				v.schemaRows = v.flattenSchema(v.schemaRoot)
				if len(v.schemaRows) == 0 {
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.schemaNode(gtx, th, "", icons.IconFolder, "暂无连接或对象", false, 0, 0, "", false)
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
	return filterSchemaRows(root, v.schemaSearch.Editor.Text())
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
				// Connections are closed by default. The first double-click opens
				// that specific profile and loads its database list; later double-
				// clicks simply toggle the already loaded branch.
				if !node.Loaded {
					v.startLoadNode(node, path)
				} else {
					node.Expanded = !node.Expanded
				}
			} else if cl.NumClicks == 1 {
				switch node.NodeType {
				case "database", "schema":
					// 单击库/Schema 仅选中：高亮并记录作用域，
					// 由用户手动点击「新建」生成绑定该库的标签页；
					// 不改当前页签绑定，也不自动建页。
					v.selectDatabaseNode(node, path)
				default:
					v.setActiveScope(node)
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
			icon := icons.IconFolder
			switch node.NodeType {
			case "connection":
				icon = icons.IconServer
			case "database":
				icon = icons.IconDatabase
			case "tables", "views":
				icon = icons.IconTable
			case "functions":
				icon = icons.IconZap
			case "procedures":
				icon = icons.IconServer
			}
			return v.schemaNode(gtx, th, expander, icon, node.Name, active, depth, node.Count, node.Desc, node.Online)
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
	if cl, ok := click.Update(gtx); ok {
		v.selectedTreePath = path
		v.setActiveScope(node)
		if cl.NumClicks >= 2 && (node.Kind == SchemaTable || node.Kind == SchemaView) {
			v.openSchemaTable(node)
		}
	}
	hovered := click.Hovered()
	active := v.selectedTreePath == path || hovered
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return v.schemaNode(gtx, th, "", icon, node.Name, active, depth, node.Count, node.Desc, node.Online)
	})
}

// openSchemaDatabase 已由手动模式取代：单击库节点仅选中
// （selectDatabaseNode），点击「新建」时按选中作用域建页（见 addPage）。

// selectDatabaseNode 单击库/Schema 节点：高亮并记录待新建作用域。
// 刻意不修改任何页签的 Connection/Database，也不切换工具栏选择。
func (v *View) selectDatabaseNode(node *SchemaNode, path string) {
	if node == nil {
		return
	}
	conn := node.Connection
	if conn == "" {
		conn = v.currentProfileName()
	}
	db := firstNonEmptyString(node.Database, node.Payload, node.Name)
	v.selectedTreePath = path
	v.activeScope.Connection = conn
	v.activeScope.Database = db
	if node.NodeType == "schema" {
		v.activeScope.Schema = node.Name
	} else {
		v.activeScope.Schema = ""
	}
	v.activeScope.Table = ""
	v.activeScope.ObjType = ""
	diagnostics.Schemaf("db_node_selected path=%q conn=%q db=%q schema=%q", path, v.activeScope.Connection, v.activeScope.Database, v.activeScope.Schema)
	v.setStatus("已选择数据库 " + db + "（不影响当前页签），点击「新建」为其创建查询页")
}

func firstNonEmptyString(values ...string) string {
	for _, s := range values {
		if s != "" {
			return s
		}
	}
	return ""
}

// openSchemaTable links the object browser to the active SQL page. Keeping the
// action on the existing page preserves editor focus and makes the generated
// statement immediately editable before or after execution.
func (v *View) openSchemaTable(node *SchemaNode) {
	if node == nil || (node.Kind != SchemaTable && node.Kind != SchemaView) {
		return
	}
	v.setActiveScope(node)
	title := node.Name
	if title == "" {
		title = "查询"
	}
	page := v.newPage(title, "")
	page.Connection = node.Connection
	if page.Connection == "" {
		page.Connection = v.currentProfileName()
	}
	page.Database = node.Database
	if page.Database == "" {
		page.Database = node.Payload
	}
	name := v.quoteObjectNameForProfile(node.Name, v.profileByName(page.Connection))
	if node.Schema != "" && !strings.Contains(node.Name, ".") {
		name = v.quoteObjectNameForProfile(node.Schema+"."+node.Name, v.profileByName(page.Connection))
	}
	v.syncDatabaseOptions()
	v.syncEnvironmentSelection()
	page.Editor.SetText(v.defaultTableSQLForPage(page, name))
	v.syncPageSelection()
	v.setStatus("已为 " + node.Name + " 新建查询页")
	v.runQuery()
}

func (v *View) defaultTableSQL(name string) string {
	if p := v.selectedProfile(); p != nil && p.Type == config.ProfileOracle {
		return "SELECT * FROM " + name
	}
	return "SELECT TOP 100 * FROM " + name
}

func (v *View) defaultTableSQLForPage(page *QueryPage, name string) string {
	if p := v.profileForPage(page); p != nil && p.Type == config.ProfileOracle {
		return "SELECT * FROM " + name
	}
	return "SELECT TOP 100 * FROM " + name
}

func (v *View) setActiveScope(node *SchemaNode) {
	if node == nil {
		return
	}
	v.activeScope.Connection = v.currentProfileName()
	if node.Connection != "" {
		v.activeScope.Connection = node.Connection
	}
	v.activeScope.Database = node.Database
	v.activeScope.Schema = node.Schema
	v.activeScope.Table = ""
	v.activeScope.ObjType = ""
	switch node.NodeType {
	case "database":
		v.activeScope.Database = node.Name
	case "schema":
		v.activeScope.Database = node.Database
		v.activeScope.Schema = node.Name
	case "table", "view", "function", "procedure":
		v.activeScope.Table = node.Name
		v.activeScope.ObjType = node.NodeType
	}
	// 注意：这里刻意不改写当前页签的 Database——单击库节点会新建
	// 绑定该库的独立标签页（见 openSchemaDatabase），避免劫持既有页签。
}

func (v *View) quoteObjectName(name string) string {
	return v.quoteObjectNameForProfile(name, v.profileForPage(v.currentPage()))
}

func (v *View) quoteObjectNameForProfile(name string, p *config.ConnectionProfile) string {
	parts := strings.Split(name, ".")
	if len(parts) == 0 {
		return name
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if p != nil && p.Type == config.ProfileOracle {
			parts[i] = `"` + strings.ReplaceAll(parts[i], `"`, `""`) + `"`
		} else {
			parts[i] = "[" + strings.ReplaceAll(parts[i], "]", "]]") + "]"
		}
	}
	return strings.Join(parts, ".")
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

func (v *View) schemaNode(gtx gio.Context, th *theme.Theme, expander, icon, name string, active bool, depth, count int, desc string, online bool) gio.Dimensions {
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
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if name == "" || desc == "" || !strings.Contains(strings.ToLower(desc), "在线") {
						return gio.Dimensions{}
					}
					lbl := material.Body1(th.Theme, "●")
					if online {
						lbl.Color = theme.ColorSuccess
					} else {
						lbl.Color = theme.ColorOutline
					}
					lbl.TextSize = unit.Sp(8)
					return gio.Inset{Left: unit.Dp(4)}.Layout(gtx, lbl.Layout)
				}),
				gio.Flexed(1, gio.Spacer{Width: unit.Dp(2)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					label := desc
					if count > 0 {
						if label != "" {
							label += "  "
						}
						label += strconv.Itoa(count)
					}
					if label == "" {
						return gio.Dimensions{}
					}
					lbl := material.Body1(th.Theme, label)
					lbl.Color = theme.ColorOutline
					lbl.TextSize = unit.Sp(9.5)
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				}),
			)
		})
	})
}

func schemaNodeColor(active bool) color.NRGBA {
	if active {
		return theme.ColorPrimarySubtle
	}
	return theme.ColorSurfaceContainerLow
}

func (v *View) layoutEditorAndResult(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.splitterTotalH = float32(gtx.Constraints.Max.Y)
	if v.splitterTotalH <= 0 {
		v.splitterTotalH = 1
	}
	ratio := v.splitterValue
	minEditor := float32(gtx.Dp(120))
	maxEditor := float32(gtx.Dp(520))
	if maxEditor > v.splitterTotalH-float32(gtx.Dp(80)) {
		maxEditor = v.splitterTotalH - float32(gtx.Dp(80))
	}
	if maxEditor < minEditor {
		maxEditor = minEditor
	}
	editorHeight := v.splitterTotalH * ratio
	if editorHeight < minEditor {
		editorHeight = minEditor
	}
	if editorHeight > maxEditor {
		editorHeight = maxEditor
	}
	ratio = editorHeight / v.splitterTotalH
	v.splitterValue = ratio
	return gio.Stack{}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Flexed(ratio, func(gtx gio.Context) gio.Dimensions { return v.layoutEditor(gtx, th) }),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSplitter(gtx, th) }),
				gio.Flexed(1-ratio, func(gtx gio.Context) gio.Dimensions { return v.layoutResult(gtx, th) }),
			)
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions { return v.layoutSplitterOverlay(gtx, th) }),
	)
}

func (v *View) layoutSplitter(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(5)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Dimensions{Size: gtx.Constraints.Min}
	})
}

func (v *View) layoutSplitterOverlay(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	lineY := v.splitterValue * v.splitterTotalH
	// The overlay is only a hit target for the splitter itself. Keeping it
	// full-size would sit above the editor and steal its text cursor/clicks.
	half := gtx.Dp(15)
	minY := int(lineY) - half
	maxY := int(lineY) + half
	if minY < 0 {
		minY = 0
	}
	if maxY > gtx.Constraints.Max.Y {
		maxY = gtx.Constraints.Max.Y
	}
	if maxY <= minY {
		return gio.Dimensions{Size: gtx.Constraints.Max}
	}

	defer clip.Rect{Min: image.Pt(0, minY), Max: image.Pt(gtx.Constraints.Max.X, maxY)}.Push(gtx.Ops).Pop()
	pointer.CursorRowResize.Add(gtx.Ops)
	event.Op(gtx.Ops, &v.splitterTag)
	v.splitterDrag.Add(gtx.Ops)

	// 鼠标悬停跟踪。
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &v.splitterTag, Kinds: pointer.Move})
		if !ok {
			break
		}
		if pe, ok := e.(pointer.Event); ok {
			v.splitterHover = pe.Position.Y >= lineY-10 && pe.Position.Y <= lineY+10
		}
	}

	for {
		e, ok := v.splitterDrag.Update(gtx.Metric, gtx.Source, gesture.Vertical)
		if !ok {
			break
		}
		switch e.Kind {
		case pointer.Press:
			if e.Position.Y >= lineY-15 && e.Position.Y <= lineY+15 {
				v.splitterActive = true
				v.splitterStartValue = v.splitterValue
				v.splitterStartY = e.Position.Y
			}
		case pointer.Drag:
			if v.splitterActive {
				delta := e.Position.Y - v.splitterStartY
				v.splitterValue = v.splitterStartValue + delta/v.splitterTotalH
				minRatio := float32(gtx.Dp(120)) / v.splitterTotalH
				maxRatio := float32(gtx.Dp(520)) / v.splitterTotalH
				if maxRatio > 1-float32(gtx.Dp(80))/v.splitterTotalH {
					maxRatio = 1 - float32(gtx.Dp(80))/v.splitterTotalH
				}
				if v.splitterValue < minRatio {
					v.splitterValue = minRatio
				}
				if v.splitterValue > maxRatio {
					v.splitterValue = maxRatio
				}
			}
		case pointer.Release, pointer.Cancel:
			v.splitterActive = false
		}
	}

	return gio.Dimensions{Size: gtx.Constraints.Max}
}

// visLine 是一行可见文本的几何信息（由 Editor.Regions 提取）。
type visLine struct {
	baselineY int // 该行基线的 Y 坐标（视口坐标系）
	top       int // 行盒上沿
	bottom    int // 行盒下沿
}

// collectVisibleLines 在着色层遍历 regions 时顺带收集可见行几何：
// 相邻 region 基线相同视为同一行；基线变化即为新行开始。
func collectVisibleLines(lines []visLine, rg widget.Region) []visLine {
	bl := rg.Bounds.Max.Y - rg.Baseline
	if n := len(lines); n > 0 && lines[n-1].baselineY == bl {
		if rg.Bounds.Min.Y < lines[n-1].top {
			lines[n-1].top = rg.Bounds.Min.Y
		}
		if rg.Bounds.Max.Y > lines[n-1].bottom {
			lines[n-1].bottom = rg.Bounds.Max.Y
		}
		return lines
	}
	return append(lines, visLine{
		baselineY: bl,
		top:       rg.Bounds.Min.Y,
		bottom:    rg.Bounds.Max.Y,
	})
}

// caretLineNumber 依据光标像素位置与其所在文档行号，
// 线性换算任意视口基线对应的文档行号（无换行模式下 1:1）。
func caretLineNumber(text string, caretRune int, caretY float32, baselineY int, pitch int) int {
	doc := 1 + strings.Count(string([]rune(text)[:minInt(caretRune, len([]rune(text)))]), "\n")
	if pitch <= 0 {
		return doc
	}
	return doc + int(math.Round((float64(baselineY)-float64(caretY))/float64(pitch)))
}

// editorLineCell returns the shared row cell for a baseline. The same geometry
// is used by the vendored editor for line-height selections and caret painting.
func editorLineCell(baseline, ascent, descent, pitch int) (top, bottom int) {
	if ascent < 0 {
		ascent = 0
	}
	if descent < 0 {
		descent = 0
	}
	contentHeight := ascent + descent
	if pitch < contentHeight {
		pitch = contentHeight
	}
	leadingTop := (pitch - contentHeight) / 2
	top = baseline - ascent - leadingTop
	return top, top + pitch
}

// paintCaretLineBand 绘制光标所在行的整行背景带（当前行高亮）。
// 行带以字体真实 ascent/descent 为锚点，并与选区、光标、行号共用行单元。
func (v *View) paintCaretLineBand(gtx gio.Context, th *theme.Theme, page *QueryPage) {
	if page == nil {
		return
	}
	caretPos, ascent, descent := page.Editor.CaretInfo()
	pitch := gtx.Sp(editorLinePitch)
	if pitch <= 0 {
		pitch = 1
	}
	// 首帧尚未完成编辑器排版时，使用接近 Consolas 的度量作为临时值；
	// 下一帧 CaretInfo 会提供真实字体度量。
	if ascent <= 0 {
		ascent = pitch * 3 / 4
	}
	if descent <= 0 {
		descent = pitch - ascent
	}
	bandTop, bandBot := editorLineCell(caretPos.Y, ascent, descent, pitch)

	band := color.NRGBA{
		R: theme.ColorSurfaceContainerHighest.R,
		G: theme.ColorSurfaceContainerHighest.G,
		B: theme.ColorSurfaceContainerHighest.B,
		A: 0x4D,
	}
	macro := op.Record(gtx.Ops)
	paint.FillShape(gtx.Ops, band, clip.Rect{
		Min: image.Pt(0, bandTop),
		Max: image.Pt(gtx.Constraints.Max.X, bandBot),
	}.Op())
	macro.Stop().Add(gtx.Ops)
}

// layoutLineNumbers 渲染行号栏：
// 行号以编辑器首行字体基线为起点，按固定行距推进并扣除滚动偏移，
// 覆盖视口内所有行（含空行），与文本保持同一坐标系。
func (v *View) layoutLineNumbers(gtx gio.Context, th *theme.Theme, page *QueryPage) gio.Dimensions {
	content := ""
	if page != nil {
		content = page.Editor.Text()
	}
	total := strings.Count(content, "\n") + 1
	digits := len(strconv.Itoa(total))
	width := gtx.Dp(12) + digits*gtx.Dp(8)
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width

	bg := func(gtx gio.Context) gio.Dimensions {
		if page == nil {
			return gio.Dimensions{}
		}
		// Repaint the active row after the gutter surface so its vertical cell
		// stays identical to the editor column.
		v.paintCaretLineBand(gtx, th, page)
		// 行距与编辑器 LineHeight 一致（见 paintCaretLineBand 内注释）。
		pitch := gtx.Sp(editorLinePitch)
		if pitch <= 0 {
			pitch = 1
		}

		// 行号栏先于右侧编辑器列布局，不能依赖本帧尚未更新的 CaretCoords。
		// 直接使用编辑器的内容滚动偏移和稳定的首行字体基线，首帧也能显示行号 1。
		scrollY := page.Editor.ScrollOff().Y
		viewportH := gtx.Constraints.Max.Y

		// 诊断：仅当关键几何量变化时打一行，覆盖行数/光标/偏移全貌。
		v.logGutterSnapshot(gtx, content, total, width, pitch, scrollY, viewportH)

		return v.drawGutterRows(gtx, th, content, total, width, pitch, scrollY)
	}
	return components.Background(gtx, theme.ColorSurface, bg)
}

// logGutterSnapshot 打印行号栏测算所需的关键量，用于诊断「序号与行数对不上」。
// 仅在任一关键量变化时记录一次，避免每帧刷屏。
func (v *View) logGutterSnapshot(gtx gio.Context, content string, total, width, pitch, scrollY, viewportH int) {
	// 提取可视区文本基线（真实文字几何），供与行号槽位逐一对比。
	bl := make([]int, 0, len(v.visLines))
	for _, l := range v.visLines {
		bl = append(bl, l.baselineY)
	}
	sig := fmt.Sprintf("%d|%d|%d|%d|%d|%d", total, width, pitch, scrollY, viewportH, len(bl))
	if sig == v.gutterSig {
		return
	}
	v.gutterSig = sig
	diag := fmt.Sprintf("[gutter] total=%d width=%d pitch=%d scrollY=%d viewportH=%d visLines=%v",
		total, width, pitch, scrollY, viewportH, bl)
	diagnostics.Editorf("%s", diag)
}

// gutterUnset 表示该行尚未推导出基线（位于可视区外或空白行待内插）。
const gutterUnset = -1 << 30

// medianInt 返回 xs 的中位数（空切片返回 0）。
func medianInt(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	s := append([]int(nil), xs...)
	sort.Ints(s)
	return s[len(s)/2]
}

// lineNumberBaseline 返回行号在行号栏坐标系中的文字基线。
// labelBaseline 是单行标签从其顶部到基线的距离；Gio 的
// Dimensions.Baseline 则是从底部到基线的距离，调用方需先完成换算。
func lineNumberBaseline(insetTop, labelBaseline, line, pitch, scrollY int) int {
	return insetTop + labelBaseline + (line-1)*pitch - scrollY
}

// gutterBaselines 计算每个文档行在「编辑器列」坐标系里的视口基线 Y。
// 用「光标锚定的均匀网格」做骨架（caretY 为当前帧、无滞后，天然覆盖空行），
// 再用 visLines 与网格的偏差中位数做一次常量校正：把「光标所在行被上抬的
// 压缩量」吸收掉，使序号对齐到大多数文字的均匀网格上。
// 返回基线在编辑器列坐标系（画入行号栏时需再加 insetTop 换算到行号栏坐标系）。
func (v *View) gutterBaselines(content string, pitch, caretDoc, caretY int) []int {
	total := strings.Count(content, "\n") + 1
	grid := func(n int) int { return caretY + (n-caretDoc)*pitch }

	// 校正 = visLines 与网格的偏差中位数（吸收光标行压缩；空/少样本时退化为 0）。
	var corr []int
	for _, l := range v.visLines {
		d := caretDoc + int(math.Round(float64(l.baselineY-caretY)/float64(pitch)))
		if d < 1 || d > total {
			continue
		}
		corr = append(corr, l.baselineY-grid(d))
	}
	offset := medianInt(corr)

	bl := make([]int, total)
	for n := 1; n <= total; n++ {
		bl[n-1] = grid(n) + offset
	}
	return bl
}

// drawGutterRows 为视口内每个文档行绘制行号。
// 编辑器列的首行基线来自同字号标签的字体度量；每行按固定 pitch 推进，
// 再减去编辑器内容滚动偏移，从而与编辑器文字共享同一坐标系。
func (v *View) drawGutterRows(gtx gio.Context, th *theme.Theme, content string, total, width, pitch, scrollY int) gio.Dimensions {
	viewportH := gtx.Constraints.Max.Y

	for n := 1; n <= total; n++ {
		numStr := strconv.Itoa(n)
		lbl := material.Body1(th.Theme, numStr)
		lbl.Font = font.Font{Typeface: "Consolas"}
		lbl.TextSize = editorTextSize
		lbl.LineHeight = editorLinePitch
		lbl.LineHeightScale = 1
		lbl.Color = theme.ColorOnSurfaceVariant
		labelGtx := gtx
		labelGtx.Constraints.Min.X = 0
		labelGtx.Constraints.Max.X = width
		// 行号标签不能继承整块编辑器的高度约束，否则 Gio 会把标签
		// 拉伸到视口高度并把基线放到底部，字形随后被行号栏裁掉。
		labelGtx.Constraints.Min.Y = pitch
		labelGtx.Constraints.Max.Y = pitch
		// 度量一次取基线偏移。
		measure := op.Record(labelGtx.Ops)
		dims := lbl.Layout(labelGtx)
		measure.Stop()
		labelBaseline := dims.Size.Y - dims.Baseline
		// The gutter is laid out inside the same top inset as the editor, so
		// both columns now share one local row coordinate system.
		baseline := lineNumberBaseline(0, labelBaseline, n, pitch, scrollY)
		if baseline+dims.Baseline <= 0 || baseline-labelBaseline >= viewportH {
			continue
		}
		x := width - gtx.Dp(6) - dims.Size.X
		if x < 0 {
			x = 0
		}
		// 与覆盖层完全一致的绘制方式：用 op.Record 包住 offset+layout 再 Add，
		// 确保渲染到帧上（裸 Push/Pop 在 Background 宏内可能被吞掉导致不可见）。
		macro := op.Record(gtx.Ops)
		off := op.Offset(image.Pt(x, baseline-labelBaseline)).Push(gtx.Ops)
		lbl.Layout(labelGtx)
		off.Pop()
		macro.Stop().Add(gtx.Ops)
	}

	// 实绘诊断：确认行号确实被绘制、落在何处（仅几何变化时打一次）。
	drawnSig := fmt.Sprintf("%d|%d|%d|%d|%d|%d", total, width, viewportH, pitch, scrollY, len(v.visLines))
	if drawnSig != v.gutterDrawSig {
		v.gutterDrawSig = drawnSig
		cnt := 0
		var firstDesc string
		for n := 1; n <= total; n++ {
			baseline := gtx.Sp(editorLinePitch) + (n-1)*pitch - scrollY
			if baseline < 0 || baseline > viewportH {
				continue
			}
			cnt++
			if firstDesc == "" {
				firstDesc = fmt.Sprintf("n=%d baseline=%d x≈%d", n, baseline, width-gtx.Dp(6)-8)
			}
		}
		diagnostics.Editorf("[gutter-draw] drawn=%d first=%s size=(%d,%d) color=OnSurfaceVariant", cnt, firstDesc, width, viewportH)
	}
	return gio.Dimensions{Size: image.Pt(width, viewportH)}
}

func (v *View) processCompletionKeys(gtx gio.Context, page *QueryPage) {
	if page == nil {
		return
	}
	state := &page.Completion
	filters := []event.Filter{
		key.Filter{Focus: &page.Editor, Name: key.NameSpace, Required: key.ModShortcut},
	}
	if state.visible {
		filters = append(filters,
			key.Filter{Focus: &page.Editor, Name: key.NameUpArrow},
			key.Filter{Focus: &page.Editor, Name: key.NameDownArrow},
			key.Filter{Focus: &page.Editor, Name: key.NameTab},
			key.Filter{Focus: &page.Editor, Name: key.NameEnter},
			key.Filter{Focus: &page.Editor, Name: key.NameReturn},
			key.Filter{Focus: &page.Editor, Name: key.NameEscape},
		)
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
		case key.NameUpArrow:
			state.moveActive(-1)
		case key.NameDownArrow:
			state.moveActive(1)
		case key.NameTab, key.NameEnter, key.NameReturn:
			v.acceptCompletion(page, state.active)
		case key.NameEscape:
			state.visible = false
			state.count = 0
			state.suppressed = true
			state.lastText = page.Editor.Text()
			state.lastCaret, _ = page.Editor.Selection()
		case key.NameSpace:
			if ke.Modifiers.Contain(key.ModShortcut) {
				state.manual = true
				state.suppressed = false
				state.visible = true
			}
		}
	}
}

func (v *View) acceptCompletion(page *QueryPage, index int) {
	if page == nil || index < 0 || index >= page.Completion.count {
		return
	}
	state := &page.Completion
	item := state.items[index]
	caret, _ := page.Editor.Selection()
	start := state.context.StartRune
	if start < 0 || start > caret {
		start = caret
	}
	page.Editor.SetCaret(start, caret)
	page.Editor.Insert(item.Text)
	if item.Kind == completionFunction && strings.HasSuffix(item.Text, "()") {
		page.Editor.MoveCaret(-1, -1)
	}
	state.visible = false
	state.count = 0
	state.suppressed = true
	state.lastText = page.Editor.Text()
	state.lastCaret, _ = page.Editor.Selection()
	v.scheduleAliasParse(page, state.lastText)
	// 插入后立即请求重绘，让着色覆盖层同步显示新文本。
	if v.invalidate != nil {
		v.invalidate()
	}
}

func completionKindText(kind completionKind) string {
	switch kind {
	case completionKeyword:
		return "关键字"
	case completionFunction:
		return "函数"
	case completionTableKind:
		return "表"
	case completionColumnKind:
		return "字段"
	default:
		return ""
	}
}

func (v *View) refreshCompletion(page *QueryPage) {
	if page == nil {
		return
	}
	text := page.Editor.Text()
	caret, _ := page.Editor.Selection()
	textChanged := text != page.Completion.lastText
	if page.Completion.refresh(text, caret, v.currentCompletionCatalog(page)) && textChanged {
		v.scheduleAliasParse(page, text)
	}
}

func (v *View) layoutCompletionPopup(gtx gio.Context, th *theme.Theme, page *QueryPage) gio.Dimensions {
	if page == nil || !page.Completion.visible || page.Completion.count == 0 {
		return gio.Dimensions{}
	}
	state := &page.Completion
	visibleRows := state.count - state.first
	if visibleRows > completionPopupRows {
		visibleRows = completionPopupRows
	}
	if visibleRows <= 0 {
		return gio.Dimensions{}
	}
	for i := 0; i < visibleRows; i++ {
		index := state.first + i
		if state.clicks[index].Clicked(gtx) {
			v.acceptCompletion(page, index)
			return gio.Dimensions{}
		}
	}

	caret := page.Editor.CaretCoords()
	// Anchor the popup at the beginning of the identifier being completed,
	// matching SSMS where the candidate list starts beneath the typed token.
	x := int(caret.X) - completionPrefixWidth(gtx, state.context.Prefix)
	if x < 0 {
		x = 0
	}
	// CaretCoords is on the text baseline. Place the popup just below that
	// baseline so it never covers the current SQL line.
	y := int(caret.Y) + gtx.Dp(6)
	if y < 0 {
		y = 0
	}
	width := gtx.Dp(320)
	if maxWidth := gtx.Constraints.Max.X - x - gtx.Dp(4); maxWidth < width {
		width = maxWidth
	}
	if width < gtx.Dp(160) {
		x = gtx.Constraints.Max.X - gtx.Dp(160) - gtx.Dp(4)
		if x < 0 {
			x = 0
		}
		width = gtx.Dp(320)
		if available := gtx.Constraints.Max.X - x - gtx.Dp(4); available < width {
			width = available
		}
	}
	popupRowsHeight := gtx.Dp(unit.Dp(22 * visibleRows))
	if y+popupRowsHeight > gtx.Constraints.Max.Y {
		y = int(caret.Y) - popupRowsHeight - gtx.Dp(4)
		if y < 0 {
			y = 0
		}
	}
	if width <= 0 {
		return gio.Dimensions{}
	}

	popupGtx := gtx
	popupGtx.Constraints.Min = image.Pt(width, 0)
	height := gtx.Dp(unit.Dp(22*visibleRows + 4))
	if available := gtx.Constraints.Max.Y - y; available < height {
		height = available
	}
	popupGtx.Constraints.Max = image.Pt(width, height)
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	components.Card(popupGtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		var children [completionPopupRows]gio.FlexChild
		for i := 0; i < visibleRows; i++ {
			index := state.first + i
			children[i] = gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				bg := theme.ColorSurfaceContainerHigh
				if index == state.active {
					bg = theme.ColorSecondaryContainer
				}
				return state.clicks[index].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
						// 行高自适应文字天然高度，避免固定 24dp 裁剪字形导致文字偏上；
						// Alignment: Middle 令候选文字真正上下垂直居中。
						return gio.Inset{Top: unit.Dp(3), Bottom: unit.Dp(3), Left: unit.Dp(10), Right: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							item := state.items[index]
							// 基线对齐：左右不同字号的文字落在同一基线上，
							// 既消除左列偏上，也令候选词与右侧解释对齐。
							return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Baseline}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions {
									label := material.Body1(th.Theme, item.Text)
									label.Font = font.Font{Typeface: "Consolas"}
									label.TextSize = editorTextSize
									label.Color = theme.ColorOnSurface
									label.MaxLines = 1
									return label.Layout(gtx)
								}),
								// 占满 Flex 分配的剩余宽度，把右侧解释文本推到行最右
								//（Flex 以子项「返回尺寸」推进主轴，返回不足会贴在文本后）。
								gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
									return gio.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
								}),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions {
									detail := item.Detail
									if detail == "" {
										detail = completionKindText(item.Kind)
									}
									label := material.Body1(th.Theme, detail)
									label.Color = theme.ColorOutline
									label.TextSize = unit.Sp(10.5)
									label.MaxLines = 1
									return label.Layout(gtx)
								}),
							)
						})
					})
				})
			})
		}
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children[:visibleRows]...)
	})
	return gio.Dimensions{}
}

// vCenterLabel 把 widget 在 rowH 像素高度内按实测尺寸垂直居中绘制，
// 返回高度为 rowH（供 Flex 交叉轴对齐），保证文字真正上下居中且不裁剪。
func vCenterLabel(gtx gio.Context, rowH int, w gio.Widget) gio.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	offY := (rowH - dims.Size.Y) / 2
	if offY < 0 {
		offY = 0
	}
	if offY != 0 {
		defer op.Offset(image.Pt(0, offY)).Push(gtx.Ops).Pop()
	}
	call.Add(gtx.Ops)
	return gio.Dimensions{Size: image.Pt(dims.Size.X, rowH)}
}

func completionPrefixWidth(gtx gio.Context, prefix string) int {
	if prefix == "" {
		return 0
	}
	latin := gtx.Sp(unit.Sp(7.2))
	wide := gtx.Sp(unit.Sp(12.5))
	width := 0
	for _, r := range prefix {
		if r < 0x80 {
			width += latin
		} else {
			width += wide
		}
	}
	return width
}

func (v *View) layoutEditor(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	page := v.currentPage()
	v.processCompletionKeys(gtx, page)
	if !gtx.Focused(&page.Editor) {
		page.Completion.visible = false
		page.Completion.count = 0
	}
	return components.Card(gtx, theme.ColorEditorSurface, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				// Put the gutter and editor inside the same vertical insets. Their
				// local origins then refer to the same row cell.
				return gio.Inset{Top: editorInsetTop, Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.layoutLineNumbers(gtx, th, page)
						}),
						gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
							return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
								return gio.Stack{}.Layout(gtx,
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										// 当前行高亮带：最底层绘制，跟随光标所在行。
										v.paintCaretLineBand(gtx, th, page)
										return gio.Dimensions{}
									}),
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										// An empty widget.Editor reports its natural width as one
										// pixel. In a Stack that would shrink its hit area to 1x24,
										// so give the editor the full available surface explicitly.
										gtx.Constraints.Min = gtx.Constraints.Max
										ed := material.Editor(th.Theme, &page.Editor, "")
										ed.Font = font.Font{Typeface: "Consolas"}
										ed.TextSize = editorTextSize
										ed.LineHeight = editorLinePitch
										ed.LineHeightScale = 1
										// 文字全透明：可见字形由语法着色覆盖层绘制；
										// 光标使用独立颜色保持可见（vendored caretMaterial 扩展）。
										ed.Color = color.NRGBA{A: 0}
										ed.SelectionColor = theme.ColorTextSelection
										ed.CaretColor = theme.ColorPrimary
										return ed.Layout(gtx)
									}),
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										v.paintSyntaxHighlights(gtx, th, page)
										return gio.Dimensions{}
									}),
									// 点击空白处关闭补全：此层必须先于候选行注册（Stack 中
									// 靠后者为命中最前层），让行内点击确定地命中小节点的
									// Clickable；PassOp 保证编辑器区域的按下事件继续向后
									// 传递以正常移动光标。
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										if !page.Completion.visible {
											return gio.Dimensions{}
										}
										defer pointer.PassOp{}.Push(gtx.Ops).Pop()
										defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
										event.Op(gtx.Ops, &v.completionDismissTag)
										for {
											e, ok := gtx.Event(pointer.Filter{Target: &v.completionDismissTag, Kinds: pointer.Press})
											if !ok {
												break
											}
											if _, ok := e.(pointer.Event); ok {
												page.Completion.visible = false
												page.Completion.count = 0
											}
										}
										return gio.Dimensions{Size: gtx.Constraints.Max}
									}),
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										v.refreshCompletion(page)
										return v.layoutCompletionPopup(gtx, th, page)
									}),
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										return v.layoutEditorVerticalScrollbar(gtx, th, page)
									}),
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										return v.layoutEditorHorizontalScrollbar(gtx, th, page)
									}),
								)
							})
						}),
					)
				})
			}),
		)
	})
}

func scrollbarRange(offset, minOffset, maxOffset, viewport int) (float32, float32, float32, bool) {
	if viewport <= 0 || maxOffset <= minOffset {
		return 0, 1, 0, false
	}
	total := float32(maxOffset - minOffset + viewport)
	start := float32(offset-minOffset) / total
	end := float32(offset-minOffset+viewport) / total
	if start < 0 {
		start = 0
	}
	if end > 1 {
		end = 1
	}
	return start, end, float32(maxOffset - minOffset), true
}

func (v *View) layoutEditorVerticalScrollbar(gtx gio.Context, th *theme.Theme, page *QueryPage) gio.Dimensions {
	if page == nil {
		return gio.Dimensions{}
	}
	bounds := page.Editor.ScrollBounds()
	off := page.Editor.ScrollOff()
	start, end, travel, ok := scrollbarRange(off.Y, bounds.Min.Y, bounds.Max.Y, gtx.Constraints.Max.Y)
	if !ok {
		return gio.Dimensions{}
	}
	style := material.Scrollbar(th.Theme, &page.EditorVScroll)
	style.Track.Color = theme.ColorSurfaceContainerHigh
	style.Indicator.Color = theme.ColorOutline
	style.Indicator.HoverColor = theme.ColorPrimary
	width := gtx.Dp(style.Width())
	if width <= 0 {
		return gio.Dimensions{}
	}
	bar := gtx
	bar.Constraints.Min = image.Pt(width, gtx.Constraints.Max.Y)
	bar.Constraints.Max = bar.Constraints.Min
	defer op.Offset(image.Pt(gtx.Constraints.Max.X-width, 0)).Push(gtx.Ops).Pop()
	dims := style.Layout(bar, gio.Vertical, start, end)
	if delta := page.EditorVScroll.ScrollDistance(); delta != 0 {
		page.Editor.ScrollRel(0, int(math.Round(float64(delta*travel))))
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (v *View) layoutEditorHorizontalScrollbar(gtx gio.Context, th *theme.Theme, page *QueryPage) gio.Dimensions {
	if page == nil {
		return gio.Dimensions{}
	}
	bounds := page.Editor.ScrollBounds()
	off := page.Editor.ScrollOff()
	start, end, travel, ok := scrollbarRange(off.X, bounds.Min.X, bounds.Max.X, gtx.Constraints.Max.X)
	if !ok {
		return gio.Dimensions{}
	}
	style := material.Scrollbar(th.Theme, &page.EditorHScroll)
	style.Track.Color = theme.ColorSurfaceContainerHigh
	style.Indicator.Color = theme.ColorOutline
	style.Indicator.HoverColor = theme.ColorPrimary
	height := gtx.Dp(style.Width())
	if height <= 0 {
		return gio.Dimensions{}
	}
	bar := gtx
	bar.Constraints.Min = image.Pt(gtx.Constraints.Max.X, height)
	bar.Constraints.Max = bar.Constraints.Min
	defer op.Offset(image.Pt(0, gtx.Constraints.Max.Y-height)).Push(gtx.Ops).Pop()
	dims := style.Layout(bar, gio.Horizontal, start, end)
	if delta := page.EditorHScroll.ScrollDistance(); delta != 0 {
		page.Editor.ScrollRel(int(math.Round(float64(delta*travel))), 0)
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (v *View) layoutResult(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// 垂直 Flex 默认会按子内容的自然宽度计算横向尺寸。
	// 结果工具栏内容较窄时，结果卡片会被压缩到左侧，剩余区域无法显示结果表格。
	// 强制使用父容器的可用宽度，让结果窗口与编辑器保持同宽。
	if gtx.Constraints.Max.X > 0 {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
	}
	page := v.currentPage()
	v.ResultTab.Label = fmt.Sprintf("结果集 1 (%d 行)", len(page.Result.Rows))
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
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						text := fmt.Sprintf("共 %d 行 | 耗时: %dms", len(page.Result.Rows), page.Duration.Milliseconds())
						if page.Status != "" && len(page.Result.Rows) == 0 {
							text = page.Status
						}
						lbl := material.Body1(th.Theme, text)
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(10)
						return lbl.Layout(gtx)
					})
				})
			}),
		)
	})
}
