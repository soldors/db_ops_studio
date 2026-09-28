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

// TestLocalSavePickerArgsRoundTrip 钉住保存框那条命令行的形状：初始目录与预填文件名
// 要能原样回到子进程手里（它们会变成 lpstrInitialDir / lpstrFile），且**不能**被
// folder picker 的判定认领——两个模式共用一条辅助进程链路，认错了就是弹错框。
func TestLocalSavePickerArgsRoundTrip(t *testing.T) {
	args := localSavePickerCommandArgs(4242, `D:\out dir`, "query_1770000000_set2.csv")
	if !IsLocalSavePickerProcess(args) {
		t.Fatal("保存框参数没被 IsLocalSavePickerProcess 认出来")
	}
	if IsLocalFolderPickerProcess(args) {
		t.Fatal("保存框参数被 folder picker 认领了（会弹错框）")
	}
	dir, name, ok := localSavePickerRequest(args)
	if !ok || dir != `D:\out dir` || name != "query_1770000000_set2.csv" {
		t.Fatalf("往返 = (%q,%q,%v)，期望 (D:/out dir, query_1770000000_set2.csv, true)", dir, name, ok)
	}
	if pid, ok := localFolderPickerParentPID(args); !ok || pid != 4242 {
		t.Fatalf("父进程 PID = (%d,%v)，期望 (4242,true)", pid, ok)
	}
	// 空目录/空名字时不该多出参数（免得子进程把空串当成"初始目录是空路径"）。
	bare := localSavePickerCommandArgs(0, "", "")
	dir, name, ok = localSavePickerRequest(bare)
	if !ok || dir != "" || name != "" || len(bare) != 1 {
		t.Fatalf("空请求 = %v → (%q,%q,%v)，期望只有一个模式参数", bare, dir, name, ok)
	}
}
