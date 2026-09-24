package sql_query

import (
	"context"
	"database/sql"
	"strings"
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
func splitSQLStatements(text string) []string {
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
	)
	for i := 0; i < len(text); i++ {
		c := text[i]
		next := byte(0)
		if i+1 < len(text) {
			next = text[i+1]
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
				if tag := dollarQuoteTagAt(text, i); tag != "" {
					buf.WriteString(tag)
					i += len(tag) - 1
					dollarTag = tag
					continue
				}
				buf.WriteByte(c)
			case c == sqlSemicolon:
				if stmt := strings.TrimSpace(buf.String()); stmt != "" {
					stmts = append(stmts, stmt)
				}
				buf.Reset()
			default:
				buf.WriteByte(c)
			}
		}
	}
	if stmt := strings.TrimSpace(buf.String()); stmt != "" {
		stmts = append(stmts, stmt)
	}
	return stmts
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
}

func isQueryStatement(stmt string) bool {
	switch firstSQLKeyword(stmt) {
	case "SELECT", "WITH", "VALUES", "SHOW", "DESCRIBE", "DESC", "EXPLAIN":
		return true
	default:
		return false
	}
}

func firstSQLKeyword(stmt string) string {
	for i := 0; i < len(stmt); {
		switch {
		case stmt[i] == sqlSpace || stmt[i] == sqlTab || stmt[i] == sqlLF || stmt[i] == sqlCR || stmt[i] == sqlSemicolon:
			i++
		case stmt[i] == sqlDash && i+1 < len(stmt) && stmt[i+1] == sqlDash:
			i += 2
			for i < len(stmt) && stmt[i] != sqlLF {
				i++
			}
		case stmt[i] == sqlSlash && i+1 < len(stmt) && stmt[i+1] == sqlStar:
			i += 2
			for i+1 < len(stmt) && !(stmt[i] == sqlStar && stmt[i+1] == sqlSlash) {
				i++
			}
			if i+1 < len(stmt) {
				i += 2
			}
		default:
			start := i
			for i < len(stmt) {
				c := stmt[i]
				if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' {
					i++
					continue
				}
				break
			}
			if start == i {
				return ""
			}
			return strings.ToUpper(stmt[start:i])
		}
	}
	return ""
}

func executeSQLStatement(ctx context.Context, conn *sql.Conn, stmt string, rowLimit int) (ResultSet, bool, int64, error) {
	if isQueryStatement(stmt) {
		rows, err := conn.QueryContext(ctx, stmt)
		if err != nil {
			return ResultSet{}, false, 0, err
		}
		defer rows.Close()
		rs, err := readSQLResult(rows, rowLimit)
		if err != nil {
			return ResultSet{}, false, 0, err
		}
		return rs, len(rs.Columns) > 0, 0, nil
	}
	res, err := conn.ExecContext(ctx, stmt)
	if err != nil {
		return ResultSet{}, false, 0, err
	}
	affected, _ := res.RowsAffected()
	return ResultSet{}, false, affected, nil
}
