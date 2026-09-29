package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
)

// 参数方向。三家数据库都用同一组常量，方言差异只在字面量与回读通道上。
const (
	procParamIn = iota
	procParamOut
	procParamInOut
)

// execProcParam 是执行存储过程弹窗里的一行参数。
//
// Value 是唯一真值，输入框只是它的视图。校验、生成脚本、执行三条路径读同一份数据，
// 才不会出现在界面上看到的和真正执行出去的不是一个字。
type execProcParam struct {
	Name      string
	Type      string // 展示与声明用的类型串，例如 nvarchar(50)
	BaseType  string // 小写基础类型名，决定字面量怎么写
	CharLen   int    // 字符上限；0 表示未知或不限
	Direction int
	Value     string
	Manual    bool // 手工添加的行（目录读不到时由用户自己填）
}

// procParamMeta 是从数据库目录里读出来的一行形参定义。
type procParamMeta struct {
	Name      string
	Type      string
	BaseType  string
	CharLen   int
	Direction int
}

func procParamDirectionLabel(direction int) string {
	switch direction {
	case procParamOut:
		return "OUT"
	case procParamInOut:
		return "IN OUT"
	default:
		return "IN"
	}
}

func procDirectionOfLabel(label string) int {
	switch strings.ToUpper(strings.TrimSpace(label)) {
	case "OUT":
		return procParamOut
	case "IN OUT", "INOUT":
		return procParamInOut
	default:
		return procParamIn
	}
}

// procParamDirectionLabels 是方向下拉的候选，顺序即 procParam* 常量的顺序。
var procParamDirectionLabels = []string{"IN", "OUT", "IN OUT"}

// 手工行的参数名要能安全拼进脚本。元数据里的名字本来就来自数据库，
// 这一层校验挡的是用户自己敲进来的那一半。
var procParamNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_$#@]{0,127}$`)

// procTypePattern 允许 "varchar(50)"、"decimal(18,2)"、"timestamp with time zone"，
// 但不放行括号以外的任何结构，避免手工类型串变成注入入口。
var procTypePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_ ]*(\(\s*\d{1,5}\s*(,\s*\d{1,5}\s*)?\))?$`)

var procDateOnly = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

var procTimeStamp = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}(:\d{2}(\.\d{1,9})?)?$`)

// procNumericTypes 汇总三家库里可以按裸数字面量传参的基础类型。
var procNumericTypes = map[string]bool{
	"tinyint": true, "smallint": true, "int": true, "integer": true, "mediumint": true,
	"bigint": true, "int2": true, "int4": true, "int8": true,
	"decimal": true, "numeric": true, "dec": true, "fixed": true,
	"float": true, "double": true, "real": true, "binary_float": true, "binary_double": true,
	"money": true, "smallmoney": true, "number": true, "pls_integer": true,
	"binary_integer": true, "serial": true, "year": true,
}

var procTemporalTypes = map[string]bool{
	"date": true, "time": true, "datetime": true, "datetime2": true,
	"smalldatetime": true, "datetimeoffset": true, "timestamp": true,
	"timestamptz": true, "timestamp with time zone": true, "time with time zone": true,
	"local datetime": true, "local time": true,
}

var procWideTextTypes = map[string]bool{
	"nvarchar": true, "nchar": true, "ntext": true, "nvarchar2": true, "xml": true,
}

func procBaseType(param *execProcParam) string {
	if param == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(param.BaseType))
}

func procIsNumericType(baseType string) bool { return procNumericTypes[baseType] }

func procIsTemporalType(baseType string) bool { return procTemporalTypes[baseType] }

func procIsBitType(baseType string) bool {
	return baseType == "bit" || baseType == "bool" || baseType == "boolean"
}

// execProcLiteral 把一行参数变成写进脚本的字面量。
//
// 空值一律按 NULL：填参界面没有第三种输入状态，「留空」除了 NULL 没有别的解释。
// MSSQL 的宽文本用 N'…'，否则中文形参要在代码页上折一次。
//
// noBackslashEscapes 只有 MySQL 读：那家的字符串字面量默认让反斜杠转义下一字节，另外三家不是。
func execProcLiteral(profileType config.ProfileType, param *execProcParam, noBackslashEscapes bool) (string, error) {
	esc := escapeSQLString
	if profileType == config.ProfileMySQL {
		esc = func(value string) string { return escapeMySQLLiteral(value, noBackslashEscapes) }
	}
	if param == nil {
		return "NULL", nil
	}
	value := strings.TrimSpace(param.Value)
	baseType := procBaseType(param)
	if value == "" {
		return "NULL", nil
	}
	switch {
	case procIsBitType(baseType):
		switch value {
		case "1", "true", "TRUE", "True":
			// PL/SQL 的 BOOLEAN 只认 TRUE/FALSE，写 1 会报 PLS-00382。
			if profileType == config.ProfileOracle {
				return "TRUE", nil
			}
			return "1", nil
		case "0", "false", "FALSE", "False":
			if profileType == config.ProfileOracle {
				return "FALSE", nil
			}
			return "0", nil
		default:
			return "", fmt.Errorf("参数 %s 是 %s，只能填 1 或 0", procParamDisplayName(param), baseType)
		}
	case procIsNumericType(baseType):
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return "", fmt.Errorf("参数 %s 是数值类型，当前值 %q 无法解析", procParamDisplayName(param), value)
		}
		return value, nil
	case procIsTemporalType(baseType):
		if !procDateOnly.MatchString(value) && !procTimeStamp.MatchString(value) {
			return "", fmt.Errorf("参数 %s 是日期时间类型，请按 2024-01-31 或 2024-01-31 13:45:00 填写", procParamDisplayName(param))
		}
		if profileType == config.ProfileOracle {
			if procDateOnly.MatchString(value) {
				return "DATE '" + value + "'", nil
			}
			return oracleTimeStampLiteral(value), nil
		}
		return "'" + esc(value) + "'", nil
	default:
		literal := "'" + esc(value) + "'"
		if profileType == config.ProfileMSSQL && procWideTextTypes[baseType] {
			literal = "N" + literal
		}
		return literal, nil
	}
}

// oracleTimeStampLiteral 把界面接受的日期时间规范成 TO_DATE 认得的 19 字符形态。
// procTimeStamp 放行的是「秒可省、日期与时间之间可以写 T」，所以 2024-01-31 13:45
// 这种 16 字符的合法输入，按老的 value[:19] 切法直接越界 panic；带 T 的写法又会撞上
// 'YYYY-MM-DD HH24:MI:SS' 掩码里的空格位。两种都得在这里收口，而不是指望调用方先校验长度。
func oracleTimeStampLiteral(value string) string {
	value = strings.Replace(value, "T", " ", 1)
	if len(value) == 16 {
		value += ":00"
	}
	if dot := strings.IndexByte(value, '.'); dot > 0 {
		value = value[:dot]
	}
	return "TO_DATE('" + value + "', 'YYYY-MM-DD HH24:MI:SS')"
}

func procParamDisplayName(param *execProcParam) string {
	if param == nil {
		return "参数"
	}
	if name := strings.TrimSpace(param.Name); name != "" {
		return name
	}
	return "未命名参数"
}

// validateExecProcParams 返回第一条会让执行失败的提示；空串表示可以执行。
func validateExecProcParams(profileType config.ProfileType, params []*execProcParam) string {
	for _, param := range params {
		if param == nil {
			continue
		}
		name := strings.TrimSpace(param.Name)
		if name == "" {
			return "存在未命名的参数，请先补齐参数名"
		}
		if !procParamNamePattern.MatchString(strings.TrimPrefix(name, "@")) {
			return fmt.Sprintf("参数名 %s 只能使用字母、数字、下划线、$ 与 #", name)
		}
		typeText := strings.TrimSpace(param.Type)
		if typeText != "" && !procTypePattern.MatchString(typeText) {
			return fmt.Sprintf("参数 %s 的类型 %q 无法用于声明变量", name, typeText)
		}
		if param.Direction != procParamIn && typeText == "" {
			return fmt.Sprintf("输出参数 %s 需要填写类型", name)
		}
		if param.CharLen > 0 {
			n := len([]rune(strings.TrimSpace(param.Value)))
			if n > param.CharLen {
				return fmt.Sprintf("参数 %s 最长 %d 个字符，当前 %d 个", name, param.CharLen, n)
			}
		}
		if _, err := execProcLiteral(profileType, param, false); err != nil {
			return err.Error()
		}
	}
	return ""
}

// execProcedureCall 是一次弹窗调用的全部输入。
type execProcedureCall struct {
	Profile *config.ConnectionProfile
	Object  string // 已按方言加好引号的限定名
	Params  []*execProcParam
	// hideValues 只由 masked() 打开：**只给历史库看**的那一份脚本，把实参值换成 ?。
	// 它是这份结构体里唯一一个"改文案不改形状"的开关——脚本的骨架（DECLARE／EXEC／CALL／
	// 回读那几句、形参名与顺序、类型 cast）一字不动，值一律不出现。参数值按 §6.20.19
	// 口径 1 一次都不落盘，而 history.db 是明文 SQLite，不是加密的。
	hideValues bool
}

// procedureHistoryMask 是历史脚本里替掉实参值的那一枚占位符。
//
// 刻意选一个**四家库里都跑不通**的记号：这一行是账本，不是一份能直接重跑的脚本。
// 用 NULL 或空串当占位会把"忘了填值"变成"带着错值执行"——而对有写操作的过程，
// 那是一次改了数据的误执行。`?` 让盲目点执行的人立刻收到一句语法错误。
const procedureHistoryMask = "?"

// masked 交回一份「只写进历史」的调用副本（值接收者 ⇒ 原对象一字不改）。
//
// **必须在 UI 线程上调**：它读的是 param.Value 这些界面上的活对象，协程里读既可能读到
// 用户已经改过的值，也与「把输入拍成快照再带进协程」那条纪律冲突（同 startQueryRun）。
func (call execProcedureCall) masked() execProcedureCall {
	call.hideValues = true
	return call
}

// procedureLiteral 是脚本生成那四条路径上唯一的取字面量入口：hideValues 打开就交回 ?，
// 否则交回与「复制脚本／在查询页签中打开」完全相同的那一份字面量。
//
// 走同一个入口而不是另写一个"抹值函数"，为的是让"历史里的那句"和"当时跑出去的那句"
// 只剩"值"这一处差别；执行那几条路径（runProcedureCall / runProcedureMySQL /
// oracleBlock）不经过这里，永远拿到真值。
func (call execProcedureCall) procedureLiteral(param *execProcParam) (string, error) {
	if call.hideValues {
		return procedureHistoryMask, nil
	}
	// 预览／复制／送进页签／历史那四份按默认档，与切分器共用同一套字符串边界的假设
	// （§6.20.13 口径 2）；真执行那一条才按会话自己的 @@sql_mode 分档。
	return execProcLiteral(call.profileType(), param, false)
}

func (call execProcedureCall) profileType() config.ProfileType {
	if call.Profile == nil {
		return ""
	}
	return call.Profile.Type
}

func (call execProcedureCall) outs() []*execProcParam {
	var out []*execProcParam
	for _, param := range call.Params {
		if param != nil && param.Direction != procParamIn {
			out = append(out, param)
		}
	}
	return out
}

// execProcedureScript 生成可以脱离弹窗跑的脚本——「复制脚本」和「在查询页签中打开」
// 用的就是它，所以剪贴板里的文本和真正执行出去的东西不会说两套话。
//
// 输出参数怎么回读是这里最要紧的决定：
//   - MSSQL 没有会话级变量，DECLARE 的变量只活到本批次结束，所以声明、EXEC、回读
//     三句必须写在同一个批次里；回读 SELECT 是批次末尾最后一条语句，读取端据此把
//     它和过程自己 SELECT 出来的行集分开。
//   - MySQL 的 go-sql-driver 根本不支持 OUT 绑定，但服务端允许把 OUT 实参写成会话
//     变量 @v，CALL 完在同一连接上 SELECT @v 即可取回。
//   - Oracle 两条路都没有，只能靠绑定变量。因此这里给出的是「可跑但不回读出参」的
//     纯文本形态，弹窗自己执行时走绑定，见 execProcedureBlock。
func (call execProcedureCall) script() (string, error) {
	switch call.profileType() {
	case config.ProfileMSSQL:
		return call.mssqlScript()
	case config.ProfileOracle:
		return call.oracleScript()
	case config.ProfileMySQL:
		return call.mysqlScript()
	case config.ProfilePostgres:
		return call.pgScript()
	default:
		return "", fmt.Errorf("不支持的数据库类型 %q", call.profileType())
	}
}

// execProcedureSupportedDialect 就是上面那个 switch 的定义域，右键菜单据此决定
// 要不要给「执行存储过程」。留着入口却让弹窗报「不支持的数据库类型」，等于把
// 判断闸门的责任推给用户；接入了新方言的 script() 时记得同时在这里加一档。
func execProcedureSupportedDialect(typ config.ProfileType) bool {
	switch typ {
	case config.ProfileMSSQL, config.ProfileOracle, config.ProfileMySQL, config.ProfilePostgres:
		return true
	}
	return false
}

// mssqlArgName 把参数名变成 T-SQL 变量名（带且只带一个 @）。
func mssqlArgName(name string) string {
	return "@" + strings.TrimPrefix(strings.TrimSpace(name), "@")
}

func (call execProcedureCall) mssqlScript() (string, error) {
	var declares []string
	var arguments []string
	for _, param := range call.Params {
		literal, err := call.procedureLiteral(param)
		if err != nil {
			return "", err
		}
		name := mssqlArgName(param.Name)
		if param.Direction == procParamIn {
			arguments = append(arguments, name+" = "+literal)
			continue
		}
		declares = append(declares, "DECLARE "+name+" "+strings.TrimSpace(param.Type))
		// T-SQL 的 OUTPUT 是双向的：变量里的初值会进过程。目录只能告诉我们「是 OUT」，
		// 用户在 OUT 行填了值就必须带进去，否则界面看到的和执行出去的不是一份数据。
		// 没填值时保持裸 DECLARE，别把留空变成一次显式 NULL 赋值。
		if param.Direction == procParamInOut || strings.TrimSpace(param.Value) != "" {
			declares[len(declares)-1] += " = " + literal
		}
		arguments = append(arguments, name+" = "+name+" OUTPUT")
	}
	var builder strings.Builder
	for _, decl := range declares {
		builder.WriteString(decl)
		builder.WriteString(";\n")
	}
	builder.WriteString("EXEC " + call.Object)
	if len(arguments) > 0 {
		builder.WriteString(" " + strings.Join(arguments, ", "))
	}
	builder.WriteString(";")
	if outs := call.outs(); len(outs) > 0 {
		builder.WriteString("\n")
		selects := make([]string, 0, len(outs))
		for _, param := range outs {
			name := mssqlArgName(param.Name)
			selects = append(selects, "SELECT N'"+escapeSQLString(strings.TrimPrefix(name, "@"))+
				"' AS "+quoteMSSQLIdentifier("参数")+", CONVERT(nvarchar(max), "+name+") AS "+quoteMSSQLIdentifier("值"))
		}
		builder.WriteString(strings.Join(selects, "\nUNION ALL\n"))
		builder.WriteString(";")
	}
	return builder.String(), nil
}

// oracleBind 记录一个绑定占位符对应的参数，执行时按出现顺序生成实参。
type oracleBind struct {
	param *execProcParam
	slot  int
}

// oracleBody 生成调用语句。useBind 决定输出参数写成绑定占位符（弹窗执行）
// 还是局部变量（复制/送进页签的脚本）。
func (call execProcedureCall) oracleBody(useBind bool) (decls []string, statement string, binds []oracleBind, err error) {
	var arguments []string
	slot := 0
	for _, param := range call.Params {
		literal, valueErr := call.procedureLiteral(param)
		if valueErr != nil {
			return nil, "", nil, valueErr
		}
		name := strings.TrimSpace(param.Name)
		associate := func(value string) string {
			if name == "" {
				return value
			}
			return quoteOracleIdentifier(name) + " => " + value
		}
		if param.Direction == procParamIn {
			arguments = append(arguments, associate(literal))
			continue
		}
		if useBind {
			slot++
			binds = append(binds, oracleBind{param: param, slot: slot})
			arguments = append(arguments, associate(fmt.Sprintf(":%d", slot)))
			continue
		}
		variable := fmt.Sprintf("V_OUT_%d", len(decls)+1)
		decl := "  " + variable + " " + strings.TrimSpace(param.Type)
		if param.Direction == procParamInOut {
			// IN OUT 形参要的是能带回值的实参，光声明不给初值就是把 NULL 送进去。
			decl += " := " + literal
		}
		decls = append(decls, decl+";")
		arguments = append(arguments, associate(variable))
	}
	return decls, call.Object + "(" + strings.Join(arguments, ", ") + ")", binds, nil
}

func (call execProcedureCall) oracleScript() (string, error) {
	decls, statement, _, err := call.oracleBody(false)
	if err != nil {
		return "", err
	}
	var builder strings.Builder
	if len(decls) > 0 {
		builder.WriteString("DECLARE\n")
		for _, decl := range decls {
			builder.WriteString(decl)
			builder.WriteString("\n")
		}
	}
	builder.WriteString("BEGIN\n  " + statement + ";\nEND;")
	return builder.String(), nil
}

// oracleBlock 是弹窗实际执行的那段 PL/SQL，输出参数走绑定变量。
func (call execProcedureCall) oracleBlock() (string, []oracleBind, error) {
	decls, statement, binds, err := call.oracleBody(true)
	if err != nil {
		return "", nil, err
	}
	var builder strings.Builder
	if len(decls) > 0 {
		builder.WriteString("DECLARE\n")
		for _, decl := range decls {
			builder.WriteString(decl)
			builder.WriteString("\n")
		}
	}
	builder.WriteString("BEGIN\n  " + statement + ";\nEND;")
	return builder.String(), binds, nil
}

func mysqlOutVar(index int) string {
	return fmt.Sprintf("@P_SP_OUT_%d", index+1)
}

// mysqlOutAliases 是回读子句的列别名，与 CALL 里的会话变量一一对应。
func (call execProcedureCall) mysqlOutAliases() []string {
	var aliases []string
	for index, param := range call.Params {
		if param == nil || param.Direction == procParamIn {
			continue
		}
		alias := strings.TrimSpace(param.Name)
		if alias == "" || !procParamNamePattern.MatchString(alias) {
			alias = fmt.Sprintf("参数%d", index+1)
		}
		aliases = append(aliases, alias)
	}
	return aliases
}

func (call execProcedureCall) mysqlScript() (string, error) {
	var lines []string
	var arguments []string
	for index, param := range call.Params {
		literal, err := call.procedureLiteral(param)
		if err != nil {
			return "", err
		}
		if param.Direction == procParamIn {
			arguments = append(arguments, literal)
			continue
		}
		if param.Direction == procParamInOut {
			lines = append(lines, "SET "+mysqlOutVar(index)+" = "+literal+";")
		}
		arguments = append(arguments, mysqlOutVar(index))
	}
	lines = append(lines, "CALL "+call.Object+"("+strings.Join(arguments, ", ")+");")
	if aliases := call.mysqlOutAliases(); len(aliases) > 0 {
		clauses := make([]string, 0, len(aliases))
		for index, alias := range aliases {
			clauses = append(clauses, mysqlOutVar(call.paramIndexOfOut(index))+" AS "+quoteMySQLIdentifier(alias))
		}
		lines = append(lines, "SELECT "+strings.Join(clauses, ", ")+";")
	}
	return strings.Join(lines, "\n"), nil
}

// paramIndexOfOut 把 outs()/mysqlOutAliases() 里的第 n 个输出参数换算回 Params 下标，
// 会话变量名要按下标生成才对得上。
func (call execProcedureCall) paramIndexOfOut(n int) int {
	index := -1
	for i, param := range call.Params {
		if param == nil || param.Direction == procParamIn {
			continue
		}
		index++
		if index == n {
			return i
		}
	}
	return -1
}

// readProcedureParameters 从数据库目录读取形参定义。
//
// 读不到时返回错误而不是空列表：调用方要能分清「这个过程确实没有参数」和
// 「目录视图没权限」，前者不该在表格里留一行空位，后者要提示可以手工补参。
func readProcedureParameters(ctx context.Context, conn *sql.Conn, profileType config.ProfileType, node *SchemaNode, databaseName string) ([]procParamMeta, error) {
	switch profileType {
	case config.ProfileMSSQL:
		return readMSSQLProcedureParameters(ctx, conn, node)
	case config.ProfileOracle:
		return readOracleProcedureParameters(ctx, conn, node)
	case config.ProfileMySQL:
		return readMySQLProcedureParameters(ctx, conn, node, databaseName)
	case config.ProfilePostgres:
		return readPostgresProcedureParameters(ctx, conn, node)
	default:
		return nil, fmt.Errorf("不支持的数据库类型 %q", profileType)
	}
}

func readMSSQLProcedureParameters(ctx context.Context, conn *sql.Conn, node *SchemaNode) ([]procParamMeta, error) {
	schema, object := schemaObjectParts(node)
	qualified := object
	if schema != "" {
		qualified = schema + "." + object
	}
	// is_output 是 bit 列，驱动交回来的是 Go bool；扫进 int64 会让整个目录读取报
	// "converting driver.Value type bool" 而失败，界面只能退化成手工填参数。
	rows, err := conn.QueryContext(ctx, `SELECT p.name, t.name, p.max_length, p.precision, p.scale, p.is_output
FROM sys.parameters p JOIN sys.types t ON t.user_type_id = p.user_type_id
WHERE p.object_id = OBJECT_ID(@p1) ORDER BY p.parameter_id`, qualified)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var params []procParamMeta
	for rows.Next() {
		var (
			name      string
			typeName  string
			maxLength int64
			precision int64
			scale     int64
			isOutput  bool
		)
		if err := rows.Scan(&name, &typeName, &maxLength, &precision, &scale, &isOutput); err != nil {
			return nil, err
		}
		baseType := strings.ToLower(strings.TrimSpace(typeName))
		charLen := 0
		switch baseType {
		case "nvarchar", "nchar":
			if maxLength > 0 {
				charLen = int(maxLength / 2)
			}
		case "varchar", "char":
			if maxLength > 0 {
				charLen = int(maxLength)
			}
		}
		direction := procParamIn
		if isOutput {
			// T-SQL 的目录里没有 IN OUT 标记：OUTPUT 形参既能回读也带着调用方的初值，
			// 按 OUT 处理最保守——它至少不会把用户填的值丢掉。
			direction = procParamOut
		}
		params = append(params, procParamMeta{
			Name:      strings.TrimPrefix(name, "@"),
			Type:      mssqlColumnType(typeName, maxLength, precision, scale),
			BaseType:  baseType,
			CharLen:   charLen,
			Direction: direction,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(params) == 0 {
		return nil, fmt.Errorf("目录中没有 %s 的参数定义（可能无权限或该过程不带参数）", qualified)
	}
	return params, nil
}

func readOracleProcedureParameters(ctx context.Context, conn *sql.Conn, node *SchemaNode) ([]procParamMeta, error) {
	schema, object := schemaObjectParts(node)
	owner := strings.ToUpper(firstNonEmptyString(schema, node.Payload, object))
	// 重载过程在 ALL_ARGUMENTS 里每个重载版本各占一组行，只要参数列表最短的那个
	// （OVERLOAD 序号最小）。这里用窗口函数而不是关联子查询，是因为本仓库的 Oracle
	// 绑定一律一个 :N 用一次，占位符复用会错位到不存在的第三个实参。
	rows, err := conn.QueryContext(ctx, `SELECT ARGUMENT_NAME, DATA_TYPE, CHAR_LENGTH, IN_OUT
FROM (
	SELECT ARGUMENT_NAME, DATA_TYPE, CHAR_LENGTH, IN_OUT, SEQUENCE#, OVERLOAD,
		MIN(NVL(OVERLOAD, '1')) OVER () AS FIRST_OVERLOAD
	FROM ALL_ARGUMENTS
	WHERE OWNER = :1 AND OBJECT_NAME = :2 AND PACKAGE_NAME IS NULL AND POSITION > 0
)
WHERE NVL(OVERLOAD, '1') = FIRST_OVERLOAD
ORDER BY SEQUENCE#`, owner, strings.ToUpper(object))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var params []procParamMeta
	for rows.Next() {
		var (
			name       sql.NullString
			dataType   string
			charLength sql.NullInt64
			inOut      sql.NullString
		)
		if err := rows.Scan(&name, &dataType, &charLength, &inOut); err != nil {
			return nil, err
		}
		baseType := strings.ToLower(strings.TrimSpace(dataType))
		display := strings.TrimSpace(dataType)
		charLen := 0
		switch baseType {
		case "varchar2", "nvarchar2", "char", "nchar":
			if charLength.Valid && charLength.Int64 > 0 {
				display = fmt.Sprintf("%s(%d)", display, charLength.Int64)
				charLen = int(charLength.Int64)
			}
		}
		params = append(params, procParamMeta{
			Name:      name.String,
			Type:      display,
			BaseType:  baseType,
			CharLen:   charLen,
			Direction: procDirectionOfLabel(inOut.String),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(params) == 0 {
		return nil, fmt.Errorf("目录中没有 %s.%s 的参数定义（可能无权限或该过程不带参数）", owner, object)
	}
	return params, nil
}

func readMySQLProcedureParameters(ctx context.Context, conn *sql.Conn, node *SchemaNode, databaseName string) ([]procParamMeta, error) {
	schema, object := schemaObjectParts(node)
	database := firstNonEmptyString(strings.TrimSpace(databaseName), schema, strings.TrimSpace(node.DatabaseOrPayload()))
	if database == "" {
		return nil, fmt.Errorf("MySQL 存储过程缺少数据库名称")
	}
	rows, err := conn.QueryContext(ctx, `SELECT PARAMETER_NAME, DATA_TYPE, CHARACTER_MAXIMUM_LENGTH, PARAMETER_MODE
FROM INFORMATION_SCHEMA.PARAMETERS
WHERE SPECIFIC_SCHEMA = ? AND SPECIFIC_NAME = ? ORDER BY ORDINAL_POSITION`, database, object)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var params []procParamMeta
	for rows.Next() {
		var (
			name       sql.NullString
			dataType   string
			charLength sql.NullInt64
			mode       sql.NullString
		)
		if err := rows.Scan(&name, &dataType, &charLength, &mode); err != nil {
			return nil, err
		}
		baseType := strings.ToLower(strings.TrimSpace(dataType))
		display := baseType
		charLen := 0
		if charLength.Valid && charLength.Int64 > 0 {
			switch baseType {
			case "varchar", "char", "varbinary", "binary":
				display = fmt.Sprintf("%s(%d)", baseType, charLength.Int64)
				if baseType == "varchar" || baseType == "char" {
					charLen = int(charLength.Int64)
				}
			}
		}
		params = append(params, procParamMeta{
			Name:      name.String,
			Type:      display,
			BaseType:  baseType,
			CharLen:   charLen,
			Direction: procDirectionOfLabel(mode.String),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(params) == 0 {
		return nil, fmt.Errorf("目录中没有 %s.%s 的参数定义（可能无权限或该过程不带参数）", database, object)
	}
	return params, nil
}

// execProcedureOutcome 是一次弹窗执行的返回值，只在 UI 线程消费。
type execProcedureOutcome struct {
	Result ResultSet
	Out    ResultSet
}

// runProcedureCall 执行调用并回读输出参数。
func runProcedureCall(ctx context.Context, driver, dsn string, profile *config.ConnectionProfile, databaseName string, call execProcedureCall, limit int) (execProcedureOutcome, error) {
	if profile == nil {
		return execProcedureOutcome{}, fmt.Errorf("数据库连接无效")
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return execProcedureOutcome{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		return execProcedureOutcome{}, err
	}
	defer conn.Close()
	if err := prepareSchemaActionTarget(ctx, conn, profile, databaseName); err != nil {
		return execProcedureOutcome{}, err
	}
	switch profile.Type {
	case config.ProfileMSSQL:
		script, err := call.mssqlScript()
		if err != nil {
			return execProcedureOutcome{}, err
		}
		rows, err := conn.QueryContext(ctx, script)
		if err != nil {
			return execProcedureOutcome{}, err
		}
		defer rows.Close()
		return readProcedureBatch(rows, limit, len(call.outs()))
	case config.ProfileMySQL:
		return runProcedureMySQL(ctx, conn, call, limit)
	case config.ProfileOracle:
		return runProcedureOracle(ctx, conn, call)
	case config.ProfilePostgres:
		return runProcedurePostgres(ctx, conn, call, limit)
	default:
		return execProcedureOutcome{}, fmt.Errorf("不支持的数据库类型 %q", profile.Type)
	}
}

// readProcedureBatch 把批次里的行集分成主结果与输出参数两份。
//
// 「最后一个行集就是我们补的那条 SELECT」只对 MSSQL 成立：它是同一批次末尾最后一条
// 语句，过程自己返回的行集一律排在它前面。中间的行集既不当作主结果也不留住，否则一
// 个过程里几十条 SELECT 就能把内存撑几十倍。
func readProcedureBatch(rows *sql.Rows, limit, outCount int) (execProcedureOutcome, error) {
	var outcome execProcedureOutcome
	var first, last ResultSet
	var firstIndex, setCount int
	accept := func(rs ResultSet) {
		rs = normalizeResultSet(rs)
		setCount++
		if firstIndex == 0 && len(rs.Rows) > 0 {
			first = rs
			firstIndex = setCount
		}
		last = rs
	}
	for {
		names, err := rows.Columns()
		if err != nil {
			return outcome, err
		}
		types, _ := rows.ColumnTypes()
		columnCount := maxInt(len(names), len(types))
		if columnCount == 0 {
			// 元数据可能是懒的：有的驱动要到第一行才给出列信息。
			if !rows.Next() {
				if err := rows.Err(); err != nil {
					return outcome, err
				}
				if !rows.NextResultSet() {
					break
				}
				continue
			}
			names, _ = rows.Columns()
			types, _ = rows.ColumnTypes()
			columnCount = maxInt(len(names), len(types))
			if columnCount == 0 {
				return outcome, fmt.Errorf("数据库驱动返回了行数据，但没有返回查询列信息")
			}
			rs := makeResultSetColumns(names, types, columnCount)
			if err := appendCurrentRow(rows, &rs, columnCount); err != nil {
				return outcome, err
			}
			if err := appendRemainingRows(rows, &rs, columnCount, limit); err != nil {
				return outcome, err
			}
			accept(rs)
			if !rows.NextResultSet() {
				break
			}
			continue
		}
		rs := makeResultSetColumns(names, types, columnCount)
		if err := appendRemainingRows(rows, &rs, columnCount, limit); err != nil {
			return outcome, err
		}
		accept(rs)
		if !rows.NextResultSet() {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return outcome, err
	}
	if setCount == 0 {
		return outcome, nil
	}
	if outCount > 0 {
		outcome.Out = last
		// 只有一个行集时它就是那条回读 SELECT，不能再冒充主结果。
		if firstIndex > 0 && firstIndex != setCount {
			outcome.Result = first
		}
		return outcome, nil
	}
	if firstIndex > 0 {
		outcome.Result = first
	}
	return outcome, nil
}

// mysqlSessionNoBackslash 读一次当前会话的 sql_mode，判它有没有开 NO_BACKSLASH_ESCAPES。
// 按服务端真值分档这件事与驱动同形——go-sql-driver 给绑定参数选转义法时读的也是那一位。
func mysqlSessionNoBackslash(ctx context.Context, conn *sql.Conn) (bool, error) {
	var mode string
	if err := conn.QueryRowContext(ctx, "SELECT @@sql_mode").Scan(&mode); err != nil {
		return false, err
	}
	return mysqlNoBackslashFromMode(mode), nil
}

func runProcedureMySQL(ctx context.Context, conn *sql.Conn, call execProcedureCall, limit int) (execProcedureOutcome, error) {
	var outcome execProcedureOutcome
	// 档位读自**执行它的那条会话**：这里发的三条语句不经切分器，所以分档没有对手，读到什么就按什么转义。
	// 读不到按默认档（MySQL 默认 sql_mode 不含 NO_BACKSLASH_ESCAPES），不把一次能跑的执行拖成错误。
	noBackslash, modeErr := mysqlSessionNoBackslash(ctx, conn)
	if modeErr != nil {
		diagnostics.Schemaf("mysql.sql_mode_unavailable err=%v", modeErr)
	}
	var arguments []string
	for index, param := range call.Params {
		literal, err := execProcLiteral(call.profileType(), param, noBackslash)
		if err != nil {
			return outcome, err
		}
		if param.Direction == procParamIn {
			arguments = append(arguments, literal)
			continue
		}
		if param.Direction == procParamInOut {
			if _, err := conn.ExecContext(ctx, "SET "+mysqlOutVar(index)+" = "+literal); err != nil {
				return outcome, err
			}
		}
		arguments = append(arguments, mysqlOutVar(index))
	}
	rows, err := conn.QueryContext(ctx, "CALL "+call.Object+"("+strings.Join(arguments, ", ")+")")
	if err != nil {
		return outcome, err
	}
	outcome.Result, err = readSQLResult(rows, limit)
	rows.Close()
	if err != nil {
		return outcome, err
	}
	aliases := call.mysqlOutAliases()
	if len(aliases) == 0 {
		return outcome, nil
	}
	clauses := make([]string, 0, len(aliases))
	for index, alias := range aliases {
		clauses = append(clauses, mysqlOutVar(call.paramIndexOfOut(index))+" AS "+quoteMySQLIdentifier(alias))
	}
	outRows, err := conn.QueryContext(ctx, "SELECT "+strings.Join(clauses, ", "))
	if err != nil {
		return outcome, err
	}
	defer outRows.Close()
	wide, err := readSQLResult(outRows, 0)
	if err != nil {
		return outcome, err
	}
	outcome.Out = narrowMySQLOutParams(wide)
	return outcome, nil
}

// narrowMySQLOutParams 把横着一条的会话变量转成「参数 / 值」两列，
// 与 MSSQL、Oracle 的回读形状对齐，界面只需要一套渲染。
func narrowMySQLOutParams(wide ResultSet) ResultSet {
	narrow := ResultSet{Columns: []ResultColumn{{Name: "参数"}, {Name: "值"}}}
	if len(wide.Columns) == 0 {
		return narrow
	}
	for index, column := range wide.Columns {
		value := "NULL"
		if len(wide.Rows) > 0 && index < len(wide.Rows[0]) && wide.Rows[0][index] != "" {
			value = wide.Rows[0][index]
		}
		narrow.Rows = append(narrow.Rows, []string{column.Name, value})
	}
	return narrow
}

func runProcedureOracle(ctx context.Context, conn *sql.Conn, call execProcedureCall) (execProcedureOutcome, error) {
	var outcome execProcedureOutcome
	block, binds, err := call.oracleBlock()
	if err != nil {
		return outcome, err
	}
	dests := make([]string, len(binds))
	args := make([]any, len(binds))
	for i, bind := range binds {
		out := sql.Out{Dest: &dests[i]}
		// IN OUT 要先把用户填的值送进去。
		out.In = bind.param.Direction == procParamInOut
		args[i] = sql.Named(strconv.Itoa(bind.slot), out)
	}
	if _, err := conn.ExecContext(ctx, block, args...); err != nil {
		return outcome, err
	}
	if len(binds) > 0 {
		outcome.Out = ResultSet{Columns: []ResultColumn{{Name: "参数"}, {Name: "值"}}}
		for i, bind := range binds {
			value := dests[i]
			if value == "" {
				value = "NULL"
			}
			outcome.Out.Rows = append(outcome.Out.Rows, []string{procParamDisplayName(bind.param), value})
		}
	}
	return outcome, nil
}

// execProcedureTimeout 与对象浏览器其它动作保持一致：目录读取和一次执行都必须在
// 20 秒内给出结果，否则界面上的「执行中」就成了无限期的等待。
const execProcedureTimeout = 20 * time.Second
