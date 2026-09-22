package diagnostics

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"sync"
	"time"
)

var runtimeLogger struct {
	sync.Once
	logger *log.Logger
	file   *os.File
	path   string
}

// RuntimeLogPath returns the path used by the runtime memory diagnostic log.
func RuntimeLogPath() string {
	initRuntimeLogger()
	return runtimeLogger.path
}

// Runtimef writes a timestamped diagnostic line for memory/GC forensics.
// Callers pass only flat scalars and pre-formatted strings: the sampler runs
// off the UI thread, so building the line must not touch widget state.
func Runtimef(format string, args ...any) {
	initRuntimeLogger()
	runtimeLogger.logger.Printf(format, args...)
}

func initRuntimeLogger() {
	runtimeLogger.Do(func() {
		path := filepath.Join(os.TempDir(), "DBOpsStudio2026", "runtime-mem.log")
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			path = filepath.Join(dir, "DBOpsStudio2026", "runtime-mem.log")
		}
		runtimeLogger.path = path
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			runtimeLogger.logger = log.New(io.Discard, "", 0)
			return
		}
		runtimeLogger.file = file
		runtimeLogger.logger = log.New(file, "", log.LstdFlags|log.Lmicroseconds)
		runtimeLogger.logger.Printf("--- runtime session %s ---", time.Now().Format(time.RFC3339Nano))
	})
}

// CloseRuntimeLogger is intended for tests or an orderly application shutdown.
func CloseRuntimeLogger() {
	if runtimeLogger.file != nil {
		_ = runtimeLogger.file.Close()
	}
}

// WriteHeapProfile 把当前堆画像按调用栈落成 go tool pprof 能读的二进制文件，
// 和取证日志放同一个目录。它要遍历整堆，只允许由采样 goroutine 且被调用方限次触发。
func WriteHeapProfile(tag string) (string, error) {
	path := filepath.Join(filepath.Dir(RuntimeLogPath()), "heap-"+tag+".pprof")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer file.Close()
	if err := pprof.Lookup("heap").WriteTo(file, 0); err != nil {
		return "", err
	}
	return path, nil
}

// HumanBytes 用二进制量级（1024）把字节数写成短串，供各模块拼接存活字节归属。
func HumanBytes(n int64) string {
	const k = 1024
	if n < k {
		return strconv.FormatInt(n, 10) + "B"
	}
	units := [...]string{"KB", "MB", "GB", "TB"}
	value := float64(n)
	idx := -1
	for value >= k && idx < len(units)-1 {
		value /= k
		idx++
	}
	return fmt.Sprintf("%.1f%s", value, units[idx])
}
