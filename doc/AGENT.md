# DB & Ops Studio - 全功能一体化架构与开发规范指南 (AGENT.md)

本文件是 **DB & Ops Studio 2026** 的唯一权威开发指导文档。当前进度、实现明细与构建记录见 `doc/DEVELOPMENT.md`。所有承接本项目的 AI Agent 或开发者，必须严格遵守本文件定义的架构红线、UI 规范与实现细节。

---

## 一、 技术红线与运行约束 (Technical Constraints)

1. **单文件零依赖 (Zero Dependency & Portable)**：
   * 编译产物必须为单一可执行文件（`.exe`），运行体积控制在 **20MB~35MB** 左右。
   * 严禁依赖外部 C++ Runtime (MSVCRT/VCRedist)、Oracle Client (OCI / Instant Client) 或 Python/Node 环境。
2. **纯 Go 编译环境**：
   * 编译参数强制使用：`CGO_ENABLED=0`。
   * 所有数据库驱动、SSH/SFTP 协议栈、加解密算法、本地存储引擎均必须为 **100% 纯 Go (Pure Go)** 实现。
3. **系统兼容性基线**：
   * 原生兼容 **Windows 7 SP1 (x86/x64) 至 Windows 11 / Windows Server 全系列**。
   * 构建工具链锁定 **Go 1.20.x**（Go 1.21+ 不再保证 Windows 7 运行支持）。
   * GUI 依赖锁定 **gioui.org v0.6.0**（v0.7+ 要求 go 1.21 工具链，无法满足 Win7 基线）。
4. **GUI 渲染引擎**：
   * 必须基于 **Gio GUI (gioui.org)**，启用 Windows 原生 Direct3D 11 硬件加速管线自绘。
5. **数据存储目录**：
   * 所有配置文件、加密凭据、查询与 API 历史记录必须保存在用户漫游目录 `%APPDATA%\DBOpsStudio2026\`。

---

## 二、 界面视觉与交互规范 (UI & Interaction Specs)

### 2.1 整体布局与组件规范
* **设计语言**：Dark Ops（暗色）/ Slate Pro（浅色）双主题高信息密度桌面体系，1:1 对齐 `doc/db_ops_studio_complete_suite.html`；Desktop Compact 密度（按钮 26~30dp、表格数据行 24~28dp）。旧版 Material Design 3 泛紫体系已作废，禁止回流。
* **图标规范**：严格使用 **Lucide 风格极细几何矢量线框图标**（24x24 视口、1.75px 描边、Round 端点），**严禁使用彩色系统 Emoji**。
* **顶部标题栏 (40dp)**：无边框原生感窗口控制栏，`ColorSurfaceContainerLow` 铺底 + 底边 1px `ColorOutlineVariant` 细线，包含项目标题与极简 Windows 三键（最小化、最大化、关闭）。
* **侧边导航 (52dp)**：紧凑 Navigation Rail，8 个图标入口（首页、SQL Server 跟踪、Oracle 跟踪、SQL 查询、API 调试、SSH 终端、格式化、底部独立的配置中心）。
* **分区语言**：平面色带 + 1px 细线（`components.Band` / `components.FillRect`），不做卡片堆叠；卡片只留给 KPI 卡、模态弹窗与下拉浮层。
* **数值列**：耗时/IO 类列必须用 `components.HeatCell` 行内热力条 + 等宽数字对齐（`tabular-nums`），量程固定不随结果集跳动。
* **选择器组件 (Iconized Select Box)**：所有模块顶部的数据源/环境选择器统一采用 `[ 前缀矢量图标 + 实例名称 + 下拉三角箭头 ]` 规范。

### 2.2 色板映射 (Go `theme` 常量基准)

权威取值与原型 Tailwind 类对照见 `doc/DEVELOPMENT.md` 第 3.1 / 3.2 / 3.3 节；代码定义在
`internal/ui/theme/palette.go`（`DarkPalette()` / `LightPalette()`）与 `colors.go`（当前主题别名）。
深色关键值摘录：

```go
package theme

// Dark Ops 深色基准；浅色 Slate Pro 见 DEVELOPMENT.md 3.2。
// 实际代码通过 Palette 结构体字段 + 运行时别名取值，不在包级变量里硬写十六进制。
var (
    ColorSurface                 = DarkPalette().Surface                 // #08090D 窗口最底
    ColorSurfaceContainerLow     = DarkPalette().SurfaceContainerLow     // #0B0C12 标题栏/导航/工具栏
    ColorSurfaceContainer        = DarkPalette().SurfaceContainer        // #12141C 卡片/表格/执行条
    ColorSurfaceContainerHigh    = DarkPalette().SurfaceContainerHigh    // #181B26 表头/悬浮行
    ColorSurfaceContainerHighest = DarkPalette().SurfaceContainerHighest // #1F2430 嵌套浮层
    ColorPrimary                 = DarkPalette().Primary                 // #3B82F6 品牌蓝
    ColorPrimarySolid            = DarkPalette().PrimarySolid            // #2563EB 实心按钮（白字 5.2:1）
    ColorOutline                 = DarkPalette().Outline                 // #475569 弱化文字
    ColorOutlineVariant          = DarkPalette().OutlineVariant          // #202636 1px 细线
    ColorBorderLight             = DarkPalette().BorderLight             // #2A3247 聚焦边框
    ColorOnSurface               = DarkPalette().OnSurface               // #F1F5F9 正文
    ColorOnSurfaceVariant        = DarkPalette().OnSurfaceVariant        // #94A3B8 次要/表头
    ColorSuccess                 = DarkPalette().Success                 // #10B981 正常/监听中
    ColorWarning                 = DarkPalette().Warning                 // #F59E0B 慢查询
    ColorError                   = DarkPalette().Error                   // #EF4444 错误/死锁
    ColorInfo                    = DarkPalette().Info                    // #38BDF8 提示/链接
)
```

尺寸、字号、圆角与描边一律引用 `internal/ui/theme/size.go` 的常量；视图代码里不得出现裸
`unit.Dp` 字面量或硬编码色值。任何界面改动都必须跑 `go run ./cmd/themecheck`（24 项像素断言）
与 `go test ./internal/...`。

---

## 三、 标准工程目录结构 (Standard Project Layout)

```
db_ops_studio/
├── cmd/
│   └── studio/
│       └── main.go                 # 程序入口、Gio 窗口循环、事件调度
├── internal/
│   ├── config/                     # 配置中心、凭据管理、AES-256 加解密
│   │   ├── cipher.go
│   │   ├── paths.go                # %APPDATA% 路径计算
│   │   └── profile.go
│   ├── db/                         # 本地 SQLite/Bbolt 历史记录引擎 (Pure Go)
│   │   └── history.go
│   ├── modules/                    # 6 大核心业务模块
│   │   ├── mssql_profiler/         # 模块 1: SQL Server XEvents 实时跟踪
│   │   │   ├── engine.go
│   │   │   ├── deadlock.go         # 死锁 XML 解析与关系图渲染
│   │   │   └── view.go
│   │   ├── oracle_profiler/        # 模块 2: Oracle 动态视图与会话性能
│   │   │   ├── engine.go
│   │   │   ├── blocker.go          # 锁阻塞链推导
│   │   │   └── view.go
│   │   ├── sql_query/              # 模块 3: 通用 SQL 查询与分析器
│   │   │   ├── schema_tree.go      # 延迟加载对象树
│   │   │   ├── executor.go
│   │   │   └── view.go
│   │   ├── api_client/             # 模块 4: REST API 调试器
│   │   │   ├── client.go           # 基于 net/http + httptrace
│   │   │   └── view.go
│   │   ├── ssh_terminal/           # 模块 5: SSH 终端与 SFTP 抽屉
│   │   │   ├── terminal_grid.go    # 字符网格缓冲区
│   │   │   ├── sftp_engine.go
│   │   │   └── view.go
│   │   └── settings/               # 模块 6: 全局连接与环境配置中心
│   │       └── view.go
│   └── ui/                         # UI 基础架构与通用组件库
│       ├── components/             # 通用组件 (IconizedSelect, DataGrid, Chip, Drawer)
│       ├── icons/                  # 纯矢量 Lucide SVG 绘图指令
│       ├── layout/                 # 顶栏、Navigation Rail、底部状态栏骨架
│       └── theme/                  # Dark Ops / Slate Pro 色板与密度、字号令牌
├── assets/                         # 字体资源 (内置 JetBrains Mono / Segoe UI)
├── go.mod
└── go.sum
```

---

## 四、 6 大核心功能模块实现细节

### 4.1 SQL Server 实时跟踪 (MSSQL Profiler)

- **核心驱动**：`github.com/microsoft/go-mssqldb` (纯 Go，TDS 协议)。
- **抓取模式**：全面采用 **模式 A: Extended Events (XEvents)**。
- **服务端会话**：自动在服务端创建带 `ring_buffer` 内存目标的临时会话，监听 `sql_batch_completed`, `rpc_completed`, `xml_deadlock_report`。
- **Action 必带字段**：`client_hostname` (客户端主机), `client_app_name`, `session_id`, `database_name`。
- **客户端缓冲**：内置无锁环形队列（RingBuffer，容量 50,000 条），节流 30 FPS 刷新 Gio 视口。
- **死锁可视化**：解析 `xml_deadlock_report`，提取 Victim 与 Survivor 节点，在底部自绘简易关系图（卡片 + 锁等待实线箭头）。

### 4.2 Oracle 性能与会话跟踪 (Oracle Profiler)

- **核心驱动**：`github.com/sijms/go-ora/v2` (纯 Go，完全免除 Oracle Client / OCI 依赖)。
- **采集机制**：后台 Goroutine 1 秒轮询 `V$SESSION`, `V$PROCESS`, `V$SQL`, `V$SQL_BIND_CAPTURE`。
- **过滤机制**：默认自动获取本机主机名 (`os.Hostname()`) 并追加 `WHERE machine = :local_host`，支持一键切换为全局全库监听。
- **锁表与 10046**：根据 `BLOCKING_SESSION` 构建阻塞树；提供 Kill Session 与 10046 Trace 开关。

### 4.3 SQL 查询分析器 (Multi-Dialect Query Studio)

- **执行模型**：每个查询 Tab 独占一个 `*sql.Conn`，注入 `context.WithCancel` 支持毫秒级安全中止查询。
- **Schema 树**：异步延迟加载（Lazy Loading）表/视图/存储过程，双击直接插入光标处。
- **DataGrid**：基于 Gio `layout.List` 仅渲染可见区域；结果集设为只读模式；大字段（CLOB/JSON）点击滑出独立文本查看抽屉。

### 4.3.1 MySQL / MariaDB 查询支持

- 设置中心使用 `github.com/go-sql-driver/mysql`，默认端口为 `3306`，连接参数启用 `utf8mb4` 与时间解析。
- SQL 查询页支持 MySQL/MariaDB 连接、异步多语句执行、`USE` 数据库切换和反引号标识符转义。
- 对象资源浏览器通过 `information_schema` 懒加载数据库、表、视图、函数和存储过程；MySQL 数据库直接作为对象作用域，不额外显示 `dbo`/Schema 层。
- 表/视图重命名使用 `RENAME TABLE`；存储过程执行使用 `CALL`；表、视图、函数和存储过程源码使用 `SHOW CREATE` 获取完整定义；表结构导出直接生成 `CREATE TABLE` 语句。
- MySQL 存储过程和函数没有安全的通用直接重命名语句，当前重命名操作明确提示不支持，避免自动重建造成数据或权限风险。

### 4.4 REST API 调试工具

- **底层栈**：基于 Go 标准库 `net/http` 与 `net/http/httptrace`，默认开启 `InsecureSkipVerify: true` 适配内网自签名证书。
- **环境注入**：请求发送前自动正则替换 `{{BASE_URL}}` 与 `{{TOKEN}}`。
- **性能瀑布流**：精确输出 DNS、TCP 连接、TLS 握手、TTFB 及下载阶段耗时。

### 4.5 SSH 终端与 SFTP 抽屉

- **底层栈**：`golang.org/x/crypto/ssh` + `github.com/pkg/sftp`。
- **终端体验 (对标 Xshell)**：
  - 支持划词自动复制到剪贴板，右键单击直接粘贴。
  - 底部集成快速宏命令栏（`top`, `df -h`, `free -m`, `tail -f`）。
  - 终端字体、字号和背景模式由“全局设置 → SSH”统一配置；字体默认 Consolas、字号默认 13sp，背景默认跟随主题，也可固定为 MD3 深色或浅色终端。
  - 终端卡片背景和默认文字色按当前背景模式渲染；主题切换时同步 follow 模式下的已有默认文本，ANSI 明确设置的彩色输出保持不变；光标使用终端正文色，确保浅色背景下仍可见。
- **SFTP 架构**：默认在终端右侧提供 320px 侧边抽屉；右上角提供 `[ ⤢ 展开大视图 ]` 按钮可一键铺满工作区进行大批量文件管理。
- **SFTP 文件操作**：目录列表支持单击选中、双击进入目录；工具栏提供图标化的新建文件、新建文件夹、删除、重命名和下载选中操作，鼠标悬停显示名称；新建/重命名使用输入弹窗，删除使用确认弹窗，远端操作完成后刷新当前目录。
- **SFTP 下载路径**：全局设置提供与外观、编辑器、通用同级的 `SSH -> 下载路径`，默认使用 `%USERPROFILE%\Downloads\DBOpsStudio`；“下载选中”始终使用全局设置同步的下载目录，不读取同时用于上传的本地路径输入框。下载目录不存在时自动创建，目标重名时追加编号，避免覆盖已有文件或正在运行的程序。Windows 原生目录选择器由独立的 `DbOpsStudio.exe --dbops-folder-picker` 子进程承载，并在子进程内使用 STA 线程与置前处理，不绑定 Gio HWND，避免系统模态消息循环影响主界面；选择链路和设置节点切换阶段日志写入 `%APPDATA%\DBOpsStudio2026\picker.log`，实际路径以 `startup.log` 的 `picker.log.path` 为准。

### 4.6 配置中心与用户目录安全存储

- **存储路径**：`filepath.Join(os.UserConfigDir(), "DBOpsStudio2026")`（即 `%APPDATA%\DBOpsStudio2026\`）。
- **凭据加密**：所有密码使用 AES-256-GCM 加密后存入 `app_config.enc`。
- **历史与收藏**：使用纯 Go SQLite (`modernc.org/sqlite`) 驱动管理 `history.db`。
- **设置中心已实现**：数据库 / SSH / API 三类资产的新建、编辑、删除、列表选择；保存时加密写入 `app_config.enc`；支持 MSSQL / Oracle / MySQL（兼容 MariaDB）/ SSH / HTTP 测试连接（4 秒超时）；全局设置保存外观、编辑器、SSH 终端字体/字号/背景和下载路径到 `app_settings.json`。首次运行不自动写入示例资产。

---

## 五、 依赖库基线 (go.mod)

```go
module db_ops_studio

go 1.20

require (
    gioui.org v0.6.0                           // GUI 渲染引擎 (Win7 兼容：Go 1.20 工具链)
    github.com/microsoft/go-mssqldb v1.7.2     // 纯 Go MSSQL 驱动 (TDS)
    github.com/sijms/go-ora/v2 v2.8.19         // 纯 Go Oracle 驱动
    github.com/go-sql-driver/mysql v1.8.1      // 纯 Go MySQL/MariaDB 驱动
    golang.org/x/crypto v0.26.0                // 纯 Go SSH 协议栈
    github.com/pkg/sftp v1.13.6                // 纯 Go SFTP 协议栈
    modernc.org/sqlite v1.31.1                 // 纯 Go SQLite (零 CGO)
)
```

---

## 六、 前端 UI 高保真原型参考 (Prototype HTML Source)

- **Agent 视觉还原指导**：当前唯一视觉基准是 `doc/db_ops_studio_complete_suite.html`（Dark Ops / Slate Pro），其 9 个 `view-*` 分区中 8 个已 1:1 映射为 Gio 布局（`view-bench` 集群态势大盘无对应模块，按约定搁置），逐分区对照见 `doc/DEVELOPMENT.md` 第 6.7 节。
- `doc/index.html`（MD3 泛紫原型）、`doc/fluent2.html`、`doc/vscode.html`（风格探索原型）仅作历史留档，不得再作为实现依据。
- 布局落地只允许通过 `components.Band` / `Background` / `FillRect` / `VCenterLeft` 与 `theme` 常量表达；新增分区先补 token，再写视图。

---

## 七、 交付与执行路线图 (Action Checklist)

- [x] Phase 1: 初始化工程目录与 go.mod。
- [x] Phase 2: 实现 `%APPDATA%\DBOpsStudio2026\` 安全路径检测与 AES-256 加解密存储层。（`go test ./internal/config` 已通过）
- [x] Phase 3: 初始化 Gio D3D11 窗口、Lucide 矢量图标与侧边导航路由（色板与导航宽度已在 Phase 6 换成 Dark Ops token + 52dp）。
- [x] Phase 4: 6 大模块的 Gio UI 已落地；纯 Go 业务逻辑骨架已完成（真实 DB/SSH 会话联调仍需测试环境）。
- [x] Phase 5: 已改用 Go 1.20.14 工具链，`CGO_ENABLED=0` Windows x64/x86 静态编译通过；交付文件名为 `DbOpsStudio.exe` / `DbOpsStudio-x86.exe`，并使用 `-H windowsgui` 隐藏控制台窗口；Windows 7 裸机运行测试需在实体机/虚拟机执行。
- [x] Phase 6（仅 UI 重构副本 `db_ops_studio_ui`）: 按 `doc/db_ops_studio_complete_suite.html` 完成 Dark Ops / Slate Pro 换肤，业务逻辑零侵入；`go test ./internal/...`、x64/x86 `go vet`、`cmd/themecheck` 24 项像素断言全绿。
- [ ] Phase 6 收尾: Windows 7 SP1 裸机视觉与密度验收 → 按 `doc/DEVELOPMENT.md` 第〇节的回并流程同步基线；验收前基线代码与产物不动。
