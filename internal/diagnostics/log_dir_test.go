package diagnostics

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// resetLazyLoggers 把六份 sync.Once logger 退回「没初始化过」的状态，并关掉句柄。
// 「日志存放位置」是启动时读一次的设置，而闸门要在同一进程里换两次目录，所以必须
// 能显式重置；不关句柄的话 t.TempDir() 的清理会在 Windows 上删不掉目录。
func resetLazyLoggers(t *testing.T) {
	t.Helper()
	CloseEditorLogger()
	CloseMSSQLLogger()
	CloseOracleLogger()
	CloseRuntimeLogger()
	CloseSchemaLogger()
	CloseSSHLogger()
	CloseStartupLogger()
	editorLogger.Once = sync.Once{}
	mssqlLogger.Once = sync.Once{}
	oracleLogger.Once = sync.Once{}
	runtimeLogger.Once = sync.Once{}
	schemaLogger.Once = sync.Once{}
	sshLogger.Once = sync.Once{}
	SetLogDir("")
}

// TestSetLogDirMovesEveryDiagnosticLog 钉的是 §6.17.3 的整条动机：八处内联路径没收
// 敛之前，改一次设置最多只改到 1/8。任何一处留着自己拼 "DBOpsStudio2026"，
// 那一条断言就必须红——负对照是把 logPath 换回内联写法，一次只换一处。
func TestSetLogDirMovesEveryDiagnosticLog(t *testing.T) {
	dir := t.TempDir()
	resetLazyLoggers(t)
	t.Cleanup(func() { resetLazyLoggers(t) })

	SetLogDir(dir)
	InitStartupLog()

	got := map[string]string{
		"editor-geometry.log": EditorLogPath(),
		"mssql-profiler.log":  MSSQLLogPath(),
		"oracle-profiler.log": OracleLogPath(),
		"runtime-mem.log":     RuntimeLogPath(),
		"schema-browser.log":  SchemaLogPath(),
		"ssh-terminal.log":    SSHLogPath(),
		"picker.log":          PickerLogPath(),
		"startup.log":         StartupLogPath(),
	}
	if len(got) != 8 {
		t.Fatalf("断言的日志份数=%d，这一节承诺的是 8 份", len(got))
	}
	for name, path := range got {
		if filepath.Dir(path) != dir {
			t.Fatalf("%s 落在 %s，期望目录 %s", name, path, dir)
		}
		if filepath.Base(path) != name {
			t.Fatalf("%s 的实际文件名=%s，名字被改写了", name, filepath.Base(path))
		}
	}
	// heap 画像按 runtime-mem.log 的目录走，所以它跟着设置项是推论不是独立实现：
	// 断言它确实落在同一层，防止以后有人给它另拼一条路径。
	profile, err := WriteHeapProfile("gate")
	if err != nil {
		t.Fatalf("WriteHeapProfile: %v", err)
	}
	if filepath.Dir(profile) != dir {
		t.Fatalf("heap 画像落在 %s，期望目录 %s", filepath.Dir(profile), dir)
	}
}

// TestLogDirDefaultsToUserConfigDir 覆盖「没改过设置」的那一档：兜底必须是
// UserConfigDir/DBOpsStudio2026，而不是直接掉到系统临时目录——用户找不到日志比
// 日志写错地方更难排查。
func TestLogDirDefaultsToUserConfigDir(t *testing.T) {
	resetLazyLoggers(t)
	t.Cleanup(func() { resetLazyLoggers(t) })

	appdata := t.TempDir()
	t.Setenv("APPDATA", appdata)

	want := filepath.Join(appdata, appDirName)
	if got := LogDir(); got != want {
		t.Fatalf("默认日志目录=%s，期望 %s", got, want)
	}
	if got := logPath("mssql-profiler.log"); got != filepath.Join(want, "mssql-profiler.log") {
		t.Fatalf("默认档下采集器日志=%s", got)
	}
}

// TestOpenLogAppendFallsBackWhenDirUnusable 保住收敛时最容易丢的一条：首选目录建不
// 出来时要回落系统临时目录，而不是整份日志静默。用一个「普通文件当父目录」构造必然
// 建不出来的路径——两个平台都会失败，不依赖权限位。
func TestOpenLogAppendFallsBackWhenDirUnusable(t *testing.T) {
	resetLazyLoggers(t)
	t.Cleanup(func() { resetLazyLoggers(t) })

	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("造阻塞文件: %v", err)
	}
	SetLogDir(filepath.Join(blocker, "logs"))

	candidates := LogPathCandidates("runtime-mem.log")
	if len(candidates) != 2 {
		t.Fatalf("候选数=%d，期望首选＋临时目录两条：%q", len(candidates), candidates)
	}
	if filepath.Dir(candidates[0]) != filepath.Join(blocker, "logs") {
		t.Fatalf("首选候选=%s，没跟着设置项走", candidates[0])
	}
	file, path, err := OpenLogAppend("runtime-mem.log")
	if err != nil {
		t.Fatalf("兜底没接住不可用的目录: %v", err)
	}
	defer file.Close()
	if path == candidates[0] {
		t.Fatalf("建不出目录却仍返回首选路径 %s", path)
	}
	if want := filepath.Join(os.TempDir(), appDirName, "runtime-mem.log"); path != want {
		t.Fatalf("兜底路径=%s，期望临时目录下的 %s", path, want)
	}
}

// TestSetLogDirTrimsToDefault 钉「空串＝回到默认目录」：设置页清空那一格时要能回到
// 默认位置，留着空白字符会让日志写进一个带空格的目录名里。
func TestSetLogDirTrimsToDefault(t *testing.T) {
	resetLazyLoggers(t)
	t.Cleanup(func() { resetLazyLoggers(t) })

	t.Setenv("APPDATA", t.TempDir())
	SetLogDir("   ")
	if got := LogDir(); got != filepath.Join(os.Getenv("APPDATA"), appDirName) {
		t.Fatalf("空白目录=%s，期望回到默认目录", got)
	}
}
