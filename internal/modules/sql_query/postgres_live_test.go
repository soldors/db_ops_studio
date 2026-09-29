package sql_query

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

// PostgreSQL 侧的实机闸门。默认全部跳过（见 exec_procedure_live_test.go 里那段
// DBOPS_LIVE 的说明），跑法：
//
//	DBOPS_LIVE=postgresql go test ./internal/modules/sql_query -run TestLive -count=1 -v
//
// 这里不碰存储过程：过程弹窗那一档（CALL 与 OUT 回读）在 #9 之后有自己的探针
// （`exec_procedure_live_test.go` 的 `TestLivePostgresProcedureRoundTrip`，见 §6.12.3 的 V2）。
// 本闸门验的是对象树那几条方言 SQL 在真服务器上跑不跑得通、search_path 切不切得动、以及
// application_name 有没有真的送进去。
//
// 跑之前需要一条 PG 连接：设置中心里建一个 PostgreSQL 资产（或用 DBOPS_LIVE_PROFILE
// 指定名字），探针只读，不建不删任何对象。

func TestLivePostgresSessionAndSchemaTree(t *testing.T) {
	profile := liveProfile(t, config.ProfilePostgres)
	driver, dsn, err := NewView().buildDSN(profile)
	if err != nil {
		t.Fatalf("buildDSN: %v", err)
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("连接 %s（%s:%d）失败: %v", profile.Name, profile.Host, profile.Port, err)
	}

	// 1) 客户端标识。这是 PG 侧把本工具自己的查询从被监控流量里认出来的唯一线索，
	//    它不是驱动设置项，而是作为服务端运行时参数送过去的，落地与否只能实机确认。
	var appName string
	if err := db.QueryRowContext(ctx, "SELECT current_setting('application_name')").Scan(&appName); err != nil {
		t.Fatalf("读取 application_name 失败: %v", err)
	}
	if appName != config.InternalPostgresAppName {
		t.Fatalf("application_name = %q, want %q（DSN = %s）", appName, config.InternalPostgresAppName, dsn)
	}

	// 2) 版本闸门：pg_proc.prokind 是 PG 11 才有的列。低版本要在这里说清楚，
	//    而不是让用户看到一句看不懂的 42703。
	var serverVersion string
	if err := db.QueryRowContext(ctx, "SHOW server_version").Scan(&serverVersion); err != nil {
		t.Fatalf("读取 server_version 失败: %v", err)
	}

	// 2b) 连接串里那档 sslmode 到底落到服务端没有。缺省档从 lib/pq 的 require 改成
	//     disable 之后，「DSN 写了 disable」和「这条会话真的没走 TLS」是两件事，
	//     只断言前者会恒绿；pg_stat_ssl 是服务端对当前后端的答复，只有真连上才读得到。
	sslMode := profile.PostgresSSLMode()
	var serverSSL bool
	if err := db.QueryRowContext(ctx, "SELECT ssl FROM pg_stat_ssl WHERE pid = pg_backend_pid()").Scan(&serverSSL); err != nil {
		t.Fatalf("读取 pg_stat_ssl 失败（sslmode=%s）: %v", sslMode, err)
	}
	if serverSSL != postgresSSLModeUsesTLS(sslMode) {
		t.Fatalf("sslmode=%s 但服务端报 ssl=%v，期望 ssl=%v", sslMode, serverSSL, postgresSSLModeUsesTLS(sslMode))
	}
	t.Logf("服务器版本 = %s, sslmode = %s, 服务端 pg_stat_ssl.ssl = %v", serverVersion, sslMode, serverSSL)
	if major := postgresMajorVersion(serverVersion); major > 0 && major < 11 {
		t.Skipf("PostgreSQL %s 没有 pg_proc.prokind，函数/存储过程一档验不了；只跑表与视图", serverVersion)
	}

	// 2c) 反向对照：三档 TLS 各自再连一次。上一段只证明了「这一档能用」，证不了下拉框
	//     选的东西真的进了连接串——只读配置不读线上的断言是恒绿的。
	//     服务端本身没开 TLS 时（本机就是这种），require/verify-ca/verify-full 三档都
	//     必须以驱动那句「SSL is not enabled on the server」失败，那正是用户报的原文；
	//     而 disable 这一档必须连通，两边一起才构成 A/B。
	//     这一侧不用像 MSSQL 那样先把「客户端自己把串写错了」那一类摘出去：档位过
	//     config.PostgresSSLMode 的兜底，落不到 lib/pq 的 unsupported sslmode（实测把
	//     档位词改坏也只会以 disable 连通，那句「竟然连上了」就是它留下的痕迹）。
	var serverTls string
	if err := db.QueryRowContext(ctx, "SHOW ssl").Scan(&serverTls); err != nil {
		t.Fatalf("读取服务端 ssl 开关失败: %v", err)
	}
	tlsOn := strings.EqualFold(serverTls, "on")
	for _, mode := range []string{
		config.PostgresSSLModeRequire,
		config.PostgresSSLModeVerifyCA,
		config.PostgresSSLModeVerifyFull,
	} {
		if mode == sslMode {
			// 主连接已经验过这一档，不必再连一次。
			continue
		}
		probe := *profile
		probe.Options = map[string]string{"sslmode": mode}
		err := pingPostgres(ctx, probe)
		switch {
		case err != nil && tlsOn:
			t.Fatalf("服务端已开 TLS，sslmode=%s 却连不上: %v", mode, err)
		case err != nil:
			if !strings.Contains(strings.ToLower(err.Error()), "ssl") {
				t.Fatalf("服务端未开 TLS，sslmode=%s 应以 SSL 错误失败，实得: %v", mode, err)
			}
			t.Logf("负对照成立：服务端 ssl=%s，sslmode=%s 被驱动拒绝（%v）", serverTls, mode, err)
		case tlsOn:
			// 本机走不到这一支。三档里 verify-ca/verify-full 在没有可信 CA 的自签证书上
			// 本该失败，这里连上了只说明「驱动接受了 TLS」，证书链那一段仍未验。
			t.Logf("sslmode=%s 在 TLS 服务端连通；证书链校验未经真库验证", mode)
		default:
			t.Fatalf("服务端 ssl=%s，sslmode=%s 竟然连上了：连接串里的档位没生效", serverTls, mode)
		}
	}
	if sslMode != config.PostgresSSLModeDisable {
		probe := *profile
		probe.Options = map[string]string{"sslmode": config.PostgresSSLModeDisable}
		if err := pingPostgres(ctx, probe); err != nil {
			t.Fatalf("改成 %s 之后连不上（未开 TLS 的实例上只有这一档通）: %v", config.PostgresSSLModeDisable, err)
		}
		t.Logf("负对照成立：同一实例上 %s 与 %s 两档各自分明", sslMode, config.PostgresSSLModeDisable)
	}

	// 3) 树形状：连接 → 数据库 → Schema（§6.14.1 ①）。走真实展开入口
	//    loadNodeChildrenData，而不是直接调方言 loader——新增的这一层里
	//    「连接节点该出库、库节点该出 schema」的接线只有从入口进才验得到。
	v := NewView()
	defer v.closeSchemaDBs()
	databases, _, _, loadErr := v.loadNodeChildrenData(ctx,
		&SchemaNode{Name: profile.Name, Kind: SchemaFolder, NodeType: "connection"}, profile, schemaPage{})
	if loadErr != nil {
		t.Fatal("展开连接节点失败：库列表这一层没跑通（错误在 metadata.query_error 日志里）")
	}
	ownNode := livePostgresDBNode(databases, profile.Database)
	if ownNode == nil {
		t.Fatalf("列出的 %d 个库里找不到资产自己指向的 %q", len(databases), profile.Database)
	}
	schemaNodes, _, _, loadErr := v.loadNodeChildrenData(ctx, ownNode, profile, schemaPage{})
	if loadErr != nil {
		t.Fatalf("展开数据库 %q 失败", ownNode.Name)
	}
	var schemas []string
	for _, child := range schemaNodes {
		if child == nil || isPostgresSystemSchema(child.Name) {
			t.Fatalf("系统 schema %q 漏进了对象树", child.Name)
		}
		if child.NodeType != "schema" || child.Database != ownNode.Name {
			t.Fatalf("schema 节点形状 = (%q, database %q), want schema/%q", child.NodeType, child.Database, ownNode.Name)
		}
		schemas = append(schemas, child.Name)
	}
	if len(schemas) == 0 {
		t.Fatal("这条连接上一个用户 schema 都没列出来：库是空的，还是查询条件写错了")
	}

	// 3) 分类展开：表/视图/函数/存储过程四条查询。空列表算通过（新库本来就没有），
	//    报错才算失败——报错说明方言 SQL 本身在真服务器上跑不通。
	//
	//    四档各探到一个对象就停，而不是只看列出来的第一个 schema：上一版只查第一个
	//    schema，本机那次它恰好只有表、没有视图/函数/过程，于是下面第 5 段的源码查询
	//    一个都没执行还整条绿。空样本要让闸门自己承认没跑到。
	loads := map[string]func(context.Context, *sql.DB, *SchemaNode) ([]*SchemaNode, error){
		"tables":     loadPostgresTables,
		"views":      loadPostgresViews,
		"functions":  loadPostgresFunctions,
		"procedures": loadPostgresProcedures,
	}
	objectOf := map[string]*SchemaNode{}
	schemaOf := map[string]string{}
	scope := ""
	for _, schemaNode := range schemaNodes {
		schema := schemaNode.Name
		// 分类节点由树里的 schema 节点派生，两格归属跟着走：这一层填错不会报错，
		// 只会把另一个库/Schema 的同名对象列成本库的（§6.14.1 ③）。
		for _, child := range categoryNodes(schemaNode, config.ProfilePostgres) {
			loader, ok := loads[child.NodeType]
			if !ok {
				t.Fatalf("分类节点 %q 不在预期列表里", child.NodeType)
			}
			if objectOf[child.NodeType] != nil {
				continue
			}
			objects, err := loader(ctx, db, child)
			if err != nil {
				t.Fatalf("展开 %s.%s 失败: %v", schema, child.NodeType, err)
			}
			if len(objects) == 0 {
				continue
			}
			objectOf[child.NodeType] = objects[0]
			schemaOf[child.NodeType] = schema
			t.Logf("%s.%s = %d 个对象，探针取 %s", schema, child.NodeType, len(objects), objects[0].Name)
			if child.NodeType == "tables" && scope == "" {
				scope = schema
			}
		}
		if len(objectOf) == len(loads) {
			break
		}
	}
	if scope == "" {
		// 一个表都没有：search_path 探针退回第一个用户 schema，切作用域不依赖表存在。
		scope = schemas[0]
	}
	t.Logf("列出 %d 个用户 schema，search_path 探针落在 %s", len(schemas), scope)

	// 4) search_path：会话作用域切得动，而且切完之后非限定名真的解析到它。
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("取连接: %v", err)
	}
	defer conn.Close()
	stmt := sessionContextSQL(profile, scope)
	if stmt == "" {
		t.Fatal("PG 的作用域语句是空串，等于永远不切")
	}
	if _, err := conn.ExecContext(ctx, stmt); err != nil {
		t.Fatalf("执行 %q 失败: %v", stmt, err)
	}
	var current string
	if err := conn.QueryRowContext(ctx, "SELECT current_schema()").Scan(&current); err != nil {
		t.Fatalf("读取 current_schema() 失败: %v", err)
	}
	if current != scope {
		t.Fatalf("current_schema() = %q, want %q", current, scope)
	}

	// 5) 源码查询：走右键真正的动作层，而不是直接调 SQL 生成器。
	//    上一版这里调 postgresSourceSQL，于是生成器和界面之间那段接线没人验过——
	//    loadSchemaSource 缺 PG 分支时，这条闸门照样绿。
	//    现在整条链一起验：schemaActionTarget 决定往哪个库拨号、作用域送什么，
	//    这两处错一处都会读到别的库/别的 Schema 的定义。
	for _, nodeType := range []string{"views", "functions", "procedures"} {
		node := objectOf[nodeType]
		if node == nil {
			t.Logf("这个库一个 %s 都没有，源码一档本轮没跑到（样本为空，不算通过）", nodeType)
			continue
		}
		node.Connection = profile.Name // 树层会写这一格，动作层靠它找资产
		actProfile, actScope, actDriver, actDSN, err := NewView().schemaActionTarget(node)
		if err != nil {
			t.Fatalf("%s 右键目标解析失败 (%s): %v", nodeType, node.Name, err)
		}
		if want := schemaOf[nodeType]; actScope != want {
			t.Fatalf("%s 的作用域 = %q, want %q（这一格喂 search_path，只能是 Schema）", nodeType, actScope, want)
		}
		if actProfile.Database != ownNode.Name {
			t.Fatalf("%s 的连接落在库 %q, want %q", nodeType, actProfile.Database, ownNode.Name)
		}
		text, err := NewView().loadSchemaSource(ctx, node, actProfile, actScope, actDriver, actDSN)
		if err != nil {
			t.Fatalf("%s 源码读取失败 (%s): %v", nodeType, node.Name, err)
		}
		if strings.TrimSpace(text) == "" {
			t.Fatalf("%s %s 的源码是空串", nodeType, node.Name)
		}
		t.Logf("%s %s 源码 %d 字符", nodeType, node.Name, len(text))
	}
}

// livePostgresDBNode 从库列表里挑出指向 name 的那个数据库节点。
func livePostgresDBNode(nodes []*SchemaNode, name string) *SchemaNode {
	for _, node := range nodes {
		if node != nil && node.Name == strings.TrimSpace(name) {
			return node
		}
	}
	return nil
}

// currentLiveDatabase 问服务端「这条连接落在哪个库」。PG 的目录视图每库一份，
// 跨库浏览的缺陷全都长成同一个样子：不报错、读到另一个库的同名对象。
// 只有服务端自己报的库名能把这类缺陷判红，Go 侧断言连接串写法挡不住。
func currentLiveDatabase(ctx context.Context, t *testing.T, driver, dsn string) string {
	t.Helper()
	db, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var name string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&name); err != nil {
		t.Fatalf("读取 current_database() 失败: %v", err)
	}
	return name
}

// TestLivePostgresCrossDatabaseTree 是 §6.14「一条连接、点开自己挑库」的实机闸门。
// 离线假驱动看不出「连错库」——拨错库不报错，只会把另一个库的同名对象当成本库的，
// 所以这一档必须在真服务器上跑。
func TestLivePostgresCrossDatabaseTree(t *testing.T) {
	profile := liveProfile(t, config.ProfilePostgres)
	ownDB := strings.TrimSpace(profile.Database)
	if ownDB == "" {
		t.Fatal("资产没填数据库：跨库这一档要拿它做对照")
	}
	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	defer cancel()

	v := NewView()
	defer v.closeSchemaDBs()
	root := &SchemaNode{Name: profile.Name, Kind: SchemaFolder, NodeType: "connection", Connection: profile.Name}

	// 1) 连接节点出的是库，不再是 Schema。
	databases, _, _, loadErr := v.loadNodeChildrenData(ctx, root, profile, schemaPage{})
	if loadErr != nil {
		t.Fatal("展开连接节点失败（详见 metadata.query_error）")
	}
	if len(databases) < 2 {
		t.Fatalf("这台实例只列出 %d 个可连的库，跨库这一档没有样本——换一条有多库的实例再跑，不算通过", len(databases))
	}
	for _, node := range databases {
		if node.NodeType != "database" || node.Database != node.Name {
			t.Fatalf("库节点形状 = (%q, database %q, name %q)", node.NodeType, node.Database, node.Name)
		}
		// template0/template1 由 datistemplate 排掉：连进模板库改不了任何东西，
		// 摆进业务树就是误导。
		if node.Name == "template0" || node.Name == "template1" {
			t.Fatalf("模板库 %q 漏进了对象树", node.Name)
		}
	}
	own := livePostgresDBNode(databases, ownDB)
	if own == nil {
		t.Fatalf("列出的 %d 个库里没有资产自己指向的 %q", len(databases), ownDB)
	}
	if own.NodeType != "database" {
		t.Fatalf("连接节点下 %q 的类型 = %q, want database", own.Name, own.NodeType)
	}

	// 2) 负对照：资产自己那个库必须复用热池，不能每次展开重拨一次登录。
	//    这一条挡的是「换库＝换连接」实现过头，把 12 个库都挂上连接池——
	//    每个 PG 后端是一整块内存，正对着 <500MB 那条红线（取证见 3.16~3.18）。
	pooled, release, err := v.metadataDBFor(context.Background(), profile, ownDB)
	if err != nil {
		t.Fatalf("本库取连接失败: %v", err)
	}
	release()
	if want, werr := v.schemaDBFor(profile); werr != nil || pooled != want {
		t.Fatalf("本库的连接没走热池（got %v want %v, err %v）", pooled, want, werr)
	}
	if _, release, err := v.metadataDBFor(context.Background(), profile, ""); err != nil {
		t.Fatalf("库名为空时应退回热池: %v", err)
	} else {
		release()
	}

	// 3) 正对照：换一个库名，拨出去的连接必须真的落在那个库上。
	foreign := ""
	for _, node := range databases {
		if node.Name != ownDB {
			foreign = node.Name
			break
		}
	}
	scoped, release, err := v.metadataDBFor(context.Background(), profile, foreign)
	if err != nil {
		t.Fatalf("按 %q 拨号失败: %v", foreign, err)
	}
	defer release()
	if scoped == pooled {
		t.Fatalf("跨库拿到的还是本库那条连接：metadataDBFor 没换库")
	}
	var landed string
	if err := scoped.QueryRowContext(ctx, "SELECT current_database()").Scan(&landed); err != nil {
		t.Fatalf("读取 current_database() 失败: %v", err)
	}
	if landed != foreign {
		t.Fatalf("按节点所属库 %q 拨号，服务端却落在 %q", foreign, landed)
	}
	t.Logf("跨库拨号成立：%q → 服务端 current_database() = %q", ownDB, landed)

	// 4) 在别的库里继续往下走：库 → Schema → 分类 → 表，全部走真实展开入口。
	schemas, _, _, loadErr := v.loadNodeChildrenData(ctx, livePostgresDBNode(databases, foreign), profile, schemaPage{})
	if loadErr != nil {
		t.Fatalf("展开另一个库 %q 失败", foreign)
	}
	var probe *SchemaNode
	for _, node := range schemas {
		if isPostgresSystemSchema(node.Name) {
			t.Fatalf("系统 schema %q 漏进了 %q 的对象树", node.Name, foreign)
		}
		// 每一层都要把归属带下去：少了 Database 这一格，展开时就会退回资产自己的库。
		if node.Database != foreign {
			t.Fatalf("%q 的 schema 节点 %q 把归属写丢了（database %q）", foreign, node.Name, node.Database)
		}
		if probe == nil {
			probe = node
		}
	}
	if probe == nil {
		t.Fatalf("库 %q 一个用户 schema 都没有：样本为空，不算通过", foreign)
	}
	categories, _, _, loadErr := v.loadNodeChildrenData(ctx, probe, profile, schemaPage{})
	if loadErr != nil {
		t.Fatalf("展开 schema %s.%q 失败", foreign, probe.Name)
	}
	if len(categories) != 4 {
		t.Fatalf("%q.%q 的分类数 = %d, want 4", foreign, probe.Name, len(categories))
	}
	tablesNode := livePostgresCategory(categories, "tables")
	if tablesNode.Schema != probe.Name || tablesNode.Database != foreign {
		t.Fatalf("分类节点两格归属 = (schema %q, database %q), want (%q, %q)",
			tablesNode.Schema, tablesNode.Database, probe.Name, foreign)
	}
	tables, _, _, loadErr := v.loadNodeChildrenData(ctx, tablesNode, profile, schemaPage{})
	if loadErr != nil {
		t.Fatalf("展开 %q.%q 的表失败", foreign, probe.Name)
	}
	for _, node := range tables {
		if node.Database != foreign || node.Schema != probe.Name {
			t.Fatalf("表节点 %q 归属 = (database %q, schema %q), want (%q, %q)",
				node.Name, node.Database, node.Schema, foreign, probe.Name)
		}
	}
	t.Logf("跨库展开：%q.%q 列出 %d 张表", foreign, probe.Name, len(tables))

	// 5) 跨库读源码：定义必须从对象所属的那个库里读出来。
	//    本机这台 12 个库一个视图都没有（pg_views 全空），只挑视图就会停在「样本为空」，
	//    所以函数/视图/过程三档一起找——它们的读法一样：连不到那个库就读不到。
	//    找样本也走真实展开入口，不另抄一份目录过滤条件：§6.12 那次「同一件事两份
	//    实现、只验过其中一份」的根因就在这里。
	sourceDB, sourceNode := livePostgresSourceSample(ctx, t, v, profile, databases, ownDB)
	if sourceNode != nil {
		sourceNode.Connection = profile.Name
		actProfile, actScope, actDriver, actDSN, err := v.schemaActionTarget(sourceNode)
		if err != nil {
			t.Fatalf("跨库右键目标解析失败: %v", err)
		}
		if actProfile.Database != sourceDB.Name {
			t.Fatalf("右键 %s.%q 把连接落在了库 %q, want %q",
				sourceDB.Name, sourceNode.Name, actProfile.Database, sourceDB.Name)
		}
		if actScope != sourceNode.Schema {
			t.Fatalf("跨库作用域 = %q, want %q（这一格只能是 Schema）", actScope, sourceNode.Schema)
		}
		if got := currentLiveDatabase(ctx, t, actDriver, actDSN); got != sourceDB.Name {
			t.Fatalf("右键动作的连接串实际落在 %q, want %q", got, sourceDB.Name)
		}
		text, err := NewView().loadSchemaSource(ctx, sourceNode, actProfile, actScope, actDriver, actDSN)
		if err != nil {
			// 对象不存在的报错正是这里要抓的：定义在别的库，查询却发去了错的库。
			t.Fatalf("跨库读 %q.%q 的源码失败: %v", sourceDB.Name, sourceNode.Name, err)
		}
		if strings.TrimSpace(text) == "" {
			t.Fatalf("%q.%q 的源码是空串", sourceDB.Name, sourceNode.Name)
		}
		t.Logf("跨库读源码成立：%q 的 %s %q 读到 %d 字符", sourceDB.Name, sourceNode.NodeType, sourceNode.Name, len(text))

		// 6) A/B 的对照组：同一个节点、同一个作用域，只把连接换回资产自己的库。
		//    读到同一份定义 ⇒ 库那一格根本没进查询，上面所有断言都是恒绿的。
		wrong := *profile
		wrongDriver, wrongDSN, err := NewView().buildDSN(&wrong)
		if err != nil {
			t.Fatalf("对照连接串构造失败: %v", err)
		}
		wrongText, err := NewView().loadSchemaSource(ctx, sourceNode, &wrong, actScope, wrongDriver, wrongDSN)
		switch {
		case err != nil:
			t.Logf("负对照成立：连到本库 %q 读不到 %s（%v）", ownDB, sourceNode.Name, err)
		case wrongText != text:
			t.Logf("负对照成立：连到本库 %q 读到的是另一份定义（%d 字符 vs %d 字符）", ownDB, len(wrongText), len(text))
		default:
			t.Fatalf("连到 %q 读出的是同一份定义：源码查询根本没按库走，上面的断言恒绿", ownDB)
		}
	} else {
		// 本机这台实例 12 个库里一个视图都没有，函数/过程也全空——样本为空要自己承认，
		// 不能让它长成通过。
		t.Logf("这台实例各库里都没有可读源码的对象，跨库读源码本轮没跑到（样本为空，不算通过）")
	}

	// 7) 端到端：把 resolveExecTarget 产出的那一双（连接串 + 会话作用域）真的开一条
	//    连接跑一遍，然后按用户的方式查——非限定名必须落到那个库、那个 Schema 里。
	//    这一档对着的是「点开别的库、点一张表，然后查」这条唯一的用户承诺：
	//    库那一格错进 search_path 时 PG 不报错，非限定名只会全部查不到。
	target := resolveExecTarget(profile, &QueryPage{
		Connection: profile.Name, Database: foreign, Schema: probe.Name,
	})
	runDriver, runDSN, err := v.buildDSN(&target.Profile)
	if err != nil {
		t.Fatalf("页签连接串构造失败: %v", err)
	}
	runDB, err := sql.Open(runDriver, runDSN)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer runDB.Close()
	runDB.SetMaxOpenConns(1)
	runConn, err := runDB.Conn(ctx)
	if err != nil {
		t.Fatalf("取连接: %v", err)
	}
	defer runConn.Close()
	if stmt := sessionContextSQL(&target.Profile, target.Scope); stmt != "" {
		if _, err := runConn.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("执行作用域语句 %q 失败: %v", stmt, err)
		}
	}
	var ranDB, ranSchema string
	if err := runConn.QueryRowContext(ctx, "SELECT current_database(), current_schema()").Scan(&ranDB, &ranSchema); err != nil {
		t.Fatalf("读取 current_database()/current_schema() 失败: %v", err)
	}
	if ranDB != foreign {
		t.Fatalf("页签落在库 %q, want %q", ranDB, foreign)
	}
	if ranSchema != probe.Name {
		t.Fatalf("页签的 current_schema() = %q, want %q", ranSchema, probe.Name)
	}
	if len(tables) == 0 {
		t.Logf("%q.%q 里一张表都没有，非限定名这一档本轮没跑到（样本为空，不算通过）", foreign, probe.Name)
		return
	}
	probeSQL := "SELECT COUNT(*) FROM " + quotePostgresIdentifier(tables[0].Name)
	var rows int64
	if err := runConn.QueryRowContext(ctx, probeSQL).Scan(&rows); err != nil {
		t.Fatalf("非限定名 %s 没解析到 %q.%q.%s: %v",
			tables[0].Name, foreign, probe.Name, tables[0].Name, err)
	}
	t.Logf("端到端成立：页签落在库 %q、Schema %q，%s 查得到 %d 行", ranDB, ranSchema, probeSQL, rows)
}

// livePostgresSourceSample 在各外库里找一个「只有连到它自己那个库才读得到」的对象，
// 返回它所属的库节点和对象节点。找不到时返回 nil，由调用方按样本为空处理。
func livePostgresSourceSample(
	ctx context.Context,
	t *testing.T,
	v *View,
	profile *config.ConnectionProfile,
	databases []*SchemaNode,
	ownDB string,
) (*SchemaNode, *SchemaNode) {
	t.Helper()
	for _, candidate := range databases {
		if candidate.Name == ownDB {
			continue
		}
		schemas, _, _, loadErr := v.loadNodeChildrenData(ctx, candidate, profile, schemaPage{})
		if loadErr != nil {
			t.Fatalf("展开库 %q 的 Schema 失败", candidate.Name)
		}
		for _, schemaNode := range schemas {
			categories, _, _, loadErr := v.loadNodeChildrenData(ctx, schemaNode, profile, schemaPage{})
			if loadErr != nil {
				t.Fatalf("展开 %q.%q 的分类失败", candidate.Name, schemaNode.Name)
			}
			for _, kind := range []string{"functions", "views", "procedures"} {
				objects, _, _, loadErr := v.loadNodeChildrenData(ctx, livePostgresCategory(categories, kind), profile, schemaPage{})
				if loadErr != nil {
					t.Fatalf("展开 %q.%q 的 %s 失败", candidate.Name, schemaNode.Name, kind)
				}
				if len(objects) == 0 {
					continue
				}
				return candidate, objects[0]
			}
		}
	}
	return nil, nil
}

// livePostgresCategory 从分类节点里按类型取一档，不靠 categoryNodes 的排列顺序。
func livePostgresCategory(nodes []*SchemaNode, nodeType string) *SchemaNode {
	for _, node := range nodes {
		if node != nil && node.NodeType == nodeType {
			return node
		}
	}
	panic("分类节点里没有 " + nodeType + "：categoryNodes 的形状变了")
}

// postgresSSLModeUsesTLS 判断这一档是否要走 TLS。lib/pq 没有 prefer 档，认不出的值
// 在 config.PostgresSSLMode 里已经落回 disable，所以这里只剩「三档 TLS vs 明文」两态。
// 生产路径的档位表在 settings 的 pgSSLModes、读法在 config.PostgresSSLMode，这里刻意
// 不再抄一份档位判断，只把档位映射成服务端 pg_stat_ssl 应该报什么。
func postgresSSLModeUsesTLS(mode string) bool {
	return mode != config.PostgresSSLModeDisable
}

// pingPostgres 按设置中心「测试连接」同一条路径开一条一次性连接。
func pingPostgres(ctx context.Context, p config.ConnectionProfile) error {
	db, err := sql.Open("postgres", config.PostgresDSN(p))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	return db.PingContext(ctx)
}

// postgresMajorVersion 从 server_version 里取主版本号。
// "16.4"、"10.23 (Debian 10.23-0+deb11u1)"、PG 10 之前的 "9.6.24" 都要能认。
func postgresMajorVersion(serverVersion string) int {
	token := strings.TrimSpace(serverVersion)
	if i := strings.IndexAny(token, " -"); i > 0 {
		token = token[:i]
	}
	major, _, _ := strings.Cut(token, ".")
	value, err := strconv.Atoi(major)
	if err != nil {
		return 0
	}
	return value
}

func TestPostgresMajorVersionParsing(t *testing.T) {
	cases := map[string]int{
		"16.4":                           16,
		"10.23 (Debian 10.23-0+deb11u1)": 10,
		"9.6.24":                         9,
		"  14.5":                         14,
		"16":                             16,
		"devel":                          0,
	}
	for input, want := range cases {
		if got := postgresMajorVersion(input); got != want {
			t.Fatalf("postgresMajorVersion(%q) = %d, want %d", input, got, want)
		}
	}
}
