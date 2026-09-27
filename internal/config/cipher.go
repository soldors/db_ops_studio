package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const (
	keyFileName = "app_config.key"
	encFileName = "app_config.enc"
)

// NewMasterKey 生成 32 字节 AES-256 密钥。
func NewMasterKey() ([]byte, error) {
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	return key, nil
}

// LoadOrCreateMasterKey 从 %APPDATA%\DBOpsStudio2026\app_config.key 加载主密钥；
// 不存在时生成随机主密钥并以 0600 权限保存。
func LoadOrCreateMasterKey() ([]byte, error) {
	dir, err := EnsureAppDataDir()
	if err != nil {
		return nil, err
	}
	keyPath := filepath.Join(dir, keyFileName)

	key, err := os.ReadFile(keyPath)
	if err == nil {
		if len(key) != 32 {
			return nil, errors.New("config: app_config.key 长度必须为 32 字节")
		}
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	key, err = NewMasterKey()
	if err != nil {
		return nil, err
	}
	// 主密钥更要原子落盘：这一份写坏了，app_config.enc 里所有凭据就永久解不开了。
	// 同机第二个实例也不能建这一份——它建出来的密钥和第一个实例那份必然不同，
	// 后写的那一份会把对方已经存下的全部凭据变成孤儿。
	if err := guardSharedWrite(keyFileName); err != nil {
		return nil, err
	}
	if err := writeAtomicFile(keyPath, key); err != nil {
		return nil, err
	}
	return key, nil
}

// EncryptSecret 使用 AES-256-GCM 加密明文。
// 返回格式：nonce || ciphertext，nonce 为 GCM 标准 12 字节。
func EncryptSecret(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

// DecryptSecret 解密 EncryptSecret 生成的密文。
func DecryptSecret(key, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, errors.New("config: 密文长度非法")
	}
	nonce, data := ciphertext[:nonceSize], ciphertext[nonceSize:]
	return gcm.Open(nil, nonce, data, nil)
}

// EncFilePath 返回 app_config.enc 的完整路径。
func EncFilePath() (string, error) {
	dir, err := EnsureAppDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, encFileName), nil
}
