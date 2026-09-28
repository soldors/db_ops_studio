package sql_query

import "strings"

// filterSchemaRows keeps matching nodes and the ancestors needed to explain
// their location. A non-empty filter searches every already loaded branch,
// even when the branch is collapsed, which makes the search feel immediate
// without changing the lazy-loading contract of the object browser.
func filterSchemaRows(root *SchemaNode, query string) []schemaRow {
	if root == nil {
		return nil
	}
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return flattenExpandedSchema(root)
	}

	rows := make([]schemaRow, 0, 32)
	var appendBranch func(n *SchemaNode, depth int, path string)
	appendBranch = func(n *SchemaNode, depth int, path string) {
		if n == nil {
			return
		}
		for _, child := range n.Children {
			childPath := path + "/" + schemaPathSegment(child)
			if !branchMatches(child, query) {
				continue
			}
			rows = append(rows, schemaRow{node: child, depth: depth, path: childPath})
			appendBranch(child, depth+1, childPath)
		}
	}
	appendBranch(root, 0, "root")
	return rows
}

func branchMatches(n *SchemaNode, query string) bool {
	if n == nil {
		return false
	}
	// 服务端搜索的命中行直接算命中：名字匹配是**服务器**判的（PG 的 ILIKE／其余三家的
	// LOWER() 都把大小写折过），再拿 Contains 判一次会把"服务端找到了、客户端又滤掉"
	// 造出来（§6.21.17 的口径）。
	if n.NameMatch {
		return true
	}
	if strings.Contains(strings.ToLower(n.Name), query) || strings.Contains(strings.ToLower(n.NodeType), query) {
		return true
	}
	for _, child := range n.Children {
		if branchMatches(child, query) {
			return true
		}
	}
	return false
}

func flattenExpandedSchema(root *SchemaNode) []schemaRow {
	if root == nil {
		return nil
	}
	return flattenSchemaChildren(root, 0, "root")
}

// flattenSchemaChildren returns the visible rows below node. Keeping this
// branch-local makes expand/collapse updates cheap when the object browser
// contains thousands of tables or views.
func flattenSchemaChildren(node *SchemaNode, depth int, path string) []schemaRow {
	rows := make([]schemaRow, 0, len(node.Children))
	var walk func(n *SchemaNode, depth int, path string)
	walk = func(n *SchemaNode, depth int, path string) {
		if n == nil {
			return
		}
		for _, child := range n.Children {
			childPath := path + "/" + schemaPathSegment(child)
			rows = append(rows, schemaRow{node: child, depth: depth, path: childPath})
			if schemaNodeHasChildren(child) && child.Expanded {
				walk(child, depth+1, childPath)
			}
		}
	}
	walk(node, depth, path)
	return rows
}
