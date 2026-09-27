package settings

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"

	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/ui/theme"
)

// layoutStorageSettings 是「存储与日志」详情页。与 SSH 页同形：三行一起排，
// 树里点到组内哪个叶子都看到同一页，只有面包屑与副标题跟着换。
func (v *View) layoutStorageSettings(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "查看配置", "配置目录里是加密的偏好与密钥文件，程序不提供解密查看，只把它打开。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutConfigDirRow(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "日志存放位置", "全部诊断日志与 heap 画像的目录；留空回到默认目录。目录在程序启动时读一次，改完要重启程序才全量生效。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutLogDirRow(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "API 调试日志", "把 API 请求与响应的摘要按月写进日志目录下的 api-debug-YYYYMM.log。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutAPIDebugLog(gtx, th)
		}),
	)
}

// layoutConfigDirRow 只读展示配置目录的真身，右侧给一颗「打开」按钮。
// 刻意不做成输入框：这个路径由 config.AppDataDir 算出来，手改它等于让程序
// 读不到自己的配置——想换地方该改设置里的日志目录，那一格才真的有第二套取值。
func (v *View) layoutConfigDirRow(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	dir, err := config.AppDataDir()
	if v.openConfigDirBtn != nil {
		v.openConfigDirBtn.Disabled = err != nil || dir == ""
	}
	shown := dir
	if shown == "" {
		shown = "拿不到配置目录"
		if err != nil {
			shown += "：" + err.Error()
		}
	}
	// MaxLines=1 时 Gio 自己补省略号（v0.6.0 没有 material.Ellipsis）。
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, shown)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(11)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if v.openConfigDirBtn == nil {
				return gio.Dimensions{}
			}
			return v.openConfigDirBtn.Layout(gtx, th)
		}),
	)
}

// layoutLogDirRow 是「日志存放位置」那一格：手打与点按钮选目录汇到同一条
// 校验+落盘路径上（选目录只负责回填编辑框，见 NewView 里的 logDirFolder）。
func (v *View) layoutLogDirRow(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.logDirBrowseBtn != nil {
		v.logDirBrowseBtn.Disabled = v.folderPickerBusy()
	}
	current := strings.TrimSpace(v.logDirPath.Editor.Text())
	if current != v.logDirPathLast {
		v.logDirPathLast = current
		v.commitLogDir(current)
	}
	// 与 SSH 下载路径同宽：那一行的输入框需要留出手打的余量。
	rowWidth := gtx.Constraints.Max.X
	if rowWidth <= 0 {
		rowWidth = gtx.Constraints.Min.X
	}
	if rowWidth > 1 {
		rowWidth /= 2
		gtx.Constraints.Min.X = rowWidth
		gtx.Constraints.Max.X = rowWidth
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return v.logDirPath.Layout(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if v.logDirBrowseBtn == nil {
				return gio.Dimensions{}
			}
			return v.logDirBrowseBtn.Layout(gtx, th)
		}),
	)
}

// commitLogDir 校验并落盘。校验不过时把编辑框退回偏好里的值——留着那串写不进
// 磁盘的路径，格子和偏好就在互相撒谎，而这一行的缺陷形状恰好是
// 「设置里写着 D:\logs、磁盘上一个字都没有」。
//
// 成功后刻意不调 diagnostics.SetLogDir：八份日志各自在第一次写入时才绑定目录，
// 运行中改一档会让同一批日志分居两处，比全量延后到重启更难查。
func (v *View) commitLogDir(raw string) {
	normalized, err := config.NormalizeLogDir(raw)
	if err != nil {
		diagnostics.Pickerf("settings.detail.storage.log_dir.reject raw_len=%d error=%v", len(raw), err)
		back := v.settings.LogDir
		v.logDirPath.Editor.SetText(back)
		v.logDirPathLast = strings.TrimSpace(back)
		v.setStatus("日志目录不可用，已退回原设置: " + err.Error())
		return
	}
	if normalized == v.settings.LogDir {
		return
	}
	v.settings.LogDir = normalized
	diagnostics.Pickerf("settings.detail.storage.log_dir.persist.begin raw_len=%d normalized_empty=%t", len(raw), normalized == "")
	v.persistSettings("日志目录已保存，重启程序后全量生效", "日志目录已修改，但保存偏好失败: ")
}

// layoutAPIDebugLog 是「API 调试日志」开关。副标题把代价写在脸上：正文按原样
// 明文落盘，医疗现场里那可能就是患者数据。
//
// 与偏好比对而不是与「变化前的格子值」比对（layoutCloseConnections 同形）：格子由
// applyRuntimeSettings 从偏好回灌，任何一侧变化都会在这里收敛。开关推给
// diagnostics 也走那一处回灌，所以即时生效、不用重启，也不需要关掉谁在写的句柄。
func (v *View) layoutAPIDebugLog(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	changed := v.settings.APIDebugLog != v.apiDebugLog.Value
	dims := v.layoutEditorToggle(gtx, th, &v.apiDebugLog, "记录 API 调试日志",
		"请求头与响应头里的凭据会脱敏，正文各截断 16KB 后按明文原样写入，可能含患者数据；用完请关掉。开启即时生效，不用重启。", nil)
	if changed {
		v.settings.APIDebugLog = v.apiDebugLog.Value
		v.applyRuntimeSettings()
		msg := "API 调试日志已关闭"
		if v.apiDebugLog.Value {
			msg = "API 调试日志已开启，正文将明文落盘"
		}
		v.persistSettings(msg, "API 调试日志开关已修改，但保存偏好失败: ")
	}
	return dims
}

// revealDirArgs 把「打开目录」的目标算成 explorer.exe 的参数。
//
// 路径必须是**一个独立的 argv 元素**，不能拼成一条 shell 字符串：这一格的值来自
// 设置里可编辑的目录，名字里带空格、& 或引号时，拼接传参就等于把命令语义交给了路径。
// 空白路径返回 nil，调用方据此拒绝启动。
func revealDirArgs(path string) []string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil
	}
	return []string{filepath.Clean(trimmed)}
}

// openInExplorer 在资源管理器里打开目录。只 Start 不 Wait：explorer.exe 即便
// 成功弹出窗口也会返回非零退出码，等它就等于把「已经打开了」报成失败，
// 而在 UI 线程上等更可能整窗卡住。
func openInExplorer(path string) error {
	args := revealDirArgs(path)
	if args == nil {
		return errors.New("目录为空")
	}
	return exec.Command("explorer.exe", args...).Start()
}

// openConfigDir 是「查看配置」那一颗按钮的动作：把配置目录打开。点击在
// processButtons 里消费，不从 Layout 调用栈里启动进程。
func (v *View) openConfigDir() {
	dir, err := config.AppDataDir()
	if err != nil {
		v.setStatus("拿不到配置目录: " + err.Error())
		diagnostics.Pickerf("settings.storage.open_dir.skip reason=no_app_data_dir error=%v", err)
		return
	}
	if err := openInExplorer(dir); err != nil {
		v.setStatus("打开配置目录失败: " + err.Error())
		diagnostics.Pickerf("settings.storage.open_dir.error error=%v", err)
		return
	}
	v.setStatus("已在资源管理器中打开配置目录")
	diagnostics.Pickerf("settings.storage.open_dir.done path_len=%d", len(dir))
}

// openLogDirPicker 启动日志目录的原生选择框，结果由 Layout 开头的 drain 回收。
func (v *View) openLogDirPicker() {
	v.logDirFolder.begin(v.invalidate, v.setStatus)
}
