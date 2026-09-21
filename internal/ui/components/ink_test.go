package components

import "testing"

// TestInkCenterShift 守住「墨迹居中」的符号约定与退化分支：正值表示内容整体下移，
// 这正是候选词偏上时需要的方向；量不到 capHeight 时必须原样返回 0（不做修正），
// 否则一次 shaping 失败就会把整屏文字推离基线。
func TestInkCenterShift(t *testing.T) {
	cases := []struct {
		name                 string
		boxH, baseline, capH int
		want                 int
	}{
		{"候选词偏上，需要下移", 25, 8, 12, 2},
		{"已经居中", 24, 6, 12, 0},
		{"墨迹偏低，需要上移", 24, 2, 12, -4},
		{"量不到 capHeight 时不修正", 25, 8, 0, 0},
		{"盒高无效时不修正", 0, 8, 12, 0},
		{"基线无效时不修正", 25, 0, 12, 0},
	}
	for _, c := range cases {
		if got := InkCenterShift(c.boxH, c.baseline, c.capH); got != c.want {
			t.Errorf("%s: InkCenterShift(%d,%d,%d)=%d want %d", c.name, c.boxH, c.baseline, c.capH, got, c.want)
		}
	}
}
