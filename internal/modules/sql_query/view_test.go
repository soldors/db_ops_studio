package sql_query

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"db_ops_studio/internal/config"

	gio "gioui.org/layout"
	"gioui.org/op"

	"db_ops_studio/internal/ui/theme"
)

func TestDrainExportResultsUpdatesOriginalPage(t *testing.T) {
	v := NewView()
	page := v.currentPage()
	page.Status = "正在导出..."
	v.exportRunning = true
	path := filepath.Join(t.TempDir(), "result.xlsx")
	if err := os.WriteFile(path, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	v.exportResults <- exportCompletion{page: page, path: path}
	v.drainExportResults()

	if v.exportRunning {
		t.Fatal("exportRunning remains true after completion")
	}
	if page.Status != "已导出: "+path {
		t.Fatalf("page status = %q, want completed export status", page.Status)
	}
}

func TestLayoutResultFillsAvailableWidth(t *testing.T) {
	v := NewView()
	th := theme.New()
	var ops op.Ops
	gtx := gio.Context{
		Ops:         &ops,
		Constraints: gio.Exact(image.Pt(800, 300)),
	}

	dims := v.layoutResult(gtx, th)
	if dims.Size.X != 800 {
		t.Fatalf("result width = %d, want 800", dims.Size.X)
	}
}

func TestLayoutEditorFillsAvailableSurface(t *testing.T) {
	v := NewView()
	th := theme.New()
	var ops op.Ops
	gtx := gio.Context{
		Ops:         &ops,
		Constraints: gio.Exact(image.Pt(800, 300)),
	}

	dims := v.layoutEditor(gtx, th)
	if dims.Size != image.Pt(800, 300) {
		t.Fatalf("editor size = %v, want (800,300)", dims.Size)
	}
}

func TestApplyResultPreservesAllColumns(t *testing.T) {
	v := NewView()
	page := v.currentPage()
	v.applyResult(page, ResultSet{
		Columns: []ResultColumn{
			{Name: "visit_id", Type: "INT"},
			{Name: "visitor_name", Type: "VARCHAR"},
		},
		Rows: [][]string{{"1", "Alice"}},
	})

	if got := len(page.Grid.Columns); got != 3 {
		t.Fatalf("grid columns = %d, want 3 including row number", got)
	}
	if got := len(page.Grid.Rows[0].Cells); got != 3 {
		t.Fatalf("grid cells = %d, want 3 including row number", got)
	}
	if page.Grid.Rows[0].Cells[1] != "1" || page.Grid.Rows[0].Cells[2] != "Alice" {
		t.Fatalf("unexpected row cells: %v", page.Grid.Rows[0].Cells)
	}
}

func TestNormalizeResultSetAddsMissingColumnDescriptors(t *testing.T) {
	rs := normalizeResultSet(ResultSet{
		Columns: []ResultColumn{{Name: "visit_id", Type: "INT"}},
		Rows:    [][]string{{"1", "Alice", "2026-08-19"}},
	})

	if got := len(rs.Columns); got != 3 {
		t.Fatalf("columns = %d, want 3", got)
	}
	if rs.Columns[1].Name != "列2" || rs.Columns[2].Name != "列3" {
		t.Fatalf("unexpected generated columns: %v", rs.Columns)
	}
	if got := len(rs.Rows[0]); got != 3 {
		t.Fatalf("row cells = %d, want 3", got)
	}
}

func TestNormalizeResultSetPadsShortRows(t *testing.T) {
	rs := normalizeResultSet(ResultSet{
		Columns: []ResultColumn{{Name: "id"}, {Name: "name"}},
		Rows:    [][]string{{"1"}},
	})

	if got := len(rs.Rows[0]); got != 2 {
		t.Fatalf("row cells = %d, want 2", got)
	}
	if rs.Rows[0][1] != "" {
		t.Fatalf("padded cell = %q, want empty", rs.Rows[0][1])
	}
}

func TestApplyResultUsesCleanTitleWithoutDatabaseType(t *testing.T) {
	v := NewView()
	page := v.currentPage()
	v.applyResult(page, ResultSet{
		Columns: []ResultColumn{{Name: "visitor_name"}},
		Rows:    [][]string{{"Alice"}},
	})

	if got := page.Grid.Columns[1].Title; got != "visitor_name" {
		t.Fatalf("column title = %q, want visitor_name", got)
	}
}

func TestMSSQLUseDatabaseSQLQuotesClosingBracket(t *testing.T) {
	if got := mssqlUseDatabaseSQL("sales]archive"); got != "USE [sales]]archive];" {
		t.Fatalf("USE statement = %q", got)
	}
}

func TestFilterSchemaRowsKeepsMatchingAncestors(t *testing.T) {
	root := NewSchemaTree()
	db := &SchemaNode{Name: "Sales", Kind: SchemaFolder, Expanded: false, NodeType: "database"}
	tables := &SchemaNode{Name: "表 (Tables)", Kind: SchemaFolder, Expanded: false, NodeType: "tables"}
	tables.Children = []*SchemaNode{{Name: "dbo.Customers", Kind: SchemaTable, NodeType: "table"}}
	db.Children = []*SchemaNode{tables}
	root.Children = []*SchemaNode{db}

	rows := filterSchemaRows(root, "customer")
	if len(rows) != 3 {
		t.Fatalf("filtered rows = %d, want table and two ancestors", len(rows))
	}
	if rows[0].node.Name != "Sales" || rows[1].node.Name != "表 (Tables)" || rows[2].node.Name != "dbo.Customers" {
		t.Fatalf("unexpected filtered order: %s, %s, %s", rows[0].node.Name, rows[1].node.Name, rows[2].node.Name)
	}
}

func TestQuoteObjectNameUsesDatabaseIdentifierRules(t *testing.T) {
	v := NewView()
	got := v.quoteObjectName("dbo.Order Details")
	if got != "[dbo].[Order Details]" {
		t.Fatalf("quoted object = %q", got)
	}
}

func TestNewViewUsesPrototypeEditorResultRatio(t *testing.T) {
	v := NewView()
	if v.splitterValue != 0.70 {
		t.Fatalf("splitter ratio = %v, want 0.70", v.splitterValue)
	}
	if v.schemaWidth < 160 || v.schemaWidth > 480 {
		t.Fatalf("schema width = %v, want within 160..480", v.schemaWidth)
	}
}

func TestCategoryNodesPreserveDatabaseAndSchemaScope(t *testing.T) {
	node := &SchemaNode{NodeType: "schema", Payload: "IcsHis6", Database: "IcsHis6", Schema: "dbo"}
	children := categoryNodes(node)
	if len(children) != 4 {
		t.Fatalf("category count = %d, want 4", len(children))
	}
	for _, child := range children {
		if child.Database != "IcsHis6" || child.Schema != "dbo" {
			t.Fatalf("category scope = database %q schema %q", child.Database, child.Schema)
		}
	}
}

func TestSyncDatabaseOptionsIsBoundToActivePageConnection(t *testing.T) {
	v := NewView()
	v.instanceReal = []string{"连接A", "连接B"}
	v.Instance.Options = []string{"连接A · MSSQL", "连接B · Oracle"}
	v.Instance.Selected = 0
	v.schemaRoot = NewSchemaTree()
	v.schemaRoot.Children = []*SchemaNode{
		{NodeType: "connection", Name: "连接A", Connection: "连接A", Children: []*SchemaNode{
			{NodeType: "database", Name: "库A"},
		}},
		{NodeType: "connection", Name: "连接B", Connection: "连接B", Children: []*SchemaNode{
			{NodeType: "database", Name: "库B"},
		}},
	}
	page := v.currentPage()
	page.Connection = "连接B"
	page.Database = "库B"
	v.syncDatabaseOptions()

	if len(v.Schema.Options) != 1 || v.Schema.Options[0] != "库B" {
		t.Fatalf("database options = %v, want [库B]", v.Schema.Options)
	}
	if v.Schema.Current() != "库B" {
		t.Fatalf("selected database = %q, want 库B", v.Schema.Current())
	}
}

// TestProfileDisplayLabelShowsEngineType 数据源菜单必须能区分引擎类型。
func TestProfileDisplayLabelShowsEngineType(t *testing.T) {
	mssql := config.ConnectionProfile{Name: "生产-ERP主库", Type: config.ProfileMSSQL}
	oracle := config.ConnectionProfile{Name: "核心-账务库", Type: config.ProfileOracle}
	if got := profileDisplayLabel(mssql); got != "生产-ERP主库 · MSSQL" {
		t.Fatalf("mssql label = %q", got)
	}
	if got := profileDisplayLabel(oracle); got != "核心-账务库 · Oracle" {
		t.Fatalf("oracle label = %q", got)
	}
}

// TestSyncDatabaseOptionsOraclePrefersLoginUser 验证：
// 1) 服务名(ORCL)不得混入数据库下拉框；2) 登录用户同名 Schema 置顶；
// 3) 页签默认库为该 Schema 而非服务名。
func TestSyncDatabaseOptionsOraclePrefersLoginUser(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	prof := config.ConnectionProfile{
		ID: "p1", Name: "核心-账务库", Type: config.ProfileOracle,
		Host: "10.0.0.8", Port: 1521,
		User: "scott", Password: "tiger",
		Service: "ORCL", Database: "ORCL", // 设置中心会把服务名写入 Database
	}
	config.SetProfiles([]config.ConnectionProfile{prof})
	v.instanceReal = []string{prof.Name}
	v.Instance.Options = []string{profileDisplayLabel(prof)}
	v.Instance.Selected = 0
	page := v.currentPage()
	page.Connection = prof.Name

	conn := &SchemaNode{ID: "connection:" + prof.Name, Name: prof.Name, NodeType: "connection", Connection: prof.Name}
	for _, s := range []string{"BLAKE", "SCOTT", "FORD"} {
		conn.Children = append(conn.Children, &SchemaNode{
			Name: s, Kind: SchemaFolder, NodeType: "schema", Payload: s, Connection: prof.Name,
		})
	}
	root := NewSchemaTree()
	root.Children = append(root.Children, conn)
	v.schemaRoot = root

	v.syncDatabaseOptions()

	if len(v.Schema.Options) != 3 {
		t.Fatalf("options = %v, want 3 schemas", v.Schema.Options)
	}
	for _, opt := range v.Schema.Options {
		if opt == "ORCL" {
			t.Fatalf("服务名混入数据库下拉框: %v", v.Schema.Options)
		}
	}
	if v.Schema.Options[0] != "SCOTT" {
		t.Fatalf("登录用户 Schema 未置顶: %v", v.Schema.Options)
	}
	if page.Database != "SCOTT" {
		t.Fatalf("page.Database = %q, want SCOTT", page.Database)
	}
}

// TestIsOracleNonSchemaTarget 服务名/SID/Database 字段值不是可切换 Schema。
func TestIsOracleNonSchemaTarget(t *testing.T) {
	p := config.ConnectionProfile{
		Type: config.ProfileOracle, Service: "ORCL", Database: "ORCL",
	}
	cases := []struct {
		db   string
		want bool
	}{
		{"", true},
		{"orcl", true},   // 大小写不敏感命中服务名
		{"ORCL", true},   // Database 字段同值
		{"SCOTT", false}, // 合法 Schema
		{"FORD", false},
	}
	for _, c := range cases {
		if got := isOracleNonSchemaTarget(c.db, &p); got != c.want {
			t.Fatalf("isOracleNonSchemaTarget(%q) = %v, want %v", c.db, got, c.want)
		}
	}
}

// TestSyncDatabaseOptionsMSSQLFallbackUsesDatabaseField MSSQL 保持原兜底行为。
func TestSyncDatabaseOptionsMSSQLFallbackUsesDatabaseField(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	prof := config.ConnectionProfile{
		ID: "p2", Name: "生产-ERP主库", Type: config.ProfileMSSQL,
		Host: "127.0.0.1", Port: 1433, User: "sa", Database: "ERP",
	}
	config.SetProfiles([]config.ConnectionProfile{prof})
	v.instanceReal = []string{prof.Name}
	v.Instance.Options = []string{profileDisplayLabel(prof)}
	v.Instance.Selected = 0
	v.schemaRoot = NewSchemaTree() // 对象树未展开
	page := v.currentPage()
	page.Connection = prof.Name

	v.syncDatabaseOptions()

	if len(v.Schema.Options) != 1 || v.Schema.Options[0] != "ERP" {
		t.Fatalf("options = %v, want [ERP]", v.Schema.Options)
	}
	if page.Database != "ERP" {
		t.Fatalf("page.Database = %q, want ERP", page.Database)
	}
}

// TestGutterBaselinesAlignsWithVisLines 行号基线应为「光标网格 + 中位数校正」：
// 非光标行与文字精确对齐，光标行落在均匀网格上（吸收其被上抬的压缩量）。
func TestGutterBaselinesAlignsWithVisLines(t *testing.T) {
	v := &View{}
	v.visLines = []visLine{{baselineY: 15}, {baselineY: 44}, {baselineY: 73}, {baselineY: 102}, {baselineY: 126}} // 末行(光标行)被压缩(126)
	content := "a\nb\nc\nd\ne"
	bl := v.gutterBaselines(content, 29, 5, 126)
	// 均匀网格 15/44/73/102/131；光标行 131 落在网格，吸收 5px 压缩。
	want := []int{15, 44, 73, 102, 131}
	for i := range want {
		if bl[i] != want[i] {
			t.Fatalf("line %d baseline = %d, want %d", i+1, bl[i], want[i])
		}
	}
}

// TestGutterBaselinesCoversEmptyLine 空白行必须被均匀网格/插值覆盖，
// 不能像 visLines 那样因无字形而缺行。
func TestGutterBaselinesCoversEmptyLine(t *testing.T) {
	v := &View{}
	v.visLines = []visLine{{baselineY: 20}, {baselineY: 78}} // 中间第 2 行为空
	content := "a\n\nc"
	bl := v.gutterBaselines(content, 29, 3, 78)
	want := []int{20, 49, 78} // 空行第 2 行被网格内插为 20+29
	for i := range want {
		if bl[i] != want[i] {
			t.Fatalf("line %d baseline = %d, want %d", i+1, bl[i], want[i])
		}
	}
}

func TestLineNumberBaselineUsesTopBaselineAndScrollOffset(t *testing.T) {
	if got := lineNumberBaseline(8, 13, 1, 19, 0); got != 21 {
		t.Fatalf("first line baseline = %d, want 21", got)
	}
	if got := lineNumberBaseline(8, 13, 3, 19, 19); got != 40 {
		t.Fatalf("scrolled third line baseline = %d, want 40", got)
	}
}
