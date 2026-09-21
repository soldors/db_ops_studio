package components

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// manyOptions 造一份足够长的库名列表：几十项时弹层必须收口，而不是铺满整列。
func manyOptions(n int) []string {
	opts := make([]string, n)
	for i := range opts {
		opts[i] = string(rune('a'+i%26)) + string(rune('0'+i/26))
	}
	return opts
}

// popupRows 返回本帧弹层真正铺出的行数（layout.List 的可视计数）。
func popupRows(sb *SelectBox) int { return sb.optionList.Position.Count }

// TestSelectBoxPopupStaysInsideWindow 锁住弹层的两重收口。
//
// 组件拿不到自己的窗口坐标，只能按「窗高 − 状态栏 − 上方那几行界面」估算可用高度。
// 只减状态栏时会估算出 376px 的弹层，而它的顶部本来就在窗口往下 110dp 处，于是底部
// 垂出窗口 86px——垂出去那几行无论怎么滚都进不来，表现为「库多了显示不全、也滚不到底」。
// 行数上限是另一半：窗口再高也不该把 40 个库名铺成一整屏。
func TestSelectBoxPopupStaysInsideWindow(t *testing.T) {
	const rows = 40
	rowH := int(theme.DropdownRowHeight)
	pad := int(theme.Pad4)
	chrome := int(theme.StatusBarHeight) + int(theme.DropdownAnchorReserve)

	cases := []struct {
		name string
		// viewport 是窗口内容区像素尺寸；Y 是本轮要收口的可用高度来源。
		viewport image.Point
		// wantCount 是期望铺出的行数（layout.List 的可视计数，最后一行常是半行）。
		wantCount int
		// fits 表示本轮还要断言「弹层底部不垂出窗口」。窗口比预留还矮时做不到
		// （至少要露出当前行），那一轮只断言没有退回「不限」。
		fits bool
	}{
		// 可用高度 400-24-132=244px，列表视口 236px → 7 行满 + 1 行半。
		{"short window caps by remaining space", image.Pt(600, 400), 8, true},
		// 可用高度 1200-24-132=1044px，但 12 行上限先到：392px。
		{"tall window caps by row limit", image.Pt(600, 1200), int(theme.DropdownMaxRows), true},
		// 窗口比预留还矮：不能退回「不限」把整列铺出去，收成尽量小的一档。
		{"window shorter than the reserve", image.Pt(600, 160), 1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newRouterHarness(t)
			h.size = tc.viewport
			sb := NewSelectBox(manyOptions(rows), "")
			sb.Width = unit.Dp(200)
			layout := func(gtx gio.Context) { sb.Layout(gtx, h.th) }
			h.th.Viewport = tc.viewport

			h.click(f32.Pt(100, 14), layout)
			if !sb.Open() {
				t.Fatal("点击主区域未展开下拉")
			}
			got := popupRows(sb)
			if got >= rows {
				t.Fatalf("%d 行选项一屏铺完了，收口没生效", got)
			}
			if max := int(theme.DropdownMaxRows); got > max {
				t.Fatalf("铺出 %d 行，超过行数上限 %d", got, max)
			}
			if got != tc.wantCount {
				t.Fatalf("铺出 %d 行，期望 %d 行", got, tc.wantCount)
			}
			if !tc.fits {
				return
			}
			// 可视计数允许最后一行只铺出一半，所以按「整行铺出的部分」判定。
			// 修复前这一档量的是 12 行（限高只减了状态栏），232px 的窗口位被
			// 占掉 360px，多出来的那几行永远垂在窗口外。
			if used := (got-1)*rowH + 2*pad; used > tc.viewport.Y-chrome {
				t.Fatalf("弹层垂出窗口：铺了 %d 行（整行部分 %dpx），窗口 %dpx 减去 %dpx 上方界面后只够 %dpx",
					got, used, tc.viewport.Y, chrome, tc.viewport.Y-chrome)
			}
		})
	}

	// 视口未知（离屏夹具）时只受行数上限约束，凭空捏造的窗口收口不参与：
	// 这类夹具里方向键的边界定位必须照旧走得通。
	h := newRouterHarness(t)
	sb := NewSelectBox(manyOptions(rows), "")
	sb.Width = unit.Dp(200)
	layout := func(gtx gio.Context) { sb.Layout(gtx, h.th) }
	h.click(f32.Pt(100, 14), layout)
	if got := popupRows(sb); got != int(theme.DropdownMaxRows) {
		t.Fatalf("视口未知时铺出 %d 行，应只受行数上限 %d 约束", got, int(theme.DropdownMaxRows))
	}
}

// TestSelectBoxWheelOverRowScrollsPopup 滚轮落在选项行上必须能滚列表。
//
// 行的命中区由各行自己的 Clickable 登记（在录制宏内），列表的滚动条登记在宏外，
// 这条链路一断，弹层里就只剩键盘能滚——而用户只会去滚筒。滚到底时末行必须真的
// 被铺出来，否则「滚不动」和「垂出窗口」是同一个症状的两种说法。
func TestSelectBoxWheelOverRowScrollsPopup(t *testing.T) {
	const rows = 40
	h := newRouterHarness(t)
	h.size = image.Pt(600, 400)
	sb := NewSelectBox(manyOptions(rows), "")
	sb.Width = unit.Dp(200)
	layout := func(gtx gio.Context) { sb.Layout(gtx, h.th) }
	h.th.Viewport = h.size

	h.click(f32.Pt(100, 14), layout)
	first := sb.optionList.Position.First
	if first != 0 {
		t.Fatalf("展开时列表不在顶部: first=%d", first)
	}

	wheel := func(dy float32, at f32.Point) {
		h.router.Queue(pointer.Event{
			Kind:      pointer.Scroll,
			Source:    pointer.Mouse,
			Position:  at,
			Scroll:    f32.Pt(0, dy),
			Time:      h.step,
			PointerID: 1,
		})
		h.frame(layout)
	}

	onRow := f32.Pt(100, optionMidY(2))
	wheel(120, onRow)
	if sb.optionList.Position.First == 0 {
		t.Fatal("滚轮落在选项行上没滚动列表：命中链在宏边界断了")
	}
	for i := 0; i < rows; i++ {
		wheel(120, onRow)
	}
	pos := sb.optionList.Position
	if pos.First+pos.Count < rows {
		t.Fatalf("滚到底仍铺不出末行: first=%d count=%d rows=%d", pos.First, pos.Count, rows)
	}
	if !sb.Open() {
		t.Fatal("滚动把下拉收起了")
	}

	// 反向滚回顶部。
	for i := 0; i < rows; i++ {
		wheel(-120, onRow)
	}
	if pos := sb.optionList.Position; pos.First != 0 || pos.Offset != 0 {
		t.Fatalf("反向滚轮没回到顶部: first=%d offset=%d", pos.First, pos.Offset)
	}
}

// channelDelta 取两色之间最大的单通道差：底色是否「看得出来换了」用这个判据。
func channelDelta(a, b color.NRGBA) int {
	max := 0
	for i, p := range [4]uint8{a.R, a.G, a.B, a.A} {
		q := [4]uint8{b.R, b.G, b.B, b.A}[i]
		d := int(p) - int(q)
		if d < 0 {
			d = -d
		}
		if d > max {
			max = d
		}
	}
	return max
}

// TestOptionVisualRowsDistinguishable 三档底色必须两两拉开，两套色板各测一次。
// 行铺满整宽，眼睛比对的是「这一行 vs 上下两行」，所以静止/悬停/选中三档都要有
// 至少一个可辨的通道差；与墨色一起构成「指针在动 / 当前值在哪」的两个独立信号。
func TestOptionVisualRowsDistinguishable(t *testing.T) {
	defer theme.SetMode(theme.CurrentMode())
	for _, tc := range []struct {
		name string
		mode theme.Mode
	}{{"dark", theme.ModeDark}, {"light", theme.ModeLight}} {
		t.Run(tc.name, func(t *testing.T) {
			theme.SetMode(tc.mode)
			base, baseInk := OptionVisual(false, false)
			hover, hoverInk := OptionVisual(false, true)
			sel, selInk := OptionVisual(true, false)
			for _, pair := range []struct {
				name     string
				a, b     color.NRGBA
				minDelta int
			}{
				{"悬停 vs 静止", hover, base, 16},
				{"选中 vs 静止", sel, base, 16},
				{"选中 vs 悬停", sel, hover, 16},
			} {
				if d := channelDelta(pair.a, pair.b); d < pair.minDelta {
					t.Fatalf("%s 只差 %d 个色阶单位（要 ≥%d）：%v vs %v，看不出这一行是什么状态",
						pair.name, d, pair.minDelta, pair.a, pair.b)
				}
			}
			if baseInk == hoverInk || selInk == hoverInk || selInk == baseInk {
				t.Fatal("三档文字色有两档相同，只看文字分不出当前值/悬停/普通行")
			}
		})
	}
}

// TestOptionVisualSelectedIsThemePrimary 选中档必须是主题色系容器，不得退回中性色。
// 浅色板里 SecondaryContainer 与 HoverControl 同为 #E2E8F0：拿中性色当选中底时，
// 「鼠标划过的那一项」和「当前值」在界面上长成同一块灰蓝，用户分不清自己选到了哪。
func TestOptionVisualSelectedIsThemePrimary(t *testing.T) {
	defer theme.SetMode(theme.CurrentMode())
	for _, tc := range []struct {
		name string
		mode theme.Mode
	}{{"dark", theme.ModeDark}, {"light", theme.ModeLight}} {
		t.Run(tc.name, func(t *testing.T) {
			theme.SetMode(tc.mode)
			sel, selInk := OptionVisual(true, false)
			if sel != theme.ColorPrimaryContainer || selInk != theme.ColorOnPrimaryContainer {
				t.Fatalf("选中档 = %v/%v, want %v/%v（选中必须走主题色容器）",
					sel, selInk, theme.ColorPrimaryContainer, theme.ColorOnPrimaryContainer)
			}
			if sel == theme.ColorSecondaryContainer {
				t.Fatal("选中档与中性 SecondaryContainer 同色，浅色板下它正是悬停档的颜色")
			}
			hover, _ := OptionVisual(false, true)
			if hover != theme.ColorHoverControl {
				t.Fatalf("悬停档 = %v, want HoverControl %v", hover, theme.ColorHoverControl)
			}
		})
	}
}
