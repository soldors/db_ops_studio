package sql_query

import (
	"db_ops_studio/internal/config"
	"db_ops_studio/internal/textformat"
)

// sqlDialectOf 把连接资产的引擎映射成「内置词表用的方言」。
//
// nil 与未知引擎都必须落回 generic，**不准猜一家**：页签在没选数据源的时候也能编辑，
// 这时拿某一家的关键字表去喂候选，就是把别人的保留字当成建议塞进用户自己的列名旁边。
// generic 是四家并集（与加方言轴之前一字不差），所以"不知道是哪家的脚本"顶多建议偏宽，
// 不会偏窄到把本家该有的词漏掉。
func sqlDialectOf(profile *config.ConnectionProfile) textformat.SQLDialect {
	if profile == nil {
		return textformat.SQLDialectGeneric
	}
	switch profile.Type {
	case config.ProfileMSSQL:
		return textformat.SQLDialectMSSQL
	case config.ProfileMySQL:
		return textformat.SQLDialectMySQL
	case config.ProfileOracle:
		return textformat.SQLDialectOracle
	case config.ProfilePostgres:
		return textformat.SQLDialectPostgres
	default:
		return textformat.SQLDialectGeneric
	}
}

// 内置候选词分两档：base 是**四家都有**的，extra 只属于那一家。
//
// 为什么值得拆：以前这两张表是全窗口共享的两份数组，于是 Oracle 页签的候选里躺着
// `TOP`、`LIMIT`、`ISNULL`、`GETDATE`，MySQL 页签里躺着 `NVL` 与 `SYSDATE`。
// 用户在医疗现场最常见的动作是照着候选敲——挑中一个本家不认识的词，得到的是
// 一次「无法识别的函数名」报错，而不是一个提示。少建议一个词只是少个便利，
// 多建议一个别家的词是白跑一次往返。
var (
	builtinKeywordsBase = []string{
		"SELECT", "FROM", "WHERE", "JOIN", "LEFT JOIN", "RIGHT JOIN", "INNER JOIN",
		"OUTER JOIN", "FULL JOIN", "ON", "GROUP BY", "ORDER BY", "HAVING", "AS",
		"INSERT INTO", "UPDATE", "SET", "DELETE FROM", "VALUES", "DISTINCT",
		"OFFSET", "UNION", "UNION ALL", "CASE", "WHEN", "THEN", "ELSE",
		"END", "AND", "OR", "NOT", "NULL", "IN", "EXISTS", "LIKE", "BETWEEN",
	}

	builtinKeywordsExtra = map[textformat.SQLDialect][]string{
		textformat.SQLDialectMSSQL:    {"TOP", "FETCH NEXT"},
		textformat.SQLDialectMySQL:    {"LIMIT"},
		textformat.SQLDialectOracle:   {"ROWNUM", "CONNECT BY", "START WITH", "MINUS", "FETCH FIRST"},
		textformat.SQLDialectPostgres: {"LIMIT", "RETURNING", "ON CONFLICT"},
	}

	builtinFunctionsBase = []string{
		"COUNT()", "SUM()", "AVG()", "MIN()", "MAX()", "COALESCE()", "CAST()",
		"CURRENT_TIMESTAMP", "ROW_NUMBER()", "RANK()", "DENSE_RANK()",
		"LOWER()", "UPPER()", "TRIM()", "ROUND()", "ABS()",
	}

	builtinFunctionsExtra = map[textformat.SQLDialect][]string{
		textformat.SQLDialectMSSQL:    {"ISNULL()", "GETDATE()", "LEN()", "CONVERT()", "SUBSTRING()"},
		textformat.SQLDialectMySQL:    {"IFNULL()", "NOW()", "LENGTH()", "GROUP_CONCAT()", "SUBSTRING()"},
		textformat.SQLDialectOracle:   {"NVL()", "SYSDATE", "SUBSTR()", "LENGTH()"},
		textformat.SQLDialectPostgres: {"NOW()", "LENGTH()", "SUBSTRING()"},
	}
)

// builtinTerms 返回某个方言该看到的关键字与函数。generic 取**并集**而不是交集，
// 理由与 sqlDialectOf 相同：宁可建议得宽，也不要因为"没方言"就漏掉本家该有的词。
func builtinTerms(dialect textformat.SQLDialect) (keywords, functions []string) {
	if dialect == textformat.SQLDialectGeneric {
		return genericBuiltinKeywords, genericBuiltinFunctions
	}
	return append(append([]string{}, builtinKeywordsBase...), builtinKeywordsExtra[dialect]...),
		append(append([]string{}, builtinFunctionsBase...), builtinFunctionsExtra[dialect]...)
}

var (
	genericBuiltinKeywords  = unionBuiltin(builtinKeywordsBase, builtinKeywordsExtra)
	genericBuiltinFunctions = unionBuiltin(builtinFunctionsBase, builtinFunctionsExtra)
)

// unionBuiltin 拼 generic 档：base 打头，再按固定顺序接上每一家的 extra，
// **重复的词只留第一次出现的位置**。不去重会直接复刻本批要修的那个症状——
// `LIMIT` 出现两次（MySQL 与 PG 各贡献一次）、`SUBSTRING()` 出现三次，
// 弹层连着几行一模一样的候选。
func unionBuiltin(base []string, extra map[textformat.SQLDialect][]string) []string {
	out := make([]string, 0, len(base)+16)
	seen := make(map[string]bool, len(base)+16)
	add := func(term string) {
		if seen[term] {
			return
		}
		seen[term] = true
		out = append(out, term)
	}
	for _, term := range base {
		add(term)
	}
	for _, dialect := range []textformat.SQLDialect{
		textformat.SQLDialectMSSQL, textformat.SQLDialectMySQL,
		textformat.SQLDialectOracle, textformat.SQLDialectPostgres,
	} {
		for _, term := range extra[dialect] {
			add(term)
		}
	}
	return out
}
