package settings

import (
	"fmt"
	"strings"

	"gioui.org/font"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

const (
	settingsUIScaleMin        = float32(0.85)
	settingsUIScaleMax        = float32(1.35)
	settingsEditorSizeMin     = float32(10)
	settingsEditorSizeMax     = float32(18)
	settingsSectionWidthMin   = 220
	settingsDetailSelectWidth = 220
)

type settingsNodeID uint8

const (
	nodeAppearance settingsNodeID = iota
	nodeTheme
	nodeAccent
	nodeUIScale
	nodeDensity
	nodeEditor
	nodeFont
	nodeFontSize
	nodeAutoIndent
	nodeWordWrap
	nodeGeneral
	nodeExitConfirm
)

type settingsNodeState struct {
	selected       settingsNodeID
	appearanceOpen bool
	editorOpen     bool
	generalOpen    bool
	clicks         [12]widget.Clickable
}

type accentChoice struct {
	value string
	label string
	click widget.Clickable
}

func (s *settingsNodeState) init() {
	if s.selected == 0 {
		s.selected = nodeTheme
	}
	s.appearanceOpen = true
	s.editorOpen = true
	s.generalOpen = true
}

func (s *settingsNodeState) click(id settingsNodeID) *widget.Clickable {
	return &s.clicks[id]
}

func (s *settingsNodeState) setSelected(id settingsNodeID) {
	s.selected = id
	switch groupOfNode(id) {
	case nodeEditor:
		s.editorOpen = true
	case nodeGeneral:
		s.generalOpen = true
	default:
		s.appearanceOpen = true
	}
}

func (s *settingsNodeState) groupOpen(id settingsNodeID) bool {
	switch id {
	case nodeEditor:
		return s.editorOpen
	case nodeGeneral:
		return s.generalOpen
	default:
		return s.appearanceOpen
	}
}

func groupOfNode(id settingsNodeID) settingsNodeID {
	switch id {
	case nodeEditor, nodeFont, nodeFontSize, nodeAutoIndent, nodeWordWrap:
		return nodeEditor
	case nodeGeneral, nodeExitConfirm:
		return nodeGeneral
	default:
		return nodeAppearance
	}
}

func selectedGroupTitle(id settingsNodeID) string {
	switch groupOfNode(id) {
	case nodeEditor:
		return "编辑器"
	case nodeGeneral:
		return "通用"
	default:
		return "外观"
	}
}

func selectedNodeTitle(id settingsNodeID) string {
	switch id {
	case nodeTheme:
		return "主题"
	case nodeAccent:
		return "强调色"
	case nodeUIScale:
		return "UI缩放"
	case nodeDensity:
		return "界面密度"
	case nodeFont:
		return "字体"
	case nodeFontSize:
		return "字号"
	case nodeAutoIndent:
		return "自动缩进"
	case nodeWordWrap:
		return "自动换行"
	case nodeGeneral:
		return "通用"
	case nodeExitConfirm:
		return "退出确认"
	default:
		return "外观"
	}
}

func selectedNodeHint(id settingsNodeID) string {
	switch id {
	case nodeTheme:
		return "切换浅色 / 深色主题，立即生效。"
	case nodeAccent:
		return "修改全局强调色，影响按钮、选中态和高亮。"
	case nodeUIScale:
		return "整体界面缩放，适合高 DPI 或小屏幕。"
	case nodeDensity:
		return "控制控件间距与布局紧凑度。"
	case nodeFont:
		return "配置编辑器和文本输入框的字体族。"
	case nodeFontSize:
		return "调整代码编辑器字号。"
	case nodeAutoIndent:
		return "在 SQL 编辑器回车时保持当前缩进。"
	case nodeWordWrap:
		return "多行编辑器自动折行显示长文本。"
	case nodeExitConfirm:
		return "关闭程序时显示确认弹窗。"
	default:
		return ""
	}
}

func themeModeFromSetting(value string) theme.Mode {
	if value == config.ThemeLight {
		return theme.ModeLight
	}
	return theme.ModeDark
}

func densityIndex(value string) int {
	switch value {
	case config.DensityCompact:
		return 1
	case config.DensitySpacious:
		return 2
	default:
		return 0
	}
}

func densityValue(index int) string {
	switch index {
	case 1:
		return config.DensityCompact
	case 2:
		return config.DensitySpacious
	default:
		return config.DensityComfortable
	}
}

func fontIndex(value string) int {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case strings.ToLower("JetBrains Mono"):
		return 1
	case strings.ToLower("Cascadia Mono"):
		return 2
	case strings.ToLower("Courier New"):
		return 3
	default:
		return 0
	}
}

func fontValue(index int) string {
	switch index {
	case 1:
		return "JetBrains Mono"
	case 2:
		return "Cascadia Mono"
	case 3:
		return "Courier New"
	default:
		return config.EditorFontConsolas
	}
}

func sliderValue(value, min, max float32) float32 {
	if max <= min {
		return 0
	}
	if value < min {
		value = min
	}
	if value > max {
		value = max
	}
	return (value - min) / (max - min)
}

func sliderActual(value, min, max float32) float32 {
	if max <= min {
		return min
	}
	if value < 0 {
		value = 0
	}
	if value > 1 {
		value = 1
	}
	return min + value*(max-min)
}

func newAccentOptions() []accentChoice {
	return []accentChoice{
		{value: config.AccentPurple, label: "紫"},
		{value: config.AccentBlue, label: "蓝"},
		{value: config.AccentTeal, label: "青"},
		{value: config.AccentGreen, label: "绿"},
		{value: config.AccentOrange, label: "橙"},
		{value: config.AccentRose, label: "玫红"},
	}
}

func (v *View) applyRuntimeSettings() {
	v.settings = v.settings.WithDefaults()
	mode := themeModeFromSetting(v.settings.Theme)
	theme.ApplyPreferences(
		mode,
		v.settings.Accent,
		v.settings.UIScale,
		v.settings.Density,
		v.settings.EditorFont,
		v.settings.EditorFontSize,
		v.settings.EffectiveEditorAutoIndent(),
		v.settings.EditorWordWrap,
	)
	v.confirmOnExit.Value = v.settings.ConfirmOnExit
	v.editorAutoIndent.Value = v.settings.EffectiveEditorAutoIndent()
	v.editorWordWrap.Value = v.settings.EditorWordWrap
	if !v.uiScale.Dragging() {
		v.uiScale.Value = sliderValue(v.settings.EffectiveUIScale(), settingsUIScaleMin, settingsUIScaleMax)
	}
	if !v.editorFontSize.Dragging() {
		v.editorFontSize.Value = sliderValue(v.settings.EffectiveEditorFontSize(), settingsEditorSizeMin, settingsEditorSizeMax)
	}
	if v.densitySelect != nil {
		v.densitySelect.Selected = densityIndex(v.settings.Density)
	}
	if v.fontSelect != nil {
		v.fontSelect.Selected = fontIndex(v.settings.EditorFont)
	}
}

func (v *View) saveSettings() error {
	v.settings = v.settings.WithDefaults()
	return config.SaveAppSettings(v.settings)
}

func (v *View) persistSettings(okMsg, failPrefix string) {
	if err := v.saveSettings(); err != nil {
		v.setStatus(failPrefix + err.Error())
		return
	}
	if okMsg != "" {
		v.setStatus(okMsg)
	}
}

func (v *View) selectSettingsNode(id settingsNodeID) {
	if v.settingsNav.selected != id {
		v.settingsDetailHList.ScrollTo(0)
		v.settingsDetailList.ScrollTo(0)
	}
	v.settingsNav.setSelected(id)
}

func (v *View) currentSettingsGroup() settingsNodeID {
	return groupOfNode(v.settingsNav.selected)
}

func (v *View) layoutSettingsHeader(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return components.IconText(gtx, th, icons.IconNavSettings, unit.Dp(15), theme.ColorPrimary, "设置", unit.Sp(14), theme.ColorOnSurface, unit.Dp(8))
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, "节点配置")
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return lbl.Layout(gtx)
		}),
	)
}

func (v *View) layoutSettingsTree(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	sidebarWidth := gtx.Dp(settingsSectionWidthMin)
	if gtx.Constraints.Max.X >= sidebarWidth {
		gtx.Constraints.Min.X = sidebarWidth
		gtx.Constraints.Max.X = sidebarWidth
	}
	return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(14), Bottom: unit.Dp(14)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					lbl := material.Body1(th.Theme, "设置")
					lbl.Color = theme.ColorOnSurface
					lbl.TextSize = unit.Sp(12)
					lbl.Font.Weight = font.SemiBold
					return lbl.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return v.layoutTreeGroup(gtx, th, nodeAppearance, icons.IconSun, "外观", v.settingsNav.appearanceOpen)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if !v.settingsNav.appearanceOpen {
						return gio.Dimensions{}
					}
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeTheme) }),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeAccent) }),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeUIScale) }),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeDensity) }),
					)
				}),
				gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return v.layoutTreeGroup(gtx, th, nodeEditor, icons.IconCode, "编辑器", v.settingsNav.editorOpen)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if !v.settingsNav.editorOpen {
						return gio.Dimensions{}
					}
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeFont) }),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeFontSize) }),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeAutoIndent) }),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeWordWrap) }),
					)
				}),
				gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					return v.layoutTreeGroup(gtx, th, nodeGeneral, icons.IconNavSettings, "通用", v.settingsNav.generalOpen)
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if !v.settingsNav.generalOpen {
						return gio.Dimensions{}
					}
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTreeLeaf(gtx, th, nodeExitConfirm) }),
					)
				}),
			)
		})
	})
}

func (v *View) layoutTreeGroup(gtx gio.Context, th *theme.Theme, id settingsNodeID, icon, title string, open bool) gio.Dimensions {
	click := v.settingsNav.click(id)
	if click.Clicked(gtx) {
		switch id {
		case nodeAppearance:
			v.settingsNav.appearanceOpen = !v.settingsNav.appearanceOpen
			if v.currentSettingsGroup() != nodeAppearance {
				v.selectSettingsNode(nodeTheme)
			}
		case nodeEditor:
			v.settingsNav.editorOpen = !v.settingsNav.editorOpen
			if v.currentSettingsGroup() != nodeEditor {
				v.selectSettingsNode(nodeFont)
			}
		case nodeGeneral:
			v.settingsNav.generalOpen = !v.settingsNav.generalOpen
			if v.currentSettingsGroup() != nodeGeneral {
				v.selectSettingsNode(nodeExitConfirm)
			}
		}
	}
	selected := v.currentSettingsGroup() == id
	hovered := click.Hovered()
	textCol := theme.ColorOnSurfaceVariant
	iconCol := theme.ColorOnSurfaceVariant
	if selected {
		textCol = theme.ColorPrimary
		iconCol = theme.ColorPrimary
	}
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		content := func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(7), Bottom: unit.Dp(7)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						chevron := icons.IconChevronRight
						if open {
							chevron = icons.IconChevronDown
						}
						return icons.Draw(gtx, chevron, iconCol, unit.Dp(13))
					}),
					gio.Rigid(gio.Spacer{Width: unit.Dp(7)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return icons.Draw(gtx, icon, iconCol, unit.Dp(16))
					}),
					gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, title)
						lbl.Color = textCol
						lbl.TextSize = unit.Sp(11.5)
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}),
				)
			})
		}
		if hovered {
			return components.RoundedBackground(gtx, theme.ColorHoverControl, 7, content)
		}
		return content(gtx)
	})
}

func (v *View) layoutTreeLeaf(gtx gio.Context, th *theme.Theme, id settingsNodeID) gio.Dimensions {
	click := v.settingsNav.click(id)
	if click.Clicked(gtx) {
		v.selectSettingsNode(id)
	}
	selected := v.settingsNav.selected == id
	hovered := click.Hovered()
	textCol := theme.ColorOnSurfaceVariant
	if selected {
		textCol = theme.ColorPrimary
	}
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		content := func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(38), Right: unit.Dp(10), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				lbl := material.Body1(th.Theme, selectedNodeTitle(id))
				lbl.Color = textCol
				lbl.TextSize = unit.Sp(11)
				return lbl.Layout(gtx)
			})
		}
		if selected {
			return components.RoundedBackground(gtx, theme.ColorPrimaryHighlight, 7, content)
		}
		if hovered {
			return components.RoundedBackground(gtx, theme.ColorHoverControl, 7, content)
		}
		return content(gtx)
	})
}

func (v *View) layoutSettingsDetail(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Left: unit.Dp(16), Right: unit.Dp(16), Top: unit.Dp(16), Bottom: unit.Dp(16)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			v.settingsDetailHList.Axis = gio.Horizontal
			hScroll := material.List(th.Theme, &v.settingsDetailHList)
			hScroll.AnchorStrategy = material.Occupy
			hScroll.Track.Color = theme.ColorSurfaceContainerHigh
			hScroll.Indicator.Color = theme.ColorPrimary
			hScroll.Indicator.HoverColor = theme.ColorOnPrimaryContainer
			return hScroll.Layout(gtx, 1, func(gtx gio.Context, index int) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return v.layoutSettingsBreadcrumb(gtx, th)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(12)}.Layout),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						return v.layoutSettingsDetailScroll(gtx, th)
					}),
				)
			})
		})
	})
}

func (v *View) layoutSettingsDetailScroll(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.settingsDetailList.Axis = gio.Vertical
	listStyle := material.List(th.Theme, &v.settingsDetailList)
	listStyle.AnchorStrategy = material.Occupy
	listStyle.Track.Color = theme.ColorSurfaceContainerHigh
	listStyle.Indicator.Color = theme.ColorPrimary
	listStyle.Indicator.HoverColor = theme.ColorOnPrimaryContainer
	return listStyle.Layout(gtx, 1, func(gtx gio.Context, index int) gio.Dimensions {
		return gio.Inset{Right: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			switch v.currentSettingsGroup() {
			case nodeEditor:
				return v.layoutEditorSettings(gtx, th)
			case nodeGeneral:
				return v.layoutGeneralSettings(gtx, th)
			default:
				return v.layoutAppearanceSettings(gtx, th)
			}
		})
	})
}

func (v *View) layoutSettingsBreadcrumb(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	group := selectedGroupTitle(v.settingsNav.selected)
	leaf := selectedNodeTitle(v.settingsNav.selected)
	hint := selectedNodeHint(v.settingsNav.selected)
	title := "设置 / " + group
	if leaf != "" && leaf != group {
		title += " / " + leaf
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, title)
			lbl.Color = theme.ColorPrimary
			lbl.TextSize = unit.Sp(13)
			lbl.Font.Weight = font.SemiBold
			return lbl.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, hint)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return lbl.Layout(gtx)
		}),
	)
}

func (v *View) layoutAppearanceSettings(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "主题", "切换浅色 / 深色界面。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutThemeOptions(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "强调色", "用于按钮、选中态和高亮。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutAccentChoices(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "UI缩放", "调节整体界面大小。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutUIScale(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "界面密度", "调整控件间距与紧凑度。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutDensity(gtx, th) }),
	)
}

func (v *View) layoutEditorSettings(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "字体", "代码编辑器使用所选等宽字体，普通输入框使用统一界面字体。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutFont(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "字号", "仅影响代码编辑器文本大小。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(10)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutEditorFontSize(gtx, th) }),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "自动缩进", "回车时沿用当前行缩进。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutEditorToggle(gtx, th, &v.editorAutoIndent, "自动缩进", "回车时保留当前缩进", func(on bool) {
				if v.settings.EditorAutoIndent == nil || *v.settings.EditorAutoIndent != on {
					v.settings.EditorAutoIndent = config.BoolPtr(on)
					v.applyRuntimeSettings()
					v.persistSettings("", "自动缩进已修改，但保存偏好失败: ")
				}
			})
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(14)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "自动换行", "多行编辑器按窗口宽度折行显示。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutEditorToggle(gtx, th, &v.editorWordWrap, "自动换行", "长行内容按可见宽度折行", func(on bool) {
				if v.settings.EditorWordWrap != on {
					v.settings.EditorWordWrap = on
					v.applyRuntimeSettings()
					v.persistSettings("", "自动换行已修改，但保存偏好失败: ")
				}
			})
		}),
	)
}

func (v *View) layoutGeneralSettings(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSectionHeader(gtx, th, "通用", "保留原有全局偏好。")
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutConfirmOnExit(gtx, th) }),
	)
}

func (v *View) layoutSectionHeader(gtx gio.Context, th *theme.Theme, title, hint string) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, title)
			lbl.Color = theme.ColorPrimary
			lbl.TextSize = unit.Sp(12.5)
			lbl.Font.Weight = font.SemiBold
			return lbl.Layout(gtx)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if hint == "" {
				return gio.Dimensions{}
			}
			lbl := material.Body1(th.Theme, hint)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return lbl.Layout(gtx)
		}),
	)
}

func (v *View) layoutThemeOptions(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutThemeCardSized(gtx, th, 0) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutThemeCardSized(gtx, th, 1) }),
	)
}

func (v *View) layoutThemeCardSized(gtx gio.Context, th *theme.Theme, idx int) gio.Dimensions {
	cardW := gtx.Dp(240)
	gtx.Constraints.Min.X = cardW
	if gtx.Constraints.Max.X > cardW {
		gtx.Constraints.Max.X = cardW
	}
	return v.layoutThemeCard(gtx, th, idx)
}

func (v *View) layoutAccentChoices(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if len(v.accentOptions) == 0 {
		return gio.Dimensions{}
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, v.accentChoiceChildren(gtx, th)...)
}

func (v *View) accentChoiceChildren(gtx gio.Context, th *theme.Theme) []gio.FlexChild {
	children := make([]gio.FlexChild, 0, len(v.accentOptions)*2)
	for i := range v.accentOptions {
		idx := i
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutAccentChoice(gtx, th, idx)
		}))
		if i != len(v.accentOptions)-1 {
			children = append(children, gio.Rigid(gio.Spacer{Width: unit.Dp(10)}.Layout))
		}
	}
	return children
}

func (v *View) layoutAccentChoice(gtx gio.Context, th *theme.Theme, idx int) gio.Dimensions {
	if idx < 0 || idx >= len(v.accentOptions) {
		return gio.Dimensions{}
	}
	opt := &v.accentOptions[idx]
	click := &opt.click
	if click.Clicked(gtx) {
		v.settings.Accent = opt.value
		v.applyRuntimeSettings()
		v.persistSettings("强调色已更新，偏好已保存", "强调色已更新，但保存偏好失败: ")
	}
	selected := v.settings.EffectiveAccent() == opt.value
	bg := theme.AccentColor(theme.CurrentMode(), opt.value)
	border := theme.ColorOutlineVariant
	textCol := theme.ColorOnPrimary
	if selected {
		border = theme.ColorPrimary
	}
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.Card(gtx, bg, border, func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(92)
			gtx.Constraints.Min.Y = gtx.Dp(64)
			return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, opt.label)
						lbl.Color = textCol
						lbl.TextSize = unit.Sp(12)
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(4)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lblText := "点击切换"
						if selected {
							lblText = "当前"
						}
						lbl := material.Body1(th.Theme, lblText)
						lbl.Color = textCol
						lbl.TextSize = unit.Sp(9.5)
						return lbl.Layout(gtx)
					}),
				)
			})
		})
	})
}

func (v *View) layoutUIScale(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.uiScale.Dragging() {
	} else {
		v.uiScale.Value = sliderValue(v.settings.EffectiveUIScale(), settingsUIScaleMin, settingsUIScaleMax)
	}
	current := sliderActual(v.uiScale.Value, settingsUIScaleMin, settingsUIScaleMax)
	if current != v.settings.UIScale {
		v.settings.UIScale = current
		v.applyRuntimeSettings()
		v.persistSettings("", "UI缩放已修改，但保存偏好失败: ")
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(220)
			s := material.Slider(th.Theme, &v.uiScale)
			s.Color = theme.ColorPrimary
			return s.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, fmt.Sprintf("%.2f x", current))
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return lbl.Layout(gtx)
		}),
	)
}

func (v *View) layoutDensity(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.densitySelect == nil {
		return gio.Dimensions{}
	}
	before := v.densitySelect.Selected
	dims := v.densitySelect.Layout(gtx, th)
	if before != v.densitySelect.Selected {
		v.settings.Density = densityValue(v.densitySelect.Selected)
		v.applyRuntimeSettings()
		v.persistSettings("界面密度已更新，偏好已保存", "界面密度已修改，但保存偏好失败: ")
	}
	return dims
}

func (v *View) layoutFont(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.fontSelect == nil {
		return gio.Dimensions{}
	}
	before := v.fontSelect.Selected
	dims := v.fontSelect.Layout(gtx, th)
	if before != v.fontSelect.Selected {
		v.settings.EditorFont = fontValue(v.fontSelect.Selected)
		v.applyRuntimeSettings()
		v.persistSettings("编辑器字体已更新，偏好已保存", "编辑器字体已修改，但保存偏好失败: ")
	}
	return dims
}

func (v *View) layoutEditorFontSize(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.editorFontSize.Dragging() {
	} else {
		v.editorFontSize.Value = sliderValue(v.settings.EffectiveEditorFontSize(), settingsEditorSizeMin, settingsEditorSizeMax)
	}
	current := sliderActual(v.editorFontSize.Value, settingsEditorSizeMin, settingsEditorSizeMax)
	if current != v.settings.EditorFontSize {
		v.settings.EditorFontSize = current
		v.applyRuntimeSettings()
		v.persistSettings("", "字号已修改，但保存偏好失败: ")
	}
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(220)
			s := material.Slider(th.Theme, &v.editorFontSize)
			s.Color = theme.ColorPrimary
			return s.Layout(gtx)
		}),
		gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, fmt.Sprintf("%.1f sp", current))
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return lbl.Layout(gtx)
		}),
	)
}

func (v *View) layoutEditorToggle(gtx gio.Context, th *theme.Theme, state *widget.Bool, label, hint string, onChange func(bool)) gio.Dimensions {
	if state == nil {
		return gio.Dimensions{}
	}
	value := state.Value
	dims := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return material.CheckBox(th.Theme, state, label).Layout(gtx)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			if hint == "" {
				return gio.Dimensions{}
			}
			lbl := material.Body1(th.Theme, hint)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = unit.Sp(10.5)
			return gio.Inset{Left: unit.Dp(32), Top: unit.Dp(2)}.Layout(gtx, lbl.Layout)
		}),
	)
	if state.Value != value {
		onChange(state.Value)
	}
	return dims
}
