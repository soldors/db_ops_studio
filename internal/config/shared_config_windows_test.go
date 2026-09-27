//go:build windows

package config

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// TestSharedConfigLockNameTracksConfigDir 钉住名字的取材：同一个配置目录要每次算出
// 同一个名字（两份程序才能撞到同一把锁），不同目录必须算出不同名字（便携版、
// 以另一个用户身份跑的那些实例本来就不共享这批文件，不该互相拦）。
func TestSharedConfigLockNameTracksConfigDir(t *testing.T) {
	first := t.TempDir()
	t.Setenv("APPDATA", first)
	a, err := sharedConfigLockName()
	if err != nil {
		t.Fatal(err)
	}
	b, err := sharedConfigLockName()
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("同一个目录两次算出不同名字: %q / %q", a, b)
	}
	if !strings.HasPrefix(a, `Local\DBOpsStudio2026-`) {
		t.Fatalf("名字 %q 没带会话内命名空间前缀与程序名", a)
	}

	t.Setenv("APPDATA", t.TempDir())
	c, err := sharedConfigLockName()
	if err != nil {
		t.Fatal(err)
	}
	if a == c {
		t.Fatalf("两个不同的配置目录算出了同一把锁的名字 %q", c)
	}
}

// TestSharedConfigLockNameSurvivesLongPath 走一遍真实形状：名字要作为 UTF-16 串交给
// CreateMutex，而路径可以很长（域账号的 %APPDATA% 在文件夹重定向下能到几百字符）。
// 定长哈希正是为了这件事——名字过长会被 CreateMutex 拒掉，而那道失败是放行写入的
// （见 noteLockDegraded 的注释），等于防护静默消失。
func TestSharedConfigLockNameSurvivesLongPath(t *testing.T) {
	long := t.TempDir() + strings.Repeat("\\嵌套目录", 40)
	t.Setenv("APPDATA", long)
	name, err := sharedConfigLockName()
	if err != nil {
		t.Fatalf("长路径下取名字失败: %v", err)
	}
	if len(name) > 64 {
		t.Fatalf("名字长度 %d（%q），定长哈希没起作用", len(name), name)
	}
	if _, err := windows.UTF16PtrFromString(name); err != nil {
		t.Fatalf("名字在交给 CreateMutex 之前就编不出 UTF-16: %v", err)
	}
}

// TestWindowsProbeTalksToTheRealKernelObject 用真互斥量跑一遍：本进程第一次试探必然
// 拿到锁，之后每次追问也还是拿到（递归所有权）。上面那一组闸门全换了假 probe，
// 只有这一条证明真实现接得上、且「持有者追问自己」不会被判成外人。
//
// 锁名由临时目录里的 APPDATA 算出，所以不会撞上真在运行的那份程序的锁。
func TestWindowsProbeTalksToTheRealKernelObject(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	if got := windowsProbeSharedConfig(); !claimedFromProbe(got) {
		t.Fatalf("第一次试探返回 %#x，想要 WAIT_OBJECT_0 或 WAIT_ABANDONED", got)
	}
	if got := windowsProbeSharedConfig(); !claimedFromProbe(got) {
		t.Fatalf("持有者追问自己返回 %#x，被判成了外人", got)
	}
	windowsDropSharedConfig()
	if sharedConfigHandleOpened {
		t.Fatal("drop 之后句柄状态没清，下一次试探会复用已关闭的句柄")
	}
}

// sharedConfigLockNameUsable 只问「取名字这一步成不成」，不建句柄。
func sharedConfigLockNameUsable() bool {
	_, err := sharedConfigLockName()
	return err == nil
}
