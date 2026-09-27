package oracle_profiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"db_ops_studio/internal/diagnostics"
)

// TestRawDumpStopsAfterClose 钉住 close() 是终态。原先 close() 只把 file 置 nil，
// 而 appendPacket 判断的是「file 是不是 nil」——之后再来一个包就会被当成第一次调用，
// 另起一份文件继续往磁盘写生产流量，而且这个新句柄再没人关。
func TestRawDumpStopsAfterClose(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	// appendPacket 会经诊断日志落到 %APPDATA% 下，那个句柄不关的话 TempDir 的
	// 清理整片失败（同 ssh_terminal 的既有做法）。
	t.Cleanup(diagnostics.CloseOracleLogger)
	dump := filepath.Join(dir, "DBOpsStudio2026", "oracle-raw")

	var d rawTNSDump
	d.appendPacket([]byte{0x01, 0x02})
	d.close()
	d.appendPacket([]byte{0x03, 0x04})

	entries, err := os.ReadDir(dump)
	if err != nil {
		t.Fatalf("读取留证目录失败: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("close() 之后留证文件有 %d 份，想要只有关掉前的那一份", len(entries))
	}
	data, err := os.ReadFile(filepath.Join(dump, entries[0].Name()))
	if err != nil {
		t.Fatalf("读取留证文件失败: %v", err)
	}
	text := string(data)
	// 正向对照：先确认这份文件真的在写东西，否则下面那条「不含 0304」会因为整片
	// 什么都没落盘而恒绿。
	if !strings.Contains(text, "0102") {
		t.Fatalf("关闭前的包没落盘，闸门失去意义:\n%s", text)
	}
	if strings.Contains(text, "0304") {
		t.Fatalf("close() 之后仍然写出了包，留证没停在终态:\n%s", text)
	}
}
