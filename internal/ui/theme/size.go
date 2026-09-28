package theme

import "gioui.org/unit"

// Desktop Compact 尺寸令牌：取值一比一对齐重构原型
// db_ops_studio_complete_suite.html（Tailwind 类 → dp 换算：1 单位 = 4dp）。
//
// 所有视图与组件的尺寸都必须引用这里常量，禁止再出现裸 unit.Dp 字面量，
// 这样密度调整只需改一张表；组件内部通过 gtx.Metric 缩放自动跟随 UIScale/Density。
const (
	// ---- 窗口骨架 ----
	TitleBarHeight  unit.Dp = 40 // header h-10
	NavRailWidth    unit.Dp = 52 // nav rail w-13
	NavItemSize     unit.Dp = 40 // 导航项 40x40
	NavIconSize     unit.Dp = 16 // 导航图标 w-4 h-4
	StatusBarHeight unit.Dp = 24 // 状态栏 h-6
	TabBarHeight    unit.Dp = 36 // 页签栏 h-9
	ToolbarHeight   unit.Dp = 44 // 模块工具栏 h-11
	QuickBarHeight  unit.Dp = 40 // 终端底部快捷命令条 h-10 border-t
	ExecBarHeight   unit.Dp = 40 // SQL 执行条 h-10 border-b bg-darkops-card/40

	// ---- 内容分区 ----
	PaneHeaderHeight  unit.Dp = 36 // 面板小标题（px-3 py-2）
	PaneTabHeight     unit.Dp = 32 // 检视器内页签条（h-8 px-3 border-b）
	SectionHeaderSpac unit.Dp = 8  // 分区之间的竖向间距

	// ---- 控件 ----
	ButtonHeight      unit.Dp = 28 // 常规按钮（h-7）：落在 26~30dp 桌面紧凑区间
	ButtonHeightMini  unit.Dp = 22 // 工具栏内联小按钮（text-[11px] px-2 py-0.5）
	IconButtonSize    unit.Dp = 28
	InputHeight       unit.Dp = 28
	RowHeight         unit.Dp = 26 // 表格数据行：落在 24~28dp 区间
	RowHeightCompact  unit.Dp = 24
	HeaderRowHeight   unit.Dp = 28  // 表头（含大写 10.5sp 标签）
	DropdownRowHeight unit.Dp = 32  // 下拉选项行：等高好算可视行数，超出可用高度时按行滚动
	HeatBarWidth      unit.Dp = 112 // 行内热力条 w-28
	HeatBarHeight     unit.Dp = 20  // 行内热力条 h-5

	// ---- 下拉弹层收口 ----
	// 两者必须一起用：只按行数收口，矮窗口里弹层照样垂到窗口外；只按窗口收口，
	// 高窗口里 40 个库名会铺成一整屏、把工作台全盖住。DropdownAnchorReserve 是
	// 「窗口顶到弹层顶」的保守预留（TitleBar 40 + TabBar 36 + 执行条 40 + 16 余量）：
	// 组件拿不到自己的窗口坐标（见 Theme.Viewport 注释），只能按工具栏这一族锚点
	// 估算。宁可少留两行，也不能让弹层垂出窗口——垂出去的那几行既看不见也滚不到。
	DropdownMaxRows       unit.Dp = 16
	DropdownAnchorReserve unit.Dp = 132

	// ---- 列筛选浮层 ----
	// 面板宽度取 max(FilterPanelMinWidth, 该列宽)：56dp 的窄列装不下输入框与
	// 清除按钮，而 280dp 的宽列里面板比它服务的那一格还窄会显得莫名其妙。
	FilterPanelMinWidth unit.Dp = 200
	FilterTitleHeight   unit.Dp = 20 // 面板小标题带（列名 · 命中 N / M 行）
	FilterRowGap        unit.Dp = 6  // 面板三条横向带之间的间距
	// 生效标记：被筛列表头底边那条 1px 分隔线改画成主色短带的高度。
	// 刻意用色带而不是漏斗图标——图标要占表头宽度，会重演排序箭头挤掉列名那一笔。
	FilterBandHeight unit.Dp = 2

	// ---- 表格列宽 ----
	// 自适应列按内容测量后落在 [ColumnMinWidth, ColumnMaxWidth] 区间：
	// 下限保证表头与拖动仍可辨识，上限保证一列长文本不会把网格撑到无法横向浏览，
	// 超出部分由单元格省略号呈现。
	ColumnMinWidth unit.Dp = 56  // 表头拖动下限，也是自适应列的最窄宽度
	ColumnMaxWidth unit.Dp = 280 // 自适应列默认上限，可按列用 Column.MaxWidth 覆盖
	FlexMinWidth   unit.Dp = 140 // 弹性列在剩余空间之外的保底宽度

	// ---- 内边距 ----
	Pad2  unit.Dp = 2
	Pad4  unit.Dp = 4
	Pad6  unit.Dp = 6
	Pad8  unit.Dp = 8
	Pad10 unit.Dp = 10
	Pad12 unit.Dp = 12
	Pad16 unit.Dp = 16

	// ---- 对象树搜索范围选择器（§6.21.24）----
	// 常规档要装得下「连接内全部库」这种全称；紧凑档只写「全部库」「Schema」两三个字。
	// 面板窄于 MinPanel 时切紧凑档（选择器与输入框同一行，行高不动）。
	ScopeSelectorWidth        unit.Dp = 96
	ScopeSelectorWidthCompact unit.Dp = 64
	ScopeSelectorMinPanel     unit.Dp = 240

	// ---- 圆角 ----
	RadiusSm unit.Dp = 4 // rounded
	RadiusMd unit.Dp = 6 // rounded-md
	RadiusLg unit.Dp = 8 // rounded-lg
	RadiusXl unit.Dp = 12

	// ---- 描边 ----
	// 细线一律 1 物理像素：components.RoundedBordered 用的是 clip.Stroke{Width: 1}，
	// 不随 DPI 加粗。这里刻意不设 BorderWidth 一档——接成 gtx.Dp(BorderWidth) 会让
	// 200% 缩放下所有卡框变成 2px，而 hairline 正是这套界面要的效果。
	ActiveBarWidth unit.Dp = 3 // 选中行左侧 3px 品牌条
)

// 字号令牌：原型正文 12px、表格/次级文字 11px、表头与标签 10~10.5px、
// 指标大数字 20px；单位为 sp，随 UIScale 缩放。
const (
	FontNavLabel unit.Sp = 9    // 导航项文字（原型 text-[9px]）
	FontCaption  unit.Sp = 10   // 表头大写字标、状态栏
	FontLabel    unit.Sp = 10.5 // 分区标签、表头列名、导航文字放大档
	FontSmall    unit.Sp = 11   // 工具栏按钮、热力条数值
	FontTable    unit.Sp = 11.5 // 表格单元格（原型 text-[11.5px]）
	FontBody     unit.Sp = 12   // 正文
	FontSubtitle unit.Sp = 13   // 卡片标题
	FontTitle    unit.Sp = 16   // 页面标题
	FontMetric   unit.Sp = 20   // KPI 大数字（等宽对齐）
)
