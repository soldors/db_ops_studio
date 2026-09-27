package ssh_terminal

import (
	"context"
	"errors"
	"fmt"
	"image"
	"sync"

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

// termCellBytes 是终端网格里一个单元格的驻留字节数：Cell 为 rune + 两个 NRGBA + 一个
// 属性位，按 4 字节对齐后是 16。取证日志只要量级，不做精确到字节的核算。
const termCellBytes = 16

// sshTab 是一张会话标签页：一条完全独立的 SSH 会话，加上页签上的那颗胶囊。
type sshTab struct {
	id   int
	view *View
	chip *components.Chip
}

// Workspace 把 SSH 终端从「一次只能连一台」改成多会话标签页：连新主机会新开一页，
// 点页签切换，点页签上的「×」只关掉那一条会话。
//
// 为什么是一页一个完整 View，而不是把 View 里的字段拆成会话数组：终端网格、VT 解析器、
// SFTP 客户端、传输进度、滚动偏移和选区这些状态本来就互相引用，还各自带着后台 goroutine
// 与通道。按实例切分天然不会串台，也不必要求每一处回调都记得「这次异步结果属于哪一页」。
// 页签栏负责切换与关闭，工具栏、终端、快捷条和状态栏仍由每一页自己画，所以单页看到的
// 界面和改造前完全一致。
type Workspace struct {
	tabs         []*sshTab
	active       int
	nextID       int
	addChip      *components.Chip
	tabList      widget.List
	pendingClose int
	invalidate   func()

	// 设置页的改动要作用到之后新建的标签页上，所以留一份最后生效的值。
	lastFont        string
	lastFontSize    float32
	lastFontBG      string
	lastHighlight   bool
	lastDownloadDir string
}

// NewWorkspace 创建一个带一张空白会话的 SSH 工作区。
func NewWorkspace() *Workspace {
	w := &Workspace{
		addChip: components.NewChip("", icons.IconPlus),
		tabList: widget.List{List: gio.List{Axis: gio.Horizontal}},
	}
	w.addChip.OnClick = func() { w.newTab(config.ConnectionProfile{}) }
	w.newTab(config.ConnectionProfile{})
	return w
}

// SetInvalidate 把整窗重绘回调分发给每一页。
func (w *Workspace) SetInvalidate(fn func()) {
	w.invalidate = fn
	for _, t := range w.tabs {
		t.view.SetInvalidate(fn)
	}
}

func (w *Workspace) invalidateFrame() {
	if w.invalidate != nil {
		w.invalidate()
	}
}

// current 返回当前标签页的会话视图，没有则 nil。
func (w *Workspace) current() *View {
	if w.active < 0 || w.active >= len(w.tabs) {
		return nil
	}
	return w.tabs[w.active].view
}

// newTab 追加一张会话并激活它。prof 非空时立刻去连那台主机；空则停在「未连接」，
// 由用户自己在这一页点「连接」。
func (w *Workspace) newTab(prof config.ConnectionProfile) *sshTab {
	v := NewView()
	v.SetInvalidate(w.invalidate)
	v.onHostPick = func(idx int) bool { return w.handleHostPick(v, idx) }
	if w.lastFont != "" {
		v.SetSSHTerminalSettings(w.lastFont, w.lastFontSize, w.lastFontBG, w.lastHighlight)
	}
	if w.lastDownloadDir != "" {
		v.SetDownloadPath(w.lastDownloadDir)
	}
	if prof.Name != "" {
		// 预填选择器：这一页第一次布局时 syncProfiles 会按显示名把它对齐到完整列表，
		// 免得新开的那一页下拉框停在列表第一项。
		v.Host.Options = []string{profileLabel(prof)}
		v.Host.Selected = 0
		v.sessionName = prof.Name
	}
	w.nextID++
	tab := &sshTab{id: w.nextID, view: v}
	tab.chip = components.NewChip(w.tabTitle(v), icons.IconServer)
	tab.chip.Closeable = true
	tab.chip.OnClick = func() { w.activateTab(tab) }
	// 关页要停机（等引擎退出、关 SFTP 与传输），不能在本次布局的回调里就地做：
	// 先记账，下一帧开头再拆，避免页签列表正遍历到一半就被改短。
	tab.chip.OnClose = func() { w.pendingClose = tab.id }
	w.tabs = append(w.tabs, tab)
	w.active = len(w.tabs) - 1
	v.requestFocus()
	if prof.Name != "" {
		v.connectProfile(prof, false)
	}
	w.invalidateFrame()
	return tab
}

// handleHostPick 决定「在某一页的主机选择器里选了另一台主机」的后果：已经有指向那台
// 机器的页就切过去（不对同一台机器开两条连接），没有就新开一页去连。返回 false 表示
// 留在本页连接——本页本来就是这台机器（重连），或者它还是一张空页。
func (w *Workspace) handleHostPick(from *View, idx int) bool {
	prof, ok := from.profileAt(idx)
	if !ok {
		return false
	}
	if from.sessionName == "" || from.sessionName == prof.Name {
		return false
	}
	for i, t := range w.tabs {
		if t.view.sessionName == prof.Name {
			w.activate(i)
			return true
		}
	}
	w.newTab(prof)
	return true
}

// activateTab 按指针找到页签并切过去（列表会随开关页变动，下标不能提前存进回调）。
func (w *Workspace) activateTab(target *sshTab) {
	for i, t := range w.tabs {
		if t == target {
			w.activate(i)
			return
		}
	}
}

// activate 切到第 i 张标签页：把主机选择器拨回这一页连的那台机器，并重新申请键盘焦点
// ——没参与布局的那几页推不出命中区，Gio 早把焦点收回去了。
func (w *Workspace) activate(i int) {
	if i < 0 || i >= len(w.tabs) {
		return
	}
	w.active = i
	v := w.tabs[i].view
	v.syncPickerToSession()
	v.requestFocus()
	w.invalidateFrame()
}

// closeTab 关掉第 i 张会话：先把它从列表里摘掉再停机，界面不会先画一条已经关掉的页签。
func (w *Workspace) closeTab(id int) {
	for i, t := range w.tabs {
		if t.id != id {
			continue
		}
		w.tabs = append(w.tabs[:i], w.tabs[i+1:]...)
		if w.active >= len(w.tabs) {
			w.active = len(w.tabs) - 1
		} else if i < w.active {
			w.active--
		}
		_ = t.view.Shutdown(context.Background())
		break
	}
	if len(w.tabs) == 0 {
		w.newTab(config.ConnectionProfile{})
		return
	}
	// 顶上来的那一页刚才是隐藏的，键盘焦点早被 Gio 收回；不重新要一次，关页后
	// 第一下按键会打在空气上。
	w.activate(w.active)
	w.invalidateFrame()
}

// tabTitle 把会话状态压进页签文字。只用颜色区分「断了」在浅色主题下不够显眼，
// 而且多页时更需要一眼看出哪一台已经不是活的。
func (w *Workspace) tabTitle(v *View) string {
	name := v.sessionName
	if name == "" {
		name = "新建会话"
	}
	switch v.phase {
	case phaseConnecting:
		return name + " · 连接中"
	case phaseConnected:
		return name
	}
	if v.sessionName == "" {
		return name
	}
	return name + " · 已断开"
}

// Layout 顶部画页签栏，下面整块交给当前这一页自己画（工具栏 + 终端 + 快捷条 + 状态栏）。
func (w *Workspace) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if w.pendingClose != 0 {
		id := w.pendingClose
		w.pendingClose = 0
		w.closeTab(id)
	}
	for i, t := range w.tabs {
		// 后台标签页先标记再收通道：它这一帧不画，提示语要带上主机名才认得出是谁发的。
		t.view.backgrounded = i != w.active
		t.view.pumpAsync()
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return w.layoutTabStrip(gtx, th) }),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			// 页签栏的点击回调可能已经新开了一页，这里按最新的 active 取，
			// 不然点完「+」要空一帧才看得到新终端。
			cur := w.current()
			if cur == nil {
				return gio.Dimensions{}
			}
			return cur.Layout(gtx, th)
		}),
	)
}

func (w *Workspace) layoutTabStrip(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	for i, t := range w.tabs {
		t.chip.Label = w.tabTitle(t.view)
		t.chip.Selected = i == w.active
	}
	// 页签栏高度钉死，横向列表才能拿到确定的视口高度；只靠 Band 的垂直居中的话，
	// 列表会把整条带子当内容高，页签浮在上沿。
	gtx.Constraints.Min.Y = gtx.Dp(theme.TabBarHeight)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(theme.Pad12), Right: unit.Dp(theme.Pad12)}.Layout(gtx,
			func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return w.addChip.Layout(gtx, th) }),
					gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return w.layoutTabList(gtx, th) }),
				)
			})
	})
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, 0, dims.Size.X, 1))
	return dims
}

// layoutTabList 用横向列表承载页签：主机多起来时页签要能滚，不能像裁剪那样把后面的
// 会话裁到屏幕外再也点不到。
func (w *Workspace) layoutTabList(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	list := material.List(th.Theme, &w.tabList)
	list.AnchorStrategy = material.Overlay
	list.Track.Color = theme.ColorSurfaceContainerHigh
	list.Indicator.Color = theme.ColorPrimary
	list.Indicator.HoverColor = theme.ColorOnPrimaryContainer
	return list.Layout(gtx, len(w.tabs), func(gtx gio.Context, i int) gio.Dimensions {
		if i >= len(w.tabs) {
			return gio.Dimensions{}
		}
		return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			chip := w.tabs[i].chip
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return chip.Layout(gtx, th) }),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
			)
		})
	})
}

// SetDownloadPath 把下载目录同步给所有会话，并记住它用于之后新建的页。
func (w *Workspace) SetDownloadPath(path string) {
	w.lastDownloadDir = path
	for _, t := range w.tabs {
		t.view.SetDownloadPath(path)
	}
}

// SetSSHTerminalSettings 把终端字体偏好同步给所有会话，并记住它用于之后新建的页。
func (w *Workspace) SetSSHTerminalSettings(font string, size float32, background string, highlight bool) {
	w.lastFont, w.lastFontSize, w.lastFontBG, w.lastHighlight = font, size, background, highlight
	for _, t := range w.tabs {
		t.view.SetSSHTerminalSettings(font, size, background, highlight)
	}
}

// StatusText 底部状态栏：多会话时先报「第几页 / 共几页」，否则看不出现在这块终端属于谁。
func (w *Workspace) StatusText() string {
	cur := w.current()
	if cur == nil {
		return "SSH终端 | 无会话"
	}
	if n := len(w.tabs); n > 1 {
		return fmt.Sprintf("会话 %d/%d · %s", w.active+1, n, cur.StatusText())
	}
	return cur.StatusText()
}

// MemoryReport 供 Shell 的运行期内存取证采样调用，只在 UI 线程跑。
// 多会话之后每开一页就多一份终端网格，内存往 500M 线靠时要能一眼看出是
// 「几页会话 × 每页各留了多少回滚行」。
func (w *Workspace) MemoryReport() string {
	var connected, lines int
	var cellBytes int64
	for _, t := range w.tabs {
		s := t.view
		if s.phase == phaseConnected {
			connected++
		}
		s.outputMu.Lock()
		rowCount := 0
		if s.grid != nil {
			rowCount = s.grid.TotalRows()
		}
		s.outputMu.Unlock()
		lines += rowCount
		cellBytes += int64(rowCount) * int64(s.termCols) * termCellBytes
	}
	return fmt.Sprintf("会话%d(已连%d) 终端行%d 网格≈%s",
		len(w.tabs), connected, lines, diagnostics.HumanBytes(cellBytes))
}

// Shutdown 关掉所有会话：各页签**并行**停机，漏一个就会留下半开的 SSH 连接。
//
// 串行（原来那个 for）是退出预算被吃光的主因：单页 Engine.Stop 最多等 stopWaitGrace
// 2 秒，开三页就可能把整条清理链的预算用尽。并行之后总耗时等于最慢的那一页，
// 而每页的 View/engine 本来就互不相干——这正是当初「一页一个完整 View」的回报。
func (w *Workspace) Shutdown(ctx context.Context) error {
	stops := make([]func(context.Context) error, 0, len(w.tabs))
	for _, t := range w.tabs {
		stops = append(stops, t.view.Shutdown)
	}
	return shutdownTabsConcurrently(ctx, stops)
}

// shutdownTabsConcurrently 并发跑完所有 stops 并把错误一起返回。
// 单独成函数是为了让「并行而不是串行」可断言：闸门按总耗时判，改回 for 循环就会红。
// 一页一份错误、按下标归位，所以汇总顺序与页签顺序一致，不看得到调度。
func shutdownTabsConcurrently(ctx context.Context, stops []func(context.Context) error) error {
	errs := make([]error, len(stops))
	var wg sync.WaitGroup
	for i, stop := range stops {
		// Go 1.20 的循环变量是同一个地址，goroutine 必须各拿一份快照。
		i, stop := i, stop
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = stop(ctx)
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}
