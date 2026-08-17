package theme

import "gioui.org/widget/material"

// Theme 包装 material.Theme，后续在此集中注册内置字体
// (JetBrains Mono / Segoe UI / CJK 回退字体)。
type Theme struct {
	*material.Theme
}

// New 创建一个暗色 M3 主题。
func New() *Theme {
	return &Theme{Theme: material.NewTheme()}
}
