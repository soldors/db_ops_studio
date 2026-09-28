package sql_query

import (
	"context"
	"database/sql"
	"regexp"
	"strconv"
	"strings"

	"db_ops_studio/internal/config"
)

// 能力表（§6.21.15 ②）：`dialect` → `serverVersion` → `privilege` 三级分开，本文件管前两级。
//
// 第三级（权限）**刻意不在这里**：按 §6.21.9 已拍的两段式，二期只走"查询失败 ⇒ 该节点
// 标读不了"这条被动路径，不主动探权限。
//
// 版次口径（拍板 ②）：**探测不到就按"未知版本"档**，而未知档取**今天的现状**——
// 也就是"不因为版本而少给任何东西"，并在界面上说明"无法识别服务端版本"。反过来
// （未知就当老版本、把入口藏掉）会让一台正常的服务器凭空少功能，而用户无从知道为什么。

// ServerInfo 是一次版本探测的结果。Major==0 表示**未知**（没探到 / 探到了看不懂）。
type ServerInfo struct {
	Family config.ProfileType
	Major  int
}

// 能力名。用常量而不是裸字符串：它们会被菜单过滤、装载器分档与闸门三处引用。
const (
	// capRoutineCategories 是对象树「函数／过程」两档分类能不能靠 prokind 列取数。
	// PG 11 才有 prokind（`postgres.go` 那行注释里一直写着），11 以下要换 proisagg/proiswindow。
	capRoutineCategories = "object_tree_routines"
	// capLoadMore 是分页取数（OFFSET/FETCH 或 LIMIT ... OFFSET）能不能用。
	// MSSQL 2012+（11）、Oracle 12c+（12）；MySQL 与 PG 一直有。
	capLoadMore = "load_more"
	// capDeclarativePartitions 是声明式分区（PG 10 起：`pg_class.relispartition` 与
	// `PARTITION BY`）。9.x 上 `pg_inherits` 装的是**老式继承**的子表，不是分区，
	// 所以那一档不发查询（见 schema_table_partitions.go）。
	capDeclarativePartitions = "declarative_partitions"
	// capProcedureOutParams 是过程能不能带 OUT 形参（PG 14 才允许，见 §6.20.18）。
	capProcedureOutParams = "procedure_out_params"
	// capSequenceSource 是「序列的源码」那一读读不读得出——PG 侧它等于"`pg_sequence`
	// 这张目录在不在"（10 起才有；9.x 的序列参数散在 `pg_class.reloptions` 那个文本数组里，
	// 翻法完全不同，本批不做）。MSSQL 不需要这一档：2008/2008R2 根本没有序列对象，
	// 树上那一层本身就取不到，读源码的入口也就点不出来。
	capSequenceSource = "sequence_source"
)

// serverVersionQueries 交回某家的探测语句，**按可用性从好到差排列**：第一条失败（多半是
// 权限）就试第二条，全失败返回未知。Oracle 要两条是这个原因：`v$instance` 要额外授权，
// 而 `product_component_version` 一般公开可读。
func serverVersionQueries(typ config.ProfileType) []string {
	switch typ {
	case config.ProfileMSSQL:
		return []string{"SELECT CAST(SERVERPROPERTY('ProductMajorVersion') AS int)"}
	case config.ProfileMySQL:
		return []string{"SELECT VERSION()"}
	case config.ProfilePostgres:
		// server_version_num：major*10000 + minor（15.3 → 150003；9.6.3 → 90603）。
		return []string{"SHOW server_version_num"}
	case config.ProfileOracle:
		return []string{
			"SELECT version FROM v$instance",
			"SELECT version FROM product_component_version WHERE product LIKE 'Oracle Database%'",
		}
	default:
		return nil
	}
}

var serverVersionNumber = regexp.MustCompile(`\d+(?:\.\d+)+`)

// parseServerMajor 把各家探测语句交回的串翻成「大版本号」。翻不出来返回 0（未知），
// **不猜**：猜错比不知道更坏（拿错档位就会在不支持的服务器上发不认的语法）。
func parseServerMajor(typ config.ProfileType, raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	switch typ {
	case config.ProfileMSSQL:
		// SERVERPROPERTY 已经 CAST 成 int，但驱动可能把 int 交回来的是字符串。
		major, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil {
			return 0
		}
		return major
	case config.ProfilePostgres:
		// PG 的两种形态都见过：`SHOW server_version_num` 回 150003（6 位），
		// 有些旧路径回 "15.3"。按 6 位整档判，认不出就用点分串的第一段。
		if n, err := strconv.Atoi(raw); err == nil {
			if n >= 100000 { // 10 及以后是 major*10000+minor
				return n / 10000
			}
			if n >= 70000 { // 9.x：90603 → 9
				return n / 10000
			}
			return 0
		}
		return firstVersionComponent(raw)
	case config.ProfileMySQL:
		// **MariaDB 的有坑**：它有时回 "5.5.5-10.4.11-MariaDB"（前导 5.5.5 是兼容前缀），
		// 拿第一段会当成 MySQL 5。所以串里出现 MariaDB 时取**最后一段**版本号。
		if strings.Contains(strings.ToLower(raw), "mariadb") {
			all := serverVersionNumber.FindAllString(raw, -1)
			if len(all) == 0 {
				return 0
			}
			return firstVersionComponent(all[len(all)-1])
		}
		return firstVersionComponent(raw)
	case config.ProfileOracle:
		// "19.0.0.0.0" / "12.2.0.1.0" / "11.2.0.4.0"
		return firstVersionComponent(raw)
	default:
		return 0
	}
}

// firstVersionComponent 取串里第一个 `a.b[.c…]` 的第一段。
func firstVersionComponent(raw string) int {
	token := serverVersionNumber.FindString(raw)
	if token == "" {
		return 0
	}
	head := token
	if dot := strings.IndexByte(head, '.'); dot > 0 {
		head = head[:dot]
	}
	major, err := strconv.Atoi(head)
	if err != nil || major <= 0 {
		return 0
	}
	return major
}

// detectServerInfo 逐条试探测语句；全失败返回 Family 已填、Major==0 的"未知"。
// 它跑在**加载协程**里（不是 UI 线程），一次往返。
func detectServerInfo(ctx context.Context, conn *sql.Conn, typ config.ProfileType) ServerInfo {
	info := ServerInfo{Family: typ}
	if conn == nil {
		return info
	}
	for _, query := range serverVersionQueries(typ) {
		var raw string
		if err := conn.QueryRowContext(ctx, query).Scan(&raw); err != nil {
			continue
		}
		if major := parseServerMajor(typ, raw); major > 0 {
			info.Major = major
			return info
		}
	}
	return info
}

// capabilityFor 是那张表本身。Major==0（未知）**一律为真**：见文件头那条拍板口径。
//
// 表里每一行都写明"哪一家从哪一版起、为什么"——将来加一档时照这个形状补一行，
// 不要在别处再写一个 `if major < N`。
func capabilityFor(info ServerInfo, action string) bool {
	if info.Major <= 0 {
		return true
	}
	switch info.Family {
	case config.ProfilePostgres:
		switch action {
		case capRoutineCategories:
			return info.Major >= 11 // prokind 是 PG 11 才有的列
		case capLoadMore:
			return true // PG 一直有 LIMIT/OFFSET
		case capProcedureOutParams:
			return info.Major >= 14 // 过程带 OUT 形参是 PG 14 才允许（§6.20.18）
		case capDeclarativePartitions:
			return info.Major >= 10 // relispartition 与 PARTITION BY 是 PG 10 才有的
		case capSequenceSource:
			return info.Major >= 10 // 序列的参数在 pg_sequence，那张目录 10 才有
		}
	case config.ProfileMSSQL:
		switch action {
		case capLoadMore:
			return info.Major >= 11 // OFFSET/FETCH 是 SQL Server 2012
		}
	case config.ProfileOracle:
		switch action {
		case capLoadMore:
			return info.Major >= 12 // OFFSET/FETCH 是 12c
		}
	case config.ProfileMySQL:
		// 今天没有版本敏感的格子：表下子层刻意不碰 8.0 才有的 CHECK_CONSTRAINTS（§6.21.13），
		// 分页 LIMIT 一直有。留这一支是为了让"这家没有版本格子"是个**明确的结论**。
		return true
	}
	// 表里没写的动作：按"能做"处理（与未知档同一条理由——不因为没写就少给东西）。
	return true
}
