package sql_query

import (
	"strings"
	"testing"

	gvEditor "github.com/oligo/gvcode/editor"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/textformat"
	"db_ops_studio/internal/ui/theme"
)

// 这一族闸门守的是 §6.20.17：高亮的关键字那一档按**页签绑的引擎**取词，
// 而不是一张四家并集。三件事各要一条：
//   ① 词表本身（哪家的表里有哪个词）；
//   ② 分词器真的用了那一档（同一个词在两个方言下类别翻转）；
//   ③ **缓存键含方言**——两个页签文本一字不差、引擎不同时不能沿用上一家的 token。
// ③ 是这一笔真正的代价所在：文本相同就复用的话，症状是「切了页签颜色不变」，
// 而它恰好出现在最容易被当成"已经改对了"的场面上（两边脚本长得一样）。

// hlLegacyUnion 是加方言轴**之前**那张表的字面快照（照抄 git HEAD 的 hlKeywords 键）。
// 它在这里的作用是钉「generic 一字不差」：并集表是页签没选资产时的唯一档位，
// 少一个词（某些页签突然不再高亮 SELECT）与多一个词（别家保留字又被涂回关键字）都是回归。
var hlLegacyUnion = []string{
	"SELECT", "FROM", "WHERE", "AND", "OR",
	"NOT", "IN", "LIKE", "BETWEEN", "IS",
	"NULL", "EXISTS", "AS", "ON", "JOIN",
	"INNER", "LEFT", "RIGHT", "FULL", "OUTER",
	"CROSS", "GROUP", "ORDER", "BY", "HAVING",
	"ASC", "DESC", "LIMIT", "OFFSET", "TOP",
	"DISTINCT", "UNION", "ALL", "ANY", "SOME",
	"INSERT", "INTO", "VALUES", "UPDATE", "SET",
	"DELETE", "MERGE", "USING", "WITH",
	"CASE", "WHEN", "THEN", "ELSE", "END",
	"EXEC", "EXECUTE", "DECLARE", "BEGIN",
	"COMMIT", "ROLLBACK", "TRANSACTION",
	"ALTER", "SESSION", "CURRENT_SCHEMA", "SYSTEM",
	"USE", "GO", "TRUNCATE", "TABLE", "VIEW",
	"INDEX", "PROCEDURE", "FUNCTION", "RETURNING",
}

func TestHLKeywordGenericKeepsLegacyUnion(t *testing.T) {
	set := hlKeywordSetOf(textformat.SQLDialectGeneric)
	if len(set) != len(hlLegacyUnion) {
		t.Fatalf("generic 词表 %d 个词，快照 %d 个", len(set), len(hlLegacyUnion))
	}
	for _, word := range hlLegacyUnion {
		if !set[word] {
			t.Errorf("generic 少了 %q：没选资产时的页签会突然不再高亮它", word)
		}
	}
	// 反向：generic 里不许有快照之外的词（把别家专有词误加进 base 会立刻在这里红）。
	legacy := make(map[string]bool, len(hlLegacyUnion))
	for _, word := range hlLegacyUnion {
		legacy[word] = true
	}
	for word := range set {
		if !legacy[word] {
			t.Errorf("generic 多出 %q：快照里没有，说明 base 混进了新词", word)
		}
	}
}

// TestHLKeywordSetSplitsDialectSpecificWords 钉分家那一档的**双向**：
// 本家必须有关键词，别家必须没有。只断本家有，会把「全家都有」的实现判成绿。
func TestHLKeywordSetSplitsDialectSpecificWords(t *testing.T) {
	cases := []struct {
		word    string
		owner   textformat.SQLDialect
		others  []textformat.SQLDialect
		why     string
		wantAll bool // 四家都有（base 里的词）
	}{
		{word: "TOP", owner: textformat.SQLDialectMSSQL, others: []textformat.SQLDialect{textformat.SQLDialectMySQL, textformat.SQLDialectOracle, textformat.SQLDialectPostgres}, why: "TOP 只有 MSSQL 有"},
		{word: "LIMIT", owner: textformat.SQLDialectMySQL, others: []textformat.SQLDialect{textformat.SQLDialectMSSQL, textformat.SQLDialectOracle}, why: "LIMIT 是 MySQL/PG 的，MSSQL/Oracle 不认"},
		{word: "GO", owner: textformat.SQLDialectMSSQL, others: []textformat.SQLDialect{textformat.SQLDialectMySQL, textformat.SQLDialectOracle, textformat.SQLDialectPostgres}, why: "GO 是 MSSQL 的批分隔符"},
		{word: "USE", owner: textformat.SQLDialectMSSQL, others: []textformat.SQLDialect{textformat.SQLDialectOracle, textformat.SQLDialectPostgres}, why: "USE 是 MSSQL/MySQL 的切库语句"},
		{word: "RETURNING", owner: textformat.SQLDialectPostgres, others: []textformat.SQLDialect{textformat.SQLDialectMSSQL, textformat.SQLDialectMySQL}, why: "RETURNING 是 PG/Oracle 的 DML 子句"},
		{word: "SELECT", wantAll: true, why: "四家都有的词不许挪出 base"},
		{word: "OFFSET", wantAll: true, why: "四家都有等价物（MSSQL 2012+／Oracle 12c+）"},
	}
	for _, c := range cases {
		if c.wantAll {
			for _, d := range allHLDialects {
				if !hlKeywordSetOf(d)[c.word] {
					t.Errorf("%s 在 %s 里不是关键字", c.word, d)
				}
			}
			continue
		}
		if !hlKeywordSetOf(c.owner)[c.word] {
			t.Errorf("%s（%s）里少了 %q", c.why, c.owner, c.word)
		}
		for _, d := range c.others {
			if hlKeywordSetOf(d)[c.word] {
				t.Errorf("%s：%s 的词表里不该有 %q", c.why, d, c.word)
			}
		}
	}
	// LIMIT 的另一位主人是 PG（上表用 owner 只钉了一家，这里补上另一家）。
	if !hlKeywordSetOf(textformat.SQLDialectPostgres)["LIMIT"] {
		t.Error("PG 也是 LIMIT 的主人，却不在它的词表里")
	}
	if !hlKeywordSetOf(textformat.SQLDialectOracle)["RETURNING"] {
		t.Error("Oracle 也是 RETURNING 的主人，却不在它的词表里")
	}
	if !hlKeywordSetOf(textformat.SQLDialectMySQL)["USE"] {
		t.Error("MySQL 也是 USE 的主人，却不在它的词表里")
	}
}

var allHLDialects = []textformat.SQLDialect{
	textformat.SQLDialectMSSQL,
	textformat.SQLDialectMySQL,
	textformat.SQLDialectOracle,
	textformat.SQLDialectPostgres,
}

// TestHLKeywordSetCoversEveryEngine 与 dialect_terms_test.go 那条同形：
// 新引擎登记进 DatabaseProfileTypes 而这里忘了加档，症状不是编译错而是
// 那一家的高亮悄悄退回四家并集（别家保留字又回来了）——所以逐个引擎点名。
func TestHLKeywordSetCoversEveryEngine(t *testing.T) {
	// 先自证"能分辨"：拿一个只属于 MSSQL 的词做尺，如果它在所有方言里的
	// 答案都一样，说明这条闸门量不到方言差，后面的断言全是恒绿。
	probe := "TOP"
	distinct := hlKeywordSetOf(textformat.SQLDialectMSSQL)[probe] != hlKeywordSetOf(textformat.SQLDialectMySQL)[probe]
	if !distinct {
		t.Fatalf("尺子失效：%q 在 MSSQL 与 MySQL 下答案相同，这条闸门量不到方言差", probe)
	}
	for _, typ := range config.DatabaseProfileTypes {
		dialect := sqlDialectOf(profileOf("e", typ))
		if dialect == textformat.SQLDialectGeneric {
			t.Errorf("引擎 %q 落回 generic：sqlDialectOf 缺分支", typ)
			continue
		}
		if hlKeywordSetOf(dialect)[probe] == hlKeywordSetOf(textformat.SQLDialectGeneric)[probe] &&
			hlKeywordSetOf(dialect)["TOP"] && dialect != textformat.SQLDialectMSSQL {
			t.Errorf("引擎 %q ⇒ 方言 %q：词表与 generic 不可分辨", typ, dialect)
		}
	}
}

// highlightClassAt 在分词结果里找**恰好等于** word 的那一段（rune 比较，忽略大小写），
// 找不到返回 hlIdent（普通文本）。找不到就是没涂色，正是我们要断的另一半。
func highlightClassAt(text, word string, dialect textformat.SQLDialect) hlClass {
	rs := []rune(text)
	for _, tk := range highlightTokens(text, dialect) {
		if strings.EqualFold(string(rs[tk.start:tk.end]), word) {
			return tk.class
		}
	}
	return hlIdent
}

// TestHighlightTokensFollowDialect：同一段文本，两家的分词结果必须在关键字那一档上分开。
// 两边都断（本家是关键字、别家不是）——只断一边的话，"所有词在所有方言下都是关键字"
// 这种实现也能过。SELECT 当正对照：它在四家都必须是关键字，防止"整段都不涂"的假绿。
func TestHighlightTokensFollowDialect(t *testing.T) {
	const text = "select top 10 * from his where limit = 1"
	if got := highlightClassAt(text, "SELECT", textformat.SQLDialectMSSQL); got != hlKeyword {
		t.Fatalf("正对照失效：SELECT 在 MSSQL 下 = %v，期望 hlKeyword", got)
	}
	if got := highlightClassAt(text, "TOP", textformat.SQLDialectMSSQL); got != hlKeyword {
		t.Errorf("TOP 在 MSSQL 下 = %v，期望 hlKeyword", got)
	}
	if got := highlightClassAt(text, "TOP", textformat.SQLDialectMySQL); got != hlIdent {
		t.Errorf("TOP 在 MySQL 下 = %v，期望 hlIdent（别家保留字不该涂成关键字）", got)
	}
	if got := highlightClassAt(text, "LIMIT", textformat.SQLDialectMySQL); got != hlKeyword {
		t.Errorf("LIMIT 在 MySQL 下 = %v，期望 hlKeyword", got)
	}
	if got := highlightClassAt(text, "LIMIT", textformat.SQLDialectMSSQL); got != hlIdent {
		t.Errorf("LIMIT 在 MSSQL 下 = %v，期望 hlIdent", got)
	}
	// generic（没选资产）：并集档 ⇒ 两个词都涂，与加方言轴之前的行为一致。
	if got := highlightClassAt(text, "TOP", textformat.SQLDialectGeneric); got != hlKeyword {
		t.Errorf("TOP 在 generic 下 = %v，期望 hlKeyword（并集档）", got)
	}
	if got := highlightClassAt(text, "LIMIT", textformat.SQLDialectGeneric); got != hlKeyword {
		t.Errorf("LIMIT 在 generic 下 = %v，期望 hlKeyword（并集档）", got)
	}
}

// seedDialectProfiles 把两条只差引擎的资产塞进配置缓存：页签靠名字回查引擎，
// 不塞的话 profileByName 找不到、两页都落回 generic，下一条闸门就量不到缓存键。
// 用 config.SetProfiles（内存缓存，loaded=true）而不是真写 app_config.enc——
// 这条量的是「方言从哪儿读」，不是加密通路（那是 §6.23 的地盘）；收尾必须复位，
// 这个缓存是进程级的，留给后面的用例就是让它们拿到别人家的资产。
func seedDialectProfiles(t *testing.T) {
	t.Helper()
	config.SetProfiles([]config.ConnectionProfile{
		{ID: "hl_ms", Name: "高亮MSSQL", Type: config.ProfileMSSQL, Host: "10.0.0.1", Port: 1433, User: "sa", Password: "p"},
		{ID: "hl_my", Name: "高亮MySQL", Host: "10.0.0.2", Port: 3306, User: "root", Password: "p", Type: config.ProfileMySQL},
	})
	t.Cleanup(func() { config.SetProfiles(nil) })
}

// styledWords 把 gvcodeStyles 交回的区间映射回文本片段（只保留给过色的 run）。
// 它是这条闸门的**读法**：区间 → 片段，读法与生产代码里那段「按 token 生成样式」
// 无关，所以"整段涂错色"与"没涂"在这里分得开。
func styledWords(t *testing.T, text string, styles []*gvEditor.TextStyle) []string {
	t.Helper()
	rs := []rune(text)
	var out []string
	for _, s := range styles {
		start, end := s.TextRange.Start, s.TextRange.End
		if start < 0 || end > len(rs) || start >= end {
			t.Fatalf("样式区间越界 [%d,%d)，文本 %d 个 rune", start, end, len(rs))
		}
		out = append(out, string(rs[start:end]))
	}
	return out
}

func containsWord(words []string, want string) bool {
	for _, w := range words {
		if strings.EqualFold(w, want) {
			return true
		}
	}
	return false
}

// TestHighlightCacheKeyFollowsDialect 是这一笔的**代价所在**（§6.20.17）：
// 两个页签文本一字不差、引擎不同，切页之后颜色必须跟着引擎变。
// 只按文本做缓存键的实现会在这里红：第二页沿用第一页算好的 token。
func TestHighlightCacheKeyFollowsDialect(t *testing.T) {
	h := newQueryHarness(t, 2)
	seedDialectProfiles(t)
	const text = "select 1 limit 1"
	th := theme.New()

	writePage := func(page *QueryPage, conn string) {
		page.Connection = conn
		page.Editor.SetText(text)
	}
	pages := h.v.pages
	if len(pages) != 2 {
		t.Fatalf("夹具给了 %d 页，这条闸门要两页", len(pages))
	}
	writePage(pages[0], "高亮MySQL")
	writePage(pages[1], "高亮MSSQL")

	// 先自证夹具：两条资产的引擎真的解析到了不同的方言，
	// 否则后面「两页结果不同」可能只是两页都落回 generic 又被别的东西分开。
	if d0, d1 := h.v.pageHighlightDialect(pages[0]), h.v.pageHighlightDialect(pages[1]); d0 != textformat.SQLDialectMySQL || d1 != textformat.SQLDialectMSSQL {
		t.Fatalf("夹具没把引擎解析成方言: 页0=%q 页1=%q", d0, d1)
	}

	h.gtx.Reset()
	myStyles := h.v.gvcodeStyles(h.gtx, th, pages[0])
	h.gtx.Reset()
	msStyles := h.v.gvcodeStyles(h.gtx, th, pages[1])

	myWords := styledWords(t, text, myStyles)
	msWords := styledWords(t, text, msStyles)
	// 正对照：SELECT 两页都得涂（否则"两页结果不同"可以靠"一页什么都没涂"骗过）。
	if !containsWord(myWords, "select") || !containsWord(msWords, "select") {
		t.Fatalf("SELECT 没被涂色：MySQL 页 %v / MSSQL 页 %v", myWords, msWords)
	}
	if !containsWord(myWords, "limit") {
		t.Fatalf("MySQL 页上 LIMIT 不是关键字：%v", myWords)
	}
	if containsWord(msWords, "limit") {
		t.Fatalf("MSSQL 页上 LIMIT 被涂成了关键字（缓存没跟着方言走）：%v", msWords)
	}
	// 反向再来一次：切回 MySQL 页，颜色必须切回来（只往一边错的实现会在这里现形）。
	h.gtx.Reset()
	myAgain := styledWords(t, text, h.v.gvcodeStyles(h.gtx, th, pages[0]))
	if !containsWord(myAgain, "limit") {
		t.Fatalf("切回 MySQL 页后 LIMIT 掉了颜色：%v", myAgain)
	}
}
