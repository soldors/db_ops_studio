package settings

import (
	"fmt"
	"testing"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// TestMonitorIntervalOptionMapping 是档位表自身的闸门。最后两条专门钉「默认档必须在
// 档位表里」：档位值是手写字面量（照 queryRowLimitOptions），只改 config 的默认常量
// 不改表的话 monitorIntervalIndex 会一路落到第 0 档（100 毫秒＝最贵的一档），
// 这一条就是那次的红。
func TestMonitorIntervalOptionMapping(t *testing.T) {
	if len(monitorIntervalLabels()) != len(monitorIntervalOptions) {
		t.Fatalf("标签与档位数量不一致: %d vs %d", len(monitorIntervalLabels()), len(monitorIntervalOptions))
	}
	for _, o := range monitorIntervalOptions {
		if got := monitorIntervalValue(monitorIntervalIndex(o.value)); got != o.value {
			t.Fatalf("档位 %d 毫秒往返后变成 %d", o.value, got)
		}
	}
	// 配置文件被手改成列表外的值：回到默认档位，下拉和文件不各说各话。
	if got := monitorIntervalValue(monitorIntervalIndex(333)); got != config.DefaultMonitorIntervalMS {
		t.Fatalf("未知档位=%d，期望回落默认 %d", got, config.DefaultMonitorIntervalMS)
	}
	if got := monitorIntervalValue(-1); got != config.DefaultMonitorIntervalMS {
		t.Fatalf("越界下标=%d，期望默认 %d", got, config.DefaultMonitorIntervalMS)
	}
	if got := monitorIntervalValue(len(monitorIntervalOptions)); got != config.DefaultMonitorIntervalMS {
		t.Fatalf("越界上标=%d，期望默认 %d", got, config.DefaultMonitorIntervalMS)
	}
	if got := monitorIntervalOptions[monitorIntervalIndex(config.DefaultMonitorIntervalMS)].value; got != config.DefaultMonitorIntervalMS {
		t.Fatalf("默认档 %d 毫秒不在档位表里，回落到了 %d", config.DefaultMonitorIntervalMS, got)
	}
	// 最低档必须与 config 的下限同源：低于它的值 EffectiveMonitorIntervalMS 会拒绝，
	// 于是下拉选它、偏好里却是默认档，界面与文件当场分叉。
	if got := monitorIntervalOptions[0].value; got != config.MinMonitorIntervalMS {
		t.Fatalf("最低档=%d 毫秒，config.MinMonitorIntervalMS=%d，两者必须同值", got, config.MinMonitorIntervalMS)
	}
}

// TestMonitorIntervalLabelsMatchValues 钉住「标签上的数字 == 这一档的值」。
// 标签是逐行手写的，值改了标签没改，用户在下拉里看到的就是一个假档位——而假档位
// 正是 §6.16 这一项最忌讳的形态（选了「100 毫秒」结果拿到别的间隔）。
// 上面那条默认档闸门要求表里必须有 config 的默认值，这一条要求那一行的字也跟着对。
func TestMonitorIntervalLabelsMatchValues(t *testing.T) {
	for _, o := range monitorIntervalOptions {
		want := fmt.Sprintf("%d 毫秒", o.value)
		if o.value >= 1000 {
			if o.value%1000 != 0 {
				t.Fatalf("档位 %d 毫秒落在整秒档之间，标签写法没定义", o.value)
			}
			want = fmt.Sprintf("%d 秒", o.value/1000)
		}
		if o.label != want {
			t.Fatalf("档位 %d 毫秒的标签=%q，期望 %q", o.value, o.label, want)
		}
	}
}

// TestMonitorIntervalSelectPersistsAndNotifies 覆盖接线三件事：写进偏好、下发给两个
// 监控模块的回调、落盘后重新读回。注册回调时立即下发当前值那一段是「用户从没打开过
// 设置中心」这条路径的唯一证据。
func TestMonitorIntervalSelectPersistsAndNotifies(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	notified := -1
	v.SetMonitorIntervalChanged(func(ms int) { notified = ms })
	if notified != config.DefaultMonitorIntervalMS {
		t.Fatalf("注册回调时应立即下发当前值 %d，got %d", config.DefaultMonitorIntervalMS, notified)
	}

	v.monitorIntervalSelect.Selected = monitorIntervalIndex(2000)
	v.layoutMonitorInterval(settingsTestContext(760), theme.New())

	if v.settings.MonitorIntervalMS == nil || *v.settings.MonitorIntervalMS != 2000 {
		t.Fatalf("设置值=%v，期望显式 2000", v.settings.MonitorIntervalMS)
	}
	if notified != 2000 {
		t.Fatalf("下发给监控模块的值=%d，期望 2000", notified)
	}
	if got := config.LoadAppSettings().EffectiveMonitorIntervalMS(); got != 2000 {
		t.Fatalf("持久化后的值=%d，期望 2000", got)
	}
}

// TestMonitorIntervalSelectReflectsExternalChange 保证别的入口改了偏好之后下拉跟着回灌：
// applyRuntimeSettings 是从偏好回灌 UI 的唯一入口。
func TestMonitorIntervalSelectReflectsExternalChange(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	v.settings.MonitorIntervalMS = config.IntPtr(1000)
	v.applyRuntimeSettings()

	if got := v.monitorIntervalSelect.Selected; got != monitorIntervalIndex(1000) {
		t.Fatalf("下拉档位=%d，期望 %d", got, monitorIntervalIndex(1000))
	}
}

// TestDatabaseSettingsPageRendersMonitorInterval 是这一页的冒烟闸门：新行必须真的被排进
// 「数据库与查询」页，而不只是存在一个没人调用的 layout 函数。
func TestDatabaseSettingsPageRendersMonitorInterval(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.selectSettingsNode(nodeMonitorInterval)

	if got := selectedGroupTitle(nodeMonitorInterval); got != "数据库与查询" {
		t.Fatalf("分组标题=%q，期望「数据库与查询」", got)
	}
	if got := selectedNodeTitle(nodeMonitorInterval); got != "监控采集间隔" {
		t.Fatalf("节点标题=%q", got)
	}
	if got := selectedNodeHint(nodeMonitorInterval); got == "" {
		t.Fatal("面包屑副标题为空：这一格讲的是什么没人说")
	}
	before := v.layoutDatabaseSettings(settingsTestContext(760), theme.New())
	v.monitorIntervalSelect.Selected = monitorIntervalIndex(5000)
	after := v.layoutDatabaseSettings(settingsTestContext(760), theme.New())
	if before.Size.X != 760 || before.Size.Y <= 0 {
		t.Fatalf("数据库页尺寸=%v，期望宽 760 且有高度", before.Size)
	}
	// 两页高度相等只能说明这一行一直在占位；真正要钉的是「改了它就落盘」——
	// 少排一次 layoutMonitorInterval 的话这一格看得见、点不动。
	if got := *v.settings.MonitorIntervalMS; got != 5000 {
		t.Fatalf("整页布局没走这一行的落盘路径，偏好里还是 %d", got)
	}
	if after.Size.Y < before.Size.Y {
		t.Fatalf("换了档位反而变矮：%v → %v", before.Size, after.Size)
	}
}
