package diagnostics

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var mssqlLogger struct {
	sync.Once
	logger *log.Logger
	file   *os.File
	path   string
}

// MSSQLLogPath returns the path used by the SQL Server profiler diagnostic log.
func MSSQLLogPath() string {
	initMSSQLLogger()
	return mssqlLogger.path
}

// MSSQLf writes a timestamped SQL Server profiler diagnostic line.
func MSSQLf(format string, args ...any) {
	initMSSQLLogger()
	mssqlLogger.logger.Printf(format, args...)
}

func initMSSQLLogger() {
	mssqlLogger.Do(func() {
		path := filepath.Join(os.TempDir(), "DBOpsStudio2026", "mssql-profiler.log")
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			path = filepath.Join(dir, "DBOpsStudio2026", "mssql-profiler.log")
		}
		mssqlLogger.path = path
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			mssqlLogger.logger = log.New(io.Discard, "", 0)
			return
		}
		mssqlLogger.file = file
		mssqlLogger.logger = log.New(file, "", log.LstdFlags|log.Lmicroseconds)
		mssqlLogger.logger.Printf("--- mssql profiler session %s ---", time.Now().Format(time.RFC3339Nano))
	})
}

// CloseMSSQLLogger releases the profiler log handle. It is intended for tests
// or an orderly application shutdown.
func CloseMSSQLLogger() {
	if mssqlLogger.file != nil {
		_ = mssqlLogger.file.Close()
	}
}
