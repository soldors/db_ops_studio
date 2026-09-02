//go:build !windows
// +build !windows

package ssh_terminal

import "errors"

func chooseLocalFile() (string, error) {
	return "", errors.New("当前平台暂不支持原生文件选择")
}

func chooseLocalFolder() (string, error) {
	return "", errors.New("当前平台暂不支持原生目录选择")
}

func chooseLocalFolderProcess() (string, error) {
	return chooseLocalFolder()
}

func runLocalFolderPickerProcess() int {
	return 1
}
