package sql_query

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"db_ops_studio/internal/config"
)

const (
	sqlSpace      = byte(32)
	sqlTab        = byte(9)
	sqlLF         = byte(10)
	sqlCR         = byte(13)
	sqlSemicolon  = byte(59)
	sqlDash       = byte(45)
	sqlSlash      = byte(47)
	sqlStar       = byte(42)
	sqlApostrophe = byte(39)
	sqlQuote      = byte(34)
	sqlLBracket   = byte(91)
	sqlRBracket   = byte(93)
	sqlBacktick   = byte(96)
	sqlDollar     = byte(36)
	sqlHash       = byte(35)
	sqlBackslash  = byte(92)
)

type sqlDialect uint8

const (
	sqlDialectGeneric sqlDialect = iota
	sqlDialectMSSQL
	sqlDialectOracle
	sqlDialectMySQL
	sqlDialectPostgres
)

// sqlScript 是一次点击要送出去的脚本，连同它**在编辑器里的位置**。
//
// 位置是 §6.20.11 这一档新加的意义：切分器交回的是「这段文本里的第几条语句」，
// 而用户是看着行号栏去找那一行的。两者的单位不一样——选区执行时送出去的是全文
// 中间裁下来的一截，按它自己数行会把屏幕上第 40 行报成第 1 行。所以这里同时带上
// 编辑器全文（Source，行列的标尺）与起点（Base）。
//
// 三个字段都必须在**点击那一刻、UI 线程上**取好再带进协程：执行是后台跑的，
// 那时再去读 page.Editor 就是与 UI 线程抢一个活对象（§6.20 那族线程纪律）。
type sqlScript struct {
	// Text 是真正发给数据库的文本：选区或全文，两端裁过空白。
	Text string
	// Base 是 Text[0] 在 Source 里的字节偏移。全文执行时它是打头那段空白的长度。
	Base int
	// Source 是行列的标尺（编辑器全文）。为空表示这次执行没有页签来源，
	// 此时按 Text 自己数行——测试夹具与单句入口就是这一档。
	Source string
}

// ruler 是数行号用的那段文本。
func (s sqlScript) ruler() string {
	if s.Source != "" {
		return s.Source
	}
	return s.Text
}

// lineCol 把一条语句在 Text 里的字节偏移换算成编辑器里的 1 基行号与列号。
// 列按 rune 数（中文表名与注释是常态，按字节数会偏出两三格）。
func (s sqlScript) lineCol(offset int) (int, int) {
	return lineColumnAt(s.ruler(), s.Base+offset)
}

// lineColumnAt 数 text[:offset] 里的换行。**只认 '\n'**：gvcode 的行模型
// （third_party/gvcode/buffer/line.go 的 `lineBreak = '\n'`）与本项目的行号栏
// （view.go 的 `strings.Count(content, "\n") + 1`）都只认 LF，把孤立 CR 也算一行
// 会让报出的行号与用户正看着的那一栏对不上——那比不报更糟。CRLF 不受影响，
// 每个 CRLF 里正好含一个 LF。
func lineColumnAt(text string, offset int) (int, int) {
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	line := 1 + strings.Count(text[:offset], "\n")
	start := strings.LastIndexByte(text[:offset], '\n') + 1
	return line, 1 + utf8.RuneCountInString(text[start:offset])
}

// byteOffsetOfRune 把编辑器给的 rune 下标换算成字节下标（越界按两端夹取）。
// gvcode 的 Selection/SetCaret 交回的是 rune 偏移，而切分器是逐字节的，
// 两套单位混在一处就是这一档最容易错出来的地方。
func byteOffsetOfRune(text string, runeIdx int) int {
	if runeIdx <= 0 {
		return 0
	}
	var n int
	for i := range text {
		if n == runeIdx {
			return i
		}
		n++
	}
	return len(text)
}

// leadingSpaceBytes 返回 s 打头那段空白的字节数。用 unicode.IsSpace 而不是自己
// 列一张 ASCII 表：TrimSpace 用的是同一个集合，两者不一致时裁完的文本第一个字节
// 就不再落在算出来的偏移上（NBSP 是两个字节）。
func leadingSpaceBytes(s string) int {
	return len(s) - len(strings.TrimLeftFunc(s, unicode.IsSpace))
}

// executionSQLScript 在 UI 线程上拍下这次要跑的文本与它在编辑器里的位置。
func executionSQLScript(page *QueryPage) sqlScript {
	if page == nil {
		return sqlScript{}
	}
	full := page.Editor.Text()
	start, end := page.Editor.Selection()
	if start != end {
		if start > end {
			start, end = end, start
		}
		runes := []rune(full)
		if start < 0 {
			start = 0
		}
		if end > len(runes) {
			end = len(runes)
		}
		if start < end {
			sel := string(runes[start:end])
			if trimmed := strings.TrimSpace(sel); trimmed != "" {
				return sqlScript{
					Text:   trimmed,
					Base:   byteOffsetOfRune(full, start) + leadingSpaceBytes(sel),
					Source: full,
				}
			}
		}
	}
	return sqlScript{
		Text:   strings.TrimSpace(full),
		Base:   leadingSpaceBytes(full),
		Source: full,
	}
}

// executionSQLText returns the selected SQL when the editor has a non-empty
// selection; otherwise it falls back to the whole editor content.
func executionSQLText(page *QueryPage) string {
	return executionSQLScript(page).Text
}

// splitSQLStatements splits a script into executable statements while keeping
// semicolons inside strings, quoted identifiers and comments intact.
//
// 状态机按「哪个方言用什么包标识符/字符串」来枚举，不是按方言分支：
// '…' 与 "…" 各家通用，[…] 是 T-SQL 的引用标识符，`…` 是 MySQL 的，
// $tag$…$tag$ 是 PostgreSQL 的美元引用。少一档的后果不是报错而是**从分号处
// 把一条语句劈成两条**——美元引用里的过程体通常以分号结尾，劈开之后第一句
// 根本不能执行。
//
// 只有 MySQL 的两档例外，必须按方言开：# 是 MySQL 的行注释，但对 T-SQL 来说
// #temp / ##global 是再普通不过的表名，PG 里 # 还是运算符（inet#inet、#>'{}'）；
// 反过来，反斜杠在 MySQL 的字符串里是转义符，在 PG/MSSQL 里却只是字面量。
// 所以这两档不能并进上面那句「通用枚举」：无条件打开 #，SELECT * FROM #tmp;
// 的结束分号会被当成注释吃掉，后面的语句全粘成一条；无条件打开反斜杠，
// PG 的 'a\' 会在引号处提前结束，两条语句之间的内容被吞进字符串里。
func splitSQLStatements(text string, mysqlDialect bool) []string {
	dialect := sqlDialectGeneric
	if mysqlDialect {
		dialect = sqlDialectMySQL
	}
	return splitSQLStatementsDialect(text, dialect)
}

func splitSQLStatementsForProfile(text string, profileType config.ProfileType) []string {
	return splitSQLStatementsDialect(text, sqlDialectForProfile(profileType))
}

func sqlDialectForProfile(profileType config.ProfileType) sqlDialect {
	switch profileType {
	case config.ProfileMSSQL:
		return sqlDialectMSSQL
	case config.ProfileOracle:
		return sqlDialectOracle
	case config.ProfileMySQL:
		return sqlDialectMySQL
	case config.ProfilePostgres:
		return sqlDialectPostgres
	default:
		return sqlDialectGeneric
	}
}

func splitSQLStatementsDialect(text string, dialect sqlDialect) []string {
	spans := splitSQLStatementSpansDialect(text, dialect)
	if len(spans) == 0 {
		return nil
	}
	stmts := make([]string, 0, len(spans))
	for _, sp := range spans {
		stmts = append(stmts, sp.Text)
	}
	return stmts
}

// statementSpan 是一条可执行语句，连同它**在传给切分器的那段文本里**的字节起点。
type statementSpan struct {
	Text string
	// Start 是 Text[0] 在原文里的字节偏移（前导空白已跳过）。
	//
	// 只有起点、没有终点：批分隔符那一档会把整行字节**丢掉**——MySQL 的
	// `DELIMITER $$` 行与 T-SQL 的 `GO` 行都不进语句文本，于是缓冲区不是原文的
	// 连续片段，按「起点 + 长度」回推出来的终点会落进语句中间（现成的例子是
	// script_exec_test.go 里那条 MySQL DELIMITER 用例）。行号只用到起点；
	// 真要画错误高亮框时，得另外按连续区间记终点，而不是凑一个近似值。
	Start int
}

// splitSQLStatementSpansForProfile 是要报行号的那条入口：执行循环用它的输出，
// 取计划与其余调用方继续用只交回文本的那一层。
func splitSQLStatementSpansForProfile(text string, profileType config.ProfileType) []statementSpan {
	return splitSQLStatementSpansDialect(text, sqlDialectForProfile(profileType))
}

func splitSQLStatementSpansDialect(text string, dialect sqlDialect) []statementSpan {
	// 偏移一律相对**调用方给的那段文本**，所以先记下顶部要裁掉的空白有多长。
	lead := leadingSpaceBytes(text)
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var (
		spans          []statementSpan
		buf            strings.Builder
		inSingleQuote  bool
		inDoubleQuote  bool
		inBracket      bool
		inBacktick     bool
		inLineComment  bool
		inBlockComment bool
		dollarTag      string
		delimiter      = ";"
		oracleBlock    bool
		batchStart     int
		// i 声明在这里而不是 for 的子句里：下面的 put 要读到它当前的值，
		// 而 for 子句里声明的名字对先写好的闭包不可见。
		i int
		// stmtStart 是本条语句第一个非空白字节在 text 里的偏移，-1 = 还没遇到。
		// 记的是"第一个非空白字节"而不是"缓冲区起点 + 前导空白长度"：后者在打头
		// 几行被批分隔符吃掉的情况下会算偏（见 statementSpan.Start 那段）。
		stmtStart = -1
	)
	// put 写入 text[i:i+n]。n 个字节一起写是因为状态机在一轮里会连着消耗
	// 一个双字符记号（`--`、`/*`、`''`、反斜杠转义、`$tag$`），拆成两次写
	// 就得在每个点上重新判断"这是第几个字节"。
	put := func(n int) {
		if stmtStart < 0 {
			chunk := text[i : i+n]
			if trimmed := strings.TrimLeftFunc(chunk, unicode.IsSpace); len(trimmed) > 0 {
				stmtStart = i + len(chunk) - len(trimmed)
			}
		}
		buf.WriteString(text[i : i+n])
	}
	flush := func() {
		if stmt := strings.TrimSpace(buf.String()); stmt != "" && stmtStart >= 0 {
			spans = append(spans, statementSpan{Text: stmt, Start: lead + stmtStart})
		}
		buf.Reset()
		stmtStart = -1
		oracleBlock = false
	}
	for ; i < len(text); i++ {
		c := text[i]
		next := byte(0)
		if i+1 < len(text) {
			next = text[i+1]
		}
		if !inSingleQuote && !inDoubleQuote && !inBracket && !inBacktick &&
			!inLineComment && !inBlockComment && dollarTag == "" &&
			(i == 0 || text[i-1] == sqlLF) {
			lineEnd := strings.IndexByte(text[i:], sqlLF)
			if lineEnd < 0 {
				lineEnd = len(text) - i
			}
			line := text[i : i+lineEnd]
			if dialect == sqlDialectMySQL {
				if nextDelimiter, ok := mysqlDelimiterDirective(line); ok {
					delimiter = nextDelimiter
					i += lineEnd - 1
					continue
				}
			}
			if dialect == sqlDialectOracle && isOracleSlashLine(line) {
				flush()
				i += lineEnd - 1
				continue
			}
			if dialect == sqlDialectMSSQL {
				if repeat, ok := mssqlGoLine(line); ok {
					flush()
					if repeat > 1 && batchStart < len(spans) {
						batch := append([]statementSpan(nil), spans[batchStart:]...)
						for n := 1; n < repeat; n++ {
							spans = append(spans, batch...)
						}
					}
					batchStart = len(spans)
					i += lineEnd - 1
					continue
				}
			}
		}
		switch {
		case inLineComment:
			put(1)
			if c == sqlLF {
				inLineComment = false
			}
		case inBlockComment:
			if c == sqlStar && next == sqlSlash {
				put(2)
				i++
				inBlockComment = false
			} else {
				put(1)
			}
		case dollarTag != "":
			if c == sqlDollar && strings.HasPrefix(text[i:], dollarTag) {
				put(len(dollarTag))
				i += len(dollarTag) - 1
				dollarTag = ""
			} else {
				put(1)
			}
		case inSingleQuote:
			if dialect == sqlDialectMySQL && c == sqlBackslash {
				// MySQL 默认让反斜杠转义下一字节：'a\'; SELECT …' 里的引号是字符串
				// 内容，不是收尾。不连着吃掉下一字节就会在这里断串。
				if i+1 < len(text) {
					put(2)
					i++
				} else {
					put(1)
				}
				continue
			}
			if c == sqlApostrophe {
				if next == sqlApostrophe {
					put(2)
					i++
				} else {
					put(1)
					inSingleQuote = false
				}
			} else {
				put(1)
			}
		case inDoubleQuote:
			if dialect == sqlDialectMySQL && c == sqlBackslash {
				if i+1 < len(text) {
					put(2)
					i++
				} else {
					put(1)
				}
				continue
			}
			if c == sqlQuote {
				if next == sqlQuote {
					put(2)
					i++
				} else {
					put(1)
					inDoubleQuote = false
				}
			} else {
				put(1)
			}
		case inBracket:
			if c == sqlRBracket {
				if next == sqlRBracket {
					put(2)
					i++
				} else {
					put(1)
					inBracket = false
				}
			} else {
				put(1)
			}
		case inBacktick:
			if c == sqlBacktick {
				if next == sqlBacktick {
					put(2)
					i++
				} else {
					put(1)
					inBacktick = false
				}
			} else {
				put(1)
			}
		default:
			if delimiter != ";" && strings.HasPrefix(text[i:], delimiter) {
				flush()
				i += len(delimiter) - 1
				continue
			}
			switch {
			case c == sqlDash && next == sqlDash:
				put(2)
				i++
				inLineComment = true
			case c == sqlSlash && next == sqlStar:
				put(2)
				i++
				inBlockComment = true
			case dialect == sqlDialectMySQL && c == sqlHash:
				// MySQL 的另一种行注释。# 后面的分号属于注释，不能在这里断句，
				// 否则注释掉的 SQL 会被当成独立语句发给服务器。
				put(1)
				inLineComment = true
			case c == sqlApostrophe:
				put(1)
				inSingleQuote = true
			case c == sqlQuote:
				put(1)
				inDoubleQuote = true
			case c == sqlLBracket:
				put(1)
				inBracket = true
			case c == sqlBacktick:
				put(1)
				inBacktick = true
			case c == sqlDollar:
				// 只有真正的 $tag$ 开串才改变状态；`$1` 这类占位符要原样写回。
				if dialect != sqlDialectMySQL {
					if tag := dollarQuoteTagAt(text, i); tag != "" {
						put(len(tag))
						i += len(tag) - 1
						dollarTag = tag
						continue
					}
				}
				put(1)
			case c == sqlSemicolon && delimiter == ";" &&
				dialect == sqlDialectOracle && isOraclePLSQLStatement(buf.String()):
				put(1)
				oracleBlock = true
			case c == sqlSemicolon && delimiter == ";":
				flush()
			default:
				if dialect == sqlDialectOracle && !oracleBlock && isOraclePLSQLStatement(buf.String()) {
					oracleBlock = true
				}
				put(1)
			}
		}
	}
	flush()
	return spans
}

func mysqlDelimiterDirective(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	fields := strings.Fields(trimmed)
	if len(fields) < 2 || !strings.EqualFold(fields[0], "DELIMITER") {
		return "", false
	}
	delim := strings.TrimSpace(trimmed[len(fields[0]):])
	if delim == "" {
		return "", false
	}
	return delim, true
}

func isOracleSlashLine(line string) bool {
	return strings.TrimSpace(line) == "/"
}

func mssqlGoLine(line string) (int, bool) {
	trimmed := strings.TrimSpace(line)
	if comment := strings.Index(trimmed, "--"); comment >= 0 {
		trimmed = strings.TrimSpace(trimmed[:comment])
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "GO") || len(fields) > 2 {
		return 0, false
	}
	if len(fields) == 1 {
		return 1, true
	}
	var repeat int
	for i := 0; i < len(fields[1]); i++ {
		if fields[1][i] < '0' || fields[1][i] > '9' {
			return 0, false
		}
		repeat = repeat*10 + int(fields[1][i]-'0')
	}
	if repeat < 1 {
		return 0, false
	}
	return repeat, true
}

func isOraclePLSQLStatement(stmt string) bool {
	keyword := firstSQLKeyword(stmt)
	if keyword == "BEGIN" || keyword == "DECLARE" {
		return true
	}
	if keyword != "CREATE" {
		return false
	}
	for _, word := range scanSQLWords(stmt) {
		switch word.Word {
		case "PROCEDURE", "FUNCTION", "PACKAGE", "TRIGGER", "TYPE":
			return true
		}
	}
	return false
}

// dollarQuoteTagAt 判断 text[i] 处是不是 PostgreSQL 美元引用的开串标记。
// 合法形态是 $$ 或 $tag$（tag 为字母/数字/下划线，且不能全是数字——那属于
// $1 这类位置参数，不是开串）。返回标记本身（含两端 $），不是开串则返回空。
func dollarQuoteTagAt(text string, i int) string {
	if i < 0 || i >= len(text) || text[i] != sqlDollar {
		return ""
	}
	j := i + 1
	if j >= len(text) {
		return ""
	}
	if text[j] == sqlDollar {
		return "$$"
	}
	digitsOnly := true
	for j < len(text) && isDollarTagByte(text[j]) {
		if !('0' <= text[j] && text[j] <= '9') {
			digitsOnly = false
		}
		j++
	}
	// `$1` 后面跟的不是 $：整串里没有闭合标记时，$1 只是位置参数。
	if digitsOnly || j >= len(text) || text[j] != sqlDollar {
		return ""
	}
	return text[i : j+1]
}

func isDollarTagByte(c byte) bool {
	return c == '_' || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9')
}

// executionSummary 是一次执行留下的计数。
//
// RowsAffected 只累加**写语句**（非查询分派）的结果：DDL 在多数驱动上返回 0，
// 对 CREATE TABLE 报「影响 0 行」是假话；DML 记的是条数，用来决定文案要不要提
// 影响行数、以及混合脚本里「另有 N 条写语句」这句要不要出现。
//
// 2026-09-23 之前这里的影响行数在调用处被 `_` 接掉，执行 UPDATE 后用户只能看到
// 「执行成功: 耗时 N ms」——改了几行是无从判断的。
type executionSummary struct {
	Statements   int
	DML          int
	RowsAffected int64
	ResultSets   int
}

type sqlWordToken struct {
	Word           string
	Depth          int
	ClosedTopLevel bool
}

func scanSQLWords(stmt string) []sqlWordToken {
	return scanSQLWordsDialect(stmt, sqlDialectGeneric)
}

func scanSQLWordsDialect(stmt string, dialect sqlDialect) []sqlWordToken {
	var words []sqlWordToken
	depth := 0
	closedTopLevel := false
	for i := 0; i < len(stmt); {
		c := stmt[i]
		next := byte(0)
		if i+1 < len(stmt) {
			next = stmt[i+1]
		}
		switch {
		case c == sqlDash && next == sqlDash:
			i += 2
			for i < len(stmt) && stmt[i] != sqlLF {
				i++
			}
		case c == sqlSlash && next == sqlStar:
			i += 2
			for i+1 < len(stmt) && !(stmt[i] == sqlStar && stmt[i+1] == sqlSlash) {
				i++
			}
			if i+1 < len(stmt) {
				i += 2
			}
		case dialect == sqlDialectMySQL && c == sqlHash:
			i++
			for i < len(stmt) && stmt[i] != sqlLF {
				i++
			}
		case c == sqlApostrophe:
			i++
			for i < len(stmt) {
				if dialect == sqlDialectMySQL && stmt[i] == sqlBackslash {
					if i+1 < len(stmt) {
						i += 2
					} else {
						i++
					}
					continue
				}
				if stmt[i] == sqlApostrophe {
					if i+1 < len(stmt) && stmt[i+1] == sqlApostrophe {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case c == sqlQuote:
			i++
			for i < len(stmt) {
				if dialect == sqlDialectMySQL && stmt[i] == sqlBackslash {
					if i+1 < len(stmt) {
						i += 2
					} else {
						i++
					}
					continue
				}
				if stmt[i] == sqlQuote {
					if i+1 < len(stmt) && stmt[i+1] == sqlQuote {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case c == sqlLBracket:
			i++
			for i < len(stmt) {
				if stmt[i] == sqlRBracket {
					if i+1 < len(stmt) && stmt[i+1] == sqlRBracket {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case c == sqlBacktick:
			i++
			for i < len(stmt) {
				if stmt[i] == sqlBacktick {
					if i+1 < len(stmt) && stmt[i+1] == sqlBacktick {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case c == sqlDollar && dialect != sqlDialectMySQL:
			if tag := dollarQuoteTagAt(stmt, i); tag != "" {
				if end := strings.Index(stmt[i+len(tag):], tag); end >= 0 {
					i += len(tag) + end + len(tag)
					continue
				}
			}
			i++
		case c == '(':
			depth++
			i++
		case c == ')':
			if depth > 0 {
				depth--
				if depth == 0 {
					closedTopLevel = true
				}
			}
			i++
		case isSQLWordByte(c):
			start := i
			for i < len(stmt) && isSQLWordByte(stmt[i]) {
				i++
			}
			words = append(words, sqlWordToken{
				Word:           strings.ToUpper(stmt[start:i]),
				Depth:          depth,
				ClosedTopLevel: closedTopLevel,
			})
			closedTopLevel = false
		default:
			i++
		}
	}
	return words
}

func isSQLWordByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') || c == '_' || c == '$'
}

func firstSQLKeyword(stmt string) string {
	return firstSQLKeywordDialect(stmt, sqlDialectGeneric)
}

func firstSQLKeywordDialect(stmt string, dialect sqlDialect) string {
	for _, word := range scanSQLWordsDialect(stmt, dialect) {
		if word.Depth == 0 {
			return word.Word
		}
	}
	return ""
}

func mainSQLKeyword(stmt string) string {
	return mainSQLKeywordDialect(stmt, sqlDialectGeneric)
}

func mainSQLKeywordDialect(stmt string, dialect sqlDialect) string {
	words := scanSQLWordsDialect(stmt, dialect)
	if len(words) == 0 {
		return ""
	}
	if words[0].Word != "WITH" {
		return words[0].Word
	}
	for _, word := range words[1:] {
		if word.Depth != 0 || !word.ClosedTopLevel {
			continue
		}
		switch word.Word {
		case "SELECT", "VALUES", "INSERT", "UPDATE", "DELETE", "MERGE",
			"REPLACE", "EXEC", "EXECUTE", "CALL":
			return word.Word
		}
	}
	// Keep the historical behavior for incomplete WITH text: it is still sent
	// through QueryContext so the database returns the syntax error.
	return "WITH"
}

type sqlStatementKind uint8

const (
	sqlStatementCommand sqlStatementKind = iota
	sqlStatementQuery
	sqlStatementDML
	sqlStatementDDL
)

func statementKindOf(stmt string) sqlStatementKind {
	return statementKindOfDialect(stmt, sqlDialectGeneric)
}

func statementKindOfDialect(stmt string, dialect sqlDialect) sqlStatementKind {
	keyword := mainSQLKeywordDialect(stmt, dialect)
	switch keyword {
	case "SELECT", "VALUES", "SHOW", "DESCRIBE", "DESC", "EXPLAIN",
		"EXEC", "EXECUTE", "CALL":
		return sqlStatementQuery
	case "INSERT", "UPDATE", "DELETE", "MERGE", "REPLACE":
		if hasTopLevelSQLWordDialect(stmt, "RETURNING", dialect) ||
			hasTopLevelSQLWordDialect(stmt, "OUTPUT", dialect) {
			return sqlStatementQuery
		}
		return sqlStatementDML
	case "CREATE", "ALTER", "DROP", "TRUNCATE", "GRANT", "REVOKE",
		"COMMENT", "RENAME", "ANALYZE", "VACUUM":
		return sqlStatementDDL
	default:
		return sqlStatementCommand
	}
}

func hasTopLevelSQLWord(stmt, want string) bool {
	return hasTopLevelSQLWordDialect(stmt, want, sqlDialectGeneric)
}

func hasTopLevelSQLWordDialect(stmt, want string, dialect sqlDialect) bool {
	for _, word := range scanSQLWordsDialect(stmt, dialect) {
		if word.Depth == 0 && word.Word == want {
			return true
		}
	}
	return false
}

func isQueryStatement(stmt string) bool {
	return statementKindOf(stmt) == sqlStatementQuery
}

// executeSQLStatementResultsDialect 跑一条语句。它收的是 sessionExecer 而不是
// *sql.Conn：事务开着时那一句必须发在 `*sql.Tx` 上（理由见 sessionExecer 那段实测），
// 换掉参数类型就让"发在连接上"与"发在事务里"共用同一份读结果集的代码。
//
// args 是 §6.20.14 那批绑定的值，按驱动各自的占位符约定排好（位置档按序、具名档为
// sql.NamedArg）；nil 就是这一条没有参数，走的还是 database/sql 那条不带参数的老路。
//
// **语句文本一个字都不许改**：这条路上的全部意义就在于文本原样发出去、值另走一条通道。
// 在这里拼字符串（把值写进 stmt）不是"另一种实现"，而是把本项要修的那个洞重新挖开。
func executeSQLStatementResultsDialect(ctx context.Context, conn sessionExecer, stmt string, rowLimit int, dialect sqlDialect, args []interface{}) ([]ResultSet, int64, error) {
	if statementKindOfDialect(stmt, dialect) == sqlStatementQuery {
		rows, err := conn.QueryContext(ctx, stmt, args...)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()
		results, err := readSQLResults(rows, rowLimit)
		if err != nil {
			return nil, 0, err
		}
		return results, 0, nil
	}
	res, err := conn.ExecContext(ctx, stmt, args...)
	if err != nil {
		return nil, 0, err
	}
	affected, _ := res.RowsAffected()
	return nil, affected, nil
}
