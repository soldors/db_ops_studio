package diagnostics

import (
	"log"
	"os"
	"sync"
)

var pickerLogMu sync.Mutex

// PickerLogPath 返回本地目录选择器的可写诊断日志路径。首选目录不可写时跳到
// 系统临时目录兜底，两条候选都由 LogPathCandidates 给出——它同样跟随「日志存放位置」
// 设置项，所以父子进程只要读到同一份偏好就会写进同一个文件。
func PickerLogPath() string {
	file, path, err := OpenLogAppend("picker.log")
	if err != nil {
		return path
	}
	_ = file.Close()
	return path
}

// Pickerf records the complete local-picker lifecycle. The file is opened and
// closed for each line so the parent and helper processes can safely append to
// the same log without holding a handle across process shutdown or tests.
func Pickerf(format string, args ...any) {
	pickerLogMu.Lock()
	defer pickerLogMu.Unlock()

	file, _, err := OpenLogAppend("picker.log")
	if err != nil {
		return
	}
	defer file.Close()

	values := make([]any, 0, len(args)+2)
	values = append(values, os.Getpid(), buildTag)
	values = append(values, args...)
	log.New(file, "", log.LstdFlags|log.Lmicroseconds).Printf("pid=%d build=%s "+format, values...)
}
