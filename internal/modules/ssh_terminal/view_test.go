package ssh_terminal

import (
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// newTestView 搭建带输入路由的视图测试环境（%APPDATA% 重定向）。
func newTestView(t *testing.T) (*View, *input.Router, func()) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, theme.New())
		r.Frame(gtx.Ops)
	}
	return v, &r, frame
}

// clickAt 注入一次完整的鼠标左键点击。
func clickAt(r *input.Router, x, y int) {
	pt := f32.Pt(float32(x), float32(y))
	r.Queue(
		pointer.Event{Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
		pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse},
	)
}

// TestMacroChipClickWhenDisconnected 点击宏命令 Chip 在未连接时应给出提示
// （回归防护：Clickable 输入 tag 必须跨帧稳定）。
func TestMacroChipClickWhenDisconnected(t *testing.T) {
	v, r, frame := newTestView(t)

	frame() // 第 1 帧：注册区域并武装过滤器
	clicked := false
	for y := 640; y <= 745 && !clicked; y += 6 {
		for x := 70; x <= 400 && !clicked; x += 10 {
			clickAt(r, x, y)
			frame()
			if strings.Contains(v.transientMsg, "未连接") {
				clicked = true
			}
		}
	}
	if !clicked {
		t.Fatal("遍历宏命令栏后未触发未连接提示：宏 Chip 不可点击")
	}
}

// TestConnectButtonWithoutProfiles 无资产时点击「连接」应提示先配置。
func TestConnectButtonWithoutProfiles(t *testing.T) {
	v, r, frame := newTestView(t)

	frame()
	hit := false
	for y := 2; y <= 30; y += 5 {
		for x := 244; x <= 320; x += 8 {
			clickAt(r, x, y)
			frame()
			if strings.Contains(v.transientMsg, "SSH 主机凭据") {
				hit = true
				break
			}
		}
		if hit {
			break
		}
	}
	if !hit {
		t.Fatal("无资产时点击连接未给出引导提示")
	}
}

// TestKeyTranslation 覆盖常用按键 → PTY 字节序列的映射。
func TestKeyTranslation(t *testing.T) {
	cases := []struct {
		name      key.Name
		mods      key.Modifiers
		appCursor bool
		inAlt     bool
		want      string
	}{
		{name: key.NameReturn, want: "\r"},
		{name: key.NameTab, want: "\t"},
		{name: key.NameEscape, want: "\x1b"},
		{name: key.NameDeleteBackward, want: "\x7f"},
		{name: key.NameDeleteForward, want: "\x1b[3~"},
		{name: key.NameUpArrow, want: "\x1b[A"},
		{name: key.NameUpArrow, appCursor: true, want: "\x1bOA"},
		{name: key.NameHome, want: "\x1b[H"},
		{name: key.NameHome, appCursor: true, want: "\x1bOH"},
		{name: key.NamePageDown, want: "\x1b[6~"},
		{mods: key.ModCtrl, name: "C", want: "\x03"},
		{mods: key.ModCtrl, name: "D", want: "\x04"},
		{mods: key.ModCtrl, name: key.NameLeftArrow, want: "\x1bb"},
	}
	for _, c := range cases {
		ev := key.Event{Name: c.name, Modifiers: c.mods, State: key.Press}
		act := translateKey(ev, c.appCursor, false, c.inAlt)
		if string(act.bytes) != c.want {
			t.Fatalf("%q (mods=%x app=%v) => %q, want %q", c.name, c.mods, c.appCursor, act.bytes, c.want)
		}
	}
	// 有选区时 Ctrl+C 应复制而非发送 SIGINT。
	ev := key.Event{Name: "C", Modifiers: key.ModCtrl, State: key.Press}
	if act := translateKey(ev, false, true, false); !act.copySel {
		t.Fatal("有选区时 Ctrl+C 应触发复制")
	}
	// Release 状态不产生输出。
	ev = key.Event{Name: key.NameReturn, State: key.Release}
	if act := translateKey(ev, false, false, false); len(act.bytes) != 0 {
		t.Fatal("Release 不应发送字节")
	}
}
