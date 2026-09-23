package theme

import (
	"fmt"
	"image/color"
	"math"
	"testing"
)

func TestSetModeSwitchesPalette(t *testing.T) {
	orig := CurrentMode()
	defer SetMode(orig)

	UseDark()
	dark := ColorSurface
	if !IsDark() {
		t.Fatalf("UseDark 后 IsDark() = false")
	}

	UseLight()
	if IsDark() {
		t.Fatalf("UseLight 后 IsDark() = true")
	}
	light := ColorSurface

	if dark == light {
		t.Fatalf("浅色 Surface 与深色 Surface 相同: %v", light)
	}
	if light != LightPalette().Surface {
		t.Fatalf("浅色 Surface = %v, 期望 %v", light, LightPalette().Surface)
	}

	// 切回深色后必须完整还原基线色板。
	UseDark()
	if ColorSurface != DarkPalette().Surface {
		t.Fatalf("切回深色后 Surface 未还原")
	}
	if ColorSurfaceContainerHighest != DarkPalette().SurfaceContainerHighest {
		t.Fatalf("切回深色后 SurfaceContainerHighest 未还原")
	}
	if ColorEditorSurface != DarkPalette().EditorSurface {
		t.Fatalf("切回深色后 EditorSurface 未还原")
	}
	if ColorTerminalSurface != DarkPalette().TerminalSurface {
		t.Fatalf("切回深色后 TerminalSurface 未还原")
	}
}

func TestTerminalSurfaceIsIndustrialBlack(t *testing.T) {
	dark := DarkPalette()
	light := LightPalette()

	wantDark := color.NRGBA{R: 0x05, G: 0x06, B: 0x08, A: 0xFF}
	if dark.TerminalSurface != wantDark {
		t.Fatalf("深色 TerminalSurface=%v，期望工业黑 %v", dark.TerminalSurface, wantDark)
	}
	if dark.TerminalSurface.R >= dark.Surface.R {
		t.Fatalf("终端表面应比窗口底色更暗一档，避免与编辑器同色: terminal=%v surface=%v", dark.TerminalSurface, dark.Surface)
	}
	// 浅色模式下的终端使用冷灰表面，不退化为纯白刺眼底。
	if light.TerminalSurface.A != 0xFF || light.TerminalSurface == (color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}) {
		t.Fatalf("浅色模式 TerminalSurface=%v，应为冷灰而非纯白", light.TerminalSurface)
	}
	if r := contrastRatio(light.OnSurface, light.TerminalSurface); r < 7 {
		t.Fatalf("浅色终端正文对比度 %.2f < 7", r)
	}
	if r := contrastRatio(dark.OnSurface, dark.TerminalSurface); r < 7 {
		t.Fatalf("深色终端正文对比度 %.2f < 7", r)
	}
}

// TestDefaultAccentKeepsBasePalette 锁定品牌基线：默认强调色 blue 必须与
// DarkPalette()/LightPalette() 逐字段一致，防止 accent.go 派生逻辑重新引入
// 旧版泛紫或让原型色值漂移。
func TestDefaultAccentKeepsBasePalette(t *testing.T) {
	if got := paletteOf(ModeDark, defaultAccent); got != DarkPalette() {
		t.Fatalf("深色默认色板被强调色派生改写:\ngot  %+v\nwant %+v", got, DarkPalette())
	}
	if got := paletteOf(ModeLight, defaultAccent); got != LightPalette() {
		t.Fatalf("浅色默认色板被强调色派生改写:\ngot  %+v\nwant %+v", got, LightPalette())
	}
}

// TestAccentSolidButtonsKeepReadableText 要求每个强调色的实心按钮底与
// OnPrimary 文字对比度不低于 WCAG AA 4.5:1。
func TestAccentSolidButtonsKeepReadableText(t *testing.T) {
	for name := range accentTones {
		for _, mode := range []Mode{ModeDark, ModeLight} {
			p := paletteOf(mode, name)
			if r := contrastRatio(p.OnPrimary, p.PrimarySolid); r < 4.5 {
				t.Fatalf("强调色 %s/%v 实心按钮对比度 %.2f < 4.5 (bg=%v fg=%v)",
					name, mode, r, p.PrimarySolid, p.OnPrimary)
			}
		}
	}
}

// TestTextTiersMeetContrastFloor 把「三级文字墨色 × 各类承载表面」的 WCAG 对比度
// 锁进闸门。
//
// 起因（2026-09-23，用户报「文字颜色看起来比较淡不够清晰」）：弱化档 ColorOutline
// 当时是深色 #475569 / 浅色 #94A3B8，在卡片底上只有 2.43:1 / 2.34:1——不到 AA 正文
// 要求 4.5:1 的一半，而这一档承载的是资产地址、连接状态、KPI 副行、空态原因、时间戳
// 这类**真话**（不是装饰），全仓 53 处引用。三级阶梯原本是 16.8 : 7.2 : 2.4，第三档
// 掉得太狠，实机读起来就是「看不清」。修法是只抬这一档的色值，不动使用点。
//
// 三条判据：
//  1. 主文字 ≥ 7:1（AAA 正文），次要与弱化档 ≥ 4.5:1（AA 正文）；
//  2. 三级**严格递减**——只断最小值的话，把三档抬成同一个颜色也能过，层次就没了；
//  3. 表面清单必须覆盖文字真正落过的底，含悬停底、编辑器/终端表面与告警卡的红底。
func TestTextTiersMeetContrastFloor(t *testing.T) {
	type tier struct {
		name  string
		floor float64
		pick  func(Palette) color.NRGBA
	}
	tiers := []tier{
		{"OnSurface", 7.0, func(p Palette) color.NRGBA { return p.OnSurface }},
		{"OnSurfaceVariant", 4.5, func(p Palette) color.NRGBA { return p.OnSurfaceVariant }},
		{"Outline", 4.5, func(p Palette) color.NRGBA { return p.Outline }},
	}
	type surface struct {
		name string
		pick func(Palette) color.NRGBA
	}
	surfaces := []surface{
		{"Surface", func(p Palette) color.NRGBA { return p.Surface }},
		{"SurfaceContainerLow", func(p Palette) color.NRGBA { return p.SurfaceContainerLow }},
		{"SurfaceContainer", func(p Palette) color.NRGBA { return p.SurfaceContainer }},
		{"SurfaceContainerHigh", func(p Palette) color.NRGBA { return p.SurfaceContainerHigh }},
		{"SurfaceContainerHighest", func(p Palette) color.NRGBA { return p.SurfaceContainerHighest }},
		// 悬停底是浅色板里最深的一级文字面（#E2E8F0），弱化档差点卡在这里。
		{"HoverControl", func(p Palette) color.NRGBA { return p.HoverControl }},
		{"EditorSurface", func(p Palette) color.NRGBA { return p.EditorSurface }},
		{"TerminalSurface", func(p Palette) color.NRGBA { return p.TerminalSurface }},
		// 告警态 KPI 卡整张换成 errorContainer 铺底，卡上的标签与副行还是弱化档。
		{"ErrorContainer", func(p Palette) color.NRGBA { return p.ErrorContainer }},
	}
	modes := []struct {
		name string
		p    Palette
	}{{"dark", DarkPalette()}, {"light", LightPalette()}}

	for _, m := range modes {
		for _, s := range surfaces {
			bg := s.pick(m.p)
			for _, tr := range tiers {
				fg := tr.pick(m.p)
				if r := contrastRatio(fg, bg); r < tr.floor {
					t.Errorf("%s: %s %s 在 %s 上对比度 %.2f < %.1f", m.name, tr.name, hexNRGBA(fg), s.name, r, tr.floor)
				}
			}
		}
		// 层次按「对卡片底的对比度」比，而不是比亮度：深色板越弱越暗、浅色板越弱越亮，
		// 亮度方向两板相反，只有对比度这一把尺子两板同向。严格递减即能拦下
		// 「把三档抬成同一个颜色」那种把层次做没了的改法。
		onCard := func(fg color.NRGBA) float64 { return contrastRatio(fg, m.p.SurfaceContainer) }
		if !(onCard(m.p.OnSurface) > onCard(m.p.OnSurfaceVariant) && onCard(m.p.OnSurfaceVariant) > onCard(m.p.Outline)) {
			t.Errorf("%s: 文字三级阶梯未严格递减 (OnSurface=%.2f OnSurfaceVariant=%.2f Outline=%.2f)",
				m.name, onCard(m.p.OnSurface), onCard(m.p.OnSurfaceVariant), onCard(m.p.Outline))
		}
	}
	// 防空过：把 tiers/surfaces 削空，上面的循环会一条不报地「全绿通过」，而哑掉的
	// 闸门比没有闸门更糟——同一条教条见 components/dialog_button_gate_test.go:48。
	if len(tiers) != 3 || len(surfaces) < 9 || len(modes) != 2 {
		t.Fatalf("闸门清单被削减：tiers=%d surfaces=%d modes=%d", len(tiers), len(surfaces), len(modes))
	}
}

// TestStateContainerPairsKeepReadableInk 锁住状态容器与各自 On*Container 墨色这一对。
// 它们不走三级文字阶梯（徽章、告警卡的数字用自己那一对），但同样是「读得出来」的下限。
//
// ⚠ 这是全仓最脆的一处断言：深色 blue 的 OnPrimaryContainer 对 PrimaryContainer 只有
// 4.52:1，距 4.5 线仅 0.020——任何对 PrimaryContainer / OnPrimaryContainer 的微调都会
// 翻掉它（改色前请先把这两个值代进 contrastRatio 算一遍，别等闸门报红）。
func TestStateContainerPairsKeepReadableInk(t *testing.T) {
	pairs := []struct {
		name string
		fg   func(Palette) color.NRGBA
		bg   func(Palette) color.NRGBA
	}{
		{"PrimaryContainer", func(p Palette) color.NRGBA { return p.OnPrimaryContainer }, func(p Palette) color.NRGBA { return p.PrimaryContainer }},
		{"SecondaryContainer", func(p Palette) color.NRGBA { return p.OnSecondaryContainer }, func(p Palette) color.NRGBA { return p.SecondaryContainer }},
		{"SuccessContainer", func(p Palette) color.NRGBA { return p.OnSuccessContainer }, func(p Palette) color.NRGBA { return p.SuccessContainer }},
		{"WarningContainer", func(p Palette) color.NRGBA { return p.OnWarningContainer }, func(p Palette) color.NRGBA { return p.WarningContainer }},
		{"ErrorContainer", func(p Palette) color.NRGBA { return p.OnErrorContainer }, func(p Palette) color.NRGBA { return p.ErrorContainer }},
		{"InfoContainer", func(p Palette) color.NRGBA { return p.OnInfoContainer }, func(p Palette) color.NRGBA { return p.InfoContainer }},
	}
	modes := []struct {
		name string
		p    Palette
	}{{"dark", DarkPalette()}, {"light", LightPalette()}}
	for _, m := range modes {
		for _, pr := range pairs {
			fg, bg := pr.fg(m.p), pr.bg(m.p)
			if r := contrastRatio(fg, bg); r < 4.5 {
				t.Errorf("%s: %s 墨色 %s 在 %s 上对比度 %.2f < 4.5", m.name, pr.name, hexNRGBA(fg), hexNRGBA(bg), r)
			}
		}
	}
	if len(pairs) != 6 || len(modes) != 2 {
		t.Fatalf("状态容器对清单被削减：pairs=%d modes=%d", len(pairs), len(modes))
	}
}

// TestTextTiersHoldOnPrimaryTintedSelection 把**半透明**的主色选区底也纳入闸门。
//
// 起因（2026-09-23 独立审查）：OptionsVisual 的选中档是不透明的 PrimaryContainer，
// 但三处选中/激活底走的是半透明的 PrimaryHighlight（主色 16% 蒙色，浅色 12%），
// 蒙在 SurfaceContainer 上 —— 上面那份「9 种不透明表面」的清单覆盖不到它，于是
// ssh_terminal 的 SFTP 修改时间列（弱化档）在 6 个强调色里有 4 个掉到 4.5 以下
// （orange 4.37 最差）。该列已改走次要档，本测试把这条口径固定下来。
//
// 覆盖范围有一条**明确的不对称**：主文字与次要档必须在这种底上达标，弱化档不承诺
// ——因此**弱化档不得落在半透明主色选区上**（改完 ssh_terminal 那处之后全仓已无
// 调用点）。要让它也达标得把 Outline 再抬 ~4%，代价是与次要档的层次进一步收窄，
// 不值得。
//
// 合成按 sRGB 空间做线性插值；Gio 实际在 GPU 上混合，数值会有末位差异，判据留了
// 余量（实测最小 5.45 对 4.5 线）。
func TestTextTiersHoldOnPrimaryTintedSelection(t *testing.T) {
	accentCount := 0
	for name := range accentTones {
		for _, m := range []struct {
			label string
			mode  Mode
		}{{"dark", ModeDark}, {"light", ModeLight}} {
			accentCount++
			p := paletteOf(m.mode, name)
			for _, base := range []struct {
				label string
				col   color.NRGBA
			}{
				{"SurfaceContainer", p.SurfaceContainer},
				{"SurfaceContainerLow", p.SurfaceContainerLow},
			} {
				bg := compositeOver(p.PrimaryHighlight, base.col)
				if r := contrastRatio(p.OnSurface, bg); r < 7 {
					t.Errorf("%s/%s 选中蒙色底(%s=%s): 主文字 %s 对比度 %.2f < 7",
						m.label, name, base.label, hexNRGBA(bg), hexNRGBA(p.OnSurface), r)
				}
				if r := contrastRatio(p.OnSurfaceVariant, bg); r < 4.5 {
					t.Errorf("%s/%s 选中蒙色底(%s=%s): 次要墨 %s 对比度 %.2f < 4.5",
						m.label, name, base.label, hexNRGBA(bg), hexNRGBA(p.OnSurfaceVariant), r)
				}
			}
		}
	}
	if accentCount < len(accentTones)*2 || accentCount < 12 {
		t.Fatalf("强调色集合被削减：只覆盖了 %d 组", accentCount)
	}
}

// TestPrimaryInkOutranksPlainInk 锁住「主色墨一定比灰档更醒目」这条层次不变量。
//
// 这是 2026-09-23 抬弱化档带出来的反转：ColorPrimary 是**填充色**（#3B82F6 设计给实心
// 按钮配白字），拿它当文字在深色底上只有 4.67~5.00，比抬完的弱化灰（5.36~5.74）还淡，
// 于是「排序列名」「设置选中项」「SFTP 目录名」「收藏星」这些**状态标记**在并排比较里
// 读反了。修法统一为：文字墨色走 OnPrimaryContainer，图标/边框/滑块继续用 Primary。
// 这条断言同时守住「OnPrimaryContainer 确实比 Primary 更适合当文字」这个替换理由。
func TestPrimaryInkOutranksPlainInk(t *testing.T) {
	for name := range accentTones {
		for _, m := range []struct {
			label string
			mode  Mode
		}{{"dark", ModeDark}, {"light", ModeLight}} {
			p := paletteOf(m.mode, name)
			bgs := []color.NRGBA{
				p.Surface, p.SurfaceContainerLow, p.SurfaceContainer,
				p.SurfaceContainerHigh, p.SurfaceContainerHighest,
				p.HoverControl, p.EditorSurface,
				compositeOver(p.PrimaryHighlight, p.SurfaceContainer),
			}
			for _, bg := range bgs {
				ink := contrastRatio(p.OnPrimaryContainer, bg)
				if grey := contrastRatio(p.Outline, bg); ink <= grey {
					t.Errorf("%s/%s 底 %s: 主色墨 %s(%.2f) 没有比弱化灰 %s(%.2f) 更醒目",
						m.label, name, hexNRGBA(bg), hexNRGBA(p.OnPrimaryContainer), ink, hexNRGBA(p.Outline), grey)
				}
				if raw := contrastRatio(p.Primary, bg); ink <= raw {
					t.Errorf("%s/%s 底 %s: 主色墨 %s(%.2f) 没有比 ColorPrimary %s(%.2f) 更醒目",
						m.label, name, hexNRGBA(bg), hexNRGBA(p.OnPrimaryContainer), ink, hexNRGBA(p.Primary), raw)
				}
			}
		}
	}
}

// TestDisabledInkStaysVisiblyWeakerThanTertiary 守第四级墨色（禁用态）的方向：
// 它必须明显弱于弱化档，否则禁用控件会被读成可用；同时不能弱到看不见。
// 对比度下限按 WCAG 1.4.3 对禁用控件的豁免不要求 4.5，只要求「有东西且明显更弱」。
func TestDisabledInkStaysVisiblyWeakerThanTertiary(t *testing.T) {
	for _, m := range []struct {
		name string
		p    Palette
	}{{"dark", DarkPalette()}, {"light", LightPalette()}} {
		// 禁用控件的底：Button/IconButton 的禁用档走 SurfaceContainerLow。
		bg := m.p.SurfaceContainerLow
		dis := contrastRatio(m.p.Disabled, bg)
		ter := contrastRatio(m.p.Outline, bg)
		if dis >= ter {
			t.Errorf("%s: 禁用墨 %s(%.2f) 不比弱化档 %s(%.2f) 更弱，禁用态会看起来像可用",
				m.name, hexNRGBA(m.p.Disabled), dis, hexNRGBA(m.p.Outline), ter)
		}
		if dis < 2.0 {
			t.Errorf("%s: 禁用墨 %s 在 %s 上只有 %.2f，太看不见了",
				m.name, hexNRGBA(m.p.Disabled), hexNRGBA(bg), dis)
		}
	}
}

// compositeOver 把带 alpha 的 over 按 sRGB 线性插值合成到不透明 base 上，
// 用来复算 PrimaryHighlight 这类「主色 16% 蒙色」的实际颜色。
func compositeOver(over, base color.NRGBA) color.NRGBA {
	a := float64(over.A) / 255
	ch := func(o, b uint8) uint8 {
		return uint8(math.Round(float64(o)*a + float64(b)*(1-a)))
	}
	return color.NRGBA{R: ch(over.R, base.R), G: ch(over.G, base.G), B: ch(over.B, base.B), A: 0xFF}
}

func hexNRGBA(c color.NRGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func contrastRatio(fg, bg color.NRGBA) float64 {
	r := (lum(fg) + 0.05) / (lum(bg) + 0.05)
	if r < 1 {
		r = 1 / r
	}
	return r
}

func lum(c color.NRGBA) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

func TestDerivedColorsFollowMode(t *testing.T) {
	orig := CurrentMode()
	defer SetMode(orig)

	UseLight()
	lp := LightPalette()
	if ColorScrimDialog != lp.ScrimDialog || ColorHoverControl != lp.HoverControl ||
		ColorPrimaryHighlight != lp.PrimaryHighlight || ColorTextSelection != lp.TextSelection ||
		ColorWarningContainer != lp.WarningContainer {
		t.Fatalf("浅色派生色未随模式切换")
	}

	UseDark()
	dp := DarkPalette()
	if ColorScrimDialog != dp.ScrimDialog || ColorHoverControl != dp.HoverControl ||
		ColorPrimaryHighlight != dp.PrimaryHighlight || ColorTextSelection != dp.TextSelection ||
		ColorWarningContainer != dp.WarningContainer {
		t.Fatalf("深色派生色未随模式切换")
	}
}

func TestSetModeInvalidFallsBackToDark(t *testing.T) {
	orig := CurrentMode()
	defer SetMode(orig)

	SetMode(Mode(99))
	if CurrentMode() != ModeDark {
		t.Fatalf("非法 Mode 未回退为 ModeDark")
	}
}
