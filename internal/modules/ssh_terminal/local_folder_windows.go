//go:build windows
// +build windows

package ssh_terminal

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"db_ops_studio/internal/diagnostics"
)

// browseInfo is the Win32 BROWSEINFO structure used by SHBrowseForFolderW.
// It keeps the folder picker dependency-free so the Windows build remains
// CGO-free and compatible with the project's Windows 7 baseline.
type browseInfo struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

const (
	bifReturnOnlyFSDirs = 0x0001
	bifEditBox          = 0x0010
	bifNewDialogStyle   = 0x0040
	bffmInitialized     = 0x0001
	coinitApartment     = 0x0002
)

var (
	shell32              = syscall.NewLazyDLL("shell32.dll")
	shBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	shGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	ole32                = syscall.NewLazyDLL("ole32.dll")
	coTaskMemFree        = ole32.NewProc("CoTaskMemFree")
	coInitializeEx       = ole32.NewProc("CoInitializeEx")
	coUninitialize       = ole32.NewProc("CoUninitialize")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	openProcess          = kernel32.NewProc("OpenProcess")
	waitForSingleObject  = kernel32.NewProc("WaitForSingleObject")
	closeHandle          = kernel32.NewProc("CloseHandle")
	user32               = syscall.NewLazyDLL("user32.dll")
	bringWindowToTop     = user32.NewProc("BringWindowToTop")
	setForegroundWindow  = user32.NewProc("SetForegroundWindow")
	showWindow           = user32.NewProc("ShowWindow")
	setWindowPos         = user32.NewProc("SetWindowPos")
	setActiveWindow      = user32.NewProc("SetActiveWindow")
	setFocus             = user32.NewProc("SetFocus")
	comdlg32             = syscall.NewLazyDLL("comdlg32.dll")
	getOpenFileNameW     = comdlg32.NewProc("GetOpenFileNameW")
	getSaveFileNameW     = comdlg32.NewProc("GetSaveFileNameW")
	commDlgExtendedError = comdlg32.NewProc("CommDlgExtendedError")
)

const (
	processSynchronize = 0x00100000
	waitObject0        = 0x00000000
	waitFailed         = 0xffffffff
	waitInfinite       = 0xffffffff
	swShow             = 5
	hwndTopmost        = ^uintptr(0)
	swpNoSize          = 0x0001
	swpNoMove          = 0x0002
	swpShowWindow      = 0x0040
)

// openFileName mirrors the Win32 OPENFILENAMEW structure. Keep this local so
// the Windows build remains CGO-free and works for both amd64 and 386.
type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

const (
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnFileMustExist   = 0x00001000
	ofnOverwritePrompt = 0x00000002
	ofnExplorer        = 0x00080000
)

// chooseLocalSaveFileProcess 与 chooseLocalFolderProcess 同形：起一个辅助进程跑模态框。
// 差别只在命令行里多带「初始目录 / 初始文件名」，以及子进程用的是 GetSaveFileNameW。
func chooseLocalSaveFileProcess(defaultDir, defaultName string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		diagnostics.Pickerf("save.launch.error stage=executable error=%v", err)
		return "", fmt.Errorf("无法定位程序文件: %w", err)
	}
	started := time.Now()
	pickerArgs := localSavePickerCommandArgs(os.Getpid(), defaultDir, defaultName)
	diagnostics.Pickerf("save.launch.begin exe=%q args=%q", exe, pickerArgs)
	cmd := exec.Command(exe, pickerArgs...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		diagnostics.Pickerf("save.launch.error stage=start elapsed_ms=%d error=%v", time.Since(started).Milliseconds(), err)
		return "", fmt.Errorf("保存对话框进程启动失败: %w", err)
	}
	childPID := cmd.Process.Pid
	diagnostics.Pickerf("save.launch.started child_pid=%d", childPID)
	err = cmd.Wait()
	out := stdout.Bytes()
	diagnostics.Pickerf("save.launch.wait.done child_pid=%d elapsed_ms=%d exit_error=%v stdout_len=%d stderr_len=%d", childPID, time.Since(started).Milliseconds(), err, len(out), stderr.Len())
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			diagnostics.Pickerf("save.launch.failed child_pid=%d stderr=%q", childPID, message)
			return "", fmt.Errorf("保存对话框进程失败: %s", message)
		}
		diagnostics.Pickerf("save.launch.failed child_pid=%d error=%v", childPID, err)
		return "", fmt.Errorf("保存对话框进程失败: %w", err)
	}
	path := strings.TrimRight(string(out), "\r\n")
	if path == "" {
		diagnostics.Pickerf("save.launch.result child_pid=%d result=cancelled", childPID)
	} else {
		diagnostics.Pickerf("save.launch.result child_pid=%d result=selected path_len=%d", childPID, len(path))
	}
	return path, nil
}

// runLocalSavePickerProcess 是辅助进程那一侧：解析请求、跑对话框、把路径写 stdout。
func runLocalSavePickerProcess() int {
	diagnostics.Pickerf("save.process.begin")
	if parentPID, ok := localFolderPickerParentPID(os.Args[1:]); ok {
		if !watchLocalFolderPickerParent(parentPID) {
			diagnostics.Pickerf("save.process.done result=parent_unavailable")
			return 0
		}
	}
	defaultDir, defaultName, _ := localSavePickerRequest(os.Args[1:])
	started := time.Now()
	path, err := chooseLocalSaveFileNative(defaultDir, defaultName)
	if err != nil {
		diagnostics.Pickerf("save.process.done elapsed_ms=%d result=error error=%v", time.Since(started).Milliseconds(), err)
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if path != "" {
		_, _ = fmt.Fprintln(os.Stdout, path)
		diagnostics.Pickerf("save.process.done elapsed_ms=%d result=selected path_len=%d", time.Since(started).Milliseconds(), len(path))
	} else {
		diagnostics.Pickerf("save.process.done elapsed_ms=%d result=cancelled", time.Since(started).Milliseconds())
	}
	return 0
}

// chooseLocalSaveFileNative 跑 GetSaveFileNameW。它与 GetOpenFileNameW **共用**
// OPENFILENAMEW 结构，所以这里只多要一个 proc 定义与一组 flags（覆盖确认＋路径必须存在）。
// 初始文件名按 UTF-16 填进同一个缓冲；取消时返回空串。
func chooseLocalSaveFileNative(defaultDir, defaultName string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	title, err := syscall.UTF16PtrFromString("保存查询结果")
	if err != nil {
		return "", err
	}
	filter := utf16.Encode([]rune("所有文件"))
	filter = append(filter, 0)
	filter = append(filter, utf16.Encode([]rune("*.*"))...)
	filter = append(filter, 0, 0)

	fileBuf := make([]uint16, syscall.MAX_PATH)
	if defaultName != "" {
		encoded := utf16.Encode([]rune(defaultName))
		if len(encoded) >= len(fileBuf) {
			encoded = encoded[:len(fileBuf)-1]
		}
		copy(fileBuf, encoded)
	}
	var initialDir *uint16
	if strings.TrimSpace(defaultDir) != "" {
		if ptr, err := syscall.UTF16PtrFromString(defaultDir); err == nil {
			initialDir = ptr
		}
	}
	ofn := openFileName{
		lStructSize:     uint32(unsafe.Sizeof(openFileName{})),
		hwndOwner:       0,
		lpstrFilter:     &filter[0],
		nFilterIndex:    1,
		lpstrFile:       &fileBuf[0],
		nMaxFile:        uint32(len(fileBuf)),
		lpstrInitialDir: initialDir,
		lpstrTitle:      title,
		flags:           ofnOverwritePrompt | ofnPathMustExist | ofnExplorer,
	}
	ret, _, _ := getSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret == 0 {
		code, _, _ := commDlgExtendedError.Call()
		if code == 0 {
			return "", nil
		}
		return "", errors.New("无法打开另存为对话框")
	}
	return syscall.UTF16ToString(fileBuf), nil
}

// chooseLocalFolderProcess launches the native picker in a separate process.
// Windows runs shell dialogs inside a modal message loop. Keeping that loop
// out of the Gio process avoids making the main window look hung or losing
// its next frame while the dialog is open.
func chooseLocalFolderProcess() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		diagnostics.Pickerf("helper.launch.error stage=executable error=%v", err)
		return "", fmt.Errorf("无法定位程序文件: %w", err)
	}
	started := time.Now()
	pickerArgs := localFolderPickerCommandArgs(os.Getpid())
	diagnostics.Pickerf("helper.launch.begin exe=%q args=%q", exe, pickerArgs)
	cmd := exec.Command(exe, pickerArgs...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		diagnostics.Pickerf("helper.launch.error stage=start elapsed_ms=%d error=%v", time.Since(started).Milliseconds(), err)
		return "", fmt.Errorf("目录选择器进程启动失败: %w", err)
	}
	childPID := cmd.Process.Pid
	diagnostics.Pickerf("helper.launch.started child_pid=%d", childPID)
	err = cmd.Wait()
	out := stdout.Bytes()
	diagnostics.Pickerf("helper.launch.wait.done child_pid=%d elapsed_ms=%d exit_error=%v stdout_len=%d stderr_len=%d", childPID, time.Since(started).Milliseconds(), err, len(out), stderr.Len())
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			diagnostics.Pickerf("helper.launch.failed child_pid=%d stderr=%q", childPID, message)
			return "", fmt.Errorf("目录选择器进程失败: %s", message)
		}
		diagnostics.Pickerf("helper.launch.failed child_pid=%d error=%v", childPID, err)
		return "", fmt.Errorf("目录选择器进程失败: %w", err)
	}
	path := strings.TrimRight(string(out), "\r\n")
	if path == "" {
		diagnostics.Pickerf("helper.launch.result child_pid=%d result=cancelled", childPID)
	} else {
		diagnostics.Pickerf("helper.launch.result child_pid=%d result=selected path_len=%d", childPID, len(path))
	}
	return path, nil
}

// runLocalFolderPickerProcess opens the native Windows folder picker. An
// empty path means the user cancelled the dialog.
func runLocalFolderPickerProcess() int {
	diagnostics.Pickerf("helper.process.begin")
	if parentPID, ok := localFolderPickerParentPID(os.Args[1:]); ok {
		if !watchLocalFolderPickerParent(parentPID) {
			diagnostics.Pickerf("helper.process.done result=parent_unavailable")
			return 0
		}
	}
	started := time.Now()
	path, err := chooseLocalFolderNative()
	if err != nil {
		diagnostics.Pickerf("helper.process.done elapsed_ms=%d result=error error=%v", time.Since(started).Milliseconds(), err)
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if path != "" {
		_, _ = fmt.Fprintln(os.Stdout, path)
		diagnostics.Pickerf("helper.process.done elapsed_ms=%d result=selected path_len=%d", time.Since(started).Milliseconds(), len(path))
	} else {
		diagnostics.Pickerf("helper.process.done elapsed_ms=%d result=cancelled", time.Since(started).Milliseconds())
	}
	return 0
}

// watchLocalFolderPickerParent prevents an orphaned SHBrowseForFolderW modal
// loop. The GUI exits with os.Exit after its window is destroyed, so the
// helper cannot rely on parent-side defers to clean it up. A process handle is
// tied to the original parent process object and remains reliable even if its
// PID is later reused.
func watchLocalFolderPickerParent(parentPID uint32) bool {
	handle, _, callErr := openProcess.Call(processSynchronize, 0, uintptr(parentPID))
	if handle == 0 {
		diagnostics.Pickerf("helper.parent.watch.error parent_pid=%d error=%v", parentPID, callErr)
		return false
	}
	diagnostics.Pickerf("helper.parent.watch.begin parent_pid=%d", parentPID)
	go func() {
		status, _, waitErr := waitForSingleObject.Call(handle, waitInfinite)
		closeHandle.Call(handle)
		if status == waitObject0 {
			diagnostics.Pickerf("helper.parent.exit parent_pid=%d action=terminate", parentPID)
			os.Exit(0)
		}
		diagnostics.Pickerf("helper.parent.watch.error parent_pid=%d status=%#x error=%v action=terminate", parentPID, status, waitErr)
		// A failed wait means the helper can no longer prove that its owner is
		// alive. Terminate rather than leave the modal picker behind.
		os.Exit(0)
	}()
	return true
}

// chooseLocalFolderNative opens the native Windows folder picker. It is called
// only by the isolated helper process.
func chooseLocalFolderNative() (string, error) {
	started := time.Now()
	diagnostics.Pickerf("native.begin")
	// Keep the modal Win32 picker on its own apartment thread. The caller
	// invokes this function asynchronously so Gio's frame loop stays live.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	comHR, _, _ := coInitializeEx.Call(0, coinitApartment) // COINIT_APARTMENTTHREADED
	diagnostics.Pickerf("native.com.initialize hr=%#x", comHR)
	if comHR == 0 || comHR == 1 { // S_OK or S_FALSE
		defer coUninitialize.Call()
	} else {
		diagnostics.Pickerf("native.com.initialize.warning hr=%#x", comHR)
	}

	title, err := syscall.UTF16PtrFromString("选择本地目录")
	if err != nil {
		return "", err
	}
	displayName := make([]uint16, syscall.MAX_PATH)
	bi := browseInfo{
		// Do not use the Gio HWND as owner here. SHBrowseForFolderW is modal,
		// but it runs on this worker thread while Gio owns a different native
		// window thread. A cross-thread owner can disable the Gio window while
		// the picker is hidden behind it, which looks like an application hang.
		// A nil owner keeps the picker independent; the callback brings it to
		// the foreground once Windows creates it.
		hwndOwner:      0,
		pszDisplayName: &displayName[0],
		lpszTitle:      title,
		ulFlags:        bifReturnOnlyFSDirs | bifEditBox | bifNewDialogStyle,
		lpfn:           folderPickerCallback,
	}

	diagnostics.Pickerf("native.dialog.begin owner=%#x flags=%#x", bi.hwndOwner, bi.ulFlags)
	dialogStarted := time.Now()
	pidl, _, callErr := shBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	diagnostics.Pickerf("native.dialog.end elapsed_ms=%d total_ms=%d pidl=%#x call_error=%v", time.Since(dialogStarted).Milliseconds(), time.Since(started).Milliseconds(), pidl, callErr)
	if pidl == 0 {
		// SHBrowseForFolderW returns a null PIDL for a user cancellation. Do not
		// turn that normal action into an error message in the status bar.
		diagnostics.Pickerf("native.result.cancelled total_ms=%d", time.Since(started).Milliseconds())
		return "", nil
	}
	defer coTaskMemFree.Call(pidl)

	pathBuf := make([]uint16, syscall.MAX_PATH)
	ret, _, err := shGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&pathBuf[0])))
	diagnostics.Pickerf("native.path.resolve ret=%d error=%v", ret, err)
	if ret == 0 {
		if err == nil {
			err = errors.New("无法读取所选本地目录")
		}
		diagnostics.Pickerf("native.result.error total_ms=%d error=%v", time.Since(started).Milliseconds(), err)
		return "", err
	}
	path := syscall.UTF16ToString(pathBuf)
	diagnostics.Pickerf("native.result.selected total_ms=%d path_len=%d", time.Since(started).Milliseconds(), len(path))
	return path, nil
}

// Keep the unexported name available to package-local callers that need the
// native implementation in tests or platform-specific code.
func chooseLocalFolder() (string, error) {
	return chooseLocalFolderNative()
}

// chooseLocalFile opens the native Windows file picker. An empty path means
// the user cancelled the dialog.
func chooseLocalFile() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	title, err := syscall.UTF16PtrFromString("选择本地文件")
	if err != nil {
		return "", err
	}
	filter := utf16.Encode([]rune("所有文件"))
	filter = append(filter, 0)
	filter = append(filter, utf16.Encode([]rune("*.*"))...)
	filter = append(filter, 0, 0)
	fileBuf := make([]uint16, syscall.MAX_PATH)
	ofn := openFileName{
		lStructSize: uint32(unsafe.Sizeof(openFileName{})),
		// Keep the common file picker independent from the Gio HWND for the
		// same reason as the folder picker above.
		hwndOwner:    0,
		lpstrFilter:  &filter[0],
		nFilterIndex: 1,
		lpstrFile:    &fileBuf[0],
		nMaxFile:     uint32(len(fileBuf)),
		lpstrTitle:   title,
		flags:        ofnNoChangeDir | ofnPathMustExist | ofnFileMustExist | ofnExplorer,
	}

	ret, _, _ := getOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret == 0 {
		code, _, _ := commDlgExtendedError.Call()
		if code == 0 {
			return "", nil
		}
		return "", errors.New("无法打开本地文件选择器")
	}
	return syscall.UTF16ToString(fileBuf), nil
}

// folderPickerCallback makes the independent modal dialog visible even when
// Windows initially activates the Gio window that launched the worker.
var folderPickerCallback = syscall.NewCallback(func(hwnd, msg, _, _ uintptr) uintptr {
	if msg == bffmInitialized {
		diagnostics.Pickerf("native.dialog.initialized hwnd=%#x", hwnd)
		// The picker has no cross-process owner, so explicitly make the newly
		// created dialog visible and foreground. Without this, Windows may leave
		// the modal dialog behind the Gio window even though the call succeeded.
		flags := uintptr(swpNoMove | swpNoSize | swpShowWindow)
		showWindow.Call(hwnd, swShow)
		setWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, flags)
		bringWindowToTop.Call(hwnd)
		setForegroundWindow.Call(hwnd)
		setActiveWindow.Call(hwnd)
		setFocus.Call(hwnd)
		diagnostics.Pickerf("native.dialog.foreground hwnd=%#x", hwnd)
	}
	return 0
})
