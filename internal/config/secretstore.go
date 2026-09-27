package config

import (
	"encoding/json"
	"errors"
	"os"
)

// SaveEncryptedJSON 把 v 序列化为 JSON，用主密钥 AES-256-GCM 加密后
// 写入配置目录下的 name 文件（0600）。用于「内容可能含凭据、但结构不固定」的模块数据，
// 连接 profile 仍走 ProfileStore。
func SaveEncryptedJSON(name string, v any) error {
	if err := guardSharedWrite(name); err != nil {
		return err
	}
	key, err := LoadOrCreateMasterKey()
	if err != nil {
		return err
	}
	path, err := FilePath(name)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	enc, err := EncryptSecret(key, raw)
	if err != nil {
		return err
	}
	return writeAtomicFile(path, enc)
}

// LoadEncryptedJSON 读取并解密 name 文件，把 JSON 反序列化进 v。
// 文件不存在时返回 (false, nil)，让调用方区分「还没有数据」与「数据损坏」。
func LoadEncryptedJSON(name string, v any) (bool, error) {
	key, err := LoadOrCreateMasterKey()
	if err != nil {
		return false, err
	}
	path, err := FilePath(name)
	if err != nil {
		return false, err
	}
	enc, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	raw, err := DecryptSecret(key, enc)
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return false, err
	}
	return true, nil
}
