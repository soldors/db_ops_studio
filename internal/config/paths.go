package config

import (
	"errors"
	"os"
	"path/filepath"
)

const AppDirName = "DBOpsStudio2026"

// AppDataDir 返回 %APPDATA%\DBOpsStudio2026\（Windows）或
// $XDG_CONFIG_HOME/DBOpsStudio2026（Linux/macOS 回退路径）。
func AppDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, AppDirName), nil
}

// EnsureAppDataDir 确保配置目录存在，并返回其绝对路径。
func EnsureAppDataDir() (string, error) {
	dir, err := AppDataDir()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", errors.New("config: empty app data dir")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// FilePath 返回配置目录下指定文件的完整路径。
func FilePath(name string) (string, error) {
	dir, err := EnsureAppDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}
