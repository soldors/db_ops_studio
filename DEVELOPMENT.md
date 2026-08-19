# DB & Ops Studio 2026 — 开发进度与实现文档

> 文档版本：0.6  
> 更新日期：2026-08-17  
> 关联文档：`/doc/AGENT.md`（唯一权威开发规范）、`/doc/index.html`（UI 高保真原型）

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
│   ├── studio.exe             # x64 GUI 产物
│   └── studio-x86.exe         # x86 GUI 产物
├── cmd/studio/main.go         # 程序入口、Gio 窗口循环、窗口动作
├── internal/
│   ├── config/
│   │   ├── cipher.go          # AES-256-GCM 加解密、主密钥管理
│   │   ├── paths.go           # %APPDATA%\DBOpsStudio2026 路径
│   │   ├── profile.go         # 连接 Profile 数据模型与加密存储
│   │   └── cipher_test.go
│   ├── db/history.go          # SQLite 历史记录引擎（schema 已定义）
│   ├── modules/
│   │   ├── mssql_profiler/    # XEvents 配置、无锁 RingBuffer、死锁解析、视图
│   │   ├── oracle_profiler/   # V$SESSION 轮询、阻塞树、10046/Kill、视图
│   │   ├── sql_query/         # 独占连接执行器、Schema 树、查询视图
│   │   ├── api_client/        # httptrace 计时、环境变量注入、API 视图
│   │   ├── ssh_terminal/      # 字符网格缓冲区、SFTP 引擎、终端视图
│   │   └── settings/          # 设置中心（已完整实现 CRUD）
│   └── ui/
│       ├── components/        # 通用组件库
│       ├── icons/             # Lucide 矢量图标
│       ├── layout/            # 主窗口壳、导航路由、6 模块视图接口
│       └── theme/             # M3 色板与主题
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
| Phase 4 | 其他 5 个模块真实会话联调 | ⏳ 引擎骨架已就绪，待测试环境 |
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

### 6.2 设置中心（当前开发重点）

**数据分类**

- 数据库连接库：MSSQL / Oracle
- SSH 主机凭据
- API 环境变量

**CRUD**

- 新建：根据当前 Tab 创建默认 Profile
- 编辑：点击左侧列表行，表单加载该 Profile
- 保存：校验并加密写入 `app_config.enc`
- 删除：从加密存储中移除

**持久化**

- 首次运行自动创建：
  - `%APPDATA%\DBOpsStudio2026\app_config.key`（32 字节主密钥，0600）
  - `%APPDATA%\DBOpsStudio2026\app_config.enc`（AES-256-GCM 加密后的 Profile JSON）
- 首次运行无配置时写入 7 个示例资产。

**测试连接**

- MSSQL：`go-mssqldb` + `PingContext`
- Oracle：`go-ora/v2` + `PingContext`
- SSH：`x/crypto/ssh`，3 秒超时
- API：HTTP GET + Bearer Token + 自签名证书跳过
- 超时：4 秒

**交互反馈**

- Tab 数量实时刷新。
- 新建后列表自动滚动到新行。
- 状态区显示保存 / 测试结果。

### 6.3 其他模块当前状态

| 模块 | UI | 业务逻辑 |
|---|---|---|
| SQL Server 跟踪 | ✅ 对标原型 | XEvent 配置结构、50,000 条 SPSC 无锁 RingBuffer、死锁 XML 解析器；真实 XEvent 会话创建待联调 |
| Oracle 跟踪 | ✅ 对标原型 | V$SESSION 查询、阻塞树推导、Kill Session、10046 Trace 方法；真实轮询待联调 |
| SQL 查询 | ✅ 对标原型 | 每 Tab 独占 `*sql.Conn`、`context.WithCancel`、Schema 树模型、结果集模型 |
| API 调试 | ✅ 对标原型 | `httptrace` DNS/TCP/TLS/TTFB/Download 计时、环境变量替换、InsecureSkipVerify |
| SSH 终端 | ✅ 对标原型 | 字符网格缓冲区、SFTP 引擎（List/Upload/Download）、快捷命令栏、SFTP 抽屉 |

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

- `bin/studio.exe`：Windows x64
- `bin/studio-x86.exe`：Windows x86

### 8.3 验证命令

```bash
go test ./internal/...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
GOOS=windows GOARCH=386 CGO_ENABLED=0 go vet ./...
```

当前结果：全部通过。

---

## 九、最新构建产物

| 文件 | 架构 | 大小 | SHA256 |
|---|---|---|---|
| `bin/studio.exe` | x64 | 28,482,048 字节 | `cc8fed26e1b577cdc4b3b48e0f4f29ac3dd741307a6a1463d962dc4b8c6e35fb` |
| `bin/studio-x86.exe` | x86 | 21,150,208 字节 | `e83f0df0c8bf4ea0f70dec6c2cf4e32c64b486d1d312c66a72937bdb38a099c0` |

---

## 十、已知问题与 TODO

### 10.1 待联调

- MSSQL XEvent 临时会话的真实创建 / 销毁。
- Oracle V$SESSION 轮询与 10046 Trace 的真实数据库验证。
- SQL 查询模块真实执行、Schema 树真实加载。
- API 模块真实请求联调。
- SSH/SFTP 真实主机联调。
- 设置中心 Profile 与顶部各模块 `SelectBox` 的数据源绑定。

### 10.2 UI 待完善

- SelectBox 目前为点击循环切换，Popup 下拉菜单待实现。
- DataGrid 垂直虚拟滚动已修复；横向滚动待实现。
- SelectBox 已改为下拉覆盖层菜单，不再挤动下方字段。
- SQL 编辑器暂无语法高亮；查询为同步执行，后续可改为异步 + 取消。
- 内置 JetBrains Mono / Segoe UI / CJK 字体资源尚未嵌入，当前依赖 Gio 系统字体扫描。
- SFTP 抽屉文件列表为示例数据，尚未接 SFTP List。

### 10.3 待验证

- Windows 7 SP1 x86/x64 裸机运行。
- D3D11 实际帧率、内存占用。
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

---

## 十二、下一步开发建议

1. 将设置中心的 Profile 接入 6 大模块顶部 `SelectBox`。
2. 完善 SQL 查询模块的真实执行、结果集加载与取消。
3. 联调 MSSQL XEvent 抓取与无锁 RingBuffer 到 DataGrid 的实时刷新。
4. 联调 Oracle V$SESSION 轮询与阻塞树。
5. 联调 SSH/SFTP。
6. 补齐字体资源嵌入。
7. 在 Windows 7 虚拟机执行最终兼容性验证。

---

*本文档由当前代码与构建结果生成，后续开发应持续同步更新。*
