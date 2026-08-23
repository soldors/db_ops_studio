package ssh_terminal

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// ConnState 终端连接状态。
type ConnState uint8

const (
	StateIdle       ConnState = iota // 未连接
	StateConnecting                  // 连接中
	StateConnected                   // 已连接
	StateClosed                      // 已断开（含连接失败）
)

func (s ConnState) String() string {
	switch s {
	case StateIdle:
		return "未连接"
	case StateConnecting:
		return "连接中"
	case StateConnected:
		return "已连接"
	default:
		return "已断开"
	}
}

// 引擎可调参数。
const (
	dialTimeout     = 8 * time.Second
	keepalivePeriod = 30 * time.Second
	readBufSize     = 32 * 1024
)

// EngineConfig 来自设置中心 SSH Profile。
type EngineConfig struct {
	Name     string
	Host     string
	Port     int
	User     string
	Password string
}

func (c EngineConfig) Addr() string {
	port := c.Port
	if port <= 0 {
		port = 22
	}
	return net.JoinHostPort(c.Host, strconv.Itoa(port))
}

// DisplayTarget 返回 user@host:port 形式的展示串。
func (c EngineConfig) DisplayTarget() string {
	user := c.User
	if user != "" {
		user += "@"
	}
	return user + c.Addr()
}

// Engine 管理一条 SSH 会话：拨号 → PTY → Shell → 双向泵浦。
//
// 线程模型：
//   - OnOutput 仅在专用读 goroutine 中触发；
//   - Write/Resize/Stop 并发安全；
//   - OnState 可能在任意 goroutine 触发，视图层需自行收敛到帧循环。
type Engine struct {
	cfg EngineConfig

	mu      sync.Mutex
	client  *ssh.Client
	session *ssh.Session
	stdin   io.WriteCloser
	state   ConnState
	cols    int
	rows    int
	started bool

	stopCh    chan struct{}
	doneCh    chan struct{}
	closeOnce sync.Once

	// OnOutput 输出回调（PTY 原始字节，含转义序列）。
	OnOutput func([]byte)
	// OnState 状态迁移回调，detail 为人类可读原因。
	OnState func(state ConnState, detail string)
}

// NewEngine 创建引擎。Start 之前处于 Idle。
func NewEngine(cfg EngineConfig) *Engine {
	return &Engine{
		cfg:    cfg,
		state:  StateIdle,
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
}

// Config 返回当前连接配置副本。
func (e *Engine) Config() EngineConfig { return e.cfg }

// State 返回当前状态。
func (e *Engine) State() ConnState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state
}

// Client 暴露底层 ssh.Client（供 SFTP 复用），未建立时返回 nil。
func (e *Engine) Client() *ssh.Client {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.client
}

// Start 发起连接并打开交互式 Shell。
// cols/rows 是初始终端尺寸；连接成功后进入 Connected。
func (e *Engine) Start(cols, rows int) error {
	e.mu.Lock()
	if e.started {
		e.mu.Unlock()
		return errors.New("SSH 会话已在进行中")
	}
	if e.cfg.Host == "" || e.cfg.User == "" {
		e.mu.Unlock()
		return errors.New("主机或用户名为空")
	}
	if cols < 2 {
		cols = 80
	}
	if rows < 2 {
		rows = 24
	}
	e.started = true
	e.cols, e.rows = cols, rows
	e.stopCh = make(chan struct{})
	e.doneCh = make(chan struct{})
	e.setStateLocked(StateConnecting, "正在连接 "+e.cfg.Addr())
	e.mu.Unlock()

	go e.run()
	return nil
}

// run 是连接主流程（独立 goroutine），失败统一走 markClosed。
func (e *Engine) run() {
	defer close(e.doneCh)

	addr := e.cfg.Addr()
	conn, err := net.DialTimeout("tcp", addr, dialTimeout)
	if err == nil {
		cConf := &ssh.ClientConfig{
			User:            e.cfg.User,
			Auth:            []ssh.AuthMethod{ssh.Password(e.cfg.Password)},
			HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // 与设置中心测试一致的内网策略
			Timeout:         dialTimeout,
		}
		var cConn ssh.Conn
		var chans <-chan ssh.NewChannel
		var reqs <-chan *ssh.Request
		cConn, chans, reqs, err = ssh.NewClientConn(conn, addr, cConf)
		if err == nil {
			client := ssh.NewClient(cConn, chans, reqs)
			sess, err2 := client.NewSession()
			// 管道必须在 Shell() 之前获取。
			var stdin io.WriteCloser
			var stdout, stderr io.Reader
			if err2 == nil {
				stdin, err2 = sess.StdinPipe()
				stdout, _ = sess.StdoutPipe()
				stderr, _ = sess.StderrPipe()
			}
			if err2 != nil {
				err = fmt.Errorf("打开会话失败: %w", err2)
				client.Close()
			} else if err3 := sess.RequestPty("xterm-256color", e.rows, e.cols, ssh.TerminalModes{ssh.ECHO: 1}); err3 != nil {
				err = fmt.Errorf("申请 PTY 失败: %w", err3)
				sess.Close()
				client.Close()
			} else if err4 := sess.Shell(); err4 != nil {
				err = fmt.Errorf("启动 shell 失败: %w", err4)
				sess.Close()
				client.Close()
			} else {
				e.mu.Lock()
				e.client = client
				e.session = sess
				e.stdin = stdin
				e.state = StateConnected
				detail := "已连接 " + e.cfg.DisplayTarget()
				onState := e.OnState
				stopCh := e.stopCh
				e.mu.Unlock()

				if onState != nil {
					onState(StateConnected, detail)
				}

				go e.readLoop(stdout, "stdout")
				go e.readLoop(stderr, "stderr")
				go e.keepaliveLoop(stopCh)
				go e.awaitClose(stopCh, client, sess, stdin)

				return
			}
		} else {
			conn.Close()
			err = fmt.Errorf("SSH 握手失败: %w", err)
		}
	}
	e.markClosed(err.Error())
}

// readLoop 把一路输出泵给 OnOutput；EOF/错误时结束连接。
func (e *Engine) readLoop(r io.Reader, tag string) {
	buf := make([]byte, readBufSize)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			out := make([]byte, n)
			copy(out, buf[:n])
			e.mu.Lock()
			onOutput := e.OnOutput
			state := e.state
			e.mu.Unlock()
			if onOutput != nil && state == StateConnected {
				onOutput(out)
			}
		}
		if err != nil {
			if err != io.EOF && e.State() == StateConnected {
				e.markClosed(tag + " 读取中断: " + err.Error())
			} else if e.State() == StateConnected {
				e.markClosed("远程主机关闭了会话")
			}
			return
		}
	}
}

// keepaliveLoop 周期探测链路存活。
func (e *Engine) keepaliveLoop(stopCh chan struct{}) {
	ticker := time.NewTicker(keepalivePeriod)
	defer ticker.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			client := e.Client()
			if client == nil {
				return
			}
			_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
			if err != nil && e.State() == StateConnected {
				e.markClosed("连接超时: " + err.Error())
				return
			}
		}
	}
}

// awaitClose 阻塞等待主动停止信号并清理资源。
func (e *Engine) awaitClose(stopCh chan struct{}, client *ssh.Client, sess *ssh.Session, stdin io.WriteCloser) {
	<-stopCh
	if stdin != nil {
		_ = stdin.Close()
	}
	if sess != nil {
		_ = sess.Close()
	}
	if client != nil {
		_ = client.Close()
	}
}

// Write 向 PTY stdin 写入数据（键盘输入 / 宏命令 / 粘贴）。
func (e *Engine) Write(p []byte) error {
	e.mu.Lock()
	stdin := e.stdin
	connected := e.state == StateConnected
	e.mu.Unlock()
	if !connected || stdin == nil {
		return errors.New("SSH 未连接")
	}
	_, err := stdin.Write(p)
	return err
}

// Resize 转发窗口尺寸变化到远端。
func (e *Engine) Resize(cols, rows int) error {
	e.mu.Lock()
	sess, connected := e.session, e.state == StateConnected
	if connected {
		e.cols, e.rows = cols, rows
	}
	e.mu.Unlock()
	if !connected || sess == nil {
		return errors.New("SSH 未连接")
	}
	return sess.WindowChange(rows, cols)
}

// Stop 用户主动断开。幂等。
func (e *Engine) Stop() {
	e.closeOnce.Do(func() {
		close(e.stopCh)
	})
	e.mu.Lock()
	wasStarted := e.started
	e.started = false
	e.client = nil
	e.session = nil
	e.stdin = nil
	e.state = StateIdle
	e.mu.Unlock()
	if wasStarted {
		// 等待 run 结束避免资源竞争泄漏。
		select {
		case <-e.doneCh:
		case <-time.After(2 * time.Second):
		}
		e.notifyState(StateIdle, "已断开 "+e.cfg.DisplayTarget())
	}
}

// markClosed 连接异常终止的统一出口。
func (e *Engine) markClosed(reason string) {
	e.mu.Lock()
	notify := e.state == StateConnected || e.state == StateConnecting
	e.state = StateClosed
	e.started = false
	e.client = nil
	e.session = nil
	e.stdin = nil
	e.mu.Unlock()
	e.closeOnce.Do(func() { close(e.stopCh) })
	if notify {
		e.notifyState(StateClosed, reason)
	}
}

func (e *Engine) setStateLocked(s ConnState, detail string) {
	e.state = s
}

func (e *Engine) notifyState(s ConnState, detail string) {
	e.mu.Lock()
	onState := e.OnState
	e.mu.Unlock()
	if onState != nil {
		onState(s, detail)
	}
}
