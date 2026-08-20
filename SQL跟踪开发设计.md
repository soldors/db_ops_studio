# SQL Server XEvents 跟踪工作台

## 系统设计

跟踪模块分为三层：

1. `engine.go`：使用 `go-mssqldb` 建立独立 TDS 连接，创建服务端 XEvents 临时会话，从 `ring_buffer`（可选 `event_file`）按 30 FPS 批量读取并解码 XML。服务端只保留最新事件，客户端通过事件去重表避免 ring buffer 每次全量读取造成重复。
2. `filter.go`：对主机、程序、数据库、全文搜索、错误、死锁、慢查询、逻辑读、写操作、RPC、事务和 DDL 做组合过滤。UI 列表最多保留 10,000 条，暂停只冻结视图，不阻塞采集。
3. `view.go` / `components.DataGrid`：按 `SQL跟踪.html` 映射顶部工具栏、三组快筛、虚拟事件表和底部详情 Tab。后台事件通过互斥保护的 pending 队列交给 Gio 帧消费，事件到达只触发 `Invalidate`，不在采集 goroutine 中改 UI。

## XEvents DDL

DDL 由 `BuildXEventSessionDDL` 生成，默认会话名为 `DBOpsStudio_Trace`，监听：

- `sql_batch_completed`
- `rpc_completed`
- `error_reported`
- `xml_deadlock_report`

默认目标为 `package0.ring_buffer`，包含 `client_hostname`、`client_app_name`、`database_name`、`session_id`、`username` 和 `sql_text` actions，使用 `ALLOW_SINGLE_EVENT_LOSS`、3 秒 dispatch latency 和有限内存，适合本地联调。停止时使用 `ALTER EVENT SESSION ... STATE = STOP` 后 `DROP EVENT SESSION` 清理临时会话。

生成的 SQL 结构如下（实际名称和容量由 Go 参数填充）：

```sql
IF EXISTS (SELECT 1 FROM sys.server_event_sessions WHERE name = N'DBOpsStudio_Trace')
BEGIN
    IF EXISTS (SELECT 1 FROM sys.dm_xe_sessions WHERE name = N'DBOpsStudio_Trace')
        ALTER EVENT SESSION [DBOpsStudio_Trace] ON SERVER STATE = STOP;
    DROP EVENT SESSION [DBOpsStudio_Trace] ON SERVER;
END;
CREATE EVENT SESSION [DBOpsStudio_Trace] ON SERVER
ADD EVENT sqlserver.sql_batch_completed(ACTION (...)),
ADD EVENT sqlserver.rpc_completed(ACTION (...)),
ADD EVENT sqlserver.error_reported(ACTION (...)),
ADD EVENT sqlserver.xml_deadlock_report
ADD TARGET package0.ring_buffer(SET max_memory = 1024, max_events_limit = 50000)
WITH (MAX_MEMORY = 1024 KB,
      EVENT_RETENTION_MODE = ALLOW_SINGLE_EVENT_LOSS,
      MAX_DISPATCH_LATENCY = 3 SECONDS,
      TRACK_CAUSALITY = ON,
      STARTUP_STATE = OFF);
ALTER EVENT SESSION [DBOpsStudio_Trace] ON SERVER STATE = START;
```

会话名采用严格标识符校验；不符合 `[A-Za-z_][A-Za-z0-9_@$#-]{0,127}` 的值会回退为默认名称，连接配置不会直接成为可执行 SQL。

## 关键代码入口

- `internal/modules/mssql_profiler/engine.go`：连接、DDL、启动/停止、ring_buffer/event_file 读取、XML 解析。
- `internal/modules/mssql_profiler/filter.go`：组合过滤和状态徽章分类。
- `internal/modules/mssql_profiler/export.go`：JSON、CSV、可移植文本 TRC 导出。
- `internal/modules/mssql_profiler/view.go`：Gio 原型界面、事件表、详情面板和后台事件接入。

当前构建基线仍遵循项目约定：Go 1.20、`CGO_ENABLED=0`、Gio 0.6.0，以保持 Windows 7 SP1 x86/x64 兼容。
