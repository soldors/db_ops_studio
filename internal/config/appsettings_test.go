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

	if err := SaveAppSettings(AppSettings{Theme: ThemeLight, Accent: AccentBlue, UIScale: 1.25, Density: DensityCompact, EditorFont: "JetBrains Mono", EditorFontSize: 13.5, EditorAutoIndent: BoolPtr(false), EditorWordWrap: true, ConfirmOnExit: true}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	if s := LoadAppSettings(); s.Theme != ThemeLight || s.Accent != AccentBlue || s.UIScale != 1.25 || s.Density != DensityCompact || s.EditorFont != "JetBrains Mono" || s.EditorFontSize != 13.5 || s.EditorAutoIndent == nil || *s.EditorAutoIndent || !s.EditorWordWrap || !s.ConfirmOnExit {
		t.Fatalf("round-trip settings = %+v, want all new fields preserved", s)
	}

	// 文件应落在 <APPDATA>\DBOpsStudio2026\app_settings.json。
	path := filepath.Join(os.Getenv("APPDATA"), AppDirName, AppSettingsFileName)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("偏好文件未生成: %v", err)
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
		Theme:         ThemeLight,
		Accent:        AccentRose,
		UIScale:       1.1,
		Density:       DensitySpacious,
		EditorFont:    "Consolas",
		EditorFontSize: 12.5,
		EditorAutoIndent: BoolPtr(false),
		EditorWordWrap: true,
		Favorites:     []string{"one"},
		ConfirmOnExit: true,
	}
	out := s.ToggleFavorite("two")
	if out.Theme != s.Theme || out.Accent != s.Accent || out.UIScale != s.UIScale || out.Density != s.Density || out.EditorFont != s.EditorFont || out.EditorFontSize != s.EditorFontSize || out.EditorAutoIndent == nil || *out.EditorAutoIndent != false || !out.EditorWordWrap || !out.ConfirmOnExit {
		t.Fatalf("ToggleFavorite lost global settings: got %+v", out)
	}
	if len(out.Favorites) != 2 || out.Favorites[0] != "one" || out.Favorites[1] != "two" {
		t.Fatalf("ToggleFavorite favorites = %#v", out.Favorites)
	}
}

func TestAppSettingsWithDefaults(t *testing.T) {
	s := AppSettings{}.WithDefaults()
	if s.Theme != ThemeDark || s.Accent != AccentPurple || s.UIScale != 1 || s.Density != DensityComfortable || s.EditorFont != EditorFontConsolas || s.EditorFontSize != DefaultEditorFontSize || s.EditorAutoIndent == nil || !*s.EditorAutoIndent {
		t.Fatalf("WithDefaults = %+v", s)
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
