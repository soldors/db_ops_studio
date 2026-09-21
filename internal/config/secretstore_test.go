package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

type secretPayload struct {
	Name   string
	Secret string
}

func TestEncryptedJSONRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)

	items := []secretPayload{{Name: "GET /users", Secret: "Bearer super-secret-token"}}
	if err := SaveEncryptedJSON("payload.enc", items); err != nil {
		t.Fatalf("SaveEncryptedJSON: %v", err)
	}
	var got []secretPayload
	found, err := LoadEncryptedJSON("payload.enc", &got)
	if err != nil {
		t.Fatalf("LoadEncryptedJSON: %v", err)
	}
	if !found {
		t.Fatal("已写入的文件不应报告为不存在")
	}
	if len(got) != 1 || got[0].Name != items[0].Name || got[0].Secret != items[0].Secret {
		t.Fatalf("round-trip = %+v, want %+v", got, items)
	}
}

func TestEncryptedJSONKeepsSecretsOffDisk(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)

	if err := SaveEncryptedJSON("payload.enc", secretPayload{Name: "a", Secret: "super-secret-token"}); err != nil {
		t.Fatalf("SaveEncryptedJSON: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, AppDirName, "payload.enc"))
	if err != nil {
		t.Fatalf("读取密文: %v", err)
	}
	if bytes.Contains(raw, []byte("super-secret-token")) || bytes.Contains(raw, []byte("secret")) {
		t.Fatal("密文文件里出现了明文关键字")
	}
	key, err := LoadOrCreateMasterKey()
	if err != nil {
		t.Fatalf("LoadOrCreateMasterKey: %v", err)
	}
	if len(key) != 32 {
		t.Fatalf("主密钥长度 = %d, want 32", len(key))
	}
}

func TestLoadEncryptedJSONMissingFileIsNotAnError(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var got []secretPayload
	found, err := LoadEncryptedJSON("never-written.enc", &got)
	if err != nil {
		t.Fatalf("文件缺失不应报错: %v", err)
	}
	if found {
		t.Fatal("文件缺失时 found 应为 false")
	}
	if len(got) != 0 {
		t.Fatalf("文件缺失时不应解出内容: %+v", got)
	}
}

func TestLoadEncryptedJSONTamperedFileErrors(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)

	if err := SaveEncryptedJSON("payload.enc", secretPayload{Name: "a", Secret: "b"}); err != nil {
		t.Fatalf("SaveEncryptedJSON: %v", err)
	}
	path := filepath.Join(dir, AppDirName, "payload.enc")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 0xff
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	var got secretPayload
	if _, err := LoadEncryptedJSON("payload.enc", &got); err == nil {
		t.Fatal("密文被篡改时应报认证失败，而不是静默返回数据")
	}
}
