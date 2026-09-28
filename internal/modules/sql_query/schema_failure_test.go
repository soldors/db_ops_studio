package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/lib/pq"
	mssql "github.com/microsoft/go-mssqldb"
	oraNetwork "github.com/sijms/go-ora/v2/network"

	"db_ops_studio/internal/config"
)

// §6.21.29（二期收官④）的闸门：树上「打不开」那一行现在要说清是哪一种。
//
// 三层：
//
//	① 纯函数：四家的码 → 四个桶。判据一律用**驱动本体的错误类型**构造错误值
//	   （先例 exec_error_test.go：不自造带同名方法的假错误——取值表抄错、方法名改了、
//	   版本升级换了形状，这三种都只有真类型才抓得住）；
//	② 网络与超时兜底：拨号失败/到点的 ctx 没有数据库码，但它们同样说得清；
//	③ 端到端两条：一条是**真拨号失败**（指向一个必然拒绝的端口 ⇒ 连接不可用），
//	   一条是脚本化驱动交回**驱动本体的错误**（⇒ 对象不存在）。两条都走
//	   `startLoadNode` 的生产路径，断的是树上那一行 `Desc`。

func TestSchemaLoadFailureStateByDriverCode(t *testing.T) {
	cases := []struct {
		name    string
		dialect config.ProfileType
		err     error
		want    SchemaLoadState
	}{
		// --- MSSQL：编号在 mssql.Error.Number 字段里（error.go:35 的访问器）---
		{"MSSQL 229 对象被拒", config.ProfileMSSQL, mssql.Error{Number: 229, Message: "The SELECT permission was denied"}, SchemaLoadDenied},
		{"MSSQL 230 列被拒", config.ProfileMSSQL, mssql.Error{Number: 230, Message: "The SELECT permission was denied on the column"}, SchemaLoadDenied},
		{"MSSQL 208 对象名无效", config.ProfileMSSQL, mssql.Error{Number: 208, Message: "Invalid object name 'dbo.orders'"}, SchemaLoadMissing},
		{"MSSQL 18456 登录失败", config.ProfileMSSQL, mssql.Error{Number: 18456, Message: "Login failed for user 'sa'"}, SchemaLoadUnreachable},
		{"MSSQL 4060 打不开库", config.ProfileMSSQL, mssql.Error{Number: 4060, Message: "Cannot open database"}, SchemaLoadUnreachable},
		{"MSSQL 257 语法错（与目录无关）", config.ProfileMSSQL, mssql.Error{Number: 257, Message: "Incorrect syntax"}, SchemaLoadFailed},
		// --- PG：SQLSTATE 在 *pq.Error.SQLState() 里（error.go:406）---
		{"PG 42501 权限", config.ProfilePostgres, &pq.Error{Code: "42501", Message: "permission denied for table orders"}, SchemaLoadDenied},
		{"PG 42P01 表不存在", config.ProfilePostgres, &pq.Error{Code: "42P01", Message: `relation "orders" does not exist`}, SchemaLoadMissing},
		{"PG 3F000 schema 不存在", config.ProfilePostgres, &pq.Error{Code: "3F000", Message: `schema "sales" does not exist`}, SchemaLoadMissing},
		{"PG 08006 连接失败", config.ProfilePostgres, &pq.Error{Code: "08006", Message: "connection failure"}, SchemaLoadUnreachable},
		{"PG 28P01 口令错", config.ProfilePostgres, &pq.Error{Code: "28P01", Message: "password authentication failed"}, SchemaLoadUnreachable},
		{"PG 23505 唯一冲突（与目录无关）", config.ProfilePostgres, &pq.Error{Code: "23505", Message: "duplicate key"}, SchemaLoadFailed},
		// --- MySQL：编号在驱动原文里（errors.go:70-76 `Error 1146 (42S02): …`）---
		{"MySQL 1142 表被拒", config.ProfileMySQL, &mysqlDriver.MySQLError{Number: 1142, Message: "SELECT command denied"}, SchemaLoadDenied},
		{"MySQL 1044 库被拒", config.ProfileMySQL, &mysqlDriver.MySQLError{Number: 1044, Message: "Access denied for user to database"}, SchemaLoadDenied},
		{"MySQL 1146 表不存在", config.ProfileMySQL, &mysqlDriver.MySQLError{Number: 1146, Message: "Table 'sales.orders' doesn't exist"}, SchemaLoadMissing},
		{"MySQL 1045 登录被拒", config.ProfileMySQL, &mysqlDriver.MySQLError{Number: 1045, Message: "Access denied for user"}, SchemaLoadUnreachable},
		{"MySQL 1064 语法错（与目录无关）", config.ProfileMySQL, &mysqlDriver.MySQLError{Number: 1064, Message: "You have an error in your SQL syntax"}, SchemaLoadFailed},
		// --- Oracle：ORA-xxxxx 在驱动原文里（network/oracle_error.go:13-18 原样交回 ErrMsg）---
		{"Oracle ORA-01031 权限", config.ProfileOracle, &oraNetwork.OracleError{ErrMsg: "ORA-01031: insufficient privileges"}, SchemaLoadDenied},
		{"Oracle ORA-00942 对象（或权限）", config.ProfileOracle, &oraNetwork.OracleError{ErrMsg: "ORA-00942: table or view does not exist"}, SchemaLoadMissing},
		{"Oracle ORA-12170 连接超时", config.ProfileOracle, &oraNetwork.OracleError{ErrMsg: "ORA-12170: TNS:Connect timeout occurred"}, SchemaLoadUnreachable},
		{"Oracle ORA-28001 口令过期", config.ProfileOracle, &oraNetwork.OracleError{ErrMsg: "ORA-28001: the password has expired"}, SchemaLoadUnreachable},
		{"Oracle ORA-00933 语法错（与目录无关）", config.ProfileOracle, &oraNetwork.OracleError{ErrMsg: "ORA-00933: SQL command not properly ended"}, SchemaLoadFailed},
		// --- 兜底：认不出的错误一律"打开失败"，不许猜一档 ---
		{"认不出的错误", config.ProfileMSSQL, errors.New("boom"), SchemaLoadFailed},
		{"没有错误", config.ProfileMSSQL, nil, SchemaLoadFailed},
	}
	for _, tc := range cases {
		if got := schemaLoadFailureState(tc.err, tc.dialect); got != tc.want {
			t.Fatalf("%s：状态 = %d, want %d（err=%v）", tc.name, got, tc.want, tc.err)
		}
	}
	// 号不能取错：MySQL 的编号只活在原文里，若 driverErrorCode 摘不出来（正则写歪、
	// 驱动换了格式），上面那几条会一起落到"打开失败"——这一条把两端钉在一起。
	for _, tc := range []struct {
		dialect config.ProfileType
		err     error
		want    string
	}{
		{config.ProfileMySQL, &mysqlDriver.MySQLError{Number: 1146, Message: "Table 'x' doesn't exist"}, "1146"},
		{config.ProfileOracle, &oraNetwork.OracleError{ErrMsg: "ORA-00942: table or view does not exist"}, "00942"},
		{config.ProfileMSSQL, mssql.Error{Number: 208}, "208"},
		{config.ProfilePostgres, &pq.Error{Code: "42P01"}, "42P01"},
	} {
		if got := driverErrorCode(tc.err, tc.dialect); got != tc.want {
			t.Fatalf("driverErrorCode(%T) = %q, want %q", tc.err, got, tc.want)
		}
	}
	// 显示口径不受影响：MySQL/Oracle 在**状态栏**那一格仍不重复编号（exec_error.go 的契约）。
	if code := databaseErrorCode(&mysqlDriver.MySQLError{Number: 1146, Message: "x"}); code != "" {
		t.Fatalf("databaseErrorCode 对 MySQL 交回了 %q（状态栏不该重复驱动原文里的号）", code)
	}
}

func TestSchemaLoadFailureTextsByDialect(t *testing.T) {
	for _, tc := range []struct {
		name    string
		state   SchemaLoadState
		dialect config.ProfileType
		want    string
	}{
		{"权限不足", SchemaLoadDenied, config.ProfileMSSQL, "权限不足"},
		{"对象不存在（MSSQL）", SchemaLoadMissing, config.ProfileMSSQL, "对象不存在"},
		{"对象不存在（PG）", SchemaLoadMissing, config.ProfilePostgres, "对象不存在"},
		// Oracle 的 ORA-00942 一句话同时覆盖"对象不存在"与"没有权限" ⇒ 如实写成两可。
		{"对象不存在（Oracle 两可）", SchemaLoadMissing, config.ProfileOracle, "对象不存在或权限不足"},
		{"连接不可用", SchemaLoadUnreachable, config.ProfileMySQL, "连接不可用"},
		// 未知档**保持今天那一句**：既有断言与用户的读法都不用改。
		{"未知保底", SchemaLoadFailed, config.ProfilePostgres, "打开失败"},
	} {
		if got := tc.state.Text(tc.dialect); got != tc.want {
			t.Fatalf("%s：文案 = %q, want %q", tc.name, got, tc.want)
		}
	}
	// 端到端的那一颗：码 → 文案一次走通（Oracle 两可那一格也走这条）。
	if got := schemaLoadFailureText(&oraNetwork.OracleError{ErrMsg: "ORA-00942: table or view does not exist"}, config.ProfileOracle); got != "对象不存在或权限不足" {
		t.Fatalf("Oracle ORA-00942 的文案 = %q", got)
	}
}

// TestSchemaLoadFailureCountsNetworkAndTimeout：拨号期与到点那一族没有数据库码，
// 但它们是真机上最常见的一族（地址写错、监听没开、目录查询超了那 5 秒）。
func TestSchemaLoadFailureCountsNetworkAndTimeout(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want SchemaLoadState
	}{
		{"拨号失败", &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connectex: No connection could be made")}, SchemaLoadUnreachable},
		{"目录查询超时（我们自己那 5 秒）", fmt.Errorf("query: %w", context.DeadlineExceeded), SchemaLoadUnreachable},
		{"服务端半路断开", fmt.Errorf("read: %w", io.EOF), SchemaLoadUnreachable},
		{"读到的包不完整", io.ErrUnexpectedEOF, SchemaLoadUnreachable},
		{"纯文本错误不猜", errors.New("boom"), SchemaLoadFailed},
	}
	for _, tc := range cases {
		for _, dialect := range []config.ProfileType{config.ProfileMSSQL, config.ProfilePostgres, config.ProfileMySQL, config.ProfileOracle} {
			if got := schemaLoadFailureState(tc.err, dialect); got != tc.want {
				t.Fatalf("%s（%v）：状态 = %d, want %d", tc.name, dialect, got, tc.want)
			}
		}
	}
}

// failingMetaDriver 是一个"目录查询固定失败"的驱动：它只错在 QueryContext，
// 认得的错误由夹具给（用驱动本体的类型）。
type failingMetaDriver struct {
	mu    sync.Mutex
	err   error
	calls int
}

var failingMetaDriverID atomic.Uint64

func (d *failingMetaDriver) Open(string) (driver.Conn, error) {
	return &failingMetaConn{driver: d}, nil
}

func (d *failingMetaDriver) record() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls++
	return d.calls
}

type failingMetaConn struct{ driver *failingMetaDriver }

func (c *failingMetaConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("prepare not supported")
}
func (c *failingMetaConn) Close() error              { return nil }
func (c *failingMetaConn) Begin() (driver.Tx, error) { return nil, fmt.Errorf("begin not supported") }

func (c *failingMetaConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	c.driver.record()
	return nil, c.driver.err
}

// failOnExpandFixture 起一份"树里一个库文件夹 + 一条会失败的元数据连接"的现场：
// 连接按 schemaDBCacheKey 塞进热池（与 pagingHarness 同一手法），所以走的是生产的
// startLoadNode → loadNodeChildrenData 那条路，只是驱动固定报错。
func failOnExpandFixture(t *testing.T, dialect config.ProfileType, failure error) (*View, *SchemaNode, string) {
	t.Helper()
	closeLoggersForTest(t)
	drv := &failingMetaDriver{err: failure}
	name := fmt.Sprintf("sql-query-failmeta-%d", failingMetaDriverID.Add(1))
	sql.Register(name, drv)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	// Database 两格必须与节点一致：PG 的 metadataDBFor 在"节点库 ≠ 资产库"时会走
	// **按库现拨现关**那条路（metadataNeedsScopedDial），绕过热池去连真服务器——夹具于是就
	// 变成了"另一件事"。
	profile := &config.ConnectionProfile{Name: "失败库", Type: dialect, Host: "h", Database: "lingshu"}
	config.SetProfiles([]config.ConnectionProfile{*profile})
	t.Cleanup(func() { config.SetProfiles(nil) })

	v := newTestView()
	// 池键必须与生产算的一模一样（buildDSN + schemaDBCacheKey）：键差一个字节，
	// 生产就会绕过热池去拨**真**库，夹具当场变成"另一件事"（第一版就栽在这）。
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

	// 节点选「表」这个分类：四家的 schema/database 档里有一半是**本地合成**的
	// （`case "schema": children = categoryNodes(...)`，一条查询都不发），
	// 拿它当夹具会一路走到成功分支去（第一版就是这么红在「在线」上的）。
	node := &SchemaNode{
		Name: "表", Kind: SchemaFolder, NodeType: "tables", Connection: "失败库",
		Database: "lingshu", Payload: "lingshu", Schema: "dbo",
	}
	v.schemaRoot = pagingRoot(node)
	return v, node, "root/失败库/表"
}

// TestStartLoadNodeWritesClassifiedFailure：加载失败时树上那一行要是**分类后**的文案，
// 而不是过去那句千篇一律的「打开失败」。
func TestStartLoadNodeWritesClassifiedFailure(t *testing.T) {
	cases := []struct {
		name    string
		dialect config.ProfileType
		failure error
		want    string
	}{
		{"PG 表不存在", config.ProfilePostgres, &pq.Error{Code: "42P01", Message: `relation "public.orders" does not exist`}, "对象不存在"},
		{"PG 权限不足", config.ProfilePostgres, &pq.Error{Code: "42501", Message: "permission denied"}, "权限不足"},
		{"MySQL 表不存在", config.ProfileMySQL, &mysqlDriver.MySQLError{Number: 1146, Message: "Table 'x' doesn't exist"}, "对象不存在"},
		{"MSSQL 登录失败", config.ProfileMSSQL, mssql.Error{Number: 18456, Message: "Login failed"}, "连接不可用"},
		{"认不出的错误仍是打开失败", config.ProfilePostgres, errors.New("boom"), "打开失败"},
	}
	for _, tc := range cases {
		v, node, path := failOnExpandFixture(t, tc.dialect, tc.failure)
		v.startLoadNode(node, path)
		if !v.loading[path] {
			t.Fatalf("%s：加载没起来", tc.name)
		}
		waitForSchemaLoad(t, v, func() bool { return !v.loading[path] })

		if node.Desc != tc.want {
			t.Fatalf("%s：树上那一行 = %q, want %q", tc.name, node.Desc, tc.want)
		}
		if node.Online || node.Loaded || node.Expanded || len(node.Children) != 0 {
			t.Fatalf("%s：失败后节点状态没清干净：%+v", tc.name, node)
		}
	}
}

// TestStartLoadNodeClassifiesRealDialFailure：**真拨号**指向一个必然被拒的端口——
// 这条走的是 net 层真实错误（`*net.OpError`），不是夹具捏的。它同时是上面那条
// 端到端的负对照：分类器要是把"取不到码"当成"未知"，这条会红在「打开失败」上。
func TestStartLoadNodeClassifiesRealDialFailure(t *testing.T) {
	closeLoggersForTest(t)
	// 端口 1 上没有监听 ⇒ 连接立刻被拒（与 page_running_test 的黑洞端口不同：这里要的是快失败）。
	config.SetProfiles([]config.ConnectionProfile{{
		Name: "拨不通", Type: config.ProfileMSSQL, Host: "127.0.0.1", Port: 1,
	}})
	t.Cleanup(func() { config.SetProfiles(nil) })

	v := newTestView()
	node := &SchemaNode{Name: "表", Kind: SchemaFolder, NodeType: "tables", Connection: "拨不通", Database: "lingshu", Payload: "lingshu", Schema: "dbo"}
	v.schemaRoot = pagingRoot(node)
	path := "root/拨不通/表"

	// 20 秒的等待不是等我们那 5 秒目录超时：go-mssqldb 对被拒的拨号自己带退避重试
	// （实测整条落地约 4.1 秒）⇒ 界面上这一段是"转一会儿圈然后说连接不可用"。
	started := time.Now()
	v.startLoadNode(node, path)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		v.drainLoadResults()
		if !v.loading[path] {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Logf("真拨号失败落地耗时 %v（desc=%q）", time.Since(started), node.Desc)

	if node.Desc != "连接不可用" {
		t.Fatalf("真拨号失败那一行 = %q, want 连接不可用（底层是 *net.OpError）", node.Desc)
	}
	if !strings.Contains(node.Desc, "连接") {
		t.Fatalf("文案里应当说清是连接问题：%q", node.Desc)
	}
}
