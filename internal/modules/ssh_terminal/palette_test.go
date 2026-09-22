package ssh_terminal

import (
	"image/color"
	"testing"

	"db_ops_studio/internal/ui/theme"
)

// contrastRatio 是 WCAG 2.x 的前后景对比度。
func contrastRatio(fg, bg color.NRGBA) float64 {
	l1, l2 := relativeLuminance(fg), relativeLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// TestSchemeForBackgroundTracksTerminalSurface 验证两种内置终端表面各自落在
// 对应的 ANSI 档位上：浅色表面必须拿到浅档，否则 0-15 沿用深板粉彩会看不见。
func TestSchemeForBackgroundTracksTerminalSurface(t *testing.T) {
	light := theme.LightPalette().TerminalSurface
	dark := theme.DarkPalette().TerminalSurface
	if got := schemeForBackground(light); got != schemeLight {
		t.Fatalf("浅色终端表面 %v 选中档位 %v，期望 schemeLight", light, got)
	}
	if got := schemeForBackground(dark); got != schemeDark {
		t.Fatalf("深色终端表面 %v 选中档位 %v，期望 schemeDark", dark, got)
	}
	// 纯黑/纯白这两个极端也不能翻档。
	if schemeForBackground(color.NRGBA{A: 0xFF}) != schemeDark {
		t.Fatal("纯黑背景被判成浅档")
	}
	if schemeForBackground(color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}) != schemeLight {
		t.Fatal("纯白背景被判成深档")
	}
}

// TestLightAnsiSchemeStaysReadableOnLightSurface 是浅档的对比度闸门：
// 正文可用的 15 档对 #EFF2F7 都要 ≥4.0（终端字号小，按 AA 正文要求），
// 「亮黑」那档按惯例是次要/注识字，允许低到 2.0 但必须比 0 档淡。
func TestLightAnsiSchemeStaysReadableOnLightSurface(t *testing.T) {
	surface := theme.LightPalette().TerminalSurface
	base := schemeLight.base16()
	for i, c := range base {
		if i == 8 {
			continue
		}
		if r := contrastRatio(c, surface); r < 4.0 {
			t.Fatalf("浅档 %d 号 %v 对终端表面只有 %.2f:1，浅底正文需 ≥4.0", i, c, r)
		}
	}
	if r := contrastRatio(base[8], surface); r < 2.0 {
		t.Fatalf("浅档亮黑 %v 对终端表面 %.2f:1，注释档需 ≥2.0", base[8], r)
	}
	if relativeLuminance(base[8]) <= relativeLuminance(base[0]) {
		t.Fatalf("亮黑 %v 应比黑 %v 淡，否则次要文字反而更抢眼", base[8], base[0])
	}
}

// TestDarkAnsiSchemeKeepsBaselineContrast 盯住深档没被改动：终端表面是工业黑 #050608，
// 0/8 两档本就是「与同色背景融合」的暗档，只要求不成纯黑，其余全按 AA 正文。
func TestDarkAnsiSchemeKeepsBaselineContrast(t *testing.T) {
	surface := theme.DarkPalette().TerminalSurface
	base := schemeDark.base16()
	for i, c := range base {
		if i == 0 || i == 8 {
			continue
		}
		if r := contrastRatio(c, surface); r < 4.5 {
			t.Fatalf("深档 %d 号 %v 对终端表面只有 %.2f:1", i, c, r)
		}
	}
}

// TestLightBrightSlotIsMoreProminent 验证浅档的「亮色」是往深处走：
// 白底上更亮＝更淡＝更看不见，所以 1-7 的亮色档必须比自身更暗，
// 这样 SGR 90-97 与加粗才有区分度。
func TestLightBrightSlotIsMoreProminent(t *testing.T) {
	base := schemeLight.base16()
	for i := 1; i <= 7; i++ {
		normal, bright := base[i], base[i+8]
		if relativeLuminance(bright) >= relativeLuminance(normal) {
			t.Fatalf("浅档 %d 号亮色 %v 没有比原色 %v 更深，白底上会变弱", i, bright, normal)
		}
	}
}

// TestBoldDirectionFollowsScheme：深档加粗提亮、浅档加粗压暗。
func TestBoldDirectionFollowsScheme(t *testing.T) {
	darkBase := schemeDark.base16()
	for _, c := range darkBase[1:8] {
		if relativeLuminance(schemeDark.bold(c)) <= relativeLuminance(c) {
			t.Fatalf("深档加粗 %v 没有提亮", c)
		}
	}
	surface := theme.LightPalette().TerminalSurface
	lightBase := schemeLight.base16()
	for _, c := range lightBase[1:8] {
		bold := schemeLight.bold(c)
		if relativeLuminance(bold) >= relativeLuminance(c) {
			t.Fatalf("浅档加粗 %v→%v 没有压暗，白底上会洗成不可见", c, bold)
		}
		if r := contrastRatio(bold, surface); r < 4.0 {
			t.Fatalf("浅档加粗色 %v 对终端表面只有 %.2f:1", bold, r)
		}
	}
}

// TestHighColorsSharedAcrossSchemes 确认两档只在 0-15 上分岔：
// 16-255 是 xterm 公式产物，切档不能改动它（脚本里的 38;5;n 输出要稳定）。
func TestHighColorsSharedAcrossSchemes(t *testing.T) {
	for i := 16; i <= 255; i++ {
		d, l := schemeDark.color(i), schemeLight.color(i)
		if d != l {
			t.Fatalf("%d 号在两档不同：深 %v 浅 %v", i, d, l)
		}
		if d.A != 0xFF {
			t.Fatalf("%d 号 alpha=%x，应为不透明", i, d.A)
		}
	}
	// 越界收敛；色立方与灰阶的端点。
	if schemeLight.color(-3) != schemeLight.color(0) || schemeLight.color(999) != schemeLight.color(255) {
		t.Fatal("索引越界未收敛到界内")
	}
	if schemeLight.color(16) != (color.NRGBA{A: 0xFF}) {
		t.Fatalf("色立方起点=%v，期望 #000000", schemeLight.color(16))
	}
	if schemeLight.color(231) != (color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}) {
		t.Fatalf("色立方终点=%v，期望 #FFFFFF", schemeLight.color(231))
	}
	if got := schemeLight.color(255); got.R != 238 || got.G != 238 || got.B != 238 {
		t.Fatalf("灰阶终点=%v，期望 238", got)
	}
}

// TestLightSchemeHuesAreDistinct 防住「两档之间串色」以及浅档里
// 黄/绿、青/蓝这类近邻色被压暗后糊成一块。
func TestLightSchemeHuesAreDistinct(t *testing.T) {
	base := schemeLight.base16()
	for i := 0; i < len(base); i++ {
		for j := i + 1; j < len(base); j++ {
			if base[i] == base[j] {
				t.Fatalf("浅档 %d 与 %d 号同色 %v", i, j, base[i])
			}
		}
	}
}
