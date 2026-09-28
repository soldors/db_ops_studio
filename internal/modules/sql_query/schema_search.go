package sql_query

import (
	"context"
	"fmt"
	"strings"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
)

// 对象树搜索的第二件：把「按名字匹配」下推到服务端（§6.21.17）。
//
// 今天那条路是反过来的：搜索框一有字就沿树把**所有**可加载分支整枝取回来，再在客户端用
// `strings.Contains` 过滤（schema_filter.go）。代价是"为了找一个名字把几千个名字都搬回来"，
// 而赢面也有限——没加载过的那一支本来就取不回来。下推之后每次只回命中行。
//
// 三条口径：
//   - **只搜名字**，不搜定义（搜定义要全表扫，§6.21.17 已明确不做）；
//   - **大小写不敏感**：PG 用 `ILIKE`，另外三家的默认敏感性依库/实例配置而定（MySQL 与 MSSQL
//     看 collation、Oracle 默认敏感）⇒ 那三家统一写 `LOWER(列) LIKE LOWER(值)`，把语义钉在
//     语句里，而不是钉在"那台服务器碰巧怎么配的"上；
//   - **通配符按字面量**：用户输入的 `%`/`_` 不当通配符（名字里 `_` 是常态，`ICD10_CODE`
//     若当通配符会静默多出一堆 `ICD10XCODE`）。转义字符取 `!`——不用反斜杠是因为它在
//     MySQL 的字符串字面量里还要再翻一倍（且随 `NO_BACKSLASH_ESCAPES` 变义），四家都能认 `ESCAPE '!'`。

// schemaSearchHitLimit 是服务端搜索的命中上限（§6.21.18 ⑤ 拍板）。它与分页的单页 200
// **不是同一格常量**：一个是结果集上限（代价），一个是取数窗口（手感）。超限那一档
// 多取一行判出来（trimSchemaPage），状态栏说"只显示前 N 条"。
const schemaSearchHitLimit = 500

// schemaSearchEscape 是 LIKE 的转义字符。四家的 `ESCAPE` 子句都认它，且它本身不是任何
// 一家的字符串字面量转义符。
const schemaSearchEscape = "!"

// schemaSearchPattern 把用户输入拼成"包含匹配"的 LIKE 模式：两端加 `%`，
// 并把 `!`、`%`、`_` 三个字符按字面量转义。空串交回空串（调用方据此判断"这一档不发查询"）。
func schemaSearchPattern(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	escaped := strings.NewReplacer(
		schemaSearchEscape, schemaSearchEscape+schemaSearchEscape,
		"%", schemaSearchEscape+"%",
		"_", schemaSearchEscape+"_",
	).Replace(trimmed)
	return "%" + escaped + "%"
}

// nameSearchCondition 交回某个装载器要追加到 WHERE 里的**条件本身**（不带 `AND`/`WHERE`
// 前缀——有的装载器可能一个 WHERE 都还没有）以及它要绑的值。firstArg 是下一个可用占位符编号。
//
// column 是该家目录里"对象名"那一列（各装载器自报，例如 T-SQL 是 `t.name`、PG 是 `c.relname`）。
func nameSearchCondition(typ config.ProfileType, column, pattern string, firstArg int) (string, []interface{}) {
	if pattern == "" {
		return "", nil
	}
	switch typ {
	case config.ProfileMSSQL:
		return fmt.Sprintf("LOWER(%s) LIKE LOWER(@p%d) ESCAPE '%s'", column, firstArg, schemaSearchEscape), []interface{}{pattern}
	case config.ProfileOracle:
		return fmt.Sprintf("LOWER(%s) LIKE LOWER(:%d) ESCAPE '%s'", column, firstArg, schemaSearchEscape), []interface{}{pattern}
	case config.ProfileMySQL:
		// MySQL 的 `?` 不带编号：位置由它在 args 里的次序决定。
		return fmt.Sprintf("LOWER(%s) LIKE LOWER(?) ESCAPE '%s'", column, schemaSearchEscape), []interface{}{pattern}
	case config.ProfilePostgres:
		// PG 的 ILIKE 天生大小写不敏感，不必套 LOWER()。
		return fmt.Sprintf("%s ILIKE $%d ESCAPE '%s'", column, firstArg, schemaSearchEscape), []interface{}{pattern}
	}
	return "", nil
}

// schemaSearchPage 是"服务端名字搜索"要的那一页：不翻页（offset 0）、上限就是命中上限，
// 并且带上名字条件。多取一行（page.probe 在装载器里照旧生效）用来判"是否已经截断"。
func schemaSearchPage(query string) schemaPage {
	return schemaPage{NamePattern: schemaSearchPattern(query), Limit: schemaSearchHitLimit}
}

// appendNameSearch 把名字条件追加进**已经有 WHERE 的**装载器语句，并返回新的 SQL 与绑定值。
// 那些装载器的 WHERE 一定存在（`OWNER = :1`、`TABLE_SCHEMA = ?` 这类），所以只追加 ` AND …`。
// 两个 MSSQL 装载器（表／视图）的 WHERE 是可选的（schema 为空时没有），它们自己判 WHERE/AND，
// 不套这颗 helper。
func appendNameSearch(typ config.ProfileType, query, column, pattern string, args []interface{}) (string, []interface{}) {
	cond, nameArgs := nameSearchCondition(typ, column, pattern, len(args)+1)
	if cond == "" {
		return query, args
	}
	return query + " AND " + cond, append(args, nameArgs...)
}

// clipSearchUpdates 把一批命中按**总数**上限再裁一次，并交回"是否发生过截断"。
//
// 为什么单条查询的上限不够：树是按 schema 分叉的，四个分类 × 很多个 schema，每一路都能
// 各自回满 500 条。上限是"一次搜索最多显示多少条命中"（§6.21.18 ⑤ 拍的 500），所以要在
// 合并处按总数裁。超出之后的路不再挂（`continue`）：留一个"展开着但没有孩子"的空文件夹
// 比不挂它更难看。
//
// 纯函数：闸门直接喂假 update，不碰树也不碰库。
func clipSearchUpdates(updates []schemaSearchUpdate, limit int, truncated bool) ([]schemaSearchUpdate, bool) {
	if limit <= 0 {
		return updates, truncated
	}
	out := make([]schemaSearchUpdate, 0, len(updates))
	shown := 0
	for _, update := range updates {
		if shown >= limit {
			truncated = true
			continue
		}
		if shown+len(update.children) > limit {
			update.children = update.children[:limit-shown]
			truncated = true
		}
		shown += len(update.children)
		out = append(out, update)
	}
	return out, truncated
}

// markSchemaSearchMatches 给一批**刚建出来**的命中行打标（跑在加载协程里，只碰本协程
// 私有的节点）。打了标的行在客户端过滤那一层直接算命中，不再按名字比对。
func markSchemaSearchMatches(children []*SchemaNode) {
	for _, child := range children {
		if child != nil {
			child.NameMatch = true
		}
	}
}

// searchRoundLoader 是搜索那一轮的取数回调（生产那一份）：分类按带名字条件的页取，
// 容器整份取；撞上单条查询的上限时把 truncated 立起来。
//
// 抽成方法是为了让"范围谓词进没进下探"能被端到端验到：闸门可以把
// `View.schemaSearchLoadOverride` 换成计数器，而 `collectSchemaSearchUpdates(ctx, targets,
// load, scope.allows)` 那一句在别人手里——注入替不掉范围（§6.21.24 的闸门口径）。
func (v *View) searchRoundLoader(page schemaPage, truncated *bool) schemaSearchLoader {
	return func(ctx context.Context, node *SchemaNode, profile *config.ConnectionProfile) ([]*SchemaNode, bool) {
		children, hasMore, err := v.loadNodeChildrenData(ctx, node, profile, page)
		if err != nil {
			return nil, false
		}
		if hasMore {
			*truncated = true
		}
		assignSchemaConnection(children, profile.Name)
		return children, true
	}
}

// dropSearchBranches 把「上一轮搜索动过的分支」退回未加载态（UI 线程调用）。两类：
//
//   - `SearchFilled` 的分类：里面只有命中行 ⇒ 不退的话，用户清掉搜索框看到的是一个
//     "加载完了但只有几条"的表分类，而且再展开也不会补（Loaded 为真就不重取）；
//   - `SearchOnly` 的容器（库／schema）：孩子是真的，但那是搜索顺手物化的、用户没摊开过
//     ⇒ 不退的话，搜一次整条层级就摊在树上。
//
// `Expanded` 也要一起复位：留下的"展开着但没有孩子"的文件夹要点两下才恢复加载。
// 用户在树上手动点过的容器不算（`toggleSchemaNode` 会撤掉 `SearchOnly`）。
func (v *View) dropSearchBranches() {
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
			if child.SearchFilled || child.SearchOnly {
				child.Children = nil
				child.Loaded = false
				child.Expanded = false
				child.Count = 0
				child.SearchFilled = false
				child.SearchOnly = false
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
	diagnostics.Schemaf("search.drop_branches dropped=%d", dropped)
}
