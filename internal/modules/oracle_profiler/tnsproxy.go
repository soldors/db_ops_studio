package oracle_profiler

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"net"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"

	"db_ops_studio/internal/diagnostics"
)

// TNS 代理跟踪器（方案 B）：本机监听一个端口，HIS6 等客户端把 tnsnames
// 指向本机代理，代理把连接原样转发到真实数据库，并在客户端→服务端方向
// 旁路解析 TNS DATA 包提取 SQL 文本。全程不访问数据库字典视图，
// 因此不需要任何 DBA/目录权限。

const (
	tnsTypeConnect     = 0x01
	tnsTypeRefuse      = 0x04
	tnsTypeRedirect    = 0x05
	tnsTypeData        = 0x06
	tnsHeaderLen       = 8
	maxSQLText         = 64 * 1024
	dedupeWindow       = 300 * time.Millisecond
	maxProxyConns      = 64
	minSQLLen          = 6
	connectLogInterval = 25 * time.Millisecond
)

var (
	// 可打印片段（含空白控制符以支持多行 PL/SQL），长度 ≥6 即候选（最短内联 SQL）。
	tnsPrintableRun = regexp.MustCompile(`[\x09\x0A\x0D\x20-\x7E]{6,}`)
	// SQL 关键字判定：片段必须出现语句语义关键字才上报。
	tnsSQLKeyword = regexp.MustCompile(`(?i)\b(SELECT|INSERT|UPDATE|DELETE|MERGE|WITH|CREATE|ALTER|DROP|TRUNCATE|BEGIN|DECLARE|COMMIT|ROLLBACK|GRANT|REVOKE|ANALYZE|CALL|LOCK)\b`)
)

// iphlpapi GetExtendedTcpTable：x/sys/windows 未封装，直接走 syscall。
var (
	modiphlpapi             = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = modiphlpapi.NewProc("GetExtendedTcpTable")
)

// TCP_TABLE_CLASS 枚举：TCP_TABLE_OWNER_PID_ALL = 5。
const tcpTableOwnerPIDAll = 5

// TNSProxyConfig 代理启动参数。
type TNSProxyConfig struct {
	ListenPort int    // 本机监听端口（HIS6 的 tnsnames 指向 127.0.0.1:该端口）
	TargetHost string // 真实数据库地址
	TargetPort int    // 真实数据库端口
	Service    string // 服务名（来自连接配置，仅用于展示）
	Events     chan TraceEvent
	OnEvent    func() // 每次成功捕获后回调（用于触发 UI 重绘）
}

// TNSProxy 运行中的代理实例。
type TNSProxy struct {
	cfg      TNSProxyConfig
	listener net.Listener
	mu       sync.Mutex
	conns    map[int64]*proxyConn
	nextID   int64
	closed   atomic.Bool
	captured atomic.Int64
	dropped  atomic.Int64
	// 全链路观测计数：帮助定位「连不上/无流量/提取不到」三类故障。
	accepted atomic.Int64 // 已接受的客户端连接数
	bytesFwd atomic.Int64 // 已转发的客户端→服务端字节数
	dataPkts atomic.Int64 // 已解析的 DATA 包数
	candRuns atomic.Int64 // 命中关键字候选的可打印片段数（未去重）
}

// Connections 返回当前活跃连接数。
func (p *TNSProxy) Connections() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.conns)
}

// Stats 一次性返回计数快照用于状态栏。
func (p *TNSProxy) Stats() (accepted, bytesFwd, dataPkts, candRuns int64) {
	return p.accepted.Load(), p.bytesFwd.Load(), p.dataPkts.Load(), p.candRuns.Load()
}

// StartTNSProxy 启动代理并开始接受连接。
func StartTNSProxy(cfg TNSProxyConfig) (*TNSProxy, error) {
	if cfg.Events == nil {
		return nil, fmt.Errorf("events channel is nil")
	}
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", cfg.ListenPort))
	if err != nil {
		return nil, fmt.Errorf("监听 127.0.0.1:%d 失败: %w", cfg.ListenPort, err)
	}
	p := &TNSProxy{
		cfg:      cfg,
		listener: listener,
		conns:    make(map[int64]*proxyConn),
	}
	diagnostics.Oraclef("tnsproxy.start listen=127.0.0.1:%d target=%s:%d service=%q",
		cfg.ListenPort, cfg.TargetHost, cfg.TargetPort, cfg.Service)
	go p.acceptLoop()
	return p, nil
}

// Stop 关闭监听与全部连接。
func (p *TNSProxy) Stop() {
	if p == nil || !p.closed.CompareAndSwap(false, true) {
		return
	}
	p.listener.Close()
	p.mu.Lock()
	for id, conn := range p.conns {
		conn.closeBoth()
		delete(p.conns, id)
	}
	p.mu.Unlock()
	diagnostics.Oraclef("tnsproxy.stop captured=%d dropped=%d", p.captured.Load(), p.dropped.Load())
}

// Captured 返回已捕获的 SQL 条数。
func (p *TNSProxy) Captured() int64 { return p.captured.Load() }

func (p *TNSProxy) acceptLoop() {
	for {
		client, err := p.listener.Accept()
		if err != nil {
			if p.closed.Load() {
				return
			}
			diagnostics.Oraclef("tnsproxy.accept_error error=%q", err.Error())
			return
		}
		if p.closed.Load() {
			client.Close()
			return
		}
		p.mu.Lock()
		if len(p.conns) >= maxProxyConns {
			p.mu.Unlock()
			client.Close()
			continue
		}
		id := p.nextID
		p.nextID++
		pc := &proxyConn{proxy: p, id: id, client: client, clientPort: client.RemoteAddr().(*net.TCPAddr).Port}
		pc.exe = processNameForPort(pc.clientPort)
		pc.parser.emitFn = func(sql, parameters string, durationMS float64, now time.Time) {
			pc.emitSQL(sql, parameters, durationMS, now)
		}
		pc.parser.rawDump = &rawTNSDump{}
		pc.parser.proxy, pc.parser.connID = p, id
		p.conns[id] = pc
		p.accepted.Add(1)
		p.mu.Unlock()
		diagnostics.Oraclef("tnsproxy.accept id=%d client_port=%d exe=%q total=%d", id, pc.clientPort, pc.exe, p.accepted.Load())
		go pc.serve()
	}
}

func (p *TNSProxy) removeConn(id int64) {
	p.mu.Lock()
	delete(p.conns, id)
	p.mu.Unlock()
}

func (p *TNSProxy) emit(ev TraceEvent) {
	p.captured.Add(1)
	select {
	case p.cfg.Events <- ev:
	default:
		p.dropped.Add(1)
	}
	if p.cfg.OnEvent != nil {
		p.cfg.OnEvent()
	}
}

// proxyConn 一条被代理的客户端连接。
type proxyConn struct {
	proxy      *TNSProxy
	id         int64
	client     net.Conn
	clientPort int
	exe        string

	mu        sync.Mutex
	server    net.Conn
	redirect  string // 服务端 REDIRECT 包给出的新地址
	closeOnce sync.Once
	parser    tnsParser
	// parserMu 保护 parser：客户端→服务端与服务端→客户端两个泵各跑一条协程，
	// 却共用同一个 tnsParser。response() 读并清空 pendingSQL/pendingAt，
	// feed()→extractSQL 写它们，detectRedirect() 又写 target——不加锁就是并发
	// 读写同一批 string 字段，能撕裂出长度与指针不匹配的字符串头，最终画进事件
	// 或崩溃。转发不依赖解析结果，所以锁只罩住解析那几行，字节写入留在锁外。
	parserMu sync.Mutex
}

// withParser 在 parserMu 下跑一次旁路解析。面对的是生产 Oracle 客户端的任意
// 字节，feed/detectRedirect 里任何一个越界 panic 都不能掀掉整个桌面程序，
// 因此照 engine.go 轮询器的样子兜住并记栈：解析崩了也只是这一包没提取出 SQL，
// 调用方照样把字节搬给对方。
func (pc *proxyConn) withParser(op func()) {
	pc.parserMu.Lock()
	defer pc.parserMu.Unlock()
	defer func() {
		if recovered := recover(); recovered != nil {
			diagnostics.Oraclef("tnsproxy.parser_panic id=%d value=%v stack=%s", pc.id, recovered, debug.Stack())
		}
	}()
	op()
}

func (pc *proxyConn) closeBoth() {
	pc.closeOnce.Do(func() {
		pc.client.Close()
		pc.mu.Lock()
		if pc.server != nil {
			pc.server.Close()
		}
		pc.mu.Unlock()
		if pc.parser.rawDump != nil {
			pc.parser.rawDump.close()
		}
	})
}

func (pc *proxyConn) setServer(conn net.Conn) {
	pc.mu.Lock()
	pc.server = conn
	pc.mu.Unlock()
}

// serve 建立到真实库的连接并双向转发；服务端 REDIRECT 时自动改连新地址。
func (pc *proxyConn) serve() {
	defer pc.proxy.removeConn(pc.id)
	defer pc.closeBoth()
	target := net.JoinHostPort(pc.proxy.cfg.TargetHost, strconv.Itoa(pc.proxy.cfg.TargetPort))
	for attempt := 0; attempt < 3; attempt++ {
		server, err := net.DialTimeout("tcp", target, 5*time.Second)
		if err != nil {
			diagnostics.Oraclef("tnsproxy.dial_error id=%d target=%s error=%q", pc.id, target, err.Error())
			return
		}
		pc.setServer(server)
		pc.parser.target = target
		diagnostics.Oraclef("tnsproxy.connected id=%d target=%s", pc.id, target)

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			pc.pumpServerToClient(server)
		}()
		go func() {
			defer wg.Done()
			pc.pumpClientToServer(server)
		}()
		wg.Wait()
		pc.closeBoth()
		pc.mu.Lock()
		next := pc.redirect
		pc.redirect = ""
		pc.mu.Unlock()
		if next == "" {
			return
		}
		// closeBoth terminates both directions and invalidates the client
		// connection. Do not reuse it for a second attempt.
		diagnostics.Oraclef("tnsproxy.redirect id=%d target=%s unsupported_after_close=true", pc.id, next)
		return
	}
}

// pumpClientToServer 客户端→服务端方向：转发字节并旁路解析 SQL。
func (pc *proxyConn) pumpClientToServer(server net.Conn) {
	buf := make([]byte, 32*1024)
	for {
		n, err := pc.client.Read(buf)
		if n > 0 {
			data := buf[:n]
			pc.withParser(func() {
				pc.parser.response(time.Now())
				pc.proxy.bytesFwd.Add(int64(n))
				pc.parser.feed(data)
			})
			if _, werr := server.Write(data); werr != nil {
				pc.closeBoth()
				return
			}
		}
		if err != nil {
			pc.closeBoth()
			return
		}
	}
}

// pumpServerToClient 服务端→客户端方向：纯转发，仅识别 REDIRECT 包。
func (pc *proxyConn) pumpServerToClient(server net.Conn) {
	buf := make([]byte, 32*1024)
	for {
		n, err := server.Read(buf)
		if n > 0 {
			data := buf[:n]
			var redirect string
			pc.withParser(func() {
				pc.parser.response(time.Now())
				redirect = pc.parser.detectRedirect(data)
			})
			if redirect != "" {
				pc.mu.Lock()
				pc.redirect = redirect
				pc.mu.Unlock()
				pc.closeBoth()
				return
			}
			if _, werr := pc.client.Write(data); werr != nil {
				pc.closeBoth()
				return
			}
		}
		if err != nil {
			pc.closeBoth()
			return
		}
	}
}

func (pc *proxyConn) emitSQL(sql, parameters string, durationMS float64, now time.Time) {
	ev := TraceEvent{
		Timestamp:  now,
		EventClass: "SQL",
		Status:     "COMPLETED",
		DurationMS: durationMS,
		Program:    pc.exe,
		Machine:    "127.0.0.1",
		Username:   firstNonEmpty(pc.parser.service, pc.proxy.cfg.Service),
		Service:    firstNonEmpty(pc.parser.service, pc.proxy.cfg.Service),
		WaitEvent:  "TNS 代理捕获",
		Database:   firstNonEmpty(pc.parser.service, pc.proxy.cfg.Service),
		SQLText:    sql,
		Parameters: parameters,
		SQLID:      fmt.Sprintf("%08X", fnv32(sql)),
		Message:    fmt.Sprintf("目标 %s", pc.parser.target),
	}
	pc.proxy.emit(ev)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func fnv32(text string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(text))
	return h.Sum32()
}

// tnsParser 单连接的 TNS 分帧与 SQL 提取状态。
type tnsParser struct {
	buf      []byte
	service  string
	target   string
	lastSQL  string
	lastEmit time.Time
	emitFn   func(sql, parameters string, durationMS float64, now time.Time)
	proxy    *TNSProxy
	connID   int64
	packets  int64
	debugged bool
	// flowClientPort 嗅探模式下该流的客户端端口（用于进程归因）。
	flowClientPort int
	rawDump        *rawTNSDump
	dumpEnabled    bool
	pendingBindSQL string
	pendingBindAt  time.Time
	pendingBindBuf []byte
	pendingSQL     string
	pendingParams  string
	pendingAt      time.Time
}

// sqlKeywords 提取用关键字清单（SQLTracker 同款）。
var sqlKeywords = []string{
	"SELECT", "INSERT", "UPDATE", "DELETE", "MERGE", "CREATE", "ALTER", "DROP",
	"TRUNCATE", "BEGIN", "DECLARE", "WITH", "CALL", "COMMIT", "ROLLBACK", "EXPLAIN",
}

// feed 输入客户端方向字节，按 TNS 包分帧后提取 SQL。
func (tp *tnsParser) feed(data []byte) {
	tp.buf = append(tp.buf, data...)
	for {
		if len(tp.buf) < tnsHeaderLen {
			return
		}
		length := int(tp.buf[0])<<8 | int(tp.buf[1])
		if length < tnsHeaderLen || length > 2*1024*1024 {
			// 非法长度：流错位，丢弃一个字节重新同步。
			tp.buf = tp.buf[1:]
			continue
		}
		if len(tp.buf) < length {
			return
		}
		packet := tp.buf[:length]
		tp.buf = tp.buf[length:]
		tp.handlePacket(packet)
	}
}

func (tp *tnsParser) handlePacket(packet []byte) {
	tp.packets++
	switch packet[4] {
	case tnsTypeConnect:
		text := asciiOf(packet)
		if idx := strings.Index(strings.ToUpper(text), "SERVICE_NAME="); idx >= 0 {
			rest := text[idx+len("SERVICE_NAME="):]
			end := strings.IndexByte(rest, ')')
			if end > 0 {
				tp.service = rest[:end]
			}
		}
		if tp.proxy != nil && !tp.debugged {
			diagnostics.Oraclef("tnsproxy.first_packet id=%d type=%d(connect) service=%q target=%q", tp.connID, packet[4], tp.service, tp.target)
		}
	case tnsTypeData:
		if tp.proxy != nil {
			tp.proxy.dataPkts.Add(1)
		}
		if tp.dumpEnabled && tp.rawDump != nil {
			tp.rawDump.appendPacket(packet)
		}
		payload := packet[tnsHeaderLen:]
		if tp.pendingBindSQL != "" {
			if time.Since(tp.pendingBindAt) < 2*time.Second {
				tp.pendingBindBuf = append(tp.pendingBindBuf, payload...)
				if parameters := extractTTCBindParameters(tp.pendingBindSQL, tp.pendingBindBuf); parameters != "" && !strings.Contains(parameters, "<未解析>") {
					// The first event may already have been emitted without values;
					// emit a completed parameter record when the following DATA
					// packet supplies the missing Bind values.
					tp.pendingParams = parameters
					tp.pendingBindSQL = ""
					tp.pendingBindBuf = tp.pendingBindBuf[:0]
				}
			} else {
				tp.pendingBindSQL = ""
				tp.pendingBindBuf = tp.pendingBindBuf[:0]
			}
		}
		tp.extractSQL(payload)
	default:
		if tp.proxy != nil && !tp.debugged {
			diagnostics.Oraclef("tnsproxy.first_packet id=%d type=%d(0x%02X) target=%q", tp.connID, packet[4], packet[4], tp.target)
		}
	}
	if tp.proxy != nil && !tp.debugged && packet[4] != tnsTypeConnect {
		// 每连接仅记录一次首包类型，便于诊断协议差异。
		tp.debugged = true
	}
}

// detectRedirect 在服务端→客户端方向识别 REDIRECT 包并返回新地址。
func (tp *tnsParser) detectRedirect(data []byte) string {
	if len(data) < tnsHeaderLen || data[4] != tnsTypeRedirect {
		return ""
	}
	text := asciiOf(data)
	host, port := "", ""
	for _, pair := range strings.Split(text, ")") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		upper := strings.ToUpper(pair)
		if !strings.HasPrefix(upper, "(") {
			upper = "(" + upper
			pair = "(" + pair
		}
		switch {
		case strings.HasPrefix(upper, "(HOST="):
			host = strings.Trim(strings.TrimPrefix(pair, "(HOST="), `"'`)
		case strings.HasPrefix(upper, "(PORT="):
			port = strings.Trim(strings.TrimPrefix(pair, "(PORT="), `"'`)
		}
	}
	if host != "" && port != "" {
		tp.target = net.JoinHostPort(host, port)
		return tp.target
	}
	return ""
}

// extractSQL 从 DATA 负载中提取 SQL 片段并上报。
// 提取次序（SQLTracker 同款）：OPI 锚点 → UTF-16 关键字锚点 → ASCII 关键字锚点
// → 可打印段启发式兜底。
func (tp *tnsParser) extractSQL(payload []byte) {
	// TLS / 加密流标记：0xDE AD BE EF，无法解析正文。
	if len(payload) >= 4 && payload[0] == 0xDE && payload[1] == 0xAD && payload[2] == 0xBE && payload[3] == 0xEF {
		return
	}
	var sql string
	if sql = extractWithOpi(payload); sql == "" {
		if sql = readUTF16SQL(payload); sql == "" {
			if sql = readASCIIKeywordSQL(payload); sql == "" {
				sql = extractRunSQL(payload)
			}
		}
	}
	if sql == "" {
		return
	}
	// Bind values are carried outside the SQL text in TTC. Keep the raw DATA
	// payload out of the bind decoder until an OALL parser has identified its
	// value area; arbitrary TTC length fields must not be guessed as values.
	parameters := extractTTCBindParameters(sql, payload)
	if len(scanBindOccurrences(sql)) > 0 {
		tp.dumpEnabled = true
		// Do not replace the accumulated buffer when the same SQL appears
		// again in a later DATA packet. Bind values frequently follow the SQL
		// in subsequent TTC fragments.
		if strings.Contains(parameters, "<未解析>") && tp.pendingBindSQL != sql {
			tp.pendingBindSQL = sql
			tp.pendingBindAt = time.Now()
			tp.pendingBindBuf = append(tp.pendingBindBuf[:0], payload...)
		}
		if tp.rawDump != nil {
			// 当前包可能是首次发现 Bind 的 OALL 包；保存完整 TNS 包，
			// 后续 DATA 包由 handlePacket 持续保存。
			packet := make([]byte, tnsHeaderLen+len(payload))
			copy(packet[tnsHeaderLen:], payload)
			tnsLength := len(packet)
			packet[0] = byte(tnsLength >> 8)
			packet[1] = byte(tnsLength)
			packet[4] = tnsTypeData
			tp.rawDump.appendPacket(packet)
		}
	}
	if tp.proxy != nil {
		tp.proxy.candRuns.Add(1)
	}
	now := time.Now()
	if sql == tp.lastSQL && now.Sub(tp.lastEmit) < dedupeWindow {
		return
	}
	tp.lastSQL, tp.lastEmit = sql, now
	// Emit after the reverse direction returns bytes so DurationMS measures
	// request-to-response latency instead of remaining zero.
	tp.pendingSQL, tp.pendingParams, tp.pendingAt = sql, parameters, now
}

func (tp *tnsParser) response(now time.Time) {
	if tp.pendingSQL == "" {
		return
	}
	duration := now.Sub(tp.pendingAt).Seconds() * 1000
	if duration < 0 {
		duration = 0
	}
	if tp.emitFn != nil {
		tp.emitFn(tp.pendingSQL, tp.pendingParams, duration, now)
	}
	tp.pendingSQL, tp.pendingParams = "", ""
	tp.pendingAt = time.Time{}
}

// ttcOpiFuncs 是 OALL 系列 OPI 操作码（0x47/0x4A/0x4C/0x4E/0x5E/0x66）。
var ttcOpiFuncs = map[byte]bool{0x47: true, 0x4A: true, 0x4C: true, 0x4E: true, 0x5E: true, 0x66: true}

// extractWithOpi 扫描 TTC 函数字节 0x03 + OPI 操作码锚点，在其后读取 SQL。
func extractWithOpi(payload []byte) string {
	for i := 0; i+2 < len(payload); i++ {
		if payload[i] != 0x03 || !ttcOpiFuncs[payload[i+1]] {
			continue
		}
		start := i + 2
		if sql := readUTF16SQL(payload[start:]); isPlausibleSQL(sql) {
			return sql
		}
		if sql := readASCIIKeywordSQL(payload[start:]); isPlausibleSQL(sql) {
			return sql
		}
	}
	return ""
}

// readUTF16SQL 在全负载中查找 UTF-16 编码（每字符间隔 0x00）的关键字锚点。
func readUTF16SQL(payload []byte) string {
	for i := 0; i+8 < len(payload); i++ {
		if !looksLikeUTF16Keyword(payload, i) {
			continue
		}
		var b strings.Builder
		for j := i; j+1 < len(payload) && b.Len() <= maxSQLText; j += 2 {
			ch := uint16(payload[j]) | uint16(payload[j+1])<<8
			if ch == 0 {
				break
			}
			if ch < 0x20 && ch != '\r' && ch != '\n' && ch != '\t' {
				break
			}
			b.WriteRune(rune(ch))
		}
		sql := strings.TrimSpace(b.String())
		if isPlausibleSQL(sql) {
			return sql
		}
	}
	return ""
}

// readASCIIKeywordSQL 查找 ASCII 关键字锚点并顺读连续可打印字符。
func readASCIIKeywordSQL(payload []byte) string {
	for i := 0; i+6 < len(payload); i++ {
		if !looksLikeASCIIKeyword(payload, i) {
			continue
		}
		var b strings.Builder
		for j := i; j < len(payload) && b.Len() <= maxSQLText; j++ {
			ch := payload[j]
			if ch == 0 {
				break
			}
			if ch < 0x20 && ch != '\t' && ch != '\n' && ch != '\r' {
				break
			}
			b.WriteByte(ch)
		}
		sql := decodeOracleText(strings.TrimSpace(b.String()))
		if isPlausibleSQL(sql) {
			return sql
		}
	}
	return ""
}

// extractRunSQL 可打印段启发式兜底（原有逻辑）。
func extractRunSQL(payload []byte) string {
	for _, run := range tnsPrintableRun.FindAllString(string(payload), -1) {
		if len(run) < minSQLLen || !tnsSQLKeyword.MatchString(run) {
			continue
		}
		sql := decodeOracleText(strings.TrimSpace(run))
		if len(sql) > maxSQLText {
			sql = sql[:maxSQLText] + " ..."
		}
		if isPlausibleSQL(sql) {
			return sql
		}
	}
	return ""
}

// decodeOracleText 将客户端字符集转换成 UTF-8。Oracle 客户端常见的
// NLS_LANG 为 ZHS16GBK/GB18030；直接把原始字节转成 Go string 会把中文
// 当成非法 UTF-8，最终显示为替换字符。
func decodeOracleText(s string) string {
	if s == "" || strings.ToValidUTF8(s, "") == s {
		return s
	}
	decoded, _, err := transform.String(simplifiedchinese.GB18030.NewDecoder(), s)
	if err == nil {
		// A few HIS clients put non-character protocol bytes (notably FF)
		// between SQL characters. GB18030 reports those as replacement runes;
		// remove only those invalid-byte replacements, preserving real Chinese.
		return strings.ReplaceAll(decoded, "\uFFFD", "")
	}
	// GB18030 是 GBK 的超集；GBK 解码失败时保留原文，避免错误猜测
	// 破坏本来就是 UTF-8 的 SQL。
	return s
}

func looksLikeUTF16Keyword(payload []byte, at int) bool {
	for _, kw := range sqlKeywords {
		if at+len(kw)*2 > len(payload) {
			continue
		}
		ok := true
		for i := 0; i < len(kw); i++ {
			if payload[at+i*2] != kw[i] || payload[at+i*2+1] != 0 {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func looksLikeASCIIKeyword(payload []byte, at int) bool {
	for _, kw := range sqlKeywords {
		if at+len(kw) > len(payload) {
			continue
		}
		ok := true
		for i := 0; i < len(kw); i++ {
			c := payload[at+i]
			if c != kw[i] && c != kw[i]+32 {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// isPlausibleSQL 校验满足最短长度且以关键字开头。
func isPlausibleSQL(sql string) bool {
	if len(strings.TrimSpace(sql)) < minSQLLen {
		return false
	}
	upper := strings.ToUpper(strings.TrimSpace(sql))
	for _, kw := range sqlKeywords {
		if strings.HasPrefix(upper, kw) {
			return true
		}
	}
	return false
}

// asciiOf 提取字节流中的可打印 ASCII 文本（用于连接串/重定向地址解析）。
func asciiOf(data []byte) string {
	var b strings.Builder
	for _, c := range data {
		if c >= 0x20 && c < 0x7F {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// processNameForPort 通过 GetExtendedTcpTable 把本机端口映射到进程映像名，
// 实现 SQLTracker 式的「哪个 exe 发出的 SQL」归因。
func processNameForPort(clientPort int) string {
	var size uint32
	// 第一次调用取所需缓冲区大小：预期返回 ERROR_INSUFFICIENT_BUFFER(122)。
	procGetExtendedTcpTable.Call(
		0, uintptr(unsafe.Pointer(&size)), 0,
		uintptr(windows.AF_INET), tcpTableOwnerPIDAll, 0)
	if size == 0 {
		return ""
	}
	buf := make([]byte, size)
	r1, _, _ := procGetExtendedTcpTable.Call(
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0,
		uintptr(windows.AF_INET), tcpTableOwnerPIDAll, 0)
	if r1 != 0 || len(buf) < 4 {
		return ""
	}
	entries := binary.LittleEndian.Uint32(buf[0:4])
	for i := uint32(0); i < entries; i++ {
		offset := 4 + i*24
		if int(offset+24) > len(buf) {
			break
		}
		// MIB_TCPROW_OWNER_PID: dwState(4) dwLocalAddr(4) dwLocalPort(4)
		// dwRemoteAddr(4) dwRemotePort(4) dwOwningPid(4)；端口字段为网络序
		// 大端，取前两个字节。
		localPort := int(buf[offset+8])<<8 | int(buf[offset+9])
		if localPort != clientPort {
			continue
		}
		pid := binary.LittleEndian.Uint32(buf[offset+20 : offset+24])
		return exeNameOfPID(pid)
	}
	return ""
}

func exeNameOfPID(pid uint32) string {
	if cached, ok := pidNameCache.Load(pid); ok {
		return cached.(string)
	}
	name := queryExeName(pid)
	if name == "" {
		name = fmt.Sprintf("PID %d", pid)
	}
	pidNameCache.Store(pid, name)
	return name
}

func queryExeName(pid uint32) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(handle)
	buf := make([]uint16, 512)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil {
		return ""
	}
	return filepath.Base(windows.UTF16ToString(buf[:size]))
}

var pidNameCache sync.Map
