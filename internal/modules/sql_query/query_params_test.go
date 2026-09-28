package sql_query

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// 本文件是 §6.20.14「参数化查询」第一层闸门：占位符识别、值档、以及按下发顺序排好的参数。
//
// 这一族钉的都是**不报错的那类形状**，因为识别表今天唯一的用户就是它自己：
//
//  1. 遮罩漏一格 ⇒ 字符串字面量里的 `?` 长出一行参数，用户删不掉，执行还少绑一格；
//  2. PG 按出现顺序而不是按编号下发 ⇒ `SELECT $2, $1` 把两个值对调，**结果错而不报错**；
//  3. MSSQL 抢了 T-SQL 局部变量 ⇒ 今天跑得通的 `DECLARE @d ...` 变成一次要填值的弹窗；
//  4. 具名档折错大小写 ⇒ Oracle 把 `:MRN`／`:mrn` 当两个变量，只绑一个必报 ORA-01008；
//  5. 参数摊平成一份交给每条语句 ⇒ 只有 MySQL 会拦（另外三家把多余的值一路带到服务器）。
//
// 每条判据的出处都写在 query_params.go 抬头那张表里，版本即 go.mod 钉的那一颗。
// 这一族量的是"我们交给驱动什么"，不是"服务器认不认"——后者一律记在 §10.3 第 ⑰ 组。

// renderParamSlots 把格子摊成一行可比的文本：stmt|key|text|pos|name|@start。
// 逐字段渲染而不比结构体，是为了让红的时候一眼看得出是哪一格、哪个字段翻的——
// 尤其 Start 那一格：PG 的编号升序断言全靠它显示"落点顺序确实和出现顺序不同"。
func renderParamSlots(slots []queryParamSlot) string {
	parts := make([]string, 0, len(slots))
	for _, s := range slots {
		parts = append(parts, fmt.Sprintf("%d|%s|%s|%d|%s|@%d", s.Stmt, s.Key, s.Text, s.Pos, s.Name, s.Start))
	}
	return strings.Join(parts, " ")
}

func detectSlots(text string, typ config.ProfileType) []queryParamSlot {
	return detectQueryParams(sqlScript{Text: text}, typ)
}

// TestDetectQueryParamsPerDialect 是本项的主识别表：四家各认自己那个记号，别家的一律不认。
func TestDetectQueryParamsPerDialect(t *testing.T) {
	cases := []struct {
		name string
		typ  config.ProfileType
		text string
		want string
	}{{
		name: "mysql 两个问号按出现顺序排位置",
		typ:  config.ProfileMySQL,
		text: "SELECT a, b FROM t WHERE x = ? AND y = ?",
		want: "1|p1:1|?|1||@29 1|p1:2|?|2||@39",
	}, {
		name: "mysql 问号按语句分开编号",
		typ:  config.ProfileMySQL,
		text: "SELECT ?; UPDATE t SET c = ? WHERE d = ?",
		want: "1|p1:1|?|1||@7 2|p2:1|?|1||@17 2|p2:2|?|2||@29",
	}, {
		name: "mysql 不认美元编号",
		typ:  config.ProfileMySQL,
		text: "SELECT $1",
		want: "",
	}, {
		name: "pg 按编号升序而不是出现顺序",
		typ:  config.ProfilePostgres,
		text: "SELECT $2, $1",
		want: "1|p1:1|$1|1||@11 1|p1:2|$2|2||@7",
	}, {
		name: "pg 两条语句的 $1 是两格（各一次 prepare）",
		typ:  config.ProfilePostgres,
		text: "SELECT $1; UPDATE t SET c = $1",
		want: "1|p1:1|$1|1||@7 2|p2:1|$1|1||@17",
	}, {
		name: "pg 同一条里重复的 $1 只算一格",
		typ:  config.ProfilePostgres,
		text: "SELECT $1, $1",
		want: "1|p1:1|$1|1||@7",
	}, {
		name: "pg 不认问号（? 在 PG 是 jsonb 运算符）",
		typ:  config.ProfilePostgres,
		text: "SELECT ? FROM t",
		want: "",
	}, {
		name: "oracle 同名绑一次",
		typ:  config.ProfileOracle,
		text: "SELECT * FROM t WHERE mrn = :mrn AND x = :mrn",
		want: "1|n:mrn|:mrn|0|mrn|@28",
	}, {
		name: "oracle 跨语句同名也只填一次",
		typ:  config.ProfileOracle,
		text: "SELECT :mrn FROM dual; UPDATE t SET c = :mrn",
		want: "1|n:mrn|:mrn|0|mrn|@7 2|n:mrn|:mrn|0|mrn|@17",
	}, {
		name: "oracle 大小写是两个变量",
		typ:  config.ProfileOracle,
		text: "SELECT :MRN, :mrn FROM dual",
		want: "1|n:MRN|:MRN|0|MRN|@7 1|n:mrn|:mrn|0|mrn|@13",
	}, {
		name: "oracle 不认问号",
		typ:  config.ProfileOracle,
		text: "SELECT ? FROM dual",
		want: "",
	}, {
		name: "mssql 认 at 名",
		typ:  config.ProfileMSSQL,
		text: "SELECT * FROM t WHERE a = @mrn",
		want: "1|n:mrn|@mrn|0|mrn|@26",
	}, {
		name: "mssql 大小写折成一个变量",
		typ:  config.ProfileMSSQL,
		text: "SELECT @Mrn, @mrn",
		want: "1|n:mrn|@Mrn|0|Mrn|@7",
	}, {
		name: "mssql 临时表名不碍事",
		typ:  config.ProfileMSSQL,
		text: "SELECT * FROM #orders WHERE id = @id",
		want: "1|n:id|@id|0|id|@33",
	}, {
		name: "mssql 不认问号：注册名 sqlserver 那一台不改写它",
		typ:  config.ProfileMSSQL,
		text: "SELECT * FROM t WHERE a = ?",
		want: "",
	}, {
		name: "未知资产一律不认",
		typ:  config.ProfileType("db2"),
		text: "SELECT ?, $1, :a, @b",
		want: "",
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := renderParamSlots(detectSlots(tc.text, tc.typ)); got != tc.want {
				t.Fatalf("格子 =\n  %q\nwant\n  %q", got, tc.want)
			}
		})
	}
}

// TestDetectQueryParamsMasksNonCode 钉遮罩：字面量、quoted 标识符、三种注释、美元引用体里的
// 记号都不许长出格子。每例都同时带一个**格外的真占位符**，这样"只剩一格"就不能靠
// 整条识别器失灵来通过（负对照必须配正对照，同 [[gate-evidence-attribution]]）。
//
// 偏移一律按**字节**写，所以这些用例刻意只用 ASCII。
func TestDetectQueryParamsMasksNonCode(t *testing.T) {
	cases := []struct {
		name string
		typ  config.ProfileType
		text string
		want string
	}{{
		name: "mysql 单引号串",
		typ:  config.ProfileMySQL,
		text: "SELECT '?' , ?",
		want: "1|p1:1|?|1||@13",
	}, {
		name: "mysql 双引号标识符",
		typ:  config.ProfileMySQL,
		text: `SELECT "a?b" , ?`,
		want: "1|p1:1|?|1||@15",
	}, {
		name: "mysql 反引号标识符",
		typ:  config.ProfileMySQL,
		text: "SELECT `a?b` , ?",
		want: "1|p1:1|?|1||@15",
	}, {
		name: "mysql 行注释",
		typ:  config.ProfileMySQL,
		text: "SELECT ? -- x ? y\nFROM t",
		want: "1|p1:1|?|1||@7",
	}, {
		name: "mysql 井号注释",
		typ:  config.ProfileMySQL,
		text: "SELECT ? # ?\nFROM t",
		want: "1|p1:1|?|1||@7",
	}, {
		name: "块注释",
		typ:  config.ProfileMySQL,
		text: "SELECT ? /* ? */ FROM t",
		want: "1|p1:1|?|1||@7",
	}, {
		name: "pg 美元引用体",
		typ:  config.ProfilePostgres,
		text: "SELECT $$ q :x $$ , $1",
		want: "1|p1:1|$1|1||@20",
	}, {
		name: "pg 带 tag 的引用体",
		typ:  config.ProfilePostgres,
		text: "SELECT $body$ $1 $body$ , $1",
		want: "1|p1:1|$1|1||@26",
	}, {
		name: "pg 单引号串里的问号与冒号",
		typ:  config.ProfilePostgres,
		text: "SELECT 'a?b:c' , $1",
		want: "1|p1:1|$1|1||@17",
	}, {
		name: "oracle 单引号串",
		typ:  config.ProfileOracle,
		text: "SELECT ':nope' , :mrn FROM dual",
		want: "1|n:mrn|:mrn|0|mrn|@17",
	}, {
		name: "mssql 方括号标识符",
		typ:  config.ProfileMSSQL,
		text: "SELECT [@nope] , @mrn",
		want: "1|n:mrn|@mrn|0|mrn|@17",
	}, {
		name: "mssql 串里的问号与冒号",
		typ:  config.ProfileMSSQL,
		text: "SELECT 'a?b:c' , @mrn",
		want: "1|n:mrn|@mrn|0|mrn|@17",
	}, {
		name: "mssql 双引号标识符里的 at 名",
		typ:  config.ProfileMSSQL,
		text: `SELECT "@mrn" , @mrn`,
		want: "1|n:mrn|@mrn|0|mrn|@16",
	}, {
		name: "注释吞掉的那一段跨语句时不越界",
		typ:  config.ProfileMySQL,
		text: "SELECT 1 /* ; SELECT ? */;\nSELECT ?",
		want: "2|p2:1|?|1||@7",
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := renderParamSlots(detectSlots(tc.text, tc.typ)); got != tc.want {
				t.Fatalf("格子 =\n  %q\nwant\n  %q", got, tc.want)
			}
		})
	}
}

// TestQueryParamMaskMySQLBackslashEscape 钉 MySQL 那一家的反斜杠：默认模式下 `\` 转义下一字节，
// 所以 `'a\' , ?` 里那个问号**属于字符串**（§6.20.13 刚修过的那颗判据，两处必须同读法）。
// 对照档去掉反斜杠，同一个位置就得长出一格——否则上面那条"0 格"只是识别器失灵。
func TestQueryParamMaskMySQLBackslashEscape(t *testing.T) {
	if got := detectSlots(`SELECT 'a\' , ?`, config.ProfileMySQL); len(got) != 0 {
		t.Fatalf("反斜杠转义没生效，串里的问号认成了参数: %s", renderParamSlots(got))
	}
	got := detectSlots("SELECT 'a' , ?", config.ProfileMySQL)
	if len(got) != 1 || got[0].Start != 13 {
		t.Fatalf("对照（无反斜杠）= %s, want 一格落在 @13", renderParamSlots(got))
	}
}

// TestQueryParamMaskAgreesWithSplitter 是"第三份 skip 规则"那道对齐闸门（见 maskedQueryText
// 抬头）：同一批输入分别问切分器「这里断不断句」和遮罩「这里可不可见」，两边的期望**逐行
// 手写给定**，不是从对方推出来的。两份规则一飘，红的是这一条而不是用户的查询。
//
// 例外只有一处、且有名字：Oracle 的 PL/SQL 块（`BEGIN … END;`）里那个分号既是代码又不该断句。
// 所以断言分两个方向——「被遮掉 ⇒ 不许断句」四家都成立，「没遮 ⇒ 必须断句」只问那三家。
func TestQueryParamMaskAgreesWithSplitter(t *testing.T) {
	cases := []struct {
		name    string
		dialect sqlDialect
		text    string
		// wantSpans/wantBlanked 是两行独立的手写期望：前者只问切分器，后者只问遮罩。
		wantSpans   int
		wantBlanked bool
	}{{
		name: "裸分号：断句、且可见", dialect: sqlDialectMySQL, text: "SELECT 1; SELECT 2", wantSpans: 2, wantBlanked: false,
	}, {
		name: "裸分号", dialect: sqlDialectPostgres, text: "SELECT 1; SELECT 2", wantSpans: 2, wantBlanked: false,
	}, {
		name: "裸分号", dialect: sqlDialectMSSQL, text: "SELECT 1; SELECT 2", wantSpans: 2, wantBlanked: false,
	}, {
		name: "裸分号", dialect: sqlDialectOracle, text: "SELECT 1; SELECT 2", wantSpans: 2, wantBlanked: false,
	}, {
		name: "单引号串", dialect: sqlDialectMySQL, text: "SELECT 'a;b'", wantSpans: 1, wantBlanked: true,
	}, {
		name: "单引号串", dialect: sqlDialectPostgres, text: "SELECT 'a;b'", wantSpans: 1, wantBlanked: true,
	}, {
		name: "单引号串", dialect: sqlDialectMSSQL, text: "SELECT N'a;b'", wantSpans: 1, wantBlanked: true,
	}, {
		name: "单引号串", dialect: sqlDialectOracle, text: "SELECT 'a;b' FROM dual", wantSpans: 1, wantBlanked: true,
	}, {
		name: "单引号串里的反斜杠转义", dialect: sqlDialectMySQL, text: `SELECT 'a\;b'`, wantSpans: 1, wantBlanked: true,
	}, {
		name: "反斜杠在别家不是转义", dialect: sqlDialectOracle, text: `SELECT 'a\;b' FROM dual`, wantSpans: 1, wantBlanked: true,
	}, {
		name: "双引号标识符", dialect: sqlDialectPostgres, text: `SELECT "a;b"`, wantSpans: 1, wantBlanked: true,
	}, {
		name: "反引号标识符", dialect: sqlDialectMySQL, text: "SELECT `a;b`", wantSpans: 1, wantBlanked: true,
	}, {
		name: "方括号标识符", dialect: sqlDialectMSSQL, text: "SELECT [a;b]", wantSpans: 1, wantBlanked: true,
	}, {
		name: "行注释", dialect: sqlDialectMySQL, text: "SELECT 1 -- a;b", wantSpans: 1, wantBlanked: true,
	}, {
		name: "井号注释", dialect: sqlDialectMySQL, text: "SELECT 1 # a;b", wantSpans: 1, wantBlanked: true,
	}, {
		name: "行注释", dialect: sqlDialectPostgres, text: "SELECT 1 -- a;b", wantSpans: 1, wantBlanked: true,
	}, {
		name: "行注释", dialect: sqlDialectMSSQL, text: "SELECT 1 -- a;b", wantSpans: 1, wantBlanked: true,
	}, {
		name: "行注释", dialect: sqlDialectOracle, text: "SELECT 1 -- a;b", wantSpans: 1, wantBlanked: true,
	}, {
		name: "块注释", dialect: sqlDialectMySQL, text: "SELECT 1 /* a;b */", wantSpans: 1, wantBlanked: true,
	}, {
		name: "块注释", dialect: sqlDialectMSSQL, text: "SELECT 1 /* a;b */", wantSpans: 1, wantBlanked: true,
	}, {
		name: "美元引用体", dialect: sqlDialectPostgres, text: "SELECT $$a;b$$", wantSpans: 1, wantBlanked: true,
	}, {
		name: "带 tag 的引用体", dialect: sqlDialectPostgres, text: "SELECT $body$a;b$body$", wantSpans: 1, wantBlanked: true,
	}, {
		// 这一行是那个**有名字的例外**：遮罩说"可见"，切分器说"不断句"，两边都对。
		name: "PL/SQL 块里的分号属于代码但不该断句", dialect: sqlDialectOracle,
		text: "BEGIN x := 1; END;", wantSpans: 1, wantBlanked: false,
	}}

	boundary, blanked := 0, 0
	for _, tc := range cases {
		t.Run(tc.name+" / "+string(tc.dialect), func(t *testing.T) {
			at := strings.IndexByte(tc.text, ';')
			if at < 0 {
				t.Fatalf("用例里没有分号: %q", tc.text)
			}
			spans := splitSQLStatementSpansDialect(tc.text, tc.dialect)
			if got := len(spans); got != tc.wantSpans {
				t.Fatalf("切分器交出 %d 条, want %d（序列 %q）", got, tc.wantSpans, spanTexts(spans))
			}
			isBlank := maskedQueryText(tc.text, tc.dialect)[at] == sqlSpace
			if isBlank != tc.wantBlanked {
				t.Fatalf("遮罩在分号那一位 = %v, want %v（遮罩结果 %q）", isBlank, tc.wantBlanked, maskedQueryText(tc.text, tc.dialect))
			}
			// 「被遮掉却在那里断了句」是四家都不许发生的方向。
			if isBlank && got_split(spans, at) {
				t.Fatalf("遮罩认为这一位不属于代码，切分器却在那里断了句: %q", tc.text)
			}
			if tc.wantSpans == 2 {
				boundary++
			}
			if tc.wantBlanked {
				blanked++
			}
			// 反向（没遮 ⇒ 必须断句）只问那三家：Oracle 的 PL/SQL 块是已记录的例外。
			if !tc.wantBlanked && tc.dialect != sqlDialectOracle && tc.wantSpans != 2 {
				t.Fatalf("分号既没被遮掉、切分器又没断句: %q", tc.text)
			}
		})
	}
	// 两个臂都得真的跑到：只有一臂的表格会让上面全部断言变成空转。
	if boundary < 4 || blanked < 15 {
		t.Fatalf("用例分布失衡：断句臂 %d 行、遮蔽臂 %d 行, want 至少 4/15", boundary, blanked)
	}
}

// got_split 回答"切分器有没有恰好在 at 那一位断句"：把每个 span 的区间还原回原文偏移，
// 落在两条语句之间的那个断点才是答案。
func got_split(spans []statementSpan, at int) bool {
	for i := 1; i < len(spans); i++ {
		// 上一条的末尾（Start+len(Text)）与这一条的开头之间就是断点所在。
		prevEnd := spans[i-1].Start + len(spans[i-1].Text)
		if at >= prevEnd && at < spans[i].Start {
			return true
		}
	}
	return false
}

func spanTexts(spans []statementSpan) []string {
	out := make([]string, 0, len(spans))
	for _, s := range spans {
		out = append(out, s.Text)
	}
	return out
}

// TestDetectQueryParamsSkipsAttachedNames 钉「打头字符前面不许是标识符的一部分」：
// `a$1` 在 PG 里是一个合法列名，把它当参数会发出去一条服务器读不懂的语句。
func TestDetectQueryParamsSkipsAttachedNames(t *testing.T) {
	cases := []struct {
		name string
		typ  config.ProfileType
		text string
	}{{
		name: "pg 列名尾巴带数字",
		typ:  config.ProfilePostgres,
		text: "SELECT a$1",
	}, {
		name: "pg 编号为零",
		typ:  config.ProfilePostgres,
		text: "SELECT $0",
	}, {
		name: "mysql 标识符贴问号",
		typ:  config.ProfileMySQL,
		text: "SELECT a?",
	}, {
		name: "oracle 冒号前是标识符、后面那格在注释里",
		typ:  config.ProfileOracle,
		text: "SELECT x:1 FROM dual WHERE 1=0 /* :x */",
	}, {
		name: "mssql 全局函数",
		typ:  config.ProfileMSSQL,
		text: "SELECT @@VERSION",
	}, {
		name: "mssql 两个全局函数",
		typ:  config.ProfileMSSQL,
		text: "SELECT @@SPID, @@VERSION",
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := detectSlots(tc.text, tc.typ); len(got) != 0 {
				t.Fatalf("%q 认出了 %d 格: %s", tc.text, len(got), renderParamSlots(got))
			}
		})
	}
	// 正对照：@@ 整对跳过之后，同一句里后面的真参数仍要认出来。把 @@ 那一对写成
	// "整条语句放弃"的话，这一条当场红。
	got := detectSlots("SELECT @@VERSION, @mrn", config.ProfileMSSQL)
	if render := renderParamSlots(got); render != "1|n:mrn|@mrn|0|mrn|@18" {
		t.Fatalf("@@ 后面的参数没认出来: %q", render)
	}
}

// TestDetectQueryParamsIgnoresDeclareStatements 钉 MSSQL 那颗唯一的反向判据：
// T-SQL 的 `@x` 首先是局部变量，抢过来当参数就是替用户改了脚本的语义。
//
// 判据的落点比"哪一条里有 DECLARE"更宽：**整段脚本里出现过就不认**（见 declaresTSQLVars）。
// 逼出这条口径的是 `DECLARE @d int; SELECT @d` 这种写法——本工具的切分器已经把它切成两条，
// 所以今天第 2 条就报 Must declare the scalar variable；如果按逐条判据，第 2 条会在这里
// 长出一格 `@d` 的参数弹窗，填了值之后那一条**成功**了、打印的却是填进去的值。
// 从"报错"变成"看着对其实错"，这是本项最不该犯的那类翻转。
func TestDetectQueryParamsIgnoresDeclareStatements(t *testing.T) {
	filled := detectSlots("SELECT @mrn", config.ProfileMSSQL)
	if len(filled) != 1 {
		t.Fatalf("前置：单独一句 SELECT @mrn 应认出一格，实得 %s", renderParamSlots(filled))
	}
	cases := []struct{ name, text string }{
		{"先声明再用", "DECLARE @d date = '2026-01-01' SELECT @d"},
		{"逗号续列也算声明", "DECLARE @a int, @b varchar(10) SELECT @b"},
		{"大小写与换行", "declare\t@d\ndate = '2026-01-01'\nSELECT @d"},
		{"声明与使用分在两条语句", "DECLARE @d int;\nSELECT @d"},
		// 这一行是上面那条口径**明知的代价**：同一份脚本里真正的参数也一起不绑。
		// 它与今天一样红（服务器报 Must declare），而漏绑与误绑两种错不等价。
		{"声明占了一条，真参数在另一条", "DECLARE @d int;\nSELECT * FROM t WHERE mrn = @mrn"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := detectSlots(tc.text, config.ProfileMSSQL); len(got) != 0 {
				t.Fatalf("带 DECLARE 的脚本被抢去当参数: %s", renderParamSlots(got))
			}
		})
	}
	// 代价的那一半要能被绕过：把那一句单独选出来执行（Text 只有选区），弹窗照出。
	// 这一条同时挡掉"判据写成了按资产/按页签缓存"这类走偏——放弃的范围只到这次传入的脚本。
	if got := detectSlots("SELECT * FROM t WHERE mrn = @mrn", config.ProfileMSSQL); len(got) != 1 {
		t.Fatalf("单独执行那一句时没认出参数: %s", renderParamSlots(got))
	}
	// 关键字必须是**顶层的那个词**，不是文本里出现这七个字母：列名、字符串、方括号标识符
	// 里都算误伤，而误伤的形状是"参数弹窗忽然不出现了"这种查不出的失效。
	for _, text := range []string{
		"SELECT * FROM declarations WHERE id = @id",
		"SELECT 'DECLARE @d' , @mrn",
		"SELECT [DECLARE] , @mrn",
	} {
		if got := detectSlots(text, config.ProfileMSSQL); len(got) == 0 {
			t.Fatalf("文本里只是出现 DECLARE 那串字母，却放弃了整条语句: %q", text)
		}
	}
}

// TestQueryParamLineNumbers 钉行号那一格用的是**编辑器那一栏**的尺（§6.20.11 同一把）：
// 只选一句来执行时，报的行要指回全文的位置，而不是在选区里从 1 数。
func TestQueryParamLineNumbers(t *testing.T) {
	source := "-- header\nSELECT a, ?\nFROM t WHERE b = ?"
	full := detectQueryParams(sqlScript{Text: source, Base: 0, Source: source}, config.ProfileMySQL)
	if len(full) != 2 {
		t.Fatalf("前置：全文执行认出 %d 格, want 2", len(full))
	}
	if full[0].Line != 2 || full[1].Line != 3 {
		t.Errorf("全文执行的行号 = [%d %d], want [2 3]", full[0].Line, full[1].Line)
	}

	// 只选中间那一行：Text 是选区，Base 是它在全文里的偏移（"-- header\n" 共 10 字节）。
	// 偏移一错就整表偏一格，所以断的是具体行号而不是"非零"。
	selected := detectQueryParams(sqlScript{Text: "SELECT a, ?", Base: 10, Source: source}, config.ProfileMySQL)
	if len(selected) != 1 {
		t.Fatalf("选区执行认出 %d 格, want 1", len(selected))
	}
	if selected[0].Line != 2 {
		t.Errorf("选区里那一格的行号 = %d, want 2（它在全文的第 2 行）", selected[0].Line)
	}

	// 没有页签来源时按 Text 自己数，行号仍是 1 基而不是 0。
	noSource := detectQueryParams(sqlScript{Text: "SELECT 1;\nSELECT ?"}, config.ProfileMySQL)
	if len(noSource) != 1 || noSource[0].Line != 2 {
		t.Fatalf("无来源的脚本 = %s, want 第 2 行一格", renderParamSlots(noSource))
	}
}

// TestQueryParamDialogLabel 钉弹窗左列与报错文案各写什么。位置档的标签必须带「条·格」
// 这一对坐标：这是 Key 的构成，也是唯一由构造保证不重复的定位。
//
// 两条 `?` 写成一行（`SELECT ?; SELECT ?`）是这一格最容易撞车的写法，也是行号挡不住的那一种：
// 两条语句同一个行号、格序号也都是 1，只按行号画就会得到两行一模一样的标签。
func TestQueryParamDialogLabel(t *testing.T) {
	positional := queryParamSlot{Stmt: 2, Key: "p2:1", Text: "?", Pos: 1}
	if got := positional.dialogLabel(); got != "?（第 2 条第 1 格）" {
		t.Errorf("位置档标签 = %q", got)
	}
	named := queryParamSlot{Stmt: 1, Key: "n:mrn", Text: ":mrn", Name: "mrn", Line: 4}
	if got := named.dialogLabel(); got != ":mrn" {
		t.Errorf("具名档 = %q, want 只写原文", got)
	}

	// 一行两句、每句一个 `?`：弹窗只画 dialogLabel，所以这两行必须长得不一样。
	collide := detectSlots("SELECT ?; SELECT ?", config.ProfileMySQL)
	if len(collide) != 2 {
		t.Fatalf("前置：认出 %d 格, want 2: %s", len(collide), renderParamSlots(collide))
	}
	if collide[0].Line != collide[1].Line {
		t.Fatalf("前置：这两格本该撞在同一个行号上（%d vs %d），用例失效", collide[0].Line, collide[1].Line)
	}
	if collide[0].dialogLabel() == collide[1].dialogLabel() {
		t.Errorf("同句同行两格标签相同，弹窗分不出哪一格填哪个值: %q", collide[0].dialogLabel())
	}

	// 报错文案在标签之外再补行号：那是用户接下来要回去看的那一栏。
	collide[0].Line = 0
	if got := collide[0].errorLabel(); got != "?（第 1 条第 1 格）" {
		t.Errorf("没有行号时报错 = %q, want 与标签同形", got)
	}
	collide[0].Line = 3
	if got := collide[0].errorLabel(); got != "?（第 1 条第 1 格，第 3 行）" {
		t.Errorf("有行号时报错 = %q", got)
	}
}

// TestQueryParamRowsCollapseSharedNames 钉弹窗行数的两条相反口径，它们是同一个决定的两面：
// 具名档跨语句共用一格（填一次），位置档每条语句各占一格（那是两次独立 prepare）。
func TestQueryParamRowsCollapseSharedNames(t *testing.T) {
	named := queryParamRows(detectSlots("SELECT :mrn FROM dual; UPDATE t SET c = :mrn WHERE d = :dept", config.ProfileOracle))
	if got := len(named); got != 2 {
		t.Fatalf("具名档行数 = %d, want 2（mrn 跨语句合成一行、dept 另一行）: %s", got, renderParamSlots(named))
	}
	if named[0].Key != "n:mrn" || named[1].Key != "n:dept" {
		t.Errorf("行顺序 = %s, want 首次出现顺序", renderParamSlots(named))
	}

	positional := queryParamRows(detectSlots("SELECT ?; UPDATE t SET c = ?", config.ProfileMySQL))
	if got := renderParamSlots(positional); got != "1|p1:1|?|1||@7 2|p2:1|?|1||@17" {
		t.Fatalf("位置档没按语句分开: %q", got)
	}
}

// TestBuildQueryArgsAlignsPerStatement 是"参数按语句对齐"那一格的主闸门：三份值喂三条语句，
// 交出去的 queryArgs 必须逐条对上，且具名档用 sql.NamedArg、位置档用裸值。
//
// 摊平成一份（把两个值一起交给第一条语句）在这里红：MySQL 会当场报个数不符，另外三家
// 会把多余的值一路带到服务器（见 executeQuery 抬头那段），界面上只是"少了一行结果"。
func TestBuildQueryArgsAlignsPerStatement(t *testing.T) {
	slots := detectSlots("SELECT ?, ?; UPDATE t SET c = ?; SELECT 1", config.ProfileMySQL)
	if len(slots) != 3 {
		t.Fatalf("前置：认出 %d 格, want 3: %s", len(slots), renderParamSlots(slots))
	}
	values := map[string]queryParamValue{
		"p1:1": {Kind: queryParamKindText, Text: "a"},
		"p1:2": {Kind: queryParamKindNumber, Text: "7"},
		"p2:1": {Kind: queryParamKindNull},
	}
	args, err := buildQueryArgs(slots, 3, values)
	if err != nil {
		t.Fatalf("备参数失败: %v", err)
	}
	if got := renderArgs(args.forStmt(1)); got != `#1 "" "a" #2 "" 7` {
		t.Errorf("第 1 条的参数 = %q, want 两个裸值", got)
	}
	// NULL 档那一条要"恰好一个裸 nil"：渲染成字符串看不出 nil 与空串的区别，所以直接取值。
	if got := args.forStmt(2); len(got) != 1 || got[0] != nil {
		t.Errorf("第 2 条的参数 = %s, want 恰好一个裸 NULL", renderArgs(got))
	}
	if got := args.forStmt(3); len(got) != 0 {
		t.Errorf("第 3 条没被引用，却带了 %d 个参数", len(got))
	}
	if got := args.forStmt(0); got != nil {
		t.Errorf("下标 0 应回 nil, got %v", got)
	}
	if got := args.forStmt(9); got != nil {
		t.Errorf("越界应回 nil 而不是 panic, got %v", got)
	}
	if len(args) != 3 {
		t.Errorf("queryArgs 长度 = %d, want 与切分条数一致", len(args))
	}
}

// TestBuildQueryArgsNamesOnlyWhereTheDriverWantsNames 钉具名／位置那一档的分叉：
// Oracle 与 MSSQL 交 sql.NamedArg，PG 交裸值——**PG 那一格连 Name 都必须是空的**。
//
// 为什么单断 PG：lib/pq 的 QueryContext 逐下标抄值、从不看名字（conn_go18.go:18-22），
// 所以这里如果哪天被改成"也带上名字"，驱动不会报错，只会把名字丢掉、按位置绑——
// 于是"名字填错"这类缺陷在下面四家里 PG 唯一测不出来。断在结构上而不是行为上。
func TestBuildQueryArgsNamesOnlyWhereTheDriverWantsNames(t *testing.T) {
	values := func(keys ...string) map[string]queryParamValue {
		out := make(map[string]queryParamValue, len(keys))
		for i, key := range keys {
			out[key] = queryParamValue{Kind: queryParamKindText, Text: fmt.Sprintf("v%d", i+1)}
		}
		return out
	}

	oracleSlots := detectSlots("SELECT :mrn, :dept FROM dual", config.ProfileOracle)
	oracleArgs, err := buildQueryArgs(oracleSlots, 1, values("n:mrn", "n:dept"))
	if err != nil {
		t.Fatal(err)
	}
	if got := renderArgs(oracleArgs.forStmt(1)); got != `#1 "mrn" "v1" #2 "dept" "v2"` {
		t.Fatalf("Oracle 交出去的 = %q", got)
	}

	pgSlots := detectSlots("SELECT $2, $1", config.ProfilePostgres)
	pgArgs, err := buildQueryArgs(pgSlots, 1, values("p1:2", "p1:1"))
	if err != nil {
		t.Fatal(err)
	}
	// 键被打乱着喂进来：p1:2（也就是 `$2`）拿到 v1、p1:1（`$1`）拿到 v2。
	// 下发顺序按**编号**升序 ⇒ 第一个交出去的是 $1 的值 v2。
	// 若哪天改成按文本里出现的先后排（`SELECT $2, $1` 先撞见 $2），这里就会翻成
	// `#1 "" "v1" #2 "" "v2"`——两个值对调，而服务器不会报错。
	if got := renderArgs(pgArgs.forStmt(1)); got != `#1 "" "v2" #2 "" "v1"` {
		t.Fatalf("PG 交出去的 = %q, want 按编号升序（$1 的值在前）", got)
	}
	for _, slot := range pgSlots {
		if slot.Name != "" {
			t.Errorf("PG 的格子带了名字 %q：lib/pq 会把名字丢掉，这一格结构上就该是裸值", slot.Name)
		}
	}

	// 具名档跨语句共用一格 ⇒ 一份值喂两条语句，两处都要绑上。
	shared := detectSlots("SELECT :mrn FROM dual; UPDATE t SET c = :mrn", config.ProfileOracle)
	sharedArgs, err := buildQueryArgs(shared, 2, values("n:mrn"))
	if err != nil {
		t.Fatal(err)
	}
	if got := renderArgs(sharedArgs.forStmt(1)); got != `#1 "mrn" "v1"` {
		t.Errorf("第 1 条 = %q", got)
	}
	if got := renderArgs(sharedArgs.forStmt(2)); got != `#1 "mrn" "v1"` {
		t.Errorf("第 2 条 = %q, want 同一个值再绑一次", got)
	}
}

// TestBuildQueryArgsRefusesToGuess 钉"缺值就停在这一次执行之前"：少填一格、格子落在
// 切分结果之外，都必须报错，而不是交出一份少一位的参数让服务器猜。
func TestBuildQueryArgsRefusesToGuess(t *testing.T) {
	slots := detectSlots("SELECT ?, ?", config.ProfileMySQL)
	if _, err := buildQueryArgs(slots, 1, map[string]queryParamValue{
		"p1:1": {Kind: queryParamKindText, Text: "a"},
	}); err == nil || !strings.Contains(err.Error(), "第 1 条") {
		t.Fatalf("少一格却没报错或报错读不出位置: %v", err)
	}
	if _, err := buildQueryArgs(slots, 0, map[string]queryParamValue{
		"p1:1": {Kind: queryParamKindText}, "p1:2": {Kind: queryParamKindText},
	}); err == nil || !strings.Contains(err.Error(), "之外") {
		t.Fatalf("格子落在切分结果之外却没报错: %v", err)
	}
	// 没有格子就是没有参数：nil 而不是长度 0 的一份，调用方据此走老路。
	args, err := buildQueryArgs(nil, 3, nil)
	if err != nil || args != nil {
		t.Fatalf("无格子时 = (%s, %v), want (nil, nil)", renderArgsAll(args), err)
	}
}

// TestQueryDriverValueKinds 钉四档各变成什么。文本档**不裁空白、不转义**：
// 尾随空格与 `%`／`_`／反斜杠都是值的一部分，把它们"顺手处理掉"就是替用户做了决定，
// 也正是 §6.20.13 那一族洞的源头。
func TestQueryDriverValueKinds(t *testing.T) {
	slot := queryParamSlot{Stmt: 1, Key: "p1:1", Text: "?", Pos: 1}
	cases := []struct {
		name  string
		value queryParamValue
		want  interface{}
	}{
		{"文本原样", queryParamValue{Kind: queryParamKindText, Text: "  A1  "}, "  A1  "},
		{"空文本是空串不是 NULL", queryParamValue{Kind: queryParamKindText}, ""},
		{"文本里的 LIKE 通配符", queryParamValue{Kind: queryParamKindText, Text: "100%"}, "100%"},
		{"文本里的下划线", queryParamValue{Kind: queryParamKindText, Text: "a_b"}, "a_b"},
		{"文本里的反斜杠", queryParamValue{Kind: queryParamKindText, Text: `C:\tmp`}, `C:\tmp`},
		{"整数", queryParamValue{Kind: queryParamKindNumber, Text: " 42 "}, int64(42)},
		{"小数", queryParamValue{Kind: queryParamKindNumber, Text: "1.5"}, 1.5},
		{"负数", queryParamValue{Kind: queryParamKindNumber, Text: "-3"}, int64(-3)},
		// 科学计数走 ParseFloat 那一支，交出浮点而不是被"顺手取整"。
		{"科学计数", queryParamValue{Kind: queryParamKindNumber, Text: "1e5"}, float64(100000)},
		{"NULL 档交回 nil", queryParamValue{Kind: queryParamKindNull}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := queryDriverValue(slot, tc.value)
			if err != nil {
				t.Fatalf("报错: %v", err)
			}
			if got != tc.want {
				t.Fatalf("= %#v, want %#v", got, tc.want)
			}
		})
	}

	// 日期时间档：判据与过程弹窗同源（procDateOnly／procTimeStamp），这里只断"过桥之后
	// 交出的是 time.Time 而不是字符串"——绑成字符串就是让服务器按会话时区再猜一次。
	for _, text := range []string{"2024-01-31", "2024-01-31 13:45:00", "2024-01-31 13:45", "2024-01-31T13:45:00"} {
		got, err := queryDriverValue(slot, queryParamValue{Kind: queryParamKindTime, Text: text})
		if err != nil {
			t.Fatalf("%q 报错: %v", text, err)
		}
		stamp, ok := got.(time.Time)
		if !ok {
			t.Fatalf("%q 交出 %T, want time.Time", text, got)
		}
		if stamp.Year() != 2024 || stamp.Month() != time.January || stamp.Day() != 31 {
			t.Errorf("%q 解析成 %v，日期部分不对", text, stamp)
		}
	}
	for _, text := range []string{"31-01-2024", "2024-1-31", "2024-01-31 13", "昨天"} {
		if _, err := queryDriverValue(slot, queryParamValue{Kind: queryParamKindTime, Text: text}); err == nil {
			t.Errorf("%q 被收下了，而它既不符合 procDateOnly 也不符合 procTimeStamp", text)
		}
	}
	for _, text := range []string{"", "abc", "1,5", "12 34"} {
		if _, err := queryDriverValue(slot, queryParamValue{Kind: queryParamKindNumber, Text: text}); err == nil {
			t.Errorf("数值档收下了 %q", text)
		}
	}
	// ParseFloat 认这三个字面量，四家的数值列都不认。放行出去的形状是服务器回一句
	// "Incorrect value 'NaN'"，那句话里没有格子名字、也没有行号。
	for _, text := range []string{"NaN", "nan", "Inf", "-Inf", "+Inf", "Infinity"} {
		if _, err := queryDriverValue(slot, queryParamValue{Kind: queryParamKindNumber, Text: text}); err == nil {
			t.Errorf("数值档收下了 %q：NaN/Inf 不是任何一家能绑的数值", text)
		}
	}
	// 三档的标签与下拉一一对上，且未知标签退回文本档而不是 NULL：
	// 退回 NULL 会静默地把病人标识绑成空值。
	if len(queryParamKindLabels) != 4 {
		t.Fatalf("值档标签数 = %d", len(queryParamKindLabels))
	}
	for i, label := range queryParamKindLabels {
		if got := queryParamKindOfLabel(label); got != i {
			t.Errorf("%q → %d, want %d", label, got, i)
		}
	}
	if got := queryParamKindOfLabel("没这一档"); got != queryParamKindText {
		t.Errorf("未知标签 → %d, want 退回文本档", got)
	}
}

// renderArgs 把一条语句的参数摊成「#序号 "名字" 值」的一行文本。名字必须显示出来：
// 具名／位置两档的差别就在这一格，藏起来的话两份实现互为替身。
func renderArgs(args []interface{}) string {
	parts := make([]string, 0, len(args))
	for i, arg := range args {
		name := ""
		value := arg
		if named, ok := arg.(sql.NamedArg); ok {
			name, value = named.Name, named.Value
		}
		parts = append(parts, fmt.Sprintf("#%d %q %#v", i+1, name, value))
	}
	return strings.Join(parts, " ")
}

func renderArgsAll(args queryArgs) string {
	parts := make([]string, 0, len(args))
	for i, per := range args {
		parts = append(parts, fmt.Sprintf("[%d] %s", i+1, renderArgs(per)))
	}
	return strings.Join(parts, " | ")
}
