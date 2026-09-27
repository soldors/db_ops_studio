//go:build !windows

package config

func init() {
	// 非 Windows 没有本功能用的命名互斥量。这里恒答「已拿到」，等于不拦任何写入，
	// 与这个功能落地前的行为一致：副本只出 Windows 产物，这一档只求编译得过，
	// 不在此凭空造一套跨平台文件锁。
	probeSharedConfig = func() uint32 { return waitAcquired }
	dropSharedConfig = func() {}
}
