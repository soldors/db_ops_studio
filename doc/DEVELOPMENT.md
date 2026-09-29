# DB & Ops Studio 2026 — 开发进度与实现文档（UI 重构副本）

> 文档版本：1.1
> 更新日期：2026-09-25
> 关联文档：`/doc/AGENT.md`（唯一权威开发规范）、`/doc/db_ops_studio_complete_suite.html`（UI 一比一复刻原型）、`/doc/index.html`（早期 MD3 原型，仅作参考不再对齐）

> 本文对应副本版本 **`1.23.0+ui`**（语义化版本，规则见 8.4；2026-09-23 起弃用 `20260903a-ui` 这类日期标记）。本文档描述的是 **UI 重构副本** `d:\Codes\DevTools\db_ops_studio_ui`；发布基线 `d:\Codes\DevTools\db_ops_studio` 的文档保持原样，见下一节。

---

## 〇、双项目定位（必读）

工作区内现在有 **两份完整源码**，职责不同，切勿混改：

| 目录 | 定位 | 允许改动 | 交付物 |
|---|---|---|---|
| `d:\Codes\DevTools\db_ops_studio` | **发布基线（冻结）** | ❌ 不做换肤；仅 2026-09-21 经授权回补了四个交互缺陷（见第十一节 **【基线】** 行），改动尚未提交 | `bin/DbOpsStudio.exe`、`bin/DbOpsStudio-x86.exe`，构建标记 `20260903a`（追认为 `1.0.0`，基线产物与源码里的字符串都不改） |
| `d:\Codes\DevTools\db_ops_studio_ui` | **UI 重构副本（本文档所属）** | ✅ 仅界面层，按原型 1:1 复刻 | `bin/DbOpsStudio.exe`、`bin/DbOpsStudio-x86.exe`，版本见第九节 |

副本由基线目录整体复制而来（含 `.git`，HEAD 与 `origin` 均与基线同源），复制时间 2026-09-21，随后在副本内完成 Dark Ops / Slate Pro 换肤。

**改造边界（红线）**：

1. 业务逻辑零侵入——事件通道（channel drain）、后台 goroutine、互斥锁、数据获取与解析逻辑一律保持原样，只允许改 `Layout(gtx C) D`、主题结构体、尺寸常量（`unit.Dp`/`unit.Sp`）和 `clip`/`paint` 绘制。
2. 原型中存在、当前代码里没有的功能（例如格式化的输出只读面板、SQL 执行计划图、锁等待热力时间线）**先搁置**，不在换肤阶段顺手造数据或造假接口。
3. 旧版泛紫 / MD3 底色（`#141218`、`#D0BCFF`、`#4F378B`、`#f5f3f7` 等）在副本内已彻底肃清，不得回流。

红线之外另有四处**经用户单独授权、按产品/内存需求新增**的例外，都不属于换肤，回并基线时须单独挑拣：
① API 请求收藏的加密持久化（见 6.4）；② 内存削峰改造改到了结果集的持有形状与导出快照（见 3.17，
`applyResult` 不再保留第二份单元格索引）；③ SQL 查询结果集的默认行数上限，改到了读取循环本身（见 3.19）；
④ 「执行存储过程」图形弹窗，新增了一条面向数据库的 SQL 执行路径并替换了右键菜单动作的语义（见 6.3.5）。
除此之外，副本内没有别的改动触碰数据获取、解析或持久化。

**两个可执行文件共用同一个数据目录** `%APPDATA%\DBOpsStudio2026\`（Profile、`app_config.enc`、`history.db`、`app_settings.json`）。因此：

- 不要在两边同时写入同一份历史库；验证时先关掉另一个。
- 副本写入的 `skinVersion=2` 会让基线在下次启动时把自己的外观偏好重置为暗色（数据、字体、下载目录等其他偏好不受影响），这是 `migrateSkinSettings` 的一次性行为，属预期。

**Git 现状（务必先看）**：副本与基线是**同一个仓库的两份工作副本**（`origin=https://github.com/soldors/db_ops_studio.git`，两边 HEAD 都是 `4c73620`）。

- 副本的 Phase 6 改动自 2026-09-21 起**按主题分笔提交在本地分支 `feat/ui-phase6-dark-ops`**（`main` 仍是 `4c73620`，
  一笔都没合入、也没推送），工作区只保留当次未提交的改动。早期文档写的「全部是未提交的工作区状态（35 改 + 8 新增）」
  已经作废；但结论不变——`git checkout -- .`、`git reset --hard`、`git clean -fd` 仍会抹掉工作区里那一笔尚未提交的
  工作，执行前先 `git status` 看清并先提交或另存备份。
- 在副本里 `git push` 会推到与基线相同的远端，需要用户明确授权后才可做；副本的换肤提交放在分支 `feat/ui-phase6-dark-ops`，本地未推送。
- 副本里这 5 个改动**不是** Phase 6 产生的，是从基线脏工作区一起复制过来的：`third_party/gioui/app/internal/windows/windows.go`、`third_party/gioui/app/os_windows.go`、`cmd/studio/window_transitions_windows_test.go`、`third_party/gioui/app/window_mode_windows.go`、`third_party/gioui/app/window_mode_windows_test.go`（窗口生命周期/原生最大化那批），另有从基线继承、现已在副本提交的两份高保真原型 `doc/fluent2.html`、`doc/vscode.html`（基线侧已改为 `.gitignore` 忽略，视觉稿不进发布线）。区分归属时以本节列表为准，勿把它们当作换肤改动回并。**但 `third_party/gioui/app/os_windows.go` 已在副本内被继续改动**（09-23「SSH 终端输入法残留」那一笔，见第十一节），两份 `third_party/gioui` 树现在**只有这一个文件不同**，`diff -rq ../db_ops_studio/third_party/gioui third_party/gioui` 就是这条归属的核对命令；vendored 代码不属于换肤文件，回并时它要走自己的评审，不能跟着 `internal/ui/**` 一起带过去。
- 基线侧自 09-21 起已回补四个交互缺陷，并在 09-22 修掉了 `cmd/themecheck` 长期误报的亮色 FAIL；这些提交都在基线的独立分支 `fix/ui-interaction-backport` 上且**未推送**，`main` 仍等于 `origin/main`，即与已发布产物一致。归属与根因见基线文档第十一节 09-21 / 09-22 各行。

**回并（promote）流程**：副本验收（Win7 SP1 x86/x64 真机 + D3D11 帧率 + `cmd/themecheck` 全绿（当前计数见 8.3）+ `go test ./internal/...`）通过后，把 `internal/ui/**`（含新增 `theme/size.go`、`components/heat_cell.go`、`components/datagrid_sort.go`）、`internal/modules/**/view.go`、`internal/modules/settings/global_settings.go`、`internal/config/appsettings.go`、`internal/version/version.go` 同步回基线（等价于只挑 Phase 6 那批文件做 `git diff` 补丁），**落在基线的新分支上而不是 `main`**（`fix/ui-interaction-backport` 那样的专用分支，与 09-21/09-22 那批回补同处），在基线内重新构建并替换 `bin/`，同时把基线文档的第九节产物表更新；真机验收与发布决策通过后才由该分支合入 `main` 并推送。验收不通过则副本继续迭代，基线产物与代码不动。窗口标题末尾的版本号（基线 `20260903a`，副本见第九节）用于区分两者；回并时必须把副本的号一并带过去并去掉 `+ui` 后缀（见 8.4）。

---

## 一、项目概述

DB & Ops Studio 2026 是一个面向 Windows 7 SP1 ~ Windows 11 的数据库与运维一体化桌面工具，使用 **Go + Gio GUI** 开发，目标为单文件、零依赖、纯 Go 静态编译。

包含 6 大业务模块（导航栏共 8 个入口，另加首页总览与格式化工具）：

1. 首页总览
2. SQL Server 实时跟踪（XEvents）
3. Oracle 性能与会话跟踪
4. SQL 查询分析器
5. REST API 调试器
6. SSH 终端与 SFTP
7. SQL / JSON 格式化
8. 全局连接与凭据配置中心 + 全局设置

---

## 二、设计红线与运行要求

| 项目 | 要求 |
|---|---|
| 运行平台 | Windows 7 SP1 x86/x64 ~ Windows 11 / Windows Server |
| 构建工具链 | **Go 1.20.x**（Go 1.21+ 不保证 Windows 7 支持） |
| 编译参数 | `CGO_ENABLED=0` |
| GUI 引擎 | `gioui.org v0.6.0`（v0.7+ 要求 Go 1.21，不满足 Win7 基线） |
| 渲染后端 | Windows 原生 Direct3D 11 硬件加速 |
| 交付形态 | 单 `.exe`，无 MSVCRT / VCRedist / Oracle Client / Python / Node 依赖 |
| 目标体积 | 20~35 MB |
| 数据目录 | `%APPDATA%\DBOpsStudio2026\` |
| 凭据加密 | AES-256-GCM，写入 `app_config.enc` |
| 历史存储 | 纯 Go SQLite `modernc.org/sqlite`，`internal/db/history.go` 的 `HistoryStore`（**有库无接线**：`OpenHistoryStore`/`Insert`/`Query` 全仓库零生产调用点，`history.db` 目前不会被任何执行路径写入，见 6.8 第 3 节第 3 条） |
| 图标 | Lucide 风格，24×24 视口，线框图标，禁用彩色 Emoji |
| 设计语言 | Dark Ops（工业曜黑）/ Slate Pro（冷灰浅色）双主题高信息密度桌面体系，1:1 对齐 `doc/db_ops_studio_complete_suite.html` |
| 界面密度 | Desktop Compact：按钮 26~30dp、表格行 24~28dp、正文 12sp、表格 11.5sp |

---

## 三、界面主题与 UI 布局规范（Dark Ops / Slate Pro）

界面规格的唯一视觉来源是 `doc/db_ops_studio_complete_suite.html`（Tailwind + 原型 DOM），
所有取值必须在 Go 侧以常量落地，视图代码禁止出现裸色值与裸 `unit.Dp` 字面量。

### 3.1 深色色板 Dark Palette（Dark Ops 工业曜黑）

定义于 `internal/ui/theme/palette.go`，对外以 `internal/ui/theme/colors.go` 的 `ColorXxx`
常量暴露（这些常量是"当前生效主题"的别名，`ApplyMode` 切换时被重写）。

| 用途 | Go Token | 色值 | 说明 |
|---|---|---|---|
| 窗口最底 | `ColorSurface` | `#08090D` | 编辑器/内容区铺底 |
| 标题栏、侧边导航、模块工具栏 | `ColorSurfaceContainerLow` | `#0B0C12` | 一级容器 |
| 卡片、表格容器、执行条 | `ColorSurfaceContainer` | `#12141C` | 二级容器 |
| 表头、悬浮行 | `ColorSurfaceContainerHigh` | `#181B26` | 三级容器 |
| 嵌套浮层 | `ColorSurfaceContainerHighest` | `#1F2430` | 下拉、Tooltip |
| 品牌蓝 | `ColorPrimary` | `#3B82F6` | 图标强调、激活文字 |
| 实心主按钮 | `ColorPrimarySolid` | `#2563EB` | 白字对比度 5.2:1 |
| 品牌描边 | `ColorPrimaryBorder` | `#3B82F6` / 30% | 聚焦、激活边框 |
| SelectBox 下拉选中项底 | `ColorPrimaryContainer` | `#1E3A5F` | 蓝 16% 合成；导航激活用的是 `ColorPrimarySubtle` |
| 导航激活前景 | `ColorOnPrimaryContainer` | `#60A5FA` | 图标 + 文字 |
| 1px 细线边框 | `ColorOutlineVariant` | `#202636` | 所有 `border-b`/`border-r` |
| 聚焦/分隔加强线 | `ColorBorderLight` | `#2A3247` | 输入框、卡片描边 |
| 弱化文字/占位符（第三级文字） | `ColorOutline` | `#8291A7` | 原型 `text-darkops-muted` 为 `#64748B`；2026-09-23 抬档，见 3.21 |
| 主要文字 | `ColorOnSurface` | `#F1F5F9` | 正文、单元格 |
| 次要文字/表头 | `ColorOnSurfaceVariant` | `#94A3B8` | 面板小标题、标签 |
| 禁用态文字/图标（第四级） | `ColorDisabled` | `#475569` | 只给禁用控件；比弱化档更暗，见 3.22 |
| 成功/监听中 | `ColorSuccess` | `#10B981` | 状态徽章 |
| 慢查询/高等待 | `ColorWarning` | `#F59E0B` | 热力告警档 |
| 错误/死锁/高危 | `ColorError` | `#EF4444` | 错误文本、关闭按钮 |
| 提示/链接 | `ColorInfo` | `#38BDF8` | 辅助信息 |
| 图表辅助 | `ColorCyan` / `ColorPurple` | `#06B6D4` / `#8B5CF6` | 仅用于图表配色 |
| 面板悬停 | `ColorHoverControl` | `#1A202E` | 控件 hover；列表行 hover（DataGrid 行、SelectBox 下拉行、页签浮层条目）统一走这一档 |
| 终端表面 | `ColorTerminalSurface` | `#050608` | SSH 终端专用近黑色 |
| 编辑器表面 | `ColorEditorSurface` | `#08090D` | SQL/API/格式化编辑器 |
| 文本选区 | `ColorTextSelection` | `#2563EB` / 60% | gvcode、输入框选区 |
| 模态遮罩 | `ColorScrimDialog` | `#000000` / 80% | `dialog` 背景 |
| 非模态遮罩 | `ColorScrimOverlay` | `#000000` / 60% | 下拉、命令面板 |

热力与弱主色叠加层：`ColorPrimaryHeat`（蓝 30%，正常档热力条）、`ColorWarningHeat`
（琥珀 35%，慢值档）、`ColorPrimaryHighlight`（16%，hover）、`ColorPrimarySubtle`
（10%，树节点活动）。选中档不是叠加层，走不透明的 `ColorPrimaryContainer`（见 3.5.1）。

### 3.2 浅色色板 Light Palette（Slate Pro 冷灰）

与原型 `slatepro` 色阶一致：`ColorSurface` `#F8FAFC`、`ColorSurfaceContainerLow` `#FFFFFF`、
`ColorSurfaceContainer` `#F1F5F9`、`ColorSurfaceContainerHigh` `#E8EDF3`、
`ColorSurfaceContainerHighest` `#DFE7EF`、`ColorPrimary`/`ColorPrimarySolid` `#2563EB`、
`ColorOutlineVariant` `#E2E8F0`、`ColorBorderLight` `#CBD5E1`、`ColorOutline` `#556377`（2026-09-23 抬档，见 3.21）、
`ColorOnSurface` `#0F172A`、`ColorOnSurfaceVariant` `#475569`、`ColorDisabled` `#94A3B8`（禁用态，见 3.22）、
`Success` `#059669` / `Warning` `#B45309` / `Error` `#DC2626` / `Info` `#0284C7`、
`ColorTerminalSurface` `#EFF2F7`（浅色终端刻意避开纯白）、`ColorEditorSurface` `#FFFFFF`。
浅底上的叠加透明度整体下调一档（`PrimaryHeat` 20%、`WarningHeat` 24%、`TextSelection` 35%），
否则热力条与选区会盖过 11.5sp 表格文字。

### 3.3 原型 Tailwind 类 → Go Token 映射（权威对照）

| 原型类 | Go Token | 色值一致性 |
|---|---|---|
| `bg-darkops-bg` | `ColorSurface` | 一致 `#08090D` |
| `bg-darkops-surface`（标题栏/导航/工具栏） | `ColorSurfaceContainerLow` | 原型 `#0F1219`，Go 取任务书 `#0B0C12` |
| `bg-darkops-card`（卡片/表头/执行条） | `ColorSurfaceContainer` | 原型 `#151923`，Go 取任务书 `#12141C` |
| `bg-darkops-hover` | `ColorSurfaceContainerHigh` / `ColorHoverControl` | 一致 `#1A202E` |
| `border-darkops-border` | `ColorOutlineVariant` | 一致 `#202636` |
| `text-darkops-muted` | `ColorOutline` | 原型 `#64748B`、任务书 `#475569` 都太淡（3.86:1 / 2.43:1），2026-09-23 抬到 `#8291A7`，见 3.21 |
| 正文前景 | `ColorOnSurface` | 原型 `#E2E8F0`，Go 取任务书 `#F1F5F9` |
| `bg-blue-500/30`（热力条正常档） | `ColorPrimaryHeat` | 一致 |
| `bg-amber-500/35`（热力条告警档） | `ColorWarningHeat` | 一致 |
| `text-red-500` / `text-emerald-500` / `text-blue-500` | `ColorError` / `ColorSuccess` / `ColorPrimary` | 一致 |

带斜杠的 `bg-darkops-card/40`、`/50`、`/80`、`/90`（执行条、结果表头、浮层）在 Go 侧**不做逐层混合**，
直接落到对应的不透明容器 token（通常是 `ColorSurfaceContainer`）——容器层级差一级已足以分区，
省掉每帧 alpha 合成。真正保留半透明的只有叠加层：热力条填充、文本选区、hover 与「当前行」淡带，
走带 alpha 的 `ColorPrimaryHeat` / `ColorWarningHeat` / `ColorTextSelection` /
`ColorPrimaryHighlight` / `ColorPrimarySubtle`，由 Gio 在合成时混合。**选中档不在这份清单里**：
它是实心的 `ColorPrimaryContainer`，理由见 3.5.1。

**色阶取舍已确认（2026-09-21）**：任务书 token 清单与原型 Tailwind `darkops` 色阶仅在上述 5 处相差
2~20 个色阶单位，本项目**以任务书 token 为准，不强制对齐原型**；`DarkPalette()` 保持现值，
`cmd/themecheck` 也按这些值断言。后续若要改为逐像素对齐原型，改 `internal/ui/theme/palette.go`
的 5 个字段并同步 `cmd/themecheck` 期望值，一次性改完，不逐模块试。

### 3.4 尺寸与字号令牌（Desktop Compact）

全部落在 `internal/ui/theme/size.go`，按原型 Tailwind 的 `1 单位 = 4dp` 换算：

- 窗口骨架：`TitleBarHeight 40`、`NavRailWidth 52`、`NavItemSize 40`、`NavIconSize 16`、
  `StatusBarHeight 24`、`TabBarHeight 36`、`ToolbarHeight 44`、`QuickBarHeight 40`、`ExecBarHeight 40`
- 内容分区：`PaneHeaderHeight 36`、`PaneTabHeight 32`
- 控件：`ButtonHeight 28`、`ButtonHeightMini 22`、`IconButtonSize 28`、`InputHeight 28`、
  `RowHeight 26`、`RowHeightCompact 24`、`HeaderRowHeight 28`、`HeatBarWidth 112`、`HeatBarHeight 20`
- 内边距：`Pad2/Pad4/Pad6/Pad8/Pad10/Pad12/Pad16`
- 表格列宽：`ColumnMinWidth 56`（拖动下限，也是自适应列的最窄宽度）、`ColumnMaxWidth 280`（自适应列默认
  上限，超出显示省略号）、`FlexMinWidth 140`（弹性列保底）——后两个值原先是散落在 `DataGrid` 里的裸字面量
- 列筛选浮层：`FilterPanelMinWidth 200`（面板宽取 `max(200dp, 该列宽)`）、`FilterTitleHeight 20`（小标题带）、
  `FilterRowGap 6`（三条横向带之间的间距）、`FilterBandHeight 2`（生效列表头底边那条主色短带的高度，
  盖住 1px 分隔线不留半像素毛边）
- 圆角：`RadiusSm 4`（热力条、徽章）、`RadiusMd 6`、`RadiusLg 8`（卡片）、`RadiusXl 12`（模态）
- 描边：`ActiveBarWidth 3`（选中行左侧品牌条）。**细线刻意不设 token**：`components.RoundedBordered` 用
  `clip.Stroke{Width: 1}` 画 1 物理像素、不随 DPI 加粗（原先并列的 `BorderWidth 1` 全仓库零引用，2026-09-23
  删除；接成 `gtx.Dp(BorderWidth)` 会让 200% 缩放下所有卡框变成 2px，而 hairline 正是这套界面要的效果）
- 字号：`FontNavLabel 9`、`FontCaption 10`、`FontLabel 10.5`、`FontSmall 11`、`FontTable 11.5`、
  `FontBody 12`、`FontSubtitle 13`、`FontTitle 16`、`FontMetric 20`。
  **空态提示与编辑器占位一律 `FontSmall 11`**（SFTP 文件列表空态、两个跟踪页详情空态、API 请求体/响应占位四处同一档）。
  两处默认值会把它顶大：`material.Body1` 是 Gio 自带的 **16sp**（不是本仓的 `FontBody 12`），编辑器占位则跟着用户设置的
  编辑器字号走（默认 12.5、可设更大）。所以 `apiEditorStyle` 在编辑器为空时降到 11、有内容后回到设置字号，
  **行高不动**，首行不跳

按钮 26~30dp、表格行 24~28dp 是硬区间，任何新界面都不得回退到 Material 默认的 36/48dp。

**字号令牌最终落在整像素上**：`widget/label.go` 用 `fixed.I(gtx.Sp(size))` 取字号，`unit` 层的
`Sp()` 是 `math.Round(PxPerSp × v)`，四舍五入后的整数直接当作 `PxPerEm`。所以在 100% 屏、
`PxPerSp=1` 时 `10.5sp` 与 `11sp` 渲染结果逐像素相同——把字号「整数化」不会让文字变清晰，
真正决定清晰度的是每字拿到几个像素。实测（`查询结果导出选中的数据库连接` 样张，浅色板次要墨色）：

| 实际像素 | 9px | 10px | 11px | 12px | 13px | 14px |
|---|---|---|---|---|---|---|
| 有墨像素 | 1033 | 1276 | 1415 | 1682 | 1879 | 2058 |
| 实心墨占比 | 0.0% | 0.3% | 0.9% | 2.4% | 6.2% | 10.4% |

同一套度量下，把墨色从 `#475569` 压到 `#0F172A`（Δ墨底 451→670）实心墨占比反而从 0.9% 降到
0.4%——加深墨色只涨对比、不涨锐度；`font.Medium`（Weight 100）在系统字体集里没有对应字面，
渲染与 Regular 完全相同，字重也不是可用的杠杆。结论：唯一能买清晰度的是像素，因此密度档
绝不能参与字号缩放，见 §3.9。

### 3.5 布局原语（`internal/ui/components/background.go`）

原型是"平面分区 + 1px 细线"，不是"卡片堆叠"，因此统一使用这四个原语，各模块不得自行拼装：

| 原语 | 对应原型 | 行为要点 |
|---|---|---|
| `Background(gtx, col, w)` | 任意纯色分区 | 先测内容再按最终尺寸铺底，不溢出 |
| `Band(gtx, height, bg, content)` | `h-11/h-9/h-8 border-b bg-* px-3` | 固定高度整条铺底 + 底边 1px 细线 + `Pad12` 内缩 + 内容垂直居中 |
| `VCenterLeft(gtx, w)` | flex 行内居中 | 保留交叉轴 `Min.Y`（色带高度）但清掉子项 `Min.Y` 后手动偏移；`gio.Center` 会清 `Min`，单行 Flex 会把 `Min` 传给子项，两者都会破坏色带 |
| `FillRect(gtx, col, rect)` | `border-r` / `border-t` / 热力条填充 | 不参与测量、不改布局，纯 overlay 矩形 |
| `RoundedBordered(gtx, bg, border, radius, w)` | `rounded border` | 两个 clip 必须在压入内容前弹出，否则内容被裁进描边环 |
| `Card(gtx, bg, border, w)` | `rounded-lg border bg-darkops-card` | 仅用于 KPI 卡、模态、下拉浮层；列表/表格一律平面化 |

### 3.5.1 可选条目的三态底色（`OptionVisual` / `OptionBar`）

「下拉框内容、多选条目等，鼠标滑动经过都要有背景颜色，选中的颜色要和主题色保持一致」这条要求由
`internal/ui/components/background.go` 的两个函数一次性回答。新增任何「可指向的条目」（下拉候选、
右键菜单项、补全候选、页签溢出条目、卡片式单选、列表行）一律走它，不得在站点自行挑容器色：

| 状态 | 底色 | 墨色 | 取值 |
|---|---|---|---|
| 选中（当前值） | `ColorPrimaryContainer` | `ColorOnPrimaryContainer` | 浅 `#BFDBFE` / 深 `#1E3A5F` |
| 悬停 | `ColorHoverControl` | `ColorOnSurface` | 浅 `#E2E8F0` / 深 `#1A202E` |
| 静止 | `ColorSurfaceContainerLow` | `ColorOnSurfaceVariant` | 浅 `#FFFFFF` / 深 `#0B0C12` |

- **`ColorSecondaryContainer` 禁止再当选中底**：浅色板里它的取值就是 `#E2E8F0`，与 `HoverControl` 同一个
  十六进制，「选中」与「划过」于是天生长一样——这正是本轮不一致的根因。它作为 MDC 调色板成员保留，
  但全程序已无任何绘制点引用它。
- **静止档必须落在 `SurfaceContainerLow`，不能沿用宿主的 `SurfaceContainerHigh`**：补全浮层、Schema 右键
  菜单、两张跟踪表的导出菜单原先都直接拿卡片色 `SurfaceContainerHigh`（浅 `#E8EDF3`）铺底，悬停档与它只差
  6/5/3 个通道，鼠标划过等于没画；SFTP 文件行更彻底——它与所在卡片同为 `SurfaceContainer`（差 0 个通道，
  行整条隐没在面板里），悬停档还借用 `SurfaceContainerHighest`（只比卡片暗 18/13/10）。把静止档降一级，
  两档才在两套色板下都读得出来——不需要动 `HoverControl` 本身（它同时是标题栏按钮的悬停底，加强会连带改窗口按钮手感）。判定对比度要跟**相邻行**比，行是满宽绘制的。
- **浅色 `PrimaryContainer` 由 blue-100(`#DBEAFE`) 提到 blue-200(`#BFDBFE`)**：选中与悬停两档平铺成整行底色时
  只差 14 个色阶单位，分不出「当前值」和「鼠标划过的那一项」；闸门 `TestOptionVisualRowsDistinguishable`
  要求三档两两 ≥16。`OnPrimaryContainer`(#1E40AF) 在 blue-200 上仍有 6.1:1，过 WCAG AA。深色板取值不变。
- **选择档按场景分深浅，但一律主色家族**：卡片式单选（设置中心主题卡、SSH 终端背景卡）、菜单项、候选行、
  页签溢出条目、**结果集的选中格**用实心 `PrimaryContainer`；对象树活动节点用 `PrimarySubtle`（3.3 里 token 清单规定的
  「对象树活动节点」）；带 `OnRowClick` 的表格行与 SFTP 行用 `PrimaryHighlight`（那是「当前行」，必须比「当前格」弱一档）；
  跟踪详情页签用 `PrimarySolid`。同一条列表里不得混用两档。
- **结果网格的格级三档 2026-09-23 全部并入 `OptionVisual`**（选中档先并入、悬停档同日补上；判定收在
  `cellPaint`/`cellState`，见 3.7 与 6.9）：原先那格是一层 `PrimarySelected`（主色 20~24% 半透明，文字仍是
  `OnSurface`），浅色板上落在白底只剩一点蓝味，用户视角就是「选中的背景色没跟随主题色，只有一个颜色」，而且和
  下拉候选/菜单项的选中档长得不像同一种语言。改成 `OptionVisual(true, false)` 后底色与墨色同档、一起随强调色走；
  `PrimaryContainer` 是**不透明** token，像素闸门因此能按 hex 精确比对（半透明叠加只能断「不等于底色」，见 3.12）。
  `PrimarySelected` 随即从色板删掉——留一档没人用的「更深的半透明主色」，等于给下一次漂移留个现成的出口。
  指针划过的格子取同一函数的**悬停档** `HoverControl`，**不取主色档**——主色是「选中/当前值」的唯一标识，
  悬停借用主色正好把两档合并成同一件事；静止档不铺底（表格要能嵌在任何宿主表面上），所以那一格只在
  已选中或被划过时才有底色。
- `OptionBar(gtx, h)` 在条目左侧画 `ActiveBarWidth`(3dp) 的 `ColorPrimary` 竖条，标记「指针/键盘当前停在
  这一行」，与 DataGrid 的选中条同一 token。底色与文字色由 `OptionVisual` 一并返回，站点不要再自己配墨色。
- **底色就是内容的卡只能换描边**：设置中心的「强调色」卡整块底就是那个强调色，铺上悬停灰等于把样本盖掉，
  所以划过把描边从 `OutlineVariant` 提到 `OnSurface`（原型同一处写的是 `hover:scale-105`，Gio 没有可用的
  缩放变换，颜色是唯一的表达通道）。同页的主题卡与 SSH 终端背景卡是纯文字卡，正常走 `OptionVisual`。
- **刻意未改的四处**：① `components.Button` 的 Filled 样式没有悬停档——浅/深两板的 `PrimarySolid` 都是
  `#2563EB`，要造一档就必须凭空发明 hex，与 token 清单冲突；② `material.CheckBox` 自带悬停染色
  （vendored `material/checkbox.go` 把 `Hovered() || Focused()` 传进圆圈色），行内无需再铺底；
  ③ API 编辑器的 KV 行是「嵌了输入框的表单行」而不是可指向条目，给它们悬停底色会误导成可点；
  ④ `Chip`（页签与过滤胶囊）在选中时**显式让开**悬停档（`bg.A == 0` 才染），因为选中态已有
  `PrimarySubtle` 底 + 主色描边 + 主色字，再叠一层灰就把「当前页」唯一的标识盖掉了；DataGrid 的**表头**
  点击区同理只有 `CursorPointer` 不铺底——表头带本身就是 `SurfaceContainerLow`，铺 `HoverControl` 会与
  「已排序列的主色」抢视线。图标按钮（`IconButton`）的悬停与 Active 同为 `PrimaryHighlight`，
  那是「点亮」的同一档语义，不是漏改。
  这一档三态（选中 `PrimarySubtle` / 悬停 `HoverControl` / 静止随宿主带底色）自 6.5.2 起同时是
  **SQL 查询页签与 SSH 会话页签**的页签栏语言，并由 `cmd/themecheck` 的 `tabStripTiers` 逐像素锁住（见 3.12）。

### 3.6 窗口骨架

- 顶部标题栏：40dp 自绘、无边框窗口，`ColorSurfaceContainerLow` 铺底 + 底边 `ColorOutlineVariant` 细线
- 左侧导航栏：52dp 宽，`ColorSurfaceContainerLow` + 右边框细线；8 个入口（首页、SQL Server 跟踪、Oracle 跟踪、查询、API、SSH、格式化、设置），项间 6dp
- 导航项：40×40dp，圆角 `RadiusSm`；激活态 `ColorPrimarySubtle`（蓝 10%）底 + `ColorPrimaryBorder`（蓝 30%）描边 + `ColorOnPrimaryContainer` 前景；hover 用 `ColorHoverControl` 底、前景提到 `ColorOnSurface`（原 `ColorSurfaceContainer` 与导航栏所在的 `ColorSurfaceContainerLow` 在浅色板只差 14/10/9 个通道，鼠标划过看不出来）
- 模块内工具栏：44dp（`ToolbarHeight`）`Band`；页签栏 36dp；面板小标题条 32dp（`PaneTabHeight`）或 36dp（`PaneHeaderHeight`）
- 底部状态栏：24dp，`FontCaption`，顶部 1px 细线
- 标题栏窗口按钮：44×40dp，描边统一 0.4，hover `ColorHoverControl`，关闭 hover `#C42B1C` + 白图标
- 窗口最大化/还原接通 `system.ActionMaximize` / `system.ActionUnmaximize`；标题栏空白区支持拖动（`widget.Decorations.LayoutMove`）

### 3.7 表格与行内热力条

- 表格一律平面：`divide-y` 横向细线，**没有**卡片外框、**没有**竖线、**没有**斑马纹；表头 28dp + `ColorSurfaceContainerHigh` + `FontCaption` 大写标签。
  表头那条底边横线走 `ColorBorderLight`（与网格外框同一档），行分隔线走五成强度的 `ColorOutlineVariant`（另一档）：
  两条线同色时表头看着像又一行数据，网格与外框相接的那条边界也就分不出来。`cmd/themecheck` 的 `af-edge` 采样的是
  这条横线的右端点，改它的 token 必须同步改断言里的色名。
- 耗时类数值列一律走 `components.HeatCell`（`heat_cell.go`），不得只渲染裸数字；新模块的 IO/行数列按同一规范接入（当前覆盖范围见 10.2）：
  - 外观：`HeatBarWidth 112` × `HeatBarHeight 20`、圆角 `RadiusSm`、`ColorSurfaceContainer` 底 + 1px `ColorOutlineVariant` 描边，等宽数字（`tabular-nums`）压在填充之上，数值跳动时列宽与字符位不动。
  - 归一：`DurationHeat` 固定量程 1500ms 满格、最小可见柱 6%（对应原型 `Math.max(6, pct)`）、`>800ms` 切 `ColorWarningHeat`。**按结果集最大值归一会让流式刷新的柱长每帧跳动，因此禁止。**
  - **列宽下限由条算出来**：单元格左右各让出 `Pad8`，所以列宽必须 ≥ `HeatBarWidth + 2×Pad8 = 128dp`，否则条被裁剪切掉。
    跟踪表的定宽热力列（两张表的「耗时(ms)」与 MSSQL 新增的「逻辑读」）取 **144dp**——128 就够装下条，
    多出的是与耗时列同宽的余量（`TestHeatColumnsFitTheBar` 同时钉这两件事）。
    「逻辑读」列原先是 112dp：它一直没有条，所以窄不是缺陷；接上条之后这一格就成了必须改的那一处。
  - **告警档用产品已有的那个数，不新发明**：`mssql_profiler.ReadsHeat` = `{Max: 10000, Warn: 5000}`，`Warn` 就是筛选芯片
    「高逻辑读 (>5k)」的 `FilterState.ReadsThreshold` 默认值，由 `heat_test.go` 钉成同一个数；`Max` 取 `Warn` 的 2 倍，
    让琥珀档恰好落在半格——与耗时档 `800/1500≈53%` 同一视觉语义（阈值本身算告警，`>=` 而非 `>`，与筛选侧一致）。
  - 非数值文本（空串、`—`）由 `ParseHeatValue` 返回 false，退化为普通文本单元格。
- 列宽三种模式（`Column`）：`Width > 0` 固定、`Flex > 0` 弹性分配剩余空间、两者皆 0 为**自适应**。
  自适应列按「表头与采样单元格中最宽者 + `Pad8`×2」测量，夹在 `ColumnMinWidth 56` ~ `ColumnMaxWidth 280`
  之间（可按列用 `Column.MaxWidth` 收紧），超出上限的部分由 `widget.Label` 的 `MaxLines=1` 省略号截断。
  **可排序列的表头那一侧还要再加一格箭头宽度**（`sortHeaderAllowancePx`，见下一条）。
  采样有两条预算：每列最多 `autoFitSampleRows 200` 行、单列一触顶即停止扫描，且 `autoFitBudget 4000` 次排版
  由所有自适应列分摊（`SELECT *` 给出 100 列时每列只测 40 行，固定/弹性列不吃预算），结果再按内容指纹缓存
  （指纹逐字节混合，同字节数却字形更宽/更窄的替换——20 个 `M` 换成 20 个 `i`——同样触发重测，
  `Sortable` 也在指纹里，因为它改变预留宽度），
  因此整表文本排版只在结果集更换的那一帧发生；
  拖动表头边界后该列写入 `Width` 转为固定宽度，不再随后续结果重排。
  SQL 查询结果集走自适应模式；两张跟踪表的列仍按原型固定宽度——流式刷新逐帧改列宽会让视线丢失，与热力条
  「固定量程」是同一条理由。
- 列排序在 `components/datagrid_sort.go`。`Column.Sortable` 为真的表头可点击，同列三态循环
  「升序 → 降序 → 取消」，换列从升序开始；排序列的标题与箭头改 `ColorPrimary`，其余表头保持 `ColorOutline`。
  箭头是表头里的一个 `Rigid`（`Flex{Flexed(1, 标题), Rigid(箭头)}`），**它抢的是标题的宽度**，所以自适应列
  必须提前把它算进列宽：`measureColumn` 对 `Sortable` 列在表头一侧加上 `sortHeaderAllowancePx`
  （箭头串与 `sortIndicator` 同源，取 `↑`/`↓` 中较宽者）。预留对**所有**可排序列生效、不只当前排序列，
  否则点一次表头就整表重排、列边界在光标底下挪位，且排序那一帧要重跑一遍 4000 次排版的测量。
  2026-09-23 之前漏了这笔，SQL 结果集按 `patient_type_id` 排序后表头显示成 `patient_typ…`。
  **排序不改写 `Rows`**：网格内部只维护一份「视图行号 → `Rows` 下标」的置换，`OnRowClick`、选中行、
  导出、按 Seq 反查事件拿到的仍是调用方自己那份下标，四个调用方无需改动。
  比较规则是「空串恒最后 → 数值 → 忽略大小写文本」，`parseCellNumber` 认得千分位与单位后缀（`1,240`、
  `312 ms`、`99.9%`），但含 `:` 或单位里还有数字的串（`15:04:05`、`2026-09-21`、`1.2.3`）判为文本；
  数字与文本混排时数字在前。重排由 `sort.SliceStable` + 内容指纹（行数 + 排序列首尾单元格）驱动，
  跟踪表每帧追加行的代价是几次字符串拼接，不是整表比较。
  **换结果必须 `SetSort(-1, true)`**：新表沿用一个语义无关的旧排序列，用户会以为数据错了；
  列数还可能变少，越界的排序列尤其不能留。
- **列筛选在 `components/datagrid_filter.go`**（2026-09-23 落地，方案与逐条决策见 6.10）：`Column.Filterable` 为真的列
  **右键表头**在该列下方弹一块覆盖层面板，输入即生效，V1 只有一种算子「子串包含」。三条与排序同构的不变量：
  **`Rows` 永不被改写**（筛选只产出一份「视图行号 → `Rows` 下标」的置换）；**凡按行数做事的地方一律走
  `visibleCount()`**（筛选生效时 `len(Rows)` 是错的，视口会停在被筛掉的区间上）；**生效标记只改表头底边那条线**
  （把 1px `ColorBorderLight` 盖成 2dp `ColorPrimary` 短带，不占宽度、不改标题颜色——主色标题 + 箭头是「排序列」
  独占的语言，两态叠在同一列时各自留痕才互不冒充）。匹配串走 `normalizeQuery`（去首尾空白、丢千分位逗号、
  只折 ASCII 大写）+ `matchCellFold`（数据侧双指针跳逗号，零分配）：热力条画「1,240」而单元格文本是「1240.0」，
  不跳逗号照着屏幕敲就永远筛不中；非 ASCII 两侧都不折，避免出现「一侧折过一侧没折」的永久失配。多列之间是「与」。
  两处哨兵踩过才记下来的：**`order == nil` 才是「恒等映射」**，命中 0 行必须换成一块非 nil 的空置换，
  否则「一行都不该画」会被读成「全画」；**面板输入框必须显式 `editor.Submit = true`**，关掉它的后果不是「Enter
  没反应」而是 Enter 往条件里塞进一个空格（vendored `widget/editor.go` 的 command 分支把 `"\n"` 换成 `" "` 插入）。
  浮层命中区分两笔登记：「点面板外收起」那块在录制宏**之外**，面板自身那块在宏**之内**——宏把命中链重置回根区域，
  少了后一笔点在面板内边距上就穿到底下的收起区，用户视角是「点了它一下它自己没了」。
  **换结果必须 `ClearFilters()`**（与 `SetSort(-1, true)` 并排写）：列名与列数都会变，留着旧列的条件既没有意义，
  又会把新结果的第一行藏起来。筛选**只影响视图，导出不跟随**。
- 单元格选中与悬停：档位判定收在 `cellPaint`（纯函数）+ `cellState`（唯一入口）两处，底色一律取自 `OptionVisual`，
  站点不自行挑 token（见 3.5.1）。**优先级 选中 > 悬停 > 静止**：指针再划过已选中的那一格，取的仍是选中档——
  选中格是全表最强标记，不能被中性灰盖掉。静止档**刻意不铺底**（`fill=false`），表格因此能嵌在任何宿主表面上，
  这也正是原型 `tbody` 的做法。
  **一次点选只标记一格**，同行相邻格与同列其它行都留在表面色上；双击序号列才整行铺满（`selectedWholeRow`）。
  像素闸门 `cmd/themecheck` 的 `cell-sel` / `cell-right` / `cell-rest` 按「深·蓝、浅·蓝、深·绿、浅·绿」四组同时断这三件事，
  绿那两组的期望值取自切换强调色之后的当前色板——组件若把选中色写死，蓝组会过而绿组必红。
- **单元格悬停档**（`2026-09-23` 落地，方案见 6.9）：`OnRowClick == nil` 的网格（SQL 结果集）指针划过任意一格即铺
  `HoverControl` 底。它不需要新状态也不需要新命中区——每个格子本来就挂着一只 `gesture.Click`（`processCellGesture`），
  而 vendored `gesture.Click` 本来就申请 `Enter|Leave` 并导出 `Hovered()`，于是「这一格有没有指针」直接读它。
  悬停按**视图槽位**判、选中按 **`Rows` 下标**判，两套下标体系只在 `cellState` 里汇流：排序之后高亮跟着屏幕位置走，
  不会挪到别的记录上（`TestDataGridHoverTracksVisualRowWhenSorted`）。墨色只在选中档变，悬停不改字色——
  否则鼠标底下整片字在闪。三张已有**行级**悬停的表（MSSQL/Oracle 跟踪、设置中心资产）不分配 `cellGestures`，
  格级悬停恒为静止档，同一张表因此不会同时出现行灰带与格灰块两套语言（`TestDataGridRowClickGridHasNoCellHover`）。
  像素层同一片几何重走一遍：`cell-hover` 断悬停格 == `HoverControl`，`cell-hover-right` / `cell-hover-below`
  断同行右邻与同列上行仍是 `Surface`——「只刷一格、不刷整行」这句只有画面能证。
- 结果集**没有分页条**（2026-09-22 决定，见 3.20）：一次查询给出多少行就滚多少行，
  行数由设置中心的「默认行数上限」控制。曾实现过的 `PageSize`/上一页下一页/`第 n/m 页` 摘要已整体删除，
  不要靠把 `PageSize` 留成 0 来「关掉」它——组件里不留没人走的分支。

### 3.8 皮肤代次与迁移

`internal/config/appsettings.go` 的 `CurrentSkinVersion = 2`（1 = 旧 MD3 泛紫体系）。读到 `skinVersion < 2`
时 `migrateSkinSettings` 只重置 `Theme`/`Accent`/`Density` 三项，字体、缩放、下载目录、收藏等偏好原样保留。
迁移只作用于内存副本——`LoadAppSettings` 在渲染路径上被高频调用，读取路径禁止写盘；用户任一次保存偏好都会
顺带写入当代次号，因此重置只发生一次。

注意迁移会把 `Density` 一并写成 `compact`：老安装升级后默认就是紧凑档，所以任何「密度因子参与字号缩放」的
缺陷会在所有升级用户身上直接显形（本次界面发虚即由此暴露，见 §3.9）。

### 3.9 Gio 合成注意事项

**密度只压缩间距，绝不参与字号缩放**。`Shell.Layout` 过去把 `UIScale × Density` 一起乘进
`PxPerDp` 与 `PxPerSp`；因为 `gtx.Sp` 会把 sp 四舍五入成整像素（§3.4），紧凑档的 0.92 让整条字号
阶梯集体掉一档——表格 `11.5sp` 从 12px 变 11px、编辑器 `12.5sp` 从 13px 变 12px、导航标签 9px 变
8px，每字墨量少 15%~20%，100% 屏上的小字号中文因此整体发虚。现在统一走 `theme.ScaleMetrics`：
`PxPerDp *= UIScale × Density`、`PxPerSp *= UIScale`，即「行更密、字不变」，与 VS Code 的密度语义一致。
`TestScaleMetricsKeepsFontLadder` 锁住这条不变量（含 11.5sp 必须落 12px）。

这条缺陷能长期躲过闸门，是因为**离屏渲染用的是零值 `unit.Metric{}`**：`unit` 层的 `nonZero()` 把 0
兜底成 1 px/dp，而 `0 × 任意因子` 仍是 0，于是 `themecheck`/`editorprobe` 里任何密度、缩放偏好都不生效，
量到的永远是 1:1。用 headless 复现缩放相关行为时必须显式写 `unit.Metric{PxPerDp: 1, PxPerSp: 1}`。

Gio 在线性空间合成，`color.NRGBA{...,A:0x4D}` 这类半透明 token 的实际落点与浏览器 sRGB 结果有 1~3 个色阶
偏差。像素回归（`cmd/themecheck`）对叠加层只断言"与背景可区分且方向正确"，不断言精确十六进制；实心 token
（底、边框、文字）才做精确值断言。同一原因，**深色板的小字号看着比浅色板「更实」**：同样 50% 覆盖率，
浅底深字回读到约 27% 覆盖、深底浅字回读到约 73%，两套色板的文字锐度不可直接横向比较。

`gio.Flex` 按子项**回报的尺寸**累加摆放位置，而不是按分配给它的空间。因此 `Flexed` 占位必须回报自己拿到
的宽度：写成 `func(gtx) Dimensions { return Dimensions{} }` 会回报 0 宽，占位被分配的空间照样消失，后面的
`Rigid` 子项贴回前一个子项后面——不报错、不改变整行尺寸，只有渲染出来才看得见。用 `gio.Spacer{}.Layout`
（回报 `Constraints.Constrain`，即 Min=分配值）。同理，任何需要在 Flex 里撑开剩余空间的子项都要如实回报尺寸。
**反向的坑是同一条规矩的另一半**：Flex 先把所有 `Rigid` 量完（每个只拿到「剩余空间」）才轮到 `Flexed`，
所以拿一个「回报整宽的 `Rigid`」当右侧弹性占位，会让后面的按钮在 `Max.X = 0` 的约束里排版，再按它自己
回报的自然宽度摆到容器外面——按钮不是靠左了，是**彻底画不出来**（裁剪在父级）。右对齐的弹簧只能是
`gio.Flexed(1, …)`，见 `execProcSpring` 与 `TestExecProcedureEdgeControlsStayInsideCard`。

同一区域上并存「点击」与「拖动」两种手势时，**不能靠 `pointer.PassOp` 让按下透传给下层的拖动带**：
vendored `gesture/gesture.go` 的 `Click.Update` 在 Release 时只要指针仍在命中区内就发 `KindClick`，
它不校验按下与抬起之间的位移，于是每一次从点击区内部起手的拖动，松手时都会顺带触发一次点击。
正确做法是把点击区**收窄**到不与拖动带重叠（表头排序区左右各内缩 `headerResizeSlop 6px`，与列边界
判定同值），让拖动带独占那条窄带。`TestDataGridHeaderClickSortsAndKeepsResize` 用拖动 + 边界点击两组
断言锁住这条不变量。

浮层自带的「宿主失去焦点就收起」规则，会被**浮层自己那一行的按下**打断：`widget.Clickable` 在
`KindPress` 时执行 `key.FocusCmd` 把键盘焦点抢到自己身上，于是下一帧 `gtx.Focused(&editor)` 为假、
浮层连同行的命中区一起被撤掉，Release 无处可落——鼠标点候选词永远没有反应，而键盘 Tab/Enter 一切正常，
极易误判成「点击没实现」。SQL 查询补全浮层的做法是：指针停在候选行上时（读 `clicks[i].Hovered()`），
在浮层布局**末尾**补一条 `gtx.Execute(key.FocusCmd{Tag: &page.Editor})`；命令按入队顺序在 `Router.Frame`
生效，排在行的抢占之后，于是整次按下-松开浮层都存活，接受候选后焦点也直接回到编辑器可继续打字。
闸门见 `TestClickingCompletionRowInsertsCandidate`，并配「浮层以外的按下仍要收起浮层」的负对照
`TestPressOutsideCompletionPopupStillDismissesIt`——只测前者会退化成「浮层再也不收起」。
另注意命中坐标要用 `Move` 事件实测标定，别把「浮层第 N 行在第几个像素」写进断言：浮层锚在光标下，
而编辑器工作区在窗口里随侧栏/工具栏推移，硬编码几何一改布局就静默失效（`revealRow` 即为此）。

弹层的「点外面就收起」监听若登记为**本帧最后一个命中区 + `pointer.PassOp`**（全屏覆盖，好让下层控件
照常收到按下），那么落在**弹层条目上**的按下也会一并走到它。此时在按下那一帧就把弹层关掉，等于把条目
的命中区从命中树里撤走，Release 无处可落、`Clicked()` 永不成立——症状是「点条目只关菜单，不选条目」。
`widget.Clickable` 需要看到同一 tag 的 Press 与 Release 才报一次点击，而真实鼠标的一次点击必然跨帧
（按下之后窗口先重绘一帧，松开才到），所以**把 press+release 塞进同一帧的测试永远测不出这条缺陷**。
两种正确写法：① 关闭监听记下弹层本帧的矩形，按下落在其中就不关，收尾交给条目的 `Clicked()`
（SQL 页签浮层 `processTabOverflowDismiss`）；② 让条目的命中区排在关闭监听**之前**，不透明的条目区会在
`hitTest` 里断链，关闭监听根本收不到这次按下（补全浮层靠 `gio.Stack` 的层序做到）。判定条件不要用
`Pressed()`：按下后拖出弹层再松手，条目收不到 Release，`pressed` 会一直挂着，弹层就再也关不掉。

**父子命中区不互相屏蔽，兄弟命中区才屏蔽**。行内嵌一个小按钮（页签的「×」、浮层行末的「×」）时，
直觉会以为「更靠后登记的子区吃掉按下，父行收不到」——`io/pointer/doc.go` 那句
「all events will go to h2 because it and h1 are siblings」说的正是**兄弟**之间。父子之间走的是另一条：
`io/input/pointer.go` 的 `hitTest` 沿命中树向上收集（只要沿途 `pass` 为真就把节点收进 `p.handlers`），
`deliverEvent` 再对**这一整串 handler** 逐个投递（只有最前的那个额外拿到 `pointer.Foremost` 优先级），
而 `gesture.Click` 并不看这个优先级。结果就是：按在子按钮上，父行的 `Clicked()` 同帧也为真。
所以行内动作必须在行那一层**先判子、再判父**（`if closeClicked { … } else if rowClicked { … }`），
或者像 `components.Chip` 那样在 `OnClose` 之后直接 `return`、让父 `click.Layout` 那一帧根本不登记。
两种写法都要配一条「点 × 只关、不切」的闸门：`TestTabOverflowCloseRemovesThatTabOnly` 断言关掉第 2 行
之后 `activePage` 纹丝不动——少了这条互斥，实测是 `switchPage` 先把 activePage 指到 2、`closePage`
再把它夹回 1，症状是「关一个标签，选中的页签跳一格」。

### 3.10 通用组件

| 组件 | 文件 | 说明 |
|---|---|---|
| Background / Band / FillRect / VCenterLeft | `components/background.go` | 见 3.5 |
| Card / RoundedBackground / RoundedBordered | `components/background.go` | 圆角容器与描边 |
| HeatCell / Heat / DurationHeat | `components/heat_cell.go` | 数值 + 行内热力条 |
| Button | `components/button.go` | Filled / Tonal / Outlined / Ghost，28dp，带 Lucide 图标；点击后键盘焦点归还见 3.13 |
| NaturalWidths / PackRows | `components/wrap.go` | 无界约束量自然宽度 + 贪心折行装箱，见 3.14 |
| SelectBox | `components/select_box.go` | 图标 + 名称 + 下拉箭头，覆盖层菜单点击外部关闭（收起命中区必须与弹层同批次 defer，见 3.23），键盘导航见 3.10.1 |
| ActionMenu | `components/action_menu.go` | 一颗按钮开一列**动作**（跟踪页「导出 → JSON/CSV/TRC」）：与 SelectBox 的区别是没有「当前值」，落定即收起；收起区/卡片命中区同一套 defer 规矩，指针停住那行取选中档，见 6.6.1 |
| Chip | `components/chip.go` | 过滤条件 / Tab / 快捷命令 |
| Badge | `components/badge.go` | Success / Warning / Error / Info 徽章 |
| DataGrid | `components/datagrid.go`、`datagrid_sort.go` | 虚拟滚动表格，固定/弹性/自适应列宽、行点击、横向滚动、表头拖动列宽、表头点击排序、单元格/整行复制 |
| TextField / SingleLineEditor | `components/textfield.go`、`single_line_editor.go` | 单行输入，可选前缀图标 |
| IconButton | `components/icon_button.go` | 紧凑图标按钮、悬停背景与帧末 Tooltip |
| IconText | `components/icon_text.go` | 基于文字 baseline 的图标+文本对齐 |
| Modal | `components/modal.go` | 遮罩 + 居中卡片 |

### 3.10.1 SelectBox 下拉的键盘导航与高亮跟随

- **`active`（看哪一行）与 `Selected`（值）分开**：方向键/Home/End 只移动高亮，回车/小键盘回车/空格
  才走 `choose()` 落定并触发 `OnChange`，Esc 原样收起。扫过一列连接名不能把每个都连一遍。
  主键盘回车在 Windows 上报 `key.NameReturn`、小键盘与合成键报 `key.NameEnter`，两者都要收。
- **展开即高亮当前值**，`Close()` 把 `active` 复位为 -1；`Active()` 只在展开时回报行号。
- **行的等高 token 是 `theme.DropdownRowHeight`（32dp）**，`layout.List` 用它算可视行数；
  高亮行落到窗外才滚进可视区（`revealRange`），已经在窗内时不改 `Position`，否则每按一次方向键
  整列都会跳一下。
- **弹层高度按窗口收口，而不是「往下放不下就往上翻」**：Gio 的 `layout.Context` 只有父级压下来的
  约束（工具栏那一行会把 `Max.Y` 压成行高），组件拿不到自己相对窗口的位置，所以通用意义上的
  边界翻转无从判断。`Shell.Layout` 因此把根上下文的窗口尺寸每帧写进 `theme.Viewport`。
- **收口是两项一起算的，缺一不可**：`min(视口剩余高, theme.DropdownMaxRows 行)`，下限保证至少露一行。
  视口剩余高 = `Viewport.Y − StatusBarHeight − DropdownAnchorReserve`。只按行数收口，矮窗口里弹层照样
  垂到窗口外；只按窗口收口，高窗口里 40 个库名会铺成一整屏、把工作台全盖住。
  `DropdownAnchorReserve`（132dp）是「窗口顶到弹层顶」的保守预留（标题 40 + 页签 36 + 执行条 40 + 余量），
  因为拿不到真实锚点只能估：已核对全部长列表落点都在它之下——SQL 查询/API 工具栏 ≈110~112dp，
  三个 profiler ≈76dp（`Shell.layoutBody` 是横向 Flex，导航栏与工作区上方没有纵向堆叠）。
  **少减这一项就是「显示不全又滚不动」的根因**：弹层顶部本来在窗口往下 112dp 处，若按「窗高 − 状态栏」
  取高，底部会垂出窗口一截，垂出去的那几行既看不见也滚不到——滚轮本身是好的。
- **滚轮在弹层内可用，且只在行上可用**：`gio.List` 的滚动手势挂在行的命中区里，落在卡片那 4dp 内边距
  上不算。这条链路穿过录制宏也成立（宏只重置命中链的起点，不影响 `pointer.Scroll` 的派发），
  由 `TestSelectBoxWheelOverRowScrollsPopup` 守住「滚轮能把最后一行滚进可视区」。
- **三档行底色走 `components.OptionVisual`（见 3.5.1）**：选中 `PrimaryContainer`、悬停 `HoverControl`、其余
  `SurfaceContainerLow`，墨色也分三档。悬停档不用原先的 `SurfaceContainerHighest`——那是「嵌套浮层」
  的容器色，指弹层本身而不是其中一行，拿它当高亮会和卡片的内边距糊成一片；`HoverControl` 是设计语言里
  「列表行 hover」的指定 token，与 `DataGrid` 行悬停、页签浮层同档。判定对比度要跟**相邻行**比
  （行是满宽绘制的），跟卡片底色比会得出「差异不足」的假结论。
- **行底色的“悬停”读的是 `active` 而不是瞬时电平**：`layoutOption` 用 `idx == s.active` 决定悬停档。
  于是指针移出弹层但弹层仍展开时，高亮会留在最后指向的那一行——这与原生下拉一致，更关键的是
  **回车落定的必须就是画出来的那一行**（`commitActive()` 提交 `s.active`），否则视觉与结果不符。
  要证明的不是「移出后退回静止」（那是设计），而是「底色会跟着指针换行、上一行会退档」——见 3.12。
- **高亮跟随鼠标只能借行自己的命中区**：`widget.Clickable` 的内容是 `op.Record` 录制后回放的，
  而 `input.Router.collect` 在宏边界（`ops.TypeLoad`）会把命中链的起点重置回根区域，
  所以在弹层外面（宏之前）登记的 pass-through tag 不是行的祖先——实测行内的 Move/Press
  一律到不了它。做法是取 `optionClicks[i].Hovered()` 的**上升沿**（`wasHovered` 记电平）：
  移入某行才改高亮，鼠标停驻不产事件，于是键盘把高亮移走后不会被抢回；`Close()` 需清空
  电平，收起时行的命中区消失、再也收不到 `Leave`，不清就会卡在最后一行、下次展开追不上鼠标。
  展开后补一帧 `op.InvalidateCmd`：行的命中区到本次布局才登记，光标下那一行要等下一次
  `Router.Frame` 才产 `Enter`，不补这一帧高亮就慢一拍。

### 3.10.2 文字行的「墨迹垂直居中」

- **盒子居中 ≠ 字居中**：`widget.Label` 的盒高由字体 ascent+descent 决定（见
  `third_party/gioui/widget/label.go` 的 `logicalBounds`），而一行候选词真正的墨迹只占基线以上
  capHeight 那一段。把盒子丢进行带中央，墨迹仍会高出 1~2px（150% DPI 下离屏实测 `dev=-1.5px`），
  肉眼看就是「候选词上对齐、下面空一块」。
- **修正量只用到两个现成的量**：`InkCenterShift(boxH, baseline, capH) = baseline − (boxH−capH)/2`。
  `boxH` 与 `baseline` 直接取自横排 `Flex{Alignment: Baseline}` 回报的 `Dimensions`——Gio 的
  `Baseline` 字段正是「盒底到基线」的距离，且该 Flex 按整行的 `maxBaseline` 回报（`flex.go` 末尾），
  所以右侧 10.5sp 的类型说明会跟候选词一起平移、不脱开同一条基线。
- **capHeight 实测而不写死**：`components.CapHeightPx` 复用 `probeLineMetric` 的 `sync.Map` 缓存
  （键含字体/字号/`PxPerSp`），同一 DPI 每帧只真正 shaping 一次；换字体、换字号、换缩放都不需要重新调参。
  残余的 ±0.5px 是 `op.Offset` 只能走整数像素的下限，已无法再收。
- **不要复用 gvcode 的 `editor.InkShift()`**：它按编辑器整行行盒算，descent 与 CJK 回退字体共用一档，
  搬进 32px 的候选行会过冲（离屏实测 `dev` 从 −1.5 翻成 +1.5~+3）。
- **只平移内容、不改回报尺寸**：`InkCentered` 用 `op.Record` 包住内容，`shift` 由 `op.Offset` 的
  Push/Pop 夹住回放，外层 `Card`/`Background` 与相邻行的高度完全不变。偏移必须在回放**之前** Push、
  回放后立刻 Pop；写成 `defer Push().Pop()` 会在内容回放之后才入栈，居中量直接失效。
- 接入点是 `sql_query.layoutCompletionPopup` 的候选行：浮层 8 行同字体同字号，`capH` 在行循环外量一次。
  SelectBox 下拉行目前仍是「盒子居中」，要统一直接换 `components.InkCentered`。

### 3.10.3 弹窗动作区的按钮配对

- **约定**：取消在左、主操作在右，中间 12dp。取消 / 关闭一侧一律 `icons.IconX` + `ButtonTonal`；
  确认一侧一律 `icons.IconCheck` + `ButtonFilled`。**动词只写在弹窗标题里**——标题已经是
  「确认关闭查询页」「确认删除」「确认退出」，按钮再重复一遍「确认关闭」只是把主按钮拉宽，
  窄弹窗里先顶到折行的总是它；标签短下来之后，那枚对勾才真正承担了「这是主动作」的表达。
- **带自己动词的按钮保留标签，只补图标**：重命名弹窗的「保存」用 `IconSave`，跟踪高级筛选的
  「应用」用 `IconCheck`；SFTP 弹窗的主按钮标签按动作变（创建 / 删除 / 重命名，
  `sftpActionConfirmLabel`），图标固定 `IconCheck`——它表达的是「确认这一步」，不是具体动作。
- **闸门是扫源码的**：`internal/ui/components/dialog_button_gate_test.go` 用正则
  `NewButton("标签", 图标)` 遍历 `internal/**/*.go`（跳过 `_test.go`），只认白名单标签
  取消 / 关闭 / 确认 / 应用 / 保存，两条规则：图标不能是空串、`确认*` 必须恰好是「确认」。
  之所以不逐弹窗断言字段：新弹窗不会登记进任何清单，只有全量扫描拦得住；而 `matched < 10`
  的兜底是防这条闸门哪天因为正则或目录结构变了而静默扫不到东西——哑掉的闸门比没有闸门更糟。
- `IconCheck` 是手抄进 `lucidePaths` 的又一个符号（Lucide `check` = `M 20 6 L 9 17 L 4 12`），
  见 3.11 那条「DO NOT EDIT MANUAL 名存实亡」。
- **实机取证**：headless 离屏渲染深色 / 浅色的「确认关闭查询页」与深色的「重命名对象」，
  `✕ 取消` / `✓ 确认` / `💾 保存` 三枚图标在两套主题下都画出来了（探针是一次性的，未入库）。

### 3.10.4 定高输入框：能画出来的高度 == 传给编辑器的约束带

实机报回「设置中心 → 编辑数据库连接里，文本框内的英文下半部被挡住了」（2026-09-25，`1.15.3+ui`）。
根因不在字体、也不在居中公式，而在**调用方给编辑器的高度**：

- **裁剪高 == 约束带高，与 `LineHeight` 无关**：vendored `widget/editor.go` 的 `layout` 先按
  `clip.Rect{Max: visibleDims.Size}` 入栈裁剪，**再**套 `op.Offset(0, verticalOffsetPx)`；而
  `visibleDims.Size` 是 `Constraints.Constrain(内容高)` 的结果。所以传进来的带高就是能画出来的全部高度，
  且 `VerticalOffset` 向下平移还会从裁剪区底部吃掉等量像素。
- **因此单行格纵向不能内缩**：`components.TextField`（`textfield.go`）与 API 调试的
  `layoutEditorBox`（`api_client/view.go`）此前都是 `Inset{Top:6, Bottom:6}`，28dp 的格被压成 16dp 的带。
  而这套 UI 用的是 CJK 字族，12.5sp 拉丁字母的墨水总高实测约 1.5em（28dp 档在 1.45 缩放下是 19px），
  `g/p/q/y` 的降部正好落在那条 16dp 线以下——**被裁掉的那半截不是画歪了，是被夹掉了**。
  两处现在都只留横向内缩（`Right/Left: 6dp`），带高 == 整格高。
- **`LineHeight` 从不移动字形**：首行基线恒在 `ceil(lineAscent)`，所以 L 只决定**选区与光标那一格**有多高
  （`expandRegionToLine` 按 `(L-contentHeight)/2` 均匀加行距），且必须 `SelectionLineHeight = true`
  （`single_line_editor.go:113`）才生效，否则选区只框住字形。居中公式与 L 的配套关系见 3.10.2 与
  `SingleLineEditor` 的函数注释（`cellTop+V=0`，选区恰好从盒顶铺到盒底）。
  推论：**带高小于墨水时没有任何 `LineHeight` 写法能救回像素**（它会被夹成带高），所以别为那种场景加「下限」。
- **这条不变量对标签同样成立，只是没人去压它**：`widget.Label.LayoutDetailed` 压的也是 `clip.Rect{Max: cs.Max}`
  （`third_party/gioui/widget/label.go:73,90`）。所以「下拉的文字会不会也被裁」不取决于它走标签还是走编辑器，
  而取决于**调用方有没有把那条带抠小**——`SelectBox.layoutMain` 把 `Min.Y=Max.Y=InputHeight` 原样交给标签，
  实测格高 28/35/41/42/49/56px（1.00→2.00）对墨水 12/15/17/17/20/23px，最紧一档下沿仍留 11px，因此
  「下拉也被裁」那句**没有复现**（见第十一节 09-25 同日行）。
- **闸门**：`cmd/themecheck` 新增 `field-ink`（7 档缩放：1.00/1.25/1.40/1.45/1.50/1.75/2.00）与
  `field-ink-ctl`（2 条负对照）。判据是**同一取样窗内**「真实 `TextField` 框里的墨迹行数 == 裸
  `material.Editor` 参照的自然行数」，参照与盒共用一个 `inkWindow`（横向从起笔后 3px、宽 110dp；
  纵向上下各让 2px 躲描边）——窗口不一致时参照会虚高一行，量出来是假失败。负对照走的是修复前的旧几何
  （`RoundedBordered` + 上下各 6dp），实测 1.00 档 11<14、1.45 档 17<19；旧几何在 1.40/1.50/2.00
  恰好装得下，所以那三档**不拿它当对照**（恒绿的负对照等于没断言）。
- **一条取证教训**：`gioui.org/gpu/headless` 的 `Window.Frame` 只把 ops 交给 GPU，不跑 input 路由，
  所以 `key.FocusCmd` 无人处理、`gtx.Focused(tag)` 恒为假——**选区背景与光标在这类离屏窗口里永远画不出来**
  （`paintSelection`/`paintCaret` 都要求焦点）。`cmd/editorprobe` 里那段「三帧循环等焦点」是白费的，
  已删；文件头记下了这条局限。要验焦点态只有 `input.Router` 夹具（`router_harness_test.go`）或实机两条路。

### 3.11 图标系统

- 图标集从原型 `db_ops_studio_complete_suite.html` 使用的 Lucide 符号库提取，24×24 视口、线框、禁彩色 Emoji。
- SVG 的 `M/L/C/A/Q` 命令统一转换为绝对坐标的 `M/L/C/Z`。
- 渲染使用 Gio `clip.Path` + `clip.Stroke`；Gio 的 `Move/Line` 是相对坐标，必须用 `MoveTo/LineTo`（历史踩坑）。
- 图标尺寸走 `unit.Dp` token（导航 16dp、面板标题 14dp），描边粗细随 `gtx.Metric` 缩放。
- **`lucide_data.go` 头部那句「Code generated … DO NOT EDIT MANUAL」已经名存实亡**：仓库里没有任何生成器
  （`cmd/genicon` 是个空目录），而 `collapse`/`expand`/`chevron-right`/`window-*`/`copy` 这些符号
  `doc/index.html` 里根本没有，全是历次提交按 Lucide 原稿手抄进 `lucidePaths` 的（`IconCopy` 见 `8040e6a`，
  `IconCollapse` 见 `68a6a54`）。缺字形时就照这个惯例补：在 `lucidePaths` 里加条目（附一句来源注释），
  再在常量块按字母序加名字。手抄的风险只有一条——真有人日后拿生成器覆盖回来，未进 `doc/index.html` 的
  符号会连常量一起消失，编译期立刻报错，不会静默变白块。
- 方向成对的图标要**同轴**：纵向折叠的面板用 `chevron-down`/`chevron-up`（箭头指向面板移动的方向），
  横向折叠的对象浏览器用 `collapse`/`expand`（`«`/`»`）。`chevron-up` 是 `chevron-down` 沿 `y=12` 的镜像，
  即每个点的 `y' = 24 - y`，不要顺手拿 `collapse` 顶替——横竖两套箭头混在一排控件里读不出方向。

### 3.12 三态底色的真像素闸门（`cmd/themecheck.dropdownLadderShots` / `cellSelectionShot` / `tabStripTiers`）

「鼠标划过要有背景色」这句话只有画面能证明：色板两两拉开（3.5.1）、站点确实读了悬停电平，都不等于屏幕上
真画出了一档底色。`cmd/themecheck` 因此补了一组**带输入**的离屏渲染断言，深浅两板各 5 项，另有结果网格
选中格 4 组共 12 项（见下文），页签胶囊 4 组共 10 项。

- **headless 窗口自己不带输入通道**，所以要给排版上下文挂一个进程内 `input.Router`（`gtx.Source = r.Source()`）：
  命中区随帧登记，合成的 `pointer.Move` 才有地方落，`Hovered()` 才会真的翻转。零按键的指针事件不会被
  `gesture.Click` 丢弃（`Source: pointer.Mouse` 且不带 `Buttons` 是合法的 `Move`），但展开下拉必须先给主控件
  一次按下-抬起——按在弹层外的展开动画那帧行的命中区还不存在，故展开后再补一帧。
- **采样点按 token 算出来，不写死像素**：`unit.Metric{}` 让 1dp == 1px，第 i 行的垂直中心即
  `弹层顶(框 Y + InputHeight) + Pad4 + i*DropdownRowHeight + DropdownRowHeight/2`；横坐标取行右端内缩 20px，
  那里必定没有字形。改任何密度 token 都会让断言跟着走，而不是静默失效。
- **四项断言各管一件事**：`row-base` 静止档、`row-hover` 指针所在行真的画出 `HoverControl`、
  `row-sel` 选中档是 `PrimaryContainer`、`row-leave`/`row-follow` 把指针从第 2 行移到第 0 行后
  上一行**退回静止档**且新行亮起。后两条才是这套底色的活性证明——只断言「有一行是悬停色」的话，
  把整列刷成 `HoverControl` 也能通过。
- **同一套「带输入的离屏渲染」也管结果网格的选中格**（`cellSelectionShot`，断言名 `*-cell-sel` /
  `*-cell-right` / `*-cell-rest`）。它是唯一能回答「选中色跟不跟随主题色」的闸门：采样点同样按 token 算
  （表头 `HeaderRowHeight` + 每行 `RowHeight`，取 name 列右端内缩 20px 的空白），跑四组「深/浅 × 蓝/绿」，
  **期望值取自切换强调色之后的当前色板**而不是基线常量——这一组的被测对象正是「换了强调色，选中格跟着换没有」，
  写死蓝会过蓝两组、红绿两组。跑完必须 `theme.SetAccent(config.AccentBlue)` 复原，否则后面的整窗截图被绿色染掉，
  与上一条「闸门在基线上跑」相冲突。
- **同一档底色也管页签胶囊**（`tabStripTiers`，断言名 `tab-<板>:sel` / `:hover` / `:idle` / `:tiers`，
  换强调色后再补 `:sel-accent`）。SQL 查询的页签与 SSH 终端的会话页签用的都是 `components.Chip`，
  所以这一张夹具是两处页签栏的共同闸门。夹具把三颗胶囊**竖排**：胶囊宽度随标题长度变，横排时第二、三颗的
  采样横坐标算不出来；竖排则三颗共用 `tabBoxX + 8`（左侧内边距里，必定是纯底，不会混进字形与 1px 描边），
  行中心由 `ButtonHeightMini` 与 `tabGap` 推出来。
- **页签三档各自断言，且必须两两拉开**。`:hover` 与 `:idle` 是精确值（`HoverControl` / `SurfaceContainerLow`），
  因为这两档是不透明的；`:sel` 只能断言「与带底色不同」——`PrimarySubtle` 是品牌色的 10%/8% **透明**叠加，
  屏幕上落到哪档取决于底下铺的是哪层，写死十六进制等于把合成公式抄第二遍。`:idle` 是负对照（悬停不串行），
  `:tiers` 再确认选中与悬停不是同一色：只分别断言各档等于 token，挡不住「选中与悬停都写成 HoverControl」
  这种按下页签却没有反馈的退化。
- **选中档必须跟着强调色走**（`:sel-accent`）。同一坐标在蓝/绿两遍渲染里必须给出不同的值，这一条正是 6.5
  多会话页签的地基：一页一台主机，页签是用户判断「我在哪台机器上」的唯一线索，选中档若钉死成蓝，选绿主题时
  当前页与背景页看起来一样。实测浅色板两值只差在蓝绿通道（`#F6F7FD` / `#F6F8F7`），拉开浅色非蓝容器仍是有待项。
- **失效验证**：把 `layoutOption` 的 `hovered` 常量改成 `false` 复算，浅/深两板正好 4 项 FAIL
  （`row-hover`、`row-follow`），证实这两条确实咬住了悬停链路而不是碰巧通过。选中格那组同样验过：把
  `layoutRow` 里的 `OptionVisual(true, false)` 换成 `(false, true)`（即误取悬停档），四组 `cell-sel` 全红
  而八组 `cell-right`/`cell-rest` 仍绿——三条断言各管各的，没有互相兜底。
- **闸门必须在色板基线上跑**：`applayout.NewShell()` 会构建设置视图，而它的 `NewView` 里就读持久化偏好并
  `ApplyPreferences`，于是本机 `app_settings.json` 存的强调色会在第一帧渲染之前覆写整套包级色板。开发者选了
  「紫」时，`sel-bar` 采到 `#A78BFA`、选中行采到 `#241A45`/`#EDE9FE`，三条断言在任何改动之前就是红的——
  这不是配色不一致，是闸门把个人偏好当成了被测对象。`main()` 因此在 `NewShell()` 之后补一句
  `theme.SetAccent(config.AccentBlue)`：像素仍对照色板基线，而基线不再取决于谁上次在设置里点过什么。

### 3.13 动作控件点击后的键盘焦点归还（focus home）

Gio 的 `widget.Clickable` 在**鼠标按下**时执行 `key.FocusCmd` 抢走键盘焦点，所以点一次工具栏按钮，
编辑器就失去焦点；F5（`sql_query` 按 `key.Filter{Focus: &page.Editor, Name: key.NameF5}` 过滤）、
Ctrl+Space 这类按焦点分发的快捷键随之无人接收。上一轮为解决「回车重复触发页签」加的
`releaseClickFocus` 只是在消费点击的那一帧把焦点**清空**，快捷键仍然要再点一次编辑器才恢复。

不改 vendored `Clickable`（去掉那次 `FocusCmd` 会连带改变指针派发，见第十一节 09-21 那条），
Gio 也不暴露「上一个焦点持有者」，于是在副本内自己记一份：

- `components.KeepFocusHome(gtx, tag)` 由文本控件每帧登记，**只有 `gtx.Focused(tag)` 为真才改写**。
  `Focused` 读的是上一帧的路由器状态，所以同帧内谁先排版不影响结果，只有一个标签会为真。
- `releaseClickFocus` 归还给这个变量而非清空。按钮按下那一帧焦点在按钮上，输入框的登记自然被跳过，
  标签于是留在「最后一次真正持焦的那个」——正是抬起时要归还的对象。从没登记过时它是 `nil`，
  等价于旧的清空行为。
- 登记点覆盖全部文本控件：`SingleLineEditor`（包住所有 `TextField` 与单行 `material.Editor`）、
  `sql_query` 的 SQL 编辑器、`api_client` 的请求编辑器、`format` 的编辑器、SSH 终端的 `inputTag`。
  这三处多行/终端编辑器不是 `components` 的控件，只能在各自 `Layout` 里显式登记一次。
  DataGrid 的 `gridTag`（只接 Ctrl+C）与下拉框的 `focusTag` 刻意不登记，取舍见 10.2。
- 目标已不在界面上时不需要清理：`FocusCmd` 对本帧没注册键盘输入的标签无效，路由器会自己收回焦点。
  该变量只在 UI 线程读写（排版全部发生在渲染线程），不加锁。

闸门 `focus_home_test.go` 两条走真实 `input.Router`：① 两个输入框排队布局、焦点给后者，点过按钮后
断言焦点回到第二个输入框且不在按钮上；② 无焦点的输入框排在持焦者**之后**，断言归还目标没被它刷掉。
两条都做过还原验证——把 `releaseClickFocus` 退回 `FocusCmd{Tag: nil}` 时①失败，把 `KeepFocusHome`
的持焦判据去掉时②失败。

### 3.14 一行放不下就折行：`NaturalWidths` + `PackRows`

MSSQL 跟踪的筛选行是「N 个 chip + 一个定宽下拉 + 行尾复选框」，原型只有单行。窄窗口下重叠的根因不是
字号，而是下拉的 `Width` 在 `select_box.go` 落成 `Constraints.Min.X`，而 **Min 约束在空间不足时不收缩**：
`Flexed(1)` 报回去的宽度一旦小于内容实际占的宽度，多出来的部分就横过去盖住 `Rigid` 的复选框。
折行是唯一能同时保住「全部筛选项可见」与「复选框不被盖」的做法，前提是**排版前先知道每项多宽**。

- `components.NaturalWidths(gtx, widgets)`：在**无界约束**下量每个控件的自然宽度。测量上下文取
  `gtx.Disabled()` 且换一条 scratch `op.Ops`——禁用事件源后 `Event()` 恒不返回、`Execute()` 空转、
  `Focused()` 恒假，所以既不会把本帧的按下-抬起吃掉，也不会翻转 chip/复选框的选中态；换 op 流则保证
  离屏登记的命中区不会污染真帧。不用宏回放（`op.Record` + `CallOp`）是因为 `SelectBox.Layout` 自己
  就用 `op.Record`/`op.Defer` 画弹层，回放会把指针收集器的节点链重置回根区域。
- `components.PackRows(widths, avail)`：贪心装箱，返回每行的控件个数；`avail <= 0`（额度未知，如离屏渲染）
  时退成单行，保持折行之前的行为。装箱只吞掉「这一行非空且塞不下」的情况，所以单项超宽永远不会被丢掉。
- `avail` 按 `gio.Flex` 自己的算法算，而不是估：整条额度 −（左右 `Pad12`）− `Rigid` 复选框的自然宽度 −
  一条预留的 `filterColGap`（`SpaceBetween` 在那儿插间隙，不给就会让下拉贴上复选框）。剩下的额度按
  `Flexed(1)` 原样下发，因此「每行之和 ≤ 额度」这条不变量成立后，结构上就不可能再重叠。
- 带高随行数长：单行仍是原型的 `ButtonHeightMini + Pad12`，每多一行加 `InputHeight + filterRowGap`，
  色带不会盖住第二行。折行后的行内用 `gio.Rigid(gio.Spacer{Height: filterRowGap}.Layout)` 隔开。
- 每个控件的布局闭包因此一帧走两遍，写闭包时得当成可重入：`filterWidgets` 里那句
  `v.TargetDB.Width = unit.Dp(120)` 是幂等赋值，可以留；往里塞计数器或消费事件就是 bug。

闸门分两层：`wrap_test.go` 测原语（装箱表驱动、`avail` 1..700 全扫不断言「不丢控件且每行塞得下」）、
`mssql_profiler/filter_layout_test.go` 测接线（700→2400 逐 10px 扫窗口宽度，断 `avail > 0`、每行之和
不越额度、控件总数不变、窄窗口确实发生了折行，并断色带高度按行数线性增长）。
`NaturalWidths` 的两条「不偷事件 / 不翻状态」用例做过还原验证：把 `gtx.Disabled()` 换成 `gtx` 后两条都失败
（判据分别按 op 流指针认测量轮、在帧首记录布尔值再比较，都踩得住）。

### 3.15 折行方案的测量缓存

3.14 那套两遍排版是**每帧**两遍：跟踪页流式刷新时每秒三十帧，11 个控件按无限宽度量两遍纯属白烧 CPU。
`planFilters` 现在先把输入收进 `filterWrapKey`（主题指针 + `Min.X`/`Max.X` + `PxPerDp`/`PxPerSp` +
10 个 chip 的文本与选中态 + 目标库当前文本 + 滚屏勾选态），键没变就直接复用上一轮的 `filterPlan`。

- 键里放的必须是**决定宽度的全部输入**。漏一项就表现为「窗口拉窄了却还按旧分行」，又回到下拉压住复选框的老
  问题，所以 `filterWrapKey` 是逐字段列出来的，不是哈希出来的。
- 缓存的是闭包列表本身，因此这些闭包一帧要能重入（同 3.14）；主题指针进键是因为闭包捕获了 `th`——
  换肤后必须重建，否则新色板只能等到下一次宽度变化才生效。
- `chipOrder [filterChipCount]*components.Chip` 同时喂给「取指纹」和「建闭包」。定长数组让
  「加了第 11 个 chip 却忘了改 `filterChipCount`」在**编译期**报错，而不是运行时悄悄折错行。
- 密度/`ui_scale` 改动会换掉 `PxPerSp`/`PxPerDp`（见 `theme.ScaleMetrics`），所以设置里调密度不需要额外的失效钩子。

闸门是 `TestPlanFiltersCachesMeasurement`：连打 5 帧同输入断 `wrapMeasures` 仍是 1（缓存没被绕过），
再逐项改 chip 文本、目标库文本、窗口宽度，断每项都恰好多量一次（缓存没把有效输入当噪音）。

### 3.16 运行期内存取证日志（`runtime-mem.log`）

状态栏右下角那个「内存 xxx MB」读的是 `runtime.MemStats.HeapAlloc`——活对象**加上还没被回收的垃圾**，
既不是工作集也不是提交内存。基线也是这么显示的，所以它不是 Phase 6 加的东西，但它只说明「堆上现在有多少」，
解释不了「多少才叫高」。于是 `internal/diagnostics/runtime_log.go` 每 2 秒往
`%APPDATA%\DBOpsStudio2026\runtime-mem.log` 追加一行：

```
up=2m13s heap=412.7MB inuse=… heapSys=… idle=… sys=… nextGC=… objs=… totalAlloc=… stackSys=…
| gc num=41 pause=0.35ms gogc=default(100) memlimit=off | goroutines=12 | 活动=SQL查询 |
[SQL跟踪] 事件… 去重键… 去重文本… 环形…/50000 环形驻留… | [Ora跟踪] … | [SQL查询] 页签… 结果行… 结果文本… 网格文本…
```

- 判口径先分两列：`sys` 是 Go 向系统要到的全部内存（对齐任务管理器），`heap` 是还挂在堆上的字节数。
  `nextGC` 用来分辨「翻倍」是真涨了还是 GC 还没收：GOGC=100 时目标就是活堆的两倍，跑完大查询后平台抬到
  两倍是**默认策略**而不是泄漏。全仓库没有任何地方调过 `SetGCPercent`/`SetMemoryLimit`，而 go1.20 的
  `runtime/debug` 没有读回接口，所以 `gogc=`/`memlimit=` 两列直接读环境变量。
- 采样仍在 `NewShell` 起的那条 goroutine 上（`ReadMemStats` 会 STW，不能放进帧路径），但**归属只能在 UI
  线程算**：页签表、事件表只由布局线程保护。于是 `Shell.Layout` 每 2 秒调一次 `snapshotMemoryAttribution`，
  把实现了 `MemoryView`（`MemoryReport() string`，见 `module_view.go`）的各模块数字拼进一个 `atomic.Value`，
  采样 goroutine 只读这个串。首帧一定采一次（`runtimeSnap` 零值放行），日志第一条就带基线。
- 归属只报**存活量**，不改任何行为：`QueryPage.ResultBytes` 在 `applyResult` 已有的那次遍历里顺带累加，
  `DataGrid.TextBytes()`/`Engine.MemStat()`/`RingBuffer.RetainedBytes()` 都是纯读。两处口径要记住：结果集与
  网格**共用同一批字符串**（`append([]string{idx}, line...)` 只复制切片头），所以「结果文本 ≈ 网格文本」是
  预期而非重复分配；而环形队列的 `Pop` 只挪 `head`、不清槽位，已消费事件的文本仍被数组钉住，`环形驻留` 记的
  就是这一份（覆盖槽位时才回落）。
- 这条日志是按域懒初始化的长期设施（与 `schema-browser.log` 同一套形状），不是临时 `println`。
- **2026-09-22 第一次实机读数把结论定了**（一次 `结果行26165 列169` 的查询）：稳态
  `heap=406.7MB inuse=446.2MB idle=13.5MB nextGC=442.2MB gogc=default(100) gc num=18`，之后 12 个采样点
  `heap` 一字节没动、`objs` 每 2 秒只 +36。四条判据一次全清：① **不是 GC 平台期**——`idle` 只有 13.5MB
  且 `heap` 已贴着 `nextGC`，这 406MB 几乎全是活对象，调 `SetGCPercent`/`SetMemoryLimit` 省不下来；
  ② **不是泄漏**——稳态无增长曲线；③ **与跟踪模块无关**——全程 `事件0 去重键0 环形驻留0B`，
  原计划里「去重索引改有界 LRU」这一项对本场景没有收益，先划掉；④ **成本在形状不在数据**——
  文本只有 15.1MB，442 万个单元格的「索引形状」才是大头，详见 3.17。任务管理器对的是 `sys` 那列（484.7MB）。
  ①那条只对**稳态**成立：第二份读数表明 `sys` 跟的是执行期的瞬时峰值，峰值那一档 `SetGCPercent` 仍然有得谈，
  见 3.18 末尾。

闸门：`TestSnapshotMemoryAttribution` 断三个大 holder 都在串里、未实现 `MemoryView` 的模块不许出现；
`TestSampleRuntimeMemoryWritesLine` 断这一行真的落到盘上且关键字段齐全；
`TestRingRetainedBytesCoversHeldSlots` 钉住「`Pop` 不回收文本、覆盖才回落、被拒的 `Push` 不改计数」。
另外 `TestShellLayoutSmoke` 现在顺带把三个 `MemoryReport` 在空引擎/空结果集下各跑了一遍——采样挂在定时器上，
panic 会带走整个应用。

### 3.17 结果集只存一份索引，其余交给堆画像

3.16 的读数里有一笔账对不上：406MB 活堆中结果文本只占 15.1MB，两份行索引按算术约 142MB，**还剩约 160MB
归属日志说不清**。这一节处理「说得清的那 78MB」，并把「说不清的部分」变成可查的东西。

- **同一批单元格存了两份索引**。`applyResult` 过去既把 `rs` 整体留在 `page.Result`，又把每行
  `append([]string{idx}, line...)` 交给网格——字符串是共享的（所以「结果文本 ≈ 网格文本」是预期），
  但每格 16 字节的**切片头**被复制了两遍。用 stdlib 写了个同形状的探针实测：26165×169、内容 26.4MB 时
  第一份 `[][]string` 占 115.5MB，**加第二份 `[]Row` 再多 78.2MB 且对象数几乎不涨**（`objs +33987`，
  正是每行一条表头 + 行结构），确认这 78MB 是纯索引开销。而全仓库只从第一份读过 `len()`
  （`MemoryReport` 的行数、状态栏「共 N 行」、页签标题三处），所以改成：`page.Result` 只留 `Columns`，
  行数记进 `QueryPage.ResultRows`，`applyResult` 不再保留 `Rows`。三个读点全部改走 `ResultRows`，
  行为与显示一字不变。
- **导出快照同样别复制**。`snapshotExportPage` 原先逐行 `append` 重抄单元格表头，导出一个大结果集时
  瞬时再要 78MB。改成 `append([]components.Row(nil), page.Grid.Rows...)`：行结构按值拷两份（导出期间
  原页被换掉也互串不到），单元格与徽标切片共用——换结果是整体替换 `Grid.Rows`，从不原地改写某一格，
  所以只读方共享是安全的。
- **剩下那 160MB 用堆画像查**：`diagnostics.WriteHeapProfile(tag)` 把 `runtime/pprof` 的 `heap` 画像
  （默认 `MemProfileRate` 就是开的，按调用栈采样存活字节）写成 `%APPDATA%\DBOpsStudio2026\heap-up<N>s-<M>mb.pprof`，
  `go tool pprof -top` 直接可读。`Shell.writeHeapProfileIfNeeded` 的闸是：越过 128MB 才落第一份、
  之后每比上一份涨一半再落、一次运行封顶三份（每份要遍历整堆，百毫秒量级）。**自动路径由
  `EnableHeapProfiles()` 控制，只有 `cmd/studio` 会开**——测试和 `cmd/themecheck` 一次跑会造出十几个
  `Shell`，各自的采样器都在跑，不开这个闸的话一次 `go test` 就往用户目录丢了 27 个画像文件（实测发生过）。
  这两份画像已经给出 160MB 的答案——**不是驱动缓冲，是字体回退**，见 3.18。

闸门：`TestApplyResultStoresCellsOnce` 断 `Result.Rows` 必须是 `nil`、行数改由 `ResultRows` 记账、
网格内容与取证串都跟着走；`TestSnapshotExportPageSharesCellSlices` 两头都锁——单元格表头必须共用
（`unsafe.SliceData` 比指针），行数组必须各一份（否则原页改写会串进导出）；
`TestWriteHeapProfileIfNeededIsGated` 用六步表驱动钉住「未越线不落 / 首落 / 没涨一半不落 / 涨过 1.5 倍再落 /
第三份 / 封顶不落」并断落下来的文件非空；`TestHeapProfilesOffByDefault` 反向保证没开闸时一份都不写。

### 3.18 堆画像点名的不是数据库驱动，是字体回退：一个编辑器字族多花 35MB

两份画像（`heap-up14s-155mb.pprof` / `heap-up22s-412mb.pprof`）把 3.17 那笔「说不清的 160MB」结清了，
答案不在数据库驱动上。412MB 那次采样总量 184.28MB（堆采样只抓到大块，绝对值偏低，看比例即可）：

| 调用栈 | 采样存活 | 占比 | 是什么 |
|---|---|---|---|
| `fontscan.(*footprint).loadFromDisk → font.ParseTTC → api/font.NewFont` | 110.20MB | 59.8% | **系统字体解析**：`ParseGlyf` 64.29MB + `loader.RawTable` 44.89MB |
| `sql_query.appendCurrentRow`（`readSQLResult` 一路下来） | 61.92MB | 33.6% | 网格那一份单元格索引（④之后只剩这一份）＋ `sqlValueString` 4.5MB |
| `gioui.org/gpu` + `internal/ops` + `input.Router` | ~9MB | 5% | 帧资源与事件，正常量级 |

再叠上归属日志自己报的 `结果文本15.1MB`，3.16/3.17 的账就全平了。**没有驱动接收缓冲、没有第三种隐藏持有者。**

机制要看 go-text v0.1.1 的两处（都是依赖侧，本仓库不改）：`font.ParseTTC` 对集合里**每一个面**都调
`api/font.NewFont`，而 `NewFont` 会把整张 `glyf` 表**所有字形一次性解析完**挂在 `Font` 上；
`footprint.loadFromDisk` 只要其中一个面（`return faces[location.Index]`），却已经把整个文件读完。
用一个跑在真实 `fontscan` 路径上的临时探针量到（探针不入库，方法可复现：同一 `FontMap` 上按界面出现顺序
依次 `SetQuery`+`ResolveFace`，每步前后 `runtime.GC()`＋`HeapAlloc`）：

| 应用真实发出的字族查询 | 回退落到的文件 | 该步新增存活 |
|---|---|---|
| UI 默认 `Segoe UI, Microsoft YaHei UI, Microsoft YaHei, sans-serif` | segoeui.ttf ＋ **msyh.ttc#1** | +39.3MB |
| 编辑器 `Consolas`（`theme.CurrentEditorFont`：DataGrid 单元格、热力格、SQL 编辑器、补全浮层、api_client、format） | **simsun.ttc#1** | **+34.7MB** |
| 跟踪表 `monospace`（mssql/oracle profiler 两处 `lbl.Font.Typeface`） | simsun.ttc#1（已在内存） | +0.0MB |
| 假设的 `Consolas, Microsoft YaHei UI` | msyh.ttc#1（已在内存） | **+0.0MB** |
| SemiBold（23 处表头/徽标/按钮） | **msyhbd.ttc#1** | +33.8MB |
| `… → — · ✓` | consola.ttf ＋ DejaVuSansMono_0.ttf | +2.4MB |

单文件的量级：`msyh.ttc` 18.8MB/2 面 → 73.5MB，`simsun.ttc` 17.5MB/2 面 → 69.5MB，`msyhbd.ttc` 16.1MB/2 面
→ 67.6MB，且「只保留其中 1 个面」与「保留全部面」的存活字节**一模一样**（两个面共享表缓冲与字形表），
所以碰到一个中文集合就是 ~70MB 起、且不会归还（`FontMap` 长期持有）。三条结论：

- 中文界面的 `msyh.ttc`（39MB）是设计成本，删不掉。
- **`simsun.ttc` 那 35MB 是纯浪费**：Consolas 没有汉字，中文 Windows 上 fontscan 的回退给的是 SimSun，
  于是第二个 17.5MB 集合被整个解析进内存。把 CJK 族追加进编辑器字族后，拉丁字符仍是 Consolas，汉字改用
  已驻留的雅黑，探针实测增量为 0。**唯一可见变化**是编辑器里的汉字从宋体变雅黑（全角宽度不变，对齐不受影响）。
  ——这一条 2026-09-22 经授权后已落地，做法与收口点见下面「字族收口已落地」。
- `msyhbd.ttc` 的 34MB 是 23 处 SemiBold 换来的，量级与浪费那 35MB 同档，但它是设计取舍而不是 bug。

**字族收口已落地**（2026-09-22，授权范围：只处理字体回退这一项）：新增
`theme.TypefaceWithCJKFallback(family string) font.Typeface`，规则是**只追加、不替换、可重复调用**——
排在第一位的始终是用户选的那个族（拉丁字形一点不动），只有前面的族盖不住某个字形时才轮到雅黑；
追加的名字写死成带 "UI" 的 `Microsoft YaHei UI`，因为探针实测 `"Microsoft YaHei"` 会落到 msyh.ttc 的
第 0 面、同一个文件再解析一遍（+36.8MB），比省下的那 34.7MB 更贵。收口的四个口：

| 位置 | 原来 | 现在 | 拉丁用字 |
|---|---|---|---|
| `theme.CurrentEditorFont()` | `currentEditorTypeface` | 加兜底 | 不变（Consolas） |
| `mssql_profiler` / `oracle_profiler` 详情面板 | `lbl.Font.Typeface = "monospace"` | `theme.TypefaceWithCJKFallback("monospace")` | 不变（DejaVu Sans Mono） |
| `sql_highlight.go` 的行测量标签 | 写死 `font.Font{Typeface: "Consolas"}` | `theme.CurrentEditorFont()` | 不变，且**顺带修掉**「用户改编辑器字体后高亮层按 Consolas 量」这个既有的量/画不一致 |
| `ssh_terminal.effectiveTerminalFont()` | 用户设置原值 | 加兜底 | 不变 |

`app_settings.json` 里存的仍是用户选的原值（`editor_font: "Consolas"`），兜底只在取用时加上，
往返读写不会叠出第二个。探针还确认了一件关键事：`"monospace, Microsoft YaHei UI"` 这种「generic 打头 +
追加具体族」是有效的（汉字走 msyh.ttc#1、拉丁留在 DejaVu），所以两处跟踪详情面板可以只加兜底而不换字族。
闸门：`TestTypefaceWithCJKFallback`（五条表驱动 + 一条设置往返，钉住「不重复追加」与「必须是带 UI 的那个名字」）。
其余全量闸门见第十一节对应行。

另一条要改口径的结论：**`sys`（任务管理器那一列）跟的是瞬时峰值，不是稳态。** ④把稳态 `heap` 从 406.7MB
压到 324.7MB（`objs` −42 万，与「少一份行索引」吻合），但执行期峰值 `inuse=502.3MB`（up=24s）把 `heapSys`
顶到 515.5MB，`idle=117.7MB` 在 54 秒窗口内没还给操作系统，于是 `sys` 反而从 484.7MB 涨到 **544.0MB——过线的是峰值**。
所以 3.16 里「`SetGCPercent`/`SetMemoryLimit` 无效」这句只对稳态成立：峰值那一档 `nextGC` 给了 2× 活体的余量，
降 GC 百分比会推迟 ratchet。要真正回到 500MB 以下，只有削峰（结果集行数上限＋流式导出，见 3.17 的 ⑤）
与让 GC 更早收（一行 `debug.SetGCPercent`）两条路，两者都要另行授权；另有一项零成本的实机复核：
把大结果集摊开着静置几分钟，看 `idle` 是否被 scavenger 还给系统（本机日志只跑到 54 秒）。

——其中「结果集行数上限」已于 2026-09-22 经授权落地，做法见 3.19；流式导出与 `SetGCPercent` 仍待授权。

### 3.19 结果集熔断发生在读取阶段，不是读完再丢（Row Limit）

产品口径由用户当日给出：**「系统设置里加上选项，可以设置查询返回所有的数据，或者返回固定的查询行数。」**
落点是一个持久化的「默认行数上限」，不是界面层的截断显示。

**为什么必须落在读取阶段。** 3.17/3.18 已经把量级算清：每行的代价约 3.3KB（170 个 16 字节切片头 = 2720B，
加本行文本 577B），26165 行那次把执行期峰值顶到 `inuse=502.3MB`。如果先读完再 `rs.Rows = rs.Rows[:limit]`，
几百兆照样在堆上走一趟——峰值一分不少，只砍稳态，而任务管理器看的是峰值。所以现在是在
`appendRemainingRows` 的循环里停：

```go
for rows.Next() {
    if limit > 0 && len(rs.Rows) >= limit {
        rs.Truncated = true
        return nil
    }
    ...
}
```

剩下的行没人读，交给 `rows.Close()`（`executeQuery` 里 `defer conn.Close()`/`rows.Close()`）丢弃。
峰值与稳态一起受控，1000 行只值 3.3MB。

**截断是证据，不是猜测。** 循环是在 `rows.Next()` 已经多取出**一行**之后才 return 的，所以
`Truncated = true` 意味着数据库确实还有下一行；恰好等于上限的结果集不会被误报成截断。
代价是一次多余的 `Next()`（驱动只往已有缓冲吐行，不会再发查询），换来的是不必另开 `COUNT(*)`——
那要第二次访问数据库，而且改写原语句语义（`TOP`/`OFFSET`/聚合的计数并不等价）。

**配置语义用 `*int`。** `AppSettings.QueryRowLimit` 是指针：`nil` = 用户从没设置过 → `DefaultQueryRowLimit`
（1000），显式 `0` = 不限（`QueryRowLimitUnlimited`）。「不限」必须是能落进 `app_settings.json`、
且加载后不被 `WithDefaults()` 当成缺省吃掉的取值，所以不能用「0 表示默认」的写法。
`EffectiveQueryRowLimit()` 顺带把负数回落成默认，`IntPtr` 是给这类「0 有意义」的配置项声明默认值用的。

**生效路径两条，都不是轮询。** ① `sql_query.NewView()` 启动时读一次持久化偏好（与 `ssh_terminal.NewView()`
同一先例）——用户可能从没打开过设置中心，熔断行数也要在首次执行前就位；② 设置中心改档位时经
`settings.SetQueryRowLimitChanged` → `sql_query.SetQueryRowLimit` 实时下发（与
`SetSSHTerminalSettingsChanged` 同一先例，注册回调时立即回灌一次当前值，所以两条路不会打架）。
`runQuery` 在起后台读取协程**之前**把 `v.queryRowLimit` 取成局部快照再往下传，读取侧不再跨线程读 UI 字段；
已经在跑的查询不受影响，下一次执行按新上限读取，因此改设置不必重开页签。

**设置树与选项。** 新增分组「数据库与查询」（`nodeDatabase`，图标 `icons.IconDatabase`）排在编辑器与通用之间，
叶子「默认行数上限 (Row Limit)」→ `nodeRowLimit`，档位 `不限 / 100 / 500 / 1000 / 5000 / 10000`。
`rowLimitIndex` 把列表外的历史值回落到默认档，`rowLimitValue` 越界返回默认值，所以旧文件里的野值不会读成空档。
顺带把 `clicks` 数组改成按最后一个节点 id 定长（`[nodeSSHTerminalBackground + 1]widget.Clickable`），
新增设置项时不必再记得手改数组大小。提交条件比对的是「下拉映射出的值 vs 偏好」而不是「这一帧 vs 上一帧的
下标」——档位由 `applyRuntimeSettings` 从偏好回灌，任何一侧变化都会收敛，不依赖易漏的「变化前快照」。

**三处限制写在脸上，不藏。** ① 排序、导出（CSV/XLS/XLSX）与复制都只覆盖**已读回的行**（`exportResult`
读 `page.Grid.Rows`），上限因此同时是导出的上限——要导全量就把档位调到「不限」再执行。这也是没有顺手把
导出改成流式的原因：那会悄悄改变「导出内容 = 屏幕内容」的既有口径。② 截断标记落在两处：状态栏
「（已达行数上限 N，后续行未读取；可在设置中心调整「默认行数上限」）」会被后续操作冲掉，页签标题
「结果集 1 (N 行·已截断)」不会。
⚠ **订正（2026-09-24）**：上面这句后半段在写下时是**假的**——`layoutResultBand` 每帧把页签文案重写成
不带后缀的版本，而当时那条单测只调 `applyResult` 不排版，于是假绿。真行为是「两处都看不到」，已修并补了
走一帧真实排版的闸门，详见 6.3.6 的 D1。③ 这一行设置**不在 1:1 原型里**（`doc/db_ops_studio_complete_suite.html`
的全局设置树没有该分组），属于按用户当日要求新增的产品能力，不计入换肤偏差。

**没有做翻页式懒取**（「默认只查 1000 行，按上下页续取」）。两条机制都不划算：保留 `*sql.Rows` 与连接
要在半读的 SELECT 上长期持共享锁（SQL Server），还得管页签切换/刷新/关闭的生命周期；改写 SQL 加
`OFFSET/FETCH` 需要稳定 `ORDER BY`，且 DML、`WITH`、多语句批包都套不进去。而当时网格里的分页条
（`PageCount()` 由 `len(g.Rows)` 推总页数、印「起止行 / 总行数」）翻的其实只是已读回的那 1000 行，
长得像服务端翻页、做的是本地滚动——这处错位已于同日整体删除，见 3.20。
当前实现是「上限 + 显式截断标记」，不假装屏幕上那是全量。

**闸门 8 条**：`TestReadSQLResultStopsReadingAtRowLimit`（五档表驱动：不限 / 上限小于行数 / 上限等于行数 /
上限大于行数 / 上限一行，并让 fake 驱动记「真正交出的行数」，钉住熔断发生在读取阶段而不是读完再丢）、
`TestApplyResultMarksTruncatedInTabLabel`、`TestNewViewUsesPersistedRowLimit`、
`TestQueryRowLimitDistinguishesUnlimitedFromUnset`（含「不限」保存后重载不丢、负值回落）、
`TestQueryRowLimitSelectPersistsAndNotifies`（注册回调立即下发 + 选「不限」落成显式 0 并持久化）、
`TestQueryRowLimitSelectReflectsExternalChange`、`TestDatabaseSettingsPageRendersRowLimit`、
`TestRowLimitOptionMapping`。gofmt、全量 test、vet(amd64+386)、`themecheck`、`bash build.sh` 全绿。
**削峰还剩两刀未授权**：`applyResult` 那份双写（3.17 实测 78MB）与流式导出（XLSX 用 `excelize.NewStreamWriter`、
XLS 由 `strings.Builder` 改为直接写文件）。

### 3.20 分页条整体撤掉：翻页要么重查数据库、要么骗人，两者都不要

用户拿一张「网络结果 (第 1 页 · 1000 行) ＋ `« < [1] > 第 1-1000 行 · 每页 1000 行`」的截图要求：
**「点下一页再查 1000 行，而不是现在这种查出 1000 行，然后上一页下一页的翻看。」**
这句话点出了 3.19 落地后真实存在的错位——网格里的分页条翻的是**已经读回的那 1000 行**，
它长得像服务端翻页，做的却是本地滚动，容易被当成「下一页还有」而其实数据库里根本没取。

服务端翻页的先决条件在 3.19 末尾已经列过：每页一次真实查询，而 `OFFSET/FETCH` 没有稳定 `ORDER BY`
就会在两页之间重复行或漏行。就此问过用户「用户 SQL 里没写 ORDER BY 时怎么办」，答复是
**「那就去掉上一页下一页的功能，就只使用系统设置中的行数限制」**。于是分页这条能力整体删除，
而不是留着一个会误导人的翻页器。

**删掉的东西**（不留「把 `PageSize` 设成 0 就关掉」这种没人走也没人测的分支）：

| 位置 | 删除内容 |
|---|---|
| `components/datagrid.go` | `PageSize` 字段、`page`/`pagePrev`/`pageNext`/`pagerReady` 状态、纵向 Flex 末尾那条分页带 |
| `components/datagrid_sort.go` | `SetPage`/`Page`/`PageCount`/`pageOffset`/`viewCount`/`layoutPager`/`pagerSummary`/`ensurePager` |
| `sql_query/view.go` | `resultPageSize = 200`、`newPage` 里的接线、`applyResult` 的 `SetPage(0)` |
| 闸门 | 4 条分页单测 + `pager-line`/`pager-bg`/`pager-sum` 三条像素断言（`themecheck` 40→37 项） |

`viewCount()` 的五个调用点直接换成 `len(g.Rows)`；`dataIndex(view)` 不再叠加页偏移，只剩排序置换。

**排序照旧保留**，它与分页是两件事：置换不改写 `Rows`、行点击回报原始下标、换结果时 `SetSort(-1, true)`
的契约一字未动，`datagrid_sort_test.go` 剩 8 条，其中 `TestDataGridSortedViewMapsToData` 与
`TestDataGridRowClickReportsDataIndex` 由原来「排序 + 第 2 页」的组合改成纯排序断言（降序 25 行的首行
必须落回原下标 24，行点击回报 24/23 且选中态落在原行）。SQL 查询侧 `TestApplyResultResetsSortAndPage`
改名 `TestApplyResultResetsSort`，并补一条断言：30 行结果全部进网格，不再切页。

**现在的行为**：一次执行读回多少行就滚多少行（`gio.List` 只渲染视口内的行），行数由 3.19 的上限控制——
默认 1000 行约 3.3MB。要看更多就调高上限或选「不限」，界面上不再有「下一页」这个暗示。

**代价说清楚**：「不限」档下两万六千行是一条到底的长列表，只能靠滚轮与滚动条定位，没有跳页。
这是选择的代价，不是缺陷。以后若要恢复翻页，先决条件不变：**稳定 `ORDER BY` ＋ 每页一次真实查询 ＋
重做分页器**（总页数不能再由 `len(g.Rows)` 推，见 3.19）。

**与原型的关系**：`doc/db_ops_studio_complete_suite.html` 里搜不到任何分页条、每页行数或跳页控件，
所以撤掉之后结果区反而更贴 1:1；§10.2 原先那条「分页只做上一页/下一页，没给跳页输入框和每页行数选择器——
原型里没有这两处控件」的欠账描述随之作废。

### 3.21 三级文字墨色的对比度下限（`palette_test.go`）

用户 2026-09-23 报「文字颜色看起来比较淡不够清晰」，根因是**第三级文字墨色的对比度**，不是渲染、不是字号、
也不是字重：`ColorOutline` 当时是深色 `#475569` / 浅色 `#94A3B8`，在卡片底（深 `#12141C` / 浅 `#F1F5F9`）上
只有 **2.43:1 / 2.34:1**——不到 WCAG AA 正文要求 4.5:1 的一半。三级阶梯原本是 `16.8 : 7.2 : 2.4`，
第三档掉得太狠，读起来就是「看不清」。

**这一档承载的是真话，不是装饰**：资产地址、连接状态、KPI 卡标签与副行、空态原因、事件时间戳、页脚注释、
输入框占位符、图标与滑块手柄——全仓 **53 处引用**（含 2 处测试断言；50 处落在 `internal/` 交付代码里，
另 1 处在开发探针 `cmd/editorprobe`），`home` 一个模块 19 处。用户截图取证：资产卡文字列里
只有两种墨色，主文字与这一档；KPI 卡上除大数字外全部走这一档。

| 板 | token | 旧值 | 新值 | 卡片底对比度 | 9 种不透明承载面里的最差档 | 主色选区蒙色底 |
|---|---|---|---|---|---|---|
| 深 | `ColorOutline` | `#475569` | **`#8291A7`** | 2.43 → **5.74** | **4.85**（`SurfaceContainerHighest` `#1F2430`） | 4.37（orange，**不承诺**，见下） |
| 浅 | `ColorOutline` | `#94A3B8` | **`#556377`** | 2.34 → **5.58** | **4.89**（`SurfaceContainerHighest` `#DFE7EF`） | 4.53（rose，**不承诺**，见下） |

- **只改色值，不动使用点**（口径已订正）：53 处引用在**闸门覆盖的 9 种不透明承载面**上一次性达标，含此前不在
  视野里的 `sql_query` / `ssh_terminal` / `settings`。**「全承载面达标」是不成立的**——半透明的主色选区底
  （`PrimaryHighlight`，主色 16%/12% 蒙色）上的弱化档在 6 个强调色里有 4 个不到 4.5（orange 4.37 最差），
  已另立一条测试覆盖，并把全仓**唯一**一处落在那种底上的弱化档（SFTP 修改时间列）改走次要档；从那以后
  「弱化档不得落在半透明主色选区上」就是一条硬约束。曾考虑「新增 `ColorTextTertiary` 再逐处判定真话与装饰」，
  被否——工程量最大而收益只是让未来的 hint 能更淡，当前没有这样的需求。
- **闸门：4 条色板断言 + 1 条源码扫描**，全在 `internal/ui/theme/`：
  1. `palette_test.go: TestTextTiersMeetContrastFloor` —— 判据三条：主文字 ≥ 7:1、次要与弱化档 ≥ 4.5:1、三级**对
     卡片底的对比度**严格递减。第三条不能写成比亮度——深色板越弱越暗、浅色板越弱越亮，两板方向相反，只有对比度
     是同向的尺子；严格递减同时拦下「把三档抬成同一个颜色」这种把层次做没了的改法。表面清单 9 种：`Surface`
     + 四级容器 + 悬停底 + 编辑器表面 + 终端表面 + 告警卡的 `ErrorContainer`（终端表面是保守项——实际没有弱化档
     文字落在它上面；编辑器表面确有：API 客户端的 hint）。带防空过兜底 `len(surfaces) >= 9`。
  2. `TestStateContainerPairsKeepReadableInk` —— 6 对 `On*Container`/`*Container` × 2 板 ≥ 4.5。**全仓最脆的一处**：
     深色 blue 是 4.52，余量 0.020，已在注释里写明改色前先代算。
  3. `TestTextTiersHoldOnPrimaryTintedSelection` —— 6 强调色 × 2 板 × 2 种底（`PrimaryHighlight` 蒙在
     `SurfaceContainer` / `SurfaceContainerLow` 上）断主文字 ≥ 7、次要 ≥ 4.5。**刻意不对称**：弱化档在这里不承诺，
     理由与代价写在测试注释里（要达标得把 Outline 再抬 ~4%，与次要档的层次会进一步收窄）。
  4. `TestPrimaryInkOutranksPlainInk` + `TestDisabledInkStaysVisiblyWeakerThanTertiary` —— 两条**层次不变量**：
     主色墨在任何承载面上都必须比弱化灰与 `Primary` 本身更醒目；禁用墨必须比弱化档更弱、又不低于 2.0。
  5. `primary_ink_gate_test.go: TestTextInkNeverUsesFillColor` —— **扫源码**：`lbl/label/arrow.Color` 与
     `textCol/titleCol` 不得取 `ColorPrimary`。色板闸门只看取值、看不见「哪个 token 用在哪」，语义错而取值全达标
     正是这个盲区；新写的视图不会登记进任何清单，只有全量扫描拦得住（同一教条见
     `components/dialog_button_gate_test.go`）。带两条防哑兜底（扫到 < 40 个 .go 文件、匹配 < 30 处赋值即 Fatal）。
  **负对照实测**：把两个色值还原成旧值 → 18 条断言全红（9 表面 × 2 板）；把排序表头改回 `ColorPrimary` →
  源码扫描闸门报出该行。
- **抬这一档连带修掉的三个副作用**（都是抬完才显形的，由同日独立审查逐条取证）：
  ① **禁用态被一起抬亮**：`ColorOutline` 原本兼任 Button / IconButton 的禁用墨色，抬档后禁用图标 6.10 对上启用
     态 6.05——几乎相等，「图标变暗」这个禁用信号没了（测试对禁用态外观零断言，是闸门盲区）。修法见 3.22。
  ② **主色当文字比灰档还淡（层次反转）**：`ColorPrimary` 是**填充色**（#3B82F6 给实心按钮配白字，5.17），当文字
     在深色底上只有 4.67~5.00、浅色 4.39~4.72，抬完灰档之后反而更淡。DataGrid 排序表头（4.67 vs 5.36）、
     设置选中项、SFTP 目录名、连接面包屑、API 历史的状态标签共 13 处文字改用 `ColorOnPrimaryContainer`；
     图标 / 边框 / 滑块 / 光标继续用 `Primary`——这个分工是 `settings/view.go:802` 早就写下的先例。
  ③ **收藏星状态反转**：同一个 `IconStar` 字形下未收藏 5.74 亮于已收藏 5.00，收藏与否读反；已收藏档改
     `ColorOnPrimaryContainer`（7.23/7.96）。三条都由 `TestPrimaryInkOutranksPlainInk` 一类不变量与源码扫描闸门守住。
- **`Outline` 是文字 token，不是描边 token**：真正的 1px 细线走 `OutlineVariant`。这次的病理根源就是
  MD3 语义里「描边色」被顺手当成了第三级文字色，已在 `palette.go` 的结构体注释里写明，避免下一个人再走回去。
- **没有动的两处**：`OnSurfaceVariant`（深 7.17 / 浅 6.92，本就达标）与字号阶梯。三级阶梯因此收窄到
  `16.8 : 7.2 : 5.7`（深）/ `16.3 : 6.9 : 5.6`（浅）；若日后觉得次要与弱化档拉不开，要抬的是**次要档**
  （深 `#94A3B8` → `#A5B2C4`），不是把弱化档压回去。
- **与既有结论的关系**：第十一节 09-22 那笔已经证伪过两个杠杆——`.5sp` 字号整数化对 100% 屏零作用、
  `font.Medium` 在系统字体集里没有对应字面；那次修的是**密度导致字号掉档**（「发虚/边缘糊」），
  本次是**对比度**轴，两者不是同一件事，可以叠加。
- **偏离原型**：原型 `text-darkops-muted` 是 `#64748B`，本轮取值比它更亮（深板）。3.3 节那条
  「以任务书 token 为准」的约定在字色这一档让位于「可读性优先」，属用户明确要求的偏离。

### 3.22 四级墨色阶梯，以及「文字墨色不得用填充色」

3.21 抬档之后，本工程的墨色阶正式定为四级，选档只看这张表；四条闸门在 3.21 已列，这里只写**怎么选**：

| 级别 | token | 深 / 浅 | 下限 | 用在哪 |
|---|---|---|---|---|
| 一级 主文字 | `ColorOnSurface` | `#F1F5F9` / `#0F172A` | ≥7:1 | 正文、表格单元格、标题 |
| 二级 次要 | `ColorOnSurfaceVariant` | `#94A3B8` / `#475569` | ≥4.5:1 | 面板小标题、标签、表头、元数据列 |
| 三级 弱化 | `ColorOutline` | `#8291A7` / `#556377` | ≥4.5:1（仅不透明面） | 占位符、hint、空态原因、时间戳、页脚 |
| 四级 禁用 | `ColorDisabled` | `#475569` / `#94A3B8` | 无 AA 要求（WCAG 1.4.3 豁免），但必须**明显弱于三级**且 ≥2.0 | 只给禁用控件 |

- **四级为什么必须独立存在**：三级与四级是**相反**的诉求——三级要「读得清」，四级要「显得不可用」。2026-09-23
  之前两者共用 `ColorOutline`，抬三级时禁用态被一起抬亮，禁用图标与启用图标对比度几乎相等（6.10 vs 6.05）。
  新增 `ColorDisabled` 取三级抬档**之前**的旧值，禁用态外观一字未变。
- **「主色墨」与「主色」是两件事**：`ColorPrimary`（深 `#3B82F6` / 浅 `#2563EB`）是**填充色**——它的设计目标是
  让白字落在上面达标（实心按钮 5.17）。**拿它当文字墨色会不达 AA**：深色底 4.67~5.00、浅色底 4.39~4.72，
  在选中行的半透明主色底上更是只有 4.11/4.00（默认蓝色）。文字的「主色强调」一律走 `ColorOnPrimaryContainer`
  （深 `#60A5FA` / 浅 `#1E40AF`；6 强调色 × 2 板 × 3 种底上最小 5.50，且恒定比弱化灰更醒目）。
  **图标 / 边框 / 滑块手柄 / 光标继续用 `ColorPrimary`**——它们按 WCAG 1.4.11 只要 3:1。
  这条由源码扫描闸门 `TestTextInkNeverUsesFillColor` 守（判定口径与覆盖边界写在该测试注释里）。
  该分工不是新发明：`settings/view.go:802`（选中项 `titleCol`）与各处 `Indicator.HoverColor` 早就是这么写的。

### 3.23 弹层的「点外面收起」命中区会被容器裁剪：dismiss 必须和弹层同批次 `op.Defer`

实机报回（2026-09-24，SQL Server 实时跟踪页）：实例下拉展开后把鼠标移出选择框、点界面别处，
下拉**不收起**；只有点在工具栏那一条带子里才收。Oracle 跟踪同构。根因不在跟踪模块，而在
`components.SelectBox`——所有住在 `Band` / `Card` 里的下拉都中这条，只是数它两处最显眼。

- **命中区是按重放时那道裁剪量出来的**。`Band` / `Card` / `RoundedBordered`
  （`internal/ui/components/background.go:46-56`、`:74-88`）都是同一个形状：先把内容
  `op.Record` 进宏，再 `clip.Rect{Max: dims.Size}.Push` 之后重放。`Router.collect` 把
  `TypeClip` 交给 `pointerCollector.clip` → `pushArea(kind, op.Bounds)`
  （`third_party/gioui/io/input/router.go:788-791`），而 `hit()` 沿 `a.parent` 链逐层求交
  （`pointer.go:583-597`）。于是 `layoutDropdownOverlay` 里那次 `event.Op(&dismissTag)` 只剩
  工具栏那 44dp 高的一条——`mssql_profiler/view.go:395-399` 把整行包进了
  `Band(gtx, theme.ToolbarHeight, …)`。带子以下的按下**根本不产生 Press**，不是「产生了没处理」。
- **弹层自己是画得出去、也点得着的**：它走 `op.Defer`（`select_box.go:491-500`）。defer 的宏在帧末
  执行，`op.Defer` 只保存变换栈、其余状态清零（`third_party/gioui/op/op.go:117-139`），因此逃过了
  那道录制宏之外的裁剪。**光把矩形铺大没用**：铺到 ±1e6 照样被求交回 44dp。这是本笔的第一次误判，
  探针实测（读同一 tag 的事件流）看到的正是 `Leave pos=(548,50)`——局部坐标已经出了带子。
- **收起区要 defer，但必须是单独一次、且排在弹层之前**。defer 的宏靠 `TypeLoad` 把命中链起点重置回
  根区域（`router.go:782-786` + `pointer.go:145-152`）：同一次宏里后登记的节点是前一个的**后代**，
  按下会从后代一路跳回祖先，于是点行、点卡片都会顺手收起。`op.Defer` 先进先出，dismiss 单独一次
  宏登记在前＝更下层，弹层登记在后＝更上层（`select_box.go:476-478`）。
- **挡回来的那一块**：卡片上下 4dp 内衬与圆角缺口不落在任何行上，按下会越过收起区一路落到根区域，
  表现为「点下拉自己的边也把它收了」。所以 `layoutDropdown` 在 `Card` 之前铺一块**不透传**的
  `cardTag` 命中区（`select_box.go:346-356`，只登记不读事件），与列筛选面板
  `layoutFilterPanel` 的 `cardTag`（`datagrid_filter.go:406-413`）同一手法。
- **同一条裁剪还吃掉了弹层下半部的行命中区**：落在带子以下的那些行画得出、点不动。用户没报这一条，
  因为要弹层垂进正文区才看得见，而跟踪页两个选项就足够垂出去。
- **闸门**：`select_box_dismiss_test.go` 5 条。夹具必须复刻「工具栏 Band + 下面正文区」——裸 Flex
  复现不出来（本笔第一次就用了裸夹具，三条收起用例全绿，据此一度判错方向）。按钮要挪到弹层覆盖范围
  以外（夹具里前置 400dp 空档），否则「点弹层外的空白」和「点按钮」会撞成同一个落点。两条负对照：
  把 dismiss 改回不 defer ⇒ 带子以下那两条红；注释掉 `cardTag` ⇒ 内衬那条红。

---

## 四、工程目录与文件说明

```
db_ops_studio_ui/
├── bin/
│   ├── DbOpsStudio.exe        # x64 GUI 产物
│   └── DbOpsStudio-x86.exe    # x86 GUI 产物
├── cmd/studio/main.go         # 程序入口、Gio 窗口循环、窗口动作
├── internal/
│   ├── config/
│   │   ├── cipher.go          # AES-256-GCM 加解密、主密钥管理
│   │   ├── paths.go           # %APPDATA%\DBOpsStudio2026 路径
│   │   ├── profile.go         # 连接 Profile 数据模型与加密存储
│   │   ├── appsettings.go     # 非敏感应用偏好（主题、编辑器、SSH 下载路径、查询行数上限）持久化
│   │   ├── dsn.go             # PostgreSQL 连接串（URL 形式，转义交给 net/url；见 6.12）
│   │   └── cipher_test.go
│   ├── diagnostics/
│   │   ├── oracle_log.go      # Oracle 跟踪独立诊断日志
│   │   └── mssql_log.go       # SQL Server 跟踪独立诊断日志
│   ├── db/history.go          # SQLite 历史记录引擎（schema 已定义）
│   ├── modules/
│   │   ├── mssql_profiler/    # XEvents 配置、无锁 RingBuffer、死锁解析、视图
│   │   ├── oracle_profiler/   # V$SESSION 轮询、阻塞树、10046/Kill、视图
│   │   ├── sql_query/         # 独占连接执行器、Schema 树、查询视图
│   │   │   ├── postgres.go    # PostgreSQL 方言：对象树查询、search_path 作用域、源码查看（见 6.12）
│   │   │   ├── exec_procedure.go       # 存储过程形参目录、三方言脚本生成与执行、OUT 回读（不含 Gio）
│   │   │   └── exec_procedure_view.go  # 执行存储过程弹窗排版（见 6.3.5）
│   │   ├── api_client/        # REST 请求构建、变量、认证、httptrace、响应与会话历史
│   │   ├── ssh_terminal/      # 字符网格缓冲区、SFTP 引擎、终端视图、多会话页签工作区
│   │   │   ├── sftp_engine.go
│   │   │   ├── local_folder_windows.go
│   │   │   └── local_folder_stub.go
│   │   └── settings/          # 设置中心（已完整实现 CRUD）
│   └── ui/
│       ├── components/        # 通用组件库（background.go 布局原语、heat_cell.go 热力条）
│       ├── icons/             # Lucide 矢量图标
│       ├── layout/            # 主窗口壳、导航路由、模块视图接口
│       └── theme/             # palette.go 双主题色板、colors.go 当前主题别名、
│                              # size.go 密度令牌、accent.go/preferences.go/theme.go
├── internal/version/version.go # 交付版本号（SemVer，唯一的一处，见 8.4）
├── cmd/themecheck/            # 深/浅主题离屏像素校验 + 8 模块截图工具（UI 回归闸门）
├── doc/
│   ├── DEVELOPMENT.md         # 本文档
│   ├── AGENT.md               # 开发规范
│   ├── prototype_exec_procedure.html   # 「执行存储过程」弹窗视觉稿
│   └── db_ops_studio_complete_suite.html  # 一比一复刻原型（视觉唯一来源）
├── build.ps1                  # Windows 构建脚本（x64 + x86）
├── build.sh                   # Linux 交叉编译脚本（x64 + x86）
├── go.mod                     # go 1.20 + Gio v0.6.0
└── go.sum
```

---

## 五、总体进度

| Phase | 内容 | 状态 |
|---|---|---|
| Phase 1 | 工程目录、go.mod、构建脚本 | ✅ 完成 |
| Phase 2 | AppData 路径、AES-256-GCM、Profile 加密存储 | ✅ 完成并有单测 |
| Phase 3 | Gio D3D11 窗口、MD3 色板、Lucide 图标、64px 导航 | ✅ 完成（色板/导航已在 Phase 6 全量替换） |
| Phase 4 | 6 大模块 UI 对标 `index.html` | ✅ 完成（MD3 版，已由 Phase 6 覆盖） |
| Phase 4 | 设置中心真实业务逻辑 | ✅ 已完成 |
| Phase 4 | 其他模块真实会话联调 | ⏳ MSSQL/Oracle/SSH 核心链路已实现，待真实环境完整联调；API 核心请求链路已完成 |
| Phase 4 | API 调试器核心功能 | ✅ 多 Tab、Params/Headers/Body/Auth、变量、发送/停止、响应分析、会话历史 |
| Phase 4 | 主题切换与全局外观设置 | ✅ 深色/浅色运行时切换、偏好持久化、组件语义色同步 |
| Phase 4 | SQL 查询编辑器增强 | ✅ 格式化、JSON 美化、补全、真彩语法高亮、结果网格交互 |
| Phase 4 | SSH 终端与 SFTP 核心实现 | ✅ VT/xterm、输入/复制/粘贴、SFTP 导航与传输、测试回显服务器 |
| Phase 4 | 启动与窗口兼容性诊断 | ✅ 首帧/GPU/窗口状态日志、Win7 白屏缓解、最大化工作区修正 |
| Phase 5 | Go 1.20 + `CGO_ENABLED=0` x64/x86 静态编译 | ✅ 编译验证通过 |
| Phase 5 | Windows 7 裸机运行测试 | ⏳ 待实体机/虚拟机执行 |
| Phase 6 | 建立 UI 重构副本，冻结发布基线 | ✅ 完成，见第〇节 |
| Phase 6 | Dark Ops / Slate Pro 双主题 token 落地（色板 + 密度 + 字号） | ✅ 完成，泛紫/MD3 底色清零 |
| Phase 6 | 布局原语 `Band`/`VCenterLeft`/`FillRect` + DataGrid 行内热力条 | ✅ 完成 |
| Phase 6 | 原型 9 个分区中的 8 个 1:1 换肤（MSSQL/Oracle 跟踪、查询、API、SSH、格式化、凭据设置、全局设置），首页沿用同一视觉语言 | ✅ 已完成，业务逻辑零改动 |
| Phase 6 | `cmd/themecheck` 像素断言与模块截图（当前计数只以 8.3 为准，别在本表抄数） | ✅ 全部 PASS |
| Phase 6 | SQL 结果集列宽自适应（测量 + 上下限 + 省略号 + 拖动钉死） | ✅ 已完成，业务逻辑零改动 |
| Phase 6 | DataGrid 列排序（三态、置换表不改 `Rows`） | ✅ 已完成，业务逻辑零改动。同批实现过的结果集分页条已于同日按决定撤掉（见 3.20） |
| Phase 6 | MSSQL 跟踪筛选行窄窗口折行（`NaturalWidths` + `PackRows`，见 3.14） | ✅ 已完成，业务逻辑零改动 |
| Phase 6 | 动作控件点击后键盘焦点归还原持有者（focus home，见 3.13） | ✅ 已完成，业务逻辑零改动 |
| Phase 6 | 自适应列宽内容指纹改逐字节混合（补等长替换漏测，见 3.7） | ✅ 已完成 |
| Phase 6 | 排序箭头预留进自适应列宽（点表头不再把列名挤成省略号，见 3.7） | ✅ 已完成，业务逻辑零改动 |
| Phase 6 | 结果集选中格并入 `OptionVisual` 选中档（选中色跟随强调色，见 3.5.1/3.7） | ✅ 已完成，业务逻辑零改动 |
| Phase 6 | 查询结果集默认行数上限（设置中心「数据库与查询」，读取阶段熔断，见 3.19） | ✅ 已完成。**按用户当日要求新增的产品能力**，不在 1:1 原型里，且改动了结果集读取路径（不是纯换肤） |
| Phase 6 | 「执行存储过程」图形弹窗（元数据形参表 + 三方言 OUT 回读 + 脚本预览，见 6.3.5） | ✅ 已完成，MSSQL 一档已于 09-23 用 `DBOPS_LIVE` 实机闸门跑绿并修掉两处静默缺陷；MySQL/Oracle 两档闸门已就位、缺凭据与监听未跑（见 10.1/10.3）。**按用户当日要求新增的产品能力**，不在 1:1 原型里，且新增了一条对数据库的 SQL 执行路径（不是纯换肤），回补基线需另行授权 |
| Phase 6 | 弹窗动作区按钮配对（取消/关闭 `IconX` ＋ 确认 `IconCheck`，动词只留标题，见 3.10.3） | ✅ 全部 6 个弹窗已统一，源码闸门 `dialog_button_gate_test.go`；业务逻辑零改动 |
| Phase 6 | SSH 终端多会话标签页（一页一台主机，页签切换/关闭，见 6.5） | ✅ 已完成。**按用户当日要求新增的产品能力**，不在 1:1 原型里：原来整个模块只有一条会话，切换主机即断开重连。现在是外壳换 `Workspace` + 每页一个完整 `View`，SSH 引擎与 SFTP 协议层零改动，回补基线需另行授权 |
| Phase 6 | SFTP 面板重排 + 多选 / 排序 / 过滤 / 批量传输（见 6.5.4） | ✅ 已完成。**按用户当日要求新增的产品能力**，不在 1:1 原型里：动作栏移到列表下方，并补齐 Ctrl/Shift 多选与全选、可点列头排序、按名过滤、可点面包屑、目录递归上传、远端同名避让、递归删除与批量传输条。SSH 引擎与终端侧零改动，回补基线需另行授权 |
| Phase 6 | 终端本地着色：提示符 + 报错 / 告警 / 成功关键字（设置项「本地着色」，见 6.5.5） | ✅ 已完成。**按用户当日要求新增的产品能力**，不在 1:1 原型里：远端没发色的输出（Debian 默认 `PS1`、登录横幅、`apt`/`systemctl` 的纯文本）由本机补色，远端自带 ANSI 永远优先，深色/浅色终端各自跟 6.5.3 的档位。终端网格与 SSH 引擎零改动（着色只在读取路径上切 run），回补基线需另行授权 |
| Phase 6 | 首页按原型 `view-bench` 重建为**四带工作台**（四带 + 只读快照 + 跨模块装配，见 6.8 第 1-6 小节） | ✅ 已完成（`1.6.0+ui`）。**按用户当日要求新增的产品能力**，不在 1:1 换肤范围内：数字只画真拿得到的、无源处显示「未采集 · 原因」；阻塞链只读 + 跳转不给 KILL；审计流走内存版本次会话。顺带修掉 `oracle_profiler/blocker.go` 一处按 `Key()`（含 Serial）构链的既有缺陷——这是本轮唯一碰到业务代码的地方 |
| Phase 6 | 工作台七项实机验收里「代码能自己答」的那一半收进闸门（见 6.8 末段、收窄后的 10.3 末条） | ✅ 已完成（`1.7.0+ui`）。含一处**静默缺陷**修复：卡片动作的 `OnClick` 闭包烘焙了资产名，改名后送到不存在的目标；另把夹具的按下/抬起改成两次 `Queue`（同一次排队会让目标卡在 `pressed=true`，是夹具失真不是产品缺陷） |
| Phase 6 | 实机报回的第一条：「纳管态势，4 个卡片高度不一致」（见 6.8 末段第三批） | ✅ 已完成（`1.7.1+ui`）。纯样式修复：「未采集」那一档（11sp）撑进大数字档（20sp）同一格行高，四张卡上下沿各成一条直线；布局层与像素层各一道闸门，两道都做过负对照。业务逻辑、`go.mod` 与 vendored 代码零改动 |
| Phase 6 | 网格「单元格悬停档」与「逻辑读热力条」（方案与落地见 6.9，规范见 3.5.1/3.7） | ✅ 已完成（`1.8.0+ui`）。悬停档**不需要新状态也不需要新命中区**：读每格自带那只 `gesture.Click` 已有的 `Hovered()`，档位判定抽成 `cellPaint` 纯函数；逻辑读的告警档复用产品自己的 `ReadsThreshold` 默认值 5000，不新发明数字。**偏离原型一处**（原型把逻辑读画成紫色裸文本，过板后按③采纳）。新增 9 条单测 + 16 条像素断言，四道闸门做过负对照。业务逻辑、`go.mod` 与 vendored `widget`/`gesture` 代码零改动 |
| Phase 6 | DataGrid **列筛选**：表头右键弹面板、输入即生效（方案与落地见 6.10，规范见 3.7） | ✅ 已完成（`1.9.0+ui`）。**原型里没有任何表头筛选 UI**，属按用户当日要求新增的产品能力：筛选只收窄视图、不改写 `Rows`（复用排序那层置换），导出口径不变，`database/sql`、`executor.go` 与任何 channel 一行未动。首批五张表的数据列显式开 `Column.Filterable`，`#` 序号列不开。新增 25 条单测（12 纯函数 + 13 交互）与 9 项像素断言，七处「改坏即红」的负对照逐条做过，其中三处是闸门当场抓出的真缺陷（见 6.10 第 8 小节）。`go.mod` 与 vendored `widget`/`gesture`/`list` 代码零改动，回补基线需另行授权 |
| Phase 6 | SQL 查询接入 **PostgreSQL V1**（连接 / 对象树 / 执行 / 补全 / 源码查看，方案与落地见 6.12、6.12.6） | ✅ 已完成（`1.10.0+ui`）。**按用户当日要求新增的产品能力**，不在 1:1 原型里。本轮是副本 Phase 6 以来**第一次动 `go.mod`/`go.sum`**（新增纯 Go 驱动 `lib/pq v1.10.9`；`h1:` 无法离线对公共校验树，见 6.12.6 末段），vendored `gioui` 一行未动。对象树按 Oracle 形状（连接即定库）、scope 用 `SET search_path`，`CALL`/OUT 回读明确留给 V2（右键菜单按白名单不给入口）。**实机记为未验**：`DBOPS_LIVE=postgresql` 闸门就位但本机无 PG 资产、不猜凭据（见 10.3）。回补基线需另行授权 | *(但本行末的「源码查看」在界面上要到 `1.10.2+ui` 才真的可用 —— 1.10.0 只落了 SQL 生成器，没接进动作层，见 6.12.8)*
| Phase 6 | 结果网格**选中格失焦即清除**（取证、方案与被拆掉的闩见 6.11） | ✅ 已完成（`1.10.0+ui`）。纯 UI 状态收尾：`DataGrid` 每帧末自查键盘焦点，不持焦即清 `selectedRow/Col/WholeRow`；新增 4 条跨帧交互闸门，负对照逐条做过，**像素断言条数不变**。原方案的「单帧 latch」在实测中证伪并删除。业务逻辑、`go.mod` 与 vendored `widget`/`gesture` 零改动 |
| Phase 6 | PostgreSQL 落地之后逐行 review 补的两处静默缺陷（`LIKE` 通配误杀 + 重载 DDL 不稳定，见 6.12.7） | ✅ 已完成（`1.10.1+ui`）。两处都**不报错**：A 让合法用户 Schema 从对象树里凭空消失，B 让同一个函数节点两次给出不同的 DDL。`postgres.go` 与它的闸门同一笔改，新增 1 条**语义**闸门（把 WHERE 按 PG 的 LIKE 规则跑一遍，与 `isPostgresSystemSchema` 逐名对照），负对照逐条翻红。纯修错 ⇒ 按 8.4 走 PATCH，`go.mod`、vendored `gioui`、业务逻辑零改动 |
| Phase 6 | 修「PG 右键『查看源码』点了只报不支持的数据库类型」+ 右键菜单按**动作×方言支持面**收口（断链与死代码，见 6.12.8） | ✅ 已完成（`1.10.2+ui`）。根因：1.10.0 把 PG 的源码查询只接进 `schemaMenuSQL`，而那条分支自 #46 起已不可达 ⇒ **生成器有闸门、实机闸门也直接调生成器，动作层 `loadSchemaSource` 零测试**，「SQL 长什么样」验了两遍、「谁去发它」一遍没验。补 `case config.ProfilePostgres`（落单列 `sql.Row` 那一支）、删不可达的 `schemaMenuSQL`/`schemaNodeObjectName`/`handleSchemaMenuAction` 末段、实机闸门第 5 步改走 `loadSchemaSource`。闸门 22 → 24 条，两条负对照都翻红（一条红在原话 `不支持的数据库类型 "postgresql"`，一条红在 PG 表菜单多出两项）。顺带按 6.3.5 的口径把 PG 的「重命名」「导出表结构」从菜单里藏掉 —— 这两项能力本身没做（仍在 V3） |
| Phase 6 | 修「编辑数据库连接的框子，文本没显示全 ＋ 数据残留」（IME 预编辑串画到框外，见 §10.3 新增那条与第十一节 09-24 同日行） | ✅ 代码已完成（`1.10.3+ui`）、**实机未验**。根因两条都在 vendored 驱动：`ImmSetCompositionWindow` 的锚点 Gio 传的是光标**底边**（28dp 定高框里整串必然落到框外），且这个位置只在 `WM_IME_STARTCOMPOSITION` 设一次（微软拼音一次会话内不再重发 ⇒ 正文一增长就不跟着光标走）。改法是两个锚点分开定（组合窗→光标顶边、候选窗→光标底边）并在每次 `WM_IME_COMPOSITION` 重算。业务代码零改动；九项闸门全绿，但**驱动代码进不了进程内闸门**，这条只能真机验收 |
| Phase 6 | 修「pgsql 测试连接报错：`pq: SSL is not enabled on the server`」（缺省 sslmode 与够不着的出口，见 6.12.9） | ✅ 已完成并**实机跑通**（`1.11.0+ui`）。根因不是配置错：`lib/pq` 不写 `sslmode` 时按 `require` 处理，而它在 `ssl = off` 的服务端上**直接失败而不是降级**，且驱动**没有 `prefer` 这一档**。老注释指的出口（在资产 `Options` 里设 `sslmode=disable`）全仓没有界面写得出。改法：连接串**永远显式写出** `sslmode`、缺省 `disable`（与其余三家驱动「服务端不配合也照连」同口径），并在设置中心给 PG 一格「连接加密 (sslmode)」让现场自己选。闸门 `engine_test.go` 5 → 8 条、`dsn_test.go` 换掉那条期望；实机侧新增 `pg_stat_ssl` 对齐 ＋ **翻档负对照**（本机翻成 `require` 就复现用户那句原话）。**默认不加密是否需要合规口径翻面，是一条待拍项**，见 6.12.9 |
| Phase 6 | 连接编辑框的**「SSL 分区」**（勾选 → 三档 → 证书路径，四家驱动能力对照与四条拍板见 6.13） | ✅ 已完成（`1.12.0+ui`）。按用户「维持 A，增加 ssl 按钮，勾选之后填写 SSL 相关功能，可以参考 navcat」＋ 6.13.7 的 B/C/D 落地：**只做 PG ＋ MSSQL**（两家证书都由驱动自己读文件），MySQL 待进程级注册表规则、Oracle 待 wallet 各留一刀。勾选即三档（`require`/`verify-ca`/`verify-full`，缺省 `require`），取消勾选 PG 写 `sslmode=disable`、MSSQL **一个键都不写**（两家缺省语义不等价），已填路径留着不下发（来回切不丢工作）；路径不存在**照样保存**，驱动错误原样进状态行。闸门净增 14 条，其中 `settings/ssl_click_test.go`（新，跨帧点击）与 `settings/dsn_driver_test.go`（新，把串交给驱动本体）在本轮**找出两个真缺陷**：换引擎不复位 SSL 分区 ⇒ 勾过的 PG 拨到 MSSQL 会替对方显式写出加密档；而那个值原本写成 `required`，**根本不在 go-mssqldb 的取值表里**，等于勾上后每条 MSSQL 连接都以 `invalid encrypt 'required'` 连不上（改 `mandatory`，旧值仍读成已勾选并在保存时改写对）；另修掉一处恒绿（证书参数的缺席断言写在 `pq.ParseURL` 反解结果上，而它把空值参数整个丢掉）。`go.mod`、vendored `gioui`、业务逻辑零改动。**实机边界**：本机 PG `ssl = off`，三档非 disable 全部被驱动拒绝 ⇒ **PG 的 TLS 成功路径与三份证书文件读取未验**；**MSSQL 侧本机有 SQL Server 2019 实例，实机 A/B 已闭合**（未勾选 `encrypt_option=FALSE`、勾上 `TRUE`，含一次真握手），此前记的「本机无可连实例」是错的（见 10.3） |
| Phase 6 | PostgreSQL 对象树补**「数据库」层**（Navicat 同形：一条连接点开自己挑库），页签作用域拆成「库 ＋ Schema」两格，见 6.14 | ✅ 已完成（`1.13.0+ui`）。缘起是用户并排对比后问「为什么查看表的名字和 navicat 不一样」，第一版答复（不是同一个库）被顶回，实查结论是**同一台实例、不同数据库**：树只有四层，资产里填哪个库就只看得见那个库。补 `连接 → 数据库 → Schema → 分类 → 对象`，跨库按库拨号（热池只服务资产自己那个库，其余开一条用完就关，避免 12 库 × 4 连接的常驻后端撞上 <500MB 那条线）。**两处静默缺陷是负对照抓出来的、不是 review 看出来的**：① `schemaActionTarget` 沿用 Oracle 的 `if node.Schema != ""` 判断，对新的库节点会把**库名送进 `search_path`**（PG 认不出的项不报错、不提示，之后非限定名统统查不到），改走 `postgresNodeSchema` 的 database 硬闸；② 补层之后工具栏的 `opts[0]` 兜底含义变了（现在是「树里第一个展开出来的库」），新页签会静默绑到一个看不见的库上，改为 PG 先取资产里填的那个。闸门：离线新增 7 条（`scope_split_test.go`）＋ `postgres_test.go` 4 条盯节点形状，实机新增 1 条 `TestLivePostgresCrossDatabaseTree`，服务端 `current_database()` 对齐 ＋ **对照组**（同一节点只把连接换回本库 ⇒ 读不到定义，证明「库」那一格真的进了查询）＋ 端到端非限定名解析。其余三家**行为一字不变**（`resolveExecTarget` 的表驱动逐条复现 MSSQL 的 `USE`、MySQL 的拨库、Oracle 的 service/SID 空白）。**未验**：跨库读**视图**源码（本机 12 个可连库的非系统视图与存储过程数量为 0，样本为空不算通过）；PG 的 `page.Schema` 现在**界面上没有指示器**（工具栏只列库），要不要补第二格下拉留给用户拍板，见 6.14.3 |
| Phase 6 | 修两处跟踪页的**「导出」下拉**：SQL 跟踪展开后点别处不收起、划过条目是一片灰；Ora 跟踪点开根本没有下拉（见 6.6.1） | ✅ 已完成（`1.13.1+ui`）。三条症状、**两个互不相同的根因**：①② 出在 MSSQL 那份手写弹层——收起区那句 `event.Op` 没铺矩形，命中区继承工具栏 `Band` 重放时那道 `clip.Rect{Max: 带子尺寸}`，被求成交成 44dp 一条，所以带子以下点不动（当时记成「零面积命中点」，**2026-09-25 由 §6.6.3 对照 B 证伪并改**；同一道 `Band` 裁剪是 6.10 那轮修 `SelectBox` 时踩过的，当时只修了下拉框没扫这一族），而整块弹层又套在 `pointer.PassOp` 里；高亮取的是 `OptionVisual` 的悬停档 `ColorHoverControl`，浅色彩色板里它与卡片描边同值、与卡片底只差 6 个通道 ⇒ 读起来就是「一片灰」。③ 出在 Oracle 那份——连 `op.Defer` 都没有，整块弹层被 `clip.Rect{Max: 带子尺寸}` 裁成 44dp 里的一条，画不出来也就点不着。**改法是收成一处**：新增 `components.ActionMenu`（一按钮开一列命令，与 `SelectBox` 的区别是它没有「当前值」），两页各删自己那份实现接上去；命令菜单没有当前值要区分，指针停住那一行直接取**选中档**（主题色系容器，两套色板都过对比度闸门），`OptionVisual` 全局口径一字未动。闸门净增 12 条（组件层 8 ＋ 两页各 2），负对照 8 条逐条翻红，见 6.6.1。**同一根因还剩一处没动**：MSSQL 的「高级筛选」面板用同一套没铺矩形的裸 `event.Op`，因此同样点外面不收起 —— 它可靠「取消/应用」按钮关，且用户这次只点名了导出，留作待拍项 ⇒ **`1.14.1+ui` 已落地，见 6.6.3** |
| Phase 6 | SQL 跟踪工具栏那格**预填主机名的文本框换成「本机」勾选框**（默认勾上＝只看本机、去掉＝查全部主机，见 6.6.2） | ✅ 已完成（`1.14.0+ui`）。那一格读起来像信息、实际是一条**从不显示的默认过滤**：`HostInput` 在 `NewView` 里被 `os.Hostname()` 预填，进页面第一眼的列表已经按本机名**子串**裁过一轮。换成与 Oracle 页同形的 `material.CheckBox`（`ColorOnSurfaceVariant` + `FontSmall`）。三条口径写进代码并各自钉住：① **无 `client_hostname` 的事件必须放行**——`xml_deadlock_report` 在会话 DDL 里没带 ACTION 子句，筛掉它就让「死锁/阻塞」芯片永远查不出东西且不报错；② `os.Hostname()` 失败⇒这一档不启用，不能把整张列表判成空；③ 勾「本机」又手填主机名时**手填那格赢**，两档同时生效是一条必空的合取。匹配口径同时从子串换成**取主机主体相等**（FQDN 与短名同机、撞前缀的别机不混进来）。净增 4 条闸门 / 14 个采样点，六处负对照逐条翻红。**没顺手统一**：Oracle 页的同名控件默认**未勾选**且字号是非 token 的 `Sp(10.5)`，本轮只点名 SQL 跟踪，留作待拍（见 10.3） |
| Phase 6 | 修 SQL 跟踪「高级筛选」面板的**三条症状**：面板不在按钮下方、移出后点别处不收起、只有点模糊搜索才收起（见 6.6.3，即 6.6.1 末段那条待拍项） | ✅ 已完成（`1.14.1+ui`）。**根因与 6.6.1 那三条不是同一个**：收起区此前继承的是工具栏带子那层裁剪（`Band` 重放时套 `clip.Rect{Max: 带子尺寸}`），所以「带子里点得动、带子以下点不动」——用户那句「只有点击模糊搜索才会消失」正是这个形状；水平位置则把「高级筛选」**左边**那几段的宽度算进了锚点（9dp 内衬在按钮左沿之外），面板被推到窗口右沿、盖住「导出」那一列。**改法**：复用 6.6.1 抽出的 `components.DismissArea`（整窗 −1e6~1e6 透传矩形，与弹层分两次 `op.Defer`）＋ 卡片自己一块**排在内容之前**的不透传命中区（内衬与圆角缺口不该收起面板）＋ 锚点只加按钮右边那几段，`advancedPanelX` 再按内容区右沿夹取。**闸门净增 9 条**（`advanced_panel_test.go`，此前那一屏只测过纯函数 `advancedPanelX`，点击链一条没有），七处负对照逐条落点见 6.6.3。**两条取证值得记**：负对照「删掉卡片命中区」第一次写出来是**恒绿**的——`Router.collect` 会给任何 tag 建处理态，用死 tag 冒充控件挡不住下面，必须换成 `pointer.PassOp` 才算真拆；以及这份 vendored Gio 的 `Constraints.Constrain` **没有**「`Max==0` 视作无界」那道判断，把高度写成 0 会把卡片夹成零高、连里面每一格的命中区一起没了。MSSQL 那一页的三处弹层（下拉／导出菜单／高级筛选）至此**都在同一条不变量上**；Oracle 页没有对应面板，不涉及 |
| Phase 6 | SQL 跟踪筛选行最右那颗**目标库下拉**接上真条件（见 6.6.4） | ✅ 已完成（`1.15.0+ui`）。报回的原话是「全库事件是什么功能，下拉只有一个，根据下拉的筛选增加下条件」——查清是**这颗控件从原型阶段起就改不动结果**：`NewView` 把候选写死成一项「全库事件」，而那串字面量恰好就是旧 `filter.go:103` 里「不按库筛」的哨兵，于是**唯一可选项等于「不筛选」**，选它和不选它完全一样；哨兵在两处各写一遍字面量也是它一直没接上的由来。**改法**四条：哨兵常量化并改名「全部数据库」（用户看到它第一句是问「这是什么功能」，旧名既不指库也不指事件类型）；候选取自留存事件（`databaseOptions`，第 0 项恒为哨兵、大小写去重保留首次拼写、空库名不入列、码位序定序），**刻意不查 `sys.databases`**——要凭据、多一条查询，而现场实例几百个库会把要选的那几个埋掉；重建**按名字**恢复选中（按下标会让新库插到前面时悄悄换掉条件），只在 `rowsDirty` 时跑且排在 `Layout` 的 filter 比较之前（`rowsDirty` 由 `refreshRows` 清掉，放它之后就再也进不来）；库名与主机名的不可见字符清理合成一份 `stripInvisible`（少裁一边就是「选了下拉里那一行、列表却空掉」）。**两条刻意保留的不对称**：这一档不豁免无库字段的事件（与 §6.6.2 的「本机」相反，那格是默认值、这格是显式收窄），下拉与高级筛选的库名子串走**合取**。净增 8 条闸门（`target_db_test.go`，含真点开下拉、真点弹层那一行的完整点击链），七处负对照逐条翻红，其中 N6「哨兵当成真库名」正是报回的那个形状、N7 红得比预想更早（重建整个不再跑）。Oracle 页没有这颗控件，全仓库再无第二处「单项且哨兵自指」的下拉 |
| Phase 6 | 修**勾选框点完那一圈「取消不掉」的背景**（用户口径「程序里所有的按钮」，见 6.6.5／6.6.5-b） | ✅ 已完成（第一轮 `1.15.1+ui`，用户当场二次报回「还是没去掉」⇒ 第二轮 `1.15.2+ui`）。报回原话是「取消勾选之后背景多一圈背景，再就取消不掉背景了」——查清那一圈**不是勾选框的状态，而是一笔没人收回的焦点**：vendored material 把「持焦」与「悬停」当同一件事画（`checkbox.go:38` 的 `Hovered() \|\| gtx.Focused(...)`，开关同形），而 `widget.Clickable` 在鼠标按下时执行 `key.FocusCmd` 把焦点抢到自己身上（`button.go:157-160`，只在 `Source == pointer.Mouse` 时），于是 `checkable.go:43-57` 那颗直径 34px 的 27% 蒙色椭圆一直点亮到用户点界面别处为止；**它不挂在 `Value` 上**，所以「再点一下取消勾选」消不掉它，截图里那格是未勾选态却照样带圈。**第一轮改法**：新增 `components.CheckBox`／`components.Switch`，在被包控件排完版后、本帧被指针按住（`b.Pressed()`）时调用 §3.13 既有的 `releaseClickFocus` 把焦点还给最近持焦的输入框；全仓库 9 处裸调用点（8 勾选框＋1 开关）一起收口，**不动 vendored Gio**（删那次 `FocusCmd` 会让对象树双击闸门翻红，09-21 实测过）。**闸门选在 `Pressed()` 而不是「值翻转」**是第一轮唯一有分岔的选择：键盘那条路只置 `pressedKey`、不碰 `gesture.Click.pressed`，按「翻转就归还」写会顺手废掉键盘激活与它唯一的焦点指示（负对照 N2 就是它）。净增 4 条闸门（含一条走全仓库源码的**绕过即红**扫描，它钉住「所有的」这两个字）＋ 2 处像素断言，`themecheck` 93→**97 项 PASS / 21 图**。四组负对照逐条翻红，落点见 6.6.5。**第二轮为什么还要再来一次**：那个 `hovered` 是「悬停**或**持焦」合成后的**一个** bool，落笔只看它——归还焦点只关掉了一半，指针还压在框上时圈照旧画（而「刚点完」正是指针必然还在的一刻）；开关另有一种与焦点无关的圈（`switch.go:70-82` 按 `History()` 补的按下墨盘，记录满一秒才剪，设置页无自绘循环 ⇒ 一直留在最后一帧）。判据与落笔都在**非导出**的 `checkable.layout` 里，外面关不掉，于是 `components/checkbox.go` 从「包一层 material」改成**照抄 material 的几何与配色、只撤掉那几行落笔**（34dp 命中盒与开关的回报尺寸原样保留，9 处调用点一像素不挪）。净增 2 条真视图闸门＋ 4 项像素断言（每模式 `:drawn` 正对照加三条 `ring-hover`/`ring-focus`/`ring-uncheck`），`themecheck` **101 项 PASS / 0 FAIL / 21 图**；负对照 N5 把三行落笔抄回去，两条 `ring-*` 立刻在暗/亮各红一次而 `ring-uncheck` 照旧绿。代价写明白：**勾选框与开关从此没有悬停反馈**（那一圈就是 material 唯一的悬停档），要补得给悬停单开一档。基线同源（6 处裸调用点、无封装，那一圈含悬停档原样存在），**回补需另行授权** |
| Phase 6 | 修「编辑数据库连接里，文本框内的英文下半部被挡住了」（定高输入框纵向内缩吃掉拉丁降部，机制与闸门见 3.10.4） | ✅ 已完成（`1.15.3+ui`）。**根因不在字体、也不在居中公式，而在调用方给编辑器的高度**：vendored `widget/editor.go` 先按 `clip.Rect{Max: visibleDims.Size}` 入栈裁剪、**再**套 `VerticalOffset`，而 `visibleDims.Size == Constraints.Constrain(内容高)` ⇒ **裁剪高就是传给编辑器的那条约束带**，`VerticalOffset` 向下平移还会从带底再吃掉等量像素。`components.TextField` 与 API 调试的 `layoutEditorBox` 此前都是 `Inset{Top:6, Bottom:6}`，28dp 的格被压成 16dp 的带；这套 UI 用 CJK 字族，12.5sp 拉丁墨水总高实测约 1.5em（1.45 缩放下 19px），`g/p/q/y` 的降部恰好落在那条线以下——**不是画歪，是被夹掉**。两处现在只留横向内缩（带高 == 整格高）。顺带订正一条容易走错路的性质：**`LineHeight` 从不移动字形**（首行基线恒在 `ceil(lineAscent)`，它只按 `(L-contentHeight)/2` 决定选区/光标那一格多高，还要 `SelectionLineHeight=true` 才生效），所以带高小于墨水时**没有任何 L 写法能救回像素**，不要为此加「行高下限」。闸门：`cmd/themecheck` 新增 9 项（7 档缩放 `field-ink` ＋ 2 条 `field-ink-ctl`），判据是**同一取样窗内**「真框里的墨迹行数 == 裸 `material.Editor` 参照的自然行数」，负对照走修复前的旧几何（1.00 档 11<14、1.45 档 17<19）；旧几何在 1.40/1.50/2.00 恰好装得下，那三档**不拿它当对照**（恒绿的负对照等于没断言）。**同批报回的第二句「下拉框的文本显示也是下半部分被裁切了」没有复现**：设置中心那几颗下拉全是 `NewSelectBox(options, "")`（无图标）走 `material.Body1` 标签路径，而**标签与编辑器受同一条不变量约束**（`widget.Label` 的裁剪同样是 `clip.Rect{Max: cs.Max}`，`label.go:73`），区别只在于**没人把收起态那一格的约束带压小**：实测格高 28～56px、墨水 12～23px，最紧的一档（1.45）下沿仍留 11px。探针逐缩放量下拉主框一律「完整」，用户自己那张截图里 "PostgreSQL (Pure Go / lib/pq)" 四行降部也完好。两处**已点名的残留风险**：① 展开态弹层**最后一行**在 `popupLimit` 夹高时常是半行（这是既有设计的断言，见 `select_box_popup_test.go`「7 行满 + 1 行半」，要改需拍板）；② 带图标的下拉（工具栏族，非设置页）走 `IconText` 那条重放宏的路径，本轮未量但同样不推裁剪。**同一族缺陷没有第四处藏身处**：`SingleLineEditor` 全仓库只有三个调用点（`textfield.go:62`、`api_client/view.go:1042`、`datagrid_filter.go:477`），前两个是本轮改的，第三个（列筛选面板）本来就只留横向内缩。**vendored `third_party/` 一字未改**；基线同源（那两处纵向内缩是基线就有的写法），**回补需另行授权** |
| Phase 6 | 原型独有功能（格式化输出面板、执行计划图、锁等待时间线） | ⏸ 按约定搁置，待产品确认 |
| Phase 6 | Win7 SP1 裸机视觉验收与回并基线 | ⏳ 未开始 |

---

## 六、已完成功能明细

### 6.1 主窗口与导航

- 无边框 D3D11 窗口。
- 40dp 自绘标题栏（`ColorSurfaceContainerLow` + 底边 1px `ColorOutlineVariant`）。
- 标题栏 Logo 与文字左对齐、垂直居中。
- 窗口最小化 / 最大化 / 还原 / 关闭。
- 标题栏拖动窗口。
- 52dp Navigation Rail，8 个入口（首页、SQL Server 跟踪、Oracle 跟踪、SQL 查询、API、SSH、格式化、底部设置），项间 6dp，激活态 40×40dp 圆角 `ColorPrimarySubtle` 底 + 30% 品牌描边。
- 导航点击处理已提前到 Shell 布局前，切换后激活背景立即更新。
- 底部状态栏随模块切换更新。
- 启动阶段写入 `%APPDATA%\DBOpsStudio2026\startup.log`（失败时回退到 `%TEMP%`），记录首帧、GPU 上下文、交换链刷新和窗口状态，便于 Win7 白屏/卡顿定位。
- 本地目录选择链路启动时即创建 `%APPDATA%\DBOpsStudio2026\picker.log`，每行包含进程号与构建标记，记录设置按钮、后台任务、选择器子进程、STA/COM 初始化、原生对话框和结果回填阶段；实际首选路径同时写入 `startup.log`，无权限时回退到 `%TEMP%`。
- 首帧 GPU 提交完成前保持原生 HWND 隐藏，首次绘制使用应用深色底色，避免 D3D 初始化阶段露出白屏；最大化时按 monitor work area 计算客户区，避免覆盖任务栏。
- 当前窗口切换不再使用逐帧修改原生窗口矩形的动画路径，以避免 D3D11 `ResizeBuffers` 高频重建造成闪烁；动画与 Win7 裸机表现仍列入待验证。

#### 2026-09-09：Windows 原生最大化 / 最小化 / 还原

- 自绘标题栏保留 `WS_CAPTION`、`WS_THICKFRAME` 和系统窗口按钮样式，仅通过 `WM_NCCALCSIZE` 移除可见系统边框，恢复 Windows 原生动画所需的窗口能力。
- 纯模式切换使用 `WM_SYSCOMMAND` 的 `SC_MAXIMIZE` / `SC_MINIMIZE` / `SC_RESTORE`，不再在还原前调用 `SetWindowPos` 改写过渡起始矩形。首次显示、显式尺寸设置、全屏和装饰变更仍走配置路径。
- 标题栏双击交给 `DefWindowProc`；最大化后最小化再恢复保持最大化状态；客户区计算读取原生 `WS_MAXIMIZE`，避免还原时使用上一帧状态。动画遵循 Windows 的系统设置，不添加强制动画或逐帧缩放窗口。
- 单元测试：`go test gioui.org/app -run 'TestCustomWindow|TestWindowMode' -count=1`。该依赖是本地独立模块，不包含在根模块 `go test ./...` 中，需单独运行。
- 实机烟测：设置 `DBOPS_WINDOW_TEST_EXE` 为待测程序的绝对路径，再运行 `go test ./cmd/studio -run '^TestNativeWindowTransitions$' -count=1 -v`。测试启动独立实例并隔离配置，覆盖标题栏按钮、任务栏恢复、标题栏双击和多次还原后的窗口/客户区尺寸，结束后关闭测试实例。未设置环境变量时跳过，不操作现有用户窗口。
- 旧产物在窗口样式断言处失败；使用本机 Go 1.20、`CGO_ENABLED=0` 和 `build.ps1` 生成的 x64 / x86 产物均通过上述状态与几何回归，测试机器的最小化/还原动画设置处于开启状态。`go test ./... gioui.org/app -count=1` 和项目 `go vet ./...` 通过；单独 `go vet gioui.org/app` 仍报告既有 Win32 回调的两处 `unsafe.Pointer` 转换和一处未命名字段的 `Margins` 字面量警告。动画观感、Windows 7 裸机和不同 DPI / 多显示器环境仍需人工验收。

### 6.2 设置中心（当前开发重点）

**数据分类**

- 数据库连接库：MSSQL / Oracle / MySQL（兼容 MariaDB）
- SSH 主机凭据
- API 环境变量
- 全局设置：应用级偏好（外观主题、编辑器、SSH 下载路径和查询默认行数上限）

**CRUD**

- 新建：根据当前 Tab 创建默认 Profile
- 编辑：点击左侧列表行，表单加载该 Profile
- 保存：校验并加密写入 `app_config.enc`
- 删除：从加密存储中移除

**持久化**

- 首次运行自动创建：
  - `%APPDATA%\DBOpsStudio2026\app_config.key`（32 字节主密钥，0600）
  - `%APPDATA%\DBOpsStudio2026\app_config.enc`（AES-256-GCM 加密后的 Profile JSON）
- 首次运行不再自动写入示例资产；用户通过设置中心显式创建连接配置。

**测试连接**

- MSSQL：`go-mssqldb` + `PingContext`
- Oracle：`go-ora/v2` + `PingContext`
- MySQL / MariaDB：`go-sql-driver/mysql` + `PingContext`，默认端口 `3306`，连接字符集 `utf8mb4`
- SSH：`x/crypto/ssh`，3 秒超时
- API：HTTP GET + Bearer Token + 自签名证书跳过
- 超时：4 秒

**交互反馈**

- Tab 数量实时刷新。
- 新建后列表自动滚动到新行。
- 状态区显示保存 / 测试结果。
- Profile 类型常量提供内部客户端标识：MSSQL/Oracle 跟踪连接使用 `DBOpsStudio2026`，用于屏蔽工具自身的元数据、轮询和查询 SQL。

**全局设置 · 外观主题**

- 设置中心第四个分类页签“全局设置”，与资产类配置并列；该页签隐藏“新建连接项”等资产操作。
- 提供浅色 / 深色两张主题卡片（Lucide sun / moon 图标），当前生效主题以 SecondaryContainer 背景 + Primary 描边高亮。
- 点击即时切换全窗配色（同帧生效，无需重启）；偏好写入 `%APPDATA%\DBOpsStudio2026\app_settings.json`，下次启动自动恢复。
- 主题实现：`internal/ui/theme/palette.go` 定义 `Palette` 结构、`DarkPalette()` / `LightPalette()` 与 `SetMode` / `UseLight` / `UseDark`；`colors.go` 的全局颜色变量统一由 `applyPalette` 覆写，全部组件每帧读取变量，切换立即全局生效。
- 新增派生语义色并替换散落在组件中的硬编码颜色：遮罩 `ScrimDialog` / `ScrimOverlay`、窗口按钮悬停 `HoverControl`、主色高亮 `PrimaryHighlight` / `PrimarySubtle`（当初并列的 `PrimarySelected` 已于 2026-09-23 撤除，见 3.5.1）、编辑器表面 `EditorSurface`、文本选区 `TextSelection`、徽章 `Warning/Info Container` 配对色。
- material.Theme 调色板由 `theme.SyncMaterial` 在 Shell 每帧同步，编辑器默认文字 / 选区色随主题联动。
- SSH 终端内容区按终端惯例保持深色，周边框架随主题适配。

**全局设置 · SSH 下载路径**

- 全局设置树新增与“外观”“编辑器”“通用”同级的“SSH”节点，提供“下载路径”配置。
- 下载路径保存在 `%APPDATA%\DBOpsStudio2026\app_settings.json` 的 `ssh_download_path` 字段；为空时默认使用 `%USERPROFILE%\Downloads\DBOpsStudio`。
- 设置页使用与 SFTP 抽屉相同的 Windows 原生目录选择器；选择按钮在设置页布局前统一处理，选择器由独立 `DbOpsStudio.exe --dbops-folder-picker` 子进程承载，并在子进程内使用 STA 线程和置前处理，不绑定 Gio HWND，避免系统模态消息循环影响主窗口；选择结果回到 Gio 帧循环后回填，保存后会通知同进程 SSH 视图。程序启动和选择器子进程入口都会写入 `picker.log`，排查卡死时查看该文件最后一条阶段记录，并用 `startup.log` 的 `picker.log.path` 核对实际路径。

**全局设置 · 数据库与查询（默认行数上限）**

- 全局设置树新增与“外观”“编辑器”“通用”“SSH”同级的“数据库与查询”节点（排在编辑器与通用之间），叶子“默认行数上限 (Row Limit)”。
- 档位：不限 / 100 / 500 / 1000 / 5000 / 10000；默认 1000。持久化为 `app_settings.json` 的 `query_row_limit`，
  用 `*int` 存写，因此“不限”（显式 `0`）与“没设置过”（字段缺省 → 1000）是两个可区分、都能往返的取值。
- 改动即时生效但只作用于**下一次执行**：已打开页签无需重开，正在跑的查询按启动时的快照读完。
- 熔断发生在读取阶段（不是读完再截），结果集后面的行不再从数据库取回；状态栏与结果页签标题都会标“已截断”。
- 机制、限制与闸门见 3.19。

**全局设置 · 详情滚动布局**

- 外观、编辑器、通用和 SSH 详情子页统一使用 760dp 设计宽度；1180dp 默认窗口下按实际视口扩展，窄窗口保留设计宽度并由外层横向列表承载溢出，避免卡片和控件被挤压。
- 详情横向列表和页面纵向列表均使用 `material.Overlay`，滚动条贴在详情面板的最右侧和最下侧，不为滚动条额外缩小内容区域。
- Gio Material 滚动条仅在列表内容范围超过当前视口时绘制；内容未溢出时不显示横向或纵向滚动条。布局回归测试覆盖默认宽度、窄窗口、统一子项宽度和纵向溢出。

### 6.3 其他模块当前状态

| 模块 | UI | 业务逻辑 |
|---|---|---|
| SQL Server 跟踪 | ✅ 核心链路完成 | XEvent 配置与 RingBuffer、死锁解析、自身程序过滤、高级主机/程序/数据库过滤、自动滚屏、JSON/CSV/TRC 导出、详情复制；待真实 XEvent 会话完整联调 |
| Oracle 跟踪 | ✅ 核心链路完成 | V$SESSION/V$SQL 轮询、最近 SQL 补采、内部会话排除、本机别名匹配、阻塞树、Kill Session、DBMS_MONITOR Trace、DBMS_XPLAN、导出与诊断日志；待远程环境完整验证 |
| SQL 查询 | ✅ 核心链路完成 | 异步执行/取消、多语句执行、**每次执行独占一条新连接**（见下注）、Schema 树筛选与懒加载、MSSQL/Oracle/MySQL 作用域、结果集横向滚动/列宽调整/排序/列筛选/复制、SQL 补全/格式化/JSON 美化/真彩语法高亮 |
| API 调试 | ✅ 核心功能完成 | 多请求 Tab、API Profile 环境、Params/Headers、JSON/XML/Text/Form/Multipart Body、继承 Token/Bearer/Basic/API Key、变量替换、发送/停止、超时、重定向、响应 Pretty/Raw/Headers/Cookies/Timing/Request、复制、最近 50 条会话历史、请求收藏 AES-GCM 加密持久化 |
| SSH 终端 | ✅ 对标原型 | 真实 SSH 连接（密码认证）、VT/xterm 终端仿真、键盘翻译、划词复制/右键粘贴、宏命令栏、SFTP 抽屉实数据导航、选中下载、递归目录下载、文件上传；待真实主机联调 |

> **注（2026-09-24 订正）**：本表 SQL 查询一栏原写「每 Tab 独占 `*sql.Conn`」，**与代码不符**。
> `executor.go` 里那套 `QueryTab`（含 `NewQueryTab`）**没有任何调用者**，是死代码；真实执行路径是
> `view.go` 的 `executeQuery`：**每次执行 `sql.Open` + `SetMaxOpenConns(1)` 取一条连接，跑完
> `defer` 关掉**。副作用是跨语句的会话状态（`#temp` 表、会话变量、`SET` 选项）**不保证保留**——
> 用户写「先建临时表再查」的多语句脚本时，这层语义与「一个页签一条长连接」的直觉不同。
> 死代码与 `internal/db/history.go` 一样留着未清理（删它要连 `executor_test.go` 一起动），
> 但**文档不得再按「每 Tab 独占连接」描述行为**。
>
> **注（2026-09-27 订正）**：这套 `QueryTab` 已按 #163 **删除**（落地记录见 §6.24），本注以上那半句
> 「真实路径是 `view.go` 的 `executeQuery`、每次执行新开一条连接」本身也已被 §6.20.8 的页签独占会话
> 取代——现在一个页签默认跨点击复用同一条物理连接（`config.DefaultSessionIdleSec = 600`，显式 0 才是"不保持"），
> 但走的是新建的 `sql_query/session.go`，**不是**这里删掉的类型。
> 括号里那句「删它要连 `executor_test.go` 一起动」**实测为假**：`executor_test.go` 从不引用 `QueryTab`，
> 四个 `readSQLResult*` 测试测的是至今仍有两个生产调用者的 `readSQLResult`（`exec_procedure.go:828/:846`），
> 所以那四个测试与那个函数**都原样留着**。

### 6.3.1 SQL 查询的 MySQL / MariaDB 支持

- 设置中心可创建、编辑、测试和保存 MySQL / MariaDB 数据库资产；SQL 查询页的数据源选择器会显示引擎类型。
- 查询执行使用 `github.com/go-sql-driver/mysql`，支持默认端口 `3306`、`utf8mb4`、时间解析和当前数据库切换（`USE`）。
- 对象资源浏览器通过 `information_schema` 懒加载数据库、表、视图、函数和存储过程。MySQL 数据库直接作为作用域，不增加 MSSQL/Oracle 风格的 `dbo` 或 Schema 层。
- MySQL 标识符统一使用反引号并进行反引号转义，支持中文库名、表名等常见名称。
- 表和视图重命名生成 `RENAME TABLE`；存储过程执行生成 `CALL`；表、视图、函数和存储过程查看源码使用 `SHOW CREATE` 读取数据库返回的完整定义；表结构导出直接生成完整 `CREATE TABLE` 语句。
- MySQL 存储过程和函数重命名暂不自动重建，菜单会给出明确提示，避免无意丢失权限、注释或其他对象属性。

### 6.3.2 SQL 查询结果框的显示时机与收起

- **新建页不给结果框**：`QueryPage.resultActivated()` 为假时，`layoutEditorAndResult` 只排一块编辑器，
  分隔条与其拖动命中区一起不注册。判据用「页内有没有状态可看」（`page.Status != ""`）而不是另设一个
  「已跑过查询」的布尔量：执行中、成功、失败、导出提示、生成建表语句、加载源码都会写 `Status`，
  再加一个字段就会漏掉后面这几条只报状态不落结果的路径。
- **收起只折正文，不折头部条带**：`resultCollapse` 按钮排在导出右边，收起时表格与「共 N 行 | 耗时」状态条
  让位给编辑器，条带（页签 + 导出 + 本按钮）留在窗口底部。整块藏起来的代价很直接——展开入口随之消失，
  用户只能靠拖分隔条复原。行数变化在收起态仍看得见，因为「结果集 N (x 行)」标签的刷新放在
  `layoutResultBand` 里（展开与收起两条路径都会走到），放在 `layoutResult` 里就会停在旧行数。
- **该按钮只有箭头、没有文字**（2026-09-22 按用户要求改）：`components.Button`（`ButtonTonal`，
  「收起」/「展开」四字）换成 `components.IconButton`，展开态 `chevron-down`、收起态 `chevron-up`，
  箭头指向结果框移动的方向；文字改由 `Hint` 悬停提示给出（「收起结果框」/「展开结果框」）。
  尺寸上 `IconButtonSize` 与 `ButtonHeight` 同为 28dp，条带 32dp 的几何一字未动。
  一个边角：`IconButton` 的提示卡固定画在按钮**下方**，收起态条带紧贴窗口底部的全局状态栏，提示会盖在
  状态栏上。按 `unit.Metric{}` 算：条带上沿 = `winH-24-32`，提示卡顶 = 条带上沿 + 2 + 32 = `winH-22`，
  卡高约 19dp，底沿落在 `winH-3` ——刚好放得下，但余量只有 3dp，实机若发现提示被切一角，就给它加
  「下方放不下就朝上画」的分支（列在 10.3）。
- **收起不动数据也不动比例**：`splitterValue` 原样保留，再展开回到用户上次拖出来的高度；
  查询完成时**不**自动展开（收起来就是为了腾编辑器空间，每次跑完弹回去等于替用户做决定）。
- 闸门 `internal/modules/sql_query/result_panel_test.go` 用真实 `input.Router` 驱动整模块布局，
  靠「扫指针命中点」判定界面上有没有那块东西，而不是读字段：字段为假但屏幕上还画着一条空结果框，
  正是要防的那种错。三条断言各自都做过还原验证——把隐藏分支短路掉，「点不到导出」与「分隔带拖不动」
  两条立刻失败。两条踩过的坑：① 控件不再被布局时，`gesture.Click` 最后一次的悬停电平会留着，
  `Hovered()` 判「控件不在了」会假绿，必须改用真实按下/松开是否触发了 `OnClick`；
  ② 拖动类断言每轮前要把 `splitterValue` 拨回同一个已知值，否则某次拖动撞上 520dp 编辑器上限后，
  后续「值没变」其实是「不能再变」，负对照同样假绿。

### 6.3.3 SQL 查询的页签空态

- **进入模块不再自带页签**：`NewView()` 里那句 `v.newPage("Query1.sql", "")` 去掉了，页签只由
  「+」（`addPage`）、对象浏览器的动作（`newPage(节点名, SQL)`）和工作台的 `OpenWithProfile` 创建。
- **「+」不替用户写语句**（2026-09-23 移除）：选中表/视图/函数/存储过程后点「+」，曾经按
  `activeScope.Table` 生成一行 `SELECT TOP 100 * FROM [dbo].[x]` 填进编辑器。四类对象共用这一条
  模板，对函数与存储过程必然是错的（过程不是能 `FROM` 的关系），而**错得很像对的**——用户要先删干净
  再写自己的。现在「+」只继承三件事：页签按对象命名、连接与库绑好、编辑器留空。闸门
  `TestNewTabDoesNotPrefillStatement` 对四类节点各断一遍「编辑器为空 ＋ 名字与作用域照旧继承」。
  双击表/视图仍是「生成并执行 `SELECT * FROM …`」（`openSchemaTable`，只对这两类生效），那是另一个
  手势、语义没错，本次不动。
- **`currentPage()` 从此可以返回 nil**：它原本在空列表上就地建一页，于是「关掉最后一个页签」会被
  自己补回来，看着像关闭按钮坏了。空态是合法状态，所以调用方要么自己判空（`runQuery` / `formatSQL` /
  `exportResult` / `applyDatabaseContext` / 两个 SelectBox 的 `OnChange` / 结果集与执行消息页签的
  `OnClick`），要么只排在有页签的那条路径后面。`profileForPage`、`executionSQLText`、
  `syncEnvironmentSelection`、`syncDatabaseOptions`、`processEditorShortcuts` 本来就容忍 nil。
- **空态只留页签栏**：`layoutBody` 的右侧列变成「页签栏 + 整块 `ColorSurface` 背景」，执行条与编辑器
  都不排版（`layoutSQLToolbar` 读当前页签的文本与光标位置，硬排就是 nil 解引用）。刻意不放提示文字，
  「+」就在正上方。`TabOverflow`（显示所有标签）在空态里不注册——点它只会开一张空卡片。
- **判空必须逐行、在各自排版的那一刻做**：页签的「×」长在 `layoutToolbar` 里，关掉最后一个页签发生在
  本帧中途。若右侧列在排版前一次性决定「有页签 / 没页签」的分支，后面那行就会拿着已经不存在的页签去
  排版——实测在 `layoutSQLToolbar` 里 nil 解引用直接崩。写成每行自己 `if len(v.pages) == 0` 才成立。
  同一条对 `layoutEditor` 也成立：它的 `defer recover` 里原本又调了一次 `v.currentPage().Editor.Text()`，
  nil 时会在崩溃日志里再崩一次，故把 page 提到函数开头复用。
- 闸门 `internal/modules/sql_query/empty_state_test.go` 三条：空态（`NewView` 零页签 + 布局两帧后仍零
  + 页签栏右端扫不到箭头、左端扫得到「+」）、「+」能重新开一页、关掉唯一页签后停在空态且几帧后不再长页。
  负对照只用**从未被划过**的控件（箭头），划过之后的「×」不能拿 `Hovered()` 判存在与否（见 6.3.2）。
  四处还原验证：恢复 `closePage` 补页 → 第三条失败；恢复 `NewView` 默认页签 → 三条全失败；
  去掉逐行判空 → 第三条在 `layoutSQLToolbar` 里当场 nil 崩溃。
- 组件侧为测试开了 `Chip.Clicked()` / `Chip.CloseClicked()`（与既有 `Button.Clicked()`、
  `IconButton.Clicked()` 同一约定）：页签的「+」和「×」都是 `Chip`，拿不到命中区就只能直接调回调，
  而那证明不了屏幕上真点得到。

### 6.3.4 「显示所有标签」浮层的行内关闭

2026-09-22 按用户要求给浮层每行右端加「×」（截图原话：「查看全部标签页功能，展开后，右侧增加关闭按钮」）。
页签多起来之后，浮层是唯一能一次看全所有页签的地方，但关掉仍要回页签带逐个瞄准 hover 才露出「×」，
等于列表只负责「跳」不负责「清」。

- **动作走 `askClosePage`，不走 `closePage`**：前者才是页签「×」的入口——编辑器里有 SQL 时先弹确认、
  `delete(v.pageChips, id)`、`syncPageSelection()`。直接调 `closePage` 会悄悄丢掉用户写的语句，
  并且把那条 chip 留在 `pageChips` 里（下次同名页签复用一个已经该死的控件）。
- **命中区成对扩容**：`tabOverflowCloseClicks` 与 `tabOverflowClicks` 一一对应，扩容判据同样按
  **最后一个**下标定长（同 3.19 里 `clicks` 数组的教训），只补一行就会在页签数增长的那一帧越界。
- **「×」必须与整行互斥判定**，否则点一次关闭会连带切页签（父子命中区不互相屏蔽，见 3.9）。
  判定放在行那一层：先 `closeClicked` 再 `rowClicked`，`layoutTabOverflowClose` 只画不判。
- **关掉一个之后浮层留着**，便于连续清理；两种情况例外：`confirmClose` 被置真（确认框要独占屏幕，
  浮层是延迟绘制的真命中区，压在弹窗上会跟弹窗的「确认」按钮抢按下）、`len(v.pages) == 0`
  （否则 `tabOverflowOpen` 悬在 true，而 `layoutTabOverflow` 的早退分支只清几何不清标志位，
  下次新建页签时浮层会自己冒出来）。
- **行内布局靠 `Flexed(1)` 把「×」顶到右端**，标题那一项必须如实回报拿到的整宽
  （`gtx.Constraints.Min.X = gtx.Constraints.Max.X`），否则按 3.9 那条「Flex 按回报尺寸累加」的规矩，「×」会贴回文字后面。
  闸门里这条不是靠眼看：`revealClose` 从浮层右边缘往左扫，命中点若不在右端 40px 内就直接失败。
- 悬停档沿用 `IconButton` 的口径（`ColorPrimaryHighlight` 底 + `ColorPrimary` 墨 + 手型光标），
  与「所有可点条目划过都要有主题色背景」那条要求一致。

### 6.3.5 「执行存储过程」图形弹窗

2026-09-22 按用户要求实现（原话：「存储过程右键执行存储过程功能，增加图形化功能，现在只是一个代码，参考截图的界面」）。
此前右键存储过程只往编辑器吐一句裸 `EXEC`/`CALL`/`BEGIN…END`，形参得肉眼对着目录抄，OUT 参数执行完更是无声无息。
视觉稿见 `doc/prototype_exec_procedure.html`（先出原型再落地的既定流程）。

- **形态选弹窗，不选页签**：执行存储过程是一次性动作（填值 → 跑 → 看结果），不是一份要留存、要改名、要参与
  页签栏排序的文档。做成页签会把「跑一次」的成本抬到和「写一段 SQL」同级，而且参数表要占整块高度，
  编辑器那套页签布局没有地方放它。需要留档的出口另有其人：「在查询页签中打开」把生成的脚本原样交给页签。
  右键菜单这一层因此不再产出 SQL——`schemaMenuSQL("execute_procedure", …)` 现在返回空串（该函数与其所在末段已于 `1.10.2+ui` 删除，见 6.12.8），
  `mysql_test.go` 里那条「菜单生成裸 CALL」的旧断言同步改成断言空串，防止两条入口并存。
- **文件划分**：`exec_procedure.go` 是不含任何 Gio import 的那一半（脚本生成、执行、OUT 回读、目录查询），
  `exec_procedure_view.go` 只管排版，`exec_procedure_test.go` 两组闸门。业务侧新增的唯一一条 SQL 执行路径
  就在这两个文件里，既有查询/页签/结果集链路一行未改（见第〇节例外 ④）。
- **脚本与执行语句同源**：预览框、复制、「在查询页签中打开」和真正发出去的那条语句都出自
  `execProcedureCall.script()`／`oracleBlock()`，不是两份近似实现。预览看到什么就是跑什么，这一点靠代码结构
  保证而不是靠人记得同步改两处。
- **OUT 参数按方言各走各路**（三家没有共同子集，逐条实测/查文档确定，见各函数注释）：

  | 方言 | 执行形态 | OUT 回读 |
  |---|---|---|
  | MSSQL | 单批处理：`DECLARE @p …; EXEC [dbo].[x] @p = @p OUTPUT; SELECT …` | 同一次调用的**最后一条**语句是 `SELECT N'名' AS [参数], CONVERT(nvarchar(max), @p) AS [值]`（多参数用 `UNION ALL` 串成一条）。`readProcedureBatch` 就是靠「它是批量里的最后一个结果集」把它从业务结果集中分出来的 |
  | MySQL / MariaDB | `CALL db.p(7, @P_SP_OUT_1)` | go-sql-driver 不支持 OUT 参数，服务端却认会话变量：在**同一条 `*sql.Conn`** 上补发 ``SELECT @P_SP_OUT_1 AS `p_cnt` ``，再由 `narrowMySQLOutParams` 把宽表收成与另两家同形的「参数 / 值」两列。`INOUT` 先 `SET @P_SP_OUT_n = <字面量>;`。第二次查询必须用同一条连接，换个连接会话变量就是 NULL |
  | Oracle | 执行走绑定变量：`sql.Named(槽位, sql.Out{Dest: &x, In: dir==IN OUT})` + `BEGIN … END;` | 复制/页签里那份脚本用 `DECLARE` + 局部变量，**不回显 OUT 值**（PL/SQL 的 OUT 只能靠宿主变量带出来）。弹窗里想看 OUT 就走「执行」，别抄脚本 |
- **值一律按类型落成字面量**（仓库里没有参数化 SQL 的构造惯例，脚本要能整段复制去 SSMS 跑）：空值恒为 `NULL`；
  MSSQL 宽文本加 `N'…'`；Oracle `DATE` 用 `DATE 'YYYY-MM-DD'`／`TO_DATE(…)`，`BOOLEAN` 用 `TRUE`/`FALSE`
  （写 `1` 会撞 PLS-00382），其余方言用 `1`/`0`；数字先 `strconv.ParseFloat` 校验再落。手工行的参数名与类型
  分别过 `procParamNamePattern`/`procTypePattern`，否则「类型」这一栏就会变成注入向量。
- **目录读不到就退化成手工填参**，并把数据库原话留在提示条里（`startExecProcParamLoad` 的失败分支）：
  没权限、过程确实无参、目录视图名字对不上是三种不同的事，弹窗没有权利把它糊成一句「加载失败」。
  元数据行只读（名称/类型/方向锁死，行内没有「×」），手工行三栏可编且带「×」——两种行共用一套列宽常量，
  表头与数据行才对得齐。
- **忙碌与取消**：`execProcBusy` 期间执行/取消/关闭/编辑全部收口，`execProcCancel` 挂在 `View.Shutdown` 上，
  关窗口不会留下一个还在跑的 goroutine；超时统一 `execProcedureTimeout = 20s`。Esc 在执行中不关窗
  （`closeExecProcedure` 自己判 `execProcBusy`），下拉展开时也不接 Esc，否则一次按键同时关掉菜单和弹窗。
  结果集沿用设置里的行数上限（传的是 `v.queryRowLimit`），与 3.19 同一条熔断，不给弹窗开后门。
- **与原型的唯一偏差**：参数行高取 `InputHeight` 28dp 而不是表格的 26dp——值那一列是输入框，
  压到 26dp 会把文字顶到边框上（原型用 CSS 行高掩盖了这个差别）。
- 闸门：`exec_procedure_test.go` 前半是逐字节脚本断言（三家方言各一份完整文本 + 按类型取字面量 + 校验首个
  问题 + 对象名引号 + MySQL 宽表收形），后半是四张走真实 `input.Router` 的 UI 图（行内「×」只删自己那一行、
  元数据行的「×」点不到、执行中 Esc 不关窗、卡片右缘控件不出框）。坐标全部由命中区扫出来（`revealKick`/
  `revealFromRight`），没有写死像素。
- **实机跑出来的两处缺陷（2026-09-23，只在真连上 SQL Server 后才显形，40 多条单测一条没拦住）**：
  ① `readMSSQLProcedureParameters` 把 `sys.parameters.is_output` 扫进 `int64`，而 go-mssqldb 对 `bit`
  列交回来的是 Go `bool` → 目录读取必报 `converting driver.Value type bool ("false") to a int64`，
  后果不是报错而是**每次都静默退化成手工填参数**（名称/类型/方向全得用户重敲一遍）。同仓库的
  `schema_actions.go` 读 `is_nullable`/`is_identity` 用的就是 `bool`，这里是一处不一致。
  ② `mssqlScript` 只给 `IN OUT` 那档的 `DECLARE` 赋初值，而 T-SQL 目录里根本没有 IN OUT（`OUTPUT`
  一律映射成 OUT），于是用户在 OUT 行填的值被丢掉：`SET @io = @io * 2` 拿到的是 NULL。改成
  OUT 只要填了值就 `DECLARE @p T = <字面量>`，**留空仍保持裸 DECLARE**（不把「没填」变成一次显式 NULL 赋值，
  也不动逐字节断言里既有的 `DECLARE @count int;`）。MySQL/Oracle 不跟改：这两家的 OUT 形参进过程时
  本来就拿不到实参值，赋初值只会让脚本看起来能做实际做不到的事。
  两处都由 `exec_procedure_live_test.go` 补了闸门（见 8.3），并且验证了「过程体内先 SELECT 若干次」时
  主结果与 OUT 表仍分得对、`回写''中文` 的转义在真实服务端往返一致。

### 6.3.6 SQL 查询的六条「反馈与刷新」缺陷（2026-09-24）

一次针对 SQL 查询模块的只读对账（设计文档 × 原型 × 代码）翻出六条问题，全部**不碰数据库写路径**，
一轮修完。这个批次的共性是：**文档以为已经做对了**，所以既有的单测与像素闸门都报不出来——四条是
「算错的东西没人看」，两条是「算了但没画出来」。

| # | 缺陷 | 根因 | 落点与闸门 |
|---|---|---|---|
| **D1** | **「·已截断」标记从来没在屏幕上出现过** | `applyResult` 写一次带后缀的页签文案，`layoutResultBand` **每帧无条件重写**成不带后缀的版本；旧单测只调 `applyResult` 不排版，于是假绿。用户把前 1000 行当全量结果 | 文案收口到 `resultTabLabel(page)` 唯一来源，`Truncated` 留在 `page.Result` 上；闸门 `TestTruncatedMarkerSurvivesLayoutFrame` **必须走一帧真实排版**（第一版夹具没写 `page.Status`，结果框整块不排版，负对照当场戳穿假绿） |
| **D2** | **DML 影响行数被丢掉** | `executeQuery` 里 `rs, hasResult, _, err := executeSQLStatement(...)` 用 `_` 接掉 `RowsAffected`；UPDATE 之后只有「执行成功: 耗时 N ms」 | 新增 `executionSummary{Statements, DML, RowsAffected}` 聚合 + 纯函数 `executionStatusText`；闸门 `TestExecutionStatusTextReportsRowsAffected`（5 档文案）与 `TestExecuteQueryRunsEveryStatementAndReturnsLastResult` 的 DML 断言 |
| **D3** | **`EXEC`/`CALL`/`GO` 三种常用写法失效** | `isQueryStatement` 只认 7 个首关键字，`EXEC`/`CALL` 走 `ExecContext` → **过程返回的结果集被丢弃**；切分器完全不认 `GO` 批分隔符，`USE [db];\nGO\nSELECT 1` 会把 `GO\nSELECT 1` 整段发出去 | **本轮未修**（要改语句切分与执行分派，需单独回归批执行），欠账见 10.2。<br>**09-26 订正：这条已经修完了**，别再按欠账开发。`GO` / `GO N` 批分隔符在 `script_exec.go:333-356`（接线 `:162-175`，闸门 `script_exec_test.go:157-166`），Oracle 的 `/` 在 `:157/:329`，MySQL 的 `DELIMITER` 在 `:150/:316`；`EXEC`/`EXECUTE`/`CALL` 已归入查询类走 `QueryContext`（`:601-602, 624-642, 676-688`），每个结果集经 `NextResultSet` 收全（`executor.go:107-170`，尤其 `:128/:163`），闸门 `script_exec_test.go:317-345` 断言一次 `EXEC` 出**两个**结果集。仍未修的只剩一项：**编辑器路径里没有 OUT 参数回读**（只有存储过程弹窗有，见 6.3.5 与 §6.21） |
| **D4** | **多语句只留最后一个结果集** | 页签文案「结果集 1」**写死**；`view.go` 的批执行用「最后一个有结果的语句」覆盖 `lastResult`，前几个静默消失 | **本轮未修**（产品语义未定，见 10.2 与 6.10 的同类欠账）。<br>**09-26 订正：也已经修完**。批执行不再覆盖成"最后一个有结果的语句"，而是全部留存并按下标寻址：`page.ResultSets []queryResultView` + `page.ActiveResultSet`（`view.go:98-99`，装配在 `applyResults` `:986-1045`，切换 `setActiveResultSet` `:1047` / `nextResultSet` `:1063-1069`），页签文案由 `resultTabLabel` 统一出 **`结果集 N/M (x 行)`**（`:1073-1090`），状态栏另有「N 个结果集」（`:892/:906/:913`）。今天还缺的是**导航形态**（没有下拉、没有"上一个"、没有快捷键、每格没有来源语句名、导出只认当前格），记在 §6.20 第 13 项 |
| **D5** | **对象树「刷新」把整棵树重置回连接列表** | `startRefresh` 直接 `schemaRoot = newConnectionSchemaRoot()`，用户每次刷新都要从连接一路点回目标表 | 改成**原地刷新**：先按路径记下展开分支，重建连接列表（新增/删除的资产立刻反映）后**逐层**恢复——恢复动作挂在每次加载完成的回调上，因为父节点的子节点是加载完成那一刻才被整体替换的。分类文件夹名里带计数（`表 (Tables - 12)`），路径比对走 `normalizeSchemaPath` 归一化。实现与纯逻辑在新增的 `schema_refresh.go`，四条闸门（归一化、收集口径、恢复清单、失效收尾） |
| **D6** | **MySQL 连接的执行条显示「T-SQL」** | `dialectLabel(sqlText)` 只看文本里有没有 `PL/SQL`，其余一律 `T-SQL`——方言由**连接**决定，不由用户写的字决定 | 改 `dialectLabelForProfile(v.profileForPage(page))`，未连接显式画成「未连接」；闸门 `TestDialectLabelFollowsConnectionNotText` |
| **D7** | **有结果行时状态反馈全部看不见** | 底部状态带让「最近一次动作」与「行数耗时统计」**互斥**（`page.Status != "" && page.ResultRows == 0` 才画状态），而这个模块没有 toast；同时 `MessageTab.Selected` 只在 `applyResult` 里被置 `false`、**从未置 true**，点「执行消息」页签看不出切没切过去 | 状态带改成左右两端同时给（左＝动作反馈，右＝行数统计，`resultFooterText` 纯函数）；两个页签的选中态改为**由 `page.ShowMessage` 派生**；闸门 `TestResultFooterKeepsStatusVisibleWithRows` 与 `TestResultTabsSelectionFollowsShowMessage` |
| **D12** | **XLS 导出是 HTML 表格且不转义** | `"<td>" + cell + "</td>"` 直接拼——结果集文本来自数据库，是不可信输入，一个含 `</td>` 的值就破表、`<script>` 能注入标签 | 列名与单元格统一走 `html.EscapeString`；顺带把导出文件名改成**重名追加编号**（同 SFTP 下载的规矩，同秒连导两次不再互相覆盖）；闸门 `TestExportXLEscapesUntrustedCells` 与 `TestExportTargetPathAvoidsOverwrite` |

**没有做的两件事**（本轮刻意留下，见 10.2）：导出目录仍是 `~/Downloads` + 时间戳命名、没有文件选择框——
原生目录选择器现在住在 `ssh_terminal`（`ChooseLocalFolder`），复用要跨模块引用并新增一个持久化设置项
（按 8.4 那是 MINOR 档），值得单独一笔做完；D3/D4 分别是执行分派与结果集语义，都要先定产品口径。
<br>**09-26 订正**：这两件里只剩**导出文件选择框**没做（`~/Downloads` + 时间戳命名今天仍是事实，全仓也没有
`SaveDialog` 组件；`ssh_terminal` 只有 `ChooseLocalFolder` 这一颗目录选择器）。D3/D4 都已修完，见上面两行的订正与 §6.20。

**闸门纪律**：六项各自都做了「改坏即红」的负对照（D1 还因为第一版闸门假绿而重写过一次），
`themecheck` 未受影响（93 项断言、19 张截图条数不变——本轮只改文案与元数据加载，没有像素级改动）。

**09-24 实机报回印证了 D7**：「sql 结果导出点击没有反应」（截图状态栏 `版本 1.9.2+ui`、页脚 `共 5000 行`）。
用真实 `input.Router` 逐帧驱动整模块、扫出导出按钮命中点后按一次：链路**是通的**——CSV 落了盘、
`page.Status` 写成「已导出: 路径」。用户看不到反应，正是因为那一版的页脚在 `ResultRows > 0` 时把状态整段丢掉
（D7 的互斥条件，跟这份截图的行数正好对上），`1.9.3+ui` 已带修复。**若换 1.9.3 仍报没反应，页脚会直接给出原因**
（`导出失败: ...`，最可能是 `~/Downloads` 建不出来），那时按提示修即可，不用再猜。

**但这一族的闸门有盲区**（这才是本轮真正补的东西）：页脚那条用手写的 `page.Status` 测纯函数、导出两条直接调
`exportResultCSV`/`exportTargetPath`，**「点击把状态写进去」那一段没人站岗**——所以这条实机缺陷两套单测全绿，
与 D1 是同一个形状。补的 `TestExportClickLeavesVisiblePath` 走完整链：真实点击 → 报出的路径必须真的存在且含表头 →
有结果行时页脚左右两段同时给 → **第二次点击同样有反应**（`exportRunning` 只在 `drainExportResults` 里复位，
漏一次就永远走函数开头那句静默 `return`，那才是字面意义的「点了没反应」）。两条负对照：还原 D7 互斥 ⇒
断在「有结果行时页脚左端没给导出反馈」；注释掉 `drainExportResults` 里那句 `result.page.Status = v.status` ⇒
断在「没有等到导出反馈」。

### 6.4 API 调试器核心实现

API 调试器当前定位为 DB & Ops Studio 内置的轻量 REST 调试器，优先覆盖临时联调所需的主链路：

- 请求页签独立保存 Method、URL、环境、Params、Headers、Body、Auth、响应和取消句柄。
- 请求方法支持 GET、POST、PUT、PATCH、DELETE、HEAD。
- Body 支持 None、JSON、XML、Text、Form URL Encoded、Multipart；JSON/XML 自动设置对应 `Content-Type`。
- Auth 支持继承当前 API 环境 Token、None、Bearer Token、Basic Auth、API Key。
- 支持 `{{base_url}}`、`{{token}}` 及通用 `{{variable}}` 占位符，未知变量保持原样便于排错。
- 使用共享 `http.Transport`，请求在后台 goroutine 执行，UI 线程只处理有界结果 channel。
- 每个请求 Tab 使用独立 `context.WithCancel`，支持停止请求和 30 秒默认超时。
- 采集 DNS、TCP、TLS、TTFB、Download、Total 阶段耗时；响应体默认限制为 8 MB，超大内容截断并提示。
- 响应支持 Pretty、Raw、Headers、Cookies、Timing、Request 视图，支持复制响应正文。
- 最近请求仅保存在当前进程内，最多 50 条，可打开侧栏回填和清空；不持久化 Token、Cookie 或响应正文。
- 请求收藏（星标）持久化到 `%APPDATA%\DBOpsStudio2026\api_favorites.enc`，与连接 Profile 同一条加密链路
  （AES-256-GCM + `app_config.key`），因为收藏快照里带着 Bearer Token、Basic 口令与 API Key。
  方法 + URL 相同视为同一条（原位覆盖，不追加），上限 200 条，超出淘汰最早的；抽屉里点条目回填、点垃圾桶删除。
  收藏文件读不出来时（换机、密钥被换）只报状态、不再写回，避免用空列表覆盖旧数据。
- 抽屉上半是收藏、下半是最近请求；宽窗口占左侧 210dp，窄窗口（<850dp）横到编辑器上方并限高 260dp——
  两条 `Flexed` 列表不限高会把请求/响应面板挤成 0 高（离屏渲染才看得出来）。
- API View 已接入窗口级 `SetInvalidate`，后台请求完成后可以及时刷新界面。
- API Body 编辑器正文、提示色、选区色改为随主题切换，JSON/XML 多行粘贴和编辑区域命中范围已修复。

核心模块文件：

- `internal/modules/api_client/model.go`：请求、响应、认证、耗时模型。
- `internal/modules/api_client/request_builder.go`：Params、Headers、Body、Auth 构建。
- `internal/modules/api_client/variables.go`：环境变量替换和敏感信息遮罩。
- `internal/modules/api_client/client.go`：共享 HTTP 客户端、取消、超时、重定向、httptrace、响应大小限制。
- `internal/modules/api_client/format.go`：JSON/XML/文本格式化、响应 Header/Cookie 展示。
- `internal/modules/api_client/view.go`：多 Tab 请求编辑、响应面板、会话历史、请求收藏抽屉和 Gio 布局。
- `internal/modules/api_client/favorites.go`：收藏模型、同名覆盖/上限淘汰、加密读写与回填标签页。
- `internal/config/secretstore.go`：`SaveEncryptedJSON` / `LoadEncryptedJSON`，模块级敏感数据的通用密文读写。
- `internal/modules/api_client/client_test.go`：变量、JSON/XML 请求构建、真实 `httptest` 响应与耗时测试。
- `internal/modules/api_client/favorites_test.go`：收藏去重/淘汰、密文落盘（磁盘上不得出现 Token）、重启回填整页状态。

---

## 6.5 SSH 终端模块实现

### 架构分层

- `engine.go`：SSH 连接生命周期。拨号（8s 超时）→ 密码认证 → `RequestPty(xterm-256color)` → `Shell()` → 双向泵浦；输出经有界回调进入解析器；`Write/Resize` 并发安全（WindowChange 转发）；30s keepalive 探测掉线；状态机 Idle→Connecting→Connected→Closed 带原因文本。
- `term_parser.go`：VT/xterm 状态机。ESC / CSI / OSC / DCS-APC-PM 直通全覆盖，C0 控制字符在序列收集中照常执行；多字节 UTF-8 残余聚合（中文逐字节喂入不乱码）；未知序列安全吞掉。
- `terminal_grid.go` + `palette.go`：主屏 + 备用屏双缓冲、DECSTBM 滚动区、5000 行回滚、DECAWM 延迟换行、SGR 全量（ANSI 0-15 分深/浅两档、按终端背景明暗选档，见 6.5.3；16-255 是 xterm 的 6x6x6 色立方 + 24 级灰阶公式，两档共用；真彩色；加粗随档提亮/压暗、下划线/反显烘焙）、ED/EL/IL/DL/ICH/DCH/ECH、CPR 应答出口。
- `view.go`：连接状态机接线（SelectBox 选择即连、连接按钮、终端区居中提示卡）、可配置等宽字体/字号渲染（同色 run 合并）、滚轮回看、主题适配的细竖线光标、SFTP 抽屉与传输进度。**一张 View 就是一条完整会话**，多会话时由 `workspace.go` 按页持有。
- `workspace.go`：SSH 模块的外壳（Phase 6 新增，见 6.5.2）。顶部一条页签栏 + 下面整块交给当前这一页自己画；负责新开页、切页、关页，以及每帧替后台页收异步通道。`internal/ui/layout/shell.go` 里 `ssh_terminal.NewView()` 已换成 `NewWorkspace()`，其余接线不变。
- `sftp_engine.go`：SFTP 目录读取、文件/目录递归下载、文件上传、进度回调、取消检查和远端相对路径校验。
- `local_folder_windows.go` / `local_folder_stub.go`：Windows 原生文件/目录选择及非 Windows 平台降级实现；目录选择通过 `--dbops-folder-picker` 独立子进程运行，子进程内使用 STA 线程、不使用 Gio 窗口作为 Owner，并在创建后置前，避免阻塞或遮蔽 Gio 窗口帧循环。
- `term_input.go`：键盘翻译层（FocusFilter 接收 EditEvent 天然支持中文 IME；命名过滤器拦截功能键/Ctrl 组合；Ctrl+C 有选区复制优先否则 SIGINT）；划词松开自动复制；右键/Ctrl+V 粘贴（clipboard.ReadCmd + 括号粘贴模式包裹）；滚轮本地回看。

### 关键行为

- 宏命令栏：top / df -h / free -m / tail -f 一键发送；“快捷脚本”展开更多命令（sshd 状态、journalctl、ip a 等）。
- SFTP 抽屉：真实目录列表（目录优先排序、“..”上级、刷新），使用持久化 `widget.List` + Material 滚动条支持滚轮和拖拽滚动；单击只选中，双击目录进入，行悬停和选中状态有独立背景；⤢ 展开大视图铺满工作区。面板的分层顺序、多选 / 排序 / 过滤模型与批量传输见 6.5.4。
- SFTP 大视图性能：展开/收起只切换本地布局状态并主动请求重绘，不触发远端 `ReadDir`；列表点击状态按远端路径懒加载，避免按目录总数创建交互控件；终端渲染先快照可见数据再进行文字布局，避免持续输出时长期占用共享锁。
- SSH/SFTP 诊断：大视图切换的开始与完成耗时写入 `%APPDATA%\DBOpsStudio2026\ssh-terminal.log`，仅在切换时记录，不在普通帧中写盘；若 `%APPDATA%` 不可写则回退到 `%TEMP%`。
- SFTP 文件操作：动作集中在**列表下方的动作栏**（2026-09-23 起，见 6.5.4），图标按钮悬停显示名称，支持新建文件、新建文件夹、删除、重命名和下载选中；新建/重命名通过输入弹窗确认，删除通过确认弹窗确认，操作在后台执行并在完成后刷新当前目录。删除与下载都作用于**整个选择集**。
- SFTP 本地路径：上传和下载共用一个输入框，这一行**画在列表上方、紧贴导航头**（属于「上传」这一件事，不跟动作栏一起挪到底部，见 6.5.4）；填写本地文件路径可上传，填写本地目录可作为下载目标；旁边提供“选择文件”和“选择目录”两个原生选择按钮，Windows 使用无 CGO 的 `GetOpenFileNameW` / `SHBrowseForFolderW`，选择器在独立线程运行并通过帧循环回填结果，其他平台返回明确的暂不支持提示。
- SFTP 传输：动作栏的“下载”可一次下多个（队列顺序与界面可见顺序一致，见 6.5.4），文件直接下载，目录使用 `Walk` 递归下载并保留所选目录层级；上传同样支持本地目录递归（`MkdirAll` + 逐项上传）；显示总进度并支持取消。
- SFTP 下载目标：开始下载前自动创建不存在的本地目录；目标文件或目录已存在时自动追加 ` (1)`、` (2)` 等编号，避免覆盖已有内容，也避免 Windows 下覆盖正在运行的 `DbOpsStudio.exe`。
- SFTP 异步状态：目录加载按请求代际丢弃过期结果，通道只保留最新结果；传输进度合并为单槽位消息，完成消息带传输序号，避免高速传输结束后界面仍停留在“传输中”。
- 尺寸联动：按内容区度量行列数，网格 Resize 并节流转发 WindowChange 到远端。
- SSH 终端偏好：全局设置提供“终端字体”“终端字号”“终端背景主题”“本地着色”四个 SSH 子项；背景支持跟随主题、深色、浅色，默认跟随主题，切换后立即刷新终端网格和光标对比色，ANSI 0-15 也按这个背景的明暗换档（见 6.5.3）。“本地着色”默认开，给远端没发色的输出补颜色（行首提示符 + 报错 / 告警 / 成功关键字，见 6.5.5），关掉即恢复远端原样。
- 断开提示：终端区居中提示卡 + 底部状态栏原因文本。

### 多会话标签页（Phase 6 新增）

改造前整个 SSH 模块只有一条会话：主机选择器换一台就是断开重连，用户没法同时看着两台机器。现在是一页一条
独立会话，交互与 SQL 查询的页签一致。

- **一页一个完整 `View`，而不是把 `View` 拆成会话数组**。`view.go` 里按会话持有的字段有 318 处引用，终端网格、
  VT 解析器、SFTP 客户端、传输进度、滚动偏移和选区互相引用，且各自带后台 goroutine 与通道。按实例切分天然
  不会串台，也不需要每一处异步回调都记得「这次结果属于哪一页」；把字段拆成数组是编译器管不全的那类改动。
  代价是 `Workspace` 只做「页签栏 + 当前页」，工具栏、终端、快捷条、状态栏仍由每页自己画——**单页看到的界面
  与改造前完全一致**。
- **新开页的三个入口**：页签栏最左的「+」（空白页，选择器留在页内自己点「连接」）；在已连接的页里把主机选择器
  换到另一台（`SelectBox.choose` 先写 `Selected` 再回调 `OnChange`，`onHostPick` 因此能拿到下标）；工作台首页
  的跳转。`onHostPick` 返回 `true` 表示外壳已接管、本页不再就地重连，返回 `false` 才退回老行为（本页重连、
  或本页还是空白页）。**已有指向那台机器的页签就直接切过去**，不对同一台机器开第二条连接。
- **页签标题带状态**：`web-01` / `web-01 · 连接中` / `web-01 · 已断开`，空白页显示「新建会话」。会话名在连接时
  绑定、`teardownEngine` 不清，断开后页签不会变成无名氏。页签栏用横向 `material.List`（不是裁剪），主机多起来
  要能滚，不能把后面的会话裁到屏幕外再也点不到。
- **后台页每帧也要收通道**：`View.Layout` 只 drain 当前这一页的异步通道，通道容量只有 1～16，隐藏页会永远停在
  「连接中」并很快堵死。`pumpAsync()` 从 `Layout` 里抽出来，`Workspace.Layout` 对**每一页**都调一次；`Layout`
  自己再调一次是幂等的，所以单独使用 `View` 的路径不受影响。收通道前先标 `backgrounded`，后台页的提示语会带上
  `「主机名」`前缀，否则切在别的页上只看到一句没有出处的「删除成功」。
- **切页要重新要键盘焦点**：没参与布局的页推不出命中区，Gio 早把焦点收回去了，所以 `activate()` 除了把主机
  选择器拨回这一页连的那台（`syncPickerToSession`，否则「连着 A、下拉框指着 B」），还要置 `focusWant`，
  由这一页下一次 `Layout` 执行 `key.FocusCmd`。
- **关页不在布局回调里停机**：页签上的「×」只记 `pendingClose`，真正的 `Shutdown`（`Engine.Stop` 最多等 2s）
  在下一帧开头做——否则页签列表正遍历到一半就被改短。关掉最后一页时自动补一张空白页，界面不会没有落脚点。
- **工具栏那颗状态徽章不再有「×」**（`NodeChip.Closeable = false`）。多会话之后模块里会出现两个同样形状的
  关闭控件而含义不同：页签的「×」关整条会话，工具栏那颗原本也是断开。现在断开只走「断开」按钮，徽章只报状态。
- **内存与状态归口**：`Workspace.StatusText()` 多页时先报「会话 i/n」，`MemoryReport()` 逐页累加终端网格行数并
  折算成字节（`termCellBytes = 16`），写进 3.16 的取证日志。多会话把「几页 × 每页留了多少回滚行」直接摆出来，
  内存往 500M 线靠时不必再猜。`Shutdown` 逐页停机，漏一个就会留下半开的 SSH 连接。
- **中文输入只转发候选，不转发拼音**：终端不是编辑器，`handleInput` 收到 `key.EditEvent` 就把手可打印文本写进 PTY，
  所以驱动派发的每一次 IME 预编辑串都会被打到远端（详见第十一节 09-23「SSH 终端输入法残留」行）。修复落在
  `third_party/gioui/app/os_windows.go`，本模块代码没动；终端侧因此**没有本地预编辑显示**，组合期间只有 IME
  自己的候选窗可见，选完候选才有一次 `key.EditEvent` 落到 PTY。

### 6.5.3 ANSI 配色按背景明暗分档（2026-09-23 新增）

用户报「SSH 连接里的文字要有颜色，参考主流工具，并适配深浅主题」。查下来这**既是缺功能也是缺陷**：
`palette.go` 的 ANSI 0-15 只有一张表，而且是照着工业黑 `#050608` 调的 Catppuccin Mocha 粉彩。深底一切正常；
把「终端背景」设成浅色、或浅色 UI + `follow`，`ls --color` 的目录蓝 `#89B4FA`、可执行绿 `#A6E3A1` 落在
`#EFF2F7` 上只剩 1.2:1 以下的对比度——等于没颜色。加粗那半边更糟：`bolden` 只有一条「+55 提亮」的 LUT，
浅底上越加粗越淡。所以做的是**分档**，不是再挑一套颜色。

- **档位由终端背景的相对亮度决定，不加设置项**。`schemeForBackground(bg)` 以 WCAG 相对亮度 0.45 为界，
  `SetDefaultColors(fg, bg)` 每帧被 `View.syncTerminalTheme()` 调用时顺手定档。这样「跟随主题 / 深色 / 浅色」
  三种既有设置自动各就各位，设置页不需要多出第四项，也不会出现「背景选了浅色、配色还是深档」这种能自相矛盾的
  开关。选档阈值取中点：两个内置终端表面实测亮度是 0.003 与 0.86，中间隔着整个区间。
- **16 档分两套，16-255 两套共用**。主流终端（Windows Terminal / Xshell / MobaXterm / iTerm2 / VS Code 集成终端）
  都不随背景改写 6x6x6 色立方和灰阶——那是脚本里 `38;5;n` 的字面约定，改了就等于让同一份输出在两台机器上长得不一样。
  分岔只发生在 0-15。
- **浅档不做「把深档调亮」这种事，直接取 UI 浅色板自己的强调色族**：红 `#DC2626`=Error、黄 `#B45309`=Warning、
  蓝 `#2563EB`=Primary、品红 `#7C3AED`=Purple、青 `#0E7490`、绿 `#047857`，亮色档取同族 on-container 的深一档
  （`#991B1B`/`#065F46`/`#92400E`/`#1E40AF`/`#5B21B6`/`#075985`）。于是终端里的报错红和界面上的错误徽标是同一个色，
  而 16 档里除「亮黑」（注识字那档灰，2.3:1 是刻意的）外全部 ≥4.2:1，过 AA 正文线。绿和青为什么不用 `Success`
  `#059669` 和 `Cyan` `#0891B2`：实测对 `#EFF2F7` 只有 3.36 / 3.28，压到 -700 档才够；这两色是 `ls` 里最高频的两档。
- **浅档的「亮色」和「加粗」都往深处走**。白底上更亮就是更淡、更看不见，所以 `boldLUT` 变成两行：深档保留原来的
  提亮（现有输出零变化），浅档取 `×2/3` 压暗；SGR 90-97 同理取更深的同族色。**代价**：浅档的 `47`（白底）渲染成中灰底，
  因为 7 号位被压成 `#64748B` 才保证「白字」在浅终端里读得出来——这是 VS Code 浅色终端同款取舍（它把 `ansiWhite`
  定成 `#5E5E5E`），两档语义冲突时选了正文可读。
- **中途换主题要把已经写进网格的颜色搬过去**。颜色是解析时就烘焙进 `Cell` 的（`Cell` 只有 16 字节，再存索引就要
  动内存模型），所以换档时 `SetDefaultColors` 拿旧档的 16 色建一张 `map[color.NRGBA]color.NRGBA` 重映射主屏/备用屏/
  回滚区。这一步不做，切完主题滚动条往上拉仍然是那片看不见的粉彩。搬运用「先到先得」：深档 0-7 与 8-15 本就同色
  （Mocha 用加粗而不是换色做亮色），让普通档先落位，`SGR 32` 才会搬到浅档的绿而不是亮绿。**加粗色搬不动**——它是在
  `makeRun` 里现算的，烘焙进网格的是加粗前的原色，于是换档后加粗会按新档重新压暗/提亮，这条正好是对的。
  256 色与真彩色不进这张表（负对照写进了用例）。
- **闸门是对比度，不是像素**。`palette_test.go` 7 条：两种内置终端表面各自落在哪一档、浅档 15 个正文可用槽位
  （除亮黑）对 `theme.LightPalette().TerminalSurface` 逐一 ≥4.0、亮黑档单独 ≥2.0 且必须比黑档淡、深档保持它
  原来的 ≥4.5 基线、浅档亮色必须比原色更深、加粗方向随档、16-255 两档逐索引相等、浅档 16 色两两不同。
  `terminal_test.go` 补 2 条走解析器的（浅底终端下 `SGR 31/32/94` 落到浅档、加粗压暗、换档重映射且 256 色不动），
  `view_test.go` 补 1 条按三种背景设置 × 两种 UI 主题验档位。**为什么没进 `cmd/themecheck`**：断连时终端区是空的，
  headless 整窗截图里没有一行 ANSI 文字可采，而给主题检查工具开一条「注入伪造输出」的产品接口是更大的污染；
  对比度断言打在真正的表面 token 上，比采一小撮抗锯齿笔画（见 3.12 那条「小字号文字不能要求 token 精确色」）更准。
  实机核对进 10.3。

### 6.5.4 SFTP 面板：导航在上、操作在下（2026-09-23 新增）

用户原话是「SFTP 树中的选中的操作行，移动到最下面。并且完善下 SFTP 功能，参考下主流方案，你自己抉择最优
方案不需要问我」。位置那一半照做，方案由本次自行选定；对照 WinSCP / FileZilla / MobaXterm / VS Code 远程
资源管理器盘点后，缺的不是观感而是**七项已成默认的能力**：

1. 选中后的动作行画在列表**上方**，且只作用于「最后点的那一项」；
2. 没有多选、没有全选 —— 下载 10 个文件要来回点 10 次；
3. 列表只有名字一列有信息，大小与日期不显示，排序固定「目录优先 + 名称」且点不动；
4. 没有按名过滤，几百条目的目录只能肉眼找；
5. 面包屑是纯文字，回上级只有一颗「↑」；
6. 上传只收本地文件，而「选择目录」那颗按钮早就挂在界面上；
7. 删除要求「文件夹必须为空」—— SFTP 协议确实没有递归删除，但主流客户端都是自己做「最深的先删」。

**布局**：`layoutSFTPDrawer` 自上而下是 导航头（上级 / 主目录 / 面包屑 / 刷新 / 展开）→ **本地路径行**
（上传的来处：输入框 + 选择文件 / 选择目录 / 上传）→ 过滤行（过滤框 + 清空 + 全选 + 计数）→ 状态条 →
列表表头 → 列表（`Flexed(1)` 吃剩余高度）→ 传输条 → **动作栏**。
只有「作用于选中行」的那一排挪到底部；上传那一行第一版顺手也带下去了，用户当日退回（见文末的更正记录），
理由是它属于「上传文件」这一件事、和远端路径配对读起来才顺，贴到面板底部反而像下载的目标目录。
**没有给抽屉钉最小高度**：动作栏在底部是 Flex 的自然结果，用 `Min.Y` 钉死会在矮窗口把列表挤没。

**模型**：新增 `sftpView`（排序 + 过滤后真正渲染的行，首行恒为 `..`）与 `sftpSelected map[string]bool`。
选择集**按远端路径存而不是按下标存**：异步列目录落地时下标会整体错位，路径不会。可见行做成一份真数据
而不是排版时现算，有两个原因：Shift 连选要按可见顺序取区间，而 `widget.List` 只给可见行排版。

- **多选走修饰键，不走键盘**：`widget.Clickable.Update` 拿到的 `pointer.Event.Modifiers` 就带 Ctrl/Shift
  （Windows 驱动在按下与松开时都上报），因此这套多选**不需要把键盘焦点从终端抢过来**——抢了就把用户
  发往远端的 `Ctrl+A`（行首）打坏了。没做 `Ctrl+A` 全选：焦点在终端里，面板抢不到那个键，抢了代价更大。
  `selectSFTPRow(index, ctrl, shift)` 里 `index<=0`（`..` 行）一律清空选择：它不是可删的条目，删上级目录是事故。
- **过滤与选择集互相收敛**：`rebuildSFTPView` 把被过滤掉的行同时剔出选择集（批量删除绝不能碰到用户看不见的
  行），并把 Shift 锚点**按路径重定位**。锚点存的是下标，行号在新行序里往往并没越界却指向另一个文件，
  闸门测的正是这一条（过滤到只剩两行时旧锚点 1 仍「合法」，但已经指到别的文件上了）。
- **排序点列头，方向再点翻转**（与资源管理器一致），目录恒在前，箭头与 DataGrid 共用同一对 `↑`/`↓` 常量。
  `applySFTPSort` 只动本地状态并把 `sftpList.Position` 归零，**不许发网络请求**（闸门断 `listSeq` 不变：
  排序是本地动作，打网络就是「点一下列头等一次 RTT」）。行内补上大小与**真实 `ModTime`**：`FileEntry`
  存 `time.Time` 而不是格式化串，跨年才能比（`01-02 15:04` 这种无年份串会把 12 月的旧文件排到 1 月的新文件
  前面）；显示按「当年 `01-02 15:04` / 跨年 `2024-12-31` / 零值留空」三档。三列宽度是表头与行共用的一组常量，
  表头还补了 `sftpIconGutter`（行首图标的占位），否则列边界对不上。
- **面包屑分段可点**：`remotePathSegments` 把 `/home/demo/logs` 拆成 `/`、`home`、`demo`、`logs` 四段各带
  自己的完整前缀路径，最后一段是当前目录、不给命中区。宽度不够时 `fitTrailingCrumbs` **从右往左**装、
  藏掉前面的段并以 `…/` 起头（藏当前目录没有意义），测量走 `components.NaturalWidths`（`gtx.Disabled()`），
  所以这一遍不会把点击消费掉。另加一颗「主目录」回登录时的 `RealPath`。

**批量传输**：下载按界面可见顺序排队，一次只开一条 SFTP 流（远端 sshd 的会话数与带宽是共享的），传输条同时
报「动作 + 第 i/N 项 + 名字 + 已传/总量 + 速率 + 剩余时间」。三条刻意的取舍：**任一项失败即停**（继续往下传
只是把同一个权限问题重复 N 遍，已落盘的部分留在下载目录里）；**起步一秒内不报速率**（采样太短，写出的
`0 B/s` 会让人以为链路断了）；**换项时 `done`/`total`/`startedAt` 一起归零**（否则速度把上一项的用时算进来，
越到后面显得越慢）。后台只发 `xferTickMsg`、不碰 `v.transfer` 本体，`drainXferTicks` 里按 `id` 丢弃迟到的
旧传输消息——被取消的那次传输仍在收尾时，它的进度会把新传输的进度条拽回去。

**目录上传与两处避让**：`UploadTreeWithProgress` 递归 `MkdirAll` 远端子目录并**保留所选目录那一层**（与
`DownloadTree` 对称），总字节先由 `localTreeSize` 量好做分母（只算常规文件：目录项大小是目录表占的块，
加进去分母就灌了水）。`remoteUploadTarget` 给上传套用下载侧已有的 ` (1)`/` (2)` 避让——覆盖远端文件比覆盖
本地更危险；目录不避让，目录是「合并进去」，与 WinSCP / FileZilla 一致。**避让必须在后台 goroutine 里做**：
`Stat` 是一次网络往返，放在点击回调里会把整扇窗口冻在帧上，慢链路上看起来就是「点了上传程序卡死」。

**递归删除**：`RemoveTree` 用 `client.Walk` 收齐条目，交给 `deleteOrder` 按「深度降序、同深度路径降序」排，
保证任何父节点都排在它自己的子节点之后。**不能依赖 Walk 的遍历顺序**：它的字典序会在 `a` 与 `a/b/c.log`
之间插进 `a2`，于是 `a` 先于自己的子目录被删，服务端回 Failure、删除半途而废。`deleteTarget.isDir` 决定发
`RemoveDirectory`(rmdir) 还是 `Remove`，标志位在 Walk 那一趟就顺手拿到，不必回头再 `Stat`。删除是批量的，
某一项失败不挡住剩下的，汇总成「x/y 项失败：第一个错误」。确认文案随之改成 `sftpDeleteConfirmMessage`——
旧文案「文件夹必须为空」与现在的能力正好相反，留着就是「明明能删却告诉人删不掉」。

**闸门（`sftp_browse_test.go` 19 条 + `sftp_engine_test.go` 新增 3 条）**：14 条纯函数（排序 6 组合、过滤与
选择集收敛、修饰键多选、全选跳过 `..`、摘要措辞、排序翻转、路径分段、面包屑装箱、日期三档、传输读数、
换项排空、删除文案、弹窗带走整个选择集、远端上传避让、`deleteOrder`、`localTreeSize`、`joinRemote`），
5 条**必须跨帧注入事件**的交互：动作栏位置、Ctrl 加选、双击进目录、点列头换排序、上传行在列表上方。
夹具三件事不做对就全是假绿：

1. `unit.Metric{PxPerDp:1, PxPerSp:1}` —— `newTestView` 用的零值 `Metric` 会把所有 dp 塌成 0px，抽屉宽度为 0，
   行命中区宽 0，永远扫不到；
2. 合成指针事件**必须带 `Time`** —— `gesture.Click` 用 `e.Time-c.clickedAt < 500ms` 判双击，全部不带时间戳
   等于「从第二次起永远算双击」，落在目录行上就是一次导航，异步列目录的结果落地把夹具行清掉，之后的扫描
   格子全黑。粗网格看着「没问题」、细网格看着「点不动」正是这个症状；
3. 每格探测前 `resetChrome` 复位 —— 扫描区覆盖面包屑与顶部按钮，点到就是一次异步列目录（要恢复行、
   还要丢掉通道里那条陈旧结果），而那颗「SFTP 面板」开关也在扫描范围内，点一下整个抽屉收掉，后面每一格
   都扫不到东西。

「动作栏在列表下方」这条按用户原话做成**双向**断言：先扫出列表行的上下边界，正对照是「下沿之下能打开动作
弹窗」，负对照是「上沿之上任何一处都打不开」。可点坐标一律由扫描得到，不把几何写进断言（一写就假绿或假红）。
「上传行在列表上方」用同一个技巧反过来做，但**省掉第二次全窗口扫描**：扫描区间本身就取「列表上沿之上」，
这一行要是又被挪到底部，区间里扫不到能聚焦编辑器的坐标、闸门直接变红——区间即反向断言。判据取键盘焦点
（`Source().Focused(&localPath.Editor)` 后真打一个字符），因为整个面板里只有这一格是文本编辑器；焦点类
判据不适合再往下半区做负对照，点上沿之外的空白不会移走焦点，那样写会假失败。
`diagnostics.CloseSSHLogger` 必须在夹具收尾前调用：扫描点到「展开大视图」会落一条诊断日志，句柄开在
`t.TempDir()` 里不关，Windows 上会让 `TempDir` 的删除失败、把一条本来通过的用例判成红——这是测试自己撞的坑，
不是产品缺陷。本地文件/目录选择器在夹具里一律换成报错实现，否则扫到那颗按钮进程就停在 Win32 对话框里。

**内存**：新增的是每页一份 `map[string]bool` + 一列 `sftpEntryUI`，规模等于当前目录条目数，不随时间累积；
`Cell` 仍 16 字节，本模块没有新的常驻缓冲。`themecheck` 未新增夹具（面板的三态底色已由 3.5.1 / 3.12 那批
像素闸门覆盖，这里缺的是行为不是颜色）。**基线同源**：`view.go` 与 `sftp_engine.go` 是基线自带的应用代码，
这七项能力基线同样缺，回补需另行授权。**按 8.4 递增 MINOR 一档**（新增用户可见能力，不在 1:1 原型里），号见第九节。

**当日更正**：第一版把上传那一行（本地路径 + 选择文件 / 选择目录 + 上传）连同动作栏一起挪到了面板底部，
用户退回「这一块是上传文件功能，放下面不太合适」——只挪作用于选中行的那一排。改回后的顺序见上面的
**布局**段，属纯布局回退、没有新增能力，因此按 8.4 走 **PATCH 一档**，号见第九节。教训记在协作偏好里：
「把这一行挪到最下面」的字面范围就是这一行，别顺手把邻居一起搬。

### 6.5.5 终端本地着色：提示符 + 关键字（2026-09-23 新增）

用户第二次提「SSH 终端里的文本增加颜色」，这回附的是 WSL Debian 的截图：登录横幅与
`root@DESKTOP-7D8BTBD:~#` 整片黑字。6.5.3 那轮已经把配色通路查干净了，所以先取证再动手：
`applySGR` 覆盖 0/1/4/7/21-22/24/27、30-37/39、40-47/49、90-97/100-107 与 `38;5;n`/`38;2;r;g;b`，
一条不缺——**这不是渲染缺陷**。Debian 的 root 默认 `PS1` 就是 `\u@\h:\w\$ `，不带任何转义序列，
登录横幅也是纯文本，于是「ANSI 通路完好」和「整片黑字」同时成立。要补的是本机的一层，
做法对齐 SecureCRT / Xshell 的关键字高亮与 MobaXterm 的彩色提示符。补哪一层在动手前问过用户，
选定「关键字 + 提示符」。

- **只动远端没发色的格子**。判据是 `Run.Fg == defaultFg`：远端发过 SGR 的一律不碰，`ls --color`、
  gcc 诊断、vim 的输出永远优先；整行反显（状态栏、`top`）在 `makeRun` 里已经前后景互换，此时前景是
  原背景色、不再等于 `defaultFg`，天然落在判据外面。这条是整层的地基——本机猜测不比远端权威。
- **颜色只取 6.5.3 那两套 ANSI 基础槽位**：提示符 4（浅档即 UI 主色 `Primary`）、错误 1、告警 3、成功 2。
  不新造第三种红：终端里的报错红和 `ls` 自己发的红同色，且深浅两档自动跟着终端背景换档，无需第二套色板。
  提示符额外走 `scheme.bold()`，与远端 `SGR 1;34`（Debian 自己的彩色 `PS1` 就是这么写的）观感一致。
- **在渲染期切 run，不烘焙进 `Cell`**。`SetDefaultColors` 换档时按「旧 16 色 → 新 16 色」重映射已经写进
  网格的单元格；本地色一旦落进 `Cell` 就和远端同一槽位的颜色无法区分，切主题时被二次搬运。切分只改
  `Fg`/`Attr`，`Text` 与 `StartCol` 保持真值，按列切片的选区不受影响。`StartCol` 是**列**、正则给的是
  **字节偏移**，中间隔一次 `utf8.RuneCountInString`——中文提示符那一条用例专门盯它。
- **提示符只在 `StartCol == 0` 判定**，认 `user@host:path#`、`user@host ~$`、`[root@host dir]#` 三种形态
  （`$`/`%` 与 `#` 同列）；行尾那个空格可有可无，因为 `buildRuns` 会截掉行尾空白，光标停在提示符后面时
  串里已经没有空格了。提示符占掉的字节末尾记成 `used`，关键字不许再伸进去——用户名本身就可能是关键字
  （`pass@host`），否则半截提示符变绿。
- **关键字三档全部整词匹配**。`\b` 是这层最容易出事的地方：`token` 里的 ok、`inactive` 里的 active、
  `passive` 里的 pass、`fakefailure` 里的 fail 都必须不染上，否则整屏输出被随机涂色。规则数组的顺序即
  优先级（错误压在成功之上，`started, 0 failed` 那类混合句里 `failed` 仍是红的），跨规则再去一次重叠、
  先到先得。
- **默认开、可关**（设置 → SSH → 本地着色）。`SSHTerminalHighlight *bool` 抄 `EditorAutoIndent` 的写法：
  「没设置过」与「显式关掉」是两件事，所以 `Effective*` 里 `nil` 算开。链路是 `notifySSHTerminalSettings`
  → `Workspace.SetSSHTerminalSettings` → `View.SetSSHTerminalSettings`，`layoutTerminal` 每帧
  `syncTerminalTheme()` 把它写进网格；`newTab` 从 `lastFont/lastFontSize/lastFontBG/lastHighlight` 复制一份，
  所以新开那一页与已经开着的这几页一致。`TerminalGrid` 侧的开关**默认关**，历史那批 run 断言因此零变化。

**闸门（`term_highlight_test.go` 10 条）**：提示符五形态正例 + 七种「像但不是」负例、三档关键字各取自己的
色槽且不擅自加粗、整词不命中的四行、提示符护住自己那一段、远端色与反显不动、切分后各段拼回去必须逐字相等
且 `StartCol` 按列递增（中文行）、未命中的行原样返回同一段底层数组（`&got[0] == &runs[0]`，否则每帧白分配）、
深浅两档各取各板且浅档那四槽对终端表面 ≥4.0、跨规则区间两两不交。接线另有三条：`TestGridLocalHighlightToggle`
（关→开→关，并断言 `Cell.Fg` 始终没被改）、`TestSSHTerminalHighlightPrefReachesGrid`（其余偏好原样重设、
只翻着色，也必须当场生效——不能搭在字体变更的顺风车上）、`TestWorkspaceTerminalPrefsReachNewTabs`。

**内存**：着色只在可见行的 run 上现算，无命中零分配；一行至多切出 `2×命中数+1` 段，可见行数是屏幕行数。
没有新增常驻结构，`Cell` 仍 16 字节。`themecheck` 不加夹具，理由同 6.5.3（断连时终端区是空的）。
**基线同源**：这一层是副本新增的应用代码，冻结基线没有，回补需另行授权。
**新增用户可见能力，按 8.4 走 MINOR 一档**，号见第九节；实机核对进 10.3。

### 测试

测试覆盖解析器/网格、SSH 本地回显服务器、键盘/鼠标输入、SFTP 路径安全、目录结果队列、传输完成消息队列、终端设置回调、字号测量缓存失效、深浅背景色同步、ANSI 配色分档（对比度、档位选择、加粗方向、换档重映射，见 6.5.3）、终端本地着色（提示符形态、关键字整词、远端色优先、切分后文本与列号守恒、两档跟随色板，见 6.5.5），
以及 SFTP 浏览的模型与交互（`sftp_browse_test.go` 19 条：排序 / 过滤 / 多选 / 面包屑 / 传输读数 + 5 条跨帧点击，见 6.5.4）等场景；当前 `go1.20` 下全部通过。

多会话另有 `workspace_test.go` 12 项，全部走进程内 `input.Router` 合成真实指针事件（见「UI 交互回归测试规范」）：
空白页就地连接、选另一台主机新开页、点页签切会话并把选择器拨回去、切页重新申请键盘焦点、点某页的「×」只关那一页
（并断言已关的那一页不再被 `pumpAsync` 轮询）、关掉最后一页会补一张空白页、「+」开空白页、选已知主机只切不重复开、
后台页收通道（连接结果与断开原因落到正确的页、提示语带「主机名」前缀）、工具栏徽章不再有「×」、终端偏好（含本地着色）
跟着新建的那一页走。
夹具里造主机用 `127.0.0.1:1`——拨号立刻被拒，测试不留半开连接也不依赖外网；`pickHost` 会先写 `Host.Selected`
再调 `OnChange`，因为真实控件的 `choose` 就是这个顺序，只调回调复现不出「选择器还指着另一台」这个状态。

### 6.5.1 本阶段 BUG 评估

- `build.ps1` 的 `if` / `foreach` 花括号完整，`build.sh` 的 `fi` 完整；两项构建脚本解析错误未复现。
- `go.mod` 中多个 `require` 块属于 Go Modules 合法写法，注释不会破坏依赖解析；未做无意义合并。
- `PieceTableReader.ReadLine` 已按目标行之前的行长度计算偏移，回归测试覆盖多字节中文行，未复现向后偏移一行。
- `PieceTable.Erase` 已复现并修复：跨多个 Piece 删除至文末时，原实现漏记第一个后续 Piece，Undo 会丢失插入内容；现已补齐撤销范围，并覆盖 Undo/Redo 回归测试。
- `Editor.ReplaceAll` 在有效、非重叠文本范围下已通过反向替换和 IME/光标边界测试；`SetCaret` 会将最终光标限制在文本长度内，当前未复现描述中的越界问题。
- `iter.Pull` 已有 `stop()` 等待生产协程退出的实现；新增提前停止回归测试，正常遵守 `yield` 返回值时未发现协程泄漏。

## 6.6 跟踪模块与过滤实现

### SQL Server 跟踪

- 启动/暂停/清空/停止状态已接入真实视图；初始化不再注入原型测试数据。
- 顶部“高级筛选”面板支持程序名、IP/主机名、数据库名，空值表示不过滤。
- 工具栏右侧原来那格预填主机名的文本框，自 `1.14.0+ui` 起换成「本机」勾选框：**默认勾上**＝只看
  这台机器发出的事件（无 `client_hostname` 的事件照样留在列表里，见 6.6.2），去掉勾选＝查全部主机。
  手填主机名的能力收进“高级筛选”，两格同时有值时手填的说了算。
- 导出合并为一个菜单按钮，支持 JSON、CSV、TRC；结果区底部保留状态和自动滚屏提示，结果按时间顺序从顶部开始显示。
  这颗按钮的弹层自 `1.13.1+ui` 起是共用组件 `components.ActionMenu`，不再本页手写（见 6.6.1）。
- XEvent 拉取前在引擎层排除 `DBOpsStudio2026` 与 `go-mssqldb` 客户端，避免工具自身 SQL 污染跟踪结果。
- `rpc_completed` 开启 `collect_statement = (1)` 采集带实际参数值的完整调用语句；解析时优先使用 `statement`，避免只显示参数声明和模板。
- 详情复制只读取当前稳定选中事件，不重置筛选结果、事件行或网格；实时事件窗口裁剪后通过单调 `Seq` 保持详情选中项与表格行一致。
- `DataGrid` 在筛选结果变为空、恢复数据或滚动位置越界时同步修复 Gio 虚拟列表位置，避免主事件网格只剩表头而“完整 SQL”仍持续滚动。
- 新增 `%APPDATA%\DBOpsStudio2026\mssql-profiler.log`，记录筛选结果行数、选中序号、详情复制和虚拟列表位置，便于排查实时跟踪 UI 状态异常。

### Oracle 跟踪

- 连接阶段记录脱敏 DSN、实例/SID/SERIAL#/MACHINE；轮询 goroutine 有 `Stop` 等待与 panic 保护，停止时不会因并发关闭连接导致进程退出。
- 采集当前会话和近期 SQL 缓存，使用 `PROGRAM`、`MODULE`、实例/SID/SERIAL# 组合排除自身 SQL；“本机”过滤支持主机名、短主机名、FQDN、IP 别名归一化。
- 结果区支持滚动、暂停、自动跟随、详情页签（SQL/错误/I/O/上下文/执行计划）、复制、Kill Session、10046/DBMS_MONITOR Trace 和 JSON/CSV/TRC 导出。导出那颗按钮的弹层与 SQL 跟踪共用 `components.ActionMenu`（`1.13.1+ui` 起，此前本页自己画一份且被工具栏裁剪吃掉，见 6.6.1）。
- `%APPDATA%\DBOpsStudio2026\oracle_profiler.log` 单独记录启动、轮询、过滤前后行数、停止和异常堆栈，便于远程 Oracle 环境诊断。

#### 6.6.1 两处「导出」下拉收进 `components.ActionMenu`（2026-09-24，`1.13.1+ui`）

报回原话：「sql 跟踪的导出，下拉之后，关闭移出下拉后点击其他位置，下拉框不会消失，而且鼠标滑过的
背景色不是主题色，是灰色的。orcale 跟踪的导出功能，点击没有下拉框。两个改成一致的效果。」
附 1.13.0+ui / windows-386 两张截图：SQL 跟踪展开着 JSON/CSV/TRC，Ora 跟踪点开什么都没有。

**三条报回症状、两个互不相同的根因**。旧实现逐行核对过 `git show HEAD:` 里的那两份代码，不是从症状反推；
表里第 3 行是同页顺手查出来的第二条，用户没报（与 3.23 那次「弹层下半部的行命中区也被裁掉」同一性质）：

| 症状 | 旧实现（HEAD） | 根因 |
|---|---|---|
| SQL 跟踪：展开后点别处不收起 | `mssql_profiler/view.go:495-496`——`defer pointer.PassOp{}.Push().Pop()` 之后紧跟 `event.Op(gtx.Ops, &v.exportDismiss)` | 那句 `event.Op` 没铺矩形，命中区取的是**当前裁剪**＝`Band` 重放时那道 `clip.Rect{Max: 带子尺寸}` ⇒ 只有工具栏那 44dp 一条接得住按下（§3.23 第一条）。**这一行当初记的因是错的**（写成「登记在原点上的零面积命中点」）：零面积该两处都点不动，而实测带子里收得掉。2026-09-25 的负对照 B 把这条钉死——见 §6.6.3 的对照表 |
| SQL 跟踪：划过条目是一片灰 | 同文件 `:526` 走 `OptionVisual(false, hovered)` | 命令菜单被当成「有当前值的下拉」画，只给悬停档。浅色彩色板里 `ColorHoverControl` = `#E2E8F0`，与卡片**描边**同色、与卡片底 `ColorSurfaceContainerHigh` `#E8EDF3` 只差 6 个通道，整行铺底读起来就是「一片灰」 |
| （用户没报，同页顺带查出）点在弹层上的按下会漏到下面 | 同函数 `:495` 那句 `defer pointer.PassOp{}.Push().Pop()` 作用域是**整个函数**，把它后面登记的弹层一起罩住 | 透传命中区意味着「我这儿收到了，但下面的也照样收」。于是点卡片内衬、圆角缺口甚至行间的空隙，会一路落到工具栏底下的控件上——点菜单顺带把别的按钮按了 |
| Ora 跟踪：点导出没有下拉框 | `oracle_profiler/view.go:421-455`——`op.Record`（`:425`）+ `call.Add(gtx.Ops)`（`:454`）**就地重放**，没有 `op.Defer` | 卡片录进工具栏 `Band` 的宏，重放时套 `clip.Rect{Max: 带子尺寸}` ⇒ 整块裁成 44dp 里的一条，行命中区一并裁掉。那一版连收起区都没建，所以「不收起」在这页根本来不及表现 |

**做法**：抽一份共用组件 `internal/ui/components/action_menu.go`（214 行；`ActionMenuWidth 115dp`、
`ActionMenuOffsetY 34dp`、`ActionMenuTextSize 11.5sp`），两个视图各剩 3 行接线
（`mssql_profiler/view.go:252-256`＋`:427-435`、`oracle_profiler/view.go:237-241`＋`:420-429`）。
§3.23 的三条不变量一次做对：

- 收起区与弹层**分两次 `op.Defer`**，收起区先登记＝更下层（`action_menu.go:90-114`）。
- 卡片自带一块**不透传**的 `cardTag` 命中区（`action_menu.go:131-141`）：4dp 内衬和圆角缺口上没有行，
  按下若越过卡片就会掉进整窗收起区，表现为「点菜单自己的边也把它收了」。
- 行的点击队列**在收起判断之后照样排空**（`action_menu.go:71-84`）：那次「点条目只关菜单不办事」
  记在 6.6.1 前身。今天这条并不是必需的——不透传的卡片命中区排在行之前，落在行上的按下到不了
  收起区；把那段改成「收起就早返回」，闸门仍全绿（2026-09-25 验过，见 §6.6.3 对照 D1）。留着是让
  两份弹层同形。
- 整窗 dismiss 区抽成包内自由函数 `layoutDismissArea`（`action_menu.go:204-214`），`SelectBox` 那份
  改为调用它（`select_box.go:511-513`）——一份实现，不留第二份会腐烂的副本。`1.14.1+ui` 又把它
  导出成 `DismissArea`，因为模块层那份自写的弹层（高级筛选面板）也得走同一个实现，见 §6.6.3。
- 悬停档由 `actionMenuRowVisual`（`action_menu.go:185-195`）把指针停住那一行抬到**选中档**
  `ColorPrimaryContainer/OnPrimaryContainer`。**没动全局 `OptionVisual`**：DataGrid 单元格与页签浮层的
  悬停必须留在 `ColorHoverControl`（§6.9 口径），而命令菜单没有「当前值」要区分，抬一档才是主题色。

**闸门**：净增 12 条——组件层 `action_menu_test.go` 8 条（含两套色板并跑的颜色档），两页各
`export_menu_test.go` 2 条。全部走进程内 `input.Router`、Press/Release 跨帧、事件时间戳递增（§6.11）。
模块层两条的分工：一条钉「弹层之外的两个落点（带子里的空白、正文网格）都收起**且没落文件**」，一条从
**真的那一行**落定之后去比对 `%TEMP%` 里的文件集合——断言的是「导出真的发生了」，不是 `OnSelect` 被调过。

**八处负对照逐条真翻红**（每条：改坏 → 跑 → 还原 → `diff` 校验字节一致）：

| # | 改坏 | 红在哪 |
|---|---|---|
| 1 | 收起区不 `op.Defer`，就地 `dismiss.Stop().Add()` | `DismissBelowToolbarBand`＋`DismissOverBodyButton` 红，带子里那条对照组仍绿——正是报回的形状 |
| 2 | 弹层不 `op.Defer`，就地重放（Oracle 旧形状） | `OpensAndDrawsRowsBelowToolbar` 红在「点带子以下的第 2 行没落定」，两条命中区用例连带红 |
| 3 | `OptionVisual(true, false)` → `(false, true)` | 两条颜色档用例一起红在 `{26 32 46}` ≠ `{30 58 95}` |
| 4 | 删掉 `event.Op(gtx.Ops, &m.cardTag)` | 红在「点浮层自己的内衬把菜单收起了」＋「弹层覆盖到的位置还点着了下面的按钮」 |
| 5 | 两次 `op.Defer` 换序（收起区盖到弹层之上） | 三条命中区用例红 |
| 6 | 整块弹层套 `pointer.PassOp`（MSSQL 旧形状） | 红在「点弹层覆盖到的位置还点着了下面的按钮——卡片命中区没挡住」 |
| 7 | MSSQL 视图 `v.Export.OnClick = nil` | 该页两条红在「点『导出』((1166,10)) 没展开菜单」 |
| 8 | Oracle 视图不再把菜单画进 Stack | 该页两条分别红在「带子里的空白没收起」与「y∈[50,154] 点不到任何一行」 |

**踩到的两处夹具坑**（都写进了测试注释）：

- 组件夹具把「导出」按钮放进 `gio.Flexed(1, …)` 弹簧时，回调返回零尺寸 ⇒ 按钮贴回左端、扫不到命中点。
  弹簧必须回报真实尺寸（`gio.Spacer{}.Layout`），同「Rigid 当弹簧」那条不变量。
- 模块层夹具不能用 `t.TempDir()`：`diagnostics` 的两个日志器经 `sync.Once` 打开
  `%APPDATA%\DBOpsStudio2026\*.log` 且**从不关句柄**，Windows 上清理必失败——断言全绿仍报
  `TempDir RemoveAll cleanup: … being used by another process`。改成一个可复用的 `%TEMP%` 目录，
  跑前记文件集合基线，只清本轮新建的 `trace-*`。

**同一根因还剩一处**：MSSQL 的「高级筛选」面板 `layoutAdvancedOverlay`
（HEAD `mssql_profiler/view.go:440-492`，收起区在 `:441-442`）仍是 `defer pointer.PassOp{}` + 一次裸
`event.Op(&v.advancedDismiss)`，因此同样「点外面不收起」，另外还贴在窗口右沿而不是按钮下方。
当时只点名了「导出」，按「只改点名的那一行」的口径留作**待拍项**——**2026-09-25 用户点名，已在
`1.14.1+ui` 落地，见 §6.6.3。**

#### 6.6.2 工具栏「主机名」文本框换成「本机」勾选框（2026-09-24，`1.14.0+ui`）

报回原话：「sql跟踪的获取主机名，设置成按钮，本机按钮。默认勾选，查看本机的数据，去掉勾选查询
所有的。」附 1.13.0+ui / windows-386 截图，红框圈住工具栏右侧那颗 `DESKTOP-7D8BT ⟳`。

**红框那颗不是标签，是一格可编辑的文本框**（旧 `HostInput`，`components.TextField`，宽 150dp，
后缀图标绑着重取 `os.Hostname()`）。它读起来像「本机 = DESKTOP-7D8BT」这一条信息，实际语义是
**默认就按本机名做了子串过滤**：进页面第一眼看到的列表已经被悄悄裁过一轮，而 placeholder 写着
「全部主机」这个默认档从不显示。用户要的「按钮 / 默认勾选 / 去掉看全部」正是把这层隐藏状态
翻成显式控件。

**做法**（三处，全部落在 `mssql_profiler`）：

- 删掉 `HostInput` 字段与它的 `OnSuffixClick`（刷新主机名），换成
  `LocalOnly widget.Bool` + 一次性取好的 `localHostName`（`view.go:56-63`；`filter()` 每帧都跑，
  不该为它每帧走一次系统调用）。默认勾上在 `view.go:179`，画在工具栏右组第一位
  `view.go:420-426`：`material.CheckBox` + `theme.ColorOnSurfaceVariant` / `theme.FontSmall`，
  **与 Oracle 跟踪页的「本机」控件同一形状**（`oracle_profiler/view.go:403`）——两页不该长两套。
- `FilterState` 新增 `LocalHost` 一档（`filter.go:15-17`），与旧的手填 `Hostname` 走两条不同的
  匹配规则，`hostFilters`（`filter.go:41-49`）决定谁生效：**手填那格赢**，否则按勾选态取本机名，
  两者都空才是「全部主机」。不写成合取是因为「本机名 ∧ 其它主机名」永远命中不到同一个
  `client_hostname`，那样等于让「高级筛选」在这一步静默失效。
- `localMachineMatch`（`filter.go:59-68`）取**主机主体相等**（`SplitN(name,".",2)`）而不是旧的
  子串包含，与 Oracle 页 `sameMachine` 同口径：FQDN 与短名算同一台，而 `DESKTOP-7D8BT2` 这种
  撞前缀的别机不能混进来。

**两条豁免是这一档的地基**，不是防御性冗余：

| 豁免 | 少了会怎样 |
|---|---|
| 事件主机名为空 ⇒ 放行 | `BuildXEventSessionDDL`（`engine.go:284`）里 `ADD EVENT sqlserver.xml_deadlock_report` **没有 ACTION 子句**，这类事件根本没有 `client_hostname`。默认档要是把它筛掉，「死锁/阻塞」那颗芯片就变成永远查不出东西、而且不报错的控件——正是本副本反复踩的「功能像没实现但不报错」形状 |
| 本机名为空 ⇒ 不启用这一档 | `os.Hostname()` 失败时宁可显示全部，也不把整张列表判成空 |

**闸门**：净增 4 条用例（`host_filter_test.go`，新文件），共 14 个采样点。三层各钉一件事——
`hostFilters` 钉两颗控件的优先关系（5 行表，含「手填那格只有空格＝没填」），`Match` 钉匹配口径
（7 行表 + 2 条例外，采样点刻意挑在**两条算法分岔的地方**：子串口径放过撞名前缀的别机、纯相等口径
毙掉 FQDN 与 XEvents 的 NUL/零宽填充，只有取主机主体相等三条都对），交互层钉「屏幕上真点得到、
点下去真换了作用域」。交互两条走进程内 `input.Router`、Press/Release 跨帧（§6.11），直接
`v.LocalOnly.Value = false` 证明不了屏幕上有一颗点得到的勾选框。

夹具的两处坑（都写进了测试注释）：

- 种子事件是直接塞 `v.Events` 的（没有会话可 drain），而 `Layout` 只在 `rowsDirty` / 筛选串变化 /
  选中项变化时才重排行 ⇒ 第一次断言前必须自己 `v.refreshRows()`。后面两次点击就不用补了：勾选态
  一变，`filterKey` 就变。
- 承载点击扫描的 `reveal()` 由上一轮的 `revealExport` 泛化而来（`export_menu_test.go`），左边界从
  `menuWindow-360` 放宽到 `menuWindow-520`——「本机」现在是右组的**第一**颗控件，比「导出」更靠左。

**六处负对照逐条真翻红**（每条：改坏 → 跑 → 还原 → 字节比对一致）：

| # | 改坏 | 红在哪 |
|---|---|---|
| NC1 | 删 `filter.go:45-47`（取消勾选仍登记本机名） | `TestHostFiltersPrecedence` + 交互条（「取消勾选后 filter 仍带着本机名」） |
| NC2 | `filter.go:61` 去掉「事件主机名空 ⇒ 放行」 | `TestLocalHostFilterMatchRules` + 交互条 + **既有**的 `TestRefreshRowsMarksStableSelectedEvent`（rows=0，want 2）——三条独立用例同时看见这条豁免 |
| NC3 | 删 `view.go:179` 的默认勾选 | 交互条（「『本机』默认没勾上」） |
| NC4 | `view.go:425` 回报零尺寸 | 「工具栏右半区（x∈[660,1168]）扫不到『本机』的命中区」 |
| NC5 | `filter.go:67` 退回子串包含 | `TestLocalHostFilterMatchRules`（撞名前缀那行） |
| NC6 | `filter.go:43` 手填那格同时启用两档 | `TestHostFiltersPrecedence` + `TestMSSQLAdvancedHostStillWins` |

**没动的一处、要过板的不对称**：Oracle 跟踪页的同名「本机」控件**默认未勾选**
（`oracle_profiler/view.go:47` 零值），且字号走 `unit.Sp(10.5)` 而非 token；本轮只点名了 SQL 跟踪，
按「只改点名的那一行」的口径没顺手统一。见 §10.3。

#### 6.6.3 「高级筛选」面板挪到按钮下方，并接上整窗收起（2026-09-25，`1.14.1+ui`）

报回原话：「sql 查询的高级筛选按钮，点击之后的下拉框，没有在按钮下方。鼠标移出下拉框，点击其他位置
不会消失，只有点击模糊搜索才会消失。」附 1.13.0+ui / windows-386 截图：面板贴在**窗口右沿**、盖住
「导出」那一列，而「高级筛选」在它左边两格。

这一条就是 6.6.1 末段留的那个待拍项，用户点名之后落地。**三句报回、两个根因**，全部对着
`git show HEAD:` 里的那份旧代码逐行核对（`:440-492`），不是从症状反推：

| 报回 | 旧实现（HEAD） | 根因 |
|---|---|---|
| 不在按钮下方 | `x := gtx.Constraints.Max.X - width`（`:481`），`width := gtx.Dp(250)`（`:452`） | 锚点算的是**内容区右沿**，不是那颗按钮。工具栏右组是「本机 ⟩ 高级筛选 ⟩ 模糊搜索 ⟩ 导出」，按钮右边还压着两格，于是面板画到窗口右沿、还把「导出」那一列盖住 |
| 移出后点别处不收起 | `defer pointer.PassOp{}.Push().Pop()` + 裸 `event.Op(gtx.Ops, &v.advancedDismiss)`（`:441-442`） | 与 §3.23 同一条：那句 `event.Op` 没铺矩形，命中区继承 `Band` 重放时那道 `clip.Rect{Max: 带子尺寸}` ⇒ 只有工具栏那 44dp 一条接得住按下 |
| 只有点模糊搜索才消失 | 同上（**不是第三个根因，是第二条露出来的形状**） | 带子里那一格最宽的控件就是模糊搜索框，点它是唯一必然落进 44dp 条内的动作 |
| （用户没报，同页顺带查出）点面板自己的内衬/圆角也把它收起 | 旧实现**根本没有卡片命中区**，且整层被 `PassOp` 罩住 | 内衬里没有控件，按下直接掉进整窗收起区；同一层透传还意味着弹层覆盖到的位置会穿透点着下面的正文网格 |

**做法**：不另起机制，把 `components.ActionMenu` 那三条不变量照搬到模块层的这份弹层
（`mssql_profiler/view.go:486-543`）——它比导出菜单多三格输入框、要「应用/取消」而不是选一行，
所以留在这一个模块里，但收起区、卡片命中区、`op.Defer` 层序三件事一份实现：

- **收起区**：`components.DismissArea`（`action_menu.go:215-221`，由包内的 `layoutDismissArea`
  导出而来，`select_box.go:511-513` 与本页共用同一份），外面单独包一次 `op.Record` + `op.Defer`
  （`:487-489`）。defer 先进先出 ⇒ 收起区在下、弹层在上；同一块整窗矩形不再继承带子裁剪。
  `pollAdvancedDismiss`（`:556-565`）只认「收起」这一件事，点别处收起绝不顺手把没提交的条件生效。
- **卡片自带一块不透传命中区**（`:518-520`）：内衬与圆角缺口里的按下只撞到卡片，不掉进收起区。
  它**必须排在内容之前**——排在后面就把三格输入框和两颗按钮全吞掉（对照 D2 红在这条上）。
- **锚点**：这一排是右对齐的（外层 `Flex` 用 `SpaceBetween`，而带子把 `Min.X` 抬成了 `Max.X`），
  所以按钮左沿 = 内容区右沿 − 从它到右沿那几段的宽度。那几段宽度在 `Rigid` 回调里就地记下本帧实测值
  （`:442` `:447` `:452`），求和成 `advancedRightInset`（`:462`，**只加按钮右边那几段**），
  再由 `advancedPanelX`（`:613`）做「贴右沿回收、再放不下贴左」两级夹取。
  写死坐标在别的缩放档下就扫不到，这与导出菜单同一口径。
- **尺寸由常量推**（`:584-600`）：`advancedFieldWidth 230dp` → 面板 `254dp`；高度
  `3×InputHeight + 2×RowGap + ButtonGap + ButtonHeight + 2×Pad10 = 156dp`。命中区只能拿常量铺
  （它要在铺内容**之前**登记），所以「常量 == 内容真实高度」这条必须有收据，见下面闸门。
- **往下不再看 `advancedOpen`**：`poll` 在本帧把面板关掉也照样把卡片排一遍，与 `action_menu.go:71-84`
  同形。诚实记一笔：这条今天**并不是必需的**（对照 D1 全绿），留着是让两份弹层不长成两套。

**夹具里踩到的三个坑**（都写进了测试注释）：

- 「无界」要写成一个大 `Max`，不能写 `0`：这份 vendored Gio 的 `Constraints.Constrain`
  （`third_party/gioui/layout/layout.go`）没有「`Max==0` 视作无界」那道判断，`Flex` 收尾会拿它夹住
  总高 ⇒ 卡片被夹成 0 高，而 `components.Card` 按 `dims.Size` 裁剪，画不出、里面每一格的命中区也
  一起没了（`view.go:509-514`）。
- **Gio 的焦点是粘的**：`findAdvancedField` 那种「逐点点击直到某一格拿到焦点」的扫描会把焦点留在
  扫到的那一格，之后再用「没抢到焦点」当判据就不作数。内衬那条探针因此改成**悬停反验**
  （`advanced_panel_test.go` 的 `CardPaddingKeepsItOpen`）：先确认落点不在两颗按钮上，再点它。
- 撤走卡片命中区**造不出红**：给那块区域登记一个没人读的 tag，`Router.collect` 仍会替它 `stateFor`
  建出 handler（`third_party/gioui/io/input/router.go:807-810`）、照样挡住下层。真对照要把它改成
  **透传**（`pointer.PassOp`）才红得起来——记这条是为了下次别把假对照当成验过。

**闸门**：净增 9 条（`internal/modules/mssql_profiler/advanced_panel_test.go`，新文件），全部复用
6.6.1 那套 `toolbarHarness`（进程内 `input.Router`、Press/Release 跨帧、时间戳递增，§6.11；
**不能**用 `t.TempDir()`）。按报回逐条对号：

| 闸门 | 钉住哪一句 |
|---|---|
| `SitsUnderItsButton` | 「不在按钮下方」——在按钮那一列、带子以下点一下，「程序名」那格真接到焦点，且字不串格 |
| `AlignsWithItsButtonLeftEdge` | 同一句的**精确版**：两次悬停扫描求「取消」左沿 − 按钮左沿，必须等于卡片左内衬 12dp（±1）。±30px 的落点扫描抓不到 9px 的偏移 |
| `DismissesOutsidePopup` | 「移出点别处不消失」——带子里的空白与带子以下的正文区各收起一次，且筛选条件不变 |
| `CardPaddingKeepsItOpen` | 顺带查出那条：点卡片自己的内衬不收起、不生效 |
| `ApplyAndCancelThroughClick` | 弹层里两颗按钮真办事：点「应用」三格条件进 `FilterState` 并收起，点「取消」只收起不生效 |
| `AndExportMenuAreMutuallyExclusive` | 两份弹层不叠在一起 |
| `XClampsToContent` | 夹取纯函数四行表（常规/贴右沿/更极端/内容区比面板还窄） |
| `WidthFitsItsFields` | 面板宽装得下它那三格，不沿用导出菜单的 115dp |
| `HeightMatchesItsContent` | 那笔推导的收据：常量推出的高度/宽度 == 卡片这一帧真铺出来的尺寸 |

**七处负对照逐条真跑**（每条：改坏 → 跑 → 还原）：

| # | 改坏 | 结果 |
|---|---|---|
| A | 锚点多算一颗 9dp 内衬（复选框与按钮之间那一格，本来就在按钮左边） | `AlignsWithItsButtonLeftEdge` 红在「靠右 3px，而卡片左内衬是 12px」。**这是本轮补的第二道闸门的由来**：改之前只有落点扫描，9px 偏移全绿 |
| B | 收起区不包 `op.Record`/`op.Defer`，内联登记（＝旧形状） | `DismissesOutsidePopup` 只红在「表格区（带子以下）(590,400) 没有收起」，带子里那条仍绿 ⇒ 同时**证伪** 6.6.1 记的「零面积命中点」（零面积该两处都红） |
| C | 卡片命中区改成透传 | `CardPaddingKeepsItOpen` 红在「点面板自己的内衬 ((926,158)) 把它收起了」 |
| C′ | 卡片命中区登记给一个没人读的 tag | **全绿**——见上面第三个坑，这是假对照，换成了 C |
| D1 | 收起判断后直接早返回，不排卡片 | **全绿**——不透传的卡片命中区排在内容之前，落在面板里的按下到不了收起区。据此把两处弹层的注释都改成实话（`action_menu.go:71-75`、`view.go:492-496`） |
| D2 | 卡片命中区排在内容之后 | 三条红：「点不到面板第一格『程序名』」、「扫不到『取消』的命中区」、「扫不到『应用』的命中区」 |
| E | `advancedPanelHeight` 少算一格输入框（156→128） | `HeightMatchesItsContent` 红在「常量推出面板高 128dp，卡片实际铺出 156px」。**这一条在改之前是恒绿的**：那时弹层高度被钉成 `Min==Max==那个常量`，比的是同一个数自己——负对照把这条盲区翻了出来 |

E′ 顺带记一笔：把「无界」写成 `Max.Y = 0`（E 的第一步尝试）会让 `CardPaddingKeepsItOpen` 红在
「扫不到『取消』的命中区」，根因就是上面那个 `Constrain` 的坑。

**没动的两处**：① Oracle 跟踪页没有「高级筛选」面板，这一份只此一家；② 面板的垂落距离沿用
`components.ActionMenuOffsetY`（34dp），与导出菜单同一档，没为它另开一个数。实机要看的两条记在 §10.3。

#### 6.6.4 「全库事件」下拉接上真条件：候选 = 这一批事件里出现过的库（2026-09-25，`1.15.0+ui`）

**报回原话**：「sql查询的全库事件是什么功能，下拉只有一个，根据下拉的筛选增加下条件」
（附 SQL 跟踪页截图，红框圈住展开后**只有一行**的那个下拉）。

**先回答「是什么功能」**：它是筛选行最右那颗**目标库**下拉（`view.go:39` 的 `TargetDB`），
值经 `filter()` 落进 `FilterState.Database`（`view.go:351`）。查下去的结论是**它当时没有任何功能**：

| 环节 | 改之前的样子 | 后果 |
|---|---|---|
| 候选表 | `NewSelectBox([]string{"全库事件"}, "")`（`view.go:175`）写死一项 | 展开永远只有孤零零一行 |
| 判据 | `if db != "" && db != "全库事件" && !EqualFold(...)`（旧 `filter.go:103`） | 那串唯一的字面量**就是**「不按库筛」的哨兵 |

两行合起来＝**唯一可选项等于「不筛选」**：选它和不选它结果完全一样，所以「下拉只有一个」不是
渲染问题，而是这颗控件从原型阶段起就是个占位符。哨兵字面量在两处各写一遍（选项表 / 判据），
这也是它一直没被接上的由来。

**改法**（四条，都不是风格偏好）：

- **哨兵常量化**：`const allDatabasesLabel = "全部数据库"`（`filter.go:42`），选项表与
  `databaseMatch` 各引它一次。**顺手改名**：用户看到这颗控件的第一句是「这是什么功能」，
  「全库事件」四个字既不指库也不指事件类型；下拉里其余行都是库名，第 0 行要读成「这些库都要」
  才不成问题。这一笔是文案判断，记在 §10.3 请眼睛过一遍。
- **候选来自留存事件**：`databaseOptions(events)`（`filter.go:55`）——第 0 项恒为哨兵（排序只动
  真库名），库名不区分大小写去重并**保留首次出现的拼写**（`master`/`MASTER` 在 SQL Server 是同一个库，
  做成两行等于给两条条件不同、结果相同的选项），**空库名不入列**（`xml_deadlock_report` 没有
  `database_name`，收进来就是一行永远选不出东西的空白候选），定序取不区分大小写的 UTF-8 码位序。
  刻意**不查 `sys.databases`**：那要凭据、要在打开这一页时多跑一条查询，而现场实例常有几百个库，
  一列全量库名会把要选的那几个埋掉。「事先知道库名」那条路仍然是高级筛选的数据库名子串格。
- **按名字恢复选中**：`syncTargetDatabases()`（`view.go:395`）在重建前记下 `Current()`，
  重建后按 `EqualFold` 找回下标，找不回（那个库已从留存窗口里裁掉）就退回哨兵。按下标恢复会让
  「新库排到前面」悄悄换掉正在过滤的条件——用户视角是「我没动它，筛出来的库却变了」（对照 N1）。
  只在 `rowsDirty` 时跑，且**排在 `Layout` 那句 filter 比较之前**：`rowsDirty` 由 `refreshRows` 清掉，
  放它之后就再也进不来（对照 N7）。同一份事件不重复换切片（`sameOptions` 早退，`filter.go:80`）。
- **不可见字符清理收口成一份**：`cleanHostname` 与库名清理合成 `stripInvisible`（`filter.go:112`），
  解析处也一并裁（`engine.go:521,523`）。下拉里显示的是裁过的名字、事件身上挂的却是带 NUL 填充的
  原值时，症状就是「选了下拉里那一行，列表却空掉」——两边必须过同一个函数（对照 N5）。

**两条刻意保留的不对称**：① 这一档**不**豁免无库字段的事件，与 §6.6.2 的「本机」相反——那一档默认
就开着，豁免是为了不把死锁图凭空筛没；这一档是用户当场选定的收窄条件，「只看 HIS 库」把没有库字段的
死锁图暂时请出去可预期，选回哨兵就回来。② 下拉与高级筛选的数据库名子串是**合取**（两条都要满足），
不像「本机 / 手填主机名」那样二选一：那两格里有一格是默认值，这两格都是显式选择。

**闸门**：净增 8 条（`internal/modules/mssql_profiler/target_db_test.go`，新文件），复用 6.6.1 的
`toolbarHarness`（进程内 `input.Router`、Press/Release 跨帧、不用 `t.TempDir()`）。

| 闸门 | 钉住哪一句 |
|---|---|
| `TestDatabaseOptionsFromEvents` | 候选怎么长出来：六行表（无事件 / 全无库名 / 乱序 / 大小写重复 / NUL+零宽填充 / 中文码位序） |
| `TestTargetDatabaseMatchRules` | 这一档的判据八行：哨兵放行、前缀不算命中、无库字段被请出去、填充不影响命中 |
| `TestTargetDatabaseAndAdvancedCompose` | 上面第②条合取口径（两格都说话时都要满足） |
| `TestMSSQLTargetDBOptionsFollowEventsAndClick` | **主闸门**：候选跟上事件 → 真点开下拉 → 真点到那一行 → 只剩该库的行 → 点回哨兵全回来 |
| `TestMSSQLTargetDBPickSurvivesNewDatabase` | 新库 AAA 插到正在过滤的 LIS 前面之后，条件仍是 LIS |
| `TestMSSQLTargetDBFallsBackWhenDatabaseVanishes` | 清空后候选缩回一行，且不留一条永远筛不出东西的条件 |
| `TestMSSQLTargetDBRebuildIsCheap` | `sameOptions` 那道早退：候选没变就不换切片（拿 `reflect.ValueOf(...).Pointer()` 比数据指针） |
| `TestMSSQLTargetDBVanishedPickHealsSameFrame` | 落点：库被裁掉的那一帧就得退回哨兵，不能先空一帧 |

**夹具补的两件**：`SelectBox` 补 `Clicked() *widget.Clickable`（`select_box.go:103`，与 `Button.Clicked()`
同形）才扫得出这颗控件的命中区；`pickTargetDatabase` 按「逐格往下探到值真的变成要选的那一档」定位弹层行，
因为 `revealTargetDB` 扫到的命中点落在框内哪一像素是不定的，按 `offsetY + 行高` 直接算首行中心会跟着偏。
`pickTargetDatabase` 开头有一句「还没点值就已经是它 ⇒ 直接 fatal」的防恒绿断言。

**七处负对照逐条真跑**（脚本 `bash /tmp/negative_controls.sh`：备份源码 → 改坏 → 跑指定闸门 → 还原）：

| # | 改坏 | 结果 |
|---|---|---|
| N1 | 按下标恢复选中 | 红在「新库 AAA 插到前面后，过滤条件被换成了 "HIS"」 |
| N2 | 撤掉 `sameOptions` 早退 | 红在「候选内容没变却重建了一遍选项表」 |
| N3 | 整笔不调 `syncTargetDatabases`（回到写死一项） | 红在「候选没跟上事件: "全部数据库"」 |
| N4 | 空库名也收进候选 | 红在「全是无库字段的事件也只剩哨兵：got ["全部数据库" ""]」 |
| N5 | 比较时不裁事件那一边 | 红在「XEvents 的 NUL 填充不影响命中：判定 false」 |
| N6 | 哨兵当成真库名（**正是报回的那个形状**） | 两条红：「哨兵放行一切 判定 false」＋「默认可见行 = []」 |
| N7 | 落点挪到 `refreshRows` 之后 | 红——且红得比预想更早：`rowsDirty` 已被 `refreshRows` 清掉，重建整个不再跑 |

**没动的三处**：① Oracle 跟踪页**没有**这颗控件（全仓库再无第二处「单项且哨兵自指」的下拉，
`grep NewSelectBox([]string{` 的其余命中项都是真候选表）；② 两页「本机」勾选框的默认态不对称
仍等拍板（§6.6.2 遗留）；③ 高级筛选面板的同根因留口已在 `1.14.1+ui` 收掉，这一轮没再碰。

#### 6.6.5 勾选框点完那一圈「取消不掉」的背景：material 把持焦当悬停画（2026-09-25，第一轮 `1.15.1+ui`／第二轮 `1.15.2+ui`）

报回原话：「程序里所有的按钮，取消勾选之后背景多一圈背景，再就取消不掉背景了。把按钮周围一圈的
灰色背景去掉。」（附 `1.13.0+ui` / windows-386 截图，红框圈住 SQL 跟踪工具栏最右那颗「滚屏」，
勾选框底下一圈淡蓝椭圆。）

**这一圈不是勾选框的状态，是一笔没人收回的焦点**。三条 vendored 事实拼起来就是它：

- `third_party/gioui/widget/material/checkable.go:43-57` 画一颗直径 `26dp×4/3 ≈ 34px` 的椭圆，
  颜色 `MulAlpha(IconColor, 70)`（27% 蒙色），只在 `hovered == true` 时画；
- `material/checkbox.go:38` 传进去的那个 `hovered` 是 `c.CheckBox.Hovered() || gtx.Focused(c.CheckBox)`
  ——**持焦与悬停被当成同一件事**（开关同形，`switch.go:101`）；
- `third_party/gioui/widget/button.go:157-160` 的 `Clickable.update` 在 `gesture.KindPress` 且
  `e.Source == pointer.Mouse` 时执行 `key.FocusCmd{Tag: t}`，把焦点抢到自己身上。

于是鼠标按下去之后焦点就留在勾选框上，没有任何人归还，那圈椭圆跟着「持焦」一直点亮。用户说的
「再就取消不掉」正是这里：**它不挂在 `Value` 上**——再点一次只是把勾去掉，焦点照样留着；只有点了
界面别处把焦点带走才消失。截图里那一格是**未勾选**态却照样带圈，因为圈与勾本来就无关。

**改法**：新增 `internal/ui/components/checkbox.go`，把勾选框与开关收在一处，`layoutCheckable`
（:55）在被包控件排完版之后、**本帧被指针按住**（`b.Pressed()`）时调用既有的 `releaseClickFocus`
（`button.go:29`，与 §3.13 动作控件同一口径）把焦点还给最近持焦的输入框。命令必须在被包控件之后发：
同一帧里后发的 `FocusCmd` 赢，而那次抢焦点的命令正是被包控件在排版里发出去的。全仓库 9 处调用点
（8 勾选框 + 1 开关）一起改走它：`api_client/view.go:783`、`mssql_profiler/view.go:467,707`、
`oracle_profiler/view.go:403,411`、`settings/global_settings.go:1373`、`settings/view.go:106,1008`、
`sql_query/exec_procedure_view.go:750`。

**三个都不是顺手能改出来的取舍**：

1. **归还而不是清空**。§3.13 那版动作控件的修法就是它：直接清空焦点，F5、Ctrl+Space 这类快捷键
   会一起失去接收者。归还对象由 `KeepFocusHome`（`button.go:40`）逐帧登记，只登记本帧真正持焦的输入框。
2. **闸门选在 `Pressed()`，不选在「值翻转」**。键盘那条路只置 `widget.Clickable.pressedKey`
   （`widget/button.go:190`），不碰 `gesture.Click.pressed`（`gesture/gesture.go:178,243`），
   所以 `Pressed()` 分得开「鼠标点的」与「键盘激活的」。按「值翻转就归还」写会一并废掉键盘那条路
   （负对照 N2 就是它）。当前副本没有 Tab 焦点遍历（`key.NameTab` 只出现在 SQL 编辑器与终端自己的
   按键过滤里），焦点落到勾选框的唯一途径就是点击 ⇒ **这句话第一轮只说对了一半**：焦点那半确实不再
   点亮那一圈，可同一个 `hovered` 形参的另一半（悬停）第一轮没碰，指针停在那一格上时圈照样画——第二轮
   因此而来，见本节末尾。键盘分支留着，是给以后真加遍历时不踩回来——那圈椭圆本来是键盘用户唯一的焦点指示。
3. **不动 vendored Gio**。去掉那次 `FocusCmd` 会连带改变指针派发：§3.13 那一次就实测过，删掉
   `KindPress` 分支里的它，`TestSchemaTreeDoubleClickExpandsCategory`／`TestSchemaTreeDoubleClickStartsLoad`
   随即失败（第十一节 09-21 那条记着全过程）。影响面远超这一圈，故 `third_party/` 本轮一字未改。

`CheckBoxStyle` 的零值刻意等于 material 默认档（墨色 `Palette.Fg`、字号 `TextSize*14/16`），所以
api_client 那处无标签、设置页两处默认档的调用点画出来逐像素不变；Oracle 页 `unit.Sp(10.5)` 那处
非 token 字号原样带过去——它本来就是 §6.6.2 记在案的待拍不对称，不在这一轮顺手改。

**闸门净增 4 条**（`internal/ui/components/checkbox_focus_test.go`，新文件，复用 §8.3 规定的
`routerHarness`：进程内 `input.Router`、Press/Release 跨帧、不用 `t.TempDir()`）：

| 闸门 | 钉住哪一句 |
|---|---|
| `TestCheckBoxPointerClickReleasesFocus` | 真点一下：值翻了、焦点不在勾选框上、且**归还给了最近持焦的输入框**（不是被清空） |
| `TestCheckBoxKeyboardActivationKeepsFocus` | 反向闸，防修法过头：焦点经 `FocusCmd` 落到勾选框时，空格仍能翻转它，且焦点必须留着 |
| `TestSwitchPointerClickReleasesFocus` | 开关同一件事（`switch.go:101` 与勾选框共用那条「持焦即悬停」） |
| `TestNoRawCheckableCallSites` | 「程序里**所有的**」这一句的范围：走一遍仓库源码，任何非测试文件里再出现 `material.CheckBox(`／`material.Switch(` 就红并列出文件名——新调用点绕过封装不会让上面任何一条变红 |

命中区不写死坐标：`reveal` 逐格扫 `b.Hovered()` 找出真正点得着的那一点，扫不到直接 fatal。

**四组负对照逐条真跑**：

| # | 改坏 | 结果 |
|---|---|---|
| N1 | 撤掉 `layoutCheckable` 里那句 `releaseClickFocus` | 勾选框与开关两条指针闸门红（「焦点留在勾选框上——material 把持焦当悬停画…」）＋两条像素闸门红 |
| N2 | 改成「值翻转就归还」 | 只有键盘闸门红，红在「键盘激活之后焦点被交还了」；两条指针闸门照旧绿——这正是 `Pressed()` 与「翻转」的分岔点 |
| N3 | 改成每帧无条件归还 | 键盘闸门红得**更早**：`FocusCmd` 根本落不到勾选框上（同一帧末尾就被自己收回），说明归还时机必须挂在按住那一帧 |
| N4 | 重新引入一处裸 `material.CheckBox(` | 源码扫描闸门红。它在改调用点的过程中就先红过一次：如实列出 6 个文件，改完才绿 |

**像素闸门补两处**（`cmd/themecheck` 的 `checkableHaloShots`）：焦点归还没还这件事，布局层只能证到
「焦点不在控件上」，而用户看的是那圈椭圆画没画。三帧对照——静止 / 键盘持焦 / 鼠标**勾上再取消**
（用户报的正是取消勾选之后那一圈还在）。指针特意停在远处，把悬停这条干扰项排除，帧上出现的环
只可能来自焦点。采样点也不写死：`maxDiff` 在椭圆盒子里找静止帧与持焦帧色差最大的那一点（暗色实测
(52,69) 差 119、亮色 (56,68) 差 32），再断言「点完两下」那一帧在同一点回到静止色（`#08090D` /
`#F8FAFC`）。色差不到 `haloRingMinDiff=8` 就直接 FAIL 并跳过，不让「与静止同色」假绿。亮色两帧
存成 `checkbox-halo-on.png` / `checkbox-halo-off.png`。`themecheck` 因此从 93 项 / 19 图变成
**97 项 PASS / 0 FAIL / 21 图**。

**没动的两处**：① 动作按钮（`components.Button`）本就按 §3.13 归还焦点，这一轮没重复改；
② `material.Slider` 既不读 `gtx.Focused` 也不读 `Hovered`（`slider.go` 里两者都没有），
全仓库再无第三处「持焦即悬停」的控件——`grep "Hovered() || gtx.Focused"` 在 vendored material
里只命中 checkbox / switch / button 三处，前两处本轮收口，第三处早就由 `components.Button` 兜住。

**基线同源**：`db_ops_studio` 里裸调用点一个不少（`api_client/view.go:634`、`mssql_profiler/view.go:507`、
`oracle_profiler/view.go:373,381`、`settings/global_settings.go:1204`、`settings/view.go:748`），
且没有 `components/checkbox.go`，所以那一圈在基线上同样点完就去不掉。基线只有 6 处（副本 9 处），
差额是 `1.14.0+ui` 的「本机」勾选框与存储过程弹窗那两处副本独有的控件。**回补需另行授权**。

##### 6.6.5-b 第二轮：撤掉焦点之后，那一圈还在（`1.15.2+ui`）

第二次报回原话：「按钮的背景还是没去掉，再排查一下」。两条原因各自独立，第一条即便成立也解释不完：

1. **用户手上那个产物不含第一轮的修复**。报回所附截图的状态栏是 `1.13.0+ui`，带焦点归还的构建要到
   第一轮收尾时才产出——先排掉这一条，再往下看。
2. **第一轮只撤掉了同一个形参的一半**。`checkable.layout` 收到的 `hovered` 是「悬停 **或** 持焦」取或
   之后合成的**一个** bool（`material/checkbox.go:38`），落笔只看它（`checkable.go:43-57`）。归还焦点
   只让 `Focused()` 那一半恒假，**指针还压在那一格上时 `Hovered()` 照旧为真**——而「刚点完」正是指针
   必然还在上面的一刻。用户视角与修之前没有区别：点一下，圈在；抬手，圈还在。
3. **开关还有第二种圈，跟焦点无关**。`material/switch.go:70-82` 按 `b.History()` 里每一次按下补一枚
   44dp 墨盘，而按下记录要**满一秒之后**才从 history 剪掉（`widget/button.go:117-126`）；设置中心没有
   自绘循环，点完「退出确认」之后再没有新帧 ⇒ 那枚灰盘就一直留在最后一帧上。收回焦点对它毫无作用。

**为什么只能自己画**：那颗椭圆的判据与落笔都在 `checkable.layout` 内部，而 `checkable` 是**非导出**结构
（`type checkable struct`），外面既拿不到那个 bool、也没有开关能关掉那一笔；应用层唯一剩下的杠杆是
**换一种画法**。改 `third_party/` 又是上面取舍 3 已经否掉的那条路。于是 `internal/ui/components/checkbox.go`
从「包一层 material」改成**照抄 material 的几何与配色、只撤掉那几行落笔**：

- `layoutCheckIcon` 抄 `checkable.go:32-85`，撤掉 43-57 那一笔。34dp 的命中盒**留着**：撤掉它会让 9 处
  调用点的标签各左移 8px、跟踪页工具栏的折行判定跟着变——那是另一件事，不在这一轮顺手改。
- `layoutSwitch` 抄 `switch.go:41-131`，撤掉 70-82（按下墨盘）与 98-104（悬停/持焦圆盘）。轨道、手柄
  阴影、手柄与 40dp 命中区的层级与内缩原样保留，连回报尺寸 `Pt(36,20)`（不是命中区的 40×40）也照抄——
  设置页那一行按它排版。
- `material` 依赖的 `internal/f32color` 是内部包（import 不进来），`mulAlpha`/`disabledColor`/
  `mixColor`/`approxLuminance` 逐式抄成本地版，好让停用档的墨色与换封装之前相同。
- 抄的代价写在文件头：**会随 material 改版漂移**，所以每处抄的落点都标了 vendored 原文件行号，并由
  `checkbox_focus_test.go`＋`cmd/themecheck` 两处闸门钉住「抄没抄歪」。第一轮的 `releaseClickFocus`
  **留着**，但它管的已是另一件事：`Clickable` 的键盘分支会把落在焦点上的 Return/Space 折算成一次点击
  （§3.13 那条口径），与这一圈再无关系。

**闸门净增 2＋4**：

| 闸门 | 钉住哪一句 |
|---|---|
| `mssql_profiler.TestToolbarScrollCheckboxDoesNotKeepFocus`、`...LocalMachineCheckboxDoesNotKeepFocus` | 在**真视图**上点「滚屏」「本机」：值翻了、指针仍在框上、焦点不留在勾选框上。为什么组件级夹具不够——跟踪页那两颗先被 `components.NaturalWidths` 排版两遍，而它跑在 `gtx.Disabled()` 下（`wrap.go:22`），命令被丢弃 ⇒ 测量那一遍既不翻值也不抢/还焦点。这件事只有点真布局才证得明 |
| `themecheck` 每模式 `:drawn` | 正对照：勾与不勾两帧在整盒上的最大色差 ≥ `haloRingMinDiff=8`（实测暗 222／亮 211）。没有它，「三帧都与静止同色」会因为整格压根没画而恒绿 |
| `themecheck` 每模式 `ring-hover`／`ring-focus`／`ring-uncheck` | 悬停帧、持焦帧、取消勾选帧各自与静止帧**整盒**（36×36）最大差 ≤ `haloMaxAllowedDiff=2`。第一轮只量「与静止同色」的那一条被拆成三条，因为要撤的是三种来源 |

`checkableHaloShots` 重写为 `checkableRingShots`（五帧：静止／指针压在框上但**不按下**／键盘持焦／勾上／
取消）。悬停那帧有两处夹具坑：`Hovered()` 要**再排一帧**才为真（Enter 下一帧才派发），所以 `Move` 之后连排
两帧；夹具自己断言 `box.Hovered()` 为真且 `box.Value` 为假，不满足就报 `:setup` FAIL，而不是让三条 `ring-*`
假绿。`themecheck` 因此 **97 → 101 项 PASS / 0 FAIL / 21 图**，亮色两帧改存 `checkbox-hover.png`／
`checkbox-checked.png`（第一轮的 `checkbox-halo-on/off.png` 不再产出）。

**先红后绿**：换掉画法之后、改闸门之前，旧的那条正对照立刻在深浅两板各红一次（`[FAIL] halo-dark:ring-on`
持焦帧与静止帧只差 0(<8)、`halo-light` 同）——「只差 0」就是一圈不再被画出的直接证据，其余断言照旧全绿。

**负对照 N5（这一轮的关键）**：把 `checkable.go:43-57` 那三行原样抄回 `layoutCheckIcon`，判据也照抄 material
的 `b.Hovered() || gtx.Focused(b)`，然后跑闸门：

| 断言 | 结果 | 说明 |
|---|---|---|
| `halo-dark:ring-hover`、`halo-dark:ring-focus` | **红**，(52,69) 与静止帧差 119（>2） | 正是第二轮要抓的那两种来源 |
| `halo-light:ring-hover`、`halo-light:ring-focus` | **红**，(56,68) 差 32 | 浅色档同一件事 |
| `:ring-uncheck`（两模式） | 照旧**绿**，差 0 | 焦点已归还且指针移开 ⇒ 三条 `ring-*` 是三个不同探针，不是同一件事抄三遍 |
| `:drawn`（两模式） | 照旧**绿**，222／211 | 红不是因为整格没画 |

从备份撤回后 8 条 halo 断言全绿。N1–N4（第一轮那四组）在这一轮仍然逐条成立。

**顺带改掉的一处口径**：`TestNoRawCheckableCallSites` 的注释补了一句——它认的是 `material.CheckBox(`／
`material.Switch(` 这两条调用式，而封装现在自己落笔、已经不含它们，所以豁免 `checkbox.go` 那句只是防御性的。

**版本号为什么走 1.15.2 而不是复用 1.15.1**：`1.15.1+ui` 的产物已构建过（x64 32,012,800 B /
`2daa7f01…1d5629b0`，x86 24,401,408 B / `ffa22694…8de9b3a1`，`sha256sum` 现算；两份里
`grep -a -c -F "1.15.1+ui"` 各得 2、`"1.15.0+ui"` 各得 0），虽然从未交付到用户手上，仍按 §8.4 递增一档 PATCH
——一个版本串只对应一份字节，否则 `bin/` 里会同时留着两份都自报 `1.15.1+ui` 的产物（覆盖构建还会留下
`DbOpsStudio-x86.exe~`），审计时会分不清现场跑的是哪一份。1.15.1 那两份不进第九节产物表（那张表记的是
交付档），哈希抄在这里备查。

**实机读法变了，见 §10.3**：勾选框与开关**不再有悬停反馈**——这一圈本身就是 material 唯一的悬停档，
用户要「去掉周围一圈灰色背景」，去掉的就是它。若现场判读成「划过去没反应了」，改法是给悬停单独加一档
背景（例如 34dp 盒子换成 `HoverControl` 圆角底），而不是把焦点还回来。

**基线**：第二轮之后要回补的不再是「一行归还」，而是整个画法（9 处 → 基线 6 处裸 `material` 调用，且基线
上那一圈含悬停档原样存在）。**回补需另行授权**。

### 6.7 Phase 6：按原型 1:1 换肤明细（仅存在于副本）

原型 `db_ops_studio_complete_suite.html` 共 9 个 `view-*` 分区，与副本模块的对应关系：

| 原型分区 | 副本模块 | 落地要点 |
|---|---|---|
| `view-config` | `internal/modules/settings`（凭据配置页） | 44dp 工具栏 `Band`；左侧 Profile 列表 36dp 小标题 + 右边框细线；右侧表单 `Inset{Pad16}` + `Card` |
| `view-settings` | `internal/modules/settings/global_settings.go` | `ColorSurface` 铺底；顶部 36dp 标题带；左树 `ColorSurfaceContainerLow`（`Min.X=settingsSectionWidthMin`）+ `FillRect` 右边线；右详情 `ColorSurface`；底部 24dp 状态带 |
| （Phase 6 时无此分区） | `internal/modules/home` | 副本独有的首页总览，原型只有 9 个 `view-*`（无 home）。仅同步视觉语言：44dp 标题带 → `Inset{Pad16}` 内 KPI 行（`metricCard`：`ColorSurfaceContainer` + `RadiusLg` + `FontMetric 20` 等宽大数字）→ 面板（`Band(PaneTabHeight)` 标题带 + `Inset{Pad12}` 主体）。**2026-09-23 起本行只描述换肤那一轮**：该视图已按 `view-bench` 整块重构，见下表与 6.8 |
| `view-sql` | `internal/modules/mssql_profiler` | 44dp 工具栏 `Band`、筛选条 `Band(ButtonHeightMini+Pad12)`、32dp 详情页签带 `Band`；事件表平面化；「耗时(ms)」列 `DurationHeat` |
| `view-ora` | `internal/modules/oracle_profiler` | 44dp 工具栏 `Band` + 32dp 详情页签带 `Band`；会话表平面化；「耗时(ms)」列 `DurationHeat`（1500ms 满格、>800ms 琥珀档） |
| `view-query` | `internal/modules/sql_query` | 36dp 页签栏 `Band(TabBarHeight)`（溢出菜单弹出点 `Offset(x=宽, y=36dp)`；无页签时只留「+」，执行条以下换成整块 `ColorSurface` 背景，见 6.3.3）；40dp SQL 执行条 `Band(ExecBarHeight, ColorSurfaceContainer)`；左侧对象树 `ColorSurfaceContainerLow` + 搜索行 + `border-r`；编辑器 `ColorEditorSurface`；结果区 32dp 页签带 + 平面 Grid + 24dp 状态带 |
| `view-api` | `internal/modules/api_client` | 44dp 工具栏 `Band` + 3 处分区小标题 `Band`；请求/响应分栏平面化；状态码走徽章语义色 |
| `view-ssh` | `internal/modules/ssh_terminal` | 44dp 主机/连接工具栏 `Band`；终端表面 `ColorTerminalSurface`；底部快捷命令条用 `Min.Y=QuickBarHeight` + `FillRect` **顶**边细线（原型是 `border-t`，不能套自带 `border-b` 的 `Band`）；SFTP 列表平面化 |
| `view-format` | `internal/modules/format` | 44dp 工具栏 `Band` → 32dp 面板小标题带（右端"N 字符"或状态文字，错误态 `ColorError`）→ `ColorEditorSurface` + `Inset{Pad12}` 编辑器，占位符 `ColorOutline` |
| `view-bench` | `internal/modules/home`（2026-09-23 落地） | Phase 6 那轮按「无对应模块」搁置，后经 6.8 四条口径批准重构：KPI 四卡（`Band` 标题带 + `metricCard`）→ 纳管资产卡网格（★ 收藏 / 快捷入口按类型路由）→ 阻塞链面板（只读 + 跳转，无 KILL）→ 本次会话事件流（`MergeFeed`，「另有 N 条」收口） |

**刻意未做（遵循"设计图中没有的功能先放置"）**：

- `view-bench` 的集群态势大盘里三样东西**至今仍未做**，口径见 6.8 第 5 小节拍定结果：环境切换器（无「环境」实体，
  Profile 只有实例级连接信息）、健康度脉冲与 QPS/等待趋势线（无时序采样，不造假数据）、⌘K 命令面板。
  2026-09-23 之后已落地的是四带本身（数字只画真拿得到的，无源处显示「未采集 · 原因」）。
  首页因此只沿用原型的卡片语言，不加趋势线。
- 原型格式化页的"输入 / 输出"双只读编辑器——新增第二个 editor 需要新的状态与数据流，属功能改动而非换肤。
- 图形化执行计划、阻塞关系图——保留既有文本/树形实现，只同步配色与密度。

**零侵入校验**：本次换肤未改动任何 channel 收发（`drainLoadResults`、`drainExportResults`、
`drainAliasResults`、`drainSSHFolderResults` 等）、goroutine 生命周期、互斥锁与数据库访问；
`gtx.Execute(op.InvalidateCmd{})` 的调用点、按钮回调与 `switchCategory`/`applyTheme` 流程逐行保持原义，
改动全部落在 `Layout` 包装层与常量引用上。

**像素级回归**：`cmd/themecheck` 用离屏窗口渲染全部模块，输出 `%TEMP%\module-<name>.png` 共 8 张模块截图，
另有 `themecheck-dark`、`themecheck-light`、`grid-heat`、`grid-autofit`、`grid-sort`、`grid-filter`、
`grid-cell-selected`、`grid-cell-hover`、`dropdown-hover`、`tab-strip-tiers`、`bench-chain` 十一张整窗/局部图
供人工比对，并对一批采样点做断言（深/浅双主题的窗口底、一级/二级容器、品牌色、
边框细线、状态色、终端与编辑器表面、自适应列宽的分隔线右端落点、排序列表头的主色笔画、
列筛选的主色短带与浮层底色，
以及对象浏览器标题行动作按钮与面板右边界的
间距——`gio.Flex` 占位回报 0 宽会让按钮静默左移，见 3.9）。深/浅两板各 5 项断言取自**带合成指针输入**的
下拉渲染（静止/悬停/选中三档 + 换行后上一行退档），见 3.12。半透明叠加层按 3.9 的说明只断言
"与背景可区分"。**断言项数与截图张数只在 8.3 报当前值**，这里不再抄一份，免得每轮加断言都要三处对齐。命令：

```bash
go run ./cmd/themecheck      # 逐条打印 [PASS]/[FAIL]，末尾计数见 8.3
```

---

### 6.8 工作台按原型重构：设计方案与落地结果（2026-09-23，**已落地**）

用户指令「开始按照原型图重构工作台界面」。原型 `doc/db_ops_studio_complete_suite.html` 的
`id="view-bench"` 段（**行 242-784**）与重构前的 `internal/modules/home/view.go`（303 行）**不是同一张界面**：
原型是「全局多集群运维主控台」，重构前是「三张 KPI 卡 + 快捷入口 + 一句空态」。
按本项目的评审节奏（方案先落文档、认可后才改代码，见 `AGENT.md` 与本节末尾），本节先给现状取证与建议落法，
第 5 小节是当时的待拍板清单（**四条口径已逐条拍定，结果写在每条末尾**），
**第 6 小节是落地后的实际形态与闸门**。

#### 1. 原型分了四带（逐带走原型行号）

| # | 原型 | 行 | 内容 |
|---|---|---|---|
| ① | 全局态势栏 | 245-358 | 上行：环境下拉（带健康圆点）+ 资产健康 Pill 组（正常/警告/离线）+ 实时毫秒时钟 + 「全量巡检体检」按钮；下行：4 张指标卡（QPS / IOPS / P99 / 活跃阻塞），前三张带 SVG sparkline 走势，第四张整卡红色告警态 |
| ② | 活跃死锁 / 阻塞拓扑链 | 364-472 | 红框面板；标题条 = ping 圆点 + 「复制排障简报」+「转至 SQL 跟踪」；正文按事件列出 ROOT BLOCKER（SPID/用户/主机/锁类型 + 语句）与级联挂起会话，每事件配「终止阻塞源 (KILL 54)」+「深入诊断」 |
| ③ | 常用纳管实例矩阵 | 475-661 | 「(4 / 16 实例在线监控)」+「管理全部资产」；4 列卡片：状态点、名称、引擎徽章、地址、**两条水位条（CPU/内存）**、底行指标（连接池 / 等待事件 / 复制延迟 / SSH 在线）+ 2 个动作按钮 |
| ④ | 发射台 + 审计事件流 | 664-781 | `grid-cols-12`：左 5 列「运维快捷发射台」（2×2 四张带图标底色的卡 + 「⌘K 快速唤醒」+ 底部「DDL 防误触」护栏条）；右 7 列「最近运维排查与审计事件」（时间戳 + 引擎徽章 + 语句 + 结果，`max-h-48` 内滚 + 「导出审计」） |

#### 2. 现状逐带对照（`home/view.go`）

- ① **缺**：现在只有一条 36dp 标题带（`layoutTitle` 行 117-138，三个图标按钮）与三张 KPI 卡
  （`layoutMetrics` 行 140-177）。KPI 里「已连接会话」是**写死的 "0"**（行 147），`StatusText` 同样写死
  「已连接会话 0 个」（行 89-95）。
- ② **完全没有**。
- ③ 只有资产总数，没有逐资产卡片，也没有水位条。
- ④ 「快速开始」三行（`quickStart` 行 214-224）+「常用操作」四按钮（`commonActions` 行 271-280）
  ≈ 发射台的四个动作，但**没有 2×2 卡形、没有 ⌘K、没有护栏条**；「历史查询」（`layoutHistory` 行 294-303）
  是硬编码字符串「暂无近期慢 SQL / 异常记录」，**没有数据源**。

#### 3. 挡路事实（以下每条都在 2026-09-23 用 grep/Read 亲眼核对过行号）

1. **指标没有来源，不是「没接线」**。仓库里不存在任何 CPU / IOPS / QPS / P99 采集：MSSQL 抓到的
   `TraceEvent` 只有 `DurationMS/CPU/Reads/Writes/ErrorNo/Severity`
   （`internal/modules/mssql_profiler/engine.go:30-51`，**无等待/阻塞列**），Oracle 侧的
   `seconds_in_wait/wait_class/blocking_session` 只在轮询 SQL 里（`oracle_profiler/engine.go:273-274,362-364,460-461`），
   且**只有 TNS 嗅探跑起来才有的数据**。所以 ①下行 4 张卡与 ③ 的水位条按原型逐格画，只能画成**假数字**。
2. **阻塞拓扑链：Oracle 半边是现成的，MSSQL 半边要新写直连查询**。
   `oracle_profiler/blocker.go:4/11/36`（`BlockerNode`/`BuildBlockerTree`/`Flatten`）已经在按
   `blocking_session` 构链；MSSQL 只有死锁 XML 解析（`mssql_profiler/deadlock.go:32,65-121`），
   **没有** `sys.dm_exec_requests` 的阻塞链查询。要做 ② 的 MSSQL 那一半＝新增一条直连 SQL 能力，
   并且要按驱动类型映射闸门实机验（见记忆「数据库驱动类型映射与实机闸门」）。
3. **审计事件流有库无接线**。`internal/db/history.go` 是完整的：`OpenHistoryStore`（行 38）、
   schema（行 57-73）、`Insert`（行 76）、`Query(kind,limit)`（行 89）、三种 kind（行 14-18）——
   但**全仓库零个生产调用点**（`grep OpenHistoryStore|HistoryStore` 只命中定义与本文件），
   API 历史只在内存（`api_client/view.go:74,101,1173`），SQL 查询侧连内存历史都没有。
   本文第 34 与 83 行却写着「写入 `history.db`」——**文档比代码乐观，这一处要么补接线要么改文档**，
   认可清单里单列。另注意第〇节红线：两份产物共用 `%APPDATA%\DBOpsStudio2026\`，
   真接 `history.db` 之前得先确认不会两边同时写。
4. **③ 的「常用/置顶」有数据模型、零消费**。`AppSettings.Favorites` 的注释直接写着「工作台置顶展示」
   （`internal/config/appsettings.go:30-31`），`IsFavorite`（行 52-60）/`ToggleFavorite`（行 62-78）都在，
   但 `grep IsFavorite|ToggleFavorite` 显示**除自身测试外无人调用**。也就是说这一带是「等的就是工作台」的既有半成品。
5. **⌘K 没有落点**。`internal/ui/layout/shell.go` 里没有任何键事件（`grep "key\."` 零命中），
   切页只有 `s.Active = ModuleX`（行 164-176 的工作台回调装配、行 355-360 的导航点击），
   带参跳转只有一条既有通路：`OnOpenQueryProfile → queryView.OpenWithProfile`（行 168-171）。
   做「快速唤醒」＝新建全局键分发 + 命令面板浮层，比工作台本身还大一截。
6. **UI 基座缺两件**：`components` 里没有折线/Sparkline（`grep Sparkline` 只在 `ssh_terminal/palette.go:52`
   注释里作为规划出现），水位条只有 `HeatCell`（`components/heat_cell.go:71`）与传输用的
   `material.ProgressBar`（`ssh_terminal/view.go:3036`）。徽章 `Badge`（`badge.go:14-61` 四态）与
   胶囊 `NewChip`（`chip.go:28`）可直接复用；色板 token 齐（`theme/palette.go:17-79`，含 Success/Warning/Error/Info
   三件套与只准可视化用的 Cyan/Purple）。

#### 4. 建议落法（按带；口径＝**布局 1:1 照原型，数字只画真拿得到的**）

- **① 态势栏**：形状照原型（上行 pill 组 + 时钟 + 一个动作按钮，下行四卡）。取真值的部分：
  资产总数与「按引擎分的正常/未知」由 `config.LoadProfiles()`（`profile.go:37-60`）现算；
  已连接会话数改为**真值**——给 `ssh_terminal.Workspace` 加一个只读计数方法（它内部已在数
  `phase == phaseConnected`，见 `workspace.go:316-335`，只是没导出），Shell 每帧把三个模块的运行态
  汇成一个快照注进 home（同一条 2s 节流的采样通道，见 `shell.go:149-162`，不新起 goroutine）。
  QPS/IOPS/P99 三卡在无采集时显示**「未采集」+ 一句为什么**，不写假数字；sparkline 一并留空态。
  第四卡（活跃阻塞）等 ② 落地后接真值。时钟是真时钟（`time.Now`），但**不为此每秒重绘整窗**——
  时钟文本只在 home 那一格被 `invalidate` 驱动，或干脆 1s 粒度并说明代价。
- **② 阻塞链**：一期做**只读展示 + 两个跳转**（「转至 SQL 跟踪」→ `ModuleMSSQL`/`ModuleOracle`，
  「深入诊断」同理），数据来自两个跟踪引擎的既有会话表与 `BuildBlockerTree`。**「KILL 阻塞源」按钮一期不做**：
  它是对生产库的破坏性远端动作，放首页且没有确认/审计/权限门槛，风险与这一屏的价值不成比例；
  真要做，方向是「走既有确认弹窗 + 写进审计流」，另立一条待拍板。
- **③ 实例矩阵**：这一带是全案里**唯一「数据完全真实」**的——卡片来自 `LoadProfiles()`，
  「常用」置顶来自 `Favorites`，引擎徽章来自 `ProfileType`，地址行来自 `Host/Port/Database/Service`。
  水位条一期换成真东西：该资产的跟踪是否在跑（MSSQL `Engine.Running()` `engine.go:222`、
  Oracle `TNSProxy.Captured()` `tnsproxy.go:132`）、SSH 是否有活动会话、最近一次查询耗时（若 ④ 落地）。
  ★ 收藏切换是一颗新按钮（`ToggleFavorite` 已在，等消费点）。
- **④ 左半（发射台）**：纯样式重构，四个动作与 `OnNewQuery/OnGoTrace/OnGoFormat/OnGoSSH` 现有回调一一对得上
  （`shell.go:164-176`），照原型画 2×2 卡。**「⌘K 快速唤醒」一期不做**（见第 3 节第 5 条：那是新基座能力）。
  护栏条只画**真实状态**（如「DDL 确认已开启」当且仅当设置里真开了；现在只有 `ConfirmOnExit` 这类），
  「校验凭据」那颗按钮指向主密钥/加密存储状态——`config/secretstore.go:12,34` 能给出「加密存储可用」这一条真话。
- **④ 右半（审计流）**：先接**内存版**（各模块已有的运行态事件，跨模块只读聚合，重启即清、界面上写明「本次会话」），
  落 `history.db` 的那一步是**单独一件有代价的事**（要动 SQL 执行与 API 发送两条业务路径 + 双产物共写问题），
  放认可清单里让用户拍。
- **随附**：`home` 目前只 import `config/components/icons/theme`（`view.go:12-15`）。要读三个模块的运行态，
  **方向定为「Shell 每帧把只读快照喂给 home」**（`home` 不 import 业务模块），
  避免 `home → mssql_profiler/oracle_profiler/ssh_terminal` 的反向依赖把基座搅成一团。
  内存按 <500M 红线：新增的是常数级快照结构 + 一屏卡片，不引入按事件增长的切片。

#### 5. 待拍板清单（2026-09-23 已逐条拍定，结果写在每条末尾）

1. **口径**：布局 1:1 照原型，**数字只画真拿得到的**，无源处显示「未采集」而不是原型的演示值。
   → **认可**。所以 ① 的三张走势卡与 ③ 的水位条一期都是空态，验收时不要把它判成「没做完」。
2. **① 的四张指标卡**：a) 一期「未采集」空态（推荐）；b) 现在就去写 MSSQL/Oracle 的采集 SQL（新的直连能力 +
   实机闸门，工期明显变长）；c) 撤掉下行这四卡，只留上行。 → **选 a**。采集能力另立项。
3. **② 阻塞链**：a) 一期只读 + 跳转，不给 KILL（推荐）；b) 连 KILL/断开一起做（必须配确认弹窗与审计写入）。
   → **选 a**。破坏性远端动作一期不上首页。
4. **④ 审计流的数据落点**：a) 内存版「本次会话」（推荐，先让这一带有真东西）；b) 直接接 `history.db`
   （真审计、跨重启，代价＝改两条业务执行路径 + 双产物共写问题 + 本文第 34/83 行那句描述从此成真）。
   → **选 a**。`history.db` 仍是「有库无接线」，第 83 行已按现状改成真话。
5. **一期范围里不做**：⌘K 全局命令面板、环境/集群这一层实体（仓库里只有平铺的 `ConnectionProfile`，
   没有 Environment 概念，新建它等于改配置存储格式＝按 8.4 判 **MAJOR**）。 → **确认都不做**。
   原型的「环境」下拉与「⌘K 快速唤醒」文字在一期界面里**不出现**，不画成 disabled 占位。
6. **版本档位**：这一整包是新增用户可见能力 → **MINOR**（`1.5.0+ui` → `1.6.0+ui`）。
   若第 4 条选了 b（改了存储行为），仍不必升 MAJOR：`history.db` 不是既有读回格式。 → **按 MINOR 走**。

#### 6. 落地结果（2026-09-23，代码已改）

四条口径全部按第 5 小节的拍板执行。下面是实际落点，行号均为改动后核对过的位置。

**文件与职责**

| 文件 | 行数 | 职责 |
|---|---|---|
| `internal/modules/home/snapshot.go` | 199（新增） | 纯数据层：`FeedLimit`(16)、`AssetCard`(20)、`Chain`(42)、`FeedEvent`(53)、`Snapshot`(65)、`assetOrder`(79)、`ChainOrder`(95)、`healthCounts`(103)、`MergeFeed`(117)、`EngineBadge`(128)、`CardFromProfile`(149) |
| `internal/modules/home/view.go` | 865（重写） | 四带渲染。`feedRows=6`(23)、`assetCols=4`(26)、`StatusText`(105)、`metricSpecs`(214)、`metricValue`(293)、`layoutChains`(312)、`assetHead`(528)、`assetWidgets`(633) |
| `internal/ui/layout/workbench.go` | 359（新增） | 跨模块装配。限流与回调 `syncWorkbench`(31)/`toggleAssetFavorite`(50)，纯函数 `buildWorkbenchSnapshot`(102) 及其分料 `assetCards`(123)/`oracleChains`(154)/`mssqlDeadlockChains`(184)/`workbenchFeed`(275) |
| 四个模块侧 `workbench.go` | 31-58（新增） | 只读访问器：MSSQL/Oracle 的 `Running/ProfileName/CapturedCount/RecentEvents`、Oracle 的 `SessionSnapshot`、SSH 的 `ConnectedTargets`、API 的 `RecentRequests`（`RequestRecord` 是 `sessionHistory` 的**别名**，不是第二个结构体） |
| `internal/modules/oracle_profiler/blocker.go` | 132（重写） | 见下面「修掉的既有缺陷」 |
| `internal/ui/layout/shell.go` | — | 接线：`homeView.OnGo*/OnReload/OnToggleFavorite`(183-197)、`syncWorkbench` 在 `Layout` 里于布局前调用 |

依赖方向没有变松：`home` 仍然只 import `config/components/icons/theme`，**不 import 任何业务模块**；
所有跨模块读取集中在 `ui/layout/workbench.go`，且以纯函数 `buildWorkbenchSnapshot(in, at)` 收口，
闸门直接构造 `workbenchInputs` 就能验，不必先拉起五个模块。

**四带各自的数据源（以及无源处现在显示什么）**

| 带 | 真数据来自 | 无源处 |
|---|---|---|
| ① 态势栏 | Pill 组：`healthCounts` + `Snapshot.Sessions`；四张指标卡：`MSSQLEvents+OracleEvents`、SSH 在线数、资产数、链数 | 没有任何 CPU/IOPS/QPS/P99 采集器，所以「未采集」只写在**大数字位那一处**，副行只写原因（`metricSpecs:212`、`metricValue:291`）；四档共用同一行高，空态不会把卡撑错位 |
| ② 阻塞链 | Oracle：`SessionSnapshot()` → `BuildBlockerTree`；MSSQL：`xml_deadlock_report` → `ParseDeadlockReport` | 两路跟踪都没跑 ⇒ 一句「未采集：…都没在运行」；**没有 KILL**，只给两个跳转图标按钮 |
| ③ 资产矩阵 | `LoadProfiles()` + `AppSettings.Favorites` + 跟踪绑定名 + `ConnectedTargets()` | 原型的两条水位条换成「这一屏此刻有没有人在用它」三态；**没有「离线」档**，因为程序不主动探活 |
| ④ 发射台 + 事件流 | 四个动作复用既有回调；事件流汇 MSSQL 死锁/`error_reported`、Oracle `Status=="BLOCKED"`、API 全部请求 | 普通 `sql_batch_completed` 与 `ACTIVE` 会话**刻意不入选**，否则六行会被刷成滚屏；只存在内存里，界面上写明「退出程序即清空，未写入 history.db」 |

**修掉的既有缺陷：`BuildBlockerTree` 在真机上永远构不出链**

读代码时发现的，不是测出来的：旧实现用 `SessionRow.Key()`（含 `Serial`）在索引里找父节点，
而 `GV$SESSION` 的 `BLOCKING_SESSION` 只给 SID、不给 Serial ⇒ 真机轮询回来的每一行都查不到父，
全部自成链头，② 带在 Oracle 侧恒为空。次生问题：两台互指的真死锁会形成 `A→B→A`，
`Flatten` 顺着递归就栈溢出。现在按 `blockerID{inst,sid}`（`blocker.go:15`）建索引，
父查不到 / 父是自己 / `createsCycle`(107) 判定会成环 ⇒ 该等待自成链头，孩子按 `SecondsInWait` 降序。
回归在 `blocker_test.go`（6 条），其中 `TestBuildBlockerTreeLinksBySIDNotSerial` 在旧实现下必失败。

**三处「代码早就写完、一直没有调用点」的东西拿到了调用点**：`BuildBlockerTree`、
`ParseDeadlockReport`（连带 `SampleDeadlockReport` 从「只有自己的测试在用」变成闸门夹具）、
以及 `AppSettings.Favorites`——`config/appsettings.go:30-31` 那句注释「工作台置顶展示」到这一版才有消费点。

**几条落定时踩到的具体规则**

- **限流**：`workbenchReloadGap = 2s`，且只在 `Active == ModuleHome` 时重算；切页签把 `benchAt` 清零、
  「刷新」按钮与收藏写盘走 `force`。原因是 `config.LoadAppSettings()` 每次调用都读盘，逐帧折快照
  等于把文件 IO 摊进每一帧。
- **链的额度按来源分**：`workbenchChainLimit = 3` 是**每个来源**各三份（`workbench.go:23`），不是合并后统一截断——
  死锁链没有等待秒数、排序恒在末位，统一截断会让 Oracle 链一多就把 MSSQL 死锁整个挤出看板。
- **事件流不套第二层滚动**：内存里留到 `FeedLimit=50`，一屏只画 `feedRows=6`，多出来的报「另有 N 条更早的事件」。
  外层已经是整页滚动，再叠一层就是两个滚动区抢同一个滚轮（见 3.12 同类记录）。
- **收藏星从 14dp 扩到 22dp 见方并补悬停底色**（`assetHead:528`）：14dp 的星紧贴资产名，
  指点落在两像素缝里就不算点它，收藏于是是整页最难点中的动作。
- **态势栏的三枚胶囊与右侧摘要之间补一道 `Pad12` 缝**（`layoutPills`）：`Badge` 只带内衬、不带外边距，
  而摘要那句走 `Flexed(1)` 紧贴其后，实渲染下粘成「0 终端会话资产 3 个 · 收藏 1 个」一句。
  这一处同样是**只有真渲染才看得见**——像素断言全窗扫描都不覆盖它。
- **「推到最右」的弹簧只能写 `gio.Flexed(1, gio.Spacer{}.Layout)`**：Gio 的 `Flex` 按子件**回报**的宽度推进，
  `gio.Flexed(1, … return gio.Dimensions{})` 回报 0，后面的按钮于是静默贴回左边的文字——实渲染里
  「管理全部资产」挤在「(3 个资产 · 0 个已接入监控)」后面（首个命中点 x=262 / 窗宽 1180），
  阻塞链行右侧那截红色等待时长同理。`material.Label` 恰好会把宽度抬到 `Constraints.Min.X`，
  所以「Flexed 里放一句字」能顶开、放空结构体顶不开，这个不对称正是它容易被漏掉的原因
  （3.9 与本仓库的 Gio 不变量条目早就记过这条，本次仍在新代码里复发，说明**要靠闸门而不是记忆**）。
  闸门：`TestEveryWorkbenchActionIsClickable` 补断「管理全部资产」的首个命中点 x ≥ 900——
  **换回空占位该断言必失败**，已实测（回退后 x=262 FAIL）。
- **动作控件按资产 ID 缓存、`OnClick` 建好时一次写定**（`assetWidgets:633`）：逐帧重新赋值正是 3.12 里
  themeCard 点不动的成因；`TestAssetActionsAreCachedAndRoutedByType` 直接把这条不变量钉住。

**闸门（36 条落在六个文件里：首版 27 条 + 同日第二批 8 条 + 同日第三批 1 条）**

- `home/snapshot_test.go` 8 条：置顶序、无「离线」档、事件流排序与截断、链按等待降序、徽章覆盖四种 `ProfileType`、地址行取数、`feedWindow` 的七档边界、态势栏那句摘要恒带快照时刻。
- `home/view_test.go` 8 条：状态栏跟快照走、指标卡不许编数（含「未采集」只出现在数字位一处）、
  **四张指标卡上下沿等高（「未采集」与有数字两档混排那一屏）**、
  卡片动作缓存与按类型分派、收藏星的悬停与收藏两轴互不牵连、**1180×900 全窗逐点合成点击要求 18 个动作全部可点**、
  **880 窄窗里资产四列等宽（含末行补位那一张）**、五种快照组合的布局不炸。
- `oracle_profiler/blocker_test.go` 6 条：见上。
- `ui/layout/workbench_test.go` 11 条：空输入不凭空造内容、监控/收藏归属、**收藏里留着已删资产的 ID 也不会长出孤儿卡**、
  Oracle 链上屏形态、
  示例死锁 → `SID 54 · OrderSyncService · APP-01` 挡住 `SID 89 · ReportWorkerJob · APP-02`、
  两来源额度、事件流混排且普通 batch 不入选、限流四分支、`NewShell` 交出第一份快照、文本工具。
- `mssql_profiler/workbench_test.go` 2 条 + `oracle_profiler/workbench_test.go` 1 条：`UseProfile` 把实例下拉拨到指定资产、
  且**只改选择**（不启动、不停止、不碰引擎），名字不在列表里或传空串时返回假且一个字都不动。
- `TestShellLayoutSmoke` 的模块表补上 `ModuleHome`：工作台是程序启动时的默认页，之前反而不在离屏冒烟里。
- 一次合成点击走**两个帧周期**，且按下与抬起**分两次 `Queue`**：路由器在 `r.Frame` 里才把队列事件派发进本帧注册的输入区，只走一帧会把每一击
  记到上一个坐标上（`view_test.go` 的 `click`）。挤进同一次 `Queue` 也不行——两个事件对着**同一份**区域快照派发，
  指头从上一个可点区挪过来时抬起找不到落点，目标 `Clickable` 卡在 `pressed=true` 上出不来，下一次按下被
  `if c.pressed { break }` 吞掉，测试里表现为「点第一下没反应、第二下才 toggle」。真机不走这条路：
  `app/window.go:719` 是一条事件一次 `Queue`。**窄窗口那条等宽闸门就是被这条假故障绊住的**——整片扫描时每个星带
  会撞上好几个采样点，毒害只废掉第一个，所以扫描型闸门察觉不到，只有固定坐标的单发点击才暴露。
  扫描步长 20×16，小于窗内最小目标，保证连续命中区里至少落进一个采样点。

**同日第二批：把 10.3 那七项里「代码能自己答」的一半收进来**

按用户「开发七项工作台」的要求逐条过了一遍。判据是同一句话：**这一项到底能不能在进程内被问出对错**——
能问出来的就不该留在「实机验收」里等人眼，问不出来的才留。落点按七项编号写，观感部分仍在 10.3。

- **① 链行横向不挤**：`chainRow` 第一行改成 `Rigid(Badge) → Rigid(8) → Flexed(1, Instance) → Rigid(8) → Rigid(WaitText)`
  （`view.go:396` 起）。原先是 `Rigid(Instance) + Flexed(1, 空占位) + Rigid(WaitText)`，而实例名走的是
  `material.Label` 的自然宽度：Oracle 那条拼「SID · 程序名 · 机器名」，程序名一长就把红色等待时长的
  `Max.X` 吃到 0。**Gio 的标签被夹进 0 宽后一个字都不画，却照样回报自然宽度**，于是这一行看着「没有等待时长」，
  而整窗尺寸分毫不动——任何 Dimensions 断言都报不出来。现在让步的恒是实例名（自带省略号）。
  闸门是像素侧新增的 `chain-wait`：`renderBenchChains` 用 620px 的窄列单独渲染一屏（列宽刻意比整窗窄，
  专挑这一处），红色主导笔画的最右列必须落在 `[560,600)`（实测 581）——红字整串丢掉时该列号是 -1。
- **② 三张「未采集」卡凑在一屏**：代码这一侧无事可做。「没有源的格子该显示什么」已由口径 ① 定死、
  并由 `TestMetricCardsNeverInventNumbers` 钉住（不许编数、也不许只甩一个没有解释的「未采集」），
  剩下纯粹是**读起来像不像「界面没做完」**，进程内问不出对错，整条留在 10.3。
- **③ 收藏三件**：
  a) **修掉一处既有缺陷**：`assetWidgets` 缓存控件时把 `card.Name`/`card.Type` 烘焙进了 `OnClick` 闭包
  （`view.go:684` 起），而缓存键是永不变化的 `ID`——资产改名后，卡上的「查询」「跟踪」会一直送到那个
  已经不存在的名字上，且**不报错**。现在闭包里只留 ID，目标在点击那一刻由 `assetByID`（`view.go:731`）
  按当前快照现查，查不到就什么都不做。缓存的应当是控件身份，不是资产身份。
  b) 悬停档抽成纯函数 `starTier(hovered, favorite)`（`view.go:572`），闸门按四组组合断「悬停只换底色、
  收藏只换墨色，另一轴恒为原值」，并另断 `ColorPrimary != ColorOutline`——两色一旦相同，这一档就分不出
  收藏与否。只断「底色非空」的话，顺手取一个容器色也能过，而用户要的恰恰是悬停那一档看得出来。
  同一处另把 `Hovered()` 的读取挪进绘制闭包：`Clickable.layout` 先排空本帧事件再调闭包，闭包外读到的是上一帧的真值。
  c) 新增 `TestOrphanFavoriteProducesNoCard`：收藏列表里留着一个已删资产的 ID 时，既不长出幽灵卡、
  在世的那一张也照常标成收藏（「收藏 N 个」那句文案就是数这张列表，所以数一遍等于验了文案）。
- **④ 快照时刻常态显示**：新增纯函数 `postureNote`（`view.go:223`），态势栏右端那句摘要从「资产 N 个 · 收藏 M 个」
  变成再带一段「· 快照 HH:MM:SS」，`TakenAt` 为零值时印「时刻未知」而不是 `00:00:00`。理由：限流是 2 秒一次，
  站在这屏前看到的本来就不是「此刻」，把时刻藏起来才会让人以为它在实时跳。顺带删掉 `reloadNote` 字段与
  「快照已刷新 …」那句——它原先靠顶掉常驻摘要来显示，「刷新」的反馈现在就是这串时刻往前走，不必再另留一句。
- **⑤ 跳转带上下文**：`OnGoTrace`/`OnGoOracleTrace` 的签名加一个参数（`view.go:36`），卡上那两个「跟踪」传
  自己那张卡的名字，看板级图标按钮与发射台传空串。空串与「名字不在列表里」都返回假且一个字都不动——
  **不替用户按下开始**，只把实例下拉拨过去（`mssql_profiler/workbench.go:13`、`oracle_profiler/workbench.go:15`）。
  Oracle 那侧除了 `Selected` 还一并写 `Options`：下拉的 `Current()` 读的是它，而本帧的 `syncProfiles` 还没跑。
- **⑥ 事件流「另有 N 条」抽出纯函数**：`feedWindow(total, rows)`（`snapshot.go:129`），边界是 `total<=0`、
  `rows<=0`（不设一屏上限）、`total<=rows`、超出四种。界面上那一行对不对只取决于这道算术，真机只需判观感。
- **⑦ 工作台自报内存**：`home` 补 `MemoryReport()`（`view.go:121`），报「快照资产N 链N 事件N 文本Nb」。
  取证归属只收实现了 `MemoryView` 的模块，而 `home` 原先恰好没实现——于是「每 2 秒重折一份快照（资产上百个时
  含整份 Profile 列表重扫）」这件事在日志里**隐身**，正好是最需要解释「停在工作台十分钟内存还在涨」的那一个。
  `TestSnapshotMemoryAttribution` 随之翻转：现在要求取证串里出现 `[工作台]` 与「快照资产」，负对照换成 `[设置配置]`。
- **附带四处收尾**：
  a) `assetGrid` 行尾的补位格从 `Flexed(1, …return gio.Dimensions{})` 换成 `Flexed(1, gio.Spacer{}.Layout)`
  （`view.go:530`）。这一处它排在行尾，回报 0 暂时不出事，但同一份代码里不该留两种弹簧写法——上面 ① 与
  「管理全部资产」那两处事故都是这个写法。
  b) 窄窗口资产四列等宽补了坐标闸门 `TestNarrowWindowKeepsAssetColumnsEqual`（880×1200、5 张卡）：
  量的是命中区首点而非 `Dimensions`（Flex 把回报夹进约束，外层对走形无感），断相邻星号格距 ≥60、
  第一行三格格距互差 ≤42、末行那张落在第一列、每张卡「星号→右侧动作」的内跨与首卡同宽。
  容差 42 ≈ 扫描步长的两倍，而弹簧缺失带来的是整张卡宽度（>150）的偏差，不会埋进噪声里。
  **实测结论：880px 下布局本来就是等宽的**（星号格距约 210、各卡内跨一致），这条闸门是防回归而不是修 bug。
  c) 分层的可见性改成直接比像素：`cmd/themecheck` 新增 `checkTierDiffers`，深/浅两板各把「导航条 / 工作区 / 卡片」
  三层两两比一次（6 项）。逐点 `check` 钉的是「这一处画的是它那一档的 token」，可两档 token 万一收敛成同一个值，
  三处照样全过，而「层次感」恰恰是靠不相等成立的。
  d) `clipRunes` 上面那段注释原先写着「Gio v0.6 的标签不会自己加省略号」——vendored `widget/label.go` 的
  `MaxLines=1` 本来就带默认 `Truncator`「…」，这话是错的。留它的真实理由是**决定留哪一头**：Gio 的省略号留尾，
  会把方法名和主机一起抹掉，而事件流那六行要读的正是开头。

**按边界没做**：KILL/断开会话、⌘K 全局命令面板、环境/集群实体、`history.db` 接线、SVG sparkline、
CPU/内存水位条、实时毫秒时钟（不为一行文本每秒重绘整窗）。原型里这些元素在界面上**不出现**，
也没有画成 disabled 占位。

**同日第三批：实机报回的第一条 ——「纳管态势，4 个卡片高度不一致」**

用户圈的是四张 KPI 卡：两头的卡比中间两张矮一截。根因在 `metricValue`——四张卡排在一条横向
`gio.Flex` 里，各量各的多高就占多高，而这一排里只有大数字那一行会换字号：有值是 `FontMetric`（20sp），
「未采集」是 `FontSmall`（11sp），两档差出 13 像素。那一处上面的注释当时写着「两档刻意共用同一行高」，
**这句话从来就没成立过**：共用的从来是同一行位置，不是同一个行高。

- 修法（`view.go:326` 起）：「未采集」那一档就地量一次大数字档的行高，把小字撑进同一格再垂直居中
  （`components.VCenterLeft`）。**行高是量出来的、不是写死的 dp**：字号跟着 UIScale/textScale 走，
  写死的数在放大档下会把数字夹掉。量的探针与画的是同一个 `metricNumber`（字族/字号/行数只此一处定义，
  两处一旦分叉，撑出来的格子就不是屏上真正那一档），探针 `op.Record` 完即 `Stop` 丢弃，一个字都不画。
- 闸门两道，各管一头（负对照都真跑过）：
  `TestMetricCardsShareOneHeight` 在同一约束下量四张卡回报的高度，并另断「整条指标带 == 单卡高」——
  等高却被交叉轴对齐推开的那种走形，只比各卡高度是看不见的。夹具取空快照那一屏是**正面证据**：
  它同时含「未采集」与有数字两档，四种全有数字时比高度就成了空话，所以先逐档计数再比高。
  `cmd/themecheck` 新增 `dark:kpi-edge`/`light:kpi-edge`：在已标定的 (250,160) 那一行按面板底色把四张卡
  切成四段，再沿每段列心上下找最近的一行面板底色，断四张卡的上沿与下沿各成一条直线。
  撤掉撑高后布局层报 `[69 82 82 69]`、像素层报下沿 `[169 182 182 169]`，与截图里那 13 像素一一对上。
- 像素层顺带证伪了一个第一判断：我以为矮的那两张是被**垂直居中**推的，实测四张卡的**上沿一直是齐的**
  （99/99/99/99），错的只有下沿。这条 `gio.Flex` 没写 `Alignment`，而它的零值是 `Start`
  （`third_party/gioui/layout/layout.go:50`）——顶对齐。看错的方向会去改对齐，而该改的是行高。

---

### 6.9 网格「单元格悬停档」与「热力条补量程」：设计方案与落地结果（2026-09-23，**已落地 `1.8.0+ui`**）

2026-09-23 从 §10.2 的两条欠账里挑出来的下一步。本节先定方向与顺序，七条待拍板逐条过完板
（口径见第 5 小节，用户回复「同意默认方案，直接开始写实现」）才动代码。
**第 1~4 小节是当时的方案原文（含一条落地时被订正的算式，见第 6 小节），第 6 小节是实际落地结果。**

#### 1. 现状（逐条核对过的落点）

**悬停档缺在哪一层**

- 网格只有两套输入路径：挂了 `OnRowClick` 的表用**整行**一个 `widget.Clickable`
  （`datagrid.go:781-785`），没挂的表用**每格**一个 `gesture.Click`（`datagrid.go:709-711` 分配槽位、
  `:720-721` 逐格排空事件）。行悬停的绘制点只有一个：`datagrid.go:769-770` 的
  `case view < len(g.rowClicks) && g.rowClicks[view].Hovered(): Background(..., ColorHoverControl, body)`。
  **于是 `OnRowClick == nil` 的网格既没有行悬停、也没有格悬停**——鼠标划过未选中的格子不铺底。
- 属于后一类的表恰好只有两张：**SQL 查询结果集**（`sql_query/view.go:1891-1893`，只设了 `OnCellCopy`）
  与**执行存储过程的回结果网格**（`sql_query/exec_procedure_view.go:375`）。其余三张
  （MSSQL 跟踪 `mssql_profiler/view.go:265`、Oracle 跟踪 `oracle_profiler/view.go:184`、
  设置中心资产表 `settings/view.go:223`）都挂了 `OnRowClick`，**已经有行悬停**，本轮不动它们。
- 选中档已经在主题档上：`datagrid.go:727-730` 走 `OptionVisual(true, false)` → `PrimaryContainer`，
  并且 `:757-760` 让选中格先返回，所以「选中压过一切」这一层已经成立。

**能直接复用的机制（不需要新状态、不需要新命中区）**

- 每一格**本来就自带命中区**：`processCellGesture` 在 `datagrid.go:854` 用
  `clip.Rect{Max: gtx.Constraints.Max}.Push` 包住 `event.Op`（符合 §3.9 那条裸 `event.Op` 红线）。
- vendored `gesture.Click` 的事件过滤器**已经包含 `Enter`/`Leave`**
  （`third_party/gioui/gesture/gesture.go:195`），并导出 `Hovered()`（同文件 `:173-175`，
  `Enter` 置真 `:258-265`、`Leave`/`Cancel` 置假 `:222-257`）。当前 `processCellGesture` 的循环
  在 `:861-862` 把非 Press/Click 的事件直接 `continue` 掉了——**只是没读，不是收不到**。
- 三档底色已有唯一出处：`components.OptionVisual(selected, hovered)`（`background.go:28-36`），
  悬停档 `ColorHoverControl`、静止档 `ColorSurfaceContainerLow`。**不新增 token**。

**热力条这一侧**

- 预设只有一个：`components.DurationHeat{Max:1500, Warn:800, Unit:" ms"}`（`heat_cell.go:29`），
  两个调用点（`mssql_profiler/view.go:294`、`oracle_profiler/view.go:253`），都是「耗时(ms)」。
- 全程序**唯一还没接的、定长的、纯数值排障列**是 MSSQL 跟踪的**逻辑读**
  （`mssql_profiler/view.go:295`，固定 112dp，`Mono`）。单元格文本是裸整数字符串
  （`view.go:903` 的 `fmt.Sprintf("%d", ev.Reads)`），`ParseHeatValue` 直接可解析。
- **产品自己已经定义了「多少算高」**：筛选芯片「高逻辑读 (>5k)」（`mssql_profiler/view.go:186`）
  与 `filter.go:38-39` 的 `ReadsThreshold` 默认 5000。告警档该复用这个口径，而不是新发明一个数。
- 原型把逻辑读画成**紫色裸文本**（`doc/db_ops_studio_complete_suite.html:852`、`:868`，
  `class="p-2 tabular-nums text-purple-300"`），热力条在原型里只出现在耗时列
  （`:846-851` 与 `createOraRow` 的 `durationPct`，`:1893` 的 `/1500` 固定量程）。
  **所以「逻辑读接热力条」是对原型的偏离，必须单独过板。**

#### 2. 方案 A：结果网格的单元格悬停档

- **颗粒度跟着可点性走**：能点格的表（结果集、存储过程结果）就画**格**悬停；能点行的表（三张已有表）
  保持画**行**悬停不动。两条路径在同一张表里不并存，所以不会出现「一行同时被两套档刷」。
- 取值：`hoverBg, _ := OptionVisual(false, true)` → `ColorHoverControl`（浅 `#E2E8F0` / 深 `#1A202E`），
  与全程序其它「指针在这一条」同一档。**不用主色档**：主色是「选中/当前值」的唯一标识（§3.5.1），
  悬停用主色就等于把两档合并，正好复刻这轮刚清掉的那类不一致。
- 分层三档：静止（透明，落在 `ColorSurface`）→ 悬停格 `HoverControl` → 选中格 `PrimaryContainer`。
  实现上只改 `datagrid.go` 那一处 `if selected { ... } return g.gridCell(...)`：非选中且本格
  `cellGestures[view][i].Hovered()` 时，把 `cell(gtx)` 包一层 `Background(gtx, hoverBg, cell)`
  （`background.go:46-56` 按前景实际尺寸铺底，正好是一格的宽×行高，**不会溢出成整行**）。
  `gridCell` 在背景之后再画底边细线（`datagrid.go:791-799`），分隔线不会被盖掉。
- **不新增 `hoverRow/hoverCol` 字段**：状态由该格自己的 gesture 持有。槽位是**视图行号**
  （`datagrid.go:846` 的注释），也就是屏幕上那一条几何位置，指头不动时高亮留在原地是**正确**行为；
  结果集整体换掉时同一槽位换内容，高亮仍几何正确。不引入「滚动后残留」这类新状态，也就没有需要清理的东西。
- 已知最坏情况（写进 §10.3 实机项）：指针**移出窗口**而未产生 `Leave` 时，那一格会留一档灰到下一次鼠标移动。
  与现有行悬停是同一套机制，不额外加清理逻辑（加了就得凭猜测造状态，反而违背 §3.9 那条
  「控件不再被布局时残留状态不能证明它不在」的教训）。
- 代价（要接受的）：同一屏里跟踪表是「整行亮」、结果集是「单格亮」，两种颗粒度并存。
  这是有意的，不是没收口。

#### 3. 方案 B：热力条补量程（逻辑读）

- 预设**放在模块侧而不是 `components`**：`mssql_profiler` 内定义
  `var readsHeat = components.Heat{Max: <待拍板④>, Warn: 5000, Unit: ""}`，紧挨 `filter.go` 那个
  默认阈值。理由：量程是这个模块的业务量级，不是通用视觉语言；放同包才能用一条单测把
  `Warn` 与 `ReadsThreshold` 默认值**钉成同一个数**（放进 `components` 就只能靠注释约定，
  而注释会漂移——§6.8 第三批刚见过一次）。`components` 侧只保留已两处共用的 `DurationHeat`。
- 单位串留空：表头已经写着「逻辑读」，`Unit: " 页"` 会把 112dp 的条挤窄。
- **列宽 112 → 144dp**：热力条本体 `HeatBarWidth 112`（`theme/size.go:36`）+ 单元格两侧 `Pad8`
  = 144dp，正是耗时列现在的宽度（`view.go:294`）。跟踪表是固定宽、不参与自适应，
  代价是整表固定宽合计 +32dp，窄窗口下横向滚动条更早出现（该表已有横向滚动条）。
  **⚠ 这一行的算式是错的**：112 + 8 + 8 = 128 而非 144。144 这个数最后仍然保留，但理由换成了
  「与耗时列同宽」，装下条其实只需 128dp——订正过程见第 6 小节。
- **屏幕文本会从 `32400` 变成 `32,400`**（`formatHeatValue` 加千分位，`heat_cell.go:46-67`），
  而导出仍写裸整数（`export.go:29`）。这与耗时列的既有先例同类（屏幕 `1,240 ms`、导出 `1240.000`），
  属于「热力列」这条路径的固有口径，不额外改导出。
- **刻意不做两类**（把 §10.2 那句欠账收窄成一句可核对的话）：
  - **SQL 结果集的数值列**：那是用户数据，① 任意数值列没有量程语义（一列 `patient_id` 不是指标），
    ② `HeatCell` 会重排数字文本，直接破坏「导出内容 = 屏幕内容」。**永远不接。**
  - **API 响应耗时**：该模块**没有表格**——耗时只是响应带上一个标签（`api_client/view.go:968`）
    和 Timing 文本面板（`:1012`），会话历史是一只列表（`:660-704`）而非 DataGrid。
    要接热力条得先给 API 造一张历史表，那是新功能，不叫补量程。

#### 4. 闸门（两道都要有负对照）

- **像素层**（`cmd/themecheck`，复用 `cellSelectionShot` 的夹具与几何常量 `main.go:410-422`，
  它已经先 `Move` 再 `Press`，`:469`）：在 `Move` 那一帧取图，深/浅两档各断
  `:cell-hover`= `HoverControl`、`:cell-hover-right`= `Surface`（**同行右邻不亮＝没刷整行**）、
  `:cell-hover-below`= `Surface`（**同列上行不亮**）。现有的 `:cell-sel`/`:cell-right`/`:cell-rest`
  三条（`main.go:798-801`）继续当「选中压过悬停」那一层。预计 +6 项，68→74。
- **交互层**（`internal/ui/components` 新测试）：按 §6.8-6 的夹具规矩**一条事件一次 `Queue`、
  带递增 `Time`**，断「Move 到第 1 行第 2 格 → 该格 `cellGestures[0][1].Hovered()` 为真、
  同行另一格为假」「再 Move 到第 2 行 → 前一格退回假」。撤掉 `Background` 那层时这条必须变红，
  否则它测的是 `gesture` 而不是本组件。
- **纯函数层**：`Warn` 与 `ReadsThreshold` 默认值同源的断言；再加一条「归一与告警档」表驱动
  （0、略高于 0 的 6% 地板、恰好 `Warn`、超过 `Max` 饱和）——若为可测性从 `HeatCell` 里
  抽出 `(ratio, warn)` 纯函数，则只抽判定、不动绘制路径。
- 全量走 §8.3 七条（含 amd64 + 386 双 `go vet`），§8.4 走**MINOR 一档**（`1.7.1+ui` → `1.8.0+ui`）：
  这是用户可见的新交互与新呈现，不是纯样式修复。

#### 5. 待拍板清单（逐条给意见）

| # | 事项 | 建议 | 代价 |
|---|---|---|---|
| ① | 悬停档取 `HoverControl`（中性灰），不取主色档 | 采纳 | 与「行悬停」同档，格/行两种颗粒度共用一档灰 |
| ② | 只画**单格**，不刷整行；三张已有行悬停的表完全不动 | 采纳 | 同屏两种颗粒度并存（跟着可点性走，有意为之） |
| ③ | MSSQL 跟踪**逻辑读列接热力条**——**偏离原型**（原型是紫色裸文本 `html:852/868`） | 采纳 | 不再是 1:1；不采纳则 §10.2 那条欠账继续挂着 |
| ④ | 逻辑读满格量程：**A** `Max=10000, Warn=5000`（告警恰好半格，与耗时档 800/1500≈53% 同一视觉语义）／**B** `Max=20000, Warn=5000`（告警在 25% 格，但 10k~20k 的大扫描之间还留区分度） | **A** | A 在 >10k 的表上常年满格；B 的告警柱看着短 |
| ⑤ | API 响应耗时本轮不做；SQL 结果集数值列**永久不做** | 采纳 | 「补量程」的范围因此比 §10.2 原话窄，文档同步收窄 |
| ⑥ | 逻辑读列 112→144dp，跟踪表总宽 +32dp | 采纳 | 窄窗口横向滚动更早出现。**落地时订正**：装下条只需 128dp，144dp 保留的理由改为「与耗时列同宽」（见第 6 小节） |
| ⑦ | 版本走 MINOR `1.8.0+ui` | 采纳 | 产物两份都要重出 |

#### 6. 落地结果（2026-09-23）

七条全部按建议口径落地，代码只碰三个文件：`internal/ui/components/datagrid.go`、
`internal/ui/components/heat_cell.go`、`internal/modules/mssql_profiler/view.go`。
**业务逻辑、`go.mod` 与 vendored `widget`/`gesture` 代码零改动**——悬停档读的是每格自带那只
`gesture.Click` 已有的 `Hovered()`，没有新增状态字段，也没有新增命中区。

- **档位判定抽成纯函数**：`cellPaint(selected, hovered)` 返回 `(bg, fg, fill)`，`cellState(index, view, col)`
  是唯一入口（选中按 `Rows` 下标、悬停按视图槽位，两套下标只在这里汇流），`cellHovered(slot, col)` 只做越界夹取。
  原方案写的是「只改那一处 `if selected`」，落地时把三档判断从 `layoutRow` 里整段搬出来——不搬的话
  「两档两两不等」「选中压过悬停」只能靠读代码保证，搬出来闸门才能直接断言。
- **`heatFill(value, h)` 同批抽出**（方案第 4 小节末那条「只抽判定、不动绘制路径」）。
  一处**没有照方案做**：抽出来时顺手想加「`Max<=0` 则 `Warn` 不生效」的断言，实测会把现有行为改掉
  （`HeatCell` 在无量程时仍会让文字走琥珀档加粗），而两个预设都有 `Max`、没有任何调用点落在这一档上——
  按「不改没有调用点的行为」删掉该断言，只保留「空条」那半句。
- **闸门新增 9 条单测 + 16 条像素断言**（第 4 小节估的「+6 项，68→74」偏少）：
  - `datagrid_hover_test.go` 5 条（三档两两不等 / 指针进格才亮且只亮一格 / 选中压过悬停 /
    排序后悬停跟着屏幕位置 / 挂了 `OnRowClick` 的表格级悬停恒为静止）；
  - `heat_cell_test.go` 2 条（地板值、半格告警、满格、超量程夹取、无量程空条；跨预设「告警档落在半格前后」）；
  - `mssql_profiler/heat_test.go` 2 条（`Warn` 与 `FilterState.withDefaults().ReadsThreshold` 同源、
    `Max == 2×Warn`、`Unit` 空串；热力列宽度 ≥ 条 + 两侧内边距、两列同宽、不得同时带 `Flex`）；
  - `cmd/themecheck` 像素断言 68 → **84**：`cell-hover` / `cell-hover-right` / `cell-hover-below` × 深·浅 × 蓝·绿
    共 12 条，`reads-floor` / `reads-rest` / `reads-clamped` / `reads-near-full` 共 4 条。
    `cellSelectionShot` 改为一次跑两帧、同时回传悬停帧与选中帧（同一夹具、同一套几何常量，
    进程内测试与像素闸门量的是同一个坐标）；`renderGrid` 的逻辑读量程**直接引用 `mssql_profiler.ReadsHeat`**，
    闸门不另抄一份数字。截图新增一张 `grid-cell-hover.png`。
- **四条闸门做过负对照**（撤掉被测行为、断言必须变红）：悬停恒假 → 2 条红；悬停按数据下标判槽位 → 1 条红；
  选中改成整行铺底 → 1 条红；悬停复用选中档底色 → 1 条红。全部命中预期的那条断言。
- **`reads-near-full` 是这一屏唯一能分清两种归一算法的采样点**：9120 按固定量程铺到 91%（柱右端 618），
  按结果集最大值 32400 归一只铺到 28%（547），于是 x=600 这一点就是分水岭。其余三条
  （地板值可见、短值不铺满、超量程夹到满格）各自排除一种「看着也对」的写法。
- 已知最坏情况仍成立并记进 §10.3：指针**移出窗口**而未产生 `Leave` 时，那一格会留一档灰到下一次鼠标移动。

### 6.10 DataGrid 列筛选：设计方案与落地结果（2026-09-23，**已落地 `1.9.0+ui`**）

#### 0. 先记名：这一条偏离原型

原型 `doc/db_ops_studio_complete_suite.html` **没有任何表头筛选 UI**：全文没有漏斗/筛选图标、没有列下拉、表头里没有输入框，
只有两处全局搜索——Oracle 工具栏的 `ora-search-input`（`html:922-925`，配 JS `filterOraRecords`）与对象树的
「筛选表、视图、过程…」（`html:1043-1045`）。所以这一条不是 1:1 换肤，而是把 §10.2 记的那句「列筛选尚未实现」
补成功能。正因为原型没给视觉，方案按「不加常驻图标、不加新布局带、不新增色板档位、不改任何列宽」收敛，
取舍逐条列在第 6 小节待过板。

#### 1. 现状取证（这八条决定方案形状）

- **置换层已经有了**：排序不改写 `Rows`，只维护一份「视图行号 → `Rows` 下标」的 `order`
  （`datagrid_sort.go:21-23`、`refreshOrder` `:190-217`、`dataIndex` `:288-297`）。筛选是同一条路径上的前一层，
  不需要新数据结构，只需要让 `order` 可以是 `sort(filter(Rows))` 的结果。
- **但 `order` 现在恒等于 `len(Rows)` 长**：`dataIndex` 用 `len(g.order)==len(g.Rows)` 判置换可用
  （`datagrid_sort.go:293`）、`Layout` 用 `views := len(g.Rows)`（`datagrid.go:180`）、`syncRowPosition` 也以
  `len(g.Rows)` 为总行数（`:493-521`）。可见行数一旦小于总行数，这三处**同时失真**，症状正是
  「筛完只剩 3 行，视口却停在第 500 行的空白上」。**改 UI 之前必须先把这三处换成 `visibleCount()`**。
- **表头宽度是零和的**：`measureColumn` 给可排序列在表头一侧加一格箭头（`datagrid.go:414-427` +
  `sortHeaderAllowancePx` `datagrid_sort.go:149-159`），这一格是 2026-09-23 为「`patient_typ…`」专门补的
  （§3.7:313-319）。**任何常驻表头图标都会重演这个缺陷**（64dp 的 SPID 列、56dp 下限的自适应列首当其冲），
  所以本方案的筛选标记走颜色、不走图形，且不占宽度。
- **表头左键已被排序占用，右键是空的**：`processHeaderSort` 刻意左右各内缩 6px、且注释写明不能用 `PassOp`
  （拖完列宽会顺带翻排序，`datagrid_sort.go:94-113`）。列宽只在 `pointer.Drag` 事件里写（`datagrid.go:583-595`），
  所以右键按下-抬起不可能改列宽。对象树那套「`PassOp` + 只认 `ButtonSecondary` 的命中区 + `schemaMenuJustOpened`
  同帧守卫」可以直接照搬（`sql_query/view.go:3420-3456`，守卫在 `:3442-3444`）。
- **覆盖层机制有现成先例**：`SelectBox.layoutDropdownOverlay`（`select_box.go:450-484`）用 `op.Record` + `op.Defer`
  把弹层延迟到帧尾画在主界面上，弹层外一块 `pointer.PassOp` 全区监听负责「点外面收起」；因为宏会把指针收集链
  重置回根区域，弹层内的按下不会走到 dismiss（同文件 `:249-264` 的注释是这条规则的权威表述）。按整窗高收口的
  先例是 `popupLimit`（`:366-377`；`th.Viewport.Y<=0` 即离屏夹具时保持不限）。`ModalDialog` 不适用——它的 scrim
  刻意**阻塞**输入（`modal.go:47`），而筛选面板要能边输入边看底下的表。
- **导出与视图本来就是两份数据源**：SQL 导出快照 `page.Grid.Rows`（`sql_query/view.go:2162-2172`、判空在 `:2100`），
  跟踪表导出对 `v.Events` 重跑 `filter.Match`（`mssql_profiler/view.go:996-1002`）。两者都不读网格置换，
  所以「筛选只影响视图」是**零改动**的既有结果；要写代码的恰恰是反方向（让导出跟随筛选）。
- **计数文案在宿主侧且取的是总行数**：结果带是 `共 %d 行 | 耗时…`（`sql_query/view.go:5046`），页签标题
  `结果集 1 (%d 行)`（`:887`、`:5074`），都读 `page.ResultRows`。要显示「筛掉多少」必须由网格把可见行数报出来。
- 每帧整表扫的成本口径已有先例：逐字节混合的 `autoSignature`（`datagrid.go:333-375`）在注释里写明
  「一遍纯字节扫描，比排版便宜三个数量级」。筛选重建沿用同一口径，但**不能**为每行 `strings.ToLower(cell)`
  造新串——那与 §3.17「结果集只存一份索引」是同一笔账。

#### 2. 目标与非目标（非目标写死，免得下次重新论证）

目标：在**已经在内存里**的行上做「按列子串快速收窄视图」，用于 1000 行结果里盯住某个库、某个 SPID、某段 SQL 片段。

- **不做服务端下推**：不改写 SQL、不发查询、不碰 `executor.go` 与任何 channel。
- **不做算子体系**：V1 只有「包含」一种语义，不做 `>`/`between`/正则/表达式。
- **不做候选值勾选清单**（Excel 式「值列表」）：要额外渲染一棵带复选的树，并为 distinct 值再存一份索引，与 500MB 口径冲突。
- **不与跟踪表的 `FilterState` 合并**：那套是产品级、带芯片、可持久化的事件筛选（`mssql_profiler/filter.go:12-109`），
  这里只是网格视图工具；两者叠加即为「先服务端筛，再在视图里筛」，互不替换。
- **不持久化**：筛选词不是偏好，不进 `app_settings.json`，重启即空。

#### 3. 方案（六处，每处可单独否掉）

**① 触发：表头右键。** 右键任一 `Filterable` 列的表头 → 在该列表头下方弹覆盖层面板。不加常驻图标、不加表头第二行。
可发现性靠：面板里那颗输入框自解释 + §七 使用说明与第十一节各写一句「表头右键可筛选本列」。
**否掉项**：常驻漏斗图标（撞第 1 小节那条宽度账）；表头双击（左键每次按下都会翻一次排序，双击要先吞掉第二次点击，
等于给 3.7 已锁的不变量开例外）。

**② 面板内容**（自上而下，宽 `max(200dp, 该列宽)`，右端夹进窗口）：
小标题带 `列名 · 命中 N / M 行` → 一行 `SingleLineEditor`（占位「筛选本列…」，复用
`single_line_editor.go:97` 起（墨迹垂直居中 + 空态自绘占位 + `KeepFocusHome` 登记，中文输入法因此天然可用）→
底部动作带 `清除本列`（`IconX`）、`清除全部 (k)`（仅 k>1 出现）。动作按钮配对按 §3.10.3 的既有口径执行：
取消/关闭一律配 `IconX`；面板内没有"确认"这颗——**输入即生效**，`Enter` 收起面板、`Esc` 收起且条件不变。
定位：面板 x 取该表头格在屏幕上的左沿 = `Σ 前序列宽 − g.hOffset`（`columnPixelWidths` `:698-720`、
横向偏移 `:219-236`），y 贴在 28dp 表头带下方，高度按 `th.Viewport` 收口（`popupLimit` 同式）。

**③ 生效标记：只改线，不改字，不改宽度。** 被筛列的表头底边那条 1px `ColorBorderLight`（`gridCell`
`datagrid.go:568-570`、`:811-819`）在该列范围内改画 **2dp `ColorPrimary`** 短带（`FillRect`，与选中行
`ActiveBarWidth 3` 同一手法）。表头标题**保持 `ColorOutline`**：主色标题 + 箭头仍然是「排序列」独占的语言，
两种状态叠在同一列时两条标记同时在场，互不冒充。

**④ 状态与算法。** 条件存网格内 `filters map[int]string`（列下标 → 已 trim 并 ASCII 折叠的小写查询串），
构建顺序固定「先筛后排」：`visible = sort(filter(Rows))`，`order` 直接承载它。
匹配是**大小写不敏感的子串包含**，用双指针逐 rune 比较、只折叠 ASCII `A-Z`（带重音的拉丁、西里尔不折叠，边界写进注释），
零分配。重建由指纹门控：行数 + 各筛选列的全部单元格逐字节混合，与 `autoSignature` 同一口径；
跟踪表每帧追加行会重扫，代价是 `新增行 × 活跃筛选列` 次字符比较。
配套改三处：`Layout` 的 `views`、`syncRowPosition`、`dataIndex` 一律走 `g.visibleCount()`；
条件变化那一帧置 `ScrollTo(0)`（与 `SetSort` 同一处做法，`datagrid_sort.go:46`，也照应跟踪表
「筛选变化从第一条看起」的既有口径 `mssql_profiler/view.go:891-895`）；
**换结果必须 `ClearFilters()`**，与 `SetSort(-1, true)` 并排写在 `sql_query/view.go:885` 那一处。

**⑤ 计数回报。** 网格新增两个只读访问器 `VisibleRows() int`、`FilterActive() bool`。宿主只在筛选生效时把
结果带文案改成 `共 M 行 · 命中 N`（`sql_query/view.go:5046`）；页签标题**不改**——`结果集 1 (N 行)` 说的是
这份结果集，不是视图。两张跟踪表的状态文案本轮不动（它们已经有「可见 / 捕获」两个数在 diagnostics 里）。

**⑥ 覆盖范围。** 新增 `Column.Filterable bool` 显式开启（与 `Sortable` 同形，不默认全开）。首批五张表的数据列：
SQL 结果集、存储过程结果网格、MSSQL 跟踪表、Oracle 跟踪表、设置中心资产表；`#` 序号列一律不开（它是显示行号，不是数据）。
SFTP 列表与对象树不是 DataGrid，各自已有过滤（`ssh_terminal/view.go:1510-1552`、`sql_query/view.go:3170-3171`），本轮不碰。

#### 4. 已知代价（过板时要看清的五件事）

- **序号会跳号**：`#` 列的行号在生成时就写进单元格文本（`sql_query/view.go:875`），筛完显示 `1,7,9,23` 这种
  不连续序列。这正是「行号跟着数据走」的期望，但视觉上像 bug，要写进 §七 使用说明。
- **「导出跟随视图」不成立**（第 1 小节末两条为证）。想「筛完再导」在当前口径下做不到；真要筛完再导，
  正确路径是填工具栏搜索框（跟踪表）或改写 SQL。
- **热力列的屏幕文本与单元格文本不同**：MSSQL「耗时(ms)」存的是 `1240.0`（`view.go:913`）而条上画的是
  `1,240`（`formatHeatValue`，见 §6.9 第 3 小节），「逻辑读」存 `32400` 画 `32,400`。按字面筛会出现
  「筛 `1,240` 筛不中、筛 `1240` 命中但屏幕上找不到那串」。处理见待拍板 ②b。
- **命中 0 行时只剩表头**，不加「无匹配」占位行（原型没有，且违反「普通行不铺底」的表格语言 §3.7:330-331）。
  空视图由面板那行 `命中 0 / M 行` + 结果带文案回报。
- **右键与列边界拖动共处一条带**：在列边界 ±6px 内按下右键是安全的（列宽只在 `Drag` 事件里写），
  但从边界起按住右键横向拖会连带调宽该列。属可接受边角，进 §10.3 实机项。

#### 5. 闸门（四道，逐条做负对照）

- **纯函数层**：`matchCellFold(cell, query) bool` 表驱动（空 query 恒真、ASCII 大小写、CJK、首尾空白、
  只折叠 ASCII 的边界）；`buildOrder(rows, filters, sortCol, asc)` 断「先筛后排 == 先排再筛（稳定序下等价）」、
  0 命中、全命中、越界列、筛选后 `dataIndex` 不越界。
- **交互层**（`internal/ui/components`，进程内 `input.Router`，按 §6.8-6 的规矩**一条事件一次 `Queue`、带递增 `Time`**）：
  右键表头 → 面板出现且**同帧不被自己的 dismiss 关掉**；命中区扫出坐标后点面板外 → 收起但条件保留；
  面板内敲字 → `Rows` 未变而 `VisibleRows()` 变了；`Esc` 不改条件；被选中的行筛掉后不 panic、选中态仍在数据下标上；
  `ClearFilters()` 后 `VisibleRows()==len(Rows)`。可点坐标一律由命中区扫出，不硬编码。
- **像素层**（`cmd/themecheck`）：新截图 `grid-filter.png`，两列带条件，断「该列表头底边 == `ColorPrimary`」而
  「相邻列表头底边仍是 `ColorBorderLight`」，另断**筛选标记不改变任何列宽**（与 `af-edge` 同一手法，按像素边界核对，
  不依赖字体度量）。预计新增 6~10 项断言，具体数在落地那轮回填 §8.3（方案时为 84 项 / 18 张；⚠ 落地实际 **93 项 / 19 张**，
  且「不改变任何列宽」那条改由 `filter-w` 的短带右缘边界承担，逐条见下面第 8 小节）。
- **回归不动**：`datagrid_autofit_test.go`（15 条）、`TestSortableAutoColumnReservesSortArrow`、
  `TestDataGridHoverTracksVisualRowWhenSorted`、`shell_nav_test.go` 必须全绿——尤其「列宽不变」这条，
  标记若误进 `measureColumn`，`af-edge` 就该红。全量走 §8.3 七条（含 amd64 + 386 双 `go vet`）。
- 版本按 §8.4 走 **MINOR**：`1.8.0+ui` → `1.9.0+ui`（用户可见的新交互与新标记，不是纯样式修复）。

#### 6. 待拍板清单（逐条给意见）

| # | 事项 | 建议 | 代价 |
|---|---|---|---|
| ① | 触发＝表头右键，不加常驻漏斗图标、不加表头第二行 | 采纳 | 可发现性只能靠文档与使用说明 |
| ② | V1 只有「子串包含」，不做算子 / 区间 / 正则 / 候选值清单 | 采纳 | 数值列筛不出「>1000」这类条件 |
| ②b | 热力列（耗时、逻辑读）按字面筛不中屏幕文本：**A** 这两列本轮不开筛选／**B** 匹配器忽略千分位逗号（双指针跳过 `,`，零分配） | **B** | A 让最常被筛的两列成了例外；B 多一个开关、多一组表驱动用例 |
| ③ | 筛选只影响视图，**导出不跟随** | 采纳 | 「导出内容 = 屏幕内容」这句口径要收窄成「导出的是这份结果集，不按视图裁剪」 |
| ④ | 生效标记走颜色（该列表头底边 2dp 主色带），标题不改色、不加图标 | 采纳 | 2dp 色带在 28dp 密表头里够不够显眼只有实机判得出，进 §10.3 |
| ⑤ | `Column.Filterable` 显式开，首批五张表的数据列，`#` 序号列不开 | 采纳 | 五个调用点各改列定义（纯声明，不碰数据流与 channel） |
| ⑥ | 结果带在筛选生效时改成 `共 M 行 · 命中 N`，页签标题不动 | 采纳 | 网格要新增两个只读访问器 |
| ⑦ | 版本走 MINOR `1.9.0+ui`，两份产物重出 | 采纳 | 构建 + 回填第九节 |

2026-09-23 过板：七条**全部采纳**（②b 取 B），无一条被否；「都认可，开始写代码」即本轮实现的授权。

#### 7. 落地后需要同步的文档位置（避免只改代码）

§3.7 加一条「列筛选」规范；§6.10 本节补「落地结果」；§七 使用说明加触发方式与「筛完再导」的边界；
§8.3 回填断言项数与截图张数；§10.2 把「列筛选尚未实现」改成已实现 + 剩余边界（算子/候选值清单）；
§10.3 加三条实机项（2dp 标记够不够显眼、右键与列边界拖动的边角、中文输入法在面板里的组合）；
§十一 加一行；开头行与 §九 的版本号一起递增。

#### 8. 落地结果（2026-09-23，`1.9.0+ui`）

新增 `internal/ui/components/datagrid_filter.go`（566 行，纯视图层：`database/sql`、`executor.go`、任何 channel
一行未动），`Column.Filterable` 与 `order` 置换层复用 6.10 认定的既有的那套。上面第 3 小节的六处**全部按原方案落地**，
五处偏离与三处「闸门才暴露的缺陷」如下——写在这里而不是回头抹平原文。

**偏离 ①：置换每帧重建，不做指纹门控**（第 3 小节④原文写「重建由指纹门控」）。写完后想清楚了：
新流进来的行必须扫过一遍才知道匹不匹配，**指纹省不掉这趟扫描**，能省的只有置换本身的分配——
而那份分配已经由 `orderBuf` 跨帧复用拿掉了（`datagrid.go:122`）。再加一层逐单元格拼接的指纹，
省不下扫描却先付掉拼接的分配，与 §3.17「结果集只存一份索引」是同一笔账。撤掉门控后重建落在
`refreshFilteredOrder`（`datagrid_sort.go:194` 分派），成本 = `行数 × 活跃筛选列` 次纯字节比较。

**偏离 ②：`filters` 存原文，不存归一化结果**（第 3 小节④原文写「已 trim 并 ASCII 折叠的小写查询串」）。
归一化挪到每帧的 `collectFilters`（顺手摘掉失效列）：面板重开时输入框要**回填用户敲过的那串字**，
包括大小写与千分位逗号——存归一化结果会让「1,240」在重开时变成「1240」，用户以为自己打错了字。

**偏离 ③：恒等哨兵是 `order == nil`，不是 `len(order)==0`**。这是本轮第一个真缺陷，由闸门抓出来：
`visibleCount()` / `dataIndex()` 原先按「长度为 0」判「无置换」，而命中 0 行的筛选合法地产出空置换，
于是**「一行都不该画」被渲染成「全画」**（`TestFilterZeroHitRendersNoRows` 当场红）。修法是 nil 判据 +
`refreshFilteredOrder` 末尾把 nil 换成一块非 nil 的空置换。留了断言直接钉哨兵本身，不只钉行数。

**偏离 ④：面板输入框显式 `editor.Submit = true`**。第二个真缺陷：`widget.Editor.Submit` 是零值 `false`，
而关掉它的后果**不是「Enter 没反应」而是「Enter 往条件里塞了一个空格」**——SingleLine 编辑器在
vendored `widget/editor.go` 的 command 分支把 `"\n"` 换成 `" "` 插进文本，`SubmitEvent` 永远不来，
`processFilterKeys` 收起面板那条分支成了死路。用户按回车收起面板，条件却悄悄变了。
负对照坐实：把 `true` 改回 `false`，`TestFilterEnterClosesKeepingCondition` 立刻红。

**偏离 ⑤：面板自己那块命中区（`cardTag`）是方案里没有的一笔**。第三个真缺陷：录制宏把命中链重置回根区域，
宏外登记的 `dismissTag` 因此不是面板的后代——但**面板内没有控件的那几点（`Pad8` 内缩、`FilterRowGap` 带间距）
会让顶层命中落回 `dismissTag`**，于是「点面板自己的空白处」也把它收起了（`TestFilterClearAllButtonOnlyForMultipleColumns`
扫到面板右缘空白 x=234 时红）。修法是在宏内先铺一块不透传的 `clip.Rect` + `event.Op`（`layoutFilterPanel` 开头）。
这一笔方案第 1 小节关于 `SelectBox` 的取证只说对了「控件收不到 dismiss」，没说中「空白处收得到」。

**其余按原方案，无偏离**：右键与左键排序、列边界拖动共处同一条表头带的三方互不干扰，靠的是 vendored Gio 里
`gesture.Click.Update` 忽略非主键按下（`gesture/gesture.go:234`）、`gesture.Drag` 只认 `ButtonPrimary`（`:408`），
`TestFilterHeaderRightClickOpensPanel` 顺带把「右键既没翻排序也没调列宽」两条负对照钉住；
「先收后开」的判定顺序（`processFilterDismiss` 在 `Layout` 开头，`datagrid.go:222`）成立，
同一次右键既命中「面板外」又命中另一列表头时落在「面板换列」上，不会刚弹出就被自己关掉——
这条是本轮最有价值的闸门结论，此前只能靠推断。

**闸门：25 条新单测（12 纯函数/状态 + 13 交互）+ 9 项新像素断言，逐层做过负对照**：

| 层 | 负对照（改坏什么） | 红掉的是 |
|---|---|---|
| 纯函数 | `matchCellFold` 不再跳过千分位逗号 | `TestMatchCellFold` |
| 纯函数 | `rowMatches` 的「与」退化成「或」 | `TestFilterIsANDAcrossColumns`、`TestFilterTypingFiltersLive` |
| 交互 | `cardTag` 那块命中区撤走 | `TestFilterClearAllButtonOnlyForMultipleColumns`（点面板空白即收起） |
| 交互 | `editor.Submit` 改回 `false` | `TestFilterEnterClosesKeepingCondition`（「⌤ 没收起面板」） |
| 交互 | 空置换的 nil 保护撤走 | `TestFilterZeroHitRendersNoRows` |
| 像素 | `paintFilterBand` 提前返回 | `filter-band`、`filter-w`（短带右缘 = −1） |
| 像素 | `refreshFilteredOrder` 提前返回 | `filter-row1-gone`（第 2 行的分隔线还在） |

`cmd/themecheck` 的 `grid-filter.png` 一屏两帧：静止帧与「右键 → 逐字打 `wal`」帧，九条断言里四条是负对照
（相邻列表头仍是 `BorderLight`、静止帧同一坐标是 `BorderLight`、面板那点在静止帧是 `Surface`、
第 2 行分隔线在静止帧必须**在**）。第 5 小节原文写「两列带条件」，实际按**一列生效 + 右邻列对照**收口——
两列同时生效会让「短带只属于生效列」这条失去对照物。「只画命中行」这条用行分隔线取证：
`命中 1 / 4 行` 在像素上的全部后果就是第 2 行不再画那条线，而同批断言里第 1 行的线必须在，
两条一起才排除掉「一行都不画」这种同样让第 2 条消失的走法。列宽不改这条既由 `filter-w`（短带右缘 == 该列最后一像素）
钉，也由交互层的 `TestFilterMarkerDoesNotChangeColumnWidths`（同一夹具前后比较 `columnPixelWidths`）钉。

**已知代价全部落地为文档口径**，无一条被消解：序号跳号与「导出不跟随」写进 §七 第 13 条；2dp 短带够不够显眼、
右键在列边界 ±6px 内横向拖会连带调宽、中文输入法在面板里的组合，三条进 §10.3 实机项。
计数：`themecheck` 像素断言 84→**93**、模块截图 18→**19**；`go test ./internal/... ./cmd/studio` 14 包全绿；
`gofmt`、`go vet`（amd64 + 386）零告警；`datagrid_autofit_test.go`（15 条）、`TestSortableAutoColumnReservesSortArrow`、
`TestDataGridHoverTracksVisualRowWhenSorted`、`shell_nav_test.go`、`dialog_button_gate_test.go` 回归全绿。
业务逻辑、`go.mod` 与 vendored `widget`/`gesture`/`list` 代码零改动。

---

### 6.11 结果网格「选中格点了别处不消失」：根因与方案（2026-09-24，**已落地 `1.10.0+ui`**）

**报回**（附 SQL 查询页截图，选中格落在第 3 行 `admission_time`）：「sql 查询结果，点击之后有背景，但是点击非结果窗口，
背景色不会消失。比如我点击 sql 文本输入框里，已经选择的背景颜色不会消失。」截图状态栏是 `1.9.2+ui`，与本笔无关——
这条缺陷在 `1.9.3+ui` 的源码里同样存在，不是产物落后。

**取证（三处全在共用组件 `components/datagrid.go`，与 SQL 模块无关）**：

- **赋值**：`datagrid.go:961-964` —— 点中一格写 `selectedRow`/`selectedCol`/`selectedWholeRow`，并
  `gtx.Execute(key.FocusCmd{Tag: &g.gridTag})` 把键盘焦点抢给网格。
- **读取**：`datagrid.go:171-173` 的 `cellState` 只比下标，**没有任何「网格还持不持焦」的输入**；
  `datagrid.go:693-714` 的 `processKeyboard` 只认 Ctrl+C。
- **全仓 grep `selectedRow`**：除上述两处外只剩 `datagrid.go:205-206` 的初始化 `-1`。**没有一条清除路径**——
  不是「某处忘了清」，是这个状态从设计上就只进不出。

**为什么这块残留已经是死信息**：它唯一的消费者 Ctrl+C 挂在 `key.Filter{Focus: &g.gridTag}` 上（`datagrid.go:697`），
焦点一旦落到编辑器，这条过滤就不再匹配，**复制路径当场失效**，而屏幕上那块主色底还在继续宣称「这一格被选中」。
所以本笔不必在「保留功能」与「消掉颜色」之间取舍。

**方案（已定档并落地）**：网格**不再持有键盘焦点**时清掉格级选中——点编辑器、点工具栏、点页签、切模块都会让它回到静止档。落点是 `datagrid.go` 新增的 `clearSelectionIfUnfocused`，在 `Layout` 收尾（筛选浮层画完之后）调用一次。

- **原本预留的那道「单帧 latch」是错的，已经拆掉**。当时的判断是「`gtx.Focused(tag)` 读上一帧的路由器状态，
  而 `FocusCmd` 恰好在点击那一帧执行 ⇒ 直接把 `!Focused()` 当清除条件，会把刚点中的那格当场抹掉」。
  两处独立证据把它证伪了：
  1. 读源码：`Router.execute` 对 `key.FocusCmd` 走立即路径，`changeState` 在 `e == nil` 时是
     **并入 `changes[0]`**（`router.go:570-583`），而 `Source.Focused` 读的正是 `q.state()` = `changes[0].state`
     （`router.go:189-194`）——同帧刚发的焦点命令，同帧就能读到。
  2. 翻负对照：把 latch 拆掉跑 §6.11 那三条闸门，**一条都没变红**；再在 `cmd/themecheck` 的
     `cellSelectionShot`（真 `app.NewContext` + `input.Router`，Press/Release 各占一帧）里于 Release
     那一帧采样，`cell-sel` 仍然是选中档的颜色。
  留着一条翻不红的守卫，等于留下一条「断言恒绿」和一段与源码相悖的注释，所以拆掉，并把这条时序
  记在 `clearSelectionIfUnfocused` 的注释里。真正的风险方向留给下次：如果哪天网格出现**同帧被别的
  控件抢焦点**的写法，症状会是「点格子没反应」，那时的判据是 `q.deferring`，不是这道闩。
- **不**用「在网格外铺一块透传命中区」那种写法——那正是 3.23 刚踩过的容器裁剪坑，而焦点信号本来就够了。

**范围（只此一处，不扩大）**：只管**结果网格的格级选中**（`selectedRow`/`selectedCol`/`selectedWholeRow`）。
行级 `Row.Selected`（`datagrid.go:67`，由调用方数据驱动：MSSQL/Oracle 跟踪的当前行、设置中心的当前资产）**一律不动**——
那是「哪条记录被挑中」的业务状态，不是指针痕迹。表头排序、横向滚动条都不抢焦点，因此按默认档**不算离开网格**。

**闸门（已落地，`internal/ui/components/datagrid_focus_test.go`，进程内 `input.Router` 跨帧点击）**：

| 用例 | 断言 | 负对照实测 |
|---|---|---|
| `TestCellSelectionSurvivesTheClickThatTookFocus` | 点中那一帧的帧末仍在；再空跑一帧仍在 | latch 拆掉**不会**变红（见上面那段证伪）；这条真正钉的是「焦点确实落进了网格」，是后两条不沦为恒绿空话的前提 |
| `TestCellSelectionClearsWhenFocusLeavesGrid` | 焦点被别的控件领走、指针停到格子之外 ⇒ 该格 `fill == false`，且 `selectedRow/Col/WholeRow` 三件套一起回 `-1/-1/false` | **撤掉清除 ⇒ 这条红**（实测过一次，报回的现象原样复现） |
| `TestSecondCellClickMovesSelectionWithinGrid` | 点 A 再点 B：只有 B 在选中档，A 回静止档 | 现有 `TestDataGridSelectionOutranksHover` 只测同格，测不出这条 |
| `TestCtrlCCopiesTheSelectedCellWhileGridHasFocus` | 焦点在网格时 Ctrl+C 拿得到那一格的值 | 原方案表里第 4 行「失焦后按 Ctrl+C 无值可复制」**不是**负对照：旧代码同样复制不出来（按键根本路由不到网格），拿它当闸门就是一条恒绿的空话，所以只保留能翻转的那一半 |
| `cmd/themecheck` 的 `cell-sel` / `cell-hover` 12 条 | 选中档与悬停档各自的底色不变 | 本笔**没有新增像素断言**：清除与否只在「焦点走了」这一条件下可辨，而无头像素闸门每帧都在同一套合成事件里点格子，测不到失焦残留；用假像素断言凑数不如不写 |

比原方案多钉的一条：判「选中还在不在」不能只看 `cellState` 的 `fill`——指针停在格子上时悬停档同样铺底，`fill` 会恒真。夹具里的 `selTier` 因此比底色/墨色，而不是比 `fill`。

**已知代价（写清，不消解）**：

1. 焦点走后再回到网格，要重新点一格才能 Ctrl+C——但焦点本来也得重新落进来，实际不多花动作。
2. 若将来给网格加方向键导航或「当前格」持久锚点，这条要改成**失焦降档**（保留状态、画成中性灰，即 DBeaver/Excel 的
   inactive selection）。届时的判据是「选中还带着功能」，而不是现在这样「只是指针痕迹」。

**已定档（本轮把决策权下放给我，四条全按默认落；改动都在这一个函数里，要反悔只回退一处）**：

| # | 待拍 | 落地的选择 |
|---|---|---|
| 1 | 消失（清除）还是降档（保留一块灰底） | 清除 |
| 2 | 清除信号取「键盘焦点」还是「指针按在网格外」 | 键盘焦点（不新增命中区，避开 3.23 那类坑） |
| 3 | 行级 `Row.Selected`（跟踪页当前行、设置中心当前资产）是否一起改 | 不改——它由调用方数据驱动，是「哪条记录被挑中」的业务状态 |
| 4 | 是否顺带给「执行消息」页签那侧做同类清理 | 不做，本笔只碰结果网格 |


---

### 6.12 SQL 查询支持 PostgreSQL：变更面、驱动选型与已定档（2026-09-24，**V1 已落地 `1.10.0+ui`**）

**需求**：「sql 查询支持 PostgreSQL」。这一条是**补欠账而不是加新花样**——1:1 原型里本来就有它：实例卡 `doc/db_ops_studio_complete_suite.html:584` 与 `:1550` 的 `POSTGRES` 紫色徽章、驱动下拉 `:1595` 的 `PostgreSQL (pgx / native)`，而本仓只落了 MSSQL / Oracle / MySQL。

**不要用 MySQL 那笔估工量**：先例 `592a46b`「feat: add MySQL support to SQL query module」是 10 文件 `+472/−29`（其中 `sql_query` 两文件 `+323`），但它**没碰**三块当时还不存在或后来才补的东西——`exec_procedure*.go` 的三方言 OUT 回读（`d62985c` 才有）、`script_exec.go` 切分器、以及 `dialectLabelForProfile`（那是 D6 之后补的，见 6.3.6）。PG 要落的是**全四块**。

#### 6.12.1 驱动选型：离线 + Go 1.20 双重约束下只有 `lib/pq` 一条路

| 候选 | 判定 | 依据 |
|---|---|---|
| `github.com/lib/pq` **v1.10.9** | **采用** | 纯 Go、零传递依赖；本机 module cache 里 `.zip` 齐全；其 `go.mod` 声明 `go 1.13`；在 `%TEMP%` 的临时 module 里实测 `GOPROXY=off go get` + `go build` 与 `GOARCH=386 go build` **双档通过**（未碰本仓 `go.mod`） |
| `jackc/pgx/v5`（stdlib，驱动名 `pgx`） | 不采用 | 缓存里 v5.7.2 起要求 `go 1.21`、v5.7.6/5.10.0 要 1.23/1.25，本仓锁 Go 1.20 且 `GOTOOLCHAIN=local` 不许自动升 toolchain；唯一声明 `go 1.20` 的 v5.6.0 **缓存里只有 `.mod` 没有 `.zip`**，且 pgconn / pgtype / pgio / pgproto3 四家传递依赖一个都不在缓存里 ⇒ 离线拉不动 |
| `lib/pq` v1.12.3 | 不采用 | 缓存里确实躺着这个版本，但上游 `lib/pq` 从未发布 v1.12.x（止于 v1.10.9）⇒ **来源不可核对，不引** |

要认的代价：lib/pq 不解数组/composite（`text[]` 原样 `{a,b}`）、`bytea` 给 `\x4865…` 十六进制文本、无 `COPY` 之外的流式 API；驱动名是 `postgres`。SCRAM-SHA-256（PG 12+ 默认口令算法）自 v1.10 起支持，不必另想办法。**新驱动要在两处各自 blank import**：`internal/modules/sql_query/view.go:24-25` 与 `internal/modules/settings/view.go:17-19`（这两处本来就互不复用）。

#### 6.12.2 现状：全仓没有「方言」抽象，而且**默认分支就是 MSSQL**

`config.ProfileType` 现有 **5** 个值（`internal/config/profile.go:14-18`：mssql / oracle / mysql / api / ssh），方言判断全部是 inline `switch p.Type`。`sql_query` 侧分派点合计约 **45** 处（`view.go` 28、`schema_actions.go` 11、`exec_procedure.go` 7、`exec_procedure_view.go` 1），目录查询是 **21 个** `load<方言><对象>` 自由函数——没有接口、没有查询表、没有注册表。

**本节的重点不是工作量，是五处「未知类型静默按 MSSQL 办」**。它们决定了「加了 PG 但哪里都没报错」这件事会不会重演：

| # | 位置 | 现在对第四种类型的行为 |
|---|---|---|
| 1 | `view.go:4034-4050` `quoteObjectNameForProfile` 的 `else` | 一律加 `[方括号]` ⇒ PG 的对象名引号就是错的 |
| 2 | `view.go:3866-3890` `schemaMenuSQL("source")` 落到末段 | 发出 `SELECT OBJECT_DEFINITION(OBJECT_ID(N'…'))` | *(这一行讲的 `schemaMenuSQL` 连同它的 PG 分支已在 `1.10.2+ui` 一起删掉，理由见 6.12.8；这张表记的是当时取证看到的形状，不改写)*
| 3 | `view.go:2427-2436` `profileDisplayLabel` 的 `default` | 数据源菜单显示「资产名 · MSSQL」 |
| 4 | `exec_procedure_view.go:95-112` `execProcObjectName` 的 `default` | 拼出 `[dbo].[p]` |
| 5 | `view.go:1412-1469` `loadNodeChildrenData` | **外层 `switch` 无 `default`，`children` 与 `err` 双双留 nil** ⇒ PG 连接在对象树里能展开、节点标成「在线」、子节点 0 个，**不报任何错** |

第 5 条就是 memory 里 `bit→bool` 那一族的形状——「功能像没实现，但不报错」。全仓唯一诚实的失败点只有 `buildDSN` 的 `default: 不支持的数据库类型 %q`（`view.go:583-584`）。所以本项建议**连缺陷一起修**：1–4 从 `else=default` 改成显式 `case config.ProfileMSSQL` + 会报错的 `default`，5 补 `default` 返回 error。这条独立于 PG 也该做——今天任何 `type` 拼错的资产都正掉进这四个洞里。

**配套的防御缺口**：`ConnectionProfile.Validate()`（`profile.go:161-175`）只判 ID/Name/Type **非空**，**不校验 Type 属于已知集合**（`internal/config` 至今没有 `profile_test.go`，这一层从来没闸门）。

**更要紧的是：设置中心里「类型」是下拉框的下标，不是值。** `settings/view.go:165-169` 三项列表、`:1156-1163` `switch v.Engine.Selected { case 1: oracle; case 2: mysql; default: mssql }`、`:1032-1039` 反向的 `fillForm` 同样带 `default: Selected = 0`。后果有两层：

- 加第 4 项而漏写 `case 3` ⇒ 用户点「保存」后 PG 资产**静默存成 mssql**；
- 更糟的是**降级与回滚**：`app_config.enc` 里一条 `type:"postgresql"` 被旧二进制读到 ⇒ `filtered()`（`settings/view.go:954-978`，`:961` 是写死的三元组）不把它归进任何 tab，**既看不见也删不掉**，而只要编辑另一条资产触发过 `fillForm`+`collectForm`，它的 type 就被改写成 mssql 写回磁盘。profile 存储是「裸数组 JSON + 无 version 字段 + 无迁移机制」（`profile.go:191-235`），兜不住。

建议同笔做掉：下标↔类型改成一张 `[]struct{ label string; typ config.ProfileType }`（SelectBox 仍按下标显示，但读写都过表），并给 `Validate()` 加「Type 必须 ∈ 已知集合」。两处都能各配一条负对照。

#### 6.12.3 范围分四档，V1 先拍

**V1 — 能建资产、能连、能查、能看对象树、能导出、标签正确**（本档内不含存储过程弹窗）

1. `config`：`ProfilePostgres ProfileType = "postgresql"` + `Validate()` 白名单。
2. **设置中心**：驱动表加第 4 项、`:181-185` 的默认端口分支补 `5432`（那里现在只认 `index == 2`）、`testProfile`（`:1232-1250`，default 现在报「未知连接类型」）加 case、新增 `postgresDSN`、DB 分类的三处三元组扩到四型（`filtered():961`、`StatusText():293-307`、`updateTabLabels():937-952`——后两处的「资产总数」= `db+ssh+api`，不漏桶就少算）。
3. **三处 `ProfilesByTypes(ProfileMSSQL, ProfileOracle, ProfileMySQL)` 逐一扩**：`view.go:537`（`profileByName`，漏了会报**误导式**的「请先在设置中维护数据库资产」）、`:992`（`newConnectionSchemaRoot`，漏了对象树根里没有这个连接）、`:2384`（`syncProfiles`，漏了则**在工作台点 PG 卡的「查询」按钮静默无事发生**——`OpenWithProfile` 按名字找不到就直接 `return`，连提示都没有）。
4. `buildDSN`（`:546-586`）加 case，返回驱动名 `postgres`。
5. **会话上下文三处**都要 `SET search_path TO "x"`：`applyDatabaseContext`（`:661-669`）、`executeQuery`（`:770-787`）、`prepareSchemaActionTarget`（`schema_actions.go:563-586`）。同一条 Oracle `ALTER SESSION` 字面量今天就抄了三份（`view.go:665`、`view.go:779`、`schema_actions.go:576`），PG 不该再抄第四份——建议顺手收成 `sessionContextSQL(p, target)`（算小重构，可单独拍）。
6. **对象树**：新增 `loadPostgresDatabaseList/Schemas/Tables/Views/Functions/Procedures` + `loadNodeChildrenData` 的 case 与嵌套 `NodeType` 分支（PG 与 MSSQL 同为「库→schema→四类」三层，`NodeType` 词表见 `schema_tree.go`）+ `loadCompletionColumns`（`:1343-1370`）的 case，占位符用 `$1` 而非 `@p1`/`:1`/`?`。
7. **标识符与折叠方向**：`quotePostgresIdentifier`（`"` 双写转义，字符同 Oracle、**折叠方向相反**：PG 未加引号的标识符折小写、Oracle 折大写）；`schema_actions.go:627-640` `schemaRenamedNodeName` 要判一下 PG 走哪一支（它现在只对 MSSQL 补 `schema.` 前缀、只对 Oracle 例程 `ToUpper`）。
8. **标签四处**：`sql_toolbar.go:93-107` `dialectLabelForProfile`（default 现在画成笼统的「SQL」）、`profileDisplayLabel`、`home/snapshot.go:141-156` `EngineBadge`（default 返回**小写**原串，而 `assetOrder`（`:79-91`）按徽章字符串升序分组 ⇒ 小写 `postgresql` 在 ASCII 上排在所有大写徽章之前，**PG 卡会莫名置顶**）、`:162-192` `CardFromProfile` 地址行（该并入 `case ProfileMySQL, ProfileMSSQL` 那组才有 `host:port · Database`）、`home/view.go:681-698` 副行「PostgreSQL 实例」。
9. **切分器**：`script_exec.go:54-152` 只有 5 个状态（单引号 / 双引号 / 方括号 / 行注释 / 块注释），**没有 `$tag$…$tag$`** ⇒ 任何 `CREATE FUNCTION … AS $$ … ; … $$` 里的分号都会把一条语句切成多条。这是 PG 必需项（MySQL 的 `DELIMITER` 同族缺陷当年被跳过，见待拍 4）。
10. **闸门（按 §8.3 三条腿 + 实机）**：
    - 纯函数：`postgresDSN` 逐字节、`quotePostgresIdentifier`、search_path 文案、三张标签表各加一行（落点 `execution_feedback_test.go:117-137`、`view_test.go:935` 同族、`mysql_test.go:76-80`）。
    - 交互：设置中心跨帧点击 → 引擎下拉选第 4 项 → 端口自动填 `5432` → 保存 → SQL 查询页数据源下拉出现「xxx · PostgreSQL」。**这条正是 6.12.2/第 3 条那个静默 no-op 的负对照**（漏 `ProfilesByTypes` 必红）。
    - 像素：`cmd/themecheck` 类型列今天固定 `92dp`、注释写着「ORACLE 徽章含内边距约需 50dp」（`settings/view.go:913-915`），`POSTGRESQL` 十字符会不会换行**必须实测**，不许拍脑袋加宽（违反 token 口径）。
    - 实机：`DBOPS_LIVE` 白名单按 `string(ProfileType)` 匹配（`exec_procedure_live_test.go:30-44`），`DBOPS_LIVE=postgresql` 天然可点名、闸门代码不用改；但 `liveDatabase`（`:70-87`）必须加 case，否则直接 `t.Fatalf` 说没有落点（这是**对的**行为，别改成 Skip）。
    - **本档不做**：执行存储过程弹窗、「查看创建脚本」/DDL 生成、索引节点（今天只有 MSSQL 有：`schema_actions.go:848-875`）、对象重命名、PG 跟踪。

**V2 — 存储过程 / 函数弹窗**（单独一笔，建议下一轮）：PG 是**第四种 OUT 形态**，跟已写的三家都没有共同子集——函数的 `OUT`/`INOUT` 以**返回行的列**回来（`SELECT * FROM f($1,$2)`），既不是 T-SQL 的「批处理最后一个结果集」（`readProcedureBatch` 的启发式对 PG 是错的：只有一个结果集，而它就是 OUT 表），也不是 MySQL 的会话变量，也不是 Oracle 的绑定变量；`proargmodes` 有 `b`(INOUT) 这一**真**第三档（T-SQL 目录里没有，正是 6.3.5 那处「OUT 带初值」缺陷的根源），另有 `t`(表参数)/`r`(refcursor)；而 PG 11+ 的 `PROCEDURE` 用 `CALL` 却**拿不回 OUT 值**。目录 SQL 要 `pg_proc` + `unnest(proargnames/proargmodes/proargtypes)` + `format_type`。

> **2026-09-28 订正（本段已落地，见 §6.20.18；订正两处）**：① **「`CALL` 拿不回 OUT 值」是错的**——手册（PG 11 与 18 两版都查过）明写「有 OUT 形参时 `CALL` 返回一行」，原句大概是把这个记成了那个，而真正的版本事实是**过程能带 OUT 形参是 PG 14 才允许的**（PG 14 release notes: *Allow procedures to have OUT parameters*），11～13 上根本建不出带 OUT 的过程 ⇒ 三种"拿不回"的说法都不成立；② **落地的范围是「过程」而不是「过程/函数」**：执行弹窗的入口只对 `SchemaProcedure` 开，函数的 OUT 走 `SELECT * FROM f(...)` 那一套要另开菜单入口，本批不做。落地形态见 §6.20.18（`exec_procedure_postgres.go`，回读不走 `readProcedureBatch`、OUT 位写 `NULL::类型`、目录按下标取 `pg_proc` 三数组）。

**V3 — 脚本与动作**（其中「`loadSchemaSource` 走 `pg_get_functiondef`/`pg_get_viewdef`」一条已在 `1.10.2+ui` 提前落地并接上右键，见 6.12.8）：`generateTableDDL` 的 PG 版（没有 `SHOW CREATE TABLE`，要 `pg_attribute`+`pg_constraint`+`pg_get_serial_sequence` 手拼，量级同 MSSQL 那个 `:772-846` generator）；`loadSchemaSource` 走 `pg_get_functiondef`/`pg_get_viewdef`——注意 `schema_actions.go:343` 那句 `if p.Type != config.ProfileMySQL` 是**结果形状**分叉（单列 `sql.Row` vs 多列），不是 SQL 分叉，加 PG 前必须先确认它落哪一支；`schemaRenameSQL` 的 `ALTER TABLE … RENAME TO` / `ALTER TABLE … RENAME COLUMN … TO …`。

**V4 — PG 跟踪**：原型没有 PG 跟踪页，而 `home/snapshot.go:31-37` 的 `ChainSource` 与 `layout/workbench.go:74-118` 的输入位只有 mssql/oracle 两路，首页 KPI 文案「SQL 跟踪 %d · TNS 跟踪 %d」与「两路跟踪都在跑」（`home/view.go:249-280`）把路数**写死成 2**。属新增能力，另议；`mssql_profiler` / `oracle_profiler` 的资产白名单是各自 `ProfilesByType(自己那型)`（`mssql_profiler/view.go:341-361`、`oracle_profiler/view.go:275-293`），**PG 资产不会污染这两个下拉**，这点已经安全，不用改。

#### 6.12.4 已定档（八条全按默认落，偏离见 6.12.6）

| # | 待拍 | 我的默认 | 为什么必须拍 |
|---|---|---|---|
| 1 | **对象树要不要列出别的库** | 只展开 `current_database()` 这一个库；其余库列出来但**不可展开**，右键提示「PostgreSQL 一个连接只在一个库内，请为该库另建资产」 | PG 与 MSSQL 的真实语义差别：MSSQL 能跨库（`view.go:1618-1642` 的跨库 bracket 就是为此存在），**PG 连接即定库，`SET` 换不了**。照 MSSQL 列全部库，用户点开第二个库必然拿不到对象——那是我们新造的静默坑，比不支持更坏 |
| 2 | 「数据库名 / Service Name」那一栏（`settings/view.go:177`）对 PG 装什么 | 装 **database**；schema 在 V1 里固定 `public`（或登录默认），schema 选择器另开一小笔 | 这一栏已被 Oracle 复用成服务名；`ConnectionProfile`（`profile.go:120-133`）**没有 Schema 字段**，走 `Options["schema"]` 等于新增一条隐式契约，得先认下来 |
| 3 | 实机闸门的 PG 探针落点 | 用配置里那个 database，探针名沿用 `zz_qds_probe_*`，建前容忍失败地 `DROP`、`t.Cleanup` 另起 context（memory 两条教训原样遵守）；**本机若没有 PG 就在 §10.3 记「未验」，绝不 Skip 成通过** | PG 没有 `tempdb` 那种公共可写、重启即清的库；`public` 会在用户库里留残渣，`template1` 通常禁 `CREATE` |
| 4 | 切分器两个已知缺口这次修几个 | **只加 `$tag$`**（PG 必需）；反引号那条另开一笔并写进 §10.2 | MySQL 的 `` `a;b` `` 是既存缺陷、与 PG 无关，混进来会让「加 PG」这笔的负对照范围说不清 |
| 5 | 结果显示：`boolean`→`true/false`（MSSQL `bit` 今天显示 `1/0`）、`text[]`→`{a,b}`、`bytea`→`\x4865…`、`NULL` 与文本 `"NULL"` 无法区分 | V1 **一律原样显示**，只在本节记一笔已知不对齐 | 全仓唯一的单元格格式化点是 `executor.go:265-272` `sqlValueString`（`nil→"NULL"`、`[]byte→string`、其余 `fmt.Sprint`）。要区分 NULL 得先让 `ResultSet` 带 isNull，而那是 CSV/XLS 导出共同的地基（今天 SQL 的 NULL 会以四个字符 `NULL` 进 CSV），属独立一笔 |
| 6 | PG 徽章照不照原型的紫色 | **不照**，用现有 `BadgeInfo` | 原型的 `bg-purple-500/10 text-purple-400 border-purple-500/20`（`db_ops_studio_complete_suite.html:584`）在 token 清单里没有对应档，`BadgeKind` 只有 none/success/warning/error/info（`components/badge.go:18-22`）。按已定口径「token 清单优先于原型 Tailwind 色阶」 |
| 7 | 6.12.2 的五处 default-MSSQL、`Validate()` 白名单、下标↔类型表，**算不算这一笔** | **算**（它们是 V1 的第 0 步，先落这一步再落 PG 的 case） | 不做的后果正是本轮取证看到的形状：新方言能编译、全测绿、界面上「一切像没做」。做了之后同样这些洞对「第五家」也不会再张着 |
| 8 | 回补基线 `d:\Codes\DevTools\db_ops_studio` | **不动**，等另行授权 | PG 是新增用户可见能力 + 新增一条连库路径（不是换肤），比修错更需要单独授权；且基线的 `settings` 正带着 6.12.2 那条「读到未知 type 会把它改写成 mssql 写回磁盘」的路径，回补顺序必须是**先落防御、再谈 PG** |

#### 6.12.5 已知代价（写清，不消解）

- **版本号**：V1 新增一种可连引擎，按 8.4 属 **MINOR** ⇒ `1.10.0+ui`，不是 PATCH 一档。
- **依赖**：`go.mod` 净增一个外部依赖 `github.com/lib/pq v1.10.9`（纯 Go，CGO 仍为 0，x86/Win7 不受影响，但 `bash build.sh` 两份产物字节数必然变）。
- **执行路径扩张**：这是对数据库的**第二条**新增 SQL 路径（前一条是 6.3.5 的存储过程弹窗），不属换肤；`schema` 懒加载、补全元数据、DSN、`PingContext` 全都要连真库才算验过。
- **不做服务端限行**：PG 与另三家一致走**读侧截断**（`executor.go:188-205`），这是已定产品口径（SQL 结果集不做翻页、行数只由设置里的上限决定），本笔不得回退成注入 `LIMIT n`。
- **高亮与补全零成本**：两处关键词都是**跨方言合并表**（`sql_highlight.go:70-86`、`autocomplete.go:111-124`），`gvcode` 不承担着色（着色是手写词法器 `sql_highlight.go:91-192` → `buildDisplayRuns` → `gvcode_styles.go:20-70`），所以 PG **不需要注册新语言**。已知不完美处会新增一条：`$1` 占位符会被当标识符字符扫（`sql_highlight.go:179-184`），与「反引号不涂色」「`[列]` 不涂色」同族（后者今天已有闸门在钉它的**不涂色**行为，`sql_format_test.go:62-64`，动它要一起过板）。
- **`GO` 批分隔符**：`script_exec.go` 从来没有批分隔符概念（全模块唯一的 `GO` 出现在高亮关键词里），所以 T-SQL 脚本带 `GO` 今天就报语法错——这条已作为 D3 记在 6.3.6/§10.2，PG 不新增同类问题，但也不会被这次顺手修掉。
  <br>**09-26 订正**：这一句只对**立项当日**成立。`GO` / `GO N` 后来已在 `script_exec.go:333-356` 落地（闸门 `script_exec_test.go:157-166`），今天 T-SQL 脚本带 `GO` 不再报语法错；D3 的完整现状见 6.3.6 那行的订正。

#### 6.12.6 V1 落地结果（2026-09-24，`1.10.0+ui`）

**改动面**（16 改 + 8 新，`git diff --stat` 与 `git status` 为准；全部只在副本，基线未动）：

| 落点 | 内容 |
|---|---|
| `internal/config/profile.go` | `ProfilePostgres = "postgresql"`；`Validate()` 认已知集合（未知 `type` 从「静默按 MSSQL 办」变成存不下）；`DatabaseProfileTypes` / `AllProfileTypes` 扩到四型 |
| `internal/config/dsn.go`（新） | `PostgresDSN`：`postgres://user:pw@host:port/db?application_name=DBOpsStudio2026&sslmode=…`；库名**原样**交给 `u.Path`（预转义会把 `%` 变成 `%2525`）。`sslmode` 一档自 `1.11.0+ui` 起**永远显式写出**、缺省 `disable`，不再吃 `lib/pq` 的 `require`（见 6.12.9） |
| `internal/modules/settings/view.go` | 驱动表第 4 项、默认端口 5432、`testProfile` case、`filtered`/`StatusText`/`updateTabLabels` 三处桶扩到四型；`fillForm` 读到认不出的引擎时把 `Selected` 置 `-1` ⇒ `collectForm` 拒绝保存（下拉仍显示第一项是 `SelectBox.Current()` 的既有兜底，改它波及所有下拉，不属本笔）；`1.11.0+ui` 起 PG 的表单多一格「连接加密 (sslmode)」，见 6.12.9 |
| `internal/modules/sql_query/postgres.go`（新） | schema / 关系（`relkind r,p,f` 与 `v,m`）/ 例程（`prokind`）三组目录查询、`postgresSourceSQL`、`isPostgresSystemSchema`、`quotePostgresIdentifier` |
| `internal/modules/sql_query/view.go` | `buildDSN` case + `_ "github.com/lib/pq"` 注册；`sessionContextSQL` 收口原本抄了三份的会话语句（PG 走 `SET search_path TO "x"`）；`loadNodeChildrenData` 补 PG 分支**与外层 `default:` 报错**；`profileDisplayLabel` 四型显式；`quoteObjectNameForProfile` 按方言分派；`schemaMenuItems` 对 PG 藏掉「执行存储过程」（`1.10.2+ui` 起改成按动作×方言的支持面统一收口，见 6.12.8） |
| `internal/modules/sql_query/schema_actions.go` | `schemaNodeProfile` 收敛「节点→页签→工具栏」这条查找链（菜单与动作执行共用）；PG/Oracle 的动作作用域只取 `node.Schema`，**绝不回落 `profile.Database`** |
| `internal/modules/sql_query/exec_procedure.go` | `execProcedureSupportedDialect` 与 `script()` 的定义域并置，入口按它决定给不给 |
| `internal/modules/sql_query/script_exec.go` | `$tag$…$tag$` 引号状态 **+ 反引号标识符状态**（原方案只要求前者，见下面「偏离」） |
| `internal/modules/home/*` + `sql_toolbar.go` | `POSTGRESQL` 徽章、`host:port · Database` 地址行、卡副行「PostgreSQL 实例」、工具栏方言标签 |
| `internal/ui/components/datagrid.go` | §6.11 的失焦清除（与本笔无关，同一轮落地、同一轮发版） |

**偏离 6.12.4 的两条**（都是把「待拍」按更严的一侧落）：

1. **待拍 4 说反引号另开一笔，实际同笔修了**。理由：`$tag$` 与反引号要加的是同一个状态机上相邻的两个态，分两笔要把那个 `switch` 重写两遍、负对照也要建两遍；且反引号那半的缺陷形状（`` `a;b` `` 被从中间切断）与 PG 这条一模一样。已在 §10.2 留行，注明它与 PG 无关，回补基线时不必跟着 PG 一起走。
2. **待拍 10 的「像素必须实测」没有以像素形式落**。实测确实做了，但落在布局层：那一列的徽章 `MaxLines=1`，宽度不够时是**截断**而不是折行，截图里没有第二行可看，只有量出来的自然宽度能判 ⇒ 新闸门 `settings/badge_width_test.go`（`POSTGRESQL=73px` vs 可用 `92−2×Pad8=76dp`，余量 3dp；把列宽改成 80 立刻红，已翻过）。`cmd/themecheck` 不渲染带 PG 资产的设置表，为这一条去扩它的夹具不划算。

**离线证到的程度（写清，别当成实机）**：方言 SQL 的文本、`$1` 绑定、`relkind`/`prokind` 取值集合、节点 scope 字段、DSN 逐字节（过 `pq.ParseURL` 反解）、下标↔类型往返、徽章宽度——全部由假驱动/纯函数闸门钉住，条数按 `^func Test` 数：`postgres_test.go` 21 条（其中 6 条锁的是**跨方言防御**而不是 PG 本身：未知类型不得静默走 MSSQL 分支。
6.12.7 那一笔之后是 22 条，6.12.8 之后是 24 条，下面按当时的数记账）、`dsn_test.go` 4 条、`profile_test.go` 4 条、`engine_test.go` 5 条、`badge_width_test.go` 1 条、`script_exec_test.go` 新增 3 条（美元引用、反引号、`dollarQuoteTagAt` 认开串）。假驱动是 `postgres_test.go` 开头的 `metadataDriver`（夹具入口 `openMetadataDB`，postgres_test.go:68），它把每一条到库的查询连参数一起记下来，所以「绑的是 `$1` 而不是拼串」这类断言量的是真发出去的语句。**真服务器上跑通不通是另一件事**：`DBOPS_LIVE=postgresql` 这条闸门代码就位并在默认配置下正确 SKIP，但本机没有登记任何 PostgreSQL 资产（`config.LoadProfiles()` 里没有该型），点名跑就直接 `t.Fatalf` 说没有连接可用（实跑输出与四查清单见 §10.3）。按已定口径「**没有凭据就记未验，绝不把 Skip 当通过**」，凭据不由我猜。

**依赖与供给链（一条无法闭合的口子，记在这里）**：驱动只可能是 `lib/pq v1.10.9`（6.12.1 的三重约束）。`go mod verify` 对它报**干净**；但本机离线（`GOPROXY=off`）且拿不到 `sum.golang.org`，`~/go/pkg/sumdb` 里也没有该版本的查询记录 ⇒ **无法把 `go.sum` 里的 `h1:` 与公共校验树对得上**。这不是「验过了」，是「只对了本地缓存的自洽性」。缓存里那个 `v1.12.3` 上游从未发布过，已按来源不可核对排除。有网之后第一件事是 `go mod download github.com/lib/pq` 让校验和过一遍公共 tree。

**V1 明确不含**（下一档再拍）：执行存储过程 / `CALL` 与 OUT 回读（V2，PG 是第四种 OUT 形状）、`generateTableDDL`、对象重命名、索引节点、PG 跟踪（V3/V4）。

#### 6.12.7 V1 落地之后的 review 补刀（2026-09-24，`1.10.1+ui`）

`1.10.0+ui` 出产物之后又对这一批 PG 代码做了一遍逐行 review，抓到两处**都不报错、只有真数据才看得见**的缺陷。
两处都是代码 + 闸门同一笔改，按 8.4 走 **PATCH**（`1.10.0+ui` → `1.10.1+ui`）：没有新能力，纯修错，但产物要重出。

| # | 缺陷 | 用户看到的症状 | 根因 | 落法 |
|---|---|---|---|---|
| A | `loadPostgresSchemaList` 用 `nspname NOT LIKE 'pg_%'` 排系统 Schema | **库里某个 Schema 就是不在对象树里**，不报错、无日志，刷新也没用 | LIKE 里的 `_` 是「任意单字符」通配，`pg_%` 匹配的是 `pg`+任意字符+任意串 —— 连 `pgx`、`pgs_data` 这类**合法用户 Schema** 一起排掉。而 `isPostgresSystemSchema`（实机闸门拿它做断言）用的是 `HasPrefix(name,"pg_")`，两边**不等价**，注释还写着「与查询条件里的过滤等价」 | 查询改成 `NOT LIKE 'pg!_%' ESCAPE '!'`（`!_` 让 `_` 回到字面），注释改成讲清通配陷阱 |
| B | `postgresSourceSQL` 的函数/存储过程一档 `… LIMIT 1` 前面没有 `ORDER BY` | 同一个函数节点连点两次「查看创建脚本」，**出来的 DDL 换了一份** | 重载函数在 `pg_proc` 里是同名多行，对象树用 `SELECT DISTINCT proname` 压成了一个名字 ⇒ 一个节点对应多行，`LIMIT 1` 取哪一条由执行计划决定 | 补 `ORDER BY p.oid`（取最先定义的那个重载），口径写进注释 |

A 的严重性要说清一句：**PG 服务端本来就拒绝建字面 `pg_` 开头的 Schema**，所以被这条通配多排掉的名字
（`pgx`、`pgadmin`、`pgs_data`…）**每一个都是合法用户 Schema** —— 这条缺陷没有「反正误杀的也是系统名」的退路。

**为什么 A 不能顺手改成 `left(nspname, 3)`**：那是 PG 10 才有的函数，而 schema 与表/视图这两档查询在更老的服务器上
也得跑得通（`prokind` 那一档本来就要求 PG 11+，低版本怎么办是另一条已记在 10.3 第 ④ 查的代价，不该由这一笔顺手扩大范围）。
`ESCAPE` 是 SQL 标准写法，各家都认。

**闸门三条**（`postgres_test.go`，21 → 22 条）：

1. `TestPostgresSchemaListQueryAndNodeShape` 的期望片段换成带 `ESCAPE` 的那一条。
2. **新增 `TestPostgresSchemaListFilterMatchesGoPredicate`：把 WHERE 与 `isPostgresSystemSchema` 逐名对照**——
   用 `pgLikeMatch` 按 PG 的 LIKE 语义（`%` 任意串、`_` 任意单字符、escape 之后按字面）把查询里那条 LIKE 真的跑一遍，
   与 Go 口径比 13 个名字（`pgx`/`pgs_data`/`pgaudit`/`pg`/`p` 该留，`pg_catalog`/`pg_toast`/`pg_temp_3`/`information_schema` 该排，
   `INFORMATION_SCHEMA` 是加引号建出来的用户 Schema、该留）。**为什么不做成文本断言**：文本断言只认那一串字符，
   改成另一种写法（哪怕是对的）就得跟着改断言，而语义对照认的是「排掉了哪些名字」这件事本身。实机没有凭据可跑（10.3），
   两边口径只能在这里对。
3. `TestPostgresSourceSQLByKind` 新增两条：function 与 procedure 共用同一档查询，所以两边都得出现 `ORDER BY p.oid LIMIT 1`。

**负对照逐条做过**（不是「加了断言就算」）：把 A 的 `ESCAPE '!'` 摘掉退回 `NOT LIKE 'pg_%'` ⇒ 第 1、2 条**一起红**，
第 2 条报的正是 `"pgx"：Go 口径排掉=false，SQL 的 … 排掉=true`；把 B 的 `ORDER BY p.oid` 删掉 ⇒
`TestPostgresSourceSQLByKind` 红在 `procedure source 缺稳定的重载次序`。两处都改回原样后重跑全绿。

**同一遍 review 里查过、确认没问题的**：全仓再没有第二处「LIKE 里带裸 `_`」（`oracle_profiler/engine.go:515` 那三处
LIKE 只用 `%`，是主机名域匹配、有意为之）；`postgresSourceSQL` 的视图档走 `regclass`（本身就只解析一个对象，不存在重载问题），表档仍返回空串。
**同一段里原先还写了第三条「`schemaMenuSQL` 的 PG 分支排在『非 MSSQL 就返回空串』那道闸门之前，不会被吞」—— 那句话
本身没错，但结论是错的**：那条分支根本到不了，见下面 6.12.8。同一笔把 B 的用户症状写成「连点两次『查看创建脚本』」，
在界面上同样不可能发生（PG 的右键从来没有走到过那条 SQL），缺陷本身在生成器一层是真的。

**看过但按「不是本笔」放过的**：`PostgresDSN` 只把 `Options["sslmode"]` 放进连接串，`Options` 里其它键（有人可能会填
`connect_timeout`、`target_session_attrs`）到库一侧**静默不生效**。这不算这一笔的缺陷 —— 各家都是这个形状
（Oracle 只认 `service_name`/`service`/`sid`，见 `profile.go:189-199`），要放开就得连带决定「哪些键不许覆盖
`application_name`」，那是新能力（按 8.4 属 MINOR），不是修错。留在这里备查，V2 若真有人要连超时/多主机再一并拍。
> **`1.11.0+ui` 更新这一条**：当时 `sslmode` 也在这个「放得过」的名单里，而它其实是**一个用户够不着的出口**——
> 全仓没有界面写得出 `Options["sslmode"]`，注释却让人去那里设它。那一半已经不再是「不是本笔」：现在设置中心
> 有「连接加密 (sslmode)」这一格，缺省档也一并改掉了（见 6.12.9）。**剩下的仍然放过**：其它 `Options` 键照旧静默。

#### 6.12.8 第二刀：右键「查看源码」对 PostgreSQL 根本走不通（2026-09-24，`1.10.2+ui`）

起因是回答「pgsql 还有什么没开发」——逐条走真代码而不是复述 6.12.3 的分档，才发现下面这条。**6.12.7 的 review 漏了它**，
漏因本身就是这一节最有价值的部分（见「闸门为什么没抓到」）。

| # | 落点 | 用户看到的症状 | 根因 |
|---|---|---|---|
| C | `schema_actions.go` 的 `loadSchemaSource` 按 `p.Type` 分派，只有 MSSQL / Oracle / MySQL 三个 case，其余落 `default:` | PG 对象树里右键视图 / 函数 / 存储过程 →「查看源码」→ 状态栏 `读取源码失败: 不支持的数据库类型 "postgresql"`，什么页签都不会开 | 1.10.0 把 PG 的源码查询生成器 `postgresSourceSQL` 只接进了 `schemaMenuSQL`，而 `schemaMenuSQL` 是死代码（见 D） |
| D | `view.go` 的 `schemaMenuSQL` + `schemaNodeObjectName` + `handleSchemaMenuAction` 末段 | 界面无症状（这正是它危险的地方） | #46 撤掉「选中对象后自动生成查询语句」时，把 `handleSchemaMenuAction` 的五个动作全改成提前 `return`，而 `schemaMenuItems()` 只可能发这五种 action ⇒ 末段与两个 helper 一起变成**不可达**，删的人没发现，加 PG 的人以为还在用 |

**闸门为什么没抓到（比缺陷本身更值得记）**：① `TestPostgresSourceSQLByKind` 钉的是**生成器**，生成器一直是对的；
② 实机闸门 `postgres_live_test.go` 第 5 步也**直接调生成器**（`postgresSourceSQL(node)` 之后自己 `conn.QueryRowContext`），
绕开了真调用方；③ `loadSchemaSource` / `startSchemaSourceView` 全仓**零测试**，三家老方言同样没有。
⇒ 「SQL 长什么样」验了两遍，「谁去发它」一遍都没验。这类断链不报错、不panic、编译与全量测试全绿，
只有点一下界面才会遇见。

**落法（代码 + 闸门同一笔）**：

1. `loadSchemaSource` 补 `case config.ProfilePostgres`，复用 `postgresSourceSQL`。它落在**单列 `sql.Row` 那一支** ——
   6.12.3 的 V3 留了个「先确认 `if p.Type != config.ProfileMySQL` 那句落哪一支」的前置问题，答案是这支：
   `pg_get_viewdef` / `pg_get_functiondef` 都是单列单行，与 MySQL `SHOW CREATE` 的多列形状不同。
2. 删掉不可达的 `schemaMenuSQL`、`schemaNodeObjectName` 与 `handleSchemaMenuAction` 末段（连一个早已没人发的
   `edit_view` action 一起走），它承载的断言全部迁到动作层。留着它的代价不是几行死代码，是**下一个人还会照着它以为这条链是通的**。
3. 实机闸门第 5 步改调 `NewView().loadSchemaSource(...)`，让下一次真连库跑的是界面那条路，而不是生成器的近路。

**新闸门**（`postgres_test.go` 22 → 24 条）：

- `TestLoadSchemaSourceDispatchesByDialect`：四方言各一条，假驱动收下**真发出去**的语句与绑定参数 —— MSSQL 走 `@p1` 绑定
  （对象名不拼串）、Oracle 三个 `:n`、MySQL 从多列结果里挑 `Create View` 那一列、PG 两条分别是 `pg_get_viewdef` 与带
  `ORDER BY p.oid LIMIT 1` 的 `pg_get_functiondef`。
- `TestLoadSchemaSourceRejectsUnknownDialect`：认不出的方言（`db2`）与 PG 的表 ⇒ 报错，**且一条 SQL 都不许多发**。
  6.12.6 里那句「兜底不能再回落成 T-SQL 的 `OBJECT_DEFINITION`」以前靠断字符串，如今由「零条查询」来钉，判据更硬。
- 夹具补 `openMetadataDriver`：`loadSchemaSource` 自己 `sql.Open`，要的是驱动名而不是现成的 `*sql.DB`；
  `scope` 传空串让 `prepareSchemaActionTarget` 跳过会话语句，「只收到一条查询」这个断言才只盯业务 SQL。

**负对照逐条翻红**：把 PG 那个 case 换成认不出的类型 ⇒ 两条子用例红在 `不支持的数据库类型 "postgresql"`，
**与用户看到的那句原话一字不差**；把 `schemaRenameSupportedDialect` 改成恒真 ⇒ 菜单那条红在
`PostgreSQL 表菜单 = "复制名称 | 重命名 | 导出表结构"`。两处复原后全绿。

**顺带收口的第二类（同一个缺陷形状，先例在 6.3.5）**：「重命名」与「导出表结构」对 PG 同样是**入口给了、能力没有** ——
`schemaRenameSQL` 与 `generateTableDDL` 都落 `default:`，点开只报同一句。这两条按 6.12.3 本来就在 V3，本轮**不做**；
但按「执行存储过程」已经定下的口径（`execProcedureSupportedDialect`：给一个点开就报错的入口不如不给），菜单不该继续给。
做法是把三处各写各的判断收成一张支持面 `schemaMenuActionSupported(action, type)`：`source` 对应 `loadSchemaSource` 的
switch（四家）、`rename` / `export_schema` 对应另两个 switch（三家）、`execute_procedure` 仍指向 `execProcedureSupportedDialect`。
**「认不出资产（`p == nil`）时保留全部入口」这条老规矩原样保留**（动作层那句「请先在设置中维护数据库资产」比悄悄藏一项有用），
所以 PG 的表菜单现在只剩「复制名称」，MSSQL 的表菜单三项齐全。副作用要说清：**这不是「PG 少了两个功能」**——
那两项在 `1.10.1+ui` 点了也只是报错；也不是把它们做了，V3 接上 `ALTER TABLE … RENAME TO` 与 PG 版 DDL generator 时，
只需在 `schemaRenameSupportedDialect` 里加一档，菜单自己会回来。

**据此更正两处先前的口径**：

- 6.12.3 的分档里 `loadSchemaSource` 属 **V3**，1.10.0 顺手做了生成器那半却漏了接线 ⇒ **「PG 查看源码」的能力起点是
  `1.10.2+ui`，不是 `1.10.0+ui`**。
- 6.12.7 的 B 那条把用户症状写成「连点两次『查看创建脚本』，出来的 DDL 换了一份」——在界面上这件事**不可能发生**
  （正是本条 C 的断链）。缺陷 B 本身成立，但当时只能通过生成器/实机闸门的路径发生；那段「确认没问题」里的
  「`schemaMenuSQL` 的 PG 分支排在……不会被吞」也随本节作废：那句话字面没错，结论（那条分支在用）是错的。

**定档说明**：本轮无新引擎、无新字段 ⇒ 按 8.4 走 **PATCH**（`1.10.1+ui` → `1.10.2+ui`）。但要如实写一句：
对 PG 用户而言界面上多了一条真能用的「查看源码」，这与「纯修错」不完全同源；之所以不定 MINOR，是因为这条能力
`1.10.0+ui` 的代码与文档已经承诺过（`postgresSourceSQL` 与实机闸门第 5 步都在），这一笔是**兑现承诺**而不是新增能力。

#### 6.12.9 第三刀：无 TLS 的实例上一条 PG 连接都建不起来（2026-09-24，`1.11.0+ui`）

用户报的原话是「pgsql测试连接报错提示：测试失败: pq: SSL is not enabled on the server」，附本机
`127.0.0.1:5432` 的 `pgsql` 资产截图。**这句不是配置错了，是缺省档选错了**：

- `lib/pq` 在 DSN 里**不写** `sslmode` 时按 `require` 处理，而 `require` 遇到 `ssl = off` 的服务端**不是降级成明文，
  是直接失败**（`conn.go:34` 的导出哨兵 `pq.ErrSSLNotSupported`，文案就是用户看到的那句）。
- 驱动**没有** `psql` 那个 `prefer` 档（可取值只有 `disable`/`require`/`verify-ca`/`verify-full`），
  所以「服务端支持才加密、不支持就退回明文」在**一条连接串里做不到**。
- 其余三家驱动的缺省都是「服务端不配合也照连」：`go-mssqldb` 的 `encrypt` 缺省 `EncryptionOff`（先提议 TLS、
  对方不应就继续），MySQL 侧本工具拼的 DSN 不带 `tls`。**PG 是唯一的例外**，而它恰好是这一轮新加的那一档。
- 与 6.12.5 记下的另一条同源：`dsn.go` 当时注释写着「内网没有 TLS 的实例可以在 `Options` 里显式设 `sslmode=disable`」，
  但**全仓没有任何界面写得出 `Options["sslmode"]`**（`collectForm` 只有 Oracle 会写 `Options`）。
  那条注释承诺的是一个用户够不着的出口 —— 这是本批真正要修的两件事：缺省档 ＋ 那个出口。

**取舍（三条路里选的第三条，前两条不是没想过）**：

| 方案 | 代价 | 结论 |
|---|---|---|
| ① 应用层模拟 `prefer`：先带 `require` 连，失败再带 `disable` 连一次 | 每次连接可能两遍握手、两遍认证（密码错误的现场会把「认证失败」埋在第一趟里），且「什么错该重试」是在猜驱动 | 不采 |
| ② 只对 loopback 自动 `disable` | 隐式规则：同一份配置换台机器行为就变了，`127.0.0.1` 与经端口转发到本地的实例分不出来 | 不采 |
| ③ **缺省 `disable` ＋ 界面上显式给一档** | 默认不再加密，明文跑在内网/单机上；换到一个 `ssl = on` 且 `pg_hba.conf` 只放行 `hostssl` 的实例时，用户必须自己去点那一档 | **采了** |

选③的理由是把 PG 拉回与其余三家同一口径（**能连上**是这一档功能可用的前提；三家驱动都是这个缺省），
同时不把它做成魔法：连接串**永远显式写出** `sslmode`，`PostgresDSN` 不再吃驱动的默认值，
所以「这条连接要不要加密」在配置里看得见、在日志里读得出，不必去查 `lib/pq` 的默认档是什么。

**待拍一条（我不替现场决定）**：默认不加密在医疗现场可能触及合规口径（院区之间的链路、等保测评里
「数据库传输加密」这一项）。本批的做法是**把选择摆在界面上而不是替他选**，但缺省落在 `disable` 这件事
需要他确认；若口径是「默认必须加密」，要动的有**两处且必须一起动**：`config.PostgresSSLMode()` 认不出时的兜底档、
`pgSSLModes` 的顺序（第一项即缺省档，`clearForm` 与下标越界都从它起算）。只翻一处会让「从没配过这一档」与
「配了但值认不出」落到不同档位上。代价是没配过这一档的旧资产行为会翻面——在无 TLS 的实例上，翻面之后它们会
直接连不上，也就是本批修掉的那个症状回来。
`verify-ca`/`verify-full` **没有**摆上界面：本工具没有放根证书的地方，摆上去只会换来一句更难读的驱动报错。

**闸门与实机**：`config/dsn_test.go` 那条「只在配了才下发」的期望整个换成 `TestPostgresDSNAlwaysStatesSSLMode`
（6 档输入：没写过 / 空串 / `" require "` / `"REQUIRE"` / `prefer` / `verify-full`，同时断 `PostgresSSLMode()`
与 `pq.ParseURL` 反解出来的值）；`settings/engine_test.go` 5 → 8 条，补下拉的往返
（配置→下标→界面→下标→配置→连接串）、非 PG 引擎不得漏写 `Options`、下标越界落回缺省档。
实机闸门 `postgres_live_test.go` 加两段：**2b** 读服务端 `pg_stat_ssl.ssl`（证「DSN 写了 disable」与
「这条会话真的没走 TLS」是同一件事），**2c 负对照**：把档位翻成 `require` 再连一次，服务端 `ssl = off` 时
必须以驱动那句 SSL 错误失败——本机真跑出来的正是 `pq: SSL is not enabled on the server`，
**与用户报的那句一字不差**，这同时反证了修复确实生效在同一根因上、而不是碰巧绕过了别的什么。
（离线侧也真做过负对照：把 `PostgresDSN` 改回「只在 require 时才写」，`TestPostgresDSNAlwaysStatesSSLMode`
与 `TestSSLModeDropdownRoundTripsIntoDSN` 双双翻红，报的都是「连接串里的 sslmode = ""」。）

**顺带修掉的恒绿**：同一轮里 `postgres_live_test.go` 的分类展开只探「列出来的第一个 schema」，本机那一次
`appointment` 恰好只有表、没有视图/函数/过程 ⇒ 第 5 段「走动作层的源码查询」一个对象都没拿到还整条绿。
改成逐 schema 扫到四档各有一个对象为止，样本为空时明确记「本轮没跑到（样本为空，不算通过）」。
本批真跑到的：函数源码 `billing.prevent_payment_ledger_mutation` 190 字符；视图与存储过程本机一个都没有，
**这两档的源码查询在真库上仍属未验**。

---

### 6.13 连接编辑框的「SSL 分区」：变更面、待拍四条与落地结果（2026-09-24，**已落地 `1.12.0+ui`**）

6.12.9 拍板维持 A（PG 缺省档仍是 `disable`），同时提了一条新要求：**加 SSL 勾选框，勾上之后填写 SSL 相关项**，
参考 Navicat 的 SSL 页（该页字段：`使用 SSL` 勾选框、`SSL 模式` 下拉、`验证` 分组下的
`使用验证` / `客户端密钥` / `客户端证书` / `根证书` / `证书撤销列表`，每个文件项带一个「…」浏览按钮）。

本节只回答一个问题：**这张页在我们当前用的四家驱动上，哪些字段兑现得了、哪些兑现不了、兑现的那部分要改哪些文件**。
下面每一条驱动侧结论都来自本机模块缓存里的驱动源码（含行号），不是按文档印象写的。

#### 6.13.1 四家驱动的 SSL 能力对照（逐格核过）

| Navicat 字段 | PostgreSQL `lib/pq@v1.10.9` | MSSQL `go-mssqldb@v1.7.2` | MySQL `go-sql-driver@v1.8.1` | Oracle `go-ora@v2.8.19` |
|---|---|---|---|---|
| 使用 SSL | `sslmode=disable` ↔ 非 disable | `encrypt=disable` ↔ `required`（`msdsn/conn_str.go:208-215`） | `tls=false` ↔ 其余 | `SSL=true`（`configurations/connect_config.go:228`） |
| SSL 模式（多档下拉） | **只有四档**：`disable`/`require`/`verify-ca`/`verify-full`（`ssl.go:19-51`，**无 `prefer`**） | 无「模式」概念：`encrypt` 四值 + `trustservercertificate` 布尔（`conn_str.go:62,224`） | DSN 只认 `true`/`skip-verify`/`preferred`/**已注册名**（`dsn.go:169-183`） | `SSL VERIFY` 布尔（`connect_config.go:232`） |
| 根证书 | `sslrootcert`：路径，或 `sslinline=true` 时直接放 PEM（`ssl.go:154-179`） | `certificate`：`.pem`/`.der` 都读（`conn_str.go:154-165,181-186`） | ❌ DSN 不认路径 | ❌ 只认 wallet |
| 客户端证书 / 私钥 | `sslcert` + `sslkey`（PEM 对，`ssl.go:96-151`） | ❌ 驱动无此参数 | ❌ 只能进 `*tls.Config` | ❌ 只认 wallet |
| 证书撤销列表（CRL） | ❌ 无 | ❌ 无 | ❌ 无 | ❌ 无 |
| wallet | — | — | — | `WALLET` + `WALLET PASSWORD`（`connect_config.go:169-173`） |

⇒ **同一张「SSL 页」在四家上不是同一个形状**，照抄 Navicat 的布局会给三家摆出点开就报错的入口。
`证书撤销列表` 四家都无能力 ⇒ **不做**，与 6.12.7 收口 PG 右键入口是同一条规矩（不给点开必错的入口）。

#### 6.13.2 三条必须写进代码注释的 `lib/pq` 陷阱（都是读源码读出来的，不是推测）

1. **空的 `sslcert`/`sslkey` 会静默回落到 `%USERPROFILE%\.postgresql\postgresql.crt` / `.key`**
   （`ssl.go:115-117`：判的是**值为空**而不是键在不在，只要 `user.Current()` 成功就拼家目录默认路径；
   默认文件不存在时 `os.Stat` 分支直接 `return nil` 静默跳过，`ssl.go:123-125`）。
   ⚠ 落地时把这条的**结论**改了一次：**省略空键挡不住它**——驱动看到的是「参数缺席＝空」，与「参数是空串」同解，
   而且 `pq.ParseURL` 自己就把空值参数整条丢掉（`url.go:43-47` 的 `accrue` 判 `if v != ""`），
   所以写 `sslcert=` 与不写在驱动手里也是同一个东西。这一条兜底**在连接串层面关不掉**，与 psql 同规，
   属驱动行为而非本工具缺陷。⇒ 界面上「勾了但没填客户端证书」仍要整键省略，但理由只剩配置整洁
   （不留一个看着像设置过的空字段），**不能再拿陷阱 1 当理由**；闸门也据此改成查原始串而不是反解结果（见 6.13.8）。
2. **`sslmode=require` 且 `sslrootcert` 指向的文件存在时，驱动按 `verify-ca` 处理；文件不存在时把该键删掉**
   （`ssl.go:34-39`，注释自己写着「Relying on this behavior is discouraged」）。
   ⇒ 界面上「模式 = require ＋ 填了根证书」的真实语义是**校验 CA**，而文件被挪走时会**静默退回只加密不校验**。
   这一档的文案必须说明这一点，不能只写「要求加密」。
   落地后又补了一条同源的、方向相反的事实：**`verify-ca`/`verify-full` 在没填根证书时不是「不校验」**，
   `sslCertificateAuthority` 整段跳过（`ssl.go:153-159`），于是 `x509.VerifyOptions.Roots` 是 nil ⇒
   校验拿的是**操作系统信任库**（`ssl.go:183-185` 的注释自己写着「sslrootcert or the system CA」）。
   ⇒ 现场用自签证书时，第二/第三档不填根证书会以 `x509: certificate signed by unknown authority` 失败，
   这一句写进了第七节的使用说明（标签里放不下，`pgSSLModes` 上方注释指向那里）。
3. 密钥文件权限校验在 Windows 上是空函数（`ssl_windows.go` 里 `sslKeyPermissions` 直接 `return nil`），
   所以不会撞上 psql 那套「private key file has group or world access」。**这条是好消息**，记下来免得以后
   有人照着 libpq 的文档去补一个本机永远不会触发的权限校验。

#### 6.13.3 建议的范围切法（待拍 B）

| 档 | 内容 | 为什么这么切 |
|---|---|---|
| **V1** | PostgreSQL ＋ MSSQL | 两家的证书都是**驱动自己读文件**，界面上「路径 + …」就够，不引入任何进程内状态 |
| V2 | MySQL | 必须 `mysql.RegisterTLSConfig(name, *tls.Config)`（`utils.go:57`），name 是**进程级全局注册表**：要先定「按资产 ID 命名 + 保存时覆盖 + 删除时反注册」的键规则，否则两份配置会互相盖掉 |
| V3 | Oracle | 只认 wallet（目录 + 口令），界面形态与前三家不同（选目录不是选文件），单独一刀 |

#### 6.13.4 界面形态

现有 DB 表单不是 Tab，是两列式行堆叠（`settings/view.go:619-644`，行工厂 `formRow` 在 `:704`，
字段工厂 `formField` 在 `:715`，接口 `formField` 只要求 `Layout(gio.Context, *theme.Theme)`，定义在 `:38-40`）。
⇒ 不引入 Tab 组件（那是换骨架，不属于这一刀），改成**勾上之后向下展开证书两行（第 7、8 行）**：

```
第 5 行（已存在）：数据库名 / Service Name   |  连接加密 (sslmode)   ← 现有下拉，只有 PG 出现
第 6 行（新增）：  ☑ 使用 SSL 加密           |  SSL 模式：require ▾
第 7 行（新增）：  根证书 (CA)  [路径……] […] |  客户端证书  [路径……] […]
第 8 行（新增）：  客户端私钥   [路径……] […] |  （留空位，保持行高不跳）
```

未勾选时第 7、8 行整段不画（与 6.12.9 那条「留空占位以保持行高」的规矩一致：折叠时不画，展开时一次画全）。
需要新增的控件件：
- 复选框：`material.CheckBox(th.Theme, state, label).Layout(gtx)` 已有先例（`settings/global_settings.go:1372`）。
  但 `*widget.Bool` 的 `Layout` 收的是 `*material.Theme`，**不满足**本包的 `formField` 接口，要加一个三行适配器。
- 「路径 + 浏览」组合：同样需要一个实现 `formField` 的小类型（`Flexed(1, editor)` + `Rigid(IconButton)`）。
- 浏览按钮：`components.NewIconButton`（`icon_button.go:34`）＋**已有的进程隔离原生选择框**。
  这条不用新写：`ssh_terminal/view.go:957-983` 的 `openLocalPathPicker` 已经是「goroutine 里开
  `GetOpenFileNameW`、结果走 channel 回收、期间画一行提示」的完整链路，注释里写明了为什么必须在
  独立进程里开（Win32 壳对话框自带模态消息循环，在主进程点会冻住绘制与输入，`local_folder_windows.go:115-119`）。
  要做的只是把 `chooseLocalFile` 导出（同文件里 `ChooseLocalFolder` 在 `local_folder.go:45` 已经是导出形态），
  并决定 settings 是直接依赖 `ssh_terminal` 还是把这两个函数挪进共享小包 —— **建议挪进 `internal/platform/picker`**，
  让设置中心不依赖 SSH 模块（挪动是纯搬运，不改行为）。
  ⇒ **落地时这一条改判了**：不挪。`ChooseLocalFile` 本来就在 `local_folder.go:52` 是导出形态，而 settings
  早就为了 SSH 下载目录依赖着 `ssh_terminal`（`view.go:293` 的 `v.chooseSSHFolder`）——为省一条已经存在的
  import 去新开一个包、再把两个函数搬过去，是纯粹的搬运开销，没有换来任何东西。照 `openSSHFolderPicker`
  同一条链路接：`v.chooseSSLFile = ssh_terminal.ChooseLocalFile`（`settings/view.go:263`），测试里换成桩。
  **另一处与方案不同**：浏览按钮不挂 `OnClick`，而是在帧前的 `processButtons` 里统一收
  （`pollSSLBrowseButtons`，`view.go:565`）——这是 SSH 目录按钮既有的规矩（`6.5.4`/第十一节「点了没反应」那批），
  挂在 `IconButton.Layout` 里会在同一帧里既画又改状态。

#### 6.13.5 数据模型与「一处真值」

全部落 `ConnectionProfile.Options`（`config/profile.go:176`，随 AES-256-GCM 配置一起加密），
**键名直接用驱动参数名**（`sslmode`/`sslrootcert`/`sslcert`/`sslkey`；MSSQL 用 `encrypt`/`certificate`/`trustservercertificate`），
不做二次抽象 —— 与现有 Oracle 的 `service_name`/`sid` 同形（`profile.go:188-199`）。
**只存路径，不存证书内容**：`sslinline` 存在，但把私钥 PEM 塞进配置文件等于在加密档案里躺一份私钥材料，
而驱动本来就会自己读文件，没有收益。

⚠ 这一刀顺带要处理一个既有隐患：**MSSQL 与 MySQL 的连接串有两份独立实现** ——
`sql_query/view.go:553-566` 与 `settings/view.go:1330`（MSSQL）、`sql_query/view.go:591` 与 `settings/view.go:1372`（MySQL）。
PG 之所以没踩到，是因为它已经收口成 `config.PostgresDSN` 一处（`dsn.go:43`），两边都调它，
`TestPostgresBuildDSNDelegatesToConfigHelper` 就是钉这条的闸门。
⇒ **SSL 参数必须先把 MSSQL 也收进 `config`，再往上加字段**；否则「测试连接通了、真正查询时用的是另一套参数」
这类分叉一定会出现，而且不报错。MySQL 那一份随 V2 再收。

#### 6.13.6 闸门

- **离线纯函数**（`config/dsn_test.go`）：`PostgresSSLMode` 从两档扩到四档（认不出的仍落 `disable`）；
  新增 `postgresSSLParams(p)` 一类纯函数，断言三件事——
  ① 未勾选 ⇒ 四个 SSL 键**一个都不许出现**；② 勾选但证书路径为空 ⇒ **对应键必须缺席而不是空串**（陷阱 1 的直接闸门）；
  ③ 勾选 + 填了根证书 ⇒ `sslmode` 与 `sslrootcert` 同现，并在注释里点明「此时驱动实际按 verify-ca 走」（陷阱 2）。
  现有 `TestPostgresDSNAlwaysStatesSSLMode` 与 `TestSSLModeSelectionStaysOutOfOtherEngines` 相应扩展。
  ⇒ 落地时两点不同：没有单独抽 `postgresSSLParams`，参数就在 `PostgresDSN` 里拼（那一处已经有闸门逐条钉）；
  而 ② 这条**必须拿原始连接串来断**，拿 `pq.ParseURL` 的反解结果断是恒绿的（原因与修法见 6.13.8）。
- **交互**（`settings/engine_test.go`，走进程内 `input.Router` 跨帧点击）：勾一下证书行出现、再勾一下消失；
  切引擎时 SSL 区整体消失且 `Options` 被清干净；「…」按钮的点击链路要像 6.3.6 那条导出按钮一样有闸门
  （只断 `Clicked()` 为真是抓不到「点了没反应」的，见第十一节 09-24 那行）。
  真弹窗不在闸门里跑（子进程 + 模态消息循环），只断「点了之后进入等待结果的状态、且回填路径这条分支正确」。
- **像素**：现有 93 项 themecheck 采样点**没有一项打在编辑连接表单上**（该表单根本不在离屏夹具里），
  所以「文本没显示全」那一类缺陷这一刀仍可能漏。⇒ 把 SSL 展开态加进离屏夹具，至少钉住
  「四行标签不截字」「浏览按钮贴右端而不是贴回文字后面」（`Rigid` 当弹簧那条老坑）。
  ⇒ **落地时这一条没照做**，理由与 `badge_width_test.go` 同：把那八格表单搬进离屏夹具要连夹具资产、
  分类切换、编辑态一起造，成本全在夹具上，而这两项判据（回报高度、按钮贴哪一端）**都不需要真画出来**——
  布局层的 `TestSSLExpandedFormStaysWithinHeightBudget` 与 `TestSSLSectionReportsHeightOnlyForItsEngines`
  直接量 `layoutSSLRows`/整表单的回报尺寸，比采样点更准（像素只能证明「这一处画的是那个颜色」）。
  窄窗下的折行仍只有眼睛判（§10.3）。
- **实机（必须写清边界）**：本机 PG 服务端 `ssl = off`，**任何非 disable 档都只会得到
  `pq: SSL is not enabled on the server` ⇒ TLS 成功路径在本机验不了**，这不是偷懒，是环境边界。
  能做且要做的是把 6.12.9 的负对照从一档扩到三档：`require`/`verify-ca`/`verify-full` 都必须以 SSL 类错误失败，
  且 `verify-*` 在证书文件不存在时必须以「读不到文件」失败而**不是**「连上了」。
  真·TLS 成功路径要么等一台 `ssl = on` 的实例，要么本地起自签服务端（属测试基建，另案）。
  **按 6.12.9 定的口径记「未验」，绝不因为闸门绿了就当这条能用。**

#### 6.13.7 待拍四条

| # | 事项 | 选项 | 代价 | 建议 |
|---|---|---|---|---|
| A | 缺省档 | `disable` / `require` | 翻 `require` 后所有 `ssl = off` 实例（含本机）连不上 | **已拍：维持 `disable`** |
| B | 范围 | 只做 PG / PG+MSSQL / 四家一起 | 四家一起要给 MySQL、Oracle 摆出兑现不了的字段 | **PG + MSSQL**（两家都只靠驱动读文件），MySQL 待注册表规则、Oracle 待 wallet 单独一刀 |
| C | 勾选与下拉的关系 | 下拉含 `disable` 四档 / 勾上后只留三档 | 前者会出现「勾了 SSL 却选了 disable」的矛盾态 | **勾上即三档**（`require`/`verify-ca`/`verify-full`），取消勾选＝`disable`，且**保留**已填路径（来回切不丢工作），只是下发时整段省略 |
| D | 路径不存在要不要禁止保存 | 禁止保存 / 保存放行、连接时报错 | 禁止保存会误伤 UNC、待挂载盘、还没导出的证书 | **保存放行**，错误由驱动给并被原样透传到状态行 |

**版本**：新增用户可见的设置项与字段 ⇒ 按 8.4 走 **MINOR**，`1.11.0+ui` → `1.12.0+ui`。

**边界重申**：只动副本 `db_ops_studio_ui`，基线 `db_ops_studio` 不碰；不改 `third_party/gioui` 的 `widget`/`gesture`；
本节落地前后都不 commit，除非明确要求。

#### 6.13.8 落地结果（`1.12.0+ui`，2026-09-24）

A/B/C/D 四条按上面的建议全部落地。界面上（`settings/view.go:882` 的 `layoutSSLRows`）：

```
第 6 行：☑ 使用 SSL 加密            |  （仅 PG）SSL 模式：要求加密 ▾      ← 未勾选时右半留空，行高不跳
第 7 行：根证书 (sslrootcert) [路径] […] |  客户端证书 (sslcert) [路径] […]  ← 仅 PG
第 8 行：客户端私钥 (sslkey)  [路径] […] |  （留空位）                      ← 仅 PG
        MSSQL 只画一行：服务器证书 (certificate) [路径] […] | ☑ 跳过服务器证书校验
```

三家不对称的落点全部写进 `collectSSLOptions` 的注释（`view.go:1268-1279`），因为它三条都有驱动依据：
PG 未勾选**显式写** `sslmode=disable`（不吃 `lib/pq` 的 `require` 缺省）；MSSQL 未勾选**一个键都不写**
（省略 `encrypt` 与 `encrypt=disable` 在 `go-mssqldb` 里不等价）；一旦显式写 `encrypt`，
`trustservercertificate` 就**必须跟着写**（驱动那一条的缺省会从 `true` 翻成 `false`，不写等于悄悄换了语义）。
D 按「保存放行」落：`saveSelected` 不校验路径（`view.go:1455`），驱动错误原样进状态行
（`testSelected` 的 `“测试失败: ” + err.Error()`，`view.go:1558-1560`）。

**闸门（净增 14 条离线 ＋ 1 条实机；下面逐条点名，九处「改坏即红」的负对照落点在再下面）**：
- `config/dsn_test.go` 4 → **8 条**。新增的是 `TestPostgresDSNCarriesCertPathsOnlyWhenMeaningful`
  （勾上＋空白值 ⇒ 键名连原始串里都不许出现）、`TestMSSQLDSNKeepsLegacyShapeWithoutSSL`（未启用时一个 SSL 键都不写，
  带着界面残留路径也不写）、`TestMSSQLDSNSEndsExplicitEncryptionKeys`、`TestMSSQLDSNWithInstanceKeepsSSLOptions`
  （命名实例那条路共用同一段 SSL 逻辑，否则「测试连接通了、跟踪连不上」的分叉会不报错地长回来）。
- `settings/engine_test.go` 8 → **11 条**：`TestSSLUncheckKeepsPathsButDropsThemFromDSN`（C 的后半句）、
  `TestMSSQLSSLCheckboxRoundTripsIntoDSN`、`TestFillFormResetsSSLSectionBetweenProfiles`。
- `settings/form_layout_test.go` 1 → **3 条**（原有那一条是 `TestFormHeightIsScaleInvariant`）：
  `TestSSLExpandedFormStaysWithinHeightBudget`（展开后整表单
  `pg-expanded=529dp` vs 预算 560dp）、`TestSSLSectionReportsHeightOnlyForItsEngines`（只有 PG/MSSQL 画这一区，
  且 PG 的证书行严格比 MSSQL 多一档——两家证书能力不同，相等就是分支被改坏了）。
- `settings/ssl_click_test.go`（新文件，2 条）：走真实 `input.Router` 的跨帧点击，见 6.8 第 6 小节的夹具规矩。
  勾选框坐标由 Move 扫描扫出（盲扫会撞上「测试连接/保存」，那两个回调是真的连库、真写配置）。
  第一条点三次（勾上→取消→再勾上），中间真按一次证书行的「…」按钮，让路径**由选择框给**而不是测试自己
  `setText`，于是「按钮 → 帧前 `processButtons` → 选择框 → channel → 回填到**哪一行**」整条接线第一次有了闸门；
  第二条钉「切到 MySQL 之后同一坐标再点一下必须什么都不碰」（不用 `Hovered` 判画没画——控件撤出布局后电平是残留的）。
- `settings/dsn_driver_test.go`（新文件，3 条）：把构造出来的连接串**交给驱动本体**走一遍，不需要数据库。
  这一份是本轮改判据的地方，来历见下面「本轮最贵的一条」。

**九处负对照的落点**（改坏 → 跑 → 还原，逐条真翻红）：
① 去掉 `Engine.OnChange` 里的 `resetSSLForm` ⇒ `TestSSLCheckboxGoneAfterSwitchingEngine` 红；
② 让 `layoutSSLRows` 在收起时也画证书行 ⇒ `TestSSLSectionReportsHeightOnlyForItsEngines` 红在
「mssql 勾选加密后没有变高：118px -> 118px」（**这一处只有布局层抓得到**，点击层照样绿）；
③ 空白证书值改成照样下发 ⇒ `TestPostgresDSNCarriesCertPathsOnlyWhenMeaningful` 红（见下面那条恒绿）；
④ 端口/用户/库名的空值守卫改成无条件写 ⇒ `TestPostgresDSNOmitsEmptyParts` 红在
`postgres://:@pg.example/?…`；⑤ `PostgresDSN` 忽略勾选态 ⇒ 点击闸门红在「取消勾选后仍下发证书路径」；
⑥ `sslRow` 的 `default` 分支换成客户端证书行 ⇒ 点击闸门红在「点浏览之后根证书框没回填」；
⑦ 实机侧（PG 三档）见上面那条；⑧ 把 `config.MSSQLEncryptRequired` 改回 `required` ⇒
`settings/dsn_driver_test.go` 红在「驱动没收下连接串（阶段=tls）：invalid encrypt 'required'」；
⑨ 同一处改坏再跑实机 ⇒ `TestLiveMSSQLEncryptionReachesServer` 红。
⑨ 这一条**第一次跑是绿的**：当时那句「错误里带 ssl/tls/encrypt 就算服务端拒绝 TLS」把客户端自己的
`invalid encrypt` 也放过去了，改成先把驱动那五句原话（`invalid encrypt`、`invalid trust server certificate`、
`cannot read certificate`、`certificate type`、`failed to setup TLS`）把「还没上网就失败」摘出去才抓到。
PG 那侧试过同一条防线，**没有采纳**：档位过 `config.PostgresSSLMode()` 的兜底，非法值在出串之前就被折成
`disable`，那一支永远走不到（实测把档位词改坏只会得到「竟然连上了」），留一个走不到的分支等于给假安全感。

**顺带修掉一处恒绿**（③ 的根因）：证书参数的缺席断言原来写在 `pq.ParseURL` 的**反解结果**上，
而 `ParseURL` 的 `accrue` 判 `if v != ""`（`url.go:43-47`）会把空值参数整条丢掉 ⇒ 「我们写了 `sslcert=`」
与「我们没写」在反解结果里是同一个形状，那条断言**永远绿**。改法是把「不该出现」的判据挪到**原始连接串**上
（`strings.Contains(dsn, key+"=")`），把「该出现」的留在反解结果上（只有驱动认得的键才算真能连）。
同一条发现回过去改了 6.13.2 陷阱 1 的结论：整键省略挡不住家目录兜底，理由只剩配置整洁
（`dsn.go:85-96` 与 `dsn_test.go:157-165` 两段注释已按驱动的原文改过）。

**本轮最贵的一条：`encrypt=required` 根本不是 go-mssqldb 认的值**（复盘见 ⑧⑨ 两处负对照）。
界面上那格写「需要加密」，落串时就照字面写了 `required`，而驱动的取值表
（`msdsn/conn_str.go:208-215`）只有 `mandatory/yes/1/t/true`、`disable`、`strict`、`optional/no/0/f/false`，
认不出的值直接 `invalid encrypt 'required'`。后果不是「降级成明文」而是**勾上之后每条 MSSQL 连接都连不上**，
且失败发生在拨号之前——服务端、凭据、网络全都无关，所以任何「抄一份取值表跟自己对」的断言都拦不住它：
`dsn_test.go` 里那三条 MSSQL 连接串断言当时全绿，因为它们抄的正是那个错的值。
现在 `config.MSSQLEncryptRequired = "mandatory"`（常量名说的是语义 EncryptionRequired，值是可核的取值表），
`MSSQLSSLEnabled()` 改读一组同义词（`dsn.go` 的 `mssqlEncryptOnValues`），**其中保留 `required`**：
配置里已经写着它的资产仍读成「已勾选」，下次保存自动改写成 `mandatory`——不认的话用户看到的是勾选框自己
弹回去、并且一次保存顺手把加密关掉。判据换到驱动那侧之后新增两份闸门（都不需要数据库）：
`settings/dsn_driver_test.go` 把连接串交给 go-mssqldb 走一遍（对必然拒连的 `127.0.0.1:1` 去 Ping，
驱动先解析串、后拨号，错误落在哪一步就把串的哪一段证到了），并带一条**裸串反例**钉住
`encrypt=required` 真的会被拒；`sql_query/mssql_ssl_live_test.go` 是实机 A/B。

**点击闸门找到的真缺陷**：切引擎不复位 SSL 分区。用户勾过 PG 的加密再把它拨到 MSSQL，
`collectSSLOptions` 读到的还是勾选态，于是替 MSSQL 显式写出加密档 —— 对没开 TLS 的实例
等于直接连不上，正是 6.12.9 里 `lib/pq` 那个 `require` 缺省踩的同一个坑，只是换了一家驱动。
状态层的往返测试看不见它（那两层各自都对），只有「点一下、切引擎、看配置」这条真实交互链把它撞出来。

**实机边界**（口径同 6.12.9，绝不把 Skip 当通过）：`postgres_live_test.go` 的 ssl 两查加严——
2b 按「非 disable 即应加密」判 `pg_stat_ssl.ssl`（原来只认 `require` 一档，翻成 `verify-ca` 就误判），
2c 从一档翻成**三档逐个试**。本机 PG 15.3 `ssl = off` 实跑 **PASS**：`disable` 连通，
`require`/`verify-ca`/`verify-full` 三档全以 `pq: SSL is not enabled on the server` 被拒 ⇒
下拉真的进了连接串（⑦），但**TLS 成功路径与三份证书文件的读取失败仍未验**，本机没有 `ssl = on` 的实例，
记在 §10.3。
**MSSQL 这一侧本轮跑到了实机**（本机有 SQL Server 2019 实例在 `127.0.0.1:1433`，之前记「本机无可连实例」是错的）：
`TestLiveMSSQLEncryptionReachesServer` 只读当前会话的 `sys.dm_exec_connections.encrypt_option`，
实测未勾选 = `FALSE`、勾上 = `TRUE` ⇒ 勾选框到线上这一段闭合，TLS 成功路径也顺带闭合（本机这一台做了真握手）。
两条附带取证：`CONNECTIONPROPERTY('encrypt_option')` 在这台 2019 上对未加密会话**返回 NULL**，
所以闸门读 DMV 而不读它（读它要么误判要么恒绿）；证书文件那一段不用等真库——驱动读 `certificate`
发生在拨号之前，`dsn_driver_test.go` 已把「文件不存在以 `cannot read certificate …` 失败」「扩展名只认
`.pem`/`.der`，SQL Server 导出的默认后缀 `.cer` 会被 `certificate type .cer is not supported` 拒绝」
两条钉成实跑证据。界面上的浏览按钮不按后缀筛（全程序唯一那份选择框没有筛子），所以 `.cer` 这一档
由状态行原样透传驱动那句话（口径 D），占位文本已经给了 `…\server-ca.pem` 的形状。
界面在 150%/175% 缩放下的新三行仍然只有眼睛判。

---

### 6.14 PostgreSQL 对象树补「数据库」层：Navicat 同形的四条口径（2026-09-24，**已定档并落地**）

**缘起**：用户拿 Navicat 与本工具并排看同一台 PG，问「为什么查看表的名字和 navicat 不一样」，
第一轮我答成「两边连的不是同一个库」，被顶回「确定是同一个库，都是本机的库」。查证后的结论是
**同一台实例、不同数据库**：本工具当时只有 `连接 → Schema → 分类 → 对象` 四层（`view.go:1453-1474`），
资产 `pgsql` 里填的库是 `postgres`，于是树只能给出 `postgres` 库的 18 个 schema；Navicat 是
`连接 → 数据库 → Schema → …`，点开 `lingshu` 再点 `sys`。本机实查（`psql`，只读）：
`postgres` 有 appointment…workflow 共 18 个 schema，`lingshu` 有 base/common/ext/iam/ops/public/rel sys，
`go_task_api`/`his`/`hishub` 只有 `public`——**同名 schema 在不同库里内容完全不同**，这正是树看起来「表名不一样」的直接原因。
所以这不是缺陷而是一次层级缺档：连上服务器就只能看见一个库，换库要回设置中心再建一个资产。

#### 6.14.1 四条口径（逐条可核对）

**① 形状对齐 MSSQL，不对齐 Oracle。** 新层级为 `连接 → 数据库 → Schema → 分类 → 对象`，
与 `view.go:1397-1416` 的 MSSQL 分派同形；节点形状照抄 `loadMSSQLDatabaseList`（`view.go:1047-1050`：
`NodeType:"database", Payload:名字, Database:名字`）。原来 `view.go:1454-1455` 那句注释
「没有 database 一层，是因为 PG 连接即定库，列出来也点不开」——**前半句对，后半句是被证伪的那半**：
点不开的原因是工具从来没有「按库拨号」的能力，不是 PG 不给列。PG 确实没有 `USE`，
换库必须换连接串（`SET search_path` 跨不了库），所以这一层的价值全在「点开时连对库」这一步上。

**② 换库＝换连接，但热池只服务资产自己那个库。** `schemaDBFor` 的连接池按 `profile.Name` 单键缓存
（`view.go:990-1021`），键里没有库名。跨库浏览若也塞进这张表，要么串味（拿 `postgres` 的连接去查 `lingshu` 的目录），
要么改成复合键后常驻十几个 PG 后端（本机 12 个非模板库 × `SetMaxOpenConns(4)`）——与 <500MB 那条红线（取证见 3.16~3.18）直接冲突。
决定：**目标库等于资产库里（或节点根本没带库名）走热池，否则按需 `sql.Open` + `defer Close`**，
即与查询执行路径同一个口径（`view.go:722-743`）。展开一个跨库节点多付一次登录握手（本机几毫秒、
远端几十毫秒），换来的是「收起的分支不留后端」。这条选择的代价写在 ④ 的补全那一段，不藏。

**③ 页签作用域拆两格：`page.Database` 是库，`page.Schema` 才是 `search_path`。**
`QueryPage` 今天只有 `Database` 一格（`view.go:84-105`），对 PG 塞的是 **Schema**（`sessionContextSQL` 的
PG 分支把它当 `search_path` 发出去，`view.go:816-831`）。补了库层之后一格装不下两个值，而**把库名送进
`search_path` 是 PG 最坏的一类静默缺陷**：服务端接受不存在的 `search_path` 项、不报错，之后所有非限定名解析不到
（这条防线原先由「PG 节点 `Database` 恒空」撑着，见 `postgres_test.go:137-154`、`:156-183`）。
所以新增 `QueryPage.Schema`，**只对 PG 有意义，其余三家恒空且行为一字不变**：

| 位置 | PG 的读法 | 其余方言 |
|---|---|---|
| `runQuery`→DSN（`view.go:658-679`） | `queryProfile.Database = page.Database`（定库在连接时） | 维持原样 |
| `executeQuery`→会话语句 | `sessionContextSQL(p, page.Schema)` | 仍传 `page.Database` |
| 工具栏「数据库」下拉 | 列**数据库**（`syncDatabaseOptions` 本来就吃 `NodeType:"database"`，`view.go:2319-2331`，换层后自动变） | 不变 |
| 下拉换库时 | **必须清 `page.Schema`**：留着上一个库的 schema 名，目标库里要么没有它、要么同名但是另一个对象，而 PG 不报错 | 不涉及 |
| 右键动作（`schemaActionTarget:397-436`） | `profile.Database` 换成节点的库；`scope` 仍只取 `node.Schema`，为空时**绝不**退回库名 | 不变 |

其中「动作层要连对库」这一条是本轮唯一的**行为等价性风险**：不这么改，在 `lingshu` 库点视图「查看源码」，
`pg_get_viewdef(… ::regclass)` 会发往 `postgres` 库——同名对象存在时读到**另一个库的定义**，比报错更坏。

**④ 补全 catalog 的键必须带库，跨库补全按需拨号。** `completionCatalogKey`（`view.go:1230-1239`）
今天对 PG 传的是 schema，于是 `lingshu.iam` 与 `postgres.iam` 会撞成同一个 catalog（列名互相污染，
不报错、只是补出来的列不对）。`loadCompletionColumns`（`view.go:1301-1354`）的 PG 分支同理只能看见资产自己的库。
决定：把「这次元数据读取属于哪个库、哪个 schema」收成 `(database, schema)` 一对参数，
**语义与 `page.Database`/`page.Schema` 逐字对齐**，各方言自取所需（MSSQL 用 database 做 `USE`、
Oracle/MySQL 维持现状、PG 用 database 选连接 + schema 过滤）；PG 的 `schema` 为空时退回 `public`
（默认 `search_path` 里唯一一定可查的那一档）。代价照 ②：跨库页签第一次补全会多一次拨号。

#### 6.14.2 `pg_database` 的列表口径（一条 SQL，不抄第二份）

```sql
SELECT datname FROM pg_database
WHERE NOT datistemplate AND datallowconn AND has_database_privilege(datname, 'CONNECT')
ORDER BY datname
```

- `NOT datistemplate`：排 `template0`/`template1`（Navicat 同样不显示，它们也不该被拿来建对象）。
- `datallowconn`：列出来却连不进去的库就是一个「点开永远空」的节点——正是本轮要消灭的那个症状，不能自己再造一个。
- `has_database_privilege(…,'CONNECT')`：非超管账号只列连得进去的。三条都写在 SQL 里，
  **Go 侧刻意不建第二份谓词**：§6.12 那次 `pg_%` 通配符教训的根因是「同一件事写了两份、只有一份被验」，
  这里保持一份真值就没有漂移面。因此闸门比的是「三条条件都在 + 节点形状 + 库名进 `Database` 不进 `search_path`」，
  而不是 Go/SQL 语义对照。
- Schema 一层的过滤口径不动（`isPostgresSystemSchema`，`postgres.go:44-49`），只是入口从连接节点挪到数据库节点下面，
  并给每个 schema 节点补上所属库。

#### 6.14.3 待验收

- ~~真库多库浏览~~ **已验，见 6.14.4 的实机输出**（本机 PG 15.3、用户授权的资产 `pgsql`）。
- 树多一层之后的界面：缩进、行高、`对象树搜索`（`view.go:1187-1212` 的逐层懒加载对白名单里
  `"database"` 已放行，无需改动）、以及在 150%/175% 缩放下是否需要重新看一眼，留给用户实机判。
- 既有 PG 实机闸门里「TLS 成功路径 + 三份证书文件」仍未验（本机 `ssl = off`），本轮不新增这项，见 §10.3。
- **本轮新增的一个界面开口**：PG 的「数据库」下拉现在列的是**库**，而 `search_path` 那一格
  （`page.Schema`）在界面上**没有任何指示器**——页签绑了 `lingshu.iam` 时，工具栏只看得见
  `lingshu`。数据是对的（两格各自进该去的地方），但用户读不出「这个页签的非限定名会解析到哪个
  Schema」。要补就是加第二个下拉（库 + Schema 并列）或在页签标题/状态栏上把 Schema 露出来，
  属于界面决策，留给用户拍板后再动。

#### 6.14.4 落地结果（2026-09-24，`1.13.0+ui`）

**改动面**（全部在副本 `db_ops_studio_ui`，基线 `db_ops_studio` 一字未动）：

| 位置 | 落的东西 |
|---|---|
| `postgres.go:38` | `postgresNodeSchema`：`NodeType == "database"` 直接返回空串，其余先看 `Schema` 再看 `Payload` |
| `postgres.go:60/76/112` | `postgresNodeDatabase`、`loadPostgresDatabaseList`（②那条 SQL）、`loadPostgresSchemaList`（入口从连接节点挪到库节点，每个 schema 节点补上所属库） |
| `view.go:1066` | `metadataNeedsScopedDial`：只有 PG 且「节点库 ≠ 资产库」才换连接，两侧都去空白 |
| `view.go:1084` | `(*View).metadataDBFor`：本库走热池，跨库按需 `sql.Open`（`MaxOpenConns(2)`）并回 `release` |
| `view.go:734` | `resolveExecTarget`：一次算出「DSN 里的库」与「会话语句的作用域」两格，四方言同源 |
| `view.go:4100` | `applyNodeScopeToPage`：单击对象节点时按方言回填页签两格 |
| `view.go:1326` | `completionCatalogKey(profile, database, schema)`：④的 catalog 键带上库 |
| `schema_actions.go:414` | 右键动作的 PG 分支独立成档（不再与 Oracle 共用），`scope` 走 `postgresNodeSchema` |
| `schema_actions.go:425` | 动作层把 `profile.Database` 换成节点所属库（③最后那一段的行为等价性风险） |
| `view.go:2450` | 工具栏：PG 的新页签默认落在**资产里填的库**，不再拿 `opts[0]` 当默认 |

**两处缺陷是负对照抓出来的**，不是 review 看出来的——这一节的重点不是「改了什么」而是「哪两处会静默错」：

1. `schemaActionTarget` 原来按 Oracle 的写法判断 `if node.Schema != "" { databaseName = node.Schema }`。
   新加的库节点 `Schema` 恒空、`Payload` 恰是库名，于是这句对库节点会走退路把 **库名送进 `search_path`**——
   PG 对认不出的 `search_path` 项不报错、不提示，症状是之后所有非限定名统统查不到。
   改走 `postgresNodeSchema`（那一档 `NodeType == "database"` 硬返回空串）。
   闸门：`TestPostgresActionTargetDialsTheNodeDatabase` 的库节点段。
2. 补上库层后，`syncDatabaseOptions` 的 `page.Database = opts[0]` 兜底含义变了：`opts` 现在列的是
   **树里第一个展开出来的库**，不再是「该连接的默认目标」。新页签会静默绑到一个看不出来的库上，
   而定库只发生在连接时。改为 PG 先取资产里填的库（取不到才留空给 `opts[0]`）。
   闸门：`TestSyncDatabaseOptionsPGDefaultsToTheAssetDatabase`，同文件里带一条 MSSQL 负对照，
   钉住「其余方言的 `opts[0]` 那一档行为一字不变」。

**闸门计数**：离线新增 7 条（`scope_split_test.go`：跨库拨号判据 11 例、`resolveExecTarget` 两格 10 例、
`applyNodeScopeToPage` 7 例、catalog 键、工具栏默认 + MSSQL 负对照、点击链、右键动作跨库 3 段）；
`postgres_test.go` 另有 4 条盯节点形状与 SQL 口径（`TestLoadPostgresDatabaseListQueryAndNodeShape` 三条
条件都在、`TestPostgresSchemaListQueryAndNodeShape` schema 节点带库且 `Payload` 是 Schema、
`TestPostgresCategoryNodesCarryDatabaseAndSchema` 叶子节点带库、`TestPostgresNodeSchemaFallsBackToPayload`
的 database 段）；实机 1 条新增（`TestLivePostgresCrossDatabaseTree`）。
点击链那条按 6.8 的规矩走真实函数序列（`selectDatabaseNode` → 两帧 `syncDatabaseOptions` → `addPage`），
它的两段负对照都做过变异验证：删掉 `selectDatabaseNode` 的 `else` 归零 → `back.Schema` 红；
删掉 `addPage` 末尾的一次性消费 → `plain.Schema` 红。**第一段第一次写出来是恒绿的**——
隔着一次 `addPage` 时消费逻辑已经先把作用域清零了，改成「连着选两个节点、中间不建页」才测到。

**实机输出**（`DBOPS_LIVE=postgresql go test ./internal/modules/sql_query -run TestLivePostgres -count=1 -v`，
本机 PG 15.3，只读探针，未建未删任何对象）：

```
跨库拨号成立："postgres" → 服务端 current_database() = "go_task_api"
跨库展开："go_task_api"."public" 列出 5 张表
跨库读源码成立："his" 的 function "uuid_generate_v1" 读到 161 字符
负对照成立：连到本库 "postgres" 读不到 uuid_generate_v1（sql: no rows in result set）
端到端成立：页签落在库 "go_task_api"、Schema "public"，SELECT COUNT(*) FROM "projects" 查得到 2 行
```

第四条那一行是这一整轮最值钱的证据：同一个节点、同一个作用域，只把连接换回资产自己的库就读不到定义，
说明「库」那一格真的进了查询而不是被恒绿断言蒙过去。本机 **12 个可连库里的视图和非系统存储过程数量全为 0**
（`psql` 只读实查：非系统 schema 下 `pg_class.relkind='v'` 与 `pg_proc.prokind='p'` 逐库计数均为 0），
所以「跨库读视图源码」这一档仍然只算**未验**（样本为空，不算通过，见上方第一条闸门的
「这个库一个 views 都没有」那行）——要验它得先有一个真带视图的库。

**§8.3 全量闸门**：`gofmt -l internal cmd` 空；`go test ./internal/... ./cmd/studio -count=1` 全 ok
（`sql_query` 50.5s、`ssh_terminal` 78.7s）；`go vet` amd64 与 386 零告警（两条都 exit 0）；
`go run ./cmd/themecheck` 93 项 PASS / 0 FAIL，断言条数一字未变。

---

### 6.15 设置项「退出时关闭所有连接」：现状、口径与落地（2026-09-25，**随 `1.16.0+ui` 出产物**）

**缘起**：用户给了一张设置中心截图，红框圈住一行「退出时关闭所有连接 (Close Connections On Exit)」，
副标题「退出时断开全部 SSH 终端会话与 SFTP 通道、停止监控并删除 XEvents 会话、清理数据库连接池」，开关 On。

**先说一件与直觉相反的事：这四件事今天已经在做**，只是没有开关、也没有任何地方能看出它做没做成。链路是：

- `cmd/studio/main.go:143-149`：`run()` 一进来就 `defer shell.Shutdown(ctx)`，ctx 带 **5 秒**超时；
- 关窗 → `app.DestroyEvent`（`main.go:199-201`）→ `run` 返回 → 那个 defer 执行；
- `internal/ui/layout/shell.go:364-370`：按 `views` 注册顺序逐个调实现了 `ShutdownView`（`module_view.go:16-18`）的模块。

所以这一条**不是「补上没做的清理」**，而是「给一份已经存在、但没人能验证、且有三处会静默少关的清理加一个开关」。
开关本身是次要的；真正要拍的是 6.15.2 那三处缺陷要不要同批修——不修的话「On」这个字在多开几个 SSH 页签时是假的。

**截图与代码不一致的地方，先摆出来**（避免按一张不存在的界面施工）：

| 截图上有的 | 代码现状 |
|---|---|
| 页标题「通用与确认 (General)」 | 树节点标题是「通用」（`global_settings.go:178-179`），分节头「通用 / 保留原有全局偏好。」（`:905`）。全仓没有「通用与确认」这个串 |
| 第一行「状态栏时钟 (Show Clock)」 | **不存在**。`internal/` 里 `时钟`/`Clock` 零命中（只有两处无关注释与测试里的「时钟」字样）；状态栏右侧画的是 版本 / GOOS / 内存（`shell.go:733-744`） |
| 第二行「未保存标签关闭确认 (Dirty Tab Confirm)」 | **行为在、开关不在**：`sql_query/view.go:2216-2228 askClosePage` 无条件弹（判据是页签有文本），没有任何 config 字段管它 |
| 第三行「退出程序确认 (Exit Confirm)」 | 有，但标题是「退出确认」、副标题「关闭程序时要求确认，取消则继续使用。」（`settings/view.go:992,1000`），config 键 `confirm_on_exit`（`appsettings.go:33`） |
| 底部「防抖落盘已启用 · 修改即刻保存」「完成并关闭」「恢复默认值」 | 全仓零命中。实际是「变化即写盘」，**没有防抖计时器**（`settings/view.go:1011-1020`、`global_settings.go:441-454`） |
| 双语标题「中文 (English)」 | **先例是分裂的**：左侧树的 17 个节点标题全是纯中文（`selectedNodeTitle`，`global_settings.go:156-197`），详情页的 15 处分节头里**只有 1 处**带英文（「默认行数上限 (Row Limit)」，`:874`），其余 14 处纯中文 ⇒ 双语不是主流写法 |

**因此这一节按代码里真实的那一行施工**，文案取应用现有风格；截图里那两行不存在的开关不在本批范围（待拍 ⑦）。

#### 6.15.1 关闭链路今天关什么（逐项读码核过）

`views` 的注册顺序（`shell.go:152-161`）就是关闭顺序，而这个顺序**恰好是对的：监控在连接池之前**——
`mssql_profiler.Engine.StopXEventSession`（`engine.go:351-375`）要在**自己那条还活着的连接**上执行
`ALTER EVENT SESSION … STATE = STOP` + `DROP EVENT SESSION`（`:369-373`），先关池子这条 SQL 就发不出去了。

| 序 | 模块 | 入口 | 实际动作 |
|---|---|---|---|
| 1 | MSSQL 跟踪 | `mssql_profiler/view.go:337` → `stopCaptureContext`（`:1073-1080`） | `cancel()` 停轮询 → 停+删会话 → `defer db.Close()` |
| 2 | Oracle 跟踪 | `oracle_profiler/view.go:265-278` | `cancel()` → `stopCapture`（`engine.go:174-193 Close`：`Stop()` 最多等 3 秒 + `calls.Wait()` + `conn.Close()`）→ `stopProxy`（`tnsproxy.go:118`，关 127.0.0.1 监听）→ `stopSniff`（`sniffer.go:144`，关 `SIO_RCVALL` 原始套接字） |
| 3 | SQL 查询 | `sql_query/view.go:505-527` | 三个 `cancel` → 遍历 `schemaDBs`（按资产名缓存的 `*sql.DB` 热池，`:1030-1061`）逐个 `Close()` |
| 4 | API 调试 | `api_client/view.go:418-435` | 取消在飞请求的 ctx（每页签一个） |
| 5 | SSH 终端 | `ssh_terminal/workspace.go:338-346` → `view.go:469-490` → `engine.go:332-353` | 每页：取消传输 → `sftpClient.Close()` → `Engine.Stop()`（`run.cancel()` 后**最多等 2 秒**） |
| — | 工作台 / 格式化 / 设置 | 不实现 `ShutdownView`（`settings/view.go:350-357` 是只查 ctx 的空壳） | — |

**没在关的东西**（列出来是为了让「所有连接」这四个字不被夸大）：诊断日志那 6 个 `*os.File` 句柄
（`diagnostics/*_log.go` 的 `Close*Logger` 全仓无调用者）、启动日志（`main.go:55-76`，`os.Exit(0)` 在 `:130` 会跳过它的 defer）、
API 的 `http.Transport` 空闲连接（全仓没有 `CloseIdleConnections`）。这些由进程退出兜底，本批不动。
~~SQLite 历史库（`internal/db/history.go:117`，`OpenHistoryStore` 无调用者，死代码）~~ ——**2026-09-28 从这张表里删掉**：
查询历史在 §6.20.19 接上了线，它的句柄现在由 `sql_query.View.Shutdown` 的最后一步 `closeQueryHistory()` 关掉
（闸门 `TestShutdownClosesHistoryDB` 钉住"关掉并且还能重新打开"）。

#### 6.15.2 三处「开关是 On、但没关干净」的缺陷（本批真正的技术内容）

1. **首个错误即中止**：`shell.go:366-368` 是 `if err != nil { return err }`。Oracle 的 `Close` 只要返回一次错
   （远端已断时 `conn.Close()` 会报错），后面的 SQL 查询热池、API、**全部 SSH 会话**就都不关了。
2. **预算与耗时不匹配**：`main.go:144` 给整条链 **5 秒**，而 Oracle `Stop()` 最多 3 秒、SSH 每页 `Engine.Stop()`
   最多 2 秒且**逐页串行**（`workspace.go:340` 的 for）。**开两个 SSH 页签就可能吃光预算**，此时
   `shell.go:359-363` 那条 `ctx.Done()` 直接 return，剩下的模块一个都不关。
3. **收到的 ctx 被忽略**：`ssh_terminal/engine.go:332 Stop()` 与 `oracle_profiler/engine.go:658 Stop()` 都不看 ctx，
   `ssh_terminal/view.go:469 Shutdown` 只在**最后**`select` 一次。也就是超时救不了正在阻塞的那一步，只能救「下一步别开始」。

**建议同批做**。理由：不修，这个开关的 On 档在常见场景（多开几个 SSH 页签）下就是假的；而修的方式正好是
「把关闭过程变成可断言的」，6.15.5 那几条闸门才写得出来。若判断本批只要开关、缺陷另开一批，我照办，
但那时闸门只能钉「关闭计划」而不是「真的关到了」，文档与状态提示也得跟着收窄。

#### 6.15.3 开关的口径

- **键名**：`close_connections_on_exit`，Go 字段 `CloseConnectionsOnExit *bool`。**必须用指针**：默认 On，
  而 `bool` 的零值 `false` 会被 `WithDefaults` 当成「用户显式关掉」——同一个坑 `SSHTerminalHighlight`（`appsettings.go:42-44`）
  与 `QueryRowLimit`（`:45-47`）都留过注释。配 `EffectiveCloseConnectionsOnExit()`，照 `:176-178` 的 `return s.X == nil || *s.X` 写法。
- **默认值**：On。关掉它需要理由，开它不需要。
- **OFF 的真实含义**：建议定义为「退出时不做优雅关闭，直接结束进程」（等价于今天 `main.go:101-104` 那条 panic 路径）。
  **代价要写进副标题或状态提示**：SSH 服务端会话要等 keepalive 判死才回收；MSSQL 那个 XEvents 会话是**服务器对象**，
  不 DROP 就一直挂在 `sys.server_event_sessions` 里、ring_buffer 持续占服务器内存，而 DDL 里写的是
  `STARTUP_STATE = OFF`（`mssql_profiler/engine.go:287`）⇒ 只有重启实例才没掉。对「一台实例挂十几个科室库」的现场这是真影响。
- **谁读这个值**：`Shell` 现在读设置靠注入回调（`shell.go:163` `s.confirmExitEnabled = settingsView.ConfirmOnExit`）。
  照同一形状加 `closeConnsEnabled`，由 `settings.View` 暴露 `CloseConnectionsOnExit() bool`（对应 `settings/view.go:348`）。
  **不要**在退出路径上调 `config.LoadAppSettings()`——它每次调用都重读文件（`appsettings.go:295-310`），且会读到与 UI 那一格不一致的旧值。
- **触发点**：只有窗口销毁这一条路。两点要说明：① 自绘标题栏的关闭键（`shell.go:484-497`）与 Alt+F4 / 任务栏关闭
  **最终都汇到 `app.DestroyEvent`**，所以开关管得到；但「退出程序确认」只挂在自绘那颗键上，
  **Alt+F4 会绕过确认、却仍会执行关闭所有连接**——这是现有行为，本批不改，写在这里是为了不让人以为两者同源。
  ② 程序里没有「完成并关闭」这颗键，所以「从设置页退出」这个场景不存在。
- **取消确认弹窗时**：`confirmExitCancel`（`shell.go:209-214`）只把 `confirmExit=false`，不发 `close`，因此不触发任何关闭。与直觉一致，写出来只为可核对。
- **界面文案与落位**：标题「退出时关闭所有连接」，副标题取截图那句。树上新增叶子 `nodeCloseConnections`
  （`global_settings.go:41-61` 的 iota 追加；注意 `settingsNodeState.clicks` 按 `nodeSSHTerminalHighlight+1` 定长，`:71`，加完要跟着改），
  并补 `groupOfNode`/`selectedNodeTitle`/`selectedNodeHint`/树叶子/分派/`layoutGeneralSettings` 六处
  （对应 `:132`、`:178`、`:219`、`:559`、`:747`、`:902-910`）。行的画法照 `layoutConfirmOnExit`（`settings/view.go:975-1022`）：
  `components.Switch`（`checkbox.go:84`）+ 前后值比对 + `saveSettings()`。

#### 6.15.4 改动面

| 位置 | 改什么 | 对应缺陷 |
|---|---|---|
| `shell.go:364-370` | 逐个调、**错误收集不早退**，末尾 `errors.Join` | ① |
| `shell.go:350-372` | 开关落点：OFF 时只停采样协程、跳过模块 fan-out。**采样协程必须无条件停**，否则 `runtimeWG` 漏 goroutine | 开关 |
| `main.go:143-149` | 预算从 5 秒改成一个**具名常量**，并给每个模块发子 ctx | ② |
| `ssh_terminal/workspace.go:338-346` | 各页签**并行**停机（`WaitGroup` + 每页一个子 ctx） | ② 的主因（串行 2s×N） |
| `ssh_terminal/view.go:469`、`engine.go:332` | `Shutdown` 开头先查 ctx；`Stop()` 的等待改成 `select { case <-run.done: case <-ctx.Done(): case <-time.After(2*time.Second): }` | ③ |
| `oracle_profiler/engine.go:658-671` | 同上，3 秒等待吃 ctx | ③ |

最后一行**建议本批不做**（待拍 ⑤）：`Engine.Close()` 里的 `e.calls.Wait()`（`:183`）依赖「`Stop()` 保证轮询已退出」这个结论，
改它的语义要连带那段一起重审，收益（预算不被一个死掉的远端吃光）小于风险。

#### 6.15.5 闸门

离线（新增，全部进程内、不碰网络）：
1. **纯函数**：把「该关哪些」抽成表驱动函数，`enabled=false` 返回空、`true` 返回五档（mssql / oracle / sql_query / api / ssh）。
   这是唯一能钉住「OFF 什么都不关、ON 五档一个不少」的地方。
2. **收集不早退**：`internal/ui/layout` 造两个假 `ShutdownView`（第一个返回 error），断言第二个**仍被调用**、
   且返回的 error 含第一个的信息。负对照：把 `errors.Join` 换回 `return err` 必须红。
3. **开关接线**：`settings` 包一条闸门，照 `query_row_limit_test.go:25-47` 的形状
   （`t.Setenv("APPDATA", t.TempDir())` → 改 `widget.Bool` → 跑一次 `layoutXxx` → 断言 `v.settings` 与
   `config.LoadAppSettings().EffectiveCloseConnectionsOnExit()` 双向一致），再加一条「外部改偏好后 `applyRuntimeSettings` 回灌 UI」（对应 `:396`）。
4. **并行不串行**：`ssh_terminal` 一条——造 3 个慢 `Stop` 的页签，断言总耗时 < 3× 单次耗时（而不是只断言「都关了」）。
   这条是防日后把 fan-out 改回 for 循环。
5. `gofmt -l internal cmd` 空；`go vet` amd64 + 386 零告警；`go run ./cmd/themecheck` 项数不变（本批无像素面）。

实机（§10.3，只有用户能验）：
- **ON 档**：连真 MSSQL 开跟踪 + 开两个 SSH 页签 + 跑一条查询 → 关窗 → 服务端
  `SELECT name FROM sys.server_event_sessions WHERE name LIKE 'DBOpsStudio%'` 应为空，`sys.dm_xe_sessions` 亦空；SSH 侧会话数归零。
- **OFF 档**：同样操作 → 服务端那条 XEvents 会话**应该还在**（这才是这个开关的真实代价）。验完需手动 `DROP EVENT SESSION`，或明确授权我删。
- **慢网**：拔网线 / 黑洞 22 端口后再退出 → 程序要在预算内消失，不出现「窗口没了但进程还在」。

#### 6.15.6 待拍板清单

| # | 事项 | 我的建议 |
|---|---|---|
| ① | 6.15.2 三处缺陷是否与本批同做 | **同做**，否则 On 是假的 |
| ② | 文案用不用截图的双语「中文 (English)」 | **不用**。全仓 17 个设置节点标题都是纯中文，只取「退出时关闭所有连接」 |
| ③ | 页标题要不要改成「通用与确认」 | **不改**，超出红框范围 |
| ④ | OFF 这一档是否允许存在 | **允许**，但副标题与文档写清「XEvents 会话会留在服务器上」 |
| ⑤ | Oracle `Engine.Stop()` 要不要改成吃 ctx | **本批不改**，只改 SSH |
| ⑥ | 总预算取值 | 8 秒（SSH 并行后单页 2 秒 + Oracle 3 秒 + 余量），写成 `main.go` 常量而不是散在字面量 |
| ⑦ | 截图里那两行（状态栏时钟 / 未保存标签关闭确认） | **不在本批**。要哪一行请单独点名：第二行是「给已有行为加开关」，第一行是新能力（状态栏现在没有时钟） |
| ⑧ | 版本号 | `1.16.0+ui`（MINOR：新增设置项与偏好字段，不动存储格式，无破坏性变更）。若与 §6.16 同批交付，两条共用一个 MINOR 号；分开交付则本条 `1.16.0`、§6.16 顺延 `1.17.0` |

**09-26 追记**：①–⑥ 与 ⑧ 已随 6.15.7 的落地结果生效。**⑦ 那两行仍按建议不做**——状态栏时钟是新能力、"未保存标签关闭确认"是给已有行为加开关，两者都要单独点名才动。

#### 6.15.7 落地结果（2026-09-25，**随 `1.16.0+ui` 出产物**）

6.15.6 那八条按建议档全部成立：① 三处缺陷同批、② 纯中文标题、③ 页标题不动、④ OFF 保留但把代价写进
副标题与状态提示、⑤ Oracle 的 `Engine.Stop()` 不动、⑥ 总预算 8 秒具名常量、⑦ 截图里那两行不做。
⑧ 版本号留给本批（§6.15–§6.19）那一次交付构建统一递增，所以标题上还没有 `1.16.0+ui`——**这一批代码在、产物不在**。

**代码落点**（行号是落地当日的实测值）：

| 位置 | 落成的样子 |
|---|---|
| `config/appsettings.go:53` | `CloseConnectionsOnExit *bool`，键 `close_connections_on_exit` |
| `config/appsettings.go:130-132` | `WithDefaults` 里补 `BoolPtr(true)` |
| `config/appsettings.go:232-234` | `EffectiveCloseConnectionsOnExit()`：`return s.X == nil \|\| *s.X` |
| `settings/view.go:206, 360` | 格子 `closeConnections widget.Bool` + 读数口 `CloseConnectionsOnExit()` |
| `settings/view.go:993-1050` | `layoutCloseConnections`：`components.Switch` ＋ **与偏好比对**的收敛判据（`:996`），改动即 `saveSettings()`，OFF 的状态提示直接写「XEvents 会话会留在服务器上」 |
| `settings/global_settings.go` | 叶子 `nodeCloseConnections` **插在 `nodeExitConfirm` 之后**而不是追加到枚举末尾——`clicks` 按 `nodeSSHTerminalHighlight+1` 定长，插在前面数组不用改，而顺序要和「通用」页上那行的视觉顺序一致。`groupOfNode`/`selectedNodeTitle`/`selectedNodeHint`/树/`applyRuntimeSettings`/`layoutGeneralSettings` 六处一起接 |
| `ui/layout/shell.go:373` | `shutdownStageBudget = 4s`：**每个模块一份**子预算 |
| `ui/layout/shell.go:384-395` | `shutdownTargets(views, enabled)` 纯函数：OFF ⇒ `nil`，ON ⇒ 按注册顺序挑出实现了 `ShutdownView` 的 |
| `ui/layout/shell.go:397-440` | `Shutdown`：无条件停采样协程 → 等 `runtimeWG` → **复查 ctx** → 逐个关闭，错误带 `%T` 后收集、`errors.Join` 汇总；每步之间查 `ctx.Err()`，预算没了就 `break` |
| `cmd/studio/main.go:88, 162` | `shutdownBudget = 8s` 具名常量（原来是一句散着的 `5*time.Second`） |
| `ssh_terminal/workspace.go:344-369` | 各页签**并行**停机，抽成 `shutdownTabsConcurrently(ctx, stops)` 好单独断言；错误按下标归位，汇总顺序仍等于页签顺序 |
| `ssh_terminal/engine.go:44-47, 340-361` | `stopWaitGrace = 2s`；`Stop(ctx)` 的等待改成 `run.done` / `ctx.Done()` / 宽限三档谁先到算谁 |
| `ssh_terminal/view.go:469-476` | `Shutdown` 开头查 ctx：预算用尽就不再开始 `sftpClient.Close()` 与等 run |
| `ssh_terminal/view.go:803-805` | `teardownEngine`（用户主动关页签）传 `context.Background()`：那条路径不在退出预算里，等满 2 秒可接受 |

**与 6.15.4/6.15.5 的三处订正**（施工时发现的，文档以这一节为准）：

1. 6.15.5 第 1 条写「ON 返回五档」。实测 `NewShell` 的注册表里实现 `ShutdownView` 的有**六**份：前五档之外还有
   `settings.View`（`:350-357` 是只查 ctx 的空壳）。闸门按 `%T` 把六个名字写死，所以「新模块漏接 Shutdown」仍会红；
   准确说法是**五档真关东西 + 一档空壳**。
2. 每模块子预算（4 秒）这一档不在 6.15.4 的改动面表里，是落地时补的：总预算 8 秒只保证「进程最多再留 8 秒」，
   挡不住**第一个**卡死的模块吃光它。有了子预算，`wg.Wait()` 那一类等待的上界才从「模块数 × 各自内部超时」
   变成「子预算」。
3. SSH 的并行落地成了 `shutdownTabsConcurrently` 这个可单独调用的函数——6.15.4 只说「WaitGroup + 每页一个子 ctx」。
   实际**共用一份 stage ctx**（不再每页再切一层）：一页一份子预算等于把预算按页签数放大，而 `View.Shutdown`
   开头已经有 ctx 检查，页与页之间不需要互相设防。

**闸门 18 条**（新增，全部进程内、不碰网络。`CGO_ENABLED=0` ⇒ `-race` 跑不了，所以并行的那条按**峰值并发计数**判，
不是只掐墙钟）：

- 关闭计划（`internal/ui/layout/shutdown_test.go`）：`TestShutdownTargetsPlanIsSwitchControlled`（OFF ⇒ 空、
  ON ⇒ 恰好按注册顺序）、`TestNewShellPlansEveryConnectionHolder`（真实 `NewShell` 的六档名字写死）
- 收集与预算（同上）：`TestShutdownCollectsEveryModuleError`、`TestShutdownSwitchOffSkipsModulesButStopsSampler`、
  `TestShutdownGivesEachModuleItsOwnBudget`、`TestShutdownStopsStartingNewWorkAfterBudget`、
  `TestShutdownNeverStartsCleanupAfterCallerGaveUp`
- SSH 并行（`ssh_terminal/workspace_shutdown_test.go`）：`TestShutdownTabsRunsPagesInParallel`（峰值必须 == 3）、
  `TestShutdownTabsCollectsEveryPageError`、`TestShutdownTabsHonoursCallerContext`、`TestWorkspaceShutdownWithNoTabsIsNoop`
- 引擎与视图吃 ctx（`ssh_terminal/engine_stop_test.go`、`view_shutdown_test.go`）：
  `TestEngineStopGivesUpWithCallersBudget`（`run.done` 永不关闭，断言 Stop 在**宽限用完之前**返回）、
  `TestEngineStopWithoutRunIsNoop`（负对照护栏：没跑过 run 不许发状态回调）、
  `TestViewShutdownSkipsCleanupAfterBudget`（两半都断言，防「守卫改成无条件早退」）
- 开关接线（`settings/close_connections_test.go`）：`TestCloseConnectionsTogglePersistsForShellReader`（格子/偏好/
  落盘/Shell 读数四处双向一致）、`TestCloseConnectionsReflectsExternalChange`、`TestGeneralSettingsPageRendersCloseConnections`
- 偏好默认（`config/appsettings_test.go`）：`TestCloseConnectionsOnExitDefaultsOn`，另把往返闸门
  （`:30, 33`）的字段清单补上这一项

**负对照 10 条，逐条真跑红再改回绿**（这一串是 6.15.5 要求的形式，不是推演）：① `errors.Join` 换回首个错误就
`return` ⇒ `TestShutdownCollectsEveryModuleError` 红（「只关闭了 [oracle]」）；② 删掉循环里的 `break` ⇒
`TestShutdownStopsStartingNewWorkAfterBudget` 红；③ 把子预算换成直接传 `ctx` ⇒
`TestShutdownGivesEachModuleItsOwnBudget` 红（「拿到的 ctx 没有超时」）；④ `shutdownTargets` 的 `enabled` 写死 `true`
⇒ `TestShutdownSwitchOffSkipsModulesButStopsSampler` 红；⑤ 抽掉 select 之后那次 `ctx.Err()` 复查 ⇒
`TestShutdownNeverStartsCleanupAfterCallerGaveUp` 红（那条闸门要跑 64 轮才压得住 select 的随机挑拣，单轮是抛硬币）；
⑥ 页签 fan-out 改回同步 for ⇒ `TestShutdownTabsRunsPagesInParallel` 红（「同时在停的页数=1」）；
⑦ 删掉 `WithDefaults` 里那三行 ⇒ `TestCloseConnectionsOnExitDefaultsOn` 红（**只有非空那一支抓得住**：
`Effective...` 对 `nil` 也返回 true，光断言默认值开是恒绿的）；⑧ `layoutCloseConnections` 的 `if changed` 短路成
永假 ⇒ `TestCloseConnectionsTogglePersistsForShellReader` 红；⑨ 抽掉 `Engine.Stop` 等待里的 `case <-ctx.Done()` ⇒
`TestEngineStopGivesUpWithCallersBudget` 红（实测等满 2.01 秒）；⑩ 抽掉 `View.Shutdown` 开头那道 ctx 检查 ⇒
`TestViewShutdownSkipsCleanupAfterBudget` 红。⑨⑩ 之间夹了一次**假阳性教训**：第一次用 `perl -0pi` 做 ⑩ 时替换
静默没命中，测试当然还是绿的，我差点把「绿」记成「这条断言抓不到」——grep 复核文件之后改用 Edit 重做才见到真红。
**sed/perl 之后必须 grep 确认落没落地**，这条仓库里已经记过一次，这次是它自己又犯了一遍。

**§8.3 全量**：gofmt 干净、`go test ./internal/... ./cmd/studio` 全绿、vet amd64/386 零告警、`themecheck` 110 项
PASS / 0 FAIL / 21 图（本批无像素面，计数与 1.15.3 相同）。**实机三项未验**，见 §10.3。

### 6.16 设置项「监控采集间隔」：从 100 毫秒起档（2026-09-25 立项，09-26 落地，**随 `1.16.0+ui` 出产物**）

**缘起**：用户的第二张原型图，「数据库与查询」页第四行「监控采集间隔 (Monitor Interval)」，档位显示 1 秒，
副标题「SQL Server / Oracle 活动监控的轮询频率（最低 300 毫秒）」；口头口径把下限压到 **100 毫秒**（比原型更低）。

**这张图里只有第一行是真的**：「默认行数上限」确实存在（`global_settings.go:874-877` + `:887-900`），
而「只读模式保护 (Read Only)」与「执行超时 (Query Timeout)」在全仓零命中（`internal/` 里的 `ReadOnly`
全是编辑器只读属性，与设置无关），页标题与底部那三格同样不存在——口径与 §6.15 开头那张表一致，不再重复。

#### 6.16.1 三个实测到的现状数字（这一节的技术内容全从这里开始）

1. **MSSQL 现在是 33 毫秒一询**。`mssql_profiler/engine.go:378` 是 `time.NewTicker(time.Second / RefreshFPS)`，
   而 `RefreshFPS = 30` 的注释写着「Gio 视口节流刷新率」（`engine.go:25-26`）。
   **一个后端采集频率参数，钉在 UI 帧率常量上**，与「多久该问一次服务器」无关。
2. **Oracle 是 500 毫秒，而且那个槽位没接线**。默认在 `oracle_profiler/engine.go:91-92`（`cfg.Interval <= 0 ⇒ 500ms`），
   而 `view.go:667` 建引擎时**根本没传 `Interval`**（字段在 `EngineConfig` 里存在，`engine.go:32`，无人赋值）。
   即 Oracle 有槽位没接线，MSSQL 连槽位都没有。
3. **每次轮询都不便宜**。`pollOnce`（`mssql_profiler/engine.go:390-421`）每次把**整个 ring_buffer 的 XML 全量读回**
   （`SELECT CAST(t.target_data AS nvarchar(max)) FROM sys.dm_xe_session_targets … WHERE s.name = @p1`），
   回本机再用 `e.seen` 去重（`:430-442`）。30 次/秒 × 全量 XML = 30 次/秒的重复传输与解析，
   服务端每次都要为读 target 的内存做事。

**关键的一条：33 毫秒这一档在效果上是浪费，不是「更实时」。** 会话 DDL 里写的是
`MAX_DISPATCH_LATENCY = %d SECONDS`，默认 **3 秒**（`engine.go:171-175`，且低于 1 秒会被夹回 1 秒），
含义是事件在服务端**最多可以憋 3 秒**才落进 ring_buffer。客户端问得再快，看到的仍是 3 秒前的世界。
所以这条设置真正的形态是**一对**：轮询间隔 + 与之配套的 `MAX_DISPATCH_LATENCY`。
**只改前者、100ms 档照样 3 秒才见事件，用户会以为设置没生效**——这是本批最容易做错的地方，
也是 6.16.4 第 4 条闸门存在的理由。

顺带把那个夹取的根因说清：`withDefaults` 里「< 1 秒 ⇒ = 1 秒」（`engine.go:174-175`）不是服务端的约束，
是为了护住 DDL 的格式化 `int(cfg.DispatchLatency/time.Second)`（`:293`）——300ms 会被整除截成 0。
而 `MAX_DISPATCH_LATENCY = 0` 在 SQL Server 里是**合法值**（尽快派发）。
所以要支持 100/200ms 档，正确做法是把 0 这一档**显式写出来**，而不是靠夹取绕开（待拍 ③）。
原型那句「最低 300 毫秒」大概是按「人眼看不出一秒内的刷新」给的；这里真正的约束是 dispatch latency 与服务端读放大，
两者一起降下来之后 100ms 是自洽的。

#### 6.16.2 档位与默认

`monitorIntervalOptions` 照 `queryRowLimitOptions` 的 `struct{value int; label string}` 形状
（`global_settings.go:265-288`），值存**毫秒**：

| 档位 | 标签 | 配套 `MAX_DISPATCH_LATENCY` | 适用 |
|---|---|---|---|
| 100ms | 「100 毫秒」 | 0（尽快） | 本机 / 内网小实例，抓瞬时突发 |
| 200ms | 「200 毫秒」 | 0 | 同上 |
| 500ms | 「500 毫秒」 | 0 或 1s | 与 Oracle 今天同档 |
| 1 秒 | 「1 秒」 | 1s | 原型显示的那一档 |
| 2 秒 / 5 秒 | 「2 秒」/「5 秒」 | 2s / 5s | 生产大实例，把读放大压到最低 |

**默认档建议 500 毫秒**（待拍 ②）。三条理由：① 它等于 Oracle 今天的值，Oracle 侧零行为变化；
② 它把 MSSQL 从 30 次/秒降到 2 次/秒，**15 倍的读放大削减**，而由于 dispatch latency 默认 3 秒，
**这个削减在界面上看不出任何差别**（今天那 28 次/秒里绝大多数读到的是同一份 XML）；
③ 100ms 当默认会在无人知情时把「每次全量读 ring_buffer」变成 10 次/秒，打在科室共用的实例上。

#### 6.16.3 生效时机（必须拍）

两个引擎的 ticker 都在**启动轮询 goroutine 时**建一次（`mssql engine.go:378`、`oracle engine.go:613`），
改设置不会传导到正在跑的会话。

- **A（建议）：下一次开始捕获时生效**，并在该行下方写一行说明：「正在捕获的会话按原间隔继续，
  下一次点「捕获」时按新档位。」与「默认行数上限」那条的「改动即时生效」（`global_settings.go:880`）形成明确区分，
  免得用户以为按了没用。
- B：热切换。MSSQL 侧光 `ticker.Reset` 只解决一半——dispatch latency 是**服务端会话属性**，
  要改必须 `ALTER … STATE = STOP` + `DROP` + `CREATE` 重建，捕获中的事件流会断、ring_buffer 会清空。
  代价在这里摆明，不建议本批做。

#### 6.16.4 改动面（照「默认行数上限」那条的既有接线，五步）

| 位置 | 落的东西 |
|---|---|
| `config/appsettings.go` | `MonitorIntervalMS *int json:"monitor_interval_ms,omitempty"` + `DefaultMonitorIntervalMS = 500` + `WithDefaults` 补档 + `EffectiveMonitorIntervalMS()`。用指针的理由与 `QueryRowLimit`（`:45-47`）同一条 |
| `settings/global_settings.go` | `nodeMonitorInterval`（iota 追加；`settingsNodeState.clicks` 按 `nodeSSHTerminalHighlight+1` 定长，`:71`，要跟着改）、`groupOfNode` 归 `nodeDatabase`（`:130`）、`selectedNodeTitle`（`:156-197`）、`selectedNodeHint`（`:199-234`）、树叶子（`:552-559`）、分派（`:747`）、`layoutDatabaseSettings` 加行（`:871-884`） |
| `settings/global_settings.go` | `monitorIntervalOption` / `…Options` / `…Labels` / `monitorIntervalIndex` / `monitorIntervalValue` 五件套，与 `:265-309` 同形，含「列表外的历史值回落默认档」那条兜底（`:296-302`） |
| `settings/view.go` | `monitorIntervalSelect` 字段 + `NewSelectBox(monitorIntervalLabels(), "")` + `Width = settingsDetailSelectWidth`（对应 `:331-332`）+ `SetMonitorIntervalChanged(func(ms int))`（对应 `:361-381` 那一组回调）+ `applyRuntimeSettings` 回灌（对应 `:418-420`） |
| `ui/layout/shell.go` | `settingsView.SetMonitorIntervalChanged(…)` 接线，**同时下发给 mssql 与 oracle 两个视图**（对应 `:141` 的形状） |
| `mssql_profiler/engine.go` + `view.go` | `EngineConfig` 加 `Interval time.Duration`（或 `View.SetMonitorInterval`），`pollRingBuffer` 的 ticker 改读它；`XEventSessionConfig.DispatchLatency` 按 6.16.2 的配套档下发 |
| `oracle_profiler/view.go` | `NewEngine(EngineConfig{… Interval: …})` 把 `:667` 那一格**填上** |

#### 6.16.5 闸门

离线：
1. **档位往返**：`monitorIntervalValue(monitorIntervalIndex(v)) == v` 对每一档成立；配置被手改成列表外的值（如 333）
   回落默认档；越界下标回落默认档。三条照抄 `query_row_limit_test.go:80-94`。
2. **接线**：`t.Setenv("APPDATA", t.TempDir())` → 改 `monitorIntervalSelect.Selected` → 跑一次 `layoutMonitorInterval`
   → 断言 `v.settings.MonitorIntervalMS`、回调收到的毫秒数、`config.LoadAppSettings().EffectiveMonitorIntervalMS()`
   三者一致（照 `query_row_limit_test.go:25-47`，含「注册回调时应立即下发当前值」那一段）。
3. **两引擎同源**：各断言「从设置到 ticker 值」这一段，并钉住**只有一个默认值**。
   负对照：把 `oracle_profiler/view.go:667` 的 `Interval` 删掉必须红（今天它本来就没传，这条红正好证明闸门不是恒绿）。
4. **dispatch latency 配套**：`BuildXEventSessionDDL` 断言 100ms 档输出 `MAX_DISPATCH_LATENCY = 0 SECONDS`、
   1 秒档输出 `= 1 SECONDS`。负对照：只改 ticker、留着 `withDefaults` 的夹取 ⇒ 100ms 那条必须红。
   这条专门用来防 6.16.1 那个「最容易做错的地方」退化成假设置。
5. **页面冒烟**：`TestDatabaseSettingsPageRendersRowLimit` 的同族一条，断言新行渲染出来（对应 `query_row_limit_test.go:63-78`）。
6. `gofmt -l internal cmd` 空；`go vet` amd64 + 386 零告警；`themecheck` 项数不变（下拉与说明文字都是既有组件，无新像素面）。

实机（§10.3，只有用户能验）：
- **MSSQL 真实例**：100ms 档开捕获 → 事件出现延迟应明显低于今天；同时看服务端这个 login 的 CPU 与等待，确认没被打起来。
- **对比档**：同一负载下 100ms 与 1s 各跑 60 秒，记界面延迟与客户端内存——这条是给用户判断「值不值」的数字，不是通过/失败。
- **Oracle 真实例**：`poller.start interval_ms=%d` 那行取证日志（`oracle_profiler/engine.go:612`）就是判据，档位改了它必须跟着变。
- **正在捕获时改档**：断言当前会话不变、下一次点「捕获」才变，与说明文字一致。

#### 6.16.6 待拍板清单

| # | 事项 | 我的建议 |
|---|---|---|
| ① | 档位表（100/200/500/1s/2s/5s） | 照 6.16.2；要不要再加 10 秒（科室共用大实例想彻底省）请点名 |
| ② | 默认档 | **500 毫秒**（Oracle 零变化、MSSQL 15× 削减、界面看不出差别） |
| ③ | 100/200ms 档把 `MAX_DISPATCH_LATENCY` 写成 0 | **要**，否则低档位是假的；0 是 SQL Server 合法值，现在的 1 秒夹取是为格式化兜底而不是服务端约束 |
| ④ | 生效时机 | A：下一次开始捕获时生效 + 说明文字。不做热重建会话 |
| ⑤ | 范围 | 只管两个**轮询 ticker**。`oracle_profiler/tnsproxy.go:36-39` 那几个常量（去重窗口 300ms、连接日志 25ms）是协议节流，不是采集频率，混进来会让这一格的含义说不清 |
| ⑥ | 文案 | 标题「监控采集间隔」，副标题「SQL 跟踪与 Oracle 会话监控向服务器取数的频率。间隔越短，服务端读放大越高。」；原型那句「最低 300 毫秒」按你的口径改成 100 毫秒 |
| ⑦ | 与 §6.15 的交付关系 | 两条**无耦合**，可单独做。同批出则共用一个 MINOR 号；分开出则 §6.15 `1.16.0+ui`、本条 `1.17.0+ui` |

#### 6.16.7 落地结果（2026-09-26，**随 `1.16.0+ui` 出产物**）

6.16.6 那七条按建议档全部成立：① 档位表照 6.16.2 六档，**没加 10 秒**（要加是一行的事，但没人提过这个需求）；
② 默认档 500 毫秒；③ 亚秒档把 `MAX_DISPATCH_LATENCY` 显式写成 0；④ 生效时机走 A（下一次点「捕获」时生效 + 说明文字），
不做服务端热重建；⑤ 范围只管两个轮询 ticker，`tnsproxy.go` 那几个协议节流常量一字未动；⑥ 文案照 6.16.6 那一条落地，
原型那句「最低 300 毫秒」按口头口径改成 100 毫秒；⑦ 号留给本批（§6.15–§6.19）那一次交付构建统一递增，
所以标题上还没有 MINOR 号——**这一批代码在、产物不在**。

6.16.1 那三个「现状数字」到这里已经全部成为历史：MSSQL 不再是 33 毫秒一询（`RefreshFPS` 常量随本项删除，
今天仓库里只剩 `engine.go:411` 一句解释性注释提到它），Oracle 的 `EngineConfig.Interval` 槽位接上了，
`MAX_DISPATCH_LATENCY` 不再无条件憋 3 秒。

**代码落点**（行号是落地当日的实测值）：

| 位置 | 落成的样子 |
|---|---|
| `config/appsettings.go:57` | `MonitorIntervalMS *int`，键 `monitor_interval_ms`；用指针的理由与 `QueryRowLimit` 同一条（0 与「没设置过」必须分得开，而 0 毫秒建 ticker 会 panic） |
| `config/appsettings.go:137-139` | `WithDefaults` 补 `IntPtr(DefaultMonitorIntervalMS)` |
| `config/appsettings.go:248-253` | `EffectiveMonitorIntervalMS()`：`nil` **或低于 `MinMonitorIntervalMS`** 都回默认档 |
| `config/appsettings.go:333, 336` | `DefaultMonitorIntervalMS = 500`、`MinMonitorIntervalMS = 100`。**默认档只有这一处真值**，两个引擎的兜底都读它 |
| `settings/global_settings.go:55` | `nodeMonitorInterval` **紧跟 `nodeRowLimit`** 而不是追加到枚举末尾：`clicks` 数组按 `nodeSSHTerminalHighlight+1` 定长，插在前面数组不用改 |
| `settings/global_settings.go:136, 184, 229, 630` | 归组 / 标题 / 副标题 / 树叶子四处一起接 |
| `settings/global_settings.go:326-380` | `monitorIntervalOption` 五件套。档位值**写成字面量**（见下面订正 2），列表外的历史值与越界下标都回落默认档 |
| `settings/global_settings.go:491, 500-505` | `applyRuntimeSettings` 从偏好回灌下标；`notifyMonitorInterval()` 走 effective 读数下发 |
| `settings/global_settings.go:968-996` | 「数据库与查询」页第二个分节：表头 + 下拉 + 说明文字「正在捕获的会话按原间隔继续……间隔低于 1 秒时，SQL 跟踪的服务端派发延迟一起降到「尽快派发」」；`layoutMonitorInterval` 与**偏好比对**（不是与上一帧下标比对），改动即落盘 |
| `settings/view.go:203, 222, 342-343, 407-412` | `monitorIntervalSelect` + 回调字段 + `SetMonitorIntervalChanged`（注册时立即下发一次当前档位） |
| `ui/layout/shell.go:178, 243-246` | `settingsView.SetMonitorIntervalChanged(s.applyMonitorInterval)`，方法体两行同时下发给 SQL 跟踪与 Oracle 跟踪（订正 4 说明为什么要抽成方法而不是就地写闭包） |
| `mssql_profiler/engine.go:190-196` | `dispatchLatencyFor(interval)`：**派生**而非配默认值——亚秒 ⇒ 0（尽快），整秒以上取 `Truncate(time.Second)` |
| `mssql_profiler/engine.go:171-175` | `withDefaults` 不再给 `DispatchLatency` 兜默认：那一档原来的两个分支（`<1s ⇒ 1s` 的夹取、以及 3 秒默认）正是 6.16.1 末段说的「让低档位变成假值」的东西，现在由 `dispatchLatencyFor` 一处决定 |
| `mssql_profiler/engine.go:210, 233` | `EngineConfig.Interval time.Duration`；`NewEngine` 的 `Interval <= 0` 兜底读 `config.DefaultMonitorIntervalMS`；`RefreshFPS = 30` 删除 |
| `mssql_profiler/engine.go:344-349, 414` | `startSessionConfig()` 把「会话设置 + 派生的派发延迟」配成一对（自己取锁，见订正 1）；`pollRingBuffer` 的 ticker 改读 `e.cfg.Interval` |
| `mssql_profiler/view.go:132, 198, 347-351, 1050-1058` | 模块内读数 `monitorIntervalMS`（`NewView` 起于偏好）、`SetMonitorInterval` / `MonitorIntervalMS`、建引擎抽成 `newEngine(p)` |
| `oracle_profiler/engine.go:91-95, 613-618` | 兜底改成读 config（原来写死 500）；`StartPolling` 里 `interval := e.cfg.Interval` 取一次，取证日志与 ticker 同读它（订正 3） |
| `oracle_profiler/view.go:93, 187, 276-279, 675-683` | 同 MSSQL 那三件；6.16.1 里「`:667` 建引擎没传 `Interval`」那一格现在是 `newEngine(p, service)` 里的一行 |

**与 6.16.4/6.16.5 的四处订正**（施工时发现的，文档以这一节为准）：

1. `startSessionConfig` 落地时**自己取锁**（6.16.4 只说「抽成方法」）。原因是 `e.session` 会在
   `StartXEventSession` 的成功路径上被改写，读它必须持锁；而 `e.cfg` 在 `NewEngine` 之后不再改，
   所以 ticker 那一侧直接读字段不算竞态。调用点也因此不能夹在 `e.mu` 里面。
2. 档位表里的 500 写成**字面量**，不是 `config.DefaultMonitorIntervalMS`。这不是风格选择：表里引常量的话，
   「默认档必须在档位表里」那条闸门结构上永远绿（常量改成多少，表里就跟着是多少），而下拉里那一行的标签
   是手写的「500 毫秒」——负对照 ⑨ 第一次跑**没红**就是这个原因。改完照 `queryRowLimitOptions` 的写法，
   另外补一条「标签上的数字必须等于这一档的值」的闸门（负对照 ⑨-b 管它）。
3. Oracle 的 `poller.start interval_ms=%d` 那行取证日志与下面的 ticker 现在**同读一个 `interval` 局部变量**。
   之前两处各写一遍 `e.cfg.Interval`，闸门验的是日志那一份，改了 ticker 参数它照样绿；
   收成一个变量之后，日志写的数字就是轮询用的数字，6.16.5 那条「实机判据」在离线也能先验一半。
4. Shell 那条下发抽成 `s.applyMonitorInterval` 具名方法，注册点挪到 `s` 建好之后。抽出来是为了让闸门能
   **构造性地**证明「两页都收到」：负对照 ⑫ 第一次跑也没红——两个视图的 `NewView` 自己会读偏好，
   只看 `NewShell` 之后的状态分不清「回调到了」和「构造读到了」，少接一页会被另一页掩盖。
   现在那条闸门跑两段：注册时立即下发的一次 + 之后经回调改档的一次。

**闸门 16 条**（新增，全部进程内、不连真库。`CGO_ENABLED=0` ⇒ `-race` 跑不了）：

- 偏好（`internal/config/monitor_interval_test.go`）：`TestMonitorIntervalDefaultsAndFloor`
  （默认档、`WithDefaults` 补齐成显式值、0/负数/低于下限都回默认、2000 往返落盘）
- 档位与接线（`settings/monitor_interval_test.go`）：`TestMonitorIntervalOptionMapping`（往返、列表外回落、
  越界上下标回落、**默认档必须在表里**、最低档与 `MinMonitorIntervalMS` 同值）、
  `TestMonitorIntervalLabelsMatchValues`、`TestMonitorIntervalSelectPersistsAndNotifies`、
  `TestMonitorIntervalSelectReflectsExternalChange`、`TestDatabaseSettingsPageRendersMonitorInterval`
  （整页布局必须走这一行的落盘路径，防「行存在但没接线」）
- 配对（`mssql_profiler/monitor_interval_test.go`）：`TestMonitorIntervalDispatchLatencyTiers`
  （100/200/500ms ⇒ 0，1s/1500ms/2s/5s ⇒ 整秒）、`TestStartSessionConfigPairsDispatchLatency`
  （DDL 里必须出现 `MAX_DISPATCH_LATENCY = N SECONDS`；**含 2 秒与 5 秒两行**，因为 0 既是亚秒档的正确值
  也是 Go 零值，只断言亚秒档那条会恒绿）、`TestNewEngineMonitorIntervalFallback`、
  `TestViewEngineUsesMonitorInterval`、`TestViewMonitorIntervalFollowsPreference`
- Oracle（`oracle_profiler/monitor_interval_test.go`）：`TestViewEngineCarriesMonitorInterval`、
  `TestViewMonitorIntervalFollowsPreference`、`TestNewEngineIntervalDefaultIsConfigured`、
  `TestPollerTicksAtConfiguredInterval`（`StartPolling` 只跑到建 ticker，间隔取 5 秒 ⇒ 不等跳表、不碰库）
- 扇出（`ui/layout/monitor_interval_test.go`）：`TestShellFansMonitorIntervalToBothProfilers`。
  这条开头必须先碰一次 `diagnostics.RuntimeLogPath()`：那是个 `sync.Once` 单例，句柄开在哪个目录就不搬家，
  而 `NewShell` 会起 2 秒采样协程——晚一步 `t.TempDir` 的清理就撞在开着的句柄上，**红在清理不是红在断言**

**负对照 15 次，逐条真跑红再改回绿**（⑨⑫ 两次是「第一次没红」，见订正 2/4）：① Oracle 视图 `newEngine` 删 `Interval:` ⇒
「视图建出的引擎间隔=500ms，期望 2 秒」；② MSSQL 视图同删 ⇒ 两条视图闸门各红一次；
③ 删 `cfg.DispatchLatency = dispatchLatencyFor(e.cfg.Interval)` ⇒ 「间隔 1s ⇒ 会话派发延迟 0s，期望 1 秒」；
④ `dispatchLatencyFor` 换回「< 1 秒 ⇒ 1 秒」夹取 ⇒ 「间隔 100ms ⇒ 派发延迟 1s，期望 0s」；
⑤ Oracle 引擎兜底改回字面量 `500 * time.Millisecond` 并把常量调到 400 ⇒ 「缺省间隔=500ms，期望 config 默认档 400ms」；
⑥ 删 `EffectiveMonitorIntervalMS` 里的下限判据 ⇒ 「0 毫秒低于最低档，应回默认档，实得 0」；
⑦ 删 `WithDefaults` 那三行 ⇒ 「WithDefaults 没把 monitor_interval_ms 补齐成显式值」；
⑧ `notifyMonitorInterval` 改成空函数 ⇒ 「下发给监控模块的值=500，期望 2000」；
⑨ 只把常量改成 400：**第一次绿**（表里引常量），改字面量后红在「未知档位=100，期望回落默认 400」；
⑨-b 把 200 那一档的标签写成「100 毫秒」⇒「档位 200 毫秒的标签="100 毫秒"，期望 "200 毫秒"」；
⑩ Oracle 视图 `NewView` 删偏好读 ⇒ 「NewView 读数=0，期望按偏好起于 5000」；⑪ MSSQL 视图同删 ⇒ 同一条红；
⑫ `applyMonitorInterval` 少接一条腿：**第一次绿**（NewView 掩盖），二段驱动后删 Oracle 腿红在
「改档之后：Oracle 跟踪读数=2000，期望 1000」，删 MSSQL 腿红在「SQL 跟踪读数=2000，期望 1000」；
⑬ `layoutDatabaseSettings` 少排一次 `layoutMonitorInterval` ⇒ 「整页布局没走这一行的落盘路径，偏好里还是 500」；
⑭ `applyRuntimeSettings` 的回灌写死一档 ⇒ 「下拉档位=2，期望 3」；
⑮ `StartPolling` 的 `interval` 写死 `time.Second` ⇒ 「轮询线程没写下 "poller.start interval_ms=5000"，
本次追加="… poller.start interval_ms=1000 …"」。⑨ 与 ⑫ 是同一类错（**闸门拿的就是被测那份状态**），
记进 §6.8 那条「恒绿负对照」的清单。

**离线没验到的三段（别当成已验）**：① MSSQL `pollRingBuffer` 那一行 ticker 没有对应取证日志，
闸门只到「`EngineConfig.Interval` 建对了」，「间隔真的变成心跳」这一句要 §10.3；
② `StartXEventSession` 里 `cfg := e.startSessionConfig()` 这个**调用点**由读码与编译保证，
闸门测的是方法本体；③ 「正在捕获时改档不影响当前会话」是**没接线**才成立的性质（档位只在 `startCapture` 建引擎时读一次），
只有实机能证明它符合 6.16.3 的 A 档口径。

**§8.3 全量**：gofmt 干净、`go test ./internal/... ./cmd/studio` 14 个包全绿、vet amd64/386 零告警、
`themecheck` **110 项 PASS / 0 FAIL / 21 图**（与 1.15.3 相同：下拉与说明文字都是既有组件，本批无新像素面）。
**实机四项未验**，见 §10.3。

### 6.17 设置项「存储与日志」：查看配置 / 日志位置 / API 调试日志（2026-09-25 立项，09-26 落地，**随 `1.16.0+ui` 出产物**）

**缘起**：用户第三张原型图，「存储与日志 (Storage)」页五行，点名做其中三行——
查看配置、修改日志存放位置、API 调试日志开关。

#### 6.17.1 这张图上的目录、文件名与加密说法都与代码不符

| 原型写的 | 实际 |
|---|---|
| 配置文件 `connections.json` / `ssh-hosts.json` / `settings.json` | **三个名字都不存在**。真实文件是 `app_settings.json`（明文偏好，`config/appsettings.go:238`）、`app_config.enc` + `app_config.key`（`cipher.go:14-15`，**数据库资产与 SSH 主机凭据同在这一个密文里**，不是分开的两个 json）、`api_favorites.enc`（`api_client/favorites.go:14`） |
| 目录 `C:\Users\admin\AppData\Roaming\DbPulse\logs` | 目录是 `…\Roaming\DBOpsStudio2026`（`config/paths.go:9-19`，`os.UserConfigDir` + `AppDirName`），**而且没有 `logs` 子目录**——8 份日志与配置、字体缓存平铺在同一层 |
| 「会话凭据加密 (DPAPI)：凭据已用 Windows DPAPI（当前用户）加密落盘」 | **不是 DPAPI**。是自管 32 字节主密钥（`LoadOrCreateMasterKey`，`cipher.go:29-55`，明文以 0600 落在同目录的 `app_config.key`）+ AES-256-GCM 加密数据（`:59-91`）。这一行照抄会在运维交接时给出错误的安全结论；本批不做这一行（待拍 ⑥） |

#### 6.17.2 「查看配置」有两种读法，必须选一种

- **(a) 打开配置目录**：行上显示真实路径，配一颗「打开」键在资源管理器里定位过去。
- **(b) 在程序里查看配置内容**。

**建议 (a)**；(b) 若要做，只给 `app_settings.json` 的只读视图，**不解密 `app_config.enc`**——
凭据不进 UI、不进日志这条边界从 1.x 起就没破过，破了这一条就没有"凭据只在密文里"这个结论了。

技术要点（三条都是会踩的）：① 全仓 `internal/` 与 `cmd/` 里**没有任何打开资源管理器的代码**
（唯一的 `exec.Command` 是文件夹选择器子进程，`ssh_terminal/local_folder_windows.go:128`），这是新能力；
② `explorer.exe` **即使成功也返回非 0 退出码**，不能按 `err != nil` 判失败；
③ 路径必须作为 `exec.Command` 的**参数**传，不许拼成 shell 字符串（`cmd /c start` 那一类写法会把路径变成命令）。

#### 6.17.3 「日志存放位置」的真实工作量：先把 8 处内联路径收成一处

今天每一份日志各自**复制粘贴**同一段"先试 `UserConfigDir/DBOpsStudio2026`，不行回落 `os.TempDir`"的逻辑：

| 文件 | 写出的东西 |
|---|---|
| `diagnostics/picker_log.go:12-20` | `picker.log`（唯一带可写性探测的版本；`:44-69` 每行开-写-关，供父子进程共享追加，所以没有 Close） |
| `diagnostics/editor_log.go:47-50` | `editor-geometry.log` |
| `diagnostics/mssql_log.go:33-36` | `mssql-profiler.log` |
| `diagnostics/oracle_log.go:31-34` | `oracle-profiler.log`（**这一份连 `Close*Logger` 都没有**） |
| `diagnostics/runtime_log.go:38-41` | `runtime-mem.log`，另 `:65` 把 `heap-<tag>.pprof` 写在**同一目录** |
| `diagnostics/schema_log.go:37-40` | `schema-browser.log` |
| `diagnostics/ssh_log.go:33-36` | `ssh-terminal.log` |
| `cmd/studio/main.go:55-59` | `startup.log`（第 8 处，在 main 里，不在 diagnostics 包里） |

**不做收敛，"修改日志存放位置"最多只能改到 1/8。** 所以第一步是抽 `diagnostics.SetLogDir(dir)` +
`logPath(name)`，八处都改过去；回落兜底（`os.TempDir`）与 0600/0700 权限**必须保留**，不能收函数时丢掉。

- **生效时机**：8 份 logger 全是 `sync.Once` 懒初始化 ⇒ 已经打开过的文件会继续写旧路径。
  所以这一格只能"**重启程序后全量生效**"，副标题必须这么写，否则用户会以为设置没生效。
- **跟随范围**：8 份 `.log` + `heap-*.pprof`（它按 `RuntimeLogPath()` 的目录走，自动跟随）。
  `oracle-raw/`（`oracle_profiler/rawdump.go:36` 的 TNS 转储）与 `font-cache/`（`ui/theme/theme.go:33-34`）**不跟**——它们是程序数据不是日志（待拍 ②）。
- **选目录的 UI**：现成能用的是原生 `SHBrowseForFolderW`（`ssh_terminal/local_folder_windows.go:216-275`，
  经子进程 `--dbops-folder-picker` 隔离，主入口 `cmd/studio/main.go:85-88`）。
  但那套接线今天是 **SSH 专用**的（`settings/view.go:292-299` 的字段、`:475-513` 的 goroutine+channel、`:515-539` 的每帧回收，
  channel 只有 1 格且字段名带 ssh）。**要抽成一个可复用的「选目录行」**再给第二处用，
  两处各抄一遍会撞在同一个 `chooseLocalFolder` 上（同一时刻只能开一个原生模态）。

#### 6.17.4 「API 调试日志」是新能力，不是给已有行为加开关

现状：`internal/modules/api_client` 整目录**零个 `diagnostics.` 调用、零个 `os.WriteFile`**；
会话历史只在内存、封顶 50 条、可一键清空（`view.go:101`、`:1178-1181`、`:210`），`history.db` 从不写入（`db/history.go:38` 无调用者）。
所以这一格是**新建一份 `api-debug.log`**，落 6.17.3 的 LogDir。

可直接复用的现成件：`redactValue`（`variables.go:35-44`，键名含 authorization / token / secret / password / cookie / api-key / x-api-key ⇒ `********`）、
`redactHeader`（`view.go:1015-1023`）、`requestText`（`:1011-1013`，「请求」面板已经在用它）。
正文截断：原型写 16KB，而响应读的 `defaultMaxBodyBytes` 是 **8 MiB**（`client.go:14`）——两个不同的量，
日志侧要自己的新常量，**别复用**（复用了就等于每次请求往磁盘写 8 MiB）。

**按月**：今天 8 份日志**全都没有轮转**（固定文件名 + `O_APPEND`，只在会话头写一行带 RFC3339Nano 与 `buildTag` 的分隔）。
按原型做「按月写入」，这一份会是全仓第一份带轮转的日志（`api-debug-200601.log`）。建议接受，因为它每次请求写正文、会长；
其余 7 份本批不动（待拍 ④）。

**默认 Off，且用普通 `bool` 而不是指针**：默认就是关，`false` 不需要与"没设置过"区分，与 `ConfirmOnExit`
（`appsettings.go:32-33`，无 `omitempty`）同形。这一点与 §6.15/§6.16 **相反**（那两条默认 On，必须用指针），
别顺手抄成一样的。

**医疗现场必须先知道的一条**：这份日志会把**请求头与请求/响应正文明文写进本机磁盘**，
而接口返回里可能带患者数据。所以 ① 默认关；② 授权头一律走 `redactValue`；③ 正文截断；④ 文件 0600；
⑤ 副标题要直说"正文会落盘"。**要不要连响应体一起落**是这一格真正的取舍（待拍 ⑤）：
不落响应体则排查接口问题时信息不够，落则磁盘上多一份患者数据副本。我按"落、截断 16KB、副标题明写"给建议，
但如果你的判断是患者数据不出本机磁盘，就改成只落状态码 / 耗时 / 脱敏头 / 请求体前 N 字节。

#### 6.17.5 设置树要新开一组

现在 `groupOfNode` 只有五组（外观 / 编辑器 / 数据库与查询 / 通用 / SSH，`global_settings.go:126-139`）。
新增 `nodeStorage` 组与 `nodeConfigDir` / `nodeLogPath` / `nodeAPIDebugLog` 三个叶子，改动面固定八处：
iota 追加（`:41-61`）、`settingsNodeState.clicks` 定长（`:71`）、`setSelected`/`groupOpen`（`:95-124`）、
`groupOfNode`（`:126-139`）、`selectedGroupTitle`（`:141-154`）、`selectedNodeTitle`/`selectedNodeHint`（`:156-234`）、
树分组与叶子渲染（`:552-559`）、详情分派（`:742-752`）＋新 `layoutStorageSettings`。
页面上没有页脚（`layoutSettingsDetail` 只有面包屑 + 滚动详情，`:696-752`），所以原型底部那三格（恢复默认值 /
防抖落盘 / 完成并关闭）都不在落位范围内——「恢复默认值」全仓零命中，是另一条独立能力。

#### 6.17.6 闸门

1. **纯函数** `normalizeLogDir(raw string) (string, error)`：空/纯空白回落默认目录、相对路径转绝对、不可写时报错而不是静默。
2. **一处真值**：`SetLogDir(d)` 之后，表驱动断言 8 个 `XxxLogPath()` 全部落在 `d` 下。
   负对照：任何一处留着内联路径 ⇒ 那一条必须红。这条守的是"改了设置只改到 1/8"。
3. **凭据不落盘**（本批最重要）：构造一个带 `Bearer <token>` 的请求走日志路径，**把文件读回来**断言不含该 token 明文，
   且 `********` 在位；再给 `redactValue` 的七种键名各一条。
4. **关掉就不建文件**：`APIDebugLog=false` 时断言 `api-debug*.log` **路径不存在**（不是"文件为空"）——
   logger 是懒初始化，写成"为空"会漏掉"其实建了个空文件"这种半错。
5. 三条设置行各一条点击/输入闸门（照 `query_row_limit_test.go:25-47` 与 `ssh_settings_test.go` 的形状）＋「存储与日志」页冒烟一条。
6. `explorer` 那条**不做自动化断言**（会真开一个窗口）；只测 `revealDirArgs(path) []string` 这个纯函数，
   并断言路径是**参数**而非拼进 shell 串。
7. `gofmt` / `go vet` amd64+386 / `themecheck` 项数不变（文本框、图标按钮、开关、只读标签都是既有组件）。

实机（§10.3，只有用户能验）：
- 「打开」键在资源管理器里定位到 `…\Roaming\DBOpsStudio2026`；
- 日志目录改到 `D:\dbops-logs` → 重启 → 8 份日志在新目录、旧目录不再增长；
- 改到不可写路径（如 `C:\Windows\logs`）→ 程序不崩、回落兜底、状态栏给出原因；
- API 调试日志开着发一个带 Bearer 的请求 → 打开文件确认头是 `********`、正文被截断；关掉后新请求不再写入。

#### 6.17.7 待拍板清单

| # | 事项 | 我的建议 |
|---|---|---|
| ① | 「查看配置」= 打开目录 (a) 还是程序内查看 (b) | **(a)**；(b) 最多给 `app_settings.json` 只读视图，**不解密 `app_config.enc`** |
| ② | 日志目录的跟随范围 | 8 份 `.log` + `heap-*.pprof` 跟；`oracle-raw/` 转储与 `font-cache/` 不跟 |
| ③ | 生效时机 | 日志目录＝**重启后全量生效**（副标题写明，因为 8 份 logger 都是 `sync.Once`）；API 日志开关＝即时生效（在调用点判 flag，不关句柄） |
| ④ | 「按月写入」只做在 API 日志 | 是。其余 7 份本批不加轮转，避免一次动八个文件的行为 |
| ⑤ | API 日志落不落**响应体** | 落，截断 16KB，副标题明写"正文会落盘"。**若你判断患者数据不能落盘，改成只落状态码/耗时/脱敏头/请求体前 N 字节**——这一条我要你明确拍 |
| ⑥ | 原型那句「DPAPI 已启用」 | **不照抄**（实际是自管主密钥 + AES-256-GCM）。这一行本批不做；要做"加密状态展示"就按真实实现写文案 |
| ⑦ | 「选目录」接线 | 先把 SSH 那一套抽成可复用的「选目录行」，再给日志目录用。**不抄第二份 channel 接线** |
| ⑧ | 版本号 | 三行同批 → 一个 MINOR。与 §6.15／§6.16 互不依赖，可任意组合交付；三批分开则依次 `1.16.0` / `1.17.0` / `1.18.0+ui` |

**八条全部按建议档拍定**（用户「全部开发，你是决策者，按医疗现场需求来，不用问我」的授权下自取建议列），
落地与偏差记在 6.17.8。

#### 6.17.8 落地结果（2026-09-26，**随 `1.16.0+ui` 出产物**）

6.17.7 那八条按建议档全部成立：① 「查看配置」= (a) 打开配置目录，界面上不出现程序内查看器，**这一行不读也不解密**
`app_config.enc` / `app_config.key`（它们照旧只在 `config` 装载凭据时被读，设置页从不展示明文）；② 跟随范围＝八份 `.log` + `heap-*.pprof`
（画像是 `runtime_log.go:62` 拿 `filepath.Dir(RuntimeLogPath())` 拼的，天然跟着 runtime 日志搬家），
`oracle-raw/` 转储与 `font-cache/` 一字未动；③ 日志目录＝重启后全量生效，API 开关＝即时生效；
④ 轮转只做在 API 那一份；⑤ 请求体与响应体都落、各截 16KB、副标题明写「正文会明文落盘、可能含患者数据」；
⑥ 那句「DPAPI 已启用」没进界面，「加密状态展示」那一行本批不做（设置树里也就没有第五行）；
⑦ 抽了公共「选目录行」，SSH 下载目录那一行改为走同一套；⑧ 三行同批，号仍留给 §6.15–§6.19 那一次交付构建，
所以标题上还没有 MINOR 号——**这一批代码在、产物不在**。

**代码落点**（行号是落地当日的实测值）：

| 位置 | 落成的样子 |
|---|---|
| `diagnostics/log_dir.go:14, 38, 45, 56, 62, 73` | 新增的一处真值：`appDirName`（与 `config.AppDirName` 是两份声明，靠 `config/log_dir_test.go:16` 比对**取值**钉住）、`SetLogDir` / `LogDir` / `logPath` / `LogPathCandidates` / `OpenLogAppend`（目录 0700、文件 0600，返回**真正落盘的那条**路径而不是请求的那条） |
| 六份 `sync.Once` logger：`editor_log.go:47`、`mssql_log.go:33`、`oracle_log.go:31`、`runtime_log.go:38`、`schema_log.go:37`、`ssh_log.go:33` | 各自内联的 `UserConfigDir` + 目录名拼装全部删掉，改 `logPath("…")`。这就是 6.17.3 说的「八处收成一处」——之前改设置只改得到 1/8 |
| `picker_log.go:15, 30`、`startup_log.go:35`、`api_log.go:82` | 走 `OpenLogAppend`（首选目录 → 系统临时目录兜底）。选这三份的理由是它们**每会话或每条记录开一次句柄**，兜底走得到；六份长句柄那份仍只取首选路径（见本节末「不对称」） |
| `cmd/studio/main.go:65-69` | 顺序写死：`LoadAppSettings` → `SetLogDir(EffectiveLogDir())` → `SetAPIDebugLog`，全部早于第一份 logger 的 `sync.Once`。目录选择器子进程读同一份偏好，父子两边解析到同一个 `picker.log` |
| `config/appsettings.go:63, 67, 267, 278` | `log_dir,omitempty`（空串＝默认目录，**普通 string 就够**）、`api_debug_log` 用普通 `bool`（默认关，`false` 不需要与「没设置过」分开——与 §6.15/§6.16 那两条**相反**，那两条默认 On 才必须用指针）、`EffectiveLogDir` 只去空白不碰文件系统、`NormalizeLogDir` 用探针文件判可写（`O_TRUNC` 不用 `O_EXCL`：崩在半路留下的探针不该让一个目录永远选不上） |
| `diagnostics/api_log.go:17, 27, 33, 60, 104` | `apiDebugMaxBodyBytes = 16 << 10`（**不是** `client.go:14` 那个 8 MiB 的响应读取上限，复用等于每请求写 8 MiB）、进程内 `atomic.Bool`、月份取**记录自己的时间戳**（跨月那一刻写入的记录仍进它所属的月份文件）、`APIDebugLog` 第一步就判开关、`truncateAPIBody` 按 `utf8.RuneStart` 退回码位边界 |
| `api_client/debug_log.go:15` ＋ `api_client/view.go:1162` | `logAPIDebug(data)` 在**调用点**判开关（所以关掉不留空文件，也不漏句柄），请求头/响应头各过 `redactHeader` 再 `HeaderText`，正文原样。脱敏只能做在 `api_client` 侧——`diagnostics` 已被 `config` import，反向引用成环 |
| `settings/folder_picker.go:33, 48, 56, 67, 115` | 公共「选目录行」：`newFolderPicker(row, title, apply)`，`registerFolderPicker` 注入 `conflict = v.folderPickerBusy`，两行**共用一把原生模态锁**；`begin` 挡两次（`already_open` / `another_picker_open`），`drain` 分 apply/error/cancel 三态且只有 error 写状态栏。SSH 原有的取证字符串一字未动，只多一个 `row=` |
| `settings/storage_settings.go:20, 51, 84, 123, 147, 168, 179, 189, 206` | 三行页面 + `commitLogDir` 单一校验落盘路径 + `revealDirArgs`/`openInExplorer` |
| `settings/global_settings.go:68-71, 117, 134, 151, 186-192, 241-245, 680-689, 731-734, 870-871` | 设置树那八处：枚举追加、`clicks` 定长随 `nodeAPIDebugLog+1`、归组、组标题、三行标题/副标题、树分组与三片叶子、组点击、详情分派 |
| `settings/view.go:218-223, 317-328, 621-627` | 五个新控件 + 第二颗 picker 注册（回填**只写编辑框**）+ `processButtons` 两条腿：浏览那颗带 `!v.folderPickerBusy()`，「打开配置目录」那颗不带——它不开模态 |

**顺手清掉的两处**：`settingsNodeState.groupOpen(id)` 是个**没有任何调用点**的死方法（每棵树分组渲染时直接读
`xxxOpen` 字段），本批删掉；`layoutEditorToggle` 的 `onChange` 补了 `!= nil` 判据（`:1537`）——理由写在函数上：
那一类行自己与偏好比对后落盘，勾一格不该有两条写入路径。这不是防御性编程，是**跑红之后**才加的：
`TestAPIDebugToggleTakesEffectWithoutRestart` 第一版按 `nil` onChange 写，直接 panic，暴露出「onChange 只在
本帧内变化才触发 ⇒ 外部改了值就永远不落盘」。

**闸门 24 条**（全部进程内、不连库、不真开资源管理器；`CGO_ENABLED=0` ⇒ `-race` 跑不了）：

- 偏好（`config/log_dir_test.go`）：`TestDefaultLogDirMatchesAppDataDir`（两份 `appDirName` 声明的**取值**必须相同，
  否则日志目录与凭据目录分家）、`TestEffectiveLogDirOnlyTrims`、`TestNormalizeLogDir`（表驱动：空白/相对/绝对/
  父路径是文件）、`TestLogDirAndAPIDebugLogRoundTrip`
- 一处真值（`diagnostics/log_dir_test.go`）：`TestSetLogDirMovesEveryDiagnosticLog`（8 个 `XxxLogPath()` 全落在 `d` 下——
  6.17.6 第 2 条那条「改了只改到 1/8」的守门）、`TestLogDirDefaultsToUserConfigDir`、
  `TestOpenLogAppendFallsBackWhenDirUnusable`（兜底**真的走到**且返回值是走到的那条；断言按「本次追加的字节」切片，
  日志是跨会话追加的）、`TestSetLogDirTrimsToDefault`
- API 日志（`diagnostics/api_log_test.go`）：`TestAPIDebugLogDisabledWritesNothing`（**路径不存在**而非「文件为空」）、
  `TestAPIDebugLogRotatesByMonth`（1 月与 9 月两条各进自己的文件）、`TestAPIDebugLogTruncatesBody`
  （超限截断 + 退到码位边界 + 三小节齐）
- 凭据不落盘（`api_client/debug_log_test.go`）：`TestAPIDebugLogKeepsBearerTokenOffDisk`——**闸门里先在 httptest
  服务端断言 `Authorization == "Bearer "+secret`**，证明凭据确实上了线，再把日志文件读回来断言不含明文、`********` 在位、
  `Set-Cookie` 会话值同样被脱敏、响应体在位（明文落盘是拍板过的取舍）、关掉后字节数不再增长；
  `TestRedactValueCoversEveryCredentialKey`（七种键名 + 空值占位）
- 选目录行（`settings/folder_picker_test.go`）：`TestFolderPickersShareOneNativeModal`（A 挂着时 B 起不了第二个选择器，
  被挡下的 B **不残留 open**，A 收完 B 能起）、`TestFolderPickerDrainAppliesReportsAndCancel`（三态各自的对错，
  回填不写状态栏）、`TestFolderPickerBeginDoesNotBlockCaller`（`begin` 返回耗时要短——原生模态拖死当前帧就是 §6.4 那类卡死）
- 三行（`settings/storage_settings_test.go`）：`TestLogDirRowPersistsNormalizedAndWaitsForRestart`（归一化 + 落盘 +
  状态栏含「重启」+ **`diagnostics.LogDir()` 不变**）、`TestLogDirRowRejectsUnusableDirectory`（偏好不动、编辑框退回原值、
  状态栏报原因）、`TestLogDirBrowseFeedsTheSameRow`（先断 `len(v.folderPickers)==2`，再断回填只写编辑框、
  **没过这一行的布局就不许改偏好**）、`TestLogDirBrowseButtonDisablesWhileModalIsOpen`、
  `TestAPIDebugToggleTakesEffectWithoutRestart`、`TestAPIDebugSwitchReflowsFromPreferences`、
  `TestStorageSettingsPageRendersThreeRows`（整页冒烟：三行的分组/标题/副标题都非空，防「函数存在但没人排」）、
  `TestRevealDirArgsKeepsThePathInOneArgument`（带空格 + `&` + 引号的路径**仍是一个 argv 元素**）

**负对照 8 条，逐条真跑红再改回绿**（四份被改文件改完 `cmp` 回原样）：① 删 `APIDebugLog` 的关闭早退 ⇒
`TestAPIDebugLogDisabledWritesNothing`「开关关着但 … 的 stat 返回 …，期望不存在」；② 摘掉 `logAPIDebug` 里的
`redactHeader` ⇒ `TestAPIDebugLogKeepsBearerTokenOffDisk`「请求头里的 Authorization 没被换成 `********`」；
③ `16<<10` 换成 `8<<20` ⇒ `TestAPIDebugLogTruncatesBody`「截断说明不对，正文长度=…」；④ 拆掉 `begin` 的
`another_picker_open` 判据 ⇒ `TestFolderPickersShareOneNativeModal`「A 的模态还挂着，B 行却起了第二个原生选择器」；
⑤ `commitLogDir` 的退回值从偏好里的旧值换成刚输入的新值 ⇒ `TestLogDirRowRejectsUnusableDirectory`
「编辑框停在写不进去的 …，没退回偏好里的值」；⑥ 在 `commitLogDir` 里顺手补一句 `SetLogDir(normalized)` ⇒
`TestLogDirRowPersistsNormalizedAndWaitsForRestart`「运行中的日志目录被改成了 …：八份日志会分居两处」
（这一条最容易被当成"更贴心"写进去，而拍板口径正是③）；⑦ 浏览按钮的禁用写死 `false` ⇒
`TestLogDirBrowseButtonDisablesWhileModalIsOpen`；⑧ 删掉 `layoutAPIDebugLog` 里的 `applyRuntimeSettings()` ⇒
`TestAPIDebugToggleTakesEffectWithoutRestart`「勾上后运行中的开关没跟上，还要重启才算生效」。

**两处不对称与四段离线没验到的（别当成已验）**：
① 首选目录不可写时，走候选的那三份跳到系统临时目录，**六份长句柄 logger 是落到 `io.Discard` 静默丢弃**。
设置行有 `NormalizeLogDir` 的探针挡着，所以正常路径不会走到这一步；能走到的只剩「手工改 `app_settings.json`
指向一个当时不可写的目录」与「目录在运行期间被删/盘被拔」。要做齐就得让六份也走 `OpenLogAppend`，代价是每份
一个 `sync.Once` 的重置口子——**本批未做，记在这里，别把 §6.17.6 实机那条「回落兜底」读成八份都兜底**；
② SSH「本地着色」那一行至今用的还是 `onChange` 写法，**没有落盘闸门**（`ssh_settings_test.go:154` 只断回灌），
是这次改 `layoutEditorToggle` 时顺手读出来的既有缺口，未动。
实机未验的四项见 §10.3：资源管理器真的把窗口开到那一层、改目录后重启八份真的搬家且旧目录不再增长、
只读/ACL/OneDrive 占位盘的可写判定、开着 API 日志发真请求后的脱敏与截断。

**§8.3 全量**：gofmt 干净、`go test ./internal/... ./cmd/studio` **15 个包**全绿（本批给 `internal/diagnostics`
补了测试，它原先是零测试文件，所以从 14 变 15）、vet amd64/386 零告警、`themecheck` **110 项 PASS / 0 FAIL / 21 图**
（与 1.15.3 相同：文本框、图标按钮、开关、只读标签全是既有组件，本批无新像素面）。

### 6.18 结果网格表头右键菜单：「复制列名」（2026-09-25 立项，09-26 按建议档拍定，**2026-09-27 代码已落地，随 `1.17.0+ui` 出产物**，落地记录见 6.18.7）

**缘起**：用户口头需求「sql 查询结果，增加右键复制列名功能」，无原型图。

#### 6.18.1 挡路事实：右键表头**已经名花有主**

这不是"加一个空着的右键"，而是给一条已上线、且实机验过的交互加第二个动作：

| 现状 | 证据 |
|---|---|
| 右键表头 = **直接**弹出该列的筛选面板（不经过任何菜单） | `datagrid.go:604-606` 判 `Filterable` 后调 `processHeaderFilter`，`:252-275` 命中 `ButtonSecondary` 就 `openFilterPanel(col)` |
| 只有 `Filterable` 的列登记了右键命中区 | `datagrid.go:604`；`TestFilterUnfilterableColumnIgnoresRightClick`（`datagrid_filter_click_test.go:158-171`）把"序号列右键毫无反应"钉成了断言 |
| SQL 结果里除「#」以外**每列都是 `Filterable`** | `sql_query/view.go:899`（`#` 只 `Sortable`）、`:904`（数据列 `Sortable+Filterable`，注释写明"`#` 装的是显示行号，不是数据"） |
| 复制列值已经有两条通路，都能给状态栏反馈 | Ctrl+C 走 `datagrid.go:711-732`，`:726` 就地 `clipboard.WriteCmd`、`:727-729` 回调 `OnCellCopy`；宿主 `sql_query/view.go:2052-2053` 把它写成 `v.setStatus("已复制字段结果")` |
| 「右键 → 复制一个名字 → 状态栏报一句」的先例在对象树 | `sql_query/view.go:4001-4005`：`clipboard.WriteCmd(node.Name)` + `v.setStatus("已复制对象名称")` |

**结论**：复制列名要落在表头右键上，就必须先决定"筛选面板怎么让位"。这是这一条唯一真正的取舍。

#### 6.18.2 三种落法

| 方案 | 形态 | 代价 |
|---|---|---|
| **A. 右键弹两行小菜单**：「复制列名」/「筛选本列」 | 一步可达、与所有 DB 工具一致，也正是用户字面要的 | 筛选多一次点击（今天 0 步）；`DataGrid` 里出现**第二块浮层**，要与筛选面板互斥 |
| B. 在现有筛选面板的标题带加一颗「复制列名」图标按钮 | 零新浮层、零新状态机，`Button` + 现成的 `cardTag` 命中区就够 | 复制被藏在"筛选"这个不相关的动作后面，右键本身仍然不叫"复制"；且标题带目前是 `FilterSummary()` 一句纯文本（`datagrid_filter.go:440-461`），要塞按钮就得改那一带的布局 |
| C. 右键**单元格**给「复制本格 / 复制列名」 | 与表头右键彻底不打架 | 今天**单元格没有任何右键**（全仓 `ButtonSecondary` 只有 4 处：表头筛选、对象树、SSH 终端粘贴、测试夹具），等于新起一套；且单元格里"复制"已由 Ctrl+C 覆盖，只有列名无处可复制 |

**建议 A**。理由不是"用户说了右键"这么简单：B 会让"复制列名"只在**可筛选**的列上存在，而两件事语义无关，
把一条通用能力挂在筛选开关上，日后谁关掉 `Filterable` 就顺带把复制也关了，这种隐式耦合后面查不动。

**A 的实现方式再选一档**：

- **A1（建议）**：扩展共享组件 `components.ActionMenu`，加一个可选的锚点入参（不传即保持今天"右端对齐、往下 34dp"的行为，
  两处跟踪页宿主**逐字节不变**）。它已经带着这套包里最难写对的三件事：整窗透传收起区
  （`action_menu.go:215-221` `DismissArea`，注释里明写"各抄一次就会漂移"）、卡片自身命中区
  （`:140-144`，防"点菜单自己的边就把它收起"）、以及录制宏 + `op.Defer` 逃出父级裁剪
  （`:92-116`）。行底色也已经在主题选中档上（`:192-197`，2026-09-24 实机报回后修的）。
- A2：在 `DataGrid` 内再写一份浮层（照 `layoutFilterOverlay` `:316-359` 抄）。**不建议**——
  `DismissArea` 上面那句"必须走这一份"的口径就是为这种时候写的。

#### 6.18.3 口径

- **复制什么**：`Columns[i].Title` 原样。SQL 结果里它就是驱动返回的真实列名
  （`sql_query/view.go:904` 用 `c.Name` 建的列），不加引号、不加表前缀、不做大小写变换。
  *（"复制为 `[col]` / `t.col`"这类变体先不做，真要加是菜单里多一行，不影响结构。）*
- **哪些表会得到**：改在 `DataGrid` 组件里 ⇒ 五张表**一起**得到（SQL 结果、存储过程回结果、
  MSSQL 跟踪、Oracle 跟踪、设置中心资产表），宿主零接线。用户只点名了 SQL 结果，但这是同一份代码，
  只给一张表开反而要新增一个开关字段。
- **「#」那一列**：它没开 `Filterable`，所以今天连右键命中区都没登记（`datagrid.go:604`）。
  建议**保持现状不动**（`:158-171` 那条断言继续有效），代价是序号列不能复制——它本来也不是数据列。
  另一档做法是把登记条件从 `Filterable` 挪出来、菜单只给一行「复制列名」，
  那要改 `:604-606` 的门槛并**改掉**那条既有断言，本批不建议（待拍 ③）。
- **两块浮层互斥**：开菜单必须 `CloseFilter()`，开面板必须关菜单。不处理会出现"面板输入框还持焦、
  Esc 还活着、上面又叠一张菜单"。
- **顺序仍要"先收后开"**：`Layout` 开头那道 `processFilterDismiss`（`:220-222`）旁边加菜单的同类判定，
  且**同帧**执行。这条不是洁癖——`TestFilterHeaderRightClickOpensPanel` 的注释（`:95-98`）记的就是
  反了会被自己那一帧的按下关掉。
- **焦点**：~~菜单行是 `widget.Clickable`，不领键盘焦点~~ **这条写错了，落地时取证证伪**：
  vendored `widget/button.go:157-160` 让每一颗 `Clickable` 在鼠标**按下**那一步就发出
  `key.FocusCmd` 抢焦（只在 `Source == pointer.Mouse` 时），与 #29 修的是同一笔。
  后果正是下面这条：`clearSelectionIfUnfocused`（`datagrid.go:347-359`）每帧检查网格是否持焦，
  焦点一走格级选中就被抹掉。改法与断言见 6.18.7。
- **反馈**：新回调 `OnColumnCopy func(name string)`（**不复用 `OnCellCopy`**：
  它的文档与宿主文案都是"已复制字段结果"，混用会让状态栏说不清复制了什么）。
  SQL 结果宿主接 `v.setStatus("已复制列名 " + name)`，与 `:4003` 同一口径。
- **Esc**：菜单不抢焦点 ⇒ 没有 Esc 也可用（点别处即收起）。建议不加，加了要新写焦点归还逻辑。
  *（前半句按上面的订正已经站不住——菜单行确实抢焦；后半句仍然成立，本批没给菜单加 Esc，
  点别处收起够用。这条不是被证伪的判据，是理由换了。）*

#### 6.18.4 改动面

| 文件 | 改什么 |
|---|---|
| `components/action_menu.go` | 加可选锚点入参（nil = 现行为）；宽度仍 `ActionMenuWidth`，越界夹进取宿主给的可视宽 |
| `components/datagrid.go` | `Column.Filterable` 注释补一句"右键弹菜单"；新增 `headerMenu ActionMenu` + `OnColumnCopy` 字段；`layoutHeader:604-606` 由"直接开面板"改为"开菜单"；`Layout:342` 处排浮层；`ClearFilters`/换列时收起 |
| `components/datagrid_filter.go` | `openFilterPanel` 保留为"菜单第二行的动作"，`processHeaderFilter` 的目标从 `openFilterPanel` 换成 `openHeaderMenu`；与菜单互斥 |
| `modules/sql_query/view.go` | `:2052` 旁边接 `OnColumnCopy` → `setStatus` |
| 其余四张表的宿主 | 不动（拿不到状态栏文案，功能仍然可用）；要不要各写一句 `setStatus` 归到待拍 ⑤ |
| `doc/DEVELOPMENT.md` | 本节 + 8.3 闸门计数 + 10.3 实机条目 + 第十一节一行 |

#### 6.18.5 闸门

1. **纯函数** `headerMenuItems(col Column) []string`：可筛选列给两行、不可筛选给一行（或空）。
   这条把"几行"从绘制里剥出来，避免以后加第三行时菜单高度写死两处。
2. **跨帧点击**（`router_harness_test.go`，它已有 `pointer.ButtonSecondary` 通道 `:104`）四条：
   右键表头 → 菜单开且**空转 4 帧不自己收起**；点第一行 → `OnColumnCopy` 收到该列 `Title` 且菜单收起；
   点第二行 → 筛选面板开在该列且回填已有条件；面板开着时右键另一列 → 只剩菜单。
3. **既有三条必须改而不是删**，并在测试名里留痕：`TestFilterHeaderRightClickOpensPanel`、
   `:127` `…SwitchesColumn`、`:230` `TestFilterClickOutsideDismissesKeepingCondition` 现在都假定
   右键一步到面板。改成"右键 → 菜单 → 点『筛选本列』→ 面板"。
   *反例：悄悄把断言放宽成"面板或菜单任一开着"，那等于没闸门。*
4. **负对照两条**：① 撤掉 `DismissArea` 那次登记 ⇒ 第 2 条必须红；
   ② 把互斥那行注释掉 ⇒ 第 2 条最后一项必须红。
5. **不改几何**：菜单出现/收起前后，列宽、表头高、行数断言全等（`TestFilterMarkerDoesNotChangeColumnWidths:445`
   同一手法），防"浮层挤矮表格"。
6. `themecheck` 项数不变（无新 token；底色沿用 `actionMenuRowVisual`）。
7. **剪贴板真值不可自动化断言**：`clipboard.WriteCmd` 在 headless 下不落到系统剪贴板，
   所以测试只能证明"参数是那个列名"。**"粘到编辑器里确实是列名"只能实机验**，文档要这么记，别写"已验证"。

实机（§10.3，只有用户能验）：五张表各右键一次表头；复制后粘进 SQL 编辑器；横向滚到最右再右键
（菜单不能垂出视口）；明暗两套主题下悬停行底色；Windows 150% / 175% / 200% 缩放下菜单宽度与行高；
选中一格后右键表头再点别处收起，格级选中不应消失。

#### 6.18.6 待拍板清单

| # | 事项 | 我的建议 |
|---|---|---|
| ① | 表头右键给菜单 (A) 还是往现有面板里塞按钮 (B) | **A**，用 A1（扩共享 `ActionMenu`，不自写第二份浮层） |
| ② | 接受"筛选"从 0 击变 1 击 | 接受（这是 A 的全部内容）。若不接受，就只能退到 B |
| ③ | 「#」序号列 | 保持现状（右键仍无反应），既有那条断言不动 |
| ④ | 复制内容 | 原样 `Title`，不加引号/前缀 |
| ⑤ | 另外四张表要不要一起写状态栏文案 | 组件默认不报，宿主各接一行；先只接 SQL 结果，其余等实机觉得缺再说 |
| ⑥ | 交付顺序与版本号 | 本条不依赖 §6.15／§6.16／§6.17，改动面也互不重叠（那三条动 `config`/`settings`/`diagnostics`，本条动 `components`/`sql_query`），**可以插队先做**。四条同批则一个 MINOR `1.16.0+ui`；分开按交付先后依次取号 |

**09-26 拍板结果**：六条**全部取建议列**（① 走 A1 扩共享 `ActionMenu`；② 接受"筛选从 0 击变 1 击"；③「#」列保持无反应、既有断言不动；④ 复制原样 `Title`；⑤ 先只接 SQL 结果一张表；⑥ 插队但**不与 `1.16.0+ui` 同批**——那一版必须先只带 §6.15–§6.17，本条落到下一号）。

#### 6.18.7 落地记录（2026-09-27，代码已完成、**随 `1.17.0+ui` 出产物**）

**落到的位置**（路径按当前树，行号是此刻的）：

| 文件 | 落成了什么 |
|---|---|
| `components/action_menu.go` | `Layout:71-73` 变成 `layoutAt(gtx, th, nil)` 的一行包装；新增**非导出**的 `layoutAt:82`（`anchor *image.Point`，nil 即原行为）与非导出的 `show:60`。锚点分支只在 `:124-128`，仍只往左夹。两位跟踪页宿主一行未改 |
| `components/datagrid_header_menu.go`（**新文件**） | `headerMenuItems:28`（纯函数，不可筛选列返回 nil）、`openHeaderMenu:40`、`processHeaderMenuDismiss:67`、`layoutHeaderMenuOverlay:78`、`onHeaderMenuSelect:114` |
| `components/datagrid.go` | `Filterable` 文档改成"右键弹动作菜单"（`:44-47`）；`OnColumnCopy:82-85`；`headerMenu/headerMenuCol/headerMenuHadGridFocus:134-145`；`NewDataGrid` 里 `headerMenuCol: -1`（`:224`）；`Layout` 排两道 dismiss（`:239` 面板、`:243` 菜单）与两块浮层（`:363` 面板、`:366` 菜单）；表头调 `processHeaderRightClick`（`:629`） |
| `components/datagrid_filter.go` | `processHeaderFilter` 改名 `processHeaderRightClick:257`，命中的目标从 `openFilterPanel` 换成 `openHeaderMenu(gtx, col)`（`:277`）；`openFilterPanel:283` 保留为"菜单第二行的动作"并先 `headerMenu.Close()`（`:290`）；`ClearFilters:132` 两块一起收（`:135-136`） |
| `modules/sql_query/view.go` | `:1106` 接 `OnColumnCopy` → `setStatus("已复制列名 " + name)`。建格点只有这一处（`:1101`），`page.Grid = view.Grid`（`:1156`），所以一份接线覆盖 SQL 结果全部页签 |
| `cmd/themecheck/main.go` | 见下面的"像素链路" |

**与文档原案的三处偏差**（都是落地时的判断，不改口径）：

1. `layoutAt` 与 `show` 都**不导出**。原案说"加一个可选锚点入参"，若直接给 `Layout` 加参数就改了两位在别的包里的宿主的调用点，而它们要求逐字节不变；`show` 同理——右键宿主没有那颗可点按钮，`Toggle` 的语义（"翻"）在这里是错的（同列再右键该换列而不是收起）。
2. 菜单位置每帧重算（`columnLeftPx` 已扣横滚），不缓存像素。原案 6.18.4 写的"越界夹进取宿主给的可视宽"落成 `:91-97`：左沿取该列左沿、右端夹进 `g.viewportW`。
3. `NewDataGrid` 里**不**绑 `OnSelect`。回调签名 `func(index int)` 里没有 `gtx`，而剪贴板只能经 `gtx.Execute` 发出；改成 `layoutHeaderMenuOverlay` 每帧重绑一次闭包（`:90`），排在 `layoutAt` 内部第一次消费点击之前，不存在"带着上一帧闭包被点中"的窗口。

**焦点那一笔（对 6.18.3 的订正）**：菜单存续期间每帧发 `key.FocusCmd{gridTag}`（`datagrid_header_menu.go:105-107`），
前提由 `openHeaderMenu` latch 住（`:54` 记 `gtx.Focused(&g.gridTag)`）。承重的是**每帧那一道**而不是消费回调里那一道：
`widget.Clickable` 的抢焦命令与浮层末尾的归位命令落在**同一帧**，后发的赢，所以只在 `onHeaderMenuSelect` 里补一次不够——
按下那一帧（菜单已开、行还没点）焦点就已经被抢走了。原来那句"菜单行不领键盘焦点"是错的，已就地订正。

**闸门 10 条**（`datagrid_header_menu_test.go`，全部走进程内 `input.Router` 合成事件、一次点击跨帧注入；
本包 top-level 112→**122**、全仓 754→**764**）：
行形状（表驱动 4 档）、右键到菜单而不是面板（含"空转 4 帧不自己收起"与两条负对照：不翻排序、不改列宽）、
点第一行回报 `Title` 原样、三列各右键一次各自报各自的名字、点第二行进面板且回填该列条件、
两块浮层互斥、点菜单外只收起浮层而条件不动、「#」列既不给行也不延迟出现、
浮层前后逐列像素宽与可见行数全等、格级选中全程不消失。
另有三条既有断言按 6.18.5 第 3 条**改名并加一跳**而不是放宽：`TestFilterHeaderRightClickOpensPanelViaMenu`、
`TestFilterHeaderMenuSwitchesPanelColumn`、`TestFilterClickOutsideDismissesKeepingConditionViaMenu`。

**负对照五处（2026-09-27 逐条实跑，两条红、三条绿，绿的那三条下面写明为什么不承重）**：

| # | 撤掉什么 | 结果 |
|---|---|---|
| A | `layoutAt` 里那次 `DismissArea` 登记（`action_menu.go:113`） | **红** `TestHeaderMenuClickOutsideDismissesKeepingCondition:205 「点菜单外没收起菜单」` |
| B1 | `openHeaderMenu` 里的 `g.CloseFilter()` | 绿——同一次右键的按下同时命中面板的整窗收起区，`processFilterDismiss`（`datagrid.go:239`）排在表头判定之前，面板在那之前就关了 |
| B2 | `openFilterPanel` 里的 `g.headerMenu.Close()` | 绿——`ActionMenu` 的契约本就是"回调时已收起"（`layoutAt:93-97` 先 `m.Close()` 再 `OnSelect`） |
| C1 | 菜单存续期间那道每帧 `FocusCmd{gridTag}` | **红** `TestHeaderMenuKeepsSelectedCell:299 「点「复制列名」把格级选中抹掉了」` |
| C2 | `onHeaderMenuSelect` 末尾的归位块 | 绿——同一帧里 C1 那道命令排在它后面，后发的赢 |

B1/B2/C2 三行**都保留了**，并把"今天不承重"写在各自注释里（与 `action_menu.go:87-91` 那条既有先例同一口径）：
它们把"同帧只有一块浮层""任何抢焦 clickable 都要归位"两条不变式落在代码上，撤走达成它的那条既有机制时这里不会变成第二个坑。
诚实的代价也说清：**互斥那两条闸门是"结果"断言，归因不到某一行**，这点别再对外说成"负对照已证明其必要"。

**像素链路（一处必改，不是新增）**：`cmd/themecheck/main.go:621-636` 的筛选夹具今天要多跳一次——
右键只到菜单，得把指针移到 `(filterMenuX, filterMenuRowY)`（`:571-572`，由 `ActionMenuWidth`/`HeaderRowHeight`/
`Pad4`/`DropdownRowHeight` 推出，无硬编码）再走完一次按下-抬起，面板才出现。
**改之前那四条先红了**：`filter-band`、`filter-w`、`filter-panel`、`filter-row1-gone`（这正好证明这四条像素闸门
是真的在驱动交互链路，不是读了个测试后门）。改完后 `go run ./cmd/themecheck` **116 项 PASS / 0 FAIL / 22 图**
（图张数是本次运行新写入 temp 的 png 实数，`find -mmin -3` 得 22）——与 §6.20 那批持平，**净增 0 项 / 0 图**，
因为菜单用的全是 `ActionMenu` 既有 token 与既有卡片底色。

**全量**：`go test ./internal/... ./cmd/studio -count=1` **15 个包全 `ok`、0 FAIL**（实跑，不是沿用）；
`gofmt -l internal cmd` 无输出；`go vet` windows/amd64 与 windows/386 各零告警。

**实机（§10.3，只有用户能验）**：见该节新增那一行。剪贴板真值尤其只能实机——headless 下
`clipboard.WriteCmd` 不落系统剪贴板，闸门只能证明"交给它的那串字是列名"。

**顺带发现、本批没动的开口**：那两位跟踪页宿主（MSSQL / Oracle 的「导出 →」）走的是同一份 `ActionMenu`，
行同样会抢键盘焦点（`widget/button.go:157-160`）——它们没有"格级选中"这种具体后果，但"点完菜单行之后
焦点悬空、快捷键全无接收者"这条与 #29 同形。修法是往 `layoutAt` 里加与 `Button` 同样的
`releaseClickFocus`，那会**改动两位宿主的焦点行为**，而本批只点名 SQL 结果，故记下不动（归 #137 review 台账）。

### 6.19 SQL 查询「快捷输入」：可配置语句模板 + 缩写展开（2026-09-25 立项，09-26 按建议档拍定，**09-27 已落地，落地记录见 §6.19.7**）

**缘起**：用户截图（SQL 查询页，红框圈住工具条上的 执行 / 停止 / 美化 三颗图标按钮）＋
「美化 sql 按钮旁边，增加快捷输入配置的按钮，可以配置常用的查询语句，可以通过输入指定文本，然后加上快捷键生成语句」。

**先记一笔产物口径**：那张截图状态栏写的是 `版本 1.14.1+ui`，而源码与 `bin/DbOpsStudio.exe`、
`bin/DbOpsStudio-x86.exe` 都是 `1.15.3+ui`（2026-09-25 用 `grep -c` 在两个产物里各命中 2 处）。
也就是说图里跑的是**落后五个小版本**的进程。1.14.1 早于 1.15.0（目标库下拉）、1.15.1–1.15.3
（勾选框残留背景、输入框降部被裁），所以**这张图上的界面细节不能当现状依据**，
本节所有结论都按当前源码重新取证。

#### 6.19.1 这一条其实是两半，而"快捷键生成"那一半已经存在

用户要的是「配一批常用语句 → 打缩写 → 按一个键展开」。展开这半不需要新造机制：

| 现成的东西 | 证据 |
|---|---|
| 编辑器补全已经把 **Tab / Enter 当作"接受高亮候选"** | `sql_query/view.go:4766-4774` 仅在 `state.visible` 时登记这两个键，`:4790-4791` → `acceptCompletion` |
| 接受动作就是"把光标前那个词整段替换掉" | `:4814-4820`：`SetCaret(context.StartRune, caret)` 选中词 → `Editor.Insert(item.Text)`。`StartRune` 由 `completionContextAt` 算出（`autocomplete.go:243-285`） |
| 候选来源是**可插的一列 switch** | `autocomplete.go:461-480`：按 `ctx.Mode` 分别 `addPrefixMatches` 关键字/函数/字段/表；`:33` `completionKind` 加一个值即可 |
| 手动唤出列表的键也在（Ctrl+Space） | `:4764` `key.NameSpace + key.ModShortcut` → `state.manual = true` |
| 字符串字面量与注释里**不弹补全** | `:500-551` `sqlCompletionDisabledAt`，模板展开天然继承这条 |
| 中文缩写天然可用 | `isIdentifierByte` 把 `b >= 0x80` 算作标识符字节（`:309-312`），所以「住院」会被当成一个词扫出来；`hasPrefixFoldASCII`（`:817-827`）对相同 UTF-8 字节逐字节相等 ⇒ 精确前缀命中。**不需要为 CJK 新写匹配器** |

**结论：不新增任何全局快捷键。** 模板作为补全的一个新来源排在最前，用户打缩写 → 列表第一行就是它 →
按 Tab（或 Enter）整段替换。这正是"输入指定文本 + 快捷键生成语句"，而且与用户已经习惯的表名补全是同一套手感。
*（另配一个独立热键是可行的，但要抢在 `widget.Editor` 之前消费按键，且与 `:2747` 的自动缩进、
`:4766` 的候选接受三方争键，收益不抵风险——列为待拍 ②。）*

真正**新造**的是另一半：模板的**数据、存储与配置界面**。今天全仓没有"用户可编辑的语句模板"这个东西——
SSH 终端那颗同名按钮 `快捷脚本`（`ssh_terminal/view.go:328`、`:388`、`:1097-1126`）是**硬编码 chip 列表**，
点一条 `sendLine(cmd)` 打进 PTY，既不能增删也不落盘，只能借它的**入口形状**，不能借它的实现。

#### 6.19.2 存储：建议密文，且这条要拍

模板正文里会写什么？医疗现场最典型的三条：`SELECT * FROM HIS.dtl_reg WHERE pat_no = '00074215'`、
按院区的库名、按系统的表名。**这些不是偏好，是数据**。

| 落点 | 现成度 | 判断 |
|---|---|---|
| `app_settings.json`（明文） | `config.LoadAppSettings()` 直接加字段即可 | 最省事，但模板明文躺在 `%APPDATA%\DBOpsStudio2026\`，任何备份/截屏取证都带出去 |
| **`sql_snippets.enc`（AES-256-GCM）** | `config.LoadEncryptedJSON` / `SaveEncryptedJSON` **已经是通用函数**，API 收藏整份就是走它（`api_client/favorites.go:82`、`:90`） | **建议这一档**。接线成本与明文几乎一样（同一对函数、同一个文件名常量），换来与凭据同一档的保护 |

建议照抄 `favorites.go` 的三条既有纪律，不要自己发明：
① 条数上限（那里是 `maxFavorites = 200`，模板建议 **100**；**「超出淘汰最旧」这句落地时改成「超出拒绝新增」，理由见 §6.19.7 口径订正第 1 条**）；
② `ensureXxx` 懒加载 + 内存副本（`:125-138`）；
③ **读失败就冻结写入**（`:133-137` 记 `favoritesErr`、`:188-194` 失败即停）——
否则解密失败后用空列表保存一次，就把用户的模板全清了。这条是真实数据丢失路径，必须有闸门。

#### 6.19.3 配置界面：弹窗，不是设置中心

`components.ModalDialog`（`modal.go:13-66`，整屏 scrim + 居中内容，scrim **刻意不用 PassOp** 所以能挡住下层）
已被存储过程弹窗用过。设置中心是"偏好"，模板是"用户数据"，而且离编辑器太远——不建议新开一页。

弹窗内三件事：一张模板表（缩写 / 说明 / 正文预览 + 删除）、一块编辑区（单行缩写 + 单行说明 + **多行正文**）、
保存/取消。动作按钮按 [[弹窗动作按钮配对偏好]]：取消配 `IconX`、确认配 `IconCheck`。
入口按钮放 `sql_toolbar.go:36` 那颗 `Format` 之后，`Ghost = true` 与三颗邻居一致（`view.go:370`），
图标**复用现成的 `IconZap`**（`icons/lucide_data.go:255`，SSH「快捷脚本」与跟踪页两颗 chip 都在用它）——
新增一个图标要往 `lucide_data.go` 里补 SVG path，本条不值。

**窄窗风险要先量**：这一带是 `Band(gtx, theme.ExecBarHeight, …)` 固定高 + `SpaceBetween`
（`sql_toolbar.go:20`、`:26`），左侧四颗按钮全是 `Rigid`，右侧还有 150dp + 100dp 两颗下拉和一段方言标签。
Band 不折行，溢出直接被裁（MSSQL 跟踪筛选行折行那一笔是另一套布局）。所以加第 4 颗必须配一条
窄窗闸门（见 6.19.5 第 6 条），并给右侧那段 `fmt.Sprintf("%s | UTF-8 | %s", …)` 标签（`:52`）留先省略的余地。

#### 6.19.4 口径

- **一条模板**：`{Key 缩写, Title 说明, Body 正文, Dialect 方言绑定}`。
- **方言绑定**：本仓同时接 T-SQL / PL-SQL / MySQL / PostgreSQL（`sql_toolbar.go:93-109` 的
  `dialectLabelForProfile` 就是按**连接类型**给的）。`SELECT TOP 100` 在 Oracle 上是错的，
  `ROWNUM` 在 MSSQL 上也是错的。建议**每条可勾方言，默认"全部"**，补全时按当前页签连接的方言过滤。
  这是"多引擎并存"的直接后果，不是为未来预留。
- **展开后光标落点**：V1 **不做占位符**（`${1}`、`{table}` 之类）。纯文本插入、光标停在插入末尾。
  占位符要引入 tab-stop 状态机，还要与"Tab 已被接受候选占用"（`:4770`）争键，是独立一条。
- **与表名/关键字撞车**：`sf`、`sel`、`user` 这类缩写天然和补全候选重。建议模板**排在最前**
  并在 `Detail` 里标「快捷输入」，靠顺序而不是隐藏来区分。
- **候选名额**：`completionLimit = 16`、弹层 8 行（`autocomplete.go:12-13`）。模板若不限流，
  一批同前缀的模板能把表名/字段候选挤光。建议**模板最多占 4 个名额**，其余仍给现有来源。
- **作用域**：模板是**用户级、跨页签共享**（放在 `View` 上，不放 `page.Completion`）；
  方言过滤才需要看页签的连接。
- **触发时机不变**：仍走 `completionEditShouldTrigger`（`:596-609`）——光标在标识符尾部才弹，
  空格/退格不弹。模板不额外放宽门禁。

#### 6.19.5 闸门

1. **纯函数** `matchSnippets(items []SQLSnippet, prefix string, dialect string) []completionItem`：
   精确 > 前缀、方言过滤、上限 4 条、`Detail` 固定「快捷输入」。表驱动，含一条中文缩写用例
   （「住院」→ 命中，且**不能**被 `fuzzyMatchASCII` 的逐字节匹配从别的串里拼出来）。
2. **展开真值**：`insertSnippetAt` 之后断言编辑器文本 = 前缀之前的部分 + Body + 前缀之后的部分，
   且光标在 Body 末尾。这条守的是"替换而不是追加"——`acceptCompletion` 已经踩过一次。
   *（落地订正：`insertSnippetAt` 这个函数**不存在**，展开按待拍 ② 复用 `acceptCompletion`，
   所以这条改在那一条路径上断言，见 §6.19.7 口径订正第 2 条。）*
3. **跨帧点击 + 按键**（`input.Router` 合成事件，一次点击跨帧注入）：打 `sf` → 弹层第一行是模板；
   按 Tab → 正文整段落进编辑器且弹层收起；**按 Enter 同样**（`:4790` 两条键并列，别只测一条）。
4. **负对照三条**：① 撤掉方言过滤 ⇒ 那条 Oracle 模板必须让闸门红；② 撤掉"读失败冻结写入" ⇒
   构造一次解密失败再保存，闸门必须抓到"空列表覆盖了旧文件"；③ 把模板名额上限拿掉 ⇒
   断言"表名候选仍然在列"的那条必须红。
5. **Esc 抑制仍然有效**：模板走同一条 `suppressed` 路径（`:4792-4797`），别给它开后门。
6. **窄窗**：固定高度 Band 里第 4 颗按钮在窄约束下仍完整可见（像素或尺寸断言），
   且**几何不变量**：加按钮前后 `ExecBarHeight` 与三颗老按钮的位置不许动。
   *（落地订正：写这条时工具条左侧还是三颗，§6.20 第一批④ 的「执行计划」先落了，
   所以本条量的是**第 5 颗**；「加按钮前后」是一次历史 diff，树里没有可比对象，
   改成断言「五颗在 1180 与 960 两档下坐标逐点相同且同行同序」，见 §6.19.7 口径订正第 3 条。）*
7. `themecheck` 项数不变（scrim、卡片、按钮、表格都是既有 token）；`go vet` amd64+386 零告警。
8. **实机才能验**：真按 Tab 展开、模板文件跨重启还在、删掉 `app_config.key` 后模板读不出来时
   程序不崩且报"快捷输入不可用：…"、中文输入法组合期打缩写不留残字（[[§10.3 IME 九项]]同一条)。

#### 6.19.6 待拍板清单

| # | 事项 | 我的建议 |
|---|---|---|
| ① | 模板存明文还是密文 | **密文 `sql_snippets.enc`**，走 `config.LoadEncryptedJSON/SaveEncryptedJSON`（`favorites.go:82/90` 现成）。若你要方便手改文件，才退回明文 |
| ② | 展开用「补全列表 + Tab/Enter」还是**另配一个独立热键** | 前者。零新键绑定、复用已验过的替换路径；独立热键要与自动缩进和候选接受争键 |
| ③ | 要不要方言绑定 | 要，默认「全部」。多引擎并存是本仓现实，`TOP` / `ROWNUM` 放错引擎直接报错 |
| ④ | 占位符（`${1}` / 可跳转槽位） | **V1 不做**。纯文本插入 |
| ⑤ | 配置界面：弹窗还是设置中心新页 | 弹窗（`components.ModalDialog`，存储过程弹窗已用） |
| ⑥ | 条数上限与名额 | 模板 100 条；补全弹层里最多占 4 个名额，其余留给表/字段/关键字 |
| ⑦ | 与 §6.18／§6.15–6.17 的排期 | 本条与 §6.18 **同属 `sql_query`+`components`**，但改的文件不同（§6.18 动 `datagrid*`/`action_menu`，本条动 `sql_toolbar.go`/`autocomplete.go`/`view.go` 补全段），不冲突。四批若分开交付，版本号按实际先后取 MINOR；同批则合一个号 |

**09-26 拍板结果**：七条**全部取建议列**（① 密文 `sql_snippets.enc` 走 `config.LoadEncryptedJSON/SaveEncryptedJSON`；② 展开用补全列表 + Tab/Enter，不新增热键；③ 带方言绑定、默认「全部」；④ V1 不做 `${1}` 槽位；⑤ 配置界面用 `components.ModalDialog` 弹窗；⑥ 模板 100 条、弹层最多占 4 个名额；⑦ 与 §6.18 不冲突，排在其后）。

#### 6.19.7 落地记录（2026-09-27，代码已完成、**随 `1.17.0+ui` 出产物**）

**落到的位置**（路径按当前树，行号是此刻的）：

| 文件 | 落成了什么 |
|---|---|
| `modules/sql_query/snippets.go`（**新文件**，321 行） | 数据层。`sqlSnippetsFileName:19`、`maxSQLSnippets:22`、`snippetCandidateLimit:25`、`snippetDetailPrefix:27`；方言键 `snippetDialectAll/MSSQL/Oracle/MySQL/Postgres:33-37` 与只读用的 `snippetDialectUnknown:39`；下拉项 `snippetDialectOptions:43-52`；`SQLSnippet:55`；`snippetBinding:68`、`snippetDialectOf:82`、`snippetDialectMatches:101`、`snippetDetail:112`；纯函数 `matchSnippets:125`；`validateSQLSnippet:201`、`upsertSQLSnippet:225`、`removeSQLSnippet:241`；密文读写 `loadSQLSnippets:253`/`saveSQLSnippets:262`；`ensureSQLSnippets:271`、`snippetItems:285`、`persistSQLSnippets:301`、`snippetUnavailable:315` |
| `modules/sql_query/snippet_dialog.go`（**新文件**，458 行） | 弹窗。状态机 `toggleSnippetDialog:66`、`openSnippetDialog:74`、`closeSnippetDialog:84`、`resetSnippetForm:89`、`loadSnippetIntoForm:99`、`snippetForm:110`、`saveSnippetFromForm:121`、`deleteSnippet:145`、`processSnippetKeys:171`、`ensureSnippetRows:189`；布局 `layoutSnippetModal:201`（700x460dp，窗口更小则向内收）、`layoutSnippetHeader:235`、`layoutSnippetBody:256`、`layoutSnippetList:265`、`layoutSnippetEmptyList:294`、`layoutSnippetRow:328`、`snippetCell` 与定宽列 `:35-41`；正文预览 `snippetPreview:56`（按 rune 截 42） |
| `modules/sql_query/autocomplete.go` | 新候选档 `completionSnippet:36`；`completionState.snippets:87` 与 `snippetDialect:89`；注入点 `:475-481`（排在**所有**既有来源之前，且 `ctx.Qualifier` 非空时不投）；`addSnippets:732`；`completionItem.Insert:45` 与 `insertText():49` |
| `modules/sql_query/view.go` | 字段 `:246-267`；构造与接线 `:389`（`IconZap` 入口）、`:546-559`（`OnClick`、`Ghost`、三颗弹窗按钮）；键链 `:3078-3085`（弹窗开着时 `processSnippetKeys` 顶掉编辑器快捷键）；`modalVisible:3094` 计入 `snippetOpen`，整页在 `:3099-3105` 走 `gtx.Disabled()`；浮层 `:3141-3147`；`completionKindText:5360` 给模板固定「快捷输入」；`refreshCompletion:5370` 每帧抄用户级切片头（`:5376`）并按**本页签**连接算方言（`:5377`）；展开仍走 `acceptCompletion:5320-5348` |
| `modules/sql_query/sql_toolbar.go` | `:52` 那颗第 5 颗按钮，位置按 §6.19.3 落在「美化」之后 |
| `modules/sql_query/snippets_test.go`（**新文件**，738 行） | §6.19.5 全部闸门 + 三条负对照的可执行版本，逐条对应见下 |

**口径订正三条**（都是落地时发现的、文档原案与代码不符，不改口径而是把口径写对）：

1. **§6.19.2 ①「超出上限淘汰最旧」改成「超出拒绝新增」**。`snippets.go:20-21` 记了理由：收藏那条能淘汰，是因为它本来就是自动记录的历史、少一条不心疼；模板是用户一条条手写的资产，静默吃掉一条比拒了重。落点在 `validateSQLSnippet:219`（新增撞上限才报，改自己不算）。闸门：`snippets_test.go:539` 的「到上限拒绝新增」与「到上限仍可改」两支——只有两支都在，才排除掉"永远拒绝"这种假通过。
2. **§6.19.5 第 2 条点名的 `insertSnippetAt` 不存在**，展开按待拍 ② 复用 `acceptCompletion`（`view.go:5320`）。这不是换个名字：它意味着模板与表名候选走的是同一次 `SetCaret(start, caret)` + `Insert` 替换（`:5331/5334`），所以"替换而不是追加"由同一道实现保证、也由同一道闸门守（`snippets_test.go:149`）。为此新增的是 `completionItem.Insert` 与 `insertText()` 这一对：弹层里的 `Text` 保持缩写（高亮、去重、替换区间全按它算），落进文档的才是正文。
3. **§6.19.5 第 6 条量的是第 5 颗而不是第 4 颗**（写那条时工具条左侧还是三颗，§6.20 第一批④ 的「执行计划」先落了）。且"加按钮前后位置不许动"是一次**历史 diff**，树里没有可比对象，断言不了；改成可执行的等价形状：五颗在两档窗宽下**都有命中点、横向严格递增、纵差不到 2px、且坐标逐点相同**（`snippets_test.go:703`）。窄档取 `cmd/studio/main.go:115` 的 `app.MinSize(960, 600)`。720 那一档也实测了：整条工具栏下移 4px（上面的页签带先折），但它低于程序允许的最小窗口宽，**不在支持范围内**，所以只把数字留在测试注释里，不当闸门也不对外说"窄到 720 也没事"。

**两处"红过才算取证完"的测试写法修正**（改的是测试不是实现，但结论值得记）：

- 第一版在**从未布局过的 `Editor`** 上直接 `SetText` + `SetCaret`，展开结果成 `...ordersf;`、弹层也根本不开。根因在 vendored gvcode：`textView.Replace`（`third_party/gvcode/editor/text.go:349`）两端都经 `closestToRune` 解算，没有有效 layouter 时把 `(0, 2)` 的选区解成 1 个 rune；而首次布局会把 `SetCaret` 存的原值按**行尾**解算掉（探针：`sf` 到 2、`sf;` 到 3、`sf; -- x` 到 8）。修法是夹具改成逐帧驱动，并在布局之后用 `appendThenStepBack`（`snippets_test.go:284`）接文本再退回插入点——**不是**把断言改成"当前这个值"。
- `TestBrokenSnippetStoreRefusesToOverwrite` 第一版红在「状态栏没报『快捷输入不可用』」。查下来是 `snippetItems()` 根本不写状态栏，报的人是 `openSnippetDialog()`。改成**先开弹窗再读状态栏**，而不是给一个 getter 加副作用。

**闸门 16 条**（`snippets_test.go`；top-level 计数一律用 **PASS + SKIP** 口径，SKIP 是 live 闸门离线不计通过）：
全仓 **764（757 PASS + 7 SKIP）→ 780（773 PASS + 7 SKIP）**，净增 16 全在本包——
`internal/modules/sql_query` 的 PASS **205 → 221**（205 是把新文件临时移出树后同一棵树实测的，不是减法推的）。
`internal/ui/components` 仍 **122**（本批未动组件）。那 7 条 SKIP 一字未动：6 条 live 闸门在本包（`exec_procedure_live_test.go` 3、`mssql_ssl_live_test.go` 1、`postgres_live_test.go` 2），1 条是 `cmd/studio/window_transitions_windows_test.go`。对 §6.19.5 的覆盖：

| §6.19.5 | 闸门 |
|---|---|
| 1 纯函数 | `TestMatchSnippetsRankingAndDialectFilter:61`（表驱动 11 支：精确优先、mssql 挡 oracle、oracle 挡 mssql、未连接全放行、空绑定、认不出绑定、中文前缀命中、中文看方言、空前缀不投、无命中、名额四条）+ `TestSnippetsMatchPrefixOnly:128` |
| 2 展开真值 | `TestAcceptingSnippetReplacesPrefix:149`、`TestSnippetWithQualifierIsNotOffered:175` |
| 3 跨帧按键与鼠标 | `TestSnippetPopupAndKeyExpansion:296`（Tab / Enter / Return 三个子档）、`TestClickingSnippetRowInsertsBody:348` |
| 4 负对照 | 见下面三条，另 `TestSnippetDialectFollowsPageProfile:364` 是 ① 的端到端版 |
| 5 Esc 抑制 | `TestEscapeSuppressesSnippetPopup:395` |
| 6 窄窗 | `TestSQLToolbarStaysOneRowWhenNarrow:703` |
| 存储与校验 | `TestSQLSnippetsRoundTripIsEncrypted:428`、`TestBrokenSnippetStoreRefusesToOverwrite:485`、`TestValidateSQLSnippet:539`、`TestSnippetUpsertAndRemoveCopyOnWrite:579`、`TestSnippetPreviewFoldsAndTruncates:610`、`TestSnippetDialectOptionRoundTrip:624` |

**中文那条要单独说清**（§6.19.5 第 1 条要求「不能被 `fuzzyMatchASCII` 从别的串里拼出来」）：`TestSnippetsMatchPrefixOnly` 的写法是先断**另一个**匹配器会命中（`fuzzyMatchASCII("住院医嘱", "院医")` 为真），再断 `matchSnippets` 返回 0 条。只写后半句的话，一条"永远不匹配"的实现也能过——这与 [[闸门证据必须归因到被测对象]] 是同一条坑。

**负对照三条真跑**（§6.19.5 第 4 条，逐条改源、真红、再从 `/tmp` 副本还原）：

| # | 改动 | 实测红输出 |
|---|---|---|
| ① | 撤 `matchSnippets:137` 的 `snippetDialectMatches` | 表驱动四支红：`mssql_页签挡掉_oracle_模板` 得 `[sf sfo sf_top]` want `[sf sfo]`；`oracle_页签挡掉_mssql_模板` 同理；`中文缩写也要看方言` 得 `[住院医嘱]` want `[]`；`精确排在前面` 也红（多出的那条正是 Oracle 档）。端到端那条红在 `snippets_test.go:385`「MSSQL 页签里出现了绑定 Oracle 的模板」 |
| ② | 撤 `persistSQLSnippets:302-305` 的 `snippetsErr` 守卫 | 先红在 `snippets_test.go:514`「读失败期间居然写盘成功」。因为那是 `t.Fatal`，**临时**把这一条降成 `t.Log` 让执行走到文件比对，第二红是 `:516`「文件被写成 `"\x1cX\xf9ZL&\xfd...."`，用户原有的模板没了」——这就是这条闸门存在的全部理由：一次解密失败后的保存会清掉用户全部模板。**源文件与测试文件都已还原**（还原后 16 条重跑全绿） |
| ③ | 撤 `matchSnippets:134-136` 的名额上限 | `TestSnippetsLeaveRoomForTableCandidates:221` 红在「模板占了 16 个名额, want 4」——16 就是 `completionLimit`，表名候选被整批挤光；表驱动那支红在「返回 6 条，超过名额 4」 |

**未断言的一项（如实记下）**：密文文件的 0600 权限位**没有闸门**。Windows 上 `os.Stat` 拿不回 POSIX 模式位，全仓也没有任何一条测试断言过它（写了必红在环境而不是红在实现）。这一档改由两条守：`TestSQLSnippetsRoundTripIsEncrypted` 断密文里读不出四条明文指纹，`TestBrokenSnippetStoreRefusesToOverwrite` 断读坏了不写。与 §6.19.2 建议照抄的 `favorites.go` 是同一处境——那里同样没断言权限位。

**§8.3 全量实跑**：`gofmt -l` 干净、`go build ./...` 通过、`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿 / 0 FAIL**、vet windows/amd64 与 windows/386 各零告警、`themecheck` **116 项 PASS / 0 FAIL / 22 图**（与 §6.18 逐项一致，净增 0 项 0 图：弹窗、卡片、下拉、表格行、按钮全是既有 token，本批无新像素面——即 §6.19.5 第 7 条成立）。

**实机六项未验**（§6.19.5 第 8 条那四项，加两条本批才确认"离线结构上碰不到"的，只有用户能验，已进 §10.3 同日条）：真按 Tab 展开、模板跨重启还在、密钥不在位时不崩且报「快捷输入不可用：…」、中文输入法组合期打缩写不留残字、方言绑定在真连接上那一刀、工具条第 5 颗与弹窗在真 DPI 下的形状。

**版本号未动**（仍 `1.16.0+ui`）：产物留给下一次交付构建统一递增，下一个 MINOR 取 `1.17.0+ui`。**基线同源**：`db_ops_studio` 没有 §6.18/§6.19 这两批，回补要连 `Insert`/`insertText()` 那道"Text 留缩写、Insert 存正文"的分叉与 `refreshCompletion` 每帧抄切片头的写法一起搬，**回补需另行授权**。



### 6.20 用户路线十三项的逐条取证与落地顺序（2026-09-26，**取证已完成、六条待拍全部按建议档拍定**）

**缘起**：用户交来一份 P0/P1/P2 十三项路线（SQL 查询为主）＋ 推荐顺序，另附一份对象模型八条简报（并入 §6.21）。
按「先取证再改业务逻辑」，我先做四路只读核查，把每条**前提**对到代码上，而不是先接受清单。
判定结果按上表的"判定"列可数：**八条成立**（1、2、3、5、6、8、9、10），**三条部分成立**（4、12、13 —— 地基已在，缺的不是"没做"而是"只覆盖一半"或"做歪了"），**两条的前提与代码不符**（7 点名的"导出没流式"里 CSV 今天就是流式的；11 点名的"没有格式化器/没有方言引号处理"其实两件都有）。另有两处"缺"实际是**已加载只是树上读不出来**（PG 的物化视图与分区表），一处"缺"实际是**已经有了**（多结果集的「N/M」文案）。
**引用口径**：本节与 §6.21 指回本文档时一律用节号（如 6.12.3、§10.2），不用绝对行号——同一份文件一直在长，行号必漂；指代码仍用 `path:line`。

| # | 项 | 判定 | 关键证据 | 剩余工作 |
|---|---|---|---|---|
| 1 | 事务与会话模式 | **成立**（2026-09-27 整项已落地，随 `1.17.0+ui` 出产物） | `executeQuery` 每次 `sql.Open` → `Conn` → `defer Close()`（`sql_query/view.go:802-813`），热池只管元数据且**按 profile+DSN 键、不按页签**（`view.go:1204-1249`）；全仓 `BeginTx`/`autocommit`/`IMPLICIT_TRANSACTIONS` 零命中<br>**2026-09-27 订正：这一项的「会话连接」那一半已落地**（第二批②）——每个页签独占一条 `*sql.Conn`（`sql_query/session.go` 新文件，467 行），身份判据四项＋DSN 摘要（**存摘要不存明文连接串**）、空闲按档位回收（设置中心「页签保持连接」，默认 10 分钟，`0`＝不保持＝恢复本批之前的行为）、失败／取消／超时那一次收尾把会话关掉、每次保持的运行结束后先发一句**方言各自的回滚安全网**（MSSQL 带 `@@TRANCOUNT` 守卫，三家不裸发 `ROLLBACK` 报错）、工具栏右端露出服务端给的会话编号（SPID／PID／SID，读不回来就整段不画）。落地记录、**35 条新闸门与 25 处变异**见 **§6.20.8**<br>**2026-09-27 同日第三笔订正：「事务模式」那一半也落地了**（第二批③）——工具栏那一排长出「开始事务／提交／回滚」三颗，事务开在**页签**上且**不嵌套**，`BEGIN` 由**驱动本体**发（四家形各不相同：MSSQL 走 TDS `BeginXact`、PG `BEGIN READ WRITE`、MySQL `START TRANSACTION`、**Oracle 一个字节都不发**），事务开着时用户的语句发在 `*sql.Tx` 上而不是 `*sql.Conn` 上，收尾**不撤会话、不发安全网回滚、空闲回收让路**，改动只由「提交」落库；目标变更时**拒绝执行**而不是按旧路换连接。落地记录、**19 条新闸门与 11 处变异**见 **§6.20.9**。**这一项整项做完（随 `1.17.0+ui` 出产物）**，实机那一段仍欠（§10.3 同日条目） | ~~大：会话连接 + 事务模式 + 回滚~~ **整项已完成（随 `1.17.0+ui` 出产物）** |
| 2 | 查询超时与页签级取消 | **成立（且今天是 bug 不是限制）** | 运行态全在 `View` 上：`queryRunning` `:241`、`queryCancel` `:245`、`queryPage` `:246`、`queryEpoch` `:247`；`QueryPage`（`:86-116`）**没有**运行字段。守卫 `if v.queryRunning { return }`（`:679-681`，直接 `return`、连一句状态提示都没有）**静默丢弃**第二页签的执行，而工具栏那个按钮永远看着可点（`sql_toolbar.go:29` 排 `v.Execute`，全文件唯一一处 `Disabled` 写的是 `:32` 的 `CancelQuery`）⇒ 点了没反应也没提示。取消只有一份共享槽（`:707-708`）；关页签会取消当前页（`:2527-2539`）；**查询路径没有任何 deadline**（现存超时全在别处且硬编码：元数据 5s `:1785`、补全 15s `:1705`、schema 动作 20s `schema_actions.go:187/228/266`、弹窗 20s `exec_procedure.go:903`）。<br>**2026-09-26 订正：这一项的前半已落地**（状态搬进 `QueryPage.Running/Cancel/Epoch`、守卫改成按页签并给出提示、「停止」跟着当前页停用、关页签先换代再取消；另修掉一个连点「+」造同 ID 页签的真缺陷）——落地记录、10 条新闸门与 8 条负对照见 **§6.20.3**。**后半（查询超时档）仍未做**，按计划留在第二批<br>**2026-09-27 订正：后半也已落地**（第二批①）——看门狗到点**由本工具自己**把这一页从「执行中」放回来（不等驱动认账：MSSQL／PG 在预登录拨号段不认 ctx，§6.20.3 量过），取消通路仍是 `page.Cancel` 那一份、**不另建第二套真值**，「执行」与「执行计划」共用同一份 `tabRun` 簿记；设置中心新增「执行超时」六档（默认 60 秒、`0`＝不超时＝恢复本批之前的行为）。落地记录、**18 条新闸门与 19 处负对照**见 **§6.20.7** | ~~中：只剩超时档~~ **整项已完成（随 `1.17.0+ui` 出产物）** |
| 3 | 错误定位增强 | **成立，但贵的不是解析** | 失败只有 `setStatus("查询失败: " + err.Error())`（`view.go:735-738`），页脚 `MaxLines=1`（`:5571-5587`）。语句序号与影响行数**已经算出来了却在失败分支被丢掉**（`execution, summary, err :=` 绑在 `view.go:723`，聚合结果 `executionSummary{Statements,DML,RowsAffected,ResultSets}` 在 `script_exec.go:415-420`，成功文案由 `executionStatusText`/`executionStatusTextForResults` 一处产出（`view.go:873/:877`，多结果集那三条措辞在 `:892/:906/:912`）；失败分支 `view.go:735-738` 直接 return，这些一个字都没进状态栏）；`errors.As`/`.Number`/`SQLSTATE` 全仓零命中。**真正的结构成本**：切分器返回的是纯 `[]string`、没有偏移（`script_exec.go:83/110/129-135`），所以「第几行第几列」现在**在数学上不可求**<br>**2026-09-27 订正：便宜那一半已落地**（第二批④）——失败分支不再 `return err`，改成回传一个**载体** `statementFailure`（`sql_query/exec_error.go:25`）：语句序号、总条数、失败前已执行几条、断在哪句的一行摘要、数据库自己的错误编号、这一刻事务开着没有。状态栏那一行由 `executionFailureText`（`:100`）一处产出，**单条语句那种最常见的情形逐字节没变**。编号只给 MSSQL／PG 补（四家驱动的 `Error()` 文本各自读过，见 `:48-66` 那张对照表：前两家文本里没有号、后两家已经有）⇒ 按两个访问器接口取，不引驱动包、不写方言分支。**贵的另一半（行列号）仍未做**，它要的是切分器连偏移量一起交回来。落地记录、**11 条新闸门（含 17 个子用例）与 12 处变异**见 **§6.20.10**<br>**2026-09-28 订正：贵的另一半也落地了**（第三批①）——切分器多交回一个起点（`splitSQLStatementSpansForProfile` → `statementSpan`，`script_exec.go:212-228`），点击那一刻在 UI 线程上拍下「文本＋起点＋编辑器全文」三样（`sqlScript`，`:50-58`），行号就按**用户正看着的那一栏**同一把尺数出来。口径两条：批分隔符（`GO`／`/`／`DELIMITER`）会吃掉整行字节，所以只记起点、不按长度回推；行与列各自"是默认值就不说"，第 1 行不报行、第 1 列不报列，**单条语句那一档仍逐字节不变**。取计划那条拒绝文案本批只报序号不报行号（它整段拒、没有"哪一句"）。落地记录、**7 条新闸门函数（含 20 个子用例）与 12 处变异**见 **§6.20.11** | ~~小：序号/错误码/已执行数~~ **已落地（§6.20.10）** ＋ ~~行列号那一半仍未做~~ **也已落地（§6.20.11，随 `1.18.0+ui` 出产物）**；**#3 整项完成** |
| 4 | 真实库集成测试矩阵 | **部分成立** | live 测试只住在一个包 `internal/modules/sql_query`，闸门 `liveDialectEnabled`（`exec_procedure_live_test.go:30`），四家都有腿（MSSQL `:308`、MySQL `:398`、Oracle `:431`、TLS `mssql_ssl_live_test.go:54`、PG `postgres_live_test.go:25/:295`）。**但覆盖的是过程 OUT 回读 / TLS / 作用域 / 目录形状**，没有超时、取消、事务、中文对象名、超大结果集 | 取凭据才能跑：只有用户能验（见待拍 ④） |
| 5 | 执行计划（文本版） | **成立，且比路线说的便宜一半** | `EXPLAIN` **今天已经是白名单里的查询类语句**（`script_exec.go:627`），MySQL/PG 手打 `EXPLAIN …` 已能出结果集；`DBMS_XPLAN.DISPLAY_CURSOR(…, 'ALLSTATS LAST +PEEKED_BINDS')` **已经在 Oracle 跟踪里跑着**（`oracle_profiler/engine.go:737`）。真缺的是 MSSQL 的 `SET SHOWPLAN_TEXT` 与"一键取计划"的入口<br>**2026-09-27 订正：这一项已落地**（第一批④收尾）——「执行计划」那颗按钮接上了，MySQL/PG 走不带 `ANALYZE` 的 `EXPLAIN`、MSSQL 走会话级 `SET SHOWPLAN_TEXT ON/OFF`，**Oracle 那一档明确拒绝并说明理由**（`EXPLAIN PLAN FOR` 要往 `plan_table` 写行，收尾就得 `DELETE`，与待拍 ⑥ 撞）。计划结果照样进 `applyResults`，所以 §6.20.5 那套导航对计划窗口免费成立。落地记录、9 条闸门（含 11 个子用例）与 7 条负对照见 **§6.20.6** | ~~小：接入口 + 复用现成 SQL~~ **已完成（随 `1.17.0+ui` 出产物）** |
| 6 | 参数化查询 | **成立** | 编辑器把脚本文本原样发出、**不带 args**（`:835`）。`{{var}}` 那套只属于 API 调试器（`api_client/variables.go:8/12/28`，纯字符串替换）；过程弹窗的 IN 值也走 `execProcLiteral` 文本拼接（`exec_procedure.go:122`）。**所以现有两条路都不构成对注入顾虑的回答**，别标成"已覆盖"<br>**2026-09-28 订正（第三批④已落地，见 §6.20.14）**：那句"两条路都不构成回答"如今有了第三条路。取证的落点是**这条路不是没有，是从来没接上**：全副本只有一颗派发点把语句交给驱动（`view.go:1199` → `script_exec.go:824`），而 `sessionExecer`（`session.go:113-116`）的签名里一直留着 `args ...interface{}` 那一格，本包那颗执行函数从不填。形态是**点击那一刻在 UI 线程认出占位符 → 弹窗逐格取值 → 语句文本逐字节照原样发出、值按语句各带一份走驱动绑定**（四家记号互不通用，逐条读驱动本体抄成 `query_params.go:19-45` 那张表）。三条易错口径：① **参数化 ≠ 文本插值**（§6.20.13 那一笔修的正是"把值拼进文本"的后果）；② PG 的 `$n` **按下标绑值**、lib/pq 从不读名字 ⇒ 重复的 `$1` 是同一格、不同编号按升序下发；③ MSSQL 的 `@x` 与 T-SQL 局部变量同形 ⇒ 脚本顶层有 `DECLARE` 就整条不认（这是本项唯一的反向风险）。另有一条产品口径：**值只活在页签内存里、一次都不落盘**（§6.17 那条路上 `settings.json` 是明文，而这里填的是病历号、住院号与日期区间）。三层闸门 37 道函数／81 个一级子用例、变异 19 颗（其中一颗一颗都不红、而按口径它就不该红，理由写在 §6.20.14 那张表的下一段）；实机五项见 §10.3 第 ⑰ 组，**其中 Oracle 那一条能直接推翻本批自己的一条口径**（驱动重扫原文 vs 我们的遮罩），所以这一项**不写成"四家已验证"** | ~~大：参数面板 + 驱动绑定 + 切分器识别占位符~~ **整项已落地（§6.20.14，随 `1.18.0+ui` 出产物）** |
| 7 | 大结果集导出优化 | **部分与代码不符** | **CSV 今天就是流式的**（`view.go:2648-2674` 直接 `csv.NewWriter(*os.File)` 逐行写）。内存版只有 XLS（整份 `strings.Builder`，`:2681-2700`）与 XLSX（`excelize` 整本工作簿，`:2631-2646`）；进度只有布尔忙（`exportRunning` `:2549-2575`）；只导当前格（`:2553`）；**行数/体积预估的数据早就现成**（`ResultRows`/`ResultBytes` `:1001-1023`）；没有保存框，硬编码 `~/Downloads`（`:2566-2572`，全仓无 `SaveDialog` 组件）。**更要紧**：峰值出现在**查询读取时**（3.19 末段「削峰还剩两刀未授权」记的那份 78MB 双写），只把导出改流式**不降峰值**，还会破坏已定口径「导出内容＝屏幕内容」（3.19「三处限制写在脸上」的 ① 条、6.10 第 6 小节待拍表的 ③ 行）<br>**2026-09-28 订正（这一格的"先拍口径再动"已过期）**：口径**已于 09-26 拍定**（待拍 ③ 取建议档：**不让位**，仍"导出＝屏幕内容"，流式只做在 XLS/XLSX 的**编码**上、不改"导什么"，另补**保存框**）⇒ 剩下的活是那三件：XLSX 流式写出（今天 `excelize.NewFile()` 整本驻留）、XLS 流式写出（今天整份 `strings.Builder`）、保存框（今天硬编码 `~/Downloads`，行号已漂到 `view.go:3111`，全仓无 `SaveDialog`）。**削峰那两刀**（峰值出现在**查询读取期**而不是导出期）仍记在 3.19 末段「未授权」，未动 | ~~先拍口径再动~~ **口径已拍定（09-26 待拍 ③）**；~~编码流式化~~ **已落地（§6.20.15，随 `1.19.0+ui` 出产物）**；~~保存框与进度~~ **已落地（§6.20.16，2026-09-28，未发版）**——保存框走辅助进程弹原生「另存为」、页脚逐行报百分比；**只差"写出阶段可取消"**⇒ **已落地（§6.20.20，2026-09-29，未发版）**：写出在飞时那颗「导出」整颗换成「取消导出」，三条写出函数各带三层 ctx 检查点，落盘走同目录临时件＋成功才改名 ⇒ **#7 的四格到此全清**（流式／保存框／进度／取消）；同批把 §6.22.5 ① 归给这一格的「半份文件」一起解决；削峰两刀仍「未授权」 |
| 8 | 对象树完善 | **成立，但两处命名问题** | 四家都只给四档分类（`categoryNodes` `view.go:2005-2023`），`SchemaKind` 五个值（`schema_tree.go:11-17`），索引/约束/触发器/序列**一家都没有**（唯一沾索引的 SQL 在 MSSQL DDL 生成器内部 `schema_actions.go:906-933`）。**但 PG 物化视图与分区表其实已经加载了**（`postgres.go:139-141` relkind `'m'`/`'p'`），只是并进「视图」/当普通表显示、看不出来；Oracle 的 MV 才是真缺（`ALL_VIEWS` `:2114` 不含 MV）。详见 §6.21 | 见 §6.21 分期 |
| 9 | PG 过程/函数 V2 | **成立** | 弹窗与参数网格已就绪、方向支持 IN/OUT/IN OUT（`exec_procedure.go:45-68`），但 `execProcedureSupportedDialect` 只列三家（`:282-286`），`script()`/`readProcedureParameters`/`runProcedureCall` 全无 PG 分支（`:266-280`、`:489-500`、`:701-724`）。地基现成：`SchemaNode.ObjectID/RoutineSignature/RoutineKind`（`schema_tree.go:41-45`）+ `loadPostgresRoutines` 已保 oid 与签名（`postgres.go:182-192`）<br>**2026-09-28 订正：这一项已落地**（§6.20.18，**未发版**）——过程弹窗接了 PG 这第四种 OUT 形态（`CALL` 的返回行就是 OUT 表、OUT 位写 `NULL::类型`、目录走 `pg_proc` 三数组按下标取）；函数仍不进弹窗（`SchemaFunction` 没有执行入口，见 §6.20.18「三处不能照搬」第 3 条） | ~~中：6.12.3 已把它单列为 V2 档~~ **已完成（§6.20.18，2026-09-28，未发版）**；实机见 §10.3 第 ㉕ 组 |
| 10 | 历史 / 收藏 / 片段 | **成立** | `internal/db/history.go` 的 `OpenHistoryStore:38`/`Insert:76`/`Query:89`/`Close:117` **除本文件外零引用**（第二节技术栈表「历史存储」那一行已写「有库无接线」、6.17.4 那句「`history.db` 从不写入」已写「无调用者」）。SQL 侧**没有任何**收藏/片段（收藏只有 HTTP 那份 `api_client/favorites.go`）；§6.19 是"方案待拍板未动代码" | ~~§6.19 已把片段那半设计好了，照它做~~ **片段那半已落地**（§6.19.7，随 `1.17.0+ui` 出产物）：`snippets.go`／`snippet_dialog.go` 已在树里；**查询历史仍零接线**（2026-09-28 grep：`OpenHistoryStore` 除 `internal/db/history.go` 外零命中），SQL 侧**收藏**也没有 ⇒ 剩下的活＝**查询历史接线** ＋（要不要做）SQL 侧收藏<br>**2026-09-28 订正：查询历史已接线**（§6.20.19，**未发版**）——执行完一条脚本落一行（**落的是编辑器原文，参数值不落盘**）、工具栏第 6 颗开弹窗（列表／点一行开新页签／两段式清空）、`Shutdown` 关库；`internal/db/history.go` 与本文档第二节技术栈表那句「有库无接线」同时改成真话。**SQL 侧收藏仍未做**；~~查询历史接线~~ **已落地（§6.20.19，2026-09-28，未发版）**；SQL 侧收藏仍未做（另一笔） |
| 11 | 方言感知补全/格式化/高亮 | **部分与代码不符** | 格式化器**已有**（`internal/textformat/format.go:229 FormatSQL`，接在 `view.go:1146`、按钮 `:389`），高亮**已有**（`sql_highlight.go`），**四家引号标识符 helper 也已各自存在**（`schema_actions.go:1015` `[]`、`:754` Oracle、`:758` 反引号、`postgres.go:14`），切分器也认全四种引号（`script_exec.go:119-280`）。真缺只有两条：候选词是两份**全局数组**（`autocomplete.go:111/119` 被 `:624`、`:656-657` 无条件吃），以及 `FormatSQL(input string)` 没有方言入参。**坑**：引号 helper 在 `sql_query` 不在 `internal/db`（那包里只有 `history.go`），写"复用 internal/db 的引号 helper"会编不过<br>**2026-09-26 订正：这一项已落地**——补全两张表与 `FormatSQL` 的方言入参都改完了，格式化与候选都按**当前页签资产的引擎**取词，见 **§6.20.4**。**唯一没做的是高亮那一档**：`sql_highlight.go:70 hlKeywords` 仍是全局并集，代价不在词表而在 per-View 的 token 缓存键（`view.go:154-156`），按 §6.20.1 留给下一批<br>**2026-09-28 订正：高亮那一档也落地了**（§6.20.17）——词表拆 base＋各家 extra（generic 仍是并集、且由 base＋extra 算出来），**缓存键补上方言那一格**（`View.hlDialect`，只按文本做键时"两页同文本不同引擎"会沿用上一家的词表）；顺带记账：旧的覆盖层着色链路（`paintSyntaxHighlights` 一族）已无生产调用者 | 小：两张表与签名 **已完成**；~~只剩高亮一档~~ **高亮也已完成（§6.20.17，2026-09-28，未发版）** |
| 12 | 对象树搜索限流 | **部分成立** | 已有：UI 线程快照 + 后台只碰私有数据（`:1475/:1520/:1581`）、过期结果丢弃（`:1549/:1562`）、只挑"可加载且未加载"的分支（`:1527/:1570`）。**没有**：时间防抖（唯一闸门是 `query == v.schemaSearchLast`，每个按键都发）、**在飞请求取消**（被取代的协程仍把所有元数据查询跑完，只在落盘时扔结果；`:1528` 拿的是 `lifecycleContext()` 不是每次搜索的 cancel）、范围选择、服务端名字搜索（匹配是客户端 `strings.Contains`，`schema_filter.go:41`；`postgres.go:115` 那个 `LIKE` 是系统 schema 过滤不是对象搜索）。**真正的代价是"为了本地匹配去整棵整棵加载分支"，所以防抖与取消必须同批做**，只做取消会把"只搜已加载"这句承诺做歪<br>**2026-09-28 订正（第三批②已落地，见 §6.20.12）**：这一行的取证**漏了一条更坏的**——`query == v.schemaSearchLast` 不只是"没有防抖"，它同时被当作**回投处的取代判据**，于是 A→B→A 这种最普通的改字动作会让**第一条已被取代的协程**重新通过判据：旧结果照样写进树，还把转圈提前清成"搜完了"。本批按单调序号修掉（与 `page.Epoch` 同一形状），并按同一行说的形状给每次搜索建子 ctx 且**存下 cancel**（原路径上没有任何一处存过 cancel，那颗 5 秒 deadline 是每个节点一份，管不到"这次搜索已作废"）。防抖与取消**同批**落，缺一不成立<br>**2026-09-28 订正（这一格的"剩余工作"当时漏了更新，读起来像整项没做——#12 因此被第二次点名）**：限流那一半（防抖＋在途取消＋把取代判据从值相等换成单调序号）**已落地**（见 §6.20.12，随 `1.18.0+ui` 出产物）；该节口径 5 明确**不加**服务端对象名搜索、**不加**范围选择器（理由：本包每一个元数据加载器的签名只接受 ctx＋库＋节点，加服务端搜索等于给四家方言各写一条新查询），所以这一格剩下的那一块指的是那三件，它归 **§6.21 第四期**（连同「加载更多」），**不属于本项已落地的范围** | ~~中：搜索限流~~ **防抖＋取消两半已落地（§6.20.12，随 `1.18.0+ui` 出产物）**；剩下的范围选择器／服务端名字搜索／加载更多＝§6.21 第四期，另立项。**2026-09-28 再订正：三件里的「加载更多」已落地**（§6.21.22，未发版：分类文件夹单页 200 ＋ 末尾一行虚拟行追加下一页）、**「服务端名字搜索」也已落地**（§6.21.23：四家 `LIKE`/`ILIKE` 下推、命中上限 500 按总数裁、清空搜索退回命中子集），**三件全部落地**（加载更多 §6.21.22／服务端名字搜索 §6.21.23／范围选择器 §6.21.25，均未发版） |
| 13 | 多结果集直接导航 | **部分成立** | 「当前/总数」**已经有了**：`结果集 N/M (x 行)` 页签文案（`view.go` 的 `resultTabLabel:1073-1090`）、成功文案里也带「N 个结果集」（`executionStatusText`/`ForResults` `:873/:877`，三条措辞 `:892/:906/:912`）、按下标寻址（`setActiveResultSet:1047`、`nextResultSet:1063-1069` 带环绕，<2 时禁用 `:5630`）。缺：下拉列表、**"上一个"**、快捷键、每格的来源语句名（`queryResultView` 只有 Result/Grid/Rows/Bytes `:118-123`）、逐格导出（导出只序列化当前格 `:2549-2560`）<br>**2026-09-27 订正：这一项已落地**——四件缺全接上了（下拉、`ResultPrev`、`Alt+←/→`、`ResultSet.Statement/StatementText`），导出的**口径没动**（仍"导出＝屏幕内容"，待拍 ③），只补了 `_setN` 命名与「已导出（结果集 2/2）」的播报。落地记录、14 条新闸门与 5 条负对照见 **§6.20.5**；顺带修掉一个不在路线里的真缺陷（点已展开的下拉主框关不掉，根因是页级收起区与组件收起区重复） | ~~小—中~~ **已完成（随 `1.17.0+ui` 出产物）** |
| — | 文档里 EXEC/CALL/GO 与多结果集「未修复」的过期说法 | **用户判断正确，本笔已订正** | 五处：6.3.6 的 D3 行、D4 行，同节末段「没有做的两件事」，6.12.5 那条「`script_exec.go` 从来没有批分隔符概念」，§10.2 的 ① ②。已按仓库"不抹历史、只加日期订正"的写法逐条钉上现状与证据行；§10.2 那笔欠账从四笔收窄成**两笔**（③ 导出保存框、④ `history.go` 与 `executor.go` 死代码） | 已完成（**只改文档，未动代码**） |

**顺带查实的一条**：`executor.go:33-88` 那整套 `QueryTab`（每页签一份 `*sql.Conn`、带 `Open`/`Cancel`/`Close`）**是零调用者的死代码**，且 6.3 表下那条「2026-09-24 订正」注已明令不得把它当行为来描述。做第 1、2 项时它是**最容易顺手拿去当地基的东西**——要用就必须同时接上真路径并补闸门，否则等于把未验代码接成承重墙。
**#1 落地时按这句话办了**：会话连接是新建的 `sql_query/session.go`，`executor.go` 那套 `QueryTab` **一个字都没接**，当时仍是零调用者的死代码（在 #137 review 台账上待撤）。
**2026-09-27 追记**：那句"最容易顺手拿去当地基的东西"的警告生效了三轮之后，它已按 #163 从树里删除，见 §6.24。上面这条结论（不许拿它描述行为）在删除之前一直成立、也不必回改。

#### 6.20.1 建议顺序（与用户给的顺序有三处不同）

用户的顺序是「超时+页签状态+错误定位 → 事务与会话 → 参数化 → 流式导出 → 执行计划 → 对象树与 PG V2 → 历史与方言补全」。
我建议调三处，理由都是**依赖方向和风险面**：

1. **第一批（修 bug 与小刀，一次 PATCH/MINOR）**：#2 的**页签级执行状态**（今天那条静默丢弃是用户可感知的 bug，不是 enhancement）＋ #13 导航补齐 ＋ #11 方言轴 ＋ #5 执行计划。
   理由：#2 的"状态搬家"同时是 #1 会话模型的**前置**（会话连接必然按页签存），先做它能把 #1 的风险摊薄；#11/#5 是小面且都不碰执行分派。
   **进度（2026-09-26）**：①页签级执行状态 **已落地**（§6.20.3）；③#11 方言轴的**两条真缺已落地**（§6.20.4；高亮词表那一档明确留给下一批）；
   ②#13 导航、④#5 执行计划 **未动**。实际动手顺序与这里列的不完全一致——③排在②之前，因为它不碰执行分派、风险最小，
   而 #13 的逐格导出要等新结果集导航的形状定下来才好接。
   **进度（2026-09-27）**：②#13 导航 **已落地**（§6.20.5，含"导出＝屏幕内容"口径不变下的命名与播报）。第一批只剩 ④#5 执行计划。
   **进度（2026-09-27，同日第二笔）**：④#5 执行计划 **已落地**（§6.20.6）⇒ **第一批四条全部完成**（①§6.20.3、②§6.20.5、③§6.20.4、④§6.20.6），
   仍未发版、版本号停在 `1.16.0+ui`。第一批里被明确推到后面的只剩 §6.20.4 末段那条**高亮词表的方言轴**（它挂在 #11 的"唯一没做的一档"上，不在第一批的四件里）。
   下一批按 §6.20.1 第 2 条走：#1 事务与会话 ＋ #2 的超时（**必须落在自己的等待上**，理由见 §6.20.3 那段驱动实测差异）＋ #3 的便宜那一半。
2. **第二批（一次 MINOR，一个连贯的"会话"故事）**：#1 事务与会话模式 ＋ #2 的查询超时 ＋ #3 的**便宜那一半**（语句序号 / 数据库错误码 / 已执行数与影响行数）。
   理由：#3 这一半的判据与 #1 的回滚语义是同一件事的两面（"第 3 条失败，前 2 条是否还在事务里"），拆开做必然返工。超时**必须复用既有 `queryCancel` 通路**，否则"取消"与"超时"两套真值。
   **进度（2026-09-27）**：第二批① **#2 的查询超时已落地**（§6.20.7，未发版）。那条硬约束是按字面落实的——看门狗到点调的就是
   `page.Cancel` 那个闭包本身，没有第二条取消通路；簿记结构体 `tabRun` 同时被「执行」与「执行计划」共用（§6.20.6 那笔提前打的桩在这里收）。
   第二批剩 **#1 事务与会话模式**（待拍 ② 的形态已定：每页签独占一条物理连接 ＋ 默认 10 分钟空闲回收 ＋ 页签显示 SPID/PID）
   ＋ **#3 的便宜那一半**。
   **进度（2026-09-27，同日第四笔）**：第二批② **#1 的「会话连接」那一半已落地**（§6.20.8，未发版）——待拍 ② 定的三件
   （独占一条物理连接／10 分钟空闲回收／页签显示 SPID·PID·SID）全部照口径实现，另把「未提交的残余事务」折成每次
   保持运行结束后的一句**方言各自**的回滚安全网。**#1 剩下的只有「事务模式」那一档**（要新工具栏动作按钮，排布只有真机判得），
   它因此与 **#3 的便宜那一半** 一起构成第二批的收尾。
   **进度（2026-09-27，同日第五笔）**：第二批③ **#1 的「事务模式」已落地**（§6.20.9，随 `1.17.0+ui` 出产物）——三颗动作按钮、事务开在页签上、
   `BEGIN` 交给驱动本体、执行改走 `*sql.Tx`、收尾与回收给未提交让路、目标变更时拒绝而不换连接。**至此 #1 整项完成**，
   第二批只剩 **#3 的便宜那一半**（语句序号／数据库错误码／已执行数）与 **#11 挂着的高亮词表方言轴**。
   第二批三小批（§6.20.7／§6.20.8／§6.20.9）**已全部随 `1.17.0+ui` 出产物**（2026-09-27 同日第六笔；那一档当时未落笔，补记见第九节），
   上面各行「进度（2026-09-27，同日第二／四笔）」与「进度（2026-09-27）」里写的「仍未发版」是各笔当时的状态，不是现在（本文档指回自己一律用节号，见 §6.20 引用口径）。
   **进度（2026-09-27，同日第七笔）**：第二批④ **#3 的便宜那一半已落地**（§6.20.10，**未发版**——`1.17.0+ui` 已经出过产物，
   这一笔落在它后面，下一档交付才是 `1.18.0+ui`）。至此**第二批四小批全部落地**，第二批剩下的只有 #11 挂着的
   **高亮词表方言轴**（那一格按 §6.20.4 的理由牵动编辑器像素面，与 §6.20.1 第 3 条那三件一样排在第三批之后）。
3. **第三批（结构战役，单独一轮）**：#3 的**贵那一半**（切分器带偏移 ⇒ 行列号）＋ #6 参数化查询 ＋ #12 搜索限流。
   理由：#3 与 #6 都要动切分器输出类型，同批只回归一次；#12 自成一体但同期做能共用"取消"这套机制。
   **进度（2026-09-28）**：第三批① **#3 的贵那一半已落地**（§6.20.11，未发版）。这里那句"#3 与 #6 都要动切分器
   输出类型，同批只回归一次"**没有兑现，而且不需要**：落地时切分器的输出类型是**加**出来的
   （`statementSpan` 是新落点，三个旧入口的签名与返回类型一个字没改，十处既有调用方照旧），
   #6 要动的只是"识别占位符"那一档，与偏移量不在同一处。**第三批剩下的只有 #6 与 #12。**
   **进度（2026-09-28，同日第二笔）**：**#12 已落地**（§6.20.12，未发版），并把顺序**又调了一次**——#12 提到 #6 前面，
   理由三条写在 §6.20.12 末段（① 取证回来看清 #12 含一条**真缺陷**，缺陷优先于能力；② #12 的闸门全部离线可闭合，
   而 #6 的诚实验收要真连接，§10.3 的实机未验已积到第 ⑮ 组；③ #12 落点集中，先落能让后面每一批少一层在途干扰）。
   同批另立一条：#6 取证顺带在 MySQL 那一档发现**值转义的真洞**（§6.20.13，未落地），它是缺陷不是能力 ⇒ 抢在 #6 之前单独落。
   **进度（2026-09-28，同日第三笔）**：**§6.20.13 已落地**（第三批③，未发版），口径是"执行路径按自己那条会话的
   `@@sql_mode` 分档、文本路径维持默认档"——理由与它和切分器那套默认档假设的关系见 §6.20.13。
   同批把闸门族（10 条函数／65 个子用例＋一张表加 4 行）、变异 7 处、§10.3 实机第 ⑯ 组与**待拍 ⑦**（切分器要不要有
   第二套档位假设）一起立齐 ⇒ 这一笔**离线侧已闭合，只剩真机四项**。
   **第三批现在剩下的只有 #6 参数化查询。**
   **进度（2026-09-28，同日第四笔）**：**#6 已落地**（第三批④，落地记录见 **§6.20.14**，未发版）⇒ **第三批四条全部落地**
   （§6.20.11 行列号、§6.20.12 搜索限流、§6.20.13 值转义洞、§6.20.14 参数化），下一档交付是 `1.18.0+ui`。
   这一笔把路线里那句"参数化查询"落成了两样东西：一张**方言记号表**（四家互不通用、逐条读驱动本体抄回来，
   见 `query_params.go:19-45`）与一档**隐私口径**（值只活在页签内存里，一次都不落盘）。它同时留下 §10.3 第 ⑰ 组五项，
   其中 Oracle 那一条**能直接推翻本批自己写的"遮罩与驱动同假设"那一句** ⇒ 真机带回答案之前，那一档不写成已验。
   **进度（2026-09-28，第六笔＝发版）**：上面各笔「进度（…）」里写的「未发版」「下一档交付才是 `1.18.0+ui`」是**各笔当时的记录**，
   不是现在的状态——`1.18.0+ui` 已于同日出产物（第六份产物，见第九节），一次带走 **§6.20.10／§6.20.11／§6.20.12／§6.20.13／§6.20.14
   五笔**（`1.17.0+ui` 那一档带的是 §6.18／§6.19／§6.20.3～§6.20.9）。各节标题与 §10.3 对应条目已同步改准，本节不逐行回改历史措辞。
   **2026-09-28 再订正**：`1.19.0+ui`（第七份产物）也已出产物，把 **§6.20.15 与 §6.21 一期的四条切片**带走了
   ⇒ 上面那些「未发版」同样全部作废；到这一档为止，**§6.20 第二批四小批、第三批四条、#7 的编码那一半、§6.21 一期四家**都已出门。
   **进度（2026-09-28，第九笔）**：**#7 的保存框与进度也已落地**（落地记录见 **§6.20.16**，**未发版**：`1.19.0+ui` 已出过产物，
   本批落在它之后，下一档交付才是 `1.20.0+ui`）。#7 那一行至此**只剩"写出阶段可取消"**（本批只做到保存框阶段可取消）
   与那两刀仍未授权的削峰；实机项见 §10.3 第 ㉓ 组。
   **进度（2026-09-28，第十笔）**：**#11 的高亮方言轴也已落地**（落地记录见 **§6.20.17**，同样**未发版**）⇒
   **§6.20 表第 11 行整行兑现**（补全／格式化／高亮三件都按引擎取词）；实机三项见 §10.3 第 ㉔ 组。
   **进度（2026-09-28，第十一笔）**：**#9 PG 过程弹窗也已落地**（落地记录见 **§6.20.18**，**未发版**）⇒
   §6.20 表第 9 行兑现（**过程**那一半；函数不进本档）；实机四项见 §10.3 第 ㉕ 组，**要一条真 PG 连接**。
   **进度（2026-09-28，第十二笔）**：**#10 查询历史接线也已落地**（落地记录见 **§6.20.19**，**未发版**）⇒
   `history.db` 不再是死代码（§6.15 那张表里那一行已删）；SQL 侧**收藏**仍未做；实机四项见 §10.3 第 ㉖ 组。
   **进度（2026-09-28，第十三笔＝§6.21 二期 A 档＋三期＋二期能力表）**：按 §6.21.18 ⑥ 的排期连走三刀，
   落地记录分别在 **§6.21.19**（PG 类型徽标：`'m'/'p'/'f'` 三类已在树上但读不出来的对象标出来）、
   **§6.21.20**（PG 重命名四类 ＋ 建表脚本，含 `serial` 还原与约束索引不重复）、**§6.21.21**（服务端版本探测 ＋
   `capabilityFor` 一张表，PG 例程装载器按它分档是这一笔的真实接线）。三笔各自的实机项见 §10.3 第 ㉗／㉘／㉙ 组。
   **进度（2026-09-28，第十四笔）**：**四期的「加载更多」也落地了**（§6.21.22，未发版）——四个分类文件夹按
   单页 200 分页、末尾一行虚拟行追加下一页，`capLoadMore` 至此有了第一个消费者；**这一笔的三种缺陷全是被
   自己的闸门抓出来的**（旧行不消失／点击死路／永远只有第一页），其中"两套路径口径"那条对后来任何"按路径回查
   节点"的活都是提醒。实机四项见 §10.3 第 ㉚ 组。
   **进度（2026-09-28，第十五笔）**：**四期第二件「服务端名字搜索」落地**（§6.21.23，未发版）——按名字匹配下推到
   服务端（PG `ILIKE`／其余三家 `LOWER() LIKE LOWER()`、`ESCAPE '!'`、通配符按字面量），命中上限 500 在合并处按
   **总数**再裁一次，客户端那层 `Contains` 对命中行不再叠一遍；清空/换词时把"只含命中行"的分类退回未加载
   （`SearchFilled`）。实机四项见 §10.3 第 ㉛ 组。
   **进度（2026-09-28，第十六笔）**：**四期第三件（范围选择器）的方案已出**（**§6.21.24**，只出方案未动代码）——
   按取证重写了前提（今天的搜索本就跨全部连接 × 全部库，第三件是**收窄**），给了作用域谓词进递归的最小改法、
   两处顺手修（分页 × 搜索漏搜、`Expanded` 未复位）与八条待拍。
   **进度（2026-09-28，第十八笔）**：**设置项「对象树每次加载」落地**（用户点名；方案 §6.25／落地记录 **§6.25.1**，**未发版**）——
   分页那一刀的常量换成档位，**默认「全部」**（用户口径：默认查全部），可选 200/500/1000/5000；改档时把「只装了一页」的
   分类退回未加载（新口径）。这一件在 `1.20.0+ui` 之后落地 ⇒ 下一档交付是 `1.21.0+ui`。实机三项见 §10.3 第 ㉝ 组。
   **进度（2026-09-28，第十九笔）**：**§6.21 二期 B 档第一批（触发器＋序列）落地**（落地记录 **§6.21.26**，**未发版**）——四个分类扩到六个，
   四家各按自己的口径分流（MSSQL 只列表触发器／Oracle 非表触发器标徽标／PG 排内部触发器／**MySQL 不画序列目录**）。
   这一批与上一笔（对象树每次加载）都落在 `1.20.0+ui` 之后 ⇒ 下一档交付仍是 `1.21.0+ui`。实机四项见 §10.3 第 ㉞ 组。
   **进度（2026-09-28，第二十笔）**：**§6.21 二期 B 档第二批（分区）落地**（落地记录 **§6.21.27**，**未发版**）——**B 档到此收清**；
   四家统一在表下多一格「分区」（与方案的一处出入：MSSQL 不摆库级的分区方案列表，理由写在 §6.21.27），
   三条「翻成人话」的纯函数都走「翻不动就原样交回」；**PG 的叶子按表节点交出去**（子分区靠树递归）、
   能力表多一档 `capDeclarativePartitions`（PG 10 以下**一条查询都不发**）。这一批同样落在 `1.20.0+ui` 之后 ⇒
   下一档交付仍是 `1.21.0+ui`。实机四项见 §10.3 第 ㉟ 组。**教训一条**：本轮变异脚本用 `execSync` 走 `cmd.exe`
   导致八颗变异全部假绿（退出码 0 ≠ 跑过测试），改用 `execFileSync` 后八颗全红，已写进 §6.21.27。
   **进度（2026-09-28，第二十一笔）**：**§6.21 二期收尾③（单节点刷新＋补全目录闲置淘汰）落地**（落地记录 **§6.21.28**，**未发版**）——
   右键「刷新这一层」（文件夹与表节点都给，清本层后复用 `startLoadNode` 重取；**不 bump epoch／不关池／不清 loading** 三处刻意与整树刷新不同）；
   顺带作废两处「文件夹没有菜单」的硬编码前提；补全目录多了闲置淘汰（**页签指着的／在填的／没到点的三档保留**）。
   **一条日期订正**：此前几处写的「三期剩下的 PG 索引节点」其实早已随 §6.21.12／§6.21.20 落地，是沿用旧分级的过期陈述，不再记成待办。
   这一笔之后 **二期只剩 ④（七态里的错误分类）**；实机三项见 §10.3 第 ㊱ 组。
   **进度（2026-09-28，第二十二笔）**：**§6.21 二期收官④（七态里的错误分类）落地**（落地记录 **§6.21.29**，**未发版**）——**二期四件全齐**；
   `loadNodeChildrenData` 交回 `error`，新增 `driverErrorCode`（分类用取码：MSSQL/PG 走访问器、MySQL/Oracle 从驱动原文摘）与四档分类器
   （权限不足／对象不存在／连接不可用／打开失败，**Oracle 的 ORA-00942 如实写成两可**；取不到码就保持今天那句「打开失败」，不猜）；
   另外把网络与超时（`*net.OpError`／到点的 ctx）先判成一档。**两条夹具坑写进注释**：schema 档有一半是本地合成的（不发查询）、PG 的跨库档会绕过热池现拨现关。
   实机四项见 §10.3 第 ㊲ 组。
   **进度（2026-09-28，第二十三笔）**：**§6.21 遗留只读面第一刀「触发器查看源码」（四家）落地**（落地记录 **§6.21.30**，**未发版**；上一档交付 `1.21.0+ui` 已出门，故这一笔之后的下一档是 `1.22.0+ui`）——
   四家的"错法"互不相同，所以四格各钉一处：**MSSQL 零新代码**（`OBJECT_DEFINITION` 本来就覆盖触发器，闸门钉的是"不许另开一条查询"）；**Oracle 补关键字档位**（缺它不报错，会 `GET_DDL('TABLE', …)` 读到一张同名表的结构——本批最坏的一种形状）；
   **MySQL 补语句＋补列**（`SHOW CREATE TRIGGER` 的正文列叫 `SQL Statement`，而既有兜底按位置取第 2 列＝`sql_mode`，只补语句交回的是会话变量）；**PG 按 oid 不按名**（触发器名只在表内唯一，按名会拿到另一张表的；没号就整条不发）。
   序列那一半另开一笔（§6.21.31：它交的不是"源码"而是从目录列拼出的 `CREATE SEQUENCE`）。**闸门 8 条全新＋1 处既有表跟着改／变异 8 颗全红**；
   一条自纠（菜单行高 30dp 而非 17dp，点错格的症状与"没登记命中区"逐字节相同）＋一条旧教训复发（`-run` 名单漏了新闸门自己的名字 ⇒ 变异少红一颗）都写进 §6.21.30。实机三项见 §10.3 第 ㊳ 组。
   **进度（2026-09-28，第二十四笔）**：**§6.21 遗留只读面第二刀「序列查看源码」（四家）落地**（落地记录 **§6.21.31**，**未发版**；下一档交付仍是 `1.22.0+ui`）⇒ **§6.21 的遗留只读面全清**；
   口径与触发器那一刀不同：**只有 Oracle 存原文**（`GET_DDL('SEQUENCE', …)`，新查询一句没写、只补 `schemaObjectKeyword` 的档位），MSSQL 与 PG 的目录里存的是**参数** ⇒ 交回的是从参数列拼出的 `CREATE SEQUENCE`（读不到那一格就省略子句，不替服务器编值），**MySQL 没有序列对象 ⇒ 一条 SQL 都不发**；
   新文件 `schema_sequence_source.go`（拼装器＋两家的目录查询与装载＋`serverInfoOnConn`），能力表加 `capSequenceSource`（PG 10 以下不发查询），
   版本改从**手上这条连接**读——`loadSchemaSource` 把池占成 `SetMaxOpenConns(1)`，用 `ensureServerInfo` 要第二条连接是**自己把自己锁死**。**闸门 8 条全新＋3 处既有断言随行为改／变异 12 颗全红**；
   两条教训写进 §6.21.31：**可空列的夹具要"一格有值、一格为空"，两格同形时列序扫反是恒绿的**（一颗换序变异第一版没红，就是这个原因）；**动的是共享档位、红的是别人的表**（三处旧断言本就钉着"序列没有源码"）。实机四项见 §10.3 第 ㊴ 组。
   **进度（2026-09-28，第十七笔）**：**四期第三件「范围选择器」落地**（方案 §6.21.24／落地记录 **§6.21.25**，未发版）——八条待拍动工前逐条确认、全部取建议档；
   作用域谓词进递归（收 targets ＋**下探**两处）、档位按方言裁剪、界面在筛选框同一行；顺手修掉分页 × 搜索的漏搜与 `Expanded` 未复位；
   PG 加了一轮连接缓存（同库一轮只登录一次）。**有意收窄**：第三件之后搜索只覆盖当前连接（今天那种「搜遍所有资产」的宽范围收掉了）。实机四项见 §10.3 第 ㉜ 组。
   **十三项到此还剩**：**#12 三件全部落地**（加载更多 §6.21.22／服务端名字搜索 §6.21.23／范围选择器 §6.21.25，均未发版）；
   **§6.21 二期四件全落地**（B 档两批 §6.21.26／§6.21.27 ＋ 收尾③ §6.21.28 ＋ 收官④ §6.21.29）⇒ **二期收清**；
   **「三期剩下的 PG 索引节点」经取证是过期陈述**（§6.21.28 的日期订正）；**「触发器／序列的查看源码」两条都已落地**（触发器 §6.21.30、序列 §6.21.31）⇒ **§6.21 的遗留只读面全清**；#4 真机矩阵仍只有用户能跑。
   **#7 剩下的最后一格「写出阶段可取消」也已落地**（§6.20.20，2026-09-29，**未发版**）⇒ **#7 四格全清**（流式／保存框／进度／取消），
   仍待授权的只剩 `applyResult` 双写与 `debug.SetGCPercent`。
4. **第四批**：§6.21 的对象树第一期 ＋ #9 PG 过程 V2 ＋ #10 历史/片段（§6.19 已设计好）。
   理由：#8/#9 共用身份键（`schema_tree.go:41-45` 那三个字段），先把身份定了再长节点，否则每个新节点都要重做一遍寻址。
5. **#4 真机矩阵与 #7 导出口径排在最后但**不**是最低**：#4 受凭据限制只有用户能跑；#7 卡在两个未拍的口径上（见待拍 ②③），没口径就先不要写代码。
   **2026-09-28 补**：那两个口径早在 09-26 就拍定了，本条那句"没口径就先不要写代码"的前提到此消失——#7 的**编码那一半已落地**
   （§6.20.15：XLSX 走 `StreamWriter`、XLS 走 64KB 缓冲；同夹具 A/B 实测可归因峰值 XLSX 376→71MB、XLS 319→73MB）。
   它剩下的只有**保存框**与**进度／取消**，以及那两刀里仍未授权的 `applyResult` 双写。
   **2026-09-29 订正**：这一句也过期了——保存框与逐行进度已随 §6.20.16 落地，#7 只剩**写出阶段可取消**那一格（方案在 §6.20.20）。
   **同日再订正（同一格落地之后）**：那一格也落地了（§6.20.20，2026-09-29，**未发版**）⇒ #7 到此**四格全清**，本条剩下的只有仍未授权的
   `applyResult` 双写与 `debug.SetGCPercent`（那是「削峰两刀」，不在 #7 的路线里）。
   **同日第三订正（§6.20.21，落盘阶段也能取消）**：上面那句"四格全清"当时还挂着一条未闭合——`Flush` 之后的
   zip／Sync／改名那一段停不住。现在那一段也停得住（落盘每一笔都必须先过 `exportSink` 那道 ctx 检查），
   **剩下的边界只有 `os.Rename` 那一句本身**：取消晚到那里，回执仍如实报「已导出」（口径 ③ 的同一条纪律）。
   ⇒ #7 到此**没有任何"点了不再生效"的阶段**了，本条剩下的仍只有那两刀削峰。

**与用户顺序的三处不同**：#2 拆成"先状态搬家、后超时"（搬家本身是修 bug，不该等超时）；#3 拆成两半（便宜的跟着事务走，贵的跟着切分器走）；#11 提前到第一批（它比路线说的小得多，且是 #5/#6 的文案与引号前置）。

#### 6.20.2 待拍板清单

| # | 事项 | 我的建议 |
|---|---|---|
| ① | 交付节奏：**先出一次交付构建**把已落地的 §6.15–§6.17 带出去，还是继续攒到路线做完？ | **先出**（`1.16.0+ui`）。现在源码已领先产物三批，路线又是按月的量级，攒着会让"实机未验"的账越滚越长 |
| ② | 会话模式的产品口径：每页签**独占一条物理连接**（能留临时表/`SET` 状态）要不要成为默认？独占后"闲置连接保活多久""连接数上限"怎么定 | 建议**默认独占 + 显式空闲回收（默认 10 分钟）+ 页签上显示 SPID/PID**。医疗现场一屏常开 6–10 个页签，独占最坏情况是可预期的连接数，比"每次换连接导致会话态神秘消失"更好解释。**这条要拍**，它决定 #1 的整个形态 |
| ③ | 导出口径：**「导出内容＝屏幕内容」是否让位给"能导全量"** | 建议**不让位**（保持既有已文档化口径），流式只做在 XLSX/XLS 的**编码**上（不改"导什么"只改"怎么写"），并把保存框补上。**若你要的是"导出可以超过屏幕"**，那是产品语义变更，要连带改截断提示的措辞与 §10.3 的验收判据 |
| ④ | #4 真机矩阵：需要用户提供的东西 | 需要**四类凭据 + 一个可造的脏库**（中文对象名、超大表）。我按现有 `DBOPS_LIVE_PROFILE` 约定把腿写好，跑不跑由用户；**没有凭据的子项一律记「未验」，绝不把 Skip 当通过**（`postgres_live_test.go:74` 那条软跳过我会改成显式"未验"标记） |
| ⑤ | 版本号 | 上面四批分开做则依次 `1.16.0`（含已落地三批）/ `1.17.0` / `1.18.0` / `1.19.0+ui`；同批合并则取一个号 |
| ⑥ | 危险操作（路线没提，但 §6.21 第四条会撞上） | **本路线全程不新增删除/截断/改权限类动作**。确认框要印完整限定名（`[ERP].[sales].[orders]` 而不是 `orders`）这一条从 §6.21 第一期就生效 |
| ⑦ | 切分器要不要有**第二套**档位假设（§6.20.13 口径 2 留下的欠账：特殊档服务器上"送进页签"的脚本可能被错切） | **先不动**。这一格要的是真机数据而不是判断：等 §10.3 第 ⑯ 组第 ③ 项带回"切成了几条、行列号偏多少"再拍。在没有 `NO_BACKSLASH_ESCAPES` 真实样本的现在扩切分器，等于给一条没人见过的路径加状态机分支，还要连行号栏一起改（两处必须同改，见 §6.20.11 口径 2） |
| ⑧ | 参数化的值要不要**跨重启记住**（§6.20.14 现在按"只活在页签内存里"实现） | 建议**不做**，除非现场明确要。要做得先解决一件事：`settings.json` 是明文（§6.17），而这里填的是病历号、住院号与日期区间 ⇒ 必须先落进 `app_config.enc` 那条加密通路、并且**按资产分键**（否则 A 院区的值会出现在 B 院区的候选里）。这是一项独立的事，不在 #6 的范围内，本批按"不落盘"落地并在弹窗末行写明了 |

**09-26 拍板结果**：六条**全部取建议列**，其中三条是要照着执行的硬约束，单独钉一下——
① **先出一次交付构建 `1.16.0+ui`**，只带 §6.15–§6.17 那三批已落地代码，任何新写的东西都不许挤进这一版；
② 会话模式定为**每页签独占一条物理连接 + 默认 10 分钟空闲回收 + 页签显示 SPID/PID**，#1 的形态据此展开，对象树"连接"那一层要跟着显示会话态；
③ 导出口径定为**不让位**：仍"导出＝屏幕内容"，流式只做在 XLS/XLSX 的**编码**上（不改导什么、只改怎么写），另补保存框；截断提示与 §10.3 的判据措辞因此**不动**。
④（live 矩阵腿照 `DBOPS_LIVE_PROFILE` 约定写好、无凭据一律记未验）、⑤（版本号依次 `1.16.0`→`1.19.0+ui`）、⑥（全程不新增破坏性动作，限定名确认框从第一期就生效）同取建议档。
**09-28 又立一条未拍**：⑦（切分器的第二套档位假设）来自 §6.20.13 口径 2 留下的欠账，**它要的是真机数据不是判断**，
所以本批按"记成独立欠账"落地，不动切分器。
**09-28 同日第二笔又立一条未拍**：⑧（参数化的值要不要跨重启记住）来自 §6.20.14 口径 6 的那档隐私边界。
⑦ 要的是数据，**⑧ 要的是产品语义**：现在值只在页签内存里，关掉程序就没了——现场若认为"病历号天天填同一批、
每次重填是负担"，那正确做法是落进加密通路并按资产分键，而不是把明文写进 `settings.json`。本批按"不落盘"落地。

#### 6.20.3 第一批①「页签级执行状态」落地记录（2026-09-26，**代码与闸门已落，随 `1.17.0+ui` 出产物**）

**范围就是 §6.20.1 拆出来的前半**：只做"状态搬家"，超时留给第二批（「#2 拆成"先状态搬家、后超时"（搬家本身是修 bug，不该等超时）」）。
这一笔修的是上面表里第 2 行钉的那个症状——「守卫 `if v.queryRunning { return }`…**静默丢弃**第二页签的执行，而工具栏那个按钮永远看着可点」，
即第二个页签点「执行」没反应也没提示。§6.20.1 的理由在这里兑现了：搬家后的三份状态同时是 #1 会话模型的前置。

**改了什么（生产代码，五处）**：

| 位置 | 改动 |
|---|---|
| `sql_query/view.go:117-126` | `QueryPage` 新增 `Running bool` / `Cancel context.CancelFunc` / `Epoch uint64`。`Epoch` 是**执行代际**：结果回投时对一次，对不上就丢 |
| `view.go:691-766` | `runQuery` 的守卫从全窗口一份改成 `if page.Running`，并且**说实话**：`setStatus("这个页签的查询还在执行中，可切到别的页签并行执行，或点「停止」取消")`（`:699`）⇒ 静默丢弃变成有出口的拒绝。取消函数按页签存，每次执行 `page.Epoch++` 并把该值绑进回调，回调首句 `if epoch != page.Epoch { return }` |
| `view.go:770-776` | `cancelQuery` 只掐**眼前这一页**的 `page.Cancel`；`:780/:790` 新增 `runningPageCount()` / `anyQueryRunning()` 两个派生查询，状态栏那句「N 个页签正在执行」由计数而不是布尔产出 |
| `sql_toolbar.go:31-36` | `v.CancelQuery.Disabled = page == nil \|\| !page.Running`：「停止」的亮/灰跟着**当前页签**，不再是全窗口共享一份 |
| `view.go:2572-2594` | `closePage` 关运行中的页签时先 `p.Epoch++` 再 `p.Cancel()`、清 `Cancel`/`Running`，然后才把节点摘出切片 ⇒ 迟到的回投既写不进已摘除的页签，也不会清掉别人的取消槽 |

**顺带查实并修掉的一个真缺陷（不在路线十三项里，是新闸门撞出来的）**：页签 ID 原本只由 `time.Now().UnixNano()` 构成，
同一 tick 内连点两次「+」会造出两个**同 ID** 页签，而 `switchPage`/`closePage`/`pageChips` 全部按 ID 找、第一个匹配者赢 ⇒
第二页既关不掉也切不到，页签胶囊还会互相顶掉。现由 `view.go:2359-2366` 的 `pageIDSeq atomic.Uint64` 兜一个单调剂数。
**这一条不是防御性加固**：把 `pageIDSeq.Add(1)` 摘掉（负对照 M5）七条闸门里立刻红六条，且是同一个 ID 导致的，不是排版飘了。

**为什么没接 `executor.go`**：§6.20 表下那条「顺带查实」警告的是零调用者的 `QueryTab`（每页签一份 `*sql.Conn`）。
本次只搬 UI 侧状态，**没有**拿它当地基，物理连接仍按 `executeQuery` 的老路径开；#1 真要独占会话时再决定接不接、并补闸门。

**离线怎么造出"真的在飞"的查询**：黑盒 TCP 监听（`net.Listen` 只不 `Accept`）＋ **真驱动**，不连真库、不要凭据。
驱动选 MySQL 不是随手挑的，是量出来的（同一份夹具、同一个黑洞端口，取消后多久结束）：

| 方言 | 实测 | 结论 |
|---|---|---|
| MySQL | **约 10ms** 就 `context canceled` | 取消在握手期可观测 ⇒ 用它做逐帧闸门 |
| MSSQL（go-mssqldb 1.7.2） | 5s 仍未中止 | prelogin 拨号不吃 ctx |
| PostgreSQL（lib/pq 1.10.9） | 5s 仍未中止 | 同上 |

**这条差异不是测试细节，是给 #2 后半（查询超时）和 #1 提前打的桩**：只在"驱动肯吃 ctx"的路径上写超时，
Dial 阶段的 hang 靠超时也解不了，第二批的超时档必须落在**自己的等待**上，不能假设 `ctx` 处处生效。

**闸门净增 10 条**：

- `sql_query/page_running_test.go`（新文件，7 条）：`TestSecondTabQueryRunsWhileFirstIsRunning`（并行不吞）、
  `TestSameTabSecondExecuteSaysWhy`（拒绝必须留话，锁 `:699` 那句）、`TestStopButtonReflectsCurrentTab`、
  `TestStopCancelsOnlyCurrentTab`（两页并行时点「停止」只掐眼前那页，另一页 `Running` 不变且**还能自己停**）、
  `TestCloseRunningTabDoesNotSpeakInStatusBar`、`TestShutdownCancelsEveryRunningTab`、`TestStatusTextCountsRunningTabs`。
- `ui/components/chip_busy_test.go`（新文件，3 条）：忙点回报自己的宽度（`X==12`/`Y==6`）、加忙点只变宽不变高、
  只有文案的忙胶囊不会把关闭按钮顶走。配合 `components/chip.go` 新增的 `Busy` 字段（页签胶囊的会话态指示灯，#1 显示 SPID 时要吃它）。
- `cmd/themecheck/main.go`：`busyDotStrip`（`:768-815`）竖排两颗一模一样的胶囊，上面 `Busy=true`；新增 `hexSpan`（`:817-835`）。
  深浅两板 × {点存在、点跨 x∈[625,628] 且实心像素 4–8、静止那行品牌色像素=0} ＋ 蓝绿互换的 `:dot-accent` ⇒ **6 项新像素断言**，
  themecheck 由 110 → **116 项 PASS / 0 FAIL**（图仍 21 张，新增的 `tab-busy-dot.png` 只在深色板存）。

**负对照逐条真跑红再改回绿（8 条，全部 `git`-无关地按字节改回、md5 核对）**：
M1 把守卫改回 `if v.anyQueryRunning()` → 并行与「停止」两条红；M2 删 `epoch != page.Epoch` 守卫 → 关页签那条红；
M3 `cancelQuery` 改成扫第一个有 Cancel 的页签 → 「只掐眼前这页」红；M4 工具栏改回 `!v.anyQueryRunning()` → 停用状态那条红；
M5 摘掉 `pageIDSeq.Add(1)` → 7 条红 6 条；N1 `chip.go:89` 不画忙点、N2 `:125` 忙点回报宽度记 0、N3 `:92` 换色 →
分别红在 themecheck 的存在性、宽度增量、`:dot-accent`（N3 实测红字 `[FAIL] busy-dark:dot-accent a=#3B82F6 b=#3B82F6`）。

**两处"看着对、其实恒绿"的坑，都是这次踩出来的**：

1. **切片别名**：`closePage` 用的是 `v.pages = append(v.pages[:i], v.pages[i+1:]...)`，原地前移。夹具 `newRunningHarness`
   最初直接把 `v.pages` 交出去，于是关页签之后调用方手里的 `pages[0]` 悄悄指向了另一个页签——症状是"迟到的回投改写了已关闭页签"，
   一度被误读成 M2 那道代际守卫失效。判别信号很丑也很有效：**两份"不同页签"的 `Duration` 一模一样**。现在夹具返回的是副本。
2. **`gio.Exact` 钉死宽度**：离屏量胶囊时若用 `layout.Exact`，回报宽度被约束钉住，任何"变宽了多少"的断言**读出来恒为 0**。
   v0.6.0 只有 `Exact`（没有 `Max` 常量），所以量自然尺寸要写 `gtx.Constraints = gio.Constraints{Max: image.Pt(2000, 200)}`。
   另记一条 Gio 行为：`components.Chip` 把内容**画满**传入的约束宽度（实测圆点落在 x∈[625,628]），而**回报**自然宽度
   ⇒ 跨行像素断言只能按"这一行上有几个品牌色像素、在不在那里"来写，按固定坐标点采样会假红。

**§8.3 全量实跑（2026-09-26）**：`gofmt -l` 无输出；`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿、0 失败**；
`go vet` amd64 与 386 零告警；`go run ./cmd/themecheck` **116 PASS / 0 FAIL**。

**版本号仍未动**：`internal/version/version.go` 停在 `1.16.0+ui`。按 §6.20.2 ⑤ 这一档的号是 `1.17.0+ui`，
但改号与交付构建是**同一笔**（改号 → §8.3 → 构建 → 回填第九节，且 `version.go` 与第九节必须同笔），
所以本笔只落代码与闸门，发版另行安排。**实机未验**：以上全部是离线闸门（黑盒 TCP + 真驱动），
"真库上并行两页签各自取消"没有凭据就没验，**未验就是未验**。

#### 6.20.4 第一批③「补全／格式化的方言轴」落地记录（2026-09-26，**代码与闸门已落，随 `1.17.0+ui` 出产物**）

**范围就是 §6.20 表第 11 行钉的那两条真缺**（取证时已把这一项从简报里的一大坨"方言感知"收窄成两件事）：
①候选词是两份**无条件共享的全局数组**，②`FormatSQL(input string)` 没有方言入参。
做完之后的行为差异只有一句：**在 PG 页签里把列名写成 `top`，格式化不会再把它变成 `TOP`；在 Oracle 页签里候选不再躺着 `TOP`/`LIMIT`/`ISNULL`。**

**改了什么（生产代码，五处）**：

| 位置 | 改动 |
|---|---|
| `textformat/sql_dialect.go`（新，120 行） | `SQLDialect` 五档（`:7-20`，generic 是空串）＋ `sqlWords{clause,join,keyword}` 三份集合（`:24-28`）。**分成三份是因为换行与只是大写是两件事**：`clause` 会把前面有内容的那一行断开，`keyword` 只改大小写。`base` 是四家都认的词（`:32-49`），`extra` 只属于那一家（`:54-67`），`init` 里算成 `具名 = base ∪ 本家`、`generic = base ∪ 全部`（`:78-98`）。`sqlWordsFor` 对**不认识的方言落回 generic**（`:115-119`），落成空表会让整段脚本一个词都不大写 |
| `textformat/format.go:207,212` | `FormatSQL` 加 `dialect` 入参，取词改走 `sqlWordsFor`；三份旧全局 map **整体删除**（grep 过无其他读者，删掉后全包编译通过）。`Format()` 的 SQL 分支（`:81`）显式传 generic 并写明理由：**「格式化工具」那一页没有连接上下文，也就没有方言可传** |
| `sql_query/dialect_terms.go`（新，110 行） | `sqlDialectOf(profile)`（`:14-30`）把 `config.ProfileType` 映射成方言，**nil 与未知引擎一律 generic，不猜一家**。补全候选表拆成 `base`＋各家 `extra`（`:39-67`），`builtinTerms`（`:71-77`）取词，`unionBuiltin`（`:88-`）拼 generic 档 |
| `sql_query/autocomplete.go` | 两份全局数组 `sqlKeywords`/`sqlFunctions` **删除**（原 `:111/:119`），三条候选路径改吃 `builtinTerms(catalog.dialect)`：`completionField` 分支 `:466`、`addBuiltins` `:620`、模糊匹配 `:652`。方言字段挂在 `completionCatalog`（`:99-102`） |
| `sql_query/view.go:1657`、`:1190` | 建目录时 `catalog.dialect = sqlDialectOf(profile)` 一次定掉；工具栏「格式化」按**当前页签的资产**取词 |

**为什么方言挂在目录上而不是 `completionState` 上**：目录本来就是「按 (资产, 库, Schema) 建、键里已含引擎」的那份对象，
而补全是每页签一份、同一页签可以换资产。另一个不那么体面但同样真的理由——挂 `completionState` 就要给它的构造点喂 profile，
而 `refresh` 在测试里有约十处直接 `newCompletionCatalog()` 的夹具；挂目录上既不用改夹具，也**不留"必须先设字段再调用"的隐式顺序依赖**。

**generic 为什么是并集不是交集**：这条档服务两个入口（格式化工具页、未选资产的页签），
把并集收窄成交集的症状是"今天大写、明天因为没方言而不再大写"——那是行为回归，不是方言感知。
代价方向也是反的：**少一个词只是少个便利，多一个别家的词是一次白跑往返**，所以宁可宽。

**与加轴之前的差异，逐字钉在闸门里**（四条锚点，两份旧表原样抄进测试文件当基准）：

| 表 | 加轴前 | 现在的 generic | 现在的具名档 |
|---|---|---|---|
| `textformat` keyword | 58 词 | **一字不差**（`TestGenericWordTablesAreThePreAxisUnion`） | base 41 ＋ 本家 extra |
| `textformat` clause | 14 词 | 14 ∪ {`MINUS`} —— **本批唯一一次加词**，因为 `MINUS` 进了 Oracle 的 clause 档 | base 12 ＋ Oracle{CONNECT,MINUS} ＋ PG{RETURNING} |
| 补全关键字 | 37 条 | 超集：另加 7 条（`FETCH NEXT`/`ROWNUM`/`CONNECT BY`/`START WITH`/`MINUS`/`FETCH FIRST`/`ON CONFLICT`） | base 36 ＋ 本家 1～5 条 |
| 补全函数 | 25 条 | −`CASE` ＋`IFNULL,NOW,GROUP_CONCAT,SUBSTR` | base 15 ＋ 本家 4～5 条 |

**顺带查实并修掉的三条（都不是"路线里有"的）**：

1. **`CASE` 在候选里出现两次**——旧的两份数组各写了一次，弹层连着两行一模一样的 `CASE`，一行标关键字一行标函数。
   现在只在关键字档，并有一条断言钉住（`TestBuiltinTermsHaveNoDuplicateCandidates`）。
2. **并集自己造了重复**：`unionBuiltin` 第一版直接按家拼接，`LIMIT` 出现两次（MySQL/PG 各一次）、`SUBSTRING()` 三次、
   `LENGTH()` 两次、`NOW()` 两次。**这条是 14 条新闸门第一次跑就红出来的**，红在我本次新写的代码里——
   记下来是为了说清闸门不是事后补的装饰。改成"重复的词只留第一次出现的位置"。
3. **一处方言事实写错**：初版把 `FETCH/NEXT/ONLY` 只给了 Oracle 与 PG。`OFFSET n ROWS FETCH NEXT m ROWS ONLY`
   正是 SQL Server 2012+ 的**官方分页写法**，四家里只有 MySQL 没有这一族，所以三者都要有。
   （判据是 `TestDialectPrivateWordsDoNotLeak` 的 `{MSSQL,"FETCH",want=true}` 与 `{MySQL,"FETCH",want=false}` 一对。）

**闸门净增 14 条**（6 ＋ 8，另含 3 个 `t.Run` 子用例）：

- `textformat/sql_dialect_test.go`（新，6 条）：`TestGenericWordTablesAreThePreAxisUnion`（三份表各对一次锚点，报 missing/extra）、
  `TestEachDialectHasANonEmptyWordTable`、`TestUnknownDialectFallsBackToGeneric`（除比对词表外还证输出逐字相同）、
  `TestWordTableKeysAreUpperCaseLiterals`（键里混小写＝一条永不自匹配的僵尸词）、`TestDialectPrivateWordsDoNotLeak`（22 对正反判据）、
  `TestFormatSQLDialectChangesOutput`（3 个子用例：只大写本家词 / `clause` 档真的决定断行 / Oracle `MINUS` 独立成行）。
- `sql_query/dialect_terms_test.go`（新，8 条）：`TestSQLDialectOfMapsEveryDatabaseEngine`（含"新增引擎必须登记"那条：
  遍历 `config.DatabaseProfileTypes`，谁漏了分支就落回 generic 并报错）、`TestSQLDialectOfNeverGuesses`（nil／API／SSH／`db2`／空串）、
  `TestBuiltinTermsAreDialectScoped`（31 对正反）、`TestGenericBuiltinTermsCoverThePreAxisLists`、
  `TestBuiltinTermsHaveNoDuplicateCandidates`、`TestBuiltinTermsHandOutIndependentSlices`（两条独立判据：跨方言不串词／交出去的必须是副本）、
  `TestCompletionCatalogCarriesTheProfileDialect`（走真 `refresh`，看弹层候选）、`TestFormatSQLActionFollowsPageProfile`（走真「格式化」动作，含未连资产那一档）。

**负对照九条逐条真跑红再改回绿**（每次都是 sed/perl 就地改一个字节级点位，跑完 `diff -q` 核对还原）：
N1 从 `fmtDialects` 撤走 MSSQL → 并集锚点＋私有词泄漏两条红；N2 让未知方言落回空表 → `TestUnknownDialectFallsBackToGeneric` 红；
N3 把 `RETURNING` 也喂给 MySQL → 端到端断行＋私有词两条红；N4 词表键改小写 → 大写键＋私有词两条红；
N5 撤掉 `view.go:1657` 的接线 → `TestCompletionCatalogCarriesTheProfileDialect` 红（Oracle 档重新建议 `TOP`）；
N6 `:1190` 改回硬传 generic → `TestFormatSQLActionFollowsPageProfile` 红（**这条是唯一能证到调用点的**，纯函数用例全都证不到）；
N7 `builtinTerms` 直接交回共享 base 切片 → 副本判据红；N8 `sqlDialectOf(nil)` 猜一家 → `NeverGuesses` 红；
N9 从 MSSQL 档撤走 `TOP` → 作用域表＋端到端候选两条红。

**本批明确没做的一条（不是"顺手做完"，是另一次改动）**：**语法高亮的词表 `sql_highlight.go:70 hlKeywords` 仍是全局并集**，
`top`/`limit`/`returning`/`session` 在任何一家页签里都会被着色。为什么单独留：着色只是颜色，代价却在一个 per-View 缓存上——
`highlightTokens(text)` 没有方言参数（唯一读者 `:107`），而结果按 `v.hlText` 逐字比对复用（`view.go:154-156` 那份 token 缓存），
加方言轴必须把方言并入比对键，否则换页签会读到上一页签的 token。这一改牵动编辑器像素面与 themecheck，
风险与"两份候选表＋一个签名"不同批，按 §6.20.1 的顺序留给下一批，**不写成本批已完成**。
（另：`oracle_profiler/tnsproxy.go:403` 那份 `sqlKeywords` 是跟踪面板抽 SQL 用的，与补全无关，本批未动。）

**§8.3 全量实跑（2026-09-26）**：`gofmt -l internal cmd` 无输出；`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿、0 失败**；
`go vet` windows/amd64 与 windows/386 各零告警（两个 exit=0、输出 0 行）；`go run ./cmd/themecheck` **116 项 PASS / 0 FAIL / 22 图**
——与上一批持平：**本批没有新增像素面**，格式化与补全都只改字符串内容，不改任何几何。

**版本号仍未动**：`internal/version/version.go` 停在 `1.16.0+ui`；这一档与 §6.20.3 合并发版时才是 `1.17.0+ui`（改号与交付构建同一笔）。
**实机侧**：本批 14 条判据全是离线的纯函数与动作路径，不连库、不新增像素面，但**仍有一条只有用户能验**（已记进 §10.3，
是这批「实机未验六组」里的第 ⑥ 组，且**不需要凭据**）：请眼验的是口径而不是功能——Oracle／PG 页签里 `top`、`limit`
这类别家关键字**不再被大写、也不再作为候选出现**，这是本批想要的变化本身，不是漏了个功能；读不读得惯由用户判。

#### 6.20.5 第一批②「多结果集导航补齐」落地记录（2026-09-27，**代码与闸门已落，随 `1.17.0+ui` 出产物**）

**范围＝§6.20 表第 13 行点名的四件缺**：下拉列表、**"上一个"**、快捷键、每格的来源语句名，
外加逐格导出的**命名与播报**。硬约束两条，都是先拍过的：
**不做分页**（3.19 已把分页条整体撤掉，行数只由设置里的上限决定），以及待拍 ③
「导出口径**不让位**：仍"导出＝屏幕内容"」——所以本批**没有**动导出序列化了什么，
只让它报出"落盘的是第几份"并把文件名对上。

**改了什么（生产代码，八处）**：

| 位置 | 改动 |
|---|---|
| `sql_query/executor.go:25-28` | `ResultSet` 新增 `Statement int`（**1 基的语句序号**，0＝不记来源）与 `StatementText string`。记语句序号而不是结果集序号，因为一条语句可以产出多份结果 |
| `result_nav.go:24-49` | `statementPreview`：折成一行、去尾分号、按 **rune** 截到 `statementPreviewRunes=48` 再加省略号（按字节截会把一个汉字劈开，而下拉是单行标签） |
| `result_nav.go:42-49` | `attachStatementOrigin(results, ordinal, stmt)`：一次执行产出的**每**份结果共享同一序号。从 `executeQuery` 里抽出来，是为了让"一条语句多份结果"这条规则本身有闸门 |
| `result_nav.go:52-158` | 四份文案的唯一来源：`shiftResultSet`（环绕，越界退回 0）、`resultSetOption(s)`（`结果集 2 · 语句 1：SELECT * FROM orders（23 行·已截断）`）、`resultSetSwitchText`（`已显示结果集 2/2（2 行），来自语句 2：…`）、`exportSetSuffix`/`exportSetLabel`/`exportDoneText`（文件名 `_set2`、状态栏 `已导出（结果集 2/2）: path`；少于两份时两处都**不报**，报一份反而让人以为还有别的） |
| `view.go:1137-1160` | 原 `nextResultSet`（只有"下一个"）换成 `showResultSet(page, index)` ＋ `stepResultSet(delta)`：**状态每帧从当前页派生**，切换成功后才写状态栏，值没变就不刷（否则同一份重复点会反复改状态栏） |
| `view.go:5747-5810` | `layoutResultBand` 左端排成 `结果集页签 · 上一 · 下拉 · 下一 · 执行消息`；`showSetSel := len(page.ResultSets) >= 2`——**只有一份结果时下拉根本不画**（§6.6.4 那条口径：唯一的可选项就是"不筛选"的哨兵，等于摆了颗结构上动不死的控件）；下拉宽度 200dp；两颗箭头的 `Disabled` 每帧跟着份数 |
| `view.go:3135-3165` | `Alt+←` / `Alt+→` 直接导航。**不要求编辑器持焦**（用户点完表格某一格之后焦点就在网格上，限定持焦会让这条键一大半时间没反应且不响时没有提示）。为什么不是 Ctrl：gvcode 用 `key.Filter{Name: NameLeftArrow, Optional: ModShortcutAlt\|ModShift}` 认领了左右键（`third_party/gvcode/editor/event.go:211,213`），Windows 上 `ModShortcut == ModShortcutAlt == ModCtrl`（`io/key/mod.go`）⇒ Ctrl+← 与 Ctrl+Shift+← 已是编辑器的按词移动／选择，而 `gtx.Event` 是**先取走者赢**（`io/input/router.go:285` 会把命中的事件从队列删掉），挂 Ctrl 组合等于悄悄废掉编辑器导航。`Ctrl+Alt+←` 也不用——那是 Windows 显卡驱动的旋转屏幕热键 |
| `view.go:2654-2690`、`2817-2830` | `exportResult` 取 `total, ordinal := len(page.ResultSets), page.ActiveResultSet+1`，把后缀与播报串带进后台协程（`exportCompletion` 新增 `label`）；`exportTargetPath` 多一个 `suffix` 参数。`_set` 前缀不是随手起的：防覆盖编号本身就是 `query_…_1.csv`，裸数字会和它撞成同一个形状 |
| `internal/ui/icons/lucide_data.go:17-20` | 新增 `IconChevronLeft`（`"M 15 6 L 9 12 L 15 18"`＝`IconChevronRight` 沿 x=12 的镜像）。文件头写着 "Code generated from doc/index.html — DO NOT EDIT MANUAL"，但 `grep -o -i "chevron[a-z-]*" doc/index.html \| sort -u` 只有 `chevron-down` ⇒ **`IconChevronRight`／`IconChevronUp` 早就是手加的**，本行照同一先例 |

**顺带查实并修掉的一个真缺陷（不在路线十三项里，是新闸门撞出来的）**：
本页曾在 `View.Layout` 开头铺过一块**页级透传收起区**（`if 任一下拉开着 { 任何按下 → 四格全 Close }`），
它缺了 SelectBox 自己那套 `processDismiss` 里的「按下落在主框内不算点外面」那道豁免（`select_box.go:176-181`，#141 就是为它修的）。
后果是**点已展开的下拉主框关不掉**：按下那一帧页级那块先把弹层 `Close()`，抬起那一帧主框的 `Clicked()` 再判一次
「未开→开」把弹层弹回来——正是 §6.6.4 之后用户还会报的"点两下才关得上"那一类。
修法不是给它补豁免，而是**整块删掉**：`SelectBox` 早就各自带整窗透传收起区（`select_box.go:488-500`，
走 `op.Defer` 才逃得开工具栏那条 44dp 裁剪），本包全量闸门在删掉后**仍全绿**（实测），说明它从头到尾是重复机制。
`View.dismissTag` 那个字段随之删掉。负对照就是把那段补回去：`TestResultSetDropdownHighlightsSelectedRow` 立刻红在
「再点一次主选择框没收起下拉」。

**同一次变异里被证伪的一条（不写进代码注释里的因果，只写进文档）**：四格 `OnOpen` 的互斥钩子
（`view.go:396-415`）**不承重**——把它们全删，本包全量闸门仍全绿。真正的互斥来自组件那条路。
钩子**保留**：`Instance`/`Schema` 两格的候选由资产同步而来，空 APPDATA 的夹具里候选是空的、
`len(s.Options) > 0` 让主框按下去根本不展开，所以那两格在离线闸门里既开不了也证不了岗。
代码注释已改成这个口径，并明写"别照抄到别的模块去"。**这是一条待办**：要给那两格补互斥闸门，
得先在夹具里塞真资产（走 `config.LoadProfiles()`，不抄取值表）。

**闸门净增 14 条**（6 条纯函数 ＋ 8 条 `input.Router` 跨帧交互，全在 `sql_query/result_nav_test.go` 新文件）：

- 纯函数：`TestStatementPreviewFoldsWhitespaceAndCaps`（折行／去尾分号／按 rune 截断且中文不劈开）、
  `TestAttachStatementOriginNumbersByStatement`（同语句多份共享序号、不同语句不串号）、
  `TestShiftResultSetWraps`（10 个用例：环绕、`|delta|>total`、越界下标、负下标）、
  `TestResultSetOptionTextCarriesOrigin`（无来源那一档不许凭空造「语句 0」）、
  `TestResultSetSwitchTextReportsTarget`、`TestExportSetNaming`（含 `query_1700000000_set2.csv`）。
- 交互：`TestResultSetDropdownOpensAndPicks`（按下展开 → 点第二行 → 活动格／网格内容／页签标题／状态栏**四处一起**跟上）、
  `TestResultSetDropdownHighlightsSelectedRow`（展开时高亮行＝正在显示那一行 ＋ **再点一次主框要收起**）、
  `TestResultSetNavButtonsWrapByClick`（两颗都点得到、左右顺序对得上、首份按"上一个"环绕到末份）、
  `TestResultSetAltArrowChord`（Alt+←/→ 生效，且 **Ctrl+→ 与裸 ← 不许被吃掉**——这两条是给编辑器留的负对照）、
  `TestResultSetControlsAbsentForSingleSet`（单份结果：下拉不画、箭头标禁用、旧坐标点了没反应、不许写切换反馈；再回到两份时旗标必须自己跟上）、
  `TestResultSetDropdownClosesOnOutsidePress`、`TestResultSetDropdownClosesSiblings`、
  `TestExportFollowsActiveResultSet`（`_set2` 落盘、内容确实是第二份、状态栏报「已导出（结果集 2/2）」、Downloads 里只一份）。
- 夹具两处：新 `navHarness(t)`（两条语句各一份结果，来源走**生产同一条** `attachStatementOrigin`），
  以及 `resultPanelHarness.sweep()`（整窗扫命中点）。**`navHarness` 必须写 `page.Status`**：
  结果框整条带子的可见性就是 `resultActivated()` ＝ `Status != ""`（`view.go:140-142`），
  只调 `applyResults` 的夹具屏幕上根本没有结果框，而"扫不到命中区"的形状与"控件没画"一模一样——
  本批前三条交互闸门就是这么假红了一轮，差点被当成缺陷去改生产代码。
- 既有 `TestResultNextSwitchesDisplayedResultSet` 的扫描上界 `x <= 420` 改成 `sweep()`：
  200dp 的下拉把「下一个」按钮推过了那个常数，写死坐标的闸门在布局改动下会以"扫不到"而不是"坏了"的形式红掉。

**负对照五条真跑**（每次改一个点位，跑完 `diff -q` 核对还原）：
N1 把页级收起区补回来 → `TestResultSetDropdownHighlightsSelectedRow` 红（"没收起下拉"）；
N2 `key.ModAlt` 改成 `ModShift` → `TestResultSetAltArrowChord` 红；
N3 `showSetSel` 的 `>= 2` 改成 `>= 1` → `TestResultSetControlsAbsentForSingleSet` 红（"单份结果时下拉仍在屏上并可展开"）；
N4 `ResultNext.Disabled` 的 `< 2` 改成 `< 9` → **第一次跑仍全绿**：这条对照暴露了闸门太弱——
`IconButton.Layout` 即便禁用**照样**登记命中区（`icon_button.go:41-52` 只不吃 `Clicked()`），
所以"点了没反应"证不到旗标。补上「两份时两旗标必须为假／一份时必须为真」的 setup 自检＋正断言后，
同一改动红在"两份结果时导航按钮已经是禁用态"。这一条按仓库口径记成**闸门被负对照倒逼加固**，不是对照失败；
N5 四格 `OnOpen` 全删 → 仍全绿（⇒ 上面那条"钩子不承重"的结论）。

**§8.3 全量实跑（2026-09-27）**：`gofmt -l internal cmd` 无输出；`go test ./internal/... ./cmd/studio -count=1`
**15 个包全绿、0 失败**；`go vet` windows/amd64 与 windows/386 各零告警（两个 exit=0、输出 0 行）；
`go run ./cmd/themecheck` **116 项 PASS / 0 FAIL / 22 图**——与上两批持平，且这次是**实测不是沿用**：
`grep -c 'save(outDir'` 仍是 15 处字面量 ＋ 8 张 `module-*.png`，本批没有给 themecheck 加任何像素面
（离屏渲染里 SQL 查询模块停在空页，结果条带根本不在屏上，新控件因此不可能改变计数）。

**版本号仍未动**：`internal/version/version.go` 停在 `1.16.0+ui`；与 §6.20.3／§6.20.4 合并那一次交付才是 `1.17.0+ui`。

#### 6.20.6 第一批④「执行计划一键入口」落地记录（2026-09-27，**代码与闸门已落，随 `1.17.0+ui` 出产物**）

**范围＝§6.20 表第 5 行**：取证那句「比路线说的便宜一半」在这里兑现——`EXPLAIN` 早就在白名单里
（`script_exec.go:627`）、Oracle 跟踪页早就在跑 `DBMS_XPLAN`，真缺的只有 MSSQL 的 `SET SHOWPLAN_TEXT`
和「一键」这个入口本身。所以本批**没有新造第三条执行路径**：新文件 `exec_plan.go`（310 行）只把现成的 SQL 接上，
计划结果照样进 `applyResults`，于是 §6.20.5 那一整套多结果集导航（下拉、上一个/下一个、`Alt+←→`、来源语句、逐格导出）
**对计划窗口免费成立**，没有另写一份。

**三条口径就是这一族的全部风险面**，前两条来自已拍板的约束、不是本批新发明：

1. **只出估算、绝不执行**：MySQL/PG 用**不带 `ANALYZE`** 的 `EXPLAIN`，MSSQL 用会话级 `SET SHOWPLAN_TEXT ON`
   （该设置下语句只编译不运行）。**不加 `ANALYZE` 那一档**：它会真跑语句，一条 `UPDATE` 就是真更新，
   医疗现场不能靠"用户记得没勾"。
2. **不给 Oracle 加这一键**（待拍 ⑥ 的直接推论）：Oracle 唯一的估计划法是 `EXPLAIN PLAN FOR`，它**往 `plan_table` 写行**，
   读完还得 `DELETE` 才不积垃圾，而 ⑥ 拍的是"本路线全程不新增删除/截断/改权限类动作"；
   `DBMS_XPLAN.DISPLAY_CURSOR` 要语句先执行过并有 SQL_ID，不是"选中一段文本就能拿到的计划"。
   这一档**明确拒绝并把两句理由写进状态栏**。
3. **整段拒绝，不做部分成功**：脚本里只要有一条不可取计划的语句（`USE`、`SET …`、DDL）就整段报错，而不是跳过它取其余几条——
   被跳过的那一条会**改变后面那条的计划**（`SET` 选项、`search_path`、`QUOTED_IDENTIFIER` 都进计划），
   拿半个计划去判断"为什么走了表扫描"比没有计划更容易读错。

**改了什么（生产代码，六处）**：

| 位置 | 改动 |
|---|---|
| `exec_plan.go:36-64` | `planMode` 三档（`None`/`Explain`/`ShowPlan`）＋ `planRequest{Mode, Setup, Teardown, Run, Origins}`。摊成结构体而不是让调用方各自拼字符串，是因为**这一族的缺陷形状（少发一条收尾、前缀加了两遍）只在"发出去的语句序列"上看得见**，闸门要断的就是序列 |
| `exec_plan.go:66-100` | `planModeOf`（MySQL/PG→`EXPLAIN`，MSSQL→`SHOWPLAN`，**其余一律 `None` 而不是猜**）与 `planVerbAllowed`（三家各自的可计划动词：MySQL 有 `REPLACE` 无 `MERGE`、PG 有 `MERGE`/`VALUES`、MSSQL 有 `MERGE`）。动词判据用 `mainSQLKeywordDialect`（`script_exec.go:588`）**而不是首词**：`WITH cte AS (…) SELECT …` 的动词是 `SELECT`，按首词会把全部 CTE 查询挡在门外 |
| `exec_plan.go:102-135` | `planRequestFor`：方言→机制→切分（`splitSQLStatementsForProfile`）→逐条动词判定→拼前缀。**每一条报错都是给用户读的句子**（直接进状态栏），且报错时 `Run`/`Origins` 必为空——"整段拒绝"在**数据结构层面**成立，不是只写在文案里 |
| `exec_plan.go:137-198` | 四处文案的唯一来源：`planUnsupportedErr`（Oracle 那两句理由）、`planStatementRefusal`（把"被跳过的语句为什么污染计划"写进句子，并点名第几条）、`planModeNote`/`planStatusText`（0/1/多份三档，多份必须指回 `Alt+←→`）、`planTruncatedText`（计划被掐断与结果被掐断是两件事：前者意味着树只画到一半，读的人会以为那就是叶子） |
| `exec_plan.go:200-270` | `runPlan`：与 `runQuery` **同构**——同一条 `runningTabGuardText` 守卫（`view.go:732`，两颗按钮共用一句常量而不是各写一份字面量）、同一份 `resolveExecTarget` 作用域（`view.go:852`，计划里的非限定名必须解析到与执行**同一个**库/Schema）、同一套 `page.Running/Cancel/Epoch` 与代际回投（§6.20.3）。差别只有两处：**先算语句序列、算不出来就不拨号**（拒绝发生在 `buildDSN` 与拨号之前），以及回投写的是计划文案 |
| `exec_plan.go:272-310` | `executePlan`：走 `withScopedConn`（`view.go:882`，与执行路径**同一条**连接与作用域语义，本批从 `executeQuery` 里抽出来共用）、Setup→逐条 Run→`defer` Teardown；来源记的是**用户写的那条**（`attachStatementOrigin(sets, i+1, req.Origins[i])`）而不是发出去的 `EXPLAIN …` |
| `sql_toolbar.go:31-37`、`view.go:364/429/433` | 工具栏多一颗 `IconNetwork` 幽灵按钮（`Ghost=true`），**紧挨在「执行」右边**——同一类动作（都要连库、都按页签跑），区别全在文案里；执行中**不置灰** |

**两处写法值得单独钉一下**：

- **收尾为什么排 `defer` 而不是写在成功分支里**：今天这条连接出函数就丢，`SET SHOWPLAN_TEXT OFF` 看着多余；
  但待拍 ② 已定"每页签独占一条物理连接"，那一天漏掉收尾会让**之后每一次执行都只返回计划**，
  症状是"查询结果突然变成一串文本"。**这是给第二批提前打的桩，不是当下可感知的缺陷。**
- **`OFF` 必须跟着一个没被掐断的 ctx**：实测 `database/sql` 会把已取消的 ctx **原样透传**给 `driver.ExecerContext`
  （假驱动记到的 `canceled=true` 就是证据，见下面的 N3）。所以"序列里有 OFF"这一条断言对 `ctx` 版本**照样是绿的**——
  只有 `canceled` 快照抓得到。这条闸门有两道牙正是因为这两种坏法不一样。

**闸门净增 9 条**（新文件 `exec_plan_test.go`，655 行；本包 top-level 202 → **211**，全仓 745 → **754**），分三层：

- **第 0 层夹具**：一个同时实现 `driver.ExecerContext`＋`QueryerContext` 的**记录型驱动**（`Prepare` 故意报错，
  逼迫只走带 ctx 的那两条路；`scriptedDriverID` 复用 `executor_test.go`），把每一步的 `op/sql/canceled` 记下来
  ⇒「到底发了哪几句话、按什么顺序、发出时 ctx 是什么状态」第一次成为可逐字断言的东西。
- **第 1 层纯函数 2 条**：`TestPlanRequestForDialects`（**11 个 `t.Run`**：MySQL 逐条加前缀、PG 的 CTE 算 `SELECT`、
  MSSQL 语句原样发＋ON/OFF、Oracle 拒绝含 `plan_table`、认不出的方言 `db2` 不猜机制、无资产、空文本、
  `USE` 整段拒绝、DDL 整段拒绝、已手打 `EXPLAIN` 不套第二层、没写完的 `WITH`；
  **每个报错用例还断 `len(Run)==0 && len(Origins)==0`**（部分成功就是被排除掉的口径），
  **每个成功用例还断"没有 `ANALYZE`、`EXPLAIN ` 前缀没出现两遍"**）、
  `TestPlanStatusTextShapes`（0/1/多份三档**精确**文案；多份必须含「3 份计划」「Alt+←→」「SET SHOWPLAN_TEXT，语句未执行」；
  「未执行」三字单独断一次——它是用户判断"我有没有把生产库改了一遍"的唯一依据）。
- **第 2 层发出序列 3 条**：`TestExecutePlanShowPlanSequence`（五步全序＋每格来源）、
  `TestExecutePlanExplainPrefixesEachStatement`（``exec USE `gate`;`` → `query EXPLAIN SELECT 1` → `query EXPLAIN SELECT 2`，
  而 `StatementText` 仍是用户写的 `SELECT 1`）、`TestExecutePlanTeardownIgnoresCanceledContext`（注入失败并在中途 `cancel()`）。
- **第 3 层点击链路 4 条**：`TestPlanClickRunsOnCurrentTabAndStops`（黑洞端口：进执行中→页内状态「执行计划中...」→
  `Epoch>0`→**`page.Cancel != nil`**→点「停止」掐得掉→回来是「执行计划失败」）、
  `TestPlanButtonStaysClickableWhileQueryRuns`（不置灰＋守卫文案与「执行」逐字相同＋代际不动＋页内状态不被改写）、
  `TestOraclePlanRefusalIsSynchronous`、`TestEmptyPlanScriptRefusesSynchronously`。

**这一族换掉的一种证据（本批最贵的一条取证教训）：端口级"拨了几次号"在这个模块里不可归因。**
初版那三条「拒绝不拨号」的闸门是数 TCP 握手的，实测红在一次假阳性上（`Oracle 那一档拨了 1 次号才拒绝`）。
三路排查（放宽时序、资产名改成唯一、打全量 `runtime.Stack`）查清根因不在时序：
`revealIn` 找命中点时要把工具栏那一排**逐个悬停扫过去**，而「美化」那颗的 `OnHover` 是
`markCompletionsStale + scheduleCompletionWarm`（`view.go:143-150`），warm 自己就按页签资产起一条后台连接去列表
（栈：`runCompletionWarm → buildCompletionSchemaFromProfile → schemaSnapshot → mysql.NewConnector`）；
再叠上前一条闸门泄漏的、还停在 `net.Dial` 里的 goroutine，以及 `config.SetProfiles` 是**进程级全局**这三件事，
「这颗按钮拨了号」和「没拨号」**两边都归因不到这颗按钮上**。
处理方式是**换判据而不是换夹具**：改数能归因的三样——这一页同不同意执行（`Running`）、代际动没动（`Epoch`）、
状态栏说的是哪句。端口选**没人监听**（`closedPort`），于是万一拒绝真挪到拨号之后，回来的是 `dial …` 文案，
恰好被状态断言抓个正着。这段因果写在 `exec_plan_test.go:471-499` 的 `closedPort` 注释里，
夹具的资产名也带上 `t.Name()`（`newPlanHarness`，`exec_plan_test.go:501-531`）。

**负对照七条真跑**（每次只改一个点位，跑完 `cp` 还原并用 `diff -q` 核对；下面每条红字都是**本轮重跑**的原始输出）：

| # | 变异 | 红在哪（原始输出节选） |
|---|---|---|
| N1 | 去掉 `"EXPLAIN "+stmt` 的前缀 | `exec_plan_test.go:287: Run = []string{"SELECT * FROM orders", "UPDATE t SET a = 1"}, want []string{"EXPLAIN SELECT * FROM orders", …}`（两个子用例）＋ `TestExecutePlanExplainPrefixesEachStatement`：``发出序列 = ["exec USE `gate`;", "query SELECT 1", "query SELECT 2"]`` |
| N2 | Setup/Teardown 收成空 | `TestPlanRequestForDialects/SQL Server…`：`Setup = []string(nil), want []string{"SET SHOWPLAN_TEXT ON"}`；**并且 `TestExecutePlanShowPlanSequence` 一起红**：`发出序列 = ["exec USE [ERP];","query SELECT * FROM orders","query UPDATE t SET a = 1"] want […,"exec SET SHOWPLAN_TEXT ON",…,"exec SET SHOWPLAN_TEXT OFF"]` |
| N3 | 收尾的 `context.Background()` 换回 `ctx` | `exec_plan_test.go:460: 收尾跟着已取消的 ctx 发出去了，等于没发：["exec USE [ERP];", "exec SET SHOWPLAN_TEXT ON", "query SELECT 1", "query UPDATE t SET a = 2", "exec SET SHOWPLAN_TEXT OFF"]`——**OFF 仍在序列里**，所以"发了"与"发得出去"确实是两条断言 |
| N4 | 「拒绝挪到拨号之后」，**分两半跑、结果不同** | 只让 `planModeOf` 给 Oracle 返回 `planModeExplain`：`Running`/`Epoch` 两条**照旧绿**（`planVerbAllowed` 没有 Oracle 分支，仍是同步拒绝），只有文案两条红（`拒绝文案没说清这一档为什么没有一键，缺 "plan_table"`）；再把 `SELECT` 加进 Oracle 的动词档（这才是真的挪到晚退）→ 红在 `exec_plan_test.go:620: Oracle 的取计划被拒绝了，这一页却进入了执行中` ⇒ **「拒得早」与「拒得明白」是两条独立判据，这条闸门两半各守一边** |
| N5 | 执行中把「执行计划」置灰（`v.Plan.Disabled = page != nil && page.Running`） | `exec_plan_test.go:596: 执行中把「查看执行计划」置灰了：本仓库的口径是拒绝要说出来，不是把按钮变灰` |
| N6 | 删掉 `page.Cancel = cancel` | `exec_plan_test.go:573: 这一页的执行没登记自己的取消句柄，「停止」停不了它` |
| N7 | 整段拒绝改成逐条 `continue`（部分成功） | 四个子用例红，关键那条是 `TestPlanRequestForDialects/会话语句整段拒绝`：`期望报错，实际拿到 {Mode:2 Setup:[SET SHOWPLAN_TEXT ON] Teardown:[SET SHOWPLAN_TEXT OFF] Run:[SELECT 1] Origins:[SELECT 1]}`——**那半份计划正是口径 3 排除掉的东西** |

**两条"闸门自己不合格"的记录**（都已写进测试注释，不只是文档里说一句）：

- `TestExecutePlanShowPlanSequence` **初版手搭** `planRequest`，于是 N2 第一次跑它毫无反应——手搭夹具把上游那一半
  （「`planRequestFor` 忘了填 Setup」）从这条闸门的覆盖面里摘掉了，只剩纯函数那层在守。
  改成 `req` **由 `planRequestFor` 现算**之后 N2 才让整条链子一起红（`exec_plan_test.go:348-353` 记的就是这个）。
  **教训：交互/链路闸门要断的是"生产者→消费者"整条，夹具喂给下游的输入必须是上游的产物**，
  否则一次上游变异只会红一层、甚至一层都不红。
- N7 那条变异**第一次打上去编译不过**：`exec_plan.go:122:6: i declared and not used`——
  `for i, stmt := range` 里的 `i` 只被那句 `return planStatementRefusal(i+1, …)` 用着。
  补一个 `_ = planStatementRefusal(i+1, …)` 保住 `i` 才见到真红。**变异不编译不算证伪，要先让它进断言那一步。**

**§8.3 全量实跑（2026-09-27，本轮重测而不是沿用上一批）**：`gofmt -l internal cmd` 无输出；
`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿、0 失败**（`sql_query` 60.1s、`ssh_terminal` 60.2s）；
`go vet` windows/amd64 与 windows/386 各**实测 exit=0、输出 0 字节**；
`go run ./cmd/themecheck` **116 项 PASS / 0 FAIL / 22 张图**（图张数按"本次运行新写入 temp 目录的 png 文件数"实数，
不是照抄上一批的 22）。**本批没有新增像素面**，而且理由这次是查出来的而不只是"计数没变"：
那颗新按钮长在 `layoutSQLToolbar` 里，而这一整条工具栏在 `len(v.pages)==0` 时**根本不排版**（`view.go:3500-3503`），
themecheck 的离屏渲染恰好停在 SQL 查询模块的空态 ⇒ 截图里没有这颗按钮，计数自然不动。
**这也是它归进 §10.3 实机判据的原因**：工具栏这排按钮从三颗变四颗，窄窗与高 DPI 下挤不挤，离线一条都证不到。

**版本号仍未动**：`internal/version/version.go` 停在 `1.16.0+ui`；第一批这四笔（§6.20.3／§6.20.4／§6.20.5／§6.20.6）
合并的那一次交付才是 `1.17.0+ui`，改号与交付构建同一笔。
**本批一次真库都没连过**：三层闸门分别跑在黑洞 TCP＋真驱动（MySQL）、记录型假驱动（MSSQL/MySQL 序列）与
纯函数上，Oracle 那一档连端口都没碰。实机要验的四条（MSSQL 的 `SET SHOWPLAN_TEXT` 权限与真实计划形状、
MySQL/PG 的 `EXPLAIN` 列数与列名、第四颗按钮在 150/175/200% 下的排布、计划被行数上限掐断时那句提示读不读得懂）
见 §10.3 同日那条，**都不需要凭据**。

**收尾另做了一遍本文档的结构核对**（只改 markdown，不动一个字的事实）。两型只在渲染时才暴露的缺陷：
表格单元格里的**裸竖线**会被 GFM 当成列分隔符，一行几千字符的记录因此从中间断开、后半段掉成纯文本；
**反引号嵌套**与**跨软换行的代码跨度**在 CommonMark 里都不成立，症状是屏幕上露出一串裸反引号。
两条机械扫描（① 按表头行的单元格数逐行比对，竖线计数要排除已转义的那种；② 逐行做一次"等长反引号定界"的配对扫描）
共揪出**十一处**：**竖线断行六行**（第十一节五行：09-22 两行、09-24、09-25、09-27，加第五节「总体进度」表一行；
形状就是 Go 里的 `a || b` 和菜单串 `a | b | c`，一律改成转义竖线）、**反引号嵌套三处**（6.3.5 那格 MySQL OUT 回读
的列别名两侧，加本批 §6.20.6 自己写的两处 MySQL 反引号标识符，一律改成双反引号定界）、
**跨行代码跨度两处**（6.3.4 那条 Flex 回报宽度、6.6.5 那条 themecheck 失败文案，改成跨度整体不跨行）。
**修完两条扫描归零**（表格 0 处不一致、代码跨度 0 处不配对）。九处是本文档既有的，**两处是本批新写的 §6.20.6
自己撞上的**——同一型错误在同一天犯第二次，说明它不是"以前手误"而是这份文档的常态风险。故把审计口径与两条规矩
（**往表格行里写代码片段先转义竖线**、**代码跨度里要放反引号就改用双反引号定界**）记在这里，下一批写完照跑一遍。

#### 6.20.7 第二批①「查询超时」落地记录（2026-09-27，**代码与闸门已落，随 `1.17.0+ui` 出产物**）

**范围＝§6.20 表第 2 行的后半**：§6.20.3 把执行状态搬进 `QueryPage` 时故意留下的一件事——查询路径**没有任何 deadline**。
这一族要钉的不是"能不能取消"（§6.20.3 已钉），而是**§6.20.3 那张驱动表说的那件事实会成真**：
MSSQL（go-mssqldb 1.7.2）与 PG（lib/pq 1.10.9）在预登录拨号阶段不认 ctx，黑洞端口上 5 秒都不回，
于是"页签永远停在执行中、界面上没有任何一条路自己走得出来"在真库上是可达状态。

**四条口径**（前两条是从 §6.20.3／§6.20.1 继承的硬约束，不是本批新发明）：

1. **超时落在自己的等待上**：不能写成"给 ctx 加个 deadline 就完事"——deadline 只约束驱动肯认账的那一段。
   到点由本工具自己把这一页从「执行中」放回来，**不等那条协程结束**；它之后真回来，那份结果由执行代际丢掉。
2. **超时与「停止」共用同一条取消通路**：看门狗调的就是 `page.Cancel` 那个闭包本身，不另建第二套取消真值
   （§6.20.1 第 2 条的硬约束）。
3. **一次点击＝一个 deadline**：多语句脚本也算一次。「在转圈」的是这一页，拆成逐条 deadline 反而让
   "总共等了多久"这个问题没有答案。执行计划那颗按钮共用同一份簿记（口径同 §6.20.6：只挂一边就是老路）。
4. **档位是启动那一刻的快照，0＝不超时，默认 60 秒**：与熔断行数同一条纪律（设置在排版里改、执行在协程里跑），
   所以改档位只影响下一次点击；「不超时」恢复的正是本批之前的行为。

**改了什么（生产代码，六处）**：

| 位置 | 改动 |
|---|---|
| `internal/config/appsettings.go:59-62`、`:154-156`、`:272-281`、`:404-412` | 新字段 `QueryTimeoutSec *int`（**指针**：显式 0＝不超时、nil＝没设置过，与 `QueryRowLimit` 同因）、`WithDefaults` 补 nil、`EffectiveQueryTimeoutSec()`（nil 与**负数**一起回落默认档——这一格是唯一那条不让页签永远停在「执行中」的保险，"手改成 -1 就没了这条保险"恰好是本项要修的症状态）、`DefaultQueryTimeoutSec = 60` 与 `QueryTimeoutUnlimited = 0` |
| `sql_query/query_timeout.go`（新，97 行） | `tabRun{page,ctx,cancel,epoch,watchdog,timeout}` 一次建好、执行协程与看门狗都只读它；`beginTabRun` 绑 ctx→`page.Cancel`、推进代际、置 Running、**只有 `sec > 0` 才挂 `time.AfterFunc`**；`finish` 撤看门狗并交还 ctx；`releaseTimedOutRun` 只在 UI 线程跑；`queryTimeoutText` 一句里三样：等了多久、这一页现在的处境、去哪儿改这个数 |
| `view.go:818`、`exec_plan.go:235` | 「执行」与「执行计划」两条路径都改成 `run := v.beginTabRun(page, "...")`——**簿记只有一份**，超时与取消、与 §6.20.3 的代际回投全走同一个结构体 |
| `view.go:405-407`、`view.go:606-609` | 启动读一次偏好（用户可能从没打开过设置中心）；`SetQueryTimeoutSec` 只写内存字段——口径 4 的落点就在这两行之间 |
| `settings/global_settings.go:57`、`:132`、`:186`、`:241`、`:404-416`、`:566-568`、`:591-593`、`:713`、`:1089`、`:1099-1112` | 树节点枚举、归组、标题与面包屑、六档档位表（`不超时／30 秒／60 秒／2 分钟／5 分钟／15 分钟`）、从偏好回灌下拉、下发给查询模块、树里那一行、详情页那一行 |
| `ui/layout/shell.go:149-152` | `settingsView.SetQueryTimeoutChanged(queryView.SetQueryTimeoutSec)` 一行接线 |

**两处写法值得单独钉一下**：

- **`releaseTimedOutRun` 不写 `page.Duration`**：屏幕上留着的是上一次的结果，页脚那句「耗时」还指着它。
  把这次的等待时长塞进去，读到的就是"这条查询 60 秒出结果"这种假话——而这正是会让人决定"要不要加超时"的那个数字。
- **不新增锁**：看门狗到点先 `cancel()`、再把"放回来"这件事经 `enqueueLoadResult` 排进**既有那条 FIFO UI 队列**，
  与结果回投同一条线程纪律。两条回调排同一个队列，先后唯一，所以互斥靠 `page.Running` 与 `page.Epoch` 这一对
  已有判据就够（§6.20.3 留下的两把锁语义在这里第二次承重）。

**闸门净增 18 条**（新文件 `sql_query/query_timeout_test.go` 约 460 行、新文件 `settings/query_timeout_test.go` 约 190 行，
外加 `config/appsettings_test.go` 的一条与 round-trip 里的一处加断言）：本包 221→**232**、settings 60→**66**、
config 45→**46**、全仓 top-level（PASS+SKIP）780→**798**。三层：

- **纯函数 2 条**：`TestQueryTimeoutTextShape`（三样都要在，另断文案里没有没填上的 `%!`）、
  `TestQueryTimeoutOptionMapping`＋`TestQueryTimeoutLabelsMatchValues`（档位表往返、单调、越界回落、
  **默认档必须在表里**、**「不超时」档必须存在且等于 `config.QueryTimeoutUnlimited`**、标签上的数字必须等于这一档的值）。
- **白盒 3 条**：`TestReleaseSkipsTabThatAlreadyFinished`（按调用次序直接喂 `releaseTimedOutRun`，钉 `Running` 判据）、
  `TestReleaseSkipsTabOfSupersededRun`（钉**代际**判据——上一条钉不到它，理由见下）、
  `TestNewViewTakesTimeoutFromPreferences`（起手档位三种取值各有归宿：没设置过→60、显式 0→0、手改负数→60）。
- **跨帧点击链路 13 条**：主闸门（MSSQL 黑洞，**这条执行在测试里根本不会自己回来**）、
  不补刀两条、迟到回投一条（含另一页上的正对照）、不超时档一条、执行计划档一条、快照口径一条、
  旧计时器一条，加设置侧的落盘＋下发、回灌、整页排版、树里那一行。**方言是按每条要的形状挑的**：
  证"放人不等驱动"必须用 MSSQL（驱动不认账），证"迟到的回投被丢掉"必须用 MySQL（约 10ms 真会回来），
  用反了就是把空断言当证据。

**这一族的形状：两条各自独立的防御，而不是一个判据。** 这是本轮最值钱的一条取证，也是那三条白盒闸门存在的全部理由：
协程收尾的 `run.finish()` 会 `Stop()` 掉还没到点的看门狗，`releaseTimedOutRun` 开头又按 `Running` 与代际让路。
**单摘任何一道，端到端那两条都还绿**（实测：只摘 `Stop()` ⇒ 全族绿；只摘任一道判据 ⇒ 端到端那条绿、
只有对应的白盒红）。所以本批把"两条一起摘"写成两条闸门的正证（N7／N8），把"每一道单独承重"交给两条白盒（N4／N5），
而不是假装一条端到端闸门能钉住两道防御。`Stop()` 单独摘掉为什么全绿也说清了：它守的是资源与噪声
（一条到点就往没人再消费的队列里塞回调的计时器），行为后果被代际判据**完全**掩盖——于是它的红证据只能在合摘时出现（N7）。

**负对照十九处真跑**（每次只改一个点位，跑完 `cp` 还原并 `cmp` 核对字节；下面每条红字都是**本轮**原始输出）：

| # | 变异 | 红在哪 |
|---|---|---|
| N1 | 摘掉看门狗（`sec > 0` 改成 `sec > 0 && false`） | 两条同时红：`query_timeout_test.go:82: 黑洞端口上这一页到 8.0482073s 仍停在执行中：看门狗没把它放回来（status=""）`、`:398: 取计划这一页到 8.0526742s 仍停在执行中` |
| N2 | 到点只 `cancel()`、不投递放回（删 `enqueueLoadResult` 那一行） | 与 N1 **同样两句**红字 ⇒ 在 MSSQL 那一档上，"取消了"什么也换不来，放回靠的是第二次投递 |
| N3 | 单位换算写错（`time.Second` 换成 `time.Millisecond`） | `:93: 只等了 53.4041ms 就结束，不像 1 秒档看门狗放的，更像驱动自己回了`——主闸门先问"是谁放的"再问"等了多久"，这个顺序在这里抓到了快失败回投冒充超时 |
| N4 | 摘掉 `!page.Running` 那半道判据 | `:204: 已结束的一页被推进了代际: 3 -> 4`（白盒那条） |
| N5 | 摘掉代际那半道判据 | `:240: 上一轮看门狗推进了新一代的代际: 2 -> 3`（另一条白盒） |
| N6 | 两道判据一起摘（整个 `if` 换成 `if false`） | `:204` 与 `:240` 两条白盒一起红 |
| N7 | `Stop()` 与代际判据**合摘** | `:282: 上一轮那只 1 秒看门狗放掉了正在跑的第二轮（status="执行超时：等待 1 秒未返回…"）`＋`:240` |
| N8 | `Stop()` 与 `Running` 判据**合摘** | `:160: 已经结束的页签被到点的看门狗改口了: "查询失败: context canceled" -> "执行超时：等待 1 秒未返回…"` |
| N9 | 超时顺手写 `page.Duration` | `:108: 超时写进了耗时 1s，会让页脚那句「耗时」指错对象`＋`:347: 页 0 留下了迟到的耗时 1s` |
| N10 | 放回时不交还取消句柄（撤 `page.Cancel = nil`） | `:100: 超时放回后页签仍留着 cancel`＋`:404: 取计划超时后页签仍留着 cancel` |
| N11 | 「不超时」档也挂看门狗（`sec > 0` 改成 `sec >= 0`） | `:364: 点「执行」没跑起来: "执行超时：等待 0 秒未返回…"`——0 秒档当场把这一页放走 |
| N12 | `runPlan` 改回自己 `context.WithCancel`、不调 `beginTabRun` | **只有** `:398` 那条红，另两条点击闸门照旧绿 ⇒ `TestPlanTabAlsoTimesOut` 有独占覆盖面，不是重复闸门 |
| N13 | 删掉 `view.go:407` 那次启动读数 | `:443: 无偏好文件时起手档位=0，期望默认 60`——起手 0 等价于"保险静默失效" |
| N14 | 把"改档位"实现成立刻生效（`SetQueryTimeoutSec` 当场把手上那一页放回可用） | `:425: 档位改到了正在跑的那一次（等了 628.482ms 就放回，应按启动时的 3 秒档）` |
| N15 | 设置侧撤掉 `persistSettings` 那一行 | `settings/query_timeout_test.go:96: 持久化后的值=60，期望 30`（内存改了、文件没改） |
| N16 | 设置侧撤掉下发那一行（保留落盘） | `:93: 下发给查询模块的值=60，期望 30`——N15／N16 各红一句，说明"写文件"与"通知视图"没被混成一句话 |
| N17 | 档位标签与值脱钩（`{120, "2 分钟"}` 写成 `"3 分钟"`） | `:69: 档位 120 秒的标签="3 分钟"，期望 "2 分钟"` |
| N18 | 默认档从表里挪走（`{60, "60 秒"}` 换成 `{45, "45 秒"}`） | `:36: 未知档位=0，期望回落默认 60`——**回落落到了第 0 档「不超时」**，正是那两条"必须在表里"的断言要盯的形状 |
| N19 | 删掉设置树里 `layoutTreeLeaf(nodeQueryTimeout)` 那一行 | **既有 5 条全绿**，只有新加的源码扫描那条红：`:183: nodeQueryTimeout 在树里排了 0 行，期望恰好 1 行` |

**N18 与 N19 各留下一条规矩**：

- 档位表里那一档 60 刻意写成**字面量**而不是 `config.DefaultQueryTimeoutSec`。为这条补了一处变异实测：
  把 `{60, "60 秒"}` 改成 `{config.DefaultQueryTimeoutSec, "60 秒"}` 之后**全族绿**——常量改成多少表里就是多少，
  "默认档必须在表里"那条断言就成了恒绿废话。这条实证写进了 `global_settings.go:407-409` 的注释。
  同一型恒绿在 `WithDefaults` 上也撞了一次：只删 `WithDefaults` 里补 nil 那一行**全绿**，
  因为 `EffectiveQueryTimeoutSec` 自己还兜着 nil——两道兜底各摘一道行为不变，闸门钉的是合起来的读数（如实记下，不补假证据）。
- **N19 是本批补出来的一条覆盖面空洞，而且不属于本批**：详情页的分组标题、节点标题与面包屑全来自
  `groupOfNode`／`selectedNodeTitle`／`selectedNodeHint` 这三个 switch，**把树里那一行删掉一个字都不会变**——
  熔断行数（§6.10）与监控采集间隔（§6.16）的既有闸门同样是这个形状。补的 `TestDatabaseGroupLeavesAllHaveTreeRows`
  扫源码要求那一组三个叶子各排恰好一行、且落在数据库组与下一组之间。代价写在注释里：它认的是字面写法，
  改调用签名会红在这里（红得明白，不是恒绿）。

**一条夹具教训（本轮撞的）**：`newPage` 把新页签插到 `v.pages` 的**队首**并激活下标 0（`view.go:2522`），
所以 `TestLateResultAfterTimeoutStaysSilent` 里"另一页上的正对照"若按下标取 `v.pages[len-1]`，
拿回来的正是刚被超时放回的那一页——两条闸门读写同一个结构体，红一句"页 0 被迟到的回投改写"，
而生产代码一个字没错。修法是取新页一律经 `v.currentPage()`，并加一条 `second == first` 的前置守卫把它钉住
（同型坑见 `gio-pointer-hit-test-invariant` 那条记忆里"夹具交出活 `v.pages`"一节）。

**shell 那一行接线为什么不补闸门**：`internal/ui/layout/monitor_interval_test.go` 的先例是"NewShell 里注册时
立即下发一次"必须验，因为那两个监控页当时**不自己**读偏好。本项不同——`View` 起手就读偏好（`view.go:407`，N13 红），
所以在 shell 层再断"NewShell 之后读数正确"是**恒绿**的（回调丢了也有那条读数顶着），钉不到接线。
链路改成两条各自可归因的闸门：设置侧 `TestQueryTimeoutSelectPersistsAndNotifies`（改了会下发）＋
执行侧 `TestNewViewTakesTimeoutFromPreferences` 与 `TestTimeoutSettingOnlyAffectsNextRun`（下发进来真的生效）。
为此一度加过一个导出的 `QueryTimeoutSec()` 读数器，**已撤**——没有可归因的消费者就留死代码。

**§8.3 全量实跑（2026-09-27，本轮重测）**：`gofmt -l internal cmd` 无输出；
`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿、0 失败**（`sql_query` 64.9s、`ssh_terminal` 52.0s、`settings` 19.0s）；
`go vet` windows/amd64 与 windows/386 各**实测 exit=0、输出 0 字节**；
`go run ./cmd/themecheck` **116 项 PASS / 0 FAIL**，图张数按"temp 目录里本次新写入的 png 实数"数得 **22**
（23 个新文件里剔掉一个上一轮留下的 `marker.png` 标记文件）。**本批净增 0 项像素断言／0 图**，因果与 §6.20.6 同一句：
这一族没有新控件——超时改的是回调与档位，屏幕上多出来的只有状态栏那句话，而那句话在 `len(v.pages)==0` 的空态里不排版。

**版本号仍未动**：`internal/version/version.go` 停在 `1.16.0+ui`；按待拍 ⑤，第二批（本项＋事务与会话＋#3 便宜那一半）
合并的那一次交付才是 `1.17.0+ui`，改号与构建同一笔。
**本批一次真库都没连过**：黑洞 TCP 端口（只 `Listen` 不 `Accept`）＋真驱动造"真的还在跑"，不猜凭据、不碰任何真实库。
实机要验的四条（真实慢查询到点之后服务端会话是否还在、`不超时`档在真库上是否还挂死、改档位是否只影响下一次点击、
MSSQL／PG 拨号期不认 ctx 时那句文案读不读得懂）见 §10.3 同日那条，**都不需要凭据**。

#### 6.20.8 第二批②「页签保持连接」落地记录（2026-09-27，**代码与闸门已落，随 `1.17.0+ui` 出产物**）

**范围＝§6.20 表第 1 行的「会话连接」那一半 ＋ 待拍 ② 已定形态**：每页签独占一条物理连接、默认 10 分钟空闲回收、
页签上显示服务端那个编号。起点是取证那一行钉的形状——`executeQuery` 每次点「执行」都 `sql.Open` → `Conn` → 出函数
`Close()`，于是 `#temp`／`CREATE TEMP TABLE`／`ALTER SESSION SET NLS_*`／`SET DATEFORMAT` 这类**会话级状态跨点击留不住**，
每次执行重新登录一遍，而想按服务端会话去查自己那条连接时**没有一个可报的数字**。

**事务模式（用户显式 BEGIN／提交／回滚）不在这一批**，理由写在 `session.go:39-41`：它要在工具栏那排加动作按钮，
而排布只有真机能判（§6.20.7 实机第 ③ 条同一条理由）。这一批把它的前提做出来——会话级回滚安全网＋"一条连接、一个可报名字"。
**同日下一批已经补上这一档，落地记录见 §6.20.9**：上面这两句是本批当时的口径，不是当前状态。

**四条口径**（1:1 对应待拍 ②，第 3、4 条是落地时补的）：

1. **一个页签一条物理连接**，与执行状态一样按页签存（§6.20.3 那次「状态搬家」是它的前置）。切页签、改 SQL、反复执行
   都不重拨；**换资产、换连接类型、改连接串、换目标库/Schema、换驱动**才重拨（`matches` 那五项）。少任何一项的症状都是
   "查询发到一条不是用户以为的那条连接上"——比不重拨更坏。
2. **没有执行的时候才计时**：空闲满一个档位才回收，正在跑的那一条不会被回收手掐断。这是"现场挂着五六个页签、
   而按院采购的许可可能按会话计数"与"临时表要跨点击活着"之间的折衷，两头都在设置里给得出话。
3. **失败的那一次不留会话**：取消、超时、执行报错三种收尾都把会话关掉，下一次点执行重拨。**理由不是省事**——
   ctx 取消之后 `database/sql` 把那条专用连接判死还是留着**取决于驱动**，而本批一次真库都没连过、验不了；
   用一次重拨换掉"第二下点执行报 broken pipe"。
4. **「不保持」（idle=0）就是本项之前的行为**：每次执行结束断开，残余事务由服务端随断连回滚。留着这一档是因为
   持久会话不是纯收益，现场要能一句话关掉它。

**改了什么（生产代码，八处）**：

| 位置 | 改动 |
|---|---|
| `sql_query/session.go`（新，467 行） | `pageSession` ＝一条页签独占的 `*sql.Conn`。身份五项（driver／**DSN 摘要**／资产名／连接类型／作用域，`:57-61`）、`matches:98`、`sessionFor:126`（**只在 UI 线程**写 `page.sess`）、`borrow:158`（必要时拨号＋切作用域）、`giveBack:206`（`keep=false` 直接关；`keep=true` 先发安全网再挂回收）、`armIdleLocked:260`、`closeLocked:285`、`dropSession:314`（**`TryLock` 拿不到就只落 `closing` 标记**）、`dropPageSession:337`、`dropAllSessions:346`、`sessionIdentity:357`（只读原子）、三份方言 SQL（`sessionIdentitySQL:372`／`sessionGuardRollbackSQL:416`／`sessionIDLabel:429`）、`withSessionConn:451`（`sess==nil` 就退回 `withScopedConn` 那条旧路） |
| `view.go:130`、`:291-294`、`:416`、`:620-632`、`:675`、`:851+853`、`:988+993`、`:2760` | 页签长出一个 `sess` 字段；档位字段＋启动读偏好；`SetSessionIdleSec` **只写内存字段**（改档不断活会话，见下）；`Shutdown` 里 `dropAllSessions()`；`runQuery` 在**点下去那一刻**取会话、把指针当**协程参数**传进去（不是让协程回头读页签字段）；`executeQuery` 改走 `withSessionConn`；`closePage` 摘掉这一页的会话 |
| `exec_plan.go:241+243`、`:278+280` | 「执行计划」与「执行」**共用同一条会话**（同一条 `sessionFor`、同一份 `withSessionConn`）。只接一边就是"点了计划、临时表没了" |
| `sql_toolbar.go:85-92` | 那一格尾部加**服务端编号**，且**只在读得到时出现**：没执行过、「不保持」、或问编号失败 ⇒ 整段不画（原样是本批之前那句「行 1, 列 1 ｜ UTF-8 ｜ T-SQL」） |
| `config/appsettings.go:63-67`、`:162-164`、`:292-303`、`:435-445` | `SessionIdleSec *int`（**指针**：显式 0＝不保持、nil＝没设置过，与超时／行数同因）、`WithDefaults` 补 nil、`EffectiveSessionIdleSec()`（nil 与负数一起回落默认档）、`DefaultSessionIdleSec = 600` 与 `SessionIdleOff = 0` |
| `settings/global_settings.go:58-60`、`:135`、`:191-192`、`:248`、`:456-506`、`:628-629`、`:645-657`、`:779`、`:1125-1126`、`:1163-1168`、`:1178-1190` | 树节点、归组、标题「页签保持连接」、面包屑、六档表（`不保持／1 分钟／5 分钟／10 分钟／30 分钟／1 小时`，**10 分钟那一档写的是字面量 600**）、从偏好回灌、下发给查询模块（与行数／超时共用 `notifyQuerySettings`）、树里那一行、详情页那一行 |
| `settings/view.go:205`、`:230`、`:366-367`、`:437-445` | 下拉字段、回调字段、初始化与宽度、`SetSessionIdleChanged`（**注册时立即下发当前值**） |
| `ui/layout/shell.go:153` | `settingsView.SetSessionIdleChanged(queryView.SetSessionIdleSec)` 一行接线 |

**四处写法值得单独钉**：

- **UI 线程一律不许排队等那把拨号锁**：`mu` 里做 `sql.Open`＋`Conn`，而 §6.20.3 实测 MSSQL／PG 对黑洞端口的预登录
  拨号 **5 秒不响应 ctx**。工具栏每帧要读编号、关页签与 Shutdown 要碰这条会话——它们若去抢那把锁，症状不是
  "这一页还在连"而是**整个窗口钉住**，且 nobody knows how long。所以界面上要读的两样走原子：`id`（编号副本）、
  `closing`（"已经没人认领了，拿到锁就关"）、`closed`；`dropSession` 用 `TryLock`，拿不到就只落标记，
  由 `borrow`／`giveBack` 在收尾时按它把连接放掉。**代价说清**：读到旧编号的最坏结果是那一格晚一帧，而这是
  一次拨号与一整个窗口之间唯一能付的价。
- **安全网只在「保持」那一档发**，且**排在用户那句之后**（`TestGuardRollbackSentAfterKeptRun` 断的是整段发出序列，
  不是计数——计数看不出发反了）。三家各一句：MSSQL `IF @@TRANCOUNT > 0 ROLLBACK TRANSACTION`，
  MySQL/PG/Oracle 裸 `ROLLBACK`。**只有 MSSQL 要包判据**：没有活动事务时裸 `ROLLBACK TRANSACTION` 报 **3903**，
  那会把一次**已经成功**的执行拖成收尾失败。错误一律不看（`execGuardLocked`），因为它只是条"如果开着就收掉"的保险。
- **DSN 不留原文**：`sessionDSNHash` 取 `sha256(driver ‖ 0x00 ‖ dsn)`，日志键只到摘要前 8 位（`sessionKey`）。
  这一族里连接串本来就会被存进字段、被拼进日志，而它带口令。
- **问编号那一句挑的是只读本会话的那一族写法**（`@@SPID`／`CONNECTION_ID()`／`pg_backend_pid()`／
  `SYS_CONTEXT('USERENV','SID')`）：**刻意不查** `sp_who`、`v$session`、`pg_stat_activity`、`sys.dm_exec_sessions`
  ——那几样要额外权限、且未必读得到自己。现场常用的只读账号读不到时的行为是**那一格整段不出现**，
  而不是把一次正常执行说成失败（`TestIdentityQueryFailureStillKeepsSession`）。

**闸门净增 35 条**（新文件 `sql_query/session_test.go` 1,159 行、新文件 `settings/session_idle_test.go` 157 行，
外加 `config/appsettings_test.go` 的一条与 round-trip 里的一处加断言）：本包 PASS 232→**261**（29 条，其中
`TestSessionRedialsWhenIdentityChanges` 带 5 个子用例）、settings 66→**71**（5 条）、config 46→**47**（1 条）、
全仓 top-level（PASS+SKIP）798→**833**。三层：

- **纯函数 6 条**：三份方言 SQL 各一条（问法、安全网、标签叫法）、摘要不可逆且不含 DSN 片段一条、
  `matches` 五项逐条＋关掉的不再可复用一条、日志键不含 DSN 一条。
- **白盒／资源 12 条**：一页一拨、五种身份变化各重拨一次、失败与取消各掉一条会话、「不保持」走一次性旧路、
  空闲到点关闭、**回收不许掐正在跑的那一条**、档位为 0 时不许挂出立刻到点的计时器、安全网在序列里的位置、
  忙时 drop 只落标记、问编号失败仍保留会话、作用域失败掉会话。
- **跨帧点击链路与线程纪律 17 条**：点「执行」与点「执行计划」各自在**点击那一刻**认领会话（含「不保持」那一档
  不给认领）、两条路径共用同一条、工具栏那格显示与不显示的三种形状、`sessionIdentity` 与 `dropSession`
  **不抢那把拨号锁**（两条各断一个 200ms／2s 的时间墙）、关页签摘会话、`Shutdown` 收全部、
  改档位不断活会话、`NewView` 起手读偏好，加设置侧的落盘＋下发、回灌、整页排版、默认档与「不保持」在表里。

**本轮最值钱的一条：一道"看起来在测、其实什么都没测"的闸门**（这是夹具的错，不是实现的错）：
`TestIdleReaperSkipsBusyRun` 原本的形状是"挂一个短档位 → 让一次执行堵在黑洞上 → 等到点"，实测**两处变异全绿**
（`reaper-ignore-busy` 撤掉 `if s.busy` 那道判断、`reaper-no-rearm` 撤掉重排队那一行）。根因读代码才看见：
**计时器只在 `giveBack` 里挂**，所以一次从没成功过的执行**根本不会挂表**，`if s.busy` 那一段**永远走不到**。
修法是把夹具改成两段——第一段成功收尾（这才挂上表），第二段才是堵着的长跑——改完 `reaper-ignore-busy`
立刻真红：`session_test.go:706: 正在跑的那一条被空闲回收掐断了（会话被标成已关闭）`。
同一次变异还顺手证伪了自己写的代码：`if s.busy { armIdleLocked(); return }` 里那句**重排队不承重**，
因为执行结束时 `giveBack` 一定会重新挂表（保持）或把连接关掉（不保持），在这里再挂一个只是把一次长跑变成
每档一次的空转 ⇒ **那一行删掉**，注释改成"什么都不做"的真理由。**记这一条的判据**：证"回收不许掐正在跑的"
必须让**上一次**先挂上表，而"重排队"在这个形状里是死代码。

**负对照二十五处真跑**（每次只改一个点位，跑完写回原文；下面每条红字都是**本轮**原始输出）：

| # | 变异 | 红在哪 |
|---|---|---|
| N1 | 「不保持」那一档也建会话（`sessionFor` 少了 `SessionIdleOff` 那半句） | 两条同时红：`session_test.go:639: 「不保持」两次的拨号数=1，期望 2（每次一条）`、`:1103: 「不保持」那一档也给页签挂了会话对象` |
| N2 | `matches` 去掉资产名那一判 | `:557: 换资产 之后拨号数=1，期望重拨成 2（旧连接被当成可复用的了）` |
| N3 | 去掉连接类型那一判 | `:557: 换连接类型 之后拨号数=1…` |
| N4 | 去掉作用域那一判 | `:557: 换目标库 之后拨号数=1…` |
| N5 | 去掉 driver 那一判 | **全绿**——见下面那段解释 |
| N6 | 复用判断不看 `closed` | `:452: 已经关掉的会话又被认作可复用（症状是拿一条已释放的连接去执行）`＋`:592: 下一次执行失败: sql: connection is already closed` |
| N7 | `giveBack` 不按 `closing` 标记放掉 | `:796: 执行收尾时没按标记把连接放掉，服务端留下一条没人认领的会话` |
| N8 | `giveBack` 忽略 `keep=false` | `:585: 执行失败之后服务端还挂着 1 条连接（下一次点执行会撞状态不明的旧连接）` |
| N9 | `borrow` 开头不看 `closing` | `:980: 带着「该关了」标记的会话仍交出连接` |
| N10 | 安全网不发（`_ = guard`） | `:511: 安全网发了 0 次，期望每次成功收尾各一次`＋`:754: 安全网发了 0 次…：留着的事务带锁没人收，或每次多付一个往返` |
| N11 | MSSQL 安全网退化成裸 `ROLLBACK` | `:356: MSSQL 的安全网缺 @@TRANCOUNT 判据: "ROLLBACK"（裸 ROLLBACK 在无事务时报 3903）`＋`:757: 发出去的 ROLLBACK 次数=0，期望走的是带 @@TRANCOUNT 判据那一句` |
| N12 | 回收回调不看 `busy` | `:706: 正在跑的那一条被空闲回收掐断了（会话被标成已关闭）`（**这一条是本轮修好夹具之后才红的**） |
| N13 | `armIdleLocked` 接受 0 秒档 | `:734: 档位为 0 时挂出了一个立刻到点的计时器，正在用的连接被自己关掉` |
| N14 | `closeLocked` 不清编号副本 | `:673: 会话回收后工具栏还画着编号 "mssql"/"57"：那是指向不存在对象的号码`＋`:1047: 会话已关却还画着编号: "行 1, 列 1 \| UTF-8 \| T-SQL \| SPID 57"` |
| N15 | 读编号改成抢那把锁 | `:944: sessionIdentity 等在一把拨号占住的锁上：整个窗口会因此钉住` |
| N16 | `dropSession` 用 `Lock` 而不是 `TryLock` | `:969: dropSession 被拨号那把锁堵死了` ＋ `panic: test timed out`（这一条的红**是时间墙而不是取值**，见下） |
| N17 | `dropSession` 忙时不返回 | `:789: 正被一次执行用着的连接被当场关掉（另一头正在读它）` |
| N18 | 问编号时只接 `string` | `:519: 工具栏该读到 MSSQL/57，got "mssql"/""（整数扫描到 any 再 fmt.Sprint 那条通路断了）`——**MSSQL 的 `@@SPID` 回的是整数**，只接 `string` 就是"永远读不到、而且不报错" |
| N19 | `keep` 判据不看 `ctx.Err()` | `:620: 取消之后服务端还挂着 1 条连接：被掐断的那条状态不明，下一次执行会撞上它` |
| N20 | 一次性旧路被摘掉（`withSessionConn` 里 `nil` 直接报错） | `:635: 第 1 次执行失败: sql: connection is already closed` |
| N21 | 复用路径每帧重发作用域 | `:502: 作用域那一句发了 3 次，期望只在拨号后发一次（复用路径每次多付一个往返）` |
| N22 | `NewView` 不读偏好（写死默认常量） | `:1151: 显式「不保持」没读进来，起手档位=600` |
| N23 | `runQuery` 不认领会话 | `:1082: 点「执行」没给这一页认领会话（会话模式在真实点击路径上没接上）` |
| N24 | `runPlan` 不认领会话 | `:904: 点「执行计划」没给这一页认领会话（计划与执行各走一条连接）` |
| N25 | 工具栏读的是 `nil` 页签 | `:1039: 工具栏没画会话编号: "行 1, 列 1 \| UTF-8 \| T-SQL"` |

**N5 是全族唯一一条实测全绿的变异，而且它证的是注释里那句话**：把 `matches` 里 `s.driver == driver` 摘掉，
五条子用例一条都不红——因为**驱动名本来就在摘要里**（`sha256(driver ‖ 0x00 ‖ dsn)`），换驱动必然换摘要。
于是这一判在功能上被摘要**完全覆盖**。那一行**留着**，但注释不许再把它写成独立判据：它是五项里最便宜的一次比较，
去掉它省不下任何东西、却让"driver 不在摘要里"那种改动失去防御。**这条绿不是没测，是覆盖了两次**——
与 §6.20.7 那三条绿同一口径记账（当时能删的两条已删，剩下这条删不得）。

**N16 的红形状值得单记**：它不是"值不对"，是**这条闸门跑不完**（`panic: test timed out after 60s`）。
一个只断取值的服务在"锁被占住"这件事上会永远挂在那里，所以夹具必须自带时间墙（`select` 加 `time.After(2s)` 先
`t.Fatal`），红字才落在「dropSession 被拨号那把锁堵死了」这一句上，而不是落在 Go 运行时的 goroutine 堆栈上。

**一条实现教训（本批撞的）**：`TestClickPlanTakesSessionAtClickTime` 的第一版断的是"取计划失败之后会话应当被丢掉"，
**实测红**——但那不是产品缺陷：一次**拨不通**的会话既没挂计时器也不持任何资源，留着它只为下一次点击省一次
`sql.Open` 的构造。第一版把"失败的执行不留会话"（口径 3，说的是**已经拨通之后**的失败）错读成了"拨号失败也要撤认领"。
改成钉两件事：点击那一刻真的认领了会话（`page.sess != nil`），以及**拨不通之后页签上仍是同一条空壳会话、
那一格不画编号**。口径 3 的真正落点在 `giveBack`，由 N7／N8／N19 三条变异钉住。

**shell 那一行接线为什么不补闸门**：与 §6.20.7 同一条理由，且这里更硬——`View` 起手自己读偏好
（`view.go:416`，N22 会红），所以在 shell 层断"NewShell 之后读数正确"是恒绿的（回调丢了还有那条读数顶着），
钉不到接线本身。链路拆成两条各自可归因的闸门：设置侧 `TestSessionIdleSelectPersistsAndNotifies`（改了会下发）＋
执行侧 `TestNewViewTakesSessionIdleFromPreferences` 与 `TestIdleSettingChangeDoesNotDisconnectLiveSession`
（下发进来真的生效、且只影响下一次挂表）。

**§8.3 全量实跑（2026-09-27，本轮重测）**：`gofmt -l internal cmd` 无输出；
`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿、0 失败**（826 条 PASS ＋ 7 条 SKIP，
`sql_query` 68.5s、`ssh_terminal` 51.4s、`settings` 19.1s）；`go vet` windows/amd64 与 windows/386 各实测 exit=0、
输出 0 字节；`go run ./cmd/themecheck` **116 项 PASS / 0 FAIL**，图张数按"temp 目录里本次新写入的 png 实数"数得 **22**。
**本批净增 0 项像素断言／0 张图**，因果与 §6.20.6／§6.20.7 同一句：这一族没有新控件——屏幕上多的只有工具栏
那一段编号，而它长在 `layoutSQLToolbar` 里，`len(v.pages)==0` 时整条工具栏不排版，themecheck 恰好停在空态；
设置树里那一行也不在像素夹具的覆盖面里。

**版本号仍未动**：`internal/version/version.go` 停在 `1.16.0+ui`；按待拍 ⑤，第二批合并的那一次交付才是 `1.17.0+ui`。
**本批一次真库都没连过**：记录型假驱动（记账发出次序、活的服务端连接数、可指定某一句失败）＋黑洞／已关闭的 TCP 端口
＋进程内 `input.Router`。会话级状态（临时表、真库 SPID）离线**结构上就碰不到**，六条实机判据全在 §10.3 同日那条，
其中第 ①②③④ 条需要现场至少一条真连接。
**基线同源、本批未动**：`db_ops_studio` 里 `pageSession`／`sessionFor`／`SessionIdle` 三个词零命中（本轮实 grep），
`executeQuery` 仍是每次开一条、跑完关掉，回补要连整份 `session.go` 一起搬，**回补需另行授权**。

#### 6.20.9 第二批③「事务模式」落地记录（2026-09-27，**代码与闸门已落，随 `1.17.0+ui` 出产物**）

**范围＝§6.20 表第 1 行剩下的那一半**：§6.20.8 把前提做齐了——一条页签独占的物理连接、一个服务端给的编号、一句会话级
回滚安全网——这一批把它接成三个用户点得动的动作：**开始事务／提交／回滚**。改一批数据、看一眼结果、再决定要不要留下它。
§6.20.8 末尾那句"它要在工具栏那排加动作按钮，而排布只有真机判得"点名的就是这一批。

**五条口径**（与 `tx_mode.go:14-29` 同源；第 3 条本轮被自己的实测改写过）：

1. **事务开在页签上，不开在窗口上**：与执行状态（§6.20.3 搬家）、会话连接（§6.20.8 独占连接）同一个落点，一次只有一层——
   不做保存点、不做嵌套、不做自动重开。多的是形状而不是省事：两套并存的"这一页有没有未提交的东西"必然过几轮长出一深一浅。
2. **begin 语句由驱动本体发**，本工具不自己拼一句方言 BEGIN（四家在这一步完全不同形，见下面第二段实测）。
3. **开着事务时执行走那条 Tx 而不是那条 conn**，两条路径共用一个 `sessionExecer` 接缝而不是两套执行器。
   **这一条的理由本轮换过**：原来五处注释写的是"走 conn 会被 database/sql 当场拒绝"，那是编的（见下一段）。
4. **开着事务时不撤会话、不发回滚安全网、不挂空闲回收**（`giveBack` 里那一段）。安全网会把用户正攒着的那批改动当场吐掉；
   回收掐掉带事务的连接等于悄悄回滚，而界面上那格「未提交」还亮着——这两条都是现场没法事后追查的形状。
5. **begin／提交／回滚都不可取消**，且**目标变更时拒绝而不是换连接**：COMMIT 发出去之后再掐它，结果是不可知的；
   把"未提交的那一批"换到一条新连接上就等于回滚。两边都把话说清，不静默。

**本轮最值钱的一条：注释里那条"SDK 会报错"的理由是编的，被一次本机实测推翻**。
`session.go`／`script_exec.go`／`tx_mode.go`／`tx_mode_test.go` 里五处写着"事务开着时走 conn 会拿到
`sql: Conn has pending transaction; connection is locked to disallow query`"——**这个错误串在 Go 1.20 的
`database/sql` 里根本不存在**（对 `$HOME/sdk/go1.20/src/database/sql/sql.go` grep 该句：命中 0）。用一台只回
`driver.ErrBadConn` 的记录型假驱动在本机量了三轮（不联网、一次真库都没连）：

- **走 conn 不报错**：开着 `*sql.Tx` 时 `Conn.ExecContext` **成功返回**，语句照发到同一条物理连接上（驱动侧记账看得见那一句）。
  原注释说的"会被拒绝"方向是反的——这条路上**没有任何东西挡你**。
- **`Conn.Close()` 在未结束的事务上会永久堵死**：`Conn.BeginTx`（sql.go:2069）把 `closemuRUnlockCondReleaseConn`
  交给那条 Tx 当 release 函数，于是 `grabConn`（sql.go:1958-1964）取的那把 `closemu` **读锁活得跟事务一样长**；
  `Conn.close`（sql.go:2085-2099）CAS 完 `done` 就阻塞在 `closemu.Lock()`。实测 2 秒不返回、驱动侧一个字节都没收到，
  之后再 `tx.Rollback()` 才成功。⇒ **回滚是解开那把锁的那一步**，不是"顺手清理一下"。
- **这才是口径 3 的真症状**：把用户那一句走 conn，一旦那一句被驱动判死（点「停止」、超时看门狗、断线），
  那一次 `Conn.ExecContext` **永远不返回**（实测 3 秒仍在堵）：执行协程泄漏、页签停在「执行中」回不来，
  而此后每条收尾路只拿到 `sql: connection is already closed`。同一句走 `Tx.ExecContext` 立刻返回
  `driver: bad connection`，事务自己结束、连接放得掉（Tx 有自己的 `closemu`，sql.go:2228，不受那条 conn 的堵死影响）。
  **所以这一族撞的是 §6.20.3 记过的同一个形状**——"页签停在执行中"，只是这次没有任何超时能救它。
- 两条读源码读到的前提，写进注释当作代价：`DB.Close()` 只遍历 `freeConn`（sql.go:886-891），未结束 Tx 占的那条它碰都不碰，
  而 `Tx` 没有 finalizer ⇒ 关掉带事务的会话而不回滚＝**漏一条服务端会话**（按院采购的许可按会话计数，这条比内存贵）；
  `beginDC` 每次 `go tx.awaitDone()`（sql.go:1884）⇒ 每条开着的事务还挂着一个等 ctx 的协程。

**第二条实测：四家驱动在 begin 这一步完全不同形**（本轮从 go.mod 钉的四个版本源码读出来，换掉原先那句"四家各发一句 BEGIN"）：
go-mssqldb v1.7.2 走 TDS 的 **BeginXact 请求**（带隔离级 header，服务端回 `envBeginTran` 环境令牌，**没有文本语句**）；
lib/pq v1.10.9 发文本 `BEGIN READ WRITE`；go-sql-driver/mysql v1.8.1 发 `START TRANSACTION`（只读那一档才是
`START TRANSACTION READ ONLY`，非默认隔离级先 `SET TRANSACTION ISOLATION LEVEL …`）；
**go-ora v2.8.19 一个字节都不发**——`BeginTx` 只把连接上的 `autoCommit` 翻成 false 就返回一个 `Transaction`，
真正的往返在提交／回滚（TNS 操作码 `0xE`／`0xF`），且它对 ReadOnly 与非默认隔离级**直接报错**。
于是口径 2 在 Oracle 上不是"省一次抄表"而是**根本没有可拼的东西**；顺带一条产品含义要记实机：**Oracle 上点「事务」那一刻
对面收不到任何包**，界面上那格「未提交」在 Oracle 上是客户端标志位。我们传的是 `nil` TxOptions，走
`ctxDriverBegin`（ctxutil.go:97-104）时补成零值 `driver.TxOptions{}` ⇒ 恰好落在 go-ora 与 MSSQL 都不报错的那一档。

**改了什么（生产代码，六处）**：

| 位置 | 改动 |
|---|---|
| `sql_query/tx_mode.go`（新，227 行） | 五条口径的家。六句用户读得到的话（`txNeedsSessionText:37`／`txOpenStatusText:42`／`txCommitDoneText`＋`txRollbackDoneText:47-50`／`txSessionLostText:54`／`txBusyGuardText:59`／`txNoTxText:64`）、`syncTxState:72`（把会话里的真值**抄**回页签）、`txTarget:85`（守卫顺序只有一处真值：先答"没有资产"、再答"连接信息读不出来"、最后才碰连接）、`beginTxMode:112`、`commitTxMode`＋`rollbackTxMode:165-166`、`finishTx:170`、`txEndingText:212`、`txEndFailureText:221` |
| `session.go` | `pageSession` 长出 `tx *sql.Tx`（`:82`，只在 `mu` 里读写）与 `txOpen atomic.Bool`（`:87`，界面每帧读的那一份）；执行接缝换成 `sessionExecer:113`（`*sql.Conn` 与 `*sql.Tx` 都满足它）；`borrow:205` 在事务开着时交出 Tx；`ensureLocked:229` 从 `borrow` 里拆出来，只为让 `beginTx:294` 在**同一把锁**里接着发 BeginTx（`borrow` 自带锁，事务侧再调一次就是自死锁）；`endTx:332`／`endTxLocked:341`（失败⇒`closeLocked("tx_end_failed")`，成功⇒重挂回收表）；`txActive:377`、`txStateOf:387`、`txGuardRefusal:400`、`sessionIdentityConflict:190`；`giveBack:408` 里事务那一段 `:424-441`；`reap:503` 的 tx 让路；`closeLocked:524` 按有无事务分派 `go releaseTxSession:576`（**异步**：同步回滚会把 UI 线程堵在那把 `closemu` 上） |
| `view.go:131-144`、`:175-185`、`:428-430`、`:499-503`、`:885-888`、`:917` | 页签长出 `TxOpen`／`TxBusy` 两份可见副本（分开而不是合成一个枚举：提交失败那一路要清 `TxOpen` 就得先记住"我原来在忙"）；三颗 `components.ButtonText` 建好接线；「执行」那颗的换目标守卫排在 `sessionFor` **之前**（口径 5），执行回投里 `syncTxState` |
| `exec_plan.go:236-239`、`:265`、`:288` | 「执行计划」同一道守卫、同一次 `syncTxState`、同一条 `withSessionConn`——只接一边就是"点了计划、事务里那句没跑" |
| `sql_toolbar.go:46-64`、`:99-115` | 同一屏只画一到两颗：没开事务是「事务」，开着时它**换成**「提交」「回滚」，不是并排长三颗。状态栏那一格的事务段排在会话编号**前面**，且忙档报「事务处理中」而不是「未提交」 |
| `script_exec.go:660-678` | 三个执行器的参数类型从 `*sql.Conn` 换成 `sessionExecer`——换参数类型就让"发在连接上"与"发在事务里"共用同一份实现，而不是并出第二套 |

**三处写法值得单独钉**：

- **`beginTx` 收两个 ctx 不是手滑**：`ctx` 只管拨号那一段（§6.20.3 实测黑洞端口上 5 秒不认账的那一段），`liveFor`
  会成为这条 Tx 自己的 ctx 而 `Tx` 没有换 ctx 的方法——一次定终身。传"这一次点击"那条的话，症状是**每次点「提交」都拿到
  `context canceled`**（begin 协程一结束它就随 `defer cancel` 作废，而 `Tx.Commit` 第一件事就是查它：sql.go:2246-2253）。
  调用方给 lifecycle ctx，含义是"活着直到退出程序"。
- **`TxOpen` 是"抄"回来的，不是"记"下来的**：事务结束有四条路（提交、回滚、会话被关掉、那次执行连带把会话放掉），
  逐条去改页签字段必然漏一条，漏掉那条画出来的就是一格指着已结束事务的「未提交」。所以每次回投都从原子的 `txActive()`
  读一次（`syncTxState`）。少一处真值，也少一类"界面比服务端乐观"的缺陷。
- **三颗按钮一颗都不置灰**：禁用态的 `IconButton`／`Button` 照样登记命中区（memory 里那条老账），灰掉等于把 §6.20 第 2 项
  刚修掉的"点了没反应也没一句话"再犯一遍。所以每一句拒绝都有话：`txBusyGuardText`（上一个动作还在路上）、
  `runningTabGuardText`（这一页正跑着查询——与「执行」「执行计划」同一句常量，抄三份就会过几轮改出一深一浅）、
  `txNeedsSessionText`（「页签保持连接」选了「不保持」）、`txGuardRefusal`（目标换了先收尾）。

**闸门净增 19 条**（新文件 `sql_query/tx_mode_test.go` 727 行）：本包 top-level PASS 261→**280**（`-v` 连子用例 358 条、
SKIP 6 条不变），settings 71→71、config 47→47（**这一批一个新设置项都没加**，事务模式吃的是 §6.20.8 那档「页签保持连接」），
全仓 top-level（PASS＋SKIP）833→**852**。三层：**纯函数 3**（那一格的三档与"忙压过未提交"、四句文案各自说得出自己的结局、
工具栏那一段是追加而不是替换）＋ **白盒／资源 11**（开事务不许多拨一条且 begin 出自驱动本体的 `BeginTx`、语句交出的是
`*sql.Tx` 且与 begin 同一条物理连接、收尾不发安全网、失败那一次不撤会话、回收不许掐带事务的连接、提交与回滚各发自己的动词、
Begin 失败只清标记不撤会话、收尾失败作废这条会话、关掉带事务的会话先回滚再关连接、`sessionIdentityConflict` 两半都要判）
＋ **跨帧点击链路 5**（档位「不保持」时点那颗要答话且不拨号、协程在路上时重复点击被挡、别的页签在跑时不许点、
点下去之后那一排换成「提交」「回滚」、`syncTxState` 从会话抄）＝ 21 条 PASS（含 2 个子用例）。

**成功路径为什么只能在白盒**：`(*View).buildDSN`（`view.go:752`）把驱动名钉死在四家真驱动上，记录型假驱动进不了点击链路。
所以五颗点击闸门只钉"守卫真的接在那颗按钮上"，"发出去的是哪一句、连接还剩几条"由白盒钉——这条边界写在每条点击闸门的抬头里，
不含糊成"整族都走真链路"。

**负对照十一处真跑**（每次只改一个点位，跑完逐字节还原；下面每条红字都是本轮原始输出）：

| # | 变异 | 红在哪 |
|---|---|---|
| M1 | `borrow` 事务开着时仍交出 conn（口径 3） | `tx_mode_test.go:226: 事务开着时交出去的是 *sql.Conn，不是 *sql.Tx：那一句落在 Tx 的簿记之外，见 sessionExecer` |
| M2 | `giveBack` 里事务那一段不提前返回（口径 4） | 四条同时红：`:260: 事务开着时收尾发了 1 句回滚（安全网或驱动回滚）: [USE [gate]; SELECT @@SPID … IF @@TRANCOUNT > 0 ROLLBACK TRANSACTION]`、`:285: 执行失败之后「未提交」灭了，而事务还在服务端等着回滚`、`:288: 失败那次还发了回滚 1 句: [… /*tx*/ ROLLBACK]`、`:295: 重拨了（拨号数=2）：换连接等于回滚` |
| M3 | 空闲回收不给带事务的连接让路（口径 4 另一半） | `:313: 空闲回收掐掉了一条带未提交事务的连接：服务端把用户改的东西吐掉了，界面上那格「未提交」还亮着` |
| M4a | 关掉带事务的会话时不发回滚 | `:452: 带事务的会话没放掉连接（服务端挂着 1 条）：那条会话会挂到进程退出为止`（3.01s） |
| M4b | `releaseTxSession` 两行换序（先关连接再回滚） | **同一条** `:452`（3.02s）——见下面那段边界 |
| M5 | 「执行」那颗的换目标守卫整段删掉 | `:714`＋`:717`＋`:720`，且只有「执行」子用例红、「执行计划」子用例 PASS |
| M6 | 换目标守卫挪到 `sessionFor` 之后（次序才是这条的覆盖面） | **与 M5 输出逐字节相同**（同样三条、同样的子用例形状）——见下面那段边界 |
| M7 | 「执行计划」那颗没有换目标守卫 | 同三条但**只有「执行计划」子用例红**，且 `:714` 期望的是「…再取执行计划」 |
| M8 | `beginTx` 成功却不登记 `txOpen`（那一格永远不亮） | `:194: beginTx 成功却没把「未提交」点亮`＋`:197: 页签上那条会话不是刚开事务的那条`＋`:532: 会话里有事务而页签上没抄过来：那一排按钮不会换成「提交」「回滚」` |
| M9 | 提交与回滚共用同一句"正在结束…" | `:107: 「正在提交」与「正在回滚」是同一句话` |
| M10 | `beginTx` 不撤那一颗空闲计时器 | **全绿**，实跑 21 条 PASS／0 FAIL——见下面那段 |

**M4a 与 M4b 红在同一句上，这是闸门的覆盖面边界，不是运气**：`releaseTxSession` 换成"只关连接不回滚"（M4a）与
"先关连接再回滚"（M4b）在本机是**同一件事**——`conn.Close()` 在那条 Tx 结束之前根本回不来（上面第三条实测），
所以两种错法都只会红在"资源最终放不掉"这一句上，而**证不了**"回滚那一句没发出去"。要让后者可归因，得有一台
能同时观察 `Conn.Close` 阻塞与 Rollback 到达次序的驱动，那是真机的活，记进 §10.3。

**M5 与 M6 输出完全相同， likewise 要说清**：守卫被删掉与被挪到 `sessionFor` 之后，症状是同一个——那一次点击一路走下去、
`v.status` 保持空串（空串本身就是证据：`beginTabRun` 只写 `page.Status`，`v.status` 要等后台回投才动）、
旧会话被换掉。所以这四条断言钉得住"守卫必须排在 `sessionFor` 之前"，**钉不出**是哪一种错法。四条用 `Errorf` 不用
`Fatalf` 正是为此：先判状态就把测试停掉的话，读到的永远只有一条"答复不对"，看不出是被删了还是被挪后了。

**M10 是全族唯一一条实测全绿的变异，而且它证的是注释里那句话**：把 `beginTx` 里那段 `idle.Stop()` 整段撤掉，
本族 21 条一条都不红——因为到点那一次照样被 `reap` 里的 tx 判据挡住，事务结束时 `endTx` 又重挂一颗表。
于是那句 Stop **不是**一道挡得住回收的防御，它省下的只是一次空转的回调。原先 `reap` 的抬头与
`TestReaperSkipsTxSession` 的抬头都把它写成"两道各自独立的防御"（还引了 §6.20.7 那条「两条防御各配一道闸门」），
**这句被自己的绿推翻，两处已改写**成"唯一有闸门的落点是 `reap` 里那句 tx 判据"。与 §6.20.7 那三条绿、§6.20.8 的 N5
同一口径记账：绿不是没测，是覆盖别处已经测到了。

**§8.3 全量实跑（2026-09-27，本轮重测）**：`gofmt -l internal cmd` 无输出；
`go vet` 在 amd64 与 386 两条都 exit 0、零输出；`go test ./internal/modules/sql_query/ -count=1` `ok 68.991s`；
全仓 top-level PASS 845＋SKIP 7＝852、FAIL 0；`cmd/themecheck` **116 项全 PASS、0 FAIL，22 张图**（本次运行新写入
temp 的 png 实数）。**本批净增 0 项像素断言／0 张图**，因果与 §6.20.6／§6.20.7／§6.20.8 同一句且这次更硬——
这一族**真的加了三个新控件**，但它们长在 `layoutSQLToolbar`，而整条工具栏在 `len(v.pages)==0` 时不排版，
themecheck 恰好停在空态 ⇒ 三颗按钮与那一格「未提交」都不在屏上。**"三颗按钮的排布挤不挤"因此只有真机判得**，
记进 §10.3 同日那条。

**版本号**：写完这一节时 `internal/version/version.go` 仍停在 `1.16.0+ui`；第二批三小批（§6.20.7／§6.20.8／§6.20.9）
合并的那一次交付才是 `1.17.0+ui`，改号与第九节回填同笔。
**本批一次真库都没连过**：全部闸门在进程内（记录型假驱动＋黑洞／已关闭的 TCP 端口＋`input.Router` 跨帧点击），
上面那两段"实测"分别是本机 stdlib 行为与四个驱动源码，**都不涉及真库**。事务的真语义（PG 报错后的 aborted 态、
Oracle 的 autocommit、MSSQL 3903 与"事务内改 SHOWPLAN"）离线结构上就碰不到，判据全在 §10.3 同日那条。
**基线同源、本批未动**：`db_ops_studio` 里 `beginTxMode`／`txStateOf`／`syncTxState`／`sessionExecer`／`TxOpen`／
`releaseTxSession`／`pageSession` 七个词零命中（本轮实 grep，各 0 个文件），回补要连整份 `session.go`＋`tx_mode.go`
一起搬，**回补需另行授权**。

#### 6.20.10 第二批④「执行失败说清断在哪一条」落地记录（2026-09-27，**代码与闸门已落，随 `1.18.0+ui` 出产物**）

**范围＝§6.20 表第 3 行的便宜那一半**。取证时那句判断在这里兑现：语句序号、总条数、失败前成了几条，
三样**本来就在循环手里算着**，只是 `executeQuery` 的失败分支一句 `return err` 把它们连着驱动原文一起丢回调用方，
状态栏于是只剩「查询失败: mssql: ...」——十句的脚本断了，屏幕上读不出断在哪一句、前面那九句算什么。
贵的另一半（SQL 行号／列号）要的是切分器连偏移量一起交回来，**这一档没动它**，边界写在下面。

**五条口径**（第 1、2 条是这一族的承重墙，其余三条是文案判据）：

1. **载体不改写**。`statementFailure` 的 `Error()` 与 `Unwrap()` 都原样交回驱动那个错，所以既有的判断一条都不受影响：
   `withSessionConn` 收尾用的 `err == nil`（§6.20.8 口径 3：失败那一次不留会话）、超时与「停止」共用的
   `errors.Is(err, context.Canceled)`（§6.20.7 口径 2）、以及把 err 打进日志的那几处。
   把定位信息直接拼进 `Error()` 也能跑，但那一来"错误值"就变成了"界面文案"，协程里那份日志与 UI 上那一行会开始各说各话。
2. **最常见的情形一个字都不变**。单条语句与选区执行时（现场绝大多数点击），那一行与本轮之前逐字节相同——
   页脚 `MaxLines=1` 只有一行，多出来的字都要用可感的信息换。这一条不是风格要求，有专门的闸门拿旧拼法现算一遍比。
3. **编号只补"文本里没有号"的那两家，取不到就整段不出现**。不造「错误 0」（现场读起来像真编号）、不画空的 `[]`。
4. **`executed` 读 `summary.Statements`，不读 `ordinal-1`**：一旦哪天要跳过某类语句（取计划那一路已经跳过 `USE`/`SET`），
   `ordinal-1` 就开始说谎。措辞用「已执行」不用「已提交」——脚本自己写了 `BEGIN TRAN` 时，落不落盘在我们这一层不可证；
   而事务模式开着时（§6.20.9）那几条确实还在事务里，于是补一句「（未提交）」，读的是会话那份原子副本 `txActive()`。
5. **与结果集来源记账同一套 1 基序号**（§6.20.5 的 `attachStatementOrigin`）：「结果集 1 · 语句 1」与「第 2/3 条」
   必须能读成同一批，两边各数一遍迟早会飘。

**四家驱动的错误编号对照**（本轮逐个读过驱动本体，源码路径在模块缓存里，版本按 `go.mod`）：

| 驱动 | `Error()` 文本里有号吗 | 取法 | 证据 |
| --- | --- | --- | --- |
| go-mssqldb v1.7.2 | **没有**：`"mssql: " + Message` | `SQLErrorNumber() int32` ⇒ 这里补 | `error.go:26-28`、`:34-37`；结构体注释 `:8-12` 明写这一组访问器就是为了让调用方不必 import 本包 |
| lib/pq v1.10.9 | **没有**：`"pq: " + Message` | `SQLState() string` ⇒ 这里补 | `error.go:452`（`Error()`）、`:406`（`SQLState()`）；`Code` 是 `ErrorCode` 字段，文本里看不到它 |
| go-sql-driver v1.8.1 | **有**：`Error 1146 (42S02): ...` | 不补（补了就是两遍） | `errors.go:70-76` 的 `MySQLError.Error()` |
| go-ora v2.8.19 | **有**：服务端原样发回的 `ORA-00942: ...` | 不补；且 `ErrCode` 是裸字段、该类型没有任何访问器，要取就得 import 驱动的 `network` 子包 | `network/oracle_error.go:13-18` |

⇒ 所以 `databaseErrorCode` 里**没有方言分支**，只有两个访问器接口（`exec_error.go:68-88`）：这两个方法名各自只有一家驱动有，
在 MSSQL 的路上误命中 pq 那个接口的概率是零。Go 1.20 的 `database/sql` 没有 `ErrorNumber` 这类标准接口，这条先验过再写。

**改了什么**：

| 位置 | 改动 |
| --- | --- |
| `sql_query/exec_error.go`（新，126 行） | 载体 `statementFailure`（`:25-46`）、两个访问器接口与 `databaseErrorCode`（`:68-88`）、那一行文案 `executionFailureText`（`:100-126`） |
| `sql_query/view.go:1057-1067` | 失败分支的 `return err` 换成回传载体：`ordinal`／`total`／`executed`／`preview`／`code`／`uncommitted` 六样一次填齐 |
| `sql_query/view.go:919` | `v.setStatus("查询失败: " + err.Error())` 改成 `v.setStatus(executionFailureText(err))`；页签那份 `page.Status` 跟着同源 |
| `sql_query/session_test.go:79`、`:172`、`:260`、`:271` | 记账驱动多一个注入点 `failFor`／`setFailErrOn`：命中时把**驱动本体的错误类型**原样交回，不再包一层 `fmt` |

产出的四种形状（`statementPreview` 与 §6.20.5 复用同一份摘要，48 rune 上限、折叠空白、去尾分号）：

```
查询失败: mssql: Incorrect syntax near 'X'.
查询失败 [8152]: 第 2/3 条「BOOM」，前面 1 条已执行 · mssql: String or binary data would be truncated.
查询失败 [42P01]: 第 1/2 条「SELECT * FROM t」 · pq: relation "t" does not exist
查询失败: 第 3/4 条「DELETE FROM T」，前面 2 条已执行（未提交） · ...
```

**闸门：11 条新函数、17 个子用例，分四层**（`exec_error_test.go`，488 行）：

| 层 | 闸门 | 钉的是 |
| --- | --- | --- |
| 说什么话 | `TestExecutionFailureTextShapes`（8 子例） | 四种形状＋三条"刻意不说"；表里带编号的两例用**驱动本体**的错误，另有一句前置在核对「这一例写的 code 真能从 err 身上取到」 |
| | `TestSingleStatementFailureLineIsByteIdentical` | 口径 2：拿本轮之前那句拼法现算再逐字节比 |
| | `TestUnwrappedErrorFallsBackToOldLine` | 没有载体时原样说话——取计划、看源码、重命名那几族不经这个循环，一个字都不该受影响的 |
| 编号从哪来 | `TestDatabaseErrorCodeAgainstRealDriverErrors`（7 子例） | 四家各摆一个真的进来（含 `mssql.Error` **值类型**、`fmt.Errorf("%w")` 里仍能命中、`pq` 空 `Code`、网络错误），不自造同名方法的假错误 |
| | `TestErrorCodePremisesHoldOnDriverText` | 钉上面那张对照表的**四条前提**：哪天驱动把号写进文本（或反之），这里红，而那时该做的是撤掉这一处提取，不是让用户看两遍同一个数 |
| 真从循环里长出来 | `TestExecuteQueryFailureCarriesStatementPosition` | 三句断在第二句：序号/总数/已执行/摘要/不发第三句，加三条"包装不改变判断"（`Error()` 仍是原文、`errors.Is` 走得通、失败那次收尾仍不留会话） |
| | `TestExecuteQueryFailureCarriesDriverErrorCode` | 编号那一格的**接线**：服务端错误本体从驱动层注进来，要走过「驱动 → database/sql → 循环 → 载体」整条路才到得了断言 |
| | `TestStatementPositionSharesOneNumbering` | 口径 5：先跑两句都成功的读出 `Results[1].Statement == 2`，再跑同批语句的失败读出 `ordinal == 2`，两侧对一次账 |
| | `TestFailureSaysUncommittedOnlyWhileTxOpen` | 口径 4 的两头：开着事务说「未提交」且事务标记不灭（§6.20.9 口径 4），回滚完再跑一次就不再提 |
| 反面（真点击） | `TestClickConnectionFailureInventsNoStatementPosition`（2 子例） | 两条连接档位（不保持／挂着会话）各点一次「执行」再点「停止」：连接期失败不许长出「第 N/M 条」、摘要引号、「前面几条」、「（未提交）」，同时原因不能被丢掉 |
| 兼容 | `TestStatementFailureKeepsLegacyCallersHappy` | `%v` 与 `Error()` 仍是原文，`errors.Is` 走 Unwrap 链而不是文本 |

**变异电池：12 处，全部红、全部能编译、无一处 PATTERN-MISS**（脚本在 `/tmp/mut_exec_error.sh` 与 `mut_m12p.sh`，改完即复位并复核 `gofmt`／`vet`）：

| 变异 | 红在 |
| --- | --- |
| M1 失败分支退回 `return err` | 四条（`Carries…`／`…DriverErrorCode`／`…Numbering`／`…Uncommitted…`）全红 |
| M2 序号改 0 基 | 同上四条 |
| M3 `executed` 恒填 0 | 同上四条 |
| M4 不填 `code` | 只红 `…DriverErrorCode`（正是它存在的理由，见下） |
| M5 不问 `txActive` | 只红 `…UncommittedOnlyWhileTxOpen` |
| M6 不看 `preview` | 三条（含文本层） |
| M7 撤掉「只有一条就不报序号」 | `…Shapes`＋`…ByteIdentical` |
| M8 撤掉「0 条就不说前面几条」 | `…Shapes` |
| M9 `Error()` 自己编文案 | 两条（载体不再是纯委托） |
| M10 `Unwrap()` 交回 nil | 三条（含 `KeepsLegacyCallersHappy`） |
| M11 空编号也画 `[]` | 三条 |
| M12' 定位信息不看失败在哪一段、一律照「第 1/2 条」报 | **两档点击子用例都红**，输出即证据：`一条连接期失败被报出了语句定位信息（含 "第 "）: "查询失败: 第 1/2 条「SELECT 1」 · context canceled"` |

**M4 是这一族最晚补上的一条，而它红出来的只有一条闸门，这事本身要记**：主闸门注入的是 Go 错误
（`fmt.Errorf("闸门注入的失败: %s", q)`），那一格本来就该是空串，所以把 `code: databaseErrorCode(err)` 整行删掉它照样绿。
补法不是"给测试加一句断言"而是**换注入的错误本体**（`setFailErrOn` 交回 `mssql.Error{Number: 8152}`，与真库回上来的形状一致），
于是编号必须穿过整条链才到得了断言。与 §6.20.9 的 M10 同一口径记账：闸门不承重就写明，不靠加断言的条数撑场面。

**M12 的第一次落点是错的，纠正过程留在文档里**：原本要把"包装挪到会话那一层"这种错法证出来，变异点选在
`withSessionConn` 里那句 `err = use(conn)`。它编译通过、闸门全绿——**但这条不算证伪**，因为那条路上失败根本
不经过这一行：会话档的失败发生在 `sess.borrow` 里（拨号与问身份），`use(conn)` 一次都没被调用。
改到真正的出口（`runQuery` 协程里 `executeQuery` 返回之后）才有上面 M12' 那一行输出。
教训与 §6.20.9「变异不编译不算证伪」同族：**变异必须落在被测那条路径真会走到的位置**，否则"绿"证的是变异没生效。

**两处覆盖面边界，都写进代码注释而不是留白**：

1. **`runQuery` 那一句接线没有输出层面的闸门**（`v.setStatus(executionFailureText(err))` 换回旧的拼法，没有一条闸门会红）。
   根因是这条链路上取不到服务端错误：黑洞端口的失败发生在拨号，载体只由语句循环产出，于是两种写法产出的字符串
   **逐字节相同**，任何输出断言都分不开。要把这根接线钉住，得有一台会说 MySQL/PG 握手的假服务端——那是新增依赖级的事，
   本轮不做。这一格目前只有编译期与实机能证，记进 §10.3 同日那条。
2. **行号／列号仍然不可求**：切分器今天只交回裁剪后的 `[]string`（`script_exec.go` 那三个入口没变），
   这一档刻意不动它。那一半仍留在 §6.20.1 第 3 条（第三批）里，与 #6 参数化查询同批只回归一次。
   **2026-09-28 订正：这一条已经作废**——切分器现在交回 `statementSpan{Text, Start}`，那一半落在 **§6.20.11**。
   上面那句"`script_exec.go` 那三个入口没变"在当时成立，现在只有三个旧入口的**签名**没变（仍只交回文本），
   多出来的是第四颗入口 `splitSQLStatementSpansForProfile`；只有执行循环用它。

**§8.3 全量实跑（2026-09-27，收尾时按同一口径复跑了一次，两次数字一致）**：`gofmt -l internal cmd` 无输出；
`go vet ./...` 在 amd64 与 386 两条都 exit 0、零输出；
`go test ./internal/modules/sql_query/ -count=1 -v` `ok 54.147s`、**本包 top-level PASS 291**（§6.20.9 那次的 280 ＋ 本批 11 条新闸门函数，
嵌套子用例 95 条另计）；全仓 `-count=1 -v` top-level **PASS 856 ＋ SKIP 7 ＝ 863、FAIL 0、15 个包 ok**
（相对 §6.20.9 那次的 852 **净增 11 条**，与本批新闸门函数数一致）；`cmd/themecheck` **116 项全 PASS、0 FAIL，22 张图**（本次运行新写入 temp 的 png 实数）。
**本批净增 0 项像素断言／0 张图**：一个控件都没加，改的只有状态栏那一句字符串与协程里回传的那个错误值。

**版本号**：`internal/version/version.go` 停在 **`1.17.0+ui`**，而那一档**已经出过产物**（第九节补记）⇒ 本批落在它之后，
下一档交付才是 `1.18.0+ui`（改号与第九节回填同笔，按 §8.4 递增 MINOR：向后兼容的新功能）。**本轮没跑 `build.sh`，没动产物。**

**本批一次真库都没连过**：全部闸门在进程内（记账型假驱动＋黑洞端口＋`input.Router` 跨帧点击）。
上面那张四家对照表读的是模块缓存里的驱动源码，不涉及真库。真机欠的那一组记进 §10.3 同日那条：
多语句脚本撞**真**服务端错误时那一行读起来怎样（MSSQL 的数字、PG 的 SQLSTATE、MySQL／Oracle 那一遍不重复的号、
以及错误消息本身很长时被 `MaxLines=1` 裁掉哪一头）。
**基线同源、本批未动**：`db_ops_studio` 里 `statementFailure`／`executionFailureText`／`databaseErrorCode`／
`failFor`／`setFailErrOn` 五个词零命中（本轮实 grep，各 0 个文件），回补要连 `exec_error.go` 与 `view.go` 那两处一起搬，
**回补需另行授权**。

#### 6.20.11 执行失败报出 SQL 行号／列号（2026-09-28，**第三批①，随 `1.18.0+ui` 出产物**）

**范围**：§6.20.1 第 3 条那句「贵的另一半」——切分器把偏移量一起交回来，于是失败那一行能说出**断在编辑器里的哪一格**。
§6.20.10 已经给出「第 2/3 条「BOOM」」，但那一句在长脚本里仍然找不到位置：行号栏就在编辑器左边，读的人要的是"第 5 行"。
改动全在 `sql_query` 一个包的四个文件里，**一个控件都没加、一次真库都没连**。

**七条口径**（前四条是这一族的承重墙，每条都有专门的红字护栏）：

1. **行列按用户正看着的那一把尺数**。选区执行时送给数据库的只是全文中间裁下来的一截，按它自己数行会把屏幕上第 5 行报成第 1 行
   ——**错的比缺的更坏**。所以快照同时带 `Text`（发出去的那截）、`Base`（它在全文里的字节起点）、`Source`（编辑器全文，就是标尺）。
   这里还压着一套**单位差**：gvcode 的 `Selection()`／`SetCaret()` 交回与接受的是 **rune 下标**，而切分器逐**字节**，
   两者混在一处就是这一档最容易偏出格的地方，故有 `byteOffsetOfRune` 一处换算，且由一条闸门用"第 5 行里带一个中文「中」"那种文本钉住。
2. **只认 `\n`，孤立 CR 不算换行**。这一条是**先证伪再写**的：gvcode 的行模型在 `third_party/gvcode/buffer/line.go` 里
   把 `lineBreak` 定成 `'\n'`（孤立 CR **不是**换行），而本仓自己的行号栏是 `view.go:5223`、`:5299` 的
   `strings.Count(content, "\n") + 1`——两处都只数 LF。把 CR 也算一行，从记事本粘进来的脚本就会行行错位，
   报出的行号与用户那一栏对不上，比不报更糟。CRLF 不受影响：每个 CRLF 里正好含一个 LF，而列不会把那个 `\r` 算进去。
3. **只记起点、不记终点**。批分隔符那一档会把整行字节**丢掉**（`GO` 行、Oracle 的 `/` 行、MySQL 的 `DELIMITER` 行都不进语句文本），
   于是缓冲区不是原文的连续片段，按「起点＋长度」回推出来的终点会落进语句中间。今天只需要起点；
   将来画错误高亮框时要另外按连续区间记终点，**而不是凑一个近似值**（这一条写在 `statementSpan` 的注释里，不靠文档活着）。
4. **偏移一律相对调用方给的那段文本**。切分器内部要 `TrimSpace`，所以起点必须把打头那段空白（`lead`）加回来。
   生产路径今天送进去的 `sqlScript.Text` 本来就已经裁过 ⇒ **`lead` 这一项在今天这条路上是可证死的**（减掉它一条闸门都不会红，
   见下面变异表的 M6b 只红一条），但它是这颗入口的**契约**，而契约没有闸门时，下一个调用方（错误高亮要按同一套偏移画框）
   就会拿一个"只对裁过的文本成立"的性质去喂未裁的文本。
5. **等于默认值的那一格不说**：第 1 行不报行、第 1 列不报列，两个都是默认值就整段不出现，换算不出来（`line <= 0`）也整段不出现。
   页脚只有 1 行，而四家驱动的脚本十有八九从第 1 行第 1 列起笔——把默认值报出来就是把两个字的信息量摊到零。
   这一条与 §6.20.10 口径 3「取不到编号就不画空的 `[]`」同一档：**不造看起来像读数的零**。
6. **行列排在摘要之后**，读序是「第几条 → 哪一句 → 起笔在哪格 → 前面成了几条」。落地顺序如实记：第一版把它夹在
   「第 2/3 条」和引号中间，两个限定语挤成一串括号；摘要才是"哪一句"的主读信息。⇒ 单条语句那一档**仍逐字节不变**（§6.20.10 口径 2 继续成立）。
7. **取计划那一路本批不报行号**（`planStatementRefusal` 仍只报「第 N 条」）：它是**整段拒绝**，一次都没执行，
   "断在哪一格的哪一句"这句话本身不成立。这不是遗漏，是范围。

**改了什么**：

| 位置 | 改动 |
| --- | --- |
| `sql_query/script_exec.go:50-72` | 新类型 `sqlScript{Text, Base, Source}`（`:50-58`）＋两枚方法 `ruler():61-66`、`lineCol():68-72` |
| `sql_query/script_exec.go:74-89` | `lineColumnAt`：**只数 `'\n'`**、两端越界夹取、列按 rune 数 |
| `sql_query/script_exec.go:91-113` | `byteOffsetOfRune`（rune→字节，越界夹两端）与 `leadingSpaceBytes`（用 `unicode.IsSpace`，与 `TrimSpace` **同一个集合**——两套集合不一致时裁完文本的第一个字节就不再落在算出来的偏移上，NBSP 是两个字节） |
| `sql_query/script_exec.go:115-155` | `executionSQLScript`：在 UI 线程上拍「文本＋起点＋全文」三样，选区与全文两条分支各自处理反向选区；`executionSQLText:151-155` 退化成它的**一行包装** ⇒ 取计划那一路（`exec_plan.go:222`）**一个字未改** |
| `sql_query/script_exec.go:199-228` | 新类型 `statementSpan{Text, Start}`（`:211-228`）＋第四颗入口 `splitSQLStatementSpansForProfile:226`；**三条旧入口签名不变**，改成从 spans 折出文本（`splitSQLStatementsDialect:199-209`） |
| `sql_query/script_exec.go:230-467` | 状态机多一个 `stmtStart`：`put(n)` 闭包在写入时记下本条**第一个非空白字节**，`flush()` 把 `lead` 加回去再落一格、随后重置为 -1；`i` 从 for 子句提到外面就是为了让 `put` 读得到；`GO` 重复批次那一路复制的是 `[]statementSpan`，起点跟着复制 ⇒ **重跑的那几批报同一个行列** |
| `sql_query/view.go:867`、`:903` | 执行入口改拍快照（`:867`，注释里写死"协程里不许再碰 `page.Editor`"）；`script` 是**值快照**、拍下后无人再写，所以留在闭包里传给 `executeQuery`（`:903`），不像那五个既有参数一样进签名 |
| `sql_query/view.go:1042`、`:1048`、`:1053-1074` | `executeQuery` 收 `sqlScript`；循环改用 spans；失败分支多填 `line`／`column` 两样（`:1061` 那一行是这一批唯一的新计算） |
| `sql_query/exec_error.go:40-41`、`:95-115`、`:147-151` | 载体两个字段；新函数 `statementLocationText`（五种正形＋三种"整段不出现"）；那一行把定位拼在摘要**之后** |
| 测试调用点九处 | `script_exec_test.go` 七处与 `postgres_test.go:497`、`:512` 改收 `sqlScript{Text: …}`；`exec_error_test.go` 的 `runFailureScript` 在**函数内部**包装 ⇒ 它的七个调用方一行未改 |

**产出的形状**（第 1 行不报行；单条那一格与 §6.20.10 逐字节相同）：

```
查询失败: mssql: Incorrect syntax near 'X'.
查询失败 [8152]: 第 2/3 条「BOOM」（第 11 列），前面 1 条已执行 · mssql: String or binary data would be truncated.
查询失败 [208]: 第 3/3 条「BOOM」（第 5 行第 21 列），前面 2 条已执行 · mssql: Invalid object name ...
查询失败 [42P01]: 第 2/2 条「SELECT * FROM t」（第 12 行），前面 1 条已执行 · pq: relation "t" does not exist
```

**闸门：7 条新函数、20 个子用例，分四层**（`script_exec_test.go` 689 行、`exec_error_test.go` 628 行）：

| 层 | 闸门 | 钉的是 |
| --- | --- | --- |
| 偏移量（切分器本体） | `TestSplitSQLStatementSpansLocateEveryStatement`（`script_exec_test.go:317`） | 主闸门：多行、带行注释／块注释／引用标识符的脚本，每条起点落在**它自己的第一个非空白字节**上。期望行列是人手按原文数出来的，另配 helper `assertSpanStarts:302` 用机器把 `text[Start : Start+len(Text)] == Text` 逐字节回切——**两种独立读法**：只写行列表那一种时"行列恰好对但起点整体偏一格"仍能过，因为两边用的是同一个错起点 |
| | `TestSplitSQLStatementSpansSurviveBatchDirectives`（`:394`，3 子例） | 这一档真正的陷阱：`GO`／`/`／`DELIMITER` 各吃掉一整行字节，用「上一条起点＋上一条长度」累加时从第一例之后每格都往前偏；本文件的文本都不长，偏出去的格读数面上完全合理（仍是"第 3 行"这类），**只有行列表能发现**。`GO 2` 那档额外钉"重复批次报同一个起点"。末尾再比一次**只交回文本那一层与 span 层一一对应**：两半改歪一个，就会出现"界面报的条数与执行的不是同一批" |
| | `TestSplitSQLStatementSpansAreRelativeToTheTextGiven`（`:365`） | 口径 4 那个 `lead`。未裁的文本进来（打头两行空白），两格起点必须仍按**原**文算（`3:3` 与 `3:13`） |
| 换算（尺与单位） | `TestLineColumnAtCountsLinesTheWayTheGutterDoes`（`:103`，8 子例） | 口径 2：行首／首行中间／第 0 字节／**孤立 CR 不算换行**（期望 `1:12`，即整段仍在一行里）／CRLF 照常换行／列按 rune 数（`SELECT '中文' ; SELECT 3;` 第 18 字节＝第 15 列，按字节会报 19）／两端越界夹取 |
| | `TestExecutionSQLScriptPutsSelectionOnEditorRuler`（`:38`，3 子例） | 口径 1 那一整条，也是**本批最像会被写歪的一处**：三格分别从"选中缩进的一行""选中最后一行""无选区跑全文"进来，`Text`／`Base`／`Source` 与第一句行列四样一起断；第 5 行里那个中文「中」正是 rune 与字节两套单位对齐的那一格 |
| 说什么话 | `TestStatementLocationTextShapes`（`exec_error_test.go:181`，7 行表） | 五种正形（`1:1`→空、`1:11`→只报列、`7:1`→只报行、`12:5`→一起报）＋三种"整段不出现"（`{0,0}`、`{0,9}`、`{-1,-1}`），不造「第 0 行」 |
| | `TestExecutionFailureTextShapes` **加四行**（`:181` 那张表之后） | 多行报行列／第 1 行只报列／第 1 列只报行／行列没算出来那一整段不出现。原有八行的期望**没动**：它们用的是单行脚本，行列两格按口径根本不出现——这正是口径 6 那句"最常见情形一个字都不变"的形状 |
| 真从循环里长出来 | `TestExecuteQueryFailureCarriesStatementLine`（`:390`，2 子例） | 接线，且输入**走生产快照**（`executionSQLScript(f.page)`）而不是手搭的结构体：行号必须走完「编辑器全文 → `Base`＋`Start` → 载体 → 那一行」才算比过。两档（整篇执行／只选第 5 行那一句）**序号与条数不同而行列同为 `5:21`**——同一条闸门同时钉住口径 1 与"选区执行不改变定位" |
| 反面（真点击） | 既有 `TestClickConnectionFailureInventsNoStatementPosition` 的禁词表**加三档**（`:592-595`） | 「行第」「列）」「行）」。原有那五档里「第 」本已覆盖「第 N 行」，再加是因为**改了措辞**（"行/列"换成 `Line/Col` 之类）时前者会漏。两条连接档位各点一次「执行」再点「停止」，仍不许凭空长出定位 |

**变异电池：12 处，十处一次到位、两处第一次编译不过**（脚本 `/tmp/mutate164.py` 与 `mutate164b.py`，跑完 `finally` 还原并复核 `gofmt`／`vet`；本轮重跑过一遍，下表就是重跑实测的红名单，改前基线全绿）：

| 变异 | 红在 |
| --- | --- |
| M1 行列换算整行删掉（填 `0, 0`） | 三条：`…CarriesStatementLine`／`…CarriesStatementPosition`／`…CarriesDriverErrorCode` |
| M2 换算不带 `Base`/`Source`（按 `Text` 自己数） | **只红 `…CarriesStatementLine` 一条**——正是它存在的理由（见下面那条说明） |
| M3 孤立 CR 也算换行 | **只红 `TestLineColumnAtCountsLinesTheWayTheGutterDoes`**（口径 2 只有这一处钉，别的都不看 CR） |
| M4 列按字节数 | **编译不过**（`script_exec.go:122:6` 之后 `utf8` 成了未用 import）⇒ 按「变异不编译不算证伪」重跑成 M4b |
| M4b 同上，留一个 `+ 0*utf8.RuneCountInString(text[:0])` 让符号活着 | 红 `TestLineColumnAt…` ＋ `…LocateEveryStatement`（后者的「EXEC p」在第 2 行第 15 列，按字节会成 19） |
| M5 `flush()` 不重置 `stmtStart` | 六条（换算／接线三条 ＋ 切分器三条）——第二句之后每条起点全落在第一条上，两种证据一起红，形状符合预期 |
| M6 起点不加 `lead` | **编译不过**（`lead` declared and not used）⇒ 重跑成 M6b |
| M6b 同上，写成 `stmtStart + 0*lead` | **只红 `…AreRelativeToTheTextGiven`**（口径 4 今天在生产路径上死，见那条口径） |
| M7 行列永远两个都说（不看默认值） | 五条：`…Shapes`＋`…LocationTextShapes`＋接线那三条 |
| M8 行列挪到摘要**之前** | 四条：`…Shapes`＋接线那三条（`…ByteIdentical` 仍绿，因为那一档整段不出现） |
| M9 选区快照丢掉 `Source` | 两条：`…CarriesStatementLine` ＋ `TestExecutionSQLScriptPuts…`（口径 1 有两处独立钉） |
| M10 选区起点用 rune 下标（不换算字节） | 两条，同 M9 那一对 |

**M2 与 M6b 各只红一条闸门，这事要写清而不是含糊带过**：那是"一变异一闸门"的期望形状，不是弱点。
M2 只红接线那条，说明 `TestExecutionSQLScriptPutsSelectionOnEditorRuler` 钉的是**快照本身**（`Base`/`Source` 两个字段），
而换算那条只由走完整链路的闸门负责；M6b 只红契约那条，说明 `lead` 在生产路径上确实不可达。
两处的"只此一家"反过来也是提醒：**这两行代码各自只有一道护栏**，动它们之前先确认那道护栏还在。

**三处如实记录（都是我的手错，不是生产代码的）**：

1. `…LocateEveryStatement` 第四例我最初按原文数成"第 5 行"，实测红在**第 6 行**——那格块注释自己占了 4、5 两行。
   生产代码是对的，错的是我的期望表。这一处留在文档里，因为它是"这条闸门确实敏感"的现成证据。
2. `TestLineColumnAt…` 的 CRLF 那格偏移先写成 12，红——12 落在那个 `'E'` 上，`SELECT 2` 的首字节是 11。同样是手数错。
3. 第三处不是错而是一条断言**没红**：`…CarriesStatementPosition` 里那句 `strings.Contains(text, "第 2/2 条「BOOM」")`
   在把行列挪到摘要之后**照样成立** ⇒ 它对限定语顺序不敏感。顺序这一档由 `…Shapes` 与 `…ByteIdentical` 那两条精确字符串比较守着，
   这里不假称它钉住了什么。

**三条覆盖面边界，都写进注释而不是留白**：

1. **点击链路上仍然只有反面闸门**（§6.20.10 边界 1 原样成立，本批没解决它）：黑洞端口上失败发生在拨号期，
   载体根本不由那条路产出，于是行号那一格在真点击上是**空**的，两种写法那一行逐字节相同。
   本批的行列是**白盒层**证的（`executeQuery` 直接调），屏幕那一行要真机判 ⇒ 仍记在 §10.3 同日那条的第 ① 项名下。
2. **`statementSpan` 没有终点** ⇒ 画错误高亮框还缺一样东西，这一批**不给**（口径 3 那条注释就是留给它的）。
3. **只报语句起点，不报语句内部偏移**：服务端错误里能定位到字符的那几家（MSSQL 的 `msg_index`、Oracle 的列位置）
   本批一个都没读，"第 5 行第 21 列"说的是**这一句从哪起笔**，不是"错在哪个字符"。这一条不写成已具备的能力。

**§8.3 全量实跑（2026-09-28，本轮实测而非沿用）**：`gofmt -l internal cmd` 无输出；`go build ./...` 通过；
`go vet ./...` 在 windows/amd64 与 windows/386 两条都 exit 0、零输出；
`go test ./internal/modules/sql_query/ -count=1 -v` **`ok 89.082s`、本包 top-level PASS 291→298 ＋ 6 SKIP、嵌套子用例 95→115、FAIL 0**；
全仓 `-count=1 -v` top-level **PASS 875 ＋ SKIP 7 ＝ 882、FAIL 0、15 个包 ok、嵌套子用例 157**
（相对 §6.23 那次的 868 PASS＋7 SKIP＝875、嵌套 137：**净增 7 条函数、20 个子用例，与本批新闸门数完全对上**）；
`cmd/themecheck` **116 项全 PASS、0 FAIL，22 张图**（图张数按"本次运行新写入 temp 的 png 实数"数得）。
**本批净增 0 项像素断言／0 张图**：与 §6.20.10 同一条因果——一个控件都没加，屏幕上多出来的只有状态栏那一行里的两个字。

**版本号**：`internal/version/version.go` 停在 **`1.17.0+ui`**，那一档**已经出过产物**（第九节补记）⇒ 本批落在它之后，
下一档交付才是 `1.18.0+ui`（改号与第九节回填同笔，按 §8.4 递增 MINOR：向后兼容的新功能）。**本轮没跑 `build.sh`，没动产物。**

**本批一次真库都没连过**：全部闸门在进程内（记账型假驱动＋黑洞端口＋`input.Router` 跨帧点击）。
为口径 2 读过的是 **vendored gvcode 的行模型与本仓自己的行号栏**，不是任何驱动或真库。真机欠的那一组记进 §10.3 同日那条：
报出的行号与编辑器行号栏**到底对不对得上**（尤其中途夹着 `GO`／`/`／`DELIMITER` 的那种脚本，以及从记事本或网页粘进来带 CRLF 的），
这一档离线只能证到"与行号栏同一把尺"，证不到"用户在屏幕上看到的那一栏今天就是这一把尺"。
**基线同源、本批未动**：`db_ops_studio` 里 `statementSpan`／`splitSQLStatementSpansForProfile`／`lineColumnAt`／
`byteOffsetOfRune`／`executionSQLScript`／`leadingSpaceBytes` 六个词零命中（本轮实 grep，各 0 个文件）
⇒ 那一侧的切分器仍只交回 `[]string`，回补要把 §6.20.10 那批与本批**连成一个整体**一起搬（载体的 `line`／`column` 两格与本批的换算是同一件事的两半），
**回补需另行授权**。

#### 6.20.12 对象树搜索限流：防抖＋在途取消（2026-09-28，**第三批②，方案与落地同节，随 `1.18.0+ui` 出产物**）

**范围**：§6.20.1 第 12 条。动手前按老规矩先取证，回来三件事——**一件比简报小**（没有可复用的服务端搜索路径，也没有范围选择器），
**一件简报没写**（取代判据本身是错的），**一件决定这一批闸门长什么样**（这条路径的测试覆盖面是零）。
落点全在 `internal/modules/sql_query`，改动集中在 `view.go:1744-1836` 那一颗入口。

**三条取证结论**（都带 path:line，可按字复跑）：

1. **取代判据用的是值相等，不是单调序号**——这一条简报里没有，是本轮取证新增的**真缺陷**。入口闸门 `view.go:1751`
   是 `query == v.schemaSearchLast`，回投那两处 `:1818`、`:1831` 同样是 `v.schemaSearchLast == query`。
   于是 **A→B→A** 这种最普通的改字动作会让**第一条已被取代的协程**重新通过判据：它回来时 `schemaSearchLast`
   已经被第三次的搜索改回 `"A"`，值相等再次成立 ⇒ 旧结果照样写进树、并且把 `schemaSearchLoading` 提前清成 false
   （转圈说假话：第三次还在跑，界面上已经显示"搜完了"）。对照本包既有的页签侧：`page.Epoch` 是**单调计数**
   （关页签就 +1），所以那边没有这个洞。同一份"已被取代"的语义，一边用计数、一边用值相等，值相等这一边是弱的那个。
2. **只加取消不加防抖，"仅搜已加载分支"那句承诺仍是破的**——简报这一条按字面成立。唯一的节流就是上面那个字符串相等，
   每个改变过的按键起一条协程；而 `:1789-1816` 那段递归 `fetch` 拿的是 `:1797` 的 `v.lifecycleContext()`，
   **整条搜索路径上没有任何一处存下 `cancel`**（那颗 5 秒 deadline 是**每个节点**一份，在 `:2057`，管不到"这次搜索已经作废"）。
   被取代的协程会把**所有**元数据查询跑到底，只在 `:1817` 回投那一刻扔结果。而它要整枝拉取的动机仅仅是
   `schema_filter.go:41` 那句客户端 `strings.Contains`——成本与收益不成比例，这才是"无界"的确切形状。
3. **这条路径的测试覆盖面是零**，且是**假绿**而不是"弱覆盖"：`maybeStartGlobalSchemaSearch` 的调用者只有排版里的
   `view.go:3870` 一处，全仓 `_test.go` 里**没有一个字引用它**（本轮 grep 实跑）。把 `:1744-1836` 整段删掉，
   现有套件仍然 0 FAIL ⇒ 上面第 1、2 条缺陷本来就**没有任何护栏**。既有那几条（`schema_search_test.go:10/29`、
   `view_test.go:214/685/718`）量的是纯函数与缓存，全都落在协程之外。
   **⇒ 这一批的第一件产物不是防抖，是一只能"数元数据查询条数"的夹具**；没有它，防抖做没做都量不出来。

**六条口径**（后四条与"不动什么"有关，同样要拍）：

1. **防抖与取消同批做**，缺一不成立——只做防抖，改写时旧协程仍在后台把整棵树拉完；只做取消，每个按键仍起一条协程。
2. **取消复用既有那一条通路，不新建第二套真值**。`query_timeout.go:15-17` 写着硬话：超时与「停止」共用同一条取消通路。
   本批复用的是它的**形状**而非它那颗 `tabRun`（搜索不是页签运行）：子 ctx 一律 `context.WithCancel(v.lifecycleContext())`
   （`query_timeout.go:45` 同形）、**谁创建谁释放**（`:63-70` 的 `finish()`，否则每搜一次净漏一个 children 节点）、
   回调碰界面只走 `enqueueLoadResult`（`:53-55` 那句"页签那三份状态只允许 UI 线程读写，不新增锁"）。
3. **取代判据从值相等换成单调序号**，与本包 `page.Epoch`、`pageIDSeq` 同一先例。序号只在 UI 线程自增，
   协程带自己那份回来比——A→B→A 时第一条协程的序号已旧，结果直接仍掉，转圈也不会被它提前撤。
4. **防抖照抄仓内既有的那一档，不引 `time.Timer`**：`ssh_terminal/view.go:1277-1293` 的 `maybeFlushResize` 已经是
   "dirty 标志＋最新值覆盖＋窗口内丢弃"的形状，常量在 `:38`（150ms），且时钟是**可注入的** `nowFn`（`:318`，
   测试里换掉：`view_test.go:190`、`sftp_browse_test.go:393`）⇒ 闸门不必睡墙钟。唤醒用 `gtx.Execute(op.InvalidateCmd{At:})`
   （`ssh_terminal/view.go:623`、`:3166`；本包 `view.go:3212-3213` 已经在搜索进行中按 100ms 轮询，窗口到点要醒来发查询这一档**已有现成的驱动源**）。
5. **匹配语义一字不改**：仍是客户端 `strings.Contains`（`schema_filter.go:41`）。**不加**服务端对象名搜索、**不加**范围选择器——
   那是另立项：本包每一个元数据加载器的签名都只有 `(ctx, db, node)`，**没有任何一处接受名字或 pattern**，
   加服务端搜索等于给四家方言各写一条新查询。另：`postgres.go:115` 那个 `LIKE`（带 `pg!_%` ESCAPE）是**系统 schema 排除**，
   与对象名搜索无关——简报把它算作"已有服务端搜索"，取证否掉这一条。
6. **不破已写死的线程纪律**：`view.go:1761-1767` 那段注释是硬约束（读活树只在 UI 线程快照，后台协程只碰私有数据）。
   序号与 cancel 都是 UI 线程字段；协程只读自己那份 `targets` 快照，`updates` 仍是协程私有 ⇒ 取消检查落在
   `:1792-1813` 那段递归**内部**（否则作废后还要多跑若干棵子树），回投前的 `:1817` 再判一次。

**计划改动**：

| 位置 | 改动 | 为什么落在这 |
| --- | --- | --- |
| `view.go:301-303` | 加在途序号与在途 cancel 两个字段；`schemaSearchLast` 留作"上次已发出的值"，**不再充当取代判据** | 字段与它守护的那段协程同包，不新建结构体 |
| `view.go:1744-1755` | 闸门改成"窗口未到就返回、窗口到了才自增序号并起协程"；空查询那一档（`:1746-1750`）除清零外**取消在途那一次** | 防抖与取消都在入口定，与页签侧"档位快照跟着这一次点击定"同一纪律 |
| `view.go:1789-1836` | 协程签名带上序号；`ctx` 换成这次搜索自己的子 ctx（`WithCancel(lifecycleContext())`）；`fetch` 每棵子树前查 `ctx.Err()`；回投判据从 `schemaSearchLast == query` 换成按序号比，`schemaSearchLoading` 只允许**当前那一次**清 | 缺陷 1 与缺陷 2 的落点都在这一段 |
| 邻近 `query_timeout.go` | 不新增文件；沿用其 `enqueueLoadResult` 回投与"创建者释放"两条既有约束 | 避免第二套取消真值 |

**闸门计划（先建夹具，再谈断言）**：

- **一只数元数据查询条数的夹具**：脚本化 driver＋按"本次追加的日志字节"切片（先例是本包 `postgres_test.go:404-434`
  那种"Go 谓词与 SQL 谓词比语义"的形状）。断三件事，各一条、互相独立：
  ① 连打五个按键只发**一轮**查询（防抖生效）；② 改写之后旧那轮的**剩余查询一条都不发**（取消生效，这条是**计数**、不是时序）；
  ③ 旧那轮**已经发出去**的结果回投时不落树、也不清 `schemaSearchLoading`（序号取代生效，这条专门吃缺陷 1）。
- **A→B→A 那一条必须有专门用例**，且要配一条正对照：同一个序号确实该被接受，否则"什么都不写"也能让它绿。
- **时钟注入**：照 `ssh_terminal` 的 `nowFn` 走，闸门不许 `time.Sleep`。
- **变异电池**（每条点名该红哪一项）：删防抖窗口；删 `cancel()` 调用；把回投判据从序号**换回**值相等（这一条只该红 ③，
  若它同时红 ①② 说明三条没独立）；把 `fetch` 里的 `ctx.Err()` 检查整段删掉；把 `schemaSearchLoading` 的清理挂回值相等。
- **本批不新增像素面**：搜索框、树、转圈的样子都不改，只改"什么时候发查询、发几次、旧结果要不要"。
  themecheck 停在 `len(v.pages)==0` 的模块空态（`view.go:3500-3503` 那条既有因果），对象树那一侧本来就不进离屏窗口
  ⇒ 计数不动，因果与 §6.20.6／6.20.7／6.20.10 同一句。

**与 §6.20.1 的动手顺序偏差**：第三批原按「#3 贵半 → #6 参数化 → #12 搜索限流」排，本批把 **#12 提到 #6 前面**，三条理由：
① 取证回来看清 #12 含一条**真缺陷**（值相等取代判据），缺陷优先于能力；
② #12 的三条闸门**全部离线可闭合**（脚本化 driver），而 #6 的诚实验收要真连接——§10.3 的实机未验已经积到第 ⑭ 组，
再压一组"只有眼睛能验"的改动进去会让欠账继续滚动；
③ #12 代价小、落点集中（一颗入口＋两三个字段），先落能让后面每一批（含 #6 的候选加载）少一层在途干扰。
**同批另立一条**：#6 取证顺带在 MySQL 那一档发现一处**值转义的真洞**（`escapeSQLString` 只翻倍单引号，而 MySQL 默认
`sql_mode` 仍吃反斜杠转义），它是缺陷不是能力 ⇒ 抢在 #6 之前单独落一笔小修，细节与口径见 §6.20.13。

**落地记录（2026-09-28，同日第二笔；随 `1.18.0+ui` 出产物）**

落点十二处，全在 `internal/modules/sql_query`，改后实测行号：`view.go:302-314` 五格字段、`:1756-1759` 那颗 150ms 常量、
`:1761-1768` `schemaSearchNow`（时钟可注入）、`:1770-1805` `schemaSearchAdvance`、`:1807-1818` `schemaSearchBumpGeneration`、
`:1820-1882` 入口、`:1884-1922` `collectSchemaSearchUpdates`、`:1924-1952` `applySchemaSearchUpdates`、`:3331` 唤醒条件、
`:1447-1456` `loadSchema`、`schema_refresh.go:126-132` D5 原地刷新，加新闸门文件 `schema_search_throttle_test.go`（343 行）。
计划表里那句"`view.go:1744-1755` 改成窗口未到就返回"**落了**，但落点比一行大：入口现在只剩"问判据＋快照＋起协程"三件事，
簿记整段搬进 `schemaSearchAdvance`，为的是让三条判据各自有可单测的接缝（协程本体在离线闸门里点不着）。

**六条口径逐条落定，其中一条是计划外新增的**：`schemaSearchPending`。它必要的理由是取证没写的一层：
防抖窗口里**既没有协程在跑、也没有结果在途**，只有"一份待交出去的查询串"；而排版那 100ms 轮询的唤醒条件读的是
`schemaSearchLoading` 与各式 running 旗标，窗口期这些**全是 false** ⇒ 没人来问第二下，到点那一刻永远不会发生。
**这一格不立，防抖做出来的不是"少发"而是"永远不发"**。窗口期把 `schemaSearchLoading` 一并立起来是同一件事的另一半：
转圈说的是"用户在等这一轮"，不是"协程在跑"，所以窗口期也算在途（`view.go:1774-1775` 的注释就是这句）。

**照抄了哪一半、没照抄哪一半**（口径 4）：抄的是 `maybeFlushResize` 的"dirty 标志＋最新值覆盖＋窗口内丢弃"三条形状与
`resizeDebounce` 那一档常量（150ms）；没抄的是时钟字段名——ssh 侧叫 `nowFn`，本包按本包命名风格叫 `schemaSearchClock`，
且 nil 时回落 `time.Now()`（生产一个字不用改，闸门里搬时间）。另按口径 2 复用 `query_timeout.go` 的**形状**而非结构体：
子 ctx 一律 `WithCancel(lifecycleContext())`、协程尾部 `defer cancel()`（谁创建谁释放）、回投只经 `enqueueLoadResult`。
**一句按计划做了但值得单独记**：`schemaSearchAdvance` 里那次 bump 作废的是**上一轮**，协程领到的序号要到
`view.go:1862` 再推进一次才对得上——少推这一格，回投一定不落地，症状与"取消把当前那一轮也作废了"逐字节相同。

**闸门实测（6 条 top-level、8 个子用例，全部进程内，一次真库都没连）**，按上面三条判据各自一条：
① `TestSchemaSearchAdvanceHoldsTheDebounceWindow`（5 个子用例：第一个按键不发、**连打五个按键只发一轮**、
差 1ns 与恰好到点、同一刻重复问不再发第二轮、改值重新起窗而不是接着走完）；
② `TestCollectSchemaSearchUpdatesStopsIssuingAfterCancel`（3 个：正对照"不取消发 3 条"、取消后一条都不发、
**取消拦得住递归进去那一层**）；③ `TestApplySchemaSearchUpdatesIgnoresSupersededGeneration`（旧轮不落树也不撤转圈＋
正对照同 root 同序号该落地）与 `TestApplySchemaSearchUpdatesClearsSpinnerWhenTreeReplaced`。
另两条簿记：`...SupersedesByGeneration`（A→B→A 走满三代，序号 1/2/3 单调且首末不等，取消记录恰为 `[1 2]`＝
被作废的两代各一次、当代那次没被调）、`...EmptyQueryVoidInFlight`。夹具形状：数**元数据加载调用条数**而不是端口字节
（`schemaSearchLoader` 这一颗注入点就是为它留的），时钟注入 ⇒ 整族不睡墙钟。

**变异电池七处，逐条真跑，红点与预期对照**：M1 删防抖窗口（`due = now`）⇒ 红 ①④⑤、不红 ②③（三条判据各自独立）；
M2 删作废时的 `cancel()` ⇒ 红 ④⑤；M3 删回投的代际守卫 ⇒ **只红 ③**；M3b 把回投判据**换回值相等** ⇒ **只红 ③**；
M4 删 `fetch` 内那句 `ctx.Err()` ⇒ **只红 ② 的递归那一项**（最外层那句仍拦住三个 target 的循环，"取消后一条都不发"照旧绿
⇒ 这正是"递归里才叫少发查询、循环外只是少收结果"那句注释的实证）；M5 把转圈清理挪到守卫之前 ⇒ **只红 ③ 的转圈那条**；
M6 清空时不作废在途 ⇒ **只红 ⑤**。
**M3b 第一次写出来的时候红了两处**，因为那条变异硬编码了 `"order"`，撞上姊妹用例里 `schemaSearchLast` 是空串；
换成不硬编码的 `v.schemaSearchLast != v.schemaSearch.Editor.Text()` 才只剩 ③ 红 ⇒ **"只该红 ③"这一条是换了写法才成立的，
不是本来就成立**，记在这里免得下一批把它当成天然成立。七处跑完 `view.go` 逐字节还原（229422 bytes、LF-only 复核过）。

**§8.3 全量实跑（2026-09-28，本轮实测而非沿用）**：`gofmt -l internal cmd` 无输出；`go build ./...` 通过；
`go vet ./internal/modules/sql_query/` 零告警；`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，
top-level **PASS 881 ＋ SKIP 7 ＝ 888**（上一批 875＋7＝882），nested **PASS 165**（157→165）；
本包 `sql_query` top-level PASS 298→**304**（SKIP 仍 6）、nested 115→**123**、`ok 101.723s`；
`themecheck` **116 项 PASS / 0 FAIL / 22 图**（图张数按本次运行新写入 temp 的 png 实数）⇒
"本批不新增像素面"那句按字兑现。计数口径沿用本节老规矩：标题数字取 top-level（PASS＋SKIP）。

**实机欠一组（§10.3 第 ⑮ 组）三条**，都是"离线结构上给不了结论"的：入口那一句 `go func` 把三处接缝串起来了没有、
`schemaSearchPending` 在真排版循环里到点能不能把那一轮发出去（窗口期最长会多等一个 100ms tick，手感是不是明显）、
每搜一次是否净漏一个 `WithCancel` 子节点（`defer cancel()` 只有真起协程才执行）。

**版本号未动**（仍 `1.17.0+ui`；本批落在它之后，下一档交付才是 `1.18.0+ui`）。

**基线同源、本批未动，且回补范围比上一批更大**：基线 `db_ops_studio/internal/modules/sql_query/view.go:980-1045`
仍是"入口按值相等起协程、协程内直接遍历活树、回投两处按值相等"。本轮十个新符号
（`schemaSearchSeq`／`schemaSearchPending`／`schemaSearchDue`／`schemaSearchClock`／`schemaSearchDebounce`／
`schemaSearchAdvance`／`schemaSearchBumpGeneration`／`collectSchemaSearchUpdates`／`applySchemaSearchUpdates`／`schemaSearchLoader`）
在基线**全部零命中**（逐词 grep，各 0 个文件）；连 #140 那笔"UI 线程快照"（`collectSchemaSearchTargets`）基线也没有
⇒ 那一侧要修的是**缺陷 1＋缺陷 2＋竞态**三件，**必须连成一个整体搬，回补需另行授权**。

#### 6.20.13 MySQL 值转义洞：反斜杠与 `NO_BACKSLASH_ESCAPES`（2026-09-28，**第三批③，方案与落地同节，随 `1.18.0+ui` 出产物**）

**缘起**：#6 参数化查询取证时顺带发现的**缺陷**，不是能力缺口。全副本只有一颗转义真值
`escapeSQLString`（`schema_actions.go:746-748`），它只做一件事——把 `'` 翻倍。这在 MSSQL／Oracle 是对的
（那两家的字符串字面量里反斜杠不是转义引导符），在 PG 也是对的（`standard_conforming_strings` 自 9.1 默认 on，
这条既有断言连同理由写在 `postgres_test.go:621-626`），**只有在 MySQL 默认 `sql_mode` 下是错的**：那里反斜杠转义下一字节。

**后果分三档，只有第三档会报错**（这就是它藏得住的原因）：

| 界面上填的值 | 翻完引号后的字面量 | MySQL 默认档实际读到 | 症状 |
| --- | --- | --- | --- |
| `C:\new_york` | `'C:\new_york'` | `C:`＋换行＋`ew_york` | `\n` 被吃掉，**静默写坏** |
| `a\xb` | `'a\xb'` | `axb` | 手册：其余序列"backslash is ignored"，反斜杠**被丢弃**，静默 |
| `abc\` | `'abc\'` | 字面量不闭合 | 报语法错；送进页签那份是多语句脚本，**后半段整条落进字符串里** |

前两档执行"成功"、行集正常、界面不红 ⇒ 现场看到的是**落库的串和填进去的串不是一个**。医疗现场填进形参的
反斜杠不罕见：Windows 侧的文件路径、备注里的"1\2"、正则片段、转义过的 JSON 文本。

**归因到调用点**（七处 `escapeSQLString` 逐处看过，只有 MySQL 那一支能带反斜杠）：

- 实际入口只有 `execProcLiteral` 的 default 分支（`exec_procedure.go:165`）。同一颗函数里数值走
  `strconv.ParseFloat` 判据（`:149-152`）、位走字面量白名单（`:132-147`）、日期时间走两个正则（`:154-156`）
  ⇒ **这三条构造不出反斜杠**。时间戳那一格（`:163`）同理进不了反斜杠，但让它和文本那一格走同一个 escaper，
  省得下一批在这里分叉。
- 其余四处按上面那句"各家反斜杠语义"的对照**现状就是对的**：MSSQL 重命名（`schema_actions.go:650`）、
  MSSQL 出参回读的列标签（`exec_procedure.go:332`）、PG 源码查看三处（`postgres.go:259/269/272`）。
  顺手把 `mssql_profiler/engine.go:293/403` 那两处 `N'%s'` 也核了：那里的串是 `normalizedSessionName`
  （`:266-271`，先过 `safeIdentifier` 正则，不合格就整个换成常量 `DBOpsStudio_Trace`）⇒ 引号与反斜杠**进不去**。
- **驱动本体佐证（不是凭记忆）**：`go-sql-driver/mysql@v1.8.1/connection.go:270/281/290` 三处都写成
  "命中 `statusNoBackslashEscapes` 这一位就用 `escapeBytesQuotes`，否则用 `escapeBytesBackslash`"，
  转义集见 `utils.go:646-686`（驱动实际只发 `\0 \n \r \x1a ' " \\` 这七个，其余字节原样写出）。两个结论：
  ① 驱动自己也是**按服务端那一位分档**的，"分档"不是我们臆造的复杂度；
  ② 那条路只作用于**绑定参数**（`interpolateParams`），而我们这几处是把值**拼进语句文本**，驱动一层都不参与
  ⇒ 「驱动会替我转义」是不成立的指望。

**与切分器的关系——这一条决定了本批的落点形状**：`script_exec.go:342-352`（单引号内）与 `:365-373`（双引号内）
在 `dialect == sqlDialectMySQL` 时**已经把反斜杠当转义引导符**（注释原话："MySQL 默认让反斜杠转义下一字节"）。
⇒ 本副本对 MySQL 字符串边界**只有一套假设：默认档**。于是"要不要让转义也分档"不是口味问题，
而是"改几处才叫自洽"的问题。

**口径（本批定）**：**执行路径按自己那条会话的档位转义；文本路径维持默认档；把"切分器只有默认档一套假设"
记成一笔独立的欠账。** 三条理由：

1. 执行路径（`runProcedureMySQL`，`exec_procedure.go:805-869`）发的是三条**独立语句**（`SET`／`CALL`／`SELECT`），
   **不经过切分器** ⇒ 在这里分档没有对手：读一次自己会话的 `@@sql_mode`，就让"拼进去的转义"和"执行它的会话"
   同一档位，正确性由构造保证。这一条覆盖的是弹窗上那颗「执行」——用户真正写库的动作。
2. 文本路径（预览／复制／送进页签，共用 `execProcScriptText`，`exec_procedure_view.go:235-244`）里"送进页签"
   那一份**要过切分器**。若把它也改成分档，在 `NO_BACKSLASH_ESCAPES` 的服务器上会生成 `'a\'` 这种字面量，
   而切分器按默认档会把那枚收尾引号当内容吃掉 ⇒ **切开的位置和服务器读的位置不一致**，症状从"值不对"
   升级成"少执行／多执行一条语句"。文本路径维持默认档，反而与切分器同错同对，不制造新的不一致
   （§6.20.11 那句"只改一边等于制造新的不一致"是同一句话）。
3. ⇒ 在 `NO_BACKSLASH_ESCAPES` 的服务器上，本批之后的**真实状态**是：点「执行」是对的；预览／复制／送进页签
   按默认档。两处不一致（预览与执行会说两套话；页签那份在真机上可能被错切）如实记进 §10.3 第 ⑯ 组，
   **不写成"已支持这种档位"**。

**明确不做三件事**：① **不改成绑定参数**——那是 #6 的能力项，且 MySQL 的 OUT／INOUT 只能落会话变量，
`CALL sp(?, @out)` 这条路本机一次没跑过（`exec_procedure_live_test.go:398-427` 那两个 MySQL 探针至今 Skip），
把缺陷修和一条要真连接才敢收口的能力捆在一起，这笔小修就会卡在欠账里；② **不动 MSSQL／Oracle／PG 的转义**，
改强就是把对的东西改成错的；③ **不动切分器**（"只有一套假设"是既成事实，要改就连行号栏一起改，另立项）。

**计划改动**：

| 位置 | 改动 | 为什么落在这 |
| --- | --- | --- |
| `schema_actions.go:746` 旁边 | 新增 `escapeMySQLLiteral(value string, noBackslashEscapes bool)` 与 `mysqlNoBackslashFromMode(mode string) bool` | 转义族只此一处（`escapeSQLString`／`quoteMySQLIdentifier` 都住这里），分档判据与替换规则必须同屏才对得上 |
| `exec_procedure.go:122` `execProcLiteral` | 多收一格 `noBackslashEscapes`，只在 `profileType` 为 MySQL 时参与替换 | 缺陷的实际入口在这一颗函数的 default 分支 |
| `exec_procedure.go:805` `runProcedureMySQL` | 进来先在**自己那条** `*sql.Conn` 上 `SELECT @@sql_mode`，读到的档位喂给 `execProcLiteral`；读不到按默认档并写 diagnostics | 探测失败不拖红执行，先例是本包 `session.go:671-685` 的 `readSessionIdentity` |
| `exec_procedure.go:295/349/441` 三个文本生成器 | 一律传 `false`，注释点名"与切分器同一套假设" | 口径 2 |
| `exec_procedure_live_test.go:409-414` | MySQL 探针 `p_name` 的值里加反斜杠（现有值 `O'Neil 中文` 只钉了引号那一档） | 这条才是"服务器究竟怎么读"的权威判据；本机没有 MySQL 资产 ⇒ 照旧 Skip，记 §10.3 ⑯ |

**闸门计划（先建夹具，再谈断言）**：

- **纯函数表驱动**：两档 × 无特殊字符／单引号／**结尾单个反斜杠**／中间反斜杠／原文里已有的真控制字符／
  `\%` 与 `\_`／中文与反斜杠混排。
- **必须配一条"由原文反算"的独立读法**（[[gate-evidence-attribution]] 第 14 型的规矩：期望表和人手的替换规则
  共享同一个"我以为 MySQL 怎么读"的错起点）：在测试里按 MySQL 的序列表写一颗
  `readMySQLLiteral(lit string, noBackslash bool)`，逐行断"读回来等于填进去"。序列表**抄驱动**
  （`utils.go:646-686`）而不是凭印象；手册里"其余序列丢掉反斜杠"那一档驱动不发，只能按手册补，
  `a\xb → axb` 这条断言正挂在那一档上 ⇒ 它是 §10.3 ⑯ 第①项要真机确认的部分，不当成已闭合。
- **旧写法当正对照**：同一颗表跑一遍"只翻引号"的输出，断它读回来 `!=` 原值 ⇒ 防"新写法其实没变"，
  并把缺陷本身钉在闸门里。
- **调用点走脚本化 driver**（本包先例 `executor_test.go:225`、`session_test.go:342`），把 `runProcedureMySQL`
  真下发的语句文本抓下来，断三件事、各自独立：① 第一条是 `SELECT @@sql_mode`；② 档位开着时字面量里**没有**
  多余的反斜杠翻倍、默认档时**有**；③ `@@sql_mode` 查询失败时仍按默认档发出且不报错。
- **变异电池**（每条点名该红哪一项）：删掉反斜杠那步替换；把档位判据取反；让 `runProcedureMySQL` 不读会话而硬编码
  默认档；把"读不到按默认档"改成"读不到就返回错误"；把文本路径也改成分档（这一条只该红"预览不跟着会话走"那一格）。

**本批不新增像素面**：弹窗布局、参数表、预览框一个字不动 ⇒ `themecheck` 计数不动，因果与
§6.20.6／6.20.7／6.20.10／6.20.12 同一句（对象树与弹窗都不进离屏渲染窗口）。

**未闭合（§10.3 第 ⑯ 组）**：① 真机上 `'a\\b'` 是否读回 `a\b`、`@@sql_mode` 的返回形状与大小写——
**本机没有 MySQL 资产、凭据不猜**，探针用例照旧 Skip ⇒ 这两件只有离线反算兜着；② `NO_BACKSLASH_ESCAPES`
档位从来没有真实样本，本批是"按驱动同款的分档判据"而非"按现场验证过的档位"；③ 切分器与行号栏在该档位下会不会
把一条语句切成两条／把行列号报错位——**既有**形状，不是本批引入；④ PG 在 `standard_conforming_strings = off`
的服务器上同形（对象名里的反斜杠走偏），本批不扩范围。

**落地记录（2026-09-28，第三批③）**：

**落点六处，比计划表多一处**：

| 位置 | 落地形态 | 与计划的差 |
| --- | --- | --- |
| `schema_actions.go:750-762` | `escapeMySQLLiteral`（默认档先翻倍反斜杠、再翻倍引号；`NO_BACKSLASH_ESCAPES` 档只翻倍引号）＋ `mysqlNoBackslashFromMode`，与 `escapeSQLString:746` 同屏 | 一致 |
| `exec_procedure.go:125-129` | `execProcLiteral` 多收 `noBackslashEscapes`，档位**只在** `profileType == config.ProfileMySQL` 那一支被读，另外三家仍走 `escapeSQLString` | 一致 |
| `exec_procedure.go:814-822` | 新增 `mysqlSessionNoBackslash`，在**执行它的那条** `*sql.Conn` 上读一次 `@@sql_mode` | 一致 |
| `exec_procedure.go:826-834` | `runProcedureMySQL` 开头读档位；读不到写 `diagnostics.Schemaf("mysql.sql_mode_unavailable err=%v", …)` 后**按默认档继续**，`:834` 把档位喂给字面量 | 一致 |
| 文本路径 **四** 处传 `false`：`validateExecProcParams:231`、`mssqlScript:306`、`oracleBody:360`、`mysqlScript:454` | 计划写"三个文本生成器"，漏了 `validateExecProcParams` —— 它调 `execProcLiteral` 只为判"这一格能不能变成字面量"（取的是 error 分支），档位对它**没有语义**，但签名改了就必须给值；留在默认档，并由变异 ⑤ 盯住真会写进脚本的 `mysqlScript` | **＋1 处** |
| `exec_procedure_live_test.go:409-416` | MySQL 探针 `p_name` 的值改成 `O'Neil 中文\C:\new`，`want` 里回读的期望同步改 ⇒ 同一条用例同时钉引号档与反斜杠档。**本机无 MySQL 资产 ⇒ 照旧 Skip** | 一致 |

新文件 `mysql_literal_test.go`（581 行）。**没有动切分器、没有动 MSSQL／Oracle／PG 的转义、没有改成绑定参数**——
"明确不做"那三件事按字兑现。

**闸门 10 条新函数／65 个子用例，另把 `TestExecProcLiteralByType` 的表从 8 行加到 12 行（＋4）**。
分成五族互不替换的判据（前三族是三种**读法**，后两族是**调用点**与**判据本身**），是为了躲开"两侧共享同一个错起点"
（[[gate-evidence-attribution]] 第 14 型）：

1. **反算读法** `readMySQLLiteral:37-90`——序列表抄 `go-sql-driver/mysql@v1.8.1/utils.go:646-686`，
   驱动不发的 `\b \t \e` 与"其余序列丢反斜杠"两档按手册补。`TestMySQLLiteralRoundTripsOnBothModes`
   跑两档 × 12 值 = 26 格，断"读回来等于填进去"。
2. **服务端读法钉表** `TestReadMySQLLiteralPinsServerSideReadings`（12 格手写反例）——`'abc\'` 判**不闭合**、
   `'a\Zb'` 读成 `a\x1ab`、`'a\%'` **保留**反斜杠。这张表的默认方向第一版是反的：当时写的判据字段是 `wantOK bool`，
   12 格里 11 格省略 ⇒ 零值 `false` 让 11 条子用例一起红；换成 `unterminated bool`（省略即"正常闭合"）才对得上
   "绝大多数格都该闭合"这张表的真实形状。**这一格红不是缺陷，是我把默认值当成了断言**。
3. **旧写法当正对照** `oldEscaperSurvives:95-106` 把缺陷范围写成可核对的谓词（"每个反斜杠后面都跟 `%` 或 `_`"），
   `TestLegacyQuoteOnlyEscaperBreaksOnBackslash`（12 格）按谓词分方向：该读回的必须读回、其余必须读不回 ⇒
   正对照不是恒绿的一句"旧的不行"。
4. **生产切分器当第二读法** `TestMySQLSplitterAgreesWithDefaultModeEscaping` 用真
   `splitSQLStatementsDialect(text, sqlDialectMySQL)` 读自己拼的脚本：默认档那段**实测正好 3 条**、
   切出来的字面量反算回 `abc\`；同一 body 换成特殊档后**实测从 3 条塌成 1 条** ⇒ 口径 2（文本路径不跟着会话分档）
   不是推理，是量出来的。`TestMySQLProcedureScriptStaysOnDefaultMode` 再钉脚本逐字节文本
   （`SET @P_SP_OUT_3 = 'C:\\\\new';` / `CALL` / 回读 `SELECT`），
   `TestMySQLProcedureScriptPreservesEveryBackslashShape`（12 格）把整张值表灌过真文本路径。
5. **调用点走脚本化 driver**（`mylDriver`／`mylConn`／`mylRows`，`:352-484`；`Prepare` 与 `Begin` 故意返回错误
   ⇒ 递进去的只能是那一条 `*sql.Conn`，先例 `exec_plan_test.go`、`script_exec_test.go`）：
   `TestRunProcedureMySQLEscapesPerOwnSessionMode`（3 档）断三件事——`@@sql_mode` 是**第一条**、
   `countModeReads(seq)` 恰为 1（只读一次，不在每个参数上读一遍）、两种档下 `SET` 的字面量分别逐字节等于
   `'C:\\\\new'` 与 `'C:\\new'`；`TestRunProcedureMySQLFallsBackToDefaultModeWhenProbeFails` 断探测失败仍发默认档
   `SET` 且 `CALL` 照发；`TestRunProcedureMySQLStillReadsOutParams` 是**计划外补的回归位**——本批在回读之前插了一次查询，
   要钉"出参回读仍恰好一条、列形仍是 `[参数 值]`"，否则"补洞顺带把原来的能力弄丢"这件事没人报警。
   `TestMysqlNoBackslashFromModeReadsTheModeString`（9 个模式串，含空串、大小写混排、`NO_BACKSLASH` 少了 `_ESCAPES`）
   把"判据本身"与"档位从哪儿读"分账，见下面变异 ②。

**变异 7 处逐条真跑**（补了那 9 个模式串之后**整轮重跑**，下面记的是重跑结果；三条源文件由脚本 `finally` 还原并复核）：

- **M1** 删掉反斜杠那步替换 ⇒ 红 **7 条**（`TestExecProcLiteralByType`、round-trip、splitter-agrees、
  stays-on-default、preserves-every-shape、per-own-session、fallback）。
- **M2** 档位判据取反 ⇒ 红 **2 条**：`TestMysqlNoBackslashFromModeReadsTheModeString` ＋ per-own-session（3 格全红）。
  **第一版电池只红后一条**，那时 M2 与 M3 红的是同一批子用例 ⇒ "判据写反"和"根本不读会话"这两处坏法分不开，
  那 9 个模式串是为这一格补的。
- **M3** 执行路径不读会话、硬编码默认档 ⇒ **只红** per-own-session（3 格）。
- **M4** "读不到按默认档"改成"读不到就返回错误" ⇒ **只红** fallback 一条。
- **M5** 文本路径（`mysqlScript`）也跟着分档 ⇒ 红 **2 条**：stays-on-default ＋ preserves-every-shape（7 格）——
  正是"预览不跟着会话走"那一档，口径 2 有名字可对。
- **M6** 反算器把 `\%` `\_` 读成丢掉反斜杠 ⇒ 红 **2 条**：钉表的 `'a\%'` ＋ 正对照的 `LIKE_通配前带反斜杠`
  （`100\% \_x` 这一格按谓词属于"旧写法本该读得回"，读法一歪正对照就散 ⇒ 同一档由两处钉着）。
  **这一档只有测试在守**：驱动本体从不发 `\%`，服务端怎么读只有手册说 ⇒ 它照旧是 §10.3 ⑯ 第①项，不当已闭合。
- **M7** 把 MySQL 的修法外溢到所有方言 ⇒ **只红** `TestExecProcLiteralByType` 的 MSSQL／Oracle 两格。
  PG 那侧的 `TestPostgresSourceSQLByKind` 是**绿的**，但它绿**不回答** `standard_conforming_strings = off` 那一档：
  PG 走 `postgres.go` 里那三处 `escapeSQLString`，根本不经过这颗 escaper ⇒ 未闭合 ④ 依旧未闭合，
  别把这条绿读成"PG 也验过了"。

**§8.3 全量实跑（2026-09-28，本轮实测而非沿用）**：`gofmt -l internal cmd` 无输出；`go build ./...` 通过；
`go vet` 在 `windows/amd64` 与 `windows/386` 两个档都零告警；`go test ./... -count=1 -v` **15 个包全绿、FAIL 0**
（另有 6 个包无测试文件），top-level **PASS 891 ＋ SKIP 7 ＝ 898**（上一批 881＋7＝888，净增 10 条函数＝本批新写的 10 条），
与静态计数对得上：`grep -c "^func Test" --include=*_test.go internal cmd` **898**（两个跨包同名用例各计一次）；
嵌套 **210**（165→210，净增 45），另有本批新引入的**二级**子用例 **24** 条（两档 × 12 值挂在模式那一格下面）
⇒ 含二级共 234；本包 `sql_query` 单跑 top-level PASS 304→**314**（SKIP 仍 6，合计 320，与该包静态 `^func Test` 计数一致）、
嵌套 123→**192**（＋69 ＝ 新写的 65 个子用例 ＋ 那张表新增的 4 行）、`ok 61.554s`；`cmd/themecheck` **116 项 PASS / 0 FAIL / 22 张图**（图张数按本轮 `find -newer` 实数，
不是沿用上一批）⇒ "本批不新增像素面"按字兑现。

**实机欠一组（§10.3 第 ⑯ 组）四项，四条全要真连接**：默认档服务器上那些字面量究竟读回什么（`TestLiveMySQLProcedureRoundTrip`
就是为这一条准备的，本机没有 MySQL 资产 ⇒ 照旧 Skip）、真机 `SELECT @@sql_mode` 那句的形状与大小写、
`NO_BACKSLASH_ESCAPES` 从无真实样本、以及"送进页签"的那份在特殊档服务器上被切分器切成几条／行列号偏多少
（**这一条预期是坏的**，离线已实测同一段 body 从 3 条塌成 1 条）。另附一条**只需眼验、不碰库**：预览框里现在会出现
翻倍过的四个反斜杠，那是正确的字面量但界面上没解释 ⇒ 读起来刺不刺眼由现场判。
**版本号未动**（仍 `1.17.0+ui`，下一档交付才是 `1.18.0+ui`）。

**基线同源但本批回补面为零**（与前几批不同）：基线 `db_ops_studio/internal/modules/sql_query/` **没有
`exec_procedure.go`**（存储过程弹窗整族是副本独有），`escapeSQLString` 在基线只有两处调用者（`schema_actions.go:606`
的 MSSQL 重命名、`view.go:3557` 的 `OBJECT_DEFINITION`），**都是按口径本来就该只翻引号的那两家**
⇒ 缺陷只存在于副本的 MySQL 那一支，**没有需要搬的东西**；副本里新增的三颗符号在基线逐词 grep 全部零命中，
只作为"如果哪天基线长出 MySQL 过程执行"的参考。

#### 6.20.14 参数化查询：认出占位符 → 问一次值 → 值单独走一条通道（2026-09-28，**第三批④＝路线 #6，方案与落地同节，随 `1.18.0+ui` 出产物**）

**缘起**：§6.20 表第 6 行（2026-09-26 用户路线里的参数化项）。这一项的取证不回答"要不要做"，只回答
**"不做"在今天是什么症状**。答案是：四家各认一个互不通用的记号，用户在页签里写下任一记号之后，本包的行为是
**把那段文本逐字节原样发出去**，由服务器报一个语法错或绑定错——界面上看到的是"这条语句有错"，而错的是他没填值。

**取证七条**（本仓 `path:line` 与驱动本体 `path:line` 各一半，本轮逐条重新打开核对过）：

1. 执行只有一个出口：`view.go:1199` 把每条语句交给 `script_exec.go:824` 的
   `executeSQLStatementResultsDialect(...)`，那颗在 `:826` 与 `:837` 各调一次
   `conn.QueryContext` / `conn.ExecContext`。接缝这一层**本来就能带值**（`sessionExecer` 就是 stdlib 的
   `query string, args ...interface{}` 两颗方法，`session.go:113-116`），缺的只是本包自己那颗函数没有
   `args` 形参、调用点写的是 `conn.QueryContext(ctx, stmt)` ⇒ 落地面是"加一根形参、两处改成 `args...`"，
   **接缝的形状一个字没动**（`git diff` 里这两行就是全部）。
2. 取计划同理：`exec_plan.go:343` 的 `conn.QueryContext(ctx, stmt, req.argFor(i)...)`。
3. 会话接缝 `sessionExecer`（`session.go:100-113`、`borrow` 在 `:205-217`）：事务开着时交出去的是 `*sql.Tx`
   而不是 `*sql.Conn`（`:215-217` 实测过"走 conn 也不报错"，而那正是缺陷形状）⇒ 值必须跟着同一个接缝走，
   不能另开一条"带参数的执行器"。
4. 驱动侧四家互不通用的那四条事实全部钉在 `query_params.go:19-45` 的抬头表上（含 mysql `ErrSkip`→prepare
   `connection.go:375-377`、`paramCount` 来自 `packets.go:899`；pq **从不读 `nv.Name`**
   `conn_go18.go:18-22`；go-ora `NumInput ≡ -1` `command.go:2372-2374` 与按逐字节相等匹配名字 `:2058`；
   mssql `processQueryText=false` `mssql.go:479-483`）。**版本号即 `go.mod` 钉的那一颗**。
5. MySQL 侧唯一能把值"提前拼进文本"的开关是 DSN 里的 `InterpolateParams`，而本包的 DSN 由
   `view.go:856-867` 用 `mysqlDriver.Config` 结构体字段拼成，**全仓 `internal/` 没有任何一处写这颗字段**
   （本轮 `grep -rn 'InterpolateParams' internal/` 只有第 4 条那段注释命中）⇒ 值一定走绑定而不是客户端插值。
6. 弹窗要跨很多帧才关得掉，其间的输入、切页签、改目标都可能把编辑器换掉 ⇒ 点击那一刻必须把输入打包带走，
   这与 §6.20.11 那三字段快照同一个理由（`view.go:975-993` 的 `queryRunRequest` 抬头注释）。
7. 隐私面：`settings.json` 是明文落盘的（§6.17 把隐私写在前面），而这一族填进去的多半是病人标识号、住院号、
   就诊日期区间 ⇒ "值落在哪里"必须是可断言的，见下面第二层的 `TestParamValuesNeverLeaveMemory`。

**四家的记号与下发方式**（识别表只收"这一家今天必然跑不通"的那个记号，这条判据就是本项**不需要开关档**的理由：
认出来只会让原本必红的脚本变绿，不会把原本能跑的脚本改坏）：

| 方言 | 记号 | 下发方式（谁说了算） | 本包的处理 |
| --- | --- | --- | --- |
| MySQL | `?` | 个数由服务器在 prepare 时报回；个数不符驱动自己拦 | 按出现顺序编号，一格一值 |
| PostgreSQL | `$n` | lib/pq 丢名字、只按下标抄值 ⇒ **只有位置有意义** | 按**编号升序**下发；同一编号重复出现只算一格 |
| Oracle | `:name` | 驱动重扫文本、按逐字节相等匹配名字 ⇒ 大小写是两个名字 | 具名档**不折大小写**；同名重复只算一格 |
| MSSQL | `@name` | `?` 在这里不是占位符；T-SQL 的 `@x` 首先是局部变量 | 具名档折大小写；脚本级出现过顶层 `DECLARE` 就整段不认 `@x` |

**MSSQL 那一格是本项唯一"认得出但可能绑错"的方言**，所以判据写得比别处长（`query_params.go:180-211`）：
`DECLARE @d int; SELECT @d` 今天本来就跑不通（第 2 条报 Must declare the scalar variable），如果这里给它长出
参数弹窗，用户填的值会被 `sp_executesql` 绑成一个同名参数、那一条**成功**了，打印出来的却不是他声明的那个变量，
而界面上一个字都没说。两种错不等价：一种是少一次便利，另一种是把病人标识号对上另一个值 ⇒ 代价（同一份脚本里
真正的 `@mrn` 也不绑，与今天一样红，单独选出来执行就能拿到弹窗）是**故意付的**。判据取"出现过 `DECLARE` 这颗
顶层关键字"而不是逐个名字回溯声明处，因为逗号续列（`DECLARE @a int, @b varchar`）按名字回溯会漏掉 `@b`；
关键字必须出自 `scanSQLWordsDialect` 的顶层词（`Depth==0`），不能按子串找——列名、字符串、方括号标识符里都
出现这七个字母，而"参数弹窗忽然不出现了"这种失效用户查不出原因。

**口径（本批定，六条）**：

1. **语句文本逐字节照原样下发，值只走驱动参数通道**。本包不新增任何"把值拼进文本"的路径；§6.20.13 那条
   字面量转义族继续只管存储过程脚本生成，两者不互相替换。
2. **只在认得出格子时停下来问**；认不出就走原来那条直接执行的路。没有开关档，理由见上面那张识别表的判据。
3. **弹窗排在 `beginTabRun` 之前**（`view.go:967-972` 那段注释钉的就是它）：没填值不置 `Running`、不取会话，
   否则用户取消之后那一页永远转圈。
4. **参数按语句序号对齐**（`queryArgs.forStmt(i+1)`／`planRequest.argFor(i)`），**不摊平成一份交给每条语句**：
   四家里只有 MySQL 会在客户端拦下多出来的值（`view.go:1170-1184` 抬头那段逐家核过），另外三家一路带到服务器，
   症状是"结果少一行"而不是报错。
5. **值档只有四档**（文本／数值／日期时间／NULL，`query_params.go:47-55`），默认「文本」＝所见即所绑；
   再多一档就要在弹窗里问精度、时区、编码，而那些都能由"文本档原样绑"覆盖。
6. **值只活在该页签内存**（`QueryPage.ParamValues`，`view.go:145-174`）：不落盘、不进执行历史、不进日志，
   关掉页签跟着没了。跨页签不共享。

**明确不做四件事**：① 不做"把填好的值写回编辑器文本"（那是口径 1 的反面，也正是 §6.20.13 那个洞的来源）；
② 不做服务端 prepared statement 的复用与缓存（本批只让 `QueryContext` 带值，驱动自己决定 prepare 还是插值）；
③ 不接 Oracle 的 OUT／INOUT（那属于存储过程弹窗那一族，`exec_procedure.go` 的字面量路径继续负责）；
④ 不做全局参数表／跨页签共享值（医疗现场多院区并行排班，两个页签的同一个 `:mrn` 很可能不是同一个人）。

**计划改动**：

| 位置 | 改动 | 为什么落在这 |
| --- | --- | --- |
| 新文件 `query_params.go` | 识别与备参数纯函数族 | 记号识别、遮罩、对齐、值档转换四件事都必须能不碰 UI 就断 |
| 新文件 `query_params_view.go` | 弹窗层（开／确认／取消／键盘／排版） | 与 `exec_procedure.go`／`snippet` 同一族：动作区三颗控件、行内输入框现读 |
| `view.go` 的 `runQuery` 末尾 | 认格子，有格子就 `openQueryParamDialog(req)` 并 return | 口径 2、3 的唯一分流点 |
| `view.go` 的 `queryRunRequest` | 多收 `slots`／`args` 两字段；`executeQuery` 末尾多收 `args queryArgs` | 点击那一刻的输入打包带走（取证 6） |
| `view.go` 的 `QueryPage` | 多一格 `ParamValues` ＋ 读写两颗小函数 | 回填上次值的落点，也是"值不落盘"那句承诺的落点 |
| `exec_plan.go` 的 `runPlan` 末尾 | 同一颗分流，但 `req.plan` 非空 | 取计划也要问值（§6.20.5 × 本项） |
| `planRequest` | 多一格 `RunArgs`，由唯一的 `plannedRun` 写 | 值与计划语句的对齐只许一处真值（见变异 M9） |

**落地记录（2026-09-28，第三批④）**：

**落点二十二处**——新增两份源文件按函数族记 11 行，改动的既有三份文件记 11 处。计划表那 7 行是按
"动哪几族"记的，摊到文件与函数级就是这个数，差的三族接线（弹窗状态字段、三颗控件的接线、键盘路由与排版块）
都是必然要跟的格子；**但计划表整个漏掉了 `script_exec.go` 那颗唯一的下发点**，是落地时才补进表的。
另外两处（`stmtCount()`／`plannedRun()`）是变异电池逼出来的，见下面 M9 那一格。

新增的两份源文件：

| 位置 | 落地形态 |
| --- | --- |
| `query_params.go:1-45`（新，554 行） | 抬头那张方言表＋驱动本体出处，值档四常量（`:47-55`） |
| `query_params.go:164-182` `detectQueryParams` | 逐条语句在下标没被遮掉的位置认格子，并把 `Start` 换算成**全脚本行号** |
| `query_params.go:184-211` `declaresTSQLVars` | MSSQL 那颗脚本级反向判据（顶层 `DECLARE` 出自身派词的顶层词表） |
| `query_params.go:219-256` `querySlotsInStatement`／`queryParamRows`／`stmtCountOfQueryScript` | 方言分派（generic／未知资产一律不认）＋按 Key 去重收成弹窗行 |
| `query_params.go:258-283` `buildQueryArgs` | 按语句序号排好的 `queryArgs`：先核结构再核值，具名档包成 `sql.NamedArg`、位置档裸值 |
| `query_params.go:291-331` `queryDriverValue` | 四档各自一颗：NULL 绑 `nil`、数值档 `ParseInt`→`ParseFloat` 且**拦下 NaN／±Inf**、日期时间档与过程弹窗**共用同一对判据**（`procDateOnly`／`procTimeStamp`，`exec_procedure.go:79-81`）按三种布局解析、文本档**不裁空白** |
| `query_params.go:333-447` 四颗识别器 | `questionSlots`／`dollarSlots`／`colonSlots`／`namedSlots`；`dollarSlots` 里那颗 `sort.Ints` 是 PG 那一档的全部语义；四颗共同的纪律是"打头字符前面不许是标识符的一部分"（`a$1` 在 PG 是一个合法列名） |
| `query_params.go:468-548` `maskedQueryText`／`skipQuotedRun` | 注释与字面量整段涂白、**长度不变** ⇒ 格子偏移仍指回原文 |
| `query_params_view.go:32-84`（新，399 行） | `queryParamRow`、五档列宽与弹窗尺寸常量（`:41-49`）、`openQueryParamDialog`（`:54-77`，含回填与默认档）／`closeQueryParamDialog` |
| `query_params_view.go:85-115` `confirmQueryParams` | **从控件现读**（`row.value.Editor.Text()`）而不是信 `row.model`，再校验、记账、按 `req.plan` 分流 |
| `query_params_view.go:122-396` | 键盘路由（Esc 不限焦点、Enter 按持焦输入框过滤）、`queryParamDropdownOpen`、`clampQueryParamKind`、`bindQueryParamRow`、六颗排版函数 |

改动的三份既有源文件（11 处）：

| 位置 | 落地形态 | 与计划的差 |
| --- | --- | --- |
| `script_exec.go:815-843` | 唯一的下发点多收 `args []interface{}` 形参，`:826`（查询分支）与 `:837`（写分支）两处调用改成 `args...`；抬头钉死"语句文本一个字都不许改" | **计划表漏了这一处** |
| `view.go:145-174` | `QueryPage.ParamValues` ＋ `paramValue`／`rememberParamValues` | 一致 |
| `view.go:329-339` | 弹窗九格状态（`queryParamsOpen`／`Modal`／`Req`／`Rows`／`List`／`Error`／`Focus` ＋ 三颗控件） | 计划没列状态字段 |
| `view.go:663-672` | 三颗控件构造与 `OnClick` 接线：标题栏 × 与「取消」**都**归 `closeQueryParamDialog`，「确认」归 `confirmQueryParams` | 计划没列接线 |
| `view.go:965-972` | `req.slots = detectQueryParams(...)`；有格子就弹窗并 return | 一致 |
| `view.go:980-1018` | `queryRunRequest` 多 `slots`／`args`；新增 `stmtCount()` 与 `plannedRun()` | **＋2 处**（见下） |
| `view.go:1036` | `startQueryRun` 把 `req.args` 交给协程里的那次 `executeQuery` | 计划没列 |
| `view.go:1185`／`:1199` | `executeQuery` 多收 `args queryArgs`，逐条语句交 `args.forStmt(i+1)`；抬头写清"为什么不能摊平成一份"（四家里只有一家会在客户端拦） | 计划没列 |
| `view.go:3444-3445`／`:3460`／`:3517-3523` | 键盘路由挂进 `else if` 链、`modalVisible` 加一格（否则编辑器快捷键照吃）、弹窗排版块与 `Visible` 同步（遮罩随窗） | 计划没列 |
| `exec_plan.go:63-76` | `planRequest.RunArgs` 一格＋`argFor(i)`（越界回 nil 而不是 panic） | 一致 |
| `exec_plan.go:267-271`／`:278-279`／`:343` | `runPlan` 同一颗分流；`startPlanRun` 改调 `req.plannedRun()`；计划路径逐条交 `req.argFor(i)` | 一致 |

`stmtCount()`（`view.go:998-1006`）与 `plannedRun()`（`view.go:1012-1018`）这两颗是**落地时长出来的**，各有一个具体理由：
前者是因为要问值的语句条数在两条路上来源不同（取计划以已算好的 `plan.Run` 为准、执行重问一次切分器），
而这个数必须是**同一颗切分器、同一段文本**才谈得上对齐；后者是变异电池逼出来的——见 M9 那一格。
`plannedRun` 的存在理由写在它自己的注释里：这条对齐只许有一处真值，否则闸门在自己家里重抄一遍赋值，
生产那一行坏了闸门照绿。

**闸门：三层 37 条函数／81 个新增子用例**（`grep -c '^func Test'` 三个文件各 13／11／13，合计 37；
`wc -l` 为 761／450／548 行；`t.Run` 站点 6／1／3 处）。分三层不是因为"多写点测试更保险"，而是三层各自
覆盖另外两层结构上碰不到的东西：

| 层 | 文件 | 量什么 | 为什么前一层量不到 |
| --- | --- | --- | --- |
| 一 | `query_params_test.go`（13 函数／74 子用例） | 认格子、遮罩、去重、行号、备参数、值档 | 纯函数不经驱动，**测不出"名字在 PG 那一档根本没有意义"** |
| 二 | `query_params_exec_test.go`（11 函数／2 子用例） | 交出去的是什么：语句逐字节、值按 (Ordinal, Name, 类型, 值) 四元组 | 第一层量"我们备出了什么"，量不出接线断、事务走 conn、计划路径丢值 |
| 三 | `query_params_ui_test.go`（13 函数／5 子用例） | 真点击链路上的停下来问／确认派发／取消什么都不做 | 前两层都不碰帧、焦点、编辑器现值 |

第二层的判据一律取自记账驱动本体（`session_test.go` 那套 `sessRecorder`，本批给它加了 `args` 一格与
`argsFor`／`sequence`），**测试不另抄一份"我以为 stdlib 会怎么传"的表**——抄了就是在测自己的想象
（[[gate-evidence-attribution]]）。`argTrace` 只用于值本身可控的那几档，日期时间档不进这里：渲染出来带本机时区
偏移，抄进期望值就得到一条"换台机器才绿"的断言，那一档按 `time.Time` 的字段逐个断。

第三层的判据用 `page.Epoch`，**不用端口计数**——这一条是实测定下来的：这一族的夹具起手那两帧
（`syncProfiles` 认资产、目标库下拉刷候选）自己就拨了一次号，不点执行也数得到 1，于是"取消之后一次都没发出去"
用端口计数归不到点击身上（那个数与点没点无关）。`Epoch` 只有一处会 +1（`beginTabRun`），而 `beginTabRun`
只有派发执行才走到，所以它是"这一页被派发了几次执行"的直读；协程、拨号、会话都在它后面。配套的另两样读数
各挡一半：`page.Running` 挡"标了执行中却没人放回来"，`page.sess` 挡"没派发却先占了服务端一条连接"。
`typeRowValue` 走**编辑器本体**而不是 `row.model`（`query_params_ui_test.go` 那颗助手的注释）：真打字落到的是
编辑器缓冲区，model 只是它上一帧的副本；前后各落一帧都不是客套，理由也写在那颗函数上。

**隐私那条断言配了两道自证**（`query_params_exec_test.go:409`）：只断"哪都没有"是恒绿的——树里没有文件时
它当然成立。所以先断偏好**确实**落了盘（`config.SaveAppSettings` ＋ `os.Stat`，路径问 `config.FilePath` 要，
测试不抄 `%APPDATA%` 目录名），再在同一棵树里放一个**含值的对照文件**、这把尺必须读得到它；剩下"除对照文件外
零命中"才是结论。

**变异 19 颗逐条真跑**（两轮，**两轮结果都记**；五份源文件由脚本 `finally` 还原，并逐处复核"原文在位 1 次、变异体 0 次"）：
第一轮基线 **35 道**全绿，第二轮补了两道闸门之后基线 **37 道**全绿。判据不是"跑绿了"，而是"这一颗坏改动被谁抓住了"。

| 颗 | 坏在什么 | 变红的闸门 |
| --- | --- | --- |
| M1 | 遮罩形同虚设（字符串里的 `?` 也认成参数） | 4 道（含 `TestQueryParamMaskAgreesWithSplitter`） |
| M2 | PG 按出现顺序而不是编号下发 | 2 道 |
| M3 | MSSQL 不再避开 T-SQL 局部变量 | 1 道 |
| M4 | 具名档折了大小写（`:MRN` 与 `:mrn` 并成一格） | 1 道 |
| M5 | 具名值不按语句对齐（全塞进第 1 条） | 2 道 |
| M6 | 空文本偷偷绑成 NULL | 2 道 |
| M7 | 查询分支把值丢了 | 5 道 |
| M8 | 写分支把值丢了（`ExecContext`） | 4 道 |
| M9 | 取计划不带值 | 1 道 |
| M10 | 格子行号忘了语句内偏移 | 1 道 |
| M11 | 「执行」那处分叉改成每次都问（`view.go:966`） | 1 道 |
| M11b | 同一颗分叉的**另一处**（`exec_plan.go:268`） | 1 道 |
| M12 | 弹窗排到派发之后 | 9 道 |
| M13 | 确认读的是上一帧的 model | 1 道 |
| M14 | 「取消」那颗按钮走去执行 | 1 道 |
| M15 | 标题栏 × 走去执行 | 1 道 |
| M16 | 校验不过也关窗派发 | 1 道 |
| M17 | 下次弹窗不回填上次的值 | 1 道 |
| M18 | 值档从 model 反推那一步撤掉 | **★ 没有任何闸门变红** |

三格要写清楚，因为它们是第一轮**没抓住**或**只抓住一半**的：

- **M9 第一版无人报警，而缺口不在闸门数量上**：那时 `TestPlanPathCarriesValues` 在自己家里写了一行
  `req.RunArgs = args`——等于把生产的接线在测试里重抄一遍，于是生产那一行怎么坏，闸门都还在测自己抄的那一份。
  修法不是"再加一条断言"，而是**把接线抽成一颗生产函数**（`queryRunRequest.plannedRun`，`view.go:1012-1018`），
  让 `startPlanRun` 与闸门**调同一颗**。第二轮 M9 只红 `TestPlanPathCarriesValues` 一道——这一句现在读起来
  像"红得不够多"，但它是这一颗唯一的正确形状：坏的是那条接线，抓住的就该是走那条接线的那一道。
- **M11 第一版无人报警**：`>= 0` 让每一击都弹窗，而当时第三层每一道闸门喂的都是**带占位符**的脚本，
  于是"不带参数的那条老路被改道了"这件事结构上没人量。包外其实有一条会红的
  （`exec_plan_test.go:586` 的 `TestPlanButtonStaysClickableWhileQueryRuns`），但它不在电池的名单里——
  **电池的名单本身也是待证伪的回忆**（[[gate-evidence-attribution]] 第 12 型）。补的两道
  （`TestClickExecuteOnPlainScriptNeverAsksValues`／`TestClickPlanOnPlainScriptNeverAsksValues`）都不是"断它不弹"就完：
  各自还断 `Epoch == 1` 与那一条状态串（`"查询执行中..."`／`"执行计划中..."`），所以条件一旦反过来就红，
  不是恒绿。M11 拆成 M11／M11b 是因为那两处 `if len(req.slots) > 0 {` 是同形但**不同文件**的两颗分叉，
  一条变异打不中两处；第二轮各红自己那一道。
- **M18 无人报警，而这一颗按口径就不该报警**：它撤掉的是 `layoutQueryParamRow` 里每帧重推下拉档位那一步
  （`query_params_view.go:318` 的 `row.kind.Selected = clampQueryParamKind(row.model.Kind)`）。这一行的唯一作用是
  "当 `model.Kind` 与下拉自己的 `Selected` 不一致时，以 `model` 为准夹回来"，而**全仓写 `model.Kind` 的只有一处**
  （`:322`，排版时从 `row.kind.Current()` 现读），写 `row.kind.Selected` 的只有两处（`:71` 开窗时按 `model` 夹一次、
  `:318` 每帧夹一次）⇒ 那条"不一致"在今天没有任何来源，撤掉它当然不会有任何一道闸门变红。
  所以这一档写的是**防御线**，不是闸门缺口——记在这里是为了下一批别把它当"漏覆盖"去补一道恒绿的闸门。
  它要防的那个将来是真的存在的：`ParamValues` 一旦哪天从内存改成落盘（§6.17 那条路），读回来的 `Kind`
  就是外部整数，`clampQueryParamKind` 那一步立刻承重——**到那一天要同时补的是"落盘值档越界"那条闸门，
  而不是现在凭空造一条**。

M12 红 9 道是全场最多的一颗，符合预期：那一改动同时把"停下来问的时候什么都没派发"整族打断，
而这一族的判据本来就是三样读数一起看（`Epoch`／`Running`／`sess`）。

**§8.3 全量实跑（2026-09-28，本轮实测而非沿用）**：`gofmt -l internal cmd` 无输出；`go build ./...` 实测 exit=0；
`go vet` 在 `windows/amd64` 与 `windows/386` 两个档都实测 exit=0、零输出（**都是不加管道单独重跑取的退出码**）；
`go test ./... -count=1 -v` **15 个包 ok／FAIL 0／另有 6 个包无测试文件**，top-level **PASS 928 ＋ SKIP 7 ＝ 935**
（上一批 891＋7＝898 ⇒ **净增 37 条函数**，与本批新写的 37 道闸门一致）；嵌套 **315** 条（一级 **291**、二级 **24**、
三级 0，按缩进 4／8 格统计）——其中一级 **81** 条出自本批三个文件（逐名归属：第一层 74／第二层 2／第三层 5），
其余 **210** 条与上一批记的那个 210 逐字对上；二级 24 条**全部是上一批**（`mysql_literal_test.go` 两档 × 12 值），
本批二级净增 0。本包 `sql_query` 单跑 top-level **PASS 351 ＋ SKIP 6 ＝ 357**（上一批 304＋6＝310 之后的 314＋6＝320，
**净增 37** 与该包静态 `^func Test` 计数一致）、一级 249／二级 24、`ok 75.292s`；
`cmd/themecheck` **116 项 PASS / 0 FAIL / 22 张图**（图张数按本轮 `find -maxdepth 1 -name '*.png' -mmin -3` 实数），
**净增 0 项／0 图**，理由与前几批同一句而这次更硬：本批**确实加了新控件**（一列表格行、值档下拉、三颗动作按钮），
但它们全部长在 SQL 查询页的工具栏之下，而 `len(v.pages)==0` 时整条工具栏不排版 ⇒ 离屏截图里根本没有这块。
**闸门名单的三个独立读法互相核对过**：电池里的 `GATES` 名单、`grep '^func Test'` 三文件所得、以及落盘的两份清单
（本轮实测三份各 37 行且逐字节相同）。

**实机欠一组（§10.3 第 ⑰ 组）五项**：① Oracle 那一档驱动会**重扫原始文本**找 `:(\w+)`，而我们的遮罩会把
字面量与注释里的记号涂白——`WHERE note = '时间:now'` 这类脚本在真机上会不会报 ORA-01008，离线**无法证伪**
（本机没有 Oracle 资产、凭据不猜）；② PG 里只出现 `$2` 而没有 `$1` 的脚本，我们只问一格、服务器究竟报什么；
③ 真 MySQL 开了 `NO_BACKSLASH_ESCAPES` 时遮罩与驱动假设不一致会不会漏认格子（与 §10.3 ⑯ 第②项同一个前置）；
④ 一条**夹具自身的实测事实**：起手两帧不点执行也会拨一次号 ⇒ 任何"数端口"的验收在这个套件里都不可归因，
只有用户能验的对应物是"取消之后服务器侧真的没有连接留下"；⑤ 弹窗 620×420、八行一屏在真 DPI／真缩放档下
装不装得下、行内值档下拉点得中不点得中——离屏没有这块画面，只有眼验。

**版本号未动**（仍 `1.17.0+ui`，下一档交付才是 `1.18.0+ui`）。**本批不 commit**（按路线口径，代码留在工作树）。

**基线同源**：这一族**结构上搬不过去**，不是"还没搬"。基线 `db_ops_studio/internal/modules/sql_query/`
没有 `exec_plan.go`（取计划整族副本独有），`view.go:652` 的 `executeQuery` 是"每次执行 `sql.Open` 一条连接、
只留最后一条语句的**单个** `ResultSet`"的形状（`:688-705`），而本批的对齐口径要求**逐条语句各带一份值**；
`components.TextField` 也在基线不存在（基线 `components/` 只有 `modal.go`／`select_box.go` 这两颗对得上）。
⇒ 纯函数那一半（`query_params.go` 的识别与备参数）是方言知识、与 UI 无关，基线若长出带参执行可以直接取；
接线与弹窗那一半要等基线先长出页签会话／多结果集／计划入口这三族才有落点，而那三族正是 §6.20 第 1／2／4 项，
基线一项都没有。副本里新增的十一颗符号在基线逐词 grep 全部零命中。

#### 6.20.15 #7 流式写出：XLSX 走 `StreamWriter`、XLS 走 64KB 缓冲（2026-09-28，方案与落地同节，随 `1.19.0+ui` 出产物）

**范围与口径**：§6.20 表第 7 行「大结果集导出优化」的**编码那一半**。口径按 09-26 待拍 ③ 的拍定结果：**不让位**——仍「导出＝屏幕内容」（导的仍是屏幕上那一份、行数上限就是导出上限），流式只做在「怎么写」上。**本批不做**保存框（今天硬编码 `~/Downloads`，`view.go:3111`，全仓无 `SaveDialog`）与进度／取消（`exportRunning` 只是个布尔）——那两件连同「削峰另一刀」写在下面的「未闭合」里。

**取证（2026-09-28 实测，带 path:line）**：

1. **三条路的现状各不相同**：分派点在 `exportResult`（`view.go:3090`，导出在协程里跑、`snapshotExportPage:3164` 只浅拷贝行、完成经 channel 回投 `drainExportResults:3145`）；**CSV 本来就是流式**（`:3229` 的 `csv.NewWriter`，注释里那条「Flush 不能 defer」是先例）；**XLS 整份驻留**（旧实现 `strings.Builder` 拼完再 `os.WriteFile(..., 0o600)`）；**XLSX 两条代价都在内存里**——`excelize.NewFile()` 的工作表模型整份驻留，且每个字符串都进**共享字符串表**（`SetCellValue` 的字符串档走 `SetCellStr` ⇒ `t="s"`）。
2. **XLSX 这条路此前一条内容断言都没有**：`view_test.go:26` 那条只往 `result.xlsx` 里写了个假字符串 `ok`，`GetRows`／单元格值／表头一概没量 ⇒ 换成流式时「忘了 Flush」「写错格子」「数字样文本被转成数字」都能悄悄过去。**所以这一批的第一件产物是把读回闸门建起来**，而不是先改代码。
3. **等价性是查 excelize 源码定的，不是猜的**（v2.8.1，本机模块缓存）：`SetRow` 对 Go `string` 走 `xlsxC.setCellValue` → `setInlineStr`（`stream.go:388-430`、`cell.go:529-535`）；`SetCellValue` 的字符串档走 `f.SetCellStr`（`cell.go:127-155`）→ 共享字符串。两条路**都**经 `trimCellValue`／`setCellString` 的同一档截断（`TotalCellChars = 32767` rune），**都不**把数字样文本强转成数字 ⇒ 内容与类型不变，差别只在存储形式，而那正是内存收益所在。`StreamWriter` 的 `bufferedWriter` 在缓冲超过 `StreamChunkSize`（`1<<24`）时落 `os.TempDir()` 的临时文件（`stream.go:703-760`）⇒ 用磁盘换内存。`SetRow` 要求行号递增，`Flush` 是写 worksheet 收尾标签的那一步——漏掉就是一份读不开的 xlsx。

**落地（改后行号，全在 `internal/modules/sql_query/view.go`）**：`exportResultXLSX`（`:3188`）改 `NewStreamWriter` ＋ `SetRow` ＋ **显式 `Flush`** ＋ `SaveAs`；`exportResultXLS`（`:3266`）改 `os.OpenFile(..., 0o600)`（**权限沿用旧实现的 0600**——`os.Create` 会松成 0666&umask，而这份文件里是数据库内容）＋ `bufio.NewWriterSize(f, xlsWriteBufferSize)` ＋ 逐行写 ＋ **检查过的 `Flush`**；新增 `xlsWriteBufferSize = 64KB`（`:3286`）与 `writeResultXLSHTML(w io.Writer, page)`（`:3292`，逐行写、不在内存里攒整份，同时是闸门的注入点）。**交付字节与旧实现逐字节相同**（同一段头尾、同一套 `html.EscapeString`）。

**闸门（4 条新函数，全在 `export_stream_test.go`）**：① `TestExportXLSHTMLStreamsRowsAndEscapes`——记录型 writer 数写次数（每行至少 3 次）、与字面量逐字节比、落盘层同字节、写错误能浮出来（**旧实现是 Builder，这一层永不可能失败，这是本批新引入的属性**）；② `TestExportXLSHTMLLargeGridWritesBoundedChunks`——5000 行下**单次写入 ≤ 4096 字节**（整份一次写会是 MB 量级）；③ `TestExportXLSXRoundTripPreservesCells`——**读回来逐格比**（表头＋三行，含中文、前后空格、`</td><script>`、4 万 rune 超长档），并拆开 zip 看 `xl/worksheets/sheet1.xml`：必须有 `t="inlineStr"`、`007` 必须以文本存在（`<v>7</v>` 不许出现）；④ `TestExportXLSXKeepsRowAlignment`——没有列名时不凭空写第一行、空行跳过后后面的行仍落在自己的行号上。

**变异 5 颗，逐条真跑**：M1 删 `sw.Flush()` ⇒ 红 ③④（症状是 `XML syntax error … unexpected EOF`）；M2 整段退回旧的逐格 `SetCellValue`（共享字符串）⇒ **只红 ③ 的 `t="inlineStr"` 那一条**，内容断言全绿（这正是「内容等价、只差存储形式」的实证）；M3 把 `writeResultXLSHTML` 改成攒完一次写 ⇒ **只红 ①②**（写次数 = 1）；M4 删 `w.Flush()` ⇒ 红 ① 的落盘那一格（文件是空串）；M5 XLSX 行号 `r+2`→`r+1` ⇒ 红 ③④（`row 1 has already been written`）。跑完逐处还原并复核（`gofmt` 干净、整包重跑绿）。

**内存 A/B 实测（探针跑完即删——本仓规矩「探针不入库」；复跑形状＝同一夹具两臂 ＋ `runtime.GC()` 后每 2ms 采一次 `HeapAlloc` 取峰值 ＋ 一条只睡 20ms 的空基线臂）**：
- **XLSX** 5 万行 × 8 列（单元格文本约 11MB，夹具自身峰值 28.8MB）：旧（共享字符串＋工作表模型＋`SaveAs`）峰值 **404.8MB**／累计分配 709.5MB；新（`StreamWriter`）峰值 **99.9MB**／累计 **219.9MB**。
- **XLS** 20 万行 × 8 列（约 45MB 文本，夹具自身峰值 111.5MB）：旧形态（整份拼在内存）峰值 **431.0MB**／累计 524.8MB；新（64KB 缓冲逐行）峰值 **184.1MB**／累计 **73.3MB**。
- 扣掉各自的夹具基线：XLSX 可归因峰值 **376MB → 71MB**、XLS **319MB → 73MB**。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go build ./...` 通过、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 932 ＋ SKIP 7 ＝ 939**（上一批 928＋7，净增 4 ＝ 本批新闸门函数数）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变：新闸门没有子用例）、`sql_query` `ok 100.223s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（导出没有像素面，与上一档持平；图张数按本次运行新写入 temp 的 22 个 png 实数）。

**未闭合（三条，都不在本批范围）**：① **保存框**——今天仍写死 `~/Downloads`（待拍 ③ 里"另补保存框"那一半，未做）；② **进度与取消**——`exportRunning` 布尔只能互斥，导出过程中没有任何可读进度；③ **削峰的另一刀**（`applyResult` 双写，实测 78MB）与 `debug.SetGCPercent` 仍记「未授权」，且峰值主要出现在**查询读取期**而不是导出期——本批降低的是**导出期**那一块。另有一条本批新知道的代价：**excelize 的临时文件会随导出体积长在 `os.TempDir()` 所在盘上**（写失败时报的是 `Sync` 的错），小盘机器上要留意。

**版本号未动**（仍 `1.18.0+ui`，下一档交付才是 `1.19.0+ui`）。**本批不 commit**。

#### 6.20.16 #7 保存框与逐行进度：本机「另存为」走辅助进程、状态行读原子量（2026-09-28，方案与落地同节）

**范围与口径**：§6.20 表第 7 行最后两件，也正是 §6.20.15 结尾点名「未闭合」的 ①②：**保存框**（此前写死 `~/Downloads`）与**进度／取消**（`exportRunning` 只是个布尔）。口径仍按 09-26 拍定的 ③「不让位」——**导什么没变**（仍是屏幕上那一份结果集、行数上限就是导出上限），这一批只改「写哪儿」（保存框）与「写出时说不说得清进度」。

**取证（2026-09-28，带 path:line）**：

1. **本仓没有原生对话框这条路**：Gio 没有通用文件对话框，`Win32` 的 `GetSaveFileNameW`/`GetOpenFileNameW` 都是**模态消息循环**——在 UI 线程上等它会把整个窗口冻住（Gio 的帧循环停摆 ⇒ 白屏）。仓里已有先例：目录选择器走**辅助进程**（`local_folder_windows.go` 的 `--dbops-folder-picker`，父进程 `exec.Command(os.Executable(), args...)` 起起来、读 stdout 拿 UTF-8 路径、`cmd.Wait()` 不阻塞 UI）。保存框与它**共用同一条链路**，差别只有两处：命令行多带「初始目录／初始文件名」，子进程换 `getSaveFileNameW` 那颗 proc（两者共用 `OPENFILENAMEW`，见 `local_folder_windows.go:65`）。

2. **「取消」与「选择器起不来」是两件事，不能合成一条**：(a) 用户在框里按取消 ⇒ **什么都不写**（偷偷换地方写等于骗人），状态栏说「已取消导出」；(b) 选择器起不来（非 Windows 桩、辅助进程启动失败）⇒ 退回老行为写到 `~/Downloads`（`exportTargetPath:3512`，仍带避让编号），而不是把一次导出变成一句报错。这两条各自一条闸门（`TestExportCancelledWritesNothing`／`TestExportFallsBackWhenPickerUnavailable`），因为最省事的写法（把 `pickErr != nil` 一起判成取消）会让「非 Windows 上导出直接不能用」。

3. **预填名与兜底名必须同源**：保存框预填 `query_<unix>[set 后缀].<ext>`（`exportDefaultName:3169`），**预填名不追加避让编号**——覆盖与否交给保存框自己（`OFN_OVERWRITEPROMPT`），替用户改名反而是另一种意外；而**兜底路径**要走老的 `exportTargetPath`（重名追加编号），所以 `suffixOfName:3285` 负责从预填名里把 `_set2` 那一段取回来，否则「保存框起不来」时同一秒里连导两次会撞名。

**落地**：

- **平台侧**（`internal/modules/ssh_terminal/`）：`local_folder.go:10-18` 新增模式参数 `--dbops-save-picker` 与 `--dbops-save-dir`／`--dbops-save-name`，`localSavePickerCommandArgs:14`／`localSavePickerRequest:29`／`IsLocalSavePickerProcess:105`／`ChooseLocalSaveFile:117`／`RunLocalSavePickerProcess:122`；`local_folder_windows.go:65` 加 `getSaveFileNameW`，`:119` `chooseLocalSaveFileProcess`（与目录版同形：spawn → 读 stdout → `Wait`），`:187-228` `chooseLocalSaveFileNative`（预填名进 `lpstrFile`、初始目录进 `lpstrInitialDir`、flags 取 `ofnOverwritePrompt|ofnPathMustExist|ofnExplorer`）；`local_folder_stub.go` 给非 Windows 一份「暂不支持」的桩（**桩走的是"起不来"那一支 ⇒ 非 Windows 上导出仍可用**，落回 `~/Downloads`）。`cmd/studio/main.go:74` 加早退分支（与目录选择器那一条并列，都在 Gio 起起来之前）。
- **导出侧**（`internal/modules/sql_query/view.go`）：`View.ChooseSaveFile`（`:377`，`NewView` 里默认注入 `ssh_terminal.ChooseLocalSaveFile`，`:705`——测试注入假框就是改这一个字段）、三个原子量 `exportWritten`／`exportTotal`／`exportPicking`（`:378-380`）与 `exportTarget`（`:381`）、`lastExportDir`／`setLastExportDir`（`:3296`，**只活在进程内存里**：这是"上次选哪儿"的手感，不是一条要同步的偏好）、`exportProgressText`（`:3174`，`total<=0` 只说"正在导出…"，越界读数按满算不画 300%）。`exportResult:3187` 现在：UI 线程先摆状态（"请选择保存位置…"或"正在导出…"）⇒ **在协程里弹保存框**（模态框不能压 UI 线程）⇒ 分派三条写出函数各带一份 `progress` 回调 ⇒ 完成回执经 `exportResults` 回 UI 线程（`drainExportResults:3314` 已认 `cancelled` 一档）。`View.Layout:3729` 那段轮询读三个原子量刷状态行——保存框还在前台时说"请选择保存位置…"，开始写之后逐行进百分比。

**三条新口径**：① **取消 ≠ 换地方写**（见取证 2）；② **导出目录不落设置文件**（进程内存一份，重启即忘——它是手感不是偏好；也避免把"上次导到哪儿"这种痕迹写进明文偏好）；③ **进度读数是"已写出的数据行数"、不含表头**，分母是**选中那一份结果集**的行数（多结果集时页脚已写明"结果集 2/2"，见 §6.20.5）。

**闸门 8 条**（`sql_query` 7 ＋ `ssh_terminal` 1）：纯函数 3（`TestExportDefaultNameAndSuffixRoundTrip` 预填名与后缀往返、`TestExportProgressText` 六格读数含越界与零分母、`TestExportWritersReportEveryRow` 三种格式**每行回调一次**且序号连续）；跨帧点击 2（`TestExportUsesSaveDialogTargetAndRemembersDir` 保存框选中哪儿就写哪儿 ＋ 目录被记住 ＋ 兜底目录**不许**同时落一份、`TestExportCancelledWritesNothing` 取消后零文件且 `exportRunning` 复位）；注入回退 1（`TestExportFallsBackWhenPickerUnavailable`）；状态行 1（`TestExportProgressLineFollowsWrittenRows`，注入三个读数断页脚文本："请选择保存位置…"／50%／100%）；`ssh_terminal` 1（`TestLocalSavePickerArgsRoundTrip` 命令行往返，**并且不能被 folder picker 认领**——两个模式共用一条链路，认错就是弹错框）。

**变异 7 颗，逐条真跑、各归其位（`node` 驱动脚本，`spawnSync` 全量取输出、单独识别 `build failed`，五份源文件 `finally` 还原）**：

| 变异体 | 改法 | 期望红 | 实测 |
|---|---|---|---|
| M1 | 把「选择器起不来」判成用户取消（`case pickErr != nil && false:`） | 兜底那条 | 只红 `TestExportFallsBackWhenPickerUnavailable`，余 7 绿 |
| M2 | 把「用户取消」判成没取消（`case false:` ⇒ 走默认支写兜底） | 取消那条 | 只红 `TestExportCancelledWritesNothing`，余 7 绿 |
| M3 | `exportDefaultName` 丢掉 set 后缀 | 预填名那条 | 只红 `TestExportDefaultNameAndSuffixRoundTrip`，余 7 绿 |
| M4 | 保存框命令行不带预填文件名 | 命令行往返那条 | 只红 `TestLocalSavePickerArgsRoundTrip`，余 7 绿 |
| M5 | CSV 写出不再逐行回调 | 每行回调那条 | 只红 `TestExportWritersReportEveryRow`，余 7 绿 |
| M6 | 保存框开着时页脚不再改口（`if false`） | 状态行那条 | 只红 `TestExportProgressLineFollowsWrittenRows`，余 7 绿 |
| M7 | 页脚读数写成 `exportProgressText(0, total)` | 状态行那条 | 只红同一条，余 7 绿 |

M1／M2 是同一处 `switch` 的两次反向（取消当成错误、错误当成取消），M6／M7 是状态行那一段的两个读法（改口那一半、读数那一半）——两条都要，因为只改读数不改改口时页脚会停在 0%。

**这批为什么没有像素面**：保存框是**操作系统的窗口**（辅助进程里跑，不在 Gio 的帧里），状态行那一行文字用的是既有的状态栏；`themecheck` 仍 **116 项 PASS / 0 FAIL / 22 图**（与 `1.19.0+ui` 持平）。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出（`gofmt -l .` 也干净）、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 974 ＋ SKIP 7 ＝ 981**（上一批 966＋7，净增 8 ＝ 本批新闸门函数数：`sql_query` 389→**396**、`ssh_terminal` 121→**122**）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变：新闸门没有子用例）、`sql_query` `ok 84.714s`。

**未闭合（三条）**：① **原生框的行为只有人眼能验**——`GetSaveFileNameW` 的模态框、预填名与初始目录落得对不对、覆盖确认提示、长路径与中文名，见 §10.3 第 ㉓ 组；进程内闸门验的是「选中的路径被用在哪儿」，**验不到框本身**。② **写出阶段没有"取消导出"**：这一批只做「保存框阶段可取消」＋「写出阶段报进度」，写到一半想停下仍然做不到（要停得把 `io.Writer` 那条路改成可中断的，属另一笔）。**⇒ 已随 §6.20.20 落地（2026-09-29，未发版）**，那一笔留下的边界是 `Flush` 之后那一段（zip／Sync／改名）仍停不下来。③ **削峰那两刀**（`applyResult` 双写 78MB、`debug.SetGCPercent`）仍记「未授权」，与本批无关。

**版本号未动**（仍 `1.19.0+ui`，下一档交付才是 `1.20.0+ui`）。**本批不 commit**。

#### 6.20.17 #11 收尾：高亮关键字表的方言轴，代价在 token 缓存键（2026-09-28，方案与落地同节）

**范围与口径**：§6.20 表第 11 行「方言感知补全/格式化/**高亮**」的最后一件。补全与格式化早在 §6.20.4 就按引擎取词了，留下的是高亮：`sql_highlight.go` 的 `hlKeywords` 是一张**四家并集**，与「页签连的是哪一家」无关。口径沿用 §6.20.4 那一条：**generic（没选资产）取并集**——不知道是哪家的脚本顶多涂得宽，不会涂漏；**选了资产就按本家取词**。

**取证（2026-09-28，带 path:line）**：

1. **词表只有一处**：`hlKeywords`（`sql_highlight.go:70-86`）唯一的读者是分词器里的 `flushWord`（`:107`）。所以这件活的难点不在词表，而在**谁在什么时机算它**。
2. **真正的代价是缓存键**：per-View 的 token 缓存原先是 `if text != v.hlText`（`gvcode_styles.go:25-30` 与 `sql_highlight.go:303-306` 各一份）——**只按文本做键**。两个页签文本一字不差、引擎不同（两边都把 `SELECT 1 LIMIT 1` 摆在那儿是常态）时，切页会沿用上一家算好的 token：MSSQL 页上的 `LIMIT` 仍是关键字色。这正是加方言轴要纠正的那件事，所以**缓存键必须是「文本 × 方言」两格**。
3. **两条执行路径都要接**：活的是 gvcode 那条（`view.go:6291` `page.Editor.UpdateTextStyles(v.gvcodeStyles(...))`），另一条是覆盖层那一套（`paintSyntaxHighlights`）。后者在下一条发现里另有交代，但它同样读这份缓存，所以一起改到同一颗 helper 上。

**落地**：

- `sql_highlight.go`：`hlKeywords` 拆成 `hlKeywordsBase`（`:79`，四家都认）＋ `hlKeywordsExtra`（`:102`，`map[SQLDialect][]string`）；`hlKeywordsGeneric` 由 `unionHLKeywords()`（`:115`）在包初始化时按 base＋extra 算出来（**单一出处**：往 extra 里加一个词，并集自动跟上）；`hlKeywordSetOf`（`:130`）交回某方言的词表，**未知方言退回并集而不是空表**——空表会把整篇脚本涂成普通标识符（静默的坏），并集只是涂得宽。
- 分家那一档只放**确有一家不认**的词：`TOP`＝MSSQL（Oracle／PG 用 `FETCH FIRST`、MySQL 用 `LIMIT`）、`LIMIT`＝MySQL／PG、`GO`＝MSSQL 的批分隔符、`USE`＝MSSQL／MySQL 的切库语句、`RETURNING`＝PG／Oracle 的 DML 子句（MSSQL 用 `OUTPUT`、MySQL 没有）。`OFFSET`（MSSQL 2012+／Oracle 12c+ 都有）与 `MERGE`（除 MySQL 三家有）这批**留在 base**：宁可少分一档，不要按"某家某版本才有"继续拆——那是版本能力表的事。
- 缓存：`View.hlDialect`（`view.go:224`）＋ `View.hlTokensFor(text, dialect)`（`sql_highlight.go:366`，**缓存键两格**）；`View.pageHighlightDialect(page)`（`:357`）走的是补全那颗**同一个** `sqlDialectOf`（`dialect_terms.go:16`），所以候选表与高亮不可能各说一家。
- 两条路径都改为 `v.hlTokensFor(text, v.pageHighlightDialect(page))`；`gvcodeStyles` 的诊断行把「文本变了」改成「文本或方言变了」（带 `dialect=` 字段，现场排查"颜色没变"时能一眼看出是哪一格引起的）。

**闸门 5 条（`highlight_dialect_test.go`，本包净增 5 条）**：

| 闸门 | 断什么 | 形状 |
|---|---|---|
| `TestHLKeywordGenericKeepsLegacyUnion` | generic **一字不差**＝加方言轴之前那张表（72 个词的字面快照） | 双向比（少了谁、多了谁都报），快照独立于实现 |
| `TestHLKeywordSetSplitsDialectSpecificWords` | 分家那一档**双向**：本家有、别家没有 | 只断"本家有"会把"全家都有"判成绿 |
| `TestHLKeywordSetCoversEveryEngine` | 逐个引擎（`config.DatabaseProfileTypes`）都要有自己那一档 | 开头先自证"尺子能分辨"（TOP 在两家的答案必须不同），否则整条恒绿 |
| `TestHighlightTokensFollowDialect` | 分词器真的用了那一档：`TOP`／`LIMIT` 在两家之间类别翻转，generic 按并集 | `SELECT` 当正对照（防"整段都不涂"的假绿） |
| `TestHighlightCacheKeyFollowsDialect` | **缓存键含方言**：两页同文本不同引擎，切页后颜色跟着引擎变、切回来还能变回去 | 走真 `gvcodeStyles`＋真配置缓存，区间映射回文本片段当读法；断言前先自证两页确实解析到了不同方言 |

**变异 5 颗，逐条真跑**：M1 `hlKeywordSetOf` 无论方言都交回并集 ⇒ 红 4 条（分家／引擎覆盖／分词／缓存）；M2 MSSQL 那一档丢掉 `TOP` ⇒ 红 4 条，**其中 `TestHLKeywordGenericKeepsLegacyUnion` 也红**（并集是从 base＋extra 算出来的，extra 少一个词并集就少一个词——这是这条快照闸门该有的连带，不是误报）；M3 缓存键退回「只按文本」⇒ **只红缓存那条**（另 4 条全绿，因为这 4 条各自直接调用带方言入参的分词器）；M4 generic 只交回 base ⇒ 红 2 条（快照＋分词里的 generic 两格）；M5 分词器拿到方言却仍按并集分词 ⇒ 红 2 条（分词＋缓存）。跑完逐处还原（`gofmt` 干净、整包重跑绿）。

**一条顺带发现（不在本批改动范围，先记账不动手）**：**旧的覆盖层着色那一整条链路已经没有生产调用者**。`paintSyntaxHighlights`（`sql_highlight.go:378`）全仓零调用（`grep -rn paintSyntaxHighlights .` 只命中定义与已构建的 `studio.exe`）；它独占写入的 `View.visLines`（`view.go:227`）只被 `logGutterSnapshot`（`:5862`）与 `gutterBaselines`（`:5907`）读，而后两者又只被 `layoutLineNumbers`（`:5821`）调用——`layoutLineNumbers` 同样零调用者。gvcode 迁移之后行号栏与着色都归了 gvcode 自己（活的那句在 `view.go:6291`），这一串是迁移时留下的旧壳。唯一与测试有牵连的是 `gutterBaselines`：`view_test.go:1102/1118` 两条用例在调它。**本批不改它**（删 250 行编辑器绘制链是独立一笔，且需要真机确认行号栏确实全归 gvcode），只把证据留在这里。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出（`gofmt -l .` 也干净）、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 979 ＋ SKIP 7 ＝ 986**（上一批 974＋7，净增 5 ＝ 本批新闸门函数数：`sql_query` 396→**401**）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变）、`sql_query` `ok 73.427s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（本批改的是**已有文字的颜色**，不是新控件：离屏夹具停在没有 SQL 文本的态，量不到色差，与上一档持平）。

**未闭合**：① **实机观感**（哪一档颜色读不读得出来、切页时颜色跟不跟得上）见 §10.3 第 ㉔ 组——进程内闸门量的是"交给样式的区间对不对"，量不到屏幕；② 上面那条旧覆盖层链路的去留；③ 关键字表的**版本维度**（如 `MERGE` 在 MySQL 上确实没有、但 `OFFSET` 在 MSSQL 2012 之前没有）不在本批，属 §6.21 二期那张能力表。

**版本号未动**（仍 `1.19.0+ui`，下一档交付才是 `1.20.0+ui`）。**本批不 commit**。

#### 6.20.18 #9 PostgreSQL 过程弹窗：第四种 OUT 形态（2026-09-28，方案与落地同节）

**范围与口径**：§6.20 表第 9 行「PG 过程/函数 V2」，也正是 §6.12.3 单列的那一档 V2。口径先说清两件：① **这一档做的是「过程」**（`SchemaProcedure`）——执行弹窗的入口只对过程开（`schemaMenuItems` 的 `SchemaProcedure` 一档），函数在本版仍只有「查看源码 / 复制名称 / 重命名」，所以本节说「过程弹窗」而不是「过程/函数弹窗」；② **PG 是第四种 OUT 形态**，与已写的三家**没有共同子集**，所以这一档不是「再加一个 case」——三处必须重写，见下面「三处不能照搬」。

**三处不能照搬（这是本批真正的取舍）**：

1. **回读方式**：MSSQL 的 OUT 是「批次里最后一条 SELECT」（`readProcedureBatch` 靠"最后一段"挑出来）、MySQL 是「会话变量 `@v`，CALL 完再 SELECT 一遍」、Oracle 是「绑定变量，没有第二条语句」；**PG 的 OUT/INOUT 就是 `CALL` 交回的那一行结果集本身**。照搬 MSSQL 的启发式会把"唯一那个行集"当成主结果留在屏幕上，而它其实是 OUT 表 —— 所以 `runProcedurePostgres` 不走 `readProcedureBatch`，直接按位置把返回行的列配回 OUT 形参（`narrowPostgresOutParams`，仍是「参数/值」两列，界面一套渲染）。
2. **OUT 位要不要收值**：PG 的 `CALL` 要求把 OUT 形参也写进实参表（缺了是签名不符），但那些位置**不求值**，官方手册建议写 `NULL`（写值"可能与未来版本不兼容"）。所以生成语句时 OUT 位一律 `NULL::类型`，**用户填在 OUT 行上的值被刻意忽略**（闸门里专门钉了这条：OUT 行填了值也不许出现在语句里）。
3. **函数与过程的差别不进本档**：PG 的**函数** OUT 参数不在调用签名里（`proargtypes` 不含 OUT/TABLE），调用形态是 `SELECT * FROM f(...)` 而不是 `CALL`。函数不进这个弹窗，所以这里一律按 `CALL` 生成——**这不是"忘了"，是范围**（要做函数得先给 `SchemaFunction` 开菜单入口，那是另一笔）。

**取证（2026-09-28，带出处）**：

1. **`CALL` 会回 OUT**：手册原话 "If the procedure has any output parameters, then a result row will be returned, containing the values of those parameters." —— 且**这一档是 PG 14 才存在的**（PG 14 release notes：*Allow procedures to have OUT parameters*）。11～13 的过程根本不可能带 OUT 形参 ⇒ 回读分支在这些版本上走不到，代码不需要为版本分档（探针按版本记）。
2. **`pg_proc` 三个数组的形状**（手册 catalog-pg-proc）：`proargnames` 为 NULL ⇔ 一个形参都没命名；`proargmodes` 与 `proallargtypes` 为 NULL ⇔ **全是 IN**，此时参数类型在 **0 起下标**的 `proargtypes` 里；`proargmodes` 的字母是 `i`/`o`/`b`/`v`/`t`（`b` 是真 INOUT、`t` 是 TABLE 列）。⇒ 目录查询用 `generate_series` 按下标逐个取三个数组、`proargmodes` 为 NULL 时兜 `'i'`、`proallargtypes` 为 NULL 时回落到 `proargtypes[i-1]`（**下标差一是这一家里最容易写错的一格**）。
3. **`'b'` 是 PG 独有的真第三档**：T-SQL 目录里没有「OUT 带初值」这一档（那正是 §6.3.5 那处缺陷的根源），PG 的 `proargmodes` 有。

**落地（两个文件）**：

- **新文件 `exec_procedure_postgres.go`**：`readPostgresProcedureParameters`（`pg_proc` 目录读取）、`resolvePostgresRoutineOID`（没有 oid 时按 schema+名字定位；**命中多个重载就报错**而不是挑第一个——PG 允许同名重载，挑错就是执行到另一个过程上而屏幕上看不出来）、`postgresParamDirection`／`postgresParamIsArgument`（字母→方向；`'t'` **不是**实参）、`postgresProcBaseType`／`postgresProcCharLen`（`format_type` 输出→基础类型与长度上限）、`pgProcLiteral`（**布尔要带引号**：公共那颗给非 Oracle 的是裸 `1`/`0`，在 PG 里会被当整数字面量 ⇒「过程不存在」）、`pgScript`（复制/送进页签用的字面量形态，每个实参带 `::类型`、OUT 位 `NULL::类型`）、`pgBoundCall`（执行用的 `$n` 形态）、`runProcedurePostgres`、`narrowPostgresOutParams`。
- **接线五处**：`script()` 加 PG 分支；`execProcedureSupportedDialect` 加 PG（右键菜单据此给「执行存储过程」）；`readProcedureParameters` 加 PG 分支；`runProcedureCall` 加 PG 分支；`execProcObjectName` 加 PG 分支（双引号＋限定名；以前落 default 会被包成 `[方括号]`）。
- **两条同源纪律**：**执行走绑定、脚本走字面量，但语句形状必须一致**（哪些位置是实参、OUT 位写 NULL、每个位置的 `::类型`），所以两处都从 `call.Params` 一路生成、并在闸门里逐一比对；**空值两边都是 NULL**（留空绑 `nil`、字面量写 `NULL`），否则同一格值在脚本里是 NULL、在执行里是空串。

**闸门 10 条（新文件 `exec_procedure_postgres_test.go` 9 条 ＋ PG 实机探针 1 条）**：脚本逐字节（`CALL "sales"."p_orders"(7::integer, NULL::text, 'ab'::character varying(20), '1'::boolean);`，并断言 **OUT 行填了值也不许发出去**）；绑定的语句与参数（`$1/$2/$3` 连续编号、OUT 位不占号、三条参数形状逐位置比对）；`proargmodes` 五个字母的翻译；目录读取（脚本化 driver：脚本化回的行含**未命名形参**与 **TABLE 列**，断言补 `argN` 且 TABLE 不进参数表、`$1` 绑的是 oid）；空目录报错；重载命中多行报错且**不再发第二条查询**；`runProcedurePostgres` 的语句/绑定/位置配对；`narrowPostgresOutParams` 的缺列补 NULL；无 OUT 时走主结果；PG 过程在菜单里有执行项（**这条以前断的是"不该有"**，V1 那一版钉的是"PG 还没接"，现在反过来钉"必须接上"）。`execProcObjectName` 那条表驱动也补了 PG 一行。

**变异 9 颗，逐条真跑、各归其位**：P1 实参不带 `::类型` ⇒ 红 2；P2 OUT 位照 IN 处理（占号＋绑定）⇒ 红 3；P3 OUT 位参与占号（`slot += 2`）⇒ 红 2；**P4 布尔发裸 `1` ⇒ 只红脚本那一条**（执行走绑定、根本不经过字面量那颗函数——我在期望里多写了绑定那条，实跑纠正）；P5 `'b'` 翻成 IN ⇒ 红 2；P6 TABLE 列当实参 ⇒ 红 2；P7 重载挑第一个 ⇒ 红 1；P8 OUT 回读按列名配 ⇒ 红 1；P9 切换表里去掉 PG ⇒ 红菜单那条。**P2 的第一次写法不算变异**：我把 `pgScript` 的 OUT 分支改成 `if false`，实跑**全绿**——因为 OUT 行的值在夹具里是空的，走 OUT 分支与走 IN 分支产出的都是 `NULL::类型`，两种写法**逐字节相同**。这不是漏覆盖，是夹具给不出差分：于是给脚本闸门补了一条「OUT 行填了值也必须发 NULL」，再改到 `pgBoundCall` 上才成为真变异（这条记进 §6.8 那条「恒相等价变异」的清单）。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 988 ＋ SKIP 8 ＝ 996**（上一批 979＋7：**+9 条闸门、+1 条 SKIP**——SKIP 多的那一条就是本批新写的 PG 实机探针，按凭据规矩默认跳过）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变）、`sql_query` **PASS 401→410 ＋ SKIP 6→7**、`ok 85.594s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（弹窗布局一个字没动，PG 只是多了一档数据来源）。

**订正一条旧结论**：§6.12.3 的 V2 段里写着「PG 11+ 的 `PROCEDURE` 用 `CALL` 却**拿不回 OUT 值**」——**这句是错的，两处都错**：手册（11 与 18 两版都查了）明写有 OUT 形参时 `CALL` 会返回一行；而**过程能带 OUT 形参这件事本身是 PG 14 才有的**（11～13 上根本建不出带 OUT 的过程）。原句大概是把这个"14 才支持"记成了"拿不回"。本节的实现按手册口径走（CALL ＋ 返回行）。

**未闭合（三条）**：① **实机**——探针写好了但按凭据规矩默认跳过，PG 的目录查询与 CALL 回读**一次真库都没连过**，见 §10.3 第 ㉕ 组（其中带 OUT 那一例**只在 PG ≥ 14 的服务器上成立**，低于 14 的按未验记）；② **函数**（`SchemaFunction`）没有执行入口，本批不动（见「三处不能照搬」第 3 条）；③ **VARIADIC 形参**按 IN 处理（实参写数组字面量），界面没有专门的输入形态——真机上如果常用 `VARIADIC`，要单独拍一档。

**版本号未动**（仍 `1.19.0+ui`，下一档交付才是 `1.20.0+ui`）。**本批不 commit**。

#### 6.20.19 #10 查询历史接线：history.db 从「有库无接线」到一处真值落盘（2026-09-28，方案与落地同节）

**范围与口径**：§6.20 表第 10 行剩下的那半（片段那半早在 §6.19 落地）。`internal/db/history.go` 那份 SQLite 引擎在树里放了很久——第二节技术栈表写着「有库无接线」、§6.15 的「没在关的东西」把它记成死代码（"由进程退出兜底，本批不动"）。这一批把它接上，只做一件最小的实事：**每次在查询页签里执行完一条脚本，落一行**；再加一个弹窗能看、能载回编辑器、能清空。SQL 侧**收藏**仍不做（那是另一件，见「未闭合」）。

**三条口径先写在脸上**：

1. **落的是编辑器里那段脚本原文**（选区或全文），**不是**把参数值填进去之后的 SQL。参数化的值按 §6.20.14 的隐私口径只活在页签内存里、一次都不落盘——历史库与它同一条规矩。闸门里有两条钉它：一条在存储层（写进去的语句逐字节等于编辑器原文），一条端到端（真跑一次 `startQueryRun`，断言落库文本里没有那个值，且连接串也没漏进去）。
2. **写失败不打断执行**：查询成功就是成功。历史写不进去（磁盘满、库被另一个实例锁住）只记 `diagnostics` 并把原话留给弹窗顶上那行显示，不把一次成功的查询报成失败。
3. **退出时关库**：接上之后它必须进 `View.Shutdown`（§6.15 那条链的最后一步）。不关的后果在 Windows 上是实打实的：留一个开着 `history.db` 的句柄，下一份产物或部署脚本就删不掉这个文件——本批在闸门里先撞上了一次（见下面「一条自找的坑」）。

**落地（三个新文件 + 六处接线）**：

- **`internal/modules/sql_query/history.go`**（新）：`historyFileName = "history.db"`、`queryHistoryLimit = 200`（弹窗一次读回的条数）、`queryHistoryStatementLimit = 4000`（超长脚本截断并留 `…（已截断）` 标记）、进程内单例 `queryHistoryStore`（**懒打开**：一次查询都没跑过、也没点开过弹窗的会话不碰这个文件）、`openQueryHistory`／`recordQueryHistory`／`queryHistoryEntries`／`clearQueryHistory`／`closeQueryHistory`，以及纯函数 `truncateHistoryStatement`／`historyStatementPreview`（第一条非空行、按 rune 截断）／`historyStatusLabel`／`historyDurationLabel`／`historyRowsLabel`／`historyTimeLabel`／`queryHistoryConnection`（资产名优先、作用域兜底、都没有就留空——不编假名字）／`queryHistoryRunStatus`（成功写「成功」、失败写错误原文，截 200 rune）。
- **`internal/modules/sql_query/history_dialog.go`**（新）：工具栏那颗入口的弹窗。列表六列（时间／连接／状态／行数／耗时／语句预览），失败那一格是**红墨**；点一行 → **开成新页签**（不覆盖当前页签，用户正在写的东西不该因为点了一下历史就没了），连接跟那条历史走；Esc 关；「清空历史」是**两段式**（第一下只改口成「再点一次确认清空」，第二下才真删——历史删了找不回来，而这个按钮就在列表顶上）。
- **`internal/ui/components/...` 与图标集**：新增 `icons.IconHistory`（lucide "history"，两段 SVG 圆弧按 F.6.5 转成绝对坐标三次贝塞尔，控制点用 k=0.5523r 那一档——与 `IconMoon` 同一套做法；转换脚本与逐点校验留在 §6.20.19 这一段的口径里）。
- **接线六处**：`startQueryRun` 的**执行协程**里落库（SQLite 写一行几毫秒，放 UI 线程上就是白掉一帧）；`openHistoryDialog` 的读取也在协程里、经 `historyLoads` channel 回投（与导出、搜索那股同一形状）；`View.Layout` 每帧 drain + 弹窗路由 + `modalVisible` 加一档；工具栏左组第 6 颗（`History` 按钮）；`Shutdown` 末尾 `closeQueryHistory()`；`internal/db/history.go` 加 `Clear(kind)`（按类型整段删，返回条数；`RowsAffected` 取不到时**不**把一次成功的清空报成失败）。
- **DSN 带 `busy_timeout(5000)`**：两份产物（x64/x86）共用同一个 `history.db`（第〇节那条红线），SQLite 的默认忙等时间是 **0**，一边在写、另一边正好也写就会立刻拿到 `SQLITE_BUSY`。5 秒足够让"偶尔同时写一行"退化成一次可忽略的停顿。

**闸门 10 条（新文件 `history_test.go`，另扩两条既有闸门）**：纯函数 2（各格文案与截断：预览按 rune 切、超长脚本留标记、零耗时写 `<1 ms`、零值时间写 `—`）；真 SQLite 2（写读往返 + 清空真的清掉；**参数值不落盘**）；失败降级 1（把 APPDATA 指到一个**文件**上 ⇒ 库打不开，但事实留在模块状态里给弹窗显示，不静默）；**端到端接线 1**（真走 `startQueryRun`：页签、会话、执行协程、回投全在，断言落库的是编辑器原文与页签连的资产名）；跨帧点击 3（工具栏那颗开弹窗＋读回来的那条点开成新页签且**当前页签文本没被动到**、Esc 关、两段式清空）；退出 1（`Shutdown` 之后句柄为 nil，且**重新打开还能读到老数据**——关的是这一次的句柄不是把功能关掉）。既有闸门扩两条：工具栏那条「六颗都在一行、两档宽度坐标逐点相同」把新按钮算进去（第 6 颗）；`closeLoggersForTest` 顺手关历史库句柄（见下面那条坑）。

**变异 8 颗，逐条真跑、各归其位**：H1 执行完不落历史 ⇒ 只红端到端那条；H2 落库语句写成空串 ⇒ 红 4；H3 超长不截断 ⇒ 红 1；H4 状态格不截断 ⇒ 红 1；H5 点行不开页签 ⇒ 红 1；H6 Esc 不关 ⇒ 红 1；H7 清空变一下点就删 ⇒ 红 1；H8 退出不关库 ⇒ 红 1。**期望表里 H1 一开始多写了一格**（我写了"工具栏那条也红"），实跑纠正——那条的种子是直接调 `recordQueryHistory` 写的，与执行路径无关。

**一条自找的坑（值得单记）**：接上历史库之后，全量跑第一次出现四条**与断言无关的**失败——`TempDir RemoveAll cleanup: ... history.db: The process cannot access the file because it is being used by another process`。根因是"跑过查询的用例会在自己的 APPDATA 里留下一个开着的 `history.db`"，而 `t.TempDir` 的清理删不掉被占用的文件（Windows）。处置写在 `closeLoggersForTest` 里（它本来就是"释放句柄让 temp 能删掉"那个 helper）：构造夹具时关一次、`t.Cleanup` 再关一次。**还有一条顺序纪律**：种子数据必须写在夹具构造**之后**——夹具构造里的那次关闭会把先前写的库换成一个空库，症状是"弹窗里读到 0 条历史"，而那看起来像功能坏了。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 997 ＋ SKIP 8 ＝ 1005**（上一批 988＋8，净增 9 ＝ 本批新写的 9 条闸门函数）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变）、`sql_query` `ok 158.285s`（**这一档明显高于前面几轮的 73～85 秒，是本机负载，不是回归**——同一份代码在轻载下重跑过 62 秒）、`themecheck` **116 项 PASS / 0 FAIL / 22 图**（弹窗是新界面但其实体不在离屏夹具的空态里 ⇒ 无像素面）。

**未闭合（三条）**：① **SQL 侧收藏**仍没有（只有 HTTP 那份 `api_client/favorites.go`）——本批只做历史；② **两份产物同时写 `history.db`**：DSN 带了 5 秒忙等，但"真的同时写"没有实机验过（见 §10.3 第 ㉖ 组）；③ 历史**只记查询页签的执行**，存储过程弹窗的执行与执行计划没有落库（要接是同一个调用点的邻居，留给下一笔）。

**2026-09-28 同日订正（写入侧改成开合）**：落地之后的全量跑里 `TestDialogConfirmDispatchesTheRun` 报过 `TempDir RemoveAll cleanup: … history.db: being used by another process`——根因是**执行协程还没结束**（那个用例只验「确认后派发了执行」，不等它跑完），而历史写入就在那个协程里：它可能在用例收尾之后才去开库，句柄留到临时目录清理时。处置：`recordQueryHistory` **写一行就 Open／Insert／Close**，读那一侧（弹窗）仍用单例、由 `Shutdown` 关。顺带收益：两份产物共用同一个 `history.db` 时，句柄开着的时间从「整个会话」缩到「一次写入」。（§6.21.20 记了同一条。）

**顺带一处文档订正**：§6.15 那张「没在关的东西」表里原本列着「SQLite 历史库（`internal/db/history.go:117`，`OpenHistoryStore` 无调用者，死代码）」——本批之后它不再成立，已从那张表里删掉（见 §6.15.1）。

**版本号未动**（仍 `1.19.0+ui`，下一档交付才是 `1.20.0+ui`）。**本批不 commit**。

#### 6.20.20 #7 最后一格：写出阶段可取消（2026-09-29，**口径已拍定、代码已落地**）

**范围**：§6.20 表第 7 行剩下的最后一格，也就是 §6.20.16 结尾点名的未闭合 ②「写出阶段没有取消导出」。
**这一批必须和"半份文件"一起做**：§6.22.5 ① 早就把「导出不是原子写 ⇒ 半途失败留下截断残骸／静默覆盖同名旧文件」
这个 hazard **明确归到 #7 同批**（原话是"不单开一笔——单开会出现导出改两次"），而"取消要停在哪一格"这个答案
本身就决定那半份文件的命运。削峰那两刀（`applyResult` 双写、`debug.SetGCPercent`）仍记「未授权」，不在本批。

**取证（2026-09-29，带 path:line）**：

1. **写出这条路的形状**：`exportResult`（`view.go:3491`）在 UI 线程摆状态 ⇒ 协程（`:3534`）弹保存框 ⇒
   分派三条写出函数（`:3567-3576`）⇒ 回执投 `v.exportResults`（`:3577`）⇒ `drainExportResults`（`:3615`）翻成状态行。
   三条函数都是**一路写到底**：`exportResultCSV:3707` 从 `os.Create(path)` 起句柄就对着最终目标，
   `exportResultXLS:3747` 同形（0600），`exportResultXLSX:3663` 唯一碰目标的是最后那句 `f.SaveAs(path)`。
   而进度已经是**逐行**的 `progress(index+1)`（`:3697`／`:3727`／`writeResultXLSHTML :3802`）——
   **这一格正好就是取消检查该待的地方**，所以"可取消"不需要新造接缝，只需要把 ctx 递到这三处。
2. **仓里取消的先例有两族**，本批两族都用：(a) `context.WithCancel(v.lifecycleContext())` 并把 CancelFunc 存在 View 上
   （对象树搜索 `view.go:383`＋`:2178-2192`、查询执行 `query_timeout.go:30/:45`、`cancelQuery:1167`）；
   (b) SFTP 那条「中止就把半份文件收掉」`sftp_engine.go:127-141` 配 `abandonTransfer:320-327`，
   注释把顺序的理由写死了：**先关句柄再删**，Windows 上句柄没关就删是 sharing violation，残骸照样留在原地。
   §6.20.12 那条「cancel 与判据必须一起改」在本批的同形物是：**掐 ctx 与"别再落盘"必须落在同一个 ctx 上**——
   只掐不检查就是照旧写完。
3. **半份文件不能只回答"取消时删掉"**，因为目标可能是用户**已有的文件**：保存框带 `ofnOverwritePrompt`
   （`local_folder_windows.go:226`）＝覆盖是被允许的操作（§6.20.16 取证 3 的口径），而 `os.Create` 在**建文件那一刻**
   就已经把旧内容截断了。于是"取消 ⇒ 删掉这一份"会把用户原本存在的那份删掉——**这是本批会引入的新洞**，
   不是既有行为的毛病。仓里对此早有现成件：`atomic_file.go:19 writeAtomicFile`（同目录 `os.CreateTemp` → Write →
   Sync → Close → Rename，任一步失败删临时文件），§6.22.1 给它的理由与这里一字不差。
4. **改名可以替换已存在的目标**（不必自己写 Delete＋Rename）：Go 的 `os.Rename` 在 Windows 走
   `MoveFileEx(…, MOVEFILE_REPLACE_EXISTING)`（`internal/syscall/windows/syscall_windows.go:307-317`）。
   同卷改名是原子的 ⇒ 读者只会看到旧的一份或新的一份。**临时文件必须建在目标同目录**，跨卷时 Windows 的
   改名直接失败，这一条由 G2 钉住。
5. **XLSX 那一路有两条库内事实要先读本体再说方案**（excelize v2.8.1，本机模块缓存）：
   - `SaveAs`（`file.go:70-84`）干两件事：校验**目标名后缀**在 `supportedContentTypes` 里，再按 `os.ModePerm`(0666)
     **就地**开文件写。改走临时文件后这一句要换成 `f.Write(w)`（`file.go:106-110`），而 `WriteTo` 里那个校验挂在
     `if len(f.Path) != 0` 上——`f.Path` 为空（我们只用 `NewFile`）时**整段跳过**。
     ⇒ 可见行为变化一条：用户在框里把名字改成不带 `.xlsx`，今天是一句 `unsupported workbook file format`，
     改后是"用户选什么名字就写什么名字"，与 CSV／XLS **同一口径**（那两家今天本来就不看后缀）。
     这一条要**钉成闸门**（G3 的 XLSX 子档），不许当顺手意外。
   - `StreamWriter` 的缓冲越过 `StreamChunkSize`（1<<24＝16MB）会在 `os.TempDir()` 落一个 `excelize-*` 临时文件
     （`stream.go:736-760`）；清掉它的是 `f.Close()`（`file.go:100-102` 遍历 `f.streams` 调 `rawData.Close()`，
     而 `bufferedWriter.Close` 里 `defer os.Remove(…)`）。现有的 `defer f.Close()`（`view.go:3665`）**已经在做这件事**，
     但"取消不留 excelize 临时文件"这句目前只是从库源码读出来的 ⇒ 本批给它一条真闸门（G5，把 `TMP` 用
     `t.Setenv` 挪进可数的目录，且行数要够越过 16MB 才算证到）。
   - `Flush`（`stream.go:655-668`）是写 worksheet 收尾标签那一步（§6.20.15 已记），真正的 zip 在 `Write`／`SaveAs`
     里的 `writeToZip`（`file.go:165-196`，逐条 stream 走 `rawData.Reader()` ＋ `io.Copy`）——**这一段没有逐行接缝，停不下来**。
     所以"行写完了、还没落盘"那一档页脚该说什么，是这一格自己的问题（口径 ④）。
6. **入口与状态**：`exportRunning` 是 UI 线程布尔（`:409`），`exportPicking` 是原子量（`:415`），页脚每帧读它们刷
   状态行（`:4036-4043`）。保存框是**无主窗口的模态框**（`local_folder_windows.go:219` `hwndOwner: 0`，
   且 `lpstrDefExt` 没填、筛选器是 `*.*`）⇒ 框开着时我们这颗窗照样能点，而今天这时点「导出」是
   `if v.exportRunning { return }`（`:3492`）**一句都不说**——与本仓「点了要说出为什么没动」那条口径相反
   （`sql_toolbar.go:33-37` 的注释、§6.20 第 2 项）。这一格顺手补掉。

**口径（四条；②与④会改动既有的可见行为，请逐条过板）**：

- **① 取消只在写出阶段给入口**。保存框阶段不给取消——那是操作系统窗口自己那颗 Cancel 的活，我们不杀辅助进程
  （`ChooseLocalSaveFile` 里面是 `cmd.Wait()`，要打断它得改 exec 通路，属另一件事）。写出阶段的入口是
  **结果框那一行的「导出」换成一颗 IconStop「取消导出」**（`view.go:7044-7065` 那一段），与 §6.20.9 事务那颗按钮
  同形——「开着时它**换成**另一颗，不是并排长出三颗」，宽度只减不增。保存框开着时点「导出」⇒ 明说"上一次导出还在等保存框"。
- **② 写出改走「同目录临时文件 ＋ 成功才改名替换」**，三格式共用一颗 `writeExportFile(ctx, path, fn)`（照 `writeAtomicFile`，
   收尾**先 Sync 再 Close 再改名**；失败时**先 Close 再 Remove**，理由抄 `abandonTransfer`）。这样取消／写失败／磁盘满
   都**碰不到目标**：新文件不存在就没有文件，旧文件保持旧内容。两条代价如实写明：
   (a) 目标还开在 Excel 里时失败**变晚**（写完才在改名那一步撞锁）⇒ 加一次**早探**（对目标用 `O_WRONLY`、
   **不带** `O_TRUNC` 打开一下再关，打不开就当不能写）；探到能写也不等于改得动，改名那步的错照样如实回报。
   (b) 目标目录里多一个瞬时临时文件，进程被强杀时留下 `.dbops-*` 残骸——与 §6.22.1 对配置文件同一个已接受取舍。
- **③ "已取消导出"只用于真被中止的那一次**：判据是 `err != nil && ctx.Err() != nil`。取消点晚了而文件已经落盘时，
   回执仍是"已导出（N 行 → 路径）"——**不许把屏幕上存在的那份说成已取消**。这是 §6.20.16 取证 2
   「取消 ≠ 换地方写」的同一条纪律的另一半（那一半说不要偷偷写别处，这一半说不要骗人说没写）。
- **④ 页脚在"行写完、还没落盘"那一档改口成「正在写入磁盘…」**。现有 `exportProgressText:3478` 在
   `written == total` 时报 100%，而 zip＋改名这一段确实停不下来——挂着 100% 会让人以为卡死。
   两处既有断言随这一条一起改（`TestExportProgressText` 的 `{3,3}` 那一档、`TestExportProgressLineFollowsWrittenRows`
   的 100% 那一行），按 §6.21.31 的教训如实记账，不当回归。

**改动面（五处）**：`View` 多两格（`exportCancel context.CancelFunc` 只在 UI 线程写；`CancelExport *components.IconButton`）；
`exportResult` 建 ctx 并把三条写出函数换成吃 ctx 的形状，回执分类按口径 ③，`Shutdown`（`:838-857` 那一族）
也掐这一颗——今天退出时正在写的导出会一路写完；三条写出函数与 `writeResultXLSHTML` 加 ctx 形参
（**签名一改，既有调用点跟着改**：`export_stream_test.go:75/93/107/126/161/242/264/340-342`、`execution_feedback_test.go:215`）；
新 helper `writeExportFile`；结果框那一行按口径 ① 条件渲染那颗 IconStop。

**闸门计划（原八条，实跑到第九条；全部进程内、不连库、不需要凭据）**：

| # | 闸门 | 判据 | 形状 |
|---|---|---|---|
| G1 | `TestWriteExportFileReplacesOnlyOnSuccess` | `fn` 返回错时目标的**内容与存在性都不变**（旧文件还是旧内容＝口径 ② 的全部价值）；成功时目标内容就是 `fn` 写的；两种收尾目录里都只剩目标一份 | 真文件 IO ＋ `t.TempDir()`，同区配正对照 |
| G2 | `TestWriteExportFileKeepsTempOnSameVolume` | 注入的 `fn` 里读 `w.Name()`，其目录必须**等于**目标所在目录（跨卷改名不是原子的事，Windows 上直接失败） | 纯函数 |
| G3 | `TestWriteOutStopsRightAfterCancel` | 三格式各一档：进度回调在第 k 行掐取消 ⇒ 交回 context 错、回调次数**停在 k**（不再涨）、目标位置**一个文件都没有**（含临时件）。XLSX 那一档另加"后缀不是 `.xlsx` 也照写"（口径 ② 的可见变化钉死） | 真写出函数 |
| G4 | `TestWriteOutWithCancelledContextCreatesNothing` | ctx 一进函数就已是取消态 ⇒ 目录里连临时件都不该出现（早退排在 `CreateTemp` **之前**） | 三格式 |
| G5 | `TestExportXLSXCancelLeavesNoTempBufferFile` | `t.Setenv("TMP", dir)` ＋ 行数够越过 16MB ⇒ 取消后 `dir` 为空。钉的是"靠 `defer f.Close()` 清掉 `excelize-*`"这一句现在是**从库源码读来的**这件事 | 真 XLSX 写出 |
| G6 | `TestExportReceiptClassification` | 四格表：中止／写完才点取消／真失败（磁盘错）／没取消也没失败 ⇒ 口径 ③ 的分类，**"已取消"与"已导出"不许互相串** | 纯函数 |
| G7 | `TestStopButtonAppearsOnlyWhileWriting` | 空闲扫不到；保存框阶段扫不到（且这时点「导出」说的是"还在等保存框"）；写出阶段扫得到、同时「导出」那颗**扫不到** | `reveal` 命中区扫描 |
| G8 | `TestStopClickCancelsInFlightExport` | 注入 `exportWriteOverride`（先例 `view.go:396-398` 与 `ChooseSaveFile`）让写出那一步阻塞，测试点下停止后才返回 ⇒ 断 ctx 真被掐、回执按已取消、`exportRunning` 复位、页脚不再挂百分比。走的是 `exportResult`→协程→分类→`drainExportResults` **整条**生产路，只把"真去写文件"换成计数器 | `input.Router` 跨帧 |
| **G9（落地时新增，方案里没有）** | `TestCancelAfterLastRowStillBlocksLanding` | 取消排在**最后一次**进度回调之后（行全写完了、还没落盘）⇒ 三格式各一档：交回 context 错、回调**报满**行数（这一档掐的是落盘不是写出）、目标目录仍一个文件都没有 | 真写出函数 |

**搬家说明（2026-09-29，见 §6.22.7）**：G1／G2 钉的是那颗 helper 本身，随它一起搬进新包
`internal/exportio`，名字从 `TestWriteExportFile…` 改成 `TestWriteAtomic…`（上表保留落笔当时的名字，
逐条对照表在 §6.22.7）。G3～G9 仍留在 `sql_query`——它们钉的是那三家写出函数与那颗按钮，归消费者。

G8 与 G3 是**配对**的：一条证"点了会掐 ctx"，一条证"掐了就不落盘"。缺任一条，另一条都恒绿——
这与 §6.20.12「只 cancel 不改判据＝一半」是同一条纪律的两种写法。注入件只替掉写出，
格式分派那一张 `switch`（`:3567-3576`）由 G3／G4 用真函数覆盖。

**变异计划（预告十颗）⇒ 实跑十二颗，逐条真跑、`execFileSync` 不过 shell、`finally` 还原并逐字节比对**
（脚本 `.tmp-mut20.js`，跑完即删；一颗逃逸不当场中断，红名单逐颗记下来收尾给总表）：
M1 CSV 循环里删掉 ctx 检查（**红 G3**）／**M2 预告那颗拆成三颗**：M2a CSV「落盘前」那道不检查、
M2b XLS 同、M2c XLSX 在 `sw.Flush()` 之前不检查（**三颗全红 G9**）／
M3 helper 失败时不删临时件（**红 G1、G3**，连带 G9）／M4 helper 失败时也改名（**红 G1、G3**，连带 G9）／
M5 临时件改建在 `os.TempDir()`（**红 G2**）／M6 分类退回 `err != nil`（**红 G6**）／
M7 停止按钮无条件渲染（**红 G7**，连带六条既有导出点击闸门——那颗一换，「导出」的命中区就没了，
连带红是这条口径的**代价**而不是别的缺陷，如实记）／M8 `cancelExport` 不掐 ctx（**红 G8**）／
M9 `written >= total` 仍走百分比（**红两条既有断言**：`TestExportProgressText`、
`TestExportProgressLineFollowsWrittenRows`）／M10 撤掉 `defer f.Close()`（**红 G5**）。

**本批最重要的一条是 M2 的第一版：它全绿**。删掉 XLSX 那句 `Flush` 之前的 `ctx.Err()`，G3 与 G5
一条都没红——因为它们把取消排在**第 2 行**，那一档被循环里那道检查接住了，循环之后**再没有下一行**，
落盘前那道永远走不到。也就是说这道检查当时是**没有闸门覆盖的代码**，而它在的位置恰恰是
未闭合 ① 那一格（"行写完了、还没落盘"）。修法不是给变异找别的证据，而是补一条把取消排到
**最后一次回调**上的闸门（G9），三格式各跑一次；顺带发现 **XLS 压根没有这道检查**（CSV／XLSX 都有），
补齐成同形。这条与 §6.21.31 那条「变异落在真会走到的行」是同一族，但方向相反：
不是变异落空，而是**生产的这道检查落空**——只有把取消的时机当参数试出来，才知道它归谁管。

**§8.3 与像素面**：新增控件只在"导出在飞"的那几帧排版，离屏夹具里没有这一帧（同 §6.20.16 那条理由：
保存框是操作系统的窗、页脚是既有状态栏）⇒ `themecheck` 预计仍 **116 项 PASS / 0 FAIL / 22 图**，
计数不动的因果写在这里而不是留白。那颗按钮的真实宽度与窄窗挤压只能实机看 ⇒ §10.3 新开一组（第 ㊵ 组）。

**未闭合（提前写明，不藏进落地；落地后 ① 的边界挪后了一格）**：① **`Flush` 之后那一段停不下来**
（zip／Sync／改名），口径 ④ 只解决"看得见"——落地后"行写完、还没 `Flush`"这一档三格式都拦得住（G9），
拦不住的是 `Flush` 之后 **〔已由 §6.20.21 闭，2026-09-29 同日后续批：落盘那一路的每一笔写入现在都必须过
`exportSink` 那道 ctx 检查，zip 段与 Sync 之前都拦得住；新的边界只剩 `os.Rename` 那一句本身〕**；
② 保存框阶段的取消仍只有操作系统窗自己的 Cancel（本批不杀辅助进程）；
③ **两个跟踪页的导出**（`mssql_profiler/export.go`、`oracle_profiler/export.go`）仍是就地写、无进度无取消，
它们不走这颗 helper，属 §6.7／§6.8 的邻居，本批不动；
④ 进程被强杀留下的 `.dbops-*` 残骸不做启动清理（与 §6.22.1 同一取舍）。

**落地（2026-09-29）**：四条口径全部按建议档实施，三条拍板项（①②④）由用户逐条认可。
新文件 `export_cancel_test.go`（G1～G9，九条全新）；`view.go` 改五处（`CancelExport` 控件与条件渲染、
导出状态块多 `exportCancel`／`exportWriteOverride`、`exportResult` 建 ctx 与"还在等保存框"那一句、
`writeExport`／`exportWasInterrupted`／`cancelExport`／`drainExportResults` 复位把手、
三条写出函数 ＋ `writeResultXLSHTML` 吃 ctx ＋ 新 helper `writeExportFile`／`probeExportTarget`）；
既有调用点随签名改八处（`export_stream_test.go` 七处、`execution_feedback_test.go:215` 一处），
两处既有断言随口径 ④ 改口（`TestExportProgressText` 的 `{3,3}`／`{9,3}` 档、
`TestExportProgressLineFollowsWrittenRows` 那一行）。

**与方案的出入（五条，逐条写明，不当意外）**：
① **`Shutdown` 不显式掐这一颗**（方案改动面写的是"也掐这一颗"）：这一轮的 ctx 派生自
`v.lifecycleContext()`，退出时父 ctx 一断它就断，比在 `Shutdown` 里补一句 `v.exportCancel()` 更少一处
可以忘的地方；代价是"靠派生关系"这件事由 ctx 的构造那一行证明，不是由 `Shutdown` 的代码证明。
② **三格式的落盘权限统一成 0600**（`os.CreateTemp` 的名义权限）：CSV 改动前是 `os.Create` 的 0666&umask、
XLSX 改动前是 `SaveAs` 的 `os.ModePerm`(0666)，现在都跟着临时件那一档收紧——文件里是数据库内容，收紧是
本批的方向，但它是**可见行为变化**，如实记在这里。
③ **XLSX 不再校验目标名后缀**（`File.Write` 走 `WriteTo`，那段校验挂在 `f.Path` 非空上）：
改成"选什么名字写什么名字"，与 CSV／XLS 同口径，由 G3 的 `.dat` 子档钉住（写出的前两字节仍是 zip 魔数 `PK`）。
④ **XLS 补了一道方案里没有的检查**（`writeResultXLSHTML` 返回之后、`w.Flush()` 之前）：
M2 变异第一版全绿把这一格暴露出来——CSV／XLSX 都有"行写完、落盘之前"那道，XLS 压根没有，
补完之后三家的"取消最晚停在哪"才是同一格。这一条与 G9 是同一件事的两半。
⑤ **`cancelExport` 不 setStatus**：页脚每帧按原子读数刷那一行，在这里写"正在取消…"下一帧就被覆盖，
真要说的那句"已取消导出"来自完成回执（`drainExportResults`）。

**§8.3 实跑（Go 1.20.14，`GOTOOLCHAIN=local`，退出码逐条直取、没接管道）**：
`gofmt -l internal cmd` 无输出；`GOOS=windows GOARCH=amd64`＋`GOARCH=386`（`CGO_ENABLED=0`）
`go vet ./internal/... ./cmd/...` 两条退出码 0；`go test ./internal/... -count=1` 退出码 0（14 个有测试的包全 ok，
`internal/db`／`modules/format`／`ui/icons` 三包无测试文件）、`go test ./cmd/...` 亦 ok；
全仓 top-level（PASS＋SKIP，`-v` 实点）**1097＋9＝1106**〔**计数勘误**：这一行的**拆档**写错了、总数对——
下一行的包级实点（internal 1098 PASS＋7 SKIP）才是准的，加上 `cmd/studio` 那一条 SKIP 应为 **1098 PASS＋8 SKIP＝1106**。
由 §6.20.21 那批的差分反推证实：本批只新增 5 条一级闸门（G10～G14、无子测试），实点 1103 PASS，`1103−5＝1098`；
SKIP 名单实为 7 条 `TestLive*`＋`cmd/studio/TestNativeWindowTransitions`＝8。总数 1106 不动〕
（`./internal/...` 1098 PASS＋7 SKIP＝1105，
`cmd/studio` 那条 SKIP 另计）、一级 318＋二级 24＝嵌套 **342**（净增 9＝G3／G4／G9 各三档子用例）、
`sql_query` `ok 168.166s`（G5 那条 20MB 级夹具在这段时间里，是本轮最贵的一条闸门）；
`go run ./cmd/themecheck` 退出码 0，**116 项 PASS / 0 FAIL / 22 图**（图张数按本次运行时间窗内新写入 temp 的
png 实数）。像素计数不动的因果照 §6.20.16 那条：那颗 IconStop 只在"导出在飞"的那几帧排版，
离屏夹具停在空页态、结果条带压根不在屏上。
**闸门 9 条全新＋2 处既有断言改口＋8 处调用点随签名改／变异 12 颗全红**（一颗先逃逸、补 G9 后才红，见上）。

**版本号未动**（仍 **`1.22.0+ui`**——本批不出产物，按 8.4 号不动；`1.21.0+ui` 是第九份、`1.22.0+ui` 是第十份，
本批落在第十份之后的工作树里，**下一档交付才是 `1.23.0+ui`**），**未 commit**。实机项见 §10.3 第 ㊵ 组。

#### 6.20.21 #7 的最后一格闭完：落盘阶段（zip／Sync／改名）也可取消（2026-09-29，**方案与落地同节**）

**范围**：只闭 §6.20.20 未闭合 ① 那一格——「`Flush` 之后那一段（zip／Sync／改名）停不下来」。
用户口径：「开发 §6.20.20，需要我拍板的部分，按照你的推荐来，直接开发即可」⇒ 本批四条决定全部按建议档实施，
不再逐条过板（每条都在下面写明理由与代价，供事后否掉）。
§6.20.20 那批的东西一条不动：临时件＋成功才改名、回执分类（口径 ③）、那颗 IconStop、页脚「正在写入磁盘…」都不改口。

**取证（2026-09-29，带 path:line）**：

1. **上一批留下的形状就是这一批的洞**：`writeExportFile` 改动前的签名是 `(path string, write func(*os.File) error)`
   （`view.go:3840` 现形），闭包顺利返回之后**直接** `tmp.Sync()` → `closeHandle()` → `os.Rename()`——那三步之间
   一个 ctx 检查点都没有。三家的"落盘"那一步（`exportResultCSV:3934`／`exportResultXLS:3984`／`exportResultXLSX:3806`）
   拿到的是裸 `*os.File`，写进去多少都不回头问。
2. **界面早就给了入口，是写路径不听**：那颗 IconStop 的渲染条件是 `v.exportRunning && !v.exportPicking.Load()`
   （`view.go:7300`），页脚在同一档报「正在写入磁盘…」（`exportProgressText`，`view.go:3509`）⇒
   落盘那一段用户**本来就点得到**「取消导出」，`cancelExport` 也确实掐了 ctx——只是那条 ctx 走到 helper 就断了。
   这一条决定本批"补代码不补入口"：不动按钮、不动页脚文案、不动分类。
3. **XLSX 的 zip 段没有逐行接缝，但目标 writer 的错透得回来**（excelize v2.8.1，本机模块缓存
   `…/xuri/excelize/v2@v2.8.1/file.go`）：`Write:107-110` → `WriteTo:113-137`（`f.Path` 为空，后缀校验整段跳过，
   与 §6.20.20 出入 ③ 同一条）→ `writeDirectToWriter:165-172`：
   `zw := zip.NewWriter(w)`；`writeToZip` 出错时 **`_ = zw.Close()` 把收尾的返回值丢掉、但交回的是 io.Copy 那条错**，
   顺利时 `return zw.Close()`。⇒ **把保护放在写目标这一侧，库里的循环停不下来也没关系**，
   因为它的每一笔都必须经过我们给的这只 writer。
   还有一条顺手捡到：`zw.Close()` 写**中央目录**也走同一只 `w` ⇒ 取消即使晚到"所有条目都写完了"，
   也停在收尾那一笔，而不是原记的"zip 整段停不住"。
4. **zip 段落几笔是实测出来的，而且随内容规模走**：20 行 **2** 笔／300 行 **3** 笔／2000 行 **7** 笔／2 万行 **52** 笔
   （`archive/zip` 把 deflate 攒到末尾才冲出去）。这条**当场改写过 G12 的坐标**：第一版按"第 3 笔之后掐"排在
   20 行夹具上，而 20 行总共只落 2 笔——那一格压根不存在，三条判据会全绿挂在空气上。
   量笔数用的是一次性探针（`zz_probe_test.go`，跑完即删），如今这个事实由 **G12 的 A 趟**永久钉住
   （总笔数 `< after+2` 直接判失败）。
5. **取消时机的四格地图**（本批把 §6.20.20 那条 M2 全绿的教训**反过来正用**：同族检查排在不同格时，
   只有最先接住的那道有覆盖 ⇒ 把取消的**时机**当参数一排，每格各交一条闸门）：

   | 取消排在 | 拦得住的是 | 归这条闸门 |
   |---|---|---|
   | 第 1 行 | 各家行循环里那道 | G3 |
   | 最后一次进度回调 | 各家 Flush 之前那道 | G9 |
   | 闭包顺利返回之后 | helper 排在 Sync 之前那道 | G11（新） |
   | zip 段写到一半 | `exportSink` 每笔之前那道 | G10（新）＋ G12（新） |

**口径（四条，全按建议档）**：

- **① 保护放在"写目标"这一侧，不放在"格式循环"那一侧**：`writeExportFile` 交给闭包的不再是 `*os.File`
  而是包了一层的 `exportSink`（`view.go:3891-3904`），它每一笔先问 `ctx.Err()` 再落盘。
  这样"取消最晚停在哪"由**helper 一处**决定，三家格式各自加不加检查都不影响这一格；
  代价如实写明：**一笔写在途时掐取消，它落完当前这一笔才报错**（`archive/zip` 的写入粒度，不是我们能改的），
  以及 CSV／XLS 这两家的粒度是块（csv 内部缓冲／64KB bufio）而不是行。
- **② helper 里补一道尾检查，排在 `Sync` 之前**（`view.go:3868-3872`）：闭包顺利返回、内容已全进临时件、还没落盘，
  这是取消还能拦住的最后一格。排 Sync 之前而不是"改名之前任意一处"的理由：
  把一次已经停下来的写变成"落盘一半再撤"没有意义。
- **③ 回执分类不动**：还是口径 ③ 那颗 `exportWasInterrupted(ctx, err) = err != nil && ctx.Err() != nil`。
  本批把"说成已取消但其实落了盘"那个窗口从**整段 zip＋Sync＋改名**缩到**只剩 `os.Rename` 那一句系统调用**；
  缩不到零，而这条边界必须在文档里写明（未闭合 ①）。
- **④ 两边同调**：闸门要在这一步的写入笔数上掐取消，就得能在同一个 writer 上插计数器——测试自己抄一遍
  `f.Write(...)` 测的是自己的接线。所以把 XLSX 落盘那一句抽成一颗生产函数 `writeWorkbookTo(f, w)`
  （`view.go:3809-3817`），生产闭包与 G12 都调它，计数器只插在它与 sink 之间。

**改动面（`view.go` 一处类型＋一处签名＋三处接线＋两颗注释）**：
`writeExportFile` 吃 ctx、拿 `*exportSink`、尾部多一道检查（`:3840-3880`）；新类型 `exportSink`（`:3891-3904`）；
新函数 `writeWorkbookTo`（`:3815-3817`）；三家落盘接线 `:3806`／`:3934`／`:3984`；
`exportProgressText`（`:3497` 一段）与 `exportResultXLSX`（`:3798-3805` 一段）两条注释改口——
原文写的是"那一段停不下来"，现在是"那一段也停得住，但看不见逐行刻度"。
既有调用点随签名改**四处**（`export_cancel_test.go:75/93/114/136`，G1 三档＋G2 一档，判据一条没动）。

**闸门计划（五条，G10～G14；全部进程内、不连库、不需要凭据）**：

| # | 闸门 | 判据 | 形状 |
|---|---|---|---|
| G10 | `TestExportSinkRefusesWritesAfterCancel` | 三条分工：掐之前那笔**必须真落下去**（正对照）、掐之后交回的是 `ctx.Err()` 本体且 `n==0`、掐之后**下层文件一个字都不涨**（钉"检查排在落笔之前"） | 真 `*os.File` ＋ 手搭 sink |
| G11 | `TestCancelBetweenWriteAndSyncStillBlocksRename` | 闭包**顺利返回**之后再掐 ⇒ helper 尾检查拦下改名：目标仍是旧的一份、目录只剩那一份、错按"被中止"分类 | 真 helper |
| G12 | `TestXLSXLandingStageCancelStopsTheZipCopy` | 两趟缺一条都恒绿：**A 趟（不掐）**量出 zip 段总笔数并要求比掐点位多出两笔以上（先证明那一格存在），**B 趟（掐在第 3 笔）**`calls` 必须**停在** 3、按"被中止"分类、目标目录一个文件都没有 | 真 XLSX ＋ 真 sink ＋ 计数器 |
| G13 | `TestExportLandingGoesThroughTheSink` | 接线：`writeExportFile(ctx, path, func(w *exportSink) error {` 必须出现 **3** 次、XLSX 交出的是 `writeWorkbookTo(f, w)`、旧两种形状（不带 ctx 的 helper、就地 `.SaveAs(`）都不许回来 | 源码扫描（先例 `TestTableChildrenDispatchIsWired`） |
| G14 | `TestWriteExportFileProbesTargetBeforeWriting` | 目标是只读文件时**动手之前**就失败：交回错、**闭包一次都没被调**（`calls==0`，调过就说明已经建出临时件）、目录只剩那一份旧文件且内容未变 | 真文件 IO，靠 Windows read-only 属性 |

G14 是**本批变异当场逼出来的第二条**（方案里没有），它记的是上一批的账：见下面「与方案的出入」②。

**搬家说明（2026-09-29，见 §6.22.7）**：G10／G11／G14 同样钉的是 helper 本身，随它搬进新包
`internal/exportio`——G11 名字不动，G10 从 `TestExportSinkRefusesWritesAfterCancel` 改叫
`TestSinkRefusesWritesAfterCancel`，G14 从 `TestWriteExportFileProbesTargetBeforeWriting` 改叫
`TestWriteAtomicProbesTargetBeforeWriting`；`writeExportFile`／`exportSink`／`probeExportTarget`
三个名字在仓库里已不存在，现在叫 `exportio.WriteAtomic`／`exportio.Sink`／`probeTarget`（包内私有）。
G12／G13 留在 `sql_query`：前者钉的是 XLSX 的 zip 段真的经过 sink，后者钉的是那三家的接线——都归消费者。

**变异计划（预告六颗，实跑六颗）**：脚本 `.tmp-mut21.js`（`execFileSync`、不过 shell、唯一锚点、
`finally` 还原并逐字节比对、跑完即删）。
**第一版六颗全部"逃逸"，而那是脚本的错不是闸门的错**——模式漏挂在 `-run` 上
（`go test <模式> -count 1 ./pkg/` 把那一长串当成包名，go 报"no such package"、输出里一行 PASS 都没有，
于是每颗都"全绿"）。补了两条自证才跑出真结果：**基线必须逐条点到名**（26 条闸门一条不缺才算跑法有效）、
每颗变异后同样先点名再读 FAIL。⇒ M1～M6 结果：

| # | 变异 | 期待红 | 实得 | 判 |
|---|---|---|---|---|
| M1 | sink 删掉 ctx 检查 | G10、G12 | G10、G12 | 如期红，集合完全一致 |
| M2 | sink 先落笔再判错（顺序写反） | G10 | G10 | 如期红。**G12 抓不到**：计数器对报错那一笔不计数，`calls` 照旧停在 3——顺序写反只有 G10 的"下层内容／`n`"那两条看得见 |
| M3 | helper 删掉 Sync 之前的尾检查 | G11 | G11 | 如期红，且 G3／G9 一条没红＝四格各归一条得证 |
| M4 | helper 把 ctx 接错给 sink（递 `context.Background()`） | G12 | G12 | 如期红。**G10 抓不到**：它自己构造 sink，够不着生产接线；接线由 G12 与 G13 分钉 |
| M5 | XLSX 落盘改回就地的 `f.SaveAs(path)` | G13 | G13 ＋ G3 | **红得更多**：G3 里红的只有「后缀不是 `.xlsx` 也照写」那一档（`export_cancel_test.go:201: 非 .xlsx 后缀写出失败: unsupported workbook file format`），三个取消子档 a.csv／b.xls／c.xlsx **全 PASS** ⇒ 见「与方案的出入」① |
| M6 | 删掉 `probeExportTarget` 调用 | G14 | G14 | 如期红，且 §6.20.20 那九条（G1～G9）**一条都没红**＝那条覆盖缺口坐实 |

六颗**无逃逸**；一颗"红得更多"如实记账，不当加分。

**与方案的出入（五条，逐条写明，不当意外）**：
① **G13 的口径被 M5 当场收窄**：注释原文写"改成 `SaveAs` 在行为闸门上是看不见的"，实测要说准——
看不见的是**取消那三条判据**（第 2 行的取消被循环里那道接住，永远走不到 `SaveAs`），
看得见它回来的是 G3 那条**后缀校验**的既有断言。已在 `export_landing_cancel_test.go` 的 G13 注释里改写并附失败原文。
② **G14 不在方案里**：M6 那一族形状是"删掉一道护栏、闸门全绿"，而它删的是 §6.20.20 加的 `probeExportTarget`
——上一批九条闸门**没有一条钉它**。这颗 probe 管的是最常见的失败形状"目标还开在 Excel 里"，
删掉之后错的不是报错内容而是**报错的时机**（从"没动手"挪到"整份写完＋留下临时件"），
所以判据不看"交回错"而看**闭包有没有被调过**。这是上一批的账，本批补上，不改 §6.20.20 的落地正文。
③ **变异脚本第一版假绿**（见上面变异计划那段）：跑法失效看起来和"代码没问题"一模一样。
这条与本仓 §6.20.20 的 M2 全绿、内存里那条「`execSync` 过 `cmd.exe` ⇒ 八颗假绿」同族，形状不同：
前两条是"变异落空／跑法被 shell 吃掉"，这一条是**期待变红的那条命令根本没跑到**。
④ **尾检查排在 `Sync` 之前**（方案写的是"改名之前"任意一处）：代价是 Sync 与改名那两句之间不再有新检查点——
那一段只有一笔系统调用，往里放检查就是自欺。
⑤ **CSV／XLS 两家从 sink 得到的不是"新增一格"而是"块粒度的兜底"**：它们本来就有行级检查（G3）与
Flush 前检查（G9），本批给它们新增的可用拦点是 G11 那道尾检查；G10／G12 钉的是 XLSX 的 zip 段。
把这一条写清，免得后人以为三家在 sink 上多了一样的覆盖面。

**§8.3 与像素面**：本批不改任何排版（按钮、页脚、框都不动）⇒ `themecheck` 计数预计不动，
因果写在这里而不是留白。真机上"正在写入磁盘…那一档能不能掐掉"是 §10.3 第 ㊵ 组 ② 的**改口项**，见下面更新。

**落地（2026-09-29）**：代码与闸门全部按上面的口径实施，`view.go` 一处类型＋一处签名＋三处接线、
新文件 `export_landing_cancel_test.go`（G10～G14）、`export_cancel_test.go` 四处调用点随签名改。

**§8.3 实跑（Go 1.20.14，`GOTOOLCHAIN=local`，退出码逐条直取、没接管道）**：
`gofmt -l internal cmd` 无输出；`GOOS=windows GOARCH=amd64`＋`GOARCH=386`（`CGO_ENABLED=0`）
`go vet ./internal/... ./cmd/...` 两条退出码 0；`go test ./internal/... ./cmd/... -count=1 -v` **退出码 0**
（15 个 `ok` 包＝internal 14 ＋ `cmd/studio`；6 个包无测试文件：`internal/db`／`modules/format`／`ui/icons`／
`cmd/editorprobe`／`cmd/iconbuilder`／`cmd/themecheck`）；
全仓 top-level（`-v` 实点）**1103 PASS＋8 SKIP＝1111**（净增 5＝G10～G14 五条一级，本批五条闸门都没有 `t.Run` 子测试）、
一级 318＋二级 24＝嵌套 **342**（与上一批同＝不变）；SKIP 名单实为 7 条 `TestLive*` ＋
`cmd/studio/TestNativeWindowTransitions`＝8；`sql_query` `ok 87.126s`（上一批同包记 168.166s，本轮更快是
**机器负载**差异不是回归——本轮 G12 只多了一次 2000 行工作簿，约 0.04s）；
`ssh_terminal 46.799s`／`settings 20.283s`／`ui/components 15.894s`；
`go run ./cmd/themecheck` 退出码 0，**116 项 PASS / 0 FAIL / 22 图**（图张数按本次运行时间窗内新写入 temp 的 png 实数）。
**闸门 5 条全新／变异 6 颗全红（无逃逸，一颗红得更多已如实记）＋ 1 条既有闸门口径收窄（G13）＋ 1 条上一批的覆盖缺口补上（G14）**。
**顺带一条计数勘误**已写进 §6.20.20 的 §8.3 段（那里 top-level 拆档写作 1097＋9，实为 1098＋8，总数 1106 不动）。

**未闭合（提前写明）**：① **`os.Rename` 那一句本身停不下来**——改名是单条系统调用，取消晚到这一步回执仍是
「已导出（N 行 → 路径）」，口径 ③ 不许把它说成已取消；这一格现在是全链路唯一剩下的"点晚了就来不及"；
② **保存框阶段**（沿用 §6.20.20 未闭合 ②）：仍只有操作系统窗自己的 Cancel，本批不杀辅助进程；
③ **两个跟踪页的导出**（沿用 §6.20.20 未闭合 ③）：`mssql_profiler/export.go`、`oracle_profiler/export.go`
仍就地写、无进度无取消，它们**现在也不走这颗 helper**；
〔**已闭合（2026-09-29，§6.22.7）**，并**订正这一句的文件名**：那两页就地 `os.Create` 的一行长在
**`view.go`** 里（`mssql_profiler/view.go`／`oracle_profiler/view.go` 各自的 `export`），
`export.go` 那六个 `Export{JSON,CSV,TRC}` 落笔当时就已经是 `io.Writer` 首参 ⇒ 本批递 sink 进去、
一个导出函数都没改。〕
④ **进程被强杀留下 `.dbops-*` 残骸**不做启动清理（沿用 ④，与 §6.22.1 同一取舍）；
⑤ **excelize 的 spill 临时件仍落在 `os.TempDir()`**：越过 16MB 时那一份要靠 `f.Close()` 收（G5 钉着），
它不在目标目录、改名拦不住它，取消时它落在系统 temp 里——与本批边界外，如实挂着。

**版本号未动**（仍 **`1.22.0+ui`**——本批不出产物；下一档交付才是 `1.23.0+ui`），**未 commit**。

### 6.21 对象树：稳定身份、层级扩展与只读操作面（2026-09-26，**方案已按建议档拍定，未动代码**）

**缘起**：用户的对象模型八条简报（身份结构、层级树、四家 catalog、操作面、PG 缺口、加载状态、能力表、开发顺序）。
下面先给取证实测到的现状，再逐条给方案与要拍的点。

#### 6.21.1 现状：模型确实"平"，但"缺"里混着两处命名问题

`categoryNodes`（`sql_query/view.go:2005-2023`）对**四家方言都只给四档**：表 / 视图 / 函数 / 存储过程；
`SchemaKind` 枚举只有五个值（`schema_tree.go:11-17`）。分类文件夹名里带计数（`表 (Tables - 12)`），
路径比对走 `normalizeSchemaPath` 归一化——这是 D5 原地刷新那批留下的既有约定（见 6.3.6）。

| 节点 | MSSQL | Oracle | MySQL | PostgreSQL |
|---|---|---|---|---|
| 索引 / 主键 / 外键 / 唯一约束 | 无 | 无 | 无 | 无 |
| 触发器 / 序列 | 无 | 无 | 无 | 无 |
| 物化视图 | 无 MV 概念 | **真缺**（`ALL_VIEWS:2114` 不含 MV，要 `ALL_MVIEWS`） | 无 MV 概念 | **已加载**，但并进「视图」看不出来（`postgres.go:139-141` relkind `'m'`） |
| 分区表 | 当普通表（`sys.tables:1979`） | 当普通表（`ALL_TABLES:2097`） | 当普通表（`TABLE_TYPE='BASE TABLE':2232`） | **已加载**（relkind `'p'`），树上不标识 |

PG 右键"支持面收口"当年收的是**查看源码**：`schemaSourceSupportedDialect`（`schema_actions.go:367-373`）含 Postgres，
而**重命名与导出表结构对 PG 不存在**——`schemaRenameSupportedDialect:378-384` 只列三家，
`schemaRenameSQL:670-672` 与 `generateTableDDL:814-827` 落 `default` 直接报错，菜单过滤在 `view.go:4049-4061`。
文档同口供：6.12.3 把「重命名 / DDL 生成 / 执行过程弹窗」明确划到 V2、V3 档，6.12.8 记的正是「`schemaRenameSQL` 与 `generateTableDDL` 都落 `default:`，点开只报同一句」。

**所以简报里"PG 缺物化视图/分区表"这一条实际是"缺分类与指示器"**——数据在手，只是树上读不出来。
这一类的修法是加 `SchemaKind` 与 leaf 类型标识，不是加查询。

#### 6.21.2 身份键：`ObjectID uint64` 不能当唯一答案

简报提的 `ObjectIdentity{Connection, Database, Schema, Kind, Name, ObjectID}` 方向对，但 **provider ID 按方言可得性不齐**：

| 方言 | 数值对象 ID | 稳定性 | 结论 |
|---|---|---|---|
| MSSQL | `sys.objects.object_id` | 同库内稳定，**跨库/重建即变** | 可用但不可当跨面主键 |
| PostgreSQL | `pg_class.oid` / `pg_proc.oid` | 稳定到 `DROP`+`CREATE` 为止；**`pg_class.oid` 是 `regclass`，不是 `uint64` 语义** | 今天已经存了（`postgres.go:182-192`、`schema_tree.go:41-45`） |
| Oracle | `ALL_OBJECTS.OBJECT_ID` | **重建（含 `DBMS_REDEFINITION`、闪回删除）就变**，且 `OWNER#` 才是稳定侧 | 只能当缓存键，不能当身份 |
| MySQL/MariaDB | **没有** | `information_schema` 只给名字；`TABLE_ID` 这类是 InnoDB 内部视图且需 `SUPER`/`SYSTEM_VARIABLES_ADMIN` | 必须走限定名元组 |

**建议**：`ObjectKey` 用**结构化限定名元组**（`ConnID + Database + Schema + Kind + Name`，`Kind` 用枚举不用字符串）
做主键，`ProviderID int64`（不是 `uint64`，Oracle/MSSQL 都是带符号）作**可选加速字段**，
`ProviderID == 0` 在 MySQL 是合法值而不是错误。**不许**再出现"显示名 + 文件夹计数"当唯一路径的写法——
简报里点的五个场景（同名表跨 schema、PG 函数重载、Oracle 同名对象、刷新后计数变化、中文/大小写/特殊字符名）
里，前四个都会撞今天这套：PG 重载靠的是 `RoutineSignature`（`schema_tree.go:41-45`），
而 MSSQL 的 `dbo.t` 与 `sales.t` 今天归一化后是同名的两个 leaf。

**`DisplayName` 与真名分离**这一条成立且便宜：`quoteMSSQLIdentifier`/`quoteOracleIdentifier`/
`quoteMySQLIdentifier`/`quotePostgresIdentifier` 已是四份现成件，只缺一个"存原文、用时再引号"的约束。
简报说"`NodeType` 改枚举"——今天 `SchemaKind` **已经是枚举**（`schema_tree.go:11-17`），
字符串 `NodeType` 只在 catalog 查询结果里活着，所以这一条要改的是"从查询行到 `SchemaKind` 的映射表在哪、几家共用"，不是引入枚举。

#### 6.21.3 层级与懒加载

简报那棵树（连接 → 数据库 → schema → 分类 → 对象 → 列/索引/约束/触发器/分区）**采纳**，两条约束先定死：

- **表节点展开后才加载子分类**，且**每个子分类各自一次查询**（不为了"少发几个请求"拼成一个 UNION——
  一旦某个 catalog 视图在无权限的库上不存在，拼串会让整批失败，而分开只是那一格显示"读不了"，
  正好接上 §6.21.5 的状态机）。
- **不改今天已验的展开/恢复语义**：D5 那套"原地刷新 + 逐层恢复"依赖 `normalizeSchemaPath`
  （`schema_refresh.go`，见 6.3.6 D5）。新增两层意味着恢复清单也要能走两层，**这条必须有闸门**，
  否则"刷新后掉一层"会以新的形态复发。

#### 6.21.4 四家取数

简报列的 catalog 清单**整体采纳**（`sys.*` / `ALL_*` / `information_schema.*` / `pg_*`），补四个必须写进方案的坑：

1. **Oracle 的 `ALL_CONS_COLUMNS` 没有位置与顺序**，联合主键要按 `POSITION` 排；`ALL_TRIGGERS` 含包体级触发器，
   挂在表节点下会多出来，得按 `TABLE_NAME` 空值分流。
2. **MySQL 的 `STATISTICS` 一张表混了索引、约束与"统计信息"**：`INDEX_NAME='PRIMARY'` 是主键、
   非唯一但 `NON_UNIQUE=0` 才是唯一索引，直接照单全收会把每张表都报成"有约束"。
   `KEY_COLUMN_USAGE` + `REFERENTIAL_CONSTRAINTS` 要 JOIN 才有 `REFERENCED_TABLE_NAME`。
3. **PG 的 `pg_index` 里 `indisprimary`/`indisunique` 与 `pg_constraint` 是两套真值**，
   约束取 `pg_constraint`、物理索引取 `pg_index`，两边都显示就会重复出现同一个 `pkey`。
   分区表要 `pg_partitioned_table` + `pg_inherits` 两层，叶子分区本身可能又是分区表。
4. **MSSQL 的分区要 `sys.partition_schemes` + `sys.partition_range_values`**，`sys.indexes` 在
   列存储索引上没有 `is_unique` 语义；`sys.triggers` 混了 DDL 服务器级触发器，`parent_id=0` 要分流。

另外简报"同义词 / 类型 / 包 / 包体 / 事件"这几类**先只读不做操作**，Oracle 包体（`ALL_ARGUMENTS` 的
`OBJECT_ID`+`PACKAGE_NAME` 组合）与 PG 类型（`pg_type` + `pg_enum`）各自都是一整块，塞进第一期会把第一期做不完。

#### 6.21.5 加载状态机

简报提的七态（未加载 / 加载中 / 已加载 / 空结果 / 加载失败 / 权限不足 / 已过期）**采纳**，
其中"权限不足不许画成空目录"是这一节真正的价值点——今天的形状正是它：目录查询失败时
树上一格不剩，运维读成"这张表没有索引"。要求：

- 失败与权限不足必须是**可区分的两种 leaf**，且各自带一行诊断（走 `diagnostics.Schemaf`，
  与 §6.17 那处「日志目录不可用」同形：状态栏一句人话 + 日志里一句带原因）。
- **"已过期"要有判据**：现有 `queryEpoch` 机制（`view.go:247`、`:726`）是执行侧的，树侧要有等价的
  一代际计数，否则"缓存 TTL"与"刷新"会互相咬（同一条坑在 §6.19 的读失败冻结写入里记过）。

#### 6.21.6 能力表

`schemaMenuActionSupported` 扩展成 `SchemaCapabilities` 的方向**采纳**，但**三级来源要分开**，
不能压成一个 bool 结构：`dialect`（静态）→ `serverVersion`（同一 dialect 不同代差，如 MySQL 5.7 无
`information_schema.STATISTICS` 的 `EXPRESSION` 列、PG 11 前无 `prokind`）→ `privilege`（探过才知道）。
第三条今天**完全没有**，而且它决定"权限不足"态能不能落地。**建议第一期只做前两级的表**，
第三级用"查询失败 ⇒ 该节点标权限不足"这条被动路径顶上——先有正确的错误显示，再谈主动探测。

#### 6.21.7 操作面

简报第四条（只读优先）与"第一期做 稳定 ID + 列/索引/约束展开 + 查看详情"**完全采纳**，
并明确一期范围：查看列、查看索引、查看约束、查看定义/DDL、外键两端。**不做**任何删除、截断、
重建索引、改约束、改权限（路线里也没提，但树长深了就会被问到）。
重命名保持今天的支持面（三家，PG 在 §6.21.8 之后单独一笔），
**因为 PG 的重命名要和 DDL 导出同批**——`schemaRenameSQL:670-672` 与 `generateTableDDL:814-827` 都在等同一个 PG 分支。

**确认框必须印完整限定名**这一条从第一期就生效（简报原话：`确认删除 [ERP].[sales].[orders]？`）。
今天弹窗与状态栏里有若干处只印短名，改造点是"限定名一次算好、所有出口共用"，
这跟 §6.21.2 的 `ObjectKey` 是同一件工作的两面，所以**必须同批**。

#### 6.21.8 闸门（先写判据再写代码，按仓库硬规矩每条配真负对照）

1. **`ObjectKey` 纯函数表驱动**：四家各一组（同名跨 schema、PG 重载两个签名、中文+大小写+`]`/引号名、
   MySQL 无数值 ID）⇒ 断键互不相同且 `ProviderID==0` 合法。负对照：把 `Schema` 从键里拿掉，
   `dbo.t` 与 `sales.t` 必须撞成一个。
2. **懒加载不许变成全量**：断言"展开一个表节点只发了 N 条目录查询、且**没为兄弟节点发**"。
   这条的形状与 §6.16 那条 `TestPollerTicksAtConfiguredInterval` 一样——**不碰真库**，
   用脚本化 driver 数查询次数（`db-poller-gate-idioms` 记过这套手法）。
3. **刷新恢复两层**：展开 `表 → 某表 → 列` 后刷新，断言三层还原。负对照：恢复清单只走一层 ⇒ 必须红。
4. **权限不足 ≠ 空目录**：脚本化 driver 让 `sys.indexes` 那条返回错误、其余成功 ⇒
   索引格是"读不了"、列格仍正常，**且两者不是同一个 leaf 文案**。
5. **能力表与菜单一致**：`Capabilities` 里 false 的动作在菜单里**必须不出现**（今天已经有
   `view.go:4049-4061` 的过滤，扩展它而不是另起一份）——这条守的是"菜单可见、点了报不支持"。
6. **确认框印限定名**：删/重命名类确认框断言文案含 schema 段。负对照：把文案换回短名 ⇒ 红。
7. §8.3 全量（gofmt / 全测试 / vet amd64+386 / themecheck 项数按新增像素面记账）。

#### 6.21.9 分期与待拍板

| 期 | 内容 | 为什么这一刀切在这 |
|---|---|---|
| 一 | `ObjectKey` 枚举化身份 + 列/索引/约束三类子节点（四家）+ 查看详情 + 七态显示 + 确认框限定名 | 用户点名"第一期最值得做"的正是这块；且都不碰执行路径 |
| 二 | 触发器/序列/物化视图/分区的**分类与指示器**（PG 那两个只是"标出来"）+ 能力表按版本分档 + 缓存 TTL 与单节点刷新 | 一期把身份与状态机定了，这里才只是长节点 |
| 三 | PG 的 DDL 导出 + 重命名（同批）+ §6.20 第 9 项 PG 过程 V2 | 文档早已把这几块分档递延：6.12.3 的 V2（过程弹窗）与 V3（DDL/重命名），6.12.8 收了「菜单可见、点了报错」 |
| 四 | 搜索范围/防抖/取消（§6.20 第 12 项）+ 加载更多 + 服务端名字搜索 | 依赖一期的身份键与五节的"已过期"代际 |
| 五 | 危险操作（删除/截断/重建索引/改约束/改权限） | 简报也把它排最后；需要**单独授权**，且要先有一期的限定名确认框 |

**待拍**：① `ProviderID` 用 `int64` 可选字段而非 `uint64` 必填（理由见 6.21.2 表）；
② 一期只读节点是否包含**列的数据类型与可空**（我建议含——排查现场最常用，且已在 `ALL_TAB_COLUMNS`/`pg_attribute` 一行查询里）；
③ 能力表第三级（权限）一期被动顶、二期主动探，是否接受这个两段式；
④ 四家一起做还是先 MSSQL+PG（现场主力）再 MySQL+Oracle？我建议**一家一家长**（每家长完再下一家），
因为四家同批的负对照数量会到 4×，而每家长完都能立刻上实机验；
⑤ §6.20 的待拍 ②③（会话口径、导出口径）先于本条，因为它们会反过来改对象树的"连接"一层显示什么（SPID、会话状态）。

**09-26 拍板结果**：五条**全部取建议列** —— ① `ProviderID int64` 为可选加速字段、`0` 在 MySQL 合法；② 一期只读节点**含**列的数据类型与可空；③ 权限探测走"一期被动顶、二期主动探"的两段式；④ **一家一家长**（每家长完再下一家，先 MSSQL+PG）；⑤ §6.20.2 的 ②③ 已先行拍定（会话=每页签独占连接、导出=不超屏幕），本节的"连接"层据此显示 SPID。

**一期进度（2026-09-28）**：**四家全部落地** —— 第一切片（MSSQL）见 **§6.21.11**（表下长出「列／索引／约束」三层、
`ObjectID` 按作用域真填、行 path 对三类叶子带种类、右键「查看详情」＋重命名弹窗印完整限定名）；
第二切片（PostgreSQL）见 **§6.21.12**（同形接线，另加一条源码扫描的接线闸门族）；
第三切片（MySQL）见 **§6.21.13**（无 Schema 层、无数值对象 ID，含一条 5.7／8.0 兼容红线：不碰 `CHECK_CONSTRAINTS`）；
第四切片（Oracle）见 **§6.21.14**（OWNER 即 Schema、只走 `ALL_*`、类型在客户端拼、外键靠自连接）。
**一期还剩**："七态显示"里那一档错误分类——**已在 §6.21.29（二期收官）落地**（树上那一行现在说清是权限／不存在／连不上／兜底）。

#### 6.21.10 一期落地前的现状复核（2026-09-28，**方案写于 09-26，此后 `sql_query` 落了五笔 ⇒ 逐条重核**）

复核方式：只读取证（Read/Grep），不跑测试、不编译。**本节的 `path:line` 是 2026-09-28 实测，覆盖上面各小节里的旧行号**。

**模型与加载器（§6.21.1／6.21.4 的现状）**：`SchemaNode` 仍是平模型（`schema_tree.go:20-47`，`NodeType string`、`ObjectID uint64` 都在，**没有 `ObjectKey` 类型**），`SchemaKind` 仍 5 值（`:12-17`）；`categoryNodes` 已漂到 **`view.go:2525-2543`**（旧记的 2005-2023 现在是搜索协程体），四个调用点 `view.go:2320/2338/2356/2379`。**四家加载器不在四个文件里**：MSSQL／MySQL／Oracle 全在 `view.go`（表 MSSQL `:2496-2523`、视图 `:2586`、函数 `:2649`、过程 `:2678`；Oracle `:2615-2630`；MySQL `:2748-2811`），**只有 PG 单独在 `postgres.go`**（关系 `:143-177`、例程 `:182-225`）；签名仍是 `(ctx, db, node)`，表节点**只拉名字**（MSSQL 拉 `s.name+'.'+t.name`，其余只列名）。加子节点的自然挂点是 `view.go:2288-2292` 那张白名单＋`:2311-2390` 的方言 switch。

**身份键可得性（§6.21.2）**：本仓今天只有 **PG 例程**保了 oid（`postgres.go:218-222`）；PG 关系没取（`:153`）；MSSQL 的 `object_id` 只出现在动作层 SQL 里（`schema_actions.go:322/856/925`），**没进树**；Oracle 的 `ALL_OBJECTS` 只取 `OBJECT_NAME`（`view.go:2709/2726`）⇒ 一期要把 `ObjectID` 真填上，四家都得动各自的目录查询。

**五处会挡路的具体形状（都在现行代码里，不是推测）**：
1. **叶子不可展开**：递归只认 `Kind==SchemaFolder`（`view.go:4393`、`schema_filter.go:72`）⇒ 表节点就算长出子节点也不显示。
2. **表节点被白名单拒**：`view.go:2288-2292` 没有 `table`，四家 switch 也没有该 case ⇒ 展开表立刻走 false 分支（`:2399`）。
3. **搜索会对着新类型全量扇出**：`table` 一旦进 `view.go:2089` 的 `schemaSearchLoadable`，`:2105` 会把**所有未加载的表**收进 targets 逐表发列查询——一期必须同时决定"搜索要不要下钻到列/索引"（建议：不下钻，只把表本身当可加载叶子，理由与代价写进落地记录）。
4. **path 以 `Name` 拼**（`view.go:4389`、`schema_filter.go:25/70`），而 `v.loading`／`treeClicks` 都按 path 键（`:397`、`:5082`）⇒ **列与索引同名即撞**（同表下一列叫 `idx_a`、一个索引也叫 `idx_a` 是常态），一期的身份键必须同时把 path 生成改成"带节点种类"。
5. **失败仍是无分类 bool**（`:2399`），`statementFailure`（`exec_error.go:25-48`）只服务执行路径 ⇒ §6.21.5 的七态里"权限不足/对象不存在"这一档今天**没有判据**，一期要么补错误分类、要么明写只做四档（建议后者，理由：分类要按四家错误码分档，属二期能力表那一批）。

**一处与闸门直接冲突**：`schema_search_test.go:18` 已把 `table/column/index` 钉成**不可加载**（§6.20.12 那批立的），一期改白名单**必须同步改这条断言**，否则"按现状写"的闸门会与新行为对打。

**行号整体漂移（引用时以本节为准）**：`sys.tables` 1979→**2499**、`ALL_VIEWS` 2114→**2634**、`ALL_TABLES` 2097→**2617**、MySQL 2232→**2752**、菜单过滤 4049-4061→**4639-4651**、`schemaRenameSQL` 670-672→**632**、`generateTableDDL` 814-827→**803**、PG oid 182-192→**218-222**。另：§6.21.5 引的 `queryEpoch`（旧 `view.go:247/726`）**已不存在**，树侧现役的两个代际是 `schemaLoadEpoch`（`:410`）与 `schemaSearchSeq`（`:1942`）。

**动作面现状（§6.21.7）**：菜单在 `view.go:4605-4633`（复制／重命名／导出表结构／查看源码／执行存储过程五项），过滤在 `:4639-4651`（未知 action 静默滤掉）；**没有「查看详情」这一类只读入口**；确认框今天印的是**短名**（`schema_actions.go:34`）⇒ 待拍 ⑥ 的「印完整限定名」要从这里改起。引号 helper 在 `postgres.go:14`、`schema_actions.go:769/773/1030`，通用拼名在 `view.go:5054-5080`；能力面在 `schema_actions.go:378-384`（**不含 PG**）。

#### 6.21.11 一期第一切片落地记录：MSSQL 表下的列／索引／约束（2026-09-28，**随 `1.19.0+ui` 出产物**）

**范围**：按 §6.21.9 一期那一行与 09-26 拍板的「**一家一家长**、先 MSSQL+PG」，这一笔只做 **MSSQL 的表下子层**，外加一期里三件与它绑定的只读件（身份键的真填、限定名、查看详情）。**没做的**：PG/MySQL/Oracle 的表下子层（下一家）、七态里的错误分类（见下）、索引/约束再往下展开（那是二期）。

**落地（改后行号）**：新文件 `schema_table_children.go`（MSSQL 的三个目录查询 ＋ 三个分类文件夹构造 ＋ 方言判据 ＋ 索引说明拼装 ＋ 三段式限定名）；`schema_tree.go` 加三个 `SchemaKind`（`SchemaColumn/Index/Constraint`）与 `Table` 字段（表下节点要 (库, Schema, 表) 三元组才能定位）；`view.go` 加 `schemaNodeTypeLoadable`（**与 `schemaSearchLoadable` 分开的两份名单**）、MSSQL switch 四个 case、Oracle/MySQL 的 `default:` 报错分支（以前是静默「加载成功但 0 个子节点」）、非文件夹分支的箭头与点击、菜单项与详情弹窗接线；`schema_actions.go` 加详情弹窗（只读，印完整限定名）与重命名弹窗的限定名行；`schema_filter.go` 两处路径段改走 `schemaPathSegment`。

**六条口径**：① 表下的三层沿用既有「分类文件夹 → 对象」形状（点击展开走同一条 `startLoadNode`，不另写交互）；② **搜索不下钻**——`table/columns/indexes/constraints` 进 loader 名单，但**不进** `schemaSearchLoadable`（否则每搜一次都给所有未加载的表发列查询，§6.21.10 障碍 ③）；③ 列/索引/约束三类叶子的**行 path 带节点种类前缀**（列与索引同名是常态，而 `v.loading`/`treeClicks`/`schemaRowH` 全按 path 做键）；④ `ObjectID` **按作用域填**：表与约束＝库内 `object_id`、列＝`column_id`、索引＝`index_id`（后两者是**表内**序号，详情弹窗那一行写明作用域）；⑤ 列的"类型 ＋ 是否可空"复用既有 `mssqlColumnType`（**不造第二份类型格式化**，否则树上的提示与 DDL 导出会各说各话）；⑥ 取不到 `object_id`（权限不足）返回 0 且不阻断展开——它是可选加速字段，不是寻址唯一依据。

**覆盖面（13 条新闸门，三层）**：**纯函数层** 8 条（路径段不撞／三类文件夹带定位三元组／只有 MSSQL 报支持／**两份名单的分工**／展开判据按种类／三段式限定名与 `]` 转义／索引说明／`ObjectID` 作用域标签）；**加载器层** 4 条（脚本化驱动**记录 SQL 与绑定值**：取 object_id、列的类型与可空、索引键列、三类约束的 UNION ALL、定位信息不全时**不发查询**直接报错）；**跨帧点击层** 1 条（MS 表点箭头就地展开且三个分类进行表、再点收起；PG 表点同一处不展开、点行区仍选中）。**夹具与实现同源**：三个分类文件夹由生产的 `tableChildFolderNodes` 造，不在测试里手搭。

**变异 8 颗，逐条真跑、全部真红**：M1 路径段退回名字（红纯函数那条）／M2 展开判据只认文件夹（红纯函数那条）／M3 loader 名单退回旧列表（红两条）／M4 把 `table` 混进搜索名单（红两条名单闸门）／M5 表下子层对所有方言报支持（红纯函数＋跨帧前置断言）／M6 列的类型不再复用 `mssqlColumnType`／M7 限定名不要求三段齐全／M8 索引说明丢掉键列。

**两条值得单独留档的取证**：
- **M2 只红了纯函数闸门，跨帧那条没红**——查清了原因：跨帧闸门里那三个分类来自 `replaceSchemaNodeRows` 的**补丁路径**（`view.go:4410` 一带，按刚展开的节点直接铺它的直接子节点），而"展开判据"只管**从根重建**那条路（`flattenSchemaChildren`）。所以"点开表能看到三个分类"并不证明谓词放宽了，两者是两条路、各有一条闸门钉着。**下一家（PG）落地时别把这几条合并**。
- **电池脚本第一版给的是假结果**：它把「编译失败」与「红点解析为空」都当成了"红"。改判据（`spawnSync` 全量取输出、单独识别 `build failed`）之后才有可信的红点清单——见 §8.3 那条老规矩「变异不编译不算证伪」。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go build ./...` 通过、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 946 ＋ SKIP 7 ＝ 953**（上一批 932＋7，净增 14 ＝ 13 条新闸门 ＋ 1 条跨帧）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变）、`sql_query` `ok 126.350s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（本批不新增像素面：菜单项与弹窗都不在离屏夹具里）。

**一处仍在的旧账（本批按 §6.21.10 的建议只做四档）**：加载失败仍是**无分类的布尔**（`view.go:2399` 一带），所以"权限不足"与"对象不存在"在界面上同形（都是「打开失败」）。要分成七态得按四家错误码分档，属二期能力表那一批。

**版本号未动**（仍 `1.18.0+ui`，下一档交付才是 `1.19.0+ui`）。**本批不 commit**。**基线同源、结构上搬不过去**：基线没有 `SchemaColumn/Index/Constraint` 三个 Kind、没有 `Table` 字段、也没有 §6.20 那五笔（会话/超时/事务/失败载体/参数化）——回补需另行授权。

#### 6.21.12 一期第二切片落地记录：PostgreSQL 表下的列／索引／约束（2026-09-28，**随 `1.19.0+ui` 出产物**）

**范围**：按「一家一家长」，第二家是 PG。形状与 §6.21.11 完全对齐（同一套分类文件夹、同一条 `startLoadNode` 通路、同一份身份键口径），所以这一节只记**两家不一样的地方**与新增的闸门族。

**落地**：新文件 `schema_table_children_postgres.go` 六颗函数（`postgresTableQualifier:29`／`loadPostgresTableChildren:43`／`loadPostgresTableColumns:60`／`loadPostgresTableIndexes:108`／`loadPostgresTableConstraints:184`，加两颗纯函数 `postgresIndexDesc:150`、`postgresConstraintKind:165`）；`schemaTableChildrenSupported`（`schema_table_children.go:28`）加 PG 一档；`loadNodeChildrenData` 的 PG 分支加四个 case。

**两条与 MSSQL 不同的口径（都是有理由的，不是风格）**：
1. **类型串交给服务端 `format_type(a.atttypid, a.atttypmod)` 打**，不在客户端重写一份——`character varying(50)`／`numeric(18,2)`／`timestamp without time zone` 是服务端口径，客户端拼第二份迟早对不上（与 MSSQL 那一侧"复用既有 `mssqlColumnType`"是同一条纪律的两面：**能复用就复用，不能复用就交给权威方**）。
2. **PG 的索引不标「聚集」**：PG 不按存储聚簇，`CLUSTER` 只是一次性重排 ⇒ 说明串只有「主键／唯一 ＋ 键列」两段（`postgresIndexDesc`）。键列用 `unnest(i.indkey) WITH ORDINALITY` 按下标顺序取、表达式列（attnum=0）跳过——比 `pg_get_indexdef` 整句更适合做行内提示。
3. （顺带一条纪律）**定位三元组缺 Schema 时不发查询直接报错**（`postgresTableQualifier`）：PG 目录按「当前连接库 + Schema + 名字」定位，少一段不会报错、只会读错库/错 schema 的同名表。

**新增第 14 条闸门族：源码扫描的接线闸门**（`TestTableChildrenDispatchIsWired`，`schema_table_children_test.go:625`）。理由：`loadNodeChildrenData` **先拨号再分发**（`metadataDBFor` 在前），离线点不着那四行；而删掉一个 case 的症状是界面上「打开失败」，只有真机能看出来。先例是 `primary_ink_gate_test.go` 那种源码扫描。它逐格断言「`case schemaNodes…:` 下面接的是哪颗加载器」（两家 × 四类 = 8 条），**边界写在测试注释里**：只证明接线文本在，不证明加载器行为——行为由各自的驱动闸门负责。

**闸门与变异**：新增 7 条闸门（PG 纯函数 2＋驱动 3＋接线 1，跨帧那条由一条拆成两条：`TestSchemaTableExpanderTogglesForMSSQLAndPostgres` 与负对照 `TestSchemaTableExpanderIgnoresUnsupportedDialect`）。**6 颗 PG 变异全红且各归其位**：P1 方言判据退回只认 MSSQL（红纯函数＋跨帧前置断言）／P2 定位不再要求 Schema／P3 索引说明丢键列／P4 列不再标可空／P5 主键翻成通用「约束」／**P6 删掉 PG 的 `columns` 分发 case（专打接线闸门，它红了）**。

**两条取证留档（都属于"夹具自己的错"，不是实现的错）**：
- **跨帧闸门的行 Y 不能用行高累加算**。第一版用 `schemaListOriginY + schemaRowMenuY(path) + 行高/2` 定位，MS 那一击能中、PG 那一击落到了 MS 行上——**展开/收起动过列表的滚动状态，公式算出的 Y 与屏幕上的行就漂了**。改成仓库既有的**扫描定位**（点一下看选中了谁，`scanRowY`），扫描固定用 `x=4`（所有深度的箭头命中区都在 x≥10 起）⇒ 扫到分类行只会选中、不会把它折叠掉。
- **`scanRowY` 必须先走一帧**：行表是排版时刷新的，播种完树之后不排版读到的还是上一份快照（症状：行表里只有两个连接节点）。这一条与 §6.20.12 那条"状态机对了但屏幕上不动"同族——**夹具的时序也要写进闸门**。
- 三条家混在一个夹具里还撞上**视口**：第三家的行滚出了可视区（窗口 1180×760），扫描扫不到 ⇒ 拆成"支持的两家一条、负对照一家一条"。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go build ./...` 通过、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 953 ＋ SKIP 7 ＝ 960**（上一批 946＋7，净增 7）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变）、`sql_query` `ok 131.496s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（不新增像素面）。

**未闭合**：七态里的错误分类仍未做（同 §6.21.11）；MySQL／Oracle 的表下子层仍是下一家；实机四项见 §10.3 第 ⑳ 组（**其中"PG 目录随连接库走"只能在真库上验**）。

**版本号未动**（仍 `1.18.0+ui`，下一档交付才是 `1.19.0+ui`）。**本批不 commit**。


#### 6.21.13 一期第三切片落地记录：MySQL 表下的列／索引／约束（2026-09-28，**随 `1.19.0+ui` 出产物**）

**范围**：第三家是 MySQL。结构与前两家同形（同一套分类文件夹、同一条 `startLoadNode` 通路、同一份身份键口径），这一节只记**这一家特有的三件事**与新增闸门。

**落地**：新文件 `schema_table_children_mysql.go`（`mysqlTableQualifier`／`loadMySQLTableChildren`／`loadMySQLTableColumns`／`loadMySQLTableIndexes`／`loadMySQLTableConstraints` ＋ 三颗纯函数 `mysqlColumnDesc`／`mysqlIndexDesc`／`mysqlConstraintKind`）；`schemaTableChildrenSupported` 加 MySQL 一档；`loadNodeChildrenData` 的 MySQL 分支加四个 case。

**三件与 MSSQL／PG 不同的地方**：
1. **MySQL 没有 Schema 层**（库就是 schema）⇒ 三条目录查询一律走 `information_schema.*` ＋ `TABLE_SCHEMA = ? AND TABLE_NAME = ?` 两个**参数**，不需要把库名插进目录前缀、也就不需要那一侧的反引号转义（MSSQL 那侧要 `[库].sys.*`、PG 那侧靠"每库一份连接"）。
2. **MySQL 给不出数值对象 ID**（§6.21.2 那张按方言可得性表的结论）⇒ 表／索引／约束的 `ObjectID` 一律 0（详情弹窗本来就在 0 时整行不画，所以是"少一行"而不是"错一行"），列仍有 `ORDINAL_POSITION` 当表内序号。**展开表因此不发任何探测查询**（前两家都要探一次 oid/object_id；这一家直接回三个文件夹，闸门里有一条专门钉"展开时零查询"）。
3. **`STATISTICS` 是一行一列**：索引要在 Go 里按索引名聚合（顺序按 `INDEX_NAME`），主键认"名字恒为 `PRIMARY`"这个既有约定（`information_schema` 里没有"这是主键"的布尔位）；`TABLE_CONSTRAINTS`＋`KEY_COLUMN_USAGE` 的外键详情用 `GROUP_CONCAT` 聚成一行。

**一条 5.7／8.0 兼容红线**：约束查询**不碰 `CHECK_CONSTRAINTS`**——那是 8.0 才有的表，5.7 上会直接报「表不存在」，而现场 5.7 仍常见。所以这一条进了闸门文本：**约束查询的 SQL 里出现 `CHECK_CONSTRAINTS` 就是红的**（8.0.16+ 的 CHECK 约束会从 `TABLE_CONSTRAINTS` 里自然出现，不需要专门查那张表）。

**闸门与变异**：新增 6 条闸门（纯函数 2：列说明四档＋索引/约束类型翻译；驱动 3：列、索引聚合、约束"不碰 CHECK_CONSTRAINTS"；接线 1 由 `TestTableChildrenDispatchIsWired` 扩到 **MySQL 四对**）。跨帧闸门的**负对照从 MySQL 换成 Oracle**（MySQL 已转正，见 `TestSchemaTableExpanderMySQLAndOracleNegative`）。**6 颗 MySQL 变异全红且各归其位**：Q1 方言判据丢 MySQL（红纯函数＋跨帧前置断言）／**Q2 约束改查 `CHECK_CONSTRAINTS`（红灯打在那条兼容闸门上）**／Q3 主键不再认 `PRIMARY`／Q4 索引聚合只留第一列／Q5 列说明不再标自增／**Q6 删掉 MySQL 的 `indexes` 分发 case（接线闸门自证）**。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go build ./...` 通过、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 959 ＋ SKIP 7 ＝ 966**（上一批 953＋7，净增 6）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变）、`sql_query` `ok 123.770s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（不新增像素面）。

**未闭合**：Oracle 的表下子层（最后一家）；七态里的错误分类仍未做（同前两切片）；实机四项见 §10.3 第 ㉑ 组。

**版本号未动**（仍 `1.18.0+ui`，下一档交付才是 `1.19.0+ui`）。**本批不 commit**。


#### 6.21.14 一期第四切片落地记录：Oracle 表下的列／索引／约束（2026-09-28，**随 `1.19.0+ui` 出产物**）⇒ **四家全齐**

**范围**：最后一家 Oracle。结构与前三家同形（同一套分类文件夹、同一条 `startLoadNode` 通路、同一份身份键口径与「查看详情」），这一节只记**这一家特有的四件事**与新增闸门。至此 §6.21 一期「列／索引／约束三类子节点（四家）」这一条**兑现**（MSSQL→PG→MySQL→Oracle，四条切片同日完成）。

**落地**：新文件 `schema_table_children_oracle.go`（`oracleTableQualifier`／`loadOracleTableChildren`／`loadOracleTableColumns`／`loadOracleTableIndexes`／`loadOracleTableConstraints` ＋ 三颗纯函数 `oracleColumnType`／`oracleIndexDesc`／`oracleConstraintKind`）；`schemaTableChildrenSupported` 加 Oracle 一档（**四家全支持**）；`loadNodeChildrenData` 的 Oracle 分支加四个 case。

**四件与前三家不同的地方**：
1. **OWNER 就是 Schema**（Oracle 的"作用域"是用户，树里那一层就是它）⇒ 目录查询一律 `OWNER = :1 AND TABLE_NAME = :2`，占位符是 `:1/:2`（仓里既有 Oracle 装载器同款）。
2. **只走 `ALL_*` 视图**（`ALL_TAB_COLUMNS`／`ALL_INDEXES`／`ALL_IND_COLUMNS`／`ALL_CONSTRAINTS`／`ALL_CONS_COLUMNS`／`ALL_OBJECTS`）——它们按当前用户的权限过滤，`DBA_*` 要额外授权，低权限账号上会直接报错。
3. **类型要在客户端拼**：Oracle 把长度与精度拆在 `DATA_LENGTH`／`CHAR_LENGTH`／`DATA_PRECISION`／`DATA_SCALE` 四列里，所以新写了纯函数 `oracleColumnType`——**字符类取 `CHAR_LENGTH`（字符语义）而不是 `DATA_LENGTH`（字节）**，`NUMBER` 按精度/小数位分三档，其余（`DATE`／`CLOB`／`TIMESTAMP(6)` 这类 `DATA_TYPE` 自带全部信息的）原样交回。
4. **索引与约束都是"两查一拼"**：键列/列名在 `ALL_IND_COLUMNS`／`ALL_CONS_COLUMNS` 里按 `COLUMN_POSITION`／`POSITION` 排，加载器按键位聚合；外键的**被引用表**靠 `ALL_CONSTRAINTS` **自连接**（`R_CONSTRAINT_NAME` 指回同视图里那一行）带出来——那一条 JOIN 是这一家最容易写丢的地方，闸门里专门钉了它。
   `OBJECT_ID` 照填（`ALL_OBJECTS` 探一次），但按 §6.21.2 的结论**只作展示与加速**：Oracle 的 `object_id` 重建即变，不做身份。

**闸门与变异**：新增 7 条闸门（纯函数 2：类型四档＋索引/约束翻译；驱动 3：列、索引＋约束（含自连接形状）、展开表填 object_id；接线 1 由 `TestTableChildrenDispatchIsWired` 扩到 **Oracle 四对 ⇒ 四家十六对**）。跨帧闸门的**负对照从"不支持的方言"换成"连接名查不到"**（`TestSchemaTableExpanderIgnoresUnresolvableConnection`）——四家都支持之后没有"不支持的方言"可当对照了，而"资产被删/改名 ⇒ 找不到引擎 ⇒ 不画箭头"是同一个位置的另一条真判据。**6 颗 Oracle 变异全红且各归其位**：R1 方言判据丢 Oracle（红纯函数＋跨帧前置断言）／R2 字符类用字节长（红类型闸门＋列闸门）／R3 外键翻成检查约束／R4 外键不再自连接／R5 定位不再要求 OWNER／**R6 删掉 Oracle 的 `constraints` 分发 case（接线闸门自证）**。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go build ./...` 通过、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 966 ＋ SKIP 7 ＝ 973**（上一批 959＋7，净增 7）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变）、`sql_query` `ok 119.901s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（不新增像素面）。

**四家齐了之后，一期还剩什么**：① **七态显示**里那一档错误分类（四条切片都按 §6.21.10 的建议只做四档；分档要按四家错误码来）——**已随 §6.21.29 落地**；② 二期的层级扩展（触发器／序列／物化视图／分区／能力表按版本分档／缓存 TTL）；③ 实机验收见 §10.3 第 ⑲～㉒ 组（每家的目录查询都只被脚本化驱动钉住，一次真库都没连过）。

**版本号未动**（仍 `1.18.0+ui`，下一档交付才是 `1.19.0+ui`）。**本批不 commit**。


#### 6.21.15 二期方案：层级扩展、能力表按版本分档、缓存与单节点刷新（2026-09-28 立项；**四件全部落地 ⇒ 二期收清**：①A 档 §6.21.19／B 档两批 §6.21.26（触发器＋序列）与 §6.21.27（分区）；②能力表 §6.21.21；③单节点刷新＋TTL §6.21.28；④七态错误分类 §6.21.29）

**范围**：§6.21.9 那行「二」的全部三件——触发器/序列/物化视图/分区的**分类与指示器**、**能力表按版本分档**、**缓存 TTL 与单节点刷新**；外加一期留下的那一条：**七态显示里"权限不足/对象不存在"的错误分类**（四条切片都按 §6.21.10 的建议只做了四档）。

**取证（2026-09-28 实测，带 path:line）**：

1. **分类仍只有四档**：`categoryNodes`（`view.go:2645-2667`）对四家一律给「表／视图／函数／存储过程」四个文件夹；`SchemaKind` 五值（`schema_tree.go:11-18`）＋一期加的三类叶子（`schema_tree.go:19-21`）。
2. **四家的目录查询位置**（二期要加新查询就得动这几处）：MSSQL 表 `view.go:2620`（`sys.tables` 自连接 `sys.schemas`，**只拉 `s.name + '.' + t.name`，不取 object_id**）；Oracle 表 `:2738`（`ALL_TABLES`）、Oracle 视图 `:2755`（`ALL_VIEWS`）；MySQL 表/视图 `:2872`/`:2893`（两处 `information_schema.TABLES`）；PG 关系在 `postgres.go:143-177`。
3. **PG 的物化视图与分区表已经在数据里、只是看不出来**：`postgresRelationKindsView = {'v','m'}`、`postgresRelationKindsTable = {'r','p','f'}`（`postgres.go:139-140`），查询在 `:156` 用 `relkind IN (...)` ⇒ 树上它们分别并以「视图」「表」显示，**没有任何指示器**。这是这一期最便宜的一刀。
4. **触发器／序列／分区这一族的 SQL 全仓一条都没有**：`grep -rn "sys.triggers\|sys.sequences\|sys.partition\|ALL_SEQUENCES\|ALL_TRIGGERS\|ALL_MVIEWS" --include=*.go internal/ | grep -v _test` **零命中**（本行即该命令的取证）。Oracle 的 MV 是真缺：`:2755` 只查 `ALL_VIEWS`。
5. **没有服务端版本探测**：`grep -rn "server_version\|VERSION()\|@@version" --include=*.go internal/ | grep -v _test` 只命中 `query_params.go:404` 的一条注释（`@@version` 是全局函数，别当占位符）。今天的"支持面"只按 dialect 分：`schemaRenameSupportedDialect`（`schema_actions.go:388`）、`execProcedureSupportedDialect`（`exec_procedure.go:291`）、菜单过滤（`view.go:5022` 的调用点与 `:5033` 的定义）。
6. **三条已知的版本敏感点**（都写在文档里但代码里没有判据）：PG 的 `prokind` 要 11+（`postgres.go:181-183` 的注释）、MySQL 的 `CHECK_CONSTRAINTS` 只有 8.0（`§6.21.13` 的兼容红线）、`OFFSET/FETCH` 要 MSSQL 2012+ / Oracle 12c+（`§6.20.17` 高亮词表那一条）。
7. **失败仍是无分类 bool**：`startLoadNode` 失败那一支把 `node.Desc = "打开失败"`、`node.Online = false`（`view.go:1922-1926`），加载器返回 `([]*SchemaNode, bool)`（`loadNodeChildrenData:2367`）⇒ 界面上"没权限"与"对象不存在"同形。
8. **缓存与刷新现状**：树侧代际 `schemaLoadEpoch`（`view.go:450`）；完成目录缓存 `completionCatalogs`（`view.go:441`，按 `completionCatalogKey(prof, db, schema)` 键）；元数据热池 `schemaDBs`（`view.go:449`，`view.go:1781` 那条注释说"留 2 个上限让列 schema 与列表复用"）；刷新只有**整棵树**一条路（`schema_refresh.go:105 startRefresh`，配 `:144 resumeSchemaReexpand` / `:183 dropReexpandUnder`）。**TTL 零命中**（`grep -rn "ttl\|TTL" --include=*.go internal/modules/sql_query | grep -v _test` 无输出）。

**方案（四件，逐件给取舍）**：

**① 指示器与分类：两种成本分开做，先做便宜的那一半。**

- **A 档「只是标出来」**（零新查询）：PG 那条 SELECT（`postgres.go:156`）多回一列 `c.relkind`，`loadPostgresRelations` 按它给节点填一个新字段（`Desc` 或专门的 `RelationKind`），树上显示 `[物化视图]`／`[分区表]`／`[外部表]`。**建议二期先做这一档**：它兑现简报里"PG 那两个只是标出来"的原话，成本是一行 SQL ＋ 一颗纯函数 ＋ 一条闸门。
- **B 档「新分类 + 新查询」**：四家各加一批分类文件夹，**按"现场常用度 × 可得性"分两小批**：
  - **第一批：触发器 + 序列**。Oracle `ALL_TRIGGERS`（**按 `TABLE_NAME` 空值分流包体级触发器**，§6.21.4 第 1 条已写明）+ `ALL_SEQUENCES`；MSSQL `sys.triggers`（`parent_id = 0` 是服务器级/DDL 触发器，要分流）+ `sys.sequences`；MySQL `information_schema.TRIGGERS`（**没有原生序列 ⇒ 这一格明写"该引擎不支持"，不画空目录**——空目录正是 §6.21.5 要修的形状）；PG `pg_trigger`（配 `pg_get_triggerdef` 拿定义）+ 序列走 `pg_class.relkind='S'` 或 `pg_sequences`（**PG 10+**，所以它也进能力表）。
  - **第二批：分区**（贵一档，单独一笔）。MSSQL `sys.partition_schemes` + `sys.partition_range_values`；Oracle `ALL_TAB_PARTITIONS`（`PARTITION_NAME`/`HIGH_VALUE`，HIGH_VALUE 是**长整型/日期字面量的内部形态**，要写一条纯函数翻译，翻不动就原样显示）；MySQL `information_schema.PARTITIONS`（`PARTITION_NAME IS NOT NULL`）；PG `pg_partitioned_table` + `pg_inherits` 两层，**且叶子分区本身可能又是分区表**（§6.21.4 第 3 条）⇒ 这一档要树支持"分区再分区"，而一期给表下节点的定位字段只有一个 `Table string`（`schema_tree.go:41-47`）⇒ **分区这一档必须先把身份键扩成"路径元组"**，这就是它单独一笔的理由。
- **不做**（§6.21.4 已经点过名的）：同义词／类型／包／包体／事件；索引视图（`sys.indexes.type=2`）留到"有人问起"再说。

**② 能力表按版本分档：三级分开，第三级仍走被动顶。**

- 新增一级 `ServerInfo{Family ProfileType, Major int}`（`Major == 0` 表示**未知**），**按资产缓存**（进程内，不进 TTL——服务端大版本不会中途变；连接资产被改/删时清）。
- 探测语句四家各一条：MSSQL `SELECT SERVERPROPERTY('ProductMajorVersion')`；MySQL `SELECT VERSION()`（**MariaDB 也走这条**，返回串里有 `MariaDB` ⇒ 解析要认，不能把 10.x 当 MySQL 10）；PG `SHOW server_version_num`（**已在一期探针里用过**，`postgres_live_test.go` 的版本闸门同款）；Oracle 优先 `SELECT version FROM v$instance`，**权限不足时退 `DBMS_DB_VERSION.VERSION`**（`v$instance` 要额外授权，低权限账号上直接报错）。
- **探测失败不许当"不支持"**：落回"未知版本"档，界面上给一句"无法识别服务端版本，已按最保守档显示"，而不是把入口全藏掉——这条与 §6.20 那句"点了要说出为什么"同向，见待拍 ②。
- 落成**一张表 + 一颗纯函数**：`capabilityFor(dialect, major, action) Capability`，表里每一行写明"哪一家从哪一版起、为什么"（例：MySQL `CHECK_CONSTRAINTS` 8.0；PG `prokind` 11；PG `pg_sequences` 10；MSSQL `OFFSET/FETCH` 11；Oracle `OFFSET/FETCH` 12）。`schemaMenuActionSupported`（`view.go:5033`；过滤调用点 `:5022`）与三张"支持面"表（`schema_actions.go:388`、`exec_procedure.go:291`、`schema_table_children.go:28`）**全部改读这一颗**，不再各自 switch dialect。
- **第三级（权限）仍按 §6.21.9 已拍的两段式**：二期**不主动探权限**，只把失败路径分类做对（见 ④）。

**③ 缓存 TTL 与单节点刷新：TTL 只做在"元数据缓存"上，不做在树上。**

- **树上不做 TTL**（理由要写进代码注释）：树节点承载的是**用户的展开状态**，让节点自己过期等于替他折叠/重开一次——那正是 D5（`§6.3.6`）修过的形状。树的"过期"用**刷新**表达（已有整树 `startRefresh`，二期补**单节点刷新**）。
- **要做 TTL 的是这两处**：完成目录缓存 `completionCatalogs`（`view.go:441`，建议 10 分钟或"页签换库即失效"）与版本/能力缓存（不过期，见 ②）。
- **单节点刷新**：分类文件夹与表节点右键加「刷新这一层」。今天 `startLoadNode`（`view.go:1868`）对已 `Loaded` 的节点直接返回 ⇒ 加一个 `force` 变体：清该节点的 `Children`/`Loaded`、**只重发这一层那几条查询**、收尾复用 `dropReexpandUnder`（`schema_refresh.go:183`）那条"下面不可能恢复的路径一并丢弃"。闸门与 §6.21.8 第 2 条同形：脚本化 driver 断"只发了这一层的 N 条、没碰兄弟"。

**④ 七态里的错误分类（一期欠账）：按四家错误码分档，落成一颗纯函数。**

- 形状：加载器现在只交 `bool`（`loadNodeChildrenData:2367`）⇒ 改成交 `(children, error)`，错误经一颗**纯函数** `schemaLoadFailureKind(err, dialect) SchemaLoadState` 翻成 `{权限不足, 对象不存在, 连接不可用, 未知}` 四档（"加载中／已加载／空结果／未加载"三档已经准了）。
- **判据按四家错误码**，且都从驱动/服务端本体拿：MSSQL `18456`（登录）/`229`（权限）/`208`（对象不存在）；Oracle `ORA-00942`（表或视图不存在，**权限不足也报这一条** ⇒ 这一档 Oracle 分不开，如实写成"对象不存在或权限不足"）/`ORA-01031`；PG SQLSTATE `42501`（权限）/`42P01`（不存在）/`08006`（连接）；MySQL `1142`/`1044`（权限）/`1146`（不存在）。**取不到码时的兜底**：落到"未知"而不是猜一档。
- 与执行路径**共用一份错误码知识**：`statementFailure`（`exec_error.go:25-48`）已经在做同一件事（§6.20.10/§6.20.11），二期把两者的"码→人话"收成一处，别再各写一份。

**闸门计划（二期）**：① 每个新目录查询一条脚本化 driver 闸门（记 SQL 与绑定值；先例 `schema_table_children_*_test.go`）；② 接线闸门扩族（新 NodeType 进 `schemaNodeTypeLoadable:2359` 与分发 switch，先例 `TestTableChildrenDispatchIsWired`）；③ **权限不足 ≠ 空目录**（§6.21.8 第 4 条）落地：脚本化 driver 让一条查询报权限错、其余成功，断两个叶子文案不同；④ 能力表：表驱动三档（版本 0／低／高）＋负对照（把判据改成恒 true ⇒ 必须红）；⑤ 单节点刷新只发本层查询；⑥ 分区若做：身份键的路径元组纯函数表驱动（含"叶子又是分区表"两层）；⑦ §8.3 全量 + themecheck 记账（新分类文件夹与指示器是像素面）。

#### 6.21.16 三期方案：PostgreSQL 的 DDL 导出与重命名（2026-09-28 立项，**已按建议档落地，见 §6.21.20**）

**范围**：§6.21.9 那行「三」里除 PG 过程 V2（**已在 #9 落地，见 §6.20.18**）之外的两件——PG 的 **DDL 导出**与**重命名**。

**取证（2026-09-28）**：`generateTableDDL`（`schema_actions.go:827`）的 switch 只有 MSSQL（`:869`）／Oracle（`:974`）／MySQL（`SHOW CREATE TABLE`），**default 报「不支持的数据库类型」**；`schemaRenameSupportedDialect`（`:388`）三家不含 PG；`schemaRenameSQL`（`:656`）的 default 同样报错；菜单据此把 PG 的这两项过滤掉（`view.go:4995-5022`／支持面定义 `:5033`）。PG 的「查看源码」是好的（`pg_get_functiondef`/`pg_get_viewdef`，§6.12.8 提前落地）。

**方案**：

- **DDL 导出**：PG 没有 `SHOW CREATE TABLE`（§6.12.3 的 V3 已写"要手拼，量级同 MSSQL 那个 generator"）。落点：`generatePostgresTableDDL(ctx, conn, schema, object)`，与 `generateMSSQLTableDDL`（`schema_actions.go:869`）同形，取数六段——
  1. 列与类型：`pg_attribute` + `format_type`（**不写 `attisdropped` 的列**）；
  2. 默认值：`pg_attrdef` + `pg_get_expr`；
  3. 约束：`pg_constraint` + `pg_get_constraintdef`（主键/唯一/外键/检查一次拿全，**这是 PG 比 MSSQL 省事的地方**）；
  4. 非约束索引：`pg_index` + `pg_get_indexdef`（`indisprimary`/`indisunique` 对应的那些**已经在约束里**，别写两遍——§6.21.4 第 3 条那条口径在这里兑现）；
  5. 序列：`pg_get_serial_sequence` 判 `serial`，或按 `attidentity`（PG 10+）区分 identity；
  6. 注释与表空间：`obj_description`／`col_description`（表空间默认 `DEFAULT` 就不写）。
- **重命名**：`schemaRenameSQL` 加 PG 分支，四条语句：表 `ALTER TABLE "s"."t" RENAME TO "new"`；视图 `ALTER VIEW …`；列 `ALTER TABLE "s"."t" RENAME COLUMN "a" TO "b"`；**过程/函数 `ALTER PROCEDURE|FUNCTION "s"."name"(签名) RENAME TO "new"`**（PG 的重载要求带签名 ⇒ 用节点上的 `RoutineSignature`（`schema_tree.go` 那三个字段）——**这是 PG 独有的一格，别家没有**）。同时更新 `schemaRenameSupportedDialect`（`:388`）与 `schemaRenamedNodeName`（PG 折小写，与 Oracle 折大写相反——一期 `execProcObjectName` 已经处理过同一条，参照它）。
- **同批做**的理由与 §6.21.7 已写的一致：两者共用"PG 的元数据查询"这一层，拆开做等于把同一批 SQL 写两遍。

**待拍（两条）**：① DDL 里的 `varchar(n)`／`numeric(p,s)` **原样照抄 `format_type` 的输出**（`character varying(50)` 而不是 `varchar(50)`，好处是永不失真，坏处是与手写 DDL 的写法不同）——建议照抄；② `serial` 要不要**还原成 `serial`** 还是写成 `integer + nextval(...)`（建议还原：这也是 pg_dump 的做法，但要 `pg_get_serial_sequence` 一次额外查询）。

**闸门计划**：纯函数 1（六段拼装的形状，含"不写 dropped 列"与"约束里的索引不重复写"两个负对照）＋脚本化 driver 2（记录六条 SQL 与绑定值；`pg_get_constraintdef` 返回空串时不写那一段）＋重命名 1（四条语句逐字节 + 重载带签名）＋菜单一致性 1（`schemaRenameSupportedDialect` 转正后 PG 的「重命名/导出表结构」必须出现在菜单里——这条今天断的是"不该出现"，要翻转）。实机：一条真 PG 上导出 `serial` 表、分区表、带注释的表各一份，与原表比对。

#### 6.21.17 四期方案：搜索范围选择器、服务端名字搜索、加载更多（2026-09-28 立项；**「加载更多」与「服务端名字搜索」已落地：§6.21.22／§6.21.23**；范围选择器的方案已按取证重写：§6.21.24，**未动代码**）

**范围**：§6.20 表第 12 行剩下的三件（§6.21.9 的「四」）。限流那半（防抖＋在途取消＋单调序号取代判据）已在 §6.20.12 落地，**本方案不重开那一块**。

**取证（2026-09-28）**：

1. **搜索是纯客户端的**：`filterSchemaRows`（`schema_filter.go:9`）在**已物化**的树上做 `strings.Contains`（`branchMatches:37-50`），调用点 `view.go:4595`（读 `v.schemaSearch.Editor.Text()`）。
2. **在途扇出只对"可加载且未加载"的分支**：`collectSchemaSearchTargets`（`view.go:2168`）＋ `schemaSearchLoadable`（`:2160`，名单里**没有** `table`/`column`/`index`——这是 §6.21.11 刻意定的"搜索不下钻"）。
3. **加载器签名不带名字**：`loadNodeChildrenData(parent, node, p)`（`view.go:2367`）→ 四家 loader 一律 `(ctx, db, node)` ⇒ 服务端搜索必须为四家各写"带名字条件"的变体（这是 §6.20.12 口径 5 明确"不加"的那件事）。
4. **没有任何加载更多**：目录查询一律 `ORDER BY name`、**无 `LIMIT`**（MSSQL `view.go:2620`、Oracle `:2738`/`:2755`、MySQL `:2872`/`:2893`、PG `postgres.go:156`）⇒ 几千张表的库会一次全建行（内存与帧时间都吃在这里）。

**方案**：

- **加载更多**（建议**先做这件**，因为下面那件共用它的机制）：给四个分类文件夹（表/视图/函数/存储过程）加分页。
  - **驱动层**：四家的写法不同 —— MSSQL `ORDER BY name OFFSET @p1 ROWS FETCH NEXT @p2 ROWS ONLY`（**2012+**）、Oracle `OFFSET :1 ROWS FETCH NEXT :2 ROWS ONLY`（**12c+**，旧版要 `ROWNUM` 两层子查询）、MySQL `LIMIT ?, ?`、PG `LIMIT $1 OFFSET $2`。**MSSQL 2012 与 Oracle 12c 这两档就是能力表的使用者**（二期做完了才能做这一件），旧版退化成"一次全取"并在状态栏说明。
  - **树层**：文件夹名带进度（`表 (Tables - 1..200 / 5000)`，计数走已有的"文件夹名带计数"约定 `schema_tree.go:72-84`），末尾插一行 `加载更多…`（新 `NodeType: "more"`，点击只对**同一个父节点**追加下一页、**不改已展开状态**）。
  - **上限口径**：单页 200 行；总数大于一页时状态栏给"还有 N 条未加载"。这个 200 与下面服务端搜索的命中上限**同一格常量**。
- **服务端名字搜索**：搜索框旁加一格范围选择器（三档：`当前 Schema`（默认）／`当前库`／`连接内全部库`），并把匹配下推到服务端：
  - 四家各一条"按名字过滤"的目录查询变体（`LIKE`/`ILIKE` + 绑定值），**只搜名字、不搜定义**（搜定义要全表扫，代价另说，见"不做"）。
  - **范围决定起点**：`当前 Schema` 只对选中 schema 的分类文件夹发；`当前库` 对库里所有 schema 发；`连接内全部库` 对每个库各拨一次（PG 每库一份连接，`view.go:1781` 那条注释是同一条约束）。
  - **结果并进树**（命中节点按父路径挂回去），**不替换**已加载的树；命中上限 500，超了在状态栏说"只显示前 500 条，请缩小范围"。
  - **客户端过滤不许再叠一层**：服务端已经按名字筛过，`filterSchemaRows`（`schema_filter.go:9`）那条 `strings.Contains` 对"服务端搜索结果"这一支必须**跳过**，否则会出现"服务端找到了、客户端又滤掉"（判据：一条名字大小写不匹配但服务端 `ILIKE` 认的 PG 记录，必须出现在结果里）。
- **顺序建议**：加载更多 → 服务端搜索（共用上限与 offset 机制）→ 范围选择器（它只是"从哪一层收 targets"，最后加不影响前两件的闸门）。

**待拍（两条）**：① 单页 200 / 命中上限 500 这两个数（我按"一屏能读完、又不至于点太多次"给的建议值）；② 范围选择器默认档取 `当前 Schema`（**与今天的隐式行为一致**：今天 `collectSchemaSearchTargets` 从根收、只覆盖已展开的分支）——若要默认"当前库"，第一次搜索就会对库里所有 schema 发查询，那是一次明显变重的行为变更。

**2026-09-28 订正（范围选择器开工前取证，只订正事实、不动方案）**：② 里那句「与今天的隐式行为一致：今天 `collectSchemaSearchTargets` 从根收、**只覆盖已展开的分支**」**说反了**。从根收确实是从根收，但收的是「**可加载且未加载**」的分支（`view.go:2255`，闸门 `TestCollectSchemaSearchTargetsSelectsUnloadedBranches` 钉着：未加载的库节点会被收下且**不下探**），而后台那趟递归会把刚取回来的孩子**继续展开到底**（`view.go:2171` 的 `fetch` 对每个新孩子再递归）。于是今天的搜索实际是**最宽**的一档：只要某个连接／库／schema 还没被展开过，它就会被一路展开到四个分类、按名字逐层查下去；已经加载的分支则由客户端过滤覆盖。**「连接内全部库」不需要新增能力——它就是今天的唯一行为，而且比它更宽：跨全部连接。** 于是范围选择器落地时是**收窄**而不是扩展，默认档选 `当前 Schema` 会削掉今天搜得到的范围（这是行为变更，需要明说）。另有一条 09-28 新出现的缺口记在 §6.21.23 的「未闭合」附近：**分页把「已加载」的语义弄松了**——一条 `Loaded=true` 但仍 `HasMore=true` 的分类（只装了第一页 200 条）**不在 targets 里**（`!node.Loaded` 那一格），它的第 201 条起在客户端过滤里也不存在 ⇒ 那部分对象**搜不到**（不报错、静默少）。修法二选一：搜索档把 `HasMore` 的分类也当目标发一次名字查询（结果与已加载的并集），或搜索档一律重查（代价是每次搜索都多发查询）。

**闸门计划**：脚本化 driver 3（"第一页只读 200 行且 SQL 带 OFFSET/LIMIT"／"点加载更多只追加下一页、兄弟节点没动"／"服务端搜索的 SQL 带名字条件、绑定值就是用户输入"）；纯函数 2（文件夹进度文案、范围→targets 的映射表驱动）；负对照 1（把"跳过客户端过滤"那一支改回叠加 ⇒ 必须红）；跨帧 1（范围选择器切档后 targets 数量变化，不碰真库）；能力表依赖 1（MSSQL/Oracle 的旧版本走退化路径时状态栏有话说）。

#### 6.21.18 二期／三期／四期的待拍板清单与实施顺序（2026-09-28）

| # | 事项 | 我的建议 |
|---|---|---|
| ① | 二期的层级扩展怎么切 | **A 档（PG 指示器）先做**；B 档按「触发器＋序列」一批、**分区单独一笔**（分区要么递归（PG）要么要译 `HIGH_VALUE`（Oracle），且要先把身份键扩成路径元组） |
| ② | 版本探测失败（权限不足/老驱动）怎么办 | **不藏入口**：按"未知版本"档显示，并在状态栏说"无法识别服务端版本"；**不是**静默退回"都不支持" |
| ③ | 缓存 TTL 做在哪 | **只做在完成目录缓存与版本缓存上**；树上不做 TTL（用户展开状态不该自己过期），用刷新表达 |
| ④ | PG DDL 的类型串与序列 | **照抄 `format_type` 输出**（`character varying(50)`）；`serial` **还原成 `serial`**（与 pg_dump 同向） |
| ⑤ | 四期的两个上限 | 单页 **200** 行、服务端搜索命中上限 **500**；两处共用同一格常量<br>**2026-09-28 订正（只动了"共用"这半）**：单页那件已落地（§6.21.22），落地时**只立了 `schemaPageSize` 一格**、没有与 500 共用（500 那一件还没写）。建议改成两格独立常量：一个是取数窗口（手感）、一个是结果集上限（代价），耦合起来一个改另一个跟着变。等四期第二件落地时重议 |
| ⑥ | 实施顺序（若这批一次做） | 二期A → 三期重命名 → 三期 DDL → **二期能力表（版本探测）** → 四期加载更多 → 四期服务端搜索 → 四期范围选择器 → 二期B（触发器/序列） → 分区。理由：能力表在"加载更多的旧版本退化"之前必须先有判据；分区最贵、放最后 |
| ⑦ | 五期（危险操作） | 仍**单独授权**，不在本方案内（删除/截断/重建索引/改约束/改权限） |

**明确不做**：搜**定义**（要全表扫）、MySQL 的序列节点（该引擎没有，界面明写不支持而不画空目录）、同义词/类型/包/包体/事件（§6.21.4 已划出）、索引视图（等人问起）。

**本方案不含任何代码改动**（本节只有取证与设计）；落地时按仓库硬规矩：每条新目录查询一条脚本化 driver 闸门、每个新交互一条跨帧闸门、每条"不该发生"的断言配真负对照，实机项按 `DBOPS_LIVE` 约定补 §10.3。

#### 6.21.19 二期 A 档落地记录：PostgreSQL 的类型徽标（物化视图／分区表／外部表）（2026-09-28，**未发版**）

**范围**：§6.21.15 那条「A 档『只是标出来』」——二期里最便宜的一刀，先落地、先上眼睛。

**改法（三处 ＋ 一颗纯函数）**：`SchemaNode` 加 `Badge` 字段（`schema_tree.go:46-49`）——**必须与 `Desc` 分开**：展开成功时那句 `Desc = schemaDescOnline` 会把状态写回同一格，徽标混进去会在用户点开它的那一刻消失；`loadPostgresRelations` 的 SELECT 多取一列 `c.relkind`（`postgres.go:171`），按新纯函数 `postgresRelationBadge`（`postgres.go:144-161`）填 `Badge`；行右端那一格由新纯函数 `schemaRowDesc`（`view.go:5558-5575`）决定，**优先级：失败/未打开 > 徽标 > 在线**（不合并成一句：9.5sp 的弱化灰在窄窗上先被裁掉的是后面那段，而「打不开」永远最该看见）。「在线」那句收成常量 `schemaDescOnline`（两处引用）。

**翻译表**：`'r'`（普通表）与 `'v'`（视图）**留空**（它们显示成的那一类就是它们本身）；`'m'` → 物化视图、`'p'` → 分区表、`'f'` → 外部表；**没见过的字母也留空**（把生字母画到界面上比不标更坏）。

**闸门 2 条新 ＋ 1 条既有扩**：`TestPostgresRelationBadgeMapping`（八格翻译表，含空白与未知字母）／`TestSchemaRowDescPriority`（八格取用顺序，含「失败压住徽标」与「nil 不炸」）／既有的 `TestPostgresRelationQueriesBindSchemaAndSplitRelkind` 扩成两列夹具并加一条**选择列**断言——`c.relkind` 在 WHERE 里本来就有一处 `relkind IN (...)`，只搜子串会把「没选它」判成绿（这正是本批第一条变异没红的原因，见下）。

**变异 6 颗，逐条真跑、各归其位**：B1 翻译表永远空 ⇒ 红 2；B2 `'p'` 档丢 ⇒ 红 2；B3 选择列不取 `relkind` ⇒ 红 1（**第一版没红**：断言搜的是子串 `c.relkind`，而 WHERE 里有它 ⇒ 改成断 `SELECT c.relname, c.relkind` 才成真变异）；B4 加载器不填 `Badge` ⇒ 红 1；B5 行右端只认状态 ⇒ 红 1；B6 徽标压过失败文案 ⇒ 红 1（**第一版不编译**：把分支改成 `if false` 会让 `desc` 变量没人用 ⇒ 换成「在线当成空串」那种改法才编译得过并真红）。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 999 ＋ SKIP 8 ＝ 1007**（上一批 997＋8，净增 2 ＝ 本批新闸门函数数）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变）、`sql_query` `ok 94.840s`；`themecheck` **116 项 PASS / 0 FAIL**（对象树面板不在离屏夹具里 ⇒ 无像素面；徽标沿用行右端那格既有排版，没有新控件）。

**未闭合**：① **实机眼睛**——PG 上找个带物化视图或分区表的库展开看一眼（见 §10.3 第 ㉗ 组）；② B 档（触发器／序列／分区分类）、能力表、TTL、错误分类仍未做（§6.21.15 余下各条）。

#### 6.21.20 三期落地记录：PostgreSQL 的重命名与建表脚本（2026-09-28，**未发版**）

**范围**：§6.21.16 的两件（PG 过程 V2 已随 #9 落地，见 §6.20.18）。

**一、重命名**（`schema_actions.go` 的 `schemaRenameSQL` 加 PG 分支，四句）：

| 节点 | 语句 |
|---|---|
| 表 | `ALTER TABLE "s"."t" RENAME TO "new"` |
| 视图 | `ALTER VIEW "s"."v" RENAME TO "new"` |
| **物化视图** | `ALTER MATERIALIZED VIEW "s"."m" RENAME TO "new"` ← **靠徽标认出来**（§6.21.19 的连带收益）：树上它并进「视图」分类，而 PG 的 `ALTER VIEW` 改不了物化视图（回「… is not a view」） |
| 过程／函数 | `ALTER PROCEDURE|FUNCTION "s"."f"(签名) RENAME TO "new"` ← **重载必须带签名**，签名从树上带下来（`RoutineSignature`），别的三家没有这一格 |

- **不带末尾分号**：这一句由 `executeSchemaAction` 的 `ExecContext` 原样发出，而 PG 那条 `SET search_path`（`postgresSearchPathSQL`）同样不带——两处形状一致（Oracle 那条不带分号的理由见它自己的注释）。
- **大小写不折叠**：我们的 ALTER 是**加引号**发的（`postgresRegClass`），引号里的名字原样保留 ⇒ 用户敲什么，服务器上就是什么，界面与库一致（与 Oracle 的 `ToUpper` 相反）。
- **支持面拆成两个函数**：原先把「重命名」与「导出表结构」合用一个 `schemaRenameSupportedDialect`（历史上两处同三家成对出现）。PG 的重命名先落地，合成一个就会让「导出表结构」跟着亮、而 `generateTableDDL` 还没有 PG 分支——正是 §6.12.8 收掉过的「菜单可见、点了报不支持」。现在 `schemaRenameSupportedDialect` 与 `schemaDDLSupportedDialect` 各管一摊，菜单过滤按动作分开问（`view.go:5042-5045`）。

**二、建表脚本**（新文件 `schema_ddl_postgres.go`，四段目录查询＋一层纯拼装）：

1. **列**：`pg_attribute` + `format_type`（**跳过 dropped 列**：`NOT a.attisdropped` 与 `attnum > 0`）+ `pg_attrdef`/`pg_get_expr` 取默认值 + `attidentity`（PG 10+ 的 identity → `GENERATED ALWAYS/BY DEFAULT AS IDENTITY`）+ `pg_get_serial_sequence`（**服务器自己交回"这一列拥有哪个序列"**，不按名字猜）+ `col_description` 取列注释。
2. **约束**：`pg_constraint` + `pg_get_constraintdef`，主键在前（`ORDER BY CASE contype WHEN 'p' THEN 0 …`）——贴回去时外键能引用到已建的键。
3. **索引**：`pg_index` + `pg_get_indexdef`，**排除约束认领的索引**（`NOT EXISTS (SELECT 1 FROM pg_constraint con WHERE con.conindid = i.indexrelid)`）——主键/唯一约束各自带一个索引，不排除就会先出一个 `CONSTRAINT … PRIMARY KEY` 再出一个同名的 `CREATE INDEX`（§6.21.4 第 3 条）。
4. **表注释**：`obj_description(...::regclass, 'pg_class')`。
5. **拼装**（纯函数 `assemblePostgresDDL`）：`CREATE TABLE`（列＋约束）→ 非约束索引 → `COMMENT ON TABLE/COLUMN`；没有注释时**不留空 COMMENT 行**（那种行贴回去是语法错）。

**两条写进代码的取舍**：① **`serial` 家族只认三种整型**（`smallint`/`integer`/`bigint` ⇒ `smallserial`/`serial`/`bigserial`），判据是"类型是整型 **且** 服务器说这一列拥有序列"；**手写的 `nextval(...)` 不套关键字**——套上去等于把"引用了哪个序列"这条信息改掉。② 注释文本只翻单引号（`escapeSQLString` 那套），**不翻反斜杠**：PG 的 `standard_conforming_strings` 默认 on，替它翻反引号会把注释改样（§6.20.13 那条口径的镜像面）。

**闸门 7 条新（本批共 +7：重命名 2 ＋ 建表脚本 5）**：`TestPostgresRenameSQLShapes`（五格语句逐字节 ＋ 引号翻倍 ＋ 列/文件夹两格不支持）／`TestPostgresRenamedNodeNameKeepsSignature`（例程标签保签名、表名不折大小写、**支持面两格**）／`TestSerialKeywordForMatchesCatalogTruth`（六格，含"手写 nextval 不算 serial"与"非整型上的序列不套关键字"）／`TestPostgresColumnDDLShapes`（六格：serial/identity 两档/普通默认值/`format_type` 原文/引号名）／`TestAssemblePostgresDDLLayout`（逐字节 ＋ 无注释不留空行）／`TestGeneratePostgresTableDDLUsesCatalogQueries`（脚本化驱动：四条查询各自的形状 ＋ 最终脚本逐字节）／`TestGeneratePostgresTableDDLRefusesEmptyColumnList`（读不到列时报错，不交空壳）。既有的 `TestSchemaMenuItemsHideUnsupportedActions` 两处翻转（PG 表菜单从「复制名称｜查看详情」→「复制名称｜查看详情｜重命名｜导出表结构」）。

**变异 13 颗，逐条真跑、各归其位**：重命名 R1 物化视图也发 `ALTER VIEW` ⇒ 红 1；R2 例程不带签名 ⇒ 红 1；R3 限定名不过引号 ⇒ 红 1；R4 支持面摘掉 PG ⇒ 红 2（**期望表第一次多写了一格**：`TestPostgresRenameSQLShapes` 直接调 `schemaRenameSQL`，支持面摘不摘它都不变，实跑纠正）；R5 建表脚本支持面连 PG 一起开 ⇒ 红 2；R6 重命名后标签丢签名 ⇒ 红 1。建表脚本 D1 索引不排除约束索引 ⇒ 红 1；D2 serial 判据不看"拥有序列" ⇒ 红 1；D3 丢 `NOT NULL` ⇒ 红 3；D4 identity 当普通列 ⇒ 红 1；D5 丢表注释 ⇒ 红 2；D6 注释单引号不翻倍 ⇒ 红 1；D7 regclass 字面量不过引号 ⇒ 红 1。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1006 ＋ SKIP 8 ＝ 1014**（上一批 999＋8，净增 7 ＝ 本批新闸门函数数）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变）；`themecheck` **116 项 PASS / 0 FAIL**（重命名与建表脚本都不新增界面）。**连跑两遍都全绿**——第一遍曾红在别处（见下）。

**一条顺带修掉的竞态（也是那第一遍红的根因）**：`TestDialogConfirmDispatchesTheRun` 报 `TempDir RemoveAll cleanup: … history.db: being used by another process`。根因是**执行协程还没结束**（那个用例只验"确认后派发了执行"，不等它跑完）而历史写入在协程里——它可能在用例收尾之后才打开库，句柄留到临时目录清理时。处置：**写入侧自带开合**（`recordQueryHistory` 写一行就 `Open`+`Insert`+`Close`，不再长期占着单例），读那一侧（弹窗）仍用单例、由 `Shutdown` 关。顺带收益：两份产物共用同一个 `history.db` 时，句柄开着的时间从"整个会话"缩到"一次写入"。

**未闭合**：① **实机**——重命名与建表脚本都要一条真 PG（见 §10.3 第 ㉘ 组）；② **列重命名**没做（菜单里 `SchemaColumn` 本来就没有「重命名」项，四家都没有这条 SQL ⇒ 要单开一块，不在本批）；③ 三期的第三块（PG 索引节点）仍没做——它属于二期 B 档那一批。

#### 6.21.21 二期能力表落地记录：服务端版本探测与 `capabilityFor`（2026-09-28，**未发版**）

**范围**：§6.21.15 ②。三级来源里的前两级（`dialect` → `serverVersion`）；**第三级（权限）刻意不做**——按 §6.21.9 已拍的两段式，二期只走"查询失败 ⇒ 该节点标读不了"的被动路径。

**落地（新文件 `schema_capability.go` ＋ 三处接线）**：

- `ServerInfo{Family, Major}`，`Major == 0` 表示**未知**；
- `serverVersionQueries(typ)` 四家各一条（**Oracle 两条候补**：`v$instance` 要额外授权，失败退 `product_component_version`）；
- `parseServerMajor(typ, raw)` 纯函数：MSSQL 直接 `Atoi`；PG 的 `server_version_num` 按 `n/10000`（`150003→15`、`90603→9`）也认点分串；Oracle 取点分串第一段（`19.0.0.0.0→19`）；MySQL **要认 MariaDB 的兼容前缀**——`"5.5.5-10.4.11-MariaDB"` 拿第一段会读成 MySQL 5，所以串里出现 `MariaDB` 时取**最后一段**版本号。**认不出来返回 0**，不猜；
- `detectServerInfo(ctx, conn, typ)` 逐条试探测语句，全失败回"未知"；
- `capabilityFor(info, action)` **一张表**，三个动作：`capRoutineCategories`（PG 11 的 `prokind`）、`capLoadMore`（MSSQL 2012／Oracle 12c；MySQL 与 PG 一直有）、`capProcedureOutParams`（PG 14，§6.20.18 那条版本事实）。**未知（0）一律为真**——拍板 ②：探测不到不该让一台正常的服务器凭空少东西；
- **缓存**：`View.serverInfos` 按「引擎＋资产名」键，`ensureServerInfo` 在**加载协程**里探一次（不是 UI 线程），已有结论就不再探；`serverMajorFor(p)` 给装载器读。服务端大版本不会中途变 ⇒ **不进 TTL**。

**一处真实接线（这一批不是空壳）**：PG 的例程装载器分了两档 —— `loadPostgresRoutinesFor(ctx, db, node, procedures, major)`：PG ≤10 换 `(NOT p.proisagg AND NOT p.proiswindow)` 且**不选 `prokind` 列**（选了就是 42703），`RoutineKind` 交回空串；**PG 10 的「存储过程」连查询都不发**（那一档在 PG 10 上本来就是空的，不是"读不到"）。档位**只问能力表**（`legacy := !capabilityFor(...)`），装载器里不再另写一个 `major < 11` 的第二把尺。旧的 `loadPostgresFunctions/Procedures` 保留为 `major=0`（未知 ⇒ 现代写法）的薄包装，既有闸门不动。

**闸门 5 条**：`TestParseServerMajorPerDialect`（14 格：四家 ＋ MariaDB 两种串 ＋ 未知引擎 ＋ 空串/垃圾串）／`TestCapabilityTableByVersion`（15 格：三档 × 三动作 ＋ "没写的动作按能做"）／`TestDetectServerInfoUsesDialectProbes`（四家探测语句 ＋ **Oracle 候补真走到第二条** ＋ 无结果不抛错）／`TestLoadPostgresRoutinesSwitchesSQLByVersion`（现代/低版本两条 SQL 的**互斥**：低版本查询里不许出现 `p.prokind`，现代查询里不许出现 `proisagg`；PG 10 的过程**零查询**；未知版本走现代档）／`TestEnsureServerInfoCachesPerProfile`（同资产只探一次 ＋ 没探过的资产读出来是 0）。

**变异 7 颗，逐条真跑**：C1 PG 例程门槛写成 12 ⇒ 红 1（**期望表第一版多写了一格**：装载器闸门喂的是 15 与 9，门槛改成 12 两边结论不变 ⇒ 实跑纠正）；C2 未知当老版本 ⇒ 红 2；C3 `server_version_num` 不除 10000 ⇒ 红 3（解析表 ＋ 探测闸门 ＋ 缓存闸门全中，都是真后果）；C4 MariaDB 兼容前缀照第一段读 ⇒ 红 1；C5 低版本仍选 `prokind` ⇒ 红 1；C6 PG 10 的过程照旧发查询 ⇒ 红 1；C7 缓存失效（每次展开都探）⇒ 红 1。

**一条落地时被自己的闸门抓到的错**：能力表第一版把 PG 的 `capLoadMore` 和 `capRoutineCategories` 并成一条 `>= 11`，于是 **PG 10 被判成"不能分页"**（PG 一直有 `LIMIT/OFFSET`）。`TestCapabilityTableByVersion` 里那一格当场红，改成分开两档。这条记在这里是因为它正是"能力表要有判据"的理由。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1011 ＋ SKIP 8 ＝ 1019**（上一批 1006＋8，净增 5 ＝ 本批新闸门函数数）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变）、`sql_query` `ok 154.983s`（**本机负载**：同一天轻载轮次 62～95 秒）；`themecheck` **116 项 PASS / 0 FAIL**（探测与表都在进程内，无像素面）。

**未闭合**：① **实机**——四家的探测语句各要在一台真服务器上跑一次，尤其 Oracle 的两条候补与 MariaDB 的串（见 §10.3 第 ㉙ 组）；② `capLoadMore` 与 `capProcedureOutParams` **今天还没有消费者**（分页在四期、PG 14 那格是给过程弹窗以后用的）——它们是**先立档**，不是已生效的开关；**同日订正：`capLoadMore` 当天就有消费者了**（§6.21.22 的分页按它分档：能力表为假 ⇒ 四个分类一次全取），`capProcedureOutParams` 仍空着；③ 权限那一级（第三级）仍走被动路径。

#### 6.21.22 四期落地记录（第一件）：分类文件夹的「加载更多…」（2026-09-28，**未发版**）

**范围**：§6.21.17 三件里的第一件（顺序按 §6.21.18 ⑥：能力表之后就是它）。要除的病是**静默截断**——四个分类文件夹原先一律 `ORDER BY name` 且**无 `LIMIT`**，几千张表的库一次把行全建出来（内存与帧时间都吃在这里），而"用户看到的是不是全部"在那条路上根本没有判据。

**改法（新文件 `schema_paging.go` ＋ 14 个装载器分页化 ＋ 一处分发改造 ＋ 一处路由）**：

- `schemaPage{Offset, Limit}`，`Limit == 0` 表示**不分页**（老行为：能力表说这台服务器不能分页时走这一档）；
- `pageClause(typ, p, firstArg)` 只负责"某家怎么拼窗口"，`firstArg` 是**下一个可用占位符编号**（MSSQL 与 Oracle 的编号要跟着已有参数走：schema 占了 `@p1`，分页就得是 `@p2/@p3`）；
- `probe()` 交回"**多取一行**"的窗口，`trimSchemaPage` 把那一行收成 `hasMore` 判据。**刻意不在 SQL 里发 `COUNT`**：MySQL 5.7 没有窗口函数，`COUNT(*) OVER ()` 在那一家直接是语法错；多取一行的代价是驱动侧一次多余的行还是远小于一条 COUNT 往返；
- `loadCategoryPageFor` 是四个分类 → 四个装载器的**唯一映射**（初次展开与加载更多共用它），`view.go` 里原先那 16 个逐方言 `case` 收成一处；
- `withSchemaMoreRow` / `countSchemaObjects`：那一行由父文件夹复制出连接与作用域，**数对象时不算它**（它是下一页的 offset，多算一行每页都会跳过一条）；
- `startSchemaLoadMore`：offset 从已加载条数续、结果是**追加**（不重载整层 ⇒ 用户已经展开的子节点一个都不动），世代校验与回执走 `startLoadNode` 那条链路；
- `toggleSchemaNode` 里加 one-branch 路由：那一行不是可展开节点，点击落到**父文件夹**（节点上没有父指针）。

**三条口径**：① 单页 **200**（`schemaPageSize`）。**这里与已拍板的一条有出**：§6.21.18 ⑤ 拍的是"单页 200、命中上限 500，**两处共用同一格常量**"，而落地时 500 那一件（服务端搜索）还没写，本批只立了 `schemaPageSize` 这一格。**我的判断是两处不该共用一格**——一个是"每次取多少行"（取数窗口，与手感有关）、一个是"最多显示多少条命中"（结果集上限，与代价有关），一个改另一个跟着变是耦合；等四期第二件落地时按这条重议，**不按已拍原文硬凑**。② 不能分页的服务器（`capLoadMore` 为假）**退化成一次全取**、不是静默少给——`capLoadMore` 至此有了第一个消费者；③ 那一行是**虚拟行**（`NodeType: "more"`）：不进 `Count`、不进补全实体、右键**不出菜单**（`schemaMenuItems` 按 `Kind` 认不出它 ⇒ 空菜单走 `layoutSchemaMenu` 的自动收起，不是留一个空浮层）。行右端的文案是"已加载 N 条"（走既有 `schemaRowDesc`，与徽标同一条取用链）。

**闸门 8 条**（新文件 `schema_paging_test.go`）：纯函数 3（四家窗口片段与绑定值**同序**／裁剪探测四格：正好一页、多一行、不满一页、不分页不做任何裁剪／那一行的构造与计数）+ 驱动 2（四家装载器各一条：分页片段真进 SQL 且绑定值对得上；**扫描闸门**：14 处 `pageClause` 调用点逐一要求 `probe()`）+ 白盒 3（首页/次页窗口随能力表分档／追加语义：offset 从已加载条数续、兄弟节点一个不动、翻到头那一行消失／那一行的行路径路由与计数）。PG 的 `LIMIT $2 OFFSET $3` 绑的是 (limit, offset) 而 MySQL 的 `LIMIT ?, ?` 是 (offset, limit)——这是本批最容易写错的一格，两条驱动闸门都专门用**不同的两个数**取窗口。

**三条被自己的闸门抓出来的缺陷**（都出在本批新写的代码里；落记录时已修，各有一条闸门钉住）：

1. **那一行永远不消失、还会越翻越多**：`withSchemaMoreRow` 原来只做 `append`，而追加路径把 `folder.Children`（里面已经带着上一轮那一行）原样递回来 ⇒ 翻到头也去不掉。修法：重建时**先滤掉**来的 `schemaNodeMore` 行，并按滤完的条数写"已加载 N 条"。
2. **点那一行是死路**：回查父文件夹用了 `schemaNodeAtPath`——它是**刷新那套路径口径**（`/库/表`，前导斜杠、不含 `root` 段），而点击拿到的是**渲染器那套行路径**（`root/连接/库/表`）。两套口径只差前缀，但一条也匹配不上 ⇒ `parent == nil`、点击毫无反应（且不报错）。修法：新 `schemaNodeByRowPath`（口径与 `flattenSchemaChildren` + `schemaPathSegment` 一致）并把这层差别写进注释——**这是"回查"类代码最容易踩的坑，两套口径在全仓各有一批使用者**。
3. **只有第一页能看见**：装载器把 `page` 原样交给 `pageClause`，没有 +1 探测 ⇒ `trimSchemaPage` 永远判 `hasMore=false`，那一行**根本不出现**（用户看到的是被静默截断的 200 行）。修法：`page.probe()` 落到 14 处调用点，并补一条**扫描闸门**把每一处都钉住——四家的驱动闸门只走得到 4 处，漏掉剩下 10 处同样是静默。

**变异 4 颗，逐条真跑、各归其位**：M1 不滤旧的那一行 ⇒ 红 2（纯函数那条 ＋ 追加那条）；M2 回查改回 `schemaNodeAtPath` ⇒ 红 1（正是缺陷 2）；M3 只拆掉 MSSQL 表装载器的 `probe()` ⇒ 红 2（扫描闸门点名 `view.go:2669`、驱动闸门报 `[dbo 200 200] want [dbo 200 201]`）；M4 追加改成替换 ⇒ 红 1（"第一页那 200 条一条都不能少"）。脚本 `finally` 还原后八条闸门复跑全绿。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1019 ＋ SKIP 8 ＝ 1027**（上一批 1011＋8，净增 8 ＝ 7 条分页闸门 ＋ 1 条扫描闸门）、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（不变）、`sql_query` **PASS 441 ＋ SKIP 7**、`ok 134.215s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（本批一个新控件都没加：那一行与既有文件夹行同构，且对象树面板不在离屏夹具里 ⇒ 无像素面）。

**未闭合（四条）**：① **实机**——四家的分页片段一次真库都没跑过（尤其 MSSQL 2012 与 Oracle 12c 这两档的语法边界、以及低版本服务器退化成"一次全取"时状态栏怎么说），见 §10.3 第 ㉚ 组；② §6.21.17 方案里那句"总数大于一页时状态栏给**还有 N 条未加载**"**没做**——要那个总数就得再发一条 COUNT，与本批"多取一行比 COUNT 便宜"的口径直接冲突，**记在这里以免被当成漏做**（真要做，建议改成"再点一次才知道还有没有"，或者把总数缓存在文件夹上）；③ 文件夹名带进度（`表 (Tables - 1..200 / 5000)`）那档文案**同因未做**，行右端只写"已加载 N 条"；④ 四期的后两件（服务端名字搜索、范围选择器）仍没动代码。

#### 6.21.23 四期落地记录（第二件）：服务端名字搜索（2026-09-28，**未发版**）

**范围**：§6.21.17 三件里的第二件（顺序按 §6.21.18 ⑥：它排在「加载更多」之后、范围选择器之前）。要除的病是**为一个名字把几千个名字搬回来**：那条路是反过来的——搜索框一有字就把**所有**可加载分支整枝取回来，再在客户端用 `strings.Contains` 过滤（`schema_filter.go`）。

**改法（新文件 `schema_search.go` ＋ `schemaPage.NamePattern` ＋ 14 个装载器各加一句 ＋ 搜索路径三处）**：

- `schemaSearchPattern(raw)`：trim、两端加 `%`、把 `!`／`%`／`_` 三个字符**按字面量转义**（用户输入的名字里 `_` 是常态，当通配符会静默多出一堆 `ICD10XCODE`）；
- `nameSearchCondition(typ, column, pattern, firstArg)`：**PG 用 `ILIKE`，其余三家统一 `LOWER(列) LIKE LOWER(值)`**——不是审美：MySQL 与 MSSQL 的大小写敏感性跟着 collation 走、Oracle 默认敏感，写 `LOWER()` 是把语义钉在语句里，而不是钉在"那台服务器碰巧怎么配的"上。四家都带 `ESCAPE '!'`：不用反斜杠是因为它在 MySQL 的字符串字面量里还要再翻一倍，而且随 `NO_BACKSLASH_ESCAPES` 变义；
- `schemaSearchPage(query)`：offset 0、上限 `schemaSearchHitLimit`（500）、带上模式；装载器里 `page.probe()` 照旧多取一行，用来判"这一路是否已被截断"；
- 14 个装载器各加一句 `appendNameSearch(...)`（两个 MSSQL 装载器的 WHERE 是可选的，它们自己判 `WHERE`/`AND`）；PG 例程的**两档查询**（现代／低版本）共同尾巴 `loadPostgresRoutineRows` 里加，两档不会各拼一份；
- `loadCategoryPageFor`（分类的**唯一**分发入口）在搜索档给命中行打 `NameMatch`——**打标只在这一处**，装载器不管这件事；
- `branchMatches` 认这一格：服务端判定的命中**不许**再过一次客户端的 `Contains`（口径原文：一条名字大小写不匹配、但服务端 `ILIKE` 认的记录必须出现在结果里）；
- 搜索路径三处：取页用 `schemaSearchPage(v.schemaSearchLast)`；回投带 `searching`（标 `SearchFilled`）与 `truncated`（状态栏）；`dropSearchFilledBranches` 在**清空搜索框**与**换搜索词**两条路上把命中子集退回未加载。

**三条口径**：① **只搜名字，不搜定义**（搜定义要全表扫，§6.21.17 已明确不做）；② **命中上限是总数**：单条查询 500（+1 探测）**再**在合并处按总数裁 500——树是按 schema 分叉的，四个分类 × 很多个 schema，每一路都能各自回满 500 条，只靠单条查询的上限挡不住；超限状态栏说"搜索命中超过 500 条，只显示前 500 条，请缩小范围"；③ 为什么必须有 `SearchFilled`：搜索只把**命中行**挂进分类文件夹，而那个文件夹会被标成 `Loaded`——不退的话，用户清掉搜索框之后看到的是一个"加载完了但只有几条"的表分类，而且再展开也不会补（`Loaded` 为真就不重取）。

**闸门 9 条**（新文件 `schema_search_server_test.go`）：纯函数 4（模式的转义与 trim／四家条件片段与绑定值同序／总数裁剪四格／`NameMatch` 双向：**同一条名字不含查询词的节点，只有这一格能把它判成命中**）+ 驱动 1（四家各挑一条分类装载器 + PG 低版本那一档，走 `loadCategoryPageFor` 而不是裸装载器——**打标在那一处做，绕开它就等于闸门只验自己搭的半条路**；另配一条负对照断"非搜索档的 SQL 里不许出现 LIKE、也不许打标"）+ 白盒 3（`SearchFilled` 只标分类、撞上限时状态栏有话说／`dropSearchFilledBranches` 只退被搜过的那几支／**清空与换词这两条路上真的调了它**——纯函数闸门验不到"没人调"）+ 接线 1（源码扫描：全局搜索那一处必须把搜索页交给装载器，且不许再退回 `schemaPage{}` 整份取）。

**变异 6 颗，逐条真跑、各归其位**：M1 下划线不转义 ⇒ 红 1；M2 PG 退回 `LIKE` ⇒ 红 2（条件表 ＋ 驱动）；M3 总数不裁 ⇒ 红 1；M4 客户端不认命中标 ⇒ 红 1；M5 分发入口漏掉打标 ⇒ 红 1；M6 清空搜索框不退回 ⇒ 红 1（只红"清空"那条子用例——换词那条路上还有一处调用，变异只拆了一处，红得对）。脚本 `finally` 还原后九条闸门复跑全绿。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1028 ＋ SKIP 8 ＝ 1036**（上一批 1019＋8，净增 9 ＝ 本批新闸门函数数）、一级 293 ＋ 二级 24 ＝ 嵌套 **317**（＋2 是本批那条带两个子用例的调用点闸门）、`sql_query` `ok 124.613s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（没有新控件，搜索框与行表都是既有的）。

**未闭合（四条）**：① **实机**——四家的 `LOWER()/ILIKE + ESCAPE '!'` 组合一次真库都没跑过（尤其 MSSQL 在区分大小写 collation 的库上、Oracle 的 `ESCAPE` 语法、MySQL 5.7 的 `information_schema` 上 `LOWER()` 的表现），见 §10.3 第 ㉛ 组；② **范围选择器（第三件）没做**——所以今天的目标集仍是"**已物化树上未加载的分支**"：搜索能下推到服务端，但**只覆盖用户已经展开到的那几支**，"当前库／连接内全部库"那种起点要等第三件；③ 上限裁剪按**遍历顺序**取前 500 条：同一个词在同一棵树上两次搜结果稳定，但换一棵树（或换一次展开顺序）留下的可能是另一批 500 条，界面上的"前 500 条"不是"最相关的 500 条"（也没有相关性可言）；④ 搜索仍**不下钻**到列／索引（§6.21.11 的口径未变，`schemaSearchLoadable` 的名单一个字没改）。

#### 6.21.24 四期第三件方案：搜索范围选择器（2026-09-28 立项；**已按建议档落地：§6.21.25**）

**为什么要单独立一节**：§6.21.17 原来写的"默认档取 `当前 Schema`，与今天的隐式行为一致"这半句已被取证推翻（订正写在那一节里）：今天的搜索是**全部连接 × 全部库**——未加载的连接／库／schema 会被递归一路展开到底、逐个分类下发名字查询。所以第三件是**收窄**，不是扩展；它的价值在于"让默认范围可控、把跨库成本交到用户手上"。

**一、落点与控件**

- 位置：筛选框那一行现在只放一个输入框（`view.go:4595-4604`）。改成横向 Flex：`[档位选择器 | 输入框]`。
- 控件：用现成的 `components.SelectBox`（有当前值、方向键/Home/End/回车、整窗收起，`select_box.go:23`），**不用** `ActionMenu`——那一份在注释里明确写着"与 SelectBox 的区别是它没有「当前值」"（`action_menu.go:28`），档位是"选了个值"，不是"做了一次动作"。
- 宽度预算：面板宽 `v.schemaWidth` 夹在 160~480dp（`view.go:4555-4561`），输入框宽度现在是 `width - 20`（`:4564`）。改成分给选择器（建议 96dp）与间距之后，**160dp 档只剩约 36dp 给输入框**——不可用。窄档行为要定一条（建议：面板窄于 240dp 时选择器收成一颗只写"库／Schema"两三个字的紧凑按钮，或把选择器整体挪到输入框下一行）。**这一条只有实机判得**（见文末实机组）。
- 状态：`View` 加两格（档位下标 + `SelectBox` 实例），与 `schemaSearch`（`:375` 字段、`:565` 占位与宽）并列；两格都只在 UI 线程读写，不需要锁。

**二、"当前"的真值只有一处（不新建第三处）**

- 直接读 `v.activeScope`（`view.go:82`）：单击树上任何一行都会经 `setActiveScope`（`:5565`）更新它，页签换资产/库时还会被整体清写（`:3186`／`:3207`／`:3254`）——于是"档位跟着用户最后点的那一处走"，与树上高亮天然一致。
- `activeScope.Connection == ""` 时退回 `selectedProfile()`（`:865`）：只拿得到连接，库/Schema 留空 ⇒ 一、二档此时**不可用**（选项禁灰 + 状态栏说一句"先在树上选一个库或 Schema"），三档仍可用。
- **不**去读页签的 `page.Database/page.Schema`：那是"这条语句往哪跑"的作用域（§6.14.1 ②），与"在哪儿找对象"是两件事；把它当搜索范围的真值会让"切页签顺手换掉搜索范围"。

**三、三档在四家的落地（按方言裁剪选项）**

| 档 | MSSQL | PostgreSQL | MySQL | Oracle |
|---|---|---|---|---|
| ① 当前 Schema | schema 下四个分类 | 同 | **无 schema 层** ⇒ 与 ② 同义 | schema(=用户) 下四个分类 |
| ② 当前库 | 库下所有 schema | 同（每库一条连接） | 库下四个分类 | **无库层** ⇒ 与 ③ 同义 |
| ③ 连接内全部库 | 连接下所有库 | 同 | 同 | 文案改「连接内全部 **Schema**」 |

建议按方言**裁剪**选项而不是画一个选不动的档：Oracle 只出「当前 Schema／连接内全部 Schema」两项、第三档文案随方言变；MySQL 只出「当前库／连接内全部库」两项（库即 schema，两项之间的"当前 Schema"没有意义）。

**四、范围怎么进到取数链路（本方案的核心，最小改动）**

不新建"从某个库出发收 targets"的第二套遍历——给现有递归**加一条作用域谓词**：

- `type schemaSearchScope struct{ Connection, Database, Schema string }`，**空字段＝不限制**；
- 纯函数 `allows(n *SchemaNode) bool`：**节点该格为空就放行**（连接节点上没有库名、库节点上没有 schema 名——信息不全时不能凭空格把它判出局），非空则必须与档位相等；
- 两处接上：`collectSchemaSearchTargets`（`:2255`）收 targets 时过滤；`collectSchemaSearchUpdates`（`:2171`）**下探孩子时也过滤**——后者才是省钱的那一步：连接节点被放行 → 取回库列表 → **只对命中的那个库下探**，其余库一条查询都不发（否则"当前库"只是把结果滤掉、钱照花）。
- 三档就是三组字段：① `Connection+Database+Schema`；② `Connection+Database`；③ `Connection`。（与第三节的裁剪同源：Oracle 的 ②③ 同义、MySQL 的 ①② 同义。）

**五、顺手修两处既有缺口（都在本件范围内）**

1. **分页 × 搜索的静默漏搜**（§6.21.23 记的那条）：`Loaded=true` 但仍 `HasMore=true` 的分类（只装了第一页 200 条）不在 targets 里（`collectSchemaSearchTargets` 的 `!node.Loaded` 那一格），它的第 201 条起既不在树里、也不会被查 ⇒ **搜不到，且不报错**。处置：搜索档把这类分类也当目标，条件从 `!Loaded` 放宽成 `!Loaded || (搜索档 && HasMore)`，**整支重查**（带名字条件）并替换 children、标 `SearchFilled`（清空搜索时与别的命中子集一起退回未加载）。代价写清：用户此前"加载更多"翻出来的页数，在搜索期间与清空之后都不保留（回到第一页）。
2. **`dropSearchFilledBranches` 没清 `Expanded`**（schema_search.go）：清空搜索框后那些分类是"展开着但没有孩子"，要点两下才恢复加载。修法一行（连 `Expanded` 一起复位）。

**六、被搜索物化出来的容器要不要退**

- 现状：搜索会把沿途容器（库／schema／分类）物化并置 `Expanded=true`（`applySchemaSearchUpdates` 对每条 update 都这么写）。清空搜索后树上多出一堆摊开的节点——今天的全树搜索更严重，收窄后也还在（一次搜索至少把"当前连接"摊开）。
- 建议：给容器加一格 `SearchOnly`（"这层是搜索物化的、用户没手动碰过"），清空搜索时与分类的命中子集一起退；用户在树上**手动点过**（`toggleSchemaNode`）的容器撤掉这一格。不做也能用，但"搜一次树全摊开"会被当成缺陷报回来。

**七、PG 的多库成本与"一轮连接缓存"（建议做）**

- 事实：跨库节点每次加载都现拨现关（`metadataNeedsScopedDial` `view.go:1797`／`metadataDBFor` `:1815`），一轮"连接内全部库"的搜索在 12 库 × 3 schema 的 PG 上 ≈ **156 次登录**（按代码推算：每库 1 次 schema 列表 + 每 schema 4 次分类，全都要各自拨号）。
- 建议：搜索**这一轮之内**按库复用一条连接（同一轮里同库只登录一次），轮次收尾/取消时统一关。落点：给 `metadataDBFor` 加一个 `ctx` 形参（三个生产调用点 `view.go:2376`／`:2466`／`schema_paging.go:313` 都已经有 ctx），搜索轮把 `map[库]*sql.DB` 放进 ctx、`metadataDBFor` 见到就用。**不进热池**（内存红线不变：这份缓存只活一轮，收尾即关）。

**八、闸门计划（落地时按仓库硬规矩逐条做）**

- 纯函数：`allows` 表驱动（四家 × 三档 × "空字段放行"）／档位→选项裁剪表（Oracle 两项文案、MySQL 两项）／"当前"解析（activeScope 有值、空则退回资产）。
- 白盒：三档各一条 targets 断言；**"连接未加载时只对命中的库下探"**（用计数闭包当 loader，断"发了哪些库的查询"——这条正是第四节那句"否则钱照花"的判据）；第五节 1 的 `HasMore` 分类进 targets；第六节的容器随清空一起退。
- 跨帧：点选择器 → 选一档 → targets 变化（不碰真库，用计数闭包）；窄面板（160dp）下两款控件都还排得开（只到"不崩"级别，观感留给实机）。
- 负对照：把"当前"换成"永远当前资产" ⇒ 应红；**只过滤收 targets、不下探过滤** ⇒ 应红（必须能让"当前库"那条红，否则这两条闸门分辨不出"滤结果"与"少发查询"）。
- 接线：源码扫描（搜索入口用的是带谓词的那两颗，不是裸 `collectSchemaSearchTargets(root)`）。

**明确不做**：搜定义、不下钻列／索引（§6.21.11 口径不变）；每档独立命中上限（仍是总数 500）；档位不落设置文件（见待拍 ⑦）；第三件**不做跨连接**（"连接内全部库"就是字面意思——一条连接之内；今天那种"跨全部连接"的宽范围随本件一并收掉）。

**待拍（八条）**：

| # | 事项 | 我的建议 |
|---|---|---|
| ① | 默认档取哪一档 | **连接内全部库（当前连接）**：最接近今天的命中范围（今天还多一层"跨连接"），换档位是优化不是修复；选"当前 Schema"会把用户已经习惯的"随便搜全服务器"削掉，属于行为变更，不建议当默认 |
| ② | Oracle 的第二档 | 不出现（无库层），第三档文案改「连接内全部 Schema」 |
| ③ | MySQL 的第一档 | 与第二档合并显示为「当前库」（库即 schema） |
| ④ | 分页缺口的处置 | 整支重查（第五节 1），代价是"翻过的页数不保留" |
| ⑤ | 一轮连接缓存 | 做（第七节：PG 多库从 N×5 次登录降到 N 次） |
| ⑥ | 容器的 `SearchOnly` 退回 | 做（第六节），否则"搜一次树全摊开" |
| ⑦ | 档位要不要记住 | 只在进程内记（不写设置文件，与"参数值不落盘"同一取向） |
| ⑧ | "当前"的真值 | `activeScope` 优先、空则退回 `selectedProfile()`（第二节）；**不**读页签的库/Schema |

**2026-09-28 拍板：下表八条全部取建议档**（动工前逐条确认过），落地记录见 **§6.21.25**。

**实机项（落地时补 §10.3 第 ㉜ 组）**：① 三档各自"命中范围对不对"（选"当前库"时不该出别的库的对象；选"当前 Schema"时不该出别的 schema 的）；② 选择器在窄面板与 150%/175%/200% 缩放下的排布（这一条只能眼睛判，像素闸门够不着对象树面板）；③ Oracle 的档位文案与两档语义；④ PG 上"连接内全部库"一轮的观感（是否明显慢——它与第七节的缓存是否生效同一条判据）。

**本方案不含任何代码改动**（本节只有取证与设计）；落地时按仓库硬规矩：每条新行为一条闸门、每条"不该发生"的断言配真负对照、实机项按 `DBOPS_LIVE` 约定补 §10.3。

#### 6.21.25 四期落地记录（第三件）：搜索范围选择器（2026-09-28，**未发版**；待拍八条**全部按建议档拍定**）

**范围**：§6.21.24 的方案。八条待拍在动工前逐条确认、全部取建议档（默认档＝连接内全部库；按方言裁剪档位；分页缺口整支重查；分页缺口以外两处顺手修；"当前"取 `activeScope`；PG 一轮连接缓存做；容器 `SearchOnly` 退回做；档位只在进程内记）。

**落地（新文件 `schema_scope.go` ＋ 取数链路三处 ＋ 界面一处）**：

- **作用域与谓词**：`schemaSearchScope{Connection, Database, Schema}`（空字段＝不限制）＋ `allows`——**节点该格为空就放行**（连接上没有库名，不能凭空格判它出局）。三档折成三格：第三档只钉 Connection、第二档再钉 Database、第一档再钉 Schema；方言不成立的那一格主动清空（Oracle 无库层、MySQL 无 Schema 层）。
- **档位表按方言裁剪**（`schemaSearchScopeOptions`）：Oracle 两项（第三档文案改成「连接内全部 Schema」）、MySQL 两项（库即 schema，与第二档合并）、MSSQL/PG 三项；**还没在树上点过任何一行时只剩第三档**（一二档没有可钉的库/Schema）——这就是"置灰"在本仓的做法：不可用的档不出现在选项里，并在下拉打开时用状态栏说一句为什么。
- **谓词进递归（两处都要）**：`collectSchemaSearchTargets(root, scope)` 收 targets 时过滤；`collectSchemaSearchUpdates(ctx, targets, load, allow)` **下探孩子时也过滤**——后者才是省钱那一步（连接放行 → 取回库列表 → 只对命中的库下探，其余库一条查询都不发）。
- **"当前"只有一处真值**：`v.activeScope`（点连接/库/schema/对象都会更新它，`selectDatabaseNode` 也写），为空时退回 `selectedProfile()`（只给连接）。
- **界面**：筛选框那一行改成 `[SelectBox | 输入框]`，选择器走 `components.SelectBox`（有"当前值"语义）；宽度取主题新令牌（`ScopeSelectorWidth 96`／`Compact 64`／`MinPanel 240`），**窄面板只换文案不换行**——行高不动，`listOriginY` 与右击菜单的纵向定位一个字都不用改。
- **换档＝重搜**：`schemaScopeDirty` 让"同一查询串"也重新过一遍防抖窗口（`schemaSearchAdvance` 的判据从"值变了"扩成"值变了 ∨ 档位变了"），换档时旧结果作废（退回命中子集 + 作废在途那一轮）。
- **顺手两修**（都在方案里点名）：① **分页 × 搜索的静默漏搜**——`Loaded && HasMore` 的分类也进 targets（数据不全 ⇒ 整支重查），否则第 201 条起搜不到且不报错；② `dropSearchBranches` 连 `Expanded` 一起复位（原先留下的"展开着但没有孩子"要点两下）。
- **容器退回**：新标记 `SearchOnly`（搜索顺手物化、用户没手动碰过的连接/库/schema），清空搜索或换档时与分类的命中子集一起退；用户在树上手动 toggle 过的容器撤掉这一格（`toggleSchemaNode` 里清）。`isSchemaSearchContainerNode` 只管这三类——`table` 那一层搜索不下钻，真被物化也是用户自己展开的。
- **PG 一轮连接缓存**：`metadataDBFor` 加 ctx 形参（3 个生产调用点都已有 ctx），轮次把 `map[库]*sql.DB`放进 ctx；同轮同库只登录一次、收尾（含被取代取消）统一关。**不进热池**（那份缓存只活一轮，内存红线不变）。

**闸门 9 条新 ＋ 2 条既有扩**（新文件 `schema_scope_test.go`）：纯函数 3（谓词九格含"空字段放行"与 nil／档位表按方言裁剪六格／档位折叠五格）＋ 收集与下探 2（**范围外的库一条查询都不发**：判据是加载器被问到过哪些节点，配一条"无范围时 d1 会被问"的负对照；分页不全的分类进 targets、完整加载过的不进）＋ **端到端 1**（走 `maybeStartGlobalSchemaSearch` 整条路：防抖→收集→协程→回投，只把真拨号换成计数器——`View.schemaSearchLoadOverride` 注入点，先例 `ChooseSaveFile`）＋ 界面状态 2（档位表随方言与"有没有选中"重建、换档作废旧轮并标重搜／换档之后同一查询串在窗口到点时确实再发一轮）＋ 连接缓存 1（同轮同库复用、不跨库共用、收尾关掉、无缓存时现拨现关）＋ 既有两条扩（`dropSearchBranches` 两类标记与 `Expanded`；`applySchemaSearchUpdates` 的容器标 `SearchOnly`）＋ 接线扫描扩（三处新接线＋"不许再用不带范围的老入口"）。

**变异 6 颗，逐条真跑**：M1 谓词去掉"空字段放行" ⇒ 红 2；M2 Oracle 不再裁剪第二档 ⇒ 红 1；M3 **把下探谓词写死成全放行** ⇒ 红 1（**这条只有端到端那条闸门抓得住**：直接在闸门里重组取数链路的写法对它是绿的——正是"闸门在自己家里重抄生产接线"那条老账，所以这一件特意留了注入点让闸门走生产入口）；M4 分页不全的分类不再当目标 ⇒ 红 1；M5 清空时不退容器 ⇒ 红 1；M6 一轮连接缓存不生效 ⇒ 红 1。脚本 `finally` 还原后全部闸门复跑全绿。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1037 ＋ SKIP 8 ＝ 1045**（上一批 1028＋8，净增 9 ＝ 本批新闸门函数数）、一级 293 ＋ 二级 24 ＝ 嵌套 **317**（不变）、`sql_query` `ok 149.021s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（选择器在对象树面板里，而那块面板不在离屏夹具里 ⇒ 无像素面）。

**未闭合（三条）**：① **实机**——三档各自的命中范围、选择器在窄面板与 150%/175%/200% 缩放下的排布、Oracle 的两档文案、PG 上"连接内全部库"一轮的观感（是否明显慢），见 §10.3 第 ㉜ 组；② **跨连接搜索没有了**（这是有意的收窄）：第三件落地后搜索只覆盖**当前连接**，今天那种"一个词搜遍所有资产"的宽范围随本件一并收掉——若现场反馈需要，做法是再加一档「所有连接」，但那要重新拍板（它等于恢复今天的行为）；③ **档位不落盘**（拍板 ⑦）：重启回到默认档，用户每次都要重选——如果现场嫌烦，改成"记在设置文件里"是另一笔（要连隐私口径一起看）。

### 6.22 共享配置的两道写入防护：原子改名与同机互斥（2026-09-26 追记，**代码早已落地，本节是覆盖核对而非方案**）

先记一条**取证订正，而且订正是我自己上一轮的说法**。这一节按「review 留下两个待拍：配置是非
原子写、没有单实例互斥」立项，但取证第一步就撞翻了自己的前提：
`internal/config/atomic_file.go` 与 `internal/config/shared_config.go`（含
`shared_config_windows.go` / `shared_config_other.go` / 三份测试）**在工作树里已经写完并接好线**，
时间戳分别是 09-25 05:16 与 09-25 23:01~23:04。它们既没提交（`git ls-files` 里这八份全是
untracked，被改动的 `cipher.go` / `profile.go` / `secretstore.go` / `appsettings.go` /
`cmd/studio/main.go` / `internal/ui/layout/shell.go` 也还是 M 态），**也没在本文档留下任何一节**
⇒ 「待拍」的真实状态是「已落地、未记账」。所以本节不另出方案，改为把已落地的东西核清楚：
各挡什么、盖到哪几处、拿什么证的、还剩哪几处没盖。

#### 6.22.1 两道防护挡的是两件不同的事

- **原子改名**（`atomic_file.go:19 writeAtomicFile`）挡**半份文件**。同目录
  `os.CreateTemp` → `Write` → `Sync` → `Close` → `os.Rename`，任一步失败就删掉临时文件
  （配置目录里躺几个 `.tmp` 尾巴没人会知道那是一次没保存成功）；`os.CreateTemp` 本身按 0600
  建文件，所以不再单独 Chmod。要防的场面写在文件头注释里：`os.WriteFile` 是就地截断重写，
  进程写到一半被杀掉（崩溃、断电、Windows 关机策略）后，`app_config.enc` 是一份解不开的密文、
  `app_settings.json` 是一份解析不动的偏好，而下一次启动这两条都会走到「当作没有配置」的分支
  ——用户看到的就是凭据和偏好一起没了。改名在同一卷上是原子的，读者要么看到完整的旧文件、
  要么看到完整的新文件。
- **同机互斥**（`shared_config.go` 全文）挡**丢人的改动**。四个状态文件都落在同一个
  `%APPDATA%\DBOpsStudio2026` 且都是整份覆盖：同一台机器开两份程序时，两边各自在内存里改，
  **后按保存的那个会把前一个的结果整份抹掉，而两边都报「已保存」**。原子改名只保证不留半份
  文件，**保证不了不丢人的改动**，所以这两道是叠加的、不是重复的。

#### 6.22.2 覆盖核对：四个共享落点 × 三道

| 共享文件 | 写入口 | 原子改名 | 互斥拦截 | 被拦时怎么说实话 |
|---|---|---|---|---|
| `app_settings.json`（全局偏好） | `appsettings.go:407 SaveAppSettings` | `:423` | `:408 guardSharedWrite(AppSettingsFileName)` | `global_settings.go:541` 的错误原样进 `persistSettings`（`:544-547`）的 `v.setStatus(failPrefix + err.Error())` |
| `app_config.enc`（连接凭据密文） | `profile.go:244 (*ProfileStore).Save` | `:263` | `:248` | `settings/view.go:1188-1190` `v.setStatus("保存失败: " + err.Error())` |
| 模块密钥 JSON（API 收藏那类） | `secretstore.go:12 SaveEncryptedJSON` | `:32` | `:13` | 同上，错误串带「受影响文件：name」 |
| `app_config.key`（主密钥） | `cipher.go`（密钥落盘那一步） | `:57` | `:54 guardSharedWrite(keyFileName)` | 走到调用方的保存失败分支 |

三条核对过的要点：

1. **四道全是「先 guard 再写」**，所以被拦时连临时文件都不会建，不是写一半再回滚——
   `guardSharedWrite`（`shared_config.go:104`）在 `writeAtomicFile` 之前，错误里带文件名
   （`fmt.Errorf("%w（受影响文件：%s）", ErrSharedConfigElsewhere, name)`），状态行能直接指出
   是哪一份没写进去。
2. **偏好文件多一道独有的保险**：`preserveUndecodablePrefs`（`atomic_file.go:55`，在
   `appsettings.go:420` 调用）覆盖前先确认旧文件还能按同一个 `Unmarshal` 解回 `AppSettings`，
   解不动就把它改名成 `path + ".corrupt"` 留下，而不是让这次保存静默换掉。判据与
   `LoadAppSettings` 用同一个，所以「解不回结构」与「语法就不是 JSON」两种都兜得住。凭据侧
   刻意**不**用这一招而是直接拒写（`settings/view.go:1184` 那道 `profilesErr` 闸是既有实现、
   与本节无关）：凭据没了用户修不回来，而偏好损坏多半是外部原因（磁盘满、被安全软件截断），
   程序该继续能用，但那份还能人工抢救的原件不能被静默换掉。
3. **拦的是共享写入，不是第二个实例**。`main.go:79` 在创建窗口之前 `AcquireSharedConfig()`
   试探一次，拿不到只记日志不退出（`:81-85` 写 `instance.shared_config_denied`，因为状态栏与
   保存报错都只说当前状态，日志要能回溯「第二个实例是哪一刻起来的」）；`Local` 目录选择器
   子进程在 `:70-73` 已经提前 return，它不写这批文件、也不来抢这把锁。现场确有并排开两份
   对比两套参数的用法，所以「第二实例不许启动」是被明确**否掉**的方案。

#### 6.22.3 互斥的七条设计取舍（每条都能在代码里对上）

1. **命名互斥量，不是锁文件也不是信号量**（`shared_config_windows.go:14-22`）：互斥量所有权
   绑在进程上，持有者崩溃、被任务管理器杀掉、断电，内核都会把它转成 abandoned 并交给下一个
   等到它的人；锁文件要自己判 PID 活着没有，还会在机器休眠、时钟跳变时判错；信号量的计数不随
   句柄关闭回补，第一个实例没显式 Release 就把名额永久吃掉了。
2. **`Local\` 命名空间**（同上）＝「同一次登录会话内唯一」。`Global` 需要
   `SeCreateGlobalPrivilege`，而两份程序真跑在不同会话时通常也已各有一套 `%APPDATA%`，那种
   情形本来就不共享这批文件。
3. **锁名带配置目录的 FNV-32a 哈希**（`:42-51`，`Local\DBOpsStudio2026-%08x`）：写死一个串会把
   用不同 `%APPDATA%` 跑的两份（便携版、以另一个用户身份跑）也判成同一批文件；取哈希而不是
   整条路径，是因为互斥量名字有长度上限，而域账号的 `%APPDATA%` 在文件夹重定向下能到几百字符。
4. **`WAIT_ABANDONED` 也算持有**（`shared_config.go:96 claimedFromProbe`）：那正是「上一个实例
   没了，我来接管」，把它当一次失败误判就会让活下来的那份永远存不上。
5. **未持有时每次被问都重探**（`shared_config.go:59-73`）：试探是 0 超时（`WaitForSingleObject`
   只看一眼、不等），不阻塞。首个实例退出后留下来的那个应当能自己接管，否则它此时明明是唯一
   一份却永远保存不了。状态栏那一截因此跟着自愈，不会在唯一实例上挂着一条过期警告。
6. **没试探过一律按「有权写」**（`:63-73` 的 `sharedConfigAsked` 早退，闸门钉住）：`cmd/themecheck`、
   单测、命令行工具、目录选择器子进程都不该被一句「另一个实例」拦住，而它们本来也到不了设置页。
7. **三处内核调用失败 ⇒ 放行 + 记日志**（`shared_config_windows.go:53-61 noteLockDegraded`，
   stage 分别为 `name` / `encode` / `create` / `wait`）：互斥机制自己坏掉时宁可放过一次互相覆盖，
   也不要把所有保存都拒掉——后者会让人连改个主题都改不了，而那不是本功能要解决的问题。但
   「防护已经没了」必须留痕（`sharedconfig.lock_degraded`），否则它会以「一切正常」的样子一直
   空转到有人丢配置为止。平台侧的两个状态只经 `probeSharedConfig` / `dropSharedConfig` 被碰，
   而调用方始终在 `sharedConfigMu` 下调用，所以平台文件不再自己护句柄。

#### 6.22.4 闸门清单（15 条，只分布在 `internal/config` 与 `internal/ui/layout`）

- `atomic_file_test.go` 四条：`TestWriteAtomicFileReplacesWithoutLitter`（覆盖成功且目录里
  不留 `.tmp`）、`TestWriteAtomicFileKeepsOldContentWhenReplaceFails`（改名失败时旧内容完好，
  即"半份"进不了目标路径）、`TestSaveAppSettingsPreservesUndecodableFile`（解不动的原件被改名
  留下）、`TestSaveAppSettingsLeavesDecodableFileAlone`（能解回的原件绝不被动——这一条是上一条
  的负对照，防"见文件就搬"）。
- `shared_config_test.go` 七条，夹具是 `scriptedProbe` + `t.Setenv("APPDATA")` 把落点整体挪进
  临时目录（不碰真配置目录）：`TestUnprobedProcessAllowsSharedWrites`（缺省放行**且一次都不问
  内核**，`script.calls != 0` 就 Fatal）、`TestSecondInstanceRefusesEverySharedWrite`（四个落点
  逐个拒，正是 6.22.2 那张表的四方格）、`TestRefusedSaveKeepsOwnersContent`（被拦那次没改动
  持有者已写的内容）、`TestSecondInstanceTakesOverAfterOwnerLeaves`（取舍 5 的自愈）、
  `TestOwnerDoesNotReprobeOnSave`（取舍 6 的早退）、`TestAbandonedLockCountsAsOwnership`（取舍 4）、
  `TestReleaseResetsClaim`（退出路径清零）。
  这里有一条**可复用的闸门写法**：`scriptedProbe` 用完脚本后一直重复最后一项（`:32-33` 的理由是
  「每被问一次就重探一次」是自愈的必要条件，把第 N 次也写进脚本会把闸门变成数字游戏），
  而**空脚本表示「一次都不该试探」是真断言、不是缺省**。
- `shared_config_windows_test.go` 三条打真内核对象：`TestSharedConfigLockNameTracksConfigDir`
  （换目录必须换锁名，钉住取舍 3）、`TestSharedConfigLockNameSurvivesLongPath`、
  `TestWindowsProbeTalksToTheRealKernelObject`。
- `shell_test.go:206 TestRuntimeInfoNotesSharedConfigElsewhere`：注入
  `SetSharedConfigWritable(func() bool { return false })` 后状态栏右端那一截才出现
  （`shell.go:816-826 runtimeInfoText` → `sharedConfigNote`）。判据未注入时整条提示不出现——
  让 themecheck 与单测里的 Shell 亮出「另一个实例」是凭空造信息。

#### 6.22.5 没盖到的三处（写明归属，不是遗漏清单）

1. **导出文件不是原子写**：SQL 结果导出的 xlsx 走 excelize 的 `SaveAs`（`sql_query/view.go:2645`）、
   CSV 走 `os.Create` + `csv.Writer`（`:2648-2654`）、JSON 走末尾一次 `os.WriteFile`（`:2699`）；
   两个跟踪页同形（`mssql_profiler/view.go:1128`、`oracle_profiler/view.go:897`）。它们落在
   **用户选的目录**、不是共享配置目录 ⇒ 互斥本来就不该管，但「半途失败留下截断残骸 / 静默覆盖
   同名旧文件」这个 hazard 与 #138 那次修的 SFTP 同源。**归 §6.20 第 7 项（导出：编码流式 +
   保存框）同批做**，不单开一笔——单开会出现"导出改两次"。
   〔**这一条已闭合（2026-09-29）**：SQL 结果导出三家先走通（§6.20.20／§6.20.21），剩下的两个
   跟踪页于 **§6.22.7** 改道——那颗 helper 抽成共用包 `internal/exportio`，五处落盘同调一颗，
   仓里没有第二份实现；这条待办自己写的理由（"单开会出现导出改两次"）就是它最终的落地形状。〕
2. **非 Windows 是恒放行 stub**（`shared_config_other.go:5-11`）：副本只出 Windows 产物，这一档
   只求编译得过，不在此凭空造一套跨平台文件锁。`GOOS=windows GOARCH=386` 跑的仍是 Windows 路径，
   32 位闸门只保证它编得动、不代表互斥在 386 上验过。
3. **不同 `%APPDATA%` 之间不互拦**：按目录取名（取舍 3）的直接结果，便携版与以另一用户身份跑的
   两份各写各的目录、本来就不共享这批文件，**这是设计而不是漏**。

#### 6.22.6 与发版的关系（订正第九节的口径）

现有产物 `bin/*.exe` 停在 `1.15.3+ui`、建于 2026-09-25 03:44，而上面两批文件的时间戳
（05:16 / 23:01）都晚于它 ⇒ **`1.16.0+ui` 必然带上这两道防护**。此前口头说过「这一版只带
§6.15–§6.17」，那句写漏了，第九节按「§6.15 / §6.16 / §6.17 / §6.22 四批」记账。
把已经在树里、且 15 条闸门全绿的东西改回工作树再单独发一版不是选项（`git checkout --` 会
连带丢掉别人的未提交改动），所以这一版的口径改成"如实列出带了什么"。

#### 6.22.7 §6.22.5 ① 的最后一半：两个跟踪页也走同一颗原子落盘（2026-09-29，落地记录，**未发版、未 commit**）

用户口径「需要我拍板的部分按你的推荐来，直接开发」⇒ §6.22.5 那一节的三处按建议档处理：
**② 非 Windows 恒放行 stub 与 ③ 不同 `%APPDATA%` 之间不互拦照原样挂着**（前者"副本只出 Windows 产物、
这一档只求编译得过"，后者"是设计而不是漏"），本批只做 **①剩下的那半**——两个跟踪页的导出仍是就地
`os.Create`。这一格同时是 §6.20.20 未闭合 ③、§6.20.21 未闭合 ③ 反复点名那一条，到此闭。

**为什么必须"抽"而不能"抄"**：§6.22.5 ① 原文自带一条约束——「归 §6.20 第 7 项**同批做，不单开一笔
——单开会出现"导出改两次"**」。把它读成"再写一颗 helper 给这两页用"就正好违反它自己写的理由；
唯一合约束的形状是把 §6.20.21 那颗长在 `sql_query` 包内的 helper **抽成共用包**，五处落盘同调一颗。
动手前取到的两条事实支撑这一刀切得动：
① 两页的六个导出函数（`mssql_profiler/export.go:14`／`:21`／`:43`、`oracle_profiler/export.go:14`／`:16`／`:33`）
首参**早就是 `io.Writer`** ⇒ 递一只 sink 进去，一个导出函数都不用改；
② 就地开目标文件那一行长在 **`view.go`** 而不是 `export.go`（§6.20.21 未闭合 ③ 那句写错了文件名，已在彼处订正）。

**落地（代码形状）**：
- 新包 `internal/exportio`（`exportio.go` 136 行）：`WriteAtomic(ctx, path, write)` 在 `:44`，
  `Sink` 在 `:99`（`Write` 每一笔先问 ctx `:105`，`Name` 在 `:112`），`TempPattern = ".dbops-export-*.tmp"` 在 `:116`，
  `probeTarget` 在 `:124`（`os.ErrNotExist` 放行；否则用**不带 `O_TRUNC`** 的 `O_WRONLY` 开一次就关）。
  行为与 §6.20.21 那一批逐字相同——**搬家不是重写**，所以搬过去的五条闸门不许改判据。
- 五处调用点：`sql_query/view.go:3807`（XLSX，闭包交出 `writeWorkbookTo(f, w)`）／`:3824`（CSV）／`:3874`（XLS）、
  `mssql_profiler/view.go:1144`、`oracle_profiler/view.go:906`。
- 两页的接缝：`export` 的首参换成 `ctx`（`mssql_profiler/view.go:1130`、`oracle_profiler/view.go:899`），
  菜单调用点传 `context.Background()`（`mssql_profiler/view.go:280`、`oracle_profiler/view.go:251`）。
  **没有为这两页造取消入口**：它们的导出是同步的、界面不转圈，把 ctx 做成参数的唯一目的是让闸门能走
  真生产路验"失败碰不到目标位"——掐 ctx 就是"写出交回错"那一路的形状（磁盘满、共享盘掉线在 helper 眼里同形）。
  生产侧永远传 Background，这一格借的是原子落盘，不是"取消功能做到两页了"。
- **`Sync`／`Close`／`Rename` 三步的顺序是硬的、不是风格**，两条都由本批变异实测回来并写进了源码注释：
  `Close` 之后再 `Sync` 交回 `file already closed`（成功侧整片废）；句柄还开着就 `Rename`，Windows 报
  「被另一进程使用」。失败侧同理——先关句柄再 `Remove`，否则残骸删不掉、永久留在用户选的目录里。

**闸门的搬家与新增**（"闸门归实现的家"）：

| # | 闸门 | 家 | 判据 |
|---|---|---|---|
| G1 | `TestWriteAtomicReplacesOnlyOnSuccess` | `exportio/write_atomic_test.go:43` | 从 `sql_query` 搬来，判据一字未改（闭包报错时目标的存在性与内容都不动；成功时就是闭包写的那些；两种收尾目录都只剩目标一份） |
| G2 | `TestWriteAtomicKeepsTempOnSameVolume` | `:106` | 同上搬来（闭包里读 `w.Name()`，其目录必须等于目标目录） |
| G10 | `TestSinkRefusesWritesAfterCancel` | `:133` | 同上搬来（三条分工：掐之前那笔真落下去／掐之后交回 `ctx.Err()` 本体且 `n==0`／下层文件一个字不涨） |
| G11 | `TestCancelBetweenWriteAndSyncStillBlocksRename` | `:177` | 同上搬来，**函数名也原样** |
| G14 | `TestWriteAtomicProbesTargetBeforeWriting` | `:221` | 同上搬来（只读目标：动手之前就失败、闭包一次都没被调） |
| P1 | `TestMSSQLProfilerExportLeavesNoPartialFile` | `mssql_profiler/export_landing_test.go:94` | **新**。三格式各两档：不掐必须**真的落一份且后缀对**（正对照），掐了必须报「导出失败:」、一份都不新增、已有那些份**逐字节不动** |
| P1 | `TestOracleProfilerExportLeavesNoPartialFile` | `oracle_profiler/export_landing_test.go:92` | **新**。同形，事件走这页自己的字段（SID／Serial／SQLID／Username） |
| P2 | `TestMSSQLProfilerExportLandsThroughExportio` | `mssql_profiler/export_landing_test.go:149` | **新**接线：`exportio.WriteAtomic(ctx, path, func(w *exportio.Sink) error {` 计数必须为 1，且 `view.go` 里不许再出现 `os.Create(`／`os.OpenFile(` |
| P2 | `TestOracleProfilerExportLandsThroughExportio` | `oracle_profiler/export_landing_test.go:147` | **新**接线，同形 |

三条设计决定写在这里，免得后人当成随手写的：
① **判据落在目录而不是状态栏文案**——把这一页改回就地 `os.Create` 时状态栏照样报「导出失败」，
但目标位会留下一份与成功那一份**长得一模一样**的残骸，那才是本批要防的事；
② **正对照不可省**——只有"目录空"那半边的话，"这一页压根不写文件"这种改动也算过
（仓里第 24 条坏证据形状的同类）；
③ **"旧的那一份一字不动"这一格这两页不假装能验**——文件名是秒级时间戳，两档撞在同一秒才谈得上覆盖，
测试控制不了文件名 ⇒ 那一格由 helper 家的 G1 钉死（它拿得到 `path` 参数），这两页只报实测到的份数。
另外 P1 顺带**订正**了 §6.20.21 未闭合 ③ 的措辞：那两页的导出**本来就有**过滤后的事件与三格式，
缺的只是落盘形状，不是功能。

**落地时抓到的一条闸门卫生缺陷（不是产品缺陷）**：`redirectAppData` 用的是**跨次运行复用的固定目录**
（它上面写了为什么不能用 `t.TempDir`），而它的 cleanup 只按 `trace-*` 认文件——`.dbops-export-*.tmp`
一旦留下就永远躺在那儿，把下一趟"取消前有几份"的基线搅浑。变异 A7 第一次实跑就是这样红的
（P1 的份数从 3 掉到 2，红的是别人的残骸）。修法：两家各加 `sweepExportTemps`（`:61`／`:59`），
进来扫一次、`t.Cleanup` 再扫一次。**同族第二次踩坑记在下面「取证卫生」那条**（孤儿进程并发跑同一目录）。

**消费者侧随接线一起改的三处**（§6.20 记过的教训：字面量被重构搬家、闸门查的是空气 ⇒ 连"查哪个文件、
查哪一串"一起改）：`sql_query/export_landing_cancel_test.go:171` 的 G13 扫描串、
`execution_feedback_test.go`、`export_stream_test.go` 里随签名与调用点变的断言。

**变异 campaign（14 颗，逐条真跑）**：脚本 `.tmp-mutation-exportio.js`（`execFileSync`、不过 cmd.exe、
锚点命中数不对当场中止、`proveHarness` 先自证这三家包的 `-run` 跑法点得到自己的名字、
每颗 finally 还原并逐字节比对、跑完即删）。被改的四个文件：`exportio.go`／`sql_query/view.go`／
`mssql_profiler/view.go`／`oracle_profiler/view.go`。跑法两路：CMD_A（`exportio` ＋两家跟踪页全包）、
CMD_B（`sql_query -run "Export|Cancel|WriteOut|StopButton|Landing"`）。下表"实得"用文档里的闸门号
（脚本内部把 §6.20.20 的 G3／G5／G9 记作 Q3／Q5／Q9，此处一律换回文档名）。

| # | 变异 | 期待红 | 实得 | 判 |
|---|---|---|---|---|
| A1 | 成功侧 `Sync`／`Close` 换序（先关再 Sync） | G1、G2、P1M、P1O、G3、G12 | 17 条 | 如期红；另带的 11 条全是走到落盘的既有导出闸门（成功侧坏就该一起红），不另计 |
| A2 | 撤掉 helper 排在 `Sync` 之前那道尾检查 | G11 | G11 | 如期红 |
| A3 | 撤掉 `Sink.Write` 里那道 ctx 检查 | G10、G12 | 同两条 | 如期红 |
| A4 | 临时件改建到 `os.TempDir()`（跨卷那一路） | G2 | G2 | 如期红 |
| A5 | 撤掉早探的调用 | G14 | G14 | 如期红 |
| A6 | 早探带 `O_TRUNC`（把"探一下"变成"删一遍"） | G1、G11、P1M、P1O | 同四条 | 如期红。**G14 打不住是设计如此**：它的目标只读，带 `O_TRUNC` 的开法先失败在权限上 |
| A7 | helper 整体退回就地写（原子性撤光） | G1、G2、G11、P1M、P1O | 同五条 | 如期红；**G12／G3 打不住并记为边界**：就地写那版的失败侧 `Remove` 删的正是目标本身，"目录里空"照样满足 ⇒ 原子性这一格归 G1／G2／P1 |
| A8 | MSSQL 页不再把 ctx 递给 helper | P1M、P2M | 同两条 | 如期红 |
| A9 | Oracle 页不再把 ctx 递给 helper | P1O、P2O | 同两条 | 如期红 |
| A8b | MSSQL 页整块退回改动前那版就地写 | P1M、P2M | 同两条 | 如期红——本批那一刀**真的落在这页上**：少了 P1／P2 这两颗，"改回就地写"在 helper 家与 `sql_query` 家都看不见 |
| A9b | Oracle 页整块退回改动前那版就地写 | P1O、P2O | 同两条 | 如期红，同上 |
| A10 | SQL 三家之一不再递 ctx（只改第一处） | G13 | G13 | 如期红 |
| A11 | 失败侧先 `Remove` 再 `Close` | G1、G11、P1M、P1O、G3、G9、G12 | 同七条 | 如期红；**G5 打不住已单独复现**（改坏后单跑 G5 仍 PASS，红输出与绿输出各存一份）：`exportResultXLSX` 在 helper 之前就早退（`view.go:3770`／`:3793`），临时件压根没建 |
| A12 | 改名排在 `Close` 之前 | G1、G2、P1M、P1O、G3、G12 | 17 条 | **预告被实测推翻**：这一颗落笔时的口径是"只伤掉电持久性、预期打不住"，实测是 Windows **拒绝改名句柄还开着的文件**（原文「被另一进程使用」），成功侧当场全废 ⇒ 期待档改写、并把这条事实写进 `exportio.go` 的顺序注释里 |

14 颗**没有一颗"不编译"**：两颗初版会撞 `imported and not used`（A4／A7 不再需要 `path/filepath`），
补了第二对锚点把导入改成 `_ "path/filepath"` 之后才编得过——**不编译的那一颗不能当证伪**（仓里第 3 条坏证据）。

**取证卫生（本轮踩到的第二次）**：整批 14 颗一次跑不完 10 分钟的命令上限，跑到 A10 时被截杀 ⇒
① 变异体**留在** `sql_query/view.go:3807` 没还原（`finally` 没机会跑），② 那一路的 `go test` 成了孤儿进程。
症状：手工还原那一行后，`oracle` 的 P1 报"份数 = 1（原有 1）"、`sql_query` 子集报 mysql `wsarecv` 连接被断——
**孤儿那一趟与验证那一趟并发跑进了同一个固定 APPDATA 目录、又在同一秒**（份数判据与端口都撞）。
`tasklist` 确认孤儿退出后重跑：P1／P2／CMD_B 立刻全绿。两条口径记下来：
被截杀的 campaign **必须逐条重跑那几颗**而不是信"跑到哪儿算到哪儿"（本表 A8b～A12 是重跑的），
而固定目录型夹具在**同一台机器上不许并发跑同一个包**——不是闸门的错，但红起来长得像闸门的错。

**§8.3 实跑（2026-09-29，Go 1.20.14，`GOTOOLCHAIN=local`，退出码逐条直取、没接管道）**：
`gofmt -l internal cmd` 无输出；`GOOS=windows GOARCH=amd64`＋`GOARCH=386`（`CGO_ENABLED=0`）
`go vet ./internal/... ./cmd/...` 两条退出码 0；`go test ./internal/... ./cmd/... -count=1 -v` **退出码 0**
（**16 个 `ok` 包＝internal 15 ＋ `cmd/studio`**——比上一批多一颗，就是本批新增的 `internal/exportio`；
无测试文件的仍是 6 个包）；全仓 top-level（`-v` 实点）**1107 PASS＋8 SKIP＝1115**（上一档 1103＋8＝1111，
**净增 4＝两家各两条**：P1／P2；搬进 `exportio` 的那五条**净零**——它们在 `sql_query` 家是一级闸门，
在 `exportio` 家仍是一级闸门）、一级 318＋二级 24＝嵌套 **342**（与上一批同＝不变）；
SKIP 名单仍是 7 条 `TestLive*` ＋ `cmd/studio/TestNativeWindowTransitions`＝8；
`sql_query ok 87.997s`／`oracle_profiler 6.989s`／`mssql_profiler 6.746s`／`exportio 0.088s`／
`ssh_terminal 46.928s`／`settings 20.094s`／`ui/components 16.312s`；
`go run ./cmd/themecheck` 退出码 0，**116 项 PASS / 0 FAIL / 22 图**（图张数按本次运行时间窗内新写入 temp
的 png 实数，22 张的 mtime 全在同一分钟）。

**像素面计数不动的因果（写在这里而不是留白）**：本批没有新增任何排版——两颗 helper 与 sink 都在非 UI 包，
两页的导出菜单、状态栏、按钮全是既有控件与既有 token；唯一"界面可见"的变化是**失败时状态栏那句错误原文
的形态**（原来可能是"写出成功但目标已是半份"，现在报 `导出失败: rename …`），而那是文案内容不是几何。
⇒ themecheck 116／22 是**重跑实测**得到的，不是照抄上一批。

**未闭合（提前写明）**：① `os.Rename` 那一句本身仍停不下来（沿用 §6.20.21 未闭合 ①，全链路最后一格）；
② **两个跟踪页没有取消入口、也没有逐行进度**——本批给的只是 ctx 这根接缝，界面上仍是同步导出、不转圈；
要不要给这两页做进度与取消，是产品口径不是本批的漏（#7 那一格从一开始就只覆盖 SQL 结果导出）；
③ §6.22.5 ②（非 Windows 恒放行 stub）与 ③（不同 `%APPDATA%` 之间不互拦）**按原口径继续挂着**，
前者"只求编译得过"、后者"是设计而不是漏"；
④ 进程被强杀留下 `.dbops-*` 残骸不做启动清理（沿用 §6.22.1／§6.20.21 ④，同一取舍）；
⑤ **两页的 P1 只在"撞得上"时才验到覆盖旧文件那一格**（文件名秒级时间戳，测试控制不了路径），
"目标已有内容 ⇒ 一字不动"这一格由 helper 家的 G1 钉死——这条边界写进测试注释，别读成"两页也验了覆盖"。

**版本号未动**（`internal/version/version.go` 实读仍 **`1.22.0+ui`**——本批不出产物；下一档交付才是
**`1.23.0+ui`**），**未 commit**。`go.mod`、vendored `gioui`、两个 `export.go` 的六个导出函数零改动。

---

### 6.23 同名资产与只靠时间戳的 ID（2026-09-27，#137 review 批次，**代码已进副本，随 `1.18.0+ui` 出产物**）

这一批是「review 整个项目」直接抓出来的两条，加上落地时被自己的守卫逼出来的第三条。
三条同族：**屏幕上读得懂，数据层面对不上**——列表里两行都叫「HIS 主库」、两条资产共用一个 ID，
界面一个字都不会提示，而点下去改的是哪一条、删的是哪一条，全凭巧合。

#### 6.23.1 缺陷形状与成因（取证在写代码之前）

1. **同名资产让页签说不清连的是哪台服务器**。消费方绑的是**名字**不是 ID：SQL 查询页签的
   `page.Connection`、API 页签的 `page.EnvName` 存字符串，回查一律取**首个**匹配
   （`sql_query/view.go:742-743` 的 `profileByName`、`:1448` 对象树、`:3111` 的 `syncProfiles`
   用 `reals[i] = p.Name` 按下标解析）。两条同名 ⇒ 页签标题说的那台与 SQL 实际发去的那台
   可以不是同一条，而这在医疗现场是"改对了别人的库"级别的事。设置页侧同样按 ID 找首个匹配
   （`saveSelected` 的 `view.go:1639`、`performDelete:1600-1613`），所以名字撞了还能靠 ID 分开——
   问题是界面上没有任何一处能把两条同名的读成两条。
2. **ID 只靠时间戳**。原写法是 `prof_<UnixNano>` 与 `api_<UnixNano>`。本机实测**连续三次
   `time.Now().UnixNano()` 返回同一个数**（观察到的值 `prof_1790480597830632900`）——
   Windows 的时钟粒度粗于一次「点新建」的耗时。两条同 ID 时，上面那两个"按 ID 找首个匹配"
   落到同一条身上：改一条落到另一条身上，删一条会把那两条一起带走。仓库里同族问题修过一次，
   这次是同一个形状的**第二、第三处**（`sql_query/view.go:2591-2598` 用
   `pageIDSeq atomic.Uint64` 拼成 `page_<nano>_<seq>`，本批照这一先例而不是另发明一套）。
3. **历史文件里躺着没有 ID 的条目**（落地第 2 条时才发现自家守卫会踩到）。`store.Load()` 不跑
   `Validate`，手改过或旧版本写的 `app_config.enc` 里可以出现空 ID ⇒ 两条空 ID 之间"按 ID 定位"
   分不开。`performDelete` 早就认了这一档（`view.go:1601-1605` 直接拒绝），但保存回写不认：
   它会改掉**第一条**空 ID。

#### 6.23.2 分组口径：为什么数据库四型算一组

判据不是"名字全局唯一"那么粗，也不是"同型才算"那么细，而是**照消费方自己取表的形状取并集**：

| 组 | 成员 | 依据（本轮实读） |
|---|---|---|
| 数据库四型算**一组** | MSSQL / MySQL / PostgreSQL / Oracle | SQL 查询按 `config.ProfilesByTypes(config.DatabaseProfileTypes...)` 建候选并回查（`sql_query/view.go:743`、`:3111`）⇒ 四型共用**同一张**表 |
| SSH 单独一组 | SSH | `ssh_terminal/view.go:652` 走 `ProfilesByType` 单型取表 |
| API 单独一组 | API | `api_client/view.go:354` 同上 |
| 跨组**允许**同名 | 「HIS」做数据库别名 + 「HIS」做 SSH 主机名 | 两者永远进不到同一张候选表，构不成歧义 |

取并集就是取**最严**那一档：它比两个跟踪页（各自单型）的要求更严，代价见 §10.3 那条待拍。
另有一条让这句告警**可在同一列表里核对**：界面上「数据库」这一页列出的也正是这一组
（`filtered()` 同判据），所以报出来的「已有同名资产」用户一定看得见那条撞名的行。

#### 6.23.3 生产代码改了哪几处

| 位置 | 改动 |
|---|---|
| `settings/view.go:1544-1557` | 新函数 `sameProfileNameGroup`：注释里逐条列了上面那张表的 path:line |
| `settings/view.go:1559-1573` | 新函数 `profileNameConflict`：同名 + 同组 + **不是自己**（自重排除那条 `q.ID == p.ID` 是承重的，见 6.23.5 的 M4） |
| `settings/view.go:1632-1638` | `saveSelected` 的拒绝分支：**不改内存也不落盘**，`persist` 写的是整张列表，放过这一次等于把歧义存进文件。文案开头是「保存失败: 」——那一头是接上 `layoutStatus:888` 按关键字挑墨色的规则，见 6.23.4 第二条 |
| `settings/view.go:1511-1519` | 新 `profileIDSeq atomic.Uint64` + `newProfileID()` ⇒ `prof_<nano>_<seq>` |
| `settings/view.go:1522`、`:1723` | 两个调用点（`newProfile` 与 `collectForm` 的 ID 兜底）改走 `newProfileID()` |
| `settings/view.go:1575-1583` | 新函数 `freeProfileName`，三个入口 `:1527`、`:1530`、`:1533` 用它 ⇒ 连点「新建」得到「新建数据库连接 2」而不是两条同名 |
| `settings/view.go:1178-1185` | `initStore` 给空 ID 回填一次性 ID（**只写内存**，下一次 `persist` 才进文件，口径与 §6.22「不静默改写用户文件」一致） |
| `api_client/view.go:281-290` | 新 `apiTabIDSeq` + `api_<nano>_<seq>`；页签本身按 ID 匹配（`closeTab:309`、`switchTab:336`、`tabChips[page.ID]`），所以撞 ID 的后果与设置页同形 |

#### 6.23.4 闸门：净增 12 条（三个新文件）

- `settings/profile_name_conflict_test.go`（7 条 + 3 个 helper `gateProfiles`/`diskProfiles`/`seededView`，
  外加 `readEncFile` 把密文原字节读回来）：
  `TestSaveRejectsDuplicateProfileName`（含"拒绝不许把用户刚打的别名清空"）、
  `TestSaveRejectsDuplicateAcrossDatabaseEngines`（MSSQL 与 PG 撞名，钉的正是 6.23.2 那张表的并集档）、
  `TestSameGroupNameMatchesConsumerLookups`（对 `config.AllProfileTypes` + `"sqlfire"` + `""` 全对偶穷举，
  期望值**从 `config.DatabaseProfileTypes` 现算**而不是抄一张硬编码表，并断对称性与前提非空）、
  `TestSSHAndAPICanShareAName`（**反面**：钉住"不是全局唯一"）、
  `TestNewProfilePlaceholderStaysUnique`、`TestSaveStillAcceptsEditingUnrelatedField`（同区**正对照**）、
  `TestLegacyDuplicateUnblocksAfterRename`（既有脏数据改名后能保存）。
  **落盘判定走真文件**：`diskProfiles` 把 `app_config.enc` 读回来**解密**再逐条比，
  所以"拒绝一切"与"悄悄落盘"两种写反的实现都过不去——字节级（`readEncFile`）与内容级
  （`diskProfiles`）两道都要过才算"什么都没写"。
- **写这一节的记录时对回渲染层，抓出自家新代码的一条不一致**（顺手改掉并补了断言）：
  `layoutStatus`（`settings/view.go:887-892`）是按状态串里的**关键字**挑墨色的——含「失败／错误／不可用」
  走 `ColorError`，含「成功／已加密」走 `ColorSuccess`，其余走中性蓝。我最初那句拒绝
  （「已有同名资产「X」，请改名后再保存」）一个字都没命中，于是**一条拒绝画成中性蓝、
  而同一个函数里上面两行的表单校验失败（`"保存失败: " + err.Error()`）画成红**，两条并排一红一蓝。
  改法是让拒绝复用既有前缀 ⇒ `保存失败: 已有同名资产「%s」，请改名后再保存`，
  **不新增机制**（不给 `setStatus` 开一个"这是错误"的形参、也不引入一个新的关键字表）。
  补的那条断言钉的是**串**（`HasPrefix(v.status, "保存失败")`）而不是颜色：闸门量得到串、
  量不到屏幕上的墨色，颜色那一半仍归 §10.3。
- `settings/profile_identity_test.go`（3 条）：`TestProfileIDsStayUniqueWithinATick`（8 次 `newProfile()`
  的 ID 与名字两两不同，并把观察到的那个粗时钟值记在注释里）、
  `TestLoadBackfillsMissingProfileID`（夹具：一条有 ID + 两条空 ID 写进真文件，回填后按位置改第二条，
  要求**不追加、不覆盖第 0 条**，删除只带走一条）、`TestBackfilledIDsRoundTripThroughStore`
  （回填出来的 ID 必须**穿过 persist 再读回来还是同一个**，否则"内存里补过"等于没补）。
- `api_client/tab_identity_test.go`（2 条）：`TestAddTabIDsStayUniqueWithinATick`（9 个页签 +
  `len(v.tabChips)` 这个后果断言）、`TestCloseTabRemovesExactlyTheChosenPage`（关中间那一页，
  活下来的页签、各自的 `URL.Text()`、胶囊、`v.active` 四项一起对）。

计数：`settings` 71→**81**、`api_client` 12→**14**、全仓 top-level（PASS+SKIP）863→**875**
（868 PASS + 7 SKIP）、嵌套子用例 137、FAIL 0、15 个包 ok；`cmd/themecheck` **116 项全 PASS／0 FAIL、22 张图，
本批净增 0 项／0 图**——一个控件都没加，屏幕上多的只有被拒绝时状态栏那一句，而设置页那一族在
themecheck 的离屏夹具里根本不带已保存资产，那句话排不到屏上。`gofmt -l internal cmd` 无输出，
`go vet` windows/amd64 与 windows/386 各 exit 0。

#### 6.23.5 变异 10 处，全部红、全部能编译、无一处 PATTERN-MISS

| 变异 | 撤掉的东西 | 红字数 | 红在哪 |
|---|---|---|---|
| M1 | `saveSelected` 整段守卫删掉 | 3 | 两条重名闸门 + 改名解锁那条 |
| M2 | 分组改成 `a == b`（同型才算） | 2 | 跨引擎那条 + 全对偶穷举 |
| M3 | 分组改成恒 `true`（全局唯一） | 2 | SSH/API 可同名那条 + 全对偶穷举 |
| M4 | 自重排除 `q.ID == p.ID` 摘掉 | 3 | 见下 |
| M5 | `prof` ID 退回只带时间戳 | 3 | 三条 ID 闸门 |
| M6 | `initStore` 的回填删掉 | 2 | 回填与往返两条 |
| M7 | `freeProfileName` 直接返回 `base` | 2 | 占位名与 ID 唯一两条 |
| M8 | 拒绝文案去掉「保存失败: 」前缀（内容一字不改） | 1 | 只有 `TestSaveRejectsDuplicateProfileName` |
| M9 | `api` ID 退回只带时间戳 | 2 | 两条页签 ID 闸门 |
| M10 | 拒绝文案换成一句光秃秃的「保存失败」 | 3 | 三条断言里"要点名冲突对象/要说改名"那半句 |

**M4 是这一批最值得记的一条**：摘掉自重排除后，"保存"这个动作变成了拒绝一切保存，
而**唯一发现这件事的是那条正对照**（`TestSaveStillAcceptsEditingUnrelatedField`：只改端口必须落盘）。
M2/M3 一红一绿正好把 6.23.2 那张表的两侧都钉住了——只做"拒绝重名"的闸门会同时放过"太宽"和"太严"，
是并集那条判据的反面穷举把它们分开的。M8 与 M10 是**一对**：M10 红 3 条钉的是"要说清是哪一条"，
M8 只红 1 条、红在新加的那句 `HasPrefix(status, "保存失败")` 上，也就是**上一条 6.23.4 里那条
按关键字上色的耦合，只有这一处能证伪**——把它叙述成"文案有护栏"是过头的，它是"拒绝必须走报错档"
这一条的护栏，屏幕上到底几号字色仍归 §10.3。

跑完逐文件核还原：`sha256sum -c` 对 `internal/modules/settings/view.go`
（`315c8fc1…a51ef1d8`）与 `internal/modules/api_client/view.go`
（`d868bc9e…8f8e1fb4`）双双 OK，再跑一遍 `gofmt -l` 无输出。变异脚本本身也记一笔教训：
**第一版驱动在应用 M1 之后、还原之前崩了**（`UnicodeDecodeError: 'gbk'`——Windows 上 `open()`
不指定编码），当场靠 grep 守卫文本发现树是脏的、从备份还原；第二版改成显式 `encoding="utf-8"`
并把还原放进 `try/finally`，"改坏→跑→还原"这类脚本必须无条件还原。
**同一批还记反了一次**：改完文案再跑 `sha256sum -c` 报了 FAILED，我第一反应是"文件被写坏了"、
从备份整份覆盖回去——**那次报警其实是我自己刚做的那次合法编辑**（哈希基线取在编辑之前），
覆盖等于把改动抹了、只能重做一遍。教训与 §6.20.10「变异必须落在真会走到的位置」同族：
**哈希/计数类告警也要先归因**，基线取在哪个时刻没记清就别拿它当"被破坏"的证据。

#### 6.23.6 覆盖面边界（闸门给不了结论的，写明而不是留给读者推断）

1. **ID 换了格式，但没有任何消费方解析它**：本轮实 grep 全仓，`"prof_` 与 `"api_` 只出现在
   两个**生产者**（`settings/view.go:1518`、`api_client/view.go:290`），零个 `HasPrefix` /
   `TrimPrefix` / 按 `_` 切分的读取点；测试里出现的 `prof_keep`、`prof_a` 是夹具字面量而不是形状断言。
   ⇒ 格式变更对既有文件与所有消费方**惰性**，老 ID 不会被重写，两种格式共存而定位只比字符串相等。
2. **`runQuery` 式的"接线有没有生效"这里不存在**：三条守卫都在同步的界面动作里，输入输出同帧可见，
   不需要假服务端。反过来，**屏幕上那句话读起来对不对**闸门判不了（见 §10.3）。
3. **`_seq` 只保证同进程内单调**：跨进程重启靠的是时间戳必然前进（一次重启远粗于时钟粒度），
   `TestProfileIDsStayUniqueWithinATick` 钉的**只有**进程内那一档，不外推。
4. **回填只写内存**：文件里那两条空 ID 要等用户下一次真保存才被带走；这是选择而不是漏，
   理由同 §6.22 的"不静默改写用户文件"。

#### 6.23.7 与发版、基线的关系

- **版本号不动**：`internal/version/version.go` 停在已出过产物的 `1.17.0+ui`，下一档交付才是
  `1.18.0+ui`（改号与第九节回填同笔，见 §8.4）。**本轮没跑 `build.sh`、没动产物。**
- **基线同源、本批未动**：`db_ops_studio` 里 `sameProfileNameGroup` / `profileNameConflict` /
  `freeProfileName` / `newProfileID` / `apiTabIDSeq` 五个词零命中（本轮实 grep，0 个文件），
  而它的 `settings/view.go:1045`、`:1186` 与 `api_client/view.go:254` **至今仍是只带时间戳的 ID**
  ⇒ 缺陷同源、基线未修。回补要连设置页与 API 页两个文件一起搬，**回补需另行授权**。
- 同一批 review 里另三条已核过**不是**活缺陷或需另行铺垫，记在 #137 的账上而不混进本节：
  `normalizeResultSet` 的切片 `cap == len` ⇒ 每次 `append` 必重分配，不是别名 hazard；
  `sql_query` 那四个 `OnOpen` 互斥钩子不承重（要拆得先有 seeded-profile 夹具）；`executor.go` 的
  `QueryTab` 一族死代码另立 #163（**同日已落地，见 §6.24**——四条 review 项里这一条当天就闭合了）。

### 6.24 撤除 `executor.go` 的 `QueryTab` 死代码（2026-09-27，#137 review 批次 #163，**代码已进副本，随 `1.18.0+ui` 出产物**）

一句话：把 §6.20 表下那条「顺带查实」警告了三轮的零调用者类型从树里拿掉，顺带**证伪了派给它的两条旧账**——
其中一条如果不证伪，这一笔就会把两个生产调用者正在用的函数当成测试替身删掉。

#### 6.24.1 删了什么

| 位置（删除前） | 内容 | 为什么可以删 |
| --- | --- | --- |
| `sql_query/executor.go:39-94` | `QueryTab` 类型（`mu` / `db` / `conn` / `cancel` / `Title` / `SQL` / `Result`）、`NewQueryTab`、`Open`、`Execute` | 全仓零调用者：删除前 `QueryTab` 在 `internal/` 一共 13 行命中（`executor.go` 9 行就是这里，`view.go` 4 行），**其余文件 0 行**。`view.go` 那 4 行里三行是 `QueryTab *components.Chip` 这个同名**字段**（`:165` 声明、`:415` 构造、`:451` 读），Go 里字段名与类型名不冲突 ⇒ **同名巧合**，删类型不影响那一格 |
| `sql_query/executor.go:268-289` | `(*QueryTab).Cancel`、`(*QueryTab).Close` | 同上；`cancel context.CancelFunc` 只被这两个方法读写 |
| `sql_query/view.go:298` | `View` 的 `tab *QueryTab` 字段 | 全包 `grep -n '\btab\b'` 只有这一行是代码（其余三处是注释与测试里的英文单词），**从未被赋值也从未被读**；没有任何组合字面量按位置初始化 `View`，所以删字段不移动别的字段 |
| `sql_query/executor.go:4,7` | `context`、`sync` 两个 import | 机械可证的收口：删完类型后 `go build ./...` 直接报 `"sync" imported and not used`，这是本轮唯一一处"编译器替我数调用者"的地方 |

`executor.go` 301 行 → 218 行。剩下的八个函数（`readSQLResult` `:43`、`readSQLResults` `:54`、
`makeResultSetColumns` `:123`、`appendCurrentRow` `:142`、`appendRemainingRows` `:159`、`maxInt` `:174`、
`normalizeResultSet` `:183`、`sqlValueString` `:209`）全部有活的生产调用者，一个未动。

#### 6.24.2 本轮证伪的两条旧账（这一小节是本节的主要价值）

任务口径写的是「`readSQLResult` 在 `QueryTab` 死后**只剩 `executor_test.go` 四处测试在用**」，
出处是 §6.3 表下那条 09-24 订正注的括号「删它要连 `executor_test.go` 一起动」。两条都实测为假：

1. **`executor_test.go` 从头到尾没有引用过 `QueryTab`**（本轮 grep：零命中）。里面四个测试
   （`TestReadSQLResultSkipsColumnlessResultSet:17`、`…SkipsEmptyTabularResultSet:38`、
   `…ReturnsLastEmptyTabularResultSet:59`、`…StopsReadingAtRowLimit:76`）测的是 `readSQLResult`，
   和 `QueryTab` 无关 ⇒ 「删 `QueryTab` 要连测试一起动」是**推断**，不是取证。
2. **`readSQLResult` 至今有两个生产调用者**：`exec_procedure.go:828`（MySQL `CALL` 的第一份结果集）
   与 `:846`（回读 `@_out_…` 会话变量的那条 `SELECT`）。所以它**不是**「只为测试活着」的函数，
   #105 那条先例（不留只为测试活着的生产函数，把闸门改走动作路径）在这里**前提不成立**。

⇒ 结论是**不做**原计划的迁移：`readSQLResult` 与那四个闸门原样保留，没有改写成 `readSQLResults` 取首元素。
按 [[先取证再改业务逻辑]] 的口径，如果一个删除动作的理由被证伪，正确的产物是"少删"而不是"照单删完再补理由"。
顺带一提，`readSQLResult` 取 `results[0]` 对 MySQL `CALL` 是对的：`readSQLResults` 只在全程零结果时
才回退到那份空表（`:113` 起那段 `emptyResult` 兜底），带行的结果集一律排在前面，所以首元素就是 `CALL` 自己那份。

#### 6.24.3 删死代码的"闸门"是什么（以及为什么没有负对照）

死代码没有行为，因此**没有**可打的变异，也不该为了凑数给它编一道断言。可核对的证据只有三条，本轮全部真跑：

- **编译**：`go build ./...` 退出 0（在"零调用者"这件事上编译器就是裁判）；`go vet ./...` 与
  `GOARCH=386 go vet ./...` 各退出 0；`gofmt -l internal/` 空。
- **grep**：`QueryTab` 在 `internal/ cmd/` 只剩 §6.24.1 列的那三处 Chip 同名字段命中。
- **计数不动**（口径：`grep -c '^--- PASS'` 的 top-level 数，不含嵌套）：
  `sql_query` 包 **291 PASS / 6 SKIP / 0 FAIL**（嵌套 95），全仓 **868 PASS + 7 SKIP / 0 FAIL**
  （嵌套 137，15 个 `ok` 包，`go test ./... -count=1 -v` 退出 0），与 #162 收尾那一笔**逐字相同**；
  `go run ./cmd/themecheck` 仍是 **116 项 PASS / 0 FAIL**（本轮跑了，因为口径要求"界面改动必跑"，
  而这一笔只删类型与字段，不产生任何绘制差异 ⇒ 数字不动是预期而不是巧合）。
  **为什么恰好不动**：被删的六个符号一条测试都没有（这就是"死"的定义），`readSQLResult` 那四个测试保留
  ⇒ 净增净减都是 0。若这里数字掉了，说明删掉的不是死代码，而是被测试当替身用着的东西。

#### 6.24.4 台账与基线

- #137 的账到现在为止：**已闭合** `profileByName` 歧义（§6.23）、`normalizeResultSet` 切片别名（取证后
  **不是**缺陷）、`QueryTab` 死代码（本节）；**仍开** `sql_query` 四格 `OnOpen` 互斥钩子不承重（要拆得先有
  走 `config.LoadProfiles()` 的 seeded-profile 夹具）、两页 `ActionMenu` 的焦点项。
- **版本号不动**：仍是已出过产物的 `1.17.0+ui`，下一档交付才是 `1.18.0+ui`；本轮没跑 `build.sh`、没动产物。
- **§10.3 不新增实机条目**：这一笔没有任何可观察行为变化（删的是零调用者的类型与一个从未被读写的字段），
  屏幕上没有多任何东西、也没有少任何东西 ⇒ 没有留给眼睛判的部分，也就没有"闸门碰不到"的那一栏。
- **基线同源、本批未动**：`db_ops_studio` 的 `executor.go:23`（`type QueryTab`）、`:34`（`NewQueryTab`）与
  `view.go:152`（`tab *QueryTab`）本轮实 grep 仍在 ⇒ 死代码同源存在。基线是冻结目录，**回补需另行授权**，
  且这一笔的回补价值很低（纯体积/可读性，无行为差异）。

---

## 七、设置中心使用说明

1. 启动程序，点击左侧底部“设置配置”。
2. 选择资产类型：
   - 数据库连接库
   - SSH 主机凭据
   - API 环境变量
3. 点击右上角“新建连接项”。
4. 左侧列表会新增一行并自动滚动，右侧表单出现默认值。
5. 填写配置：
   - 数据库：别名、引擎、主机、端口、用户名、密码、数据库/Service Name
   - **仅 PostgreSQL** 多一格「连接加密 (sslmode)」，可选「不加密」/「要求加密」（`1.11.0+ui` 起新增，缺省不加密）。
     为什么要手上一格：`lib/pq` 没有 `psql` 那个 `prefer` 档，「服务端支持才加密」做不到，所以这一档必须显式选。
     连的是**开了 TLS 或只放行 `hostssl`** 的实例（云 PG、开了 `ssl = on` 并配了证书的自建实例）时，
     这里要改成「要求加密」，否则会连不上；改完点「测试连接」看服务端答复即可。取舍与代价见 6.12.9
   - **传输加密（`1.12.0+ui` 起，仅 PostgreSQL / SQL Server 两类资产有这一区）**：勾「使用 SSL 加密」之后向下展开证书行。
     PG 一侧多一个「SSL 模式」下拉，只有三档 —— 要求加密 / 校验证书颁发者 / 校验颁发者与主机名，
     对应 `require`/`verify-ca`/`verify-full`；「不加密」由勾选框管，所以下拉里点不到它。
     证书路径填绝对路径或点「…」选文件（**只存路径，不存证书内容**）。取消勾选时**已填的路径留着**，
     只是不下发连接串，来回切不丢你填过的东西。SQL Server 一侧没有「模式」概念：勾上即在连接串里显式写
     `encrypt=mandatory`（界面上说的是「需要加密」；**不能按字面写成 `required`**，go-mssqldb 的取值表里没有这一档，
     写了会以 `invalid encrypt 'required'` 直接连不上，见 6.13.8），
     另有一格「跳过服务器证书校验」（不勾就是校验），证书那一行是服务端的 `certificate`。
     三条要提前知道的话：① 路径写错或证书文件不存在**不会拦你保存**，错误在点「测试连接」时由驱动原样回给你
     （医疗现场常见 UNC、待挂载盘、还没导出的证书，禁止保存只会误伤）；SQL Server 那一格**只认 `.pem` 与 `.der`
     两种后缀**（`msdsn/conn_str.go:154-164`），从 SSMS 导出来默认的 `.cer` 会被驱动以
     `certificate type .cer is not supported` 拒绝，按驱动的读法改个后缀即可（文本/Base64 编码的当 `.pem` 读、
     二进制 DER 的当 `.der` 读，这条只从 `readCertificate` 的分派读出来，没有拿真证书验过）；
     ② 「校验证书链」与「校验证书链与主机名」
     两档在**没填根证书**时不是「不校验」，而是拿**操作系统信任库**去校验（`ssl.go:167,183-205`）——
     服务端是自签证书时这里必然报 `x509: certificate signed by unknown authority`，要自签就得把根证书那一格填上；
     反过来第一档 `require` 若填了**存在**的根证书，驱动会**升级**成按 CA 校验（驱动自己的注释写着
     「Relying on this behavior is discouraged」），而填了**不存在**的路径它把这个键静默删掉、退回只加密
     —— 所以要确定的校验语义就选第二/第三档并配对根证书，别靠 `require` 碰运气（取证见 6.13.2）；
     ③ 服务端没开 TLS 时选任何非「不加密」的档都是**连不上**而不是退回明文，这是 PG 驱动的语义不是本工具的开关。
     四家驱动的证书能力本来就不是同一个形状（MySQL 只认已注册的 TLS 配置名、Oracle 只认 wallet），
     所以那两家的 SSL 区**故意没做**，见 6.13.1 / 6.13.3
   - SSH：别名、主机、端口、用户名、密码
   - API：环境名、Base URL、Token
6. 点击“测试连接”验证连通性。
7. 点击“保存配置”加密写入本地。
8. 点击“删除”移除当前项。
9. 切换到“全局设置”页签，可一键切换浅色 / 深色主题；选择立即生效并自动保存，下次启动按所选主题打开。
10. 在全局设置树的“SSH → 下载路径”中输入本地目录，或点击文件夹按钮选择目录；SFTP 下载时会自动创建该目录。
11. 在全局设置树的“SSH”下选择终端字体、字号和背景主题；修改后已打开的 SSH 终端立即生效，背景选择默认为“跟随主题”。
12. 在全局设置树的“数据库与查询 → 默认行数上限”里选择查询结果集的熔断行数（默认 1000 行，可选 100/500/1000/5000/10000 或“不限”）；改动即时生效于下一次执行，结果被截断时状态栏与结果页签都会标注。排序、导出与复制只覆盖已读回的行，要处理全量就选“不限”再执行（见 3.19）。
13. **表头右键可筛选本列**：设置中心资产表、SQL 结果集、存储过程结果网格、两张跟踪表的数据列都支持（`#` 序号列除外）。面板里敲字即时生效，`Enter`/`Esc`/点面板外都只收起浮层、条件保留，要清条件用面板里的「清除本列」（筛了多列时才出现「清除全部 (k)」）。三条边界要事先知道：`#` 列的行号写在单元格文本里，筛完会跳号（`1,7,9`），这是「行号跟着数据走」的正常结果而不是 bug；筛选只收窄视图，**导出的仍是整份结果集**，要「筛完再导」请改写 SQL 或用跟踪表工具栏的搜索框；换一次结果集会自动清掉上一次的筛选条件（见 3.7 / 6.10）。
14. **SQL 查询「快捷输入」模板**：工具条「美化」右边那颗闪电按钮打开配置弹窗，左边列表、右边编辑区（缩写 / 说明 / 适用方言 / 多行正文），「确认」即落盘、行尾的「×」删一条。配好之后回编辑器打那个缩写，弹层第一行就是它（右侧标「快捷输入」），按 `Tab` 或 `Enter` 整段展开，`Esc` 收起、`Ctrl+Space` 再唤出。四条边界：缩写只能用字母、数字、下划线或中文（空格与点号会让补全永远匹配不到）；模板按**方言**过滤，绑了 T-SQL 的那条在 Oracle 页签不出现，未连接的页签则全部出现；弹层里模板最多占 4 个名额，表名与字段候选不会被挤光；正文是**纯文本插入**，`${1}` 那一类可跳转占位符本版不做（见 6.19）。模板存在 `%APPDATA%\DBOpsStudio2026\sql_snippets.enc`（AES-256-GCM，与凭据同一档），最多 100 条，满了是**拒绝新增**而不是淘汰最旧。

### 6.21.26 二期 B 档第一批落地记录：触发器＋序列（四家）（2026-09-28，**未发版**；下一档交付才是 `1.21.0+ui`）

**范围**：§6.21.15 ① 里 B 档的**第一批**（触发器＋序列）。**分区那批不在本笔**（它要先把身份键扩成路径元组，方案里就写着「单独一笔」）。

**落地**：

- **分类从四档扩到六档**（`categoryNodes` 多出「触发器」「序列」）。这一批唯一的方言差异：**MySQL 不画「序列」**——该引擎没有原生序列对象，方案里点名的口径是「明写不支持、**不画空目录**」（`categoryNodes` 按方言裁剪，`loadCategoryPageFor` 里连 case 都不给；真被问到时报「不支持展开」而不是静默交回空列表——后者会冒充「这个模式没有序列」）。
- **6 个装载器**（`schema_triggers_sequences.go`，四家放一处：它们是同一批里的两条目录，合起来才看得出「各家怎么分流」）：MSSQL `sys.triggers`／`sys.sequences`、Oracle `ALL_TRIGGERS`／`ALL_SEQUENCES`、MySQL `information_schema.TRIGGERS`、PG `pg_trigger`／`pg_class relkind='S'`。都走既有的 `pageClause(page.probe())` + 分页窗口，于是「对象树每次加载」那个设置对它们一样生效。
- **三处「分流」**（§6.21.4 点过名的两条，加上本笔自查的一条）：MSSQL `parent_class = 1` 才是**表触发器**，`parent_class = 0` 的 DDL／服务器级触发器不属于任何 Schema（列在某个 Schema 下会重复出现在每个 Schema 里 ⇒ **不列**，写进注释）；Oracle `TABLE_NAME` 为空的是模式级／包体级触发器，它们**确实属于这个模式** ⇒ 照列、行右端标「非表」徽标（不标的话用户会以为它挂在某张表上）；PG `NOT t.tgisinternal` 排掉外键等内部触发器（那是约束的实现细节，不是用户建的）。
- **身份键照 §6.21.2 那张可得性表**：MSSQL `object_id`、PG `oid` 真填；**Oracle 不给数值身份**（`ALL_TRIGGERS` 里没有 object_id，要用得再去 `ALL_OBJECTS` 捞一条，本批不捞）；**MySQL 给不出**（0）。详情弹窗那一格按 `schemaObjectIDLabel` 印作用域文案，0 的时候不画。
- **行右端/说明列**：MySQL 触发器带「何时·事件·表」（`BEFORE INSERT ON orders`，那一家目录里现成最有用的一列）；PG 触发器带 `pg_get_triggerdef` 原文；Oracle 表触发器带 `ON <表>`。
- **只读面**：菜单只给「复制名称」「查看详情」两项（与列／索引／约束同档）。**触发器的「查看源码」没做**——那是另一件（四家的定义查询各一条 + 弹窗接线），记在未闭合里。搜索与分页的名单（`isSchemaCategoryNode`／`schemaSearchLoadable`／`schemaNodeTypeLoadable`）都扩了两档：搜得到、也受分页档位管。

**闸门 8 条（全新）＋3 条既有扩改**：纯函数 1（四家分类表：MSSQL/Oracle/PG 六档、MySQL 五档且**断言「序列」不在表里**）＋驱动 6（每条钉 SQL 里的分流谓词与绑定值、节点 Kind/ObjectID/Desc/Badge；其中 Oracle 序列那条专钉 **`SEQUENCE_OWNER`** 这个列名）＋行为 1（MySQL 的 sequences 节点**报错而不是空目录**）＋接线扫描 1（方言→装载器 7 对 + 反向断「不许有 `loadMySQLSequences`」）。既有扩改 3 条：三处 `categoryNodes` 的调用闸门从 4 档改成 5／6 档（`mysql_test`／`postgres_test`／`view_test` 各一处）。

**变异 5 颗，逐条真跑、各归其位**：M1 MySQL 也画「序列」目录 ⇒ 红 1；M2 Oracle 序列属主列写成 `OWNER` ⇒ 红 1（真机上是 ORA-00904）；M3 PG 不排内部触发器 ⇒ 红 1；M4 MySQL 的 sequences 改成静默空列表 ⇒ 红 1；M5 MSSQL 不分流 DDL 触发器 ⇒ 红 1。脚本 `finally` 还原后本批闸门复跑全绿。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go build ./...` 通过、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1051 ＋ SKIP 8 ＝ 1059**（上一档 1043＋8，净增 8 ＝ 本批新闸门函数数；3 条既有闸门扩改不计入）、一级 293 ＋ 二级 24 ＝ 嵌套 **317**（不变）、`sql_query` `ok 87.476s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（新分类长在对象树面板里，那块面板不在离屏夹具里 ⇒ 无像素面）。

**未闭合（四条）**：① **实机**——四家的目录原文（Oracle 的「非表」徽标、MySQL 缺的那一档、PG 触发器定义整段进说明列会不会太长），见 §10.3 第 ㉞ 组；② **触发器的「查看源码」**没做（只读面比表浅一层）（**已全清：触发器随 §6.21.30、序列随 §6.21.31 落地**）；③ **Oracle/MySQL 的触发器拿不到数值身份**（详情弹窗那一格不画，按 §6.21.2 的可得性结论）；④ **分区那一批**（B 档第二批）与三期剩下的 PG 索引节点仍未动（**分区已随 §6.21.27 落地；「PG 索引节点」那条经 §6.21.28 取证是过期陈述**）。
### 6.21.27 二期 B 档第二批落地记录：分区（四家）（2026-09-28，**未发版**；下一档交付才是 `1.21.0+ui`）

**范围**：§6.21.15 ① 里 B 档的**第二批**（分区）——方案里这一格写着「贵一档、单独一笔」，本笔就是那一笔。B 档到此收清；三期剩下的 PG 索引节点仍属另一笔。

**与方案的一处出入（也写在装载器文件头）**：方案把 MSSQL 那一格写成 `sys.partition_schemes`／`sys.partition_functions` 两张目录（读起来像"库级的分区方案列表"），落地改成**四家同形的表下「分区」子层**：① MSSQL 的分区方案／函数是**库级对象**，而树上没有库级的对象槽（连接 → 库 → Schema → 分类），挂在某个 Schema 下会在每个 Schema 里重复出现；② 用户实际要问的是「**这张表**怎么分的」，四家给同一个位置更省心。方案点名的三张目录（`sys.partitions`／`sys.partition_schemes`／`sys.partition_range_values`）**照用**——它们本来就在这条按表的查询里。

**落地**：

- **表下分类第四档「分区」**（`tableChildFolderNodes` 四家统一出四格：列／索引／约束／分区），树词表多两个：`schemaNodePartitions`（文件夹）与 `schemaNodePartition`（叶子 Kind `SchemaPartition`）。
- **4 个装载器**（`schema_table_partitions.go`）：MSSQL 一条按表查询——`sys.partitions` 取分区号，左连 `sys.partition_schemes` → `sys.partition_functions` → `sys.partition_range_values` 取边界值，`i.index_id IN (0, 1)` 只取堆／聚集索引那一档（非聚集索引各有一份自己的分区行，混进来同一张表的分区会翻好几倍）；Oracle `ALL_TAB_PARTITIONS` 的 `PARTITION_NAME` ＋ `HIGH_VALUE`；MySQL `information_schema.PARTITIONS`（`PARTITION_NAME IS NOT NULL`，带 `PARTITION_METHOD` ＋ `PARTITION_DESCRIPTION`）；PG 按父表 oid 查 `pg_inherits` 且只认 `c.relispartition`。
- **三条「翻成人话」的纯函数**（都走「翻不动就原样交回」的口径）：`mssqlPartitionBoundaryText`（`boundary_value_on_right` 决定这个值是**区间起点**还是**终点**——不写清方向，用户看到 `2024-01-01` 会按自己习惯读，一半的库上读反）、`oracleHighValueText`（`HIGH_VALUE` 在 `ALL_TAB_PARTITIONS` 里是 `LONG`，值是 `TO_DATE(' …', …)` 这类内部字面量；只认第一个引号段，认不出的形态原样交回——**猜错比不猜更坏**）、`mysqlPartitionDescText`（「方式 · 边界」两段，HASH/KEY 那两档只写方式）。
- **PG 的叶子按表节点交出去**（`Kind=SchemaTable`，带 `relkind` 徽标）：声明式分区就是子表，于是「叶子分区本身可能又是分区表」这件事**交给树自己递归**，装载器不做递归查询（方案原话）。其余三家分区不是独立对象，行是叶子（`SchemaPartition`，不可展开）。
- **能力表新动作 `capDeclarativePartitions`（PG ≥ 10）**：`relispartition` 是 10 才有的列，9.x 上 `pg_inherits` 装的是**老式继承**的子表、不是分区 ⇒ 不能做就**一条查询都不发**，目录空着（与「这张表没有分区」同一个表现）。表节点没带 `ObjectID` 时的 oid 补查另抽 `postgresTableOID`（按 (Schema, 表)）。
- **身份键**：分区行按 (库, Schema, 表, 分区名) 复用一期已经扩好的 `Table` 那一格（§6.21.15 ⑥ 当时写着"分区要先把身份键扩成路径元组"，一期已扩好）；路径段带种类前缀（`schemaPathSegment` 把 `SchemaPartition` 并进列／索引／约束那一档），否则一个叫 `p0` 的列与一个叫 `p0` 的分区会共用同一份点击与加载状态。菜单仍是只读两项（复制名称／查看详情）。

**闸门 10 条（全新）＋8 处既有扩改**：纯函数 3（三条翻译器的表，含"半截的 `TO_DATE('2024-01-01`（引号只开不收）原样交回且不 panic"）＋驱动 6（四个装载器各一条钉 SQL 形状／绑定值／节点形状；Oracle 多一条"缺 Schema 就**一条查询都不发**"，PG 多一条 `postgresTableOID` 的补查形状）＋能力表短路 1（**PG 9 上零查询**——不是发出去等报错）；既有扩改 8 处（表下文件夹集合闸门与三处"子项数 = 4"／"期望 4"从 3 改 4、`schemaNodeHasChildren` 补 `SchemaPartition` 为叶子、可加载但不可搜索那张名单补第四档、右键菜单种类表补 `SchemaPartition` 等三行、`TestTableChildrenDispatchIsWired` 补四对并给它加 `args` 字段以容纳 PG 那个多出来的 `major` 形参）。

**变异 8 颗，逐条真跑、各归其位**：M1 MSSQL 去掉 `index_id IN (0, 1)` ⇒ 红 1；M2 Oracle 属主列写成 `OWNER` ⇒ 红 1（真机上是 ORA-00904）；M3 PG 能力表拿常量 16 顶替探测到的 major ⇒ 红 1（9.x 上会真发查询）；M4 MySQL 去掉 `PARTITION_NAME IS NOT NULL` ⇒ 红 1；M5 `HIGH_VALUE` 只认 `TO_DATE`（`TO_TIMESTAMP` 那档退回原文）⇒ 红 1；M6 边界方向读反 ⇒ 红 1；M7 分区行的 `Table` 用整名而不是叶子名 ⇒ 红 1（身份键坏掉）；M8 PG 的叶子交成不可展开的 `SchemaPartition` ⇒ 红 1（子分区表看不下去）。脚本 `finally` 还原后逐字节核对、本批闸门复跑全绿。

**本轮最值钱的一条：变异脚本自己先给了八颗「全绿」**。第一版脚本用 `child_process.execSync` 拼命令串，而它在 Windows 上走 `cmd.exe`——**单引号不是引号**，`-run '^TestX$'` 被原样带进参数，Go 侧一条测试都没匹配到、打印 "no tests to run" 并**退出码 0**，八颗变异因此全被记成"逃逸"（手动单跑 M1 是红的，这才定位到脚本）。改成 `execFileSync('go', [...])`（不过 shell）后八颗全红。教训不是"变异没用"，而是**"退出码 0"本身什么都不能证明**：负对照／变异这类"期待变红"的跑法必须能自证"确实跑了 N 条"，否则它给的是假绿。

**另一条同类教训（同一轮，较轻）**：改共享夹具（表下文件夹从三个变四个）时我先按名字跑了子集闸门，漏掉三条名字不同的既有断言（两处 `len(children) != 3`＋一处"期望 3"），全包实跑才红。**动了共享结构的批次，收尾要用全包（乃至 `./...`）而不是 `-run` 子集**。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l .` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1061 ＋ SKIP 8 ＝ 1069**（上一档 1051＋8＝1059，净增 10 ＝ 本批新闸门函数数；6 处既有扩改不计入）、一级 293 ＋ 二级 24 ＝ 嵌套 **317**（不变：新闸门没有子用例）、`sql_query` `ok 96.670s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（新分类长在对象树面板里，那块面板不在离屏夹具里 ⇒ 无像素面，与上一档持平）。

**未闭合（三条）**：① **实机**——四家的目录原文、MSSQL 的边界方向、Oracle「翻不动就原样」那一格、PG 子表的递归展开，见 §10.3 第 ㉟ 组；② **分区行拿不到数值身份**（四家的分区目录都没有能直接当 ID 的列，`ObjectID` 恒 0，详情弹窗那一格不画）；③ **三期剩下的 PG 索引节点**与触发器／序列的「查看源码」仍未动（B 档到此收清）。
### 6.21.28 二期收尾③落地记录：单节点刷新 ＋ 补全目录闲置淘汰（2026-09-28，**未发版**；下一档交付才是 `1.21.0+ui`）

**范围**：§6.21.15 ③ 的两件——**单节点刷新**与**完成目录缓存的 TTL**。这一笔之后二期只剩 ④（七态里的错误分类）。

**一条日期订正（动手前取证时发现，此前几处陈述过期）**：路线里那条「**三期剩下的 PG 索引节点**」（源头是 §6.12.3 V1 的「本档不做」清单）**其实已经落地了**——PG 的表下「索引」子层是 §6.21.12（一期第二切片，`loadPostgresTableIndexes`），PG 建表脚本里的 `CREATE INDEX` 段（含「约束自带的索引不重复出」那条口径）是 §6.21.20。§6.21.20 与 §6.21.27 两处「仍未做」的说法是从旧分级抄下来的陈述，不是现状；这一笔之后不再把它记成待办。**依然真缺的只有触发器／序列的「查看源码」**（§6.21.26 的未闭合 ②；**两条都已落地——触发器随 §6.21.30、序列随 §6.21.31 ⇒ 这一条全清**）。

**落地（两件）**：

- **右键「刷新这一层」**（`schema_refresh.go:startNodeRefresh`）：清掉这一层的子对象与状态（`Children=nil`／`Loaded=false`／`HasMore=false`／`Count=0`／`Online=false`／`Desc=""`）之后复用 `startLoadNode` 重取——不写第二条取数通路。与整树刷新（`startRefresh`）刻意三处不同，各有理由：**不 bump `schemaLoadEpoch`**（那是"换根"的作废信号，bump 一下会把在飞的兄弟加载的结果全丢掉）、**不关元数据连接池**（池按资产共享，`sql.DB.Close` 之后在飞的查询直接报 "database is closed"；代价是这一层读的是同一条会话上的目录，不像整树刷新那样重连一次——四家的目录查询都是即时读，这个差别就记在这里）、**不清 `v.loading`**（在飞的那几支不属于这次刷新）。另外把 `SearchFilled`／`SearchOnly` 就地清掉：刷新出来的是"完整这一层"而不是搜索命中的子集，不清的话清空搜索框时这一支会被当成搜索残留整支丢掉。
- **菜单面**：`schemaMenuItems` 新增 `case SchemaFolder`（连接／库／Schema／六个分类一样给，它们走同一条加载通路）→ 只一项「刷新这一层」；表节点那一列插在「查看详情」之后（**不让首项动位置**——既有右键点击闸门量的是首项命中区）。支持面 `schemaMenuActionSupported("refresh_layer")` 恒真（重跑的是节点自己那条通路，四家都有）。
- **两处硬编码的"文件夹没有菜单"前提一并作废**（这是本笔最容易被漏掉的一处）：`handleSchemaSecondaryClick` 里那句 `node.Kind == SchemaFolder` 的提前返回、以及 `layoutSchemaNode` 的**文件夹分支压根没有调用** `handleSchemaSecondaryClick`。只改前者的话，右键文件夹仍然什么都不发生（闸门第一版就是这么红的）。
- **补全目录闲置淘汰**：`completionCatalog` 多一格 `lastUsed`（在唯一的分发点 `completionCatalog()` 里刷新），新增纯函数 `evictIdleCompletionCatalogs(catalogs, inUse, now, ttl)` 与 `View.sweepCompletionCatalogs(now)`，排版循环里一分钟扫一次。**三档刻意保留**：页签正指着的（`completionKeysInUse` 现算）、还在填的（`loading`）、没到点的（`ttl<=0` 视为不淘汰）。**为什么不能"到点就丢"**：目录里的对象名与列名只有展开树时才会填，丢掉一份还在用的目录 = 那个页签的补全候选凭空消失，用户得去重新展开一次树——§6.21.15 ③ 那句「10 分钟或页签换库即失效」按字面做成"到点就丢"就是这个坑，落地时按上面三档收窄。

**闸门 7 条（全新）＋2 处既有扩改**：纯函数 1（淘汰三档：在用／在填／未到点，含"差一纳秒不算闲置"与 `ttl<=0` 不淘汰两个负对照）＋白盒 3（`startNodeRefresh`：**脚本化驱动经热池走生产取数路径**——`pagingHarness` 那套把连接塞进 `v.schemaDBs` 的现场，断"只重发了这一层"「兄弟一个字段没动」「旧子节点被整体换掉」「搜索标记清掉」「在飞时不重入」「没有资产时保持清空」）＋端到端接线 1（`handleSchemaMenuAction("refresh_layer")` 走生产入口）＋跨帧点击 1（真 `input.Router`：右键文件夹开出菜单 → 点那一项 → 这一层被清空且重取）＋在用保护 1（`sweepCompletionCatalogs` 接真页签：页签指着的键不被清，没人指着的闲置键被清，负对照是"刚取用的不该清"）。既有扩改 2：菜单种类表补 `SchemaFolder` 一行与表节点那一项（`view_test`）、PG 表菜单期望串跟着更新（`postgres_test`）。

**变异 10 颗，逐条真跑、各归其位**：M1 刷新不清旧内容 ⇒ 红 1；M2 不丢本层下面的恢复请求 ⇒ 红 1；M3 不清搜索标记 ⇒ 红 1；M4 撤掉在飞判据（重入）⇒ 红 1；M5 菜单动作不接线 ⇒ 红 1；M6 文件夹菜单项不登记 ⇒ 红 1；M7 文件夹不登记右键命中区 ⇒ 红 1（就是上面那处"漏改第二半"的形状）；M8 淘汰撤掉 inUse 判据 ⇒ 红 1；M9 淘汰撤掉 loading 判据 ⇒ 红 1；M10 扫描只算不删 ⇒ 红 1。脚本 `finally` 还原后逐字节核对、本批闸门复跑全绿。

**本轮最值钱的一条：M10 那个缺陷是闸门在开发中当场抓出来的**。第一版 `sweepCompletionCatalogs` 把纯函数交回的键**只写了诊断日志、忘了 `delete`**——"扫描每帧都在跑、条数也对，就是内存一份没少"，正是这一族功能最容易骗过眼睛的形状（没有任何报错、没有任何可见变化）。`TestSweepCompletionCatalogsKeepsKeysInUse` 一句「没人指着的闲置目录没被清掉」把它钉住，M10 又把它复现成一颗变异。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l .` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1068 ＋ SKIP 8 ＝ 1076**（上一档 1061＋8＝1069，净增 7 ＝ 本批新闸门函数数；2 处既有扩改不计入）、一级 293 ＋ 二级 24 ＝ 嵌套 **317**（不变）、`sql_query` `ok 72.078s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（新菜单项长在对象树面板里，那块面板不在离屏夹具里 ⇒ 无像素面）。

**未闭合（三条）**：① **实机**——右键文件夹/表节点的菜单、刷新后树与工具栏的现象、闲置淘汰在长会话里的观感，见 §10.3 第 ㊱ 组；② **刷新这一层不重连**（有意如此，见上；若现场在大表上感到"刷了还是旧的"，改法是把这一支也接上 `closeSchemaDBs` 但要先解决在飞加载被打断的问题）；③ **七态里的错误分类（§6.21.15 ④）仍未做**——失败时树上仍只写「打开失败」，这一笔刻意没碰它（那是另一笔：装载器要交回 `error`、四家错误码分档）。
### 6.21.29 二期收官④落地记录：树上「打不开」那一行说清是哪一种（2026-09-28，**未发版**；下一档交付才是 `1.21.0+ui`）

**范围**：§6.21.15 ④（七态里的错误分类）——**二期四件到此全齐**（①指示器与分类 A／B 两档、②能力表、③单节点刷新＋TTL、④本笔）。

**要除的病**：不管是账号没权限、对象被删、还是这台服务器根本连不上，树上都只写一句「打开失败」——用户看不出下一步该改什么，支持侧也只能靠猜。七态里的另外三档（加载中／已加载／空结果／未加载）一直是准的，缺的只有**失败**这一档。

**落地（四处）**：

- **装载器交回错误**：`loadNodeChildrenData` 的第三格从 `ok bool` 换成 `err error`（原先四个失败点一路 `return nil, false, false`，真原因在那之前就丢了：缺节点/资产、节点类型不可展开、**连接池/拨号**、目录查询）。搜索那一轮的 `searchRoundLoader` 仍把它压回布尔（搜索是"这条分支跳过"，不在树上摆错误）。
- **取码**：`exec_error.go` 新增 `driverErrorCode(err, dialect)`——分类**必须**拿到编号，而 `databaseErrorCode`（状态栏显示用）刻意对 MySQL/Oracle 交回空串（编号已在驱动原文里，再补一份就是把消息挤掉）。所以两个函数并存不是重复实现，是两份交付物；共用的是同一张"四家 Error() 长什么样"的对照表（MSSQL `SQLErrorNumber()`／PG `SQLState()` 走访问器，MySQL `Error 1146 (42S02): …`／Oracle `ORA-00942: …` 各一条正则从原文摘，形状都在 go.mod 钉着的那几个版本里核过）。
- **分类器**（新文件 `schema_failure.go`）：`SchemaLoadState` 四档 ＋ 每档一行文案，码表逐条来自 §6.21.15 ④：
  - `SchemaLoadDenied` →「权限不足」（MSSQL 229/230/262、PG 42501、MySQL 1142/1044、Oracle ORA-01031）；
  - `SchemaLoadMissing` →「对象不存在」（MSSQL 208、PG 42P01/3F000、MySQL 1146/1049）；**Oracle 的 ORA-00942 如实写成「对象不存在或权限不足」**——服务端那一条同时覆盖两种原因，别家能分开就分开；
  - `SchemaLoadUnreachable` →「连接不可用」（四家的连接/认证/服务端未就绪那一族：MSSQL 18456/4060/53/10061/11001/-2、PG 08006/08001/08004/28P01/28000/57P03/53300、MySQL 1045/1040/1130/2002/2003、Oracle 01017/01034/03113/03135/12154/12170/12514/12541/28000/28001）；
  - `SchemaLoadFailed` → **保持今天那句「打开失败」**（取不到码、码不在表里、或错误与目录无关时）。
  - **网络与超时先判**（与方言无关，且真机上最常见）：`*net.OpError`、`context.DeadlineExceeded`（我们自己那 5 秒目录超时）、`io.EOF`/`ErrUnexpectedEOF`。
- **接线**：`startLoadNode` 的失败分支写 `schemaLoadFailureText(loadErr, profile.Type)`；节点状态照旧清干净（`Children=nil`／`Expanded=false`／`dropReexpandUnder`）。

**闸门 5 条（全新）＋2 处既有夹具跟着签名改**：1 条四家码表表驱动（**一律用驱动本体的错误类型**构造错误值：`mssql.Error{Number:…}`／`&pq.Error{Code:…}`／`&mysql.MySQLError{Number:…}`／`&oraNetwork.OracleError{ErrMsg:"ORA-…"}`——先例 `exec_error_test.go`，理由是"取值表抄错、方法名改了、版本升级换形状"只有真类型抓得住）＋1 条文案表（含 Oracle 两可与"未知保持打开失败"）＋1 条网络/超时兜底（四家 × 五种错误）＋**2 条端到端**：① 脚本化"目录查询固定失败"的驱动（池键按 `buildDSN`＋`schemaDBCacheKey` 算、与生产同源）⇒ 树上那一行 = 分类文案、节点状态清干净；② **真拨号**指向必然被拒的端口 ⇒「连接不可用」（底层是真 `*net.OpError`，不是夹具捏的）。既有夹具跟着改：`postgres_live_test.go` 9 个调用点、`schema_table_children_test.go` 1 个（都是签名那半）。

**变异 10 颗，逐条真跑、各归其位**：M1 MSSQL 229 不算权限 ⇒ 红；M2 MySQL 摘码正则写歪 ⇒ 红；M3 Oracle 00942 挪走 ⇒ 红；M4 网络判据反了 ⇒ 红；M5 未知档文案改掉 ⇒ 红；M6 失败分支不写分类文案 ⇒ 红；M7 Oracle 两可判据撤掉 ⇒ 红；M8 `DeadlineExceeded` 漏判 ⇒ 红；M9 MySQL 权限档漏 1142 ⇒ 红；M10 成功分支写错状态 ⇒ 红。脚本 `finally` 还原后逐字节核对、本批闸门复跑全绿。

**落地时被自己的闸门抓到的两条（都写进夹具注释，免得下一个人再栽）**：

1. **夹具节点选错**：第一版用 `NodeType: "schema"`，而四家的 schema／database 档有一半是**本地合成**的（`case "schema": children = categoryNodes(...)`，一条查询都不发）⇒ 夹具一路走到成功分支，闸门红在「树上那一行 = "在线"」上。改用「表」这个分类（四家都真发查询）。
2. **PG 会绕过热池**：`metadataDBFor` 在"节点库 ≠ 资产库"时走 `openScopedMetadataDB` **现拨现关**（§6.14.1 ② 有意为之）⇒ 夹具既要按 `buildDSN`＋`schemaDBCacheKey` 算池键，profile 的 `Database` 还得与节点一致，否则加载会去连真服务器（第一版就卡在这里 3 秒超时）。

**一条实测（顺手记下）**：真拨号失败（127.0.0.1:1）整条落地约 **4.1 秒**——go-mssqldb 对被拒的拨号自带退避重试。界面上这一段是「转一会儿圈，然后说连接不可用」；它同时也说明用户对"卡住"的容忍窗口与我们那 5 秒目录超时是同一量级。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l .` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1073 ＋ SKIP 8 ＝ 1081**（上一档 1068＋8＝1076，净增 5 ＝ 本批新闸门函数数）、一级 293 ＋ 二级 24 ＝ 嵌套 **317**（不变）、`sql_query` `ok 104.285s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（改的是树行右端那句话，对象树面板不在离屏夹具里 ⇒ 无像素面）。

**未闭合（四条）**：① **实机**——四家的码表对着真服务器各验一档（尤其 Oracle 00942 那句两可文案、MSSQL 登录失败落在「连接不可用」读不读得懂），见 §10.3 第 ㊲ 组；② **取不到码就诚实兜底**：登录被拒在很多驱动上只给文本（不带号）⇒ 仍写「打开失败」，这一档不猜；③ **搜索路径不摆错误**（那条分支跳过失败节点，与改动前同形）；④ **触发器／序列的「查看源码」**仍是唯一没做的只读面（§6.21.26 的未闭合 ②）。**（④ 已全清：触发器那一半随 §6.21.30 落地，序列那一半随 §6.21.31 落地。）**

### 6.21.30 §6.21 遗留只读面第一刀落地记录：触发器「查看源码」（四家）（2026-09-28，**未发版**；下一档交付才是 `1.22.0+ui`）

**范围**：§6.21.26 的未闭合 ② 与 §6.21.29 的未闭合 ④ 反复点名的那一条——「**剩下的只有触发器／序列的查看源码**」。这一刀做**触发器**（四家），序列另开一笔（§6.21.31：它跟"源码"不是一回事，见那里的口径）。

**要除的病**：树上能列出触发器，却读不出它到底做了什么。现场排查「这张表的这条值是谁改的」时，DBA 只能另开 SSMS／psql——而这正是本工具的存在理由。

**落地（四家各一格，且四格的"错法"互不相同）**：

- **MSSQL：零新代码**。走视图／例程那同一句 `SELECT OBJECT_DEFINITION(OBJECT_ID(@p1))`——`OBJECT_DEFINITION` 覆盖的正是「check／default／规则／SQL 标量函数／存储过程／系统或用户数据定义语言触发器／视图」这一族，触发器本来就在里面。这一格没有新代码，所以闸门钉的是**"不许为它另开一条查询"**（真开了，那条子用例先红）。
- **Oracle：补一个关键字档位**。`schemaObjectKeyword` 加 `SchemaTrigger → "TRIGGER"`。**缺这一档不会报错，会读错东西**：落进 `default` 交回 `'TABLE'`，`DBMS_METADATA.GET_DDL('TABLE', 'TRG_AUDIT', 'SCOTT')` 要么 ORA-31608 要么给一张同名表的结构——页签有内容、状态栏说「已加载完整源码」，用户读到的是别人的定义。这是本批最坏的一种形状，所以两处都钉了（关键字表 ＋ 动作层那条 `args` 断言 `"TRIGGER", "TRG_AUDIT", "SCOTT"`）。
- **MySQL：补语句＋补列，两处都要**。①`mysqlShowCreateSQL` 缺档位会发出 `SHOW CREATE TABLE \`sales\`.\`trg_audit\``；② 补上档位还不够——`SHOW CREATE TRIGGER` 的正文列叫 **`SQL Statement`**（第 2 列是 `sql_mode`），而 `loadMySQLCreateDefinition` 既有那条兜底是**按位置取第 2 列**。只补语句不补列，交回的是 `NO_ZERO_DATE,NO_ZERO_IN_DATE,…` 这样一句会话变量：它非空，所以「非空即成功」那道判断挡不住。列名匹配排在兜底之前（表／视图／例程那一家仍走 `Create …` 前缀，一字未动）。
- **PostgreSQL：按 oid，不按名字**。`SELECT pg_get_triggerdef(<oid>::oid)`——PG 的触发器名只在**表内**唯一，`orders.trg_audit` 与 `items.trg_audit` 在同一个模式下同时合法，按名问会拿到另一张表的那个触发器（也是"读到别人的定义"）。树里那条目录查询本来就把 `t.oid` 存进了 `ObjectID`（§6.21.26），所以有号就问号；**没号就整条不发**（生成器交回空串 ⇒「PostgreSQL TRIGGER 没有可用的源码查询」），不退成按名查——退那一档恰好把跨表读错请回来。**顺带一条事实**：PG 的触发器行右端其实早就带着 `pg_get_triggerdef` 全文（§6.21.26 落下的一列），但这一笔仍当场重发查询：`Desc` 是刷新那一刻的快照、且是给行宽显示用的，「查看源码」的口径四家一致＝**发一次真查询，不用缓存**。

**菜单**：触发器给 `复制名称／查看详情／查看源码`（源码在末项——首项位置是那条右键点击闸门量命中区的依据，不能动）。四个叶子邻居（列／索引／约束／分区）**不给**这一项：它们是表的组成部分，没有独立源码；这条"不给"是断言项不是漏（和 §6.21.11 那条「搜索不下钻」同一纪律）。

**一条自纠（写在测试注释里，免得下一个人再栽）**：跨帧点击闸门第一版按 **17dp** 步进点第三格 ⇒ 落点 `+46` 其实落在**第二格「查看详情」**上，症状是「菜单收起了但什么都没读」——与"这一格没登记命中区"逐字节相同。`layoutSchemaMenu` 的行高是 **30dp**（`padding` 2 ＋ `Inset.Top` 2 ⇒ 首格区间 `[4,34)`），既有那条首项闸门用 `+4+17` 只是**碰巧落在首格里**，不是"每格 17"的凭证。补了一条 `查看详情没开` 的断言，让"点到第二格"与"点到第三格"这两种红分得开（见 [[gio-pointer-hit-test-invariant]]）。

**闸门 8 条（全新）＋1 处既有表跟着改**：三层——① 纯函数三张表（`schemaObjectKeyword` 十档、含"序列这一档现在还不该存在"——**这一档随 §6.21.31 补上了，那一行现在写 `SEQUENCE`**；`postgresSourceSQL` 的 oid／无 oid 两半；`mysqlShowCreateSQL` 一句整串）；② **动作层** `loadSchemaSource` 四家各一条（#104 的教训：SQL 生成器有闸门而调用方没分支是测不出来的，必须测调用方）——MSSQL 那条钉 `OBJECT_DEFINITION` ＋ 绑定参数 `sales.trg_audit`，Oracle 那条钉三个 `args`，MySQL 那条同时钉语句与**取回的正文必须等于 `SQL Statement` 那一列**（夹具故意把 `sql_mode` 填成一句"看着就像正文"的值），PG 那条钉 `pg_get_triggerdef(88::oid)`；外加一条未知方言负对照（不报错之外还要断**一条 SQL 都没发**）；③ 接线两条（`handleSchemaMenuAction` 路由＋真 `input.Router` 跨帧点第三项）。既有的 `TestSchemaMenuItemsByObjectKind` 那张表把触发器一行改成三项。

**变异 8 颗，逐条真跑、各归其位**（`execFileSync`，`finally` 还原后逐字节核对、本批闸门复跑全绿）：M1 Oracle 关键字退回 `TABLE` ⇒ 红在 关键字表＋动作层（两颗，说明表与调用方各抓得住）；M2 MySQL 语句退回 `SHOW CREATE TABLE` ⇒ 红在 纯函数＋动作层；M3 不认 `SQL Statement` 列（退回按位置取第 2 列）⇒ **只红动作层**（这是那一条"列名匹配排在兜底之前"的唯一凭证——纯函数只管语句，管不到取列）；M4 无 oid 也照发 `pg_get_triggerdef(0)` ⇒ 红在 PG 生成器；M5 删掉 PG 触发器档 ⇒ 红在 动作层＋生成器；M6 菜单不给源码 ⇒ 红在 菜单表＋点击闸门；M7 动作层没有 `source` 分支 ⇒ 红在 接线＋点击闸门；M8 第三格错登成 `copy` 动作 ⇒ **只红点击闸门**（两张菜单表都只比标签、不比 action id，所以"标签对、动作错"这一种只有真点下去的那颗抓得到）。

**一条口径（写下来免得下一次争论）**：`-run` 的名单必须**现写现核对**——本批第一版名单漏了 `SchemaObjectKeyword`，M1 看起来只红了一颗，实际是两颗。这是「按名字跑子集 ⇒ 漏掉名字不匹配的那几条」这条旧教训的又一次复发（这次漏的是新增闸门自己的名字，不是既有的）。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1081 ＋ SKIP 8 ＝ 1089**（上一档 1073＋8＝1081，净增 8 ＝ 本批新闸门函数数）、一级 297 ＋ 二级 24 ＝ 嵌套 **321**（上一档 317，净增 4 ＝ 动作层那条方言分派的四个子用例）、`sql_query` `ok 89.799s`；`go run ./cmd/themecheck` rc=0，**116 项 PASS / 0 FAIL / 22 图**（图张数按本次运行新写入 temp 的 png 实数，与上一档持平——改的是右键菜单的一项，对象树面板不在离屏夹具里 ⇒ 无新增像素面）。

**未闭合（三条）**：① **实机**——四家的触发器源码在真服务器上各读一次（尤其 MySQL 的 `SQL Statement` 列是否真在那里、PG 按 oid 问是否与 `Desc` 那一列同源、Oracle 对非表触发器会不会报 ORA-31608），见 §10.3 第 ㊳ 组；② **序列那一半另开一笔**（§6.21.31：序列没有"源码"，交付的是从目录列拼出的 `CREATE SEQUENCE`，形状与这一刀不同，所以不并进来。**已随 §6.21.31 落地 ⇒ §6.21 的遗留只读面全清**）；③ **PG 的触发器行右端已经带着 `pg_get_triggerdef` 全文**（§6.21.26 那一列），本笔刻意仍当场重发查询、不读缓存——口径写在 §6.21.30 正文，若将来改成读缓存要连那条「刷新那一刻的快照」的理由一起改。

### 6.21.31 §6.21 遗留只读面第二刀落地记录：序列「查看源码」（四家）（2026-09-28，**未发版**；下一档交付才是 `1.22.0+ui`）

**范围**：§6.21.30 未闭合 ②／§6.21.26 未闭合 ② 的最后半条。**这一笔落地后 §6.21 的遗留只读面全清**（触发器＋序列的「查看源码」都到位）。

**口径先立住（它跟"源码"不是一回事）**：四家里**只有 Oracle 把序列的定义原文存在目录里**（`DBMS_METADATA.GET_DDL('SEQUENCE', …)` 交回一句可重跑的 `CREATE SEQUENCE`）。MSSQL 与 PG 的目录里存的是**参数**（起始值、增量、上下界、缓存、是否循环），没有"原文"这一列 ⇒ 交回给用户的是**从这些列拼出来的一句 `CREATE SEQUENCE`**；MySQL 是第四家而它**没有序列对象**（§6.21.26 连目录都不画），这一家**一条 SQL 都不发**、直接给一句明确的话。拼法只有一条纪律：**目录里读不到那一格就省略子句，不替服务器编一个值**——与 §6.21.27 那三条「翻成人话」的纯函数同一条纪律。所以交回的语句与原脚本可能**写法**不同（`MINVALUE` 没写＝用数据类型的界），但**语义相同**。

**落地**：

- **新文件** `internal/modules/sql_query/schema_sequence_source.go`：`sequenceOptions`（:30，「拼一条 `CREATE SEQUENCE` 需要的全部事实」，与"从哪张目录读"无关的那一层，每格自带"有没有"）→ 纯函数 `createSequenceDDL`（:58）＋ `sequenceQualifiedName`（:91，MSSQL 方括号／PG 一律双引号，与 `postgresRegClass` 同一条引法）→ 两家的目录查询与装载（MSSQL `mssqlSequenceSourceSQL` :114、`loadMSSQLSequenceDefinition` :125；PG `postgresSequenceSourceSQL` :164、`loadPostgresSequenceDefinition` :172）→ `serverInfoOnConn`（:214）。
- **为什么不往 `postgresSourceSQL`／`mysqlShowCreateSQL` 那两张表里各补一档**（那是 §6.21.30 的形状）：那两张表的形状是「生成一句 SQL」，而序列这两家的关键判断在**发与不发**——MySQL 根本没有 `SHOW CREATE SEQUENCE`，PG 的发不发由**能力表**决定。塞进语句生成器就把"一句 SQL 的写法"和"要不要发"混进同一处了。守卫落在调用方：`schema_actions.go:326`（MSSQL）、`:352`（MySQL）、`:367`（PG）。
- **Oracle：仍然只补一个关键字档位**（`view.go:5620` `SchemaSequence → "SEQUENCE"`），走 `loadSchemaSource` 那条通用 GET_DDL 通路，**新查询一句都没写**——与 §6.21.30 的 MSSQL 那一格同形（"这一家不需要新代码"这件事本身要有闸门钉着）。缺这一档的后果也一样：落进 `default` 变成 `'TABLE'`，名字撞上某张表时页签里有内容、状态栏说「已加载完整源码」，用户读到的却是别人的结构。
- **MSSQL 两处会静默出错的形状**：① `sys.sequences` 的数值列是 **`sql_variant`** ⇒ 五格全部 `CAST(… AS bigint)`，不 CAST 驱动交回变体包装、`Scan` 直接报 unsupported Scan；② `is_cyclic`／`is_cached` 是 `bit`，各驱动返回形状不一致 ⇒ 也 CAST 成 `int`，把"这一家交回 bool 还是 int"从依赖里去掉。库名按树上那一格（`node.DatabaseOrPayload()`）限定**三张**目录，与 `loadMSSQLSequencesPage` 同一口径——元数据连接池可能停在别的库上。数据类型只 join `sys.types` 取名字、不带精度：T-SQL 的序列只允许整数族（bigint／int／smallint／tinyint），没有需要精度的档。
- **PG**：`pg_sequence`（10 起才有）全列 NOT NULL 且存的是**生效值** ⇒ 四格数值都直接拼出去；数据类型用 `format_type(q.seqtypid, NULL)`，它交回的 `bigint`／`integer`／`numeric` 正是 `AS` 子句要的写法。**那条 SELECT 里 `seqmax` 排在 `seqmin` 之前**——扫描顺序写反两家都不会报错，界面上是一句看着完全合理的 DDL（`MINVALUE 999`／`MAXVALUE -999`），所以动作层那两条各断**整句文本**。
- **能力表新动作 `capSequenceSource`**（`schema_capability.go:46` 声明、`:176` PG 行＝`info.Major >= 10`）：9.x 的序列参数散在 `pg_class.reloptions` 那个文本数组里，翻法完全不同 ⇒ 做不到就**一条查询都不发**，与 §6.21.27 的声明式分区同口径。MSSQL 不需要这一档：2008／2008R2 根本没有序列对象，树上那一层本身就取不到 ⇒ 入口点不出来。
- **版本必须从手上这条连接读**（`serverInfoOnConn`）。不能用 `ensureServerInfo`：`loadSchemaSource` 开头就 `db.SetMaxOpenConns(1)` 并占着唯一那条连接，再要一条**不是慢，是永远等不到**（自己把自己锁死）。「没探过」与「探过但版本未知」用 `Family` 是否为空串分开判（`detectServerInfo` 无论探到什么都会填 `Family`）；命中缓存 ⇒ 零往返，没探过 ⇒ 在**同一条**连接上补一次往返（用户点一下才有的开销，不是每次展开都多一条查询）并把结论写回缓存。
- **菜单**：序列与触发器同一档（`view.go:5304` `case SchemaTrigger, SchemaSequence:`），三项、源码在末项——首项位置仍是那条右键点击闸门量命中区的依据。四个叶子邻居（列／索引／约束／分区）继续**不给**这一项。

**闸门 8 条全新＋3 处既有断言随行为改**：三层——① **拼装器**：`createSequenceDDL` 八档表（满档、上下界为 NULL⇒省略子句、`NO CACHE`／`CACHE n`／「没读到」三态、负数增量＋循环、`[a]]b].[c]]d]` 转义、无 Schema、数据类型为空）＋ MSSQL 那条目录查询的七处 CAST 与三张限定目录（外加一条「不许退成 `OBJECT_DEFINITION`」）；② **动作层**（#104 那条教训：测调用方，不测生成器）四家各一条——Oracle 钉三个绑定参数 `"SEQUENCE","ORDER_SEQ","SCOTT"`，MSSQL 两条（一条满档、一条专门给 `is_cached = 0`），PG 钉整句 `CREATE SEQUENCE`；MySQL 那条断的是「明确拒绝 ＋ **一条 SQL 都不发**」；③ **版本那一格**两条（缓存命中零查询／未探过恰好一条探测且写回缓存）＋能力表那一条（9.x 报错之外还要断零查询）；④ **接线**两条（序列菜单表 ＋ 真 `input.Router` 跨帧点第三项，落点按 §6.21.30 那条自纠用 30dp 步进，并断「详情弹窗没开」）。既有三处断言（`TestSchemaObjectKeywordCoversSourceKinds`／`TestTriggerMenuCarriesSourceAction`／`TestSchemaMenuItemsByObjectKind` 的序列行）**本来就是钉着"序列还没有源码"写的**，这一笔一起改。

**变异 12 颗，逐条真跑、各归其位**（`execFileSync`、锚点唯一性守卫、`finally` 还原后逐字节核对）：M1 关键字退回 `TABLE` ⇒ 红 关键字表＋动作层；M2 菜单把序列从触发器那一档里摘掉 ⇒ 红四颗（序列菜单表＋`SchemaMenuItemsByObjectKind`＋触发器菜单表＋点击闸门——那一条合并 case 同时是三张表的依据）；M3 MSSQL 没有序列分支（退回 `OBJECT_DEFINITION`）⇒ 只红动作层；M4 MySQL 不拒绝序列 ⇒ 只红 MySQL 那条；M5 PG 不查能力表 ⇒ 只红能力表那条；M6 能力表说 `pg_sequence` 一直都有 ⇒ 同上一颗（两处不同文件、红在同一条闸门＝这条闸门同时盯着「发」与「不发」）；M7 PG 把 `seqmax`／`seqmin` 扫反 ⇒ 只红动作层；M8 MSSQL 把上下界两列扫反 ⇒ 只红动作层；M9 丢掉「明确不缓存」那一档 ⇒ 只红动作层；M10 `serverInfoOnConn` 绕过缓存 ⇒ 红三颗（专用闸门＋能力表那条＋动作层 PG 子用例：`lastCall` 要求"恰好一条查询"，多一条往返在别处也看得见）；M11 `cache_value` 不 CAST ⇒ 只红查询形状那条；M12 没有 Schema 也照拼限定名 ⇒ 只红拼装器表。

**两条本轮教训**：
① **可空列的夹具要「一格有值、一格为空」，两格同形时列序扫反是恒绿的**：MSSQL 那条动作层子用例第一版把 `minimum_value` 与 `maximum_value` 都填 NULL，于是 M8（把这两列扫反）交回的文本与正确版**逐字节相同**——两颗换序变异里只有一颗红。补成"下界有值、上界 NULL"之后 M8 才红，而同一句整句比对照样钉着「NULL ⇒ 省略子句」。这是「两种写法输出相同 ⇒ 断言恒绿，要换判据方向」的又一次复发，这次复发点从"读法"挪到了"夹具"。
② **动的是共享档位，红的是别人的表**：这一批的动作是把序列从「没有源码」那一档挪到「有源码」那一档，而**三处既有闸门就是钉着旧行为写的**（关键字表、两张菜单表）——第一版实跑正是这三条先红。与「动了共享夹具要跑全包」是同一条纪律的反向版本：改共享 case 时，收尾要按全包跑，不能按新闸门的名字跑子集。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go vet` amd64＋386 零告警（两条都直接取退出码、没接管道）、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1089 ＋ SKIP 8 ＝ 1097**（上一档 1081＋8＝1089，净增 8 ＝ 本批新闸门函数数）、一级 309 ＋ 二级 24 ＝ 嵌套 **333**（上一档 297＋24＝321，净增 12 ＝ 拼装器八档 ＋ 动作层四家子用例）、`sql_query` `ok 95.483s`；`go run ./cmd/themecheck` rc=0，**116 项 PASS / 0 FAIL / 22 图**（图张数按本次运行的时间窗内新写入 temp 的 png 实数，与上一档持平——改的是右键菜单的一项加一条目录查询，对象树面板不在离屏夹具里 ⇒ 无新增像素面）。

**未闭合（三条）**：① **实机**——三家各读一个真序列、与服务器自己的脚本比对（MSSQL 对 SSMS 的「编写序列脚本」、PG 对 `\d`／`pg_dump` 的写法、Oracle 看 `GET_DDL('SEQUENCE')` 怎么印 `NOCACHE`／`NOCYCLE`），外加 **PG 9.x 点这一项应当说不清而不发查询**（要真 9.x 才有样本），见 §10.3 第 ㊴ 组；② **PG 9.x 的翻法不做**（`pg_class.reloptions` 那个文本数组，能力表已经挡在那里）；③ **交回的是"读得动"的写法，不是从 `pg_dump`／SSMS 抄的写法**——子句次序与 `AS integer`／`AS int` 这类字面差异是刻意的，一切以目录里的**生效值**为准：原脚本写 `NOCACHE` 而目录里 cache 有值时，交回的是目录那一份。

### 6.25 设置项「对象树每次加载」：把分页那一刀的常量换成档位（2026-09-28 立项并当日落地，**未发版**；待拍三条全部按建议档拍定）

**用户口径（原话）**：「对象资源浏览器中的查看表、视图、函数、存储过程的加载更多，增加上设置，**默认是查全部**，可以设置对应的档位」＋一张现场截图（树里那行 `加载更多…  已加载 400 条`）。

**结论先写**：这不是新增能力——§6.21.22 那一刀（分类文件夹单页 200 ＋ 末尾一行「加载更多…」）已经把机制做完了，这一件是把那个**常量**换成**设置项**，并把默认档从 200 改成「全部」（＝回到分页之前的浏览行为，用户想省取数就自己选小档）。

**取证（三处，都是现成骨架）**：

1. 常量的消费者只有两处：`schemaFirstPage`（`schema_paging.go:177-179`）与 `schemaMorePage`（`:187-189`），两处都已经过能力表 `capLoadMore`（低版本服务器退化成「一次全取」）。
2. 设置项有**完整先例**「默认行数上限 (Row Limit)」：`AppSettings.QueryRowLimit *int`（`appsettings.go:46-48`，指针用来区分「没设置过」与「显式 0」）＋`DefaultQueryRowLimit`／`QueryRowLimitUnlimited`（`:406-412`）＋设置页档位表 `queryRowLimitOptions`（`global_settings.go:310-320`）＋`SetQueryRowLimitChanged(fn)`（`settings/view.go:420-425`）＋shell 接线（`layout/shell.go:151`）＋模块侧 `SetQueryRowLimit`（`sql_query/view.go:784-789`，口径是「已经在跑的不受影响，下一次才按新档」）。这一件照抄这条链路，不另立一套。
3. 影响面（这一件唯一要新写的东西）：改档只对**之后**的展开生效，而树上已经装了一页的分类（`Loaded && HasMore`）会带着旧档的残余留在那儿——不处理的话，用户从 200 改到「全部」之后那些文件夹还挂着「加载更多」，点它还会发一次「从已加载偏移接着取」（在「全部」档下 `page.active()` 为假，会落到「该服务器不支持分页加载」那句**假话**上）。处置见下面第 4 条。

**方案（五处，与「默认行数上限」同形）**：

1. `config`：`SchemaPageLimit *int`（json `schema_page_limit,omitempty`）＋`DefaultSchemaPageLimit = SchemaPageUnlimited = 0`（0 ＝ 全部）＋`EffectiveSchemaPageLimit()`；`WithDefaults` 里补 `nil → DefaultSchemaPageLimit`。
2. 设置页「数据库与查询」组新增一段（紧跟「默认行数上限」之后，同一页）：标题「对象树每次加载 (Object Browser Page)」＋下拉档位＋一句改动口径说明（建议：「改动即时生效：只装了一页的分类会退回未加载，下次展开按新档取；选「全部」时一次取完，大库首次展开会明显变慢」）。
3. 档位表（建议）：`全部（默认）／200 条／500 条／1000 条／5000 条`。
4. `sql_query`：新增 `v.schemaPageLimit`（初始化读 `config.LoadAppSettings().WithDefaults().EffectiveSchemaPageLimit()`，与 `:561` 那条行数上限同形）＋`SetSchemaPageLimit(limit)`；`schemaFirstPage`／`schemaMorePage` 用它替换常量；**改档时把树上 `Loaded && HasMore` 的分类退回未加载**（新函数 `dropPartialPagedBranches()`：`children=nil`、`Loaded=false`、`HasMore=false`、`Count=0`、`Expanded=false` ＋ `invalidateSchemaRows()`；跑在 UI 线程——`SetSchemaPageLimit` 由设置页回调，本来就在 UI 线程）。完整加载过的分类不动（它们与档位无关）。
5. 能力表那条**不动**：`capLoadMore` 为假的服务器即使选了 200 条也一次全取（现状；退化的理由由能力表那一节兜着）。

**闸门计划**：纯函数（档位表 ↔ 值/标签的往返、`EffectiveSchemaPageLimit` 的 nil 与越界值回落）／白盒（`schemaFirstPage`：全部档不 active、200 档 `Limit==200`、能力表为假时仍不 active；`dropPartialPagedBranches`：只退 `HasMore` 的分类、完整加载过的不动、行表作废）／接线（shell 那条回调 ＋ `sql_query` 的 Setter 被调到）／跨帧（设置页下拉换档 ⇒ `sql_query` 侧字段跟着变，可比照 §6.16 那条「改档位不断活会话」的口径写成不碰库的断言）。

**不做**：搜索的命中上限（500）不跟着这一项变——那是「一次搜索最多显示多少条命中」的结果集上限，与「一次取多少行」是两件事（§6.21.18 ⑤ 已按此分开）；也不给四家方言分设档位。

**待拍三条**：① 档位表取哪几档（建议 `全部／200／500／1000／5000`）；② 放在哪一组（建议「数据库与查询」组、紧跟「默认行数上限」之后）；③ 改档时已经装了第一页的分类怎么办（建议**退回未加载**，理由见取证第 3 条；备选是保留现状、只在下次展开生效，代价是那行「加载更多」会挂着但点不动真事）。

**2026-09-28 拍板并落地**：三条待拍全部按建议档拍定（档位 `全部／200／500／1000／5000`、放「数据库与查询」组紧跟「默认行数上限」、改档把只装一页的分类退回未加载），落地记录见 **§6.25.1**。
#### 6.25.1 落地记录（2026-09-28，**未发版**，下一档交付才是 `1.21.0+ui`）

**落地（五处，与「默认行数上限」同形）**：

- `config`：`AppSettings.SchemaPageLimit *int`（json `schema_page_limit`）＋ `SchemaPageLimitUnlimited = 0` ／ `DefaultSchemaPageLimit = SchemaPageLimitUnlimited`（默认档就是「全部」）＋ `EffectiveSchemaPageLimit()`（nil 与负值都回默认）＋ `WithDefaults` 补 nil。
- 设置页「数据库与查询」组新增一段「对象树每次加载 (Object Browser Page)」＋下拉（`schemaPageLimitOptions`：全部／200／500／1000／5000）＋一句改动口径说明；落盘与回灌走 `layoutSchemaPageLimit`（与偏好比对，不跟上一帧下标比）。
- 下发链路照抄现成那条：`SetSchemaPageLimitChanged(fn)`（注册即立即发一次）→ `notifyQuerySettings()` 的第四路 → `shell.go` 接 `queryView.SetSchemaPageLimit`。
- `sql_query`：`v.schemaPageLimitValue`（`NewView` 里从偏好初始化）＋ `schemaPageLimit()` ／ `SetSchemaPageLimit(limit)`；`schemaFirstPage` ／ `schemaMorePage` 用它替换掉原来的常量 `schemaPageSize`——**两个「否则」要分清**：档位为「全部」是用户选的、能力表为假是服务器不支持，但取数形态相同（都是 `schemaPage{}` 一次全取）。常量改名成 `schemaPageDefaultLimit` 并说明它现在是 0。
- **改档时的退树**：`dropPartialPagedBranches()` 把 `Loaded && HasMore` 的分类退回未加载（`children=nil`／`Loaded=false`／`Expanded=false`／`Count=0`／`HasMore=false` ＋ 作废行表），完整加载过的分类不动。不处理的话，从 200 改成「全部」之后那些文件夹还挂着「加载更多」，点它会落到「该服务器不支持分页加载」那句**假话**上（档位为全部时 `page.active()` 为假）。

**闸门 9 条（5 新 ＋ 4 扩改）**：config 1（默认档是全部／显式档位能持久化读回／负值回默认）／settings 4（下拉落盘＋下发 200 与显式 0 两个方向／回灌下拉／档位表往返与越界回落／**Shell 接线扫描**）／sql_query 4（`schemaFirstPage`·`schemaMorePage` 在「默认全部」「选定档位」「能力表为假」三档下的窗口——**这一条是既有闸门扩改的**，原来只测能力表；`SetSchemaPageLimit` 的退树：只退 `Loaded && HasMore`、完整的一支不动、同值早退是空操作（负对照）、两个方向各退一次；另有两条既有端到端闸门改成「先 `SetSchemaPageLimit` 选档再走分页路径」——默认档变了，不选档永远走不到分页那条路）。

**变异 6 颗，逐条真跑、各归其位**：M1 档位读数写死 200 ⇒ 红 2（默认全部失效）；M2 退树不管 `HasMore` ⇒ 红 1（完整加载的一支被误退）；M3 改档不退树 ⇒ 红 1；M4 「全部」那一档的值被写成 200 ⇒ 红 2（落盘与档位表）；M5 Shell 不接线 ⇒ 红 1（接线闸门）；M6 负值档位当 0 ⇒ 红 1（手改文件的 -1 会变成「全部」）。脚本 `finally` 还原后本批闸门复跑全绿。

**§8.3 全量实跑（2026-09-28，Go 1.20.14）**：`gofmt -l internal cmd` 无输出、`go build ./...` 通过、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，top-level **PASS 1043 ＋ SKIP 8 ＝ 1051**（上一档 1037＋8，净增 6 ＝ 本批新闸门函数数：config 1／settings 4／sql_query 1，另有 4 条既有闸门扩改不计入）、一级 293 ＋ 二级 24 ＝ 嵌套 **317**（不变）、`sql_query` `ok 169.409s`、`settings` `ok 28.610s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（设置页那一行在「数据库与查询」组里，离屏夹具不渲染该页 ⇒ 无像素面）。

**未闭合（两条）**：① **实机**——设置页那一行与改档后的树行为只在进程内验过（见 §10.3 第 ㉝ 组）；② 默认「全部」意味着**大库首次展开会一次把几千行搬回来**（这正是 §6.21.22 当初引入分页要治的那件事），本件把「要不要治」交回给用户；现场若在大库上感到卡，就是选小档的信号。
---

## 八、构建与测试

### 8.1 构建环境

- Go 1.20.14（本机路径示例 `~/sdk/go1.20/bin`）
- `build.ps1` 会拒绝非 1.20 工具链；若系统默认 Go 更高，需前置 PATH 并设 `GOTOOLCHAIN=local`，否则会自动下载 1.21+ 破坏 Win7 基线
- 依赖代理：`GOPROXY=https://goproxy.cn,direct`
- Windows 交叉编译：`GOOS=windows CGO_ENABLED=0`

### 8.2 构建命令

PowerShell（Windows）：

```powershell
.\build.ps1
```

Bash（Linux / macOS 交叉编译）：

```bash
./build.sh
```

产物：

- `bin/DbOpsStudio.exe`：Windows x64 GUI 子系统
- `bin/DbOpsStudio-x86.exe`：Windows x86 GUI 子系统

构建脚本固定使用 `-H windowsgui`，生成的程序不会自动打开控制台窗口；不要使用不带该参数的手工 `go build` 结果作为交付文件。

### 8.3 验证命令

```bash
gofmt -l .                                   # 应无输出（vendor 除外）
go test ./internal/... -count=1
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./internal/... ./cmd/...
GOOS=windows GOARCH=386  CGO_ENABLED=0 go vet ./internal/... ./cmd/...
go run ./cmd/themecheck                      # UI 像素回归闸门，见 6.7

# 实机闸门（默认全 SKIP，需要有能连上的库；见 8.3 说明与 10.3）
DBOPS_LIVE=mssql go test ./internal/modules/sql_query -run TestLive -count=1 -v
```

**在沙箱/受限环境里跑闸门（2026-09-23 实测）**：`theme.New()` 把字体索引缓存建在
`%APPDATA%\DBOpsStudio2026\font-cache`，`config` 也读写同一个目录。该目录不可写时 Gio 的字体扫描会退化，
症状是**文字仍参与排版、但字宽测量塌成 0**：`datagrid_autofit_test.go` 一批断言报「列宽卡在下限 56」、
`wrap_test.go` 报「宽度不随文本增长: [31 31]」、`themecheck` 的 `af-edge` / `sort-ink` / `chain-wait`
三项 FAIL、`home` 的点击扫描找不到动作。**这不是产品缺陷**——把 `%APPDATA%` 指到一个可写目录再跑，
同一批用例立刻全绿，也是本轮闸门结论的取证方式。

**`git checkout -- <文件>` 之后 `gofmt -l` 会假报（2026-09-24 实测）**：本副本 `core.autocrlf=true`，
还原出来的工作区文件带 CRLF，而入库的是 LF——`gofmt` 把 CRLF 当未格式化，于是 `gofmt -l internal cmd`
点名那个文件，可 `git diff` 是空的（内容一字未改）。做负对照时「改坏→跑测试→`git checkout` 还原」
是最省事的收尾，还原完必须补一句 `gofmt -w <文件>` 再看闸门，否则 8.3 第一道就红。

当前结果（2026-09-26，副本 Phase 6 + 输入法修复 + 结果集自适应列宽 + 对象树展开保持 + 动作控件回车重复触发
+ DataGrid 列排序 + SelectBox 下拉键盘导航 + 列表行三态统一 + 查询默认行数上限 + 撤掉结果集分页条
+ 结果框收起按钮图标化 + 标签浮层行内关闭 + 执行存储过程图形弹窗 + 排序箭头预留 + 结果集选中格并入主题选中档
+ SSH 终端多会话标签页 + SSH 终端 ANSI 配色分档 + SFTP 面板重排与批量传输 + 终端本地着色
+ 工作台按原型 `view-bench` 重构 + 工作台七项验收里可代码化的一半 + 网格单元格悬停档与逻辑读热力条
+ DataGrid 列筛选 + 第三级文字墨色抬档 + 抬档副作用的连带修复与四级墨色阶梯
+ SQL 查询六条「反馈与刷新」缺陷 + 下拉点外部不收起 + **PostgreSQL 接入 V1** + **网格选中格失焦即清除**
+ **PostgreSQL 落地后 review 补的两处静默缺陷** + **PG 查看源码断链修复与右键菜单支持面收口**
+ **PG 对象树补「数据库」层与页签作用域拆两格** + **两处跟踪页「导出」下拉收进 `components.ActionMenu`**
+ **SQL 跟踪工具栏「主机名」文本框换成「本机」勾选框** + **SQL 跟踪「高级筛选」面板挪到按钮下方并接上整窗收起**
+ **SQL 跟踪的目标库下拉接上真条件（候选取自留存事件）** + **勾选框／开关周围那一圈背景撤掉（两轮，见 6.6.5／6.6.5-b）**
+ **定高输入框纵向内缩吃掉拉丁降部（见 3.10.4）**
+ 退出时关闭所有连接（§6.15）+ 监控采集间隔（§6.16）+ 存储与日志（§6.17）+ 共享配置的两道写入防护（§6.22，
这两批只新增行为闸门、**没有新增像素面**，所以计数沿用 110）
+ **页签级执行状态搬家与页签忙点（§6.20.3）** + **补全／格式化的方言轴（§6.20.4：这一批只改字符串内容与候选取词，
**没有新增像素面**，所以 themecheck 计数沿用 116 项／22 图，实跑复核过）** + **多结果集导航补齐（§6.20.5：
下拉／"上一个"／Alt 键位／来源语句，导出口径不变；这一批同样**没有新增像素面**——离屏渲染里 SQL 查询模块停在空页、
结果条带不在屏上，新控件改不动计数，116 项／22 图是**重跑实测**得到的）** + **执行计划一键入口（§6.20.6：
第一批收尾那一笔，MySQL/PG 走不带 `ANALYZE` 的 `EXPLAIN`、MSSQL 走会话级 `SET SHOWPLAN_TEXT`、Oracle 明确拒绝；
新增的是**一颗工具栏图标按钮＋一个 310 行的接入口文件**，像素计数仍 116／22——这次连"为什么不动"都查清了：
那颗按钮长在 `layoutSQLToolbar`，而整条工具栏在 `len(v.pages)==0` 时不排版（`view.go:3500-3503`），
themecheck 恰好停在空态 ⇒ 它不在屏上。图张数按"本次运行新写入 temp 的 png 数"实数得到 22，不是照抄）**
+ **结果网格表头右键「复制列名」（§6.18：净增 10 条交互闸门（`datagrid_header_menu_test.go`）、三条既有断言改名并加一跳，
像素计数仍 116／22——但这一批**改动了 themecheck 的交互链路**：筛选夹具原来右键一步到面板，现在要再点一次菜单行，
不补那一跳 `filter-band`/`filter-w`/`filter-panel`/`filter-row1-gone` 四条立刻红（改前实测红过，见 §6.18.7）**）
+ **SQL 快捷输入模板与缩写展开（§6.19：净增 16 条闸门，新文件 `snippets_test.go` 738 行，本包 PASS 205→221、
全仓 top-level（PASS+SKIP）764→780；§6.19.5 那三条负对照逐条改源真跑红再还原，红输出实录见 §6.19.7；
像素计数仍 116／22——弹窗、卡片、下拉、表格行、按钮全是既有 token，而入口那颗与 §6.20.6 那颗同生死：
`len(v.pages)==0` 时整条工具栏不排版（`view.go:3554-3557`），themecheck 恰好停在空态，所以它不在屏上）**
+ **查询超时档（§6.20.7：第二批①，净增 18 条闸门——`sql_query` 221→232、settings 60→66、config 45→46、
全仓 top-level（PASS+SKIP）780→798；19 处负对照本轮逐条改源真跑、红输出原样抄进 §6.20.7 那张表，
另有**三条变异实测全绿**（撤 `watchdog.Stop()`、把默认档写成 `config.DefaultQueryTimeoutSec`、撤 `WithDefaults` 补 nil）
并且各自记了为什么——前两条是"另一道防御完全掩盖"与"那条断言会退化成恒绿废话"，不是没测；
像素计数仍 116／22、图 22 张（本次运行新写入 temp 的 png 实数，23 个新文件里剔一张上一轮留的 `marker.png` 标记）——
这一族一个新控件都没加，屏幕上多的只有状态栏那一句，而它在空态里同样不排版**
+ **页签保持连接（§6.20.8：第二批②，净增 35 条闸门——`sql_query` 232→261、settings 66→71、config 46→47、
全仓 top-level（PASS+SKIP）798→833；三层为纯函数 6／白盒 12／跨帧点击链路 17。25 处变异本轮逐条改源真跑、
**24 处红**且红输出原样抄进 §6.20.8 那张表，**一处实测全绿并如实记下**：`matches` 里摘掉 `driver` 那一项仍然全绿，
因为驱动已经在 DSN 摘要里，那条子句被前一项涵盖，它留着只是最便宜的一次比较，**不能**再被叙述成一条独立护栏。
另有一条变异（回收器不重挂计时器）实测同样全绿，因此那一行**直接删掉**而不是留恒绿闸门，因果见 §6.20.8；
像素计数仍 116／22、图 22 张——这一族屏幕上新增的只有工具栏那一格会话编号与设置树里那一行：
前者在 `len(v.pages)==0` 的空态里不排版（与 §6.20.6／§6.19 那两颗按钮同生死），
后者结构上碰不到（§6.20.7 的 N19 已量过：删掉树里那一行既有闸门全绿）**
+ **事务模式（§6.20.9：第二批③，净增 19 条闸门——`sql_query` 261→280、settings 71→71、config 47→47
（这一批一个新设置项都没加，它吃的是 §6.20.8 那档「页签保持连接」），全仓 top-level（PASS+SKIP）833→852；
三层为纯函数 3／白盒与资源 11／跨帧点击链路 5。11 处变异逐条改源真跑、**10 处红**且红输出原样抄进 §6.20.9 那张表，
**一处实测全绿并如实记下**：M10 撤掉 `beginTx` 里那句 `idle.Stop()` 后 21 条 PASS 一条都不红——这一族唯一挡得住回收的
防御是 `reap` 里那句「带事务的连接让路」，它自己已有 M3 的红字护栏，所以 M10 的绿是「同一条不变量被钉了两次」而不是没测到，
`reap` 与 `TestReaperSkipsTxSession` 两处原来写着「两道各自独立的防御」的注释已按这条改写；
像素计数仍 116／22、图 22 张——这一批新增的只有工具栏那排三颗按钮，而它们在 `len(v.pages)==0` 的空态里不排版。
**但这三颗的排布恰恰是本项唯一没有闸门的部分**（真机才判得），缺口记在 §10.3 同日条目**：
`go1.20` 下 `gofmt -l` 无输出；
`go test ./internal/... -count=1`
全部 `ok`（config / api_client / home / mssql_profiler / oracle_profiler / settings / sql_query /
ssh_terminal / textformat / components / layout / theme / version / diagnostics / cmd/studio，共 15 个包
（`internal/diagnostics` 到 §6.17 才有测试文件，此前那一份清单是 14 个包）；
amd64 与 386 的 `go vet` 零告警（两条都实测 exit 0）；
`cmd/themecheck` 116 项像素断言全 PASS、0 FAIL，输出 22 张截图（**§6.20.5 与 §6.20.6 两批净增 0 项／0 图**，
116／22 这一档自 §6.20.3 起未变，两批都是重跑实测；那 6 项／1 图全是 §6.20.3 那颗页签忙点：
深浅两板各 2 项——`busy-<板>:dot` 圆点跨 x∈[625,628] 且实心像素落在 4–8、`busy-<板>:idle` 静止那一行品牌色像素=0，
再加蓝绿互换的 `busy-<板>:dot-accent` 2 项，新图 `tab-busy-dot.png` 只在深色板落盘。判据按**整行 span**而不是固定坐标点，因为 `components.Chip` 把内容画满传入的约束宽度
却只回报自然宽度，"第几颗的第几像素"这类坐标不可靠，见 §6.20.3 末尾那条坑记。上一轮的 9 项全是 3.10.4 那一族：`field-ink` 七档缩放
＋ `field-ink-ctl` 两条负对照，它们**只采样不落盘** ⇒ 图张数与上一档是同一批文件；再上一轮的 8 项／2 图是 6.6.5 那一圈背景：
每模式 4 项——`:drawn` 正对照加 `ring-hover`／`ring-focus`／`ring-uncheck` 三条，深浅两板共 8 项；
图是 `checkbox-hover.png`／`checkbox-checked.png`，第一轮那两张 `checkbox-halo-on/off.png` 已不再产出；
其余 101 项一字未变，`af-edge` 那几条采的是线色、`sort-ink` 走色相主导判据，都不受影响）。`internal/ui/theme` 里另有一组
**色板级闸门**（4 条断言 + 1 条源码扫描，清单与判据见 3.21/3.22）：除取值对比度外还覆盖半透明主色选区底、
「主色墨必须比灰档更醒目」与「禁用墨必须明显更弱」两条层次不变量，并用源码扫描禁止文字墨色取 `ColorPrimary`
——色板闸门只看取值、看不见「哪个 token 用在哪」，那正是本轮语义错而取值全达标的盲区。其中结果网格的 24 项（`*-cell-sel`/`*-cell-right`/
`*-cell-rest` + `*-cell-hover`/`*-cell-hover-right`/`*-cell-hover-below` × 深浅两板 × 蓝绿两强调色）用进程内
`input.Router` 真的把指针停到格上、再点一格，逐档采样，页签胶囊的 10 项
（`tab-<板>:sel`/`:hover`/`:idle`/`:tiers` + `:sel-accent`）同样先登记命中区再停指针，见 3.12；
列筛选那 9 项（`filter-band`/`filter-band-r`/`filter-band-off`/`filter-w`/`filter-panel`/`filter-panel-off`/
`filter-row1-seed`/`filter-row1-gone`/`filter-row0-kept`）走的是同一手法且**同一夹具跑两帧**——静止帧与
「右键表头 → 逐字打 `wal`」帧，四条负对照全在静止帧那一侧，见 6.10 第 8 小节。窗口切换的原生几何回归
（`go test gioui.org/app`、`TestNativeWindowTransitions`）仍按第 6.1 节说明单独执行。
`internal/ui/layout/shell_nav_test.go` 用真实 `input.Router` 注入指针事件，回归「点击导航必切换模块」
与「任一模块激活时 8 个导航项均可命中」，是交互层缺陷（命中区遮挡）的唯一自动闸门。
`internal/ui/components/select_box_focus_test.go` 同样走真实路由器，回归「展开下拉框必须从编辑器手里
接管键盘焦点」，是输入法残留（B 项修复）的闸门。
`internal/ui/components/select_box_nav_test.go`（9 条，含 1 条纯函数表驱动）锁住 3.10.1 的语义：方向键只动
高亮不动值（`OnChange` 计数为 0）、`Return`/`Enter`/`Space` 三档都能提交、端点不循环且 Home/End 直跳、
Esc 保值并交还焦点、展开高亮当前值、**鼠标移入改高亮而停驻不抢回键盘的高亮**、行点击仍落定数据下标、
视口已知时收口滚动而视口未知（离屏夹具）时保持不限。夹具 `router_harness_test.go` 新增 `pressKey`。
`internal/ui/components/select_box_dismiss_test.go`（5 条）锁住 3.23 那块收起命中区：带子内空白作正对照、带子以下的空白、
带子以下的不透明按钮、垂出带子的选项行仍能落定且不穿透到下面那颗按钮、点卡片自己的内衬不收起。夹具**必须**复刻
「工具栏 Band + 下面的正文区」，裸 Flex 没有容器重放那道裁剪，用例会在界面照坏的情况下全绿。
`internal/ui/components/action_menu_test.go`（8 条）与两页各一份 `export_menu_test.go`（2＋2 条）锁住 6.6.1：
组件层钉「弹层画在带子以下且那一行真能落定」「带子内/带子下/正文按钮三处按下都收起」「点卡片自己的内衬不收起」
「弹层覆盖到的位置不得穿透点着下面的按钮」，另两条把**行的底色档位**钉死（两套色板 × 深浅各自断「划过那行 =
`OptionVisual(true,false)` 选中档」且「不得等于 `ColorHoverControl`」，邻行回到静止档），这条必须读 `rowBgs`
而不是只调 `actionMenuRowVisual`——否则改坏 `layoutRow` 里那次传参仍然全绿。模块层那两条走**视图自己的**
`input.Router`：按命中区扫出「导出」按钮、展开后把指针移开、点在带子里的空白与正文网格上各收起一次且
** `%TEMP%` 里没有新文件**，另一条从真的那一行落定后断文件后缀与状态行。夹具同样复刻「工具栏 Band + 正文区」，
且**不能**用 `t.TempDir()`（诊断日志句柄不关，Windows 清理必失败，见 6.6.1 末段）。
`internal/modules/mssql_profiler/host_filter_test.go`（4 条 / 14 个采样点）锁住 6.6.2：`hostFilters` 那张
5 行表钉「勾『本机』又手填主机名」时**不得变成必空合取**，`Match` 那张 7 行表 + 2 条例外钉匹配口径
（采样点挑在子串口径与纯相等口径**分岔**的那三行：FQDN、XEvents 的 NUL/零宽填充、撞前缀的别机），
交互 2 条走视图自己的 `input.Router` 跨帧点击，钉「屏幕上真有一颗点得到的勾选框」与「点下去真的换了
可见行」。承载扫描的 `reveal(name, hovered)` 是 6.6.1 那份 `revealExport` 泛化来的，与 `export_menu_test.go`
共用同一套「工具栏 Band + 正文区」夹具（`toolbarHarness`）。
`internal/modules/mssql_profiler/advanced_panel_test.go`（9 条）锁住 6.6.3，与上面那份**共用同一个夹具**。
判据的取舍写在文件头：落点用「按钮那一列、带子以下点一下，『程序名』真接到焦点」（画在窗口右沿时
这一句就是报回的第一句），水平对齐另开一条用**两次悬停扫描求差**钉死在卡片左内衬 12dp 上——
±30px 的落点扫描对 9px 的偏移是瞎的，这条闸门就是为那个 9px 补出来的；收起分带子里/带子以下两个落点，
内衬那条探针先用悬停反验再点，弹层里两颗按钮各有一条真点击（「应用」要生效并收起、「取消」只收起）。
最后一条是**推导的收据**：面板那块命中区必须在铺内容之前登记，所以尺寸只能由常量算，
于是用例把常量与卡片这一帧真铺出来的尺寸对账。**它的前一版是恒绿的**，因为那时弹层高度被钉成
`Min==Max==那个常量`，比的是同一个数自己（6.6.3 对照 E）。
`internal/modules/mssql_profiler/target_db_test.go`（8 条）锁住 6.6.4，**仍共用同一份 `toolbarHarness`**。
判分层 3 条：`databaseOptions` 那张 6 行表钉「第 0 项恒为哨兵」「大小写同名只留第一次出现的拼写」「空库名
不入列」「中文库名按**码位**定序」——最后这条的期望值我第一版按拼音写，红了才发现 `归`(U+5F52) 排在 `登`(U+767B)
之前，于是把「刻意不做 collate」写进注释与用例名，免得下一个人当 bug 改回去；`databaseMatch` 那张 8 行表 +
1 条与「高级筛选」库名的合取，钉的是「选哨兵放行一切」与**不**豁免空库名事件（与 `localMachineMatch` 的
豁免正相反，那一档豁免是为了不把死锁图凭空筛没）。**只有 1 条走完整真点击链**
（`TestMSSQLTargetDBOptionsFollowEventsAndClick`：候选真的跟着留存事件出现、真点开下拉、真点弹层那一行、
可见行真的换掉）；另 4 条走同一份夹具但**按状态语义逐帧驱动**（直接改 `v.Events`／`TargetDB.Selected`／
`Clear.OnClick()` 再 `h.frame()`），分别钉「新库插到前面时**按名字**保住已选」「库消失后落回哨兵」
「候选没变时不重排（比 `Options` 的切片指针）」「正在过滤的库被裁掉时**同一帧** healed」——这四件事的课题是
重建与恢复，不是点得着与否，多写三份点击扫描只会让夹具的左边界一漂就全红。为那根点击扫描在
`components.SelectBox` 上加了只读访问器 `Clicked()`（`select_box.go:103`，与 `Button.Clicked()` 同形）
——测试要能扫出自己的命中区，否则只能猜坐标；**不许**在 `Layout` 之前调 `Clicked(gtx)`，那会排空事件、下拉就再也打不开。
「不重排」那条（`TestMSSQLTargetDBRebuildIsCheap`）靠的是 `sameOptions` 与 `rowsDirty` 两道闸；它顺带
暴露了本轮最贵的一条顺序不变量：`refreshRows` 会**清掉** `rowsDirty`，所以 `syncTargetDatabases()` 必须排在
`refreshRows()` **之前**——挪到之后不是「晚一帧」，是永远不跑（7 处负对照里的 N7，见 6.6.4）。
`pickTargetDatabase` 那根探针从主框下沿逐点扫到弹层末行，且开头一条防恒绿断言：还没点值就已经是目标库时
直接报「夹具没铺好」。
`internal/ui/components/button_key_activation_test.go` 回归「鼠标点过一次动作控件后，回车不得再触发它」
（Chip/Button 各一条），并反向锁住「焦点经 `FocusCmd` 落到控件时回车仍要触发」，防止修复顺手废掉键盘激活；
SQL 查询侧由 `TestNewPageHandsFocusToEditor` 锁住「新建页签后焦点落在该页编辑器上」。
`focus_home_test.go`（2 条）锁住 3.13 的归还语义：点过动作控件后焦点要回到**最近**持焦的输入框且不再留在按钮上，
从不持焦的输入框即便排在持焦者之后也不得成为归还目标。
`components/checkbox_focus_test.go`（4 条）是同一族归还语义在**勾选框与开关**上的那份：勾选框／开关点完
之后焦点留在自己身上，而 vendored material 把「持焦」与「悬停」合成同一个 bool 去落笔，图标底下一圈椭圆
因此常驻（见 6.6.5）。三条走 `routerHarness` 真点击／真按键，命中点由 `reveal` 扫 `b.Hovered()` 得出不写死
坐标；第四条 `TestNoRawCheckableCallSites` 是**走全仓库源码的绕过即红扫描**（跳过 `third_party`/`bin`/`vendor`/
`.git` 与非测试文件，只放行封装点 `components/checkbox.go`），因为新增一处裸 `material.CheckBox(` 不会让前三条
里的任何一条变红——「程序里所有的」这四个字只有这一条能钉住。**第二轮之后这一条的角色变了**：那一圈由
封装自己撤掉（不再调 material 排版），焦点归还管的是回车重复点击，所以这四条钉的是「没退回 material」与
「归还仍然在」，画没画由 `cmd/themecheck` 的 8 项 halo 断言钉；封装自己已不含 `material.CheckBox(`，扫描认的
仍是那两条调用式（见 6.6.5-b 末段）。
`mssql_profiler/checkable_focus_test.go`（2 条）在同一件事上补**真视图**那一遍：按命中区扫出跟踪工具栏里的
「滚屏」「本机」各点一次，断言值翻了、指针仍在框上、焦点不留在勾选框上——那两颗先被 `NaturalWidths`
（`gtx.Disabled()` 下排版）量过一遍，只有走视图自己的 `Layout` 才证得明测量那一遍不翻值也不抢焦点。
`internal/ui/components/router_harness_test.go` 是上述交互用例与列宽拖动用例共用的逐帧事件夹具（`frame`/`click`/
`dragHorizontal`/`rightClick`/`waitFocus`/`typeText`）。**SQL 查询的「反馈与刷新」六条闸门**落在两处：
`internal/modules/sql_query/execution_feedback_test.go`（8 条：截断标记走一帧排版、影响行数文案 5 档、
方言标签跟随连接、状态带左右两段、两个结果页签的选中态派生、XLS 转义、导出重名追加编号，
以及**点导出的整条链**——真实点击、文件真的落盘、页脚仍与行数统计同时给出、连点两次都要有反应）与
`schema_refresh.go` 的四条纯逻辑闸门（路径归一化、展开清单口径、原地刷新记下展开分支、失效分支收尾），
逐条负对照见 6.3.6。自适应列宽的闸门在 `datagrid_autofit_test.go`（15 条）：测量、上下限夹取、指纹重算、
等长但字形宽窄不同的内容必须重测、热力条列、内容宽度、采样预算分摊与拖拽钉死宽度各一条，
`TestSortableAutoColumnReservesSortArrow` 锁住 3.7 的箭头预留——断「列宽 − 内缩 − 箭头 ≥ 标题实测宽」，
并断可排序列恰比同标题的不可排序列宽出一格箭头（多留少留都算失败），另加 `cmd/themecheck` 的 `af-edge`——按表头分隔线右端像素
核对「固定 40 + 下限 56 + 上限 280」的落位，不依赖字体度量。
`internal/ui/components/datagrid_hover_test.go`（5 条）与 `heat_cell_test.go`（2 条）锁住 3.7 的网格三档与热力条判定：
前者用同一个 `routerHarness` 断「进格才亮、只亮一格、移走即退、选中压过悬停、排序后跟着屏幕位置、
挂了 `OnRowClick` 的表格级恒为静止」，后者断 `heatFill` 的地板值/半格告警/满格/超量程夹取/无量程空条与跨预设口径。
`mssql_profiler/heat_test.go`（2 条）把 `ReadsHeat.Warn` 钉成 `FilterState` 默认阈值本身、把「逻辑读」列宽钉成
「装得下条 + 与耗时列同宽」。四道闸门逐条做过负对照（撤掉被测行为必须变红），过程见 6.9 第 6 小节。
折行原语的闸门在 `wrap_test.go`（5 条）：装箱表驱动、`avail` 1..700 全扫断「不丢控件且每行塞得下」、
测量额度与父约束无关、测量轮不消费点击、测量轮不翻转布尔态；接线侧在 `mssql_profiler/filter_layout_test.go`（4 条），
按窗口宽度逐 10px 扫 700→2400 断 `avail > 0`、每行不越额度、控件总数不变、窄窗口确实发生折行，并断色带高度随行数线性增长。
`TestPlanFiltersCachesMeasurement` 双向锁 3.15 的缓存：同输入连打五帧只量一次，改 chip 文本/目标库文本/窗口宽度各恰好多量一次。
内存取证的闸门在 `internal/ui/layout/shell_test.go`（`TestSnapshotMemoryAttribution`、`TestSampleRuntimeMemoryWritesLine`）
与 `mssql_profiler/engine_test.go`（`TestRingRetainedBytesCoversHeldSlots`）：三个大 holder 必须出现在归属串里、未实现
`MemoryView` 的模块不得混入、那一行必须真的落盘且字段齐全、环形队列的驻留量随槽位覆盖才回落（见 3.16）。
堆画像与「结果集只存一份索引」的闸门在 `shell_test.go`（`TestWriteHeapProfileIfNeededIsGated` 六步表驱动 +
`TestHeapProfilesOffByDefault`）与 `sql_query/view_test.go`（`TestApplyResultStoresCellsOnce`、
`TestSnapshotExportPageSharesCellSlices`，见 3.17）。
字体回退的闸门在 `theme/preferences_test.go`（`TestTypefaceWithCJKFallback`：五条表驱动 + 一条设置往返，
锁住「只追加不替换」「可重复调用不叠加」与「兜底名必须带 UI」，见 3.18）。
查询行数熔断的闸门 8 条：`sql_query/executor_test.go` 的 `TestReadSQLResultStopsReadingAtRowLimit`
（五档表驱动，fake 驱动另记「真正交出的行数」，锁住熔断发生在读取阶段而非读完再丢）、
`sql_query/view_test.go` 的 `TestApplyResultMarksTruncatedInTabLabel` 与 `TestNewViewUsesPersistedRowLimit`、
`config/appsettings_test.go` 的 `TestQueryRowLimitDistinguishesUnlimitedFromUnset`（「不限」与「没设置过」
必须是两个取值，保存重载不丢）、`settings/query_row_limit_test.go` 四条（下发+持久化、外部改动回灌档位、
新页可完整布局、档位映射往返），见 3.19。
排序的闸门在 `datagrid_sort_test.go`（8 条）：置换表不得改写 `Rows`、三态循环、流式追加重排、
排序后的视图→数据映射（含越界行号返回 -1）、比较规则表驱动（千分位/单位/日期串/数字与文本混排）；
另有两条走真实 `input.Router` 的交互断言——「拖动列宽不得顺手翻排序」（含 4 个列边界坐标）、
「降序下行点击仍回报原始下标且选中态落在原行」，以及 `cmd/themecheck` 的 `sort-ink` 像素断言。
列筛选的闸门在 `datagrid_filter_test.go`（12 条纯函数与状态）与 `datagrid_filter_click_test.go`（13 条交互）：
前者表驱动锁 `normalizeQuery`（首尾空白、千分位逗号、只折 ASCII 的边界，含 `ROBÔ`→`robÔ` 这类同串内混折）、
`matchCellFold`（`1,240` 命中 `1240` 而 `1240.0` 不命中 `12400`）、置换的视图→数据映射、流式进出行、多列之间是「与」、
先筛后排与排序复合、`FilterSummary` 文案、**命中 0 行必须装一块非 nil 的空置换**；后者一律走进程内 `input.Router`：
右键 / 左键 / 不可筛列三种按下分开断（右键那一条同时负对照「没翻排序、没调列宽」）、面板内点击不收面板、
点面板外收起而条件保留、`Enter` 与 `Esc` 都只收不清、两颗「清除」按 `k>1` 才出现（坐标由命中区扫出）、
被筛掉的选中行不 panic，以及**开面板前后 `columnPixelWidths` 逐列相等**这一条「标记不占宽」的直接证据。
七处「改坏即红」的负对照逐条做过，对应关系列在 6.10 第 8 小节的表里。
分页条已于 2026-09-22 整体删除，对应的 4 条分页闸门与 `pager-line`/`pager-bg`/`pager-sum` 三条像素断言
一并撤掉（见 3.20），`themecheck` 由 40 项降到 37 项。
标签浮层行内关闭的闸门在 `sql_query/tab_overflow_test.go`（新增 2 条，共 7 条）：
`TestTabOverflowCloseRemovesThatTabOnly` 用真实跨帧点击关掉第 2 行，同时断言 `activePage` 不变
（父子命中区不互斥时这里是 0→1，见 3.9）、浮层仍开着、`pageChips` 里不留脏 chip；
`TestTabOverflowCloseWithUnsavedSQLAsksConfirm` 断有内容的页签点「×」先弹确认、页签不掉、浮层当帧撤。
夹具的 `revealClose` 从浮层右边缘往左扫命中点，并断该点落在右端 40px 内——「×」被 `Flexed` 的
回报宽度拽回文字后面时（3.9 那条 Flex 不变量）这条会立刻失败。结果框收起/展开按钮改成图标后，
`result_panel_test.go` 原先比 `Label` 的两条断言改成比 `Icon`（展开态 `chevron-down`、收起态
`chevron-up`），命中扫描与条带下移/比例保持的断言一字未动。
执行存储过程弹窗的闸门在 `sql_query/exec_procedure_test.go`：脚本层逐字节比对三家方言的完整输出（含 MSSQL 的
OUT `SELECT` 必须排在批处理最后、MySQL 的会话变量别名与 `INOUT` 的 `SET` 前置、Oracle 的绑定槽位与方向），
UI 层 4 条走真实 `input.Router` 的跨帧点击（行内「×」只删自己那一行、元数据行的「×」点不到、执行中 Esc 不关窗、
卡片右缘控件不出框），可点坐标一律由命中区扫出。
**实机闸门**在 `sql_query/exec_procedure_live_test.go`（见 10.3）：真连数据库、建探针过程、走弹窗同一条
`runProcedureCall` 路径执行、核对 OUT 回读与目录形参方向，再删掉过程。默认三条全 SKIP，`DBOPS_LIVE` 既当开关
也当白名单（`mssql,mysql` 只放行点到的方言；`all` 全放行）。探针落点：MSSQL 固定 `tempdb`，MySQL 用配置里的库，
Oracle 用登录用户自己的 schema，都能被 `DBOPS_LIVE_DATABASE` 覆盖；建之前先容忍失败地 `DROP`，所以中途被打断
留下的残渣下次会自己收掉。**这条闸门是单元测试抓不到的两处缺陷唯一的网**（见 6.3.5 末尾）。
列表行三态的闸门分两层：`select_box_popup_test.go` 的 `TestOptionVisualRowsDistinguishable` 与
`TestOptionVisualSelectedIsThemePrimary` 纯函数断言（三档两两 ≥16 通道、选中档必须取自主色且不得等于
`SecondaryContainer`），`cmd/themecheck` 的 `dropdownLadderShots` 则合成真实指针事件，把展开后的下拉渲染成像素，
深浅各 5 项断静止/悬停/选中与「底色跟指针换行、上一行退档」，机制见 3.12。
SSH 多会话的闸门在 `ssh_terminal/workspace_test.go`（11 条，见 6.5.2）：新开页、点页签切会话、页签「×」只关
那一页、关掉最后一页补空白页、「+」开空白页、选已知主机只切不重复开、后台页收通道、工具栏徽章不再有「×」。
可点坐标一律由命中区扫出（`revealHit` 逐像素 `pointer.Move` 找第一个 `chip.Clicked().Hovered()` 为真的点），
选主机则用 `pickHost` 先写 `Selected` 再调 `OnChange`——真实 `SelectBox.choose` 就是这个顺序，只调回调复现不出
「选择器还指着另一台」这个状态，第一版就是因此假通过。「这一页已经停机」不能断言 `engine == nil`（拨号被拒也会
把引擎置空），改断已关掉的页不再被 `pumpAsync` 轮询（它的 `stateCh` 里留着最后一帧那条）。
ANSI 配色的闸门在 `ssh_terminal/palette_test.go`（7 条）+ 网格 2 条 + 视图 1 条，见 6.5.3：断的是**对比度**而不是
像素——浅档每个正文槽位对 `theme.LightPalette().TerminalSurface` 实测 ≥4.0（真去采一小撮抗锯齿笔画会被 3.12 那条
「小字号文字不能要求 token 精确色」绊住，而断在 token 上反而更强），深档保留原有的 ≥4.5 基线，两档在 16-255 逐索引
相等（切档不得改写脚本里的 `38;5;n`），加粗方向随档（浅档必须压暗），换档要把已写进网格的 0-15 搬过去而 256 色
不许跟着动。`view_test.go` 那条按「三种终端背景设置 × 两种 UI 主题」验档位，覆盖 `follow` 唯一会两边都变的情形。

SFTP 面板的闸门在 `ssh_terminal/sftp_browse_test.go`（19 条）+ `sftp_engine_test.go` 新增 3 条，见 6.5.4：
14 条纯函数（排序 6 组合且目录恒在前、过滤与选择集收敛、修饰键多选、全选跳过 `..`、摘要与删除确认措辞、
排序翻转且不发网络、路径分段、面包屑装箱、日期三档、传输读数、换项排空、远端上传避让、`deleteOrder`、
`localTreeSize`、`joinRemote`），5 条走真实 `input.Router` 的跨帧点击（动作栏位置、上传行在列表上方、
Ctrl 加选、双击进目录、点列头换排序）。「动作栏在列表下方」做成**双向**断言：先扫出列表行的上下边界，再断下沿之下
能打开动作弹窗、上沿之上任何一处都打不开；「上传行在列表上方」把扫描区间本身当反向断言（区间取列表上沿之上，
行要是又被挪走就扫不到聚焦编辑器的坐标），省掉一次全窗口扫描，机制见 6.5.4 末。这套夹具的三条前置（1px/dp 的 `Metric`、合成事件必须带 `Time`、
每格探测前 `resetChrome`）任何一条没做对都会整片扫不到命中点而**看起来像产品坏了**，机制与踩坑记录在 6.5.4 末。
夹具把原生文件/目录选择器换成报错实现（扫到那颗按钮会把进程停在 Win32 对话框里），并在收尾调
`diagnostics.CloseSSHLogger`——日志句柄开在 `t.TempDir()` 里不关，Windows 上 `TempDir` 删除失败会把通过用例判成红。

终端本地着色的闸门在 `ssh_terminal/term_highlight_test.go`（10 条）+ 三条接线用例，见 6.5.5。着色是纯函数
层的改动，所以**前 9 条不碰网格、不碰渲染**：提示符 5 种正例 + 7 种反例（`echo root@host:~# hi` 行首不是
提示符就不许染）、关键字逐条断言「被染的文本序列 + 只落在一个色槽 + 不带粗体」、词边界单独一条
（`tokens=8 inactive passphrase`、`fakefailure fakepass` 整行零着色——`(?i)` 会让 `pass` 咬进 `passphrase`，
这一条就是那件事的守门人）、提示符吞掉的字节区间单独一条（`pass@host:~#` 只染提示符）、
远端已发色与反显各一条（反显的槽位与 ANSI 红同为 1，只断言颜色等于什么都没断）、
CJK 混排的列号守恒一条（按字节拼回必须逐字节等于原行，且 `StartCol` 严格递增——选区按列刷背景，
这一条错了就是「选中范围整体错位」）、未命中零分配一条（比较首元素地址，退化成拷贝就红）、
明暗两档对比度一条（浅档取的是 UI `Primary`，非提示符跑必须不带粗体，否则阈值会假过）。
第 10 条 `TestGridLocalHighlightToggle` 才打到网格，并断言**关掉后 `mainLines` 里的单元格仍是 `termDefaultFg`**：
着色只发生在读取路径（`VisibleRows`）的 run 切分上，写回网格就等于污染历史。
接线三条：`TestSSHTerminalHighlightPrefReachesGrid`（只翻转着色、字体字号背景一字不动，偏好也必须当场进网格）、
`TestWorkspaceTerminalPrefsReachNewTabs`（改完偏好再新建的标签页要继承，否则第二页起是白纸）、
`TestSSHTerminalSettingsChangedSendsCurrentAndUpdatedValues` 扩到第 4 个参数（初始必须报「开」，显式关掉后
回调与复选框状态要一起翻，验证「没设置过」不等于「关掉」那条 `*bool` 规矩）。
网格侧的标志位**默认关闭**，所以 `terminal_test.go` 里那些按 run 断言历史行的既有用例一个字都不用改。
`scheme.bold()` 在纯函数层只换槽位不叠 attr，因此着色结果与「远端发了 `SGR 1;34`」同形而不共享状态。

工作台的闸门分三层，共 36 条落在六个文件里（首版 27 + 同日第二批 8 + 同日第三批 1），机制与逐条口径见 6.8 第 6 小节。
**纯数据层**在 `home/snapshot_test.go`（8 条）：
置顶序且不改入参、`healthCounts` 只有「监控中/未监控」两档（程序不主动探活，画不出「离线」）、事件流按时间倒序
且超额截断、链按等待时长降序、引擎徽章覆盖四种 `ProfileType`、`CardFromProfile` 的地址行按类型取数
（API 取 `BaseURL`、Oracle 取 `Service` 而不是 `Database`、无端口只留主机）。第二批补两条：
`feedWindow` 的七档边界（空流、负数、恰好一屏、超出一格、超出 44 格、`rows` 为 0 与负数即不设一屏上限），
每档另断「画出来的 + 报出去的 == 总数」且「画的不多于有的」；`postureNote` 恒带快照时刻（零值时刻印
「时刻未知」而不是 `00:00:00`）。
**装配层**在 `ui/layout/workbench_test.go`（11 条）：全部走纯函数 `buildWorkbenchSnapshot(in, at)`，
不为了造一个 Shell 先拉起五个模块——空输入不许凭空长出内容、监控归属只认「跟踪绑定名 == 资产名」与
「终端名在 `ConnectedTargets()` 里」、Oracle 链上屏形态、`SampleDeadlockReport()` 必须解出
「`SID 54 · OrderSyncService · APP-01` 挡住 `SID 89 · ReportWorkerJob · APP-02`」、两来源各自的额度
（合并后统一截断会让 0 秒的死锁恒被挤出）、事件流混排且普通 `sql_batch_completed` 与 `ACTIVE` 会话不入选、
限流四分支（不在首页不算、窗口内不算、过窗算、`force` 绕窗），以及 `TestOrphanFavoriteProducesNoCard`：
收藏列表里留着一个已删资产的 ID 时，既不长出幽灵卡、在世的那张也照常标出收藏（「收藏 N 个」那句文案就是
数这张列表，所以数一遍等于验了文案）——`AppSettings.Favorites` 存的是 ID 列表，删资产不会反向清理它。
**模块侧**新增 `mssql_profiler/workbench_test.go`（2 条）与 `oracle_profiler/workbench_test.go`（1 条）锁
`UseProfile`：能把实例下拉拨过去、**只改选择**（不启动、不停止、不碰引擎），名字不在列表里或传空串时返回假
且一个字都不动（Oracle 那侧断 `Options` 与 `Selected` 一起写，因为下拉的 `Current()` 读的是前者）。
**交互层**在 `home/view_test.go`（8 条）：`TestEveryWorkbenchActionIsClickable` 在 1180×900 离屏窗口里
从上到下逐点合成真按下/抬起，要求 18 个动作（三个发射台格、看板级的两枚跳转、刷新、管理全部资产、
四张卡各自的「查询」与收藏星、卡上三枚带上本机名字的「跟踪」；发射台的「打开 TNS 跟踪」与看板级那枚
同源，因此不新增键名）**全部**能被点着，可点坐标一律由扫描得出；一次试击走**两个帧周期、两次 `Queue`**：
路由器要到 `r.Frame` 才把队列事件派发进本帧注册的输入区，只走一帧会把每一击记到上一个坐标上，
而把按下与抬起挤进同一次 `Queue` 会让目标 `Clickable` 卡在 `pressed=true`（详见 6.8 第 6 小节的夹具规则）。
`TestAssetActionsAreCachedAndRoutedByType` 直接钉住「同一资产 ID 每帧拿到的是同一批控件」
与「每张卡的动作认得自己那张卡的类型」，正是 3.12 themeCard 那类事故的网。
第二批另外三条：`TestStarTierKeepsTheTwoAxesIndependent` 按四组组合断「悬停只换底色、收藏只换墨色，
另一轴恒为原值」，并反向断 `ColorPrimary != ColorOutline`（两色一旦相同这一档就分不出收藏与否）、
`TestNarrowWindowKeepsAssetColumnsEqual` 在 880×1200 里按命中区
量四列格距与每张卡的内跨（末行补位那张必须与满行首卡同宽），`TestPostureNoteAlwaysCarriesSnapshotTime`
见上。`oracle_profiler/blocker_test.go`（6 条）锁住本轮修掉的既有缺陷：按 SID 而不是 `Key()`（含 Serial）构链、
互指死锁必须恰好断一条边且孩子不再往下、乱序 8 轮输入的孩子序恒定。
`TestShellLayoutSmoke` 的模块表补上 `ModuleHome`——工作台是启动默认页，之前反而不在离屏冒烟里。
`TestSnapshotMemoryAttribution` 的方向在第二批翻过一次：原先断「没实现 `MemoryView` 的模块一律不得出现」并把
`[工作台]` 当作负对照，现在工作台自己实现了 `MemoryReport()`，于是断言改成要求串里出现 `[工作台]` 与
「快照资产」，负对照换成 `[设置配置]`——**这条翻转本身就是「工作台每 2 秒重折快照」那笔开销从此可取证**的记录。
像素侧同批新增 7 项（`themecheck` 59→66、截图 16→17）：`chain-wait` 用一屏 620px 的窄列渲染长实例名，
盯红色等待时长的最右笔画仍落在 `[560,600)`（整串被丢掉时该值是 -1）；`checkTierDiffers` 在深/浅两张整窗图里
把「导航条 / 工作区 / 卡片」三层两两比一次（6 项），钉的是分层本身——逐点 `check` 只钉「这一处画的是它那一档
的 token」，两档 token 若收敛成同一个值三处照样全过。
第三批（实机报回的「纳管态势四张卡不等高」）再加 2 项（66→68）：`dark:kpi-edge`/`light:kpi-edge` 在整窗图里
按面板底色把四张 KPI 卡横切成四段，再沿每段列心上下找最近的一行面板底色，断四张卡的上沿与下沿各成一条直线。
布局层那条比的是回报尺寸、这一条比的是画出来的边界，**两道都做过负对照**：撤掉撑高后分别报
`[69 82 82 69]` 与下沿 `[169 182 182 169]`，落点见 6.8 第 6 小节末段。
另有一次不属闸门的眼镜活：`cmd/themecheck` 导出的 `module-home.png` 深/浅两张实拍图逐带走查时，抓到
「未采集」在同一张指标卡里出现两次（大数字位一句、副行前缀又一句），已改 `metricSpecs`（`view.go:245`）
让副行只写原因——`TestMetricCardsNeverInventNumbers` 事后补了断言，但**这一类只有真渲染才看得见**，
像素断言与全窗扫描都报不出。同一轮走查还抓到三处：★ 收藏星的命中区太小（见 6.8 第 6 小节）、
态势栏的胶囊与右侧摘要粘成一句（`layoutPills` 补 `Pad12`），以及「管理全部资产」没被推到最右
（`gio.Flexed(1, … return gio.Dimensions{})` 回报 0 宽，Gio 按回报值推进）——三处都已写成规则，
最后那一处另补了坐标闸门。

**本轮（连接编辑框的「SSL 分区」落地，`1.12.0+ui`）**：`cmd/themecheck` 第四次**一字未变**（93 项 / 19 张，实跑 93 PASS / 0 FAIL）——
理由与 6.13.6 那条改判是同一件：设置表单从来没进过离屏夹具，这一轮在界面上多出来的三行因此既不会让哪一项变红、
也拿不到像素证据；「四行标签截不截字」这类只有真渲染才看得见的问题，这一轮仍归眼睛（§10.3）。
闸门侧净增 14 条：`config/dsn_test.go` 4 → **8**（证书路径只在有意义时下发、MSSQL 未启用时保持既有形状、
MSSQL 显式加密键、命名实例那条路共用同一段 SSL 逻辑）、`settings/engine_test.go` 8 → **11**、
`settings/form_layout_test.go` 1 → **3**（展开后整表单 529dp / 预算 560dp；只有 PG 与 MSSQL 画这一区，且 PG 的证书行严格更多）、
`settings/ssl_click_test.go`（新，2 条，走真实 `input.Router` 的跨帧点击）、
`settings/dsn_driver_test.go`（新，3 条，**把连接串交给驱动本身**：三种勾选组合必须被收下、`certificate` 那一份必须真的去读、
以及裸串 `encrypt=required` 必须被拒的那条反例）；另 1 条实机 `sql_query/mssql_ssl_live_test.go`（新，A/B 各连一次）。
实机侧 `postgres_live_test.go` 的 ssl 两查加严：
2b 按「非 disable 即应加密」判 `pg_stat_ssl.ssl`，2c 从一档翻成**三档逐个试**，本机（PG 15.3 / `ssl = off`）实跑 PASS。
**九处负对照逐条真翻红**（原文与落点见 6.13.8）：撤掉换引擎时的 `resetSSLForm` ⇒ 点击闸门红；
让证书行在收起时也画 ⇒ 布局闸门红在「mssql 勾选加密后没有变高：118px -> 118px」（**这一处只有布局层抓得到**）；
空白证书值照样下发 ⇒ `dsn_test.go` 红；端口/用户/库名的空值守卫改成无条件 ⇒ 红在 `postgres://:@pg.example/?…`；
`PostgresDSN` 忽略勾选态 ⇒ 点击闸门红；`sslRow` 的 `default` 走错行 ⇒ 点击闸门红；实机 2c 三档全被驱动拒绝；
把下发值改回 `required` ⇒ `dsn_driver_test.go` 红在「驱动没收下连接串（阶段=tls）：invalid encrypt 'required'」，
同一次改坏在实机闸门上也是红的（**它第一次跑是绿的**，那句宽松的「像 TLS 错误」把客户端自己的失败放了过去，
改成先摘出驱动那几句原话才抓到——这一条本身就是本轮第二贵的取证）。
PG 那侧试过同一条防线，**没有采纳**：非法档位过 `PostgresSSLMode()` 就已被折成 `disable`，那一支永远走不到。
**顺带修掉两处「说了没说错」**：① 一处恒绿——证书参数的缺席断言写在 `pq.ParseURL` 的反解结果上，
而它把空值参数整条丢掉（`url.go:43-47`），改判原始串之后才抓得住（③ 那条负对照就是把它逼出来的）；
② 6.13.2 陷阱 1 的**结论**错了（省略空键挡不住家目录兜底，驱动判的是值为空），注释与文档一起改，
留下来的理由只有「配置里不留一个看着像设置过的空字段」。
**这一轮的点击闸门还找出两个真缺陷**：勾过的 PG 切到 MSSQL 会把加密档替对方写出去（换引擎不复位分区），
状态层两层测试各自都对、只有真实点击链路把它撞出来；而它替对方写出去的那个值 `required` **本身就不在
go-mssqldb 的取值表里**，等于勾上之后每条 MSSQL 连接都连不上——前者是接线、后者是抄错的词汇表，
两个都不在「读读看代码」看得见的位置上，详见 6.13.8。

**前一轮（PG 无 TLS 实例连不上 + 「连接加密」下拉落地，`1.11.0+ui`）**：`cmd/themecheck` 继续**一字未变**（93 项 / 19 张）——本批改的是连接串发出去什么、设置表单上多一格控件，而 `themecheck` 的 settings 夹具只渲染**资产列表那一页的整窗**（`main.go:1024` 把 `ModuleSettings` 渲成 `module-settings.png`，这一页只出图、93 项采样点没有一项打在它身上），编辑表单的八个框从来没进过离屏窗口，所以新那一格既不会红也不会给像素证据；表单在窄窗下的排布照旧只有眼睛判（§10.3）。闸门侧：`config/dsn_test.go` 仍 4 条，但把「`sslmode` 只在配了才下发」那条期望整个换成 `TestPostgresDSNAlwaysStatesSSLMode`（6 档输入 ×「方法返回值」与 `pq.ParseURL` 反解出来的值各断一次）；`settings/engine_test.go` 5 → **8 条**，新增的是配置→下标→界面→下标→配置→连接串的双向往返（含旧配置无 `Options` 必须落回 `disable`）、非 PG 引擎不得把这一档漏进 `Options`、下标越界/认不出落回缺省档。实机闸门 `postgres_live_test.go` 从「四查」加到「四查＋ssl 两查」：**2b** 服务端 `pg_stat_ssl.ssl` 与会话实际档位对齐、**2c** 负对照翻档再连一次。**负对照两条都真翻红**：把 `PostgresDSN` 改回「只在 require 时才写参数」⇒ `TestPostgresDSNAlwaysStatesSSLMode` 四条子用例与 `TestSSLModeDropdownRoundTripsIntoDSN` 一起红，报的都是「连接串里的 sslmode = ""」；本机实机的 2c 更直接——翻成 `require` 就复现出用户报的那句 `pq: SSL is not enabled on the server`。**顺带修掉一处恒绿**：`postgres_live_test.go` 的分类展开原来只看「列出来的第一个 schema」，本机 `appointment` 恰好只有表、没有视图/函数/过程，于是第 5 段源码查询一个对象都没拿到还整条绿；改成逐 schema 扫到四档各有一个对象为止，且样本为空时明写「本轮没跑到（不算通过）」。这一轮的实机结论见 10.3 的 PG 那条（①②③④ 里 ①②③ 闭合、④ 只闭合了函数一档）。

**前两轮（修 PG「查看源码」断链 + 右键菜单支持面收口，`1.10.2+ui`）**：`cmd/themecheck` 继续**一字未变**（93 项 / 19 张）—— 这一批改的是「谁去发这条 SQL」与菜单给不给某一项，前者离屏窗口里没有真服务器可问，后者要画的仍是那三行菜单（PG 资产进不了 `themecheck` 的夹具）。新闸门 3 条，全在动作层而不是生成器层：`sql_query/postgres_test.go` 22 → **24 条**，多的是 `TestLoadSchemaSourceDispatchesByDialect`（四方言各一条，假驱动收下**真发出去**的语句与绑定参数）、`TestLoadSchemaSourceRejectsUnknownDialect`（认不出的方言与 PG 的表 ⇒ 报错**且一条 SQL 都不许多发**）、`TestSchemaMenuItemsHideUnsupportedActions`（PG 表菜单只剩「复制名称」，MSSQL 三项齐全，认不出资产时全保留）。夹具另补一个 `openMetadataDriver`：`loadSchemaSource` 自己 `sql.Open`，要的是驱动名不是 `*sql.DB`。6.12.6 里那句「兜底不能再回落成 T-SQL 的 `OBJECT_DEFINITION`」从断字符串升级成断「零条查询」。实机侧 `postgres_live_test.go` 第 5 步改成调 `NewView().loadSchemaSource(...)`（**下次真连库跑的就是界面那条路**），状态仍是「未验」——见 10.3。负对照两条都真翻红：把 PG 那个 case 换成认不出的类型 ⇒ 两条子用例红在 `不支持的数据库类型 "postgresql"`（与用户看到的那句原话一字不差）；把 `schemaRenameSupportedDialect` 改成恒真 ⇒ 红在 `PostgreSQL 表菜单 = "复制名称 | 重命名 | 导出表结构"`。删掉的 `schemaMenuSQL`/`schemaNodeObjectName`带走 3 条旧断言（`mysql_test.go` 两条、`view_test.go` 一条），它们的判据全部由上面那 3 条承接，不是少验了。

**上一轮（PostgreSQL 落地后的 review 补刀，`1.10.1+ui`）**：`cmd/themecheck` 继续**一字未变**（93 项 / 19 张）——
这一批改的是两段方言 SQL 的字符串字面量，界面上唯一的变化（`pgx` 这类 Schema 重新出现在树里）离屏窗口里没有真服务器可问。
新增闸门 1 条：`sql_query/postgres_test.go` 21 → **22 条**，多的那条是 `TestPostgresSchemaListFilterMatchesGoPredicate`，
它不按文本比，而是用 `pgLikeMatch` 把 WHERE 里那条 LIKE 按 PG 语义（`%` 任意串、`_` 任意单字符、escape 之后按字面）
**真的跑一遍**，与 `isPostgresSystemSchema` 逐名比 13 个 Schema。另两条是改期望片段而不是加条数
（`TestPostgresSchemaListQueryAndNodeShape` 认 `'pg!_%' ESCAPE '!'`、`TestPostgresSourceSQLByKind` 认 `ORDER BY p.oid LIMIT 1`）。
负对照两条都真翻红：摘掉 `ESCAPE '!'` ⇒ 文本条与语义条**一起**红（语义条报的是 `"pgx"：Go 口径排掉=false，SQL 的 … 排掉=true`）；
删掉 `ORDER BY p.oid` ⇒ 红在「procedure source 缺稳定的重载次序」。全仓复查过没有第二处「LIKE 带裸 `_`」
（`oracle_profiler/engine.go:515` 那三处只用 `%`，是主机名域匹配、有意为之）。

**上上轮（PostgreSQL V1 + §6.11 网格选中格失焦清除，`1.10.0+ui`）**：`cmd/themecheck` 的断言条数与截图数
**一字未变**（仍 93 项 / 19 张），这是刻意的——PG 的方言 SQL 与节点形状在离屏窗口里没有真服务器可问，
而 §6.11 那块底色改的是「什么时候不画」，`cellSelectionShot` 采的仍是「点中之后」那一帧，两种算法在
负对照侧才分岔。新闸门全在纯函数/交互/布局三层：
`sql_query/postgres_test.go` 21 条（假驱动 `metadataDriver` 记下每条到库的查询与参数，锁 SQL 文本、`$1` 绑定、
`relkind`/`prokind` 分流、节点 scope、源码查询，另 6 条锁**跨方言防御**：未知类型不得静默走 MSSQL 分支、
不支持的方言不得出现在「执行存储过程」菜单里）、`config/dsn_test.go` 4 条（DSN 逐字节 + 用 `pq.ParseURL` 反解、
特殊字符只转义一次、空部件省略、`sslmode` 只在配了才下发（这条期望本身在 `1.11.0+ui` 被换掉，见上面那段与 6.12.9）、
`config/profile_test.go` 4 条、`settings/engine_test.go` 5 条（引擎下拉与默认端口、下标↔类型往返、改引擎只在端口为空时填；
`1.11.0+ui` 起 8 条，多出的是「连接加密」那一档的往返），
`settings/badge_width_test.go` 1 条（POSTGRESQL 徽章实测 73px vs 可用 76dp，见 6.12.6 偏离 2）、
`script_exec_test.go` 新增 3 条（美元引用体、反引号标识符、`dollarQuoteTagAt` 认开串且不把 `$1` 当开串）、
`components/datagrid_focus_test.go` 4 条（见 6.11）。实机侧 `sql_query/postgres_live_test.go` 就位、默认 SKIP、
点名而无凭据时报 FAIL（记为未验，见 10.3）。负对照逐条做过：抹掉 `clearSelectionIfUnfocused` 让
`TestCellSelectionClearsWhenFocusLeavesGrid` 红，列宽从 92 改成 80 让 `TestTypeColumnFitsEveryEngineBadge` 红，
一次「改坏→跑→还原」都没翻红的条目不当闸门用（原方案的单帧闩就是这样被拆掉的，见 6.11）。

基线遗留结果（2026-09-02，属于 `db_ops_studio` 发布线，仅作历史保留）：`go1.20.14` 下
`go test ./... -count=1` 全部通过；`go vet ./...` 通过；x64/x86 构建通过。新增 SFTP 本地路径
焦点/文本接收、文件/目录选择、下载目录自动创建/目标冲突改名、SSH 设置目录选择和原生选择器
非阻塞、设置详情滚动溢出回归测试。

### 8.4 版本号与交付构建（SemVer）

- **号只存在一处**：`internal/version/version.go` 的 `Current`。三个消费点全部读它——窗口标题
  （`cmd/studio/main.go` 的 `app.Title`）、状态栏「版本 …」运行信息（`layout.Shell.runtimeInfoText`）、
  诊断日志的 build tag（`diagnostics.SetBuildTag`）。所以改号不需要动任何第二处。
  `cmd/studio/app_{amd64,386}.syso` 里只有图标，没有 VERSIONINFO 资源，所以 exe 属性页的「文件版本」
  本来就不显示东西，不必跟着维护（查过：整个 `.rsrc` 里没有版本字符串）。
- **格式是 SemVer 2.0.0**，判档口径按本项目实际写死：新增功能（新弹窗、新设置项、新模块能力）→ **MINOR**
  并清零 PATCH；只修 bug、只调样式/尺寸/配色、只改文档 → **PATCH**；改配置或存储格式、删掉已发布的
  行为、产物不再能被旧数据读回 → **MAJOR**。
- **递增时机：每次出交付构建都要递增**（用户 2026-09-23 定的规矩）。也就是 `bash build.sh` 刷新
  `bin/DbOpsStudio*.exe` 的那一次，号必须先改；一次会话里改了多处但不出产物，号不动。
  顺序固定为：改 `Current` → 跑 8.3 全部闸门 → `bash build.sh` → 把新版本号与两份哈希写进第九节。
- **`+ui` 是 build metadata，不是 prerelease**：按 SemVer，`+` 后的内容不参与版本优先级比较，
  正好用来标「UI 重构副本」这条并行的产物线；写成 `1.1.0-ui` 语义就变了（预发布候选），
  而副本不是一次候选而是一条线。**回并基线时把 `+ui` 去掉**，基线拿到的就是干净的 `1.x.y`。
- **历史对照**：基线的日期标记 `20260903a` 追认为 **`1.0.0`**（基线源码与产物都不回头改），副本从
  **`1.1.0+ui`** 起（09-21 至今累计的是换肤加若干向后兼容的新功能，够 MINOR）。日期标记时代到此结束，
  第十一节里 09-03/09-21 那两行的 `20260903a*` 是历史记录，不跟着改。
- **号在文档里只写两处**：本文开头那行与第九节的产物表，其余提到版本的地方一律写「见第九节」。
  每次交付都要递增，把号抄进五处正文等于每次改号要检查五处会不会漏，而闸门只认「文档里出现过这个号」。
- **闸门**：`internal/version/version_test.go` 三条——① `Current` 必须过 semver.org 的官方正则（用整条
  而不是「像不像 x.y.z」，因为 `1.01.0` 这类前导零写法肉眼看不出、却会被任何按 SemVer 比较的工具判非法）；
  ② 必须带 `+ui`，否则副本产物与基线在窗口标题上同形；③ `doc/DEVELOPMENT.md` 里必须出现当前号，
  防「号改了文档没跟上」——第九节的产物表是辨认交付物的地方。

---

## 九、最新构建产物（副本）

| 版本 | 文件 | 架构 | 大小 | SHA256 |
|---|---|---|---|---|
| `1.23.0+ui` | `bin/DbOpsStudio.exe` | x64 | 36,323,840 字节 | `7A94572C0946B9DDE87B2A2756F2CCEAE619922AFB3DB93C4B4BC55CD0C9F11F` |
| `1.23.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 28,569,088 字节 | `49C198418F407DC99B9E62AD63310B284C14B15A6EEEEB846F2EEAF600E71A12` |
| `1.22.0+ui` | `bin/DbOpsStudio.exe` | x64 | 36,316,160 字节 | `4A38845263E69F1F5F11BFA8C985FCA4CC6D51F540CBAA2B56817FD033C20934` |
| `1.22.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 28,562,432 字节 | `42ECEA1D1EC93E6329803FF0E2E2BAC299948EE8B41BFF8A54B11E0080CDC5F9` |
| `1.21.0+ui` | `bin/DbOpsStudio.exe` | x64 | 36,304,384 字节 | `93F07551D96C53C7559BBBE417161A677AF522D428E16DB5EF41566CAB8A4FFA` |
| `1.21.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 28,550,144 字节 | `F5816546B0D05637DA53C23ECA23DA55690FAB7921BC7CB54E5FF0DD324DE9CA` |
| `1.20.0+ui` | `bin/DbOpsStudio.exe` | x64 | 36,244,992 字节 | `3E6F5E8B730ADAAF7BCCE1D67AE9C695766EE48FEEBD29F577A65A7B255C6659` |
| `1.20.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 28,489,216 字节 | `E47C3E008D00EA97AB9FA1F8953F35507C0F02231263CE5E575856B3AADAD251` |
| `1.19.0+ui` | `bin/DbOpsStudio.exe` | x64 | 32,523,264 字节 | `83E7664C0880ED25A721D16AB4BCC840CD101373D61471FEF68E84543E1F6193` |
| `1.19.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,888,320 字节 | `E70478227559136991C4E3E013BC15B9F16267C7A7CA5B78C8FFDD546351376F` |
| `1.18.0+ui` | `bin/DbOpsStudio.exe` | x64 | 32,452,096 字节 | `8A3B385E3E7688BBDE05D7B427F6FFF6D35340BB5AC1025F807CBB9B15D6BFEA` |
| `1.18.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,813,568 字节 | `49EBB0AFEC13EC2A2ED1D33431161B76DF0C1AC8DB7FCD983610E17A9B54C53C` |
| `1.17.0+ui` | `bin/DbOpsStudio.exe` | x64 | 32,531,456 字节 | `2380287A41FC9161D1EDDE8833FA64207E24B22311359408329413D4FEFE5618` |
| `1.17.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,947,712 字节 | `A91711C832EB7E3EC782EC9B5DA5F4572748E6C8E5FED1B46B6EAB7ECFAE76C7` |
| `1.16.0+ui` | `bin/DbOpsStudio.exe` | x64 | 32,129,536 字节 | `DEAF1DA59CF8FD03504F61EEC7DBB3024192F15BA8A6B3C1CC4FF0362B9F4E18` |
| `1.16.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,515,584 字节 | `E26922C2D95BE48CBD2B5574589C965EE37105668FD621F959902D5FCCF4834B` |
| `1.15.3+ui` | `bin/DbOpsStudio.exe` | x64 | 32,007,168 字节 | `14E8B8BCEF07B4AD0A4A3DDF7E40165E19D095AE5164E0E9E4E21AFCE58EBBA5` |
| `1.15.3+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,396,288 字节 | `7BCBD3B0B3897EEFD18F190081D31E42EEFD8E9EAD5A13A28758C1F438C2A66F` |
| `1.15.2+ui` | `bin/DbOpsStudio.exe` | x64 | 32,007,168 字节 | `D2B1DC34F17488415A764531D99F5F2CAC0B418C2AED53ACFC39B441B964EB54` |
| `1.15.2+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,396,800 字节 | `CBEB780EBD2A2AAFBBAD6679980916B67982DF53CBCC933F3D6DC620CB746923` |
| `1.15.0+ui` | `bin/DbOpsStudio.exe` | x64 | 32,012,800 字节 | `0523607472F7EE127CC99A882DA8593913E8FBC131CDDC01F2D467BB817BBE58` |
| `1.15.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,401,920 字节 | `1C2D73410491DA20020D9932600E79B10480007AE7D21A9E99A5F8237FDF5E0E` |
| `1.14.1+ui` | `bin/DbOpsStudio.exe` | x64 | 32,009,216 字节 | `029F71F34B65A761958AAE5346C4E843168138C500E66A308D6D8826428F4B84` |
| `1.14.1+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,398,336 字节 | `7532BC709756C84FDB54A5A1CF9367C70439BB654A5A850645D495EF47253977` |
| `1.14.0+ui` | `bin/DbOpsStudio.exe` | x64 | 32,007,680 字节 | `90EE5C6569615B96D535ADE3E320A51522E72E5221D2CA3E9FCB5394586712C4` |
| `1.14.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,397,824 字节 | `A52064B755A85BA8FB0DB98773ACCDBFC205BF2DEA1EFE4ED97D5BC90D889888` |
| `1.13.1+ui` | `bin/DbOpsStudio.exe` | x64 | 32,006,656 字节 | `7D701031DDA81660AAD5551A86A055A7320F84A9F53A2BE3FD12F049BD1E4E70` |
| `1.13.1+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,396,288 字节 | `24D1DD1ADAC507A9486E515FACB18CE51A646FD6DD097ADD02D59CB277E7A1AB` |
| `1.13.0+ui` | `bin/DbOpsStudio.exe` | x64 | 32,009,216 字节 | `70778CB7B5B0C40AE4F15CEAF1FA5D2715BF3F1E105FC0BA40F82106E6C669E4` |
| `1.13.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,398,848 字节 | `D6516D5CDDC0B51CA58AF648916D85506CA9CCCC422B3B04E3ACA6F737A374A1` |
| `1.12.0+ui` | `bin/DbOpsStudio.exe` | x64 | 32,000,512 字节 | `F8C19AF469B2E69C5CC9AF28774FF35483F1361157F0412A77EF1C07D026DB74` |
| `1.12.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,390,656 字节 | `BE2DC759A76225EEFF8FDD7A94053E68E070570E4412CCE490343B9E2C121114` |

> **2026-09-29（第十一份产物）：`1.23.0+ui`** —— 把 `1.22.0+ui` 之后的**三笔**带出去，全在同一条导出落盘的线上：
> **§6.20.20** 写出阶段可取消（导出在飞时那颗「导出」整颗换成 IconStop「取消导出」，三条写出函数各三层检查点：早退／逐行／落盘前）、
> **§6.20.21** 落盘阶段也可取消（交给写出方的不再是裸 `*os.File`，而是每笔先问 `ctx.Err()` 的 sink；护栏因此落在**写入目的端**，
> 因为 `archive/zip` 内部那段拷贝没有行级缝隙可插，helper 另在闭包顺利返回后、`Sync` 之前补一道尾检查）、
> **§6.22.7** 把那颗原子落盘 helper 从 `sql_query` 抽成共用包 `internal/exportio`、**五处落盘同调一颗**（SQL 三家＋两个跟踪页），
> ⇒ **#7 四格全清**且 **§6.22.5 三条收清**（② 非 Windows 恒放行、③ 不同 `%APPDATA%` 之间不互拦都记为设计而非漏）。
> 按 8.4 判 **MINOR**：新增用户可见能力（导出中途停得下来），不动存储格式、无破坏性变更。
>
> **§8.3 按 8.1 规定的 Go 1.20 实跑**（`~/sdk/go1.20/bin` 前置 ＋ `GOTOOLCHAIN=local`，退出码逐条直取、没接管道）：
> `gofmt -l internal cmd` 无输出、`go vet` amd64＋386 零告警（两条都 exit 0）、`go test ./... -count=1 -v` **16 个包全绿、0 FAIL**
> （比上一档多一个 `ok` 包＝新增的 `internal/exportio`，无测试文件的包仍 6 个），
> top-level **PASS 1107 ＋ SKIP 8 ＝ 1115**（净增 4＝两个跟踪页各两颗）、一级 318 ＋ 二级 24 ＝ 嵌套 **342**（持平）、
> `sql_query` `ok 110.321s`（同日早先一趟同包 87.997s，差的是**机器负载**不是回归）、`exportio` `ok 0.080s`、
> `mssql_profiler` `7.476s`、`oracle_profiler` `6.965s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**
> （三笔都不动排版与绘制，计数与上一档持平、重跑实测）。
>
> **体积**：x64 36,316,160 → **36,323,840**（+7,680）、x86 28,562,432 → **28,569,088**（+6,656）——三笔全是纯代码，
> **`go.mod`/`go.sum` 一个字没动**（新增的是一个仓内包，不是依赖）。
> 两份的内嵌版本号用 `grep -aoF` 各自核过（`1.23.0+ui` 各 **2** 命中、`1.22.0+ui` **0** 命中），`bin/` 下没有 `.exe~` 残留。
>
> **实机未验的账**：㊵（导出取消边界七项：含「正在写入磁盘…」那一档掐不掐得住、Excel 占用着目标时早探报什么、
> 取消后立刻再导同名应当成功）与 ㊶（两个跟踪页导出改道后三项：正常导出别变坏／目录不留 `.dbops-export-*.tmp`／
> 写不进去时旧那份还在不在——改动前这里是就地 `os.Create`，先被清成 0 字节再失败）逐条在 §10.3，
> 代码正随本档**首次出门** ⇒ 从现在起两组都能在产物上验。
>
> **源码状态**：`702bf51`（三笔源码，因 `sql_query/view.go` 现在 import 新包，按批次拆开就编译不过 ⇒ 并为一笔）＋
> `a435a77`（§6.20.20／§6.20.21／§6.22.7 落地记录、§6.22.5 ① 收口、§10.3 ㊵㊶、第十一节三行）；本笔是改号与第九节回填。
> **顺带纠一处文档漂移**：本文开头那行按 8.4 是号的两个落点之一，交付笔已**两次**漏掉它（`57767e0` 落 `1.17.0+ui` 时那行仍写
> `1.16.0+ui`、`e75b8dd` 落 `1.22.0+ui` 时仍写 `1.21.0+ui`）。原因在闸门本身：`version_test.go` 的第 ③ 条只要求
> 「文档里**出现过**当前号」，第九节一填它就绿 ⇒ 抓不到开头那行落后。本笔把开头那行改回 `1.23.0+ui`，往后每次交付笔两个落点一起核。
> **一条读法提醒**：那三笔落地记录末尾的「版本号未动（仍 `1.22.0+ui`）／未发版／未 commit」是**落笔当时的状态**，
> 交付笔按惯例不回扫正文（第九节为准），读别人的记录时同样按这条办。
>
> **2026-09-29（第十份产物）：`1.22.0+ui`** —— 把 `1.21.0+ui` 之后的**两笔**带出去：**§6.21.30** 触发器「查看源码」（四家：
> MSSQL `OBJECT_DEFINITION` 带属主限定名、Oracle 走 GET_DDL 通用通路只补关键字档、MySQL 读 `SHOW CREATE TRIGGER` 的
> `SQL Statement` 列、PG 按 oid 问 `pg_get_triggerdef`——触发器名只在表内唯一，没 oid 整条不发、绝不退成按名查）、
> **§6.21.31** 序列「查看源码」（四家：只有 Oracle 目录里有定义原文；MSSQL/PG 从目录参数拼 `CREATE SEQUENCE`，
> **读不到的子句省略、不替服务器编值**；MySQL 没有序列对象，一条 SQL 都不发、交回一句明确的话）⇒ **§6.21 的遗留只读面全清**。
> 按 8.4 判 **MINOR**：新增能力，不动存储格式、无破坏性变更。
>
> **§8.3 按 8.1 规定的 Go 1.20 实跑**（`~/sdk/go1.20/bin` 前置 ＋ `GOTOOLCHAIN=local`）：`gofmt -l internal cmd` 无输出、
> `go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，
> top-level **PASS 1089 ＋ SKIP 8 ＝ 1097**、一级 309 ＋ 二级 24 ＝ 嵌套 **333**（`sql_query` `ok 108.110s`）、
> `themecheck` **116 项 PASS / 0 FAIL / 22 图**（两笔改的都是对象树右键菜单与源码加载路径，离屏夹具够不着 ⇒ 无像素面，
> 计数与上一档持平、重跑实测）。
>
> **体积**：x64 36,304,384 → **36,316,160**（+11,776）、x86 28,550,144 → **28,562,432**（+12,288）——两笔全是纯代码、**没有新依赖**。
> 两份的内嵌版本号用 `grep -F` 各自核过（`1.22.0+ui` 各 **2** 命中、`1.21.0+ui` **0** 命中），`bin/` 下没有 `.exe~` 残留。
>
> **实机未验的账**：㊳㊴ 两组（四家触发器／序列源码各真读一次，含 MySQL 的 `SQL Statement` 列、PG 按 oid 与 `Desc` 列同源、
> Oracle 对非表触发器会不会报 ORA-31608）逐条在 §10.3，代码正随本档首次出门 ⇒ 从现在起都能在产物上验。
> 源码状态：**本档起改为源码笔先行入库**——`9114d40`（源码，连同第九档留在工作树里的 §6.21.27/28/29 三笔一起提交）＋
> `a1a51cd`（§6.21.30/31 落地记录）；本档的改号与第九节回填是**同一笔**。

> **2026-09-28（第九份产物）：`1.21.0+ui`** —— 把 `1.20.0+ui` 之后攒下的**五笔**一次带出去：**§6.25／§6.25.1** 设置项「对象树每次加载」
> （分页那一刀的常量换成档位、**默认查全部**、改档时把「只装了一页」的分类退回未加载）、**§6.21.26** 二期 B 档第一批「触发器＋序列」（四家，
> MySQL 不画「序列」、Oracle 属主列是 `SEQUENCE_OWNER`）、**§6.21.27** 二期 B 档第二批「分区」（四家表下多一格；PG 的叶子按表节点交出去、
> 能力表新增 `capDeclarativePartitions`）、**§6.21.28** 二期收尾③（右键「刷新这一层」＋补全目录闲置淘汰）、
> **§6.21.29** 二期收官④（树上「打不开」那一行说清是权限不足／对象不存在／连接不可用／兜底）⇒ **§6.21 二期四件全齐**。
> 按 8.4 判 **MINOR**：新增能力与新增设置项，不动存储格式、无破坏性变更。
>
> **§8.3 按 8.1 规定的 Go 1.20 实跑**（`~/sdk/go1.20/bin` 前置 ＋ `GOTOOLCHAIN=local`）：`gofmt -l .` 无输出、
> `go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，
> top-level **PASS 1073 ＋ SKIP 8 ＝ 1081**、一级 293 ＋ 二级 24 ＝ 嵌套 **317**（`sql_query` `ok 98.409s`、`settings` `ok 22.506s`）、
> `themecheck` **116 项 PASS / 0 FAIL / 22 图**（这五笔改的都是对象树面板与设置页里的东西，离屏夹具够不着 ⇒ 无像素面）。
>
> **体积**：x64 36,244,992 → **36,304,384**（+59,392）、x86 28,489,216 → **28,550,144**（+60,928）—— 五笔全是纯代码、**没有新依赖**，
> 增量就是编译产物本身（不重复上一档 `modernc.org/sqlite` 第一次可达那种归因，本档没有可比的对象）。两份的内嵌版本号用 `grep -F` 各自核过
> （`1.21.0+ui` 各 **2** 命中、`1.20.0+ui` **0** 命中），`bin/` 下没有 `.exe~` 残留。
>
> **实机未验的账到这一档是三十七组**（逐条在 §10.3）。㉝～㊲ 五组的代码正随本档首次出门 ⇒ **从现在起都能在产物上验**：
> ㉝ 设置项「对象树每次加载」、㉞ 触发器＋序列、㉟ 分区、㊱ 刷新这一层＋补全目录淘汰、㊲「打不开」的分类（其中 ㉟㊲ 要真库）。
> 源码状态：本档的改号与第九节回填是**同一笔**；§6.21.27／§6.21.28／§6.21.29 三笔截至发版时**仍在工作树里未提交**
> （交付笔照惯例只带版本号与本文档），另有 `5640a43`＋`e15e3a6` 两笔已在本地提交、**尚未推送**。
> **一条与上一档的对照**：上一档起对象树搜索只覆盖**当前连接**（§6.21.25 的有意收窄），本档的分区／刷新／错误分类都不改这条口径。

> **2026-09-28（第八份产物）：`1.20.0+ui`** —— 把 `1.19.0+ui` 之后攒下的**十笔**一次带出去：**§6.20.16** 导出保存框＋逐行进度
> （原生「另存为」走辅助进程、页脚报百分比）、**§6.20.17** 高亮关键字表按引擎取词（词表拆 base＋各家 extra，token 缓存键补上方言那一格）、
> **§6.20.18** PostgreSQL 过程弹窗（第四种 OUT 形态：`CALL` 的返回行就是 OUT 表）、**§6.20.19** 查询历史接线（`history.db` 每执行落一行、
> 弹窗可看/可载回/可两段式清空，**参数值不落盘**）、**§6.21.19** PG 类型徽标（物化视图／分区表／外部表）、**§6.21.20** PG 重命名四句＋建表脚本、
> **§6.21.21** 服务端版本探测＋`capabilityFor`（PG 例程按能力表分档）、**§6.21.22** 对象树「加载更多」分页（单页 200）、
> **§6.21.23** 服务端名字搜索（`ILIKE`／`LOWER() LIKE LOWER()`＋`ESCAPE`，命中上限 500 按总数裁）、
> **§6.21.25** 搜索范围选择器（三档按方言裁剪、作用域谓词进收集与下探两处、PG 一轮连接缓存）。
> 按 8.4 判 **MINOR**：新增能力，不动存储格式、无破坏性变更（唯一新增的落盘是 `history.db`，而那是既有那份库第一次被接线）。
>
> **§8.3 按 8.1 规定的 Go 1.20 实跑**（`~/sdk/go1.20/bin` 前置 ＋ `GOTOOLCHAIN=local`）：`gofmt -l internal cmd` 无输出、
> `go build ./...` 通过、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，
> top-level **PASS 1037 ＋ SKIP 8 ＝ 1045**、一级 293 ＋ 二级 24 ＝ 嵌套 **317**（`sql_query` `ok 154.321s`）、
> `themecheck` **116 项 PASS / 0 FAIL / 22 图**（本档新增的控件都在对象树面板／工具栏空态里，离屏夹具够不着 ⇒ 无像素面）。
>
> **体积**：x64 32,523,264 → **36,244,992**（+3,721,728）、x86 24,888,320 → **28,489,216**（+3,600,896）。
> **增量的大头不是这十笔的代码，而是 `modernc.org/sqlite` 第一次变成可达**：#10 把 `internal/db/history.go` 接上线之前它没有调用者，
> 链接器把整包丢掉了。取证三条：① 从 `b43fabf`（1.19.0 的源码）用**同一套 flags** 重建，得到 **32,523,264 字节 —— 与本节记的 1.19.0 一字不差**；
> ② 两份产物里 `modernc.org/sqlite` 的字符串计数：基线 **0**／本档 **6**，`SQLITE_` 基线 **0**／本档 **27**，而 `excelize` 两份完全一样（44／44）；
> ③ 同 flags 的最小程序只 import 该驱动就有 **5,361,664 字节**（净增 3.72MB ＝ 它减掉自己被顶掉的死代码）。
> 两份产物的内嵌版本号用 `grep -F` 各自核过：`1.20.0+ui` 各 2 命中、`1.19.0+ui` 零命中，`bin/` 下没有 `.exe~` 残留。
>
> **实机未验的账到这一档是三十二组**（逐条在 §10.3）。㉓～㉜ 十组的代码正随本档首次出门 ⇒ **从现在起都能在产物上验**：
> ㉓ 导出保存框＋进度、㉔ 高亮方言轴、㉕ PG 过程弹窗、㉖ 查询历史、㉗ PG 类型徽标、㉘ PG 重命名／建表脚本、
> ㉙ 版本探测与能力表、㉚「加载更多」、㉛ 服务端名字搜索、㉜ 搜索范围选择器（其中 ㉕㉘㉙ 要真 PG／真服务器）。
> 源码状态：分支 `feat/ui-phase6-dark-ops`，`3734d57`（代码笔）＋`25dfa3d`（文档笔）已在 origin 上；本档的改号与第九节回填是**同一笔**。
> **一条口径**：本档起对象树搜索只覆盖**当前连接**（§6.21.25 的有意收窄，恢复需重新拍板）。
>> **2026-09-28（第七份产物）：`1.19.0+ui`** —— 把 `1.18.0+ui` 之后同一天的**五笔**一次带出去：
> **§6.20.15**「导出流式写出」（XLSX 走 `StreamWriter`、XLS 走 64KB 缓冲；同夹具 A/B 实测可归因峰值 XLSX 376→71MB、XLS 319→73MB）、
> 以及 **§6.21 一期四条切片**：对象树表下的「列／索引／约束」三层，**四家全齐**（**§6.21.11** MSSQL／**§6.21.12** PostgreSQL／
> **§6.21.13** MySQL／**§6.21.14** Oracle，含 `ObjectID` 按作用域真填、行 path 带节点种类、右键「查看详情」与重命名弹窗的完整限定名）。
> 按 8.4 判 **MINOR**：新增能力（流式导出、对象树的表下层级与只读详情），不动存储格式、无破坏性变更。
>
> **§8.3 按 8.1 规定的 Go 1.20 实跑**（`~/sdk/go1.20/bin` 前置 ＋ `GOTOOLCHAIN=local`）：`gofmt -l internal cmd` 无输出、
> `go build ./...` 通过、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，
> top-level **PASS 966 ＋ SKIP 7 ＝ 973**、一级 291 ＋ 二级 24 ＝ 嵌套 **315**（`sql_query` `ok 315.343s`——这一轮与前几轮同一台机器，
> 耗时比平时长一倍，属机器负载、不改变结论）、`themecheck` **116 项 PASS / 0 FAIL / 22 图**（本批不新增像素面）。
> 计数与发版前的最后一次分切片跑一致（§6.21.14 那一轮同样是 966＋7），因为这一档没有新代码、只是把在树里的东西构建出来。
>
> **体积**：x64 32,452,096 → **32,523,264**（+71,168 字节）、x86 24,813,568 → **24,888,320**（+74,752）。
> 增量对得上这五笔：导出那两个函数的一小段、三份新的表下子层加载器（`schema_table_children*.go`）、
> `SchemaNode` 的一个字段与三档 `SchemaKind`、菜单与详情弹窗那一族。
> 两份产物的内嵌版本号用 `grep -F` 各自核过：`1.19.0+ui` 各 2 命中、`1.18.0+ui` 零命中，`bin/` 下没有 `.exe~` 残留。
>
> **实机未验的账到这一档是二十二组**（逐条在 §10.3）。⑱～㉒ 五组的代码正随本档首次出门：
> ⑱ 导出流式（两项＋一眼验）、⑲㉒ 四家的表下子层各四项。**其中"未做的方言不该有箭头"那几条已随四家齐落地而作废**
> （§10.3 第 ⑲ 组第 ④ 项的现行文本已按日期订正）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `98f55b5` ＋ 未提交改动 39 条（`git status --porcelain` 本轮现数；
> 用户未要求提交，与 1.10.x～1.18.x 同口径）。下一档号 `1.20.0+ui`。
>
> **2026-09-28（第六份产物）：`1.18.0+ui`** —— 把 `1.17.0+ui` 之后攒下的**五笔**一次带出去：§6.20.10「执行失败说清断在哪一条」（第二批④）、
> §6.20.11「执行失败报出 SQL 行号／列号」（第三批①）、§6.20.12「对象树搜索限流：防抖＋在途取消」（第三批②）、
> §6.20.13「MySQL 值转义按会话分档」（第三批③）、§6.20.14「参数化查询」（第三批④＝路线 #6）。按 8.4 判 **MINOR**：
> 新增能力（取值弹窗＋驱动绑定、失败行号列号、搜索节流、MySQL 转义档位），不动存储格式、无破坏性变更。
>
> **§8.3 按 8.1 规定的 Go 1.20 实跑**（`~/sdk/go1.20/bin` 前置 ＋ `GOTOOLCHAIN=local`）：`gofmt -l internal cmd` 无输出、
> `go build ./...` 通过、`go vet` amd64＋386 零告警、`go test ./... -count=1 -v` **15 个包全绿、0 FAIL**，
> top-level **PASS 928 ＋ SKIP 7 ＝ 935**、一级子用例 **291** ＋ 二级 **24** ＝ 嵌套 **315**（`sql_query` `ok 128.602s`）；
> `themecheck` **116 项 PASS / 0 FAIL / 22 图**（本批不新增像素面，与上一档持平；图张数按本次运行新写入 temp 的 22 个 png 实数）。
> **一条过程记录**：首轮闸门误跑在系统默认的 go1.26.1 上（同样全绿、同一套计数），发布数字以 1.20 这一轮为准——
> 本仓那套 `i, x := i, x` 是 Go 1.20 语义的承重墙，工具链不是可以随便换的细节。
>
> **体积**：x64 32,531,456 → **32,452,096**（−79,360 字节）、x86 24,947,712 → **24,813,568**（−134,144）。
> 两份产物的内嵌版本号用 `grep -F` 各自核过：`1.18.0+ui` 各 2 命中、`1.17.0+ui` 零命中，`bin/` 下没有 `.exe~` 残留。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `98f55b5` ＋ 未提交改动若干（用户未要求提交，与 1.10.x～1.16.x 同口径）。
> 下一档号 `1.19.0+ui`。**实机未验的账到这一档是十七组**（逐条在 §10.3；⑫～⑰ 五组的代码正随本档首次出门）。
>
> **2026-09-27（第五份产物）：`1.17.0+ui` —— 这一档在第九节漏记，本段是补记**。它的内容是 §6.18「复制列名」、
> §6.19「快捷输入模板与缩写展开」与 §6.20 第一批四条＋第二批三小批（§6.20.3～§6.20.9）。
> **漏记的形状值得留档**：交付提交 `57767e0` 的说明里写着「Version bump and the §9 backfill go in one commit」并列了
> 两个尺寸与缩写哈希，但那个提交对本文档**只改了 12 行**（全是「未发版」标记），**第九节一个字都没落**；
> 文档里三处「见第九节 §9.6」指向的子节**从来没有建立过**（本轮把三处指向都改到这一段）。
> **产物本身出过两份**：提交说明记的那份是 x64 32,374,272／x86 24,741,376（只有缩写哈希，
> 完整值随同号覆盖构建丢失），而 1.18.0 构建前 `bin/` 里实际躺着的是 **09-27 23:47 的同号覆盖构建**
> x64 32,531,456／x86 24,947,712（完整哈希见上表 `1.17.0+ui` 两行；用 `grep -F` 探过它带 §6.20.10 与 §6.23 的界面串、
> 不带 §6.20.14 的弹窗串 ⇒ 对应 09-27 收工时的树）。两份都内嵌 `1.17.0+ui` ⇒ **靠页脚版本号分辨不出这两份制品**，
> 这正是 8.4 那条「改号必须与交付构建同一笔」要防的形状。
>
> **2026-09-26（第四份产物）：`1.16.0+ui`** —— 把攒了三天的四批「代码已落地、产物未出」一次带出去。
> 范围就是这四批：**§6.15**「退出时关闭所有连接」（含按注册顺序逐模块关、单模块 4 秒预算，以及
> 「先关热池会打断 MSSQL XEvent 会话 DDL」那条排序依据）、**§6.16** 设置项「监控采集间隔」
> （100 毫秒起档，并把会话 DDL 的 `MAX_DISPATCH_LATENCY` 跟着档位**派生**而不是写死 3 秒）、
> **§6.17** 设置页新组「存储与日志」（日志目录收成一处真值 + 按月轮转的 API 调试日志 + 两行选目录接线）、
> **§6.22** 共享配置的两道写入防护（原子改名 + 同机互斥）。按第八节档位判定是 **MINOR**：新增设置项与
> 新能力，未破坏既有配置读取。
>
> **一条必须写明的口径订正**：这四批里最后一批此前一直记在「review 留下两条待拍」名下
> （配置非原子写、无单实例互斥），而取证发现它 09-25 就写完并接好了线，只是**没提交、也没写进文档**
> ⇒ 本版的实际内容比我口头说的「只带 §6.15–§6.17」**多一批**。依据是时间戳：现有产物 `1.15.3+ui`
> 建于 09-25 03:44，而 `internal/config/atomic_file.go` 是 09-25 05:16、`shared_config*.go` 是
> 09-25 23:01~23:04，**都晚于它** ⇒ 从当前工作树构建就必然带上。把已经在树里、且 15 条闸门全绿的
> 东西改回工作树再单独发一版不是选项（`git checkout --` 会连带丢掉其余 87 条未提交改动），
> 所以这一版的口径改成「如实列出带了什么」，核对表见 §6.22.2。
>
> **体积变化**：x64 32,007,168 → **32,129,536**（+122,368 字节）、x86 24,396,288 → **24,515,584**
> （+119,296）。增量来源对得上四批各自新增的东西：设置树一组三行与两行选目录、`diagnostics` 的一处
> 真值与按月轮转日志、`config` 的原子写与两份平台互斥文件、两个引擎各一档 `EngineConfig.Interval`。
>
> **发版前 §8.3 全量是实跑的，不是沿用上一行**：`gofmt -l` 干净、`go vet` amd64/386 零告警、
> `go run ./cmd/themecheck` **110 项 PASS / 0 FAIL / 21 图**（四批都没引入新像素面，故计数不变）、
> `go test ./internal/... ./cmd/studio -count=1` **15 个包全绿**。两份产物的内嵌版本号用 `grep -F`
> 各自核过：`1.16.0+ui` 在位、`1.15.3+ui` 零命中，`bin/` 下没有 `.exe~` 残留旧产物。
>
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `339a314` **＋ 未提交改动 87 条**（51 改 + 36 新增，
> `git status --porcelain` 现数；用户未要求提交，与 1.10.x～1.15.x 同口径）。
>
> **2026-09-26 追记：产物已落后源码两批**。上面那 87 条是**出这版产物时**的数，此后两批又进了工作树：
> §6.20.3「页签级执行状态搬家」、§6.20.4「补全／格式化的方言轴」。现数 **99 条 = 57 改 + 42 新增**
> （`git status --porcelain` 本轮实跑），含 §6.20.4 的两份新测试文件（`internal/textformat/sql_dialect_test.go`
> 219 行、`internal/modules/sql_query/dialect_terms_test.go` 325 行）。**这两批都不在这两份 `1.16.0+ui` 里。**
> themecheck 已从 110 → **116 项 PASS / 0 FAIL / 22 图**；§6.20.4 没有新增像素面，116/22 沿用并实跑复核过，
> 而上面同段那句「四批都没引入新像素面，故计数不变」记的是**发版当时**的事实、不改。
> 下一档号按 §6.20.2 ⑤ 是 `1.17.0+ui`；改号必须与交付构建同一笔（改号 → §8.3 → 构建 → 回填本节）。
> **实机未验的六组**（只有用户能验，逐条见 §10.3）：① §6.15 的优雅关闭在真机上是否每条连接都关干净
> （尤其 XEvent 临时会话不留挂在实例上）；② §6.16 的 100 毫秒档真实延迟与服务端 CPU，以及「正在捕获时
> 改档不影响当前会话」；③ §6.17 的「改日志目录 → 重启后八份真搬家、旧目录不再增长」与真 ACL 只读盘上的
> 可写判定；④ **§6.22 的双开行为**——互斥量在单测里是脚本化探针，真机两份程序并排跑时「后按保存的那份
> 被拒、且状态栏右端那一截提示出现」这一条**没有任何离线闸门能替它验**；⑤ **§6.20.3 的页签级执行状态**
> 五项（含「连点 + 不再造同 ID 页签」，逐条见 §10.3 那一节）；⑥ **§6.20.4 的方言轴在界面上的
> 实际观感**（四家引擎各跑一句 `select top 1 a from dual where rnum=1` 看大写与补全候选是否只出本家的词），
> 这一组**不需要凭据**，本机自建实例就够。上一段追记写的「四组」是**只到 §6.22 那一版**的数、按原样留着，
> 它漏算了 §6.20.3 自己那五项——那是上一批记账时的疏漏，本轮一并订正。
> 验之前必须先退出正在运行的程序再打开：产物覆盖后旧实例内存里仍是上一版二进制。
>
> 下一段是上一版（`1.15.3+ui`，2026-09-25）的说明，保持原位不动。
>
> **2026-09-25（第三份产物）：`1.15.3+ui`** —— 定高输入框里拉丁字母的**下半截**不再被夹掉。缘起是用户同一轮报回的两句话：
> 「设置界面的数据库连接配置，文本框内的英文下半部被挡住了」（附 1770×1140 截图，页脚 `1.14.1+ui | windows/386`，
> 反推 PxPerDp≈1.39）与「下拉框的文本显示也是下半部分被裁切了」。**第一句已修并有像素闸门；第二句没有复现**，
> 两种读法各自的结论与残留风险都写进下面，不混在「已修复」里。机制、居中公式的关系与那条取证教训见新增的 **3.10.4**。
>
> **第一句的根因不在字体、也不在居中公式，而在调用方给编辑器的带高**：fork 的 `widget/editor.go` 先按
> `clip.Rect{Max: visibleDims.Size}` 入栈裁剪、**再**套 `VerticalOffset`，而 `visibleDims.Size` 是
> `Constraints.Constrain(内容高)` 的结果 ⇒ **裁剪高恰好等于传进来的约束带**，向下的 `VerticalOffset` 还会从带底再吃掉等量像素。
> `components.TextField`（`textfield.go:46`）与 API 调试的 `layoutEditorBox`（`api_client/view.go:1031`）此前都是
> `Inset{Top:6, Bottom:6}`，28dp 的格压成 16dp 的带，而这套 UI 用 CJK 字族、12.5sp 拉丁墨水总高实测约 1.5em
> （1.45 档 19px），降部必然越线。两处现在只留横向内缩。`SingleLineEditor` 的第三个调用点
> （`datagrid_filter.go:477`，列筛选面板）本来就只留左右，所以同一族缺陷**只有这两处**、无第四处。
> **`third_party/gioui` 一字未改**（这次连「顺手把 `LineHeight` 加个下限」都没做：带高小于墨水时 L 救不回任何像素，
> 加了只会把选区格撑到夹取上限，见 3.10.4 第三条）。
>
> **第二句按三条路径查过，都不支持「下拉被裁」这个结论**：① 设置中心那几颗下拉全是 `NewSelectBox(options, "")`
> （无图标），文字走 `material.Body1` 标签路径；② **标签并没有免疫，只是这一格没被压小**：`widget.Label` 自己压的那道
> 裁剪是 `clip.Rect{Max: cs.Max}`（`third_party/gioui/widget/label.go:73,90`），所以调用方把约束带抠小，标签与编辑器一样会被裁——
> 这条不变量对两条路径同样成立，区别只在**谁去动了那条带**。收起态那一格没人动它：`SelectBox.layoutMain` 把
> `Min.Y=Max.Y=InputHeight`，按缩放量出来是 28/35/41/42/49/56px（1.00/1.25/1.45/1.50/1.75/2.00），而 11.5sp 的墨水是
> 12/15/17/17/20/23px，**最紧的一档（1.45：格 41px、墨迹 [+14..+30]）下沿仍留 11px**；外壳那道圆角裁剪
> （`Card` `background.go:152-166`／`RoundedBordered` `:74-91`）等于**内容自己回报的尺寸**，本来就压不小；③ 一次性探针 `cmd/editorprobe fields`
> 逐缩放（1.00～2.00）量主框
> 显示串，判据与输入框同一条（同一取样窗内行数 == 裸标签参照），每档都读「完整」；而用户那张截图里
> "PostgreSQL (Pure Go / lib/pq)" 那四行 `p/g` 的降部本身是完好的。**因此本档不声称修过第二句。** 两点已点名的残留风险，
> 需要现场判断：**(a) 展开态弹层的最后一行常是半行**——`popupLimit` 按「窗高 − 状态栏 − 132dp 锚点预留」夹高，
> 半行是既有设计的**断言项**（`select_box_popup_test.go` 里明写「7 行满 + 1 行半 ⇒ wantCount 8」），要改这条口径得先拍板，
> 我不擅自动它；**(b) 带图标的下拉（工具栏族，不在设置页）走 `IconText`**，那条路径重放录制宏、同样不推裁剪，但本轮没量过。
> 见 §10.3 那条「哪一种下拉、收起态还是展开态」的提问。
>
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 未提交改动 61 条**（37 改 + 24 新增，
> `git status --porcelain` 现数；用户未要求提交，与 1.10.x～1.15.x 同口径）。
> 本批落在 **7 个文件**（5 份代码 + 版本号 + 本文档）：**改** `internal/ui/components/textfield.go`（撤纵向内缩，4 行）、
> `internal/modules/api_client/view.go`（`layoutEditorBox` 单行档撤纵向内缩，多行档保持原样）、
> `internal/ui/components/single_line_editor.go`（**纯注释**：把「裁剪高 == 带高」「L 不移动字形」写进函数头，公式与 HEAD 逐字相同，
> 中途一度加过的 `L = max(带高, 墨水高)` 下限已撤回——它只在那几个像素已被裁掉的情况下才起作用）、
> `cmd/themecheck/main.go`（新增 `fieldInkBand`/`refInkBand`/`inkWindow`/`inkBand`/`checkFieldDescenders`，像素断言 101→**110**）、
> `cmd/editorprobe/main.go`（**开发期探针**，一次性、不进产物：新增逐缩放的框/下拉墨水测量，并在文件头记下「无头窗口不跑 input 路由 ⇒
> 选区与光标量不到」这条局限，那段「三帧循环等焦点」的代码已删）；`internal/version/version.go`、`doc/DEVELOPMENT.md`。
> **探针保留在树里**：`go run ./cmd/editorprobe fields` 是唯一能逐缩放打印墨迹跨度的工具，且它不参与任何交付路径（`main` 里按
> `os.Args[1]` 分支，默认跑原有用例），`go vet ./...` 与构建都覆盖它。
>
> 按 8.4 递增 **PATCH 一档**（`1.15.2+ui` → `1.15.3+ui`）：纯修错＋只调样式，无新能力、不动配置与存储格式。
> **字节数**：x64 **与上一档完全同尺寸**（32,007,168，改动只有几行 Inset，未新增任何 import 或字形路径）、
> x86 `−512`（24,396,800→24,396,288，PE 段对齐那档）。同尺寸不等于同一份东西——两份哈希都与 `1.15.2+ui` 那一行不同，
> **逐字节哈希才是辨认依据，增量本身从来不是**。
> **产物的号另有独立证据**：两份 exe 里 `grep -a -c -F "1.15.3+ui"` 各得 2、`"1.15.2+ui"` 各得 0（用 `-F`，理由见更早那几段）。
> **顺序**：改号 → §8.3 闸门 → 构建（03:44）→ 回填 → 回填后复跑 `go test`（14 包全 `ok`；构建那一轮 `internal/version`
> 因号先改、文档后填而红过一次，属 8.4 规定的中间态）。**负对照的写法与以往不同，值得记一句**：它**不是**把
> `textfield.go` 改回旧几何再跑，而是在同一份夹具里另开一条 `legacy` 分支，把修复前那套（`RoundedBordered` ＋
> `Inset{Top/Bottom:6}` ＋ 同一个 `SingleLineEditor`）在同一帧原样重画一遍，再与**同一缩放档**的裸参照比行数——
> 于是它是一条**常驻的 PASS 断言**（`field-ink-ctl`：1.00 档 11<14、1.45 档 17<19），不是一次性的红。
> **旧几何在 1.40/1.50/2.00 恰好装得下**，所以那三档**不拿它当对照**（恒绿的负对照等于没断言），
> 这也是 9 项里 7 项正断言只配 2 项对照的理由。
> **闸门**：`gofmt -l internal cmd` 无输出；`go vet ./...` 与 `GOARCH=386 go vet ./...` 各 exit 0（这两条＋`themecheck`
> 在构建前后各跑一遍，结果一致）；`go run ./cmd/themecheck` **110 项 PASS / 0 FAIL / 21 图**
> （由 101 增到 110，新增的 9 项全部是本轮的 `field-ink`×7＋`field-ink-ctl`×2；**图张数 21 不变**——本批九项只采样、不落盘，
> 判据复用同一片像素夹具，`save()` 调用点相对上一档一处未增）。墨迹实测：盒高 28→56px（1.00→2.00），行数 14→25，逐档与裸编辑器参照相等。
> **`go.mod`/`go.sum` 本批一字未动**（工作树里那 3 行仍是 `1.10.0` 引入 `lib/pq` 时留下的）。
> **`bin/DbOpsStudio-x86.exe~` 仍在**，且**仍是 `1.14.1+ui` 那份 x86 产物**（24,398,336 字节、`7532bc70…53977`，
> 与上表那一行逐字节相同），不是本批产物，也不要在没问过的情况下删。本批构建时没有实例占着 exe，未新增 `~`。
> **真机待验**（设置页那一整张表单逐格、125%～200% 四档、以及「你说的是哪一种下拉」），见 §10.3 同日那条。
> **基线同源**：`db_ops_studio` 里 `TextField`/`layoutEditorBox` 同样是上下各 6dp 的内缩，输入框在基线上也裁降部，
> **回补需另行授权**（回补要带的是两处 Inset ＋ `SingleLineEditor` 那份注释，像素闸门在基线没有 `themecheck` 的对应夹具）。

> **2026-09-25（第二份产物）：`1.15.2+ui`** —— 勾选框／开关周围那一圈背景**彻底不画**了。这一档**同时含**上午
> 那笔 `1.15.1+ui` 的焦点归还与随后的第二轮改法（`1.15.1` 从未交付到用户手上，见 6.6.5-b 末段的定号理由），
> 所以现场要验的是**同一份**产物。缘起、两条根因、为什么只能自己画、6 条闸门与负对照 N5 见 **6.6.5／6.6.5-b**。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 未提交改动 58 条**（34 改 + 24 新增，
> `git status --porcelain` 现数；用户未要求提交，与 1.10.x～1.15.x 同口径）。
> 本批落在 **12 个文件**（10 份代码 + 版本号 + 本文档）：**新增** `internal/ui/components/checkbox.go`
> （共用封装，第二轮起自己落笔）、`internal/ui/components/checkbox_focus_test.go`（4 条）、
> `internal/modules/mssql_profiler/checkable_focus_test.go`（2 条真视图）；**改** 9 处调用点，分在 6 个文件
> （`api_client/view.go:783`、`mssql_profiler/view.go:467,707`、`oracle_profiler/view.go:403,411`、
> `settings/global_settings.go:1373`、`settings/view.go:106,1008`、`sql_query/exec_procedure_view.go:750`）、
> `cmd/themecheck/main.go`（`checkableHaloShots` → `checkableRingShots`，像素断言 93→101）、
> `internal/version/version.go`、`doc/DEVELOPMENT.md`。三份新文件在 git 里仍是**未跟踪**状态，
> `git diff --stat` 数不到本批主体。**vendored `third_party/` 一字未改**（本轮唯一动过依赖层的可能是撤
> `FocusCmd`，第一轮已否掉，第二轮也不需要它）；`go.mod`/`go.sum` 本批一字未动。
> 按 8.4 递增 **PATCH 一档**（`1.15.1+ui` → `1.15.2+ui`）：纯修错，无新能力、不动配置与存储格式。
> **字节数**：x64 `−5,632`（32,012,800→32,007,168）、x86 `−5,120`（24,401,920→24,396,800）。两份都**变小**
> 与改法方向一致（不再从调用点走 `material.CheckBoxStyle`／`SwitchStyle` 那条排版路径），但增量本身从来
> 不是证据，逐字节哈希才是。
> **产物的号另有独立证据**：两份 exe 里 `grep -a -c -F "1.15.2+ui"` 各得 2，`"1.15.1+ui"` 与 `"1.15.0+ui"`
> 各得 0（用 `-F`，理由见更早那几段）。被本档覆盖掉的 `1.15.1+ui` 两份记在这里备查：x64 32,012,800 字节
> `2daa7f011e3fec56e826057a7db62c2ef9d8f9b8073986db7af9068e1d5629b0`、x86 24,401,408 字节
> `ffa226948eb73299bddf4a9779e73f365f343b578b2655348d44e2e68de9b3a1`（**未交付**，不进上表）。
> **构建时用户的实例还在跑**：`bin/DbOpsStudio-x86.exe` 当时由 PID 11184 持有，覆盖仍然成功且**没有**再留下
> 新的 `~` 备份（上一档那一次留了）——同一个动作两种结果，别把「覆盖必留备份」当规律。**更重要的是：内存里
> 跑着的还是旧二进制**，页脚 `1.13.0+ui` 那张截图的现场感不会因为我改了磁盘上的文件而变，验这一轮之前必须
> **先退出程序再重新打开**（x64 与 x86 两份都要重新起）。`bin/DbOpsStudio-x86.exe~` 至今仍是 `1.14.1+ui` 的
> 那份 x86 产物（24,398,336 字节、`7532bc70…53977`，与上表那一行逐字节相同），不是本批产物，也不要在没问过
> 的情况下删。
> **顺序**：改号 → §8.3 闸门 → 构建（02:37）→ 回填。**负对照 N5 在构建之前真跑**：把 `checkable.go:43-57`
> 那三行落笔原样抄回封装、判据也照抄 `b.Hovered() || gtx.Focused(b)`，`halo-dark:ring-hover`/`:ring-focus`
> 各红一次（(52,69) 差 119）、`halo-light` 同（(56,68) 差 32），而 `:ring-uncheck` 与 `:drawn` 照旧绿；
> 从备份 `cp` 撤回后 `diff` 确认逐字节相同、8 条 halo 断言全绿。
> **闸门**（构建前跑全量）：`gofmt -l internal cmd` 无输出；`go test ./internal/... ./cmd/studio -count=1`
> 14 包全 `ok`（最慢两包 `ssh_terminal` 65.246s、`sql_query` 44.242s）；`go vet ./...` 与 `GOARCH=386 go vet ./...`
> 各 exit 0；`go run ./cmd/themecheck` **101 项 PASS / 0 FAIL / 21 图**（由 97 增到 101，新增的都是 6.6.5-b
> 那八项；亮色两帧改存 `checkbox-hover.png`／`checkbox-checked.png`）。
> **真机未验四条**（九处逐一确认、悬停反馈现在没了的读法、高 DPI 下照抄的画法有无走形、开关按下墨盘不再
> 残留），见 §10.3 同日那条。**基线同源且缺口更大**：回补要带的是整个画法而不是归还那一句，**回补需另行授权**。

> **2026-09-25：`1.15.0+ui` 已出两份产物**（SQL 跟踪筛选行最右那颗**目标库下拉接上真条件**：候选改从留存事件里
> 推导、哨兵常量化并改名「全部数据库」、重建按名字保住已选、不可见字符清理合成一份 `stripInvisible`。
> 缘起、四条口径、八条闸门与七处负对照全部见 **6.6.4**；这一批不是修「画错了」，是修一颗**从原型起就改不动结果**的控件）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 未提交改动 51 条**（30 改 + 21 新增，
> `git status --porcelain` 现数；用户未要求提交，与 1.10.x～1.14.x 同口径）。
> 本批改动落在 8 个文件（7 份代码 + 本文档）：**新增** `internal/modules/mssql_profiler/target_db_test.go`（8 条）；
> **改** `internal/modules/mssql_profiler/filter.go`（`allDatabasesLabel`、`databaseOptions`、`sameOptions`、
> `databaseMatch` 四项新增，`Match` 的库分支换成 `databaseMatch`，`cleanHostname` 删除并入 `stripInvisible`）、
> `internal/modules/mssql_profiler/view.go`（`:175` 候选改用常量、`:395` 新增 `syncTargetDatabases`、`:419` 把它排在
> `Layout` 的 filter 比较**之前**）、`internal/modules/mssql_profiler/engine.go`（`:521`、`:523` 两处入口过同一份清理）、
> `internal/ui/components/select_box.go`（`:103` 只读访问器 `Clicked()`，供调用方扫出自己的命中区）、
> `internal/modules/mssql_profiler/host_filter_test.go`（注释里指向被删的 `cleanHostname`，改指 `stripInvisible`）、
> `internal/version/version.go`、`doc/DEVELOPMENT.md`。新文件在 git 里仍是**未跟踪**状态，`git diff --stat` 数不到本批主体。
> `go.mod`/`go.sum` 本批一字未动（工作树里那 3 行是 `1.10.0` 引入 `lib/pq` 时留下的，`git diff go.mod` 现可核对）；
> vendored `gioui`、`BuildXEventSessionDDL`、导出写出、`FilterState` 的字段与「本机」判据零改动。
> 按 8.4 递增 **MINOR 一档**（`1.14.1+ui` → `1.15.0+ui`）：一颗控件从「永远不变」变成「真能筛」、标签改名、
> 候选开始跟着会话变动，都是用户看得见的新能力，不是纯修错；不动配置与存储格式、不删已发布能力 ⇒ 不是 MAJOR。
> **字节数**：x64 `+3,584`（32,009,216→32,012,800）、x86 `+3,584`（24,398,336→24,401,920）——**这一档两份恰好同幅**，
> 别把「两份必然不同幅」当成核对手段（往常不同、这轮相同，增量本身都不是证据，逐字节哈希才是）。
> **产物的号另有独立证据**：两份 exe 里 `grep -a -c -F "1.15.0+ui"` 各得 2、`"1.14.1+ui"` 各得 0（用 `-F`，理由见更早那几段）。
> **本轮 `bin/*~` 不为空，且不是产物**：`bin/DbOpsStudio-x86.exe~` 24,398,336 字节、SHA256
> `7532bc70…53977`，与上表 `1.14.1+ui` 那一行**逐字节相同** ⇒ 它是上一档 x86 产物在被覆盖时留下的备份
> （本机 exe 正在运行时覆盖会出现这个后缀），别拿它当 `1.15.0+ui` 的 x86 核对，也不要在没问过的情况下删。
> **顺序**：改号 → §8.3 闸门 → 构建（01:30）→ 回填。**七处负对照在构建之前已逐条真跑**（脚本
> `bash /tmp/negative_controls.sh`：备份 → 改坏 → 跑指定闸门 → 还原，N1～N7 原文见 6.6.4），其中两条值得记：
> **N6 正是报回的那个形状**（哨兵当成真库名 ⇒ 两条红，其中一条是「默认可见行 = []」）；**N7 红得比预想更早**
> （把重建挪到 `refreshRows` 之后不是「晚一帧」——`refreshRows` 会清掉 `rowsDirty`，那道守卫于是永远不再放行）。
> 另有一条闸门是**自己先红**才写对的：中文库名的期望值按拼音写，实际是码位序（`归` U+5F52 在 `登` U+767B 之前），
> 于是把「刻意不做 collate」写进注释与用例名。
> **闸门**（构建前跑全量）：`gofmt -l internal cmd` 干净；`go test ./internal/... ./cmd/studio -count=1`
> 14 个包全 `ok`（`mssql_profiler` 10.176s、`ui/components` 21.510s——后者带上了 `SelectBox.Clicked()` 的改动）；
> vet(amd64) 与 vet(386) 均 exit 0、无输出；`go run ./cmd/themecheck` **93 项 PASS / 0 FAIL、19 图不变**
> （`cmd/themecheck` 本轮一字未变：只加候选与判据，没有任何色档进出像素夹具）。
> **本轮回填把 `1.11.0+ui` 两行移出表格**（表只留最近六档）。抄在这里备查：
> x64 `533E7EA29059734F45E3CDAB5AB152404530334CA0104248E35AE903BCCEE79E`（31,973,376 字节）/
> x86 `CC86E9AA79C3842B42188DEA8A29E393871623BBD587FBD822151139634A2585`（24,363,520 字节）。

> 三句报回、两个根因、九条闸门与七处负对照全部见 **6.6.3**；这一条就是 6.6.1 末段留的那个待拍项，
> 用户点名之后落地）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 未提交改动 50 条**（30 改 + 20 新增，
> `git status --porcelain` 现数；用户未要求提交，与 1.10.x/1.11.0/1.12.0/1.13.x/1.14.0 同口径）。
> 本批改动落在 6 个文件（5 份代码 + 本文档）：**新增** `internal/modules/mssql_profiler/advanced_panel_test.go`（9 条）；
> **改** `internal/modules/mssql_profiler/view.go`（`layoutAdvancedOverlay` 换成三条弹层不变量、`advancedRightInset`
> 只加按钮右边那几段、`advancedPanelWidth/Height/PopupMaxHeight` 三个常量）、
> `internal/ui/components/action_menu.go`（包内 `layoutDismissArea` 导出成 `DismissArea`，供模块层那份自写弹层复用；
> 另把「收起判断之后照样排空」那段注释改成实话——对照 D1 全绿）、`internal/ui/components/select_box.go`（改调导出后的那份）、
> `internal/version/version.go`、`doc/DEVELOPMENT.md`。`go.mod`、vendored `gioui`（除读它取证，一字未改）、
> 筛选与 `BuildXEventSessionDDL` 逻辑、导出写出零改动。
> 新文件在 git 里仍是**未跟踪**状态，`git diff --stat` 数不到本批主体。
> 按 8.4 走 **PATCH 一档**（`1.14.0+ui` → `1.14.1+ui`）：没有新能力，纯修交互缺陷，但产物要重出。
> **字节数**：x64 `+1,536`（32,007,680→32,009,216）、x86 `+512`（24,397,824→24,398,336）。
> 两份不同幅属正常（见 1.13.0 那段的口径），别拿增量当核对手段；x64 这一档与 `1.13.0+ui` 同大小纯属巧合。
> **产物的号另有独立证据**：两份 exe 里 `grep -a -c -F "1.14.1+ui"` 各得 2、`"1.14.0+ui"` 各得 0（用 `-F`，理由见更早那几段）。
> 构建后 `ls bin/*~` 为空，没有 `.exe~` 旧产物残留。
> **顺序**：改号 → §8.3 闸门（00:47–00:50）→ 构建（00:50）→ 回填。**七处负对照在构建之前已逐条真跑**
> （每条：改坏 → 跑 → 还原），其中两处结果记的是「全绿」而不是失败原文——C′（给卡片命中区登记一个没人读的
> tag 冒充撤走）与 D1（收起当帧不再排卡片），两条都据实改掉了当时的注释，而不是把它们写成翻红。
> **闸门**（构建前后各跑一遍该包，全量在构建前）：`gofmt -l internal cmd` 干净；
> `go test ./internal/... ./cmd/studio -count=1` 14 个包全 `ok`（`mssql_profiler` 7.377s）；
> vet(amd64) 与 vet(386) 均 exit 0；`go run ./cmd/themecheck` **93 项 PASS / 0 FAIL、19 图不变**
> （`cmd/themecheck` 本轮一字未变：改的全是命中区与锚点，没有任何色档进出像素夹具）。
> **本轮回填把 `1.10.3+ui` 两行移出表格**（表只留最近六档）。抄在这里备查：
> x64 `BDF50C0C92D9FDE9DDC0D4E06CC20FFBE9586CFCD12D3376953AF8658363FC95`（31,970,304 字节）/
> x86 `45DFD5ED53716EE105DA4FDCD95D3626A6930584C89F8998195224A76D9B9E37`（24,360,448 字节）。

> **2026-09-24：`1.14.0+ui` 已出两份产物**（SQL 跟踪工具栏那格预填主机名的文本框换成「本机」勾选框，
> 默认勾上＝只看本机、去掉＝查全部主机。那颗文本框其实是一条**从不显示的默认过滤**，两条豁免与六处
> 负对照全部见 **6.6.2**）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 未提交改动 49 条**（30 改 + 19 新增，
> `git status --porcelain` 现数；用户未要求提交，与 1.10.x/1.11.0/1.12.0/1.13.x 同口径）。
> 本批改动落在 7 个文件（6 份代码 + 本文档）：**新增** `internal/modules/mssql_profiler/host_filter_test.go`；
> **改** `internal/modules/mssql_profiler/filter.go`（`FilterState.LocalHost` 一档、`hostFilters`、
> `localMachineMatch`）、`internal/modules/mssql_profiler/view.go`（删 `HostInput`，换 `LocalOnly`）、
> `internal/modules/mssql_profiler/export_menu_test.go`（`exportMenuHarness` 泛化成 `toolbarHarness`，
> `revealExport` 拆出通用的 `reveal`）、`internal/modules/mssql_profiler/view_test.go`（去掉对已删字段的引用）、
> `internal/version/version.go`、`doc/DEVELOPMENT.md`。`go.mod`、vendored `gioui`、
> XEvents 会话 DDL（`engine.go`）、导出与文件写出逻辑零改动。
> 新文件在 git 里仍是**未跟踪**状态，`git diff --stat` 数不到本批主体。
> 按 8.4 走 **MINOR 一档**（`1.13.1+ui` → `1.14.0+ui`）：新增一颗用户可见控件与「本机／全部」一键切换；
> 不是纯修错（那条默认过滤一直存在，只是以前没有对应的显式控件），也不是 MAJOR（不动配置与存储格式，
> 手填主机名的能力仍在「高级筛选」里）。
> **字节数**：x64 `+1,024`（32,006,656→32,007,680）、x86 `+1,536`（24,396,288→24,397,824）。
> 两份不同幅属正常（两个架构的段对齐与符号表各自取整，见 1.13.0 那段的口径），别拿增量当核对手段。
> **产物的号另有独立证据**：两份 exe 里 `grep -a -c -F "1.14.0+ui"` 各得 2、`"1.13.1+ui"` 各得 0（用 `-F`，理由见更早那两段）。
> 构建后 `ls bin/*~` 为空，没有 `.exe~` 旧产物残留。
> **顺序**：改号 → §8.3 闸门 → 构建（23:50）→ 回填。**六处负对照在构建之后（23:51–23:52）又逐条重跑了一遍**
> （与 1.13.1 那轮同一个理由：把 6.6.2 那张表写成实测而不是回忆），每条改坏 → 跑 → 还原 →
> 拿 `cmp` 与 23:50 那两份源码逐字节核对，两份全 `IDENTICAL`；还原后 `mssql_profiler` 重跑 `ok 1.507s`、
> `gofmt -l internal cmd` 干净 —— 表里那对哈希与文档描述的是同一份代码，不存在「跑完负对照忘了还原」的时间差。
> **闸门**（负对照还原之后重跑该包；余下四道是 23:50 构建前那道全量的结果）：`gofmt -l internal cmd` 干净；
> `go test ./internal/... ./cmd/studio -count=1` 14 个包全 `ok`（`mssql_profiler` 2.674s）；
> vet(amd64) 与 vet(386) 均 exit 0；`go run ./cmd/themecheck` **93 项 PASS / 0 FAIL、19 图不变**
> （本批不进像素夹具：勾选框画在工具栏 `Band` 里，用的全是既有 token，没有新色档可采）。
> **本轮回填把 `1.10.2+ui` 两行移出表格**（表只留最近六档）。抄在这里备查：
> x64 `4D99A3513312970B2BF4EDE58E062B7AB6CF5B6DDA4515F6D8945223F2C1ABDF`（31,969,792 字节）/
> x86 `76F303E423386DFBB92C8F1BB223FCD5A5329E20B03B8DC6153EEB991E233801`（24,359,424 字节）。

> **2026-09-24：`1.13.1+ui` 已出两份产物**（两处跟踪页的「导出」下拉：SQL 跟踪点外面不收起、划过是一条灰，
> Ora 跟踪点开根本没有下拉。三条症状、两个根因，逐行取证与八处负对照全部见 **6.6.1**）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 未提交改动 46 条**（28 改 + 18 新增，
> `git status --porcelain` 现数；用户未要求提交，与 1.10.x/1.11.0/1.12.0/1.13.0 同口径）。
> 本批改动落在 9 个文件：
> **新增** `internal/ui/components/action_menu.go`（214 行）与 `action_menu_test.go`、
> `internal/modules/mssql_profiler/export_menu_test.go`、`internal/modules/oracle_profiler/export_menu_test.go`；
> **改** `internal/ui/components/select_box.go`（整窗 dismiss 抽成包内共用函数）、
> `internal/modules/mssql_profiler/view.go`、`internal/modules/oracle_profiler/view.go`（各删一份手写弹层）、
> `internal/version/version.go`、`doc/DEVELOPMENT.md`。`go.mod`、vendored `gioui`、业务逻辑（引擎/导出/文件写出）零改动。
> 四份新文件在 git 里仍是**未跟踪**状态，`git diff --stat` 数不到本批主体，别拿那个数字当工作量。
> 按 8.4 走 **PATCH 一档**（`1.13.0+ui` → `1.13.1+ui`）：没有新能力，纯修交互缺陷，但产物要重出。
> **字节数**：x64 与 x86 **各 −2,560**（32,009,216→32,006,656 / 24,398,848→24,396,288）。
> 加了一整份组件反而**变小**，因为两页各一份手写弹层（各自的 `op.Record` 与内联卡片布局）删掉了——收成一处之后代码净减。
> 两份同幅只是巧合，别拿增量当核对手段（同 1.13.0 那段的口径）。
> **产物的号另有独立证据**：两份 exe 里 `grep -a -c -F "1.13.1+ui"` 各得 2、`"1.13.0+ui"` 各得 0（用 `-F`，理由见更早那两段）。
> 构建后 `ls bin/*~` 为空，没有 `.exe~` 旧产物残留。
> **顺序要说清**：改号 → 闸门 → 构建（23:06）→ 回填。**八处负对照在构建之后（23:12–23:17）又逐条重跑了一遍**，
> 为的是把 6.6.1 那张表写成真话而不是回忆；每条改坏 → 跑 → 还原，还原后拿 `cmp` 与 23:06 那三份源码逐字节核对，
> 三份全 `IDENTICAL` —— 表里那对哈希与文档描述的是同一份代码，不存在「跑完负对照忘了还原」的时间差。
> **闸门**（负对照还原之后重跑）：`gofmt -l internal cmd` 干净；
> `go test ./internal/... ./cmd/studio -count=1` 14 个包全 `ok`；vet(amd64) 与 vet(386) 均 exit 0；
> `go run ./cmd/themecheck` **93 项 PASS / 0 FAIL**（本批不改色档与尺寸 token，一条像素断言都没加；
> 菜单行的颜色档由组件层 `TestActionMenuRowHoverUsesThemeSelectionTier` 在两套餐板上各自钉住，见 8.3 口径）。
> **本轮回填把 `1.10.1+ui` 两行移出表格**（表只留最近六档）。抄在这里备查：
> x64 `3A03846D97738110FCE623B7F9896228C0C7B7104EFD9249C1E84841A7EE8005`（31,971,840 字节）/
> x86 `EAE6EAEE5DFCF1AB8862D73CB10C558739FD7D09D046DAE64AD53385FA2C6A3C`（24,361,984 字节）。

> **2026-09-24：`1.13.0+ui` 已出两份产物**（PostgreSQL 对象树补「数据库」层 ＋ 页签作用域拆两格，
> 四条口径、两处负对照抓出的静默缺陷与实机输出全部见 6.14 与第十一节同日行）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 未提交改动 40 条**（26 改 + 14 新增，
> `git status --porcelain` 现数）。**本份产物没有对应的提交**（用户未要求提交，与 1.10.x/1.11.0/1.12.0 同口径）。
> 本批实际改动落在 8 个文件：`internal/modules/sql_query/view.go`、
> `internal/modules/sql_query/schema_actions.go`、`internal/version/version.go`、`doc/DEVELOPMENT.md`，
> 另新增/扩展四份 PG 测试：`scope_split_test.go`（**本轮新开**，离线 7 条）、
> `postgres.go`／`postgres_test.go`（树的两层加载与守卫）、
> `postgres_live_test.go`（加实机第二条）。这四份在 git 里都是**未跟踪**状态（`postgres.go`
> 一族从 1.10.0 那批起就没进过 HEAD），所以 `git diff --stat` 数不到本批主体，别拿那个数字当工作量。
> 按 8.4 走 **MINOR 一档**（`1.12.0+ui` → `1.13.0+ui`）：对象树多出一层、一条 PG 资产能浏览整台服务器的库，
> 是用户看得见的新能力，不是纯修错（那两处静默缺陷是搭在这一层之上才成立的）。
> **字节数**：x64 `+8,704`（32,000,512→32,009,216）、x86 `+8,192`（24,390,656→24,398,848）。
> **这一档两份不同幅**，与 1.12.0 那轮的「同幅」不一样——两个架构的段对齐与符号表各自取整，
> 增量本来就不要求相等，这里只是记着别再拿「同幅」当核对手段。
> **产物的号另有独立证据**：两份 exe 里 `grep -a -c -F "1.13.0+ui"` 各得 2（用 `-F`，理由见更早那两段）。
> 构建后 `ls bin/*~` 为空，没有 `.exe~` 旧产物残留。
> **顺序要说清**（与 8.4 的「改号 → 闸门 → 构建 → 回填」有一处偏离）：本轮是先改号、构建、回填第九节，
> 最后才跑 §8.3 全量——因为 `version_test.go` 第三条要求文档里出现当前号，号改了而第九节没回填时那道闸门必红。
> 最终那遍全绿（下列数字都是回填之后实测）：gofmt 干净；`go test ./internal/... ./cmd/studio -count=1`
> 14 个包全 `ok`（`sql_query` 50.5s、`ssh_terminal` 78.7s）；vet(amd64) 与 vet(386) 均 exit 0；
> `go run ./cmd/themecheck` **93 项 PASS / 0 FAIL**（本批没碰界面绘制，一条像素断言都没加，见 8.3 那段口径）；
> 两条 PG 实机闸门在负对照全部还原之后重跑一遍仍 PASS（输出原文抄在 6.14.4）。
> **本轮回填把 `1.10.0+ui` 两行移出表格**（表只留最近六档）。抄在这里备查：
> x64 `2274D26A419750BAD1737C53FB1A742665DE0842057C2B0BA23B2A5C94C32797`（31,971,840 字节）/
> x86 `DC114DC239FEF616A0997E01B4087F342B350D2741E3ACEE2A513EB417B17E04`（24,361,984 字节）。
> 这两行**只有本段抄录为证**：`1.10.0+ui` 晚于 HEAD（`8db175f` 停在 1.9.3），git 里没有第二处能数回来，
> 与 1.9.3 那两行「HEAD 表里还留着」的情况不同——所以这一段别删。

> **2026-09-24：`1.12.0+ui` 已出两份产物**（连接编辑框的 SSL 分区：范围拍板、两家缺省语义不等价、
> 以及本轮抓到的两个缺陷（换引擎不复位、`encrypt=required` 不是驱动认的值）全部见 6.13 与第十一节同日行）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 未提交改动 37 条**（24 改 + 13 新增，
> `git status --porcelain` 现数）。**本份产物没有对应的提交**（用户未要求提交，与 1.10.x/1.11.0 同口径）。
> 这 13 份未跟踪文件里**只有三份是本轮新开的**（下面逐名列出），其余来自更早几轮（如 1.10.0 那批的
> `dsn.go`、`badge_width_test.go`）；上一轮记的 29 条与本轮的 37 条不是同一份集合，差在哪几条本轮不逐一对账。
> 本批改动落在 8 个文件：`internal/config/dsn.go`、`internal/config/dsn_test.go`、`internal/modules/settings/view.go`、
> `internal/modules/sql_query/postgres_live_test.go`（只加了一段注释）、`internal/version/version.go`，
> 另新增三份测试 `internal/modules/settings/ssl_click_test.go`、`internal/modules/settings/dsn_driver_test.go`、
> `internal/modules/sql_query/mssql_ssl_live_test.go`。
> （`internal/config/profile.go` 里与本批有关的只有 `Option()` 那一个读键 helper，磁盘时间也是今天，
> 但 HEAD 停在 1.9.3、本批与 1.11.0 都没提交，用 git 分不出这一格属于哪一轮，所以**不列进上面的计数**。）
> 其中 `dsn.go`/`dsn_test.go`/`postgres_live_test.go` 三份仍是**未跟踪**状态（1.11.0 那一批就是），本轮的三份新测试
> 同样未跟踪 —— 所以 `git diff --stat` 既数不到它们、也数不到本批，别拿那个数字当本批工作量。
> 按 8.4 走 **MINOR 一档**（`1.11.0+ui` → `1.12.0+ui`）：界面上多了一个勾选框与三行证书路径、多了三个按资产
> 持久化的连接参数（`encrypt`/`trustservercertificate`/`certificate`），是用户看得见的新能力，不是纯修错。
> **字节数**：x64 与 x86 **各 +27,136**（31,973,376→32,000,512 / 24,363,520→24,390,656）。两份同幅、且幅度和
> 「一整区新 UI 控件 ＋ 三份新测试的常量与字符串」对得上；仍只对上一份成立，别拿增量当绝对证明。
> **产物的号另有独立证据**：两份 exe 里 `grep -a -c -F "1.12.0+ui"` 各得 2（用 `-F`，理由见更早那两段）。
> 构建后 `ls bin/*~` 为空，没有 `.exe~` 旧产物残留。
> **一次时间差要说清**（这一段的存在意义就是防它）：修 `encrypt=required` → `mandatory` 落在 13:59，
> 构建落在 14:09 —— 所以表里那对哈希**是**修好之后的那一版；构建之后又把 8.3 全量重跑了一遍并现算哈希，
> 与表格逐字相同。交付前闸门（全部在负对照还原之后重跑）：gofmt 干净；`go test ./internal/... ./cmd/studio -count=1`
> 14 个包全 `ok`（settings 17.8s、sql_query 49.1s，含实机那条被 `DBOPS_LIVE` 挡在门外的跳过）；vet(amd64) 与
> vet(386) 均 exit 0；`go run ./cmd/themecheck` **93 PASS / 0 FAIL、19 图，条数一字未变**（本批新增的都在编辑表单里，
> 而 `themecheck` 的 settings 夹具只渲染资产列表，见 8.3 那段的口径）；`bash build.sh` 两份产物成功。
> **本轮回填把 `1.9.3+ui` 两行移出表格**（表只留最近六档）。抄在这里备查：
> x64 `3AADBAE947E65B6E0093655E33EC9752589E4BCD9B5D4D45A94AC9852E658B90`（31,721,984 字节）/
> x86 `F55E6EB51A31713963528B9ADBED096B99434FB0035E7FC86CAC9A7A3CB267B7`（24,123,392 字节）。
> **和之前几档同理，不是只手抄为证**：`1.9.3+ui` 正是 HEAD 那一笔提交的版本，它的两行还留在
> `git show HEAD:doc/DEVELOPMENT.md` 那张表里，随时能数回来。

> **2026-09-24：`1.11.0+ui` 已出两份产物**（PG「测试连接」在无 TLS 实例上硬失败那一刀：根因、
> 缺省档取舍与负对照全部见第十一节同日行与 6.12.9）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 未提交改动 29 条**（20 改 + 9 新增，
> `git status --porcelain` 现数，与 1.10.3 那一轮同一份未提交集合），**本份产物没有对应的提交**（用户未要求提交）。
> 本批改动落在 6 个文件：`internal/config/dsn.go`、`internal/config/dsn_test.go`、`internal/modules/settings/view.go`、
> `internal/modules/settings/engine_test.go`、`internal/modules/sql_query/postgres_live_test.go`、
> `internal/version/version.go`（`doc/DEVELOPMENT.md` 另计）。其中 `dsn.go`/`dsn_test.go`/`engine_test.go`/
> `postgres_live_test.go` 四个文件仍是**未跟踪**状态（1.10.0 那一批新增的），所以 `git diff --stat` 数不到它们——
> 本轮的净增行数不单独报，别拿 `git diff` 的数字当本批工作量。
> 按 8.4 走 **MINOR 一档**（`1.10.3+ui` → `1.11.0+ui`）：新增了一个按资产持久化的连接参数（`Options["sslmode"]`）
> 与设置中心的一个下拉，不是纯修错；多一种能连上的现场属新能力。
> **字节数**：x64 与 x86 各 **+3,072**（31,970,304→31,973,376 / 24,360,448→24,363,520），两份同幅变大，
> 与「加一个下拉控件 ＋ 一段档位表」同向。仍只对上一份成立，别拿增量当绝对证明。
> **产物的号另有独立证据**：两份 exe 里 `grep -a -c -F "1.11.0+ui"` 各得 2（用 `-F`，理由见上一段）。
> 构建后 `ls bin/*~` 仍为空，没有 `.exe~` 旧产物残留。
> **交付前闸门**：gofmt 干净；`go test ./internal/... ./cmd/studio -count=1` 14 个包全 `ok`；
> vet(amd64) 与 vet(386) 均 exit 0；`go run ./cmd/themecheck` **93 项 / 19 图一字未变**（本批没有新的离屏可画之物：
> `themecheck` 的 settings 夹具只渲染资产列表，编辑表单不在其中，见 8.3 那段的口径）；`bash build.sh` 两份产物成功。
> **一次时间差要说清**：本批那次「把 `PostgresDSN` 改回只在 require 才写、看测试翻红」的负对照发生在**构建之后**，
> 改完即还原（`dsn.go` 现 63 行、第 59 行仍是无条件 `q.Set("sslmode", …)`），还原后 14 包 test、vet(amd64)、vet(386)、
> gofmt 又整批重跑一遍全绿 —— 所以表里那对哈希对应现在树上的这份源码，不是被改坏过的那一版。
> **本轮回填把 `1.9.2+ui` 两行移出表格**（表只留最近六档）。抄在这里备查：
> x64 `B526330D06C6EE6F863BB393D151E05973F89396AA74FC62A4F6B69465366420`（31,704,064 字节）/
> x86 `EFABD443A83FD743C6BE8F6DEB21202C64BE1207FA09F3202CA2C708F695D6DB`（24,105,984 字节）。
> **与 1.9.1 那两串同理，它们不是只手抄为证**：`git show HEAD:doc/DEVELOPMENT.md` 那张表里还留着。

> **2026-09-24：`1.10.3+ui` 已出两份产物**（IME 预编辑串画到框外那一刀：取证、根因、四条已排除的假设与
> 一条没猜掉的矛盾，全部见第十一节同日行）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 未提交改动 29 条**（20 改 + 9 新增，
> `git status --porcelain` 现数），**本份产物没有对应的提交**（用户未要求提交，与 1.10.1/1.10.2 同口径）。
> 本批新增的只有 `third_party/gioui/app/os_windows.go` 一个文件（`git diff --stat` 该文件：**21 插 5 删**，
> 净 +16 行 = 一个 15 行的 helper（8 行注释 + 7 行代码）＋两处调用点），其余 28 条与 1.10.2 那一批是同一份未提交改动。
> 按 8.4 走 **PATCH 一档**（`1.10.2+ui` → `1.10.3+ui`）：纯修错、没有新能力，但产物重出了，所以号必须动。
> **字节数这一轮又能读方向**：x64 **+512**、x86 **+1,024**，两份都变大，与「净加一个 helper」同向。
> 但**只对上一份成立**——中途我把 helper 插到了 `cancelIMEComposition` 的注释块与它的 `func` 之间（那次误插让
> 那个函数丢了文档注释），重排后重编过一次，所以本节最初回填的那对哈希**不是**最终交付物的哈希：
> 表里这两串是**重排之后那一次构建**的，`sha256sum` 现算。**辨认同一次构建仍以哈希为准**，两份都换了。
> **产物的号另有独立证据**：两份 exe 里 `grep -a -c -F "1.10.3+ui"` 各得 2，`1.10.2+ui` 与 `1.10.1+ui` 各得 0。
> 仍然**用 `-F`**（理由见上一段）。
> **上一段末尾关于 `DbOpsStudio-x86.exe~` 的那句已经不成立了**：本轮构建后 `ls bin/*~` 为空，本方没做过任何
> 删除动作，它随本方之外的机制消失。于是 **`1.10.1+ui` x86 那一行哈希在盘上没有任何实物凭据了**，只剩表格
> 那一行加上「`~` 文件当时与它逐字节相同」这段记述。这正是「表只留最近六档、移出的行把哈希抄进注里」这条
> 规矩存在的理由——也顺手说明为什么抄进来的哈希要标清出处（下一个注块给了 `git show HEAD:` 这条可复算的路）。
> **本轮回填把 `1.9.1+ui` 两行移出表格**（表只留最近六档；`1.9.0+ui` 那两行在上一轮已移出，哈希记在上一段）。
> `1.9.1+ui` 抄在这里备查：x64 `290371BF8AB6DCF1916992D945CF8EB6DB44597E1140A9403EF26857C00EA3D3`（31,703,552 字节）/
> x86 `0ADF8CE4D529890FDCF5F8FF85F50D3FFE603CC25F4C6950F578C0C260CAA352`（24,105,984 字节）。
> **这两串不是只手抄为证**：`git show HEAD:doc/DEVELOPMENT.md` 里那张表（HEAD 是 1.9.3 那一档的提交）还留着这两行，
> 随时能数回来；`1.9.0+ui` 那两行同理，也在同一张表里。
> **交付前闸门**：gofmt 干净（`internal cmd` 与本批改的那个 vendored 文件各单查一遍）；
> `go test ./internal/... ./cmd/studio -count=1` 14 个包全 `ok`；vet(amd64) 与 vet(386) 均 exit 0；
> `themecheck` **93 PASS / 0 FAIL**，条数与上一轮相同——本批改的是系统 IME 窗口的锚点，不进 Gio 的绘制管线，
> 没有可像素化的变化。**另加跑的一路（不是新闸门条目）**：`go test`/`go vet` 那几条走的是 `./internal/...`，
> 而 `third_party/gioui` 是靠 `replace` 引的**独立模块**，这些模式**根本不编译 `app` 包**；真正编译它的是
> `build.sh`（`cmd/studio` 链接 `gioui.org/app`，两个架构各一次）。为了不把「构建到一半才发现编译不过」当反馈，
> 本轮在 `third_party/gioui/` 目录里额外 `go build ./app/...` 跑了 amd64 与 386 各一次，均 exit 0。
> **仍未闭合的两条**：① 老那条没变——`DBOPS_LIVE=postgresql` 实跑 **FAIL**（`postgres_live_test.go:26` 报
> 「配置里没有 postgresql 连接」，本机没有登记 PG 资产、凭据不猜），见 §10.1 与 §10.3 末条；
> ② 新那条——**本批这一刀只能实机验收**：无头进程里没有 IME 会话，`WM_IME_COMPOSITION` 不会被合成，`app` 包
> 既有的 `FuzzIME`／`TestEditorIndices` 也都不驱动 `windowProc`，所以九项闸门全绿**不等于**这条修好了。
> 实机清单见 §10.3「编辑数据库连接表单的中文输入」那条。
> 本表的号必须与 `version.Current` 一致——`internal/version` 的第三条闸门就是查这件事。

> **2026-09-24：`1.10.2+ui` 已出两份产物**（6.12.8 那一刀：右键「查看源码」对 PostgreSQL 根本走不通。根因、
> 修法、闸门为什么上一轮没抓到，全部见 6.12.8）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 同一批 28 个文件的未提交改动**（19 改 + 9 新增，
> `git status --porcelain` 现数），**本份产物没有对应的提交**（用户未要求提交，与 1.10.1 那一份同口径）。
> 比上一份记录的 26 个文件多两个，多出来的正是本批动的 `mysql_test.go`（−19 行）与 `view_test.go`（−11 行），
> 两处的 diff 内容就是删掉 `schemaMenuSQL` / `schemaNodeObjectName` 的断言——**上一轮这两个文件相对 `8db175f` 是干净的**。
> 按 8.4 走 **PATCH 一档**（`1.10.1+ui` → `1.10.2+ui`）：口径见 6.12.8 末——「PG 查看源码」是 6.12.2 表格上
> 早已承诺的一档，这一轮是**兑现承诺**而不是新增能力，所以不动 MINOR。
> **这一轮字节数能当方向读，但读不出范围**：x64 −2,048、x86 −2,560，**两份产物都变小了**。这与历次「只加不减」
> 不同，方向对得上本批的实际收支：删掉整条 `schemaMenuSQL`（`8db175f` 的 view.go:3866–3891，26 行）与
> `schemaNodeObjectName`（同处 3852–3864，13 行），加进来的只有 `loadSchemaSource` 的一档 `case`、两个纯谓词和菜单那一层过滤。变小是「净删代码」的证据，
> 不是「改动小」的证据——具体抵了几字节 PE 说不清，所以辨认同一次构建仍以哈希为准，两份都换了。
> **产物的号另有独立证据**：两份 exe 里 `grep -a -c -F "1.10.2+ui"` 各得 2，`1.10.1+ui` 与 `1.10.0+ui` 各得 0，
> 排除了「旧文件改名」。**注意用 `-F`**：BRE 里 `+` 是字面量、`\+` 才是 GNU 的「一次以上」量词，所以
> `grep -c '1\.10\.2\+ui'` 数的是 `1.10.2ui`／`1.10.22ui`，对真串**恒得 0**，会把你引向「产物没更新」的错判。
> **`themecheck` 仍是 93 项像素断言 + 19 张截图，一条不多一条不少**：本批全在右键动作层与方言 SQL 的接线上，
> 唯一用户看得见的是「某家方言没接入时菜单少一行」，那属于条目数、不属于像素档。
> **闸门条数**：`postgres_test.go` 由 22 条到 **24 条**（净增 2 = 新增 3 条 − 随死代码删掉的 1 条），
> 数法仍是 `^func Test`；`view_test.go` 44 条、`mysql_test.go` 4 条。实机那一路本轮只改了第 5 步的调用点
> （由直接调 `postgresSourceSQL` 改成走 `loadSchemaSource`），默认配置下 4 条 `TestLive*` 全部 SKIP。
> **交付前闸门**：gofmt 干净；`go test ./internal/... ./cmd/studio -count=1` 14 个包全 `ok`；
> vet(amd64) 与 vet(386) 均 exit 0；`themecheck` 93 PASS / 0 FAIL。**仍未闭合的那条没变**：
> `DBOPS_LIVE=postgresql` 实跑 **FAIL**（`postgres_live_test.go:26` 报「配置里没有 postgresql 连接」，本机没有
> 登记 PG 资产、凭据不猜），PG 这条链路**在真服务器上还没通过**，见 §10.1 与 §10.3 末条。
> 上一份 `1.10.1+ui` 的哈希仍列在本节开头的产物表里备查，产物文件已被本批覆盖。**本轮回填时把 `1.9.0+ui` 那两行移出表格**（表只留最近六档），
> 它们的哈希在这里备查：x64 `BB6A4AF5BB4C2B8867DA794D1871E5239DE60F63EFAA909A64C6DA20686730E6`（31,703,552 字节）/
> x86 `8ADD5385DA5C40E6F3470A865FE2DCDBCFE9B07F4473A7C21F8C6B97C490DBE0`（24,105,984 字节）。
> **`bin/` 里多了一个 `DbOpsStudio-x86.exe~`，不是本方脚本产出，也未清理**：`build.sh` 全文只有 `-o` 与那句
> `rm -f` 旧名（`studio.exe` / `studio-x86.exe`），没有任何写 `~` 的逻辑；它是被本次构建覆盖的**上一份 x86 产物**，
> 由外部机制（备份/同步一类）改名留下的。指纹可对上：24,361,984 字节、SHA-256 `EAE6EAEE…FA2C6A3C`，与本表
> `1.10.1+ui` x86 那一行逐字节相同，里面 `grep -a -c -F "1.10.1+ui"` 得 2。**它因此是 1.10.1 那档 x86 哈希目前在盘上
> 的唯一实物凭据**（同档的 x64 已被真覆盖，只剩表里那串哈希）——所以**留着不删**，与 1.9.1 那轮记下的同名文件同一处置。
> **（这一段写于 `1.10.2+ui`：当时该文件确实在盘上。`1.10.3+ui` 那轮构建后 `ls bin/*~` 已为空，本方没删过它——
> 按现在的盘上状态读这段会误判，更正见下一段。）**
> 交付时按文件名取 `DbOpsStudio.exe` 与 `DbOpsStudio-x86.exe` 两份即可，带 `~` 的不是产物。
> 本表的号必须与 `version.Current` 一致——`internal/version` 的第三条闸门就是查这件事。

> **2026-09-24：`1.10.1+ui` 已出两份产物**（6.12.7 那两处 review 补刀，代码只有 `sql_query/postgres.go` 与它的闸门）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 同一批 26 个文件的未提交改动**（17 改 + 9 新增，
> `git status --porcelain` 现数），**本份产物同样没有对应的提交**（用户未要求提交）。
> 按 8.4 走 **PATCH 一档**（`1.10.0+ui` → `1.10.1+ui`）：两处都是修错、没有新能力，但产物重出了，所以号必须动。
> **这一轮字节数与上一份完全相同**（x64 都是 31,971,840、x86 都是 24,361,984）：改动只有两段 SQL 字符串字面量，
> 合起来 27 字节（`pg!_%' ESCAPE '!'` 那半 12、`ORDER BY p.oid` 那半 15），落在同一个已对齐的节里被吞掉 ⇒
> **尺寸不能当证据，哈希才是**（两份都换了）。这与 1.9.x 那几轮「尺寸不变、哈希变」是同一件事，
> 只有 1.10.0 那次因为真加了依赖才看得出字节差。
> **产物的号另有独立证据**：两份 exe 里 `grep -c "1.10.1+ui"` 得 2、`grep -c "1.10.0+ui"` 得 0，
> 排除了「旧文件改名」。
> **`themecheck` 仍是 93 项像素断言 + 19 张截图，一条不多一条不少**：本批全在方言 SQL 与闸门里，没有可像素化的变化。
> **交付前闸门**：gofmt 干净；`go test ./internal/... ./cmd/studio -count=1` 14 个包全 `ok`；
> vet(amd64) 与 vet(386) 均 exit 0；`themecheck` 93 PASS / 0 FAIL。**仍未闭合的那条没变**：
> `DBOPS_LIVE=postgresql` 本机没有 PG 资产、凭据不猜，PG 这条链路**在真服务器上还没通过**（见 §10.1 与 §10.3 末条，
> 那里第 ②④ 两查已按 6.12.7 改成双向/带重载条件）。上一份 `1.10.0+ui` 的哈希记在下表备查，产物文件已被本批覆盖。
> 本表的号必须与 `version.Current` 一致——`internal/version` 的第三条闸门就是查这件事。

> **2026-09-24：`1.10.0+ui` 已出两份产物**（PostgreSQL V1 ＋ §6.11 网格选中格失焦清除，机制与逐文件落点见 6.12.6 与 6.11）。
> 源码状态：分支 `feat/ui-phase6-dark-ops` 的 `8db175f` **＋ 本批 26 个文件的未提交改动**（17 改 + 9 新增）。
> **本份产物没有对应的提交**——用户本轮未要求提交，与 1.9.3 那一份「提交后再构建」的记录不同，读表时按这条认账。
> 按 8.4 走 **MINOR 一档**（`1.9.3+ui` → `1.10.0+ui`）：新增一种数据库引擎是向后兼容的新能力，用户看得见
> （设置里多一个引擎档、对象树多一型、徽章多一档）。
> **这一轮的字节数可以当范围读**：x64 +249,856、x86 +238,592 字节——**副本 Phase 6 以来第一次动 `go.mod`**，
> 新依赖 `github.com/lib/pq v1.10.9`（纯 Go）连同 `pq/oid`、`pq/scram` 三个包真的进了产物
> （`go list -deps ./cmd/studio` 里数得出这三行），不是历次那种「PE 按节对齐、看不出改动大小」。
> **产物的号有独立证据**：两份 exe 里 `grep -c "1.10.0+ui"` 得 2、`grep -c "1.9.3+ui"` 得 0，
> 说明嵌入的确实是新号而不是旧文件改名。
> **`themecheck` 仍是 93 项像素断言 + 19 张截图**：本批改的是方言 SQL、连接串、列宽常量与「什么时候不画选中底」，
> 一条像素断言都没新增（原因见 6.11 与 6.12.6 偏离 2），条数不变本身就是「没有偷偷扩夹具」的证据。
> **交付前闸门**：gofmt 干净；`go test ./internal/... ./cmd/studio -count=1` 14 个包全 `ok`（含 `cmd/studio`）；
> vet(amd64) 与 vet(386) 均 exit 0；`themecheck` 93 PASS / 0 FAIL。**未闭合的一条**：`DBOPS_LIVE=postgresql`
> 实跑 FAIL（本机没有 PG 资产，凭据不猜），所以 PG 这条链路**在真服务器上还没通过**，见 §10.1 与 §10.3 末条。
> 上一份 `1.9.3+ui` 的哈希记在这里备查：x64 `3AADBAE9…52E658B90` / x86 `F55E6EB5…3CB267B7`。
> 本表的号必须与 `version.Current` 一致——`internal/version` 的第三条闸门就是查这件事。

> 2026-09-23 随「抬档改动的独立审查 + 三个副作用的连带修复」重建（发现与结论见 3.21 与 3.22，实机项见 10.2 末条）。
> 按 8.4 走 **PATCH 一档**（`1.9.1+ui` → `1.9.2+ui`）：新增 `ColorDisabled` 一个色板 token、13 处文字墨色改
> `ColorOnPrimaryContainer`、1 处元数据列由弱化档提到次要档，全部是修错与配色调整，**没有新增用户可见能力**。
> **字节数这次能当范围读**：x64 +512（新增一个 token 与一处分支注释进常量区），x86 尺寸不变、哈希变。
> 上一份 `1.9.1+ui` 的哈希记在这里备查：x64 `290371BF…65366420` / x86 `0ADF8CE4…C260CAA352`。
> **`themecheck` 仍是 93 项像素断言 + 19 张截图**：本轮改的都是文字墨色，而像素断言采的是容器色与线色
> （`af-edge`、`*-border`、`cell-sel` 等），排序表头那条 `sort-ink` 走的是色相主导判据，换色后仍 PASS。
> 本表的号必须与 `version.Current` 一致——`internal/version` 的第三条闸门就是查这件事。

> **2026-09-24：`1.9.3+ui` 已出两份产物**（源码为 `feat/ui-phase6-dark-ops` 的 `4556eb8` + 本条回填，**未推送**）。
> 上一轮写在 3.23 里的那笔（实机报回的「下拉点别处不收起」）与同日的 SQL 查询六条只读修复，**第一次进交付物**——
> 上表 `1.9.2+ui` 那两份是 09-23 随「抬档改动的独立审查」重建的，**既不含下拉修复、也不含那六条**。
> 三笔的根因、取值与闸门见 3.21–3.23、6.3.6 与第十一节 09-23/09-24 那四行；逐笔提交前都按 8.3 在合并后的树上
> 重跑过：gofmt 干净、`go test ./internal/... ./cmd/studio` 14 包全绿、vet(amd64+386) 零告警、`themecheck` 93 项全过 / 19 张。
> 按 8.4 走 **PATCH 一档**（`1.9.2+ui` → `1.9.3+ui`）：命中区 defer、文字墨色、只读路径的反馈与导出转义，
> **没有新增用户可见能力**。**字节数这次能当范围读**：x64 +17,920 / x86 +17,408，因为本批新增 4 个源文件与若干分支、
> 代码布局真的动了（对照 09-23「只改两个色值时 x64 +512、x86 尺寸不变」那条记录）。
> **`themecheck` 仍是 93 项像素断言 + 19 张截图**：本批改的是命中区、色值与文案，而像素断言采的是容器色与线色。

> 上一份 `1.9.1+ui`：2026-09-23 随「第三级文字墨色抬档」重建（根因、取值与闸门见 3.21）。按 8.4 走 **PATCH 一档**
> （`1.9.0+ui` → `1.9.1+ui`）：只改了 2 个色值，没有新增用户可见能力，也没改任何文案口径。
> **字节数与上一份逐字节相同**（x64 31,703,552 / x86 24,105,984），哈希不同——改的是 `image/color` 常量，
> 代码布局没动，PE 尺寸由节对齐决定。这又是一条「字节数不能当改动范围读」的实例（本表已记过五次）；
> 其中 x86 那份的**旧产物被留在 `bin/DbOpsStudio-x86.exe~`**（哈希即下表 `8ADD5385…`），不是我方脚本产出，未清理。
> `themecheck` 的 93 项像素断言与 19 张截图条数都没变，也说明这是一次纯色值改动。
> 本表的号必须与 `version.Current` 一致——`internal/version` 的第三条闸门就是查这件事。

> 上一份 `1.9.0+ui`：2026-09-23 随「DataGrid 列筛选」重建（八条口径与五处偏离见 6.10 第 8 小节，规范见 3.4/3.7，使用说明见 §七 第 13 条，
> 实机核对见 10.3 末条）。按 8.4 走 **MINOR 一档**（`1.8.0+ui` → `1.9.0+ui`）：表头右键弹筛选面板、结果带改报
> 「共 M 行 · 命中 N」、生效列表头底边多一条主色短带，三条都是用户看得见的新能力，不是纯样式。
> 上一份 `1.8.0+ui` 的哈希记在这里备查：x64 `8E96BF41…687415C7` / x86 `13DE9FA1…0CA78FA0`。
> **这一轮的字节数可以当范围读**，与 `1.7.0+ui`／`1.7.1+ui`／`1.8.0+ui` 那三段「PE 按节对齐、看不出改动大小」的
> 记录不同：本轮新增一块 566 行的生产文件 `components/datagrid_filter.go`，增量 x64 +35,840、x86 +32,256 字节，
> 落在「一个新组件文件 + 五处列定义 + 一句 `ClearFilters()`」的实际范围内，也与新增代码量同一数量级。
> **不是新依赖**：本轮 `go.mod` 一个字没动，vendored `widget`/`gesture`/`list` 也没动——筛选复用的是排序那层已有的置换。
> 本表的号必须与 `version.Current` 一致——`internal/version` 的第三条闸门就是查这件事。

> 上一份 `1.8.0+ui`：2026-09-23 随「网格单元格悬停档 + 逻辑读热力条」重建（方案与落地结果见 6.9，规范见 3.5.1/3.7）。
> 按 8.4 走 **MINOR 一档**（`1.7.1+ui` → `1.8.0+ui`）：指针划过结果网格任意一格即铺底、MSSQL 跟踪的「逻辑读」
> 列改画热力条，两条都是用户看得见的新呈现，不是纯样式修复。上一份 `1.7.1+ui` 的哈希记在这里备查：
> x64 `1B0E0EF9…DF03123` / x86 `0D58B318…8A72172A`。
> **字节数不能当范围读**：本轮增量 x64 +512、x86 +512 字节，与上一轮「只改一处行高」的 +1,536/+1,024 同量级，
> 而这一轮实际改了三个生产文件、新增 9 条单测与 16 条像素断言——PE 按节对齐的粒度第五次看不出改动范围。
> **不是新依赖**：本轮 `go.mod` 一个字没动，vendored `widget`/`gesture` 也没改（悬停档读的是每格已有那只
> `gesture.Click` 现成导出的 `Hovered()`）。

> 上一份 `1.7.1+ui`：2026-09-23 随实机报回的第一条「纳管态势，4 个卡片高度不一致」重建（根因、修法与两道负对照闸门见 6.8 第 6 小节末段）。
> 按 8.4 走 **PATCH 一档**（`1.7.0+ui` → `1.7.1+ui`）：四张 KPI 卡的行高对齐是纯样式，既没有新增用户可见能力，
> 也没有改任何文案口径——「未采集」还是「未采集」，一格数字都没多。上一份 `1.7.0+ui` 的哈希记在这里备查：
> x64 `7926A838…C22D97F0` / x86 `E2CCAA0C…5399996E`。
> **字节数不能当范围读**：那一轮只改了一处行高、加了两道闸门，增量 x64 +1,536、x86 +1,024 字节，仍是 PE 按节
> 对齐的粒度，与「七项工作台」那档的 +5,632/+4,096 同量级——**两档改动的实际范围差着一个数量级，字节数看不出来**。
> **不是新依赖**：那一轮 `go.mod` 也一个字没动。

> 上一份 `1.7.0+ui`：2026-09-23 随「开发七项工作台」重建（把 10.3 七项里能代码化的那一半收进闸门，逐条落点见 6.8 第 6 小节的
> 「同日第二批」段，收窄后的实机条目见 10.3 末条）。按 8.4 走 **MINOR 一档**（`1.6.0+ui` → `1.7.0+ui`）：
> 卡上的「跟踪」现在会把目标模块的实例下拉拨到那一台、态势栏常驻快照时刻、工作台把自己折进取证串，
> 三条都是用户看得见的新能力，不是纯样式。上一份 `1.6.0+ui` 的哈希记在这里备查：
> x64 `A2C0BC75…A772E4C2` / x86 `E7F62EC9…0D1B545D`。
> **字节数不能当范围读**：那一轮改动不小（一处静默缺陷的修复 + 三个新纯函数 + 两个模块侧新入口），
> 增量却只有 x64 +5,632、x86 +4,096 字节，且与 `1.3.0+ui` 那档的 x64 增量逐字节相同——PE 按节对齐，
> 这个量级落在同一格里。这也是 8.4 强调「哈希只用于辨认同一次构建、辨不了改动大小」的第三个实际用例。
> **不是新依赖**：那一轮 `go.mod` 一个字没动。

> 上一份 `1.6.0+ui`：2026-09-23 随「工作台按原型 `view-bench` 重构」重建（四条口径与落点见 6.8、实机核对见 10.3 末条）。
> 是新增的用户可见能力（四带真数据看板 + 跨模块快照装配 + 收藏置顶），按 8.4 走 **MINOR 一档**
> （`1.5.0+ui` → `1.6.0+ui`）。改动全部编进字节码（`home/snapshot.go` 与 `view.go` 的四带、
> `ui/layout/workbench.go` 的装配、四个模块侧只读访问器、`blocker.go` 的按 SID 构链），两份都变大：
> x64 +140,800 字节、x86 +122,880 字节——比面板级的 `1.4.0+ui`（+77,824/+74,240）大一档，
> 与「整块重写一个视图 + 四个模块侧新增只读访问器 + Shell 侧装配」的范围相称。
> **不是新依赖**：那一轮 `go.mod` 也一个字没动。
> 再上一份 `1.5.0+ui` x64 `15625A00…D949B68` / x86 `CB985551…FE64080`，
> 再上一份 `1.4.1+ui` x64 `6D1DD390…AD7C05F` / x86 `4230BEAD…D4656D3D`。
> **其中 `1.5.0+ui` 那串 x64 在文档里只写了 63 位十六进制**（抄录时掉了一位，SHA-256 应为 64 位），
> 而该二进制已被后续构建覆盖、无从复核，所以它只能当「一次构建的近似指纹」用，不要拿去做校验比对。

> 上一份 `1.4.1+ui`：2026-09-23 随「SFTP 上传行退回列表上方」重建（用户退回上一条的一处越界，口径见 6.5.4 末的**当日更正**、
> 实机核对见 10.3 第 ⑩ 条）。纯布局回退、没有新增能力，按 8.4 走 **PATCH 一档**（`1.4.0+ui` → `1.4.1+ui`）。
> 这次改的是 `layoutSFTPDrawer` 里两个 `FlexChild` 的先后次序，代码尺寸没变、PE 又按节对齐，所以**两份字节数
> 与上一份完全相同、只能靠哈希分辨**——与 `1.2.1+ui`／`1.2.0+ui` 那一对是同一个现象，也正是本节末尾
> 「哈希只用于辨认同一次构建」那条的第二个实际用例。上一份 `1.4.0+ui` 的哈希记在这里备查：
> x64 `DE440101…B7D0298` / x86 `E65019E6…DF59EADA`。

> 再上一份 `1.4.0+ui`：同日随「SFTP 面板重排 + 多选 / 排序 / 过滤 / 批量传输」重建（口径与取舍见 6.5.4）。
> 是新增的用户可见能力，按 8.4 走 MINOR 一档（`1.3.0+ui` → `1.4.0+ui`）。改动全部编进字节码（列头排序控件、
> 过滤框、面包屑可点段、多选集合与递归删除/上传的调用链），所以两份产物都变大了：x64 +77,824 字节、
> x86 +74,240 字节——比上一档的 +5,632/+3,584 大一个量级，与这次的面板级改动范围相称。新增的是客户端侧
> 逻辑与 `lucide_data.go` 里的图标字形，未引入新依赖，因此增量集中在 `ssh_terminal` 包自身。

> `1.3.0+ui`：同日随「SSH 终端 ANSI 配色按背景明暗分档」重建（口径与取舍见 6.5.3、实机核对见 10.3）。也是新增的
> 用户可见能力，按 8.4 走 MINOR 一档（`1.2.1+ui` → `1.3.0+ui`）。和它的前一份不同，这次改动会编进字节码（多了一整张浅档色表、
> 加粗按档分向、换档时的重映射），所以两份产物都变大了：x64 +5,632 字节、x86 +3,584 字节。再上一份是同日 PATCH 一档
> 的「SSH 终端中文输入法残留」，只动 vendored 驱动里的语句、PE 按节对齐，因此**它的两份字节数与 `1.2.0+ui` 完全相同**、
> 只能靠哈希分辨（x64 `1B3F45C0…E897D1` / x86 `63B14573…F62868`）。

> 同日更早的三次重建：「结果集选中格并入主题选中档」（`1.1.3+ui`，见 3.5.1/3.7）、「排序箭头不再挤掉列名」
> （`1.1.2+ui`，见 3.7）与「弹窗动作区按钮配对」（见 3.10.3）；再上一份是「执行存储过程」弹窗的两处实机缺陷修复（见 6.3.5）。

> 窗口标题末尾带版本号（副本见上表，冻结基线 `20260903a` ≙ 追认的 `1.0.0`），用于确认运行的是哪一份产物；
> 副本每次出交付构建都要按 8.4 递增号并更新本表。
> 哈希只用于辨认「同一次构建」：PE 头里有链接时间戳，源码不变重新构建哈希也会变，因此比对哈希前要先看字节数是否一致。
> 程序文件名统一为 `DbOpsStudio`，构建产物使用 Windows GUI 子系统，不会额外弹出 CMD 窗口。
> 基线的两份产物哈希以 `d:\Codes\DevTools\db_ops_studio\doc\DEVELOPMENT.md` 为准，副本不覆盖、不重签基线产物。

---

## 十、已知问题与 TODO

### 10.1 待联调

- MSSQL XEvent 临时会话的真实创建 / 销毁。
- Oracle V$SESSION 轮询与 10046 Trace 的真实数据库验证。
- SQL 查询模块真实执行、Schema 树真实加载已实现；仍需在 MSSQL/Oracle/MySQL/MariaDB/**PostgreSQL** 真实库验证权限、超大结果集、中文对象名、特殊字符标识符和不同字符集。
- **PostgreSQL 一条完整连接路径都还没在真服务器上走过**（2026-09-24 接入 V1，见 6.12 / 6.12.6）：
  闸门已落成 `sql_query/postgres_live_test.go`（跑法 `DBOPS_LIVE=postgresql go test ./internal/modules/sql_query -run TestLivePostgres -count=1 -v`），
  但本机没有登记 PG 资产 ⇒ 实跑 **FAIL 并说明「配置里没有 postgresql 连接」**，不是 SKIP 也不是通过。
  本机 5432 上确实有 `postgres.exe` 在监听，差的只有凭据，而资产是加密存储的 ⇒ **凭据不由我猜**（同 MySQL 那一条的处置）。
  待实机确认的四查与三条额外风险逐条列在 10.3 末条。
- 「执行存储过程」弹窗（6.3.5）的三方言 OUT 回读：脚本与结果集分类有单测，**实机那一条已落成 `DBOPS_LIVE` 闸门**
  （`exec_procedure_live_test.go`，见 8.3）。2026-09-23 已在真实 SQL Server 2019 上跑绿，并当场揪出两处静默缺陷
  （`is_output` 的 `bit`→`bool` 扫描、OUTPUT 形参初值被丢掉，详见 6.3.5 末尾）。
  **MySQL 与 Oracle 两路仍未跑过**：本机没有对应连接（MySQL 端口开着但无凭据，Oracle 无监听），
  闸门会直接 Fail 并说明原因。逐条待确认的内容见 10.3 与下面的三家分工：MSSQL 靠「OUT 的 `SELECT` 是批量里
  最后一条语句」这个前提（过程体内自带 `SELECT` 已实测切分正确，触发器/嵌套过程回显仍待验）；
  MySQL 走会话变量，必须确认两次查询落在同一条连接上（换连接读到的是 NULL）且 `IN OUT` 的 `SET` 前置生效；
  Oracle 的绑定变量对 `REF CURSOR`、对象类型与超长 `VARCHAR2` 的组合未实测。
- API 模块真实业务接口联调；核心 HTTP 请求链路已完成，仍需使用实际环境验证鉴权、代理、自签名证书和大响应接口。
- SSH/SFTP 已完成引擎与仿真层并通过本地回显服务器端到端测试；待真实 Linux 主机联调（top/vim 全屏程序、CJK 输入、大文件传输）。
- 设置中心 Profile 与各模块 `SelectBox` 已接入；仍需验证新增/删除/改名 Profile 后各模块在运行中的边界状态。
  SQL 查询侧已按「资产列表指纹」重建对象浏览器（当前资产的切换不再重建，见第十一节 09-21），新增/删除/改名
  三种列表变化仍需在真实运行时确认。

### 10.2 UI 待完善

- API 脚本测试、OAuth 浏览器授权、WebSocket、GraphQL、gRPC、Postman Collection 暂未实现。
- SelectBox 已支持点击展开的覆盖层下拉菜单，点击外部区域时自动关闭；展开期间接管键盘焦点（避免输入法把字写回上一个编辑器）。
  真实中文输入法下的组合/候选行为已于 2026-09-21 实机验收通过（含游离字符残留与下拉框吞字两类），A/B/C 三项修复关闭。
  下拉的键盘导航（方向键/Home/End/回车/空格/Esc）、鼠标移入跟随与按视口收口的行内滚动已于 2026-09-22 实现（见 3.10.1）。
  「点击外部区域时自动关闭」那句在写下时**只在工具栏那条带子里成立**：2026-09-24 实机报回带子以下点不动，
  根因是收起命中区被容器的重放裁剪吃掉，机制与两条负对照见 3.23。
  **仍未做**：贴近窗口下沿时把菜单翻到主框上方——Gio 不给组件绝对窗口坐标，只能像 3.10.1 那样按整窗高度收口，
  真要翻转得在 vendored `app` 层把窗口原点透出，属于改第三方分支，暂不列入换肤阶段。实机手感（连点、拖出菜单边界、
  高 DPI 缩放下的行高）仍待验收。
- 结果网格的**格级选中**（点一格留下的那块主色底）曾经**只进不出**：全仓没有一条清除路径，焦点已经落到编辑器，
  底色还在，而它唯一的消费者 Ctrl+C 早随焦点失效（取证见 6.11）。**2026-09-24 已修**：`DataGrid` 在每帧末尾查
  `gtx.Focused(&g.gridTag)`，不持焦就把 `selectedRow/selectedCol/selectedWholeRow` 归零
  （`clearSelectionIfUnfocused`，datagrid.go）。原方案里的「单帧 latch」**测下来是多余的**——点格子那一帧发的
  `key.FocusCmd` 走的是立即生效路径（`Router.changeState` 在 `e==nil` 时把新状态并入 `changes[0]`，而 `Focused()` 读的正是它），
  把闩拆掉四条闸门仍然全绿 ⇒ 闩和它的字段一起删了，代价没留下、误导性注释也没留下，过程记在 6.11。
  行级 `Row.Selected`（跟踪页当前行、设置中心当前资产）**仍不在范围内**，那是业务状态不是指针痕迹。
- 动作控件的键盘焦点已于 2026-09-22 改为「归还原持有者」（见 3.13 与第十一节 09-22 行）：`components.KeepFocusHome`
  逐帧登记本帧真正持焦的文本控件，`releaseClickFocus` 在消费点击的同一帧把焦点还给它，点过执行/停止/导出后
  F5、Ctrl+Space 不必再点一次编辑器才生效。
  **登记范围只含文本控件**：DataGrid 的 `gridTag`（只接 Ctrl+C 复制）与下拉框键盘展开时的 `focusTag` 不登记，
  因为 F5/Ctrl+Space 这类快捷键是按编辑器焦点过滤的，还给网格就等于让它们失效；代价是「点行 → 点导出」之后
  Ctrl+C 要再点一次网格，这与归还前（焦点清空、同样失效）相比没有变差。
- DataGrid 已支持垂直虚拟列表、横向滚动、固定/弹性/自适应三种列宽、表头拖动列宽、表头点击排序、
  单元格/整行复制；SQL 查询结果集走自适应列宽并整份呈现（行数由设置中心的「默认行数上限」控制，见 3.19/3.20），
  两张跟踪表与设置中心资产表已开放排序列（见 3.7）。**列筛选已于 2026-09-23 落地**（方案与落地结果见 6.10，
  规范见 3.7）：表头右键弹面板、输入即生效、只影响视图不改 `Rows`。
  **选中档已于 2026-09-23 并入 `OptionVisual`**（原来是单层主色蒙色，浅底上淡得像中性灰，见 3.5.1/3.7）。
  **单元格悬停档也已于同日落地**（方案与闸门见 6.9，规范见 3.7）：每格自带命中区且 `gesture.Click` 本就收
  `Enter/Leave`，所以直接读该格 `Hovered()`、用 `OptionVisual(false, true)` 的悬停档铺**单格**底，选中档压过它；
  三张已有行级悬停的表按「颗粒度跟着可点性走」保持不动。列筛选同批落地（见 6.10），这一条上**剩余的欠账**是
  算子与候选值清单：V1 只有「子串包含」，筛不出「>1000」「介于两值之间」，也没有 Excel 式「勾选已有值」——
  两者都要额外渲染与索引，2026-09-23 过板时明确划在非目标里（见 6.10 第 2 小节），不是遗漏。
  分页曾按「上一页/下一页 + 页码摘要」实现过，2026-09-22 经决定整体删除（原型里没有分页条，也没有跳页
  输入框和每页行数选择器，按约定不在换肤阶段造，见 3.20）。
- SQL 编辑器已支持真彩语法高亮、补全、SQL/JSON 格式化和上下/左右滚动条；后续可继续优化大文本渲染和异步元数据刷新。
  **2026-09-24 订正三条实情**：① 高亮的关键字是**单一合并表**（T-SQL + Oracle + 通用混在一起），
  **不区分方言**；② 补全同样不区方言（`autocomplete.go` 里搜不到任何 `Profile*` 判断）；③ 高亮与格式化
  都按「一份通用规则」处理，`dialectLabel` 以前还是按文本猜的（该条已修，见 6.3.6 的 D6）。
  执行条也没有服务器版本号与 SPID（原型 `view-query` 画了「MSSQL 15.0」「会话 SPID: 59」）。
- **SQL 查询的六条「反馈与刷新」缺陷已于 2026-09-24 修完**（逐条机制与闸门见 6.3.6）。这一轮**没有新增欠账**，
  但刻意留下四笔，都写了理由（**09-26 复核：四笔里 ① ② 后来已经做完，只剩 ③ ④ 是真欠账**）：
  ① ~~**`EXEC`/`CALL`/`GO` 失效**（D3）~~ **09-26 订正：已修**（`GO`/`GO N` 见 `script_exec.go:333-356`，
  `EXEC`/`CALL` 走 `QueryContext` 且结果集经 `NextResultSet` 收全，两条闸门 `script_exec_test.go:157-166` / `:317-345`）。
  **编辑器路径仍欠的只有一件：OUT 参数回读**（今天只有存储过程弹窗有）。
  ② ~~**多结果集只留最后一个**（D4）~~ **09-26 订正：已修**——所有结果集都留在 `page.ResultSets` 里可寻址，
  页签文案也不是写死的，而是 `resultTabLabel` 出的「结果集 N/M (x 行)」（`view.go:1073-1090`）。
  欠的降级成**导航形态**（下拉/上一个/快捷键/来源语句名/逐格导出），见 §6.20 第 13 项。
  ③ **导出没有文件选择框**——仍是 `~/Downloads` + 时间戳命名（重名追加编号已补）。原生目录选择器现在住在
  `ssh_terminal`（`ChooseLocalFolder`），复用要跨模块引用并新增持久化设置项，按 8.4 属 MINOR 档，单独一笔做。
  ④ **`executeQuery` 的死代码与 `internal/db/history.go`**——`executor.go` 的整套 `QueryTab` 无调用者；
  `internal/db` 全仓零引用（含测试），`modernc.org/sqlite` 只被它导入。删死代码要连 `executor_test.go` 一起动，
  且**没有体积红利**（`go list -deps ./cmd/studio` 里既没有 `internal/db` 也没有 sqlite，根本没链进产物），
  故只订正文档、不删代码（见 6.3 表下的注）。
  **④ 于 2026-09-27 拆成两半（订正见 §6.24）**：前一半**已闭合**——`QueryTab` 一族连同 `View.tab`
  死字段与两个随之无用的 import 已删除，而"删它要连 `executor_test.go` 一起动"那句是当时的**推断、非取证**，
  实测 `executor_test.go` 从不引用 `QueryTab`，四个 `readSQLResult*` 测试与 `readSQLResult` 都原样保留
  （它有两个生产调用者：`exec_procedure.go:828/:846`）。后一半**仍开着**：`internal/db/history.go`
  三条前提本轮逐条复跑过（`git grep -l 'internal/db'` 零文件、`modernc.org/sqlite` 只有它导入、
  `go list -deps ./cmd/studio` 里两者各 0 命中），**没有体积红利这条仍然成立** ⇒ 删它只是整洁性问题，
  要删是单独一笔（连带 `go.mod`/`go.sum` 里的 sqlite 依赖），本轮不动。
- **PostgreSQL 已接入 V1**（2026-09-24，机制与逐文件落点见 6.12 / 6.12.6）：连接、对象树（schema → 表/视图/函数/存储过程）、
  查询执行、补全、源码查看五件事可用，设置中心能建 PG 资产，首页与工作台的资产卡也认这一型
  （`EngineBadge` 显式列了 `POSTGRESQL`，落 default 会让小写徽章在按字符串排序时整排跑到大写徽章前面）。
  **V1 明确不含四件事**，是 6.12.4 拍定的边界而不是遗漏：① 「执行存储过程」弹窗与 `CALL` + OUT 回读（V2）——
  右键菜单按 `execProcedureSupportedDialect`（exec_procedure.go:267 的白名单）决定给不给这一档，PG 不在名单里，
  所以不会出现「点进去才报不支持的数据库类型」；PG 是第四种 OUT 形状，接它要单独回归；
  ② 表结构 DDL 导出（`generateTableDDL`）与对象重命名；③ 对象树不列**索引**节点；④ PG 的「跟踪」（只有 MSSQL/Oracle 有 profiler）。
  还有一条**既存欠账在 PG 上一模一样**：高亮与补全是跨方言合并表、不分方言（见上面 6.3.6 D6 那三条订正），
  所以 PG 编辑器里 `TOP`/`NOCOUNT` 这类别家关键字照样会被涂色——这是全套方言共有的欠账，不是接 PG 新造的。
- **SQL 切分器的两个引号态已于 2026-09-24 补齐**（`script_exec.go:57-61` 的状态机注释即清单）：
  `$tag$…$tag$` 美元引用是 PG 必需（过程体里全是分号，不认就得从分号处把一条 `CREATE FUNCTION` 劈成若干条不能执行的碎句），
  反引号 `` `…` `` 那半**与 PG 无关**，修的是 MySQL/MariaDB 资产上 `` `a;b` `` 被从中间切断的既存缺陷 ⇒
  **回补基线时这一处按 MySQL 缺陷单独过板，不要跟着 PG 一起走**（同 6.12.6 偏离 1）。
- **对象树的搜索口径**：`maybeStartGlobalSchemaSearch` 在用户开始筛选时会把**未加载分支也后台索引**，
  所以「跨库搜索」是可用的；代价是大库上会逐个节点走 5s 超时的元数据查询，
  输入即全库索引这件事本身还没有代价上限或「只搜已加载分支」的开关（见 6.3.6 的说明）。
- 内置 JetBrains Mono / Segoe UI / CJK 字体资源尚未嵌入，当前依赖 Gio 系统字体扫描。
- SSH 终端：选区列宽按 rune 数近似（CJK 双宽字符选区边界有偏差）；终端暂无 256 色以外的真彩降级策略；SFTP 目录选择器仍需在 Windows 7 SP1 裸机验证显示层级与取消行为。

副本 Phase 6 换肤后的 UI 欠账：

- 原型 `view-bench` 的**静态壳已按 6.8 落地**（2026-09-23），这里剩下的欠账只有当时拍定的边界：环境切换器、
  健康度脉冲与 QPS/等待趋势线、⌘K 命令面板（无数据源或无实体，见 6.8 第 5 小节口径 ①④）。
- 原型格式化页是"输入 / 输出"双只读面板，副本仍为单编辑器：加第二个 editor 需要新增状态与数据流，属功能改动而非换肤。
- 热力条现有两个预设：`components.DurationHeat`（MSSQL / Oracle 跟踪的「耗时(ms)」）与
  `mssql_profiler.ReadsHeat`（MSSQL 跟踪的「逻辑读」，2026-09-23 接上，见 6.9）。仍未接的是 Oracle 等待事件的
  时长/次数一类——**要先有可复用的产品侧阈值**，同一把尺子量所有指标会失真。两条**核对过、不做**的结论写在
  6.9 第 3 小节：API 侧根本没有表格（耗时只是响应带标签、会话历史是列表），接热力条等于先造新功能；
  SQL 结果集的数值列**永久不接**（无量程语义 + 会改写数字文本、破坏「导出内容 = 屏幕内容」）。
- 弹窗类（关闭确认、页签溢出、对象树右键、补全浮层）刻意保留 `Card`（圆角 + 描边）：Gio 没有原生
  投影，原型的 `shadow-lg` 层次只能靠边框与更高一档容器色表达，未与主界面的平面分区强行统一。
- SSH 终端多会话（2026-09-23 新增，见 6.5.2）刻意留下的边界：① **一页一个完整 `View`**，所以开销按页数线性走，
  每页各自保留 5000 行回滚，既没有页数上限也没有「后台页丢弃回滚缓冲」的回收——`MemoryReport()` 只把
  「几页 × 多少行」报进取证日志，不做限制；② 页签**不能拖拽排序**、没有中键关闭、没有「关闭其他页签」右键菜单，
  SQL 查询的页签同样没有，所以这里不是 SSH 独有的欠账；③ 页签栏没有「显示所有标签」浮层（SQL 查询有，见 6.3.4），
  多页时只靠横向滚动；④ 去重只在**主机选择器**这条路上做（选到已有页的主机就切过去），点「+」开空白页再选同一台
  仍会建第二条连接——空白页就地连接是有意为之，否则「新建会话」点一下就被派到别页，反而看不懂。
- 自适应列宽只测采样窗口内的行（默认前 200 行；列多时按 4000 次排版预算摊薄，100 列即每列 40 行）。
  采样窗口之外的行换成更宽的内容时列宽会停在旧值，文本仍按省略号正常截断；要精确就得在每次刷新时
  对整个结果集排版文本，代价与行数成正比。（指纹本身已于 2026-09-22 由「只感知长度」改成逐字节混合，
  窗口内的等长替换不再漏测，见第十一节 09-22 行。）
- **MSSQL 跟踪筛选行的窄窗口重叠已于 2026-09-22 修掉**（根因「下拉定宽落成 `Constraints.Min.X`，Min 约束
  不收缩，`Flexed(1)` 报宽小于实际占宽时横过去盖住行尾复选框」与折行方案见 3.14，发现过程见第十一节
  09-22 行）。代价是窄窗口下该带变成多行、偏离原型的单行排布。
  同一类「固定宽度容器 + 更宽的字」还有三处**只是变紧、没有重叠**：Oracle 模式下拉的文案贴上了箭头
  （6dp 呼吸缝被吃掉）、Oracle 搜索框占位由「搜索 SQL / 程序…」提前截成「搜索 SQL」、
  API 工具栏的 `USER-2026123A…` 与「0 bytes」提前省略。它们都只在非最大化窗口显形，且都在自己的盒模型里
  按 `MaxLines=1` 省略号截断，容器完好，故按「设计如此」处理而不逐项加宽度特例——真机验收若认为不可接受，
  再按 3.14 的原语改这几处（同一套 `NaturalWidths`/`PackRows` 就能用）。
- **第三级文字「太淡看不清」已于 2026-09-23 修掉**（根因、取值与闸门见 3.21，四级墨色阶梯与「文字不得用填充色」
  见 3.22）：`ColorOutline` 抬到深 `#8291A7` / 浅 `#556377`，闸门覆盖的 9 种不透明承载面上 ≥4.5:1；连带新增
  `ColorDisabled`（四级）、13 处主色文字改 `ColorOnPrimaryContainer`。这一条上**没有新增欠账**，但留下三条
  明确约束：① 三级阶梯收窄到 `16.8 : 7.2 : 5.7`，若要重新拉开，抬的是次要档而不是压回弱化档；② **弱化档
  不得落在半透明主色选区底（`PrimaryHighlight`）上**——那上面的弱化档在 6 个强调色里有 4 个不到 4.5，闸门
  刻意不承诺（要承诺得把 Outline 再抬 ~4%）；③ 文字墨色一律不取 `ColorPrimary`，由源码扫描闸门守。
  真机待验收的是「同一屏里三级是否仍分得清」「四种墨色阶梯在 125%/150% 缩放下的观感」「禁用态是否仍明显
  弱于启用态」三条，属肉眼项。

### 10.3 待验证

- Windows 7 SP1 x86/x64 裸机运行。
- D3D11 实际帧率、内存占用。
- Win7 D3D11 不支持或显卡驱动异常时的后端降级表现。
- 不同 DPI 缩放下的布局。
- 非管理员 / 低权限用户下的 `%APPDATA%` 写入。

副本 Phase 6 换肤独有的待验收项：

- Windows 7 SP1 裸机上复核 Desktop Compact 密度：26dp 表格行与 28dp 按钮在 100%/125%/150% DPI 下是否仍可读、可点。
- 19 张 `cmd/themecheck` 截图与原型逐分区人工比对（尤其结果区 24dp 状态带、执行条 40dp、对象树 `border-r`；清单见 6.7）。
- `skinVersion` 从 1 升到 2 的真实迁移：用基线跑过的 `%APPDATA%\DBOpsStudio2026\app_settings.json` 启动副本，确认只重置主题/强调色/密度，字体、下载目录、收藏不动。
- 下拉「点外面收起」与弹层行命中（2026-09-24 修，机制见 3.23）：SQL 跟踪 / Oracle 跟踪的实例下拉展开后，
  分别点①工具栏带子里的空白、②正文区空白、③正文区那颗真按钮（要同时确认它自己被点着了）、
  ④垂到带子以下的那一行选项（要落定，且**不**顺带点着它下面那颗按钮）、⑤卡片自己的 4dp 内衬
  （不该收起）；再验高 DPI 下 150%/175% 时弹层行高与实际可点范围是否还一致——进程内闸门按 1px/dp 量，
  那道裁剪在真实缩放下量的正是同一件事，只是比例变了。
- 两处「导出」下拉的手感（2026-09-24 修，`1.13.1+ui`，机制与闸门见 6.6.1）：**这三件事闸门给不了结论**。
  ① SQL 跟踪展开 JSON/CSV/TRC 后，划过条目现在是**选中档**那层主题色容器（深 `#1E3A5F` 底 / `#60A5FA` 墨、
  浅 `#BFDBFE` 底 / `#1E40AF` 墨），比原来那档灰醒目得多——是否**过亮**、会不会被误读成「这一项已被选中」（命令菜单没有
  当前值，只有指针停住这一项）；若判过亮，改法是给 `ActionMenu` 单开一档而不是回头动 `OptionVisual` 全局口径。
  ② 150%/175% Windows 缩放下，115dp 宽 × 3 行的弹层与 `ActionMenuOffsetY 34dp` 的下垂量贴不贴得开按钮、
  第 3 行（TRC）会不会被窗口底切到——进程内闸门按 1px/dp 量，真实缩放下量的是同一件事的另一个比例。
  ③ 两页现在共用同一组件，但 Oracle 页的工具栏在代理/抓包模式下会多出「监听端口」一格，弹层按**父层右端**
  对齐（`Constraints.Max.X`），要看一眼它在那种布局下是否与「导出」按钮右边缘对正、有没有跑到窗口外。
- SQL 跟踪工具栏的「本机」勾选框（2026-09-24 新增，`1.14.0+ui`，口径与闸门见 6.6.2）：四件事闸门给不了结论。
  ① 它读不读得出「**按哪台主机过滤**」——一颗勾选框配两个字，比原来那格看得见主机名的文本框信息量更少；
  若现场判读不出来，改法是标签换成「本机 DESKTOP-7D8BT」这类带名形态（那要把 `localHostName` 画进标签，
  不再是与 Oracle 页同形的常量）。② 默认勾上之后，接上真实会话看到的行数会比以前少，要现场确认「本机名
  带 `client_hostname` 的那台工作站的应用确实进得来」，尤其**死锁图那一类没有主机字段的事件仍在列表里**
  （这是 6.6.2 那条豁免的真机版，进程内闸门只用空串合成，验不出 XEvents 真填进来的 NUL/零宽形状）。
  ③ 150%/175% 缩放下工具栏右组现在多了这颗勾选框（勾选框+标签约 46dp），与「高级筛选」+搜索框+导出
  是否还排得开、会不会折到第二带（`Band` 折行由 `NaturalWidths` 决定）。④ **两处「本机」的默认态不一致**：
  SQL 页默认勾上（本轮报回的要求），Oracle 页默认不勾（`oracle_profiler/view.go:47` 零值，且标签字号是
  非 token 的 `unit.Sp(10.5)`）——本轮只点名 SQL 跟踪所以没动，要不要统一由现场定（统一成勾上会让 Oracle
  页开箱少一半会话，统一成不勾则违背这次的报回原话）。
- SQL 跟踪「高级筛选」面板的新落点与新的收起范围（2026-09-25 修，`1.14.1+ui`，机制与九条闸门见 6.6.3）：**两件事闸门给不了结论**。
  ① 面板现在锚在按钮左沿、往下 34dp（`ActionMenuOffsetY`，与导出菜单同一档），254×156dp 一块。
  进程内闸门按 1px/dp 量，**只钉住了水平对齐**（±1px 那条）与「带子以下点得动」；真实 150%/175%/200%
  缩放下要看的正是同一件事的另一个比例：面板下沿会不会被窗口底切到（它比三行的导出菜单高得多），
  以及会不会盖住带子里它左边那两格（模糊搜索、导出）——那两格现在仍在面板**上方**的层级里，
  被盖住的是正文网格而不是它们。
  ② 收起区现在是整窗（−1e6~1e6 透传矩形），比旧的「只有带子那 44dp」宽了一千倍，所以**任何**落在
  面板外的按下都会先收面板。要现场确认三类按下没有连带副作用：在表格里**拖列宽**（按下即收起，
  拖动本身还在不在）、在正文区开**右键菜单**（一次按下同时喂给两处）、点**页签**切换（收面板之外
  不该顺手改别的状态）。闸门里对应的那条只断言「收起 ＋ 筛选条件没变」，验不出这些动作本身的手感。
- SQL 跟踪工具栏的「全部数据库」下拉（2026-09-25 接上真条件，`1.15.0+ui`，口径与八条闸门见 6.6.4）：**三件事闸门给不了结论**。
  ① 新标签读不读得懂。以前那颗叫「全库事件」，下拉里**只有它自己一项**，所以它从来不是一个筛选条件——
  用户第一句问的就是「这是什么功能」。现在第 0 项改名为「全部数据库」并真的接上了筛，但「选一项 = 只看这个库」
  这层语义仍要从现场确认：若仍读不出，改法是标签换成「目标库」三字画在前面（工具栏宽度要重算，`Band` 会不会折行看 ③）。
  ② **候选只有接上真实会话才长得出东西**。进程内闸门把事件直接塞进 `v.Events` 再 drain，验的是推导规则；
  真机要看的是留存窗口里出现过哪些库，下拉就**只有**那些库——`sql_batch_completed` 之外的死锁图没有
  `database_name`，永远不会贡献候选（这条与 `localMachineMatch` 对空主机的豁免是刻意相反的，见 6.6.4
  「两条刻意保留的不对称」）。另有一条只能真机验：XEvents 的 NUL/零宽填充清理后，下拉里那行与事件身上那个值
  **是不是同一个串**（选了就筛得出，少裁一边就是「选了下拉里那一行、列表却空掉」）。
  ③ 这一格在工具栏里是 **120dp** 固定宽（`view.go:768`），库名长（`急诊-归档-2024` 这类）
  在 150%/175% 下会不会被裁成看不全；它右边此刻还压着「本机」勾选框与「高级筛选」，与 6.6.2 ③ 是同一处排布风险。
- 勾选框／开关周围那一圈背景（2026-09-25 两轮修完：第一轮 `1.15.1+ui` 只撤了焦点那一半，用户当场二次报回
  「还是没去掉」⇒ 第二轮 `1.15.2+ui` 连悬停与按下墨盘一起撤掉；机制、闸门与两轮的分岔见 6.6.5／6.6.5-b）：
  **闸门能证到像素，证不到的是下面这四件事**。① 那一圈在真机上要**九处**都确认去掉了：SQL 跟踪与 Oracle 跟踪
  工具栏的「本机」「滚屏」、设置中心「全局设置」的「自动缩进」「自动换行」「终端本地着色」、「连接编辑」的
  「使用 SSL 加密」「跳过服务器证书校验」与「退出确认」开关、执行存储过程弹窗 BIT 参数那一颗（标签是
  `true（1）`/`false（0）`）、API 调试器「请求头」「查询参数」每行最左那颗无标签勾选框。进程内闸门与像素闸门
  都只驱动**共用封装**那一颗，真机上点的是这 9 个调用点——「程序里所有的」这句范围靠
  `TestNoRawCheckableCallSites` 那条源码扫描钉住，但它只认 `material.CheckBox(`／`material.Switch(` 两个串：
  将来若有人绕过这两个构造函数自己画一颗勾选框，扫描是红的也抓不到（第二轮之后这条路反而**更**容易走了——
  封装自己就在落笔，抄一份带圈的画法不再需要碰 vendored 的非导出类型，所以这一条只能靠人盯）。
  ② **悬停档现在没有了，这是刻意的**：那一圈就是 material 给勾选框的唯一悬停反馈（`Hovered() || Focused()`
  合成同一个 bool），用户要「去掉周围一圈灰色背景」，去掉的正是它。真机上请顺便判读一句：鼠标划过勾选框
  现在是否**什么反馈都没有**、因而读成「点不着」或「控件坏了」？若是，改法是给悬停单独加一档（例如把 34dp
  命中盒画成 `HoverControl` 圆角底），**不是**把焦点还回来。③ 150%/175%/200% 缩放下要看的是**照抄的画法
  有没有走形**：勾与框的相对位置、标签基线、停用档墨色、开关轨道与手柄的对齐，都应与升级前一致（第二轮
  不再走 material 排版，像素闸门只按 1px/dp 量了「那一格有没有多东西」，量不出「画歪没画歪」）；同时确认
  命中区没变小——34dp 盒子与开关那 40dp 圆都原样留着，划到标签边缘应当仍能点着。④ 「退出确认」那颗开关
  另外撤掉了一枚按下墨盘（`switch.go:70-82`，记录满一秒才剪、设置页又无自绘循环，所以它一直留在最后一帧）：
  点完之后再等几秒、并切走再切回设置页，确认轨道两侧不再有半透明灰盘。另有一条预期不变：键盘激活那条路
  **刻意不改**，副本现在没有 Tab 焦点遍历所以屏幕上不该出现持焦圈；将来真加遍历时，勾选框持焦的椭圆**已经
  不会再画**，届时的焦点指示要另给一档（见 6.6.5 取舍 2 与 6.6.5-b）。
- 定高输入框的拉丁降部（2026-09-25 修完，`1.15.3+ui`，机制与 9 项像素闸门见 3.10.4）：**闸门量到了像素，量不到下面这六件事**。
  ① 设置中心「编辑数据库连接」那张表单要**逐格**看（主机、端口、数据库、用户名、口令、备注、以及改名/新建资产时同一套格），
  判据是 `g p q y` 的**下沿**而不是「有没有字」；125%/150%/175%/200% 各看一次——修复前被夹掉的量是随 DPI 变的
  （16dp 的带 vs 19～28px 的墨水），低缩放档可能只切掉一两个像素、肉眼当成字体问题。
  ② **验之前必须退出程序再重开**：用户报回那张图的页脚是 `1.14.1+ui`，现场跑的产物本来就不含本轮修复；x64 与 x86 两份都要重新起。
  ③ 「下拉框的文本显示也是下半部分被裁切了」这一句**我这边没能复现**（三条路径的查法与实测数字见 3.10.4 与第十一节同日行），
  需要现场补两个信息才能继续：**哪一颗下拉**（设置页的「类型」/「连接加密」/「字体」/「行数上限」，还是工具栏族带图标的那几颗），
  以及看到的是**收起态那一格**还是**展开后的列表**。若是展开列表的**最后一行只露半截**，那是 `popupLimit` 按
  「窗高 − 状态栏 − 132dp 锚点预留」收口的**既有设计**（半行本身是 `select_box_popup_test.go` 的断言项），
  要不要改成「宁可垂出窗口也要铺整行」是一条**产品口径**，我不擅自改；若是带图标的下拉，请指名哪一处，
  那条 `IconText` 路径本轮未量（它不另推裁剪，但也没证据）。
  ④ **选区与光标那一格本轮没在离屏量过**：`gioui.org/gpu/headless` 不跑 input 路由，`gtx.Focused(tag)` 恒假，
  而 `paintSelection`/`paintCaret` 都要求焦点（3.10.4 最后一条）。真机请点进任一输入框、`Ctrl+A` 全选，看高亮条是否
  仍**铺满整格**且文字仍垂直居中——带宽从 16dp 恢复成 28dp 之后，居中公式的 `cellTop+V=0` 应当照旧成立，但这一条只有眼睛能确认。
  ⑤ **多行格刻意没动**（API 调试器的正文/响应区仍保留上下 6dp 内缩，那里带高远大于墨水），确认它们与升级前**没有变化**。
  ⑥ 同族的第三处 `SingleLineEditor` 调用点（结果网格表头右键的**列筛选面板**输入框，`datagrid_filter.go:477`）本来就没内缩，
  本轮一字未改，顺手确认它也没有回潮。
- 回并基线前确认两份产物不同时写 `history.db`（见第〇节）。
- SelectBox 下拉的实机手感（2026-09-22 新增，见 3.10.1）：展开后连续按方向键到端点、回车/空格提交、
  Esc 收起后输入法是否仍写不回编辑器；鼠标从主框移入菜单行时高亮是否跟上、在行内按方向键后是否被鼠标抢回；
  125%/150% DPI 下 32dp 行高与「整窗高 − 状态栏 − 132dp 锚点预留」收口是否仍然合适。
- 数据库/Schema 列表很长时的下拉（2026-09-22 新增，见 3.10.1）：弹层底是否停在窗口内且不再垂出窗口、
  滚轮划过选项行能否一路滚到最后一个库名（`DropdownMaxRows` 16 行的上限手感是否偏短）；
  浅/深两档下「划过的行」底色是否一眼看得出来——`HoverControl` 与相邻行底只差 29/8 个色阶通道，
  闸门只能验三档互不相同，验不出实际观感，这一条若不通过需要换更强的悬停档而不是继续调公式。
- 结果网格的**单元格悬停档**（2026-09-23 新增，见 3.7 / 6.9）：划过一格的底色（深 `#1A202E`、浅 `#E2E8F0`）
  与该格静止时的表面色（深 `#08090D`、浅 `#F8FAFC`）分别差 18/23/33 与 22/18/12 个色阶通道，像素闸门只断
  「三档两两不等 + 只刷一格」，断不出 100%/125%/150% DPI 下这档灰一眼看得出来与否；同屏**跟踪表整行亮、
  结果集单格亮**两种颗粒度并存的读感也要真人确认（这是过板时接受的代价，见 6.9 第 2 小节）。另一条只有真机能验：
  指针**移出窗口**而未产生 `Leave` 时，最后一格会留一档灰到下一次鼠标移动（与既有行悬停同一机制，刻意不加清理逻辑）。
- **列筛选**（2026-09-23 新增，见 3.7 / 6.10）：五件事只有真机判得出。① 生效列那条 **2dp 主色短带**在 28dp 密表头里
  够不够显眼（过板时接受的代价就在这一条，像素闸门只能证「画在该列像素范围内且不改列宽」），以及与排序列的
  「主色标题 + 箭头」叠在同一列时读不读得懂；② 在列边界 ±6px 内按住右键横向拖会不会连带调宽该列
  （列宽只在 `pointer.Drag` 里写、`gesture.Drag` 只认主键，理论上不会，手感要确认）；③ 中文输入法在面板输入框里
  打组合串——光标位置、候选窗落点、上屏后不留残字（`SingleLineEditor` 走既有的那条 IME 路径，而进程内闸门只能逐
  rune 投 `key.EditEvent`，投不出预编辑串）；④ 面板贴在靠右的列上时右端是否真被夹进窗口、窗口很矮时
  「标题带 + 动作带」的下限收口会不会把输入框挤掉；⑤ 结果带 `共 M 行 · 命中 N` 与 `#` 列跳号（`1,7,9`）
  第一眼会不会被当成 bug（若是，说明 §七 第 13 条那句话没起效，得把提示做到界面上）。
- SQL 查询「显示所有标签」浮层（2026-09-22 新增，见 3.9）：鼠标划过条目是否当帧就亮起来（进程内闸门只能验
  命中状态与底色取谁，验不出 Gio 是否因悬停变化补那一帧重绘）；浅色模式下「当前页签的左侧品牌条 +
  `#E2E8F0` 底」与「划过非当前条目的 `#E2E8F0` 底」是否一眼分得开；条目多到浮层超出窗口底时，
  贴在底部边缘的那一条能否点中（放行矩形按整卡片量，画不出的部分收不到按下）。
- SQL 查询结果框的显示时机与收起（2026-09-22 新增，见 6.3.2）：新建页签是否只剩整块编辑器、
  底下没有那条分隔带；点「执行」后结果框能否立刻以「查询执行中...」出现（展开不依赖执行结束）；
  「收起」后条带与「展开」按钮是否仍留在窗口底、再展开能否回到收起前的编辑/结果比例（拖动编辑器与结果框
  之间的分隔带后再收起展开，验证比例没被重置）；窗口拉到很窄时「导出」与收起按钮是否换行或重叠。
  125%/150% DPI 下 32dp 条带 + 28dp 按钮的可点性同样要实机确认——进程内闸门按 1px/dp 量，验不出真实缩放。
- 结果框收起/展开按钮的图标化（2026-09-22 改，见 6.3.2）：① 只有箭头没有文字之后，用户能不能认出这是
  收起/展开（悬停提示是唯一文字来源）；② **收起态的提示卡固定画在按钮下方**，那里只剩全局状态栏那 24dp，
  按 1px/dp 算余量只有 3dp，实机一旦提示被切角或被状态栏压住，就给 `IconButton` 补「下方放不下就朝上画」
  的分支（当前刻意没加，见 6.3.2）；③ 125%/150% DPI 下 15dp 箭头是否还看得清。
- 「显示所有标签」浮层的行内「×」（2026-09-22 新增，见 6.3.4）：连续点几个「×」能否一路关到底、
  关掉当前页签后选中的是不是旁边那个（`askClosePage` 不主动改 `activePage`，只夹越界）；关掉最后一个
  页签时浮层是否干净地退到空态而不是留一张空卡片；有 SQL 的页签点「×」，确认框与浮层的层序是否正确
  （闸门只测了「浮层当帧撤掉」，弹窗压在哪一层要眼睛看）。
- SQL 查询的页签空态（2026-09-22 新增，见 6.3.3）：进入模块是否真的一个页签都没有、只剩「+」和一块空背景，
  这块空背景看着像「正常待输入」还是像「界面坏了」（当前刻意不放提示文字，若判为后者再加一句）；
  关掉唯一页签（有文本时先弹确认）是否停在空态、不再自己长回来；空态下点「+」、双击对象树的库/表、
  工作台的「新建查询」三条入口能否回到编辑器；关掉再新建后，实例/数据库下拉与对象浏览器的选中态是否还对；
  125%/150% DPI 与很窄窗口下页签栏只剩「+」时的排布。
- 列表行三态统一（2026-09-22 新增，见 3.5.1 / 3.12）：浅/深两板下逐处划过看一遍——下拉候选、SQL 补全候选、
  「显示所有标签」条目、对象浏览器右键菜单、对象树节点、两张跟踪表的导出菜单与详情页签、首页快捷卡、
  设置中心的主题卡与 SSH 终端背景卡、左侧导航项、API 收藏与历史行。要看两件事：
  **划过的行有没有明显亮起来**，以及**选中档（`#BFDBFE`/`#1E3A5F`）与悬停档（`#E2E8F0`/`#1A202E`）是不是两回事**。
  补全浮层与页签溢出浮层里「当前项」既是选中又是高亮，只看左侧 3dp 品牌条那一条即可判断指向的是哪一行。
- 设置中心「强调色」那一排卡片的划过反馈走的是**描边提亮**（底色就是色样本本身，换成悬停灰会把样本盖掉），
  实机需确认这个强度够不够被注意到；原型同一处是 `hover:scale-105`，Gio 没有可用的缩放变换，故退成描边。
- SFTP 文件行另需确认一点：静止档已跟着 `OptionVisual` 落到 `SurfaceContainerLow`（浅色板是纯白），
  与悬停档的通道差已经和其余行持平（29/23/15），但白色贴片浮在 `SurfaceContainerHigh` 面板上
  可能读成「一张张独立小卡」而不是一列行——若实机判为突兀，改的是这一处的静止档取值，不要回头改公式。
- 密度不再缩字号（2026-09-22 新增，见 3.4 / 3.9）：本机持久化偏好是 `density: compact` +
  `ui_scale: 1.00896`，正是被皮肤迁移强制成紧凑的那一类安装。**2026-09-22 已实机验收通过**：升级产物后
  「文字发虚」消失，行高仍是紧凑档。若后续仍判不够清晰，剩下只有两条路且都有代价：把字号阶梯整体抬一档（改 `size.go`，
  代价是横向占用与 1:1 原型偏离），或把界面缩放拖到 1.25（实测等价于表格 12px→14px，实心墨 2.4%→10.3%，
  代价是整窗变大）。**不要再回到「把 `.5sp` 改成整数」这条路**，100% 屏下它不改变任何像素。
  复核这条时注意两件事：① **成对截图容易混变量**——本轮用户给的「上排」是更早的副本构建，除了字号还带着
  「默认页签 / 常驻结果框 / 无收藏星标」三处功能差异，不能都记在清晰度头上；② `PxPerDp` 没动，
  所以两列的间距、控件高度、卡片尺寸应当逐像素一致，任何「布局也变了」的观感都要先怀疑是另一笔改动。
  字号变宽带来的横向代价见 §10.2 与 3.14：MSSQL 筛选行曾因此重叠，现已按折行修掉。
- MSSQL 跟踪筛选行的折行观感（2026-09-22 新增，见 3.14）：把窗口从最大化一路拉到 700px 宽，看筛选项
  是**逐步多出一行**还是在某个宽度突然挤成一团；折行处是否切在语义相近的 chip 之间（当前按原始顺序贪心装箱，
  不保证「错误类 chip 全在第一行」）；两行/三行时色带高度是否把第二行完整包住、行尾「☑ 滚屏」始终不被盖住；
  125%/150% DPI 下折行点会比进程内闸门（1px/dp）更早出现，属预期。
- 查询默认行数上限（2026-09-22 新增，见 3.19 / 6.2）：设置中心左侧树里新增的「数据库与查询」分组是否与其余
  四组同级、展开态与图标是否协调，「默认行数上限」下拉在 760dp 详情页里的宽度与右侧留白是否与其他设置页一致；
  改档后**不重启**直接再执行一次查询，确认新上限立即生效、页签标题带「·已截断」；切到「不限」跑一次大结果，
  肉眼看是否真的取回全部行（并留意内存，这一档就是 3.18 那 502MB 峰值的来源）；从「不限」改回默认档后重开程序，
  偏好是否仍是 1000 而不是被「不限」带跑。基线安装升级上来的 `app_settings.json` 没有 `query_row_limit` 字段，
  首帧应读成 1000 而不是 0。
- 结果集分页条已撤掉（2026-09-22 新增，见 3.20）：结果区底部**不应再出现**「上一页/下一页 + 第 n/m 页」那条
  28dp 带，撤掉后腾出的高度是否被列表自然吃掉（没有留白、也没有把表头挤掉一行）；1000 行的结果一路滚到底
  顺不顺手、拖动纵向滚动条能否定位到中间某行——**这是撤掉翻页换来的唯一实际代价，若判为不可接受，
  恢复翻页的前提是「稳定 ORDER BY ＋每页一次真实查询」，不是把这条带画回来**。排序仍要顺手验一遍：
  点表头三态循环、降序后点某行仍选中原来那一行、拖动列宽不顺手翻排序。
- 排序箭头的列宽预留（2026-09-23 修，见 3.7）：宽结果集里挑几列点表头排序，看列名是否**始终完整**、
  不再出现 `patient_typ…`；点下去时右侧各列的边界是否不动（预留对所有可排序列生效，不该有整表重排）。
  两处闸门量不到的要眼睛看：真实 DPI 下箭头字形（`↑`/`↓` 走字体回退）是否比按 1px/dp 量出来的更宽，
  以及**用户手拖窄**或顶到 `ColumnMaxWidth 280` 上限的列——这两种列不吃预留，标题仍会被箭头截断，
  若判为不可接受，方向是给固定/弹性列也留这一格，而不是回头改表头排版。
- 结果集选中格改档（2026-09-23 修，见 3.5.1/3.7）：浅/深两板各点几格，看那一格是否**一眼就是主题色的选中**
  （不再是原来那层淡得像灰蓝的蒙色）、格内文字换色后是否仍好读；到设置中心把强调色换成绿/橙再点同一格，
  底色与文字是否**跟着一起换**。双击序号列整行铺满时最要肉眼判断——这一档现在是实心容器，整行铺满比原来的
  蒙色重得多，若判为过重，方向是整行退回淡带、只让当前格保持实心，而不是再发明一档半透明选中 token。
  闸门按 1px/dp 量，真实 DPI 与用户自己的强调色偏好都不在覆盖范围内。
- 动作控件的焦点归还（2026-09-22 新增，见 3.13）：在 SQL 编辑器里点一下光标定位，再点工具栏的执行/停止/导出，
  随后直接按 F5 与 Ctrl+Space，看是否**无需再点一次编辑器**就生效；SSH 终端里点过工具栏按钮后按键是否仍进终端；
  反向也要看一眼——点过结果集某行再点导出，之后 Ctrl+C 复制单元格需不需要重新点网格（当前设计需要，与修复前等价；
  但 2026-09-24 起那一格的**主色底会跟着焦点一起消失**，见 §6.11，实机要确认的是这个消失读起来是否合理——
  有人会把「点完按钮选中格没了」当成 bug，而它的替代方案是一格没有任何功能跟着的残影）。
- 内存翻倍到底算谁的（2026-09-22 新增，见 3.16 / 3.17 / 3.18）：**两轮实机读数已把账结清**。第一份回答的是
  「`sys` 才对应任务管理器、`heap` 不回落且比 `结果文本` 大一个数量级、`nextGC` 与 `heap` 基本贴合（不是两倍平台期）」；
  第二份（含 3.17 的产物，`heap-up14s-155mb` ＋ `heap-up22s-412mb` 两份画像）回答的是「对不上的 160MB 是谁」——
  **59.8% 是 go-text 解析系统字体集合，不是数据库驱动**，明细与量级见 3.18。④ 的效果也被数字确认：
  稳态 `heap` 406.7→324.7MB、`objs` −42 万，与「少一份行索引」吻合。
  **剩下的实机项只有三条**：① 字族收口已落地（见 3.18），要肉眼确认的是**观感**：SQL 编辑器、结果集、补全浮层、
  SSH 终端里的汉字由宋体变雅黑之后，清晰度与全角对齐是否都可接受；同时看归属日志与画像里 SimSun 那一档是否真的
  不再出现（预期稳态 `heap` 再降 ~35MB、`fontscan` 那条链从 110MB 降到 ~75MB）；② 大结果摊开静置
  几分钟，看 `idle=117.7MB` 是否被 scavenger 还给操作系统、任务管理器是否自己降回 500MB 以下——本轮日志只跑到 54 秒，
  判不了这一条；③ **行数上限已落地**（见 3.19），实机要量的是它到底削掉多少：同一条 `结果行26165 列169` 的查询，
  在默认档（1000 行）与「不限」两档各跑一次，比对执行期峰值 `inuse` 与任务管理器的 `sys`——`sys` 跟的是峰值不是
  稳态，只看稳态会误判；顺带确认状态栏与结果页签的「已截断」标记都在，以及把档位改回「不限」后无需重启即按全量读取。
  画像机制本身不用再造轮子：越线即落盘，日志里写明路径，`go tool pprof -top/-base/-peek` 足够定位到调用栈。
  削峰还剩两刀**未授权**：`applyResult` 的双写（3.17 实测 78MB）与流式导出（3.19 已说明它同时是导出口径的变更），
  以及一行 `debug.SetGCPercent`。
- 「执行存储过程」图形弹窗（2026-09-22 新增，见 6.3.5）：① 三种方言各挑一个真带 OUT 参数的手工过程跑一遍，
  看 OUT 表里的**值**是否回得来——**MSSQL 一档已于 2026-09-23 用实机闸门跑过**（临时库里建四个探针过程：
  安静过程、体内先 `SELECT` 两次、`OUTPUT` 带初值、空值/数值字面量），OUT 值、转义、主结果与 OUT 表的切分、
  目录形参方向全部正确，并因此修掉两处静默缺陷（见 6.3.5 末尾）；**MySQL 与 Oracle 两档缺凭据/缺监听，
  闸门已就位但一次没跑过**（MySQL 那条最可疑：会话变量必须在同一条连接上读，脚本与收形之外全靠实机）；
  ② 参数表 6 行以上时列表内滚动手感、行高 28dp 在 125%/150% DPI 下输入框是否仍可点可编辑（进程内闸门按 1px/dp 量）；
  ③ 脚本预览框在长语句（十几个参数）下的换行与横向溢出；④ 「在查询页签中打开」后连接/数据库上下文是否跟着过去；
  ⑤ 中文参数名、带 `%`/括号/空格的类型文本是否被校验拦在弹窗里而不是拼进脚本（带引号的中文值在真实服务端
  往返一致这一条 MSSQL 已实测）；⑥ 执行中点「取消」是否真的
  立刻回到可编辑状态（`context.Cancel` 到驱动层的生效延迟只有实机量得出来）。
  跑法：`DBOPS_LIVE=mssql,mysql,oracle go test ./internal/modules/sql_query -run TestLive -count=1 -v`，
  用例会在探针落点 `CREATE`/`DROP` 名为 `zz_qds_probe_*` 的过程，所以 `DBOPS_LIVE` 也当白名单用
  （不点名就不跑；落点见 8.3）。**Oracle 用户需知**：复制出去或在页签里跑的那份 `DECLARE … BEGIN … END;`
  不回显 OUT 值，要看 OUT 只能点「执行」。
- SSH 终端多会话标签页（2026-09-23 新增，见 6.5.2）：① **同时开两三台真机**，在 A 页敲 `top` 再切到 B 页，
  回 A 页时画面是否还是 A 那台的滚动位置与选区（每页各带一份网格与滚动偏移，串台是这里最容易出的错）；
  ② 后台页持续输出时切过去，是否**立刻**是最新一屏而不是停在切走那一刻——`pumpAsync` 每帧收通道，
  但重绘请求只由当前页发起，闸门只能验通道被排空，验不出「不点它会不会自己刷新」；
  ③ 页签多到超出宽度时横向滚动条能否拖到最后一台、滚轮划过页签栏是否滚页签而不是把滚动传给终端；
  ④ 关掉正在传大文件的页签，进度提示是否干净消失、本地半截文件是否按既有策略留下而不弹一串孤儿提示；
  ⑤ 断网/重启远端 sshd 后，页签是否变成「`主机名` · 已断开」且**只有那一页**变，其余页不受影响；
  ⑥ 在 A 页把主机选择器换成 B 页已有的那台，是否切过去而不是对同一台开第二条连接（真机上第二条连接会
  多一个 sshd 会话，任务管理器里能看出来）；⑦ 空白页（「新建会话」）与已断开页混在一起时，哪一页是活的
  是否一眼分得清——选中档在浅色板只比静止档深一点点（见 3.12 `:sel-accent` 的实测值），必要时补一条左侧品牌条；
  ⑧ 125%/150% DPI 下 36dp 页签栏与 28dp 胶囊的可点性（进程内闸门按 1px/dp 量）。
  另需确认一次内存：开 3～4 页各跑 `yes` 或大输出命令，看取证日志里 `会话n(已连m) 终端行k 网格≈…` 是否
  与任务管理器对得上（每页各自留 5000 行回滚，这是多会话唯一确定会放大的开销，见 3.16）。
- SSH 终端中文输入（2026-09-23 新增，见第十一节同日行）：闸门碰不到 Windows 驱动，必须在真机用微软拼音/搜狗验四件事。
  ① **主案**：在 SSH 终端里打「的」——命令行上**只应出现一次**「的」，不再出现游离的 `d`/`de`；
  ② 组合期间没有本地预编辑回显（这是刻意的取舍，见 6.5），确认候选窗位置是否还能接受、会不会被误读成「键盘没反应」；
  ③ 回归编辑器：SQL 编辑器/连接名输入框里打同一串，逐字预编辑必须**照旧可见**（`imeBuffered` 误判为 false 时
  表现是「编辑器里看不见拼音、选完候选才出现」，两处都要查）；
  **实机结果（09-24 回填）**：③ 报回来了，但**症状不是这一条预测的那种**——用户看到的是「框里看不见正在拼的字、
  框下面压着下一个标签的字」，那是**锚点**错位而不是 `imeBuffered` 误判（两者都会让框内看不见拼音，所以这条
  预测方向对、归因错）。修法与本项无关，见下一条与第十一节 09-24 同日行。④ 组合中途从编辑器点进终端（或反向）再继续输入，两边都不该留下半截拼音。
- 编辑数据库连接表单的中文输入（2026-09-24 新增，`1.10.3+ui`，见第十一节同日行）：**这一整条只能眼睛验**——
  无头进程里没有 IME 会话，`WM_IME_COMPOSITION` 不会被合成，`app` 包的 `FuzzIME`／`TestEditorIndices` 也都不驱动
  `windowProc`，所以 8.3 那九项闸门全绿**不等于**这条通过。逐项过：
  ① 在「连接别名 / 主机 / 端口 / 用户名 / 数据库名」各打一整串 `zhongwen`：**正在拼的拼音必须落在框内、
  正文那一行上**，不越框下沿、不压住下一个标签（修复前失败的就是这条）；
  ② 候选窗挂在**框下方**而不是盖住框；把光标打到行首与长值末尾，候选窗要**跟着光标横向走**；
  ③ 同一个框里连续拼长串（≥10 字母）、中途不重开会话：拼音要一路跟着光标，**不能钉在会话开始时那个点上**
  （修复前另一条失败项：正文一增长横向就不动）；
  ④ 组合中途按 Esc、以及按 Shift 切中英模式：框内框外都不留半截残字（用户报的「数据发残留」那一半）；
  ⑤ 一次会话里连续换框（别名 → 主机 → 端口）：上一个框的拼音不能出现在下一个框上，与 ④ 一起看；
  ⑥ 回归 SQL 编辑器（多行、会滚动）：预编辑要在光标处，**且不能出现两份字重叠**——本批把系统自绘那份搬到了正文
  基线带上，若 `imeBuffered` 为真则 Gio 在同一位置也画一份，只有实机能看出是否重影；
  ⑦ 顺带回答那条没猜掉的矛盾：**普通输入框内到底该不该看见拼音**（截图里框内只有已提交的 `pq`、没有预览）；
  ⑧ 回归 SSH 终端：候选窗位置应与改动前一致（终端不上报 `Caret`），但组合窗锚点现在每次预览都重算一次，
  确认没有多出新的游离位置；
  ⑨ 125%/150%/200% 缩放各做一遍 ①（单行框的垂直居中按 px 补偿，缩放档变了补偿量也变）。
- SSH 终端 ANSI 配色分档（2026-09-23 新增，见 6.5.3）：闸门断的是 token 级对比度，验不出屏幕上真实的样子，
  这五条要眼睛看：① 把「终端背景」设成**浅色**（或用浅色 UI + 跟随），在真机上跑 `ls --color=auto`、
  `grep --color=auto`、`git diff`、`vim`，看目录蓝 / 可执行绿 / 设备青是否**一眼三种颜色分明**而不是一片灰；
  ② 同一台机器切回**深色**终端，深档那套粉彩应当与改动前**逐像素一致**（本次刻意不动深档，任何变化都是回归）；
  ③ 会话开着中途在设置里换界面主题（深↔浅、以及强调色），已经滚出来的历史输出是否**跟着换档**、
  往上翻回滚区不留旧档颜色；④ 浅档里 `SGR 37`（白字）与 `SGR 47`（白底）现在分别是中灰字与灰底——
  这是为正文可读做的取舍，需确认 `top`/`htop`/`vim` 状态行这类用到白底的地方不刺眼也不含糊；
  ⑤ 浅色终端下加粗行（如 `git diff` 的新增行、`ls` 的高亮名）应比不加粗**更重**而不是更淡。
  顺带确认 13sp Consolas 下这套浅档色在真实 DPI 上的观感（进程内闸门按 1px/dp 量）。
- SFTP 面板重排与批量传输（2026-09-23 新增，见 6.5.4）：闸门覆盖的是模型与「点得到、点得对」，以下十条只有真机给得出答案。
  ① **修饰键是否每次都带得上**：多选读的是 `pointer.Event.Modifiers`，闸门里是合成的，真机上要拿鼠标连点
  Ctrl/Shift 试一轮（尤其中途按过 CapsLock 或切过一次输入法之后）；连选 10 项点「下载」，看队列顺序是否
  与界面可见顺序一致、一次一条流的节奏是否被接受（并发流是刻意没做的，见 6.5.4）。
  ② **大目录**：上千条目的目录里滚轮滚动是否跟手、边输入过滤串边看行数计数（`x/y 项`）是否当帧就收敛，
  顺带看这一屏在任务管理器里的增量是否仍远在 500M 线以下（见 3.16）。
  ③ **递归删除**：删一个带嵌套、几百文件的目录，确认「最深的先删」真走通；权限不足时那句「x/y 项失败：首错」
  说清楚是谁了吗。不同服务端（OpenSSH / 老 Dropbear / SFTP 子系统）对 `rmdir` 与 `remove` 的差异是
  `deleteOrder` 那张表验不出来的。
  ④ **目录递归上传**：挑一个含中文与空格的本地目录，比对远端层级与文件名是否逐一对得上、是否保留了所选目录
  那一层；大量小文件时进度是按项累加的，看会不会长时间钉在某处不动。
  ⑤ **同名避让**：远端已有同名文件时是否落成 `name (1).ext` 而不是覆盖；避让是一次网络往返且刻意放在后台做，
  慢链路上点完上传窗口是否仍然响应（这条是「不卡死」的验收）。
  ⑥ **面包屑**：路径很深时前面整段被藏成 `…/`，从右往左点能否一路回得去；窄抽屉（未展开大视图的 320dp）下
  当前目录那段是否永远看得见。
  ⑦ **速率与剩余时间**：真实带宽下「剩 3s ↔ 剩 40s」来回跳是可接受的抖动还是要加平滑，这条需要眼睛判
  （闸门只锁住「起步一秒内不报数」与「换项归零」两条不说瞎话的规则）。
  ⑧ 125%/150% DPI 下三列的对齐：`sftpIconGutter` 22dp 与「大小 56dp / 日期 86dp」定宽在真实缩放下会不会把
  日期列挤出右缘；320dp 抽屉里动作栏那句摘要 + 五个图标按钮是否还排得开（进程内闸门按 1px/dp 量）。
  ⑨ 深/浅两板下动作栏的 `SurfaceContainerHigh` 与列表静止档能否一眼分出「这是一条固定的动作栏」而不是
  又一列行——挪到底部之后，它和列表最后一行之间只隔一条传输条的空档。
  ⑩ 更正后的顶部密度：320dp 抽屉里上传行退回列表上方后，「导航头 → 上传行 → 过滤行 → 状态条 → 表头」
  要五行才开始列文件，窄窗口（尤其展开大视图以外的高度）下能看见的行数是否还够用；不够的话先砍哪一排
  （状态条与过滤行都只在有内容时才说话，是候选）。
- SSH 终端本地着色（2026-09-23 新增，见 6.5.5）：闸门断的是 run 切分的正确性，验不出「这层颜色有没有用」，
  以下六条要眼睛看。① 拿**这次报告的同一台机器**（WSL Debian 的 root 默认 `PS1`）登录，看行首
  `root@DESKTOP-7D8BTBD:~#` 是否变蓝、命令本体仍是白身——用户报的原话是「全是黑底白字」，
  这一条不过就是整个功能没落地；② 在**没有颜色**的输出里让远端报一次错（`systemctl status 不存在的服务`、
  `journalctl -p err`、编译失败的 `error:` 行），确认 `error`/`failed`/`警告`/`成功` 这些词按红黄绿上色，
  并且**同一句里出现多个关键字时各自上色、不互相覆盖**；③ **远端配色必须赢**：`ls --color=auto`、
  `grep --color=auto`、`git diff`、`top` 的每一屏应当与改动前逐像素一致（`top` 的反显状态行是最容易被
  误染的一类，它靠「反显 run 的 fg 已不是默认前景」这一条被自动排除）；④ 在提示符里塞进关键字形状的东西
  看一眼——`pass@host:~#` 这类用户名以 `pass` 结尾的，整段应只染提示符而不把 `pass` 染绿；
  ⑤ 深浅两档终端背景各看一遍蓝提示符：浅档走的是 UI `Primary`（`#2563EB`，靠 ANSI 槽 4 与加粗机制），
  若判为与远端目录蓝太像而分不清哪是提示符，方向是**换槽位**而不是回到写死颜色；⑥ 设置里那句
  「终端本地着色」复选框**当场生效、不重连、不重放历史**：关掉后已经滚出来的着色行应立刻回到远端原样
  （着色只在读取路径做，见 6.5.5），再打开应重新上色而不是只有新输出才带色。
  另需实机确认的是**该不该染**这类判断：`inactive`、`token`、`passive` 不得上色（闸门按词边界锁住了），
  但真机上 `--passive` 这种命令行参数、日志里的 `error_count=0` 会不会仍然被染而判为噪声——
  若判为噪声，收口方式是**缩关键字表**而不是放松词边界或加例外词。
- 工作台按原型 `view-bench` 重构（2026-09-23 新增，见 6.8 第 6 小节；同日第二批已把七项里「代码能自己答」的那一半
  收进闸门，逐条落点见其末段）。下面每条**只留真机给得出答案的部分**，编号与 6.8 第二批一一对应。
  ① **真数据下的链行读感**：挤不挤已经有像素闸门了（`chain-wait`：620px 窄列里渲染长实例名，红色等待时长的最右
  笔画须落在 `[560,600)`，整串丢掉时该值是 -1）。实机要判的是**省略号停在哪儿还算认得出是哪一台**——`Root`/`Victims`
  拼的是「`SID 54 · OrderSyncService · APP-01`」这种三段式，让步的恒是实例名，真机上截成一串 `PROD-CLUSTER-01 · 账务…`
  够不够用需要眼睛判；以及会不会整行换行把卡片撑高（闸门只按 1180×900 与 820×620 两档跑，820 档只断「不 panic」）。
  Oracle 那条还依赖 `GV$SESSION` 可见（见第十一节 08-26 行的授权缺失），账号权限不全时这里应当是**空态而不是错态**。
  ② **两格「未采集」凑在一屏**：这一条实机已经回过一次话，回的是「纳管态势，4 个卡片高度不一致」。查下来不是
  「未采集」这个口径的问题，而是那一档只有 11sp、比大数字的 20sp 矮 13 像素，把四张卡的下沿拉不齐
  （修法与两道负对照闸门见 6.8 第 6 小节末段；顺带订正：没开跟踪时落进「未采集」的是**两格**——捕获事件与阻塞链，
  终端会话与纳管资产两格恒有数字，0 也是真话）。剩下的仍是原来那一句：两格同时空着，读起来像「界面没做完」
  还是像「实话」需要眼睛判（口径 ① 定的是宁可空着）。若判为前者，改的是**文案与那一格的措辞**，不是去造一个演示数字。
  ③ **★ 收藏**：悬停档取哪一色、孤儿收藏会不会长出幽灵卡，两半都已进闸门（`starTier` 四组组合、
  `TestOrphanFavoriteProducesNoCard`），改名/换类型后动作送错目标也已被修并被 `assetByID` 锁住。实机只剩三件：
  点一下是否**当帧**换色并置顶（`assetOrder` 按收藏排序，进程内测不到「当帧」这层）、重启后是否还在
  （写进 `app_settings.json` 的收藏列表，与设置中心同一份）、**22dp 见方的星在 125%/150% DPI 下是否好点中**
  （进程内按 1px/dp 扫，扫不出真实缩放下的指感）。
  ④ **2 秒限流的「不自动」**：快照时刻现在常态印在态势栏摘要句尾（`postureNote`，零值时刻印「时刻未知」），
  所以原来那条「不可接受就把时刻藏起来」的退路已经封掉——现在藏无可藏。实机只剩一句判断：站在这屏前看着一个
  两秒才走一格的时刻，这个「不跟着实时跳」能不能被接受；若不能，方向是**降 `syncWorkbench` 的节流窗**或改成
  事件驱动重算，而不是把 `config.LoadAppSettings()` 的读盘摊进每一帧。
  ⑤ **跳转是否把上下文带过去**：卡上的「跟踪」现在会先把目标模块的实例下拉拨到自己那张卡的名字
  （`UseProfile`，只改选择、不启动不停止；看板级按钮与发射台传空串＝纯切页）。实机要验的是落地后的**整体**状态：
  下拉里是不是那一台、数据库/Schema 与对象树选中态是否跟着对、原来正在跑的跟踪有没有被这次跳转搅动（应当没有），
  以及「管理全部资产」「在查询页打开」两条老出口的选中态（与前面存储过程那条④同源）。
  ⑥ **事件流的口径 ③ 与顺序**：「另有 N 条」的算术已抽成 `feedWindow` 并表驱动锁住，这条不再需要实机核对。
  仍要眼睛与决断的是两件事：「本次会话排查事件」退出即清空、不写 `history.db`，这条口径要确认被接受；
  以及事件多到要往下滚时那句「另有 N 条更早的事件」还在不在视野里。排序按**本机收到的时刻**倒序，
  服务器时间与本机不一致时（跟踪事件的 `At` 取的是本地）会不会与 API 请求混排成看得出乱序。
  ⑦ **工作台自己的内存**：`home` 已实现 `MemoryReport()`，取证串里现在必须有 `[工作台]` 与「快照资产」（
  `TestSnapshotMemoryAttribution` 的负对照换成 `[设置配置]`），「隐身」这件事本身已修。实机只剩一次读数：
  开着工作台静置十分钟，任务管理器增量是否仍远在 500M 线以下；若不对，先读日志里那句「快照资产N 链N 事件N」
  随时间的变化，再谈要不要降采样频率。
  附带两项也各自收了一口：窄窗格距已有坐标闸门（880×1200 实测四列本来就等宽、星号格距约 210，这条是防回归），
  剩下的是列被压窄时**名字先省略**还是卡先重叠的观感；四带分层已有 6 项「两两不同色」的像素断言（深/浅各 3），
  剩下的是「看得出层次」这一主观判断。
- **PostgreSQL V1 的实机四查（2026-09-24 记为「未验」而不是「已验」；同日拿到凭据后本机首次跑通，逐条闭合状态见本节最后那条）**。闸门代码已就位：
  `DBOPS_LIVE=postgresql go test ./internal/modules/sql_query -run TestLivePostgres -count=1 -v`。
  本轮真跑过一次，输出是
  `postgres_live_test.go:26: 配置里没有 postgresql 连接，§10.3 的这一路验不了：先在设置的连接管理里建一个…`
  → **FAIL，不是 SKIP**。这是刻意的：`DBOPS_LIVE` 点名了某方言却没有该型资产时报错退出，因为「你把开关打开了却说没有连接」
  本身就说明这一路没验，把它降级成 SKIP 就等于把「未验」记成「通过」（同一口径见上面存储过程那条）。
  **本机确实有一台真服务器在听**：`postgres.exe` PID 7184 占着 `0.0.0.0:5432`，差的只是一条凭据，
  而设置里的资产是加密存的（`%APPDATA%\DBOpsStudio2026\app_config.enc`，AES-256-GCM，见 `config/cipher.go`），凭据不由我猜、也不从密文里翻。
  补一条 PostgreSQL 资产后这四查就能闭合：① `application_name` 是否真的带着 `config.InternalPostgresAppName`
  落到服务端（它是 DSN 里的运行时参数，不是驱动开关，离线只能证字符串拼对了）；② `loadPostgresSchemaList`
  的排除条件在真服务器上**两个方向都要对**：既不漏系统 schema（`pg_catalog`/`information_schema`/`pg_toast`，以及各家扩展
  自己建的），也**不误杀用户 schema**——库里若存在 `pgx`/`pgaudit` 这类 Schema，它们必须出现在树里（这条正是 6.12.7 那个
  `LIKE` 通配符缺陷的形状；离线已经用 `pgLikeMatch` 把 SQL 与 Go 两侧口径逐名对上了，但真服务器有没有把 `ESCAPE '!'` 按字面算，
  只有连上去才说得准）；
  ③ `SET search_path TO "x"` 之后 `SELECT current_schema()` 是否回到同一个 `x`（PG 对不存在的 search_path 条目
  **静默接受**，这一条离线测不出来）；④ 视图/函数/存储过程三档的源码查询在真版本上跑不跑得通（`1.10.2+ui` 起这一步改走动作层 `loadSchemaSource`，不再直接调生成器 —— 6.12.8 那条断链正是被「闸门调生成器」这层近路漏过去的）、`prokind`
  在 PG 11 以下是否按预期走 `t.Skipf` 而不是把 42703 抛给用户。
  第 ④ 查还带着 6.12.7 补的那半句：**同名重载**的函数在真服务器上连点两次「查看创建脚本」，出来的必须是同一份 DDL。
  另有两条闸门覆盖不到、只有真机给得出话的（原来这里排着三条，第三条 `sslmode` 已在 `1.11.0+ui` 改掉并实机闭合，
  见下面那段与 6.12.9）：
  PG 专有类型走的是「扫进 `any` → `sqlValueString`」这条通用路径（executor.go:265，`[]byte` 直接 `string()`），
  所以 `bytea` 大概率显示成 `\x…` 十六进制串、数组显示成 `{1,2,3}`、`numeric` 保持文本（不因转 float64 掉精度）——
  形态对不对、要不要专门处理，得在真库上看一屏；带中文与大小写混合的 schema/表名在对象树与双引号标识符引用下能否点开。
  （密码/库名含 `#` `%` `'` `\` 空格这一类**已经**离线钉住了：`dsn_test.go` 用驱动自己的 `pq.ParseURL` 反解并逐字段比对，
  不在实机待验清单里。）
- **PostgreSQL 实机四查：2026-09-24 本机首次跑通，闭合了三查半**（用户给出本机实例凭据并在设置中心建了 `pgsql`
  资产之后）。命令：`DBOPS_LIVE=postgresql DBOPS_LIVE_PROFILE=pgsql go test ./internal/modules/sql_query -run TestLivePostgres -count=1 -v`，
  结果 **PASS**，逐条对上上面那四查：
  ① 服务端 `current_setting('application_name')` 读回 `DBOpsStudio2026` ⇒ 闭合；
  ② 列出 **18 个用户 schema**、一个系统 schema 都没漏进树（`isPostgresSystemSchema` 的排除条件在真服务器上方向对）⇒ 闭合，
  但**这一查只证到「不漏」**：本机没有 `pgx`/`pgaudit` 这类**以 `pg` 开头却该留下**的 schema 出现在结果里，
  「不误杀」那一半仍只有离线的 `pgLikeMatch` 双口径比对兜着（6.12.7）；
  ③ `SET search_path TO "appointment"` 之后 `SELECT current_schema()` 回到同一个名 ⇒ 闭合；
  ④ 走**动作层** `loadSchemaSource` 的真库源码读取：函数一档读到 `billing.prevent_payment_ledger_mutation` 的 190 字符 DDL ⇒ 闭合；
  **视图与存储过程本机一个都没有**，这两档的源码在真库上**仍属未验**——闸门现在会把这种情形明写成
  「样本为空，不算通过」而不是静默跳过（上一版正是静默跳过后整条报绿的）。
  本机服务器是 **PostgreSQL 15.3**、`ssl = off`，所以 `prokind` 在 PG 11 以下走 `t.Skipf` 那一支、
  以及「同名重载连点两次出同一份 DDL」这两条**没有**被动到。
  **sslmode 两查（本批新增）**：会话侧 `pg_stat_ssl.ssl = false` 与连接串里的 `disable` 对齐（非超级用户读本后端那一行也顺带证伪了
  「这道视图要 superuser 才读得动」的担心）；**负对照 2c** 把档位翻成 `require` 重连，驱动回
  `pq: SSL is not enabled on the server` —— 与用户报的那句一字不差，等于当场证明这一档真的接到了线上、修复打在同一根因上。
  **仍只有眼睛能判的两条**：换到「要求加密」那一档后，「连接加密 (sslmode)」这格在下拉里看不读得懂、
  与「数据库名 / Service Name」并排之后表单在 150%/175% 缩放下要不要折行；以及一台**真开了 TLS**（或 `pg_hba.conf` 只放行
  `hostssl`）的实例上 `require` 档连不连得通——本机这台给不出这个证据。
- **SSL 分区（`1.12.0+ui`）实机跑到哪一步**：同一条 `TestLivePostgresSessionAndSchemaTree` 在 2026-09-24 复跑，
  结果 **PASS**，ssl 两查比上一轮加严：2b 改成按「非 `disable` 即应加密」判 `pg_stat_ssl.ssl`（上一版只认 `require`
  一档，选 `verify-ca` 会被误判成失败），2c 从一档翻成**三档逐个试**。本机 PG 15.3 / `ssl = off` 的实测是：
  `disable` 连通，`require`/`verify-ca`/`verify-full` **三档全部**以 `pq: SSL is not enabled on the server` 被拒
  ⇒ 下拉里选的档位确实进了连接串、且没有一档被静默降级成明文（这是「静默降级」类缺陷在本机能给的最强反证）。
  **PG 侧给不出来的那半截**：TLS **成功**路径（三档真握手）、`sslrootcert`/`sslcert`/`sslkey` 三份文件的
  **读取与解析**（含「文件不存在以 `open …: The system cannot find the file specified` 失败」「PEM 不合法以
  `couldn't parse pem in sslrootcert` 失败」两条）——lib/pq 读文件发生在**握手之内**，所以本机这台
  `ssl = off` 的实例给不出证据，仍按未验记（不把 Skip 当通过）。离线侧这些分支的形状由 `dsn_test.go`
  钉住（键发不发、空白省略、未勾选整段省略）。
  **MSSQL 侧本轮补到了实机**（此前记的「本机无可连的 SQL Server 实例」是错的：`127.0.0.1:1433` 上有
  SQL Server 2019 Enterprise）：`TestLiveMSSQLEncryptionReachesServer` 只读当前会话的
  `sys.dm_exec_connections.encrypt_option`，未勾选 = `FALSE`、勾上 = `TRUE` ⇒ 勾选框真的到了线上，
  而且 `encrypt=mandatory` 在本机做了成活的 TLS 握手（这一家驱动的证书读取发生在**拨号之前**，
  所以「驱动拿到路径之后读不读得动」在 MSSQL 侧不需要真库：`settings/dsn_driver_test.go` 实测
  文件不存在以 `cannot read certificate …: The system cannot find the file specified` 失败、
  `.cer` 后缀以 `certificate type .cer is not supported` 失败，两条都是驱动原话、由状态行透传）。
  同一条闸门也当场把 `invalid encrypt 'required'` 钉成反例——那是本批第一版下发的值，
  勾上之后每条 MSSQL 连接都连不上，修与取证见 6.13.8。仍未验的只剩带真证书链的
  `certificate=`（要一台按自己那份 CA 导出的实例）与 TLS 失败细节的措辞。
  界面上另有一条只有眼睛判的：新增的三行证书（标签＋输入框＋「…」按钮，PG 展开后整表单
  实测 529dp / 预算 560dp）在 150%/175% 缩放下会不会折行、长路径在框里从哪里开始截——
  `themecheck` 的离屏夹具里没有设置表单（见 6.13.6 那条改判），这一条闸门覆盖不到。
- **PG 对象树补「数据库」层（`1.13.0+ui`）实机跑到哪一步**：新增一条 `TestLivePostgresCrossDatabaseTree`，
  与上面那条老闸门同一天复跑，**两条都 PASS**。它闭合的是「跨库」这一整类离线看不见的错，逐段是：
  ① 资产填 `postgres`、节点要 `go_task_api` ⇒ 服务端 `current_database()` 读回 **`go_task_api`**（拨号真的按节点走，
  不是连接串拼对了而已）；② 跨库展开 `"go_task_api"."public"` 列出 **5 张表**；③ 跨库读源码：`his` 库的
  `uuid_generate_v1` 读到 **161 字符**；④ **对照组**——同一个节点、同一个作用域，只把连接换回资产自己的 `postgres`
  ⇒ `sql: no rows in result set`，读不到。第 ④ 段是整条闸门的存在理由：没有它，①②③ 全可以在「查询根本没按库走」
  的情况下照样绿（PG 的目录视图每库一份，连错库给出的是**另一个库的同名对象**，比报错更坏）；
  ⑤ 端到端：页签落库 `go_task_api`、Schema `public`，`SELECT COUNT(*) FROM "projects"`（**非限定名**）查得 2 行
  ⇒ 「库进连接串、Schema 进 `search_path`」两格各自到位之后，用户什么都不限定也查到对的对象。
  **仍属未验的三条**（照实记，不当通过）：① 跨库读**视图**与**存储过程**源码——本机 12 个可连库在非系统 schema 下
  `relkind='v'` 与 `prokind='p'` 逐库计数**全为 0**（`psql` 只读实查），样本为空，这一档要有一台真带视图的库才验得了；
  ② 树多一层之后的界面：缩进与行高、`对象树搜索` 与「原地刷新」在多一层时的恢复、150%/175% 缩放下会不会挤——
  闸门只证到数据与路径，**这一条只有眼睛判**；③ PG 页签的 `search_path` 那一格（`page.Schema`）**界面上现在没有
  任何指示器**（工具栏那一列已经是库）：数据对，但用户看不出「这个页签的非限定名会解析到哪个 Schema」。
  要不要补第二格下拉、或把 Schema 露在页签标题/状态栏上，是界面决策，见 6.14.3 末条。

- **「退出时关闭所有连接」（§6.15，已随 `1.16.0+ui` 出产物，2026-09-26）实机三项**：离线的 18 条闸门只证到「关闭计划对、
  错误不吞、预算吃得住」，证不到**服务端真的不留东西**。① **ON 档**：连真 MSSQL 起一个跟踪 + 开两个 SSH 页签
  + 跑一条查询 → 关窗 → 服务端 `SELECT name FROM sys.server_event_sessions WHERE name LIKE 'DBOpsStudio%'`
  应为空、`sys.dm_xe_sessions` 亦空，SSH 侧会话数归零；② **OFF 档**：同样操作 → 那条 XEvents 会话**应该还在**
  （这才是这一档的真实代价，也是副标题写的那句话）——验完要手动 `DROP EVENT SESSION`，或明确授权我删；
  ③ **慢网**：拔网线/黑洞 22 端口后再退出，程序要在 8 秒预算内消失，不出现「窗口没了但进程还在」。
  ②③ 两条离线永远造不出来：前者要真服务器，后者要真断网。**只有用户能验，未验就是未验**。

- **「监控采集间隔」（§6.16，已随 `1.16.0+ui` 出产物，2026-09-26）实机四项**：离线的 16 条闸门只证到「档位表对、偏好落得下去、
  两个引擎建出来的 `EngineConfig.Interval` 与 DDL 里的 `MAX_DISPATCH_LATENCY` 是同一档」，证不到
  **界面真的更快、服务端真的没被打起来**。① **MSSQL 真实例**：100 毫秒档开捕获 → 事件出现的延迟应明显低于
  今天（默认 500 毫秒 + 派发延迟 0）；同时看这个 login 在服务端的 CPU 与等待，确认没被抬起来——
  每次轮询都是**整个 ring_buffer 的 XML 全量读回**，10 次/秒是实打实的读放大；② **对比档**：同一负载下
  100 毫秒与 1 秒各跑 60 秒，记界面延迟与客户端内存。这一条是给用户判断「值不值」的数字，**不是通过/失败**；
  ③ **Oracle 真实例**：取证日志里 `poller.start interval_ms=%d` 那一行就是判据（现在它与 ticker 同读一个
  `interval` 变量，见 6.16.7 订正 3），改档位它必须跟着变；④ **正在捕获时改档**：当前会话按原间隔继续、
  下一次点「捕获」才变，和该行下面那句说明文字一致——这一条是 6.16.3 拍的 A 档，代码上是「档位只在建引擎时
  读一次」这一**没接线**的性质，离线闸门反而抓不到它（抓到了就说明做成了热重建）。①②③ 都要真库，
  ④ 要真会话。**只有用户能验，未验就是未验**。

- **「存储与日志」（§6.17，已随 `1.16.0+ui` 出产物，2026-09-26）实机四项**：离线的 24 条闸门只证到「一处真值改到了 8/8、
  凭据不上盘、开关在调用点判、两行共用一把模态锁」，证不到**真开了窗口、真换了目录、真落的是那份文件**。
  ① **「查看配置 → 打开」**：资源管理器要开到 `%APPDATA%\DBOpsStudio2026` 那一层并选中它。
  `explorer.exe` 成功时也返回非零，代码里只 `Start()` 不 `Wait()`，所以**退出状态不是判据**，眼睛才是判据；
  ② **改目录 → 重启**：把「日志存放位置」填成 `D:\dbops-logs` → 保存（状态栏应写「重启程序后全量生效」）→
  退出再启动 → 八份 `.log` 与 `heap-*.pprof` 全在新目录，**旧目录一分钟不再增长**（旧文件还在是正常的，
  程序不搬历史）；顺带确认 `oracle-raw/` 与 `font-cache/` 仍留在原目录——那是拍板过的不跟随范围；
  ③ **写不进去的目录**：填 `C:\Windows\logs`（或一个只读盘）→ 应「不崩、不改偏好、编辑框退回原值、状态栏报原因」，
  这一条离线用「父路径是个文件」造过阻塞，真 ACL / OneDrive 占位那条只有实机能造；
  ④ **API 调试日志**：开着它发一个带 Bearer 的真实请求 → 打开当月的 `api-debug-YYYYMM.log`，确认授权头是
  `********`、正文被截断且写明截了多少；关掉后再发一个请求，文件**字节数不动**。这一条最容易出事的不是截断而是
  「接口返回里带患者数据」——**用完记得关掉**（副标题已经这么写）。①②③④ 都要真机真进程。
  **只有用户能验，未验就是未验**。

- **「共享配置的两道写入防护」（§6.22，已随 `1.16.0+ui` 出产物，2026-09-26）实机两项**：
  离线的 15 条闸门（`atomic_file_test` 4 + `shared_config_test` 7 + `shared_config_windows_test` 3 +
  `shell_test` 1）只证到「被拦时不落半份、四个落点都拦得住、唯一实例能自己接管」，
  而互斥那条走的是**脚本化探针**（`scriptedProbe` 顶替内核调用），所以真双开的行为一条都没证到。
  ① **双开拒绝写**：同一台机器连开两份程序（同一用户、同一 `%APPDATA%`）→ 在第一份里改主题并保存（应正常，
  状态栏右端无提示）→ 在第二份里改任意设置并保存 → **应报「共享配置正由另一个实例持有，本次未写入
  （受影响文件：app_settings.json）」**，且第一份的改动不能被抹掉；再看第二份窗口状态栏右端那一截提示
  是否出现。② **接管与自愈**：把第一份**直接结束进程**（不要正常退出，这样才会走 abandoned 那条路径）→
  等 2 秒以上 → 第二份保存应恢复正常、状态栏那截提示应自己消失。
  两条合起来才是这个功能的真判据：**「后写者整份抹掉前者」这件事在真机上没有重现**，
  而它反过来也意味着——如果现场本来就要并排开两份对比参数，**只有先保存的那一份会留下**，
  第二份的改动得改完就退出重启才算数。这一条要不要做成「第二份也能写、但按字段合并」是产品决策，
  §6.22 明确没做（现在的口径是拒绝而不是合并，理由是合并两套偏好没有可靠的胜出规则）。
  另有一条**只在 386 产物上成立**的确认：x86 那份也走同一把 `Local\` 互斥量，与 x64 那份应当互相拦得下
  （离线只保证它编得动，见 §6.22.5 第 2 条）。**只有用户能验，未验就是未验**。
- **「页签级执行状态搬家」（§6.20.3，随 `1.17.0+ui` 出产物，2026-09-26）实机五项**：离线的 7 条交互闸门 + 3 条组件测量 +
  6 项像素断言全部跑在**黑洞 TCP + 真驱动**上（不连真库、不要凭据），因此下面这些一条都没被离线证据覆盖：
  ① **真库里的"执行中"能不能被「停止」掐掉**：离线实测只有 MySQL 在握手期约 10ms 响应 `context canceled`，
  **MSSQL（go-mssqldb 1.7.2）与 PostgreSQL（lib/pq 1.10.9）在 5s 内根本没中止**——那是拨号阶段不吃 ctx；
  真库查询通常已过拨号，所以"停止没用"这个结论**不能外推**，但也**不能凭猜写成能**。判据：MSSQL 跑 `WAITFOR DELAY '00:00:20'`、
  PG 跑 `SELECT pg_sleep(20)`、Oracle 跑 `DBMS_SESSION.SLEEP(20)`，点「停止」后看**多久**结束、状态栏那句是不是「查询失败」。
  ② **服务端侧是否真的中止**：UI 上页签停了不等于库里的会话停了，去 `sys.dm_exec_requests` / `pg_stat_activity` 里
  看那条还在不在（医疗现场一个实例常开几十个连接，"停了但没杀"会攒成占坑）。
  ③ **两页真并行**：开两页各跑一条慢查询，第二条要能启动、第一页的「停止」灰、第二页的亮。
  ④ **忙点在真缩放档下读得出来**：像素夹具只在 100% 采样，150%/175%/200% 下那颗圆点会不会把页签文字挤成省略号、
  或与关闭那颗「×」叠在一起，只能真机看。
  ⑤ **连点「+」不再撞身份**：修之前是同一 tick 两个同 ID 页签（第二页关不掉也切不到），修法是加单调剂数；
  真机上连点 6–10 次「+」再逐个关，核对每一页都对得上自己那一页。
  **只有用户能验，未验就是未验**；这一批**没有**凭据就跑过任何真库。
- **「补全／格式化的方言轴」（§6.20.4，随 `1.17.0+ui` 出产物，2026-09-26）实机一项，且这一项不需要凭据**：
  14 条闸门全是离线的纯函数与动作路径，唯一证不到的是**人眼在真界面上读不读得惯**——四家资产各建一个页签，
  编辑器里敲 `select top 1 a from dual where rnum=1`，点「格式化」，核对：MSSQL 页签里 `TOP` 大写而 `dual`/`rnum` 不动、
  Oracle 页签里 `DUAL` 大写而 `top` 不动、PG 页签里三个都不动；再在 Oracle 页签敲 `TO` 看候选**不该**再出现 `TOP`。
  补全弹层不依赖元数据加载（`addBuiltins` 走的是内置词表），所以**不连库也能验**。
  若用户认为"不认识的字也一起大写更省事"，这一档要回退成整窗并集，那是一句口径的事、不是代码难度。
- **「多结果集导航补齐」（§6.20.5，随 `1.17.0+ui` 出产物，2026-09-27）实机三项，都不需要凭据**：
  14 条闸门跑在离屏 100% 缩放的 `input.Router` 夹具上，下面三条恰恰是离线证不到的：
  ① **一条脚本产出多份结果**要真连一个库（MSSQL 跑 `SELECT 1 AS a; SELECT 2 AS b, 3 AS c`，或任意带两条
  `SELECT` 的批处理）——离线的 8 条交互闸门喂的是手搓的 `ResultSet`，**没有**经过驱动与 `script_exec` 的切分，
  所以「序号真的按语句而不是按结果集落在同一份数据上」这件事只有真机能证。核对：下拉两行分别写「语句 1」「语句 2」，
  切到第二行时网格列名跟着变成 `b, c`。
  ② **200dp 的候选文字会被裁到哪一步**：候选文案最长约 `结果集 12 · 语句 12：SELECT … （1,024 行·已截断）`，
  而弹层那一行是 `MaxLines=1` 且**没有省略号**（`select_box.go` 的 `layoutOption` 靠裁切收口）。
  150%/175%/200% 缩放下请眼看：编号（最要紧的那一段）在不在、被裁的是尾部语句摘要还是把编号也吃掉了、
  以及这排新控件（页签 · 上一 · 下拉 · 下一 · 执行消息）在窄窗下会不会把右端的「导出格式／导出／收起」挤出条带。
  若结论是"该带省略号或该加宽到 240dp"，那是一句口径的事，改起来在 `resultSetOption` 与 `layoutResultBand` 那一行宽度。
  ③ **`Alt+←` / `Alt+→` 在真输入法下不抢键**：离线只证了「Ctrl+→ 与裸 ← 没被吃掉」（gvcode 的按词移动照旧），
  真机上要验的是中文输入法**组合期间**按 Alt+方向键不会既切结果集又留下半截拼音（IME 组合态由平台层收口，
  见 §6.11 与 #108 那一条；组合期不派发按键这件事只有 Windows IME 在跑时才成立）。
  另有一条**顺带请眼验**（不是新功能，是刚修的行为）：SQL 查询页里任一下拉**展开后再点它自己那颗主框**，
  现在应当**一下就收起**——修之前要点两下才关得上（根因见 §6.20.5 那段"页级收起区"）。工具栏那三格
  （实例／数据库／导出格式）与结果框这一格共用同一组件，四条都得试一遍。
- **「执行计划一键入口」（§6.20.6，随 `1.17.0+ui` 出产物，2026-09-27）实机四项，都不需要凭据**：
  9 条闸门（含 11 个子用例）跑在黑洞 TCP＋真 MySQL 驱动、记录型假驱动与纯函数上，**一次真库都没连过**，
  所以下面四条讲的是"真库会不会给出与离线设想不同的形状"：
  ① **MSSQL 的 `SET SHOWPLAN_TEXT` 权限与真实计划形状**：离线只断到"发了 ON 也发了 OFF"，
  真机上要验的是低权限账号（医疗现场常用只读账号）报什么错——判据是状态栏那句应当是
  「执行计划失败: SET SHOWPLAN_TEXT ON 没能开启: …」而不是静默或一串乱码；再核对计划确实是
  **一列 `Query Plan` 的多行文本树**（若某版本返回多列，网格读法要跟着调，那是新口径不是本批已验）。
  ② **MySQL/PG 的 `EXPLAIN` 列形状**：MySQL 是 `id/select_type/table/type/rows/Extra` 那一排、
  PG 是**单列 `QUERY PLAN`**，两家离线都只断"发了 `EXPLAIN …`"，没断过读回来的格子长什么样。
  顺带核对 PG 那份计划**没有**因为不带 `ANALYZE` 而缺行数估计（这正是"绝不执行"那条口径要付的代价，
  如果用户认为缺代价太高，改法是加一档显式勾选的 `EXPLAIN (ANALYZE, BUFFERS)` 并连带改 §6.20.6 的口径 1，
  **不是把默认档换成会执行的那一种**）。
  ③ **工具栏从三颗变四颗之后的排布**：`执行 · 执行计划 · 停止 · 格式化` 四颗图标按钮，
  在 150%/175%/200% 缩放与窄窗下会不会把**同一排右端**那几格挤没或叠在一起——这一排右端是
  「实例」150dp、「数据库」100dp 两个下拉与那行`行 x, 列 y | 方言`标签（`sql_toolbar.go:49-69`），
  「导出格式」下拉在结果条带那一排，不与这四颗争同一行；
  themecheck 停在没有这条工具栏的空态，**这条只有真机能看**。
  ④ **计划被行数上限掐断时那句提示读不读得懂**：跑一条大表的多语句脚本、把设置里的「默认行数上限」调到很小，
  核对状态栏末尾出现「（计划行数已达上限，后面的行未读取；…）」，并且**多份计划时导航那套（下拉／上一个下一个／
  `Alt+←→`）确实能逐份翻过去**——离线只断过文案，没断过"计划份数≥2 时条带真的画出来"。
  另有一条**只需眼验的口径确认**（不需要库）：Oracle 页签点那颗按钮，状态栏应当说的是
  「…`plan_table`…`DBMS_XPLAN`…」这一整句理由，而**页签不应进入执行中、也不该有转圈**；
  这条在离线是同步断言（`Running`/`Epoch`/文案），真机上要确认的是"没有十几秒的等待"这一体感
  （离线端口选的是没人监听，真机若是慢链路，症状会不同）。
- **结果网格表头右键「复制列名」（§6.18，随 `1.17.0+ui` 出产物，2026-09-27）实机六项，都不需要凭据**：
  10 条闸门与 4 条像素断言都跑在进程内 `input.Router` 上，剪贴板那一环**在 headless 下永远不落系统剪贴板**，
  所以下面第 ①②条只能真机验：
  ① **粘出来确实是列名**：五张表（SQL 结果、存储过程回结果、MSSQL 跟踪、Oracle 跟踪、设置中心资产表）
  各右键一次表头 → 点「复制列名」→ 粘进 SQL 编辑器，得到的应当是列标题**原样**（不加引号、不加表前缀、
  不做大小写变换）；中文列名与带空格的列名各试一次。
  ② **状态栏只对 SQL 结果那张报**「已复制列名 xxx」，另外四张表按 6.18.6 待拍 ⑤ 的口径**故意不报**——
  现场确认这一档"没反馈"是可接受的，还是要给其余四张各接一行。
  ③ **横向滚到最右再右键**：菜单不能垂出网格右沿（6.18.7 记的夹取只往左不往右），最右那列的菜单
  应当整块看得见、两行都点得着。
  ④ **明暗两套主题 + Windows 150%/175%/200% 缩放**：菜单宽 115dp、行高 32dp 是等比跟随还是被裁，
  悬停那一行的主题色底色在两套色板里都认得出（`actionMenuRowVisual` 那条 09-24 的修复在新宿主上的复验）。
  ⑤ **选中一格 → 右键表头 → 点「复制列名」→ 那格的选中态还在**：离线靠 `clearSelectionIfUnfocused` 那条
  每帧判定证过（撤掉每帧 `FocusCmd` 会红，见 6.18.7 对照 C1），真机上要确认的是**紧接着按 Ctrl+C
  复制到的仍是那一格**，而不是空操作或整行。
  ⑥ **中文输入法组合期里开菜单**：面板输入框在 IME 组合中被打断再重开，不留残字（与 §10.3 那九项同一族，
  这里只多"菜单插在中间"这一跳）。
- **SQL 快捷输入模板（§6.19，随 `1.17.0+ui` 出产物，2026-09-27）实机六项，前三项不需要凭据**：
  16 条闸门全在进程内（`input.Router` 合成事件 + `t.TempDir` 当 `APPDATA`），下面这些是离线**结构上碰不到**的：
  ① **真按 Tab 展开**：弹层锚在光标下方，行高、缩写的对齐、「快捷输入」那一列解释在真字体与真 DPI 下的形状
  离线只断模型不断像素；顺带确认展开后紧接着能继续打字、不需要先点一次编辑器。
  ② **跨重启还在**：配两条（含一条中文缩写「住院医嘱」）→ 关掉程序 → 重开 → 列表与展开都照旧。
  这一步真机走的才是 `sql_snippets.enc` + `app_config.key` 的**真实读盘路径**，离线断的是同一目录下的往返。
  ③ **密钥没的时候要说实话、且不许清文件**：把 `app_config.key` 改名（或换一台机器的密文文件）→ 点那颗按钮，
  程序**不崩**、状态栏报「快捷输入不可用：…」、`sql_snippets.enc` **一个字节都不许多**（离线那两条是用
  "文件写成非密文"模拟的，"密钥缺失"与"密钥不匹配"两支解密路径真机才走得到）。
  ④ **中文输入法组合期打缩写**：切到拼音，边拼边看编辑器与弹层——组合串不该落到非编辑器目标、
  撤掉组合后不该留残字（[[§10.3 IME 九项]]的同一族，这里多"缩写正好是补全前缀"这一跳）。
  ⑤ **方言绑定在真连接上的那一刀**：同一条模板绑 T-SQL，在 MSSQL 页签打缩写出候选、在 Oracle 页签不出。
  离线那两条端到端是用 `config.SetProfiles` 在进程内造的 profile，**没有经过真实连接类型解析**；
  需要现场至少两个不同引擎的资产（不需要凭据的部分只到"候选出不出现"，跑不跑得了语句不算这条）。
  ⑥ **工具条与弹窗在真 DPI 下的形状**：第 5 颗按钮有没有把右侧「实例／数据库」两颗下拉挤位（themecheck
  停在没有这条工具栏的空态，见本节 §6.20.4 那条），以及 700x460dp 的弹窗在 Windows 150%/175%/200%
  与最小窗口 960x600 下向内收得对不对。
- **查询超时档（§6.20.7，随 `1.17.0+ui` 出产物，2026-09-27）实机四项＋一眼验，都不需要凭据**：
  18 条闸门跑在黑洞 TCP 端口（只 `Listen` 不 `Accept`）＋真驱动、进程内 `input.Router` 与纯函数上，
  **一次真库都没连过**，所以下面讲的是"真库会不会让这条保险看起来不像保险"：
  ① **真实慢查询到点之后的三件事**：档位调 5 秒，跑 `WAITFOR DELAY '00:00:20'`（MSSQL）或 `pg_sleep(20)`（PG）——
  状态栏说的应当是「执行超时：等待 5 秒未返回…」（不是"失败"、不是静默），这一页**放回可用**且同页立刻能再点一次
  「执行」，页脚那句「耗时」仍指着**上一次**的结果而不是 5 秒（`releaseTimedOutRun` 刻意不写 `Duration`，
  离线只断到字段没动，"屏幕上那行数字有没有跟着跳"是真机一条）。
  ② **服务端会话到底停没停**：离线能证的只有"我们不再等"，对面那条语句大概率仍在跑——真机上到点之后去
  `sp_who2`/`pg_stat_activity` 看一眼那一行还在不在，**这条决定要不要在后面接一把"顺手 KILL"**（那会撞上待拍 ⑥
  "不新增破坏性动作"，所以本批一个字没做，只把话说在文案里）。
  ③ **「不超时」档在真库上是否还挂死**：选「不超时」跑同样那条慢语句，这就是本批之前的行为；要确认的是唯一出口
  「停止」在**执行段**认不认账（§6.20.3 量过的是预登录拨号段不认，两段不是一回事）。若执行段也不认，
  那"这一页只能等"就是真机症状，判据要写进 6.20 表第 2 行而不留在这里。
  ④ **改档位只影响下一次点击**：正跑着的时候另开设置中心把 60 改成 5，手上这一轮**不应当**提前放回；
  再点一次才按 5 秒。这条在离线是 N14 那条变异（快照口径），真机上验的是"改设置不打断我手上这条"这一体感。
  另有一条**只需眼验**（不碰库）：设置中心「数据库与查询」→「执行超时」那一下拉，六档标签
  （不超时／30 秒／60 秒／2 分钟／5 分钟／15 分钟）在深浅两板与 150%/175%/200% 下读得完、
  **树上那一行看得见**（N19 实测：删掉它既有 5 条闸门全绿，所以"树里有没有这一行"离线结构上碰不到），
  以及超时文案末尾那句「档位可在设置中心「执行超时」调整」在窄窗下会不会被状态栏 `MaxLines=1` 掐掉后半句。
- **页签保持连接（§6.20.8，随 `1.17.0+ui` 出产物，2026-09-27）实机六项＋一眼验**：
  35 条闸门全在进程内（记录型假驱动 ＋ 黑洞/关闭端口 ＋ `input.Router` 跨帧点击），**一次真库都没连过**，
  所以**会话级状态到底留不留得住、服务端叫什么编号，离线在结构上就碰不到**，下面每一条都要真连接：
  ① **跨点击真的不重拨吗**（这一条是整批的立项理由）：同一页签连点两次「执行」，中间跑
  `SELECT @@SPID`／`SELECT CONNECTION_ID()`／`SELECT pg_backend_pid()`，两次数字必须**一模一样**；
  再验一条更硬的——第一跑 `CREATE TABLE #t159(a int)`（MSSQL）或 `CREATE TEMP TABLE t159(a int)`（PG）
  插一行、第二跑直接 `SELECT COUNT(*) FROM #t159`，**第二跑要能看见那一行**。离线只能证"没重拨"，
  证不了服务端真的把会话态留着（三家连接池／代理（如 PgBouncer 的 transaction 模式、现场常见的 TCP 网关）
  会在中间换后端连接，那时界面上编号不变、临时表却没了——**这一条是这条路线在医疗现场最可能被推翻的前提**）。
  ② **工具栏那格的编号对不对得上服务端**：MSSQL 显示「SPID n」、MySQL「连接号 n」、PG「PID n」、Oracle「SID n」，
  数字要能在 `sp_who2`／`pg_stat_activity`／`V$SESSION` 里找到同一行；**找不到就说明问法读的是别人的会话**
  （离线那条禁用写法闸门只禁了跨用户视图，禁不了"读到了自己但不等于服务端那个名字"）。
  顺带验权限不足那一档：换一个没有 `PROCESS`／字典权限的只读账号，那一格**应当整个不出现**、
  状态栏**不许**因此报失败（离线 `TestIdentityQueryFailureStillKeepsSession` 钉的是"不发火"，
  真机要钉的是"屏幕上不出现半个 `SPID`"）。
  ③ **回滚安全网会不会自己报错**：三家各跑一次「显式 `BEGIN` 不 `COMMIT` 就结束」，
  然后**立刻**再点一次「执行」——第二跑必须正常出结果，屏幕上不许出现收尾失败的红字。
  这一条专门盯 MSSQL 那句 `IF @@TRANCOUNT > 0 ROLLBACK TRANSACTION`（裸 `ROLLBACK` 在无事务时报 3903，
  会把一次**已经成功**的执行拖成失败）与 Oracle 那句裸 `ROLLBACK` 在 autocommit 下的实际行为；
  离线那两条只断"发出去的是哪一句"和"它在用户那句之后"，**断不了服务端答不答应**。
  ④ **挂着多少条**（待拍 ② 现场要的那个数）：开 6–10 个页签、各跑一次，到服务端数一数这个登录名名下多了几条连接；
  再等过 10 分钟档看它们是否真的掉下来。**按会话计许可的实例这一条是硬判据**——数字不合适就改档位，
  而不是把这一项关掉；改到「不保持」应当一眼回到本批之前的行为（每次执行结束断开、那一格编号也不出现）。
  ⑤ **那一格加长后挤不挤**：工具栏右端现在是「光标位置 ｜ UTF-8 ｜ 方言 ｜ SPID 57」四段，
  离屏夹具停在空态、这一段压根不排版，所以**窄窗与 150%/175%/200% 只有真机能判**：
  会不会把方言或光标那段挤成省略号、页签条与工具栏会不会因此换行。
  ⑥ **改档位不断活会话**：正挂着临时表的时候把 10 分钟改成 30 分钟（或改成「不保持」再改回来），
  手上这条会话**应当继续活着**（离线 `TestIdleSettingChangeDoesNotDisconnectLiveSession` 钉的是字段不回头读，
  真机要钉的是"第二跑还看得见 `#t159`"）。
  另有一条**只需眼验**（不碰库）：设置中心「数据库与查询」→「页签保持连接」那一行，六档标签
  （不保持／1 分钟／5 分钟／10 分钟／30 分钟／1 小时）在深浅两板与三档缩放下读得完、
  **树上那一行看得见**（§6.20.7 的 N19 实测：删掉它既有闸门全绿，所以树里有没有这一行离线结构上碰不到）。
- **事务模式（§6.20.9，随 `1.17.0+ui` 出产物，2026-09-27）实机七项，前六项需要能写的连接**：
  19 条闸门全在进程内（记录型假驱动 ＋ 黑洞端口 ＋ `input.Router` 跨帧点击），**一次真库都没连过**。
  成功路径离线只能证"发出去的是哪一句、走的是 `Tx` 还是 `Conn`、连接还剩几条"，
  **证不了服务端认不认那一句**，所以下面每一条都是离线结构上碰不到的：
  ① **MSSQL：`DBCC OPENTRAN` 里要真的出现事务**。点「开始事务」后跑 `SELECT @@TRANCOUNT`，
  必须是 **1**——go-mssqldb 的 `BEGIN` 走 TDS `BeginXact`（**屏幕上永远看不到一句 `BEGIN TRANSACTION`**），
  所以"它到底开没开"这件事在界面上没有任何文本证据，只能问服务端。
  ② **Oracle：「开始事务」一个字节都不发**。go-ora 只把连接翻成非 autocommit（Commit/Rollback 走操作码
  `0xE`/`0xF`，不是 SQL 文本），于是那一颗**必然瞬间成功**——看着像没反应，其实是它本来就没有往返。
  真机要钉的是改完不提交时**另一个工具读不到那一行**、点「提交」之后读得到。
  顺带钉两条限制：Oracle 这一档**不给只读事务、也不改隔离级别**（我们传 `nil` `TxOptions`，
  一旦有人往后加 `ReadOnly`，go-ora 会直接拒绝）。
  ③ **PG：报错之后那一页进的是 `aborted` 态**（SQLSTATE `25P02`）。事务里任何一句失败后，服务端把整个事务
  标成"除非回滚否则什么都不许再执行"，而**界面上「未提交」还亮着、用户下一步最自然的动作是点「提交」**——
  那时他会拿到 `current transaction is aborted, commands ignored until end of transaction block`。
  要验的是：这句失败文案在状态栏里**读得懂、且明确指向「回滚」**（离线 `txEndFailureText` 只钉了"失败要说人话"，
  钉不了服务端给的原文是不是这一句）。
  ④ **事务开着时点「执行计划」**（MSSQL 的会话级 `SET SHOWPLAN_TEXT ON`）。MSSQL 对"在事务里改 SET 选项"
  有限制，**本批一次真库都没连过、不知道它答不答应**——离线那两条守卫只挡"目标换了"，没挡"事务开着"。
  红字要落在人话上（不许把成功的那一批拖成失败），若真机报不允许，则要么给「执行计划」也配一条事务守卫，
  要么把这句话写进 `txGuardRefusal` 的口径里，**这是个要现场拍了才能改的开口**。
  ⑤ **`begin`／`commit`／`rollback` 三颗没有「停止」**（口径 5 是刻意的：这三句不可取消，
  否则"点了提交却中途被砍"比不能取消坏得多）。代价是**网络卡住时只能等驱动自己回话**：
  把连接指到一个能连上但不答话的地址（现场常见的防火墙放行但不通），点「开始事务」，
  要验的是**整个窗口不钉住**（那三句走协程，UI 线程只碰原子字段，离线有闸门）、
  以及这一页停在「正在开始事务…」时**再点别的执行会被拒**（离线只断了状态文案，断不了真网下的等待时长）。
  ⑥ **关页签／退出程序时服务端那条会话真的消失了**：开着事务直接关页签，到服务端数
  `sp_who2`／`pg_stat_activity`／`V$SESSION` 里自己那个登录名，**条数要减一**、且不留 `open transaction`。
  离线 `TestClosingTxSessionRollsBackThenClosesConn` 钉的是"先回滚再关连接"这个次序（反过来会永久堵死在
  `Conn.closemu` 上，本机实测），**但"堵死"这件事本身只有真网能撞出来**，而它决定的是许可按会话计数时
  现场挂着几条——**这一条与 §6.20.8 第 ④ 项是同一个数的两半**。
  ⑦ 两项**只需眼验**（不碰库）：工具栏那一排现在是「执行／执行计划／开始事务／提交／回滚／…」，
  三颗新按钮在 **150%／175%／200%** 与窄窗下**会不会把原有那几颗挤出去或换行**；
  以及页签上「未提交」那一格与状态栏「未提交 ｜ SPID 57」那一段在**深浅两板**都读得清
  （离线夹具停在空态，这两段压根不排版）。
- **执行失败报出语句序号／错误码／已执行数（§6.20.10，随 `1.18.0+ui` 出产物，2026-09-27）实机六项＋一眼验**：
  11 条新闸门（17 个子用例）全在进程内（记账型假驱动＋黑洞端口＋`input.Router` 跨帧点击），**一次真库都没连过**。
  与第二批前三条不同，**这一族的实机项全部要真连接**——要拿的就是服务端错误本体，其中第 ⑤ 项另需能写的账号。
  ① **那一行到底从屏幕上出来了没有**（这一格离线结构上碰不到，见 §6.20.10 覆盖面边界 1）：三句脚本、中间那句真报错，
  状态栏要读到「查询失败 [编号]: 第 2/3 条「…」，前面 1 条已执行 · …」而**不是**本轮之前那句光秃秃的
  「查询失败: mssql: …」。`runQuery` 里那句 `setStatus(executionFailureText(err))` **没有输出层面的闸门**，
  因为黑洞端口上两种写法产出的字符串逐字节相同 ⇒ 屏幕上是新拼法还是旧拼法只有真机判得了。
  ② **MSSQL 那一格的数字对不对得上**：`SELECT * FROM 不存在的表` 应读作 `查询失败 [208]: …`，
  且这个数字要和 SSMS／Azure Data Studio 里同一句报的错号一致。驱动文本本身不含号（`error.go:26-28`），
  所以那一格是这一批补上去的，读错了就是读错了、没有第二处能对照。
  ③ **PG 那一格给的是 SQLSTATE 而不是数字**（如 `42P01`）：判据不是"有没有"而是**读得懂不懂**——
  现场的人认 `42P01` 这种五字符代号，还是只认"表不存在"？若答案是后者，改法是把类别名一起给（PG 那边取得到），
  **这一条要现场拍了才动**，本批只把号摆出来。
  ④ **MySQL／Oracle 不许出现两遍号**：那两家的驱动文本自带 `Error 1146 (42S02): …` 与 `ORA-00942: …`，
  所以那一格**应当整段不出现**，状态栏仍是 `查询失败: Error 1146 (42S02): …`。若真机看到
  `查询失败 [1146]: … Error 1146 (42S02)`，就是 §6.20.10 那张对照表的前提被驱动新版本推翻了——
  此时离线那条 `TestErrorCodePremisesHoldOnDriverText` **应当同时红**，看它红不红能分清"驱动改了"与"我们写错了"。
  ⑤ **「前面 N 条已执行」对得上服务端**（需能写的连接）：三句里前两句是真 `INSERT`、第三句故意报错，
  然后数那张表的行数——**必须正好是那两句的量**。这一条钉的是口径 4（`executed` 读的是完成的语句数而不是
  `序号-1`）在真库上不是空话。再配合 §6.20.9 的事务模式跑一次（事务里第三句失败）：那一行要说「（未提交）」，
  且服务端 `@@TRANCOUNT` 仍是 1（PG 则是 `25P02` 那个 aborted 态，见 §6.20.9 第 ③ 项）——
  **「已执行」与「未提交」同框读起来矛不矛盾**是个纯文案判据，只有真机上看得准。
  ⑥ **错误消息本身很长时被 `MaxLines=1` 裁掉哪一头**：不必挑哪一种错误，把你们现场见过最长的那句报出来一次即可
  （离线那 8 个子用例里没这一档——纯函数层不看宽度，宽度是渲染层的事），状态栏整行只有一行、省略号留尾
  ⇒ **被裁掉的必然是末尾的驱动原文**，也就是"到底为什么失败"那半句。若真机上这一行常态读不到原因，三种改法要拍：
  把原因挪到行首、让状态栏能占两行、或把序号那一段缩到只剩「第 2/3 条」。**本批按"最常见情形一个字都不变"的口径没动它**。
  另有一条**只需眼验**（不碰库）：单条语句与选区执行那一族（现场绝大多数点击），状态栏那一行与本轮之前**逐字节相同**，
  在深浅两板、150%／175%／200% 与窄窗下都不该看到「第 1/1 条」这种字样冒出来。
- **执行失败报出 SQL 行号／列号（§6.20.11，随 `1.18.0+ui` 出产物，2026-09-28）实机六项，除第 ⑥ 项外都要真连接**：
  7 条新闸门（20 个子用例）全在进程内，**一次真库都没连过**；而这一族问的恰好是"报出的行号和屏幕上那一栏对不对得上"，
  离线只能证到**与行号栏同一把尺**（比的是同一仓自己的 `strings.Count(content, "\n") + 1`），证不到"用户看到的那一栏今天就是这把尺"。
  ① **那一行从屏幕上出来了没有、行号对不对得上**（一项顶两处缺口）：三句脚本、中间那句真报错，状态栏要读到
  「第 2/3 条「…」（第 N 行第 M 列）」，且那个 N **必须就是编辑器左栏那一行**。`runQuery` 里那句接线仍没有输出层面的闸门
  （§6.20.10 边界 1，本批未解决），而行列两格在真点击上是空的 ⇒ 屏幕上是不是新拼法、数得对不对，只有真机判得了。
  ② **夹着批分隔符的脚本**（MSSQL 最典型）：两句之间放一行 `GO`，故意断在第二句 ⇒ 报的行号不能是"本次脚本里的第几行"。
  这一档是"批分隔符吃掉整行字节"那个陷阱在真机上的对照物，离线那条闸门用的是同一段形状、但不是同一台机器上的文本。
  ③ **从记事本或网页粘进来的脚本**（口径 2 唯一没法离线闭合的部分）：把一段多行 SQL 从 Windows 记事本复制进编辑器再执行，
  故意让第 3 行报错 ⇒ 行号对不对得上下？**这一条有可能推翻实现的选择**：如果 gvcode 在粘贴时把 CRLF 归一成 LF，那条口径只是无害；
  如果留下孤立 CR，按口径 2（只数 LF）报出的行号会偏，而这是"错的比缺的更坏"那一档。真机一眼就能分清，修法是把行号栏与换算器
  **一起**改成先归一（两处必须同改，见 §6.20.11 口径 2）。
  ④ **中文列那一格**：含中文表名的那一行报错，列号要落在**肉眼从那行行首数出来的那一格**（按 rune 数），
  而不是按字节多出来的那两三格。现场读的是"第几列"，所以这一条只能眼睛拍。
  ⑤ **选区执行的行号**（口径 1 的屏幕版）：只选中第 5 行那一句去执行、让它报错 ⇒ 那一格要说「第 5 行…」而不是"第 1 行"，
  而「第 N/M 条」按选区里数出来的条数走。两个数字来自同一格文本的两套编号，读起来别别扭扭就要拍口径（要不要只保留其一）。
  ⑥ **那一行现在更长了，被 `MaxLines=1` 裁掉哪一头**（不需要新凭据，接着 §6.20.10 第 ⑥ 项同一次观察）：本批多出的
  「（第 N 行第 M 列）」是七八个字，而省略号留尾 ⇒ 被裁掉的仍然是末尾的驱动原文＝"到底为什么失败"那半句。
  若真机上这一行常态读不到原因，那三种改法（原因挪到行首／状态栏给两行／定位缩到只剩行号）**要在这一批拍**，
  因为这一批正是把那七个字加进去的人。**离线那 20 个子用例没有一条看宽度**——纯函数层不管裁不裁。
- **对象树搜索限流（§6.20.12，随 `1.18.0+ui` 出产物，2026-09-28）实机三项，全都不需要新凭据、但第一项要真连接**：
  6 条闸门（8 个子用例）与 7 处变异全在进程内，**一次真库都没连过**；这一族离线量的是"什么时候发一轮、一轮发几条、旧结果要不要"，
  而这三问在界面上的对答只有真机能给。① **入口把三处接缝串起来了没有**：连打五个字再停下，对象树该只出现**一轮**加载，
  且这一轮覆盖所有已展开的未加载分支。三处接缝各自有判据，但"排版里那一句 `go func` 真的按判据起了一次协程"离线证不到
  （那条协程会拨号，本包在搜索这条路上没有递 driver/dsn 的入口）⇒ 只有真机数得出一轮还是五轮。
  ② **到点能不能把那一轮发出去**（`schemaSearchPending` 那一格唯一的屏幕版对答）：窗口 150ms 与 100ms 轮询不同频，
  实测最晚会多等一个 tick；要拍的是**手感**——从停下打字到树开始动，是不是快到人不再以为"这框没用"。
  若肉眼觉得慢，改的是唤醒那颗 `InvalidateCmd{At:}` 的间隔而不是窗口本身。
  ③ **每搜一次是否净漏一个取消子节点**（`context.WithCancel(lifecycleContext())` 只有 cancel 能解绑，
  那句 `defer cancel()` 只有真起协程才执行）：连着搜三十次看内存曲线，与 §6.20.8 那一批的同一条观察合做。
- **MySQL 值转义按会话分档（§6.20.13，随 `1.18.0+ui` 出产物，2026-09-28）实机四项，四条全要真连接**：
  10 条新闸门（65 个子用例）＋ 7 处变异全在进程内（反算读法＋生产切分器＋脚本化 driver），**一次真库都没连过**；
  本机没有登记任何 MySQL 资产、凭据不由我猜 ⇒ `TestLiveMySQLProcedureRoundTrip` 照旧 Skip。这一族问的都是
  "服务器究竟怎么读那串字节"，离线只有反算兜着。
  ① **默认档服务器上到底读回什么**（这一条能直接推翻 §6.20.13 那张三档后果表）：弹窗里给一个 varchar 形参填
  `C:\new_york`、另一格填 `abc\`，点「执行」——期望前者落库读到的仍是 `C:\new_york`（**不是**"C:＋换行＋ew_york"），
  后者正常写进 `abc\` 而不是报语法错；INOUT 那一格再填一次带反斜杠的值，看回读出来的是不是原样。
  ② **`@@sql_mode` 真机给的那一句长什么样**：代码按"一行一列字符串、逗号分隔、可能大小写混排"读
  （`exec_procedure.go:816-821`），判据用 `Contains` 而不是逐档解析。离线那 9 个模式串把判据本身钉死了，
  **但真机那一句不在那 9 个里**；若某个发行版把 `NO_BACKSLASH_ESCAPES` 写进别的 mode 名或被注释带出，
  `Contains` 会误判 ⇒ 请把真机 `SELECT @@sql_mode` 的原文抄回来。
  ③ **`NO_BACKSLASH_ESCAPES` 从来没有真实样本**，本批是"按驱动同款的分档判据"而非"按现场验过的档位"：
  请把那台实例的 `sql_mode` 加上这一档再跑同一个弹窗——点「执行」那一条**应当仍然对**（口径 1 唯一能验的地方）。
  同时按口径 2／3，**预览／复制／送进页签仍按默认档**，所以要一并看那台特殊档服务器上"送进页签"的脚本
  被切成了几条、行号栏报的行列对不对：**这一条预期是坏的**（离线已实测同一段 body 从 3 条塌成 1 条），
  看到了请把切出来的条数与屏幕行号一起报回来——它决定要不要给切分器补第二套假设（§6.20.13 未闭合 ③，本批按"记欠账"没动）。
  ④ **降级分支在真机上是不是冷路径**：只有 `SELECT @@sql_mode` 失败才走"按默认档继续"，真连接上几乎不会失败 ⇒
  离线那条 fallback 闸门钉的是形状；现场若从没见过 diagnostics 里那句 `mysql.sql_mode_unavailable`，
  说明它在真机不承重（**这是覆盖面说明，不是缺陷**）。
  另有一条**只需眼验、不碰库**：默认档服务器上，预览框里现在会出现 `SET @P_SP_OUT_3 = 'C:\\\\new';` 这种
  **翻倍过的**反斜杠——本批之后那是正确的字面量，但界面上没有任何一句话解释它为什么四个杠。
  若现场读起来刺眼，改法是预览加一行"按会话 `sql_mode` 转义"的说明，属纯文案判据、本批按"不动像素面"没加。
- **参数化查询（§6.20.14，随 `1.18.0+ui` 出产物，2026-09-28）实机五项，四项要真连接**：
  37 道新闸门（81 个一级子用例）＋ 19 颗变异全在进程内（遮罩、四家认法、脚本化 driver、真 `input.Router` 帧），
  **一次真库都没连过**——本轮 `sql_query` 包 top-level 的 6 条 SKIP 恰好就是这四家的 6 颗 `TestLive*` 探针
  （`exec_procedure_live_test.go` 三颗＋`postgres_live_test.go` 两颗＋`mssql_ssl_live_test.go` 一颗），
  本机没有登记任何 MySQL／Oracle 资产、余下两家的凭据不由我猜。这一族问的都是
  "驱动与服务器究竟怎么读这一次带值的下发"，离线只有"我们这边抄下来的驱动假设"兜着。
  ① **Oracle 那一档驱动会重扫原始文本**（go-ora `utils.go:102-116` 的 `:(\w+)`，出处抄在 `query_params.go:30-33`）：
  我们认格子用的是涂白后的串（`colonSlots`，`query_params.go:388`），驱动数格子用的是**原文**，两边假设只在
  "字面量与注释里不含冒号记号"时才一致。请真机跑一条
  `SELECT * FROM mr_index WHERE note = '时间:now' AND dept = :dept`——我们只问一格（`:dept`），
  若驱动把 `:now` 也登记成绑定变量，回来的是 **ORA-01008「并非所有变量都已绑定」**（`command.go:2064-2066`）。
  同一条重扫逻辑请一并覆盖 `--` 行注释与 `/* */` 里的 `:name`。**这一条能直接推翻本批口径里"遮罩与驱动同假设"那一句。**
  顺带看一眼 `:MRN` 与 `:mrn` 同现的脚本：我们认两格、不折大小写（`colonSlots:389` 传的是 `foldCase=false`），
  期望两格各填各的值、服务器两个都收下。
  ② **PG 里只出现 `$2` 而没有 `$1`**：`dollarSlots`（`query_params.go:351-386`）按编号去重再**升序**下发，
  所以一条 `SELECT $2::text` 只问一格——lib/pq 把名字丢掉（`conn_go18.go:18-22`），于是这个问题只剩服务器的：
  真机到底报"找不到绑定变量 1"还是照收。同时要看**屏幕上那一格写着「第 1 条第 2 格」，用户读不读得懂它对应 `$2`**，
  这是纯文案判据，离线闸门只钉编号不动文案。
  ③ **真 MySQL 开了 `NO_BACKSLASH_ESCAPES` 时遮罩会不会漏认格子**（`maskedQueryText:478` 的 `mysqlEscapes`
  按默认档跳反斜杠，`skipQuotedRun:532`）：与 §10.3 第 ⑯ 组第②项同一个前置、可同一次跑。构造
  `SELECT id FROM t WHERE a = 'x\' AND b = ?` 在那台实例上执行——该 mode 下那个引号**没有**被转义，
  我们却按"转义了"来涂白，于是格子会少数一个。期望形状是**响亮的坏**（MySQL 的「argument count mismatch」，
  `packets.go:965-970`）而不是静默错值；请把报回来的参数个数与弹窗格数一起抄回来，它决定要不要给遮罩补第二套假设
  （与第 ⑯ 组第③项对切分器的那个问题是同一族欠账，两套假设各自独立）。
  ④ **取消之后服务端真的没留下东西**：离线那条判据是 `page.sess` 挡"没派发却先占了服务端一条连接"，
  配套的读数是 `Epoch == 0`（§6.20.14 第三层）。这里要同时记一条**夹具自身的实测事实**：起手那两帧
  （认资产、目标库下拉刷候选）自己就拨一次号，不点执行也数得到 1 ⇒ "数端口"在这个套件里不可归因，
  而真机上正确的读法也**不是**"连接数为 0"（页签会话本来就占着一条），而是
  **对照点执行前那一刻的 `SHOW PROCESSLIST`／`pg_stat_activity` 行数**：弹窗里点「取消」，期望行数与点之前一模一样、
  且那条会话上没有残留正在跑的查询。
  ⑤ **只需眼验、不碰库的那一项**：弹窗 620×420（`query_params_view.go:47-48`）、一屏八行（`:45` 的
  `queryParamVisibleRows`）、标签列 168dp 与值档列 96dp（`:42-43`）在真 DPI 与 150%／175%／200% 缩放档下
  装不装得下；行内值档下拉点得中不点得中（`layoutQueryParamRow:303-336` 的三分区在窄档会不会把下拉压成零宽）；
  末行那句隐私说明（`:342`，`MaxLines = 2`）会不会把后半句"不写进设置文件"截掉。
  离屏夹具停在 `len(v.pages)==0`、SQL 工具栏整条不排版，themecheck 那 22 张图里没有这块画面（§6.20.14 里
  "净增 0 图／0 项"的那个理由）⇒ 这一项只有眼验。
- **导出流式写出（§6.20.15，随 `1.19.0+ui` 出产物，2026-09-28）实机两项＋一眼验，都不需要凭据**：
  4 条新闸门与 5 颗变异全在进程内（记录型 writer 数写次数、读回 xlsx 逐格比、拆 zip 看存储形式），
  **一次真库都没连过**；A/B 内存数字是在**进程内探针**里量的（同一夹具两臂），探针跑完即删。
  ① **真机大结果集导出的峰值**：选「不限」行数或 10000 行上限跑一条宽表查询，导出 XLSX 与 XLS（CSV 本来就是流式，
  不用验），对照 `%APPDATA%\DBOpsStudio2026\runtime-mem.log` 里那一刻的读数——**期望导出期不再出现与文件大小同阶的抬升**；
  若仍翻倍，先看是不是撞在**查询读取期**（那一刀是 `applyResult` 双写，仍未授权），而不是导出这一句。
  判据要给数字：导出前后各读一次日志，把两行原始读数抄回来。
  ② **导出的文件在真 Excel／WPS 里打开正常**：XLSX 现在存的是**内联字符串**（旧的是共享字符串表）——对 Excel 应无差别，
  但要确认中文、超长单元格（会被截到 32767 rune）、含 `</td><script>` 这类字符的格子都正常显示；
  XLS 仍是「HTML 表格改名成 .xls」那条老路，Excel 打开时的安全提示与旧版一致。
  ③ **一眼验（不碰库）**：导出到小盘（`os.TempDir()` 所在盘只剩几百 MB）时，excelize 的临时文件会随导出体积长起来——
  失败时状态栏那句「导出失败: …」读不读得懂（本批没改文案）。
- **对象树表下子层（§6.21.11，一期第一切片＝MSSQL 的列／索引／约束，随 `1.19.0+ui` 出产物，2026-09-28）实机四项，都不需要新凭据**：
  13 条新闸门（纯函数＋脚本化驱动＋跨帧点击）与 8 颗变异全在进程内，**一次真库都没连过**——
  「发出去的目录 SQL 与绑定值」被钉住了，但「真库回来的是什么」只有实机能验。
  ① **对着真 MSSQL 逐条看**：列的类型与可空（`nvarchar(50)`／`varchar(MAX)`／`decimal(18,2)` 这些是不是你认得的样子）、
  索引那一行「主键·聚集·(键列清单)」对不对、约束三类（主键／唯一／外键／检查）的说明读不读得懂。
  顺带看**权限不足**的账号上是什么表现：`sys.objects` 取不到 `object_id` 时代码返回 0、界面就不显示那一行——
  判据是「看不出异常」还是「该给一句提示」，要现场读。
  ② **跨 schema 同名表**：同一个库里两张 `orders`（`dbo` 与 `sales`）展开后列清单必须各是各的——
  限定名三段（库／Schema／表）都进了 WHERE，这一条把「没有全库扫」钉死。
  ③ **限定名的读法**：详情弹窗与重命名弹窗现在会印 `[库].[schema].[表].[列]` 四段，看它在 460dp 限宽下会不会撑破、
  列名很长时是不是只换行不截断；右键菜单里「查看详情」排在「复制名称」之后顺不顺手。
  ④ ~~**只剩 Oracle 不该有箭头**~~（**09-28 第三次订正：Oracle 也落地了 ⇒ 这一条作废**）。它当年是"一期只做 MSSQL"那段时间的判据，
     原文先写"PG／MySQL／Oracle 三家"、再改成"MySQL／Oracle"、最后改成"只剩 Oracle"；**四家齐之后没有"不支持的方言"可当对照**，
     这个位置的负对照已经换成**「连接名查不到时不画箭头」**（`TestSchemaTableExpanderIgnoresUnresolvableConnection`，见 §6.21.14）——
     实机就照那条验：把某个资产的连接名改掉，树上那张表应当没有箭头、也不会报错。
- **导出保存框与页脚进度（§6.20.16，2026-09-28 落地，未发版）实机五项，都不需要凭据**：
  8 条新闸门与 7 颗变异全在进程内，**验的是「选中的路径被用在哪儿」与「页脚文本怎么算」**——
  **原生框本身，进程内一条也验不到**（它在另一个进程里跑 `GetSaveFileNameW` 的模态循环），所以这一组只能人验。
  ① **框弹得出来、不冻界面**：点「导出」，保存框出现的同时主窗口**仍能重绘**（这是走辅助进程的全部理由——
     若冻住，说明哪天有人把它挪回 UI 线程了）；框的**初始目录**第一次是 `~/Downloads`（目录不存在时会先建），
     之后是**上一次真正落盘的目录**，关掉程序重开则回到 `~/Downloads`（这条目录**刻意不落设置文件**）。
  ② **预填名**：`query_<unix 秒>[.csv/.xls/.xlsx]`／多结果集时带 `_set2` 后缀；改不改名、存到别的目录都随你；
     选一个**已存在的文件名**应当出现系统的覆盖确认（`OFN_OVERWRITEPROMPT`）。
  ③ **取消**：在框里按取消 ⇒ **一个文件都不该出现**（尤其去看 `~/Downloads` 下有没有偷偷落一份），
     页脚说「已取消导出」，并且**还能立刻再点一次导出**（`exportRunning` 已复位）。
  ④ **页脚那一行读不读得懂**：大结果集导出时应当从「请选择保存位置…」走到「正在导出… N%（已写/总行）」
     再走到「已导出（结果集 x/y）: 路径」；百分比要**单调不减**、最后一位是 100%。本条是本批唯一"手感"型判据：
     若发现进度涨得比磁盘写满快（数字跳两下就到顶），或长时间停在某个数上不动，请带截图与当时的行数上限回来。
  ⑤ **长路径与中文名**（这一格是 Win32 老账）：保存到**中文目录 / 带空格的目录 / 260 字符附近的长路径**，
     确认落点正确、页脚印出来的路径与你在框里选的一致；`\\服务器\共享` 这类 UNC 路径也顺手试一次
     （写失败时页脚应报「导出失败: …」而不是静默）。
- **导出写出阶段可取消（§6.20.20＋§6.20.21，2026-09-29 两批落地，均未发版，第 ㊵ 组）实机七项，都不需要凭据**：
  14 条闸门与 18 颗变异全在进程内——§6.20.20 那 9 条钉的是"同目录临时件＋成功才改名／三格式各三档检查点／
  回执分类四格／那颗按钮只在上屏时存在／真 `input.Router` 点停止"，
  §6.20.21 那 5 条钉的是"落盘每一笔都先问 ctx／Sync 之前的尾检查／真 XLSX 的 zip 段中途掐／三家接线都走 sink／
  只读目标在动手之前就失败"。**它们钉的是"掐了之后还落不落盘"，验不出"屏幕上那颗停止键长什么样、点不点得到"**——
  原生保存框仍在另一个进程里跑模态循环，进程内一条也够不着它。
  ① **那颗 IconStop 的真实宽度与窄窗挤压**：导出在飞（已离开保存框）时结果条上的「导出」**整颗换成**「取消导出」（口径 ①，
     不是并排长出第二颗）。窄窗口下它与右边的进度文本、收起/展开那颗排不排得开、会不会把「正在导出…」挤成省略号，
     以及 150%／175%／200% 三档缩放下的排版——只能实机看。
  ② **「正在写入磁盘…」读不读得懂，而且现在掐得住吗**（口径 ④ ＋ §6.20.21）：行全写完、文件还没落地那一小段，
     页脚从百分比换成这一句而不是停在 100%。把行数上限拉到最大再导 XLSX，这一档可能停好几秒——
     **若现场把它当成"卡死了"，就不是文案问题**，要回来补一条"仍在写入"的心跳。
     同一档现在按「取消导出」应当**真停得住**：页脚转「已取消导出」，目标目录里连 `.dbops-export-*.tmp` 都不该有。
     §6.20.20 落地时这一段是停不住的——点了要等整份写完才回执，而回执是「已导出」（那一句当时是实话）。
  ③ **掐了真的什么都不落**：写到一半点「取消导出」⇒ 目标目录里连 `.dbops-export-*.tmp` 都不该有（去文件夹里刷新看一眼），
     页脚「已取消导出」，并且**立刻还能再点一次导出**（`exportRunning` 已复位）。
  ④ **覆盖已有文件时取消 ⇒ 旧内容还在**（口径 ② 的全部理由）：先导一份到 `a.csv`，再导第二次、在保存框里选中**同一个文件名**、
     写入阶段点取消 ⇒ `a.csv` 必须还是**第一份**（不是 0 字节、不是半份）。闸门钉的是 helper 那句"成功才改名"，
     真机要的是磁盘上那一份没被动过。
  ⑤ **等保存框时再点一次「导出」**：应当读到一句「上一次导出还在等保存框」而不是毫无反应，也不该同时长出第二个框
     （框阶段的取消仍只有操作系统窗自己的 Cancel，本批不杀辅助进程）。
  ⑥ **目标文件被别的程序占着**（用 Excel 开着同一个 `.xlsx` 再导）：这条的**期望随 §6.20.20/21 改过一轮**——
     现在应当在**动手之前**就失败（早探 `probeExportTarget`；G14 钉的是"闭包一次都没被调、连临时件都没建出来"），
     而不是整份写完才在改名那一步撞锁。真机要判两件事：
     ① 早探到底探不探得到（Excel 请求的共享位与 Go 打开时用的共享位撞不撞，进程内证不了——G14 用的是 Windows
     read-only 属性那一档，不是 Excel）；② 真探不到的那种占用下，改名那一步的错要如实报出来（页脚给系统原文），
     且目录里既没有半份也没有 `.dbops-export-*.tmp`。那串原文只有真机能给。
  ⑦ **取消之后紧接着再导一次同一个名字**（§6.20.21 的收尾判据）：导一份大 XLSX、在「正在写入磁盘…」中途取消，
     然后**立刻**再导一次同名 ⇒ 第二次应当正常成功。若第二次报"文件正被使用／拒绝访问"，就是取消路径留了没收干净的东西
     （句柄或临时件），要带页脚原文与当时的目录列表回来。
- **两个跟踪页的导出改道共用 helper（§6.22.7，2026-09-29 落地，未发版，第 ㊶ 组）实机三项，都不需要凭据**：
  进程内 4 条新闸门（每家两条：行为＋接线）钉的是"失败那一路碰不到目标位"与"这一页确实经由 helper 落盘"；
  **这两页正常路径没变坏、以及占用下旧文件动不动，只有真机判得了**。先说明口径：这两页的导出**仍然没有进度、
  也没有取消按钮**（`export` 是同步的，本批只给了 ctx 这根接缝给闸家用），不是漏做，见 §6.22.7 未闭合 ②。
  ① **正常导出还是正常**：SQL 跟踪页与 Oracle 跟踪页各攒几条事件，把导出菜单里 **JSON／CSV／TRC 三档各点一次**
    ⇒ 状态栏报「已导出: …」，去应用数据目录（`%APPDATA%\DBOpsStudio2026`）刷新看一眼：那一份在、打得开、
    行数与屏幕上过滤后的条数对得上。这两页的改动前行为就是这样的，本批要的是"别变坏"。
  ② **目录里不留临时件**：每导一次之后同一目录里不该出现 `.dbops-export-*.tmp`（成功那一路靠改名把它带走）。
    躺着残骸就说明失败/取消那一段没收拾干净——进程内 P1 钉得住，真机上再看一眼有没有别的形状。
  ③ **写不进去时旧的那一份还在不在**（本批唯一"看得见"的行为差别）：把应用数据目录里已有的 `trace-*.json`
    用别的程序开着、或整目录设成只读，再触发一次导出 ⇒ 期望状态栏如实报「导出失败: 〈系统原文〉」，
    **而原来那一份内容一字未动**；改动前这里是就地 `os.Create`——先被清成 0 字节再失败，读到的是一份空文件。
    顺带看目录里既没有半份也没有 `.dbops-export-*.tmp`。占用那一路的报错原文只有真机能给，带回来即可。
- **高亮关键字按引擎取词（§6.20.17，2026-09-28 落地，未发版）实机三项，都不需要凭据**：
  5 条闸门与 5 颗变异全在进程内，验的是「交给样式的区间对不对」；**屏幕上的颜色与切页手感只有眼睛能判**。
  ① **同一段脚本在两个引擎的页签上颜色不同**：把 `select top 10 * from t limit 1` 分别放进 MSSQL 与 MySQL 两个页签——
     `TOP` 只在 MSSQL 页上是关键字色、`LIMIT` 只在 MySQL 页上是关键字色（不是关键字的那一页上应当是普通字色）；
     `SELECT`／`FROM` 两边都亮。看一眼这个差别在深底色上读不读得出来（差一档就等于"没生效"）。
  ② **切页立刻跟着变**：两个页签**文本一字不差**、引擎不同，来回切两次——颜色必须每次都跟着引擎走
     （这正是"缓存键带上方言"那一格修的东西，肉眼形态就是"切了页颜色不变"）；顺便确认编辑器不闪、不卡。
  ③ **没选资产的那一档**：新建一个不绑资产的页签（或把资产下拉置空），`TOP` 与 `LIMIT` 都应当亮
     ——并集档是刻意的（不知道是哪家的脚本宁可涂宽）；若现场觉得"没选资产时不该这么多颜色"，
     要改的是"并集 vs 空表"这一档，不是词表。
- **PostgreSQL 过程弹窗（§6.20.18 = #9，2026-09-28 落地，未发版）实机四项**（**要一条真 PG 连接**；
  探针 `TestLivePostgresProcedureRoundTrip` 已写好，跑法 `DBOPS_LIVE=postgresql go test ./internal/modules/sql_query -run TestLive -count=1 -v`，
  按凭据规矩默认跳过）：10 条闸门（9 条进程内＋1 条探针）与 9 颗变异全在进程内，**一次真库都没连过**——
  目录 SQL 与生成的 `CALL` 被脚本化驱动钉住了，但"真 PG 回来的是什么"只有实机验。
  ① **服务器版本先看一眼**：`SELECT current_setting('server_version_num')` —— **过程带 OUT 形参是 PG 14 才允许的**，
     低于 14 的服务器上带 OUT 的那个探针建不出来（探针里按版本跳过并留日志，**它不计入"已验"**）。
  ② **带 OUT/INOUT 的过程**：`CALL` 交回的那一行里，OUT 与 INOUT 应当按**声明顺序**出现在「输出参数」表里
     （`p_cnt`／`p_tag`／`p_note`），主结果区应当是空的——**这一条正是本批最要看的形状**：若看到 OUT 值跑进了主结果表，
     说明有人把 `readProcedureBatch` 的启发式套到了 PG 上（那对 PG 是错的）。
  ③ **值怎么进去**：`p_name` 传 `O'Neil 中文` 这类带单引号与中文的值，回读要逐字相同——PG 走的是**绑定**（`$n::text`），
     语句文本一个字不该被改；顺手确认「复制脚本」出来的那一份把值写成了字面量、贴到 psql 里能跑（两条路形状一致、只有值的形式不同）。
  ④ **目录读法与重载**：树上展开过程节点时，参数表应当自动列出形参名/类型/方向（`proargmodes` 的 `i/o/b`）；
     若现场有**同名重载**，从树上点到具体那一个再执行（没有 oid 的节点会按名字定位，命中多个会**报错**而不是替你挑一个——
     看一眼这句报错读不读得懂；VARIADIC 形参按 IN 处理，同批看一眼界面上填数组字面量顺不顺手）。
- **查询历史（§6.20.19 = #10，2026-09-28 落地，未发版）实机四项，都不需要凭据**：
  10 条闸门（含一条端到端走 `startQueryRun` 的接线闸门）与 8 颗变异全在进程内，用的是 t.TempDir 里的真 SQLite；
  屏幕上那一份与"两个实例同时写"只有实机能验。
  ① **观感**：执行几条查询后点工具栏第 6 颗（时钟图标），弹窗里六列读不读得清（时间／连接／状态／行数／耗时／语句预览）；
     失败的那一行状态格应当是**红**的；长语句被截成一行带省略号，读得出是哪一条。
  ② **点一行开新页签**：点历史里的一条 → 新页签带那段脚本、连接跟着历史走，**当前页签的文本一个字不动**
     （这条是刻意的：不覆盖用户正在写的东西）；再点 Esc 关弹窗。
  ③ **两段式清空**：点「清空历史」第一下只把按钮改成「再点一次确认清空」并把提示写在状态栏，第二下才真删——
     顺手确认删完之后 `%APPDATA%\DBOpsStudio2026\history.db` 里确实空了（可以用任意 SQLite 工具看，本程序不留锁）。
  ④ **两份产物同时写**（第〇节那条红线的现场版）：x64 与 x86 两份一起开、各自在查询页签里连着跑几条，
     看两边是否都记上了（DSN 里带了 5 秒忙等；若出现「history write failed」的诊断或弹窗顶上那行提示，
     把当时的操作顺序记下来——那是本批唯一没法在进程内验的部分）。
- **对象树 PG 类型徽标（§6.21.19，2026-09-28 落地，未发版）实机一项，不需要新凭据**：
  2 条新闸门＋1 条既有闸门扩族、6 颗变异全在进程内（脚本化 driver 记 SQL 与选择列），
  **一次真库都没连过**：目录回的是 `relkind` 字母，真库上回来什么只有眼睛能看。
  ① 连一个**真有物化视图或分区表**的 PG 库（`SELECT relkind, count(*) FROM pg_class
  WHERE relnamespace = 'public'::regnamespace GROUP BY 1` 先看一眼有没有），展开「视图」分类：
  物化视图那一行右端应当写「物化视图」、分区表写「分区表」（普通表与视图右端**什么都不写**）；
  顺手看那一格在浅/深两板与 150%/175% 缩放下读不读得清、长表名时会不会把徽标挤掉。
  ② **展开那张物化视图之后徽标还在不在**（这正是 `Badge` 与 `Desc` 分开的理由：
  展开成功会把「在线」写回 Desc，若共用一个字段，徽标会在点开它的那一刻消失）。
  ③ 找不到 MV/分区表时：临时建一张 `CREATE MATERIALIZED VIEW zz_probe_mv AS SELECT 1 AS n;`
  与一张 `CREATE TABLE zz_probe_part (id int) PARTITION BY RANGE (id);` 看完再删（PG 10+ 才有分区语法）。
- **服务端版本探测与能力表（§6.21.21，2026-09-28 落地，未发版）实机四项，要真服务器**：
  5 条新闸门＋7 颗变异全在进程内（脚本化驱动喂版本串），**四家的探测语句一次真机都没跑过**。
  ① **逐家看一眼状态里的数字**：展开任一台服务器后看诊断日志那一行
     `server.version connection=… type=… major=…`（RuntimeLogPath 那个文件），数字应当等于该实例的大版本。
     顺带确认**只探一次**（第二次展开不再出现那一行）。
  ② **Oracle 的权限档**（这一格最要紧）：用**只有 SELECT_CATALOG_ROLE 之类受限授权**的账号登录，
     看候补有没有走到第二条（日志里 major 不为 0 就说明走通了 `product_component_version`；
     若两条都失败，major=0 也**不算缺陷**——那一档按"未知"处理，界面上不会少任何东西）。
  ③ **MySQL/MariaDB 的版本串**：MySQL 8 与 MariaDB 10.11（若现场有）各连一次，确认 major 分别是 8 与 10
     （MariaDB 那条串带 `5.5.5-` 兼容前缀时最容易读错，这正是本批专门处理的一格）。
  ④ **PG 10/11 的例程分类**（若现场还有老 PG）：PG 11+ 上「函数／存储过程」两档照旧；
     PG 10 上「存储过程」应当是**空档**（不是报错、不是转圈），函数照常列出来。
     **这一条同时是"低版本 SQL 变体"的实机判据**——桌面只装了 PG 15 的话，这一格记「未验」。
- **对象树「加载更多…」（§6.21.22，2026-09-28 落地，未发版）实机四项，前两项要一条能连上的库**：
  8 条新闸门＋4 颗变异全在进程内（脚本化驱动记 SQL 与绑定值），**四家的分页片段一次真机都没跑过**——
  `OFFSET … FETCH NEXT` 在 MSSQL 2012／Oracle 12c 上的语法边界、以及真库里"多取一行"回来的形状，只有实机认。
  ① **找一个表多到需要翻页的库**（表数 > 200；没有就拿 `sys.tables` 或建一张几千行的生成表来数）：
     展开「表」分类 ⇒ 行数应当停在 200 左右、末尾多一行「加载更多…」（右端写「已加载 200 条」）；
     点它 ⇒ 行**追加**在下面（不是刷新、不是重排），已展开的那几个 schema 不塌。
  ② **翻到头**：一直点到不再出现「加载更多…」为止，数一数总条数是否等于库里真实对象数
     （`SELECT count(*) FROM …`）。**这一条是本批最该盯的**——三种缺陷（旧行不消失／点击死路／永远只有第一页）
     中有两种的症状就是"只看到第一页"。**顺手确认点那一行时对象树右上角的转圈出现过**
     （追加也走那条加载指示，只是那一层本来已加载完）。
  ③ **低版本退化**（若现场有 MSSQL 2008/2008R2 或 Oracle 11g）：展开「表」分类应当**一次全取**
     （没有「加载更多…」那一行），且**不是**报错；若配置了一台这样的服务器，把当时的行数与耗时记下来。
  ④ **PG／MySQL 各看一眼**：PG 的 `LIMIT … OFFSET …` 与 MySQL 的 `LIMIT ?, ?` 都只在 SQL 里，
     界面上只该看到"翻页正常"；**PG 上顺手验跨库**：同一个库名下的表在两份连接（不同 database）里各翻一次，
     第二页不能串到另一个库去（PG 的目录是按连接库读的，offest 也必须落在同一个 `nspname` 里）。
- **对象树服务端名字搜索（§6.21.23，2026-09-28 落地，未发版）实机四项，都要真服务器**：
  9 条新闸门＋6 颗变异全在进程内（脚本化驱动记 SQL 与绑定值），**四家的 `LOWER()/ILIKE + ESCAPE '!'` 组合一次真库都没跑过**——
  大小写语义、`ESCAPE` 的语法、`information_schema` 上的 `LOWER()` 表现，都只有实机认。
  ① **大小写**（这一件最该盯）：在一台**区分大小写 collation** 的 MSSQL 库（或 MySQL 的 `_bin` 库）上搜一个全小写的词，
     期望仍能搜到 `Orders` 这类混合大小写的对象——这就是 `LOWER()` 那一层要抵住的东西；若搜不到，说明那台服务器把 `LOWER()` 也照 collation 折叠了。
  ② **通配符按字面量**：库里真有一张 `ICD10_CODE` 与一张 `ICD10XCODE` 时搜 `ICD10_CODE`——只该出前者；
     再搜 `50%` 这类含 `%` 的片段，也不该把 `%` 当通配符。
  ③ **上限那句文案**：找一个命中超过 500 条的词，确认状态栏出现「搜索命中超过 500 条，只显示前 500 条，请缩小范围」，
     且树上**只挂前 500 条**；换一个窄词再搜，上一轮那批命中应当**整批消失**（这是 `dropSearchFilledBranches` 的现场判据）。
  ④ **清空搜索框之后**：把搜索清空，之前被搜索填过的分类**必须退回未加载**（再展开时是全量那一份，而不是残留的命中子集）；
     顺手确认四条方言各一条：MSSQL／Oracle／MySQL／PG 各搜一次，看结果对不对（PG 那一条顺带验 `ILIKE` 的中文大小写无影响）。

- **对象树搜索范围选择器（§6.21.25，2026-09-28 落地，未发版）实机四项，都不需要凭据（第 ④ 项建议在 PG 上做）**：
  9 条新闸门（纯函数 3／收集与下探 2／端到端 1／界面状态 2／连接缓存 1）＋2 条既有扩＋6 颗变异全在进程内，
  **选择器在屏幕上长什么样、三档各自命中什么，进程内一条都验不到**（对象树面板不在离屏夹具里）。
  ① **三档各自的命中范围**：在树上点一个库（`activeScope` 有了值 ⇒ 三档都出来），分别用「当前 Schema」「当前库」「连接内全部库」搜同一个词：
     第二档**不该出别的库的对象**，第一档**不该出别的 Schema 的**；切回第三档应当能搜到本连接的其他库。
  ② **窄面板与缩放**：把对象树面板拖到最窄（160dp 上下），确认选择器收成紧凑文案（「Schema」「库」「全部库」）、输入框仍在同一行、
     两档都不重叠不截字；再在 150%/175%/200% 缩放下各看一眼（这一条只能眼睛判）。
  ③ **清空与退树**：搜一次（默认档）之后清空搜索框——之前被搜索顺手摊开的库/Schema 与只装命中行的分类**都要收回未加载**
     （树上不该留一堆摊开的节点，也不该留"展开着但没孩子"的分类）；再**手动点开**其中一个库，再清一次搜索，这一个**不该**被收回（用户碰过的算他的）。
  ④ **PG 上"连接内全部库"一轮的观感**（若现场有多个库的 PG）：默认档搜一次，看是否明显慢于一秒；仍然慢就把当时库数与扇出记回来
     （第七节的"一轮连接缓存"是这一档的降压措施，日志里有 `db.search_dial_open` 与 `db.search_dial_close` 两行可对账）。
- **对象树二期 B 档第一批：触发器＋序列（§6.21.26，2026-09-28 落地，未发版）实机四项，都要真库**：
  8 条新闸门＋5 颗变异全在进程内（脚本化驱动记 SQL 与绑定值），**一次真库都没连过**——
  目录里到底回来什么、行右端和说明列读不读得惯，只有实机认。
  ① **逐家看一眼**：MSSQL 展开「触发器」（`sys.triggers` 里 `parent_class=1` 的那些；**DDL 触发器刻意不列**，对照 `SELECT name, parent_class FROM sys.triggers` 确认没漏表触发器）与「序列」
     （`sys.sequences` 的名字）；Oracle 展开「触发器」——**非表触发器那一行右端应当写「非表」**（`TABLE_NAME` 为空的那批）、「序列」的属主列若写错会直接 ORA-00904（这条是本批最容易翻车的列名）；
     MySQL 展开「触发器」看「何时·事件·表」三段拼得对不对，并确认**树上根本没有「序列」这一档**；PG 展开「触发器」（`NOT tgisinternal`：外键触发器不该出现）与「序列」（`relkind='S'`）。
  ② **分流对不对**（本批的核心口径）：建一个 DDL 触发器（MSSQL `CREATE TRIGGER ... ON DATABASE`）确认它**不出现**在任何 Schema 的「触发器」里；Oracle 建一个模式级触发器确认它出现且带「非表」。
  ③ **说明列长度**：PG 触发的 `pg_get_triggerdef` 原文整段在行右端（可能很长）——在窄面板与 150%/175% 下会不会把行撑乱、省略号截在哪一头。
  ④ **两个设置联动**：把「对象树每次加载」选成 200 条后刷新，这两档新目录也应受它管（与表/视图一致）；搜索框里打触发器名/序列名应当能搜到它们（服务端名字搜索对这两档同样生效）。
- **对象树二期 B 档第二批：分区（§6.21.27，2026-09-28 落地，未发版）实机四项，都要真库**：
  10 条新闸门（纯函数 3／驱动 6／能力表短路 1）＋8 颗变异全在进程内（脚本化驱动记 SQL 与绑定值），
  **一次真库都没连过**——目录里回来什么、边界值读不读得对，只有实机认。
  ① **逐家看一眼**（本批最容易读反的一格是 MSSQL 的边界方向）：MSSQL 展开一张分区表的「分区」——每行写「第 N 区」＋「边界 X（区间起点/终点）」，
     拿 `SELECT * FROM sys.partition_range_values` 与 `sys.partition_functions` 对一眼方向（`boundary_value_on_right` 决定起点还是终点，读反了会有一半的库看着"对"）；
     **普通表（没有分区）应当是空目录而不是报错**；一张带多个非聚集索引的分区表应当只出**分区数**那么多行（`index_id IN (0,1)` 那一条滤掉了每个索引自己那份分区行）。
  ② **Oracle 的 HIGH_VALUE 翻译**：`TO_DATE(...)` 那档应显示成日期原文（去掉 TO_DATE 外壳与前导空格）、没上界那一区显示 `MAXVALUE`、
     **翻不动的形态（`'X'`、别的内部写法）应当原样显示**——看到"像 SQL 源码"的那一行就是本批点的"不猜"口径，别当 bug。
  ③ **PG 的两档**：10+ 的分区表展开「分区」应当出**子表**（按表节点画，能继续展开看它自己的列/索引/约束/分区——二级分区就靠这层递归）；
     若现场有 PG 9.x，同一档应当**空目录**（能力表拦在发查询之前）；另看一眼子表行的徽标（分区表那一档应带「分区表」）。
  ④ **说明列长度与两条口径边界**：MySQL 的「方式 · 边界」与 PG 的行右端在窄面板与 150%/175% 下会不会挤掉名字；
     另要认准两件**不是缺陷**的事——分区这一档与列／索引／约束**同档**：表下子层一次全列、**不受**「对象树每次加载」管
     （那个档位只管六个顶层分类，`isSchemaCategoryNode` 的名单里没有表下四档），搜索框也**搜不到**分区名
     （搜索不下钻到表下子层，§6.21.11 的口径一字未改）。现场若想改（表下也分页／也搜）要另立项。
- **对象树二期收尾③：单节点刷新＋补全目录闲置淘汰（§6.21.28，2026-09-28 落地，未发版）实机三项，都不需要凭据**：
  7 条新闸门（纯函数 1／白盒 3／端到端接线 1／跨帧点击 1／在用保护 1）＋10 颗变异全在进程内，
  **菜单的手感与刷新后的现象只有眼睛能判**。
  ① **右键文件夹**：右键「表」这个分类文件夹（以及连接／库／Schema 那几层）应当弹出一项「刷新这一层」——**这一笔之前
     右键文件夹什么都不发生**（两处"文件夹没有菜单"的硬编码前提刚作废）；表节点的菜单现在是「复制名称／查看详情／刷新这一层／重命名／导出表结构」，
     首项仍是「复制名称」。② **点下去的现象**：展开一个分类，然后在库里新加一张表 → 右键那个分类点「刷新这一层」⇒
     这一行转圈、回来时**只**这一层换新（新表出现；别的分类与它们展开的状态没被动过）；在表节点上点一次 ⇒ 它下面四个子文件夹重建
     （原先展开的子层会收起，这是口径不是缺陷）。③ **长会话的闲置淘汰**：逛过几个库之后放着十分钟以上不操作，再回来操作当前页签时
     补全候选**不该**变少（页签指着的目录受保护），而内存报告里补全那几栏（实体／字段／文本）应当比"从不清"的旧行为小；
     若当前页签的补全候选突然空了，就是保护判据没生效，把当时的操作顺序记回来。
- **对象树二期收官④：树上「打不开」那一行说清是哪一种（§6.21.29，2026-09-28 落地，未发版）实机四项，都要真服务器（第 ③ 项另需一条真库）**：
  5 条新闸门（四家码表／文案表／网络与超时兜底／脚本化失败驱动端到端／**真拨号失败**端到端）＋10 颗变异全在进程内，
  **码表对不对只有真服务器能判**（离线那 22 个用例是拿驱动本体的错误类型构造的，形状核过、语义没验过）。
  ① **逐家验一档**：拿一个**权限受限**的账号展开一个它看不见的库/Schema——MSSQL 应当写「权限不足」（229）、PG「权限不足」（42501）、
     MySQL「权限不足」（1142/1044）、Oracle「权限不足」（ORA-01031）；再用一个**不存在的库名/对象**试一次 ⇒「对象不存在」。
  ② **Oracle 那一句两可**（本批唯一一处刻意含糊）：「对象不存在或权限不足」在屏幕上读不读得懂——现场若觉得像废话，
     改法是把 ORA-00942 的原文（或"请检查表名与授权"）一起写进**详情弹窗**，树行那一格保持短句。
  ③ **连不上那一档**：把资产端口改成一个没人听的（或拔网线）⇒ 应当写「连接不可用」而不是「打开失败」，并且**大约 4 秒**才落定
     （go-mssqldb 对被拒的拨号自带退避重试，实测 4.1 秒）；顺带确认登录失败（MSSQL 18456 / MySQL 1045）也落在这一档——
     若现场觉得"密码错"该有单独一句，那是一次分类扩档（加第五档），不是缺陷。
  ④ **认不出的仍写「打开失败」**（本批的诚实兜底）：随便造一个不带错误码的失败（例如把库名写成空、或撞上一个与本功能无关的驱动错），
     确认它**没有**被猜成上面任何一档。
- **对象树遗留只读面第一刀：触发器「查看源码」（§6.21.30，2026-09-28 落地，未发版）实机三项，都要真库**：
  8 条新闸门（纯函数三张表／动作层四家分派＋未知方言负对照／菜单两张表／真 `input.Router` 点第三项）＋8 颗变异全在进程内，
  **它们钉的是"发哪句、取哪一列"，验不出真服务器上那句话返不返得出正文**。
  ① **逐家读一次真触发器**：MSSQL 要看 `OBJECT_DEFINITION` 交回的是**定义原文还是 NULL**——加密对象（`WITH ENCRYPTION`）与只有
     ` REFERENCES` 权限的账号都会让它返回 NULL，界面此时是"空页签＋已加载"还是给一句话，只有真机判得了（若判不可接受，
     改法是 NULL 单独一档文案，而不是退回对象名）；MySQL 要看 `SHOW CREATE TRIGGER` 的正文确实取自 **`SQL Statement`** 那一列而不是
     `sql_mode` 那一列（闸门用的是夹具，真机的列序若与夹具不同就只有这里能发现）；PG 要看按 `oid` 问出来的那句与行右端 `Desc`
     **同源**（不同源说明树上那一列与弹窗读的不是一回事）；Oracle 要专门点一个**非表触发器**（模式级／包体级，树上带「非表」徽标那种），
     确认 `DBMS_METADATA.GET_DDL('TRIGGER', …, …)` 不会 ORA-31608。
  ② **原文读不读得动**：多语句触发器体（MSSQL 的 `BEGIN…END` 一整批、MySQL 的 `BEGIN … END` 带分隔符）在详情弹窗里换行、
     横向滚动、超长是否截断——这一格复用视图／例程那个只读弹窗，本批没动它的排版，所以这是"跟着一起验"而不是"新面"。
  ③ **权限受限账号点「查看源码」**：应当读到一句失败提示而不是空页签。**这一批没给源码读取做错误分类**（§6.21.29 那四档只管树上的
     目录加载），所以看到的仍是通用的「读取源码失败」＋驱动原文——若现场要求这里也分「权限不足／对象不存在」，那是把分类器接到动作层，
     一次独立的小改。
- **对象树遗留只读面第二刀：序列「查看源码」（§6.21.31，2026-09-28 落地，未发版）实机四项，都要真库**：
  8 条新闸门（拼装器八档表／MSSQL 目录查询的 CAST／动作层四家分派＋MySQL 零发数／能力表两条／`serverInfoOnConn` 两条／菜单两张表＋真 `input.Router` 点第三项）＋12 颗变异全在进程内，
  **它们钉的是"拼出来的那句长什么样、发不发"，验不出"那句在真库里建不建得出同一个序列"——而那才是这一刀的交付标准**。
  ① **三家各读一个真序列，与服务器自己的脚本比对**：MSSQL 对 SSMS 的「编写序列脚本为 → CREATE SEQUENCE」、PG 对 `\d sales.order_seq`（或
     `pg_dump -t`）、Oracle 对 `DBMS_METADATA.GET_DDL('SEQUENCE', …)`。写法允许不同（子句次序、`AS integer` 与 `AS int`），**语义必须相同**——
     最硬的判据是把交回的那句拿到测试库里重跑，新序列的起始值／增量／上下界／缓存／循环与原序列一致。
     MSSQL 那一格还要特别确认 `sql_variant` 那五列在真驱动下 `CAST(… AS bigint)` 读得出来（闸门用的是脚本驱动的 `int64`，真驱动给别的包装只有这里能发现）。
  ② **「不缓存」那一档**：真库里建一个 `WITH NO CACHE` 的序列点「查看源码」，应当出 `NO CACHE`，**不是** `CACHE 0`、也不是整条省略
     （这三态在闸门里是分开钉的，真机上只有这一格能确认 `is_cached`／`cache_value` 的读法对）；再建一个 `CYCLE` ＋负增量的，看 `INCREMENT BY` 是负数、末尾是 `CYCLE`。
  ③ **PG 10 以下点这一项**（现场若还有 9.x）：应当报「PostgreSQL 10 以下没有 `pg_sequence` 目录，读不出序列定义」，且服务端日志里**不出现那条 `pg_sequence` 查询**
     （第一次点会有一次版本探测，那是另一条）。**9.x 没有样本就跳过这一格并回明"未验"**——能力表那条分支目前只有夹具证据。
  ④ **两家不该点到的**：MySQL 的树上**压根不该有「序列」这一层**（§6.21.26 定的），若现场看得到，说明目录那一层回归了；Oracle 点一个**别的 Owner 名下、当前账号没权限**的序列，
     应当读到一句失败提示而不是空页签（与 §6.21.30 第 ③ 项同一格：这一批仍没给源码读取做错误分类）。
- **设置项「对象树每次加载」（§6.25，2026-09-28 落地，未发版）实机三项，都不需要凭据**：
  9 条新闸门（config 1／settings 4／sql_query 4，另 4 条既有闸门扩改）＋6 颗变异全在进程内，
  **设置页那一行与改档后的树行为只有眼睛能判**（「数据库与查询」组不在离屏夹具里）。
  ① **设置页那一行**：进设置中心 →「数据库与查询」，在「默认行数上限」下面应当多出「对象树每次加载 (Object Browser Page)」；
     默认档是**全部**，下拉里五档（全部／200 条／500 条／1000 条／5000 条）读得清、150%/175%/200% 下不被裁。
  ② **默认「全部」的行为**：不碰设置，展开一个几百张表的库——**不该**出现「加载更多…」那一行，一次列完（这正是要的结果）；
     若库里几千张表、展开明显变卡，把当时表数与耗时记回来（那时就该选小档）。
  ③ **改档的即时效果**（这一格最要紧）：先在默认档展开一个分类（一次列完），改成「200 条」→ 点树上的刷新（那颗环形箭头），
     该分类应当只出 200 行、末尾多一行「加载更多…」、右端写「已加载 200 条」；再改成「全部」→ 树上那些「只装了一页」的分类
     **应当退回未加载**（箭头收起、再点开是一次列完），而之前完整加载过的分类原样不动。
- **PostgreSQL 重命名与建表脚本（§6.21.20，2026-09-28 落地，未发版）实机六项，要一条真 PG 连接**：
  7 条新闸门（重命名 2／建表脚本 5）＋13 颗变异全在进程内（脚本化驱动记四条目录查询的形状），
  **一次真库都没连过**——目录回什么、贴回去跑不跑得起来，只有实机认。
  ① **重命名四类各来一次**：表、视图、**物化视图**（`CREATE MATERIALIZED VIEW zz_probe_mv AS SELECT 1 AS n;`
     建一个）、函数（**故意造两个同名重载**：`CREATE FUNCTION zz_probe_f(int)` 与 `zz_probe_f(text)`，
     从树上点具体那一个再改名，确认改的是那一个、另一个原样还在）。
  ② **名字大小写**：改成 `ZzMixed` 这种带大写的名字——我们的语句是加引号发的，服务器上应当存成
     `ZzMixed` 而不是折成小写（树上的标签也要跟着显示成 `ZzMixed`）。
  ③ **建表脚本逐字贴回去**：挑一张有主键＋外键＋检查约束＋自增 id＋非约束索引＋列注释＋表注释的普通表，
     导出后**换一个 schema 建一次**（`CREATE SCHEMA zz_probe_clone; SET search_path = zz_probe_clone;` 再贴），
     报错就是这一批要修的东西；建完比一比列/约束/索引/注释。
  ④ **约束索引不重复**：上面那份脚本里 `CREATE INDEX` 的行数应当**不含**主键/唯一约束自己那个
     （数一数：`\d` 出来的索引数 − 约束数 = 脚本里的 CREATE INDEX 数）。
  ⑤ **自增那两档**：`serial` 表导出来要写 `serial`（不是 `DEFAULT nextval(...)`）；identity 列表
     （`GENERATED BY DEFAULT AS IDENTITY`）要写 `GENERATED … AS IDENTITY`；**手写的** `nextval('自定义序列')`
     必须原样写默认值、不许被套成 `serial`。
  ⑥ **分区表与继承表**（PG 的 `relkind='p'`）：导出主表会**只有分区键那一列**、子分区不在脚本里——
     这是本批的已知边界（§6.21.15 B 档"分区"那一笔才做子层），确认这个边界在界面上说不说得清。
- **对象树表下子层（§6.21.12，一期第二切片＝PostgreSQL，随 `1.19.0+ui` 出产物，2026-09-28）实机四项，不需要新凭据**：
  7 条新闸门（PG 纯函数 2＋驱动 3＋接线 1，跨帧拆两族）与 6 颗变异全在进程内，**一次真库都没连过**；
  目录 SQL 与节点形状被驱动闸门钉住了，但「真 PG 回来的是什么」只有实机验。
  ① **逐条看服务端回来的原文**：列的类型串是 `format_type()` 的原文（`character varying(50)`／`numeric(18,2)`／
  `timestamp without time zone` 这些读不读得惯）、默认值整段拼进了说明列（`nextval('users_id_seq'::regclass)` 长不长）、
  索引键列的顺序对不对（`unnest(indkey) WITH ORDINALITY`）、约束那一行的 `pg_get_constraintdef` 原文读不读得懂。
  ② **跨库／跨 schema 同名表**（这一项**只能在真库上验**）：PG 的目录是**按当前连接库**读的（树里每个库一份连接）——
  同一个 `public.users` 在两个库里要各是各的列；这正是"PG 没有 `USE`、用错库不报错只读错对象"那条老账的现场版。
  ③ **权限受限的账号**：`pg_attribute` 读不到时列表是空的（不是报错），判据是"看不出异常"还是"该给一句提示"。
  ④ **大小写**：PG 建表时没加引号的标识符会折成小写、加了引号才保留大写——树上显示与限定名对不对得上。
- **对象树表下子层（§6.21.13，一期第三切片＝MySQL，随 `1.19.0+ui` 出产物，2026-09-28）实机四项，不需要新凭据**：
  6 条新闸门（纯函数 2＋驱动 3＋接线 1）与 6 颗变异全在进程内，**一次真库都没连过**。
  ① **逐条看**：`COLUMN_TYPE` 的原文（`int(11) unsigned`／`enum('a','b')` 这些）、可空／自增／默认值三段拼得对不对、
  **多列索引的键列顺序**（`STATISTICS` 一行一列、加载器在 Go 里聚合）、外键那一行的 `GROUP_CONCAT` 详情
  （`dept_id→dept(id)`，多列外键会拼成 `, ` 分隔的一串）。
  ② **5.7 与 8.0 各跑一次**：约束查询刻意不碰 `CHECK_CONSTRAINTS`（8.0 才有的表，5.7 上直接报「表不存在」）——
  闸门里有一条专门钉「查询文本里不许出现它」；8.0 上 CHECK 约束会出现在 `TABLE_CONSTRAINTS` 里，
  树上应当多出一类「检查约束」，看一眼它在不在。
  ③ **库名/表名折法**：Windows 上 MySQL 默认 `lower_case_table_names=1`（表名存成小写）——树上的名字与限定名对不对得上
  （本机是 Windows，验的是折过的这一档；Linux 上的敏感档只能靠部署现场）。
  ④ **权限受限的账号**：`information_schema` 只列出有权限的对象 ⇒ 列表**变少**而不是报错，判据是"看不出异常"还是"该给一句提示"。
- **对象树表下子层（§6.21.14，一期第四切片＝Oracle，随 `1.19.0+ui` 出产物，2026-09-28）实机四项，不需要新凭据**：
  7 条新闸门（纯函数 2＋驱动 3＋接线 1）与 6 颗变异全在进程内，**一次真库都没连过**。
  ① **逐条看**：列的 `NUMBER(10,2)`／`VARCHAR2(100)` 这些拼得对不对（Oracle 的长度精度散在四列里，只在客户端拼过）、
  **`VARCHAR2` 那一档用的是字符数不是字节数**（中文列上最容易看出：按字节会多出一倍）、可空与默认值两段、
  索引的键列顺序（`ALL_IND_COLUMNS` 的 `COLUMN_POSITION`）、**外键那一行的被引用表**（`ALL_CONSTRAINTS` 自连接带出来的，
  写丢就是只有列没有"→ 表名"）。
  ② **权限受限的账号**（这一条对 Oracle 最要紧）：`ALL_*` 视图按权限过滤 ⇒ 列表变少而不是报错；
  若现场用的是只有 `SELECT_CATALOG_ROLE` 之类受限授权的账号，`ALL_OBJECTS` 探 `object_id` 也可能取不到——
  代码在取不到时返回 0（详情弹窗那一行不画），看一眼这是不是能接受的表现。
  ③ **大小写**：Oracle 的标识符不加引号建表会存成大写——树上显示与限定名对不对得上（与 PG 的折小写相反）。
  ④ **同义名／视图**：`ALL_TAB_COLUMNS` 对同义词下的表读不到列（目标对象不在当前 OWNER 下）；
  若现场大量用同义词，这一格会显示"空列"而不是报错——判据同 ②。
- **同名资产与只靠时间戳的 ID（§6.23，随 `1.18.0+ui` 出产物，2026-09-27）实机六项，全部不碰库**：
  12 条新闸门全在进程内（真 `app_config.enc` 读写 + 解密回读 + 按 ID 定位），一次真库都没连。
  这一族的实机项问的都是**屏幕上那句话与那一条行**，闸门结构上给不了结论。
  ① **拒绝到底读不读得懂、是不是"报错"的样子**：保存被拒时状态栏给的是
  「保存失败: 已有同名资产「HIS 主库」，请改名后再保存」。串里有护栏（`HasPrefix(status, "保存失败")`），
  **颜色没有**——`layoutStatus:887-892` 按关键字挑墨色，这条复用了既有「失败」档所以应当报**红**，
  但它现在与同函数里那句表单校验失败同为红、**读起来会不会被误认成"端口填错了"**，只有真机判得了。
  若现场判"看不出是撞名"，改法是把被拒的那一条也点名（列表里那行的名字与类型一起给）。
  ② **那句话停多久**：状态串 3 秒自动消失（`statusDuration`，`view.go:876-885`），而拒绝发生时用户的注意力
  正在别名输入框里、不在状态栏——**会不会整条没看见就没了**。同页另有一族 `setBlockingStatus`
  是不自动消失的（`profilesErr` 那一档）。要不要把"拒绝"也升成 blocking，是纯手感判据，本批按既有
  `setStatus` 口径没动。
  ③ **窄窗与三档缩放下那一长句怎么排**：`layoutStatus` 用的是 `material.Body1`、**没设 `MaxLines`**
  ⇒ 走 label 默认换行。150%／175%／200% 与窄窗下要看的是**它会不会撑成两行、把下面的内容顶掉一格**
  （不是"看不看得清"，进程内夹具停在空态，这一句压根不排版）。
  ④ **既有脏数据会不会一升级就"存不动"**（这条最需要现场的文件）：拿现场真实
  `%APPDATA%\DBOpsStudio2026\app_config.enc` 起程序，看有没有①同组重名的两条、②没有 ID 的条目。
  预期行为是**挡住而不是清掉**：进入时给空 ID 在内存里补一次性 ID（要等下一次真保存才进文件，见 §6.23.6 第 4 条），
  重名的两条保存哪一条都被拒、改名后即可。现场若普遍存在同名（见下一条），说明这条守卫一上线就会挡人，
  那要先决定 ⑤ 再发版。
  ⑤ **「同一个别名给两台不同引擎」在本现场是不是常态**（**待拍，本批按并集档实现**）：现在 MSSQL 与 PG
  共用一张候选表（`sql_query/view.go:743`、`:3111`），所以「HIS 测试库」只能有一条。若现场习惯是
  同名字不同引擎，**正确的改法不是把分组调松**（那会把页签歧义原样放回来），而是把 SQL 查询那张
  候选表改成按「类型+名字」双键回查——那是一项改动面更大的事，要单独立项并补 §6.23 那一族断言。
  ⑥ **两条同名里删一条**：内存与文件只带走选中的那一条已由闸门钉死（`TestLoadBackfillsMissingProfileID`），
  实机要眼验的是删除后列表的**选中态与滚动位置**落在哪一条才不吓人（现在按 `filtered()` 下标夹取）。


---

## 十一、重要修复记录

09-21 起带 **【副本】** 前缀的条目只存在于 `db_ops_studio_ui`，发布基线不含这些改动。

| 日期 | 修复 |
|---|---|
| 08-16 | Go 工具链由 1.22 切回 1.20，Gio 由 v0.7.1 降至 v0.6.0，满足 Win7 基线 |
| 08-16 | Lucide 图标路径从相对坐标改为绝对坐标（`MoveTo/LineTo`） |
| 08-16 | 标题栏接入 `ActionMove`，支持拖动窗口 |
| 08-16 | 导航点击提前处理，修复切换后旧背景延迟消失 |
| 08-17 | 窗口最大化/还原切换、关闭按钮悬停红色、窗口图标描边统一 0.4 |
| 08-17 | 图标与文本改用 baseline 对齐，固定高度组件内使用 `gio.Center` 垂直居中 |
| 08-17 | 修复 `components.Card` 描边 clip 未弹出导致卡片内容被裁剪为空灰框的问题 |
| 08-17 | 设置中心由静态原型升级为完整 CRUD + 加密持久化 + 测试连接 |
| 08-17 | 修复 `DataGrid` 的 `gio.List` 未设置 `Axis: Vertical`，导致资产列表只显示一行的问题 |
| 08-17 | 设置中心新增：删除确认弹窗（居中+50%遮罩）、资产序号、行文本垂直居中、类型徽章间距、新建默认值移除、SelectBox 下拉覆盖层（op.Defer 置于顶层）、移除首次运行示例资产；新建资产插入列表顶部；按钮点击提前处理消除弹窗延迟；修复 SelectBox 下拉项点击闪退（op.Defer 宏内变换未闭合）；修复下拉框宽度与主框不一致、选项背景未铺满；设置资产同步到 MSSQL/Oracle/SQL 查询/API/SSH 模块 SelectBox；测试/保存状态文字 3 秒自动消失，切换分类/选择行时清空状态；顶部工具栏与内容区统一增加 8dp 间距（设置 + 5 个业务模块） |
| 08-17 | SQL 查询模块实现真实执行：从设置资产读取连接、执行 SQL、动态结果集表格、MSSQL/Oracle 对象树加载、查询状态与耗时显示；对象浏览器改为 Navicat 风格折叠树：全部数据库/Schema 列表 + Tables/Views/Functions/Stored Procedures 文件夹懒加载，双击异步展开并显示 loading；切换数据源自动刷新数据库列表；MSSQL 对象改用 sys 目录视图提升展开速度；数据源框与对象浏览器同宽；修复表/视图/函数/存储过程加载后不显示数据的问题（slice 传值丢失）；复用 Schema 连接避免每次双击重复握手；对象浏览器支持滚动；树节点增加悬停背景；新增可拖动垂直/水平滚动条、节点选中固定背景；移除数据库展开时全量预加载，改为按需双击加载；悬停/选中背景铺满整行；滚动条改为 Overlay 贴合边框并调亮颜色；刷新按钮仅在手动刷新/加载时旋转，平时静态；SQL 查询增加多页签/新建/关闭确认、编辑器结果区可拖拽分隔条、动态行号、数据库选择器、执行消息页、CSV/XLS/XLSX 导出；XLSX 使用 excelize 生成真实文件；查询改为异步执行并支持停止；MSSQL 直接连接所选数据库修复结果只有序号问题；关闭确认仅在有文本时弹出，遮罩半透明；新增页签默认不选中 |
| 08-19 | SQL 编辑器新增轻量自动补全：倒序有限状态扫描识别表名/字段/别名/关键字/函数上下文；后台解析别名与加载 MSSQL/Oracle 字段元数据；连续切片索引支持前缀、首字母模糊匹配和 Top-16 截断；Gio 浮层复用固定候选/点击状态，支持上下键、Tab/Enter、Esc 与鼠标选择；残缺 SQL 不触发完整 AST 解析，补全结果按页签隔离 |
| 08-19 | 修复 SQL 编辑器空文本布局被压缩为 1 像素导致无法输入；补全改为按数据库主动加载表/字段元数据并支持失败重试；空格不再弹出通用补全；候选浮层贴合光标行、最多显示 8 行；点击编辑器外自动关闭补全 |
| 08-19 | 调整补全浮层坐标：按当前补全词起始位置横向对齐，显示在文本基线下方；空间不足时自动翻到上方，进一步贴近 SSMS 交互 |
| 08-19 | 统一补全激活逻辑：点击或光标移动不再重新弹出候选；插入、删除关键字/表名/字段均按文本变化重新计算；补全选择后保持隐藏，直到下一次真实编辑 |
| 08-19 | 参考主流 SQL 编辑器的自动/手动补全模式重构触发状态机：文本插入、删除、替换统一判断；点击/光标导航只关闭候选；新增 Ctrl+Space 手动强制补全入口；补全选择后避免同帧重复激活 |
| 08-19 | 增加 SQL 词法上下文抑制：单/双引号字符串、行注释、块注释内部不触发自动补全，离开字符串或注释后恢复 |
| 08-22 | API 调试器核心链路完成：多请求 Tab、Params/Headers、JSON/XML/Text/Form/Multipart Body、Auth、环境变量、发送/停止、超时/重定向、httptrace 分阶段耗时、响应多页签、复制和会话内最近请求 |
| 08-22 | 修复 API Body 编辑器深色主题下文字不可见、选区颜色不协调和编辑区域命中范围过小问题；统一正文/提示/选区颜色，支持多行 JSON/XML 粘贴 |
| 08-22 | API 核心提交 `a56aef5 feat(api): implement REST API debugger core`；Go 1.20.14 下 x64/x86 编译和 `go test ./...` 验证通过 |
| 08-22 | 设置中心新增「全局设置」分类与浅色/深色主题切换：新增 `theme.Palette` 双色板体系（MD3 Dark/Light 同源紫色系）与 `SetMode` 运行时切换，全局颜色变量按帧覆写、同帧生效；派生语义色（遮罩/悬停/主色高亮/编辑器表面/文本选区/徽章容器对）替换组件硬编码颜色；主题偏好持久化 `app_settings.json` 并在启动时恢复；新增 Lucide sun/moon 图标；Shell 每帧同步 material 调色板；`SetInvalidate` 改为对所有模块视图通用接线（Oracle 轮询视图随之接入）；新增 `cmd/themecheck` 离屏渲染验证工具，深浅两套关键像素采样 10/10 通过 |
| 08-22 | 修复主题卡片点击无响应：`layoutThemeCard` 曾按值传递 `themeOption`，Clickable 内部 gesture 状态地址（输入 tag）逐帧变化导致 Gio 无法配对按下/抬起；改为按切片下标取地址。新增 `TestThemeCardClickSwitchesMode` 回归测试（经 input.Router 注入带 ButtonPrimary 的真实 Press/Release 事件序列，旧实现下必然失败） |
| 08-22 | SSH 终端模块全量实现（M1-M5）：新增 `engine.go`（SSH 连接生命周期 + keepalive + 本地回显服务器集成测试）、`term_parser.go`（VT/xterm 完整状态机，UTF-8 聚合、未知序列安全吞掉）、`palette.go`（256 色板）；重写 `terminal_grid.go`（双缓冲/滚动区/回滚/SGR/延迟换行/样式 run）；重构 `view.go`（连接状态机、Consolas run 渲染、滚轮回看、SFTP 抽屉实数据与上传下载进度取消、⤢ 大视图）与 `term_input.go`（EditEvent 键盘翻译支持中文 IME、划词自动复制、右键/Ctrl+V 粘贴、Ctrl+C 选区优先语义）。19 个测试全绿；x64/x86 构建通过 |
| 08-22 | SQL 查询模块 Oracle 支持修复：① 数据源菜单项带引擎类型后缀（`资产名 · MSSQL/Oracle`），内部以 `instanceReal` 平行数组保存真实名，页签绑定/环境同步/对象树全部改按真实名匹配，杜绝显示名与资产名混淆；② 修复 Oracle 服务名冒充 Schema 的关键缺陷——设置中心把服务名写入 Database 字段，`syncDatabaseOptions` 兜底注入后导致每次执行都发出 `ALTER SESSION SET CURRENT_SCHEMA="ORCL"` 而报错；现兜底仅限 MSSQL，Oracle 页签默认定位登录用户同名 Schema（置顶排序），并新增 `isOracleNonSchemaTarget` 守卫（服务名/SID/Database 字段同值时不发 ALTER SESSION）；③ 新增 4 个专项测试（菜单类型标签、登录用户置顶、非 Schema 目标判定、MSSQL 兜底回归） |
| 08-22 | SQL 查询界面七项体验修复：① 新建页签插入队首并立即激活（多页签不再挤到不可见），标题编号取现有最大值 +1 防重名；② 单击对象树的库/Schema 节点改为新建绑定该库的独立标签页（`openSchemaDatabase`），`setActiveScope` 不再改写当前页签的库，杜绝"点库劫持当前页"；③ 新增「格式化 JSON」按钮（新 Lucide code 图标，优先格式化选区）；④ 「美化 SQL」落地真实实现 `formatSQLText`：词法保护字符串/注释/引用标识符，关键字大写、主子句与 JOIN 换行、WHERE 组与 SELECT 列表缩进；⑤ 编辑器上方新增操作按钮条（执行 F5/停止[运行中才可用]/美化 SQL/格式化 JSON），IconButton 提示改用 op.Defer 帧末绘制逃出 Card 裁剪（此前提示被裁剪不可见）；⑥ 补全候选行内容垂直居中；⑦ 编辑器语法着色升级为**真彩文字覆盖层**：编辑器文字全透明（vendored editor 新增独立 `caretMaterial`，光标/选区保持可见），`sql_highlight.go` 基于 `Editor.Regions()` 可见几何按 token 类型用真实字色重绘——关键字淡紫、字符串柔绿、注释灰紫、数字暖橙、**表名冰蓝（结合补全目录实体集判定，支持 schema.table 末段匹配）**、函数调用淡金黄；覆盖字体与编辑器统一为 Consolas 12.5sp 并按 Region 基线对齐，滚动换行自适应。新增 15 个测试，sql_query 共 45 个测试全绿 |
| 08-22 | SQL 操作按钮去重并归位：「格式化 JSON」并入原 `layoutSQLToolbar` 按钮组（SQL 编辑器标题右侧，与执行/停止/美化 SQL 同排），删除误新增的独立按钮条；IconButton 悬停提示改为显示在图标**正下方**并修正水平定位——此前 X 坐标误用父容器宽度居中导致提示飘到很远，现按图标自身宽度（30/26dp 方形）居中、过宽时左对齐图标起点 |
| 08-22 | 库节点建页交互改手动模式：单击对象树的库/Schema 节点仅**选中**（高亮 + 记录作用域 + 状态栏提示"点击新建创建查询页"），不再自动新建标签页、不改当前页签绑定与工具栏联动；点击「新建」时按选中作用域生成绑定该库的新页签（未选中则回落工具栏当前连接/库），新页签激活后工具栏才联动。新增 2 个交互测试（单击不劫持当前页、新建按作用域绑定），sql_query 当前共 45 个测试全绿 |
| 08-23 | 修复「选中库后新建仍绑定旧库」核心缺陷：诊断日志证实 `syncDatabaseOptions` 每帧执行时把 `page.Database` 回写进 `activeScope.Database`，单击选中的作用域在一帧内即被工具栏旧值覆盖。移除该回写；`addPage` 改为一次性消费作用域（建页后清除选中与高亮）。新增 `TestSyncDatabaseOptionsKeepsPendingScope` 回归测试（两帧同步后作用域必须保留、点新建绑定 IcsHis6），sql_query 共 47 个测试全绿 |
| 08-23 | SQL 编辑器行号/高亮/补全三项修复：① 行号栏改为 pitch 插值模式——行距从 visLines 实际基线间距推导，以光标位置（文档行号 + 像素 Y）锚定后线性插值覆盖视口内所有行（含空行），不再跳过空行导致序号偏移；② 当前行高亮带改用相同 pitch 定位（caretY ± pitch/2），跟随光标移动；③ 补全触发策略修复——`syncDatabaseOptions` 曾每帧把 page.Database 回写进 activeScope 导致选中库被覆盖，已移除该回写；触发门禁扩展为一切变化生效，Esc 抑制解除收紧为标识符字符插入。sql_query 51 个测试全绿 |
| 08-23 | 修复「显示所有页签」浮层点击外部不收起：`layoutTabOverflow` 原先未注册任何外部按下监听。现于 View 根布局注册全区域 PassOp+Press 过滤器，浮层打开期间点击任意位置即收起，且该按下的原始语义不受影响 |
| 08-23 | SQL 编辑器四项体验修复：① 行号栏重写为「基线锚定」模式——几何来自着色层缓存的 visLines（Editor.Regions 提取的每行 baseline/top/bottom），行号经光标行号线性换算后绘制在对应基线上，与文本像素级对齐；② Shift 切换输入法残留中文的修复——Shift 释放且文本含非 ASCII 时以当前文本重建编辑器缓冲并把光标归位文末，清掉半提交的 IME 组合状态；③ 补全候选字体改为 Consolas、字号与编辑器统一为 12.5sp（说明文字 10.5sp），接受补全后立即 invalidate 刷新覆盖层，消除输入文本与补全文本的高度/观感差；④ 行高亮语义改为**当前行高亮**：跟随光标所在行（取包含 caretY 的 visLine 绘制整行浅色带），不再依赖鼠标悬停 |
| 08-23 | 自动补全触发机制对齐主流编辑器（参考 VSCode/DataGrip）：① 触发门禁从「仅文本编辑」扩展为**一切变化**——修复异步元数据加载完成（catalogChanged）绕过门禁凭旧前缀突然弹窗的问题（用户感知为空格/退格后莫名弹出）；② Esc 抑制解除收紧为「光标处插入了标识符字符或点号」（纯插入且尾部 rune 判定），退格/空格不再解除抑制；③ 移除目录更新自动弹出行为，更新仅刷新数据，后续一次合法编辑才弹出。新增 4 个策略测试（空格不触发/词内退格保持+删空隐藏/Esc 抑制语义/目录更新不自动弹），sql_query 共 51 个测试全绿 |
| 08-22 | MSSQL/Oracle 跟踪工作区继续收敛为真实流式数据：移除默认测试行；结果从顶部按时间顺序呈现并支持自动跟随；补充高级筛选、导出菜单、状态/详情复制、主机刷新；MSSQL 引擎层过滤自身客户端，Oracle 引擎记录自会话并安全等待轮询结束 |
| 08-22 | Oracle 远程跟踪诊断增强：DSN 脱敏日志、程序名/模块/实例/SID/SERIAL# 自身 SQL 排除、V$SESSION + V$SQL 最近缓存补采、本机机器名别名归一化、停止/取消异常保护、执行计划与 DBMS_MONITOR Trace 操作 |
| 08-22 | SQL 查询结果和编辑器体验补齐：DataGrid 支持列宽拖动、横向滚动、SSMS 风格淡边框、序号双击整行选择、空格分隔复制；SQL 编辑器接入 SQL/JSON 格式化、真彩语法高亮、可见区域滚动条与补全浮层对齐；编辑器 vendored Gio 增加独立 caret 颜色以支持“透明原文 + 高亮覆盖层” |
| 08-22 | Win7/启动窗口诊断增强：入口记录启动日志与 Go/OS/架构，窗口首帧/GPU context/refresh/pipeline/present 分阶段计时；首帧提交完成前隐藏 HWND、深色清屏、最大化按工作区修正，规避启动白屏和任务栏覆盖；窗口逐帧原生尺寸动画暂时移除以降低交换链闪烁 |
| 08-22 | 通用 UI 与主题继续统一：新增 `OnClickContext`、TextField 尾部图标点击、IconButton 帧末 Tooltip、DataGrid 滚动锚点修复、主题派生交互色和组件颜色绑定；`Shell.SetInvalidate` 扩展到所有后台模块 |
| 08-25 | 修复 Oracle 跟踪详情面板 5 个页签标题全部显示「执行计划」：`layoutDetailTabs` 的闭包捕获了 go 1.20 语言语义下共享的 range 循环变量 `label`，Flex 布局执行时统一读到最后一个元素；现逐迭代复制 `name := label` 后传入（与 08-23 行号闭包修复同源）。全仓排查其余 range+闭包点均已有副本或为立即求值，无同类隐患 |
| 08-25 | 修复 Oracle 跟踪「本机」过滤看不到本机程序 SQL 的核心缺陷（如 HIS6.exe）：OCI 类客户端上报的 `V$SESSION.MACHINE` 常为 `WORKGROUP\机器名` 形态，`normalizeMachine` 取分隔符之前的部分导致归一化成域名（`workgroup`），与本机别名永不匹配而被整行过滤；现取最后一个 `\`/`@`/`/` 之后的主机主体并正确处理 `\\host` 前缀。附带：视图层缓存本机别名表（60s TTL），不再每帧触发 DNS 解析与网卡枚举；修正与规范矛盾的「本机」默认值注释。oracle_profiler 新增首个测试文件 filter_test.go（归一化表驱动、sameMachine 变体、本机过滤三场景、别名含主机名），全仓测试通过 |
| 08-26 | Oracle 跟踪新增「会话视图可见性」诊断：客户环境日志实锤账号被零散授权——GV$SQL 可读（数百行）而 GV$SESSION 仅 0~1 行，机器名/程序名/SID 归因全部缺失，本机程序（如 HIS6.exe）无法识别。引擎在「GV$SESSION 零行且 GV$SQL 缓存 >20 行」时置位原子标志：模块状态条持久告警 + 3 秒浮动提示 + `oracle_profiler.log` 记录带 `GRANT SELECT ON SYS.GV_$SESSION/V_$SESSION` 建议的 `session_visibility_limited` 行；判定逻辑抽为 `sessionVisibilityLimited` 并加阈值回归测试。依赖侧：go.mod/go.sum 因并行会话半接线状态被 `-mod=mod` 自动解析污染（go 1.25 / typesetting v0.3.4 等），已恢复 HEAD 基线并预埋 `replace github.com/oligo/gvcode => ./third_party/gvcode` 接线，gvcode 编辑器集成的最终对齐由并行工作收尾 |
| 08-26 | 修复 SQL查询对象树右键菜单三项缺陷：① 定位错位——菜单纵向坐标曾硬编码 34dp/行行距，实际行高约 24~28dp，随 (index-First) 累积漂移且滚动越深越离谱；现逐行记录实测渲染高度（`recordSchemaRowHeight`/`schemaRowH`），`schemaRowMenuY` 按 `Position.First/Offset` 语义（item First 顶部位于视口 -Offset 处）+ 实测行高前缀和累加，锚点统一到列表视口坐标系（菜单与列表区同 Stack 渲染，消除 76dp 魔法值与坐标系换算）；② 交互失效——菜单子项此前可能整体落到面板裁剪区外；现按实测菜单高度做越界钳制，并补充 hover 高亮；③ 关闭逻辑缺失——`schemaMenuDismiss` 此前声明未用；现补全：点击菜单矩形外任意位置关闭（PassOp 穿透不破坏原始语义）、滚轮滚动关闭、Esc 关闭（弹出时焦点交给 `schemaMenuTag`，关闭自动归还）、左键点击任意树节点关闭、目标节点失效自动关闭；并处理了「同帧打开菜单的那次按下被新注册关闭监听再次收到导致刚弹就关」的 Gio 事件派发问题。新增 `TestSchemaRowMenuYUsesRealHeights`、`TestSchemaRowHeightAtFallback` 回归测试 |
| 08-26 | 对象树双击展开经 input.Router 事件注入回归验证正常：`TestSchemaTreeDoubleClickExpandsCategory`（Loaded 分类双击 Expanded 翻转）与 `TestSchemaTreeDoubleClickStartsLoad`（Loaded=false 分类双击进入 startLoadNode 异步加载）均通过，覆盖「表/视图/函数/存储过程」分类节点的展开明细链路。测试环境三陷阱已排除并沉淀：盲扫双击会折叠 Loaded 父节点导致树塌缩（须先单击定位再精确双击）、事件时间戳负差值被 gesture 判为连击（双击时间戳须大于扫描最大时间戳）、诊断日志器持有日志文件句柄致 t.TempDir 清理失败（测试须 CloseEditorLogger/CloseSchemaLogger）。真实环境若仍不展开，按 `%APPDATA%\DBOpsStudio2026\schema-browser.log` 的 `expand.begin`/`expand.worker.done`/`expand.ui.done` 或 `metadata.query_error`/「打开失败」定位是点击未达还是加载失败 |
| 08-29 | 阶段性开发版本 `20260829a`：设置中心、主题/字体/文本编辑器、API 调试器、SSH/SFTP、Oracle/MSSQL 跟踪、SQL 查询执行与对象资源浏览器等核心功能完成收敛；补齐对象树缓存、虚拟列表、双击/右键菜单、源码与重命名、SQL 多语句执行等回归测试。Go 1.20.14 下全仓测试与 Windows x64/x86 静态编译通过，后续进入真实环境测试和小问题维护阶段 |
| 08-31 | 整理 Windows 交付产物：x64/x86 文件名统一为 `DbOpsStudio.exe` / `DbOpsStudio-x86.exe`；PowerShell 与 Bash 构建脚本统一使用 Go 1.20.x、`CGO_ENABLED=0` 和 `-H windowsgui`，避免双击运行时弹出 CMD 窗口；清理旧 `studio*.exe` 产物说明 |
| 08-30 | 修复 SQL Server 跟踪参数化 RPC 只显示参数模板的问题：XEvent `rpc_completed` 开启 `collect_statement`，解析优先显示带实际入参的完整调用；新增 RPC 解析回归测试 |
| 08-30 | 修复 SQL Server 跟踪连续复制详情后主事件网格空白的问题：详情按单调事件序号稳定选中，实时窗口裁剪后重新映射索引；DataGrid 处理筛选空结果恢复和越界滚动状态；新增 `mssql-profiler.log` 记录复制、筛选行数和网格位置，并补充视图/DataGrid 回归测试 |
| 08-31 | SQL 查询新增 MySQL/MariaDB 支持：设置中心接入 MySQL 驱动和默认端口 3306；查询执行支持数据库切换与多语句；对象资源浏览器通过 `information_schema` 懒加载数据库、表、视图、函数、存储过程；MySQL 使用反引号标识符、`RENAME TABLE`、`CALL` 和 `SHOW CREATE` 完整源码；新增 MySQL DSN、对象树作用域和右键 SQL 回归测试 |
| 08-31 | SFTP 按阶段需求完成改造：持久化虚拟列表与滚动条、单击选中/双击目录进入、悬停高亮、Windows 原生本地目录选择、选中文件或目录下载、递归目录传输、进度与取消；修复异步目录结果及高速传输完成消息可能丢失的问题；补充路径穿越和消息队列回归测试 |
| 08-31 | BUG 复核与修复：确认 `build.ps1`、`build.sh`、`go.mod`、`ReadLine`、`ReplaceAll`、`iter.Pull` 当前无描述中的问题；复现并修复跨 Piece 删除至文末后 Undo 丢失中间内容的问题，补充 gvcode buffer/editor/iter 回归测试 |
| 09-01 | SFTP 界面移除重复的“已选中”信息条；合并上传文件路径与下载目录输入框，上传/下载共用本地路径；重新生成 x64/x86 构建产物 |
| 09-01 | 修复点击 SFTP 或全局设置目录选择后窗口卡住：`SHBrowseForFolderW` 在独立 STA 线程异步调用，不再把 Gio HWND 作为跨线程模态 Owner；选择器初始化后主动置前，结果回到 Gio 帧循环统一回填，选择期间按钮禁用；新增本地路径输入焦点/文本接收和目录选择非阻塞回归测试 |
| 09-01 | SFTP 本地路径选择补齐文件选择：新增 Windows `GetOpenFileNameW` 原生文件选择器，并将文件/目录选择拆分为两个图标按钮；上传可直接选择文件夹内文件，保留目录选择用于下载；新增文件选择和目录选择结果回填测试 |
| 09-01 | 修复 SFTP 下载目录被删除或不存在时的失败：下载前自动创建目录；本地目标文件/目录已存在时自动生成不冲突的编号名称，避免覆盖正在运行的程序文件；新增目录创建、文件冲突、目录冲突和扩展名处理回归测试 |
| 09-01 | 全局设置新增“SSH → 下载路径”：支持输入本地目录和异步 Windows 原生文件夹选择，配置写入 `app_settings.json`，并同步到当前进程的 SSH/SFTP 视图；新增设置保存与选择器回归测试 |
| 09-01 | 修复全局设置点击“选择 SSH 下载目录”仍可能卡住的问题：按钮点击改为设置页统一在布局前消费，Windows 原生文件夹选择器改由独立 `DbOpsStudio.exe --dbops-folder-picker` 子进程承载，避免系统模态消息循环影响 Gio 主窗口；构建标记更新为 `20260901e` |
| 09-01 | 增加目录选择链路诊断：新增 `picker.log`，程序启动即创建并记录 GUI/选择器子进程 PID、构建标记、按钮点击、goroutine、子进程启动与退出、STA/COM、`SHBrowseForFolderW` 进入/退出及结果回填；`startup.log` 同步记录实际首选日志路径，无权限时使用 `%TEMP%` 回退；构建标记更新为 `20260901g` |
| 09-01 | 补充全局设置“SSH → 下载路径”节点切换诊断：记录设置树叶子/分组点击、详情上下文切换、SSH 详情布局、下载路径输入框布局、配置保存开始/结束及异常；用于区分左侧节点切换卡死与原生目录选择器卡死；构建标记更新为 `20260901h` |
| 09-01 | 调整全局设置详情横向列表的子项宽度：列表视口保持当前宽度，详情子项按视口一半布局，避免 SSH 下载路径和通用退出确认被拉伸到整块面板；构建标记更新为 `20260901i` |
| 09-01 | 修正详情子项宽度适用范围：仅 SSH 下载路径和通用退出确认使用半宽，主题与编辑器保留完整视口宽度，避免主题卡片和强调色选项被挤压截断；构建标记更新为 `20260901j` |
| 09-01 | 修复全局设置详情滚动布局：横向/纵向列表改用覆盖式滚动条并贴到详情面板右/下边缘；外观、编辑器、通用、SSH 子页统一使用 760dp 设计宽度，窄窗口保留内容并按溢出显示滚动条，默认宽度下自动隐藏不需要的滚动条；新增统一宽度与横/纵向溢出回归测试；构建标记更新为 `20260901k` |
| 09-01 | 修复原生 SSH 下载目录选择器残留进程：选择器子进程携带父进程 PID 并通过 `OpenProcess`/`WaitForSingleObject` 监视父进程；主界面关闭、异常退出或父进程已不存在时，选择器自动结束，不再停留在 `SHBrowseForFolderW` 模态循环；窗口循环错误也会结束主进程；新增父进程参数解析回归测试；构建标记更新为 `20260901l` |
| 09-01 | 恢复全局设置“SSH → 下载路径”原有图标按钮设计：保留仅显示文件夹图标、悬停显示操作名称；原生目录对话框创建后显式显示并置前，点击图标即可异步打开选择器，避免弹窗被主窗口遮挡；构建标记更新为 `20260901n` |
| 09-01 | SFTP 树区域的“下载选中”改为透明文字操作：移除按钮背景和下载图标，仅保留文字及原有点击/下载逻辑；上传按钮和其他选择按钮保持原样；构建标记更新为 `20260901o` |
| 09-01 | 修复 SSH 终端光标不可见：光标改为终端视口顶层覆盖绘制，避免被错误布局到行列表底部；新增基于 Gio 定时失效的 500ms 光标闪烁，连接成功和输入后立即显示；构建标记更新为 `20260901p` |
| 09-01 | SFTP 树新增图标化文件操作：下载选中改为仅显示下载图标并悬停提示；新增新建文件、新建文件夹、删除、重命名按钮；输入操作使用名称弹窗，删除使用确认弹窗，异步操作完成后刷新当前目录；构建标记更新为 `20260901q` |
| 09-01 | 修复 SFTP“下载选中”未使用全局 SSH 下载路径的问题：下载目标固定取全局设置同步的下载目录，自动创建不存在的目录并保留现有重名处理；上传继续读取本地路径输入框；新增配置目录优先级回归测试；构建标记更新为 `20260901r` |
| 09-02 | 修复 SSH 终端光标过高、过宽的问题：由整字符单元格方块改为按终端字号垂直居中的白色 `1dp` 细竖线，并保留 500ms 闪烁；新增光标尺寸回归测试；构建标记更新为 `20260902b` |
| 09-02 | SSH 终端接入全局主题：终端卡片背景使用主题编辑器表面色，默认文字使用主题正文色；主题切换时同步已有默认文本和空白单元格，ANSI 明确设置的颜色保持不变；新增主题色同步回归测试；构建标记更新为 `20260902c` |
| 09-02 | 修复浅色主题下 SSH 光标不可见：光标颜色改为跟随主题正文色，深色主题显示浅色、浅色主题显示深色；新增光标主题色回归测试；构建标记更新为 `20260902d` |
| 09-02 | 全局设置新增 SSH 终端偏好：支持终端字体、字号和背景主题（跟随主题 / 深色 / 浅色），默认 Consolas、13sp、跟随主题；设置变化立即同步已打开终端，新增配置、回调、色板和测量缓存回归测试；构建标记更新为 `20260902e` |
| 09-02 | 终端背景视觉优化：深色 / 浅色终端改用主题 `SurfaceContainer` 色阶，设置页背景选项改为统一容器卡片 + 终端预览色块；底栏右侧由 Go 运行时版本改为应用版本 `20260902f`，并统一窗口标题与诊断日志版本标记 |
| 09-02 | 全仓代码审查完成：构建脚本、Go Modules 配置、配置存储、设置与 UI、SSH/SFTP、终端输入与渲染、gvcode 修改均通过 `go test` / `go vet`；修正 SSH 终端主题测试对用户本机 `APPDATA` 的隐式依赖，保证测试隔离 |
| 09-03 | 优化 SFTP 大视图展开/收起：切换仅修改本地状态并主动重绘；SFTP 行点击状态按路径懒加载，目录排序移出 Gio 帧循环；终端渲染改为锁内快照、锁外排版，终端网格扩缩容复用已有行内存；新增 `ssh-terminal.log` 切换耗时诊断与回归测试；构建标记更新为 `20260903a` |
| 09-21 | **【副本】** 建立 UI 重构副本 `db_ops_studio_ui`（整体复制，排除 `bin/` 与编译缓存），发布基线 `db_ops_studio` 冻结不再改动；副本构建标记改为 `20260903a-ui`，两份产物靠窗口标题即可区分 |
| 09-21 | **【副本】** 落地 Dark Ops / Slate Pro 双主题 token：`theme/palette.go` 双 Palette、`theme/colors.go` 语义别名、`theme/size.go` 密度与字号令牌；MD3 泛紫/粉色底（`#141218`/`#D0BCFF`/`#4F378B`）全仓清零；`config.CurrentSkinVersion=2`，`migrateSkinSettings` 只在内存重置 Theme/Accent/Density，读取路径不写盘 |
| 09-21 | **【副本】** 新增布局原语 `Band` / `VCenterLeft` / `FillRect`：`gio.Center` 会把交叉轴 `Min` 清零（色带被压到文字高度），单行 Flex 又会把 `Min` 传给子项（文字变顶对齐），`VCenterLeft` 改为保留色带 `Min.Y`、清掉子项 `Min.Y` 后手动偏移；1px 分隔线统一走不测量的 `FillRect` overlay |
| 09-21 | **【副本】** DataGrid 数值列接入 `components.HeatCell` 行内热力条：固定 1500ms 量程、6% 最小可见柱、>800ms 切琥珀档、`tabular-nums` 等宽数字；按结果集最大值归一会让流式刷新柱长每帧跳动，故刻意不采用 |
| 09-21 | **【副本】** 9 个原型分区逐模块换肤（标题栏 40dp、导航 52dp、工具栏 44dp `Band`、执行条 40dp、面板小标题 32/36dp、状态栏 24dp、表格平面化）；channel/goroutine/mutex/数据链路零改动，见 6.7 |
| 09-21 | **【副本】** 修复 `TestTabOverflowItemClickIsNotBlockedByDismissTarget`：页签栏由 30dp 改为 36dp `Band` 后浮层锚点随之下移，探针点击 y=85→100（浮层首行起点 y≈36、行高≈27dp） |
| 09-21 | **【副本】** `cmd/themecheck` 的 `card` 采样点由 (200,300) 移到 (250,160)：首页重排后旧坐标落在字形抗锯齿像素上，造成与主题无关的假失败；24 项断言恢复全绿 |
| 09-21 | **【副本】** 修复「点 SQL跟踪后再点 Oracle跟踪就卡死」：`DataGrid.Layout` 开头的 `event.Op(gtx.Ops, &g.gridTag)` 外层没有任何裁剪，命中区因此落在整窗根区域上。它比导航栏更晚注册、又不是 pass-through，会截断 Gio 的命中测试，使任何含表格的视图一旦激活就吞掉导航栏/标题栏的全部指针事件——进程与帧循环完全正常（`SendMessageTimeout` 判定未假死、每帧布局 <400ms），用户看到的就是「点不动的卡死」。现把该焦点标签的命中区裁剪到表格自身范围（它只需要键盘事件）。新增 `internal/ui/layout/shell_nav_test.go`：用真实 `input.Router` 逐帧注入 Move/Press/Release，覆盖 8 个导航项在 8 个模块激活时的可达性与往返切换；离屏 `layout.Context` 无事件源，抓不到这类遮挡缺陷。该缺陷由基线提交 59185c0 引入的同一行代码造成，但**基线界面并不复现**：基线 `layoutBody` 用横向 `gio.Flex`，工作区子项带 `op.Offset` 变换，未裁剪的整窗命中区被平移到导航栏右侧而盖不到它；副本改成 Band/`FillRect` 的裁剪式分区后失去这层平移才暴露。副本回补基线时按「命中区应与视觉区域一致」的不变量一并带回，在基线属预防性修复（其 `shell_nav_test.go` 无法用该缺陷证伪，已在基线文档写明） |
| 09-21 | **【副本】** 更正 `DarkPalette` 注释与 3.3 对照表：任务书 token 与原型 Tailwind `darkops` 色阶存在 5 处差异（surface `#0B0C12`/`#0F1219`、card `#12141C`/`#151923`、borderLight、text、muted），此前"取值与原型一致"的表述不准确；现明确以任务书 token 为准并给出切换方法 |
| 09-21 | **【副本】** 修复中文输入法残留（编辑器出现游离字符、下拉框输入落回编辑器），三处：① `third_party/gioui/app/os_windows.go` 增加 `imeComposing` 标志，组合期间的 `WM_KEYDOWN` 不再派发 `key.Event`（否则补全接受/自动缩进会与 IME 自己的插入互相踩踏，把字符写到错行），`WM_CHAR` 过滤 `VK_PROCESSKEY`(`0xE5`)占位符，`WM_KILLFOCUS` 与 `EditorStateChanged` 在组合会话已结束、组合串仍留在缓冲时回滚组合区（仅发 `CPS_CANCEL` 收不回正文，拼音会沉淀成残留），组合进行中不触发回滚以免打断正常输入；② `components/select_box.go` 展开期间用 `focusTag` 接管键盘焦点（`key.FocusFilter` + 借用 click 已有命中区的 `event.Op`，二者必须同帧，否则 `keyQueue.Frame` 判定不可见立刻收回），收起后不再注册、焦点由路由器收回；③ 删除 `sql_query/view.go` 里 Shift 释放时 `SetText`+光标强推文末的旧兜底及其 `hasNonASCII` 辅助函数。新增闸门 `internal/ui/components/select_box_focus_test.go`。基线 `db_ops_studio` 同源存在该缺陷，2026-09-21 经授权回补（见下文 **【基线】** 行） |
| 09-21 | **【副本】** SQL 查询结果集列宽改为自适应：`Column` 新增第三种模式（`Width`/`Flex` 皆 0），按「表头与采样单元格中最宽者 + `Pad8`×2」测量并夹在新增 token `ColumnMinWidth 56`~`ColumnMaxWidth 280`（可按列用 `Column.MaxWidth` 收紧，弹性列保底的 140 一并 token 化为 `FlexMinWidth`），超出上限的部分由 `widget.Label` 的 `MaxLines=1` 省略号截断。测量代价用三道闸门收住：每列最多测 200 行（列多时按 4000 次排版预算在自适应列之间摊薄，100 列即每列 40 行）、单列一触顶即停止扫描、结果按内容指纹缓存，故整表文本排版只在结果集更换的那一帧发生。`gridContentWidth`/`columnPixelWidths`/`layoutCells` 统一走 `resolvedWidth`；表头拖动起点改取测量宽度（旧代码读 `Column.Width`，自适应列拿到 0 后回退到 140，会让列宽在按下瞬间跳变），拖动后写入 `Width` 即转为固定列，不再随后续结果重排；px→dp 换算改用 `Metric.PxToDp`，避免离屏渲染 `PxPerDp=0` 时除零得 Inf。新增 `datagrid_autofit_test.go` 13 条闸门与 `cmd/themecheck` 的 `af-edge` 像素断言（表头分隔线右端 = 40+56+280，不依赖字体度量），并把 `select_box_focus_test.go` 的逐帧事件夹具抽成共用的 `router_harness_test.go`（新增 `dragHorizontal`）。两张跟踪表的列仍按原型固定宽度：流式刷新逐帧改列宽会让视线丢失，与热力条「固定量程」同因 |
| 09-21 | **【副本】** 修复对象浏览器标题行的刷新/收起按钮没有靠右：`layoutSchemaTree` 用 `gio.Flexed(1, …return gio.Dimensions{})` 作占位，而 `gio.Flex` 按子项**回报的尺寸**累加摆放位置（`flex.go` 末尾的 `mainSize += dims.Size.X`），回报 0 宽的占位等于把分配到的空间吞掉，按钮于是贴回标题后面——整行尺寸不变、无任何报错，只有渲染出来才看得见。改为 `gio.Flexed(1, gio.Spacer{}.Layout)`（`Spacer` 回报 `Constraints.Constrain`，即拿到的宽度），并把该不变量写进 3.9。新增 `cmd/themecheck` 的 `panel-act` 像素断言：在标题行从面板右边界往左找最右笔画像素，间距须 ≤30px（实测 23；旧写法为 117，可稳定复现失败），断言数 25→26 |
| 09-21 | **【副本】** 修复「展开连接 A、再展开 B，选中 B 的库点新建查询后所有连接自动收起」：`syncProfiles` 由 `Layout` 每帧调用，旧门禁比较的是**当前选中资产名**（`current != v.lastProfileName`），而新建页签后 `syncEnvironmentSelection` 会把工具栏联动到该页签的连接，当前资产名于是变化并触发 `loadSchema()`；该函数第一步是 `closeSchemaDBs()`，关掉全部池化连接并重建 `schemaRoot`，用户的展开状态连同已打开的连接一起丢掉。现改为按**资产列表指纹**判断（真实名 + 带引擎后缀的显示串；只比名字会漏掉「同名改引擎类型」这类编辑），列表本身变化才重建——对象树列的是全部资产，与「当前选中哪个」无关，工具栏切换资产仍由 `Instance.OnChange` 自己调 `loadSchema()`，语义不变。该缺陷与引擎无关（MSSQL/MySQL 同样触发，并非 Oracle 特有），基线自提交 e141646 起同源存在，2026-09-21 经授权回补 `db_ops_studio`（见下文 **【基线】** 行）。新增 `TestObjectTreeSurvivesNewPageOnOtherProfile`：两个 Oracle 资产各自展开到「表」，为 B 的库新建页签后断言 A/B 的展开状态与页签绑定全部保留（旧实现在该断言处必失败） |
| 09-21 | **【副本】** 修复「点新建标签页后每按一次回车多建一个页签」：Gio 的 `widget.Clickable` 在鼠标**按下**时执行 `key.FocusCmd` 把键盘焦点从编辑器抢到自己身上，而它自己的键盘分支又把落在焦点上的 `Return`/`Space` 折算成一次点击（Windows 主键盘回车上报 `key.NameReturn`，见 `app/os_windows.go` 的 `VK_RETURN`）。两者合起来使「点一下动作控件再按回车」重复触发该控件——不止新建页签，工具栏执行/停止/美化/格式化/导出、页签 Chip、弹窗按钮、输入框尾部图标同属一类。改为在组件层收口：`Button`/`IconButton`/`Chip` 消费点击的同一帧调用新增的 `releaseClickFocus`（`key.FocusCmd{Tag: nil}`）放弃焦点，且**先放弃焦点再回调 OnClick**，好让处理器自己抢焦点时不被覆盖；`TextField` 的尾部图标把焦点直接还给自身 `Editor`。SQL 查询侧新增 `pendingEditorFocus`：`addPage` 置位、`Layout` 在帧末（编辑器已注册焦点过滤器之后）把焦点交给新页编辑器，因此点完新建可直接打字、回车换行、F5/Ctrl+Space 立即生效。没有改 vendored Gio：试过删掉 `KindPress` 分支里那次 `FocusCmd`，`TestSchemaTreeDoubleClickExpandsCategory`/`TestSchemaTreeDoubleClickStartsLoad` 随即失败——去掉它连带改变了指针派发（对象树逐 2px 扫描时相邻的一次点击从被吞掉变成生效），影响面远超本问题，故 `third_party/gioui/widget/` 保持与基线一致。新增闸门 `internal/ui/components/button_key_activation_test.go`（Chip/Button 点一次后回车不再触发；焦点经 `FocusCmd` 落到控件时回车仍要触发）与 `TestNewPageHandsFocusToEditor`。基线同源存在该缺陷（同一份 vendored Gio 与同类控件），2026-09-21 经授权回补 |
| 09-21 | **【副本】** 实机验收关闭两项：中文输入法残留（A/B/C 三处修复）与「点新建标签页后回车重复建页签」在真实环境确认不再复现；§10.2 对应的「真实 IME 待验证」条目随之结清。交互层四缺陷（导航命中区遮挡、输入法残留、对象树展开被重置、回车重复触发）均已实机确认，按决策全部回补发布基线 `db_ops_studio`（只挑缺陷相关改动，不带 Phase 6 换肤文件） |
| 09-21 | **【副本】** 切换到已有页签同样把键盘焦点交给该页编辑器（`switchPage` 复用 `pendingEditorFocus`）：此前只有「新建」会聚焦，点已有页签后 F5/Ctrl+Space/补全仍需再点一次编辑器。页签 Chip 与溢出菜单两条入口都覆盖。`TestNewPageHandsFocusToEditor` 增加切换断言（去掉该行为时该断言必失败，已验证） |
| 09-21 | **【副本】** 清理残留：删除未跟踪的 `internal/modules/sql_query/view.go.backup`（107,600 字节，先归档到 `%TEMP%\view.go.backup.20260921-224901`）与零调用者的死代码 `collapseSchema()`（标题行「收起」按钮走的是整面板折叠 `toggleSchemaPanel`，与全树折叠无关） |
| 09-21 | **【基线】** 按决策把四个交互缺陷回补发布基线 `db_ops_studio`（只挑缺陷相关改动，Phase 6 换肤文件一律不带）：输入法 A/B/C（vendored `app/os_windows.go` 与基线版本仅差 IME 逻辑，整文件对齐；`select_box.go` 只取接管焦点的三处，保留基线 30dp 行高；删除 Shift 兜底与 `hasNonASCII`）、回车重复触发（`releaseClickFocus` + `TextField` 归还焦点 + `pendingEditorFocus` 含新建/切换两条路径）、对象树展开被重置（`syncProfiles` 改按资产列表指纹）、`DataGrid` 命中区裁剪（基线不复现，属预防性修复）。闸门随之移植：`router_harness_test.go`/`select_box_focus_test.go`/`button_key_activation_test.go`/`shell_nav_test.go`（基线版改为实测标定导航命中点，不绑死几何）+ sql_query 两条；逐条还原修复验证过确实失败。基线 gofmt/test/vet(amd64+386) 全绿，产物重建为 x64 `30,956,544` / x86 `23,419,392` 字节。基线另有既有问题：`cmd/themecheck` 亮色 6 项断言在回补前即 FAIL（已记入基线 §10.3）；基线改动尚未提交，等另行授权 |
| 09-21 | **【副本】** 实现 §10.2 中「确实没实现」的第一项——API 请求收藏的加密持久化（此前只有会话内最近 50 条）。新增 `internal/config/secretstore.go`（`SaveEncryptedJSON`/`LoadEncryptedJSON`，主密钥 + AES-256-GCM + 0600，与 `ProfileStore` 同一条链路；文件缺失返回 `(false, nil)`，以区分「没有数据」与「数据损坏」）与 `internal/modules/api_client/favorites.go`（`SavedRequest`、同名原位覆盖、200 条上限淘汰最早、回填/删除）。工具栏在 URL 与「发送」之间加星标（`components.IconButton` 新增 `Active` 字段承载开关态着色），抽屉改为上下两栏（上：加密收藏，下：会话历史），窄窗口下抽屉限高 260dp，以免两条 `Flexed` 列表把请求/响应面板挤成 0 高。收藏读取失败时冻结写入，避免用空列表覆盖旧数据。闸门：`secretstore_test.go` 4 条（往返、密文不含明文关键字、缺失不算错误、篡改必报错）+ `favorites_test.go` 5 条（同名覆盖与淘汰、下标回落、重启后从密文回填 Method/URL/环境/Params/Headers/Body/BodyMode/Auth、磁盘上不得出现 Token、空 URL 拒收且不建文件）；另用临时 headless 离屏截图核对宽/窄两种抽屉布局后删除夹具。gofmt、`go test ./internal/... ./cmd/studio`、vet(amd64+386)、`themecheck` 26 项全绿，产物重建 |
| 09-22 | **【副本】** 实现 §10.2 里的 DataGrid 列排序与分页，新增 `internal/ui/components/datagrid_sort.go`。核心约束是**不打乱调用方的 `Rows`**：四个用到底表下标的地方（`OnRowClick`、`selectedRow`、CSV/XLSX 导出、mssql 的 `rowToEvent`）都按「自己那份切片的下标」写逻辑，因此排序与分页只体现为一张「视图行号 → `Rows` 下标」置换表，视图行号 = 页起始偏移 + 页内行号，`dataIndex` 负责换算，越界返回 -1。`Column` 新增 `Sortable`，表头同列三态循环「升 → 降 → 取消」，排序列的标题与箭头改 `ColorPrimary`（其余表头保持 `ColorOutline`），窄列里箭头由 `Flex{Flexed(1, 标题), Rigid(箭头)}` 保住、被截断的是标题。比较规则「空串恒最后 → 数值 → 忽略大小写文本」，`parseCellNumber` 认千分位与单位后缀（`1,240`/`312 ms`/`99.9%`）但把含 `:` 或单位里仍有数字的串（`15:04:05`/`2026-09-21`/`1.2.3`）判回文本，避免时间日期被当数值截断；置换重建由「行数 + 排序列首尾单元格」的 FNV 指纹把关，跟踪表每帧追加/裁剪行的代价是几次拼接而非整表排序，`sort.SliceStable` 保证同值行不抖动。表头点击区与列宽拖动带**几何错开**而非 `pointer.PassOp` 透传：vendored `gesture.Click.Update` 在 Release 时只校验仍在命中区、不校验位移，透传会让每次拖宽都顺带翻一次排序，故点击区左右各内缩 `headerResizeSlop 6px`（与 `boundaryAt` 同值）把列边界独占给拖动带；该不变量已写进 3.9。分页由 `PageSize > 0` 开启，未跨页时分页条零高度，28dp 底带左侧「上一页/下一页」`Chip`、右侧 `第 2/3 页 · 第 11–20 行 · 共 25 行`，行号变少导致页号越界由 `pageOffset` 自动回落。接线：mssql 10 列、oracle 7 列、设置中心名称/类型/目标地址 3 列、SQL 结果集全部列开放排序（跟踪表按「耗时降序找最慢几条」的用法给全列），结果集 `resultPageSize = 200`，`applyResult` 显式 `SetSort(-1, true)` + `SetPage(0)` 以免新表沿用旧排序列或停在旧页。列筛选未做（原型无此控件）。闸门：`datagrid_sort_test.go` 11 条（数值解析表驱动、混排次序、置换不改 `Rows`、三态循环、流式追加重排、分页切片与钳制、排序+分页的视图→数据映射、单页不画分页条、真实 `input.Router` 注入的「拖 A 到 160 不触发排序 + 三次点击走完三态 + 4 个边界坐标点击不排序」、排序降序+第 2 页时行点击回报 `[14 13]`、分页条 `Chip` 逐 x 扫描可点）；`cmd/themecheck` 断言 26→30（`pager-line`/`pager-bg`/`pager-sum` 右对齐 ≤12px/`sort-ink` 排序列主色笔画且未排序时不得出现）并新增 `grid-sort.png`。`sort-ink` 不能按 `#3B82F6`±2 精确比对——10sp 表头字形抗锯齿后最饱和的采样点只到 `#326fd4`，改为蓝通道主导判据（`B>R+50 && B>G+30`，Outline 灰 `#475569` 及其向背景的淡出 B−R≤34 都进不来），且与未排序截图成对断言，恒真/恒假谓词都会失败。gofmt、`go test ./internal/... ./cmd/studio`、vet(amd64+386)、`themecheck` 30 项全绿，产物重建 |
| 09-22 | **【副本】** 实现 §10.2 遗留的 SelectBox 下拉键盘导航与边界定位，改写 `internal/ui/components/select_box.go`（新增 `theme.DropdownRowHeight` 32dp 与 `theme.Viewport`）。① **`active`（看哪一行）与 `Selected`（值）拆开**：一次 `gtx.Event(filters...)` 排空 8 个 `key.Filter`（Down/Up 移高亮、Home/End 跳首末、`NameReturn`/`NameEnter`/`NameSpace` 提交、Esc 原样收起），只有提交走 `choose()` 才触发 `OnChange`——方向键扫过一列连接名不能把每个都连一遍；Windows 主键盘回车上报 `NameReturn`、小键盘与合成键上报 `NameEnter`，两者必须都收。展开时 `active` 预置为当前值，`Close()` 复位 -1。② **边界定位做不到真正的翻转**：`layout.Context` 只有父级压下来的约束（工具栏那一行把 `Max.Y` 压成行高），组件无从知道自己离窗口底多远，翻转需要在 vendored `app` 层透出窗口原点，属改第三方分支、不在换肤阶段做。改为 `Shell.Layout` 每帧把根上下文（全仓库唯一拿到窗口像素的地方）写进 `th.Viewport`，弹层按「整窗高 − `StatusBarHeight`」收口，`Viewport` 零值（离屏夹具）按「不限」处理，够不到的部分交给 `gio.List` 行内滚动 + 方向键到底。`revealRange` 只在高亮真落到窗外时改 `Position.First`，否则每按一次方向键都会把该行钉到列表顶、整列抖动。③ **鼠标跟随踩到 Gio 的命中链断点**：最初在弹层外（`op.Record`/`op.Defer` 之前）用 `pointer.PassOp` 挂一块全区域收 `pointer.Move`，实测行内的 Move/Press 一律到不了；在 vendored `pointerQueue.hitTest` 里临时打印整棵命中树（area/bounds/tag/nodePass/next）后看清根因——`Router.collect` 遇到宏边界（`ops.TypeLoad`）会 `resetState()` 把命中链头重置回根区域（变换另由 `setTrans` 恢复），宏外登记的 tag 不是宏内行的祖先，`hitTest` 遇到第一个不透明命中区后只沿祖先链走、永远走不到链外兄弟。改为**复用行自己的 `Clickable`**：读 `Hovered()` 的**上升沿**（`wasHovered` 记电平）而不是电平，鼠标停驻不产事件，键盘移走高亮后不会被抢回；`Close()` 必须清空电平（收起后行的命中区消失、再也收不到 `Leave`，不清就卡在最后一行、下次展开追不上鼠标）；`Hovered()` 由 `Clicked()` 循环顺带刷新，故跟随判定要放在各行 `Layout` 之前才能同帧画出来；展开后补一帧 `op.InvalidateCmd`（行的命中区本次布局才登记，`Enter` 要等下一次 `Router.Frame` 才产）。附带好处是不再需要按坐标算行号，与 `List` 的 `Position.First/Offset` 无关。副作用记录：点在弹层行上的按下因同一条断链不会触发外层 pass-through 的 dismiss，正好符合「点列表内部不该收起菜单」。④ 闸门新增 `select_box_nav_test.go` 9 条 + 夹具 `pressKey`；`TestSelectBoxPopupScrollsToRevealActiveRow` 不断言精确 `Position.First`（`layout.List` 会在自己的 `Layout` 里改写它做末端对齐，实测期望 6 实得 5），改断「`First <= 11 < First+Count` 且 `Count < 12`」并配「视口未知时 12 行全铺、不滚动」的负对照。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 30 项全绿，`bash build.sh` 重建两份产物 |
| 09-22 | **【基线】** 授权后提交上一行挂着的基线改动，并修掉基线既有的 `cmd/themecheck` 亮色 FAIL。① 提交分两笔：`d4474d6`（四个交互缺陷 + 5 个新闸门测试 + vendored `os_windows.go`/`windows.go` 对齐，含把未跟踪的 `window_mode_windows.go`/`_test.go` 一并纳入跟踪——对齐后的 `os_windows.go` 引用 `windowStyle`/`windowModeCommand`，不带这两个文件则基线树编译不过）、`5b57320`（themecheck）。② 亮色 FAIL 的根因有两条，都不在交付产物里：`renderShell` 在 `applayout.NewShell()` **之前**调 `theme.SetMode(mode)`，而 `NewShell` 会构造 `settings.NewView()`，后者在 `applyRuntimeSettings()` 里按 `%APPDATA%\DBOpsStudio2026\app_settings.json` 的持久化偏好重设模式，于是「与本机偏好相反」的那一整轮渲染成另一套色板、五项一起 FAIL，**FAIL 落在深色还是亮色随跑工具的机器而变**（副本 `render(...)` 每轮布局前重设模式，所以副本从不复现）；`card` 采样点 (200,300) 量的其实是 `ColorSurfaceContainerLow` 面板底色，基线首页只有「快速开始」列表行的 `RoundedBackground` 用 `ColorSurfaceContainer`，故该点在两种模式下都必然差一档。改为 `NewShell` 之后 `SetMode` + 采样点 (500,340)，深浅各 5 项共 **10/10 PASS**（此前 6 FAIL 全部消除，那 6 项＝反向模式的 5 项加正向模式的 `card`）。改动只在 `cmd/themecheck`，基线两份产物哈希不变、未重建。③ 提交拓扑：`main` 退回 `origin/main`（`d1ba8e3`）以保持发布线与已交付产物一致，5 个提交放到新分支 `fix/ui-interaction-backport`，**全部未推送**；`.gitignore` 的构建缓存块由逐个列举改为 `.gocache*/`（`.gocache-quality/` 正是这样漏出来的），并忽略 `doc/fluent2.html`/`doc/vscode.html`（视觉稿只跟副本）。副本第〇节的回并流程同步改为「落基线新分支，不直接合 `main`」。 |
| 09-22 | **【副本】** 修正 SQL 查询自动补全浮层候选词「上对齐、要求上下垂直居中」：根因是 `widget.Label` 的盒高取字体 ascent+descent，墨迹只占基线以上 capHeight 那一段，于是「盒子居中」永远比「字居中」高 1~2px（离屏 `cmd/editorprobe` 复刻整条浮层链路，在 1.0/1.25/1.4/1.45/1.5 五档缩放下量得 `dev` 为 −0.5~−1.5px）。新增 `internal/ui/components/ink.go`：`CapHeightPx`（复用 `probeLineMetric` 的按字体/字号/DPI 缓存，实测「H」的墨水高度）、`InkCenterShift`（`baseline − (boxH−capH)/2`，纯函数便于证伪）、`InkCentered`（`op.Record` 包内容 + `op.Offset` 在回放前 Push、回放后立刻 Pop，只平移内容不改回报尺寸，故卡片与行带高度不变）。`layoutCompletionPopup` 在行循环外量一次 `capH`、每行的基线 `Flex` 套 `InkCentered`，右侧 10.5sp 类型说明随同一条基线一起移动。**没有复用 gvcode 的 `editor.InkShift()`**：它按编辑器整行行盒算、descent 与 CJK 回退字体共用，实测在候选行里过冲（`dev` 由 −1.5 翻成 +1.5~+3）。修正后五档缩放全部落在 ±0.5px 内（`op.Offset` 只能走整数像素，这是下限）；SelectBox 下拉行仍是盒居中，未一并改动。新增 `ink_test.go` 6 条守住符号约定与「量不到 capHeight 就不修正」的退化分支，`editorprobe` 改为直接调这两个 helper 复核真实链路。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 30 项全绿，`bash build.sh` 重建两份产物 |
| 09-22 | **【副本】** 修复「鼠标点击自动补全候选词没反应、字打不出来」：候选行的 `widget.Clickable` 在**按下**时执行 `key.FocusCmd` 把键盘焦点抢到自己身上（与 09-21「回车重复触发」同出一条 vendored 行为），而 `layoutEditor` 开头就有「编辑器失去焦点即 `Completion.visible=false`」的规则，于是按下那一帧之后浮层连同行的命中区一起被撤掉，Release 无处可落、`Clicked()` 永不成立。键盘 Tab/Enter 走 `processCompletionKeys`，完全不碰这条链路，所以现象是「键盘能选、鼠标点了没动静」。修法：`layoutCompletionPopup` 的行轮询循环顺带读 `clicks[i].Hovered()`，指针停在候选行上时在浮层布局末尾 `gtx.Execute(key.FocusCmd{Tag: &page.Editor})` 把焦点按回编辑器——命令按入队顺序在 `Router.Frame` 执行，本条排在行的抢占之后，故整次按下-松开浮层都存活，接受后直接可继续打字；没有改 vendored Gio，也没有放宽失焦收起规则（那会让浮层赖在界面上）。新增 `completion_click_test.go` 两条：`TestClickingCompletionRowInsertsCandidate`（按下→浮层仍在且焦点仍在编辑器→松开→文本变 `SELECT`、浮层收起、焦点仍在编辑器）与负对照 `TestPressOutsideCompletionPopupStillDismissesIt`（浮层外 300px 按下仍须收起且不改文本），共用 `newCompletionPopupHarness` 以真实 `input.Router` 逐帧驱动；首行可点坐标由 `revealRow` 用 `Move` 事件扫出而非写死——浮层锚在光标下，编辑器工作区在窗口里随侧栏/工具栏推移，硬编码几何一改布局即静默失效。逐条还原验证：去掉 `FocusCmd` 后第一条在「按下」断言处失败，第二条在两种实现下都通过（说明它守的是「修过头」那个方向）。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 30 项全绿，`bash build.sh` 重建两份产物。基线 `db_ops_studio` 同源存在该缺陷（同一份 vendored Gio 与同样的失焦收起规则），**回补需另行授权** |
| 09-22 | **【副本】** 修复 SQL 查询「显示所有标签」浮层「点条目只关菜单、不切页签」，并给条目加悬停高亮。根因是页签浮层的全屏收起监听排在浮层之后登记、又带 `pointer.PassOp`，于是条目上的按下同时落到收起逻辑：按下那一帧 `tabOverflowOpen=false`，下一帧条目命中区随浮层消失，Release 落空、`Clicked()` 永不成立。修法是把关闭改成**按矩形放行**：`layoutTabOverflow` 记下浮层本帧的宽高与上边（右边缘与视图右边缘对齐，故关闭判定时用页面自己的 `Max.X` 还原矩形），`processTabOverflowDismiss` 只对矩形外的按下收起，矩形内交给条目在松开那一帧收尾。不用 `Hovered()` 做闸门是为了连浮层卡片四角与行间的亚像素缝隙一起放行，也不依赖「按下前必须先有一次 Move」；不用 `Pressed()` 是因为按下后拖出弹层松手会把 `pressed` 永久挂住（见 3.9）。既有的 `TestTabOverflowItemClickIsNotBlockedByDismissTarget` 把 press+release 压在同一帧，恰好绕过这条时序，所以它一直是绿的——真实点击必跨帧，闸门 `newTabOverflowHarness` + `TestTabOverflowItemClickAcrossFramesSwitchesPage` 按「Move→帧、Press→帧、Release→帧」重放，并逐条还原验证：把 `inside()` 短路掉即在「按下」断言处失败。高亮：条目底色改由「当前页签 `SecondaryContainer` / 鼠标划过 `HoverControl` / 其余卡片底」三态决定，`Clickable.Layout` 先排空事件再调绘制回调，故绘制里读 `Hovered()` 就是本帧真值（与 `DataGrid` 行悬停同一写法）；浅色彩色板里 `HoverControl` 与 `SecondaryContainer` 同为 `#E2E8F0`，鼠标划过会把非当前条目染成「当前页签」的样子，故当前页签再补一条与 `DataGrid`/`SelectBox` 同 token 的 `ActiveBarWidth` 左侧品牌条来区分。夹具另需把页签 ID 换成确定值：`newPage` 用 `time.Now().UnixNano()` 生成，同组用例跑得快时几页撞成同一 ID，`switchPage` 只认第一个匹配，症状看着像「切错一格」（既有那条用例已就地规避过，本次是第二次踩到，故写进注释）。新增 `TestTabOverflowItemHoverReportsRow`（划入报悬停、不得串到邻行、移出后电平必须落下）。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 30 项全绿，`bash build.sh` 重建两份产物。基线 `db_ops_studio` 同源存在该缺陷（同一份页签浮层与同一条收起链路），**回补需另行授权** |
| 09-22 | **【副本】** 修复「数据库下拉库太多时显示不全、也无法滚动」并给选项行加悬停底色，改 `internal/ui/components/select_box.go` + `internal/ui/theme/size.go`。① **先证伪了「滚轮坏了」**：用真实 `input.Router` 逐帧把弹层展开、往选项行投 `pointer.Scroll`，`optionList.Position.First` 从 0 走到 6、反向回到 0，滚动链路本身是通的（滚轮落在卡片那 4dp 内边距上不算，只有行上有命中区）。② **真根因是弹层自己垂出窗口**：`popupLimit` 原先按「整窗高 − 状态栏」取高，可弹层顶部本来就在窗口往下 112dp 处（标题 40 + 页签 36 + 执行条 40 + 主框居中余量），400px 高的窗口里就会算出 376px 的弹层、底部超出窗口 88px——超出的那几行既画不出来也滚不到，症状正是「显示不全 + 无法滚动」。组件拿不到自己的窗口原点（见 3.10.1），所以把预留做成 token：新增 `theme.DropdownAnchorReserve` 132dp（逐点核对过所有长列表落点：SQL 查询/API 工具栏 ≈110~112dp，MSSQL/Oracle/SSH profiler ≈76dp，`Shell.layoutBody` 是横向 Flex、模块视图上方没有纵向堆叠，故按 dp 估成立且与 DPI 无关）。③ **收口改成两项一起算**：`min(视口剩余高, theme.DropdownMaxRows 16 行)`、下限一行高。只按行数收口矮窗口照样垂出窗口，只按窗口收口则 40 个库名会铺满一整屏把工作台盖住；`Viewport` 零值（离屏夹具）仍按「不限」，避免夹具里凭空缩列。④ **悬停档换成语义正确的 token**：行底色/墨色抽成 `optionVisual(selected, hovered)` 三档，悬停从 `SurfaceContainerHighest`（那是「嵌套浮层」的容器色，指弹层本身而非其中一行，用它时高亮行与卡片内边距糊成一片）改成 `HoverControl`，与 `DataGrid` 行悬停、页签浮层同档；左侧 3dp 品牌条保留。⑤ 闸门新增 `select_box_popup_test.go` 三条：几何（40 个库名 × 三种窗口高，断言可视行数与「`(Count−1)×行高 + 2×内边距 ≤ 可用高`」，修复前该式实测 360 > 244 直接失败；`Count` 含半行所以不能当高度用）、滚轮（划过选项行能把最后一行滚进可视区、弹层不收起、反向滚回 `First=0 && Offset=0`）、配色（两档色板下断言悬停与相邻行底的最大通道差 ≥16、三档底色与三档墨色两两不等；**不能拿行底与卡片底比**，浅色板只差 6 个通道，而行是满宽绘制的，眼睛比的是相邻行）。`select_box_nav_test.go` 里按旧公式写的算术注释一并更正。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 30 项全绿，`bash build.sh` 重建两份产物。真正的「往下放不下就往上翻」仍需在 vendored `app` 层透出窗口原点，不在换肤阶段做。基线 `db_ops_studio` 同源存在该缺陷（同一份 `select_box.go`），**回补需另行授权** |
| 09-22 | **【副本】** SQL 查询结果框改为「按需出现 + 可收起」，改 `internal/modules/sql_query/view.go`。① **新建页不再画一条空结果框**：`layoutEditorAndResult` 在 `QueryPage.resultActivated()` 为假时只排编辑器，分隔条与其 ±15px 拖动命中区一起不注册（留着就是在编辑器中间横一条拖不出任何东西的带子）。激活判据取「页内有状态可看」（`page.Status != ""`）而非新增「已跑过查询」布尔量——执行中/成功/失败/导出提示/生成建表语句/加载源码六条路径都写 `Status`，加字段会漏掉后几条只报状态不落结果的，界面上就会出现「跑了东西但什么都看不到」。② **导出右侧新增「收起 / 展开」按钮**（`resultCollapse`，Tonal 纯文本，与对象资源管理器的 `schemaCollapse` 同一族）：收起只折掉表格与「共 N 行 \| 耗时」状态条，头部条带留在窗口底部，否则展开入口跟着一起消失。为此把条带从 `layoutResult` 抽成 `layoutResultBand` 供两条路径复用，「结果集 N (x 行)」标签的刷新也一并搬进去（留在 `layoutResult` 里收起态就不更新行数）。③ 收起不动数据也不动 `splitterValue`，展开回到上次拖出的比例；查询完成**不**自动展开（用户收起来就是为了腾编辑器空间，弹回去等于替他做决定，行数由条带标签回报）。④ 闸门新增 `result_panel_test.go`：真实 `input.Router` 驱动整模块、扫指针命中点判定那块界面在不在，三条用例（新建页点不到导出、收起后条带下移且展开按钮仍可点、隐藏后分隔带拖不动）逐条做过还原验证——把隐藏/收起分支短路掉，对应断言立刻失败。两处假绿写法已记进 6.3.2：控件不再被布局时 `gesture.Click` 的悬停电平会残留，不能用 `Hovered()` 判「不在了」；拖动断言每轮必须把比例拨回同一已知值，否则撞上 520dp 编辑器上限后「值没变」其实是「不能再变」。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 30 项全绿，`bash build.sh` 重建两份产物；`module-query.png` 复核新建页已是整块编辑器。基线 `db_ops_studio` 同源，**回补需另行授权** |
| 09-22 | **【副本】** SQL 查询去掉默认页签、允许关掉最后一个页签，改 `internal/modules/sql_query/view.go` + `internal/ui/components/chip.go`。① `NewView()` 不再 `newPage("Query1.sql")`；`currentPage()` 在空列表上**返回 nil 而不是就地建页**（旧行为让「关掉最后一个页签」立刻被自己补回来，看着像关闭按钮坏了），`closePage` 里的补页分支一并删掉；由此逐个给 `runQuery`/`formatSQL`/`exportResult`/`applyDatabaseContext`/两个 SelectBox 的 `OnChange`/结果集与执行消息页签的 `OnClick` 加判空（`profileForPage`、`executionSQLText`、`syncEnvironmentSelection`、`syncDatabaseOptions`、`processEditorShortcuts` 本就容忍 nil）。② 空态主区＝页签栏 + 整块 `ColorSurface` 背景（`layoutEmptyEditorArea`），执行条与编辑器不排版，`TabOverflow` 箭头也不注册（点它只会开一张空卡片）；不放提示文字，「+」就在正上方。③ **踩到的真坑是判空时机**：页签的「×」长在 `layoutToolbar` 里，关掉最后一个页签发生在本帧中途，右侧列若在排版前一次性选分支，下一行就会拿着已消失的页签去排版，实测在 `layoutSQLToolbar` 里 nil 解引用当场崩；改成每行各自 `if len(v.pages) == 0` 才成立。`layoutEditor` 的 `defer recover` 里原本又调一次 `v.currentPage().Editor.Text()`（nil 时会在崩溃日志里再崩一次），把 page 提到函数开头复用。④ 闸门新增 `empty_state_test.go` 三条（空态、点「+」回到有页签态、关掉唯一页签后不再长页），负对照只用从未被划过的控件（划过之后的「×」不能拿 `Hovered()` 判存在，见 6.3.2）；四处还原验证：恢复 `closePage` 补页 → 第三条失败，恢复 `NewView` 默认页签 → 三条全失败，去掉逐行判空 → 第三条当场 nil 崩溃。组件侧为测试开 `Chip.Clicked()`/`Chip.CloseClicked()`（与 `Button.Clicked()` 同约定），既有夹具统一改走新的 `newTestView()`（`NewView()` + 一页），空态用例直接用 `NewView()`。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 30 项全绿，`bash build.sh` 重建两份产物；`module-query.png` 复核空态只剩「+」。基线 `db_ops_studio` 同源，**回补需另行授权** |
| 09-22 | **【副本】** 统一「可选条目」的悬停底色与选中主题色（要求原文：程序里所有的下拉框内容、多选内容等，鼠标滑动经过都要有背景颜色，选中的颜色要和主题色保持一致）。新增 `components.OptionVisual(selected, hovered)` 与 `components.OptionBar`（`internal/ui/components/background.go`），把散在 11 个文件里的行配色收成一份判定：静止 `SurfaceContainerLow`+`OnSurfaceVariant`、悬停 `HoverControl`+`OnSurface`、选中 `PrimaryContainer`+`OnPrimaryContainer`。**两处根因**：① 原先多处拿 `SecondaryContainer` 当选中底，而它在浅色板的取值就是 `#E2E8F0`，与悬停档 `HoverControl` 同一个十六进制——「选中」与「划过」天生长一样，且各模块在中性色与主色之间漂移；② 补全浮层、Schema 右键菜单、两张跟踪表的导出菜单的行直接以宿主卡片色 `SurfaceContainerHigh` 铺底（与悬停档只差 6/5/3 个通道），SFTP 文件行更彻底——与所在卡片同为 `SurfaceContainer`（差 0 通道、整条隐没），悬停档还借用 `SurfaceContainerHighest`（只比卡片暗 18/13/10）；鼠标划过等于没画，故把静止档统一降一级到 `SurfaceContainerLow`（不动 `HoverControl` 本身：它同时是标题栏按钮的悬停底，加强会连带改窗口按钮手感）。**改到的站点**：下拉候选行、SQL 补全候选、「显示所有标签」溢出条目、对象浏览器右键菜单、对象树节点（活动节点仍按 token 清单走 `PrimarySubtle`）、MSSQL/Oracle 导出菜单与详情页签、首页快捷卡、设置中心主题卡与 SSH 终端背景卡、设置中心强调色卡、API 收藏行与历史行、SFTP 文件行、左侧导航项（原 `SurfaceContainer` 与栏底 `SurfaceContainerLow` 只差 14/10/9 通道）、`ButtonText`/`ButtonTonal` 的悬停底。**一处例外**：强调色卡整块底就是那个强调色，铺悬停灰等于把样本盖掉，所以它的划过反馈走描边提亮（`OutlineVariant`→`OnSurface`；原型同一处是 `hover:scale-105`，Gio 没有可用的缩放变换，颜色是唯一表达通道）。**色板一处改动**：浅色 `PrimaryContainer` 由 blue-100(`#DBEAFE`) 提到 blue-200(`#BFDBFE`)，选中与悬停两档从差 14 个色阶单位拉到 35；`OnPrimaryContainer`(#1E40AF) 在其上仍有 6.1:1，过 WCAG AA；深色板取值不动。**刻意未改**：Filled 按钮的悬停（浅/深两板 `PrimarySolid` 同为 `#2563EB`，要造一档就得凭空发明 hex，与 token 清单冲突）、`material.CheckBox`（vendored 组件自己按 `Hovered() \|\| Focused()` 给圆圈染色）、API 的 KV 表单行（嵌着输入框，铺悬停底会被误读成整行可点）、`Chip` 选中时显式让开悬停档（已有 `PrimarySubtle` 底 + 主色描边 + 主色字，再叠一层灰就把「当前页」唯一的标识盖掉）以及 DataGrid **表头**点击区（只给 `CursorPointer` 不铺底：表头带本身是 `SurfaceContainerLow`，铺 `HoverControl` 会与「已排序列的主色」抢视线）。**闸门**：`select_box_popup_test.go` 的旧配色断言换成 `TestOptionVisualRowsDistinguishable`（两套色板下三档底色两两 ≥16 通道、三档墨色两两不等）与 `TestOptionVisualSelectedIsThemePrimary`（选中档必须等于 `PrimaryContainer` 且**不等于** `SecondaryContainer`）；`cmd/themecheck` 新增 `dropdownLadderShots`——给 headless 窗口挂一个进程内 `input.Router` 合成 `pointer.Move`，把展开后的下拉真渲染成像素，再采行右端空白断静止/悬停/选中三档与「换行后上一行退档」，深浅各 5 项、断言 30→40，坐标全部由 `InputHeight`/`DropdownRowHeight`/`Pad4` 推出（`unit.Metric{}` 下 1px==1dp），机制见新增的 3.12。逐条还原验证：把 `layoutOption` 的 `hovered` 短路成 `false` 后浅/深正好 4 项 FAIL（`row-hover`、`row-follow`），证实这几条咬住的是悬停链路而不是碰巧通过。第一版闸门曾断「指针移出弹层后底色退回静止档」而 FAIL——下拉的底色跟的是 `active`（高亮行），高亮行在指针移开后按设计留在原地（原生下拉同此语义，`Enter` 落定的也必须是画出来的那一行），故改成断「底色跟着指针换到新行、且上一行退档」，产品代码未动。`cmd/editorprobe` 的行带参照色一并改走 `OptionVisual`，全仓库已无任何绘制点引用 `ColorSecondaryContainer`。文档同步 3.5.1（新增）/3.6/3.10.1/3.12（新增）/8.3/10.3。业务逻辑零侵入：改动全部落在 `Layout` 的取色分支与常量引用上。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 40 项全绿，`bash build.sh` 重建两份产物。基线 `db_ops_studio` 同源存在这些不一致，**回补需另行授权** |
| 09-22 | **【副本】** 查清「整个界面有点不清晰、文字发虚边缘糊」（实机环境：单屏 100%）的真根因并修掉。① **先证伪自己提的假设**：把 44 处 `.5sp` 字号改成整数后 `themecheck` 五张 PNG 的 md5 一字不变——`widget/label.go` 用 `fixed.I(gtx.Sp(size))` 取字号，`unit` 层的 `Sp()` 是 `math.Round(PxPerSp × v)`，100% 屏下 `10.5sp` 与 `11sp` 本来就落在同一批像素上，「整数化」对界面文字零作用，那套改动已全部回退。② **真根因在密度**：`Shell.Layout` 过去把 `UIScale × Density` 一并乘进 `PxPerSp`，紧凑档的 0.92 让整条字号阶梯集体掉一档（`FontTable 11.5sp` 12px→11px、编辑器 `12.5sp` 13px→12px、`FontNavLabel 9sp` 9px→8px），而 §3.8 的皮肤迁移会把老安装强制写成 `compact`，所以每台升级过的机器都在跑降档字号；实测每字有墨像素少 15%~20%、实心墨占比 2.4%→1.0%。③ **改法**：新增 `theme.ScaleMetrics`，`PxPerDp *= UIScale × Density`、`PxPerSp *= UIScale`，即「行更密、字不变」（与 VS Code 的密度语义一致）；整窗真像素 A/B 复核，导航栏/对象面板/顶底栏/状态栏墨量 +5.1%/+3.7%/+15.3%/+12.4%，无新增裁切（导航「Oracle跟踪」改动前后同样截断为「Ora跟踪」）。④ **顺手挖出的闸门盲区**：headless 渲染用零值 `unit.Metric{}`，而 `0 × 任意因子` 仍是 0、再由 `nonZero()` 兜回 1，于是 `themecheck`/`editorprobe` 里所有缩放与密度偏好都不生效，这条缺陷因此长期隐形；要复现缩放相关行为必须显式写 `Metric{PxPerDp: 1, PxPerSp: 1}`，已记进 §3.9。⑤ **量化过但决定不动的三条**：把浅色板次要墨色从 `#475569` 压到 `#0F172A`（Δ墨底 451→670）实心墨占比反而由 0.9% 降到 0.4%，只涨对比不涨锐度；`font.Medium`(Weight 100) 在系统字体集里没有对应字面，渲染与 Regular 逐像素相同，字重不是可用杠杆；深/浅两板的文字锐度不可横向比较（同 50% 覆盖，浅底深字回读约 27%、深底浅字约 73%，线性空间合成所致）。⑥ **闸门**：新增 `internal/ui/theme/preferences_test.go`，`TestScaleMetricsKeepsFontLadder` 断四种偏好组合下 `11.5sp` 必须落 12px（缩放 1.25 档落 14px）、`TestScaleMetricsKeepsZeroMetric` 断零值度量不被乘成非零；一次性测量夹具 `cmd/textprobe` 用完即删，不进仓库。剩下的清晰杠杆只有「每字拿到更多像素」：把字号阶梯整体抬一档（代价是横向占用与 1:1 原型偏离）或把界面缩放拖到 1.25（实测等价于 12px→14px，实心墨 2.4%→10.3%），两者都留作验收后的备选；**实机验收已通过（2026-09-22）：发虚消失、行高仍紧凑，这两条路都不必走**。Per-Monitor V2 DPI 感知（`os_windows.go` 目前只 `SetProcessDPIAware`）在 100% 单屏上零收益，只对其它机器有意义，暂未动。另修一处 hygiene：上一轮实验在 13 个 `.go` 文件里留下 CRLF，`core.autocrlf` 把差异掩成 clean 而 `gofmt -l` 整文件报花，已统一回 LF。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 40 项全绿。基线 `db_ops_studio` 同源存在该缺陷（同一份 `Shell.Layout` 乘算），**回补需另行授权** |
| 09-22 | **【副本】** 对 8 张「改动前 / 改动后」成对截图做像素级比对，只记录结论、**产品代码零改动**（用户决定「暂不修改」）。① **确认收益**：首页快捷卡副标题、设置中心表单三档墨色、SSH/格式化/Oracle 的占位文字全部由灰泥状变笔画可分；`PxPerDp` 未动，所以两列的间距、控件高度、卡片尺寸逐像素一致，这条修复不改任何布局几何。② **纠正比对前提**：成对截图的「上排」是更早的副本构建，除字号还带着「默认页签 / 常驻结果框 / 无收藏星标」三处功能差异（§十一 09-22 前三条），不能都记到清晰度头上——已把这条判据写进 §10.3。③ **发现一处真回归并定位到行**：MSSQL 跟踪筛选行在窗口宽 ≈1235px 时「全库事件」下拉被行尾「☑ 滚屏」复选框压住，最大化到 1920px 不复现；根因是 `layoutFilters` 用 `Flexed(1)` 装 11 个 chip + 下拉、`Rigid` 装复选框，而下拉的 `Width = unit.Dp(120)` 在 `select_box.go` 落成 `Constraints.Min.X`，**Min 约束在空间不足时不收缩**，chip 总宽一超额度就横过去盖人。属既有脆弱布局被 +1px 字宽（每 chip 2~4px、合计约 +30px）推过临界点，不是新缺陷；动手方案（折行为主、横向滚动为退路）与代价一并记进 §10.2。④ **三处只是变紧、未重叠**：Oracle 模式下拉文案贴上箭头（6dp 缝被吃掉）、Oracle 搜索占位提前截断、API 工具栏 `USER-2026123A…` 与「0 bytes」提前省略，均只在非最大化窗口显形。⑤ 本轮取证方式留档：一次性 Go 夹具（`image/png` 解码 + 最近邻放大 + 按行统计墨色列数定位 UI 带）在临时目录运行，不进仓库——`themecheck` 的 headless 截图按 1px/dp 量，验不出这类真实缩放下的横向溢出（见 §3.9 盲区一条） |
| 09-22 | **【副本】** 实现 §10.2 里那条「MSSQL 跟踪筛选行窄窗口折行」（同日早些时候记为「经决定暂不修改」，据实机比对结论转为动手，机制见新增的 3.14）。① 新增可复用原语 `internal/ui/components/wrap.go`：`NaturalWidths` 在**无界约束**下量每个控件的自然宽度，测量上下文取 `gtx.Disabled()` 并换一条 scratch `op.Ops`——禁用事件源后 `Event()` 恒不返回、`Execute()` 空转、`Focused()` 恒假，于是既不会吃掉本帧的按下-抬起，也不会翻转 chip/复选框的状态；不用宏回放（`op.Record`+`CallOp`）是因为 `SelectBox.Layout` 自己就用它画弹层，回放会把指针收集器的节点链重置回根区域。`PackRows` 贪心装箱返回每行的控件数，`avail <= 0`（额度未知，如离屏渲染）时退成单行＝折行之前的行为；曾误写成返回 `[0]` 把控件全部丢掉，被自己的表驱动用例抓住。② 接线：`layoutFilters` 拆成 `planFilters`（量一次、装箱、算带高）+ 排版一次，`avail` 按 `gio.Flex` 自己的算法算而不是估——整条额度 − 左右 `Pad12` − `Rigid` 复选框的自然宽度 − 预留的 `filterColGap`（`SpaceBetween` 在此插间隙，不给会让下拉贴上复选框），剩下原样下发给 `Flexed(1)`，故「每行之和 ≤ 额度」成立后结构上不可能再重叠；带高单行仍是 `ButtonHeightMini+Pad12`（34dp），每多一行加 `InputHeight+filterRowGap`。删掉只此一处使用的 `chipChild`。③ 每个闭包一帧走两遍，`filterWidgets` 因此必须可重入（`v.TargetDB.Width = unit.Dp(120)` 是幂等赋值，留着；往里塞计数器或消费事件就是 bug）。④ 闸门：`wrap_test.go` 5 条（装箱表驱动、`avail` 1..700 全扫断「不丢控件且每行塞得下」、测量额度与父约束无关、测量不偷点击、测量不双翻布尔）+ `mssql_profiler/filter_layout_test.go` 3 条（700→2400 逐 10px 扫窗口宽断 `avail > 0`／每行不越额度／控件总数不变／窄窗口确实折行，带高随行数线性增长，三次排版零 `OnClick`）。两条活性闸门做过还原验证：把 `gtx.Disabled()` 换成 `gtx` 后，第一条曾因「判不出哪一轮是测量」而假绿，改成按 op 流指针认路（`gtx.Ops != &h.ops`）、第二条改成帧首先记布尔初值，此后两条都如期失败。⑤ 顺带确认另外三处「只是变紧」不是同一病因：Oracle 模式下拉与搜索框、API 工具栏的资产名与「0 bytes」都在自己的盒模型里按 `MaxLines=1` 省略号截断，容器完整、不重叠，逐项加宽度特例只会与 token 清单打架，故不动。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 40 项全绿，`bash build.sh` 重建两份产物。基线 `db_ops_studio` 同源存在该重叠，**回补需另行授权** |
| 09-22 | **【副本】** 动作控件点击后把键盘焦点**归还**上一个持焦的文本控件，改 `internal/ui/components/button.go` 等七处（机制见新增的 3.13）。旧行为是「消费点击那一帧清空焦点」——那是为修「回车重复触发页签」加的，副作用是点一次执行/停止/导出后 F5、Ctrl+Space 全无接收者（F5 在 `sql_query` 是按 `key.Filter{Focus: &page.Editor}` 过滤的），要再点一次编辑器才恢复。不改 vendored `Clickable`（去掉按下那次 `FocusCmd` 会连带改变指针派发，见 09-21 那条），Gio 也不暴露上一焦点标签，于是在副本内自己记一份：包级 `focusHome event.Tag` + 导出的 `KeepFocusHome(gtx, tag)`（**只在 `gtx.Focused(tag)` 为真那帧改写**；`Focused` 读上一帧状态，所以同帧内谁先排版无关），`releaseClickFocus` 改成 `FocusCmd{Tag: focusHome}`，从未登记过时为 `nil`＝等价旧行为。登记点五处：`SingleLineEditor`（一处覆盖所有 `TextField` 与单行编辑器）、`sql_query.layoutEditor`、`api_client.layoutEditorBox`、`format.layoutEditor`、`ssh_terminal.handlePointer`，后四处是多行/终端编辑器、不是 `components` 的控件，只能各自显式登记。DataGrid 的 `gridTag`（只接 Ctrl+C）与 `SelectBox` 的 `focusTag` 刻意不登记：归还给它们等于让 F5/Ctrl+Space 失效，而它们没有「按下去继续输入」的语义。按钮按下那帧焦点在按钮上、输入框的登记自动跳过，标签因此停在「最后一次真正持焦的那个」，正是抬起时要归还的对象；目标消失时路由器自己收回焦点，无需清理，变量只在渲染线程读写故不加锁。闸门 `focus_home_test.go` 2 条走真实 `input.Router`：①两个输入框排队、焦点给后者，点过按钮后断言焦点回第二个输入框且不在按钮上；②无焦点输入框排在持焦者**之后**，断言归还目标没被它刷掉。两处还原验证：`FocusCmd{Tag: nil}` 退回旧行为 → ①失败；去掉 `KeepFocusHome` 的持焦判据 → ②失败（此条要求 bystander 排在后面，第一版排在前面时是假绿）。gofmt、全量 test、vet(amd64+386)、`themecheck` 40 项、`bash build.sh` 全绿。基线同源存在该次优行为，**回补需另行授权** |
| 09-22 | **【副本】** 针对「内存占用过高、SQL 查询后大概翻倍」做两件事（机制见新增的 3.15 与 3.16）。① **先加取证、不动业务**：新增 `internal/diagnostics/runtime_log.go`（与 `schema-browser.log` 同一套按域懒初始化的形状），`Shell` 的 2 秒采样 goroutine 除刷新状态栏外，再往 `%APPDATA%\DBOpsStudio2026\runtime-mem.log` 写一行 `heap/inuse/heapSys/idle/sys/nextGC/objs/totalAlloc/stackSys + gc num/pause/gogc/memlimit + goroutines`，并把状态栏那个数读的是 `HeapAlloc`（含未回收垃圾）、不是工作集这件事写明。存活字节归属只能由 UI 线程算（页签表/事件表只受布局线程保护），故新增 `MemoryView`（`MemoryReport() string`）由 `Shell.Layout` 每 2 秒收一次、经 `atomic.Value` 交给采样 goroutine：`sql_query` 报页签/结果行/列/结果文本/网格文本/补全实体字段/树行/着色 token，`mssql_profiler` 报事件文本＋**去重索引钉住的键文本字节**（`eventKey` 里含整条 SQL）＋环形队列驻留，`oracle_profiler` 报事件/网格文本。计入而不改行为：`QueryPage.ResultBytes` 在 `applyResult` 已有遍历里顺带累加，`DataGrid.TextBytes`/`Engine.MemStat`/`RingBuffer.RetainedBytes` 全为纯读；顺带量化到两处口径——结果集与网格共用同一批字符串（`append([]string{idx}, line…)` 只复制切片头，故「结果文本≈网格文本」是预期），以及 `RingBuffer.Pop` 只挪 `head` 不清槽位、已消费事件的文本仍被数组钉住。同时确认全仓库没有 `SetGCPercent`/`SetMemoryLimit`/`GOGC`/`GODEBUG`，go1.20 的 `runtime/debug` 也没有读回接口，故日志两列直接读环境变量。② **修掉今天自己引进的每帧开销**：3.14 的折行是每帧把 11 个控件按无限宽度量两遍，流式跟踪页每秒三十帧白烧 CPU；现在 `planFilters` 先算 `filterWrapKey`（主题指针 + `Min.X`/`Max.X` + `PxPerDp`/`PxPerSp` + 10 个 chip 文本与选中态 + 目标库文本 + 滚屏态），键不变就复用 `filterPlan`，`chipOrder [filterChipCount]*components.Chip` 让「取指纹」和「建闭包」共用一份清单（第 11 个 chip 忘了改常量会在编译期报错）。③ **闸门**：`TestPlanFiltersCachesMeasurement`（5 帧同输入仍只量 1 次；改 chip 文本/目标库文本/窗口宽度各恰好多量一次）、`TestSnapshotMemoryAttribution`（三个大 holder 必须在串里、未实现 `MemoryView` 的模块不得出现）、`TestSampleRuntimeMemoryWritesLine`（这行真的落盘且字段齐全）、`TestRingRetainedBytesCoversHeldSlots`（`Pop` 不回落、覆盖才回落、被拒 `Push` 不改计数）；`TestShellLayoutSmoke` 顺带在空引擎/空结果集下把三个 `MemoryReport` 各跑一遍（采样挂在定时器上，panic 会带走整个应用）。④ **仍未动的是结论**：两大驻留（去重索引按整条 SQL 建键、结果集无行数上限且被双存）在冻结基线里字节相同，不是 Phase 6 引入；要把它们压进 500MB 需要动业务逻辑（结果集上限＋流式导出、去重索引改有界 LRU 并在停止会话时清空、`SetGCPercent`/`SetMemoryLimit`、视口内的 SQL 着色），**等这份日志的实际数字出来并另行确认后再做**。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 全绿，`bash build.sh` 重建两份产物（新哈希见第九节） |
| 09-22 | **【副本】** 按 `runtime-mem.log` 第一次实机读数做「③补取证 + ④去重复」（机制见新增的 3.17）。**读数结论**：`结果行26165 列169` 那次查询稳态 `heap=406.7MB idle=13.5MB nextGC=442.2MB gc num=18`，此后 12 个采样点零增长——不是 GC 平台期（`heap` 已贴着 `nextGC`，几乎全是活对象，调 `SetGCPercent`/`SetMemoryLimit` 无效）、不是泄漏、跟踪模块全程 0B（原计划「去重索引改有界 LRU」对本场景无收益，划掉）；任务管理器对的是 `sys=484.7MB`，离 500MB 线只差 15MB。④ **去重复**：442 万格里文本只 15.1MB，另两份「每格 16 字节」的切片头才是大头——用 stdlib 同形状探针实测「第一份 `[][]string` 115.5MB、加第二份 `[]Row` 再 +78.2MB 而对象数几乎不涨」。`applyResult` 从此不把 `rs.Rows` 留在 `page.Result`（全仓库只从它读过 `len()`），行数改记 `QueryPage.ResultRows`，状态栏「共 N 行」、页签标题、取证串三处跟着改；`snapshotExportPage` 由逐行 `append` 复制改成 `append([]Row(nil), …)` 浅拷贝（单元格与徽标切片共用、行结构各一份），导出大结果集时不再瞬时多要一份 78MB。③ **补取证**：`diagnostics.WriteHeapProfile` 落 `heap-up<N>s-<M>mb.pprof`（`go tool pprof -top` 可读），`Shell.writeHeapProfileIfNeeded` 的闸是「越过 128MB 落第一份、之后每比上一份涨一半再落、一次运行封顶三份」；自动路径由 `EnableHeapProfiles()` 控制且只有 `cmd/studio` 调用——一次 `go test` 曾因十几个 `NewShell()` 各起采样器往用户目录丢了 27 个画像文件，这个闸就是被那次逼出来的；`MemoryReport` 另补 `补全文本`（`completionCatalog.textBytes`，按存储布局三个 map 的键与前两者共享，故不重复计入）。⑤ **仍未动**：结果集行数上限＋流式导出（唯一能控量级的手段，会改变可见行为，要先定产品口径）、视口内 SQL 着色；归属仍差约 160MB，等下一轮画像（怀疑驱动接收缓冲与每连接缓冲区，`totalAlloc=1.3GB` 说明整条查询流过一吉多字节）。闸门 4 条：`TestApplyResultStoresCellsOnce`、`TestSnapshotExportPageSharesCellSlices`（两头都锁：表头必须共用、行数组必须各一份）、`TestWriteHeapProfileIfNeededIsGated`（六步表驱动并断文件非空）、`TestHeapProfilesOffByDefault`。gofmt、全量 test、vet(amd64+386)、`themecheck` 全绿。两份产物均已含本节改动（x64 31,262,208 字节、x86 23,670,272 字节，见第九节）；13:37 那份 `runtime-mem.log` 由**旧 x86** 写的，它不会落堆画像，下一轮取证必须换成新产物重跑 |
| 09-22 | **【副本】** 补掉自适应列宽内容指纹的**等长替换盲区**，改 `internal/ui/components/datagrid.go` 的 `autoSignature`。旧实现对每个采样单元格只 `mix(uint64(len(cell)))`，所以「20 个 `M` 换成 20 个 `i`」（字节数相同、字形宽窄差几倍）不触发重测，列宽长期停在旧值；文档原先记的「8 位数字换 8 位汉字」其实已被字节长度差捕获，真正的盲区是等字节长的拉丁/符号替换——这条正是 §10.2 那条欠账描述失效的地方。现改为字节值也逐个混入，并保留每格 `mix(len)` 前置，使跨行拼接的 `["ab","c"]` 与 `["a","bc"]` 不撞值；列标题、`MaxWidth`、`Mono`、`Heat` 的混合照旧。代价是每轮多一趟纯字节扫描（采样上限与 4000 次排版预算的分摊都不变），比排版文本便宜约三个数量级，而漏测的代价是列宽偏窄一档。闸门：`TestAutoWidthRecalculationTrigger` 的「等长替换」期望由 `false` 改 `true`，新增 `TestAutoColumnRemeasuresEqualLengthContent`（20×`M` vs 20×`i`，断两档宽度都严格落在 `[ColumnMinWidth, ColumnMaxWidth]` 之内，这样断的是「重测发生了」而不是「夹取生效了」），`datagrid_autofit_test.go` 13→14 条。gofmt、全量 test、vet(amd64+386)、`themecheck` 40 项、`bash build.sh` 全绿。基线同源，**回补需另行授权** |
| 09-22 | **【副本】** 第二轮取证：3.17 的堆画像把「对不上的 160MB」结清，**答案不是数据库驱动，是字体回退**（机制、探针数字与取舍全部写在新增的 3.18；本轮**只取证与改文档，未动一行代码**）。① **④ 的效果被实测确认**：同一条 `结果行26165 列169` 的查询，稳态 `heap` 406.7→324.7MB、`objs` 1,618,985→1,199,024（−42 万，正是少一份行索引），`结果文本` 仍是 15.1MB。② **画像点名**：`go tool pprof -top/-peek` 显示 412MB 那次采样里 `fontscan.loadFromDisk → font.ParseTTC → api/font.NewFont` 一条链占 110.20MB（59.8%，其中 `ParseGlyf` 64.29MB、`loader.RawTable` 44.89MB），`appendCurrentRow` 61.92MB，帧资源约 9MB——加上归属日志自报的 15.1MB 文本，账全平，没有第三种隐藏持有者。③ **根因在依赖侧的形状**：go-text v0.1.1 里 `ParseTTC` 对集合内每个面都调 `NewFont`，而 `NewFont` 一次性解析整张 `glyf`；`footprint.loadFromDisk` 只要一个面却把整个文件读完。临时探针（跑真实 `fontscan` 路径，用完即删，不入库）量到 `msyh.ttc` 18.8MB→73.5MB、`simsun.ttc` 17.5MB→69.5MB、`msyhbd.ttc` 16.1MB→67.6MB，且「只留 1 个面」与「留全部面」存活字节相同。④ **可回收的那一份**：编辑器字族 `Consolas` 无汉字，回退到 SimSun → 第二个 17.5MB 集合，实测 +34.7MB；把 CJK 族追加进 `theme.CurrentEditorFont()` 后同一探针增量 0（拉丁仍 Consolas，汉字换成已驻留的雅黑），但这是**可见字形变更**（宋体→雅黑），需授权后再改，且两处 `"monospace"` 与 `sql_highlight.go` 写死的 `"Consolas"` 要一起收口，否则省下的又被要回。⑤ **改口径的一条**：`sys` 跟的是瞬时峰值不是稳态——本轮稳态降了 82MB，`sys` 却从 484.7 涨到 **544.0MB**，因为执行期峰值 `inuse=502.3MB` 把 `heapSys` 顶到 515.5MB 且 `idle=117.7MB` 在 54 秒内没还给系统；3.16 那句「`SetGCPercent` 无效」据此限定为只对稳态成立。要回 500MB 以下只剩削峰（⑤ 行数上限＋流式导出）或让 GC 更早收两条路，**都要另行授权**；另需一次「静置几分钟看 `idle` 是否归还」的实机复核（本轮日志太短判不了）。§3.16/3.17/§10.3 三处结论跟着收了口 |
| 09-22 | **【副本】** 经授权落地 3.18 里那笔「纯浪费」的字体回退：**只加兜底、不换字族**，预期回收 ~35MB。新增 `theme.TypefaceWithCJKFallback(family)`（只追加、不替换、可重复调用；追加的名字固定为 `Microsoft YaHei UI`，因为 `"Microsoft YaHei"` 会落到 msyh.ttc 第 0 面、同一集合再解析一遍 +36.8MB，比省下的更多），四个取用口收进来：`theme.CurrentEditorFont()`（DataGrid 单元格、热力格、SQL 编辑器、补全浮层、api_client、format 全走这里）、mssql/oracle 跟踪详情面板的 `"monospace"`、`ssh_terminal.effectiveTerminalFont()`，以及顺带把 `sql_highlight.go` 写死的 `font.Font{Typeface: "Consolas"}` 改成 `theme.CurrentEditorFont()`——那是一个既有的量/画不一致（用户改编辑器字体后高亮层仍按 Consolas 量宽）。`app_settings.json` 存的仍是用户原值，兜底只在取用时加，往返不叠加。第二轮探针（同 `fontscan` 路径，用完即删）另外证成两件事：generic 族打头时追加具体族仍然有效（`monospace, Microsoft YaHei UI` → 汉字 msyh.ttc#1、拉丁留在 DejaVu，所以两处详情面板不必换字族），以及「只留 1 个面」与「留全部面」存活字节相同——省钱的唯一办法是让查询命中**已经驻留的那个面**，不是少用字体。可见变化只有一处：编辑器/结果集/终端里的汉字从宋体变雅黑（全角宽度不变）。闸门 `TestTypefaceWithCJKFallback`（五条表驱动 + 一条设置往返）；gofmt、全量 test、vet(amd64+386)、`themecheck` 40 项全绿，`bash build.sh` 两份产物一起重建（x64 `31,224,320` / x86 `23,671,296` 字节，见第九节）。基线同源，**回补需另行授权** |
| 09-22 | **【副本】** 按用户当日决定「系统设置里加上选项，可以设置查询返回所有的数据，或者返回固定的查询行数」实现查询结果集熔断，机制、限制与未做的翻页方案全写在新增的 3.19。① **熔断落在读取阶段**：`appendRemainingRows` 在 `limit > 0 && len(rs.Rows) >= limit` 时置 `Truncated` 并 `return nil`，剩下的行交给 `rows.Close()` 丢弃——若先读完再切片，几百兆照样过堆一次，削不掉 3.18 那笔 502MB 峰值（每行 ~3.3KB，1000 行只值 3.3MB）。② **截断是证据不是猜测**：循环是在 `rows.Next()` 已经多拿到一行之后才停的，所以恰等于上限的结果集不会误报，也不必另开 `COUNT(*)`（第二次访问数据库且改写语义）。③ **配置用 `*int`**：`query_row_limit` 的 `nil`（没设置过 → 默认 1000）与显式 `0`（不限）必须是两个能往返的取值，`EffectiveQueryRowLimit()` 另把负数回落默认；`IntPtr` 是给这类「0 有意义」的项声明默认值用的。④ **生效走两条既有先例**：`sql_query.NewView()` 启动读一次持久化偏好（同 `ssh_terminal.NewView()`，用户可能从没开过设置中心），设置中心改档经 `SetQueryRowLimitChanged` → `SetQueryRowLimit` 实时下发（同 `SetSSHTerminalSettingsChanged`，注册即回灌一次）；`runQuery` 在起后台协程前把上限取成局部快照，不与设置回调抢读。⑤ **新增设置树分组**「数据库与查询」（排在编辑器与通用之间）+ 叶子「默认行数上限 (Row Limit)」，档位 不限/100/500/1000/5000/10000；`clicks` 数组改成按最后一个节点 id 定长，新增设置项不必手改大小；提交条件比对「下拉映射值 vs 偏好」而非「这帧 vs 上帧下标」，因为档位由 `applyRuntimeSettings` 从偏好回灌，两侧变化都要收敛（旧的 `before != Selected` 写法在测试里根本驱动不动，是被闸门逼出来的）。⑥ **不藏限制**：状态栏「（已达行数上限 N，后续行未读取…）」会被后续操作冲掉，页签标题「结果集 1 (N 行·已截断)」不会，两处都写；排序/导出/复制只覆盖已读回的行这一条同时写进设置页说明与 §七。闸门 8 条（见 8.3）；gofmt、全量 test、vet(amd64+386)、`themecheck`、`bash build.sh` 全绿，两份产物重建为 x64 `31,240,192` / x86 `23,684,096` 字节（见第九节）。削峰还剩两刀**未授权**：`applyResult` 双写（实测 78MB）与流式导出。基线同源，**回补需另行授权** |
| 09-22 | **【副本】** 按用户决定**整体撤掉结果集分页条**（机制、删除清单与代价全写在新增的 3.20）。起因是用户拿一张「网络结果 (第 1 页 · 1000 行) ＋ `« < [1] > 第 1-1000 行 · 每页 1000 行`」的截图要求「点下一页再查 1000 行，而不是现在这种查出 1000 行然后上一页下一页的翻看」——这句话点破了 3.19 之后真实存在的错位：网格里的分页条翻的是**已读回的那 1000 行**，长得像服务端翻页、做的是本地滚动。就问「用户 SQL 没写 ORDER BY 时怎么办」（服务端翻页的先决条件，见 3.19），答复是**「那就去掉上一页下一页的功能，就只使用系统设置中的行数限制」**，于是整条能力删除而不是留着误导人。删的是 `DataGrid.PageSize` 字段与 `page`/`pagePrev`/`pageNext`/`pagerReady` 状态、`SetPage`/`Page`/`PageCount`/`pageOffset`/`viewCount`/`layoutPager`/`pagerSummary`/`ensurePager` 九个方法、纵向 Flex 末尾那条带，以及 `sql_query` 的 `resultPageSize = 200` 与两处接线；**没有留「把 `PageSize` 设成 0 就关掉」的分支**，因为那是一条没人走也没人测的代码。`viewCount()` 的五个调用点直接换成 `len(g.Rows)`，`dataIndex(view)` 不再叠加页偏移、只剩排序置换。排序完整保留且契约一字未动（置换不改写 `Rows`、行点击回报原始下标、换结果 `SetSort(-1, true)`）：`datagrid_sort_test.go` 11→8 条（两条「排序 + 第 2 页」组合断言改成纯排序，新增越界行号返回 -1），`TestApplyResultResetsSortAndPage` 改名 `TestApplyResultResetsSort` 并补「30 行结果全部进网格」；`cmd/themecheck` 撤掉 `pager-line`/`pager-bg`/`pager-sum` 三条像素断言，**40 项→37 项**（第〇节回并验收口径同步改了）。与原型对账：`db_ops_studio_complete_suite.html` 里搜不到任何分页条/每页行数/跳页控件，撤掉之后结果区反而更贴 1:1，§10.2 那条「分页没给跳页输入框和每页行数选择器」的欠账描述随之作废。代价写在 §10.3 实机项里：「不限」档两万六千行是一条到底的长列表，只能滚不能跳。gofmt、全量 test、vet(amd64+386)、`themecheck` 37 项全绿，`bash build.sh` 两份产物重建为 x64 `31,229,952` / x86 `23,674,880` 字节（见第九节）。基线同源（基线也有这批分页代码），**回补需另行授权** |
| 09-22 | **【副本】** 按用户要求「收起展开改成按钮不要文字」，把结果框条带末端的 `resultCollapse` 从 `components.Button`（`ButtonTonal`，文字「收起」/「展开」）换成 `components.IconButton`：展开态 `chevron-down`、收起态 `chevron-up`，箭头指向结果框移动的方向，文字改由 `Hint` 悬停提示给出（机制与取舍写在 6.3.2 新增的那条）。方向选 `chevron-*` 而不是对象浏览器那对 `«`/`»`（`collapse`/`expand`）：纵向折叠的面板配横向箭头读不出方向，这条「同轴」规矩记进 3.11。`chevron-up` 字形仓库里没有——顺手把「`lucide_data.go` 的 `DO NOT EDIT MANUAL` 已名存实亡」查清了：`cmd/genicon` 是个空目录、没有任何生成器，而 `collapse`/`expand`/`window-*`/`copy` 连 `doc/index.html` 都没有，历次都是手抄（`IconCopy` 见 `8040e6a`、`IconCollapse` 见 `68a6a54`），于是按同一惯例补 `IconChevronUp`（`chevron-down` 沿 `y=12` 镜像，`y' = 24 - y`）。几何零改动：`IconButtonSize` 与 `ButtonHeight` 同为 28dp、条带仍 32dp。闸门侧 `result_panel_test.go` 两条比 `Label` 的断言改成比 `Icon`，命中扫描/条带下移/比例保持的断言一字未动。**一个已知的边角**：`IconButton` 的提示卡固定画在按钮下方，收起态条带紧贴 24dp 的全局状态栏，按 1px/dp 算余量只剩 3dp——没为它加「放不下就朝上画」的分支（那要改共享组件），改成实机项挂在 10.3。目测靠一次性 headless 夹具（`PEEK=1` 渲染四张 PNG 后删除，未入库）确认两条箭头都真画出来 |
| 09-22 | **【副本】** 按用户要求「查看全部标签页功能，展开后，右侧增加关闭按钮」，给「显示所有标签」浮层每行右端加「×」（新增 6.3.4 记录全部要点）。三处不是想当然就能写对的地方：① **动作走 `askClosePage` 而不是 `closePage`**——前者才带「编辑器有内容先弹确认」+ `delete(v.pageChips, id)` + `syncPageSelection()`，直接关会悄悄丢掉用户写的 SQL 并留下脏 chip；② **父子命中区不互相屏蔽**：第一版按「子区更晚登记、吃掉按下」的直觉写，实测点「×」同时触发了整行的 `switchPage`（`activePage` 先被指到 2、`closePage` 再夹回 1，症状是「关一个标签，选中跳一格」）。翻 vendored 源码定性：`io/pointer/doc.go` 那句「events go to h2」讲的是**兄弟**，父子走 `io/input/pointer.go` 的 `hitTest`（沿命中树向上收，只要 `pass` 为真）+ `deliverEvent`（对整串 handler 逐个投递，只给最前的那个标 `pointer.Foremost`，而 `gesture.Click` 不看它），于是父子同帧都报 `Clicked()`；正确写法是在行那一层先判「×」再判行（`components.Chip` 靠 `OnClose` 后直接 `return` 达到同一互斥）。这条不变量记进 3.9；③ 行内用 `Flexed(1)` 把「×」顶到右端时，标题项必须如实回报整宽（`Constraints.Min.X = Max.X`），否则撞上 3.9 那条「Flex 按回报尺寸累加」——「×」会贴回文字后面，且**不报错、只有渲染出来才看得见**。浮层关掉一个后保持打开便于连续清理，两个例外当帧撤：弹了确认框（浮层是延迟绘制的真命中区，压在弹窗上会抢按下）、列表空了（否则 `tabOverflowOpen` 悬真，下次新建页签自己冒出来）。行末右内缩 4dp→6dp 让「×」离开卡片边框。新增闸门 2 条（`TestTabOverflowCloseRemovesThatTabOnly` 断 `activePage` 纹丝不动 + `pageChips` 不残留 + 浮层仍开；`TestTabOverflowCloseWithUnsavedSQLAsksConfirm` 断有内容先弹确认、页签不掉、浮层当帧撤），夹具 `revealClose` 从右边缘往左扫且**断命中点落在右端 40px 内**（②③两条缺陷都会让它失败）。gofmt、全量 test（13 包）、vet(amd64+386)、`themecheck` 37 项全绿，`bash build.sh` 两份产物重建为 x64 `31,235,584` / x86 `23,680,000` 字节（见第九节）。基线同源，**回补需另行授权** |
| 09-22 | **【副本】** 按用户要求「存储过程右键执行存储过程功能，增加图形化功能，现在只是一个代码……是弹窗方便还是单独一个标签页方便」实现「执行存储过程」图形弹窗（形态定为**弹窗**，理由与全部细节见新增的 6.3.5；视觉稿 `doc/prototype_exec_procedure.html` 先行）。新增 `internal/modules/sql_query/exec_procedure.go`（不含任何 Gio import：形参目录读取、三方言脚本生成、执行与 OUT 回读）+ `exec_procedure_view.go`（排版）。① **脚本与执行同源**：预览框、复制、「在查询页签中打开」和真正发出去的语句都出自 `execProcedureCall.script()`／`oracleBlock()`，不是两份近似实现。② **OUT 回读三家没有共同子集**：MSSQL 把 `SELECT … AS [参数], … AS [值]` 钉成批处理的最后一条语句，由 `readProcedureBatch` 按「最后一个结果集」分拣；MySQL 的 go-sql-driver 根本不支持 OUT，改走会话变量 `@P_SP_OUT_n` 并在**同一条 `*sql.Conn`** 上补发第二条 SELECT（换连接读到的是 NULL），再由 `narrowMySQLOutParams` 收成与前两家同形的两列；Oracle 执行用 `sql.Named(槽位, sql.Out{…})` 绑定变量，**复制出去的脚本不回显 OUT**（PL/SQL 的 OUT 只能靠宿主变量带出），这一条按原样写进注释与文档而不是假装做得到。③ 值全部按类型落成字面量（空=`NULL`、MSSQL 宽文本 `N'…'`、Oracle `DATE '…'`/`TO_DATE(…)`、`BOOLEAN` 用 `TRUE`/`FALSE` 而不是 `1`，否则 PLS-00382），手工行的参数名与类型分别过 `procParamNamePattern`/`procTypePattern`——不过这道门，「类型」那一栏就是注入向量。④ 目录读不到就退化成手工填参、并把数据库的原话留在提示条里；元数据行锁死、手工行可编且带「×」。⑤ 右键动作语义变更：`schemaMenuSQL("execute_procedure", …)` 改为返回空串（弹窗独占这条 SQL），`mysql_test.go` 里「菜单生成裸 CALL」的旧断言随之改写。⑥ 踩到 3.9 那条 Flex 规矩的**反向**分支（该段本次一并补齐）：卡片右缘三个控件原本用「回报整宽的 `Rigid`」当弹簧，结果按钮在 `Max.X=0` 的约束里排版、再按自然宽度被摆到容器外彻底画不出来；改 `gio.Flexed(1, execProcSpring)`，并由 `TestExecProcedureEdgeControlsStayInsideCard` 锁住。闸门 `exec_procedure_test.go`：三家方言各一份逐字节脚本断言 + 按类型字面量 + 校验首个问题 + 对象名引号 + MySQL 宽表收形，另加 4 条走真实 `input.Router` 的 UI 用例（行内「×」只删自己那一行、元数据行的「×」点不到、执行中 Esc 不关窗、右缘控件不出框），可点坐标全部由命中区扫出。gofmt、全量 test（13 包）、vet(amd64+386)、`themecheck` 37 项全绿，`bash build.sh` 两份产物重建为 x64 `31,404,544` / x86 `23,838,208` 字节（见第九节）。**这是新增的一条对数据库的 SQL 执行路径，不属换肤；基线没有此功能，回补需另行授权** |
| 09-23 | **【副本】** 按用户「跑一下 10.3 列的三种方言测试用例」把执行存储过程弹窗的 OUT 回读**真的连库跑了一遍**：新增 `internal/modules/sql_query/exec_procedure_live_test.go`（`DBOPS_LIVE` 既当开关也当方言白名单，MSSQL 探针固定建在 `tempdb`，机制见 8.3），走 `runProcedureCall`/`readProcedureParameters` 这两条弹窗自己用的路径，建四个探针过程（安静、体内先 `SELECT` 两次、`OUTPUT` 带初值、空值与数值字面量）→ 执行 → 核对 → 删除。**MSSQL 全绿，同时暴露两处 40 多条单测一条没拦住的静默缺陷**：① `sys.parameters.is_output` 是 `bit`，go-mssqldb 交回来的是 Go `bool`，扫进 `int64` 直接报 `converting driver.Value type bool ("false") to a int64` → 目录读取**每次都失败**，界面上永远退化成手工填参数而用户不知道本该能自动列出（同仓库 `schema_actions.go` 读 `is_nullable` 用的就是 `bool`，是一处不一致）；② T-SQL 的 `OUTPUT` 是双向的，但 `mssqlScript` 只给 `IN OUT` 那档赋初值，而目录里根本没有 IN OUT 一档，于是用户在 OUT 行填的值被丢掉（实测 `SET @io = @io * 2` 拿到 NULL 而不是 42）→ 改为**填了值就 `DECLARE @p T = <字面量>`、留空仍保持裸 DECLARE**，逐字节断言里既有的 `DECLARE @count int;` 不受影响，另补 `TestMSSQLOutParamSeedsDeclareOnlyWhenFilled`。MySQL/Oracle **不跟改**：这两家的 OUT 形参进过程时本就取不到实参值，赋初值只会让脚本看起来做得到而实际做不到。**MySQL 与 Oracle 两档本次没跑成**：本机 MySQL 端口开着但配置里没有连接、Oracle 无 1521 监听，闸门会直接 Fail 并说明怎么补（见 10.1/10.3）。顺带修掉闸门自己的两处坑：`t.Cleanup` 里复用已 `defer cancel()` 的 context 会让 DROP 撞上 `context canceled` 而把探针留在库里（现在建之前先容忍失败地 DROP，残渣自愈）；「按状态选分支」式的空值断言写错了对象（IN 形参不开变量，`@n = NULL` 内联在 EXEC 上）。gofmt、全量 test、vet(amd64+386)、`themecheck` 37 项全绿，`bash build.sh` 两份产物重建（字节数不变、哈希变，见第九节） |
| 09-22 | **【副本】** DataGrid 表头横线改用 `ColorBorderLight`（原 `ColorOutlineVariant`），改 `internal/ui/components/datagrid.go` 一行：表头那条是网格与外框相接的边界，与五成强度的行分隔线同色时表头看着像又一行数据（两档分工写进 3.7）。连带 `cmd/themecheck` 的 `af-edge`——它采的就是这条线的右端点，断言里的色名跟着换成 `gp.BorderLight`，几何含义一字未动。同批**查清 `themecheck` 三条长期误报的根因，产品配色代码零改动**：`sel-bar` 与深浅两板 `row-sel` 在本次动手之前就是红的（把 `datagrid.go` 临时还原回 HEAD 复跑做了对照定性），症状是采到 `#A78BFA`/`#241A45`/`#EDE9FE`——这三个值正是强调色 **purple** 的 dark / darkContainer / lightContainer 三档，不是色板漂移也不是选中色不跟主题：`applayout.NewShell()` 会构建设置视图，其 `NewView` 里就按 `%APPDATA%\DBOpsStudio2026\app_settings.json` 的持久化偏好调 `ApplyPreferences`，本机「设置 → 强调色」选中的紫于是把整套断言染了色。修法是在 `NewShell()` 之后补 `theme.SetAccent(config.AccentBlue)` 把闸门钉回色板基线（机制与理由写进 3.12），闸门从此与个人偏好解耦；用户选紫时界面本就该是紫，这与「选中色要和主题色一致」那条要求并不冲突。gofmt、全量 test、vet(amd64+386) 全绿，`themecheck` 由 3 红转 37 项全绿 |
| 09-23 | **【副本】** 按用户「弹窗里面的确认取消按钮调整下，确认关闭改成确认，取消加上图标，其他相同的弹窗也要这么改」统一**全部 6 个弹窗**的动作区（约定与闸门见新增的 3.10.3）：取消 / 关闭一侧补 `icons.IconX`，确认一侧补新手抄的 `icons.IconCheck`，并把「确认关闭」「确认删除」「退出程序」三枚主按钮的标签统一缩成**「确认」**——动词已经在弹窗标题里（「确认关闭查询页」「确认删除」「确认退出」），按钮重复一遍只是把主按钮拉宽，窄弹窗里先顶到折行的总是它。落点：`sql_query`（关闭页签确认、重命名对象的「保存」补 `IconSave`、执行存储过程弹窗的「关闭」）、`settings`（删除确认，原 `IconTrash` 让位给 `IconCheck`——删除的动作性由标题与红色 `ButtonFilled` 承担）、`layout.Shell`（退出确认）、`mssql_profiler`（高级筛选「应用」补 `IconCheck`）、`ssh_terminal`（SFTP 弹窗，主按钮标签仍按动作走 创建/删除/重命名，图标固定对勾）。**新增闸门 `internal/ui/components/dialog_button_gate_test.go`：扫源码而不是逐弹窗断字段**——新弹窗不会登记进任何清单，只有全量扫描拦得住；`matched < 10` 的兜底防的是正则或目录结构变了之后闸门静默扫不到东西（哑掉的闸门比没有闸门更糟）。取证用一次性 headless 探针（跑完即删）：深/浅两主题的「确认关闭查询页」与深色的「重命名对象」，`✕ 取消` / `✓ 确认` / `💾 保存` 三枚图标全部画对位置。纯界面改动，业务逻辑与 SQL 路径零接触；`IconWindowClose` 仍在标题栏关闭按钮上，未变成死符号。gofmt、全量 test（13 包）、vet(amd64+386)、`themecheck` 37 项全绿，`bash build.sh` 两份产物重建为 x64 `31,405,056` / x86 `23,838,208` 字节（见第九节） |
| 09-23 | **【副本】** 按用户「增加版本后，以后每次升级更新之后都要更新版本号，使用SemVer格式」把交付版本从日期标记切到**语义化版本**，规则、判档口径与递增时机全部写进新增的 8.4。`version.Current` 由 `20260903a-ui` 改为 **`1.1.0+ui`**：基线的 `20260903a` 追认为 `1.0.0`（**基线源码与产物都不回头改**），副本 09-21 至今累计的是换肤加向后兼容的新功能，够 MINOR。`+ui` 走 SemVer 的 **build metadata** 而不是 `-ui` 的 prerelease 语义——`+` 后不参与优先级比较，正好标「UI 重构副本」这条并行产物线，回并基线时去掉即可；写成 `1.1.0-ui` 会被读成「1.1.0 的预发布候选」，与事实不符。号仍然只有一处（`internal/version/version.go`），窗口标题、状态栏「版本 …」、诊断日志 build tag 三个消费点全部读它，所以这次切换没碰任何排版代码。**新增闸门 `internal/version/version_test.go` 三条**：① 过 semver.org 官方正则（用整条而非「像不像 x.y.z」，`1.01.0` 这类前导零肉眼看不出却会被按 SemVer 比较的工具判非法）；② 必须带 `+ui`，否则副本与基线的产物在窗口标题上同形；③ `doc/DEVELOPMENT.md` 里必须出现当前号——把「号改了文档没跟上」变成一次失败而不是一条没人看的提醒。递增时机定为**每次 `bash build.sh` 刷新 `bin/` 就要递增其中一档**（一次会话改多处但不出产物则不动），顺序固定为改号 → 8.3 全量闸门 → 构建 → 回填第九节。第十一节 09-03/09-21 两行里的 `20260903a*` 是历史记录，不跟着改写。gofmt、全量 test（14 包，新增 `internal/version` 一条）、vet(amd64+386)、`themecheck` 37 项全绿，两份产物重建（哈希见第九节） |
| 09-23 | **【副本】** 按用户「对象资源浏览器选中存储过程，然后点击新建标签页自动生成了查询语句，语句生成的不正确，去掉这个功能，包含表、视图、函数、存储过程」删掉「+」的语句预填（详见 6.3.3 新增的那条）。根因是四类对象共用一条模板：`addPage` 只看 `activeScope.Table` 有没有值，不区分 `ObjType`，于是选中存储过程也照表的样子生成 `SELECT TOP 100 * FROM [dbo].[Prc_pivas_fee]`——**函数与存储过程根本不能 `FROM`**，而这行看起来完全像一句真 SQL，用户得先删干净再写。现在「+」只继承页签名、连接与库三件事，编辑器留空。**双击表/视图那条路径（`openSchemaTable`）本次不动**：它只对这两类生效、生成即执行，语义没错，用户报的是「点击新建标签页」。闸门 `TestNewTabDoesNotPrefillStatement` 对 table/view/function/procedure 各断一遍「编辑器为空 ＋ 名字与作用域照旧继承」，并用 `git show HEAD:` 还原旧实现做过负对照（四类全红，报出被预填的那行 SELECT）。**按 8.4 递增 PATCH 到 `1.1.1+ui`**（删预填是修错，不是加功能也不是破坏数据格式），文档里除开头那行与第九节外一律改写「见第九节」，避免每次改号要扫正文五处。gofmt、全量 test（14 包）、vet(amd64+386)、`themecheck` 37 项全绿，两份产物重建为 x64 `31,404,544` / x86 `23,837,696` 字节（哈希见第九节）。**基线同样有此预填行为，回补需另行授权** |
| 09-23 | **【副本】** 按用户「sql查询结果，上下排序功能，有的字段会存在挡住列名的情况，处理下」修掉**点表头排序把列名挤成省略号**。根因在列宽测量、不在表头排版：箭头是表头 `Flex{Flexed(1, 标题), Rigid(箭头)}` 里的那个 `Rigid`，抢的是标题的宽度，而自适应列只按「标题与采样单元格最宽者 + `Pad8`×2」量，从没给箭头留位子——标题实际可用宽度 = 列宽 − 16 − 箭头，`patient_type_id`（实测 76px）在一格 9px 的箭头面前只剩 67px，画出来就是用户截图里的 `patient_typ…`。修法是把预留搬到测量侧：`measureColumn` 对 `Sortable` 列在表头那一侧加 `sortHeaderAllowancePx`（新增在 `datagrid_sort.go`，与 `sortIndicator` 共用 `sortArrowAsc`/`sortArrowDesc` 两个串、取 `↑`/`↓` 较宽者，整轮测量只算一次——箭头宽度与列无关），并把 `Sortable` 加进 `autoSignature`（它现在改变列宽，漏了就会静默不重测）。**预留对所有可排序列生效、不只当前排序列**：只给排序列留的话点一次表头整表重排、列边界在光标底下挪位，而且排序那一帧要重跑一遍 4000 次排版的测量。固定/弹性列不吃这个预留（本来就不测），用户手拖窄的列仍可能截断标题——那是拖动定宽的既定语义。**闸门 `TestSortableAutoColumnReservesSortArrow`** 断三件事：列宽 − 内缩 − 箭头 ≥ 标题实测宽、可排序列**恰好**比同标题的不可排序列宽一格箭头（多留少留都红）、排序后列宽不跳变；负对照用「临时注释掉那行 `textPx += arrowPx`」跑出 `可用=67 标题=76 列宽=92 箭头=9`。另用一次性 headless 探针（`cmd/gridshot`，跑完即删）出图对比：改前 `patient_typ… ↑`、改后 `patient_type_id ↑`，且未排序与已排序两帧右侧列的 x 坐标一致（无重排）。**按 8.4 递增 PATCH 到 `1.1.2+ui`**（纯修错）。gofmt、全量 test（14 包）、vet(amd64+386)、`themecheck` 37 项全绿，两份产物重建为 x64 `31,405,056` / x86 `23,838,208` 字节（哈希见第九节）。**基线同源（同一套自适应测量与同一个 `Rigid` 箭头），回补需另行授权** |
| 09-23 | **【副本】** 按用户「sql查询结果,选中的结果的背景色，没有跟随主题色，只有一个颜色。」把**结果集的选中格并入 `OptionVisual`**。根因是它一直是全程序唯一没走那份判定的选中态：`layoutRow` 里 `Background(gtx, theme.ColorPrimarySelected, cell)` —— 单层主色 20~24% 蒙色、文字仍 `OnSurface`，而下拉候选/菜单项/列表行的选中是「`PrimaryContainer` 底 + `OnPrimaryContainer` 字」**一对**。取证时把用户截图采样成 #E8EAFB，比 0x33 蒙在白底的算期望 #D3E0FB 还要淡（等效 alpha ≈ 0x1F，即比设计值又弱一档），半透明叠加在真实屏幕上到底合成成什么谁也说不准——这本身就是换掉它的理由。改法：`selBg, selFg := OptionVisual(true, false)`，`selFg` 经 `cellFg` 传给普通/等宽文本那一路（`Badge`/`HeatCell` 自带配色不参与）。`PrimarySelected` 随唯一引用点消失而**从色板删除**（字段、两板取值、`applyPalette`、`colors.go`、`accent.go` 的 `selected` 档）：它在浅色板里与 `PrimaryHeat` 本来就是同一个 hex（`#2563EB` A:0x33），留着等于让热力条色兼任选中色，也给下一次漂移留个现成的出口。选中档从此在程序里只有一处定义。**闸门**：`cmd/themecheck` 新增 `cellSelectionShot`（进程内 `input.Router` 真的对一格按下-抬起，headless 窗口没有输入通道）+ 12 项断言 = 深/浅 × 蓝/绿 各三条（选中格 == 切换强调色之后的当前 `PrimaryContainer`、同行右邻仍是表面色、同列上行仍是表面色），绿那两组专门证明色值不是写死的；改前 37 项、改后 49 项全绿，截图 15 张。负对照：把 `OptionVisual(true, false)` 误写成 `(false, true)` → 四条 `cell-sel` 全红而八条负对照仍绿，三条断言各管各的。顺带查清一件事并记进 10.2：**结果网格连单元格悬停档都没有**（`OnRowClick == nil` 时不登记 `rowClicks`，行级悬停靠它），划过未选中的格子不铺底——本次没顺手补，要先定「悬停格」与「选中格」怎么分层。**按 8.4 递增 PATCH 到 `1.1.3+ui`**（纯修错）。gofmt、全量 test（14 包）、vet(amd64+386)、`themecheck` 49 项全绿，两份产物重建为 x64 `31,405,568` / x86 `23,839,232` 字节（哈希见第九节）。**基线同源（同一份 `layoutRow` 选中分支），回补需另行授权** |
| 09-23 | **【副本】** 按用户「SSH连接没有切换连接其他服务器的功能，只能操作一个。增加切换其他服务器连接的功能，连接之后新增标签页，可以通过标签页关闭，点击标签页切换」把 SSH 终端从**单会话**改成**多会话标签页**（设计与落点见新增的 6.5.2，验收项见 10.3）。**架构定为「一页一个完整 `View`，外面套一个 `Workspace` 只画页签栏」**，而不是把 `View` 的字段拆成会话数组：`view.go` 里按会话持有的字段有 318 处引用，终端网格、VT 解析器、SFTP 客户端、传输进度、滚动偏移、选区互相引用且各带后台 goroutine 与通道，拆字段是编译器管不全的那类改动，而按实例切分天然不串台、也不需要每一处异步回调都记得「这次结果属于哪一页」。代价是 `Workspace` 只做「页签栏 + 当前页」，工具栏/终端/快捷条/状态栏仍由每页自己画，好处是**单页看到的界面与改造前逐像素一致**。SSH 引擎与 SFTP 协议层一字未改，`shell.go` 只把 `NewView()` 换成 `NewWorkspace()`。**四处必须处理才不塌的隐性问题**：① `View.Layout` 只 drain 当前页的异步通道，而通道容量只有 1～16，隐藏页会永远停在「连接中」并很快堵死——把 `pumpAsync()` 从 `Layout` 抽出来，由 `Workspace.Layout` 对**每一页**每帧调一次（`Layout` 自己再调是幂等的，单独用 `View` 的路径不受影响）；② 收通道前先标 `backgrounded`，后台页的提示语带 `「主机名」`前缀，否则切在别的页上只看到一句没有出处的「删除成功」；③ 没参与布局的页推不出命中区、Gio 早把焦点收回去，所以切页与关页后都要重新 `requestFocus()`，并 `syncPickerToSession()` 把主机选择器拨回这一页连的那台（否则「连着 A、下拉框指着 B」）；④ 页签「×」只记 `pendingClose`，真正的 `Shutdown`（`Engine.Stop` 最多等 2s）在下一帧开头做，不在布局回调里把正在遍历的页签列表改短。去重规则：在已连接的页里选另一台主机才新开页，选到已有页的那台就直接切过去，空白页与本页重连仍就地连。**工具栏那颗 `NodeChip` 的「×」一并撤掉**（`Closeable = false`，去掉误导性的前导 `IconX`）——多会话后模块里会出现两个同形不同义的关闭控件，现在断开只走「断开」按钮，徽章只报状态。**闸门两层**：`workspace_test.go` 11 条全走进程内 `input.Router` 的真实跨帧点击（可点坐标由 `revealHit` 逐像素扫命中区），覆盖新开/切换/单页关闭/关到最后一页补空白页/「+」/已知主机只切不开/后台页收通道/徽章无「×」；`cmd/themecheck` 新增 `tabStripTiers` 夹具与 10 项像素断言（`:sel`/`:hover`/`:idle`/`:tiers` + 换强调色的 `:sel-accent`），因为 SQL 页签与 SSH 页签共用 `components.Chip`，这一张同时是两处页签栏的闸门——`:sel` 只能断「与带底色不同」（`PrimarySubtle` 是透明叠加档，写死 hex 等于把合成公式抄第二遍），浅色板蓝绿两档实测只差蓝绿通道（`#F6F7FD`/`#F6F8F7`），拉开浅色非蓝容器记进 3.12 的待办。**测试自己踩到两处**：夹具只调 `Host.OnChange(idx)` 复现不出「选择器还指着另一台」，因为真实 `SelectBox.choose` 是先写 `Selected` 再回调，补了 `pickHost` 才让切换页签那条用例真的红过一次；「这一页已停机」不能断 `engine == nil`（拨号被拒同样把引擎置空），改断已关掉的页不再被 `pumpAsync` 轮询。**内存**：多会话把「几页 × 每页各留多少回滚行」变成实际变量，`Workspace.MemoryReport()` 逐页累加终端行数并按 `termCellBytes = 16` 折算写进取证日志（见 3.16），上限与回收策略本次刻意不做（见 10.2）。**按 8.4 递增 MINOR 到 `1.2.0+ui`**（新增产品能力，不在 1:1 原型里）。gofmt、全量 test（14 包）、vet(amd64+386) 全绿，`themecheck` 由 49 项增至 59 项全绿、截图 15→16 张，两份产物重建为 x64 `31,424,000` / x86 `23,854,080` 字节（哈希见第九节）。**基线仍是单会话，此功能回补需另行授权** |
| 09-23 | **【副本】** 按用户「SSH连接内也存在输入法残留问题，需要处理」（截图：WSL 登录横幅前多出一个游离的 `d`）修掉 **SSH 终端把 IME 预编辑串打到远端**。根因不在本模块而在 vendored 驱动：`third_party/gioui/app/os_windows.go` 的 `WM_IME_COMPOSITION` 对 `GCS_COMPSTR`（拼音预览）与 `GCS_RESULTSTR`（候选提交）**一视同仁**地派发 `key.EditEvent`；真编辑器靠「后一次预览整体替换前一次」把它消化掉，终端没有缓冲，`term_input.go` 的 `key.EditEvent` 分支收到可打印文本就 `sendRaw` 进 PTY，于是远端逐次回显 `d`→`de`→`的`，提交后命令行留下残字。**应用层拿不到「预览还是提交」这个信息**，别想在终端侧过滤：`EditEvent.Range` 两种情况都非空，`SelectionEvent`/`SnippetEvent` 同形，而终端的 `EditorState` 每帧被路由器归零（它不发 `key.SelectionCmd`）——按这些信号去判「这条是预览」都会把正常的英文输入一起打坏。修法只能在驱动里区分目标。**闸门定为「焦点目标是否持有文本缓冲」**：整棵 vendored 树只有 `widget/editor.go:411` 会在拿到焦点时发 `key.SoftKeyboardCmd{Show:true}`，`Window.updateState` 每帧把 `TextInputState` 落成 `driver.ShowTextInput(true/false)`，而 Windows 的 `ShowTextInput` 本来是个空实现——把它改成记录 `imeBuffered`，`GCS_COMPSTR` 分支在 `!imeBuffered` 时只维持组合态（`imeComposing` 仍为真以抑制裸按键，取消路径照旧）并直接返回，不碰编辑缓冲；候选提交时 `compose` 仍是 `-1`，`EditorReplace` 落在 `Selection.Range` 上一次性把正文发出去。**编辑器侧不会因此丢预览**：`keyQueue.Focus()` 换焦点时把 `state.content` 清零，`imeBuffered` 与编辑器自己的 `SelectionCmd` 同帧落地、两路信号同样延后一帧；就算第一帧预览被跳过，下一次预览会按 `Selection.Range` 重放整串，自愈成正常显示。**代价**：终端组合期间没有任何本地回显，只有 IME 候选窗（见 6.5 新增那条）；候选窗仍停在终端区左上角，因为终端不上报 `Caret`，本次刻意不动它。**基线同源**（改前两棵 `third_party/gioui` 树 `diff -rq` 为空），回补需另行授权。驱动代码进不了进程内闸门，验证走 10.3 新增的实机四项。**按 8.4 递增 PATCH 到 `1.2.1+ui`**（纯修 bug，未新增能力）。gofmt、全量 test（14 包）、vet(amd64+386) 全绿，`themecheck` 59 项 / 16 张不变，两份产物重建见第九节 |
| 09-23 | **【副本】** 按用户「SSH 连接里面的文字也要有颜色，参考主流工具做一套，亮/暗主题都要适配」（配色方案由本次自行决定、不再回问）把 SSH 终端的 ANSI 0-15 从**一张深板表**改成**深浅两档、按终端背景明暗自动选档**（设计见新增的 6.5.3，验收见 10.3）。**这既是缺功能也是缺陷**：`palette.go` 那 16 个色是按工业黑 `#050608` 调的 Mocha 粉彩，放到浅色终端表面 `#EFF2F7` 上绿/青只剩 1.2:1 以下，`ls --color` 的目录色等于没颜色；`bolden` 又只有一条「+55 提亮」的 LUT，浅底上越加粗越淡。**定档走 `schemeForBackground(bg)` 而不是新加设置项**：`SetDefaultColors(fg,bg)` 每帧被 `syncTerminalTheme` 调用，顺手按 WCAG 相对亮度 0.45 定档（两个内置表面实测 0.003 / 0.86，隔着整个区间），于是「跟随/深色/浅色」三种既有设置自动各就各位，不会多出「背景选了浅色、配色还是深档」这种能自相矛盾的第四开关。浅档**不拿深板调亮**，直接取 UI 浅色板自己的强调色族（Error/Warning/Primary/Purple，青绿取 -700 档，亮色档取同族 on-container 深一档），于是终端里的报错红和界面上的错误徽标同色，16 档除亮黑（注识字那档灰，刻意 2.3:1）外全部 ≥4.2:1；绿和青之所以没用 `Success #059669`/`Cyan #0891B2`，是实测只有 3.36/3.28 而这两档恰是 `ls` 最高频。**16-255 不参与分档**：色立方与灰阶是脚本里 `38;5;n` 的字面约定，主流终端（Windows Terminal / Xshell / MobaXterm / iTerm2 / VS Code）都不随背景改写，测试按索引逐条锁住两档相等。浅档的「亮色」与「加粗」一律**往深处走**（`boldLUT` 拆成两行：深档提亮零变化、浅档 `×2/3` 压暗），代价是浅档 `SGR 47` 的白底渲染成中灰——7 号位被压成 `#64748B` 才保证「白字」在浅终端里读得出来，与 VS Code 浅色终端把 `ansiWhite` 定成 `#5E5E5E` 是同一个取舍，两档语义冲突时选了正文可读。**颜色是解析时就烘焙进 `Cell` 的**（`Cell` 只有 16 字节，再存索引就要动内存模型），所以中途换主题时 `SetDefaultColors` 拿旧档 16 色建一张 map 重映射主屏/备用屏/回滚区，搬运按「先到先得」（深档 0-7 与 8-15 本就同色，普通档先落位 `SGR 32` 才会搬到浅档的绿而不是亮绿），256 色与真彩色不进这张表；加粗色在 `makeRun` 里现算、不入网格，于是换档后按新档重算，这条正好是对的。**闸门是对比度不是像素**：`palette_test.go` 7 条 + 网格 2 条 + 视图 1 条（三种背景设置 × 两种 UI 主题验档位），刻意没进 `cmd/themecheck`——断连时终端区是空的，headless 截图里一行 ANSI 文字都采不到，而为它开一条「注入伪造输出」的产品接口是更大的污染。**基线同源同缺陷**：`palette.go`/`terminal_grid.go` 是基线自带的应用代码，浅色终端在基线上同样看不见颜色，回补需另行授权。**按 8.4 递增 MINOR 到 `1.3.0+ui`**（新增用户可见能力，不在 1:1 原型里）。gofmt、全量 test（14 包）、vet(amd64+386) 全绿，`themecheck` 59 项 / 16 张不变，两份产物重建见第九节 |
| 09-23 | **【副本】** 按用户「SFTP 树中的选中的操作行，移动到最下面。并且完善下 SFTP 功能，参考下主流方案，你自己抉择最优方案不需要问我」（方案由本次自行选定、不再回问）把 SFTP 面板**先挪位置、再补能力**：动作栏移到列表下方，并补齐主流客户端已成默认的七项（设计与取舍见新增的 6.5.4，验收项见 10.3）。**盘点出的缺口**：动作行原本画在列表**上方**且只作用于最后点的那一项；没有多选/全选（下载 10 个文件要来回 10 次）；列表只有名字一列、排序固定且点不动；没有按名过滤；面包屑是纯文字；上传明确拒绝本地目录而「选择目录」那颗按钮早就挂着；删除要求「文件夹必须为空」。**布局**：`layoutSFTPDrawer` 改为「导航头 → 过滤行 → 状态条 → 表头 → 列表（`Flexed(1)`）→ 传输条 → 本地路径行 → 动作栏」，把传输动作和它的落点（本地路径）并到面板同一头；**没有钉最小高度**，动作栏在底部是 Flex 的自然结果，用 `Min.Y` 钉死会在矮窗口把列表挤没。**模型**：新增 `sftpView`（排序 + 过滤后真正渲染的行，首行恒 `..`）与 `sftpSelected`（**按远端路径存而不是按下标存**——异步列目录落地时下标整体错位，路径不会）；可见行做成一份真数据是因为 Shift 连选要按可见顺序取区间，而 `widget.List` 只给可见行排版。**多选走 `pointer.Event.Modifiers` 而不是键盘**：Windows 驱动在按下/松开时一并上报 Ctrl/Shift，于是这套多选**不必把键盘焦点从终端抢过来**（抢了就把用户发往远端的 `Ctrl+A` 打坏了），也因此刻意没做 `Ctrl+A` 全选；`index<=0`（`..` 行）一律清空选择。**两处修的是「行号还合法但含义已经变了」**：`rebuildSFTPView` 把被过滤掉的行同时剔出选择集（批量删除绝不能碰到用户看不见的行），并把 Shift 锚点**按路径重定位**（过滤到只剩两行时旧锚点 1 仍在范围内，却指着另一个文件）。**排序**：点列头换列、再点翻转，目录恒在前，箭头与 DataGrid 共用同一对 `↑`/`↓`；`applySFTPSort` 是本地动作，闸门断 `listSeq` 不变——点一次列头等一次 RTT 是不能接受的；行内补大小与**真实 `ModTime`**（`FileEntry` 存 `time.Time` 而非格式化串，`01-02 15:04` 这种无年份串会把 12 月的旧文件排到 1 月的新文件前面）。**面包屑**分段落可点、`fitTrailingCrumbs` 从右往左装箱（藏前缀不藏当前目录），测量走 `NaturalWidths(gtx.Disabled())` 所以不消费点击。**批量传输**按界面顺序排队、一次只开一条 SFTP 流、任一项失败即停、起步一秒内不报速率、换项时 `done/total/startedAt` 一起归零（否则速度带着上一项的用时）、`drainXferTicks` 按 `id` 丢弃迟到消息（被取消那次会把新传输的进度条拽回去）。**目录递归上传**保留所选那一层、总字节先由 `localTreeSize` 量（只算常规文件）；`remoteUploadTarget` 给上传套用下载侧的 ` (1)`/` (2)` 避让（覆盖远端文件比覆盖本地更危险），而 `Stat` 是一次网络往返，**避让必须在后台 goroutine 做**，放点击回调里就是「点了上传窗口卡死」；目录不避让，目录是合并进去。**递归删除**：SFTP 协议没有递归删除，`RemoveTree` 用 `Walk` 收条目后交给 `deleteOrder` 按「深度降序、同深度路径降序」排，**不能靠 Walk 的字典序**（`a` 与 `a/b/c.log` 之间会插进 `a2`，父目录就先于孩子被删、服务端回 Failure）；`isDir` 决定 `RemoveDirectory` 还是 `Remove`，Walk 那一趟顺手拿到；删除批量做、单项失败不挡剩下的、汇总「x/y 项失败」，确认文案随之改掉旧的「文件夹必须为空」。**闸门**：`sftp_browse_test.go` 19 条（14 纯函数 + 5 条跨帧点击）与 `sftp_engine_test.go` 新增 3 条，「动作栏在列表下方」做成双向断言（下沿之下打得开、上沿之上处处打不开），可点坐标一律由扫描得到；夹具三条前置不做对就整片扫不到命中点（1px/dp 的 `Metric`、合成事件必须带 `Time` 否则从第二次起永远算双击、每格探测前 `resetChrome` 复位异步副作用与那颗会被点到的面板开关），细节见 6.5.4 末。**内存**：新增状态每页一份 map + 一列条目，规模等于当前目录条目数，不随时间累积，`Cell` 仍 16 字节。**基线同源**：`view.go`/`sftp_engine.go` 是基线自带的应用代码，这七项能力基线同样缺，回补需另行授权。**按 8.4 递增 MINOR 到 `1.4.0+ui`**（新增用户可见能力，不在 1:1 原型里）。gofmt、全量 test（14 包）、vet(amd64+386) 全绿，`themecheck` 59 项 / 16 张不变（缺的是行为不是颜色，面板三态底色已由 3.5.1/3.12 覆盖），两份产物重建见第九节 |
| 09-23 | **【副本】** 用户退回上一条的一处越界：「搞错了，SFTP树的上传地址、选择本地文件，选择本地目录，上传按钮那一行，不需要移动到下面。这一块是上传文件功能，放下面不太合适。」——「把选中的操作行挪到最下面」的字面范围就是**那一行**，上一条把它邻着的本地路径行（上传的来处）一起带走了，属自作主张。`layoutSFTPDrawer` 顺序改回 导航头 → **本地路径行** → 过滤行 → 状态条 → 表头 → 列表 → 传输条 → 动作栏，即上传行回到它在重构前的老位置（紧贴导航头），底部只留作用于选中行的那一排；两处注释与 6.5/6.5.4 的**布局**段跟着改（`sftpActionBar` 原先写着「上传/下载的目标路径就在它上面一行」，改完就是假的）。闸门 `TestSFTPLocalPathClickFocusesEditor` 改名 `TestSFTPLocalPathStaysAboveList`：扫描区间从「列表下沿之下」换成「列表上沿之上」，**区间本身即反向断言**（行要是又被挪到底部就扫不到聚焦编辑器的坐标），因此不补第二次全窗口扫描；焦点判据不往下半区做负对照，点在空白处不会移走焦点、那样写会假失败。跨帧点击仍是 5 条、总数仍是 19 条。实机核对多出一条 ⑩：320dp 抽屉顶部现在要五行才开始列文件，窄窗口下可见行数够不够。**纯布局回退、无新增能力，按 8.4 走 PATCH 到 `1.4.1+ui`** |
| 09-23 | **【副本】** 按用户「SSH终端里的文本增加颜色」（截图：WSL Debian 登录，横幅与 `root@DESKTOP-7D8BTBD:~#` 一整屏纯黑白）给 SSH 终端加了一层**本地着色：行首提示符取蓝 + 报错/告警/成功关键字取红黄绿**（口径由 AskUserQuestion 选定「关键字 + 提示符」；设计与落点见新增的 6.5.5，验收项见 10.3）。**先取证再动代码，结论是这不是渲染缺陷**：`applySGR` 的 ANSI 链路是完整的，同一份网格里 `ls --color=auto` 有色；Debian root 的默认 `PS1` 是 `\u@\h:\w\$ `、登录横幅也不带任何 SGR，**远端根本没发颜色**，所以「全是黑底白字」是忠实渲染的结果。要在本机补色，就得接受「这是本地猜测，不是远端意图」，因此整层设计成**永不与远端抢**：只有 `Run.Fg == defaultFg` 的格子参与，远端发过 SGR 的一律原样。反显（`top`/`htop` 状态行、`vim` 光标行）不需要例外规则就被排除——`makeRun` 已经把 fg/bg 换好，它天然不是默认前景。**着色做在读取期而不是烘焙进 `Cell`**，这是本节最要紧的一条：`SetDefaultColors` 换档时按**旧档 16 色的身份**重映射单元格（见 6.5.3），本机写进 `Cell.Fg` 的颜色会和远端 ANSI 颜色长得一模一样、被一起搬走，等于每次换主题都污染一次历史。改在 `VisibleRows` 里做 run 切分之后，网格始终是远端原样，开关关掉即恢复、无需重绘历史，`Cell` 也守住 16 字节。**取色只用 ANSI 0-15 的槽位**（提示符 4、报错 1、告警 3、成功 2），于是 6.5.3 那张深浅两档的表自动接上、不需要在这里再判一次明暗；提示符额外走 `scheme.bold()`，让它与远端自己发 `SGR 1;34` 的目录蓝同形。`StartCol` 是**列/游标索引而正则给字节偏移**，切分点必须过 `utf8.RuneCountInString`，选区是按列刷背景的，这一处错了就是「选中范围整体错位」。**`(?i)` 让 `\b` 成为成败关键**：没有词边界则 `token` 染绿、`inactive` 染黄、`passive` 染绿，整屏都是假警报；规则按「报错 > 告警 > 成功」排优先级并先到先得去重。提示符那条正则吃掉的字节区间单独记账（`used`），否则 `pass@host:~#` 的 `pass` 会被成功规则抢先染绿。**默认开启**，但走 `*bool` + `EffectiveSSHTerminalHighlight()`（与 `EditorAutoIndent` 同因：「没设置过」不等于「显式关掉」），基线来的 `app_settings.json` 缺字段即读成开；网格侧的标志位反过来**默认关**，由 `View.syncTerminalTheme` 每帧写入，于是既不需要迁移旧数据，也让 `terminal_test.go` 里那些按 run 断言历史行的既有用例一个字都不用改，新建的标签页也在首帧拿到偏好。设置树新增叶子 `nodeSSHTerminalHighlight` 放在 const 块**末尾**（`clicks [nodeX + 1]widget.Clickable` 那条不变量），详情走复用的 `layoutEditorToggle` 而不是新造控件。**闸门 10 条纯函数 + 3 条接线**（`term_highlight_test.go` 与 `TestGridLocalHighlightToggle` / `TestSSHTerminalHighlightPrefReachesGrid` / `TestWorkspaceTerminalPrefsReachNewTabs`），其中三条是「错了会静默」的守门人：未命中必须返回**原切片**（比较首元素地址，退化成拷贝就红，因为这条路径每帧每行都跑）、CJK 混排行按字节拼回必须逐字节等于原行且 `StartCol` 严格递增、浅档对比度对提示符**与**非提示符分别算（`bold` 只换槽位不叠 attr，只测一种会假过）。刻意没进 `cmd/themecheck`：与 6.5.3 同因，断连时终端区是空的，headless 采不到一行文字。**内存**：新增的是每帧一次的 `utf8.RuneCountInString` 与极少数行的额外 run，回滚区与网格不变。**基线同源同缺**（`applySGR`/`VisibleRows` 是基线自带的应用代码），回补需另行授权。**按 8.4 递增 MINOR 到 `1.5.0+ui`**（新增用户可见能力与一个新设置项，不在 1:1 原型里）。gofmt、全量 test（14 包）、vet(amd64+386) 全绿，`themecheck` 59 项 / 16 张不变，两份产物重建见第九节 |
| 09-23 | **【副本】** 按用户「开发七项工作台」把 10.3 那七条实机验收项过了一遍，判据写成一句话：**能在进程内问出对错的，就不该留在「等眼睛」那一栏**。逐条落点与新增闸门见 6.8 第 6 小节的「同日第二批」段，这里只记结论与两处最要紧的发现。**① 阻塞链行**：`chainRow` 第一行由 `Rigid(实例名) + Flexed(空占位) + Rigid(等待时长)` 改为 `Flexed(1, 实例名)` 让步、红色 `WaitText` 独占自然宽度——长实例名把 `Max.X` 吃到 0 时 **Gio 的标签一个字都不画却照样回报自然宽度**，界面于是读成「这条链没有等待时长」，而整窗尺寸分毫不动、任何 `Dimensions` 断言都无感；新增像素闸门 `chain-wait`（`renderBenchChains` 用 620px 窄列单独渲染，红字最右列须 ∈[560,600)，实测 581）。**③ 收藏**：修掉一处**静默的既有缺陷**——`assetWidgets` 缓存控件时把 `card.Name`/`card.Type` 烘焙进 `OnClick` 闭包，而缓存键是不变的 `ID`，资产改名后卡上的「查询」「跟踪」会一直送到那个已经不存在的名字上且不报错；现在闭包里只留 ID，目标在点击那一刻由 `assetByID` 按当前快照现查（查不到就什么都不做）：**缓存的是控件身份，不是资产身份**。同批把悬停档抽成 `starTier` 四组组合闸门（只断「底色非空」的话，取一个容器色也能过）、给孤儿收藏补 `TestOrphanFavoriteProducesNoCard`。**④ 快照时刻**改为常态印在态势栏摘要里（`postureNote`，零值印「时刻未知」），`reloadNote` 字段与「快照已刷新 …」那句一并删掉。**⑤ 跳转带上下文**：`OnGoTrace`/`OnGoOracleTrace` 加一个资产名参数，卡上的「跟踪」传自己那张卡的名字、看板级按钮与发射台传空串，模块侧新增 `UseProfile` **只改选择**（不启动不停止不碰引擎，名字不在列表里返回假且一字不动）；Oracle 那侧连 `Options` 一起写，因为下拉的 `Current()` 读的是它而非 `Selected`。**⑥**「另有 N 条」抽成 `feedWindow` 七档表驱动。**⑦** `home` 补 `MemoryReport()`，取证串从此有 `[工作台]`——原先「每 2 秒重折一份快照」在这条日志里是隐身的，`TestSnapshotMemoryAttribution` 的负对照换成 `[设置配置]`。**附带四项**：行尾补位格换成与其余弹簧同形的 `Flexed(1, gio.Spacer{}.Layout)`（回报 0 的那处在行尾暂时不出事，但同一份代码不该留两种弹簧）；窄窗四列等宽补坐标闸门 `TestNarrowWindowKeepsAssetColumnsEqual`，**实测 880px 下本来就等宽**（星号格距≈210），这条是防回归不是修 bug；分层改为直接比像素（`checkTierDiffers`，深/浅各把导航条/工作区/卡片两两比一次，逐点 `check` 在两档 token 收敛成同值时会全过）；`clipRunes` 上面那句「Gio v0.6 的标签不会自己加省略号」是错的，vendored `widget/label.go` 的 `MaxLines=1` 本就默认带 `Truncator`「…」，留它的真理由是**决定省略号留哪一头**。<br>**本轮最贵的一条是夹具失真不是产品缺陷**：`home/view_test.go` 的 `click` 原先把按下与抬起塞进**同一次** `r.Queue`，两个事件对着同一份区域快照派发，指头从上一个可点区挪过来时抬起找不到落点，目标 `Clickable` 卡在 `pressed=true`，下一次按下被 `if c.pressed { break }` 吞掉——测试里表现为「点第一下没反应、第二下才 toggle」。真机不走这条路（`app/window.go:719` 是一条事件一次 `Queue`）。**窄窗口那条等宽闸门一度就是被它绊住的**：整片扫描时每个星带会撞上好几个采样点、毒害只废掉第一个，所以扫描型闸门完全察觉不到，只有固定坐标的单发点击才暴露。夹具改为两次 `Queue` + 两个帧周期后两条闸门同时转绿。**这一轮没有改任何 vendored `widget`/`gesture` 代码，也没有动业务逻辑。**计数：工作台闸门 27→35（六个文件）、可点动作 15→18、`themecheck` 像素断言 59→66、截图 16→17（新增 `bench-chain.png`）；§6.7 那段抄死计数与断言种类的地方改为「当前值只在看 8.3」，§10.3 的工作台条目同步收窄为真机项。10.3 里剩下的仍是真机项：长实例名的省略位置、三张「未采集」卡的观感、22dp 星在 125%/150% 的指感、2 秒节流能否被接受、跳转落地后的整体状态、事件流口径、静置十分钟的内存读数。**按 8.4 递增 MINOR 到 `1.7.0+ui`**（跳转带上下文、快照时刻常驻、工作台自报内存都是新增的用户可见能力，不是纯样式）。`go.mod` 一个字没动。gofmt、全量 test、vet(amd64+386)、`themecheck` 全绿，两份产物重建见第九节 |
| 09-23 | **【副本】** 实机报回的第一条：**「纳管态势，4 个卡片高度不一致」**（用户截图圈住四张 KPI 卡）。根因在 `metricValue` 两档字号不同——有值是 `FontMetric`（20sp）、「未采集」是 `FontSmall`（11sp），而四张卡排在一条横向 `gio.Flex` 里各量各占，于是差出 13 像素；那一处上面的注释写着「两档刻意共用同一行高」，**这句话从来就没成立过**：共用的是同一行位置，不是同一个行高。修法是把「未采集」撑进大数字档同一格再垂直居中，**行高就地量、不写死 dp**（字号跟着 UIScale/textScale 走，写死的数在放大档下会把数字夹掉），量的探针与画的数字共用同一个 `metricNumber`（字族/字号/行数只此一处定义），探针 `op.Record` 完即丢弃、一个字都不画。<br>**像素层顺带证伪了一个第一判断**：我以为矮的那两张是被垂直居中推的，实测四张卡的**上沿一直是齐的**（99/99/99/99）、错的只有下沿——这条 Flex 没写 `Alignment`，而它的零值是 `Start`（`third_party/gioui/layout/layout.go:50`）即顶对齐。**看错方向会去改对齐，而该改的是行高。**两道闸门**都做过负对照**：撤掉撑高后布局层报 `[69 82 82 69]`、像素层报下沿 `[169 182 182 169]`，与截图里那 13 像素一一对上。`TestMetricCardsShareOneHeight` 除比各卡高度外另断「整条指标带 == 单卡高」（等高却被对齐推开的那种走形只比整排才看得见），并先逐档计数——四种全有数字时比高度是空话，所以夹具取的是「两格未采集 + 两格有数字」那一屏；`themecheck` 的 `dark:kpi-edge`/`light:kpi-edge` 在已标定的 (250,160) 那一行按面板底色把四张卡横切成四段，再沿每段列心上下找最近的一行面板底色，断上沿与下沿各成一条直线。顺带订正 10.3 的一处口径错误：没开跟踪时落进「未采集」的是**两格**（捕获事件、阻塞链），终端会话与纳管资产恒有数字（0 也是真话），原文写成了三张。<br>计数：工作台闸门 35→36、`themecheck` 像素断言 66→68（截图仍 17 张）。**按 8.4 只走 PATCH 一档到 `1.7.1+ui`**：纯样式修复，没有新增用户可见能力，也没改任何文案口径。业务逻辑、`go.mod` 与 vendored `widget`/`gesture` 代码零改动。gofmt、全量 test、vet(amd64+386)、`themecheck` 全绿，两份产物重建见第九节 |
| 09-23 | **【副本】** 按用户「实现网格单元格悬停和热力条补量程」→「同意默认方案，直接开始写实现」落地 6.9 那版方案（规范进 3.5.1/3.7，结果进 6.9 第 6 小节，欠账相应收窄）。**悬停档既没有新状态也没有新命中区**：`OnRowClick == nil` 的网格里每格本来就挂一只 `gesture.Click`，而 vendored 那只早就申请 `Enter`/`Leave` 并导出 `Hovered()`（`third_party/gioui/gesture/gesture.go:173-175`、`:195`、`:258-265`）——此前只是没读，`processCellGesture` 的循环把非 Press/Click 的事件 `continue` 掉了。档位判定抽成纯函数 `cellPaint(selected, hovered)`，唯一入口 `cellState(index, view, col)`：**选中按 `Rows` 下标、悬停按视图槽位**，两套下标混用就会在排序之后把高亮刷到别的记录上（`TestDataGridHoverTracksVisualRowWhenSorted` 就是钉这一条）。优先级 选中 > 悬停 > 静止，静止档刻意不铺底；三张已有行级悬停的表按「颗粒度跟着可点性走」一字未动。**逻辑读接热力条是对原型的偏离**（原型画成紫色裸文本 `html:852`、`:868`），过板后按③采纳；告警档不新发明数字，复用筛选芯片那个 `ReadsThreshold` 默认值 5000，满格取其 2 倍让琥珀档恰好落在半格（与耗时档 `800/1500≈53%` 同一视觉语义，`>=` 而非 `>` 也与筛选侧一致）。<br>**本轮最该记下的一条是订正自己的算式**：方案⑥写着「热力条 112dp + 两侧 `Pad8` = 144dp」，而新加的 `TestHeatColumnsFitTheBar` 一算就是 `112+8+8=128`——**144 这个数没选错，错的是我给它的理由**（144 与「耗时(ms)」列同宽，保留；装下条其实只需 128dp）。原文没有回头抹平，⚠ 订正就地留在 6.9 第 3 小节。同一轮把 `Heat` 字段那句「`Max` 由使用方按当前结果集算出」也订正成「固定量程」——它与同文件里「禁止按结果集最大值归一」本来就是矛盾的。<br>计数：新增 9 条单测（`datagrid_hover_test.go` 5、`heat_cell_test.go` 2、`mssql_profiler/heat_test.go` 2）、`themecheck` 像素断言 68→**84**、截图 17→**18**（新增 `grid-cell-hover.png`）；**四道闸门逐条做过负对照**（悬停恒假 → 2 条红、悬停按数据下标判槽位 → 1 条红、选中改整行铺底 → 1 条红、悬停复用选中档底色 → 1 条红）。`reads-near-full` 是这一屏唯一能分清「固定量程」与「按结果集最大值归一」的采样点：9120 在前者铺到 91%（柱右端 618）、在后者只有 28%（547），所以 x=600 那点就是分水岭。一处按「不改没有调用点的行为」原则**放弃**的改动：本想让 `Max<=0` 时 `Warn` 也不生效，实测会改掉 `HeatCell` 现有的文字琥珀档，而两个预设都有 `Max`、没有调用点落在这一档，于是只留断言的一半。<br>**按 8.4 递增 MINOR 到 `1.8.0+ui`**：划过格子有反馈、逻辑读长出柱子都是用户看得见的新呈现，不是纯样式。业务逻辑、`go.mod` 与 vendored `widget`/`gesture` 代码零改动。gofmt、全量 test（14 包）、vet(amd64+386)、`themecheck` 84 项全绿，两份产物重建见第九节 |
| 09-23 | **【副本】** 按用户「都认可，开始写代码」把 6.10 那版 **DataGrid 列筛选**方案落地（token 进 3.4，规范进 3.7，落地结果与五处偏离进 6.10 第 8 小节，使用说明进 §七 第 13 条，实机项进 10.3）。落点全在视图层：新增 `components/datagrid_filter.go`（566 行）＋两份测试，宿主侧只改了五张表的列定义（`Column.Filterable`）、`applyResult` 并排加一句 `ClearFilters()`、结果带文案在筛选生效时改读 `VisibleRows()`；`database/sql`、`executor.go`、任何 channel 与 `go.mod` 一行未动，vendored `widget`/`gesture`/`list` 也没动。**筛选复用排序那层置换**，所以「筛完不改写 `Rows`、导出拿到的还是整份结果集」是零改动的既有结果。<br>**三处真缺陷全部由闸门当场抓出，都不是「测试写错了」**：① `visibleCount()`/`dataIndex()` 拿 `len(order)==0` 当恒等哨兵，而命中 0 行的筛选合法地产出空置换，于是**「一行都不该画」被渲染成「全画」**——判据改成 `order == nil`，并让断言直接钉住哨兵本身；② `widget.Editor.Submit` 是零值 `false`，关掉它的后果不是「Enter 没反应」而是 **Enter 往筛选条件里塞了一个空格**（vendored `editor.go` 的 command 分支把 `"\n"` 换成 `" "` 插入，`SubmitEvent` 永远不来），显式开 `Submit` 才对；③ 浮层只在宏外登记了「点外面收起」那块，而**录制宏把命中链重置回根区域**——面板内没有控件的 `Pad8` 内缩与带间距会让顶层命中落回 dismiss 区，用户视角是「点一下面板它自己就没了」，补一块宏内的 `cardTag` 不透传命中区。<br>**过板那八条一条没走样**（右键触发、只有「子串包含」、匹配器忽略千分位逗号、导出不跟随、生效标记＝该列表头底边 2dp 主色短带且标题不改色、`Filterable` 显式开且 `#` 列不开、结果带 `共 M 行 · 命中 N` 而页签标题不动、版本走 MINOR）。两条本轮才确认的事实值得记下：**「先收后开」成立**——`processFilterDismiss` 排在 `Layout` 开头，同一次右键既命中「面板外」又命中另一列表头时落在「面板换列」上而不是刚弹出就自杀（此前只能靠推断，现在 `TestFilterHeaderRightClickOpensPanel` 补 4 个空闲帧坐实）；**右键既不会翻排序也不会调列宽**，因为 vendored `gesture.Click.Update` 忽略非主键按下（`gesture/gesture.go:234`）、`gesture.Drag` 只认 `ButtonPrimary`（`:408`）。<br>计数：新增 25 条单测（`datagrid_filter_test.go` 12 条纯函数与状态、`datagrid_filter_click_test.go` 13 条走进程内 `input.Router` 的交互，夹具新增 `rightClick`/`waitFocus`/`typeText`）、`themecheck` 像素断言 84→**93**、截图 18→**19**（新增 `grid-filter.png`，同一夹具跑静止帧与「右键 → 逐字打 `wal`」帧两帧，九条里四条是负对照）；**七处「改坏即红」的负对照逐条做过**（跳逗号删掉 → `TestMatchCellFold` 红、多列「与」退化成「或」→ 2 条红、`cardTag` 撤走 → 面板空白点击那条红、`Submit` 改回 `false` → Enter 那条红、nil 哨兵保护撤走 → 0 命中那条红、短带不画 → `filter-band`+`filter-w` 红、置换不重建 → `filter-row1-gone` 红）。第 5 小节原文写「像素层两列带条件」，实际按**一列生效 + 右邻列对照**收口——两列同时生效会让「短带只属于生效列」失去对照物。gofmt、全量 test（14 包）、vet(amd64+386)、`themecheck` 93 项全绿，回归侧 `datagrid_autofit_test.go`（15 条）/`TestSortableAutoColumnReservesSortArrow`/`TestDataGridHoverTracksVisualRowWhenSorted`/`shell_nav_test.go`/`dialog_button_gate_test.go` 全绿。**按 8.4 递增 MINOR 到 `1.9.0+ui`**：表头右键可筛、结果带报命中数、生效列多一条主色短带，都是用户看得见的新能力，不是纯样式。两份产物重建见第九节 |
| 09-23 | **【副本】** 按用户「开始按照原型图重构工作台界面」把首页从「三张 KPI 卡 + 快捷入口 + 一句空态」重建为原型 `view-bench` 的**四带工作台**（方案与四条口径见 6.8 第 1-5 小节，落点与闸门见其第 6 小节，验收项见 10.3）。**四条口径逐条拍定**：数字只画真拿得到的，无源处显示「未采集 · 原因」；阻塞链只读 + 跳转，不给 KILL；审计流走内存版「本次会话」，`history.db` 不接线；⌘K 命令面板与环境/集群实体都不做。落点：`home/snapshot.go`（199 行纯数据层）、`home/view.go`（865 行四带）、`ui/layout/workbench.go`（359 行跨模块装配，收口为纯函数 `buildWorkbenchSnapshot(in, at)`）、四个模块侧 `workbench.go` 只读访问器、`shell.go` 接线；「`home` 不 import 任何业务模块」这条依赖方向没有松动。**顺带修掉一处既有缺陷**：`oracle_profiler/blocker.go` 的 `BuildBlockerTree` 曾按 `SessionRow.Key()`（含 `Serial`）配对父子，而 `GV$SESSION.BLOCKING_SESSION` 只给 SID 不给 Serial——父节点永远找不到，整棵阻塞树退化成一群没有孩子的根；该函数此前没有调用方，所以一直没人在界面上撞上，现改按 `blockerID{inst, sid}` 构链并补 6 条回归（含互指死锁恰好断一条边、乱序输入孩子序恒定）。**限流**：`workbenchReloadGap = 2s` 且只在 `Active == ModuleHome` 时重算（`config.LoadAppSettings()` 每次调用都读盘），切页签/「刷新」/收藏写盘走 `force`。**四处靠 `cmd/themecheck` 的 `module-home.png` 实拍才发现、闸门报不出来**：① 指标卡把「未采集」在大数字位和副行各写一遍，读起来像布局坏掉而不是没数据，现副行只留原因；② ★ 收藏星只有 14dp 且紧贴资产名，是整页最难点中的动作，扩成 22dp 见方并补悬停底色（同时也是交互扫描步长能落在它里面的前提）；③ 态势栏三枚胶囊与右侧摘要之间没留缝，实渲染粘成「0 终端会话资产 3 个 · 收藏 1 个」一句（`Badge` 只有内衬），补一道 `Pad12`；④ 「管理全部资产」和阻塞链右侧的红色等待时长都用 `gio.Flexed(1, … return gio.Dimensions{})` 当弹簧，而 Gio 的 `Flex` 按子件**回报**的宽度推进，回报 0 就白拿宽度，按钮于是静默贴回左边那句「(3 个资产 · 0 个已接入监控)」后面（实测首个命中点 x=262 / 窗宽 1180）；换成仓库既有惯用法 `gio.Flexed(1, gio.Spacer{}.Layout)`，并给该按钮补一条 x ≥ 900 的坐标闸门（换回空占位必失败，已实测）。这一条 3.9 与项目 Gio 不变量记忆里早就记过，本次仍在新代码里复发——所以它同时是「要靠闸门而不是记忆」的一条实证。闸门 27 条（`home/snapshot_test.go` 6、`home/view_test.go` 5（原 2 条重写）、`ui/layout/workbench_test.go` 10、`oracle_profiler/blocker_test.go` 6），含 1180×900 全窗逐点合成点击要求 15 个动作全部可点、一次试击走两帧；`TestShellLayoutSmoke` 的模块表补上 `ModuleHome`。§6.7 的分区映射表与「刻意未做」清单、§10.2 那条「`view-bench` 整块搁置」一起更正 |
| 09-23 | **【副本】** 按用户「文字颜色看起来比较淡不够清晰，有没有什么方案能够优化」抬**第三级文字墨色**（规范进 3.21，取值进 3.1/3.2/3.3，可选欠账进 10.2 末条）。**先算账再动手**：`ColorOutline` 深 `#475569` / 浅 `#94A3B8` 在卡片底上只有 **2.43:1 / 2.34:1**，不到 AA 正文 4.5:1 的一半，而三级阶梯是 `16.8 : 7.2 : 2.4`——第三档掉得太狠。**用户截图取证**：把两张图裁到资产卡文字列做直方图，那一列只有两种墨色（主文字 + 这一档），KPI 卡上除大数字外全部走这一档；也就是说这一档承载的是**真话**（资产地址、连接状态、KPI 标签与副行、空态原因、时间戳、页脚、输入框占位符、图标与文本光标），全仓 53 处引用（含 2 处测试断言；50 处落在 `internal/` 交付代码里，另 1 处在开发探针 `cmd/editorprobe`），`home` 一个模块 19 处，实机读起来就是「看不清」。**修法只改 2 个色值、不动任何使用点**：深 `#475569` → `#8291A7`、浅 `#94A3B8` → `#556377`；9 种承载面（四级容器 + 悬停底 + 编辑器/终端表面 + 告警卡 `ErrorContainer`）上的最小值由 2.05 → **4.85**（深）、2.05 → **4.89**（浅），卡片底上 2.43 → **5.74** / 2.34 → **5.58**。改完在 `themecheck` 实拍的 PNG 上复核过：新档色值确实出现在渲染结果里（精确等于色值的**锚点像素**深 90 / 浅 70 个；小字号抗锯齿下多数笔画落在混合色上，所以按区间匹配数会高一个数量级），不是只改了常量。<br>**闸门 2 条 13 项**（`palette_test.go` 的 `TestTextTiersMeetContrastFloor` + `TestStateContainerPairsKeepReadableInk`）：主文字 ≥7:1、次要与弱化档 ≥4.5:1、三级**对卡片底的对比度**严格递减。第三条不能写成比亮度——深色板越弱越暗、浅色板越弱越亮，两板方向相反；严格递减同时拦下「把三档抬成同一个颜色」这种把层次做没了的改法。**负对照实测**：把两个色值还原成旧值 → 18 条断言全红（9 表面 × 2 板）。<br>**途中挖出一条「闸门假红」并记进 8.3**：在禁止写 `%APPDATA%` 的沙箱里跑闸门时，`theme.New()` 的字体索引缓存建不起来，Gio 字体扫描退化成「文字仍参与排版、字宽测量塌成 0」，一次报出 12 处红（`datagrid_autofit_test.go` 6 条、`wrap_test.go` 1 条、`filter_layout_test.go` 2 条、`home` 2 条、`layout` 1 条，外带 `themecheck` 的 `af-edge`/`sort-ink`/`chain-wait` 三项），看着像「配色把布局改坏了」；把 `%APPDATA%` 指到一个可写目录后同一批用例立刻全绿。**先分类再动手**是这一轮最省时间的一步。<br>**三处刻意不动**：`OnSurfaceVariant`（深 7.17 / 浅 6.92 本就达标）、字号阶梯（09-22 那笔已证伪 `.5sp` 整数化与 `font.Medium` 两个杠杆）、使用点（曾考虑新增 `ColorTextTertiary` 再逐处判定真话与装饰，工程量最大而收益只是让未来的 hint 能更淡，当前没有这样的需求）。三级阶梯因此收窄到 `16.8 : 7.2 : 5.7`（深）/ `16.3 : 6.9 : 5.6`（浅），日后要拉开就抬次要档、不是把弱化档压回去。**偏离原型**：原型 `text-darkops-muted` 是 `#64748B`，本轮取值比它更亮，3.3 节「以任务书 token 为准」在字色这一档让位于可读性，属用户明确要求的偏离。`themecheck` 93 项像素断言与 19 张截图**条数不变**（`af-edge` 采的是线色，不受文字档影响）。**按 8.4 递增 PATCH 到 `1.9.1+ui`**（修可读性缺陷，没有新增用户可见能力），两份产物重建见第九节。**基线同源同缺**（同一份 `palette.go` 与同一批 `ColorOutline` 使用点），回补需另行授权 |
| 09-23 | **【副本】** 按用户「review 代码」对本轮抬档做**独立对抗性审查**，抓出 1 条事实错误 + 4 条副作用并全部修掉（规范进 3.21/3.22，产物见第九节）。**必须修的事实错误是我自己写错的**：文档与 `palette.go` 注释里「最差档落在成功容器 `#0F2E23` 的 4.57」既不成立——那个色**不在闸门实际使用的 9 种表面清单里**，也不是弱化档的真实承载面（`BadgeSuccess` 的墨色是 `OnSuccessContainer`）；按闸门口径复算，深色最差是 **4.85 @ `#1F2430`**。同批订正两处口径：引用计数「53 处」含 2 处测试断言与 1 处开发探针（`internal/` 交付代码里是 50 处）；实拍像素「深 1127/浅 138」是**区间匹配**（把抗锯齿混合色也算进去）而非精确值，精确锚点像素是 90/70。<br>**四条副作用逐条取证并修复**：① **禁用态被一起抬亮**——`ColorOutline` 原本兼任 Button/IconButton 的禁用墨色，抬完禁用图标 6.10 对上启用态 6.05，几乎相等，「图标变暗」这个禁用信号消失（且测试对禁用态外观**零断言**，是闸门盲区）。新增第四级 token `ColorDisabled`（取抬档**之前**的旧值，禁用态外观一字未变），2 处调用点改掉。② **主色当文字比灰档还淡**——`ColorPrimary` 是填充色（设计给实心按钮配白字 5.17），当文字深色底只有 4.67~5.00、浅色 4.39~4.72，抬完灰档之后排序表头（4.67 vs 5.36）、设置选中项、SFTP 目录名、连接面包屑、API 历史状态标签共 13 处**读反**；另一处更严重的事实是**选中行的半透明主色底上它只有 4.11/4.00**（默认蓝，浅色下 6 个强调色里 5 个不到 4.5）。13 处文字改 `ColorOnPrimaryContainer`（6 强调色 × 2 板 × 3 种底最小 **5.50**），**图标/边框/滑块/光标保持 `Primary`**——这个分工是 `settings/view.go:802` 与各处 `Indicator.HoverColor` 早就写下的先例，不是新发明。③ **收藏星反转**——同一个 `IconStar` 字形下未收藏 5.74 亮于已收藏 5.00，已收藏档改 `ColorOnPrimaryContainer`（7.23/7.96）。④ **弱化档落在半透明主色选区上**——SFTP 修改时间列在 6 个强调色里有 4 个不到 4.5（orange 4.37 最差），改走次要档；此后「弱化档不得落在半透明主色选区上」是硬约束。<br>**闸门从 2 条加厚到 4 条断言 + 1 条源码扫描**（3.21/3.22）：补**防空过兜底**（`len(surfaces) >= 9`，此前把清单削空即全绿——违反本仓 `dialog_button_gate_test.go:48` 自己立的规矩）；补**半透明合成面**覆盖（6 强调色 × 2 板 × 2 底，主文字 ≥7 / 次要 ≥4.5，弱化档刻意不承诺并写明代价）；补两条**层次不变量**（主色墨在任何承载面上都要比弱化灰与 `ColorPrimary` 更醒目；禁用墨要明显弱于弱化档且 ≥2.0）；新增 `primary_ink_gate_test.go` **扫源码**禁止 `lbl/label/arrow.Color` 与 `textCol/titleCol` 取 `ColorPrimary`（带两条防哑兜底），把「语义错而取值全达标」这类盲区变成一次失败。**四道新闸门逐条做过负对照**：禁用墨取弱化档值 → 红（报「6.10 不比 6.10 更弱」）；`OnPrimaryContainer` 取 `Primary` 值 → 红（逐底报「没有比弱化灰更醒目」）；选区蒙色改橙色 80% → 红（报主文字 2.88、次要 1.23）；排序表头改回 `ColorPrimary` → 源码闸门点名 `datagrid.go`。深色 `OnPrimaryContainer`/`PrimaryContainer` 的 4.52 余量只有 0.020，已把「改色前先代算」写进测试注释。**按 8.4 递增 PATCH 到 `1.9.2+ui`**（新增一个 token + 15 处墨色调整，全是修错与配色，无新能力）。gofmt、全量 test（14 包）、vet(amd64+386) 零告警、`themecheck` 93 项全绿，两份产物重建见第九节。**基线同源**（同一份 `palette.go` 与同一批使用点），回补需另行授权 |
| 09-24 | **【副本】** 按用户「sql查询功能是否还有需要增加的」先做**只读对账**（设计文档 × 原型 `view-query` × 代码三方比对），再按用户选定的范围修掉六条**不碰数据库写路径**的缺陷（逐条机制、根因与闸门见新增的 6.3.6）。**对账本身推翻了一条文档结论**：`DEVELOPMENT.md` 原写「每 Tab 独占 `*sql.Conn`」，实测 `executor.go` 的整套 `QueryTab`（含 `NewQueryTab`）**无任何调用者**，真实路径是 `view.go` 的 `executeQuery`——**每次执行新开一条连接、跑完关掉**，副作用是跨语句的会话状态（`#temp`、会话变量、`SET` 选项）不保证保留；已在 6.3 表下加注订正。同一轮还订正了 §6.3.2 关于截断标记的那句（见下 D1，文档与实现同时错）。<br>**六条缺陷的共性是「文档以为已经做对了」**，所以既有单测与像素闸门全报不出来：**D1 截断标记从来没在屏幕上出现过**——`applyResult` 写一次带后缀的页签文案，`layoutResultBand` **每帧无条件重写**成不带后缀的版本，而旧单测只调 `applyResult` 不排版所以假绿（用户会把前 1000 行当全量）；修法是文案收口到 `resultTabLabel` 唯一来源，闸门**必须走一帧真实排版**——**第一版闸门就是假绿的**（夹具没写 `page.Status`，`resultActivated()` 为假时结果框整块不排版），是负对照把它戳穿的，这条已写进测试注释当教训。**D2 影响行数被 `_` 接掉**：`executeQuery` 里 `RowsAffected` 丢弃，UPDATE 后只报「耗时 N ms」；新增 `executionSummary` 聚合与纯函数 `executionStatusText`（5 档文案闸门）。**D5 对象树刷新把整棵树重置回连接列表**：改成**原地刷新**——记下展开路径、重建连接列表（新增资产立刻反映）、**逐层**恢复（恢复动作挂在每次加载完成的回调上，因为父节点的子节点在那一刻才被整体替换）；分类文件夹名里带计数（`表 (Tables - 12)`），路径比对必须归一化，否则表数一变就认不出原先展开的那一支；纯逻辑独立成 `schema_refresh.go` 并配四条闸门（归一化、清单口径、恢复、失效收尾——最后一条防的是「连接被删/加载失败时刷新状态永远悬着」，是写闸门时才发现的设计漏洞）。**D6 MySQL 连接显示「T-SQL」**：`dialectLabel` 按文本里有没有 `PL/SQL` 猜，改成读连接类型。**D7 有结果行时反馈全部看不见**：底部状态带让「动作反馈」与「行数统计」互斥，而这个模块没有 toast；改成左右两端同时给，并把两个结果页签的选中态由 `page.ShowMessage` **派生**（原先 `MessageTab.Selected` 只在 `applyResult` 里被置 `false`、**从未置 true**）。**D12 XLS 导出不转义**：`"<td>" + cell + "</td>"` 直接拼，数据库文本是不可信输入，一个含 `</td>` 的值就破表；改走 `html.EscapeString`，顺带把导出文件名改成重名追加编号（同 SFTP 下载的规矩）。<br>**刻意没修两条**并写进 10.2：D3（`EXEC`/`CALL` 的结果集被丢弃、`GO` 批分隔符直接报语法错——要动语句分派与切分器）、D4（多语句只留最后一个结果集，产品语义未定）；导出目录选择器也留待单独一笔（原生选择器住在 `ssh_terminal`，复用要新增持久化设置项，按 8.4 属 MINOR）。**闸门纪律**：六项逐条做过「改坏即红」的负对照，`themecheck` 93 项断言、19 张截图条数不变（只改文案与元数据加载，无像素级改动）；`go vet` amd64/386 零告警；**本轮未出交付产物**——工作区里同时有**另一个会话**正在改 `internal/ui/components/select_box.go` 并新增 `select_box_dismiss_test.go`（实机报回的「下拉点别处不收起」，其 3 条新用例**当时**是红的，同日转绿后扩到 5 条），全量 test 因此不是全绿，按 8.3 的纪律不刷新 `bin/`（产物仍是 `1.9.2+ui`）。六条改动全部只读路径，无新增能力，属 PATCH 档但**号不动**（8.4：不出产物就不递增）。本笔与下面那笔已于 09-24 合并提交为 `4556eb8`（未推送），并已随本批刷新交付产物（见第九节） |
| 09-24 | **【副本】** 实机报回（附 SQL Server 实时跟踪页截图）：**「sql跟踪和orcale跟踪，下拉选择框，移出选择框点击其他部分，选择框不会收起」**。根因与取证过程见新增的 **3.23**，这里只记结论与两处反直觉。<br>**报回的是两个模块，缺陷在共用组件里**：`components.SelectBox` 的「点外面收起」那块透传命中区登记在 `layoutDropdownOverlay` 里，而选择框住在工具栏 `Band` 内——`Band`/`Card` 先 `op.Record` 再套 `clip.Rect{Max: 容器尺寸}` 重放（`background.go:46-56`），Gio 的命中区是按**重放时**那道裁剪量的（`router.go:788-791` → `pointerCollector.clip`，`hit()` 沿 `a.parent` 逐层求交），于是整块收起区只剩工具栏那 44dp 一条：带子以下的按下**从来没产生过 Press**。弹层自己早就靠 `op.Defer` 逃出了这道裁剪（所以它画得比工具栏高），dismiss 没跟着逃。<br>**两次误判都记进文档**：① 先猜「别的控件把命中截断了」，写了个裸 Flex 夹具，三条用例全绿，据此以为不复现——**夹具必须复刻「工具栏 Band + 下面正文区」**，裸 Flex 没有那道裁剪；② 再猜「矩形铺大就行」，铺到 ±1e6 仍不灵，用一个读同一 tag 事件流的探针看到 `Leave pos=(548,50)`（局部坐标已出带子）才确认是被求交裁掉的。**修法**：dismiss 单独一次 `op.Defer`、登记在弹层**之前**（FIFO ⇒ 弹层更上层），不能再合并进同一次宏——同一次宏里后登记的节点是前一个的后代，点行会一路跳回收起区；另在 `Card` 之前铺一块不透传的 `cardTag` 命中区，接住卡片自己那 4dp 内衬与圆角缺口，与列筛选面板同一手法（`datagrid_filter.go:406-413`）。<br>**顺带发现的第二条症状用户没报**：同一条裁剪把弹层落在带子以下的那些**选项行命中区**也吃掉了——画得出、点不动，跟踪页两个选项就足够垂出去。<br>**闸门**：`select_box_dismiss_test.go` 5 条（带子内空白＝对照、带子下空白、带子下不透明按钮、垂出带子的行仍能落定且不穿透到下面那颗按钮、点卡片内衬不收起）。夹具里按钮前置 400dp 空档，否则「点弹层外空白」与「点按钮」撞成同一落点。两条负对照：dismiss 改回不 defer ⇒ 带子以下两条红；注释掉 `cardTag` ⇒ 内衬那条红。`go test ./internal/... ./cmd/studio` 14 包全绿、gofmt 干净、vet amd64/386 零告警、`themecheck` 93 项/19 张不变（纯命中区改动，无像素变化）。**已随本批刷新交付产物**（见第九节）；两笔连同 09-23 的抬档一起，按用户「合并所有改动一起提交」在合并后的树上重跑 8.3 全量后本地提交为 `4556eb8`（未推送） |
| 09-24 | **【副本】** 实机报回（同一张 1.9.2 截图，页脚 `共 5000 行`）：**「sql 结果导出点击没有反应」**。**本轮业务代码零改动**——用真实 `input.Router` 逐帧驱动 SQL 查询模块、扫出导出按钮命中点后按一次，链路是通的：CSV 落了盘、`page.Status` 写成「已导出: 路径」。看不到反应的原因是**用户跑的是 `1.9.2+ui`**：那一版页脚在 `ResultRows > 0` 时把整段状态丢掉（正是上面那笔 D7 的互斥条件，与截图里的 5000 行对上），`1.9.3+ui` 已带修复。<br>**真正补的是闸门盲区**（机制与两条负对照见 6.3.6）：这一族原有的页脚闸门用手写 `page.Status` 测纯函数、导出闸门直接调 `exportResultCSV`/`exportTargetPath`，**「点击 → 状态写进页内」那一段没人站岗**——跟 D1 是同一个形状。新增 `TestExportClickLeavesVisiblePath`（`execution_feedback_test.go` 第 8 条）走完整链：真实点击 → 页脚报的那个路径必须真的存在且含表头 → 有结果行时反馈与「共 N 行」同时给 → **连点两次都要有反应**（`exportRunning` 只在 `drainExportResults` 复位，漏一次就永远走函数开头那句静默 `return`，那才是字面意义的「点了没反应」）。负对照两条：还原 D7 互斥 ⇒ 断在「页脚左端没给导出反馈」；注释掉 `result.page.Status = v.status` ⇒ 断在「没有等到导出反馈」。业务代码零改动、无新增能力，**号不动**（8.4：不出新产物就不递增）。闸门侧另记一条工具链陷阱进 8.3：`core.autocrlf=true` 下 `git checkout --` 还原的文件带 CRLF，`gofmt -l` 会假报而 `git diff` 是空的，做负对照后必须补 `gofmt -w` |
| 09-24 | **【副本】** 按用户三张截图（红框圈住四处文字）「截图用红框圈起来的文本缩小点」：API 调试的「请求体」与「发送请求后显示响应」、SQL 跟踪的「选择一条事件查看详情」、Ora 跟踪的「选择一条捕获记录查看详情」统一降到 **`FontSmall 11`**，与 SFTP 文件列表空态（`ssh_terminal/view.go:2858` 早就是这一档）对齐；规范一句话进 §3 字号条目。<br>**为什么会偏大是两处默认值**：跟踪页那两条用的是 `material.Body1`，而 Gio 自带的 Body1 是 **16sp**（跟本仓 `FontBody 12` 同名不同值），比它下面真正显示详情的正文（11.5sp）还大一档；API 那两条是编辑器占位，跟着**用户设置**的编辑器字号走（这台机器 `app_settings.json` 里是 `14.19`），所以比周围界面文字明显突兀。<br>**改法**：跟踪页两处各加一行 `lbl.TextSize`；API 侧把 `Font/TextSize/LineHeight` 三行收进 `apiEditorStyle`（三个调用点原本各抄一遍、且在拿到 style 之后覆写 `TextSize`，会把占位档盖回去），并在 `editor.Text() == ""` 时降到 11——**编辑器字号是用户设置、只管真正的内容**，空着的时候屏上只有占位这一行字；`LineHeight` 保持设置值不动，打字下去首行不跳。用户没圈的单行输入框占位（请求 URL、用户名…）走的是 `components.SingleLineEditor` 另一条路径，未动。<br>**验证**：`themecheck` 93 项断言全 PASS / 0 FAIL（条数不变），实跑 `module-api.png`/`module-mssql.png`/`module-oracle.png` 三张逐张看过，四处文字已落到与「Body 内容」同一量级；`go build ./...`、gofmt、vet、`api_client`/`mssql_profiler`/`oracle_profiler`/`ui/...` 五包测试全绿。**本轮未出交付产物，号不动**（8.4） |
| 09-24 | **【副本】** 修「结果网格点过某一格之后，那格的主色底**只进不出**」（取证、方案与落地见 6.11，`1.10.0+ui`）：全仓没有任何一条清除路径，焦点早已回到编辑器，而格级选中唯一的消费者 `Ctrl+C` 挂在 `key.Filter{Focus: &g.gridTag}` 上、随焦点一起失效，屏幕上留下的是一块**没有任何功能跟着的残影**。改成 `DataGrid` 每帧末尾自查 `gtx.Focused(&g.gridTag)`，不持焦即归零 `selectedRow/selectedCol/selectedWholeRow`（`clearSelectionIfUnfocused`）。**原方案里的「单帧闩」在同笔里被自己的负对照拆掉**：把 `focusLanded` 删干净之后四条闸门仍然全绿 ⇒ 另写探针实测「点格子那一帧末尾 `Focused()` 已经是真」，因为 `key.FocusCmd` 在 `e == nil` 时由 `Router.changeState` 并入 `changes[0]`、而 `Source.Focused` 读的正是它，且 `app/window.go` 的 `queue.Frame(frame)` 收尾顺序与测试夹具一致 ⇒ 闩是**观测不到的死代码 + 一条写错的注释**，连同字段一起删。闸门 `components/datagrid_focus_test.go` 4 条（`clickCellFrames` 逐帧 Move/Press/Release 而**不**用 `h.click`，为的就是能单独观察点击那一帧）。另两条教训也记进 6.11：`cellState` 把悬停与选中合成一个 `fill`，所以断言必须比 `OptionVisual` 的**档位**而不是比 `fill`（指针还停在格上时，撤掉清除也照样绿——第一版就是这么假通过的）；方案里「失焦后 Ctrl+C 复制不出来」那半条是**恒绿断言**（改坏前后都失败），换成「持焦时 Ctrl+C 真复制得出」的正向断言。行级 `Row.Selected`（跟踪页当前行、设置中心当前资产）不在范围内，那是业务状态不是指针痕迹。**像素闸门一字未增**，`themecheck` 仍 93 项 / 19 图 |
| 09-24 | **【副本】** SQL 查询接入 **PostgreSQL V1**：连接 + 对象树 + 查询执行 + 补全 + 源码查看（方案、八条拍板与逐文件落点见 6.12 / 6.12.6，`1.10.0+ui`）。驱动只可能是 `lib/pq v1.10.9`（Go 1.20 + Win7 + `CGO_ENABLED=0` 三重约束，pgx 要 go≥1.21；缓存里那个从未发布的 `v1.12.3` 按来源不可核对排除）；DSN 走新增的 `config.PostgresDSN` **URL 形式**、转义交给 `net/url` 而不是手写引号，`application_name` 随 DSN 送进服务端供 PG 侧把自己认出来；对象树按 **Oracle 的形状**（连接即定库，没有「全部数据库」一层），scope 切换用 `SET search_path TO "x"`，`relkind` 分 `r/p/f` 与 `v/m`、`prokind` 要 PG 11+（低版本由实机闸门 `Skipf` 说清楚，而不是把 42703 抛给用户）；系统 schema 走排除式白名单，且**任何路径都不把库名喂进 search_path**（PG 对不存在的条目**静默接受**，错了不报、只是切错库）。设置中心新增 PG 引擎档与默认端口 5432，`EngineBadge` 显式列 `POSTGRESQL`（落 `default` 会返回小写原文，而 `assetOrder` 按字符串排序 ⇒ 整排徽章跑到大写前面），资产表「类型」列宽由注释里的估算改成 `typeColWidth` 常量并由闸门实测（`POSTGRESQL=73px` vs 可用 `92−2×Pad8=76dp`）。切分器同笔补 `$tag$` 与 `` ` `` 两个引号态，后者修的是 MySQL 既存缺陷、与 PG 无关，回补基线时单独过板（见 §10.2）。V1 明确不含：PG 的 `CALL`/OUT 回读（右键菜单按 `execProcedureSupportedDialect` 白名单**不给这一档**，不留着入口让用户撞上「不支持的数据库类型」）、DDL 导出、对象重命名、索引节点、PG 跟踪。**闸门 38 条新增**（`postgres_test.go` 21、`dsn_test.go` 4、`profile_test.go` 4、`engine_test.go` 5、`badge_width_test.go` 1、`script_exec_test.go` 3）＋实机 `postgres_live_test.go`；**实机记为「未验」**：本机 5432 上确实有 `postgres.exe` 在听，但没有登记任何 PG 资产，`DBOPS_LIVE=postgresql` 实跑报 **FAIL 而不是 Skip**，按「没有凭据就记未验，绝不把 Skip 当通过」处理，凭据不由我猜（清单见 §10.3） |
| 09-24 | **【副本】** 按「review代码，测试程序，修复bug」把 6.12 那批 PG 代码逐行过了一遍，抓到 **6.12.7** 的两处，都是**不报错、只有真数据才看得见**的那一类：① `loadPostgresSchemaList` 的 `nspname NOT LIKE 'pg_%'` —— LIKE 里 `_` 是「任意单字符」通配，这条看着像 `HasPrefix("pg_")` 实际把 `pgx`、`pgs_data` 这类**合法用户 Schema** 一起排掉，对象树静默少节点、无日志，而 `isPostgresSystemSchema`（实机闸门拿它做断言）用的是字面前缀，两边**并不等价**，函数上那句「与查询条件里的过滤等价」是写错的注释 ⇒ 查询改 `NOT LIKE 'pg!_%' ESCAPE '!'`（没用 `left(nspname,3)`：那是 PG 10 才有的函数，而 schema/表这一档要在更老的服务器上跑得通）；② `postgresSourceSQL` 的函数/存储过程一档 `LIMIT 1` 前面没有 `ORDER BY`，重载在 `pg_proc` 里是同名多行、树里被 `DISTINCT proname` 压成一个名字 ⇒ 同一个节点连点两次可以给出不同的 DDL ⇒ 补 `ORDER BY p.oid`。**闸门 21→22 条**：新增 `TestPostgresSchemaListFilterMatchesGoPredicate` 不是文本断言，而是按 PG 的 LIKE 语义（`%`/`_`/escape 之后按字面）把 WHERE 里那条 LIKE 真的跑一遍，与 Go 口径比 13 个名字，两边排掉的必须是同一批 —— 文本断言只认那一串字符，改写法就得跟着改，语义对照认的是「排掉了谁」。**负对照逐条翻红**：摘掉 `ESCAPE '!'` ⇒ 文本条与语义条**一起红**（后者报 `"pgx"：Go 口径排掉=false，SQL 的 … 排掉=true`）；删掉 `ORDER BY p.oid` ⇒ `TestPostgresSourceSQLByKind` 红在「缺稳定的重载次序」。同一遍 review 查过并确认没问题的三处也记下：全仓再无第二处「LIKE 带裸 `_`」（`oracle_profiler/engine.go:515` 那三处只用 `%`，是主机名域匹配、有意为之）、`schemaMenuSQL` 的 PG 分支排在「非 MSSQL 返回空串」那道闸门**之前**不会被吞、视图档走 `regclass` 本身只解析一个对象不存在重载问题。10.3 的实机四查里第 ② 查随之改成**双向**（既不漏系统 schema，也不误杀 `pgx`/`pgaudit` 这类用户 schema），第 ④ 查补上「同名重载连点两次必须同一份 DDL」。**纯修错、无新能力 ⇒ 按 8.4 走 PATCH 到 `1.10.1+ui`**，`go.mod`、vendored `gioui`、业务逻辑零改动，`themecheck` 仍 93 项 / 19 图 |
| 09-24 | **【副本】** 回答「pgsql 还有什么没开发」时逐条走真代码（不是复述 6.12.3 的分档），抓到 **6.12.8**：PG 对象树右键「查看源码」**在界面上根本走不通** —— 点开只报 `读取源码失败: 不支持的数据库类型 "postgresql"`。根因是两层错位：1.10.0 把 PG 的源码查询生成器 `postgresSourceSQL` 只接进了 `view.go` 的 `schemaMenuSQL`，而 `schemaMenuSQL` 连同 `handleSchemaMenuAction` 末段自 #46（撤掉「选中对象后自动生成查询语句」）起就是**不可达代码** —— 五个 action 全在前面提前 `return`，`schemaMenuItems()` 也只发这五种。**闸门为什么两遍都没抓到**（这一条比缺陷本身更值得记）：`TestPostgresSourceSQLByKind` 钉的是生成器、实机闸门第 5 步也是**直接调生成器**再自己发查询，而真调用方 `loadSchemaSource` / `startSchemaSourceView` **全仓零测试**（三家老方言同样没有）—— 「SQL 长什么样」验了两遍，「谁去发它」一遍没验。修法三条同笔：① `loadSchemaSource` 补 `case config.ProfilePostgres`，复用生成器，落在**单列 `sql.Row` 那一支**（6.12.3 的 V3 留的前置问题「`if p.Type != config.ProfileMySQL` 那句落哪一支」就此答掉：`pg_get_viewdef`/`pg_get_functiondef` 单列单行，与 MySQL `SHOW CREATE` 的多列形状不同）；② 删掉不可达的 `schemaMenuSQL`、`schemaNodeObjectName` 与末段（连一个早已没人发的 `edit_view` action），留着它的代价不是几行死代码，是**下一个人还会照着它以为这条链是通的**；③ 实机闸门第 5 步改调 `NewView().loadSchemaSource(...)`，让下次真连库跑的是界面那条路。**新闸门 3 条**（`postgres_test.go` 22 → 24）：`TestLoadSchemaSourceDispatchesByDialect`（四方言各一条，假驱动收下真发出去的语句与绑定参数：MSSQL 走 `@p1` 绑定、Oracle 三个 `:n`、MySQL 从多列里挑 `Create View` 那一列、PG 两条分别是 `pg_get_viewdef` 与带 `ORDER BY p.oid LIMIT 1` 的 `pg_get_functiondef`）、`TestLoadSchemaSourceRejectsUnknownDialect`（`db2` 与 PG 的表 ⇒ 报错**且一条 SQL 都不许多发**，把 6.12.6 那句「兜底不得回落成 T-SQL 的 `OBJECT_DEFINITION`」从断字符串升级成断零条查询）、`TestSchemaMenuItemsHideUnsupportedActions`。夹具补 `openMetadataDriver`（`loadSchemaSource` 自己 `sql.Open`，要驱动名不是 `*sql.DB`；`scope` 传空串跳过会话语句，「只收到一条查询」才只盯业务 SQL）。**负对照逐条翻红**：把 PG 的 case 换成认不出的类型 ⇒ 两条子用例红在 `不支持的数据库类型 "postgresql"`，**与用户看到的那句原话一字不差**；把 `schemaRenameSupportedDialect` 改成恒真 ⇒ 红在 `PostgreSQL 表菜单 = "复制名称 \| 重命名 \| 导出表结构"`。顺带收口第二类同形缺陷：「重命名」「导出表结构」对 PG 也是**入口给了、能力没有**（`schemaRenameSQL`/`generateTableDDL` 都落 `default:`），按 6.3.5 为执行存储过程定下的口径（`execProcedureSupportedDialect`：给一个点开就报错的入口不如不给）把三处各写各的判断收成一张支持面 `schemaMenuActionSupported(action, type)`，`source`→四家、`rename`/`export_schema`→三家、`execute_procedure`→原谓词；**「认不出资产（`p == nil`）时保留全部入口」这条老规矩原样保留**。要说清的两点：这不是「PG 少了两个功能」，那两项上一版点了也只是报错；也不是把它们做了，V3 接上 `ALTER TABLE … RENAME TO` 与 PG 版 DDL generator 时只需在 `schemaRenameSupportedDialect` 加一档，菜单自己会回来。同一遍还**更正 6.12.7 的两处口径**：那句「`schemaMenuSQL` 的 PG 分支排在……不会被吞」字面没错而结论是错的（分支根本到不了），而 B 那条写的用户症状「连点两次查看创建脚本换了一份」在界面上不可能发生。**「PG 查看源码」的能力起点因此是 `1.10.2+ui` 而不是 `1.10.0+ui`**。定档走 **PATCH**：无新引擎、无新字段，界面上多出一条能用的源码查看属**兑现 1.10.0 已承诺的能力**而不是新增，理由完整写在 6.12.8 末段。`go.mod`、vendored `gioui`、业务逻辑零改动；`themecheck` 仍 93 项 / 19 图；实机四查**仍是未验**（差的还是那一条凭据） |
| 09-24 | **【副本】** 按用户「配置数据连接的框子，文本没显示全，并且还有数据发残留的问题」（两张截图：一张组合中途、一张八个框都填了 `pq`）修「编辑数据库连接」表单里 **IME 预编辑串画到框外**。根因两条都在 vendored 驱动 `third_party/gioui/app/os_windows.go`，**本模块业务代码零改动**：① `ImmSetCompositionWindow` 的锚点是**系统自绘那行字的左上角**，而 Gio 传的是 `sel.Caret.Pos.Add(f32.Pt(0, sel.Caret.Descent))`＝**光标底边**，于是整串往下差一整个行高——`theme.InputHeight = 28` dp 的框在实测 PxPerDp≈1.3928 下是 39px，扣掉 6dp 内缩只剩约 22px 正文带，底边锚点必然落到框外；② 那个位置**只在 `WM_IME_STARTCOMPOSITION` 里设一次**，微软拼音在一次组合会话内不再重发它，所以正文一增长锚点就原地不动。用户报的两半由同一处解释：**「文本没显示全」＝正在拼的字画到框外、框内看不见**（截图里框内只有已提交的 `pq`，硬边黑体那行悬在框下沿、压住下一个标签），**「数据残留」＝组合被外部打断（Shift 切中英 / Esc）后那半截系统自绘的字还在框外**。取证是逐像素读截图（`System.Drawing` 裁条 + 取色）而不是推断：量到游离字形落在框下沿之外、横向钉在 x≈1005（正文起点）而光标在 ≈1030。**修法**：抽出 `positionIMECaret(imc)`，**两个锚点分开定**——组合窗改传**光标顶边**（`Pos - Ascent`；这里的 `Caret.Pos` 已含 `single_line_editor.go` 的 `caretPos.Y += verticalOffsetPx` 居中补偿），候选窗仍传**底边**（候选列表是从锚点**向下**展开的，挂顶边会盖住正在输入的这行）；并在 `WM_IME_COMPOSITION` 开头**每次预览都重算**。**排除掉的四条假设**（记下来免得重走）：① 表单串了 editor 状态——`layoutFields` 传的是 `&v.Alias` 等八个各自独立的字段；② 缓冲里混进换行画出第二行——上一轮已在无头里证伪，且那个游离字形是硬边 GDI、不是 Gio 的字形；③ 垂直裁切——降部下方还有约 8px 余量、大写带只偏低约 5.5px，不是 clip；④ `components.TextField` 绕过 `widget.Editor`——它走 `material.Editor`。**两条没走的修法**：把系统那份挪到屏外（IME 会夹取坐标，可能把残影钉在客户区角落，等于制造一个新的残留）；改 `imeBuffered` 极性（没有可复现路径时那是猜）。**一条没猜掉的矛盾照原样记**：用 `input.Router` 搭的无头探针在聚焦的 `widget.Editor` 上第 0 帧报 `TextInputState=Open`、其后 `Keep`，按 6.5 与 09-23 那行的逻辑 `imeBuffered` 应为真、Gio 该在框内画出预览，可截图里框内没有——**本批的修法在两种状态下都成立**（锚点分两处定），所以先修锚点，把「框内该不该同时出现两份」留作实机问句（§10.3 新增那条的 ⑥⑦）。**闸门**：gofmt 干净；全量 test 14 包 `ok`；vet(amd64+386) exit 0；`themecheck` **93 项 / 19 图不变**（改的是系统 IME 窗口的锚点，不进 Gio 的绘制管线）；`./internal/...` 那几路不编译独立模块 `third_party/gioui`，故另在 `third_party/gioui/` 里 `go build ./app/...`，amd64/386 各一次。**驱动代码进不了进程内闸门，验收全在 §10.3 新增的九项实机清单**。**按 8.4 递增 PATCH 到 `1.10.3+ui`**（纯修错、无新能力；两份产物哈希见第九节，那里还记了本批中途一次插错位置导致的重编）。**基线同源**：`d:\Codes\DevTools\db_ops_studio` 同一文件的 `:525-526` 至今两个 `Imm*Window` 都传 `icaret`、且只有一个调用点，**回补需另行授权，本批没动基线** |
| 09-24 | **【副本】** 按用户「pgsql测试连接报错提示：测试失败: pq: SSL is not enabled on the server。本机pg库密码123456，你测试完跟我讲」修 **PG 在无 TLS 实例上一条连接都建不起来**（取证、三条路的取舍与待拍那条见 6.12.9）。**根因不是配置错**：`lib/pq` 在 DSN 里不写 `sslmode` 时按 `require` 处理，而 `require` 撞见 `ssl = off` 的服务端是**直接失败、不降级成明文**（`conn.go:34` 的导出哨兵 `pq.ErrSSLNotSupported`，文案正是用户那句原话），且驱动**根本没有 `psql` 那个 `prefer` 档** —— 「服务端支持才加密」在一条连接串里做不到。另有一条同源的假承诺：`dsn.go` 注释让用户「在资产 `Options` 里显式设 `sslmode=disable`」，而**全仓没有任何界面写得出这个键**（`collectForm` 只有 Oracle 会写 `Options`）。**先复现再改**：用用户给的凭据实机跑 `DBOPS_LIVE=postgresql`，FAIL 在那句 SSL 错误上，症状与报告逐字对上。**修法两条**：① 连接串**永远显式写出** `sslmode`，缺省 `disable`（`PostgresSSLMode()` 与其余三家驱动的缺省同口径 —— `go-mssqldb` 的 `encrypt` 缺省 `EncryptionOff`、MySQL 侧不带 `tls`，PG 是唯一的例外）；② 设置中心的 PG 表单多一格**「连接加密 (sslmode)」**（只在这一档出现，其余引擎那一格留空、行高不变），把选择摆在界面上而不是藏进缺省值。`verify-ca`/`verify-full` **没上界面**：本工具没有放根证书的地方，摆上去只换来更难读的驱动报错。**排除掉的两条路**：应用层模拟 `prefer`（两遍握手两遍认证，会把「密码错误」埋进第一趟）；只对 loopback 自动降级（同一份配置换台机器行为就变，且 `127.0.0.1` 与端口转发到本地的实例分不出来）。**闸门**：`dsn_test.go` 把「只在配了才下发」那条期望整个换成 `TestPostgresDSNAlwaysStatesSSLMode`（6 档输入 × 方法返回值 + `pq.ParseURL` 反解）；`settings/engine_test.go` 5 → 8 条（双向往返、非 PG 引擎不得漏写 `Options`、下标越界落回缺省）。**负对照两处都真翻红**：改回「只在 require 才写参数」⇒ 两条测试一起红在「连接串里的 sslmode = ""」；实机 2c 段把档位翻成 `require` 重连 ⇒ 复现出 `pq: SSL is not enabled on the server`，**与用户报的那句一字不差**，这同时反证修复打在同一根因上而非绕过。**顺带修掉一处恒绿**：`postgres_live_test.go` 原来只看「列出来的第一个 schema」，本机 `appointment` 恰好只有表、没有视图/函数/过程，于是第 5 段源码查询一个对象都没拿到还整条绿；改成逐 schema 扫到四档各有一个为止，样本为空时明写「本轮没跑到（不算通过）」。**实机首验结果**：PG 15.3 / `ssl = off` / 18 个用户 schema，①`application_name`、②schema 树排除方向、③`SET search_path` 三查闭合，④只闭合**函数**一档（`billing.prevent_payment_ledger_mutation` 190 字符 DDL 走的是动作层 `loadSchemaSource`），**视图与存储过程本机没有对象、真库上仍未验**。**九项闸门全绿**：gofmt 干净、14 包 test `ok`、vet(amd64+386) exit 0、`themecheck` 93 项/19 图一字未变（编辑表单从来不在离屏夹具里）、`build.sh` 两份产物。**一条待拍**：默认不加密在医疗现场可能触及「数据库传输加密」的合规口径，缺省档要不要翻成 `require` 由用户定（翻面要同时动 `PostgresSSLMode()` 的兜底与 `pgSSLModes` 的顺序，代价是没配过的旧资产在无 TLS 实例上会重新连不上）。**该条同日已拍板：维持 A** —— 缺省仍是 `disable`，要不要加密改由界面上的勾选框显式给（见 6.13 开头与 6.13.7）。**按 8.4 递增 MINOR 到 `1.11.0+ui`**（新增一个按资产持久化的连接参数与一格界面控件，不是纯修错）。**基线**：`db_ops_studio` 没有 PG 这一档，本批**不涉及基线**，未动 |
| 09-24 | **【副本】** PostgreSQL 对象树补**「数据库」层**、页签作用域拆成「库 ＋ Schema」两格（`1.13.0+ui`；按用户「修改吧」放行 6.14 那一刀。缘起、四条口径、改动面与落地结果见 6.14）。**缘起是一次答错**：用户并排对比后问「为什么查看表的名字和 navicat 不一样」，我先答「两边连的不是同一个库」，被顶回「确定是同一个库，都是本机的库」；实查（`psql` 只读）结论是**同一台实例、不同数据库**——本工具的 PG 树只有 `连接 → Schema → 分类 → 对象` 四层，资产 `pgsql` 里填 `postgres` 就只看得见 `postgres` 的 18 个 schema，而 Navicat 是 `连接 → 数据库 → Schema → …`。同名 schema 在不同库里内容完全不同（`postgres` 与 `lingshu` 都有 `public`），这就是「表名不一样」的直接来源。**所以这不是缺陷而是层级缺档**：换库要回设置中心再建一条资产。**改法**：`loadPostgresDatabaseList`（`postgres.go:76`）按 `NOT datistemplate AND datallowconn AND has_database_privilege(…,'CONNECT')` 列库（三条都在 SQL 里，Go 侧**不建第二份谓词**，见 6.14.2 那条 `pg_%` 教训），schema 一层的入口从连接节点挪到库节点（`postgres.go:112`）并给每个节点补所属库；跨库目录读取按库拨号（`view.go:1066` 判据、`view.go:1084` 取连接：本库走热池，别的手开一条 `MaxOpenConns(2)` 用完就关 —— 热池键里没有库名，塞进去就是本机 12 库 × 4 连接的常驻后端，直接撞 <500MB 那条线）。**页签两格拆分**是这一刀的承重墙：`QueryPage.Schema`（新）只给 PG 用、装 `search_path`，`page.Database` 回归「真的库」，`resolveExecTarget`（`view.go:734`）一处算清两格，其余三家的读法由表驱动逐条复现（MSSQL 仍是空 DSN ＋ `USE`、MySQL 拨库、Oracle 的 `Database` 格本来就是 Schema）。**两处静默缺陷是负对照抓出来的、不是 review 看出来的**：① `schemaActionTarget` 沿用 Oracle 的 `if node.Schema != ""` —— 新的库节点 `Schema` 恒空而 `Payload` 恰是库名，于是**库名会顺退路进 `search_path`**，PG 对认不出的项不报错也不提示，症状是之后所有非限定名统统查不到，改走 `postgresNodeSchema`（`postgres.go:38`，`NodeType == "database"` 硬返回空串）；② 补层之后 `syncDatabaseOptions` 的 `page.Database = opts[0]` 兜底含义变了，那一格现在是「树里第一个展开出来的库」，新页签会静默绑到一个用户在界面上看不出来的库（定库只发生在连接时），改为 PG 先取资产里填的那个（`view.go:2450`）。**闸门**：离线新增 7 条（`scope_split_test.go`：拨号判据 11 例、两格拆分 10 例、`applyNodeScopeToPage` 7 例、catalog 键、工具栏默认 ＋ MSSQL 负对照、点击链、右键动作跨库 3 段）＋ `postgres_test.go` 4 条盯 SQL 与节点形状 ＋ 实机新增 `TestLivePostgresCrossDatabaseTree`。点击链那条按 6.8 走真实函数序列（`selectDatabaseNode` → 两帧 `syncDatabaseOptions` → `addPage`），两段负对照都做了变异验证——**第一段第一次写出来是恒绿的**：隔着一次 `addPage` 时「作用域一次性消费」已先把 `activeScope` 清零，删掉 `else` 归零那句也测不出来，改成「连着选两个节点、中间不建页」才红（`back.Schema = "iam"`）。**实机输出**（本机 PG 15.3，只读探针，未建未删对象）：`postgres` → `current_database() = "go_task_api"`、跨库列出 `public` 的 5 张表、跨库读到 `his.uuid_generate_v1` 源码 161 字符、**对照组**（同一节点同一作用域只把连接换回本库）读不到、端到端 `SELECT COUNT(*) FROM "projects"` 在 `go_task_api.public` 查得 2 行。**未验两条照实记**：跨库读**视图**源码——本机 12 个可连库的非系统视图与存储过程逐库计数全为 0，样本为空不算通过；树多一层后的界面（缩进/行高/150%·175% 缩放）留给用户实机判。**一个本轮新增的界面开口**：PG 的 `page.Schema` 现在界面上没有任何指示器（工具栏那一列已经是库），数据对但用户读不出「这个页签的非限定名解析到哪个 Schema」——补第二格下拉还是露在标题上属界面决策，见 6.14.3。**§8.3 全绿**：gofmt 干净、14 包 test `ok`（`sql_query` 50.5s）、vet(amd64)＋vet(386) exit 0、`themecheck` 93 项 PASS / 0 FAIL 一字未变（本批没碰绘制管线）。`go.mod`、vendored `gioui` 零改动；MSSQL/MySQL/Oracle 的树与执行路径行为一字未变（由 `resolveExecTarget`/`applyNodeScopeToPage` 的表驱动负对照钉住）。**基线不涉及**：`db_ops_studio` 没有 PG，回补需另行授权 |
| 09-24 | **【副本】** 按用户「sql跟踪的导出，下拉之后，关闭移出下拉后点击其他位置，下拉框不会消失，而且鼠标滑过的背景色不是主题色，是灰色的。orcale跟踪的导出功能，点击没有下拉框。两个改成一致的效果」（两张 1.13.0+ui / windows-386 截图：SQL 跟踪展开着 JSON/CSV/TRC、Ora 跟踪点开什么都没有）把两处跟踪页的**「导出」下拉**收成一处（三条症状、两个根因与八处负对照见 **6.6.1**，`1.13.1+ui`）。<br>**两个根因互不相同，别当成 3.23 那一条的复发**：① SQL 跟踪「点外面不收起」——旧 `layoutExportOverlay` 的收起区只是 `event.Op(gtx.Ops, &v.exportDismiss)` **登记在原点上的零面积命中点**（不在任何 `clip.Rect` 里），界面上任何按下都不产生 Press；与 09-24 早上修 `SelectBox` 时第一次踩的那道工具栏 `Band` 裁剪同源，但**当时只扫了下拉框那一族、没扫按钮弹层这一族**。② 同页「划过是一片灰」——高亮取 `OptionVisual` 的**悬停档**，浅色彩色板里 `ColorHoverControl` `#E2E8F0` 与卡片**描边同值**、与卡片底 `ColorSurfaceContainerHigh` `#E8EDF3` 只差 6 个通道，整行铺底读起来就是灰。③ Ora 跟踪「点导出没有下拉框」——那份连 `op.Defer` 都没有，`op.Record` 之后就地 `call.Add`（旧 `view.go:425`/`:454`），整块弹层被 `Band` 重放时的 `clip.Rect{Max: 带子尺寸}` 裁成 44dp 里的一条，画不出也就点不着；那一版连收起区都没建，所以「不收起」在这页根本来不及表现。<br>**改法是收成一处，不是修两份**：新增 `components.ActionMenu`（一颗按钮开一列命令；与 `SelectBox` 的区别是它没有「当前值」，每行都是动作、落定即收起），两页各删自己那份手写弹层接上去，整窗 dismiss 从 `select_box.go` 抽成包内共用函数由两边同调。§3.23 三条不变量一次做对：dismiss 与弹层**分两次 `op.Defer`**、dismiss 先登记＝更下层；卡片自带一块**不透传**的 `cardTag` 命中区接住 4dp 内衬与圆角缺口；行的点击队列**在收起判断之后照样排空**（否则就是 09-22 记过的「点条目只关菜单不办事」）。**灰那一档只在组件本地抬**：`actionMenuRowVisual` 给指针停住那行取**选中档** `PrimaryContainer/OnPrimaryContainer`，**`OptionVisual` 全局口径一字未动**（DataGrid 单元格与页签浮层的悬停必须留在 `ColorHoverControl`，那是 §6.9 过板接受的档位）。<br>**闸门净增 12 条**：组件层 `action_menu_test.go` 8 条（两套色板各自钉「画出来的是哪一档」，靠 `ActionMenu.rowBgs` 把「挑档」与「铺档」钉在一起——只测 `actionMenuRowVisual` 的返回值会漏掉 `layoutRow` 里那次传参），两页各 `export_menu_test.go` 2 条（一条钉「弹层之外两个落点都收起**且没落文件**」，一条从真的那一行落定后比对 `%TEMP%` 里的文件集合——断言导出**真的发生了**而不是 `OnSelect` 被调过）。全部走进程内 `input.Router`、Press/Release 跨帧、事件时间戳递增（§6.11 口径）。**八处负对照逐条真翻红**，第 1 条正是报回形状：收起区不 defer ⇒ 只红「带子以下空白」与「带子以下那颗按钮」两条、带子里那条对照组仍绿；弹层不 defer ⇒ 红在「点带子以下的第 2 行没落定」；悬停退回中性档 ⇒ 两条颜色用例红在 `{26 32 46}` ≠ `{30 58 95}`；删 `cardTag` ⇒ 内衬那条与「弹层挡住正文按钮」那条红；两次 defer 换序 ⇒ 三条命中区用例红；整块弹层套 `PassOp`（MSSQL 旧形状）⇒「点弹层覆盖到的位置还点着了下面的按钮」红；摘掉导出按钮 `OnClick`、撤掉 Stack 第二项 ⇒ 两页各自那两条红。<br>**夹具两处坑一并记下**：组件夹具那颗「导出」按钮放进 `gio.Flexed(1, …)` 时回调必须回报真实尺寸（`gio.Spacer{}.Layout`），否则按钮贴回左端、命中区扫不到（同「Rigid 当弹簧」那条不变量）；模块层夹具**不能用 `t.TempDir()`**——`diagnostics` 两个日志器经 `sync.Once` 打开 `%APPDATA%\DBOpsStudio2026\*.log` 且**从不关句柄**，Windows 上断言全绿仍报 `TempDir RemoveAll cleanup: … being used by another process`，改成可复用的 `%TEMP%` 目录 ＋ 跑前记基线文件集 ＋ 只清本轮新建的 `trace-*`。<br>**同一根因还剩一处没动**：MSSQL 的「高级筛选」面板 `layoutAdvancedOverlay`（`view.go:444-446`）仍是 `defer pointer.PassOp{}` ＋ 零面积 `event.Op(&v.advancedDismiss)`，因此同样点外面不收起；它靠面板里的「取消/应用」能关，而用户这次只点名了「导出」，按「只改点名的那一行」的口径留作**待拍项**（一并换到 `ActionMenu` 或直接复用 `layoutDismissArea` 随时可做）。<br>**2026-09-25 对本行两处更正**：① 「零面积命中点」这个因是**错的**——那块区域有面积，只是继承的是 `Band` 重放时那道 `clip.Rect{Max: 带子尺寸}`，所以「带子里收得掉、带子以下收不掉」，由 §6.6.3 的对照 B 证伪（真是零面积该两处都红）；② 那一处待拍项已在 **`1.14.1+ui`** 落地，见 §6.6.3 与本节同日那行。<br>**无新能力、纯修错 ⇒ 按 8.4 走 PATCH 到 `1.13.1+ui`**（两份产物各 −2,560 字节，哈希见第九节）。`go.mod`、vendored `gioui`、导出与文件写出逻辑零改动；`themecheck` 仍 93 项 PASS / 0 FAIL（本批不进像素夹具，菜单行的颜色档由组件层闸门在两套餐板上各自钉住）。八处负对照在**构建之后**又逐条重跑一遍、还原后拿 `cmp` 与产物同版核对，所以「表里那对哈希＝文档所述」有独立证据。**实机未验**：新的高亮档在真机上是否过亮、150%/175% 缩放下弹层下垂量与第 3 行是否被窗口底切到，见 §10.3 同日那条。**基线同源存在这三条缺陷**（同一族手写弹层），**回补需另行授权** |
| 09-24 | **【副本】** 按用户「sql跟踪的获取主机名，设置成按钮，本机按钮。默认勾选，查看本机的数据，去掉勾选查询所有的。」（截图红框圈住工具栏那颗 `DESKTOP-7D8BT ⟳`）把 SQL 跟踪工具栏那格**预填了主机名的文本框**换成「本机」勾选框（根因、口径与六处负对照见 **6.6.2**，`1.14.0+ui`）。<br>**那颗文本框不是标签而是隐藏过滤器**：`HostInput` 在 `NewView` 里被 `os.Hostname()` 预填，进页面第一眼的列表已经被按本机名**子串**裁过一轮，而 placeholder 写的「全部主机」这个默认档从不显示——用户要的「按钮／默认勾选／去掉看全部」正是把这条隐藏状态翻成显式控件。<br>**两条豁免是地基，不是防御性冗余**：① 读 `BuildXEventSessionDDL` 发现 `ADD EVENT sqlserver.xml_deadlock_report`（`engine.go:284`）**没有 ACTION 子句**，这类事件根本没有 `client_hostname`，默认档要是把空主机名筛掉，「死锁/阻塞」那颗芯片就变成**永远查不出东西、而且不报错**的控件（正是本副本反复记的「功能像没实现但不报错」形状）；② `os.Hostname()` 失败时本机名为空 ⇒ 这一档不启用，宁可显示全部也不把整张列表判成空。③ 另一条陷阱是**必空合取**：勾「本机」又手填主机名时若两档同时生效，永远命中不到同一个 `client_hostname`，「高级筛选」等于静默失效 —— 故 `hostFilters` 明写**手填那格赢**。<br>**匹配口径从子串换成取主机主体相等**（`SplitN(name,".",2)`，与 Oracle 页 `sameMachine` 同族）：FQDN 与短名算同一台，而 `DESKTOP-7D8BT2` 这种撞前缀的别机不能混进来 —— 旧的 `Contains` 会把这台一起放进来，采样点刻意挑在两条算法分岔处。<br>**控件形状沿用既有先例**：`material.CheckBox` + `theme.ColorOnSurfaceVariant`/`theme.FontSmall`，与 Oracle 跟踪页的「本机」同名控件同形（两页不该长两套）；`localHostName` 在 `NewView` 取一次，不在每帧跑 `filter()` 时走系统调用。<br>**闸门净增 4 条 / 14 个采样点**（`host_filter_test.go`，新文件）：`hostFilters` 5 行表钉优先关系（含「手填那格只有空格＝没填」）、`Match` 7 行表 + 2 条例外钉匹配口径、交互 2 条走进程内 `input.Router` 跨帧点击（真扫到「本机」的命中区、点下去真的换作用域；直接 `Value = false` 证明不了屏幕上有一颗点得到的勾选框）。承载扫描的 `reveal()` 由上一轮的 `revealExport` 泛化，左边界从 `menuWindow-360` 放宽到 `-520`——「本机」现在是右组**第一**颗控件。**六处负对照逐条真翻红**：删「取消勾选⇒不登记本机名」⇒ 两条红；去掉「事件主机名空⇒放行」⇒ **三条**独立用例一起红（含既有的 `TestRefreshRowsMarksStableSelectedEvent`，说明这条豁免不只服务新用例）；删默认勾选 ⇒ 交互条红；勾选框回报零尺寸 ⇒ 「右半区扫不到命中区」；退回 `Contains` ⇒ 撞名前缀那行红；两档同时生效 ⇒ 优先表 + `TestMSSQLAdvancedHostStillWins` 红。还原后逐文件 `cmp` 与产物同版核对。<br>**夹具坑一条**：种子事件直接塞 `v.Events`（没有会话可 drain），而 `Layout` 只在 `rowsDirty`／筛选串变化／选中项变化时才重排行 ⇒ 第一次断言前必须自己 `v.refreshRows()`，否则默认档可见行断成 `[]`。<br>**没顺手统一的一处不对称**：Oracle 页的同名「本机」控件**默认未勾选**（`oracle_profiler/view.go:47` 零值），且标签字号是非 token 的 `unit.Sp(10.5)`；本轮只点名 SQL 跟踪，按「只改点名的那一行」的口径留作待拍（见 §10.3 同日那条 ④）。<br>**按 8.4 递增 MINOR 到 `1.14.0+ui`**：新增一颗用户可见控件与「本机／全部」一键切换的交互，且旧文本框那条**默认已在过滤**的隐藏语义被显式化——不是纯修错；不动配置与存储格式、不删已发布能力（手填主机名仍在高级筛选里）⇒ 不是 MAJOR。<br>**§8.3 全绿**：gofmt 干净、14 包 test `ok`、vet(amd64)＋vet(386) exit 0、`themecheck` 93 项 PASS / 0 FAIL 一字未变（本批不进像素夹具，勾选框画在工具栏 `Band` 里、无新色档）。`go.mod`、vendored `gioui`、XEvents 会话 DDL 与导出逻辑零改动。**实机未验**：接上真实会话后本机名是否真与 `client_hostname` 对得上（现场机器常以 FQDN 上报）、无主机字段的死锁图仍留在列表、150%/175% 下右组排不排得开，见 §10.3。**基线**：`db_ops_studio` 那一页仍是预填主机名的文本框，**回补需另行授权** |
| 09-25 | **【副本】** 按用户「sql 查询的高级筛选按钮，点击之后的下拉框，没有在按钮下方。鼠标移出下拉框，点击其他位置不会消失，只有点击模糊搜索才会消失。」（附 1.13.0+ui / windows-386 截图：面板贴在窗口右沿、盖住「导出」那一列）修 SQL 跟踪「高级筛选」面板的三条症状（三句报回对两个根因、九条闸门与七处负对照见 **6.6.3**，`1.14.1+ui`）。这一条正是 6.6.1 末段记下的那个待拍项，用户点名之后落地。<br>**三句报回只有两个根因，第三句是第二句露出来的形状**：① 「不在按钮下方」——旧 `x := gtx.Constraints.Max.X - width`（HEAD `view.go:481`）锚的是**内容区右沿**而不是那颗按钮，工具栏右组是「本机 ⟩ 高级筛选 ⟩ 模糊搜索 ⟩ 导出」，按钮右边还压着两格，于是面板画到窗口右沿、顺手把「导出」那一列盖住。②③ 「移出点别处不收起 / 只有点模糊搜索才收起」——同一处：`defer pointer.PassOp{}` 罩着一次裸 `event.Op`（HEAD `view.go:441-442`），那块命中区没有矩形可接，就继承了工具栏 `Band` 重放时那道 `clip.Rect{Max: 带子尺寸}` ⇒ 只有 44dp 那一条接得住按下，而带子里最宽的那一格正是模糊搜索框。**所以 6.6.1 当年把同一形状写成「零面积命中点」是猜的**：本轮对照 B（收起区内联登记、不 defer）只红「带子以下」那一条、带子里那条仍绿，证伪了「零面积」（真是零面积该两处都红），文档已改。<br>**改法不另起机制**，把 `components.ActionMenu` 那三条不变量照搬到这份模块层弹层（`view.go:486-543`）：整窗 `DismissArea`（由 6.6.1 抽出的包内 `layoutDismissArea` 导出，`select_box.go:511-513` 与本页共用一份）单独一次 `op.Defer`、卡片自带一块**排在内容之前**的不透传命中区、整层不再套 `PassOp`（旧那层透传还意味着弹层覆盖到的位置会穿透点着正文网格）；锚点改成「只加按钮右边那几段的本帧实测宽度」（`view.go:462`）再由 `advancedPanelX` 做两级夹取，写死坐标在别的缩放档下扫不到。<br>**同页顺带查出、用户没报的一条**：旧实现根本没有卡片命中区，点面板自己的 12dp 内衬与圆角缺口就把它收起了。<br>**闸门净增 9 条**（`advanced_panel_test.go`，新文件；此前那一屏只测过纯函数 `advancedPanelX` 的表驱动，点击链一条没有）：三条按报回逐句对号（落点在按钮下方、精确到左沿 ±1px、带子里与带子以下各收起一次），另钉「点内衬不收起也不生效」「取消/应用真的走点击链」「与导出菜单互斥」，加三条尺寸推导的收据。**七处负对照逐条真跑，其中两处的结果是「全绿」而不是翻红**——这恰是本轮最贵的部分：C′ 给卡片命中区登记一个没人读的 tag 想冒充「撤走命中区」，**全绿**，因为 `Router.collect` 会替任何 tag `stateFor` 建出处理态、照样挡住下层（`third_party/gioui/io/input/router.go:807-810`），真对照得改成 `pointer.PassOp`；D1 把「收起当帧不再排卡片」改成早返回，也**全绿**（不透传的卡片命中区拦在前面，收起区收不到落在面板里的按下）——据此把 `action_menu.go:71-75` 与 `view.go:492-496` 两处注释从「不排就会只关不办事」改成实话，并说明留着是为了两份弹层不长成两套。还有一处**恒绿盲区被 E 翻出来**：改之前弹层高度钉成 `Min==Max==advancedPanelHeight`，那条「推导 == 真实尺寸」的对账比的是同一个数自己。<br>**一处 vendored 行为的坑**：「无界」不能写成 `Max.Y = 0`——这份 Gio 的 `Constraints.Constrain` 没有「`Max==0` 视作无界」那道判断，`Flex` 收尾拿它夹住总高 ⇒ 卡片夹成 0 高，而 `components.Card` 按 `dims.Size` 裁剪，画不出、里面每一格的命中区也一起没了（`view.go:509-514`，`advancedPopupMaxHeight = 1<<20`）。<br>**按 8.4 走 PATCH 到 `1.14.1+ui`**：无新能力、纯修交互缺陷，但产物要重出。**§8.3 全绿**：gofmt 干净、14 包 test `ok`（`mssql_profiler` 7.377s）、vet(amd64)＋vet(386) exit 0、`themecheck` 93 项 PASS / 0 FAIL 一字未变（本轮只动命中区与锚点，没有任何色档进出像素夹具）。`go.mod`、vendored `gioui`、筛选与 `BuildXEventSessionDDL`、导出写出零改动。**实机未验两条**（真实缩放档下面板会不会被窗口底切到、整窗收起对拖列宽/右键菜单/页签这些按下的连带副作用），见 §10.3 同日那条。**基线同源存在这两条缺陷**（`db_ops_studio/internal/modules/mssql_profiler/view.go:379-380` 的 `PassOp`＋裸 `event.Op`、`:419`/`:482` 的 `Max.X - width`），**回补需另行授权** |
| 09-25 | **【副本】** 按用户「sql查询的全库事件是什么功能，下拉只有一个，根据下拉的筛选增加下条件」（附 1.13.0+ui / windows-386 截图，红框圈住筛选行最右那颗下拉，展开后屏上只有一行「全库事件」）把 SQL 跟踪的**目标库下拉接上真条件**（报回原话、四条口径、八条闸门与七处负对照见 **6.6.4**，`1.15.0+ui`）。<br>**先答「是什么功能」：它是目标库筛选，但它从原型阶段起就一次也没筛过**。控件是 `view.go:39` 的 `TargetDB`，取值确实流进了 `FilterState.Database`（`view.go:351`），旧判据也真的读它（`if db != "" && db != "全库事件" && …`）——问题在候选：`NewView` 把它写成 `NewSelectBox([]string{"全库事件"}, "")`，**而那串唯一的字面量恰好就是「不按库筛」的哨兵**。所以「下拉只有一个」不是渲染坏了、不是候选没加载，是**唯一可选项 == 不筛选**这一结构本身：选它与不选它结果集一个字节都不差，用户看到的是一颗永远不变的控件。**根因的根因是哨兵在两处各写了一遍字面量**（下拉的候选表、判据的比较串），改哪一处都不会报错，于是它一直没接上。<br>**改法四条，每条都被症状逼着**：① 哨兵常量化并改名「全部数据库」（旧名既不指库也不指事件类型，用户看到它第一句问的就是「这是什么功能」——标签自解释程度不够是这一整轮的缘起）；② **候选取自留存事件**（`databaseOptions`：第 0 项恒为哨兵、大小写同名只留首次出现的拼写、空库名不入列、按码位定序），**刻意不查 `sys.databases`**——那要凭据、多一条查询，而且医疗现场一台实例几百个库，会把真正要选的那两三个埋进滚动条里；③ 重建时**按名字**恢复选中而不是按下标（新库插到前面就会悄悄换掉筛选条件，N1 就是这一条），且只在 `rowsDirty` 时跑、**排在 `Layout` 里 filter 比较之前**；④ 库名与主机名的不可见字符清理合成一份 `stripInvisible`（`engine.go:521,523` 两处入口，`cleanHostname` 删除）——XEvents 的 NUL/零宽填充会让**显示值**与**比较值**不是同一个串，少裁一边就是「选了下拉里那一行、列表却空掉」，与 §6.6.2 那条是同一族缺陷。<br>**两条刻意保留的不对称**（都不是漏改）：这一档**不**豁免没有库字段的事件，与「本机」那一档相反——那格是默认就开着的（豁免是为了不把死锁图凭空筛没），这格是用户当场选定的收窄条件，「只看 HIS 库」把没有库字段的死锁图暂时请出去可预期、选回哨兵就回来；下拉与「高级筛选」里的库名子串走**合取**，两格各管一格。<br>**闸门净增 8 条**（`target_db_test.go`，新文件，与前两份**共用同一份 `toolbarHarness`**）：3 条判分（`databaseOptions` 6 行表、`databaseMatch` 8 行表、与高级筛选的合取）+ 5 条逐帧驱动，其中**只有 1 条走完整真点击链**（`TestMSSQLTargetDBOptionsFollowEventsAndClick`：候选跟上事件 → 真点开下拉 → 真点弹层那一行 → 只剩该库的行 → 点回哨兵全回来），另 4 条按状态语义钉「新库插到前面时**按名字**保住已选」「库消失后落回哨兵」「被裁掉那一帧**同一帧** healed」「候选没变时不重排（比 `Options` 的切片指针）」——后四件的课题是重建与恢复、不是点得着与否，多铺四份点击扫描只会让夹具边界一漂就全红。为那根点击扫描在 `components.SelectBox` 上加了只读访问器 `Clicked()`（`select_box.go:103`，与 `Button.Clicked()` 同形）——测试扫不出自己的命中区就只能写死坐标，而写死坐标在别的缩放档下扫不到。<br>**两处踩坑值得记**：一是**中文库名按码位不是拼音**，我按拼音写期望值，红了才发现 `归`(U+5F52) 排在 `登`(U+767B) 前面，于是把「刻意不做 collate」写进注释与用例名，免得下一个人当 bug 改回去；二是 **N7 红得比预想更早**——把 `syncTargetDatabases()` 挪到 `refreshRows()` 之后不是「晚一帧」，`refreshRows` 会清掉 `rowsDirty`，那道守卫于是**永远不再放行**，重建整笔不跑（`Selected` 越界后 `Current()` 落回哨兵，夹具的前置断言先炸）。这条顺序不变量此前没有任何地方写着。<br>**按 8.4 递增 MINOR 到 `1.15.0+ui`**：一颗控件从「永远不变」变成「真能筛」、标签改名、候选开始跟着会话变动，都是用户看得见的新能力，不是纯修错；不动配置与存储格式、不删任何已发布能力（手填库名仍在高级筛选里）⇒ 不是 MAJOR。<br>**§8.3 全绿**：gofmt 干净、14 包 test `ok`（`mssql_profiler` 6.228s、`ui/components` 13.581s 带上 `Clicked()` 后仍绿）、vet(amd64)＋vet(386) exit 0、`themecheck` 93 项 PASS / 0 FAIL / 19 图一字未变（本批不进像素夹具：只加候选与判据，色档零进出）。`go.mod`、vendored `gioui`、XEvents 会话 DDL、导出写出、`FilterState` 结构体字段零改动。<br>**没顺手做的两件**：给这颗下拉加一枚库图标提升可发现性（120dp 固定宽会被图标挤短库名，且用户没报读不出「下拉是干什么的」而是报「只有一个选项」，属范围外）；把 Oracle 跟踪页对齐（那一页**没有**这颗控件，全仓库再无第二处「单项且哨兵自指」的下拉）。<br>**实机未验三条**（新标签读不读得懂、候选在真会话里是否真的跟着事件出现/消失、长库名在 150%/175% 下会不会被 120dp 裁掉），见 §10.3 同日那条。**基线同源**：`db_ops_studio/internal/modules/mssql_profiler/view.go:116` 仍是写死一项的候选、`filter.go:64` 仍是字面量哨兵，那颗下拉在基线上同样**永远筛不动**，**回补需另行授权** |
| 09-25 | **【副本】** 按用户「程序里所有的按钮，取消勾选之后背景多一圈背景，再就取消不掉背景了。把按钮周围一圈的灰色背景去掉。」（附 `1.13.0+ui` / windows-386 截图，红框圈住 SQL 跟踪工具栏最右那颗「滚屏」，勾选框底下一圈淡蓝椭圆）修**勾选框点完那一圈「取消不掉」的背景**，`1.15.1+ui`（报回原话、三条 vendored 事实、三个取舍与四组负对照见新增的 **6.6.5**，这里只记结论）。**那一圈不是勾选框的状态，是一笔没人收回的焦点**：`material/checkbox.go:38` 传给绘制层的 `hovered` 是「悬停**或**持焦」二者取或（开关同形，`switch.go:101`），而 `widget/button.go:157-160` 在 `gesture.KindPress` 且来源是指针时执行 `key.FocusCmd` 把焦点抢到自己身上，于是 `checkable.go:43-57` 那颗直径 34px 的 27% 蒙色椭圆一直点亮到用户点了界面别处为止——**它不挂在 `Value` 上**，所以「再点一下取消勾选」恰恰消不掉它，截图里那一格正是未勾选态却照样带圈。**修法**：新增 `internal/ui/components/checkbox.go`（`CheckBox`＋`Switch` 收在一处），在被包控件排完版之后、本帧被指针按住（`b.Pressed()`）时调用 §3.13 既有的 `releaseClickFocus` 把焦点**归还**给最近持焦的输入框（不是清空——清空会连带让 F5、Ctrl+Space 失去接收者；命令也必须在被包控件之后发，同一帧里后发的 `FocusCmd` 赢）；全仓库 9 处裸调用点（8 勾选框＋1 开关：API 请求头/查询参数行、两页跟踪的「本机」「滚屏」、全局设置三颗、SSL 两颗、「退出确认」开关、存储过程弹窗 BIT 参数）一起收口，`third_party/` **一字未改**（撤掉那次 `FocusCmd` 会连带改变指针派发，09-21 实测过：删掉它对象树双击闸门即翻红）。**本轮唯一有分岔的选择是闸门挂在 `Pressed()` 而不是「值翻转」**：键盘那条路只置 `pressedKey`（`widget/button.go:190`）、不碰 `gesture.Click.pressed`（`gesture/gesture.go:178,243`），按「翻转就归还」写会顺手废掉键盘激活与它唯一的焦点指示。**闸门净增 4＋2**：`checkbox_focus_test.go` 4 条（指针点击归还且归还到输入框／反向闸：键盘激活后焦点必须留着／开关同一件事／**走全仓库源码的「绕过即红」扫描**，最后一条才钉得住用户那句「程序里所有的」，前三条对它全部无感）＋ `cmd/themecheck` 2 处像素断言（三帧对照：静止／键盘持焦／鼠标**勾上再取消**，指针特意停在远处把悬停这条干扰项排掉，采样点由 `maxDiff` 在椭圆盒子里找出来不写死，色差不足 8 直接 FAIL 而不让「与静止同色」假绿；暗色实测 (52,69) 差 119、亮色 (56,68) 差 32）。四组负对照逐条真跑：撤掉归还那句 ⇒ 两条指针闸门＋两条像素闸门红；改成「值翻转就归还」⇒ 只有键盘闸门红、两条指针闸门照旧绿（这正是分岔点）；改成每帧无条件归还 ⇒ 键盘闸门红得**更早**，`FocusCmd` 根本落不到勾选框上；重新引入一处裸 `material.CheckBox(` ⇒ 扫描闸门红（改调用点过程中它就先红过一次）。§8.3 全量重跑：gofmt 干净、14 包测试全绿、vet amd64/386 零告警、`themecheck` **97 项像素断言 PASS / 0 FAIL / 21 图**（由 93/19 增到 97/21）。真机待验三件（九处逐一确认那圈没了、悬停档必须还在、高 DPI 下悬停与持焦的读法），见 §10.3 同日那条。**基线同源**：`db_ops_studio` 里裸调用点一个不少（6 处）且没有这层封装，那一圈在基线上同样点完就去不掉，差额是 `1.14.0+ui` 的「本机」与存储过程弹窗两处副本独有控件，**回补需另行授权**。**⚠ 本行只记到第一轮**：用户当场二次报回「还是没去掉」——归还焦点只撤掉了 `hovered` 这一个 bool 的一半，且 `CheckBoxStyle` 里那圈椭圆仍是悬停档；第二轮（`1.15.2+ui`）见下一行与 6.6.5-b，上面那句「悬停档必须还在」在第二轮被**反过来**了 |
| 09-25 | **【副本】** 按用户第二次报回「按钮的背景还是没去掉，再排查一下」把勾选框／开关周围那一圈**彻底不画**，`1.15.2+ui`（两条根因、为什么只能自己画、闸门与负对照 N5 见 **6.6.5-b**，这里只记结论）。**第一轮只撤了一个 bool 的一半**：`checkable.layout` 收到的 `hovered` 是 `Hovered() \|\| Focused()` 合成后的**单个**参数（`material/checkbox.go:38`），落笔只看它（`checkable.go:43-57`）——归还焦点只让 `Focused()` 恒假，**指针还压在框上时 `Hovered()` 照旧为真**，而「刚点完」正是指针必然还在的那一刻，用户视角与修之前没有区别。另有一条第一轮没查的：开关的按下墨盘按 `b.History()` 绘制（`switch.go:70-82`），记录要**满一秒**才剪（`widget/button.go:117-126`），设置中心又没有自绘循环 ⇒ 那枚灰盘一直留在最后一帧，**收焦点收不到它**。（还要记一句：用户报回那张图的页脚是 `1.13.0+ui`，现场跑的产物本来就不含第一轮的修复。）**修法**：`components/checkbox.go` 从「包一层 material」改成**照抄 material 的几何与配色、只撤掉那几行落笔**——判据与落笔都在**非导出**的 `checkable` 里，外面关不掉，而改 `third_party/` 是第一轮取舍 3 已经否掉的路。`layoutCheckIcon` 抄 `checkable.go:32-85` 撤 43-57、`layoutSwitch` 抄 `switch.go:41-131` 撤 70-82 与 98-104，`f32color` 的四个小函数逐式抄进本包（内部包 import 不进来）；**34dp 命中盒与开关的回报尺寸 `Pt(36,20)` 原样保留**，9 处调用点一像素不挪。`releaseClickFocus` 留着，但它管的已是回车重复点击（§3.13），与这一圈无关。**闸门净增 2＋4**：`mssql_profiler/checkable_focus_test.go` 2 条在**真视图**上点「滚屏」「本机」（那两颗先被 `NaturalWidths` 在 `gtx.Disabled()` 下量过一遍，命令被丢弃 ⇒ 只有视图自己的 `Layout` 能证明测量那一遍不翻值也不抢焦点）＋ `cmd/themecheck` 每模式 4 项（`:drawn` 正对照挡「整格没画所以三帧相同」的假绿，暗 222／亮 211；`ring-hover`／`ring-focus`／`ring-uncheck` 三条各自与静止帧整盒最大差 ≤2）。`checkableHaloShots` 重写为五帧的 `checkableRingShots`，悬停那帧要 `Move` 之后**连排两帧**（`Hovered()` 下一帧才为真）且夹具自报 `:setup` 挡假绿。**先红**：换掉画法、还没改闸门时旧的正对照立刻在两板各红一次（「持焦帧与静止帧只差 0(<8）」）。**负对照 N5**：把 `checkable.go:43-57` 三行原样抄回去、判据也照抄 `b.Hovered() \|\| gtx.Focused(b)` ⇒ `halo-dark:ring-hover`/`:ring-focus` 红（(52,69) 差 119）、`halo-light` 红（(56,68) 差 32），而 `:ring-uncheck` 与 `:drawn` 照旧绿——三条 `ring-*` 是三个不同探针，不是同一件事抄三遍；从备份撤回后 8/8 绿。§8.3 全量重跑：gofmt 干净、14 包测试全绿、vet amd64/386 零告警、`themecheck` **101 项 PASS / 0 FAIL / 21 图**（由 97 增到 101；亮色两帧改存 `checkbox-hover.png`／`checkbox-checked.png`）。**按 8.4 走 PATCH 到 `1.15.2+ui` 而不是复用 `1.15.1`**：1.15.1 的产物虽未交付但已在 `bin/` 落过盘，一个版本串只对应一份字节。**代价写明白**：勾选框与开关**从此没有悬停反馈**（那一圈就是 material 唯一的悬停档），实机若读成「划过去没反应」，改法是给悬停单开一档而不是把焦点还回来；照抄的画法会随 material 改版漂移，所以每处都标了 vendored 行号——四条真机待验（九处逐一、悬停档的读法、高 DPI 下抄的画法有无走形、开关墨盘不再残留）见 §10.3 同日那条。**基线同源**且第二轮之后要回补的是整个画法而非一行归还，**回补需另行授权** |
| 09-25 | **【副本】** 按用户「设置界面的数据库连接配置，文本框内的英文下半部被挡住了」（附 1770×1140 截图，页脚 `1.14.1+ui \| windows/386`，反推 PxPerDp≈1.39）修**定高输入框吃掉拉丁降部**，`1.15.3+ui`（机制、居中公式的关系、那条取证教训与 9 项像素闸门见新增的 **3.10.4**，这里只记结论）。**根因不在字体也不在居中公式，而在调用方给编辑器的那条约束带**：fork 的 `widget/editor.go` 的 `layout` 先按 `clip.Rect{Max: visibleDims.Size}` 入栈裁剪、**再**套 `op.Offset(0, verticalOffsetPx)`，而 `visibleDims.Size == Constraints.Constrain(内容高)` ⇒ **裁剪高就是带高本身**，向下的 `VerticalOffset` 还会从带底再吃掉等量像素。`components.TextField`（`textfield.go:46`）与 API 调试的 `layoutEditorBox`（`api_client/view.go:1031`）此前都写 `Inset{Top:6, Bottom:6}`，28dp 的格被压成 16dp 的带，而这套 UI 用 CJK 字族、12.5sp 拉丁墨水总高实测约 1.5em（1.45 档 19px），`g/p/q/y` 的降部恰好落在那条线以下——**不是画歪，是被夹掉**。两处现在只留横向内缩（带高 == 整格高），`SingleLineEditor` 的第三个调用点（`datagrid_filter.go:477` 列筛选面板）本来就没内缩 ⇒ **同族只有这两处**。顺带订正一条会引人走错路的性质：**`LineHeight` 从不移动字形**（首行基线恒在 `ceil(lineAscent)`，L 只按 `(L-contentHeight)/2` 决定选区/光标那一格多高，还要 `SelectionLineHeight=true` 才生效），所以带高小于墨水时**没有任何 L 写法救得回像素**——我中途给 L 加过一道 `max(带高, 墨水高)` 下限，随即撤回（它只在那几个像素已经被裁掉的情形里才起作用），`single_line_editor.go` 本轮**只有注释变化**、公式与 `8db175f` 逐字相同。**闸门 9 项**（`cmd/themecheck`：`field-ink` 七档缩放 1.00/1.25/1.40/1.45/1.50/1.75/2.00 ＋ `field-ink-ctl` 两条负对照），判据是**同一取样窗内**「真框里的墨迹行数 == 裸 `material.Editor` 参照的自然行数」（参照与盒共用一个 `inkWindow`，窗口不一致会让参照虚高一行、量出假失败）；负对照走修复前的旧几何，1.00 档给 11<14、1.45 档给 17<19，而**旧几何在 1.40/1.50/2.00 恰好装得下 ⇒ 那三档不拿它当对照**（恒绿的负对照等于没断言）。**同批报回的第二句「下拉框的文本显示也是下半部分被裁切了」没有复现，本档不声称修过它**：查清的是**标签与编辑器受同一条不变量约束**（`widget.Label` 压的也是 `clip.Rect{Max: cs.Max}`，`label.go:73,90`，所以「走标签」并不免疫），区别只在**没人把收起态那一格的带压小**——逐缩放量到格高 28/35/41/42/49/56px 对墨水 12/15/17/17/20/23px，最紧一档（1.45：格 41、墨迹 [+14..+30]）下沿仍留 11px，且用户那张截图里 "PostgreSQL (Pure Go / lib/pq)" 四行降部完好。两种读法各自要现场回答什么，写在 §10.3 那条里（**展开态弹层末行是半行**属 `popupLimit` 收口的既有设计、是 `select_box_popup_test.go` 的断言项，要改口径需拍板，我没擅自动它；**带图标的下拉**走 `IconText` 那条重放宏的路径，本轮未量）。**一条取证教训**：`gioui.org/gpu/headless` 的 `Window.Frame` 只把 ops 交给 GPU、**不跑 input 路由**，`key.FocusCmd` 无人处理、`gtx.Focused(tag)` 恒假，而 `paintSelection`/`paintCaret` 都要求焦点 ⇒ **选区与光标在这类离屏窗口里永远画不出来**；探针里那段「三帧循环等焦点」是白费的（我曾把字母 `l` 当成光标画出来了），已删并把局限写进 `cmd/editorprobe` 文件头。**vendored `third_party/` 一字未改**、`go.mod`/`go.sum` 本批未动。§8.3 全量重跑：gofmt 干净、14 包测试全绿、vet amd64/386 零告警、`themecheck` **110 项 PASS / 0 FAIL / 21 图**（由 101 增到 110，图张数不变因为本批九项只采样不落盘）。**基线同源**：`db_ops_studio` 里那两处同样是上下各 6dp 的内缩，输入框在基线上也裁降部，**回补需另行授权** |
| 09-25 | **【副本】** 按用户「设置里加一行『退出时关闭所有连接』」（附红框截图）落地该开关，并把它承诺的清理修成真的——**代码已进副本、产物未出**（版本号留给 §6.15–§6.19 那一次交付构建，故本节不带 `+ui` 号）。**与直觉相反的起点**：截图那四件事（断 SSH/SFTP、停监控并删 XEvents、关连接池）**今天已经在做**，链路是 `main.go` 的 `defer shell.Shutdown(ctx)` → 按 `views` 注册顺序逐个关，注册顺序还恰好是对的（MSSQL 的 `ALTER EVENT SESSION … STATE = STOP` + `DROP` 要在**自己那条还活着的连接**上发，先关 SQL 查询那步的热池就发不出去了）。所以这一条不是「补上没做的清理」，而是**给一份没人能验证、且有三处会静默少关的清理加开关**：① `shell.go` 旧代码 `if err != nil { return err }` —— Oracle 的 `Close` 在远端已断时必报错，于是后面的热池、API、**全部 SSH 会话**一个都不关；② 预算 5 秒 vs Oracle 最多 3 秒 + SSH **逐页串行**每页最多 2 秒 ⇒ **开两三个页签就能吃光**，而预算一旦用尽是「后面的模块一个都不关」；③ `ssh_terminal` 的 `Stop()`/`Shutdown` 收到的 ctx 被忽略，超时救不了正在阻塞的那一步。修法按「把关闭过程变成可断言的」来：错误**收集**后 `errors.Join` 并带 `%T`（这一句原样进 startup.log，只有一句 `connection closed` 没法定位是谁没关干净）、总预算收成 `shutdownBudget = 8s` 具名常量、**每模块再发一份 4 秒子预算**（`shutdownStageBudget`，把上界从「模块数 × 各自内部超时」压成「子预算」）、预算用尽后 `break` 且 select 之后再复查一次 ctx、SSH 各页签改**并行**停机（`shutdownTabsConcurrently`，一页一份错误按下标归位，汇总顺序仍等于页签顺序）、`Engine.Stop(ctx)` 的等待改成 `run.done`/`ctx.Done()`/`stopWaitGrace` 三档谁先到算谁、`View.Shutdown` 开头查 ctx（`sftpClient.Close()` 会在一条死 TCP 上写请求而不再返回，正是该跳过的那步）。开关侧：`CloseConnectionsOnExit *bool`（**必须指针**——默认是 On，而 `bool` 零值 `false` 与「用户显式关掉」撞成同一个值）、`EffectiveCloseConnectionsOnExit()`、`Shell` 走**注入回调**读 UI 那一格（不在退出路径上重读偏好文件，那会读到与界面不一致的旧值）、OFF 一档**允许存在但把代价写清**（XEvents 会话是服务器对象，不 DROP 就一直挂在 `sys.server_event_sessions` 里、`ring_buf` 持续占服务器内存，而 DDL 写的是 `STARTUP_STATE = OFF` ⇒ 只有重启实例才没掉；对「一台实例挂十几个科室库」的现场这是真影响）。设置行的收敛判据用**与偏好比对**而不是「变化前快照」——后者是先前 `layoutQueryRowLimit` 记过的易漏写法，且这次的闸门**真的**因为先用了快照写法红过一次。`settings.View` 的 `Shutdown` 是只查 ctx 的空壳，所以真关东西的是五档（文档 6.15.7 把 6.15.5 那句「五档」订正成「五档 + 一档空壳」）。**闸门 18 条**（全进程内、不碰网络；`CGO_ENABLED=0` ⇒ `-race` 跑不了，故并行那条按**峰值并发计数**判而不是掐墙钟）＋ **负对照 10 条逐条真翻红**（含两条容易写成恒绿的：`Effective…` 对 `nil` 也返回 true，所以抽掉 `WithDefaults` 那三行只有「补齐后指针非空」这一支抓得到；select 之后那次复查要跑 64 轮才压得住 `select` 的随机挑拣，单轮是抛硬币）。**一条取证教训**：第一次做负对照时用 `perl -0pi` 打 `View.Shutdown`，替换**静默没命中**、测试照样绿，我差点把这次「绿」记成「这条断言抓不到」——grep 复核文件后改用 Edit 重做才见到真红；**sed/perl 之后必须 grep 确认落没落地**这条仓库里已记过一次，这次是它自己又犯了一遍（详见 6.15.7 末段）。§8.3 全量：gofmt 干净、测试全绿、vet amd64/386 零告警、`themecheck` 110 项 PASS / 0 FAIL / 21 图（本批无像素面）。**实机三项未验**（ON 档服务端会话表为空 / OFF 档那条**应该还在** / 慢网退出要在预算内消失），只有用户能验，见 §10.3 |
| 09-26 | **【副本】** 按 §6.16 落地设置项「监控采集间隔」（100 毫秒起档）——**代码已进副本、产物未出**（版本号留给 §6.15–§6.19 那一次交付构建，故本节不带 `+ui` 号）。**动手前实测到的三件事**：① MSSQL 的轮询 ticker 写的是 `time.NewTicker(time.Second / RefreshFPS)`，而 `RefreshFPS = 30` 是 **Gio 视口帧率常量**——一个后端采集频率钉在 UI 帧率上，等于 33 毫秒一询，每询都把**整个 ring_buffer 的 XML 全量读回**本机再去重；② Oracle 的 `EngineConfig.Interval` 字段一直存在、默认 500 毫秒，但视图建引擎时**从没传过**（有槽位没接线），MSSQL 连槽位都没有；③ 会话 DDL 的 `MAX_DISPATCH_LATENCY` 默认 3 秒、低于 1 秒被夹回 1 秒，含义是**事件在服务端最多可以憋 3 秒**才落进 target——所以 33 毫秒在效果上是浪费不是「更实时」，而只降 ticker 不降这一项的低档位是假的（选了「100 毫秒」照样几秒才见事件）。**改法**：`RefreshFPS` 删除；两个引擎各加 `EngineConfig.Interval`（MSSQL 新增、Oracle 把那一格填上），兜底统一读 `config.DefaultMonitorIntervalMS`（**默认值只有一处**）；新增纯函数 `dispatchLatencyFor` —— **派生而不是配默认值**：亚秒档显式写 `MAX_DISPATCH_LATENCY = 0`（SQL Server 的合法值「尽快派发」），整秒档跟着间隔走，原来那道为 `%d` 格式化兜底的 1 秒夹取一并撤掉；设置树在「数据库与查询」页加第二个分节（六档 100/200/500/1 秒/2 秒/5 秒，默认 500 毫秒），接线照「默认行数上限」那条的既有五步（`*int` 偏好 + 与**偏好**比对的收敛判据 + 注册即下发的回调 + `applyRuntimeSettings` 回灌 + Shell 一处扇出给两个跟踪页）；生效时机按拍板的 A 档：**下一次点「捕获」时生效**，说明文字写明白，不做服务端热重建（那要 `STOP`+`DROP`+`CREATE`，捕获中的事件流会断、ring_buffer 会清空）。**两次「负对照第一次跑是绿的」**（同一类错，形态都是**闸门拿的就是被测那份状态**）：档位表里那一行 500 起初写成 `config.DefaultMonitorIntervalMS`，于是「默认档必须在表里」这条结构上永远绿（常量改成多少表里就是多少，而标签是手写的「500 毫秒」）⇒ 改成字面量、并补一条「标签上的数字必须等于这一档的值」；Shell 扇出起初只断言 `NewShell` 之后两个视图的读数，而两个 `NewView` 自己会读偏好 ⇒ 少接一页被另一页掩盖，改成 `s.applyMonitorInterval` 具名方法 + **注册之后再经回调驱动一次**才见到真红。另一处顺手收口：Oracle `poller.start interval_ms=` 那行取证日志与下面的 ticker 原本各写一遍 `e.cfg.Interval`，改成同读一个 `interval` 局部变量，于是 §10.3 那条实机判据验的就是真在跑的那个值。**闸门 16 条**（偏好默认与下限、档位往返与列表外回落、标签↔值、接线三处一致、外部改值回灌、整页布局必须走这一行的落盘路径、派发延迟配套档（**含 2 秒与 5 秒两行**，因为 0 既是亚秒档的正确值也是 Go 零值，只断言亚秒档会恒绿）、两引擎兜底同源、两视图建引擎带档位、Oracle 轮询线程实拿值、Shell 双腿扇出），负对照 15 次逐条真红再改回绿；`ui/layout` 那条闸门开头必须先碰一次 `diagnostics.RuntimeLogPath()`（`sync.Once` 单例的日志句柄开在重定向后的 `t.TempDir` 里不关，清理会红在 `RemoveAll` 而不是红在断言）。**离线没验到三段**：MSSQL `pollRingBuffer` 那一行 ticker（那侧没有对应的取证日志行）、`StartXEventSession` 里 `startSessionConfig()` 的**调用点**、以及「正在捕获时改档不影响当前会话」——最后这条是**没接线**才成立的性质，离线闸门抓到它反而说明做错了。§8.3 全量：gofmt 干净、`go test ./internal/... ./cmd/studio` 14 个包全绿、vet amd64/386 零告警、`themecheck` 仍 **110 项 PASS / 0 FAIL / 21 图**（下拉与说明文字都是既有组件，本批无新像素面）。**实机四项未验**（100 毫秒档的真实延迟与服务端 CPU / 100 毫秒 vs 1 秒各 60 秒的对比数字 / Oracle 那行 `interval_ms=` 跟着档位变 / 正在捕获时改档），只有用户能验，见 §10.3。基线 `db_ops_studio` 同源存在这三处（33 毫秒 ticker、Oracle 槽位没接、3 秒派发延迟），**回补需另行授权** |
| 09-26 | **【副本】** 按 §6.17 落地设置页新组「存储与日志」三行：查看配置（打开配置目录）/ 日志存放位置 / API 调试日志——**代码已进副本、产物未出**（版本号留给 §6.15–§6.19 那一次交付构建，故本节不带 `+ui` 号）。**这一条真正的工作量不在三行界面，而在八份日志各自内联拼路径**：`UserConfigDir()` + 目录名的写法在六份 `sync.Once` logger、选择器日志、启动日志里各抄了一遍，所以"改一次设置"原本只改得到 1/8；本批收成 `diagnostics` 里的一处真值（`SetLogDir`/`LogDir`/`logPath`/`LogPathCandidates`/`OpenLogAppend`，目录 0700、文件 0600、返回**真正落盘**的那条路径），`cmd/studio/main.go` 把「读偏好 → 定目录 → 起日志」的先后写死在任何一份 logger 的 `sync.Once` 之前，目录选择器子进程读同一份偏好所以父子解析到同一个 `picker.log`。跟随范围按拍板：八份 `.log` + `heap-*.pprof`（画像本来就是从 runtime 日志路径取目录）跟，`oracle-raw/` 与 `font-cache/` 不跟。**「API 调试日志」是新能力不是加开关**：`api_client` 整目录此前零 `diagnostics` 调用、会话历史只在内存，所以新建了一份按月轮转的 `api-debug-<YYYYMM>.log`（全仓第一份带轮转的），月份取**记录自己的时间戳**而不是写入时刻，每条记录开一次关一次句柄（关掉不留空文件、开着不漏句柄），正文上限是**新常量 `16<<10`**——不是 `client.go` 那个 8 MiB 的响应读取上限，复用等于每请求写 8 MiB；截断后按 `utf8.RuneStart` 退回码位边界。**脱敏只能做在 `api_client` 侧**（`diagnostics` 已被 `config` import，反向引用成环），授权头走既有 `redactHeader`，因此最关键那条闸门的形状是：先在 httptest 服务端断言 `Authorization == "Bearer "+secret`（证明凭据**确实上了线**），再把日志文件读回来断言不含明文——只断"`********` 在位"的话，一条根本没写头的实现也能过。**可写性用探针文件判、不看权限位**（Windows 的 ACL / 只读共享盘 / OneDrive 占位与"这个进程能不能写"经常不一致，而日志的缺陷形状恰好是"设置存了、磁盘上一个字都没有"），探针用 `O_TRUNC` 不用 `O_EXCL`（崩在半路留下的探针不该让一个目录永远选不上）。SSH 那套选目录接线抽成了公共「选目录行」（`newFolderPicker` + `registerFolderPicker` 注入 `conflict = folderPickerBusy`），**两行共用一把原生模态锁**，SSH 原有取证字符串一字未动只多一个 `row=`；回填**只写编辑框**，校验与落盘仍只有设置行那一条路径（否则点完 picker 就绕过了归一化）。开资源管理器那两颗键按"不能被退出状态判断"处理：路径必须是**一个 argv 元素**（`revealDirArgs` 有闸门，带空格 + `&` + 引号的路径要活着穿过）、只 `Start()` 不 `Wait()`（`explorer.exe` 成功时也返回非零，等它会冻住 UI 线程）。**跑红才暴露的一条**：`layoutEditorToggle` 的 `onChange` 只在"本帧内变化"才触发，所以任何外部改了偏好的入口都永远不落盘——第一版按 `nil` onChange 写直接 panic，改成**与偏好比对后自己落盘**的同页形状（`layoutCloseConnections` 那一族）并给 `onChange` 补 `!= nil`；同批删掉 `settingsNodeState.groupOpen` 这个零调用点的死方法。**两处如实记下的不对称与缺口**：① 首选目录不可写时，走候选的选择器/启动/API 三份跳系统临时目录，**六份长句柄 logger 是落到 `io.Discard` 静默丢弃**（设置行的探针挡住了正常路径，只剩手改 `app_settings.json` 与运行期间目录被删两条；要补齐得给六份各开一个 `sync.Once` 重置口子，本批未做）；② SSH「本地着色」那一行仍是 `onChange` 写法且**没有落盘闸门**，是改上面那条时顺手读出来的既有缺口，未动。**闸门 24 条**（一处真值 8/8、默认目录与 `config.AppDirName` 取值同源、归一化表驱动、关掉时**路径不存在**而非"文件为空"、跨月各进各的文件、七种凭据键名、httptest 真凭据往返、三行各自点击/输入即落盘、整页冒烟、argv 单元素、两行共用锁的三段时序）＋ **负对照 8 条逐条真跑红再改回绿**（含最容易被写成"更贴心"的那条：在 `commitLogDir` 里顺手补一句 `SetLogDir` ⇒ 红在「运行中的日志目录被改成了 …：八份日志会分居两处」，而拍板口径正是"重启后全量生效"）。§8.3 全量：gofmt 干净、`go test ./internal/... ./cmd/studio` **15 个包**全绿（`internal/diagnostics` 本批首次有测试文件，故 14→15）、vet amd64/386 零告警、`themecheck` 仍 **110 项 PASS / 0 FAIL / 21 图**（文本框、图标按钮、开关、只读标签全是既有组件，本批无新像素面）。**实机四项未验**（资源管理器真开到那一层 / 改目录重启后八份真搬家且旧目录不增长 / 真 ACL 只读盘的可写判定 / 开着 API 日志发真请求后核对脱敏与截断），只有用户能验，见 §10.3。原型图上那句「DPAPI 已启用」按 6.17.1 的核对结果**没有照抄**（实际是自管 32 字节主密钥 + AES-256-GCM），那一行本批不做；基线 `db_ops_studio` 同样存在这八处内联路径，**回补需另行授权** |
| 09-26 | **【副本·只改文档】** 用户交来一份 P0/P1/P2 十三项路线（SQL 查询为主）＋ 一份对象模型八条简报，并指出「文档里还写着 `EXEC/CALL/GO` 与多结果集未修复」。**先按"先取证再改业务逻辑"逐条走真代码**，产出两节新方案：§6.20（十三项逐条判定＋建议顺序＋待拍 ①–⑥）与 §6.21（对象树的身份键、层级、四家取数、状态机、能力表、闸门、分期）。**用户那句订正请求是对的**：过期说法共五处（6.3.6 的 D3、D4 两行与末段「没有做的两件事」、6.12.5 那条「`script_exec.go` 从来没有批分隔符概念」、§10.2 的 ① ②），已按"不抹历史、只加日期订正"的写法逐条钉上现状与证据行，§10.2 那笔欠账因此从四笔收窄成**两笔**。**取证推翻了路线自己的四条前提**：CSV 导出今天就是流式的（只有 XLS/XLSX 是内存版）、多结果集的「N/M」页签文案已经有了（缺的是导航不是显示）、`FormatSQL` 与四份方言引号 helper 都已存在（缺的只是方言轴）、PG 的物化视图与分区表**已经加载在树上**只是并进视图/普通表读不出来。**另记一条 bug 形状的确认**：第二页签点「执行」被 `if v.queryRunning { return }` 静默吞掉，而那颗按钮看着完全可点（工具栏唯一的 `Disabled` 写的是取消键），所以路线第 2 项的"页签级执行状态"不是 enhancement 而是可感知缺陷。**一处引用口径的自查**：新写的两节里指回本文档自己的锚点原写成绝对行号，而同一份文件一直在长（本笔的五处订正自己就把后面的行号顶偏了两三行），已全部改成节号；对代码仍用 `path:line`，并逐条复核了新出现的引用（`diagnostics.Schemaf`、四份 `quote*Identifier`、`schema_refresh.go` 的 `normalizeSchemaPath`、§6.16 那条 `TestPollerTicksAtConfiguredInterval` 实名存在；`view.go` 的 `:5630`/`:5571-5587`/`:892` 落在 5,686 行内；`oracle_profiler/engine.go:737` 与 `textformat/format.go:229` 已按真实路径核对，不被同名的 `api_client/view.go`、`mssql_profiler/engine.go` 顶错）。**本笔未动一行 Go**：无新闸门、无像素面变化，§8.3 结果沿用上一行（15 个包全绿、themecheck 110/0/21）。**下一步等拍板**：§6.20.2 的六条（第一条是"先出一次 `1.16.0+ui` 交付构建把 §6.15–§6.17 带出去"）与 §6.21.9 的五条 |
| 09-26 | **【副本·只改文档】** 把 24 条待拍按建议档落进四张清单（§6.15.6 追记 / §6.18.6 / §6.19.6 / §6.20.2 / §6.21.9），并新开 **§6.22「共享配置的两道写入防护」**。**这一节的立项前提被自己的取证翻回**：review 留下的两条待拍（配置非原子写、无单实例互斥）其实在 09-25 就已写完并接好线（`atomic_file.go` 05:16、`shared_config*.go` 23:01~23:04，含 `cipher.go` / `profile.go` / `secretstore.go` / `appsettings.go` / `main.go` / `shell.go` 六处改动），只是**既没提交（八份文件全在 untracked）也没写进文档**，于是以「待拍」的样子活了一天 ⇒ §6.22 因此写成**覆盖核对记录**而不是新方案：四张格子（四个共享落点 × 原子改名 / 互斥拦截 / 状态行说实话）、七条设计取舍（命名互斥量而非锁文件与信号量、`Local\` 命名空间、锁名带配置目录哈希、`WAIT_ABANDONED` 算接管、未持有每次重探、没试探过一律放行、内核调用失败放行 + 记 `lock_degraded`）、**15 条既有闸门的清单**（`atomic_file_test` 4 + `shared_config_test` 7 + `shared_config_windows_test` 3 + `shell_test` 1，含一条可复用的夹具写法：脚本化探针用完重复最后一项，而**空脚本表示「一次都不该试探」是真断言不是缺省**）。**如实记下没盖到的三处并写明归属**：① 导出文件不是原子写（xlsx `SaveAs`、CSV `os.Create`、JSON `os.WriteFile`，两个跟踪页同形）⇒ 归 §6.20 第 7 项同批做，不单开；② 非 Windows 是恒放行 stub，386 闸门只保证编得动、**不代表互斥在 386 上验过**；③ 不同 `%APPDATA%` 之间不互拦（按目录取名的直接结果，属设计不是漏）。**另一处口径订正**：现有产物停在 `1.15.3+ui`（09-25 03:44 建）而上面两批时间戳都晚于它 ⇒ 「这一版只带 §6.15–§6.17」那句说漏了，`1.16.0+ui` 必然带上这两道防护，第九节按四批记账。**本笔同样未动一行 Go**：§8.3 全量实跑一遍（gofmt 干净、vet amd64/386 零告警、themecheck 110/0/21、`./internal/... ./cmd/studio` 15 个包全绿），版本号已置 `1.16.0+ui`，构建与回填见第九节 |
| 09-26 | **【副本】** 按 §6.20.1 第一批① 落地**页签级执行状态**（落地记录见 **§6.20.3**，`1.16.0+ui` 之后未发版）。**这一笔修的是可感知缺陷不是 enhancement**：§6.20 表里第 2 行钉的「守卫 `if v.queryRunning { return }` 直接 `return`、连一句状态提示都没有，**静默丢弃**第二页签的执行，而工具栏那个按钮永远看着可点」——第二页签点「执行」没反应也没提示，全窗口的运行态只有一份。**搬家五处**：① `QueryPage` 长出 `Running`/`Cancel`/`Epoch`（`view.go:117-126`），`Epoch` 是**执行代际**而不是布尔，因为"结果回投时页签已被关掉"与"回投属于上一次执行"必须分得开；② `runQuery`（`:691-766`）守卫改成 `if page.Running`，并且**说实话**——`setStatus("这个页签的查询还在执行中，可切到别的页签并行执行，或点「停止」取消")`，静默丢弃变成有出口的拒绝；每次执行 `page.Epoch++` 并把该值绑进回调，回调首句 `if epoch != page.Epoch { return }`；③ `cancelQuery`（`:770-776`）只掐眼前这一页的 `page.Cancel`，另加 `runningPageCount()`/`anyQueryRunning()`（`:780/:790`），状态栏那句「N 个页签正在执行」由**计数**而不是布尔产出；④ `sql_toolbar.go:31-36` 的 `CancelQuery.Disabled` 跟**当前页签**，不再是全窗口共享一份（搬家前别的页签在跑时这一页的停止也是亮的，点了停的是别人）；⑤ `closePage`（`:2572-2594`）关运行中的页签时**先** `p.Epoch++` 再 `p.Cancel()`、清槽，**然后**才把节点摘出切片。**没有拿 `executor.go` 那套 `QueryTab` 当地基**（§6.20 表下那条「顺带查实」警告的就是它：零调用者、未验），物理连接仍走 `executeQuery` 老路径，#1 真要做会话独占时再决定接不接并补闸门。<br>**顺带查实并修掉一个不在路线十三项里的真缺陷**（是新闸门撞出来的）：页签 ID 原本只由 `time.Now().UnixNano()` 构成，同一 tick 内连点两次「+」会造出两个**同 ID** 页签，而 `switchPage`/`closePage`/`pageChips` 全按 ID 找、**第一个匹配者赢** ⇒ 第二页既关不掉也切不到、页签胶囊还会互相顶掉。现由 `view.go:2359-2366` 的 `pageIDSeq atomic.Uint64` 兜一个单调剂数。**这不是防御性加固**：把 `pageIDSeq.Add(1)` 摘掉（负对照 M5）七条闸门立刻红六条。<br>**离线怎么造出"真的在飞"的查询**：黑盒 TCP 监听（`net.Listen` 只不 `Accept`）＋ **真驱动**，不连真库、不要凭据。方言不是随手挑的，是量出来的（同一份夹具、同一个黑洞端口）：**MySQL 约 10ms 就 `context canceled`、MSSQL（go-mssqldb 1.7.2）5s 仍未中止、PostgreSQL（lib/pq 1.10.9）5s 仍未中止**——后两家是 prelogin/拨号阶段不吃 ctx。**这条差异是给第二批（超时档）提前打的桩**：只在"驱动肯吃 ctx"的路径上写超时，Dial 阶段的 hang 靠超时解不了，超时必须落在**自己的等待**上。**闸门净增 10 条**：`page_running_test.go` 7 条（并行不吞、同页重复执行要留话、「停止」反映当前页、只掐当前页且另一页还能自己停、关运行中页签不在状态栏说话、退出取消每一页、状态文案按计数）+ `chip_busy_test.go` 3 条（忙点回报自己的宽度 `X==12`/`Y==6`、加忙点只变宽不变高、只有文案的忙胶囊不顶走关闭按钮；配合 `components/chip.go` 新增的 `Busy` 字段，那是 #1 显示 SPID 时要吃的指示灯）。**像素面 +6 项**：`busyDotStrip`（两颗一模一样的胶囊竖排、上面 `Busy=true`）配新 helper `hexSpan`，深浅两板各 `:dot`/`:idle` 两条 + 蓝绿互换的 `:dot-accent` 两条 ⇒ themecheck **110 → 116 项 PASS / 0 FAIL**、图 21 → 22 张（新增 `tab-busy-dot.png` 只在深色板落盘）。**负对照 8 条逐条真跑红再改回绿**（改的是字节、还原后 md5 核对）：M1 守卫改回 `if v.anyQueryRunning()` → 并行与「停止」两条红；M2 删代际守卫 → 关页签那条红；M3 `cancelQuery` 改成扫第一个有 Cancel 的页签 → 「只掐当前页」红；M4 工具栏改回 `!v.anyQueryRunning()` → 停用状态红；M5 摘 `pageIDSeq.Add(1)` → 7 条红 6 条；N1/N2/N3 分别改 `chip.go:89`（不画）/`:125`（回报宽度记 0）/`:92`（换色），红在存在性、宽度增量与 `:dot-accent`（实测红字 `[FAIL] busy-dark:dot-accent a=#3B82F6 b=#3B82F6`）。<br>**两处"看着对、其实恒绿"的坑值得单独记**：① **切片别名**——`closePage` 用 `append(v.pages[:i], v.pages[i+1:]...)` 原地前移，夹具最初直接把 `v.pages` 交出去，于是关页签后调用方手里的 `pages[0]` 悄悄指向另一个页签，症状长得像"代际守卫失效"，**判别信号很丑但极有效：两份"不同页签"的 `Duration` 一模一样**；② **`gio.Exact` 钉死宽度**——离屏量胶囊若用 `Exact`，任何"变宽了多少"的断言恒读 0，而 v0.6.0 只有 `Exact` 没有 `Max` 常量，所以量自然尺寸要写 `gtx.Constraints = gio.Constraints{Max: image.Pt(2000, 200)}`；顺带一条 Gio 行为：**`components.Chip` 把内容画满传入的约束宽度（实测圆点落在 x∈[625,628]）却只回报自然宽度** ⇒ 跨行像素断言只能按"这一行上有几个品牌色像素"来写，按固定坐标点采样会假红。**§8.3 全量实跑**：gofmt 干净、`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿、0 失败**（`sql_query` 41.1s、`ssh_terminal` 59.1s）、vet amd64 与 386 零告警、`themecheck` 116/0/22。**版本号未动**（仍 `1.16.0+ui`）：按 §6.20.2 ⑤ 这一档是 `1.17.0+ui`，但改号与交付构建是同一笔（改号 → §8.3 → 构建 → 回填第九节，且 `version.go` 与第九节同笔）。**实机五项未验**（真库慢查询点「停止」多久结束、UI 停了库里的会话是否真中止、两页真并行、忙点在 150/175/200% 下读不读得出来、连点「+」还撞不撞身份）见 §10.3 同日那条——**这批一次真库都没连过**。**基线同源**：`db_ops_studio/internal/modules/sql_query/view.go:570-573` 仍是 `if v.queryRunning { return }` 的静默丢弃、`:1709` 仍是 UnixNano 单件 ID，两个缺陷在基线上都还在，**回补需另行授权** |
| 09-26 | **【副本】** 按 §6.20.1 第一批③ 落地**补全／格式化的方言轴**（落地记录见 **§6.20.4**，`1.16.0+ui` 之后未发版）。取证把这一项从简报里的"方言感知"三大件收窄成**两条真缺**：补全吃的是两份无条件共享的全局数组、`FormatSQL` 没有方言入参（格式化器／高亮器／四套引号 helper 早就在了）。**改法**：`textformat` 新增 `SQLDialect` 五档与 `sqlWords{clause,join,keyword}` 三份集合，**分三份是因为换行与只是大写是两件事**——`clause` 会断行、`keyword` 只改大小写；具名档 = base ∪ 本家 extra，generic 档 = base ∪ **全部** extra（并集不是交集：这条档服务"格式化工具"页与未选资产的页签，收窄的症状是"今天大写明天不写"，那是回归不是方言感知）。补全侧同形（`dialect_terms.go`），**方言挂在 `completionCatalog` 而不是 `completionState`**：目录的键里本来就含引擎，且不留"必须先设字段再调用"的隐式顺序依赖。**四条与加轴前的差异逐字钉死**（旧表原样抄进测试当锚点）：格式化 keyword 档一字不差（58 词）、clause 档唯一加了 `MINUS`、补全关键字是超集（另加 7 条）、补全函数 −`CASE` ＋四条。**闸门净增 14 条**（textformat 6 ＋ sql_query 8，含 3 个 `t.Run`），负对照 **9 条 N1–N9 逐条真跑红再改回绿**（每次 sed/perl 改一个点位、跑完 `diff -q` 核对还原），其中 **N6 是唯一能证到调用点的**：把 `view.go:1190` 改回硬传 generic，纯函数用例全都还绿、只有走真「格式化」动作那条红。**三条顺带查实**：① `CASE` 原本在两份数组里各一次，弹层连着两行一模一样的候选（现只在关键字档）；② **本批闸门第一次跑就红在我自己新写的代码里**——`unionBuiltin` 按家拼接不去重，`LIMIT` 两次、`SUBSTRING()` 三次、`LENGTH()` 两次、`NOW()` 两次，等于把本批要修的症状在并集档复刻一遍（改成"重复只留首次出现的位置"）；③ 初版把 `FETCH/NEXT/ONLY` 只给 Oracle 与 PG，而 `OFFSET … FETCH NEXT … ONLY` 正是 SQL Server 2012+ 的官方分页写法，四家里只有 MySQL 没有这一族（判据是同一词在两家的正反一对）。**明确没做的一条**：`sql_highlight.go:70 hlKeywords` 仍是全局并集，`top`/`limit`/`returning` 在任何页签里都着色——代价不在词表而在 per-View 的 token 缓存键（`highlightTokens(text)` 无方言参数、结果按 `v.hlText` 逐字复用），且牵动编辑器像素面，按 §6.20.1 留给下一批，**不写成本批已完成**（`oracle_profiler/tnsproxy.go:403` 那份同名 `sqlKeywords` 是跟踪面板抽 SQL 用的，与补全无关，未动）。**附带修的一处文档缺陷**：第十一节表格里夹着 **8 个空行**（HEAD 就带 7 个，本批此前那笔又添 1 个），GFM 在空行处把表截断，后半段几十行以纯文本渲染 ⇒ 八处一并删掉（`CR` 计数 0、只少 8 字节 8 行，逐行内容一字未动）。§8.3 全量：gofmt 干净、`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿**、vet amd64/386 各零告警、`themecheck` **116 项 PASS / 0 FAIL / 22 图**——与上一批持平，**本批没有新增像素面**（只改字符串内容不改几何）。**实机侧有一条只有用户能验**（已记进 §10.3，是「实机未验六组」的第 ⑥ 组，**不需要凭据**），请眼验的是一条口径而不是一个功能：Oracle／PG 页签里 `top`、`limit` 这类别家关键字不再被大写、也不再作为候选出现，那正是本批要的变化。**基线 `db_ops_studio` 同源存在这两处**（两份全局候选数组、`FormatSQL` 无方言入参），**回补需另行授权** |
| 09-27 | **【副本】** 按 §6.20.1 第一批② 落地**多结果集导航补齐**（落地记录见 **§6.20.5**，`1.16.0+ui` 之后未发版）。§6.20 表里第 13 行钉的「缺：下拉列表、**"上一个"**、快捷键、每格的来源语句名、逐格导出」四条界面缺口一次接上，**仍然不做翻页**（口径没变：行数只由设置里的上限决定，这一批加的是"在已有 N 格之间移动"）。**改法六处**：① 纯函数层新建 `result_nav.go`（`statementPreview`/`attachStatementOrigin`/`shiftResultSet`/`resultSetOption`/`resultSetOptions`/`resultSetSwitchText`/`exportSetSuffix`/`exportSetLabel`/`exportDoneText`），把"来源语句名怎么折""换到哪一格怎么算""候选文案长什么样""导出文件怎么叫"四件事全部挪到可以被单测直接调的地方；② `showResultSet`/`stepResultSet`（`view.go:1137-1160`）是唯一改活动格的出口，页签按钮、下拉、两颗箭头、Alt 组合键四条路径都走它，所以「已显示结果集 N/M（第 K 条语句：…）」这种反馈只有一份写法；③ 下拉的候选带**来源语句**（`attachStatementOrigin` 按语句序号编号、空白折成一行，多语句跑出来的第二格能认出是 `INSERT` 还是 `SELECT`）；④ `Alt+←`/`Alt+→` 环绕，**为什么不挂 Ctrl** 是量出来的而不是挑的：gvcode 用 `Optional: ModShortcutAlt\|ModShift` 认领了左右键，而 Windows 上 `ModShortcut == ModShortcutAlt == ModCtrl` ⇒ `Ctrl+←`/`Ctrl+Shift+←` 已被按词移动／选择吃掉，按键匹配又是"先取走者赢"（`io/input/router.go:285` 会把命中事件从队列删掉），在这儿改挂 Ctrl 等于悄悄废掉编辑器的按词导航；`Ctrl+Alt+←` 是显卡驱动旋转屏幕热键，也不用；⑤ 只有一份结果时下拉**不画**（`showSetSel := len(page.ResultSets) >= 2`），两颗箭头改成 `Disabled`——**这里埋着本批最贵的一课**：`IconButton` 禁用时**照样登记命中区**（`icon_button.go:41-52` 仍跑 `b.click.Layout`，只是不吃 `Clicked()`、不给手型、换灰墨），所以"点了没反应"证明不了旗标，那条闸门最初是恒绿的，补上 `Disabled` 直读断言 + setup 兜底之后同一次变异才翻红；⑥ 导出跟着活动格走（文件名 `_setN`、状态文案「已导出（结果集 2/2）」），**待拍 ③「导出＝屏幕内容」的口径一字未改**，加号只加在命名上（刻意选成与防覆盖的 `_1` 不同形，避免两种后缀混读）。**顺带修掉一个不在路线里的真缺陷**：点已展开的下拉主框**关不掉**。三种收起机制叠在这一页上，本批用变异而不是推理分清了谁在承重——组件自带的整窗透传收起区是**唯一承重的那一个**；`View.Layout` 开头那块页级 `dismissTag` 是**冗余且有害**（它没有 `processDismiss` 里"按下落在主框内不算点外面"那道豁免，于是按下那一帧先把弹层关掉、抬起那一帧主框又判成"未开→开"把它弹回来），已连同字段一起删除；四格 `OnOpen` 互斥钩子同样**不承重**（同一次变异里全删，整套闸门仍绿），但**留着**并且改了注释说明理由：`Instance`/`Schema` 两格的候选由 `syncProfiles()` 每帧重写，空 APPDATA 的夹具里它们零候选 ⇒ `len(s.Options) > 0` 那道闸门使主框永远打不开、组件路径给它们证不了岗，所以留给它们的兜底不是"靠它才互斥"。**要把这道兜底拆掉，得先有种子 profile 的夹具**（已记进 #137 review bank）。**闸门净增 14 条**（`result_nav_test.go` 新文件，6 条纯函数 + 8 条交互；夹具 `navHarness` 必须写 `page.Status`——结果框整条带子的可见性由 `resultActivated()`（`view.go:140-142`，就是 `Status != ""`）决定，第一版八条交互全扫不到东西就是这个原因），**负对照五条真跑**（含上面 `Disabled` 那条：先红在"证不出"、加固后红在"改坏了"）。§8.3 全量：gofmt 干净、`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿**、vet amd64/386 零告警、`themecheck` **116 项 PASS / 0 FAIL / 22 图**——**本批没有新增像素面**，116/22 是**重跑实测**得到的而不是沿用（`cmd/themecheck` 里查询模块只有一处 `panel-act` 像素检查，且它走的是离屏无结果态，够不着这条带子）。**实机三项**（多条语句的来源编号要真库、200dp 候选文字在 150/175/200% 下被 `MaxLines=1` 硬裁不加省略号、活 IME 下 Alt 组合键）见 §10.3，**都不需要凭据**。**版本号未动**（仍 `1.16.0+ui`）。**基线同源**：`db_ops_studio/internal/modules/sql_query/view.go:229`（`dismissTag` 字段）、`:2238-2241`（页级收起区）与本批删掉的那块同形，**且基线的 `select_box.go` 也没有 #141 那次补的「按在主框内不算点外面」豁免**（`layoutDropdown` 一带根本没有 `processDismiss`）⇒ 同一条"点已展开的下拉关不掉"在基线上有**两个成因**，回补要两处一起看，**回补需另行授权** |
| 09-27 | **【副本】** 按 §6.20.1 第一批④ 落地**执行计划一键入口**（落地记录见 **§6.20.6**，`1.16.0+ui` 之后未发版；**第一批四条到此全部完成**）。§6.20 表第 5 行取证那句「比路线说的便宜一半」在这里兑现：`EXPLAIN` 早就在白名单里（`script_exec.go:627`）、Oracle 跟踪页早就在跑 `DBMS_XPLAN`，真缺的只有 MSSQL 的 `SET SHOWPLAN_TEXT` 与「一键」入口本身 ⇒ 本批**没有新造第三条执行路径**，新文件 `exec_plan.go`（310 行）只把现成的 SQL 接上，计划结果照样进 `applyResults`，于是 §6.20.5 那套导航（下拉／上一个下一个／`Alt+←→`／来源语句／逐格导出）对计划窗口**免费成立**。**三条口径**：① 只出估算、绝不执行（MySQL/PG 用**不带 `ANALYZE`** 的 `EXPLAIN`，MSSQL 用会话级 `SET SHOWPLAN_TEXT ON`；不加 `ANALYZE` 是因为它会真跑语句，一条 `UPDATE` 就是真更新，现场不能靠"用户记得没勾"）；② **Oracle 明确没有这一键**（`EXPLAIN PLAN FOR` 往 `plan_table` 写行、读完得 `DELETE` 才不积垃圾，与待拍 ⑥ 撞；`DISPLAY_CURSOR` 要 SQL_ID，不是"选中文本就拿得到"），拒绝文案把这两句理由说清；③ **整段拒绝、不做部分成功**（脚本里一条 `USE`/`SET`/DDL 就整段报错——被跳过的那一条会**改变后面那条的计划**，半个计划比没有计划更容易读错）。**结构上最关键的一步**：`planRequest{Mode,Setup,Teardown,Run,Origins}` 把"在这条连接上按顺序发哪几句话"摊成数据，因为这一族的缺陷形状（少发一条收尾、前缀加两遍）**只在发出的序列上看得见**；`runPlan` 与 `runQuery` **同构**（同一条 `runningTabGuardText` 常量守卫、同一份 `resolveExecTarget` 作用域、同一套 `page.Running/Cancel/Epoch` 与代际回投），差别只有两处——先算语句序列、**算不出来就不拨号**，以及回投写的是计划文案。**两处提前打的桩**：收尾排 `defer` 而不是写在成功分支（今天这条连接出函数就丢，`OFF` 看着多余；但待拍 ② 已定"每页签独占一条物理连接"，那一天漏收尾会让**之后每一次执行都只返回计划**）；收尾用 `context.Background()` 而不是那个被掐断的 ctx（实测 `database/sql` 会把已取消的 ctx **原样透传**给 `driver.ExecerContext`，"序列里有 OFF"对那种写法**照样绿**，只有假驱动记的 `canceled` 快照抓得到）。**闸门净增 9 条**（新文件 `exec_plan_test.go`，655 行；本包 top-level 202→**211**、全仓 745→**754**）：纯函数 2 条（`TestPlanRequestForDialects` 带 11 个 `t.Run`，报错用例还断 `Run`/`Origins` 必空、成功用例还断没有 `ANALYZE` 且前缀没加两遍）、发出序列 3 条（记录型假驱动实现 `driver.ExecerContext`＋`QueryerContext`，`Prepare` 故意报错以逼迫只走带 ctx 的那两条路）、点击链路 4 条（黑洞端口跑完"进执行中→停止→失败"整条生命周期，含 `page.Cancel != nil` 那条不写就没人证的断言）。**负对照七条本轮逐条重跑**（红字原样见 §6.20.6 那张表），最值的是两条：**N4 分两半跑结果不同**——只把 `planModeOf` 给 Oracle 返回 `Explain` 时 `Running`/`Epoch` 两条**照旧绿**（`planVerbAllowed` 没有 Oracle 分支、仍然同步拒绝），只有文案那两条红；再把 `SELECT` 加进 Oracle 的动词档才红在「Oracle 的取计划被拒绝了，这一页却进入了执行中」⇒ **「拒得早」与「拒得明白」是两条独立判据**；**N2 第一次跑毫无反应**，因为那条链路闸门**手搭**了 `planRequest`、把上游（`planRequestFor` 忘了填 Setup）整段从覆盖面里摘掉，改成 `req` 由 `planRequestFor` 现算才让整条链子一起红。**还换掉了一种证据**（本批最贵的取证教训）：初版三条「拒绝不拨号」的闸门数的是 TCP 握手，实测红在一次假阳性（`Oracle 那一档拨了 1 次号才拒绝`），三路排查（放宽时序／资产名改成唯一／打全量 `runtime.Stack`）查清是 `revealIn` 找命中点时把工具栏那一排逐个悬停扫过去、扫到「美化」那颗触发 `scheduleCompletionWarm` 自己去拨号（`view.go:143-150` → `runCompletionWarm → buildCompletionSchemaFromProfile → schemaSnapshot → mysql.NewConnector`），再叠上前一条闸门泄漏的 goroutine 与 `config.SetProfiles` 是**进程级全局** ⇒ **端口计数在这个模块里不可归因**，于是换判据而不是换夹具（改断 `Running`/`Epoch`/状态栏原话这三样能归因的，端口选"没人监听"，好让万一晚到的 `dial …` 文案自报）。另记一条：**N7 那条变异第一次打上去编译不过**（`exec_plan.go:122:6: i declared and not used`——`for i, stmt := range` 的 `i` 只被那句 `return planStatementRefusal(i+1, …)` 用着），**变异不编译不算证伪**。**§8.3 全量实跑**：gofmt 干净、`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿**（`sql_query` 60.1s）、vet windows/amd64 与 386 各**实测 exit=0、输出 0 字节**、`themecheck` **116 项 PASS / 0 FAIL / 22 图**——**本批净增 0 项像素断言**，而且"为什么计数不动"是查出来的：新那颗按钮长在 `layoutSQLToolbar`，而整条工具栏在 `len(v.pages)==0` 时**根本不排版**（`view.go:3500-3503`），themecheck 的离屏渲染恰好停在空态；图张数按"本次运行新写入 temp 的 png 数"实数得到 22，不是照抄。工具栏这排从三颗变四颗（`执行 · 执行计划 · 停止 · 格式化`），那颗**执行中不置灰**——置灰是"静默拒绝"的另一种写法，而这一族的口径是点了要说出为什么没动。**实机四项未验、都不需要凭据**（MSSQL `SET SHOWPLAN_TEXT` 的低权限报错与真实计划的列形状、MySQL/PG `EXPLAIN` 读回来的列形状、四颗按钮在 150%/175%/200% 与窄窗下的排布、计划被行数上限掐断时那句提示与多份计划翻不翻得动），见 §10.3 同日那条；**本批一次真库都没连过**。**版本号未动**（仍 `1.16.0+ui`；按待拍 ⑤，第一批四笔合并那次交付才是 `1.17.0+ui`，改号与构建同一笔）。**基线同源但不等价**：`db_ops_studio/internal/modules/sql_query` 里 `SHOWPLAN`／`runPlan`／「执行计划」三个词**零命中**（只有 `script_exec.go:156` 那行白名单认 `EXPLAIN`），也就是"一键取计划"这个入口在基线上**根本不存在**、不是实现得不好，回补要整颗按钮＋整个 `exec_plan.go` 一起搬，**回补需另行授权** |
| 09-27 | **【副本】** 按 §6.18 落地**结果网格表头右键「复制列名」**（落地记录见 **§6.18.7**，`1.16.0+ui` 之后未发版）。用户 09-25 那句「sql 查询结果，增加右键复制列名功能」，按 09-26 拍定的 A1 档落地：**右键表头不再一步到筛选面板，而是先弹两行菜单（复制列名／筛选本列）**，筛选因此从 0 击变 1 击——这是这一条唯一真正的代价，也是当时唯一真正的取舍。**改法五处**：① 共享 `components.ActionMenu` 加一条**非导出**的 `layoutAt(gtx, th, anchor)`（`action_menu.go:82`），`anchor==nil` 就是今天"右端对齐、往下 34dp"，两位跟踪页宿主**一行未改**，`Layout:71-73` 退化成一行包装；新增非导出的 `show:60` 而不是复用 `Toggle`，因为右键是"指哪一列"的手势，已开着时再右键另一列该**换列**而不是收起；② 新建 `datagrid_header_menu.go`（`headerMenuItems`／`openHeaderMenu`／`processHeaderMenuDismiss`／`layoutHeaderMenuOverlay`／`onHeaderMenuSelect`），菜单左沿取该列左沿（`columnLeftPx` 已扣横滚）、右端夹进 `g.viewportW`、顶边贴表头下沿，**每帧重算不缓存**；③ 剪贴板写在**组件里**而不是交给宿主（`datagrid_header_menu.go:127-130` 就地 `clipboard.WriteCmd` 再回调新接口 `OnColumnCopy`），因为这条右键要给五张表，宿主侧只该差一句状态栏文案；④ 与筛选面板**互斥**且沿用"先收后开"：`Layout` 开头两道 dismiss（`datagrid.go:239` 面板、`:243` 菜单）都排在表头判定之前，浮层两块排在末尾（`:363`／`:366`），`ClearFilters:132` 两块一起收；⑤ 宿主只在 SQL 结果那一处接 `OnColumnCopy` → `setStatus("已复制列名 " + name)`（`view.go:1106`；建格点只有 `:1101` 一处且 `page.Grid = view.Grid`，一份接线覆盖全部页签），另外四张表按待拍 ⑤ 故意不接，功能照给。**本批最值的一笔是证伪了自己写的口径**：6.18.3 原文写「菜单行是 `widget.Clickable`，不领键盘焦点」，落地取证发现 vendored `widget/button.go:157-160` 让每一颗 `Clickable` 在鼠标**按下**那一步就发 `key.FocusCmd` 抢焦（与 #29 同源），于是「点复制列名」把焦点从网格挪走、`clearSelectionIfUnfocused` 下一帧抹掉格级选中——那条闸门**先红后修**（`TestHeaderMenuKeepsSelectedCell:299`）。修法是 `openHeaderMenu` latch 开菜单前网格是否持焦（`:54`），菜单存续期间**每帧**把焦点按回去（`:105-107`）；承重的是这道每帧命令而**不是**消费回调里那次归位（同一帧后发者赢，对照 C2 撤掉整块仍全绿），口径已就地订正。**闸门净增 10 条**（新文件 `datagrid_header_menu_test.go`，本包 112→**122**、全仓 754→**764**），另有三条既有断言按 6.18.5 第 3 条**改名并加一跳而不是放宽**。**负对照五处逐条真跑，两条红、三条绿**：A 撤 `DismissArea` 登记⇒红；C1 撤每帧 `FocusCmd`⇒红；B1/B2/C2 三处**今天不承重**（B1 被面板自己的整窗收起区覆盖、B2 被 `ActionMenu`"回调时已收起"的契约覆盖、C2 被同帧的 C1 覆盖），三行都**保留**并把"不承重"写进注释（照 `action_menu.go:87-91` 那条既有先例的口径），代价说清：**互斥那两条闸门是"结果"断言，归因不到具体某一行**，不能再对外说成"负对照已证明其必要"。**像素那一环是改出来的不是沿用的**：`cmd/themecheck` 的筛选夹具原本右键一步到面板，改完必须多一跳（移到 `filterMenuX/filterMenuRowY` 点菜单第二行），**补之前 `filter-band`／`filter-w`／`filter-panel`／`filter-row1-gone` 四条立刻红**（红过才证明这四条真在驱动交互链路，不是读了测试后门），补完后 **116 项 PASS / 0 FAIL / 22 图**、净增 0 项 0 图（菜单全是 `ActionMenu` 既有 token；图张数是本次运行新写入 temp 的 png 实数）。**§8.3 全量实跑**：gofmt 干净、`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿**、vet windows/amd64 与 windows/386 各 exit=0 且输出 0 字节。**实机六项未验、都不需要凭据**（粘出来确实是列名、只有 SQL 那张报状态栏、横滚到最右菜单不垂出视口、明暗两板加三档缩放的菜单尺寸、选中格右键再点菜单后 Ctrl+C 仍复制那一格、IME 组合期开菜单不留残字），见 §10.3 同日那条；剪贴板在 headless 下不落系统剪贴板，**"已验证"只到"交给它的那串字是列名"为止**。**顺带发现、本批没动**：两位跟踪页宿主走同一份 `ActionMenu`，行同样抢键盘焦点，与 #29 同形但没有"抹掉选中格"这条具体后果；修要往 `layoutAt` 里加 `releaseClickFocus`，会改动那两位的焦点行为，而本批只点名 SQL 结果 ⇒ 记进 #137 review 台账不动。**版本号未动**（仍 `1.16.0+ui`）。**基线同源**：`db_ops_studio` 的 `datagrid*`／`action_menu` 与本批改的是同一族代码，回补要连 `layoutAt` 锚点、`OnColumnCopy` 与焦点那三处一起搬，**回补需另行授权** |
| 09-27 | **【副本】** 按 §6.19 落地 **SQL 查询「快捷输入」模板与缩写展开**（落地记录见 **§6.19.7**，`1.16.0+ui` 之后未发版）。用户 09-25 那句「美化 sql 按钮旁边，增加快捷输入配置的按钮，可以配置常用的查询语句，可以通过输入指定文本，然后加上快捷键生成语句」，按 09-26 拍定的七条建议档落地。**这一条真正新造的只有一半**：展开那半不新增任何机制——编辑器补全早就把 Tab/Enter 当作「接受高亮候选」、接受动作就是「把光标前那个词整段替换」，模板只作为补全的一个**新来源**排在最前（`autocomplete.go:475-481`），所以「打缩写 + 按快捷键生成语句」是复用已验过的链路，而不是新造一套热键状态机（独立热键要抢在 `widget.Editor` 之前消费按键，与自动缩进、候选接受三方争键，待拍 ② 已否）。**改法五处**：① 新建 `snippets.go`（321 行）——`SQLSnippet{Key,Title,Body,Dialect}`、方言键存**字符串而不是下拉序号**（序号插队会让旧密文里每一条悄悄换引擎）、`matchSnippets:125` 纯函数（精确优先两趟扫、空前缀直接不投、名额 4）、校验与增删、密文读写走 `config.LoadEncryptedJSON/SaveEncryptedJSON`；② 新建 `snippet_dialog.go`（458 行）——`components.ModalDialog` 里「左列表 + 右编辑区」，弹窗开着时整页 `gtx.Disabled()`（`view.go:3099-3105`），按钮按既有配对（取消 `IconX`、确认 `IconCheck`）；③ `autocomplete.go` 新档 `completionSnippet` 与 `addSnippets:732`，注入点带限定符时**不投**（`completionContextAt` 把 `StartRune` 定在点号之后，接受会把正文插成一条能敲进文档的垃圾语句）；④ `view.go` 接线——候选的 `Text` 保持缩写、正文另存 `Insert` 字段由 `insertText()` 读出（高亮、去重、替换区间三项都按 `Text` 算），`refreshCompletion:5376-5377` 每帧从**用户级**副本抄切片头、方言按**本页签**连接算；⑤ `sql_toolbar.go:52` 那颗 `IconZap` Ghost 按钮。**两条真实数据丢失路径就地堵掉**：`removeSQLSnippet` 返回**复制一份**的切片而不是原地前移（内存副本同时被每页的 `completionState.snippets` 引用，原地搬元素会让另一页在帧中读到错位的一行），以及 `persistSQLSnippets:302-305` 那道「读失败就不写」——写盘这一头必须自己认得「我读到的东西是坏的」，因为漏掉任何一层守卫的结果都是**用空列表覆盖掉用户的全部模板**。**三条口径订正**（都是落地时发现的文档与代码不符，见 §6.19.7）：上限 100 满了从「淘汰最旧」改成**拒绝新增**（模板是用户手写的资产，静默吃掉一条比拒了重；收藏那条能淘汰是因为它本来就是自动记录的历史）；§6.19.5 点名的 `insertSnippetAt` **不存在**，按待拍 ② 复用 `acceptCompletion`；§6.19.5 第 6 条量的是**第 5** 颗而不是第 4 颗，且「加按钮前后位置不许动」是一次历史 diff、树里没有可比对象，改成可执行的等价形状——五颗在 1180 与 960 两档下**都有命中点、横向严格递增、纵差小于 2px、坐标逐点相同**（窄档取 `app.MinSize` 的 960dp；720 那档实测整条工具栏下移 4px 但低于程序允许的最小窗宽，只把数字留在注释里不当闸门，也不对外说"窄到 720 也没事"）。**闸门净增 16 条**（新文件 `snippets_test.go` 738 行；本包 PASS 205→221、全仓 top-level（PASS+SKIP）764→780；7 条 SKIP 一字未动）。**负对照三条逐条改源真跑红再还原**：① 撤方言过滤⇒表驱动四支加端到端那条一起红；② 撤写盘守卫⇒先红在「读失败期间居然写盘成功」，把那条 `t.Fatal` 临时降成 `t.Log` 让执行走到文件比对，第二红是「文件被写成 `"\x1cX\xf9Z…"`，用户原有的模板没了」——**这才是这条闸门存在的全部理由**；③ 撤名额⇒红在「模板占了 16 个名额」（16 就是 `completionLimit`，表名候选被整批挤光）。**两条"红过才算取证完"的修正改的是测试写法不是实现**：第一版在从未布局过的 `Editor` 上 `SetText`+`SetCaret`，展开成 `...ordersf;`、弹层也不开，根因在 vendored gvcode——`textView.Replace`（`third_party/gvcode/editor/text.go:349`）两端都经 `closestToRune` 解算、没有 layouter 时把 `(0, 2)` 的选区解成 1 个 rune，而首次布局会把 `SetCaret` 存的原值按**行尾**解算掉（探针 `sf;` 到 3），修法是把夹具改成逐帧驱动 + 布局后用 `appendThenStepBack` 接文本再退回插入点，**不是**把断言改成"当前这个值"；另一条红在「状态栏没报『快捷输入不可用』」，查下来是 `snippetItems()` 根本不写状态栏、报的人是 `openSnippetDialog()`，于是改断言顺序而不是给 getter 加副作用。**如实记下没做的一项**：密文文件 0600 权限位**没有闸门**——Windows 上 `os.Stat` 拿不回 POSIX 模式位，写了必红在环境而不是红在实现（全仓也没有任何一条测试断言过它），这一档改由「密文里读不出明文」+「读坏了不写」两条守，与 §6.19.2 建议照抄的 `favorites.go` 同处境。**§6.19.3 那句"给右侧方言标签留先省略的余地"本批没需要**：五颗按钮的坐标在两档窗宽下逐点相同，那段标签一位未动。**§8.3 全量实跑**：`gofmt -l` 干净、`go build ./...` 通过、`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿 / 0 FAIL**、vet windows/amd64 与 windows/386 各零告警、`themecheck` **116 项 PASS / 0 FAIL / 22 图**、净增 0 项 0 图（弹窗、卡片、下拉、表格行、按钮全是既有 token；那颗入口按钮与 §6.20.6 那颗同生死——`len(v.pages)` 为 0 时整条工具栏不排版，themecheck 恰好停在空态）。**实机六项未验**（真按 Tab 展开、模板跨重启还在、密钥不在位时不崩且报「快捷输入不可用：…」且密文文件一个字节都不许多、IME 组合期打缩写不留残字、方言绑定在真连接上那一刀、工具条与弹窗在真 DPI 下的形状），前三项不需要凭据，见 §10.3 同日条。**版本号未动**（仍 `1.16.0+ui`，下一个 MINOR 取 `1.17.0+ui`）。**基线同源**：`db_ops_studio` 没有 §6.18/§6.19 这两批，回补要连 `Insert`/`insertText()` 那道分叉与每帧抄切片头的写法一起搬，**回补需另行授权** |
| 09-27 | **【副本】** 按 §6.20 表第 2 行的**后半**落地**查询超时档**（第二批①，落地记录见 **§6.20.7**，`1.16.0+ui` 之后未发版）。起点不是"想要一个超时"，是 §6.20.3 那张驱动表量出来的**可达缺陷**：MSSQL（go-mssqldb 1.7.2）与 PG（lib/pq 1.10.9）在预登录拨号阶段不认 ctx、黑洞端口上 5 秒都不回，于是"页签永远停在执行中、界面上没有任何一条路自己走得出来"在真库上会发生，而本工具此前**整条查询路径一个 deadline 都没有**。**四条口径**：① **超时落在自己的等待上**——不是"给 ctx 加个 deadline 就完事"，deadline 只约束驱动肯认账的那一段，到点由本工具自己把这一页放回可用、**不等那条协程结束**，它之后真回来那份结果由执行代际丢掉；② **超时与「停止」共用同一条取消通路**（看门狗调的就是 `page.Cancel` 那个闭包本身，不另建第二套取消真值，§6.20.1 第 2 条的硬约束）；③ **一次点击＝一个 deadline**（多语句脚本也算一次，"在转圈"的是这一页；拆成逐条反而让"总共等了多久"没有答案），且「执行计划」那颗按钮共用同一份簿记——只挂一边就是"点了计划、页签永远转圈"的老路；④ **档位是启动那一刻的快照**，六档 `不超时／30 秒／60 秒／2 分钟／5 分钟／15 分钟`、默认 60 秒，0＝恢复本批之前"一直等"的行为，所以改档位只影响下一次点击。**生产代码六处**：`config/appsettings.go` 的 `QueryTimeoutSec *int`（**指针**：显式 0 与没设置过是两回事）＋`EffectiveQueryTimeoutSec()`（nil 与**负数**一起回落默认档——这是唯一那条不让页签永远转圈的保险，而"手改成 -1 就没了这条保险"恰好是本项要修的症状态）＋`WithDefaults` 补 nil＋两个常量、新文件 `sql_query/query_timeout.go`（97 行：`tabRun` 一份簿记、执行协程与看门狗都只读它，**只有 `sec > 0` 才挂 `time.AfterFunc`**）、`view.go:818` 与 `exec_plan.go:235` 两条路径改成同一个 `beginTabRun`（簿记只有一份）、`view.go:405-407` 启动读一次偏好（用户可能从没打开过设置中心）＋`view.go:606-609` 只写内存字段（口径 4 的落点就在这两行之间）、设置侧九处挂点（树节点枚举／归组／标题／面包屑／档位表／从偏好回灌／下发／树里那一行／详情页那一行）、`ui/layout/shell.go:149-152` 一行接线。**闸门净增 18 条**：本包 221→**232**、settings 60→**66**、config 45→**46**、全仓 top-level（PASS+SKIP）780→**798**；三层为纯函数 2／白盒 3／跨帧点击链路 13，**方言是按每条要的形状挑的**——证"放人不等驱动"必须用 MSSQL（驱动不认账），证"迟到的回投被丢掉"必须用 MySQL（黑洞上约 10ms 真会回来），用反了就是把空断言当证据。**本轮最值钱的一条取证**：挡"超时给已结束的页签补刀"的是**两条各自独立的防御**（协程收尾 `run.finish()` 里那句 `Stop()`、`releaseTimedOutRun` 开头按 `Running` 与代际让路），**单摘任何一道端到端那两条都还绿**——于是把"两条一起摘"写成两条闸门的正证、把"每一道单独承重"交给两条白盒（这也是 `TestReleaseSkipsTabThatAlreadyFinished` 与 `TestReleaseSkipsTabOfSupersededRun` 存在的全部理由），而不是假装一条端到端闸门钉得住两道防御；`Stop()` 单摘全绿的因果也写清了：它守的是资源与噪声（一条到点就往没人再消费的队列里塞回调的计时器），行为后果被代际判据**完全**掩盖。**负对照十九处逐条真跑**（每次只改一个点位，跑完 `cp` 还原并 `cmp` 核对字节，十九句红字原样入表）：**另有三条变异实测全绿并如实记下、不补假证据**——把表里那一档默认值写成 `config.DefaultQueryTimeoutSec`（常量改成多少表里就是多少⇒"默认档必须在表里"沦为恒绿废话，所以那一档必须是**字面量**，这条实证进了 `global_settings.go:407-409` 的注释）、只删 `WithDefaults` 补 nil 那一行（`EffectiveQueryTimeoutSec` 自己还兜着，两道兜底各摘一道行为不变）、删掉设置树里那一行（**既有 5 条全绿**⇒当场补 `TestDatabaseGroupLeavesAllHaveTreeRows`，而这处覆盖面空洞**不属于本批**：详情页的分组标题／节点标题／面包屑全来自三个 switch，删掉树里那一行一个字都不会变，熔断行数 §6.10 与监控采集间隔 §6.16 的既有闸门同形）。**两处写法值得单独钉**：`releaseTimedOutRun` **不写** `page.Duration`（屏幕上留着的是上一次的结果，写进去就读成"这条查询 60 秒出结果"这种假话，而那个数字正是会让人决定要不要加超时的依据）；**不新增锁**（到点先 `cancel()`、再把"放回来"经 `enqueueLoadResult` 排进**既有那条 FIFO UI 队列**，两条回调排同一个队列先后唯一，互斥只靠已有的 `Running`／`Epoch` 一对判据——§6.20.3 留下的那两把锁语义在这里第二次承重）。**撞过的一条夹具坑**：`newPage` 把新页签插到 `v.pages` 的**队首**并激活下标 0（`view.go:2522`），所以"另一页上的正对照"若按下标取末位，拿回来的正是刚被超时放回的那一页——两条闸门读写同一个结构体，红一句"页 0 被迟到的回投改写"而生产代码一个字没错；修法是取新页一律经 `v.currentPage()`，并加一条 `second == first` 的前置守卫把它钉住。**shell 那一行接线为什么不补闸门**：`monitor_interval_test.go` 的先例是"NewShell 里注册时立即下发一次"必须验，因为那两个监控页当时**不自己**读偏好；本项不同——`View` 起手就读偏好（N13 会红），所以在 shell 层再断"NewShell 之后读数正确"是**恒绿**的（回调丢了也有那条读数顶着），钉不到接线；链路改成两条各自可归因的闸门（设置侧"改了会下发"＋执行侧"起手读数"与"快照只影响下一次"），为此一度加过一个导出的 `QueryTimeoutSec()` 读数器，**已撤**——没有可归因的消费者就留死代码。**§8.3 本轮重测**：`gofmt -l internal cmd` 无输出，`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿、0 失败**（`sql_query` 64.9s／`ssh_terminal` 52.0s／`settings` 19.0s），`go vet` windows/amd64 与 windows/386 各**实测 exit=0、输出 0 字节**，`go run ./cmd/themecheck` **116 PASS／0 FAIL**、图张数按"temp 目录里本次新写入的 png 实数"数得 **22**；**本批净增 0 项像素断言／0 张图**，因果与 §6.20.6 同一句：这一族没有新控件，屏幕上多出来的只有状态栏那句话，而它在 `len(v.pages)==0` 的空态里不排版。**版本号仍未动**（`internal/version/version.go` 停在 `1.16.0+ui`；按待拍 ⑤，第二批合并的那一次交付才是 `1.17.0+ui`，改号与构建同一笔）。**本批一次真库都没连过**：黑洞 TCP 端口（只 `Listen` 不 `Accept`）＋真驱动造"真的还在跑"，不猜凭据、不碰任何真实库；实机四条（真实慢查询到点后服务端会话是否还在、要不要跟着 KILL 撞待拍 ⑥、`不超时`档在真库执行段上是否还挂死、改档位是否只影响下一次点击，加一句超时文案被 `MaxLines=1` 掐断后读不读得懂）见 §10.3 同日那条，**都不需要凭据**。**基线侧同源、本批未动**：`db_ops_studio` 仍是全局 `if v.queryRunning`（该仓 `view.go:572`）且整仓 `beginTabRun`／`QueryTimeout` 零命中、回补需另行授权 |
| 09-27 | **【副本】** 按 §6.20 表第 1 行的**前半**落地**页签保持连接**（第二批②，落地记录见 **§6.20.8**，`1.16.0+ui` 之后未发版）。起点是取证那一条形状：`executeQuery` 每次点「执行」都 `sql.Open` → `Conn` → 出函数 `Close()`，于是 **`#temp` 表／会话级 `SET` 跨点击留不住**（第二下点执行就已经换了一条连接）、每次都重新登录一次、想按服务端会话去查自己那条连接**没有稳定身份可读**。**四条口径**：① **一个页签一条物理连接**，与执行状态一样按页签存（§6.20.3 那次「状态搬家」正是它的前置），切页签／改 SQL／反复执行都不重拨，**换资产、换连接类型、改连接串、换目标库或 Schema、换驱动**才重拨——少判任何一项的症状都是"查询发到一条不是用户以为的那条连接上"，比不重拨更坏；② **没有执行的时候才计时**，空闲满一个档位才回收，正在跑那一条不许被回收手掐断（这是"现场挂着五六个页签、而按院采购的许可可能按会话计数"与"临时表要跨点击活着"之间的折衷，两头都在设置里给得出话）；③ **失败的那一次不留会话**——取消、超时、报错三种收尾都关掉，理由不是省事而是 **ctx 取消之后 `database/sql` 把那条专用连接判死还是留着取决于驱动**，本批一次真库都没连过、验不了，用一次重拨换掉"第二下点执行报 broken pipe"；④ **「不保持」那一档就是本项之前的行为**，留着它是因为持久会话不是纯收益、现场要能一句话关掉。**「事务模式」不在这一批**（`session.go:39-41` 把这句话写进了源码注释）：它要在工具栏那排加三颗动作按钮，而排布只有真机判得（§6.20.7 实机第 ③ 条同一条理由），这一批先把它的前提做出来——会话级回滚安全网＋一条连接＋一个可报名字。**生产代码八处**：新文件 `sql_query/session.go`（467 行：`pageSession` 身份五项、`sessionFor`、`borrow`／`giveBack`、`armIdleLocked`、`dropSession`、`sessionIdentity`、三份方言 SQL、`withSessionConn`）、`view.go` 八处挂点（页签长出 `sess` 字段、启动读偏好、`SetSessionIdleSec` **只写内存字段**、`Shutdown` 收全部、**点下去那一刻**取会话并把指针当**协程参数**传进去、`executeQuery` 改走 `withSessionConn`、`closePage` 摘会话）、`exec_plan.go` 两条路径（**「执行计划」与「执行」共用同一条会话**，只接一边就是"点了计划、临时表没了"）、`sql_toolbar.go:85-92`（那一格尾部加**服务端给的**编号，且只在读得到时出现）、`config/appsettings.go`（`SessionIdleSec *int` 指针＋`EffectiveSessionIdleSec()` nil 与负数一起回落＋两个常量）、`settings/global_settings.go` 十一处挂点（六档表 `不保持／1 分钟／5 分钟／10 分钟／30 分钟／1 小时`，**10 分钟那一档写的是字面量 600**）、`settings/view.go` 的 `SetSessionIdleChanged`（注册时立即下发当前值）、`ui/layout/shell.go:153` 一行接线。**闸门净增 35 条**：本包 PASS 232→**261**、settings 66→**71**、config 46→**47**、全仓 top-level（PASS+SKIP）798→**833**；三层为纯函数 6／白盒与资源 12／跨帧点击链路与线程纪律 17。**本轮最值钱的一条**是自己写下的一道"看起来在测、其实什么都没测"的闸门：`TestIdleReaperSkipsBusyRun` 原本的形状是"挂短档位 → 让一次执行堵在黑洞上 → 等到点"，**两处变异全绿**，根因读代码才看见——**计时器只在 `giveBack` 里挂**，一次从没成功过的执行根本不挂表，于是 `if s.busy` 那一段永远走不到；把夹具改成两段（第一段先成功收尾，第二段才是堵着的长跑）后 `reaper-ignore-busy` 立刻真红，同一次变异还顺手证伪了自己写的代码：`busy` 分支里那句**重排队不承重**（执行结束时 `giveBack` 一定会重新挂表或关掉连接），所以**那一行删掉**而不是留一条恒绿闸门。**变异二十五处逐条真跑**（每次只改一个点位，跑完写回原文）：**24 处红、红输出原样抄进 §6.20.8 那张表**；**唯一一处全绿是 N5**——摘掉 `matches` 里 `s.driver == driver` 五条子用例一条都不红，因为**驱动名本来就在 DSN 摘要里**，那一判被摘要**完全覆盖**；那一行**留着**（五项里最便宜的一次比较），但注释不许再把它写成独立判据，**这条绿不是没测、是覆盖了两次**，与 §6.20.7 那三条绿同一口径记账。N16（`TryLock` 改回 `Lock`）的红形状也值得单记：它不是"值不对"而是**这条闸门跑不完**（`panic: test timed out`），所以这类"UI 线程不许等那把拨号锁"的断言必须自带时间墙（`select` 加 `time.After` 先 `t.Fatal`），红字才落在人话上而不是 Go 运行时的堆栈上。**两处写法值得单独钉**：**UI 线程一律不许排队等 `mu`**——那把锁里在做 `sql.Open`，而 §6.20.3 量过 MSSQL／PG 对黑洞端口的预登录拨号 **5 秒不响应 ctx**，工具栏每帧要读编号、关页签与 `Shutdown` 要碰这条会话，它们若去抢锁，症状就不是"这一页还在连"而是**整个窗口钉住**，所以界面上要读的那几样（编号副本、`closing`、`closed`、`idleSec`）全走原子、`dropSession` 用 `TryLock` 拿不到就只落标记由收尾时按它放掉；**回滚安全网只在「保持」那一档发、且排在用户那句之后**（断的是**整段发出序列**而不是计数——计数看不出发反了），四家里**只有 MSSQL 要包 `IF @@TRANCOUNT > 0` 判据**，无活动事务时裸 `ROLLBACK TRANSACTION` 报 **3903**、会把一次**已经成功**的执行拖成收尾失败。**DSN 不留原文**：`sessionDSNHash` 取 `sha256(driver ‖ 0x00 ‖ dsn)`，日志键只到摘要前 8 位——这一族本来就会把连接串存进字段、拼进日志，而它带口令。**问编号那一句挑的是只读本会话的那一族写法**（`@@SPID`／`CONNECTION_ID()`／`pg_backend_pid()`／`SYS_CONTEXT`），**刻意不查** `sp_who`／`v$session`／`pg_stat_activity`，因为那几样要额外权限且未必读得到自己；读不到时那一格**整段不画**，而不是把一次正常执行说成失败。**一条实现教训**：`TestClickPlanTakesSessionAtClickTime` 第一版断"取计划失败之后会话应当被丢掉"、实测红，但那**不是产品缺陷**——一次**拨不通**的会话既不挂计时器也不持资源，留着只为下一次点击省一次 `sql.Open` 的构造；第一版把口径 3（说的是**已经拨通之后**的失败）错读成了"拨号失败也要撤认领"。**shell 那一行接线不补闸门**：与 §6.20.7 同一条理由且这里更硬，`View` 起手自己读偏好（N22 会红），在 shell 层再断一次是**恒绿**的、钉不到接线。**§8.3 本轮重测**：`gofmt -l internal cmd` 无输出，`go test ./internal/... ./cmd/studio -count=1` **15 个包全绿、0 失败**（826 PASS ＋ 7 SKIP；`sql_query` 68.5s／`ssh_terminal` 51.4s／`settings` 19.1s），`go vet` windows/amd64 与 windows/386 各**实测 exit=0、输出 0 字节**，`go run ./cmd/themecheck` **116 PASS／0 FAIL**、图 22 张（temp 目录里本次新写入的 png 实数）；**本批净增 0 项像素断言／0 张图**——新增的只有工具栏那一格编号与设置树里那一行，前者在空态里不排版、后者结构上碰不到（§6.20.7 的 N19 已量过）。**版本号仍未动**（`internal/version/version.go` 停在 `1.16.0+ui`；第二批合并那一次交付才是 `1.17.0+ui`，改号与构建同一笔）。**本批一次真库都没连过**：自录假驱动（记拨号次数、发出序列、活的连接数）＋黑洞 TCP 端口（只 `Listen` 不 `Accept`），不猜凭据、不碰任何真实库；实机六项＋一眼验见 §10.3 同日那条，其中**「这一条是这条路线在医疗现场最可能被推翻的前提」**是第 ① 项——中间隔着 PgBouncer／TCP 网关时会话保持并不等于同一条后端连接。**基线侧同源、本批未动**：`db_ops_studio` 的 `sql_query` 里 `pageSession`／`SessionIdle` 零命中（本轮实 grep），回补需另行授权 |
| 09-27 | **【副本】** 按 §6.20 表第 1 行的**后半**落地**事务模式**（第二批③，落地记录见 **§6.20.9**，`1.16.0+ui` 之后未发版；**至此 #1 整项完成**）。动手前先做了一件取证的事：读 `database/sql` 1.20 本体，把代码里**凭印象写下的五处 SDK 说法**逐条对源码——**全错**，包括那句被抄了三四个地方的 `sql: Conn has pending transaction`（**整个 stdlib grep 零命中，这句话根本不存在**），以及"事务开着时 `Conn.ExecContext` 会直接报错"（本机实测**不报错**：`Conn.BeginTx` 把 `closemu` 的读锁一路持有到事务结束，语句照发、照跑在**同一条物理连接**上）。真症状恰好相反、而且更坏：`Conn.Close()` 在带未完成事务的连接上 CAS `done` 之后**阻塞在自己那把 `closemu` 的写锁上**、只能由事务收尾解开 ⇒ 一次被驱动判死的语句（网络半途断、`deadline exceeded` 那一族）走 `Conn` 会**永久堵在 `defer releaseConn()` 上、超时看门狗救不了它**（实测 3 秒仍不返回、驱动零字节），协程泄漏、页签永远停在「执行中」；走 `*sql.Tx` 则立刻 `driver: bad connection`（`Tx` 有**独立**的 `closemu`，实测同一条链路 30 毫秒返回）。**五条口径**：① **事务开在页签上**（§6.20.3 起运行态就在页签上，同一形状）且**一层不嵌套**，`Tx` 与它所属会话同生共死，页签上那个 `TxOpen` 是会话 `txActive()` 的**抄件不是第二处记账**；② **`BEGIN` 由驱动本体发**：`Conn.BeginTx(nil)` 之后**不再补任何自拼 SQL**，因为四家实测**完全不同形**（MSSQL 走 TDS `BeginXact`、**屏幕上根本没有那句文本**；PG `BEGIN READ WRITE`；MySQL `START TRANSACTION`；**go-ora 一个字节都不发**，只翻 `autoCommit`，Commit/Rollback 走操作码 `0xE`/`0xF`），自拼一句等于替四家各挑一种错法；且 `nil` `TxOptions` 恰好绕开 go-ora 直接拒绝只读事务与非默认隔离级那一档；③ **事务开着时用户的语句发在 `Tx` 上**，走 §6.20.8 已有的 `borrow`／`giveBack` 接缝（`sessionExecer`：`tx != nil` 交 `Tx` 否则交 `Conn`），三个执行器只换参数类型、**语句收尾那套一字未动**，所以那一句仍在用户以为的那条物理连接上、临时表与会话级 `SET` 都不丢；④ **未提交期间收尾不撤会话、不发回滚安全网、空闲回收让路**（`giveBack` 在 `txOpen` 时直接返回、`armIdleLocked` 不挂表、`reap` 判 `txActive` 跳过）——**「不撤」与「不挂表」是同一件事的两半**：撤了 `keep=false` 会走 `closeLocked`，**服务端随断连回滚、事后无从追查**；`beginTx` 也**不挂新计时器**（原来那条 `idle` 是上一次 `giveBack` 挂的，`beginTx` 只把它 `Stop` 掉不留，"到点不许掐掉未提交"这件事整个族里只有 `reap` 那一句判据真正挡得住）；⑤ **`begin`／`commit`／`rollback` 不可取消、目标变更时拒绝执行而不是换连接**：`Commit`/`Rollback` 没有 `Context` 形式（`Tx` 那 20 个方法／公开 12 个里没有一个读或换 `ctx`），「提交」在网络上卡住时给不出「停止」，所以**只在三颗按钮自己的在途窗口里禁用**（禁用控件仍登记命中区，置灰证明不了任何事），换资产那条路是**整段拒绝而不是改文案**（重拨等于回滚）。**生产代码六处**：新文件 `tx_mode.go`（227 行：六句文案常量、`syncTxState`、`txTarget`、`beginTxMode`、`commitTxMode`/`rollbackTxMode`、`finishTx`、`txEndingText`、`txEndFailureText`）、`session.go` 加 `tx`/`txOpen` 两字段与 `beginTx`/`endTx`/`txActive`/`txStateOf`/`txGuardRefusal` 五个函数并把 `borrow`／`giveBack`／`armIdleLocked`／`reap`／`closeLocked` **五处**改成认事务、`view.go` 页签两个原子字段＋三颗按钮建与接线＋点「执行」/取计划**之前**的换目标守卫、`sql_toolbar.go` 一到两颗按钮与状态段（「未提交」**排在会话编号之前**）、`exec_plan.go` 同一条守卫、`script_exec.go` 三个执行器改收 `sessionExecer`。**闸门净增 19 条**（21 条 PASS 含 2 个子用例）：`sql_query` 261→**280**、全仓 top-level（PASS+SKIP）833→**852**、settings 71→71、config 47→47（**这一批一个新设置项都没加**，事务模式吃的是 §6.20.8 那档「页签保持连接」）；三层为纯函数 3／白盒与资源 11／跨帧点击链路 5，**成功路径全部走白盒**（发在 `Tx` 上还是 `Conn` 上从结果集一个字都看不出来、MSSQL 的 `BEGIN` 没有文本可比、而"未提交那一批还在不在"只在**下一次点击**才显形）。**11 处变异逐条改源真跑：10 处红**、红输出原样抄进 §6.20.9 那张表；**一处实测全绿并如实记下**：M10 撤掉 `beginTx` 里那句 `idle.Stop()` 后 21 条 PASS 一条都不红，根因是**这一族唯一挡得住回收的防御只有 `reap` 里那句 `txActive` 判据**（计时器撤不撤都被它拦住），而那句自己已有 M3 的红字护栏 ⇒ **M10 的绿是"同一条不变量被钉了两次"，不是没测到**；代价要写明白：**「撤掉 beginTx 里那句 idle.Stop」这件事本身没有闸门**，于是 `reap` 抬头与 `TestReaperSkipsTxSession` 抬头两处写着"两道各自独立的防御"的注释**全部改写成实话**，§6.20.7 立的那条「两条防御各配一道闸门」在这一处**照办不了**、已明写为什么。另有两条覆盖面边界同样进表：M4a（收尾整段不发回滚）与 M4b（先关连接再回滚）**红的是同一句断言**——那条闸门只证"连接被放掉了"，**分不清是没发还是发晚了**；M5（守卫整段删）与 M6（守卫挪到换会话**之后**）红的也是**同样三句**，「执行」那一条子用例分不出这两种坏法。**一条实现期真缺陷**：「开始事务」那颗原来复用 `executeQuery` 的 `txGuardRefusal("执行查询")`，界面上会答**"这一页有未提交的事务，先点「提交」或「回滚」再执行查询"**，而用户正要点的就是"开始事务"——`txGuardRefusal` 改收一个 `opener` 参数。**shell 那一行接线不补闸门**（与 §6.20.7／§6.20.8 同一条理由：`View` 起手自己读偏好，在 shell 层再断一次是恒绿的）。**§8.3 本轮重测**：`gofmt -l internal cmd` 无输出，`go vet` windows/amd64 与 windows/386 各**实测 exit 0、输出 0 字节**，`go test ./internal/modules/sql_query/` 单跑 **ok 68.991s**，全仓 **852**（845 PASS ＋ 7 SKIP，15 个包全绿），`go run ./cmd/themecheck` **116 PASS／0 FAIL**、图 22 张；**本批净增 0 项像素断言／0 张图**（工具栏那三颗在 `len(v.pages)==0` 的空态里不排版，**而这三颗的排布恰恰是本项唯一没有闸门的部分**）。**版本号仍未动**（`internal/version/version.go` 停在 `1.16.0+ui`；第二批合并那一次交付才是 `1.17.0+ui`，改号与构建同一笔）。**本批一次真库都没连过**：自录假驱动（记拨号次数、发出序列、活的连接数）＋黑洞 TCP 端口（只 `Listen` 不 `Accept`）＋本机 stdlib／驱动源码逐行取证，不猜凭据、不碰任何真实库；实机七项见 §10.3 同日那条，其中**第 ④ 项是个要现场拍了才能改的开口**（MSSQL 在事务里改 `SET SHOWPLAN_TEXT` 到底答不答应，离线结构上碰不到，本批的守卫只挡"目标换了"、没挡"事务开着"）。**基线侧同源、本批未动**：`db_ops_studio` 的 `sql_query` 里 `beginTxMode`／`tx_mode.go`／`sessionExecer`／`txGuardRefusal`／`TxOpen` 五个词零命中（本轮实 grep），回补需另行授权 |
| 09-27 | **【副本】** 按 §6.20 表第 3 行的**便宜那一半**落地**执行失败说清断在哪一条**（第二批④，落地记录见 **§6.20.10**，**未发版**：`1.17.0+ui` 已出过产物，本批落在它之后）。起点是取证那一条判断：`executeQuery` 的失败分支今天一句 `return err`，把循环手里**本来就在算着的三样**（语句序号、总条数、失败前成了几条）连着驱动原文一起丢回调用方，状态栏于是只剩「查询失败: mssql: ...」——十句的脚本断了，屏幕上读不出断在哪一句、前面那九句算什么；贵的另一半（行号／列号）要切分器连偏移量一起交回来，**这一档没动它**。**五条口径**：① **载体不改写**——新错误类型 `statementFailure` 的 `Error()` 与 `Unwrap()` 原样交回驱动那个错，所以既有的判断一条都不受影响：`withSessionConn` 收尾用的 `err == nil`（§6.20.8 口径 3）、超时与「停止」共用的 `errors.Is(err, context.Canceled)`（§6.20.7 口径 2）、以及把 err 打进日志的那几处；把定位信息直接拼进 `Error()` 也能跑，但那一来"错误值"就变成了"界面文案"，协程里那份日志与屏幕上那一行会开始各说各话；② **最常见的情形一个字都不变**（单条语句与选区执行是现场绝大多数点击，页脚只有一行，多出来的字都要用可感的信息换），这一条不是风格要求、有专门的闸门拿本轮之前那句拼法**现算一遍再逐字节比**；③ **编号只补"文本里没有号"的那两家，取不到就整段不出现**（不造「错误 0」，现场读起来像真编号；不画空的方括号）；④ **`executed` 读完成的语句数、不读 `ordinal-1`**（一旦哪天要跳过某类语句——取计划那一路已经跳过 `USE` 与 `SET`——`ordinal-1` 就开始说谎），措辞用「已执行」不用「已提交」（脚本自己写了 `BEGIN TRAN` 时落不落盘在我们这一层不可证），而事务模式开着时那几条确实还在事务里、于是补一句「（未提交）」、读的是会话那份原子副本；⑤ **与结果集来源记账同一套 1 基序号**（§6.20.5 的 `attachStatementOrigin`，「结果集 1 · 语句 1」与「第 2/3 条」必须读成同一批，两边各数一遍迟早会飘）。**编号那一格是先逐个读完四家驱动本体才决定要不要做的**：go-mssqldb 的 `Error()` 是 `"mssql: " + Message`、数字要经 `SQLErrorNumber()`（`error.go:26-28`、`:34-37`，那段结构体注释明写这组访问器就是为了让调用方不必 import 本包）；lib/pq 同样是 `"pq: " + Message`、要经 `SQLState()`（`error.go:452`、`:406`）；**go-sql-driver 与 go-ora 的文本里已经带着号**（`Error 1146 (42S02): ...` 与 `ORA-00942: ...`），补了就是两遍，且 go-ora 的 `ErrCode` 是裸字段、该类型没有任何访问器，要取就得 import 它的 `network` 子包 ⇒ `databaseErrorCode` 里**没有方言分支**、只有两个访问器接口（`exec_error.go:68-88`），这两个方法名各自只有一家驱动有、误命中概率为零；Go 1.20 的 `database/sql` 没有 `ErrorNumber` 这类标准接口，这条先验过再写。**生产代码四处**：新文件 `sql_query/exec_error.go`（126 行：载体、两个访问器接口与 `databaseErrorCode`、那一行文案 `executionFailureText`）、`view.go:1057-1067` 失败分支改回传载体（六样一次填齐）、`view.go:919` 改走 `executionFailureText(err)`（页签那份 `page.Status` 跟着同源）、`session_test.go` 的记账驱动多一个注入点。**闸门净增 11 条函数／17 个子用例**（488 行）：`sql_query` 280→**291**、全仓 top-level（PASS+SKIP）852→**863**、FAIL 0、15 个包 ok；分四层——说什么话（纯函数八例形状＋三条"刻意不说"）、编号从哪来（四家各摆一个**真**驱动错误进来，含 `mssql.Error` 值类型与 `fmt.Errorf` 包一层 `%w` 后仍能命中；另有一条闸门专钉那张对照表的**四条前提**，哪天驱动把号写进文本这里就红，而那时该做的是撤掉提取而不是让用户看两遍同一个数）、真从循环里长出来（服务端错误本体从驱动层注进来，要走过「驱动 → database/sql → 循环 → 载体」整条路才到得了断言）、反面（两条连接档位各点一次「执行」再点「停止」，连接期失败**不许**凭空长出「第 N/M 条」）。**变异 12 处全部红、全部能编译、无一处 PATTERN-MISS**，其中两条要记：**M4（不填 `code`）是这一族最晚补上的一条，而它只红一条闸门**——主闸门注入的是 Go 错误、那一格本来就该是空串，把整行删掉它照样绿；补法不是"给测试加一句断言"而是**换注入的错误本体**（交回 `mssql.Error{Number: 8152}`，与真库回上来的形状一致），于是编号必须穿过整条链才到得了断言。**M12 的第一次落点是错的、纠正过程留在文档里**：变异点原本选在 `withSessionConn` 里那句 `err = use(conn)`，它编译通过、闸门全绿——**但这不算证伪**，会话档的失败发生在 `sess.borrow` 里（拨号与问身份那两步），`use(conn)` 一次都没被调用；改到真正的出口（`runQuery` 协程里 `executeQuery` 返回之后）才两条点击子用例都红。教训与 §6.20.9「变异不编译不算证伪」同族：**变异必须落在被测那条路径真会走到的位置**，否则"绿"证的是变异没生效。**本轮最值钱的一条是差点写出来的恒绿闸门**：第四层最初写成"点「停止」之后状态栏要说出语句序号"，实测才看清那条路上压根没有载体可用（黑洞端口的失败发生在拨号期），而改出来的那一行与本轮之前的拼法**逐字节相同**——任何输出断言都分不开两种写法，于是一条"验证新功能"的闸门会天然恒绿。处理是把它换成一条**反面闸门**（不许凭空长出定位）＋把剩下的缺口如实记成两条边界：**① `runQuery` 那一句接线没有输出层面的闸门**（换回旧拼法没有一条闸门会红），要钉住它得有一台会说 MySQL／PG 握手的假服务端，那是新增依赖级的事、本轮不做，改由 §10.3 那条实机项顶；**② 行号／列号仍然不可求**（切分器今天只交回裁剪后的字符串，这一档刻意不动），贵的另一半仍留在 §6.20.1 第 3 条（第三批）与 #6 参数化查询同批只回归一次。**§8.3 收尾按同一口径复跑一次，两次数字一致**：`gofmt -l internal cmd` 无输出，`go vet` windows/amd64 与 windows/386 各 exit 0、零输出，`sql_query` 单跑 `ok 54.147s`（本包 top-level 291、嵌套子用例 95 另计），全仓 **856 PASS ＋ 7 SKIP ＝ 863、FAIL 0、15 个包 ok**，`cmd/themecheck` **116 项全 PASS、0 FAIL、22 张图**；**本批净增 0 项像素断言／0 张图**（一个控件都没加，改的只有状态栏那一句字符串与协程里回传的那个错误值）。**版本号不动**（`internal/version/version.go` 停在已出过产物的 `1.17.0+ui`，下一档交付才是 `1.18.0+ui`，改号与第九节回填同笔、按 §8.4 递增 MINOR；**本轮没跑 `build.sh`、没动产物**）。**本批一次真库都没连过**：那张四家对照表读的是模块缓存里的驱动源码，闸门全在进程内（记账型假驱动＋黑洞端口＋`input.Router` 跨帧点击）；实机六项见 §10.3 同日那条，且**与第二批前三条不同，这一族的实机项全部要真连接**（要的就是服务端错误本体），其中「前面 N 条已执行」那一项另需能写的账号。**基线同源、本批未动**：`db_ops_studio` 里 `statementFailure`／`executionFailureText`／`databaseErrorCode`／`failFor`／`setFailErrOn` 五个词零命中（本轮实 grep，各 0 个文件），回补要连 `exec_error.go` 与 `view.go` 那两处一起搬，**回补需另行授权** |
| 09-27 | **【副本】** 按 #137 全项目 review 落地 **同名资产与只靠时间戳的 ID**（落地记录见 **§6.23**，**未发版**：`1.17.0+ui` 已出过产物，本批落在它之后）。review 抓到的两条同族，症状都是**屏幕上读得懂、数据层面对不上**：① 消费方绑的是**名字**不是 ID，而回查一律取**首个**匹配（`sql_query/view.go:742-743` 的 `profileByName`、`:1448` 对象树、`:3111` 的 `syncProfiles` 用 `reals[i]=p.Name` 按下标解析）⇒ 两条同名资产时页签标题说的那台与 SQL 实际发去的那台可以不是同一条，这在多院区的现场是"改到别人的库"级别；② 资产 ID 是 `prof_<UnixNano>`，而本机实测**连续三次 `time.Now().UnixNano()` 返回同一个数**（观察值 `prof_1790480597830632900`，Windows 时钟粒度粗于一次点「新建」的耗时）⇒ 两条同 ID 时保存回写与删除那两个"按 ID 找首个匹配"落到同一条身上，**改一条落到另一条、删一条连着删两条**；仓库里同族修过一次（`sql_query/view.go:2591` 的 `pageIDSeq atomic.Uint64` ⇒ `page_<nano>_<seq>`），这一批是它的**第二、第三处**，照先例办而不是另发明一套。**第三条是落地时被自家守卫逼出来的**：`store.Load()` 不跑 `Validate`，手改过或旧版本写的 `app_config.enc` 里可以躺着空 ID，两条空 ID 之间按 ID 定位分不开（删除那一路早有拒绝，保存那一路没有）。**口径只有一条是要判断的：分组取"消费方取表形状"的并集**——数据库四型算一组（SQL 查询按 `ProfilesByTypes(DatabaseProfileTypes...)` 共用一张表），SSH 一组、API 一组（各自 `ProfilesByType` 单型），跨组允许同名；这是最严那一档，比两个跟踪页的要求更严，代价挂在 §10.3 第 ⑤ 条待拍。另有一条**可核对性**是顺带得到的：设置页「数据库」那一行列出的正是同一组（`filtered()` 同判据），所以报出来的「已有同名资产」用户一定能在同一个列表里找到那一条。**生产代码设置页六处 + API 页一处**：新函数 `sameProfileNameGroup`（`settings/view.go:1544-1557`，注释里逐条列了那张依据表）、`profileNameConflict:1559-1573`、`freeProfileName:1575-1583`（连点「新建」得到「新建数据库连接 2」而不是两条同名）、`saveSelected:1632-1638` 的拒绝分支（**不改内存也不落盘**，`persist` 写的是整张列表，放过一次等于把歧义存进文件）、`profileIDSeq`+`newProfileID:1511-1519` 与两个调用点、`initStore:1178-1185` 给空 ID 补一次性 ID（**只写内存**，下一次真保存才进文件，口径同 §6.22「不静默改写用户文件」）、`api_client/view.go:281-290` 的 `apiTabIDSeq` ⇒ `api_<nano>_<seq>`。**写这一节的记录时对回渲染层，又抓出自家新代码的一条不一致**：`layoutStatus:887-892` 是按状态串里的**关键字**挑墨色的，我最初那句拒绝一个字都没命中 ⇒ **一条拒绝画成中性蓝、而同函数里上面两行的表单校验失败画成红**；改法是复用既有「保存失败: 」前缀，**不新增机制**（不给 `setStatus` 开"这是错误"的形参、也不扩关键字表）。**闸门净增 12 条**（三个新文件：`profile_name_conflict_test.go` 7、`profile_identity_test.go` 3、`api_client/tab_identity_test.go` 2）：`settings` 71→**81**、`api_client` 12→**14**、全仓 top-level（PASS+SKIP）863→**875**（868 PASS＋7 SKIP）、嵌套子用例 137、FAIL 0、15 个包 ok。落盘判定走**真 `app_config.enc`**、而且是两道（`readEncFile` 比原字节 + `diskProfiles` 解密回读比内容），所以"拒绝一切"与"悄悄落盘"两种写反的实现都过不去；分组那条闸门对 `config.AllProfileTypes` 加两个未知类型做**全对偶穷举**，期望值**从 `config.DatabaseProfileTypes` 现算**而不是抄一张硬编码表，另配一条**反面闸门**（SSH 与 API 允许同名）钉住"不是全局唯一"。**变异 10 处逐条真跑：全部红、全部能编译、无一处 PATTERN-MISS**，其中三条要单独记：**M4（摘掉自重排除 `q.ID == p.ID`）把"保存"变成了拒绝一切保存，而唯一发现这件事的是那条正对照**（`TestSaveStillAcceptsEditingUnrelatedField`：只改端口必须落盘）；**M2 与 M3 一宽一严各红 2 条**，只做"拒绝重名"的闸门会同时放过这两种坏法，是并集判据的穷举把它们分开的；**M8（只去掉「保存失败: 」前缀、内容一字不改）红 1 条**，那是上一条颜色耦合在整仓里唯一的护栏，但要说清它钉的是**串**不是**色**，屏幕上几号字色仍归 §10.3。**一条取证教训**：改完文案再跑 `sha256sum -c` 报了 FAILED，第一反应是"文件被写坏了"、从备份整份覆盖回去——**那次报警其实是我自己刚做的那次合法编辑**（哈希基线取在编辑之前），覆盖等于把改动抹了只能重做；与 §6.20.10「变异必须落在真会走到的位置」同族，**哈希与计数类告警也要先归因**，基线取在哪个时刻没记清就别拿它当证据（另一条同族的已在 §6.23.5：变异驱动第一版在应用 M1 之后崩了没还原，第二版才把还原放进 `try/finally`）。**ID 换格式对消费方是惰性的**：本轮实 grep 全仓，`"prof_` 与 `"api_` 只有两个**生产者**、零个 `HasPrefix`/`TrimPrefix`/按 `_` 切分的读取点，测试里那些 `prof_keep`/`prof_a` 是夹具字面量而不是形状断言。**§8.3 本轮重测**：`gofmt -l internal cmd` 无输出，`go vet` windows/amd64 与 windows/386 各 exit 0，`cmd/themecheck` **116 项全 PASS／0 FAIL、22 张图**；**本批净增 0 项像素断言／0 张图**——一个控件都没加，屏幕上多的只有被拒绝时那一句，而设置页那族在离屏夹具里根本不带已保存资产、那句话排不到屏上。**版本号不动**（`internal/version/version.go` 停在已出过产物的 `1.17.0+ui`，下一档交付才是 `1.18.0+ui`，改号与第九节回填同笔；**本轮没跑 `build.sh`、没动产物**）。**本批一次真库都没连过**，而且与第二批不同：**实机六项全部不碰库**（见 §10.3 同日那条），问的都是屏幕上那句话与那一条行。**基线同源、本批未动**：`db_ops_studio` 里 `sameProfileNameGroup`／`profileNameConflict`／`freeProfileName`／`newProfileID`／`apiTabIDSeq` 五个词零命中（本轮实 grep，0 个文件），而它的 `settings/view.go:1045`、`:1186` 与 `api_client/view.go:254` **至今仍是只带时间戳的 ID** ⇒ 缺陷同源、基线未修，回补要连两个文件一起搬，**回补需另行授权** |
| 09-27 | **【副本】** 按 #137 全项目 review 落地 **`executor.go` 的 `QueryTab` 死代码撤除**（#163，落地记录见 **§6.24**，**未发版**：落在 `1.17.0+ui` 之后）。删六个符号（`QueryTab` 类型＋`NewQueryTab`／`Open`／`Execute`／`Cancel`／`Close`）＋ `View.tab` 死字段＋随之无用的 `context`／`sync` 两个 import，`executor.go` 301→218 行；删除前全仓 `QueryTab` 13 行命中里 9 行就是本体、`view.go` 那 4 行是 1 行死字段加 3 行 `components.Chip` **同名字段**（巧合，不受影响）。**这一笔的主要产出是证伪了派给它的口径**：「`readSQLResult` 在 `QueryTab` 死后只剩 `executor_test.go` 四处测试在用」实测是两条假——它有**两个生产调用者**（`exec_procedure.go:828/:846`），而 `executor_test.go` 从不引用 `QueryTab` ⇒ #105 那条"不留只为测试活着的生产函数"的先例**前提不成立**，函数与那四个测试**原样保留**、没有做迁移。**证据形状与前面几批不同**：死代码没有可打的变异，可核对的只有编译与 grep 归零（`go build ./...`、windows/amd64 与 windows/386 的 `go vet` 各退出 0、`gofmt -l internal/` 空）**加上计数逐字不动**（`sql_query` 291 PASS／6 SKIP／0 FAIL、全仓 868 PASS＋7 SKIP／0 FAIL／137 嵌套／15 个 `ok` 包、`cmd/themecheck` 116 项 PASS／0 FAIL）——**计数掉了才说明删错的东西有测试在用**。§10.2 ④ 那笔欠账从此只剩 `internal/db/history.go` 那一半（三条前提本轮逐条复跑：`git grep -l 'internal/db'` 零文件、`modernc.org/sqlite` 只有它导入、`go list -deps ./cmd/studio` 里两者各 0 命中 ⇒ **仍无体积红利**，继续只订正文档不删）。基线侧同源（`db_ops_studio` 的 `executor.go:23/:34` 与 `view.go:152` 本轮实 grep 仍在）**未回补**：冻结目录，且这一笔无行为差异、回补价值很低 |
| 09-28 | **【副本】** 按 §6.20.1 第 3 条的**贵那一半**落地**执行失败报出 SQL 行号／列号**（第三批①，落地记录见 **§6.20.11**，**未发版**：`1.17.0+ui` 已出过产物，本批落在它之后，下一档交付才是 `1.18.0+ui`）。§6.20.10 那一族欠的最后一格是**位置**：「第 2/3 条「BOOM」」在十句的脚本里读得出断在哪一句，却读不出那是编辑器第几行——行号栏就在左边，而**报错的行号比不报更坏**（用户照着那一格去找行，找错一次就不再信它）。结构成本就是取证那句话：切分器只交回裁剪后的文本，行号在数学上不可求。**七条口径**：① **行列按用户正看着的那一把尺数**——快照同时带 `Text`／`Base`／`Source`（编辑器全文才是标尺），选区执行时按全文数；这里压着一套**单位差**：gvcode 的 `Selection()`／`SetCaret()` 交回与接受的是 **rune 下标**而切分器逐**字节**，故有 `byteOffsetOfRune` 一处换算，并由一条闸门用"第 5 行里带一个中文「中」"那种文本钉住；② **只认 LF、孤立 CR 不算换行**，这条是**先证伪再写**的——vendored gvcode 的行模型（`buffer/line.go` 的 `lineBreak`）与本仓自己的行号栏（`view.go:5223`、`:5299` 的 `strings.Count(content, "\n") + 1`）**两处都只数 LF**，把 CR 也算一行就会让从记事本粘进来的脚本行行错位；CRLF 不受影响（每个里正好一个 LF，而列不吃那个回车）；③ **只记起点、不记终点**：`GO`／Oracle 的斜杠／MySQL 的 `DELIMITER` 会把**整行字节丢掉**，缓冲区不是原文的连续片段，按「起点＋长度」回推的终点会落进语句中间，画高亮框时要另外按连续区间记；④ **偏移一律相对调用方给的那段文本**（`lead` 把打头空白加回来）——生产路径今天送进来的已经裁过 ⇒ **这一项今天可证死**（M6b 只红一条闸门），留它是因为这颗入口有**契约**，而契约没有闸门时下一个调用方就会拿"只对裁过的文本成立"的性质去喂未裁的文本；⑤ **等于默认值的那一格不说**（第 1 行不报行、第 1 列不报列，两个都默认或换算不出来就整段不出现），与 §6.20.10「取不到编号就不画空的方括号」同一档：**不造看起来像读数的零**；⑥ **行列排在摘要之后**（第一版夹在「第 2/3 条」与引号中间，两个限定语挤成一串括号，改过），单条语句那一档仍**逐字节不变**；⑦ **取计划那一路本批不报行号**（整段拒绝、一次都没执行，"断在哪一格"这句话本身不成立）。**生产代码四处**：`script_exec.go`（新类型 `sqlScript:50-58` 与 `ruler`／`lineCol` 两枚方法、`lineColumnAt:74-89`、`byteOffsetOfRune`＋`leadingSpaceBytes:91-113`、`executionSQLScript:115-149`、`statementSpan:211-228`＋第四颗入口 `splitSQLStatementSpansForProfile:226`；状态机多一个 `stmtStart`，由 `put(n)` 闭包记下本条**第一个非空白字节**、`flush()` 加回 `lead` 再重置，而 `i` 从 for 子句提到外面正是为了让先写好的闭包读得到它；**三条旧入口签名不变**、改成从 spans 折文本，所以取计划那一路 `exec_plan.go:222` 一个字未改）、`view.go:867`＋`:903`＋`:1042`／`:1048`／`:1053-1074`（点击那一刻在 UI 线程拍快照、值快照留在闭包里带进协程、循环改用 spans、失败分支多填两样）、`exec_error.go:40-41`＋`:95-115`＋`:147-151`（载体两字段、`statementLocationText`、拼在摘要之后）、测试调用点九处改收 `sqlScript`（`runFailureScript` 在**函数内部**包装 ⇒ 它的七个调用方一行未改）。**闸门净增 7 条函数／20 个子用例**：本包 top-level 291→**298**（6 SKIP 不变）、嵌套 95→**115**、全仓 top-level（PASS+SKIP）875→**882**（875 PASS＋7 SKIP）、FAIL 0、15 个包 ok；分四层——**偏移量**（主闸门一条＋批分隔符三例＋契约一条，且**行列表是人手按原文数出来的、`assertSpanStarts` 是机器逐字节回切**，两种独立读法：只写行列表那一种时"起点整体偏一格"仍能过，因为两边用的是同一个错起点）、**换算**（八例钉只认 LF／CRLF 照常换行／列按 rune 数／两端越界夹取，另三例把 `Text`／`Base`／`Source` 与第一句行列四样一起断）、**说什么话**（`statementLocationText` 七行表含三种"整段不出现"，`…Shapes` 加四行而**原有八行期望一字未动**——它们用的都是单行脚本、按口径那一格根本不出现，这正是口径 6 的形状）、**真从循环里长出来**（`…CarriesStatementLine`：**输入走生产快照**而不是手搭的结构体，两档整篇／选区**序号与条数不同而行列同为 5:21**，一条闸门同时钉住口径 1 与"选区执行不改变定位"）；反面那条既有点击闸门的禁词表**加了「行第」「列）」「行）」三档**（「第 」本已盖住「第 N 行」，再加是因为换了措辞时前者会漏）。**变异 12 处逐条真跑、收尾时整批重跑一遍取红名单**（改前基线全绿、跑完 `finally` 还原并复核 `gofmt`／`vet`）：**其中两处第一次编译不过**——M4（列按字节数）让 `utf8` 成了未用 import，M6（起点不加 `lead`）撞上 `declared and not used`，按 §6.20.6 立、§6.20.9 沿用的「变异不编译不算证伪」改写成留符号的 M4b／M6b（`+ 0*utf8.RuneCountInString(text[:0])`、`stmtStart + 0*lead`）才拿到红，**这两次的第一回不算证伪、只算暴露了一个实现细节**。M2（换算不带 `Base`／`Source`）与 M6b **各只红一条闸门**：那是"一变异一闸门"的期望形状而不是弱点，反过来也说明**那两行代码各自只有一道护栏**；M3（孤立 CR 也算换行）同样只红换算那条，因为口径 2 只有那一处钉；M5（`flush` 不重置 `stmtStart`）红六条、M7（行列永远两个都说）红五条、M8（挪到摘要之前）红四条、M9（丢 `Source`）与 M10（起点用 rune 下标）各红同那两条。**三处如实记录，全是我的手错而不是代码的**：主闸门第四例期望数成"第 5 行"而实测是**第 6 行**（那块注释自己占了 4、5 两行）——生产代码对、期望表错，这正是"闸门确实敏感"的现成证据；CRLF 那格偏移先写成 12，而 12 落在那个 `E` 上（应为 11）；第三处不是错而是一条断言**没红**——`strings.Contains(text, "第 2/2 条「BOOM」")` 在把行列挪到摘要之后照样成立，说明它对限定语顺序不敏感，顺序那一档由两条精确字符串比较守着，这里不假称它钉住了什么。**三条覆盖面边界**：**① 点击链路仍然只有反面闸门**（§6.20.10 边界 1 原样成立、本批没解决：黑洞上的失败发生在拨号期，载体不由那条路产出，行列两格在真点击上是空的、两种写法那一行逐字节相同）⇒ 本批的行列是**白盒层**证的，屏幕那一行仍记在 §10.3 第 ① 项名下；**② `statementSpan` 没有终点**，画错误高亮框还缺一样东西，本批**不给**；**③ 只报语句起点、不报语句内部偏移**（MSSQL 的 `msg_index`、Oracle 的列位置一个都没读），"第 5 行第 21 列"说的是这一句从哪起笔、不是错在哪个字符，**不写成已具备的能力**。**另有一条要真机才答得了**（§10.3 同日第 ③ 项）：如果 gvcode 在粘贴时把 CRLF 归一成 LF，口径 2 只是无害；若留下孤立 CR，按它报出的行号会偏——**那时修法是把行号栏与换算器一起改，两处必须同改**。**§8.3 本轮实测**：`gofmt -l internal cmd` 无输出、`go build ./...` 通过、`go vet` windows/amd64 与 windows/386 各 exit 0 且零输出、`sql_query` 单跑 **`ok 89.082s`（298 PASS＋6 SKIP、嵌套 115、FAIL 0）**、全仓 **875 top-level PASS ＋ 7 SKIP ＝ 882、157 个嵌套、FAIL 0、15 个包 ok**（相对 §6.23 那次净增 7 条函数／20 个子用例，与本批新闸门数对上）、`cmd/themecheck` **116 项 PASS／0 FAIL／22 张图**（图张数按"本次运行新写入 temp 的 png 实数"数得）；**本批净增 0 项像素断言／0 张图**，因果与 §6.20.10 同一条：一个控件都没加，屏幕上多的只有状态栏那一行里的七八个字。**版本号不动**（`internal/version/version.go` 停在已出过产物的 `1.17.0+ui`，下一档交付才是 `1.18.0+ui`，改号与第九节回填同笔、按 §8.4 递增 MINOR；**本轮没跑 `build.sh`、没动产物**）。**本批一次真库都没连过**：全部闸门在进程内（记账型假驱动＋黑洞端口＋`input.Router` 跨帧点击），为口径 2 读过的是 **vendored gvcode 的行模型与本仓自己的行号栏**，不涉及任何驱动本体；实机六项见 §10.3 同日那条，除"那一行变长后被裁掉哪一头"外**全部要真连接**。**基线同源、本批未动**：`db_ops_studio` 里 `statementSpan`／`splitSQLStatementSpansForProfile`／`lineColumnAt`／`byteOffsetOfRune`／`executionSQLScript`／`leadingSpaceBytes` 六个词零命中（本轮实 grep，各 0 个文件）⇒ 那一侧的切分器**仍只交回字符串切片**，回补要把 §6.20.10 与本批**连成一个整体**一起搬（载体的 `line`／`column` 两格与本批的换算是同一件事的两半），**回补需另行授权** |
| 09-28 | **【副本】** 按 §6.20.1 第 12 条落地**对象树搜索限流：防抖＋在途取消**（第三批②，落地记录见 **§6.20.12**，**未发版**：`1.17.0+ui` 已出过产物，本批落在它之后，下一档交付才是 `1.18.0+ui`）。简报给的那一句是"没有防抖、没有取消"，取证回来**多了一条更坏的**：`query == v.schemaSearchLast` 这一格同时被当作**回投处的取代判据**，于是 **A→B→A** 这种最普通的改字动作会让**第一条已被取代的协程**重新通过——旧结果照样写进树，还把转圈提前清成"搜完了"（同一个"已被取代"的语义，页签侧 `page.Epoch` 用的是单调计数，那一侧没有这个洞）。**本批把它按 `page.Epoch` 的形状改成按序号对账**。**六条口径**：① 防抖与取消**同批**，缺一不成立（只做防抖，改写时旧协程仍在后台把整棵树拉完；只做取消，每个按键仍起一条协程）；② **不建第二套取消真值**，复用 `query_timeout.go` 的形状而不是它的 `tabRun`：子 ctx 一律 `WithCancel(lifecycleContext())`、**谁创建谁释放**（那句 `defer cancel()`，否则每搜一次净漏一个 children 节点）、回投只经 `enqueueLoadResult`；③ **取代按单调序号**；④ **防抖照抄仓内既有那一档**（`ssh_terminal` 的 `resizeDebounce` 150ms 与"dirty＋最新值覆盖＋窗口内丢弃"三条形状），**不引 `time.Timer`**、时钟可注入 ⇒ 闸门不睡墙钟；⑤ **匹配语义一字不改**（仍是客户端 `strings.Contains`，不加服务端名字搜索、不加范围选择器——四家方言的加载器签名都只有 `(ctx, db, node)`，加名字搜索等于各写一条新查询；简报算作"已有服务端搜索"的 `postgres.go:115` 那个 `LIKE` 是系统 schema 排除，取证已否）；⑥ **不破已写死的线程纪律**（读活树只在 UI 线程快照，取消检查落在递归**内部**）。**计划外新增的一格是 `schemaSearchPending`**，也是最值的一条取证：防抖窗口里既没有协程在跑、也没有结果在途，而排版那 100ms 轮询的唤醒条件读的全是 running 旗标 ⇒ **没人来问第二下，到点那一刻永远不会发生——这一格不立，防抖做出来的不是"少发"而是"永远不发"**；配套把窗口期 `schemaSearchLoading` 一并立起来（转圈说的是"用户在等这一轮"，不是"协程在跑"）。**另一处形状值得单独记**：判据里那次 bump 作废的是**上一轮**，协程领到的序号要到入口再推进一次才对得上，少推一格的症状与"取消把当前那一轮也作废了"逐字节相同。**落点十二处**（`view.go` 字段五格 `:302-314`、常量 `:1756-1759`、`schemaSearchNow:1761-1768`、`schemaSearchAdvance:1770-1805`、`schemaSearchBumpGeneration:1807-1818`、入口 `:1820-1882`、`collectSchemaSearchUpdates:1884-1922`、`applySchemaSearchUpdates:1924-1952`、唤醒 `:3331`、`loadSchema:1447-1456`、`schema_refresh.go:126-132`，加新文件 `schema_search_throttle_test.go` 343 行）。**取证第 3 条决定闸门长什么样**：这条路径原本**一条闸门都没有**（`maybeStartGlobalSchemaSearch` 的调用者只有排版那一处，把整段协程套件删掉现有套件仍全绿）⇒ 先建"数元数据加载调用条数"的注入点（`schemaSearchLoader`），再谈断言。**闸门净增 6 条函数／8 个子用例**，三条判据各一条：① 防抖（五例，含**连打五个按键只发一轮**）、② 一轮发几条（三例，含**正对照"不取消发 3 条"**与"取消拦得住递归进去那一层"）、③ 旧结果回不回投（含"旧轮也不许撤转圈"与"树换了转圈照撤"两条），另两条簿记（A→B→A 走满三代：序号 1/2/3 单调、首末不等、取消记录恰为 `[1 2]`＝当代那次没被调；清空作废在途）。**变异 7 处逐条真跑**：M1 删窗口⇒红 ①④⑤、M2 删作废时的 `cancel()`⇒红 ④⑤、M3 删回投代际守卫⇒**只红 ③**、M3b 回投判据**换回值相等**⇒**只红 ③**、M4 删 `fetch` 内 `ctx.Err()`⇒**只红 ② 的递归那一项**（最外层那句仍拦住三个 target 的循环，"取消后一条都不发"照旧绿——这就是"递归里才叫少发查询、循环外只是少收结果"的实证）、M5 把转圈清理挪到守卫之前⇒**只红 ③ 的转圈那条**、M6 清空不作废⇒**只红 ⑤**；跑完 `view.go` 逐字节还原并复核。**一条诚实修正**：M3b **第一版红了两处**，因为那条变异把搜索串硬编码成 `"order"`、撞上姊妹用例里的空 `schemaSearchLast`；换成不硬编码的写法才只剩 ③ 红 ⇒ 文档里那句"只该红 ③"是**换了写法才成立的，不是本来就成立**。**§8.3 本轮实测**：`gofmt -l internal cmd` 无输出、`go build ./...` 通过、`go vet ./internal/modules/sql_query/` 零告警、`go test ./... -count=1 -v` **15 个包全绿／FAIL 0**、top-level **PASS 881 ＋ SKIP 7 ＝ 888**（相对上一批 875＋7＝882 净增 6 条函数）、嵌套 **165**（157→165）、本包 `sql_query` top-level PASS 298→**304**（6 SKIP 不变）／嵌套 115→**123**／单跑 `ok 101.723s`、`cmd/themecheck` **116 项 PASS／0 FAIL／22 张图**（图张数按本次运行新写入 temp 的 png 实数）⇒**本批净增 0 项像素断言／0 张图**，因果与 §6.20.6～6.20.11 同一句：搜索框、树、转圈的样子一个都没改，改的只有"什么时候发查询、发几次、旧结果要不要"。**三条覆盖面边界**（全记进 §10.3 第 ⑮ 组）：入口那一句 `go func` 把三处接缝串起来了没有、`schemaSearchPending` 在真排版循环里到点发不发得出（窗口 150ms 与轮询 100ms 不同频，最晚多等一个 tick，**慢不慢是手感判据**）、每搜一次是否净漏一个 `WithCancel` 子节点（那句 `defer cancel()` 只有真起协程才执行）。**版本号不动**（`internal/version/version.go` 停在已出过产物的 `1.17.0+ui`，改号与第九节回填同笔）。**本批一次真库都没连过**：全部闸门在进程内（注入式加载器＋注入时钟），既不拨号也不读任何驱动本体。**基线同源、本批未动，且回补范围比上一批更大**：基线 `view.go:980-1045` 仍是"入口按值相等起协程、协程内直接遍历活树、回投两处按值相等"，本轮十个新符号在基线**逐词 grep 全部零命中**，连 #140 那笔"UI 线程快照"（`collectSchemaSearchTargets`）基线也没有 ⇒ 那一侧要修的是**值相等误接受＋无界拉取＋跨线程遍历活树**三件，必须连成一个整体搬，**回补需另行授权** |
| 09-28 | **【副本】** 落地 **MySQL 值转义洞：反斜杠与 `NO_BACKSLASH_ESCAPES`**（第三批③，方案与落地记录同在 **§6.20.13**，**未发版**：`1.17.0+ui` 已出过产物，本批落在它之后，下一档交付才是 `1.18.0+ui`）。**这一笔不是路线上的能力项，是 #6 参数化查询取证时顺带抓到的真缺陷**：全副本只有一颗转义真值 `escapeSQLString`（`schema_actions.go:746-748`，只把单引号翻倍），这在 MSSQL／Oracle／PG 都对，**只有在 MySQL 默认 `sql_mode` 下是错的**——那里反斜杠转义下一字节。后果分三档而**只有第三档会报错**，这就是它藏得住的原因：`C:\new_york` 静默写成「C:＋换行＋ew_york」、`a\xb` 静默丢掉反斜杠读成 `axb`、`abc\` 让字面量不闭合**且送进页签那份多语句脚本的后半段整条落进字符串里**。医疗现场填进形参的反斜杠不罕见（Windows 路径、备注里的「1\2」、正则片段、转义过的 JSON）。**三条口径**：① **执行路径按自己那条会话的 `@@sql_mode` 分档**（`runProcedureMySQL` 发的是 SET／CALL／SELECT 三条**独立语句、不经切分器** ⇒ 在这里分档没有对手，正确性由构造保证，覆盖的正是弹窗上那颗真正写库的「执行」）；② **文本路径（预览／复制／送进页签）维持默认档**，因为本副本对 MySQL 字符串边界**只有一套假设**（`script_exec.go:342-352`／`:365-373` 在 MySQL 档把反斜杠当转义引导符），把它也改成分档会让「切开的位置」与「服务器读的位置」不一致，**症状从值不对升级成少执行／多执行一条**；③ ⇒ 特殊档服务器上的真实状态是「点执行对、预览按默认档」，两处不一致**如实记进 §10.3 第 ⑯ 组，不写成已支持该档位**。驱动本体佐证（不是凭记忆）：`go-sql-driver/mysql@v1.8.1/connection.go:270/281/290` 给绑定参数选转义法时读的也是服务端那一位 ⇒ 分档不是臆造的复杂度；但那条路只作用于 `interpolateParams`，而我们这几处是把值**拼进语句文本**，驱动一层都不参与 ⇒「驱动会替我转义」是不成立的指望。**明确不做三件事按字兑现**：不改绑定参数（那是 #6，且 MySQL 的 OUT／INOUT 只能落会话变量、`CALL sp(?, @out)` 本机一次没跑过）、不动 MSSQL／Oracle／PG 的转义（改强就是把对的改成错的）、不动切分器。**落点六处**：`schema_actions.go:750-762` 新增 `escapeMySQLLiteral`＋`mysqlNoBackslashFromMode`（与那颗唯一的 escaper 同屏）、`exec_procedure.go:125-129` 的 `execProcLiteral` 多收一格档位而**只在 MySQL 那一支读它**、`:814-822` 新增 `mysqlSessionNoBackslash`（在**执行它的那条** `*sql.Conn` 上读一次）、`:826-834` 读不到时写 `diagnostics` 后按默认档继续、文本路径**四**处传 `false`（`:231` 的 `validateExecProcParams`、`:306` 的 `mssqlScript`、`:360` 的 `oracleBody`、`:454` 的 `mysqlScript`；计划表只写了三个生成器，漏的那一处只为判「这一格能不能变成字面量」、档位对它无语义，但签名改了就必须给值）、`exec_procedure_live_test.go:409-416` 的 MySQL 探针值改成带反斜杠的那一串，让同一条用例同时钉引号档与反斜杠档（**本机无 MySQL 资产 ⇒ 照旧 Skip**）。**闸门 10 条新函数／65 个子用例 ＋ `TestExecProcLiteralByType` 的表从 8 行加到 12 行**，新文件 `mysql_literal_test.go` 581 行；形状按「读法必须独立于写法」分四族（[[gate-evidence-attribution]] 第 14 型）：**反算读法** `readMySQLLiteral`（序列表抄驱动 `utils.go:646-686`，驱动不发的控制符那一档与「其余序列丢反斜杠」按手册补）跑两档 × 12 值 = 26 格，断「读回来等于填进去」；**服务端读法钉表** 12 格手写反例（`abc\` 判**不闭合**、`a\Zb` 读成 `a\x1ab`、`a\%` **保留**反斜杠）；**旧写法当正对照**把缺陷范围写成可核对谓词 `oldEscaperSurvives`（「每个反斜杠后面都跟 `%` 或 `_`」）并配「该读回的必须读回」⇒ 正对照不恒绿；**生产切分器当第二读法**用真 `splitSQLStatementsDialect` 读自己拼的脚本，默认档那段实测**正好 3 条**、同一 body 换特殊档实测**从 3 条塌成 1 条** ⇒ 口径 2 不是推理而是量出来的；**调用点走脚本化 driver**（`Prepare`／`Begin` 故意报错 ⇒ 递进去的只能是那一条连接，先例 `exec_plan_test.go`、`script_exec_test.go`）断三条：`@@sql_mode` 是**第一条**、`countModeReads` 恰为 1（不在每个参数上读一遍）、两种档下 `SET` 的字面量分别逐字节等于翻倍版与原样；另两条是探测失败仍按默认档发出且 `CALL` 照发，以及**计划外补的回归位** `TestRunProcedureMySQLStillReadsOutParams`（本批在出参回读之前插了一次查询，得钉住「回读仍恰好一条、列形仍是 `[参数 值]`」，否则「补洞顺带弄丢原能力」没人报警）。**变异 7 处逐条真跑**（补了 9 个模式串之后**整轮重跑**，三条源文件由脚本 `finally` 还原并复核）：M1 删掉反斜杠那步替换⇒红 **7 条**；M2 档位判据取反⇒红 **2 条**；M3 执行路径不读会话、硬编码默认档⇒**只红**会话那一条；M4「读不到按默认档」改成「读不到就返回错误」⇒**只红**降级那一条；M5 文本路径跟着分档⇒红 **2 条**（正是「预览不跟着会话走」那一档，口径 2 有名字可对）；M6 反算器把 `\%` `\_` 读成丢掉反斜杠⇒红 **2 条**（钉表那格＋正对照的 LIKE 那格；**这一档只有测试在守**——驱动本体从不发 `\%`，服务端怎么读只有手册说 ⇒ 照旧是 §10.3 ⑯ 第①项，不当已闭合）；M7 把 MySQL 的修法外溢到所有方言⇒**只红** `TestExecProcLiteralByType` 的 MSSQL／Oracle 两格。**两处诚实修正**：① M2 **第一版与 M3 红的是同一批子用例**，「判据写反」和「根本不读会话」分不开 ⇒ 补了 `TestMysqlNoBackslashFromModeReadsTheModeString`（9 个模式串，含空串、大小写混排、少了 `_ESCAPES` 的近似名）才把「判据本身」与「档位从哪儿读」分账，记的是重跑结果不是第一版；② 钉表第一版判据字段写成 `wantOK bool` 而 12 格里省略了 11 格 ⇒ 零值 `false` 让 11 条子用例一起红，**那是我把默认值当成了断言**，换成 `unterminated bool`（省略即「正常闭合」）才对上这张表的真实形状。另有一条**别读错的绿**：M7 之下 `TestPostgresSourceSQLByKind` 仍绿，但 PG 走 `postgres.go` 那三处 `escapeSQLString`、根本不经过这颗 escaper ⇒ 它绿**不回答** `standard_conforming_strings = off`，未闭合 ④ 依旧未闭合。**§8.3 本轮实测**：`gofmt -l internal cmd` 无输出、`go build ./...` 通过、`go vet` 在 windows/amd64 与 windows/386 各 exit 0 且零输出、`go test ./... -count=1 -v` **15 个包全绿／FAIL 0**（另 6 包无测试文件）、top-level **PASS 891 ＋ SKIP 7 ＝ 898**（上一批 881＋7＝888，净增 10 条＝本批新写的 10 条；**与静态计数互相核对**：`grep -c "^func Test" --include=*_test.go internal cmd` 同为 898，两个跨包同名用例各计一次）、嵌套 **210**（165→210，＋45）另有本批新引入的**二级**子用例 **24** 条（两档 × 12 值挂在模式那一格下面）⇒ 含二级 234、本包 `sql_query` 单跑 top-level PASS 304→**314**（SKIP 仍 6，合计 320，与该包静态计数一致）／嵌套 123→**192**／`ok 61.554s`、`cmd/themecheck` **116 项 PASS／0 FAIL／22 张图**（图张数按本轮 `find -newer` 实数而非沿用上一批）⇒**本批净增 0 项像素断言／0 张图**：弹窗布局、参数表、预览框一个字未动。**版本号不动**（仍 `1.17.0+ui`，改号与第九节回填同笔；**本轮没跑 `build.sh`、没动产物**）。**本批一次真库都没连过**：全部闸门在进程内（反算读法＋生产切分器＋脚本化 driver），读的驱动文件是**本体源码**而不是连接；实机四项见 §10.3 第 ⑯ 组同日那条，**四条全要真连接**（默认档服务器究竟读回什么、`@@sql_mode` 真机那句的形状与大小写、特殊档从无真实样本、切分器在该档下会不会错切／把行列号报错位——**最后一条预期是坏的**，本批按「记欠账」没动切分器）。**基线同源而本批回补面为零**（与前几批不同）：基线 `db_ops_studio` 里**没有 `exec_procedure.go`**（存储过程弹窗整族是副本独有），其 `escapeSQLString` 只有两处调用者（`schema_actions.go:606` 的 MSSQL 重命名、`view.go:3557` 的 `OBJECT_DEFINITION`），**都是本就该只翻引号的那两家** ⇒ 缺陷只存在于副本的 MySQL 那一支，**没有要搬的东西**；本轮三颗新符号在基线逐词 grep 全部零命中 |
| 09-28 | **【副本】** 落地 **参数化查询**（第三批④＝§6.20 表第 6 行＝路线 #6，方案与落地记录同在 **§6.20.14**，*未发版**：`1.17.0+ui` 已出过产物，本批落在它之后，下一档交付才是 `1.18.0+ui`）。**第三批到这里全部落地**（行列号 §6.20.11、搜索限流 §6.20.12、值转义洞 §6.20.13、本项）。起点是取证而不是设计：全副本**只有一颗派发点**把语句交给驱动（`view.go:1199` → `script_exec.go:824` 的 `QueryContext`／`ExecContext` 两处调用），而 `sessionExecer`（`session.go:113-116`）本来就是 stdlib 形状、**签名里一直留着 `args ...interface{}` 那一格**，本包那颗执行函数却从不填 ⇒ 参数绑定这条路**不是没有，是从来没接上**。用户今天唯一的绕法是手填 `SET @x = ...` 或把值抄进文本，而抄进文本那条路刚刚在 §6.20.13 证明过：值的文本化在 MySQL 上有三档后果。**四家的记号互不通用、且都不是我们说了算**，这一批的方言表是逐条读驱动本体抄回来的（`query_params.go:19-45`，版本即 `go.mod` 那一颗）：MySQL `?`（带值时 `QueryContext` 返回 ErrSkip 改走 prepare，参数个数由服务器在 prepare 时报回，个数不符是「argument count mismatch」）；PG `$n` **按下标绑值、lib/pq 从不读 `nv.Name`**（`conn_go18.go:18-22`）⇒ 名字在这里没有意义，重复的 `$1` 是**同一格**、不同编号必须**按编号升序**下发（`SELECT $2, $1` 就是这一条的存在理由）；Oracle `:name` 的 `NumInput` 恒 -1（stdlib 的个数检查对它根本不触发）、驱动按 `:(\w+)` **重扫原文**再逐字节比对名字，未绑定直接 ORA-01008，且**不折大小写**；MSSQL `@name` 而 **`?` 在这里不是占位符**，另有 T-SQL 局部变量与它同形这一反向风险。**六条口径**：① **语句文本逐字节照原样发出去、值单独走一条通道**（把值拼回文本就是 §6.20.13 那个洞重挖一遍；DSN 结构体里 `InterpolateParams` 从不设，全仓 grep 只命中那一条注释 ⇒ 驱动也不会替我们在客户端拼串）；② **只在真认出格子时才问**，脚本没有占位符就一条都不多弹（认出格子却放行才是坏）；③ **弹窗排在派发之前**（`beginTabRun` 之后弹＝用户按了「停止」也拦不住一张没人认领的模态）；④ **逐条语句各带一份值、不摊平**（多语句脚本里第 2 条的 `?` 不能填进第 1 条）；⑤ **值档只有四档**（文本／数值／日期时间／NULL，默认档必须"所见即所绑"；再细分就要在弹窗里问精度时区编码，而那些文本档全覆盖得住），空文本按**空串**而不是 NULL，且数值档拦下 `ParseFloat` 放行的 NaN／±Inf；⑥ **值只活在本页签的内存里**（`QueryPage.ParamValues`）**一次都不落盘**——§6.17 那条路上 `settings.json` 是明文，而这里填的是病历号、住院号与日期区间。**明确不做四件事**：不回填编辑器（用户看到的脚本仍是他写的那一份）、不缓存预处理语句（页签会话那条连接上有事务与临时表，语句句柄生命周期是另一件事）、不做 Oracle 的 OUT／INOUT（那是过程弹窗的地盘）、不做跨页签的全局参数表。**落点二十二处、两个新文件**（`query_params.go` 761 行认格子与备参数、`query_params_view.go` 399 行弹窗）＋ `view.go` 九处（页签两字段、弹窗九格状态、三颗动作按钮接线、点击时分叉、`queryRunRequest` 多两格、`stmtCount()`／`plannedRun()`、派发处传 `req.args`）＋ `exec_plan.go` 三处（`planRequest.RunArgs`、`argFor`、`startPlanRun` 改调 `req.plannedRun()`）＋ **`script_exec.go:815-843` 这一处计划表整个漏了**（那颗唯一的派发点：签名多一个 `args []interface{}`、两处调用各传下去，上面还留了一句"语句文本一个字都不许改"的注释钉住口径 1）。**闸门三层 37 条函数／81 个一级子用例、二级净增 0**（761／450／548 行，`t.Run` 站点 6／1／3）：第一层纯函数（遮罩、四家认法、按 Key 去重、四种值档、行号换算成全脚本行号）、第二层**判据一律取自记账驱动本体**（`sessRecorder` 加 `args` 一格，测试不另抄一份"我以为 stdlib 会怎么传"的表）、第三层真点击链路（`input.Router` 跨帧、值走**编辑器本体**而不是上一帧的 model）。**判据用 `page.Epoch` 而不是数端口**是实测定下来的：夹具起手那两帧（认资产、目标库下拉刷候选）自己就拨一次号，那个数与点没点无关 ⇒ 换三样能归因的读数（`Epoch` 只 `beginTabRun` 会 +1、`Running`、`sess`）。隐私那条断言配了**两道自证**（先断偏好**确实**落了盘、再在同一棵树里放一个含值的对照文件且这把尺必须读得到），否则"哪都没有"是恒绿的。**变异 19 颗逐条真跑两轮**（第一轮基线 35 道、第二轮 37 道；五份源文件 `finally` 还原并逐处复核"原文在位 1 次、变异体 0 次"）：**三格要写清楚**。M9（取计划不带值）第一轮**无人报警**，根因是闸门在自己家里写了一行 `req.RunArgs = args`——把生产接线在测试里重抄一遍 ⇒ 修法不是加断言而是**把接线抽成一颗生产函数**（`plannedRun`）让两边调同一颗；M11（「执行」那处分叉改成每次都问）第一轮也无人报警，因为第三层每道闸门喂的都是**带占位符**的脚本，"不带参数那条老路被改道"结构上没人量，而包外那条会红的（`exec_plan_test.go:586`）**不在电池的名单里 ⇒ 电池的名单本身也是待证伪的回忆**，补的两道各断 `Epoch == 1` 与状态串（否则条件反过来仍绿）、并按两处同形分叉拆成 M11／M11b；M18 **一颗都不红而按口径就不该红**，记的是**防御线**（今天没有任何来源能让 model 与下拉不一致），下一批别把它当漏覆盖去补一道恒绿闸门。**§8.3 本轮实测而非沿用**：`gofmt -l internal cmd` 无输出、`go build ./...` exit 0、`go vet` windows/amd64 与 windows/386 各 exit 0 且零输出（都不加管道单独取退出码）、`go test ./... -count=1 -v` **15 个包 ok／FAIL 0／另 6 包无测试文件**、top-level **PASS 928 ＋ SKIP 7 ＝ 935**（上一批 898，净增 37 ＝ 本批 37 道；三层名单**三个独立读法逐字节相同**）、嵌套 **315**（一级 **291**＝既有 210 与上一批那句逐字对上 ＋ 本批 81；二级 **24** 全是上一批、本批净增 0）、本包 `sql_query` **PASS 351 ＋ SKIP 6 ＝ 357**／一级 249／`ok 75.292s`、`cmd/themecheck` **116 项 PASS／0 FAIL／22 张图**（图张数按本轮 `find -maxdepth 1 -name '*.png' -mmin -3` 实数）⇒ **本批净增 0 项像素断言／0 张图**，理由比前几批更硬：这次**确实加了新控件**（一列表格行、值档下拉、三颗动作按钮），但它们全在 SQL 查询页工具栏之下，而 `len(v.pages)==0` 时整条工具栏不排版。**版本号不动**（仍 `1.17.0+ui`）、**本批不 commit**（代码留在工作树）、**没跑 `build.sh`、没动产物**。**本批一次真库都没连过**：实机五项见 §10.3 第 ⑰ 组同日那条，其中四项要真连接且**第 ① 项能直接推翻本批自己的一条口径**（Oracle 驱动重扫原文 vs 我们的遮罩，字面量里的 `:now` ⇒ ORA-01008）；本轮 `sql_query` 那 6 条 SKIP 恰好就是四家的 6 颗 `TestLive*` 探针。**基线同源而这一族结构上搬不过去**（不是"还没搬"）：基线 `sql_query` 没有 `exec_plan.go`，`view.go:652` 的 `executeQuery` 是"每次执行 `sql.Open` 一条连接、只留最后一条语句的**单个** `ResultSet`"，而本批的口径 4 要求逐条语句各带一份值；`components.TextField` 在基线也不存在 ⇒ 纯函数那一半（识别与备参数）是方言知识、基线长出带参执行可以直接取，接线与弹窗那一半要等 §6.20 第 1／2／4 项先在基线落地。副本新增的十一颗符号在基线逐词 grep 全部零命中，**回补需另行授权** |
| 09-28 | **【副本】** 落地 **#7 导出的流式写出**（§6.20 表第 7 行＝路线 #7 的**编码那一半**，方案与落地记录同在 **§6.20.15**，**未发版**）。口径沿用 09-26 拍定的 ③「不让位」：仍「导出＝屏幕内容」，流式只改"怎么写"。取证三件：XLSX 旧实现两条代价都在内存里（工作表模型整份驻留 ＋ 每个字符串进**共享字符串表** `t="s"`）、**XLSX 此前一条内容断言都没有**（`view_test.go:26` 只往文件里写了个假字符串 `ok`）、而 CSV 本来就是流式（`view.go:3229`，注释里那条「Flush 不能 defer」是先例）。落地：`exportResultXLSX:3188` 改 excelize 的 `NewStreamWriter` ＋ `SetRow` ＋ **显式 `Flush`** ＋ `SaveAs`；`exportResultXLS:3266` 改 `os.OpenFile(0600)`（权限沿用旧实现——`os.Create` 会松成 0666&umask，而这份文件里是数据库内容）＋ 64KB `bufio` ＋ 逐行写 ＋ **检查过的 `Flush`**；新增 `writeResultXLSHTML(w, page):3292` 作为闸门注入点。**等价性查的是 excelize v2.8.1 源码**：两条路同一档 `TotalCellChars=32767` 截断、都不把数字样文本强转成数字，只差 `t="inlineStr"`（内联）与 `t="s"`（共享表）——而 `bufferedWriter` 超 16MB 会落 `os.TempDir()` 临时文件（`stream.go:703-760`）⇒ 用磁盘换内存。**4 条新闸门**（`export_stream_test.go`：记录型 writer 数写次数／5000 行下单次写 ≤4096 字节／读回 xlsx 逐格比＋拆 zip 看存储形式／行号对齐），**5 颗变异全部各归其位**（删 `sw.Flush()` 红两条、症状是 `XML syntax error … unexpected EOF`；整段退回共享字符串**只红存储形式那一条**而内容断言全绿；攒完一次写只红写次数；删 `w.Flush()` 落盘是空串；行号 `r+2` 改 `r+1` 报 `row 1 has already been written`）。**A/B 内存实测**（探针跑完即删）：XLSX 5 万×8（夹具自身 28.8MB）可归因峰值 **376→71MB**、累计 709.5→219.9MB；XLS 20 万×8（夹具自身 111.5MB）**319→73MB**、累计 524.8→73.3MB。§8.3 实跑（Go 1.20.14）：15 包 0 FAIL、top-level **932＋7＝939**（净增 4）、嵌套 315 不变、themecheck **116/0/22 图**。**未做**：保存框（仍写死 `~/Downloads`）、进度／取消、`applyResult` 双写那一刀（仍未授权）。**版本号未动**（仍 `1.18.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 一期第一切片：MSSQL 表下的列／索引／约束**（落地记录见 **§6.21.11**，**未发版**）。按 09-26 拍板的「一家一家长、先 MSSQL+PG」：新增 `schema_table_children.go`（三个目录查询＋分类文件夹构造＋方言判据＋三段式限定名），`SchemaKind` 加三档、`SchemaNode` 加 `Table` 字段（表下节点要 (库, Schema, 表) 三元组才定位得到）。**六条口径**：分类文件夹沿用既有展开通路（不另写交互）／**搜索不下钻**——`schemaNodeTypeLoadable` 与 `schemaSearchLoadable` 从此是**两份名单**（合并会让每搜一次都给所有未加载的表发列查询）／三类叶子的行 path 带节点种类前缀（列与索引同名是常态，而 loading／treeClicks／行高表全按 path 做键）／`ObjectID` 按作用域填（表与约束＝`object_id`，列＝`column_id`、索引＝`index_id`，详情里写明作用域）／列类型复用既有 `mssqlColumnType`（不造第二份，否则树上的提示与 DDL 导出会各说各话）／取不到 object_id 返回 0 且不阻断展开。另加右键「查看详情」（只读弹窗印**完整限定名**）与重命名弹窗的限定名行（兑现拍定 ⑥）。**13 条新闸门**（纯函数 8／脚本化驱动 4（**记录 SQL 与绑定值**）／跨帧点击 1）、**变异 8 颗全红且各归其位**。**两条取证留档**：①「展开判据」那条变异**只红纯函数闸门**——跨帧闸门里那三个分类来自 `replaceSchemaNodeRows` 的**补丁路径**（按刚展开的节点直接铺它的直接子节点），与「从根重建」是两条路，下一家（PG）落地时别把这两条闸门合并；② 电池脚本第一版把「编译失败／红点解析为空」当成了红，改成 `spawnSync` 全量取输出＋单独识别 `build failed` 之后才有可信的红点清单。§8.3 实跑（Go 1.20.14）：15 包 0 FAIL、top-level **946＋7＝953**（净增 14）、嵌套 315 不变、`sql_query` `ok 126.350s`、themecheck **116/0/22 图**。**未做**：PG／MySQL／Oracle 的表下子层、七态里的错误分类（本批按 §6.21.10 的建议只做四档）。**版本号未动**（仍 `1.18.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 一期第二切片：PostgreSQL 表下的列／索引／约束**（落地记录见 **§6.21.12**，**未发版**）。第二家与第一家同形（同一套分类文件夹与 `startLoadNode` 通路），差别只在目录查询与两条口径：类型串交给**服务端 `format_type()`** 打（不客户端重写第二份）／**PG 的索引不标「聚集」**（PG 不按存储聚簇，`CLUSTER` 只是一次性重排）；键列走 `unnest(i.indkey) WITH ORDINALITY`（按序、跳过表达式列），约束走 `pg_constraint`＋`pg_get_constraintdef`（六类 contype 翻人话），身份键＝`pg_class.oid`／`attnum`／索引关系 oid／`con.oid`。另加一条纪律：**定位三元组缺 Schema 时不发查询直接报错**（PG 目录按当前库＋Schema＋名字定位，少一段不报错、只读错同名表）。**新增第 14 条闸门族：源码扫描的接线闸门**（`loadNodeChildrenData` 先拨号再分发、离线点不着那四行，删掉一个 case 的症状只有真机能看出来；先例 `primary_ink_gate_test.go`，边界写在注释里）；跨帧闸门由一条拆成两条（支持的两家／负对照一家）。**7 条新闸门、6 颗 PG 变异全红**（含一颗专打接线闸门）。**两条夹具取证留档**：① 跨帧闸门的行 Y **不能用行高累加算**——展开/收起会动列表滚动状态、公式与屏幕会漂（第一版症状：点「PG 表」选中了 MS 表），改用仓库既有的**扫描定位**且扫描 x 取 4（在所有深度的箭头区之外）；② `scanRowY` 必须先走一帧，否则读到的是播种前的行表快照；三条家混一个夹具还会撞视口，故拆成两条测试。§8.3 实跑（Go 1.20.14）：15 包 0 FAIL、top-level **953＋7＝960**（净增 7）、嵌套 315 不变、`sql_query` `ok 131.496s`、themecheck **116/0/22 图**。**未做**：MySQL／Oracle 的表下子层、七态里的错误分类。**版本号未动**（仍 `1.18.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 一期第三切片：MySQL 表下的列／索引／约束**（落地记录见 **§6.21.13**，**未发版**）。第三家有三处结构差别：① **没有 Schema 层**（库就是 schema）⇒ 目录查询一律 `information_schema.*` ＋ `TABLE_SCHEMA = ? AND TABLE_NAME = ?` 两个参数（不把库名插进目录前缀、也就不需要反引号转义）；② **给不出数值对象 ID** ⇒ 表／索引／约束的 `ObjectID` 一律 0（详情弹窗在 0 时整行不画），列仍有 `ORDINAL_POSITION`；**展开表因此零查询**（前两家各要探一次 oid／object_id，闸门里专门钉了"展开时零查询"）；③ `STATISTICS` 是**一行一列**，索引在 Go 里按名字聚合（主键认"名字恒为 `PRIMARY`"这个既有约定）。**一条 5.7／8.0 兼容红线**：约束查询**不碰 `CHECK_CONSTRAINTS`**（8.0 才有的表，5.7 上直接报「表不存在」）——这条进了闸门文本，"SQL 里出现 `CHECK_CONSTRAINTS` 就是红的"。**6 条新闸门**（纯函数 2／驱动 3／接线 1，接线闸门扩到 MySQL 四对）、**6 颗 MySQL 变异全红**（Q2 打兼容红线、Q6 打接线闸门，各自命中）；跨帧闸门的**负对照从 MySQL 换成 Oracle**（MySQL 已转正）。§8.3 实跑（Go 1.20.14）：15 包 0 FAIL、top-level **959＋7＝966**（净增 6）、嵌套 315 不变、`sql_query` `ok 123.770s`、themecheck **116/0/22 图**。**未做**：Oracle 的表下子层、七态里的错误分类。**版本号未动**（仍 `1.18.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 一期第四切片：Oracle 表下的列／索引／约束**（落地记录见 **§6.21.14**，**未发版**）⇒ **一期「三类子节点（四家）」这一条兑现（四家全齐）**。Oracle 那一份四件不同：① **OWNER 就是 Schema**（占位符 `:1/:2`，既有 Oracle 装载器同款）；② **只走 `ALL_*` 视图**（按权限过滤；`DBA_*` 要额外授权，低权限账号会直接报错）；③ **类型要在客户端拼**（长度与精度散在 `DATA_LENGTH`／`CHAR_LENGTH`／`DATA_PRECISION`／`DATA_SCALE` 四列里）——新纯函数 `oracleColumnType` **字符类取 `CHAR_LENGTH` 字符语义而不是字节**、`NUMBER` 分三档；④ **索引与约束都是两查一拼**（`ALL_IND_COLUMNS`／`ALL_CONS_COLUMNS` 按键位聚合），**外键的被引用表靠 `ALL_CONSTRAINTS` 自连接**（`R_CONSTRAINT_NAME` 指回同视图）——那一条 JOIN 是这一家最容易写丢的地方，闸门专门钉了它。`OBJECT_ID` 照填但按 §6.21.2 **只作展示/加速**（Oracle 的 object_id 重建即变，不做身份）。**7 条新闸门**（纯函数 2／驱动 3／接线 1，接线闸门扩到**四家十六对**）、**6 颗 Oracle 变异全红**（含 R6 接线闸门自证）；跨帧闸门的**负对照从"不支持的方言"换成"连接名查不到"**（四家都支持后没有不支持的方言可当对照，而"资产被删/改名 ⇒ 不画箭头"是同一个位置的另一条真判据）。§8.3 实跑（Go 1.20.14）：15 包 0 FAIL、top-level **966＋7＝973**（净增 7）、嵌套 315 不变、`sql_query` `ok 119.901s`、themecheck **116/0/22 图**。**一期还剩**：七态里的错误分类（属二期能力表那批）。**版本号未动**（仍 `1.18.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **#7 的保存框与逐行进度**（§6.20 表第 7 行最后两件＝§6.20.15 结尾点名"未闭合"的 ①②，方案与落地记录同在 **§6.20.16**，**未发版**：`1.19.0+ui` 已出过产物，下一档才是 `1.20.0+ui`）。**平台侧**走仓里既有的**辅助进程**先例（Gio 没有文件对话框，`GetSaveFileNameW` 是模态消息循环、在 UI 线程上等会冻住窗口）：`local_folder.go` 新增 `--dbops-save-picker` 模式与 `--dbops-save-dir`／`--dbops-save-name` 两格参数（`localSavePickerCommandArgs:14`／`localSavePickerRequest:29`／`IsLocalSavePickerProcess:105`／`ChooseLocalSaveFile:117`）、`local_folder_windows.go:65` 加 `getSaveFileNameW`（与 open 那条**共用 `OPENFILENAMEW`**，flags 取 `ofnOverwritePrompt\|ofnPathMustExist\|ofnExplorer`）、`cmd/studio/main.go:74` 加早退分支、非 Windows 给桩（桩走"起不来"那一支 ⇒ 非 Windows 上导出照旧可用）。**导出侧**：`View.ChooseSaveFile:377`（`NewView` 默认注入，测试改这一个字段即可）、三个原子量 `exportWritten/exportTotal/exportPicking` 与 `exportTarget`、`exportProgressText:3174`、`lastExportDir/setLastExportDir:3296`（目录**只活在进程内存**，不落设置文件）；`exportResult:3187` 改为**在协程里弹框**（模态框不能压 UI 线程）⇒ 三条写出函数各带一份 `progress` 回调 ⇒ 回执经 `exportResults` 回 UI 线程；`View.Layout:3729` 轮询原子量刷页脚。**三条口径**：取消 ⇒ **一个文件都不写**（不偷偷换地方写）／选择器起不来 ⇒ **退回老的 `~/Downloads`**（而非报错）／导出目录只在内存里记。**闸门 8 条**（`sql_query` 7 ＋ `ssh_terminal` 1：预填名与后缀往返、六格进度读数、三格式每行回调、保存框选中哪儿写哪儿＋目录被记住、取消零文件且旗标复位、起不来落兜底、页脚文本跟读数、**保存框命令行不能被 folder picker 认领**）。**变异 7 颗全红且各归其位**（M1 起不来当取消、M2 取消当没取消、M3 丢 set 后缀、M4 命令行不带预填名、M5 CSV 不回调、M6 页脚不改口、M7 页脚读数写死 0——每颗**只红它那一条、余 7 绿**）。§8.3 实跑（Go 1.20.14）：`gofmt -l` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **974＋7＝981**（净增 8＝新闸门函数数：`sql_query` 389→396、`ssh_terminal` 121→122）、嵌套 315 不变、`sql_query` `ok 84.714s`、themecheck **116/0/22 图**（保存框是操作系统的窗、页脚是既有状态栏 ⇒ 无像素面）。**未做**：写出阶段的"取消导出"、那两刀仍未授权的削峰。实机五项见 §10.3 第 ㉓ 组（**原生框本身进程内一条也验不到**）。**版本号未动**（仍 `1.19.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **#11 收尾：高亮关键字表的方言轴**（§6.20 表第 11 行最后一件＝补全／格式化之后剩下的「高亮」那一档，方案与落地记录同在 **§6.20.17**，**未发版**）。口径与 §6.20.4 同一条：**generic＝并集**（没选资产时宁可涂宽），**选了资产按本家取词**。取证落点是三件：`hlKeywords` 全副本只有一处读者（`sql_highlight.go:107` 的 `flushWord`）⇒ 难点不在词表而在**谁在什么时机算它**；per-View 的 token 缓存原先是 `if text != v.hlText`（`gvcode_styles.go:25-30`＋`sql_highlight.go:303-306` 各一份）**只按文本做键**⇒ 两个页签文本一字不差、引擎不同时切页会沿用上一家的词表（MSSQL 页上的 `LIMIT` 照旧是关键字色，正是本项要纠正的那件事）；两条执行路径（活的 gvcode 那条 `view.go:6291`、以及旧覆盖层那条）共读这份缓存 ⇒ 一起收到同一颗 helper 上。**落地**：`hlKeywords` 拆 `hlKeywordsBase:79`（四家都认）＋`hlKeywordsExtra:102`（`TOP`／`GO`＝MSSQL、`LIMIT`／`USE`＝MySQL、`USE`／`RETURNING` 等按各家手册）、`hlKeywordsGeneric` 由 `unionHLKeywords:115` **算出来**（单一出处）、`hlKeywordSetOf:130` 对**未知方言退回并集而不是空表**（空表会把整篇脚本涂成普通标识符）；新增 `View.hlDialect`（缓存键第二格）、`View.hlTokensFor:366`、`View.pageHighlightDialect:357`（走补全那颗**同一个** `sqlDialectOf`，候选与高亮不可能各说一家）；`OFFSET`／`MERGE` 这类"某家某版本才有"的词**刻意留在 base**（那是版本能力表的事）。**闸门 5 条**（新文件 `highlight_dialect_test.go`）：generic 与加轴前那张表的**字面快照**双向比、分家档**双向**断（只断"本家有"会把"全家都有"判绿）、逐引擎覆盖（开头先自证尺子能分辨）、分词器真按方言分（`TOP`／`LIMIT` 类别翻转＋`SELECT` 正对照）、**缓存键含方言**（两页同文本不同引擎、切页与切回都要对，走真 `gvcodeStyles`＋真配置缓存）。**变异 5 颗全红且各归其位**（都交回并集⇒红 4；MSSQL 档丢 `TOP`⇒红 4，含快照那条——并集是算出来的，extra 变它跟着变，属该有的连带；缓存键退回只按文本⇒**只红缓存那条**；generic 只交回 base⇒红 2；分词器拿到方言仍按并集⇒红 2）。**一条顺带发现记账不动手**：旧的覆盖层着色链路（`paintSyntaxHighlights` 一族＋`visLines`＋行号栏那串）**已无生产调用者**（全仓 grep 只命中定义与 `studio.exe`；`gutterBaselines` 仅两条测试在调），gvcode 迁移后行号与着色都归了 gvcode；删它是独立一笔，本批只留证据。§8.3 实跑（Go 1.20.14）：`gofmt -l` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **979＋7＝986**（净增 5＝新闸门函数数：`sql_query` 396→401）、嵌套 315 不变、`sql_query` `ok 73.427s`、themecheck **116/0/22 图**（改的是已有文字的颜色、不是新控件 ⇒ 无像素面）。实机三项见 §10.3 第 ㉔ 组。**版本号未动**（仍 `1.19.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **#9 PostgreSQL 过程弹窗（第四种 OUT 形态）**（§6.20 表第 9 行＝§6.12.3 单列的 V2 档，方案与落地记录同在 **§6.20.18**，**未发版**）。**范围先收口**：做的是**过程**（执行弹窗入口只对 `SchemaProcedure` 开），函数不进本档（函数的 OUT 走 `SELECT * FROM f(...)`，要另开菜单入口）。**三处不能照搬**：① **回读不走 `readProcedureBatch`**（那条"最后一个行集是我们补的 SELECT"的启发式对 PG 是错的：CALL 只产生一个行集、而它就是 OUT 表）⇒ `runProcedurePostgres` 按位置把返回行的列配回 OUT 形参（仍是"参数/值"两列）；② **OUT 位写 `NULL::类型`**（手册建议；绑定到 OUT 的实参不求值），用户填在 OUT 行上的值刻意忽略；③ **函数/过程的调用形态差别（CALL vs SELECT）不在本档**。**取证**：手册两版都查了——`CALL` 有 OUT 时返回一行；**过程能带 OUT 形参是 PG 14 才允许的**（14 release notes），11～13 上根本建不出；`pg_proc` 三个数组的 NULL 语义与 `proargtypes` **0 起下标**（差一是这家最容易写错的一格）。**落地**：新文件 `exec_procedure_postgres.go`（`readPostgresProcedureParameters`／`resolvePostgresRoutineOID`（**重载命中多行报错而不挑一个**）／`postgresParamDirection`／`postgresParamIsArgument`（`'t'` 不是实参）／`pgProcLiteral`（**布尔要带引号**，裸 `1` 在 PG 里是整数字面量）／`pgScript`／`pgBoundCall`／`runProcedurePostgres`／`narrowPostgresOutParams`）＋接线五处（`script()`／`execProcedureSupportedDialect`／`readProcedureParameters`／`runProcedureCall`／`execProcObjectName` 的 PG 分支，最后那处以前落 default 会被包成 `[方括号]`）。**闸门 10 条**（9 条进程内＋1 条实机探针，探针默认 SKIP）：脚本逐字节＋**OUT 行填了值也不许发出去**、绑定语句与参数（`$n` 连续编号、OUT 不占号、两路形状逐位置比对）、`proargmodes` 五字母、目录读取（未命名形参补 `argN`、TABLE 列不进表、`$1` 绑 oid）、空目录报错、重载报错且不再发第二条、执行语句/绑定/位置配对、缺列补 NULL、无 OUT 走主结果、**菜单必须有执行项**（这条以前断的是"不该有"）。**变异 9 颗各归其位**；**P2 第一版不算变异**（把 `pgScript` 的 OUT 分支改成 `if false` 实跑全绿——空值下两种写法逐字节相同），补了"OUT 行填值"那条断言并改到 `pgBoundCall` 上才成真变异。§8.3 实跑（Go 1.20.14）：`gofmt -l` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **988＋8＝996**（+9 闸门、+1 SKIP＝新探针：`sql_query` 401→410／SKIP 6→7）、嵌套 315 不变、`sql_query` `ok 85.594s`、themecheck **116/0/22 图**。**订正**：§6.12.3 里"PG 11+ 的 PROCEDURE 用 CALL 却拿不回 OUT 值"**两处都错**（手册明写返回一行；过程带 OUT 是 14 才允许）。实机四项见 §10.3 第 ㉕ 组（**要一条真 PG 连接**）。**版本号未动**（仍 `1.19.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **#10 查询历史接线**（§6.20 表第 10 行剩下的那半，方案与落地记录同在 **§6.20.19**，**未发版**）⇒ `internal/db/history.go` 那份 SQLite 引擎从「有库无接线」（第二节技术栈表那句）变成一处真值落盘。**三条口径**：① 落的是**编辑器里那段脚本原文**，参数值按 §6.20.14 的隐私口径一次都不落盘；② 写失败只记诊断 + 在弹窗顶上显示原话，**不把一次成功的查询报成失败**；③ 接上之后它必须进 `View.Shutdown`（§6.15 那张「没在关的东西」表里原本记着它是死代码，本批删掉那一行）。**落地**：新文件 `history.go`（懒打开的进程内单例 + `recordQueryHistory`／`queryHistoryEntries`／`clearQueryHistory`／`closeQueryHistory` + 六颗纯函数）、`history_dialog.go`（六列列表、失败红墨、点一行**开成新页签**（不覆盖当前页签）、Esc 关、**两段式清空**）、`db/history.go` 加 `Clear(kind)` 与 DSN 的 `busy_timeout(5000)`（两份产物共用同一个库，默认忙等是 0⇒后来者立刻 SQLITE_BUSY）、新增 `icons.IconHistory`（lucide history 的两段弧按 F.6.5 转三次贝塞尔，与 IconMoon 同法）；接线六处（执行协程落库、读取也走协程 + channel 回投、Layout drain/路由/`modalVisible` 加一档、工具栏第 6 颗、Shutdown 关库、`Clear`）。**闸门 10 条**（纯函数 2／真 SQLite 2／失败降级 1／**端到端真走 `startQueryRun` 的接线闸门 1**／跨帧点击 3／退出 1）＋两条既有闸门扩（工具栏「六颗一行、两档坐标逐点相同」、`closeLoggersForTest` 顺手关库句柄）。**变异 8 颗全红且各归其位**（H1 不落历史⇒只红端到端那条；H2 写空串⇒红 4；H3/H4 不截断⇒各红 1；H5 点行不开页签；H6 Esc 不关；H7 清空变一下点就删；H8 退出不关库）。**一条自找的坑**：接上后全量跑出现四条与断言无关的失败——`TempDir RemoveAll cleanup: … history.db: being used by another process`（跑过查询的用例留下开着的句柄，Windows 删不掉），处置写进 `closeLoggersForTest`；**另有一条顺序纪律**：种子数据必须写在夹具构造之后（构造里那次关闭会把先前写的库换成空库，症状是"弹窗里读到 0 条"）。§8.3 实跑（Go 1.20.14）：`gofmt -l` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **997＋8＝1005**（净增 9 ＝ 新闸门函数数）、嵌套 315 不变、`sql_query` `ok 158.285s`（**本机负载，不是回归**：轻载重跑同码 62 秒）、themecheck **116/0/22 图**。**未做**：SQL 侧收藏、过程弹窗/执行计划的历史、两份产物同时写的实机验证（§10.3 第 ㉖ 组）。**版本号未动**（仍 `1.19.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 二期 A 档：PostgreSQL 的类型徽标**（物化视图／分区表／外部表，落地记录见 **§6.21.19**，**未发版**）。这一笔先把"**已经有、但读不出来**"的那批对象标出来：PG 的 `relkind` 里 `'m'`／`'p'`／`'f'` 三类**已经加载在树上**（分别并进「视图」与「表」两个分类），只是光看名字看不出它不是普通表／普通视图。**关键结构决定**：`SchemaNode` 新增的 `Badge` **必须与 `Desc` 分开**——展开成功时那句 `Desc = "在线"` 会把状态写回同一格，徽标若混进去会在用户点开它那一刻消失（这条正是 §10.3 第 ㉗ 组实机项 ② 的判据）。取数侧 `loadPostgresRelations` 多取一列 `c.relkind`（`postgres.go:171`），翻译走新纯函数 `postgresRelationBadge`：`'r'`／`'v'` **留空**（它们显示成的那一类就是它们本身）、`'m'`／`'p'`／`'f'` 给中文名、**没见过的字母也留空**（把生字母画到界面上比不标更坏）；行右端那一格由新纯函数 `schemaRowDesc` 决定，**优先级：失败/未打开 > 徽标 > 在线**（不合并成一句：窄窗上先被裁掉的总是后面那段，而"打不开"永远最该看见）。**闸门 2 条新＋1 条既有扩**（八格翻译表／八格取用顺序／既有关系查询闸门扩成两列夹具并加**选择列**断言——`relkind` 在 WHERE 里本来就有一处，只搜子串会把"没选它"判成绿）。**变异 6 颗**（B3 第一版没红：断言搜的正是那个子串 ⇒ 改成断 `SELECT c.relname, c.relkind` 才成真变异；B6 第一版不编译 ⇒ 换成"在线当成空串"那种改法）。§8.3 实跑（Go 1.20.14）：15 包 0 FAIL、top-level **999＋8＝1007**（净增 2）、嵌套 315 不变、`sql_query` `ok 94.840s`、themecheck **116/0/22 图**（徽标沿用行右端既有排版，无新控件）。**未闭合**：实机眼睛（㉗ 组）、二期 B 档与 TTL、错误分类。**版本号未动**（仍 `1.19.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 三期：PostgreSQL 的重命名与建表脚本**（§6.21.16 的两件，PG 过程 V2 那半已随 #9 落地；落地记录见 **§6.21.20**，**未发版**）。**重命名**是 `schemaRenameSQL` 的第四个分支（表／视图／**物化视图**／函数各一句，物化视图那句 `ALTER MATERIALIZED VIEW` 靠二期 A 的徽标才认得出）；**建表脚本**是新文件 `schema_ddl_postgres.go`：四条目录查询（列／约束／索引／注释）＋ `pg_get_constraintdef` 原文，拼装走 `assemblePostgresDDL`，`serial` 按 pg_dump 同向**还原成 `serial`**（不是 `DEFAULT nextval(...)`），identity 列照样写 `GENERATED … AS IDENTITY`，**约束自带的索引不重复出 `CREATE INDEX`**（`pg_constraint.conindid`），字面量转义走单引号加倍。**菜单支持面收口**：`schemaRenameSupportedDialect`／`schemaDDLSupportedDialect` 从原函数里拆出来，菜单项与动作层同一条判据（留着入口却让动作层报"不支持"，等于把判断推给用户）。**闸门 7 条**（重命名 2／建表脚本 5）、**变异 13 颗**逐条真跑。§8.3 实跑（Go 1.20.14）：15 包 0 FAIL、top-level **1006＋8＝1014**（净增 7）、嵌套 315 不变、themecheck **116/0**（都不新增界面）；**连跑两遍都全绿**。**未闭合**：实机六项（㉘ 组，要一条真 PG）、列重命名没做（四家的菜单里都没有「SchemaColumn 重命名」这条 SQL）、PG 索引节点仍属二期 B 档。**版本号未动**（仍 `1.19.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 二期能力表：服务端版本探测与 `capabilityFor`**（§6.21.15 ②，落地记录见 **§6.21.21**，**未发版**）。三级来源只做前两级（引擎 → 服务端大版本），第三级（权限）按已拍的两段式走被动路径。新文件 `schema_capability.go`：`serverVersionQueries` 四家各一条（**Oracle 两条候补**：`v$instance` 要额外授权、失败退 `product_component_version`）、`parseServerMajor` 纯函数（PG 的 `server_version_num` 按 `n/10000`；**MariaDB 的 `5.5.5-` 兼容前缀取最后一段版本号**，照第一段读会读成 MySQL 5；认不出来返回 0 —— 不猜）、`capabilityFor` 一张表三个动作（PG 11 的 `prokind`／MSSQL 2012 与 Oracle 12c 的 `OFFSET…FETCH`／PG 14 的过程 OUT），**未知一律为真**（探测不到不该让一台正常的服务器凭空少东西）。探测在**加载协程**里做一次、按「引擎＋资产名」缓存，已有结论（哪怕结论是"未知"）不再探。**一处真实接线**：PG 例程装载器按能力表分两档（≤10 换 `proisagg/proiswindow` 且不选 `prokind`；PG 10 的「存储过程」零查询），**档位只问能力表**、装载器里不再写第二把尺。**闸门 5 条／变异 7 颗**；其中一条错是**自己的闸门抓的**：能力表第一版把 PG 的 `capLoadMore` 与 `capRoutineCategories` 并成一条 `>= 11`，于是 PG 10 被判成"不能分页"（PG 一直有 `LIMIT/OFFSET`）——那一格当场红，改成分开两档。§8.3 实跑（Go 1.20.14）：15 包 0 FAIL、top-level **1011＋8＝1019**（净增 5）、嵌套 315 不变、`sql_query` `ok 154.983s`（**本机负载**：同日轻载轮次 62～95 秒）、themecheck **116/0**。**未闭合**：实机四项（㉙ 组，要真服务器）、权限那一级、`capProcedureOutParams` 仍无消费者（`capLoadMore` 的消费者次日落地，见下一行）。**版本号未动**（仍 `1.19.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 四期第一件：分类文件夹的「加载更多…」**（§6.21.17 三件里的第一件，顺序按 §6.21.18 ⑥；落地记录见 **§6.21.22**，**未发版**）。要除的病是**静默截断**：四个分类文件夹原先一律 `ORDER BY name` 且无 `LIMIT`，几千张表的库一次把行全建出来。**落地**：新文件 `schema_paging.go`（`schemaPage{Offset,Limit}`／四家 `pageClause`／`trimSchemaPage` 裁剪／`probe()` 多取一行判"还有没有下一页"／`loadCategoryPageFor` 作为"分类→装载器"的**唯一**映射／`withSchemaMoreRow`＋`countSchemaObjects`／`startSchemaLoadMore` 追加链路），14 个装载器分页化（`load*Page`），`toggleSchemaNode` 加一条虚拟行路由。**三条被自己的闸门抓出来的缺陷（都已修、各有闸门钉住）**：① 那一行**永远不消失**（`withSchemaMoreRow` 只 append，而追加路径把已带旧行的切片递回来 ⇒ 改为重建时先滤掉）；② 点那一行是**死路**（回查父文件夹误用刷新那套路径口径 `schemaNodeAtPath`，而点击拿到的是渲染器那套 `root/…` 行路径 ⇒ 新 `schemaNodeByRowPath`）；③ **只有第一页能看见**（装载器没有 +1 探测 ⇒ `hasMore` 永假、那一行根本不出现 ⇒ `page.probe()` 落到 14 处调用点，并补一条**扫描闸门**逐一钉住——四家驱动闸门只走得到 4 处，漏掉剩下 10 处同样是静默）。**闸门 8 条／变异 4 颗**（M3 只拆 MSSQL 表那一处 `probe()` ⇒ 扫描闸门点名 `view.go:2669`、驱动闸门报 `[dbo 200 200] want [dbo 200 201]`）。**口径**：单页 200（与"服务端搜索命中 500"**不是同一格常量**）；`capLoadMore` 为假 ⇒ 一次全取（能力表有了第一个消费者）；那一行不进 `Count`、不进补全、右键不出菜单。§8.3 实跑（Go 1.20.14）：`gofmt -l` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **1019＋8＝1027**（净增 8）、嵌套 315 不变、`sql_query` **PASS 441＋SKIP 7**、`ok 134.215s`、themecheck **116/0/22 图**。**未做**：§6.21.17 里"还有 N 条未加载"与"文件夹名带进度"那两句要总数（本批按"多取一行比 COUNT 便宜"没发 COUNT，记在 §6.21.22 以免被当成漏做）；服务端搜索与范围选择器仍未动。实机四项见 §10.3 第 ㉚ 组。**版本号未动**（仍 `1.19.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 四期第二件：服务端名字搜索**（§6.21.17 三件里的第二件；落地记录见 **§6.21.23**，**未发版**）。要除的病是**为一个名字把几千个名字搬回来**（搜索框一有字就把所有可加载分支整枝取回、再在客户端 `Contains` 过滤）。**落地**：新文件 `schema_search.go`（`schemaSearchPattern` 把 `!`/`%`/`_` 按字面量转义、两端加 `%`／`nameSearchCondition` 四家条件／`schemaSearchPage` 交回"不翻页 + 上限 500 + 带模式"的窗口／`clipSearchUpdates` 总数裁剪／`dropSearchFilledBranches`），`schemaPage` 加 `NamePattern`，14 个装载器各加一句（PG 例程两档共用一个尾巴，不在两处各拼一份），**打标只在 `loadCategoryPageFor` 这一处**（命中行 `NameMatch`），`branchMatches` 认这一格（客户端不许再叠一层过滤），搜索路径三处（取页／回投带 `searching`＋`truncated`／清空与换词时退回命中子集）。**口径三条**：PG 用 `ILIKE`、其余三家 `LOWER(列) LIKE LOWER(值)`（把大小写语义钉在语句里而不是钉在那台服务器的 collation 上）；四家都 `ESCAPE '!'`（反斜杠在 MySQL 字面量里要再翻一倍且随 `NO_BACKSLASH_ESCAPES` 变义）；命中上限是**总数**——单条查询 500 再在合并处按总数裁 500（四个分类 × 很多 schema，每一路都能各自回满）。**闸门 9 条／变异 6 颗**（M1 下划线不转义、M2 PG 退回 `LIKE`、M3 总数不裁、M4 客户端不认命中标、M5 分发入口漏打标、M6 清空不退回——各红在对应那条）。§8.3 实跑（Go 1.20.14）：`gofmt -l` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **1028＋8＝1036**（净增 9）、嵌套 **317**（+2 子用例）、`sql_query` `ok 124.613s`、themecheck **116/0/22 图**。**未做**：范围选择器（第三件）——所以目标集仍是"已物化树上未加载的分支"，搜索能下推但只覆盖用户展开到的那几支；上限裁剪按遍历顺序，不承诺"最相关的 500 条"。实机四项见 §10.3 第 ㉛ 组。**版本号未动**（仍 `1.19.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 四期第三件：搜索范围选择器**（§6.21.17 三件的最后一件；方案 §6.21.24、落地记录 **§6.21.25**，**未发版**）。**前提先被取证推翻再重写**：今天的搜索本就是**全部连接 × 全部库**（未加载的容器一路展开到底），所以这一件是**收窄**而不是补覆盖——八条待拍动工前逐条确认、全部取建议档。**落地**：新文件 `schema_scope.go`（`schemaSearchScope{Connection,Database,Schema}`＋谓词 `allows`（**节点该格为空就放行**）／三档按方言裁剪的选项表（Oracle 两项＋第三档文案改「连接内全部 Schema」、MySQL 两项）／档位折叠／`schemaSearchDialCache` 一轮跨库连接缓存），`collectSchemaSearchTargets(root, scope)` 与 `collectSchemaSearchUpdates(…, allow)` **两处都过滤**（后者才是省钱那一步）；「当前」只取 `v.activeScope`；界面在筛选框同一行加一颗 `components.SelectBox`（三档主题令牌宽度、窄面板只换文案不换行 ⇒ `listOriginY` 不动）；换档＝旧结果作废＋同一查询串重过防抖（`schemaScopeDirty`）；**顺手两修**：分页 × 搜索的静默漏搜（`Loaded && HasMore` 的分类也进 targets、整支重查）与 `dropSearchBranches` 没清 `Expanded`；容器加 `SearchOnly`（清空搜索一起退，用户手动点过的不退）；`metadataDBFor` 加 ctx 形参挂轮次连接缓存（**不进热池**，只活一轮）。**闸门 9 条新＋2 条既有扩、变异 6 颗全红**——其中 M3（把下探谓词写死成全放行）**只有端到端那条抓得住**：直接在闸门里重组取数链路的写法对它是绿的（「闸门在自己家里重抄生产接线」那条老账），所以留了 `View.schemaSearchLoadOverride` 注入点让闸门走生产入口。§8.3 实跑（Go 1.20.14）：`gofmt -l` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **1037＋8＝1045**（净增 9）、嵌套 317 不变、`sql_query` `ok 149.021s`、themecheck **116/0/22 图**。**有意收掉的**：跨连接搜索（第三件之后只覆盖当前连接）——若要恢复需重新拍板。实机四项见 §10.3 第 ㉜ 组。**版本号未动**（仍 `1.19.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **设置项「对象树每次加载」**（用户点名：加载更多要有设置、**默认查全部**、可选档位；方案 §6.25、落地记录 **§6.25.1**，**未发版**，下一档交付才是 `1.21.0+ui`）。这一件把 §6.21.22 那一刀的常量换成档位：`AppSettings.SchemaPageLimit *int`（默认档 = `SchemaPageLimitUnlimited` 0 = **全部**）＋设置页「数据库与查询」组新一段（全部／200／500／1000／5000）＋照抄「默认行数上限」那条链路的落盘与下发（`SetSchemaPageLimitChanged` → `notifyQuerySettings` → `shell.go` 接 `queryView.SetSchemaPageLimit`）＋`sql_query` 侧 `schemaFirstPage`／`schemaMorePage` 改用档位（`capLoadMore` 为假的旧服务器仍是「一次全取」）。**一条新写的口径**：改档时把 `Loaded && HasMore` 的**只装一页**的分类退回未加载——不处理的话从 200 改成全部之后那些「加载更多」会挂着、点它落到「该服务器不支持分页加载」那句假话上；完整加载过的不动。**闸门 9 条（5 新＋4 扩改）／变异 6 颗全红**（M5 打的是 Shell 接线扫描闸门）。§8.3 实跑（Go 1.20.14）：`gofmt -l` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **1043＋8＝1051**（净增 6）、嵌套 317 不变、`sql_query` `ok 169.409s`、`settings` `ok 28.610s`、themecheck **116/0/22 图**。实机三项见 §10.3 第 ㉝ 组。**版本号未动**（仍 `1.20.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 二期 B 档第一批：触发器＋序列（四家）**（§6.21.15 ① 的第一批；落地记录 **§6.21.26**，**未发版**，下一档交付才是 `1.21.0+ui`）。分类从四档扩到六档：MSSQL `sys.triggers`（**只列表触发器**：`parent_class = 1`；DDL／服务器级那条不属于任何 Schema，列了会在每个 Schema 下重复）/`sys.sequences`、Oracle `ALL_TRIGGERS`（`TABLE_NAME` 为空的模式级/包体级**照列并标「非表」**）/`ALL_SEQUENCES`（属主列是 **`SEQUENCE_OWNER`** 不是 OWNER）、MySQL `information_schema.TRIGGERS`（带「何时·事件·表」三段；**没有序列 ⇒ 不画空目录、连 case 都不给**）、PG `pg_trigger`（`NOT tgisinternal` 排外键内部触发器）/`pg_class relkind='S'`；身份键按 §6.21.2：MSSQL/PG 真填 `object_id`／`oid`，Oracle 与 MySQL 不给数值身份；菜单只读两项（复制名称/查看详情）。**闸门 8 条新＋3 条既有扩改／变异 5 颗全红**（M2 专打 Oracle 那个列名）。§8.3 实跑（Go 1.20.14）：`gofmt -l` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **1051＋8＝1059**（净增 8）、嵌套 317 不变、`sql_query` `ok 87.476s`、themecheck **116/0/22 图**。实机四项见 §10.3 第 ㉞ 组。**版本号未动**（仍 `1.20.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 二期 B 档第二批：分区（四家）**（§6.21.15 ① 的第二批，方案里写着「贵一档、单独一笔」；落地记录 **§6.21.27**，**未发版**，下一档交付才是 `1.21.0+ui`）。**B 档到此收清**。四家统一在**表下**多一格「分区」（与方案的一处出入：MSSQL 不摆库级的分区方案列表——它是库级对象、树上没有库级槽位，挂在 Schema 下会重复出现；方案点名的三张目录照用）：MSSQL 一条按表查询走 `sys.partitions`＋`sys.partition_schemes`＋`sys.partition_range_values`（`index_id IN (0, 1)` 只取堆／聚集索引那一档，非聚集索引各有一份自己的分区行）、Oracle `ALL_TAB_PARTITIONS`（`HIGH_VALUE` 是 `LONG` 类型的内部字面量）、MySQL `information_schema.PARTITIONS`（`PARTITION_NAME IS NOT NULL`＋`PARTITION_METHOD`／`PARTITION_DESCRIPTION`）、PG 按父表 oid 查 `pg_inherits` 且只认 `c.relispartition`。**三条「翻成人话」的纯函数**都走「翻不动就原样交回」：MSSQL 边界值写清**起点/终点**（`boundary_value_on_right`，不写清会有一半的库读反）、Oracle 只认第一个引号段（`TO_DATE(' …')` → 日期、`MAXVALUE` 原样）、MySQL 拼「方式 · 边界」。**PG 的叶子按表节点交出去**（声明式分区就是子表 ⇒ 子分区靠树自己递归）；**能力表新动作 `capDeclarativePartitions`（PG ≥ 10）**：做不到就**一条查询都不发**。身份键复用一期扩好的 `Table` 那一格，路径段带种类前缀。**闸门 10 条新＋8 处既有扩改／变异 8 颗全红**。**本轮两条教训**：① 变异脚本第一版用 `execSync` 走 `cmd.exe`（单引号不是引号 ⇒ `-run` 匹配不到 ⇒ 退出码 0）给了八颗假绿，改用 `execFileSync` 后全红——**"退出码 0"本身什么都不能证明**；② 改共享夹具（表下文件夹 3→4）只按名字跑子集闸门会漏掉三条既有断言，全包实跑才红。§8.3 实跑（Go 1.20.14）：`gofmt -l .` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **1061＋8＝1069**（净增 10）、嵌套 317 不变、`sql_query` `ok 96.670s`、themecheck **116/0/22 图**。实机四项见 §10.3 第 ㉟ 组。**版本号未动**（仍 `1.20.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 二期收尾③：单节点刷新 ＋ 补全目录闲置淘汰**（§6.21.15 ③；落地记录 **§6.21.28**，**未发版**，下一档交付才是 `1.21.0+ui`）。**右键「刷新这一层」**：`startNodeRefresh` 清掉这一层的子对象与状态后复用 `startLoadNode` 重取（不写第二条取数通路）；与整树刷新三处刻意不同——不 bump `schemaLoadEpoch`（那是换根的作废信号，bump 会丢掉在飞兄弟的结果）、不关元数据连接池（池按资产共享，关了会把在飞查询打死）、不清 `v.loading`；另外就地清掉 `SearchFilled`／`SearchOnly`（刷新出来的是完整一层，不是搜索子集）。菜单面：`schemaMenuItems` 新增 `case SchemaFolder`（连接／库／Schema／六个分类一样给，只一项），表节点插在「查看详情」之后且**不让首项动位置**；支持面恒真。**两处"文件夹没有菜单"的硬编码前提一并作废**——`handleSchemaSecondaryClick` 的 `SchemaFolder` 提前返回与 `layoutSchemaNode` 文件夹分支压根没登记右键命中区（只改前者的话右键文件夹仍什么都不发生，闸门第一版就是这么红的）。**补全目录闲置淘汰**：`lastUsed`＋纯函数 `evictIdleCompletionCatalogs`＋`sweepCompletionCatalogs`（排版循环一分钟一次），**三档保留**（页签指着的／正在填的／没到点的）——按字面做成"到点就丢"会让在用页签的补全候选凭空消失。**一条日期订正**：路线里那条「三期剩下的 PG 索引节点」其实已随 §6.21.12（PG 表下索引子层）与 §6.21.20（PG 建表脚本的 `CREATE INDEX` 段）落地，此前几处「仍未做」是沿用 §6.12.3 旧分级的过期陈述。**闸门 7 条新＋2 处既有扩改／变异 10 颗全红**；**M10（扫描只算不删）复现的正是开发中闸门当场抓到的缺陷**——第一版 `sweepCompletionCatalogs` 只写诊断日志忘了 `delete`，"每帧都在扫、条数也对，就是内存一份没少"。§8.3 实跑（Go 1.20.14）：`gofmt -l .` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **1068＋8＝1076**（净增 7）、嵌套 317 不变、`sql_query` `ok 72.078s`、themecheck **116/0/22 图**。实机三项见 §10.3 第 ㊱ 组。**二期只剩 ④（七态里的错误分类）**。**版本号未动**（仍 `1.20.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 二期收官④：树上「打不开」那一行说清是哪一种**（§6.21.15 ④；落地记录 **§6.21.29**，**未发版**，下一档交付才是 `1.21.0+ui`）⇒ **二期四件全齐**。`loadNodeChildrenData` 第三格从 `ok bool` 换成 `err error`（原先四个失败点一路 `return nil,false,false`，真原因在那之前就丢了：缺节点/资产、节点类型不可展开、**连接池/拨号**、目录查询）；`exec_error.go` 新增 `driverErrorCode(err, dialect)`——分类**必须**拿到号，而显示用的 `databaseErrorCode` 刻意对 MySQL/Oracle 交回空串（编号已在驱动原文里），两者并存不是重复实现而是两份交付物，共用同一张"四家 Error() 长什么样"的对照表（MSSQL `SQLErrorNumber()`／PG `SQLState()` 走访问器，MySQL `Error 1146 (42S02): …`／Oracle `ORA-00942: …` 各一条正则）；新文件 `schema_failure.go` 的 `SchemaLoadState` 四档 ＋ 码表（权限不足 229/230/262｜42501｜1142/1044｜01031；对象不存在 208｜42P01/3F000｜1146/1049｜**00942 在 Oracle 写成两可**；连接不可用 18456/4060/53/10061/11001/-2｜08006/08001/08004/28P01/28000/57P03/53300｜1045/1040/1130/2002/2003｜01017/01034/03113/03135/12154/12170/12514/12541/28000/28001），**网络与超时先判**（`*net.OpError`／`context.DeadlineExceeded`／`io.EOF`），**取不到码保持今天那句「打开失败」**。**闸门 5 条新＋2 处既有夹具随签名改／变异 10 颗全红**。**两条夹具坑写进注释**：四家的 schema/database 档有一半是本地合成的（选它当夹具会一路走成功分支，第一版就红在「在线」）；PG 在"节点库≠资产库"时绕过热池现拨现关（池键要按 `buildDSN`＋`schemaDBCacheKey` 算、profile 的 Database 要与节点一致）。**一条实测**：真拨号失败整条落地约 4.1 秒（go-mssqldb 对被拒拨号自带退避重试）。§8.3 实跑（Go 1.20.14）：`gofmt -l .` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **1073＋8＝1081**（净增 5）、嵌套 317 不变、`sql_query` `ok 104.285s`、themecheck **116/0/22 图**。实机四项见 §10.3 第 ㊲ 组。**版本号未动**（仍 `1.20.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 遗留只读面第一刀：触发器「查看源码」（四家）**（§6.21.26 未闭合 ②／§6.21.29 未闭合 ④ 反复点名那一条；落地记录 **§6.21.30**，**未发版**，这一笔之后的下一档交付是 `1.22.0+ui`）。四家的"错法"互不相同，所以四格各钉一处、没有一格是"照抄上一家"：**MSSQL 零新代码**（走视图／例程那同一句 `SELECT OBJECT_DEFINITION(OBJECT_ID(@p1))`，`OBJECT_DEFINITION` 的覆盖清单里本来就有 DML／DDL 触发器 ⇒ 闸门钉的是"**不许为它另开一条查询**"）；**Oracle 补关键字档位**（`schemaObjectKeyword` 加 `SchemaTrigger → "TRIGGER"`，缺它**不报错而是读错东西**——落进 `default` 会发出 `GET_DDL('TABLE','TRG_AUDIT','SCOTT')`，页签有内容、状态栏说"已加载完整源码"，用户读到的是别人的定义）；**MySQL 补语句＋补列两处都要**（`mysqlShowCreateSQL` 缺档位会发 `SHOW CREATE TABLE`；补上还不够——`SHOW CREATE TRIGGER` 的正文列叫 `SQL Statement`，而既有兜底**按位置取第 2 列**＝`sql_mode`，只补语句交回的是 `NO_ZERO_DATE,…` 一句会话变量，非空所以"非空即成功"挡不住）；**PG 按 oid 不按名**（`pg_get_triggerdef(<oid>::oid)`，触发器名只在**表内**唯一，按名会拿到另一张表的同名触发器；号来自 §6.21.26 那批已存进 `ObjectID` 的 `t.oid`，**没号就整条不发**、不退成按名查）。菜单给触发器三项（源码在末项，**首项位置是那条右键闸门的依据不能动**），列／索引／约束／分区四家邻居**刻意不给**（它们是表的组成部分、没有独立源码）。**闸门 8 条全新＋1 处既有表跟着改／变异 8 颗全红**（M3「不认 `SQL Statement` 列」**只红动作层**——取列这件事纯函数管不到；M8「标签对、action 错」**只红点击闸门**——两张菜单表只比标签）。**一条自纠**：跨帧点击第一版按 17dp 步进点第三格 ⇒ 落点其实在第二格「查看详情」，症状与"没登记命中区"逐字节相同；`layoutSchemaMenu` 行高是 **30dp**，既有那条首项闸门用 `+4+17` 只是碰巧落在首格里，补了一条「查看详情没开」把两种红分开。**一条旧教训复发**：`-run` 名单漏了新闸门自己的名字 ⇒ M1 少红一颗，现写现核对才追上。**口径一条**：PG 树里那行的 `Desc` 本就是 `pg_get_triggerdef` 全文，这一笔仍当场重发查询、不读缓存（`Desc` 是刷新那一刻的快照且为行宽显示而生）。§8.3 实跑（Go 1.20.14）：`gofmt -l internal cmd` 无输出、vet amd64＋386 零告警、15 包 0 FAIL、top-level **1081＋8＝1089**（净增 8）、一级 297＋二级 24＝嵌套 **321**（净增 4＝动作层四家子用例）、`sql_query` `ok 89.799s`、themecheck **116/0/22 图**（图张数按本次运行新写入 temp 的 png 实数）。实机三项见 §10.3 第 ㊳ 组。**序列那一半另开一笔（§6.21.31）**：交的不是"源码"而是从目录列拼出的 `CREATE SEQUENCE`。**版本号未动**（仍 `1.21.0+ui`），未 commit。 |
| 09-28 | **【副本】** 落地 **§6.21 遗留只读面第二刀：序列「查看源码」（四家）**（§6.21.30 未闭合 ②／§6.21.26 未闭合 ② 的最后半条；落地记录 **§6.21.31**，**未发版**，下一档交付仍是 `1.22.0+ui`）⇒ **§6.21 的遗留只读面全清**。**口径与触发器那一刀不同：序列没有"源码"这一列**——四家里**只有 Oracle 存原文**（`GET_DDL('SEQUENCE', …)`，本批新查询一句没写，只补 `schemaObjectKeyword` 的 SEQUENCE 档位；缺它同样落进 default 变成 TABLE，名字撞上某张表时页签有内容、状态栏说"已加载完整源码"，用户读到的是别人的结构），MSSQL 与 PG 的目录里存的是**参数** ⇒ 交回的是**从参数列拼出的 `CREATE SEQUENCE`**（纪律只有一条：读不到那一格就省略子句，不替服务器编一个值 ⇒ 写法可与原脚本不同而语义相同），**MySQL 没有序列对象 ⇒ 一条 SQL 都不发**（退到通用兜底会发 `SHOW CREATE TABLE`，读的正是别人的结构）。新文件 `schema_sequence_source.go`：`sequenceOptions` 与纯函数 `createSequenceDDL`、`sequenceQualifiedName`（MSSQL 方括号／PG 一律双引号）、两家的目录查询与装载、`serverInfoOnConn`。**MSSQL 两处会静默出错**：`sys.sequences` 的数值列是 `sql_variant`（五格全部 CAST 成 bigint，否则 `Scan` 直接报 unsupported）、`is_cyclic`／`is_cached` 是 bit（也 CAST 成 int，把"这一家交回 bool 还是 int"从依赖里去掉），三张目录按树上那一格限定库名；**PG 的 `pg_sequence` 全列 NOT NULL 且存生效值**，而那句 SELECT 里 `seqmax` 排在 `seqmin` 之前 ⇒ 动作层两条各断**整句文本**（扫反两家都不报错）。能力表加 `capSequenceSource`（PG＝Major 至少 10；9.x 的参数散在 `pg_class.reloptions` 那个文本数组，翻法不同、本批不做，做不到就**一条查询都不发**，与 §6.21.27 同口径；MSSQL 不需要这一档——2008 根本没有序列对象，树上那一层取不到、入口点不出来）。**版本必须从手上这条连接读**：`loadSchemaSource` 开头就 `SetMaxOpenConns(1)` 并占着唯一那条连接，用 `ensureServerInfo` 再要一条**不是慢，是自己把自己锁死**；`serverInfoOnConn` 用 `Family` 是否为空把"没探过"与"探过但未知"分开判。菜单与触发器同一档（三项、源码在末项，首项位置仍是右键闸门的命中区依据）；列／索引／约束／分区继续不给。**闸门 8 条全新＋3 处既有断言随行为改／变异 12 颗全红**（M7 与 M8 两颗"列序扫反"各红动作层；M10「绕过缓存」红三颗——`lastCall` 要求恰好一条查询；M2 那条合并 case 同时是四张表的依据）。**两条教训**：① **可空列的夹具要"一格有值、一格为空"**——MSSQL 那条子用例第一版把上下界都填 NULL，于是"把这两列扫反"的变异交回逐字节相同的文本、恒绿，补成下界有值／上界 NULL 才红（旧教训「两种写法输出相同就要换判据方向」在**夹具**上的复发）；② **动的是共享档位、红的是别人的表**——三处旧断言本就钉着"序列还没有源码"，第一版实跑正是它们先红，收尾必须跑全包。§8.3 实跑（Go 1.20.14）：`gofmt -l internal cmd` 无输出、vet amd64＋386 零告警（退出码直取、没接管道）、15 包 0 FAIL、top-level **1089＋8＝1097**（净增 8）、一级 309＋二级 24＝嵌套 **333**（净增 12＝拼装器八档＋动作层四家子用例）、`sql_query` `ok 95.483s`、themecheck **116/0/22 图**（按本次运行时间窗内新写入 temp 的 png 实数；无新增像素面）。实机四项见 §10.3 第 ㊴ 组（**交付标准是那句拼出来的 DDL 在真库重跑得出行为一致的序列**，闸门只能钉"拼成什么样"）。**版本号未动**（仍 `1.21.0+ui`），未 commit。 |
| 09-29 | **【副本】** 落地 **#7 的最后一格：导出写出阶段可取消**（用户逐条认可三条建议口径后按 **§6.20.20** 实施，方案与落地记录同节；**未发版**——本批落在第十份产物 `1.22.0+ui` 之后的工作树里，下一档交付才是 `1.23.0+ui`）。前三格（流式 §6.20.15、保存框＋逐行进度 §6.20.16）之后 #7 只剩"写到一半停不下来"这一格。<br>**三条口径都是"看得见"的那一类，所以逐条拍**：① 导出在飞（已离开保存框）时结果条上那颗「导出」**整颗换成** IconStop「取消导出」，不是并排长出第二颗（与事务那两颗、结果条收起/展开同一条规矩）；② 半份文件走**同目录临时件＋成功才 `os.Rename`**；③ 回执分类 `err != nil && ctx.Err() != nil`（"写完了才点取消"必须仍报「已导出」，不许互相串）；④ 页脚在"行写完、还没落盘"那一档改口「正在写入磁盘…」。<br>**② 不是洁癖而是这一刀的承重墙**：保存框走辅助进程、`hwndOwner: 0` ＋ `OFN_OVERWRITEPROMPT` ⇒ 覆盖已有文件是被系统框**允许**的，于是"就地截断"才是真的数据丢失向量（§6.20.16 期间页脚已经能报出路径，用户在框里选中 `a.csv` 再取消，旧实现已经把 `a.csv` 清成 0 字节）。新 helper `writeExportFile`＝`probeExportTarget`（`O_WRONLY`、**不带** `O_TRUNC`）→ 同目录 `os.CreateTemp(dir, ".dbops-export-*.tmp")` → 写 → Sync → Close → `os.Rename`（Windows 下是 `MoveFileEx(..., MOVEFILE_REPLACE_EXISTING)`，同卷原子、跨卷直接失败，所以临时件必须与目标同目录，由 G2 钉）；失败路径**先关句柄再删**（与 `abandonTransfer` 同一族：不关就删不掉）。<br>**三条写出函数各吃三层检查点**（早退／循环里／**落盘前**）：第三层是这一格的全部难点，因为取消哪怕只晚一行，`Flush` 一落笔改名就把那一份顶到目标位。<br>**本批最贵的一条是一个全绿**：变异 M2（删掉 XLSX 在 `sw.Flush()` 之前那道 `ctx.Err()`）**一条闸门都没红**——G3／G5 把取消排在第 2 行，那一档被循环里那道接住，循环之后没有下一行，落盘前那道永远走不到。结论不是"变异落空"而是**生产那道检查落空**：补 G9（取消排在**最后一次**回调）把三格式各钉一次，顺带查出 **XLS 压根没有这道检查**（CSV／XLSX 都有），补齐成同形（记为出入 ④，与 G9 是同一件事的两半）。<br>**与方案的出入五条**（逐条写明，不当意外）：① `Shutdown` 不显式掐这一颗，靠 ctx 派生自 `v.lifecycleContext()`（少一处可以忘的地方，代价是这件事由构造那一行证明）；② 三格式落盘权限统一收紧到 **0600**（CSV 原 0666&umask、XLSX 原 `SaveAs` 的 `os.ModePerm`）——文件里是数据库内容，收紧是方向，但它是可见行为变化；③ **XLSX 不再校验目标名后缀**（`File.Write` 走 `WriteTo`，那段校验挂在 `f.Path` 非空上），改成选什么名写什么名、与 CSV／XLS 同口径，由 G3 的 `.dat` 子档钉住（前两字节仍是 `PK`）；④ XLS 补那道方案里没有的检查；⑤ `cancelExport` **不 setStatus**（页脚每帧按原子读数刷，这里写"正在取消…"下一帧就被覆盖，真那句"已取消导出"来自完成回执）。<br>**闸门 9 条全新**（`export_cancel_test.go`，G1 成功才改名／G2 同卷／G3 三格式掐了就不落盘／G4 开局即取消连临时件都不建／G5 XLSX 取消不留 `excelize-*` 缓冲／G6 回执分类四格／G7 那颗按钮只在写出阶段扫得到且这时「导出」扫不到／G8 真 `input.Router` 点停止走 `exportResult`→协程→分类→`drainExportResults` 整条生产路／G9 取消排在最后一次回调仍拦得住落盘）＋ 8 处调用点随签名改 ＋ 2 处既有断言随口径 ④ 改口。G8 与 G3 配对：一条证"点了会掐 ctx"、一条证"掐了就不落盘"，缺任一条另一条恒绿（§6.20.12 同一条纪律）。**变异 12 颗全红、0 逃逸**（`execFileSync` 不过 shell、一颗中断不终止整批、`finally` 还原后逐字节比对 `view.go`＝`0d01fdcd4cc3…`、收尾跑全包）。<br>**未闭合四条**（提前写明，不藏进落地）：① **`Flush` 之后那一段仍停不下来**（zip／Sync／改名）——落地把"行写完、还没 `Flush`"那一档收进来了，拦不住的是 `Flush` 之后；② 保存框阶段的取消仍只有操作系统窗自己的 Cancel（本批不杀辅助进程）；③ **两个跟踪页的导出**（`mssql_profiler/export.go`、`oracle_profiler/export.go`）仍是就地写、无进度无取消，它们不走这颗 helper，属 §6.7／§6.8 的邻居，本批不动；④ 进程被强杀留下的 `.dbops-*` 残骸不做启动清理（与 §6.22.1 同一取舍）。<br>**§8.3 实跑（Go 1.20.14，`GOTOOLCHAIN=local`，退出码直取不接管道）**：`gofmt -l internal cmd` 无输出；`go vet` amd64＋386 两条退出码 0；`go test ./internal/... -count=1` 退出码 0（14 个有测试的包全 ok）、`./cmd/...` 亦 ok；全仓 top-level **1097＋9＝1106**、嵌套一级 318＋二级 24＝**342**（净增 9＝G3／G4／G9 各三档子用例）、`sql_query ok 168.166s`（G5 那条 20MB 级夹具是本轮最贵的一条闸门）；`themecheck` **116 项 PASS / 0 FAIL / 22 图**——计数不动的因果：那颗 IconStop 只在"导出在飞"的几帧排版，离屏夹具停在空页态、结果条带压根不在屏上。<br>**版本号未动**（仍 `1.21.0+ui`〔**勘误**：这一处落笔时抄的是上一档的号——实读 `internal/version/version.go` 为 **`1.22.0+ui`**，第十份产物在 09-29 已经出过，本批落在它之后；同一批正文里那条已按实读取值写过〕），**本批未 commit**；`go.mod`、vendored `gioui`、§6.20.16 那套保存框与进度排版零改动。**实机六项见 §10.3 第 ㊵ 组**（那颗键的真实宽度与窄窗挤压、三档缩放排版、「正在写入磁盘…」会不会被读成卡死、取消后目录里有没有 `.tmp`、覆盖场景旧内容还在不在、目标被 Excel 占着时失败说没说清） |
| 09-29 | **【副本】** 闭 **#7 的最后一格：导出落盘阶段（zip／Sync／改名）也可取消**（用户口径「需要我拍板的部分按你的推荐来，直接开发」⇒ 四条决定全按建议档实施，落地记录 **§6.20.21**、方案与落地同节；**未发版**——`internal/version/version.go` 实读仍 **`1.22.0+ui`**，下一档交付才是 `1.23.0+ui`；**未 commit**）。§6.20.20 未闭合 ①「`Flush` 之后那一段停不下来」到此闭。界面侧本来就有入口：那颗 IconStop 的条件是 `exportRunning && !exportPicking`（`view.go:7300`），页脚同一档报「正在写入磁盘…」（`:3509`）⇒ **缺的是让写路径听见，不是补按钮**。<br>**改法（口径 ①）**：`writeExportFile` 交给闭包的不再是裸 `*os.File`，而是包了一层的 `exportSink`（`:3891-3904`，每一笔先问 `ctx.Err()` 再落盘），helper 自己在闭包顺利返回之后、`Sync` 之前补一道尾检查（`:3868-3872`）⇒ "取消最晚停在哪"由 helper 一处决定，三家格式各自加不加检查都不影响这一格。**能这么放的前提是库里两条事实**（excelize v2.8.1 `file.go`）：`writeDirectToWriter:165-172` 里 `zip.NewWriter(w)` 的 `writeToZip` 出错时交回的是 io.Copy 那条错（`_ = zw.Close()` 只丢掉收尾的返回值），顺利时 `return zw.Close()` ⇒ **目标 writer 的错透得回来**；且 `zw.Close()` 写中央目录走的是同一只 `w` ⇒ 取消即使晚到"所有条目都写完"，也停在收尾那一笔，而不是原记的"zip 整段停不住"。<br>**实测把 G12 的坐标改写过一次**：zip 段落笔数随内容规模走（20 行 **2** 笔／300 行 3／2000 行 7／2 万行 52，`archive/zip` 把 deflate 攒到末尾才冲出去），第一版按"第 3 笔之后掐"排在 20 行夹具上——那一格压根不存在，三条判据会全绿挂在空气上；如今这个事实由 G12 的 A 趟永久钉住（总笔数比掐点位多出两笔以上才算跑到了那一格）。<br>**取消时机四格地图**（§6.20.20 那条 M2 全绿的教训反过来正用：同族检查排在不同格时，只有最先接住的那道有覆盖）：第 1 行＝G3、最后一次回调＝G9、闭包顺利返回之后＝G11（新）、zip 段写到一半＝G10（新）＋G12（新）。<br>**闸门 5 条全新**（新文件 `export_landing_cancel_test.go`）：G10 sink 掐后一笔都不落、交回 `ctx.Err()` 本体且 `n==0`；G11 闭包顺利返回后再掐仍拦得住改名、旧内容原样；G12 真 XLSX 跑两趟（A 不掐量总笔数＝正对照，B 掐在第 3 笔）`calls` 必须**停在 3** 且目标目录空；G13 接线扫描——三家都写成 `writeExportFile(ctx, path, func(w *exportSink)`、XLSX 交出的是 `writeWorkbookTo(f, w)`、旧形状 `.SaveAs(` 与不带 ctx 的 helper 都不许回来；G14 只读目标在**动手之前**就失败且**闭包一次都没被调**。另 `export_cancel_test.go` 四处调用点随签名改（判据零改动）。<br>**变异 6 颗、0 逃逸**：M1 sink 删检查＝G10＋G12；M2 先落笔再判错＝**只** G10 红（G12 的 `calls` 抓不到——计数器不数报错那一笔）；M3 删尾检查＝**只** G11 红且 G3／G9 不动＝四格各归一条得证；M4 helper 把 ctx 接错给 sink＝**只** G12 红（G10 自己构造 sink，够不着生产接线）；M5 落盘改回就地 `SaveAs`＝G13＋G3；M6 删 probe＝**只** G14。<br>**三条如实记的账**：① M5 红得更多——G3 里红的只有「后缀不是 `.xlsx` 也照写」那一档（`export_cancel_test.go:201: 非 .xlsx 后缀写出失败: unsupported workbook file format`），三个取消子档 a.csv／b.xls／c.xlsx **全 PASS** ⇒ G13 注释里"行为闸门看不见"那句当场收窄成"取消那三条看不见、后缀校验看得见"；② **G14 不在方案里**，是 M6 逼出来的，钉的是 §6.20.20 加的 `probeExportTarget`——上一批九条闸门**没有一条钉它**（整颗删掉 G1～G9 全绿），那是上一批的覆盖缺口，本批补上、不改 §6.20.20 的落地正文；③ **本批自己的假绿**：变异脚本第一版把 `-run` 漏了（`go test` 后面直接跟模式会被当成包名 ⇒ 输出里一行 PASS 都没有、六颗全"逃逸"），补上"基线必须逐条点到名"这条自证才跑出真结果——**跑法失效看起来和"代码没问题"一模一样**。<br>**§8.3 实跑（Go 1.20.14，`GOTOOLCHAIN=local`，退出码直取不接管道）**：`gofmt -l internal cmd` 无输出；`go vet` amd64＋386 两条退出码 0；`go test ./internal/... ./cmd/... -count=1 -v` 退出码 0（15 个 `ok` 包）；全仓 top-level **1103 PASS＋8 SKIP＝1111**（净增 5＝G10～G14；本批五条闸门都没有 `t.Run` 子测试）、嵌套一级 318＋二级 24＝**342**（与上一批同＝不变）；`sql_query ok 87.126s`（上一批同包记 168.166s，本轮更快是**机器负载**差异不是回归）；`themecheck` **116 项 PASS / 0 FAIL / 22 图**——本批零排版改动，计数不动的因果写在 §6.20.21。顺带把 §6.20.20 那条 top-level 拆档的**计数勘误**（原写 1097＋9，实为 1098＋8，总数 1106 不动）与第十一节那行的**版本号勘误**（原写仍 `1.21.0+ui`，实读 `1.22.0+ui`）各记在对应位置。<br>**未闭合五条**：① `os.Rename` 那一句本身停不下来（单条系统调用；取消晚到这一步回执仍报「已导出」，口径 ③ 不许把它说成已取消——这已是全链路最后一格）；② 保存框阶段的取消仍只有操作系统窗自己的 Cancel（沿用 §6.20.20 ②）；③ 两个跟踪页的导出（`mssql_profiler/export.go`、`oracle_profiler/export.go`）仍不走这颗 helper（沿用 ③）；④ 进程被强杀留下的 `.dbops-*` 残骸不做启动清理（沿用 ④）；⑤ excelize 越过 16MB 的 `excelize-*` 缓冲仍落 `os.TempDir()`，它不在目标目录、改名那一步拦不住它（G5 只钉"取消后不留残骸"这一句）。<br>**实机项并入 §10.3 第 ㊵ 组**（② 改成"「正在写入磁盘…」这一档现在掐不掐得住"、⑥ 改成"早探到底探不探得到 Excel 的占用"、新增 ⑦"取消之后立刻再导同名应当成功"）。`go.mod`、vendored `gioui`、§6.20.16 那套保存框与进度排版零改动 |
| 09-29 | **【副本】** 闭 **§6.22.5 ① 剩下的那一半：两个跟踪页的导出也走同一颗原子落盘 helper**（用户口径「需要我拍板的部分按你的推荐来，直接开发」⇒ §6.22.5 那三处按建议档处理——② 非 Windows 恒放行 stub 与 ③ 不同 `%APPDATA%` 之间不互拦**照原样挂着**（一为"只求编译得过"、一为"这是设计而不是漏"），只做 ①；落地记录 **§6.22.7**，**未发版**——`internal/version/version.go` 实读仍 **`1.22.0+ui`**，下一档交付才是 `1.23.0+ui`；**未 commit**）。这一格同时是 §6.20.20／§6.20.21 两批未闭合 ③ 反复点名那一条，到此全清。<br>**那条待办自己写的约束决定了形状**：原文「归 §6.20 第 7 项同批做，不单开一笔——单开会出现"导出改两次"」⇒ 正确做法不是在两页各抄一份原子写，而是把 §6.20.21 那颗长在 `sql_query` 包内的 helper **抽成共用包 `internal/exportio`**（`WriteAtomic(ctx, path, write)` 在 `exportio.go:44`、包一层的 `Sink` 在 `:99` 每一笔先问 ctx、`probeTarget` 在 `:124`、`TempPattern` 在 `:116`）。**搬家不是重写**：搬过去的五条闸门判据一字未改。动手前两条取证支撑这一刀切得动——两页那六个导出函数首参**早就是 `io.Writer`**（`mssql_profiler/export.go:14`／`:21`／`:43`、`oracle_profiler/export.go:14`／`:16`／`:33`）⇒ 递 sink 进去零改动；就地 `os.Create` 那一行长在 **`view.go` 而不是 `export.go`**（§6.20.21 未闭合 ③ 那句写错了文件名，已在彼处订正）。<br>**五处落盘同调一颗**：`sql_query/view.go:3807`（XLSX，闭包交出 `writeWorkbookTo(f, w)`）／`:3824`（CSV）／`:3874`（XLS）、`mssql_profiler/view.go:1144`、`oracle_profiler/view.go:906`。两页的接缝是把 `export` 首参做成 `ctx`（`:1130`／`:899`），菜单调用点传 `context.Background()`（`:280`／`:251`）——**没有为这两页造取消入口**（导出是同步的、界面不转圈），ctx 只是让闸门能走真生产路验"失败碰不到目标位"。<br>**两条顺序是实测回来的、不是推理**：`Close` 之后再 `Sync` 交回 `file already closed`（成功侧整片废）；句柄还开着就 `Rename`，Windows 报「被另一进程使用」⇒ 两条都写进 `exportio.go` 注释。**A12 那颗变异落地前预告"只伤掉电持久性、预期打不住"，实测当场推翻**（17 条红）。<br>**闸门 4 条全新＋5 条搬家**（"闸门归实现的家"）：`exportio/write_atomic_test.go` 收下 G1／G2／G10／G11／G14（一级挪一级 ⇒ top-level **净零**）；两家各两条——P1 行为档（三格式各两档：不掐必须**真的落一份且后缀对**＝正对照，掐了报「导出失败:」、一份都不新增、已有那些份**逐字节不动**）、P2 接线档（`WriteAtomic(ctx, path, func(w *exportio.Sink) error {` 计数 1，且 `view.go` 里不许再出现 `os.Create(`／`os.OpenFile(`）。**判据落在目录而不是状态栏**：改回就地写时状态栏照样报失败，但目标位会留一份与成功那份**长得一模一样**的残骸。**"旧文件一字不动"这一格两页不假装能验**（文件名秒级时间戳、测试控不了路径）⇒ 由 helper 家 G1 钉死，边界同时写进测试注释与 §6.22.7 未闭合 ⑤。<br>**落地时抓到一条闸门卫生缺陷（不是产品缺陷）**：`redirectAppData` 那个目录是跨次运行复用的、它的 cleanup 只按 `trace-*` 认 ⇒ `.dbops-export-*.tmp` 一旦留下就永远躺在那儿、把下一趟"取消前有几份"的基线搅浑（变异 A7 第一次实跑的份数就是从 3 掉到 2）⇒ 两家各加 `sweepExportTemps`（`:61`／`:59`），进来扫一次、`t.Cleanup` 再扫一次。<br>**变异 14 颗逐条真跑、没有一颗不编译、没有一颗未归因**：A1 换序＝17 条红（6 条期待＋11 条走到落盘的既有导出闸门）；A2 撤尾检查＝**只** G11；A3 撤 sink 检查＝G10＋G12；A4 临时件改建 `os.TempDir()`＝**只** G2；A5 撤早探＝**只** G14；A6 早探带 `O_TRUNC`＝G1＋G11＋P1M＋P1O（**G14 打不住是设计如此**：它的目标只读，带 `O_TRUNC` 的开法先失败在权限上）；A7 整体退回就地写＝G1＋G2＋G11＋P1M＋P1O，**G12／G3 打不住、记为边界**（就地写那版失败侧的 `Remove` 删的正是目标本身，"目录空"照样满足 ⇒ 原子性归 G1／G2／P1）；A8／A9 某页不再递 ctx＝各自 P1＋P2；**A8b／A9b 整块退回改动前那版就地写＝各自 P1＋P2 全红**（少了这两颗，"这一页改回就地写"在 helper 家与 `sql_query` 家都看不见）；A10 SQL 三家之一不再递 ctx＝G13；A11 先 `Remove` 再 `Close`＝7 条，**G5 打不住已单独复现**（改坏后单跑 G5 仍 PASS：`exportResultXLSX` 在 helper 之前就早退，`view.go:3770`／`:3793`，临时件压根没建）；A12 改名排在 `Close` 之前＝17 条。<br>**取证卫生第二踩（要记住的形状）**：14 颗一次跑不完 10 分钟的命令上限、跑到 A10 被截杀 ⇒ 变异体**留在** `sql_query/view.go:3807` 没还原（`finally` 没机会跑）、那一路 `go test` 成了孤儿进程。手工还原后先看到的是两条假红：oracle 的 P1 报"份数 = 1（原有 1）"、`sql_query` 子集报 mysql `wsarecv` 连接被断——**孤儿那一趟与验证那一趟并发跑进了同一个固定 APPDATA 目录、又在同一秒**（份数判据与端口都撞）。`tasklist` 确认孤儿退出后重跑立刻全绿 ⇒ 两条口径：**被截杀的 campaign 必须逐条重跑那几颗**而不是信"跑到哪儿算到哪儿"（表里 A8b～A12 是重跑的）、**固定目录型夹具不许同一台机器并发跑同一个包**。<br>**§8.3 实跑（Go 1.20.14、`GOTOOLCHAIN=local`、退出码逐条直取不接管道）**：`gofmt -l internal cmd` 无输出；vet amd64＋386 两条退出码 0；`go test ./internal/... ./cmd/... -count=1 -v` 退出码 0（**16 个 `ok` 包**＝上一批的 15 ＋ 本批新增的 `internal/exportio`；无测试文件仍是 6 个包）；top-level **1107 PASS＋8 SKIP＝1115**（净增 4＝两家各两条；搬过去那五条净零）、嵌套一级 318＋二级 24＝**342**（不变）；`sql_query ok 87.997s`／`oracle_profiler 6.989s`／`mssql_profiler 6.746s`／`exportio 0.088s`；`themecheck` **116 项 PASS / 0 FAIL / 22 图**（**重跑实测**不是照抄：本批零排版改动，helper 与 sink 都在非 UI 包，两页的菜单／状态栏／按钮全是既有控件与既有 token）。<br>**未闭合五条**在 §6.22.7 逐条写明（改名那一句仍停不下来／两页**没有进度也没有取消键**是产品口径不是漏做／§6.22.5 ②③ 照原口径挂着／强杀残骸不做启动清理／两页的覆盖那一格由 G1 代验）。**实机项记进 §10.3 第 ㊶ 组**三档：正常导出别变坏、目录不留 `.dbops-export-*.tmp`、**写不进去时旧的那一份还在不在**——最后这一档是本批唯一"看得见"的行为差别（改动前会先把旧文件清成 0 字节再失败）。基线 `db_ops_studio` 同源有这两处就地写，**回补需另行授权** |

---

## 十二、下一步开发建议

1. 在真实 MSSQL/Oracle 环境验证跟踪权限、过滤准确性、长时间滚屏和停止恢复。
2. 使用真实接口联调 API 调试器，重点验证鉴权、代理、自签名证书、重定向和大响应（请求收藏的 AES-GCM 加密持久化已落地，见 6.4）。
3. 在真实 Linux 主机联调 SSH/SFTP（全屏程序、CJK 输入、大文件传输和断线重连）。
4. 补齐字体资源嵌入，继续验证不同 DPI 与高对比度主题布局。
5. 在 Windows 7 SP1 x86/x64 虚拟机执行启动、最大化/还原、D3D11 后端和任务栏边界验证。
6. 副本：完成第 10.3 节的视觉与密度验收后，按第〇节的回并流程把 `internal/ui/**` 与 `internal/modules/**/view.go` 逐文件同步回基线，再在基线内构建交付；验收不通过则副本继续迭代，基线产物不动。色板取值已确认以任务书 token 为准（3.3），不再是待决项。

---

*本文档由当前代码与构建结果生成，后续开发应持续同步更新。*
