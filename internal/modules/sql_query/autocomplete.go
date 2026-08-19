package sql_query

import (
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/widget"
)

const (
	completionLimit     = 16
	completionPopupRows = 8
)

type completionMode uint8

const (
	completionGeneral completionMode = iota
	completionTable
	completionColumn
	completionField
)

type completionKind uint8

const (
	completionKeyword completionKind = iota
	completionFunction
	completionTableKind
	completionColumnKind
)

type completionItem struct {
	Text   string
	Detail string
	Kind   completionKind
}

type completionContext struct {
	Mode      completionMode
	Prefix    string
	Qualifier string
	StartRune int
}

// completionState is kept per editor tab. Its result and Clickable arrays are
// fixed-size so typing and popup rendering do not allocate on the UI path.
type completionState struct {
	items   [completionLimit]completionItem
	clicks  [completionLimit]widget.Clickable
	count   int
	active  int
	first   int
	visible bool
	manual  bool

	lastText    string
	lastCaret   int
	lastAlias   uint64
	lastCatalog uint64
	suppressed  bool
	context     completionContext

	aliasVersion uint64
	aliasApplied uint64
	aliases      map[string]string
}

type completionEditKind uint8

const (
	completionEditNone completionEditKind = iota
	completionEditInsert
	completionEditDelete
	completionEditReplace
)

type completionRange struct {
	start int
	end   int
}

// completionCatalog stores object names and fields in contiguous slices. Maps
// only point into those slices; lookup stays O(1) while the hot matching path
// walks cache-friendly string arrays and exits once Top-K is filled.
type completionCatalog struct {
	entities []string
	fields   []string
	ranges   map[string]completionRange
	short    map[string]string
	seen     map[string]struct{}
	loading  bool
	loaded   bool
	retryAt  time.Time
	version  uint64
}

type aliasParseRequest struct {
	page    *QueryPage
	version uint64
	text    string
}

type aliasParseResult struct {
	page    *QueryPage
	version uint64
	aliases map[string]string
}

var sqlKeywords = [...]string{
	"SELECT", "FROM", "WHERE", "JOIN", "LEFT JOIN", "RIGHT JOIN", "INNER JOIN",
	"OUTER JOIN", "FULL JOIN", "ON", "GROUP BY", "ORDER BY", "HAVING", "AS",
	"INSERT INTO", "UPDATE", "SET", "DELETE FROM", "VALUES", "DISTINCT", "TOP",
	"LIMIT", "OFFSET", "UNION", "UNION ALL", "CASE", "WHEN", "THEN", "ELSE",
	"END", "AND", "OR", "NOT", "NULL", "IN", "EXISTS", "LIKE", "BETWEEN",
}

var sqlFunctions = [...]string{
	"COUNT()", "SUM()", "AVG()", "MIN()", "MAX()", "COALESCE()", "ISNULL()",
	"NVL()", "CAST()", "CONVERT()", "CASE", "CURRENT_TIMESTAMP", "GETDATE()",
	"SYSDATE", "ROW_NUMBER()", "RANK()", "DENSE_RANK()", "SUBSTRING()", "LOWER()",
	"UPPER()", "TRIM()", "LENGTH()", "LEN()", "ROUND()", "ABS()",
}

func newCompletionCatalog() *completionCatalog {
	return &completionCatalog{
		entities: make([]string, 0, 256),
		fields:   make([]string, 0, 2048),
		ranges:   make(map[string]completionRange),
		short:    make(map[string]string),
		seen:     make(map[string]struct{}),
	}
}

func (c *completionCatalog) addEntities(names []string) {
	if c == nil {
		return
	}
	changed := false
	for _, name := range names {
		key := normalizeIdentifier(name)
		if key == "" {
			continue
		}
		if _, exists := c.seen[key]; exists {
			continue
		}
		c.seen[key] = struct{}{}
		c.entities = append(c.entities, name)
		changed = true
	}
	if changed {
		c.version++
	}
}

func (c *completionCatalog) addColumns(columns map[string][]string) {
	if c == nil {
		return
	}
	changed := false
	for table, names := range columns {
		key := normalizeIdentifier(table)
		if key == "" || len(names) == 0 || c.ranges[key].end > c.ranges[key].start {
			continue
		}
		start := len(c.fields)
		for _, name := range names {
			if name != "" {
				c.fields = append(c.fields, name)
			}
		}
		end := len(c.fields)
		if end == start {
			continue
		}
		changed = true
		c.ranges[key] = completionRange{start: start, end: end}
		shortName := shortIdentifier(key)
		if prior, exists := c.short[shortName]; !exists {
			c.short[shortName] = key
		} else if prior != key {
			// Empty means the unqualified name is ambiguous across schemas.
			c.short[shortName] = ""
		}
	}
	if changed {
		c.version++
	}
}

func (c *completionCatalog) fieldsFor(table string) []string {
	if c == nil {
		return nil
	}
	key := normalizeIdentifier(table)
	if r, ok := c.ranges[key]; ok {
		return c.fields[r.start:r.end]
	}
	if key = c.short[key]; key != "" {
		if r, ok := c.ranges[key]; ok {
			return c.fields[r.start:r.end]
		}
	}
	return nil
}

func completionContextAt(text string, caretRunes int) completionContext {
	caretByte := byteOffsetAtRune(text, caretRunes)
	wordStart := caretByte
	for wordStart > 0 && isIdentifierByte(text[wordStart-1]) {
		wordStart--
	}
	tokenStart := wordStart
	if wordStart > 0 && text[wordStart-1] == '.' {
		qualifierStart := wordStart - 1
		for qualifierStart > 0 && isIdentifierByte(text[qualifierStart-1]) {
			qualifierStart--
		}
		tokenStart = qualifierStart
	}
	ctx := completionContext{
		Prefix:    text[wordStart:caretByte],
		StartRune: runeCountToByte(text, wordStart),
	}

	if tokenStart < wordStart && wordStart > 0 && text[wordStart-1] == '.' {
		ctx.Qualifier = text[tokenStart : wordStart-1]
	}

	previous := sqlTokenBefore(text, skipSQLSpaceBack(text, tokenStart))
	if ctx.Qualifier != "" && isTableContextKeyword(previous) {
		ctx.Mode = completionTable
		return ctx
	}
	if ctx.Qualifier != "" {
		ctx.Mode = completionColumn
		return ctx
	}
	if isTableContextKeyword(previous) {
		ctx.Mode = completionTable
		return ctx
	}
	if isFieldContextKeyword(previous) {
		ctx.Mode = completionField
		return ctx
	}
	ctx.Mode = completionGeneral
	return ctx
}

func byteOffsetAtRune(s string, runeOffset int) int {
	if runeOffset <= 0 {
		return 0
	}
	index := 0
	for count := 0; index < len(s) && count < runeOffset; count++ {
		_, size := utf8.DecodeRuneInString(s[index:])
		index += size
	}
	return index
}

func runeCountToByte(s string, byteOffset int) int {
	if byteOffset <= 0 {
		return 0
	}
	if byteOffset > len(s) {
		byteOffset = len(s)
	}
	return utf8.RuneCountInString(s[:byteOffset])
}

func isIdentifierByte(b byte) bool {
	return b == '_' || b == '$' || b == '#' || b == '[' || b == ']' || b >= 0x80 ||
		(b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func skipSQLSpaceBack(s string, at int) int {
	for at > 0 {
		switch s[at-1] {
		case ' ', '\t', '\r', '\n':
			at--
		default:
			return at
		}
	}
	return at
}

func sqlTokenBefore(s string, at int) string {
	at = skipSQLSpaceBack(s, at)
	end := at
	for at > 0 && isIdentifierByte(s[at-1]) {
		at--
	}
	return s[at:end]
}

func isTableContextKeyword(token string) bool {
	return equalFoldASCII(token, "FROM") || equalFoldASCII(token, "JOIN") ||
		equalFoldASCII(token, "INTO") || equalFoldASCII(token, "UPDATE") ||
		equalFoldASCII(token, "TABLE")
}

func isFieldContextKeyword(token string) bool {
	return equalFoldASCII(token, "SELECT") || equalFoldASCII(token, "WHERE") ||
		equalFoldASCII(token, "ON") || equalFoldASCII(token, "BY") ||
		equalFoldASCII(token, "HAVING") || equalFoldASCII(token, "SET")
}

func (s *completionState) refresh(text string, caret int, catalog *completionCatalog) bool {
	if catalog == nil {
		catalog = newCompletionCatalog()
	}
	textChanged := text != s.lastText
	previousText := s.lastText
	caretChanged := caret != s.lastCaret
	aliasChanged := s.aliasApplied != s.lastAlias
	catalogChanged := catalog.version != s.lastCatalog

	manual := s.manual
	s.manual = false
	if manual {
		s.suppressed = false
	}
	// Moving the caret by clicking or using the arrow keys is navigation, not
	// an autocomplete trigger. Hide the popup and wait for a real edit.
	if !textChanged && caretChanged {
		s.lastCaret = caret
		s.visible = false
		s.count = 0
		s.active = 0
		s.first = 0
		s.suppressed = false
		return false
	}
	if textChanged {
		s.suppressed = false
	}
	if s.suppressed {
		s.lastText = text
		s.lastCaret = caret
		s.lastAlias = s.aliasApplied
		s.lastCatalog = catalog.version
		s.visible = false
		s.count = 0
		return false
	}
	if !textChanged && !aliasChanged && !catalogChanged && !manual {
		return false
	}
	s.lastText = text
	s.lastCaret = caret
	s.lastAlias = s.aliasApplied
	s.lastCatalog = catalog.version
	if strings.TrimSpace(text) == "" {
		s.count = 0
		s.active = 0
		s.visible = false
		return true
	}
	if sqlCompletionDisabledAt(text, caret) {
		s.count = 0
		s.active = 0
		s.first = 0
		s.visible = false
		return true
	}
	s.context = completionContextAt(text, caret)
	s.count = 0
	s.active = 0
	s.first = 0

	ctx := s.context
	editKind := classifyCompletionEdit(previousText, text)
	if !manual && textChanged && !completionEditShouldTrigger(text, caret, ctx, editKind) {
		s.visible = false
		return true
	}
	switch ctx.Mode {
	case completionTable:
		s.addEntityPrefixMatches(catalog.entities, ctx.Qualifier, ctx.Prefix, completionTableKind, "表或视图")
	case completionColumn:
		table := ctx.Qualifier
		if alias, ok := s.aliases[normalizeIdentifier(table)]; ok {
			table = alias
		}
		s.addPrefixMatches(catalog.fieldsFor(table), ctx.Prefix, completionColumnKind, table)
	case completionField:
		s.addPrefixMatches(catalog.fields, ctx.Prefix, completionColumnKind, "字段")
		s.addPrefixMatches(sqlFunctions[:], ctx.Prefix, completionFunction, "函数")
	default:
		s.addBuiltins(ctx.Prefix)
		s.addPrefixMatches(catalog.fields, ctx.Prefix, completionColumnKind, "字段")
		s.addEntityPrefixMatches(catalog.entities, "", ctx.Prefix, completionTableKind, "表或视图")
	}
	if s.count < completionLimit && ctx.Prefix != "" {
		s.addFuzzyMatches(catalog, ctx)
	}
	s.visible = s.count > 0
	return true
}

// sqlCompletionDisabledAt reports whether the caret is inside a SQL literal
// or comment. Content assist must stay silent there: identifiers typed inside
// a value such as 'visit_no' are data, not SQL symbols.
func sqlCompletionDisabledAt(text string, caretRunes int) bool {
	limit := byteOffsetAtRune(text, caretRunes)
	if limit > len(text) {
		limit = len(text)
	}
	var quote byte
	lineComment := false
	blockComment := false
	for i := 0; i < limit; i++ {
		c := text[i]
		if lineComment {
			if c == '\n' {
				lineComment = false
			}
			continue
		}
		if blockComment {
			if c == '*' && i+1 < limit && text[i+1] == '/' {
				blockComment = false
				i++
			}
			continue
		}
		if quote != 0 {
			if c == quote {
				if i+1 < limit && text[i+1] == quote {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		if c == '-' && i+1 < limit && text[i+1] == '-' {
			lineComment = true
			i++
			continue
		}
		if c == '/' && i+1 < limit && text[i+1] == '*' {
			blockComment = true
			i++
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
		}
	}
	return quote != 0 || lineComment || blockComment
}

func (s *completionState) addEntityPrefixMatches(items []string, qualifier, prefix string, kind completionKind, detail string) {
	for _, item := range items {
		if s.count >= completionLimit {
			return
		}
		candidate := item
		if qualifier != "" {
			candidate = qualifier + "." + item
		}
		if prefix == "" || hasPrefixFoldASCII(candidate, prefix) || hasPrefixFoldASCII(item, prefix) {
			s.add(item, detail, kind)
		}
	}
}

func classifyCompletionEdit(previous, current string) completionEditKind {
	if previous == current {
		return completionEditNone
	}
	prevRunes := []rune(previous)
	currRunes := []rune(current)
	prefix := 0
	for prefix < len(prevRunes) && prefix < len(currRunes) && prevRunes[prefix] == currRunes[prefix] {
		prefix++
	}
	prevSuffix := len(prevRunes)
	currSuffix := len(currRunes)
	for prevSuffix > prefix && currSuffix > prefix && prevRunes[prevSuffix-1] == currRunes[currSuffix-1] {
		prevSuffix--
		currSuffix--
	}
	removed := prevSuffix - prefix
	inserted := currSuffix - prefix
	switch {
	case removed == 0 && inserted > 0:
		return completionEditInsert
	case removed > 0 && inserted == 0:
		return completionEditDelete
	default:
		return completionEditReplace
	}
}

func completionEditShouldTrigger(text string, caret int, ctx completionContext, kind completionEditKind) bool {
	if kind == completionEditNone {
		return false
	}
	if ctx.Prefix != "" || ctx.Qualifier != "" {
		return true
	}
	if kind == completionEditInsert {
		// A dot is an explicit qualifier trigger (table.column completion).
		at := byteOffsetAtRune(text, caret)
		return at > 0 && text[at-1] == '.'
	}
	return false
}

func (s *completionState) moveActive(delta int) {
	if s.count == 0 {
		return
	}
	s.active = (s.active + delta + s.count) % s.count
	if s.active < s.first {
		s.first = s.active
	}
	if s.active >= s.first+completionPopupRows {
		s.first = s.active - completionPopupRows + 1
	}
}

func (s *completionState) addBuiltins(prefix string) {
	s.addPrefixMatches(sqlKeywords[:], prefix, completionKeyword, "关键字")
	s.addPrefixMatches(sqlFunctions[:], prefix, completionFunction, "函数")
}

func (s *completionState) addPrefixMatches(items []string, prefix string, kind completionKind, detail string) {
	for _, item := range items {
		if s.count >= completionLimit {
			return
		}
		if prefix == "" || hasPrefixFoldASCII(item, prefix) {
			s.add(item, detail, kind)
		}
	}
}

func (s *completionState) addFuzzyMatches(catalog *completionCatalog, ctx completionContext) {
	if catalog == nil {
		return
	}
	if ctx.Mode == completionColumn {
		table := ctx.Qualifier
		if alias, ok := s.aliases[normalizeIdentifier(table)]; ok {
			table = alias
		}
		s.addFuzzyItemMatches(catalog.fieldsFor(table), ctx.Prefix, completionColumnKind, table)
		return
	}
	if ctx.Mode == completionTable {
		s.addFuzzyItemMatches(catalog.entities, ctx.Prefix, completionTableKind, "表或视图")
		return
	}
	s.addFuzzyItemMatches(sqlKeywords[:], ctx.Prefix, completionKeyword, "关键字")
	s.addFuzzyItemMatches(sqlFunctions[:], ctx.Prefix, completionFunction, "函数")
	s.addFuzzyItemMatches(catalog.fields, ctx.Prefix, completionColumnKind, "字段")
	s.addFuzzyItemMatches(catalog.entities, ctx.Prefix, completionTableKind, "表或视图")
}

func (s *completionState) addFuzzyItemMatches(items []string, query string, kind completionKind, detail string) {
	for _, item := range items {
		if s.count >= completionLimit {
			return
		}
		if fuzzyMatchASCII(item, query) {
			s.add(item, detail, kind)
		}
	}
}

func (s *completionState) add(text, detail string, kind completionKind) {
	if text == "" || s.count >= completionLimit {
		return
	}
	for i := 0; i < s.count; i++ {
		if equalFoldASCII(s.items[i].Text, text) {
			return
		}
	}
	s.items[s.count] = completionItem{Text: text, Detail: detail, Kind: kind}
	s.count++
}

func parseSQLAliases(text string) map[string]string {
	aliases := make(map[string]string)
	tokens := scanSQLTokens(text)
	for i := 0; i < len(tokens); i++ {
		if !isTableContextKeyword(tokens[i]) || i+1 >= len(tokens) {
			continue
		}
		table := tokens[i+1]
		if table == "" || table == "(" {
			continue
		}
		canonical := normalizeIdentifier(table)
		aliases[canonical] = canonical
		j := i + 2
		if j < len(tokens) && equalFoldASCII(tokens[j], "AS") {
			j++
		}
		if j < len(tokens) && isSQLAlias(tokens[j]) {
			aliases[normalizeIdentifier(tokens[j])] = canonical
		}
	}
	return aliases
}

func scanSQLTokens(text string) []string {
	tokens := make([]string, 0, 24)
	for i := 0; i < len(text); {
		if text[i] == '-' && i+1 < len(text) && text[i+1] == '-' {
			for i < len(text) && text[i] != '\n' {
				i++
			}
			continue
		}
		if text[i] == '/' && i+1 < len(text) && text[i+1] == '*' {
			i += 2
			for i+1 < len(text) && !(text[i] == '*' && text[i+1] == '/') {
				i++
			}
			if i+1 < len(text) {
				i += 2
			}
			continue
		}
		if text[i] == '\'' {
			i++
			for i < len(text) {
				if text[i] == '\'' {
					i++
					if i < len(text) && text[i] == '\'' {
						i++
						continue
					}
					break
				}
				i++
			}
			continue
		}
		if isIdentifierByte(text[i]) {
			start := i
			for i < len(text) && (isIdentifierByte(text[i]) || text[i] == '.') {
				i++
			}
			tokens = append(tokens, text[start:i])
			continue
		}
		if text[i] == '(' || text[i] == ')' {
			tokens = append(tokens, text[i:i+1])
		}
		i++
	}
	return tokens
}

func isSQLAlias(token string) bool {
	return token != "" && token != "(" && token != ")" && !isTableContextKeyword(token) &&
		!equalFoldASCII(token, "WHERE") && !equalFoldASCII(token, "ON") &&
		!equalFoldASCII(token, "GROUP") && !equalFoldASCII(token, "ORDER") &&
		!equalFoldASCII(token, "LEFT") && !equalFoldASCII(token, "RIGHT") &&
		!equalFoldASCII(token, "INNER") && !equalFoldASCII(token, "FULL") &&
		!equalFoldASCII(token, "OUTER") && !equalFoldASCII(token, "JOIN")
}

func normalizeIdentifier(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '[' && s[len(s)-1] == ']' {
		s = s[1 : len(s)-1]
	}
	return lowerASCII(s)
}

func shortIdentifier(s string) string {
	if at := strings.LastIndexByte(s, '.'); at >= 0 && at+1 < len(s) {
		return s[at+1:]
	}
	return s
}

func lowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			return strings.ToLower(s)
		}
	}
	return s
}

func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if foldASCII(a[i]) != foldASCII(b[i]) {
			return false
		}
	}
	return true
}

func hasPrefixFoldASCII(value, prefix string) bool {
	if len(prefix) > len(value) {
		return false
	}
	for i := 0; i < len(prefix); i++ {
		if foldASCII(value[i]) != foldASCII(prefix[i]) {
			return false
		}
	}
	return true
}

func fuzzyMatchASCII(value, query string) bool {
	if query == "" {
		return false
	}
	if initialismMatchASCII(value, query) {
		return true
	}
	match := 0
	for i := 0; i < len(value) && match < len(query); i++ {
		if foldASCII(value[i]) == foldASCII(query[match]) {
			match++
		}
	}
	return match == len(query)
}

func initialismMatchASCII(value, query string) bool {
	match := 0
	wordStart := true
	for i := 0; i < len(value) && match < len(query); i++ {
		b := value[i]
		if wordStart && foldASCII(b) == foldASCII(query[match]) {
			match++
		}
		wordStart = b == '.' || b == '_' || b == '-' || b == ' '
	}
	return match == len(query)
}

func foldASCII(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}
