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
	children := categoryNodes(node, config.ProfileMySQL)
	// MySQL 五档：没有「序列」——该引擎没有原生序列对象，不画空目录（§6.21 二期 B 档）。
	if len(children) != 5 {
		t.Fatalf("category count = %d, want 5", len(children))
	}
	for _, child := range children {
		if child.Database != "sales" || child.Schema != "" || child.Payload != "sales" {
			t.Fatalf("category scope = (%q, %q, %q)", child.Database, child.Schema, child.Payload)
		}
	}
}

func TestMySQLSchemaActions(t *testing.T) {
	p := &config.ConnectionProfile{Type: config.ProfileMySQL}
	table := &SchemaNode{Name: "orders", Kind: SchemaTable, Database: "sales", Payload: "sales"}
	qualifiedTable := quoteMySQLIdentifier("sales") + "." + quoteMySQLIdentifier("orders")
	rename, err := schemaRenameSQL(table, "orders_archive", p)
	wantRename := "RENAME TABLE " + qualifiedTable + " TO " + quoteMySQLIdentifier("sales") + "." + quoteMySQLIdentifier("orders_archive") + ";"
	if err != nil || rename != wantRename {
		t.Fatalf("rename SQL = %q, err = %v", rename, err)
	}
	procedureName := quoteMySQLIdentifier("sales") + "." + quoteMySQLIdentifier("refresh_orders")
	if got := mysqlShowCreateSQL(SchemaProcedure, "sales", "refresh_orders"); got != "SHOW CREATE PROCEDURE "+procedureName {
		t.Fatalf("show create SQL = %q", got)
	}
}

func TestMySQLProfileDisplayLabel(t *testing.T) {
	if got := profileDisplayLabel(config.ConnectionProfile{Name: "本地", Type: config.ProfileMySQL}); got != "本地 · MySQL" {
		t.Fatalf("label = %q", got)
	}
}
