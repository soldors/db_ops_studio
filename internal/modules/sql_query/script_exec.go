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
		inLineComment  bool
		inBlockComment bool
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
