package diagnostics

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// buildTag 记录交付构建标记，由 cmd/studio 在启动时注入，
// 用于在诊断日志头部标明日志来自哪个产物。
var buildTag string

// SetBuildTag sets the delivery build tag stamped into diagnostic session headers.
func SetBuildTag(tag string) {
	buildTag = tag
}

var editorLogger struct {
	sync.Once
	logger *log.Logger
	file   *os.File
	path   string
}

// EditorLogPath returns the path used by the SQL editor geometry diagnostic log.
// The logger is initialized lazily so startup does not create files when the
// SQL query module is never opened.
func EditorLogPath() string {
	initEditorLogger()
	return editorLogger.path
}

// Editorf writes a timestamped diagnostic line for SQL editor geometry
// (line-number gutter alignment, caret coordinates, pitch estimation).
// It intentionally accepts formatted text to keep the hot UI path allocation-
// light and easy to inspect manually.
func Editorf(format string, args ...any) {
	initEditorLogger()
	editorLogger.logger.Printf(format, args...)
}

func initEditorLogger() {
	editorLogger.Do(func() {
		path := filepath.Join(os.TempDir(), "DBOpsStudio2026", "editor-geometry.log")
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			path = filepath.Join(dir, "DBOpsStudio2026", "editor-geometry.log")
		}
		editorLogger.path = path
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			editorLogger.logger = log.New(io.Discard, "", 0)
			return
		}
		editorLogger.file = file
		editorLogger.logger = log.New(file, "", log.LstdFlags|log.Lmicroseconds)
		editorLogger.logger.Printf("--- editor geometry session %s [build %s] ---", time.Now().Format(time.RFC3339Nano), buildTag)
	})
}

// CloseEditorLogger releases the editor geometry log handle. It is intended for
// tests or an orderly application shutdown so the file is not left locked.
func CloseEditorLogger() {
	if editorLogger.file != nil {
		_ = editorLogger.file.Close()
	}
}
