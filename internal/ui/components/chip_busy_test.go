package components

import (
	"image"
	"testing"

	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// measureChip 离线量一颗胶囊的自然尺寸。Metric 取 1:1，所以回报的数字就是 dp。
// 约束必须是 Max 不是 Exact：Exact 会把回报宽度钉成父给的宽度，
// 那样任何增量都读成 0，这条闸门就成了恒绿。
func measureChip(t *testing.T, chip *Chip, th *theme.Theme) image.Point {
	t.Helper()
	var ops op.Ops
	gtx := gio.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	gtx.Constraints = gio.Constraints{Max: image.Pt(2000, 200)}
	return chip.Layout(gtx, th).Size
}

// TestBusyDotReportsItsOwnWidth 钉住 BusyDot 的回报尺寸：6dp 圆点 + 6dp 左间隔。
// 必须自己回报——外层都是 gio.Flex，它按子项回报的尺寸累加摆放，
// 零回报的圆点会画在「×」上面而不是把它推开。
func TestBusyDotReportsItsOwnWidth(t *testing.T) {
	var ops op.Ops
	gtx := gio.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	d := BusyDot(gtx, theme.ColorPrimary)
	if d.Size.X != 12 {
		t.Fatalf("BusyDot 回报宽度 = %d, want 12（6dp 圆点 + 6dp 间隔）", d.Size.X)
	}
	if d.Size.Y != 6 {
		t.Fatalf("BusyDot 回报高度 = %d, want 6（只回报圆点本身，垂直居中交给外层 Middle 对齐）", d.Size.Y)
	}
}

// TestBusyIndicatorWidensChipWithoutChangingHeight 是页签「谁在跑」这一档的布局闸门：
// 亮圆点把胶囊加宽 12dp，页签条的高度一格都不许动。
// 高度若跟着变，同一条页签栏里在跑与不在跑的胶囊就会一高一矮，
// 而页签条是横向 Flex——下沿错开会一路歪到「+」按钮。
func TestBusyIndicatorWidensChipWithoutChangingHeight(t *testing.T) {
	th := theme.New()

	plain := measureChip(t, NewChip("web-01", ""), th)
	idle := NewChip("web-01", "")
	busy := NewChip("web-01", "")
	busy.Busy = true
	got := measureChip(t, busy, th)

	if delta := got.X - plain.X; delta != 12 {
		t.Fatalf("亮圆点把胶囊加宽了 %d, want 12（底态 %d -> 执行中 %d）", delta, plain.X, got.X)
	}
	if got.Y != plain.Y {
		t.Fatalf("执行中胶囊的高度变了: %d -> %d，页签条会一高一矮", plain.Y, got.Y)
	}
	if idle.Busy {
		t.Fatal("NewChip 默认就是执行中，页签刚建出来就带着圆点")
	}
}

// TestBusyLabelOnlyDoesNotPushCloseButton 钉住另一侧：可关闭的胶囊加了圆点之后，
// 「×」仍然排在最右。圆点插在标签与关闭按钮之间，靠的就是它自己回报的那 12dp。
func TestBusyLabelOnlyDoesNotPushCloseButton(t *testing.T) {
	th := theme.New()
	noClose := NewChip("web-01", "")
	noClose.Busy = true
	withClose := NewChip("web-01", "")
	withClose.Closeable = true
	withClose.Busy = true

	n := measureChip(t, noClose, th)
	c := measureChip(t, withClose, th)
	if c.X <= n.X {
		t.Fatalf("关闭按钮没占宽度: 无关闭 %d 有关闭 %d", n.X, c.X)
	}
	if c.Y != n.Y {
		t.Fatalf("关闭按钮改了胶囊高度: %d -> %d", n.Y, c.Y)
	}
}
