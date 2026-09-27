package settings

import (
	"time"

	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/modules/ssh_terminal"
)

// folderPick 是一次原生目录选择的回传结果：空路径且无错误表示用户按了取消。
type folderPick struct {
	path string
	err  error
}

// folderPicker 是「一行路径 + 一颗选目录图标按钮」的共用接线。
//
// 原生选择框自带模态消息循环，只能从 Layout 调用栈之外启动（processButtons），
// 结果由每帧开头的 drain 回收；SSH 下载目录与日志目录共用这一份接线，
// 而不是各抄一遍 goroutine + channel。
type folderPicker struct {
	// row 只进 diagnostics 日志，用于把两行的事件分开数。
	row    string
	title  string
	ch     chan folderPick
	open   bool
	choose func() (string, error)
	apply  func(string)
	// conflict 由 View 登记时注入：整窗同一时刻只允许挂一个原生模态。
	conflict func() bool
}

func newFolderPicker(row, title string, apply func(string)) *folderPicker {
	return &folderPicker{
		row:    row,
		title:  title,
		ch:     make(chan folderPick, 1),
		choose: ssh_terminal.ChooseLocalFolder,
		apply:  apply,
	}
}

// isOpen 报告这一行自己的选择框是否挂着，布局用它禁用按钮。
func (p *folderPicker) isOpen() bool { return p.open }

// registerFolderPicker 把一行登记进 View，并拿到「别的行是否正挂着模态」的判据。
// 返回入参便于在字段初始化那一行里直接写完。
func (v *View) registerFolderPicker(p *folderPicker) *folderPicker {
	p.conflict = v.folderPickerBusy
	v.folderPickers = append(v.folderPickers, p)
	return p
}

// folderPickerBusy 是「此刻有原生模态挂着吗」的唯一判据：按钮禁用态与 begin 都读它，
// 所以不会出现「按钮还亮着但点了没反应」，也不会两行各起一个 chooseLocalFolder。
func (v *View) folderPickerBusy() bool {
	for _, p := range v.folderPickers {
		if p.open {
			return true
		}
	}
	return false
}

// begin 启动选择任务。invalidate 用来立刻重绘（按钮进禁用态、状态栏给提示），
// 不能在原生模态返回前就返回，否则主窗口会与 Gio 当前帧重叠而卡死。
func (p *folderPicker) begin(invalidate func(), setStatus func(string)) {
	if p.open {
		diagnostics.Pickerf("settings.open.skip row=%s reason=already_open", p.row)
		return
	}
	if p.conflict != nil && p.conflict() {
		diagnostics.Pickerf("settings.open.skip row=%s reason=another_picker_open", p.row)
		return
	}
	choose := p.choose
	usingDefault := choose == nil
	if choose == nil {
		choose = ssh_terminal.ChooseLocalFolder
	}
	p.open = true
	diagnostics.Pickerf("settings.open.begin row=%s using_default=%t channel_ready=%t", p.row, usingDefault, p.ch != nil)
	if setStatus != nil {
		setStatus("正在选择 " + p.title + "…")
	}
	if invalidate != nil {
		invalidate()
	}
	go func() {
		workerStarted := time.Now()
		diagnostics.Pickerf("settings.worker.begin row=%s", p.row)
		path, err := choose()
		diagnostics.Pickerf("settings.worker.done row=%s elapsed_ms=%d path_len=%d err=%v", p.row, time.Since(workerStarted).Milliseconds(), len(path), err)
		if p.ch != nil {
			select {
			case p.ch <- folderPick{path: path, err: err}:
				diagnostics.Pickerf("settings.worker.result.queued row=%s path_len=%d err=%t", p.row, len(path), err != nil)
			default:
				diagnostics.Pickerf("settings.worker.result.dropped row=%s reason=channel_full", p.row)
			}
		} else {
			diagnostics.Pickerf("settings.worker.result.dropped row=%s reason=channel_nil", p.row)
		}
		if invalidate != nil {
			diagnostics.Pickerf("settings.worker.invalidate row=%s", p.row)
			invalidate()
		} else {
			diagnostics.Pickerf("settings.worker.invalidate.skip row=%s reason=nil_callback", p.row)
		}
	}()
}

// drain 每帧回收已完成的选择：只消费不等待，所以原生模态还挂着时这一帧照常布局。
// 成功回填时不写状态栏——落偏好那一半由各自的行在下一步里给结论。
func (p *folderPicker) drain(setStatus func(string)) {
	if p.ch == nil {
		return
	}
	for {
		select {
		case res := <-p.ch:
			p.open = false
			diagnostics.Pickerf("settings.result.received row=%s path_len=%d err=%v", p.row, len(res.path), res.err)
			if res.err != nil {
				if setStatus != nil {
					setStatus("选择 " + p.title + "失败: " + res.err.Error())
				}
				diagnostics.Pickerf("settings.result.failed row=%s", p.row)
				continue
			}
			if res.path == "" {
				diagnostics.Pickerf("settings.result.cancelled row=%s", p.row)
				continue
			}
			if p.apply != nil {
				p.apply(res.path)
			}
			diagnostics.Pickerf("settings.result.applied row=%s path_len=%d", p.row, len(res.path))
		default:
			return
		}
	}
}
