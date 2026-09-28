package sql_query

import (
	"database/sql/driver"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// §6.21.28 的闸门：二期收尾③的两件——右键「刷新这一层」（单节点刷新）与
// 补全目录的闲置淘汰。分三层：
//
//	① 纯函数：`evictIdleCompletionCatalogs` 的三档保留（在用／在填／未到点）；
//	② 白盒＋脚本化驱动：单节点刷新**走生产的取数通路**（pagingHarness 把连接
//	   塞进热池，所以不会去拨真库），断「只重发了这一层」「兄弟一个没动」
//	   「本层旧子节点被整体换掉」「搜索标记就地清掉」「在飞时不重入」；
//	③ 菜单种类表（view_test.go 那张表）：文件夹与表节点要给这一项，四家都支持。

func TestEvictIdleCompletionCatalogs(t *testing.T) {
	now := time.Date(2026, 9, 28, 22, 0, 0, 0, time.Local)
	fresh := func() *completionCatalog {
		c := newCompletionCatalog()
		c.lastUsed = now
		return c
	}
	idle := func() *completionCatalog {
		c := newCompletionCatalog()
		c.lastUsed = now.Add(-completionCatalogIdleTTL)
		return c
	}
	catalogs := map[string]*completionCatalog{
		"闲置无人用": idle(),
		"闲置但在用": idle(),
		"刚用过":   fresh(),
		"闲置在填":  idle(),
		"边界正好":  idle(),
	}
	catalogs["闲置在填"].loading = true
	inUse := map[string]struct{}{"闲置但在用": {}}

	got := evictIdleCompletionCatalogs(catalogs, inUse, now, completionCatalogIdleTTL)
	want := []string{"边界正好", "闲置无人用"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("该淘汰的键 = %v, want %v（在用／在填／未到点都留着）", got, want)
	}

	// 未到点：只差一纳秒都不算闲置。
	almost := fresh()
	almost.lastUsed = now.Add(-completionCatalogIdleTTL + time.Nanosecond)
	if evicted := evictIdleCompletionCatalogs(map[string]*completionCatalog{"x": almost}, nil, now, completionCatalogIdleTTL); len(evicted) != 0 {
		t.Fatalf("差一纳秒就被清掉了：%v", evicted)
	}
	// ttl <= 0 视为不做淘汰（手改配置的 -1 不该把整张表扫空）。
	if evicted := evictIdleCompletionCatalogs(catalogs, nil, now, 0); len(evicted) != 0 {
		t.Fatalf("ttl=0 仍然清了 %v", evicted)
	}
	// 空表不 panic。
	if evicted := evictIdleCompletionCatalogs(nil, nil, now, completionCatalogIdleTTL); len(evicted) != 0 {
		t.Fatalf("空表交回了 %v", evicted)
	}
}

// TestSweepCompletionCatalogsKeepsKeysInUse 把「在用」那一格接到真的页签上：
// 键由 completionCatalogKey(资产, 库, Schema) 现算，页签指着哪一格，哪一格就不许清。
func TestSweepCompletionCatalogsKeepsKeysInUse(t *testing.T) {
	closeLoggersForTest(t)
	profile := &config.ConnectionProfile{Name: "补全库", Type: config.ProfileMSSQL, Host: "h"}
	config.SetProfiles([]config.ConnectionProfile{*profile})
	t.Cleanup(func() { config.SetProfiles(nil) })

	v := newTestView()
	page := v.currentPage()
	page.Connection, page.Database, page.Schema = "补全库", "lingshu", "dbo"

	inUse := v.completionCatalog(profile, "lingshu", "dbo")
	orphan := v.completionCatalog(profile, "另一库", "dbo")
	now := time.Now()
	inUse.lastUsed = now.Add(-2 * completionCatalogIdleTTL)
	orphan.lastUsed = now.Add(-2 * completionCatalogIdleTTL)

	if got := v.sweepCompletionCatalogs(now); got != 1 {
		t.Fatalf("清掉 %d 份，期望 1（只该清没人指着的那一份）", got)
	}
	if v.completionCatalogs[completionCatalogKey(profile, "lingshu", "dbo")] == nil {
		t.Fatal("页签正指着的那一份被清掉了：那个页签的补全候选会凭空消失")
	}
	if v.completionCatalogs[completionCatalogKey(profile, "另一库", "dbo")] != nil {
		t.Fatal("没人指着的闲置目录没被清掉")
	}
	// 负对照：刚用过的目录（同一时刻取一次就把 lastUsed 顶到 now）不该被清。
	kept := v.completionCatalog(profile, "第三库", "dbo")
	if got := v.sweepCompletionCatalogs(time.Now()); got != 0 {
		t.Fatalf("刚取用的目录被清掉了 %d 份", got)
	}
	if v.completionCatalogs[completionCatalogKey(profile, "第三库", "dbo")] != kept {
		t.Fatal("刚取用的目录换了对象")
	}
}

// refreshLayerFixture 造一棵「连接 → 表文件夹（已加载）＋ 视图文件夹（已加载）」的树，
// 并复用 pagingHarness 那份「连接已塞进热池」的现场：刷新走的是生产的
// startLoadNode → loadNodeChildrenData → 目录查询，只是那条连接是脚本化驱动。
func refreshLayerFixture(t *testing.T) (*View, *SchemaNode, *SchemaNode, *SchemaNode, *metadataDriver, string, string) {
	t.Helper()
	folder := &SchemaNode{
		Name: "表", Kind: SchemaFolder, NodeType: "tables", Loaded: true, Expanded: true,
		Payload: "lingshu", Schema: "dbo", Connection: "分页库", Database: "lingshu",
		Count: 1, Desc: schemaDescOnline,
		Children: []*SchemaNode{{Name: "t1", Kind: SchemaTable, NodeType: "table"}},
	}
	sibling := &SchemaNode{
		Name: "视图", Kind: SchemaFolder, NodeType: "views", Loaded: true, Expanded: true,
		Payload: "lingshu", Schema: "dbo", Connection: "分页库", Database: "lingshu",
		Count: 1, Desc: schemaDescOnline,
		Children: []*SchemaNode{{Name: "v1", Kind: SchemaView, NodeType: "view"}},
	}
	root := pagingRoot(folder, sibling)
	v, _, drv := pagingHarness(t, [][]driver.Value{{"t_new"}})
	v.schemaRoot = root
	return v, root, folder, sibling, drv, "root/分页库/表", "root/分页库/视图"
}

// TestStartNodeRefreshReloadsOnlyThisLayer：刷新一个文件夹 = 清掉它这一层的旧内容、
// 重发**它自己**那条目录查询；兄弟节点一个字段都不许动。
func TestStartNodeRefreshReloadsOnlyThisLayer(t *testing.T) {
	v, root, folder, sibling, drv, folderPath, siblingPath := refreshLayerFixture(t)
	// 这一支下面挂着两条展开恢复请求（它自己 + 它下面一层），刷新时都要丢弃；
	// 兄弟那一条必须留着。
	v.reexpand = map[string]struct{}{folderPath: {}, folderPath + "/t1": {}, siblingPath: {}}
	// 搜索命中的残留标记：刷新出来的是"完整这一层"，两个标记都要就地清掉。
	folder.SearchFilled = true
	folder.SearchOnly = true

	v.startNodeRefresh(folder, folderPath)

	if folder.Loaded || folder.HasMore || len(folder.Children) != 0 || folder.Count != 0 {
		t.Fatalf("刷新没有先清掉这一层的旧内容：%+v", folder)
	}
	if folder.Desc != "" || folder.Online {
		t.Fatalf("刷新后旧的状态文案还挂着：Desc=%q Online=%t", folder.Desc, folder.Online)
	}
	if folder.SearchFilled || folder.SearchOnly {
		t.Fatal("刷新没有清掉搜索标记：清空搜索框时这一支会被整支丢掉")
	}
	if !v.loading[folderPath] {
		t.Fatalf("刷新没有起加载：loading=%v", v.loading)
	}
	if len(v.loading) != 1 {
		t.Fatalf("这一支的刷新把别的加载也带上了：loading=%v", v.loading)
	}
	if _, ok := v.reexpand[folderPath]; ok {
		t.Fatal("刷新后仍留着这一支的展开恢复请求（它认的是旧节点）")
	}
	if _, ok := v.reexpand[siblingPath]; !ok {
		t.Fatal("兄弟的展开恢复请求被误删")
	}
	// 兄弟：一个字段都不许动。
	if !sibling.Loaded || sibling.Count != 1 || len(sibling.Children) != 1 || sibling.Children[0].Name != "v1" {
		t.Fatalf("兄弟节点被动过：%+v", sibling)
	}

	waitForSchemaLoad(t, v, func() bool { return !v.loading[folderPath] })

	if !folder.Loaded || folder.Count != 1 || len(folder.Children) != 1 || folder.Children[0].Name != "t_new" {
		t.Fatalf("刷新后的这一层不对：Loaded=%t Count=%d children=%+v", folder.Loaded, folder.Count, folder.Children)
	}
	if folder.Desc != schemaDescOnline || !folder.Online || !folder.Expanded {
		t.Fatalf("刷新成功后的状态没写回：Desc=%q Online=%t Expanded=%t", folder.Desc, folder.Online, folder.Expanded)
	}
	if v.schemaRoot != root {
		t.Fatal("单节点刷新不该换根")
	}

	// 发出去的查询：**只有这一层那条**（外加一次版本探测，能力表那格按资产缓存）。
	calls := drv.recorded()
	tables, views, probes := 0, 0, 0
	for _, call := range calls {
		switch {
		case strings.Contains(call.query, "sys.tables"):
			tables++
			if !strings.Contains(call.query, "[lingshu].sys.tables") || !strings.Contains(call.query, "s.name = @p1") {
				t.Fatalf("表目录查询的形状不对：\n%s", call.query)
			}
			if len(call.args) != 1 || call.args[0] != driver.Value("dbo") {
				t.Fatalf("表目录查询绑定值 = %v, want [dbo]", call.args)
			}
		case strings.Contains(call.query, "sys.views"):
			views++
		default:
			probes++
		}
	}
	if tables != 1 {
		t.Fatalf("表目录查询发了 %d 条，期望 1：%+v", tables, calls)
	}
	if views != 0 {
		t.Fatalf("刷新一层却动了兄弟（视图目录查询 %d 条）", views)
	}
	if probes > 1 {
		t.Fatalf("多发了 %d 条意料之外的查询：%+v", probes, calls)
	}
}

// TestStartNodeRefreshIsNoOpWhileLoading：那一层正在飞的时候再点一次不发第二条查询
// （startLoadNode 的重入闸门），旧内容也保持原样。
func TestStartNodeRefreshIsNoOpWhileLoading(t *testing.T) {
	v, _, folder, _, _, folderPath, _ := refreshLayerFixture(t)
	v.loading = map[string]bool{folderPath: true}

	v.startNodeRefresh(folder, folderPath)

	if !folder.Loaded || folder.Count != 1 || len(folder.Children) != 1 {
		t.Fatalf("在飞时点刷新不该清这一层：%+v", folder)
	}
	if len(v.loading) != 1 {
		t.Fatalf("loading 被动过：%v", v.loading)
	}

	// 空节点与空路径都不 panic、也不起加载。
	v.startNodeRefresh(nil, "root/x")
	v.startNodeRefresh(folder, "")
	if len(v.loading) != 1 {
		t.Fatalf("非法入参起了加载：%v", v.loading)
	}
}

// TestStartNodeRefreshClassifiesNothingOnFailureYet 是一处**如实记下的边界**：
// 此刻加载失败仍走 `Desc = "打开失败"` 那一条（错误分类是 §6.21.15 ④，另一笔）。
// 这条闸门钉的是"失败后这一层被清空且不再挂旧内容"，不是分类本身。
func TestStartNodeRefreshClearsLayerOnFailure(t *testing.T) {
	closeLoggersForTest(t)
	// 没有可用资产 ⇒ startLoadNode 起不来（profile 找不到），这一层保持"已清空"。
	config.SetProfiles(nil)
	v := newTestView()
	folder := &SchemaNode{
		Name: "表", Kind: SchemaFolder, NodeType: "tables", Loaded: true, Expanded: true,
		Connection: "不存在的资产", Payload: "lingshu", Count: 3,
		Children: []*SchemaNode{{Name: "t1"}, {Name: "t2"}, {Name: "t3"}}, Desc: schemaDescOnline,
	}
	v.schemaRoot = pagingRoot(folder)

	v.startNodeRefresh(folder, "root/分页库/表")

	if folder.Loaded || folder.Count != 0 || len(folder.Children) != 0 {
		t.Fatalf("刷新后这一层没保持清空：%+v", folder)
	}
	// 负对照：加载确实没起来（没有资产可拨号）——这正是"清空后等着重取"的形状，
	// 与上面那条"在飞时不重入"合起来说明清空与起载是两步、各自有闸门。
	if v.loading["root/分页库/表"] {
		t.Fatal("没有资产时不该起加载")
	}
}

// TestRefreshLayerActionIsWired 保证菜单那一段接线在：`handleSchemaMenuAction` 收到
// "refresh_layer" 必须调到 `startNodeRefresh`。走的是**生产入口**（不是直接调它），
// 先例与理由同 §6.21.25 那条端到端闸门：接线坏了只有真机能看出来。
//
// 菜单项本身（文件夹与表节点各给哪几项）由 view_test.go 那张种类表钉着，两条互补。
func TestRefreshLayerActionIsWired(t *testing.T) {
	v, _, folder, _, _, folderPath, _ := refreshLayerFixture(t)
	v.schemaMenuNode, v.schemaMenuPath = folder, folderPath

	// 刷新这一支不读 gtx（弹窗那几支才读），给一个最小上下文即可。
	v.handleSchemaMenuAction(gio.Context{Ops: new(op.Ops), Metric: unit.Metric{}}, "refresh_layer", folder, folderPath)

	if !v.loading[folderPath] {
		t.Fatalf("菜单动作没接到 startNodeRefresh 上：loading=%v", v.loading)
	}
}

// TestFolderMenuRefreshLayerClick 是这一条的**跨帧点击闸门**：文件夹在 §6.21.28
// 之前根本没有右键菜单（`schemaMenuItems` 没有 SchemaFolder 那一支），所以「文件夹
// 能开菜单、菜单里那一项点得到、点下去真的重取这一层」这条链只有真输入才验得了。
// 手法照抄 view_test 那条右键闸门（真 input.Router、跨帧注入）。
func TestFolderMenuRefreshLayerClick(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)
	// 指向一个必然立刻拒绝的端口：加载协程起步就失败，测试不会挂在拨号上。
	config.SetProfiles([]config.ConnectionProfile{{
		ID: "p1", Name: "测试连接", Type: config.ProfileMSSQL, Host: "127.0.0.1", Port: 1,
	}})
	t.Cleanup(func() { config.SetProfiles(nil) })

	v := newTestView()
	th := theme.New()
	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}
	v.syncProfiles()

	category := &SchemaNode{
		Name: "表", Kind: SchemaFolder, NodeType: "tables", Loaded: true, Expanded: true,
		Connection: "测试连接", Database: "DB", Payload: "DB",
		Count: 1, Desc: schemaDescOnline,
		Children: []*SchemaNode{{Name: "dbo.orders", Kind: SchemaTable, NodeType: "table", Connection: "测试连接", Database: "DB"}},
	}
	db := &SchemaNode{Name: "DB", Kind: SchemaFolder, NodeType: "database", Loaded: true, Expanded: true, Connection: "测试连接", Children: []*SchemaNode{category}}
	conn := &SchemaNode{Name: "测试连接", Kind: SchemaFolder, NodeType: "connection", Connection: "测试连接", Loaded: true, Expanded: true, Children: []*SchemaNode{db}}
	v.schemaRoot = &SchemaNode{Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true, Children: []*SchemaNode{conn}}
	v.loading = map[string]bool{}
	frame()

	folderPath := ""
	for _, row := range v.schemaRows {
		if row.node == category {
			folderPath = row.path
			break
		}
	}
	if folderPath == "" {
		t.Fatalf("分类文件夹没有出现在行表里：%v", schemaPaths(v))
	}
	idx := -1
	for i, row := range v.schemaRows {
		if row.path == folderPath {
			idx = i
			break
		}
	}
	rowH := v.schemaRowHeightAt(idx)
	rowTop := v.schemaListOriginY + v.schemaRowMenuY(folderPath, gtx)
	clickPt := f32.Pt(24, float32(rowTop+rowH/2))
	r.Queue(
		pointer.Event{Kind: pointer.Move, PointerID: 7, Source: pointer.Mouse, Position: clickPt, Time: time.Second * 9},
		pointer.Event{Kind: pointer.Press, PointerID: 7, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: clickPt, Time: time.Second * 10},
		pointer.Event{Kind: pointer.Release, PointerID: 7, Source: pointer.Mouse, Position: clickPt, Time: time.Second*10 + time.Millisecond},
	)
	frame()

	if !v.schemaMenuOpen || v.schemaMenuNode != category {
		t.Fatalf("右键文件夹没开出菜单：open=%t node=%+v", v.schemaMenuOpen, v.schemaMenuNode)
	}
	if items := v.schemaMenuItems(); len(items) != 1 || items[0].action != "refresh_layer" {
		t.Fatalf("文件夹菜单 = %+v，want 只有「刷新这一层」", items)
	}

	menuPt := f32.Pt(float32(v.schemaMenuX+20), float32(v.schemaMenuY+4+17))
	r.Queue(
		pointer.Event{Kind: pointer.Move, PointerID: 8, Source: pointer.Mouse, Position: menuPt, Time: time.Second * 20},
	)
	frame()
	r.Queue(
		pointer.Event{Kind: pointer.Press, PointerID: 8, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: menuPt, Time: time.Second*20 + time.Millisecond},
		pointer.Event{Kind: pointer.Release, PointerID: 8, Source: pointer.Mouse, Position: menuPt, Time: time.Second*20 + 2*time.Millisecond},
	)
	frame()

	if v.schemaMenuOpen {
		t.Fatal("点了「刷新这一层」之后菜单没收起")
	}
	if !v.loading[folderPath] {
		t.Fatalf("点下去没有重取这一层：loading=%v", v.loading)
	}
	if category.Loaded || len(category.Children) != 0 {
		t.Fatalf("点下去没有先清掉这一层：%+v", category)
	}
}
