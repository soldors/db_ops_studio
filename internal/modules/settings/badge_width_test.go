package settings

import (
	"image"
	"strings"
	"testing"

	"gioui.org/app"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/theme"
)

// 资产表「类型」列的实测闸门（§6.12.3 第 10 条要求的那次「不许拍脑袋」）。
//
// 为什么是布局层量宽度、而不是往 cmd/themecheck 里加像素断言：那一列的徽章写死
// `MaxLines=1`（`components/badge.go:39`），宽度不够时它**截断成 POSTGRE…**而不是折行，
// 于是「列宽够不够」在截图里没有第二行可看，只有量出来的自然宽度能判。
// 而 themecheck 今天也不渲染带 PG 资产的设置表，为这一条去扩它的夹具不划算。
//
// 1px==1dp 与 themecheck 同度量；比较用 dp，缩放换了两边同步，结论不随 Windows
// 显示比例改变。
func TestTypeColumnFitsEveryEngineBadge(t *testing.T) {
	var ops op.Ops
	gtx := app.NewContext(&ops, app.FrameEvent{
		Size:   image.Pt(400, 200),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	})
	th := theme.New()
	// 单元格左右各一个 Pad8 内衬；徽章自己那 6dp 内边距在量出来的宽度里。
	available := typeColWidth - 2*theme.Pad8
	// 四种徽章档的内边距完全一样（只有配色不同），所以统一按设置表默认那档量。
	for _, typ := range config.AllProfileTypes {
		label := strings.ToUpper(string(typ))
		cell := gtx
		cell.Constraints = gio.Constraints{Max: image.Pt(1<<20, gtx.Dp(theme.RowHeight))}
		width := components.Badge{Text: label, Kind: components.BadgeInfo}.Layout(cell, th).Size.X
		if unit.Dp(width) > available {
			t.Fatalf("%s 徽章自然宽 %dpx > 可用 %v（列宽 %v 扣掉两侧 Pad8）：那一列会把它截成省略号",
				label, width, available, typeColWidth)
		}
		t.Logf("%s = %dpx / 可用 %v", label, width, available)
	}
}
