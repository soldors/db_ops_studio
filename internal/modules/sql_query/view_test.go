package sql_query

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"

	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/ui/theme"
)

func TestDrainExportResultsUpdatesOriginalPage(t *testing.T) {
	v := newTestView()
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
	v := newTestView()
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
	v := newTestView()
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
	v := newTestView()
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

// TestApplyResultMarksTruncatedInTabLabel 锁住截断证据：状态栏会被后续操作冲掉，
// 页签标题不会，所以「这份结果不是全量」必须同时出现在两处。
func TestApplyResultMarksTruncatedInTabLabel(t *testing.T) {
	v := newTestView()
	page := v.currentPage()
	result := ResultSet{Columns: []ResultColumn{{Name: "n", Type: "INT"}}, Rows: [][]string{{"1"}, {"2"}}}

	v.applyResult(page, result)
	if got := v.ResultTab.Label; got != "结果集 1 (2 行)" {
		t.Fatalf("未截断时的页签标题=%q", got)
	}

	result.Truncated = true
	v.applyResult(page, result)
	if got := v.ResultTab.Label; got != "结果集 1 (2 行·已截断)" {
		t.Fatalf("截断时的页签标题=%q", got)
	}
}

// TestNewViewUsesPersistedRowLimit 覆盖「用户从没打开过设置中心」的路径：
// 熔断行数必须在构造时就从持久化偏好读进来，而不是等设置页回调。
func TestNewViewUsesPersistedRowLimit(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	if err := config.SaveAppSettings(config.AppSettings{QueryRowLimit: config.IntPtr(5000)}); err != nil {
		t.Fatal(err)
	}
	if got := NewView().queryRowLimit; got != 5000 {
		t.Fatalf("构造时的熔断行数=%d，期望持久化的 5000", got)
	}
}

// TestApplyResultResetsSort 锁住换结果时的视图状态：排序属于上一份结果，
// 留下来会把新表按语义无关的列悄悄排好，列数变少时甚至指向越界的列。
func TestApplyResultResetsSort(t *testing.T) {
	v := newTestView()
	page := v.currentPage()
	result := func(values ...string) ResultSet {
		rows := make([][]string, 0, len(values))
		for _, val := range values {
			rows = append(rows, []string{val})
		}
		return ResultSet{Columns: []ResultColumn{{Name: "n", Type: "INT"}}, Rows: rows}
	}
	many := func(n int) ResultSet {
		values := make([]string, n)
		for i := range values {
			values[i] = fmt.Sprint(n - i)
		}
		return result(values...)
	}
	v.applyResult(page, many(30))
	// 结果集整份呈现，不再切页：30 行就在网格里，滚动由 gio.List 负责。
	if got := len(page.Grid.Rows); got != 30 {
		t.Fatalf("result grid rows = %d, want all 30 loaded rows", got)
	}
	page.Grid.SetSort(1, false)
	if got := page.Grid.SortColumn(); got != 1 {
		t.Fatalf("sorting not applied before the swap, got column %d", got)
	}

	v.applyResult(page, result("9", "8"))
	if got := page.Grid.SortColumn(); got != -1 {
		t.Fatalf("new result kept sorting on column %d, want cleared", got)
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
	v := newTestView()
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
	v := newTestView()
	got := v.quoteObjectName("dbo.Order Details")
	if got != "[dbo].[Order Details]" {
		t.Fatalf("quoted object = %q", got)
	}
}

func TestMSSQLHiddenSchemaFiltersSystemRoles(t *testing.T) {
	for _, name := range []string{"guest", "INFORMATION_SCHEMA", "sys", "db_owner", "db_datareader", "db_securityadmin"} {
		if !isMSSQLHiddenSchema(name) {
			t.Fatalf("schema %q should be hidden", name)
		}
	}
	for _, name := range []string{"dbo", "app", "db_custom"} {
		if isMSSQLHiddenSchema(name) {
			t.Fatalf("schema %q should remain visible", name)
		}
	}
}

func TestSchemaMenuItemsByObjectKind(t *testing.T) {
	v := newTestView()
	cases := []struct {
		kind SchemaKind
		want []string
	}{
		// 「查看详情」是 §6.21 一期加的那一项；它排在复制名称之后，首项语义不变。
		// 「刷新这一层」是 §6.21.28 加的那一项，同样不让首项动位置（那条右键点击
		// 闸门量的是首项命中区）。
		{SchemaTable, []string{"复制名称", "查看详情", "刷新这一层", "重命名", "导出表结构"}},
		// 文件夹（连接／库／Schema／六个分类）只给这一项：它们没有源码、也没有重命名。
		{SchemaFolder, []string{"刷新这一层"}},
		{SchemaColumn, []string{"复制名称", "查看详情"}},
		{SchemaIndex, []string{"复制名称", "查看详情"}},
		{SchemaConstraint, []string{"复制名称", "查看详情"}},
		{SchemaPartition, []string{"复制名称", "查看详情"}},
		{SchemaTrigger, []string{"复制名称", "查看详情", "查看源码"}},
		{SchemaSequence, []string{"复制名称", "查看详情", "查看源码"}},
		{SchemaView, []string{"复制名称", "重命名", "查看源码"}},
		{SchemaProcedure, []string{"执行存储过程", "查看源码", "复制名称", "重命名"}},
		{SchemaFunction, []string{"查看源码", "复制名称", "重命名"}},
	}
	for _, tc := range cases {
		v.schemaMenuNode = &SchemaNode{Kind: tc.kind}
		items := v.schemaMenuItems()
		if len(items) != len(tc.want) {
			t.Fatalf("kind %d items = %d, want %d", tc.kind, len(items), len(tc.want))
		}
		for i := range items {
			if items[i].label != tc.want[i] {
				t.Fatalf("kind %d item %d = %q, want %q", tc.kind, i, items[i].label, tc.want[i])
			}
		}
	}
}

func TestSchemaRenameSQLUsesProfileQuoting(t *testing.T) {
	node := &SchemaNode{Name: "Order Details", Kind: SchemaTable, Schema: "dbo"}
	mssql := &config.ConnectionProfile{Type: config.ProfileMSSQL}
	if got, err := schemaRenameSQL(node, "Order Archive", mssql); err != nil || got != "EXEC sys.sp_rename @objname = N'dbo.Order Details', @newname = N'Order Archive', @objtype = N'OBJECT';" {
		t.Fatalf("mssql rename SQL = %q, err = %v", got, err)
	}
	oracle := &config.ConnectionProfile{Type: config.ProfileOracle}
	node.Name, node.Schema = "ORDERS", "SCOTT"
	// Oracle 这一句末尾不能带回分号：executeSchemaAction 把字符串原样交给
	// conn.ExecContext，而 go-ora 不做任何分号裁剪（全包只有连接串的 TrimRight "&"
	// 和数字的 TrimRight "0"），带着它 Oracle 回 ORA-00911，重命名永远做不成。
	// MSSQL 分支保留分号，那家驱动容忍。
	if got, err := schemaRenameSQL(node, "ORDERS_ARCHIVE", oracle); err != nil || got != `RENAME "ORDERS" TO "ORDERS_ARCHIVE"` {
		t.Fatalf("oracle rename SQL = %q, err = %v", got, err)
	}
}

func TestOracleRoutineRenameSource(t *testing.T) {
	procedure := `CREATE OR REPLACE PROCEDURE "SCOTT"."OLD_PROC" IS
BEGIN
  NULL;
END;`
	got, err := renameOracleRoutineSource(procedure, "PROCEDURE", "OLD_PROC", "NEW_PROC")
	if err != nil {
		t.Fatal(err)
	}
	if got == procedure || !strings.Contains(got, `"SCOTT"."NEW_PROC"`) || strings.Contains(got, `"SCOTT"."OLD_PROC"`) {
		t.Fatalf("renamed procedure source = %q", got)
	}

	function := "function old_fn return number is\nbegin\n  return 1;\nend;"
	got, err = renameOracleRoutineSource(function, "FUNCTION", "old_fn", "new_fn")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(got), "function new_fn") {
		t.Fatalf("renamed function source = %q", got)
	}
}

func TestSchemaObjectPartsPreserveMSSQLSchemaPrefix(t *testing.T) {
	schema, object := schemaObjectParts(&SchemaNode{Name: "dbo.Order Details", Schema: "dbo", Kind: SchemaTable})
	if schema != "dbo" || object != "Order Details" {
		t.Fatalf("parts = (%q, %q), want (dbo, Order Details)", schema, object)
	}
	if got := schemaObjectLeafName(&SchemaNode{Name: "dbo.Order Details", Kind: SchemaTable}); got != "Order Details" {
		t.Fatalf("leaf = %q, want Order Details", got)
	}
}

func TestSchemaNodeDisplayNameHidesMSSQLSchemaPrefix(t *testing.T) {
	cases := []struct {
		kind   SchemaKind
		name   string
		schema string
		want   string
	}{
		{SchemaTable, "dbo.orders", "dbo", "orders"},
		{SchemaView, "dbo.v_orders", "dbo", "v_orders"},
		{SchemaFunction, "dbo.fn_total", "dbo", "fn_total"},
		{SchemaProcedure, "dbo.usp_refresh", "dbo", "usp_refresh"},
		// Oracle and already-short names must remain unchanged.
		{SchemaTable, "ORDERS", "SCOTT", "ORDERS"},
		{SchemaTable, "dbo.orders", "", "orders"},
	}
	for _, tc := range cases {
		node := &SchemaNode{Name: tc.name, Schema: tc.schema, Kind: tc.kind}
		if got := schemaNodeDisplayName(node); got != tc.want {
			t.Fatalf("display name for %q/%q = %q, want %q", tc.schema, tc.name, got, tc.want)
		}
	}

	folder := &SchemaNode{Name: "表", Kind: SchemaFolder}
	if got := schemaNodeDisplayName(folder); got != "表" {
		t.Fatalf("folder display name = %q, want 表", got)
	}
}

func TestMSSQLColumnTypeFormatting(t *testing.T) {
	cases := []struct {
		name string
		max  int64
		p    int64
		s    int64
		want string
	}{
		{"nvarchar", 200, 0, 0, "nvarchar(100)"},
		{"varchar", -1, 0, 0, "varchar(MAX)"},
		{"decimal", 0, 18, 4, "decimal(18,4)"},
		{"datetime2", 0, 0, 3, "datetime2(3)"},
	}
	for _, tc := range cases {
		if got := mssqlColumnType(tc.name, tc.max, tc.p, tc.s); got != tc.want {
			t.Fatalf("mssqlColumnType(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestSchemaRowMenuYUsesRealHeights 锁定右键菜单纵向定位：
// 行距必须用实测行高累加（曾硬编码 34dp，滚动越深漂移越大），
// 并正确叠加 List.Position 的 First/Offset 滚动语义。
func TestSchemaRowMenuYUsesRealHeights(t *testing.T) {
	v := &View{
		schemaRowH: map[string]int{"a": 24, "b": 26, "c": 28},
		schemaRows: []schemaRow{{path: "a"}, {path: "b"}, {path: "c"}},
	}
	// 未滚动：行 c 顶部 = 24 + 26 = 50。
	if got := v.schemaRowMenuY("c", gio.Context{}); got != 50 {
		t.Fatalf("unscrolled Y = %d, want 50", got)
	}
	// 已滚动：First=1 且 Offset=2 → 行 b 顶部在视口 -2 处（见 vendored
	// layout.List 语义），行 c 顶部 = -2 + 26 = 24。
	v.schemaList.Position.First = 1
	v.schemaList.Position.Offset = 2
	if got := v.schemaRowMenuY("c", gio.Context{}); got != 24 {
		t.Fatalf("scrolled Y = %d, want 24", got)
	}
	// 未知路径回退 0，不 panic。
	if got := v.schemaRowMenuY("missing", gio.Context{}); got != 0 {
		t.Fatalf("missing path Y = %d, want 0", got)
	}
}

func TestSchemaRowMenuYUsesFinalScrollPosition(t *testing.T) {
	v := &View{
		schemaRowH: map[string]int{"a": 24, "b": 31, "c": 27, "d": 29},
		schemaRows: []schemaRow{{path: "a"}, {path: "b"}, {path: "c"}, {path: "d"}},
	}
	v.schemaList.Position.First = 2
	v.schemaList.Position.Offset = 7
	if got := v.schemaRowMenuY("d", gio.Context{}); got != 20 {
		t.Fatalf("deep-scrolled row top = %d, want 20", got)
	}
	// 菜单锚点应位于行底部，而不是因旧 Position 计算为负值后固定到顶部。
	if got := v.schemaRowMenuY("d", gio.Context{}) + v.schemaRowHeightAtPath("d", 28); got != 49 {
		t.Fatalf("deep-scrolled menu anchor = %d, want 49", got)
	}
}

// TestSchemaRowHeightAtFallback 验证行高记录与缺省回退。
func TestSchemaRowHeightAtFallback(t *testing.T) {
	v := &View{
		schemaRowH: map[string]int{"a": 24},
		schemaRows: []schemaRow{{path: "a"}, {path: "b"}},
	}
	if got := v.schemaRowHeightAt(0); got != 24 {
		t.Fatalf("recorded height = %d, want 24", got)
	}
	if got := v.schemaRowHeightAt(1); got != 28 {
		t.Fatalf("fallback height = %d, want 28", got)
	}
	if got := v.schemaRowHeightAt(99); got != 28 {
		t.Fatalf("out-of-range height = %d, want 28", got)
	}
}

// TestSchemaRightClickKeepsTargetAndBodyCoordinates verifies the complete
// input path: a scrolled row receives the secondary press, the menu keeps that
// row as its target, and the top-level overlay converts the row-local anchor
// into body coordinates only after List.Layout has finalized its position.
func TestSchemaRightClickKeepsTargetAndBodyCoordinates(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Cleanup(diagnostics.CloseEditorLogger)
	t.Cleanup(diagnostics.CloseSchemaLogger)
	config.SetProfiles([]config.ConnectionProfile{{
		ID: "p1", Name: "测试连接", Type: config.ProfileMSSQL,
	}})
	t.Cleanup(func() { config.SetProfiles(nil) })

	v := newTestView()
	th := theme.New()
	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}

	// 先让资产同步落定：此后 profile 列表未变，syncProfiles 不再重建对象树。
	v.syncProfiles()

	// Replace the initial profile tree with enough rows to exercise a non-zero
	// List.First/Offset position, while keeping the target inside the viewport.
	leaves := make([]*SchemaNode, 24)
	for i := range leaves {
		leaves[i] = &SchemaNode{
			Name:       fmt.Sprintf("dbo.table_%02d", i),
			Kind:       SchemaTable,
			NodeType:   "table",
			Connection: "测试连接",
			Database:   "DB",
		}
	}
	category := &SchemaNode{Name: "表", Kind: SchemaFolder, NodeType: "tables", Loaded: true, Expanded: true, Children: leaves}
	db := &SchemaNode{Name: "DB", Kind: SchemaFolder, NodeType: "database", Loaded: true, Expanded: true, Children: []*SchemaNode{category}}
	conn := &SchemaNode{Name: "测试连接", Kind: SchemaFolder, NodeType: "connection", Connection: "测试连接", Loaded: true, Expanded: true, Children: []*SchemaNode{db}}
	v.schemaRoot = &SchemaNode{Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true, Children: []*SchemaNode{conn}}
	v.schemaList.Position.First = 8
	v.schemaList.Position.Offset = 3
	frame()

	target := ""
	for _, row := range v.schemaRows {
		if row.node == leaves[12] {
			target = row.path
			break
		}
	}
	if target == "" {
		t.Fatalf("target row was not flattened: %v", schemaPaths(v))
	}
	idx := -1
	for i, row := range v.schemaRows {
		if row.path == target {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("target row index not found")
	}
	rowH := v.schemaRowHeightAt(idx)
	rowTop := v.schemaListOriginY + v.schemaRowMenuY(target, gtx)
	if rowTop < v.schemaListOriginY || rowTop+rowH > v.schemaListOriginY+v.schemaListViewportH {
		t.Fatalf("target row is not visible: top=%d rowH=%d origin=%d viewport=%d position=%+v", rowTop, rowH, v.schemaListOriginY, v.schemaListViewportH, v.schemaList.Position)
	}

	// Leave a different row selected before opening the context menu. The next
	// frame must converge to exactly the right-clicked path.
	v.selectedTreePath = v.schemaRows[idx-1].path
	clickPt := f32.Pt(24, float32(rowTop+rowH/2))
	r.Queue(
		pointer.Event{Kind: pointer.Move, PointerID: 7, Source: pointer.Mouse, Position: clickPt, Time: time.Second * 9},
		pointer.Event{Kind: pointer.Press, PointerID: 7, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: clickPt, Time: time.Second * 10},
		pointer.Event{Kind: pointer.Release, PointerID: 7, Source: pointer.Mouse, Position: clickPt, Time: time.Second*10 + time.Millisecond},
	)
	frame()

	if !v.schemaMenuOpen {
		t.Fatal("right-click did not open the schema menu")
	}
	if v.schemaMenuPath != target {
		t.Fatalf("menu path = %q, want %q", v.schemaMenuPath, target)
	}
	if v.schemaMenuNode != leaves[12] {
		t.Fatal("menu node is not the right-clicked table")
	}
	if v.selectedTreePath != target {
		t.Fatalf("selected path = %q, want %q", v.selectedTreePath, target)
	}
	wantY := v.schemaListOriginY + v.schemaRowMenuY(target, gtx) + rowH
	if v.schemaMenuY != wantY {
		t.Fatalf("menu Y = %d, want %d (origin=%d position=%+v)", v.schemaMenuY, wantY, v.schemaListOriginY, v.schemaList.Position)
	}
	if v.schemaMenuY <= v.schemaListOriginY {
		t.Fatalf("menu unexpectedly anchored at tree top: menuY=%d listOriginY=%d", v.schemaMenuY, v.schemaListOriginY)
	}

	// The event is consumed in the opening frame; on the following frame the
	// selection snapshot must contain only the clicked path.
	frame()
	if v.schemaPaintSelectedPath != target {
		t.Fatalf("paint selection = %q, want %q", v.schemaPaintSelectedPath, target)
	}

	// The menu is rendered in body coordinates. A primary click on its first
	// item must reach that item's Clickable instead of the pass-through dismiss
	// target or the underlying table row.
	menuPt := f32.Pt(float32(v.schemaMenuX+20), float32(v.schemaMenuY+4+17))
	r.Queue(
		pointer.Event{Kind: pointer.Move, PointerID: 8, Source: pointer.Mouse, Position: menuPt, Time: time.Second * 20},
	)
	frame()
	r.Queue(
		pointer.Event{Kind: pointer.Press, PointerID: 8, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: menuPt, Time: time.Second*20 + time.Millisecond},
		pointer.Event{Kind: pointer.Release, PointerID: 8, Source: pointer.Mouse, Position: menuPt, Time: time.Second*20 + 2*time.Millisecond},
	)
	frame()
	if v.schemaMenuOpen {
		t.Fatal("menu remains open after clicking its first item")
	}
	if v.status != "已复制对象名称" {
		t.Fatalf("menu action status = %q, want copy confirmation", v.status)
	}
}

// TestSchemaTreeDoubleClickExpandsCategory 回归验证：双击「表/视图/函数/
// 存储过程」分类节点必须触发展开（此前曾出现双击后不展开明细的回归）。
// 通过 input.Router 注入两次完整的左键按下/抬起，断言节点 Expanded 翻转。
func TestSchemaTreeDoubleClickExpandsCategory(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	// 编辑器/对象树诊断日志器持有日志文件句柄，不关闭会导致
	// t.TempDir 清理失败并把通过断言的测试标记为失败。
	t.Cleanup(diagnostics.CloseEditorLogger)
	t.Cleanup(diagnostics.CloseSchemaLogger)

	th := theme.New()
	v := newTestView()

	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}
	// 首帧：让 syncProfiles 先落定（其他测试可能已写入全局 profile 缓存，
	// 首帧会用真实连接重建对象树）。
	frame()

	// 合成对象树：连接 → 数据库 → 「表」分类（已加载、未展开、带两个表）。
	// 在首帧之后播种：资产列表没变，后续帧的 syncProfiles 不会再重建对象树。
	table := &SchemaNode{Name: "dbo.orders", Kind: SchemaTable, NodeType: "table"}
	category := &SchemaNode{Name: "表", Kind: SchemaFolder, Loaded: true, Expanded: false,
		NodeType: "tables", Children: []*SchemaNode{table}}
	dbNode := &SchemaNode{Name: "ERP", Kind: SchemaFolder, Loaded: true, Expanded: true,
		NodeType: "database", Children: []*SchemaNode{category}}
	conn := &SchemaNode{Name: "生产-ERP主库", Kind: SchemaFolder, Loaded: true, Expanded: true,
		NodeType: "connection", Connection: "生产-ERP主库", Children: []*SchemaNode{dbNode}}
	v.schemaRoot = &SchemaNode{Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true, Children: []*SchemaNode{conn}}
	categoryPath := "root/生产-ERP主库/ERP/表"

	click := func(x, y int, t0 time.Duration) {
		pt := f32.Pt(float32(x), float32(y))
		r.Queue(
			pointer.Event{Kind: pointer.Move, Time: t0, Position: pt, Source: pointer.Mouse},
			pointer.Event{Kind: pointer.Press, Time: t0, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
			pointer.Event{Kind: pointer.Release, Time: t0, Position: pt, Source: pointer.Mouse},
		)
		frame()
	}

	// 先单击扫描定位分类行的真实 y。扫描点击时间戳相隔 1 秒，
	// 避免 Gio 把相邻扫描点击误判为双击而折叠父节点。
	categoryY := -1
	{
		ts := time.Duration(1_000_000_000)
		for y := 76; y <= 400 && categoryY < 0; y += 2 {
			v.selectedTreePath = ""
			click(30, y, ts)
			ts += time.Second
			if v.selectedTreePath == categoryPath {
				categoryY = y
			}
		}
	}
	if categoryY < 0 {
		t.Fatalf("未找到「表」分类行：行=%v Position=%+v", schemaPaths(v), v.schemaList.Position)
	}

	// 在分类行上双击（两击间隔 300ms，覆盖常见 Windows 双击节奏）。
	// 时间戳必须远大于扫描用到的最大时间戳（1s×行数），否则负差值
	// 会被 gesture 误判为快速连击（点击计数 >2 导致翻转两次）。
	category.Expanded = false
	frame()
	ts := time.Duration(1_000_000_000_000)
	click(30, categoryY, ts)
	click(30, categoryY, ts+300*time.Millisecond)
	if !category.Expanded {
		t.Fatalf("双击「表」分类节点后未展开：行=%v Position=%+v 行高=%v", schemaPaths(v), v.schemaList.Position, v.schemaRowH)
	}

	// 双击展开后，单击同一层级的箭头应立即收起，不依赖再次双击。
	frame()
	click(34, categoryY, ts+time.Second)
	if category.Expanded {
		t.Fatalf("单击「表」分类节点箭头后未收起：行=%v Position=%+v", schemaPaths(v), v.schemaList.Position)
	}

	// Arrow double-click must still perform exactly one toggle. The arrow is a
	// single-click affordance, so the second click must not toggle it back.
	category.Expanded = false
	v.resetSchemaClick()
	frame()
	click(34, categoryY, ts+2*time.Second)
	click(34, categoryY, ts+2*time.Second+300*time.Millisecond)
	if !category.Expanded {
		t.Fatalf("箭头双击后未展开：行=%v Position=%+v", schemaPaths(v), v.schemaList.Position)
	}
}

func TestSchemaExpanderClickPosition(t *testing.T) {
	if !schemaExpanderClickPosition(image.Pt(34, 10), 2) {
		t.Fatal("expander start should be clickable")
	}
	if schemaExpanderClickPosition(image.Pt(32, 10), 2) {
		t.Fatal("point before expander should not be clickable")
	}
	if schemaExpanderClickPosition(image.Pt(52, 10), 2) {
		t.Fatal("point after expander should not be clickable")
	}
}

// TestSchemaRowsAreCachedUntilTreeChanges guards the hot path used while the
// object browser is repainting. A large expanded branch must not be flattened
// again when no tree or search state changed, while collapse must invalidate
// the cache and remove the hidden descendants on the next frame.
func TestSchemaRowsAreCachedUntilTreeChanges(t *testing.T) {
	root := NewSchemaTree()
	category := &SchemaNode{
		Name: "表", Kind: SchemaFolder, NodeType: "tables", Loaded: true, Expanded: true,
		Children: []*SchemaNode{
			{Name: "dbo.orders", Kind: SchemaTable, NodeType: "table"},
			{Name: "dbo.users", Kind: SchemaTable, NodeType: "table"},
		},
	}
	root.Children = []*SchemaNode{category}

	v := newTestView()
	v.schemaRoot = root
	v.ensureSchemaRows()
	if got := len(v.schemaRows); got != 3 {
		t.Fatalf("initial rows = %d, want 3", got)
	}
	first := v.schemaRows
	v.ensureSchemaRows()
	if &first[0] != &v.schemaRows[0] {
		t.Fatal("unchanged schema tree was flattened again")
	}

	v.toggleSchemaNode(category, "root/表")
	v.ensureSchemaRows()
	if category.Expanded {
		t.Fatal("category remains expanded after toggle")
	}
	if got := len(v.schemaRows); got != 1 {
		t.Fatalf("collapsed rows = %d, want 1", got)
	}
}

func TestLoadedSchemaToggleRequestsFollowUpFrame(t *testing.T) {
	root := NewSchemaTree()
	category := &SchemaNode{
		Name: "表", Kind: SchemaFolder, NodeType: "tables", Loaded: true, Expanded: true,
		Children: []*SchemaNode{{Name: "dbo.orders", Kind: SchemaTable, NodeType: "table"}},
	}
	root.Children = []*SchemaNode{category}

	v := newTestView()
	v.schemaRoot = root
	v.ensureSchemaRows()
	invalidations := 0
	v.invalidate = func() { invalidations++ }

	v.toggleSchemaNode(category, "root/表")
	if invalidations != 1 {
		t.Fatalf("collapse invalidations = %d, want 1", invalidations)
	}
	if category.Expanded {
		t.Fatal("category remains expanded after collapse")
	}

	v.toggleSchemaNode(category, "root/表")
	if invalidations != 2 {
		t.Fatalf("second expand invalidations = %d, want 2", invalidations)
	}
	if !category.Expanded {
		t.Fatal("category remains collapsed after second expand")
	}
}

func TestSchemaRowsPatchKeepsScrollAnchorAcrossCollapseAndExpand(t *testing.T) {
	v := newTestView()
	parent := &SchemaNode{
		Name: "表", Kind: SchemaFolder, NodeType: "tables", Loaded: true, Expanded: true,
		Children: []*SchemaNode{
			{Name: "dbo.orders", Kind: SchemaTable, NodeType: "table"},
			{Name: "dbo.users", Kind: SchemaTable, NodeType: "table"},
			{Name: "dbo.audit", Kind: SchemaTable, NodeType: "table"},
		},
	}
	sibling := &SchemaNode{Name: "视图", Kind: SchemaFolder, NodeType: "views", Loaded: true, Expanded: false}
	root := NewSchemaTree()
	root.Children = []*SchemaNode{parent, sibling}
	v.schemaRoot = root
	v.ensureSchemaRows()

	// The sibling is the first visible row before the collapse. Removing the
	// three descendants must move its index up without leaving List at a stale
	// position in the old, longer slice.
	v.schemaList.Position.First = 4
	v.toggleSchemaNode(parent, "root/表")
	if parent.Expanded {
		t.Fatal("parent remains expanded after collapse")
	}
	if got := len(v.schemaRows); got != 2 {
		t.Fatalf("collapsed rows = %d, want 2", got)
	}
	if got := v.schemaList.Position.First; got != 1 {
		t.Fatalf("collapsed first = %d, want 1", got)
	}
	if !v.schemaRowsCacheValid {
		t.Fatal("collapse invalidated the patched rows cache")
	}

	// Re-expanding uses the cached child branch and restores the sibling's
	// original visual anchor after the inserted rows.
	v.toggleSchemaNode(parent, "root/表")
	if got := len(v.schemaRows); got != 5 {
		t.Fatalf("expanded rows = %d, want 5", got)
	}
	if got := v.schemaList.Position.First; got != 4 {
		t.Fatalf("expanded first = %d, want 4", got)
	}
	if got := v.schemaRows[4].path; got != "root/视图" {
		t.Fatalf("expanded anchor = %q, want root/视图", got)
	}
}

// TestSchemaTreeDoubleClickStartsLoad 回归验证未加载分类节点（Load=false）
// 双击后进入异步加载：Expanded 置位且 loading 标记挂起（不依赖数据库）。
func TestSchemaTreeDoubleClickStartsLoad(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Cleanup(diagnostics.CloseEditorLogger)
	t.Cleanup(diagnostics.CloseSchemaLogger)
	// 注入一个指向不可达地址的假 Profile，让加载 goroutine 挂起，
	// 断言在它结束前完成，保证确定性。
	config.SetProfiles([]config.ConnectionProfile{{
		ID: "p1", Name: "生产-ERP主库", Type: config.ProfileMSSQL, Host: "10.255.255.1", Port: 1521,
	}})

	th := theme.New()
	v := newTestView()
	// 先让资产同步落定：此后 profile 列表未变，syncProfiles 不再重建下面播种的对象树。
	v.syncProfiles()

	category := &SchemaNode{Name: "表", Kind: SchemaFolder, Loaded: false, Expanded: false,
		NodeType: "tables", Connection: "生产-ERP主库"}
	dbNode := &SchemaNode{Name: "ERP", Kind: SchemaFolder, Loaded: true, Expanded: true,
		NodeType: "database", Children: []*SchemaNode{category}}
	conn := &SchemaNode{Name: "生产-ERP主库", Kind: SchemaFolder, Loaded: true, Expanded: true,
		NodeType: "connection", Connection: "生产-ERP主库", Children: []*SchemaNode{dbNode}}
	v.schemaRoot = &SchemaNode{Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true, Children: []*SchemaNode{conn}}
	categoryPath := "root/生产-ERP主库/ERP/表"

	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}
	frame()

	click := func(x, y int, t0 time.Duration) {
		pt := f32.Pt(float32(x), float32(y))
		r.Queue(
			pointer.Event{Kind: pointer.Press, Time: t0, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
			pointer.Event{Kind: pointer.Release, Time: t0, Position: pt, Source: pointer.Mouse},
		)
		frame()
	}

	categoryY := -1
	{
		ts := time.Duration(1_000_000_000)
		for y := 76; y <= 400 && categoryY < 0; y += 2 {
			v.selectedTreePath = ""
			click(30, y, ts)
			ts += time.Second
			if v.selectedTreePath == categoryPath {
				categoryY = y
			}
		}
	}
	if categoryY < 0 {
		t.Fatalf("未找到「表」分类行：行=%v Position=%+v", schemaPaths(v), v.schemaList.Position)
	}

	ts := time.Duration(1_000_000_000_000)
	click(30, categoryY, ts)
	click(30, categoryY, ts+time.Millisecond)
	if !v.loading[categoryPath] || !category.Expanded {
		t.Fatalf("双击未进入加载：loading=%t expanded=%t", v.loading[categoryPath], category.Expanded)
	}
}

func schemaPaths(v *View) []string {
	out := make([]string, 0, len(v.schemaRows))
	for _, row := range v.schemaRows {
		out = append(out, row.path)
	}
	return out
}

func TestNewViewUsesPrototypeEditorResultRatio(t *testing.T) {
	v := newTestView()
	if v.splitterValue != 0.70 {
		t.Fatalf("splitter ratio = %v, want 0.70", v.splitterValue)
	}
	if v.schemaWidth < 160 || v.schemaWidth > 480 {
		t.Fatalf("schema width = %v, want within 160..480", v.schemaWidth)
	}
}

func TestCategoryNodesPreserveDatabaseAndSchemaScope(t *testing.T) {
	node := &SchemaNode{NodeType: "schema", Payload: "IcsHis6", Database: "IcsHis6", Schema: "dbo"}
	children := categoryNodes(node, config.ProfileMSSQL)
	if len(children) != 6 {
		t.Fatalf("category count = %d, want 6", len(children))
	}
	for _, child := range children {
		if child.Database != "IcsHis6" || child.Schema != "dbo" {
			t.Fatalf("category scope = database %q schema %q", child.Database, child.Schema)
		}
	}
}

func TestSyncDatabaseOptionsIsBoundToActivePageConnection(t *testing.T) {
	v := newTestView()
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

func TestSchemaDBCacheKeyIncludesConnectionDSN(t *testing.T) {
	profile := &config.ConnectionProfile{Name: "ERP", Type: config.ProfileMSSQL}
	first := schemaDBCacheKey(profile, "sqlserver", "server=a;database=db1")
	if got := schemaDBCacheKey(profile, "sqlserver", "server=a;database=db1"); got != first {
		t.Fatalf("相同连接配置的缓存键不稳定: %q != %q", got, first)
	}
	for _, changed := range []struct {
		name  string
		value string
	}{
		{"host", "server=b;database=db1"},
		{"database", "server=a;database=db2"},
		{"credential", "server=a;database=db1;user=other"},
	} {
		if got := schemaDBCacheKey(profile, "sqlserver", changed.value); got == first {
			t.Fatalf("%s 变化后仍复用缓存键 %q", changed.name, got)
		}
	}
	if got := schemaDBCacheKey(&config.ConnectionProfile{Name: "ERP", Type: config.ProfilePostgres},
		"postgres", "server=a;database=db1"); got == first {
		t.Fatal("驱动类型变化后仍复用旧缓存键")
	}
}

func TestSchemaLoadingMarkerHonorsRequestEpoch(t *testing.T) {
	v := newTestView()
	v.loading = map[string]bool{"root/node": true}
	v.loadingEpoch = map[string]uint64{"root/node": 2}

	// An old callback must not clear a newer request using the same path.
	v.clearSchemaLoading("root/node", 1)
	if !v.loading["root/node"] || v.loadingEpoch["root/node"] != 2 {
		t.Fatal("旧请求清掉了新请求的 loading 标记")
	}
	v.clearSchemaLoading("root/node", 2)
	if len(v.loading) != 0 || len(v.loadingEpoch) != 0 {
		t.Fatalf("当前请求完成后仍有 loading 标记: %v / %v", v.loading, v.loadingEpoch)
	}
}

func TestLoadSchemaDropsMarkersFromReplacedTree(t *testing.T) {
	v := newTestView()
	v.loading = map[string]bool{"old/path": true}
	v.loadingEpoch = map[string]uint64{"old/path": 1}
	v.refreshing = true
	v.reexpand = map[string]struct{}{"/old/path": {}}

	v.loadSchema()

	if len(v.loading) != 0 || len(v.loadingEpoch) != 0 {
		t.Fatalf("替换树后仍有旧 loading 标记: %v / %v", v.loading, v.loadingEpoch)
	}
	if v.refreshing || v.reexpand != nil {
		t.Fatalf("替换树后仍保留旧刷新状态: refreshing=%v reexpand=%v", v.refreshing, v.reexpand)
	}
}

// TestSyncDatabaseOptionsOraclePrefersLoginUser 验证：
// 1) 服务名(ORCL)不得混入数据库下拉框；2) 登录用户同名 Schema 置顶；
// 3) 页签默认库为该 Schema 而非服务名。
func TestSyncDatabaseOptionsOraclePrefersLoginUser(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := newTestView()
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
	v := newTestView()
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

// schemaChild 按名字取子节点，找不到返回 nil。
func schemaChild(node *SchemaNode, name string) *SchemaNode {
	if node == nil {
		return nil
	}
	for _, c := range node.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// TestObjectTreeSurvivesNewPageOnOtherProfile 复现「展开 A、展开 B，选中 B 的库点
// 新建查询后所有连接收起」：为另一个资产的库建页会改变「当前资产」，而对象浏览器列的
// 是全部资产、与当前选中哪个无关，重建只会丢掉展开状态并关掉已打开的连接。
func TestObjectTreeSurvivesNewPageOnOtherProfile(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)
	const nameA, nameB = "报表-OracleA", "账务-OracleB"
	config.SetProfiles([]config.ConnectionProfile{
		{ID: "a", Name: nameA, Type: config.ProfileOracle, User: "u", Service: "SAA"},
		{ID: "b", Name: nameB, Type: config.ProfileOracle, User: "u", Service: "SBB"},
	})
	t.Cleanup(func() { config.SetProfiles(nil) })

	v := newTestView()
	th := theme.New()
	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}
	frame() // 让资产同步先落定，之后列表未变，播种的树不会被首帧重建顶掉

	// 两个连接都展开到「库 → 表分类」，模拟用户已经点开看过。
	seedBranch := func(connName, dbName string) *SchemaNode {
		tables := &SchemaNode{Name: "表", Kind: SchemaFolder, NodeType: "tables", Loaded: true, Expanded: true,
			Children: []*SchemaNode{{Name: "T1", Kind: SchemaTable, NodeType: "table", Connection: connName, Database: dbName}}}
		db := &SchemaNode{Name: dbName, Kind: SchemaFolder, NodeType: "database", Loaded: true, Expanded: true,
			Connection: connName, Children: []*SchemaNode{tables}}
		return &SchemaNode{Name: connName, Kind: SchemaFolder, NodeType: "connection", Connection: connName,
			Loaded: true, Expanded: true, Children: []*SchemaNode{db}}
	}
	v.schemaRoot = &SchemaNode{Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true,
		Children: []*SchemaNode{seedBranch(nameA, "DWA"), seedBranch(nameB, "BIZ")}}
	v.selectedTreePath = "root/" + nameB + "/BIZ/表"
	v.activeScope = activeScope{Connection: nameB, Database: "BIZ"}

	v.addPage() // 点击「新建」
	frame()
	frame()

	connB := schemaChild(v.schemaRoot, nameB)
	if connB == nil || !connB.Expanded {
		t.Fatalf("为 %s 新建页签后连接节点被重建/收起：root=%+v", nameB, v.schemaRoot)
	}
	dbB := schemaChild(connB, "BIZ")
	if dbB == nil || !dbB.Expanded {
		t.Fatalf("库节点展开状态丢失：%+v", connB)
	}
	if page := v.currentPage(); page.Connection != nameB || page.Database != "BIZ" {
		t.Fatalf("新页签绑定 = %q/%q, want %s/BIZ", page.Connection, page.Database, nameB)
	}
}

// TestNewPageHandsFocusToEditor 新建与切换页签后键盘焦点要落在该页的 SQL 编辑器上，
// 否则回车、F5、Ctrl+Space 都得用户再点一次编辑器才生效。
func TestNewPageHandsFocusToEditor(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := newTestView()
	th := theme.New()
	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}

	v.addPage()
	frame()
	frame()

	page := v.currentPage()
	if page == nil {
		t.Fatal("新建后没有页签")
	}
	if !r.Source().Focused(&page.Editor) {
		t.Fatal("新建页签后键盘焦点不在该页编辑器上")
	}

	// 切到另一个页签同样要把焦点带过去：否则点已有页签后回车/F5 仍落在旧编辑器上。
	first := v.pages[0]
	v.addPage()
	frame()
	frame()
	v.switchPage(first.ID)
	frame()
	frame()
	if !r.Source().Focused(&first.Editor) {
		t.Fatal("切换到已有页签后键盘焦点不在该页编辑器上")
	}
}

// TestApplyResultStoresCellsOnce 钉住取证日志量出来的那 78MB：同一批单元格曾经同时
// 住在 Result.Rows 和 Grid.Rows 里，两份「每格 16 字节」的表头在 26165×169 的结果集
// 上是纯重复，而全仓库只从 Result.Rows 读过 len()。
func TestApplyResultStoresCellsOnce(t *testing.T) {
	v := newTestView()
	page := v.currentPage()
	v.applyResult(page, ResultSet{
		Columns: []ResultColumn{{Name: "id"}, {Name: "name"}},
		Rows:    [][]string{{"1", "x"}, {"2", ""}, {"3", "中文"}},
	})
	if page.Result.Rows != nil {
		t.Fatalf("结果集仍留着单元格副本（%d 行），行数请记在 ResultRows", len(page.Result.Rows))
	}
	if page.ResultRows != 3 {
		t.Fatalf("ResultRows=%d，应为 3：页签标题和状态栏「共 N 行」都读它", page.ResultRows)
	}
	if len(page.Result.Columns) != 2 {
		t.Fatalf("列元数据丢了：%d 列", len(page.Result.Columns))
	}
	if len(page.Grid.Rows) != 3 || page.Grid.Rows[2].Cells[0] != "3" || page.Grid.Rows[2].Cells[2] != "中文" {
		t.Fatalf("网格没接上数据：第3行=%v", page.Grid.Rows[2].Cells)
	}
	text := v.MemoryReport()
	if !strings.Contains(text, "结果行3") || !strings.Contains(text, "补全文本") {
		t.Fatalf("取证串没跟上字段：%q", text)
	}
}

// TestSnapshotExportPageSharesCellSlices 锁住导出快照的浅拷贝：导出只读不改，换结果
// 时又是整体替换 Rows 切片，所以逐行 append 复制出来的那一份（同样的 78MB 形状）没必要。
func TestSnapshotExportPageSharesCellSlices(t *testing.T) {
	v := newTestView()
	page := v.currentPage()
	v.applyResult(page, ResultSet{
		Columns: []ResultColumn{{Name: "v"}},
		Rows:    [][]string{{"a1"}, {"b2"}},
	})
	snap := snapshotExportPage(page)
	if len(snap.Grid.Rows) != 2 || snap.Grid.Rows[1].Cells[0] != "2" || snap.Grid.Rows[1].Cells[1] != "b2" {
		t.Fatalf("快照没拿到数据：%v", snap.Grid.Rows[1].Cells)
	}
	if unsafe.SliceData(snap.Grid.Rows[1].Cells) != unsafe.SliceData(page.Grid.Rows[1].Cells) {
		t.Fatal("快照又给每行复制了一份单元格表头")
	}
	// 行结构本身必须按值拷两份：导出期间原页被换掉时，两边各看各的行数组。
	if unsafe.SliceData(snap.Grid.Rows) == unsafe.SliceData(page.Grid.Rows) {
		t.Fatal("行结构共用了同一条数组，原页改写会串到导出里")
	}
}

// ---- 对象树表下子层的跨帧点击夹具（§6.21 一期） ----

// schemaClickHarness 是对象树跨帧点击的最小夹具：一个 Router、一扇 1180×760 的窗、
// 「点一下就走一帧」的 click，以及「扫出某一行真实 Y」的 scanRowY。
//
// 行 Y 必须**扫**出来、不能按行高累加算：展开/收起会动列表的滚动状态，公式算出的 Y
// 与屏幕上的行会漂——第一版闸门就栽在这（点「PG 表」结果选中了 MS 表）。
// 扫描固定用 x=4：所有深度的箭头命中区都从 x≥10 起（见 schemaExpanderClickPosition），
// 所以扫到分类行也只会选中、不会把它折叠掉。
type schemaClickHarness struct {
	t      *testing.T
	v      *View
	th     *theme.Theme
	gtx    gio.Context
	router input.Router
	ts     time.Duration
}

func newSchemaClickHarness(t *testing.T) *schemaClickHarness {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	// 诊断日志器持有文件句柄，不关会让 t.TempDir 清理失败。
	t.Cleanup(diagnostics.CloseEditorLogger)
	t.Cleanup(diagnostics.CloseSchemaLogger)
	h := &schemaClickHarness{t: t, v: newTestView(), th: theme.New(), ts: time.Second}
	h.gtx = gio.Context{Ops: new(op.Ops), Source: h.router.Source(), Metric: unit.Metric{}}
	// 首帧：让 syncProfiles 先落定；随后播种自己的树（资产列表没变，后续帧不会重建）。
	h.frame()
	return h
}

func (h *schemaClickHarness) frame() {
	h.gtx.Reset()
	h.gtx.Constraints = gio.Exact(image.Pt(1180, 760))
	h.v.Layout(h.gtx, h.th)
	h.router.Frame(h.gtx.Ops)
}

func (h *schemaClickHarness) click(x, y int) {
	h.ts += time.Second
	pt := f32.Pt(float32(x), float32(y))
	h.router.Queue(
		pointer.Event{Kind: pointer.Move, Time: h.ts, Position: pt, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Press, Time: h.ts, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
		pointer.Event{Kind: pointer.Release, Time: h.ts, Position: pt, Source: pointer.Mouse},
	)
	h.frame()
}

func (h *schemaClickHarness) rowPath(target *SchemaNode) string {
	for _, row := range h.v.schemaRows {
		if row.node == target {
			return row.path
		}
	}
	h.t.Fatalf("行表里找不到目标节点 %q：%v", target.Name, schemaPaths(h.v))
	return ""
}

func (h *schemaClickHarness) scanRowY(target *SchemaNode) int {
	// 先走一帧：行表是排版时刷新的，播种完树之后不排版就还是上一份快照。
	h.frame()
	want := h.rowPath(target)
	for y := h.v.schemaListOriginY + 2; y <= h.v.schemaListOriginY+320; y += 2 {
		h.v.selectedTreePath = ""
		h.click(4, y)
		if h.v.selectedTreePath == want {
			return y
		}
	}
	h.t.Fatalf("扫不到目标行 %q（%s）：%v", target.Name, want, schemaPaths(h.v))
	return -1
}

// arrowX 按该行真实深度算箭头命中区的中心：命中区是 [10+depth*12, +18)。
func (h *schemaClickHarness) arrowX(target *SchemaNode) int {
	for _, row := range h.v.schemaRows {
		if row.node == target {
			return 10 + row.depth*12 + 4
		}
	}
	h.t.Fatalf("行表里找不到目标节点 %q", target.Name)
	return -1
}

func (h *schemaClickHarness) hasRowSuffix(suffix string) bool {
	for _, row := range h.v.schemaRows {
		if strings.HasSuffix(row.path, suffix) {
			return true
		}
	}
	return false
}

// dialectChain 造一条 connection → 库/Schema 档 → 表 分类 → 表的链（表节点带三个分类
// 文件夹，由生产构造函数 tableChildFolderNodes 造，夹具不手搭）。middleType 是中间那一档的
// NodeType：MSSQL／PG／MySQL 是 "database"，Oracle 是 "schema"（它没有库这一层）。
func dialectChain(conn, middleType string, table *SchemaNode) *SchemaNode {
	category := &SchemaNode{Name: "表", Kind: SchemaFolder, Loaded: true, Expanded: true,
		NodeType: "tables", Children: []*SchemaNode{table}}
	middleName := table.Database
	if middleName == "" {
		middleName = table.Schema
	}
	middle := &SchemaNode{Name: middleName, Kind: SchemaFolder, Loaded: true, Expanded: true,
		NodeType: middleType, Children: []*SchemaNode{category}}
	return &SchemaNode{Name: conn, Kind: SchemaFolder, Loaded: true, Expanded: true,
		NodeType: "connection", Connection: conn, Children: []*SchemaNode{middle}}
}

// TestSchemaTableExpanderTogglesForMSSQLAndPostgres 跨帧点击层：已落地的两家
// （MSSQL、PG）在表行上点箭头要就地展开/收起，展开后「列」分类必须出现在行表里
// ——这条同时钉住 flatten 的展开判据对表节点放行。
func TestSchemaTableExpanderTogglesForMSSQLAndPostgres(t *testing.T) {
	config.SetProfiles([]config.ConnectionProfile{
		{Name: "ms", Type: config.ProfileMSSQL},
		{Name: "pg", Type: config.ProfilePostgres},
	})
	t.Cleanup(func() { config.SetProfiles(nil) })
	h := newSchemaClickHarness(t)

	msTable := &SchemaNode{Name: "dbo.orders", Kind: SchemaTable, NodeType: "table", Loaded: true,
		Database: "ERP", Schema: "dbo", Payload: "ERP", Connection: "ms", Table: "orders"}
	msTable.Children = tableChildFolderNodes(msTable)
	pgTable := &SchemaNode{Name: "users", Kind: SchemaTable, NodeType: "table", Loaded: true,
		Database: "app", Schema: "public", Payload: "app", Connection: "pg", Table: "users"}
	pgTable.Children = tableChildFolderNodes(pgTable)
	h.v.schemaRoot = &SchemaNode{Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true,
		Children: []*SchemaNode{dialectChain("ms", "database", msTable), dialectChain("pg", "database", pgTable)}}

	for _, tc := range []struct {
		label string
		table *SchemaNode
	}{
		{"MSSQL", msTable},
		{"PostgreSQL", pgTable},
	} {
		if !h.v.schemaNodeTableExpandable(tc.table) {
			t.Fatalf("前置：%s 表应当报可展开", tc.label)
		}
		y := h.scanRowY(tc.table)
		x := h.arrowX(tc.table)
		tc.table.Expanded = false
		h.frame()
		h.click(x, y)
		if !tc.table.Expanded {
			t.Fatalf("点 %s 表箭头没展开：行=%v", tc.label, schemaPaths(h.v))
		}
		if !h.hasRowSuffix("/" + tc.table.Name + "/列") {
			t.Fatalf("%s 展开后行表里没有「列」分类：%v", tc.label, schemaPaths(h.v))
		}
		h.click(x, y)
		if tc.table.Expanded {
			t.Fatalf("%s 再点一次没收起：行=%v", tc.label, schemaPaths(h.v))
		}
		if h.hasRowSuffix("/" + tc.table.Name + "/列") {
			t.Fatalf("%s 收起后「列」分类仍在行表里：%v", tc.label, schemaPaths(h.v))
		}
	}
}

// TestSchemaTableExpanderMySQLAndOracleNegative MySQL 已落地（第三切片）⇒ 点箭头同样
// 展开；Oracle 还没做 ⇒ 当负对照：点箭头那个位置不该展开、点行区仍应选中。
// TestSchemaTableExpanderTogglesForMySQLAndOracle MySQL 与 Oracle 都已落地（第三、四切片）
// ⇒ 两家的表点箭头都要就地展开/收起、展开后「列」分类出现在行表里。
func TestSchemaTableExpanderTogglesForMySQLAndOracle(t *testing.T) {
	config.SetProfiles([]config.ConnectionProfile{
		{Name: "my", Type: config.ProfileMySQL},
		{Name: "ora", Type: config.ProfileOracle},
	})
	t.Cleanup(func() { config.SetProfiles(nil) })
	h := newSchemaClickHarness(t)

	myTable := &SchemaNode{Name: "orders", Kind: SchemaTable, NodeType: "table", Loaded: true,
		Database: "shop", Payload: "shop", Connection: "my", Table: "orders"}
	myTable.Children = tableChildFolderNodes(myTable)
	oraTable := &SchemaNode{Name: "ORDERS", Kind: SchemaTable, NodeType: "table", Loaded: true,
		Schema: "SCOTT", Payload: "SCOTT", Connection: "ora", Table: "ORDERS"}
	oraTable.Children = tableChildFolderNodes(oraTable)
	h.v.schemaRoot = &SchemaNode{Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true,
		Children: []*SchemaNode{dialectChain("my", "database", myTable), dialectChain("ora", "schema", oraTable)}}

	for _, tc := range []struct {
		label string
		table *SchemaNode
	}{
		{"MySQL", myTable},
		{"Oracle", oraTable},
	} {
		if !h.v.schemaNodeTableExpandable(tc.table) {
			t.Fatalf("前置：%s 表应当报可展开", tc.label)
		}
		y := h.scanRowY(tc.table)
		x := h.arrowX(tc.table)
		tc.table.Expanded = false
		h.frame()
		h.click(x, y)
		if !tc.table.Expanded {
			t.Fatalf("点 %s 表箭头没展开：行=%v", tc.label, schemaPaths(h.v))
		}
		if !h.hasRowSuffix("/" + tc.table.Name + "/列") {
			t.Fatalf("%s 展开后行表里没有「列」分类：%v", tc.label, schemaPaths(h.v))
		}
		h.click(x, y)
		if tc.table.Expanded {
			t.Fatalf("%s 再点一次没收起：行=%v", tc.label, schemaPaths(h.v))
		}
	}
}

// TestSchemaTableExpanderIgnoresUnresolvableConnection 负对照：节点的连接名在设置里查不到
// （资产被删/改名）时不画箭头、点箭头位置也不展开——"找不到引擎"不能当成"支持"。
// 点行区仍应选中（选中只依赖节点自己）。
func TestSchemaTableExpanderIgnoresUnresolvableConnection(t *testing.T) {
	// 故意不注册任何资产。
	config.SetProfiles(nil)
	t.Cleanup(func() { config.SetProfiles(nil) })
	h := newSchemaClickHarness(t)

	gone := &SchemaNode{Name: "orders", Kind: SchemaTable, NodeType: "table", Loaded: true,
		Database: "shop", Payload: "shop", Connection: "gone", Table: "orders"}
	h.v.schemaRoot = &SchemaNode{Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true,
		Children: []*SchemaNode{dialectChain("gone", "database", gone)}}

	if h.v.schemaNodeTableExpandable(gone) {
		t.Fatal("前置：资产查不到时不该报可展开")
	}
	y := h.scanRowY(gone)
	x := h.arrowX(gone)
	h.click(x, y)
	if gone.Expanded {
		t.Fatal("资产查不到的表，点箭头位置不该展开")
	}
	h.click(30, y)
	if h.v.selectedTreePath == "" || !strings.HasSuffix(h.v.selectedTreePath, gone.Name) {
		t.Fatalf("点行区没选中：selected=%q", h.v.selectedTreePath)
	}
}

// TestSchemaRowDescPriority 钉对象树行右端那一格的取用顺序（§6.21.15 A 档）：
// 失败/未打开 > 类型徽标 > 在线。两段不合并——那一格是 9.5sp 的弱化灰，
// 并排写在窄窗上先被裁掉的是后面那段，而"打不开"是当下最该看见的。
func TestSchemaRowDescPriority(t *testing.T) {
	cases := []struct {
		name string
		node *SchemaNode
		want string
	}{
		{"什么都没填", &SchemaNode{}, ""},
		{"只有徽标", &SchemaNode{Badge: "物化视图"}, "物化视图"},
		{"徽标压住在线", &SchemaNode{Badge: "分区表", Desc: schemaDescOnline}, "分区表"},
		{"打开失败压住徽标", &SchemaNode{Badge: "物化视图", Desc: "打开失败"}, "打开失败"},
		{"未打开压住徽标", &SchemaNode{Badge: "外部表", Desc: "未打开"}, "未打开"},
		{"没有徽标时还是状态", &SchemaNode{Desc: schemaDescOnline}, schemaDescOnline},
		{"徽标两侧空白要吃掉", &SchemaNode{Badge: "  物化视图  ", Desc: schemaDescOnline}, "物化视图"},
		{"nil 不炸", nil, ""},
	}
	for _, tc := range cases {
		if got := schemaRowDesc(tc.node); got != tc.want {
			t.Errorf("%s：schemaRowDesc = %q, want %q", tc.name, got, tc.want)
		}
	}
}
