package settings

import (
	"testing"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// TestCloseConnectionsTogglePersistsForShellReader 覆盖这一行的三件事：开关的格子、
// 偏好里的值、以及 Shell 在退出路径上实际读到的那个读数。三者必须同源——
// Shell 不去重读偏好文件（那会读到与界面不一致的旧值），只认 CloseConnectionsOnExit()。
func TestCloseConnectionsTogglePersistsForShellReader(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	if !v.CloseConnectionsOnExit() {
		t.Fatal("默认档应为开启")
	}
	if v.settings.CloseConnectionsOnExit == nil || !*v.settings.CloseConnectionsOnExit {
		t.Fatalf("NewView 后偏好里应有显式的开：%+v", v.settings.CloseConnectionsOnExit)
	}

	// 关：改格子 → 跑一次这一行的布局 → 前后值比对触发落盘。
	v.closeConnections.Value = false
	v.layoutCloseConnections(settingsTestContext(760), theme.New())
	if v.CloseConnectionsOnExit() {
		t.Fatal("格子已关掉，Shell 读到的仍是开")
	}
	if v.settings.CloseConnectionsOnExit == nil || *v.settings.CloseConnectionsOnExit {
		t.Fatalf("settings 里没记下这次关闭：%+v", v.settings.CloseConnectionsOnExit)
	}
	if got := config.LoadAppSettings().EffectiveCloseConnectionsOnExit(); got {
		t.Fatal("落盘后重新读回是开：显式关闭被默认值吃掉了")
	}

	// 再开回来：同一格子的双向路径。
	v.closeConnections.Value = true
	v.layoutCloseConnections(settingsTestContext(760), theme.New())
	if !v.CloseConnectionsOnExit() {
		t.Fatal("重新打开后格子读数没跟上")
	}
	if got := config.LoadAppSettings().EffectiveCloseConnectionsOnExit(); !got {
		t.Fatal("落盘后重新读回是关")
	}
}

// TestCloseConnectionsReflectsExternalChange 保证别的入口改了偏好之后，界面与 Shell
// 的读数一起回灌：applyRuntimeSettings 是从偏好回灌 UI 的唯一入口。
func TestCloseConnectionsReflectsExternalChange(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	v.settings.CloseConnectionsOnExit = config.BoolPtr(false)
	v.applyRuntimeSettings()

	if v.closeConnections.Value {
		t.Fatal("UI 格子还停在开")
	}
	if v.CloseConnectionsOnExit() {
		t.Fatal("Shell 读数还报开：退出时会照旧做一遍优雅关闭")
	}
}

// TestGeneralSettingsPageRendersCloseConnections 是这一页的冒烟闸门：新行必须真的
// 被排进「通用」页，而不只是存在一个没人调用的 layout 函数。
func TestGeneralSettingsPageRendersCloseConnections(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.selectSettingsNode(nodeCloseConnections)

	if got := selectedGroupTitle(nodeCloseConnections); got != "通用" {
		t.Fatalf("分组标题=%q，期望「通用」", got)
	}
	if got := selectedNodeTitle(nodeCloseConnections); got != "退出时关闭所有连接" {
		t.Fatalf("节点标题=%q", got)
	}
	dims := v.layoutGeneralSettings(settingsTestContext(760), theme.New())
	if dims.Size.X != 760 || dims.Size.Y <= 0 {
		t.Fatalf("通用页尺寸=%v，期望宽 760 且有高度", dims.Size)
	}
}
