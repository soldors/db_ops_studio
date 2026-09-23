package mssql_profiler

import (
	"testing"

	"db_ops_studio/internal/config"
)

// withProfiles 把全局 Profile 缓存换成一份可控列表。config.SetProfiles 是进程级
// 的，所以用完必须还原：同包其它测试虽然不读它，但闸门是整包跑的，脏缓存会一路传染。
func withProfiles(t *testing.T, profiles ...config.ConnectionProfile) {
	t.Helper()
	before := config.LoadProfiles()
	t.Cleanup(func() { config.SetProfiles(before) })
	config.SetProfiles(profiles)
}

// TestUseProfileMovesTheInstanceDropdown 守工作台「卡上点跟踪」带过去的那半口气：
// 光切页签不算数，下拉要真的停在用户点的那台资产上，否则下一帧 syncProfiles 会
// 拿着旧名字重新去匹配，跳过去看到的还是上一台。
func TestUseProfileMovesTheInstanceDropdown(t *testing.T) {
	withProfiles(t,
		config.ConnectionProfile{ID: "m1", Name: "核心账务库", Type: config.ProfileMSSQL},
		config.ConnectionProfile{ID: "m2", Name: "归档库", Type: config.ProfileMSSQL},
		config.ConnectionProfile{ID: "o1", Name: "Oracle-账务", Type: config.ProfileOracle},
	)
	v := NewView()
	if !v.UseProfile("归档库") {
		t.Fatal("列表里明明有的名字被拒了")
	}
	if v.ProfileName() != "归档库" {
		t.Fatalf("ProfileName = %q", v.ProfileName())
	}
	// 下拉的 Selected 由下一帧的 syncProfiles 对齐；不对齐就是「状态切了、界面没切」。
	v.syncProfiles()
	if got := v.Instance.Current(); got != "归档库" {
		t.Fatalf("走一帧之后下拉显示 %q，期望 归档库", got)
	}
	if v.Instance.Selected != 1 {
		t.Fatalf("下拉停在第 %d 项，期望 1", v.Instance.Selected)
	}
}

// TestUseProfileRefusesWhatItMustNotTouch 是同一件事的反面：三种「不该动」的情况
// 都得原样退回 false，并把用户原本选中的那台留在原地。
func TestUseProfileRefusesWhatItMustNotTouch(t *testing.T) {
	withProfiles(t,
		config.ConnectionProfile{ID: "m1", Name: "核心账务库", Type: config.ProfileMSSQL},
		config.ConnectionProfile{ID: "o1", Name: "Oracle-账务", Type: config.ProfileOracle},
	)
	v := NewView()
	if !v.UseProfile("核心账务库") {
		t.Fatal("初始绑定失败")
	}
	// 空串是看板级按钮的「只切模块」，它不该把已有选择顶成第一台。
	if v.UseProfile("") {
		t.Fatal("空名字被判成有效目标")
	}
	// 别的引擎的同名资产不算：拨过去是一台 SQL Server 下拉里的 Oracle。
	if v.UseProfile("Oracle-账务") {
		t.Fatal("跨引擎的同名资产被 SQL 跟踪接了")
	}
	if v.UseProfile("没有这台") {
		t.Fatal("不存在的名字被判成有效目标")
	}
	if got := v.ProfileName(); got != "核心账务库" {
		t.Fatalf("三次拒绝之后绑定变成了 %q", got)
	}
}
