package sql_query

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"db_ops_studio/internal/config"
)

// 本文件是 §6.20 第 3 项「错误定位」的文案层。
//
// 这一族分两批落地。便宜那一半（语句序号／数据库错误码／已执行数）靠的是循环手里
// **本来就已经算出来的三样**，只是原来那一行 `return err` 把它们连着驱动原文一起丢回
// 调用方（§6.20.10）。贵的另一半（SQL 行号／列号）要的是切分器连偏移量一起交回来，
// 那一档在 §6.20.11 补上：`splitSQLStatementSpansDialect` 交回 `statementSpan`，
// `sqlScript` 把偏移量换算成编辑器里的行列，落进下面 `statementFailure` 的
// line／column 两格。

// statementFailure 是 executeQuery 失败分支留下的定位信息。
//
// 它是一个**载体**而不是改写：Error() 与 Unwrap() 都原样交回驱动那个错，所以既有的
// 判据一条都不受影响——`withSessionConn` 收尾用的 `err == nil`（口径 3）、
// 超时与「停止」那条 `errors.Is(err, context.Canceled)`、以及只断 `err != nil` 的闸门。
// 把定位信息拼进 Error() 也能跑，但那会让"错误值"变成"界面文案"，而协程里那份日志
// 与 UI 上那一行就会开始各说各话。
type statementFailure struct {
	// ordinal 是失败那条语句在本次脚本里的 1 基序号。它与结果集来源记账
	// （attachStatementOrigin）用的是**同一套编号**，所以"结果集 2 来自语句 1"与
	// "第 1/2 条失败"能对得上，不会一边 0 基一边 1 基。
	ordinal int
	// total 是本次脚本一共几条。只有 1 条时下面那一整段定位都不出现（见 executionFailureText）。
	total int
	// executed 是失败之前已经成功返回几条。取 summary.Statements 而不是 ordinal-1：
	// 一旦哪天要跳过某类语句（取计划那条路已经跳 USE/SET），ordinal-1 就会开始说谎。
	executed int
	// preview 是失败那条的一行摘要，由 statementPreview 压过（折叠空白、去尾分号、有长度上限）。
	preview string
	// line 与 column 是失败那条语句**在编辑器里**的 1 基行列，由 sqlScript 换算
	// （见 §6.20.11）。0 表示不可求：没有载体、单条语句那一档根本不填。
	// 行号按编辑器全文数，所以选区执行时它与用户正看着的行号栏是同一个数。
	line   int
	column int
	// code 是数据库自己的错误编号，取不到就是空串（见 databaseErrorCode 那张对照表）。
	code string
	// uncommitted 为真表示失败这一刻这一页挂着未提交的事务，于是 executed 那几条
	// 是**还在事务里**的——现场读法完全不同：可以整批回滚，而不是已经落盘。
	uncommitted bool
	err         error
}

func (f *statementFailure) Error() string { return f.err.Error() }
func (f *statementFailure) Unwrap() error { return f.err }

// databaseErrorCode 取驱动带上来的数据库错误编号，取不到返回空串。
//
// 四家逐个读过驱动本体（版本见 go.mod），结论是**只有两家需要在这里补**：
//
//   - go-mssqldb v1.7.2：`mssql.Error` 是**值类型**，`Error()` 只输出
//     `"mssql: " + Message`（error.go:26-28），编号在 Number 字段里、不在文本里。
//     它另备一组 SQLErrorNumber()/SQLErrorState()/... 访问器，结构体注释明写这一组
//     就是为了让调用方"不必直接 import 本包"（error.go:8-12）⇒ 这里按接口取，不引包。
//   - lib/pq v1.10.9：`*pq.Error` 的 `Error()` 只输出 `"pq: " + Message`（error.go:452），
//     SQLSTATE 在 Code 字段里，同样不在文本里；它有 `SQLState() string`（error.go:406）⇒ 同一条取法。
//   - go-sql-driver v1.8.1：`*mysql.MySQLError.Error()` 本身就是
//     `"Error 1146 (42S02): msg"`（errors.go:70-76）——编号与 SQLSTATE **已经在文本里**。
//     这一行在 material 上是 MaxLines=1，再补一份同样的数字只会把消息本体挤掉。
//   - go-ora v2.8.19：`*network.OracleError.Error()` 返回服务端原样发回、解码后的
//     ErrMsg（network/oracle_error.go:13-18，正常就是 `ORA-00942: ...`），编号也在文本里；
//     而 ErrCode 是字段、该类型没有任何访问器 ⇒ 要取就得 import 驱动的 network 子包。
//
// 所以这里不写方言分支，只写两个访问器接口：能在 MSSQL 的路上误命中 pq 那个接口的概率是零，
// 反过来也一样，因为这两个方法名各自只有一家驱动有。

type numberedSQLError interface {
	error
	SQLErrorNumber() int32
}

type statedSQLError interface {
	error
	SQLState() string
}

func databaseErrorCode(err error) string {
	var numbered numberedSQLError
	if errors.As(err, &numbered) {
		return strconv.FormatInt(int64(numbered.SQLErrorNumber()), 10)
	}
	var stated statedSQLError
	if errors.As(err, &stated) {
		return stated.SQLState()
	}
	return ""
}

// driverErrorCode 取「分类用」的数据库错误编号（§6.21.15 ④ 的对象树那一套判据在用）。
//
// 它与 databaseErrorCode 的**交付物不同**，所以两份都要留着，不是重复实现：
//   - databaseErrorCode 交给状态栏那一行**显示** ⇒ MySQL／Oracle 返回空串（编号已经在
//     驱动原文里，再补一份就是把消息本体挤掉，理由见上面那张对照表）；
//   - driverErrorCode 交给分类器**判档** ⇒ MySQL／Oracle 必须拿到号，只能从原文里摘。
//     这两家的 Error() 格式逐字写在上面那张表里（go.mod 钉着版本），摘法各用一条正则：
//     MySQL 是 `Error 1146 (42S02): …`／`Error 1146: …`（errors.go:70-76），Oracle 是
//     服务端原样发回、解码后的 `ORA-00942: …`（network/oracle_error.go:13-18）。
func driverErrorCode(err error, dialect config.ProfileType) string {
	if err == nil {
		return ""
	}
	if code := databaseErrorCode(err); code != "" {
		return code
	}
	switch dialect {
	case config.ProfileMySQL:
		if m := mysqlErrorNumberPattern.FindStringSubmatch(strings.TrimSpace(err.Error())); m != nil {
			return m[1]
		}
	case config.ProfileOracle:
		if m := oracleErrorCodePattern.FindStringSubmatch(err.Error()); m != nil {
			return m[1]
		}
	}
	return ""
}

var (
	mysqlErrorNumberPattern = regexp.MustCompile(`^Error (\d+)`)
	oracleErrorCodePattern  = regexp.MustCompile(`ORA-(\d{5})`)
)

// statementLocationText 是「第 N 行第 M 列」那一小截，取不到就交回空串（整段不出现）。
//
// 两格各自"是默认值就不说"：第 1 行与第 1 列是绝大多数脚本的起点，把它们报出来就是
// 在只有 1 行的页脚里放两个字。于是单行脚本上的第二句读成「第 11 列」、多行脚本上
// 从行首开始的那句读成「第 5 行」、两句都不是默认值才一起报。
// line 为 0（换算不出来）时整段不出现，与 code 为空不画 `[]` 同一档。
func statementLocationText(line, column int) string {
	if line <= 0 {
		return ""
	}
	switch {
	case line > 1 && column > 1:
		return fmt.Sprintf("第 %d 行第 %d 列", line, column)
	case line > 1:
		return fmt.Sprintf("第 %d 行", line)
	case column > 1:
		return fmt.Sprintf("第 %d 列", column)
	default:
		return ""
	}
}

// executionFailureText 是一次执行失败后状态栏那一行。
//
// 读的顺序是「哪儿 → 数据库说什么」，不是把驱动原文放最前：现场要先知道**这个脚本
// 断在哪一条**，因为断点之前那几条的处置方式（落盘了？还能回滚？）决定了下一步。
//
// 四条刻意不加东西的情况，同一条理由——那一格只有一行，多出来的字都要用可感的信息换：
//   - 只有一条语句时不报序号、不报摘要：整个编辑器就是那一条，序号恒为 1/1、
//     摘要就是用户正看着的那几行，两个都是零信息。
//   - executed 为 0 时不报「前面 0 条已执行」。
//   - code 为空时不报 `[]`（MySQL／Oracle 的编号在驱动原文里，见上面那张对照表）。
//   - 行列里等于默认值的那一格不说，见 statementLocationText。
func executionFailureText(err error) string {
	if err == nil {
		return ""
	}
	var f *statementFailure
	if !errors.As(err, &f) {
		return "查询失败: " + err.Error()
	}
	head := "查询失败"
	if f.code != "" {
		head += " [" + f.code + "]"
	}
	if f.total <= 1 {
		return head + ": " + f.err.Error()
	}
	where := fmt.Sprintf("第 %d/%d 条", f.ordinal, f.total)
	if f.preview != "" {
		where += "「" + f.preview + "」"
	}
	// 行列排在摘要**之后**：夹在「第 2/3 条」和引号中间会把两个限定语挤成一串括号，
	// 而摘要才是"哪一句"的主读信息，行列只是它起笔的位置。
	if loc := statementLocationText(f.line, f.column); loc != "" {
		where += "（" + loc + "）"
	}
	if f.executed > 0 {
		where += fmt.Sprintf("，前面 %d 条已执行", f.executed)
		if f.uncommitted {
			where += "（未提交）"
		}
	}
	return head + ": " + where + " · " + f.err.Error()
}
