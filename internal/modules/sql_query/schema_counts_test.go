package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

// §6.28 闸门：分类文件夹的总数（「还有 N 条未加载」与右端的 `200/5000`）。
//
// 四层各管一种会分别出错的事：
//   - 层 1 档位表：该不该数、右端那一格写什么、「加载更多…」那一行写什么。
//   - 层 2（心脏）23 对逐字对账：页查询与 COUNT 用的**是不是同一段出处**。这一层跑的是真
//     分发口 `loadCategoryPageFor` 与真 `categoryTotalFor`，闸门自己一句 SQL 都不拼——在测试
//     家里重抄一遍接线的闸门，生产改了它照样绿。
//   - 层 3 条数档：端到端（真 `startLoadNode`）数"这次展开发了几条查询"，钉住"默认档零额外
//     查询""第二页不重数""COUNT 失败展开照旧成功"三条。
//   - 层 4 路径漂移负对照：总数不许动节点名与行路径，也不许混进 Count 的口径。

// ---------- 层 1：档位表 ----------

func TestShouldCountCategoryOnlyOnFirstTruncatedPage(t *testing.T) {
	cases := []struct {
		name    string
		page    schemaPage
		hasMore bool
		want    bool
	}{
		{"首页被截断才数", schemaPage{Limit: 200}, true, true},
		{"没截断不数：这一页就是全部", schemaPage{Limit: 200}, false, false},
		{"第二页不数：总数已经缓在文件夹上", schemaPage{Offset: 200, Limit: 200}, true, false},
		{"搜索档不数：命中上限是另一件事", schemaPage{Limit: 500, NamePattern: "%icd%"}, true, false},
		{"默认档（全部）不数：零额外查询是承诺过的", schemaPage{}, true, false},
		{"默认档且没截断也不数", schemaPage{}, false, false},
	}
	for _, tc := range cases {
		if got := shouldCountCategory(tc.page, tc.hasMore); got != tc.want {
			t.Fatalf("%s：shouldCountCategory(%+v, %t) = %t, want %t", tc.name, tc.page, tc.hasMore, got, tc.want)
		}
	}
}

func TestSchemaNodeCountTextTiers(t *testing.T) {
	cases := []struct {
		name string
		node *SchemaNode
		want string
	}{
		{"nil 节点", nil, ""},
		{"没加载出东西不写数字", &SchemaNode{NodeType: "tables"}, ""},
		{"没截断：写的就是总数", &SchemaNode{Count: 3}, "3"},
		{"截断但没数出总数：只写已加载", &SchemaNode{Count: 200, HasMore: true}, "200"},
		{"截断且数出了总数", &SchemaNode{Count: 200, HasMore: true, Total: 5000}, "200/5000"},
		// 负对照：Total 落后于现实（翻到头、改档位）时不许冒出来。
		{"Total 不大于已加载时按未知处理", &SchemaNode{Count: 200, HasMore: true, Total: 200}, "200"},
		{"翻到头之后过期总数不许出现", &SchemaNode{Count: 260, Total: 5000}, "260"},
	}
	for _, tc := range cases {
		if got := schemaNodeCountText(tc.node); got != tc.want {
			t.Fatalf("%s：schemaNodeCountText(%+v) = %q, want %q", tc.name, tc.node, got, tc.want)
		}
	}
}

func TestWithSchemaMoreRowSaysHowManyAreLeft(t *testing.T) {
	folder := &SchemaNode{Name: "表", Kind: SchemaFolder, NodeType: "tables", Payload: "lingshu", Schema: "dbo"}
	cases := []struct {
		name  string
		total int
		want  string
	}{
		{"数出了总数", 5000, "已加载 200 条，还有 4800 条未加载"},
		{"没数出来就只说已加载", 0, "已加载 200 条"},
		{"正好等于已加载：不许写「还有 0 条」", 200, "已加载 200 条"},
		{"总数比已加载还小（过期）：不许写负数", 40, "已加载 200 条"},
	}
	for _, tc := range cases {
		folder.Total = tc.total
		out := withSchemaMoreRow(folder, tableNodes(200), true)
		if len(out) != 201 {
			t.Fatalf("%s：那一行没挂上（%d 行）", tc.name, len(out))
		}
		if got := out[200].Desc; got != tc.want {
			t.Fatalf("%s：那一行的文案 = %q, want %q", tc.name, got, tc.want)
		}
	}
	// 负对照：没有下一页时那一行整行收掉，而且传进来的旧「加载更多…」要被滤掉
	// （追加语义里 folder.Children 本来就带着上一次那一行）。
	folder.Total = 5000
	stale := append(tableNodes(3), &SchemaNode{Name: schemaNodeMoreName, NodeType: schemaNodeMore})
	if out := withSchemaMoreRow(folder, stale, false); len(out) != 3 {
		t.Fatalf("翻到头之后那一行没被收干净：%d 行", len(out))
	}
}

// TestSchemaSourceNamedKeepsItsArgsIndependent 钉的是 `schemaSource.copy()` 那一句：
// `append(s.args, x)` 在容量够的时候直接写进原数组，于是"出处"里躺着的那份 args 会被名字
// 条件污染，下一次 COUNT 就多发一个绑定值、服务器报"没有对应的参数"。
//
// 今天各家 source 的 args 都是 `cap == len`（append 会重新分配），这个洞在现网上还撞不到；
// 但它是这一颗文件唯一"写错也不报错"的隐蔽处，所以喂一份**有富余容量**的 args 让它必须现形。
func TestSchemaSourceNamedKeepsItsArgsIndependent(t *testing.T) {
	base := schemaSource{from: `FROM t WHERE s = @p1`, hasWhere: true}
	base.args = append(base.args, "dbo", "第二格")[:1] // len 1 / cap 2：正好是"append 会写进原数组"的那一档

	first, firstArgs := base.named(config.ProfileMSSQL, "t.name", "%first%")
	_, secondArgs := base.named(config.ProfileMSSQL, "t.name", "%second%")
	if firstArgs[len(firstArgs)-1] != "%first%" {
		t.Fatalf("第一轮名字条件被后一轮覆盖：先拿到的 %v 现在装着 %v", firstArgs, secondArgs)
	}
	if len(base.args) != 1 || base.args[0] != "dbo" {
		t.Fatalf("名字条件写进了出处自己的 args：%v", base.args)
	}
	if _, countArgs := base.countQuery(); len(countArgs) != 1 || countArgs[0] != "dbo" {
		t.Fatalf("COUNT 的绑定值被污染：%v", countArgs)
	}
	if !strings.Contains(first, " LIKE ") {
		t.Fatalf("named 没接上名字条件：%s", first)
	}
}

// ---------- 层 2：23 对逐字对账 ----------

type countGatePair struct {
	typ  config.ProfileType
	node *SchemaNode
}

// countGateParent 给每一家造一个"能长出分类文件夹"的父节点，字段形状与真树一致
// （名单由 `categoryNodes` 现算，闸门里不手写 23 个 NodeType——手写的那份名单会在
// 加一档分类时静默少对一类）。
func countGateParent(typ config.ProfileType) *SchemaNode {
	switch typ {
	case config.ProfileOracle:
		return &SchemaNode{Name: "LINGSHU", Kind: SchemaFolder, NodeType: "schema", Payload: "LINGSHU", Schema: "LINGSHU"}
	case config.ProfileMySQL:
		return &SchemaNode{Name: "lingshu", Kind: SchemaFolder, NodeType: "database", Payload: "lingshu", Database: "lingshu"}
	case config.ProfilePostgres:
		return &SchemaNode{Name: "public", Kind: SchemaFolder, NodeType: "schema", Payload: "public", Database: "lingshu", Schema: "public"}
	default:
		return &SchemaNode{Name: "dbo", Kind: SchemaFolder, NodeType: "schema", Payload: "lingshu", Database: "lingshu", Schema: "dbo"}
	}
}

func countGatePairs(t *testing.T) []countGatePair {
	t.Helper()
	var out []countGatePair
	for _, typ := range []config.ProfileType{config.ProfileMSSQL, config.ProfileOracle, config.ProfileMySQL, config.ProfilePostgres} {
		for _, folder := range categoryNodes(countGateParent(typ), typ) {
			if !isSchemaCategoryNode(folder.NodeType) {
				t.Fatalf("%s 的 categoryNodes 交回了非分类节点 %q", typ, folder.NodeType)
			}
			out = append(out, countGatePair{typ: typ, node: folder})
		}
	}
	// §6.28 落地时是 23 对（MSSQL 6／Oracle 6／MySQL 5／PG 6）。数字变了必须有人去看分发口。
	if len(out) != 23 {
		t.Fatalf("对账名单 = %d 对，应为 23 对：categoryNodes 加了分类但 schema_counts.go 的 categorySource 没跟上（或相反）", len(out))
	}
	return out
}

// TestCategoryTotalQuerySharesPageQuerySource 是这一批的心脏：每一档分类都跑**真**装载器
// 与**真**总数查询，再逐字核两句话——
//  1. COUNT 就是"同一段出处换个投影"（byte 级相同，含该分类的固定过滤）；
//  2. 页查询里除了那段出处，只多了投影、`ORDER BY` 和分页窗口，**没有第二份 WHERE**。
//
// 这两条立不住的话，界面就会说"共 5000 条、已加载 200 条"而列表其实只有 26 条。
func TestCategoryTotalQuerySharesPageQuerySource(t *testing.T) {
	closeLoggersForTest(t)
	ctx := context.Background()
	for _, pair := range countGatePairs(t) {
		label := fmt.Sprintf("%s/%s", pair.typ, pair.node.NodeType)
		profile := &config.ConnectionProfile{Name: "对账库", Type: pair.typ}
		v := newTestView()
		// 版本钉成 15：PG 的「过程」在低版本压根不发查询（那一条单独立闸），这一层要量的是语句文本。
		v.serverInfos = map[string]ServerInfo{serverInfoCacheKey(profile): {Family: pair.typ, Major: 15}}
		drv, db := openMetadataDB(t, []string{"name"})
		node := pair.node

		src, ok := v.categorySource(node, profile)
		if !ok {
			t.Fatalf("%s 在 categorySource 里没有出处：分类名单与总数分发分叉了", label)
		}
		if _, _, err := v.loadCategoryPageFor(ctx, db, node, profile, schemaPage{Limit: 2}); err != nil {
			t.Fatalf("%s 页查询失败：%v", label, err)
		}
		// 假结果集里 COUNT 读不到整数（返回的是空行集），这一层要的是**发出去的那条语句**，
		// 读不到不代表没发；"发了几条"由层 3 端到端钉。
		v.categoryTotalFor(ctx, db, node, profile, schemaPage{Limit: 2}, true)

		calls := drv.recorded()
		if len(calls) != 2 {
			t.Fatalf("%s 应当恰好发两条（页 + COUNT），得到 %d 条：%s", label, len(calls), dumpRecorded(calls))
		}
		pageCall, countCall := calls[0], calls[1]

		if want := "SELECT COUNT(*) " + src.from; countCall.query != want {
			t.Errorf("%s 的总数查询与出处不是同一段字节：\n got %s\nwant %s", label, countCall.query, want)
		}
		if n := strings.Count(pageCall.query, src.from); n != 1 {
			t.Errorf("%s 的页查询里那段出处出现了 %d 次（应恰好一次，否则两段的真值各说一套）：\n%s", label, n, pageCall.query)
			continue
		}
		head := strings.Index(pageCall.query, src.from)
		if !strings.HasPrefix(strings.TrimSpace(pageCall.query[:head]), "SELECT") {
			t.Errorf("%s 的页查询在那段出处之前不是投影：%s", label, pageCall.query)
		}
		tail := strings.TrimSpace(pageCall.query[head+len(src.from):])
		// 出处之后只许是「`ORDER BY …` ＋分页窗口」。**ORDER BY 是必须的**：这一档跑的就是
		// 带窗口的页查询（Limit:2），而没有排序的 `OFFSET/FETCH` 在四家都是未定义顺序
		// （P1 那一格：原先这里允许 tail 直接以 OFFSET/LIMIT 开头，五颗不排序的装载器就这么绿着）。
		if !strings.HasPrefix(tail, "ORDER BY") {
			t.Errorf("%s 的出处之后挂的不是 ORDER BY（要么是没排序的窗口、要么是第二份过滤/投影，总数与列表会分叉）：%q", label, tail)
		}
		if strings.Contains(tail, "WHERE") || strings.Contains(tail, " FROM ") {
			t.Errorf("%s 的出处之外还有第二处 WHERE/FROM：总数数的不是这一段查询：%q", label, tail)
		}
		// 出处**自己**也只能有一段 WHERE（固定过滤与 schema 过滤之间用 AND 相连）。
		// 写成两处 WHERE 时页查询与 COUNT 会一起带上，逐字对账那几条全都看不出来
		// （变异 M25 实测：把 ` AND s.name` 改成 ` WHERE s.name` 对账照样全绿）。
		if n := whereCount(src.from); n > 1 {
			t.Errorf("%s 的出处里有 %d 处 WHERE（真库上是语法错，而两条查询一起错所以对账看不见）：\n%s", label, n, src.from)
		}
		// 出处里混进反斜杠＝有颗 raw literal 把 `\n` 当成了转义（Go 的反引号串不解转义）。
		// 这一档落地时 `mysqlTriggersSource` 就写过 `TRIGGERS\nWHERE`，两条查询一起带上怪字符，
		// 而按子串比的断言两边同时错、照样绿——只有把"语句里不许有反斜杠"单独钉住才抓得住。
		for name, stmt := range map[string]string{"页查询": pageCall.query, "总数查询": countCall.query} {
			if strings.Contains(stmt, `\`) {
				t.Errorf("%s 的%s里带了反斜杠（raw literal 里写了 \\n 这一类）：\n%s", label, name, stmt)
			}
		}

		// 绑定值：COUNT 的那一份必须是页查询那份的**前缀**，尾巴两格才是分页窗口。
		if len(pageCall.args) != len(countCall.args)+2 {
			t.Errorf("%s 的绑定值条数不对：页 %v / COUNT %v（分页窗口只该多两个值）", label, pageCall.args, countCall.args)
			continue
		}
		for i := range countCall.args {
			if pageCall.args[i] != countCall.args[i] {
				t.Errorf("%s 的第 %d 个绑定值两边不同：页 %v / COUNT %v", label, i, pageCall.args, countCall.args)
			}
		}
		tailArgs := pageCall.args[len(pageCall.args)-2:]
		if !isWindowPair(tailArgs, 0, 3) {
			t.Errorf("%s 的尾巴两个绑定值不是探测窗口 {0, 3}：%v", label, tailArgs)
		}

		assertPlaceholderArity(t, label, pair.typ, pageCall.query, len(pageCall.args))
		assertPlaceholderArity(t, label, pair.typ, countCall.query, len(countCall.args))
	}
}

// TestServerNameConditionAppliedBeforeOrderBy 钉的是取证时抓到的一颗在产缺陷：两颗 MSSQL
// 装载器（表／视图）原先把 `ORDER BY` 先拼上，搜索档发出去的是
// `… ORDER BY t.name AND LOWER(…) LIKE …`——真库上是语法错，而按子串判的旧闸门恒绿。
// 七颗触发器／序列装载器则原先压根不接名字条件（搜 icd 会挂出满页无关触发器）。
func TestServerNameConditionAppliedBeforeOrderBy(t *testing.T) {
	closeLoggersForTest(t)
	ctx := context.Background()
	page := schemaPage{Limit: 2, NamePattern: "%abc%"}
	for _, pair := range countGatePairs(t) {
		label := fmt.Sprintf("%s/%s", pair.typ, pair.node.NodeType)
		profile := &config.ConnectionProfile{Name: "对账库", Type: pair.typ}
		v := newTestView()
		v.serverInfos = map[string]ServerInfo{serverInfoCacheKey(profile): {Family: pair.typ, Major: 15}}
		drv, db := openMetadataDB(t, []string{"name"})
		node := pair.node

		children, _, err := v.loadCategoryPageFor(ctx, db, node, profile, page)
		if err != nil {
			t.Fatalf("%s 搜索档页查询失败：%v", label, err)
		}
		call := lastCall(t, drv)
		query := call.query
		like := strings.Index(query, "LIKE")
		if like < 0 {
			t.Fatalf("%s 的搜索档没把名字条件交给服务端（PG 是 ILIKE，其余三家是 LIKE）：\n%s", label, query)
		}
		if ord := strings.Index(query, "ORDER BY"); ord >= 0 && like > ord {
			t.Fatalf("%s 把名字条件拼到了 ORDER BY 之后，真库上这句是语法错：\n%s", label, query)
		}
		// 服务端命中行不许被客户端那层再滤一次（口径：markSchemaSearchMatches）。
		for _, child := range children {
			if child != nil && !child.NameMatch {
				t.Fatalf("%s 的搜索命中行没被标 NameMatch：%s", label, child.Name)
			}
		}
		assertPlaceholderArity(t, label, pair.typ, query, len(call.args))

		// 名字条件的**接法**：出处里已经有 WHERE 就必须用 ` AND ` 接（判反了就是
		// `… WHERE s.name = @p1 WHERE LOWER(…)`，真库上"Incorrect syntax near 'WHERE'"，
		// 界面上是"搜索这一档打不开"）。层 2 的对账跑的是非搜索档，`cond` 是空串、
		// 这一支压根走不到，所以必须在这里单独钉。
		//
		// 期望值从**出处文本**推，不从 `hasWhere` 那颗旗标推：拿旗标当期望，旗标写反时
		// 闸门跟着一起反就成了恒绿（变异 M13 第一次跑就是这么逃掉的）。
		src, srcOK := v.categorySource(node, profile)
		if !srcOK {
			t.Fatalf("%s 在 categorySource 里没有出处", label)
		}
		head := strings.Index(query, src.from)
		if head < 0 {
			t.Fatalf("%s 的搜索档没带上出处原文：\n%s", label, query)
		}
		whereInSource := whereCount(src.from)
		wantJoiner, wantWhere := " WHERE ", 1
		if whereInSource > 0 {
			wantJoiner, wantWhere = " AND ", whereInSource
		}
		if joined := query[head+len(src.from):]; !strings.HasPrefix(joined, wantJoiner) {
			t.Errorf("%s 的名字条件接法不对（出处含 %d 处 WHERE，应接 %q）：%q", label, whereInSource, wantJoiner, joined)
		}
		if got := whereCount(query); got != wantWhere {
			t.Errorf("%s 的搜索档有 %d 处 WHERE，按出处（%d 处）该是 %d 处：%s", label, got, whereInSource, wantWhere, query)
		}

		// 搜索档不数总数（口径 ②），而且多发一条就是白跑一趟服务器。
		v.categoryTotalFor(ctx, db, node, profile, page, true)
		if got := drv.recorded(); len(got) != 1 {
			t.Fatalf("%s 的搜索档多发了查询（应当只有页查询那一条）：%s", label, dumpRecorded(got))
		}
	}

	// 另一半：出处里**没有** WHERE 的那一路（MSSQL 从库级展开「序列」时不带 schema 过滤）。
	// 上面 23 对的父节点都带 schema，出处一律有 WHERE ⇒「该用 WHERE 接」那一支在它们身上是
	// 恒绿的，必须单独喂一个不带 schema 的节点才证得到（判反的两种方向各钉一处）。
	{
		dbProfile := &config.ConnectionProfile{Name: "对账库", Type: config.ProfileMSSQL}
		pooled := newTestView()
		pooled.serverInfos = map[string]ServerInfo{serverInfoCacheKey(dbProfile): {Family: config.ProfileMSSQL, Major: 15}}
		bareDrv, bareDB := openMetadataDB(t, []string{"name"})
		bare := &SchemaNode{Name: "序列", Kind: SchemaFolder, NodeType: "sequences", Payload: "lingshu", Database: "lingshu"}
		src, ok := pooled.categorySource(bare, dbProfile)
		if !ok {
			t.Fatal("库级展开的「序列」在 categorySource 里没有出处")
		}
		if whereCount(src.from) != 0 {
			t.Fatalf("这一档要的就是「出处没有 WHERE」那一路，实得出处：%s", src.from)
		}
		if _, _, err := pooled.loadCategoryPageFor(ctx, bareDB, bare, dbProfile, page); err != nil {
			t.Fatalf("库级「序列」搜索档加载失败：%v", err)
		}
		query := lastCall(t, bareDrv).query
		head := strings.Index(query, src.from)
		if head < 0 || !strings.HasPrefix(query[head+len(src.from):], " WHERE ") {
			t.Fatalf("出处没有 WHERE 时名字条件必须自己带一个 WHERE：\n%s", query)
		}
		if got := whereCount(query); got != 1 {
			t.Fatalf("搜索档长出了第二处 WHERE（实得 %d 处）：\n%s", got, query)
		}
	}
}

// TestPostgresLegacyServerSendsNoProcedureQueries 是"交回 false 的那一路"：PG 11 以前没有
// prokind，「存储过程」这一档在旧服务器上压根没有这种对象——页查询与 COUNT 都该一条不发
// （发出去是 42703，界面上多一个"过程这一档打不开"）。
//
// 同一台旧服务器上的「函数」那一档做正对照：否则这条闸门只是"什么都没跑"的恒绿。
func TestPostgresLegacyServerSendsNoProcedureQueries(t *testing.T) {
	closeLoggersForTest(t)
	profile := &config.ConnectionProfile{Name: "旧库", Type: config.ProfilePostgres}
	v := newTestView()
	v.serverInfos = map[string]ServerInfo{serverInfoCacheKey(profile): {Family: config.ProfilePostgres, Major: 9}}
	drv, db := openMetadataDB(t, []string{"name"})
	ctx := context.Background()

	folders := categoryNodes(countGateParent(config.ProfilePostgres), config.ProfilePostgres)
	var procedures, functions *SchemaNode
	for _, folder := range folders {
		switch folder.NodeType {
		case "procedures":
			procedures = folder
		case "functions":
			functions = folder
		}
	}
	if procedures == nil || functions == nil {
		t.Fatal("categoryNodes 没交回 PG 的「函数」「存储过程」两档")
	}
	if _, _, err := v.loadCategoryPageFor(ctx, db, procedures, profile, schemaPage{Limit: 200}); err != nil {
		t.Fatalf("旧服务器上「存储过程」应当交回空列表而不是报错：%v", err)
	}
	if _, ok := v.categoryTotalFor(ctx, db, procedures, profile, schemaPage{Limit: 200}, true); ok {
		t.Fatal("旧服务器上没有这种对象，总数不该数（ok 为真意味着发出去了查询）")
	}
	if got := drv.recorded(); len(got) != 0 {
		t.Fatalf("低版本「存储过程」发了 %d 条查询，应为 0：%s", len(got), dumpRecorded(got))
	}

	if _, _, err := v.loadCategoryPageFor(ctx, db, functions, profile, schemaPage{Limit: 200}); err != nil {
		t.Fatalf("同一台旧服务器上的「函数」应当照旧加载：%v", err)
	}
	v.categoryTotalFor(ctx, db, functions, profile, schemaPage{Limit: 200}, true)
	if got := drv.recorded(); len(got) != 2 {
		t.Fatalf("同一档服务器上「函数」发了 %d 条，应为 2（页 + COUNT）：%s", len(got), dumpRecorded(got))
	}
}

// ---------- 层 3：条数档（端到端） ----------

func TestTruncatedFirstPageCountsTotalOnce(t *testing.T) {
	v, _, drv := countLoadFixture(t,
		tableSet(countPageRows(testSchemaPageSize+1)),
		totalSet(5000),
	)
	folder := tablesFolder()
	root := pagingRoot(folder)
	v.schemaRoot = root
	path := "root/分页库/表"

	v.startLoadNode(folder, path)
	waitForSchemaLoad(t, v, func() bool { return !v.loading[path] })

	calls := drv.recorded()
	if len(calls) != 2 {
		t.Fatalf("被截断的首页该发两条（页 + COUNT），得到 %d 条：%s", len(calls), dumpRecorded(calls))
	}
	if !strings.HasPrefix(calls[1].query, "SELECT COUNT(*) ") {
		t.Fatalf("第二条不是总数查询：%s", calls[1].query)
	}
	if len(calls[1].args) != 1 || calls[1].args[0] != driver.Value("dbo") {
		t.Fatalf("COUNT 的绑定值 = %v，期望只有 schema 那一个（分页参数不许带进总数）", calls[1].args)
	}
	if folder.Total != 5000 {
		t.Fatalf("总数没落到节点上：%d", folder.Total)
	}
	if folder.Count != testSchemaPageSize || countSchemaObjects(folder) != testSchemaPageSize {
		t.Fatalf("Count = %d，应为已加载的 200（总数不进 Count，口径 ④）", folder.Count)
	}
	if !folder.HasMore || !folder.Loaded {
		t.Fatalf("展开状态不对：HasMore=%t Loaded=%t", folder.HasMore, folder.Loaded)
	}
	if got := schemaNodeCountText(folder); got != "200/5000" {
		t.Fatalf("右端那一格 = %q, want 200/5000", got)
	}
	more := folder.Children[len(folder.Children)-1]
	if more.NodeType != schemaNodeMore || more.Desc != "已加载 200 条，还有 4800 条未加载" {
		t.Fatalf("那一行的文案不对：%+v", more)
	}
	if !strings.Contains(v.status, "共 5000 条") || !strings.Contains(v.status, "已加载 200 条") {
		t.Fatalf("状态栏没说这一页被截断：%q", v.status)
	}
}

func TestUntruncatedFirstPageSendsNoCountQuery(t *testing.T) {
	v, _, drv := countLoadFixture(t, tableSet(countPageRows(3)), totalSet(5000))
	folder := tablesFolder()
	v.schemaRoot = pagingRoot(folder)
	path := "root/分页库/表"

	v.startLoadNode(folder, path)
	waitForSchemaLoad(t, v, func() bool { return !v.loading[path] })

	if calls := drv.recorded(); len(calls) != 1 {
		t.Fatalf("这一页就是全部，却发了 %d 条：%s", len(calls), dumpRecorded(calls))
	}
	if folder.Total != 0 || folder.HasMore {
		t.Fatalf("没截断却挂了总数/下一页：Total=%d HasMore=%t", folder.Total, folder.HasMore)
	}
	if got := schemaNodeCountText(folder); got != "3" {
		t.Fatalf("右端那一格 = %q, want 3", got)
	}
	if strings.Contains(v.status, "共") {
		t.Fatalf("没截断却对用户报了总数：%q", v.status)
	}
}

// TestCountFailureKeepsExpansionSucceeded 是口径 ③：总数那一条查询只是给说明文字用的，
// 它挂了不能让整个分类文件夹打不开——现场看到的应该是"少了个数字"，不是"表这一档点不开"。
func TestCountFailureKeepsExpansionSucceeded(t *testing.T) {
	v, _, drv := countLoadFixture(t,
		tableSet(countPageRows(testSchemaPageSize+1)),
		// 第二条查询交回空结果集：真库上等价于报错或超时（读不到那一行）。
		scriptedResultSet{columns: []string{"cnt"}},
	)
	folder := tablesFolder()
	v.schemaRoot = pagingRoot(folder)
	path := "root/分页库/表"

	v.startLoadNode(folder, path)
	waitForSchemaLoad(t, v, func() bool { return !v.loading[path] })

	if calls := drv.recorded(); len(calls) != 2 {
		t.Fatalf("应当发了页查询与那条失败的 COUNT，得到 %d 条：%s", len(calls), dumpRecorded(calls))
	}
	if !folder.Loaded || !folder.HasMore || len(folder.Children) != testSchemaPageSize+1 {
		t.Fatalf("总数失败把展开也带坏了：Loaded=%t HasMore=%t 行数=%d", folder.Loaded, folder.HasMore, len(folder.Children))
	}
	if folder.Total != 0 {
		t.Fatalf("COUNT 失败却写出了总数：%d", folder.Total)
	}
	if got := schemaNodeCountText(folder); got != "200" {
		t.Fatalf("右端那一格 = %q, want 200（未知档只写已加载）", got)
	}
	more := folder.Children[len(folder.Children)-1]
	if more.Desc != "已加载 200 条" {
		t.Fatalf("总数未知时那一行不该编出「还有 N 条」：%q", more.Desc)
	}
	if strings.Contains(v.status, "共") {
		t.Fatalf("数不到总数却在状态栏报了个数：%q", v.status)
	}
}

func TestCountQuerySkippedTiers(t *testing.T) {
	cases := []struct {
		name      string
		page      schemaPage
		wantCalls int
		wantTotal int
	}{
		{"首页截断才数", schemaPage{Limit: testSchemaPageSize}, 2, 5000},
		{"第二页不重数", schemaPage{Offset: 200, Limit: testSchemaPageSize}, 1, 0},
		{"搜索档不数", schemaPage{Limit: testSchemaPageSize, NamePattern: "%icd%"}, 1, 0},
		{"默认档（全部）零额外查询", schemaPage{}, 1, 0},
	}
	for _, tc := range cases {
		v, profile, drv := countLoadFixture(t, tableSet(countPageRows(testSchemaPageSize+1)), totalSet(5000))
		folder := tablesFolder()
		children, hasMore, total, err := v.loadNodeChildrenData(context.Background(), folder, profile, tc.page)
		if err != nil {
			t.Fatalf("%s：%v", tc.name, err)
		}
		calls := drv.recorded()
		if len(calls) != tc.wantCalls {
			t.Fatalf("%s：发了 %d 条，want %d：%s", tc.name, len(calls), tc.wantCalls, dumpRecorded(calls))
		}
		if total != tc.wantTotal {
			t.Fatalf("%s：总数 = %d, want %d", tc.name, total, tc.wantTotal)
		}
		if tc.wantCalls == 2 && !strings.HasPrefix(calls[1].query, "SELECT COUNT(*) ") {
			t.Fatalf("%s：第二条不是总数查询：%s", tc.name, calls[1].query)
		}
		// 默认档那一条要连着证明"没截断"：全量回来时界面不该说还有更多。
		if tc.wantCalls == 1 && tc.page.Limit == 0 && (hasMore || len(children) != testSchemaPageSize+1) {
			t.Fatalf("%s：全量档该把 201 条都交回且没有下一页（hasMore=%t 行数=%d）", tc.name, hasMore, len(children))
		}
	}
}

// ---------- 层 4：路径漂移负对照 ----------

func TestTotalNeverMovesRowPathOrCount(t *testing.T) {
	folder := tablesFolder()
	root := pagingRoot(folder)
	before := schemaPathSegment(folder)
	folder.Total = 5000
	if after := schemaPathSegment(folder); after != before {
		t.Fatalf("总数写进了路径键（%q → %q）：行路径整体漂移，展开状态与「加载更多」的回查都会错位", before, after)
	}
	if folder.Name != "表" {
		t.Fatalf("节点名被总数改了：%q", folder.Name)
	}
	if got := schemaNodeByRowPath(root, "root/分页库/表"); got != folder {
		t.Fatal("按行路径回查不到这个文件夹了")
	}

	kids := make([]*SchemaNode, 0, testSchemaPageSize)
	for _, row := range countPageRows(testSchemaPageSize) {
		kids = append(kids, &SchemaNode{Name: row[0].(string), Kind: SchemaTable, NodeType: "table"})
	}
	folder.Children = withSchemaMoreRow(folder, kids, true)
	folder.Count = countSchemaObjects(folder)
	if folder.Count != testSchemaPageSize {
		t.Fatalf("Count = %d，期望 200（总数不许算进已加载条数）", folder.Count)
	}
	if len(folder.Children) != testSchemaPageSize+1 {
		t.Fatalf("行数 = %d，期望 201（200 条对象 + 那一行）", len(folder.Children))
	}
	if last := folder.Children[testSchemaPageSize]; last.Name != schemaNodeMoreName || schemaPathSegment(last) != schemaNodeMoreName {
		t.Fatalf("「加载更多…」那一行的名字带了数字：%q", last.Name)
	}
}

// TestSchemaRowDrawsTheCountText 是接线闸门：右端那一格必须**只**从 schemaNodeCountText 取值。
// 纯函数档位对了、渲染处各写一套的话，界面上的数字照样是错的（先例：
// TestTableChildrenDispatchIsWired 也用源码扫描）。
func TestSchemaRowDrawsTheCountText(t *testing.T) {
	raw, err := os.ReadFile("view.go")
	if err != nil {
		t.Fatal(err)
	}
	sites, wired := 0, 0
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.Contains(line, "v.schemaNode(gtx, th, expander") {
			continue
		}
		sites++
		if strings.Contains(line, "schemaNodeCountText(node)") {
			wired++
		}
	}
	if sites < 2 {
		t.Fatalf("只扫到 %d 处对象行渲染调用（两处：文件夹与叶子），渲染那层换形状了", sites)
	}
	if wired != sites {
		t.Fatalf("%d 处渲染里有 %d 处没走 schemaNodeCountText：那一格的数字会各说一套", sites, sites-wired)
	}
}

// TestStaleTotalIsClearedWhenBranchResets 钉"退回未加载"那两条路都总数一起退：
// 档位从 200 换成别的（`dropPartialPagedBranches`）与单节点刷新（`startNodeRefresh`）。
// 留着旧数字的话，"还没重新数"的那一支会在界面上继续说"共 5000 条"——而树上正挂着别的东西。
func TestStaleTotalIsClearedWhenBranchResets(t *testing.T) {
	// ① 改档位。
	v := newTestView()
	folder := tablesFolder()
	folder.Loaded, folder.Expanded, folder.HasMore = true, true, true
	folder.Total, folder.Count = 5000, testSchemaPageSize
	folder.Children = withSchemaMoreRow(folder, tableNodes(testSchemaPageSize), true)
	v.schemaRoot = pagingRoot(folder)
	v.SetSchemaPageLimit(testSchemaPageSize + 50)
	if folder.Total != 0 {
		t.Fatalf("退回未加载的分类仍挂着旧总数：%d", folder.Total)
	}

	// ② 单节点刷新：这一层马上要被整批换掉，旧总数在刷新落地之前不许继续用。
	v2, _, drv2 := countLoadFixture(t, tableSet(countPageRows(3)), totalSet(5000))
	refresh := tablesFolder()
	refresh.Loaded, refresh.Expanded = true, true
	refresh.Total, refresh.Count = 5000, 1
	refresh.Children = []*SchemaNode{{Name: "t1", Kind: SchemaTable, NodeType: "table"}}
	v2.schemaRoot = pagingRoot(refresh)
	path := "root/分页库/表"
	v2.startNodeRefresh(refresh, path)
	if refresh.Total != 0 {
		t.Fatalf("刷新没有清掉旧总数：%d", refresh.Total)
	}
	// 这一支只有 3 条、没被截断 ⇒ 刷新落地之后总数也该保持未知（不是把 5000 又写回来）。
	waitForSchemaLoad(t, v2, func() bool { return !v2.loading[path] })
	if refresh.Total != 0 {
		t.Fatalf("未截断的刷新把旧总数写了回来：%d", refresh.Total)
	}
	if calls := drv2.recorded(); len(calls) != 1 {
		t.Fatalf("刷新这一层该只发一条目录查询，得到 %d 条：%s", len(calls), dumpRecorded(calls))
	}
}

// ---------- 夹具与 helper ----------

func tablesFolder() *SchemaNode {
	return &SchemaNode{
		Name: "表", Kind: SchemaFolder, NodeType: "tables",
		Payload: "lingshu", Database: "lingshu", Schema: "dbo", Connection: "分页库",
	}
}

func countPageRows(n int) [][]driver.Value {
	rows := make([][]driver.Value, 0, n)
	for i := 0; i < n; i++ {
		rows = append(rows, []driver.Value{fmt.Sprintf("t%d", i+1)})
	}
	return rows
}

func tableSet(rows [][]driver.Value) scriptedResultSet {
	return scriptedResultSet{columns: []string{"name"}, rows: rows}
}

func totalSet(total int64) scriptedResultSet {
	return scriptedResultSet{columns: []string{"cnt"}, rows: [][]driver.Value{{total}}}
}

func tableNodes(n int) []*SchemaNode {
	out := make([]*SchemaNode, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, &SchemaNode{Name: fmt.Sprintf("t%d", i+1), Kind: SchemaTable, NodeType: "table"})
	}
	return out
}

// countLoadFixture 起一份"树 + 已塞进热池的脚本化连接"的现场：这条连接按**第几次查询**
// 回不同结果集，所以"这次展开发了几条、每条是什么"是可数的。版本先钉住——既让能力表说
// 这台能分页，也让 ensureServerInfo 不再多发一条版本探测（否则条数就掺进了别的东西）。
func countLoadFixture(t *testing.T, sets ...scriptedResultSet) (*View, *config.ConnectionProfile, *tableChildDriver) {
	t.Helper()
	closeLoggersForTest(t)
	drv, db := openTableChildDB(t, sets...)
	profile := &config.ConnectionProfile{Name: "分页库", Type: config.ProfileMSSQL, Host: "h", Port: 1433, User: "sa"}
	config.SetProfiles([]config.ConnectionProfile{*profile})
	t.Cleanup(func() { config.SetProfiles(nil) })
	v := newTestView()
	driverName, dsn, err := v.buildDSN(profile)
	if err != nil {
		t.Fatal(err)
	}
	v.schemaDBMu.Lock()
	if v.schemaDBs == nil {
		v.schemaDBs = make(map[string]*sql.DB)
	}
	v.schemaDBs[schemaDBCacheKey(profile, driverName, dsn)] = db
	v.schemaDBMu.Unlock()
	t.Cleanup(v.closeSchemaDBs)
	v.serverInfos = map[string]ServerInfo{serverInfoCacheKey(profile): {Family: config.ProfileMSSQL, Major: 16}}
	v.SetSchemaPageLimit(testSchemaPageSize)
	return v, profile, drv
}

// isWindowPair 报告两个绑定值是不是 {offset, limit} 这一对（PG 把 limit 放在前面，
// 其余三家是 offset 在前，两家都要能过）。
func isWindowPair(args []driver.Value, offset, limit int64) bool {
	if len(args) != 2 {
		return false
	}
	first, ok1 := args[0].(int64)
	second, ok2 := args[1].(int64)
	if !ok1 || !ok2 {
		return false
	}
	return (first == offset && second == limit) || (first == limit && second == offset)
}

var (
	mssqlPlaceholderRE    = regexp.MustCompile(`@p(\d+)`)
	oraclePlaceholderRE   = regexp.MustCompile(`:(\d+)`)
	postgresPlaceholderRE = regexp.MustCompile(`\$(\d+)`)
	whereTokenRE          = regexp.MustCompile(`\bWHERE\b`)
)

// whereCount 数一句 SQL 里的 **WHERE 关键字**个数。出处常常跨行（`…\nWHERE n.nspname = $1`），
// 所以不能用带空格的 `" WHERE "` 子串去数——那样 PG 那几颗会数成 0，接法断言就在它们身上恒绿。
func whereCount(stmt string) int {
	return len(whereTokenRE.FindAllString(stmt, -1))
}

// assertPlaceholderArity 数一句 SQL 里的占位符，要求它与绑定值个数相等且编号 1..n 不重不漏。
// 这是"出处 + 名字条件 + 分页窗口三段各自编号"这套拼接唯一可离线核对的证据：错了在真库上
// 是"参数没对应上"，在界面上是"这一档打不开"。
func assertPlaceholderArity(t *testing.T, label string, typ config.ProfileType, query string, args int) {
	t.Helper()
	var nums []int
	if typ == config.ProfileMySQL {
		// MySQL 的 `?` 不带编号：位置由它在 args 里的次序决定，只能数个数。
		nums = make([]int, 0, strings.Count(query, "?"))
		for i := 1; i <= strings.Count(query, "?"); i++ {
			nums = append(nums, i)
		}
	} else {
		re := mssqlPlaceholderRE
		switch typ {
		case config.ProfileOracle:
			re = oraclePlaceholderRE
		case config.ProfilePostgres:
			re = postgresPlaceholderRE
		}
		seen := map[int]bool{}
		for _, match := range re.FindAllStringSubmatch(query, -1) {
			value, err := strconv.Atoi(match[1])
			if err != nil {
				continue
			}
			seen[value] = true
		}
		nums = make([]int, 0, len(seen))
		for n := range seen {
			nums = append(nums, n)
		}
		sort.Ints(nums)
	}
	if len(nums) != args {
		t.Errorf("%s 的占位符 %d 个、绑定值 %d 个对不上：%s", label, len(nums), args, query)
		return
	}
	if typ == config.ProfileMySQL {
		return
	}
	for i := 1; i <= args; i++ {
		if i > len(nums) || nums[i-1] != i {
			t.Errorf("%s 的占位符编号不是 1..%d 连续（实得 %v）：%s", label, args, nums, query)
			return
		}
	}
}

func dumpRecorded(calls []recordedCall) string {
	parts := make([]string, 0, len(calls))
	for _, call := range calls {
		parts = append(parts, call.query)
	}
	return strings.Join(parts, " || ")
}
