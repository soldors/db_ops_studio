package sql_query

import "testing"

func TestCompletionContextUsesReverseTokenProbe(t *testing.T) {
	tests := []struct {
		text      string
		mode      completionMode
		prefix    string
		qualifier string
	}{
		{"SELECT * FROM ord", completionTable, "ord", ""},
		{"SELECT o.", completionColumn, "", "o"},
		{"SELECT o.vis", completionColumn, "vis", "o"},
		{"SELECT ", completionField, "", ""},
		{"WHERE pati", completionField, "pati", ""},
		{"SELECT * FROM orders JOIN cus", completionTable, "cus", ""},
	}
	for _, test := range tests {
		ctx := completionContextAt(test.text, len([]rune(test.text)))
		if ctx.Mode != test.mode || ctx.Prefix != test.prefix || ctx.Qualifier != test.qualifier {
			t.Fatalf("context for %q = %#v, want mode=%d prefix=%q qualifier=%q", test.text, ctx, test.mode, test.prefix, test.qualifier)
		}
	}
}

func TestParseSQLAliasesToleratesIncompleteSQL(t *testing.T) {
	aliases := parseSQLAliases(`SELECT o.id, c.name FROM dbo.orders AS o LEFT JOIN dbo.customers c ON c.id = o.customer_id WHERE`)
	if got := aliases["o"]; got != "dbo.orders" {
		t.Fatalf("orders alias = %q, want dbo.orders", got)
	}
	if got := aliases["c"]; got != "dbo.customers" {
		t.Fatalf("customers alias = %q, want dbo.customers", got)
	}
}

func TestCompletionCatalogPrefersPrefixThenFuzzyTopK(t *testing.T) {
	catalog := newCompletionCatalog()
	catalog.addEntities([]string{"dbo.orders", "dbo.order_items", "dbo.customers"})
	catalog.addColumns(map[string][]string{
		"dbo.orders": {"order_id", "order_no", "created_at"},
	})

	state := completionState{aliases: map[string]string{"o": "dbo.orders"}}
	if !state.refresh("SELECT o.ord", len([]rune("SELECT o.ord")), catalog) {
		t.Fatal("expected completion refresh")
	}
	if state.count < 2 || state.items[0].Text != "order_id" || state.items[1].Text != "order_no" {
		t.Fatalf("column completions = %#v", state.items[:state.count])
	}

	state = completionState{}
	if !state.refresh("SELECT * FROM odi", len([]rune("SELECT * FROM odi")), catalog) {
		t.Fatal("expected fuzzy completion refresh")
	}
	if state.count == 0 || state.items[0].Text != "dbo.order_items" {
		t.Fatalf("fuzzy table completions = %#v", state.items[:state.count])
	}
}

func TestCompletionHidesForEmptyEditorAndRefreshesWhenCatalogChanges(t *testing.T) {
	catalog := newCompletionCatalog()
	state := completionState{}
	state.refresh("", 0, catalog)
	if state.visible || state.count != 0 {
		t.Fatal("empty editor must not show completion popup")
	}

	if !state.refresh("SELECT * FROM odi", len([]rune("SELECT * FROM odi")), catalog) || state.visible {
		t.Fatal("empty catalog must not fabricate table suggestions")
	}
	catalog.addEntities([]string{"dbo.order_items"})
	if !state.refresh("SELECT * FROM odi", len([]rune("SELECT * FROM odi")), catalog) {
		t.Fatal("catalog version change must refresh completions")
	}
	if !state.visible || state.count != 1 || state.items[0].Text != "dbo.order_items" {
		t.Fatalf("refreshed completions = %#v", state.items[:state.count])
	}
}

func TestCompletionDoesNotOpenForWhitespacePrefix(t *testing.T) {
	catalog := newCompletionCatalog()
	catalog.addEntities([]string{"dbo.orders"})
	state := completionState{}

	for _, text := range []string{"SELECT ", "SELECT * FROM ", "WHERE "} {
		if !state.refresh(text, len([]rune(text)), catalog) {
			t.Fatalf("completion did not refresh for %q", text)
		}
		if state.visible || state.count != 0 {
			t.Fatalf("whitespace suffix %q opened completion: %#v", text, state.items[:state.count])
		}
	}
}

func TestCompletionActiveWindowTracksSelection(t *testing.T) {
	catalog := newCompletionCatalog()
	for i := 0; i < completionLimit; i++ {
		catalog.addEntities([]string{"table" + string(rune('a'+i))})
	}
	state := completionState{}
	state.refresh("FROM t", len([]rune("FROM t")), catalog)
	for i := 0; i < completionPopupRows+1; i++ {
		state.moveActive(1)
	}
	if state.active != completionPopupRows+1 || state.first == 0 {
		t.Fatalf("completion window = first=%d active=%d", state.first, state.active)
	}
}

func TestCaretNavigationDoesNotReactivateCompletion(t *testing.T) {
	catalog := newCompletionCatalog()
	catalog.addColumns(map[string][]string{"dbo.biz_visit_info": {"visit_id", "visit_no"}})
	state := completionState{aliases: map[string]string{"b": "dbo.biz_visit_info"}}
	text := "SELECT b.vis"
	if !state.refresh(text, len([]rune(text)), catalog) || !state.visible {
		t.Fatal("expected field completion after typing")
	}
	if state.refresh(text, len([]rune(text))-1, catalog) {
		t.Fatal("caret movement must not trigger a completion search")
	}
	if state.visible || state.count != 0 {
		t.Fatal("completion remained visible after caret navigation")
	}
}

func TestDeletionReevaluatesKeywordsAndTables(t *testing.T) {
	catalog := newCompletionCatalog()
	catalog.addEntities([]string{"dbo.orders"})

	state := completionState{}
	if !state.refresh("SEL", 3, catalog) || !state.visible {
		t.Fatal("expected keyword completion")
	}
	if !state.refresh("SE", 2, catalog) || !state.visible {
		t.Fatal("deleting a keyword character must refresh completion")
	}

	state = completionState{}
	if !state.refresh("FROM orde", len([]rune("FROM orde")), catalog) || !state.visible {
		t.Fatal("expected table completion")
	}
	if !state.refresh("FROM ord", len([]rune("FROM ord")), catalog) || !state.visible {
		t.Fatal("deleting a table character must refresh completion")
	}
}

func TestCompletionEditClassificationAndTriggerPolicy(t *testing.T) {
	ctx := completionContext{Mode: completionField, Prefix: "SE"}
	if got := classifyCompletionEdit("SELECT", "SE"); got != completionEditDelete {
		t.Fatalf("delete classification = %v, want delete", got)
	}
	if !completionEditShouldTrigger("SE", 2, ctx, completionEditDelete) {
		t.Fatal("deleting into an identifier prefix should trigger completion")
	}
	if completionEditShouldTrigger("SELECT ", len([]rune("SELECT ")), completionContext{Mode: completionField}, completionEditInsert) {
		t.Fatal("inserting a separator space should not trigger generic completion")
	}
	if !completionEditShouldTrigger("t.", 2, completionContext{Mode: completionColumn, Qualifier: "t"}, completionEditInsert) {
		t.Fatal("typing a qualifier dot should trigger column completion")
	}
}

func TestSQLCompletionDisabledInsideLiteralsAndComments(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"single quote", `SELECT * FROM t WHERE code = 'vis`, true},
		{"closed single quote", `SELECT * FROM t WHERE code = 'visit' vis`, false},
		{"escaped quote", `SELECT * FROM t WHERE code = 'it''s vis`, true},
		{"double quote", `SELECT * FROM t WHERE code = "vis`, true},
		{"line comment", "SELECT * FROM t -- vis", true},
		{"block comment", "SELECT * FROM t /* vis", true},
		{"after block comment", "SELECT * FROM t /* vis */ vis", false},
	}
	for _, test := range tests {
		if got := sqlCompletionDisabledAt(test.text, len([]rune(test.text))); got != test.want {
			t.Fatalf("%s: disabled=%v, want %v", test.name, got, test.want)
		}
	}
}
