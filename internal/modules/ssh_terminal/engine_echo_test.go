package ssh_terminal

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// startEchoSSHServer 启动一个仅用于测试的本地 SSH 服务器：
// 密码认证（tester/secret），接受会话，shell 打开时输出横幅，
// 之后把收到的字节原样回显。返回监听地址。
func startEchoSSHServer(t *testing.T) string {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("生成主机密钥失败: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatalf("签名密钥失败: %v", err)
	}
	serverConf := &ssh.ServerConfig{
		PasswordCallback: func(conn ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if conn.User() == "tester" && string(password) == "secret" {
				return nil, nil
			}
			return nil, fmt.Errorf("认证失败")
		},
	}
	serverConf.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	t.Cleanup(func() { ln.Close() })

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				sconn, chans, reqs, err := ssh.NewServerConn(c, serverConf)
				if err != nil {
					c.Close()
					return
				}
				defer sconn.Close()
				go ssh.DiscardRequests(reqs)
				for newCh := range chans {
					if newCh.ChannelType() != "session" {
						newCh.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					ch, chReqs, _ := newCh.Accept()
					go handleEchoSession(ch, chReqs)
				}
			}(conn)
		}
	}()
	return ln.Addr().String()
}

func handleEchoSession(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer ch.Close()
	var shellOpen bool
	for req := range reqs {
		switch req.Type {
		case "pty-req":
			req.Reply(true, nil)
		case "shell":
			shellOpen = true
			req.Reply(true, nil)
			io.WriteString(ch, "\r\n== echo test banner ==\r\n")
			go func() {
				buf := make([]byte, 1024)
				for {
					n, err := ch.Read(buf)
					if n > 0 {
						if _, werr := ch.Write(buf[:n]); werr != nil {
							return
						}
					}
					if err != nil {
						return
					}
				}
			}()
		case "window-change":
			req.Reply(true, nil)
		default:
			if req.WantReply {
				req.Reply(shellOpen, nil)
			}
		}
	}
}

func waitForState(t *testing.T, e *Engine, want ConnState, timeout time.Duration) ConnState {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if s := e.State(); s == want {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("等待状态 %v 超时，当前 %v", want, e.State())
	return e.State()
}

func collectOutput(t *testing.T, ch <-chan []byte, deadline time.Duration) string {
	t.Helper()
	var sb strings.Builder
	timer := time.NewTimer(deadline)
	defer timer.Stop()
	for {
		select {
		case b, ok := <-ch:
			if !ok {
				return sb.String()
			}
			sb.Write(b)
			if strings.Contains(sb.String(), "ping123") {
				return sb.String()
			}
		case <-timer.C:
			return sb.String()
		}
	}
}

func TestEngineConnectAndEcho(t *testing.T) {
	addr := startEchoSSHServer(t)
	host, portStr, _ := net.SplitHostPort(addr)
	var port int
	fmt.Sscanf(portStr, "%d", &port)

	engine := NewEngine(EngineConfig{Name: "test", Host: host, Port: port, User: "tester", Password: "secret"})
	outputs := make(chan []byte, 256)
	engine.OnOutput = func(b []byte) {
		select {
		case outputs <- b:
		default:
		}
	}
	states := make(chan ConnState, 16)
	engine.OnState = func(s ConnState, detail string) {
		select {
		case states <- s:
		default:
		}
	}

	if err := engine.Start(80, 24); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForState(t, engine, StateConnected, 8*time.Second)
	if engine.Client() == nil {
		t.Fatal("Connected 后 Client() 不应为 nil")
	}

	banner := collectOutput(t, outputs, 5*time.Second)
	if !strings.Contains(banner, "echo test banner") {
		t.Fatalf("未收到横幅: %q", banner)
	}

	// 写入并期待回显。
	engine.Write([]byte("ping123"))
	echoed := collectOutput(t, outputs, 5*time.Second)
	if !strings.Contains(echoed, "ping123") {
		t.Fatalf("未收到回显: %q", echoed)
	}

	// 尺寸变化不应报错。
	if err := engine.Resize(100, 30); err != nil {
		t.Fatalf("Resize: %v", err)
	}

	engine.Stop(context.Background())
	waitForState(t, engine, StateIdle, 3*time.Second)
	if engine.Client() != nil {
		t.Fatal("Stop 后 Client() 应为 nil")
	}
}

func TestEngineWrongPassword(t *testing.T) {
	addr := startEchoSSHServer(t)
	host, portStr, _ := net.SplitHostPort(addr)
	var port int
	fmt.Sscanf(portStr, "%d", &port)

	engine := NewEngine(EngineConfig{Host: host, Port: port, User: "tester", Password: "wrong"})
	closed := make(chan string, 1)
	engine.OnState = func(s ConnState, detail string) {
		if s == StateClosed {
			select {
			case closed <- detail:
			default:
			}
		}
	}
	if err := engine.Start(80, 24); err != nil {
		t.Fatalf("Start 应异步报告失败: %v", err)
	}
	select {
	case detail := <-closed:
		if !strings.Contains(detail, "握手失败") && !strings.Contains(detail, "认证") {
			t.Logf("断开原因: %s", detail)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("错误密码未触发断开")
	}
	if engine.State() != StateClosed {
		t.Fatalf("状态=%v, 期望 Closed", engine.State())
	}
}
