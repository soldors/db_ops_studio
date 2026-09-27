package ssh_terminal

import (
	"context"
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
	// stopWaitGrace 是 Stop 在 run.cancel() 之后还能等多久才认它已经退了。cancel 只
	// 保证「下一步别开始」，救不了卡在远端读上的那个 goroutine；没有这一档，一个死
	// 连接就能把退出预算整个吃光。
	stopWaitGrace = 2 * time.Second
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

	active *engineRun

	// OnOutput 输出回调（PTY 原始字节，含转义序列）。
	OnOutput func([]byte)
	// OnState 状态迁移回调，detail 为人类可读原因。
	OnState func(state ConnState, detail string)
}

type engineRun struct {
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
}

// NewEngine 创建引擎。Start 之前处于 Idle。
func NewEngine(cfg EngineConfig) *Engine {
	return &Engine{
		cfg:   cfg,
		state: StateIdle,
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
	if e.active != nil {
		select {
		case <-e.active.done:
		default:
			e.mu.Unlock()
			return errors.New("SSH 会话已在进行中")
		}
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
	ctx, cancel := context.WithCancel(context.Background())
	r := &engineRun{ctx: ctx, cancel: cancel, done: make(chan struct{})}
	e.active = r
	e.setStateLocked(StateConnecting, "正在连接 "+e.cfg.Addr())
	e.mu.Unlock()

	go e.run(r, cols, rows)
	return nil
}

// run 是连接主流程（独立 goroutine），失败统一走 markClosed。
func (e *Engine) run(r *engineRun, cols, rows int) {
	defer close(r.done)
	defer r.cancel()

	addr := e.cfg.Addr()
	conn, err := (&net.Dialer{Timeout: dialTimeout}).DialContext(r.ctx, "tcp", addr)
	if err == nil {
		defer conn.Close()
		// Cancellation must also interrupt SSH handshake and PTY requests.
		cancelDone := make(chan struct{})
		go func() {
			select {
			case <-r.ctx.Done():
				_ = conn.Close()
			case <-cancelDone:
			}
		}()
		defer close(cancelDone)
		_ = conn.SetDeadline(time.Now().Add(dialTimeout))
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
			} else if err3 := sess.RequestPty("xterm-256color", rows, cols, ssh.TerminalModes{ssh.ECHO: 1}); err3 != nil {
				err = fmt.Errorf("申请 PTY 失败: %w", err3)
				sess.Close()
				client.Close()
			} else if err4 := sess.Shell(); err4 != nil {
				err = fmt.Errorf("启动 shell 失败: %w", err4)
				sess.Close()
				client.Close()
			} else {
				e.mu.Lock()
				if e.active != r || r.ctx.Err() != nil {
					e.mu.Unlock()
					_ = sess.Close()
					_ = client.Close()
					return
				}
				e.client = client
				e.session = sess
				e.stdin = stdin
				e.state = StateConnected
				detail := "已连接 " + e.cfg.DisplayTarget()
				onState := e.OnState
				e.mu.Unlock()
				_ = conn.SetDeadline(time.Time{})

				if onState != nil {
					onState(StateConnected, detail)
				}

				var workers sync.WaitGroup
				workers.Add(3)
				go func() { defer workers.Done(); e.readLoop(r, stdout, "stdout") }()
				go func() { defer workers.Done(); e.readLoop(r, stderr, "stderr") }()
				go func() { defer workers.Done(); e.keepaliveLoop(r, client) }()
				<-r.ctx.Done()
				_ = stdin.Close()
				_ = sess.Close()
				_ = client.Close()
				_ = conn.Close()
				workers.Wait()
				return
			}
		} else {
			conn.Close()
			err = fmt.Errorf("SSH 握手失败: %w", err)
		}
	}
	if err != nil {
		e.markClosed(r, err.Error())
	}
}

// readLoop 把一路输出泵给 OnOutput；EOF/错误时结束连接。
func (e *Engine) readLoop(run *engineRun, r io.Reader, tag string) {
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
			if onOutput != nil && state == StateConnected && run.ctx.Err() == nil {
				onOutput(out)
			}
		}
		if err != nil {
			if err != io.EOF && e.State() == StateConnected {
				e.markClosed(run, tag+" 读取中断: "+err.Error())
			} else if e.State() == StateConnected {
				e.markClosed(run, "远程主机关闭了会话")
			}
			return
		}
	}
}

// keepaliveLoop 周期探测链路存活。
func (e *Engine) keepaliveLoop(run *engineRun, client *ssh.Client) {
	ticker := time.NewTicker(keepalivePeriod)
	defer ticker.Stop()
	for {
		select {
		case <-run.ctx.Done():
			return
		case <-ticker.C:
			_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
			if err != nil && e.State() == StateConnected {
				e.markClosed(run, "连接超时: "+err.Error())
				return
			}
		}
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
//
// ctx 是调用方的退出预算：run.cancel() 只保证「下一步别开始」，救不了正卡在远端读上的
// 那个 goroutine，所以等待要同时挂上 ctx 与 stopWaitGrace，谁先到算谁。之前只有那一条
// 2 秒定时器，几十页串行停机时最坏能攒出 2 秒 × 页数，把整条关闭链的预算吃光。
func (e *Engine) Stop(ctx context.Context) {
	e.mu.Lock()
	run := e.active
	wasStarted := e.started
	e.started = false
	e.client = nil
	e.session = nil
	e.stdin = nil
	e.state = StateIdle
	e.mu.Unlock()
	if run != nil {
		run.cancel()
		grace := time.NewTimer(stopWaitGrace)
		defer grace.Stop()
		// 等待 run 结束避免资源竞争泄漏。
		select {
		case <-run.done:
		case <-ctx.Done():
		case <-grace.C:
		}
		if wasStarted {
			e.notifyState(StateIdle, "已断开 "+e.cfg.DisplayTarget())
		}
	}
}

// markClosed 连接异常终止的统一出口。
func (e *Engine) markClosed(run *engineRun, reason string) {
	e.mu.Lock()
	if e.active != run || run.ctx.Err() != nil {
		e.mu.Unlock()
		return
	}
	notify := e.state == StateConnected || e.state == StateConnecting
	e.state = StateClosed
	e.started = false
	e.client = nil
	e.session = nil
	e.stdin = nil
	e.mu.Unlock()
	run.cancel()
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
