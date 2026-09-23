package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// AppSettings 是非敏感的全局应用偏好（明文 JSON 存储）。
// 与凭据类配置 app_config.enc 分离：主题等外观偏好无需加密，
// 同时避免为读取外观设置而解锁加密存储。
type AppSettings struct {
	// Theme 界面配色模式："dark"（默认，含空值）或 "light"。
	Theme string `json:"theme,omitempty"`
	// Accent 强调色方案标识。
	Accent string `json:"accent,omitempty"`
	// UIScale 界面缩放倍数，1.0 为默认。
	UIScale float32 `json:"ui_scale,omitempty"`
	// Density 界面密度："comfortable"（默认）、"compact"、"spacious"。
	Density string `json:"density,omitempty"`
	// EditorFont 编辑器字体族。
	EditorFont string `json:"editor_font,omitempty"`
	// EditorFontSize 编辑器字号（sp）。
	EditorFontSize float32 `json:"editor_font_size,omitempty"`
	// EditorAutoIndent 编辑器自动缩进；nil 表示沿用默认开启。
	EditorAutoIndent *bool `json:"editor_auto_indent,omitempty"`
	// EditorWordWrap 编辑器自动换行。
	EditorWordWrap bool `json:"editor_word_wrap,omitempty"`
	// Favorites 收藏的资产 ID 列表（工作台置顶展示）。
	Favorites []string `json:"favorites,omitempty"`
	// ConfirmOnExit 关闭程序前是否显示确认弹窗，默认关闭。
	ConfirmOnExit bool `json:"confirm_on_exit"`
	// SSHDownloadPath SFTP 下载使用的本地目录；为空时使用默认下载目录。
	SSHDownloadPath string `json:"ssh_download_path,omitempty"`
	// SSHTerminalFont SSH 终端使用的等宽字体族。
	SSHTerminalFont string `json:"ssh_terminal_font,omitempty"`
	// SSHTerminalFontSize SSH 终端字号（sp）。
	SSHTerminalFontSize float32 `json:"ssh_terminal_font_size,omitempty"`
	// SSHTerminalBackground SSH 终端背景模式：follow、dark 或 light。
	SSHTerminalBackground string `json:"ssh_terminal_background,omitempty"`
	// SSHTerminalHighlight SSH 终端本地着色（提示符 + 关键字）；nil 表示沿用默认开启。
	// 用指针和 EditorAutoIndent 同因：「没设置过」与「显式关掉」得区分开。
	SSHTerminalHighlight *bool `json:"ssh_terminal_highlight,omitempty"`
	// QueryRowLimit 是 SQL 查询结果集的熔断行数。nil 表示沿用 DefaultQueryRowLimit，
	// 显式 0 表示不限；两者都必须能存进文件，所以用指针而不是零值缺省。
	QueryRowLimit *int `json:"query_row_limit,omitempty"`
	// SkinVersion 界面皮肤基线代次，见 CurrentSkinVersion。
	SkinVersion int `json:"skin_version,omitempty"`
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
	out := s
	out.Favorites = nil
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

// BoolPtr 返回布尔值指针，便于配置默认值声明。
func BoolPtr(v bool) *bool { return &v }

// IntPtr 返回整数值指针，便于「0 是有意义的取值」的配置项声明默认值。
func IntPtr(v int) *int { return &v }

// WithDefaults 返回补齐默认值后的设置副本。零值字段仍保持可序列化的显式配置。
func (s AppSettings) WithDefaults() AppSettings {
	if s.Theme == "" {
		s.Theme = ThemeDark
	}
	if s.Accent == "" {
		s.Accent = AccentBlue
	}
	if s.UIScale <= 0 {
		s.UIScale = 1
	}
	if s.Density == "" {
		s.Density = DensityComfortable
	}
	if s.EditorFont == "" {
		s.EditorFont = EditorFontConsolas
	}
	if s.EditorFontSize <= 0 {
		s.EditorFontSize = DefaultEditorFontSize
	}
	if s.EditorAutoIndent == nil {
		s.EditorAutoIndent = BoolPtr(true)
	}
	if s.SSHTerminalFont == "" {
		s.SSHTerminalFont = DefaultSSHTerminalFont
	}
	if s.SSHTerminalFontSize <= 0 {
		s.SSHTerminalFontSize = DefaultSSHTerminalFontSize
	}
	if s.SSHTerminalBackground == "" {
		s.SSHTerminalBackground = SSHTerminalBackgroundFollow
	}
	if s.SSHTerminalHighlight == nil {
		s.SSHTerminalHighlight = BoolPtr(true)
	}
	if s.QueryRowLimit == nil {
		s.QueryRowLimit = IntPtr(DefaultQueryRowLimit)
	}
	return s
}

// EffectiveTheme 返回当前应生效的主题标识。
func (s AppSettings) EffectiveTheme() string {
	if s.Theme == "" {
		return ThemeDark
	}
	return s.Theme
}

// EffectiveAccent 返回当前应生效的强调色标识。
func (s AppSettings) EffectiveAccent() string {
	if s.Accent == "" {
		return AccentBlue
	}
	return s.Accent
}

// EffectiveUIScale 返回当前应生效的界面缩放倍数。
func (s AppSettings) EffectiveUIScale() float32 {
	if s.UIScale <= 0 {
		return 1
	}
	return s.UIScale
}

// EffectiveDensity 返回当前应生效的界面密度。
func (s AppSettings) EffectiveDensity() string {
	if s.Density == "" {
		return DensityComfortable
	}
	return s.Density
}

// EffectiveEditorFont 返回当前应生效的编辑器字体族。
func (s AppSettings) EffectiveEditorFont() string {
	if s.EditorFont == "" {
		return EditorFontConsolas
	}
	return s.EditorFont
}

// EffectiveEditorFontSize 返回当前应生效的编辑器字号。
func (s AppSettings) EffectiveEditorFontSize() float32 {
	if s.EditorFontSize <= 0 {
		return DefaultEditorFontSize
	}
	return s.EditorFontSize
}

// EffectiveEditorAutoIndent 返回当前应生效的编辑器自动缩进开关。
func (s AppSettings) EffectiveEditorAutoIndent() bool {
	return s.EditorAutoIndent == nil || *s.EditorAutoIndent
}

// EffectiveSSHTerminalFont 返回当前应生效的 SSH 终端字体族。
func (s AppSettings) EffectiveSSHTerminalFont() string {
	if strings.TrimSpace(s.SSHTerminalFont) == "" {
		return DefaultSSHTerminalFont
	}
	return strings.TrimSpace(s.SSHTerminalFont)
}

// EffectiveSSHTerminalFontSize 返回当前应生效的 SSH 终端字号。
func (s AppSettings) EffectiveSSHTerminalFontSize() float32 {
	if s.SSHTerminalFontSize <= 0 {
		return DefaultSSHTerminalFontSize
	}
	return s.SSHTerminalFontSize
}

// EffectiveSSHTerminalBackground 返回当前应生效的 SSH 终端背景模式。
func (s AppSettings) EffectiveSSHTerminalBackground() string {
	switch s.SSHTerminalBackground {
	case SSHTerminalBackgroundDark, SSHTerminalBackgroundLight:
		return s.SSHTerminalBackground
	default:
		return SSHTerminalBackgroundFollow
	}
}

// EffectiveSSHTerminalHighlight 返回当前应生效的终端本地着色开关。
// 默认开启：远端不发色的 shell（Debian 的 root 默认 PS1 就没有转义序列）整片黑字，
// 而自带 SGR 的输出永远优先，开着不会盖掉 `ls --color`。
func (s AppSettings) EffectiveSSHTerminalHighlight() bool {
	return s.SSHTerminalHighlight == nil || *s.SSHTerminalHighlight
}

// EffectiveQueryRowLimit 返回当前应生效的结果集熔断行数，0 表示不限。
func (s AppSettings) EffectiveQueryRowLimit() int {
	if s.QueryRowLimit == nil || *s.QueryRowLimit < 0 {
		return DefaultQueryRowLimit
	}
	return *s.QueryRowLimit
}

// DefaultSSHDownloadPath 返回 SFTP 下载的默认目录。
func DefaultSSHDownloadPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	return filepath.Join(home, "Downloads", "DBOpsStudio")
}

// EffectiveSSHDownloadPath 返回当前应使用的 SFTP 下载目录。
func (s AppSettings) EffectiveSSHDownloadPath() string {
	if path := filepath.Clean(strings.TrimSpace(s.SSHDownloadPath)); path != "." && path != "" {
		return path
	}
	return DefaultSSHDownloadPath()
}

const AppSettingsFileName = "app_settings.json"

// CurrentSkinVersion 界面皮肤基线代次：1 = MD3 泛紫体系（原始发布线），
// 2 = Dark Ops / Slate Pro 重构体系。读到更早代次时只重置外观相关偏好
// （主题、强调色、密度），字体、缩放、下载目录、收藏等其他偏好原样保留；
// 用户在下一次保存偏好时会写入当代次号，因此重置只发生一次。
const CurrentSkinVersion = 2

// migrateSkinSettings 把旧代次的外观偏好提升到当前皮肤基线。
// 只在内存副本上生效：LoadAppSettings 会被高频调用（含每帧读取下载目录），
// 不能在读取路径上写盘；用户任一次保存偏好都会顺带写入当前代次号。
func migrateSkinSettings(s *AppSettings) {
	if s.SkinVersion >= CurrentSkinVersion {
		return
	}
	s.SkinVersion = CurrentSkinVersion
	s.Theme = ThemeDark
	s.Accent = AccentBlue
	s.Density = DensityCompact
}

// Theme 常量取值。
const (
	ThemeDark  = "dark"
	ThemeLight = "light"

	AccentPurple = "purple"
	AccentBlue   = "blue"
	AccentTeal   = "teal"
	AccentGreen  = "green"
	AccentOrange = "orange"
	AccentRose   = "rose"

	DensityComfortable = "comfortable"
	DensityCompact     = "compact"
	DensitySpacious    = "spacious"

	EditorFontConsolas    = "Consolas"
	DefaultEditorFontSize = 12.5

	DefaultSSHTerminalFont     = EditorFontConsolas
	DefaultSSHTerminalFontSize = 13

	SSHTerminalBackgroundFollow = "follow"
	SSHTerminalBackgroundDark   = "dark"
	SSHTerminalBackgroundLight  = "light"

	// DefaultQueryRowLimit 是查询结果集默认熔断的行数。实测一次 26165 行 × 169 列的
	// 查询把堆峰值推到 502MB，而每行只值 3.3KB——限制行数比任何事后清理都直接。
	// 1000 行约 5 页网格，够看结构又不至于让宽表吃掉几百兆。
	DefaultQueryRowLimit = 1000
	// QueryRowLimitUnlimited 是「不限行数」的显式取值，与「没设置过」的可区分，
	// 所以设置项存成 *int。
	QueryRowLimitUnlimited = 0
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
	migrateSkinSettings(&s)
	return s
}

// SaveAppSettings 将全局偏好写入配置目录（%APPDATA%\DBOpsStudio2026）。
func SaveAppSettings(s AppSettings) error {
	path, err := FilePath(AppSettingsFileName)
	if err != nil {
		return err
	}
	s.SkinVersion = CurrentSkinVersion
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
