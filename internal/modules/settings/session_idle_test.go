package settings

import (
	"fmt"
	"testing"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// 本文件是设置项「页签保持连接」（§6.20 第 1 项的会话模式）在设置侧的闸门。
// 形状照 query_timeout_test.go：档位表自身、标签与档位一致、落盘＋下发、从偏好回灌 UI、
// 整页排版真的走这一行的落盘路径。树里那一行不在这里，见 query_timeout_test.go 的
// TestDatabaseGroupLeavesAllHaveTreeRows（本项已经把它那一节加进那份清单）。
// 会话侧「档位跟着点击快照、不没收正在用的连接」不在这里，见 sql_query/session_test.go。

// TestSessionIdleOptionMapping 钉档位表自身。最后两条是这一格特有的：
// 表里引用默认常量会让「默认档必须在表里」变恒绿废话，所以 600 是字面量；
// 而「不保持」这一档的存在本身就是这一项的出口（按会话计许可的实例要能一句话关掉它），
// 它必须与 config.SessionIdleOff 同值，否则下拉里的「不保持」写进文件的是一个没人认的数。
func TestSessionIdleOptionMapping(t *testing.T) {
	if len(sessionIdleLabels()) != len(sessionIdleOptions) {
		t.Fatalf("标签与档位数量不一致: %d vs %d", len(sessionIdleLabels()), len(sessionIdleOptions))
	}
	for i, o := range sessionIdleOptions {
		if got := sessionIdleValue(sessionIdleIndex(o.value)); got != o.value {
			t.Fatalf("档位 %d 秒往返后变成 %d", o.value, got)
		}
		if i > 0 && sessionIdleOptions[i-1].value >= o.value {
			t.Fatalf("档位表第 %d 行不再递增：%d 在 %d 之后", i, sessionIdleOptions[i-1].value, o.value)
		}
	}
	if got := sessionIdleValue(sessionIdleIndex(4321)); got != config.DefaultSessionIdleSec {
		t.Fatalf("未知档位=%d，期望回落默认 %d", got, config.DefaultSessionIdleSec)
	}
	if got := sessionIdleValue(-1); got != config.DefaultSessionIdleSec {
		t.Fatalf("越界下标=%d，期望默认 %d", got, config.DefaultSessionIdleSec)
	}
	if got := sessionIdleValue(len(sessionIdleOptions)); got != config.DefaultSessionIdleSec {
		t.Fatalf("越界上标=%d，期望默认 %d", got, config.DefaultSessionIdleSec)
	}
	if got := sessionIdleOptions[sessionIdleIndex(config.DefaultSessionIdleSec)].value; got != config.DefaultSessionIdleSec {
		t.Fatalf("默认档 %d 秒不在档位表里，回落到了 %d", config.DefaultSessionIdleSec, got)
	}
	if got := sessionIdleIndex(config.SessionIdleOff); got != 0 || sessionIdleOptions[got].value != config.SessionIdleOff {
		t.Fatalf("档位表里没有「不保持」这一档（下标 %d）", got)
	}
	// 上界：再长就等于挂着不放，与这一项要控的东西相反。
	if last := sessionIdleOptions[len(sessionIdleOptions)-1].value; last != 3600 {
		t.Fatalf("最长一档是 %d 秒，期望上界 1 小时", last)
	}
}

// TestSessionIdleLabelsMatchValues 钉住「标签上的数字 == 这一档的值」。
// 标签逐行手写，值改了标签没改，用户看到的就是一个假档位——而这一档的含义是
// "我的临时表还能活多久"，假档位的后果是用户按屏幕上的数去判断手上那条连接。
func TestSessionIdleLabelsMatchValues(t *testing.T) {
	for _, o := range sessionIdleOptions {
		var want string
		switch {
		case o.value == config.SessionIdleOff:
			want = "不保持"
		case o.value >= 3600 && o.value%3600 == 0:
			want = fmt.Sprintf("%d 小时", o.value/3600)
		default:
			want = fmt.Sprintf("%d 分钟", o.value/60)
		}
		if o.label != want {
			t.Fatalf("档位 %d 秒的标签=%q，期望 %q", o.value, o.label, want)
		}
	}
}

// TestSessionIdleSelectPersistsAndNotifies 覆盖接线三件事：写进偏好、下发给查询模块的回调、
// 落盘后重新读回。注册回调时立即下发当前值那一段是「用户从没打开过设置中心」这条路径的
// 唯一证据——少了它，查询模块起手就是 0＝「不保持」，这一项的全部好处静默失效。
func TestSessionIdleSelectPersistsAndNotifies(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	notified := -1
	v.SetSessionIdleChanged(func(sec int) { notified = sec })
	if notified != config.DefaultSessionIdleSec {
		t.Fatalf("注册回调时应立即下发当前值 %d，got %d", config.DefaultSessionIdleSec, notified)
	}

	v.sessionIdleSelect.Selected = sessionIdleIndex(300)
	v.layoutSessionIdle(settingsTestContext(760), theme.New())
	if v.settings.SessionIdleSec == nil || *v.settings.SessionIdleSec != 300 {
		t.Fatalf("设置值=%v，期望显式 300", v.settings.SessionIdleSec)
	}
	if notified != 300 {
		t.Fatalf("下发给查询模块的值=%d，期望 300", notified)
	}
	if got := config.LoadAppSettings().EffectiveSessionIdleSec(); got != 300 {
		t.Fatalf("持久化后的值=%d，期望 300", got)
	}

	// 「不保持」是这一格最有后果的一档：必须落成显式的 0，不能被默认值吃掉。
	v.sessionIdleSelect.Selected = sessionIdleIndex(config.SessionIdleOff)
	v.layoutSessionIdle(settingsTestContext(760), theme.New())
	if v.settings.SessionIdleSec == nil || *v.settings.SessionIdleSec != config.SessionIdleOff {
		t.Fatalf("设置值=%v，期望显式 0", v.settings.SessionIdleSec)
	}
	if notified != config.SessionIdleOff {
		t.Fatalf("下发给查询模块的值=%d，期望 0（不保持）", notified)
	}
	if got := config.LoadAppSettings().EffectiveSessionIdleSec(); got != config.SessionIdleOff {
		t.Fatalf("持久化后的值=%d，期望 0（不保持）", got)
	}
}

// TestSessionIdleSelectReflectsExternalChange 保证别的入口改了偏好之后下拉跟着回灌：
// applyRuntimeSettings 是从偏好回灌 UI 的唯一入口。
func TestSessionIdleSelectReflectsExternalChange(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	v.settings.SessionIdleSec = config.IntPtr(1800)
	v.applyRuntimeSettings()

	if got := v.sessionIdleSelect.Selected; got != sessionIdleIndex(1800) {
		t.Fatalf("下拉档位=%d，期望 %d", got, sessionIdleIndex(1800))
	}
}

// TestDatabaseSettingsPageRendersSessionIdle 是这一行的落位闸门：新行必须真的被排进
// 「数据库与查询」页，而不只是存在一个没人调用的 layout 函数。
func TestDatabaseSettingsPageRendersSessionIdle(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.selectSettingsNode(nodeSessionIdle)

	if got := selectedGroupTitle(nodeSessionIdle); got != "数据库与查询" {
		t.Fatalf("分组标题=%q，期望「数据库与查询」", got)
	}
	if got := selectedNodeTitle(nodeSessionIdle); got != "页签保持连接" {
		t.Fatalf("节点标题=%q", got)
	}
	if got := selectedNodeHint(nodeSessionIdle); got == "" {
		t.Fatal("面包屑副标题为空：这一格讲的是什么没人说")
	}
	before := v.layoutDatabaseSettings(settingsTestContext(760), theme.New())
	v.sessionIdleSelect.Selected = sessionIdleIndex(1800)
	after := v.layoutDatabaseSettings(settingsTestContext(760), theme.New())
	if before.Size.X != 760 || before.Size.Y <= 0 {
		t.Fatalf("数据库页尺寸=%v，期望宽 760 且有高度", before.Size)
	}
	// 两页高度相等只说明这一行一直在占位；真正要钉的是「改了它就落盘」——
	// 少排一次 layoutSessionIdle 的话这一格看得见、点不动。
	if got := *v.settings.SessionIdleSec; got != 1800 {
		t.Fatalf("整页布局没走这一行的落盘路径，偏好里还是 %d", got)
	}
	if after.Size.Y < before.Size.Y {
		t.Fatalf("换了档位反而变矮：%v → %v", before.Size, after.Size)
	}
}
