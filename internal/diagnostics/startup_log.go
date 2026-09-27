package diagnostics

import (
	"io"
	"log"
	"os"
	"sync"
	"time"
)

// 启动日志是全仓第八份诊断日志。它原来在 cmd/studio 里自己拼一遍
// 「先试 UserConfigDir/DBOpsStudio2026，不行回落 os.TempDir」，是八处内联路径里
// 唯一在 diagnostics 包外的一处；挪进来之后日志目录只剩一处真值，闸门也能一次
// 断言八条路径全部跟随「日志存放位置」设置项。
var startupLogger struct {
	mu     sync.Mutex
	logger *log.Logger
	file   *os.File
	path   string
}

// StartupLogPath 返回启动日志路径。未初始化时返回将要使用的首选路径，
// 所以设置页能在程序起来之前就把它显示出来。
func StartupLogPath() string {
	startupLogger.mu.Lock()
	defer startupLogger.mu.Unlock()
	if startupLogger.path != "" {
		return startupLogger.path
	}
	return logPath("startup.log")
}

// InitStartupLog 打开启动日志并写下会话头。句柄不关：整份生命周期就是这一次会话。
func InitStartupLog() {
	file, path, err := OpenLogAppend("startup.log")
	startupLogger.mu.Lock()
	defer startupLogger.mu.Unlock()
	startupLogger.path = path
	if err != nil {
		startupLogger.logger = log.New(io.Discard, "", 0)
		return
	}
	startupLogger.file = file
	startupLogger.logger = log.New(file, "", log.LstdFlags|log.Lmicroseconds)
	startupLogger.logger.Printf("--- startup session %s [build %s] ---", time.Now().Format(time.RFC3339Nano), buildTag)
	startupLogger.logger.Printf("log.path=%s", path)
	startupLogger.logger.Printf("log.dir=%s", LogDir())
	startupLogger.logger.Printf("picker.log.path=%s", PickerLogPath())
}

// Startupf 写一行启动日志；未 InitStartupLog 时静默丢弃，不 panic。
func Startupf(format string, args ...any) {
	startupLogger.mu.Lock()
	defer startupLogger.mu.Unlock()
	if startupLogger.logger == nil {
		return
	}
	startupLogger.logger.Printf(format, args...)
}

// CloseStartupLogger 释放启动日志句柄，供测试或有序退出使用。句柄与 logger 一起清，
// 下次 Startupf 落到「没初始化」的静默分支，而不是写一个已关闭的文件。
func CloseStartupLogger() {
	startupLogger.mu.Lock()
	defer startupLogger.mu.Unlock()
	if startupLogger.file != nil {
		_ = startupLogger.file.Close()
		startupLogger.file = nil
	}
	startupLogger.logger = nil
}
