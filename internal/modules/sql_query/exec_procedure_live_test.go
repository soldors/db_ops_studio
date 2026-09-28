package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// 实机闸门：真的连上一台数据库，建一个探针存储过程、用弹窗同一条代码路径执行、核对
// 输出参数的回读，然后把它删掉。§10.3 的三方言验收就落在这三个用例上。
//
// 默认全部跳过。DBOPS_LIVE 既是开关也是白名单："1"/"all" 放行所有方言，逗号列表
// （例如 DBOPS_LIVE=mssql,mysql）只放行点到的那几种 —— 用例会在库里 CREATE/DROP 过程，
// 不希望被写的方言就别列进来。
//
//	DBOPS_LIVE_PROFILE   按名字挑连接配置，不填则用该方言的第一个配置
//	DBOPS_LIVE_DATABASE  覆盖探针落点（MSSQL 默认 tempdb，Oracle 默认登录用户的 schema，
//	                     MySQL 默认取配置里的数据库）
//
// 运行：DBOPS_LIVE=all go test ./internal/modules/sql_query -run TestLive -count=1 -v

const liveTimeout = 20 * time.Second

func liveDialectEnabled(kind config.ProfileType) bool {
	enabled := strings.TrimSpace(os.Getenv("DBOPS_LIVE"))
	if enabled == "" {
		return false
	}
	if enabled == "1" || enabled == "*" || strings.EqualFold(enabled, "all") {
		return true
	}
	for _, item := range strings.Split(enabled, ",") {
		if strings.EqualFold(strings.TrimSpace(item), string(kind)) {
			return true
		}
	}
	return false
}

func liveProfile(t *testing.T, kind config.ProfileType) *config.ConnectionProfile {
	t.Helper()
	if !liveDialectEnabled(kind) {
		t.Skipf("实机用例：DBOPS_LIVE=%q 没有点名 %s", os.Getenv("DBOPS_LIVE"), kind)
	}
	want := strings.TrimSpace(os.Getenv("DBOPS_LIVE_PROFILE"))
	for _, p := range config.LoadProfiles() {
		if p.Type != kind || (want != "" && p.Name != want) {
			continue
		}
		profile := p
		t.Logf("使用连接 %s（%s:%d）", profile.Name, profile.Host, profile.Port)
		return &profile
	}
	if want != "" {
		t.Fatalf("配置里没有名为 %q 的 %s 连接", want, kind)
	}
	t.Fatalf("配置里没有 %s 连接，§10.3 的这一路验不了：先在设置的连接管理里建一个，"+
		"或者把 DBOPS_LIVE 收成只点名要跑的方言（例如 DBOPS_LIVE=mssql）", kind)
	return nil
}

// liveDatabase 决定探针建在哪里。MSSQL 一律优先 tempdb（实例自管的暂存库，不碰用户数据）；
// 另外两家没有这样的公共落点，只能由配置或环境变量指定。
func liveDatabase(t *testing.T, profile *config.ConnectionProfile, kind config.ProfileType) string {
	t.Helper()
	if v := strings.TrimSpace(os.Getenv("DBOPS_LIVE_DATABASE")); v != "" {
		return v
	}
	switch kind {
	case config.ProfileMSSQL:
		return "tempdb"
	case config.ProfileOracle:
		return strings.ToUpper(strings.TrimSpace(profile.User))
	case config.ProfileMySQL:
		if v := strings.TrimSpace(profile.Database); v != "" {
			return v
		}
	case config.ProfilePostgres:
		// PG 的连接**即定库**（一个连接只在一个库内，SET 换不了），所以探针落点只能是
		// 这个资产自己连的那个库；schema 固定 public（探针节点在 liveProbeNode 里给）。
		if v := strings.TrimSpace(profile.Database); v != "" {
			return v
		}
	}
	t.Fatalf("%s 没有可用的探针落点：用 DBOPS_LIVE_DATABASE 指定一个可写的库/schema", kind)
	return ""
}

// liveDial 按生产路径开一条专用连接并切库；返回的 driver/dsn 另供 runProcedureCall 使用，
// 那条连接走的正是弹窗自己那一份。
func liveDial(t *testing.T, profile *config.ConnectionProfile, database string) (string, string, *sql.Conn) {
	t.Helper()
	driver, dsn, err := NewView().buildDSN(profile)
	if err != nil {
		t.Fatalf("buildDSN: %v", err)
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	conn, err := db.Conn(ctx)
	if err != nil {
		cancel()
		db.Close()
		t.Fatalf("连接 %s 失败: %v", profile.Name, err)
	}
	t.Cleanup(func() {
		conn.Close()
		db.Close()
		cancel()
	})
	if err := prepareSchemaActionTarget(ctx, conn, profile, database); err != nil {
		t.Fatalf("切到 %s: %v", database, err)
	}
	return driver, dsn, conn
}

func liveExec(t *testing.T, conn *sql.Conn, statement string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	defer cancel()
	if _, err := conn.ExecContext(ctx, statement); err != nil {
		t.Fatalf("执行失败: %v\n%s", err, statement)
	}
}

// liveProbe 先试着删掉同名残渣再建，因此上一次被打断留下的探针也会在下次运行收掉；
// 开头的这一次删是允许失败的（Oracle 没有 DROP … IF EXISTS）。create/drop 里的 %s
// 填的是加好引号的调用目标，和界面上执行出去的那个字符串是同一份。
func liveProbe(t *testing.T, conn *sql.Conn, object, create, drop string) {
	t.Helper()
	t.Logf("创建/删除探针对象 %s（用例结束即删）", object)
	func() {
		ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
		defer cancel()
		_, _ = conn.ExecContext(ctx, fmt.Sprintf(drop, object))
	}()
	liveExec(t, conn, fmt.Sprintf(create, object))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
		defer cancel()
		if _, err := conn.ExecContext(ctx, fmt.Sprintf(drop, object)); err != nil {
			t.Errorf("删除探针 %s 失败: %v", object, err)
		}
	})
}

func liveProbeNode(kind config.ProfileType, database, name string) *SchemaNode {
	switch kind {
	case config.ProfileOracle:
		return &SchemaNode{Name: strings.ToUpper(name), Kind: SchemaProcedure, Database: database, Schema: database, Payload: database}
	case config.ProfileMySQL:
		return &SchemaNode{Name: name, Kind: SchemaProcedure, Database: database, Schema: database}
	case config.ProfilePostgres:
		// PG 的"作用域"是 schema：探针一律建在 public 下（本探针只建只删自己那两个名字）。
		// ObjectID 留 0 ⇒ 目录读取走「schema+名字」那条定位（重载会报错而不是乱挑）。
		return &SchemaNode{Name: name, Kind: SchemaProcedure, Database: database, Schema: "public", RoutineName: name}
	default:
		return &SchemaNode{Name: name, Kind: SchemaProcedure, Database: database, Schema: "dbo"}
	}
}

// liveParams 用 "名字 / 类型 / 方向 / 值" 四元组搭一行参数，省掉结构体字面量的噪音。
func liveParams(spec ...[4]string) []*execProcParam {
	params := make([]*execProcParam, 0, len(spec))
	for _, s := range spec {
		params = append(params, &execProcParam{
			Name:      s[0],
			Type:      s[1],
			BaseType:  strings.ToLower(strings.SplitN(s[1], "(", 2)[0]),
			Direction: procDirectionOfLabel(s[2]),
			Value:     s[3],
		})
	}
	return params
}

func columnNames(rs ResultSet) []string {
	names := make([]string, 0, len(rs.Columns))
	for _, c := range rs.Columns {
		names = append(names, c.Name)
	}
	return names
}

func liveOutValue(t *testing.T, rs ResultSet, name string) string {
	t.Helper()
	if len(rs.Columns) != 2 || rs.Columns[0].Name != "参数" || rs.Columns[1].Name != "值" {
		t.Fatalf("OUT 表形状不对：%v", columnNames(rs))
	}
	for _, row := range rs.Rows {
		if len(row) == 2 && row[0] == name {
			return row[1]
		}
	}
	t.Fatalf("OUT 表里没有 %s，实际=%v", name, rs.Rows)
	return ""
}

// liveProcedureCase 是一份跨方言共用的用例定义。
type liveProcedureCase struct {
	proc  string
	calls []*execProcParam
	// create/drop 由各方言自己拼（引号与 DDL 语法差得太远），object 在跑之前填好。
	create string
	drop   string
	// want 里给了期望值的逐字相等；留空只要求「有值回来、不是 NULL」。
	want map[string]string
	// again/againWant 是同一个过程上的第二次调用（探针只在本子测试里存在，换个子测试
	// 就已经被删掉了），用来覆盖「空值→NULL」和「带数字」两条字面量路径。
	again     []*execProcParam
	againWant map[string]string
	// resultCols/resultRows 是过程自己 SELECT 出来的行集应有的形状。
	resultCols int
	resultRows int
}

// liveRunCases 逐个建过程、执行、核对 OUT 回读与目录形参。
func liveRunCases(t *testing.T, kind config.ProfileType, profile *config.ConnectionProfile, database, driver, dsn string, conn *sql.Conn, cases []liveProcedureCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.proc, func(t *testing.T) {
			node := liveProbeNode(kind, database, tc.proc)
			object := execProcObjectName(node, profile)
			liveProbe(t, conn, object, tc.create, tc.drop)

			liveRunCall(t, profile, driver, dsn, database,
				execProcedureCall{Profile: profile, Object: object, Params: tc.calls}, tc.want, tc.resultCols, tc.resultRows)
			if tc.again != nil {
				liveRunCall(t, profile, driver, dsn, database,
					execProcedureCall{Profile: profile, Object: object, Params: tc.again}, tc.againWant, 0, 0)
			}
			liveCheckCatalog(t, conn, kind, database, tc.proc, tc.calls)
		})
	}
}

// liveRunCall 走弹窗那一条执行路径（runProcedureCall），核对回读表与主结果的形状。
func liveRunCall(t *testing.T, profile *config.ConnectionProfile, driver, dsn, database string, call execProcedureCall, want map[string]string, resultCols, resultRows int) {
	t.Helper()
	script, err := call.script()
	if err != nil {
		t.Fatalf("script: %v", err)
	}
	t.Logf("生成的脚本：\n%s", script)

	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	defer cancel()
	outcome, err := runProcedureCall(ctx, driver, dsn, profile, database, call, 1000)
	if err != nil {
		t.Fatalf("runProcedureCall: %v", err)
	}
	if len(outcome.Out.Rows) != len(want) {
		t.Errorf("OUT 行数 = %d, want %d（%v）", len(outcome.Out.Rows), len(want), outcome.Out.Rows)
	}
	for name, expected := range want {
		got := liveOutValue(t, outcome.Out, name)
		t.Logf("OUT %s = %q", name, got)
		if expected != "" && got != expected {
			t.Errorf("OUT %s = %q, want %q", name, got, expected)
		}
		if got == "" || got == "NULL" {
			t.Errorf("OUT %s 没有回读值：%q", name, got)
		}
	}
	if resultCols > 0 {
		if len(outcome.Result.Columns) != resultCols {
			t.Fatalf("主结果集列数 = %d %v, want %d（过程自己的 SELECT 被当成 OUT 表了？）",
				len(outcome.Result.Columns), columnNames(outcome.Result), resultCols)
		}
		if len(outcome.Result.Rows) < resultRows {
			t.Errorf("主结果集行数 = %d, want >= %d", len(outcome.Result.Rows), resultRows)
		}
	} else if len(outcome.Result.Columns) > 0 {
		t.Errorf("不该有主结果集，实际=%v %v", columnNames(outcome.Result), outcome.Result.Rows)
	}
	t.Logf("主结果集：列=%v 行=%d", columnNames(outcome.Result), len(outcome.Result.Rows))
}

// liveCheckCatalog 把目录读出来的形参定义和过程定义对一遍：方向读错，界面就会把 IN
// 当 OUT 传，或者反过来把用户填的值丢掉。这一步也是「弹窗能不能自动列出参数」的前提。
func liveCheckCatalog(t *testing.T, conn *sql.Conn, kind config.ProfileType, database, procName string, calls []*execProcParam) {
	t.Helper()
	node := liveProbeNode(kind, database, procName)
	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	defer cancel()
	metas, err := readProcedureParameters(ctx, conn, kind, node, database)
	if err != nil {
		t.Fatalf("读目录形参: %v", err)
	}
	if len(metas) != len(calls) {
		t.Fatalf("目录形参行数 = %d, want %d（%+v）", len(metas), len(calls), metas)
	}
	for i, meta := range metas {
		want := calls[i]
		t.Logf("目录形参 %d: %s %s %s", i, meta.Name, meta.Type, procParamDirectionLabel(meta.Direction))
		if !strings.EqualFold(meta.Name, strings.TrimSpace(want.Name)) {
			t.Errorf("形参 %d 名字 = %q, want %q", i, meta.Name, want.Name)
		}
		if meta.Direction != want.Direction {
			t.Errorf("形参 %d(%s) 方向 = %s, want %s", i, meta.Name,
				procParamDirectionLabel(meta.Direction), procParamDirectionLabel(want.Direction))
		}
	}
}

// TestLiveMSSQLProcedureRoundTrip 覆盖 §10.3 的 MSSQL 部分：批次末尾那条回读 SELECT
// 确实能拿到值、过程自带行集时主结果与 OUT 不互相认错、OUTPUT 形参带着初值进过程、
// 目录里的形参方向读得对。
func TestLiveMSSQLProcedureRoundTrip(t *testing.T) {
	const kind = config.ProfileMSSQL
	profile := liveProfile(t, kind)
	database := liveDatabase(t, profile, kind)
	driver, dsn, conn := liveDial(t, profile, database)

	create := func(body string) string {
		return "CREATE OR ALTER PROCEDURE %s" + body
	}
	cases := []liveProcedureCase{
		{
			proc: "zz_qds_probe_quiet",
			create: create(`
	@id int,
	@cnt int output,
	@note nvarchar(50) output
AS
BEGIN
	SET NOCOUNT ON;
	SELECT @cnt = COUNT(*) FROM sys.columns;
	SET @note = N'回写''中文';
END`),
			drop:  "DROP PROCEDURE IF EXISTS %s",
			calls: liveParams([4]string{"id", "int", "IN", "7"}, [4]string{"cnt", "int", "OUT", ""}, [4]string{"note", "nvarchar(50)", "OUT", ""}),
			want:  map[string]string{"cnt": "", "note": "回写'中文"},
		},
		{
			proc: "zz_qds_probe_noisy",
			create: create(`
	@kind varchar(10),
	@cnt int output,
	@tag varchar(20) output
AS
BEGIN
	SET NOCOUNT OFF;
	SELECT name, type_desc FROM sys.objects WHERE object_id = @@PROCID;
	SELECT TOP 3 name FROM sys.columns;
	SELECT @cnt = COUNT(*) FROM sys.objects;
	SET @tag = @kind + '-ok';
END`),
			drop:       "DROP PROCEDURE IF EXISTS %s",
			calls:      liveParams([4]string{"kind", "varchar(10)", "IN", "abc"}, [4]string{"cnt", "int", "OUT", ""}, [4]string{"tag", "varchar(20)", "OUT", ""}),
			want:       map[string]string{"cnt": "", "tag": "abc-ok"},
			resultCols: 2,
			resultRows: 1,
		},
		{
			// T-SQL 的 OUTPUT 是双向的：目录里只有 OUT 一档，但界面上填的初值必须跟着
			// 进过程，否则用户看到 21、过程里读到 NULL。
			proc: "zz_qds_probe_inout",
			create: create(`
	@io int output
AS
BEGIN
	SET NOCOUNT ON;
	SET @io = @io * 2;
END`),
			drop:  "DROP PROCEDURE IF EXISTS %s",
			calls: liveParams([4]string{"io", "int", "OUT", "21"}),
			want:  map[string]string{"io": "42"},
		},
		{
			// 空值走 NULL 而不是 ''，数值走裸字面量而不是 '41'。
			proc: "zz_qds_probe_null",
			create: create(`
	@n int,
	@opt int output,
	@total int output
AS
BEGIN
	SET NOCOUNT ON;
	SELECT @opt = CASE WHEN @n IS NULL THEN -1 ELSE @n END;
	SELECT @total = ISNULL(@n, 0) + 1;
END`),
			drop: "DROP PROCEDURE IF EXISTS %s",
			calls: liveParams([4]string{"n", "int", "IN", ""},
				[4]string{"opt", "int", "OUT", ""}, [4]string{"total", "int", "OUT", ""}),
			want: map[string]string{"opt": "-1", "total": "1"},
			// 同一个过程再跑一次带数字的：确认数值字面量不带引号也能通。
			again: liveParams([4]string{"n", "int", "IN", "41"},
				[4]string{"opt", "int", "OUT", ""}, [4]string{"total", "int", "OUT", ""}),
			againWant: map[string]string{"opt": "41", "total": "42"},
		},
	}
	liveRunCases(t, kind, profile, database, driver, dsn, conn, cases)
}

// TestLiveMySQLProcedureRoundTrip 覆盖 §10.3 的 MySQL 部分：go-sql-driver 不支持 OUT 绑定，
// 出参只能落到会话变量再在同一连接上读回来；IN 里的单引号必须转义对；
// INFORMATION_SCHEMA.PARAMETERS 读出来的方向要对。
func TestLiveMySQLProcedureRoundTrip(t *testing.T) {
	const kind = config.ProfileMySQL
	profile := liveProfile(t, kind)
	database := liveDatabase(t, profile, kind)
	driver, dsn, conn := liveDial(t, profile, database)

	cases := []liveProcedureCase{
		{
			proc:   "zz_qds_probe_out",
			create: "CREATE PROCEDURE %s(IN p_name VARCHAR(60), IN p_id INT, OUT p_cnt INT, OUT p_note VARCHAR(60), INOUT p_tag VARCHAR(20)) READS SQL DATA BEGIN\n\tSELECT p_id AS probe_id;\n\tSELECT COUNT(*) INTO p_cnt FROM information_schema.columns;\n\tSET p_note = CONCAT(p_name, '#', CAST(p_id AS CHAR));\n\tSET p_tag = CONCAT(p_tag, '-ok');\nEND",
			drop:   "DROP PROCEDURE IF EXISTS %s",
			calls: liveParams([4]string{"p_name", "varchar(60)", "IN", `O'Neil 中文\C:\new`},
				[4]string{"p_id", "int", "IN", "7"},
				[4]string{"p_cnt", "int", "OUT", ""},
				[4]string{"p_note", "varchar(60)", "OUT", ""},
				[4]string{"p_tag", "varchar(20)", "IN OUT", "ab"}),
			// 值里同时带单引号和反斜杠：前者钉 `''` 翻倍那一档（一直有），后者钉 §6.20.13
			// ——默认档漏了翻倍会把 `C:\new` 读成「C:＋换行＋ew」，回读就对不上。
			want:       map[string]string{"p_cnt": "", "p_note": `O'Neil 中文\C:\new#7`, "p_tag": "ab-ok"},
			resultCols: 1,
			resultRows: 1,
		},
		{
			proc:   "zz_qds_probe_quiet",
			create: "CREATE PROCEDURE %s(IN p_id INT, OUT p_sum INT) BEGIN SET p_sum = p_id + 1; END",
			drop:   "DROP PROCEDURE IF EXISTS %s",
			calls:  liveParams([4]string{"p_id", "int", "IN", "4"}, [4]string{"p_sum", "int", "OUT", ""}),
			want:   map[string]string{"p_sum": "5"},
		},
	}
	liveRunCases(t, kind, profile, database, driver, dsn, conn, cases)
}

// TestLiveOracleProcedureRoundTrip 覆盖 §10.3 的 Oracle 部分：出参只能靠绑定变量回读、
// IN OUT 要先把界面上的值送进去、ALL_ARGUMENTS 的 IN/OUT/IN OUT 方向读得对。
func TestLiveOracleProcedureRoundTrip(t *testing.T) {
	const kind = config.ProfileOracle
	profile := liveProfile(t, kind)
	database := liveDatabase(t, profile, kind)
	driver, dsn, conn := liveDial(t, profile, database)

	cases := []liveProcedureCase{
		{
			proc: "zz_qds_probe_out",
			create: `CREATE OR REPLACE PROCEDURE %s(P_NAME IN VARCHAR2, P_ID IN NUMBER, P_CNT OUT NUMBER, P_NOTE OUT VARCHAR2, P_TAG IN OUT VARCHAR2) AS
BEGIN
	SELECT COUNT(*) INTO P_CNT FROM USER_TAB_COLUMNS;
	P_NOTE := P_NAME || '#' || TO_CHAR(P_ID);
	P_TAG := P_TAG || '-ok';
END;`,
			drop:  "DROP PROCEDURE %s",
			calls: liveParams([4]string{"P_NAME", "VARCHAR2(60)", "IN", "O'Neil 中文"}, [4]string{"P_ID", "NUMBER", "IN", "7"}, [4]string{"P_CNT", "NUMBER", "OUT", ""}, [4]string{"P_NOTE", "VARCHAR2(60)", "OUT", ""}, [4]string{"P_TAG", "VARCHAR2(20)", "IN OUT", "ab"}),
			want:  map[string]string{"P_CNT": "", "P_NOTE": "O'Neil 中文#7", "P_TAG": "ab-ok"},
		},
	}
	liveRunCases(t, kind, profile, database, driver, dsn, conn, cases)
}

// TestLivePostgresProcedureRoundTrip 覆盖 #9（§6.12.3 的 V2）在真库上的四件事：
// PG 没有会话变量也没有绑定回读语句，OUT/INOUT 就在 CALL 交回的那一行里 —— 所以这条
// 探针量的是「那一行的列有没有按位置配回形参」，以及目录里的 proargmodes 读得对不对。
//
// PG 的版本轴在这里第一次变成判据：**过程带 OUT 形参是 PG 14 才允许的**
// （PG 14 release notes: Allow procedures to have OUT parameters）。低于 14 的服务器上
// 那个探针根本建不出来，所以第二例按版本 Skip 并说明原因 —— 它不计入"已验"。
func TestLivePostgresProcedureRoundTrip(t *testing.T) {
	const kind = config.ProfilePostgres
	profile := liveProfile(t, kind)
	database := liveDatabase(t, profile, kind)
	driver, dsn, conn := liveDial(t, profile, database)

	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	defer cancel()
	var versionNum int
	if err := conn.QueryRowContext(ctx, "SELECT current_setting('server_version_num')::int").Scan(&versionNum); err != nil {
		t.Fatalf("读 server_version_num 失败: %v", err)
	}
	t.Logf("PostgreSQL server_version_num = %d", versionNum)

	cases := []liveProcedureCase{
		{
			// 只有 IN 形参的过程：所有 11+ 的服务器都能建，回读表应当是**空的**，
			// 主结果也是空的（CALL 不产生行集）。
			proc:   "zz_qds_probe_quiet",
			create: "CREATE OR REPLACE PROCEDURE %s(p_id integer) LANGUAGE plpgsql AS $$ BEGIN PERFORM p_id; END $$",
			drop:   "DROP PROCEDURE IF EXISTS %s",
			calls:  liveParams([4]string{"p_id", "integer", "IN", "7"}),
			want:   map[string]string{},
		},
	}
	if versionNum >= 140000 {
		cases = append(cases, liveProcedureCase{
			// OUT／INOUT 都在返回行里（按声明顺序），SQL 里没有任何"补一条 SELECT"的余地。
			proc: "zz_qds_probe_out",
			create: `CREATE OR REPLACE PROCEDURE %s(p_name text, p_id integer, OUT p_cnt integer, INOUT p_tag text, OUT p_note text)
LANGUAGE plpgsql AS $$
BEGIN
	SELECT count(*) INTO p_cnt FROM information_schema.columns;
	p_tag := p_tag || '-ok';
	p_note := p_name || '#' || p_id::text;
END $$`,
			drop: "DROP PROCEDURE IF EXISTS %s",
			// 值里同时带单引号与中文：钉的是「值单独走绑定、语句文本一个字不改」那条口径。
			calls: liveParams([4]string{"p_name", "text", "IN", "O'Neil 中文"},
				[4]string{"p_id", "integer", "IN", "7"},
				[4]string{"p_cnt", "integer", "OUT", ""},
				[4]string{"p_tag", "text", "IN OUT", "ab"},
				[4]string{"p_note", "text", "OUT", ""}),
			want: map[string]string{"p_note": "O'Neil 中文#7", "p_tag": "ab-ok"},
		})
	} else {
		t.Logf("服务器是 PG %d（< 14）：过程不允许带 OUT 形参，带 OUT 那一例不跑（§10.3 第 ㉕ 组第 ② 项按未验记）", versionNum/10000)
	}
	liveRunCases(t, kind, profile, database, driver, dsn, conn, cases)
}
