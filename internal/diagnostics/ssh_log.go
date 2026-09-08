package diagnostics

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var sshLogger struct {
	sync.Once
	logger *log.Logger
	file   *os.File
	path   string
}

// SSHLogPath returns the path used by SSH terminal and SFTP diagnostics.
func SSHLogPath() string {
	initSSHLogger()
	return sshLogger.path
}

// SSHf writes a timestamped SSH terminal/SFTP diagnostic line.
func SSHf(format string, args ...any) {
	initSSHLogger()
	sshLogger.logger.Printf(format, args...)
}

func initSSHLogger() {
	sshLogger.Do(func() {
		path := filepath.Join(os.TempDir(), "DBOpsStudio2026", "ssh-terminal.log")
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			path = filepath.Join(dir, "DBOpsStudio2026", "ssh-terminal.log")
		}
		sshLogger.path = path
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			sshLogger.logger = log.New(io.Discard, "", 0)
			return
		}
		sshLogger.file = file
		sshLogger.logger = log.New(file, "", log.LstdFlags|log.Lmicroseconds)
		sshLogger.logger.Printf("--- ssh terminal session %s [build %s] ---", time.Now().Format(time.RFC3339Nano), buildTag)
	})
}

// CloseSSHLogger releases the SSH diagnostic log handle. It is intended for
// tests or an orderly application shutdown.
func CloseSSHLogger() {
	if sshLogger.file != nil {
		_ = sshLogger.file.Close()
	}
}
