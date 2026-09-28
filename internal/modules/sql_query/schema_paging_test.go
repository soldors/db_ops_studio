package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// testSchemaPageSize 是闸门里选定的档位。默认档现在是「全部」（§6.25），所以凡是走
// 分页路径的用例都必须先 SetSchemaPageLimit 选一个具体档位——这本身就是新口径的一部分。
const testSchemaPageSize = 200

// §6.21.17 加载更多：纯函数两层（窗口片段、多取一行）、四家的装载器各一条（SQL 片段
// 与绑定值）、能力表决定"要不要分页"、以及两条白盒：追加路径与「加载更多…」那一行的路由。

func TestPageClausePerDialect(t *testing.T) {
	cases := []struct {
		name     string
		family   config.ProfileType
		page     schemaPage
		firstArg int
		wantSQL  string
		wantArgs []interface{}
	}{
		{"不分页就没有片段", config.ProfileMSSQL, schemaPage{}, 1, "", nil},
		{
			name: "MSSQL 接在 ORDER BY 之后", family: config.ProfileMSSQL,
			page: schemaPage{Limit: 200}, firstArg: 2,
			wantSQL: " OFFSET @p2 ROWS FETCH NEXT @p3 ROWS ONLY", wantArgs: []interface{}{0, 200},
		},
		{
			name: "Oracle 的编号跟着已有参数走", family: config.ProfileOracle,
			page: schemaPage{Offset: 200, Limit: 200}, firstArg: 2,
			wantSQL: " OFFSET :2 ROWS FETCH NEXT :3 ROWS ONLY", wantArgs: []interface{}{200, 200},
		},
		{
			name: "MySQL 的 offset 在前", family: config.ProfileMySQL,
			page: schemaPage{Offset: 400, Limit: 200}, firstArg: 2,
			wantSQL: " LIMIT ?, ?", wantArgs: []interface{}{400, 200},
		},
		{
			name: "PG 是 LIMIT 在前 OFFSET 在后（绑定值也要按这个序）", family: config.ProfilePostgres,
			page: schemaPage{Offset: 200, Limit: 200}, firstArg: 2,
			wantSQL: " LIMIT $2 OFFSET $3", wantArgs: []interface{}{200, 200},
		},
	}
	for _, tc := range cases {
		gotSQL, gotArgs := pageClause(tc.family, tc.page, tc.firstArg)
		if gotSQL != tc.wantSQL {
			t.Errorf("%s：片段 = %q, want %q", tc.name, gotSQL, tc.wantSQL)
		}
		if len(gotArgs) != len(tc.wantArgs) {
			t.Fatalf("%s：参数 = %v, want %v", tc.name, gotArgs, tc.wantArgs)
		}
		for i := range gotArgs {
			if gotArgs[i] != tc.wantArgs[i] {
				t.Errorf("%s：第 %d 个参数 = %v, want %v", tc.name, i, gotArgs[i], tc.wantArgs[i])
			}
		}
	}
}

func TestTrimSchemaPageProbesOneRowBeyond(t *testing.T) {
	mk := func(n int) []*SchemaNode {
		out := make([]*SchemaNode, 0, n)
		for i := 0; i < n; i++ {
			out = append(out, &SchemaNode{Name: "t", Kind: SchemaTable})
		}
		return out
	}
	// 把"多取一行"的探测收成正式结果：正好一页 ⇒ 没有下一页。
	if got, more := trimSchemaPage(mk(200), schemaPage{Limit: 200}); len(got) != 200 || more {
		t.Fatalf("正好一页：len=%d more=%v", len(got), more)
	}
	// 多一行 ⇒ 截回去并标记还有更多。
	got, more := trimSchemaPage(mk(201), schemaPage{Limit: 200})
	if len(got) != 200 || !more {
		t.Fatalf("多一行：len=%d more=%v", len(got), more)
	}
	// 不满一页 ⇒ 到头了。
	if got, more = trimSchemaPage(mk(3), schemaPage{Limit: 200}); len(got) != 3 || more {
		t.Fatalf("不满一页：len=%d more=%v", len(got), more)
	}
	// 不分页（Limit==0）时**不做任何裁剪**：低版本一次全取，多出来的行也是数据。
	if got, more = trimSchemaPage(mk(201), schemaPage{}); len(got) != 201 || more {
		t.Fatalf("不分页：len=%d more=%v", len(got), more)
	}
}

func TestWithSchemaMoreRowAndObjectCount(t *testing.T) {
	folder := &SchemaNode{Name: "表", NodeType: "tables", Payload: "lingshu", Schema: "dbo", Connection: "ms"}
	children := []*SchemaNode{
		{Name: "a", Kind: SchemaTable, NodeType: "table"},
		{Name: "b", Kind: SchemaTable, NodeType: "table"},
	}
	with := withSchemaMoreRow(folder, children, true)
	if len(with) != 3 || with[2].NodeType != schemaNodeMore {
		t.Fatalf("有更多时 = %d 行，末行 %q", len(with), with[len(with)-1].NodeType)
	}
	if with[2].Name != "加载更多…" || !strings.Contains(with[2].Desc, "2") {
		t.Fatalf("那一行的文案 = (%q, %q)", with[2].Name, with[2].Desc)
	}
	// 页码那一行要跟着父节点走：否则点它的时候回查父节点会落空。
	if with[2].Connection != "ms" || with[2].Schema != "dbo" || with[2].Payload != "lingshu" {
		t.Fatalf("那一行没继承父节点：%+v", with[2])
	}
	// 数对象时不数它 —— 它要是被算进 offset，每翻一页都会跳过一条。
	loaded := &SchemaNode{Children: with}
	if got := countSchemaObjects(loaded); got != 2 {
		t.Fatalf("countSchemaObjects = %d, want 2（不能把「加载更多…」算进去）", got)
	}
	// 翻到最后一页：那一行要被去掉，**不是**留着（原地追加的写法正是在这里错）。
	last := withSchemaMoreRow(folder, with[:2], false)
	if len(last) != 2 {
		t.Fatalf("没有更多时还有 %d 行：%+v", len(last), last)
	}
	// 更狠的一档：调用方把**已经带着那一行**的 slice 原样递回来（追加路径就是这么干的）。
	// 不滤掉的话，每翻一页多挂一行，翻到头也去不掉。
	if got := withSchemaMoreRow(folder, with, false); len(got) != 2 {
		t.Fatalf("传进来的 slice 带着旧「加载更多…」时 = %d 行，want 2", len(got))
	}
	again := withSchemaMoreRow(folder, with, true)
	if len(again) != 3 || again[2].NodeType != schemaNodeMore {
		t.Fatalf("还有更多时旧行没被换掉：%d 行", len(again))
	}
	if !strings.Contains(again[2].Desc, "2") {
		t.Fatalf("换了行之后计数把旧行也算进去了：%q", again[2].Desc)
	}
	// 原切片不能被就地改（append 复用底层数组会写坏调用方那份）。
	if len(children) != 2 || children[1].Name != "b" {
		t.Fatalf("原切片被写坏了：%+v", children)
	}
}

// TestPagedLoadersSendWindowPerDialect 四家各一条：分页片段要真的进 SQL，
// 绑定值要与片段里的占位符**同序**（这是这一批最容易写错的地方——PG 的
// `LIMIT $2 OFFSET $3` 绑的是 (limit, offset)，而 MySQL 的 `LIMIT ?, ?` 是 (offset, limit)）。
//
// 取数上限是 page.Limit **+1**：多取的那一行只用来判"还有没有下一页"（trimSchemaPage），
// 少了它，目录里恰好超过一页时永远看不到「加载更多…」。
func TestPagedLoadersSendWindowPerDialect(t *testing.T) {
	page := schemaPage{Offset: 200, Limit: 200}

	// MSSQL：schema 走 @p1，分页用 @p2/@p3。
	drvMs, dbMs := openMetadataDB(t, []string{"n"}, []driver.Value{"dbo.orders"})
	if _, err := loadMSSQLTablesPage(context.Background(), dbMs,
		&SchemaNode{Name: "表", NodeType: "tables", Payload: "lingshu", Schema: "dbo"}, page); err != nil {
		t.Fatal(err)
	}
	call := lastCall(t, drvMs)
	if !strings.Contains(call.query, "OFFSET @p2 ROWS FETCH NEXT @p3 ROWS ONLY") {
		t.Fatalf("MSSQL 分页片段没进 SQL：\n%s", call.query)
	}
	if len(call.args) != 3 || call.args[0] != driver.Value("dbo") || call.args[1] != driver.Value(int64(200)) || call.args[2] != driver.Value(int64(201)) {
		t.Fatalf("MSSQL 绑定值 = %v, want [dbo 200 201]", call.args)
	}

	// Oracle：OWNER 走 :1，分页 :2/:3。
	drvOra, dbOra := openMetadataDB(t, []string{"n"}, []driver.Value{"ORDERS"})
	if _, err := loadOracleViewsPage(context.Background(), dbOra,
		&SchemaNode{Name: "视图", NodeType: "views", Payload: "SALES"}, page); err != nil {
		t.Fatal(err)
	}
	call = lastCall(t, drvOra)
	if !strings.Contains(call.query, "OFFSET :2 ROWS FETCH NEXT :3 ROWS ONLY") {
		t.Fatalf("Oracle 分页片段没进 SQL：\n%s", call.query)
	}
	if len(call.args) != 3 || call.args[0] != driver.Value("SALES") || call.args[1] != driver.Value(int64(200)) || call.args[2] != driver.Value(int64(201)) {
		t.Fatalf("Oracle 绑定值 = %v", call.args)
	}

	// MySQL：库名走第一个 ?，分页两个 ? 按 (offset, limit)。
	drvMy, dbMy := openMetadataDB(t, []string{"n"}, []driver.Value{"orders"})
	if _, err := loadMySQLTablesPage(context.Background(), dbMy,
		&SchemaNode{Name: "表", NodeType: "tables", Database: "sales", Payload: "sales"}, page); err != nil {
		t.Fatal(err)
	}
	call = lastCall(t, drvMy)
	if !strings.Contains(call.query, "LIMIT ?, ?") {
		t.Fatalf("MySQL 分页片段没进 SQL：\n%s", call.query)
	}
	if len(call.args) != 3 || call.args[0] != driver.Value("sales") || call.args[1] != driver.Value(int64(200)) || call.args[2] != driver.Value(int64(201)) {
		t.Fatalf("MySQL 绑定值 = %v, want [sales 200 201]", call.args)
	}

	// PG：schema 走 $1，分页 `LIMIT $2 OFFSET $3` ⇒ 绑定值是 (201, 200) 但**先 limit 后 offset**；
	// 这里故意取不同的两个数，否则同序/错序看不出来。
	drvPg, dbPg := openMetadataDB(t, []string{"n", "k"}, []driver.Value{"orders", "r"})
	if _, err := loadPostgresTablesFor(context.Background(), dbPg,
		&SchemaNode{Name: "表", NodeType: "tables", Schema: "sales", Payload: "linghu"}, schemaPage{Offset: 400, Limit: 200}); err != nil {
		t.Fatal(err)
	}
	call = lastCall(t, drvPg)
	if !strings.Contains(call.query, "LIMIT $2 OFFSET $3") {
		t.Fatalf("PG 分页片段没进 SQL：\n%s", call.query)
	}
	if len(call.args) != 3 || call.args[0] != driver.Value("sales") ||
		call.args[1] != driver.Value(int64(201)) || call.args[2] != driver.Value(int64(400)) {
		t.Fatalf("PG 绑定值 = %v, want [sales 201 400]（LIMIT 先、OFFSET 后；limit 是 +1 探测）", call.args)
	}
}

// TestEveryPageClauseCallSiteProbesOneRowBeyond 是那份 +1 的**接线闸门**：
// 四家的装载器一共有十几处调用 pageClause，上面那条驱动闸门只走得到其中四处。
// 漏掉任何一处，那一路的分类就只出得来第一页、连「加载更多…」都不会出现（静默）。
//
// 这是源码扫描式的闸门（本项目里已有先例）：它不验行为，只验"每一处都用了 probe()"。
func TestEveryPageClauseCallSiteProbesOneRowBeyond(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	callSites := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
			name == "schema_paging.go" { // 定义与注释在本文件里，不算调用点
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if !strings.Contains(line, "pageClause(") {
				continue
			}
			callSites++
			if !strings.Contains(line, "page.probe()") {
				t.Errorf("%s:%d 没走 probe()，那一页永远判不出「还有更多」：%s", name, i+1, strings.TrimSpace(line))
			}
		}
	}
	// 防"扫描自己失效了还恒绿"：调用点数量掉了（比如装载器被改名）就得有人看一眼。
	if callSites < 14 {
		t.Fatalf("只扫到 %d 处 pageClause 调用，少于装载器应有的 14 处", callSites)
	}
}

// TestSchemaFirstPageFollowsCapability：分页窗口由**两件事**共同决定——档位（§6.25，
// 默认「全部」）与能力表（低版本服务器没有分页语法）。任何一方为"不分页"，都退化成
// 一次全取（Limit==0）。
func TestSchemaFirstPageFollowsCapability(t *testing.T) {
	v := newTestView()
	ms := &config.ConnectionProfile{Type: config.ProfileMSSQL, Name: "ms"}
	v.serverInfos = map[string]ServerInfo{
		serverInfoCacheKey(ms): {Family: config.ProfileMSSQL, Major: 16},
	}

	// 默认档就是「全部」：**即使服务器支持分页也不分页**（`NewView` 从偏好读到的默认值）。
	if got := v.schemaFirstPage(ms); got.active() {
		t.Fatalf("默认档（全部）不该分页，得到 %+v", got)
	}

	// 选一个具体档位之后才按能力表分档。
	v.SetSchemaPageLimit(testSchemaPageSize)
	if got := v.schemaFirstPage(ms); !got.active() || got.Offset != 0 || got.Limit != testSchemaPageSize {
		t.Fatalf("选 %d 条档之后 MSSQL 16 的首页窗口 = %+v", testSchemaPageSize, got)
	}
	v.serverInfos[serverInfoCacheKey(ms)] = ServerInfo{Family: config.ProfileMSSQL, Major: 10}
	if got := v.schemaFirstPage(ms); got.active() {
		t.Fatalf("MSSQL 10 没有分页语法，选了档位也应当一次全取，得到 %+v", got)
	}
	unknown := &config.ConnectionProfile{Type: config.ProfileMSSQL, Name: "unknown"}
	if got := v.schemaFirstPage(unknown); !got.active() || got.Limit != testSchemaPageSize {
		t.Fatalf("未知版本 + 选定档位应当照旧取一页（探测不到不改变行为），得到 %+v", got)
	}
	// 「加载更多」的窗口从已加载条数接着数。
	v.serverInfos[serverInfoCacheKey(ms)] = ServerInfo{Family: config.ProfileMSSQL, Major: 16}
	if got := v.schemaMorePage(ms, 200); got.Offset != 200 || got.Limit != testSchemaPageSize {
		t.Fatalf("第二页窗口 = %+v", got)
	}
	if got := v.schemaMorePage(unknown, 200); !got.active() {
		t.Fatalf("未知版本的第二页也要能翻：%+v", got)
	}
	// 换回「全部」：两档都回到不分页。
	v.SetSchemaPageLimit(config.SchemaPageLimitUnlimited)
	if got := v.schemaFirstPage(ms); got.active() {
		t.Fatalf("换回全部档之后首页仍在分页：%+v", got)
	}
	if got := v.schemaMorePage(ms, 200); got.active() {
		t.Fatalf("换回全部档之后「加载更多」仍在分页：%+v", got)
	}
}

// TestSetSchemaPageLimitDropsPartialBranches：改档时只把「只装了一页」的分类退回未加载
// （`Loaded && HasMore`），完整加载过的一支一个都不许碰（§6.25 拍板 ③ 的理由：不处理
// 的话那些「加载更多」会挂着但点不动真事）。
//
// 注意闸门**不能**从默认档（全部，0）直接 set 成「全部」——那是空操作（同值早退），
// 什么都证不到；所以两个方向都从"换一个真不同的档"走，中间夹一条同值的负对照。
func TestSetSchemaPageLimitDropsPartialBranches(t *testing.T) {
	buildTree := func(v *View) (partial, complete, unloaded *SchemaNode) {
		partial = &SchemaNode{
			Name: "表", NodeType: "tables", Loaded: true, Expanded: true, Count: testSchemaPageSize, HasMore: true,
			Children: []*SchemaNode{{Name: "t1", NodeType: "table"}},
		}
		complete = &SchemaNode{
			Name: "视图", NodeType: "views", Loaded: true, Expanded: true, Count: 3,
			Children: []*SchemaNode{{Name: "v1", NodeType: "view"}, {Name: "v2", NodeType: "view"}, {Name: "v3", NodeType: "view"}},
		}
		unloaded = &SchemaNode{Name: "函数", NodeType: "functions"}
		v.schemaRoot = schemaNodeFor("connection", true, partial, complete, unloaded)
		v.schemaRowsCacheValid = true
		return partial, complete, unloaded
	}

	v := newTestView()
	partial, complete, unloaded := buildTree(v)

	// 全部（默认）→ 200 条：真变化，退回只装一页的那一支。
	v.SetSchemaPageLimit(testSchemaPageSize)

	if partial.Loaded || partial.Expanded || partial.HasMore || partial.Count != 0 || len(partial.Children) != 0 {
		t.Fatalf("只装了一页的分类没退回未加载：%+v", partial)
	}
	if !complete.Loaded || !complete.Expanded || complete.Count != 3 || len(complete.Children) != 3 {
		t.Fatalf("完整加载过的分类被动了：%+v", complete)
	}
	if unloaded.Loaded || len(unloaded.Children) != 0 {
		t.Fatalf("本来就没加载的分类被动了：%+v", unloaded)
	}
	if v.schemaRowsCacheValid {
		t.Error("改了档位却没作废行表：界面上还挂着旧那一页")
	}
	if got := v.schemaPageLimit(); got != testSchemaPageSize {
		t.Fatalf("档位没落到字段上：%d", got)
	}

	// 负对照：同一个档位再设一次是空操作，树上那支原样不动（下面那支 200→全部 才有对照价值）。
	againPartial, _, _ := buildTree(v)
	v.SetSchemaPageLimit(testSchemaPageSize)
	if !againPartial.Loaded || !againPartial.HasMore {
		t.Fatalf("设了同一个档位却动了树：%+v", againPartial)
	}

	// 200 条 → 全部：反方向也要退。
	v.SetSchemaPageLimit(config.SchemaPageLimitUnlimited)
	if againPartial.Loaded || againPartial.HasMore || len(againPartial.Children) != 0 {
		t.Fatalf("换回全部档没退回只装一页的分类：%+v", againPartial)
	}
	if got := v.schemaPageLimit(); got != config.SchemaPageLimitUnlimited {
		t.Fatalf("换回全部档没落到字段上：%d", got)
	}
}

// pagingHarness 起一份"树 + 已塞进热池的脚本化连接"的现场：`startSchemaLoadMore`
// 会经 metadataDBFor 取连接，而 pool 里已经有这一条 ⇒ 它不会去拨真库。
//
// 这是白盒（注的是连接，不是行为）：被验的是**追加语义**本身——offset 从已加载条数续、
// 结果是 append、兄弟节点一个不动、翻到最后一页时那一行消失。
func pagingHarness(t *testing.T, content [][]driver.Value) (*View, *config.ConnectionProfile, *metadataDriver) {
	t.Helper()
	closeLoggersForTest(t)
	drv, db := openMetadataDB(t, []string{"name"}, content...)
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
	return v, profile, drv
}

func waitForSchemaLoad(t *testing.T, v *View, want func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		v.drainLoadResults()
		if want() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	v.drainLoadResults()
	t.Fatal("等不到这次加载落地")
}

// TestStartSchemaLoadMoreAppendsNextPage：第一页 200 条 + 还有更多 ⇒ 点「加载更多…」
// 应当**追加**第 201 条起的一页，兄弟（另一个分类文件夹）原样不动。
func TestStartSchemaLoadMoreAppendsNextPage(t *testing.T) {
	first := make([]*SchemaNode, 0, 200)
	for i := 0; i < 200; i++ {
		first = append(first, &SchemaNode{Name: "t", Kind: SchemaTable, NodeType: "table"})
	}
	folder, morePath := pagingFolder("表", "tables", first)
	sibling := &SchemaNode{Name: "视图", Kind: SchemaFolder, NodeType: "views", Payload: "lingshu", Schema: "dbo", Connection: "分页库"}
	root := pagingRoot(folder, sibling)

	// 第二页只有 3 条（不满一页）⇒ 追加完这一行要消失。
	v, _, drv := pagingHarness(t, [][]driver.Value{{"t201"}, {"t202"}, {"t203"}})
	// 选一个具体档位：默认档是「全部」，不选就永远走不到分页那条路（§6.25）。
	v.SetSchemaPageLimit(testSchemaPageSize)
	v.schemaRoot = root

	v.startSchemaLoadMore(folder, schemaPathParent(morePath))
	waitForSchemaLoad(t, v, func() bool { return !v.loading[schemaPathParent(morePath)] })

	if folder.Count != 203 {
		t.Fatalf("追加后 Count = %d, want 203（第一页 200 + 第二页 3）", folder.Count)
	}
	if got := countSchemaObjects(folder); got != 203 {
		t.Fatalf("追加后对象数 = %d, want 203", got)
	}
	if folder.HasMore {
		t.Fatal("第二页不满一页，HasMore 应当为假")
	}
	for _, child := range folder.Children {
		if child.NodeType == schemaNodeMore {
			t.Fatalf("翻到最后一页后「加载更多…」还在：%+v", child)
		}
	}
	// 第一页那 200 条一条都不能少（追加是 append，不是替换）。
	if len(folder.Children) != 203 || folder.Children[0].Name != "t" || folder.Children[200].Name != "t201" {
		t.Fatalf("追加后的行不对：%d 行，第 201 条 = %q", len(folder.Children), folder.Children[200].Name)
	}
	// 兄弟节点一个都没动。
	if len(sibling.Children) != 0 || sibling.Count != 0 || sibling.HasMore {
		t.Fatalf("兄弟节点被动过：%+v", sibling)
	}
	// 发出去的那条查询带的是**第二页**的窗口（offset = 200，limit = 200 + 1 探测）。
	call := lastCall(t, drv)
	if !strings.Contains(call.query, "OFFSET @p2 ROWS FETCH NEXT @p3 ROWS ONLY") {
		t.Fatalf("查询没有分页片段：\n%s", call.query)
	}
	if len(call.args) != 3 || call.args[0] != driver.Value("dbo") ||
		call.args[1] != driver.Value(int64(200)) || call.args[2] != driver.Value(int64(201)) {
		t.Fatalf("分页绑定值 = %v, want [dbo 200 201]（schema 还在 + 首页 200 +1 探测）", call.args)
	}
}

// TestToggleMoreRowRoutesToItsFolder：「加载更多…」那一行的点击要落到**父文件夹**上
// （节点上没有父指针，靠**行路径**回查），并且 offset 从"已加载条数"接着数——
// 这一条与上一条互为正对照：上一条的 offset 恰好等于页大小（200），只有这一条
// （首页只装下 1 条）能把"offset 写死成页大小"的写法分辨出来。
func TestToggleMoreRowRoutesToItsFolder(t *testing.T) {
	folder, morePath := pagingFolder("表", "tables", []*SchemaNode{{Name: "t1", Kind: SchemaTable, NodeType: "table"}})
	root := pagingRoot(folder)
	folderPath := schemaPathParent(morePath)

	// 第二页取满一页（200+1 行）⇒ 那一行要留在树上，Desc 换成新的已加载条数。
	content := make([][]driver.Value, 0, testSchemaPageSize+1)
	for i := 0; i < testSchemaPageSize+1; i++ {
		content = append(content, []driver.Value{fmt.Sprintf("t%d", i+2)})
	}
	v, _, drv := pagingHarness(t, content)
	v.SetSchemaPageLimit(testSchemaPageSize)
	v.schemaRoot = root
	more := folder.Children[len(folder.Children)-1]

	v.toggleSchemaNode(more, morePath)
	if !v.loading[folderPath] {
		t.Fatalf("点「加载更多…」没有落到父文件夹上：loading=%v", v.loading)
	}
	// 这一行自己**不许**被当成可展开节点去加载（它没有下一层）。
	if v.loading[morePath] {
		t.Fatal("「加载更多…」那一行被当成普通节点去加载了")
	}
	waitForSchemaLoad(t, v, func() bool { return !v.loading[folderPath] })
	if got := countSchemaObjects(folder); got != 1+testSchemaPageSize {
		t.Fatalf("追加后对象数 = %d, want %d（1 + 一页）", got, 1+testSchemaPageSize)
	}
	if !folder.HasMore {
		t.Fatal("第二页取满一页，HasMore 应当仍为真")
	}
	last := folder.Children[len(folder.Children)-1]
	if last.NodeType != schemaNodeMore {
		t.Fatalf("还有更多时那一行不该消失：末行 = %+v", last)
	}
	if !strings.Contains(last.Desc, fmt.Sprintf("%d", 1+testSchemaPageSize)) {
		t.Fatalf("那一行的计数没跟着长：%q", last.Desc)
	}
	// offset 是"已加载 1 条"，不是页大小。
	call := lastCall(t, drv)
	if len(call.args) != 3 || call.args[1] != driver.Value(int64(1)) || call.args[2] != driver.Value(int64(testSchemaPageSize+1)) {
		t.Fatalf("第二页的窗口 = %v, want [dbo 1 %d]", call.args, testSchemaPageSize+1)
	}
}

// pagingFolder 造一个已装好首页、末尾挂着「加载更多…」的分类文件夹，并交回那一行的行路径。
// 行路径按渲染器那套口径拼（`root/连接名/库/表/加载更多…`）——被验的回查正是按它做的。
func pagingFolder(name, nodeType string, children []*SchemaNode) (*SchemaNode, string) {
	folder := &SchemaNode{
		Name: name, Kind: SchemaFolder, NodeType: nodeType, Loaded: true, Expanded: true,
		Payload: "lingshu", Schema: "dbo", Connection: "分页库", Database: "lingshu",
	}
	folder.HasMore = true
	folder.Children = withSchemaMoreRow(folder, children, true)
	folder.Count = len(children)
	return folder, "root/分页库/" + name + "/" + schemaNodeMoreName
}

// pagingRoot 造一棵真实形状的树：合成的根（`root` 那一段）→ 连接 → 分类文件夹。
func pagingRoot(children ...*SchemaNode) *SchemaNode {
	conn := &SchemaNode{Name: "分页库", Kind: SchemaFolder, NodeType: "connection", Loaded: true, Expanded: true, Connection: "分页库"}
	conn.Children = append(conn.Children, children...)
	root := &SchemaNode{Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true}
	root.Children = []*SchemaNode{conn}
	return root
}
