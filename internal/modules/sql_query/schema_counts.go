package sql_query

import (
	"context"
	"database/sql"
	"fmt"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
)

// §6.28：分类文件夹的**总数**（「还有 N 条未加载」与右端的 `200/5000`）。
//
// 这一颗文件只放三样东西：取数出处（`schemaSource`）、"该不该数一次"的档位判断、
// 以及分发。二十三段 `FROM` 本体不在这里——它们紧挨自己的装载器（同一屏能
// 对着核），这里只留"谁都调同一颗"的那只手。
//
// 三条不许（§6.28 口径 ①），它们的共同代价都是同一件事：**总数与列表说的不是同一段
// SQL，界面就会说出"共 5000 条、已加载 200 条"而列表其实只有 26 条**：
//   - 不做文本替换（把页查询的投影换掉）：投影里有 `s.name + '.' + t.name`、
//     `pg_get_triggerdef(t.oid)` 这类表达式，替不干净；
//   - 不换另一张目录数（`sys.objects`／`ALL_OBJECTS`）：那些目录与各装载器的分流口径
//     不一致（触发器要 `parent_class = 1`、函数要 `type IN ('FN','IF','TF','FS','FT')`），
//     数出来必然对不上；
//   - 不在 COUNT 里重抄 WHERE：一抄就有两份真值，改一处漏一处。

// schemaSource 是某一类对象的**取数出处**：从 `FROM` 起、到 `ORDER BY` 之前
// （含该分类的固定过滤），以及它要绑的值。分页查询与总数查询共用这一段。
type schemaSource struct {
	from     string // `FROM …` 起、不含投影与 ORDER BY／分页片段
	args     []interface{}
	hasWhere bool // from 里是否已经有 WHERE（决定名字条件接 ` WHERE ` 还是 ` AND `）
}

// copy 交回一份**独立的** args 切片。共享切片头是这里唯一能写错的隐蔽处：`append(s.args, x)`
// 在容量够的时候直接写进原数组，于是"出处"里躺着的那份 args 会被名字条件污染，
// 下一次 COUNT 就多发一个绑定值、报"没有对应的参数"。
func (s schemaSource) copy() schemaSource {
	return schemaSource{from: s.from, args: append([]interface{}(nil), s.args...), hasWhere: s.hasWhere}
}

// named 把服务端名字条件接在出处后面，交回**完整语句尾**（仍不含投影与 `ORDER BY`）与绑定值。
//
// `WHERE`/`AND` 由 `hasWhere` 决定，而不是由调用方手判：两颗 MSSQL 装载器（表／视图）的
// schema 过滤是可选的，原先各判一次，判错一次就是"搜索时那一路永远语法错"。
func (s schemaSource) named(typ config.ProfileType, column, pattern string) (string, []interface{}) {
	cond, nameArgs := nameSearchCondition(typ, column, pattern, len(s.args)+1)
	out := s.copy()
	if cond == "" {
		return out.from, out.args
	}
	if s.hasWhere {
		return out.from + " AND " + cond, append(out.args, nameArgs...)
	}
	return out.from + " WHERE " + cond, append(out.args, nameArgs...)
}

// countQuery 交回与页查询**同一段出处**的总数查询：只换投影，不碰过滤。
func (s schemaSource) countQuery() (string, []interface{}) {
	out := s.copy()
	return "SELECT COUNT(*) " + out.from, out.args
}

// shouldCountCategory 决定这一这一次展开要不要额外数一次总数（§6.28 口径 ②）。
//
// 四个"不发"里最要紧的是第一个：默认档就是「全部」，一次全取时**根本不需要**总数，
// 而零额外查询是对现场承诺过的（§6.21.17 那条"默认档不许多发一条"）。另外三个：
// 翻第二页（总数已经缓在文件夹上）、搜索档（命中上限另有口径，与总数无关）、
// 未截断（这一页就是全部，"共 N 条"与"已加载 N 条"是同一句话）。
func shouldCountCategory(page schemaPage, hasMore bool) bool {
	return page.active() && page.Offset == 0 && page.NamePattern == "" && hasMore
}

// categorySource 是「方言 + NodeType → 取数出处」的唯一映射，形状与
// `loadCategoryPageFor` 的 switch 一一对应。两处必须一起改：只改分发口而出处不同步，
// 数出来的就是别的分类的总数。
//
// 交回 false 的两种情况：不是分类节点，或这一路压根不发查询（PG 10 及以前的「存储过程」
// 是真没有这个对象，不是读不到——数它也是 0 行，不如不发）。
func (v *View) categorySource(node *SchemaNode, p *config.ConnectionProfile) (schemaSource, bool) {
	if node == nil || p == nil || !isSchemaCategoryNode(node.NodeType) {
		return schemaSource{}, false
	}
	switch p.Type {
	case config.ProfileMSSQL:
		switch node.NodeType {
		case "tables":
			return mssqlTablesSource(node), true
		case "views":
			return mssqlViewsSource(node), true
		case "functions":
			return mssqlFunctionsSource(node), true
		case "procedures":
			return mssqlProceduresSource(node), true
		case "triggers":
			return mssqlTriggersSource(node), true
		case "sequences":
			return mssqlSequencesSource(node), true
		}
	case config.ProfileOracle:
		switch node.NodeType {
		case "tables":
			return oracleTablesSource(node), true
		case "views":
			return oracleViewsSource(node), true
		case "functions":
			return oracleFunctionsSource(node), true
		case "procedures":
			return oracleProceduresSource(node), true
		case "triggers":
			return oracleTriggersSource(node), true
		case "sequences":
			return oracleSequencesSource(node), true
		}
	case config.ProfileMySQL:
		switch node.NodeType {
		case "tables":
			return mysqlTablesSource(node), true
		case "views":
			return mysqlViewsSource(node), true
		case "functions":
			return mysqlFunctionsSource(node), true
		case "procedures":
			return mysqlProceduresSource(node), true
		case "triggers":
			return mysqlTriggersSource(node), true
		}
	case config.ProfilePostgres:
		switch node.NodeType {
		case "tables":
			return postgresRelationsSource(node, postgresRelationKindsTable), true
		case "views":
			return postgresRelationsSource(node, postgresRelationKindsView), true
		case "functions":
			return postgresRoutinesSource(node, false, v.serverMajorFor(p))
		case "procedures":
			return postgresRoutinesSource(node, true, v.serverMajorFor(p))
		case "triggers":
			return postgresTriggersSource(node), true
		case "sequences":
			return postgresSequencesSource(node), true
		}
	}
	return schemaSource{}, false
}

// categoryTotalFor 在"第一页确实被截断"那一次数一次总数。
//
// 交回 (total, ok)：**ok==false 表示总数未知，不是零**（调用方据此决定右端那一格画不画）。
// COUNT 失败时对象树的展开照旧成功（口径 ③）：这一条查询只是给说明文字用的，
// 它挂了不该让分类文件夹打不开——现场看到的是"表这一档点不开"，而不是"总数没显示"。
//
// ctx 用调用方（loadNodeChildrenData）那一份 5 秒超时：两条查询共用一个预算，
// 不另起一个 timer，否则慢服务器上"展开 + 数一次"能拖到十秒。
func (v *View) categoryTotalFor(ctx context.Context, db *sql.DB, node *SchemaNode,
	p *config.ConnectionProfile, page schemaPage, hasMore bool) (int, bool) {
	if !shouldCountCategory(page, hasMore) || db == nil {
		return 0, false
	}
	src, ok := v.categorySource(node, p)
	if !ok {
		return 0, false
	}
	query, args := src.countQuery()
	var total int
	if err := db.QueryRowContext(ctx, query, args...).Scan(&total); err != nil {
		diagnostics.Schemaf("metadata.count_error connection=%q node=%q type=%s error=%q",
			p.Name, node.Name, node.NodeType, err.Error())
		return 0, false
	}
	if total < 0 {
		return 0, false
	}
	return total, true
}

// schemaNodeCountText 决定分类文件夹右端那一格写什么（§6.28 口径 ⑤ 的第二格）。
//
// 四档：没数过（空串）／没截断（就是总数）／截断但总数未知（只有已加载）／截断且已知
// （`200/5000`）。刻意**不**写成"共 5000 条"那种整句：那一格窄，而且它跟"已加载"是
// 同一件事的两种说法，画成 `200/5000` 才能一眼看出被截断了。
//
// 纯函数：闸门直接喂节点，不碰库。
func schemaNodeCountText(node *SchemaNode) string {
	if node == nil || node.Count <= 0 {
		return ""
	}
	if !node.HasMore || node.Total <= node.Count {
		return fmt.Sprintf("%d", node.Count)
	}
	return fmt.Sprintf("%d/%d", node.Count, node.Total)
}
