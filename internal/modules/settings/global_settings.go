package settings

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

const (
	settingsUIScaleMin        = float32(0.85)
	settingsUIScaleMax        = float32(1.35)
	settingsEditorSizeMin     = float32(10)
	settingsEditorSizeMax     = float32(18)
	settingsTerminalSizeMin   = float32(10)
	settingsTerminalSizeMax   = float32(24)
	settingsSectionWidthMin   = 220
	settingsDetailSelectWidth = 220
	// The 1180dp default window leaves roughly 788dp for the detail viewport.
	// 760dp fits the widest settings row (the six accent choices) while still
	// giving the detail list a predictable minimum width on smaller windows.
	settingsDetailDesignWidth = 760
)

type settingsNodeID uint8

const (
	nodeAppearance settingsNodeID = iota
	nodeTheme
	nodeAccent
	nodeUIScale
	nodeDensity
	nodeEditor
	nodeFont
	nodeFontSize
	nodeAutoIndent
	nodeWordWrap
	nodeDatabase
	nodeRowLimit
	// 与 nodeCloseConnections 同样落在自己所属的组内：clicks 按最后一个节点 id 定长，
	// 新节点追加到末尾就得连那条长度表达式一起改。
	nodeMonitorInterval
	// 与上面两个同组、同因：树里的叶子只出标题与面包屑，详情页按组渲染同一页。
	nodeQueryTimeout
	// 「页签保持连接」（§6.20 第 1 项的会话模式）落在同一个数据库组里：它管的是
	// 查询页那条独占连接活多久，与「执行超时」「默认行数上限」是同一次点击的三个旋钮。
	nodeSessionIdle
	nodeGeneral
	nodeExitConfirm
	// 插在通用组内、而不是追加到枚举末尾：clicks 按最后一个节点 id 定长，
	// 放在 nodeSSHTerminalHighlight 之后就得连那条长度表达式一起改。
	nodeCloseConnections
	nodeSSH
	nodeSSHDownloadPath
	nodeSSHTerminalFont
	nodeSSHTerminalFontSize
	nodeSSHTerminalBackground
	nodeSSHTerminalHighlight
	// 「存储与日志」整组追加在枚举末尾，所以要一起改下面那条 clicks 的定长表达式。
	nodeStorage
	nodeConfigDir
	nodeLogPath
	nodeAPIDebugLog
)

type settingsNodeState struct {
	selected       settingsNodeID
	appearanceOpen bool
	editorOpen     bool
	databaseOpen   bool
	generalOpen    bool
	sshOpen        bool
	storageOpen    bool
	// 按最后一个节点 id 定长：新增设置项时不需要记得手改数组大小。
	clicks [nodeAPIDebugLog + 1]widget.Clickable
}

type accentChoice struct {
	value string
	label string
	click widget.Clickable
}

func (s *settingsNodeState) init() {
	if s.selected == 0 {
		s.selected = nodeTheme
	}
	s.appearanceOpen = true
	s.editorOpen = true
	s.databaseOpen = true
	s.generalOpen = true
	s.sshOpen = true
	s.storageOpen = true
}

func (s *settingsNodeState) click(id settingsNodeID) *widget.Clickable {
	return &s.clicks[id]
}

func (s *settingsNodeState) setSelected(id settingsNodeID) {
	s.selected = id
	switch groupOfNode(id) {
	case nodeEditor:
		s.editorOpen = true
	case nodeDatabase:
		s.databaseOpen = true
	case nodeGeneral:
		s.generalOpen = true
	case nodeStorage, nodeConfigDir, nodeLogPath, nodeAPIDebugLog:
		s.storageOpen = true
	case nodeSSH, nodeSSHDownloadPath, nodeSSHTerminalFont, nodeSSHTerminalFontSize, nodeSSHTerminalBackground, nodeSSHTerminalHighlight:
		s.sshOpen = true
	default:
		s.appearanceOpen = true
	}
}

func groupOfNode(id settingsNodeID) settingsNodeID {
	switch id {
	case nodeEditor, nodeFont, nodeFontSize, nodeAutoIndent, nodeWordWrap:
		return nodeEditor
	case nodeDatabase, nodeRowLimit, nodeMonitorInterval, nodeQueryTimeout, nodeSessionIdle:
		return nodeDatabase
	case nodeGeneral, nodeExitConfirm, nodeCloseConnections:
		return nodeGeneral
	case nodeStorage, nodeConfigDir, nodeLogPath, nodeAPIDebugLog:
		return nodeStorage
	case nodeSSH, nodeSSHDownloadPath, nodeSSHTerminalFont, nodeSSHTerminalFontSize, nodeSSHTerminalBackground, nodeSSHTerminalHighlight:
		return nodeSSH
	default:
		return nodeAppearance
	}
}

func selectedGroupTitle(id settingsNodeID) string {
	switch groupOfNode(id) {
	case nodeEditor:
		return "编辑器"
	case nodeDatabase:
		return "数据库与查询"
	case nodeGeneral:
		return "通用"
	case nodeStorage:
		return "存储与日志"
	case nodeSSH:
		return "SSH"
	default:
		return "外观"
	}
}

func selectedNodeTitle(id settingsNodeID) string {
	switch id {
	case nodeTheme:
		return "主题"
	case nodeAccent:
		return "强调色"
	case nodeUIScale:
		return "UI缩放"
	case nodeDensity:
		return "界面密度"
	case nodeFont:
		return "字体"
	case nodeFontSize:
		return "字号"
	case nodeAutoIndent:
		return "自动缩进"
	case nodeWordWrap:
		return "自动换行"
	case nodeDatabase:
		return "数据库与查询"
	case nodeRowLimit:
		return "默认行数上限"
	case nodeMonitorInterval:
		return "监控采集间隔"
	case nodeQueryTimeout:
		return "执行超时"
	case nodeSessionIdle:
		return "页签保持连接"
	case nodeGeneral:
		return "通用"
	case nodeStorage:
		return "存储与日志"
	case nodeConfigDir:
		return "查看配置"
	case nodeLogPath:
		return "日志存放位置"
	case nodeAPIDebugLog:
		return "API 调试日志"
	case nodeExitConfirm:
		return "退出确认"
	case nodeCloseConnections:
		return "退出时关闭所有连接"
	case nodeSSH:
		return "SSH"
	case nodeSSHDownloadPath:
		return "下载路径"
	case nodeSSHTerminalFont:
		return "终端字体"
	case nodeSSHTerminalFontSize:
		return "终端字号"
	case nodeSSHTerminalBackground:
		return "终端背景"
	case nodeSSHTerminalHighlight:
		return "本地着色"
	default:
		return "外观"
	}
}

func selectedNodeHint(id settingsNodeID) string {
	switch id {
	case nodeTheme:
		return "切换浅色 / 深色主题，立即生效。"
	case nodeAccent:
		return "修改全局强调色，影响按钮、选中态和高亮。"
	case nodeUIScale:
		return "整体界面缩放，适合高 DPI 或小屏幕。"
	case nodeDensity:
		return "控制控件间距与布局紧凑度。"
	case nodeFont:
		return "配置编辑器和文本输入框的字体族。"
	case nodeFontSize:
		return "调整代码编辑器字号。"
	case nodeAutoIndent:
		return "在 SQL 编辑器回车时保持当前缩进。"
	case nodeWordWrap:
		return "多行编辑器自动折行显示长文本。"
	case nodeRowLimit:
		return "限制每次查询读回的行数，避免宽表把内存吃满；选「不限」返回全部数据。"
	case nodeMonitorInterval:
		return "SQL 跟踪与 Oracle 会话监控向服务器取数的频率。间隔越短，服务端读放大越高。"
	case nodeQueryTimeout:
		return "一次执行（含「执行计划」）最多等多少秒。到点后这一页放回可用，但服务端不一定跟着停——驱动不认取消的那段路只能不再等。选「不超时」恢复旧行为。"
	case nodeSessionIdle:
		return "每个查询页签独占一条数据库连接，没有执行的间隙里保留多久（默认 10 分钟）。留着才留得住临时表与会话设置，也不用每次重新登录；选「不保持」恢复旧行为——每次执行结束就断开，服务端随之回滚那条会话里没提交的东西。挂着的每条会话都是服务端的一个连接，按会话计许可的实例要留意这一档。"
	case nodeExitConfirm:
		return "关闭程序时显示确认弹窗。"
	case nodeCloseConnections:
		return "退出时依次停掉 SQL 跟踪（并删除其 XEvents 会话）、Oracle 跟踪、SQL 查询的连接池、API 在飞请求与全部 SSH 会话。关掉后这些清理不再执行：XEvents 会话是服务器对象，会一直留在实例上直到重启或手动删除。"
	case nodeConfigDir:
		return "在资源管理器里打开本机配置目录。数据库资产与 SSH 主机凭据存在同目录的 app_config.enc（AES-256-GCM 密文），主密钥是旁边的 app_config.key；这一行只打开目录，不在界面里解密展示任何凭据。"
	case nodeLogPath:
		return "全部诊断日志与 heap 画像都写到这里，留空回到默认目录 %APPDATA%\\DBOpsStudio2026。目录在程序启动时读一次，改完要重启程序才全量生效。"
	case nodeAPIDebugLog:
		return "把 API 调试器的每次请求按月追加写入 api-debug-YYYYMM.log。请求头与响应头里的凭据一律脱敏成 ********，请求体与响应体各截 16KB 后明文写进日志——接口返回可能含患者数据，只在排障时临时打开，用完记得关掉。改动即时生效，不用重启。"
	case nodeSSHDownloadPath:
		return "设置 SFTP 下载文件和目录的本地保存位置，目录不存在时会自动创建。"
	case nodeSSHTerminalFont:
		return "设置 SSH 终端使用的等宽字体。"
	case nodeSSHTerminalFontSize:
		return "调整 SSH 终端文字大小。"
	case nodeSSHTerminalBackground:
		return "选择终端背景跟随界面主题，或固定为深色 / 浅色。"
	case nodeSSHTerminalHighlight:
		return "给远端没发色的输出补一层本地颜色：行首提示符取蓝，报错 / 告警 / 成功关键字取红黄绿。远端自带 ANSI 配色永远优先。"
	default:
		return ""
	}
}

func themeModeFromSetting(value string) theme.Mode {
	if value == config.ThemeLight {
		return theme.ModeLight
	}
	return theme.ModeDark
}

func densityIndex(value string) int {
	switch value {
	case config.DensityCompact:
		return 1
	case config.DensitySpacious:
		return 2
	default:
		return 0
	}
}

func densityValue(index int) string {
	switch index {
	case 1:
		return config.DensityCompact
	case 2:
		return config.DensitySpacious
	default:
		return config.DensityComfortable
	}
}

// queryRowLimitOption 是「默认行数上限」下拉的一档。
type queryRowLimitOption struct {
	value int
	label string
}

// queryRowLimitOptions 是可选档位。上限在读取阶段熔断（不是读完后丢弃），
// 所以档位直接决定堆峰值：1000 行 × 169 列实测约 3.3MB。
var queryRowLimitOptions = []queryRowLimitOption{
	{config.QueryRowLimitUnlimited, "不限"},
	{100, "100 行"},
	{500, "500 行"},
	{1000, "1000 行"},
	{5000, "5000 行"},
	{10000, "10000 行"},
}

func queryRowLimitLabels() []string {
	labels := make([]string, 0, len(queryRowLimitOptions))
	for _, o := range queryRowLimitOptions {
		labels = append(labels, o.label)
	}
	return labels
}

func rowLimitIndex(value int) int {
	for i, o := range queryRowLimitOptions {
		if o.value == value {
			return i
		}
	}
	// 配置文件可能被手改成列表外的值：回到默认档位，下拉和文件不会各说各话。
	for i, o := range queryRowLimitOptions {
		if o.value == config.DefaultQueryRowLimit {
			return i
		}
	}
	return 0
}

func rowLimitValue(index int) int {
	if index < 0 || index >= len(queryRowLimitOptions) {
		return config.DefaultQueryRowLimit
	}
	return queryRowLimitOptions[index].value
}

// schemaPageLimitOption 是「对象树每次加载」下拉的一档。
type schemaPageLimitOption struct {
	value int
	label string
}

// schemaPageLimitOptions 是可选档位。默认档是「全部」——分页那一刀（§6.21.22）只是
// 可选降压：库里几千张表时选小档能少搬行，但默认要与"点开就看到全部"的直觉一致。
var schemaPageLimitOptions = []schemaPageLimitOption{
	{config.SchemaPageLimitUnlimited, "全部"},
	{200, "200 条"},
	{500, "500 条"},
	{1000, "1000 条"},
	{5000, "5000 条"},
}

func schemaPageLimitLabels() []string {
	labels := make([]string, 0, len(schemaPageLimitOptions))
	for _, o := range schemaPageLimitOptions {
		labels = append(labels, o.label)
	}
	return labels
}

func schemaPageLimitIndex(value int) int {
	for i, o := range schemaPageLimitOptions {
		if o.value == value {
			return i
		}
	}
	// 配置文件可能被手改成列表外的值：回到默认档位，下拉和文件不会各说各话。
	for i, o := range schemaPageLimitOptions {
		if o.value == config.DefaultSchemaPageLimit {
			return i
		}
	}
	return 0
}

func schemaPageLimitValue(index int) int {
	if index < 0 || index >= len(schemaPageLimitOptions) {
		return config.DefaultSchemaPageLimit
	}
	return schemaPageLimitOptions[index].value
}

// monitorIntervalOption 是设置项「监控采集间隔」下拉的一档，值存毫秒。
type monitorIntervalOption struct {
	value int
	label string
}

// monitorIntervalOptions 是可选档位。这一格管的是一对值：客户端多久向服务器取一次数，
// 以及 SQL 跟踪会话的 MAX_DISPATCH_LATENCY（由 dispatchLatencyFor 按同一档位推导，
// 亚秒档落成 0＝尽快派发）。只降前者不降后者的话，100/200 毫秒档是假的——
// 服务端仍按整秒派发事件，界面上看不出任何区别。理由与档位表见 doc/DEVELOPMENT.md §6.16.2。
//
// 500 这一档故意写成字面量而不是 config.DefaultMonitorIntervalMS：档位表里引用常量会让
// 「默认档必须在表里」那条闸门变成恒绿废话（常量改到多少，表里就跟着是多少），
// 而下拉里那一行显示的仍是手写的「500 毫秒」。照 queryRowLimitOptions 的写法。
var monitorIntervalOptions = []monitorIntervalOption{
	{100, "100 毫秒"},
	{200, "200 毫秒"},
	{500, "500 毫秒"},
	{1000, "1 秒"},
	{2000, "2 秒"},
	{5000, "5 秒"},
}

func monitorIntervalLabels() []string {
	labels := make([]string, 0, len(monitorIntervalOptions))
	for _, o := range monitorIntervalOptions {
		labels = append(labels, o.label)
	}
	return labels
}

func monitorIntervalIndex(value int) int {
	for i, o := range monitorIntervalOptions {
		if o.value == value {
			return i
		}
	}
	// 偏好可能被手改成列表外的值（或档位表以后增删）：回落到默认档，
	// 不让下拉指到一行不存在的档位、把旧值原样写回去。
	for i, o := range monitorIntervalOptions {
		if o.value == config.DefaultMonitorIntervalMS {
			return i
		}
	}
	return 0
}

func monitorIntervalValue(index int) int {
	if index < 0 || index >= len(monitorIntervalOptions) {
		return config.DefaultMonitorIntervalMS
	}
	return monitorIntervalOptions[index].value
}

// queryTimeoutOption 是设置项「执行超时」下拉的一档，值存秒。
type queryTimeoutOption struct {
	value int
	label string
}

// queryTimeoutOptions 是可选档位。两端的特殊档各有含义：0 是「不超时」（老行为，
// 给真有长报表的人留着），900 是这一格的上界——再长就等于没有。
//
// 60 这一档故意写成字面量而不是 config.DefaultQueryTimeoutSec：档位表里引用默认常量
// 会让「默认档必须在表里」那条闸门变成恒绿废话（常量改成多少表里就是多少）。
// 照 monitorIntervalOptions 的写法。
var queryTimeoutOptions = []queryTimeoutOption{
	{config.QueryTimeoutUnlimited, "不超时"},
	{30, "30 秒"},
	{60, "60 秒"},
	{120, "2 分钟"},
	{300, "5 分钟"},
	{900, "15 分钟"},
}

func queryTimeoutLabels() []string {
	labels := make([]string, 0, len(queryTimeoutOptions))
	for _, o := range queryTimeoutOptions {
		labels = append(labels, o.label)
	}
	return labels
}

func queryTimeoutIndex(value int) int {
	for i, o := range queryTimeoutOptions {
		if o.value == value {
			return i
		}
	}
	// 偏好可能被手改成列表外的值：回落到默认档，下拉与文件不会各说各话。
	for i, o := range queryTimeoutOptions {
		if o.value == config.DefaultQueryTimeoutSec {
			return i
		}
	}
	return 0
}

func queryTimeoutValue(index int) int {
	if index < 0 || index >= len(queryTimeoutOptions) {
		return config.DefaultQueryTimeoutSec
	}
	return queryTimeoutOptions[index].value
}

// sessionIdleOption 是设置项「页签保持连接」下拉的一档，值存秒。
type sessionIdleOption struct {
	value int
	label string
}

// sessionIdleOptions 是可选档位。0 是「不保持」——那一档下这条连接随执行结束就关，
// 等价于本项之前的行为，也是按会话计许可的实例要的那个开关；上界给到 1 小时，
// 再长就等于"挂着不放"，与这一项要控的东西相反。
//
// 600 这一档故意写成字面量而不是 config.DefaultSessionIdleSec，与上面
// queryTimeoutOptions 同一条理由：表里引用默认常量会让「默认档必须在表里」那条闸门
// 变成恒绿废话。
var sessionIdleOptions = []sessionIdleOption{
	{config.SessionIdleOff, "不保持"},
	{60, "1 分钟"},
	{300, "5 分钟"},
	{600, "10 分钟"},
	{1800, "30 分钟"},
	{3600, "1 小时"},
}

func sessionIdleLabels() []string {
	labels := make([]string, 0, len(sessionIdleOptions))
	for _, o := range sessionIdleOptions {
		labels = append(labels, o.label)
	}
	return labels
}

func sessionIdleIndex(value int) int {
	for i, o := range sessionIdleOptions {
		if o.value == value {
			return i
		}
	}
	// 偏好可能被手改成列表外的值：回落到默认档，下拉与文件不会各说各话。
	for i, o := range sessionIdleOptions {
		if o.value == config.DefaultSessionIdleSec {
			return i
		}
	}
	return 0
}

func sessionIdleValue(index int) int {
	if index < 0 || index >= len(sessionIdleOptions) {
		return config.DefaultSessionIdleSec
	}
	return sessionIdleOptions[index].value
}

func fontIndex(value string) int {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case strings.ToLower("JetBrains Mono"):
		return 1
	case strings.ToLower("Cascadia Mono"):
		return 2
	case strings.ToLower("Courier New"):
		return 3
	default:
		return 0
	}
}

func fontValue(index int) string {
	switch index {
	case 1:
		return "JetBrains Mono"
	case 2:
		return "Cascadia Mono"
	case 3:
		return "Courier New"
	default:
		return config.EditorFontConsolas
	}
}

func sliderValue(value, min, max float32) float32 {
	if max <= min {
		return 0
	}
	if value < min {
		value = min
	}
	if value > max {
		value = max
	}
	return (value - min) / (max - min)
}

func sliderActual(value, min, max float32) float32 {
	if max <= min {
		return min
	}
	if value < 0 {
		value = 0
	}
	if value > 1 {
		value = 1
	}
	return min + value*(max-min)
}

func newAccentOptions() []accentChoice {
	return []accentChoice{
		{value: config.AccentBlue, label: "品牌蓝"},
		{value: config.AccentTeal, label: "青"},
		{value: config.AccentGreen, label: "绿"},
		{value: config.AccentOrange, label: "橙"},
		{value: config.AccentRose, label: "红"},
		{value: config.AccentPurple, label: "紫"},
	}
}

func newSSHTerminalBackgroundOptions() []sshTerminalBackgroundOption {
	return []sshTerminalBackgroundOption{
		{value: config.SSHTerminalBackgroundFollow, label: "跟随主题", hint: "随界面主题"},
		{value: config.SSHTerminalBackgroundDark, label: "深色", hint: "深色终端"},
		{value: config.SSHTerminalBackgroundLight, label: "浅色", hint: "浅色终端"},
	}
}

func (v *View) applyRuntimeSettings() {
	v.settings = v.settings.WithDefaults()
	mode := themeModeFromSetting(v.settings.Theme)
	theme.ApplyPreferences(
		mode,
		v.settings.Accent,
		v.settings.UIScale,
		v.settings.Density,
		v.settings.EditorFont,
		v.settings.EditorFontSize,
		v.settings.EffectiveEditorAutoIndent(),
		v.settings.EditorWordWrap,
	)
	v.confirmOnExit.Value = v.settings.ConfirmOnExit
	v.closeConnections.Value = v.settings.EffectiveCloseConnectionsOnExit()
	v.editorAutoIndent.Value = v.settings.EffectiveEditorAutoIndent()
	v.editorWordWrap.Value = v.settings.EditorWordWrap
	v.sshTerminalHighlight.Value = v.settings.EffectiveSSHTerminalHighlight()
	// API 调试日志在每一行的写入点判开关（diagnostics.APIDebugLog），不缓存句柄，
	// 所以这里推一次就等于即时生效——不需要重启，也不需要关掉谁在写的文件。
	v.apiDebugLog.Value = v.settings.APIDebugLog
	diagnostics.SetAPIDebugLog(v.settings.APIDebugLog)
	if !v.uiScale.Dragging() {
		v.uiScale.Value = sliderValue(v.settings.EffectiveUIScale(), settingsUIScaleMin, settingsUIScaleMax)
	}
	if !v.editorFontSize.Dragging() {
		v.editorFontSize.Value = sliderValue(v.settings.EffectiveEditorFontSize(), settingsEditorSizeMin, settingsEditorSizeMax)
	}
	if v.densitySelect != nil {
		v.densitySelect.Selected = densityIndex(v.settings.Density)
	}
	if v.fontSelect != nil {
		v.fontSelect.Selected = fontIndex(v.settings.EditorFont)
	}
	if !v.sshTerminalFontSize.Dragging() {
		v.sshTerminalFontSize.Value = sliderValue(v.settings.EffectiveSSHTerminalFontSize(), settingsTerminalSizeMin, settingsTerminalSizeMax)
	}
	if v.sshTerminalFontSelect != nil {
		v.sshTerminalFontSelect.Selected = fontIndex(v.settings.EffectiveSSHTerminalFont())
	}
	if v.rowLimitSelect != nil {
		v.rowLimitSelect.Selected = rowLimitIndex(v.settings.EffectiveQueryRowLimit())
	}
	if v.schemaPageSelect != nil {
		v.schemaPageSelect.Selected = schemaPageLimitIndex(v.settings.EffectiveSchemaPageLimit())
	}
	if v.monitorIntervalSelect != nil {
		v.monitorIntervalSelect.Selected = monitorIntervalIndex(v.settings.EffectiveMonitorIntervalMS())
	}
	if v.queryTimeoutSelect != nil {
		v.queryTimeoutSelect.Selected = queryTimeoutIndex(v.settings.EffectiveQueryTimeoutSec())
	}
	if v.sessionIdleSelect != nil {
		v.sessionIdleSelect.Selected = sessionIdleIndex(v.settings.EffectiveSessionIdleSec())
	}
	v.notifySSHTerminalSettings()
	v.notifyQuerySettings()
	v.notifyMonitorInterval()
}

// notifyMonitorInterval 把档位下发给两个监控模块（SQL 跟踪与 Oracle 会话监控）。
// 走 effective 读数：低于下限的值不该原样变成 ticker 参数。
func (v *View) notifyMonitorInterval() {
	if v.monitorIntervalChanged == nil {
		return
	}
	v.monitorIntervalChanged(v.settings.WithDefaults().EffectiveMonitorIntervalMS())
}

// notifyQuerySettings 把 SQL 查询那三格档位下发给查询模块：熔断行数、执行超时与
// 页签保持连接。三个回调各自判空而不是共用一个早退——它们由 Shell 分别注册，
// 只注册其中一个时另外两个不该被拦住。
func (v *View) notifyQuerySettings() {
	s := v.settings.WithDefaults()
	if v.queryRowLimitChanged != nil {
		v.queryRowLimitChanged(s.EffectiveQueryRowLimit())
	}
	if v.queryTimeoutChanged != nil {
		v.queryTimeoutChanged(s.EffectiveQueryTimeoutSec())
	}
	if v.sessionIdleChanged != nil {
		v.sessionIdleChanged(s.EffectiveSessionIdleSec())
	}
	if v.schemaPageLimitChanged != nil {
		v.schemaPageLimitChanged(s.EffectiveSchemaPageLimit())
	}
}

func (v *View) notifySSHTerminalSettings() {
	if v.sshTerminalSettingsChanged == nil {
		return
	}
	s := v.settings.WithDefaults()
	v.sshTerminalSettingsChanged(s.EffectiveSSHTerminalFont(), s.EffectiveSSHTerminalFontSize(),
		s.EffectiveSSHTerminalBackground(), s.EffectiveSSHTerminalHighlight())
}

func (v *View) saveSettings() error {
	v.settings = v.settings.WithDefaults()
	return config.SaveAppSettings(v.settings)
}

func (v *View) persistSettings(okMsg, failPrefix string) {
	if err := v.saveSettings(); err != nil {
		v.setStatus(failPrefix + err.Error())
		return
	}
	if okMsg != "" {
		v.setStatus(okMsg)
	}
}

func (v *View) selectSettingsNode(id settingsNodeID) {
	previous := v.settingsNav.selected
	if v.settingsNav.selected != id {
		v.settingsDetailHList.ScrollTo(0)
		v.settingsDetailList.ScrollTo(0)
	}
	v.settingsNav.setSelected(id)
	if previous != id {
		diagnostics.Pickerf("settings.tree.select previous=%d current=%d group=%d", previous, id, v.currentSettingsGroup())
		v.logSettingsContext()
	}
}

func (v *View) currentSettingsGroup() settingsNodeID {
	return groupOfNode(v.settingsNav.selected)
}

func (v *View) layoutSettingsHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.IconText(gtx, th, icons.IconNavSettings, unit.Dp(15), theme.ColorPrimary, "设置", unit.Sp(14), theme.ColorOnSurface, unit.Dp(8))
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "节点配置")
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return lbl.Layout(gtx)
		}),
	)
}

func (v *View) layoutSettingsTree(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	sidebarWidth := gtx.Dp(settingsSectionWidthMin)
	if gtx.Constraints.Max.X >= sidebarWidth {
		gtx.Constraints.Min.X = sidebarWidth
		gtx.Constraints.Max.X = sidebarWidth
	}
	return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		flex := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				// 原型 aside 顶部：p-3 border-b + 图标 + 标题。
				head := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: theme.Pad12, Right: theme.Pad12, Top: theme.Pad10, Bottom: theme.Pad10}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return components.IconText(gtx, th, icons.IconNavSettings, unit.Dp(14), theme.ColorPrimary,
							"系统首选项", theme.FontSmall, theme.ColorOnSurfaceVariant, unit.Dp(6))
					})
				})
				components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, head.Size.Y-1, head.Size.X, head.Size.Y))
				return head
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: theme.Pad8, Right: theme.Pad8, Top: theme.Pad8, Bottom: theme.Pad8}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.layoutTreeGroup(gtx, th, nodeAppearance, icons.IconSun, "外观", v.settingsNav.appearanceOpen)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if !v.settingsNav.appearanceOpen {
								return gio.Dimensions{}
							}
							return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeTheme) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeAccent) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeUIScale) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeDensity) }),
							)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.layoutTreeGroup(gtx, th, nodeEditor, icons.IconCode, "编辑器", v.settingsNav.editorOpen)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if !v.settingsNav.editorOpen {
								return gio.Dimensions{}
							}
							return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeFont) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeFontSize) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeAutoIndent) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeWordWrap) }),
							)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.layoutTreeGroup(gtx, th, nodeDatabase, icons.IconDatabase, "数据库与查询", v.settingsNav.databaseOpen)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if !v.settingsNav.databaseOpen {
								return gio.Dimensions{}
							}
							return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeRowLimit) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeMonitorInterval) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeQueryTimeout) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeSessionIdle) }),
							)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.layoutTreeGroup(gtx, th, nodeGeneral, icons.IconNavSettings, "通用", v.settingsNav.generalOpen)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if !v.settingsNav.generalOpen {
								return gio.Dimensions{}
							}
							return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeExitConfirm) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeCloseConnections) }),
							)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.layoutTreeGroup(gtx, th, nodeSSH, icons.IconNavSsh, "SSH", v.settingsNav.sshOpen)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if !v.settingsNav.sshOpen {
								return gio.Dimensions{}
							}
							return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeSSHTerminalFont) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeSSHTerminalFontSize) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeSSHTerminalBackground) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeSSHTerminalHighlight) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeSSHDownloadPath) }),
							)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.layoutTreeGroup(gtx, th, nodeStorage, icons.IconFolder, "存储与日志", v.settingsNav.storageOpen)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if !v.settingsNav.storageOpen {
								return gio.Dimensions{}
							}
							return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeConfigDir) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeLogPath) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeAPIDebugLog) }),
							)
						}),
					)
				})
			}),
		)
		components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(flex.Size.X-1, 0, flex.Size.X, flex.Size.Y))
		return flex
	})
}

func (v *View) layoutTreeGroup(gtx gio.Context, th *theme.Theme, id settingsNodeID, icon, title string, open bool) gio.Dimensions {
	click := v.settingsNav.click(id)
	if click.Clicked(gtx) {
		diagnostics.Pickerf("settings.tree.group.click node=%d title=%q open_before=%t", id, title, open)
		switch id {
		case nodeAppearance:
			v.settingsNav.appearanceOpen = !v.settingsNav.appearanceOpen
			if v.currentSettingsGroup() != nodeAppearance {
				v.selectSettingsNode(nodeTheme)
			}
		case nodeEditor:
			v.settingsNav.editorOpen = !v.settingsNav.editorOpen
			if v.currentSettingsGroup() != nodeEditor {
				v.selectSettingsNode(nodeFont)
			}
		case nodeDatabase:
			v.settingsNav.databaseOpen = !v.settingsNav.databaseOpen
			if v.currentSettingsGroup() != nodeDatabase {
				v.selectSettingsNode(nodeRowLimit)
			}
		case nodeGeneral:
			v.settingsNav.generalOpen = !v.settingsNav.generalOpen
			if v.currentSettingsGroup() != nodeGeneral {
				v.selectSettingsNode(nodeExitConfirm)
			}
		case nodeSSH:
			v.settingsNav.sshOpen = !v.settingsNav.sshOpen
			if v.currentSettingsGroup() != nodeSSH {
				v.selectSettingsNode(nodeSSHTerminalFont)
			}
		case nodeStorage:
			v.settingsNav.storageOpen = !v.settingsNav.storageOpen
			if v.currentSettingsGroup() != nodeStorage {
				v.selectSettingsNode(nodeConfigDir)
			}
		}
	}
	selected := v.currentSettingsGroup() == id
	hovered := click.Hovered()
	textCol := theme.ColorOnSurfaceVariant
	iconCol := theme.ColorOnSurfaceVariant
	if selected {
		// 文字走主色墨档：选中行的底是 PrimaryHighlight（主色 16% 蒙色），
		// ColorPrimary 当文字在上面只有 4.11（深）/ 4.00（浅，默认蓝色），不达 AA。
		// 图标保持 Primary——图标只要 3:1，且这是 settings/view.go 早已确立的分工。
		textCol = theme.ColorOnPrimaryContainer
		iconCol = theme.ColorPrimary
	}
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		content := func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(7), Bottom: unit.Dp(7)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						chevron := icons.IconChevronRight
						if open {
							chevron = icons.IconChevronDown
						}
						return icons.Draw(gtx, chevron, iconCol, unit.Dp(13))
					}),
					gio.Rigid(gio.Spacer{Width: unit.Dp(7)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return icons.Draw(gtx, icon, iconCol, unit.Dp(16))
					}),
					gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, title)
						lbl.Color = textCol
						lbl.TextSize = unit.Sp(11.5)
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}),
				)
			})
		}
		if hovered {
			return components.RoundedBackground(gtx, theme.ColorHoverControl, 7, content)
		}
		return content(gtx)
	})
}

func (v *View) layoutTreeLeaf(gtx gio.Context, th *theme.Theme, id settingsNodeID) gio.Dimensions {
	click := v.settingsNav.click(id)
	if click.Clicked(gtx) {
		diagnostics.Pickerf("settings.tree.leaf.click node=%d title=%q selected_before=%d", id, selectedNodeTitle(id), v.settingsNav.selected)
		v.selectSettingsNode(id)
	}
	selected := v.settingsNav.selected == id
	hovered := click.Hovered()
	textCol := theme.ColorOnSurfaceVariant
	if selected {
		textCol = theme.ColorOnPrimaryContainer
	}
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		content := func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(38), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				lbl := material.Body1(th.Theme, selectedNodeTitle(id))
				lbl.Color = textCol
				lbl.TextSize = unit.Sp(11)
				return lbl.Layout(gtx)
			})
		}
		if selected {
			return components.RoundedBackground(gtx, theme.ColorPrimaryHighlight, 7, content)
		}
		if hovered {
			return components.RoundedBackground(gtx, theme.ColorHoverControl, 7, content)
		}
		return content(gtx)
	})
}

func (v *View) layoutSettingsDetail(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// 原型 main：bg-darkops-bg 的滚动主区，靠左侧 aside 的边框与色阶分区。
	return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		// Keep padding on the content's leading/top edges. The scroll lists
		// themselves must reach the trailing/bottom edges so their overlay
		// scrollbars are anchored to the detail panel boundary.
		return gio.Inset{Left: unit.Dp(16), Top: unit.Dp(16)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			itemWidth := settingsDetailItemWidth(gtx)
			if v.currentSettingsGroup() == nodeSSH && !v.settingsDiagViewport {
				v.settingsDiagViewport = true
				diagnostics.Pickerf("settings.detail.viewport constraints=%v item_width=%d", gtx.Constraints, itemWidth)
			}
			v.settingsDetailHList.Axis = gio.Horizontal
			hScroll := material.List(th.Theme, &v.settingsDetailHList)
			hScroll.AnchorStrategy = material.Overlay
			hScroll.Track.Color = theme.ColorSurfaceContainerHigh
			hScroll.Indicator.Color = theme.ColorPrimary
			hScroll.Indicator.HoverColor = theme.ColorOnPrimaryContainer
			return hScroll.Layout(gtx, 1, func(gtx gio.Context, index int) gio.Dimensions {
				// layout.List gives horizontal children an unbounded main-axis
				// constraint (1e6px). Reapply the real unified detail width so
				// Flexed controls do not expand into the synthetic constraint.
				gtx.Constraints.Min.X = itemWidth
				gtx.Constraints.Max.X = itemWidth
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.layoutSettingsBreadcrumb(gtx, th)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						return v.layoutSettingsDetailScroll(gtx, th)
					}),
				)
			})
		})
	})
}

func (v *View) layoutSettingsDetailScroll(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.settingsDetailList.Axis = gio.Vertical
	listStyle := material.List(th.Theme, &v.settingsDetailList)
	listStyle.AnchorStrategy = material.Overlay
	listStyle.Track.Color = theme.ColorSurfaceContainerHigh
	listStyle.Indicator.Color = theme.ColorPrimary
	listStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer
	return listStyle.Layout(gtx, 1, func(gtx gio.Context, index int) gio.Dimensions {
		switch v.currentSettingsGroup() {
		case nodeEditor:
			return v.layoutEditorSettings(gtx, th)
		case nodeDatabase:
			return v.layoutDatabaseSettings(gtx, th)
		case nodeGeneral:
			return v.layoutGeneralSettings(gtx, th)
		case nodeSSH:
			return v.layoutSSHSettings(gtx, th)
		case nodeStorage:
			return v.layoutStorageSettings(gtx, th)
		default:
			return v.layoutAppearanceSettings(gtx, th)
		}
	})
}

// settingsDetailItemWidth returns the width used by every settings detail
// page. A narrow viewport keeps the design width so the outer list can expose
// a horizontal scrollbar instead of squeezing its controls.
func settingsDetailItemWidth(gtx gio.Context) int {
	designWidth := gtx.Dp(unit.Dp(settingsDetailDesignWidth))
	if designWidth <= 0 {
		designWidth = settingsDetailDesignWidth
	}
	viewportWidth := gtx.Constraints.Max.X
	if viewportWidth <= 0 || viewportWidth < designWidth {
		return designWidth
	}
	return viewportWidth
}

func (v *View) layoutSettingsBreadcrumb(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	group := selectedGroupTitle(v.settingsNav.selected)
	leaf := selectedNodeTitle(v.settingsNav.selected)
	hint := selectedNodeHint(v.settingsNav.selected)
	title := "设置 / " + group
	if leaf != "" && leaf != group {
		title += " / " + leaf
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, title)
			lbl.Color = theme.ColorOnPrimaryContainer
			lbl.TextSize = unit.Sp(13)
			lbl.Font.Weight = font.SemiBold
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, hint)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return lbl.Layout(gtx)
		}),
	)
}

func (v *View) layoutAppearanceSettings(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "主题", "切换浅色 / 深色界面。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutThemeOptions(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "强调色", "用于按钮、选中态和高亮。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutAccentChoices(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "UI缩放", "调节整体界面大小。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutUIScale(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "界面密度", "调整控件间距与紧凑度。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutDensity(gtx, th) }),
	)
}

func (v *View) layoutEditorSettings(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "字体", "代码编辑器使用所选等宽字体，普通输入框使用统一界面字体。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFont(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "字号", "仅影响代码编辑器文本大小。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutEditorFontSize(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "自动缩进", "回车时沿用当前行缩进。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutEditorToggle(gtx, th, &v.editorAutoIndent, "自动缩进", "回车时保留当前缩进", func(on bool) {
				if v.settings.EditorAutoIndent == nil || *v.settings.EditorAutoIndent != on {
					v.settings.EditorAutoIndent = config.BoolPtr(on)
					v.applyRuntimeSettings()
					v.persistSettings("", "自动缩进已修改，但保存偏好失败: ")
				}
			})
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "自动换行", "多行编辑器按窗口宽度折行显示。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutEditorToggle(gtx, th, &v.editorWordWrap, "自动换行", "长行内容按可见宽度折行", func(on bool) {
				if v.settings.EditorWordWrap != on {
					v.settings.EditorWordWrap = on
					v.applyRuntimeSettings()
					v.persistSettings("", "自动换行已修改，但保存偏好失败: ")
				}
			})
		}),
	)
}

// layoutDatabaseSettings 是「数据库与查询」页：结果集熔断行数 + 监控采集间隔 +
// 执行超时 + 页签保持连接。
func (v *View) layoutDatabaseSettings(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "默认行数上限 (Row Limit)", "新建查询标签的结果集熔断行数，选「不限」返回全部数据。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutQueryRowLimit(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Caption(th.Theme, "改动即时生效：已打开的页签在下一次执行时按新上限读取。排序、导出和复制都只覆盖已读回的行。")
			lbl.Color = theme.ColorOnSurfaceVariant
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "对象树每次加载 (Object Browser Page)", "分类文件夹（表／视图／函数／存储过程）一次取回多少条；选「全部」一次取完。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSchemaPageLimit(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Caption(th.Theme, "改动即时生效：只装了一页的分类会退回未加载，下次展开按新档取。选「全部」时一次取完，几千张表的大库首次展开会明显变慢（旧版服务器没有分页语法，任何档位都是一次取完）。")
			lbl.Color = theme.ColorOnSurfaceVariant
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "监控采集间隔 (Monitor Interval)", "SQL 跟踪与 Oracle 会话监控向服务器取数的频率。间隔越短，服务端读放大越高。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutMonitorInterval(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Caption(th.Theme, "正在捕获的会话按原间隔继续，下一次点「捕获」时按新档位。间隔低于 1 秒时，SQL 跟踪的服务端派发延迟一起降到「尽快派发」。")
			lbl.Color = theme.ColorOnSurfaceVariant
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "执行超时 (Query Timeout)", "一次执行从点「执行」到结果回投最多等多少秒。到期后这一页放回可用，不再干等。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutQueryTimeout(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Caption(th.Theme, "算的是整次点击而不是每条语句；服务端不一定跟着停（驱动不认取消的那段路只能不再等）。选「不超时」即恢复旧行为。")
			lbl.Color = theme.ColorOnSurfaceVariant
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "页签保持连接 (Tab Session)", "每个查询页签独占一条数据库连接，空闲多久之后回收。正在执行的那一条不会被回收掐断。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSessionIdle(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Caption(th.Theme, "留着才留得住临时表与会话设置，也不用每次重新登录；选「不保持」恢复旧行为——每次执行结束就断开。挂着的每条会话都是服务端的一个连接，按会话计许可的实例要留意这一档。")
			lbl.Color = theme.ColorOnSurfaceVariant
			return lbl.Layout(gtx)
		}),
	)
}

// layoutSessionIdle 是「页签保持连接」那一行：档位由 sessionIdleIndex 从偏好回灌，
// 所以这里与偏好比对而不是与上一帧的下标比对（layoutQueryTimeout 同形）。
func (v *View) layoutSessionIdle(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.sessionIdleSelect == nil {
		return gio.Dimensions{}
	}
	dims := v.sessionIdleSelect.Layout(gtx, th)
	if sec := sessionIdleValue(v.sessionIdleSelect.Selected); v.settings.SessionIdleSec == nil || *v.settings.SessionIdleSec != sec {
		v.settings.SessionIdleSec = config.IntPtr(sec)
		v.applyRuntimeSettings()
		v.persistSettings("页签保持连接已更新，偏好已保存", "页签保持连接已修改，但保存偏好失败: ")
	}
	return dims
}

// layoutQueryTimeout 是「执行超时」那一行：档位由 queryTimeoutIndex 从偏好回灌，
// 所以这里与偏好比对而不是与上一帧的下标比对（layoutQueryRowLimit 同形）。
func (v *View) layoutQueryTimeout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.queryTimeoutSelect == nil {
		return gio.Dimensions{}
	}
	dims := v.queryTimeoutSelect.Layout(gtx, th)
	if sec := queryTimeoutValue(v.queryTimeoutSelect.Selected); v.settings.QueryTimeoutSec == nil || *v.settings.QueryTimeoutSec != sec {
		v.settings.QueryTimeoutSec = config.IntPtr(sec)
		v.applyRuntimeSettings()
		v.persistSettings("执行超时已更新，偏好已保存", "执行超时已修改，但保存偏好失败: ")
	}
	return dims
}

// layoutMonitorInterval 是「监控采集间隔」那一行：档位由 monitorIntervalIndex 从偏好
// 回灌，所以这里与偏好比对而不是与上一帧的下标比对（layoutQueryRowLimit 同形）。
func (v *View) layoutMonitorInterval(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.monitorIntervalSelect == nil {
		return gio.Dimensions{}
	}
	dims := v.monitorIntervalSelect.Layout(gtx, th)
	if ms := monitorIntervalValue(v.monitorIntervalSelect.Selected); v.settings.MonitorIntervalMS == nil || *v.settings.MonitorIntervalMS != ms {
		v.settings.MonitorIntervalMS = config.IntPtr(ms)
		v.applyRuntimeSettings()
		v.persistSettings("监控采集间隔已更新，偏好已保存", "监控采集间隔已修改，但保存偏好失败: ")
	}
	return dims
}

func (v *View) layoutQueryRowLimit(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.rowLimitSelect == nil {
		return gio.Dimensions{}
	}
	dims := v.rowLimitSelect.Layout(gtx, th)
	// 与偏好比对而不是与上一帧的下标比对：档位由 rowLimitIndex 从设置回灌，
	// 任何一侧变化都会在这里收敛，不需要「变化前快照」那种易漏的写法。
	if limit := rowLimitValue(v.rowLimitSelect.Selected); v.settings.QueryRowLimit == nil || *v.settings.QueryRowLimit != limit {
		v.settings.QueryRowLimit = config.IntPtr(limit)
		v.applyRuntimeSettings()
		v.persistSettings("默认行数上限已更新，偏好已保存", "默认行数上限已修改，但保存偏好失败: ")
	}
	return dims
}

// layoutSchemaPageLimit 画「对象树每次加载」的档位下拉。与偏好比对而不是与上一帧的
// 下标比对：档位由 schemaPageLimitIndex 从设置回灌，任何一侧变化都在这里收敛
// （与 layoutQueryRowLimit 同形）。
func (v *View) layoutSchemaPageLimit(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.schemaPageSelect == nil {
		return gio.Dimensions{}
	}
	dims := v.schemaPageSelect.Layout(gtx, th)
	if limit := schemaPageLimitValue(v.schemaPageSelect.Selected); v.settings.SchemaPageLimit == nil || *v.settings.SchemaPageLimit != limit {
		v.settings.SchemaPageLimit = config.IntPtr(limit)
		v.applyRuntimeSettings()
		v.persistSettings("对象树每次加载已更新，偏好已保存", "对象树每次加载已修改，但保存偏好失败: ")
	}
	return dims
}

func (v *View) layoutGeneralSettings(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "通用", "保留原有全局偏好。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutConfirmOnExit(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutCloseConnections(gtx, th) }),
	)
}

func (v *View) layoutSSHSettings(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if !v.settingsDiagSSHBegin {
		v.settingsDiagSSHBegin = true
		diagnostics.Pickerf("settings.detail.ssh.begin constraints=%v", gtx.Constraints)
	}
	started := time.Now()
	dims := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "终端字体", "SSH 终端使用所选等宽字体。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSSHTerminalFont(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "终端字号", "调整 SSH 终端文字大小。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSSHTerminalFontSize(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "终端背景主题", "跟随当前界面主题，或固定使用深色 / 浅色终端。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSSHTerminalBackground(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "本地着色", "远端没发色的输出（默认提示符、报错文字）由本机补上颜色。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutEditorToggle(gtx, th, &v.sshTerminalHighlight, "终端本地着色", "提示符取蓝，报错 / 告警 / 成功关键字取红黄绿；远端 ANSI 颜色优先", func(on bool) {
				if v.settings.SSHTerminalHighlight == nil || *v.settings.SSHTerminalHighlight != on {
					v.settings.SSHTerminalHighlight = config.BoolPtr(on)
					v.applyRuntimeSettings()
					v.persistSettings("", "终端本地着色已修改，但保存偏好失败: ")
				}
			})
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "下载路径", "SFTP 下载文件和目录时使用的本地保存位置。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSSHDownloadPath(gtx, th)
		}),
	)
	if !v.settingsDiagSSHDone {
		v.settingsDiagSSHDone = true
		diagnostics.Pickerf("settings.detail.ssh.end elapsed_ms=%d size=%v", time.Since(started).Milliseconds(), dims.Size)
	}
	return dims
}

func (v *View) layoutSSHTerminalFont(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.sshTerminalFontSelect == nil {
		return gio.Dimensions{}
	}
	before := v.sshTerminalFontSelect.Selected
	dims := v.sshTerminalFontSelect.Layout(gtx, th)
	if before != v.sshTerminalFontSelect.Selected {
		v.settings.SSHTerminalFont = fontValue(v.sshTerminalFontSelect.Selected)
		v.applyRuntimeSettings()
		v.persistSettings("SSH 终端字体已更新，偏好已保存", "SSH 终端字体已修改，但保存偏好失败: ")
	}
	return dims
}

func (v *View) layoutSSHTerminalFontSize(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if !v.sshTerminalFontSize.Dragging() {
		v.sshTerminalFontSize.Value = sliderValue(v.settings.EffectiveSSHTerminalFontSize(), settingsTerminalSizeMin, settingsTerminalSizeMax)
	}
	current := sliderActual(v.sshTerminalFontSize.Value, settingsTerminalSizeMin, settingsTerminalSizeMax)
	if current != v.settings.SSHTerminalFontSize {
		v.settings.SSHTerminalFontSize = current
		v.applyRuntimeSettings()
		v.persistSettings("SSH 终端字号已更新，偏好已保存", "SSH 终端字号已修改，但保存偏好失败: ")
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(220)
			s := material.Slider(th.Theme, &v.sshTerminalFontSize)
			s.Color = theme.ColorPrimary
			return s.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, fmt.Sprintf("%.1f sp", current))
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return lbl.Layout(gtx)
		}),
	)
}

func sshTerminalBackgroundColors(value string) (bg, fg color.NRGBA) {
	switch value {
	case config.SSHTerminalBackgroundDark:
		p := theme.DarkPalette()
		return p.TerminalSurface, p.OnSurface
	case config.SSHTerminalBackgroundLight:
		p := theme.LightPalette()
		return p.TerminalSurface, p.OnSurface
	default:
		return theme.ColorTerminalSurface, theme.ColorOnSurface
	}
}

func (v *View) layoutSSHTerminalBackground(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if len(v.sshTerminalBackgrounds) == 0 {
		return gio.Dimensions{}
	}
	children := make([]gio.FlexChild, 0, len(v.sshTerminalBackgrounds)*2)
	for i := range v.sshTerminalBackgrounds {
		idx := i
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSSHTerminalBackgroundCard(gtx, th, idx)
		}))
		if i != len(v.sshTerminalBackgrounds)-1 {
			children = append(children, gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout))
		}
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, children...)
}

func (v *View) layoutSSHTerminalBackgroundCard(gtx gio.Context, th *theme.Theme, idx int) gio.Dimensions {
	if idx < 0 || idx >= len(v.sshTerminalBackgrounds) {
		return gio.Dimensions{}
	}
	opt := &v.sshTerminalBackgrounds[idx]
	if opt.click.Clicked(gtx) {
		v.settings.SSHTerminalBackground = opt.value
		v.applyRuntimeSettings()
		v.persistSettings("SSH 终端背景已更新，偏好已保存", "SSH 终端背景已修改，但保存偏好失败: ")
	}
	selected := v.settings.EffectiveSSHTerminalBackground() == opt.value
	bg, fg := sshTerminalBackgroundColors(opt.value)
	border := theme.ColorOutlineVariant
	titleCol := theme.ColorOnSurface
	hintCol := theme.ColorOnSurfaceVariant
	if selected {
		border = theme.ColorPrimary
		titleCol = theme.ColorOnPrimaryContainer
		hintCol = theme.ColorOnPrimaryContainer
	}
	return opt.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		// 三档底色同下拉框：选中用主题色 PrimaryContainer，鼠标经过用 HoverControl，
		// 中性 SecondaryContainer 不再充当「当前值」的高亮。
		cardBg, _ := components.OptionVisual(selected, opt.click.Hovered())
		cardW := gtx.Dp(150)
		cardH := gtx.Dp(82)
		if gtx.Constraints.Max.X > 0 && cardW > gtx.Constraints.Max.X {
			cardW = gtx.Constraints.Max.X
		}
		gtx.Constraints.Min.X = cardW
		gtx.Constraints.Max.X = cardW
		gtx.Constraints.Min.Y = cardH
		gtx.Constraints.Max.Y = cardH
		return components.Card(gtx, cardBg, border, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(9), Bottom: unit.Dp(9)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						previewH := gtx.Dp(28)
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						gtx.Constraints.Min.Y = previewH
						gtx.Constraints.Max.Y = previewH
						return components.RoundedBackground(gtx, bg, gtx.Dp(6), func(gtx gio.Context) gio.Dimensions {
							return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, "Aa")
								lbl.Color = fg
								lbl.TextSize = unit.Sp(12)
								lbl.Font.Weight = font.SemiBold
								return lbl.Layout(gtx)
							})
						})
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(5)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, opt.label)
						lbl.Color = titleCol
						lbl.TextSize = unit.Sp(11.5)
						lbl.Font.Weight = font.SemiBold
						lbl.MaxLines = 1
						return lbl.Layout(gtx)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, opt.hint)
						lbl.Color = hintCol
						lbl.TextSize = unit.Sp(9.5)
						lbl.MaxLines = 1
						return lbl.Layout(gtx)
					}),
				)
			})
		})
	})
}

func (v *View) layoutSSHDownloadPath(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if !v.settingsDiagPathBegin {
		v.settingsDiagPathBegin = true
		diagnostics.Pickerf("settings.detail.ssh.path.begin constraints=%v path_len=%d", gtx.Constraints, len(v.sshDownloadPath.Editor.Text()))
	}
	if v.sshBrowseFolderBtn != nil {
		v.sshBrowseFolderBtn.Disabled = v.folderPickerBusy()
	}
	current := strings.TrimSpace(v.sshDownloadPath.Editor.Text())
	if current != v.sshDownloadPathLast {
		v.sshDownloadPathLast = current
		v.settings.SSHDownloadPath = current
		diagnostics.Pickerf("settings.detail.ssh.path.persist.begin path_len=%d", len(current))
		if err := v.saveSettings(); err != nil {
			v.setStatus("SSH 下载路径已修改，但保存偏好失败: " + err.Error())
			diagnostics.Pickerf("settings.detail.ssh.path.persist.error error=%v", err)
		} else {
			v.setStatus("SSH 下载路径已更新，偏好已保存")
			diagnostics.Pickerf("settings.detail.ssh.path.persist.done")
		}
		if v.sshDownloadPathChanged != nil {
			v.sshDownloadPathChanged(v.settings.EffectiveSSHDownloadPath())
		}
	}
	// The SSH download path row is intentionally narrower than the detail
	// page. Keep this constraint local so other settings retain their layout.
	rowWidth := gtx.Constraints.Max.X
	if rowWidth <= 0 {
		rowWidth = gtx.Constraints.Min.X
	}
	if rowWidth > 1 {
		rowWidth /= 2
		gtx.Constraints.Min.X = rowWidth
		gtx.Constraints.Max.X = rowWidth
	}
	started := time.Now()
	dims := gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return v.sshDownloadPath.Layout(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if v.sshBrowseFolderBtn == nil {
				return gio.Dimensions{}
			}
			return v.sshBrowseFolderBtn.Layout(gtx, th)
		}),
	)
	if !v.settingsDiagPathDone {
		v.settingsDiagPathDone = true
		diagnostics.Pickerf("settings.detail.ssh.path.end elapsed_ms=%d size=%v", time.Since(started).Milliseconds(), dims.Size)
	}
	return dims
}

func (v *View) layoutSectionHeader(gtx gio.Context, th *theme.Theme, title, hint string) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, title)
			lbl.Color = theme.ColorOnPrimaryContainer
			lbl.TextSize = unit.Sp(12.5)
			lbl.Font.Weight = font.SemiBold
			return lbl.Layout(gtx)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if hint == "" {
				return gio.Dimensions{}
			}
			lbl := material.Body1(th.Theme, hint)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return lbl.Layout(gtx)
		}),
	)
}

func (v *View) layoutThemeOptions(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutThemeCardSized(gtx, th, 0) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutThemeCardSized(gtx, th, 1) }),
	)
}

func (v *View) layoutThemeCardSized(gtx gio.Context, th *theme.Theme, idx int) gio.Dimensions {
	cardW := gtx.Dp(240)
	gtx.Constraints.Min.X = cardW
	if gtx.Constraints.Max.X > cardW {
		gtx.Constraints.Max.X = cardW
	}
	return v.layoutThemeCard(gtx, th, idx)
}

func (v *View) layoutAccentChoices(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if len(v.accentOptions) == 0 {
		return gio.Dimensions{}
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, v.accentChoiceChildren(gtx, th)...)
}

func (v *View) accentChoiceChildren(gtx gio.Context, th *theme.Theme) []gio.FlexChild {
	children := make([]gio.FlexChild, 0, len(v.accentOptions)*2)
	for i := range v.accentOptions {
		idx := i
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutAccentChoice(gtx, th, idx)
		}))
		if i != len(v.accentOptions)-1 {
			children = append(children, gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout))
		}
	}
	return children
}

func (v *View) layoutAccentChoice(gtx gio.Context, th *theme.Theme, idx int) gio.Dimensions {
	if idx < 0 || idx >= len(v.accentOptions) {
		return gio.Dimensions{}
	}
	opt := &v.accentOptions[idx]
	click := &opt.click
	if click.Clicked(gtx) {
		v.settings.Accent = opt.value
		v.applyRuntimeSettings()
		v.persistSettings("强调色已更新，偏好已保存", "强调色已更新，但保存偏好失败: ")
	}
	selected := v.settings.EffectiveAccent() == opt.value
	bg := theme.AccentColor(theme.CurrentMode(), opt.value)
	border := theme.ColorOutlineVariant
	textCol := theme.ColorOnPrimary
	if selected {
		border = theme.ColorPrimary
	} else if click.Hovered() {
		// 这张卡的底色本身就是要展示的强调色，换成 OptionVisual 的悬停灰会把样本盖掉，
		// 所以划过的反馈走描边提亮（原型同一处是 hover:scale-105，Gio 没有可用的缩放变换）。
		border = theme.ColorOnSurface
	}
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.Card(gtx, bg, border, func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(92)
			gtx.Constraints.Min.Y = gtx.Dp(64)
			return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, opt.label)
						lbl.Color = textCol
						lbl.TextSize = unit.Sp(12)
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lblText := "点击切换"
						if selected {
							lblText = "当前"
						}
						lbl := material.Body1(th.Theme, lblText)
						lbl.Color = textCol
						lbl.TextSize = unit.Sp(9.5)
						return lbl.Layout(gtx)
					}),
				)
			})
		})
	})
}

func (v *View) layoutUIScale(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.uiScale.Dragging() {
	} else {
		v.uiScale.Value = sliderValue(v.settings.EffectiveUIScale(), settingsUIScaleMin, settingsUIScaleMax)
	}
	current := sliderActual(v.uiScale.Value, settingsUIScaleMin, settingsUIScaleMax)
	if current != v.settings.UIScale {
		v.settings.UIScale = current
		v.applyRuntimeSettings()
		v.persistSettings("", "UI缩放已修改，但保存偏好失败: ")
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(220)
			s := material.Slider(th.Theme, &v.uiScale)
			s.Color = theme.ColorPrimary
			return s.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, fmt.Sprintf("%.2f x", current))
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return lbl.Layout(gtx)
		}),
	)
}

func (v *View) layoutDensity(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.densitySelect == nil {
		return gio.Dimensions{}
	}
	before := v.densitySelect.Selected
	dims := v.densitySelect.Layout(gtx, th)
	if before != v.densitySelect.Selected {
		v.settings.Density = densityValue(v.densitySelect.Selected)
		v.applyRuntimeSettings()
		v.persistSettings("界面密度已更新，偏好已保存", "界面密度已修改，但保存偏好失败: ")
	}
	return dims
}

func (v *View) layoutFont(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.fontSelect == nil {
		return gio.Dimensions{}
	}
	before := v.fontSelect.Selected
	dims := v.fontSelect.Layout(gtx, th)
	if before != v.fontSelect.Selected {
		v.settings.EditorFont = fontValue(v.fontSelect.Selected)
		v.applyRuntimeSettings()
		v.persistSettings("编辑器字体已更新，偏好已保存", "编辑器字体已修改，但保存偏好失败: ")
	}
	return dims
}

func (v *View) layoutEditorFontSize(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.editorFontSize.Dragging() {
	} else {
		v.editorFontSize.Value = sliderValue(v.settings.EffectiveEditorFontSize(), settingsEditorSizeMin, settingsEditorSizeMax)
	}
	current := sliderActual(v.editorFontSize.Value, settingsEditorSizeMin, settingsEditorSizeMax)
	if current != v.settings.EditorFontSize {
		v.settings.EditorFontSize = current
		v.applyRuntimeSettings()
		v.persistSettings("", "字号已修改，但保存偏好失败: ")
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(220)
			s := material.Slider(th.Theme, &v.editorFontSize)
			s.Color = theme.ColorPrimary
			return s.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, fmt.Sprintf("%.1f sp", current))
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return lbl.Layout(gtx)
		}),
	)
}

// layoutEditorToggle 画一行「勾选框 + 副标题」。onChange 可以为 nil：那种行自己
// 与偏好比对后落盘（layoutAPIDebugLog 同形），勾一格不该有两条写入路径。
func (v *View) layoutEditorToggle(gtx gio.Context, th *theme.Theme, state *widget.Bool, label, hint string, onChange func(bool)) gio.Dimensions {
	if state == nil {
		return gio.Dimensions{}
	}
	value := state.Value
	dims := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.CheckBox(gtx, th, state, label, components.CheckBoxStyle{})
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if hint == "" {
				return gio.Dimensions{}
			}
			lbl := material.Body1(th.Theme, hint)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return gio.Inset{Left: unit.Dp(32), Top: unit.Dp(2)}.Layout(gtx, lbl.Layout)
		}),
	)
	if state.Value != value && onChange != nil {
		onChange(state.Value)
	}
	return dims
}
