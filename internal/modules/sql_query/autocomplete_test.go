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
	if state.count == 0 || state.items[0].Text != "order_items" {
		t.Fatalf("fuzzy table completions = %#v", state.items[:state.count])
	}
}

// TestCatalogChangeAloneDoesNotOpen 目录异步加载完成本身不得弹窗
// （旧实现会凭旧前缀突然弹出，用户感知为「空格/退格后莫名弹出」）。
// 目录更新仅刷新数据；随后一次合法编辑（退格回到标识符内）才弹出。
func TestCatalogChangeAloneDoesNotOpen(t *testing.T) {
	catalog := newCompletionCatalog()
	state := completionState{}
	state.refresh("", 0, catalog)
	if state.visible || state.count != 0 {
		t.Fatal("empty editor must not show completion popup")
	}

	text := "SELECT * FROM odi"
	if !state.refresh(text, len([]rune(text)), catalog) || state.visible {
		t.Fatal("empty catalog must not fabricate table suggestions")
	}
	catalog.addEntities([]string{"dbo.order_items"})
	if !state.refresh(text, len([]rune(text)), catalog) {
		t.Fatal("catalog version change must refresh state")
	}
	if state.visible || state.count != 0 {
		t.Fatalf("catalog-only change must not auto-open: %#v", state.items[:state.count])
	}

	// 退格回到标识符内：此时才弹出，且使用刚加载的实体。
	text2 := "SELECT * FROM od"
	if !state.refresh(text2, len([]rune(text2)), catalog) || !state.visible {
		t.Fatal("退格回标识符内应触发补全")
	}
	if state.count == 0 {
		t.Fatal("退格触发后无候选")
	}
}

// TestSpaceDoesNotTrigger 输入空格不得触发补全。
func TestSpaceDoesNotTrigger(t *testing.T) {
	catalog := newCompletionCatalog()
	catalog.addEntities([]string{"dbo.orders"})
	state := completionState{}

	text := "SELECT o"
	if !state.refresh(text, len([]rune(text)), catalog) || !state.visible {
		t.Fatal("前置条件：标识符输入应弹出")
	}
	text += " "
	if !state.refresh(text, len([]rune(text)), catalog) {
		t.Fatal("refresh should run")
	}
	if state.visible {
		t.Fatal("空格后补全仍可见")
	}
}

// TestBackspaceWithinWordKeeps_PastWordHides 退格策略：
// 词内退格保持/刷新候选；删空整个词（跨过边界）后隐藏。
func TestBackspaceWithinWordKeeps_PastWordHides(t *testing.T) {
	catalog := newCompletionCatalog()
	catalog.addEntities([]string{"dbo.orders"})
	state := completionState{}

	text := "SELECT Ord"
	if !state.refresh(text, len([]rune(text)), catalog) || !state.visible {
		t.Fatal("前置：Ord 应弹出")
	}
	text = "SELECT Or" // 词内退格
	if !state.refresh(text, len([]rune(text)), catalog) || !state.visible || state.count == 0 {
		t.Fatalf("词内退格应保持候选: visible=%v count=%d", state.visible, state.count)
	}
	text = "SELECT " // 删空整个词
	if !state.refresh(text, len([]rune(text)), catalog) {
		t.Fatal("refresh should run")
	}
	if state.visible || state.count != 0 {
		t.Fatal("删空词后补全仍可见")
	}
}

// TestEscSuppressesUntilIdentifierTyped Esc 抑制直到输入标识符字符：
// 退格不再解除抑制（旧实现任意编辑都会解除，导致 Esc 形同虚设）。
func TestEscSuppressesUntilIdentifierTyped(t *testing.T) {
	catalog := newCompletionCatalog()
	catalog.addEntities([]string{"dbo.orders"})
	state := completionState{}

	text := "SELECT Ord"
	state.refresh(text, len([]rune(text)), catalog)
	// Esc：置抑制（模拟 processCompletionKeys 的处理）。
	state.visible = false
	state.count = 0
	state.suppressed = true
	state.lastText = text
	state.lastCaret = len([]rune(text))

	text = "SELECT Or" // 退格：不应解除抑制
	state.refresh(text, len([]rune(text)), catalog)
	if state.visible {
		t.Fatal("Esc 后退格不应重新弹出")
	}

	text = "SELECT Ord " // 插入空格：同样不解除
	state.refresh(text, len([]rune(text)), catalog)
	if state.visible {
		t.Fatal("Esc 后插空格不应重新弹出")
	}

	// 输入标识符字符（纯插入、尾部为标识符字符）：解除抑制。
	text = "SELECT Ord s"
	state.refresh(text, len([]rune(text)), catalog)
	if state.suppressed {
		t.Fatal("Esc 后输入标识符字符应解除抑制")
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

// TestMetadataRefreshKeepsVisiblePopup 弹窗可见时，异步元数据
// （别名解析 / 目录加载）到达只静默重建候选，不得关闭弹窗；
// 弹窗未显示时目录更新仍不得自行弹出。
func TestMetadataRefreshKeepsVisiblePopup(t *testing.T) {
	catalog := newCompletionCatalog()
	catalog.addEntities([]string{"dbo.orders"})
	state := completionState{}

	text := "SELECT * FROM ord"
	if !state.refresh(text, len([]rune(text)), catalog) || !state.visible || state.count == 0 {
		t.Fatal("前置：ord 应弹出且有候选")
	}
	activeText := state.items[state.active].Text

	// 模拟别名异步解析完成：aliasApplied 变化而文本未变。
	state.aliasApplied = 1
	if !state.refresh(text, len([]rune(text)), catalog) {
		t.Fatal("metadata refresh should run")
	}
	if !state.visible || state.count == 0 {
		t.Fatalf("metadata-only change must keep the popup open: visible=%v count=%d", state.visible, state.count)
	}

	// 目录后续载入新实体：弹窗保持可见，原高亮候选尽量保留。
	catalog.addEntities([]string{"dbo.order_items"})
	if !state.refresh(text, len([]rune(text)), catalog) || !state.visible || state.count == 0 {
		t.Fatal("catalog arrival must not close a visible popup")
	}
	found := false
	for i := 0; i < state.count; i++ {
		if equalFoldASCII(state.items[i].Text, activeText) {
			found = true
			break
		}
	}
	if !found || !equalFoldASCII(state.items[state.active].Text, activeText) {
		t.Fatalf("active candidate changed after metadata refresh: active=%q", state.items[state.active].Text)
	}

	// 未显示时目录更新不得凭空弹出。
	state.visible = false
	state.count = 0
	catalog.addEntities([]string{"dbo.customers"})
	if !state.refresh(text, len([]rune(text)), catalog) || state.visible || state.count != 0 {
		t.Fatal("catalog-only change must not auto-open a hidden popup")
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
