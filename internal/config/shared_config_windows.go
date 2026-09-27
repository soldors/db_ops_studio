//go:build windows

package config

import (
	"fmt"
	"hash/fnv"

	"golang.org/x/sys/windows"

	"db_ops_studio/internal/diagnostics"
)

// 内核锁的 Windows 实现。用命名互斥量（Mutex）而不是锁文件或者信号量，理由有两条：
//   - 互斥量的所有权绑在进程上：持有者崩溃、被任务管理器杀掉、断电，内核都会把它转成
//     abandoned 并交给下一个等到它的人。锁文件得自己判 PID 活着没有，还会在机器休眠、
//     时钟跳变时判错。
//   - 信号量的计数不随句柄关闭回补，第一个实例若没显式 Release 就把名额永久吃掉了。
//
// 名字放在 Local 命名空间：它是「同一次登录会话内唯一」。跨会话（Global）需要
// SeCreateGlobalPrivilege，而两份程序真跑在不同会话时通常也已经各有一套 %APPDATA%，
// 那种情形本来就不共享这批文件。

// 本文件的两个状态只经 probeSharedConfig / dropSharedConfig 被碰到，而调用方
// （shared_config.go）始终在 sharedConfigMu 下调用它们，所以这里不再单独加锁。
var (
	sharedConfigHandle       windows.Handle
	sharedConfigHandleOpened bool
)

func init() {
	probeSharedConfig = windowsProbeSharedConfig
	dropSharedConfig = windowsDropSharedConfig
}

// sharedConfigLockName 按配置目录算出一个稳定的短名字。
//
// 为什么按目录而不是写死一个串：写死会把「用不同 %APPDATA% 跑的两份」（便携版、
// 以另一个用户身份跑）也判成同一批文件；带目录哈希则只有真共享同一个配置目录的
// 进程互相拦。取哈希而不是整条路径，是因为互斥量名字有长度上限，而域账号的
// %APPDATA% 在重定向下能到几百字符。
func sharedConfigLockName() (string, error) {
	dir, err := EnsureAppDataDir()
	if err != nil {
		return "", err
	}
	sum := fnv.New32a()
	// Write 对 []byte 不会失败（fnv 只在读 io.Reader 出错时才返回错误）。
	_, _ = sum.Write([]byte(dir))
	return fmt.Sprintf(`Local\DBOpsStudio2026-%08x`, sum.Sum32()), nil
}

// noteLockDegraded 把「判不出谁是持有者」这件事记进日志。
//
// 三处降级全都放行写入（见下面的 return waitAcquired），这是有意的：互斥机制自己坏掉
// 时宁可放过一次互相覆盖，也不要把所有保存都拒掉——后者会让用户连改个主题都改不了，
// 而这不是这个功能要解决的问题。但「防护已经没了」必须留下痕迹，否则它会以
// 「一切正常」的样子一直空转到有人丢配置为止。
func noteLockDegraded(stage string, err error) {
	diagnostics.Runtimef("sharedconfig.lock_degraded stage=%s error=%q", stage, fmt.Sprint(err))
}

func windowsProbeSharedConfig() uint32 {
	if !sharedConfigHandleOpened {
		name, err := sharedConfigLockName()
		if err != nil {
			noteLockDegraded("name", err)
			return waitAcquired
		}
		ptr, err := windows.UTF16PtrFromString(name)
		if err != nil {
			noteLockDegraded("encode", err)
			return waitAcquired
		}
		handle, err := windows.CreateMutex(nil, false, ptr)
		if err != nil {
			noteLockDegraded("create", err)
			return waitAcquired
		}
		sharedConfigHandle = handle
		sharedConfigHandleOpened = true
	}
	// 0 超时＝「只看一眼，不等」。CreateMutex 只能告出 ERROR_ALREADY_EXISTS，
	// 分不清对方是活着还是刚死掉；等待结果能分出 WAIT_TIMEOUT 与 WAIT_ABANDONED。
	// 已经自己持有时的递归等待也回 WAIT_OBJECT_0，所以本进程第二次试探必然是「有权写」。
	event, err := windows.WaitForSingleObject(sharedConfigHandle, 0)
	if err != nil {
		noteLockDegraded("wait", err)
		return waitAcquired
	}
	return event
}

func windowsDropSharedConfig() {
	if !sharedConfigHandleOpened {
		return
	}
	// 先释放所有权再关句柄：只关句柄时内核也会回收，但那样留下的是一次隐式释放，
	// 显式 Release 让「同一进程内再次试探」看到的状态更可预期。两个错误都不处理：
	// 这一步只在退出路径上跑，紧接着就是进程结束。
	_ = windows.ReleaseMutex(sharedConfigHandle)
	_ = windows.CloseHandle(sharedConfigHandle)
	sharedConfigHandle = 0
	sharedConfigHandleOpened = false
}
