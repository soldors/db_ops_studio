package ssh_terminal

import "strconv"

const localFolderPickerArg = "--dbops-folder-picker"
const localFolderPickerParentArg = "--dbops-picker-parent-pid"

// 保存框（另存为）走同一条辅助进程链路：Win32 的 GetSaveFileNameW 与
// GetOpenFileNameW 共用 OPENFILENAMEW，只是换一个 proc 与 flags。
const localSavePickerArg = "--dbops-save-picker"
const localSaveNameArg = "--dbops-save-name"
const localSaveDirArg = "--dbops-save-dir"

func localSavePickerCommandArgs(parentPID int, dir, name string) []string {
	args := []string{localSavePickerArg}
	if parentPID > 0 {
		args = append(args, localFolderPickerParentArg, strconv.Itoa(parentPID))
	}
	if dir != "" {
		args = append(args, localSaveDirArg, dir)
	}
	if name != "" {
		args = append(args, localSaveNameArg, name)
	}
	return args
}

// localSavePickerRequest 从子进程命令行里取回「初始目录 / 初始文件名」。
func localSavePickerRequest(args []string) (dir string, name string, ok bool) {
	for i := 0; i < len(args); i++ {
		if args[i] == localSavePickerArg {
			ok = true
			continue
		}
		if i+1 >= len(args) {
			continue
		}
		switch args[i] {
		case localSaveDirArg:
			dir = args[i+1]
		case localSaveNameArg:
			name = args[i+1]
		}
	}
	return dir, name, ok
}

func localFolderPickerCommandArgs(parentPID int) []string {
	args := []string{localFolderPickerArg}
	if parentPID > 0 {
		args = append(args, localFolderPickerParentArg, strconv.Itoa(parentPID))
	}
	return args
}

func localFolderPickerParentPID(args []string) (uint32, bool) {
	for i := 0; i+1 < len(args); i++ {
		if args[i] != localFolderPickerParentArg {
			continue
		}
		value, err := strconv.ParseUint(args[i+1], 10, 32)
		if err != nil || value == 0 {
			return 0, false
		}
		return uint32(value), true
	}
	return 0, false
}

// IsLocalFolderPickerProcess reports whether the current process was started
// only to host the native folder picker. The main GUI uses this early-exit
// path so the picker cannot share Gio's window message loop.
func IsLocalFolderPickerProcess(args []string) bool {
	for _, arg := range args {
		if arg == localFolderPickerArg {
			return true
		}
	}
	return false
}

// ChooseLocalFolder opens the same native folder picker used by the SFTP
// drawer in an isolated helper process. The call may wait for the user, so
// callers must still run it outside Gio's frame loop.
func ChooseLocalFolder() (string, error) {
	return chooseLocalFolderProcess()
}

// ChooseLocalFile opens the native single-file picker. An empty path with a nil
// error means the user cancelled. Callers must run it outside Gio's frame loop
// (see settings.folderPicker.begin for the goroutine + channel pattern).
func ChooseLocalFile() (string, error) {
	return chooseLocalFile()
}

// RunLocalFolderPickerProcess runs the native picker in the helper process
// and writes the selected UTF-8 path to stdout. A zero exit code with no
// output means that the user cancelled the dialog.
func RunLocalFolderPickerProcess() int {
	return runLocalFolderPickerProcess()
}

// IsLocalSavePickerProcess 报告当前进程是不是「只为了跑另存为对话框」而起的。
// 与 folder picker 同一个理由：模态框不能与 Gio 的消息循环同进程。
func IsLocalSavePickerProcess(args []string) bool {
	for _, arg := range args {
		if arg == localSavePickerArg {
			return true
		}
	}
	return false
}

// ChooseLocalSaveFile 打开原生「另存为」对话框，返回用户选定的完整路径。
// 空路径 + nil error 表示用户取消（调用方据此放弃这次导出，不要偷偷写到别处）。
// 与另外两条一样：调用会等用户，必须放在 Gio 帧循环之外。
func ChooseLocalSaveFile(defaultDir, defaultName string) (string, error) {
	return chooseLocalSaveFileProcess(defaultDir, defaultName)
}

// RunLocalSavePickerProcess 在辅助进程里跑另存为对话框，把选定的 UTF-8 路径写到 stdout。
func RunLocalSavePickerProcess() int {
	return runLocalSavePickerProcess()
}
