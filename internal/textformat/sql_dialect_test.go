package textformat

import (
	"sort"
	"strings"
	"testing"
)

// 加方言轴**之前**的三份全局词表，逐字抄在这里当锚点。
// 为什么值得钉死：generic 档是「格式化工具」那一页唯一的取词路径，也是页签还没选
// 数据源时 SQL 查询页的取词路径。把 base 里一个词漏掉，症状不是报错而是那段脚本
// 从此不大写、换行也不再断——没有人会为此报 bug。
var (
	preAxisClause = []string{
		"FROM", "WHERE", "GROUP", "ORDER", "HAVING", "UNION", "EXCEPT",
		"INTERSECT", "VALUES", "SET", "RETURNING", "START", "CONNECT", "WINDOW",
	}
	preAxisJoin = []string{
		"JOIN", "INNER", "LEFT", "RIGHT", "FULL", "CROSS", "OUTER",
	}
	preAxisKeyword = []string{
		"SELECT", "DISTINCT", "TOP", "AS", "ON", "AND", "OR", "NOT", "IN", "LIKE",
		"BETWEEN", "IS", "NULL", "EXISTS", "BY", "ASC", "DESC", "LIMIT", "OFFSET",
		"FETCH", "NEXT", "ONLY", "ROWNUM", "CASE", "WHEN", "THEN", "ELSE", "END",
		"INSERT", "INTO", "UPDATE", "DELETE", "MERGE", "USING", "MATCHED", "WITH",
		"ALL", "ANY", "SOME", "DUAL", "ALTER", "SESSION", "CURRENT_SCHEMA", "SYSTEM",
		"TRUNCATE", "EXEC", "EXECUTE", "DECLARE", "BEGIN", "COMMIT", "ROLLBACK",
		"TRANSACTION", "TABLE", "VIEW", "INDEX", "PROCEDURE", "FUNCTION", "USE",
	}
)

// TestGenericWordTablesAreThePreAxisUnion 钉住 generic 档与加轴前一字不差。
// 唯一的例外是 MINUS：它进了 Oracle 的 clause 档，于是也进了并集，属于**加词**而不是换行为。
func TestGenericWordTablesAreThePreAxisUnion(t *testing.T) {
	words := sqlWordsFor(SQLDialectGeneric)
	checkWordSet(t, "keyword", words.keyword, preAxisKeyword)
	checkWordSet(t, "join", words.join, preAxisJoin)
	checkWordSet(t, "clause", words.clause, append(append([]string{}, preAxisClause...), "MINUS"))
}

func checkWordSet(t *testing.T, label string, got map[string]bool, want []string) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s 档为 nil：查表永远返回 false，等于整张词表失效", label)
	}
	wantSet := make(map[string]bool, len(want))
	for _, w := range want {
		wantSet[w] = true
	}
	var missing, extra []string
	for w := range wantSet {
		if !got[w] {
			missing = append(missing, w)
		}
	}
	for w := range got {
		if !wantSet[w] {
			extra = append(extra, w)
		}
	}
	if len(missing) > 0 || len(extra) > 0 {
		sort.Strings(missing)
		sort.Strings(extra)
		t.Fatalf("%s 档与锚点不符 missing=%v extra=%v", label, missing, extra)
	}
}

// TestEachDialectHasANonEmptyWordTable 挡的是「新增一个 SQLDialect 常量但忘了进 fmtDialects」：
// 那种方言会静默落回 generic（行为对），但若有人直接写 fmtWordsByDialect[d]=sqlWords{}，
// 三张 nil 表会让该方言**一个关键字都不认**，整段脚本被压成一行还不大写，且不报错。
func TestEachDialectHasANonEmptyWordTable(t *testing.T) {
	for _, dialect := range append(append([]SQLDialect{}, SQLDialectGeneric), fmtDialects...) {
		words := sqlWordsFor(dialect)
		if len(words.clause) == 0 || len(words.join) == 0 || len(words.keyword) == 0 {
			t.Fatalf("方言 %q 的词表有空档：clause=%d join=%d keyword=%d",
				dialect, len(words.clause), len(words.join), len(words.keyword))
		}
		if !words.clause["FROM"] || !words.keyword["SELECT"] || !words.join["JOIN"] {
			t.Fatalf("方言 %q 连基本词都不认：%v %v %v", dialect,
				words.clause["FROM"], words.keyword["SELECT"], words.join["JOIN"])
		}
	}
}

// TestUnknownDialectFallsBackToGeneric 未知引擎必须落回 generic，不能落成空表。
// 断言里带上 generic 独有而任何单一家都不全有的组合，免得"落回"本身是条死代码。
func TestUnknownDialectFallsBackToGeneric(t *testing.T) {
	unknown := sqlWordsFor(SQLDialect("mariadb-10.11"))
	generic := sqlWordsFor(SQLDialectGeneric)
	checkWordSet(t, "clause", unknown.clause, keysOf(generic.clause))
	checkWordSet(t, "keyword", unknown.keyword, keysOf(generic.keyword))
	checkWordSet(t, "join", unknown.join, keysOf(generic.join))

	// 同一件事的操作性证明：未知方言下的输出与 generic 逐字相同，且与具名方言不同。
	in := "select top 1 a from dual"
	if got, want := FormatSQL(in, SQLDialect("mariadb-10.11")), FormatSQL(in, SQLDialectGeneric); got != want {
		t.Fatalf("未知方言未落回 generic:\ngot  %q\nwant %q", got, want)
	}
	if got, want := FormatSQL(in, SQLDialectGeneric), FormatSQL(in, SQLDialectPostgres); got == want {
		t.Fatalf("generic 与 postgres 输出相同，说明方言没生效：%q", got)
	}
}

func keysOf(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	return out
}

// TestWordTableKeysAreUpperCaseLiterals 词表按 strings.ToUpper 后的原文查，
// 键里混进小写就成了一条永不自匹配的僵尸词——看着像"已经支持了"。
func TestWordTableKeysAreUpperCaseLiterals(t *testing.T) {
	for _, dialect := range append(append([]SQLDialect{}, SQLDialectGeneric), fmtDialects...) {
		words := sqlWordsFor(dialect)
		for label, set := range map[string]map[string]bool{
			"clause": words.clause, "join": words.join, "keyword": words.keyword,
		} {
			for w := range set {
				if w == "" || strings.ToUpper(w) != w {
					t.Fatalf("方言 %q 的 %s 档有非大写/空键 %q", dialect, label, w)
				}
			}
		}
	}
}

// TestDialectPrivateWordsDoNotLeak 方言轴的正题：别家的词不该出现在本家档里。
// 每张输入都跑两家，want 为 false 的那些就是"今天会被无端大写"的缺陷本身。
func TestDialectPrivateWordsDoNotLeak(t *testing.T) {
	cases := []struct {
		dialect  SQLDialect
		word     string
		inClause bool
		want     bool
	}{
		{SQLDialectMSSQL, "TOP", false, true},
		{SQLDialectPostgres, "TOP", false, false},
		{SQLDialectMySQL, "TOP", false, false},
		{SQLDialectOracle, "TOP", false, false},
		{SQLDialectMySQL, "LIMIT", false, true},
		{SQLDialectPostgres, "LIMIT", false, true},
		{SQLDialectMSSQL, "LIMIT", false, false},
		{SQLDialectOracle, "LIMIT", false, false},
		{SQLDialectOracle, "ROWNUM", false, true},
		{SQLDialectMSSQL, "ROWNUM", false, false},
		{SQLDialectOracle, "DUAL", false, true},
		{SQLDialectMySQL, "DUAL", false, false},
		{SQLDialectOracle, "CONNECT", true, true},
		{SQLDialectMySQL, "CONNECT", true, false},
		{SQLDialectOracle, "MINUS", true, true},
		{SQLDialectMSSQL, "MINUS", true, false},
		{SQLDialectPostgres, "RETURNING", true, true},
		{SQLDialectMySQL, "RETURNING", true, false},
		{SQLDialectMSSQL, "FETCH", false, true},
		{SQLDialectMySQL, "FETCH", false, false},
		{SQLDialectPostgres, "SESSION", false, true},
		{SQLDialectMSSQL, "SESSION", false, false},
	}
	for _, c := range cases {
		words := sqlWordsFor(c.dialect)
		set := words.keyword
		if c.inClause {
			set = words.clause
		}
		if got := set[c.word]; got != c.want {
			t.Errorf("方言 %q 的 %s 档 %q = %v，期望 %v", c.dialect, labelOf(c.inClause), c.word, got, c.want)
		}
	}
}

func labelOf(clause bool) string {
	if clause {
		return "clause"
	}
	return "keyword"
}

// TestFormatSQLDialectChangesOutput 端到端证明方言轴真的落到排版上：
// 同一段输入换方言就换输出，且换的是**我们承诺的那两件事**——大写与断行。
func TestFormatSQLDialectChangesOutput(t *testing.T) {
	t.Run("大写只给本家认得的词", func(t *testing.T) {
		in := "select top 1 a from t"
		if got, want := FormatSQL(in, SQLDialectMSSQL), "SELECT TOP 1 a\nFROM t"; got != want {
			t.Fatalf("mssql:\ngot  %q\nwant %q", got, want)
		}
		// 负对照：PostgreSQL 里 top 可以是列名，输出必须保持原样。
		if got, want := FormatSQL(in, SQLDialectPostgres), "SELECT top 1 a\nFROM t"; got != want {
			t.Fatalf("postgresql:\ngot  %q\nwant %q", got, want)
		}
	})

	t.Run("clause 档决定断行而不只是大小写", func(t *testing.T) {
		// 括号后的那个空格是加轴之前就有的行为，这里原样钉住，不在本批里改。
		in := "insert into t (a) values (1) returning id"
		if got, want := FormatSQL(in, SQLDialectPostgres),
			"INSERT INTO t ( a)\nVALUES ( 1)\nRETURNING id"; got != want {
			t.Fatalf("postgresql:\ngot  %q\nwant %q", got, want)
		}
		// MySQL 没有 RETURNING：不断行、不大写。若这里也断行，说明词表漏了方言轴。
		if got, want := FormatSQL(in, SQLDialectMySQL),
			"INSERT INTO t ( a)\nVALUES ( 1) returning id"; got != want {
			t.Fatalf("mysql:\ngot  %q\nwant %q", got, want)
		}
	})

	t.Run("Oracle 集合运算 MINUS 独立成行", func(t *testing.T) {
		in := "select a from t minus select b from u"
		got := FormatSQL(in, SQLDialectOracle)
		if !strings.Contains(got, "\nMINUS\n") {
			t.Fatalf("oracle 未按 clause 断行：%q", got)
		}
		// 同一句在 SQL Server 里 minus 只是普通标识符。
		if other := FormatSQL(in, SQLDialectMSSQL); strings.Contains(other, "MINUS") {
			t.Fatalf("mssql 把别家关键字大写了：%q", other)
		}
	})
}
