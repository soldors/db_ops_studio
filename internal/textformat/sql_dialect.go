package textformat

// SQLDialect 决定格式化时**认哪一套关键字**。它刻意不叫 ProfileType，也不从
// internal/config 引进来：textformat 是叶子包，为了一个枚举去依赖配置层会把
// 「格式化」这件纯函数的事绑到连接资产上。调用方（SQL 查询页）负责把
// config.ProfileType 映射成这里的取值。
type SQLDialect string

const (
	// SQLDialectGeneric 不指定方言，取**四家并集**——也就是加方言轴之前 FormatSQL
	// 的行为。「格式化工具」那一页没有连接上下文，只能走这一档。
	// 注意它是并集而不是交集：拿一段不知道是哪家的脚本时，宁可多认几个词，
	// 也不要今天才大写、明天因为"没方言"就不大写。
	SQLDialectGeneric SQLDialect = ""

	SQLDialectMSSQL    SQLDialect = "mssql"
	SQLDialectMySQL    SQLDialect = "mysql"
	SQLDialectOracle   SQLDialect = "oracle"
	SQLDialectPostgres SQLDialect = "postgresql"
)

// sqlWords 是一份方言词表。三条用途分开，因为**换行**与**只是大写**是两件事：
// clause 会把前面有内容的那一行断开，keyword 只把词改成大写。
type sqlWords struct {
	clause  map[string]bool
	join    map[string]bool
	keyword map[string]bool
}

// 各方言共享的那一份。判据是「四家在**当前仍在维护的版本**里都认这个词」：
// WINDOW 取 MySQL 8 / MSSQL 2012 / Oracle 11g / PG 8.2 都支持；OFFSET 同理。
var (
	fmtClauseBase = []string{
		"FROM", "WHERE", "GROUP", "ORDER", "HAVING", "UNION", "EXCEPT",
		"INTERSECT", "VALUES", "SET", "START", "WINDOW",
	}
	fmtJoinBase = []string{
		"JOIN", "INNER", "LEFT", "RIGHT", "FULL", "CROSS", "OUTER",
	}
	fmtKeywordBase = []string{
		"SELECT", "DISTINCT", "AS", "ON", "AND", "OR", "NOT", "IN", "LIKE",
		"BETWEEN", "IS", "NULL", "EXISTS", "BY", "ASC", "DESC",
		"CASE", "WHEN", "THEN", "ELSE", "END",
		"INSERT", "INTO", "UPDATE", "DELETE",
		"WITH", "ALL", "ANY", "SOME", "TABLE", "VIEW", "INDEX",
		"PROCEDURE", "FUNCTION", "ALTER", "TRUNCATE",
		"BEGIN", "COMMIT", "ROLLBACK", "TRANSACTION", "OFFSET",
	}
)

// fmtClauseExtra / fmtKeywordExtra 是**只属于那一家**的词。这一档才是方言轴真正的
// 用处：`TOP` 在 PostgreSQL 里可以是列名、`DUAL` 在 MySQL 里可以是表名、`ROWNUM`
// 在 SQL Server 里是普通标识符——把它们当关键字大写并据此断行，是在改用户脚本的语义。
var (
	fmtClauseExtra = map[SQLDialect][]string{
		SQLDialectOracle:   {"CONNECT", "MINUS"},
		SQLDialectPostgres: {"RETURNING"},
	}
	fmtKeywordExtra = map[SQLDialect][]string{
		// FETCH/NEXT/ONLY 不是"别家的词"：`OFFSET n ROWS FETCH NEXT m ROWS ONLY` 正是
		// SQL Server 2012+ 的分页写法，唯独 MySQL 没有这一族。
		SQLDialectMSSQL:    {"TOP", "EXEC", "EXECUTE", "DECLARE", "USE", "MERGE", "USING", "MATCHED", "FETCH", "NEXT", "ONLY"},
		SQLDialectMySQL:    {"LIMIT", "USE"},
		SQLDialectOracle:   {"ROWNUM", "DUAL", "SESSION", "CURRENT_SCHEMA", "SYSTEM", "EXEC", "MERGE", "USING", "MATCHED", "FETCH", "NEXT", "ONLY"},
		SQLDialectPostgres: {"LIMIT", "SESSION", "SYSTEM", "EXECUTE", "MERGE", "USING", "MATCHED", "FETCH", "NEXT", "ONLY"},
	}
)

var fmtDialects = []SQLDialect{
	SQLDialectMSSQL, SQLDialectMySQL, SQLDialectOracle, SQLDialectPostgres,
}

// fmtWordsByDialect 在 init 里算一次，之后只读。为什么现在算：格式化发生在
// 点「格式化」那一下，每次现场拼 map 既没意义也会让"两份表漂移"这种错查不出来
// （表若拼错，启动时就错了）。
var fmtWordsByDialect = map[SQLDialect]sqlWords{}

func init() {
	// 具名方言 = base ∪ 本家 extra；generic = base ∪ **全部** extra（= 加轴之前的并集）。
	union := sqlWords{
		clause:  wordSet(fmtClauseBase),
		join:    wordSet(fmtJoinBase),
		keyword: wordSet(fmtKeywordBase),
	}
	for _, d := range fmtDialects {
		w := sqlWords{
			clause:  wordSet(fmtClauseBase, fmtClauseExtra[d]...),
			join:    wordSet(fmtJoinBase),
			keyword: wordSet(fmtKeywordBase, fmtKeywordExtra[d]...),
		}
		fmtWordsByDialect[d] = w
		for _, key := range fmtClauseExtra[d] {
			union.clause[key] = true
		}
		for _, key := range fmtKeywordExtra[d] {
			union.keyword[key] = true
		}
	}
	fmtWordsByDialect[SQLDialectGeneric] = union
}

func wordSet(base []string, extra ...string) map[string]bool {
	set := make(map[string]bool, len(base)+len(extra))
	for _, w := range base {
		set[w] = true
	}
	for _, w := range extra {
		set[w] = true
	}
	return set
}

// sqlWordsFor 取方言词表；**不认识的方言必须落回 generic**，不能落成空表——
// 空表意味着一个关键字都不认，整段脚本会被压成"只有一条换行都没有"的输出。
func sqlWordsFor(dialect SQLDialect) sqlWords {
	if words, ok := fmtWordsByDialect[dialect]; ok {
		return words
	}
	return fmtWordsByDialect[SQLDialectGeneric]
}
