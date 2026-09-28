package sql_query

import (
	"context"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// §6.21.24 四期第三件「搜索范围选择器」的闸门。四层：
//
//	① 纯函数：范围谓词、档位表（按方言裁剪）、档位折叠成三格；
//	② 收集与下探：范围外的分支既不收也不发查询（"省钱"那一步）、分页不全的分类要进 targets；
//	③ 界面状态：换档作废重搜、容器标 SearchOnly、手动点过就不再算搜索物化；
//	④ 一轮连接缓存：同轮同库复用、不跨库共用、轮次收尾统一关。

// scopeNode 造一个带作用域三格的节点（schemaNodeFor 只填遍历相关字段，范围闸门要这三格）。
func scopeNode(name, nodeType, connection, database, schema string, loaded bool, children ...*SchemaNode) *SchemaNode {
	return &SchemaNode{
		Name: name, NodeType: nodeType, Connection: connection, Database: database, Schema: schema,
		Loaded: loaded, Children: children,
	}
}

func TestSchemaSearchScopeAllows(t *testing.T) {
	cases := []struct {
		name  string
		scope schemaSearchScope
		node  *SchemaNode
		want  bool
	}{
		{"nil 节点一律不放行", schemaSearchScope{Connection: "A"}, nil, false},
		{"第三档：别的连接出局", schemaSearchScope{Connection: "A"}, scopeNode("t", "table", "B", "d", "s", false), false},
		{"第三档：本连接放行", schemaSearchScope{Connection: "A"}, scopeNode("t", "table", "A", "d", "s", false), true},
		{"节点没有连接名时放行（根/合成节点）", schemaSearchScope{Connection: "A"}, scopeNode("连接", "connection", "", "", "", true), true},
		{"第二档：别的库出局", schemaSearchScope{Connection: "A", Database: "d1"}, scopeNode("db", "database", "A", "d2", "", false), false},
		{"第二档：本库放行（Schema 不钉）", schemaSearchScope{Connection: "A", Database: "d1"}, scopeNode("s", "schema", "A", "d1", "s9", false), true},
		{"第二档：库那一格为空的容器放行", schemaSearchScope{Connection: "A", Database: "d1"}, scopeNode("conn", "connection", "A", "", "", true), true},
		{"第一档：别的 Schema 出局", schemaSearchScope{Connection: "A", Database: "d1", Schema: "s1"}, scopeNode("s", "schema", "A", "d1", "s2", false), false},
		{"第一档：本 Schema 放行", schemaSearchScope{Connection: "A", Database: "d1", Schema: "s1"}, scopeNode("tbl", "tables", "A", "d1", "s1", false), true},
		{"第一档：Schema 为空的库节点放行（不能凭空判出局）", schemaSearchScope{Connection: "A", Database: "d1", Schema: "s1"}, scopeNode("db", "database", "A", "d1", "", true), true},
	}
	for _, tc := range cases {
		if got := tc.scope.allows(tc.node); got != tc.want {
			t.Errorf("%s：allows = %t, want %t", tc.name, got, tc.want)
		}
	}
}

func TestSchemaSearchScopeOptionsPerDialect(t *testing.T) {
	labels := func(levels []schemaSearchScopeLevel, typ config.ProfileType, compact bool) []string {
		out := make([]string, 0, len(levels))
		for _, level := range levels {
			out = append(out, schemaSearchScopeLabel(level, typ, compact))
		}
		return out
	}
	cases := []struct {
		name         string
		typ          config.ProfileType
		hasSelection bool
		compact      bool
		want         []string
	}{
		{"MSSQL 三档", config.ProfileMSSQL, true, false, []string{"当前 Schema", "当前库", "连接内全部库"}},
		{"MSSQL 没在树上点过：只剩第三档", config.ProfileMSSQL, false, false, []string{"连接内全部库"}},
		{"Oracle 两项：没有库这一层，第三档文案改 Schema", config.ProfileOracle, true, false, []string{"当前 Schema", "连接内全部 Schema"}},
		{"MySQL 两项：库即 schema", config.ProfileMySQL, true, false, []string{"当前库", "连接内全部库"}},
		{"窄档文案", config.ProfileMSSQL, true, true, []string{"Schema", "库", "全部库"}},
		{"窄档 + Oracle 的第三档", config.ProfileOracle, true, true, []string{"Schema", "全部 Schema"}},
	}
	for _, tc := range cases {
		levels := schemaSearchScopeOptions(tc.typ, tc.hasSelection)
		got := labels(levels, tc.typ, tc.compact)
		if len(got) != len(tc.want) {
			t.Errorf("%s：%d 项 %v, want %d 项 %v", tc.name, len(got), got, len(tc.want), tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s：第 %d 项 = %q, want %q", tc.name, i, got[i], tc.want[i])
			}
		}
	}
	// 默认档必须真的在"没在树上点过"的那张表里，否则选择器一开场就选不中任何一档。
	levels := schemaSearchScopeOptions(config.ProfileMSSQL, false)
	if schemaSearchScopeIndexOf(levels, schemaSearchScopeDefault()) < 0 {
		t.Fatal("默认档不在无选中时的选项表里")
	}
}

func TestSchemaSearchScopeForFoldsCurrent(t *testing.T) {
	cur := activeScope{Connection: "conn1", Database: "db1", Schema: "sch1"}
	cases := []struct {
		name  string
		level schemaSearchScopeLevel
		typ   config.ProfileType
		want  schemaSearchScope
	}{
		{"第一档三格都钉", schemaScopeCurrentSchema, config.ProfileMSSQL, schemaSearchScope{"conn1", "db1", "sch1"}},
		{"第二档不钉 Schema", schemaScopeCurrentDatabase, config.ProfileMSSQL, schemaSearchScope{"conn1", "db1", ""}},
		{"第三档只钉连接", schemaScopeAllDatabases, config.ProfileMSSQL, schemaSearchScope{"conn1", "", ""}},
		{"MySQL 上 Schema 那一格清掉（库即 schema）", schemaScopeCurrentSchema, config.ProfileMySQL, schemaSearchScope{"conn1", "db1", ""}},
		{"Oracle 上 Database 那一格清掉（无库层）", schemaScopeCurrentSchema, config.ProfileOracle, schemaSearchScope{"conn1", "", "sch1"}},
	}
	for _, tc := range cases {
		if got := schemaSearchScopeFor(tc.level, tc.typ, cur); got != tc.want {
			t.Errorf("%s：%+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// scopeTestTree 造一棵"两个连接 × 各一两个库"的树，供收集与下探两条闸门共用。
//
//	root(合成) → connA(已加载) → dbA1(未加载)
//	                          → dbA2(已加载) → schA2(未加载) → tblA2(未加载分类)
//	           → connB(未加载)
func scopeTestTree() (root, dbA1, schA2, tblA2, connB *SchemaNode) {
	tblA2 = scopeNode("表", "tables", "A", "d2", "s2", false)
	schA2 = scopeNode("s2", "schema", "A", "d2", "s2", false, tblA2)
	dbA2 := scopeNode("d2", "database", "A", "d2", "", true, schA2)
	dbA1 = scopeNode("d1", "database", "A", "d1", "", false)
	connA := scopeNode("A", "connection", "A", "", "", true, dbA1, dbA2)
	connB = scopeNode("B", "connection", "B", "", "", false)
	root = scopeNode("连接", "folder", "", "", "", true, connA, connB)
	return root, dbA1, schA2, tblA2, connB
}

func targetSet(nodes []*SchemaNode) map[*SchemaNode]bool {
	set := make(map[*SchemaNode]bool, len(nodes))
	for _, node := range nodes {
		set[node] = true
	}
	return set
}

func TestCollectSchemaSearchTargetsHonoursScope(t *testing.T) {
	root, dbA1, schA2, tblA2, connB := scopeTestTree()

	// 无范围（今天的行为）：三个未加载分支全收，已加载的连接不下探。
	all := targetSet(collectSchemaSearchTargets(root, schemaSearchScope{}))
	if !all[dbA1] || !all[schA2] || !all[connB] || len(all) != 3 {
		t.Fatalf("无范围时收了 %d 个（dbA1=%t schA2=%t connB=%t），want 3 个且三者都在", len(all), all[dbA1], all[schA2], all[connB])
	}

	// 第三档：别的连接整支被剪掉。
	third := targetSet(collectSchemaSearchTargets(root, schemaSearchScope{Connection: "A"}))
	if third[connB] || !third[dbA1] || !third[schA2] || len(third) != 2 {
		t.Fatalf("第三档收了 %d 个（connB=%t），want 2 个且不含 connB", len(third), third[connB])
	}

	// 第二档：别的库剪掉（dbA1 未加载但库名不匹配 ⇒ 不收）。
	second := targetSet(collectSchemaSearchTargets(root, schemaSearchScope{Connection: "A", Database: "d2"}))
	if second[dbA1] || !second[schA2] || len(second) != 1 {
		t.Fatalf("第二档收了 %d 个（dbA1=%t），want 只有 schA2", len(second), second[dbA1])
	}

	// 第一档：本 Schema 下才收。
	first := targetSet(collectSchemaSearchTargets(root, schemaSearchScope{Connection: "A", Database: "d2", Schema: "s2"}))
	if !first[schA2] || len(first) != 1 {
		t.Fatalf("第一档收了 %d 个, want 只有 schA2", len(first))
	}
	// 负对照：Schema 名不匹配时一个都不该收（这条证明第一档真的在比 Schema，
	// 而不是"看起来像收窄"）。
	if got := collectSchemaSearchTargets(root, schemaSearchScope{Connection: "A", Database: "d2", Schema: "zzz"}); len(got) != 0 {
		t.Fatalf("Schema 不匹配却收了 %d 个：%+v", len(got), got)
	}

	// 分页不全的分类也要进 targets（第 201 条起才搜得到）；完整加载过的分类不进。
	partial := scopeNode("表", "tables", "A", "d2", "s2", true, scopeNode("t1", "table", "A", "d2", "s2", false))
	partial.HasMore = true
	complete := scopeNode("视图", "views", "A", "d2", "s2", true, scopeNode("v1", "view", "A", "d2", "s2", false))
	parent := scopeNode("s2", "schema", "A", "d2", "s2", true, partial, complete)
	got := targetSet(collectSchemaSearchTargets(parent, schemaSearchScope{}))
	if !got[partial] {
		t.Fatal("只装了一页的分类没进 targets：第 201 条起搜不到")
	}
	if got[complete] {
		t.Fatal("完整加载过的分类也进了 targets：每次搜索都会白发查询（负对照）")
	}
	_ = tblA2
}

// TestCollectSchemaSearchUpdatesSkipsOutOfScopeBranches 是"省钱"那一步的闸门：
// 范围外的库**一条查询都不发**（不是发了再丢掉结果）。判据是加载器被问到过哪些节点。
func TestCollectSchemaSearchUpdatesSkipsOutOfScopeBranches(t *testing.T) {
	prof := config.ConnectionProfile{Name: "闸门库", Type: config.ProfileMSSQL}
	load := func(asked *[]string) schemaSearchLoader {
		return func(_ context.Context, node *SchemaNode, _ *config.ConnectionProfile) ([]*SchemaNode, bool) {
			*asked = append(*asked, node.Name)
			switch node.NodeType {
			case "connection":
				return []*SchemaNode{
					scopeNode("d1", "database", "A", "d1", "", false),
					scopeNode("d2", "database", "A", "d2", "", false),
				}, true
			case "database":
				return []*SchemaNode{scopeNode("表", "tables", "A", node.Database, "s", false)}, true
			default:
				return nil, true
			}
		}
	}
	conn := scopeNode("A", "connection", "A", "", "", false)
	targets := []schemaSearchTarget{{node: conn, profile: prof}}

	asked := []string{}
	updates := collectSchemaSearchUpdates(context.Background(), targets, load(&asked),
		schemaSearchScope{Connection: "A", Database: "d2"}.allows)
	// 判据是"哪些**库**被问了"：A（连接，必须走一趟才知道有哪些库）、d2（本档命中），
	// 以及 d2 下面那个分类（名字查询就发在它身上）。d1 **一次都不许出现**。
	askedSet := strings.Join(asked, ",")
	if strings.Contains(askedSet, "d1") {
		t.Fatalf("范围外的库也被问了：%v（这一条就是「钱照花、结果丢掉」的形状）", asked)
	}
	if !strings.Contains(askedSet, "A") || !strings.Contains(askedSet, "d2") {
		t.Fatalf("范围内的分支反而没被问：%v", asked)
	}
	if len(updates) != 3 {
		t.Fatalf("交回 %d 份更新, want 3（连接、d2、d2 下的分类）", len(updates))
	}

	// 负对照：不给范围时 d1 也会被问到 —— 没有这一条，上面那句"d1 没出现"
	// 分不清"过滤生效"与"加载器本来就只返回一个库"。
	asked = []string{}
	collectSchemaSearchUpdates(context.Background(), targets, load(&asked), allowAllSearchScope)
	if !strings.Contains(strings.Join(asked, ","), "d1") {
		t.Fatalf("无范围时 d1 也没被问过（负对照不成立，上面那条断言是恒绿的）：%v", asked)
	}
}

// TestGlobalSearchAppliesScopeToDescent 是**端到端**那条：走
// maybeStartGlobalSchemaSearch 的整条路（防抖 → 收集 → 协程 → 回投），只把"真拨号"
// 换成计数器（`schemaSearchLoadOverride`）。
//
// 为什么非要端到端：范围谓词有**两个**使用点（收 targets、下探孩子），只在收集处用它
// 也"看起来像收窄"、结果也对，只是钱照花（多查了范围外的库）。把谓词写死在闸门自己那
// 段重组代码里就验不到这件事——所以这一段走生产入口。
func TestGlobalSearchAppliesScopeToDescent(t *testing.T) {
	closeLoggersForTest(t)
	v := newTestView()
	config.SetProfiles([]config.ConnectionProfile{{Name: "范围闸门", Type: config.ProfileMSSQL, Host: "h", Port: 1, User: "u"}})
	t.Cleanup(func() { config.SetProfiles(nil) })

	// 树：connA 未加载（搜索会先取它的库列表），库 d1/d2 未加载，d2 下有一个未加载分类。
	connA := scopeNode("范围闸门", "connection", "范围闸门", "", "", false)
	v.schemaRoot = scopeNode("连接", "folder", "", "", "", true, connA)
	// "当前"钉在 d2 上 ⇒ 第二档。
	v.activeScope = activeScope{Connection: "范围闸门", Database: "d2", Schema: "s"}
	v.schemaScopeLevel = schemaScopeCurrentDatabase

	asked := []string{}
	v.schemaSearchLoadOverride = func(_ context.Context, node *SchemaNode, _ *config.ConnectionProfile) ([]*SchemaNode, bool) {
		asked = append(asked, node.Name)
		switch node.NodeType {
		case "connection":
			return []*SchemaNode{
				scopeNode("d1", "database", "范围闸门", "d1", "", false),
				scopeNode("d2", "database", "范围闸门", "d2", "", false),
			}, true
		case "database":
			return []*SchemaNode{scopeNode("表", "tables", "范围闸门", node.Database, "s", false)}, true
		default:
			return nil, true
		}
	}

	// 防抖：先改编辑框（挂窗口），再把时钟推过窗口才发轮次。时钟是可注入的，
	// 所以这里不睡墙钟——只要让两次调用读到的"现在"差过 schemaSearchDebounce。
	now := searchT0
	v.schemaSearchClock = func() time.Time { return now }
	v.schemaSearch.Editor.SetText("ord")
	v.maybeStartGlobalSchemaSearch() // 挂窗口，不发查询
	now = searchT0.Add(time.Second)
	v.maybeStartGlobalSchemaSearch() // 窗口已过 ⇒ 起协程
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		v.drainLoadResults()
		if len(asked) > 0 && !v.schemaSearchLoading {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	v.drainLoadResults()

	if strings.Contains(strings.Join(asked, ","), "d1") {
		t.Fatalf("范围外的库在端到端这条路上也被问了：%v", asked)
	}
	for _, want := range []string{"范围闸门", "d2"} {
		if !strings.Contains(strings.Join(asked, ","), want) {
			t.Fatalf("范围内的 %q 反而没被问：%v", want, asked)
		}
	}
}

// TestSearchDialCacheReusesOneConnectionPerDatabase：一轮之内的跨库连接缓存
// （拍板 ⑤）。用 sql.Open 的惰性连接（不真拨号）就能验"取的是不是同一条"。
func TestSearchDialCacheReusesOneConnectionPerDatabase(t *testing.T) {
	closeLoggersForTest(t)
	v := newTestView()
	p := &config.ConnectionProfile{
		Name: "范围闸门-PG", Type: config.ProfilePostgres,
		Host: "127.0.0.1", Port: 5432, User: "u", Password: "p", Database: "own",
	}
	cache := newSchemaSearchDialCache()
	ctx := withSchemaSearchDialCache(context.Background(), cache)

	first, releaseFirst, err := v.metadataDBFor(ctx, p, "other")
	if err != nil {
		t.Fatal(err)
	}
	again, releaseAgain, err := v.metadataDBFor(ctx, p, "other")
	if err != nil {
		t.Fatal(err)
	}
	if first != again {
		t.Fatal("同一轮里同一个库没有复用连接：N×5 次登录降不下来")
	}
	releaseFirst()
	releaseAgain()
	if len(cache.dbs) != 1 {
		t.Fatalf("缓存里 %d 条, want 1（release 不该把轮次缓存里的连接关掉）", len(cache.dbs))
	}
	// 负对照式的一格：不同库必须是不同连接（别的库不能共用到同一个会话上）。
	other, _, err := v.metadataDBFor(ctx, p, "other2")
	if err != nil {
		t.Fatal(err)
	}
	if other == first {
		t.Fatal("两个库共用了同一条连接")
	}
	// 轮次收尾统一关：关掉之后这条连接不能再发查询（sql 包在本地就报 closed，不碰网络）。
	cache.close()
	if err := first.PingContext(context.Background()); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("轮次收尾没把连接关掉：Ping = %v", err)
	}

	// 没有这一格（展开路径）时照旧现拨现关：两次拿出两条不同的连接，release 关掉它。
	v2 := newTestView()
	one, relOne, err := v2.metadataDBFor(context.Background(), p, "other")
	if err != nil {
		t.Fatal(err)
	}
	two, relTwo, err := v2.metadataDBFor(context.Background(), p, "other")
	if err != nil {
		t.Fatal(err)
	}
	if one == two {
		t.Fatal("没有轮次缓存时也复用了连接：热池的键里没有库名，这会把跨库连接变成常驻后端")
	}
	relOne()
	relTwo()
	if err := one.PingContext(context.Background()); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("现拨现关那一档没关：Ping = %v", err)
	}
}

// TestSchemaScopeSelectorStateFollowsDialectAndSelection：界面状态那三格——
// 选项表随方言与"有没有选中"重建、换档作废旧轮、档位表变化时标重搜。
func TestSchemaScopeSelectorStateFollowsDialectAndSelection(t *testing.T) {
	closeLoggersForTest(t)
	v := newTestView()
	config.SetProfiles([]config.ConnectionProfile{{Name: "范围闸门-ms", Type: config.ProfileMSSQL, Host: "h", Port: 1, User: "u"}})
	t.Cleanup(func() { config.SetProfiles(nil) })

	v.syncSchemaScopeSelector(false)
	if len(v.schemaScope.Options) != 1 || v.schemaScope.Options[0] != "连接内全部库" {
		t.Fatalf("没在树上点过时选项 = %v, want 只有第三档", v.schemaScope.Options)
	}
	if v.schemaScopeLevel != schemaSearchScopeDefault() {
		t.Fatalf("默认档 = %d, want %d", v.schemaScopeLevel, schemaSearchScopeDefault())
	}

	// 在树上点过一个库（activeScope 有值）⇒ 三档都出来。
	v.activeScope = activeScope{Connection: "范围闸门-ms", Database: "ERP", Schema: "dbo"}
	v.syncSchemaScopeSelector(false)
	if len(v.schemaScope.Options) != 3 {
		t.Fatalf("点过库之后选项 = %v, want 三档", v.schemaScope.Options)
	}
	if got := v.currentSchemaSearchScope(); got != (schemaSearchScope{"范围闸门-ms", "", ""}) {
		t.Fatalf("默认档折出来的范围 = %+v, want 只钉连接", got)
	}

	// 换到第一档：旧结果作废（树上的命中子集退回）+ 标重搜。
	folder := scopeNode("表", "tables", "范围闸门-ms", "ERP", "dbo", true)
	folder.SearchFilled = true
	folder.Count = 1
	folder.Children = []*SchemaNode{scopeNode("t1", "table", "范围闸门-ms", "ERP", "dbo", false)}
	v.schemaRoot = scopeNode("连接", "folder", "", "", "", true, folder)
	v.schemaSearchLast = "ord"
	v.onSchemaScopeChanged(schemaSearchScopeIndexOf(v.schemaScopeOptions, schemaScopeCurrentSchema))
	if !v.schemaScopeDirty {
		t.Fatal("换档没标「要重搜」：同一查询串会一直显示旧范围的结果")
	}
	if folder.SearchFilled || folder.Loaded {
		t.Fatal("换档没把上一轮的命中子集退回未加载")
	}
	if got := v.currentSchemaSearchScope(); got != (schemaSearchScope{"范围闸门-ms", "ERP", "dbo"}) {
		t.Fatalf("第一档折出来的范围 = %+v", got)
	}
}

// TestScopeDirtyTriggersRescanWithSameQuery：换档之后**同一个查询串**也要再发一轮
// （只靠 `query != last` 判不出来）。
func TestScopeDirtyTriggersRescanWithSameQuery(t *testing.T) {
	v := newTestView()
	f := &searchTick{t: t, v: v, now: searchT0}
	v.schemaSearchClock = func() time.Time { return f.now }
	v.schemaSearch.Editor.SetText("ord")
	if !v.schemaSearchAdvance(searchT0) {
		// 第一帧：值变了、窗口刚挂上 ⇒ 不发。走完窗口。
		if !v.schemaSearchAdvance(searchT0.Add(schemaSearchDebounce)) {
			t.Fatal("前置：窗口到点该发一轮")
		}
	}
	// 同一串、已发过 ⇒ 不该再发。
	if v.schemaSearchAdvance(searchT0.Add(2 * schemaSearchDebounce)) {
		t.Fatal("值没变却又发了一轮")
	}
	// 换档（同一个串）⇒ 与"值变了"同一档语义：先把窗口挂上，到点发一轮。
	v.schemaScopeDirty = true
	armedAt := searchT0.Add(3 * schemaSearchDebounce)
	if v.schemaSearchAdvance(armedAt) {
		t.Fatal("换档之后当场就发了：窗口没重新挂（与换词那条路的语义不一致）")
	}
	if v.schemaScopeDirty {
		t.Fatal("挂窗口时没清 dirty 标记：会一轮接一轮地重搜")
	}
	if !v.schemaSearchAdvance(armedAt.Add(schemaSearchDebounce)) {
		t.Fatal("换档之后同一查询串没有再发一轮")
	}
}
