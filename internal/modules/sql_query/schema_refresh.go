package sql_query

import (
	"regexp"
	"strings"

	"db_ops_studio/internal/diagnostics"
)

// 本文件是对象浏览器「原地刷新」的实现与它的纯逻辑。
//
// 旧实现（2026-09-23 之前）把 schemaRoot 整个换成连接列表，用户刷一次就要从连接
// 一路点回目标表——四五个层级、每次都要找。现在的语义是：
//
//  1. 记下刷新前**哪些分支是展开的**（按路径）；
//  2. 重建连接列表（这样新增/删除的资产立刻反映出来）并把树标回未加载；
//  3. 按记录下来的路径**逐层**把展开状态恢复回来。
//
// 逐层是必须的：父节点的子节点在加载完成时被整体替换，只有那一刻下一层的节点
// 指针才有效，所以恢复动作挂在每次加载完成的回调里（resumeSchemaReexpand）。

// schemaFolderCountSuffix 匹配分类文件夹名尾部的计数，如 `表 (Tables - 12)`。
//
// 文件夹名里带计数（schema_tree.go 的 AddTable/AddView 每次都会重写 Name），
// 于是「刷新前后同一条路径」在字符串上并不相等。归一化把计数去掉再比，
// 刷新后表数从 12 变 13 也仍然认得出是用户原来展开的那一支。
var schemaFolderCountSuffix = regexp.MustCompile(` \([^()]* - \d+\)$`)

// normalizeSchemaPath 把路径里每一段的文件夹计数去掉，用于刷新前后的路径比对。
// 只影响比对，不影响任何真实路径（v.loading、replaceSchemaNodeRows 用的仍是原名）。
func normalizeSchemaPath(path string) string {
	if path == "" {
		return ""
	}
	segs := strings.Split(path, "/")
	for i, s := range segs {
		segs[i] = schemaFolderCountSuffix.ReplaceAllString(s, "")
	}
	return strings.Join(segs, "/")
}

// schemaPathParent 返回父路径；根下面的第一层返回 ""（根）。
func schemaPathParent(path string) string {
	idx := strings.LastIndex(path, "/")
	if idx <= 0 {
		return ""
	}
	return path[:idx]
}

// collectExpandedSchemaPaths 收集「界面上真正展开可见」的节点路径，供刷新后恢复。
//
// 只沿展开中的分支往下走：父节点没展开时，它下面的展开标记在界面上不可见，
// 把它们也拉回来只会白花元数据查询（一次 5s 超时），而且用户看不到任何变化。
//
// 返回的是集合（map 无序）；「逐层」不靠这里的顺序，而是靠 resumeSchemaReexpand
// 挂在每次加载完成的回调上——见本文件开头的说明。
func collectExpandedSchemaPaths(root *SchemaNode) map[string]struct{} {
	paths := map[string]struct{}{}
	var walk func(n *SchemaNode, path string)
	walk = func(n *SchemaNode, path string) {
		if n == nil {
			return
		}
		for _, child := range n.Children {
			if !child.Expanded {
				continue
			}
			childPath := path + "/" + child.Name
			paths[childPath] = struct{}{}
			walk(child, childPath)
		}
	}
	walk(root, "")
	return paths
}

// schemaNodeAtPath 按路径找节点，同时返回该节点的**真实路径**。
//
// 比对用归一化路径（见 normalizeSchemaPath），返回的是真实路径 —— 调用方要拿它
// 去 v.loading 登记、去 replaceSchemaNodeRows 匹配行，两者用的都是带计数的原名。
func schemaNodeAtPath(root *SchemaNode, want string) (*SchemaNode, string) {
	if root == nil || want == "" {
		return nil, ""
	}
	key := normalizeSchemaPath(want)
	var walk func(n *SchemaNode, path string) (*SchemaNode, string)
	walk = func(n *SchemaNode, path string) (*SchemaNode, string) {
		if n == nil {
			return nil, ""
		}
		for _, child := range n.Children {
			childPath := path + "/" + child.Name
			if normalizeSchemaPath(childPath) == key {
				return child, childPath
			}
			if node, realPath := walk(child, childPath); node != nil {
				return node, realPath
			}
		}
		return nil, ""
	}
	return walk(root, "")
}

// startRefresh 原地刷新对象树（按钮的唯一入口）。
func (v *View) startRefresh() {
	if v.refreshing {
		return
	}
	// Invalidate every expansion callback before replacing the root. A stale
	// callback must not delete loading state belonging to the new tree.
	v.schemaLoadEpoch++
	// 关掉元数据连接池：不关的话刷新读到的还是旧连接上的会话状态与元数据缓存，
	// 等于没刷。旧实现也这么做。
	v.closeSchemaDBs()
	// 先记下展开状态，再重建连接列表（新增/删除的资产要立刻反映出来）。
	v.reexpand = collectExpandedSchemaPaths(v.schemaRoot)
	v.schemaRoot = v.newConnectionSchemaRoot()
	v.invalidateSchemaRows()
	v.syncDatabaseOptions()
	for path := range v.loading {
		delete(v.loading, path)
	}
	for path := range v.loadingEpoch {
		delete(v.loadingEpoch, path)
	}
	// A search worker also belongs to the old tree. Let the next frame start a
	// fresh search against the replacement root.
	// 这里作废的是**两轮**：pending 那一档还没发出去，在途那一档已经发出去的查询还在跑。
	v.schemaSearchBumpGeneration()
	v.schemaSearchLast = ""
	v.schemaSearchPending = false
	v.schemaSearchLoading = false
	// refreshing 现在是**异步**的：逐层恢复期间一直为真，树右上角的加载指示
	// （view.go 里 `v.refreshing || len(v.loading) > 0`）因此能覆盖层与层之间的空档。
	v.refreshing = true
	v.resumeSchemaReexpand()
}

// resumeSchemaReexpand 把「刷新前展开过」的路径继续往下拉一层。
//
// 每次分支加载完成后调用：父节点刚把子节点整体换掉，此刻才找得到下一层的节点。
// 找不到的路径只在**父分支已加载**时才判定为「对象没了」并丢弃——否则会把
// 还没来得及重建的深层分支误删。
func (v *View) resumeSchemaReexpand() {
	for path := range v.reexpand {
		node, realPath := schemaNodeAtPath(v.schemaRoot, path)
		if node == nil {
			if parent, _ := schemaNodeAtPath(v.schemaRoot, schemaPathParent(path)); parent != nil && parent.Loaded {
				delete(v.reexpand, path)
			}
			continue
		}
		if node.Loaded {
			delete(v.reexpand, path)
			continue
		}
		if v.loading[realPath] {
			continue
		}
		v.startLoadNode(node, realPath)
		if !v.loading[realPath] {
			// 加载没起来（典型是这条连接已被删掉、profile 找不到）：放弃这一支，
			// 否则 refreshing 会永远悬着，加载指示再也回不去。
			delete(v.reexpand, path)
		}
	}
	// 终止条件：没有任何加载在飞，却还有找不到的路径——它们挂在已经不存在的分支下
	// （刷新期间资产被删、或上一层加载失败）。清干净，别让加载指示永远转下去。
	if v.refreshing && len(v.loading) == 0 {
		for path := range v.reexpand {
			if node, _ := schemaNodeAtPath(v.schemaRoot, path); node == nil {
				delete(v.reexpand, path)
			}
		}
	}
	if v.refreshing && len(v.reexpand) == 0 && len(v.loading) == 0 {
		v.refreshing = false
	}
}

// dropReexpandUnder 丢弃 path 自身及其子路径的恢复请求。
// 分支加载失败时调用：它下面的展开路径不可能再恢复，留着会让刷新状态悬住。
func (v *View) dropReexpandUnder(path string) {
	if path == "" {
		return
	}
	prefix := path + "/"
	for p := range v.reexpand {
		if p == path || strings.HasPrefix(p, prefix) {
			delete(v.reexpand, p)
		}
	}
}

// startNodeRefresh 刷新**单个节点这一层**（右键「刷新这一层」，§6.21.15 ③）。
//
// 与整树刷新（startRefresh）刻意有三处不同，各有理由：
//   - **不 bump `schemaLoadEpoch`**：那是"换根"用的作废信号。单节点刷新没换根，
//     在飞的兄弟加载的结果仍然要收（bump 一下会把它们全部丢掉）。
//   - **不关元数据连接池**：池按资产共享，关掉会把兄弟加载正在用的句柄一起关
//     （`sql.DB.Close` 之后在飞的查询直接报 "database is closed"）。代价是这一层
//     读的是同一条会话上的目录，而不是像整树刷新那样重连一次——四家的目录查询
//     都是即时读，这个差别记在 §6.21.28 的落地记录里。
//   - **不清 `v.loading`**：在飞的那几支不属于这次刷新，清了它们的结果就回投无门。
//
// 本层的子对象马上要被整体换掉，所以挂在它下面的展开恢复请求先一并丢弃
// （它们认的是旧的那些节点指针）。
func (v *View) startNodeRefresh(node *SchemaNode, path string) {
	if node == nil || path == "" || v.loading[path] {
		return
	}
	v.dropReexpandUnder(path)
	node.Loaded = false
	node.HasMore = false
	node.Count = 0
	node.Total = 0
	node.Children = nil
	node.Online = false
	node.Desc = ""
	// 刷新出来的是"完整这一层"，不再是搜索命中的子集：两个搜索标记就地清掉。
	// 不清的话，清空搜索框时这一支会被当成搜索残留整支丢掉——用户刚刷出来的东西
	// 一转眼又没了。
	node.SearchFilled = false
	node.SearchOnly = false
	v.invalidateSchemaRows()
	diagnostics.Schemaf("schema.refresh_layer path=%q type=%s", path, node.NodeType)
	v.startLoadNode(node, path)
}
