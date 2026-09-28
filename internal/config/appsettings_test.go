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

	if err := SaveAppSettings(AppSettings{Theme: ThemeLight, Accent: AccentBlue, UIScale: 1.25, Density: DensityCompact, EditorFont: "JetBrains Mono", EditorFontSize: 13.5, EditorAutoIndent: BoolPtr(false), EditorWordWrap: true, ConfirmOnExit: true, SSHDownloadPath: `C:\Downloads\DBOpsStudio`, SSHTerminalFont: "JetBrains Mono", SSHTerminalFontSize: 16.5, SSHTerminalBackground: SSHTerminalBackgroundLight, SSHTerminalHighlight: BoolPtr(false), QueryRowLimit: IntPtr(500), CloseConnectionsOnExit: BoolPtr(false), QueryTimeoutSec: IntPtr(120), SessionIdleSec: IntPtr(900)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	if s := LoadAppSettings(); s.Theme != ThemeLight || s.Accent != AccentBlue || s.UIScale != 1.25 || s.Density != DensityCompact || s.EditorFont != "JetBrains Mono" || s.EditorFontSize != 13.5 || s.EditorAutoIndent == nil || *s.EditorAutoIndent || !s.EditorWordWrap || !s.ConfirmOnExit || s.SSHDownloadPath != `C:\Downloads\DBOpsStudio` || s.SSHTerminalFont != "JetBrains Mono" || s.SSHTerminalFontSize != 16.5 || s.SSHTerminalBackground != SSHTerminalBackgroundLight || s.SSHTerminalHighlight == nil || *s.SSHTerminalHighlight || s.QueryRowLimit == nil || *s.QueryRowLimit != 500 || s.CloseConnectionsOnExit == nil || *s.CloseConnectionsOnExit || s.QueryTimeoutSec == nil || *s.QueryTimeoutSec != 120 || s.SessionIdleSec == nil || *s.SessionIdleSec != 900 {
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

// TestSchemaPageLimitDefaultsToUnlimited 记下这一项的默认档：**全部**（0，不分页）。
// 与熔断行数那条的差别正在这里——那条的默认是 1000（有上限），这一条的默认没有上限，
// 所以「没设置过」与「显式选全部」虽然都落到 0，但都必须能写进文件、读得回来。
func TestSchemaPageLimitDefaultsToUnlimited(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	if DefaultSchemaPageLimit != SchemaPageLimitUnlimited {
		t.Fatalf("默认档 = %d，期望全部（0）", DefaultSchemaPageLimit)
	}
	if got := LoadAppSettings().WithDefaults().EffectiveSchemaPageLimit(); got != SchemaPageLimitUnlimited {
		t.Fatalf("未设置时的档位 = %d，期望全部（0）", got)
	}
	if err := SaveAppSettings(AppSettings{SchemaPageLimit: IntPtr(200)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	loaded := LoadAppSettings()
	if loaded.SchemaPageLimit == nil {
		t.Fatal("档位丢失：schema_page_limit 必须显式持久化")
	}
	if got := loaded.WithDefaults().EffectiveSchemaPageLimit(); got != 200 {
		t.Fatalf("持久化后的档位 = %d，期望 200", got)
	}
	if got := (AppSettings{SchemaPageLimit: IntPtr(-1)}).EffectiveSchemaPageLimit(); got != DefaultSchemaPageLimit {
		t.Fatalf("负数应回落到默认，got %d", got)
	}
}

// TestCloseConnectionsOnExitDefaultsOn 记下这一项用 *bool 的理由：默认是**开**，
// 而普通 bool 的零值 false 与「用户显式关掉」撞成同一个值，WithDefaults 无从分辨，
// 结果是任何一次保存偏好都可能把退出清理静默改成 Off——那会留下服务器端的 XEvents 会话。
func TestCloseConnectionsOnExitDefaultsOn(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	if got := LoadAppSettings().WithDefaults().EffectiveCloseConnectionsOnExit(); !got {
		t.Fatal("未设置时退出清理应默认开启")
	}
	// 非空这一条才是 WithDefaults 里那段 BoolPtr(true) 的唯一可观测后果。少了它，
	// Effective... 仍然返回 true（nil 也判开），但设置行的「与偏好比对」会把 nil 当成
	// 「和界面不一致」，于是用户什么都没动也每帧写一次盘。
	if LoadAppSettings().WithDefaults().CloseConnectionsOnExit == nil {
		t.Fatal("WithDefaults 没把这一项补齐成显式值：设置行会分不清「没设过」与「显式关掉」")
	}
	if err := SaveAppSettings(AppSettings{CloseConnectionsOnExit: BoolPtr(false)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	loaded := LoadAppSettings()
	if loaded.CloseConnectionsOnExit == nil {
		t.Fatal("显式关闭丢失：close_connections_on_exit 必须能存进文件")
	}
	if loaded.WithDefaults().EffectiveCloseConnectionsOnExit() {
		t.Fatal("显式关闭被 WithDefaults 改回开了")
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

// TestQueryTimeoutDistinguishesUnlimitedFromUnset 是「不超时」这一档的存盘闸门。
//
// 与 TestQueryRowLimitDistinguishesUnlimitedFromUnset 同形、同因：0 在这一格里是有含义的
// 选择（不再给执行挂看门狗），用普通 int 存就会与「没设置过」撞成同一个值，WithDefaults
// 无从分辨，用户选的「不超时」会被补成 60 秒。负数那一条反过来：它是配置文件被手改出来的
// 形状，回落到默认档，而不是悄悄变成这条保险失效。
func TestQueryTimeoutDistinguishesUnlimitedFromUnset(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	if got := LoadAppSettings().WithDefaults().EffectiveQueryTimeoutSec(); got != DefaultQueryTimeoutSec {
		t.Fatalf("未设置时的超时档=%d，期望默认 %d", got, DefaultQueryTimeoutSec)
	}
	if err := SaveAppSettings(AppSettings{QueryTimeoutSec: IntPtr(QueryTimeoutUnlimited)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	loaded := LoadAppSettings()
	if loaded.QueryTimeoutSec == nil {
		t.Fatal("「不超时」丢失：query_timeout_sec 必须显式持久化")
	}
	if got := loaded.WithDefaults().EffectiveQueryTimeoutSec(); got != QueryTimeoutUnlimited {
		t.Fatalf("持久化后的超时档=%d，期望 0（不超时）", got)
	}
	if got := (AppSettings{QueryTimeoutSec: IntPtr(-1)}).EffectiveQueryTimeoutSec(); got != DefaultQueryTimeoutSec {
		t.Fatalf("负数应回落到默认 %d，got %d", DefaultQueryTimeoutSec, got)
	}
}

// TestSessionIdleDistinguishesOffFromUnset 是「不保持」这一档的存盘闸门。
//
// 与上面两条同形、同因，但后果更具体：0 在这一格是"每次执行结束就断开"，也就是把
// §6.20 第 1 项整个关掉的那个开关——按会话计许可的实例要靠它。用普通 int 存就会与
// 「没设置过」撞成同一个零值，WithDefaults 一手把它补成 600，用户在设置里选的
// 「不保持」下一次启动就悄悄变回保持，而且界面上看不出来。
// 负数那一条反过来：它是配置文件被手改出来的形状，回落到默认档，而不是变成「不保持」。
func TestSessionIdleDistinguishesOffFromUnset(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	if got := LoadAppSettings().WithDefaults().EffectiveSessionIdleSec(); got != DefaultSessionIdleSec {
		t.Fatalf("未设置时的保持档=%d，期望默认 %d", got, DefaultSessionIdleSec)
	}
	if err := SaveAppSettings(AppSettings{SessionIdleSec: IntPtr(SessionIdleOff)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	loaded := LoadAppSettings()
	if loaded.SessionIdleSec == nil {
		t.Fatal("「不保持」丢失：session_idle_sec 必须显式持久化")
	}
	if got := loaded.WithDefaults().EffectiveSessionIdleSec(); got != SessionIdleOff {
		t.Fatalf("持久化后的保持档=%d，期望 0（不保持）", got)
	}
	if got := (AppSettings{SessionIdleSec: IntPtr(-1)}).EffectiveSessionIdleSec(); got != DefaultSessionIdleSec {
		t.Fatalf("负数应回落到默认 %d，got %d", DefaultSessionIdleSec, got)
	}
	// WithDefaults 只补没设置过的那一种：显式 0 被它改成 600 的话，上面那条断言就白写了。
	if got := (AppSettings{SessionIdleSec: IntPtr(SessionIdleOff)}).WithDefaults().SessionIdleSec; got == nil || *got != SessionIdleOff {
		t.Fatalf("WithDefaults 把显式的「不保持」补成了 %v", got)
	}
}
