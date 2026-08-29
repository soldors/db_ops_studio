package theme

import (
	"os"
	"path/filepath"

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
	// Material controls and regular application text share one UI typeface.
	// Code editors override this with the user-selected monospace font.
	t.Face = CurrentUIFont().Typeface
	SyncMaterial(t.Theme)
	// 使用应用自己的字体索引目录，避免全局 Gio 缓存被其他程序创建为
	// 只读或不兼容格式后，文字退化成“有宽度但无轮廓”的伪字形。
	fontCacheDir := ""
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		fontCacheDir = filepath.Join(dir, "DBOpsStudio2026", "font-cache")
	}
	t.Shaper = text.NewShaper(text.FontCacheDir(fontCacheDir))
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
