package settings

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// sslClickHarness 用真实 input.Router 逐帧驱动设置页，再把指针事件发进「传输加密」勾选框。
//
// 为什么非得走一遍输入路由：§6.12 那次「主题卡片点不动」的成因是布局把 Clickable 按值
// 传下去，输入 tag（指针地址）逐帧变化，Gio 配不上 Press/Release。这类缺陷在纯状态测试里
// 永远看不出来——直接写 v.SSLEnabled.Value = true 必然通过——只有把点击真的发进去才暴露。
type sslClickHarness struct {
	t   *testing.T
	v   *View
	th  *theme.Theme
	r   input.Router
	gtx gio.Context
	// seq 是合成事件的时间戳：同一次点击的 Press/Release 若共用零值时间，
	// gesture.Click 的按下配对在跨帧注入下不可靠。
	seq time.Duration
}

// pickedPath 是桩选择框返回的路径，与另一条用例自己 setText 的 certPath 刻意不同名，
// 这样「框里那行字是选择框给的不是测试给的」才看得出来。
//
// 为什么必须桩掉：NewView 把浏览回调接成了原生选择框，而它自带模态消息循环、在 Gio 帧
// 循环之外跑 —— 一次误点就能把整条 go test 挂在那里等人点对话框。
const pickedPath = `C:\certs\from-dialog.pem`

func newSSLClickHarness(t *testing.T, profile config.ConnectionProfile) *sslClickHarness {
	t.Helper()
	// 资产读写与 applyTheme 都落在 %APPDATA%，重定向到临时目录。
	t.Setenv("APPDATA", t.TempDir())

	th := theme.New()
	v := NewView()
	v.switchCategory(CategoryDB)
	v.fillForm(profile)

	h := &sslClickHarness{t: t, v: v, th: th, gtx: gio.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}}
	// 命中树与焦点队列都长在 Router 身上，Source 与 Frame 必须是同一个实例。
	h.gtx.Source = h.r.Source()
	v.chooseSSLFile = func() (string, error) { return pickedPath, nil }
	h.frame()
	h.frame()
	return h
}

func (h *sslClickHarness) frame() {
	h.t.Helper()
	h.gtx.Reset()
	h.gtx.Constraints = gio.Exact(image.Pt(1180, 760))
	h.v.Layout(h.gtx, h.th)
	h.r.Frame(h.gtx.Ops)
}

// revealAt 沿一条竖线扫出「此刻真的能被指针命中」的坐标；命中即返回。
//
// 用 Move 而不是盲扫点击：Move 没有副作用，盲点会撞上卡片右上角的测试/保存按钮，
// 那两个回调会真去连库、写配置文件。硬编码坐标也一样不可取（先例见
// sql_query/completion_click_test.go 的 revealRow）。
//
// 每格走两帧：命中区由本帧布局登记，Router 要到下一次 Frame 才产 Enter，少一帧就是
// 「控件明明在屏幕上却扫不出悬停」（SelectBox 为此专门补了一帧，见 select_box.go 的 extraFrame）。
func (h *sslClickHarness) revealAt(x, y0, y1 int, hovered func() bool) (f32.Point, bool) {
	h.t.Helper()
	for y := y0; y <= y1; y += 10 {
		p := f32.Pt(float32(x), float32(y))
		h.seq += time.Millisecond
		h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse, Time: h.seq})
		h.frame()
		h.frame()
		if hovered() {
			return p, true
		}
	}
	return f32.Point{}, false
}

// checkboxColumns 是「传输加密」勾选框可能落在的竖线：0.35/0.65 分栏后右栏从 x≈421 起，
// 加卡片外衬与内衬各 16dp，勾选框图标就在内容列左端，文字往右铺开约 100px。
// 逐条线试而不取单一 x，是因为字号、分栏比或内衬任一改动都会把命中区整体平移。
var checkboxColumns = []int{466, 480, 500, 524, 552, 584, 616}

func (h *sslClickHarness) revealCheckbox() f32.Point {
	h.t.Helper()
	hovered := func() bool { return h.v.SSLEnabled.Hovered() }
	for _, x := range checkboxColumns {
		if p, ok := h.revealAt(x, 120, 700, hovered); ok {
			return p
		}
	}
	h.t.Fatalf("在 x∈{%v}、y∈[120,700] 内扫不到「传输加密」勾选框的命中区", checkboxColumns)
	return f32.Point{}
}

// revealBrowse 在勾选框下方找证书行末尾的浏览按钮。它只在展开分支里参与布局，
// 收着的时候整段不画，所以「扫得到」就是证书行真的进了这一帧。
func (h *sslClickHarness) revealBrowse(aboveY f32.Point) (f32.Point, bool) {
	h.t.Helper()
	hovered := func() bool { return h.v.SSLRootCert.Btn.Clicked().Hovered() }
	for _, x := range []int{772, 1112, 800, 1140, 744} {
		if p, ok := h.revealAt(x, int(aboveY.Y)+30, 750, hovered); ok {
			return p, true
		}
	}
	return f32.Point{}, false
}

// click 把一次完整的左键点击跨两帧注入。按下与松开同帧会让 gesture.Click 少一次状态
// 推进，实测会把 pressed 卡住（下一次点击第一下没反应）。
func (h *sslClickHarness) click(p f32.Point) {
	h.t.Helper()
	h.seq += time.Millisecond
	h.r.Queue(pointer.Event{
		Kind: pointer.Press, Position: p, Source: pointer.Mouse,
		Buttons: pointer.ButtonPrimary, Time: h.seq,
	})
	h.frame()
	h.seq += time.Millisecond
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: p, Source: pointer.Mouse, Time: h.seq})
	h.frame()
	h.frame()
}

const certPath = `C:\certs\server-ca.pem`

// waitPickerDrained 等选择框的结果被帧收走。桩函数立刻返回，但回填要走完
// 「goroutine 写 channel → 下一帧 drainSSLFileResults 取走 → 写进输入框」这一段，
// 只能轮帧，与 ssh_settings_test.go 里那条同构的用例同一个理由。
func (h *sslClickHarness) waitPickerDrained() {
	h.t.Helper()
	deadline := time.Now().Add(time.Second)
	for h.v.sslFileOpen {
		h.frame()
		if !h.v.sslFileOpen {
			return
		}
		if time.Now().After(deadline) {
			h.t.Fatal("一帧里也没把选择框结果收回来（sslFileOpen 恒为真）")
		}
		time.Sleep(time.Millisecond)
	}
	h.frame()
}

// 勾选框一次点击的完整往返，逐条对上 §6.13.7-C：勾上即三档（缺省落 require，
// 因为 disable 由勾选框管）、取消勾选只是**不下发**，界面上已填的路径必须留着。
//
// 「行有没有画出来」用浏览按钮的命中区来验，而不是量高度：布局层的高度闸门
// （form_layout_test.go）已经钉过分支，这里要钉的是真实帧。
func TestSSLCheckboxClickExpandsAndCollapsesSection(t *testing.T) {
	h := newSSLClickHarness(t, config.ConnectionProfile{
		Name: "pg", Type: config.ProfilePostgres, Host: "127.0.0.1", Port: 5432, Database: "postgres",
	})
	v := h.v
	if v.SSLEnabled.Value {
		t.Fatal("未加密的 PG 资产回填后勾选框就是勾上的")
	}

	check := h.revealCheckbox()
	h.click(check)
	if !v.SSLEnabled.Value {
		t.Fatalf("点击 (%v) 后勾选框没勾上：Press/Release 没配成一次点击", check)
	}
	browse, ok := h.revealBrowse(check)
	if !ok {
		t.Fatalf("勾上之后证书行没进真实帧（勾选框命中于 %v）", check)
	}
	if got := v.SSLRootCert.text(); got != "" {
		t.Fatalf("找命中区的那趟 Move 扫描点着了浏览按钮：选择框把 %q 填进了根证书框", got)
	}
	// 真按一次浏览。§6.13.4 那条接线（按钮不挂 OnClick、统一在帧前 processButtons 里收）
	// 只有从真实点击走过去才验得到，而且路径由选择框给 —— 后面几步就拿它当「已填的证书
	// 路径」，测试自己不再 setText，免得把「回填」这一步整个绕过去。
	h.click(browse)
	h.waitPickerDrained()
	if got := v.SSLRootCert.text(); got != pickedPath {
		t.Fatalf("点浏览之后根证书框没回填：= %q, want %q", got, pickedPath)
	}
	if v.SSLCert.text() != "" || v.SSLKey.text() != "" {
		t.Fatalf("根证书的选择结果串到了客户端证书/私钥：%q / %q", v.SSLCert.text(), v.SSLKey.text())
	}

	h.click(check)
	if v.SSLEnabled.Value {
		t.Fatal("第二次点击没有取消勾选")
	}
	if got := v.SSLRootCert.text(); got != pickedPath {
		t.Fatalf("取消勾选把已填路径弄丢了: %q", got)
	}
	collapsed, err := v.collectForm()
	if err != nil {
		t.Fatal(err)
	}
	// 取消勾选写 disable 而不是整键省略：lib/pq 自己的缺省是 require，在未开 TLS 的
	// 实例上直接 `SSL is not enabled on the server`（§6.12.9 维持 A 的根因）。
	if got := collapsed.PostgresSSLMode(); got != config.PostgresSSLModeDisable {
		t.Fatalf("取消勾选后 sslmode = %q, want %q", got, config.PostgresSSLModeDisable)
	}
	if dsn := config.PostgresDSN(collapsed); strings.Contains(dsn, "sslrootcert") {
		t.Fatalf("取消勾选后仍下发证书路径: %s", dsn)
	}

	h.click(check)
	if !v.SSLEnabled.Value {
		t.Fatal("第三次点击没有重新勾上")
	}
	if got := v.SSLRootCert.text(); got != pickedPath {
		t.Fatalf("再勾一次后已填路径 = %q, want 原值", got)
	}
	expanded, err := v.collectForm()
	if err != nil {
		t.Fatal(err)
	}
	if got := expanded.Option(config.OptionSSLMode); got != config.PostgresSSLModeRequire {
		t.Fatalf("勾上后的缺省档 = %q, want %q（勾上即三档，第一档 require）", got, config.PostgresSSLModeRequire)
	}
	if got := expanded.Option(config.OptionSSLRootCert); got != pickedPath {
		t.Fatalf("勾上后路径没回到配置里: %q", got)
	}
	if dsn := config.PostgresDSN(expanded); !strings.Contains(dsn, "sslrootcert") {
		t.Fatalf("勾上后证书路径没下发: %s", dsn)
	}
}

// 切引擎要把整段收走，包括「点原来那个位置」。这一条用同一坐标的 A/B 来验，而不是
// 再扫一遍命中区：控件撤出布局后 gesture 的 hovered 电平是残留的（见 gio 命中区不变量），
// 拿它当「画没画」的判据会假绿；同一坐标点下去还有没有反应才是真判据。
func TestSSLCheckboxGoneAfterSwitchingEngine(t *testing.T) {
	h := newSSLClickHarness(t, config.ConnectionProfile{
		Name: "pg", Type: config.ProfilePostgres, Host: "127.0.0.1", Port: 5432, Database: "postgres",
	})
	v := h.v

	check := h.revealCheckbox()
	h.click(check)
	if !v.SSLEnabled.Value {
		t.Fatalf("对照组失败：点击 %v 没勾上，后面的负对照就没有意义", check)
	}
	v.SSLRootCert.setText(certPath)

	v.Engine.Selected = engineIndex(config.ProfileMySQL)
	v.Engine.OnChange(v.Engine.Selected)
	h.frame()
	h.frame()
	if v.sslSectionVisible() {
		t.Fatal("sslSectionVisible 认为 MySQL 该画 SSL 分区")
	}
	if v.SSLEnabled.Value {
		t.Fatal("切引擎后勾选状态没复位，等于把 PG 的加密意图带进 MySQL")
	}
	if got := v.SSLRootCert.text(); got != "" {
		t.Fatalf("切引擎后证书路径没清空: %q", got)
	}

	// 同一坐标再点一下：MySQL 那一档整段不画，这一点必须什么都不碰。
	h.click(check)
	h.frame()
	if v.SSLEnabled.Value {
		t.Fatal("切到 MySQL 后，原勾选框坐标仍然吃点击——命中区没随布局撤掉")
	}
}
