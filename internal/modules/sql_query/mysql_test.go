package sql_query

import (
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

func TestMySQLDSNUsesDefaultPortAndUTF8(t *testing.T) {
	v := newTestView()
	driver, dsn, err := v.buildDSN(&config.ConnectionProfile{
		Type: config.ProfileMySQL, Host: "db.example", User: "app",
		Password: "p@ss", Database: "sales",
	})
	if err != nil {
		t.Fatal(err)
	}
	if driver != "mysql" {
		t.Fatalf("driver = %q, want mysql", driver)
	}
	for _, want := range []string{"app:p@ss@tcp(db.example:3306)/sales", "charset=utf8mb4", "parseTime=true"} {
		if !strings.Contains(dsn, want) {
			t.Fatalf("dsn %q missing %q", dsn, want)
		}
	}
}

func TestMySQLSchemaTreeUsesDatabaseAsScope(t *testing.T) {
	node := &SchemaNode{Name: "sales", NodeType: "database", Database: "sales", Payload: "sales"}
	children := categoryNodes(node)
	if len(children) != 4 {
		t.Fatalf("category count = %d, want 4", len(children))
	}
	for _, child := range children {
		if child.Database != "sales" || child.Schema != "" || child.Payload != "sales" {
			t.Fatalf("category scope = (%q, %q, %q)", child.Database, child.Schema, child.Payload)
		}
	}
}

func TestMySQLSchemaActions(t *testing.T) {
	v := newTestView()
	p := &config.ConnectionProfile{Type: config.ProfileMySQL}
	table := &SchemaNode{Name: "orders", Kind: SchemaTable, Database: "sales", Payload: "sales"}
	qualifiedTable := quoteMySQLIdentifier("sales") + "." + quoteMySQLIdentifier("orders")
	if got := v.schemaNodeObjectName(table, p); got != qualifiedTable {
		t.Fatalf("qualified name = %q", got)
	}
	rename, err := schemaRenameSQL(table, "orders_archive", p)
	wantRename := "RENAME TABLE " + qualifiedTable + " TO " + quoteMySQLIdentifier("sales") + "." + quoteMySQLIdentifier("orders_archive") + ";"
	if err != nil || rename != wantRename {
		t.Fatalf("rename SQL = %q, err = %v", rename, err)
	}
	view := &SchemaNode{Name: "active_orders", Kind: SchemaView, Database: "sales"}
	viewName := quoteMySQLIdentifier("sales") + "." + quoteMySQLIdentifier("active_orders")
	if got := v.schemaMenuSQL("source", view, viewName, p); got != "SHOW CREATE VIEW "+viewName+";" {
		t.Fatalf("view source SQL = %q", got)
	}
	procedure := &SchemaNode{Name: "refresh_orders", Kind: SchemaProcedure, Database: "sales"}
	procedureName := quoteMySQLIdentifier("sales") + "." + quoteMySQLIdentifier("refresh_orders")
	// 执行存储过程不再吐一句裸 CALL：右键动作改开图形弹窗，菜单这一层没有 SQL 生成。
	if got := v.schemaMenuSQL("execute_procedure", procedure, procedureName, p); got != "" {
		t.Fatalf("procedure SQL = %q, want empty (dialog owns it)", got)
	}
	function := &SchemaNode{Name: "order_total", Kind: SchemaFunction, Database: "sales"}
	functionName := quoteMySQLIdentifier("sales") + "." + quoteMySQLIdentifier("order_total")
	if got := v.schemaMenuSQL("source", function, functionName, p); got != "SHOW CREATE FUNCTION "+functionName+";" {
		t.Fatalf("function source SQL = %q", got)
	}
	if got := mysqlShowCreateSQL(SchemaProcedure, "sales", "refresh_orders"); got != "SHOW CREATE PROCEDURE "+procedureName {
		t.Fatalf("show create SQL = %q", got)
	}
}

func TestMySQLProfileDisplayLabel(t *testing.T) {
	if got := profileDisplayLabel(config.ConnectionProfile{Name: "本地", Type: config.ProfileMySQL}); got != "本地 · MySQL" {
		t.Fatalf("label = %q", got)
	}
}
