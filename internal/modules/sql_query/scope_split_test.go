package sql_query

import (
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

// §6.14 的离线闸门：补上「数据库」这一层之后，一个页签/一个节点的目标从一格变成
// 两格（库 + Schema）。两格分错不会报错，只会读到另一个库/另一个 Schema 的东西，
// 所以每一处「读哪一格」的判断都在这里逐方言钉住。实机那一份见
// TestLivePostgresCrossDatabaseTree——它补的是这里看不见的「拨错库」。

func TestMetadataNeedsScopedDialOnlyForPGForeignDatabase(t *testing.T) {
	pg := &config.ConnectionProfile{Name: "pg", Type: config.ProfilePostgres, Database: "postgres"}
	cases := []struct {
		name     string
		profile  *config.ConnectionProfile
		database string
		want     bool
	}{
		{"本库走热池", pg, "postgres", false},
		{"空库名走热池", pg, "", false},
		{"纯空白走热池", pg, "   ", false},
		{"两侧都去空白", pg, "  postgres  ", false},
		{"别的库必须换连接", pg, "lingshu", true},
		{"大小写不同的库名算另一个库", pg, "POSTGRES", true},
		// 资产没填库时 pg_database 列出来的每一个都是「非默认」：目录每库一份，
		// 拿一条没定库的连接去读等于赌服务端给哪个。
		{"资产没填库也要按节点拨号", &config.ConnectionProfile{Type: config.ProfilePostgres}, "any", true},
		// 另外三家的树本来就有 database 层，走的是热池 + USE/ALTER 那一套。
		// 这一行是回归防护：把判断写成「所有方言都换连接」会一次改掉三种树的接线。
		{"MSSQL 跨库不换连接", &config.ConnectionProfile{Type: config.ProfileMSSQL, Database: "master"}, "Sales", false},
		{"MySQL 跨库不换连接", &config.ConnectionProfile{Type: config.ProfileMySQL, Database: "app"}, "other", false},
		{"Oracle 不换连接", &config.ConnectionProfile{Type: config.ProfileOracle, Database: "ORCL"}, "HR", false},
		{"没有资产不换连接", nil, "lingshu", false},
	}
	for _, tc := range cases {
		if got := metadataNeedsScopedDial(tc.profile, tc.database); got != tc.want {
			t.Errorf("%s: metadataNeedsScopedDial = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestResolveExecTargetSplitsDatabaseAndSchema(t *testing.T) {
	cases := []struct {
		name      string
		profile   *config.ConnectionProfile
		page      *QueryPage
		wantDSNDB string
		wantScope string
	}{
		{
			name: "MSSQL 连接串留空，目标库靠 USE",
			profile: &config.ConnectionProfile{
				Type: config.ProfileMSSQL, Database: "master",
			},
			page:      &QueryPage{Database: "Sales"},
			wantScope: "Sales",
		},
		{
			name: "MSSQL 页签没选库时退回资产的默认库",
			profile: &config.ConnectionProfile{
				Type: config.ProfileMSSQL, Database: "master",
			},
			page:      &QueryPage{},
			wantScope: "master",
		},
		{
			// 另外三家从不读 page.Schema：这一行钉的是「给 PG 加的那一格不会漏到别人身上」。
			name: "MSSQL 忽略 Schema 格",
			profile: &config.ConnectionProfile{
				Type: config.ProfileMSSQL, Database: "master",
			},
			page:      &QueryPage{Database: "Sales", Schema: "dbo"},
			wantScope: "Sales",
		},
		{
			name: "MySQL 库进连接串",
			profile: &config.ConnectionProfile{
				Type: config.ProfileMySQL, Database: "app",
			},
			page:      &QueryPage{Database: "audit"},
			wantDSNDB: "audit",
			wantScope: "audit",
		},
		{
			name: "Oracle 的 Database 格本来就是 Schema",
			profile: &config.ConnectionProfile{
				Type: config.ProfileOracle, Database: "ORCL",
			},
			page:      &QueryPage{Database: "HR"},
			wantDSNDB: "ORCL",
			wantScope: "HR",
		},
		{
			name: "Oracle 选中服务名时不切会话",
			profile: &config.ConnectionProfile{
				Type: config.ProfileOracle, Database: "ORCL",
			},
			page:      &QueryPage{Database: "ORCL"},
			wantDSNDB: "ORCL",
			wantScope: "",
		},
		{
			name: "PG 两格各走各的",
			profile: &config.ConnectionProfile{
				Type: config.ProfilePostgres, Database: "postgres",
			},
			page:      &QueryPage{Database: "lingshu", Schema: "iam"},
			wantDSNDB: "lingshu",
			wantScope: "iam",
		},
		{
			// 整份改动最贵的一条：页签只选了库、没选 Schema 时，作用域必须是空。
			// 写成「target.Scope = database」看着像省事，PG 收到一个不存在的
			// search_path 项不报错也不提示，症状是换了库之后所有非限定名都查不到。
			name: "PG 只选库时作用域为空",
			profile: &config.ConnectionProfile{
				Type: config.ProfilePostgres, Database: "postgres",
			},
			page:      &QueryPage{Database: "lingshu"},
			wantDSNDB: "lingshu",
			wantScope: "",
		},
		{
			name: "PG 页签没选库时退回资产里填的那个",
			profile: &config.ConnectionProfile{
				Type: config.ProfilePostgres, Database: "postgres",
			},
			page:      &QueryPage{Schema: "public"},
			wantDSNDB: "postgres",
			wantScope: "public",
		},
		{
			name: "PG 只有 Schema 不会污染连接串",
			profile: &config.ConnectionProfile{
				Type: config.ProfilePostgres, Database: "postgres",
			},
			page:      &QueryPage{Database: "his", Schema: "base"},
			wantDSNDB: "his",
			wantScope: "base",
		},
	}
	for _, tc := range cases {
		target := resolveExecTarget(tc.profile, tc.page)
		if target.Profile.Database != tc.wantDSNDB {
			t.Errorf("%s: 连接串里的库 = %q, want %q", tc.name, target.Profile.Database, tc.wantDSNDB)
		}
		if target.Scope != tc.wantScope {
			t.Errorf("%s: 会话作用域 = %q, want %q", tc.name, target.Scope, tc.wantScope)
		}
		// resolveExecTarget 拿到的是副本，不能把页签/资产的原地改掉。
		if tc.profile.Database == "" && target.Profile.Database != "" {
			t.Errorf("%s: 改动了入参资产", tc.name)
		}
	}

	// 全局不变量：PG 的作用域那一格永远不许等于任何一个库名。上面每条用例单独看
	// 都对，不代表整张表里没有一条恰好把库名当 Schema 送进去——这一遍把这条
	// 「不可能」（§6.14.1 ③）逐条重跑一遍。
	pg := &config.ConnectionProfile{Type: config.ProfilePostgres, Database: "postgres"}
	for _, name := range []string{"postgres", "lingshu", "his", "template1", ""} {
		for _, schema := range []string{"public", "iam", ""} {
			scope := resolveExecTarget(pg, &QueryPage{Database: name, Schema: schema}).Scope
			if scope == name && name != "" {
				t.Fatalf("PG 作用域收到了库名 %q", name)
			}
		}
	}
}

func TestApplyNodeScopeToPagePerDialect(t *testing.T) {
	config.SetProfiles([]config.ConnectionProfile{
		{Name: "pg", Type: config.ProfilePostgres, Database: "postgres"},
		{Name: "ms", Type: config.ProfileMSSQL, Database: "master"},
	})
	t.Cleanup(func() { config.SetProfiles(nil) })
	v := NewView()

	cases := []struct {
		name       string
		connection string
		node       *SchemaNode
		wantDB     string
		wantSchema string
	}{
		{
			name:       "PG schema 节点：两格各归各",
			connection: "pg",
			node:       &SchemaNode{NodeType: "schema", Name: "iam", Database: "lingshu", Schema: "iam", Payload: "iam"},
			wantDB:     "lingshu", wantSchema: "iam",
		},
		{
			name:       "PG 表节点带上下来的两格",
			connection: "pg",
			node:       &SchemaNode{NodeType: "table", Kind: SchemaTable, Name: "orders", Database: "his", Schema: "base", Payload: "base"},
			wantDB:     "his", wantSchema: "base",
		},
		{
			// 右键库节点新建查询：页签要落到那个库，但作用域必须留空。
			// 这一行同时钉住 postgresNodeSchema 对 database 节点的守卫——
			// 库节点的 Payload 就是库名，退路一旦读它就等于把库名送进 search_path。
			name:       "PG database 节点不填 Schema",
			connection: "pg",
			node:       &SchemaNode{NodeType: "database", Name: "lingshu", Database: "lingshu", Payload: "lingshu"},
			wantDB:     "lingshu", wantSchema: "",
		},
		{
			name:       "PG 连接根节点两格都空",
			connection: "pg",
			node:       &SchemaNode{NodeType: "connection", Name: "pg"},
			wantDB:     "", wantSchema: "",
		},
		{
			name:       "MSSQL 仍按老口径：Database 优先，空了退 Payload",
			connection: "ms",
			node:       &SchemaNode{NodeType: "schema", Name: "dbo", Payload: "Sales"},
			wantDB:     "Sales", wantSchema: "",
		},
		{
			name:       "MSSQL 两格都在时取 Database",
			connection: "ms",
			node:       &SchemaNode{NodeType: "table", Name: "Orders", Database: "Sales", Payload: "Sales"},
			wantDB:     "Sales", wantSchema: "",
		},
	}
	for _, tc := range cases {
		page := &QueryPage{Connection: tc.connection, Database: "旧库", Schema: "旧schema"}
		v.applyNodeScopeToPage(page, tc.node)
		if page.Database != tc.wantDB || page.Schema != tc.wantSchema {
			t.Errorf("%s: 页签目标 = (库 %q, schema %q), want (%q, %q)",
				tc.name, page.Database, page.Schema, tc.wantDB, tc.wantSchema)
		}
	}

	// 认不出资产时按非 PG 口径走：这一支护的是「节点里存的历史连接名被删掉」之后，
	// 页签目标不该莫名其妙多出一个 Schema 格。
	unknown := &QueryPage{Connection: "已删除"}
	v.applyNodeScopeToPage(unknown, &SchemaNode{NodeType: "schema", Name: "iam", Database: "lingshu", Schema: "iam"})
	if unknown.Database != "lingshu" || unknown.Schema != "" {
		t.Fatalf("资产认不出时的目标 = (库 %q, schema %q)", unknown.Database, unknown.Schema)
	}

	v.applyNodeScopeToPage(nil, &SchemaNode{})
	v.applyNodeScopeToPage(&QueryPage{Connection: "pg"}, nil)
}

func TestCompletionCatalogKeySeparatesPGDatabases(t *testing.T) {
	pg := &config.ConnectionProfile{Name: "pg", Type: config.ProfilePostgres}
	// 同一实例上 lingshu.iam 与 postgres.iam 是两个不相干的目录。撞了 key 的话，
	// 先展开的那个库把表列灌进缓存，另一个库的补全就直接拿它当候选词。
	if completionCatalogKey(pg, "lingshu", "iam") == completionCatalogKey(pg, "postgres", "iam") {
		t.Fatal("两个库里的同名 Schema 撞了补全缓存的 key")
	}
	if completionCatalogKey(pg, "lingshu", "iam") == completionCatalogKey(pg, "lingshu", "public") {
		t.Fatal("同库两个 Schema 撞了补全缓存的 key")
	}
	if completionCatalogKey(pg, "lingshu", "iam") != completionCatalogKey(pg, " LingShu ", "IAM") {
		t.Fatal("key 没有走 normalizeIdentifier：换个大小写就各存一份目录")
	}

	ms := &config.ConnectionProfile{Name: "ms", Type: config.ProfileMSSQL}
	// MSSQL 的目录缓存一直按库分格（列里带 schema 前缀），这一档不能因为
	// PG 加了一格就跟着变——那是凭空多开的缓存条目。
	if completionCatalogKey(ms, "Sales", "") != completionCatalogKey(ms, "Sales", "dbo") {
		t.Fatal("MSSQL 的 key 多收了 Schema 一格")
	}
	if completionCatalogKey(pg, "lingshu", "iam") == completionCatalogKey(ms, "lingshu", "iam") {
		t.Fatal("两条资产的 key 撞了")
	}
	if got := completionCatalogKey(nil, "db", "sch"); got != "db\x00sch" {
		t.Fatalf("无资产 key = %q", got)
	}
	if got := completionCatalogKey(nil, "db", ""); got != "db" {
		t.Fatalf("无资产单格 key = %q", got)
	}
}

// TestSyncDatabaseOptionsPGDefaultsToTheAssetDatabase 钉住 PG 新页签的默认库。
// 补上 database 层之前，下拉框第一格是个 Schema、送进 search_path，选错顶多查不到；
// 现在这一格进了连接串，拿「树里第一个展开出来的库」当默认值等于让页签悄悄换库。
func TestSyncDatabaseOptionsPGDefaultsToTheAssetDatabase(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeSchemaLogForTest(t)
	v := newTestView()
	prof := config.ConnectionProfile{
		ID: "p9", Name: "本机PG", Type: config.ProfilePostgres,
		Host: "127.0.0.1", Port: 5432, User: "postgres", Database: "postgres",
	}
	config.SetProfiles([]config.ConnectionProfile{prof})
	t.Cleanup(func() { config.SetProfiles(nil) })
	v.instanceReal = []string{prof.Name}
	v.Instance.Options = []string{profileDisplayLabel(prof)}
	v.Instance.Selected = 0
	page := v.currentPage()
	page.Connection = prof.Name

	conn := &SchemaNode{ID: "connection:" + prof.Name, Name: prof.Name, NodeType: "connection", Connection: prof.Name}
	for _, name := range []string{"ai_db", "lingshu", "postgres"} {
		conn.Children = append(conn.Children, &SchemaNode{
			Name: name, Kind: SchemaFolder, NodeType: "database", Database: name, Payload: name, Connection: prof.Name,
		})
	}
	root := NewSchemaTree()
	root.Children = append(root.Children, conn)
	v.schemaRoot = root

	v.syncDatabaseOptions()

	if got := []string{"ai_db", "lingshu", "postgres"}; strings.Join(v.Schema.Options, ",") != strings.Join(got, ",") {
		t.Fatalf("下拉框 = %v, want %v（PG 这一列现在是库，不是 Schema）", v.Schema.Options, got)
	}
	if page.Database != "postgres" {
		t.Fatalf("新页签默认落在 %q, want 资产里的 postgres", page.Database)
	}
	if page.Schema != "" {
		t.Fatalf("下拉框不该往页签里写 Schema：%q", page.Schema)
	}

	// 用户已经挑过库时不许被默认值冲掉——这一档同时挡掉「每帧重算把选择打回原样」。
	page.Database = "lingshu"
	v.syncDatabaseOptions()
	if page.Database != "lingshu" {
		t.Fatalf("已选中的库被改回 %q", page.Database)
	}

	// 负对照：MSSQL 的 opts[0] 兜底是既有行为，不能被 PG 这一支顺手动掉。
	mssql := config.ConnectionProfile{
		ID: "p8", Name: "ERP", Type: config.ProfileMSSQL, Host: "127.0.0.1", Port: 1433,
		User: "sa", Database: "ERP",
	}
	config.SetProfiles([]config.ConnectionProfile{mssql})
	v.instanceReal = []string{mssql.Name}
	v.Instance.Options = []string{profileDisplayLabel(mssql)}
	v.Instance.Selected = 0
	msPage := v.currentPage()
	msPage.Connection = mssql.Name
	msPage.Database = ""
	msRoot := NewSchemaTree()
	msRoot.Children = append(msRoot.Children, &SchemaNode{
		Name: mssql.Name, NodeType: "connection", Connection: mssql.Name,
		Children: []*SchemaNode{{Name: "Sales", Kind: SchemaFolder, NodeType: "database", Payload: "Sales"}},
	})
	v.schemaRoot = msRoot
	v.syncDatabaseOptions()
	if msPage.Database != "Sales" {
		t.Fatalf("MSSQL 的新页签目标 = %q, want Sales（opts[0] 那一档行为不变）", msPage.Database)
	}
}

// TestPostgresClickChainBindsDatabaseWithoutTouchingSchema 走完「点开自己挑库」的
// 点击链：单击库节点 → 若干帧工具栏同步 → 点「新建」。每一格错了都不报错：
// 库名一旦漏进 Schema 格，PG 会把它当作一个 search_path 项收下（认不出的项既不
// 报错也不提示），症状是新页签里所有非限定名统统查不到（§6.14.1 ③）。
// 这条链上还有另一格：单击不许劫持既有页签，只能记下待建作用域。
func TestPostgresClickChainBindsDatabaseWithoutTouchingSchema(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeSchemaLogForTest(t)
	v := newTestView()
	prof := config.ConnectionProfile{
		ID: "p7", Name: "本机PG", Type: config.ProfilePostgres,
		Host: "127.0.0.1", Port: 5432, User: "postgres", Database: "postgres",
	}
	config.SetProfiles([]config.ConnectionProfile{prof})
	t.Cleanup(func() { config.SetProfiles(nil) })
	v.instanceReal = []string{prof.Name}
	v.Instance.Options = []string{profileDisplayLabel(prof)}
	v.Instance.Selected = 0

	conn := &SchemaNode{ID: "connection:" + prof.Name, Name: prof.Name,
		NodeType: "connection", Connection: prof.Name}
	lingshu := &SchemaNode{Name: "lingshu", Kind: SchemaFolder, NodeType: "database",
		Database: "lingshu", Payload: "lingshu", Connection: prof.Name}
	iam := &SchemaNode{Name: "iam", Kind: SchemaFolder, NodeType: "schema",
		Database: "lingshu", Payload: "iam", Schema: "iam", Connection: prof.Name}
	lingshu.Children = append(lingshu.Children, iam)
	conn.Children = append(conn.Children, lingshu)
	root := NewSchemaTree()
	root.Children = append(root.Children, conn)
	v.schemaRoot = root

	seeded := v.currentPage()
	seeded.Connection = prof.Name
	v.syncDatabaseOptions()
	if seeded.Database != "postgres" {
		t.Fatalf("既有页签的默认目标 = %q, want 资产里的 postgres", seeded.Database)
	}

	v.selectDatabaseNode(lingshu, "/本机PG/lingshu")
	// 真实应用里「选中」到「点新建」之间至少跨过两帧同步。
	v.syncDatabaseOptions()
	v.syncDatabaseOptions()
	if seeded.Database != "postgres" {
		t.Fatalf("单击库节点劫持了当前页签: %q", seeded.Database)
	}
	if v.activeScope.Database != "lingshu" {
		t.Fatalf("待建作用域 = %+v, want lingshu", v.activeScope)
	}

	v.addPage()
	newTab := v.pages[0]
	if newTab.Connection != prof.Name || newTab.Database != "lingshu" {
		t.Fatalf("新页签绑定 = %q/%q, want 本机PG/lingshu", newTab.Connection, newTab.Database)
	}
	if newTab.Schema != "" {
		t.Fatalf("库名漏进了 Schema 格: %q", newTab.Schema)
	}
	if v.activeScope.Database != "" || v.selectedTreePath != "" {
		t.Fatalf("作用域没被一次性消费: %+v path=%q", v.activeScope, v.selectedTreePath)
	}

	// 点 Schema 节点：这一档两格都该有值，且库跟着节点走而不是跟着工具栏走。
	v.selectDatabaseNode(iam, "/本机PG/lingshu/iam")
	v.addPage()
	scoped := v.pages[0]
	if scoped.Database != "lingshu" || scoped.Schema != "iam" {
		t.Fatalf("Schema 节点建页 = %q/%q, want lingshu/iam", scoped.Database, scoped.Schema)
	}

	// 负对照：挑过 Schema 之后**不再点任何东西**直接建页，新页签不许把上一个
	// 作用域再吃一遍。删掉 addPage 末尾那次「作用域一次性消费」时，这里会连着
	// 拿到 iam——连续新建会静默复制出好几个绑在同一 Schema 上的页签。
	// 库沿用工具栏上看得见的那个值（和其余方言一致，见 newPage 里的
	// v.Schema.Current()），但 Schema 那一格必须是空：工具栏列的是库，
	// 任何情况下都不该往 search_path 里递东西。
	v.addPage()
	plain := v.pages[0]
	if plain.Schema != "" {
		t.Fatalf("连续新建重复消费了作用域: %q", plain.Schema)
	}
	if plain.Database != "lingshu" {
		t.Fatalf("空选择新建 = %q, want 工具栏当前值 lingshu", plain.Database)
	}

	// 负对照：挑过 Schema 之后再挑回库节点，Schema 那一格必须归零。删掉
	// selectDatabaseNode 里的 else 分支时，上一个 Schema 会跟着建到新页签——
	// 新页看起来只是「选了个库」，实际所有非限定名都解析到 iam 下面。
	// 连着选两个节点、中间不建页才测得到这一档：addPage 末尾那次消费会先把
	// activeScope 清零，隔着一次新建这条退路就是恒绿的。
	v.selectDatabaseNode(iam, "/本机PG/lingshu/iam")
	v.selectDatabaseNode(lingshu, "/本机PG/lingshu")
	v.addPage()
	back := v.pages[0]
	if back.Schema != "" {
		t.Fatalf("上一个页签的 Schema 残留: %q", back.Schema)
	}
	if back.Database != "lingshu" {
		t.Fatalf("新页签的库 = %q, want lingshu", back.Database)
	}
}

// TestPostgresActionTargetDialsTheNodeDatabase 钉住右键动作的跨库那一格：
// 在 lingshu 库的视图上点「查看源码」，连接串必须落在 lingshu。
// 落在资产的 postgres 库不会报错，pg_get_viewdef 的 regclass 只会去解析
// 另一个库里的同名对象——读到别的库的定义比直接失败更坏。
func TestPostgresActionTargetDialsTheNodeDatabase(t *testing.T) {
	config.SetProfiles([]config.ConnectionProfile{
		{Name: "pg", Type: config.ProfilePostgres, Host: "h", Port: 5432, Database: "postgres"},
	})
	t.Cleanup(func() { config.SetProfiles(nil) })
	v := NewView()

	view := &SchemaNode{Name: "active_orders", Kind: SchemaView, Connection: "pg",
		NodeType: "view", Database: "lingshu", Schema: "ops", Payload: "ops"}
	profile, scope, _, _, err := v.schemaActionTarget(view)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Database != "lingshu" {
		t.Fatalf("连接落在库 %q, want lingshu", profile.Database)
	}
	// 同一句里作用域那一格仍然只能是 Schema：两处各错一半，界面上看不出区别。
	if scope != "ops" {
		t.Fatalf("作用域 = %q, want ops", scope)
	}

	// 负对照：库节点的 Payload 就是库名，而它 Schema 那一格是空的。右键它时
	// 作用域必须是空——「node.Schema 非空才用」这种写法会原样把库名送进
	// search_path，而 PG 对认不出的 search_path 项既不报错也不提示。
	dbNode := &SchemaNode{Name: "lingshu", Kind: SchemaFolder, Connection: "pg",
		NodeType: "database", Database: "lingshu", Payload: "lingshu"}
	profile, scope, _, _, err = v.schemaActionTarget(dbNode)
	if err != nil {
		t.Fatal(err)
	}
	if scope != "" {
		t.Fatalf("库节点的作用域 = %q, want 空（库名不能进 search_path）", scope)
	}
	if profile.Database != "lingshu" {
		t.Fatalf("库节点的连接落在 %q, want lingshu", profile.Database)
	}

	// 补上 database 层之前建的节点只有 Payload：那一格对 PG 一直是 Schema 名，
	// 这条护的是老树展开后仍能定位到 Schema。
	legacy := &SchemaNode{Name: "orders", Kind: SchemaTable, Connection: "pg", Payload: "sales"}
	profile, scope, _, _, err = v.schemaActionTarget(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if scope != "sales" {
		t.Fatalf("老节点的作用域 = %q, want sales", scope)
	}
	if profile.Database != "postgres" {
		t.Fatalf("节点没带库时连接被改到了 %q", profile.Database)
	}
}
