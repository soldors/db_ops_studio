package ssh_terminal

import "strconv"

const localFolderPickerArg = "--dbops-folder-picker"
const localFolderPickerParentArg = "--dbops-picker-parent-pid"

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
// (see settings.View.openSSHFolderPicker for the goroutine + channel pattern).
func ChooseLocalFile() (string, error) {
	return chooseLocalFile()
}

// RunLocalFolderPickerProcess runs the native picker in the helper process
// and writes the selected UTF-8 path to stdout. A zero exit code with no
// output means that the user cancelled the dialog.
func RunLocalFolderPickerProcess() int {
	return runLocalFolderPickerProcess()
}
