package config

import (
	"encoding/json"
	"os"
)

// AppSettings 是非敏感的全局应用偏好（明文 JSON 存储）。
// 与凭据类配置 app_config.enc 分离：主题等外观偏好无需加密，
// 同时避免为读取外观设置而解锁加密存储。
type AppSettings struct {
	// Theme 界面配色模式："dark"（默认，含空值）或 "light"。
	Theme string `json:"theme,omitempty"`
	// Favorites 收藏的资产 ID 列表（工作台置顶展示）。
	Favorites []string `json:"favorites,omitempty"`
	// ConfirmOnExit 关闭程序前是否显示确认弹窗，默认关闭。
	ConfirmOnExit bool `json:"confirm_on_exit"`
}

// IsFavorite 返回资产是否已收藏。
func (s AppSettings) IsFavorite(id string) bool {
	for _, f := range s.Favorites {
		if f == id {
			return true
		}
	}
	return false
}

// ToggleFavorite 切换收藏状态，返回新设置副本。
func (s AppSettings) ToggleFavorite(id string) AppSettings {
	out := AppSettings{
		Theme:         s.Theme,
		ConfirmOnExit: s.ConfirmOnExit,
	}
	skipped := false
	for _, f := range s.Favorites {
		if f == id {
			skipped = true
			continue
		}
		out.Favorites = append(out.Favorites, f)
	}
	if !skipped && id != "" {
		out.Favorites = append(out.Favorites, id)
	}
	return out
}

const AppSettingsFileName = "app_settings.json"

// Theme 常量取值。
const (
	ThemeDark  = "dark"
	ThemeLight = "light"
)

// LoadAppSettings 读取全局偏好；文件不存在或损坏时返回零值（深色默认）。
func LoadAppSettings() AppSettings {
	path, err := FilePath(AppSettingsFileName)
	if err != nil {
		return AppSettings{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return AppSettings{}
	}
	var s AppSettings
	if err := json.Unmarshal(data, &s); err != nil {
		return AppSettings{}
	}
	return s
}

// SaveAppSettings 将全局偏好写入配置目录（%APPDATA%\DBOpsStudio2026）。
func SaveAppSettings(s AppSettings) error {
	path, err := FilePath(AppSettingsFileName)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
