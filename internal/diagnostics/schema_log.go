package diagnostics

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var schemaLogger struct {
	sync.Once
	logger *log.Logger
	file   *os.File
	path   string
}

// SchemaLogPath returns the path used by the object browser diagnostic log.
// The logger is initialized lazily so startup does not create files when the
// SQL query module is never opened.
func SchemaLogPath() string {
	initSchemaLogger()
	return schemaLogger.path
}

// Schemaf writes a timestamped diagnostic line for schema-browser operations.
// It intentionally accepts formatted text instead of structured objects to
// keep the hot UI path allocation-light and easy to inspect manually.
func Schemaf(format string, args ...any) {
	initSchemaLogger()
	schemaLogger.logger.Printf(format, args...)
}

func initSchemaLogger() {
	schemaLogger.Do(func() {
		path := filepath.Join(os.TempDir(), "DBOpsStudio2026", "schema-browser.log")
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			path = filepath.Join(dir, "DBOpsStudio2026", "schema-browser.log")
		}
		schemaLogger.path = path
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			schemaLogger.logger = log.New(io.Discard, "", 0)
			return
		}
		schemaLogger.file = file
		schemaLogger.logger = log.New(file, "", log.LstdFlags|log.Lmicroseconds)
		schemaLogger.logger.Printf("--- schema browser session %s ---", time.Now().Format(time.RFC3339Nano))
	})
}

// CloseSchemaLogger is intended for tests or an orderly application shutdown.
func CloseSchemaLogger() {
	if schemaLogger.file != nil {
		_ = schemaLogger.file.Close()
	}
}
