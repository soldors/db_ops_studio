package sql_query

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"db_ops_studio/internal/config"
)

// §6.21.31：序列的「查看源码」。
//
// 这一族与视图／例程／触发器**不是一回事**，所以另开一个文件而不是往 `postgresSourceSQL`
// 与 `mysqlShowCreateSQL` 那两张表里各补一档：**只有 Oracle 一家把序列的原文存在目录里**
// （`DBMS_METADATA.GET_DDL('SEQUENCE', …)`，它走的是 `loadSchemaSource` 那条通用通路，
// 本文件只管给它补一个关键字档位）。MSSQL 与 PG 的目录里存的是**参数**（起始值、增量、
// 上下界、缓存、是否循环），没有"定义原文"这一列 ⇒ 交回给用户的是**从这些列拼出来的
// `CREATE SEQUENCE`**。
//
// 拼接的口径只有一条：**目录里读不到那一格就省略子句**，不替服务器编一个值。省略出去的
// 语句与原始语句可能写法不同（比如 `MINVALUE` 没写＝数据类型下界），但**语义相同**——
// 这与 §6.21.27 那三条"翻成人话"的纯函数同一条纪律：翻不动就原样，不要猜。
//
// MySQL 是第四家，而它**没有序列对象**（§6.21.26 连目录都不画）。这一家在这里的发数口径是
// **一条 SQL 都不发**、直接给一句明确的话：退到通用兜底会发出 `SHOW CREATE TABLE`，名字撞上
// 某张表时读到的就是那张表的结构——那正是 §6.21.30 为触发器补档位时除掉的同一种病。

// sequenceOptions 是「拼一条 CREATE SEQUENCE 需要的全部事实」，与"从哪张目录读"无关的那一层。
// 每一格都自带"有没有"，因为两家的可空性不一样：MSSQL 的 `minimum_value`／`maximum_value`
// 是 NULL（＝用数据类型的界），PG 的 `pg_sequence` 全列 NOT NULL（存的是**生效值**）。
type sequenceOptions struct {
	Dialect   config.ProfileType
	Schema    string
	Name      string
	DataType  string
	Start     int64
	Increment int64
	MinValue  int64
	MaxValue  int64
	Cache     int64
	HasStart  bool
	HasIncr   bool
	HasMin    bool
	HasMax    bool
	HasCache  bool
	// NoCache 是 MSSQL 那一家的真三态：`is_cached = 0` 说"确实不缓存"，
	// 与"目录没给这一格"（HasCache 与 NoCache 都为假）不是一回事。
	NoCache bool
	Cycle   bool
}

// createSequenceDDL 把参数拼成一句读得动、也真能重跑的 `CREATE SEQUENCE`。
//
// 子句顺序按"先身份、再取值范围、最后缓存与循环"排，两家的解析器都接受这个次序
// （PG 的 `opt_sequence_args` 是无次序列表，T-SQL 的文档次序就是这样）。
func createSequenceDDL(opts sequenceOptions) string {
	lines := []string{"CREATE SEQUENCE " + sequenceQualifiedName(opts.Dialect, opts.Schema, opts.Name)}
	if dataType := strings.TrimSpace(opts.DataType); dataType != "" {
		lines = append(lines, "  AS "+dataType)
	}
	if opts.HasStart {
		lines = append(lines, "  START WITH "+strconv.FormatInt(opts.Start, 10))
	}
	if opts.HasIncr {
		lines = append(lines, "  INCREMENT BY "+strconv.FormatInt(opts.Increment, 10))
	}
	if opts.HasMin {
		lines = append(lines, "  MINVALUE "+strconv.FormatInt(opts.MinValue, 10))
	}
	if opts.HasMax {
		lines = append(lines, "  MAXVALUE "+strconv.FormatInt(opts.MaxValue, 10))
	}
	switch {
	case opts.NoCache:
		lines = append(lines, "  NO CACHE")
	case opts.HasCache:
		lines = append(lines, "  CACHE "+strconv.FormatInt(opts.Cache, 10))
	}
	if opts.Cycle {
		lines = append(lines, "  CYCLE")
	} else {
		lines = append(lines, "  NO CYCLE")
	}
	return strings.Join(lines, "\n") + ";\n"
}

// sequenceQualifiedName 按各家的引法拼限定名。MSSQL 用方括号、PG 一律加双引号
// （`quotePostgresIdentifier` 那条理由：不加引号服务端会把大写折成小写）。
func sequenceQualifiedName(dialect config.ProfileType, schema, name string) string {
	quote := quotePostgresIdentifier
	if dialect == config.ProfileMSSQL {
		quote = quoteMSSQLIdentifier
	}
	schema = strings.TrimSpace(schema)
	if schema == "" {
		return quote(name)
	}
	return quote(schema) + "." + quote(name)
}

// mssqlSequenceSourceSQL 交回那条按名字读一个序列的目录查询。
//
// 两处形状要写清楚，因为它们各自都会静默出错：
//   - `sys.sequences` 的数值列是 **`sql_variant`** ⇒ 不 `CAST(… AS bigint)` 就扫不进 int64
//     （驱动交回来的是变体包装，`Scan` 报"unsupported Scan"，用户看到的是一句读不懂的底层话）。
//   - `is_cyclic`／`is_cached` 是 `bit`，各驱动的返回形状不一致 ⇒ 也 CAST 成 int，
//     把"这一家交回 bool 还是 int"从依赖里去掉。
//
// 库名照树上的那一格（`node.Payload`）限定三张目录，与 `loadMSSQLSequencesPage` 同一口径：
// 元数据连接池可能停在别的库上。数据类型只 join `sys.types` 取名字，不带精度——
// T-SQL 的序列只允许整数族（bigint／int／smallint／tinyint），没有需要精度的档。
func mssqlSequenceSourceSQL(database string) string {
	quoted := "[" + strings.ReplaceAll(database, "]", "]]") + "]"
	return fmt.Sprintf(`SELECT t.name, CAST(s.start_value AS bigint), CAST(s.increment AS bigint),
CAST(s.minimum_value AS bigint), CAST(s.maximum_value AS bigint), CAST(s.cache_value AS bigint),
CAST(s.is_cyclic AS int), CAST(s.is_cached AS int)
FROM %[1]s.sys.sequences s
INNER JOIN %[1]s.sys.schemas sc ON sc.schema_id = s.schema_id
INNER JOIN %[1]s.sys.types t ON t.user_type_id = s.user_type_id
WHERE sc.name = @p1 AND s.name = @p2`, quoted)
}

func loadMSSQLSequenceDefinition(ctx context.Context, conn *sql.Conn, database, schema, object string) (string, error) {
	var (
		dataType  string
		start     sql.NullInt64
		increment sql.NullInt64
		minimum   sql.NullInt64
		maximum   sql.NullInt64
		cache     sql.NullInt64
		cyclic    int64
		cached    int64
	)
	err := conn.QueryRowContext(ctx, mssqlSequenceSourceSQL(database), schema, object).
		Scan(&dataType, &start, &increment, &minimum, &maximum, &cache, &cyclic, &cached)
	if err != nil {
		return "", err
	}
	return createSequenceDDL(sequenceOptions{
		Dialect:   config.ProfileMSSQL,
		Schema:    schema,
		Name:      object,
		DataType:  dataType,
		Start:     start.Int64,
		HasStart:  start.Valid,
		Increment: increment.Int64,
		HasIncr:   increment.Valid,
		MinValue:  minimum.Int64,
		HasMin:    minimum.Valid,
		MaxValue:  maximum.Int64,
		HasMax:    maximum.Valid,
		Cache:     cache.Int64,
		HasCache:  cached == 1 && cache.Valid,
		NoCache:   cached == 0,
		Cycle:     cyclic == 1,
	}), nil
}

// postgresSequenceSourceSQL 是 PG 那一条目录查询。`pg_sequence`（10 起才有）存的是**生效值**，
// 所以四格数值都直接拼出去；数据类型用 `format_type(seqtypid, NULL)`——它交回的写法
// （`bigint`／`integer`／`smallint`／`numeric`）正是 `AS` 子句要的写法。
func postgresSequenceSourceSQL() string {
	return `SELECT format_type(q.seqtypid, NULL), q.seqstart, q.seqincrement, q.seqmax, q.seqmin, q.seqcache, q.seqcycle
FROM pg_sequence q
INNER JOIN pg_class c ON c.oid = q.seqrelid
INNER JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relname = $2`
}

func loadPostgresSequenceDefinition(ctx context.Context, conn *sql.Conn, schema, object string) (string, error) {
	var (
		dataType  string
		start     int64
		increment int64
		maximum   int64
		minimum   int64
		cache     int64
		cycle     bool
	)
	err := conn.QueryRowContext(ctx, postgresSequenceSourceSQL(), schema, object).
		Scan(&dataType, &start, &increment, &maximum, &minimum, &cache, &cycle)
	if err != nil {
		return "", err
	}
	return createSequenceDDL(sequenceOptions{
		Dialect:   config.ProfilePostgres,
		Schema:    schema,
		Name:      object,
		DataType:  dataType,
		Start:     start,
		HasStart:  true,
		Increment: increment,
		HasIncr:   true,
		MinValue:  minimum,
		HasMin:    true,
		MaxValue:  maximum,
		HasMax:    true,
		Cache:     cache,
		HasCache:  true,
		Cycle:     cycle,
	}), nil
}

// serverInfoOnConn 是「手里已经握着唯一一条连接」那一档的版本读取（§6.21.31）。
//
// 为什么不能直接用 `ensureServerInfo`：`loadSchemaSource` 把池的 `SetMaxOpenConns(1)` 设成 1
// 并占着那条连接，再要一条就永远等下去——**不是慢，是自己把自己锁死**。
//
// 「没探过」与「探过但版本未知」得分开判：`detectServerInfo` 无论探到什么都会填 `Family`，
// 所以 `Family` 为空串才是没探过，此时在**手上这条**连接上补一次往返（用户点一下才有的开销，
// 不是每次展开都多一条查询），并把结论写回缓存。
func (v *View) serverInfoOnConn(ctx context.Context, conn *sql.Conn, p *config.ConnectionProfile) ServerInfo {
	if p == nil || conn == nil {
		return ServerInfo{}
	}
	if cached := v.serverInfo(p); cached.Family != "" {
		return cached
	}
	info := detectServerInfo(ctx, conn, p.Type)
	if strings.TrimSpace(p.Name) == "" {
		// 没有资产名就没有可复用的缓存键（与 ensureServerInfo 同一条口径）。
		return info
	}
	v.serverInfoMu.Lock()
	if v.serverInfos == nil {
		v.serverInfos = make(map[string]ServerInfo)
	}
	v.serverInfos[serverInfoCacheKey(p)] = info
	v.serverInfoMu.Unlock()
	return info
}
