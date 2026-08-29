package settings

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// TestThemeCardClickSwitchesMode 通过 Gio 输入路由注入真实的按下/抬起
// 指针事件，回归验证全局设置中的主题卡片可以点击。
//
// 背景：layoutThemeCard 曾按值传递 themeOption，导致 Clickable 内部
// gesture 状态的指针地址（即输入 tag）逐帧变化，Gio 无法配对
// Press/Release，点击永远失效。本测试在旧实现下必然失败。
func TestThemeCardClickSwitchesMode(t *testing.T) {
	// applyTheme 会保存偏好，把 %APPDATA% 重定向到临时目录。
	t.Setenv("APPDATA", t.TempDir())

	prev := theme.CurrentMode()
	defer theme.SetMode(prev)
	theme.UseDark()

	th := theme.New()
	v := NewView()
	v.switchCategory(CategoryGlobal)

	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, th)
		r.Frame(gtx.Ops)
	}

	// 第 1 帧：注册输入区域（同时由各卡片的 Clicked 查询武装输入过滤器）。
	frame()

	// 合成一次完整的鼠标左键点击。注意：零值 Source 即 Mouse，
	// gesture.Click 要求 Mouse 事件必须带 ButtonPrimary 才会接受按下。
	clickEvents := func(x, y int) []event.Event {
		pt := f32.Pt(float32(x), float32(y))
		return []event.Event{
			pointer.Event{Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
			pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse},
		}
	}

	// 在右侧详情面板的主题卡片区域内按小步长网格尝试点击；每对 Press/Release
	// 之后走一帧让路由器派发事件。命中卡片时主题立即切换为浅色。
	clicked := false
	for y := 90; y <= 220 && !clicked; y += 13 {
		for x := 300; x <= 800 && !clicked; x += 16 {
			r.Queue(clickEvents(x, y)...)
			frame()
			if theme.CurrentMode() == theme.ModeLight {
				clicked = true
			}
		}
	}
	if !clicked {
		t.Fatal("遍历浅色卡片区域后主题仍未切换：主题卡片不可点击")
	}

	// 切换成功后偏好文件应已写入重定向后的配置目录。
	path := filepath.Join(os.Getenv("APPDATA"), config.AppDirName, config.AppSettingsFileName)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("主题偏好文件未生成: %v", err)
	}

	// 再点击深色卡片应能切回（覆盖第二个卡片的交互路径）。
	theme.UseDark()
	for y := 90; y <= 220; y += 13 {
		for x := 300; x <= 800; x += 16 {
			r.Queue(clickEvents(x, y)...)
			frame()
			if theme.CurrentMode() == theme.ModeDark {
				return
			}
		}
	}
	t.Fatal("遍历深色卡片区域后主题未切回深色")
}
