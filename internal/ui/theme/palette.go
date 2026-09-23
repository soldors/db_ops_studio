package theme

import "image/color"

// Mode 界面配色模式。
type Mode uint8

const (
	ModeDark  Mode = iota // 深色（默认，Dark Ops 工业曜黑色系）
	ModeLight             // 浅色（Slate Pro 冷灰浅色系）
)

// Palette 是一套完整的语义化色板。
// 深色基准为 Dark Ops 工业级调色板（彻底取代 MD3 泛紫体系），
// 浅色基准为 Slate Pro 冷灰高对比体系；所有组件与视图按帧读取
// colors.go 中的全局变量，主题切换后下一帧整窗生效。
type Palette struct {
	Surface                 color.NRGBA
	SurfaceContainerLow     color.NRGBA
	SurfaceContainer        color.NRGBA
	SurfaceContainerHigh    color.NRGBA
	SurfaceContainerHighest color.NRGBA

	Primary              color.NRGBA
	PrimarySolid         color.NRGBA // 实心主按钮底色（白字 AA 达标档）
	PrimaryBorder        color.NRGBA // 品牌描边：激活导航项/聚焦输入框（品牌色 30%）
	OnPrimary            color.NRGBA
	PrimaryContainer     color.NRGBA
	OnPrimaryContainer   color.NRGBA
	SecondaryContainer   color.NRGBA
	OnSecondaryContainer color.NRGBA

	// Outline 名义上是「描边色」，但在本工程里它承担的是第三级**文字**墨色
	// （弱化文字/占位符/hint/图标）；真正的 1px 细线走 OutlineVariant。
	// 因此它的对比度下限与正文同级，由 TestTextTiersMeetContrastFloor 守门。
	Outline          color.NRGBA
	OutlineVariant   color.NRGBA
	BorderLight      color.NRGBA // 聚焦/激活边框（深 #2A3247 / 浅 #CBD5E1）
	OnSurface        color.NRGBA
	OnSurfaceVariant color.NRGBA
	// Disabled 是第四级、也是最暗的一档墨色，专供禁用控件（Button / IconButton）。
	// 它必须明显弱于 Outline，否则禁用态会看起来像可用——2026-09-23 抬 Outline 时
	// 差点踩进去：那之前禁用态与弱化档共用 ColorOutline，抬完两者对比度几乎相等
	// （6.10 : 6.05），「图标变暗」这个禁用信号就没了。
	// 对比度按 WCAG 1.4.3 豁免（禁用控件不要求），故闸门只守「明显更弱」这一条。
	Disabled color.NRGBA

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

	// 辅助图表色：仅用于数据可视化（热力条渐变、Sparkline 等），
	// 严禁用作交互状态色（状态色由 Success/Warning/Error/Info 独占）。
	Cyan   color.NRGBA
	Purple color.NRGBA

	// ---- 派生交互色（按模式分别调校）----

	// ScrimDialog 模态确认弹窗背后的全屏遮罩。
	ScrimDialog color.NRGBA
	// ScrimOverlay 非模态浮层（如页签关闭确认）的遮罩。
	ScrimOverlay color.NRGBA
	// PrimaryHighlight 品牌色低透明悬停/选中背景（图标按钮、DataGrid 行）。
	PrimaryHighlight color.NRGBA
	// PrimarySubtle 更弱的品牌背景（对象树活动节点、补全悬浮项）。
	PrimarySubtle color.NRGBA
	// PrimaryHeat 行内热力条正常档填充（原型 bg-blue-500/30）。
	PrimaryHeat color.NRGBA
	// WarningHeat 行内热力条告警档填充（原型 bg-amber-500/35，超阈值慢值）。
	WarningHeat color.NRGBA
	// HoverControl 面板悬停底色（标题栏按钮、列表行 hover）。
	HoverControl color.NRGBA
	// TerminalSurface SSH 终端表面色（深色模式固定为工业黑 #050608）。
	TerminalSurface color.NRGBA
	// EditorSurface SQL/API 编辑器内容区表面色。
	EditorSurface color.NRGBA
	// TextSelection 文本选区高亮色。
	TextSelection color.NRGBA
}

// DarkPalette 返回 Dark Ops 工业曜黑色板：冷曜基底 + 品牌蓝 + 独占状态色。
// 色值取自任务书给出的 Dark Ops token 清单；它与原型 db_ops_studio_complete_suite.html
// 的 Tailwind darkops 色阶仅有 5 处差异（surface/card/borderLight/text/muted 各差 2~20
// 个色阶单位）。2026-09-21 已确认：以本清单为准，不强制对齐原型，逐条对照见
// doc/DEVELOPMENT.md 3.3。
func DarkPalette() Palette {
	return Palette{
		Surface:                 color.NRGBA{R: 0x08, G: 0x09, B: 0x0D, A: 0xFF}, // #08090D 窗口最底色
		SurfaceContainerLow:     color.NRGBA{R: 0x0B, G: 0x0C, B: 0x12, A: 0xFF}, // #0B0C12 标题栏/侧边导航
		SurfaceContainer:        color.NRGBA{R: 0x12, G: 0x14, B: 0x1C, A: 0xFF}, // #12141C 卡片/表格容器
		SurfaceContainerHigh:    color.NRGBA{R: 0x18, G: 0x1B, B: 0x26, A: 0xFF}, // #181B26 表头/悬浮行微高亮
		SurfaceContainerHighest: color.NRGBA{R: 0x1F, G: 0x24, B: 0x30, A: 0xFF}, // #1F2430 嵌套浮层

		Primary:              color.NRGBA{R: 0x3B, G: 0x82, B: 0xF6, A: 0xFF}, // #3B82F6 品牌蓝
		PrimarySolid:         color.NRGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0xFF}, // #2563EB 实心按钮（白字 5.2:1）
		PrimaryBorder:        color.NRGBA{R: 0x3B, G: 0x82, B: 0xF6, A: 0x4D}, // 品牌 30% 描边
		OnPrimary:            color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
		PrimaryContainer:     color.NRGBA{R: 0x1E, G: 0x3A, B: 0x5F, A: 0xFF}, // 选中项底（蓝 16% 合成；与 HoverControl #1A202E 拉开 4/26/49）
		OnPrimaryContainer:   color.NRGBA{R: 0x60, G: 0xA5, B: 0xFA, A: 0xFF}, // 激活图标/文字
		SecondaryContainer:   color.NRGBA{R: 0x20, G: 0x26, B: 0x36, A: 0xFF}, // #202636 次级容器/边框调
		OnSecondaryContainer: color.NRGBA{R: 0x94, G: 0xA3, B: 0xB8, A: 0xFF},

		// #8291A7 弱化文字/占位符。原任务书取值 #475569 在卡片底（#12141C）上只有
		// 2.43:1，连 WCAG AA 的一半都不到，实机读起来就是「太淡看不清」；本档承载的
		// 是地址、连接状态、KPI 副行、空态原因这类真话而不是装饰，所以抬到闸门那 9 种
		// 承载面上全部 ≥4.5:1（最差 4.85，落在最亮的一级容器 SurfaceContainerHighest
		// #1F2430 上）。判据见 palette_test.go 的 TestTextTiersMeetContrastFloor。
		Outline:          color.NRGBA{R: 0x82, G: 0x91, B: 0xA7, A: 0xFF},
		OutlineVariant:   color.NRGBA{R: 0x20, G: 0x26, B: 0x36, A: 0xFF}, // #202636 1px 细线边框
		BorderLight:      color.NRGBA{R: 0x2A, G: 0x32, B: 0x47, A: 0xFF}, // #2A3247 聚焦/激活边框
		OnSurface:        color.NRGBA{R: 0xF1, G: 0xF5, B: 0xF9, A: 0xFF}, // #F1F5F9 主要文字
		OnSurfaceVariant: color.NRGBA{R: 0x94, G: 0xA3, B: 0xB8, A: 0xFF}, // #94A3B8 次要文字/表头
		Disabled:         color.NRGBA{R: 0x47, G: 0x55, B: 0x69, A: 0xFF}, // #475569 禁用态墨色（Outline 抬档前的旧值，见 Disabled 字段注释）

		Success:            color.NRGBA{R: 0x10, G: 0xB9, B: 0x81, A: 0xFF}, // #10B981 正常/监听中
		SuccessContainer:   color.NRGBA{R: 0x0F, G: 0x2E, B: 0x23, A: 0xFF},
		OnSuccessContainer: color.NRGBA{R: 0x6E, G: 0xE7, B: 0xB7, A: 0xFF},
		Warning:            color.NRGBA{R: 0xF5, G: 0x9E, B: 0x0B, A: 0xFF}, // #F59E0B 慢查询/高等待
		WarningContainer:   color.NRGBA{R: 0x33, G: 0x24, B: 0x0A, A: 0xFF},
		OnWarningContainer: color.NRGBA{R: 0xFC, G: 0xD3, B: 0x4D, A: 0xFF},
		Error:              color.NRGBA{R: 0xEF, G: 0x44, B: 0x44, A: 0xFF}, // #EF4444 错误/死锁/高危
		ErrorContainer:     color.NRGBA{R: 0x3B, G: 0x11, B: 0x14, A: 0xFF},
		OnErrorContainer:   color.NRGBA{R: 0xF4, G: 0x96, B: 0x96, A: 0xFF},
		Info:               color.NRGBA{R: 0x38, G: 0xBD, B: 0xF8, A: 0xFF}, // #38BDF8 提示/链接
		InfoContainer:      color.NRGBA{R: 0x12, G: 0x30, B: 0x3F, A: 0xFF},
		OnInfoContainer:    color.NRGBA{R: 0x7D, G: 0xD3, B: 0xFC, A: 0xFF},

		Cyan:   color.NRGBA{R: 0x06, G: 0xB6, B: 0xD4, A: 0xFF}, // #06B6D4 图表辅助
		Purple: color.NRGBA{R: 0x8B, G: 0x5C, B: 0xF6, A: 0xFF}, // #8B5CF6 图表辅助

		ScrimDialog:      color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0xCC}, // black/80
		ScrimOverlay:     color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x99},
		PrimaryHighlight: color.NRGBA{R: 0x3B, G: 0x82, B: 0xF6, A: 0x29}, // 品牌 16%
		PrimarySubtle:    color.NRGBA{R: 0x3B, G: 0x82, B: 0xF6, A: 0x1A}, // 品牌 10%
		PrimaryHeat:      color.NRGBA{R: 0x3B, G: 0x82, B: 0xF6, A: 0x4D}, // blue-500/30 热力条
		WarningHeat:      color.NRGBA{R: 0xF5, G: 0x9E, B: 0x0B, A: 0x59}, // amber-500/35 慢值热力条
		HoverControl:     color.NRGBA{R: 0x1A, G: 0x20, B: 0x2E, A: 0xFF}, // #1A202E 面板悬停
		TerminalSurface:  color.NRGBA{R: 0x05, G: 0x06, B: 0x08, A: 0xFF}, // #050608 工业终端黑
		EditorSurface:    color.NRGBA{R: 0x08, G: 0x09, B: 0x0D, A: 0xFF}, // 编辑器用窗口底色
		TextSelection:    color.NRGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0x99}, // blue-600 60%
	}
}

// LightPalette 返回 Slate Pro 冷灰浅色彩色板：无偏色、高对比，
// 边框线条干净锐利，适合白天办公与报表场景。
func LightPalette() Palette {
	return Palette{
		Surface:                 color.NRGBA{R: 0xF8, G: 0xFA, B: 0xFC, A: 0xFF}, // #F8FAFC
		SurfaceContainerLow:     color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
		SurfaceContainer:        color.NRGBA{R: 0xF1, G: 0xF5, B: 0xF9, A: 0xFF}, // #F1F5F9
		SurfaceContainerHigh:    color.NRGBA{R: 0xE8, G: 0xED, B: 0xF3, A: 0xFF},
		SurfaceContainerHighest: color.NRGBA{R: 0xDF, G: 0xE7, B: 0xEF, A: 0xFF},

		Primary:       color.NRGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0xFF}, // #2563EB
		PrimarySolid:  color.NRGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0xFF}, // 实心按钮同色（白字 5.2:1）
		PrimaryBorder: color.NRGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0x4D},
		OnPrimary:     color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
		// 浅色选中底用 blue-200 而不是 blue-100：blue-100(#DBEAFE) 与悬停底
		// HoverControl(#E2E8F0) 只差 14 个色阶单位，两档平铺成整行底色时分不出
		// 「当前值」和「鼠标划过的那一项」。OnPrimaryContainer(#1E40AF) 在它上面
		// 仍有 6.1:1，过 WCAG AA。
		PrimaryContainer:     color.NRGBA{R: 0xBF, G: 0xDB, B: 0xFE, A: 0xFF},
		OnPrimaryContainer:   color.NRGBA{R: 0x1E, G: 0x40, B: 0xAF, A: 0xFF},
		SecondaryContainer:   color.NRGBA{R: 0xE2, G: 0xE8, B: 0xF0, A: 0xFF},
		OnSecondaryContainer: color.NRGBA{R: 0x33, G: 0x41, B: 0x55, A: 0xFF},

		// #556377 弱化文字/占位符。原值 #94A3B8 在卡片底（#F1F5F9）上只有 2.34:1，
		// 与深色档同一处病理；抬到闸门那 9 种承载面上全部 ≥4.5:1（最差 4.89，落在
		// SurfaceContainerHighest #DFE7EF 上）。BorderLight #CBD5E1 只有当文字底时
		// 才不够（4.11），而它在本工程里只作描边、不承载文字。
		Outline:          color.NRGBA{R: 0x55, G: 0x63, B: 0x77, A: 0xFF},
		OutlineVariant:   color.NRGBA{R: 0xE2, G: 0xE8, B: 0xF0, A: 0xFF}, // #E2E8F0
		BorderLight:      color.NRGBA{R: 0xCB, G: 0xD5, B: 0xE1, A: 0xFF}, // #CBD5E1
		OnSurface:        color.NRGBA{R: 0x0F, G: 0x17, B: 0x2A, A: 0xFF}, // #0F172A
		OnSurfaceVariant: color.NRGBA{R: 0x47, G: 0x55, B: 0x69, A: 0xFF},
		Disabled:         color.NRGBA{R: 0x94, G: 0xA3, B: 0xB8, A: 0xFF}, // #94A3B8 禁用态墨色（Outline 抬档前的旧值）

		Success:            color.NRGBA{R: 0x05, G: 0x96, B: 0x69, A: 0xFF},
		SuccessContainer:   color.NRGBA{R: 0xDC, G: 0xFC, B: 0xE7, A: 0xFF},
		OnSuccessContainer: color.NRGBA{R: 0x06, G: 0x5F, B: 0x46, A: 0xFF},
		Warning:            color.NRGBA{R: 0xB4, G: 0x53, B: 0x09, A: 0xFF},
		WarningContainer:   color.NRGBA{R: 0xFE, G: 0xF3, B: 0xC7, A: 0xFF},
		OnWarningContainer: color.NRGBA{R: 0x92, G: 0x40, B: 0x0E, A: 0xFF},
		Error:              color.NRGBA{R: 0xDC, G: 0x26, B: 0x26, A: 0xFF},
		ErrorContainer:     color.NRGBA{R: 0xFE, G: 0xE2, B: 0xE2, A: 0xFF},
		OnErrorContainer:   color.NRGBA{R: 0x99, G: 0x1B, B: 0x1B, A: 0xFF},
		Info:               color.NRGBA{R: 0x02, G: 0x84, B: 0xC7, A: 0xFF},
		InfoContainer:      color.NRGBA{R: 0xE0, G: 0xF2, B: 0xFE, A: 0xFF},
		OnInfoContainer:    color.NRGBA{R: 0x07, G: 0x59, B: 0x85, A: 0xFF},

		Cyan:   color.NRGBA{R: 0x08, G: 0x91, B: 0xB2, A: 0xFF},
		Purple: color.NRGBA{R: 0x7C, G: 0x3A, B: 0xED, A: 0xFF},

		ScrimDialog:      color.NRGBA{R: 0x0F, G: 0x17, B: 0x2A, A: 0x66},
		ScrimOverlay:     color.NRGBA{R: 0x0F, G: 0x17, B: 0x2A, A: 0x40},
		PrimaryHighlight: color.NRGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0x1F},
		PrimarySubtle:    color.NRGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0x14},
		PrimaryHeat:      color.NRGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0x33}, // 浅底热力条需更淡才不盖过文字
		WarningHeat:      color.NRGBA{R: 0xB4, G: 0x53, B: 0x09, A: 0x3D},
		HoverControl:     color.NRGBA{R: 0xE2, G: 0xE8, B: 0xF0, A: 0xFF},
		TerminalSurface:  color.NRGBA{R: 0xEF, G: 0xF2, B: 0xF7, A: 0xFF}, // #EFF2F7 浅色终端（非纯白）
		EditorSurface:    color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
		TextSelection:    color.NRGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0x59},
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
	ColorPrimarySolid = p.PrimarySolid
	ColorPrimaryBorder = p.PrimaryBorder
	ColorOnPrimary = p.OnPrimary
	ColorPrimaryContainer = p.PrimaryContainer
	ColorOnPrimaryContainer = p.OnPrimaryContainer
	ColorSecondaryContainer = p.SecondaryContainer
	ColorOnSecondaryContainer = p.OnSecondaryContainer

	ColorOutline = p.Outline
	ColorOutlineVariant = p.OutlineVariant
	ColorBorderLight = p.BorderLight
	ColorOnSurface = p.OnSurface
	ColorOnSurfaceVariant = p.OnSurfaceVariant
	ColorDisabled = p.Disabled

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

	ColorCyan = p.Cyan
	ColorPurple = p.Purple

	ColorScrimDialog = p.ScrimDialog
	ColorScrimOverlay = p.ScrimOverlay
	ColorPrimaryHighlight = p.PrimaryHighlight
	ColorPrimarySubtle = p.PrimarySubtle
	ColorPrimaryHeat = p.PrimaryHeat
	ColorWarningHeat = p.WarningHeat
	ColorHoverControl = p.HoverControl
	ColorTerminalSurface = p.TerminalSurface
	ColorEditorSurface = p.EditorSurface
	ColorTextSelection = p.TextSelection
}
