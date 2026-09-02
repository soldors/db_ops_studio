package theme

import "image/color"

// Mode 界面配色模式。
type Mode uint8

const (
	ModeDark  Mode = iota // 深色（默认，MD3 Dark Scheme）
	ModeLight             // 浅色（MD3 Light Scheme）
)

// Palette 是一套完整的语义化色板。
// 除既有 M3 角色色外，还包含若干派生色（遮罩、悬停、编辑器表面等），
// 用于替换散落在组件中的硬编码颜色，保证主题切换后整体一致。
type Palette struct {
	Surface                 color.NRGBA
	SurfaceContainerLow     color.NRGBA
	SurfaceContainer        color.NRGBA
	SurfaceContainerHigh    color.NRGBA
	SurfaceContainerHighest color.NRGBA

	Primary              color.NRGBA
	OnPrimary            color.NRGBA
	PrimaryContainer     color.NRGBA
	OnPrimaryContainer   color.NRGBA
	SecondaryContainer   color.NRGBA
	OnSecondaryContainer color.NRGBA

	Outline          color.NRGBA
	OutlineVariant   color.NRGBA
	OnSurface        color.NRGBA
	OnSurfaceVariant color.NRGBA

	Success            color.NRGBA
	SuccessContainer   color.NRGBA
	OnSuccessContainer color.NRGBA
	Warning            color.NRGBA
	WarningContainer   color.NRGBA
	OnWarningContainer color.NRGBA
	Error              color.NRGBA
	ErrorContainer     color.NRGBA
	OnErrorContainer   color.NRGBA
	Info               color.NRGBA
	InfoContainer      color.NRGBA
	OnInfoContainer    color.NRGBA

	// ---- 派生交互色（按模式分别调校）----

	// ScrimDialog 模态确认弹窗背后的全屏遮罩。
	ScrimDialog color.NRGBA
	// ScrimOverlay 非模态浮层（如页签关闭确认）的遮罩。
	ScrimOverlay color.NRGBA
	// PrimaryHighlight 主色低透明悬停/选中背景（图标按钮、DataGrid 行）。
	PrimaryHighlight color.NRGBA
	// PrimarySubtle 更弱的主色背景（对象树活动节点、补全悬浮项）。
	PrimarySubtle color.NRGBA
	// PrimarySelected 较强的主色选中背景（结果集单元格）。
	PrimarySelected color.NRGBA
	// HoverControl 标题栏窗口按钮悬停底色。
	HoverControl color.NRGBA
	// TerminalSurface SSH 终端及其设置页预览使用的表面色。
	// 与编辑器表面分开，避免终端固定深浅模式退化为纯黑/纯白。
	TerminalSurface color.NRGBA
	// EditorSurface SQL/API 多行编辑器内容区表面色。
	EditorSurface color.NRGBA
	// TextSelection 文本选区高亮色。
	TextSelection color.NRGBA
}

// DarkPalette 返回 MD3 Dark 色板，取值与 /doc/index.html 原型完全一致，
// 即项目历史基线配色；派生色沿用各处此前的硬编码值，视觉零回归。
func DarkPalette() Palette {
	return Palette{
		Surface:                 color.NRGBA{R: 0x14, G: 0x12, B: 0x18, A: 0xFF}, // #141218
		SurfaceContainerLow:     color.NRGBA{R: 0x1D, G: 0x1B, B: 0x20, A: 0xFF}, // #1D1B20
		SurfaceContainer:        color.NRGBA{R: 0x21, G: 0x1F, B: 0x26, A: 0xFF}, // #211F26
		SurfaceContainerHigh:    color.NRGBA{R: 0x2B, G: 0x29, B: 0x30, A: 0xFF}, // #2B2930
		SurfaceContainerHighest: color.NRGBA{R: 0x36, G: 0x34, B: 0x3B, A: 0xFF}, // #36343B

		Primary:              color.NRGBA{R: 0xD0, G: 0xBC, B: 0xFF, A: 0xFF}, // #D0BCFF
		OnPrimary:            color.NRGBA{R: 0x38, G: 0x1E, B: 0x72, A: 0xFF}, // #381E72
		PrimaryContainer:     color.NRGBA{R: 0x4F, G: 0x37, B: 0x8B, A: 0xFF}, // #4F378B
		OnPrimaryContainer:   color.NRGBA{R: 0xEA, G: 0xDD, B: 0xFF, A: 0xFF}, // #EADDFF
		SecondaryContainer:   color.NRGBA{R: 0x4A, G: 0x44, B: 0x58, A: 0xFF}, // #4A4458
		OnSecondaryContainer: color.NRGBA{R: 0xE8, G: 0xDE, B: 0xF8, A: 0xFF}, // #E8DEF8

		Outline:          color.NRGBA{R: 0x93, G: 0x8F, B: 0x99, A: 0xFF}, // #938F99
		OutlineVariant:   color.NRGBA{R: 0x49, G: 0x45, B: 0x4F, A: 0xFF}, // #49454F
		OnSurface:        color.NRGBA{R: 0xE6, G: 0xE1, B: 0xE5, A: 0xFF}, // #E6E1E5
		OnSurfaceVariant: color.NRGBA{R: 0xCA, G: 0xC4, B: 0xD0, A: 0xFF}, // #CAC4D0

		Success:            color.NRGBA{R: 0xA6, G: 0xE3, B: 0xA1, A: 0xFF}, // #A6E3A1
		SuccessContainer:   color.NRGBA{R: 0x1E, G: 0x46, B: 0x20, A: 0xFF}, // #1E4620
		OnSuccessContainer: color.NRGBA{R: 0xC8, G: 0xE6, B: 0xC9, A: 0xFF}, // #C8E6C9
		Warning:            color.NRGBA{R: 0xFF, G: 0xD9, B: 0x66, A: 0xFF}, // #FFD966
		WarningContainer:   color.NRGBA{R: 0xFF, G: 0xD9, B: 0x66, A: 0x33}, // rgba(255,217,102,0.2)
		OnWarningContainer: color.NRGBA{R: 0xFF, G: 0xD9, B: 0x66, A: 0xFF}, // #FFD966
		Error:              color.NRGBA{R: 0xF2, G: 0xB8, B: 0xB5, A: 0xFF}, // #F2B8B5
		ErrorContainer:     color.NRGBA{R: 0x8C, G: 0x1D, B: 0x18, A: 0xFF}, // #8C1D18
		OnErrorContainer:   color.NRGBA{R: 0xF9, G: 0xDE, B: 0xDC, A: 0xFF}, // #F9DEDC
		Info:               color.NRGBA{R: 0x89, G: 0xB4, B: 0xFA, A: 0xFF}, // #89B4FA
		InfoContainer:      color.NRGBA{R: 0x89, G: 0xB4, B: 0xFA, A: 0x33}, // rgba(137,180,250,0.2)
		OnInfoContainer:    color.NRGBA{R: 0x89, G: 0xB4, B: 0xFA, A: 0xFF}, // #89B4FA

		ScrimDialog:      color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x80},
		ScrimOverlay:     color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x60},
		PrimaryHighlight: color.NRGBA{R: 0xD0, G: 0xBC, B: 0xFF, A: 0x24},
		PrimarySubtle:    color.NRGBA{R: 0xD0, G: 0xBC, B: 0xFF, A: 0x1F},
		PrimarySelected:  color.NRGBA{R: 0xD0, G: 0xBC, B: 0xFF, A: 0x38},
		HoverControl:     color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x14}, // rgba(255,255,255,0.08)
		TerminalSurface:  color.NRGBA{R: 0x21, G: 0x1F, B: 0x26, A: 0xFF}, // #211F26
		EditorSurface:    color.NRGBA{R: 0x0D, G: 0x0C, B: 0x11, A: 0xFF}, // #0D0C11
		TextSelection:    color.NRGBA{R: 0x89, G: 0xB4, B: 0xFA, A: 0x66},
	}
}

// LightPalette 返回 MD3 Light 基线紫色系浅色色板，
// 与深色版同源色调，保证品牌观感一致。
func LightPalette() Palette {
	return Palette{
		Surface:                 color.NRGBA{R: 0xFE, G: 0xF7, B: 0xFF, A: 0xFF}, // #FEF7FF
		SurfaceContainerLow:     color.NRGBA{R: 0xF7, G: 0xF2, B: 0xFA, A: 0xFF}, // #F7F2FA
		SurfaceContainer:        color.NRGBA{R: 0xF3, G: 0xED, B: 0xF7, A: 0xFF}, // #F3EDF7
		SurfaceContainerHigh:    color.NRGBA{R: 0xEC, G: 0xE6, B: 0xF0, A: 0xFF}, // #ECE6F0
		SurfaceContainerHighest: color.NRGBA{R: 0xE6, G: 0xE0, B: 0xE9, A: 0xFF}, // #E6E0E9

		Primary:              color.NRGBA{R: 0x67, G: 0x50, B: 0xA4, A: 0xFF}, // #6750A4
		OnPrimary:            color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}, // #FFFFFF
		PrimaryContainer:     color.NRGBA{R: 0xEA, G: 0xDD, B: 0xFF, A: 0xFF}, // #EADDFF
		OnPrimaryContainer:   color.NRGBA{R: 0x21, G: 0x00, B: 0x5D, A: 0xFF}, // #21005D
		SecondaryContainer:   color.NRGBA{R: 0xE8, G: 0xDE, B: 0xF8, A: 0xFF}, // #E8DEF8
		OnSecondaryContainer: color.NRGBA{R: 0x1D, G: 0x19, B: 0x2B, A: 0xFF}, // #1D192B

		Outline:          color.NRGBA{R: 0x79, G: 0x74, B: 0x7E, A: 0xFF}, // #79747E
		OutlineVariant:   color.NRGBA{R: 0xCA, G: 0xC4, B: 0xD0, A: 0xFF}, // #CAC4D0
		OnSurface:        color.NRGBA{R: 0x1D, G: 0x1B, B: 0x20, A: 0xFF}, // #1D1B20
		OnSurfaceVariant: color.NRGBA{R: 0x49, G: 0x45, B: 0x4F, A: 0xFF}, // #49454F

		Success:            color.NRGBA{R: 0x14, G: 0x6C, B: 0x2E, A: 0xFF}, // #146C2E
		SuccessContainer:   color.NRGBA{R: 0xC4, G: 0xEE, B: 0xD0, A: 0xFF}, // #C4EED0
		OnSuccessContainer: color.NRGBA{R: 0x07, G: 0x27, B: 0x11, A: 0xFF}, // #072711
		Warning:            color.NRGBA{R: 0x7A, G: 0x59, B: 0x00, A: 0xFF}, // #7A5900
		WarningContainer:   color.NRGBA{R: 0xFF, G: 0xDF, B: 0x9E, A: 0xFF}, // #FFDF9E
		OnWarningContainer: color.NRGBA{R: 0x23, G: 0x1A, B: 0x00, A: 0xFF}, // #231A00
		Error:              color.NRGBA{R: 0xB3, G: 0x26, B: 0x1E, A: 0xFF}, // #B3261E
		ErrorContainer:     color.NRGBA{R: 0xF9, G: 0xDE, B: 0xDC, A: 0xFF}, // #F9DEDC
		OnErrorContainer:   color.NRGBA{R: 0x41, G: 0x0E, B: 0x0B, A: 0xFF}, // #410E0B
		Info:               color.NRGBA{R: 0x00, G: 0x61, B: 0xA4, A: 0xFF}, // #0061A4
		InfoContainer:      color.NRGBA{R: 0xD3, G: 0xE4, B: 0xFD, A: 0xFF}, // #D3E4FD
		OnInfoContainer:    color.NRGBA{R: 0x00, G: 0x32, B: 0x60, A: 0xFF}, // #003260

		ScrimDialog:      color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x66},
		ScrimOverlay:     color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x59},
		PrimaryHighlight: color.NRGBA{R: 0x67, G: 0x50, B: 0xA4, A: 0x24},
		PrimarySubtle:    color.NRGBA{R: 0x67, G: 0x50, B: 0xA4, A: 0x1F},
		PrimarySelected:  color.NRGBA{R: 0x67, G: 0x50, B: 0xA4, A: 0x38},
		HoverControl:     color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x14}, // rgba(0,0,0,0.08)
		TerminalSurface:  color.NRGBA{R: 0xF3, G: 0xED, B: 0xF7, A: 0xFF}, // #F3EDF7
		EditorSurface:    color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}, // #FFFFFF
		TextSelection:    color.NRGBA{R: 0x67, G: 0x50, B: 0xA4, A: 0x44},
	}
}

// currentMode 当前生效的配色模式，进程内全局共享。
var currentMode = ModeDark

// CurrentMode 返回当前配色模式。
func CurrentMode() Mode { return currentMode }

// IsDark 报告当前是否为深色主题。
func IsDark() bool { return currentMode == ModeDark }

// SetMode 切换配色模式并同步全部全局颜色变量。
// 相同模式重复调用为空操作。所有视图在绘制时读取全局变量，
// 因此切换后的下一帧整窗生效，无需重建任何组件。
func SetMode(m Mode) {
	if m != ModeDark && m != ModeLight {
		m = ModeDark
	}
	currentMode = m
	applyCurrentPalette()
}

// UseDark 切换到深色主题。
func UseDark() { SetMode(ModeDark) }

// UseLight 切换到浅色主题。
func UseLight() { SetMode(ModeLight) }

func basePaletteOf(m Mode) Palette {
	if m == ModeLight {
		return LightPalette()
	}
	return DarkPalette()
}

// applyPalette 将色板写入包级导出变量（定义见 colors.go）。
func applyPalette(p Palette) {
	ColorSurface = p.Surface
	ColorSurfaceContainerLow = p.SurfaceContainerLow
	ColorSurfaceContainer = p.SurfaceContainer
	ColorSurfaceContainerHigh = p.SurfaceContainerHigh
	ColorSurfaceContainerHighest = p.SurfaceContainerHighest

	ColorPrimary = p.Primary
	ColorOnPrimary = p.OnPrimary
	ColorPrimaryContainer = p.PrimaryContainer
	ColorOnPrimaryContainer = p.OnPrimaryContainer
	ColorSecondaryContainer = p.SecondaryContainer
	ColorOnSecondaryContainer = p.OnSecondaryContainer

	ColorOutline = p.Outline
	ColorOutlineVariant = p.OutlineVariant
	ColorOnSurface = p.OnSurface
	ColorOnSurfaceVariant = p.OnSurfaceVariant

	ColorSuccess = p.Success
	ColorSuccessContainer = p.SuccessContainer
	ColorOnSuccessContainer = p.OnSuccessContainer
	ColorWarning = p.Warning
	ColorWarningContainer = p.WarningContainer
	ColorOnWarningContainer = p.OnWarningContainer
	ColorError = p.Error
	ColorErrorContainer = p.ErrorContainer
	ColorOnErrorContainer = p.OnErrorContainer
	ColorInfo = p.Info
	ColorInfoContainer = p.InfoContainer
	ColorOnInfoContainer = p.OnInfoContainer

	ColorScrimDialog = p.ScrimDialog
	ColorScrimOverlay = p.ScrimOverlay
	ColorPrimaryHighlight = p.PrimaryHighlight
	ColorPrimarySubtle = p.PrimarySubtle
	ColorPrimarySelected = p.PrimarySelected
	ColorHoverControl = p.HoverControl
	ColorTerminalSurface = p.TerminalSurface
	ColorEditorSurface = p.EditorSurface
	ColorTextSelection = p.TextSelection
}
