package oracle_profiler

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"db_ops_studio/internal/diagnostics"
)

// rawTNSDump is deliberately bounded and disabled by default. It is enabled
// only after a bind-bearing SQL is detected, so a short diagnostic sample can
// be inspected without continuously writing production traffic to disk.
type rawTNSDump struct {
	mu       sync.Mutex
	file     *os.File
	path     string
	bytes    int64
	maxBytes int64
}

func (d *rawTNSDump) appendPacket(packet []byte) {
	if len(packet) == 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.file == nil {
		dir, err := os.UserConfigDir()
		if err != nil {
			return
		}
		dir = filepath.Join(dir, "DBOpsStudio2026", "oracle-raw")
		if err := os.MkdirAll(dir, 0700); err != nil {
			return
		}
		name := fmt.Sprintf("tns-bind-%s.hex", time.Now().Format("20060102-150405"))
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return
		}
		d.file, d.path, d.maxBytes = f, path, 8*1024*1024
		_, _ = fmt.Fprintf(d.file, "# DB Ops Studio Oracle TNS bind sample %s\n", time.Now().Format(time.RFC3339Nano))
		diagnostics.Oraclef("rawdump.open path=%q", path)
	}
	if d.bytes >= d.maxBytes {
		return
	}
	if remain := d.maxBytes - d.bytes; int64(len(packet)) > remain {
		packet = packet[:remain]
	}
	_, _ = d.file.WriteString(hex.EncodeToString(packet) + "\n")
	d.bytes += int64(len(packet))
}

func (d *rawTNSDump) close() {
	d.mu.Lock()
	if d.file != nil {
		_ = d.file.Close()
		d.file = nil
	}
	d.mu.Unlock()
}
