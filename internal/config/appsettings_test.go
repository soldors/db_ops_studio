package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppSettingsRoundTrip(t *testing.T) {
	// 将 %APPDATA% 重定向到临时目录，避免污染真实用户配置。
	t.Setenv("APPDATA", t.TempDir())

	if s := LoadAppSettings(); s.Theme != "" {
		t.Fatalf("无配置文件时应返回零值, got theme=%q", s.Theme)
	}

	// 「关掉本地着色」是一次显式选择，必须能和「没设置过」区分开存进文件。
	if err := SaveAppSettings(AppSettings{SSHTerminalHighlight: BoolPtr(false)}); err != nil {
		t.Fatalf("SaveAppSettings(关闭着色): %v", err)
	}
	if got := LoadAppSettings(); got.SSHTerminalHighlight == nil {
		t.Fatal("ssh_terminal_highlight=false 丢失：显式关闭被当成没设置过")
	} else if *got.SSHTerminalHighlight {
		t.Fatalf("显式关闭后 EffectiveSSHTerminalHighlight=%v", got.EffectiveSSHTerminalHighlight())
	}
	if err := os.Remove(filepath.Join(os.Getenv("APPDATA"), AppDirName, AppSettingsFileName)); err != nil {
		t.Fatalf("清除偏好文件失败: %v", err)
	}

	if err := SaveAppSettings(AppSettings{Theme: ThemeLight, Accent: AccentBlue, UIScale: 1.25, Density: DensityCompact, EditorFont: "JetBrains Mono", EditorFontSize: 13.5, EditorAutoIndent: BoolPtr(false), EditorWordWrap: true, ConfirmOnExit: true, SSHDownloadPath: `C:\Downloads\DBOpsStudio`, SSHTerminalFont: "JetBrains Mono", SSHTerminalFontSize: 16.5, SSHTerminalBackground: SSHTerminalBackgroundLight, SSHTerminalHighlight: BoolPtr(false), QueryRowLimit: IntPtr(500)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	if s := LoadAppSettings(); s.Theme != ThemeLight || s.Accent != AccentBlue || s.UIScale != 1.25 || s.Density != DensityCompact || s.EditorFont != "JetBrains Mono" || s.EditorFontSize != 13.5 || s.EditorAutoIndent == nil || *s.EditorAutoIndent || !s.EditorWordWrap || !s.ConfirmOnExit || s.SSHDownloadPath != `C:\Downloads\DBOpsStudio` || s.SSHTerminalFont != "JetBrains Mono" || s.SSHTerminalFontSize != 16.5 || s.SSHTerminalBackground != SSHTerminalBackgroundLight || s.SSHTerminalHighlight == nil || *s.SSHTerminalHighlight || s.QueryRowLimit == nil || *s.QueryRowLimit != 500 {
		t.Fatalf("round-trip settings = %+v, want all new fields preserved", s)
	}

	// 文件应落在 <APPDATA>\DBOpsStudio2026\app_settings.json。
	path := filepath.Join(os.Getenv("APPDATA"), AppDirName, AppSettingsFileName)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("偏好文件未生成: %v", err)
	}
}

// TestQueryRowLimitDistinguishesUnlimitedFromUnset 记录 *int 的理由：
// 「不限」必须是能存进文件的显式取值，不能被默认值当成「没设置过」吃掉。
func TestQueryRowLimitDistinguishesUnlimitedFromUnset(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	if got := LoadAppSettings().WithDefaults().EffectiveQueryRowLimit(); got != DefaultQueryRowLimit {
		t.Fatalf("未设置时的熔断行数=%d，期望默认 %d", got, DefaultQueryRowLimit)
	}
	if err := SaveAppSettings(AppSettings{QueryRowLimit: IntPtr(QueryRowLimitUnlimited)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	loaded := LoadAppSettings()
	if loaded.QueryRowLimit == nil {
		t.Fatal("「不限」丢失：query_row_limit 必须显式持久化")
	}
	if got := loaded.WithDefaults().EffectiveQueryRowLimit(); got != QueryRowLimitUnlimited {
		t.Fatalf("持久化后的熔断行数=%d，期望 0（不限）", got)
	}
	if got := (AppSettings{QueryRowLimit: IntPtr(-1)}).EffectiveQueryRowLimit(); got != DefaultQueryRowLimit {
		t.Fatalf("负数应回落到默认，got %d", got)
	}
}

func TestAppSettingsConfirmOnExitDefaultsToFalse(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	if s := LoadAppSettings(); s.ConfirmOnExit {
		t.Fatal("confirm on exit should default to false")
	}
}

func TestToggleFavoritePreservesGlobalSettings(t *testing.T) {
	s := AppSettings{
		Theme:                 ThemeLight,
		Accent:                AccentRose,
		UIScale:               1.1,
		Density:               DensitySpacious,
		EditorFont:            "Consolas",
		EditorFontSize:        12.5,
		EditorAutoIndent:      BoolPtr(false),
		EditorWordWrap:        true,
		Favorites:             []string{"one"},
		ConfirmOnExit:         true,
		SSHDownloadPath:       `C:\Downloads\DBOpsStudio`,
		SSHTerminalFont:       "Cascadia Mono",
		SSHTerminalFontSize:   15,
		SSHTerminalBackground: SSHTerminalBackgroundDark,
	}
	out := s.ToggleFavorite("two")
	if out.Theme != s.Theme || out.Accent != s.Accent || out.UIScale != s.UIScale || out.Density != s.Density || out.EditorFont != s.EditorFont || out.EditorFontSize != s.EditorFontSize || out.EditorAutoIndent == nil || *out.EditorAutoIndent != false || !out.EditorWordWrap || !out.ConfirmOnExit || out.SSHDownloadPath != s.SSHDownloadPath || out.SSHTerminalFont != s.SSHTerminalFont || out.SSHTerminalFontSize != s.SSHTerminalFontSize || out.SSHTerminalBackground != s.SSHTerminalBackground {
		t.Fatalf("ToggleFavorite lost global settings: got %+v", out)
	}
	if len(out.Favorites) != 2 || out.Favorites[0] != "one" || out.Favorites[1] != "two" {
		t.Fatalf("ToggleFavorite favorites = %#v", out.Favorites)
	}
}

// TestLoadAppSettingsMigratesLegacySkin 校验皮肤代次迁移：旧版（MD3 泛紫）
// 的外观偏好被重置到 Dark Ops 基线，但字体、目录、收藏等非外观偏好保留。
func TestLoadAppSettingsMigratesLegacySkin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	if err := os.MkdirAll(filepath.Join(dir, AppDirName), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, AppDirName, AppSettingsFileName)
	legacy := `{"theme":"light","accent":"purple","density":"spacious","ui_scale":1.1,"editor_font":"JetBrains Mono","favorites":["a"],"ssh_download_path":"D:\\tmp"}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	s := LoadAppSettings()
	if s.Theme != ThemeDark || s.Accent != AccentBlue || s.Density != DensityCompact {
		t.Fatalf("旧皮肤偏好未迁移: theme=%q accent=%q density=%q", s.Theme, s.Accent, s.Density)
	}
	if s.UIScale != 1.1 || s.EditorFont != "JetBrains Mono" || len(s.Favorites) != 1 || s.SSHDownloadPath != `D:\tmp` {
		t.Fatalf("迁移误伤了非外观偏好: %+v", s)
	}

	// 保存一次后代次落盘，之后的显式选择必须被尊重。
	s.Theme = ThemeLight
	if err := SaveAppSettings(s); err != nil {
		t.Fatal(err)
	}
	if got := LoadAppSettings(); got.Theme != ThemeLight {
		t.Fatalf("迁移后保存的浅色偏好被覆盖: %+v", got)
	}
}

func TestAppSettingsWithDefaults(t *testing.T) {
	s := AppSettings{}.WithDefaults()
	if s.Theme != ThemeDark || s.Accent != AccentBlue || s.UIScale != 1 || s.Density != DensityComfortable || s.EditorFont != EditorFontConsolas || s.EditorFontSize != DefaultEditorFontSize || s.EditorAutoIndent == nil || !*s.EditorAutoIndent || s.EffectiveSSHDownloadPath() == "" || s.SSHTerminalFont != DefaultSSHTerminalFont || s.SSHTerminalFontSize != DefaultSSHTerminalFontSize || s.SSHTerminalBackground != SSHTerminalBackgroundFollow {
		t.Fatalf("WithDefaults = %+v", s)
	}
	if s.SSHTerminalHighlight == nil || !*s.SSHTerminalHighlight {
		t.Fatalf("终端本地着色应默认开启，WithDefaults = %+v", s.SSHTerminalHighlight)
	}
}

func TestSSHTerminalSettingsEffectiveValues(t *testing.T) {
	s := AppSettings{SSHTerminalFont: "  JetBrains Mono ", SSHTerminalFontSize: 17, SSHTerminalBackground: "invalid"}
	if got := s.EffectiveSSHTerminalFont(); got != "JetBrains Mono" {
		t.Fatalf("terminal font=%q", got)
	}
	if got := s.EffectiveSSHTerminalFontSize(); got != 17 {
		t.Fatalf("terminal font size=%v", got)
	}
	if got := s.EffectiveSSHTerminalBackground(); got != SSHTerminalBackgroundFollow {
		t.Fatalf("terminal background=%q, want follow", got)
	}
	if !s.EffectiveSSHTerminalHighlight() {
		t.Fatal("未设置过着色时默认开启")
	}
	if (AppSettings{SSHTerminalHighlight: BoolPtr(false)}).EffectiveSSHTerminalHighlight() {
		t.Fatal("显式关闭后仍生效")
	}
}

func TestLoadAppSettingsCorruptedFallsBackToDefault(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	if err := os.MkdirAll(filepath.Join(dir, AppDirName), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, AppDirName, AppSettingsFileName)
	if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := LoadAppSettings(); s.Theme != "" {
		t.Fatalf("损坏文件应回退零值, got theme=%q", s.Theme)
	}
}
