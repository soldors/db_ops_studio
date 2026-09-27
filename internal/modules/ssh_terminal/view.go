package ssh_terminal

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	fontpkg "gioui.org/font"
	"gioui.org/io/key"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// ---------- 常量 ----------

const (
	termFontSize        = unit.Sp(config.DefaultSSHTerminalFontSize)
	cursorBlinkInterval = 500 * time.Millisecond
	transientTTL        = 3 * time.Second
	resizeDebounce      = 150 * time.Millisecond
	listTimeout         = 8 * time.Second
	sftpDrawerW         = 320
	sftpRowHeight       = unit.Dp(30)
)

// macroChip 是底部快捷宏。
type macroChip struct {
	label string
	cmd   string
	chip  *components.Chip
}

// sftpEntryUI 是抽屉列表行。
type sftpEntryUI struct {
	entry FileEntry
	path  string
}

// sftpTransfer 描述一次进行中的上传/下载。批量传输共用一条队列：
// index/count 是队列里的第几项，startedAt 用来算实时速度与剩余时间。
type sftpTransfer struct {
	id        int
	kind      sftpXferKind
	name      string
	total     int64
	done      int64
	active    bool
	err       string
	cancel    context.CancelFunc
	startedAt time.Time
	index     int
	count     int
}

// connPhaseView 是视图层的连接阶段（与引擎状态解耦）。
type connPhaseView uint8

const (
	phaseIdle connPhaseView = iota
	phaseConnecting
	phaseConnected
)

type engineMsg struct {
	state  ConnState
	detail string
}

type sftpListResult struct {
	seq  int
	dir  string
	ents []FileEntry
	err  string
}

type localPickerKind uint8

const (
	localPickerFile localPickerKind = iota
	localPickerFolder
)

type sftpActionKind uint8

const (
	sftpActionNone sftpActionKind = iota
	sftpActionCreateFile
	sftpActionCreateFolder
	sftpActionDelete
	sftpActionRename
)

// sftpSortKey 是文件列表的排序列。
type sftpSortKey uint8

const (
	sftpSortName sftpSortKey = iota
	sftpSortSize
	sftpSortDate
)

// sftpXferKind 区分传输条上的上传与下载。
type sftpXferKind uint8

const (
	xferNone sftpXferKind = iota
	xferDownload
	xferUpload
)

type localPathResult struct {
	path string
	err  error
	kind localPickerKind
}

type sftpActionResult struct {
	id   int
	kind sftpActionKind
	name string
	err  error
}

// xferTickMsg 是一次进度或收尾。批量传输用 index/count 说明排在第几项，
// name 跟着换项而变，所以进度消息要能带着它们一起回帧循环。
type xferTickMsg struct {
	id        int
	name      string
	done      int64
	total     int64
	err       string
	final     bool
	cancelled bool
	note      string
	index     int
	count     int
}

// image_Point 是可视区单元格坐标。
type image_Point struct {
	X, Y int
}

// View 是模块 5 的 Gio 视图：真实 SSH 终端 + SFTP 抽屉 + 宏命令栏。
type View struct {
	Host       *components.SelectBox
	NodeChip   *components.Chip
	SFTP       *components.Button
	Scripts    *components.Button
	ConnectBtn *components.Button

	sftpOpen bool
	sftpMax  bool // ⤢ 展开大视图

	showScripts bool
	extraMacros []macroChip
	macros      []macroChip

	// ---- SSH 引擎与状态 ----
	engine      *Engine
	engineMu    sync.RWMutex
	phase       connPhaseView
	stateDetail string
	stateCh     chan engineMsg

	outputMu sync.Mutex
	grid     *TerminalGrid
	parser   *vtParser

	profiles []config.ConnectionProfile

	// ---- 尺寸测量 ----
	terminalFont       string
	terminalFontSize   unit.Sp
	terminalBackground string
	// terminalHighlight 是「终端本地着色」偏好的落地值，每帧经 syncTerminalTheme
	// 写进网格；着色只在读取路径上做，所以它变了不需要重绘历史。
	terminalHighlight bool
	cellW, lineH      int
	measuredFor       interface{}
	termCols          int
	termRows          int
	lastResizeAt      time.Time
	pendingCols       int
	pendingRows       int
	hasPendingSz      bool

	// ---- 键盘 / 焦点 ----
	inputTag  struct{}
	focusWant bool

	// ---- 选择与剪贴板 ----
	selTag      struct{}
	selActive   bool
	selDragging bool
	selAX       int
	selAY       int
	selFX       int
	selFY       int
	pasteTag    struct{}

	// ---- 滚动 ----
	scrollOffset int

	// ---- 终端光标 ----
	cursorBlinkSince time.Time

	// ---- 状态文字 ----
	transientMsg string
	transientAt  time.Time

	// ---- SFTP ----
	sftpClient  *SFTPEngine
	sftpDir     string
	sftpEntries []sftpEntryUI
	sftpLoading bool
	sftpErr     string
	listCh      chan sftpListResult
	listQueueMu sync.Mutex
	listSeq     int
	sftpList    widget.List
	rowClicks   map[string]*widget.Clickable
	// sftpView 是「排序 + 过滤」之后真正渲染的行，首行恒为 ".."。渲染按它走，
	// Shift 连选也要按它取区间，所以不能等到排版时再算。
	sftpView []sftpEntryUI
	// sftpSelected 是选中集合（路径为键）；".." 不进集合。
	sftpSelected map[string]bool
	// sftpAnchor 是 Shift 连选的锚点，存的是 sftpView 下标，-1 表示没有。
	sftpAnchor    int
	sftpSort      sftpSortKey
	sftpSortAsc   bool
	sftpFilter    string
	sftpFilterEd  components.TextField
	sftpFilterClr *components.IconButton
	sftpSelectAll *components.IconButton
	// crumbClicks 服务顶部的面包屑：每一段的命中区按路径缓存，
	// 段数会随目录变化，用 map 才不会来回重建。
	crumbClicks map[string]*widget.Clickable
	// sftpHeadClicks 是三列表头的命中区，下标即 sftpSortKey。
	sftpHeadClicks []*widget.Clickable
	sftpHomeDir    string

	// sftpTogglePending records the next large-view transition for the
	// dedicated SSH diagnostic log. It is intentionally one-shot so normal
	// frames do not write to disk.
	sftpToggleSeq     uint64
	sftpToggleAt      time.Time
	sftpTogglePending bool

	sftpUpBtn              *components.IconButton
	sftpHomeBtn            *components.IconButton
	sftpRefreshBtn         *components.IconButton
	sftpExpandBtn          *components.IconButton
	sftpBrowseFileBtn      *components.IconButton
	sftpBrowseFolderBtn    *components.IconButton
	sftpUploadBtn          *components.Button
	sftpCancelBtn          *components.IconButton
	localPath              components.TextField
	configuredDownloadPath string
	localPathCh            chan localPathResult
	localPickerOpen        bool
	chooseFile             func() (string, error)
	chooseFolder           func() (string, error)
	sftpNewFileBtn         *components.IconButton
	sftpNewFolderBtn       *components.IconButton
	sftpDeleteBtn          *components.IconButton
	sftpRenameBtn          *components.IconButton
	sftpDownloadBtn        *components.IconButton
	sftpActionModal        components.ModalDialog
	sftpActionName         components.TextField
	sftpActionCancel       *components.Button
	sftpActionConfirm      *components.Button
	sftpActionKind         sftpActionKind
	sftpActionTarget       sftpEntryUI
	sftpActionTargets      []sftpEntryUI
	sftpActionError        string
	sftpActionBusy         bool
	sftpActionFocusWant    bool
	sftpActionCh           chan sftpActionResult
	sftpActionQueueMu      sync.Mutex
	nextSFTPActionID       int
	activeSFTPActionID     int
	transfer               sftpTransfer
	nextTransferID         int
	xferCh                 chan xferTickMsg
	xferQueueMu            sync.Mutex

	// ---- 多会话标签页 ----
	// sessionName 是这条会话绑定的 Profile 名。断开后仍保留，标签页才不会变成无名氏，
	// 用户才能一眼看出「这一页是 web-01，只是断了」。
	sessionName string
	// backgrounded 表示本会话这一帧没有参与布局。它的提示语要带上主机名，否则切在
	// 别的标签页上时只看到一句「删除成功」，不知道是哪台机器发出来的。
	backgrounded bool
	// onHostPick 把工作区拉进来决定「选择器换了一台主机」该怎么落地：复用已有标签页
	// 还是新开一页并连接。返回 true 表示已接管，View 不再就地重连。
	onHostPick func(idx int) bool

	invalidate func()
	nowFn      func() time.Time
}

// NewView 创建模块视图。
func NewView() *View {
	settings := config.LoadAppSettings().WithDefaults()
	v := &View{
		Host:               components.NewSelectBox(nil, icons.IconServer),
		NodeChip:           components.NewChip("未连接", ""),
		SFTP:               components.NewButton("SFTP 树", icons.IconFolder, components.ButtonTonal),
		Scripts:            components.NewButton("快捷脚本", icons.IconZap, components.ButtonTonal),
		stateCh:            make(chan engineMsg, 16),
		listCh:             make(chan sftpListResult, 1),
		xferCh:             make(chan xferTickMsg, 1),
		localPathCh:        make(chan localPathResult, 1),
		sftpActionCh:       make(chan sftpActionResult, 1),
		chooseFile:         chooseLocalFile,
		chooseFolder:       ChooseLocalFolder,
		termCols:           80,
		termRows:           24,
		sftpDir:            "/",
		sftpList:           widget.List{List: gio.List{Axis: gio.Vertical}},
		terminalFont:       settings.EffectiveSSHTerminalFont(),
		terminalFontSize:   unit.Sp(settings.EffectiveSSHTerminalFontSize()),
		terminalBackground: settings.EffectiveSSHTerminalBackground(),
		terminalHighlight:  settings.EffectiveSSHTerminalHighlight(),
		rowClicks:          make(map[string]*widget.Clickable),
		sftpSelected:       make(map[string]bool),
		crumbClicks:        make(map[string]*widget.Clickable),
		sftpAnchor:         -1,
		sftpSortAsc:        true,
		nowFn:              time.Now,
	}
	v.Host.Width = unit.Dp(240)
	v.Host.Highlight = true
	// 页签上的「×」是关会话，工具栏这颗只是状态徽章。再留一个「×」就成了同一行上
	// 两个长得一样、含义不同的按钮：断开走「断开」按钮，关页走页签。
	v.NodeChip.Closeable = false

	v.ConnectBtn = components.NewButton("连接", icons.IconPlay, components.ButtonFilled)
	v.ConnectBtn.OnClick = func() {
		if v.phase == phaseConnected || v.phase == phaseConnecting {
			v.disconnect("已主动断开")
		} else {
			v.connectCurrent(false)
		}
	}

	v.macros = []macroChip{
		{label: "top", cmd: "top", chip: components.NewChip("top", "")},
		{label: "df -h", cmd: "df -h", chip: components.NewChip("df -h", "")},
		{label: "free -m", cmd: "free -m", chip: components.NewChip("free -m", "")},
		{label: "tail -f", cmd: "tail -f /var/log/syslog", chip: components.NewChip("tail -f", "")},
	}
	for i := range v.macros {
		cmd := v.macros[i].cmd
		v.macros[i].chip.OnClick = func() { v.sendLine(cmd) }
	}

	v.extraMacros = []macroChip{
		{label: "sshd 状态", cmd: "systemctl status sshd"},
		{label: "journal 50", cmd: "journalctl -n 50 --no-pager"},
		{label: "网络 ip a", cmd: "ip a"},
		{label: "磁盘 du /", cmd: "du -sh /* 2>/dev/null | sort -rh | head -15"},
		{label: "uptime", cmd: "uptime"},
		{label: "who 在线", cmd: "who"},
		{label: "内存快照", cmd: "top -b -n 1 | head -24"},
	}

	v.SFTP.OnClick = func() { v.toggleSFTPOpen() }
	v.Scripts.OnClick = func() { v.showScripts = !v.showScripts }

	v.grid = NewTerminalGrid(v.termCols, v.termRows)
	v.grid.OnRespond = v.respondToRemote
	v.parser = NewVTParser(v.grid)

	v.localPath.Placeholder = `本地文件或下载目录，如 C:\pkgs\app.tar.gz`
	v.localPath.Editor.SingleLine = true
	v.configuredDownloadPath = downloadDirPath()
	v.localPath.Editor.SetText(v.configuredDownloadPath)

	v.sftpUpBtn = components.NewIconButton(icons.IconCollapse, "上级目录")
	v.sftpUpBtn.Ghost = true
	v.sftpUpBtn.OnClick = func() { v.navigate(parentOf(v.sftpDir)) }
	v.sftpHomeBtn = components.NewIconButton(icons.IconHome, "主目录")
	v.sftpHomeBtn.Ghost = true
	v.sftpHomeBtn.OnClick = func() {
		if v.sftpHomeDir == "" {
			v.setTransient("主目录未知，请先连接")
			v.invalidateFrame()
			return
		}
		v.navigate(v.sftpHomeDir)
	}
	v.sftpRefreshBtn = components.NewIconButton(icons.IconRefresh, "刷新")
	v.sftpRefreshBtn.Ghost = true
	v.sftpRefreshBtn.OnClick = func() { v.requestList(v.sftpDir) }
	v.sftpExpandBtn = components.NewIconButton(icons.IconExpand, "展开大视图")
	v.sftpExpandBtn.Ghost = true
	v.sftpExpandBtn.OnClick = v.toggleSFTPMax
	v.sftpBrowseFileBtn = components.NewIconButton(icons.IconFile, "选择本地文件")
	v.sftpBrowseFileBtn.Ghost = true
	v.sftpBrowseFileBtn.OnClick = func() { v.openLocalPathPicker(localPickerFile) }
	v.sftpBrowseFolderBtn = components.NewIconButton(icons.IconFolder, "选择本地目录")
	v.sftpBrowseFolderBtn.Ghost = true
	v.sftpBrowseFolderBtn.OnClick = func() { v.openLocalPathPicker(localPickerFolder) }
	v.sftpUploadBtn = components.NewButton("上传", icons.IconUpload, components.ButtonTonal)
	v.sftpUploadBtn.OnClick = func() { v.startUpload() }
	v.sftpNewFileBtn = components.NewIconButton(icons.IconFile, "新建文件")
	v.sftpNewFileBtn.Ghost = true
	v.sftpNewFileBtn.OnClick = func() { v.openSFTPActionDialog(sftpActionCreateFile) }
	v.sftpNewFolderBtn = components.NewIconButton(icons.IconFolder, "新建文件夹")
	v.sftpNewFolderBtn.Ghost = true
	v.sftpNewFolderBtn.OnClick = func() { v.openSFTPActionDialog(sftpActionCreateFolder) }
	v.sftpDeleteBtn = components.NewIconButton(icons.IconTrash, "删除")
	v.sftpDeleteBtn.Ghost = true
	v.sftpDeleteBtn.OnClick = func() { v.openSFTPActionDialog(sftpActionDelete) }
	v.sftpRenameBtn = components.NewIconButton(icons.IconNavOracle, "重命名")
	v.sftpRenameBtn.Ghost = true
	v.sftpRenameBtn.OnClick = func() { v.openSFTPActionDialog(sftpActionRename) }
	v.sftpDownloadBtn = components.NewIconButton(icons.IconExport, "下载选中")
	v.sftpDownloadBtn.Ghost = true
	v.sftpDownloadBtn.OnClick = func() { v.startSelectedDownload() }
	v.sftpFilterEd.Placeholder = "按名称过滤，如 .log"
	v.sftpFilterEd.PrefixIcon = icons.IconSearch
	v.sftpFilterEd.Editor.SingleLine = true
	v.sftpFilterClr = components.NewIconButton(icons.IconX, "清空过滤")
	v.sftpFilterClr.Ghost = true
	v.sftpFilterClr.OnClick = func() {
		v.sftpFilterEd.Editor.SetText("")
		v.applySFTPFilter("")
	}
	v.sftpSelectAll = components.NewIconButton(icons.IconCheck, "全选 / 取消全选")
	v.sftpSelectAll.Ghost = true
	v.sftpSelectAll.OnClick = v.toggleSelectAll
	v.sftpCancelBtn = components.NewIconButton(icons.IconX, "取消传输")
	v.sftpCancelBtn.Ghost = true
	v.sftpCancelBtn.OnClick = func() { v.cancelTransfer() }
	v.sftpActionName = components.TextField{Placeholder: "请输入名称"}
	v.sftpActionName.Editor.SingleLine = true
	v.sftpActionCancel = components.NewButton("取消", icons.IconX, components.ButtonTonal)
	v.sftpActionCancel.OnClick = v.closeSFTPActionDialog
	v.sftpActionConfirm = components.NewButton("确认", icons.IconCheck, components.ButtonFilled)
	v.sftpActionConfirm.OnClick = v.confirmSFTPAction

	return v
}

// SetInvalidate 注入整窗重绘回调。
func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

func (v *View) Shutdown(ctx context.Context) error {
	// 预算已经用完就不再开始关闭动作。这里跳过的是 sftpClient.Close() 与等 run 退出
	// 两步——前者会在一条死 TCP 上写请求而整个不再返回，正是预算要避免的那种阻塞。
	// 放手是安全的：run() 一返回进程就 os.Exit，句柄由系统收。
	if err := ctx.Err(); err != nil {
		return err
	}
	v.engineMu.Lock()
	e := v.engine
	v.engine = nil
	v.engineMu.Unlock()
	if v.transfer.cancel != nil {
		v.transfer.cancel()
	}
	if v.sftpClient != nil {
		_ = v.sftpClient.Close()
		v.sftpClient = nil
	}
	if e != nil {
		e.Stop(ctx)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

// toggleSFTPOpen only changes the view state. Directory contents are kept
// intact so opening the drawer never waits for a remote request.
func (v *View) toggleSFTPOpen() {
	v.sftpOpen = !v.sftpOpen
	v.invalidateFrame()
}

// toggleSFTPMax switches between the side drawer and the full-workspace view.
// The transition is deliberately O(1): no SFTP request, sorting, or terminal
// operation is allowed in the click callback.
func (v *View) toggleSFTPMax() {
	if !v.sftpOpen {
		return
	}
	from := v.sftpMax
	v.sftpMax = !from
	v.sftpToggleSeq++
	v.sftpToggleAt = time.Now()
	v.sftpTogglePending = true
	diagnostics.SSHf("sftp.view.toggle.begin seq=%d from_max=%t to_max=%t entries=%d", v.sftpToggleSeq, from, v.sftpMax, len(v.sftpEntries))
	v.invalidateFrame()
}

func (v *View) finishSFTPToggleTrace() {
	if !v.sftpTogglePending {
		return
	}
	v.sftpTogglePending = false
	diagnostics.SSHf("sftp.view.toggle.done seq=%d max=%t elapsed_us=%d entries=%d list_first=%d list_offset=%d list_count=%d terminal=%dx%d", v.sftpToggleSeq, v.sftpMax, time.Since(v.sftpToggleAt).Microseconds(), len(v.sftpEntries), v.sftpList.Position.First, v.sftpList.Position.Offset, v.sftpList.Position.Count, v.termCols, v.termRows)
}

// SetDownloadPath 应用全局 SSH 设置中的下载目录。
// 已经手动填写了共享路径输入框时保留用户输入，避免设置页的保存动作
// 覆盖当前 SFTP 上传文件路径；下次重新打开抽屉时仍会使用新配置。
func (v *View) SetDownloadPath(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = downloadDirPath()
	}
	current := strings.TrimSpace(v.localPath.Editor.Text())
	if !v.sftpOpen || current == "" || current == v.configuredDownloadPath {
		v.localPath.Editor.SetText(path)
	}
	v.configuredDownloadPath = path
}

// SetSSHTerminalSettings 应用全局 SSH 终端偏好，并立即刷新已打开的终端。
func (v *View) SetSSHTerminalSettings(font string, size float32, background string, highlight bool) {
	font = strings.TrimSpace(font)
	if font == "" {
		font = config.DefaultSSHTerminalFont
	}
	if size <= 0 {
		size = config.DefaultSSHTerminalFontSize
	}
	switch background {
	case config.SSHTerminalBackgroundDark, config.SSHTerminalBackgroundLight:
	default:
		background = config.SSHTerminalBackgroundFollow
	}
	fontChanged := v.terminalFont != font
	sizeChanged := v.terminalFontSize != unit.Sp(size)
	backgroundChanged := v.terminalBackground != background
	highlightChanged := v.terminalHighlight != highlight
	v.terminalFont = font
	v.terminalFontSize = unit.Sp(size)
	v.terminalBackground = background
	v.terminalHighlight = highlight
	if fontChanged || sizeChanged {
		v.measuredFor = nil
		v.cellW = 0
		v.lineH = 0
	}
	if fontChanged || sizeChanged || backgroundChanged || highlightChanged {
		v.syncTerminalTheme()
		v.invalidateFrame()
	}
}

// StatusText 底部状态栏实时状态（与模块内状态栏同源，取左侧摘要）。
func (v *View) StatusText() string {
	switch v.phase {
	case phaseConnecting:
		if strings.TrimSpace(v.stateDetail) != "" {
			return "SSH终端 | " + v.stateDetail
		}
		return "SSH终端 | 连接中…"
	case phaseConnected:
		target := ""
		if cfg := v.engine.Config(); cfg.Host != "" {
			target = " | " + cfg.DisplayTarget()
		}
		return "SSH终端 | 已连接" + target + fmt.Sprintf(" | 终端 %dx%d", v.termCols, v.termRows)
	default:
		return "SSH终端 | 未连接 —— 选择主机后点击「连接」"
	}
}

func (v *View) invalidateFrame() {
	if v.invalidate != nil {
		v.invalidate()
	}
}

func (v *View) resetCursorBlink() {
	v.cursorBlinkSince = time.Time{}
}

// cursorBlinkOn keeps the terminal cursor visible immediately after a reset
// and schedules the next visibility transition without a background ticker.
func (v *View) cursorBlinkOn(gtx gio.Context) bool {
	now := time.Now()
	if v.nowFn != nil {
		now = v.nowFn()
	}
	if v.cursorBlinkSince.IsZero() {
		v.cursorBlinkSince = now
	}
	elapsed := now.Sub(v.cursorBlinkSince)
	if elapsed < 0 {
		v.cursorBlinkSince = now
		elapsed = 0
	}
	phase := elapsed / cursorBlinkInterval
	next := v.cursorBlinkSince.Add((phase + 1) * cursorBlinkInterval)
	gtx.Execute(op.InvalidateCmd{At: next})
	return phase%2 == 0
}

// setTransient 设置 3 秒自动消失的提示。
func (v *View) setTransient(msg string) {
	if v.backgrounded && v.sessionName != "" {
		msg = "「" + v.sessionName + "」" + msg
	}
	v.transientMsg = msg
	v.transientAt = v.nowFn()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ---------- 连接生命周期 ----------

// profileLabel 是主机选择器里的显示串。工作区新建标签页时要按同一格式预填，
// 否则 syncProfiles 的名称匹配会对不上。
func profileLabel(p config.ConnectionProfile) string {
	return fmt.Sprintf("%s (%s@%s:%d)", p.Name, p.User, p.Host, p.Port)
}

func (v *View) syncProfiles() {
	v.profiles = config.ProfilesByType(config.ProfileSSH)
	names := make([]string, len(v.profiles))
	for i, p := range v.profiles {
		names[i] = profileLabel(p)
	}
	if strings.Join(names, "|") != strings.Join(v.Host.Options, "|") {
		cur := ""
		if v.Host.Selected >= 0 && v.Host.Selected < len(v.Host.Options) {
			cur = v.Host.Options[v.Host.Selected]
		}
		v.Host.Options = names
		idx := 0
		for i, n := range names {
			if n == cur {
				idx = i
				break
			}
		}
		if !(v.Host.Selected < len(names) && names[v.Host.Selected] == cur) {
			v.Host.Selected = idx
		}
		if v.Host.Selected >= len(names) {
			v.Host.Selected = 0
		}
	}
	v.Host.OnChange = func(idx int) {
		// 挂在外层标签页上时，换主机意味着「去另一台机器」，由工作区决定是切到已有
		// 标签页还是新开一页；没有工作区接管时才退回就地重连的老行为。
		if v.onHostPick != nil && v.onHostPick(idx) {
			return
		}
		v.connectCurrent(true)
	}
}

func (v *View) currentProfile() (config.ConnectionProfile, bool) {
	return v.profileAt(v.Host.Selected)
}

// profileAt 返回主机选择器第 idx 项对应的 Profile。
func (v *View) profileAt(idx int) (config.ConnectionProfile, bool) {
	if idx < 0 || idx >= len(v.profiles) {
		return config.ConnectionProfile{}, false
	}
	return v.profiles[idx], true
}

// connectCurrent 使用当前选择的资产建立连接；force=true 时同名也重连。
func (v *View) connectCurrent(force bool) {
	prof, ok := v.currentProfile()
	if !ok {
		v.setTransient("请先在设置中心添加 SSH 主机凭据")
		v.invalidateFrame()
		return
	}
	v.connectProfile(prof, force)
}

// connectProfile 连接指定 Profile。工作区新开标签页时目标主机来自别的标签页的
// 选择器，那一张 View 还没跑过 syncProfiles、按下标取不到资产，只能把 Profile 直接递进来。
func (v *View) connectProfile(prof config.ConnectionProfile, force bool) {
	if prof.Name != "" {
		v.sessionName = prof.Name
	}
	if !force && v.phase == phaseConnected && v.engine != nil && v.engine.Config().Name == prof.Name {
		return
	}
	v.teardownEngine()

	e := NewEngine(EngineConfig{
		Name:     prof.Name,
		Host:     prof.Host,
		Port:     prof.Port,
		User:     prof.User,
		Password: prof.Password,
	})
	e.OnOutput = func(b []byte) {
		v.engineMu.RLock()
		current := v.engine == e
		v.engineMu.RUnlock()
		if current {
			v.onEngineOutput(b)
		}
	}
	e.OnState = func(s ConnState, detail string) {
		v.engineMu.RLock()
		current := v.engine == e
		v.engineMu.RUnlock()
		if !current {
			return
		}
		select {
		case v.stateCh <- engineMsg{state: s, detail: detail}:
		default:
		}
	}
	v.engineMu.Lock()
	v.engine = e
	v.engineMu.Unlock()
	if err := e.Start(v.termCols, v.termRows); err != nil {
		v.phase = phaseIdle
		v.stateDetail = err.Error()
		v.setTransient(err.Error())
		v.engineMu.Lock()
		v.engine = nil
		v.engineMu.Unlock()
		v.invalidateFrame()
		return
	}
	v.phase = phaseConnecting
	v.stateDetail = "正在连接 " + e.Config().Addr() + " …"
	v.outputMu.Lock()
	v.grid.FullReset()
	v.outputMu.Unlock()
	v.resetCursorBlink()
	v.scrollOffset = 0
	v.focusWant = true
	v.invalidateFrame()
}

// teardownEngine 停止引擎并释放 SFTP 会话与列表状态。
func (v *View) teardownEngine() {
	v.listSeq++
	v.activeSFTPActionID = 0
	v.sftpActionBusy = false
	v.sftpActionModal.Hide()
	v.sftpActionKind = sftpActionNone
	v.sftpActionTarget = sftpEntryUI{}
	v.sftpActionError = ""
	v.sftpActionFocusWant = false
	if v.transfer.active && v.transfer.cancel != nil {
		v.transfer.cancel()
	}
	v.transfer = sftpTransfer{}
	if v.sftpClient != nil {
		_ = v.sftpClient.Close()
		v.sftpClient = nil
	}
	v.sftpEntries = nil
	v.sftpErr = ""
	v.sftpLoading = false
	v.sftpView = nil
	v.clearSFTPSelection()
	v.rowClicks = nil
	v.sftpList.Position = gio.Position{}
	v.sftpList.ScrollToEnd = false
	v.engineMu.Lock()
	e := v.engine
	v.engine = nil
	v.engineMu.Unlock()
	if e != nil {
		// 用户主动关页签/断开，不在退出预算里：等满 stopWaitGrace 是可接受的，
		// 半开的会话留在 UI 上比多等两秒更糟。
		e.Stop(context.Background())
	}
	v.selActive = false
	v.selDragging = false
	v.scrollOffset = 0
	v.resetCursorBlink()
}

func (v *View) disconnect(reason string) {
	v.teardownEngine()
	v.phase = phaseIdle
	v.stateDetail = reason
	v.setTransient(reason)
	v.invalidateFrame()
}

// requestFocus 在标签页被切回前台时重新申请键盘焦点。没参与布局的那几页推不出命中区，
// Gio 会把焦点从它们的 inputTag 上收回，不主动要回来的话切回去第一下按键会落空。
func (v *View) requestFocus() {
	v.focusWant = true
}

// syncPickerToSession 让主机选择器跟着这一页的会话走。在别的页面上选了另一台主机时，
// 本机选择器会被一起改掉，切回来若不拨回去就会显示「连着 A、下拉框指着 B」。
func (v *View) syncPickerToSession() {
	if v.sessionName == "" {
		return
	}
	for i, p := range v.profiles {
		if p.Name == v.sessionName {
			v.Host.Selected = i
			return
		}
	}
}

// onEngineOutput 在引擎读 goroutine 中被调用：喂解析器并请求重绘。
func (v *View) onEngineOutput(b []byte) {
	v.outputMu.Lock()
	v.parser.Feed(b)
	v.outputMu.Unlock()
	v.invalidateFrame()
}

// respondToRemote 转发 CPR 等查询应答到 PTY stdin。
func (v *View) respondToRemote(s string) {
	v.engineMu.RLock()
	e := v.engine
	v.engineMu.RUnlock()
	if e != nil && e.State() == StateConnected {
		_ = e.Write([]byte(s))
	}
}

func (v *View) drainEngineState() {
	for {
		select {
		case msg := <-v.stateCh:
			switch msg.state {
			case StateConnected:
				v.phase = phaseConnected
				v.resetCursorBlink()
				v.focusWant = true
				v.setupSFTP()
			case StateClosed:
				if v.phase == phaseConnected || v.phase == phaseConnecting {
					v.phase = phaseIdle
					v.stateDetail = msg.detail
					v.setTransient(msg.detail)
					v.teardownEngine()
				}
			default:
				v.stateDetail = msg.detail
			}
		default:
			return
		}
	}
}

// sendRaw 发送原始字节到 PTY 并回到跟随底部模式。
func (v *View) sendRaw(b []byte) bool {
	v.engineMu.RLock()
	e := v.engine
	v.engineMu.RUnlock()
	if v.phase != phaseConnected || e == nil {
		return false
	}
	if err := e.Write(b); err != nil {
		return false
	}
	v.scrollOffset = 0
	v.resetCursorBlink()
	return true
}

// sendLine 发送一行命令（宏/脚本）。
func (v *View) sendLine(cmd string) {
	if !v.sendRaw(append([]byte(cmd), '\r')) {
		v.setTransient("终端未连接，无法执行")
	}
	v.invalidateFrame()
}

// ---------- Layout 主流程 ----------

// pumpAsync 收拢所有后台通道。工作区每帧对每个标签页都调它，包括没有参与布局的：
// 停在后台的会话也要及时看到「连上了 / 断了 / 目录列完了」，否则状态挤在容量只有
// 一两格的通道里被丢掉，切回来时那一页还停在「连接中…」。
func (v *View) pumpAsync() {
	v.drainEngineState()
	v.drainSFTPResults()
	v.drainSFTPActionResults()
	v.drainXferTicks()
	v.drainLocalPathResults()
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	defer v.finishSFTPToggleTrace()
	v.syncProfiles()
	v.pumpAsync()
	v.processSFTPActionKeys(gtx)

	if v.focusWant {
		v.focusWant = false
		gtx.Execute(key.FocusCmd{Tag: &v.inputTag})
	}
	if v.sftpActionFocusWant && v.sftpActionModal.Visible {
		v.sftpActionFocusWant = false
		gtx.Execute(key.FocusCmd{Tag: &v.sftpActionName.Editor})
	}
	v.maybeFlushResize()

	baseGtx := gtx
	if v.sftpActionModal.Visible {
		baseGtx = gtx.Disabled()
	}
	dims := gio.Flex{Axis: gio.Vertical}.Layout(baseGtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if v.showScripts {
				return v.layoutScriptMenu(gtx, th)
			}
			return gio.Dimensions{}
		}),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutBody(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutMacros(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutStatus(gtx, th) }),
	)
	if !v.sftpActionModal.Visible {
		return dims
	}
	return v.sftpActionModal.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return v.layoutSFTPActionDialog(gtx, th)
	})
}

// openLocalPathPicker starts a native picker away from Gio's frame loop. The
// Win32 picker is modal and blocks until it closes, so invoking it from a
// widget click callback would freeze painting and input for the application.
func (v *View) openLocalPathPicker(kind localPickerKind) {
	if v.localPickerOpen {
		return
	}
	v.localPickerOpen = true
	choose := v.chooseFile
	message := "正在选择本地文件…"
	if kind == localPickerFolder {
		choose = v.chooseFolder
		message = "正在选择本地目录…"
	}
	if choose == nil {
		if kind == localPickerFolder {
			choose = ChooseLocalFolder
		} else {
			choose = chooseLocalFile
		}
	}
	go func() {
		path, err := choose()
		select {
		case v.localPathCh <- localPathResult{path: path, err: err, kind: kind}:
		default:
		}
		v.invalidateFrame()
	}()
	v.setTransient(message)
	v.invalidateFrame()
}

func (v *View) drainLocalPathResults() {
	for {
		select {
		case res := <-v.localPathCh:
			v.localPickerOpen = false
			if res.err != nil {
				label := "文件"
				if res.kind == localPickerFolder {
					label = "目录"
				}
				v.setTransient("选择本地" + label + "失败: " + res.err.Error())
				continue
			}
			if res.path != "" {
				v.localPath.Editor.SetText(res.path)
				label := "文件"
				if res.kind == localPickerFolder {
					label = "目录"
				}
				v.setTransient("已选择本地" + label)
			}
		default:
			return
		}
	}
}

// layoutMacros 底部快捷宏命令栏（对标 Xshell 快捷命令条）。
func (v *View) layoutMacros(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(theme.QuickBarHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(theme.Pad12), Right: unit.Dp(theme.Pad12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return components.VCenterLeft(gtx, func(gtx gio.Context) gio.Dimensions {
				return v.layoutMacroContent(gtx, th)
			})
		})
	})
	// 原型快捷条贴在终端下方，用 border-t 分隔。
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, 0, dims.Size.X, 1))
	return dims
}

func (v *View) layoutMacroContent(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	children := make([]gio.FlexChild, 0, len(v.macros)+2)
	children = append(children,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "快捷执行:")
			lbl.Color = theme.ColorOutline
			lbl.TextSize = theme.FontSmall
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad8)}.Layout),
	)
	for i := range v.macros {
		m := &v.macros[i]
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return m.chip.Layout(gtx, th)
		}))
		children = append(children, gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad8)}.Layout))
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	switch v.phase {
	case phaseConnected:
		v.ConnectBtn.Label = "断开"
		v.ConnectBtn.Kind = components.ButtonTonal
	case phaseConnecting:
		v.ConnectBtn.Label = "连接中…"
	default:
		v.ConnectBtn.Label = "连接"
		v.ConnectBtn.Kind = components.ButtonFilled
	}
	if v.phase == phaseConnected && v.engine != nil {
		v.NodeChip.Label = v.engine.Config().Name
		v.NodeChip.Selected = true
	} else {
		v.NodeChip.Label = "未连接"
		v.NodeChip.Selected = false
	}

	return components.Band(gtx, theme.ToolbarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return v.layoutToolbarContent(gtx, th)
	})
}

func (v *View) layoutToolbarContent(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Host.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ConnectBtn.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.NodeChip.Layout(gtx, th) }),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.SFTP.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Scripts.Layout(gtx, th) }),
			)
		}),
	)
}

// layoutScriptMenu 快捷脚本扩展菜单行。
func (v *View) layoutScriptMenu(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			children := make([]gio.FlexChild, 0, len(v.extraMacros)+1)
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				lbl := material.Body1(th.Theme, "更多脚本:")
				lbl.Color = theme.ColorOutline
				lbl.TextSize = unit.Sp(11)
				return lbl.Layout(gtx)
			}))
			for i := range v.extraMacros {
				i := i
				m := &v.extraMacros[i]
				if m.chip == nil {
					cmd := m.cmd
					chip := components.NewChip(m.label, "")
					chip.OnClick = func() { v.sendLine(cmd) }
					m.chip = chip
				}
				children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					gtx.Constraints.Min.Y = gtx.Dp(24)
					gtx.Constraints.Max.Y = gtx.Dp(24)
					return m.chip.Layout(gtx, th)
				}))
			}
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
		})
	})
}

func (v *View) layoutBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.sftpOpen && v.sftpMax {
		return v.layoutSFTPDrawer(gtx, th)
	}
	children := []gio.FlexChild{
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutTerminal(gtx, th) }),
	}
	if v.sftpOpen {
		children = append(children,
			gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSFTPDrawer(gtx, th) }),
		)
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, children...)
}

// ---------- 终端区 ----------

func (v *View) layoutTerminal(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.syncTerminalTheme()
	return components.Background(gtx, v.terminalBackgroundColor(), func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(theme.Pad16), Right: unit.Dp(theme.Pad16), Top: unit.Dp(theme.Pad16), Bottom: unit.Dp(theme.Pad16)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			v.measureCell(gtx, th)
			v.syncGridSize(gtx)
			v.handleInput(gtx)
			return gio.Stack{}.Layout(gtx,
				gio.Stacked(func(gtx gio.Context) gio.Dimensions { return v.renderScreen(gtx, th) }),
				gio.Stacked(func(gtx gio.Context) gio.Dimensions {
					if v.phase == phaseIdle {
						v.overlayHint(gtx, th)
					}
					return gio.Dimensions{}
				}),
			)
		})
	})
}

// syncTerminalTheme 将全局主题的语义色同步到终端默认前景/背景色，并带上本地着色开关。
// ANSI 明确设置的输出颜色由 TerminalGrid 保留，不会被主题切换覆盖。
func (v *View) syncTerminalTheme() {
	if v.grid == nil {
		return
	}
	fg, bg := v.terminalColors()
	v.outputMu.Lock()
	v.grid.SetDefaultColors(fg, bg)
	v.grid.SetLocalHighlight(v.terminalHighlight)
	v.outputMu.Unlock()
}

// terminalColors 返回当前 SSH 终端背景模式对应的默认前景/背景色。
// follow 使用当前全局主题，dark/light 使用固定的深浅终端色板；
// 两者都刻意避开纯黑/纯白，保证长时间读屏不刺眼。
func (v *View) terminalColors() (fg, bg color.NRGBA) {
	switch v.terminalBackground {
	case config.SSHTerminalBackgroundDark:
		p := theme.DarkPalette()
		return p.OnSurface, p.TerminalSurface
	case config.SSHTerminalBackgroundLight:
		p := theme.LightPalette()
		return p.OnSurface, p.TerminalSurface
	default:
		return theme.ColorOnSurface, theme.ColorTerminalSurface
	}
}

func (v *View) terminalForegroundColor() color.NRGBA {
	fg, _ := v.terminalColors()
	return fg
}

func (v *View) terminalBackgroundColor() color.NRGBA {
	_, bg := v.terminalColors()
	return bg
}

func (v *View) effectiveTerminalFont() string {
	if font := strings.TrimSpace(v.terminalFont); font != "" {
		return string(theme.TypefaceWithCJKFallback(font))
	}
	return string(theme.TypefaceWithCJKFallback(config.DefaultSSHTerminalFont))
}

func (v *View) effectiveTerminalFontSize() unit.Sp {
	if v.terminalFontSize > 0 {
		return v.terminalFontSize
	}
	return termFontSize
}

// measureCell 用探针标签测量等宽字符单元（按主题缓存）。
func (v *View) measureCell(gtx gio.Context, th *theme.Theme) {
	if v.measuredFor == th && v.cellW > 0 && v.lineH > 0 {
		return
	}
	macro := op.Record(gtx.Ops)
	lbl := material.Body1(th.Theme, "MMMMMMMMMM")
	lbl.Font = fontpkg.Font{Typeface: fontpkg.Typeface(v.effectiveTerminalFont())}
	fontSize := v.effectiveTerminalFontSize()
	lbl.TextSize = fontSize
	// The terminal is laid out by Flexed with a large minimum constraint.
	// Measuring with that constraint makes the probe label report the whole
	// viewport as its size, which collapses the grid to a few rows and columns.
	measureGtx := gtx
	measureGtx.Constraints.Min = image.Point{}
	lbl.MaxLines = 1
	dims := lbl.Layout(measureGtx)
	macro.Stop()

	w := dims.Size.X / 10
	h := dims.Size.Y
	if w <= 2 {
		w = gtx.Dp(unit.Dp(float32(fontSize)*6/10)) + 1
	}
	if h <= 4 {
		h = gtx.Dp(unit.Dp(float32(fontSize) * 3 / 2))
	}
	v.cellW, v.lineH = w, h
	v.measuredFor = th
}

// syncGridSize 按内容区大小调整网格并安排远端窗口变化。
func (v *View) syncGridSize(gtx gio.Context) {
	cols := clampInt(gtx.Constraints.Max.X/maxInt(v.cellW, 4), 4, 512)
	rows := clampInt(gtx.Constraints.Max.Y/maxInt(v.lineH, 6), 3, 256)
	if cols == v.termCols && rows == v.termRows {
		return
	}
	v.termCols, v.termRows = cols, rows
	v.outputMu.Lock()
	v.grid.Resize(cols, rows)
	// 夹滚动位置也要在锁内：Rows()/TotalRows() 读的是 grid.rows 与 scrollback 的
	// 长度，而引擎协程正拿着同一把锁往里 append、甚至从头重切那段切片。
	v.scrollOffset = clampInt(v.scrollOffset, 0, v.maxScrollOffset())
	v.outputMu.Unlock()
	v.selActive = false
	v.pendingCols, v.pendingRows = cols, rows
	v.hasPendingSz = true
}

func (v *View) maybeFlushResize() {
	if !v.hasPendingSz {
		return
	}
	now := v.nowFn()
	if !v.lastResizeAt.IsZero() && now.Sub(v.lastResizeAt) < resizeDebounce {
		return
	}
	v.lastResizeAt = now
	v.hasPendingSz = false
	v.engineMu.RLock()
	e := v.engine
	v.engineMu.RUnlock()
	if e != nil && e.State() == StateConnected {
		_ = e.Resize(v.pendingCols, v.pendingRows)
	}
}

// maxScrollOffset 返回当前可回滚的最大滚动偏移。调用方必须持有 outputMu：
// 它读的是 grid.rows 与 scrollback 的长度，这两样由引擎协程在同一把锁下改写。
func (v *View) maxScrollOffset() int {
	return maxInt(v.grid.TotalRows()-v.grid.Rows(), 0)
}

// renderScreen 绘制可见屏幕、选区高亮与光标。调用方无需持锁。
func (v *View) renderScreen(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.outputMu.Lock()
	offset := clampInt(v.scrollOffset, 0, v.maxScrollOffset())
	v.scrollOffset = offset
	linePitch := maxInt(v.lineH, 6)
	count := gtx.Constraints.Max.Y / linePitch
	rows := v.grid.VisibleRows(offset, count)
	cursorVisible := v.phase == phaseConnected && v.grid.CursorVisible() && offset == 0
	cursorX, cursorY := v.grid.CursorX(), v.grid.CursorY()
	v.outputMu.Unlock()

	if v.selActive {
		v.paintSelectionRects(gtx, count)
	}

	dims := gio.Flex{Axis: gio.Vertical}.Layout(gtx, v.rowChildren(gtx, th, rows, linePitch)...)
	// Draw the cursor after the rows while the operation origin is still the
	// terminal viewport origin. It must not be a synthetic Flex child because
	// that child would start at the bottom of the row list.
	v.drawCursor(gtx, linePitch, cursorVisible, cursorX, cursorY)
	return dims
}

func (v *View) rowChildren(gtx gio.Context, th *theme.Theme, rows [][]Run, linePitch int) []gio.FlexChild {
	children := make([]gio.FlexChild, 0, len(rows))
	for ri := range rows {
		runs := rows[ri]
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.Y = linePitch
			gtx.Constraints.Max.Y = linePitch
			return drawTermRow(gtx, th, runs, v.effectiveTerminalFont(), v.effectiveTerminalFontSize())
		}))
	}
	return children
}

// ---------- SFTP ----------

// setupSFTP 连接建立后创建 SFTP 会话并定位到远端主目录。
func (v *View) setupSFTP() {
	e := v.engine
	if e == nil {
		return
	}
	client := e.Client()
	if client == nil {
		return
	}
	se, err := NewSFTPEngine(client)
	if err != nil {
		v.sftpErr = "SFTP 初始化失败: " + err.Error()
		return
	}
	v.sftpClient = se
	if rp, rerr := se.RealPath("."); rerr == nil && rp != "" {
		v.sftpDir = rp
		v.sftpHomeDir = rp
	} else {
		v.sftpDir = "/"
		v.sftpHomeDir = "/"
	}
	v.requestList(v.sftpDir)
}

// requestList 异步列出目录（带代际号防串台）。
func (v *View) requestList(dir string) {
	if dir == "" {
		dir = "/"
	}
	v.listSeq++
	seq := v.listSeq
	se := v.sftpClient
	if se == nil {
		return
	}
	v.sftpLoading = true
	v.sftpErr = ""
	v.clearSFTPSelection()
	v.invalidateFrame()
	sortKey, sortAsc := v.sftpSort, v.sftpSortAsc
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
		defer cancel()
		ents, err := se.List(ctx, dir)
		if err == nil {
			sortSFTPEntries(ents, sortKey, sortAsc)
		}
		res := sftpListResult{seq: seq, dir: dir, ents: ents}
		if err != nil {
			res.err = err.Error()
		}
		v.enqueueSFTPResult(res)
		v.invalidateFrame()
	}()
}

// enqueueSFTPResult 保证目录加载通道只保留最新结果。
// 用户连续点击刷新/切换目录时，旧结果没有消费价值，不能占满通道把最新结果丢掉。
func (v *View) enqueueSFTPResult(res sftpListResult) {
	v.listQueueMu.Lock()
	defer v.listQueueMu.Unlock()

	// Results can finish out of order. Never let an older request replace a
	// newer result that is already waiting for the frame loop.
	select {
	case queued := <-v.listCh:
		if queued.seq > res.seq {
			v.listCh <- queued
			return
		}
	default:
	}
	select {
	case v.listCh <- res:
		return
	default:
	}
}

func (v *View) drainSFTPResults() {
	for {
		select {
		case res := <-v.listCh:
			if res.seq != v.listSeq {
				continue // 过期结果
			}
			v.sftpLoading = false
			v.rowClicks = nil
			v.sftpList.Position = gio.Position{}
			v.sftpList.ScrollToEnd = false
			if res.err != "" {
				v.sftpErr = res.err
				v.sftpEntries = nil
				v.rebuildSFTPView()
				continue
			}
			v.sftpDir = res.dir
			ents := make([]sftpEntryUI, 0, len(res.ents))
			for _, en := range res.ents {
				ents = append(ents, sftpEntryUI{entry: en, path: joinRemote(res.dir, en.Name)})
			}
			v.sftpEntries = ents
			v.rebuildSFTPView()
		default:
			return
		}
	}
}

// sortSFTPEntries keeps directory sorting off the Gio frame loop. Large
// remote directories should not make the first visible frame wait for
// O(n log n) work.
func sortSFTPEntries(ents []FileEntry, key sftpSortKey, asc bool) {
	sort.SliceStable(ents, func(i, j int) bool {
		return sftpEntryLess(ents[i], ents[j], key, asc)
	})
}

// sortSFTPEntryListView 是同一套判据作用在已包好路径的行上：点列头换排序时
// 不再走网络，就地重排即可。
func sortSFTPEntryListView(ents []sftpEntryUI, key sftpSortKey, asc bool) {
	sort.SliceStable(ents, func(i, j int) bool {
		return sftpEntryLess(ents[i].entry, ents[j].entry, key, asc)
	})
}

// sftpEntryLess 是列表排序的唯一判据。目录恒排在前面：按大小倒排时若让空目录
// （size 恒为 0 或 4096）混进文件堆里，「先进目录再找文件」这条动线就断了。
// 所选列相同（目录之间）时回到名称。
func sftpEntryLess(a, b FileEntry, key sftpSortKey, asc bool) bool {
	if a.IsDir != b.IsDir {
		return a.IsDir
	}
	c := 0
	switch key {
	case sftpSortSize:
		c = cmpInt64(a.Size, b.Size)
	case sftpSortDate:
		c = cmpTime(a.ModTime, b.ModTime)
	}
	if c == 0 {
		c = compareEntryNames(a.Name, b.Name)
	}
	if asc {
		return c < 0
	}
	return c > 0
}

func compareEntryNames(a, b string) int {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la != lb {
		return strings.Compare(la, lb)
	}
	return strings.Compare(a, b)
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func cmpTime(a, b time.Time) int {
	switch {
	case a.Before(b):
		return -1
	case a.After(b):
		return 1
	}
	return 0
}

// rebuildSFTPView 把「排序后的条目 + 过滤串」压成真正渲染的行，首行恒为 ".."。
// 过滤与 Shift 连选都要有一份稳定的可见顺序，所以不能等到排版时再算。
// 顺带把被过滤掉的选中项剔出选择集：批量删除/下载绝不能碰到用户看不见的行。
func (v *View) rebuildSFTPView() {
	// 锚点存的是行号，而过滤会换掉整个行序：先记下它指向哪条路径，重排后按路径
	// 找回原位置。留着旧行号，下一次 Shift 连选就会打到用户从没看过的行上。
	var anchorPath string
	if v.sftpAnchor > 0 && v.sftpAnchor < len(v.sftpView) {
		anchorPath = v.sftpView[v.sftpAnchor].path
	}
	view := make([]sftpEntryUI, 0, len(v.sftpEntries)+1)
	view = append(view, sftpEntryUI{entry: FileEntry{Name: "..", IsDir: true}, path: parentOf(v.sftpDir)})
	needle := strings.ToLower(strings.TrimSpace(v.sftpFilter))
	for _, ui := range v.sftpEntries {
		if needle != "" && !strings.Contains(strings.ToLower(ui.entry.Name), needle) {
			continue
		}
		view = append(view, ui)
	}
	v.sftpView = view
	if len(v.sftpSelected) > 0 {
		keep := make(map[string]bool, len(v.sftpSelected))
		for _, ui := range view {
			if v.sftpSelected[ui.path] {
				keep[ui.path] = true
			}
		}
		v.sftpSelected = keep
	}
	v.sftpAnchor = -1
	if anchorPath != "" {
		for i, ui := range view {
			if ui.path == anchorPath {
				v.sftpAnchor = i
				break
			}
		}
	}
}

func (v *View) applySFTPFilter(text string) {
	v.sftpFilter = text
	v.sftpList.Position = gio.Position{}
	v.rebuildSFTPView()
	v.invalidateFrame()
}

// applySFTPSort 点同一列翻转方向，点别的列从升序开始（与资源管理器一致）。
func (v *View) applySFTPSort(key sftpSortKey) {
	if v.sftpSort == key {
		v.sftpSortAsc = !v.sftpSortAsc
	} else {
		v.sftpSort = key
		v.sftpSortAsc = true
	}
	sortSFTPEntryListView(v.sftpEntries, v.sftpSort, v.sftpSortAsc)
	v.sftpList.Position = gio.Position{}
	v.rebuildSFTPView()
	v.invalidateFrame()
}

// selectSFTPRow 处理一次行点击：普通点击单选，Ctrl 加/减，Shift 以锚点连选。
// 修饰键取自 pointer.Event.Modifiers —— Windows 驱动在按下/松开时一并上报，
// 所以这套多选不需要键盘焦点，不会跟终端抢按键。
func (v *View) selectSFTPRow(index int, ctrl, shift bool) {
	if index <= 0 || index >= len(v.sftpView) {
		v.clearSFTPSelection()
		return
	}
	switch {
	case shift && v.sftpAnchor >= 0:
		lo, hi := v.sftpAnchor, index
		if lo > hi {
			lo, hi = hi, lo
		}
		for i := lo; i <= hi; i++ {
			if i > 0 {
				v.sftpSelected[v.sftpView[i].path] = true
			}
		}
	case ctrl:
		ui := v.sftpView[index]
		if v.sftpSelected[ui.path] {
			delete(v.sftpSelected, ui.path)
		} else {
			v.sftpSelected[ui.path] = true
		}
		v.sftpAnchor = index
	default:
		ui := v.sftpView[index]
		v.sftpSelected = map[string]bool{ui.path: true}
		v.sftpAnchor = index
	}
}

func (v *View) clearSFTPSelection() {
	v.sftpSelected = make(map[string]bool)
	v.sftpAnchor = -1
}

// selectedEntries 按可见顺序返回选中行，批量操作的顺序因此与界面一致。
func (v *View) selectedEntries() []sftpEntryUI {
	if len(v.sftpSelected) == 0 {
		return nil
	}
	out := make([]sftpEntryUI, 0, len(v.sftpSelected))
	for _, ui := range v.sftpView {
		if v.sftpSelected[ui.path] {
			out = append(out, ui)
		}
	}
	return out
}

// toggleSelectAll 在「全选可见项」与「清空」之间切换。没做 Ctrl+A：焦点在终端里，
// 面板抢不到那个键，抢了就会把「往远端发 Ctrl+A（行首）」打坏。
func (v *View) toggleSelectAll() {
	if len(v.sftpSelected) > 0 {
		v.clearSFTPSelection()
		v.invalidateFrame()
		return
	}
	for i, ui := range v.sftpView {
		if i == 0 {
			continue
		}
		v.sftpSelected[ui.path] = true
	}
	v.sftpAnchor = -1
	v.invalidateFrame()
}

// sftpSelectionSummary 是底部操作栏左侧的一句话：单项时报名字，多项时给数量与合计。
func sftpSelectionSummary(sel []sftpEntryUI) string {
	switch len(sel) {
	case 0:
		return "单击选中 · Ctrl 加选 · Shift 连选"
	case 1:
		return "已选中: " + sel[0].entry.Name
	default:
		var total int64
		for _, ui := range sel {
			if !ui.entry.IsDir {
				total += ui.entry.Size
			}
		}
		return fmt.Sprintf("已选中 %d 项 · %s", len(sel), humanSize(total))
	}
}

// sftpDeleteConfirmMessage 说清这一次会删掉什么。目录连内容一起删是刻意对齐
// WinSCP / FileZilla 的（SFTP 协议没有递归删除，见 RemoveTree），所以措辞把「连同
// 内容」讲在前面，而不是像旧版那样要求「文件夹必须为空」。
func sftpDeleteConfirmMessage(targets []sftpEntryUI) string {
	if len(targets) == 0 {
		return "没有选中要删除的项目"
	}
	if len(targets) == 1 {
		if targets[0].entry.IsDir {
			return fmt.Sprintf("确定删除文件夹“%s”及其中的全部内容吗？", targets[0].entry.Name)
		}
		return fmt.Sprintf("确定删除文件“%s”吗？", targets[0].entry.Name)
	}
	dirs := 0
	for _, t := range targets {
		if t.entry.IsDir {
			dirs++
		}
	}
	msg := fmt.Sprintf("确定删除选中的 %d 个项目吗？", len(targets))
	if dirs > 0 {
		msg += fmt.Sprintf("其中 %d 个文件夹会连同内容一起删除。", dirs)
	}
	return msg
}

func (v *View) openSFTPActionDialog(kind sftpActionKind) {
	if v.sftpActionBusy {
		return
	}
	if v.sftpClient == nil {
		v.setTransient("请先连接 SSH")
		v.invalidateFrame()
		return
	}
	sel := v.selectedEntries()
	if (kind == sftpActionDelete || kind == sftpActionRename) && len(sel) == 0 {
		v.setTransient("请先单击选中一个文件或文件夹")
		v.invalidateFrame()
		return
	}
	if kind == sftpActionRename && len(sel) > 1 {
		v.setTransient("重命名一次只能选一个项目")
		v.invalidateFrame()
		return
	}

	v.sftpActionKind = kind
	v.sftpActionTargets = sel
	v.sftpActionTarget = sftpEntryUI{}
	if len(sel) > 0 {
		v.sftpActionTarget = sel[0]
	}
	v.sftpActionError = ""
	v.sftpActionName.Editor.ReadOnly = false
	v.sftpActionName.Editor.SetText("")
	if kind == sftpActionRename {
		v.sftpActionName.Editor.SetText(v.sftpActionTarget.entry.Name)
		nameLen := v.sftpActionName.Editor.Len()
		v.sftpActionName.Editor.SetCaret(nameLen, nameLen)
	}
	v.sftpActionModal.Show()
	v.sftpActionFocusWant = kind != sftpActionDelete
	v.invalidateFrame()
}

func (v *View) closeSFTPActionDialog() {
	if v.sftpActionBusy {
		return
	}
	v.sftpActionModal.Hide()
	v.sftpActionKind = sftpActionNone
	v.sftpActionTarget = sftpEntryUI{}
	v.sftpActionTargets = nil
	v.sftpActionError = ""
	v.sftpActionFocusWant = false
	v.invalidateFrame()
}

func (v *View) processSFTPActionKeys(gtx gio.Context) {
	if !v.sftpActionModal.Visible || v.sftpActionBusy {
		return
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: key.NameEnter},
			key.Filter{Name: key.NameReturn},
		)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			v.closeSFTPActionDialog()
		case key.NameEnter, key.NameReturn:
			v.confirmSFTPAction()
		}
	}
}

func (v *View) confirmSFTPAction() {
	if v.sftpActionBusy {
		return
	}
	kind := v.sftpActionKind
	if kind == sftpActionNone {
		return
	}
	if kind == sftpActionDelete {
		v.startSFTPAction(kind, sftpSelectionSummary(v.sftpActionTargets), v.sftpActionTargets)
		return
	}

	name := strings.TrimSpace(v.sftpActionName.Editor.Text())
	if name == "" {
		v.sftpActionError = "名称不能为空"
		v.invalidateFrame()
		return
	}
	if _, err := remoteChildPath(v.sftpDir, name); err != nil {
		v.sftpActionError = err.Error()
		v.invalidateFrame()
		return
	}
	if kind == sftpActionRename && name == v.sftpActionTarget.entry.Name {
		v.sftpActionError = "新名称与当前名称相同"
		v.invalidateFrame()
		return
	}
	v.startSFTPAction(kind, name, v.sftpActionTargets)
}

func (v *View) startSFTPAction(kind sftpActionKind, name string, targets []sftpEntryUI) {
	if v.sftpClient == nil || v.sftpActionBusy {
		return
	}
	se := v.sftpClient
	dir := v.sftpDir
	remote := ""
	var err error
	switch kind {
	case sftpActionCreateFile, sftpActionCreateFolder, sftpActionRename:
		if len(targets) == 0 {
			targets = []sftpEntryUI{{}}
		}
		remote, err = remoteChildPath(dir, name)
		if err != nil {
			v.sftpActionError = err.Error()
			v.invalidateFrame()
			return
		}
	case sftpActionDelete:
		for _, t := range targets {
			if t.path == "" || t.entry.Name == ".." {
				v.sftpActionError = "当前项目不可删除"
				v.invalidateFrame()
				return
			}
		}
	default:
		return
	}

	v.nextSFTPActionID++
	id := v.nextSFTPActionID
	v.activeSFTPActionID = id
	v.sftpActionBusy = true
	v.sftpActionModal.Hide()
	v.sftpActionFocusWant = false
	v.setTransient("正在" + sftpActionVerb(kind) + " " + name)
	v.invalidateFrame()

	// 删除是批量动作：目录连同内容一起删（SFTP 没有递归删除，见 RemoveTree），
	// 中途某一项失败不挡住剩下的，最后汇总成一条消息。
	go func() {
		var actionErr error
		switch kind {
		case sftpActionCreateFile:
			actionErr = se.CreateFile(remote)
		case sftpActionCreateFolder:
			actionErr = se.CreateDirectory(remote)
		case sftpActionRename:
			actionErr = se.Rename(targets[0].path, remote)
		case sftpActionDelete:
			var firstErr error
			failed := 0
			for _, t := range targets {
				if rerr := se.RemoveTree(context.Background(), t.path); rerr != nil {
					failed++
					if firstErr == nil {
						firstErr = rerr
					}
				}
			}
			if failed > 0 {
				if len(targets) > 1 {
					actionErr = fmt.Errorf("%d/%d 项失败：%w", failed, len(targets), firstErr)
				} else {
					actionErr = firstErr
				}
			}
		}
		v.enqueueSFTPActionResult(sftpActionResult{id: id, kind: kind, name: name, err: actionErr})
		v.invalidateFrame()
	}()
}

func (v *View) enqueueSFTPActionResult(res sftpActionResult) {
	v.sftpActionQueueMu.Lock()
	defer v.sftpActionQueueMu.Unlock()

	select {
	case queued := <-v.sftpActionCh:
		if queued.id > res.id {
			v.sftpActionCh <- queued
			return
		}
	default:
	}
	select {
	case v.sftpActionCh <- res:
	default:
	}
}

func (v *View) drainSFTPActionResults() {
	for {
		select {
		case res := <-v.sftpActionCh:
			if res.id != v.activeSFTPActionID {
				continue
			}
			v.sftpActionBusy = false
			v.sftpActionModal.Hide()
			v.sftpActionKind = sftpActionNone
			v.sftpActionTarget = sftpEntryUI{}
			v.sftpActionTargets = nil
			v.sftpActionError = ""
			if res.err != nil {
				v.setTransient(sftpActionVerb(res.kind) + "失败: " + res.err.Error())
				continue
			}
			v.setTransient(sftpActionVerb(res.kind) + "成功: " + res.name)
			if v.sftpClient != nil {
				v.requestList(v.sftpDir)
			}
		default:
			return
		}
	}
}

func sftpActionVerb(kind sftpActionKind) string {
	switch kind {
	case sftpActionCreateFile:
		return "新建文件"
	case sftpActionCreateFolder:
		return "新建文件夹"
	case sftpActionDelete:
		return "删除"
	case sftpActionRename:
		return "重命名"
	default:
		return "操作"
	}
}

func sftpActionTitle(kind sftpActionKind) string {
	switch kind {
	case sftpActionCreateFile:
		return "新建文件"
	case sftpActionCreateFolder:
		return "新建文件夹"
	case sftpActionDelete:
		return "确认删除"
	case sftpActionRename:
		return "重命名"
	default:
		return "SFTP 操作"
	}
}

func sftpActionConfirmLabel(kind sftpActionKind) string {
	switch kind {
	case sftpActionCreateFile, sftpActionCreateFolder:
		return "创建"
	case sftpActionDelete:
		return "删除"
	case sftpActionRename:
		return "重命名"
	default:
		return "确认"
	}
}

// navigate 打开远端目录。
func (v *View) navigate(path string) {
	if v.sftpClient == nil {
		return
	}
	v.requestList(path)
}

func (v *View) startSelectedDownload() {
	sel := v.selectedEntries()
	if len(sel) == 0 {
		v.setTransient("请先选中要下载的文件或目录")
		v.invalidateFrame()
		return
	}
	v.startDownloads(sel)
}

// startDownloads 顺序下载一批条目：一次只开一条 SFTP 流（远端 sshd 的会话数与
// 带宽都是共享的），进度按「第 i/N 项 + 本项字节」走。任一项失败即停 —— 继续往下
// 传只会把同一个权限问题重复 N 遍，而已经落盘的部分留在下载目录里。
func (v *View) startDownloads(items []sftpEntryUI) {
	if v.transfer.active {
		v.setTransient("已有传输进行中，请先等待或取消")
		v.invalidateFrame()
		return
	}
	se := v.sftpClient
	if se == nil {
		return
	}
	localRoot := v.configuredDownloadRoot()
	if strings.TrimSpace(v.localPath.Editor.Text()) == "" {
		v.localPath.Editor.SetText(localRoot)
	}
	if err := os.MkdirAll(localRoot, 0o700); err != nil {
		v.setTransient("无法创建下载目录: " + err.Error())
		v.invalidateFrame()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.nextTransferID++
	transferID := v.nextTransferID
	v.transfer = sftpTransfer{
		id: transferID, kind: xferDownload, name: items[0].entry.Name,
		total: items[0].entry.Size, active: true, cancel: cancel,
		startedAt: v.nowFn(), index: 1, count: len(items),
	}
	progress := func(done, total int64) {
		v.xferProgress(transferID, done, total)
	}
	go func() {
		for i, ui := range items {
			local, err := localEntryName(ui.entry.Name)
			var renamed bool
			if err == nil {
				var dst string
				dst, renamed, err = resolveDownloadDestination(localRoot, local)
				local = dst
			}
			display := ui.entry.Name
			if local != "" {
				display = filepath.Base(local)
			}
			v.setTransferItem(transferID, display, ui.entry.Size, i+1, len(items), renamedNote(renamed))
			if err == nil {
				if ui.entry.IsDir {
					err = se.DownloadTreeWithProgress(ctx, ui.path, local, progress)
				} else {
					err = se.DownloadWithProgress(ctx, ui.path, local, progress)
				}
			}
			final := xferTickMsg{id: transferID, final: true}
			if err != nil {
				final.err = err.Error()
				final.cancelled = errors.Is(err, context.Canceled)
			}
			if err != nil || i == len(items)-1 {
				v.enqueueXferTick(final)
				v.invalidateFrame()
				if err != nil {
					return
				}
			}
		}
	}()
	kind := "文件"
	if items[0].entry.IsDir {
		kind = "目录"
	}
	if len(items) == 1 {
		v.setTransient("开始下载" + kind + " " + items[0].entry.Name)
	} else {
		v.setTransient(fmt.Sprintf("开始下载 %d 项", len(items)))
	}
	v.invalidateFrame()
}

// setTransferItem 把「换到队列里的第几项」送回帧循环。后台 goroutine 不碰
// v.transfer 本体，只发这条消息，避免与帧内的读取竞争。
func (v *View) setTransferItem(id int, name string, total int64, index, count int, note string) {
	v.enqueueXferTick(xferTickMsg{id: id, name: name, total: total, index: index, count: count, note: note})
	v.invalidateFrame()
}

func renamedNote(renamed bool) string {
	if renamed {
		return "目标已存在，已改名保存"
	}
	return ""
}

// startUpload 上传本地文件或目录到当前远端目录。目录走递归上传：
// 「选择本地目录」这颗按钮本来就存在，此前却只会挡在上传门口（提示只能选文件），
// 主流客户端都是把整个目录传上去。
func (v *View) startUpload() {
	if v.transfer.active {
		v.setTransient("已有传输进行中，请先等待或取消")
		v.invalidateFrame()
		return
	}
	local := strings.TrimSpace(v.localPath.Editor.Text())
	if local == "" {
		v.setTransient("请先填写本地文件路径")
		v.invalidateFrame()
		return
	}
	info, err := os.Stat(local)
	if err != nil {
		v.setTransient("本地文件不存在: " + err.Error())
		v.invalidateFrame()
		return
	}
	se := v.sftpClient
	if se == nil {
		v.setTransient("SFTP 未就绪")
		v.invalidateFrame()
		return
	}
	name := filepath.Base(local)
	total := info.Size()
	isDir := info.IsDir()
	kind := "文件"
	if isDir {
		kind = "目录"
		if total, err = localTreeSize(local); err != nil {
			v.setTransient("无法统计目录大小: " + err.Error())
			v.invalidateFrame()
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.nextTransferID++
	transferID := v.nextTransferID
	v.transfer = sftpTransfer{
		id: transferID, kind: xferUpload, name: name, total: total,
		active: true, cancel: cancel, startedAt: v.nowFn(), index: 1, count: 1,
	}
	source := local
	// dir 与 se 在帧内取好再交给后台：goroutine 里读 v.sftpDir / v.sftpClient
	// 会和帧循环抢同一个字段。
	dir := v.sftpDir
	go func() {
		remote := joinRemote(dir, name)
		if !isDir {
			// 同名避让要留在后台做：Stat 是一次网络往返，放在点击回调里会把整扇
			// 窗口冻在帧上，慢链路下看起来就是「点了上传程序卡死」。
			target, renamed := remoteUploadTarget(dir, name, func(p string) bool {
				_, err := se.Stat(p)
				return err == nil
			})
			remote = target
			if renamed {
				v.setTransferItem(transferID, filepath.Base(target), total, 1, 1, renamedNote(true))
			}
		}
		progress := func(done, total int64) { v.xferProgress(transferID, done, total) }
		var err error
		if isDir {
			err = se.UploadTreeWithProgress(ctx, source, remote, progress)
		} else {
			err = se.UploadWithProgress(ctx, source, remote, progress)
		}
		final := xferTickMsg{id: transferID, final: true}
		if err != nil {
			final.err = err.Error()
			final.cancelled = errors.Is(err, context.Canceled)
		}
		v.enqueueXferTick(final)
		v.invalidateFrame()
	}()
	v.setTransient("开始上传" + kind + " " + name)
	v.invalidateFrame()
}

// remoteUploadTarget 给上传挑一个不会覆盖远端已有内容的名字。下载侧早就这么
// 避让了，上传侧此前是静默截断覆盖；覆盖远端文件比覆盖本地更危险，所以沿用同
// 一条规则。目录不避让——目录是「合并进去」，与 WinSCP/FileZilla 一致。
func remoteUploadTarget(dir, name string, exists func(string) bool) (string, bool) {
	target := joinRemote(dir, name)
	if !exists(target) {
		return target, false
	}
	for i := 1; i <= 10000; i++ {
		candidate := joinRemote(dir, downloadNameWithSuffix(name, i))
		if !exists(candidate) {
			return candidate, true
		}
	}
	return target, true
}

func (v *View) cancelTransfer() {
	if v.transfer.active && v.transfer.cancel != nil {
		v.transfer.cancel()
		v.setTransient("已取消传输")
	}
	v.invalidateFrame()
}

// xferProgress 是传输进度回调（后台 goroutine）。
func (v *View) xferProgress(id int, done, total int64) {
	v.enqueueXferTick(xferTickMsg{id: id, done: done, total: total})
	v.invalidateFrame()
}

// enqueueXferTick 用单槽位通道合并高频进度更新。
// 最终消息会先淘汰尚未消费的进度，避免高速传输结束后界面永久停留在“传输中”。
func (v *View) enqueueXferTick(tick xferTickMsg) {
	v.xferQueueMu.Lock()
	defer v.xferQueueMu.Unlock()

	// A cancelled transfer may finish after a new transfer has started. Keep
	// the newer transfer's state, and never replace its completion with an old
	// progress tick.
	select {
	case queued := <-v.xferCh:
		if !preferXferTick(tick, queued) {
			v.xferCh <- queued
			return
		}
	default:
	}
	select {
	case v.xferCh <- tick:
		return
	default:
	}
}

func preferXferTick(incoming, queued xferTickMsg) bool {
	if incoming.id != queued.id {
		return incoming.id > queued.id
	}
	if queued.final {
		return incoming.final
	}
	return true
}

func (v *View) drainXferTicks() {
	for {
		select {
		case tick := <-v.xferCh:
			if tick.id != v.transfer.id {
				continue
			}
			if tick.note != "" {
				v.setTransient(tick.note + "：" + tick.name)
			}
			if tick.count > 0 {
				v.transfer.count = tick.count
			}
			if tick.index > 0 && tick.index != v.transfer.index {
				// 换项：进度、名字和「从这一项起算的时间」一起归零，
				// 否则速度会把上一项的用时算进来，越到后面越慢。
				v.transfer.index = tick.index
				v.transfer.name = tick.name
				v.transfer.done = 0
				v.transfer.total = tick.total
				v.transfer.startedAt = v.nowFn()
			} else if tick.name != "" {
				v.transfer.name = tick.name
			}
			if tick.final {
				v.transfer.active = false
				v.transfer.cancel = nil
				switch {
				case tick.cancelled:
					v.transfer.err = ""
					v.setTransient("已取消传输")
				case tick.err != "":
					v.transfer.err = tick.err
					if v.transfer.count > 1 {
						v.setTransient(fmt.Sprintf("第 %d/%d 项失败: %s", v.transfer.index, v.transfer.count, tick.err))
					} else {
						v.setTransient("传输失败: " + tick.err)
					}
				default:
					v.transfer.err = ""
					if v.transfer.count > 1 {
						v.setTransient(fmt.Sprintf("传输完成: %d 项", v.transfer.count))
					} else {
						v.setTransient("传输完成: " + v.transfer.name)
					}
				}
			} else {
				v.transfer.done = tick.done
				v.transfer.total = tick.total
			}
		default:
			return
		}
	}
}

// ---------- SFTP 绘制 ----------

// layoutSFTPDrawer 把面板分成三层：顶部是导航与上传（远端路径、本地路径 + 上传），
// 中间是浏览区（过滤、表头、列表），底部是传输进度与选中项的动作栏。
// 只有「作用于选中行」的动作栏挪到底部（用户明确要求）；上传那一行留在顶上，
// 它和远端路径同为「这一趟传输的来处」，跟下面的列表配对反而读不顺。
func (v *View) layoutSFTPDrawer(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	width := gtx.Dp(sftpDrawerW)
	if v.sftpOpen && v.sftpMax {
		width = gtx.Constraints.Max.X
	}
	if width > gtx.Constraints.Max.X {
		width = gtx.Constraints.Max.X
	}
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width

	return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpHeader(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpLocalPathRow(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpFilterRow(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpInfoStrip(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpListHeader(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.sftpFileList(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpTransferStrip(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpActionBar(gtx, th) }),
		)
	})
}

// sftpHeader 是顶部导航行：上级 / 主目录 / 面包屑 / 刷新 / 展开。
func (v *View) sftpHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.sftpExpandBtn.Icon = icons.IconExpand
	v.sftpExpandBtn.Hint = "展开大视图"
	if v.sftpMax {
		v.sftpExpandBtn.Icon = icons.IconCollapse
		v.sftpExpandBtn.Hint = "收起大视图"
	}
	canBrowse := v.sftpClient != nil
	v.sftpUpBtn.Disabled = !canBrowse
	v.sftpHomeBtn.Disabled = !canBrowse
	v.sftpRefreshBtn.Disabled = !canBrowse

	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpUpBtn.Layout(gtx, th) }),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpHomeBtn.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.sftpBreadcrumb(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpRefreshBtn.Layout(gtx, th) }),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpExpandBtn.Layout(gtx, th) }),
			)
		})
	})
}

// sftpBreadcrumb 是分段落可点的路径条。放不下的前缀段整段丢掉、换成一个 "…"，
// 与资源管理器/VS Code 的做法一致——先保末端（当前目录）永远看得见。
// 测量走 components.NaturalWidths（gtx.Disabled()），所以这一遍不会把点击消费掉。
func (v *View) sftpBreadcrumb(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.sftpClient == nil {
		lbl := material.Body1(th.Theme, "远端路径")
		lbl.Color = theme.ColorOutline
		lbl.TextSize = unit.Sp(11.5)
		lbl.MaxLines = 1
		return lbl.Layout(gtx)
	}
	crumbs := remotePathSegments(v.sftpDir)
	widgets := make([]gio.Widget, 0, len(crumbs))
	for i, c := range crumbs {
		index := i
		crum := c
		widgets = append(widgets, func(gtx gio.Context) gio.Dimensions {
			return v.layoutCrumb(gtx, th, crum, index == len(crumbs)-1)
		})
	}
	widths := components.NaturalWidths(gtx, widgets)
	// 分隔符与省略号各按一个字符宽估算；量不准只会多藏一段，不会画到框外。
	sepPx := gtx.Dp(unit.Dp(6))
	start := fitTrailingCrumbs(widths, gtx.Constraints.Max.X, sepPx, gtx.Dp(unit.Dp(16)))

	chain := make([]gio.FlexChild, 0, (len(crumbs)-start)*2+1)
	// needSep 记「上一次画出去的东西是否已经以 / 结尾」：根段 "/" 与省略号 "…/"
	// 自带分隔符，再补一个就成 "//home" 了。
	needSep := false
	addText := func(text string, col color.NRGBA) {
		txt := text
		chain = append(chain, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, txt)
			lbl.Color = col
			lbl.TextSize = unit.Sp(11.5)
			return lbl.Layout(gtx)
		}))
	}
	if start > 0 {
		addText("…/", theme.ColorOutline)
		needSep = false
	}
	for i := start; i < len(crumbs); i++ {
		if needSep {
			addText("/", theme.ColorOutline)
		}
		chain = append(chain, gio.Rigid(widgets[i]))
		needSep = !strings.HasSuffix(crumbs[i].label, "/")
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, chain...)
}

// sftpCrumb 是面包屑上的一段：label 用于显示，path 是点击后跳转的目标。
type sftpCrumb struct {
	label string
	path  string
}

// remotePathSegments 把远端目录拆成自带完整前缀路径的分段。绝对路径的首段是根
// "/"，因此第二段前不必再补分隔符。
func remotePathSegments(dir string) []sftpCrumb {
	abs := strings.HasPrefix(dir, "/")
	trimmed := strings.Trim(dir, "/")
	if trimmed == "" {
		return []sftpCrumb{{label: "/", path: "/"}}
	}
	parts := strings.Split(trimmed, "/")
	out := make([]sftpCrumb, 0, len(parts)+1)
	if abs {
		out = append(out, sftpCrumb{label: "/", path: "/"})
	}
	prefix := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		switch {
		case abs:
			prefix += "/" + p
		case prefix == "":
			prefix = p
		default:
			prefix += "/" + p
		}
		out = append(out, sftpCrumb{label: p, path: prefix})
	}
	return out
}

// layoutCrumb 画一段路径；最后一段是当前目录，不给命中区。
func (v *View) layoutCrumb(gtx gio.Context, th *theme.Theme, c sftpCrumb, isCurrent bool) gio.Dimensions {
	text := func(gtx gio.Context) gio.Dimensions {
		lbl := material.Body1(th.Theme, c.label)
		lbl.TextSize = unit.Sp(11.5)
		lbl.MaxLines = 1
		if isCurrent {
			lbl.Color = theme.ColorOnSurface
			lbl.Font.Weight = fontpkg.SemiBold
		} else {
			// 非当前段走主色墨档：它与 isCurrent 的 OnSurface（16.8/16.3）并排，
			// Primary 当文字只有 5.0/4.72，两档的轻重关系会读反。
			lbl.Color = theme.ColorOnPrimaryContainer
		}
		return lbl.Layout(gtx)
	}
	if isCurrent {
		return text(gtx)
	}
	click := v.crumbClickable(c.path)
	// Clicked 先取走一次点击，随后的 Layout 会排空剩余事件并登记命中区。
	// 反过来（只调 Update）永远收不到事件：命中区是在 Layout 里 add 的。
	if click.Clicked(gtx) {
		v.navigate(c.path)
		v.focusWant = true
		v.invalidateFrame()
	}
	bg := color.NRGBA{}
	if click.Hovered() {
		bg = theme.ColorHoverControl
	}
	return components.RoundedBackground(gtx, bg, gtx.Dp(unit.Dp(3)), func(gtx gio.Context) gio.Dimensions {
		return gio.UniformInset(unit.Dp(2)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return click.Layout(gtx, text)
		})
	})
}

func (v *View) crumbClickable(path string) *widget.Clickable {
	if v.crumbClicks == nil {
		v.crumbClicks = make(map[string]*widget.Clickable)
	}
	if click := v.crumbClicks[path]; click != nil {
		return click
	}
	click := &widget.Clickable{}
	v.crumbClicks[path] = click
	return click
}

// fitTrailingCrumbs 从最后一段往前累加宽度，返回还能整段放下的起始下标。
// 省略号只在真的藏了前缀时才占额度，所以先按「带省略号」试一次，
// 若能从第一段完整放下就把省略号的额度退回去。
func fitTrailingCrumbs(widths []int, avail, sepPx, ellipsisPx int) int {
	if len(widths) == 0 {
		return 0
	}
	withEllipsis := func() int {
		start := len(widths) - 1
		used := ellipsisPx + widths[start]
		for i := len(widths) - 2; i >= 0; i-- {
			if used+sepPx+widths[i] > avail {
				break
			}
			used += sepPx + widths[i]
			start = i
		}
		return start
	}
	if ellipsisPx == 0 {
		return withEllipsis()
	}
	// 不需要省略号的场合：全部段都放得下。
	used := widths[0]
	for i := 1; i < len(widths); i++ {
		if used+sepPx+widths[i] > avail {
			return withEllipsis()
		}
		used += sepPx + widths[i]
	}
	return 0
}

// sftpFilterRow 是名称过滤 + 全选 + 计数。过滤只在已经列出来的行里筛，
// 不发网络请求，所以打字时不会把终端卡住。
func (v *View) sftpFilterRow(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.sftpClient == nil {
		return gio.Dimensions{}
	}
	if txt := strings.TrimSpace(v.sftpFilterEd.Editor.Text()); txt != v.sftpFilter {
		v.applySFTPFilter(txt)
	}
	filtering := v.sftpFilter != ""
	shown := len(v.sftpView) - 1 // 首行 ".." 不计入
	count := fmt.Sprintf("%d 项", len(v.sftpEntries))
	if filtering {
		count = fmt.Sprintf("%d/%d 项", shown, len(v.sftpEntries))
	}
	v.sftpSelectAll.Disabled = shown == 0
	v.sftpFilterClr.Disabled = !filtering

	children := make([]gio.FlexChild, 0, 7)
	children = append(children,
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return v.sftpFilterEd.Layout(gtx, th)
		}),
	)
	if filtering {
		// 清空按钮只在真有过滤串时占位，否则这一排会挂着一颗点了没反应的 ×。
		children = append(children,
			gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpFilterClr.Layout(gtx, th) }),
		)
	}
	children = append(children,
		gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpSelectAll.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, count)
			lbl.Color = theme.ColorOutline
			lbl.TextSize = unit.Sp(10)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
	)
	return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
	})
}

// 列表三列的宽度。表头与每一行共用，各写一套迟早会在点排序时错位。
const (
	sftpColSizeW = unit.Dp(56)
	sftpColDateW = unit.Dp(86)
	sftpColGap   = unit.Dp(8)
	// sftpIconGutter 是行首「14dp 图标 + 8dp 间隙」占掉的宽度。表头没有图标，
	// 要留同样的量，列边界才对得上下面的文件名。
	sftpIconGutter = unit.Dp(22)
)

// sftpSortArrowAsc/Desc 与 DataGrid 用的是同一对箭头串：一处改成三角就得两处一起改，
// 否则用户看到的排序指示符在两个界面里长得不一样。
const (
	sftpSortArrowAsc  = " ↑"
	sftpSortArrowDesc = " ↓"
)

// sftpFixedCol 把一列钉成定宽。不钉 Min.X 的话 widget.Label 只回报文字的自然宽度，
// 每行「大小」列的宽度都不一样，右对齐就退化成了各就各位。
func sftpFixedCol(w unit.Dp, inner gio.Widget) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		px := gtx.Dp(w)
		gtx.Constraints.Min.X = px
		gtx.Constraints.Max.X = px
		return inner(gtx)
	}
}

// layoutSFTPColumns 排出「名称 / 大小 / 日期」三列。lead 为 nil 时（表头）补一段
// 与行首图标等宽的空白。
func layoutSFTPColumns(gtx gio.Context, lead gio.Widget, name, size, date gio.Widget) gio.Dimensions {
	children := make([]gio.FlexChild, 0, 6)
	if lead != nil {
		children = append(children, gio.Rigid(lead), gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout))
	} else {
		children = append(children, gio.Rigid(gio.Spacer{Width: sftpIconGutter}.Layout))
	}
	children = append(children,
		// 名字这一格要回报整宽：Label 只报自然宽度的话，右边两列会退回贴在名字后面。
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return name(gtx)
		}),
		gio.Rigid(gio.Spacer{Width: sftpColGap}.Layout),
		gio.Rigid(sftpFixedCol(sftpColSizeW, size)),
		gio.Rigid(gio.Spacer{Width: sftpColGap}.Layout),
		gio.Rigid(sftpFixedCol(sftpColDateW, date)),
	)
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
}

func (v *View) sftpListHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.sftpClient == nil {
		return gio.Dimensions{}
	}
	return gio.Inset{Left: unit.Dp(2), Right: unit.Dp(8), Top: unit.Dp(6), Bottom: unit.Dp(2)}.Layout(gtx,
		func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return layoutSFTPColumns(gtx, nil,
					func(gtx gio.Context) gio.Dimensions {
						return v.sftpHeaderCell(gtx, th, sftpSortName, "名称", text.Start)
					},
					func(gtx gio.Context) gio.Dimensions {
						return v.sftpHeaderCell(gtx, th, sftpSortSize, "大小", text.End)
					},
					func(gtx gio.Context) gio.Dimensions {
						return v.sftpHeaderCell(gtx, th, sftpSortDate, "日期", text.End)
					},
				)
			})
		})
}

// sftpHeaderCell 是一列表头：点一下按这列排序，再点翻转方向。
func (v *View) sftpHeaderCell(gtx gio.Context, th *theme.Theme, key sftpSortKey, title string, align text.Alignment) gio.Dimensions {
	click := v.sftpHeaderClickable(key)
	if click.Clicked(gtx) {
		v.applySFTPSort(key)
		v.focusWant = true
		v.invalidateFrame()
	}
	active := v.sftpSort == key
	label := func(gtx gio.Context) gio.Dimensions {
		txt := title
		if active {
			if v.sftpSortAsc {
				txt += sftpSortArrowAsc
			} else {
				txt += sftpSortArrowDesc
			}
		}
		lbl := material.Body1(th.Theme, txt)
		lbl.TextSize = unit.Sp(10)
		lbl.MaxLines = 1
		lbl.Alignment = align
		lbl.Color = theme.ColorOnSurfaceVariant
		if active {
			lbl.Color = theme.ColorOnPrimaryContainer
			lbl.Font.Weight = fontpkg.SemiBold
		}
		return lbl.Layout(gtx)
	}
	// 悬停色在 click.Layout 的绘制闭包里读 Hovered()：Clickable.layout 先排空本帧
	// 事件再画，这里读到的是本帧真值。
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		bg := color.NRGBA{}
		if click.Hovered() {
			bg = theme.ColorHoverControl
		}
		return components.RoundedBackground(gtx, bg, gtx.Dp(unit.Dp(3)), func(gtx gio.Context) gio.Dimensions {
			return gio.UniformInset(unit.Dp(3)).Layout(gtx, label)
		})
	})
}

// sftpHeaderClickable 按列缓存表头命中区。列只有三根，用数组而不是 map，
// 免得每帧为命中区分配。
func (v *View) sftpHeaderClickable(key sftpSortKey) *widget.Clickable {
	i := int(key)
	if v.sftpHeadClicks == nil {
		v.sftpHeadClicks = make([]*widget.Clickable, 3)
	}
	if click := v.sftpHeadClicks[i]; click != nil {
		return click
	}
	click := &widget.Clickable{}
	v.sftpHeadClicks[i] = click
	return click
}

func (v *View) sftpLocalPathRow(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.sftpBrowseFileBtn.Disabled = v.localPickerOpen
	v.sftpBrowseFolderBtn.Disabled = v.localPickerOpen
	v.sftpUploadBtn.Disabled = v.localPickerOpen || v.sftpClient == nil
	return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return v.localPath.Layout(gtx, th)
			}),
			gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpBrowseFileBtn.Layout(gtx, th) }),
			gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpBrowseFolderBtn.Layout(gtx, th) }),
			gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpUploadBtn.Layout(gtx, th) }),
		)
	})
}

// sftpActionBar 是面板底部的动作栏：左侧一句「选了什么」，右侧一排动作。
// 用户要求的是这一行挪到最下面（紧挨着它作用的列表）。上传那一行不跟着挪：
// 它和远端路径同属「这一趟的来处」，留在面板顶部。
func (v *View) sftpActionBar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.sftpClient == nil {
		return gio.Dimensions{}
	}
	sel := v.selectedEntries()
	canCreate := !v.sftpActionBusy
	canAct := canCreate && len(sel) > 0
	v.sftpNewFileBtn.Disabled = !canCreate
	v.sftpNewFolderBtn.Disabled = !canCreate
	v.sftpDeleteBtn.Disabled = !canAct
	v.sftpRenameBtn.Disabled = !canAct
	v.sftpDownloadBtn.Disabled = !canAct

	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx,
			func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						// 名字这一格要回报整宽，否则右边那一排按钮会退回贴在文字后面。
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						lbl := material.Body1(th.Theme, truncateMiddle(sftpSelectionSummary(sel), 30))
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(10.5)
						lbl.MaxLines = 1
						return lbl.Layout(gtx)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpNewFileBtn.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(2)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpNewFolderBtn.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(2)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpDeleteBtn.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(2)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpRenameBtn.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(2)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpDownloadBtn.Layout(gtx, th) }),
						)
					}),
				)
			})
	})
}

func (v *View) layoutSFTPActionDialog(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	maxWidth := gtx.Dp(420)
	if gtx.Constraints.Max.X > 0 && maxWidth > gtx.Constraints.Max.X {
		maxWidth = gtx.Constraints.Max.X
	}
	minWidth := gtx.Dp(280)
	if minWidth > maxWidth {
		minWidth = maxWidth
	}
	gtx.Constraints.Min.X = minWidth
	gtx.Constraints.Max.X = maxWidth

	kind := v.sftpActionKind
	v.sftpActionName.Editor.ReadOnly = v.sftpActionBusy
	if v.sftpActionBusy {
		v.sftpActionConfirm.Label = "处理中..."
	} else {
		v.sftpActionConfirm.Label = sftpActionConfirmLabel(kind)
	}

	return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
			return gio.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, sftpActionTitle(kind))
						lbl.Color = theme.ColorOnSurface
						lbl.TextSize = unit.Sp(14)
						lbl.Font.Weight = fontpkg.SemiBold
						return lbl.Layout(gtx)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						message := ""
						switch kind {
						case sftpActionCreateFile:
							message = "将在当前远端目录创建一个空文件"
						case sftpActionCreateFolder:
							message = "将在当前远端目录创建一个文件夹"
						case sftpActionDelete:
							message = sftpDeleteConfirmMessage(v.sftpActionTargets)
						case sftpActionRename:
							message = "请输入新的文件或文件夹名称"
						}
						lbl := material.Body1(th.Theme, message)
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(12)
						return lbl.Layout(gtx)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if kind == sftpActionDelete {
							return gio.Dimensions{}
						}
						return gio.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return v.sftpActionName.Layout(gtx, th)
						})
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if v.sftpActionError == "" {
							return gio.Dimensions{Size: image.Pt(0, gtx.Dp(18))}
						}
						lbl := material.Body1(th.Theme, v.sftpActionError)
						lbl.Color = theme.ColorError
						lbl.TextSize = unit.Sp(11)
						return gio.Inset{Top: unit.Dp(6)}.Layout(gtx, lbl.Layout)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpActionCancel.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpActionConfirm.Layout(gtx, th) }),
						)
					}),
				)
			})
		})
	})
}

func (v *View) sftpInfoStrip(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	msg := ""
	col := theme.ColorError
	switch {
	case v.sftpLoading:
		msg = "加载中…"
		col = theme.ColorOnSurfaceVariant
	case v.sftpErr != "":
		msg = v.sftpErr
	case v.sftpClient == nil && v.phase == phaseConnected:
		msg = "SFTP 未就绪"
		col = theme.ColorWarning
	default:
		return gio.Dimensions{}
	}
	return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		lbl := material.Body1(th.Theme, msg)
		lbl.Color = col
		lbl.TextSize = unit.Sp(11)
		return lbl.Layout(gtx)
	})
}

func (v *View) sftpFileList(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.sftpClient == nil {
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "连接 SSH 后浏览远端文件")
			lbl.Color = theme.ColorOutline
			lbl.TextSize = unit.Sp(11)
			return lbl.Layout(gtx)
		})
	}
	if len(v.sftpView) <= 1 && len(v.sftpEntries) > 0 {
		// 只剩 ".." 一行却有内容，说明过滤串把这一页全筛掉了。
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "没有匹配「"+v.sftpFilter+"」的条目")
			lbl.Color = theme.ColorOutline
			lbl.TextSize = unit.Sp(11)
			return lbl.Layout(gtx)
		})
	}
	n := len(v.sftpView)
	listStyle := material.List(th.Theme, &v.sftpList)
	listStyle.AnchorStrategy = material.Overlay
	listStyle.Track.Color = theme.ColorSurfaceContainerHigh
	listStyle.Indicator.Color = theme.ColorPrimary
	listStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer
	now := v.nowFn()
	return listStyle.Layout(gtx, n, func(gtx gio.Context, i int) gio.Dimensions {
		ui := v.sftpView[i]
		isParent := i == 0
		selected := !isParent && v.sftpSelected[ui.path]

		click := v.sftpRowClickable(ui.path)
		for {
			ev, ok := click.Update(gtx)
			if !ok {
				break
			}
			ctrl := ev.Modifiers.Contain(key.ModCtrl)
			shift := ev.Modifiers.Contain(key.ModShift)
			switch {
			case ev.NumClicks >= 2 && ui.entry.IsDir:
				// 第一击已经把这一行选中了，第二击才进目录。
				v.navigate(ui.path)
				v.focusWant = true
				v.invalidateFrame()
			case ev.NumClicks >= 1:
				v.selectSFTPRow(i, ctrl, shift)
				// widget.Clickable 在按下时会把键盘焦点抢到自己身上（vendored
				// button.go），不还得来的话点一下文件行就没法往终端打字了。
				v.focusWant = true
				v.invalidateFrame()
			}
		}

		rowGtx := gtx
		rowGtx.Constraints.Min.Y = rowGtx.Dp(sftpRowHeight)
		rowGtx.Constraints.Max.Y = rowGtx.Constraints.Min.Y
		if width := rowGtx.Constraints.Max.X; width > 0 {
			rowGtx.Constraints.Min.X = width
		}
		return gio.Inset{Left: unit.Dp(2), Right: unit.Dp(8)}.Layout(rowGtx, func(gtx gio.Context) gio.Dimensions {
			return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				content := func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(4), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return layoutSFTPColumns(gtx,
							func(gtx gio.Context) gio.Dimensions {
								icon := icons.IconFile
								col := theme.ColorOnSurfaceVariant
								if ui.entry.IsDir {
									icon = icons.IconFolder
									col = theme.ColorPrimary
								}
								return icons.Draw(gtx, icon, col, unit.Dp(14))
							},
							func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, ui.entry.Name)
								lbl.Color = theme.ColorOnSurface
								lbl.TextSize = unit.Sp(11.5)
								lbl.MaxLines = 1
								if ui.entry.IsDir && !isParent {
									// 目录名走主色墨档：它与普通文件名的 OnSurface 并排，
									// Primary 当文字只有 5.0/4.72，比正文淡一截。
									lbl.Color = theme.ColorOnPrimaryContainer
								}
								return lbl.Layout(gtx)
							},
							func(gtx gio.Context) gio.Dimensions {
								if isParent || ui.entry.IsDir {
									// 目录的 size 是目录项表块的字节数（常见 4096），
									// 画出来只会让人以为里面真有 4KB 数据。
									return gio.Dimensions{}
								}
								lbl := material.Body1(th.Theme, humanSize(ui.entry.Size))
								lbl.Color = theme.ColorOnSurfaceVariant
								lbl.TextSize = unit.Sp(10.5)
								lbl.Alignment = text.End
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							},
							func(gtx gio.Context) gio.Dimensions {
								if isParent {
									return gio.Dimensions{}
								}
								lbl := material.Body1(th.Theme, formatEntryTime(ui.entry.ModTime, now))
								// 修改时间与同行的 size 列同为「元数据」一档，走次要墨色。
								// 原先它是弱化档 ColorOutline，而本行被选中时底是
								// PrimaryHighlight（主色 16% 蒙色）——弱化档在 6 个强调色
								// 里有 4 个掉到 4.5 以下（orange 4.37 最差），见 3.21。
								lbl.Color = theme.ColorOnSurfaceVariant
								lbl.TextSize = unit.Sp(10)
								lbl.Alignment = text.End
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							},
						)
					})
				}
				bg, _ := components.OptionVisual(false, false)
				if selected {
					bg = theme.ColorPrimaryHighlight
				} else if click.Hovered() {
					// SurfaceContainerHighest 是「嵌套浮层」的容器色，不是行的悬停档；
					// 和标题栏按钮、下拉候选统一走 HoverControl。
					bg = theme.ColorHoverControl
				}
				return components.RoundedBackground(gtx, bg, gtx.Dp(unit.Dp(4)), content)
			})
		})
	})
}

// formatEntryTime 与 ls 一样分档：当年的日期省掉年份，跨年才补。
// 「01-02 15:04」这种无年份串一旦遇到去年的文件就会把它排进今年轻松的日期里。
func formatEntryTime(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	if t.Year() == now.Year() {
		return t.Format("01-02 15:04")
	}
	return t.Format("2006-01-02")
}

// sftpRowClickable lazily allocates interaction state for rows that have
// actually entered the viewport. A directory with thousands of entries now
// creates only the visible row states instead of one Clickable per entry.
func (v *View) sftpRowClickable(path string) *widget.Clickable {
	if v.rowClicks == nil {
		v.rowClicks = make(map[string]*widget.Clickable)
	}
	if click := v.rowClicks[path]; click != nil {
		return click
	}
	click := &widget.Clickable{}
	v.rowClicks[path] = click
	return click
}

func (v *View) sftpTransferStrip(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if !v.transfer.active && v.transfer.err == "" {
		return gio.Dimensions{}
	}
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							lbl := material.Body1(th.Theme, truncateMiddle(sftpTransferText(v.transfer, v.nowFn()), 40))
							lbl.Color = theme.ColorOnSurface
							lbl.TextSize = unit.Sp(10.5)
							lbl.MaxLines = 1
							return lbl.Layout(gtx)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if !v.transfer.active {
								return gio.Dimensions{}
							}
							return v.sftpCancelBtn.Layout(gtx, th)
						}),
					)
				}),
				gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if v.transfer.err != "" {
						lbl := material.Body1(th.Theme, v.transfer.err)
						lbl.Color = theme.ColorError
						lbl.TextSize = unit.Sp(10)
						lbl.MaxLines = 1
						return lbl.Layout(gtx)
					}
					bar := material.ProgressBar(th.Theme, sftpTransferRatio(v.transfer))
					return bar.Layout(gtx)
				}),
			)
		})
	})
}

// sftpTransferText 组装传输条上的一句话：动作、第几项、名字、字节、速度、剩余时间。
// 单独做成纯函数是为了能直接断言「刚起步时不要写出 0 B/s」。
func sftpTransferText(tr sftpTransfer, now time.Time) string {
	action := "下载中 "
	switch {
	case tr.kind == xferUpload && tr.active:
		action = "上传中 "
	case tr.kind == xferUpload:
		action = "上传失败 "
	case !tr.active:
		action = "下载失败 "
	}
	name := tr.name
	if tr.count > 1 {
		name = fmt.Sprintf("%d/%d %s", tr.index, tr.count, name)
	}
	tail := fmt.Sprintf("%s / %s", humanSize(tr.done), humanSize(tr.total))
	if rate := sftpTransferRate(tr.done, tr.total, tr.startedAt, now); rate != "" {
		tail += " · " + rate
	}
	return action + name + "（" + tail + "）"
}

// sftpTransferRatio 是本项进度的比例，夹在 0~1：断点续传式的回调偶尔会在换项的
// 那一帧报出比 total 大的 done，进度条这时会画到框外。
func sftpTransferRatio(tr sftpTransfer) float32 {
	if tr.total <= 0 {
		return 0
	}
	r := float64(tr.done) / float64(tr.total)
	if r < 0 {
		return 0
	}
	if r > 1 {
		return 1
	}
	return float32(r)
}

// sftpTransferRate 给出「4.2 MB/s · 剩 8s」。起步一秒以内不算：采样太短，
// 算出来的数会离谱到让人以为链路断了。
func sftpTransferRate(done, total int64, started, now time.Time) string {
	if done <= 0 || total <= 0 {
		return ""
	}
	elapsed := now.Sub(started)
	if elapsed < time.Second {
		return ""
	}
	speed := float64(done) / elapsed.Seconds()
	if speed <= 0 {
		return ""
	}
	out := humanSize(int64(speed)) + "/s"
	if remaining := total - done; remaining > 0 {
		out += " · 剩 " + formatETA(time.Duration(float64(remaining)/speed*float64(time.Second)))
	}
	return out
}

// formatETA 把剩余时长压成一眼能读的形态。
func formatETA(d time.Duration) string {
	switch {
	case d < 0:
		return "—"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d分%02d秒", int(d.Minutes()), int(d.Seconds())%60)
	default:
		return fmt.Sprintf("%d小时%02d分", int(d.Hours()), int(d.Minutes())%60)
	}
}

// ---------- 状态栏 ----------

func (v *View) layoutStatus(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	var left string
	switch v.phase {
	case phaseConnecting:
		left = v.stateDetail
	case phaseConnected:
		// 回滚行数在引擎协程里被 append、重切，读它得和写它抢同一把锁。
		v.outputMu.Lock()
		scrolled := v.grid.ScrollbackLen()
		v.outputMu.Unlock()
		left = fmt.Sprintf("已连接 %s | 终端 %dx%d | 回滚 %d 行",
			v.engine.Config().DisplayTarget(), v.termCols, v.termRows, scrolled)
	default:
		if v.stateDetail != "" {
			left = "未连接 | " + v.stateDetail
		} else {
			left = "未连接 —— 选择主机后点击「连接」"
		}
	}

	right := ""
	rightCol := theme.ColorInfo
	if v.transientMsg != "" && !v.transientAt.IsZero() {
		deadline := v.transientAt.Add(transientTTL)
		if v.nowFn().Before(deadline) {
			right = v.transientMsg
			gtx.Execute(op.InvalidateCmd{At: deadline})
		} else {
			v.transientMsg = ""
		}
	}

	dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(theme.StatusBarHeight)
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
		return gio.Inset{Left: unit.Dp(theme.Pad12), Right: unit.Dp(theme.Pad12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return components.VCenterLeft(gtx, func(gtx gio.Context) gio.Dimensions {
				return v.layoutStatusContent(gtx, th, left, right, rightCol)
			})
		})
	})
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, 0, dims.Size.X, 1))
	return dims
}

func (v *View) layoutStatusContent(gtx gio.Context, th *theme.Theme, left, right string, rightCol color.NRGBA) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, left)
			lbl.Color = theme.ColorOutline
			lbl.TextSize = theme.FontSmall
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if right == "" {
				return gio.Dimensions{}
			}
			lbl := material.Body1(th.Theme, right)
			lbl.Color = rightCol
			lbl.TextSize = theme.FontSmall
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
	)
}

// ---------- 工具函数 ----------

// joinRemote 拼接远端目录与文件名。
func joinRemote(dir, name string) string {
	if strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// parentOf 返回上级目录；根目录返回自身。
func parentOf(dir string) string {
	dir = strings.TrimRight(dir, "/")
	if dir == "" {
		return "/"
	}
	idx := strings.LastIndex(dir, "/")
	if idx <= 0 {
		return "/"
	}
	return dir[:idx]
}

// truncateMiddle 中间截断展示长路径。
func truncateMiddle(s string, max int) string {
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	half := (max - 1) / 2
	return string(rs[:half]) + "…" + string(rs[len(rs)-(max-1-half):])
}

// humanSize 人性化字节数。
//
// 单位表必须铺到 EB：n 是 int64，最大约 8 EB，而指数每 1024 进一档。表只到 TB 时，
// 一个 ≥1 PiB 的条目（/proc/kcore、稀疏文件，或远端 SFTP 服务返回的无意义 64 位
// 尺寸）就让 exp 走到 4，直接在绘制路径上越界 panic。
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	suffix := []string{"KB", "MB", "GB", "TB", "PB", "EB"}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	val := float64(n) / float64(div)
	if val >= 100 {
		return fmt.Sprintf("%.0f %s", val, suffix[exp])
	}
	return fmt.Sprintf("%.1f %s", val, suffix[exp])
}

// localEntryName accepts only a single remote directory entry name so a
// malicious or malformed SFTP name cannot escape the selected local folder.
func localEntryName(name string) (string, error) {
	if strings.TrimSpace(name) == "" || name == "." || name == ".." {
		return "", errors.New("文件名为空或不可用")
	}
	if strings.ContainsRune(name, 0) {
		return "", errors.New("文件名包含不可用字符")
	}
	if filepath.IsAbs(name) || filepath.VolumeName(name) != "" || strings.ContainsAny(name, `/\\`) {
		return "", errors.New("远端文件名不能包含路径分隔符")
	}
	return name, nil
}

func remoteChildPath(dir, name string) (string, error) {
	name, err := localEntryName(strings.TrimSpace(name))
	if err != nil {
		return "", err
	}
	return joinRemote(dir, name), nil
}

// resolveDownloadDestination 创建下载目录并为已存在的目标分配不冲突的名称。
// 下载不覆盖本地已有文件，尤其避免 Windows 下覆盖正在运行的 exe。
func resolveDownloadDestination(root, name string) (string, bool, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return "", false, errors.New("下载目录为空")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", false, err
	}

	target := filepath.Join(root, name)
	if _, err := os.Lstat(target); err == nil {
		for i := 1; i <= 10000; i++ {
			candidate := filepath.Join(root, downloadNameWithSuffix(name, i))
			if _, candidateErr := os.Lstat(candidate); candidateErr == nil {
				continue
			} else if !os.IsNotExist(candidateErr) {
				return "", false, candidateErr
			} else {
				return candidate, true, nil
			}
		}
		return "", false, fmt.Errorf("无法为 %q 分配不冲突的下载文件名", name)
	} else if !os.IsNotExist(err) {
		return "", false, err
	}
	return target, false, nil
}

func downloadNameWithSuffix(name string, index int) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" {
		base = name
		ext = ""
	}
	return fmt.Sprintf("%s (%d)%s", base, index, ext)
}

// configuredDownloadRoot returns the directory configured in the global SSH
// settings. The SFTP path field is also used for uploads, so it must not be
// used as the download source: a file selected for upload would otherwise
// redirect a download to that file's parent directory.
func (v *View) configuredDownloadRoot() string {
	root := strings.TrimSpace(v.configuredDownloadPath)
	if root == "" {
		return downloadDirPath()
	}
	return root
}

// downloadDirPath 返回全局 SSH 设置中的下载目录；未配置时使用默认目录。
func downloadDirPath() string {
	return config.LoadAppSettings().WithDefaults().EffectiveSSHDownloadPath()
}
