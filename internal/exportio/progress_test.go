package exportio

import "testing"

// TestProgressText 是「导出进行中状态栏那一行」的三档口径（§6.27 口径 ④ 把它搬进本包，
// 让 SQL 结果导出与两个跟踪页同调一颗；闸门跟着被测对象搬家，不留在调用方自己家里）。
func TestProgressText(t *testing.T) {
	cases := []struct {
		done, total int
		want        string
	}{
		{0, 0, "正在导出…"},
		{0, 3, "正在导出… 0%（0/3 行）"},
		{1, 3, "正在导出… 33%（1/3 行）"},
		// §6.20.16 口径 ④：行写完之后不再挂 100%——落盘那一段停不下来，挂着百分比看着像卡死。
		{3, 3, "正在写入磁盘…"},
		{9, 3, "正在写入磁盘…"}, // 越界的读数按写完算，不画 300%
		{-1, 3, "正在导出… 0%（0/3 行）"},
	}
	for _, tc := range cases {
		if got := ProgressText(tc.done, tc.total); got != tc.want {
			t.Fatalf("ProgressText(%d,%d) = %q，期望 %q", tc.done, tc.total, got, tc.want)
		}
	}
}
