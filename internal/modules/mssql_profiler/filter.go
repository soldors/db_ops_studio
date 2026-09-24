package mssql_profiler

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// FilterState mirrors the three quick-filter groups in SQL跟踪.html.
type FilterState struct {
	Hostname string
	// LocalHost 是工具栏「本机」勾选时登记的本机名，空 = 这一档不启用。
	// 它与 Hostname 走两条不同的匹配规则，见 hostFilters 与 localMachineMatch。
	LocalHost      string
	RemoteHost     string
	Application    string
	Search         string
	Database       string
	DatabaseFilter string
	OnlyErrors     bool
	Deadlocks      bool
	HardcodedSQL   bool
	SlowQueries    bool
	HighReads      bool
	CursorLoop     bool
	WriteOperation bool
	RPC            bool
	Transaction    bool
	DDL            bool
	SlowThreshold  float64
	ReadsThreshold int64
}

// allDatabasesLabel 既是目标库下拉的第 0 项，也是 FilterState.Database 的
// 「不按库筛」哨兵。字面量只写这一处：下拉的候选表和 Match 各引它一次，
// 才不会长成两串各自漂移的文本（改之前它叫「全库事件」，用户看到第一句问的是
// 「这是什么功能」——标签自解释程度不够，见 §6.6.4）。
const allDatabasesLabel = "全部数据库"

// databaseOptions 从当前留存的这批事件里推出下拉的候选库。
// 三条口径都是被症状逼出来的，不是风格偏好：
//   - 第 0 项恒为哨兵：下面排序只动真库名，「不按库筛」不能被排到列表中间。
//   - 大小写不同的同一个库只留第一次出现的拼写：`master` 与 `MASTER` 在 SQL Server
//     里是同一个库，做成两行等于给了两个条件不同、结果却相同的选择。
//   - 空库名不入列：没有 database_name 的事件（xml_deadlock_report）会造出一行
//     空白候选，选中它只能看到零条事件。注意这与 localMachineMatch 豁免空主机名
//     是两回事：那一档豁免的是**事件**，这里省掉的是一个**永远选不出东西的选项**。
//
// 定序取不区分大小写的 UTF-8 码位序，没引 collate：候选只列这一批事件里出现过的库，
// 通常三五条，眼睛扫得过来，而「同一份事件永远排出同一个顺序」比贴拼音序更值钱。
func databaseOptions(events []TraceEvent) []string {
	opts := []string{allDatabasesLabel}
	seen := make(map[string]bool, 8)
	for _, ev := range events {
		name := stripInvisible(ev.Database)
		if name == "" {
			continue
		}
		if key := strings.ToLower(name); !seen[key] {
			seen[key] = true
			opts = append(opts, name)
		}
	}
	tail := opts[1:]
	sort.Slice(tail, func(i, j int) bool {
		a, b := strings.ToLower(tail[i]), strings.ToLower(tail[j])
		if a != b {
			return a < b
		}
		return tail[i] < tail[j]
	})
	return opts
}

// sameOptions 比较两份候选表。下拉里只有十几个库名，逐串比即可。
func sameOptions(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// databaseMatch 是「目标库」下拉这一档的判据：哨兵放行一切，其余按整名相等
// （SQL Server 的库名默认不区分大小写），两边都过 stripInvisible。
//
// 与 localMachineMatch 不同，这里**不**豁免空库名的事件：那一档默认就开着，豁免是
// 为了不把死锁图凭空筛没；这一档是用户当场选定的收窄条件，「只看 HIS 库」把没有库
// 字段的死锁图暂时请出去是可预期的行为，选回哨兵就回来了。
func databaseMatch(eventDB, want string) bool {
	want = stripInvisible(want)
	if want == "" || strings.EqualFold(want, allDatabasesLabel) {
		return true
	}
	return strings.EqualFold(stripInvisible(eventDB), want)
}

// stripInvisible removes characters that can be introduced while SQL Server
// serializes a field into the XEvents XML payload. Some drivers and server
// versions expose NUL padding (or other Unicode format characters) in an
// otherwise valid value; those bytes make an apparently identical Chinese
// hostname fail a direct substring comparison. 主机名与库名共用这一份清理：
// 两边（候选文本与比较值）必须过同一个函数，否则就是「选了下拉里那一行却筛出零条」。
func stripInvisible(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, value)
	return strings.TrimSpace(value)
}

// hostFilters 决定「本机」这一格与高级筛选里手填主机名之间的关系：
// 手填的那一格赢（它是用户当场写下的、更窄的条件），否则按勾选态取本机名，
// 两者都没有才是「全部主机」。同时启用会变成一条必空的合取
// （本机名与其它主机名不可能同时命中同一个 client_hostname），所以这里二选一。
func hostFilters(localOnly bool, localHostName, advancedHost string) (local, host string) {
	if h := strings.TrimSpace(advancedHost); h != "" {
		return "", h
	}
	if !localOnly {
		return "", ""
	}
	return strings.TrimSpace(localHostName), ""
}

// localMachineMatch 判断一条事件在「本机」这一档算不算本机发出的。
// 两条豁免都必须留：
//   - 事件主机名为空：会话里 xml_deadlock_report 没带 ACTION（见 BuildXEventSessionDDL），
//     这类事件根本没有 client_hostname。默认档要是把它筛掉，「死锁/阻塞」那颗芯片
//     就变成了永远查不出东西，而且不报错。
//   - 本机名为空：os.Hostname() 失败时宁可显示全部，也不把整张列表判成空。
//
// 比较取主机主体，与 Oracle 跟踪页的 sameMachine 同一口径：FQDN 与短名算同一台。
func localMachineMatch(eventHost, localHost string) bool {
	event, local := normalizeHostnameForMatch(eventHost), normalizeHostnameForMatch(localHost)
	if event == "" || local == "" {
		return true
	}
	if event == local {
		return true
	}
	return strings.SplitN(event, ".", 2)[0] == strings.SplitN(local, ".", 2)[0]
}

func (f FilterState) withDefaults() FilterState {
	if f.SlowThreshold <= 0 {
		f.SlowThreshold = 100
	}
	if f.ReadsThreshold <= 0 {
		f.ReadsThreshold = 5000
	}
	return f
}

var hardcodedLiteral = regexp.MustCompile(`(?i)\b(?:where|values|set)\b[^;\r\n]*(?:'[^']*'|\b\d{2,}\b)`)

// Match applies all active filters. Multiple chips are combined with AND;
// within one semantic category the event must satisfy the selected chip.
func (f FilterState) Match(ev TraceEvent) bool {
	f = f.withDefaults()
	eventHost := normalizeHostnameForMatch(ev.Hostname)
	host := normalizeHostnameForMatch(f.Hostname)
	if host != "" && !strings.Contains(eventHost, host) {
		return false
	}
	if local := normalizeHostnameForMatch(f.LocalHost); local != "" && !localMachineMatch(ev.Hostname, local) {
		return false
	}
	remote := normalizeHostnameForMatch(f.RemoteHost)
	if remote != "" && !strings.Contains(eventHost, remote) {
		return false
	}
	app := strings.TrimSpace(strings.ToLower(f.Application))
	if app != "" && !strings.Contains(strings.ToLower(ev.App), app) {
		return false
	}
	if !databaseMatch(ev.Database, f.Database) {
		return false
	}
	dbFilter := strings.TrimSpace(strings.ToLower(f.DatabaseFilter))
	if dbFilter != "" && !strings.Contains(strings.ToLower(ev.Database), dbFilter) {
		return false
	}
	search := strings.TrimSpace(strings.ToLower(f.Search))
	if search != "" {
		all := strings.Join([]string{ev.Statement, ev.Message, ev.App, ev.Database, ev.EventClass, strconv.Itoa(ev.SPID)}, " ")
		if !strings.Contains(strings.ToLower(all), search) {
			return false
		}
	}
	if f.OnlyErrors && (ev.EventClass != "error_reported" && ev.Severity <= 10 && ev.ErrorNo == 0) {
		return false
	}
	if f.Deadlocks && ev.EventClass != "xml_deadlock_report" && !strings.Contains(strings.ToLower(ev.Message+" "+ev.Statement), "deadlock") {
		return false
	}
	if f.HardcodedSQL && !hardcodedLiteral.MatchString(ev.Statement) {
		return false
	}
	if f.SlowQueries && ev.DurationMS <= f.SlowThreshold {
		return false
	}
	if f.HighReads && ev.Reads <= f.ReadsThreshold {
		return false
	}
	if f.CursorLoop && !containsAny(ev.Statement, "cursor", "fetch", "while", "loop") {
		return false
	}
	if f.WriteOperation && !containsAny(ev.Statement, "insert", "update", "delete", "merge") {
		return false
	}
	if f.RPC && ev.EventClass != "rpc_completed" && !strings.Contains(strings.ToLower(ev.Statement), "exec ") {
		return false
	}
	if f.Transaction && !containsAny(ev.Statement, "begin", "commit", "rollback", "save transaction") {
		return false
	}
	if f.DDL && !containsAny(ev.Statement, "create", "alter", "drop", "truncate") {
		return false
	}
	return true
}

// normalizeHostnameForMatch applies Unicode compatibility normalization to
// make full-width digits/letters and equivalent formatting compare naturally.
// Hostnames are not case-sensitive, so matching remains case-insensitive for
// the Latin portion while preserving Chinese characters unchanged.
func normalizeHostnameForMatch(value string) string {
	value = norm.NFKC.String(stripInvisible(value))
	return strings.ToLower(value)
}

func containsAny(text string, values ...string) bool {
	text = strings.ToLower(text)
	for _, value := range values {
		if strings.Contains(text, value) {
			return true
		}
	}
	return false
}

// ClassifyStatus maps an event to the row badge used by the Gio table.
func ClassifyStatus(ev TraceEvent) (string, string) {
	status := strings.TrimSpace(ev.Status)
	if status == "" {
		status = "OK"
	}
	switch {
	case ev.EventClass == "xml_deadlock_report" || strings.EqualFold(status, "DEADLOCK"):
		return "DEADLOCK", "deadlock"
	case ev.EventClass == "error_reported" || ev.ErrorNo > 0 || ev.Severity > 10:
		return status, "error"
	case ev.DurationMS > 100 || strings.EqualFold(status, "SLOW") || strings.EqualFold(status, "HIGH READS"):
		return status, "warning"
	default:
		return status, "success"
	}
}
