package oracle_profiler

import (
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"db_ops_studio/internal/diagnostics"
)

// 网络嗅探捕获器（SQLTracker 同款方案）：Windows 原生 raw socket +
// SIO_RCVALL 抓取本机网卡上的全部 IPv4 流量，解析 IP/TCP 头，
// 交由 TCP 重组器与 TNS 解析器提取 SQL。需要管理员权限；无需改动
// HIS6 的任何配置，无需数据库目录权限。

// sioRcvall 是 SIO_RCVALL IOCTL 码（.NET IOControlCode.ReceiveAll 同值）。
const sioRcvall = 0x98000001

var procWSAIoctl = windows.NewLazySystemDLL("ws2_32.dll").NewProc("WSAIoctl")

// SnifferConfig 嗅探启动参数。
type SnifferConfig struct {
	// Addresses 为本机非回环 IPv4 地址列表；空表示自动枚举全部。
	Addresses  []string
	ServerPort int // 目标端口过滤（0 = 默认 1521）
	Events     chan TraceEvent
	OnEvent    func()
	// OnStats 每批统计回调。
	OnStats func(ipPkts, tcpSegments, portSegments, reassembledBytes int64)
}

// Sniffer 运行中的嗅探器。
type Sniffer struct {
	cfg      SnifferConfig
	mu       sync.Mutex
	wg       sync.WaitGroup
	sockets  []windows.Handle
	parsers  map[tcpStreamKey]*tnsParser
	closed   atomic.Bool
	reasm    *tcpReassembler
	captured atomic.Int64

	ipPkts       atomic.Int64
	tcpSegments  atomic.Int64
	portSegments atomic.Int64
	reasmBytes   atomic.Int64
}

// LocalIPv4Addresses 枚举本机全部非回环 IPv4 地址。
func LocalIPv4Addresses() []string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []string
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() || ipNet.IP.To4() == nil {
			continue
		}
		out = append(out, ipNet.IP.String())
	}
	return out
}

// StartSniffer 启动嗅探：每个网卡地址一个 raw socket（SIO_RCVALL）。
// SIO_RCVALL 需要管理员权限。
func StartSniffer(cfg SnifferConfig) (*Sniffer, error) {
	if cfg.Events == nil {
		return nil, fmt.Errorf("events channel is nil")
	}
	if cfg.ServerPort <= 0 {
		cfg.ServerPort = 1521
	}
	addresses := cfg.Addresses
	if len(addresses) == 0 {
		addresses = LocalIPv4Addresses()
		if len(addresses) == 0 {
			return nil, fmt.Errorf("未找到本机 IPv4 地址")
		}
	}
	s := &Sniffer{cfg: cfg, parsers: make(map[tcpStreamKey]*tnsParser)}
	s.reasm = newTCPReassembler(s)
	started := 0
	for _, addr := range addresses {
		h, err := openRcvallSocket(addr)
		if err != nil {
			diagnostics.Oraclef("sniffer.open_error addr=%s error=%q", addr, err.Error())
			continue
		}
		s.mu.Lock()
		s.sockets = append(s.sockets, h)
		s.mu.Unlock()
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.rxLoop(h)
		}()
		started++
	}
	if started == 0 {
		return nil, fmt.Errorf("raw socket 打开失败：请以管理员身份运行（SIO_RCVALL 需要管理员权限）")
	}
	diagnostics.Oraclef("sniffer.start addrs=%d/%d port=%d", started, len(addresses), cfg.ServerPort)
	return s, nil
}

// openRcvallSocket 打开绑定到指定地址的 raw socket 并开启 SIO_RCVALL。
func openRcvallSocket(addr string) (windows.Handle, error) {
	h, err := windows.Socket(windows.AF_INET, windows.SOCK_RAW, windows.IPPROTO_IP)
	if err != nil {
		return 0, err
	}
	var sin windows.SockaddrInet4
	ip := net.ParseIP(addr).To4()
	if ip != nil {
		copy(sin.Addr[:], ip)
	}
	if err := windows.Bind(windows.Handle(h), &sin); err != nil {
		windows.Closesocket(windows.Handle(h))
		return 0, err
	}
	var in, out uint32
	on := uint32(1)
	r1, _, _ := procWSAIoctl.Call(
		uintptr(h), sioRcvall,
		uintptr(unsafe.Pointer(&on)), 4,
		uintptr(unsafe.Pointer(&out)), 4,
		uintptr(unsafe.Pointer(&in)), 0, 0)
	if r1 != 0 {
		windows.Closesocket(windows.Handle(h))
		return 0, fmt.Errorf("WSAIoctl(SIO_RCVALL) 失败（需要管理员权限）")
	}
	return windows.Handle(h), nil
}

// Stop 关闭全部 socket。
func (s *Sniffer) Stop() {
	if s == nil || !s.closed.CompareAndSwap(false, true) {
		return
	}
	s.mu.Lock()
	for _, h := range s.sockets {
		windows.Closesocket(h)
	}
	s.sockets = nil
	s.mu.Unlock()
	s.wg.Wait()
	s.mu.Lock()
	for _, p := range s.parsers {
		if p.rawDump != nil {
			p.rawDump.close()
		}
	}
	s.parsers = make(map[tcpStreamKey]*tnsParser)
	s.mu.Unlock()
	diagnostics.Oraclef("sniffer.stop ip=%d tcp=%d port=%d bytes=%d",
		s.ipPkts.Load(), s.tcpSegments.Load(), s.portSegments.Load(), s.reasmBytes.Load())
}

// Stats 返回 [IP包, TCP段, 命中端口段, 重组字节] 统计。
func (s *Sniffer) Stats() (ipPkts, tcpSegments, portSegments, reassembledBytes int64) {
	return s.ipPkts.Load(), s.tcpSegments.Load(), s.portSegments.Load(), s.reasmBytes.Load()
}

// rxLoop 单 socket 收包循环。
func (s *Sniffer) rxLoop(h windows.Handle) {
	buf := make([]byte, 65536)
	for {
		n, _, err := windows.Recvfrom(h, buf, 0)
		if err != nil {
			if s.closed.Load() {
				return
			}
			diagnostics.Oraclef("sniffer.recv_error error=%q", err.Error())
			return
		}
		if s.closed.Load() {
			return
		}
		if n > 0 {
			s.processPacket(buf[:n])
		}
	}
}

// processPacket IPv4 包 → TCP 段 → 重组器。
func (s *Sniffer) processPacket(packet []byte) {
	if len(packet) < 20 {
		return
	}
	if packet[0]>>4 != 4 {
		return
	}
	total := int(binary.BigEndian.Uint16(packet[2:4]))
	if total >= 20 && total < len(packet) {
		packet = packet[:total]
	}
	ihl := int(packet[0]&0x0F) * 4
	if len(packet) < ihl+20 || packet[9] != 6 {
		return
	}
	s.ipPkts.Add(1)
	srcIP := net.IPv4(packet[12], packet[13], packet[14], packet[15])
	dstIP := net.IPv4(packet[16], packet[17], packet[18], packet[19])
	tcp := packet[ihl:]
	if len(tcp) < 20 {
		return
	}
	srcPort := int(binary.BigEndian.Uint16(tcp[0:2]))
	dstPort := int(binary.BigEndian.Uint16(tcp[2:4]))
	seq := binary.BigEndian.Uint32(tcp[4:8])
	thl := int(tcp[12]>>4) * 4
	if thl < 20 || len(tcp) < thl {
		return
	}
	payload := tcp[thl:]
	if len(payload) == 0 {
		return
	}
	s.tcpSegments.Add(1)
	if s.cfg.ServerPort <= 0 || dstPort == s.cfg.ServerPort || srcPort == s.cfg.ServerPort {
		s.portSegments.Add(1)
		key := tcpStreamKey{src: srcIP.String(), sport: uint16(srcPort), dst: dstIP.String(), dport: uint16(dstPort)}
		s.reasm.feed(key, seq, payload)
	}
}

// tcpStreamKey 一条 TCP 流的四元组。
type tcpStreamKey struct {
	src   string
	sport uint16
	dst   string
	dport uint16
}

// tcpReassembler 流级 TCP 重组（对齐 SQLTracker：seq 追踪 + 乱序缓冲）。
type tcpReassembler struct {
	sniffer *Sniffer
	mu      sync.Mutex
	streams map[tcpStreamKey]*tcpStreamState
}

type tcpStreamState struct {
	expected     uint32
	init         bool
	pending      map[uint32][]byte
	pendingBytes int
}

func newTCPReassembler(s *Sniffer) *tcpReassembler {
	return &tcpReassembler{sniffer: s, streams: make(map[tcpStreamKey]*tcpStreamState)}
}

func (r *tcpReassembler) feed(key tcpStreamKey, seq uint32, payload []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.streams[key]
	if !ok {
		if len(r.streams) >= 4096 {
			return
		}
		st = &tcpStreamState{pending: make(map[uint32][]byte)}
		r.streams[key] = st
	}
	if !st.init {
		st.expected = seq
		st.init = true
	}
	if seq < st.expected {
		overlap := st.expected - seq
		if overlap >= uint32(len(payload)) {
			return
		}
		payload = payload[overlap:]
		seq = st.expected
	} else if seq > st.expected {
		if !queuePending(st, seq, payload) {
			// 大量乱序：丢包或流已失效，重置该流。
			st.pending = make(map[uint32][]byte)
			st.pendingBytes = 0
			st.expected = seq
			st.init = true
			st.expected += uint32(len(payload))
			r.emit(key, payload)
			return
		}
		return
	}
	st.expected += uint32(len(payload))
	r.emit(key, payload)
	for {
		next, ok := st.pending[st.expected]
		if !ok {
			break
		}
		delete(st.pending, st.expected)
		st.pendingBytes -= len(next)
		st.expected += uint32(len(next))
		r.emit(key, next)
	}
}

func queuePending(st *tcpStreamState, seq uint32, payload []byte) bool {
	if len(st.pending) >= 256 || st.pendingBytes+len(payload) > 1024*1024 {
		return false
	}
	st.pending[seq] = payload
	st.pendingBytes += len(payload)
	return true
}

func (r *tcpReassembler) emit(key tcpStreamKey, payload []byte) {
	s := r.sniffer
	s.reasmBytes.Add(int64(len(payload)))
	// 仅客户端→服务端方向（目标端口=监听端口）交给 TNS 解析器。
	if int(key.dport) != s.cfg.ServerPort {
		if int(key.sport) == s.cfg.ServerPort {
			s.flowResponse(key)
		}
		return
	}
	s.flowParse(key, payload)
}

// flowParse 按流分发字节给 TNS 解析器（每条客户端连接一个实例，串行 feed）。
func (s *Sniffer) flowParse(key tcpStreamKey, payload []byte) {
	s.mu.Lock()
	p, ok := s.parsers[key]
	if !ok {
		p = &tnsParser{}
		p.emitFn = func(sql, parameters string, durationMS float64, now time.Time) {
			s.emitCaptured(key, sql, parameters, durationMS, now)
		}
		p.flowClientPort = int(key.sport)
		p.rawDump = &rawTNSDump{}
		s.parsers[key] = p
		if len(s.parsers) > 4096 {
			for k := range s.parsers {
				if k != key {
					delete(s.parsers, k)
					break
				}
			}
		}
	}
	s.mu.Unlock()
	p.feed(payload)
}

func (s *Sniffer) flowResponse(key tcpStreamKey) {
	reverse := tcpStreamKey{src: key.dst, sport: key.dport, dst: key.src, dport: key.sport}
	s.mu.Lock()
	p := s.parsers[reverse]
	s.mu.Unlock()
	if p != nil {
		p.response(time.Now())
	}
}

// emitCaptured 将嗅探到的一条 SQL 转成事件上抛。
func (s *Sniffer) emitCaptured(key tcpStreamKey, sql, parameters string, durationMS float64, now time.Time) {
	if s.closed.Load() {
		return
	}
	exe := processNameForPort(int(key.sport))
	ev := TraceEvent{
		Timestamp:  now,
		EventClass: "SQL",
		Status:     "COMPLETED",
		DurationMS: durationMS,
		Program:    exe,
		Machine:    key.src,
		SQLText:    sql,
		Parameters: parameters,
		SQLID:      fmt.Sprintf("%08X", fnv32(sql)),
		Message:    fmt.Sprintf("嗅探 %s:%d → %s:%d", key.src, key.sport, key.dst, key.dport),
	}
	s.captured.Add(1)
	select {
	case s.cfg.Events <- ev:
	default:
	}
	if s.cfg.OnEvent != nil {
		s.cfg.OnEvent()
	}
}
