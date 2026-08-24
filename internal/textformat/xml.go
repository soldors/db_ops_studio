package textformat

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// XML 格式化采用「stdlib 验证 + 文本级重排」两段式：
//  1. encoding/xml Decoder 逐 Token 走到 EOF，非 well-formed 直接拒绝
//     并用 InputOffset 换算行号报错——坏输入绝不破坏原文；
//  2. 文本扫描器按元素深度重排缩进。不使用 xml.Encoder 重新序列化，
//     因为 Encoder 会规范化实体/引号/自闭合表达；文本级重排除
//     「缩进与元素间空白」外所有字节原样保留，保真度最高。
//
// 行为约定：
//   - 元素间纯空白折叠为单个换行+缩进；
//   - 「开标签 + 纯文本 + 同名闭标签」合并为单行内联（<name>value</name>）；
//   - 注释 / CDATA / PI / DOCTYPE 原文保留、独立成行；
//   - 开/自闭标签行宽超过 maxCols 且属性 ≥2 时逐属性折行；
//   - 混合内容中非空文本独立成行、内部空白保持原样。

type xmlSegKind uint8

const (
	xmlSegText xmlSegKind = iota
	xmlSegOpen
	xmlSegClose
	xmlSegSelfClose
	xmlSegComment
	xmlSegCDATA
	xmlSegPI
	xmlSegBang
)

type xmlSeg struct {
	kind xmlSegKind
	raw  string
}

// FormatXML 格式化 XML 文本（indent 为单元缩进，如两个空格）。
func FormatXML(input string, indent string) (string, error) {
	if indent == "" {
		indent = IndentDefault
	}
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", errors.New("内容为空，不是合法 XML")
	}
	if err := validateXMLWellFormed(trimmed); err != nil {
		return "", err
	}
	segs := tokenizeXMLSegments(trimmed)
	if len(segs) == 0 {
		return trimmed, nil
	}
	return renderXMLSegments(segs, indent), nil
}

func validateXMLWellFormed(s string) error {
	dec := xml.NewDecoder(strings.NewReader(s))
	dec.Strict = true
	for {
		if _, err := dec.Token(); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("不是合法的 XML (%s)", xmlErrorLine(s, dec.InputOffset(), err))
		}
	}
}

func xmlErrorLine(s string, off int64, cause error) string {
	if off < 0 {
		off = 0
	}
	if int(off) > len(s) {
		off = int64(len(s))
	}
	line := 1 + strings.Count(s[:off], "\n")
	return fmt.Sprintf("第 %d 行: %v", line, cause)
}

func tokenizeXMLSegments(s string) []xmlSeg {
	var segs []xmlSeg
	i := 0
	for i < len(s) {
		if s[i] != '<' {
			j := i
			for j < len(s) && s[j] != '<' {
				j++
			}
			segs = append(segs, xmlSeg{xmlSegText, s[i:j]})
			i = j
			continue
		}
		rest := s[i:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			end := strings.Index(rest[4:], "-->")
			if end < 0 {
				segs = append(segs, xmlSeg{xmlSegComment, rest})
				return segs
			}
			segs = append(segs, xmlSeg{xmlSegComment, rest[:4+end+3]})
			i += 4 + end + 3
		case strings.HasPrefix(rest, "<![CDATA["):
			end := strings.Index(rest[9:], "]]>")
			if end < 0 {
				segs = append(segs, xmlSeg{xmlSegCDATA, rest})
				return segs
			}
			segs = append(segs, xmlSeg{xmlSegCDATA, rest[:9+end+3]})
			i += 9 + end + 3
		case strings.HasPrefix(rest, "<?"):
			end := strings.Index(rest[2:], "?>")
			if end < 0 {
				segs = append(segs, xmlSeg{xmlSegPI, rest})
				return segs
			}
			segs = append(segs, xmlSeg{xmlSegPI, rest[:2+end+2]})
			i += 2 + end + 2
		case strings.HasPrefix(rest, "<!"):
			j := i + 2
			bracket := 0
			for j < len(s) {
				switch s[j] {
				case '[':
					bracket++
				case ']':
					if bracket > 0 {
						bracket--
					}
				case '>':
					if bracket == 0 {
						goto bangDone
					}
				}
				j++
			}
		bangDone:
			end := j + 1
			if end > len(s) {
				end = len(s)
			}
			segs = append(segs, xmlSeg{xmlSegBang, s[i:end]})
			i = end
		case strings.HasPrefix(rest, "</"):
			j := strings.IndexByte(rest, '>')
			if j < 0 {
				segs = append(segs, xmlSeg{xmlSegClose, rest})
				return segs
			}
			segs = append(segs, xmlSeg{xmlSegClose, rest[:j+1]})
			i += j + 1
		default:
			j := i + 1
			var quote byte
			for j < len(s) {
				c := s[j]
				if quote != 0 {
					if c == quote {
						quote = 0
					}
				} else if c == '\'' || c == '"' {
					quote = c
				} else if c == '>' {
					break
				}
				j++
			}
			end := j + 1
			if end > len(s) {
				end = len(s)
			}
			raw := s[i:end]
			if strings.HasSuffix(raw, "/>") {
				segs = append(segs, xmlSeg{xmlSegSelfClose, raw})
			} else {
				segs = append(segs, xmlSeg{xmlSegOpen, raw})
			}
			i = end
		}
	}
	return segs
}

func renderXMLSegments(segs []xmlSeg, indent string) string {
	var b strings.Builder
	depth := 0
	first := true
	writeLine := func(d int, s string) {
		if !first {
			b.WriteByte('\n')
		}
		first = false
		for i := 0; i < d; i++ {
			b.WriteString(indent)
		}
		b.WriteString(s)
	}

	for i := 0; i < len(segs); i++ {
		seg := segs[i]
		switch seg.kind {
		case xmlSegOpen:
			// 空元素对：<a></a> 保持单行，不展开。
			if i+1 < len(segs) &&
				segs[i+1].kind == xmlSegClose &&
				xmlTagName(segs[i+1].raw) == xmlTagName(seg.raw) {
				writeLine(depth, seg.raw+segs[i+1].raw)
				i++
				continue
			}
			// 内联：<开标签>纯文本</同名闭标签>。
			if i+2 < len(segs) &&
				segs[i+1].kind == xmlSegText && strings.TrimSpace(segs[i+1].raw) != "" &&
				segs[i+2].kind == xmlSegClose &&
				xmlTagName(segs[i+2].raw) == xmlTagName(seg.raw) {
				writeLine(depth, seg.raw+strings.TrimSpace(segs[i+1].raw)+segs[i+2].raw)
				i += 2
				continue
			}
			writeLine(depth, foldXMLAttributes(seg.raw, depth, indent))
			depth++
		case xmlSegClose:
			if depth > 0 {
				depth--
			}
			writeLine(depth, seg.raw)
		case xmlSegSelfClose, xmlSegComment, xmlSegCDATA, xmlSegPI, xmlSegBang:
			if seg.kind == xmlSegSelfClose {
				writeLine(depth, foldXMLAttributes(seg.raw, depth, indent))
				continue
			}
			writeLine(depth, seg.raw)
		case xmlSegText:
			if strings.TrimSpace(seg.raw) == "" {
				continue
			}
			writeLine(depth, strings.Trim(seg.raw, "\r\n"))
		}
	}
	return b.String()
}

func xmlTagName(raw string) string {
	if len(raw) < 2 {
		return ""
	}
	body := raw[1:]
	if strings.HasPrefix(body, "/") {
		body = body[1:]
	}
	end := len(body)
	for i, r := range body {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == '/' || r == '>' {
			end = i
			break
		}
	}
	return body[:end]
}

func foldXMLAttributes(raw string, depth int, indent string) string {
	lineLen := depth*len(indent) + len([]rune(raw))
	if lineLen <= maxCols {
		return raw
	}
	open, attrs, selfClose, ok := splitXMLAttributes(raw)
	if !ok || len(attrs) < 2 {
		return raw
	}
	var b strings.Builder
	b.WriteString("<" + open)
	inner := depth + 1
	for _, a := range attrs {
		b.WriteByte('\n')
		for i := 0; i < inner; i++ {
			b.WriteString(indent)
		}
		b.WriteString(a)
	}
	b.WriteByte('\n')
	for i := 0; i < depth; i++ {
		b.WriteString(indent)
	}
	if selfClose {
		b.WriteString("/>")
	} else {
		b.WriteString(">")
	}
	return b.String()
}

func splitXMLAttributes(raw string) (name string, attrs []string, selfClose, ok bool) {
	if len(raw) < 3 || raw[0] != '<' {
		return "", nil, false, false
	}
	inner := raw[1:]
	selfClose = strings.HasSuffix(inner, "/>")
	if selfClose {
		inner = inner[:len(inner)-2]
	} else if strings.HasSuffix(inner, ">") {
		inner = inner[:len(inner)-1]
	} else {
		return "", nil, false, false
	}
	inner = strings.TrimSpace(inner)
	sp := strings.IndexAny(inner, " \t\r\n")
	if sp < 0 {
		return inner, nil, selfClose, true
	}
	name = inner[:sp]
	rest := inner[sp+1:]
	var cur strings.Builder
	var quote byte
	flush := func() {
		if t := strings.TrimSpace(cur.String()); t != "" {
			attrs = append(attrs, t)
		}
		cur.Reset()
	}
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if quote != 0 {
			cur.WriteByte(c)
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
			cur.WriteByte(c)
		case ' ', '\t', '\r', '\n':
			flush()
		default:
			cur.WriteByte(c)
		}
	}
	flush()
	return name, attrs, selfClose, true
}
