package sql_query

import (
	"context"
	"errors"
	"fmt"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/db"
)

// 本文件是 §6.20 第 5 项「执行计划（文本版）」的接入口（第一批④）。
//
// 取证那句「比路线说的便宜一半」在这里兑现：MySQL/PG 的 EXPLAIN 今天已经是白名单里的
// 查询类语句（script_exec.go 的 statementKindOfDialect），跟踪页也早就在跑
// DBMS_XPLAN——真缺的只有 MSSQL 的 SET SHOWPLAN_TEXT 和"一键"这个入口本身。
// 所以本文件的写法是"把现成的 SQL 接上"，不新造第三套执行路径：
// 计划结果照样进 applyResults，于是 §6.20.5 那套多结果集导航（下拉、上一个/下一个、
// Alt+←→、来源语句、逐格导出）对计划窗口同样成立，不另写一份。
//
// 三条口径是这一族的全部风险面，逐条钉在下面的代码与闸门里：
//
//  1. 只出估算、绝不执行。MySQL/PG 用不带 ANALYZE 的 EXPLAIN，MSSQL 用会话级
//     SET SHOWPLAN_TEXT ON（该设置下语句只编译不运行）。不加 ANALYZE 那一档：
//     它会真跑语句，一条 UPDATE 就是真更新，医疗现场不能靠"用户记得没勾"。
//  2. 不给 Oracle 加这一键。Oracle 唯一的估计划法是 `EXPLAIN PLAN FOR`，它**往
//     plan_table 写行**，读完还得 DELETE 才不积垃圾，而 §6.20.2 ⑥ 拍的是"本路线
//     全程不新增删除/截断/改权限类动作"。DBMS_XPLAN.DISPLAY_CURSOR 要语句先执行过
//     并有 SQL_ID，不是"选中一段文本就能拿到的计划"。所以这一档明确拒绝并说清理由。
//  3. 整段拒绝，不做部分成功。脚本里只要有一条不可取计划的语句（`USE`、`SET …`、
//     DDL）就整段报错，而不是跳过它取其余几条：被跳过的那一条会**改变后面那条的计划**
//     （SET 选项、search_path、QUOTED_IDENTIFIER 都进计划），拿半个计划去判断
//     "为什么走了表扫描"比没有计划更容易读错。

// planMode 是一种方言取估计划所走的机制。
type planMode uint8

const (
	// planModeNone 表示这一档没有一键入口（Oracle，以及还没选资产的 generic）。
	planModeNone planMode = iota
	// planModeExplain 在语句前加 EXPLAIN（MySQL / PostgreSQL）。
	planModeExplain
	// planModeShowPlan 语句原样发出，靠会话级 SET SHOWPLAN_TEXT 让它只出计划（MSSQL）。
	planModeShowPlan
)

const (
	mssqlShowPlanOn  = "SET SHOWPLAN_TEXT ON"
	mssqlShowPlanOff = "SET SHOWPLAN_TEXT OFF"
)

// planRequest 是"在这条连接上按顺序发这些话就能拿到计划"的完整描述。
// 摊成结构体而不是让调用方各自拼字符串，是为了让闸门能对**发出的语句序列**逐字断言：
// 这一族的缺陷形状是"少发一条收尾"或"前缀加了两遍"，都只在序列上看得见。
type planRequest struct {
	Mode planMode
	// Setup / Teardown 整段脚本各只发一次。MSSQL 用它开/关 SHOWPLAN；其余两家为空。
	Setup    []string
	Teardown []string
	// Run[i] 与 Origins[i] 一一对应：Run 是要发出去的语句，Origins 是用户写的那条。
	Run     []string
	Origins []string
	// RunArgs[i] 是 Run[i] 那一格的绑定值（§6.20.14）。它**不**由 planRequestFor 填：
	// 值要问用户，而 planRequestFor 是"这段文本要发哪几句"的纯映射。写它的只有
	// `queryRunRequest.plannedRun` 一处。前缀 EXPLAIN 不改变占位符的数量与顺序，
	// 所以按语句序号对齐就够，不需要为前缀另算一份偏移。
	RunArgs [][]interface{}
}

// argFor 取第 i 条（0 基）要发的语句的参数。没有对齐的一格就回 nil，即"这一条不带参数"。
func (r planRequest) argFor(i int) []interface{} {
	if i < 0 || i >= len(r.RunArgs) {
		return nil
	}
	return r.RunArgs[i]
}

// planModeOf 把方言映射成取计划的机制。
func planModeOf(dialect sqlDialect) planMode {
	switch dialect {
	case sqlDialectMySQL, sqlDialectPostgres:
		return planModeExplain
	case sqlDialectMSSQL:
		return planModeShowPlan
	default:
		return planModeNone
	}
}

// planVerbAllowed 报告这条语句在本方言下有没有可读的执行计划。
// 判据用 mainSQLKeywordDialect 而不是首词：`WITH cte AS (…) SELECT …` 的动词是 SELECT，
// 首词那个 WITH 会把 CTE 查询全挡在门外。
func planVerbAllowed(dialect sqlDialect, verb string) bool {
	switch dialect {
	case sqlDialectMySQL:
		switch verb {
		case "SELECT", "INSERT", "UPDATE", "DELETE", "REPLACE":
			return true
		}
	case sqlDialectPostgres:
		switch verb {
		case "SELECT", "INSERT", "UPDATE", "DELETE", "MERGE", "VALUES":
			return true
		}
	case sqlDialectMSSQL:
		switch verb {
		case "SELECT", "INSERT", "UPDATE", "DELETE", "MERGE":
			return true
		}
	}
	return false
}

// planRequestFor 把一段脚本文本摊成取计划要发的语句。报错都是给用户读的句子，
// 因为它们直接进状态栏。
func planRequestFor(p *config.ConnectionProfile, sqlText string) (planRequest, error) {
	if p == nil {
		return planRequest{}, errors.New("请先在设置中维护数据库资产")
	}
	dialect := sqlDialectForProfile(p.Type)
	mode := planModeOf(dialect)
	if mode == planModeNone {
		return planRequest{}, planUnsupportedErr(dialect)
	}
	stmts := splitSQLStatementsForProfile(sqlText, p.Type)
	if len(stmts) == 0 {
		return planRequest{}, errors.New("请输入 SQL 语句")
	}
	req := planRequest{Mode: mode}
	if mode == planModeShowPlan {
		req.Setup = []string{mssqlShowPlanOn}
		req.Teardown = []string{mssqlShowPlanOff}
	}
	for i, stmt := range stmts {
		verb := mainSQLKeywordDialect(stmt, dialect)
		if !planVerbAllowed(dialect, verb) {
			return planRequest{}, planStatementRefusal(i+1, stmt, dialect, verb)
		}
		if mode == planModeExplain {
			req.Run = append(req.Run, "EXPLAIN "+stmt)
		} else {
			req.Run = append(req.Run, stmt)
		}
		req.Origins = append(req.Origins, stmt)
	}
	return req, nil
}

// planUnsupportedErr 说清"这一档为什么没有一键"，而不是只说"不支持"。
func planUnsupportedErr(dialect sqlDialect) error {
	if dialect == sqlDialectOracle {
		return errors.New("Oracle 没有只读的取计划写法：EXPLAIN PLAN FOR 会往 plan_table 写行，" +
			"而本路线全程不新增写入/删除类动作（§6.20.2 ⑥）。要看 Oracle 的计划，" +
			"跟踪页的 DBMS_XPLAN 已在跑，或自己执行 EXPLAIN PLAN 后读 plan_table")
	}
	return errors.New("执行计划按方言走，先在工具栏选定数据库资产")
}

// planStatementRefusal 是"整段拒绝"那句话。把被跳过的语句为什么会污染计划写进文案，
// 用户才会去删掉那一条而不是以为工具漏了功能。
func planStatementRefusal(ordinal int, stmt string, dialect sqlDialect, verb string) error {
	why := "它不是查询或增删改这类有执行计划的语句"
	switch verb {
	case "EXPLAIN":
		// 三家都可能出现"用户已经手打了 EXPLAIN"：那一条本身就有计划可看，
		// 再加一层前缀只会拿到"如何执行这条 EXPLAIN"，读起来是套娃。
		why = "这条语句本身已经是取计划的语句，直接点「执行」就能看到计划"
	case "WITH":
		why = "这条 WITH 还没写到主干语句，取不到计划"
	}
	return fmt.Errorf("第 %d 条语句（%s）取不了执行计划：%s。"+
		"一段脚本里只要有一条取不了就整段不取——被跳过的 USE / SET 会改变后面那条的计划，"+
		"半个计划比没有计划更容易读错", ordinal, statementPreview(stmt), why)
}

// planModeNote 是状态栏括号里那句"这句话到底做了什么"。
func planModeNote(mode planMode) string {
	switch mode {
	case planModeExplain:
		return "EXPLAIN 估算，语句未执行"
	case planModeShowPlan:
		return "SET SHOWPLAN_TEXT，语句未执行"
	default:
		return "语句未执行"
	}
}

// planStatusText 是取计划完成后的状态栏文案。
//
// 多条计划**必须**在文案里指回 §6.20.5 那套导航：一条 EXPLAIN 出来的是一张表，
// 五条叠在一起只显示第一张，不告诉用户还有四张就等于让他以为"计划只有这么长"。
func planStatusText(mode planMode, stmtCount int, results []ResultSet, d time.Duration) string {
	elapsed := d.Milliseconds()
	note := planModeNote(mode)
	switch len(results) {
	case 0:
		return fmt.Sprintf("执行计划: %d 条语句都没有返回计划，耗时 %d ms（%s）", stmtCount, elapsed, note)
	case 1:
		return fmt.Sprintf("执行计划: %d 行，耗时 %d ms（%s）", len(results[0].Rows), elapsed, note)
	default:
		return fmt.Sprintf("执行计划: %d 条语句、%d 份计划，耗时 %d ms（%s；用上一个/下一个或 Alt+←→ 逐份看）",
			stmtCount, len(results), elapsed, note)
	}
}

// planTruncatedText 在行数上限掐到计划时补一句。计划被掐断与结果被掐断是两件事：
// 前者意味着树只画到一半，读的人会以为那就是叶子。
func planTruncatedText() string {
	return "（计划行数已达上限，后面的行未读取；可在设置中心调整「默认行数上限」）"
}

// runPlan 是工具栏那颗「执行计划」的动作。它与 runQuery 的差别只有两处：
// 取计划的语句序列先算出来、**算不出来就不拨号**，以及回投后写的是计划的文案。
func (v *View) runPlan() {
	page := v.currentPage()
	if page == nil {
		return
	}
	// 与 runQuery 同一条守卫：同一页签不许叠两份动作。计划也要占这条连接，
	// 而且"点了没反应"这个形状本批刚在 §6.20.3 修过一次，不再犯第二遍。
	if page.Running {
		v.setStatus(runningTabGuardText)
		return
	}
	p := v.profileForPage(page)
	if p == nil {
		v.setStatus("请先在设置中维护数据库资产")
		return
	}
	// 作用域的解析与执行路径共用 resolveExecTarget：计划里那些非限定名必须解析到
	// 与执行同一个库/Schema，否则"计划说走索引、执行走的是另一个库的同名表"。
	target := resolveExecTarget(p, page)
	queryProfile := target.Profile
	scope := target.Scope
	// 快照与执行路径同一个来源：行号要按编辑器全文数（§6.20.11），而参数弹窗那一格
	// "占位符在第几行"报的也是同一把尺。
	script := executionSQLScript(page)
	planReq, err := planRequestFor(&queryProfile, script.Text)
	if err != nil {
		// 拒绝发生在 buildDSN 与拨号之前：Oracle 那一档不该为一个拿不到的计划
		// 去开一条连接（现场可能是慢链路或被防火墙挡住的端口，点了转十几秒圈）。
		v.setStatus("执行计划: " + err.Error())
		return
	}
	driver, dsn, err := v.buildDSN(&queryProfile)
	if err != nil {
		v.setStatus("连接信息错误: " + err.Error())
		return
	}
	// 与 runQuery 同一条守卫、同一个位置（必须在 sessionFor 之前）：取计划也要占这一页
	// 那条挂着未提交事务的连接，换目标时同样不许把旧会话悄悄关掉。
	if v.sessionIdentityConflict(page, driver, dsn, &queryProfile, scope) {
		v.setStatus(txGuardRefusal("取执行计划"))
		return
	}
	// 与 runQuery 同一条分叉：认得出占位符就先问值，且同样排在 beginTabRun 之前。
	// 取计划这一路更要问——EXPLAIN 用的是**绑定值**去估选择率，不绑值的计划本来就是假的。
	req := queryRunRequest{
		page:    page,
		profile: &queryProfile,
		scope:   scope,
		driver:  driver,
		dsn:     dsn,
		script:  script,
		plan:    &planReq,
	}
	req.slots = detectQueryParams(script, queryProfile.Type)
	if len(req.slots) > 0 {
		v.openQueryParamDialog(req)
		return
	}
	v.startPlanRun(req)
}

// startPlanRun 是 runPlan 剩下的那一半：计划语句序列已算好，参数要么没有要么已填完。
func (v *View) startPlanRun(req queryRunRequest) {
	page := req.page
	// 值与计划语句的对齐只有一处真值（plannedRun），闸门调的就是这一颗，见 §6.20.14。
	plan := req.plannedRun()
	run := v.beginTabRun(page, "执行计划中...")
	start := time.Now()
	rowLimit := v.queryRowLimit
	// 与 runQuery 同一条纪律：会话在 UI 线程按页签取好，再把指针带进协程。
	// 「执行」与「执行计划」共用同一条页签会话，否则点一下计划就换一条连接，
	// 而这一页刚 SET 过的会话状态（临时表、NLS_*）会莫名其妙地丢掉。
	sess := v.sessionFor(page, req.driver, req.dsn, req.profile, req.scope)
	// 作用域三格同样在 UI 线程拍下（与 startQueryRun 一条纪律）：这一页的库/Schema 就是
	// 计划里那些非限定名的解析地，不记就等于「从历史开出来的页签跑到别的 Schema」。
	historyScope := queryHistoryScopeFor(req.profile, req.scope, page.Database, page.Schema)

	go func(page *QueryPage, profile *config.ConnectionProfile, scope string, epoch uint64, sess *pageSession, historyScope queryHistoryScope) {
		// 谁创建谁释放，与 runQuery 同一条纪律（子 ctx 挂在 lifecycleContext 的
		// children 表上，只有取消、超时看门狗与 Shutdown 会调这个 cancel）。
		// 超时档也共用 beginTabRun：只给「执行」挂看门狗的话，这条路径就是
		// 那句「点了计划、页签永远转圈」留下来的老路。
		defer run.finish()
		results, err := v.executePlan(run.ctx, sess, req.driver, req.dsn, plan, profile, scope, rowLimit)
		duration := time.Since(start)
		// 查询历史（§6.20.19 未闭合 ③）：取计划也是一次动作，得留下一行。落的是**用户写的那段脚本**
		// 而不是 EXPLAIN/SHOWPLAN 那份加工品——这一行的用途是"把那条脚本开回来"，
		// 至于它是被"执行"点的还是被"执行计划"点的，由 kind 说，不由改写语句说。
		recordSQLHistory(db.KindSQLPlan, historyScope, req.script.Text,
			queryHistoryRunStatus(err), planResultRows(results), duration)
		v.enqueueLoadResult(func() {
			if epoch != page.Epoch {
				return
			}
			page.Running = false
			page.Cancel = nil
			page.Duration = duration
			// 与 runQuery 的回投同一句：这一次可能连带把会话放掉了（口径 3），
			// 「未提交」那一格要从会话的原子副本重抄，不能靠这里记得。
			v.syncTxState(page)
			if err != nil {
				v.setStatus("执行计划失败: " + err.Error())
				page.Status = v.status
				return
			}
			v.applyResults(page, results)
			v.setStatus(planStatusText(plan.Mode, len(plan.Run), results, duration))
			if executionHasTruncated(results) {
				v.setStatus(v.status + planTruncatedText())
			}
			page.Status = v.status
		})
	}(page, req.profile, req.scope, run.epoch, sess, historyScope)
}

// executePlan 在这一页的连接上按 req 的顺序把计划取回来。sess 传 nil 时退回一次性连接
// （见 withSessionConn），那是"只问发了哪几句"那批闸门的走法。
//
// §6.20.6 那条「收尾排 defer」的桩在这里第一次真的承重：会话模式下这条连接出函数不丢，
// `SET SHOWPLAN_TEXT OFF` 漏发的话，症状是这一页之后每一次执行都只返回计划文本。
func (v *View) executePlan(ctx context.Context, sess *pageSession, driver, dsn string, req planRequest, p *config.ConnectionProfile, scope string, rowLimit int) ([]ResultSet, error) {
	var results []ResultSet
	err := withSessionConn(ctx, sess, driver, dsn, p, scope, func(conn sessionExecer) error {
		for _, stmt := range req.Setup {
			if _, err := conn.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("%s 没能开启: %w", stmt, err)
			}
		}
		// 收尾排在这里而不是写在成功分支里：今天这条连接出函数就丢，OFF 看着多余，
		// 但 §6.20.2 ② 已拍板"每页签独占一条物理连接"，那一天 SHOWPLAN 留在会话里
		// 会让之后每一次执行都只返回计划——症状是"查询结果突然变成一串文本"。
		defer func() {
			for _, stmt := range req.Teardown {
				_, _ = conn.ExecContext(context.Background(), stmt)
			}
		}()
		for i, stmt := range req.Run {
			rows, err := conn.QueryContext(ctx, stmt, req.argFor(i)...)
			if err != nil {
				return fmt.Errorf("第 %d 条语句（%s）取计划失败: %w", i+1, statementPreview(req.Origins[i]), err)
			}
			sets, err := readSQLResults(rows, rowLimit)
			rows.Close()
			if err != nil {
				return fmt.Errorf("第 %d 条语句（%s）的计划读不出来: %w", i+1, statementPreview(req.Origins[i]), err)
			}
			// 来源记的是**用户写的那条**而不是发出去的 EXPLAIN：这一格要给的是
			// "这是哪条语句的计划"，前缀是本工具加的，不该反过来占掉用户的文案。
			attachStatementOrigin(sets, i+1, req.Origins[i])
			results = append(results, sets...)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return results, nil
}
