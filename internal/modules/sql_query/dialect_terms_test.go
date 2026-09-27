package sql_query

import (
	"strings"
	"testing"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/textformat"
)

// profileOf 只造到「能决定方言」这一步：补全取词只读 Type，不碰凭据。
func profileOf(name string, typ config.ProfileType) *config.ConnectionProfile {
	return &config.ConnectionProfile{ID: "p-" + name, Name: name, Type: typ}
}

func TestSQLDialectOfMapsEveryDatabaseEngine(t *testing.T) {
	cases := []struct {
		profile *config.ConnectionProfile
		want    textformat.SQLDialect
	}{
		{profileOf("a", config.ProfileMSSQL), textformat.SQLDialectMSSQL},
		{profileOf("b", config.ProfileMySQL), textformat.SQLDialectMySQL},
		{profileOf("c", config.ProfileOracle), textformat.SQLDialectOracle},
		{profileOf("d", config.ProfilePostgres), textformat.SQLDialectPostgres},
	}
	for _, c := range cases {
		if got := sqlDialectOf(c.profile); got != c.want {
			t.Errorf("引擎 %q => 方言 %q，期望 %q", c.profile.Type, got, c.want)
		}
	}
	// 新增引擎必须在这里登记：DatabaseProfileTypes 加一家而 sqlDialectOf 忘了分支，
	// 症状不是编译错而是那一家的候选表悄悄退回四家并集——别家保留字又回来了。
	for _, typ := range config.DatabaseProfileTypes {
		if sqlDialectOf(profileOf("e", typ)) == textformat.SQLDialectGeneric {
			t.Errorf("数据库引擎 %q 落回 generic：sqlDialectOf 缺分支", typ)
		}
	}
}

// TestSQLDialectOfNeverGuesses 钉的是"没有连接上下文时不要挑一家"。
// 非数据库资产（API/SSH）与未知类型都必须 generic：把它们猜成某一家，
// 就是把别人的保留字当建议塞进用户自己的列名旁边。
func TestSQLDialectOfNeverGuesses(t *testing.T) {
	for _, c := range []*config.ConnectionProfile{
		nil,
		profileOf("api", config.ProfileAPI),
		profileOf("ssh", config.ProfileSSH),
		profileOf("db2", config.ProfileType("db2")),
		profileOf("empty", config.ProfileType("")),
	} {
		var label string
		if c == nil {
			label = "nil"
		} else {
			label = string(c.Type)
		}
		if got := sqlDialectOf(c); got != textformat.SQLDialectGeneric {
			t.Errorf("profile %v => %q，未登记的引擎必须落回 generic 而不是猜一家", label, got)
		}
	}
}

// TestBuiltinTermsAreDialectScoped 内置候选的正面与反面：want=false 的那些就是
// 加轴之前的缺陷本身（Oracle 页签建议 TOP、MySQL 页签建议 NVL）。
func TestBuiltinTermsAreDialectScoped(t *testing.T) {
	cases := []struct {
		dialect textformat.SQLDialect
		term    string
		want    bool
	}{
		{textformat.SQLDialectMSSQL, "TOP", true},
		{textformat.SQLDialectOracle, "TOP", false},
		{textformat.SQLDialectMySQL, "TOP", false},
		{textformat.SQLDialectPostgres, "TOP", false},
		{textformat.SQLDialectMySQL, "LIMIT", true},
		{textformat.SQLDialectPostgres, "LIMIT", true},
		{textformat.SQLDialectMSSQL, "LIMIT", false},
		{textformat.SQLDialectOracle, "LIMIT", false},
		{textformat.SQLDialectOracle, "ROWNUM", true},
		{textformat.SQLDialectMSSQL, "ROWNUM", false},
		{textformat.SQLDialectOracle, "CONNECT BY", true},
		{textformat.SQLDialectPostgres, "ON CONFLICT", true},
		{textformat.SQLDialectMySQL, "ON CONFLICT", false},
		{textformat.SQLDialectPostgres, "RETURNING", true},
		{textformat.SQLDialectOracle, "NVL()", true},
		{textformat.SQLDialectMySQL, "NVL()", false},
		{textformat.SQLDialectOracle, "SYSDATE", true},
		{textformat.SQLDialectMSSQL, "SYSDATE", false},
		{textformat.SQLDialectMSSQL, "GETDATE()", true},
		{textformat.SQLDialectPostgres, "GETDATE()", false},
		{textformat.SQLDialectMySQL, "IFNULL()", true},
		{textformat.SQLDialectMSSQL, "IFNULL()", false},
		{textformat.SQLDialectMySQL, "GROUP_CONCAT()", true},
		{textformat.SQLDialectOracle, "SUBSTR()", true},
		{textformat.SQLDialectOracle, "SUBSTRING()", false}, // Oracle 只有 SUBSTR
		{textformat.SQLDialectMSSQL, "SUBSTRING()", true},
		{textformat.SQLDialectPostgres, "NOW()", true},
		{textformat.SQLDialectOracle, "NOW()", false},
		// 四家都有的词必须在每一档都在。
		{textformat.SQLDialectOracle, "COALESCE()", true},
		{textformat.SQLDialectMySQL, "SELECT", true},
		{textformat.SQLDialectMSSQL, "COALESCE()", true},
		{textformat.SQLDialectPostgres, "ROW_NUMBER()", true},
	}
	for _, c := range cases {
		keywords, functions := builtinTerms(c.dialect)
		found := containsTerm(keywords, c.term) || containsTerm(functions, c.term)
		if found != c.want {
			t.Errorf("方言 %q 的候选含 %q = %v，期望 %v", c.dialect, c.term, found, c.want)
		}
	}
}

func containsTerm(list []string, term string) bool {
	for _, s := range list {
		if s == term {
			return true
		}
	}
	return false
}

// 加轴之前的两份全局数组，逐字抄在这里。generic 档是它们的并集：
// 「按方言收窄」不能顺手把某个词从"没连接上下文"的那一档里丢掉。
var (
	preAxisKeywords = []string{
		"SELECT", "FROM", "WHERE", "JOIN", "LEFT JOIN", "RIGHT JOIN", "INNER JOIN",
		"OUTER JOIN", "FULL JOIN", "ON", "GROUP BY", "ORDER BY", "HAVING", "AS",
		"INSERT INTO", "UPDATE", "SET", "DELETE FROM", "VALUES", "DISTINCT", "TOP",
		"LIMIT", "OFFSET", "UNION", "UNION ALL", "CASE", "WHEN", "THEN", "ELSE",
		"END", "AND", "OR", "NOT", "NULL", "IN", "EXISTS", "LIKE", "BETWEEN",
	}
	preAxisFunctions = []string{
		"COUNT()", "SUM()", "AVG()", "MIN()", "MAX()", "COALESCE()", "ISNULL()",
		"NVL()", "CAST()", "CONVERT()", "CASE", "CURRENT_TIMESTAMP", "GETDATE()",
		"SYSDATE", "ROW_NUMBER()", "RANK()", "DENSE_RANK()", "SUBSTRING()", "LOWER()",
		"UPPER()", "TRIM()", "LENGTH()", "LEN()", "ROUND()", "ABS()",
	}
)

// TestGenericBuiltinTermsCoverThePreAxisLists 并集档不丢词。
// 唯一例外是函数档里的 CASE：它同时也在关键字档，加轴前就是重复候选（两条一模一样的
// "CASE"，一条标关键字一条标函数），这一处按方言收窄时一并去掉。
func TestGenericBuiltinTermsCoverThePreAxisLists(t *testing.T) {
	keywords, functions := builtinTerms(textformat.SQLDialectGeneric)
	for _, term := range preAxisKeywords {
		if !containsTerm(keywords, term) {
			t.Errorf("generic 关键字档丢了加轴前就有的 %q", term)
		}
	}
	for _, term := range preAxisFunctions {
		if term == "CASE" {
			if containsTerm(functions, term) {
				t.Error("CASE 仍以函数身份出现，候选会重复两条")
			}
			continue
		}
		if !containsTerm(functions, term) {
			t.Errorf("generic 函数档丢了加轴前就有的 %q", term)
		}
	}
	if !containsTerm(keywords, "CASE") {
		t.Error("CASE 必须仍在关键字档里")
	}
}

// TestBuiltinTermsHaveNoDuplicateCandidates 同一次补全里不该出现两条一样的候选：
// 加轴前 CASE 在两份数组里各一次，弹层连着两行"CASE"，一行标关键字一行标函数。
func TestBuiltinTermsHaveNoDuplicateCandidates(t *testing.T) {
	for _, dialect := range []textformat.SQLDialect{
		textformat.SQLDialectGeneric, textformat.SQLDialectMSSQL, textformat.SQLDialectMySQL,
		textformat.SQLDialectOracle, textformat.SQLDialectPostgres,
		textformat.SQLDialect("nosuch"),
	} {
		keywords, functions := builtinTerms(dialect)
		seen := map[string]string{}
		for _, label := range []struct {
			kind string
			list []string
		}{{"关键字", keywords}, {"函数", functions}} {
			for _, term := range label.list {
				if strings.TrimSpace(term) == "" {
					t.Errorf("方言 %q 的 %s 档有空候选", dialect, label.kind)
					continue
				}
				if prev, dup := seen[term]; dup {
					t.Errorf("方言 %q：%q 同时以 %s 与 %s 出现", dialect, term, prev, label.kind)
				}
				seen[term] = label.kind
			}
		}
	}
}

// TestBuiltinTermsHandOutIndependentSlices 两条各自独立成立的判据。
//
// 判据①「跨方言不串词」：写成 append(builtinKeywordsBase, extra...) 时，一旦 base 有
// 富余容量就会把 extra 写进它的尾部——先取 MSSQL 再取 MySQL，MySQL 就能看到 TOP。
//
// 判据②「调用方拿到的是副本」：有人把"没有 extra 的方言"简化成直接 return base，
// 那么补全层任何一次就地改写都会污染后面所有页签的候选表。
func TestBuiltinTermsHandOutIndependentSlices(t *testing.T) {
	first, _ := builtinTerms(textformat.SQLDialectMSSQL)
	if len(first) == 0 {
		t.Fatal("MSSQL 关键字档为空")
	}
	second, _ := builtinTerms(textformat.SQLDialectMySQL)
	if containsTerm(second, "TOP") {
		t.Fatal("MySQL 档看到了 MSSQL 专有的 TOP：base 切片被 append 改写了")
	}

	original := first[0]
	// 反复取词后长度也必须稳定：被改写过的话第二次会带上别家的 extra。
	want := len(first)
	first[0] = "被调用方就地改写的哨兵"
	again, _ := builtinTerms(textformat.SQLDialectMSSQL)
	if len(again) != want {
		t.Fatalf("词表长度不稳定：%d -> %d", want, len(again))
	}
	if again[0] != original {
		t.Fatalf("返回的是共享底层的切片：改写上一次的结果污染了下一次（%q -> %q）", original, again[0])
	}
}

// TestCompletionCatalogCarriesTheProfileDialect 端到端接线：方言真的挂到了目录上，
// 并据此改变弹层候选。撤掉 view.go 里 catalog.dialect = sqlDialectOf(profile) 这一行，
// Oracle 那一档就会因为落回并集而重新建议 TOP。
func TestCompletionCatalogCarriesTheProfileDialect(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)
	v := NewView()

	cases := []struct {
		name   string
		typ    config.ProfileType
		prefix string
		term   string
		want   bool
	}{
		{"m1", config.ProfileMSSQL, "TO", "TOP", true},
		{"o1", config.ProfileOracle, "TO", "TOP", false},
		{"p1", config.ProfilePostgres, "RE", "RETURNING", true},
		{"m2", config.ProfileMySQL, "RE", "RETURNING", false},
	}
	for _, c := range cases {
		profile := profileOf(c.name, c.typ)
		catalog := v.completionCatalog(profile, "db", "")
		if got := catalog.dialect; got != sqlDialectOf(profile) {
			t.Fatalf("%s: 目录方言 = %q，期望 %q", c.name, got, sqlDialectOf(profile))
		}
		state := completionState{}
		if !state.refresh(c.prefix, len([]rune(c.prefix)), catalog) {
			t.Fatalf("%s: 前缀 %q 没有弹出候选", c.name, c.prefix)
		}
		found := false
		for i := 0; i < state.count; i++ {
			if state.items[i].Text == c.term {
				found = true
			}
		}
		if found != c.want {
			t.Errorf("引擎 %s 下前缀 %q 的候选含 %q = %v，期望 %v（前 %d 条：%s）",
				c.typ, c.prefix, c.term, found, c.want, state.count, joinItems(state))
		}
	}
}

func joinItems(state completionState) string {
	var sb strings.Builder
	for i := 0; i < state.count && i < 12; i++ {
		if i > 0 {
			sb.WriteString(" ")
		}
		sb.WriteString(state.items[i].Text)
	}
	return sb.String()
}

// TestFormatSQLActionFollowsPageProfile 钉的是**动作路径**：工具栏「格式化」真的把页签
// 资产的引擎传给了 FormatSQL。上面几条纯函数用例证不到这一步——调用点漏掉方言入参时，
// 词表再正确也白搭，而症状只是"换行和大写跟连接不匹配"。
// 两家各跑同一句，want/wantAbsent 互为反证：任一档落回并集都会红。
func TestFormatSQLActionFollowsPageProfile(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)
	const in = "select top 1 a from dual"
	cases := []struct {
		name        string
		typ         config.ProfileType
		wantPresent []string
		wantAbsent  []string
	}{
		{"mssql-资产", config.ProfileMSSQL, []string{"TOP"}, []string{"DUAL"}},
		{"oracle-资产", config.ProfileOracle, []string{"DUAL"}, []string{"TOP"}},
	}
	for _, c := range cases {
		config.SetProfiles([]config.ConnectionProfile{*profileOf(c.name, c.typ)})
		v := newTestView()
		page := v.currentPage()
		page.Connection = c.name
		page.Editor.SetText(in)
		v.formatSQL()
		got := page.Editor.Text()
		for _, term := range c.wantPresent {
			if !strings.Contains(got, term) {
				t.Errorf("%s：本家关键字未大写，输出 %q", c.name, got)
			}
		}
		for _, term := range c.wantAbsent {
			if strings.Contains(got, term) {
				t.Errorf("%s：别家关键字被大写（说明没按引擎取词），输出 %q", c.name, got)
			}
		}
	}
	// 没选资产时按并集：这一档不能变成"一个词都不大写"。
	config.SetProfiles(nil)
	v := newTestView()
	page := v.currentPage()
	page.Connection = ""
	page.Editor.SetText(in)
	v.formatSQL()
	if got := page.Editor.Text(); !strings.Contains(got, "TOP") || !strings.Contains(got, "DUAL") {
		t.Fatalf("未连接时未按并集大写：%q", got)
	}
}
