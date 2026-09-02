package ssh_terminal

import "testing"

func TestLocalFolderPickerCommandArgsCarryParentPID(t *testing.T) {
	args := localFolderPickerCommandArgs(1234)
	if !IsLocalFolderPickerProcess(args) {
		t.Fatalf("目录选择器参数缺少启动标记: %v", args)
	}
	if got, ok := localFolderPickerParentPID(args); !ok || got != 1234 {
		t.Fatalf("目录选择器父进程 PID=%d, %t，期望 1234, true", got, ok)
	}
}

func TestLocalFolderPickerParentPIDRejectsInvalidValue(t *testing.T) {
	for _, args := range [][]string{
		{localFolderPickerArg},
		{localFolderPickerArg, localFolderPickerParentArg},
		{localFolderPickerArg, localFolderPickerParentArg, "bad"},
		{localFolderPickerArg, localFolderPickerParentArg, "0"},
	} {
		if got, ok := localFolderPickerParentPID(args); ok || got != 0 {
			t.Fatalf("无效父进程参数被接受: args=%v pid=%d ok=%t", args, got, ok)
		}
	}
}
