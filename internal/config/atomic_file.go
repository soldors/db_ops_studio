package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// writeAtomicFile 把 data 落到 path：先写同目录的临时文件，刷盘后再改名覆盖。
//
// 直接用 os.WriteFile 是就地截断重写：进程写到一半被杀掉（崩溃、断电、Windows
// 的关机策略），path 上就留下半新半旧的那一份。对 app_config.enc 来说是一份解不开
// 的密文，对 app_settings.json 是一份解析不动的偏好——而下一次启动这两条都会走到
// 「当作没有配置」的分支，用户看到的就是凭据和偏好一起没了。改名是同一卷上的原子
// 操作，所以读者要么看到完整的旧文件，要么看到完整的新文件，不会有中间态。
//
// 失败时把临时文件删掉：配置目录里躺着几个 .tmp 尾巴没人会知道那是一次没保存成功。
// os.CreateTemp 已经按 0600 建文件，这里不再单独 Chmod。
func writeAtomicFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// preserveUndecodablePrefs 在覆盖偏好文件之前先确认它还能解回 AppSettings。解不
// 动就把原件改名留下（path + ".corrupt"），而不是让这次保存静默把它换掉。
//
// 为什么凭据文件走的是「直接拒绝保存」而偏好文件留一份：凭据没了用户修不回来，
// 只能拒写；偏好文件损坏通常是外部原因（磁盘满、被安全软件截断），程序该继续能用，
// 但那份还能人工抢救的原件不能被静默换掉。判据与 LoadAppSettings 用的是同一个
// Unmarshal，所以「解不回结构」和「语法就不是 JSON」两种情况都能兜住。
// 文件读不出来时不拦这次保存：首次运行本来就没有可留的东西，而真被别的进程锁住的
// 文件也多半改不动名。
func preserveUndecodablePrefs(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var probe AppSettings
	if json.Unmarshal(data, &probe) == nil {
		return nil
	}
	return os.Rename(path, path+".corrupt")
}
