package theme

// 全局颜色变量：初始取深色色板，运行时可通过 SetMode 在浅/深主题之间整体
// 切换（值由 palette.go 的 applyPalette 统一覆写）。所有组件与视图在每帧
// 绘制时读取这些变量，因此主题切换后下一帧立即全局生效。
//
// 深色取值基准：Material Design 3 Dark Scheme (Baseline)，
// 与 /doc/index.html 原型完全一致。
var (
	ColorSurface                 = DarkPalette().Surface                 // #141218
	ColorSurfaceContainerLow     = DarkPalette().SurfaceContainerLow     // #1D1B20
	ColorSurfaceContainer        = DarkPalette().SurfaceContainer        // #211F26
	ColorSurfaceContainerHigh    = DarkPalette().SurfaceContainerHigh    // #2B2930
	ColorSurfaceContainerHighest = DarkPalette().SurfaceContainerHighest // #36343B

	ColorPrimary              = DarkPalette().Primary              // #D0BCFF
	ColorOnPrimary            = DarkPalette().OnPrimary            // #381E72
	ColorPrimaryContainer     = DarkPalette().PrimaryContainer     // #4F378B
	ColorOnPrimaryContainer   = DarkPalette().OnPrimaryContainer   // #EADDFF
	ColorSecondaryContainer   = DarkPalette().SecondaryContainer   // #4A4458
	ColorOnSecondaryContainer = DarkPalette().OnSecondaryContainer // #E8DEF8

	ColorOutline          = DarkPalette().Outline          // #938F99
	ColorOutlineVariant   = DarkPalette().OutlineVariant   // #49454F
	ColorOnSurface        = DarkPalette().OnSurface        // #E6E1E5
	ColorOnSurfaceVariant = DarkPalette().OnSurfaceVariant // #CAC4D0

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

	// ---- 派生交互色（遮罩 / 悬停 / 终端与编辑器表面 / 选区）----

	ColorScrimDialog      = DarkPalette().ScrimDialog      // 模态弹窗遮罩
	ColorScrimOverlay     = DarkPalette().ScrimOverlay     // 非模态浮层遮罩
	ColorPrimaryHighlight = DarkPalette().PrimaryHighlight // 主色悬停 / 行选中
	ColorPrimarySubtle    = DarkPalette().PrimarySubtle    // 对象树活动节点等弱主色背景
	ColorPrimarySelected  = DarkPalette().PrimarySelected  // 结果集单元格选中
	ColorHoverControl     = DarkPalette().HoverControl     // 标题栏窗口按钮悬停
	ColorTerminalSurface  = DarkPalette().TerminalSurface  // SSH 终端表面
	ColorEditorSurface    = DarkPalette().EditorSurface    // SQL/API 编辑器表面
	ColorTextSelection    = DarkPalette().TextSelection    // 文本选区高亮
)
