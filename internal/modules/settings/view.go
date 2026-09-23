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
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql" // 纯 Go MySQL 驱动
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

	Alias    components.TextField
	Engine   *components.SelectBox
	Host     components.TextField
	Port     components.TextField
	Username components.TextField
	Password components.TextField
	Database components.TextField
	BaseURL  components.TextField
	Token    components.TextField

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
	sshTerminalFontSize        widget.Float
	accentOptions              []accentChoice
	confirmOnExit              widget.Bool
	editorAutoIndent           widget.Bool
	editorWordWrap             widget.Bool
	sshTerminalHighlight       widget.Bool
	themeOptions               []themeOption
	sshTerminalBackgrounds     []sshTerminalBackgroundOption
	sshDownloadPath            components.TextField
	sshDownloadPathLast        string
	sshBrowseFolderBtn         *components.IconButton
	sshFolderCh                chan sshFolderResult
	sshFolderPickerOpen        bool
	chooseSSHFolder            func() (string, error)
	sshDownloadPathChanged     func(string)
	sshTerminalSettingsChanged func(font string, size float32, background string, highlight bool)
	queryRowLimitChanged       func(int)
	settingsDiagContext        string
	settingsDiagSSHBegin       bool
	settingsDiagSSHDone        bool
	settingsDiagViewport       bool
	settingsDiagPathBegin      bool
	settingsDiagPathDone       bool
	invalidate                 func()
}

type sshFolderResult struct {
	path string
	err  error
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

		Engine: components.NewSelectBox([]string{
			"Microsoft SQL Server (TDS / go-mssqldb)",
			"Oracle Database (Pure Go / go-ora)",
			"MySQL / MariaDB (go-sql-driver/mysql)",
		}, ""),

		Alias:    components.TextField{Placeholder: "例如：生产-ERP主库"},
		Host:     components.TextField{Placeholder: "主机名或 IP"},
		Port:     components.TextField{Placeholder: "端口"},
		Username: components.TextField{Placeholder: "用户名"},
		Password: components.TextField{Placeholder: "••••••••"},
		Database: components.TextField{Placeholder: "数据库名 / Service Name"},
		BaseURL:  components.TextField{Placeholder: "https://api.example.com"},
		Token:    components.TextField{Placeholder: "Bearer Token / 环境令牌"},
	}

	v.Engine.OnChange = func(index int) {
		if index == 2 && strings.TrimSpace(v.Port.Editor.Text()) == "" {
			v.Port.Editor.SetText("3306")
		}
	}
	v.Password.Editor.Mask = '●'
	v.Token.Editor.Mask = '●'
	v.settings = config.LoadAppSettings().WithDefaults()
	v.confirmOnExit.Value = v.settings.ConfirmOnExit
	v.settingsNav.init()
	v.settingsDetailList.Axis = gio.Vertical
	v.settingsDetailHList.Axis = gio.Horizontal
	v.uiScale.Value = sliderValue(v.settings.UIScale, settingsUIScaleMin, settingsUIScaleMax)
	v.editorFontSize.Value = sliderValue(v.settings.EditorFontSize, settingsEditorSizeMin, settingsEditorSizeMax)
	v.sshTerminalFontSize.Value = sliderValue(v.settings.EffectiveSSHTerminalFontSize(), settingsTerminalSizeMin, settingsTerminalSizeMax)
	v.sshFolderCh = make(chan sshFolderResult, 1)
	v.chooseSSHFolder = ssh_terminal.ChooseLocalFolder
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

// StatusText 底部状态栏实时状态：各类资产计数。
func (v *View) StatusText() string {
	db, ssh, api := 0, 0, 0
	for _, p := range v.profiles {
		switch p.Type {
		case config.ProfileMSSQL, config.ProfileOracle, config.ProfileMySQL:
			db++
		case config.ProfileSSH:
			ssh++
		case config.ProfileAPI:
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
	v.drainSSHFolderResults()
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
	if v.sshFolderPickerOpen {
		diagnostics.Pickerf("settings.open.skip reason=already_open")
		return
	}
	choose := v.chooseSSHFolder
	usingDefault := choose == nil
	if choose == nil {
		choose = ssh_terminal.ChooseLocalFolder
	}
	v.sshFolderPickerOpen = true
	diagnostics.Pickerf("settings.open.begin using_default=%t channel_ready=%t", usingDefault, v.sshFolderCh != nil)
	v.setStatus("正在选择 SSH 下载目录…")
	if v.invalidate != nil {
		v.invalidate()
	}
	go func() {
		workerStarted := time.Now()
		diagnostics.Pickerf("settings.worker.begin")
		path, err := choose()
		diagnostics.Pickerf("settings.worker.done elapsed_ms=%d path_len=%d err=%v", time.Since(workerStarted).Milliseconds(), len(path), err)
		if v.sshFolderCh != nil {
			select {
			case v.sshFolderCh <- sshFolderResult{path: path, err: err}:
				diagnostics.Pickerf("settings.worker.result.queued path_len=%d err=%t", len(path), err != nil)
			default:
				diagnostics.Pickerf("settings.worker.result.dropped reason=channel_full")
			}
		} else {
			diagnostics.Pickerf("settings.worker.result.dropped reason=channel_nil")
		}
		if v.invalidate != nil {
			diagnostics.Pickerf("settings.worker.invalidate")
			v.invalidate()
		} else {
			diagnostics.Pickerf("settings.worker.invalidate.skip reason=nil_callback")
		}
	}()
}

func (v *View) drainSSHFolderResults() {
	if v.sshFolderCh == nil {
		return
	}
	for {
		select {
		case res := <-v.sshFolderCh:
			v.sshFolderPickerOpen = false
			diagnostics.Pickerf("settings.result.received path_len=%d err=%v", len(res.path), res.err)
			if res.err != nil {
				v.setStatus("选择 SSH 下载目录失败: " + res.err.Error())
				diagnostics.Pickerf("settings.result.failed")
				continue
			}
			if res.path != "" {
				v.sshDownloadPath.Editor.SetText(res.path)
				diagnostics.Pickerf("settings.result.applied path_len=%d", len(res.path))
			} else {
				diagnostics.Pickerf("settings.result.cancelled")
			}
		default:
			return
		}
	}
}

func (v *View) processButtons(gtx gio.Context) {
	if v.category == CategoryGlobal && v.currentSettingsGroup() == nodeSSH &&
		v.sshBrowseFolderBtn != nil && !v.sshFolderPickerOpen &&
		v.sshBrowseFolderBtn.Clicked().Clicked(gtx) {
		diagnostics.Pickerf("settings.button.click category=%d group=%d", v.category, v.currentSettingsGroup())
		v.openSSHFolderPicker()
	}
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
			return material.Switch(th.Theme, &v.confirmOnExit, "退出确认").Layout(gtx)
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
		v.setStatus("配置目录初始化失败: " + err.Error())
		return
	}
	store, err := config.NewProfileStore(key)
	if err != nil {
		v.setStatus("加密存储初始化失败: " + err.Error())
		return
	}
	v.store = store
	profiles, err := store.Load()
	if err != nil {
		v.setStatus("读取 app_config.enc 失败: " + err.Error())
		return
	}
	v.profiles = profiles
	config.SetProfiles(v.profiles)
}

func (v *View) setStatus(msg string) {
	v.status = msg
	v.statusSetAt = time.Now()
}

func (v *View) clearStatus() {
	v.status = ""
	v.statusSetAt = time.Time{}
}

func (v *View) persist() {
	if v.store == nil {
		v.setStatus("加密存储不可用，本次修改仅保留在内存中")
		return
	}
	if err := v.store.Save(v.profiles); err != nil {
		v.setStatus("保存失败: " + err.Error())
		return
	}
	config.SetProfiles(v.profiles)
	v.setStatus("已加密保存到 app_config.enc")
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

func (v *View) refresh() {
	v.updateTabLabels()

	list := v.filtered()
	if v.selected < 0 || v.selected >= len(list) {
		v.selected = 0
	}

	cols := []components.Column{
		{Title: "#", Width: unit.Dp(40), Mono: true},
		{Title: "名称", Flex: 1, Sortable: true, Filterable: true},
		// ORACLE 徽章含内边距约需 50dp，70dp 扣除单元格内边距后不够而换行。
		{Title: "类型", Width: unit.Dp(92), Sortable: true, Filterable: true},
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
		switch p.Type {
		case config.ProfileMSSQL, config.ProfileOracle, config.ProfileMySQL:
			db++
		case config.ProfileSSH:
			ssh++
		case config.ProfileAPI:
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
		// 数据库分类包含 MSSQL、Oracle 与 MySQL。
		var out []config.ConnectionProfile
		for _, p := range v.profiles {
			if p.Type == config.ProfileMSSQL || p.Type == config.ProfileOracle || p.Type == config.ProfileMySQL {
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
	switch p.Type {
	case config.ProfileOracle:
		v.Engine.Selected = 1
	case config.ProfileMySQL:
		v.Engine.Selected = 2
	default:
		v.Engine.Selected = 0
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

func (v *View) newProfile() {
	p := config.ConnectionProfile{ID: fmt.Sprintf("prof_%d", time.Now().UnixNano())}
	switch v.category {
	case CategoryDB:
		p.Type = config.ProfileMSSQL
		p.Name = "新建数据库连接"
		// 默认值全部留空，统一使用输入框 placeholder 提示。
	case CategorySSH:
		p.Type = config.ProfileSSH
		p.Name = "新建 SSH 主机"
	case CategoryAPI:
		p.Type = config.ProfileAPI
		p.Name = "新建 API 环境"
	}
	v.profiles = append([]config.ConnectionProfile{p}, v.profiles...)
	v.selected = 0
	v.fillForm(p)
	v.refresh()
	// 新资产固定插入列表最上方，并滚动到顶部展示。
	v.Grid.ScrollTo(0)
	v.setStatus("已新建配置项，填写后点击保存")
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
	v.persist()
	v.setStatus("已删除配置项")
	v.refresh()
	v.loadSelectedIntoForm()
}

func (v *View) saveSelected() {
	p, err := v.collectForm()
	if err != nil {
		v.setStatus("保存失败: " + err.Error())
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
		switch v.Engine.Selected {
		case 1:
			p.Type = config.ProfileOracle
		case 2:
			p.Type = config.ProfileMySQL
		default:
			p.Type = config.ProfileMSSQL
		}
		p.Name = strings.TrimSpace(v.Alias.Editor.Text())
		p.Host = strings.TrimSpace(v.Host.Editor.Text())
		p.User = strings.TrimSpace(v.Username.Editor.Text())
		p.Password = v.Password.Editor.Text()
		p.Database = strings.TrimSpace(v.Database.Editor.Text())
		if v.Engine.Selected == 1 {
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
		p.ID = fmt.Sprintf("prof_%d", time.Now().UnixNano())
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
		return testDatabase(ctx, "sqlserver", mssqlDSN(p))
	case config.ProfileOracle:
		if strings.TrimSpace(p.OracleService()) == "" && strings.TrimSpace(p.OracleSID()) == "" {
			return fmt.Errorf("Oracle Service Name/SID 不能为空")
		}
		return testDatabase(ctx, "oracle", oracleDSN(p))
	case config.ProfileMySQL:
		return testDatabase(ctx, "mysql", mysqlDSN(p))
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

func mssqlDSN(p config.ConnectionProfile) string {
	u := &url.URL{Scheme: "sqlserver"}
	host := p.Host
	if p.Port != 0 {
		host = net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	}
	if p.User != "" {
		u.User = url.UserPassword(p.User, p.Password)
	}
	u.Host = host
	q := url.Values{}
	if p.Database != "" {
		q.Set("database", p.Database)
	}
	q.Set("app name", config.InternalMSSQLAppName)
	u.RawQuery = q.Encode()
	return u.String()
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
