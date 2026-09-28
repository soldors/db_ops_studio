// Package settings 实现模块 6：全局连接与环境配置中心。
package settings

import (
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"image"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql" // 纯 Go MySQL 驱动
	_ "github.com/lib/pq"                        // 纯 Go PostgreSQL 驱动
	_ "github.com/microsoft/go-mssqldb"          // 纯 Go MSSQL 驱动
	_ "github.com/sijms/go-ora/v2"               // 纯 Go Oracle 驱动
	"golang.org/x/crypto/ssh"

	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/modules/ssh_terminal"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

type formField interface {
	Layout(gio.Context, *theme.Theme) gio.Dimensions
}

// sslFileTarget 标记一次原生文件选择的结果该回填到哪一格。三格共用一个 channel，
// 所以结果里必须带着去处。
type sslFileTarget uint8

const (
	sslFileRootCert sslFileTarget = iota
	sslFileClientCert
	sslFileClientKey
)

type sslFileResult struct {
	target sslFileTarget
	path   string
	err    error
}

func newSSLPathRow(placeholder, buttonHint string) sslPathRow {
	row := sslPathRow{Editor: components.TextField{Placeholder: placeholder}}
	row.Editor.Editor.SingleLine = true
	row.Btn = components.NewIconButton(icons.IconFile, buttonHint)
	row.Btn.Ghost = true
	return row
}

// sslPathRow 是「路径输入框 + 原生浏览按钮」的一格，实现 formField 所以能直接塞进
// formRow 的两列式布局。浏览按钮**不挂 OnClick**：原生选择器不能从 IconButton.Layout
// 的调用栈启动（见 NewView 里 SSH 下载目录那条注释），点击在 processButtons 里先于布局消费。
type sslPathRow struct {
	Editor components.TextField
	Btn    *components.IconButton
}

func (r *sslPathRow) setText(s string) { r.Editor.Editor.SetText(s) }

func (r *sslPathRow) text() string { return strings.TrimSpace(r.Editor.Editor.Text()) }

// Layout 必须是**指针接收者**：widget.Editor 在 Layout 期间把用户敲进去的字累积在
// 自己身上，值接收者会让每帧都改在一份拷贝上，界面看着能打字、实际一个字都没存下。
func (r *sslPathRow) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return r.Editor.Layout(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if r.Btn == nil {
				return gio.Dimensions{}
			}
			return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return r.Btn.Layout(gtx, th) }),
			)
		}),
	)
}

// sslCheckField 把 widget.Bool 接进 formField：它的 Layout 收的是 *material.Theme，
// 而 formField 要的是本包那层 *theme.Theme 包装。
type sslCheckField struct {
	state *widget.Bool
	label string
}

func (c sslCheckField) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if c.state == nil {
		return gio.Dimensions{}
	}
	return components.CheckBox(gtx, th, c.state, c.label, components.CheckBoxStyle{})
}

// Category 是设置中心左侧的资产分类。
type Category uint8

const (
	CategoryDB Category = iota
	CategorySSH
	CategoryAPI
	// CategoryGlobal 全局设置（外观主题等应用级偏好）。
	CategoryGlobal
)

// themeOption 是全局设置中的单个主题选项。
type themeOption struct {
	mode  theme.Mode
	label string
	hint  string
	icon  string
	click widget.Clickable
}

// sshTerminalBackgroundOption 是 SSH 终端背景模式选择卡片。
// 卡片使用主题容器色，内部色块预览终端实际背景，避免整张卡片被黑白色铺满。
type sshTerminalBackgroundOption struct {
	value string
	label string
	hint  string
	click widget.Clickable
}

// View 是模块 6 的 Gio 视图。
type View struct {
	category    Category
	store       *config.ProfileStore
	profiles    []config.ConnectionProfile
	selected    int
	status      string
	statusSetAt time.Time

	// profilesErr 记下启动时读取配置的失败原因。非空即代表内存里的 profiles 是
	// 「没能读出来」而不是「确实没有」，此时落盘会把磁盘上仍完好的凭据整体覆盖掉，
	// 所以 persist 必须拒绝写入，这条告警也必须一直显示着。
	profilesErr string

	DBTab     *components.Chip
	SSHTab    *components.Chip
	APITab    *components.Chip
	GlobalTab *components.Chip

	NewItem *components.Button
	Delete  *components.Button
	Test    *components.Button
	Save    *components.Button

	confirmDelete      bool
	confirmDeleteModal components.ModalDialog
	confirmCancel      *components.Button
	confirmOK          *components.Button

	Grid *components.DataGrid

	Alias  components.TextField
	Engine *components.SelectBox
	// SSL 分区只在引擎是 PostgreSQL / MSSQL 时出现（见 layoutFields）。
	// SSLEnabled 是「这条连接要不要加密」的唯一开关：取消勾选时 SSLMode 的档位与
	// 三个证书路径都**不下发**，但界面上的值保留，来回切不丢已填的路径。
	// 勾选后 SSLMode 只有 require/verify-ca/verify-full 三档——把 disable 放进下拉
	// 会造出「勾了 SSL 却选了不加密」的矛盾态。
	SSLEnabled    widget.Bool
	SSLMode       *components.SelectBox
	SSLTrustCert  widget.Bool
	SSLRootCert   sslPathRow
	SSLCert       sslPathRow
	SSLKey        sslPathRow
	sslFileCh     chan sslFileResult
	sslFileOpen   bool
	chooseSSLFile func() (string, error)
	Host          components.TextField
	Port          components.TextField
	Username      components.TextField
	Password      components.TextField
	Database      components.TextField
	BaseURL       components.TextField
	Token         components.TextField

	settings                   config.AppSettings
	settingsNav                settingsNodeState
	settingsDetailList         widget.List
	settingsDetailHList        widget.List
	uiScale                    widget.Float
	editorFontSize             widget.Float
	densitySelect              *components.SelectBox
	fontSelect                 *components.SelectBox
	sshTerminalFontSelect      *components.SelectBox
	rowLimitSelect             *components.SelectBox
	schemaPageSelect           *components.SelectBox
	monitorIntervalSelect      *components.SelectBox
	queryTimeoutSelect         *components.SelectBox
	sessionIdleSelect          *components.SelectBox
	sshTerminalFontSize        widget.Float
	accentOptions              []accentChoice
	confirmOnExit              widget.Bool
	closeConnections           widget.Bool
	editorAutoIndent           widget.Bool
	editorWordWrap             widget.Bool
	sshTerminalHighlight       widget.Bool
	themeOptions               []themeOption
	sshTerminalBackgrounds     []sshTerminalBackgroundOption
	sshDownloadPath            components.TextField
	sshDownloadPathLast        string
	sshBrowseFolderBtn         *components.IconButton
	sshFolder                  *folderPicker
	folderPickers              []*folderPicker
	logDirPath                 components.TextField
	logDirPathLast             string
	logDirBrowseBtn            *components.IconButton
	logDirFolder               *folderPicker
	openConfigDirBtn           *components.IconButton
	apiDebugLog                widget.Bool
	sshDownloadPathChanged     func(string)
	sshTerminalSettingsChanged func(font string, size float32, background string, highlight bool)
	queryRowLimitChanged       func(int)
	schemaPageLimitChanged     func(int)
	queryTimeoutChanged        func(int)
	sessionIdleChanged         func(int)
	monitorIntervalChanged     func(int)
	settingsDiagContext        string
	settingsDiagSSHBegin       bool
	settingsDiagSSHDone        bool
	settingsDiagViewport       bool
	settingsDiagPathBegin      bool
	settingsDiagPathDone       bool
	invalidate                 func()
}

// NewView 创建设置中心视图，并从 %APPDATA%\DBOpsStudio2026\app_config.enc 加载数据。
func NewView() *View {
	v := &View{
		category: CategoryDB,

		DBTab:     components.NewChip("数据库连接库", icons.IconNavQuery),
		SSHTab:    components.NewChip("SSH 主机凭据", icons.IconNavSsh),
		APITab:    components.NewChip("API 环境变量", icons.IconNavApi),
		GlobalTab: components.NewChip("全局设置", icons.IconNavSettings),

		NewItem: components.NewButton("新建连接项", icons.IconPlus, components.ButtonFilled),
		Delete:  components.NewButton("删除", icons.IconTrash, components.ButtonTonal),
		Test:    components.NewButton("测试连接", icons.IconZap, components.ButtonTonal),
		Save:    components.NewButton("保存配置", icons.IconSave, components.ButtonFilled),

		confirmCancel: components.NewButton("取消", icons.IconX, components.ButtonTonal),
		confirmOK:     components.NewButton("确认", icons.IconCheck, components.ButtonFilled),

		Engine: components.NewSelectBox(engineLabels(config.DatabaseProfileTypes), ""),

		Alias:    components.TextField{Placeholder: "例如：生产-ERP主库"},
		Host:     components.TextField{Placeholder: "主机名或 IP"},
		Port:     components.TextField{Placeholder: "端口"},
		Username: components.TextField{Placeholder: "用户名"},
		Password: components.TextField{Placeholder: "••••••••"},
		Database: components.TextField{Placeholder: "数据库名 / Service Name"},
		BaseURL:  components.TextField{Placeholder: "https://api.example.com"},
		Token:    components.TextField{Placeholder: "Bearer Token / 环境令牌"},
	}
	v.SSLMode = components.NewSelectBox(sslModeLabels(), "")
	v.SSLRootCert = newSSLPathRow(`证书文件，如 C:\certs\server-ca.pem`, "选择证书文件")
	v.SSLCert = newSSLPathRow(`客户端证书 (.pem)`, "选择客户端证书文件")
	v.SSLKey = newSSLPathRow(`客户端私钥 (.key/.pem)`, "选择客户端私钥文件")
	v.sslFileCh = make(chan sslFileResult, 1)
	v.chooseSSLFile = ssh_terminal.ChooseLocalFile

	v.Engine.OnChange = func(index int) {
		// 用户在下拉里换引擎要把 SSL 分区整体复位：那一格是「这一条资产的加密配置」，
		// 不是跨引擎的草稿。不复位会串台——勾过的 PG 切到 MSSQL，collectSSLOptions 读到
		// 的还是勾选态，于是替 MSSQL 写出 encrypt=mandatory：对没开 TLS 的实例等于直接连不上，
		// 正是 §6.12.9 里 lib/pq 那个 require 缺省踩的同一个坑。
		v.resetSSLForm()
		if strings.TrimSpace(v.Port.Editor.Text()) != "" {
			return
		}
		typ, err := engineTypeAt(index)
		if err != nil {
			return
		}
		if port := engineDefaultPort(typ); port != 0 {
			v.Port.Editor.SetText(strconv.Itoa(port))
		}
	}
	v.Password.Editor.Mask = '●'
	v.Token.Editor.Mask = '●'
	v.settings = config.LoadAppSettings().WithDefaults()
	v.confirmOnExit.Value = v.settings.ConfirmOnExit
	v.closeConnections.Value = v.settings.EffectiveCloseConnectionsOnExit()
	v.settingsNav.init()
	v.settingsDetailList.Axis = gio.Vertical
	v.settingsDetailHList.Axis = gio.Horizontal
	v.uiScale.Value = sliderValue(v.settings.UIScale, settingsUIScaleMin, settingsUIScaleMax)
	v.editorFontSize.Value = sliderValue(v.settings.EditorFontSize, settingsEditorSizeMin, settingsEditorSizeMax)
	v.sshTerminalFontSize.Value = sliderValue(v.settings.EffectiveSSHTerminalFontSize(), settingsTerminalSizeMin, settingsTerminalSizeMax)
	v.sshFolder = v.registerFolderPicker(newFolderPicker("ssh", "SSH 下载目录", func(path string) {
		v.sshDownloadPath.Editor.SetText(path)
	}))
	v.sshDownloadPath.Placeholder = `本地下载目录，如 C:\Users\admin\Downloads\DBOpsStudio`
	v.sshDownloadPath.Editor.SingleLine = true
	v.sshDownloadPathLast = v.settings.EffectiveSSHDownloadPath()
	v.sshDownloadPath.Editor.SetText(v.sshDownloadPathLast)
	v.sshBrowseFolderBtn = components.NewIconButton(icons.IconFolder, "选择 SSH 下载目录")
	v.sshBrowseFolderBtn.Ghost = true
	// 保持原有的图标按钮与悬停提示设计；点击事件在 Layout 前统一消费，
	// 避免原生模态选择器阻塞 Gio 当前帧。
	// 原生选择器不能从 IconButton.Layout 的调用栈启动，否则系统模态
	// 消息循环可能与 Gio 当前帧重叠，表现为主窗口卡死。

	// 「日志存放位置」复用同一套选目录接线：按钮只回填编辑框，
	// 校验与落盘走 layoutLogDirRow 那一条路径，两个入口不会写出两种值。
	v.logDirFolder = v.registerFolderPicker(newFolderPicker("log_dir", "日志目录", func(path string) {
		v.logDirPath.Editor.SetText(path)
	}))
	v.logDirPath.Placeholder = "留空则用默认目录（与配置目录同一处）"
	v.logDirPath.Editor.SingleLine = true
	v.logDirPathLast = v.settings.EffectiveLogDir()
	v.logDirPath.Editor.SetText(v.logDirPathLast)
	v.logDirBrowseBtn = components.NewIconButton(icons.IconFolder, "选择日志目录")
	v.logDirBrowseBtn.Ghost = true
	v.openConfigDirBtn = components.NewIconButton(icons.IconFolder, "在资源管理器中打开配置目录")
	v.openConfigDirBtn.Ghost = true
	v.apiDebugLog.Value = v.settings.APIDebugLog

	v.initStore()

	v.DBTab.OnClick = func() { v.switchCategory(CategoryDB) }
	v.SSHTab.OnClick = func() { v.switchCategory(CategorySSH) }
	v.APITab.OnClick = func() { v.switchCategory(CategoryAPI) }
	v.GlobalTab.OnClick = func() { v.switchCategory(CategoryGlobal) }
	v.NewItem.OnClick = v.newProfile
	v.Delete.OnClick = v.askDelete
	v.confirmCancel.OnClick = func() { v.confirmDelete = false }
	v.confirmOK.OnClick = func() { v.confirmDelete = false; v.performDelete() }
	v.Test.OnClick = v.testSelected
	v.Save.OnClick = v.saveSelected

	v.Grid = components.NewDataGrid(nil, nil)
	v.Grid.OnRowClick = v.selectRow

	v.themeOptions = []themeOption{
		{mode: theme.ModeLight, label: "Slate Pro（冷灰浅调）", hint: "高对比冷灰白 · 日间办公与报表", icon: icons.IconSun},
		{mode: theme.ModeDark, label: "Dark Ops（工业曜黑）", hint: "#08090D 冷曜基底 · 长时盯盘", icon: icons.IconMoon},
	}
	v.densitySelect = components.NewSelectBox([]string{"舒适", "紧凑", "宽松"}, "")
	v.densitySelect.Width = unit.Dp(settingsDetailSelectWidth)
	v.fontSelect = components.NewSelectBox([]string{"Consolas", "JetBrains Mono", "Cascadia Mono", "Courier New"}, "")
	v.fontSelect.Width = unit.Dp(settingsDetailSelectWidth)
	v.sshTerminalFontSelect = components.NewSelectBox([]string{"Consolas", "JetBrains Mono", "Cascadia Mono", "Courier New"}, "")
	v.sshTerminalFontSelect.Width = unit.Dp(settingsDetailSelectWidth)
	v.rowLimitSelect = components.NewSelectBox(queryRowLimitLabels(), "")
	v.rowLimitSelect.Width = unit.Dp(settingsDetailSelectWidth)
	v.schemaPageSelect = components.NewSelectBox(schemaPageLimitLabels(), "")
	v.schemaPageSelect.Width = unit.Dp(settingsDetailSelectWidth)
	v.monitorIntervalSelect = components.NewSelectBox(monitorIntervalLabels(), "")
	v.monitorIntervalSelect.Width = unit.Dp(settingsDetailSelectWidth)
	v.queryTimeoutSelect = components.NewSelectBox(queryTimeoutLabels(), "")
	v.queryTimeoutSelect.Width = unit.Dp(settingsDetailSelectWidth)
	v.sessionIdleSelect = components.NewSelectBox(sessionIdleLabels(), "")
	v.sessionIdleSelect.Width = unit.Dp(settingsDetailSelectWidth)
	v.densitySelect.Selected = densityIndex(v.settings.Density)
	v.fontSelect.Selected = fontIndex(v.settings.EditorFont)
	v.sshTerminalFontSelect.Selected = fontIndex(v.settings.EffectiveSSHTerminalFont())
	v.accentOptions = newAccentOptions()
	v.sshTerminalBackgrounds = newSSHTerminalBackgroundOptions()

	v.applyRuntimeSettings()

	v.switchCategory(CategoryDB)
	return v
}

// SetInvalidate 供 Shell 注入整窗重绘回调（主题切换后立即刷新）。
func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

func (v *View) ConfirmOnExit() bool { return v.confirmOnExit.Value }

// CloseConnectionsOnExit 供 Shell 读取「退出时关闭所有连接」当前档位。
// 与 ConfirmOnExit 同一条理由：退出路径上要的是 UI 这一格的值，
// 不能去重读偏好文件（那会读到与界面不一致的旧值，且每次调用都读盘）。
func (v *View) CloseConnectionsOnExit() bool { return v.closeConnections.Value }

func (v *View) Shutdown(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

// SetSSHDownloadPathChanged 在全局设置中的下载路径变化后通知 SSH 视图，
// 让同一进程内已经打开的 SFTP 抽屉也能使用新目录。
func (v *View) SetSSHDownloadPathChanged(fn func(string)) {
	v.sshDownloadPathChanged = fn
	if fn != nil {
		fn(v.settings.EffectiveSSHDownloadPath())
	}
}

// SetSSHTerminalSettingsChanged 在 SSH 终端设置变化后通知终端视图。
// 注册回调时立即发送一次当前有效配置，确保终端首帧使用持久化偏好。
func (v *View) SetSSHTerminalSettingsChanged(fn func(font string, size float32, background string, highlight bool)) {
	v.sshTerminalSettingsChanged = fn
	if fn != nil {
		s := v.settings.WithDefaults()
		fn(s.EffectiveSSHTerminalFont(), s.EffectiveSSHTerminalFontSize(), s.EffectiveSSHTerminalBackground(),
			s.EffectiveSSHTerminalHighlight())
	}
}

// SetQueryRowLimitChanged 在「默认行数上限」变化后通知 SQL 查询模块。
// 注册回调时立即发送一次当前值，确保用户没打开过设置中心也按持久化偏好执行。
func (v *View) SetQueryRowLimitChanged(fn func(int)) {
	v.queryRowLimitChanged = fn
	if fn != nil {
		fn(v.settings.WithDefaults().EffectiveQueryRowLimit())
	}
}

// SetSchemaPageLimitChanged 在「对象树每次加载」变化后通知 SQL 查询模块（0 ＝ 全部）。
// 注册回调时立即发送一次当前值，形状与上面那条相同。
func (v *View) SetSchemaPageLimitChanged(fn func(int)) {
	v.schemaPageLimitChanged = fn
	if fn != nil {
		fn(v.settings.WithDefaults().EffectiveSchemaPageLimit())
	}
}

// SetQueryTimeoutChanged 注册「执行超时」的下游（SQL 查询模块）。注册时立即发一次
// 当前档位，形状与上面那条相同：用户从没进过设置中心，第一次执行也要按持久化档位挂看门狗。
func (v *View) SetQueryTimeoutChanged(fn func(int)) {
	v.queryTimeoutChanged = fn
	if fn != nil {
		fn(v.settings.WithDefaults().EffectiveQueryTimeoutSec())
	}
}

// SetSessionIdleChanged 注册「页签保持连接」的下游（SQL 查询模块）。注册时立即发一次
// 当前档位，形状与上面两条相同：用户从没进过设置中心，第一次执行也要按持久化档位决定
// 这条连接是留着还是用完就关。
func (v *View) SetSessionIdleChanged(fn func(int)) {
	v.sessionIdleChanged = fn
	if fn != nil {
		fn(v.settings.WithDefaults().EffectiveSessionIdleSec())
	}
}

// SetMonitorIntervalChanged 注册「监控采集间隔」的下游（Shell 把这一个回调同时下发给
// SQL 跟踪与 Oracle 跟踪两个视图）。注册时立即发一次当前值，形状与上面那条相同：
// 用户从没进过设置中心，两个监控页也要按持久化档位建引擎。
func (v *View) SetMonitorIntervalChanged(fn func(int)) {
	v.monitorIntervalChanged = fn
	if fn != nil {
		fn(v.settings.WithDefaults().EffectiveMonitorIntervalMS())
	}
}

// StatusText 底部状态栏实时状态：各类资产计数。
func (v *View) StatusText() string {
	db, ssh, api := 0, 0, 0
	for _, p := range v.profiles {
		switch {
		case p.Type.IsDatabase():
			db++
		case p.Type == config.ProfileSSH:
			ssh++
		case p.Type == config.ProfileAPI:
			api++
		}
	}
	return fmt.Sprintf("配置中心 | 资产 %d 个（数据库 %d · SSH %d · API %d）| 本地加密已生效",
		db+ssh+api, db, ssh, api)
}

// applyTheme 切换全局配色模式并持久化到 app_settings.json。
func (v *View) applyTheme(m theme.Mode) {
	if theme.CurrentMode() == m {
		return
	}
	v.settings.Theme = config.ThemeDark
	label := "深色主题"
	if m == theme.ModeLight {
		v.settings.Theme = config.ThemeLight
		label = "浅色主题"
	}
	v.applyRuntimeSettings()
	if err := v.saveSettings(); err != nil {
		v.setStatus("已切换至" + label + "，但保存偏好失败: " + err.Error())
	} else {
		v.setStatus("已切换至" + label + "，偏好已保存")
	}
	if v.invalidate != nil {
		v.invalidate()
	}
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.logSettingsContext()
	// 所有「选目录行」共用这一处回收：新增一行只要登记进 folderPickers，
	// 不需要在这里再加一条 drain 调用。
	for _, picker := range v.folderPickers {
		picker.drain(v.setStatus)
	}
	v.drainSSLFileResults()
	// 所有按钮点击必须先于布局处理，避免弹窗/删除等状态变化延迟到下一帧才显示。
	v.processButtons(gtx)
	// 主题选项卡片的点击同样提前处理，保证同帧即以新色板渲染。
	for i := range v.themeOptions {
		if v.themeOptions[i].click.Clicked(gtx) {
			v.applyTheme(v.themeOptions[i].mode)
		}
	}

	baseGtx := gtx
	if v.confirmDelete {
		// Keep the settings page visible below the scrim while disabling its
		// controls so only the confirmation dialog can receive input.
		baseGtx = gtx.Disabled()
	}
	dims := v.layoutMain(baseGtx, th)
	if !v.confirmDelete {
		v.confirmDeleteModal.Visible = false
		return dims
	}
	v.confirmDeleteModal.Visible = true
	return v.confirmDeleteModal.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return v.layoutConfirmDialog(gtx, th)
	})
}

// logSettingsContext records only state transitions so diagnostics do not add
// per-frame file I/O to the settings page. The stage flags let picker.log show
// whether a freeze happened before or during the SSH detail layout.
func (v *View) logSettingsContext() {
	group := v.currentSettingsGroup()
	context := fmt.Sprintf("category=%d node=%d group=%d", v.category, v.settingsNav.selected, group)
	if context == v.settingsDiagContext {
		return
	}
	v.settingsDiagContext = context
	v.settingsDiagSSHBegin = false
	v.settingsDiagSSHDone = false
	v.settingsDiagViewport = false
	v.settingsDiagPathBegin = false
	v.settingsDiagPathDone = false
	diagnostics.Pickerf("settings.context.change %s", context)
}

func (v *View) openSSHFolderPicker() {
	v.sshFolder.begin(v.invalidate, v.setStatus)
}

// 不各自再推一遍引擎档位，否则会出现「按钮没画出来但点击仍被消费」的错位。
func (v *View) sslSectionVisible() bool {
	if v.category != CategoryDB {
		return false
	}
	typ, err := engineTypeAt(v.Engine.Selected)
	if err != nil {
		return false
	}
	return typ == config.ProfilePostgres || typ == config.ProfileMSSQL
}

func (v *View) sslRow(target sslFileTarget) *sslPathRow {
	switch target {
	case sslFileClientCert:
		return &v.SSLCert
	case sslFileClientKey:
		return &v.SSLKey
	default:
		return &v.SSLRootCert
	}
}

func (v *View) pollSSLBrowseButtons(gtx gio.Context) {
	if !v.sslSectionVisible() || v.sslFileOpen {
		return
	}
	for _, target := range []sslFileTarget{sslFileRootCert, sslFileClientCert, sslFileClientKey} {
		row := v.sslRow(target)
		if row.Btn != nil && row.Btn.Clicked().Clicked(gtx) {
			v.openSSLFilePicker(target)
			return
		}
	}
}

// openSSLFilePicker 与 openSSHFolderPicker 同一条链路：原生选择框自带模态消息循环，
// 必须在 Gio 帧循环之外等，结果用 channel 收回后再回填输入框。
func (v *View) openSSLFilePicker(target sslFileTarget) {
	if v.sslFileOpen {
		return
	}
	choose := v.chooseSSLFile
	if choose == nil {
		choose = ssh_terminal.ChooseLocalFile
	}
	v.sslFileOpen = true
	v.setStatus("正在选择证书文件…")
	if v.invalidate != nil {
		v.invalidate()
	}
	go func() {
		path, err := choose()
		if v.sslFileCh != nil {
			select {
			case v.sslFileCh <- sslFileResult{target: target, path: path, err: err}:
			default:
			}
		}
		if v.invalidate != nil {
			v.invalidate()
		}
	}()
}

func (v *View) drainSSLFileResults() {
	if v.sslFileCh == nil {
		return
	}
	for {
		select {
		case res := <-v.sslFileCh:
			v.sslFileOpen = false
			if res.err != nil {
				v.setStatus("选择证书文件失败: " + res.err.Error())
				continue
			}
			// 空路径 + 无错误 = 用户按了取消，此时不动已填的值。
			if res.path != "" {
				v.sslRow(res.target).setText(res.path)
				v.setStatus("已选择证书文件")
			}
		default:
			return
		}
	}
}

func (v *View) processButtons(gtx gio.Context) {
	if v.category == CategoryGlobal && v.currentSettingsGroup() == nodeSSH &&
		v.sshBrowseFolderBtn != nil && !v.folderPickerBusy() &&
		v.sshBrowseFolderBtn.Clicked().Clicked(gtx) {
		diagnostics.Pickerf("settings.button.click category=%d group=%d", v.category, v.currentSettingsGroup())
		v.openSSHFolderPicker()
	}
	if v.category == CategoryGlobal && v.currentSettingsGroup() == nodeStorage &&
		v.logDirBrowseBtn != nil && !v.folderPickerBusy() &&
		v.logDirBrowseBtn.Clicked().Clicked(gtx) {
		diagnostics.Pickerf("settings.button.click category=%d group=%d", v.category, v.currentSettingsGroup())
		v.openLogDirPicker()
	}
	if v.category == CategoryGlobal && v.currentSettingsGroup() == nodeStorage &&
		v.openConfigDirBtn != nil && v.openConfigDirBtn.Clicked().Clicked(gtx) {
		diagnostics.Pickerf("settings.button.click category=%d group=%d", v.category, v.currentSettingsGroup())
		v.openConfigDir()
	}
	v.pollSSLBrowseButtons(gtx)
	if v.NewItem.Clicked().Clicked(gtx) {
		v.newProfile()
	}
	if v.Delete.Clicked().Clicked(gtx) {
		v.askDelete()
	}
	if v.Test.Clicked().Clicked(gtx) {
		v.testSelected()
	}
	if v.Save.Clicked().Clicked(gtx) {
		v.saveSelected()
	}
	if v.confirmCancel.Clicked().Clicked(gtx) {
		v.confirmDelete = false
	}
	if v.confirmOK.Clicked().Clicked(gtx) {
		v.confirmDelete = false
		v.performDelete()
	}
}

func (v *View) layoutMain(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutBody(gtx, th) }),
	)
}

func (v *View) layoutConfirmDialog(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
			return gio.UniformInset(unit.Dp(24)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, "确认删除")
						lbl.Color = theme.ColorOnSurface
						lbl.TextSize = unit.Sp(14)
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, "删除后无法恢复，确定删除当前资产？")
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(12)
						return lbl.Layout(gtx)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(16)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.confirmCancel.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.confirmOK.Layout(gtx, th) }),
						)
					}),
				)
			})
		})
	})
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Band(gtx, theme.ToolbarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return v.layoutToolbarContent(gtx, th)
	})
}

func (v *View) layoutToolbarContent(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.DBTab.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.SSHTab.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.APITab.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.GlobalTab.Layout(gtx, th) }),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if v.category == CategoryGlobal {
				// 全局设置页没有资产操作，隐藏“新建连接项”。
				return gio.Dimensions{}
			}
			return v.NewItem.Layout(gtx, th)
		}),
	)
}

func (v *View) layoutBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.category == CategoryGlobal {
		return v.layoutGlobalSettings(gtx, th)
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Flexed(0.35, func(gtx gio.Context) gio.Dimensions { return v.layoutProfiles(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
		gio.Flexed(0.65, func(gtx gio.Context) gio.Dimensions { return v.layoutForm(gtx, th) }),
	)
}

func (v *View) layoutProfiles(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		dims := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Band(gtx, theme.PaneHeaderHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, v.listTitle())
					lbl.Color = theme.ColorOnSurfaceVariant
					lbl.TextSize = theme.FontSmall
					lbl.Font.Weight = font.SemiBold
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.Grid.Layout(gtx, th) }),
		)
		components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(dims.Size.X-1, 0, dims.Size.X, dims.Size.Y))
		return dims
	})
}

func (v *View) layoutForm(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// 原型右侧是 p-6 的滚动主区，里面一张 bg-darkops-surface 圆角卡片。
	return gio.Inset{Left: theme.Pad16, Right: theme.Pad16, Top: theme.Pad16, Bottom: theme.Pad16}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.Card(gtx, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(16), Right: unit.Dp(16), Top: unit.Dp(16), Bottom: unit.Dp(16)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFormHeader(gtx, th) }),
					gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFields(gtx, th) }),
					gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutStatus(gtx, th) }),
				)
			})
		})
	})
}

func (v *View) layoutFormHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, v.formTitle())
			lbl.Color = theme.ColorOnPrimaryContainer
			lbl.TextSize = unit.Sp(14)
			lbl.Font.Weight = font.SemiBold
			return lbl.Layout(gtx)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Test.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Delete.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Save.Layout(gtx, th) }),
			)
		}),
	)
}

func (v *View) layoutFields(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	switch v.category {
	case CategoryDB:
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "连接别名 (Profile Name)", &v.Alias, "数据库引擎驱动", v.Engine)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "主机地址 (Host / IP)", &v.Host, "端口号 (Port)", &v.Port)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "登录用户名 (Username)", &v.Username, "登录密码 (Password)", &v.Password)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "数据库名 / Service Name", &v.Database, "", nil)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSSLRows(gtx, th) }),
		)
	case CategorySSH:
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "连接别名 (Profile Name)", &v.Alias, "主机地址 (Host / IP)", &v.Host)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "端口号 (Port)", &v.Port, "登录用户名 (Username)", &v.Username)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "登录密码 / 密钥口令", &v.Password, "", nil)
			}),
		)
	default:
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "环境名称 (Environment)", &v.Alias, "", nil)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "Base URL", &v.BaseURL, "", nil)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "Token / 环境令牌", &v.Token, "", nil)
			}),
		)
	}
}

func (v *View) layoutStatus(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.status == "" {
		return gio.Dimensions{}
	}

	// 状态文字默认显示 3 秒后自动消失。
	const statusDuration = 3 * time.Second
	if !v.statusSetAt.IsZero() {
		deadline := v.statusSetAt.Add(statusDuration)
		if !gtx.Now.Before(deadline) {
			v.clearStatus()
			return gio.Dimensions{}
		}
		gtx.Execute(op.InvalidateCmd{At: deadline})
	}

	col := theme.ColorInfo
	if strings.Contains(v.status, "失败") || strings.Contains(v.status, "错误") || strings.Contains(v.status, "不可用") {
		col = theme.ColorError
	} else if strings.Contains(v.status, "成功") || strings.Contains(v.status, "已加密") {
		col = theme.ColorSuccess
	}
	lbl := material.Body1(th.Theme, v.status)
	lbl.Color = col
	lbl.TextSize = unit.Sp(11)
	return lbl.Layout(gtx)
}

// layoutSSLRows 画 SSL 分区：非 PG/MSSQL 引擎整段不画（连勾选框都不给，避免
// 「勾了却没有任何效果」的入口）；勾选框本身常驻，证书行只在勾上之后出现。
//
// 两家的差异是驱动能力给的，不是排版偏好：lib/pq 有 sslmode 四档 + 客户端证书对，
// go-mssqldb 只有 encrypt + 单个服务器证书 + 一个「要不要校验」的布尔，没有客户端证书。
func (v *View) layoutSSLRows(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if !v.sslSectionVisible() {
		return gio.Dimensions{}
	}
	typ, _ := engineTypeAt(v.Engine.Selected)
	rows := []gio.FlexChild{
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			var mode formField
			if v.SSLEnabled.Value && typ == config.ProfilePostgres {
				mode = v.SSLMode
			}
			return v.formRow(gtx, th, "传输加密",
				sslCheckField{state: &v.SSLEnabled, label: "使用 SSL 加密"},
				"SSL 模式", mode)
		}),
	}
	if !v.SSLEnabled.Value {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, rows...)
	}
	if typ == config.ProfilePostgres {
		rows = append(rows,
			gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "根证书 (sslrootcert)", &v.SSLRootCert,
					"客户端证书 (sslcert)", &v.SSLCert)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "客户端私钥 (sslkey)", &v.SSLKey, "", nil)
			}),
		)
	} else {
		rows = append(rows,
			gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return v.formRow(gtx, th, "服务器证书 (certificate)", &v.SSLRootCert,
					"证书校验", sslCheckField{state: &v.SSLTrustCert, label: "跳过服务器证书校验"})
			}),
		)
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx, rows...)
}

func (v *View) formRow(gtx gio.Context, th *theme.Theme, label1 string, field1 formField, label2 string, field2 formField) gio.Dimensions {
	if field2 == nil {
		return v.formField(gtx, th, label1, field1)
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.formField(gtx, th, label1, field1) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.formField(gtx, th, label2, field2) }),
	)
}

func (v *View) formField(gtx gio.Context, th *theme.Theme, label string, field formField) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, label)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(11)
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return field.Layout(gtx, th) }),
	)
}

// ---------- 全局设置 ----------

func (v *View) layoutGlobalSettings(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Band(gtx, theme.PaneHeaderHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					return v.layoutSettingsHeader(gtx, th)
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(settingsSectionWidthMin)
						return v.layoutSettingsTree(gtx, th)
					}),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						return v.layoutSettingsDetail(gtx, th)
					}),
				)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutStatus(gtx, th) }),
		)
	})
}

// layoutCloseConnections 是「退出时关闭所有连接」那一行。
//
// 副标题必须把 OFF 的真实代价写出来：MSSQL 那个 XEvents 会话是**服务器对象**，
// 不 DROP 就一直挂在 sys.server_event_sessions 里、ring_buffer 持续占服务器内存，
// 而建会话的 DDL 写的是 STARTUP_STATE = OFF，只有重启实例才没掉。
// 一台实例挂十几个科室库的现场，这一档不是「个人偏好」级别的开关。
func (v *View) layoutCloseConnections(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// 与偏好比对，而不是与「变化前的格子值」比对：格子由 applyRuntimeSettings 从偏好回灌，
	// 任何一侧变化都会在这里收敛，不需要易漏的前后快照（layoutQueryRowLimit 同形）。
	changed := v.settings.CloseConnectionsOnExit == nil || *v.settings.CloseConnectionsOnExit != v.closeConnections.Value
	// 与「退出确认」那一行同宽，两行在页面上对得上；约束只吃这一行，
	// 其余设置行仍占满详情区宽度。
	rowWidth := gtx.Constraints.Max.X
	if rowWidth <= 0 {
		rowWidth = gtx.Constraints.Min.X
	}
	if rowWidth > 1 {
		rowWidth /= 2
		gtx.Constraints.Min.X = rowWidth
		gtx.Constraints.Max.X = rowWidth
	}
	dims := gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, "退出时关闭所有连接")
					lbl.Color = theme.ColorOnSurface
					lbl.TextSize = unit.Sp(12.5)
					lbl.Font.Weight = font.SemiBold
					return lbl.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Height: unit.Dp(3)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, "退出时断开全部 SSH 终端会话与 SFTP 通道、停止监控并删除 XEvents 会话、清理数据库连接池。关闭后这些清理不再执行：XEvents 会话会留在服务器上，直到重启实例或手动删除。")
					lbl.Color = theme.ColorOnSurfaceVariant
					lbl.TextSize = unit.Sp(11)
					return lbl.Layout(gtx)
				}),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.Switch(gtx, th, &v.closeConnections, "退出时关闭所有连接")
		}),
	)
	if changed {
		v.settings.CloseConnectionsOnExit = config.BoolPtr(v.closeConnections.Value)
		if err := v.saveSettings(); err != nil {
			v.setStatus("退出清理已修改，但保存偏好失败: " + err.Error())
		} else if v.closeConnections.Value {
			v.setStatus("退出时关闭所有连接已开启，偏好已保存")
		} else {
			v.setStatus("退出时不再关闭连接，XEvents 会话会留在服务器上")
		}
	}
	return dims
}

func (v *View) layoutConfirmOnExit(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	before := v.confirmOnExit.Value
	// Keep the exit-confirmation row aligned with the SSH download-path row.
	// The constraint stays local so other settings retain the full detail width.
	rowWidth := gtx.Constraints.Max.X
	if rowWidth <= 0 {
		rowWidth = gtx.Constraints.Min.X
	}
	if rowWidth > 1 {
		rowWidth /= 2
		gtx.Constraints.Min.X = rowWidth
		gtx.Constraints.Max.X = rowWidth
	}
	dims := gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, "退出确认")
					lbl.Color = theme.ColorOnSurface
					lbl.TextSize = unit.Sp(12.5)
					lbl.Font.Weight = font.SemiBold
					return lbl.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Height: unit.Dp(3)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, "关闭程序时要求确认，取消则继续使用。")
					lbl.Color = theme.ColorOnSurfaceVariant
					lbl.TextSize = unit.Sp(11)
					return lbl.Layout(gtx)
				}),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.Switch(gtx, th, &v.confirmOnExit, "退出确认")
		}),
	)
	if before != v.confirmOnExit.Value {
		v.settings.ConfirmOnExit = v.confirmOnExit.Value
		if err := v.saveSettings(); err != nil {
			v.setStatus("退出确认已修改，但保存偏好失败: " + err.Error())
		} else if v.confirmOnExit.Value {
			v.setStatus("退出确认已开启，偏好已保存")
		} else {
			v.setStatus("退出确认已关闭，偏好已保存")
		}
	}
	return dims
}

// layoutThemeCard 渲染单个主题选项卡片：图标 + 名称 + 描述，
// 当前生效的主题以 PrimaryContainer 背景 + Primary 描边高亮，鼠标经过垫 HoverControl。
// idx 必须传下标而非值拷贝：Clickable 的输入 tag 是其内部 gesture 状态的
// 指针地址，按值传递会导致地址逐帧变化，Gio 输入路由无法配对按下/抬起，
// 点击将永远失效。
func (v *View) layoutThemeCard(gtx gio.Context, th *theme.Theme, idx int) gio.Dimensions {
	opt := &v.themeOptions[idx]
	selected := theme.CurrentMode() == opt.mode
	border := theme.ColorOutlineVariant
	iconCol := theme.ColorOnSurfaceVariant
	titleCol := theme.ColorOnSurface
	if selected {
		border = theme.ColorPrimary
		iconCol = theme.ColorPrimary
		titleCol = theme.ColorOnPrimaryContainer
	}

	return opt.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		// 卡片底色走 OptionVisual 的三档：中性 SecondaryContainer 不是主题色，
		// 「当前主题」和「鼠标划过的那张卡」在浅色板下还会撞成同一个灰蓝。
		bg, _ := components.OptionVisual(selected, opt.click.Hovered())
		return components.Card(gtx, bg, border, func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(92)
			return gio.Inset{Left: unit.Dp(14), Right: unit.Dp(14), Top: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return icons.Draw(gtx, opt.icon, iconCol, unit.Dp(22))
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, opt.label)
						lbl.Color = titleCol
						lbl.TextSize = unit.Sp(12.5)
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if opt.hint == "" {
							return gio.Dimensions{}
						}
						lbl := material.Body1(th.Theme, opt.hint)
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(10)
						lbl.MaxLines = 1
						return lbl.Layout(gtx)
					}),
				)
			})
		})
	})
}

// ---------- 数据逻辑 ----------

func (v *View) initStore() {
	key, err := config.LoadOrCreateMasterKey()
	if err != nil {
		v.setBlockingStatus("配置目录初始化失败: " + err.Error())
		return
	}
	store, err := config.NewProfileStore(key)
	if err != nil {
		v.setBlockingStatus("加密存储初始化失败: " + err.Error())
		return
	}
	v.store = store
	profiles, err := store.Load()
	if err != nil {
		// v.store 已经赋好了，这是唯一一条「存储可用但内容未知」的路径。不记下
		// 这次失败，接下来任何一次保存都会把还是 nil 的 profiles 当成新配置加密
		// 写回 app_config.enc，把磁盘上那份没能解开的凭据永久盖掉。
		v.setBlockingStatus("读取 app_config.enc 失败，本次修改不会落盘: " + err.Error())
		return
	}
	v.profiles = profiles
	// Load 不跑 Validate，历史文件里可能躺着没有 ID 的条目（手改过、或旧版本写的）。
	// 「按 ID 定位」的两个动作在两条空 ID 之间分不开：保存回写会改掉第一条、删除会把两条
	// 一起带走。这里在内存里给它们补上一次性 ID，下一次 persist 才把它们带进文件。
	for i := range v.profiles {
		if v.profiles[i].ID == "" {
			v.profiles[i].ID = newProfileID()
		}
	}
	config.SetProfiles(v.profiles)
}

func (v *View) setStatus(msg string) {
	v.status = msg
	v.statusSetAt = time.Now()
}

// setBlockingStatus 记下一条既不能被页签切换清掉、也不能被 3 秒超时清掉的告警：
// layoutStatus 只在 statusSetAt 非零时才排队过期，所以这里刻意留零值。
func (v *View) setBlockingStatus(msg string) {
	v.profilesErr = msg
	v.status = msg
	v.statusSetAt = time.Time{}
}

func (v *View) clearStatus() {
	if v.profilesErr != "" {
		// 凭据没能读出来不会因为切了页签、或超时把瞬时提示清掉就过去。
		v.status = v.profilesErr
		v.statusSetAt = time.Time{}
		return
	}
	v.status = ""
	v.statusSetAt = time.Time{}
}

// persist 把内存副本整体加密写回，返回是否真的落盘。调用方要靠这个布尔值决定还
// 能不能报「已删除 / 已保存」——落盘被拒绝时内存改动仍在，但文案不能声称写进去了。
func (v *View) persist() bool {
	if v.store == nil {
		v.setStatus("加密存储不可用，本次修改仅保留在内存中")
		return false
	}
	if v.profilesErr != "" {
		v.setStatus("读取已有配置失败，已拒绝保存以免覆盖凭据")
		return false
	}
	if err := v.store.Save(v.profiles); err != nil {
		v.setStatus("保存失败: " + err.Error())
		return false
	}
	config.SetProfiles(v.profiles)
	v.setStatus("已加密保存到 app_config.enc")
	return true
}

func (v *View) switchCategory(c Category) {
	v.category = c
	v.DBTab.Selected = c == CategoryDB
	v.SSHTab.Selected = c == CategorySSH
	v.APITab.Selected = c == CategoryAPI
	v.GlobalTab.Selected = c == CategoryGlobal
	v.selected = 0
	v.clearStatus()
	if c == CategoryGlobal {
		// 全局设置页不展示资产列表与表单。
		return
	}
	v.refresh()
	v.Grid.ScrollTo(0)
	v.loadSelectedIntoForm()
}

// typeColWidth 是资产表「类型」列的宽度。徽章档实测（1px==1dp，见
// TestTypeColumnFitsEveryEngineBadge）：MSSQL/MYSQL 45px、ORACLE 49px、POSTGRESQL 73px，
// 而列内可用宽度是 92 − 2×Pad8 = 76dp —— POSTGRESQL 只剩 3dp 余量，所以这条不是
// 「拍脑袋加宽」而是「拍脑袋就会截断」：字号、字族或徽章内边距任一变动都要有闸门拦着。
const typeColWidth = unit.Dp(92)

func (v *View) refresh() {
	v.updateTabLabels()

	list := v.filtered()
	if v.selected < 0 || v.selected >= len(list) {
		v.selected = 0
	}

	cols := []components.Column{
		{Title: "#", Width: unit.Dp(40), Mono: true},
		{Title: "名称", Flex: 1, Sortable: true, Filterable: true},
		{Title: "类型", Width: typeColWidth, Sortable: true, Filterable: true},
		{Title: "目标地址", Flex: 1.2, Sortable: true, Filterable: true},
	}
	rows := make([]components.Row, 0, len(list))
	for i, p := range list {
		kind := components.BadgeInfo
		switch p.Type {
		case config.ProfileMSSQL, config.ProfileSSH:
			kind = components.BadgeSuccess
		case config.ProfileAPI:
			kind = components.BadgeInfo
		}
		rows = append(rows, components.Row{
			Cells:     []string{strconv.Itoa(i + 1), p.Name, strings.ToUpper(string(p.Type)), profileTarget(p)},
			BadgeKind: []components.BadgeKind{components.BadgeNone, components.BadgeNone, kind, components.BadgeNone},
			Selected:  i == v.selected,
		})
	}
	v.Grid.Columns = cols
	v.Grid.Rows = rows
}

func (v *View) updateTabLabels() {
	db, ssh, api := 0, 0, 0
	for _, p := range v.profiles {
		switch {
		case p.Type.IsDatabase():
			db++
		case p.Type == config.ProfileSSH:
			ssh++
		case p.Type == config.ProfileAPI:
			api++
		}
	}
	v.DBTab.Label = fmt.Sprintf("数据库连接库 (%d)", db)
	v.SSHTab.Label = fmt.Sprintf("SSH 主机凭据 (%d)", ssh)
	v.APITab.Label = fmt.Sprintf("API 环境变量 (%d)", api)
}

func (v *View) filtered() []config.ConnectionProfile {
	typ := config.ProfileType("")
	switch v.category {
	case CategoryDB:
		// 数据库分类的成员由 config.DatabaseProfileTypes 决定，新增引擎不必再改这里。
		var out []config.ConnectionProfile
		for _, p := range v.profiles {
			if p.Type.IsDatabase() {
				out = append(out, p)
			}
		}
		return out
	case CategorySSH:
		typ = config.ProfileSSH
	case CategoryAPI:
		typ = config.ProfileAPI
	}
	var out []config.ConnectionProfile
	for _, p := range v.profiles {
		if p.Type == typ {
			out = append(out, p)
		}
	}
	return out
}

func (v *View) selectRow(index int) {
	list := v.filtered()
	if index < 0 || index >= len(list) {
		return
	}
	v.selected = index
	v.clearStatus()
	v.loadSelectedIntoForm()
	v.refresh()
}

func (v *View) loadSelectedIntoForm() {
	list := v.filtered()
	if len(list) == 0 {
		v.clearForm()
		return
	}
	if v.selected < 0 || v.selected >= len(list) {
		v.selected = 0
	}
	v.fillForm(list[v.selected])
}

func (v *View) clearForm() {
	v.Alias.Editor.SetText("")
	v.Host.Editor.SetText("")
	v.Port.Editor.SetText("")
	v.Username.Editor.SetText("")
	v.Password.Editor.SetText("")
	v.Database.Editor.SetText("")
	v.BaseURL.Editor.SetText("")
	v.Token.Editor.SetText("")
	v.Engine.Selected = 0
	v.resetSSLForm()
}

// resetSSLForm 把 SSL 分区恢复到「未加密」的初始态。新建与 clearForm 用它，
// 免得两处各自记一遍要清哪几格。
func (v *View) resetSSLForm() {
	v.SSLEnabled.Value = false
	v.SSLTrustCert.Value = false
	v.SSLMode.Selected = 0
	v.SSLRootCert.setText("")
	v.SSLCert.setText("")
	v.SSLKey.setText("")
}

// collectSSLOptions 把 SSL 分区收成 ConnectionProfile.Options。返回 nil 表示
// 「这条资产不该带任何 SSL 键」，调用方据此保留原样，不覆盖别的用途的 Options。
//
// 三处刻意的不对称，全都来自驱动行为（取证见 §6.13.2、§6.13.3）：
//   - PG 未勾选写 sslmode=disable 而不是省略键：lib/pq 自己的缺省是 require，
//     在没开 TLS 的实例上会直接连不上，必须显式压掉。
//   - MSSQL 未勾选一个键都不写：驱动在「没有 encrypt」时是提议 TLS、对方不应就照连，
//     写 encrypt=disable 反而是完全不谈 TLS，两者不等价，不能拿既有资产冒险。
//   - 证书路径无论勾没勾都按原样存，只在下发连接串时整段省略（见 config.PostgresDSN）：
//     来回切勾选不丢已经填好的路径。省略本身挡不住驱动去读家目录里那份不相干的证书
//     （它判的是值为空，且 `ParseURL` 会把空值参数整个丢掉），留这条规矩是为了配置整洁，
//     不再拿陷阱 1 当理由——取证见 §6.13.2 与 config.sslFileOptions 上面那段。
func (v *View) collectSSLOptions(typ config.ProfileType) map[string]string {
	if typ != config.ProfilePostgres && typ != config.ProfileMSSQL {
		return nil
	}
	opts := map[string]string{}
	switch typ {
	case config.ProfilePostgres:
		if v.SSLEnabled.Value {
			opts[config.OptionSSLMode] = sslModeAt(v.SSLMode.Selected)
		} else {
			opts[config.OptionSSLMode] = config.PostgresSSLModeDisable
		}
		putSSLFile(opts, config.OptionSSLRootCert, v.SSLRootCert.text())
		putSSLFile(opts, config.OptionSSLCert, v.SSLCert.text())
		putSSLFile(opts, config.OptionSSLKey, v.SSLKey.text())
	case config.ProfileMSSQL:
		if !v.SSLEnabled.Value {
			return nil
		}
		opts[config.OptionEncrypt] = config.MSSQLEncryptRequired
		// 一旦显式写了 encrypt，go-mssqldb 的 trustServerCert 缺省就从 true 翻成 false，
		// 所以这一档必须跟着写出来，让「勾了加密、没勾跳过校验」真的是校验证书。
		opts[config.OptionTrustServerCert] = strconv.FormatBool(v.SSLTrustCert.Value)
		putSSLFile(opts, config.OptionTLSCertificate, v.SSLRootCert.text())
	}
	return opts
}

// putSSLFile 只在非空白时写入证书路径：空白整键缺席，语义见 collectSSLOptions。
func putSSLFile(opts map[string]string, key, value string) {
	if v := strings.TrimSpace(value); v != "" {
		opts[key] = v
	}
}

func (v *View) fillForm(p config.ConnectionProfile) {
	v.Alias.Editor.SetText(p.Name)
	v.Host.Editor.SetText(p.Host)
	if p.Port != 0 {
		v.Port.Editor.SetText(strconv.Itoa(p.Port))
	} else {
		v.Port.Editor.SetText("")
	}
	v.Username.Editor.SetText(p.User)
	v.Password.Editor.SetText(p.Password)
	dbText := p.Database
	if dbText == "" && p.Type == config.ProfileOracle {
		dbText = p.Service
	}
	v.Database.Editor.SetText(dbText)
	v.BaseURL.Editor.SetText(p.BaseURL)
	v.Token.Editor.SetText(p.Token)
	if idx := engineIndex(p.Type); idx >= 0 {
		v.Engine.Selected = idx
	} else {
		// 读到了本版本认不出的引擎（通常是更高版本写的配置文件）。这里不能填 0：
		// 下拉显示 MSSQL、保存就把这条记录真的改写成 MSSQL，连接信息原样保留但
		// 方言换了，是最难归因的一种数据损坏。留 -1 时 collectForm 会直接拒绝保存，
		// 用户必须显式重选引擎；下拉框的显示仍会是第一项，那是 SelectBox.Current()
		// 的既有兜底，改它会影响所有下拉，不属本笔范围。
		v.Engine.Selected = -1
	}
	v.fillSSLForm(p)
}

// fillSSLForm 按这条资产的实际配置填 SSL 分区。先复位再填：不先清的话，从「开了 SSL
// 且填了证书」的资产切到没开的，界面上会留着上一条的路径，看着像这条也开了加密。
//
// 存储里的键名就是驱动的参数名（见 config/dsn.go），所以根证书在两家叫法不同：
// PG 用 sslrootcert，MSSQL 用 certificate。两者复用同一个输入框，切换资产时整体复位，
// 不会串台。
func (v *View) fillSSLForm(p config.ConnectionProfile) {
	v.resetSSLForm()
	switch p.Type {
	case config.ProfilePostgres:
		if !p.PostgresSSLEnabled() {
			return
		}
		v.SSLEnabled.Value = true
		v.SSLMode.Selected = sslModeIndex(p.PostgresSSLMode())
		v.SSLRootCert.setText(p.Option(config.OptionSSLRootCert))
		v.SSLCert.setText(p.Option(config.OptionSSLCert))
		v.SSLKey.setText(p.Option(config.OptionSSLKey))
	case config.ProfileMSSQL:
		if !p.MSSQLSSLEnabled() {
			return
		}
		v.SSLEnabled.Value = true
		v.SSLTrustCert.Value = p.MSSQLTrustServerCert()
		v.SSLRootCert.setText(p.Option(config.OptionTLSCertificate))
	}
}

func (v *View) formTitle() string {
	prefix := "新建"
	switch v.category {
	case CategoryDB:
		prefix += "数据库连接"
	case CategorySSH:
		prefix += "SSH 主机凭据"
	case CategoryAPI:
		prefix += "API 环境"
	}
	if list := v.filtered(); v.selected >= 0 && v.selected < len(list) {
		return "编辑" + strings.TrimPrefix(prefix, "新建") + ": " + list[v.selected].Name
	}
	return prefix
}

func (v *View) listTitle() string {
	switch v.category {
	case CategoryDB:
		return "已保存的数据库资产 (Profiles)"
	case CategorySSH:
		return "已保存的 SSH 主机凭据 (Profiles)"
	default:
		return "已保存的 API 环境 (Environments)"
	}
}

// profileIDSeq 给资产 ID 兜一个单调剂数，理由与 sql_query/view.go:2591 的 pageIDSeq
// 同形：本机实测连续三次 time.Now().UnixNano() 返回同一个数（Windows 时钟粒度粗于一次
// 新建的耗时），只靠时间戳会造出两条同 ID 的资产，而保存回写与删除全按 ID 找第一个匹配
// ——改一条落到另一条身上，删一条会连着删掉那两条。
var profileIDSeq atomic.Uint64

func newProfileID() string {
	return fmt.Sprintf("prof_%d_%d", time.Now().UnixNano(), profileIDSeq.Add(1))
}

func (v *View) newProfile() {
	p := config.ConnectionProfile{ID: newProfileID()}
	switch v.category {
	case CategoryDB:
		p.Type = config.ProfileMSSQL
		// 默认值全部留空，统一使用输入框 placeholder 提示。
		p.Name = v.freeProfileName(p, "新建数据库连接")
	case CategorySSH:
		p.Type = config.ProfileSSH
		p.Name = v.freeProfileName(p, "新建 SSH 主机")
	case CategoryAPI:
		p.Type = config.ProfileAPI
		p.Name = v.freeProfileName(p, "新建 API 环境")
	}
	v.profiles = append([]config.ConnectionProfile{p}, v.profiles...)
	v.selected = 0
	v.fillForm(p)
	v.refresh()
	// 新资产固定插入列表最上方，并滚动到顶部展示。
	v.Grid.ScrollTo(0)
	v.setStatus("已新建配置项，填写后点击保存")
}

// sameProfileNameGroup 判两条资产会不会被同一个消费方当成同一个名字查到。消费方的
// 取法只有两种：SQL 查询按 config.ProfilesByTypes(DatabaseProfileTypes...) 建候选与
// 回查（sql_query/view.go:743、3111），数据库四型共用一张表；两个跟踪页、SSH 终端与
// API 调试各走 ProfilesByType 单型（mssql_profiler/view.go:375、oracle_profiler/view.go:297、
// ssh_terminal/view.go:652、api_client/view.go:354）。所以「数据库四型算一组」是各张表
// 的**并集**：它比跟踪页的要求更严，但只有这一档能同时挡住下面那条页签歧义。
// 界面上「数据库」这一页列出的也正是这一组（filtered 同判据），所以报给用户的
// 「已有同名资产」一定能在同一个列表里核对。
func sameProfileNameGroup(a, b config.ProfileType) bool {
	if a.IsDatabase() && b.IsDatabase() {
		return true
	}
	return a == b && !a.IsDatabase()
}

// profileNameConflict 找出与 p 同名、同组、且不是它自己的那条资产。页签绑的是
// **名字**（sql_query 的 page.Connection、api_client 的 page.EnvName），而 profileByName
// 取首个匹配 ⇒ 一旦重名，「这一页连的是哪台服务器」就没有唯一答案，SQL 会发到另一台上。
func (v *View) profileNameConflict(p config.ConnectionProfile) *config.ConnectionProfile {
	for i := range v.profiles {
		q := &v.profiles[i]
		if q.ID == p.ID || q.Name != p.Name {
			continue
		}
		if sameProfileNameGroup(p.Type, q.Type) {
			return q
		}
	}
	return nil
}

// freeProfileName 给新建那一步的占位别名找一个不撞名的写法：连点两次「新建」会留下
// 两条同名资产，而它们会随下一次保存整体写进 app_config.enc。
func (v *View) freeProfileName(p config.ConnectionProfile, base string) string {
	p.Name = base
	for n := 2; v.profileNameConflict(p) != nil; n++ {
		p.Name = fmt.Sprintf("%s %d", base, n)
	}
	return p.Name
}

func (v *View) askDelete() {
	list := v.filtered()
	if v.selected < 0 || v.selected >= len(list) {
		v.setStatus("没有可删除的配置项")
		return
	}
	v.confirmDelete = true
}

func (v *View) performDelete() {
	list := v.filtered()
	if v.selected < 0 || v.selected >= len(list) {
		v.setStatus("没有可删除的配置项")
		return
	}
	id := list[v.selected].ID
	if id == "" {
		// Load 不跑 Validate，历史文件里的无 ID 配置会原样进来。这里照常匹配会
		// 把所有同样无 ID 的配置一起删掉，而不只是选中那一条。
		v.setStatus("该配置项缺少标识，无法定位删除")
		return
	}
	out := v.profiles[:0]
	for _, p := range v.profiles {
		if p.ID != id {
			out = append(out, p)
		}
	}
	v.profiles = out
	if v.selected >= len(v.filtered()) {
		v.selected = len(v.filtered()) - 1
	}
	// 「已删除」必须在 persist 之后：落盘被拒绝时磁盘上那条配置还在，先报删除成功
	// 等于把失败文案整条盖掉。
	if v.persist() {
		v.setStatus("已删除配置项")
	}
	v.refresh()
	v.loadSelectedIntoForm()
}

func (v *View) saveSelected() {
	p, err := v.collectForm()
	if err != nil {
		v.setStatus("保存失败: " + err.Error())
		return
	}
	if other := v.profileNameConflict(p); other != nil {
		// 不改内存也不落盘：persist 写的是整张列表，放过这一次就等于把歧义存进文件。
		// 「保存失败: 」这一头不是文案偏好，而是接上 layoutStatus:888 那条按关键字挑墨色
		// 的规则——少了它这条拒绝走中性蓝，而同一个函数里另一条校验失败（上面那句
		// "保存失败: " + err.Error()）是红的，两条并排一个报红一个报蓝。
		v.setStatus(fmt.Sprintf("保存失败: 已有同名资产「%s」，请改名后再保存", other.Name))
		return
	}
	found := false
	for i := range v.profiles {
		if v.profiles[i].ID == p.ID {
			v.profiles[i] = p
			found = true
			break
		}
	}
	if !found {
		v.profiles = append(v.profiles, p)
	}
	v.persist()
	v.refresh()
	v.loadSelectedIntoForm()
}

func (v *View) collectForm() (config.ConnectionProfile, error) {
	list := v.filtered()
	id := ""
	if v.selected >= 0 && v.selected < len(list) {
		id = list[v.selected].ID
	}

	p := config.ConnectionProfile{ID: id}
	switch v.category {
	case CategoryDB:
		typ, err := engineTypeAt(v.Engine.Selected)
		if err != nil {
			return p, err
		}
		p.Type = typ
		p.Name = strings.TrimSpace(v.Alias.Editor.Text())
		p.Host = strings.TrimSpace(v.Host.Editor.Text())
		p.User = strings.TrimSpace(v.Username.Editor.Text())
		p.Password = v.Password.Editor.Text()
		p.Database = strings.TrimSpace(v.Database.Editor.Text())
		if p.Type == config.ProfileOracle {
			p.Options = map[string]string{"service_name": p.Database}
		}
		if p.Type == config.ProfileOracle {
			// The single Oracle target field is a Service Name by default. Keep
			// legacy Database/Service values compatible and fail early with a
			// useful message instead of letting go-ora report an empty target.
			p.Service = strings.TrimSpace(p.Database)
			if p.Service == "" {
				p.Service = strings.TrimSpace(v.Database.Editor.Text())
			}
			if p.Service == "" && p.Options != nil {
				p.Service = strings.TrimSpace(p.Options["service_name"])
			}
			if p.Service == "" {
				return p, fmt.Errorf("Oracle Service Name/SID 不能为空")
			}
			p.Database = p.Service
		}
		// SSL 分区只存在于 PG/MSSQL，其余引擎这里返回 nil，不动它们已经写好的 Options
		// （Oracle 上面自己填了 service_name）。
		if opts := v.collectSSLOptions(p.Type); opts != nil {
			p.Options = opts
		}
		port, err := parsePort(v.Port.Editor.Text())
		if err != nil {
			return p, err
		}
		p.Port = port
	case CategorySSH:
		p.Type = config.ProfileSSH
		p.Name = strings.TrimSpace(v.Alias.Editor.Text())
		p.Host = strings.TrimSpace(v.Host.Editor.Text())
		p.User = strings.TrimSpace(v.Username.Editor.Text())
		p.Password = v.Password.Editor.Text()
		port, err := parsePort(v.Port.Editor.Text())
		if err != nil {
			return p, err
		}
		p.Port = port
	case CategoryAPI:
		p.Type = config.ProfileAPI
		p.Name = strings.TrimSpace(v.Alias.Editor.Text())
		p.BaseURL = strings.TrimSpace(v.BaseURL.Editor.Text())
		p.Token = v.Token.Editor.Text()
	}
	if p.ID == "" {
		p.ID = newProfileID()
	}
	return p, p.Validate()
}

func (v *View) testSelected() {
	p, err := v.collectForm()
	if err != nil {
		v.setStatus("测试失败: " + err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	if err := testProfile(ctx, p); err != nil {
		v.setStatus("测试失败: " + err.Error())
		return
	}
	v.setStatus("测试成功: " + profileTarget(p))
}

func testProfile(ctx context.Context, p config.ConnectionProfile) error {
	switch p.Type {
	case config.ProfileMSSQL:
		return testDatabase(ctx, "sqlserver", config.MSSQLDSN(p))
	case config.ProfileOracle:
		if strings.TrimSpace(p.OracleService()) == "" && strings.TrimSpace(p.OracleSID()) == "" {
			return fmt.Errorf("Oracle Service Name/SID 不能为空")
		}
		return testDatabase(ctx, "oracle", oracleDSN(p))
	case config.ProfileMySQL:
		return testDatabase(ctx, "mysql", mysqlDSN(p))
	case config.ProfilePostgres:
		return testDatabase(ctx, "postgres", config.PostgresDSN(p))
	case config.ProfileSSH:
		return testSSH(ctx, p)
	case config.ProfileAPI:
		return testAPI(ctx, p)
	default:
		return fmt.Errorf("未知连接类型 %q", p.Type)
	}
}

func testDatabase(ctx context.Context, driver, dsn string) error {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	return db.PingContext(ctx)
}

func testSSH(ctx context.Context, p config.ConnectionProfile) error {
	addr := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	cfg := &ssh.ClientConfig{
		User:            p.User,
		Auth:            []ssh.AuthMethod{ssh.Password(p.Password)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // 设置中心“测试连接”场景
		Timeout:         3 * time.Second,
	}
	client, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		return err
	}
	defer client.Close()
	return nil
}

func testAPI(ctx context.Context, p config.ConnectionProfile) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.BaseURL, nil)
	if err != nil {
		return err
	}
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}
	hc := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // 内网自签名环境
		},
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	return nil
}

func oracleDSN(p config.ConnectionProfile) string {
	u := &url.URL{Scheme: "oracle"}
	host := p.Host
	if p.Port != 0 {
		host = net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	}
	if p.User != "" {
		u.User = url.UserPassword(p.User, p.Password)
	}
	u.Host = host
	service := p.OracleService()
	if service != "" {
		u.Path = strings.Trim(service, "/")
	}
	q := url.Values{}
	if sid := p.OracleSID(); sid != "" {
		q.Set("SID", sid)
	}
	q.Set("PROGRAM", config.InternalOracleProgramName)
	u.RawQuery = q.Encode()
	return u.String()
}

func mysqlDSN(p config.ConnectionProfile) string {
	port := p.Port
	if port == 0 {
		port = 3306
	}
	cfg := mysqlDriver.Config{
		User:                 p.User,
		Passwd:               p.Password,
		Net:                  "tcp",
		Addr:                 net.JoinHostPort(p.Host, strconv.Itoa(port)),
		DBName:               p.Database,
		AllowNativePasswords: true,
		ParseTime:            true,
		Loc:                  time.Local,
		Params:               map[string]string{"charset": "utf8mb4"},
	}
	return cfg.FormatDSN()
}

// engineLabels 把连接类型列表换成下拉框文案。下拉框存的是下标，读写两端都查
// config.DatabaseProfileTypes 换算，所以新引擎只能追加、不能插队。
func engineLabels(types []config.ProfileType) []string {
	labels := make([]string, 0, len(types))
	for _, typ := range types {
		labels = append(labels, engineLabel(typ))
	}
	return labels
}

func engineLabel(typ config.ProfileType) string {
	switch typ {
	case config.ProfileMSSQL:
		return "Microsoft SQL Server (TDS / go-mssqldb)"
	case config.ProfileOracle:
		return "Oracle Database (Pure Go / go-ora)"
	case config.ProfileMySQL:
		return "MySQL / MariaDB (go-sql-driver/mysql)"
	case config.ProfilePostgres:
		return "PostgreSQL (Pure Go / lib/pq)"
	default:
		return string(typ)
	}
}

// pgSSLModes 是「SSL 模式」下拉的唯一数据源：数组顺序即下拉顺序。这里**只有三档真
// 加密模式，没有 disable**——要不要加密由勾选框表达，下拉只在勾上之后才画出来，
// 免得出现「勾了加密却选了一档不加密」这种自相矛盾的状态（口径见 §6.13.7-C）。
// 跟 engineLabels 同一条规矩——要加档只能追加、不能插队，否则已经存进配置里的档位
// 会集体换成别的档。
//
// 第一档的标签写「不校验证书」是对**这一档本来的语义**而言的，但根证书那一格会把它改动，
// 而且是两个方向（`lib/pq@v1.10.9/ssl.go:19-40`）：`require` 且 `sslrootcert` 指向的文件
// **存在**时驱动按 `verify-ca` 走（驱动自己的注释写着「Relying on this behavior is discouraged」），
// 文件**不存在**时把那个键静默删掉、退回只加密不校验。⇒ 想要确定的校验语义就选第二/第三档；
// 标签里没有把这段写进来是因为下拉宽度有限（§10.3 那条「窄窗里读不读得懂」还挂着），
// 说明放在第七节的使用说明里。
var pgSSLModes = []struct {
	label string
	value string
}{
	{"要求加密，不校验证书 (require)", config.PostgresSSLModeRequire},
	{"校验证书链 (verify-ca)", config.PostgresSSLModeVerifyCA},
	{"校验证书链与主机名 (verify-full)", config.PostgresSSLModeVerifyFull},
}

func sslModeLabels() []string {
	labels := make([]string, 0, len(pgSSLModes))
	for _, m := range pgSSLModes {
		labels = append(labels, m.label)
	}
	return labels
}

// sslModeAt 按下标取要写进配置的参数值。下标越界（例如读到 -1）落回第一档 require：
// 能走到这里说明勾选框是勾上的，此时退回「不加密」会把用户明确要的动作反着做，
// 而 require 是三档里最轻的一档，最差结果只是证书没校验。
func sslModeAt(index int) string {
	if index >= 0 && index < len(pgSSLModes) {
		return pgSSLModes[index].value
	}
	return pgSSLModes[0].value
}

// sslModeIndex 是反向换算：配置里的参数值 → 下拉下标。调用方只在
// ConnectionProfile.PostgresSSLEnabled() 为真时才用它，所以落不到 disable；
// 认不出的值（手工改过的配置文件）退回第一档，让界面上看得见、再保存一次就修正。
func sslModeIndex(value string) int {
	for i, m := range pgSSLModes {
		if m.value == value {
			return i
		}
	}
	return 0
}

// engineTypeAt 把下拉框下标换算成连接类型；越界时报错而不是退回 MSSQL。
func engineTypeAt(index int) (config.ProfileType, error) {
	if index < 0 || index >= len(config.DatabaseProfileTypes) {
		return "", fmt.Errorf("数据库引擎选项非法")
	}
	return config.DatabaseProfileTypes[index], nil
}

// engineIndex 是 engineTypeAt 的反向查表；非数据库类型返回 -1。
func engineIndex(typ config.ProfileType) int {
	for i, db := range config.DatabaseProfileTypes {
		if db == typ {
			return i
		}
	}
	return -1
}

// engineDefaultPort 是切换引擎时端口留空所填的常用值。MSSQL/Oracle 的 DSN 允许
// 省略端口并由驱动各自兜底，这里沿用旧版行为不填。
func engineDefaultPort(typ config.ProfileType) int {
	switch typ {
	case config.ProfileMySQL:
		return 3306
	case config.ProfilePostgres:
		return 5432
	default:
		return 0
	}
}

func parsePort(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	port, err := strconv.Atoi(s)
	if err != nil || port <= 0 || port > 65535 {
		return 0, fmt.Errorf("端口号非法: %q", s)
	}
	return port, nil
}

func profileTarget(p config.ConnectionProfile) string {
	switch p.Type {
	case config.ProfileAPI:
		return p.BaseURL
	case config.ProfileSSH:
		if p.User != "" {
			return p.User + "@" + net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
		}
		return net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	default:
		return net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	}
}
