package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteAtomicFileReplacesWithoutLitter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app_settings.json")
	if err := os.WriteFile(path, []byte("旧的、很长的一段内容"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomicFile(path, []byte("新内容")); err != nil {
		t.Fatalf("覆盖写入失败: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "新内容" {
		t.Fatalf("内容 = %q，想要「新内容」（旧字节没被完整替换）", data)
	}
	// 临时文件必须被清掉：配置目录里躺着 .tmp 尾巴，就等于有几次「没保存成功」
	// 从没被任何人看见。
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("目录里剩了 %d 个文件: %v，想要只剩目标文件本身", len(entries), names)
	}
}

func TestWriteAtomicFileKeepsOldContentWhenReplaceFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app_config.enc")
	const original = "原本还能解密的那一份"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	// 只读位让最后那步 Rename 失败，正好构造出「写不下去」这条路径。
	if err := os.Chmod(path, 0o444); err != nil {
		t.Skipf("本机不支持把文件设成只读: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

	err := writeAtomicFile(path, []byte("新的一份"))
	if err == nil {
		// 改名居然成功了（例如以管理员身份运行、只读位被忽略），这条闸门在本机
		// 就没有可断言的失败路径——明说，别让它假绿。
		t.Skipf("只读目标上的 Rename 仍然成功，本机造不出写入失败的场景")
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("写入失败之后原件也读不出了: %v", readErr)
	}
	if string(data) != original {
		t.Fatalf("写入失败后原件被改动: %q，想要 %q", data, original)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp") {
			t.Fatalf("写入失败后留下了临时文件 %s，失败路径要把自己擦干净", e.Name())
		}
	}
}

func TestSaveAppSettingsPreservesUndecodableFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	appDir := filepath.Join(dir, AppDirName)
	if err := os.MkdirAll(appDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(appDir, AppSettingsFileName)
	const broken = `{"theme":"dark","density":` // 截断的 JSON：LoadAppSettings 解不开
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveAppSettings(AppSettings{Theme: "light"}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	salvaged, err := os.ReadFile(path + ".corrupt")
	if err != nil {
		t.Fatalf("那份损坏的偏好没被留下，人工抢救的机会跟着一起没了: %v", err)
	}
	if string(salvaged) != broken {
		t.Fatalf("留存的原件内容变了: %q", salvaged)
	}
	if got := LoadAppSettings().Theme; got != "light" {
		t.Fatalf("保存后的主题 = %q，想要 light", got)
	}
}

func TestSaveAppSettingsLeavesDecodableFileAlone(t *testing.T) {
	// 正向对照：上一条不能变成「每次保存都甩一个 .corrupt 出去」。
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	appDir := filepath.Join(dir, AppDirName)
	if err := os.MkdirAll(appDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(appDir, AppSettingsFileName)
	if err := os.WriteFile(path, []byte(`{"theme":"light"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveAppSettings(AppSettings{Theme: "dark"}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	if _, err := os.Stat(path + ".corrupt"); !os.IsNotExist(err) {
		t.Fatalf("完好可读的偏好被当成损坏件甩出去了: %v", err)
	}
	if got := LoadAppSettings().Theme; got != "dark" {
		t.Fatalf("保存后的主题 = %q，想要 dark", got)
	}
}
