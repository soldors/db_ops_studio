package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"db_ops_studio/internal/diagnostics"
)

// TestDefaultLogDirMatchesAppDataDir 钉住两份分别声明的目录名：diagnostics 不能
// import config（config 已经 import 了它，反过来成环），所以它自己写了一份
// "DBOpsStudio2026"。这一条把两者绑死——任何一侧改名，另一侧必须跟着改，否则
// 「查看配置目录」与「日志存放位置」会指向两个不同的文件夹。
func TestDefaultLogDirMatchesAppDataDir(t *testing.T) {
	appdata := t.TempDir()
	t.Setenv("APPDATA", appdata)
	diagnostics.SetLogDir("")
	defer diagnostics.SetLogDir("")

	appDir, err := AppDataDir()
	if err != nil {
		t.Fatalf("AppDataDir: %v", err)
	}
	want := filepath.Join(appdata, AppDirName)
	if appDir != want {
		t.Fatalf("配置目录=%s，期望 %s", appDir, want)
	}
	if got := diagnostics.LogDir(); got != appDir {
		t.Fatalf("默认日志目录=%s，与配置目录 %s 分家了", got, appDir)
	}
	if got := filepath.Base(diagnostics.LogDir()); got != AppDirName {
		t.Fatalf("默认日志目录的末段=%s，期望 %s", got, AppDirName)
	}
	if os.Getenv("APPDATA") == "" {
		t.Fatal("用例没把 APPDATA 指到临时目录")
	}
}

// TestEffectiveLogDirOnlyTrims 钉启动路径上不碰文件系统：取值失败绝不能变成
// 启动失败，所以归一化（转绝对、探可写）只在设置页那一次做。
func TestEffectiveLogDirOnlyTrims(t *testing.T) {
	if got := (AppSettings{LogDir: "  D:\\dbops-logs  "}).EffectiveLogDir(); got != `D:\dbops-logs` {
		t.Fatalf("EffectiveLogDir=%q，期望去掉两侧空白", got)
	}
	if got := (AppSettings{LogDir: "   "}).EffectiveLogDir(); got != "" {
		t.Fatalf("空白目录=%q，期望回空串（=用默认目录）", got)
	}
	// 不存在的目录也要原样返回：启动时只负责指路，写不进去由日志自己的兜底接住。
	missing := filepath.Join(t.TempDir(), "does", "not", "exist")
	if got := (AppSettings{LogDir: missing}).EffectiveLogDir(); got != missing {
		t.Fatalf("未创建目录被改写成 %q，期望原样返回", got)
	}
}

// TestNormalizeLogDir 覆盖闸门 1 的四种输入：空串回默认、相对转绝对、建不出来报错、
// 探针写完不留残骸。报错而不是静默是这一格的关键——静默收下写不进去的目录，
// 症状是「设置存了、磁盘上一个字都没有」。
func TestNormalizeLogDir(t *testing.T) {
	if got, err := NormalizeLogDir("   "); err != nil || got != "" {
		t.Fatalf("空输入=%q, %v，期望回空串表示用默认目录", got, err)
	}

	base := t.TempDir()
	got, err := NormalizeLogDir(base)
	if err != nil {
		t.Fatalf("已存在的目录报错: %v", err)
	}
	if abs, absErr := filepath.Abs(base); absErr != nil || got != abs {
		t.Fatalf("绝对路径归一化=%q，期望 %q (%v)", got, abs, absErr)
	}

	nested := filepath.Join(base, "dbops-logs", "nested")
	got, err = NormalizeLogDir(nested)
	if err != nil {
		t.Fatalf("未创建的层级报错: %v", err)
	}
	if got != nested {
		t.Fatalf("未创建的层级=%q，期望原样返回绝对路径", got)
	}
	if st, statErr := os.Stat(nested); statErr != nil || !st.IsDir() {
		t.Fatalf("NormalizeLogDir 没把目录建出来: %v", statErr)
	}
	// 探针文件必须删掉：留在用户的日志目录里就是残骸。
	if _, err := os.Stat(filepath.Join(nested, ".dbops-write-probe")); err == nil {
		t.Fatal("探针文件没删干净")
	}

	// 相对路径要按进程工作目录展开：本包没有并行用例，改完立刻切回来。
	// 不恢复的话，同一测试二进制里后面的用例会跟着换目录找文件。
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	defer os.Chdir(cwd)
	if err := os.Chdir(base); err != nil {
		t.Fatalf("Chdir(%s): %v", base, err)
	}
	got, err = NormalizeLogDir("relative-dir")
	if err != nil {
		t.Fatalf("相对路径报错: %v", err)
	}
	// 切到 base 之后再解析相对路径，所以期望值是 base 下面那条，不是原来的工作目录。
	if want := filepath.Join(base, "relative-dir"); got != want {
		t.Fatalf("相对路径=%q，期望按进程当前工作目录转成 %q", got, want)
	}

	blocker := filepath.Join(base, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("造阻塞文件: %v", err)
	}
	if got, err := NormalizeLogDir(filepath.Join(blocker, "logs")); err == nil {
		t.Fatalf("用普通文件当父目录时竟然通过了，返回=%q", got)
	}

	// 上面那条只验到「建不出目录」这一半。可写探针那一半要单独构造一个
	// 「目录建得出来、探针写不进去」的场景：把探针名占成一个子目录，
	// Windows 报 Access is denied、Linux 报 EISDIR，两边都开不了写句柄。
	// 缺这一条时，NormalizeLogDir 收成「只 MkdirAll」也照样通过——那正是
	// 「设置存了、磁盘上一个字都没有」的那个缺陷形状。
	readonly := filepath.Join(base, "probe-blocked")
	if err := os.MkdirAll(filepath.Join(readonly, ".dbops-write-probe"), 0o700); err != nil {
		t.Fatalf("造探针阻塞目录: %v", err)
	}
	if got, err := NormalizeLogDir(readonly); err == nil {
		t.Fatalf("探针写不进去却通过了，返回=%q", got)
	}
}

// TestLogDirAndAPIDebugLogRoundTrip 钉两个字段的持久化形状：LogDir 用普通 string
// 且 omitempty（空串＝默认，不需要区分「没设置过」），APIDebugLog 用普通 bool 且
// 不带 omitempty——默认关，false 是有意义的显式值，与 ConfirmOnExit 同形。
func TestLogDirAndAPIDebugLogRoundTrip(t *testing.T) {
	appdata := t.TempDir()
	t.Setenv("APPDATA", appdata)

	dir := filepath.Join(t.TempDir(), "dbops-logs")
	if err := SaveAppSettings(AppSettings{LogDir: dir, APIDebugLog: true}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	loaded := LoadAppSettings()
	if loaded.LogDir != dir {
		t.Fatalf("回读日志目录=%q，期望 %q", loaded.LogDir, dir)
	}
	if !loaded.APIDebugLog {
		t.Fatal("回读 API 调试日志=false，期望 true")
	}

	if err := SaveAppSettings(AppSettings{LogDir: dir, APIDebugLog: false}); err != nil {
		t.Fatalf("SaveAppSettings(关闭): %v", err)
	}
	if loaded = LoadAppSettings(); loaded.APIDebugLog {
		t.Fatalf("显式关闭后回读仍是 %v，false 没被存下来", loaded.APIDebugLog)
	}
	// 关掉时文件里也要看得见这一格：omitempty 会让 false 从 JSON 里整个消失，
	// 「默认关」就退化成「没写过」，交接时看不出这台机器是被谁关的。
	// 这条断言的唯一出路是给字段加回 omitempty——那时键会不见。
	raw, readErr := os.ReadFile(filepath.Join(appdata, AppDirName, AppSettingsFileName))
	if readErr != nil {
		t.Fatalf("读回 app_settings.json: %v", readErr)
	}
	if !strings.Contains(string(raw), `"api_debug_log"`) {
		t.Fatalf("关闭档的 JSON 里没有 api_debug_log 这一键，内容=%s", raw)
	}

	if err := SaveAppSettings(AppSettings{}); err != nil {
		t.Fatalf("SaveAppSettings(默认): %v", err)
	}
	if loaded = LoadAppSettings(); loaded.LogDir != "" {
		t.Fatalf("默认档的日志目录=%q，期望空串", loaded.LogDir)
	}
}
