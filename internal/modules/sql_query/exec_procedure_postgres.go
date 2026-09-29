package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"db_ops_studio/internal/config"
)

// PostgreSQL 是第四种 OUT 形态（§6.12.3 把它单列为 V2），与已写的三家没有共同子集：
//
//	MSSQL ：OUT 是**批次里最后一条 SELECT** —— readProcedureBatch 靠"最后一段"把回读挑出来
//	MySQL ：OUT 是**会话变量** —— CALL 完再 SELECT @v 一遍
//	Oracle：OUT 是**绑定变量** —— 没有第二条语句
//	PG    ：OUT/INOUT 以**返回行的列**回来 —— 整个结果集就只有这一行，它就是 OUT 表
//
// 所以 PG 这一档有两处必须与三家不同，且都不只是"再加一个 case"：
//  1. **不能走 readProcedureBatch 的启发式**。那条规则说"最后一个行集是我们补的 SELECT"，
//     而 PG 的 CALL 只产生一个行集，且它就是 OUT；照搬会把 OUT 表当成主结果留在屏幕上。
//  2. **OUT 位不接收值**。PG 的 CALL 要求把 OUT 形参也写进实参表（缺了是签名不符），但那些
//     位置上的表达式**不参与求值**，官方手册建议写 NULL（写值"可能与未来的 PG 版本不兼容"）。
//     而函数（kind='f'）的 OUT 参数**根本不在调用签名里** —— 本弹窗只对过程开放，所以这里
//     一律按 CALL 的形态生成。
//
// 版本口径：**过程带 OUT 形参是 PG 14 才允许的**（PG 14 release notes: "Allow procedures to
// have OUT parameters"）；11～13 的过程不可能有 OUT，走不到本文件的回读分支。函数带 OUT 在
// 所有支持 prokind 的版本上都有，但函数不进这个弹窗（右键菜单只给 SchemaProcedure 开执行项）。

// readPostgresProcedureParameters 从 pg_proc 读形参定义。
//
// 定位优先用 oid（对象树带回来的那一个）：PG 允许同名**重载**，而 schema+名字定位在重载下
// 会命中多行 —— 那时宁可报错让用户从树上点具体那一个，也不替他挑一个（挑错就是执行到另一个
// 过程上，屏幕上还看不出来）。取不到 oid 时（手工构造的节点）退回名字定位，多行即报错。
func readPostgresProcedureParameters(ctx context.Context, conn *sql.Conn, node *SchemaNode) ([]procParamMeta, error) {
	schema := postgresNodeSchema(node)
	_, object := schemaObjectParts(node)
	object = firstNonEmptyString(strings.TrimSpace(node.RoutineName), object)
	oid := int64(node.ObjectID)
	if oid == 0 {
		resolved, err := resolvePostgresRoutineOID(ctx, conn, schema, object)
		if err != nil {
			return nil, err
		}
		oid = resolved
	}
	// 一行一个形参。三个数组要**逐个下标**取，不能指望它们长度一致：
	//   proargnames   可能为 NULL（一个形参都没命名）
	//   proargmodes   为 NULL ⇔ 全是 IN（文档明写），此时按 'i' 兜底
	//   proallargtypes 为 NULL ⇔ 全是 IN，此时参数类型在 **0 起下标** 的 proargtypes 里
	// 参数个数取这两个长度的较大者：有 OUT 时用 proallargtypes，没有时用 pronargs。
	rows, err := conn.QueryContext(ctx, `SELECT COALESCE(p.proargnames[g.i], '') AS arg_name,
       COALESCE(p.proargmodes[g.i], 'i')::text AS arg_mode,
       format_type(COALESCE(p.proallargtypes[g.i], p.proargtypes[g.i - 1]), NULL) AS arg_type
FROM pg_proc p
CROSS JOIN LATERAL generate_series(1, COALESCE(array_length(p.proallargtypes, 1), p.pronargs)) AS g(i)
WHERE p.oid = $1
ORDER BY g.i`, oid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var params []procParamMeta
	for rows.Next() {
		var (
			name     string
			mode     string
			typeName string
		)
		if err := rows.Scan(&name, &mode, &typeName); err != nil {
			return nil, err
		}
		if !postgresParamIsArgument(mode) {
			// TABLE 列（'t'）只是返回值里的列，不是实参：把它塞进参数表会让生成的
			// CALL 多出一个实参，服务器回的是"函数不存在"——一句看不懂的话。
			continue
		}
		params = append(params, procParamMeta{
			Name:      name,
			Type:      typeName,
			BaseType:  postgresProcBaseType(typeName),
			CharLen:   postgresProcCharLen(typeName),
			Direction: postgresParamDirection(mode),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(params) == 0 {
		return nil, fmt.Errorf("目录中没有 %s 的参数定义（可能无权限或该过程不带参数）", postgresProcQualifiedName(schema, object))
	}
	// 未命名形参在 PG 里是合法的（`CREATE PROCEDURE p(int)` 就没有名字），而参数表的
	// 校验要求每行有名字。按位置补一个 argN：PG 的实参是**按位置**对上的，这个名字
	// 只出现在界面上，不会进语句。
	for index := range params {
		if strings.TrimSpace(params[index].Name) == "" {
			params[index].Name = "arg" + strconv.Itoa(index+1)
		}
	}
	return params, nil
}

func resolvePostgresRoutineOID(ctx context.Context, conn *sql.Conn, schema, object string) (int64, error) {
	rows, err := conn.QueryContext(ctx, `SELECT p.oid
FROM pg_proc p
JOIN pg_namespace n ON n.oid = p.pronamespace
WHERE n.nspname = $1 AND p.proname = $2
ORDER BY p.oid`, schema, object)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var oids []int64
	for rows.Next() {
		var oid int64
		if err := rows.Scan(&oid); err != nil {
			return 0, err
		}
		oids = append(oids, oid)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	switch len(oids) {
	case 0:
		return 0, fmt.Errorf("在 schema %s 下找不到过程 %s", schema, object)
	case 1:
		return oids[0], nil
	default:
		return 0, fmt.Errorf("PostgreSQL 允许同名重载：%s 有 %d 个版本，请从对象树点到具体那一个再执行",
			postgresProcQualifiedName(schema, object), len(oids))
	}
}

// postgresParamIsArgument 报告 proargmodes 的某个字母是不是**实参**。
// 't'（TABLE 列）不是：它是返回值的一部分，写进 CALL 就多一个实参。
func postgresParamIsArgument(mode string) bool {
	switch strings.TrimSpace(mode) {
	case "t":
		return false
	default:
		return true
	}
}

// postgresParamDirection 把 proargmodes 的字母翻成弹窗的方向档。
// 'v'（VARIADIC）按 IN 走：它的类型是数组，实参写数组字面量，界面上与普通 IN 无差别。
func postgresParamDirection(mode string) int {
	switch strings.TrimSpace(mode) {
	case "o":
		return procParamOut
	case "b":
		return procParamInOut
	default:
		return procParamIn
	}
}

// postgresProcBaseType 取 format_type 输出里的基础类型名（小写、去掉长度精度），
// 供字面量那一档判断：numeric(18,2) → numeric、timestamp without time zone → 原样。
func postgresProcBaseType(typeName string) string {
	base := strings.TrimSpace(typeName)
	if open := strings.IndexByte(base, '('); open > 0 {
		base = strings.TrimSpace(base[:open])
	}
	return strings.ToLower(base)
}

// postgresProcCharLen 取字符类类型的长度上限（character varying(50) → 50），
// 用来在界面上拦"填得比列还长"。非字符类返回 0（不设限）。
func postgresProcCharLen(typeName string) int {
	base := postgresProcBaseType(typeName)
	switch base {
	case "character varying", "character", "varchar", "char", "bit", "bit varying":
	default:
		return 0
	}
	open := strings.IndexByte(typeName, '(')
	closeIndex := strings.IndexByte(typeName, ')')
	if open < 0 || closeIndex <= open+1 {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(typeName[open+1 : closeIndex]))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func postgresProcQualifiedName(schema, object string) string {
	if strings.TrimSpace(schema) == "" {
		return object
	}
	return schema + "." + object
}

// pgProcLiteral 是 PG 的 IN/INOUT 实参字面量。
//
// 先走公共那颗（保留"空值即 NULL"与各档校验），再改一处 PG 特有的形状：布尔。
// 公共那颗对非 Oracle 的布尔给的是裸 `1`/`0`，那在 T-SQL 与 MySQL 里对，在 PG 里会被
// 服务端当成**整数字面量** ⇒ 报「过程不存在」。PG 的布尔输入收 '1'/'0' 与 'true'/'false'，
// 所以这里补一对引号。
func pgProcLiteral(param *execProcParam) (string, error) {
	literal, err := execProcLiteral(config.ProfilePostgres, param, false)
	if err != nil {
		return "", err
	}
	if literal != "NULL" && procIsBitType(procBaseType(param)) {
		return "'" + literal + "'", nil
	}
	return literal, nil
}

// pgCastType 交回实参要显式转换到的类型串。
// 每个实参都带 `::type`：一是让重载按声明解析（不带就是"函数不唯一"），
// 二是让脚本里那一行**所见即所执行**——服务端按这个类型解析文本。
func pgCastType(param *execProcParam) string {
	if param == nil {
		return ""
	}
	return strings.TrimSpace(param.Type)
}

// pgScript 生成可以脱离弹窗跑的调用脚本（「复制脚本」与「在查询页签中打开」用它）。
//
// 与另外三家的脚本不同，这里**不需要补回读语句**：OUT 值就在 CALL 交回的那一行里。
// OUT 位按手册建议写 NULL（带 `::类型`，让重载也能定下来）。
func (call execProcedureCall) pgScript() (string, error) {
	arguments := make([]string, 0, len(call.Params))
	for _, param := range call.Params {
		if param == nil {
			continue
		}
		cast := pgCastType(param)
		if param.Direction == procParamOut {
			// 手册：绑定到 OUT 的实参不求值，建议传 NULL；值由返回行给出。
			arguments = append(arguments, "NULL::"+cast)
			continue
		}
		// 历史那一份（hideValues）连字面量都不生成：抹值只要一个 ?，不必先按值算一遍
		// 再丢掉，也不必因为"某个值在 PG 那边算不出合法字面量"就整行记不上账。
		// `?::text` 与另外三家一样是跑不通的——这一行是账本，不是可重跑的脚本。
		literal := procedureHistoryMask
		if !call.hideValues {
			value, err := pgProcLiteral(param)
			if err != nil {
				return "", err
			}
			literal = value
		}
		arguments = append(arguments, literal+"::"+cast)
	}
	return fmt.Sprintf("CALL %s(%s);", call.Object, strings.Join(arguments, ", ")), nil
}

// pgBoundCall 生成**执行**用的语句与绑定值。
//
// 执行走绑定、脚本走字面量，两条路的差别只在"值怎么进去"：语句的**形状**（哪些位置是
// 实参、OUT 位写 NULL、每个位置带 ::类型）必须一模一样，否则剪贴板里的东西与真正执行的
// 不是一件事。所以两处都从 call.Params 一路生成，PG 的实参顺序即形参顺序。
func (call execProcedureCall) pgBoundCall() (string, []any, error) {
	arguments := make([]string, 0, len(call.Params))
	args := make([]any, 0, len(call.Params))
	slot := 0
	for _, param := range call.Params {
		if param == nil {
			continue
		}
		cast := pgCastType(param)
		if param.Direction == procParamOut {
			arguments = append(arguments, "NULL::"+cast)
			continue
		}
		slot++
		arguments = append(arguments, fmt.Sprintf("$%d::%s", slot, cast))
		if strings.TrimSpace(param.Value) == "" {
			// 空即 NULL：与字面量那条路（execProcLiteral 的"空值一律按 NULL"）同一条口径，
			// 否则同一格值在脚本里是 NULL、在执行里是空串。
			args = append(args, nil)
			continue
		}
		args = append(args, strings.TrimSpace(param.Value))
	}
	return fmt.Sprintf("CALL %s(%s)", call.Object, strings.Join(arguments, ", ")), args, nil
}

// runProcedurePostgres 执行一次调用并回读输出参数。
func runProcedurePostgres(ctx context.Context, conn *sql.Conn, call execProcedureCall, limit int) (execProcedureOutcome, error) {
	var outcome execProcedureOutcome
	statement, args, err := call.pgBoundCall()
	if err != nil {
		return outcome, err
	}
	rows, err := conn.QueryContext(ctx, statement, args...)
	if err != nil {
		return outcome, err
	}
	defer rows.Close()
	outs := call.outs()
	if len(outs) == 0 {
		outcome.Result, err = readSQLResult(rows, limit)
		return outcome, err
	}
	wide, err := readSQLResult(rows, 0)
	if err != nil {
		return outcome, err
	}
	outcome.Out = narrowPostgresOutParams(wide, outs)
	return outcome, nil
}

// narrowPostgresOutParams 把 CALL 交回的那一行转成「参数 / 值」两列，与另外三家的
// 回读形状对齐（界面只需要一套渲染）。
//
// 这里**按位置对**而不是按列名：PG 的返回行列名就是形参名，看起来可以按名字配对，但
// 未命名形参的列名是 `column1` 这类占位，按名字对就会配不上。位置则是有文档保证的
// ——返回行里就是那些 OUT/INOUT 形参，按声明顺序。
func narrowPostgresOutParams(wide ResultSet, outs []*execProcParam) ResultSet {
	narrow := ResultSet{Columns: []ResultColumn{{Name: "参数"}, {Name: "值"}}}
	for index, param := range outs {
		value := "NULL"
		if len(wide.Rows) > 0 && index < len(wide.Rows[0]) && wide.Rows[0][index] != "" {
			value = wide.Rows[0][index]
		}
		narrow.Rows = append(narrow.Rows, []string{procParamDisplayName(param), value})
	}
	return narrow
}
