package sql_query

import (
	"context"
	"database/sql/driver"
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

// §6.21.15 ②能力表：版本串解析（四家各几格）＋能力表本身（三档：未知／低／够高）
// ＋两条装载器分档（PG 例程的 SQL 变体、PG 10 的过程不发查询）。

func TestParseServerMajorPerDialect(t *testing.T) {
	cases := []struct {
		name   string
		family config.ProfileType
		raw    string
		want   int
	}{
		{"MSSQL 数字", config.ProfileMSSQL, "16", 16},
		{"MSSQL 空串", config.ProfileMSSQL, "", 0},
		{"MSSQL 不是数字", config.ProfileMSSQL, "Microsoft SQL Server", 0},
		{"PG server_version_num", config.ProfilePostgres, "150003", 15},
		{"PG 9.x 的 num", config.ProfilePostgres, "90603", 9},
		{"PG 点分串", config.ProfilePostgres, "15.3", 15},
		{"PG 认不出", config.ProfilePostgres, "PostgreSQL 15devel", 0},
		{"MySQL 8", config.ProfileMySQL, "8.0.36", 8},
		{"MySQL 5.7 带后缀", config.ProfileMySQL, "5.7.44-log", 5},
		// **MariaDB 的前导兼容版本号**：拿第一段会读成 MySQL 5，实际是 10。
		{"MariaDB 兼容前缀", config.ProfileMySQL, "5.5.5-10.4.11-MariaDB", 10},
		{"MariaDB 直写", config.ProfileMySQL, "10.11.6-MariaDB-1:10.11.6+maria~ubu2204", 10},
		{"Oracle 19", config.ProfileOracle, "19.0.0.0.0", 19},
		{"Oracle 11g", config.ProfileOracle, "11.2.0.4.0", 11},
		{"未知引擎", config.ProfileType("db2"), "1.2.3", 0},
	}
	for _, tc := range cases {
		if got := parseServerMajor(tc.family, tc.raw); got != tc.want {
			t.Errorf("%s：parseServerMajor(%q) = %d, want %d", tc.name, tc.raw, got, tc.want)
		}
	}
}

// TestCapabilityTableByVersion 是这张表的判据本身。
// **未知（0）一律为真**是拍板 ②：探测不到时不该让一台正常的服务器凭空少东西。
func TestCapabilityTableByVersion(t *testing.T) {
	cases := []struct {
		family config.ProfileType
		major  int
		action string
		want   bool
	}{
		{config.ProfilePostgres, 0, capRoutineCategories, true},
		{config.ProfilePostgres, 9, capRoutineCategories, false},
		{config.ProfilePostgres, 10, capRoutineCategories, false},
		{config.ProfilePostgres, 11, capRoutineCategories, true},
		{config.ProfilePostgres, 15, capRoutineCategories, true},
		{config.ProfilePostgres, 13, capProcedureOutParams, false},
		{config.ProfilePostgres, 14, capProcedureOutParams, true},
		{config.ProfileMSSQL, 10, capLoadMore, false},
		{config.ProfileMSSQL, 11, capLoadMore, true},
		{config.ProfileOracle, 11, capLoadMore, false},
		{config.ProfileOracle, 12, capLoadMore, true},
		{config.ProfileMySQL, 5, capLoadMore, true},
		{config.ProfilePostgres, 10, capLoadMore, true},
		// 表里没写的动作按"能做"处理：不因为没写就少给东西。
		{config.ProfileMSSQL, 9, "some_future_action", true},
	}
	for _, tc := range cases {
		info := ServerInfo{Family: tc.family, Major: tc.major}
		if got := capabilityFor(info, tc.action); got != tc.want {
			t.Errorf("%s %d %s = %v, want %v", tc.family, tc.major, tc.action, got, tc.want)
		}
	}
}

// TestDetectServerInfoUsesDialectProbes：四家的探测语句各一条（Oracle 两条候补），
// 解析出来的大版本要落进 ServerInfo；全失败时 Major 保持 0（未知），不抛错。
func TestDetectServerInfoUsesDialectProbes(t *testing.T) {
	cases := []struct {
		family    config.ProfileType
		version   string
		wantMajor int
		wantQuery string
	}{
		{config.ProfileMSSQL, "16", 16, "SERVERPROPERTY('ProductMajorVersion')"},
		{config.ProfileMySQL, "8.0.36", 8, "SELECT VERSION()"},
		{config.ProfilePostgres, "150003", 15, "SHOW server_version_num"},
		{config.ProfileOracle, "19.0.0.0.0", 19, "v$instance"},
	}
	for _, tc := range cases {
		conn, rec := newPgScriptedFixture(t, []pgScriptedSet{{
			cols: []string{"version"},
			rows: [][]driver.Value{{tc.version}},
		}})
		info := detectServerInfo(context.Background(), conn, tc.family)
		if info.Family != tc.family || info.Major != tc.wantMajor {
			t.Fatalf("%s 探测 = %+v, want major %d", tc.family, info, tc.wantMajor)
		}
		seq := rec.sequence()
		if len(seq) == 0 || !strings.Contains(seq[0], tc.wantQuery) {
			t.Fatalf("%s 第一条探测语句 = %q, want 含 %q", tc.family, seq, tc.wantQuery)
		}
	}

	// 探测失败：驱动一条都不回（QueryRow 拿到 ErrNoRows）⇒ Major 0，且**不抛错**。
	conn, _ := newPgScriptedFixture(t, []pgScriptedSet{{cols: []string{"version"}}})
	if info := detectServerInfo(context.Background(), conn, config.ProfilePostgres); info.Major != 0 {
		t.Fatalf("无结果时的探测 = %+v, want major 0", info)
	}
	// Oracle 的候补：第一条（v$instance）失败要接着试第二条。
	conn2, rec2 := newPgScriptedFixture(t,
		[]pgScriptedSet{{cols: []string{"version"}}},
		[]pgScriptedSet{{cols: []string{"version"}, rows: [][]driver.Value{{"12.2.0.1.0"}}}},
	)
	info := detectServerInfo(context.Background(), conn2, config.ProfileOracle)
	if info.Major != 12 {
		t.Fatalf("Oracle 候补探测 = %+v, want major 12", info)
	}
	if seq := rec2.sequence(); len(seq) != 2 || !strings.Contains(seq[1], "product_component_version") {
		t.Fatalf("Oracle 候补没走到第二条：%q", seq)
	}
}

// TestLoadPostgresRoutinesSwitchesSQLByVersion 是这一批的**接线**：
// PG ≤10 换 proisagg/proiswindow（prokind 那列不存在，用它会 42703），PG 11+ 照旧；
// **PG 10 的「存储过程」连查询都不发**——那一档在 PG 10 上本来就是空的。
func TestLoadPostgresRoutinesSwitchesSQLByVersion(t *testing.T) {
	// 现代档：prokind。
	drv, db := openMetadataDB(t,
		[]string{"oid", "proname", "identity_args", "prokind"},
		[]driver.Value{int64(42), "refresh_orders", "integer", "f"})
	node := &SchemaNode{Name: "函数", NodeType: "functions", Schema: "app", Payload: "app"}
	if _, err := loadPostgresRoutinesFor(context.Background(), db, node, false, 15, schemaPage{}); err != nil {
		t.Fatal(err)
	}
	modern := lastCall(t, drv)
	if !strings.Contains(modern.query, "p.prokind IN ('f','a','w')") {
		t.Fatalf("PG 15 的函数查询没走 prokind：\n%s", modern.query)
	}
	if strings.Contains(modern.query, "proisagg") {
		t.Fatalf("PG 15 的查询不该出现 proisagg：\n%s", modern.query)
	}

	// 低版本档：proisagg/proiswindow，且**不选 prokind 列**（选了就是 42703）。
	drv9, db9 := openMetadataDB(t, []string{"oid", "proname", "identity_args", "kind"},
		[]driver.Value{int64(7), "calc", "integer", ""})
	if _, err := loadPostgresRoutinesFor(context.Background(), db9, node, false, 9, schemaPage{}); err != nil {
		t.Fatal(err)
	}
	legacy := lastCall(t, drv9)
	for _, want := range []string{"NOT p.proisagg", "NOT p.proiswindow"} {
		if !strings.Contains(legacy.query, want) {
			t.Fatalf("PG 9 的函数查询缺少 %q：\n%s", want, legacy.query)
		}
	}
	if strings.Contains(legacy.query, "p.prokind") {
		t.Fatalf("PG 9 的查询不该碰 prokind（那列不存在）：\n%s", legacy.query)
	}

	// PG 10 的过程：零查询 + 空列表。
	drvProc, dbProc := openMetadataDB(t, []string{"cnt"}, []driver.Value{int64(0)})
	children, err := loadPostgresRoutinesFor(context.Background(), dbProc,
		&SchemaNode{Name: "存储过程", NodeType: "procedures", Schema: "app"}, true, 10, schemaPage{})
	if err != nil {
		t.Fatal(err)
	}
	if len(children) != 0 {
		t.Fatalf("PG 10 的过程列表 = %d 条, want 0", len(children))
	}
	if calls := drvProc.recorded(); len(calls) != 0 {
		t.Fatalf("PG 10 查过程不该发查询，实发 %d 条：%+v", len(calls), calls)
	}

	// 未知版本（0）走现代档：探测不到不该改变今天的行为。
	drvUnknown, dbUnknown := openMetadataDB(t,
		[]string{"oid", "proname", "identity_args", "prokind"},
		[]driver.Value{int64(1), "f1", "", "f"})
	if _, err := loadPostgresRoutinesFor(context.Background(), dbUnknown, node, false, 0, schemaPage{}); err != nil {
		t.Fatal(err)
	}
	if got := lastCall(t, drvUnknown); !strings.Contains(got.query, "p.prokind") {
		t.Fatalf("未知版本应走现代档：\n%s", got.query)
	}
}

// TestEnsureServerInfoCachesPerProfile：探测结果按资产缓存，第二次展开不再探测；
// 没探过的资产读出来是「未知档」（0），不是猜一个。
func TestEnsureServerInfoCachesPerProfile(t *testing.T) {
	drv, db := openMetadataDB(t, []string{"version"}, []driver.Value{"150003"})
	v := newTestView()
	profile := &config.ConnectionProfile{Type: config.ProfilePostgres, Name: "pg1"}
	v.ensureServerInfo(context.Background(), db, profile)
	v.ensureServerInfo(context.Background(), db, profile)
	if calls := drv.recorded(); len(calls) != 1 {
		t.Fatalf("同一资产探测了 %d 次，want 1（第二次应当命中缓存）：%+v", len(calls), calls)
	}
	if got := v.serverMajorFor(profile); got != 15 {
		t.Fatalf("缓存里的版本 = %d, want 15", got)
	}
	if !strings.Contains(drv.recorded()[0].query, "server_version_num") {
		t.Fatalf("探测语句 = %q", drv.recorded()[0].query)
	}
	other := &config.ConnectionProfile{Type: config.ProfilePostgres, Name: "pg2"}
	if got := v.serverMajorFor(other); got != 0 {
		t.Fatalf("没探过的资产 = %d, want 0（未知档）", got)
	}
}
