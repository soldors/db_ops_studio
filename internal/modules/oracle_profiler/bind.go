package oracle_profiler

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

// bindOccurrence describes one bind occurrence outside SQL strings/comments.
type bindOccurrence struct {
	name string
	out  bool
}

// extractBindParameters returns bind names and values only when the caller has
// supplied a packet slice whose start is known to be the TTC bind-value area.
// A complete OALL packet contains many unrelated length-prefixed fields, so
// scanning arbitrary DATA bytes and assigning the first strings to bind names
// would silently report incorrect values. Unknown values are explicit.
func extractBindParameters(sql string, bindArea []byte) string {
	occurrences := uniqueBindOccurrences(scanBindOccurrences(sql))
	names := make([]string, 0, len(occurrences))
	for _, occurrence := range occurrences {
		names = append(names, occurrence.name)
	}
	if len(names) == 0 {
		return ""
	}
	values := parseTTCBindValues(bindArea, len(names))
	var b strings.Builder
	for i, name := range names {
		if i > 0 {
			b.WriteString("; ")
		}
		value := "<未解析>"
		if i < len(values) && values[i] != "" {
			value = values[i]
		}
		fmt.Fprintf(&b, ":%s=%s", name, value)
	}
	return b.String()
}

// extractTTCBindParameters locates the Bind records after the SQL text in an
// OALL payload. The marker and record layout are based on the captured HIS6
// stream: 54 03 01 00 00 00 00, followed by type 07 (length-prefixed text) or
// type 06 (printable text terminated by a TTC control byte).
func extractTTCBindParameters(sql string, payload []byte) string {
	// Oracle binds by name: repeated :p_user_id occurrences share one value.
	// Map TTC values to unique bind names, not to every textual occurrence.
	occurrences := uniqueBindOccurrences(scanBindOccurrences(sql))
	if len(occurrences) == 0 {
		return ""
	}
	names := make([]string, 0, len(occurrences))
	for _, occurrence := range occurrences {
		names = append(names, occurrence.name)
	}
	area := locateTTCBindArea(payload, sql)
	if len(area) == 0 {
		// Some Oracle clients insert a binary TTC field before the SQL
		// terminator, so the SQL-end heuristic may not find the value area.
		// The payload is already known to contain this bind-bearing SQL; fall
		// back to the explicit TTC marker only, never to arbitrary lengths.
		area = payload
	}
	outNames := make(map[string]bool)
	for _, occurrence := range occurrences {
		if occurrence.out {
			outNames[strings.ToUpper(occurrence.name)] = true
		}
	}
	// PL/SQL procedure calls commonly pass an OUT ref cursor as the last
	// positional argument without the ":name :=" syntax used by anonymous
	// blocks. Do not consume an input value for that final cursor argument.
	if len(occurrences) > 0 && isProcedureCall(sql) {
		last := occurrences[len(occurrences)-1]
		outNames[strings.ToUpper(last.name)] = true
	}
	inputCount := 0
	for _, name := range names {
		if !outNames[strings.ToUpper(name)] {
			inputCount++
		}
	}
	values := parseTTCBindRecords(area, inputCount)
	var b strings.Builder
	inputIndex := 0
	for i, name := range names {
		if i > 0 {
			b.WriteString("; ")
		}
		value := "<未解析>"
		if outNames[strings.ToUpper(name)] {
			value = "<OUT参数，服务端返回值未解析>"
		} else {
			if inputIndex < len(values) && values[inputIndex] != "" {
				value = values[inputIndex]
			}
			inputIndex++
		}
		fmt.Fprintf(&b, ":%s=%s", name, value)
	}
	return b.String()
}

// uniqueBindOccurrences keeps the first occurrence of each bind name. Oracle
// clients normally send one bind value for repeated references to the same
// name, so occurrence-based mapping would shift every following parameter.
func uniqueBindOccurrences(in []bindOccurrence) []bindOccurrence {
	seen := make(map[string]struct{}, len(in))
	out := make([]bindOccurrence, 0, len(in))
	for _, occurrence := range in {
		key := strings.ToUpper(occurrence.name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, occurrence)
	}
	return out
}

func isProcedureCall(sql string) bool {
	trimmed := strings.TrimSpace(strings.ToLower(sql))
	return strings.HasPrefix(trimmed, "begin ") && strings.Contains(trimmed, "(") && strings.HasSuffix(strings.TrimSpace(trimmed), "end;")
}

// scanBindOccurrences extracts Oracle bind identifiers while respecting
// single-quoted literals, quoted identifiers, line comments and block
// comments. This prevents time masks such as 'HH24:mi:ss' from becoming binds.
func scanBindOccurrences(sql string) []bindOccurrence {
	var out []bindOccurrence
	intoList := false
	for i := 0; i < len(sql); {
		switch {
		case sql[i] == '\'':
			i++
			for i < len(sql) {
				if sql[i] == '\'' {
					if i+1 < len(sql) && sql[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case sql[i] == '"':
			i++
			for i < len(sql) {
				if sql[i] == '"' {
					if i+1 < len(sql) && sql[i+1] == '"' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case sql[i] == '-' && i+1 < len(sql) && sql[i+1] == '-':
			i += 2
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
		case sql[i] == '/' && i+1 < len(sql) && sql[i+1] == '*':
			i += 2
			for i+1 < len(sql) && !(sql[i] == '*' && sql[i+1] == '/') {
				i++
			}
			if i+1 < len(sql) {
				i += 2
			}
		case sql[i] == ':' && i+1 < len(sql) && isBindStart(sql[i+1]):
			start := i + 1
			i = start + 1
			for i < len(sql) && isBindPart(sql[i]) {
				i++
			}
			name := sql[start:i]
			j := i
			for j < len(sql) && (sql[j] == ' ' || sql[j] == '\t' || sql[j] == '\r' || sql[j] == '\n') {
				j++
			}
			out = append(out, bindOccurrence{name: name, out: intoList || (j+1 < len(sql) && sql[j] == ':' && sql[j+1] == '=')})
		default:
			if isBindStart(sql[i]) {
				start := i
				i++
				for i < len(sql) && isBindPart(sql[i]) {
					i++
				}
				switch strings.ToUpper(sql[start:i]) {
				case "INTO":
					intoList = true
				case "FROM", "WHERE", "VALUES", "RETURNING", "SET", "END":
					intoList = false
				}
			} else {
				if intoList && (sql[i] == ';' || sql[i] == '\n') {
					intoList = false
				}
				i++
			}
		}
	}
	return out
}

func isBindStart(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
}

func isBindPart(c byte) bool {
	return isBindStart(c) || (c >= '0' && c <= '9') || c == '$' || c == '#' || c == '_'
}

func bindNames(sql string) []string {
	occurrences := scanBindOccurrences(sql)
	names := make([]string, 0, len(occurrences))
	for _, occurrence := range occurrences {
		names = append(names, occurrence.name)
	}
	return names
}

// parseTTCBindValues parses the narrow, identified bind-value envelope used
// by this package's TTC decoder: BE16 length followed by one value. It does
// not guess an envelope in a raw DATA packet.
func parseTTCBindValues(payload []byte, count int) []string {
	if count <= 0 || len(payload) < 2 {
		return nil
	}
	values := make([]string, 0, count)
	for len(values) < count && len(payload) >= 2 {
		length := int(binary.BigEndian.Uint16(payload[:2]))
		payload = payload[2:]
		if length == 0 {
			values = append(values, "NULL")
			continue
		}
		if length > 4096 || length > len(payload) {
			return nil
		}
		value := strings.TrimSpace(decodeOracleBindValue(payload[:length]))
		if !plausibleBindValue(value) {
			return nil
		}
		values = append(values, formatBindValue(value))
		payload = payload[length:]
	}
	// TTC bind records may be split across DATA packets. Return values already
	// decoded from complete records; the caller marks only the remaining binds
	// as unresolved and can retry with the next packet.
	return values
}

// locateTTCBindArea locates the bytes following the extracted SQL inside an
// OALL DATA payload. Oracle places bind metadata/value records after the
// length-prefixed statement text. We only return an area when the SQL can be
// found as a complete ASCII or UTF-16 keyword/string, avoiding arbitrary DATA
// scanning.
func locateTTCBindArea(payload []byte, sql string) []byte {
	trimmed := strings.TrimSpace(sql)
	if trimmed == "" {
		return nil
	}
	first := strings.Fields(trimmed)
	if len(first) == 0 {
		return nil
	}
	keyword := strings.ToUpper(first[0])
	if len(keyword) == 0 {
		return nil
	}

	// ASCII SQL is the normal path for the HIS6 samples, including GBK text.
	// Match only the ASCII first keyword, then walk over GBK/UTF-8 bytes until
	// the TTC control terminator. The decoded SQL may not byte-match the raw
	// client charset, so matching the full decoded string is unsafe.
	for i := 0; i+len(keyword) <= len(payload); i++ {
		if !strings.EqualFold(string(payload[i:i+len(keyword)]), keyword) {
			continue
		}
		end := i + len(keyword)
		for end < len(payload) {
			if payload[end] == 0 {
				return payload[end+1:]
			}
			if payload[end] < 0x20 && payload[end] != '\r' && payload[end] != '\n' && payload[end] != '\t' {
				break
			}
			end++
		}
		return payload[end:]
	}
	for i := 0; i+len(keyword) <= len(payload); i++ {
		if !strings.EqualFold(string(payload[i:i+len(keyword)]), keyword) {
			continue
		}
		end := i
		for end < len(payload) {
			if payload[end] == 0 {
				return payload[end+1:]
			}
			if payload[end] < 0x20 && payload[end] != '\r' && payload[end] != '\n' && payload[end] != '\t' {
				break
			}
			end++
		}
	}

	// UTF-16 little-endian SQL path.
	for i := 0; i+len(keyword)*2 <= len(payload); i++ {
		matched := true
		for j := range keyword {
			if payload[i+j*2] != keyword[j] || payload[i+j*2+1] != 0 {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		for end := i; end+1 < len(payload); end += 2 {
			if payload[end] == 0 && payload[end+1] == 0 {
				return payload[end+2:]
			}
		}
	}
	return nil
}

// parseTTCBindRecords parses the OALL bind records observed in HIS6 traffic.
// The stable record prefix is 54 03 01 00 00 00 00. Type 07 is a text bind
// followed by a one-byte length and the value. Type 01 is retained as a
// conservative numeric candidate only when its payload is plainly printable
// or an exact four/eight-byte integer. Unknown TTC types stay unresolved.
func parseTTCBindRecords(area []byte, count int) []string {
	if count <= 0 {
		return nil
	}
	marker := []byte{0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00}
	values := make([]string, 0, count)
	searchFrom := 0
	for len(values) < count {
		markerAt := bytes.Index(area[searchFrom:], marker)
		if markerAt < 0 {
			break
		}
		markerAt += searchFrom
		bodyStart := markerAt + len(marker)
		nextMarker := bytes.Index(area[bodyStart:], marker)
		bodyEnd := len(area)
		if nextMarker >= 0 {
			bodyEnd = bodyStart + nextMarker
		}
		body := area[bodyStart:bodyEnd]
		for len(values) < count && len(body) > 0 {
			kind := body[0]
			body = body[1:]
			switch kind {
			case 0x07:
				// HIS6 样本：07 后跟 1 字节长度和文本值。
				if len(body) == 0 {
					break
				}
				length := int(body[0])
				body = body[1:]
				if length <= len(body) && length <= 4096 {
					value := strings.TrimSpace(decodeOracleBindValue(body[:length]))
					body = body[length:]
					if value == "" {
						values = append(values, "NULL")
					} else if plausibleBindValue(value) {
						values = append(values, formatBindValue(value))
					}
				}
			case 0x06:
				// HIS6 样本：06 是无长度文本，读到下一个控制字节结束。
				end := 0
				for end < len(body) && body[end] >= 0x20 && body[end] < 0x7f {
					end++
				}
				value := strings.TrimSpace(decodeOracleBindValue(body[:end]))
				body = body[end:]
				if value == "" {
					values = append(values, "NULL")
				} else if plausibleBindValue(value) {
					values = append(values, formatBindValue(value))
				}
			case 0x01:
				// 01 records are metadata/OUT records in the HIS6 stream. Do not
				// consume a positional input value. Continue at the next marker,
				// because metadata can contain arbitrary binary bytes.
				// Metadata/OUT record. The remaining bytes belong to metadata;
				// continue with the next marker rather than consuming a value.
				body = nil
			default:
				// Unknown record: ignore the rest of this marker segment.
				body = nil
			}
		}
		if nextMarker < 0 {
			break
		}
		searchFrom = bodyEnd
	}
	return values
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func decodeTTCNumber(raw []byte) string {
	// Printable numeric bytes are unambiguous and common in simple binds.
	for _, b := range raw {
		if b < '0' || b > '9' {
			goto binaryNumber
		}
	}
	return string(raw)

binaryNumber:
	if len(raw) == 4 {
		return strconv.FormatUint(uint64(binary.BigEndian.Uint32(raw)), 10)
	}
	if len(raw) == 8 {
		return strconv.FormatUint(binary.BigEndian.Uint64(raw), 10)
	}
	return ""
}

// bindDebugHex is kept small and internal for diagnostics/tests without
// exposing raw values in normal UI logs.
func bindDebugHex(raw []byte) string { return hex.EncodeToString(raw) }

func decodeOracleBindValue(raw []byte) string {
	if len(raw) >= 2 && raw[1] == 0 {
		units := make([]uint16, 0, len(raw)/2)
		for i := 0; i+1 < len(raw); i += 2 {
			units = append(units, binary.LittleEndian.Uint16(raw[i:i+2]))
		}
		return string(utf16.Decode(units))
	}
	return decodeOracleText(string(raw))
}

func plausibleBindValue(value string) bool {
	if value == "" || len(value) > 512 {
		return false
	}
	for _, r := range value {
		if r < 0x20 && r != '\t' && r != '\r' && r != '\n' {
			return false
		}
	}
	return true
}

func formatBindValue(value string) string {
	if _, err := strconv.ParseFloat(value, 64); err == nil {
		return value
	}
	return strconv.Quote(value)
}
