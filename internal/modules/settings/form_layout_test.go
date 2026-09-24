package settings

import (
	"image"
	"testing"

	"gioui.org/app"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// formWidthDP 是右侧编辑卡片内容列的名义宽度：0.65 分栏在 1600 宽的窗口上约 1000px，
// 扣掉两级 16dp 内衬。宽度必须给实值，formRow 的两列 Flexed 才有真实的分配。
const formWidthDP = 900

// formChromeDP 是 layoutForm 里标题与字段之外必须算进去的固定高度：卡片外衬 16×2、
// 卡片内衬 16×2、标题与字段之间 12、字段与状态行之间 12、状态行按 18 估
// （只在有提示时出现，一行 Body1 11sp）。
const formChromeDP = 16*2 + 16*2 + 12 + 12 + 18

// newFormGtx 造一个「高度不限、宽度实测」的量帧上下文。
//
// 不能直接用 app.NewContext 的约束：它给的是 layout.Exact(窗口尺寸)（app.go:107），
// 于是任何 Flex 回报的都是整窗高，量出来的数一律等于窗口高度，看不出任何东西。
func newFormGtx(scale float32) gio.Context {
	var ops op.Ops
	gtx := app.NewContext(&ops, app.FrameEvent{
		Size:   image.Pt(1600, 1200),
		Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale},
	})
	width := gtx.Dp(unit.Dp(formWidthDP))
	gtx.Constraints = gio.Constraints{
		Min: image.Pt(width, 0),
		Max: image.Pt(width, 1<<20),
	}
	return gtx
}

// layoutFormDP 量「右侧编辑卡片」的自然高度（dp）。跟 badge_width_test.go 一样在
// 布局层量而不是往 themecheck 加像素断言：「会不会顶出窗口」在截图里没有第二行可看。
func layoutFormDP(t *testing.T, scale float32, prepare func(*View)) float64 {
	t.Helper()
	gtx := newFormGtx(scale)
	th := theme.New()
	v := NewView()
	v.category = CategoryDB
	prepare(v)
	content := float64(v.layoutFields(gtx, th).Size.Y) + float64(v.layoutFormHeader(gtx, th).Size.Y)
	return content/float64(scale) + formChromeDP
}

// SSL 分区展开后右侧表单还在不在放得下的范围里。
//
// 阈值 560dp 不是凑的：现场最小的实机窗口按 200% 缩放在 1440 高的屏上开，客户区约
// 720dp，扣掉标题栏、页签带与状态栏约 110dp，剩 ~610dp，再留 50dp 余量。
// 超了就必须给表单加滚动，而不是把阈值改大——那一格填不进去等于功能没有。
func TestSSLExpandedFormStaysWithinHeightBudget(t *testing.T) {
	const budgetDP = 560.0
	cases := []struct {
		name    string
		prepare func(*View)
	}{
		{"pg-collapsed", func(v *View) { v.Engine.Selected = engineIndex(config.ProfilePostgres) }},
		{"pg-expanded", func(v *View) {
			v.Engine.Selected = engineIndex(config.ProfilePostgres)
			v.SSLEnabled.Value = true
		}},
		{"mssql-expanded", func(v *View) {
			v.Engine.Selected = engineIndex(config.ProfileMSSQL)
			v.SSLEnabled.Value = true
		}},
	}
	for _, c := range cases {
		got := layoutFormDP(t, 1, c.prepare)
		if got > budgetDP {
			t.Fatalf("%s 展开后表单高 %.0fdf > 预算 %.0fdf", c.name, got, budgetDP)
		}
		t.Logf("%s = %.0fdf / 预算 %.0fdf", c.name, got, budgetDP)
	}
}

// 高度只能跟 dp 走，不随 Windows 缩放档变。这条不是形式主义：现场会临时切
// 150%/175% 截图核对，缩放档一改布局就长高一截的话，上面那条预算闸门等于没钉住。
func TestFormHeightIsScaleInvariant(t *testing.T) {
	prepare := func(v *View) {
		v.Engine.Selected = engineIndex(config.ProfilePostgres)
		v.SSLEnabled.Value = true
	}
	base := layoutFormDP(t, 1, prepare)
	for _, scale := range []float32{1.5, 1.75, 2} {
		got := layoutFormDP(t, scale, prepare)
		if diff := got - base; diff > 8 || diff < -8 {
			t.Fatalf("缩放 %.2f 下表单高 %.0fdf，1.00 时 %.0fdf，差 %.0fdf", scale, got, base, diff)
		}
	}
}

// 分区画不画、画多高，都必须跟引擎一致：MySQL/Oracle 整段不画（连勾选框都不给，
// 免得留一个「勾了却没有任何效果」的入口），PG/MSSQL 必须报非 0 高。
// 回报 0 高的 Flex 子项会把自己分配到的空间吞掉，所以这条同时挡住了「占了位却什么也没画」。
func TestSSLSectionReportsHeightOnlyForItsEngines(t *testing.T) {
	gtx := newFormGtx(1)
	th := theme.New()
	v := NewView()
	v.category = CategoryDB
	expanded := map[config.ProfileType]int{}
	for _, typ := range config.DatabaseProfileTypes {
		v.Engine.Selected = engineIndex(typ)
		height := v.layoutSSLRows(gtx, th).Size.Y
		wantVisible := typ == config.ProfilePostgres || typ == config.ProfileMSSQL
		if wantVisible != (height > 0) {
			t.Fatalf("%s 的 SSL 分区高 %dpx，期望可见=%t", typ, height, wantVisible)
		}
		if !wantVisible {
			continue
		}
		v.SSLEnabled.Value = false
		collapsed := v.layoutSSLRows(gtx, th).Size.Y
		v.SSLEnabled.Value = true
		expanded[typ] = v.layoutSSLRows(gtx, th).Size.Y
		if expanded[typ] <= collapsed {
			t.Fatalf("%s 勾选加密后没有变高：%dpx -> %dpx", typ, collapsed, expanded[typ])
		}
	}
	// 两家的行数不同是驱动能力给的：lib/pq 有客户端证书对（两行），go-mssqldb 只有
	// 一个服务器证书（一行）。相等说明分支被改坏了——MSSQL 长出客户端证书那两行，
	// 等于把界面填的值喂给它不认识的 sslcert/sslkey。
	if expanded[config.ProfilePostgres] <= expanded[config.ProfileMSSQL] {
		t.Fatalf("PG 的证书行没比 MSSQL 多：%dpx vs %dpx",
			expanded[config.ProfilePostgres], expanded[config.ProfileMSSQL])
	}
	v.category = CategorySSH
	if got := v.layoutSSLRows(gtx, th).Size.Y; got != 0 {
		t.Fatalf("SSH 分类竟然画了 %dpx 的 SSL 分区", got)
	}
}
