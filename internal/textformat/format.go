// Package textformat 提供纯文本格式化（SQL / JSON / XML），无 UI 依赖，
// 供 SQL 查询模块的「美化」按钮与独立「格式化」模块共用。
package textformat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Kind 是格式化目标语言；Auto 由 DetectKind 启发式判定。
type Kind uint8

const (
	Auto Kind = iota
	SQL
	JSON
	XML
)

// IndentDefault 是默认缩进（2 空格）。
const IndentDefault = "  "

// maxCols 是 XML 属性折行的行宽阈值。
const maxCols = 120

// Label 返回格式名称（用于状态栏回显）。
func (k Kind) Label() string {
	switch k {
	case SQL:
		return "SQL"
	case JSON:
		return "JSON"
	case XML:
		return "XML"
	default:
		return "自动"
	}
}

// DetectKind 按首非空白字符启发式识别文本类型：'<'→XML，'{'/'['→JSON，其余→SQL。
func DetectKind(text string) Kind {
	trimmed := strings.TrimLeft(text, " \t\r\n")
	if trimmed == "" {
		return SQL
	}
	switch trimmed[0] {
	case '<':
		return XML
	case '{', '[':
		return JSON
	default:
		return SQL
	}
}

// Format 统一格式化入口。kind 为 Auto 时先探测；返回实际使用的格式与带行号错误。
func Format(kind Kind, text, indent string) (string, Kind, error) {
	if strings.TrimSpace(text) == "" {
		return "", kind, errors.New("内容为空")
	}
	if indent == "" {
		indent = IndentDefault
	}
	if kind == Auto {
		kind = DetectKind(text)
	}
	switch kind {
	case JSON:
		out, err := FormatJSON(text, indent)
		return out, JSON, err
	case XML:
		out, err := FormatXML(text, indent)
		return out, XML, err
	default:
		return FormatSQL(text), SQL, nil
	}
}

// ---------- SQL 美化 ----------

type fmtTokKind uint8

const (
	fmtWord fmtTokKind = iota
	fmtString
	fmtComment
	fmtNumber
	fmtPunct
)

type fmtToken struct {
	text string
	kind fmtTokKind
}

var fmtClauseKeywords = map[string]bool{
	"FROM": true, "WHERE": true, "GROUP": true, "ORDER": true,
	"HAVING": true, "UNION": true, "EXCEPT": true, "INTERSECT": true,
	"VALUES": true, "SET": true, "RETURNING": true, "START": true,
	"CONNECT": true, "WINDOW": true,
}

var fmtJoinKeywords = map[string]bool{
	"JOIN": true, "INNER": true, "LEFT": true, "RIGHT": true,
	"FULL": true, "CROSS": true, "OUTER": true,
}

var fmtKeywordSet = map[string]bool{
	"SELECT": true, "DISTINCT": true, "TOP": true, "AS": true, "ON": true,
	"AND": true, "OR": true, "NOT": true, "IN": true, "LIKE": true,
	"BETWEEN": true, "IS": true, "NULL": true, "EXISTS": true,
	"BY": true, "ASC": true, "DESC": true, "LIMIT": true, "OFFSET": true,
	"FETCH": true, "NEXT": true, "ONLY": true, "ROWNUM": true,
	"CASE": true, "WHEN": true, "THEN": true, "ELSE": true, "END": true,
	"INSERT": true, "INTO": true, "UPDATE": true, "DELETE": true,
	"MERGE": true, "USING": true, "MATCHED": true, "WITH": true,
	"ALL": true, "ANY": true, "SOME": true, "DUAL": true,
	"ALTER": true, "SESSION": true, "CURRENT_SCHEMA": true, "SYSTEM": true,
	"TRUNCATE": true, "EXEC": true, "EXECUTE": true, "DECLARE": true,
	"BEGIN": true, "COMMIT": true, "ROLLBACK": true, "TRANSACTION": true,
	"TABLE": true, "VIEW": true, "INDEX": true, "PROCEDURE": true,
	"FUNCTION": true, "USE": true,
}

func isFmtIdentStart(r rune) bool {
	return r == '_' || r == '#' || r == '$' || r >= 0x80 ||
		(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func isFmtIdentPart(r rune) bool {
	return isFmtIdentStart(r) || (r >= '0' && r <= '9')
}

func tokenizeSQLFormat(sql string) []fmtToken {
	var toks []fmtToken
	rs := []rune(sql)
	i := 0
	flushWord := func(end int) {
		if end > i {
			toks = append(toks, fmtToken{string(rs[i:end]), fmtWord})
		}
	}
	for i < len(rs) {
		r := rs[i]
		switch {
		case r == '-' && i+1 < len(rs) && rs[i+1] == '-':
			flushWord(i)
			j := i
			for j < len(rs) && rs[j] != '\n' {
				j++
			}
			toks = append(toks, fmtToken{string(rs[i:j]), fmtComment})
			i = j
		case r == '/' && i+1 < len(rs) && rs[i+1] == '*':
			flushWord(i)
			j := i + 2
			for j+1 < len(rs) && !(rs[j] == '*' && rs[j+1] == '/') {
				j++
			}
			if j+1 < len(rs) {
				j += 2
			} else {
				j = len(rs)
			}
			toks = append(toks, fmtToken{string(rs[i:j]), fmtComment})
			i = j
		case r == '\'':
			flushWord(i)
			j := i + 1
			for j < len(rs) {
				if rs[j] == '\'' {
					if j+1 < len(rs) && rs[j+1] == '\'' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			toks = append(toks, fmtToken{string(rs[i:minInt(j, len(rs))]), fmtString})
			i = j
		case r == '[' || r == '"':
			flushWord(i)
			close := ']'
			if r == '"' {
				close = '"'
			}
			j := i + 1
			for j < len(rs) && rs[j] != close {
				j++
			}
			if j < len(rs) {
				j++
			}
			toks = append(toks, fmtToken{string(rs[i:j]), fmtPunct})
			i = j
		case r >= '0' && r <= '9':
			flushWord(i)
			j := i
			for j < len(rs) && (rs[j] >= '0' && rs[j] <= '9' || rs[j] == '.') {
				j++
			}
			toks = append(toks, fmtToken{string(rs[i:j]), fmtNumber})
			i = j
		case isFmtIdentStart(r):
			j := i
			for j < len(rs) && isFmtIdentPart(rs[j]) {
				j++
			}
			toks = append(toks, fmtToken{string(rs[i:j]), fmtWord})
			i = j
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			i++
		default:
			flushWord(i)
			toks = append(toks, fmtToken{string(r), fmtPunct})
			i++
		}
	}
	return toks
}

// FormatSQL 美化 SQL：关键字大写、主子句/JOIN 换行、WHERE/SELECT 列表缩进。
func FormatSQL(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	toks := tokenizeSQLFormat(input)
	if len(toks) == 0 {
		return input
	}

	var out strings.Builder
	depth := 0
	prevWord := ""
	lineHasContent := false
	inSelectList := false

	newline := func(indent int) {
		out.WriteByte('\n')
		for i := 0; i < indent; i++ {
			out.WriteString("  ")
		}
		lineHasContent = false
	}
	appendText := func(s string) {
		if !lineHasContent && strings.TrimSpace(s) == "" {
			return
		}
		if lineHasContent {
			out.WriteByte(' ')
		}
		out.WriteString(s)
		lineHasContent = true
	}

	for idx, tok := range toks {
		switch tok.kind {
		case fmtString:
			appendText(tok.text)
		case fmtComment:
			if lineHasContent {
				newline(0)
			}
			appendText(tok.text)
		case fmtNumber:
			appendText(tok.text)
		case fmtPunct:
			switch tok.text {
			case "(":
				depth++
				appendText("(")
			case ")":
				if depth > 0 {
					depth--
				}
				out.WriteByte(')')
				lineHasContent = true
			case ",":
				out.WriteByte(',')
				lineHasContent = true
				if depth == 0 && inSelectList {
					newline(1)
				}
			case ";":
				out.WriteByte(';')
				if idx != len(toks)-1 {
					newline(0)
				}
				lineHasContent = false
				inSelectList = false
			default:
				appendText(tok.text)
			}
		case fmtWord:
			up := strings.ToUpper(tok.text)
			switch {
			case up == "SELECT":
				if lineHasContent {
					newline(0)
				}
				appendText(up)
				inSelectList = true
			case fmtClauseKeywords[up]:
				if lineHasContent {
					newline(0)
				}
				appendText(up)
				if up == "FROM" || up == "WHERE" || up == "GROUP" || up == "ORDER" {
					inSelectList = false
				}
			case fmtJoinKeywords[up]:
				if up == "JOIN" || up == "LEFT" || up == "RIGHT" || up == "FULL" || up == "CROSS" {
					if lineHasContent && prevWord != "" && !fmtJoinKeywords[prevWord] && prevWord != "ON" {
						newline(0)
					}
				}
				appendText(up)
			case up == "AND" || up == "OR":
				if depth == 0 && lineHasContent {
					newline(1)
				}
				appendText(up)
			case up == "ON":
				appendText(up)
			case up == "BY":
				appendText(up)
			case fmtKeywordSet[up]:
				appendText(up)
			default:
				appendText(tok.text)
			}
			prevWord = up
		}
	}
	result := out.String()
	for strings.Contains(result, "\n\n\n") {
		result = strings.ReplaceAll(result, "\n\n\n", "\n\n")
	}
	return strings.TrimSpace(result)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ---------- JSON 格式化 ----------

// FormatJSON 美化 JSON 文本。json.Indent 只重排空白，不改键序/数字字面量/字符串转义。
// 输入非法 JSON 时返回原文本与带行号的错误。
func FormatJSON(input string, indent string) (string, error) {
	if indent == "" {
		indent = IndentDefault
	}
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", errors.New("内容为空，不是合法 JSON")
	}
	if !json.Valid([]byte(trimmed)) {
		return "", fmt.Errorf("不是合法的 JSON 内容 (%s)", jsonErrorLine(trimmed))
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(trimmed), "", indent); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func jsonErrorLine(s string) string {
	dec := json.NewDecoder(strings.NewReader(s))
	var sink any
	for {
		err := dec.Decode(&sink)
		if err == nil {
			continue
		}
		if errors.Is(err, io.EOF) {
			return "未知位置"
		}
		off := dec.InputOffset()
		if off < 0 {
			off = 0
		}
		if int(off) > len(s) {
			off = int64(len(s))
		}
		line := 1 + strings.Count(s[:off], "\n")
		col := int(off) - (strings.LastIndexByte(s[:off], '\n') + 1) + 1
		return fmt.Sprintf("第 %d 行第 %d 列", line, col)
	}
}
