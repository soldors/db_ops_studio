# DB & Ops Studio 2026 — 开发进度与实现文档（UI 重构副本）

> 文档版本：1.1
> 更新日期：2026-09-23
> 关联文档：`/doc/AGENT.md`（唯一权威开发规范）、`/doc/db_ops_studio_complete_suite.html`（UI 一比一复刻原型）、`/doc/index.html`（早期 MD3 原型，仅作参考不再对齐）

> 本文对应副本版本 **`1.9.3+ui`**（语义化版本，规则见 8.4；2026-09-23 起弃用 `20260903a-ui` 这类日期标记）。本文档描述的是 **UI 重构副本** `d:\Codes\DevTools\db_ops_studio_ui`；发布基线 `d:\Codes\DevTools\db_ops_studio` 的文档保持原样，见下一节。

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
│   │   └── cipher_test.go
│   ├── diagnostics/
│   │   ├── oracle_log.go      # Oracle 跟踪独立诊断日志
│   │   └── mssql_log.go       # SQL Server 跟踪独立诊断日志
│   ├── db/history.go          # SQLite 历史记录引擎（schema 已定义）
│   ├── modules/
│   │   ├── mssql_profiler/    # XEvents 配置、无锁 RingBuffer、死锁解析、视图
│   │   ├── oracle_profiler/   # V$SESSION 轮询、阻塞树、10046/Kill、视图
│   │   ├── sql_query/         # 独占连接执行器、Schema 树、查询视图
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
- **行内布局靠 `Flexed(1)` 把「×」顶到右端**，标题那一项必须如实回报拿到的整宽（`gtx.Constraints.Min.X =
  gtx.Constraints.Max.X`），否则按 3.9 那条「Flex 按回报尺寸累加」的规矩，「×」会贴回文字后面。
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
  右键菜单这一层因此不再产出 SQL——`schemaMenuSQL("execute_procedure", …)` 现在返回空串，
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
  | MySQL / MariaDB | `CALL db.p(7, @P_SP_OUT_1)` | go-sql-driver 不支持 OUT 参数，服务端却认会话变量：在**同一条 `*sql.Conn`** 上补发 `SELECT @P_SP_OUT_1 AS \`p_cnt\``，再由 `narrowMySQLOutParams` 把宽表收成与另两家同形的「参数 / 值」两列。`INOUT` 先 `SET @P_SP_OUT_n = <字面量>;`。第二次查询必须用同一条连接，换个连接会话变量就是 NULL |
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
| **D3** | **`EXEC`/`CALL`/`GO` 三种常用写法失效** | `isQueryStatement` 只认 7 个首关键字，`EXEC`/`CALL` 走 `ExecContext` → **过程返回的结果集被丢弃**；切分器完全不认 `GO` 批分隔符，`USE [db];\nGO\nSELECT 1` 会把 `GO\nSELECT 1` 整段发出去 | **本轮未修**（要改语句切分与执行分派，需单独回归批执行），欠账见 10.2 |
| **D4** | **多语句只留最后一个结果集** | 页签文案「结果集 1」**写死**；`view.go` 的批执行用「最后一个有结果的语句」覆盖 `lastResult`，前几个静默消失 | **本轮未修**（产品语义未定，见 10.2 与 6.10 的同类欠账） |
| **D5** | **对象树「刷新」把整棵树重置回连接列表** | `startRefresh` 直接 `schemaRoot = newConnectionSchemaRoot()`，用户每次刷新都要从连接一路点回目标表 | 改成**原地刷新**：先按路径记下展开分支，重建连接列表（新增/删除的资产立刻反映）后**逐层**恢复——恢复动作挂在每次加载完成的回调上，因为父节点的子节点是加载完成那一刻才被整体替换的。分类文件夹名里带计数（`表 (Tables - 12)`），路径比对走 `normalizeSchemaPath` 归一化。实现与纯逻辑在新增的 `schema_refresh.go`，四条闸门（归一化、收集口径、恢复清单、失效收尾） |
| **D6** | **MySQL 连接的执行条显示「T-SQL」** | `dialectLabel(sqlText)` 只看文本里有没有 `PL/SQL`，其余一律 `T-SQL`——方言由**连接**决定，不由用户写的字决定 | 改 `dialectLabelForProfile(v.profileForPage(page))`，未连接显式画成「未连接」；闸门 `TestDialectLabelFollowsConnectionNotText` |
| **D7** | **有结果行时状态反馈全部看不见** | 底部状态带让「最近一次动作」与「行数耗时统计」**互斥**（`page.Status != "" && page.ResultRows == 0` 才画状态），而这个模块没有 toast；同时 `MessageTab.Selected` 只在 `applyResult` 里被置 `false`、**从未置 true**，点「执行消息」页签看不出切没切过去 | 状态带改成左右两端同时给（左＝动作反馈，右＝行数统计，`resultFooterText` 纯函数）；两个页签的选中态改为**由 `page.ShowMessage` 派生**；闸门 `TestResultFooterKeepsStatusVisibleWithRows` 与 `TestResultTabsSelectionFollowsShowMessage` |
| **D12** | **XLS 导出是 HTML 表格且不转义** | `"<td>" + cell + "</td>"` 直接拼——结果集文本来自数据库，是不可信输入，一个含 `</td>` 的值就破表、`<script>` 能注入标签 | 列名与单元格统一走 `html.EscapeString`；顺带把导出文件名改成**重名追加编号**（同 SFTP 下载的规矩，同秒连导两次不再互相覆盖）；闸门 `TestExportXLEscapesUntrustedCells` 与 `TestExportTargetPathAvoidsOverwrite` |

**没有做的两件事**（本轮刻意留下，见 10.2）：导出目录仍是 `~/Downloads` + 时间戳命名、没有文件选择框——
原生目录选择器现在住在 `ssh_terminal`（`ChooseLocalFolder`），复用要跨模块引用并新增一个持久化设置项
（按 8.4 那是 MINOR 档），值得单独一笔做完；D3/D4 分别是执行分派与结果集语义，都要先定产品口径。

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
- 顶部“高级筛选”面板支持程序名、IP/主机名、数据库名；主机名支持文本框右侧刷新按钮，空值表示不过滤。
- 导出合并为一个菜单按钮，支持 JSON、CSV、TRC；结果区底部保留状态和自动滚屏提示，结果按时间顺序从顶部开始显示。
- XEvent 拉取前在引擎层排除 `DBOpsStudio2026` 与 `go-mssqldb` 客户端，避免工具自身 SQL 污染跟踪结果。
- `rpc_completed` 开启 `collect_statement = (1)` 采集带实际参数值的完整调用语句；解析时优先使用 `statement`，避免只显示参数声明和模板。
- 详情复制只读取当前稳定选中事件，不重置筛选结果、事件行或网格；实时事件窗口裁剪后通过单调 `Seq` 保持详情选中项与表格行一致。
- `DataGrid` 在筛选结果变为空、恢复数据或滚动位置越界时同步修复 Gio 虚拟列表位置，避免主事件网格只剩表头而“完整 SQL”仍持续滚动。
- 新增 `%APPDATA%\DBOpsStudio2026\mssql-profiler.log`，记录筛选结果行数、选中序号、详情复制和虚拟列表位置，便于排查实时跟踪 UI 状态异常。

### Oracle 跟踪

- 连接阶段记录脱敏 DSN、实例/SID/SERIAL#/MACHINE；轮询 goroutine 有 `Stop` 等待与 panic 保护，停止时不会因并发关闭连接导致进程退出。
- 采集当前会话和近期 SQL 缓存，使用 `PROGRAM`、`MODULE`、实例/SID/SERIAL# 组合排除自身 SQL；“本机”过滤支持主机名、短主机名、FQDN、IP 别名归一化。
- 结果区支持滚动、暂停、自动跟随、详情页签（SQL/错误/I/O/上下文/执行计划）、复制、Kill Session、10046/DBMS_MONITOR Trace 和 JSON/CSV/TRC 导出。
- `%APPDATA%\DBOpsStudio2026\oracle_profiler.log` 单独记录启动、轮询、过滤前后行数、停止和异常堆栈，便于远程 Oracle 环境诊断。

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

### 6.11 结果网格「选中格点了别处不消失」：根因与方案（2026-09-24，**待拍板，未动代码**）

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

**方案（默认档）**：网格**不再持有键盘焦点**时清掉格级选中——点编辑器、点工具栏、点页签、切模块都会让它回到静止档。

- 实现必须绕开一条已知时序坑：`gtx.Focused(tag)` 读的是**上一帧**的路由器状态（见 3.13），而 `FocusCmd` 恰好就在点击
  那一帧执行。直接写 `if !gtx.Focused(...) { 清 }` 会把**刚点中的那一格当场抹掉**，界面表现成「点了没反应」。
  做法是加一个**单帧 latch**：`processCellGesture` 赋值时置 `g.focusLanded = true`，`Layout` 收尾时
  `if !g.focusLanded && !gtx.Focused(&g.gridTag) { 清空三件套 }`，帧末复位 latch。
- **不**用「在网格外铺一块透传命中区」那种写法——那正是 3.23 刚踩过的容器裁剪坑，而焦点信号本来就够了。

**范围（只此一处，不扩大）**：只管**结果网格的格级选中**（`selectedRow`/`selectedCol`/`selectedWholeRow`）。
行级 `Row.Selected`（`datagrid.go:67`，由调用方数据驱动：MSSQL/Oracle 跟踪的当前行、设置中心的当前资产）**一律不动**——
那是「哪条记录被挑中」的业务状态，不是指针痕迹。表头排序、横向滚动条都不抢焦点，因此按默认档**不算离开网格**。

**闸门（要写的，含负对照）**：

| 用例 | 断言 | 负对照 |
|---|---|---|
| 点中一格 | 该格进选中档，且**紧接的下一帧仍在** | 撤掉 latch ⇒ 这条红（防「刚点就清」） |
| 点网格外的编辑器/按钮 | 若干帧后该格 `cellState(...).fill == false` | 撤掉清除 ⇒ 这条红 |
| 点 A 再点 B | 只有 B 亮，A 回静止档 | 现有 `TestDataGridSelectionOutranksHover` 只测同格，测不出这条 |
| 失焦清除后按 Ctrl+C | 无值可复制（焦点本就不在网格） | — |

**已知代价（写清，不消解）**：

1. 焦点走后再回到网格，要重新点一格才能 Ctrl+C——但焦点本来也得重新落进来，实际不多花动作。
2. 若将来给网格加方向键导航或「当前格」持久锚点，这条要改成**失焦降档**（保留状态、画成中性灰，即 DBeaver/Excel 的
   inactive selection）。届时的判据是「选中还带着功能」，而不是现在这样「只是指针痕迹」。

**待拍板**：

| # | 待拍 | 我的默认 |
|---|---|---|
| 1 | 消失（清除）还是降档（保留一块灰底） | 清除 |
| 2 | 清除信号取「键盘焦点」还是「指针按在网格外」 | 键盘焦点（不新增命中区，避开 3.23 那类坑） |
| 3 | 行级 `Row.Selected`（跟踪页当前行、设置中心当前资产）是否一起改 | 不改 |
| 4 | 是否顺带给「执行消息」页签那侧做同类清理 | 不做，本笔只碰结果网格 |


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

当前结果（2026-09-23，副本 Phase 6 + 输入法修复 + 结果集自适应列宽 + 对象树展开保持 + 动作控件回车重复触发
+ DataGrid 列排序 + SelectBox 下拉键盘导航 + 列表行三态统一 + 查询默认行数上限 + 撤掉结果集分页条
+ 结果框收起按钮图标化 + 标签浮层行内关闭 + 执行存储过程图形弹窗 + 排序箭头预留 + 结果集选中格并入主题选中档
+ SSH 终端多会话标签页 + SSH 终端 ANSI 配色分档 + SFTP 面板重排与批量传输 + 终端本地着色
+ 工作台按原型 `view-bench` 重构 + 工作台七项验收里可代码化的一半 + 网格单元格悬停档与逻辑读热力条
+ DataGrid 列筛选 + 第三级文字墨色抬档 + 抬档副作用的连带修复与四级墨色阶梯）：
`go1.20` 下 `gofmt -l` 无输出；
`go test ./internal/... -count=1`
全部 `ok`（config / api_client / home / mssql_profiler / oracle_profiler / settings / sql_query /
ssh_terminal / textformat / components / layout / theme / version）；amd64 与 386 的 `go vet` 零告警；
`cmd/themecheck` 93 项像素断言全 PASS、0 FAIL，输出 19 张截图（本轮只改文字墨色，断言条数与截图数都不变，
`af-edge` 那几条采的是线色、`sort-ink` 走色相主导判据，都不受墨色档影响）。`internal/ui/theme` 里另有一组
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
`internal/ui/components/button_key_activation_test.go` 回归「鼠标点过一次动作控件后，回车不得再触发它」
（Chip/Button 各一条），并反向锁住「焦点经 `FocusCmd` 落到控件时回车仍要触发」，防止修复顺手废掉键盘激活；
SQL 查询侧由 `TestNewPageHandsFocusToEditor` 锁住「新建页签后焦点落在该页编辑器上」。
`focus_home_test.go`（2 条）锁住 3.13 的归还语义：点过动作控件后焦点要回到**最近**持焦的输入框且不再留在按钮上，
从不持焦的输入框即便排在持焦者之后也不得成为归还目标。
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
| `1.9.3+ui` | `bin/DbOpsStudio.exe` | x64 | 31,721,984 字节 | `3AADBAE947E65B6E0093655E33EC9752589E4BCD9B5D4D45A94AC9852E658B90` |
| `1.9.3+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,123,392 字节 | `F55E6EB51A31713963528B9ADBED096B99434FB0035E7FC86CAC9A7A3CB267B7` |
| `1.9.2+ui` | `bin/DbOpsStudio.exe` | x64 | 31,704,064 字节 | `B526330D06C6EE6F863BB393D151E05973F89396AA74FC62A4F6B69465366420` |
| `1.9.2+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,105,984 字节 | `EFABD443A83FD743C6BE8F6DEB21202C64BE1207FA09F3202CA2C708F695D6DB` |
| `1.9.1+ui` | `bin/DbOpsStudio.exe` | x64 | 31,703,552 字节 | `290371BF8AB6DCF1916992D945CF8EB6DB44597E1140A9403EF26857C00EA3D3` |
| `1.9.1+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,105,984 字节 | `0ADF8CE4D529890FDCF5F8FF85F50D3FFE603CC25F4C6950F578C0C260CAA352` |
| `1.9.0+ui` | `bin/DbOpsStudio.exe` | x64 | 31,703,552 字节 | `BB6A4AF5BB4C2B8867DA794D1871E5239DE60F63EFAA909A64C6DA20686730E6` |
| `1.9.0+ui` | `bin/DbOpsStudio-x86.exe` | x86 | 24,105,984 字节 | `8ADD5385DA5C40E6F3470A865FE2DCDBCFE9B07F4473A7C21F8C6B97C490DBE0` |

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
- SQL 查询模块真实执行、Schema 树真实加载已实现；仍需在 MSSQL/Oracle/MySQL/MariaDB 真实库验证权限、超大结果集、中文对象名、特殊字符标识符和不同字符集。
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
- 结果网格的**格级选中**（点一格留下的那块主色底）只进不出：全仓没有一条清除路径（取证见 6.11），焦点已经落到编辑器，
  底色还在，而它唯一的消费者 Ctrl+C 早随焦点失效。方案「失焦即清除 + 单帧 latch」连同四条待拍一起写在 6.11，
  **未动代码**。行级 `Row.Selected`（跟踪页当前行、设置中心当前资产）不在范围内，那是业务状态不是指针痕迹。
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
  但刻意留下四笔，都写了理由：
  ① **`EXEC`/`CALL`/`GO` 失效**（D3）——`EXEC dbo.p` / `CALL p()` 的结果集被丢弃、`GO` 批分隔符会直接报语法错。
  修它要动 `isQueryStatement` 的语句分派与切分器，必须单独回归批执行，不属于「不碰执行路径」那一批。
  ② **多结果集只留最后一个**（D4）——页签文案写死「结果集 1」，跑 3 条 SELECT 只看到最后一条且前两条静默消失。
  做成「结果集 1/2/3 多页签」还是「只显示最后一条 + 明确提示前面还有 N 个」，成本差一倍，属产品决策。
  ③ **导出没有文件选择框**——仍是 `~/Downloads` + 时间戳命名（重名追加编号已补）。原生目录选择器现在住在
  `ssh_terminal`（`ChooseLocalFolder`），复用要跨模块引用并新增持久化设置项，按 8.4 属 MINOR 档，单独一笔做。
  ④ **`executeQuery` 的死代码与 `internal/db/history.go`**——`executor.go` 的整套 `QueryTab` 无调用者；
  `internal/db` 全仓零引用（含测试），`modernc.org/sqlite` 只被它导入。删死代码要连 `executor_test.go` 一起动，
  且**没有体积红利**（`go list -deps ./cmd/studio` 里既没有 `internal/db` 也没有 sqlite，根本没链进产物），
  故只订正文档、不删代码（见 6.3 表下的注）。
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
  反向也要看一眼——点过结果集某行再点导出，之后 Ctrl+C 复制单元格需不需要重新点网格（当前设计需要，与修复前等价）。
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
  ④ 组合中途从编辑器点进终端（或反向）再继续输入，两边都不该留下半截拼音。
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
| 09-22 | **【副本】** SQL 查询结果框改为「按需出现 + 可收起」，改 `internal/modules/sql_query/view.go`。① **新建页不再画一条空结果框**：`layoutEditorAndResult` 在 `QueryPage.resultActivated()` 为假时只排编辑器，分隔条与其 ±15px 拖动命中区一起不注册（留着就是在编辑器中间横一条拖不出任何东西的带子）。激活判据取「页内有状态可看」（`page.Status != ""`）而非新增「已跑过查询」布尔量——执行中/成功/失败/导出提示/生成建表语句/加载源码六条路径都写 `Status`，加字段会漏掉后几条只报状态不落结果的，界面上就会出现「跑了东西但什么都看不到」。② **导出右侧新增「收起 / 展开」按钮**（`resultCollapse`，Tonal 纯文本，与对象资源管理器的 `schemaCollapse` 同一族）：收起只折掉表格与「共 N 行 | 耗时」状态条，头部条带留在窗口底部，否则展开入口跟着一起消失。为此把条带从 `layoutResult` 抽成 `layoutResultBand` 供两条路径复用，「结果集 N (x 行)」标签的刷新也一并搬进去（留在 `layoutResult` 里收起态就不更新行数）。③ 收起不动数据也不动 `splitterValue`，展开回到上次拖出的比例；查询完成**不**自动展开（用户收起来就是为了腾编辑器空间，弹回去等于替他做决定，行数由条带标签回报）。④ 闸门新增 `result_panel_test.go`：真实 `input.Router` 驱动整模块、扫指针命中点判定那块界面在不在，三条用例（新建页点不到导出、收起后条带下移且展开按钮仍可点、隐藏后分隔带拖不动）逐条做过还原验证——把隐藏/收起分支短路掉，对应断言立刻失败。两处假绿写法已记进 6.3.2：控件不再被布局时 `gesture.Click` 的悬停电平会残留，不能用 `Hovered()` 判「不在了」；拖动断言每轮必须把比例拨回同一已知值，否则撞上 520dp 编辑器上限后「值没变」其实是「不能再变」。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 30 项全绿，`bash build.sh` 重建两份产物；`module-query.png` 复核新建页已是整块编辑器。基线 `db_ops_studio` 同源，**回补需另行授权** |
| 09-22 | **【副本】** SQL 查询去掉默认页签、允许关掉最后一个页签，改 `internal/modules/sql_query/view.go` + `internal/ui/components/chip.go`。① `NewView()` 不再 `newPage("Query1.sql")`；`currentPage()` 在空列表上**返回 nil 而不是就地建页**（旧行为让「关掉最后一个页签」立刻被自己补回来，看着像关闭按钮坏了），`closePage` 里的补页分支一并删掉；由此逐个给 `runQuery`/`formatSQL`/`exportResult`/`applyDatabaseContext`/两个 SelectBox 的 `OnChange`/结果集与执行消息页签的 `OnClick` 加判空（`profileForPage`、`executionSQLText`、`syncEnvironmentSelection`、`syncDatabaseOptions`、`processEditorShortcuts` 本就容忍 nil）。② 空态主区＝页签栏 + 整块 `ColorSurface` 背景（`layoutEmptyEditorArea`），执行条与编辑器不排版，`TabOverflow` 箭头也不注册（点它只会开一张空卡片）；不放提示文字，「+」就在正上方。③ **踩到的真坑是判空时机**：页签的「×」长在 `layoutToolbar` 里，关掉最后一个页签发生在本帧中途，右侧列若在排版前一次性选分支，下一行就会拿着已消失的页签去排版，实测在 `layoutSQLToolbar` 里 nil 解引用当场崩；改成每行各自 `if len(v.pages) == 0` 才成立。`layoutEditor` 的 `defer recover` 里原本又调一次 `v.currentPage().Editor.Text()`（nil 时会在崩溃日志里再崩一次），把 page 提到函数开头复用。④ 闸门新增 `empty_state_test.go` 三条（空态、点「+」回到有页签态、关掉唯一页签后不再长页），负对照只用从未被划过的控件（划过之后的「×」不能拿 `Hovered()` 判存在，见 6.3.2）；四处还原验证：恢复 `closePage` 补页 → 第三条失败，恢复 `NewView` 默认页签 → 三条全失败，去掉逐行判空 → 第三条当场 nil 崩溃。组件侧为测试开 `Chip.Clicked()`/`Chip.CloseClicked()`（与 `Button.Clicked()` 同约定），既有夹具统一改走新的 `newTestView()`（`NewView()` + 一页），空态用例直接用 `NewView()`。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 30 项全绿，`bash build.sh` 重建两份产物；`module-query.png` 复核空态只剩「+」。基线 `db_ops_studio` 同源，**回补需另行授权** |
| 09-22 | **【副本】** 统一「可选条目」的悬停底色与选中主题色（要求原文：程序里所有的下拉框内容、多选内容等，鼠标滑动经过都要有背景颜色，选中的颜色要和主题色保持一致）。新增 `components.OptionVisual(selected, hovered)` 与 `components.OptionBar`（`internal/ui/components/background.go`），把散在 11 个文件里的行配色收成一份判定：静止 `SurfaceContainerLow`+`OnSurfaceVariant`、悬停 `HoverControl`+`OnSurface`、选中 `PrimaryContainer`+`OnPrimaryContainer`。**两处根因**：① 原先多处拿 `SecondaryContainer` 当选中底，而它在浅色板的取值就是 `#E2E8F0`，与悬停档 `HoverControl` 同一个十六进制——「选中」与「划过」天生长一样，且各模块在中性色与主色之间漂移；② 补全浮层、Schema 右键菜单、两张跟踪表的导出菜单的行直接以宿主卡片色 `SurfaceContainerHigh` 铺底（与悬停档只差 6/5/3 个通道），SFTP 文件行更彻底——与所在卡片同为 `SurfaceContainer`（差 0 通道、整条隐没），悬停档还借用 `SurfaceContainerHighest`（只比卡片暗 18/13/10）；鼠标划过等于没画，故把静止档统一降一级到 `SurfaceContainerLow`（不动 `HoverControl` 本身：它同时是标题栏按钮的悬停底，加强会连带改窗口按钮手感）。**改到的站点**：下拉候选行、SQL 补全候选、「显示所有标签」溢出条目、对象浏览器右键菜单、对象树节点（活动节点仍按 token 清单走 `PrimarySubtle`）、MSSQL/Oracle 导出菜单与详情页签、首页快捷卡、设置中心主题卡与 SSH 终端背景卡、设置中心强调色卡、API 收藏行与历史行、SFTP 文件行、左侧导航项（原 `SurfaceContainer` 与栏底 `SurfaceContainerLow` 只差 14/10/9 通道）、`ButtonText`/`ButtonTonal` 的悬停底。**一处例外**：强调色卡整块底就是那个强调色，铺悬停灰等于把样本盖掉，所以它的划过反馈走描边提亮（`OutlineVariant`→`OnSurface`；原型同一处是 `hover:scale-105`，Gio 没有可用的缩放变换，颜色是唯一表达通道）。**色板一处改动**：浅色 `PrimaryContainer` 由 blue-100(`#DBEAFE`) 提到 blue-200(`#BFDBFE`)，选中与悬停两档从差 14 个色阶单位拉到 35；`OnPrimaryContainer`(#1E40AF) 在其上仍有 6.1:1，过 WCAG AA；深色板取值不动。**刻意未改**：Filled 按钮的悬停（浅/深两板 `PrimarySolid` 同为 `#2563EB`，要造一档就得凭空发明 hex，与 token 清单冲突）、`material.CheckBox`（vendored 组件自己按 `Hovered() || Focused()` 给圆圈染色）、API 的 KV 表单行（嵌着输入框，铺悬停底会被误读成整行可点）、`Chip` 选中时显式让开悬停档（已有 `PrimarySubtle` 底 + 主色描边 + 主色字，再叠一层灰就把「当前页」唯一的标识盖掉）以及 DataGrid **表头**点击区（只给 `CursorPointer` 不铺底：表头带本身是 `SurfaceContainerLow`，铺 `HoverControl` 会与「已排序列的主色」抢视线）。**闸门**：`select_box_popup_test.go` 的旧配色断言换成 `TestOptionVisualRowsDistinguishable`（两套色板下三档底色两两 ≥16 通道、三档墨色两两不等）与 `TestOptionVisualSelectedIsThemePrimary`（选中档必须等于 `PrimaryContainer` 且**不等于** `SecondaryContainer`）；`cmd/themecheck` 新增 `dropdownLadderShots`——给 headless 窗口挂一个进程内 `input.Router` 合成 `pointer.Move`，把展开后的下拉真渲染成像素，再采行右端空白断静止/悬停/选中三档与「换行后上一行退档」，深浅各 5 项、断言 30→40，坐标全部由 `InputHeight`/`DropdownRowHeight`/`Pad4` 推出（`unit.Metric{}` 下 1px==1dp），机制见新增的 3.12。逐条还原验证：把 `layoutOption` 的 `hovered` 短路成 `false` 后浅/深正好 4 项 FAIL（`row-hover`、`row-follow`），证实这几条咬住的是悬停链路而不是碰巧通过。第一版闸门曾断「指针移出弹层后底色退回静止档」而 FAIL——下拉的底色跟的是 `active`（高亮行），高亮行在指针移开后按设计留在原地（原生下拉同此语义，`Enter` 落定的也必须是画出来的那一行），故改成断「底色跟着指针换到新行、且上一行退档」，产品代码未动。`cmd/editorprobe` 的行带参照色一并改走 `OptionVisual`，全仓库已无任何绘制点引用 `ColorSecondaryContainer`。文档同步 3.5.1（新增）/3.6/3.10.1/3.12（新增）/8.3/10.3。业务逻辑零侵入：改动全部落在 `Layout` 的取色分支与常量引用上。gofmt、`go test ./internal/... ./cmd/studio -count=1`、vet(amd64+386)、`themecheck` 40 项全绿，`bash build.sh` 重建两份产物。基线 `db_ops_studio` 同源存在这些不一致，**回补需另行授权** |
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
