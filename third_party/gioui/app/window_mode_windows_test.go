// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"image"
	"testing"

	"gioui.org/app/internal/windows"
	"gioui.org/unit"
)

func TestCustomWindowRetainsNativeAnimationStyles(t *testing.T) {
	const required = windows.WS_CAPTION | windows.WS_THICKFRAME |
		windows.WS_SYSMENU | windows.WS_MINIMIZEBOX | windows.WS_MAXIMIZEBOX
	for _, mode := range []WindowMode{Windowed, Maximized, Minimized} {
		if style := windowStyle(mode); style&required != required {
			t.Errorf("%s: style %#x omits native frame capabilities", mode, style)
		}
	}
	if style := windowStyle(Fullscreen); style != 0 {
		t.Errorf("fullscreen style = %#x, want no system frame", style)
	}
}

func TestWindowModeCommand(t *testing.T) {
	for _, decorated := range []bool{false, true} {
		for _, tc := range []struct {
			from, to WindowMode
			want     uintptr
		}{
			{Windowed, Maximized, windows.SC_MAXIMIZE},
			{Windowed, Minimized, windows.SC_MINIMIZE},
			{Maximized, Windowed, windows.SC_RESTORE},
			{Maximized, Minimized, windows.SC_MINIMIZE},
			{Minimized, Windowed, windows.SC_RESTORE},
			{Minimized, Maximized, windows.SC_MAXIMIZE},
			{Windowed, Windowed, 0},
			{Maximized, Maximized, 0},
			{Windowed, Fullscreen, 0},
			{Fullscreen, Windowed, 0},
		} {
			before := Config{Mode: tc.from, Decorated: decorated, Size: image.Pt(1180, 760)}
			after := before
			after.Mode = tc.to
			got := windowModeCommand(before, after, true)
			if got != tc.want {
				t.Errorf("decorated=%t %s -> %s: %#x, want %#x", decorated, tc.from, tc.to, got, tc.want)
			}
			if got := windowModeCommand(before, after, false); got != 0 {
				t.Errorf("hidden window must wait for first frame, got command %#x", got)
			}
		}
	}
}

func TestWindowModeCommandKeepsExplicitConfiguration(t *testing.T) {
	before := Config{Mode: Maximized, Size: image.Pt(1920, 1040)}
	for _, option := range []Option{Size(1180, 760), Decorated(true)} {
		after := before
		after.Mode = Windowed
		after.apply(unit.Metric{PxPerDp: 1, PxPerSp: 1}, []Option{option})
		if got := windowModeCommand(before, after, true); got != 0 {
			t.Errorf("explicit size/frame change must not be discarded, got %#x", got)
		}
	}
	after := before
	after.Title = "New title"
	if got := windowModeCommand(before, after, true); got != 0 {
		t.Errorf("title change must not repeat a window transition, got %#x", got)
	}
}
