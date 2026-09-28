package settings

import (
	"os"
	"strings"
	"testing"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// §6.25「对象树每次加载」的闸门：与「默认行数上限」那一族同形（写偏好、推给查询模块、
// 回灌下拉），外加两条这一项独有的口径——默认档是「全部」，以及**改档要把"只装了一页"
// 的分类退回未加载**（后一条在 sql_query 侧，见那边那条闸门）。

// TestSchemaPageLimitSelectPersistsAndNotifies：选「200 条」要写进偏好并推给模块；
// 选「全部」要落成**显式的 0**（不是被默认值吃掉，也不是"没设置过"）。
func TestSchemaPageLimitSelectPersistsAndNotifies(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	notified := -1
	v.SetSchemaPageLimitChanged(func(limit int) { notified = limit })
	if notified != config.DefaultSchemaPageLimit {
		t.Fatalf("注册回调时应立即下发默认值 %d，got %d", config.DefaultSchemaPageLimit, notified)
	}
	// 默认档就是「全部」——这是这一项的用户口径（原话：默认是查全部）。
	if config.DefaultSchemaPageLimit != config.SchemaPageLimitUnlimited {
		t.Fatalf("默认档 = %d，期望全部（0）", config.DefaultSchemaPageLimit)
	}

	v.schemaPageSelect.Selected = schemaPageLimitIndex(200)
	v.layoutSchemaPageLimit(settingsTestContext(760), theme.New())

	if v.settings.SchemaPageLimit == nil || *v.settings.SchemaPageLimit != 200 {
		t.Fatalf("设置值=%v，期望 200", v.settings.SchemaPageLimit)
	}
	if notified != 200 {
		t.Fatalf("下发给 SQL 查询模块的值=%d，期望 200", notified)
	}
	if got := config.LoadAppSettings().EffectiveSchemaPageLimit(); got != 200 {
		t.Fatalf("持久化后的值=%d，期望 200", got)
	}

	// 再选回「全部」：必须落成显式 0，而不是留着一个 200。
	v.schemaPageSelect.Selected = schemaPageLimitIndex(config.SchemaPageLimitUnlimited)
	v.layoutSchemaPageLimit(settingsTestContext(760), theme.New())
	if v.settings.SchemaPageLimit == nil || *v.settings.SchemaPageLimit != config.SchemaPageLimitUnlimited {
		t.Fatalf("设置值=%v，期望显式 0", v.settings.SchemaPageLimit)
	}
	if notified != config.SchemaPageLimitUnlimited {
		t.Fatalf("下发的值=%d，期望 0", notified)
	}
	if got := config.LoadAppSettings().EffectiveSchemaPageLimit(); got != config.SchemaPageLimitUnlimited {
		t.Fatalf("持久化后的值=%d，期望 0（全部）", got)
	}
}

// TestSchemaPageLimitSelectReflectsExternalChange：程序内部改设置后下拉不能停在旧档位
// （applyRuntimeSettings 是从偏好回灌 UI 的唯一入口）。
func TestSchemaPageLimitSelectReflectsExternalChange(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	v.settings.SchemaPageLimit = config.IntPtr(500)
	v.applyRuntimeSettings()
	if got := v.schemaPageSelect.Selected; got != schemaPageLimitIndex(500) {
		t.Fatalf("下拉档位=%d，期望 %d", got, schemaPageLimitIndex(500))
	}
}

// TestSchemaPageLimitOptionMapping：档位表与标签一一对应、往返不掉值、越界回默认档。
func TestSchemaPageLimitOptionMapping(t *testing.T) {
	if len(schemaPageLimitLabels()) != len(schemaPageLimitOptions) {
		t.Fatalf("标签与档位数量不一致: %d vs %d", len(schemaPageLimitLabels()), len(schemaPageLimitOptions))
	}
	if schemaPageLimitLabels()[0] != "全部" {
		t.Fatalf("第一档标签=%q，期望「全部」", schemaPageLimitLabels()[0])
	}
	for _, option := range schemaPageLimitOptions {
		if got := schemaPageLimitValue(schemaPageLimitIndex(option.value)); got != option.value {
			t.Fatalf("档位 %d 往返后变成 %d", option.value, got)
		}
	}
	// 列表外的历史值要回落到默认档位（全部），而不是把下拉指到不存在的行。
	if got := schemaPageLimitValue(schemaPageLimitIndex(4321)); got != config.DefaultSchemaPageLimit {
		t.Fatalf("未知档位=%d，期望回落到默认 %d", got, config.DefaultSchemaPageLimit)
	}
	if got := schemaPageLimitValue(-1); got != config.DefaultSchemaPageLimit {
		t.Fatalf("越界下标=%d，期望默认 %d", got, config.DefaultSchemaPageLimit)
	}
}

// TestSchemaPageLimitWiredIntoShell 是这条链路的**接线闸门**：设置页的回调必须被
// Shell 接到 SQL 查询模块上，否则设置改了什么也不会发生（那一格离线验不到端到端，
// 因为中间隔着窗口装配）。
func TestSchemaPageLimitWiredIntoShell(t *testing.T) {
	raw, err := os.ReadFile("../../ui/layout/shell.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "settingsView.SetSchemaPageLimitChanged(queryView.SetSchemaPageLimit)") {
		t.Error("Shell 没把「对象树每次加载」接到 SQL 查询模块：设置项将不会生效")
	}
}
