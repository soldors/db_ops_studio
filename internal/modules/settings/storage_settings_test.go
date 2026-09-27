package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/ui/theme"
)

// TestLogDirRowPersistsNormalizedAndWaitsForRestart 钉「日志存放位置」这一行的两条
// 分开拍的口径：存的是归一化后的绝对路径（决策 ②/③），而运行中的日志不搬家——
// 状态栏必须把「重启后才全量生效」写出来，因为界面已经改完了、用户看不出还没生效。
func TestLogDirRowPersistsNormalizedAndWaitsForRestart(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	running := diagnostics.LogDir()
	target := filepath.Join(t.TempDir(), "dbops-logs")
	// 首尾空白 + 尾分隔符：NormalizeLogDir 都该收掉，存的值必须与手写的一模一样。
	v.logDirPath.Editor.SetText("  " + target + string(filepath.Separator) + "  ")
	v.layoutLogDirRow(settingsTestContext(760), theme.New())

	if v.settings.LogDir != target {
		t.Fatalf("偏好里的日志目录=%q，期望归一化成 %q", v.settings.LogDir, target)
	}
	if got := config.LoadAppSettings().EffectiveLogDir(); got != target {
		t.Fatalf("重新读盘=%q，期望 %q", got, target)
	}
	if !strings.Contains(v.status, "重启") {
		t.Fatalf("状态栏没写明重启才全量生效：%q", v.status)
	}
	if got := diagnostics.LogDir(); got != running {
		t.Fatalf("运行中的日志目录被改成了 %s（原 %s）：八份日志会分居两处", got, running)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("NormalizeLogDir 该把目录建出来：%v", err)
	}

	// 清空＝回到默认目录：存的必须是空串而不是空白，否则下次启动读到一格空格目录名。
	v.logDirPath.Editor.SetText("   ")
	v.layoutLogDirRow(settingsTestContext(760), theme.New())
	if v.settings.LogDir != "" {
		t.Fatalf("清空后偏好=%q，期望空串（回到默认目录）", v.settings.LogDir)
	}
	if got := config.LoadAppSettings().EffectiveLogDir(); got != "" {
		t.Fatalf("重新读盘=%q，期望空串", got)
	}
}

// TestLogDirRowRejectsUnusableDirectory 保住这一格最难查的缺陷形状：设置存了、
// 磁盘上一个字都没有。校验不过时偏好不动、编辑框退回上一次可用的值，
// 于是格子和偏好不会互相撒谎。
func TestLogDirRowRejectsUnusableDirectory(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	good := filepath.Join(t.TempDir(), "good-logs")
	v.logDirPath.Editor.SetText(good)
	v.layoutLogDirRow(settingsTestContext(760), theme.New())
	if v.settings.LogDir != good {
		t.Fatalf("前置条件没搭好：好目录没存进去，偏好=%q", v.settings.LogDir)
	}

	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("造阻塞文件: %v", err)
	}
	bad := filepath.Join(blocker, "logs")
	v.logDirPath.Editor.SetText(bad)
	v.layoutLogDirRow(settingsTestContext(760), theme.New())

	if v.settings.LogDir != good {
		t.Fatalf("校验不过仍改了偏好：%q，期望留着 %q", v.settings.LogDir, good)
	}
	if got := v.logDirPath.Editor.Text(); got != good {
		t.Fatalf("编辑框停在写不进去的 %q，没退回偏好里的值", got)
	}
	if got := config.LoadAppSettings().EffectiveLogDir(); got != good {
		t.Fatalf("落盘值被改成了 %q", got)
	}
	if !strings.Contains(v.status, "退回原设置") {
		t.Fatalf("状态栏没报拒绝：%q", v.status)
	}
}

// TestLogDirBrowseFeedsTheSameRow 钉「两个入口汇到同一条校验路径」：选目录按钮只回填
// 编辑框，落偏好仍要走这一行的校验——回填直接写偏好就等于给原生选择器开后门，
// 那条路不经 NormalizeLogDir，选一个建不出来的目录会静默存进去。
func TestLogDirBrowseFeedsTheSameRow(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	if len(v.folderPickers) != 2 {
		t.Fatalf("登记的选目录行=%d，期望 SSH 下载目录与日志目录两行", len(v.folderPickers))
	}
	picked := filepath.Join(t.TempDir(), "picked-logs")
	v.logDirFolder.choose = func() (string, error) { return picked, nil }
	v.openLogDirPicker()
	waitPickerResult(t, v.logDirFolder, v)

	if got := v.logDirPath.Editor.Text(); got != picked {
		t.Fatalf("回填后编辑框=%q，期望 %q", got, picked)
	}
	if v.settings.LogDir != "" {
		t.Fatalf("还没过这一行的布局就改了偏好（%q），回填绕过了校验", v.settings.LogDir)
	}
	v.layoutLogDirRow(settingsTestContext(760), theme.New())
	if v.settings.LogDir != picked {
		t.Fatalf("过完这一行偏好=%q，期望 %q", v.settings.LogDir, picked)
	}
}

// TestLogDirBrowseButtonDisablesWhileModalIsOpen 钉按钮禁用态读的是全窗共用的那把锁：
// 「按钮还亮着但点了没反应」与「同时挂两个原生模态」是同一个判据的两面。
func TestLogDirBrowseButtonDisablesWhileModalIsOpen(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	started := make(chan struct{})
	release := make(chan struct{})
	v.logDirFolder.choose = func() (string, error) {
		close(started)
		<-release
		return "", nil
	}
	v.openLogDirPicker()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("日志目录行没启动选择任务")
	}

	v.layoutLogDirRow(settingsTestContext(760), theme.New())
	if !v.logDirBrowseBtn.Disabled {
		t.Fatal("原生模态还挂着，浏览按钮却没禁用")
	}
	close(release)
	waitPickerResult(t, v.logDirFolder, v)

	v.layoutLogDirRow(settingsTestContext(760), theme.New())
	if v.logDirBrowseBtn.Disabled {
		t.Fatal("选择框已关闭，按钮还在禁用态")
	}
}

// TestAPIDebugToggleTakesEffectWithoutRestart 是决策 ③ 的另一半：日志目录要重启，
// 这一格却是即时生效——所以开关必须在写入点判，而不是在句柄上判。
func TestAPIDebugToggleTakesEffectWithoutRestart(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Cleanup(func() { diagnostics.SetAPIDebugLog(false) })

	v := NewView()
	if diagnostics.APIDebugLogEnabled() {
		t.Fatal("默认档应为关闭：正文会明文落盘，不能默认开")
	}

	v.apiDebugLog.Value = true
	v.layoutAPIDebugLog(settingsTestContext(760), theme.New())
	if !diagnostics.APIDebugLogEnabled() {
		t.Fatal("勾上后运行中的开关没跟上，还要重启才算生效")
	}
	if !config.LoadAppSettings().APIDebugLog {
		t.Fatal("开关没落盘，重启后又回到关闭")
	}

	v.apiDebugLog.Value = false
	v.layoutAPIDebugLog(settingsTestContext(760), theme.New())
	if diagnostics.APIDebugLogEnabled() {
		t.Fatal("取消勾选后仍在写日志")
	}
	if config.LoadAppSettings().APIDebugLog {
		t.Fatal("显式关闭被默认值吃掉了")
	}
}

// TestAPIDebugSwitchReflowsFromPreferences 与同页其他行同形：applyRuntimeSettings
// 是从偏好回灌 UI 的唯一入口，别的入口改了值，格子和运行中开关要一起跟上。
func TestAPIDebugSwitchReflowsFromPreferences(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Cleanup(func() { diagnostics.SetAPIDebugLog(false) })

	v := NewView()
	v.settings.APIDebugLog = true
	v.applyRuntimeSettings()

	if !v.apiDebugLog.Value {
		t.Fatal("格子还停在开之前的值")
	}
	if !diagnostics.APIDebugLogEnabled() {
		t.Fatal("偏好改了但运行中的开关没改")
	}

	v.settings.APIDebugLog = false
	v.applyRuntimeSettings()
	if v.apiDebugLog.Value || diagnostics.APIDebugLogEnabled() {
		t.Fatalf("回灌只单向：格子=%v 开关=%v", v.apiDebugLog.Value, diagnostics.APIDebugLogEnabled())
	}
}

// TestStorageSettingsPageRendersThreeRows 是新页的冒烟闸门：三行必须真的排进了
// 「存储与日志」页，而不只是存在三个没人调用的 layout 函数。
func TestStorageSettingsPageRendersThreeRows(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.selectSettingsNode(nodeLogPath)

	if got := selectedGroupTitle(nodeLogPath); got != "存储与日志" {
		t.Fatalf("分组标题=%q", got)
	}
	for _, node := range []settingsNodeID{nodeConfigDir, nodeLogPath, nodeAPIDebugLog} {
		if got := groupOfNode(node); got != nodeStorage {
			t.Fatalf("节点 %d 的分组=%d，期望 nodeStorage(%d)", node, got, nodeStorage)
		}
		if selectedNodeTitle(node) == "" {
			t.Fatalf("节点 %d 没有标题，面包屑会是空的", node)
		}
		if selectedNodeHint(node) == "" {
			t.Fatalf("节点 %d 没有副标题，重启口径就没人说了", node)
		}
	}
	dims := v.layoutStorageSettings(settingsTestContext(760), theme.New())
	if dims.Size.X != 760 || dims.Size.Y <= 0 {
		t.Fatalf("存储与日志页尺寸=%v，期望宽 760 且有高度", dims.Size)
	}
}

// TestRevealDirArgsKeepsThePathInOneArgument 钉「打开目录」的传参形状：路径必须整体
// 是一个 argv 元素。拼成 shell 字符串的话，目录名里的空格与 & 会改写命令语义，
// 而这一格的值来自设置里可编辑的目录。explorer 自己开没开窗口归 §10.3 实机验收。
func TestRevealDirArgsKeepsThePathInOneArgument(t *testing.T) {
	base := t.TempDir()
	nasty := filepath.Join(base, "a b & c 'd") + string(filepath.Separator)
	args := revealDirArgs(nasty)
	if len(args) != 1 {
		t.Fatalf("参数被拆成 %d 段：%q", len(args), args)
	}
	if want := filepath.Join(base, "a b & c 'd"); args[0] != want {
		t.Fatalf("参数=%q，期望去掉尾分隔符后的 %q", args[0], want)
	}
	if !strings.Contains(args[0], "&") {
		t.Fatalf("& 在传参途中被吃掉了：%q", args[0])
	}

	// 空路径必须拦住：explorer.exe 不带参数会打开「文档」，那是另一种误导。
	if got := revealDirArgs("   "); got != nil {
		t.Fatalf("空白路径的参数=%q，期望 nil", got)
	}
	if err := openInExplorer("   "); err == nil {
		t.Fatal("openInExplorer 没拦住空路径，会把资源管理器指到「文档」")
	}
}
