package theme

import (
	"gioui.org/text"
	"gioui.org/widget/material"
)

// Theme 包装 material.Theme，后续在此集中注册内置字体
// (JetBrains Mono / Segoe UI / CJK 回退字体)。
type Theme struct {
	*material.Theme
}

// New 创建主题。若此前调用过 SetMode，将沿用已选定的配色模式。
func New() *Theme {
	t := &Theme{Theme: material.NewTheme()}
	SyncMaterial(t.Theme)
	// 提前初始化文本 shaper，触发一次性的系统字体扫描（Windows 上会遍历
	// C:\Windows\Fonts）。否则首帧排版文本时才扫描，窗口会白屏 1~2 秒。
	t.Shaper = text.NewShaper()
	return t
}

// SyncMaterial 将当前全局色板同步到 material.Theme 的调色板，
// 供少数未显式着色的 material 控件兜底使用。Shell 每帧调用一次。
func SyncMaterial(mt *material.Theme) {
	mt.Palette.Bg = ColorSurface
	mt.Palette.Fg = ColorOnSurface
	mt.Palette.ContrastBg = ColorPrimary
	mt.Palette.ContrastFg = ColorOnPrimary
}
