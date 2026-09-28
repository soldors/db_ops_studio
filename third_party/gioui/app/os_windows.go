// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"errors"
	"fmt"
	"image"
	"io"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"

	syscall "golang.org/x/sys/windows"

	"gioui.org/app/internal/windows"
	"gioui.org/op"
	"gioui.org/unit"
	gowindows "golang.org/x/sys/windows"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/io/transfer"
)

type Win32ViewEvent struct {
	HWND uintptr
}

type window struct {
	hwnd        syscall.Handle
	hdc         syscall.Handle
	w           *callbacks
	pointerBtns pointer.Buttons

	// cursorIn tracks whether the cursor was inside the window according
	// to the most recent WM_SETCURSOR.
	cursorIn bool
	cursor   syscall.Handle

	// imeCommitted 跟踪进行中的 IME 组合是否已提交（收到 GCS_RESULTSTR）。
	// 未提交就收到 WM_IME_ENDCOMPOSITION 说明组合被取消或中断，
	// 此时需要清除编辑缓冲中残留的组合文本。
	imeCommitted bool

	// imeComposing 标记 IME 组合会话正在进行。期间按键由 IME 消费，
	// 不能再作为 key.Event 派发给应用，否则补全/自动缩进等快捷动作会
	// 与 IME 自己的插入互相踩踏，把字符写错位置。
	imeComposing bool

	// imeBuffered 记录上一帧键盘焦点是否落在持有文本缓冲的 widget.Editor
	// 上：只有 Editor 会在获得焦点时发 key.SoftKeyboardCmd{Show:true}，
	// Gio 把它落到驱动侧就是 ShowTextInput(true)。终端这类「原始输入目标」
	// 没有缓冲可以承接组合串，据此过滤预编辑串（见 WM_IME_COMPOSITION）。
	imeBuffered bool

	// placement saves the previous window position when in full screen mode.
	placement *windows.WindowPlacement

	animating  bool
	configured bool
	shown      bool
	showMode   int32
	frameSeq   uint64
	frameLog   bool

	// sizing is true while Windows owns the native move/resize modal loop.
	// resizeDrawAt limits synchronous D3D submissions to roughly 60 FPS while
	// still allowing the final size to be drawn immediately on exit.
	sizing       bool
	resizeDrawAt time.Time

	borderSize image.Point
	config     Config
	loop       *eventLoop

	// invMu avoids the race between destroying the window and Invalidate.
	invMu sync.Mutex
}

func (w *window) frameBegin(size image.Point, sync bool) (uint64, bool) {
	no := w.frameSeq
	w.frameSeq++
	w.frameLog = no < 3
	return no, w.frameLog
}

func (w *window) frameLogging() bool { return w.frameLog }

func (w *window) frameLogf(format string, args ...any) {
	if w.frameLog {
		windowLogf(format, args...)
	}
}

func (w *window) frameEnd() { w.frameLog = false }

func (w *window) showInitial() {
	if w.shown || w.hwnd == 0 {
		return
	}
	mode := w.showMode
	if mode == 0 {
		mode = windows.SW_SHOWNORMAL
	}
	started := time.Now()
	windowLogf("initial_show.begin hwnd=%#x mode=%d", w.hwnd, mode)
	windows.ShowWindow(w.hwnd, mode)
	windows.SetForegroundWindow(w.hwnd)
	windows.SetFocus(w.hwnd)
	w.shown = true
	windowLogf("initial_show.done hwnd=%#x elapsed_ms=%d", w.hwnd, time.Since(started).Milliseconds())
}

const _WM_WAKEUP = windows.WM_USER + iota

// vkProcessKey 是 IME 消费某个按键后，Windows 仍在 WM_CHAR 里投递的占位值。
// 它落在可打印区（U+00E5 'å'），不过滤就会被当作正文写进编辑缓冲。
const vkProcessKey = 0xE5

type gpuAPI struct {
	priority    int
	initializer func(w *window) (context, error)
}

// drivers is the list of potential Context implementations.
var drivers []gpuAPI

// winMap maps win32 HWNDs to *windows.
var winMap sync.Map

// iconID is the ID of the icon in the resource file.
const iconID = 1

var resources struct {
	once sync.Once
	// handle is the module handle from GetModuleHandle.
	handle syscall.Handle
	// class is the Gio window class from RegisterClassEx.
	class uint16
	// cursor is the arrow cursor resource.
	cursor syscall.Handle
	// icon and iconSm are assigned explicitly to each HWND so Windows uses
	// the application icon in the taskbar as well as the window class.
	icon   syscall.Handle
	iconSm syscall.Handle
}

func osMain() {
	select {}
}

func newWindow(win *callbacks, options []Option) {
	done := make(chan struct{})
	go func() {
		// GetMessage and PeekMessage can filter on a window HWND, but
		// then thread-specific messages such as WM_QUIT are ignored.
		// Instead lock the thread so window messages arrive through
		// unfiltered GetMessage calls.
		runtime.LockOSThread()

		w := &window{
			w: win,
		}
		w.loop = newEventLoop(w.w, w.wakeup)
		w.w.SetDriver(w)
		err := w.init()
		done <- struct{}{}
		if err != nil {
			w.ProcessEvent(DestroyEvent{Err: err})
			return
		}
		winMap.Store(w.hwnd, w)
		defer winMap.Delete(w.hwnd)
		w.ProcessEvent(Win32ViewEvent{HWND: uintptr(w.hwnd)})
		w.Configure(options)
		// Since the window class for the cursor is null,
		// set it here to show the cursor.
		w.SetCursor(pointer.CursorDefault)
		w.runLoop()
	}()
	<-done
}

// initResources initializes the resources global.
func initResources() error {
	windows.SetProcessDPIAware()
	if err := windows.SetCurrentProcessExplicitAppUserModelID("DBOpsStudio2026.Desktop"); err != nil {
		windowLogf("app_id.set_failed error=%v", err)
	} else {
		windowLogf("app_id.set id=%q", "DBOpsStudio2026.Desktop")
	}
	hInst, err := windows.GetModuleHandle()
	if err != nil {
		return err
	}
	resources.handle = hInst
	c, err := windows.LoadCursor(windows.IDC_ARROW)
	if err != nil {
		return err
	}
	resources.cursor = c
	icon, err := windows.LoadImage(hInst, iconID, windows.IMAGE_ICON, 0, 0, windows.LR_DEFAULTSIZE|windows.LR_SHARED)
	if err != nil {
		return fmt.Errorf("load application icon: %w", err)
	}
	iconSm, err := windows.LoadImage(hInst, iconID, windows.IMAGE_ICON, 16, 16, windows.LR_SHARED)
	if err != nil {
		return fmt.Errorf("load small application icon: %w", err)
	}
	resources.icon = icon
	resources.iconSm = iconSm
	wcls := windows.WndClassEx{
		CbSize:        uint32(unsafe.Sizeof(windows.WndClassEx{})),
		Style:         windows.CS_HREDRAW | windows.CS_VREDRAW | windows.CS_OWNDC,
		LpfnWndProc:   syscall.NewCallback(windowProc),
		HInstance:     hInst,
		HIcon:         icon,
		HIconSm:       iconSm,
		LpszClassName: syscall.StringToUTF16Ptr("GioWindow"),
	}
	cls, err := windows.RegisterClassEx(&wcls)
	if err != nil {
		return err
	}
	resources.class = cls
	return nil
}

const dwExStyle = windows.WS_EX_APPWINDOW | windows.WS_EX_WINDOWEDGE

func (w *window) init() error {
	var resErr error
	resources.once.Do(func() {
		resErr = initResources()
	})
	if resErr != nil {
		return resErr
	}
	const dwStyle = windows.WS_OVERLAPPEDWINDOW

	hwnd, err := windows.CreateWindowEx(
		dwExStyle,
		resources.class,
		"",
		dwStyle|windows.WS_CLIPSIBLINGS|windows.WS_CLIPCHILDREN,
		windows.CW_USEDEFAULT, windows.CW_USEDEFAULT,
		windows.CW_USEDEFAULT, windows.CW_USEDEFAULT,
		0,
		0,
		resources.handle,
		0)
	if err != nil {
		return err
	}
	w.hwnd = hwnd
	windows.SendMessage(hwnd, windows.WM_SETICON, windows.ICON_BIG, uintptr(resources.icon))
	windows.SendMessage(hwnd, windows.WM_SETICON, windows.ICON_SMALL, uintptr(resources.iconSm))
	w.hdc, err = windows.GetDC(hwnd)
	if err != nil {
		windows.DestroyWindow(hwnd)
		w.hwnd = 0
		return err
	}
	return nil
}

// update() handles changes done by the user, and updates the configuration.
// It reads the window style and size/position and updates w.config.
// If anything has changed it emits a ConfigEvent to notify the application.
func (w *window) update() {
	cr := windows.GetClientRect(w.hwnd)
	w.config.Size = image.Point{
		X: int(cr.Right - cr.Left),
		Y: int(cr.Bottom - cr.Top),
	}

	w.borderSize = image.Pt(
		windows.GetSystemMetrics(windows.SM_CXSIZEFRAME),
		windows.GetSystemMetrics(windows.SM_CYSIZEFRAME),
	)
	w.ProcessEvent(ConfigEvent{Config: w.config})
}

func windowProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	win, exists := winMap.Load(hwnd)
	if !exists {
		return windows.DefWindowProc(hwnd, msg, wParam, lParam)
	}

	w := win.(*window)

	switch msg {
	case windows.WM_UNICHAR:
		if wParam == windows.UNICODE_NOCHAR {
			// Tell the system that we accept WM_UNICHAR messages.
			return windows.TRUE
		}
		fallthrough
	case windows.WM_CHAR:
		if wParam == vkProcessKey {
			// 按键已被 IME 消费，占位字符不是正文。
			return windows.TRUE
		}
		if r := rune(wParam); unicode.IsPrint(r) {
			w.w.EditorInsert(string(r))
		}
		// The message is processed.
		return windows.TRUE
	case windows.WM_DPICHANGED:
		// Let Windows know we're prepared for runtime DPI changes.
		return windows.TRUE
	case windows.WM_ERASEBKGND:
		// Avoid flickering between GPU content and background color.
		return windows.TRUE
	case windows.WM_ENTERSIZEMOVE:
		w.sizing = true
		w.resizeDrawAt = time.Time{}
		windowLogf("resize_loop.enter hwnd=%#x mode=%s client=%dx%d", w.hwnd, w.config.Mode, w.config.Size.X, w.config.Size.Y)
	case windows.WM_EXITSIZEMOVE:
		if w.sizing {
			w.sizing = false
			// WM_SIZE may have been coalesced by the native modal loop. Force
			// one final synchronized frame with the actual client dimensions.
			w.drawResizeFrame(true)
			windowLogf("resize_loop.exit hwnd=%#x client=%dx%d", w.hwnd, w.config.Size.X, w.config.Size.Y)
		}
	case windows.WM_KEYDOWN, windows.WM_KEYUP, windows.WM_SYSKEYDOWN, windows.WM_SYSKEYUP:
		if msg == windows.WM_KEYDOWN && (wParam == windows.VK_SHIFT || wParam == windows.VK_ESCAPE) {
			// Shift 常用于切换中英文输入模式，Esc 用于退出组合态。部分
			// IME 在这两种操作后不结束组合会话，导致组合窗/候选窗残留；
			// 若组合仍处于活跃状态，主动取消并清理。
			w.cancelIMEComposition()
		}
		if !w.imeComposing {
			// 组合期间的按键属于 IME，派发给上层会触发补全接受、自动缩进等
			// 动作，与随后的 GCS_COMPSTR/GCS_RESULTSTR 互相踩踏。
			if n, ok := convertKeyCode(wParam); ok {
				e := key.Event{
					Name:      n,
					Modifiers: getModifiers(),
					State:     key.Press,
				}
				if msg == windows.WM_KEYUP || msg == windows.WM_SYSKEYUP {
					e.State = key.Release
				}

				w.ProcessEvent(e)

				if (wParam == windows.VK_F10) && (msg == windows.WM_SYSKEYDOWN || msg == windows.WM_SYSKEYUP) {
					// Reserve F10 for ourselves, and don't let it open the system menu. Other Windows programs
					// such as cmd.exe and graphical debuggers also reserve F10.
					return 0
				}
			}
		}
	case windows.WM_NCACTIVATE:
		if !w.config.Decorated {
			// Keep native activation without repainting a system caption over
			// our client area, including when DWM composition is unavailable.
			return windows.DefWindowProc(hwnd, msg, wParam, ^uintptr(0))
		}
	case windows.WM_LBUTTONDOWN:
		w.pointerButton(pointer.ButtonPrimary, true, lParam, getModifiers())
	case windows.WM_LBUTTONUP:
		w.pointerButton(pointer.ButtonPrimary, false, lParam, getModifiers())
	case windows.WM_RBUTTONDOWN:
		w.pointerButton(pointer.ButtonSecondary, true, lParam, getModifiers())
	case windows.WM_RBUTTONUP:
		w.pointerButton(pointer.ButtonSecondary, false, lParam, getModifiers())
	case windows.WM_MBUTTONDOWN:
		w.pointerButton(pointer.ButtonTertiary, true, lParam, getModifiers())
	case windows.WM_MBUTTONUP:
		w.pointerButton(pointer.ButtonTertiary, false, lParam, getModifiers())
	case windows.WM_CANCELMODE:
		w.ProcessEvent(pointer.Event{
			Kind: pointer.Cancel,
		})
	case windows.WM_SETFOCUS:
		w.config.Focused = true
		w.ProcessEvent(ConfigEvent{Config: w.config})
	case windows.WM_KILLFOCUS:
		if w.imeComposing {
			// 组合中途失去焦点：IME 不会自己收尾，组合串会留在缓冲里。
			w.cancelIMEComposition()
		}
		w.config.Focused = false
		w.ProcessEvent(ConfigEvent{Config: w.config})
	case windows.WM_NCHITTEST:
		if w.config.Decorated {
			// Let the system handle it.
			break
		}
		x, y := coordsFromlParam(lParam)
		np := windows.Point{X: int32(x), Y: int32(y)}
		windows.ScreenToClient(w.hwnd, &np)
		return w.hitTest(int(np.X), int(np.Y))
	case windows.WM_MOUSEMOVE:
		x, y := coordsFromlParam(lParam)
		p := f32.Point{X: float32(x), Y: float32(y)}
		w.ProcessEvent(pointer.Event{
			Kind:      pointer.Move,
			Source:    pointer.Mouse,
			Position:  p,
			Buttons:   w.pointerBtns,
			Time:      windows.GetMessageTime(),
			Modifiers: getModifiers(),
		})
	case windows.WM_MOUSEWHEEL:
		w.scrollEvent(wParam, lParam, false, getModifiers())
	case windows.WM_MOUSEHWHEEL:
		w.scrollEvent(wParam, lParam, true, getModifiers())
	case windows.WM_CLOSE:
		// Hide before DefWindowProc destroys the HWND. Win7 DWM can retain the
		// last surface of a blended AnimateWindow close transition.
		windows.ShowWindow(w.hwnd, windows.SW_HIDE)
	case windows.WM_DESTROY:
		w.ProcessEvent(Win32ViewEvent{})
		w.ProcessEvent(DestroyEvent{})
		if w.hdc != 0 {
			windows.ReleaseDC(w.hdc)
			w.hdc = 0
		}
		w.invMu.Lock()
		// The system destroys the HWND for us.
		w.hwnd = 0
		w.invMu.Unlock()
		windows.PostQuitMessage(0)
	case windows.WM_NCCALCSIZE:
		if w.config.Decorated {
			// Let Windows handle decorations.
			break
		}
		// Use the full window as the client area; the system styles stay intact.
		if wParam != 1 || w.config.Mode == Fullscreen {
			return 0
		}
		// WM_NCCALCSIZE precedes WM_SIZE. The cached Gio mode can still be
		// Maximized during restore, so use the native style for this transition.
		maximized := windows.GetWindowLong(w.hwnd, windows.GWL_STYLE)&windows.WS_MAXIMIZE != 0
		if !maximized {
			return 0
		}
		// Keep the client area on the monitor work area when maximized so the
		// drawn content neither overlaps the taskbar nor leaves a visible gap.
		szp := (*windows.NCCalcSizeParams)(unsafe.Pointer(lParam))
		mi := windows.GetMonitorInfo(w.hwnd)
		szp.Rgrc[0] = mi.WorkArea
		return 0
	case windows.WM_PAINT:
		w.draw(true)
	case windows.WM_SIZE:
		windowLogf("wm_size hwnd=%#x wparam=%d mode_before=%s rect_before=%s", w.hwnd, wParam, w.config.Mode, formatWindowRect(windows.GetWindowRect(w.hwnd)))
		switch wParam {
		case windows.SIZE_MINIMIZED:
			w.config.Mode = Minimized
		case windows.SIZE_MAXIMIZED:
			w.config.Mode = Maximized
		case windows.SIZE_RESTORED:
			if w.config.Mode != Fullscreen {
				w.config.Mode = Windowed
			}
		}
		w.update()
		if w.configured && w.sizing {
			// Draw from inside the native sizing loop. Waiting for the outer
			// GetMessage loop leaves the D3D surface stale for several seconds.
			w.drawResizeFrame(false)
		}
		windowLogf("wm_size.done hwnd=%#x mode_after=%s client=%dx%d rect_after=%s", w.hwnd, w.config.Mode, w.config.Size.X, w.config.Size.Y, formatWindowRect(windows.GetWindowRect(w.hwnd)))
	case windows.WM_GETMINMAXINFO:
		mm := (*windows.MinMaxInfo)(unsafe.Pointer(lParam))
		var bw, bh int32
		if w.config.Decorated {
			r := windows.GetWindowRect(w.hwnd)
			cr := windows.GetClientRect(w.hwnd)
			bw = r.Right - r.Left - (cr.Right - cr.Left)
			bh = r.Bottom - r.Top - (cr.Bottom - cr.Top)
		} else {
			// With custom decorations Windows may otherwise maximize the outer
			// window to the full monitor rectangle, including the taskbar. Keep
			// both the position and size inside the monitor work area so the
			// client surface and the taskbar never overlap.
			mi := windows.GetMonitorInfo(w.hwnd)
			mm.PtMaxPosition = windows.Point{
				X: mi.WorkArea.Left - mi.Monitor.Left,
				Y: mi.WorkArea.Top - mi.Monitor.Top,
			}
			mm.PtMaxSize = windows.Point{
				X: mi.WorkArea.Right - mi.WorkArea.Left,
				Y: mi.WorkArea.Bottom - mi.WorkArea.Top,
			}
		}
		if p := w.config.MinSize; p.X > 0 || p.Y > 0 {
			mm.PtMinTrackSize = windows.Point{
				X: int32(p.X) + bw,
				Y: int32(p.Y) + bh,
			}
		}
		if p := w.config.MaxSize; p.X > 0 || p.Y > 0 {
			mm.PtMaxTrackSize = windows.Point{
				X: int32(p.X) + bw,
				Y: int32(p.Y) + bh,
			}
		}
		return 0
	case windows.WM_SETCURSOR:
		w.cursorIn = (lParam & 0xffff) == windows.HTCLIENT
		if w.cursorIn {
			windows.SetCursor(w.cursor)
			return windows.TRUE
		}
	case _WM_WAKEUP:
		w.loop.Wakeup()
		w.loop.FlushEvents()
	case windows.WM_IME_STARTCOMPOSITION:
		w.imeCommitted = false
		w.imeComposing = true
		imc := windows.ImmGetContext(w.hwnd)
		if imc == 0 {
			return windows.TRUE
		}
		defer windows.ImmReleaseContext(w.hwnd, imc)
		w.positionIMECaret(imc)
	case windows.WM_IME_COMPOSITION:
		imc := windows.ImmGetContext(w.hwnd)
		if imc == 0 {
			return windows.TRUE
		}
		defer windows.ImmReleaseContext(w.hwnd, imc)
		// 锚点逐次组合重算：系统只在 WM_IME_STARTCOMPOSITION 里给一次位置，
		// 而微软拼音在一次会话内不再重发它，于是组合串一直停在会话开始时光标所在的
		// 那个点上，正文一增长它就原地不动（横向钉在行首、纵向落到框外）。
		w.positionIMECaret(imc)
		state := w.w.EditorState()
		rng := state.compose
		if rng.Start == -1 {
			rng = state.Selection.Range
		}
		if rng.Start > rng.End {
			rng.Start, rng.End = rng.End, rng.Start
		}
		var replacement string
		preedit := false
		switch {
		case lParam&windows.GCS_RESULTSTR != 0:
			w.imeCommitted = true
			// 候选已确定，后续按键不再属于组合会话。
			w.imeComposing = false
			replacement = windows.ImmGetCompositionString(imc, windows.GCS_RESULTSTR)
		case lParam&windows.GCS_COMPSTR != 0:
			w.imeComposing = true
			preedit = true
			replacement = windows.ImmGetCompositionString(imc, windows.GCS_COMPSTR)
		}
		if preedit && !w.imeBuffered {
			// 预编辑串（拼音字母本身）只对有缓冲的编辑器有意义：编辑器用后一次
			// 预览整体替换前一次，只有最终候选会沉淀成正文。终端这类原始输入目标
			// 把每个 EditEvent 都当成新字符转发，远端逐次回显「d」「de」之后才是
			// 「的」，命令行里留下残字。这里只维持组合会话状态（抑制裸按键、
			// 保留取消路径），不写编辑缓冲，等 GCS_RESULTSTR 一次性提交。
			return windows.TRUE
		}
		end := rng.Start + utf8.RuneCountInString(replacement)
		w.w.EditorReplace(rng, replacement)
		state = w.w.EditorState()
		comp := key.Range{
			Start: rng.Start,
			End:   end,
		}
		if lParam&windows.GCS_DELTASTART != 0 {
			start := windows.ImmGetCompositionValue(imc, windows.GCS_DELTASTART)
			comp.Start = state.RunesIndex(state.UTF16Index(comp.Start) + start)
		}
		w.w.SetComposingRegion(comp)
		pos := end
		if lParam&windows.GCS_CURSORPOS != 0 {
			rel := windows.ImmGetCompositionValue(imc, windows.GCS_CURSORPOS)
			pos = state.RunesIndex(state.UTF16Index(rng.Start) + rel)
		}
		w.w.SetEditorSelection(key.Range{Start: pos, End: pos})
		return windows.TRUE
	case windows.WM_IME_ENDCOMPOSITION:
		w.imeComposing = false
		if !w.imeCommitted {
			// 组合被取消或中断（如 Shift 切换中英文模式且 IME 未发送
			// 清除消息）：通知 IME 关闭组合窗口，并清除编辑缓冲中残留
			// 的组合文本，避免候选窗残留。
			w.cancelIMEComposition()
		} else {
			w.imeCommitted = false
			w.w.SetComposingRegion(key.Range{Start: -1, End: -1})
		}
		return windows.TRUE
	}

	return windows.DefWindowProc(hwnd, msg, wParam, lParam)
}

// drawResizeFrame submits a synchronized frame while Windows is inside its
// modal move/resize loop. Gio's normal invalidation wakeup cannot reliably
// reach the outer loop until that modal loop exits, so WM_SIZE must drive the
// frame submission directly. The throttle prevents a flood of D3D presents
// when Windows reports more geometry updates than the display can show.
func (w *window) drawResizeFrame(force bool) {
	if w.config.Size.X <= 0 || w.config.Size.Y <= 0 {
		return
	}
	if !force && !w.resizeDrawAt.IsZero() && time.Since(w.resizeDrawAt) < 16*time.Millisecond {
		return
	}
	w.resizeDrawAt = time.Now()
	w.draw(true)
}

func getModifiers() key.Modifiers {
	var kmods key.Modifiers
	if windows.GetKeyState(windows.VK_LWIN)&0x1000 != 0 || windows.GetKeyState(windows.VK_RWIN)&0x1000 != 0 {
		kmods |= key.ModSuper
	}
	if windows.GetKeyState(windows.VK_MENU)&0x1000 != 0 {
		kmods |= key.ModAlt
	}
	if windows.GetKeyState(windows.VK_CONTROL)&0x1000 != 0 {
		kmods |= key.ModCtrl
	}
	if windows.GetKeyState(windows.VK_SHIFT)&0x1000 != 0 {
		kmods |= key.ModShift
	}
	return kmods
}

// hitTest returns the non-client area hit by the point, needed to
// process WM_NCHITTEST.
func (w *window) hitTest(x, y int) uintptr {
	if w.config.Mode == Fullscreen {
		return windows.HTCLIENT
	}
	if w.config.Mode != Windowed {
		// A maximized custom-decorated window cannot be resized, but its
		// title-bar move region must remain a caption so Windows can process
		// the standard double-click restore gesture.
		if w.config.Mode == Maximized {
			p := f32.Pt(float32(x), float32(y))
			if a, ok := w.w.ActionAt(p); ok && a == system.ActionMove {
				return windows.HTCAPTION
			}
		}
		// Only windowed mode should allow resizing.
		return windows.HTCLIENT
	}
	// Check for resize handle before system actions; otherwise it can be impossible to
	// resize a custom-decorations window when the system move area is flush with the
	// edge of the window.
	top := y <= w.borderSize.Y
	bottom := y >= w.config.Size.Y-w.borderSize.Y
	left := x <= w.borderSize.X
	right := x >= w.config.Size.X-w.borderSize.X
	switch {
	case top && left:
		return windows.HTTOPLEFT
	case top && right:
		return windows.HTTOPRIGHT
	case bottom && left:
		return windows.HTBOTTOMLEFT
	case bottom && right:
		return windows.HTBOTTOMRIGHT
	case top:
		return windows.HTTOP
	case bottom:
		return windows.HTBOTTOM
	case left:
		return windows.HTLEFT
	case right:
		return windows.HTRIGHT
	}
	p := f32.Pt(float32(x), float32(y))
	if a, ok := w.w.ActionAt(p); ok && a == system.ActionMove {
		return windows.HTCAPTION
	}
	return windows.HTCLIENT
}

func (w *window) pointerButton(btn pointer.Buttons, press bool, lParam uintptr, kmods key.Modifiers) {
	if !w.config.Focused {
		windows.SetFocus(w.hwnd)
	}

	var kind pointer.Kind
	if press {
		kind = pointer.Press
		if w.pointerBtns == 0 {
			windows.SetCapture(w.hwnd)
		}
		w.pointerBtns |= btn
	} else {
		kind = pointer.Release
		w.pointerBtns &^= btn
		if w.pointerBtns == 0 {
			windows.ReleaseCapture()
		}
	}
	x, y := coordsFromlParam(lParam)
	p := f32.Point{X: float32(x), Y: float32(y)}
	w.ProcessEvent(pointer.Event{
		Kind:      kind,
		Source:    pointer.Mouse,
		Position:  p,
		Buttons:   w.pointerBtns,
		Time:      windows.GetMessageTime(),
		Modifiers: kmods,
	})
}

func coordsFromlParam(lParam uintptr) (int, int) {
	x := int(int16(lParam & 0xffff))
	y := int(int16((lParam >> 16) & 0xffff))
	return x, y
}

func (w *window) scrollEvent(wParam, lParam uintptr, horizontal bool, kmods key.Modifiers) {
	x, y := coordsFromlParam(lParam)
	// The WM_MOUSEWHEEL coordinates are in screen coordinates, in contrast
	// to other mouse events.
	np := windows.Point{X: int32(x), Y: int32(y)}
	windows.ScreenToClient(w.hwnd, &np)
	p := f32.Point{X: float32(np.X), Y: float32(np.Y)}
	dist := float32(int16(wParam >> 16))
	var sp f32.Point
	if horizontal {
		sp.X = dist
	} else {
		// support horizontal scroll (shift + mousewheel)
		if kmods == key.ModShift {
			sp.X = -dist
		} else {
			sp.Y = -dist
		}
	}
	w.ProcessEvent(pointer.Event{
		Kind:      pointer.Scroll,
		Source:    pointer.Mouse,
		Position:  p,
		Buttons:   w.pointerBtns,
		Scroll:    sp,
		Modifiers: kmods,
		Time:      windows.GetMessageTime(),
	})
}

// Adapted from https://blogs.msdn.microsoft.com/oldnewthing/20060126-00/?p=32513/
func (w *window) runLoop() {
	msg := new(windows.Msg)
loop:
	for {
		// Render continuously while Gio has scheduled animation frames; otherwise
		// block in GetMessage until the next event wakes the loop.
		anim := w.animating
		if anim && !windows.PeekMessage(msg, 0, 0, 0, windows.PM_NOREMOVE) {
			w.draw(false)
			continue
		}
		switch ret := windows.GetMessage(msg, 0, 0, 0); ret {
		case -1:
			panic(errors.New("GetMessage failed"))
		case 0:
			// WM_QUIT received.
			break loop
		}
		windows.TranslateMessage(msg)
		windows.DispatchMessage(msg)
	}
}

// positionIMECaret 把系统自绘的预编辑串钉在光标所在的那一行内，把候选窗挂在
// 这一行下方。
//
// ImmSetCompositionWindow 的锚点是 IME 那行字的左上角，Gio 原本传的是光标底边
// （Pos+Descent），于是 28dp 定高的输入框里拼音整串落到框外、压上下一个标签：
// 框内看不见自己正在拼什么，组合被打断后框外还悬着半截残字。改传光标顶边
// （Pos-Ascent）后系统那行字与正文落在同一条基线带上。候选窗相反——它是从锚点
// 向下展开的列表，仍要挂在光标底边，否则会盖住正在输入的这行。
func (w *window) positionIMECaret(imc syscall.Handle) {
	sel := w.w.EditorState().Selection
	top := sel.Transform.Transform(sel.Caret.Pos.Add(f32.Pt(0, -sel.Caret.Ascent)))
	bottom := sel.Transform.Transform(sel.Caret.Pos.Add(f32.Pt(0, sel.Caret.Descent)))
	windows.ImmSetCompositionWindow(imc, int(top.X+.5), int(top.Y+.5))
	windows.ImmSetCandidateWindow(imc, int(bottom.X+.5), int(bottom.Y+.5))
}

// cancelIMEComposition 通知 IME 取消进行中的组合串并关闭候选窗，同时
// 清除编辑缓冲中残留的组合文本。用于组合态被外部中断（如 Shift 切换
// 中英文模式）时清理候选窗/组合窗残留。
func (w *window) cancelIMEComposition() {
	w.imeComposing = false
	w.imeCommitted = false
	// 无论组合区是否仍活跃，都显式要求 IME 取消组合串并关闭候选窗：
	// 部分 IME 在组合会话被中断后不会自行收起候选窗。
	if imc := windows.ImmGetContext(w.hwnd); imc != 0 {
		windows.ImmNotifyIME(imc, windows.NI_COMPOSITIONSTR, windows.CPS_CANCEL, 0)
		windows.ImmNotifyIME(imc, windows.NI_CLOSECANDIDATE, 0, 0)
		windows.ImmReleaseContext(w.hwnd, imc)
	}
	compose := w.w.EditorState().compose
	if compose.Start == -1 {
		return
	}
	if compose.Start > compose.End {
		compose.Start, compose.End = compose.End, compose.Start
	}
	w.w.EditorReplace(compose, "")
	w.w.SetComposingRegion(key.Range{Start: -1, End: -1})
}

func (w *window) EditorStateChanged(old, new editorState) {
	selectionMoved := old.Selection.Range != new.Selection.Range || old.Snippet != new.Snippet
	if selectionMoved && !w.imeComposing && new.compose.Start != -1 {
		// 上层挪动了光标，而组合会话已经结束、组合串却仍留在缓冲里：仅发
		// CPS_CANCEL 收不回它，拼音会沉淀成正文。这里回滚组合区。
		// 组合仍在进行时不走这条路，避免把正常的逐字组合打断。
		w.cancelIMEComposition()
		return
	}
	imc := windows.ImmGetContext(w.hwnd)
	if imc == 0 {
		return
	}
	defer windows.ImmReleaseContext(w.hwnd, imc)
	if selectionMoved {
		windows.ImmNotifyIME(imc, windows.NI_COMPOSITIONSTR, windows.CPS_CANCEL, 0)
	}
}

func (w *window) SetAnimating(anim bool) {
	w.animating = anim
}

func (w *window) ProcessEvent(e event.Event) {
	w.w.ProcessEvent(e)
	w.loop.FlushEvents()
}

func (w *window) Event() event.Event {
	return w.loop.Event()
}

func (w *window) Invalidate() {
	w.loop.Invalidate()
}

func (w *window) Run(f func()) {
	w.loop.Run(f)
}

func (w *window) Frame(frame *op.Ops) {
	w.loop.Frame(frame)
}

func (w *window) wakeup() {
	w.invMu.Lock()
	defer w.invMu.Unlock()
	if w.hwnd == 0 {
		w.loop.Wakeup()
		w.loop.FlushEvents()
		return
	}
	if err := windows.PostMessage(w.hwnd, _WM_WAKEUP, 0, 0); err != nil {
		panic(err)
	}
}

func (w *window) draw(sync bool) {
	if w.config.Size.X == 0 || w.config.Size.Y == 0 {
		return
	}
	dpi := windows.GetWindowDPI(w.hwnd)
	cfg := configForDPI(dpi)
	w.ProcessEvent(frameEvent{
		FrameEvent: FrameEvent{
			Now:    time.Now(),
			Size:   w.config.Size,
			Metric: cfg,
		},
		Sync: sync,
	})
}

func (w *window) NewContext() (context, error) {
	started := time.Now()
	if w.frameLog {
		windowLogf("gpu.context.begin hwnd=%#x", w.hwnd)
	}
	sort.Slice(drivers, func(i, j int) bool {
		return drivers[i].priority < drivers[j].priority
	})
	var errs []string
	for _, b := range drivers {
		ctx, err := b.initializer(w)
		if err == nil {
			if w.frameLog {
				windowLogf("gpu.context.done hwnd=%#x driver_priority=%d elapsed_ms=%d", w.hwnd, b.priority, time.Since(started).Milliseconds())
			}
			return ctx, nil
		}
		if w.frameLog {
			windowLogf("gpu.context.driver_failed hwnd=%#x driver_priority=%d elapsed_ms=%d error=%v", w.hwnd, b.priority, time.Since(started).Milliseconds(), err)
		}
		errs = append(errs, err.Error())
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("NewContext: failed to create a GPU device, tried: %s", strings.Join(errs, ", "))
	}
	return nil, errors.New("NewContext: no available GPU drivers")
}

func (w *window) ReadClipboard() {
	w.readClipboard()
}

func (w *window) readClipboard() error {
	if err := windows.OpenClipboard(w.hwnd); err != nil {
		return err
	}
	defer windows.CloseClipboard()
	mem, err := windows.GetClipboardData(windows.CF_UNICODETEXT)
	if err != nil {
		return err
	}
	ptr, err := windows.GlobalLock(mem)
	if err != nil {
		return err
	}
	defer windows.GlobalUnlock(mem)
	content := gowindows.UTF16PtrToString((*uint16)(unsafe.Pointer(ptr)))
	w.ProcessEvent(transfer.DataEvent{
		Type: "application/text",
		Open: func() io.ReadCloser {
			return io.NopCloser(strings.NewReader(content))
		},
	})
	return nil
}

func (w *window) Configure(options []Option) {
	dpi := windows.GetSystemDPI()
	metric := configForDPI(dpi)
	previous := w.config
	previousMode := w.config.Mode
	w.config.apply(metric, options)
	requested := w.config
	if previous.Title != requested.Title {
		windows.SetWindowText(w.hwnd, requested.Title)
	}
	windowLogf("configure.request hwnd=%#x previous=%s requested=%s configured=%t rect=%s", w.hwnd, previousMode, w.config.Mode, w.configured, formatWindowRect(windows.GetWindowRect(w.hwnd)))

	if command := windowModeCommand(previous, requested, w.shown); command != 0 {
		// WM_SIZE will publish the actual mode. In particular, restoring a
		// minimized maximized window must preserve Windows' restore-to-max flag.
		w.config.Mode = previous.Mode
		windows.SendMessage(w.hwnd, windows.WM_SYSCOMMAND, command, 0)
		w.update()
		w.Invalidate()
		windowLogf("configure.native hwnd=%#x command=%#x mode=%s rect=%s", w.hwnd, command, w.config.Mode, formatWindowRect(windows.GetWindowRect(w.hwnd)))
		return
	}

	style := windows.GetWindowLong(w.hwnd, windows.GWL_STYLE)
	oldStyle := style
	var showMode int32
	var x, y, width, height int32
	swpStyle := uintptr(windows.SWP_NOZORDER)
	style &^= windowStyle(Windowed)
	style |= windowStyle(requested.Mode)
	switch w.config.Mode {
	case Minimized:
		swpStyle |= windows.SWP_NOMOVE | windows.SWP_NOSIZE
		showMode = windows.SW_MINIMIZE

	case Maximized:
		swpStyle |= windows.SWP_NOMOVE | windows.SWP_NOSIZE
		showMode = windows.SW_SHOWMAXIMIZED

	case Windowed:
		showMode = windows.SW_SHOWNORMAL
		if previousMode == Maximized || previousMode == Minimized {
			showMode = windows.SW_RESTORE
			if previous.Size == requested.Size {
				swpStyle |= windows.SWP_NOMOVE | windows.SWP_NOSIZE
			}
		}
		// Get target for client area size.
		width = int32(w.config.Size.X)
		height = int32(w.config.Size.Y)
		// Get the current window size and position.
		wr := windows.GetWindowRect(w.hwnd)
		x = wr.Left
		y = wr.Top
		if w.config.Decorated {
			// Compute client size and position. Note that the client size is
			// equal to the window size when we are in control of decorations.
			r := windows.Rect{
				Right:  width,
				Bottom: height,
			}
			windows.AdjustWindowRectEx(&r, uint32(style), 0, dwExStyle)
			width = r.Right - r.Left
			height = r.Bottom - r.Top
		}
		if !w.config.Decorated {
			// Enable drop shadows when we draw decorations.
			windows.DwmExtendFrameIntoClientArea(w.hwnd, windows.Margins{-1, -1, -1, -1})
		}

	case Fullscreen:
		swpStyle |= windows.SWP_NOMOVE | windows.SWP_NOSIZE
		mi := windows.GetMonitorInfo(w.hwnd)
		x, y = mi.Monitor.Left, mi.Monitor.Top
		width = mi.Monitor.Right - mi.Monitor.Left
		height = mi.Monitor.Bottom - mi.Monitor.Top
		showMode = windows.SW_SHOWMAXIMIZED
	}
	if style != oldStyle || previous.Decorated != requested.Decorated || !w.configured {
		swpStyle |= windows.SWP_FRAMECHANGED
	}
	if style != oldStyle {
		windows.SetWindowLong(w.hwnd, windows.GWL_STYLE, style)
	}
	windows.SetWindowPos(w.hwnd, 0, x, y, width, height, swpStyle)
	if !w.shown {
		// Keep the native window hidden until the first GPU frame has been
		// presented. Win7 can take a noticeable amount of time to initialize
		// D3D11 and showing the HWND earlier exposes a white surface.
		w.showMode = showMode
	} else {
		windows.ShowWindow(w.hwnd, showMode)
		windows.UpdateWindow(w.hwnd)
	}

	w.update()
	// A resize can invalidate the D3D surface before WM_PAINT is delivered.
	// Queue one Gio frame as well so a transient out-of-date surface cannot
	// leave the maximized window blank until the next user interaction.
	w.Invalidate()
	w.configured = true
	windowLogf("configure.complete hwnd=%#x mode=%s rect=%s client=%dx%d", w.hwnd, w.config.Mode, formatWindowRect(windows.GetWindowRect(w.hwnd)), w.config.Size.X, w.config.Size.Y)
}

func (w *window) WriteClipboard(mime string, s []byte) {
	w.writeClipboard(string(s))
}

func (w *window) writeClipboard(s string) error {
	if err := windows.OpenClipboard(w.hwnd); err != nil {
		return err
	}
	defer windows.CloseClipboard()
	if err := windows.EmptyClipboard(); err != nil {
		return err
	}
	u16, err := gowindows.UTF16FromString(s)
	if err != nil {
		return err
	}
	n := len(u16) * int(unsafe.Sizeof(u16[0]))
	mem, err := windows.GlobalAlloc(n)
	if err != nil {
		return err
	}
	ptr, err := windows.GlobalLock(mem)
	if err != nil {
		windows.GlobalFree(mem)
		return err
	}
	u16v := unsafe.Slice((*uint16)(ptr), len(u16))
	copy(u16v, u16)
	windows.GlobalUnlock(mem)
	if err := windows.SetClipboardData(windows.CF_UNICODETEXT, mem); err != nil {
		windows.GlobalFree(mem)
		return err
	}
	return nil
}

func (w *window) SetCursor(cursor pointer.Cursor) {
	c, err := loadCursor(cursor)
	if err != nil {
		c = resources.cursor
	}
	w.cursor = c
	if w.cursorIn {
		windows.SetCursor(w.cursor)
	}
}

// windowsCursor contains mapping from pointer.Cursor to an IDC.
var windowsCursor = [...]uint16{
	pointer.CursorDefault:                  windows.IDC_ARROW,
	pointer.CursorNone:                     0,
	pointer.CursorText:                     windows.IDC_IBEAM,
	pointer.CursorVerticalText:             windows.IDC_IBEAM,
	pointer.CursorPointer:                  windows.IDC_HAND,
	pointer.CursorCrosshair:                windows.IDC_CROSS,
	pointer.CursorAllScroll:                windows.IDC_SIZEALL,
	pointer.CursorColResize:                windows.IDC_SIZEWE,
	pointer.CursorRowResize:                windows.IDC_SIZENS,
	pointer.CursorGrab:                     windows.IDC_SIZEALL,
	pointer.CursorGrabbing:                 windows.IDC_SIZEALL,
	pointer.CursorNotAllowed:               windows.IDC_NO,
	pointer.CursorWait:                     windows.IDC_WAIT,
	pointer.CursorProgress:                 windows.IDC_APPSTARTING,
	pointer.CursorNorthWestResize:          windows.IDC_SIZENWSE,
	pointer.CursorNorthEastResize:          windows.IDC_SIZENESW,
	pointer.CursorSouthWestResize:          windows.IDC_SIZENESW,
	pointer.CursorSouthEastResize:          windows.IDC_SIZENWSE,
	pointer.CursorNorthSouthResize:         windows.IDC_SIZENS,
	pointer.CursorEastWestResize:           windows.IDC_SIZEWE,
	pointer.CursorWestResize:               windows.IDC_SIZEWE,
	pointer.CursorEastResize:               windows.IDC_SIZEWE,
	pointer.CursorNorthResize:              windows.IDC_SIZENS,
	pointer.CursorSouthResize:              windows.IDC_SIZENS,
	pointer.CursorNorthEastSouthWestResize: windows.IDC_SIZENESW,
	pointer.CursorNorthWestSouthEastResize: windows.IDC_SIZENWSE,
}

func loadCursor(cursor pointer.Cursor) (syscall.Handle, error) {
	switch cursor {
	case pointer.CursorDefault:
		return resources.cursor, nil
	case pointer.CursorNone:
		return 0, nil
	default:
		return windows.LoadCursor(windowsCursor[cursor])
	}
}

// ShowTextInput 在 Windows 上没有软键盘可开关，只用作「焦点目标是否持有
// 编辑缓冲」的探针：Window.updateState 每帧把 Router 报告的 TextInputState
// 转成这里（Open/Close），Editor 聚焦时为 true，供 IME 组合分支判断预编辑串
// 该不该写入编辑缓冲。
func (w *window) ShowTextInput(show bool) { w.imeBuffered = show }

func (w *window) SetInputHint(_ key.InputHint) {}

func (w *window) HDC() syscall.Handle {
	return w.hdc
}

func (w *window) HWND() (syscall.Handle, int, int) {
	return w.hwnd, w.config.Size.X, w.config.Size.Y
}

func (w *window) Perform(acts system.Action) {
	walkActions(acts, func(a system.Action) {
		switch a {
		case system.ActionCenter:
			if w.config.Mode != Windowed {
				break
			}
			r := windows.GetWindowRect(w.hwnd)
			dx := r.Right - r.Left
			dy := r.Bottom - r.Top
			// Calculate center position on current monitor.
			mi := windows.GetMonitorInfo(w.hwnd).Monitor
			x := (mi.Right - mi.Left - dx) / 2
			y := (mi.Bottom - mi.Top - dy) / 2
			windows.SetWindowPos(w.hwnd, 0, x, y, dx, dy, windows.SWP_NOZORDER|windows.SWP_FRAMECHANGED)
		case system.ActionRaise:
			w.raise()
		case system.ActionClose:
			windowLogf("action.close hwnd=%#x mode=%s rect=%s", w.hwnd, w.config.Mode, formatWindowRect(windows.GetWindowRect(w.hwnd)))
			windows.ShowWindow(w.hwnd, windows.SW_HIDE)
			windows.PostMessage(w.hwnd, windows.WM_CLOSE, 0, 0)
		}
	})
}

func (w *window) raise() {
	windows.SetForegroundWindow(w.hwnd)
	windows.SetWindowPos(w.hwnd, windows.HWND_TOPMOST, 0, 0, 0, 0,
		windows.SWP_NOMOVE|windows.SWP_NOSIZE|windows.SWP_SHOWWINDOW)
}

func convertKeyCode(code uintptr) (key.Name, bool) {
	if '0' <= code && code <= '9' || 'A' <= code && code <= 'Z' {
		return key.Name(rune(code)), true
	}
	var r key.Name

	switch code {
	case windows.VK_ESCAPE:
		r = key.NameEscape
	case windows.VK_LEFT:
		r = key.NameLeftArrow
	case windows.VK_RIGHT:
		r = key.NameRightArrow
	case windows.VK_RETURN:
		r = key.NameReturn
	case windows.VK_UP:
		r = key.NameUpArrow
	case windows.VK_DOWN:
		r = key.NameDownArrow
	case windows.VK_HOME:
		r = key.NameHome
	case windows.VK_END:
		r = key.NameEnd
	case windows.VK_BACK:
		r = key.NameDeleteBackward
	case windows.VK_DELETE:
		r = key.NameDeleteForward
	case windows.VK_PRIOR:
		r = key.NamePageUp
	case windows.VK_NEXT:
		r = key.NamePageDown
	case windows.VK_F1:
		r = key.NameF1
	case windows.VK_F2:
		r = key.NameF2
	case windows.VK_F3:
		r = key.NameF3
	case windows.VK_F4:
		r = key.NameF4
	case windows.VK_F5:
		r = key.NameF5
	case windows.VK_F6:
		r = key.NameF6
	case windows.VK_F7:
		r = key.NameF7
	case windows.VK_F8:
		r = key.NameF8
	case windows.VK_F9:
		r = key.NameF9
	case windows.VK_F10:
		r = key.NameF10
	case windows.VK_F11:
		r = key.NameF11
	case windows.VK_F12:
		r = key.NameF12
	case windows.VK_TAB:
		r = key.NameTab
	case windows.VK_SPACE:
		r = key.NameSpace
	case windows.VK_OEM_1:
		r = ";"
	case windows.VK_OEM_PLUS:
		r = "+"
	case windows.VK_OEM_COMMA:
		r = ","
	case windows.VK_OEM_MINUS:
		r = "-"
	case windows.VK_OEM_PERIOD:
		r = "."
	case windows.VK_OEM_2:
		r = "/"
	case windows.VK_OEM_3:
		r = "`"
	case windows.VK_OEM_4:
		r = "["
	case windows.VK_OEM_5, windows.VK_OEM_102:
		r = "\\"
	case windows.VK_OEM_6:
		r = "]"
	case windows.VK_OEM_7:
		r = "'"
	case windows.VK_CONTROL:
		r = key.NameCtrl
	case windows.VK_SHIFT:
		r = key.NameShift
	case windows.VK_MENU:
		r = key.NameAlt
	case windows.VK_LWIN, windows.VK_RWIN:
		r = key.NameSuper
	default:
		return "", false
	}
	return r, true
}

func configForDPI(dpi int) unit.Metric {
	const inchPrDp = 1.0 / 96.0
	ppdp := float32(dpi) * inchPrDp
	return unit.Metric{
		PxPerDp: ppdp,
		PxPerSp: ppdp,
	}
}

func (Win32ViewEvent) implementsViewEvent() {}
func (Win32ViewEvent) ImplementsEvent()     {}
