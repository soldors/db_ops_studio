package settings

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// 本文件是设置项「执行超时」（§6.20 第 2 项后半）在设置侧的闸门。
// 形状照 monitor_interval_test.go：档位表自身、标签与档位一致、落盘＋下发、
// 从偏好回灌 UI、以及整页排版真的走这一行的落盘路径。
// 执行侧「超时落在自己的等待上」那一条不在这里，见 sql_query/query_timeout_test.go。

// TestQueryTimeoutOptionMapping 钉档位表自身的四件事，最后两条专门盯「默认档必须在表里」
// 与「不超时档必须与 config 的同值」：档位值是手写字面量（60 那一档刻意不写常量），
// 只改 config 的默认常量不改表的话，queryTimeoutIndex 会一路落到第 0 档——
// 而第 0 档在这里恰好是「不超时」，也就是把默认保险改成了「把保险关掉」。
func TestQueryTimeoutOptionMapping(t *testing.T) {
	if len(queryTimeoutLabels()) != len(queryTimeoutOptions) {
		t.Fatalf("标签与档位数量不一致: %d vs %d", len(queryTimeoutLabels()), len(queryTimeoutOptions))
	}
	for i, o := range queryTimeoutOptions {
		if got := queryTimeoutValue(queryTimeoutIndex(o.value)); got != o.value {
			t.Fatalf("档位 %d 秒往返后变成 %d", o.value, got)
		}
		if i > 0 && queryTimeoutOptions[i-1].value >= o.value {
			t.Fatalf("档位表第 %d 行不再递增：%d 在 %d 之后", i, queryTimeoutOptions[i-1].value, o.value)
		}
	}
	// 配置文件被手改成列表外的值：回到默认档位，下拉和文件不各说各话。
	if got := queryTimeoutValue(queryTimeoutIndex(4321)); got != config.DefaultQueryTimeoutSec {
		t.Fatalf("未知档位=%d，期望回落默认 %d", got, config.DefaultQueryTimeoutSec)
	}
	if got := queryTimeoutValue(-1); got != config.DefaultQueryTimeoutSec {
		t.Fatalf("越界下标=%d，期望默认 %d", got, config.DefaultQueryTimeoutSec)
	}
	if got := queryTimeoutValue(len(queryTimeoutOptions)); got != config.DefaultQueryTimeoutSec {
		t.Fatalf("越界上标=%d，期望默认 %d", got, config.DefaultQueryTimeoutSec)
	}
	if got := queryTimeoutOptions[queryTimeoutIndex(config.DefaultQueryTimeoutSec)].value; got != config.DefaultQueryTimeoutSec {
		t.Fatalf("默认档 %d 秒不在档位表里，回落到了 %d", config.DefaultQueryTimeoutSec, got)
	}
	// 「不超时」这一档必须存在，且必须与 config 的显式取值同值：
	// EffectiveQueryTimeoutSec 只把 nil 与负数当「回落默认」，0 要能原样从下拉写回。
	if got := queryTimeoutIndex(config.QueryTimeoutUnlimited); got != 0 || queryTimeoutOptions[got].value != config.QueryTimeoutUnlimited {
		t.Fatalf("档位表里没有「不超时」这一档（下标 %d）", got)
	}
}

// TestQueryTimeoutLabelsMatchValues 钉住「标签上的数字 == 这一档的值」。
// 标签是逐行手写的，值改了标签没改，用户在下拉里看到的就是一个假档位；
// 而这一格恰好有一条「关掉保险」的档位，假档位的后果是保险状态与屏幕上写的不符。
func TestQueryTimeoutLabelsMatchValues(t *testing.T) {
	for _, o := range queryTimeoutOptions {
		var want string
		switch {
		case o.value == config.QueryTimeoutUnlimited:
			want = "不超时"
		case o.value > 60 && o.value%60 == 0:
			want = fmt.Sprintf("%d 分钟", o.value/60)
		default:
			want = fmt.Sprintf("%d 秒", o.value)
		}
		if o.label != want {
			t.Fatalf("档位 %d 秒的标签=%q，期望 %q", o.value, o.label, want)
		}
	}
}

// TestQueryTimeoutSelectPersistsAndNotifies 覆盖接线三件事：写进偏好、下发给查询模块的
// 回调、落盘后重新读回。注册回调时立即下发当前值那一段是「用户从没打开过设置中心」
// 这条路径的唯一证据。
func TestQueryTimeoutSelectPersistsAndNotifies(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	notified := -1
	v.SetQueryTimeoutChanged(func(sec int) { notified = sec })
	if notified != config.DefaultQueryTimeoutSec {
		t.Fatalf("注册回调时应立即下发当前值 %d，got %d", config.DefaultQueryTimeoutSec, notified)
	}

	v.queryTimeoutSelect.Selected = queryTimeoutIndex(30)
	v.layoutQueryTimeout(settingsTestContext(760), theme.New())
	if v.settings.QueryTimeoutSec == nil || *v.settings.QueryTimeoutSec != 30 {
		t.Fatalf("设置值=%v，期望显式 30", v.settings.QueryTimeoutSec)
	}
	if notified != 30 {
		t.Fatalf("下发给查询模块的值=%d，期望 30", notified)
	}
	if got := config.LoadAppSettings().EffectiveQueryTimeoutSec(); got != 30 {
		t.Fatalf("持久化后的值=%d，期望 30", got)
	}

	// 「不超时」是这一格最有后果的一档：必须落成显式的 0，不能被默认值吃掉。
	v.queryTimeoutSelect.Selected = queryTimeoutIndex(config.QueryTimeoutUnlimited)
	v.layoutQueryTimeout(settingsTestContext(760), theme.New())
	if v.settings.QueryTimeoutSec == nil || *v.settings.QueryTimeoutSec != config.QueryTimeoutUnlimited {
		t.Fatalf("设置值=%v，期望显式 0", v.settings.QueryTimeoutSec)
	}
	if notified != config.QueryTimeoutUnlimited {
		t.Fatalf("下发给查询模块的值=%d，期望 0（不超时）", notified)
	}
	if got := config.LoadAppSettings().EffectiveQueryTimeoutSec(); got != config.QueryTimeoutUnlimited {
		t.Fatalf("持久化后的值=%d，期望 0（不超时）", got)
	}
}

// TestQueryTimeoutSelectReflectsExternalChange 保证别的入口改了偏好之后下拉跟着回灌：
// applyRuntimeSettings 是从偏好回灌 UI 的唯一入口。
func TestQueryTimeoutSelectReflectsExternalChange(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	v.settings.QueryTimeoutSec = config.IntPtr(300)
	v.applyRuntimeSettings()

	if got := v.queryTimeoutSelect.Selected; got != queryTimeoutIndex(300) {
		t.Fatalf("下拉档位=%d，期望 %d", got, queryTimeoutIndex(300))
	}
}

// TestDatabaseSettingsPageRendersQueryTimeout 是这一行的落位闸门：新行必须真的被排进
// 「数据库与查询」页，而不只是存在一个没人调用的 layout 函数。
func TestDatabaseSettingsPageRendersQueryTimeout(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.selectSettingsNode(nodeQueryTimeout)

	if got := selectedGroupTitle(nodeQueryTimeout); got != "数据库与查询" {
		t.Fatalf("分组标题=%q，期望「数据库与查询」", got)
	}
	if got := selectedNodeTitle(nodeQueryTimeout); got != "执行超时" {
		t.Fatalf("节点标题=%q", got)
	}
	if got := selectedNodeHint(nodeQueryTimeout); got == "" {
		t.Fatal("面包屑副标题为空：这一格讲的是什么没人说")
	}
	before := v.layoutDatabaseSettings(settingsTestContext(760), theme.New())
	v.queryTimeoutSelect.Selected = queryTimeoutIndex(900)
	after := v.layoutDatabaseSettings(settingsTestContext(760), theme.New())
	if before.Size.X != 760 || before.Size.Y <= 0 {
		t.Fatalf("数据库页尺寸=%v，期望宽 760 且有高度", before.Size)
	}
	// 两页高度相等只说明这一行一直在占位；真正要钉的是「改了它就落盘」——
	// 少排一次 layoutQueryTimeout 的话这一格看得见、点不动。
	if got := *v.settings.QueryTimeoutSec; got != 900 {
		t.Fatalf("整页布局没走这一行的落盘路径，偏好里还是 %d", got)
	}
	if after.Size.Y < before.Size.Y {
		t.Fatalf("换了档位反而变矮：%v → %v", before.Size, after.Size)
	}
}

// TestDatabaseGroupLeavesAllHaveTreeRows 钉的是**树里那一行本身**，不是详情页。
//
// 为什么要单独一条：详情页的分组标题、节点标题与面包屑都来自 groupOfNode /
// selectedNodeTitle / selectedNodeHint 这三个 switch，把 `layoutTreeLeaf` 那一行从树里删掉
// **一个字都不会变**——既有闸门（含上面这条）因此在 S6 变异下实测全绿。症状是"这一格在
// 设置树上根本找不到，只有从别的节点切过去才看得见"，而它恰好是用户唯一的入口。
//
// 四条叶子一起钉：这是本组设置共有的覆盖面空洞（熔断行数与监控采集间隔在先，
// 「页签保持连接」加进来时补上了第四条），不是本批新造的。判据用源码扫描而不是渲染扫描，
// 因为这个包没有跨帧点击夹具；代价是它认的是字面写法，改调用签名会红在这里（红得明白，不是恒绿）。
func TestDatabaseGroupLeavesAllHaveTreeRows(t *testing.T) {
	src, err := os.ReadFile("global_settings.go")
	if err != nil {
		t.Fatalf("读 global_settings.go: %v", err)
	}
	text := string(src)
	dbGroup := strings.Index(text, "layoutTreeGroup(gtx, th, nodeDatabase,")
	nextGroup := strings.Index(text, "layoutTreeGroup(gtx, th, nodeGeneral,")
	if dbGroup < 0 || nextGroup < 0 || nextGroup < dbGroup {
		t.Fatalf("找不到数据库组的区间: 数据库=%d 通用=%d", dbGroup, nextGroup)
	}
	for _, leaf := range []string{"nodeRowLimit", "nodeMonitorInterval", "nodeQueryTimeout", "nodeSessionIdle"} {
		row := "layoutTreeLeaf(gtx, th, " + leaf + ")"
		if n := strings.Count(text, row); n != 1 {
			t.Fatalf("%s 在树里排了 %d 行，期望恰好 1 行（0 行的症状是这一格在树上不存在，而标题与面包屑照样绿）", leaf, n)
		}
		if at := strings.Index(text, row); at < dbGroup || at > nextGroup {
			t.Fatalf("%s 那一行不在「数据库与查询」组的区间内（行=%d，组=%d..%d）", leaf, at, dbGroup, nextGroup)
		}
	}
}
