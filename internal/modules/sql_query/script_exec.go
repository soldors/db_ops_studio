package sql_query

import (
	"context"
	"strings"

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

// executionSQLText returns the selected SQL when the editor has a non-empty
// selection; otherwise it falls back to the whole editor content.
func executionSQLText(page *QueryPage) string {
	if page == nil {
		return ""
	}
	text := page.Editor.Text()
	start, end := page.Editor.Selection()
	if start != end {
		if start > end {
			start, end = end, start
		}
		runes := []rune(text)
		if start < 0 {
			start = 0
		}
		if end > len(runes) {
			end = len(runes)
		}
		if start < end {
			if selected := strings.TrimSpace(string(runes[start:end])); selected != "" {
				return selected
			}
		}
	}
	return strings.TrimSpace(text)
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
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var (
		stmts          []string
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
	)
	flush := func() {
		if stmt := strings.TrimSpace(buf.String()); stmt != "" {
			stmts = append(stmts, stmt)
		}
		buf.Reset()
		oracleBlock = false
	}
	for i := 0; i < len(text); i++ {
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
					if repeat > 1 && batchStart < len(stmts) {
						batch := append([]string(nil), stmts[batchStart:]...)
						for n := 1; n < repeat; n++ {
							stmts = append(stmts, batch...)
						}
					}
					batchStart = len(stmts)
					i += lineEnd - 1
					continue
				}
			}
		}
		switch {
		case inLineComment:
			buf.WriteByte(c)
			if c == sqlLF {
				inLineComment = false
			}
		case inBlockComment:
			buf.WriteByte(c)
			if c == sqlStar && next == sqlSlash {
				buf.WriteByte(next)
				i++
				inBlockComment = false
			}
		case dollarTag != "":
			buf.WriteByte(c)
			if c == sqlDollar && strings.HasPrefix(text[i:], dollarTag) {
				buf.WriteString(dollarTag[1:])
				i += len(dollarTag) - 1
				dollarTag = ""
			}
		case inSingleQuote:
			buf.WriteByte(c)
			if dialect == sqlDialectMySQL && c == sqlBackslash {
				// MySQL 默认让反斜杠转义下一字节：'a\'; SELECT …' 里的引号是字符串
				// 内容，不是收尾。不连着吃掉下一字节就会在这里断串。
				if i+1 < len(text) {
					buf.WriteByte(text[i+1])
					i++
				}
				continue
			}
			if c == sqlApostrophe {
				if next == sqlApostrophe {
					buf.WriteByte(next)
					i++
				} else {
					inSingleQuote = false
				}
			}
		case inDoubleQuote:
			buf.WriteByte(c)
			if dialect == sqlDialectMySQL && c == sqlBackslash {
				if i+1 < len(text) {
					buf.WriteByte(text[i+1])
					i++
				}
				continue
			}
			if c == sqlQuote {
				if next == sqlQuote {
					buf.WriteByte(next)
					i++
				} else {
					inDoubleQuote = false
				}
			}
		case inBracket:
			buf.WriteByte(c)
			if c == sqlRBracket {
				if next == sqlRBracket {
					buf.WriteByte(next)
					i++
				} else {
					inBracket = false
				}
			}
		case inBacktick:
			buf.WriteByte(c)
			if c == sqlBacktick {
				if next == sqlBacktick {
					buf.WriteByte(next)
					i++
				} else {
					inBacktick = false
				}
			}
		default:
			if delimiter != ";" && strings.HasPrefix(text[i:], delimiter) {
				flush()
				i += len(delimiter) - 1
				continue
			}
			switch {
			case c == sqlDash && next == sqlDash:
				buf.WriteByte(c)
				buf.WriteByte(next)
				i++
				inLineComment = true
			case c == sqlSlash && next == sqlStar:
				buf.WriteByte(c)
				buf.WriteByte(next)
				i++
				inBlockComment = true
			case dialect == sqlDialectMySQL && c == sqlHash:
				// MySQL 的另一种行注释。# 后面的分号属于注释，不能在这里断句，
				// 否则注释掉的 SQL 会被当成独立语句发给服务器。
				buf.WriteByte(c)
				inLineComment = true
			case c == sqlApostrophe:
				buf.WriteByte(c)
				inSingleQuote = true
			case c == sqlQuote:
				buf.WriteByte(c)
				inDoubleQuote = true
			case c == sqlLBracket:
				buf.WriteByte(c)
				inBracket = true
			case c == sqlBacktick:
				buf.WriteByte(c)
				inBacktick = true
			case c == sqlDollar:
				// 只有真正的 $tag$ 开串才改变状态；`$1` 这类占位符要原样写回。
				if dialect != sqlDialectMySQL {
					if tag := dollarQuoteTagAt(text, i); tag != "" {
						buf.WriteString(tag)
						i += len(tag) - 1
						dollarTag = tag
						continue
					}
				}
				buf.WriteByte(c)
			case c == sqlSemicolon && delimiter == ";" &&
				dialect == sqlDialectOracle && isOraclePLSQLStatement(buf.String()):
				buf.WriteByte(c)
				oracleBlock = true
			case c == sqlSemicolon && delimiter == ";":
				flush()
			default:
				if dialect == sqlDialectOracle && !oracleBlock && isOraclePLSQLStatement(buf.String()) {
					oracleBlock = true
				}
				buf.WriteByte(c)
			}
		}
	}
	flush()
	return stmts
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

// 这三个执行器收的是 sessionExecer 而不是 *sql.Conn：事务开着时那一句必须发在
// `*sql.Tx` 上（理由见 sessionExecer 那段实测），换掉参数类型就让"发在连接上"与
// "发在事务里"共用同一份读结果集的代码，而不是抄两套执行器。
func executeSQLStatement(ctx context.Context, conn sessionExecer, stmt string, rowLimit int) (ResultSet, bool, int64, error) {
	results, affected, err := executeSQLStatementResults(ctx, conn, stmt, rowLimit)
	if err != nil {
		return ResultSet{}, false, 0, err
	}
	if len(results) == 0 {
		return ResultSet{}, false, affected, nil
	}
	return results[0], true, affected, nil
}

func executeSQLStatementResults(ctx context.Context, conn sessionExecer, stmt string, rowLimit int) ([]ResultSet, int64, error) {
	return executeSQLStatementResultsDialect(ctx, conn, stmt, rowLimit, sqlDialectGeneric)
}

func executeSQLStatementResultsDialect(ctx context.Context, conn sessionExecer, stmt string, rowLimit int, dialect sqlDialect) ([]ResultSet, int64, error) {
	if statementKindOfDialect(stmt, dialect) == sqlStatementQuery {
		rows, err := conn.QueryContext(ctx, stmt)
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
	res, err := conn.ExecContext(ctx, stmt)
	if err != nil {
		return nil, 0, err
	}
	affected, _ := res.RowsAffected()
	return nil, affected, nil
}
