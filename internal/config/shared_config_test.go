package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 这一组闸门钉的是「同机第二个实例不许覆盖共享配置」。判据本身（命名互斥量）在
// Windows 上，而闸门不起第二个进程：它把 probeSharedConfig 这个注入点换成假的，
// 于是状态机、四个写入点的拦截、以及「首个实例退出后自愈」这三件事都可判。

// installProbe 换上本测试指定的判据并复位状态机，出场时还原。
// 复位不是礼貌问题：这些是包级状态，整包测试共用一个进程，漏一个「外人」身份
// 就会让后面随便一条保存类测试变红，而那种红看起来像别人的 bug。
func installProbe(t *testing.T, probe func() uint32) {
	t.Helper()
	prevProbe, prevDrop := probeSharedConfig, dropSharedConfig
	ReleaseSharedConfig()
	probeSharedConfig = probe
	dropSharedConfig = func() {}
	t.Cleanup(func() {
		probeSharedConfig, dropSharedConfig = prevProbe, prevDrop
		ReleaseSharedConfig()
	})
}

// scriptedProbe 按脚本给出试探结果，并数出一共试探了几次。
//
// 脚本用完之后一直重复最后一项：guardSharedWrite 每被问一次就重新试探一次（这是
// 自愈的必要条件），要求每条闸门都把第 N 次试探写进脚本只会把闸门写成数字游戏。
// 脚本为空表示「一次都不该试探」——那是一条真断言，不是缺省。
type scriptedProbe struct {
	t       *testing.T
	results []uint32
	calls   int
}

func (p *scriptedProbe) probe() uint32 {
	p.calls++
	switch len(p.results) {
	case 0:
		p.t.Fatalf("锁试探了第 %d 次，而脚本一次都不给", p.calls)
		return waitAcquired
	case 1:
		return p.results[0]
	default:
		r := p.results[0]
		p.results = p.results[1:]
		return r
	}
}

// redirectAppData 把共享配置的落点整体挪进临时目录。
func redirectAppData(t *testing.T) (root, appDir string) {
	t.Helper()
	root = t.TempDir()
	t.Setenv("APPDATA", root)
	return root, filepath.Join(root, AppDirName)
}

func appDirEntries(t *testing.T, appDir string) []string {
	t.Helper()
	entries, err := os.ReadDir(appDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// TestUnprobedProcessAllowsSharedWrites 钉住缺省档：没走过启动认领的进程
// （cmd/themecheck、单测、命令行工具、本地目录选择器子进程）一律按有权写处理，
// 且一次都不去问内核。拦它们是凭空造故障，而这些进程本来也到不了设置页。
func TestUnprobedProcessAllowsSharedWrites(t *testing.T) {
	_, appDir := redirectAppData(t)
	script := &scriptedProbe{t: t}
	installProbe(t, script.probe)
	if !SharedConfigWritable() {
		t.Fatal("没试探过锁的进程被判成不能写共享配置")
	}
	if err := SaveAppSettings(AppSettings{Theme: ThemeLight}); err != nil {
		t.Fatalf("保存偏好失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(appDir, AppSettingsFileName)); err != nil {
		t.Fatalf("偏好没落到预期位置: %v", err)
	}
	if script.calls != 0 {
		t.Fatalf("没认领过的进程试探了 %d 次锁，想要 0 次", script.calls)
	}
}

// TestSecondInstanceRefusesEverySharedWrite 覆盖四个落盘点：主密钥、凭据密文、
// 模块密钥 JSON、偏好。少拦一个，「后写者整份抹掉前者」就还留着一条路。
func TestSecondInstanceRefusesEverySharedWrite(t *testing.T) {
	_, appDir := redirectAppData(t)
	installProbe(t, (&scriptedProbe{t: t, results: []uint32{waitTimeout}}).probe)
	if AcquireSharedConfig() {
		t.Fatal("锁被别人持有时本进程仍被判成持有者")
	}

	key := make([]byte, 32)
	store, err := NewProfileStore(key)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		call func() error
	}{
		{
			name: "主密钥",
			call: func() error { _, err := LoadOrCreateMasterKey(); return err },
		},
		{
			name: "凭据密文",
			call: func() error {
				return store.Save([]ConnectionProfile{{ID: "a", Name: "a", Type: "mssql"}})
			},
		},
		{
			name: "密钥 JSON",
			call: func() error { return SaveEncryptedJSON("api_favorites.json", map[string]int{"n": 1}) },
		},
		{
			name: "偏好",
			call: func() error { return SaveAppSettings(AppSettings{Theme: ThemeLight}) },
		},
	}
	for _, tc := range cases {
		err := tc.call()
		if !errors.Is(err, ErrSharedConfigElsewhere) {
			t.Fatalf("%s：第二个实例的写入返回 %v，想要 ErrSharedConfigElsewhere", tc.name, err)
		}
		if left := appDirEntries(t, appDir); len(left) != 0 {
			t.Fatalf("%s：被拒的写入在配置目录留下了 %v", tc.name, left)
		}
	}
}

// TestRefusedSaveKeepsOwnersContent 是这条改动真正要保护的东西：持有者已经存过一份，
// 第二个实例按保存之后，磁盘上必须还是持有者那一份。原子改名只防撕裂，不防覆盖。
func TestRefusedSaveKeepsOwnersContent(t *testing.T) {
	_, appDir := redirectAppData(t)
	installProbe(t, (&scriptedProbe{t: t,
		results: []uint32{waitAcquired, waitTimeout}}).probe)
	if !AcquireSharedConfig() {
		t.Fatal("第一次试探给的是 WAIT_OBJECT_0，本进程该是持有者")
	}
	if err := SaveAppSettings(AppSettings{Theme: ThemeLight, Accent: AccentTeal}); err != nil {
		t.Fatalf("持有者保存失败: %v", err)
	}
	path := filepath.Join(appDir, AppSettingsFileName)

	// 重新走一遍启动认领——就是「同机又起来一份」那个形状。
	if AcquireSharedConfig() {
		t.Fatal("脚本已给出 WAIT_TIMEOUT，重新认领仍被判成持有者")
	}
	err := SaveAppSettings(AppSettings{Theme: ThemeDark, Accent: AccentRose})
	if !errors.Is(err, ErrSharedConfigElsewhere) {
		t.Fatalf("非持有者的保存返回 %v，想要 ErrSharedConfigElsewhere（成功了就是覆盖还在发生）", err)
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	got := string(data)
	if !strings.Contains(got, `"theme": "light"`) || !strings.Contains(got, `"accent": "teal"`) {
		t.Fatalf("磁盘上那一份被换掉了: %s", got)
	}
}

// TestSecondInstanceTakesOverAfterOwnerLeaves 钉自愈：首个实例退出后（锁回落到可得），
// 留下来的那个必须能重新认领并保存——它此时就是唯一的一份。少了这一步，
// 这个功能会把「先开的那份关掉」变成「后开的那份永远存不了」。
func TestSecondInstanceTakesOverAfterOwnerLeaves(t *testing.T) {
	_, appDir := redirectAppData(t)
	busy := true
	installProbe(t, func() uint32 {
		if busy {
			return waitTimeout
		}
		return waitAcquired
	})
	if AcquireSharedConfig() {
		t.Fatal("启动时锁被占用，本进程不该被判成持有者")
	}
	if err := SaveAppSettings(AppSettings{Theme: ThemeLight}); !errors.Is(err, ErrSharedConfigElsewhere) {
		t.Fatalf("锁还被人持有时的保存返回 %v，想要 ErrSharedConfigElsewhere", err)
	}
	if _, err := os.Stat(filepath.Join(appDir, AppSettingsFileName)); !os.IsNotExist(err) {
		t.Fatalf("被拒的保存还是留了文件: %v", err)
	}

	busy = false // 先开的那份退出了
	if err := SaveAppSettings(AppSettings{Theme: ThemeLight}); err != nil {
		t.Fatalf("锁空出后仍然保存失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(appDir, AppSettingsFileName)); err != nil {
		t.Fatalf("自愈后那份偏好没落盘: %v", err)
	}
}

// TestOwnerDoesNotReprobeOnSave：成为持有者之后，问「能不能写」不该再去问一次内核。
// WAIT_TIMEOUT 就排在脚本第二位，短路一旦丢掉，它就会把持有者判成外人。
func TestOwnerDoesNotReprobeOnSave(t *testing.T) {
	redirectAppData(t)
	script := &scriptedProbe{t: t, results: []uint32{waitAcquired, waitTimeout}}
	installProbe(t, script.probe)
	if !AcquireSharedConfig() {
		t.Fatal("启动认领失败")
	}
	if script.calls != 1 {
		t.Fatalf("认领试探了 %d 次，想要 1 次", script.calls)
	}
	for i := 0; i < 3; i++ {
		if !SharedConfigWritable() {
			t.Fatalf("第 %d 次追问被判成不能写", i+1)
		}
	}
	if script.calls != 1 {
		t.Fatalf("持有者身份确定后仍试探了 %d 次，想要维持 1 次", script.calls)
	}
}

// TestAbandonedLockCountsAsOwnership：Windows 在持有者进程被杀掉时把互斥量标成
// abandoned，并把所有权交给下一个等到它的人。这一档必须算「拿到了」，否则
// 从任务管理器里杀掉一份之后，剩下的那份永远存不了。
func TestAbandonedLockCountsAsOwnership(t *testing.T) {
	_, appDir := redirectAppData(t)
	installProbe(t, (&scriptedProbe{t: t, results: []uint32{waitAbandoned}}).probe)
	if !AcquireSharedConfig() {
		t.Fatal("WAIT_ABANDONED 没被认成拿到锁")
	}
	if err := SaveAppSettings(AppSettings{Theme: ThemeLight}); err != nil {
		t.Fatalf("abandoned 接管后保存失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(appDir, AppSettingsFileName)); err != nil {
		t.Fatalf("abandoned 接管后偏好没落盘: %v", err)
	}
}

// TestReleaseResetsClaim 钉退出路径：ReleaseSharedConfig 之后状态回到「没认领过」，
// 后续写入不再被这条状态拦住。cmd/studio 的退出序依赖它把包级状态清干净。
func TestReleaseResetsClaim(t *testing.T) {
	redirectAppData(t)
	installProbe(t, (&scriptedProbe{t: t, results: []uint32{waitTimeout}}).probe)
	if AcquireSharedConfig() {
		t.Fatal("启动认领结果与脚本不符")
	}
	if SharedConfigWritable() {
		t.Fatal("外人身份下不该放行")
	}
	ReleaseSharedConfig()
	if !SharedConfigWritable() {
		t.Fatal("复位后仍带着「外人」身份")
	}
}
