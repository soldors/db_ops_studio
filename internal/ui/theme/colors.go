package theme

import "image/color"

// 全局颜色变量：初始取深色色板，运行时可通过 SetMode 在浅/深主题之间整体
// 切换（值由 palette.go 的 applyPalette 统一覆写）。所有组件与视图在每帧
// 绘制时读取这些变量，因此主题切换后下一帧立即全局生效。
//
// 深色取值基准：Dark Ops 工业风色板，浅色为 Slate Pro，
// 与 /doc/db_ops_studio_complete_suite.html 原型完全一致。
var (
	ColorSurface                 = DarkPalette().Surface                 // #08090D
	ColorSurfaceContainerLow     = DarkPalette().SurfaceContainerLow     // #0B0C12
	ColorSurfaceContainer        = DarkPalette().SurfaceContainer        // #12141C
	ColorSurfaceContainerHigh    = DarkPalette().SurfaceContainerHigh    // #181B26
	ColorSurfaceContainerHighest = DarkPalette().SurfaceContainerHighest // #1F2430

	ColorPrimary              = DarkPalette().Primary              // #3B82F6
	ColorPrimarySolid         = DarkPalette().PrimarySolid         // #2563EB 实心主按钮
	ColorPrimaryBorder        = DarkPalette().PrimaryBorder        // 品牌 30% 描边（激活/聚焦）
	ColorOnPrimary            = DarkPalette().OnPrimary            // #FFFFFF
	ColorPrimaryContainer     = DarkPalette().PrimaryContainer     // #1E3A5F
	ColorOnPrimaryContainer   = DarkPalette().OnPrimaryContainer   // #60A5FA
	ColorSecondaryContainer   = DarkPalette().SecondaryContainer   // #202636
	ColorOnSecondaryContainer = DarkPalette().OnSecondaryContainer // #94A3B8

	ColorOutline          = DarkPalette().Outline          // #8291A7 第三级文字（弱化/占位）
	ColorOutlineVariant   = DarkPalette().OutlineVariant   // #202636 1px 细线
	ColorOnSurface        = DarkPalette().OnSurface        // #F1F5F9
	ColorOnSurfaceVariant = DarkPalette().OnSurfaceVariant // #94A3B8

	// ColorDisabled 是第四级墨色，只给禁用控件用；它刻意比 ColorOutline 更弱，
	// 「禁用」才不会看起来像「可用」（见 palette.go 的 Disabled 字段注释）。
	ColorDisabled = DarkPalette().Disabled // #475569

	// ColorBorderLight 聚焦/激活边框（比 OutlineVariant 更亮的一档）。
	ColorBorderLight = DarkPalette().BorderLight // #2A3247

	ColorSuccess            = DarkPalette().Success
	ColorSuccessContainer   = DarkPalette().SuccessContainer
	ColorOnSuccessContainer = DarkPalette().OnSuccessContainer
	ColorWarning            = DarkPalette().Warning
	ColorWarningContainer   = DarkPalette().WarningContainer
	ColorOnWarningContainer = DarkPalette().OnWarningContainer
	ColorError              = DarkPalette().Error
	ColorErrorContainer     = DarkPalette().ErrorContainer
	ColorOnErrorContainer   = DarkPalette().OnErrorContainer
	ColorInfo               = DarkPalette().Info
	ColorInfoContainer      = DarkPalette().InfoContainer
	ColorOnInfoContainer    = DarkPalette().OnInfoContainer

	// ColorCyan / ColorPurple 仅用于图表与数据可视化的分类着色，
	// 严禁用作交互状态色（悬停/选中/聚焦一律走 Primary 系列）。
	ColorCyan   = DarkPalette().Cyan   // #06B6D4
	ColorPurple = DarkPalette().Purple // #8B5CF6

	// ---- 派生交互色（遮罩 / 悬停 / 终端与编辑器表面 / 选区）----

	ColorScrimDialog      = DarkPalette().ScrimDialog      // 模态弹窗遮罩
	ColorScrimOverlay     = DarkPalette().ScrimOverlay     // 非模态浮层遮罩
	ColorPrimaryHighlight = DarkPalette().PrimaryHighlight // 主色悬停 / 行选中
	ColorPrimarySubtle    = DarkPalette().PrimarySubtle    // 对象树活动节点等弱主色背景
	ColorPrimaryHeat      = DarkPalette().PrimaryHeat      // 行内热力条正常档
	ColorWarningHeat      = DarkPalette().WarningHeat      // 行内热力条告警档
	ColorHoverControl     = DarkPalette().HoverControl     // 标题栏按钮、列表行悬停底
	ColorTerminalSurface  = DarkPalette().TerminalSurface  // SSH 终端表面
	ColorEditorSurface    = DarkPalette().EditorSurface    // SQL/API 编辑器表面
	ColorTextSelection    = DarkPalette().TextSelection    // 文本选区高亮
)

// WithAlpha 返回颜色的半透明副本，用于原型里的 hairline 描边
// （如状态徽章的 border-emerald-500/20 一类同色系细边）。
func WithAlpha(c color.NRGBA, alpha uint8) color.NRGBA {
	c.A = alpha
	return c
}
