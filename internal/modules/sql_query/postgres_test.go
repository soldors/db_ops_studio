package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"db_ops_studio/internal/config"
)

var postgresMetaDriverID atomic.Uint64

// metadataDriver 记录每一条打过来的 SQL 和绑定参数，并固定回一个结果集。
// 对象树的方言 SQL 没法在单测里跑真库，把「发出去的是什么」钉住是唯一可核对的
// 证据：查询文本、占位符个数、绑定值三样错了，实机上都是「树是空的」这种难查症状。
type metadataDriver struct {
	mu    sync.Mutex
	calls []recordedCall
	sets  []scriptedResultSet
}

type recordedCall struct {
	query string
	args  []driver.Value
}

func (d *metadataDriver) Open(string) (driver.Conn, error) { return &metadataConn{driver: d}, nil }

func (d *metadataDriver) recorded() []recordedCall {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]recordedCall(nil), d.calls...)
}

func (d *metadataDriver) record(query string, args []driver.NamedValue) {
	values := make([]driver.Value, 0, len(args))
	for _, arg := range args {
		values = append(values, arg.Value)
	}
	d.mu.Lock()
	d.calls = append(d.calls, recordedCall{query: query, args: values})
	d.mu.Unlock()
}

type metadataConn struct {
	driver *metadataDriver
}

func (c *metadataConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("prepare not supported")
}

func (c *metadataConn) Close() error { return nil }

func (c *metadataConn) Begin() (driver.Tx, error) { return nil, fmt.Errorf("begin not supported") }

func (c *metadataConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.driver.record(query, args)
	return &scriptedRows{sets: c.driver.sets, tracker: &scriptedRowsTracker{}}, nil
}

// openMetadataDB 注册一个只回 columns/rows 的假驱动。rows 里每行是一列一个值。
func openMetadataDB(t *testing.T, columns []string, rows ...[]driver.Value) (*metadataDriver, *sql.DB) {
	t.Helper()
	drv, name := openMetadataDriver(t, columns, rows...)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return drv, db
}

// openMetadataDriver 同上，但只把驱动名交出去：loadSchemaSource 这类自己调
// sql.Open 的动作层函数要的是名字，不是现成的 *sql.DB。
func openMetadataDriver(t *testing.T, columns []string, rows ...[]driver.Value) (*metadataDriver, string) {
	t.Helper()
	drv := &metadataDriver{sets: []scriptedResultSet{{columns: columns, rows: rows}}}
	name := fmt.Sprintf("sql-query-pgmeta-%d", postgresMetaDriverID.Add(1))
	sql.Register(name, drv)
	return drv, name
}

func lastCall(t *testing.T, drv *metadataDriver) recordedCall {
	t.Helper()
	calls := drv.recorded()
	if len(calls) != 1 {
		t.Fatalf("驱动收到 %d 条查询, want 1 (%v)", len(calls), calls)
	}
	return calls[0]
}

// ---------- 连接串接线 ----------

func TestPostgresBuildDSNDelegatesToConfigHelper(t *testing.T) {
	v := newTestView()
	profile := &config.ConnectionProfile{
		Type: config.ProfilePostgres, Host: "pg.example", Port: 5433, User: "app",
		Password: "secret", Database: "sales",
	}
	driverName, dsn, err := v.buildDSN(profile)
	if err != nil {
		t.Fatal(err)
	}
	// 驱动名必须是 "postgres"：lib/pq 注册的就是这个名字，写错是 sql.Open 报
	// 「unknown driver」，用户看到的是一句和配置无关的错误。
	if driverName != "postgres" {
		t.Fatalf("driver = %q, want postgres", driverName)
	}
	if want := config.PostgresDSN(*profile); dsn != want {
		t.Fatalf("dsn = %q, want %q", dsn, want)
	}
}

func TestBuildDSNRejectsUnknownDatabaseType(t *testing.T) {
	v := newTestView()
	// 负对照：认不出的类型必须报错。这一支曾经悄悄按 MSSQL 拼串，界面上写着
	// 别的引擎、连出去却是 T-SQL，是最难发现的一类缺陷。
	driverName, dsn, err := v.buildDSN(&config.ConnectionProfile{Type: config.ProfileType("db2"), Host: "h"})
	if err == nil || !strings.Contains(err.Error(), "db2") {
		t.Fatalf("err = %v, want 提到 db2 的不支持错误", err)
	}
	if driverName != "" || dsn != "" {
		t.Fatalf("拒绝时不该返回连接串，实得 (%q, %q)", driverName, dsn)
	}
}

// ---------- 对象树作用域 ----------

func TestPostgresCategoryNodesCarryDatabaseAndSchema(t *testing.T) {
	// 补上 database 层之后，PG 的分类节点两格都要有（§6.14.1 ③）：库决定右键动作
	// 与查询往哪个库拨号，Schema 决定 search_path。少了库那一格，跨库读源码会静默
	// 连到资产自己的库；把库名错送进 Schema 那一格，PG 不报错、之后全查不到。
	node := &SchemaNode{Name: "sales", Kind: SchemaFolder, NodeType: "schema",
		Database: "lingshu", Schema: "sales", Payload: "lingshu"}
	children := categoryNodes(node, config.ProfilePostgres)
	if len(children) != 6 {
		t.Fatalf("分类数 = %d, want 6", len(children))
	}
	for _, child := range children {
		if child.Schema != "sales" {
			t.Fatalf("%s 的 Schema 格 = %q, want sales", child.NodeType, child.Schema)
		}
		if child.Database != "lingshu" || child.Payload != "lingshu" {
			t.Fatalf("%s 的库格 = (database %q, payload %q), want lingshu", child.NodeType, child.Database, child.Payload)
		}
		// 两个读函数各拿各的一格，谁也不许退化成另一个。
		if got := postgresNodeSchema(child); got != "sales" {
			t.Fatalf("postgresNodeSchema = %q, want sales", got)
		}
		if got := postgresNodeDatabase(child); got != "lingshu" {
			t.Fatalf("postgresNodeDatabase = %q, want lingshu", got)
		}
	}
}

func TestPostgresSchemaListQueryAndNodeShape(t *testing.T) {
	drv, db := openMetadataDB(t, []string{"nspname"},
		[]driver.Value{"public"}, []driver.Value{"Sales"}, []driver.Value{"app_data"})
	// 列 Schema 的入口从连接节点挪到了数据库节点下面（§6.14.1 ①）。
	node := &SchemaNode{Name: "lingshu", Kind: SchemaFolder, NodeType: "database",
		Database: "lingshu", Payload: "lingshu"}
	children, err := loadPostgresSchemaList(context.Background(), db, node)
	if err != nil {
		t.Fatal(err)
	}
	call := lastCall(t, drv)
	for _, want := range []string{"FROM pg_namespace", "nspname <> 'information_schema'",
		"nspname NOT LIKE 'pg!_%' ESCAPE '!'", "ORDER BY nspname"} {
		if !strings.Contains(call.query, want) {
			t.Fatalf("schema 查询缺少 %q：\n%s", want, call.query)
		}
	}
	if len(children) != 3 {
		t.Fatalf("子节点 = %d, want 3", len(children))
	}
	for i, want := range []string{"public", "Sales", "app_data"} {
		child := children[i]
		// 大小写原样保留：PG 的 Schema 名是区分大小写的，折叠成小写就点不开。
		if child.Name != want || child.Schema != want {
			t.Fatalf("节点 %d = (%q, schema %q)", i, child.Name, child.Schema)
		}
		// 所属库必须逐层带下去：这一格决定之后展开表/视图时往哪个库拨号。
		if child.Database != "lingshu" {
			t.Fatalf("节点 %d 的库格 = %q, want lingshu", i, child.Database)
		}
		// 但 Payload 仍然写 Schema 名，不跟 MSSQL 的「Payload = 库名」。PG 的
		// postgresNodeSchema 有一条读 Payload 的退路，把库名塞进 Payload 等于给
		// search_path 开了一个能塞进库名的口子——PG 对塞错的 search_path 不报错，
		// 之后非限定名全部解析不到（§6.14.1 ③）。
		if child.Payload != want {
			t.Fatalf("节点 %d 的 Payload = %q, want %q（schema 名，不是库名）", i, child.Payload, want)
		}
		if got := postgresNodeSchema(child); got != want {
			t.Fatalf("节点 %d 的 postgresNodeSchema = %q, want %q", i, got, want)
		}
		if child.Kind != SchemaFolder || child.NodeType != "schema" || child.Loaded {
			t.Fatalf("节点 %d 分类/类型/加载态 = (%v, %q, %v)", i, child.Kind, child.NodeType, child.Loaded)
		}
	}
	// 负对照：库节点自己的 Payload 就是库名，而它绝不能被读成 Schema——这一档
	// 挡住的是「右键库节点新建查询」把 search_path 设成库名。
	dbNode := &SchemaNode{Name: "lingshu", NodeType: "database", Payload: "lingshu", Database: "lingshu"}
	if got := postgresNodeSchema(dbNode); got != "" {
		t.Fatalf("database 节点的 postgresNodeSchema = %q, want 空串", got)
	}
	if got := postgresNodeDatabase(dbNode); got != "lingshu" {
		t.Fatalf("database 节点的 postgresNodeDatabase = %q, want lingshu", got)
	}
}

// TestLoadPostgresDatabaseListQueryAndNodeShape 钉住库列表的三条过滤条件与节点形状。
// 三条条件一句都不能少：漏 `datallowconn` 会列出连不进去的库（点开永远空，正是这一层
// 要消灭的症状），漏 `has_database_privilege` 会让非超管看见一堆连不上的库，
// 漏 `datistemplate` 则把 template0 摆进业务树。
func TestLoadPostgresDatabaseListQueryAndNodeShape(t *testing.T) {
	drv, db := openMetadataDB(t, []string{"datname"},
		[]driver.Value{"lingshu"}, []driver.Value{"postgres"})
	root := &SchemaNode{Name: "pg", Kind: SchemaFolder, NodeType: "connection"}
	if err := loadPostgresDatabaseList(context.Background(), db, root); err != nil {
		t.Fatal(err)
	}
	call := lastCall(t, drv)
	for _, want := range []string{"FROM pg_database", "NOT datistemplate", "datallowconn",
		"has_database_privilege(datname, 'CONNECT')", "ORDER BY datname"} {
		if !strings.Contains(call.query, want) {
			t.Fatalf("库查询缺少 %q：\n%s", want, call.query)
		}
	}
	if len(root.Children) != 2 || root.Count != 2 {
		t.Fatalf("子节点 = %d (Count %d), want 2", len(root.Children), root.Count)
	}
	for i, want := range []string{"lingshu", "postgres"} {
		child := root.Children[i]
		// 库名同时进 Database 与 Payload：前者是各方言通用的归属格，后者是
		// DatabaseOrPayload() 的退路，两处都得能读出这个库（对齐 loadMSSQLDatabaseList）。
		if child.Name != want || child.Database != want || child.Payload != want {
			t.Fatalf("节点 %d = (name %q, database %q, payload %q)", i, child.Name, child.Database, child.Payload)
		}
		if child.NodeType != "database" || child.Kind != SchemaFolder || child.Loaded {
			t.Fatalf("节点 %d 分类/类型/加载态 = (%v, %q, %v)", i, child.Kind, child.NodeType, child.Loaded)
		}
	}
}

func TestPostgresRelationQueriesBindSchemaAndSplitRelkind(t *testing.T) {
	cases := []struct {
		name      string
		load      func(context.Context, *sql.DB, *SchemaNode) ([]*SchemaNode, error)
		nodeType  string
		kind      SchemaKind
		wantKinds []string
		absent    []string
		// relkind 是驱动交回来的那一格，badge 是它在行右端该显示的徽标（§6.21.15 A 档）。
		relkind string
		badge   string
	}{
		{
			name: "tables", load: loadPostgresTables, nodeType: "table", kind: SchemaTable,
			wantKinds: []string{"'r'", "'p'", "'f'"}, absent: []string{"'v'", "'m'"},
			relkind: "p", badge: "分区表",
		},
		{
			name: "views", load: loadPostgresViews, nodeType: "view", kind: SchemaView,
			wantKinds: []string{"'v'", "'m'"}, absent: []string{"'r'", "'p'"},
			relkind: "m", badge: "物化视图",
		},
	}
	for _, tc := range cases {
		drv, db := openMetadataDB(t, []string{"relname", "relkind"}, []driver.Value{"Orders", tc.relkind})
		// Payload 故意填库名：绑定进 SQL 的必须是 Schema。这一格填错不会报错，
		// 只会把另一个库的同名 Schema 列表出来当成本库的。
		node := &SchemaNode{Name: "表", NodeType: tc.name, Database: "lingshu", Schema: "Sales", Payload: "lingshu"}
		children, err := tc.load(context.Background(), db, node)
		if err != nil {
			t.Fatal(err)
		}
		call := lastCall(t, drv)
		for _, want := range tc.wantKinds {
			if !strings.Contains(call.query, want) {
				t.Fatalf("%s 查询缺少 relkind %s：\n%s", tc.name, want, call.query)
			}
		}
		for _, unwanted := range tc.absent {
			if strings.Contains(call.query, "relkind IN ("+unwanted) || strings.Contains(call.query, ", "+unwanted) {
				t.Fatalf("%s 查询不该包含 relkind %s：\n%s", tc.name, unwanted, call.query)
			}
		}
		// 绑定而不是拼接：Schema 名带引号或分号时，拼进 SQL 就是注入点。
		if len(call.args) != 1 || call.args[0] != driver.Value("Sales") {
			t.Fatalf("%s 绑定参数 = %v, want [Sales]", tc.name, call.args)
		}
		if !strings.Contains(call.query, "$1") {
			t.Fatalf("%s 查询应使用 $1 占位符：\n%s", tc.name, call.query)
		}
		// 徽标那一列必须真从目录里取：夹具里的 relkind 是喂进去的，SQL 不选它的话
		// 真实服务器上这一格根本不存在，而扫描照样"成功"（扫到的是别的列）。
		// 判据看的是**选择列**（`c.relkind` 在 WHERE 里本来就有一处 `relkind IN (...)`，
		// 只搜子串会把"没选它"判成绿）。
		if !strings.Contains(call.query, "SELECT c.relname, c.relkind") {
			t.Fatalf("%s 查询的选择列里没有 c.relkind，徽标那一格在真库上是空的：\n%s", tc.name, call.query)
		}
		if len(children) != 1 {
			t.Fatalf("%s 子节点 = %d, want 1", tc.name, len(children))
		}
		child := children[0]
		if child.Kind != tc.kind || child.NodeType != tc.nodeType || child.Schema != "Sales" || child.Database != "lingshu" {
			t.Fatalf("%s 子节点 = (%v, %q, schema %q, database %q)", tc.name, child.Kind, child.NodeType, child.Schema, child.Database)
		}
		// 行右端的类型徽标：这一格是 §6.21.15 A 档的全部产出，驱动回什么就得是什么。
		if child.Badge != tc.badge {
			t.Fatalf("%s 子节点徽标 = %q, want %q", tc.name, child.Badge, tc.badge)
		}
	}
}

func TestPostgresRoutineQueriesUseProkind(t *testing.T) {
	cases := []struct {
		name     string
		loader   func(context.Context, *sql.DB, *SchemaNode) ([]*SchemaNode, error)
		nodeType string
		kind     SchemaKind
		prokind  string
	}{
		{"functions", loadPostgresFunctions, "function", SchemaFunction, `p.prokind IN ('f','a','w')`},
		{"procedures", loadPostgresProcedures, "procedure", SchemaProcedure, `p.prokind = 'p'`},
	}
	for _, tc := range cases {
		routineKind := "f"
		if tc.kind == SchemaProcedure {
			routineKind = "p"
		}
		drv, db := openMetadataDB(t,
			[]string{"oid", "proname", "identity_args", "prokind"},
			[]driver.Value{int64(42), "refresh_orders", "integer", routineKind})
		node := &SchemaNode{Name: "函数", NodeType: tc.name, Schema: "app", Payload: "app"}
		children, err := tc.loader(context.Background(), db, node)
		if err != nil {
			t.Fatal(err)
		}
		call := lastCall(t, drv)
		if !strings.Contains(call.query, tc.prokind) {
			t.Fatalf("%s 查询缺少 %s：\n%s", tc.name, tc.prokind, call.query)
		}
		if strings.Contains(call.query, "SELECT DISTINCT p.proname") ||
			!strings.Contains(call.query, "p.oid, p.proname") ||
			!strings.Contains(call.query, "pg_get_function_identity_arguments(p.oid)") {
			t.Fatalf("%s 查询没有保留重载标识：\n%s", tc.name, call.query)
		}
		if len(children) != 1 || children[0].Kind != tc.kind || children[0].NodeType != tc.nodeType ||
			children[0].ObjectID != 42 || children[0].RoutineName != "refresh_orders" ||
			children[0].RoutineSignature != "integer" || children[0].RoutineKind != routineKind {
			t.Fatalf("%s 子节点 = %#v", tc.name, children)
		}
	}
}

func TestPostgresNodeSchemaFallsBackToPayload(t *testing.T) {
	if got := postgresNodeSchema(&SchemaNode{Schema: "a", Payload: "b"}); got != "a" {
		t.Fatalf("schema = %q, want a", got)
	}
	// 老页签的节点可能只有 Payload，这一档保证它们展开时仍指向原 Schema。
	if got := postgresNodeSchema(&SchemaNode{Payload: "b"}); got != "b" {
		t.Fatalf("payload fallback = %q, want b", got)
	}
	if got := postgresNodeSchema(nil); got != "" {
		t.Fatalf("nil node = %q, want empty", got)
	}
}

// pgLikeMatch 按 PG 的 LIKE 语义判断匹配：`%` 任意串、`_` 任意单字符、
// escape 字符后面那个字符按字面算。写它是为了把「查询里的过滤条件」当成被测对象——
// 只看查询文本的断言挡不住「改成另一种写法但排掉另一批名字」。
func pgLikeMatch(t *testing.T, value, pattern, escape string) bool {
	t.Helper()
	var sb strings.Builder
	sb.WriteString(`(?s)\A`)
	for i := 0; i < len(pattern); {
		if escape != "" && strings.HasPrefix(pattern[i:], escape) {
			if i+len(escape) >= len(pattern) {
				t.Fatalf("LIKE pattern %q 以 escape 字符结尾", pattern)
			}
			sb.WriteString(regexp.QuoteMeta(pattern[i+len(escape) : i+len(escape)+1]))
			i += len(escape) + 1
			continue
		}
		switch ch := pattern[i]; ch {
		case '%':
			sb.WriteString(".*")
		case '_':
			sb.WriteString(".")
		default:
			sb.WriteString(regexp.QuoteMeta(string(ch)))
		}
		i++
	}
	sb.WriteString(`\z`)
	return regexp.MustCompile(sb.String()).MatchString(value)
}

// TestPostgresSchemaListFilterMatchesGoPredicate 让 SQL 的 WHERE 与
// isPostgresSystemSchema 逐名对照，两边必须排掉同一批 Schema。
// 这条闸门源自 review 抓到的真实缺陷：`NOT LIKE 'pg_%'` 看着像 HasPrefix("pg_")，
// 但 `_` 在 LIKE 里是通配符，连 `pgx` 这种合法用户 Schema 一起排掉，界面上就是
// 「某个库里的 Schema 凭空不在树里」。实机没有凭据可跑（见 §10.3），两边口径只能在这对。
func TestPostgresSchemaListFilterMatchesGoPredicate(t *testing.T) {
	drv, db := openMetadataDB(t, []string{"nspname"})
	root := &SchemaNode{Name: "lingshu", Kind: SchemaFolder, NodeType: "database", Database: "lingshu", Payload: "lingshu"}
	if _, err := loadPostgresSchemaList(context.Background(), db, root); err != nil {
		t.Fatal(err)
	}
	query := lastCall(t, drv).query
	like := regexp.MustCompile(`nspname NOT LIKE '([^']*)'(?: ESCAPE '(.)')?`).FindStringSubmatch(query)
	if like == nil {
		t.Fatalf("schema 查询里找不到前缀过滤条件：\n%s", query)
	}
	equal := regexp.MustCompile(`nspname <> '([^']*)'`).FindStringSubmatch(query)
	if equal == nil {
		t.Fatalf("schema 查询里找不到等值排除条件：\n%s", query)
	}
	pattern, escape := like[1], like[2]
	excludedBySQL := func(name string) bool {
		return name == equal[1] || pgLikeMatch(t, name, pattern, escape)
	}
	// pgaudit 是扩展建的 Schema，名字撞得上「pg 加任意字符」却排不掉字面 `pg_`；
	// pg_temp_3 是会话临时库，真该排掉。
	for _, name := range []string{"public", "Sales", "app_data", "pgx", "pgs_data", "pg", "p", "pgaudit",
		"pg_catalog", "pg_toast", "pg_temp_3", "information_schema", "INFORMATION_SCHEMA"} {
		if want, got := isPostgresSystemSchema(name), excludedBySQL(name); want != got {
			t.Fatalf("%q：Go 口径排掉=%v，SQL 的 `%s` / `%s` ESCAPE `%s` 排掉=%v，两边必须一致",
				name, want, equal[1], pattern, escape, got)
		}
	}
}

func TestIsPostgresSystemSchema(t *testing.T) {
	for _, name := range []string{"information_schema", "pg_catalog", "pg_toast"} {
		if !isPostgresSystemSchema(name) {
			t.Fatalf("%q 应当被当成系统 Schema", name)
		}
	}
	// pgx / pgs_data 是**用户** Schema：PG 保留的是字面 `pg_` 前缀，不是 `pg` 加
	// 任意字符。这两个名字也正是 `NOT LIKE 'pg_%'` 会误杀的那一档（见
	// loadPostgresSchemaList 的注释），留在这里作为查询条件的对照口径。
	for _, name := range []string{"public", "dbo", "app_data", "PGaudit", "pgx", "pgs_data", "pg", "p"} {
		if isPostgresSystemSchema(name) {
			t.Fatalf("%q 不该被当成系统 Schema", name)
		}
	}
}

// ---------- 会话作用域 ----------

func TestSessionContextSQLPerDialect(t *testing.T) {
	cases := []struct {
		name  string
		typ   config.ProfileType
		scope string
		want  string
	}{
		{"mssql", config.ProfileMSSQL, "sales", "USE [sales];"},
		{"mssql escaped", config.ProfileMSSQL, "sales]archive", "USE [sales]]archive];"},
		{"oracle", config.ProfileOracle, "SCOTT", `ALTER SESSION SET CURRENT_SCHEMA = "SCOTT"`},
		{"mysql", config.ProfileMySQL, "sales", "USE `sales`;"},
		{"postgres", config.ProfilePostgres, "Sales", `SET search_path TO "Sales";`},
		{"unknown type", config.ProfileType("db2"), "sales", ""},
		{"empty scope", config.ProfilePostgres, "   ", ""},
	}
	for _, tc := range cases {
		profile := &config.ConnectionProfile{Type: tc.typ}
		if got := sessionContextSQL(profile, tc.scope); got != tc.want {
			t.Fatalf("%s: sessionContextSQL = %q, want %q", tc.name, got, tc.want)
		}
	}
	// 空 scope 这一档是 PG/Oracle 的关键负对照：发一句 SET search_path TO "" 或
	// ALTER SESSION ... = "" 不报错，只是让之后所有非限定名都解析到别处。
	if got := sessionContextSQL(nil, "sales"); got != "" {
		t.Fatalf("nil profile = %q, want empty", got)
	}
}

func TestPostgresSearchPathKeepsIdentifierCase(t *testing.T) {
	if got, want := postgresSearchPathSQL(`Sales`), `SET search_path TO "Sales";`; got != want {
		t.Fatalf("search_path = %q, want %q", got, want)
	}
	// 引号本身要翻倍，否则名字里带 " 就能改写这条语句。
	if got, want := quotePostgresIdentifier(`a"b`), `"a""b"`; got != want {
		t.Fatalf("quoted identifier = %q, want %q", got, want)
	}
	if got, want := postgresRegClass("", "x"), `"x"`; got != want {
		t.Fatalf("regclass without schema = %q, want %q", got, want)
	}
	if got, want := postgresRegClass("s", "x"), `"s"."x"`; got != want {
		t.Fatalf("regclass = %q, want %q", got, want)
	}
}

func TestExecuteQuerySetsSearchPathBeforeScript(t *testing.T) {
	v := newTestView()
	profile := &config.ConnectionProfile{Type: config.ProfilePostgres}
	drvName, drv := registerBatchDriver(map[string][]scriptedResultSet{
		"SELECT 1": {{columns: []string{"n"}, types: []string{"INT"}, rows: [][]driver.Value{{int64(1)}}}},
	}, map[string]int64{
		`SET search_path TO "sales";`: 0,
	})
	if _, _, err := v.executeQuery(context.Background(), nil, drvName, "dsn",
		sqlScript{Text: "SELECT 1;"}, profile, "sales", 0, nil); err != nil {
		t.Fatal(err)
	}
	// 顺序就是全部：先切作用域再跑脚本。反过来的话第一条语句落在登录默认 Schema 里。
	if got := strings.Join(drv.calls(), " | "); got != `E:SET search_path TO "sales"; | Q:SELECT 1` {
		t.Fatalf("调用序列 = %q", got)
	}
}

func TestExecuteQueryWithoutScopeRunsOnlyScript(t *testing.T) {
	v := newTestView()
	profile := &config.ConnectionProfile{Type: config.ProfilePostgres}
	drvName, drv := registerBatchDriver(map[string][]scriptedResultSet{
		"SELECT 1": {{columns: []string{"n"}, types: []string{"INT"}, rows: [][]driver.Value{{int64(1)}}}},
	}, nil)
	if _, _, err := v.executeQuery(context.Background(), nil, drvName, "dsn",
		sqlScript{Text: "SELECT 1;"}, profile, "", 0, nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(drv.calls(), " | "); got != "Q:SELECT 1" {
		t.Fatalf("调用序列 = %q, want 只有脚本本身", got)
	}
}

func TestPrepareSchemaActionTargetIssuesDialectStatement(t *testing.T) {
	drvName, drv := registerBatchDriver(nil, map[string]int64{
		`SET search_path TO "Sales";`:                0,
		`ALTER SESSION SET CURRENT_SCHEMA = "SCOTT"`: 0,
	})
	db, err := sql.Open(drvName, "dsn")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := prepareSchemaActionTarget(context.Background(), conn,
		&config.ConnectionProfile{Type: config.ProfilePostgres}, "Sales"); err != nil {
		t.Fatal(err)
	}
	if err := prepareSchemaActionTarget(context.Background(), conn,
		&config.ConnectionProfile{Type: config.ProfileOracle}, "SCOTT"); err != nil {
		t.Fatal(err)
	}
	// 空作用域不该发语句：多发一句 SET search_path TO "" 会静默毁掉这条连接的解析。
	if err := prepareSchemaActionTarget(context.Background(), conn,
		&config.ConnectionProfile{Type: config.ProfilePostgres}, ""); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(drv.calls(), " | "); got != `E:SET search_path TO "Sales"; | E:ALTER SESSION SET CURRENT_SCHEMA = "SCOTT"` {
		t.Fatalf("调用序列 = %q", got)
	}
}

// ---------- 动作目标 ----------

func TestPostgresActionTargetNeverUsesDatabaseNameAsScope(t *testing.T) {
	v := newTestView()
	config.SetProfiles([]config.ConnectionProfile{{
		Name: "pg", Type: config.ProfilePostgres, Host: "h", Port: 5432, Database: "analytics",
	}})
	t.Cleanup(func() { config.SetProfiles(nil) })

	// 节点没带 Schema（树刚刷新、只挂了连接根）时，作用域必须是空，
	// 不能退化成资产里填的库名。
	orphan := &SchemaNode{Name: "orders", Kind: SchemaTable, Connection: "pg"}
	profile, scope, drvName, dsn, err := v.schemaActionTarget(orphan)
	if err != nil {
		t.Fatal(err)
	}
	if scope != "" {
		t.Fatalf("作用域 = %q, want 空（库名不能进 search_path）", scope)
	}
	if drvName != "postgres" || dsn != config.PostgresDSN(*profile) {
		t.Fatalf("连接目标 = (%q, %q)", drvName, dsn)
	}
	// 库名仍要留在 DSN 里：PG 的定库发生在连接时，不在会话里。
	if profile.Database != "analytics" {
		t.Fatalf("DSN 里的库名 = %q, want analytics", profile.Database)
	}

	table := &SchemaNode{Name: "orders", Kind: SchemaTable, Connection: "pg", Schema: "sales", Payload: "sales"}
	_, scope, _, _, err = v.schemaActionTarget(table)
	if err != nil {
		t.Fatal(err)
	}
	if scope != "sales" {
		t.Fatalf("作用域 = %q, want sales", scope)
	}
}

// ---------- 右键菜单 ----------

func TestPostgresSourceSQLByKind(t *testing.T) {
	view := &SchemaNode{Name: "active_orders", Kind: SchemaView, Schema: "sales", Payload: "sales"}
	got := postgresSourceSQL(view)
	if !strings.Contains(got, "pg_get_viewdef(") || !strings.Contains(got, `"sales"."active_orders"'::regclass`) {
		t.Fatalf("view source = %q", got)
	}
	procedure := &SchemaNode{Name: "refresh_orders", Kind: SchemaProcedure, Schema: "sales", Payload: "sales"}
	got = postgresSourceSQL(procedure)
	if !strings.Contains(got, "pg_get_functiondef") || !strings.Contains(got, "p.proname = 'refresh_orders'") {
		t.Fatalf("procedure source = %q", got)
	}
	// 重载函数在 pg_proc 里是同名多行，树里被 DISTINCT 压成一个名字。LIMIT 1
	// 前面没有 ORDER BY，取到哪一条就由执行计划决定：同一个节点连点两次会给出
	// 不同的脚本。函数与存储过程共用这一档查询，所以两个都要锁。
	if !strings.Contains(got, "ORDER BY p.oid LIMIT 1") {
		t.Fatalf("procedure source 缺稳定的重载次序：\n%s", got)
	}
	function := &SchemaNode{Name: "order_total", Kind: SchemaFunction, Schema: "sales", Payload: "sales"}
	if got := postgresSourceSQL(function); !strings.Contains(got, "ORDER BY p.oid LIMIT 1") {
		t.Fatalf("function source 缺稳定的重载次序：\n%s", got)
	}
	// 表没有可跨版本用的 DDL 函数（pg_get_create_table 是 PG 16 才有），返回空串
	// 让动作层报错——见 TestLoadSchemaSourceRejectsUnknownDialect。
	table := &SchemaNode{Name: "orders", Kind: SchemaTable, Schema: "sales", Payload: "sales"}
	if got := postgresSourceSQL(table); got != "" {
		t.Fatalf("table source = %q, want empty", got)
	}
	// 名字里带单引号必须翻倍转义。PG 的 standard_conforming_strings 默认开着，
	// 用反斜杠转义在这里是错的写法，`''` 才是各家都认的。
	evil := &SchemaNode{Name: "a'b", Kind: SchemaView, Schema: "s", Payload: "s"}
	if got := postgresSourceSQL(evil); !strings.Contains(got, `'"s"."a''b"'::regclass`) {
		t.Fatalf("引号未转义: %q", got)
	}
	if got := postgresSourceSQL(nil); got != "" {
		t.Fatalf("nil node = %q, want empty", got)
	}
}

func TestPostgresRoutineDisplayLabelDoesNotLeakIntoObjectActions(t *testing.T) {
	node := &SchemaNode{
		Name:             "refresh_orders(integer)",
		RoutineName:      "refresh_orders",
		RoutineSignature: "integer",
		ObjectID:         42,
		Kind:             SchemaFunction,
		Schema:           "sales",
		Payload:          "sales",
	}
	if got := schemaNodeDisplayName(node); got != "refresh_orders(integer)" {
		t.Fatalf("routine display name = %q, want signature label", got)
	}
	if got := schemaObjectLeafName(node); got != "refresh_orders" {
		t.Fatalf("routine object name = %q, want server identifier", got)
	}
	if got := postgresSourceSQL(node); got != "SELECT pg_get_functiondef(42::oid);" {
		t.Fatalf("routine source query = %q, want oid lookup", got)
	}
}

// TestLoadSchemaSourceDispatchesByDialect 钉住右键「查看源码」真正发出去的那条查询。
// 这条路径此前一处测试都没有：SQL 生成器有闸门，但闸门直接调生成器，而真正的调用方
// loadSchemaSource 压根没有 PostgreSQL 分支——菜单点开只报「不支持的数据库类型」。
// 生成器测得再细也测不出这种断链，必须测动作层。scope 传空串让 prepareSchemaActionTarget
// 跳过会话上下文，下面「只收到一条查询」才只盯业务 SQL。
func TestLoadSchemaSourceDispatchesByDialect(t *testing.T) {
	v := newTestView()
	ctx := context.Background()
	cases := []struct {
		name     string
		profile  *config.ConnectionProfile
		node     *SchemaNode
		columns  []string
		row      []driver.Value
		contains []string
		args     []driver.Value
	}{
		{
			name:     "postgres view",
			profile:  &config.ConnectionProfile{Type: config.ProfilePostgres},
			node:     &SchemaNode{Name: "active_orders", Kind: SchemaView, Schema: "sales", Payload: "sales"},
			columns:  []string{"pg_get_viewdef"},
			row:      []driver.Value{"CREATE VIEW sales.active_orders AS SELECT 1;"},
			contains: []string{"pg_get_viewdef(", `"sales"."active_orders"`},
		},
		{
			name:     "postgres function",
			profile:  &config.ConnectionProfile{Type: config.ProfilePostgres},
			node:     &SchemaNode{Name: "order_total", Kind: SchemaFunction, Schema: "sales", Payload: "sales"},
			columns:  []string{"pg_get_functiondef"},
			row:      []driver.Value{"CREATE FUNCTION sales.order_total() RETURNS int AS $$ SELECT 1 $$ LANGUAGE sql;"},
			contains: []string{"pg_get_functiondef", "ORDER BY p.oid LIMIT 1"},
		},
		{
			name:     "mssql",
			profile:  &config.ConnectionProfile{Type: config.ProfileMSSQL},
			node:     &SchemaNode{Name: "f_dn_scheduling_color", Kind: SchemaFunction, Schema: "dbo"},
			columns:  []string{""},
			row:      []driver.Value{"CREATE FUNCTION dbo.f_dn_scheduling_color() RETURNS int AS BEGIN RETURN 1 END"},
			contains: []string{"OBJECT_DEFINITION(OBJECT_ID(@p1))"},
			// 对象名走绑定参数：名字里带括号和单引号都污染不了查询。
			args: []driver.Value{"dbo.f_dn_scheduling_color"},
		},
		{
			name:     "oracle",
			profile:  &config.ConnectionProfile{Type: config.ProfileOracle},
			node:     &SchemaNode{Name: "ACTIVE_ORDERS", Kind: SchemaView, Schema: "SCOTT", Payload: "SCOTT"},
			columns:  []string{"ddl"},
			row:      []driver.Value{"CREATE VIEW \"SCOTT\".\"ACTIVE_ORDERS\" AS SELECT 1 FROM DUAL"},
			contains: []string{"DBMS_METADATA.GET_DDL(:1, :2, :3)"},
			args:     []driver.Value{"VIEW", "ACTIVE_ORDERS", "SCOTT"},
		},
		{
			name:     "mysql",
			profile:  &config.ConnectionProfile{Type: config.ProfileMySQL},
			node:     &SchemaNode{Name: "active_orders", Kind: SchemaView, Database: "sales"},
			columns:  []string{"View", "Create View"},
			row:      []driver.Value{"sales.active_orders", "CREATE VIEW `sales`.`active_orders` AS SELECT 1"},
			contains: []string{"SHOW CREATE VIEW"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			drv, driverName := openMetadataDriver(t, tc.columns, tc.row)
			got, err := v.loadSchemaSource(ctx, tc.node, tc.profile, "", driverName, "")
			if err != nil {
				t.Fatalf("loadSchemaSource: %v", err)
			}
			call := lastCall(t, drv)
			for _, fragment := range tc.contains {
				if !strings.Contains(call.query, fragment) {
					t.Fatalf("%s 源码查询缺 %q:\n%s", tc.name, fragment, call.query)
				}
			}
			if len(tc.args) > 0 && !reflect.DeepEqual(call.args, tc.args) {
				t.Fatalf("%s 绑定参数 = %v, want %v", tc.name, call.args, tc.args)
			}
			if strings.TrimSpace(got) == "" {
				t.Fatalf("%s 返回空源码", tc.name)
			}
		})
	}
}

// TestLoadSchemaSourceRejectsUnknownDialect 是同一条链的负对照：认不出的方言既不能
// 兜底发给 MSSQL 的 OBJECT_DEFINITION（那是 T-SQL 独有的，只会换回一句看不懂的服务器
// 错误），也不能悄悄发出任何一条 SQL。
func TestLoadSchemaSourceRejectsUnknownDialect(t *testing.T) {
	v := newTestView()
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		profile *config.ConnectionProfile
		node    *SchemaNode
		want    string
	}{
		{
			name:    "未知方言",
			profile: &config.ConnectionProfile{Type: config.ProfileType("db2")},
			node:    &SchemaNode{Name: "orders", Kind: SchemaView, Schema: "sales", Payload: "sales"},
			want:    "db2",
		},
		{
			name:    "PG 表没有跨版本的建表 DDL 函数",
			profile: &config.ConnectionProfile{Type: config.ProfilePostgres},
			node:    &SchemaNode{Name: "orders", Kind: SchemaTable, Schema: "sales", Payload: "sales"},
			want:    "TABLE",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			drv, driverName := openMetadataDriver(t, []string{"ddl"}, []driver.Value{"CREATE VIEW sales.orders AS SELECT 1"})
			_, err := v.loadSchemaSource(ctx, tc.node, tc.profile, "", driverName, "")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want 提到 %q", err, tc.want)
			}
			if calls := drv.recorded(); len(calls) != 0 {
				t.Fatalf("不支持的对象不该发查询, 实发 %d 条: %v", len(calls), calls)
			}
		})
	}
}

func TestSchemaMenuItemsHideUnsupportedActions(t *testing.T) {
	config.SetProfiles([]config.ConnectionProfile{
		{Name: "pg", Type: config.ProfilePostgres},
		{Name: "ms", Type: config.ProfileMSSQL},
	})
	t.Cleanup(func() { config.SetProfiles(nil) })
	v := newTestView()

	joined := func() string {
		labels := make([]string, 0, 4)
		for _, item := range v.schemaMenuItems() {
			labels = append(labels, item.label)
		}
		return strings.Join(labels, " | ")
	}

	// **2026-09-28 订正（三期两半都落地）**：PG 的 `schemaRenameSQL` 与 `generateTableDDL`
	// 都有了 PG 分支 ⇒ 「重命名」与「导出表结构」对 PG 必须**出现在菜单里**
	// （原来这条断的是"两项都不该出现"）。两个动作的支持面仍是两个函数——它们分过岔。
	// 「查看详情」是只读项：只读节点自己身上的字段、不发 SQL，四家都留着（§6.21 一期）。
	// 「刷新这一层」同理（§6.21.28）：它重跑的是该节点自己那条加载通路，四家都有。
	v.schemaMenuNode = &SchemaNode{Name: "orders", Kind: SchemaTable, Connection: "pg"}
	if got := joined(); got != "复制名称 | 查看详情 | 刷新这一层 | 重命名 | 导出表结构" {
		t.Fatalf("PostgreSQL 表菜单 = %q，want 复制名称 + 查看详情 + 刷新这一层 + 重命名 + 导出表结构", got)
	}
	v.schemaMenuNode = &SchemaNode{Name: "orders", Kind: SchemaTable, Connection: "ms"}
	if got := joined(); !strings.Contains(got, "重命名") || !strings.Contains(got, "导出表结构") {
		t.Fatalf("MSSQL 表菜单丢了动作项: %s", got)
	}
	// 「查看源码」四家都接了，PG 的视图要留着。
	v.schemaMenuNode = &SchemaNode{Name: "active_orders", Kind: SchemaView, Connection: "pg"}
	if got := joined(); !strings.Contains(got, "查看源码") {
		t.Fatalf("PostgreSQL 视图菜单丢了查看源码: %s", got)
	}
	// 认不出资产时保留入口：动作层会给出「请先在设置中维护数据库资产」这句原话。
	v.schemaMenuNode = &SchemaNode{Name: "orders", Kind: SchemaTable, Connection: "gone"}
	if got := joined(); !strings.Contains(got, "导出表结构") {
		t.Fatalf("未知资产不该藏动作项: %s", got)
	}
}

func TestProcedureMenuHidesExecuteForUnsupportedDialect(t *testing.T) {
	config.SetProfiles([]config.ConnectionProfile{
		{Name: "pg", Type: config.ProfilePostgres},
		{Name: "ms", Type: config.ProfileMSSQL},
	})
	t.Cleanup(func() { config.SetProfiles(nil) })
	v := newTestView()

	labelsOf := func() []string {
		items := v.schemaMenuItems()
		labels := make([]string, 0, len(items))
		for _, item := range items {
			labels = append(labels, item.label)
		}
		return labels
	}
	joined := func(labels []string) string { return strings.Join(labels, " | ") }

	v.schemaMenuNode = &SchemaNode{Name: "refresh", Kind: SchemaProcedure, Connection: "pg"}
	if got := joined(labelsOf()); !strings.HasPrefix(got, "执行存储过程 | ") {
		// V1 那一版这里断的是"不该有执行项"（PG 的过程弹窗当时没做，见 §6.12.3 的 V2）。
		// #9 落地后反过来：PG 的过程**必须**有执行项，否则 V2 等于没接上菜单。
		t.Fatalf("PostgreSQL 存储过程菜单丢了执行项: %s", got)
	}
	v.schemaMenuNode = &SchemaNode{Name: "usp", Kind: SchemaProcedure, Connection: "ms"}
	if got := joined(labelsOf()); !strings.HasPrefix(got, "执行存储过程 | ") {
		t.Fatalf("MSSQL 存储过程菜单丢了执行项: %s", got)
	}
	// 认不出资产时保留入口：动作层会给出「请先在设置中维护数据库资产」这句原话。
	v.schemaMenuNode = &SchemaNode{Name: "usp", Kind: SchemaProcedure, Connection: "gone"}
	if got := joined(labelsOf()); !strings.Contains(got, "执行存储过程") {
		t.Fatalf("未知资产不该藏执行项: %s", got)
	}
}

func TestExecProcedureScriptRejectsUnsupportedDialect(t *testing.T) {
	// PG 在 #9 之后有自己那一支（pgScript）；这里换成真没接入的类型，
	// 免得"不支持"这条闸门挂在已经支持的那一家上、白白恒绿。
	call := execProcedureCall{Profile: &config.ConnectionProfile{Type: config.ProfileType("db2")}, Object: `"sales"."refresh"`}
	if _, err := call.script(); err == nil || !strings.Contains(err.Error(), "db2") {
		t.Fatalf("err = %v, want 提到 db2", err)
	}
}

// ---------- 显示串 ----------

func TestPostgresProfileLabels(t *testing.T) {
	pg := config.ConnectionProfile{Name: "仓库", Type: config.ProfilePostgres}
	if got := profileDisplayLabel(pg); got != "仓库 · PostgreSQL" {
		t.Fatalf("label = %q, want 仓库 · PostgreSQL", got)
	}
	// 认不出的类型原样报出来，不能再挂 MSSQL 的名。
	other := config.ConnectionProfile{Name: "仓库", Type: config.ProfileType("db2")}
	if got := profileDisplayLabel(other); got != "仓库 · db2" {
		t.Fatalf("unknown label = %q, want 仓库 · db2", got)
	}
}

// 数据源下拉里的显示串确实带引擎后缀，且「同名改了引擎」这一类编辑会刷下来。
// 指纹只比名字的话，PostgreSQL 资产改名成已有名字后仍会挂着旧的 · MSSQL。
func TestSyncProfilesShowsPostgresEngineSuffix(t *testing.T) {
	config.SetProfiles([]config.ConnectionProfile{
		{ID: "1", Name: "账务", Type: config.ProfileMSSQL, Host: "h1"},
		{ID: "2", Name: "仓库", Type: config.ProfilePostgres, Host: "h2"},
	})
	t.Cleanup(func() { config.SetProfiles(nil) })
	v := newTestView()

	v.syncProfiles()
	if got := strings.Join(v.Instance.Options, " | "); got != "账务 · MSSQL | 仓库 · PostgreSQL" {
		t.Fatalf("下拉显示 = %q", got)
	}
	if got := strings.Join(v.instanceReal, " | "); got != "账务 | 仓库" {
		t.Fatalf("下拉真名 = %q, want 送出去的是不含后缀的资产名", got)
	}

	// 名字不动、只改类型：第二遍 syncProfiles 走的是「名称未变但后缀变了」那一支。
	config.SetProfiles([]config.ConnectionProfile{
		{ID: "1", Name: "账务", Type: config.ProfileMSSQL, Host: "h1"},
		{ID: "2", Name: "仓库", Type: config.ProfileMySQL, Host: "h2"},
	})
	v.syncProfiles()
	if got := strings.Join(v.Instance.Options, " | "); got != "账务 · MSSQL | 仓库 · MySQL" {
		t.Fatalf("改类型后的下拉显示 = %q", got)
	}
}

func TestQuoteObjectNameForProfileUsesDialectDelimiters(t *testing.T) {
	v := newTestView()
	cases := []struct {
		name  string
		typ   config.ProfileType
		input string
		want  string
	}{
		{"postgres", config.ProfilePostgres, "sales.Order Details", `"sales"."Order Details"`},
		{"mysql", config.ProfileMySQL, "sales.orders", "`sales`.`orders`"},
		{"mssql", config.ProfileMSSQL, "sales.dbo.orders", "[sales].[dbo].[orders]"},
		{"oracle", config.ProfileOracle, "SCOTT.ORDERS", `"SCOTT"."ORDERS"`},
		// 认不出的类型不加任何限定符：给一个看着合法的名字只会把错误推迟到库里。
		{"unknown", config.ProfileType("db2"), "sales.orders", "sales.orders"},
	}
	for _, tc := range cases {
		profile := &config.ConnectionProfile{Type: tc.typ}
		if got := v.quoteObjectNameForProfile(tc.input, profile); got != tc.want {
			t.Fatalf("%s: quoted = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestPostgresRelationBadgeMapping 钉 relkind→徽标的翻译表（§6.21.15 A 档）。
// 两件事一起钉：**该标的三种必须标**（它们都被并进了表/视图分类，光看名字看不出来），
// **普通表/视图必须留空**（它们显示成的那一类就是它们本身，再标一遍是噪音）。
func TestPostgresRelationBadgeMapping(t *testing.T) {
	cases := []struct {
		relkind string
		want    string
	}{
		{"r", ""}, // 普通表：不标
		{"v", ""}, // 视图：不标
		{"m", "物化视图"},
		{"p", "分区表"},
		{"f", "外部表"},
		{" p ", "分区表"}, // 驱动交回的是 char，两侧可能有空白
		{"x", ""},      // 没见过的 relkind：宁可空着，也别把生字母画到界面上
		{"", ""},
	}
	for _, tc := range cases {
		if got := postgresRelationBadge(tc.relkind); got != tc.want {
			t.Errorf("postgresRelationBadge(%q) = %q, want %q", tc.relkind, got, tc.want)
		}
	}
}

// TestPostgresRenameSQLShapes 钉 PG 重命名的四句（§6.21.16 三期）。
// 两个坑各占一条：① **物化视图不能用 ALTER VIEW**（PG 回「… is not a view」），而树上
// 它并进了「视图」分类 ⇒ 只能靠徽标认；② **例程重载必须带签名**，否则服务器回
// 「function name is not unique」，而签名只存在于树上（RoutineSignature）。
func TestPostgresRenameSQLShapes(t *testing.T) {
	pg := &config.ConnectionProfile{Name: "pg", Type: config.ProfilePostgres}
	cases := []struct {
		name string
		node *SchemaNode
		want string
	}{
		{
			name: "表",
			node: &SchemaNode{Name: "orders", Kind: SchemaTable, Schema: "sales"},
			want: `ALTER TABLE "sales"."orders" RENAME TO "orders_new"`,
		},
		{
			name: "视图",
			node: &SchemaNode{Name: "active_orders", Kind: SchemaView, Schema: "sales"},
			want: `ALTER VIEW "sales"."active_orders" RENAME TO "orders_new"`,
		},
		{
			name: "物化视图（徽标认出来的）",
			node: &SchemaNode{Name: "mv_orders", Kind: SchemaView, Schema: "sales", Badge: postgresBadgeMaterializedView},
			want: `ALTER MATERIALIZED VIEW "sales"."mv_orders" RENAME TO "orders_new"`,
		},
		{
			name: "过程带签名",
			node: &SchemaNode{Name: "refresh_orders(integer)", Kind: SchemaProcedure, Schema: "sales", RoutineName: "refresh_orders", RoutineSignature: "integer"},
			want: `ALTER PROCEDURE "sales"."refresh_orders"(integer) RENAME TO "orders_new"`,
		},
		{
			name: "函数带签名",
			node: &SchemaNode{Name: "calc(p_app integer)", Kind: SchemaFunction, Schema: "sales", RoutineName: "calc", RoutineSignature: "p_app integer"},
			want: `ALTER FUNCTION "sales"."calc"(p_app integer) RENAME TO "orders_new"`,
		},
	}
	for _, tc := range cases {
		got, err := schemaRenameSQL(tc.node, "orders_new", pg)
		if err != nil {
			t.Fatalf("%s：%v", tc.name, err)
		}
		if got != tc.want {
			t.Fatalf("%s 语句 =\n%s\nwant\n%s", tc.name, got, tc.want)
		}
		// 不含末尾分号：这一句由 executeSchemaAction 原样发出，而 PG 那条 SET search_path
		// 同样不带（两处形状保持一致的既有先例）。
		if strings.HasSuffix(got, ";") {
			t.Fatalf("%s 语句带了末尾分号：%q", tc.name, got)
		}
	}

	// 名字里的双引号要翻倍转义（`postgresRegClass` 那条老口径，这里借重命名再钉一次）。
	node := &SchemaNode{Name: `od"ders`, Kind: SchemaTable, Schema: "sales"}
	got, err := schemaRenameSQL(node, `x"y`, pg)
	if err != nil {
		t.Fatal(err)
	}
	if got != `ALTER TABLE "sales"."od""ders" RENAME TO "x""y"` {
		t.Fatalf("带引号名字的语句 = %s", got)
	}
	// 列与分类文件夹不支持：这一批没做列重命名（菜单里也没有那一项），报错要说得清。
	for _, bad := range []*SchemaNode{
		{Name: "id", Kind: SchemaColumn, Schema: "sales"},
		{Name: "列", Kind: SchemaFolder, Schema: "sales"},
	} {
		if _, err := schemaRenameSQL(bad, "new", pg); err == nil {
			t.Fatalf("%s 节点不该给出重命名语句", bad.Name)
		}
	}
}

// TestPostgresRenamedNodeNameKeepsSignature：重命名成功后节点标签怎么变。
// 例程的标签是「名字(签名)」，签名不许丢；表/视图的名字**原样大小写**（我们的
// ALTER 是加引号发的，服务器上就是用户敲的那个名字，不做折叠——与 Oracle 的 ToUpper 相反）。
func TestPostgresRenamedNodeNameKeepsSignature(t *testing.T) {
	pg := &config.ConnectionProfile{Name: "pg", Type: config.ProfilePostgres}
	if got := schemaRenamedNodeName(
		&SchemaNode{Name: "refresh_orders(integer)", Kind: SchemaProcedure, RoutineSignature: "integer"},
		"refresh_v2", pg); got != "refresh_v2(integer)" {
		t.Fatalf("例程标签 = %q，want refresh_v2(integer)", got)
	}
	if got := schemaRenamedNodeName(&SchemaNode{Name: "Calc", Kind: SchemaTable}, "MiXeD", pg); got != "MiXeD" {
		t.Fatalf("表标签 = %q，want 原样（不折大小写）", got)
	}
	// 签名读不到时不许拼出一对空括号。
	if got := schemaRenamedNodeName(&SchemaNode{Name: "calc", Kind: SchemaFunction}, "calc2", pg); got != "calc2" {
		t.Fatalf("无签名的例程标签 = %q", got)
	}
	// 支持面：三期两半都落地了 ⇒ 两个定义域在 PG 上都为真（它们分过岔，所以仍是两个函数）。
	if !schemaRenameSupportedDialect(config.ProfilePostgres) {
		t.Fatal("PG 的重命名应当已支持")
	}
	if !schemaDDLSupportedDialect(config.ProfilePostgres) {
		t.Fatal("PG 的建表脚本应当已支持（§6.21.20）")
	}
}
