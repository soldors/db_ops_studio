package config

import (
	"encoding/json"
	"fmt"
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
	// SchemaPageLimit 是对象树分类文件夹（表／视图／函数／存储过程）一次加载多少条。
	// nil 表示沿用 DefaultSchemaPageLimit，显式 SchemaPageLimitUnlimited(0) 表示一次全取。
	// 用指针与 QueryRowLimit 同因：「没设置过」与「显式选全部」都要能存进文件、读得回来。
	SchemaPageLimit *int `json:"schema_page_limit,omitempty"`
	// CloseConnectionsOnExit 控制退出时做不做优雅关闭（停监控并删 XEvents 会话、
	// 断开 SSH/SFTP、关连接池）。默认开启。
	//
	// 用指针与 SSHTerminalHighlight、QueryRowLimit 同一条理由：这一项默认是 On，
	// 而 bool 的零值 false 与「用户显式关掉」撞成同一个值，补齐时就分不清该写 On 还是留 Off。
	CloseConnectionsOnExit *bool `json:"close_connections_on_exit,omitempty"`
	// MonitorIntervalMS 是 SQL 跟踪 / Oracle 会话监控向服务器取数的间隔（毫秒）。
	// nil 表示沿用 DefaultMonitorIntervalMS。用指针与 QueryRowLimit 同因：这一项的默认值
	// 不是 Go 零值，0 与「没设置过」必须分得开——而 0 毫秒建 ticker 会直接 panic。
	MonitorIntervalMS *int `json:"monitor_interval_ms,omitempty"`
	// QueryTimeoutSec 是一页从点「执行」到结果回投最多等多少**秒**。nil 表示沿用
	// DefaultQueryTimeoutSec，显式 0 表示不超时。用指针与 QueryRowLimit 同因：
	// 「不超时」正是这一项有意义的零值，分不清就会把用户选的「不限」补成 60。
	QueryTimeoutSec *int `json:"query_timeout_sec,omitempty"`
	// SessionIdleSec 是页签那条独占连接在**没有执行**之后还能留多少秒。nil 表示沿用
	// DefaultSessionIdleSec，显式 0 表示「不保持」（每次执行结束就断开，即本项之前的行为）。
	// 用指针与 QueryRowLimit 同因：0 在这里是一个有含义的选择（现场要省服务端会话数、
	// 或 Oracle 按会话计许可时就要关掉），不能被默认值吃掉。
	SessionIdleSec *int `json:"session_idle_sec,omitempty"`
	// LogDir 是八份诊断日志与 heap 画像的存放目录。空串表示用默认目录
	// （%APPDATA%\DBOpsStudio2026），所以这里用普通 string 而不是指针：
	// 「没设置过」和「设回默认」是同一件事，与 ConfirmOnExit 同形。
	// 改这一格要重启程序才全量生效（八份 logger 都是 sync.Once 懒初始化）。
	LogDir string `json:"log_dir,omitempty"`
	// APIDebugLog 把 API 请求/响应的脱敏摘要按月写进 api-debug-<YYYYMM>.log。
	// 默认关闭，且用普通 bool 而不是指针——关就是零值，不需要区分「没设置过」。
	// 打开后请求头与正文会明文落本机磁盘（正文截断），医疗现场要按这一条评估。
	APIDebugLog bool `json:"api_debug_log"`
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
	if s.SchemaPageLimit == nil {
		s.SchemaPageLimit = IntPtr(DefaultSchemaPageLimit)
	}
	if s.CloseConnectionsOnExit == nil {
		s.CloseConnectionsOnExit = BoolPtr(true)
	}
	if s.MonitorIntervalMS == nil {
		s.MonitorIntervalMS = IntPtr(DefaultMonitorIntervalMS)
	}
	if s.QueryTimeoutSec == nil {
		s.QueryTimeoutSec = IntPtr(DefaultQueryTimeoutSec)
	}
	if s.SessionIdleSec == nil {
		s.SessionIdleSec = IntPtr(DefaultSessionIdleSec)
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

// EffectiveSchemaPageLimit 返回当前应生效的对象树每次加载条数，0 表示全部（不分页）。
// 负值（手改文件）回默认档，与上面那条熔断行数同形：越界值不该变成"取 0 行"。
func (s AppSettings) EffectiveSchemaPageLimit() int {
	if s.SchemaPageLimit == nil || *s.SchemaPageLimit < 0 {
		return DefaultSchemaPageLimit
	}
	return *s.SchemaPageLimit
}

// EffectiveCloseConnectionsOnExit 返回退出时做不做优雅关闭。
// 默认开启：关掉它需要理由（Off 会把 XEvents 会话留在服务器上），开它不需要。
func (s AppSettings) EffectiveCloseConnectionsOnExit() bool {
	return s.CloseConnectionsOnExit == nil || *s.CloseConnectionsOnExit
}

// EffectiveMonitorIntervalMS 返回监控采集间隔的毫秒数。
//
// 低于最低档一律回默认档，而不是照单收下：这个值直接拿去建 `time.NewTicker`
// （0 或负数会 panic），还决定 XEvents 的 MAX_DISPATCH_LATENCY 配套档，
// 手改成 1 毫秒这种值没有可解释的含义。设置页那一侧的下拉只可能写回列表内的档位。
func (s AppSettings) EffectiveMonitorIntervalMS() int {
	if s.MonitorIntervalMS == nil || *s.MonitorIntervalMS < MinMonitorIntervalMS {
		return DefaultMonitorIntervalMS
	}
	return *s.MonitorIntervalMS
}

// EffectiveQueryTimeoutSec 返回一次执行最多等多少**秒**，0 表示不超时。
//
// 负数回落到默认档而不是当成「不限」：这一格是唯一那条不让页签永远停在「执行中」的
// 保险，而「手改成 -1 就没了这条保险」恰好是本项要修的那个症状态。设置页的下拉
// 只可能写回档位表里的值（含显式的 0），所以这里只兜配置文件被手改过的情况。
func (s AppSettings) EffectiveQueryTimeoutSec() int {
	if s.QueryTimeoutSec == nil || *s.QueryTimeoutSec < 0 {
		return DefaultQueryTimeoutSec
	}
	return *s.QueryTimeoutSec
}

// EffectiveSessionIdleSec 返回页签那条独占连接在没有执行的间隙里还能留多少**秒**，
// 0 表示「不保持」（每次执行结束就断开）。
//
// 负数回落到默认档：这一格管的是「留着那条会话」，把 -1 当成 0 那一档是把「手改坏了」
// 悄悄读成「我要断开」，而这两个选择的后果方向相反（一个多占服务端会话，一个丢掉临时表）。
// 设置页的下拉只可能写回档位表里的值（含显式的 0），所以这里只兜配置文件被手改过的情况。
func (s AppSettings) EffectiveSessionIdleSec() int {
	if s.SessionIdleSec == nil || *s.SessionIdleSec < 0 {
		return DefaultSessionIdleSec
	}
	return *s.SessionIdleSec
}

// EffectiveLogDir 返回设置里的日志目录，去空白后为空表示「用默认目录」。
// 这里不碰文件系统：启动时每个进程都要走一遍，取值失败不能成为启动失败的理由。
func (s AppSettings) EffectiveLogDir() string {
	return strings.TrimSpace(s.LogDir)
}

// NormalizeLogDir 校验并归一化「日志存放位置」的一格输入：
// 空串回到默认目录（返回空串）；相对路径转绝对；建不出来或写不进去时报错而不是静默。
//
// 可写性用探针文件判，不看目录权限位：Windows 上权限位与「这个进程实际能不能写」
// 经常不一致（ACL、只读共享盘、OneDrive 占位），而日志的缺陷形状恰好是「设置存了、
// 磁盘上一个字都没有」。探针用 O_TRUNC 而不是 O_EXCL：上一次崩在半路留下的探针文件
// 不该让这个目录永远选不上；写完就删，不留残骸。
func NormalizeLogDir(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("无法把日志目录换成绝对路径: %w", err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return "", fmt.Errorf("无法创建日志目录 %s: %w", abs, err)
	}
	probe := filepath.Join(abs, ".dbops-write-probe")
	file, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", fmt.Errorf("日志目录 %s 不可写: %w", abs, err)
	}
	_ = file.Close()
	if err := os.Remove(probe); err != nil {
		return "", fmt.Errorf("日志目录 %s 写完后删不掉探针文件: %w", abs, err)
	}
	return abs, nil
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

	// SchemaPageLimitUnlimited 是「全部（不分页）」的显式取值，与「没设置过」的可区分，
	// 所以设置项存成 *int。
	SchemaPageLimitUnlimited = 0
	// DefaultSchemaPageLimit 是对象树分类文件夹没设置过时的档位：**全部**（不分页）。
	// 用户口径（§6.25）：默认查全部，想省取数的自己往下选小档；分页那一刀只是可选降压。
	DefaultSchemaPageLimit = SchemaPageLimitUnlimited

	// DefaultMonitorIntervalMS 是监控采集的默认间隔。它同时是两个引擎在
	// `EngineConfig.Interval` 为 0 时的兜底值——「只有一个默认值」那条闸门钉的就是这一点。
	// 取 500 毫秒的理由：Oracle 今天就是这个值（改动为零），而 MSSQL 改之前是 33 毫秒
	// （ticker 钉在一个 UI 帧率常量上，那个常量已随本项删除），降到 500 毫秒是 15 倍的
	// 读放大削减；每次轮询都把整个 ring_buffer 的 XML 全量读回，而那 28 次/秒里
	// 绝大多数读到的是同一份。
	DefaultMonitorIntervalMS = 500
	// MinMonitorIntervalMS 是最低一档。低于 1 秒时配套的 MAX_DISPATCH_LATENCY 要显式写 0
	// （尽快派发），再往下降就只剩把「全量读 target」的开销按秒放大这一种效果了。
	MinMonitorIntervalMS = 100

	// DefaultQueryTimeoutSec 是一次执行从点「执行」到结果回投最多等待的秒数。
	// 取 60 的理由和它要防的形状是一起量出来的：§6.20.3 那张驱动表里 MSSQL/PG 对
	// 黑洞端口的预登录拨号 5 秒都不中止，也就是「页签永远停在执行中」在真库上是
	// 可达状态，而界面上没有任何一条路能自己走出来。60 秒盖得住现场常见的报表与锁等待，
	// 又不必让人对着一个死页签等下去；要更长有档位，要彻底关掉有「不超时」。
	DefaultQueryTimeoutSec = 60
	// QueryTimeoutUnlimited 是「不超时」的显式取值。用 *int 存与 QueryRowLimit 同因：
	// 0 是有含义的选择，不能被默认值当成「没设置过」吃掉。
	QueryTimeoutUnlimited = 0

	// DefaultSessionIdleSec 是页签那条独占连接在没有执行的间隙里默认留 10 分钟。
	// 取这个值的两条约束交汇在这儿：一边是「现场开着五六个页签、每个都占一条服务端
	// 会话」——医疗现场按院采购，SQL Server 与 Oracle 的许可都可能按会话/连接计，
	// 留太久会挤占对面；另一边是这一项要修的症状态（点一次执行就重新登录一次，
	// 临时表与会话设置跨点击留不住），几分钟的窗口才够让人在两个页签之间来回改一条查询。
	// 10 分钟盖得住"停下来读结果、改一句再跑"这个节奏，又不至于过夜还挂着。
	DefaultSessionIdleSec = 600
	// SessionIdleOff 是「不保持」的显式取值：每次执行结束就断开，等价于本项之前的行为。
	// 需要它是因为持久会话不是纯收益——它多占一条服务端会话，也让会话级状态跨点击活着，
	// 现场要能一句话关掉这一档。
	SessionIdleOff = 0
)

// LoadAppSettings 读取全局偏好。文件不存在时返回零值（深色默认），这一点连同
// 「文件在但读不动/解不开」一起处理；区别在于 SaveAppSettings 覆盖前会把解不开的
// 那份改名留成 .corrupt，不至于让人工抢救的机会跟着一起没了。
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
	if err := guardSharedWrite(AppSettingsFileName); err != nil {
		return err
	}
	path, err := FilePath(AppSettingsFileName)
	if err != nil {
		return err
	}
	s.SkinVersion = CurrentSkinVersion
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := preserveUndecodablePrefs(path); err != nil {
		return err
	}
	return writeAtomicFile(path, data)
}
