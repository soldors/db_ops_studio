package sql_query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"db_ops_studio/internal/config"
)

// 这一族守的是 §6.12.3 的 V2 / 路线 #9：PostgreSQL 的过程弹窗。
// PG 是第四种 OUT 形态（以返回行的列回来），所以三条口径各有闸门：
//   ① 实参形状（哪些位置是实参、OUT 位写什么、每个位置的 ::类型）；
//   ② 目录读取（proargmodes 的五个字母、未命名形参、TABLE 列不是实参、重载不猜）；
//   ③ 执行（走 $n 绑定、按位置把返回行配回 OUT 形参）。
// 一次真库都没连：真连接那一条见 §10.3（`DBOPS_LIVE=postgresql` 的探针）。

// pgFixtureCall 是一条把四档位置都用上的调用：
// IN 数值、OUT 文本、IN OUT 长文本、IN 布尔（布尔是 PG 特有的坑，见 pgProcLiteral）。
func pgFixtureCall() execProcedureCall {
	return execProcedureCall{
		Profile: &config.ConnectionProfile{Type: config.ProfilePostgres},
		Object:  `"sales"."p_orders"`,
		Params: []*execProcParam{
			{Name: "p_id", Type: "integer", BaseType: "integer", Direction: procParamIn, Value: "7"},
			{Name: "p_cnt", Type: "text", BaseType: "text", Direction: procParamOut},
			{Name: "p_tag", Type: "character varying(20)", BaseType: "character varying", CharLen: 20, Direction: procParamInOut, Value: "ab"},
			{Name: "p_flag", Type: "boolean", BaseType: "boolean", Direction: procParamIn, Value: "1"},
		},
	}
}

// TestPostgresProcedureScriptShape 钉住复制出去那一份脚本的**逐字节形状**：
//   - 每个实参带 ::类型（重载才定得下来，且服务端按这个类型解析文本）；
//   - OUT 位按手册写 NULL::类型（绑定到 OUT 的实参不求值，值由返回行给出）；
//   - 布尔写 '1' 而不是裸 1（裸 1 会被判成整数字面量 ⇒「过程不存在」）。
//
// 另外三家各有自己的脚本闸门，这一条只管 PG。
func TestPostgresProcedureScriptShape(t *testing.T) {
	script, err := pgFixtureCall().script()
	if err != nil {
		t.Fatal(err)
	}
	want := `CALL "sales"."p_orders"(7::integer, NULL::text, 'ab'::character varying(20), '1'::boolean);`
	if script != want {
		t.Fatalf("script =\n%s\nwant\n%s", script, want)
	}
	// 复制出去的那一份**不许**出现绑定占位符：贴到 psql 里跑不动的脚本等于没给。
	if strings.Contains(script, "$1") {
		t.Fatalf("脚本混进了绑定占位符: %s", script)
	}
	// OUT 行上哪怕被填了值也必须发 NULL：手册说绑定到 OUT 的实参不求值，
	// 把值发下去在将来会变成不兼容。这条同时把「OUT 分支等于没写」那种等价变异分开
	// ——没有它，OUT 走 IN 那一支（把值当字面量发）与走 OUT 那一支的输出逐字节相同。
	call := pgFixtureCall()
	call.Params[1].Value = "不该被发出去"
	script, err = call.script()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(script, "NULL::text") || strings.Contains(script, "不该被发出去") {
		t.Fatalf("OUT 行的值被当成实参发了出去：%s", script)
	}
	statement, _, err := call.pgBoundCall()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statement, "NULL::text") {
		t.Fatalf("OUT 位在执行语句里不是 NULL: %s", statement)
	}
}

// TestPostgresBoundCallBindsInputsAndKeepsShape 钉执行那一条路：
//   - 只有 IN/IN OUT 位置占 $n，且**从 1 起连续编号**（OUT 位不占号）；
//   - 绑定值就是用户填的文本（空值绑 nil ⇒ NULL，与字面量那条路同口径）；
//   - 两条路的**位置形状逐一对得上**：同一个位置在脚本里是字面量、在执行里是 $n，
//     但 `::类型` 与 NULL 位必须一字不差——否则剪贴板里的东西与真正跑的不是一件事。
func TestPostgresBoundCallBindsInputsAndKeepsShape(t *testing.T) {
	call := pgFixtureCall()
	statement, args, err := call.pgBoundCall()
	if err != nil {
		t.Fatal(err)
	}
	wantStatement := `CALL "sales"."p_orders"($1::integer, NULL::text, $2::character varying(20), $3::boolean)`
	if statement != wantStatement {
		t.Fatalf("statement =\n%s\nwant\n%s", statement, wantStatement)
	}
	if len(args) != 3 {
		t.Fatalf("绑定值 %d 个，want 3（OUT 位不接收值）: %#v", len(args), args)
	}
	for i, want := range []string{"7", "ab", "1"} {
		if got, ok := args[i].(string); !ok || got != want {
			t.Fatalf("第 %d 个绑定值 = %#v，want %q", i+1, args[i], want)
		}
	}

	script, err := call.script()
	if err != nil {
		t.Fatal(err)
	}
	scriptArgs := pgSplitArgs(t, strings.TrimSuffix(strings.TrimPrefix(script, `CALL "sales"."p_orders"(`), ");"))
	boundArgs := pgSplitArgs(t, statement[strings.IndexByte(statement, '(')+1:len(statement)-1])
	if len(scriptArgs) != len(boundArgs) {
		t.Fatalf("脚本 %d 个实参、执行 %d 个：%q vs %q", len(scriptArgs), len(boundArgs), scriptArgs, boundArgs)
	}
	for i := range scriptArgs {
		wantType := pgArgTypeOf(t, scriptArgs[i])
		gotType := pgArgTypeOf(t, boundArgs[i])
		if wantType != gotType {
			t.Fatalf("第 %d 个位置的类型不一致：脚本 %q、执行 %q", i+1, wantType, gotType)
		}
		if strings.HasPrefix(scriptArgs[i], "NULL") != strings.HasPrefix(boundArgs[i], "NULL") {
			t.Fatalf("第 %d 个位置的 NULL 形状不一致：脚本 %q、执行 %q", i+1, scriptArgs[i], boundArgs[i])
		}
	}
	// 空值的绑定口径与字面量一致：两边都得是 NULL，而不是空串。
	call.Params[0].Value = "   "
	_, args, err = call.pgBoundCall()
	if err != nil {
		t.Fatal(err)
	}
	if args[0] != nil {
		t.Fatalf("留空的实参绑成了 %#v，want nil（NULL）", args[0])
	}
	literal, err := pgProcLiteral(call.Params[0])
	if err != nil {
		t.Fatal(err)
	}
	if literal != "NULL" {
		t.Fatalf("留空的实参字面量 = %q，want NULL", literal)
	}
}

// pgSplitArgs 按**顶层逗号**切实参表：`numeric(18,2)` 里的逗号不算分隔符。
// 它是这条闸门的读法本身，所以自己数括号深度，不借生产的任何函数。
func pgSplitArgs(t *testing.T, inside string) []string {
	t.Helper()
	if strings.TrimSpace(inside) == "" {
		return nil
	}
	var args []string
	depth := 0
	start := 0
	for i, r := range inside {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				args = append(args, strings.TrimSpace(inside[start:i]))
				start = i + 1
			}
		}
	}
	args = append(args, strings.TrimSpace(inside[start:]))
	return args
}

// pgArgTypeOf 取一个实参末尾的 `::类型`（类型串里本来不含 ::，所以取最后一个）。
func pgArgTypeOf(t *testing.T, arg string) string {
	t.Helper()
	at := strings.LastIndex(arg, "::")
	if at < 0 {
		t.Fatalf("实参 %q 没有 ::类型", arg)
	}
	return strings.TrimSpace(arg[at+2:])
}

// TestPostgresParamModeMapping 钉 proargmodes 五个字母的翻译表。
// 'b'（INOUT）是 PG 独有的真第三档——T-SQL 目录里没有这一档，正是 §6.3.5 那处
// 「OUT 带初值」缺陷的根源；'t'（TABLE 列）必须**不是**实参。
func TestPostgresParamModeMapping(t *testing.T) {
	cases := []struct {
		mode     string
		want     int
		wantArgs bool
	}{
		{"i", procParamIn, true},
		{"o", procParamOut, true},
		{"b", procParamInOut, true},
		{"v", procParamIn, true},
		{"t", procParamIn, false},
		{" i \n", procParamIn, true}, // 驱动交回的是 char，两侧可能有空白
	}
	for _, c := range cases {
		if got := postgresParamDirection(c.mode); got != c.want {
			t.Errorf("方向(%q) = %d，want %d", c.mode, got, c.want)
		}
		if got := postgresParamIsArgument(c.mode); got != c.wantArgs {
			t.Errorf("实参(%q) = %v，want %v", c.mode, got, c.wantArgs)
		}
	}
	for _, c := range []struct {
		typeName string
		base     string
		charLen  int
	}{
		{"integer", "integer", 0},
		{"numeric(18,2)", "numeric", 0},
		{"character varying(50)", "character varying", 50},
		{"timestamp without time zone", "timestamp without time zone", 0},
		{"integer[]", "integer[]", 0},
		{"character varying", "character varying", 0},
	} {
		if got := postgresProcBaseType(c.typeName); got != c.base {
			t.Errorf("基础类型(%q) = %q，want %q", c.typeName, got, c.base)
		}
		if got := postgresProcCharLen(c.typeName); got != c.charLen {
			t.Errorf("长度上限(%q) = %d，want %d", c.typeName, got, c.charLen)
		}
	}
}

// ---------------------------------------------------------------------------
// 目录读取与执行：脚本化 driver（记录 SQL 与绑定值）
// ---------------------------------------------------------------------------

type pgRecorder struct {
	mu    sync.Mutex
	calls []string
	args  [][]driver.Value
}

func (r *pgRecorder) record(query string, named []driver.NamedValue) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, query)
	values := make([]driver.Value, 0, len(named))
	for _, nv := range named {
		values = append(values, nv.Value)
	}
	r.args = append(r.args, values)
}

func (r *pgRecorder) sequence() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

func (r *pgRecorder) boundArgs(index int) []driver.Value {
	r.mu.Lock()
	defer r.mu.Unlock()
	if index >= len(r.args) {
		return nil
	}
	return append([]driver.Value(nil), r.args[index]...)
}

type pgScriptedDriver struct {
	rec  *pgRecorder
	sets [][]pgScriptedSet
}

type pgScriptedSet struct {
	cols []string
	rows [][]driver.Value
}

func (d *pgScriptedDriver) Open(string) (driver.Conn, error) {
	return &pgScriptedConn{rec: d.rec, sets: d.sets}, nil
}

type pgScriptedConn struct {
	rec  *pgRecorder
	sets [][]pgScriptedSet
}

// Prepare／Begin 故意报错：一条绑定语句也不许另开连接去跑（"值随语句走"这句话的
// 空转形状就是它在池子里又借了一条）。
func (c *pgScriptedConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("闸门驱动不支持 Prepare")
}

func (c *pgScriptedConn) Close() error { return nil }

func (c *pgScriptedConn) Begin() (driver.Tx, error) {
	return nil, fmt.Errorf("闸门驱动不支持事务")
}

func (c *pgScriptedConn) QueryContext(_ context.Context, query string, named []driver.NamedValue) (driver.Rows, error) {
	c.rec.record(query, named)
	index := len(c.rec.sequence()) - 1
	if index >= len(c.sets) {
		return &pgScriptedRows{sets: nil}, nil
	}
	return &pgScriptedRows{sets: c.sets[index]}, nil
}

type pgScriptedRows struct {
	sets     []pgScriptedSet
	setIndex int
	rowIndex int
}

func (r *pgScriptedRows) Columns() []string {
	if r.setIndex >= len(r.sets) {
		return nil
	}
	return r.sets[r.setIndex].cols
}

func (r *pgScriptedRows) Close() error { return nil }

func (r *pgScriptedRows) Next(dest []driver.Value) error {
	if r.setIndex >= len(r.sets) || r.rowIndex >= len(r.sets[r.setIndex].rows) {
		return io.EOF
	}
	copy(dest, r.sets[r.setIndex].rows[r.rowIndex])
	r.rowIndex++
	return nil
}

func (r *pgScriptedRows) HasNextResultSet() bool { return r.setIndex+1 < len(r.sets) }

func (r *pgScriptedRows) NextResultSet() error {
	if !r.HasNextResultSet() {
		return io.EOF
	}
	r.setIndex++
	r.rowIndex = 0
	return nil
}

var pgScriptedDriverID atomic.Int64

func newPgScriptedFixture(t *testing.T, sets ...[]pgScriptedSet) (*sql.Conn, *pgRecorder) {
	t.Helper()
	rec := &pgRecorder{}
	name := fmt.Sprintf("sql-query-pg-proc-%d", pgScriptedDriverID.Add(1))
	sql.Register(name, &pgScriptedDriver{rec: rec, sets: sets})
	db, err := sql.Open(name, "dsn")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn, rec
}

// TestReadPostgresProcedureParametersReadsModesAndNames：目录查询的**判据取自交回的行**，
// 而形状取自发出去的 SQL（认 pg_proc 与 $1 位置的 oid 绑定）。
// 三格专打 PG 的形状：未命名形参补 argN（PG 允许 `CREATE PROCEDURE p(int)`，
// 而参数表校验要求有名字）、TABLE 列不进参数表（进了就多一个实参）、
// 'b' 翻成 IN OUT。
func TestReadPostgresProcedureParametersReadsModesAndNames(t *testing.T) {
	conn, rec := newPgScriptedFixture(t, []pgScriptedSet{{
		cols: []string{"arg_name", "arg_mode", "arg_type"},
		rows: [][]driver.Value{
			{"p_id", "i", "integer"},
			{"", "i", "character varying(20)"},
			{"p_cnt", "o", "text"},
			{"p_tag", "b", "numeric(10,2)"},
			{"result_col", "t", "text"},
		},
	}})
	node := &SchemaNode{Name: "p_orders", Kind: SchemaProcedure, Payload: "sales", Schema: "sales", ObjectID: 4242, RoutineName: "p_orders"}
	params, err := readPostgresProcedureParameters(context.Background(), conn, node)
	if err != nil {
		t.Fatal(err)
	}
	if len(params) != 4 {
		t.Fatalf("读到 %d 个形参，want 4（TABLE 列不算实参）: %+v", len(params), params)
	}
	wantNames := []string{"p_id", "arg2", "p_cnt", "p_tag"}
	wantDirs := []int{procParamIn, procParamIn, procParamOut, procParamInOut}
	wantTypes := []string{"integer", "character varying(20)", "text", "numeric(10,2)"}
	wantLens := []int{0, 20, 0, 0}
	for i := range params {
		if params[i].Name != wantNames[i] || params[i].Direction != wantDirs[i] ||
			params[i].Type != wantTypes[i] || params[i].CharLen != wantLens[i] {
			t.Fatalf("第 %d 个形参 = %+v，want (%s,%d,%s,%d)",
				i+1, params[i], wantNames[i], wantDirs[i], wantTypes[i], wantLens[i])
		}
	}
	seq := rec.sequence()
	if len(seq) != 1 || !strings.Contains(seq[0], "FROM pg_proc p") {
		t.Fatalf("目录读取没走 pg_proc：%q", seq)
	}
	args := rec.boundArgs(0)
	if len(args) != 1 || args[0] != int64(4242) {
		t.Fatalf("目录查询的绑定值 = %#v，want [4242]（oid 定位，重载下才不串行）", args)
	}
}

// TestReadPostgresProcedureParametersEmptyIsAnError：一行都没有时报错而不是空表。
// 与另外三家同一条口径：空表会让界面显示"这个过程没有参数"，而真实原因可能是没权限。
func TestReadPostgresProcedureParametersEmptyIsAnError(t *testing.T) {
	conn, _ := newPgScriptedFixture(t, []pgScriptedSet{{cols: []string{"arg_name", "arg_mode", "arg_type"}}})
	node := &SchemaNode{Name: "p_orders", Kind: SchemaProcedure, Schema: "sales", ObjectID: 4242}
	_, err := readPostgresProcedureParameters(context.Background(), conn, node)
	if err == nil || !strings.Contains(err.Error(), "参数定义") {
		t.Fatalf("err = %v，want 提到参数定义", err)
	}
}

// TestReadPostgresProcedureParametersRefusesAmbiguousOverloads：没有 oid 时按名字定位，
// 命中多个重载必须**报错**而不是挑第一个——挑错就是执行到另一个过程上，屏幕上还看不出来。
func TestReadPostgresProcedureParametersRefusesAmbiguousOverloads(t *testing.T) {
	conn, rec := newPgScriptedFixture(t,
		[]pgScriptedSet{{cols: []string{"oid"}, rows: [][]driver.Value{{11}, {12}}}},
		[]pgScriptedSet{{cols: []string{"arg_name", "arg_mode", "arg_type"}}},
	)
	node := &SchemaNode{Name: "p_orders", Kind: SchemaProcedure, Schema: "sales"}
	_, err := readPostgresProcedureParameters(context.Background(), conn, node)
	if err == nil || !strings.Contains(err.Error(), "重载") {
		t.Fatalf("err = %v，want 提到重载", err)
	}
	if len(rec.sequence()) != 1 {
		t.Fatalf("重载被判出来之后还继续发了查询：%q", rec.sequence())
	}
	// 只有一个版本时按它的 oid 继续读形参（$1 = 那个 oid）。
	conn2, rec2 := newPgScriptedFixture(t,
		[]pgScriptedSet{{cols: []string{"oid"}, rows: [][]driver.Value{{77}}}},
		[]pgScriptedSet{{cols: []string{"arg_name", "arg_mode", "arg_type"}, rows: [][]driver.Value{{"p_id", "i", "integer"}}}},
	)
	params, err := readPostgresProcedureParameters(context.Background(), conn2, node)
	if err != nil {
		t.Fatal(err)
	}
	if len(params) != 1 || params[0].Name != "p_id" {
		t.Fatalf("params = %+v", params)
	}
	args := rec2.boundArgs(1)
	if len(args) != 1 || args[0] != int64(77) {
		t.Fatalf("第二跳的绑定值 = %#v，want [77]", args)
	}
}

// TestRunProcedurePostgresBindsAndReadsOutRow：执行那一条路。
//   - 发出去的是带 $n 的 CALL，绑定值按顺序就是 IN/IN OUT 的值；
//   - OUT 位写 NULL::类型（不占号、不绑定）；
//   - 返回行按**位置**配回 OUT/IN OUT 形参，缺列按 NULL（与另外三家的「参数/值」两列同形）。
func TestRunProcedurePostgresBindsAndReadsOutRow(t *testing.T) {
	conn, rec := newPgScriptedFixture(t, []pgScriptedSet{{
		cols: []string{"p_cnt", "p_tag"},
		rows: [][]driver.Value{{"3", "ok"}},
	}})
	call := pgFixtureCall()
	outcome, err := runProcedurePostgres(context.Background(), conn, call, 100)
	if err != nil {
		t.Fatal(err)
	}
	seq := rec.sequence()
	if len(seq) != 1 {
		t.Fatalf("执行发了 %d 条语句，want 1（PG 不需要补回读 SELECT）：%q", len(seq), seq)
	}
	want := `CALL "sales"."p_orders"($1::integer, NULL::text, $2::character varying(20), $3::boolean)`
	if seq[0] != want {
		t.Fatalf("语句 =\n%s\nwant\n%s", seq[0], want)
	}
	args := rec.boundArgs(0)
	if len(args) != 3 || args[0] != "7" || args[1] != "ab" || args[2] != "1" {
		t.Fatalf("绑定值 = %#v", args)
	}
	if len(outcome.Out.Rows) != 2 {
		t.Fatalf("OUT 行数 = %d，want 2：%+v", len(outcome.Out.Rows), outcome.Out.Rows)
	}
	if outcome.Out.Rows[0][0] != "p_cnt" || outcome.Out.Rows[0][1] != "3" {
		t.Fatalf("第 1 行 OUT = %#v，want [p_cnt 3]", outcome.Out.Rows[0])
	}
	if outcome.Out.Rows[1][0] != "p_tag" || outcome.Out.Rows[1][1] != "ok" {
		t.Fatalf("第 2 行 OUT = %#v，want [p_tag ok]", outcome.Out.Rows[1])
	}
	if len(outcome.Result.Columns) != 0 {
		t.Fatalf("有 OUT 形参时主结果不该同时出现（同一个行集会被显示两遍）：%+v", outcome.Result)
	}
}

// TestNarrowPostgresOutParamsFillsMissingValues：返回行短了一截（或压根没有行）时，
// 缺的那几格写 NULL 而不是被静默丢掉——参数表少一行，用户会以为服务器没回。
func TestNarrowPostgresOutParamsFillsMissingValues(t *testing.T) {
	outs := []*execProcParam{
		{Name: "p_cnt", Direction: procParamOut},
		{Name: "p_tag", Direction: procParamInOut},
	}
	narrow := narrowPostgresOutParams(ResultSet{Columns: []ResultColumn{{Name: "p_cnt"}}, Rows: [][]string{{""}}}, outs)
	if len(narrow.Rows) != 2 {
		t.Fatalf("行数 = %d，want 2", len(narrow.Rows))
	}
	if narrow.Rows[0][1] != "NULL" || narrow.Rows[1][1] != "NULL" {
		t.Fatalf("空值与缺列都应写成 NULL：%+v", narrow.Rows)
	}
	// 没有 OUT 形参时这一层不该被调用，但真被调用（outs 为空）也只交出表头。
	empty := narrowPostgresOutParams(ResultSet{}, nil)
	if len(empty.Rows) != 0 || len(empty.Columns) != 2 {
		t.Fatalf("无 OUT 时 = %+v", empty)
	}
}

// TestPostgresProcedureWithoutOutReadsMainResult：没有 OUT 形参的过程照旧走主结果集
// （PG 的过程也能用 RETURN QUERY 之外的方式交回 refcursor，但普通 CALL 通常是空集）。
func TestPostgresProcedureWithoutOutReadsMainResult(t *testing.T) {
	conn, _ := newPgScriptedFixture(t, []pgScriptedSet{{
		cols: []string{"n"},
		rows: [][]driver.Value{{"1"}, {"2"}},
	}})
	call := execProcedureCall{
		Profile: &config.ConnectionProfile{Type: config.ProfilePostgres},
		Object:  `"sales"."p_noop"`,
		Params: []*execProcParam{
			{Name: "p_id", Type: "integer", BaseType: "integer", Direction: procParamIn, Value: "7"},
		},
	}
	outcome, err := runProcedurePostgres(context.Background(), conn, call, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(outcome.Out.Rows) != 0 {
		t.Fatalf("没有 OUT 形参却回读了输出参数：%+v", outcome.Out)
	}
	if len(outcome.Result.Rows) != 2 || outcome.Result.Rows[1][0] != "2" {
		t.Fatalf("主结果 = %+v", outcome.Result)
	}
}
