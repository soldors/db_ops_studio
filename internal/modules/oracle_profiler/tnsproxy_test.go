package oracle_profiler

import (
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"
)

// tnsDataPacket 构造一个 TNS DATA 包（头 8 字节 + 数据标志 2 字节 + 负载）。
func tnsDataPacket(payload string) []byte {
	total := tnsHeaderLen + 2 + len(payload)
	buf := make([]byte, total)
	binary.BigEndian.PutUint16(buf[0:2], uint16(total))
	buf[4] = tnsTypeData
	copy(buf[tnsHeaderLen+2:], payload)
	return buf
}

func startFakeServer(t *testing.T, response []byte) (addr string, got chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("fake server listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	got = make(chan string, 8)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 64*1024)
		for {
			n, err := conn.Read(buf)
			if n > 0 {
				select {
				case got <- string(buf[:n]):
				default:
				}
			}
			if err != nil {
				return
			}
			if len(response) > 0 {
				conn.Write(response)
			}
		}
	}()
	return ln.Addr().String(), got
}

func TestTNSProxyForwardsAndCapturesSQL(t *testing.T) {
	srvAddr, srvSeen := startFakeServer(t, []byte{0, 10, 6, 0, 0, 0, 0, 0, 0, 0})

	events := make(chan TraceEvent, 16)
	targetHost, targetPort, _ := net.SplitHostPort(srvAddr)
	proxy, err := StartTNSProxy(TNSProxyConfig{
		ListenPort: 0, // 随机端口
		TargetHost: targetHost,
		TargetPort: atoi(targetPort),
		Events:     events,
	})
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer proxy.Stop()
	proxyAddr := proxy.listener.Addr().String()

	client, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Fatalf("client dial: %v", err)
	}
	defer client.Close()

	sql := "SELECT * FROM HIS_PATIENT WHERE ID = 100"
	if _, err := client.Write(tnsDataPacket(sql)); err != nil {
		t.Fatalf("client write: %v", err)
	}

	// 转发完整性：假服务端收到的字节应与发送的包一致。
	select {
	case seen := <-srvSeen:
		if seen != string(tnsDataPacket(sql)) {
			t.Fatalf("forwarded bytes mismatch: %d bytes", len(seen))
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("server did not receive forwarded packet")
	}

	// SQL 捕获：代理应从客户端方向的 DATA 包提取出语句。
	select {
	case ev := <-events:
		if !strings.Contains(strings.ToLower(ev.SQLText), "his_patient") {
			t.Fatalf("captured SQLText = %q", ev.SQLText)
		}
		if ev.Program == "" {
			t.Fatalf("program attribution missing")
		}
		if ev.EventClass != "SQL" {
			t.Fatalf("event class = %q", ev.EventClass)
		}
		if ev.DurationMS < 0 {
			t.Fatalf("duration = %.3f, must not be negative", ev.DurationMS)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("SQL event not captured")
	}

	// 去重：300ms 窗口内重复语句只上报一次。
	if _, err := client.Write(tnsDataPacket(sql)); err != nil {
		t.Fatalf("client rewrite: %v", err)
	}
	select {
	case ev := <-events:
		t.Fatalf("duplicate SQL emitted within dedupe window: %q", ev.SQLText)
	case <-time.After(500 * time.Millisecond):
	}
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
