package diagnostics

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var oracleLogger struct {
	sync.Once
	logger *log.Logger
	file   *os.File
	path   string
}

func OracleLogPath() string {
	initOracleLogger()
	return oracleLogger.path
}

func Oraclef(format string, args ...any) {
	initOracleLogger()
	oracleLogger.logger.Printf(format, args...)
}

func initOracleLogger() {
	oracleLogger.Do(func() {
		path := filepath.Join(os.TempDir(), "DBOpsStudio2026", "oracle-profiler.log")
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			path = filepath.Join(dir, "DBOpsStudio2026", "oracle-profiler.log")
		}
		oracleLogger.path = path
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			oracleLogger.logger = log.New(io.Discard, "", 0)
			return
		}
		oracleLogger.file = file
		oracleLogger.logger = log.New(file, "", log.LstdFlags|log.Lmicroseconds)
		oracleLogger.logger.Printf("--- oracle profiler session %s ---", time.Now().Format(time.RFC3339Nano))
	})
}
