package exportio

import "fmt"

// ProgressFunc 是逐行进度回调：rowsDone 是**已写出的数据行数**（不含表头）。
// nil 表示不报进度（离线闸门直接调写出函数时就是这样）。
type ProgressFunc func(rowsDone int)

// ProgressText 是导出进行中状态栏那一行。total<=0（行数还没数出来）时只说"正在导出"。
//
// 这一颗从 `sql_query` 搬过来（§6.27 口径 ④）：三档口径——`total<=0` 只说"正在导出"、
// 逐行报百分比、写完改口"正在写入磁盘…"——是 §6.20.15／§6.20.16 拍过的决定而不是文案，
// 而 SQL 结果导出与两个跟踪页现在同调它。搬走之前它住在 `sql_query` 里，两个跟踪页各抄一份
// 就会长成"导出改两次"（同 §6.22.5 ① 对原子落盘那句的理由）。
//
// 行写完（rowsDone>=total）之后改口「正在写入磁盘…」：页脚一直挂着 100% 会让人
// 以为卡死，而那一档真要说的是"还没落盘的那一段在走"，不是"最后一行"。
// 这一段现在掐得住（§6.20.21：落盘那一路的每一笔写都先过 ctx），但**没有逐行刻度**，
// 所以仍然只说这一句而不是编一个百分比。
func ProgressText(rowsDone, total int) string {
	if total <= 0 {
		return "正在导出…"
	}
	if rowsDone < 0 {
		rowsDone = 0
	}
	if rowsDone >= total {
		return "正在写入磁盘…"
	}
	return fmt.Sprintf("正在导出… %d%%（%d/%d 行）", rowsDone*100/total, rowsDone, total)
}
