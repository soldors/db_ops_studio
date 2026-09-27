package settings

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

// 设置中心是 app_config.enc 的唯一写入口。这组用例守的是一条不可回滚的路径：
// 启动时没读出来的凭据，被随后任何一次「保存」当成空配置写回去，磁盘上那份
// 仍完好的密文就永久没了——数据库口令、SSH 私钥口令、API token 一起走。
//
// 为什么用真文件而不是桩：缺陷恰恰出在「Load 失败后 store 依然可用」，只有让
// Save 真的能落盘，断言「文件字节没变」才不是空转。

// corruptProfileFile 把 APPDATA 指到一个临时目录，并留下一份无法解密的
// app_config.enc，返回它的原始字节。模拟的是密文/主密钥失配或被截断的历史文件。
func corruptProfileFile(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	// 先跑一次 NewView 让主密钥自然生成，再写坏密文，坏得才真实。
	if _, err := config.LoadOrCreateMasterKey(); err != nil {
		t.Fatalf("生成主密钥: %v", err)
	}
	bogus := bytes.Repeat([]byte{0xA5}, 64)
	path := filepath.Join(dir, "DBOpsStudio2026", "app_config.enc")
	if err := os.WriteFile(path, bogus, 0o600); err != nil {
		t.Fatalf("写入坏密文: %v", err)
	}
	return bogus
}

func readEncFile(t *testing.T) []byte {
	t.Helper()
	dir, err := config.AppDataDir()
	if err != nil {
		t.Fatalf("AppDataDir: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "app_config.enc"))
	if err != nil {
		t.Fatalf("读取 app_config.enc: %v", err)
	}
	return raw
}

// TestFailedProfileLoadBlocksEncryptedWrite 读取失败后 persist 必须拒绝落盘，
// 磁盘上那份没能解开的密文要一个字节都不少。
func TestFailedProfileLoadBlocksEncryptedWrite(t *testing.T) {
	before := corruptProfileFile(t)

	v := NewView()
	if v.profilesErr == "" {
		t.Fatal("app_config.enc 解不开，initStore 却没记下读取失败")
	}
	if len(v.profiles) != 0 {
		t.Fatalf("读取失败后 profiles = %+v，应为空", v.profiles)
	}

	// 用户在设置中心点「保存」——这就是原来把凭据洗掉的那一下。
	if v.persist() {
		t.Fatal("读取失败时 persist 仍报告落盘成功")
	}
	if after := readEncFile(t); !bytes.Equal(after, before) {
		t.Fatalf("读取失败后仍覆写了 app_config.enc：原 %d 字节变成 %d 字节，磁盘上的凭据已被空配置盖掉",
			len(before), len(after))
	}
	if !strings.Contains(v.status, "拒绝保存") {
		t.Fatalf("状态栏 = %q，未告知已拒绝写入", v.status)
	}

	// 删除路径同样不能绕过闸门：performDelete 也走 persist。
	v.profiles = nil
	if v.persist() {
		t.Fatal("删除路径上的 persist 仍报告落盘成功")
	}
	if after := readEncFile(t); !bytes.Equal(after, before) {
		t.Fatalf("删除动作覆写了 app_config.enc（%d → %d 字节）", len(before), len(after))
	}
}

// TestStartupConfigErrorStaysVisible NewView 在 initStore 之后还会 switchCategory，
// 而后者清状态栏。启动告警要是被这一句带走，操作员就等于在毫不知情的情况下
// 面对一个「资产列表为空、保存却总说不」的界面。
func TestStartupConfigErrorStaysVisible(t *testing.T) {
	corruptProfileFile(t)

	v := NewView()
	if !strings.Contains(v.status, "失败") {
		t.Fatalf("启动告警被 NewView 尾部的 switchCategory 清掉了，状态栏 = %q", v.status)
	}
	if !v.statusSetAt.IsZero() {
		t.Fatalf("启动告警的 statusSetAt = %v，非零值会让它在 3 秒后自动消失", v.statusSetAt)
	}

	// 之后的任何清状态动作（切页签、点行）都不许把它抹掉。
	v.setStatus("已加密保存到 app_config.enc")
	v.clearStatus()
	if !strings.Contains(v.status, "失败") {
		t.Fatalf("瞬时提示到期后没有回到启动告警，状态栏 = %q", v.status)
	}
	v.switchCategory(CategorySSH)
	if !strings.Contains(v.status, "失败") {
		t.Fatalf("切页签后启动告警消失，状态栏 = %q", v.status)
	}
}

// TestDeleteMatchesProfileIdentity 「删除选中项」按 ID 匹配整个列表，所以 ID 为空时
// 它匹配到的是所有空 ID 的配置。Load 不跑 Validate，历史文件里残存的无 ID 条目会原样
// 进来，这一条就是把「删一个变删一串」挡在落盘之前。
func TestDeleteMatchesProfileIdentity(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	v := NewView()
	v.store = nil // 本用例只断言内存列表没被动过，落盘由别的用例管。
	v.profiles = []config.ConnectionProfile{
		{ID: "", Name: "无标识A", Type: config.ProfileMSSQL, Host: "h", Port: 1433},
		{ID: "", Name: "无标识B", Type: config.ProfileOracle, Host: "h", Port: 1521},
		{ID: "prof_ok", Name: "正常", Type: config.ProfileMySQL, Host: "h", Port: 3306},
	}
	v.switchCategory(CategoryDB)
	v.selected = 0
	v.performDelete()

	if len(v.profiles) != 3 {
		t.Fatalf("删除无 ID 配置后剩 %d 条（%+v），空 ID 之间互相匹配会连着删掉别的资产", len(v.profiles), v.profiles)
	}
	if !strings.Contains(v.status, "缺少标识") {
		t.Fatalf("状态栏 = %q，未说明因无法定位而拒绝删除", v.status)
	}
}

// TestHealthyStoreStillPersists 正对照：配置目录干净时写入必须照常工作。
// 少了这条，「一律拒绝落盘」的实现也能把上面两个用例喂绿。
func TestHealthyStoreStillPersists(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)

	v := NewView()
	if v.profilesErr != "" {
		t.Fatalf("全新配置目录被当成读取失败: %q", v.profilesErr)
	}
	v.profiles = append(v.profiles, config.ConnectionProfile{
		ID: "prof_gate", Name: "闸门资产", Type: config.ProfileMSSQL,
		Host: "10.0.0.8", Port: 1433, User: "sa", Password: "p@ss",
	})
	if !v.persist() {
		t.Fatalf("干净目录下的合法保存被拒绝: %q", v.status)
	}

	key, err := config.LoadOrCreateMasterKey()
	if err != nil {
		t.Fatalf("LoadOrCreateMasterKey: %v", err)
	}
	store, err := config.NewProfileStore(key)
	if err != nil {
		t.Fatalf("NewProfileStore: %v", err)
	}
	profiles, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(profiles) != 1 || profiles[0].Password != "p@ss" {
		t.Fatalf("回读 = %+v，期望 1 条含口令的 profile", profiles)
	}
}
