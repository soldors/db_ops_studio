# DB & Ops Studio 2026 — 开发进度与实现文档

> 文档版本：1.0
> 更新日期：2026-09-03
> 关联文档：`/doc/AGENT.md`（唯一权威开发规范）、`/doc/index.html`（UI 高保真原型）

> 本文对应阶段版本 `20260903a`。核心模块和主要交互功能已完成，当前没有已知阻断性大问题；后续工作以真实环境测试、回归验证和小问题修复为主。

---

## 一、项目概述

DB & Ops Studio 2026 是一个面向 Windows 7 SP1 ~ Windows 11 的数据库与运维一体化桌面工具，使用 **Go + Gio GUI** 开发，目标为单文件、零依赖、纯 Go 静态编译。

包含 6 大模块：

1. SQL Server 实时跟踪（XEvents）
2. Oracle 性能与会话跟踪
3. SQL 查询分析器
4. REST API 调试器
5. SSH 终端与 SFTP
6. 全局连接与凭据配置中心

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
| 历史存储 | 纯 Go SQLite `modernc.org/sqlite`，写入 `history.db` |
| 图标 | Lucide 风格，24×24 视口，线框图标，禁用彩色 Emoji |
| 设计语言 | Material Design 3 暗色高信息密度体系 |

---

## 三、M3 色板与 UI 布局规范

### 3.1 色板

色板已在 `internal/ui/theme/colors.go` 落地，与 `index.html` CSS 变量一致：

- Surface: `#141218`
- SurfaceContainerLow: `#1D1B20`
- SurfaceContainer: `#211F26`
- SurfaceContainerHigh: `#2B2930`
- SurfaceContainerHighest: `#36343B`
- Primary: `#D0BCFF`
- OnPrimary: `#381E72`
- PrimaryContainer: `#4F378B`
- OnPrimaryContainer: `#EADDFF`
- SecondaryContainer: `#4A4458`
- OnSecondaryContainer: `#E8DEF8`
- Outline: `#938F99`
- OutlineVariant: `#49454F`
- OnSurface: `#E6E1E5`
- OnSurfaceVariant: `#CAC4D0`
- Success / Warning / Error / Info 及对应 Container 色已补齐

### 3.2 窗口骨架

- 顶部标题栏：36dp，自绘，无边框窗口
- 左侧导航栏：64dp，5 个业务模块 + 底部独立设置入口
- 导航项间距：14dp
- 激活导航 pill：48×28dp，圆角 14dp，背景 PrimaryContainer
- 底部状态栏：26dp
- 标题栏窗口按钮：44×36dp
  - 最小化 / 最大化 / 关闭图标描边统一 0.4
  - 普通按钮悬停：`rgba(255,255,255,0.08)`
  - 关闭按钮悬停：`#C42B1C`，白色图标
- 窗口最大化/还原已接通 `system.ActionMaximize` / `system.ActionUnmaximize`
- 标题栏左侧空白区域支持拖动窗口（`widget.Decorations.LayoutMove`）

### 3.3 通用组件

| 组件 | 文件 | 说明 |
|---|---|---|
| Background | `components/background.go` | 先绘制背景，再回放内容 |
| RoundedBackground | `components/background.go` | 圆角背景 |
| Card | `components/background.go` | 圆角 8dp 卡片 + 1dp 描边 |
| Button | `components/button.go` | Filled / Tonal 两种按钮，带 Lucide 图标 |
| SelectBox | `components/select_box.go` | Iconized Select：图标 + 名称 + 下拉箭头 |
| Chip | `components/chip.go` | 过滤条件 / Tab / 快捷命令 |
| Badge | `components/badge.go` | Success / Warning / Error / Info 徽章 |
| DataGrid | `components/datagrid.go` | 虚拟滚动表格，支持行点击 |
| TextField | `components/textfield.go` | 单行输入框，可选前缀图标 |
| IconButton | `components/icon_button.go` | 紧凑图标按钮、悬停背景与帧末 Tooltip |
| IconText | `components/icon_text.go` | 基于文字 baseline 的图标+文本对齐组件 |

### 3.4 图标系统

- 从 `/doc/index.html` 的 Lucide SVG 符号库提取 26+ 图标。
- SVG 的 M/L/C/A/Q 等命令统一转换为绝对坐标的 `M/L/C/Z`。
- 渲染时使用 Gio `clip.Path` + `clip.Stroke`。
- 修复过的关键问题：Gio `Move/Line` 是相对坐标，必须使用 `MoveTo/LineTo`。

---

## 四、工程目录与文件说明

```
db_ops_studio/
├── bin/
│   ├── DbOpsStudio.exe        # x64 GUI 产物
│   └── DbOpsStudio-x86.exe    # x86 GUI 产物
├── cmd/studio/main.go         # 程序入口、Gio 窗口循环、窗口动作
├── internal/
│   ├── config/
│   │   ├── cipher.go          # AES-256-GCM 加解密、主密钥管理
│   │   ├── paths.go           # %APPDATA%\DBOpsStudio2026 路径
│   │   ├── profile.go         # 连接 Profile 数据模型与加密存储
│   │   ├── appsettings.go     # 非敏感应用偏好（主题、编辑器、SSH 下载路径）持久化
│   │   └── cipher_test.go
│   ├── diagnostics/
│   │   ├── oracle_log.go      # Oracle 跟踪独立诊断日志
│   │   └── mssql_log.go       # SQL Server 跟踪独立诊断日志
│   ├── db/history.go          # SQLite 历史记录引擎（schema 已定义）
│   ├── modules/
│   │   ├── mssql_profiler/    # XEvents 配置、无锁 RingBuffer、死锁解析、视图
│   │   ├── oracle_profiler/   # V$SESSION 轮询、阻塞树、10046/Kill、视图
│   │   ├── sql_query/         # 独占连接执行器、Schema 树、查询视图
│   │   ├── api_client/        # REST 请求构建、变量、认证、httptrace、响应与会话历史
│   │   ├── ssh_terminal/      # 字符网格缓冲区、SFTP 引擎、终端视图
│   │   │   ├── sftp_engine.go
│   │   │   ├── local_folder_windows.go
│   │   │   └── local_folder_stub.go
│   │   └── settings/          # 设置中心（已完整实现 CRUD）
│   └── ui/
│       ├── components/        # 通用组件库
│       ├── icons/             # Lucide 矢量图标
│       ├── layout/            # 主窗口壳、导航路由、6 模块视图接口
│       └── theme/             # M3 色板与主题
├── cmd/themecheck/            # 深/浅主题离屏像素校验工具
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
| Phase 3 | Gio D3D11 窗口、M3 色板、Lucide 图标、64px 导航 | ✅ 完成 |
| Phase 4 | 6 大模块 UI 对标 `index.html` | ✅ UI 已完成 |
| Phase 4 | 设置中心真实业务逻辑 | ✅ 已完成 |
| Phase 4 | 其他模块真实会话联调 | ⏳ MSSQL/Oracle/SSH 核心链路已实现，待真实环境完整联调；API 核心请求链路已完成 |
| Phase 4 | API 调试器核心功能 | ✅ 多 Tab、Params/Headers/Body/Auth、变量、发送/停止、响应分析、会话历史 |
| Phase 4 | 主题切换与全局外观设置 | ✅ 深色/浅色运行时切换、偏好持久化、组件语义色同步 |
| Phase 4 | SQL 查询编辑器增强 | ✅ 格式化、JSON 美化、补全、真彩语法高亮、结果网格交互 |
| Phase 4 | SSH 终端与 SFTP 核心实现 | ✅ VT/xterm、输入/复制/粘贴、SFTP 导航与传输、测试回显服务器 |
| Phase 4 | 启动与窗口兼容性诊断 | ✅ 首帧/GPU/窗口状态日志、Win7 白屏缓解、最大化工作区修正 |
| Phase 5 | Go 1.20 + `CGO_ENABLED=0` x64/x86 静态编译 | ✅ 编译验证通过 |
| Phase 5 | Windows 7 裸机运行测试 | ⏳ 待实体机/虚拟机执行 |

---

## 六、已完成功能明细

### 6.1 主窗口与导航

- 无边框 D3D11 窗口。
- 36dp 自绘标题栏。
- 标题栏 Logo 与文字左对齐、垂直居中。
- 窗口最小化 / 最大化 / 还原 / 关闭。
- 标题栏拖动窗口。
- 64dp Navigation Rail，6 个模块路由。
- 导航点击处理已提前到 Shell 布局前，切换后激活背景立即更新。
- 底部状态栏随模块切换更新。
- 启动阶段写入 `%APPDATA%\DBOpsStudio2026\startup.log`（失败时回退到 `%TEMP%`），记录首帧、GPU 上下文、交换链刷新和窗口状态，便于 Win7 白屏/卡顿定位。
- 本地目录选择链路启动时即创建 `%APPDATA%\DBOpsStudio2026\picker.log`，每行包含进程号与构建标记，记录设置按钮、后台任务、选择器子进程、STA/COM 初始化、原生对话框和结果回填阶段；实际首选路径同时写入 `startup.log`，无权限时回退到 `%TEMP%`。
- 首帧 GPU 提交完成前保持原生 HWND 隐藏，首次绘制使用应用深色底色，避免 D3D 初始化阶段露出白屏；最大化时按 monitor work area 计算客户区，避免覆盖任务栏。
- 当前窗口切换不再使用逐帧修改原生窗口矩形的动画路径，以避免 D3D11 `ResizeBuffers` 高频重建造成闪烁；动画与 Win7 裸机表现仍列入待验证。

### 6.2 设置中心（当前开发重点）

**数据分类**

- 数据库连接库：MSSQL / Oracle / MySQL（兼容 MariaDB）
- SSH 主机凭据
- API 环境变量
- 全局设置：应用级偏好（外观主题、编辑器和 SSH 下载路径）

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
- 新增派生语义色并替换散落在组件中的硬编码颜色：遮罩 `ScrimDialog` / `ScrimOverlay`、窗口按钮悬停 `HoverControl`、主色高亮 `PrimaryHighlight` / `PrimarySubtle` / `PrimarySelected`、编辑器表面 `EditorSurface`、文本选区 `TextSelection`、徽章 `Warning/Info Container` 配对色。
- material.Theme 调色板由 `theme.SyncMaterial` 在 Shell 每帧同步，编辑器默认文字 / 选区色随主题联动。
- SSH 终端内容区按终端惯例保持深色，周边框架随主题适配。

**全局设置 · SSH 下载路径**

- 全局设置树新增与“外观”“编辑器”“通用”同级的“SSH”节点，提供“下载路径”配置。
- 下载路径保存在 `%APPDATA%\DBOpsStudio2026\app_settings.json` 的 `ssh_download_path` 字段；为空时默认使用 `%USERPROFILE%\Downloads\DBOpsStudio`。
- 设置页使用与 SFTP 抽屉相同的 Windows 原生目录选择器；选择按钮在设置页布局前统一处理，选择器由独立 `DbOpsStudio.exe --dbops-folder-picker` 子进程承载，并在子进程内使用 STA 线程和置前处理，不绑定 Gio HWND，避免系统模态消息循环影响主窗口；选择结果回到 Gio 帧循环后回填，保存后会通知同进程 SSH 视图。程序启动和选择器子进程入口都会写入 `picker.log`，排查卡死时查看该文件最后一条阶段记录，并用 `startup.log` 的 `picker.log.path` 核对实际路径。

**全局设置 · 详情滚动布局**

- 外观、编辑器、通用和 SSH 详情子页统一使用 760dp 设计宽度；1180dp 默认窗口下按实际视口扩展，窄窗口保留设计宽度并由外层横向列表承载溢出，避免卡片和控件被挤压。
- 详情横向列表和页面纵向列表均使用 `material.Overlay`，滚动条贴在详情面板的最右侧和最下侧，不为滚动条额外缩小内容区域。
- Gio Material 滚动条仅在列表内容范围超过当前视口时绘制；内容未溢出时不显示横向或纵向滚动条。布局回归测试覆盖默认宽度、窄窗口、统一子项宽度和纵向溢出。

### 6.3 其他模块当前状态

| 模块 | UI | 业务逻辑 |
|---|---|---|
| SQL Server 跟踪 | ✅ 核心链路完成 | XEvent 配置与 RingBuffer、死锁解析、自身程序过滤、高级主机/程序/数据库过滤、自动滚屏、JSON/CSV/TRC 导出、详情复制；待真实 XEvent 会话完整联调 |
| Oracle 跟踪 | ✅ 核心链路完成 | V$SESSION/V$SQL 轮询、最近 SQL 补采、内部会话排除、本机别名匹配、阻塞树、Kill Session、DBMS_MONITOR Trace、DBMS_XPLAN、导出与诊断日志；待远程环境完整验证 |
| SQL 查询 | ✅ 核心链路完成 | 每 Tab 独占 `*sql.Conn`、异步执行/取消、多语句执行、Schema 树筛选与懒加载、MSSQL/Oracle/MySQL 作用域、结果集横向滚动/列宽调整/复制、SQL 补全/格式化/JSON 美化/真彩语法高亮 |
| API 调试 | ✅ 核心功能完成 | 多请求 Tab、API Profile 环境、Params/Headers、JSON/XML/Text/Form/Multipart Body、继承 Token/Bearer/Basic/API Key、变量替换、发送/停止、超时、重定向、响应 Pretty/Raw/Headers/Cookies/Timing/Request、复制、最近 50 条会话历史 |
| SSH 终端 | ✅ 对标原型 | 真实 SSH 连接（密码认证）、VT/xterm 终端仿真、键盘翻译、划词复制/右键粘贴、宏命令栏、SFTP 抽屉实数据导航、选中下载、递归目录下载、文件上传；待真实主机联调 |

### 6.3.1 SQL 查询的 MySQL / MariaDB 支持

- 设置中心可创建、编辑、测试和保存 MySQL / MariaDB 数据库资产；SQL 查询页的数据源选择器会显示引擎类型。
- 查询执行使用 `github.com/go-sql-driver/mysql`，支持默认端口 `3306`、`utf8mb4`、时间解析和当前数据库切换（`USE`）。
- 对象资源浏览器通过 `information_schema` 懒加载数据库、表、视图、函数和存储过程。MySQL 数据库直接作为作用域，不增加 MSSQL/Oracle 风格的 `dbo` 或 Schema 层。
- MySQL 标识符统一使用反引号并进行反引号转义，支持中文库名、表名等常见名称。
- 表和视图重命名生成 `RENAME TABLE`；存储过程执行生成 `CALL`；表、视图、函数和存储过程查看源码使用 `SHOW CREATE` 读取数据库返回的完整定义；表结构导出直接生成完整 `CREATE TABLE` 语句。
- MySQL 存储过程和函数重命名暂不自动重建，菜单会给出明确提示，避免无意丢失权限、注释或其他对象属性。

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
- API View 已接入窗口级 `SetInvalidate`，后台请求完成后可以及时刷新界面。
- API Body 编辑器正文、提示色、选区色改为随主题切换，JSON/XML 多行粘贴和编辑区域命中范围已修复。

核心模块文件：

- `internal/modules/api_client/model.go`：请求、响应、认证、耗时模型。
- `internal/modules/api_client/request_builder.go`：Params、Headers、Body、Auth 构建。
- `internal/modules/api_client/variables.go`：环境变量替换和敏感信息遮罩。
- `internal/modules/api_client/client.go`：共享 HTTP 客户端、取消、超时、重定向、httptrace、响应大小限制。
- `internal/modules/api_client/format.go`：JSON/XML/文本格式化、响应 Header/Cookie 展示。
- `internal/modules/api_client/view.go`：多 Tab 请求编辑、响应面板、会话历史和 Gio 布局。
- `internal/modules/api_client/client_test.go`：变量、JSON/XML 请求构建、真实 `httptest` 响应与耗时测试。

---

## 6.5 SSH 终端模块实现

### 架构分层

- `engine.go`：SSH 连接生命周期。拨号（8s 超时）→ 密码认证 → `RequestPty(xterm-256color)` → `Shell()` → 双向泵浦；输出经有界回调进入解析器；`Write/Resize` 并发安全（WindowChange 转发）；30s keepalive 探测掉线；状态机 Idle→Connecting→Connected→Closed 带原因文本。
- `term_parser.go`：VT/xterm 状态机。ESC / CSI / OSC / DCS-APC-PM 直通全覆盖，C0 控制字符在序列收集中照常执行；多字节 UTF-8 残余聚合（中文逐字节喂入不乱码）；未知序列安全吞掉。
- `terminal_grid.go` + `palette.go`：主屏 + 备用屏双缓冲、DECSTBM 滚动区、5000 行回滚、DECAWM 延迟换行、SGR 全量（16 色 Catppuccin 同源色板 + 256 色立方/灰阶公式 + 真彩色 + 加粗提亮/下划线/反显烘焙）、ED/EL/IL/DL/ICH/DCH/ECH、CPR 应答出口。
- `view.go`：连接状态机接线（SelectBox 选择即连、NodeChip ✕ 断开、连接按钮）、可配置等宽字体/字号渲染（同色 run 合并）、滚轮回看、主题适配的细竖线光标、SFTP 抽屉与传输进度。
- `sftp_engine.go`：SFTP 目录读取、文件/目录递归下载、文件上传、进度回调、取消检查和远端相对路径校验。
- `local_folder_windows.go` / `local_folder_stub.go`：Windows 原生文件/目录选择及非 Windows 平台降级实现；目录选择通过 `--dbops-folder-picker` 独立子进程运行，子进程内使用 STA 线程、不使用 Gio 窗口作为 Owner，并在创建后置前，避免阻塞或遮蔽 Gio 窗口帧循环。
- `term_input.go`：键盘翻译层（FocusFilter 接收 EditEvent 天然支持中文 IME；命名过滤器拦截功能键/Ctrl 组合；Ctrl+C 有选区复制优先否则 SIGINT）；划词松开自动复制；右键/Ctrl+V 粘贴（clipboard.ReadCmd + 括号粘贴模式包裹）；滚轮本地回看。

### 关键行为

- 宏命令栏：top / df -h / free -m / tail -f 一键发送；“快捷脚本”展开更多命令（sshd 状态、journalctl、ip a 等）。
- SFTP 抽屉：真实目录列表（目录优先排序、“..”上级、刷新），使用持久化 `widget.List` + Material 滚动条支持滚轮和拖拽滚动；单击只选中，双击目录进入，行悬停和选中状态有独立背景；⤢ 展开大视图铺满工作区。
- SFTP 大视图性能：展开/收起只切换本地布局状态并主动请求重绘，不触发远端 `ReadDir`；列表点击状态按远端路径懒加载，避免按目录总数创建交互控件；终端渲染先快照可见数据再进行文字布局，避免持续输出时长期占用共享锁。
- SSH/SFTP 诊断：大视图切换的开始与完成耗时写入 `%APPDATA%\DBOpsStudio2026\ssh-terminal.log`，仅在切换时记录，不在普通帧中写盘；若 `%APPDATA%` 不可写则回退到 `%TEMP%`。
- SFTP 文件操作：工具栏使用图标按钮并在悬停时显示名称，支持新建文件、新建文件夹、删除、重命名和下载选中；新建/重命名通过输入弹窗确认，删除通过确认弹窗确认，操作在后台执行并在完成后刷新当前目录。
- SFTP 本地路径：上传和下载共用一个输入框；填写本地文件路径可上传，填写本地目录可作为下载目标；旁边提供“选择文件”和“选择目录”两个原生选择按钮，Windows 使用无 CGO 的 `GetOpenFileNameW` / `SHBrowseForFolderW`，选择器在独立线程运行并通过帧循环回填结果，其他平台返回明确的暂不支持提示。
- SFTP 传输：工具栏提供“下载选中”，文件直接下载，目录使用 `Walk` 递归下载并保留所选目录层级；显示总进度并支持取消。上传保留为本地文件上传，明确拒绝本地目录。
- SFTP 下载目标：开始下载前自动创建不存在的本地目录；目标文件或目录已存在时自动追加 ` (1)`、` (2)` 等编号，避免覆盖已有内容，也避免 Windows 下覆盖正在运行的 `DbOpsStudio.exe`。
- SFTP 异步状态：目录加载按请求代际丢弃过期结果，通道只保留最新结果；传输进度合并为单槽位消息，完成消息带传输序号，避免高速传输结束后界面仍停留在“传输中”。
- 尺寸联动：按内容区度量行列数，网格 Resize 并节流转发 WindowChange 到远端。
- SSH 终端偏好：全局设置提供“终端字体”“终端字号”“终端背景主题”三个 SSH 子项；背景支持跟随主题、深色、浅色，默认跟随主题，切换后立即刷新终端网格和光标对比色。
- 断开提示：终端区居中提示卡 + 底部状态栏原因文本。

### 测试

测试覆盖解析器/网格、SSH 本地回显服务器、键盘/鼠标输入、SFTP 路径安全、目录结果队列、传输完成消息队列、终端设置回调、字号测量缓存失效和深浅背景色同步等场景；当前 `go1.20` 下全部通过。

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

---

## 八、构建与测试

### 8.1 构建环境

- Go 1.20.14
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
go test ./internal/...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
GOOS=windows GOARCH=386 CGO_ENABLED=0 go vet ./...
```

当前结果（2026-09-02）：`go1.20.14` 下 `go test ./... -count=1` 全部通过；`go vet ./...` 通过；x64/x86 构建通过。新增 SFTP 本地路径焦点/文本接收、文件/目录选择、下载目录自动创建/目标冲突改名、SSH 设置目录选择和原生选择器非阻塞、设置详情滚动溢出回归测试；本次全仓审查同时覆盖构建脚本、配置、终端/SFTP、设置、UI 组件和 gvcode 修改。

---

## 九、最新构建产物

| 文件 | 架构 | 大小 | SHA256 |
|---|---|---|---|
| `bin/DbOpsStudio.exe` | x64 | 30,923,264 字节 | `066278B03DF28B09FE9BCCE8D6C504F9F3A8312EA8B75F28D3CBD0D663825AE4` |
| `bin/DbOpsStudio-x86.exe` | x86 | 23,390,208 字节 | `C19E28746FAAC8DB309939DB6D81F246C2AB8404C94E1A105F6C41FEE6D90370` |

> 窗口标题末尾带构建标记（当前 `20260903a`），用于确认运行的是最新产物。程序文件名统一为 `DbOpsStudio`，构建产物使用 Windows GUI 子系统，不会额外弹出 CMD 窗口。

---

## 十、已知问题与 TODO

### 10.1 待联调

- MSSQL XEvent 临时会话的真实创建 / 销毁。
- Oracle V$SESSION 轮询与 10046 Trace 的真实数据库验证。
- SQL 查询模块真实执行、Schema 树真实加载已实现；仍需在 MSSQL/Oracle/MySQL/MariaDB 真实库验证权限、超大结果集、中文对象名、特殊字符标识符和不同字符集。
- API 模块真实业务接口联调；核心 HTTP 请求链路已完成，仍需使用实际环境验证鉴权、代理、自签名证书和大响应接口。
- SSH/SFTP 已完成引擎与仿真层并通过本地回显服务器端到端测试；待真实 Linux 主机联调（top/vim 全屏程序、CJK 输入、大文件传输）。
- 设置中心 Profile 与各模块 `SelectBox` 已接入；仍需验证新增/删除/改名 Profile 后各模块在运行中的边界状态。

### 10.2 UI 待完善

- API 请求收藏的加密持久化暂未实现；当前仅保留本次会话最近 50 条请求。
- API 脚本测试、OAuth 浏览器授权、WebSocket、GraphQL、gRPC、Postman Collection 暂未实现。
- SelectBox 已支持点击展开的覆盖层下拉菜单，并在点击外部区域时自动关闭；后续继续优化键盘导航和边界定位。
- DataGrid 已支持垂直虚拟列表、横向滚动、表头拖动列宽、单元格/整行复制；列排序、列筛选和分页尚未实现。
- SQL 编辑器已支持真彩语法高亮、补全、SQL/JSON 格式化和上下/左右滚动条；后续可继续优化大文本渲染和异步元数据刷新。
- 内置 JetBrains Mono / Segoe UI / CJK 字体资源尚未嵌入，当前依赖 Gio 系统字体扫描。
- SSH 终端：选区列宽按 rune 数近似（CJK 双宽字符选区边界有偏差）；终端暂无 256 色以外的真彩降级策略；SFTP 目录选择器仍需在 Windows 7 SP1 裸机验证显示层级与取消行为。

### 10.3 待验证

- Windows 7 SP1 x86/x64 裸机运行。
- D3D11 实际帧率、内存占用。
- Win7 D3D11 不支持或显卡驱动异常时的后端降级表现。
- 不同 DPI 缩放下的布局。
- 非管理员 / 低权限用户下的 `%APPDATA%` 写入。

---

## 十一、重要修复记录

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

---

## 十二、下一步开发建议

1. 在真实 MSSQL/Oracle 环境验证跟踪权限、过滤准确性、长时间滚屏和停止恢复。
2. 使用真实接口联调 API 调试器，重点验证鉴权、代理、自签名证书、重定向和大响应；按需增加请求收藏的 AES-GCM 加密持久化。
3. 在真实 Linux 主机联调 SSH/SFTP（全屏程序、CJK 输入、大文件传输和断线重连）。
4. 补齐字体资源嵌入，继续验证不同 DPI 与高对比度主题布局。
5. 在 Windows 7 SP1 x86/x64 虚拟机执行启动、最大化/还原、D3D11 后端和任务栏边界验证。

---

*本文档由当前代码与构建结果生成，后续开发应持续同步更新。*
