package app

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gioui.org/app/internal/windows"
)

var windowLogger struct {
	sync.Once
	logger *log.Logger
	file   *os.File
	path   string
}

func initWindowLogger() {
	windowLogger.Do(func() {
		path := filepath.Join(os.TempDir(), "DBOpsStudio2026", "window.log")
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			path = filepath.Join(dir, "DBOpsStudio2026", "window.log")
		}
		windowLogger.path = path
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			windowLogger.logger = log.New(io.Discard, "", 0)
			return
		}
		windowLogger.file = file
		windowLogger.logger = log.New(file, "", log.LstdFlags|log.Lmicroseconds)
		windowLogger.logger.Printf("--- window session %s ---", time.Now().Format(time.RFC3339Nano))
	})
}

func windowLogf(format string, args ...any) {
	initWindowLogger()
	windowLogger.logger.Printf(format, args...)
}

func formatWindowRect(r windows.Rect) string {
	return fmt.Sprintf("(%d,%d)-(%d,%d)[%dx%d]", r.Left, r.Top, r.Right, r.Bottom, r.Right-r.Left, r.Bottom-r.Top)
}
