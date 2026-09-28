package sql_query

import "testing"

// schemaNodeFor 构造一个只填了遍历相关字段的树节点，够 collectSchemaSearchTargets 用。
func schemaNodeFor(nodeType string, loaded bool, children ...*SchemaNode) *SchemaNode {
	return &SchemaNode{NodeType: nodeType, Loaded: loaded, Children: children}
}

func TestSchemaSearchLoadableSet(t *testing.T) {
	for _, nt := range []string{"connection", "database", "schema", "tables", "views", "functions", "procedures"} {
		if !schemaSearchLoadable(nt) {
			t.Fatalf("%q 应判为可加载", nt)
		}
	}
	// 叶子对象类型（table/column/…）不在 loadNodeChildrenData 的分派里；
	// 把它们算成可加载会让快照去收根本取不出子节点的分支。
	for _, nt := range []string{"table", "column", "index", ""} {
		if schemaSearchLoadable(nt) {
			t.Fatalf("%q 不该判为可加载", nt)
		}
	}
}

// 快照选择必须与重构前那段内联 walk 逐字等价：沿「已加载」的容器按子节点顺序下探，
// 命中「可加载但未加载」的分支就收下并停止下探（它还没物化出子节点），命中不可加载
// 的节点则继续下探（其子节点为空则什么都不收）。这里同时钉住顺序，防止有人把遍历
// 改成别的次序而悄悄换了后台加载的优先级。
func TestCollectSchemaSearchTargetsSelectsUnloadedBranches(t *testing.T) {
	tablesNode := schemaNodeFor("tables", false)                    // 未加载可加载 → 收
	viewNode := schemaNodeFor("view", false)                        // 不可加载叶子 → 什么都不收
	viewsNode := schemaNodeFor("views", true, viewNode)             // 已加载 → 下探
	schemaY := schemaNodeFor("schema", true, tablesNode, viewsNode) // 已加载 → 下探
	schemaX := schemaNodeFor("schema", false)                       // 未加载可加载 → 收，且不下探
	columnNode := schemaNodeFor("column", false)                    // 不可加载 → 下探，子空
	leaf := schemaNodeFor("table", false, columnNode)               // 不可加载 → 下探
	dbA := schemaNodeFor("database", false)                         // 未加载可加载 → 收
	dbB := schemaNodeFor("database", true, schemaX, schemaY, leaf)  // 已加载 → 下探
	root := schemaNodeFor("connection", true, dbA, dbB)

	got := collectSchemaSearchTargets(root, schemaSearchScope{})

	want := []*SchemaNode{dbA, schemaX, tablesNode}
	if len(got) != len(want) {
		types := make([]string, 0, len(got))
		for _, n := range got {
			types = append(types, n.NodeType)
		}
		t.Fatalf("选中 %d 个分支 %v，想要 %d 个", len(got), types, len(want))
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("targets[%d] = %q(loaded=%t)，想要指向 %q(loaded=%t) 那个节点",
				i, got[i].NodeType, got[i].Loaded, w.NodeType, w.Loaded)
		}
	}
}
