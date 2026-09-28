package sql_query

import (
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/widget"

	"db_ops_studio/internal/textformat"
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
	// completionSnippet 是用户自配的快捷输入模板（§6.19）。单列一档是因为它的
	// Text 与要插入的内容不是一回事，弹层右侧的解释也不走 completionKindText。
	completionSnippet
)

type completionItem struct {
	Text   string
	Detail string
	Kind   completionKind
	// Insert 是接受这一条时真正写进编辑器的文本，空表示与 Text 相同。
	// 只有模板用它：弹层里读的是缩写，落进文档的是整段正文。
	Insert string
}

// insertText 返回接受候选时要插入的文本。
func (i completionItem) insertText() string {
	if i.Insert != "" {
		return i.Insert
	}
	return i.Text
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

	// snippets 是快捷输入模板的用户级副本（跨页签共享，由 View 每帧把切片头抄进来，
	// 不复制条目）。增删都走 copy-on-write，所以本帧读到的切片不会在帧中被搬动。
	snippets []SQLSnippet
	// snippetDialect 是本页签当前引擎的方言键，用于过滤模板绑定。
	snippetDialect string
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
	// dialect 决定内置词表吃哪一份。方言挂在目录上而不是挂在补全状态上，因为目录
	// 本来就是「按 (资产, 库, Schema) 建、键里已经含了引擎」的那一份对象——
	// 补全状态是每页签一份、而同一页签可以换资产，换资产时目录会跟着换。
	dialect textformat.SQLDialect
	// lastUsed 是最近一次被取用的时刻，只服务「闲置淘汰」（§6.21.28）。
	// 目录里装的是对象名与列名，一次会话里逛过多少个库/模式就有多少份，
	// 长会话下这是唯一会无界长的一格。
	lastUsed time.Time
}

// completionCatalogIdleTTL 是补全目录的闲置期：超过它、且没有页签正指着，
// 这份目录就该被丢掉。10 分钟是 §6.21.15 ③ 拍的建议档。
const completionCatalogIdleTTL = 10 * time.Minute

// completionCatalogSweepInterval 是淘汰扫描的间隔。扫描本身很便宜（一张小 map），
// 但没必要每帧做；排版循环按这一格排下一次。
const completionCatalogSweepInterval = time.Minute

// evictIdleCompletionCatalogs 挑出该丢的目录键：**闲置超过 ttl 且没有任何页签正指着**。
//
// 三档刻意留下：
//   - inUse 里的键一律不丢——目录只有展开树时才填，丢掉它等于让那个页签的补全候选
//     凭空消失，用户得去重新展开一次树（§6.21.28 的第一版方案就是漏了这条，正文里
//     记了为什么 TTL 不能做成"到点就丢"）；
//   - 还在填充的（loading）不丢：填它的协程还握着指针，丢了就是白填一场；
//   - ttl <= 0 视为不做淘汰（与"档位为 0 = 不保持"的老口径同形，手改配置不会把自己坑死）。
//
// 纯函数：时间与集合都由调用方给，闸门不用睡墙钟、也不用起 View。
func evictIdleCompletionCatalogs(catalogs map[string]*completionCatalog, inUse map[string]struct{}, now time.Time, ttl time.Duration) []string {
	if ttl <= 0 || len(catalogs) == 0 {
		return nil
	}
	var evicted []string
	for key, catalog := range catalogs {
		if catalog == nil {
			continue
		}
		if _, used := inUse[key]; used {
			continue
		}
		if catalog.loading {
			continue
		}
		if now.Sub(catalog.lastUsed) < ttl {
			continue
		}
		evicted = append(evicted, key)
	}
	sort.Strings(evicted)
	return evicted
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

// 内置关键字与函数候选按方言取，表在 dialect_terms.go。这里刻意不再留全局数组：
// 以前 `sqlKeywords`/`sqlFunctions` 两份数组被四家方言无条件吃，于是 Oracle 页签
// 建议 `TOP`、MySQL 页签建议 `NVL`，挑中就是一次「无法识别的函数名」的白跑往返。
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

// Version 返回目录版本号，实体集合变化时递增（供着色层做缓存失效）。
// textBytes 汇总目录里实体名与字段名的文本字节数，只给内存取证日志用。
// 按上面的存储布局，三个 map 的键都指向这两个切片里的同一批字符串，所以不再重复计入；
// map 自身的桶开销也不在这里，真要吃它得看堆画像。
func (c *completionCatalog) textBytes() int64 {
	if c == nil {
		return 0
	}
	var n int64
	for _, s := range c.entities {
		n += int64(len(s))
	}
	for _, s := range c.fields {
		n += int64(len(s))
	}
	return n
}

func (c *completionCatalog) Version() uint64 {
	if c == nil {
		return 0
	}
	return c.version
}

// EntitySet 返回实体名的小写集合副本（表/视图），供语法着色判定表名。
func (c *completionCatalog) EntitySet() map[string]struct{} {
	out := make(map[string]struct{}, len(c.entities))
	for _, name := range c.entities {
		out[strings.ToLower(name)] = struct{}{}
	}
	return out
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

// isIdentifierRune 是 isIdentifierByte 的 rune 版本（含 CJK 标识符）。
func isIdentifierRune(r rune) bool {
	if r >= 0x80 {
		return true // CJK 等宽字符可作标识符
	}
	return r == '_' || r == '$' || r == '#' ||
		(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// insertedSegment 当编辑为「纯插入」（无删除）时返回插入的文本。
func insertedSegment(previous, current string) (string, bool) {
	prevRunes := []rune(previous)
	currRunes := []rune(current)
	prefix := 0
	for prefix < len(prevRunes) && prefix < len(currRunes) && prevRunes[prefix] == currRunes[prefix] {
		prefix++
	}
	if len(currRunes) <= prefix {
		return "", false
	}
	return string(currRunes[prefix:]), true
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
	aliasChanged := s.aliasApplied != s.lastAlias
	catalogChanged := catalog.version != s.lastCatalog

	manual := s.manual
	s.manual = false
	if manual {
		s.suppressed = false
	}
	if textChanged {
		// 抑制（Esc）解除收紧：仅当本次编辑在光标处插入了
		// 标识符字符或点号时才唤醒；退格/空格不唤醒。
		if kind := classifyCompletionEdit(previousText, text); kind == completionEditInsert {
			if seg, ok := insertedSegment(previousText, text); ok {
				rs := []rune(seg)
				tail := rs[len(rs)-1]
				if tail == '.' || isIdentifierRune(tail) {
					s.suppressed = false
				}
			}
		}
	}
	// 光标移动（点击/方向键）是导航而非触发：隐藏并等待真实编辑。
	if !textChanged && caret != s.lastCaret {
		s.lastCaret = caret
		s.visible = false
		s.count = 0
		s.active = 0
		s.first = 0
		return false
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
	metadataOnly := !textChanged && !manual
	activeText := ""
	if s.active >= 0 && s.active < s.count {
		activeText = s.items[s.active].Text
	}
	s.context = completionContextAt(text, caret)
	s.count = 0
	s.active = 0
	s.first = 0

	ctx := s.context
	editKind := classifyCompletionEdit(previousText, text)
	if metadataOnly {
		// 仅异步元数据更新（别名解析 / 目录加载完成，文本与光标未变）：
		// 弹窗可见时静默重建候选并保持可见——元数据到达绝不能关闭弹窗；
		// 弹窗未显示时也不得凭空弹出（沿用目录变更不开窗的既有约定）。
		if !s.visible {
			return true
		}
	} else if !manual && !completionEditShouldTrigger(text, caret, ctx, editKind) {
		// 触发门禁只约束真实文本编辑：
		// 仅「光标处于标识符尾部 / 限定符 / 点号触发」才允许弹出，
		// 空格、退格到词外等一律不弹。
		s.visible = false
		return true
	}
	// 模板排在最前：与 sf / sel / user 这类天然重名的补全候选区分靠的是顺序，
	// 不是把别人藏掉（§6.19.4）。
	//
	// 带限定符（dbo.、别名.）时不参与：completionContextAt 把 StartRune 定在点号
	// 之后，接受候选会把正文插成 "dbo.SELECT ..."——一条能敲进文档的垃圾语句。
	if ctx.Qualifier == "" {
		s.addSnippets(matchSnippets(s.snippets, ctx.Prefix, s.snippetDialect))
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
		_, functions := builtinTerms(catalog.dialect)
		s.addPrefixMatches(functions, ctx.Prefix, completionFunction, "函数")
	default:
		s.addBuiltins(catalog, ctx.Prefix)
		s.addPrefixMatches(catalog.fields, ctx.Prefix, completionColumnKind, "字段")
		s.addEntityPrefixMatches(catalog.entities, "", ctx.Prefix, completionTableKind, "表或视图")
	}
	if s.count < completionLimit && ctx.Prefix != "" {
		s.addFuzzyMatches(catalog, ctx)
	}
	s.visible = s.count > 0
	if activeText != "" && metadataOnly {
		// 元数据刷新后尽量保持原高亮候选不变。
		for i := 0; i < s.count; i++ {
			if equalFoldASCII(s.items[i].Text, activeText) {
				s.active = i
				break
			}
		}
		if s.active < s.first {
			s.first = s.active
		}
		if s.active >= s.first+completionPopupRows {
			s.first = s.active - completionPopupRows + 1
		}
	}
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

func (s *completionState) addBuiltins(catalog *completionCatalog, prefix string) {
	keywords, functions := builtinTerms(catalog.dialect)
	s.addPrefixMatches(keywords, prefix, completionKeyword, "关键字")
	s.addPrefixMatches(functions, prefix, completionFunction, "函数")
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
	keywords, functions := builtinTerms(catalog.dialect)
	s.addFuzzyItemMatches(keywords, ctx.Prefix, completionKeyword, "关键字")
	s.addFuzzyItemMatches(functions, ctx.Prefix, completionFunction, "函数")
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

// shortName 返回限定名的末段（去掉 schema 前缀），如 "dbo.orders" → "orders"。
// 无 '.' 的原样返回，用于补全候选只显示表/视图名而非 "schema.table"。
func shortName(name string) string {
	if at := strings.LastIndexByte(name, '.'); at >= 0 && at+1 < len(name) {
		return name[at+1:]
	}
	return name
}

func (s *completionState) add(text, detail string, kind completionKind) {
	// 仅显示/插入表名（去掉 schema 前缀，如 dbo.orders → orders）；
	// 匹配不受影响：匹配仍按 catalog 中完整限定名进行。
	s.addAs(shortName(text), detail, kind, "")
}

// addAs 是 add 的「文本原样收下」那一档，模板候选走它：缩写本身就是用户打出来的词，
// 过一道 shortName 会把带点的键切成后半段，而切掉的正是匹配用的那一段。
// insert 非空时是接受后要落进编辑器的正文（见 completionItem.Insert）。
func (s *completionState) addAs(text, detail string, kind completionKind, insert string) {
	if text == "" || s.count >= completionLimit {
		return
	}
	for i := 0; i < s.count; i++ {
		if equalFoldASCII(s.items[i].Text, text) {
			return
		}
	}
	s.items[s.count] = completionItem{Text: text, Detail: detail, Kind: kind, Insert: insert}
	s.count++
}

// addSnippets 把模板候选抄进结果区，名额单独限在 snippetCandidateLimit 条：
// 总名额 completionLimit 是共享的，不限流的话一批同前缀的模板能把表名/字段挤光。
// 上限由 matchSnippets 保证，这里只守总闸。
func (s *completionState) addSnippets(items []completionItem) {
	for _, item := range items {
		s.addAs(item.Text, item.Detail, item.Kind, item.Insert)
	}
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
