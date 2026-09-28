package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"image"
	"reflect"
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

// §6.21.31 序列「查看源码」的闸门。
//
// 这一批与触发器那一批（§6.21.30）的形状不同：只有 Oracle 一家交回目录里的原文，
// MSSQL 与 PG 交回的是**从参数列拼出来的 `CREATE SEQUENCE`**，MySQL 那一家根本没有
// 序列对象。所以闸门分三层：
//   - 拼装器（纯函数表）：省略子句、`NO CACHE` 与 `CACHE n` 的三态、两家的引法；
//   - 动作层（脚本驱动）：**扫描顺序**映射到正确的子句——这是这一族最容易静出错的地方
//     （PG 的 `seqmax` 排在 `seqmin` 之前，扫反了两家都不会报错、界面上是一句看着合理的 DDL）；
//   - 版本那一格：PG 10 以下不发查询，而版本必须从**手上这条连接**读（池被
//     `SetMaxOpenConns(1)` 占满，再要一条就是死锁）。

func TestCreateSequenceDDLFromCatalogOptions(t *testing.T) {
	cases := []struct {
		name string
		opts sequenceOptions
		want string
	}{
		{
			// MSSQL 满档：六段子句都在，上下界是目录里读出来的数。
			name: "mssql 满档",
			opts: sequenceOptions{
				Dialect: config.ProfileMSSQL, Schema: "sales", Name: "order_seq", DataType: "bigint",
				Start: 100, HasStart: true, Increment: 5, HasIncr: true,
				MinValue: 1, HasMin: true, MaxValue: 999999, HasMax: true,
				Cache: 50, HasCache: true, Cycle: true,
			},
			want: "CREATE SEQUENCE [sales].[order_seq]\n  AS bigint\n  START WITH 100\n  INCREMENT BY 5\n  MINVALUE 1\n  MAXVALUE 999999\n  CACHE 50\n  CYCLE;\n",
		},
		{
			// 目录里 minimum_value／maximum_value 是 NULL ⇒ **省略子句**（那正是
			// "用数据类型的界"的写法），不许替服务器编一个值；cache 那一格同理。
			name: "mssql 上下界为空",
			opts: sequenceOptions{
				Dialect: config.ProfileMSSQL, Schema: "sales", Name: "s1", DataType: "int",
				Start: 1, HasStart: true, Increment: 1, HasIncr: true,
			},
			want: "CREATE SEQUENCE [sales].[s1]\n  AS int\n  START WITH 1\n  INCREMENT BY 1\n  NO CYCLE;\n",
		},
		{
			// `is_cached = 0` 与"这一格没读到"不是同一件事：前者必须写 NO CACHE，
			// 后者整条省略（写成 CACHE 1 会把"不缓存"翻成"缓存 1 个"）。
			name: "mssql 明确不缓存",
			opts: sequenceOptions{
				Dialect: config.ProfileMSSQL, Schema: "dbo", Name: "s2", DataType: "bigint",
				Start: 1, HasStart: true, Increment: 1, HasIncr: true, NoCache: true,
			},
			want: "CREATE SEQUENCE [dbo].[s2]\n  AS bigint\n  START WITH 1\n  INCREMENT BY 1\n  NO CACHE\n  NO CYCLE;\n",
		},
		{
			// PG：pg_sequence 全列 NOT NULL，所以四格数值都拼出去；引法用双引号。
			name: "postgres 满档",
			opts: sequenceOptions{
				Dialect: config.ProfilePostgres, Schema: "Sales", Name: "order_seq", DataType: "numeric",
				Start: 1, HasStart: true, Increment: 1, HasIncr: true,
				MinValue: 1, HasMin: true, MaxValue: 9223372036854775807, HasMax: true,
				Cache: 1, HasCache: true,
			},
			want: "CREATE SEQUENCE \"Sales\".\"order_seq\"\n  AS numeric\n  START WITH 1\n  INCREMENT BY 1\n  MINVALUE 1\n  MAXVALUE 9223372036854775807\n  CACHE 1\n  NO CYCLE;\n",
		},
		{
			name: "postgres 循环序列",
			opts: sequenceOptions{
				Dialect: config.ProfilePostgres, Schema: "sales", Name: "seq_cycle", DataType: "integer",
				Start: -5, HasStart: true, Increment: -2, HasIncr: true,
				MinValue: -10, HasMin: true, MaxValue: 10, HasMax: true,
				Cache: 3, HasCache: true, Cycle: true,
			},
			want: "CREATE SEQUENCE \"sales\".\"seq_cycle\"\n  AS integer\n  START WITH -5\n  INCREMENT BY -2\n  MINVALUE -10\n  MAXVALUE 10\n  CACHE 3\n  CYCLE;\n",
		},
		{
			// 名字里带引号字符要按各家的转义翻倍，否则拼出来的语句指不到那个对象。
			name: "标识符转义",
			opts: sequenceOptions{
				Dialect: config.ProfileMSSQL, Schema: "a]b", Name: "c]d", DataType: "bigint",
			},
			want: "CREATE SEQUENCE [a]]b].[c]]d]\n  AS bigint\n  NO CYCLE;\n",
		},
		{
			name: "没有 Schema 就只写名字",
			opts: sequenceOptions{
				Dialect: config.ProfilePostgres, Name: "solo", DataType: "bigint", Cycle: true,
			},
			want: "CREATE SEQUENCE \"solo\"\n  AS bigint\n  CYCLE;\n",
		},
		{
			// 数据类型那一格读不到 ⇒ 整条 AS 省略，而不是写成 "AS "（那是一句语法错）。
			name: "数据类型为空",
			opts: sequenceOptions{Dialect: config.ProfilePostgres, Schema: "sales", Name: "s", DataType: "  "},
			want: "CREATE SEQUENCE \"sales\".\"s\"\n  NO CYCLE;\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := createSequenceDDL(tc.opts); got != tc.want {
				t.Fatalf("拼出的 DDL =\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}

// TestMSSQLSequenceSourceQueryCastsVariantColumns 钉那条目录查询的两处形状：
// `sys.sequences` 的数值列是 sql_variant（不 CAST 就扫不进 int64），`bit` 两列各家
// 返回形状不一致（CAST 成 int 把这一层依赖去掉）；三张目录都按树上的库名限定。
func TestMSSQLSequenceSourceQueryCastsVariantColumns(t *testing.T) {
	query := mssqlSequenceSourceSQL("HIS]Main")
	for _, fragment := range []string{
		"[HIS]]Main].sys.sequences",
		"[HIS]]Main].sys.schemas",
		"[HIS]]Main].sys.types",
		"CAST(s.start_value AS bigint)",
		"CAST(s.increment AS bigint)",
		"CAST(s.minimum_value AS bigint)",
		"CAST(s.maximum_value AS bigint)",
		"CAST(s.cache_value AS bigint)",
		"CAST(s.is_cyclic AS int)",
		"CAST(s.is_cached AS int)",
		"WHERE sc.name = @p1 AND s.name = @p2",
	} {
		if !strings.Contains(query, fragment) {
			t.Fatalf("查询缺 %q:\n%s", fragment, query)
		}
	}
	// 不能退成"按 object_id 问"——树上的序列节点没有带 id 的那一格可用（§6.21.2 的可得性），
	// 而按名字问正是这条通路本来的口径。
	if strings.Contains(query, "OBJECT_DEFINITION") {
		t.Fatalf("序列不该走 OBJECT_DEFINITION:\n%s", query)
	}
}

// TestLoadSchemaSourceSequenceDispatchesByDialect 测**动作层**：Oracle 交回目录里的原文，
// MSSQL 与 PG 交回拼出来的 CREATE SEQUENCE。三条都断**整句文本**，因为它们同时钉
// "第几列扫进哪一格"——PG 那条 SELECT 里 `seqmax` 排在 `seqmin` 之前，扫反了两家都不会
// 报错，界面上是一句看着完全合理的 DDL（只有整句比对抓得住）。
func TestLoadSchemaSourceSequenceDispatchesByDialect(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name      string
		profile   *config.ConnectionProfile
		node      *SchemaNode
		columns   []string
		row       []driver.Value
		contains  []string
		args      []driver.Value
		wantText  string
		cacheInfo *ServerInfo
	}{
		{
			name:    "mssql 从参数列拼出 CREATE SEQUENCE",
			profile: &config.ConnectionProfile{Type: config.ProfileMSSQL, Name: "m1"},
			node:    &SchemaNode{Name: "order_seq", Kind: SchemaSequence, Schema: "sales", Database: "sales", Payload: "sales"},
			columns: []string{"type", "start", "incr", "min", "max", "cache", "cyclic", "cached"},
			// 下界有值、上界为 NULL：同一句里既有"拼出去的 MINVALUE"又有"省略掉的 MAXVALUE"，
			// 把第 4/5 列扫反了立刻对不上（两格都 NULL 时换序是看不出来的）。
			row: []driver.Value{"bigint", int64(100), int64(5), int64(1), nil, int64(20), int64(1), int64(1)},
			contains: []string{
				"FROM [sales].sys.sequences",
				"INNER JOIN [sales].sys.types",
			},
			args: []driver.Value{"sales", "order_seq"},
			wantText: "CREATE SEQUENCE [sales].[order_seq]\n  AS bigint\n  START WITH 100\n  INCREMENT BY 5\n" +
				"  MINVALUE 1\n  CACHE 20\n  CYCLE;\n",
		},
		{
			// `is_cached = 0` 与"这一格没读到"在交回的文本上必须不同：前者写 `NO CACHE`。
			// 不缓存时 cache_value 就是 NULL，所以这一条同时钉"NULL 不许写成 CACHE 0"。
			name:     "mssql 明确不缓存",
			profile:  &config.ConnectionProfile{Type: config.ProfileMSSQL, Name: "m2"},
			node:     &SchemaNode{Name: "s2", Kind: SchemaSequence, Schema: "dbo", Database: "sales", Payload: "sales"},
			columns:  []string{"type", "start", "incr", "min", "max", "cache", "cyclic", "cached"},
			row:      []driver.Value{"int", int64(1), int64(1), nil, nil, nil, int64(0), int64(0)},
			args:     []driver.Value{"dbo", "s2"},
			wantText: "CREATE SEQUENCE [dbo].[s2]\n  AS int\n  START WITH 1\n  INCREMENT BY 1\n  NO CACHE\n  NO CYCLE;\n",
		},
		{
			// Oracle 走通用那条 GET_DDL：这一条钉的是**三个绑定参数**，
			// 第一个必须是 'SEQUENCE'（缺档位会落进 default 变成 TABLE，读到一张同名表）。
			name:    "oracle 用 SEQUENCE 而不是 TABLE",
			profile: &config.ConnectionProfile{Type: config.ProfileOracle, Name: "o1"},
			node:    &SchemaNode{Name: "ORDER_SEQ", Kind: SchemaSequence, Schema: "SCOTT", Payload: "SCOTT"},
			columns: []string{"ddl"},
			row: []driver.Value{
				"CREATE SEQUENCE \"SCOTT\".\"ORDER_SEQ\" START WITH 1 INCREMENT BY 1 NOCACHE NOCYCLE\n",
			},
			contains: []string{"DBMS_METADATA.GET_DDL(:1, :2, :3)"},
			args:     []driver.Value{"SEQUENCE", "ORDER_SEQ", "SCOTT"},
		},
		{
			name:    "postgres 从 pg_sequence 拼出 CREATE SEQUENCE",
			profile: &config.ConnectionProfile{Type: config.ProfilePostgres, Name: "p1"},
			node:    &SchemaNode{Name: "order_seq", Kind: SchemaSequence, Schema: "sales", Payload: "sales"},
			columns: []string{"typ", "start", "incr", "max", "min", "cache", "cycle"},
			// max 与 min 刻意填两个互相差得远的数：扫描顺序写反时整句立刻对不上。
			row:      []driver.Value{"bigint", int64(7), int64(3), int64(999), int64(-999), int64(2), true},
			contains: []string{"FROM pg_sequence q", "format_type(q.seqtypid, NULL)", "WHERE n.nspname = $1 AND c.relname = $2"},
			args:     []driver.Value{"sales", "order_seq"},
			wantText: "CREATE SEQUENCE \"sales\".\"order_seq\"\n  AS bigint\n  START WITH 7\n  INCREMENT BY 3\n" +
				"  MINVALUE -999\n  MAXVALUE 999\n  CACHE 2\n  CYCLE;\n",
			// pg_sequence 是 10 才有的目录：预先塞一个"已知 15"，让这一条只测拼法、
			// 不掺进探测（探测那一格由 TestServerInfoOnConnUsesCacheThenProbes 钉）。
			cacheInfo: &ServerInfo{Family: config.ProfilePostgres, Major: 15},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			drv, driverName := openMetadataDriver(t, tc.columns, tc.row)
			local := newTestView()
			if tc.cacheInfo != nil {
				local.serverInfos = map[string]ServerInfo{serverInfoCacheKey(tc.profile): *tc.cacheInfo}
			}
			got, err := local.loadSchemaSource(ctx, tc.node, tc.profile, "", driverName, "")
			if err != nil {
				t.Fatalf("loadSchemaSource: %v", err)
			}
			call := lastCall(t, drv)
			for _, fragment := range tc.contains {
				if !strings.Contains(call.query, fragment) {
					t.Fatalf("%s 序列查询缺 %q:\n%s", tc.name, fragment, call.query)
				}
			}
			if len(tc.args) > 0 && !reflect.DeepEqual(call.args, tc.args) {
				t.Fatalf("%s 绑定参数 = %v, want %v", tc.name, call.args, tc.args)
			}
			if tc.wantText != "" && got != tc.wantText {
				t.Fatalf("%s 交回的正文 =\n%s\nwant\n%s", tc.name, got, tc.wantText)
			}
			if strings.TrimSpace(got) == "" {
				t.Fatalf("%s 返回空源码", tc.name)
			}
		})
	}
}

// TestLoadSchemaSourceSequenceMySQLSendsNoQuery：MySQL 没有序列对象（§6.21.26 连目录都不画）。
// 这一条钉的是"明确拒绝 + **一条 SQL 都不发**"——退到通用兜底会发出 `SHOW CREATE TABLE`，
// 名字撞上某张表时读到的就是那张表的结构。
func TestLoadSchemaSourceSequenceMySQLSendsNoQuery(t *testing.T) {
	v := newTestView()
	drv, driverName := openMetadataDriver(t, []string{"Create Table"}, []driver.Value{"CREATE TABLE order_seq (id int)"})
	profile := &config.ConnectionProfile{Type: config.ProfileMySQL, Name: "my1"}
	node := &SchemaNode{Name: "order_seq", Kind: SchemaSequence, Database: "sales", Payload: "sales"}
	_, err := v.loadSchemaSource(context.Background(), node, profile, "", driverName, "")
	if err == nil || !strings.Contains(err.Error(), "没有序列对象") {
		t.Fatalf("err = %v, want 明说 MySQL 没有序列对象", err)
	}
	if calls := drv.recorded(); len(calls) != 0 {
		t.Fatalf("MySQL 的序列源码仍发出了 %d 条查询: %v", len(calls), calls)
	}
}

// TestLoadSchemaSourceSequenceRespectsCapabilityTable：PG 10 以下没有 `pg_sequence`。
// 这一条同时钉两件事：① 能力表说做不到就**一条查询都不发**（与 §6.21.27 的声明式分区同口径）；
// ② 版本是**从缓存读的**——缓存里已经有结论时不许再探一次（真发了探测查询，calls 就不是 0 了）。
func TestLoadSchemaSourceSequenceRespectsCapabilityTable(t *testing.T) {
	v := newTestView()
	drv, driverName := openMetadataDriver(t, []string{"typ"}, []driver.Value{"bigint"})
	profile := &config.ConnectionProfile{Type: config.ProfilePostgres, Name: "p9"}
	v.serverInfos = map[string]ServerInfo{serverInfoCacheKey(profile): {Family: config.ProfilePostgres, Major: 9}}
	node := &SchemaNode{Name: "order_seq", Kind: SchemaSequence, Schema: "sales", Payload: "sales"}
	_, err := v.loadSchemaSource(context.Background(), node, profile, "", driverName, "")
	if err == nil || !strings.Contains(err.Error(), "pg_sequence") {
		t.Fatalf("err = %v, want 说这一档读不出（pg_sequence 是 10 才有）", err)
	}
	if calls := drv.recorded(); len(calls) != 0 {
		t.Fatalf("低版本的序列源码仍发出了 %d 条查询: %v", len(calls), calls)
	}
	// 10 与"未知"都必须放行（未知档按拍板 ② 取现状，不因为探不到就少给东西）。
	if !capabilityFor(ServerInfo{Family: config.ProfilePostgres, Major: 10}, capSequenceSource) {
		t.Fatal("PG 10 应当有 pg_sequence")
	}
	if !capabilityFor(ServerInfo{Family: config.ProfilePostgres}, capSequenceSource) {
		t.Fatal("版本未知时不该因为没探到就少给东西")
	}
}

// TestServerInfoOnConnUsesCacheThenProbes 钉那条"只能用手上这条连接"的通路：
// 缓存里有结论 ⇒ 一条查询都不发；没探过 ⇒ 在**同一条连接**上探一次并把结论写回缓存。
// 走错成 `ensureServerInfo` 的形状是"每次都多一条往返"，而在线上的症状是
// **点序列的查看源码之后界面卡住**（池被 SetMaxOpenConns(1) 占满，第二条连接永远等不到）。
func TestServerInfoOnConnUsesCacheThenProbes(t *testing.T) {
	ctx := context.Background()
	profile := &config.ConnectionProfile{Type: config.ProfilePostgres, Name: "p15"}

	// ① 缓存命中：不探测。
	cached := newTestView()
	cached.serverInfos = map[string]ServerInfo{serverInfoCacheKey(profile): {Family: config.ProfilePostgres, Major: 15}}
	drv1, name1 := openMetadataDriver(t, []string{"v"}, []driver.Value{"150003"})
	db1, err := sql.Open(name1, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db1.Close()
	conn1, err := db1.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn1.Close()
	if got := cached.serverInfoOnConn(ctx, conn1, profile); got.Major != 15 {
		t.Fatalf("缓存命中却读到 major=%d", got.Major)
	}
	if calls := drv1.recorded(); len(calls) != 0 {
		t.Fatalf("缓存命中仍探测了 %d 次: %v", len(calls), calls)
	}

	// ② 没探过：在手上这条连接探一次，结论写回缓存。
	fresh := newTestView()
	drv2, name2 := openMetadataDriver(t, []string{"v"}, []driver.Value{"90603"})
	db2, err := sql.Open(name2, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	conn2, err := db2.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn2.Close()
	got := fresh.serverInfoOnConn(ctx, conn2, profile)
	if got.Major != 9 || got.Family != config.ProfilePostgres {
		t.Fatalf("探测结果 = %+v, want postgres 9", got)
	}
	calls := drv2.recorded()
	if len(calls) != 1 || !strings.Contains(calls[0].query, "server_version_num") {
		t.Fatalf("探测查询 = %v, want 一条 SHOW server_version_num", calls)
	}
	if seeded := fresh.serverInfo(profile); seeded.Major != 9 {
		t.Fatalf("结论没写回缓存：%+v", seeded)
	}
}

// TestSequenceMenuCarriesSourceAction 钉菜单层：序列与触发器同形（三项、源码在末项），
// 四个叶子邻居仍然只有两项。
func TestSequenceMenuCarriesSourceAction(t *testing.T) {
	t.Cleanup(func() { config.SetProfiles(nil) })
	config.SetProfiles(nil)
	v := newTestView()
	for _, tc := range []struct {
		kind SchemaKind
		want []string
	}{
		{SchemaSequence, []string{"复制名称", "查看详情", "查看源码"}},
		{SchemaPartition, []string{"复制名称", "查看详情"}},
		{SchemaConstraint, []string{"复制名称", "查看详情"}},
	} {
		v.schemaMenuNode = &SchemaNode{Kind: tc.kind}
		items := v.schemaMenuItems()
		got := make([]string, len(items))
		for i, item := range items {
			got[i] = item.label
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("kind %d 菜单 = %v, want %v", tc.kind, got, tc.want)
		}
	}
	// 末项必须是 source 这个动作：标签对、动作错的话只有真点下去的那条闸门抓得住，
	// 这里先把它钉在数据层（两张菜单表都只比标签）。
	v.schemaMenuNode = &SchemaNode{Kind: SchemaSequence}
	items := v.schemaMenuItems()
	if len(items) == 0 || items[len(items)-1].action != "source" {
		t.Fatalf("序列菜单末项不是查看源码：%+v", items)
	}
}

// TestSequenceMenuSourceItemClick 用真 input.Router 跨帧点序列菜单的第三项。
// 落点按 `layoutSchemaMenu` 的真实行高 30dp 算（§6.21.30 那条自纠：17dp 会点到第二项，
// 症状与"这一格没登记命中区"逐字节相同），并照那条教训断「详情弹窗没开」。
func TestSequenceMenuSourceItemClick(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)
	// 端口 1：真被拨到也立刻拒绝，测试不会挂在连接上。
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

	sequence := &SchemaNode{Name: "order_seq", Kind: SchemaSequence, NodeType: "sequence",
		Connection: "测试连接", Database: "DB", Schema: "sales", Payload: "sales"}
	category := &SchemaNode{
		Name: "序列", Kind: SchemaFolder, NodeType: "sequences", Loaded: true, Expanded: true,
		Connection: "测试连接", Database: "DB", Schema: "sales", Payload: "sales",
		Count: 1, Desc: schemaDescOnline, Children: []*SchemaNode{sequence},
	}
	schema := &SchemaNode{Name: "sales", Kind: SchemaFolder, NodeType: "schema", Loaded: true, Expanded: true,
		Connection: "测试连接", Database: "DB", Payload: "sales", Children: []*SchemaNode{category}}
	db := &SchemaNode{Name: "DB", Kind: SchemaFolder, NodeType: "database", Loaded: true, Expanded: true,
		Connection: "测试连接", Children: []*SchemaNode{schema}}
	conn := &SchemaNode{Name: "测试连接", Kind: SchemaFolder, NodeType: "connection", Connection: "测试连接",
		Loaded: true, Expanded: true, Children: []*SchemaNode{db}}
	v.schemaRoot = &SchemaNode{Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true, Children: []*SchemaNode{conn}}
	v.loading = map[string]bool{}
	frame()

	path := ""
	for _, row := range v.schemaRows {
		if row.node == sequence {
			path = row.path
			break
		}
	}
	if path == "" {
		t.Fatalf("序列节点没有出现在行表里：%v", schemaPaths(v))
	}
	idx := -1
	for i, row := range v.schemaRows {
		if row.path == path {
			idx = i
			break
		}
	}
	rowH := v.schemaRowHeightAt(idx)
	rowTop := v.schemaListOriginY + v.schemaRowMenuY(path, gtx)
	clickPt := f32.Pt(24, float32(rowTop+rowH/2))
	r.Queue(
		pointer.Event{Kind: pointer.Move, PointerID: 7, Source: pointer.Mouse, Position: clickPt, Time: time.Second * 9},
		pointer.Event{Kind: pointer.Press, PointerID: 7, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: clickPt, Time: time.Second * 10},
		pointer.Event{Kind: pointer.Release, PointerID: 7, Source: pointer.Mouse, Position: clickPt, Time: time.Second*10 + time.Millisecond},
	)
	frame()
	if !v.schemaMenuOpen || v.schemaMenuNode != sequence {
		t.Fatalf("右键序列没开出菜单：open=%t node=%p", v.schemaMenuOpen, v.schemaMenuNode)
	}

	menuPt := f32.Pt(float32(v.schemaMenuX+20), float32(v.schemaMenuY+4+30*2+15))
	r.Queue(pointer.Event{Kind: pointer.Move, PointerID: 8, Source: pointer.Mouse, Position: menuPt, Time: time.Second * 20})
	frame()
	r.Queue(
		pointer.Event{Kind: pointer.Press, PointerID: 8, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: menuPt, Time: time.Second*20 + time.Millisecond},
		pointer.Event{Kind: pointer.Release, PointerID: 8, Source: pointer.Mouse, Position: menuPt, Time: time.Second*20 + 2*time.Millisecond},
	)
	frame()

	if v.schemaMenuOpen {
		t.Fatal("点了「查看源码」之后菜单没收起")
	}
	if v.schemaDetailOpen {
		t.Fatal("点到的是第二格「查看详情」：第三格的落点算错了")
	}
	if !strings.Contains(v.status, "源码") {
		t.Fatalf("状态 = %q, want 提到源码读取", v.status)
	}
}
