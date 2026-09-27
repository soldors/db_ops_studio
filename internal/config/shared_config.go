package config

import (
	"errors"
	"fmt"
	"sync"
)

// 共享配置的互斥所有权。
//
// 四个状态文件（app_config.key / app_config.enc / 模块的密钥 JSON /
// app_settings.json）都落在同一个 %APPDATA%\DBOpsStudio2026 目录，且都是「整份覆盖」
// 写入。同一台机器开两份程序时，两边各自在内存里改，后按保存的那个会把前一个的结果
// 整份抹掉，而两边都报「已保存」。原子改名只保证不留半份文件，保证不了不丢人的改动。
//
// 这里用一把内核锁标出「哪个实例有权写」：拿到锁的实例照常保存，没拿到的实例在保存
// 时直接返回错误，让设置页那条状态行说实话。没做成「第二个实例不许启动」，因为现场
// 确实有并排开两份的用法（对比两套参数）；被拦的只有共享写入这一件事。

// ErrSharedConfigElsewhere 表示这份共享配置由同机另一个实例持有，本次写入已拒绝。
var ErrSharedConfigElsewhere = errors.New("config: 共享配置正由另一个实例持有，本次未写入")

// 锁的试探结果，取值即 Windows 的 WAIT_*。用 uint32 而不是自定义枚举，是为了让平台
// 文件原样转发 WaitForSingleObject 的返回值——中间不做换算，就不会把
// WAIT_ABANDONED 当成一次失败误判。
const (
	waitAcquired  uint32 = 0x00000000 // WAIT_OBJECT_0
	waitAbandoned uint32 = 0x00000080 // WAIT_ABANDONED：上一个持有者没释放就没了
	waitTimeout   uint32 = 0x00000102 // WAIT_TIMEOUT：还有活着的持有者
)

// probeSharedConfig 试探内核锁：本进程拿到所有权返回 waitAcquired /
// waitAbandoned，锁被别人持有返回 waitTimeout。由平台文件在 init 里赋值，
// 且总是在 sharedConfigMu 下被调用，所以平台侧不必自己护句柄。
var probeSharedConfig func() uint32

// dropSharedConfig 释放并关闭本进程的锁句柄。进程退出时内核本来也会回收，
// 显式调用只是让「同一个进程内再次试探」这件事可控。
var dropSharedConfig func()

var (
	sharedConfigMu sync.Mutex
	// sharedConfigAsked 记录本进程试探过没有。没试探过的一律按「有权写」处理：
	// cmd/themecheck、单测、命令行工具与本地目录选择器子进程都不该被一句
	// 「另一个实例」拦住，而它们本来也到不了设置页。
	sharedConfigAsked bool
	sharedConfigOwner bool
)

// AcquireSharedConfig 在启动早期试探一次锁，返回本实例是否有权写共享配置。
func AcquireSharedConfig() bool {
	sharedConfigMu.Lock()
	defer sharedConfigMu.Unlock()
	sharedConfigAsked = true
	sharedConfigOwner = claimedFromProbe(probeSharedConfigLocked())
	return sharedConfigOwner
}

// SharedConfigWritable 报告现在能不能写共享配置。
//
// 还没拿到锁时每次调用都重新试探一遍：首个实例退出后，留下来的那个应当能自己接管，
// 否则它会永远保存不了——而它此时明明是唯一的一份。试探本身不阻塞（0 超时）。
func SharedConfigWritable() bool {
	sharedConfigMu.Lock()
	defer sharedConfigMu.Unlock()
	if !sharedConfigAsked {
		return true
	}
	if !sharedConfigOwner {
		sharedConfigOwner = claimedFromProbe(probeSharedConfigLocked())
	}
	return sharedConfigOwner
}

// ReleaseSharedConfig 交还本进程的锁。只在退出路径上调用，调完之后状态清零。
func ReleaseSharedConfig() {
	sharedConfigMu.Lock()
	defer sharedConfigMu.Unlock()
	if dropSharedConfig != nil {
		dropSharedConfig()
	}
	sharedConfigAsked = false
	sharedConfigOwner = false
}

func probeSharedConfigLocked() uint32 {
	if probeSharedConfig == nil {
		// 平台文件没注入（理论上不会发生）：按「有权写」处理，理由同
		// sharedConfigAsked 那段——互斥机制自己缺位时不该把所有保存拒掉。
		return waitAcquired
	}
	return probeSharedConfig()
}

// claimedFromProbe 把一次试探的结果折成「本进程现在是不是持有者」。
// waitAbandoned 也算持有：Windows 在持有者进程崩溃或被杀掉时把互斥量标成 abandoned
// 并把所有权交给下一次等到它的人，这正是「上一个实例没了，我来接管」。
func claimedFromProbe(result uint32) bool {
	return result == waitAcquired || result == waitAbandoned
}

// guardSharedWrite 在覆盖某个共享文件之前拦一道，错误里带上文件名，
// 让设置页那行状态文本能直接指出是哪一份没写进去。
func guardSharedWrite(name string) error {
	if SharedConfigWritable() {
		return nil
	}
	return fmt.Errorf("%w（受影响文件：%s）", ErrSharedConfigElsewhere, name)
}
