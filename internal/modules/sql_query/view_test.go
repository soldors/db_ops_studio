package sql_query

import (
	"image"
	"os"
	"path/filepath"
	"testing"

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
	v.Instance.Options = []string{"连接A", "连接B"}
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
