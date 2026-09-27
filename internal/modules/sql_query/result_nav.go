package sql_query

import (
	"fmt"
	"strings"
)

// 本文件是 §6.20 第一批②「多结果集直接导航」的纯函数层：候选文本、来源语句摘要、
// 环绕取模、导出文件名后缀、切换后的状态栏文案。
//
// 之所以把这五件都抽出来：它们决定的是**用户在界面上读到什么字**，而这些字一旦写进
// 控件与文件名就没法在离屏夹具里靠肉眼复核。留在调用点就地拼接，闸门就只能断「点了一下
// 之后索引变了」，断不出「下拉里那一行说的是第 2 个结果集、来自语句 1」。

// statementPreviewRunes 是来源语句摘要的 rune 上限。一条语句常常写成七八行，
// 而下拉候选与状态栏都只有一行；上限是为了让「语句 1：<name>」那一截始终读得完。
const statementPreviewRunes = 48

// statementPreview 把一条语句压成一行短摘要：折叠所有空白、去掉切分残留的尾分号，
// 超长则截断加省略号。
//
// 空白折叠不是美化：过程体里的换行与缩进会原样进字符串，而 material 的标签是
// MaxLines=1，嵌进去的换行会让整行读起来像被截断，省略号也不出现在真正超长的那一头。
func statementPreview(text string) string {
	joined := strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(text), ";")), " ")
	if joined == "" {
		return ""
	}
	runes := []rune(joined)
	if len(runes) <= statementPreviewRunes {
		return joined
	}
	return string(runes[:statementPreviewRunes]) + "…"
}

// attachStatementOrigin 把「这几份结果出自脚本里第几条语句」写进一次执行产出的
// 每一份结果。ordinal 是 1 基的**语句**序号：一条语句可以产出多份结果（一个批次里
// 连写几条 SELECT、存储过程体里的几条 SELECT），所以它们共享同一个序号与同一份摘要，
// 而下拉里它们各占一行——身份是「语句 1 的第 2 份产出」，不是「结果集 2」。
//
// 摘要在这里算一次、逐份复用：语句文本可能写成七八行，每份结果各压一遍就是白工。
func attachStatementOrigin(results []ResultSet, ordinal int, stmt string) {
	preview := statementPreview(stmt)
	for i := range results {
		results[i].Statement = ordinal
		results[i].StatementText = preview
	}
}

// shiftResultSet 是「上一个 / 下一个」唯一的取模口径：环绕，越界的当前下标按 0 起算。
// total<=0 时返回 0，调用方自己保证不会在无结果集时导航。
func shiftResultSet(index, total, delta int) int {
	if total <= 0 {
		return 0
	}
	if index < 0 || index >= total {
		index = 0
	}
	step := delta % total
	if step < 0 {
		step += total
	}
	return (index + step) % total
}

// resultSetOption 是导航下拉里**一行**候选的文本。
//
// 记不住来源语句时（Statement==0）只写「结果集 N（x 行）」——不能凭空造一个「语句 0」，
// 那是把没有来源说成有来源。
func resultSetOption(index int, set queryResultView) string {
	suffix := fmt.Sprintf("（%d 行%s）", set.Rows, truncatedSuffix(set.Result.Truncated))
	if set.Result.Statement <= 0 {
		return fmt.Sprintf("结果集 %d%s", index+1, suffix)
	}
	label := fmt.Sprintf("语句 %d", set.Result.Statement)
	if preview := set.Result.StatementText; preview != "" {
		label += "：" + preview
	}
	return fmt.Sprintf("结果集 %d · %s%s", index+1, label, suffix)
}

// resultSetOptions 按顺序为每个结果集生成候选文本；下拉的行号即结果集号，
// 所以两处编号必须同源，不能一边 0 基一边 1 基。
func resultSetOptions(sets []queryResultView) []string {
	opts := make([]string, 0, len(sets))
	for i, set := range sets {
		opts = append(opts, resultSetOption(i, set))
	}
	return opts
}

// resultSetSwitchText 是用户主动切换结果集后写进状态栏的那句话。
// 只报「切到哪、几行、来自第几条语句」，不报耗时——耗时属于那一次执行，
// 与看了第几个结果集无关，重复刷进状态栏会把上一次执行的文案口径改坏。
func resultSetSwitchText(index int, sets []queryResultView) string {
	if index < 0 || index >= len(sets) {
		return ""
	}
	set := sets[index]
	text := fmt.Sprintf("已显示结果集 %d/%d（%d 行%s）",
		index+1, len(sets), set.Rows, truncatedSuffix(set.Result.Truncated))
	if set.Result.Statement <= 0 {
		return text
	}
	part := fmt.Sprintf("，来自语句 %d", set.Result.Statement)
	if preview := set.Result.StatementText; preview != "" {
		part += "：" + preview
	}
	return text + part
}

// exportSetSuffix 决定导出文件名里带不带 `_setN`：多于一个结果集才带。
//
// 用 `set` 前缀而不是裸数字：exportTargetPath 的防覆盖编号本身就是 `base_1.ext`，
// 裸数字会和它撞成同一个形状，读文件的人分不清「第 2 个结果集」和「第 2 次导出」。
func exportSetSuffix(total, ordinal int) string {
	if total < 2 || ordinal < 1 {
		return ""
	}
	return fmt.Sprintf("_set%d", ordinal)
}

// exportSetLabel 是导出完成后状态栏里补的那句「结果集 N/M」，与文件名后缀同源
// （同一条判据：少于两份就不报，报了一份反而让人以为还有别的）。
// 报这个的意义在于**确认落盘的是屏幕上这一份**：一次执行产出多份结果时，
// 只写路径的话，用户没法从状态栏看出刚导出的到底是第几份。
func exportSetLabel(total, ordinal int) string {
	if total < 2 || ordinal < 1 || ordinal > total {
		return ""
	}
	return fmt.Sprintf("结果集 %d/%d", ordinal, total)
}

// exportDoneText 拼导出成功的状态栏文案。
func exportDoneText(setLabel, path string) string {
	if setLabel == "" {
		return "已导出: " + path
	}
	return "已导出（" + setLabel + "）: " + path
}
