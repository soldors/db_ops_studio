package ssh_terminal

import (
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/theme"
)

// sshHostProfile 造一台指向本机已关闭端口的 SSH 资产：拨号立刻被拒，测试里既不会
// 留下半开的连接，也不依赖外网。
func sshHostProfile(name string) config.ConnectionProfile {
	return config.ConnectionProfile{
		ID: name, Name: name, Type: config.ProfileSSH,
		Host: "127.0.0.1", Port: 1, User: "root",
	}
}

type wsHarness struct {
	t          *testing.T
	w          *Workspace
	r          input.Router
	gtx        gio.Context
	frameCount int
	frame      func()
}

func newWorkspaceHarness(t *testing.T, hosts ...string) *wsHarness {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	profiles := make([]config.ConnectionProfile, 0, len(hosts))
	for _, name := range hosts {
		profiles = append(profiles, sshHostProfile(name))
	}
	config.SetProfiles(profiles)
	t.Cleanup(func() { config.SetProfiles(nil) })

	h := &wsHarness{t: t, w: NewWorkspace(), gtx: gio.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{},
	}}
	h.gtx.Source = h.r.Source()
	th := theme.New()
	h.frame = func() {
		h.gtx.Reset()
		h.gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		h.w.Layout(h.gtx, th)
		h.r.Frame(h.gtx.Ops)
		h.frameCount++
	}
	h.frame()
	return h
}

// revealHit 用 Move 事件扫出某颗胶囊（或其「×」）真正能被指针命中的坐标。
// 页签宽度随主机名长度变，写死坐标一改就静默假通过。
func (h *wsHarness) revealHit(chip *components.Chip, closeBtn bool) f32.Point {
	h.t.Helper()
	for y := float32(2); y <= 34; y += 3 {
		for x := float32(14); x <= 900; x += 5 {
			pt := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Position: pt, Source: pointer.Mouse})
			h.frame()
			target := chip.Clicked()
			if closeBtn {
				target = chip.CloseClicked()
			}
			if target.Hovered() {
				return pt
			}
		}
	}
	h.t.Fatalf("页签 %q 的%s没有扫到可命中坐标", chip.Label, map[bool]string{true: "「×」", false: "主体"}[closeBtn])
	return f32.Point{}
}

// clickAt 按下与松开跨两帧注入：真实鼠标的一次点击总是先让窗口重绘一帧，松开才到。
func (h *wsHarness) clickAt(pt f32.Point) {
	h.r.Queue(pointer.Event{
		Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary,
	})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse})
	h.frame()
}

// pickHost 模拟在主机下拉里选第 idx 项：SelectBox.choose 先把 Selected 落定再回调
// OnChange。只调回调的话选择器还停在原地，就测不到「切回来时下拉框指着上一台机器」。
func pickHost(v *View, idx int) {
	v.Host.Selected = idx
	v.Host.OnChange(idx)
}

// TestWorkspaceBlankTabConnectsInPlace 第一张空白页上选主机应当就地连接，
// 不该先占一页「新建会话」再多开一页。
func TestWorkspaceBlankTabConnectsInPlace(t *testing.T) {
	h := newWorkspaceHarness(t, "web-01", "web-02")
	first := h.w.tabs[0].view

	pickHost(first, 0)
	h.frame()

	if len(h.w.tabs) != 1 {
		t.Fatalf("空白页就地连接却开出了 %d 张页签", len(h.w.tabs))
	}
	if got := first.sessionName; got != "web-01" {
		t.Fatalf("会话未绑定到所选主机: sessionName=%q", got)
	}
}

// TestWorkspacePickingAnotherHostOpensNewTab 已经连着 web-01 时再选 web-02，
// 必须新开一页并切过去，而不是把当前这条连接拆掉重连。
func TestWorkspacePickingAnotherHostOpensNewTab(t *testing.T) {
	h := newWorkspaceHarness(t, "web-01", "web-02")
	first := h.w.tabs[0].view
	pickHost(first, 0)
	h.frame()

	pickHost(first, 1)
	h.frame()

	if len(h.w.tabs) != 2 {
		t.Fatalf("换主机后页签数 = %d, want 2", len(h.w.tabs))
	}
	if h.w.active != 1 {
		t.Fatalf("新开的会话没有顶到前台: active=%d", h.w.active)
	}
	second := h.w.tabs[1].view
	if second == first {
		t.Fatal("新页签复用了旧会话视图，两条连接会共用同一份终端网格")
	}
	if got := second.sessionName; got != "web-02" {
		t.Fatalf("新页签绑定主机 = %q, want web-02", got)
	}
	if got := h.w.tabTitle(second); !strings.HasPrefix(got, "web-02") {
		t.Fatalf("页签标题 = %q", got)
	}
	if !strings.Contains(h.w.StatusText(), "会话 2/2") {
		t.Fatalf("底部状态栏没报出当前是第几页: %q", h.w.StatusText())
	}
}

// TestWorkspaceTabClickSwitchesSession 点页签要真的能切：切过去之后前台视图换成
// 那一页，且主机选择器拨回这一页连的主机（在别的页上选过机器时会残留成别人）。
func TestWorkspaceTabClickSwitchesSession(t *testing.T) {
	h := newWorkspaceHarness(t, "web-01", "web-02")
	first := h.w.tabs[0].view
	pickHost(first, 0)
	h.frame()
	pickHost(first, 1) // 这一步把 first 的选择器也带到了 web-02
	h.frame()
	if got := first.Host.Options[first.Host.Selected]; !strings.HasPrefix(got, "web-02 ") {
		t.Fatalf("前置条件不成立：第一页选择器已指向 %q", got)
	}

	hit := h.revealHit(h.w.tabs[0].chip, false)
	h.clickAt(hit)
	h.frame()

	if h.w.active != 0 {
		t.Fatalf("点页签后 active = %d, want 0", h.w.active)
	}
	if got := first.Host.Options[first.Host.Selected]; !strings.HasPrefix(got, "web-01 ") {
		t.Fatalf("切回第一页后选择器没跟着回拨: %q", got)
	}
}

// TestWorkspaceActivateRequestsKeyboardFocus 切页要顺手重新申请焦点：没参与布局的那几页
// 推不出命中区，Gio 早把焦点收走了，不申请的话切回去第一下按键会打在空气上。
// 走点击路径时同一帧后面就轮到正文布局消费掉这个标记，所以直接验切换动作本身。
func TestWorkspaceActivateRequestsKeyboardFocus(t *testing.T) {
	h := newWorkspaceHarness(t, "web-01")
	v := h.w.tabs[0].view
	v.focusWant = false

	h.w.activate(0)

	if !v.focusWant {
		t.Fatal("切页后未重新申请键盘焦点")
	}
}

// TestWorkspaceTabCloseOnlyClosesThatSession 页签上的「×」只关那一条会话。
func TestWorkspaceTabCloseOnlyClosesThatSession(t *testing.T) {
	h := newWorkspaceHarness(t, "web-01", "web-02")
	first := h.w.tabs[0].view
	pickHost(first, 0)
	h.frame()
	pickHost(first, 1)
	h.frame()
	second := h.w.tabs[1].view

	hit := h.revealHit(h.w.tabs[1].chip, true)
	h.clickAt(hit)
	h.frame() // 「×」只记账，拆页在下一帧开头做

	if len(h.w.tabs) != 1 {
		t.Fatalf("关闭后页签数 = %d, want 1", len(h.w.tabs))
	}
	if h.w.tabs[0].view != first {
		t.Fatal("关掉的是错的会话：第一页被关了")
	}
	if h.w.active != 0 {
		t.Fatalf("关掉尾页后 active = %d, want 0", h.w.active)
	}
	// 关掉的会话必须彻底脱离工作区：还留着轮询就等于给一条已停机的连接续命。
	second.stateCh <- engineMsg{state: StateConnected, detail: "已连接"}
	h.frame()
	if n := len(second.stateCh); n != 1 {
		t.Fatalf("已关闭的会话仍被轮询（通道剩 %d 条）", n)
	}
}

// TestWorkspaceClosingLastTabKeepsOneTab 关掉唯一一页不能把模块收成空白。
func TestWorkspaceClosingLastTabKeepsOneTab(t *testing.T) {
	h := newWorkspaceHarness(t, "web-01")
	before := h.w.tabs[0]

	hit := h.revealHit(before.chip, true)
	h.clickAt(hit)
	h.frame()

	if len(h.w.tabs) != 1 {
		t.Fatalf("关掉最后一页后页签数 = %d, want 1", len(h.w.tabs))
	}
	if h.w.tabs[0] == before {
		t.Fatal("关掉的页签对象被复用了，会带着已经停机的会话继续显示")
	}
	if got := h.w.tabs[0].chip.Label; got != "新建会话" {
		t.Fatalf("新垫上来的页签标题 = %q, want 新建会话", got)
	}
}

// TestWorkspacePlusOpensBlankTab 「+」必须能扫到并点开，多会话入口不能只挂在代码里。
func TestWorkspacePlusOpensBlankTab(t *testing.T) {
	h := newWorkspaceHarness(t, "web-01")

	hit := h.revealHit(h.w.addChip, false)
	h.clickAt(hit)
	h.frame()

	if len(h.w.tabs) != 2 {
		t.Fatalf("点「+」后页签数 = %d, want 2", len(h.w.tabs))
	}
	if h.w.active != 1 {
		t.Fatalf("新页没有顶到前台: active=%d", h.w.active)
	}
	if got := h.w.current().sessionName; got != "" {
		t.Fatalf("「+」开出的页应停在未选主机: sessionName=%q", got)
	}
}

// TestWorkspacePickingKnownHostSwitchesInsteadOfDuplicating 在同一台机器上重复选
// 不该再开第二条连接，切到已有那页即可。
func TestWorkspacePickingKnownHostSwitchesInsteadOfDuplicating(t *testing.T) {
	h := newWorkspaceHarness(t, "web-01", "web-02")
	first := h.w.tabs[0].view
	pickHost(first, 0)
	h.frame()
	pickHost(first, 1)
	h.frame()

	second := h.w.tabs[1].view
	pickHost(second, 0) // 在 web-02 这一页上选回 web-01
	h.frame()

	if len(h.w.tabs) != 2 {
		t.Fatalf("同一台主机被开了第二页: 页签数 = %d", len(h.w.tabs))
	}
	if h.w.active != 0 {
		t.Fatalf("选已有主机后未切到那一页: active=%d", h.w.active)
	}
}

// TestWorkspacePumpsBackgroundSessions 停在后台的会话也要每帧收自己的通道：
// 它不参与布局，漏收一次就会永远挂在「连接中」，切换时看着像卡死。
func TestWorkspacePumpsBackgroundSessions(t *testing.T) {
	h := newWorkspaceHarness(t, "web-01", "web-02")
	h.w.addChip.OnClick()
	h.frame()
	hidden := h.w.tabs[0].view
	hidden.sessionName = "web-01"

	hidden.stateCh <- engineMsg{state: StateConnected, detail: "已连接 web-01"}
	h.frame()
	if hidden.phase != phaseConnected {
		t.Fatalf("后台会话未收到连接结果: phase=%v", hidden.phase)
	}

	hidden.stateCh <- engineMsg{state: StateClosed, detail: "远程主机关闭了会话"}
	h.frame()
	if hidden.phase != phaseIdle {
		t.Fatalf("后台会话未收到断开结果: phase=%v", hidden.phase)
	}
	// 提示语落在当前前台页上，不带主机名就说不清是谁断了。
	if !strings.HasPrefix(hidden.transientMsg, "「web-01」") {
		t.Fatalf("后台会话的提示未带主机名: %q", hidden.transientMsg)
	}
}

// TestToolbarNodeChipHasNoCloseButton 工具栏那颗状态徽章不能带「×」：页签上已经
// 有了关闭，同一行出现两个同形不同义的按钮迟早点错。断开走「断开」按钮。
func TestToolbarNodeChipHasNoCloseButton(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	if v.NodeChip.Closeable {
		t.Fatal("工具栏状态徽章又可关闭了")
	}
	if v.NodeChip.OnClose != nil {
		t.Fatal("工具栏状态徽章仍挂着关闭回调")
	}
}

// TestWorkspaceTerminalPrefsReachNewTabs 设置页改过的终端偏好要跟着新建的那一页：
// 否则「关掉本地着色」只对当时打开的几页生效，新开的一页又自己蓝回去了。
func TestWorkspaceTerminalPrefsReachNewTabs(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	w := NewWorkspace()
	if !w.current().terminalHighlight {
		t.Fatal("偏好没动过的新页应带着色")
	}
	w.SetSSHTerminalSettings("Consolas", 14, "dark", false)
	if w.current().terminalHighlight {
		t.Fatal("已打开的页没跟着关掉着色")
	}
	tab := w.newTab(config.ConnectionProfile{})
	if tab.view.terminalHighlight || tab.view.grid.localHighlight {
		t.Fatalf("新建页偏好=%v 网格=%v，期望继承「关闭」", tab.view.terminalHighlight, tab.view.grid.localHighlight)
	}
}
