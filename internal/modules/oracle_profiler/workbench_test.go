package oracle_profiler

import (
	"testing"

	"db_ops_studio/internal/config"
)

// TestUseProfileMovesTheInstanceDropdown 守工作台「卡上点跟踪」带过去的那半口气。
// 这里比 SQL 跟踪多一层：本模块的下拉不靠 profileName 字段回读，Current() 直接读
// Options[Selected]，所以 UseProfile 必须两个一起写，只写一个就等于没写。
func TestUseProfileMovesTheInstanceDropdown(t *testing.T) {
	before := config.LoadProfiles()
	t.Cleanup(func() { config.SetProfiles(before) })
	config.SetProfiles([]config.ConnectionProfile{
		{ID: "o1", Name: "Oracle-账务", Type: config.ProfileOracle},
		{ID: "o2", Name: "Oracle-报表", Type: config.ProfileOracle},
		{ID: "m1", Name: "核心账务库", Type: config.ProfileMSSQL},
	})

	v := NewView()
	if !v.UseProfile("Oracle-报表") {
		t.Fatal("列表里明明有的名字被拒了")
	}
	if got := v.ProfileName(); got != "Oracle-报表" {
		t.Fatalf("本帧下拉显示 %q，期望 Oracle-报表", got)
	}
	// 下一帧 syncProfiles 会拿 Current() 去新列表里对；对不上就退回第一台，
	// 于是「跳过来带了上下文」这件事只活了一帧。
	v.syncProfiles()
	if got := v.ProfileName(); got != "Oracle-报表" {
		t.Fatalf("走一帧之后下拉显示 %q，期望还是 Oracle-报表", got)
	}
	if v.Instance.Selected != 1 {
		t.Fatalf("下拉停在第 %d 项，期望 1", v.Instance.Selected)
	}

	if v.UseProfile("核心账务库") {
		t.Fatal("跨引擎的同名资产被 TNS 跟踪接了")
	}
	if v.UseProfile("没有这实例") {
		t.Fatal("不存在的名字被判成有效目标")
	}
	if v.UseProfile("") {
		t.Fatal("空名字被判成有效目标")
	}
	if got := v.ProfileName(); got != "Oracle-报表" {
		t.Fatalf("三次拒绝之后选择变成了 %q", got)
	}
}
