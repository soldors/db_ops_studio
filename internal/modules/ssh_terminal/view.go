package ssh_terminal

import (
	"context"
	"fmt"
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
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// ---------- 常量 ----------

const (
	termFontSize   = unit.Sp(13)
	transientTTL   = 3 * time.Second
	resizeDebounce = 150 * time.Millisecond
	listTimeout    = 8 * time.Second
	sftpDrawerW    = 320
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

// sftpTransfer 描述一次进行中的上传/下载。
type sftpTransfer struct {
	name   string
	total  int64
	done   int64
	active bool
	err    string
	cancel context.CancelFunc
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

type xferTickMsg struct {
	done  int64
	total int64
	err   string
	final bool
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
	phase       connPhaseView
	stateDetail string
	stateCh     chan engineMsg

	outputMu sync.Mutex
	grid     *TerminalGrid
	parser   *vtParser

	profiles []config.ConnectionProfile

	// ---- 尺寸测量 ----
	cellW, lineH int
	measuredFor  interface{}
	termCols     int
	termRows     int
	lastResizeAt time.Time
	pendingCols  int
	pendingRows  int
	hasPendingSz bool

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
	listSeq     int
	rowClicks   []widget.Clickable
	uploadPath  components.TextField
	transfer    sftpTransfer
	xferCh      chan xferTickMsg

	invalidate func()
	nowFn      func() time.Time
}

// NewView 创建模块视图。
func NewView() *View {
	v := &View{
		Host:     components.NewSelectBox(nil, icons.IconServer),
		NodeChip: components.NewChip("未连接", icons.IconX),
		SFTP:     components.NewButton("SFTP 树", icons.IconFolder, components.ButtonTonal),
		Scripts:  components.NewButton("快捷脚本", icons.IconZap, components.ButtonTonal),
		stateCh:  make(chan engineMsg, 16),
		listCh:   make(chan sftpListResult, 8),
		xferCh:   make(chan xferTickMsg, 128),
		termCols: 80,
		termRows: 24,
		sftpDir:  "/",
		nowFn:    time.Now,
	}
	v.Host.Width = unit.Dp(240)
	v.Host.Highlight = true
	v.NodeChip.Closeable = true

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

	v.SFTP.OnClick = func() { v.sftpOpen = !v.sftpOpen }
	v.Scripts.OnClick = func() { v.showScripts = !v.showScripts }
	v.NodeChip.OnClose = func() { v.disconnect("已主动断开") }

	v.grid = NewTerminalGrid(v.termCols, v.termRows)
	v.grid.OnRespond = v.respondToRemote
	v.parser = NewVTParser(v.grid)

	v.uploadPath.Placeholder = `本地文件路径，如 C:\pkgs\app.tar.gz`
	v.uploadPath.Editor.SingleLine = true

	return v
}

// SetInvalidate 注入整窗重绘回调。
func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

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

// setTransient 设置 3 秒自动消失的提示。
func (v *View) setTransient(msg string) {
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

func (v *View) syncProfiles() {
	v.profiles = config.ProfilesByType(config.ProfileSSH)
	names := make([]string, len(v.profiles))
	for i, p := range v.profiles {
		names[i] = fmt.Sprintf("%s (%s@%s:%d)", p.Name, p.User, p.Host, p.Port)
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
	v.Host.OnChange = func(int) { v.connectCurrent(true) }
}

func (v *View) currentProfile() (config.ConnectionProfile, bool) {
	if v.Host.Selected < 0 || v.Host.Selected >= len(v.profiles) {
		return config.ConnectionProfile{}, false
	}
	return v.profiles[v.Host.Selected], true
}

// connectCurrent 使用当前选择的资产建立连接；force=true 时同名也重连。
func (v *View) connectCurrent(force bool) {
	prof, ok := v.currentProfile()
	if !ok {
		v.setTransient("请先在设置中心添加 SSH 主机凭据")
		v.invalidateFrame()
		return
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
	e.OnOutput = v.onEngineOutput
	e.OnState = func(s ConnState, detail string) {
		select {
		case v.stateCh <- engineMsg{state: s, detail: detail}:
		default:
		}
	}
	v.engine = e
	if err := e.Start(v.termCols, v.termRows); err != nil {
		v.phase = phaseIdle
		v.stateDetail = err.Error()
		v.setTransient(err.Error())
		v.engine = nil
		v.invalidateFrame()
		return
	}
	v.phase = phaseConnecting
	v.stateDetail = "正在连接 " + e.Config().Addr() + " …"
	v.outputMu.Lock()
	v.grid.FullReset()
	v.outputMu.Unlock()
	v.scrollOffset = 0
	v.focusWant = true
	v.invalidateFrame()
}

// teardownEngine 停止引擎并释放 SFTP 会话与列表状态。
func (v *View) teardownEngine() {
	v.listSeq++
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
	if v.engine != nil {
		v.engine.Stop()
		v.engine = nil
	}
	v.selActive = false
	v.selDragging = false
	v.scrollOffset = 0
}

func (v *View) disconnect(reason string) {
	v.teardownEngine()
	v.phase = phaseIdle
	v.stateDetail = reason
	v.setTransient(reason)
	v.invalidateFrame()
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
	v.outputMu.Lock()
	e := v.engine
	v.outputMu.Unlock()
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
	v.outputMu.Lock()
	e := v.engine
	v.outputMu.Unlock()
	if v.phase != phaseConnected || e == nil {
		return false
	}
	if err := e.Write(b); err != nil {
		return false
	}
	v.scrollOffset = 0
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

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.syncProfiles()
	v.drainEngineState()
	v.drainSFTPResults()
	v.drainXferTicks()

	if v.focusWant {
		v.focusWant = false
		gtx.Execute(key.FocusCmd{Tag: &v.inputTag})
	}
	v.maybeFlushResize()

	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if v.showScripts {
				return v.layoutScriptMenu(gtx, th)
			}
			return gio.Dimensions{}
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutBody(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutMacros(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutStatus(gtx, th) }),
	)
}

// layoutMacros 底部快捷宏命令栏（对标 Xshell 快捷命令条）。
func (v *View) layoutMacros(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	children := make([]gio.FlexChild, 0, len(v.macros)+2)
	children = append(children,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "快捷执行:")
			lbl.Color = theme.ColorOutline
			lbl.TextSize = unit.Sp(11)
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
	)
	for i := range v.macros {
		m := &v.macros[i]
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return m.chip.Layout(gtx, th)
		}))
		children = append(children, gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout))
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
	return components.Card(gtx, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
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
	return components.Card(gtx, termDefaultBg, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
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

// measureCell 用探针标签测量等宽字符单元（按主题缓存）。
func (v *View) measureCell(gtx gio.Context, th *theme.Theme) {
	if v.measuredFor == th && v.cellW > 0 && v.lineH > 0 {
		return
	}
	macro := op.Record(gtx.Ops)
	lbl := material.Body1(th.Theme, "MMMMMMMMMM")
	lbl.Font = fontpkg.Font{Typeface: "Consolas"}
	lbl.TextSize = termFontSize
	dims := lbl.Layout(gtx)
	macro.Stop()

	w := dims.Size.X / 10
	h := dims.Size.Y
	if w <= 2 {
		w = gtx.Dp(unit.Dp(float32(termFontSize)*6/10)) + 1
	}
	if h <= 4 {
		h = gtx.Dp(unit.Dp(float32(termFontSize) * 3 / 2))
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
	v.outputMu.Unlock()
	v.selActive = false
	v.scrollOffset = clampInt(v.scrollOffset, 0, v.maxScrollOffset())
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
	v.outputMu.Lock()
	e := v.engine
	v.outputMu.Unlock()
	if e != nil && e.State() == StateConnected {
		_ = e.Resize(v.pendingCols, v.pendingRows)
	}
}

func (v *View) maxScrollOffset() int {
	return maxInt(v.grid.TotalRows()-v.grid.Rows(), 0)
}

// renderScreen 绘制可见屏幕、选区高亮与光标。调用方无需持锁。
func (v *View) renderScreen(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.outputMu.Lock()
	defer v.outputMu.Unlock()

	offset := clampInt(v.scrollOffset, 0, v.maxScrollOffset())
	v.scrollOffset = offset
	linePitch := maxInt(v.lineH, 6)
	count := gtx.Constraints.Max.Y / linePitch
	rows := v.grid.VisibleRows(offset, count)

	if v.selActive {
		v.paintSelectionRects(gtx, count)
	}

	return gio.Flex{Axis: gio.Vertical}.Layout(gtx, v.rowChildren(gtx, th, rows, linePitch)...)
}

func (v *View) rowChildren(gtx gio.Context, th *theme.Theme, rows [][]Run, linePitch int) []gio.FlexChild {
	children := make([]gio.FlexChild, 0, len(rows)+1)
	for ri := range rows {
		runs := rows[ri]
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.Y = linePitch
			gtx.Constraints.Max.Y = linePitch
			return drawTermRow(gtx, th, runs)
		}))
	}
	children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
		return v.drawCursor(gtx, linePitch)
	}))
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
	} else {
		v.sftpDir = "/"
	}
	v.requestList(v.sftpDir)
}

// requestList 异步列出目录（带代际号防串台）。
func (v *View) requestList(dir string) {
	v.listSeq++
	seq := v.listSeq
	se := v.sftpClient
	if se == nil {
		return
	}
	v.sftpLoading = true
	v.sftpErr = ""
	v.invalidateFrame()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
		defer cancel()
		ents, err := se.List(ctx, dir)
		res := sftpListResult{seq: seq, dir: dir, ents: ents}
		if err != nil {
			res.err = err.Error()
		}
		select {
		case v.listCh <- res:
		default:
		}
	}()
}

func (v *View) drainSFTPResults() {
	for {
		select {
		case res := <-v.listCh:
			if res.seq != v.listSeq {
				continue // 过期结果
			}
			v.sftpLoading = false
			if res.err != "" {
				v.sftpErr = res.err
				v.sftpEntries = nil
				continue
			}
			v.sftpDir = res.dir
			ents := make([]sftpEntryUI, 0, len(res.ents))
			for _, en := range res.ents {
				ents = append(ents, sftpEntryUI{entry: en, path: joinRemote(res.dir, en.Name)})
			}
			sort.SliceStable(ents, func(i, j int) bool {
				a, b := ents[i].entry, ents[j].entry
				if a.IsDir != b.IsDir {
					return a.IsDir
				}
				return strings.ToLower(a.Name) < strings.ToLower(b.Name)
			})
			v.sftpEntries = ents
		default:
			return
		}
	}
}

// navigate 打开远端目录。
func (v *View) navigate(path string) {
	if v.sftpClient == nil {
		return
	}
	v.requestList(path)
}

// startDownload 下载文件到本地下载目录（带进度与取消）。
func (v *View) startDownload(ui sftpEntryUI) {
	if v.transfer.active {
		v.setTransient("已有传输进行中，请先等待或取消")
		v.invalidateFrame()
		return
	}
	se := v.sftpClient
	if se == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	local := filepath.Join(downloadDirPath(), ui.entry.Name)
	v.transfer = sftpTransfer{name: ui.entry.Name, total: ui.entry.Size, active: true, cancel: cancel}
	go func() {
		err := se.DownloadWithProgress(ctx, ui.path, local, v.xferProgress)
		final := xferTickMsg{final: true}
		if err != nil {
			final.err = err.Error()
		}
		select {
		case v.xferCh <- final:
		default:
		}
	}()
	v.setTransient("开始下载 " + ui.entry.Name)
	v.invalidateFrame()
}

// startUpload 上传本地文件到当前远端目录。
func (v *View) startUpload() {
	if v.transfer.active {
		v.setTransient("已有传输进行中，请先等待或取消")
		v.invalidateFrame()
		return
	}
	local := strings.TrimSpace(v.uploadPath.Editor.Text())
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
	remote := joinRemote(v.sftpDir, name)
	ctx, cancel := context.WithCancel(context.Background())
	v.transfer = sftpTransfer{name: name, total: info.Size(), active: true, cancel: cancel}
	go func() {
		err := se.UploadWithProgress(ctx, local, remote, v.xferProgress)
		final := xferTickMsg{final: true}
		if err != nil {
			final.err = err.Error()
		}
		select {
		case v.xferCh <- final:
		default:
		}
	}()
	v.setTransient("开始上传 " + name)
	v.invalidateFrame()
}

func (v *View) cancelTransfer() {
	if v.transfer.active && v.transfer.cancel != nil {
		v.transfer.cancel()
		v.setTransient("已取消传输")
	}
	v.invalidateFrame()
}

// xferProgress 是传输进度回调（后台 goroutine）。
func (v *View) xferProgress(done, total int64) {
	select {
	case v.xferCh <- xferTickMsg{done: done, total: total}:
	default:
	}
}

func (v *View) drainXferTicks() {
	for {
		select {
		case tick := <-v.xferCh:
			if tick.final {
				v.transfer.active = false
				v.transfer.cancel = nil
				if tick.err != "" {
					v.transfer.err = tick.err
					v.setTransient("传输失败: " + tick.err)
				} else {
					v.transfer.err = ""
					v.setTransient("传输完成: " + v.transfer.name)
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
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpUploadRow(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpInfoStrip(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.sftpFileList(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.sftpTransferStrip(gtx, th) }),
		)
	})
}

func (v *View) sftpHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	upBtn := components.NewIconButton(icons.IconCollapse, "上级目录")
	upBtn.Ghost = true
	upBtn.OnClick = func() { v.navigate(parentOf(v.sftpDir)) }
	refreshBtn := components.NewIconButton(icons.IconRefresh, "刷新")
	refreshBtn.Ghost = true
	refreshBtn.OnClick = func() { v.requestList(v.sftpDir) }
	expandBtn := components.NewIconButton(icons.IconCollapse, "收起大视图")
	expandBtn.Ghost = true
	expandBtn.OnClick = func() { v.sftpMax = !v.sftpMax }
	if !v.sftpMax {
		expandBtn = components.NewIconButton(icons.IconExpand, "展开大视图")
		expandBtn.Ghost = true
		expandBtn.OnClick = func() { v.sftpMax = !v.sftpMax }
	}

	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return upBtn.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, truncateMiddle(v.sftpDir, 42))
					lbl.Color = theme.ColorOnSurface
					lbl.TextSize = unit.Sp(11.5)
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return refreshBtn.Layout(gtx, th) }),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return expandBtn.Layout(gtx, th) }),
			)
		})
	})
}

func (v *View) sftpUploadRow(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	uploadBtn := components.NewButton("上传", icons.IconExport, components.ButtonTonal)
	uploadBtn.OnClick = func() { v.startUpload() }
	return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return v.uploadPath.Layout(gtx, th)
			}),
			gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return uploadBtn.Layout(gtx, th) }),
		)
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
	n := len(v.sftpEntries) + 1 // 首行为 ..
	for len(v.rowClicks) < n {
		v.rowClicks = append(v.rowClicks, widget.Clickable{})
	}
	lst := gio.List{Axis: gio.Vertical}
	return lst.Layout(gtx, n, func(gtx gio.Context, i int) gio.Dimensions {
		var ui sftpEntryUI
		isParent := i == 0
		if isParent {
			ui = sftpEntryUI{entry: FileEntry{Name: "..", IsDir: true}, path: parentOf(v.sftpDir)}
		} else {
			ui = v.sftpEntries[i-1]
		}

		// 点击处理先于绘制，保证同帧响应。
		if v.rowClicks[i].Clicked(gtx) && ui.entry.IsDir && v.sftpClient != nil {
			v.navigate(ui.path)
		}

		return gio.Inset{Left: unit.Dp(2), Right: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return v.rowClicks[i].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(4), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							icon := icons.IconFile
							col := theme.ColorOnSurfaceVariant
							if ui.entry.IsDir {
								icon = icons.IconFolder
								col = theme.ColorPrimary
							}
							return icons.Draw(gtx, icon, col, unit.Dp(14))
						}),
						gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
						gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
							lbl := material.Body1(th.Theme, ui.entry.Name)
							lbl.Color = theme.ColorOnSurface
							lbl.TextSize = unit.Sp(11.5)
							lbl.MaxLines = 1
							return lbl.Layout(gtx)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if isParent || ui.entry.IsDir {
								return gio.Dimensions{}
							}
							lbl := material.Body1(th.Theme, humanSize(ui.entry.Size))
							lbl.Color = theme.ColorOutline
							lbl.TextSize = unit.Sp(10)
							return lbl.Layout(gtx)
						}),
						gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if isParent || ui.entry.IsDir {
								return gio.Dimensions{}
							}
							lbl := material.Body1(th.Theme, ui.entry.MTime)
							lbl.Color = theme.ColorOutline
							lbl.TextSize = unit.Sp(10)
							return lbl.Layout(gtx)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if isParent || ui.entry.IsDir {
								return gio.Dimensions{}
							}
							btn := components.NewIconButton(icons.IconExport, "下载")
							btn.Ghost = true
							path := ui.path
							btn.OnClick = func() { v.startDownload(sftpEntryUI{entry: ui.entry, path: path}) }
							return btn.Layout(gtx, th)
						}),
					)
				})
			})
		})
	})
}

func (v *View) sftpTransferStrip(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if !v.transfer.active && v.transfer.err == "" {
		return gio.Dimensions{}
	}
	cancelBtn := components.NewIconButton(icons.IconX, "取消传输")
	cancelBtn.Ghost = true
	cancelBtn.OnClick = func() { v.cancelTransfer() }
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
							state := "传输中"
							if !v.transfer.active {
								state = "失败"
							}
							lbl := material.Body1(th.Theme, fmt.Sprintf("%s %s (%s / %s)",
								state, v.transfer.name,
								humanSize(v.transfer.done), humanSize(v.transfer.total)))
							lbl.Color = theme.ColorOnSurface
							lbl.TextSize = unit.Sp(10.5)
							lbl.MaxLines = 1
							return lbl.Layout(gtx)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							if !v.transfer.active {
								return gio.Dimensions{}
							}
							return cancelBtn.Layout(gtx, th)
						}),
					)
				}),
				gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					ratio := 0.0
					if v.transfer.total > 0 {
						ratio = float64(v.transfer.done) / float64(v.transfer.total)
					}
					if v.transfer.err != "" {
						lbl := material.Body1(th.Theme, v.transfer.err)
						lbl.Color = theme.ColorError
						lbl.TextSize = unit.Sp(10)
						return lbl.Layout(gtx)
					}
					bar := material.ProgressBar(th.Theme, float32(ratio))
					return bar.Layout(gtx)
				}),
			)
		})
	})
}

// ---------- 状态栏 ----------

func (v *View) layoutStatus(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	var left string
	switch v.phase {
	case phaseConnecting:
		left = v.stateDetail
	case phaseConnected:
		left = fmt.Sprintf("已连接 %s | 终端 %dx%d | 回滚 %d 行",
			v.engine.Config().DisplayTarget(), v.termCols, v.termRows, v.grid.ScrollbackLen())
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

	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, left)
			lbl.Color = theme.ColorOutline
			lbl.TextSize = unit.Sp(11)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if right == "" {
				return gio.Dimensions{}
			}
			lbl := material.Body1(th.Theme, right)
			lbl.Color = rightCol
			lbl.TextSize = unit.Sp(11)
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
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	val := float64(n) / float64(div)
	suffix := []string{"KB", "MB", "GB", "TB"}[exp]
	if val >= 100 {
		return fmt.Sprintf("%.0f %s", val, suffix)
	}
	return fmt.Sprintf("%.1f %s", val, suffix)
}

// downloadDirPath 本地下载目录：%USERPROFILE%\Downloads\DBOpsStudio。
func downloadDirPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, "Downloads", "DBOpsStudio")
}
