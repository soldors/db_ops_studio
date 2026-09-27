package sql_query

import (
	"strconv"
	"strings"

	"db_ops_studio/internal/config"
)

// §6.19「SQL 快捷输入模板」的数据层：模板结构、方言绑定、匹配纯函数与密文读写。
//
// 三条口径直接抄 api_client/favorites.go 的既有纪律，不自己发明：① 条数上限；
// ② ensureXxx 懒加载 + 内存副本；③ **读失败即冻结写入**——解密失败后用空列表存一次
// 就把用户的模板全清了，那是一条真实的数据丢失路径。

const (
	// sqlSnippetsFileName 是模板的密文文件名。模板正文里写的是库名、表名、单号，
	// 这些不是偏好而是数据，所以走 AES-256-GCM 而不是 app_settings.json。
	sqlSnippetsFileName = "sql_snippets.enc"
	// maxSQLSnippets 是模板条数上限。与收藏那一档不同：满了**拒绝新增**而不是淘汰最旧
	// （见 validateSQLSnippet），因为这里是用户一条条手写的资产，静默吃掉一条比拒了重。
	maxSQLSnippets = 100
	// snippetCandidateLimit 是补全弹层里模板最多占的名额（completionLimit 共 16）。
	// 不限流的话，一批同前缀的模板能把表名/字段候选挤光。
	snippetCandidateLimit = 4
	// snippetDetailPrefix 是模板候选右侧解释的固定开头，让「快捷输入」与表名区分开。
	snippetDetailPrefix = "快捷输入"
)

// 方言绑定键。存**字符串而不是枚举序号**：序号一旦插队，旧文件里的每一条都会
// 悄悄换到别的引擎上，而这是密文，用户看不见也改不动。
const (
	snippetDialectAll      = "all"
	snippetDialectMSSQL    = "mssql"
	snippetDialectOracle   = "oracle"
	snippetDialectMySQL    = "mysql"
	snippetDialectPostgres = "postgres"
	// snippetDialectUnknown 只当「当前页签连的是哪家」用，不作为绑定值落盘。
	snippetDialectUnknown = "?"
)

// snippetDialectOptions 是配置弹窗里方言下拉的显示项，下标即 Selected。
var snippetDialectOptions = []struct {
	Label string
	Key   string
}{
	{Label: "全部方言", Key: snippetDialectAll},
	{Label: "T-SQL（MSSQL）", Key: snippetDialectMSSQL},
	{Label: "PL/SQL（Oracle）", Key: snippetDialectOracle},
	{Label: "MySQL", Key: snippetDialectMySQL},
	{Label: "PostgreSQL", Key: snippetDialectPostgres},
}

// SQLSnippet 是一条快捷输入模板。
type SQLSnippet struct {
	// Key 是缩写：编辑器里打这个词，弹层第一行就是它。
	Key string
	// Title 是说明，出现在弹层右侧解释与配置弹窗的列表里，不参与匹配。
	Title string
	// Body 是正文，接受候选时整段插入。
	Body string
	// Dialect 是方言绑定；空串按「全部」读（兼容手工编辑过的文件）。
	Dialect string
}

// snippetBinding 归一化绑定值：未知与非空但认不出的键一律当「全部」，
// 宁多给一条候选，也不让用户配的模板凭空消失。
func snippetBinding(snippet SQLSnippet) string {
	switch snippet.Dialect {
	case snippetDialectMSSQL, snippetDialectOracle, snippetDialectMySQL, snippetDialectPostgres:
		return snippet.Dialect
	default:
		return snippetDialectAll
	}
}

// snippetDialectOf 把页签连的引擎映射成模板绑定用的方言键。
//
// 没有连接时返回 snippetDialectUnknown 而**不是**猜一家：与 sqlDialectOf 的
// 「不知道就偏宽、不偏窄」同一口径——未连接时把绑了方言的模板藏起来，用户看到的是
// 「明明配了却不出现」，比多给一条更难排查。
func snippetDialectOf(profile *config.ConnectionProfile) string {
	if profile == nil {
		return snippetDialectUnknown
	}
	switch profile.Type {
	case config.ProfileMSSQL:
		return snippetDialectMSSQL
	case config.ProfileOracle:
		return snippetDialectOracle
	case config.ProfileMySQL:
		return snippetDialectMySQL
	case config.ProfilePostgres:
		return snippetDialectPostgres
	default:
		return snippetDialectUnknown
	}
}

// snippetDialectMatches 判断一条模板在当前方言下能不能用。
func snippetDialectMatches(snippet SQLSnippet, dialect string) bool {
	if dialect == snippetDialectUnknown {
		return true
	}
	binding := snippetBinding(snippet)
	return binding == snippetDialectAll || binding == dialect
}

// snippetDetail 是候选右侧的解释文案：固定前缀 + 说明（没填就说明不了什么）。
// 前缀排在最前是因为弹层右对齐、长说明会被裁掉尾巴，而「这是不是我配的模板」
// 恰恰是最不能被裁掉的那半句。
func snippetDetail(snippet SQLSnippet) string {
	if snippet.Title == "" {
		return snippetDetailPrefix
	}
	return snippetDetailPrefix + " · " + snippet.Title
}

// matchSnippets 按当前前缀与方言挑模板：精确 > 前缀，组内保持用户配的顺序，
// 最多返回 snippetCandidateLimit 条。
//
// 只认前缀，不认子序列：候选来自补全，而补全的其余来源是「打出的词开头匹配」
// （fuzzyMatchASCII 那条子序列通道排在所有前缀源之后）。模板若也走子序列，
// 一个「院」字就能把「住院明细」顶到用户本来要打的表名前面。
func matchSnippets(items []SQLSnippet, prefix, dialect string) []completionItem {
	out := make([]completionItem, 0, snippetCandidateLimit)
	if prefix == "" {
		// 没有缩写在光标上就整包倒出模板：Ctrl+Space 手动触发时前缀是空的，
		// 那一档要给的是 SQL 候选，不是把四条模板顶在最前面。
		return nil
	}
	for pass := 0; pass < 2; pass++ {
		for _, snippet := range items {
			if len(out) >= snippetCandidateLimit {
				return out
			}
			if snippet.Key == "" || !snippetDialectMatches(snippet, dialect) {
				continue
			}
			exact := equalFoldASCII(snippet.Key, prefix)
			if pass == 0 {
				if !exact {
					continue
				}
			} else if exact || !hasPrefixFoldASCII(snippet.Key, prefix) {
				continue
			}
			out = append(out, completionItem{
				Text:   snippet.Key,
				Detail: snippetDetail(snippet),
				Kind:   completionSnippet,
				Insert: snippet.Body,
			})
		}
	}
	return out
}

// snippetDialectOptionIndex 返回绑定值在下拉里的下标，认不出的值回落到「全部」——
// 密文里躺着一条旧键时，弹窗要显示的是可改的默认档而不是空选项。
func snippetDialectOptionIndex(binding string) int {
	for i, option := range snippetDialectOptions {
		if option.Key == binding {
			return i
		}
	}
	return 0
}

// snippetDialectKeyAt 把下拉下标换回绑定值。
func snippetDialectKeyAt(index int) string {
	if index < 0 || index >= len(snippetDialectOptions) {
		return snippetDialectAll
	}
	return snippetDialectOptions[index].Key
}

// sqlSnippetIndexOf 按缩写定位模板（大小写不敏感），找不到返回 -1。
//
// 为什么按下标而不是直接持有 *SQLSnippet：切片会被后续增删搬来搬去，指针留着
// 就是「改到一条已经不在列表里的模板」。
func sqlSnippetIndexOf(items []SQLSnippet, key string) int {
	for i := range items {
		if equalFoldASCII(items[i].Key, key) {
			return i
		}
	}
	return -1
}

// validateSQLSnippet 检查一条待保存的模板，返回要显示给用户的错误文案（"" 表示通过）。
// editingKey 是正在编辑的那条的原缩写，"" 表示新增。
//
// 四条各对应一种真会发生的坏掉：
//   - 缩写含非标识符字符 ⇒ 补全永远取不到这个词作前缀（isIdentifierByte 在第一个
//     非标识符字节处截断），用户配完发现「打了没反应」；
//   - 缩写重复**按大小写不敏感判**：匹配用的就是 equalFoldASCII，放两条只差大小写的
//     进去，第二条永远命中不了，等于存了条死数据；
//   - 正文空 ⇒ 展开成一次「把缩写删掉」，看着像 bug；
//   - 到上限拒绝而不是淘汰：见 maxSQLSnippets。
func validateSQLSnippet(items []SQLSnippet, editingKey string, candidate SQLSnippet) string {
	key := strings.TrimSpace(candidate.Key)
	if key == "" {
		return "缩写不能为空"
	}
	for _, r := range key {
		if !isIdentifierRune(r) {
			return "缩写只能用字母、数字、下划线或中文（空格、点号、连字符会让补全匹配不到）"
		}
	}
	if strings.TrimSpace(candidate.Body) == "" {
		return "正文不能为空"
	}
	if i := sqlSnippetIndexOf(items, key); i >= 0 {
		if !equalFoldASCII(items[i].Key, editingKey) {
			return "缩写 " + items[i].Key + " 已经存在"
		}
	} else if len(items) >= maxSQLSnippets {
		return "模板最多 " + strconv.Itoa(maxSQLSnippets) + " 条，请先删除不用的"
	}
	return ""
}

// upsertSQLSnippet 按缩写覆盖已有条目或追加到末尾，返回新切片（不改入参）。
func upsertSQLSnippet(items []SQLSnippet, candidate SQLSnippet) []SQLSnippet {
	key := strings.TrimSpace(candidate.Key)
	if i := sqlSnippetIndexOf(items, key); i >= 0 {
		next := make([]SQLSnippet, len(items))
		copy(next, items)
		next[i] = candidate
		return next
	}
	return append(append(make([]SQLSnippet, 0, len(items)+1), items...), candidate)
}

// removeSQLSnippet 删掉一条模板，返回新切片。
//
// 刻意不走 `append(items[:i], items[i+1:]...)` 那种原地前移：内存副本同时被每页的
// completionState.snippets 引用（见 §6.19.4「作用域」），原地搬元素会让另一条切片头
// 在帧中读到错位的一行。条数上限 100，复制一次的代价可以忽略。
func removeSQLSnippet(items []SQLSnippet, key string) []SQLSnippet {
	i := sqlSnippetIndexOf(items, key)
	if i < 0 {
		return items
	}
	next := make([]SQLSnippet, 0, len(items)-1)
	next = append(next, items[:i]...)
	return append(next, items[i+1:]...)
}

// loadSQLSnippets 读密文文件；不存在时返回空列表（LoadEncryptedJSON 区分了
// 「还没有数据」与「数据损坏」，这里把前者咽掉）。
func loadSQLSnippets() ([]SQLSnippet, error) {
	var items []SQLSnippet
	if _, err := config.LoadEncryptedJSON(sqlSnippetsFileName, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// saveSQLSnippets 整体加密写回。
func saveSQLSnippets(items []SQLSnippet) error {
	return config.SaveEncryptedJSON(sqlSnippetsFileName, items)
}

// ensureSQLSnippets 在第一次需要时才解密读取，之后只用内存副本。
// 读取失败记进 snippetsErr，后续写入一律冻结。
//
// 不在 NewView 里读：那会让「打开 SQL 查询页」这一次就碰上主密钥
// （LoadOrCreateMasterKey 在密钥不存在时是要写盘的），而大多数用户根本没用过模板。
func (v *View) ensureSQLSnippets() {
	if v.snippetsLoaded {
		return
	}
	v.snippetsLoaded = true
	items, err := loadSQLSnippets()
	if err != nil {
		v.snippetsErr = err.Error()
		return
	}
	v.snippets = items
}

// snippetItems 返回当前内存副本，读失败时是 nil（候选因此为空，不猜）。
func (v *View) snippetItems() []SQLSnippet {
	v.ensureSQLSnippets()
	if v.snippetsErr != "" {
		return nil
	}
	return v.snippets
}

// persistSQLSnippets 把内存副本整体写回。
//
// 返回 false 表示这次没写成（读失败冻结、或写盘自己错了），调用方据此决定要不要
// 说「已保存」。冻结期间状态栏已经由 snippetUnavailable 报过一次原因。
//
// 这道 snippetsErr 守卫是最后一道闸：调用方各自的 snippetUnavailable() 已经拦过一层，
// 但漏掉任何一层的结果都是**用空列表覆盖掉用户的全部模板**——那是不可恢复的数据丢失，
// 所以写盘这一头必须自己认得「我读到的东西是坏的」。
func (v *View) persistSQLSnippets() bool {
	if v.snippetsErr != "" {
		v.snippetUnavailable()
		return false
	}
	if err := saveSQLSnippets(v.snippets); err != nil {
		v.snippetsErr = err.Error()
		v.setStatus("快捷输入保存失败：" + err.Error())
		return false
	}
	return true
}

// snippetUnavailable 在模板读不出来时给出提示，返回是否确实不可用。
func (v *View) snippetUnavailable() bool {
	if v.snippetsErr == "" {
		return false
	}
	v.setStatus("快捷输入不可用：" + v.snippetsErr)
	return true
}
