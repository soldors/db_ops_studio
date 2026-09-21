package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// This opt-in test operates only on the executable it starts, never an existing
// user window. It requires an interactive Windows desktop with a working GPU.
func TestNativeWindowTransitions(t *testing.T) {
	exe := os.Getenv("DBOPS_WINDOW_TEST_EXE")
	if exe == "" {
		t.Skip("set DBOPS_WINDOW_TEST_EXE to run the interactive Windows smoke test")
	}
	exe, err := filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	user32 := windows.NewLazySystemDLL("user32.dll")
	user32.NewProc("SetProcessDPIAware").Call()
	post := user32.NewProc("PostMessageW")
	getStyle := user32.NewProc("GetWindowLongW")
	getRect := user32.NewProc("GetWindowRect")
	getClientRect := user32.NewProc("GetClientRect")
	animation := struct {
		Size    uint32
		Enabled int32
	}{Size: 8}
	if ok, _, _ := user32.NewProc("SystemParametersInfoW").Call(
		0x0048, uintptr(animation.Size), uintptr(unsafe.Pointer(&animation)), 0,
	); ok != 0 {
		t.Logf("system minimize/restore animations enabled: %t", animation.Enabled != 0)
	}
	var hwnd windows.HWND
	proc := exec.Command(exe)
	proc.Env = append(os.Environ(), "APPDATA="+t.TempDir())
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- proc.Wait() }()
	t.Cleanup(func() {
		if hwnd != 0 {
			post.Call(uintptr(hwnd), 0x0010, 0, 0) // WM_CLOSE
		}
		select {
		case <-done:
		case <-time.After(8 * time.Second):
			_ = proc.Process.Kill()
			<-done
			t.Error("test application did not exit after WM_CLOSE")
		}
	})

	wait := func(label string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			if ready() {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("timed out: %s", label)
	}
	callback := windows.NewCallback(func(candidate windows.HWND, _ uintptr) uintptr {
		var pid uint32
		_, _ = windows.GetWindowThreadProcessId(candidate, &pid)
		if pid == uint32(proc.Process.Pid) && windows.IsWindowVisible(candidate) {
			hwnd = candidate
			return 0
		}
		return 1
	})
	wait("first visible window", func() bool {
		_ = windows.EnumWindows(callback, nil)
		return hwnd != 0
	})
	rect := func(client bool) windows.Rect {
		t.Helper()
		var r windows.Rect
		fn := getRect
		if client {
			fn = getClientRect
		}
		ok, _, err := fn.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&r)))
		if ok == 0 {
			t.Fatal(err)
		}
		return r
	}
	style := func() uintptr {
		value, _, _ := getStyle.Call(uintptr(hwnd), ^uintptr(15)) // GWL_STYLE=-16
		return value
	}
	send := func(msg uint32, wp, lp uintptr) {
		t.Helper()
		ok, _, err := post.Call(uintptr(hwnd), uintptr(msg), wp, lp)
		if ok == 0 {
			t.Fatal(err)
		}
	}
	const (
		wsCaption  = 0x00c00000
		wsMaximize = 0x01000000
		wsIconic   = 0x20000000
		required   = wsCaption | 0x00040000 | 0x00080000 | 0x00030000
	)
	if got := style(); got&required != required {
		t.Fatalf("window style %#x is missing the native animation styles %#x", got, required)
	}
	normal := rect(false)
	client := rect(true)
	if normal.Right-normal.Left != client.Right || normal.Bottom-normal.Top != client.Bottom {
		t.Fatalf("custom window exposes a native frame: outer=%v client=%v", normal, client)
	}
	scale := float64(client.Right) / 1180 // isolated preferences use a 1180dp window
	clickControl := func(fromRight float64) {
		t.Helper()
		cr := rect(true)
		x := int(cr.Right) - int(fromRight*scale)
		y := int(18 * scale)
		position := uintptr(uint32(uint16(y))<<16 | uint32(uint16(x)))
		send(0x0200, 0, position) // WM_MOUSEMOVE
		send(0x0201, 1, position) // WM_LBUTTONDOWN
		send(0x0202, 0, position) // WM_LBUTTONUP
	}
	mode := func(maximized, minimized bool) bool {
		s := style()
		return (s&wsMaximize != 0) == maximized && (s&wsIconic != 0) == minimized
	}
	waitRestored := func(label string) {
		t.Helper()
		wait(label, func() bool {
			return mode(false, false) && rect(false) == normal
		})
		if got := rect(true); got != client {
			t.Fatalf("restored client area changed: %v -> %v", client, got)
		}
	}
	// The HWND is shown after the initial frame. Give Gio time to process
	// the focus event before posting button events.
	time.Sleep(300 * time.Millisecond)

	for i := 0; i < 2; i++ {
		clickControl(66)
		wait("maximize button", func() bool { return mode(true, false) })
		time.Sleep(300 * time.Millisecond)
		clickControl(66)
		waitRestored("restore button preserves normal rectangle")
		time.Sleep(300 * time.Millisecond)
	}
	clickControl(110)
	wait("minimize button", func() bool { return style()&wsIconic != 0 })
	send(0x0112, 0xf120, 0) // WM_SYSCOMMAND / SC_RESTORE (taskbar restore)
	waitRestored("restore from minimized")
	time.Sleep(300 * time.Millisecond)

	clickControl(66)
	wait("maximize before minimizing", func() bool { return mode(true, false) })
	time.Sleep(300 * time.Millisecond)
	clickControl(110)
	wait("minimize from maximized", func() bool { return style()&wsIconic != 0 })
	send(0x0112, 0xf120, 0)
	wait("taskbar restore preserves maximized state", func() bool { return mode(true, false) })
	time.Sleep(300 * time.Millisecond)
	clickControl(66)
	waitRestored("normal rectangle survives maximize/minimize/restore")

	send(0x00a3, 2, 0) // WM_NCLBUTTONDBLCLK / HTCAPTION
	wait("caption double-click maximizes", func() bool { return mode(true, false) })
	send(0x00a3, 2, 0)
	waitRestored("caption double-click restores")
	t.Log("native styles, title-bar controls, taskbar restore, and caption double-click passed")
}
