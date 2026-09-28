package sql_query

import (
	"context"
	"database/sql/driver"
	"os"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// §6.21.17 第二件「服务端名字搜索」的闸门。四层：
//
//	① 纯函数：LIKE 模式怎么拼（转义三个字符、两端加 %、trim）、
//	   四家的条件片段与绑定值、总数上限的裁剪、命中行的"客户端不再判"这条；
//	② 脚本化驱动：四家各一条装载器 + PG 低版本那一档，验"条件真进 SQL、占位符编号跟着
//	   已有参数走、绑定值就是那个模式、回来的行打上了 NameMatch"；
//	③ 白盒：写回树时 SearchFilled 只标在四个分类文件夹上、撞上限时状态栏有话说；
//	④ 接线扫描：全局搜索那一处**必须**把搜索页交给装载器（漏了这一句，整个第二件是空转）。

func TestSchemaSearchPatternEscapesWildcards(t *testing.T) {
	cases := []struct{ raw, want string }{
		{"", ""},
		{"   ", ""},
		{"ord", "%ord%"},
		{"  orders  ", "%orders%"},
		// 名字里 `_` 是常态（`ICD10_CODE`）：不转义就会当通配符，静默多出一堆别的名字。
		{"ICD10_CODE", "%ICD10!_CODE%"},
		{"50%", "%50!%%"},
		// 转义字符自己也要能当字面量：`!` 要翻成 `!!`。
		{"a!b", "%a!!b%"},
	}
	for _, tc := range cases {
		if got := schemaSearchPattern(tc.raw); got != tc.want {
			t.Errorf("schemaSearchPattern(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestNameSearchConditionPerDialect(t *testing.T) {
	cases := []struct {
		name    string
		family  config.ProfileType
		column  string
		pattern string
		first   int
		want    string
		wantArg []interface{}
	}{
		{
			name: "MSSQL 编号跟着已有参数走", family: config.ProfileMSSQL, column: "o.name",
			pattern: "%Ord%", first: 3, want: `LOWER(o.name) LIKE LOWER(@p3) ESCAPE '!'`, wantArg: []interface{}{"%Ord%"},
		},
		{
			name: "Oracle 用 :N", family: config.ProfileOracle, column: "TABLE_NAME",
			pattern: "%Ord%", first: 2, want: `LOWER(TABLE_NAME) LIKE LOWER(:2) ESCAPE '!'`, wantArg: []interface{}{"%Ord%"},
		},
		{
			name: "MySQL 的 ? 不带编号", family: config.ProfileMySQL, column: "ROUTINE_NAME",
			pattern: "%Ord%", first: 9, want: `LOWER(ROUTINE_NAME) LIKE LOWER(?) ESCAPE '!'`, wantArg: []interface{}{"%Ord%"},
		},
		{
			name: "PG 用 ILIKE", family: config.ProfilePostgres, column: "c.relname",
			pattern: "%Ord%", first: 2, want: `c.relname ILIKE $2 ESCAPE '!'`, wantArg: []interface{}{"%Ord%"},
		},
		{
			name: "空模式不发条件", family: config.ProfileMSSQL, column: "o.name", first: 1, want: "",
		},
	}
	for _, tc := range cases {
		got, args := nameSearchCondition(tc.family, tc.column, tc.pattern, tc.first)
		if got != tc.want {
			t.Errorf("%s：条件 = %q, want %q", tc.name, got, tc.want)
		}
		if len(args) != len(tc.wantArg) {
			t.Fatalf("%s：绑定值 = %v, want %v", tc.name, args, tc.wantArg)
		}
		for i := range args {
			if args[i] != tc.wantArg[i] {
				t.Errorf("%s：第 %d 个绑定值 = %v, want %v", tc.name, i, args[i], tc.wantArg[i])
			}
		}
	}
}

// TestClipSearchUpdatesCapsTotalMatches：上限是**总数**（很多个 schema 各自回满 500 条时，
// 单条查询的上限挡不住），超出的那一路整条不挂——留一个"展开着但没有孩子"的空文件夹
// 比不挂它更难看。
func TestClipSearchUpdatesCapsTotalMatches(t *testing.T) {
	mkUpdate := func(name string, n int) schemaSearchUpdate {
		children := make([]*SchemaNode, 0, n)
		for i := 0; i < n; i++ {
			children = append(children, &SchemaNode{Name: name, NameMatch: true})
		}
		return schemaSearchUpdate{node: &SchemaNode{Name: name, NodeType: "tables"}, children: children}
	}

	// 没到上限：一条都不动，也不报截断。
	updates := []schemaSearchUpdate{mkUpdate("a", 3), mkUpdate("b", 2)}
	out, truncated := clipSearchUpdates(updates, 10, false)
	if truncated || len(out) != 2 || len(out[0].children) != 3 || len(out[1].children) != 2 {
		t.Fatalf("没到上限却动了：truncated=%t out=%d", truncated, len(out))
	}

	// 上限落在第二条中间：第一条原样、第二条被截、总共正好 4 条。
	updates = []schemaSearchUpdate{mkUpdate("a", 3), mkUpdate("b", 2), mkUpdate("c", 1)}
	out, truncated = clipSearchUpdates(updates, 4, false)
	if !truncated {
		t.Fatal("裁了却没报截断：状态栏那一句就不会出现")
	}
	if len(out) != 2 || len(out[0].children) != 3 || len(out[1].children) != 1 {
		t.Fatalf("裁剪结果不对：out=%d 第一条=%d 第二条=%d", len(out), len(out[0].children), len(out[1].children))
	}

	// 第一条就吃满上限：后面一条都不挂。
	updates = []schemaSearchUpdate{mkUpdate("a", 5), mkUpdate("b", 2)}
	out, truncated = clipSearchUpdates(updates, 5, false)
	if !truncated || len(out) != 1 {
		t.Fatalf("吃满之后还挂了后面的：truncated=%t out=%d", truncated, len(out))
	}

	// 上游已经报过截断（单条查询撞上限）时，裁剪这一层不许把它抹平。
	if _, truncated = clipSearchUpdates([]schemaSearchUpdate{mkUpdate("a", 1)}, 5, true); !truncated {
		t.Fatal("上游报的截断被裁剪这一层抹掉了")
	}
	if _, truncated = clipSearchUpdates([]schemaSearchUpdate{mkUpdate("a", 1)}, 0, false); truncated {
		t.Fatal("limit<=0 表示不限，不该报截断")
	}
}

// TestBranchMatchesHonoursServerMatchFlag：服务端判定的命中行，客户端**不许**再按名字判一次。
// 用一条"名字根本不含查询词"的节点当判据：只有 NameMatch 这一格能把它判成命中。
func TestBranchMatchesHonoursServerMatchFlag(t *testing.T) {
	// 这一格是现场最可能出现的形状：服务器按 collation/ILIKE 判了命中，而我们的
	// Contains 判不出来（大小写折叠、重音折叠、中文排序规则都可能出现）。
	server := &SchemaNode{Name: "ZZZ", NameMatch: true}
	if !branchMatches(server, "orders") {
		t.Fatal("服务端判定的命中行被客户端过滤掉了——「服务端找到了、客户端又滤掉」正是要防的那个")
	}
	// 负对照：同一个节点没有这一格时必须按老规矩判false，否则这条闸门是恒绿的。
	plain := &SchemaNode{Name: "ZZZ"}
	if branchMatches(plain, "orders") {
		t.Fatal("普通节点也被判成命中：这一条闸门分辨不出 NameMatch")
	}
	// 亲儿子关系照旧：名字里带查询词的普通节点仍然命中。
	if !branchMatches(&SchemaNode{Name: "dbo.Orders"}, "orders") {
		t.Fatal("普通的名字匹配被弄坏了")
	}
}

// TestSearchLoadersSendNameConditionPerDialect：四家各挑一条分类装载器，外加 PG 低版本
// 那一档（老查询与名字条件要能共存），验条件真进 SQL、占位符编号、绑定值与打标。
//
// 走的是 `loadCategoryPageFor`（生产上唯一的分类分发入口）而不是裸装载器：打标就在那
// 一处做，直接调装载器会漏掉它——闸门只验自己顺手搭的那半条路，正是"生产坏了它照绿"
// 的形状。
func TestSearchLoadersSendNameConditionPerDialect(t *testing.T) {
	page := schemaSearchPage("Ord")
	if page.NamePattern != "%Ord%" || page.Limit != schemaSearchHitLimit || page.Offset != 0 {
		t.Fatalf("搜索页 = %+v，want 模式 %%Ord%% / 上限 %d / offset 0", page, schemaSearchHitLimit)
	}
	newSearchView := func(typ config.ProfileType, name string) (*View, *config.ConnectionProfile) {
		v := newTestView()
		p := &config.ConnectionProfile{Name: name, Type: typ, Host: "h", Port: 1, User: "u"}
		return v, p
	}

	// MSSQL 表：schema 走 @p1，名字条件 @p2，分页 @p3/@p4。
	drvMs, dbMs := openMetadataDB(t, []string{"n"}, []driver.Value{"dbo.Orders"})
	vMs, pMs := newSearchView(config.ProfileMSSQL, "搜索闸门-ms")
	children, hasMore, err := vMs.loadCategoryPageFor(context.Background(), dbMs,
		&SchemaNode{Name: "表", NodeType: "tables", Payload: "lingshu", Schema: "dbo"}, pMs, page)
	if err != nil {
		t.Fatal(err)
	}
	call := lastCall(t, drvMs)
	if !strings.Contains(call.query, `LOWER(t.name) LIKE LOWER(@p2) ESCAPE '!'`) {
		t.Fatalf("MSSQL 名字条件没进 SQL：\n%s", call.query)
	}
	if len(call.args) != 4 || call.args[0] != driver.Value("dbo") ||
		call.args[1] != driver.Value("%Ord%") || call.args[3] != driver.Value(int64(schemaSearchHitLimit+1)) {
		t.Fatalf("MSSQL 绑定值 = %v, want [dbo %%Ord%% 0 %d]", call.args, schemaSearchHitLimit+1)
	}
	if len(children) != 1 || !children[0].NameMatch {
		t.Fatalf("回来的命中行没打标：%+v", children)
	}
	if hasMore {
		t.Error("一行结果却报了截断")
	}

	// Oracle 视图：OWNER 走 :1，名字条件 :2。
	drvOra, dbOra := openMetadataDB(t, []string{"n"}, []driver.Value{"ORDERS_V"})
	vOra, pOra := newSearchView(config.ProfileOracle, "搜索闸门-ora")
	if _, _, err := vOra.loadCategoryPageFor(context.Background(), dbOra,
		&SchemaNode{Name: "视图", NodeType: "views", Payload: "SALES"}, pOra, page); err != nil {
		t.Fatal(err)
	}
	call = lastCall(t, drvOra)
	if !strings.Contains(call.query, `LOWER(VIEW_NAME) LIKE LOWER(:2) ESCAPE '!'`) {
		t.Fatalf("Oracle 名字条件没进 SQL：\n%s", call.query)
	}
	if len(call.args) != 4 || call.args[1] != driver.Value("%Ord%") {
		t.Fatalf("Oracle 绑定值 = %v", call.args)
	}

	// MySQL 过程：库名走第一个 ?，名字条件是第二个 ?。
	drvMy, dbMy := openMetadataDB(t, []string{"n"}, []driver.Value{"sp_orders"})
	vMy, pMy := newSearchView(config.ProfileMySQL, "搜索闸门-my")
	if _, _, err := vMy.loadCategoryPageFor(context.Background(), dbMy,
		&SchemaNode{Name: "存储过程", NodeType: "procedures", Database: "sales", Payload: "sales"}, pMy, page); err != nil {
		t.Fatal(err)
	}
	call = lastCall(t, drvMy)
	if !strings.Contains(call.query, `LOWER(ROUTINE_NAME) LIKE LOWER(?) ESCAPE '!'`) {
		t.Fatalf("MySQL 名字条件没进 SQL：\n%s", call.query)
	}
	if len(call.args) != 4 || call.args[0] != driver.Value("sales") || call.args[1] != driver.Value("%Ord%") {
		t.Fatalf("MySQL 绑定值 = %v, want [sales %%Ord%% …]", call.args)
	}

	// PG 表：schema 走 $1，名字条件 $2（ILIKE），分页 $3/$4。
	drvPg, dbPg := openMetadataDB(t, []string{"n", "k"}, []driver.Value{"orders", "r"})
	vPg, pPg := newSearchView(config.ProfilePostgres, "搜索闸门-pg")
	pgChildren, _, err := vPg.loadCategoryPageFor(context.Background(), dbPg,
		&SchemaNode{Name: "表", NodeType: "tables", Schema: "sales", Payload: "linghu"}, pPg, page)
	if err != nil {
		t.Fatal(err)
	}
	call = lastCall(t, drvPg)
	if !strings.Contains(call.query, `c.relname ILIKE $2 ESCAPE '!'`) {
		t.Fatalf("PG 名字条件没进 SQL：\n%s", call.query)
	}
	if len(call.args) != 4 || call.args[0] != driver.Value("sales") || call.args[1] != driver.Value("%Ord%") {
		t.Fatalf("PG 绑定值 = %v, want [sales %%Ord%% …]", call.args)
	}
	if len(pgChildren) != 1 || !pgChildren[0].NameMatch {
		t.Fatalf("PG 命中行没打标：%+v", pgChildren)
	}

	// PG 低版本那一档：老查询（不带 prokind）要与名字条件共存。档位从能力表读，
	// 所以这里先把这一格资产的大版本按 PG 9 记下来。
	drvLegacy, dbLegacy := openMetadataDB(t, []string{"oid", "n", "sig", "k"}, []driver.Value{int64(1), "ord_fn", "", ""})
	vLegacy, pLegacy := newSearchView(config.ProfilePostgres, "搜索闸门-pg9")
	vLegacy.serverInfos = map[string]ServerInfo{
		serverInfoCacheKey(pLegacy): {Family: config.ProfilePostgres, Major: 9},
	}
	if _, _, err := vLegacy.loadCategoryPageFor(context.Background(), dbLegacy,
		&SchemaNode{Name: "函数", NodeType: "functions", Schema: "public", Payload: "linghu"}, pLegacy, page); err != nil {
		t.Fatal(err)
	}
	call = lastCall(t, drvLegacy)
	if !strings.Contains(call.query, `p.proname ILIKE $2 ESCAPE '!'`) {
		t.Fatalf("PG 低版本档没带上名字条件：\n%s", call.query)
	}
	if strings.Contains(call.query, "prokind") {
		t.Fatalf("PG 低版本档混进了 prokind：\n%s", call.query)
	}

	// 负对照：非搜索页时不许出现 LIKE/ILIKE，也不许打标（这一对分辨"条件只在搜索档"）。
	drvPlain, dbPlain := openMetadataDB(t, []string{"n"}, []driver.Value{"dbo.Orders"})
	vPlain, pPlain := newSearchView(config.ProfileMSSQL, "搜索闸门-plain")
	plainChildren, _, err := vPlain.loadCategoryPageFor(context.Background(), dbPlain,
		&SchemaNode{Name: "表", NodeType: "tables", Payload: "lingshu", Schema: "dbo"}, pPlain, schemaPage{Limit: testSchemaPageSize})
	if err != nil {
		t.Fatal(err)
	}
	call = lastCall(t, drvPlain)
	if strings.Contains(call.query, "LIKE") {
		t.Fatalf("分页档混进了名字条件：\n%s", call.query)
	}
	if len(plainChildren) != 1 || plainChildren[0].NameMatch {
		t.Fatalf("非搜索档的行被打上了命中标：%+v", plainChildren)
	}
}

// TestApplySchemaSearchUpdatesMarksSearchFilledAndReportsCap：写回树这一层的两条口径——
// SearchFilled 只标在四个分类文件夹上（它们才是"只挂命中行"的那一层），
// 以及撞上限时状态栏要有话说。
func TestApplySchemaSearchUpdatesMarksSearchFilledAndReportsCap(t *testing.T) {
	prof := config.ConnectionProfile{Name: "闸门库", Type: config.ProfileMSSQL}
	// 分类用 functions（不是 tables/views）：那一档不进补全实体登记，闸门只需要树这一层。
	category := &SchemaNode{Name: "函数", NodeType: "functions"}
	// 容器（库）走 SearchOnly 那一格：它是搜索顺手物化的、用户没摊开过（§6.21.24 拍板 ⑥）。
	container := &SchemaNode{Name: "ERP", NodeType: "database"}
	leaf := &SchemaNode{Name: "table", NodeType: "table"}

	v := newTestView()
	root := schemaNodeFor("connection", true, category, container, leaf)
	v.schemaRoot = root
	v.schemaSearchSeq = 1
	v.schemaSearchLoading = true
	updates := []schemaSearchUpdate{
		{node: category, children: []*SchemaNode{{Name: "ICD10_CODE", NodeType: "function", NameMatch: true}}, profile: prof},
		{node: container, children: []*SchemaNode{{Name: "dbo", NodeType: "schema"}}, profile: prof},
		{node: leaf, children: []*SchemaNode{{Name: "c1", NodeType: "column"}}, profile: prof},
	}
	v.applySchemaSearchUpdates(1, root, updates, true, false)

	if !category.SearchFilled || category.Count != 1 || !category.Loaded || !category.Expanded {
		t.Fatalf("分类文件夹没按搜索档落地：%+v", category)
	}
	if !container.SearchOnly || container.SearchFilled {
		t.Fatalf("容器没标 SearchOnly（或错标成 SearchFilled）：%+v", container)
	}
	if leaf.SearchFilled || leaf.SearchOnly {
		t.Fatal("非分类非容器的节点也被标了：清空搜索时会把正常加载的一份退掉")
	}
	if v.status != "" {
		t.Errorf("没撞上限却报了截断：%q", v.status)
	}
	if v.schemaSearchLoading {
		t.Error("回投之后转圈没撤")
	}

	// 撞上限那一档：状态栏必须说明"只显示前 N 条"。
	v.schemaSearchSeq = 2
	v.applySchemaSearchUpdates(2, root, updates, true, true)
	if !strings.Contains(v.status, "500") || !strings.Contains(v.status, "只显示前") {
		t.Fatalf("撞上限时状态栏那句话不对：%q", v.status)
	}

	// 非搜索档（理论上不会发生，但判据要闭合）：不许把文件夹标成 SearchFilled。
	category.SearchFilled = false
	v.schemaSearchSeq = 3
	v.applySchemaSearchUpdates(3, root, updates, false, false)
	if category.SearchFilled {
		t.Fatal("非搜索档也标了 SearchFilled")
	}
}

// TestDropSearchBranchesResetsOnlySearchBranches：清空搜索框（或换词、换档）时，只有**搜索
// 动过**的分支退回未加载——分类的命中子集（SearchFilled）与搜索顺手物化的容器
// （SearchOnly）都要退，正常展开过的分支一个都不许碰。`Expanded` 也要一起复位：
// 留下的"展开着但没有孩子"的文件夹要点两下才恢复（§6.21.24 顺手修的那条）。
func TestDropSearchBranchesResetsOnlySearchBranches(t *testing.T) {
	filled := &SchemaNode{
		Name: "表", NodeType: "tables", Loaded: true, Expanded: true, Count: 1, SearchFilled: true,
		Children: []*SchemaNode{{Name: "ICD10_CODE", NodeType: "table", NameMatch: true}},
	}
	container := &SchemaNode{
		Name: "ERP", NodeType: "database", Loaded: true, Expanded: true, Count: 2, SearchOnly: true,
		Children: []*SchemaNode{{Name: "dbo", NodeType: "schema"}, {Name: "sales", NodeType: "schema"}},
	}
	normal := &SchemaNode{
		Name: "视图", NodeType: "views", Loaded: true, Expanded: true, Count: 2,
		Children: []*SchemaNode{{Name: "v1", NodeType: "view"}, {Name: "v2", NodeType: "view"}},
	}
	v := newTestView()
	v.schemaRoot = schemaNodeFor("connection", true, filled, container, normal)
	v.schemaRowsCacheValid = true

	v.dropSearchBranches()

	if filled.Loaded || filled.Expanded || len(filled.Children) != 0 || filled.Count != 0 || filled.SearchFilled {
		t.Fatalf("搜索填进去的分类没退回未加载：%+v", filled)
	}
	if container.Loaded || container.Expanded || len(container.Children) != 0 || container.Count != 0 || container.SearchOnly {
		t.Fatalf("搜索物化出来的容器没退：%+v", container)
	}
	if !normal.Loaded || !normal.Expanded || len(normal.Children) != 2 || normal.Count != 2 {
		t.Fatalf("正常展开过的那一支被动了：%+v", normal)
	}
	if v.schemaRowsCacheValid {
		t.Error("行表没被作废：界面上还挂着退掉之前的那份行")
	}
}

// TestSearchAdvanceDropsSearchFilledBranches 钉的是**调用点**：清空搜索框与换搜索词这两条
// 路上，上一轮挂进树的命中子集都要退回未加载。`dropSearchBranches` 自己的行为在
// 另一条闸门里，但没人调它就等于没有——那是这一件唯一的"接上了没有"。
func TestSearchAdvanceDropsSearchFilledBranches(t *testing.T) {
	build := func(t *testing.T) (*View, *SchemaNode) {
		t.Helper()
		filled := &SchemaNode{
			Name: "表", NodeType: "tables", Loaded: true, Expanded: true, Count: 1, SearchFilled: true,
			Children: []*SchemaNode{{Name: "ICD10_CODE", NodeType: "table", NameMatch: true}},
		}
		v := newTestView()
		v.schemaRoot = schemaNodeFor("connection", true, filled)
		v.schemaSearchLast = "ord"
		return v, filled
	}

	t.Run("清空搜索框", func(t *testing.T) {
		v, filled := build(t)
		f := &searchTick{t: t, v: v, now: searchT0}
		v.schemaSearchClock = func() time.Time { return f.now }
		v.schemaSearch.Editor.SetText("")
		if v.schemaSearchAdvance(f.now) {
			t.Fatal("清空之后还发了一轮查询")
		}
		if filled.SearchFilled || filled.Loaded || len(filled.Children) != 0 {
			t.Fatalf("清空搜索框没把命中子集退回未加载：%+v", filled)
		}
	})

	t.Run("换搜索词", func(t *testing.T) {
		v, filled := build(t)
		f := &searchTick{t: t, v: v, now: searchT0}
		v.schemaSearchClock = func() time.Time { return f.now }
		v.schemaSearch.Editor.SetText("abc")
		if v.schemaSearchAdvance(f.now) {
			t.Fatal("窗口还没到就发了")
		}
		if filled.SearchFilled || filled.Loaded {
			t.Fatalf("换词之后还留着上一轮的命中子集：%+v", filled)
		}
		if v.schemaSearchLast != "abc" || !v.schemaSearchPending {
			t.Fatalf("换词之后的簿记不对：last=%q pending=%t", v.schemaSearchLast, v.schemaSearchPending)
		}
	})
}

// TestGlobalSearchWiringUsesSearchPage 是这一件的**接线闸门**：全局搜索那一处必须把
// 搜索页交给装载器，并且把"这一轮是搜索"这件事带到回投里。少了前者，第二件整个是空转
// （查询照旧全量取、客户端照旧过滤）；少了后者，SearchFilled 永远为假、清空搜索框时
// 会留下"只有命中行的已加载分类"。
func TestGlobalSearchWiringUsesSearchPage(t *testing.T) {
	raw, err := os.ReadFile("view.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	for _, want := range []string{
		"schemaSearchPage(v.schemaSearchLast)",
		`v.applySchemaSearchUpdates(seq, root, updates, page.NamePattern != "", truncated)`,
		// 范围那一件（§6.21.24）的接线：收 targets 带范围、下探经同一颗取数回调+谓词、
		// 轮次挂连接缓存、闸门注入点（端到端那条闸门靠它）。
		"collectSchemaSearchTargets(root, scope)",
		"v.searchRoundLoader(page, &truncated)",
		", load, scope.allows)",
		"withSchemaSearchDialCache(ctx, dialCache)",
		"if v.schemaSearchLoadOverride != nil {",
	} {
		if !strings.Contains(source, want) {
			t.Errorf("全局搜索里缺 %q：这一件会空转或标不上 SearchFilled", want)
		}
	}
	// 反向：搜索路径不许再退回"整份取回来"的那一页（这一句就是下推之前的样子）。
	if strings.Contains(source, "v.loadNodeChildrenData(ctx, node, profile, schemaPage{})") {
		t.Error("搜索路径还在用 schemaPage{}（全量取）——服务端下推没接上")
	}
	// 反向：范围谓词只出现在收集处、没进下探（"钱照花、结果丢掉"）。
	if strings.Contains(source, "collectSchemaSearchTargets(root)") {
		t.Error("还在用不带范围的老入口：范围会失效")
	}

	// 真拨号那一颗已经从入口挪到 schema_search.go 的取数回调里（view.go 只留住"谁被注入"），
	// 所以那句字面量在另一边查。
	searchRaw, err := os.ReadFile("schema_search.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(searchRaw), "v.loadNodeChildrenData(ctx, node, profile, page)") {
		t.Error("取数回调里没有真的取数：搜索一轮什么都不取")
	}
}
