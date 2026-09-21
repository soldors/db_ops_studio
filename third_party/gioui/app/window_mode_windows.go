// SPDX-License-Identifier: Unlicense OR MIT

package app

import "gioui.org/app/internal/windows"

// Custom captions retain WS_CAPTION so Windows can animate and restore the
// window normally. WM_NCCALCSIZE removes the visible system frame, not its style.
func windowStyle(mode WindowMode) uintptr {
	if mode == Fullscreen {
		return 0
	}
	return windows.WS_OVERLAPPEDWINDOW
}

// Mode-only transitions must not resize the HWND before the system command.
// Doing so replaces the source rectangle used by DWM and the restore placement.
func windowModeCommand(previous, next Config, shown bool) uintptr {
	if !shown || previous.Mode == next.Mode ||
		previous.Mode == Fullscreen || next.Mode == Fullscreen ||
		previous.Size != next.Size || previous.Decorated != next.Decorated {
		return 0
	}
	switch next.Mode {
	case Minimized:
		return windows.SC_MINIMIZE
	case Maximized:
		return windows.SC_MAXIMIZE
	case Windowed:
		return windows.SC_RESTORE
	}
	return 0
}
