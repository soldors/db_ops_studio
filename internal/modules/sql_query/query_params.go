package sql_query

import (
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"db_ops_studio/internal/config"
)

// §6.20.14「参数化查询」：占位符识别、值档，以及按下发顺序排好的参数。
//
// 这一族要解决的从来不是"能不能拼出安全的 SQL"——把值拼进文本那条路本包刚在
// §6.20.13 修过一次转义洞，而拼串的风险是修不完的。这里走驱动的参数绑定：
// 语句文本逐字节照原样发出去，值单独走一条通道，服务器自己把它们对上。
//
// 四家的占位符写法与下发方式互不通用，且**都不是我们说了算**（下面每条都给了驱动本体的
// 出处，版本即 go.mod 里钉的那一颗）：
//
//	MySQL   v1.8.1  认 `?`。带值时 QueryContext 返回 ErrSkip 改走 prepare（connection.go:375-377），
//	        参数个数由服务器在 prepare 时报回（statement.go:39-41 的 NumInput 读 paramCount，
//	        该值来自 packets.go:899）；个数不符是 packets.go:965-970 的「argument count mismatch」。
//	        我们的 DSN 从不设 InterpolateParams（view.go:856-867），所以值不会被驱动先在客户端拼进文本。
//	PostgreSQL v1.10.9 认 `$n`。QueryContext 逐下标把 nv.Value 抄进切片、**从不读 nv.Name**
//	        （conn_go18.go:18-22），所以名字在这里没有意义，只有位置有——见 dollarSlots 那条排序。
//	Oracle  v2.8.19 认 `:name`。NumInput 恒返回 -1（command.go:2372-2374），stdlib 那道个数检查
//	        对它根本不触发；带具名值时驱动用 `:(\w+)` 重扫语句文本（utils.go:102-116），
//	        再按**逐字节相等**匹配名字（command.go:2058），文本里有、绑定表里没的名字直接报错
//	        （:2064-2066）。
//	MSSQL   v1.7.2 认 `@name`。注册名 "sqlserver" 那一台 processQueryText=false（mssql.go:32-38），
//	        prepare 时不扫也不改写文本（:479-483）——`?` 在这里不是占位符，别认。
//	        有值就不再走 SqlBatch 而是 sp_executesql RPC（:543-552、rpc.go:38），
//	        没给名字的位置值被命名为 `@p{Ordinal}`（:655-659）。
//
// 识别表只认「这一家今天必然跑不通」的那个记号，这条判据也是本项不需要开关档的理由：
// 今天没有任何一条路径会把一个裸的 `?`／`$1`／`:x`／`@x` 变成一次成功的查询——MySQL 在
// 不带值时把原文当 comQuery 发出去（connection.go:386-387），服务器把这个记号当语法错误。
// 认出来只会让原本必红的脚本变绿，不会把原本能跑的脚本改坏。唯一的反向风险是 MSSQL 的
// `@x` 与 T-SQL 局部变量同名，处理见 declaresTSQLVars。

// 值档。四档，不更多：再多一档就要在弹窗里问精度、时区、编码，而那些都能由"文本档原样绑"
// 覆盖，且默认档必须是"所见即所绑"。
const (
	queryParamKindText = iota
	queryParamKindNumber
	queryParamKindTime
	queryParamKindNull
)

// queryParamKindLabels 是值档下拉的候选，顺序即上面那四个常量。
var queryParamKindLabels = []string{"文本", "数值", "日期时间", "NULL"}

func queryParamKindOfLabel(label string) int {
	for i, candidate := range queryParamKindLabels {
		if candidate == label {
			return i
		}
	}
	return queryParamKindText
}

// queryParamValue 是弹窗里一行编辑完的值。
//
// 空文本按**文本档**绑成空串，不偷偷变 NULL：`col = ”` 与 `col IS NULL` 是两个结果集，
// 查询工具把前者改成后者是最不该犯的那类错。要 NULL 就选 NULL 档。
// 这与过程弹窗"空值一律按 NULL"（execProcLiteral:121）相反，理由是那边每一行都带着
// 服务器给的声明类型，"留空"除了 NULL 没有第二种解释；这边没有类型可读。
type queryParamValue struct {
	Kind int
	Text string
}

// queryParamSlot 是认出来的一格占位符。
type queryParamSlot struct {
	// Stmt 是它所属语句在本次切分里的序号，1 基——参数是**按语句**下发的。
	Stmt int
	// Key 是值表里的键。具名档跨语句共用一格（同一个 `:mrn` 在三条语句里出现，填一次），
	// 位置档按"第几条·第几格"各占一格（PG 的两条语句里的 `$1` 是两次独立 prepare，
	// 本来就不是同一个参数）。
	Key string
	// Name 是去掉前缀后的参数名（`:mrn` 给出 mrn）；位置档为空。具名档按它拼 NamedArg。
	Name string
	// Text 是占位符原文（含前缀），弹窗左边那一格读它。
	Text string
	// Pos 是位置档在本条语句里的下发序号（1 基）；具名档为 0。
	Pos int
	// Start 是这一格在**所属语句文本**里的字节偏移，用来报编辑器行号（§6.20.11 那把尺）。
	Start int
	// Line 是这一格在编辑器里的 1 基行号；本次执行没有全文标尺时为 0（不报）。
	Line int
}

// queryParamPosLocus 是位置档那一格的定位写法。弹窗标签与报错文案共用这一个常量：
// 两处说的是同一件事，抄两份过几轮就会飘出一深一浅两套说法。
const queryParamPosLocus = "第 %d 条第 %d 格"

// labeled 把定位片段包进一对全角括号；空片段（那一档没有这个定位）跳过，
// 一个都不剩时只留原文。
func (s queryParamSlot) labeled(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	if len(kept) == 0 {
		return s.Text
	}
	return s.Text + "（" + strings.Join(kept, "，") + "）"
}

// posPart 回位置档的「条·格」，具名档回空（它的原文里自带名字）。
func (s queryParamSlot) posPart() string {
	if s.Name != "" {
		return ""
	}
	return fmt.Sprintf(queryParamPosLocus, s.Stmt, s.Pos)
}

// linePart 回编辑器行号那一段；没有标尺（未经 detectQueryParams 加工的格子）时回空，
// 报出"第 0 行"比不报更容易把人带错地方。
func (s queryParamSlot) linePart() string {
	if s.Line <= 0 {
		return ""
	}
	return fmt.Sprintf("第 %d 行", s.Line)
}

// dialogLabel 是弹窗那一行左边的名字。具名档跨语句共用，只写原文就够；
// 位置档必须带上「条·格」这一对坐标，因为 (Stmt, Pos) 是唯一**由构造保证不重复**的键
// （Key 就是用它俩拼的）。行号在这里不够用：`SELECT ?; SELECT ?` 写成一行时两条语句
// 撞在同一个行号、同一个格序号上，弹窗就会画出两行一模一样的标签，用户无从知道哪一格
// 对应哪个值。语句序号也与 §6.20.10 的报错同一套坐标（「第 N 条语句失败」）。
func (s queryParamSlot) dialogLabel() string {
	return s.labeled(s.posPart())
}

// errorLabel 是报错里的那一格：弹窗标签那对坐标之外再补编辑器行号。报错打在状态栏或
// 弹窗底部的错误行上，用户接下来要做的事是"回到编辑器里找到那一格改一改"，行号才是他
// 正看着的那一栏（§6.20.11 同一把尺）。
func (s queryParamSlot) errorLabel() string {
	return s.labeled(s.posPart(), s.linePart())
}

// queryArgs 是一次执行备好的参数，与切分器交回的语句一一对齐。
// 空（nil）就是"这一次没有参数"，调用方据此走不带参数的那条老路。
type queryArgs [][]interface{}

// forStmt 取第 index 条语句（1 基）的参数。越界回 nil 而不是 panic：
// 多一条少一条语句在这里都该退化成"不带参数"，而不是把执行协程弄崩。
func (a queryArgs) forStmt(index int) []interface{} {
	if index < 1 || index > len(a) {
		return nil
	}
	return a[index-1]
}

// detectQueryParams 是点击那一刻在 UI 线程上的入口：认格子，并顺手把每一格的编辑器行号
// 按**用户正看着的那一栏**数出来（同一把尺，见 sqlScript.lineCol 与 §6.20.11）。
func detectQueryParams(script sqlScript, profileType config.ProfileType) []queryParamSlot {
	dialect := sqlDialectForProfile(profileType)
	spans := splitSQLStatementSpansForProfile(script.Text, profileType)
	if declaresTSQLVars(spans, dialect) {
		return nil
	}
	var slots []queryParamSlot
	for i, span := range spans {
		found := querySlotsInStatement(maskedQueryText(span.Text, dialect), span.Text, i+1, dialect)
		slots = append(slots, found...)
	}
	for i := range slots {
		stmt := slots[i].Stmt
		if stmt < 1 || stmt > len(spans) {
			continue
		}
		line, _ := script.lineCol(spans[stmt-1].Start + slots[i].Start)
		slots[i].Line = line
	}
	return slots
}

// declaresTSQLVars 是 MSSQL 那颗唯一的反向判据（见本文件抬头最后一段）：T-SQL 的 `@x`
// 首先是**局部变量**，而变量的作用域是"整个批"。本工具的切分器已经按分号把批切成了逐条
// 语句，所以 `DECLARE @d int; SELECT @d` 这一份今天本来就跑不通（第 2 条报 Must declare
// the scalar variable）——正因为它今天红，这里若给它长出参数弹窗就是**错到看不见**：
// 用户填的值被 sp_executesql 绑成一个同名参数，那一条"成功"了，打印出来的却不是他
// 声明的那个变量，而界面上一个字都没说。
//
// 所以判据是整段脚本级（不是逐条）：这里出现过顶层 DECLARE，这一份就不认任何 `@x`。
// 代价是同一份脚本里真正的参数（`WHERE mrn = @mrn`）也一起不绑——它与今天一样红，
// 用户把那句单独选出来执行就能拿到弹窗。两种错不等价：一种是少一次便利，另一种是
// 把病人标识号对上另一个值。
//
// 判据取"出现过 DECLARE 这颗关键字"而不是"逐个名字回溯声明处"：T-SQL 的变量必须先
// DECLARE 才能 SET／SELECT 赋值，所以带变量的脚本一定撞得到这颗关键字；而逗号续列
// （`DECLARE @a int, @b varchar`）按名字回溯就会漏掉 @b。
//
// 关键字必须出自 scanSQLWordsDialect 的顶层词（Depth==0），不能按子串找：列名
// （`FROM declarations`）、字符串与方括号标识符里都出现这七个字母，而"参数弹窗忽然
// 不出现了"这种失效用户查不出原因。
func declaresTSQLVars(spans []statementSpan, dialect sqlDialect) bool {
	if dialect != sqlDialectMSSQL {
		return false
	}
	for _, span := range spans {
		if hasTopLevelSQLWordDialect(span.Text, "DECLARE", dialect) {
			return true
		}
	}
	return false
}

// querySlotsInStatement 认一条语句里的占位符，返回的顺序就是**这条语句的下发顺序**。
// 方言之外（generic／未知资产）一律不认：宁可不绑，也不猜一套写法发给服务器。
func querySlotsInStatement(masked, raw string, stmt int, dialect sqlDialect) []queryParamSlot {
	switch dialect {
	case sqlDialectMySQL:
		return questionSlots(masked, raw, stmt)
	case sqlDialectPostgres:
		return dollarSlots(masked, raw, stmt)
	case sqlDialectOracle:
		return colonSlots(masked, raw, stmt)
	case sqlDialectMSSQL:
		// `?` 在 sqlserver 那一台不是占位符（prepare 不改写文本，见抬头 MSSQL 那一行），不认。
		// 与 T-SQL 局部变量同名的风险由 detectQueryParams 里那颗脚本级的 DECLARE 判据挡掉。
		return namedSlots(masked, raw, stmt, '@', true)
	default:
		return nil
	}
}

// queryParamRows 把格子收成弹窗的行：按 Key 去重、保持首次出现的顺序。
func queryParamRows(slots []queryParamSlot) []queryParamSlot {
	rows := make([]queryParamSlot, 0, len(slots))
	seen := make(map[string]bool, len(slots))
	for _, slot := range slots {
		if seen[slot.Key] {
			continue
		}
		seen[slot.Key] = true
		rows = append(rows, slot)
	}
	return rows
}

// stmtCountOfQueryScript 是备参数时要对齐的语句条数：值表只覆盖**被引用到**的格子，
// 而 queryArgs 要按条数摆好，所以这里再问一次切分器而不是从格子里推。
func stmtCountOfQueryScript(script string, profileType config.ProfileType) int {
	return len(splitSQLStatementsDialect(script, sqlDialectForProfile(profileType)))
}

// buildQueryArgs 把值表喂给格子，产出按语句对齐的参数列表。
// 任一格子缺值就报错，不猜默认值：填错一格该停在这一次执行之前。
func buildQueryArgs(slots []queryParamSlot, stmtCount int, values map[string]queryParamValue) (queryArgs, error) {
	if len(slots) == 0 {
		return nil, nil
	}
	out := make(queryArgs, stmtCount)
	for _, slot := range slots {
		// 先核对结构再核对值：格子落在切分结果之外时，"没有填值"是同一件事的下游症状，
		// 报出来会把人引向弹窗而不是真正不对的那一步。
		if slot.Stmt < 1 || slot.Stmt > stmtCount {
			return nil, fmt.Errorf("参数 %s 落在第 %d 条语句之外（本次只切出 %d 条）", slot.errorLabel(), slot.Stmt, stmtCount)
		}
		value, ok := values[slot.Key]
		if !ok {
			return nil, fmt.Errorf("参数 %s 没有填值", slot.errorLabel())
		}
		driven, err := queryDriverValue(slot, value)
		if err != nil {
			return nil, err
		}
		if slot.Name != "" {
			out[slot.Stmt-1] = append(out[slot.Stmt-1], sql.Named(slot.Name, driven))
			continue
		}
		out[slot.Stmt-1] = append(out[slot.Stmt-1], driven)
	}
	return out, nil
}

// queryDriverValue 把一格值变成递给驱动的值。
//
// 数值与日期时间那两档的**判据与过程弹窗同源**：同一对 procDateOnly／procTimeStamp
// （exec_procedure.go:79-81）、同一颗 strconv 解析。两处各写一份"什么算合法日期"迟早会飘，
// 而飘出来的形状是"同一个值在过程弹窗里能执行、在参数表里被拒"。
func queryDriverValue(slot queryParamSlot, value queryParamValue) (interface{}, error) {
	switch value.Kind {
	case queryParamKindNull:
		return nil, nil
	case queryParamKindNumber:
		text := strings.TrimSpace(value.Text)
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return n, nil
		}
		if f, err := strconv.ParseFloat(text, 64); err == nil {
			// NaN／±Inf 是 ParseFloat 放行的字面量，却不是任何一家的数值列能收的值：
			// 绑下去服务器回的是「Incorrect value 'NaN'」这类错，而报错里既没有格子的名字
			// 也没有行号。在这里拦下，说的是同一件事实实在在的话。
			if math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, fmt.Errorf("参数 %s 选了数值档，%q 不是可绑定的数值", slot.errorLabel(), text)
			}
			return f, nil
		}
		return nil, fmt.Errorf("参数 %s 选了数值档，当前值 %q 不是数字", slot.errorLabel(), value.Text)
	case queryParamKindTime:
		text := strings.TrimSpace(value.Text)
		if !procDateOnly.MatchString(text) && !procTimeStamp.MatchString(text) {
			return nil, fmt.Errorf("参数 %s 选了日期时间档，请按 2024-01-31 或 2024-01-31 13:45:00 填写", slot.errorLabel())
		}
		// T 分隔是 procTimeStamp 放行的写法（与 oracleTimeStampLiteral 同一条收口）。
		normalized := strings.Replace(text, "T", " ", 1)
		for _, layout := range []string{"2006-01-02", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
			if parsed, err := time.ParseInLocation(layout, normalized, time.Local); err == nil {
				return parsed, nil
			}
		}
		return nil, fmt.Errorf("参数 %s 的日期时间 %q 读不出来", slot.errorLabel(), text)
	default:
		// 文本档**不裁空白**：值里那个尾随空格是用户填的，绑之前把它删掉才是替用户做了决定。
		return value.Text, nil
	}
}

// 下面几颗是四种占位符各一的识别器。共同纪律有两条：只在遮罩剩下的位置上认，
// 且**打头那个字符前面不许是标识符的一部分**——`a$1` 在 PG 里是一个合法列名，
// 不是"列 a 加上参数 1"，把它当参数会发出去一条服务器读不懂的语句。

func questionSlots(masked, raw string, stmt int) []queryParamSlot {
	var out []queryParamSlot
	for i := 0; i < len(masked); i++ {
		if masked[i] != '?' || precededByWord(masked, i) {
			continue
		}
		n := len(out) + 1
		out = append(out, queryParamSlot{
			Stmt:  stmt,
			Key:   positionalKey(stmt, n),
			Text:  placeholderText(raw, i, i+1),
			Pos:   n,
			Start: i,
		})
	}
	return out
}

func dollarSlots(masked, raw string, stmt int) []queryParamSlot {
	var nums []int
	offsets := make(map[int]int, 4)
	for i := 0; i < len(masked); i++ {
		if masked[i] != '$' || precededByWord(masked, i) {
			continue
		}
		end := i + 1
		for end < len(masked) && isQueryParamDigit(masked[end]) {
			end++
		}
		if end > i+1 {
			if n, err := strconv.Atoi(masked[i+1 : end]); err == nil && n > 0 && offsets[n] == 0 {
				nums = append(nums, n)
				offsets[n] = i
			}
			i = end - 1
			continue
		}
	}
	// lib/pq 把名字丢掉、只按下标抄值（pq/conn_go18.go:18-22），而服务器按 $1、$2 对位绑值
	// ⇒ 下发顺序必须是**编号升序**，不是出现顺序。`SELECT $2, $1` 就是这一条的存在理由。
	sort.Ints(nums)
	out := make([]queryParamSlot, 0, len(nums))
	for _, n := range nums {
		at := offsets[n]
		out = append(out, queryParamSlot{
			Stmt:  stmt,
			Key:   positionalKey(stmt, n),
			Text:  placeholderText(raw, at, at+1+len(strconv.Itoa(n))),
			Pos:   n,
			Start: at,
		})
	}
	return out
}

func colonSlots(masked, raw string, stmt int) []queryParamSlot {
	return namedSlots(masked, raw, stmt, ':', false)
}

// namedSlots 认「前缀 + 标识符」，按名字去重、保持首次出现顺序。
// foldCase 只有 MSSQL 给 true：T-SQL 的变量名不分大小写（@Mrn 与 @mrn 是同一个），
// 而 Oracle 那两个拼法是两个绑定变量——驱动按逐字节相等匹配名字（go-ora command.go:2058
// 的 `par.Name == names[x]`），折了大小写就会绑出一个「名字对不上」的错（:2064-2066）。
func namedSlots(masked, raw string, stmt int, prefix byte, foldCase bool) []queryParamSlot {
	var out []queryParamSlot
	seen := make(map[string]bool, 4)
	for i := 0; i < len(masked); i++ {
		if masked[i] != prefix || precededByWord(masked, i) {
			continue
		}
		if i+1 < len(masked) && masked[i+1] == prefix {
			// @@version／@@IDENTITY 是全局函数。整对跳过，别把第二个 @ 再认一遍。
			i++
			continue
		}
		end := i + 1
		for end < len(masked) && isQueryParamNameByte(masked[end]) {
			end++
		}
		if end == i+1 {
			continue
		}
		name := masked[i+1 : end]
		key := "n:" + name
		if foldCase {
			key = "n:" + strings.ToLower(name)
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, queryParamSlot{
				Stmt:  stmt,
				Key:   key,
				Text:  placeholderText(raw, i, end),
				Name:  placeholderText(raw, i+1, end),
				Start: i,
			})
		}
		i = end - 1
	}
	return out
}

func positionalKey(stmt, pos int) string {
	return fmt.Sprintf("p%d:%d", stmt, pos)
}

// placeholderText 从**未遮罩**的原文里取这一段。masked 与 raw 等长、只在同位移上换字节，
// 所以偏移可以直接借用：弹窗要显示用户写的那串字符，不是遮罩后的空格。
func placeholderText(raw string, from, to int) string {
	if from < 0 || to <= from || to > len(raw) {
		return ""
	}
	return raw[from:to]
}

func precededByWord(text string, at int) bool {
	return at > 0 && isSQLWordByte(text[at-1])
}

func isQueryParamDigit(c byte) bool { return c >= '0' && c <= '9' }

func isQueryParamNameByte(c byte) bool {
	return isSQLWordByte(c) || c == '#'
}

// maskedQueryText 把语句里"不是代码"的字节换成空格：字符串、双引号标识符、方括号标识符、
// 反引号标识符、`--`／`#`／`/* */` 注释，以及非 MySQL 的 `$$`／`$tag$` 引用体。
// 识别占位符只在下标没被遮掉的位置上认，所以 `WHERE note = '时间?'` 里那个问号不该长出
// 一格参数，`-- 用 ? 传日期` 也不该。长度与其余字节都不改，所以格子的偏移仍指回原文。
//
// **明知故犯的第三份 skip 规则**：切分器（splitSQLStatementSpansDialect，script_exec.go:230
// 起）要逐字节还原用户文本，改不成"遮罩之后再切"；把语句分类那条热路（statementKindOfDialect
// 用的 scanSQLWordsDialect，:586 起）搬到遮罩上，本批不担那个风险。两份语义对不齐的代价
// 由闸门来付：TestQueryParamMaskAgreesWithSplitter 让同一批输入分别问"切分器在这里断不断句"
// 和"遮罩在这里可不可见"，两边必须同步翻转——那条断言红的时候，就是这两份该合一颗的时候。
func maskedQueryText(text string, dialect sqlDialect) string {
	out := []byte(text)
	blank := func(from, to int) {
		if to > len(out) {
			to = len(out)
		}
		for i := from; i < to; i++ {
			out[i] = sqlSpace
		}
	}
	mysqlEscapes := dialect == sqlDialectMySQL
	for i := 0; i < len(text); i++ {
		c := text[i]
		next := byte(0)
		if i+1 < len(text) {
			next = text[i+1]
		}
		switch {
		case c == sqlDash && next == sqlDash:
			end := queryLineEndOf(text, i)
			blank(i, end)
			i = end - 1
		case c == sqlSlash && next == sqlStar:
			end := strings.Index(text[i+2:], string([]byte{sqlStar, sqlSlash}))
			if end < 0 {
				blank(i, len(text))
				return string(out)
			}
			end = i + 2 + end + 2
			blank(i, end)
			i = end - 1
		case dialect == sqlDialectMySQL && c == sqlHash:
			end := queryLineEndOf(text, i)
			blank(i, end)
			i = end - 1
		case c == sqlApostrophe, c == sqlQuote, c == sqlBacktick, c == sqlLBracket:
			closer := c
			if c == sqlLBracket {
				closer = sqlRBracket
			}
			end := skipQuotedRun(text, i, closer, mysqlEscapes)
			blank(i, end)
			i = end - 1
		case c == sqlDollar && dialect != sqlDialectMySQL:
			tag := dollarQuoteTagAt(text, i)
			if tag == "" {
				continue
			}
			end := strings.Index(text[i+len(tag):], tag)
			if end < 0 {
				blank(i, len(text))
				return string(out)
			}
			end = i + len(tag) + end + len(tag)
			blank(i, end)
			i = end - 1
		}
	}
	return string(out)
}

// skipQuotedRun 返回从 text[at]（一个定界符）起那一段"被引起来的东西"的结束偏移（不含）。
// 收尾定界符算进这一段（它属于字面量，不属于代码）。未闭合就一路到结尾——与切分器同一条
// 读法：`WHERE a='x?` 那半个串在两家眼里都吞掉后面的全部。
func skipQuotedRun(text string, at int, closer byte, mysqlEscapes bool) int {
	for i := at + 1; i < len(text); i++ {
		if mysqlEscapes && text[i] == sqlBackslash {
			i++
			continue
		}
		if text[i] == closer {
			if i+1 < len(text) && text[i+1] == closer {
				i++
				continue
			}
			return i + 1
		}
	}
	return len(text)
}

func queryLineEndOf(text string, at int) int {
	if end := strings.IndexByte(text[at:], sqlLF); end >= 0 {
		return at + end
	}
	return len(text)
}
