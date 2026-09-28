package sql_query

import (
	"context"
	"database/sql/driver"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// 本文件是 §6.20.14「参数化查询」第二层闸门：值一路走到**驱动本体**那一步的样子。
//
// 第一层（query_params_test.go）量的是"我们备出了什么"，这一层量的是"交出去的是什么"。
// 分两层的理由是这一族的缺陷形状全都在接缝上，而且**一个都不报错**：
//
//  1. 值被拼进语句文本 ⇒ 本项要修的那个洞原地复活，而且比修之前更难发现——
//     脚本现在"能跑"了，转义只在某些值上漏；
//  2. 参数摊平成一份交给每条语句 ⇒ 只有 MySQL 会在客户端拦下（见 executeQuery 抬头那段），
//     另外三家把多出来的值一路带到服务器，界面上只是"结果少了一行"；
//  3. 具名档丢了名字 ⇒ Oracle 按逐字节相等匹配名字（go-ora command.go:2058），
//     丢了就是 ORA-01008；PG 正相反，lib/pq 从不读名字（conn_go18.go:18-22），
//     所以"带了名字"在 PG 那一档测不出来，结构上断（第一层那条）。
//  4. 事务开着时值落在连接而不是 Tx 上 ⇒ 那一批改动不在事务里，提交的是半个查询；
//  5. 取计划那条路上前缀一加就把参数丢了 ⇒ 拿到的是"这条语句在服务器上的通用计划"
//     而不是"带我这几个值的这条语句的计划"，而 EXPLAIN 不报错。
//
// 判据一律取自记账驱动本体（session_test.go 那套 sessRecorder，本轮给它加了 args 一格）：
// 测试不另抄一份"我以为 stdlib 会怎么传"的表。语句文本按**逐字节**比，值按
// (Ordinal, Name, 类型, 值) 四元组比，于是"文本没被改"与"值另走一条通道"两件事各自有证据。

// argTrace 把驱动一次调用收到的值摊成 `名字#序(类型)值` 序列。
//
// 只用于值本身可控的那几档。日期时间档不进这里：渲染出来带着本机时区的偏移，
// 抄进期望值就得到一条"换台机器才绿"的断言，那一档在下面按 time.Time 的字段逐个断。
func argTrace(args []driver.NamedValue) string {
	return renderDriverArgs(args)
}

// traceFor 回吐"发过这句的那一次调用各带了哪些值"，摊成一行文本。
// 语句原文按精确匹配点名：闸门里写的就是用户那句，值一进去文本就变了，那时这里取不到
// 记录、断言会以"没发过这句话"红掉——不会假绿。
func traceFor(t *testing.T, rec *sessRecorder, stmt string) string {
	t.Helper()
	calls := rec.argsFor(stmt)
	if len(calls) == 0 {
		t.Fatalf("驱动没收到过 %q，实收序列: %v", stmt, rec.sequence())
	}
	if len(calls) > 1 {
		t.Fatalf("%q 被发了 %d 次，这一族的断言按一次准备", stmt, len(calls))
	}
	return argTrace(calls[0])
}

// mustRunScript 按生产那条路把一段脚本送出去（sess 为 nil 就是"这一次不留会话"）。
func mustRunScript(t *testing.T, f *sessFixture, sess *pageSession, script string, args queryArgs) error {
	t.Helper()
	_, _, err := f.v.executeQuery(context.Background(), sess, f.driver, f.dsn,
		sqlScript{Text: script}, f.profile, "gate", 0, args)
	return err
}

// prepareArgs 走一遍真链路里"弹窗确认之后"的那一步：认格子、按值表备参数。
// 值表按 Key 喂，所以用例里写的是弹窗那一行的键名——与用户看到的行一一对应。
func prepareArgs(t *testing.T, script string, typ config.ProfileType, values map[string]queryParamValue) (queryArgs, []queryParamSlot) {
	t.Helper()
	slots := detectQueryParams(sqlScript{Text: script}, typ)
	if len(slots) == 0 {
		t.Fatalf("前置：这段脚本一个格子都没认出: %q", script)
	}
	args, err := buildQueryArgs(slots, stmtCountOfQueryScript(script, typ), values)
	if err != nil {
		t.Fatalf("备参数失败: %v", err)
	}
	return args, slots
}

// TestValuesReachDriverAlignedPerStatement 是本项在驱动边界上的主闸门：
// 三条语句、各自几个格子，值必须按条对上，且**顺序**与占位符在语句里的位置一致。
func TestValuesReachDriverAlignedPerStatement(t *testing.T) {
	f := newSessFixture(t, config.ProfileMySQL, 600)
	const script = "SELECT a FROM t WHERE x = ?; UPDATE t SET c = ? WHERE d = ?; SELECT 1"
	args, _ := prepareArgs(t, script, config.ProfileMySQL, map[string]queryParamValue{
		"p1:1": {Kind: queryParamKindText, Text: "A1"},
		"p2:1": {Kind: queryParamKindNumber, Text: "7"},
		"p2:2": {Kind: queryParamKindText, Text: "B2"},
	})

	if err := mustRunScript(t, f, nil, script, args); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	// 第 2 条里 c=? 拿 7、d=? 拿 "B2"：这两格如果整体错位，症状是"更新到了别的行"。
	if got := traceFor(t, f.rec, "UPDATE t SET c = ? WHERE d = ?"); got != `#1(int64)7 #2(string)B2` {
		t.Errorf("第 2 条带出的值 = %q, want 先 7（数值档）后 B2（文本档）", got)
	}
	if got := traceFor(t, f.rec, "SELECT a FROM t WHERE x = ?"); got != `#1(string)A1` {
		t.Errorf("第 1 条带出的值 = %q, want 只有一个 A1", got)
	}
	// 第 3 条一个格子都没有：它必须"被发出去、且一个值都不带"，而不是被跳过，
	// 也不能把上一条的值复读一遍（复读的形状是"SELECT 1 带了两个参数"）。
	if got := traceFor(t, f.rec, "SELECT 1"); got != "<无值>" {
		t.Errorf("无格子的那条带了值 = %q, want <无值>", got)
	}
	// 摊平成一份的坏味道在这里最直观：第一条如果收到第二条的值，文本对上但值不对。
	if got := len(f.rec.argsFor("SELECT a FROM t WHERE x = ?")[0]); got != 1 {
		t.Errorf("第 1 条收到 %d 枚值, want 1（多余的值一路带到服务器，四家没有一家保证拦下）", got)
	}
}

// TestStatementTextReachesDriverByteIdentical 钉"值不进文本"这一条：
// 用一个故意带引号、分号与注释符的值，它一旦被拼进语句就是 §6.20.13 那一族的形状。
//
// 断两个方向：句子逐字节等于用户写的那句（拼进去就不等了），以及值确实作为一枚
// 独立参数抵达（只断前者的话，"值整个丢了"也能绿）。
func TestStatementTextReachesDriverByteIdentical(t *testing.T) {
	f := newSessFixture(t, config.ProfileMySQL, 600)
	const script = "SELECT n FROM patients WHERE mrn = ?"
	const nasty = `O'Brien; DROP TABLE patients--`
	args, _ := prepareArgs(t, script, config.ProfileMySQL, map[string]queryParamValue{
		"p1:1": {Kind: queryParamKindText, Text: nasty},
	})
	if err := mustRunScript(t, f, nil, script, args); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	calls := f.rec.argsFor(script)
	if len(calls) != 1 {
		t.Fatalf("这句被发了 %d 次: %v", len(calls), f.rec.sequence())
	}
	// 逐字节：值一旦被拼进去，记账里那一句就不再等于用户写的那句，上面这一条会红。
	// 再补一句"文本里不含值的任何一段"，为的是让红了以后能直接看出是哪一个字符漏的。
	for _, sqlText := range f.rec.sequence() {
		if strings.Contains(sqlText, "O'Brien") || strings.Contains(sqlText, "DROP TABLE") || strings.Contains(sqlText, "patients--") {
			t.Errorf("语句文本里出现了值: %q", sqlText)
		}
	}
	if got := argTrace(calls[0]); !strings.HasSuffix(got, nasty) {
		t.Errorf("值没作为独立参数抵达 = %q", got)
	}
}

// TestNamedValuesCarryNamesToDriver 钉具名档：Oracle 那边名字就是绑定键，
// 丢名字／折大小写都会让服务器报 ORA-01008（go-ora command.go:2058 逐字节比名字）。
// 这里同一个 `:mrn` 出现在两条语句里，弹窗只有一行（Key 同名合并），
// 但**两条语句各绑一次**——按名字共用一份值表条目、按下发对齐各摆一份。
func TestNamedValuesCarryNamesToDriver(t *testing.T) {
	f := newSessFixture(t, config.ProfileOracle, 600)
	const script = "SELECT name FROM patients WHERE mrn = :mrn; UPDATE visits SET seen = 1 WHERE mrn = :mrn"
	args, _ := prepareArgs(t, script, config.ProfileOracle, map[string]queryParamValue{
		"n:mrn": {Kind: queryParamKindText, Text: "M-9"},
	})
	if err := mustRunScript(t, f, nil, script, args); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if got := traceFor(t, f.rec, "SELECT name FROM patients WHERE mrn = :mrn"); got != `mrn#1(string)M-9` {
		t.Errorf("第 1 条 = %q, want 一枚带名字 mrn 的值", got)
	}
	if got := traceFor(t, f.rec, "UPDATE visits SET seen = 1 WHERE mrn = :mrn"); got != `mrn#1(string)M-9` {
		t.Errorf("第 2 条 = %q, want 同一个名字再绑一次", got)
	}
}

// TestTimeValueReachesDriverAsTime 钉日期时间档过桥后的**类型**：
// 绑成字符串就是让服务器按会话时区与 NLS 格式再猜一次，而猜错了不报错（日期偏一天）。
// 这一档不断渲染文本，因为文本里带着本机时区。
func TestTimeValueReachesDriverAsTime(t *testing.T) {
	f := newSessFixture(t, config.ProfileOracle, 600)
	const script = "SELECT * FROM visits WHERE seen_at > :since"
	args, _ := prepareArgs(t, script, config.ProfileOracle, map[string]queryParamValue{
		"n:since": {Kind: queryParamKindTime, Text: "2024-01-31 13:45:00"},
	})
	if err := mustRunScript(t, f, nil, script, args); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	calls := f.rec.argsFor(script)
	if len(calls) != 1 || len(calls[0]) != 1 {
		t.Fatalf("驱动收到 %v, want 一次调用一枚值", calls)
	}
	stamp, ok := calls[0][0].Value.(time.Time)
	if !ok {
		t.Fatalf("交出去的是 %T, want time.Time", calls[0][0].Value)
	}
	if got := calls[0][0].Name; got != "since" {
		t.Errorf("名字 = %q, want since", got)
	}
	if stamp.Year() != 2024 || stamp.Month() != time.January || stamp.Day() != 31 || stamp.Hour() != 13 || stamp.Minute() != 45 {
		t.Errorf("日期时间被改写成 %v", stamp)
	}
}

// TestNullValueReachesDriverAsNil 钉 NULL 档交出的是 nil 而不是空串或 "NULL" 字面量。
// 空串那一档在纯函数层已经断过（空文本是空串），这里是过桥之后：
// 空串一旦被写成 nil，`col = ` 就变成 `col IS NULL`，两个结果集。
func TestNullValueReachesDriverAsNil(t *testing.T) {
	f := newSessFixture(t, config.ProfileMySQL, 600)
	const script = "UPDATE t SET note = ? WHERE id = ?"
	args, _ := prepareArgs(t, script, config.ProfileMySQL, map[string]queryParamValue{
		"p1:1": {Kind: queryParamKindNull},
		"p1:2": {Kind: queryParamKindText, Text: ""},
	})
	if err := mustRunScript(t, f, nil, script, args); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	calls := f.rec.argsFor(script)
	if len(calls) != 1 || len(calls[0]) != 2 {
		t.Fatalf("驱动收到 %v, want 一次调用两枚值", calls)
	}
	if calls[0][0].Value != nil {
		t.Errorf("NULL 档交出 %v (%T), want nil", calls[0][0].Value, calls[0][0].Value)
	}
	if s, ok := calls[0][1].Value.(string); !ok || s != "" {
		t.Errorf("空文本交出 %v (%T), want 空串：改成 NULL 就换了语义", calls[0][1].Value, calls[0][1].Value)
	}
}

// TestParamsStillBindOnTheTransaction 是事务模式（§6.20.9）与参数化（本项）的交叉点：
// 开着事务执行时，值必须仍然抵达驱动，而且那句话发在**同一条物理连接**上。
//
// 只断"值到了"不够：把 borrow 那一步从 Tx 换成 conn，值照到、句子照发，
// 但那一句就落在事务外面了——用户接下来点提交时提交的是半个查询。
// 所以这里同时断连接号与 BEGIN 相同（口径 3 的同一判据）。
func TestParamsStillBindOnTheTransaction(t *testing.T) {
	f := newSessFixture(t, config.ProfileMSSQL, 600)
	sess := sessBegin(t, f)
	const script = "UPDATE t SET c = @c WHERE id = @id"
	args, _ := prepareArgs(t, script, config.ProfileMSSQL, map[string]queryParamValue{
		"n:c":  {Kind: queryParamKindNumber, Text: "12"},
		"n:id": {Kind: queryParamKindText, Text: "77"},
	})
	if err := mustRunScript(t, f, sess, script, args); err != nil {
		t.Fatalf("开着事务执行失败: %v", err)
	}
	if got := traceFor(t, f.rec, script); got != `c#1(int64)12 id#2(string)77` {
		t.Errorf("事务里那条带出的值 = %q", got)
	}
	begins := f.rec.connsFor(txBeginMark)
	runs := f.rec.connsFor(script)
	if len(begins) != 1 || len(runs) != 1 {
		t.Fatalf("记账序列不对: begin=%v run=%v seq=%v", begins, runs, f.rec.sequence())
	}
	if begins[0] != runs[0] {
		t.Errorf("带参数的这句发在第 %d 条连接上，BEGIN 在第 %d 条：那一批改动不在事务里", runs[0], begins[0])
	}
	if got := f.rec.liveConns(); got != 1 {
		t.Errorf("服务端挂着 %d 条，期望仍是一条", got)
	}
}

// TestPlanPathCarriesValues 钉取计划那一条路（§6.20.5 与本项的交叉点）：
// 前缀 EXPLAIN 加在文本上，值要跟着过去。
//
// 丢掉的症状不是报错而是"计划不对劲"：服务器按无绑定的通用计划回一个估算，
// 用户照着它判断要不要加索引。
//
// 这里**不**自己写 `req.RunArgs = args`：生产把值对齐到计划语句上的那一处真值是
// `queryRunRequest.plannedRun`（exec_plan.go 的 startPlanRun 调它），闸门必须调同一颗函数。
// 第一版闸门在测试里重抄了那行赋值，于是"startPlanRun 忘了带值"这颗变异**没有任何闸门变红**
// ——见 §6.20.14 变异 ⑨ 的两版对照。
func TestPlanPathCarriesValues(t *testing.T) {
	f := newSessFixture(t, config.ProfileMySQL, 600)
	const script = "SELECT * FROM orders WHERE x = ?"
	args, _ := prepareArgs(t, script, config.ProfileMySQL, map[string]queryParamValue{
		"p1:1": {Kind: queryParamKindText, Text: "A1"},
	})
	req, err := planRequestFor(f.profile, script)
	if err != nil {
		t.Fatalf("planRequestFor: %v", err)
	}
	if len(req.Run) != 1 {
		t.Fatalf("前置：计划要发的语句 %d 条, want 1", len(req.Run))
	}
	// 生产的接线：点击拍下的那份 request，确认后由 plannedRun 合成可下发的计划。
	plan := queryRunRequest{plan: &req, args: args}.plannedRun()
	if _, err := f.v.executePlan(context.Background(), nil, f.driver, f.dsn, plan, f.profile, "gate", 0); err != nil {
		t.Fatalf("取计划失败: %v", err)
	}
	if got := plan.argFor(0); len(got) != 1 {
		t.Fatalf("对齐本身失灵: argFor(0) = %v", got)
	}
	calls := f.rec.argsFor(plan.Run[0])
	if len(calls) != 1 {
		t.Fatalf("计划语句 %q 没被发出去，实收: %v", plan.Run[0], f.rec.sequence())
	}
	if got := argTrace(calls[0]); got != `#1(string)A1` {
		t.Errorf("计划那句带出的值 = %q, want 用户那句的值", got)
	}
	if !strings.HasPrefix(plan.Run[0], "EXPLAIN ") || !strings.HasSuffix(plan.Run[0], script) {
		t.Errorf("计划语句文本 = %q, want EXPLAIN 前缀 + 用户那句原样", plan.Run[0])
	}
}

// TestNoParamRunStillSendsNoValues 是本轮之前的对照：args 为空时，
// 发出去的每一句都必须一个值都不带，走的还是原来那条不带参数的路。
// 这一条是"新参数没有偷偷改变旧走法"的证据，缺了它，前面几条红了也说不清是不是老路坏了。
func TestNoParamRunStillSendsNoValues(t *testing.T) {
	f := newSessFixture(t, config.ProfileMySQL, 600)
	const script = "SELECT a FROM t; UPDATE t SET c = 1"
	if err := mustRunScript(t, f, nil, script, nil); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	for _, want := range []string{"SELECT a FROM t", "UPDATE t SET c = 1"} {
		if got := traceFor(t, f.rec, want); got != "<无值>" {
			t.Errorf("%q 带了值 = %q, want <无值>", want, got)
		}
	}
}

// TestMissingValueStopsBeforeTheDriver 钉"填不全就不发"：确认时少一格，
// 报错要停在这一次执行之前，一条语句都不许发出去。
//
// 只断"报错了"不够：真正的形状是"报了错并且已经跑了第一条"——
// 医疗现场里那是一次没备齐参数的 UPDATE。所以这里同时数驱动那侧的调用。
func TestMissingValueStopsBeforeTheDriver(t *testing.T) {
	f := newSessFixture(t, config.ProfileMySQL, 600)
	const script = "SELECT a FROM t WHERE x = ? AND y = ?"
	slots := detectQueryParams(sqlScript{Text: script}, config.ProfileMySQL)
	if _, err := buildQueryArgs(slots, 1, map[string]queryParamValue{
		"p1:1": {Kind: queryParamKindText, Text: "A1"},
	}); err == nil {
		t.Fatal("少一格却备出了参数")
	}
	// 与生产同一口径：弹窗确认时 buildQueryArgs 报错就直接返回，不派发执行。
	// 这里把那一行的判断照做一遍，再数驱动收到了几句。
	if err := f.exec(context.Background(), "gate", func(conn sessionExecer) error {
		_, e := conn.ExecContext(context.Background(), sessGateStmt)
		return e
	}); err != nil {
		t.Fatalf("前置：夹具发不动句子: %v", err)
	}
	if got := f.rec.countWith("x = ?"); got != 0 {
		t.Errorf("没备齐参数的脚本被发出去了 %d 次: %v", got, f.rec.sequence())
	}
}

// TestQueryArgsAreNamedOnlyWhereTheDriverReadsNames 在驱动边界上复核一次具名／位置的分工：
// 位置档交出去的 Name 必须为空（Ordinal 由 stdlib 补），具名档必须带上名字。
//
// 为什么驱动边界还要再断一遍结构：`sql.Named` 与裸值在 stdlib 里走的是同一条
// driverArgsConnLocked，只有 Ordinal/Name 这两格能看出区别；而 PG 那一档
// 名字会被 lib/pq 静默丢掉（第一层已按结构断过），这里管的是"位置档不许自己长出名字"。
func TestQueryArgsAreNamedOnlyWhereTheDriverReadsNames(t *testing.T) {
	cases := []struct {
		name  string
		typ   config.ProfileType
		text  string
		key   string
		value queryParamValue
		// wantTrace 是驱动那侧期望摊出的样子。
		wantTrace string
	}{{
		name: "mysql 位置档", typ: config.ProfileMySQL,
		text: "SELECT 1 WHERE a = ?", key: "p1:1",
		value: queryParamValue{Kind: queryParamKindText, Text: "v"}, wantTrace: `#1(string)v`,
	}, {
		name: "mssql 具名档", typ: config.ProfileMSSQL,
		text: "SELECT 1 WHERE a = @v", key: "n:v",
		value: queryParamValue{Kind: queryParamKindText, Text: "v"}, wantTrace: `v#1(string)v`,
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSessFixture(t, tc.typ, 600)
			args, _ := prepareArgs(t, tc.text, tc.typ, map[string]queryParamValue{tc.key: tc.value})
			if err := mustRunScript(t, f, nil, tc.text, args); err != nil {
				t.Fatalf("执行失败: %v", err)
			}
			if got := traceFor(t, f.rec, tc.text); got != tc.wantTrace {
				t.Errorf("驱动收到 = %q, want %q", got, tc.wantTrace)
			}
		})
	}
}

// filesWithContent 回吐 root 之下**内容**含 substr 的那些文件路径。
// 整棵树都读成文本比对：诊断日志与偏好文件分处两地，逐个点名目录迟早会漏掉新加的那一个。
func filesWithContent(t *testing.T, root, substr string) []string {
	t.Helper()
	var hits []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		blob, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(blob), substr) {
			hits = append(hits, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 %s: %v", root, err)
	}
	return hits
}

// TestParamValuesNeverLeaveMemory 钉弹窗底部对用户承诺的那句话：「值只记在本页签的内存里，
// 不写进设置文件」。第一层闸门量的是值怎么走，这一条量的是值**留在哪里**——
// 填进去的多半是病人标识／住院号（§6.17 把隐私写在前面），而 settings.json 是明文落盘的。
//
// 只断"哪都没有"是恒绿的：树里没有文件时它当然成立。所以配两道自证——
// 偏好确实落了盘（否则这一族测的是空气），以及同一棵树里放一个含值的对照文件、
// 这把尺必须读得到它。剩下那一句"除对照文件外零命中"才是结论。
func TestParamValuesNeverLeaveMemory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	closeLoggersForTest(t)

	f := newSessFixture(t, config.ProfileMySQL, 600)
	const script = "SELECT n FROM patients WHERE mrn = ?"
	const secret = "Z-8871-住院号"
	args, _ := prepareArgs(t, script, config.ProfileMySQL, map[string]queryParamValue{
		"p1:1": {Kind: queryParamKindText, Text: secret},
	})
	if err := mustRunScript(t, f, nil, script, args); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	// 值唯一的落脚处就是页签这份内存（回填上次值靠它，关掉页签它跟着没了）。
	f.page.rememberParamValues(map[string]queryParamValue{
		"p1:1": {Kind: queryParamKindText, Text: secret},
	})
	if _, ok := f.page.paramValue("p1:1"); !ok {
		t.Fatal("页签没记住填过的值，弹窗的「回填上次值」先失灵了")
	}
	if err := config.SaveAppSettings(config.AppSettings{SessionIdleSec: config.IntPtr(600)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	// 路径问 config 本体要，测试不另抄一份 %APPDATA%\DBOpsStudio2026（抄了就会跟着哪天改目录飘掉）。
	settings, err := config.FilePath(config.AppSettingsFileName)
	if err != nil {
		t.Fatalf("config.FilePath: %v", err)
	}
	if _, err := os.Stat(settings); err != nil {
		t.Fatalf("偏好没落盘，下面那句否定断言是恒绿的: %v", err)
	}

	control := filepath.Join(root, "gate_content_control.txt")
	if err := os.WriteFile(control, []byte(secret), 0o600); err != nil {
		t.Fatalf("写对照文件: %v", err)
	}
	hits := filesWithContent(t, root, secret)
	if len(hits) != 1 || hits[0] != control {
		t.Errorf("参数值出现在这些文件里（只许有对照那一个）: %v", hits)
	}
}
