package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
)

// 对象树分类文件夹的分页（§6.21.17 第一件）。
//
// 为什么是"先取一页，末尾给一行『加载更多…』"而不是"翻页/页码"：树是**懒加载 + 原地刷新**
// 的（D5 那套），页码会让"已展开的子节点"在翻页时整批消失。追加语义保住用户已经展开的东西。
//
// 单页 200 行：与四期后面"服务端搜索命中上限 500"同属一组手感参数（§6.21.18 ⑤），
// 但**不是同一格常量**——这一个是取数窗口，那一个是结果集上限。

// schemaPageDefaultLimit 是「对象树每次加载」**没设置过**时的档位：0 ＝ 全部（不分页）。
//
// 这一格曾经是 200（§6.21.22 那一刀），后来按用户口径改成默认「全部」（§6.25）：
// 分页只是可选降压，默认要与"点开就看到全部"的直觉一致。真正的档位在
// `config.AppSettings.SchemaPageLimit`，由设置页下发（`View.SetSchemaPageLimit`）。
const schemaPageDefaultLimit = config.SchemaPageLimitUnlimited

// schemaPage 是一次取数的窗口。Limit==0 表示**不分页**（一次全取，老行为）：
// 低版本服务器（能力表 capLoadMore 为假）与"函数/过程"这类小目录都走这一档。
//
// NamePattern 是**服务端名字搜索**（§6.21.17 第二件）那一档：非空时装载器在 WHERE 里追加
// 名字匹配条件，只回命中行。它必须是**已经拼好的 LIKE 模式**（两端带 `%`、通配符已转义，
// 见 schema_search.go 的 schemaSearchPattern），不是用户原话。
type schemaPage struct {
	Offset      int
	Limit       int
	NamePattern string
}

func (p schemaPage) active() bool { return p.Limit > 0 }

// probe 交回「多取一行」的窗口：判定"还有没有下一页"靠的是多取的那一行，
// 而不是再发一条 COUNT（见 trimSchemaPage）。**每个装载器都要用它**——
// 把 page 原样交给 pageClause 的写法查得回来的永远只有第一页。
// 不分页（Limit==0）时原样返回：那一档要的就是全量。
func (p schemaPage) probe() schemaPage {
	if p.Limit > 0 {
		p.Limit++
	}
	return p
}

// pageClause 交回某家要追加到 `ORDER BY …` 之后的片段与它要绑的参数。
// firstArg 是**下一个可用占位符编号**（MSSQL/Oracle/PG 用；MySQL 的 `?` 不需要编号）。
//
// 四家的写法各不相同，且都**按位置绑值**：
//
//	MSSQL  OFFSET @pN ROWS FETCH NEXT @pM ROWS ONLY   （SQL Server 2012+）
//	Oracle OFFSET :N ROWS FETCH NEXT :M ROWS ONLY     （12c+）
//	MySQL  LIMIT ?, ?                                 （offset 在前）
//	PG     LIMIT $N OFFSET $M
func pageClause(typ config.ProfileType, p schemaPage, firstArg int) (string, []interface{}) {
	if !p.active() {
		return "", nil
	}
	switch typ {
	case config.ProfileMSSQL:
		return fmt.Sprintf(" OFFSET @p%d ROWS FETCH NEXT @p%d ROWS ONLY", firstArg, firstArg+1),
			[]interface{}{p.Offset, p.Limit}
	case config.ProfileOracle:
		return fmt.Sprintf(" OFFSET :%d ROWS FETCH NEXT :%d ROWS ONLY", firstArg, firstArg+1),
			[]interface{}{p.Offset, p.Limit}
	case config.ProfileMySQL:
		return " LIMIT ?, ?", []interface{}{p.Offset, p.Limit}
	case config.ProfilePostgres:
		return fmt.Sprintf(" LIMIT $%d OFFSET $%d", firstArg, firstArg+1),
			[]interface{}{p.Limit, p.Offset}
	default:
		return "", nil
	}
}

// trimSchemaPage 把"多取一行"的探测结果收成正式结果：多出来的那一行不显示，只用来
// 判断**还有没有下一页**（SQL 里多取一行比再发一条 COUNT 便宜，也不依赖窗口函数——
// MySQL 5.7 没有窗口函数，`COUNT(*) OVER ()` 在那里会直接报语法错）。
func trimSchemaPage(children []*SchemaNode, p schemaPage) ([]*SchemaNode, bool) {
	if !p.active() || len(children) <= p.Limit {
		return children, false
	}
	return children[:p.Limit], true
}

// isSchemaCategoryNode 报告某个 NodeType 是不是"分类文件夹"（四档，见 §6.21.1）。
func isSchemaCategoryNode(nodeType string) bool {
	switch nodeType {
	case "tables", "views", "functions", "procedures", "triggers", "sequences":
		return true
	}
	return false
}

// loadCategoryPageFor 是四个分类文件夹**唯一**的装载入口（初次展开与「加载更多」共用）。
//
// 它按方言 + NodeType 派到对应的目录查询，并把分页窗口交给它。这样"分类→装载器"的
// 映射只有一处：初次展开在 loadNodeChildrenData 里也走这里，两处不可能各查各的。
func (v *View) loadCategoryPageFor(ctx context.Context, db *sql.DB, node *SchemaNode,
	p *config.ConnectionProfile, page schemaPage) ([]*SchemaNode, bool, error) {
	if p == nil {
		return nil, false, fmt.Errorf("数据库连接无效")
	}
	var (
		children []*SchemaNode
		err      error
	)
	switch p.Type {
	case config.ProfileMSSQL:
		switch node.NodeType {
		case "tables":
			children, err = loadMSSQLTablesPage(ctx, db, node, page)
		case "views":
			children, err = loadMSSQLViewsPage(ctx, db, node, page)
		case "functions":
			children, err = loadMSSQLFunctionsPage(ctx, db, node, page)
		case "procedures":
			children, err = loadMSSQLProceduresPage(ctx, db, node, page)
		case "triggers":
			children, err = loadMSSQLTriggersPage(ctx, db, node, page)
		case "sequences":
			children, err = loadMSSQLSequencesPage(ctx, db, node, page)
		}
	case config.ProfileOracle:
		switch node.NodeType {
		case "tables":
			children, err = loadOracleTablesPage(ctx, db, node, page)
		case "views":
			children, err = loadOracleViewsPage(ctx, db, node, page)
		case "functions":
			children, err = loadOracleFunctionsPage(ctx, db, node, page)
		case "procedures":
			children, err = loadOracleProceduresPage(ctx, db, node, page)
		case "triggers":
			children, err = loadOracleTriggersPage(ctx, db, node, page)
		case "sequences":
			children, err = loadOracleSequencesPage(ctx, db, node, page)
		}
	case config.ProfileMySQL:
		switch node.NodeType {
		case "tables":
			children, err = loadMySQLTablesPage(ctx, db, node, page)
		case "views":
			children, err = loadMySQLViewsPage(ctx, db, node, page)
		case "functions":
			children, err = loadMySQLFunctionsPage(ctx, db, node, page)
		case "procedures":
			children, err = loadMySQLProceduresPage(ctx, db, node, page)
		case "triggers":
			children, err = loadMySQLTriggersPage(ctx, db, node, page)
			// MySQL 没有序列：连 case 都不给（目录也不画，见 categoryNodes）。
		}
	case config.ProfilePostgres:
		switch node.NodeType {
		case "tables":
			children, err = loadPostgresTablesFor(ctx, db, node, page)
		case "views":
			children, err = loadPostgresViewsFor(ctx, db, node, page)
		case "functions":
			children, err = loadPostgresRoutinesFor(ctx, db, node, false, v.serverMajorFor(p), page)
		case "procedures":
			children, err = loadPostgresRoutinesFor(ctx, db, node, true, v.serverMajorFor(p), page)
		case "triggers":
			children, err = loadPostgresTriggersFor(ctx, db, node, page)
		case "sequences":
			children, err = loadPostgresSequencesFor(ctx, db, node, page)
		}
	}
	if err != nil {
		return nil, false, err
	}
	if children == nil {
		return nil, false, fmt.Errorf("不支持展开 %s 节点", node.NodeType)
	}
	trimmed, hasMore := trimSchemaPage(children, page)
	if page.NamePattern != "" {
		// 命中行由**服务端**判定的（大小写可能与我们不一样），客户端那层名字过滤
		// 不许再判一次（§6.21.17 的口径：否则会出现"服务端找到了、客户端又滤掉"）。
		markSchemaSearchMatches(trimmed)
	}
	return trimmed, hasMore, nil
}

// schemaFirstPage 是初次展开时的窗口：**档位没设成「全部」**且能力表说这台服务器支持
// 分页就取一页，否则一次全取。两个"否则"是不同的（档位为全部是用户选的、能力表为假是
// 服务器不支持），但取数形态相同——都是 `schemaPage{}`。
func (v *View) schemaFirstPage(p *config.ConnectionProfile) schemaPage {
	if p == nil {
		return schemaPage{}
	}
	limit := v.schemaPageLimit()
	if limit <= 0 {
		return schemaPage{}
	}
	if capabilityFor(v.serverInfo(p), capLoadMore) {
		return schemaPage{Limit: limit}
	}
	return schemaPage{}
}

// schemaMorePage 是「加载更多…」那一次点击的窗口：从已加载条数继续取一页。
// 档位为「全部」时交回不分页——调用方（startSchemaLoadMore）按"没有下一页"处理，
// 而那正是它该做的：默认档下本来就没有「加载更多」这一行。
func (v *View) schemaMorePage(p *config.ConnectionProfile, loaded int) schemaPage {
	if p == nil {
		return schemaPage{}
	}
	limit := v.schemaPageLimit()
	if limit <= 0 {
		return schemaPage{}
	}
	if capabilityFor(v.serverInfo(p), capLoadMore) {
		return schemaPage{Offset: loaded, Limit: limit}
	}
	return schemaPage{}
}

// schemaPageLimit 是一页取多少条（0 ＝ 全部）。字段由设置页经
// `View.SetSchemaPageLimit` 下发，`NewView` 里从偏好初始化；零值 View（闸门直接构造）
// 也是 0 ⇒ 与默认档一致——两边不可能各说一套。
func (v *View) schemaPageLimit() int { return v.schemaPageLimitValue }

// SetSchemaPageLimit 应用「对象树每次加载」的档位（0 ＝ 全部，负值当全部）。
//
// 两条口径（§6.25）：
//  1. 只对**之后**的展开生效——已经装过一页的分类不重取；
//  2. 但那些"只装了一页"的分类（`Loaded && HasMore`）要**退回未加载**：不处理的话，
//     从 200 改成「全部」之后它们还挂着「加载更多」，点它会落到"该服务器不支持分页"
//     那句假话上（档位为全部时 `page.active()` 为假）。
//
// 跑在 UI 线程（设置页回调那条路），所以直接改树、直接作废行表。
func (v *View) SetSchemaPageLimit(limit int) {
	if limit < 0 {
		limit = 0
	}
	if v.schemaPageLimitValue == limit {
		return
	}
	v.schemaPageLimitValue = limit
	v.dropPartialPagedBranches()
}

// dropPartialPagedBranches 把「只装了一页」的分类退回未加载（改档时用）。
// 完整加载过的分类不动：它们与档位无关，退了反而要用户重新展开。
func (v *View) dropPartialPagedBranches() {
	dropped := 0
	var walk func(*SchemaNode)
	walk = func(node *SchemaNode) {
		if node == nil {
			return
		}
		for _, child := range node.Children {
			if child == nil {
				continue
			}
			if isSchemaCategoryNode(child.NodeType) && child.Loaded && child.HasMore {
				child.Children = nil
				child.Loaded = false
				child.Expanded = false
				child.Count = 0
				child.Total = 0
				child.HasMore = false
				dropped++
				continue
			}
			walk(child)
		}
	}
	walk(v.schemaRoot)
	if dropped == 0 {
		return
	}
	v.invalidateSchemaRows()
	diagnostics.Schemaf("page.limit_reset dropped=%d limit=%d", dropped, v.schemaPageLimitValue)
}

// schemaNodeMore 是「加载更多…」那一行的 NodeType。它是个**虚拟行**：不是
// 数据库里的对象（不进 Count、不参与补全实体、右键菜单也只给「复制名称」）。
const schemaNodeMore = "more"

// schemaNodeMoreName 是那一行的显示名，也是它在行路径里的那一段。
const schemaNodeMoreName = "加载更多…"

// withSchemaMoreRow 按 hasMore 决定要不要在末尾挂那一行。**每次**重建（不是原地追加）：
// 翻到最后一页时这一行要能被去掉，而"原地追加"的写法会把它留在树上。
//
// 重建的第一件事是滤掉传进来的旧「加载更多…」行：调用方常常直接把 folder.Children
// 原样递过来（追加语义里它就带着上一次那一行）。不滤的话每翻一页多挂一行，
// 翻到头也去不掉。
func withSchemaMoreRow(folder *SchemaNode, children []*SchemaNode, hasMore bool) []*SchemaNode {
	out := make([]*SchemaNode, 0, len(children)+1)
	for _, child := range children {
		if child == nil || child.NodeType == schemaNodeMore {
			continue
		}
		out = append(out, child)
	}
	if !hasMore || folder == nil {
		return out
	}
	// 「还有 N 条未加载」只有数出总数时才写（口径 ⑤）：数不到就维持原来那一句，
	// 不写"还有若干条"这种没有数字的话——用户据此判断值不值得翻页，数字才是内容。
	desc := fmt.Sprintf("已加载 %d 条", len(out))
	if folder.Total > len(out) {
		desc += fmt.Sprintf("，还有 %d 条未加载", folder.Total-len(out))
	}
	return append(out, &SchemaNode{
		Name: schemaNodeMoreName, Kind: SchemaFolder, NodeType: schemaNodeMore,
		Payload: folder.Payload, Database: folder.Database, Schema: folder.Schema,
		Connection: folder.Connection,
		Desc:       desc,
	})
}

// schemaNodeByRowPath 按**行路径**找节点。行路径是渲染与点击用的那套口径
// （`root/连接/库/表`，由 flattenSchemaChildren + schemaPathSegment 拼出来），
// 而 schemaNodeAtPath 服务的是刷新那一套（前导斜杠、不含 `root` 段）——两者
// 只差前缀，但拿后者查行路径会一条都查不到（§6.21.17 的「加载更多…」就踩过）。
func schemaNodeByRowPath(root *SchemaNode, want string) *SchemaNode {
	if root == nil || want == "" {
		return nil
	}
	key := normalizeSchemaPath(want)
	var walk func(n *SchemaNode, path string) *SchemaNode
	walk = func(n *SchemaNode, path string) *SchemaNode {
		if n == nil {
			return nil
		}
		for _, child := range n.Children {
			childPath := path + "/" + schemaPathSegment(child)
			if normalizeSchemaPath(childPath) == key {
				return child
			}
			if found := walk(child, childPath); found != nil {
				return found
			}
		}
		return nil
	}
	return walk(root, "root")
}

// countSchemaObjects 数一个分类文件夹里**真正的对象**（把「加载更多…」那行排除掉）。
// 它是下一页的 offset：多算一行会让每一页都跳过一条。
func countSchemaObjects(folder *SchemaNode) int {
	if folder == nil {
		return 0
	}
	n := 0
	for _, child := range folder.Children {
		if child == nil || child.NodeType == schemaNodeMore {
			continue
		}
		n++
	}
	return n
}

// startSchemaLoadMore 是「加载更多…」那一行的点击：从已加载条数继续取一页，
// **追加**到同一个文件夹下（不重载整层，用户已经展开的子节点一个都不动）。
//
// 与 startLoadNode 的差别只在两处：offset 从 countSchemaObjects 来、结果是 append
// 而不是替换。其余（取连接、代际校验、回投）照抄那条链路，不另立一套。
func (v *View) startSchemaLoadMore(folder *SchemaNode, folderPath string) {
	if folder == nil || !folder.HasMore || v.loading[folderPath] {
		return
	}
	p := v.profileByName(folder.Connection)
	if p == nil {
		p = v.selectedProfile()
	}
	if p == nil {
		return
	}
	offset := countSchemaObjects(folder)
	page := v.schemaMorePage(p, offset)
	if !page.active() {
		// 能力表说这台服务器不能分页（或探测成"未知"）：那就没有下一页可翻，
		// 把那一行收掉，别让用户点了没反应。
		folder.HasMore = false
		folder.Total = 0
		folder.Children = withSchemaMoreRow(folder, folder.Children, false)
		v.invalidateSchemaRows()
		v.setStatus("该服务器不支持分页加载")
		return
	}
	profile := *p
	root := v.schemaRoot
	epoch := v.schemaLoadEpoch
	if v.loading == nil {
		v.loading = make(map[string]bool)
	}
	if v.loadingEpoch == nil {
		v.loadingEpoch = make(map[string]uint64)
	}
	v.loading[folderPath] = true
	v.loadingEpoch[folderPath] = epoch
	diagnostics.Schemaf("page.more.begin path=%q type=%s offset=%d limit=%d", folderPath, folder.NodeType, page.Offset, page.Limit)

	go func() {
		ctx, cancel := context.WithTimeout(v.lifecycleContext(), 20*time.Second)
		defer cancel()
		db, release, err := v.metadataDBFor(ctx, &profile, folder.Database)
		defer release()
		var (
			children []*SchemaNode
			hasMore  bool
		)
		if err == nil {
			children, hasMore, err = v.loadCategoryPageFor(ctx, db, folder, &profile, page)
		}
		v.enqueueLoadResult(func() {
			if epoch != v.schemaLoadEpoch || root != v.schemaRoot {
				v.clearSchemaLoading(folderPath, epoch)
				return
			}
			v.clearSchemaLoading(folderPath, epoch)
			if err != nil {
				v.setStatus("加载更多失败: " + err.Error())
				return
			}
			assignSchemaConnection(children, folder.Connection)
			merged := append(append([]*SchemaNode(nil), folder.Children...), children...)
			folder.HasMore = hasMore
			if !hasMore {
				// 翻到头了就把总数收回：这一档的不变量是「Total 只在还有更多时才有意义」。
				// 留着不清，渲染那两层现在虽然读不到它，改天加一句"共 N 条"就会读到过期值。
				folder.Total = 0
			}
			folder.Children = withSchemaMoreRow(folder, merged, hasMore)
			folder.Loaded = true
			folder.Count = countSchemaObjects(folder)
			// 只是多了几行：原地重建行表就够，不重挂加载指示（那一层本来就加载完了）。
			v.invalidateSchemaRows()
			diagnostics.Schemaf("page.more.done path=%q type=%s added=%d loaded=%d has_more=%t", folderPath, folder.NodeType, len(children), folder.Count, hasMore)
		})
	}()
}
