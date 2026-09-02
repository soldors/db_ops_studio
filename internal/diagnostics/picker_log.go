package diagnostics

import (
	"log"
	"os"
	"path/filepath"
	"sync"
)

var pickerLogMu sync.Mutex

func pickerLogPaths() []string {
	tempPath := filepath.Join(os.TempDir(), "DBOpsStudio2026", "picker.log")
	paths := []string{tempPath}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		preferred := filepath.Join(dir, "DBOpsStudio2026", "picker.log")
		paths = append([]string{preferred}, paths...)
	}
	return paths
}

// PickerLogPath returns the writable diagnostic log used by the local folder
// picker. It probes the preferred roaming config directory first and falls
// back to the temp directory when the preferred directory is unavailable.
func PickerLogPath() string {
	paths := pickerLogPaths()
	for _, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			continue
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			continue
		}
		_ = file.Close()
		return path
	}
	return paths[len(paths)-1]
}

// Pickerf records the complete local-picker lifecycle. The file is opened and
// closed for each line so the parent and helper processes can safely append to
// the same log without holding a handle across process shutdown or tests.
func Pickerf(format string, args ...any) {
	pickerLogMu.Lock()
	defer pickerLogMu.Unlock()

	var file *os.File
	for _, path := range pickerLogPaths() {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			continue
		}
		candidate, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			continue
		}
		file = candidate
		break
	}
	if file == nil {
		return
	}
	defer file.Close()

	values := make([]any, 0, len(args)+2)
	values = append(values, os.Getpid(), buildTag)
	values = append(values, args...)
	log.New(file, "", log.LstdFlags|log.Lmicroseconds).Printf("pid=%d build=%s "+format, values...)
}
