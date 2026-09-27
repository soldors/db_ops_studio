package diagnostics

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// appDirName 与 config.AppDirName 是同一个目录名的两份声明：config 包已经 import 了
// 本包（shared_config_windows.go），反过来 import 会成环，所以这里只能自己写一份。
// 两者不一致会让「日志目录」设置项与凭据目录分家，config 包的
// TestDefaultLogDirMatchesAppDataDir 钉住这一条（它比对两边的取值，不看常量名）。
const appDirName = "DBOpsStudio2026"

// logDirState 是「日志存放位置」的唯一真值。八份诊断日志（含选择器与启动日志）
// 都经 logPath / LogPathCandidates 取路径，所以改一次设置能改到 8/8，
// 而不是像之前那样每份各自复制一遍兜底逻辑。
type logDirState struct {
	mu       sync.Mutex
	override string
}

var logDir logDirState

// defaultLogDirState 是启动时未显式设置目录的那份真值，包级变量便于测试替换。
var defaultLogDirState = func() string {
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, appDirName)
	}
	return filepath.Join(os.TempDir(), appDirName)
}

// SetLogDir 指定诊断日志目录；空串或纯空白表示回到默认目录。
//
// 必须在第一份 logger 初始化之前调用：八份 logger 都是 sync.Once 懒初始化，
// 已经打开过的会继续写旧路径，所以界面上那一格写的是「重启程序后全量生效」。
func SetLogDir(dir string) {
	logDir.mu.Lock()
	logDir.override = strings.TrimSpace(dir)
	logDir.mu.Unlock()
}

// LogDir 返回当前生效的日志目录（绝对路径，不保证已创建）。
func LogDir() string {
	logDir.mu.Lock()
	defer logDir.mu.Unlock()
	if logDir.override != "" {
		return logDir.override
	}
	return defaultLogDirState()
}

// logPath 是六份 sync.Once logger 共用的路径：目录取不到就回落默认目录，
// 建目录与开文件失败由各自的 init 处理（写成 io.Discard，不 panic）。
func logPath(name string) string {
	return filepath.Join(LogDir(), name)
}

// LogPathCandidates 返回选择器、启动日志与 API 调试日志的探测顺序：首选目录在前，
// 系统临时目录兜底在后。首选不可写时这三处会跳到兜底，而不是整条日志静默——它们
// 要么每会话开一次句柄、要么每条记录开一次，兜底走得到。其余六份是 sync.Once 长
// 句柄，只取首选路径，首选建不出来时落到 io.Discard（见 6.17.8 记的不对称）。
func LogPathCandidates(name string) []string {
	primary := logPath(name)
	temp := filepath.Join(os.TempDir(), appDirName, name)
	if filepath.Clean(primary) == filepath.Clean(temp) {
		return []string{temp}
	}
	return []string{primary, temp}
}

// OpenLogAppend 按候选顺序建目录（0700）并打开追加句柄（0600），返回真正落盘的那条
// 路径。句柄由调用方负责关闭——选择器每行开关一次，父子进程共享同一个文件。
func OpenLogAppend(name string) (*os.File, string, error) {
	candidates := LogPathCandidates(name)
	for _, path := range candidates {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			continue
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			continue
		}
		return file, path, nil
	}
	return nil, candidates[len(candidates)-1], &os.PathError{Op: "open", Path: candidates[len(candidates)-1], Err: os.ErrPermission}
}
