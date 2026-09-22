package settings

import (
	"image"
	"testing"

	layout "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

func settingsTestContext(width int) layout.Context {
	return layout.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(width, 80)),
	}
}

// TestQueryRowLimitSelectPersistsAndNotifies 覆盖设置项的三件事：写进偏好、
// 推给查询模块、以及「不限」这一档必须落成显式的 0 而不是被默认值吃掉。
func TestQueryRowLimitSelectPersistsAndNotifies(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	notified := -1
	v.SetQueryRowLimitChanged(func(limit int) { notified = limit })
	if notified != config.DefaultQueryRowLimit {
		t.Fatalf("注册回调时应立即下发当前值 %d，got %d", config.DefaultQueryRowLimit, notified)
	}

	v.rowLimitSelect.Selected = rowLimitIndex(config.QueryRowLimitUnlimited)
	v.layoutQueryRowLimit(settingsTestContext(760), theme.New())

	if v.settings.QueryRowLimit == nil || *v.settings.QueryRowLimit != config.QueryRowLimitUnlimited {
		t.Fatalf("设置值=%v，期望显式 0", v.settings.QueryRowLimit)
	}
	if notified != config.QueryRowLimitUnlimited {
		t.Fatalf("下发给查询模块的值=%d，期望 0", notified)
	}
	if got := config.LoadAppSettings().EffectiveQueryRowLimit(); got != config.QueryRowLimitUnlimited {
		t.Fatalf("持久化后的值=%d，期望 0（不限）", got)
	}
}

// TestQueryRowLimitSelectReflectsExternalChange 保证程序内部改设置后下拉不会
// 停在旧档位：applyRuntimeSettings 是从偏好回灌 UI 的唯一入口。
func TestQueryRowLimitSelectReflectsExternalChange(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	v.settings.QueryRowLimit = config.IntPtr(500)
	v.applyRuntimeSettings()

	if got := v.rowLimitSelect.Selected; got != rowLimitIndex(500) {
		t.Fatalf("下拉档位=%d，期望 %d", got, rowLimitIndex(500))
	}
}

// TestDatabaseSettingsPageRendersRowLimit 是给新页兜底的冒烟闸门：
// 设置项的联动都依赖这一页能被完整布局（下拉未初始化时也要安全返回）。
func TestDatabaseSettingsPageRendersRowLimit(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.selectSettingsNode(nodeRowLimit)

	if got := selectedGroupTitle(nodeRowLimit); got != "数据库与查询" {
		t.Fatalf("分组标题=%q", got)
	}
	dims := v.layoutDatabaseSettings(settingsTestContext(760), theme.New())
	if dims.Size.X != 760 || dims.Size.Y <= 0 {
		t.Fatalf("数据库与查询页尺寸=%v，期望宽 760 且有高度", dims.Size)
	}
}

func TestRowLimitOptionMapping(t *testing.T) {
	if len(queryRowLimitLabels()) != len(queryRowLimitOptions) {
		t.Fatalf("标签与档位数量不一致: %d vs %d", len(queryRowLimitLabels()), len(queryRowLimitOptions))
	}
	for _, value := range queryRowLimitOptions {
		if got := rowLimitValue(rowLimitIndex(value.value)); got != value.value {
			t.Fatalf("档位 %d 往返后变成 %d", value.value, got)
		}
	}
	// 列表外的历史值要回落到默认档位，而不是把下拉指到一个不存在的行。
	if got := rowLimitValue(rowLimitIndex(4321)); got != config.DefaultQueryRowLimit {
		t.Fatalf("未知档位=%d，期望回落到默认 %d", got, config.DefaultQueryRowLimit)
	}
	if got := rowLimitValue(-1); got != config.DefaultQueryRowLimit {
		t.Fatalf("越界下标=%d，期望默认 %d", got, config.DefaultQueryRowLimit)
	}
}
