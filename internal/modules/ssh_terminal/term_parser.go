package ssh_terminal

import (
	"unicode/utf8"
)

// termSink 是 VT 解析器的输出目标，由 TerminalGrid 实现。
type termSink interface {
	// Print 在光标处打印一个可打印字符（含 DECAWM 自动换行语义）。
	Print(r rune)
	// 控制字符。
	Bell()
	Backspace()
	HorizontalTab()
	CarriageReturn()
	LineFeed()
	// ESC 7/8 与 CSI s/u：保存/恢复光标。
	SaveCursor()
	RestoreCursor()
	// ESC D/E/M：索引/下一行/反向前滚（受滚动区约束）。
	Index()
	NextLine()
	ReverseIndex()
	// ESC c：整端复位。
	FullReset()
	// OSC 0/2 报告终端标题。
	SetTitle(title string)
	// 应答主机查询（如 CPR：ESC[<row>;<col>R）。写入 PTY stdin。
	Respond(s string)
	// CSI 派发。private 为 '?' '>' '=' '<' 或 0；params 已按 ';' 切分，
	// 缺省参数为 -1；final 是 0x40-0x7E 的终结字节。
	CSI(private byte, params []int, final byte)
	// 模式开关（DECSET/DECRST），mode 为 '?' 后的编号，enable 对应 h/l。
	SetMode(mode int, enable bool)
}

type vtState uint8

const (
	vtGround vtState = iota
	vtEscape
	vtEscapeIntermediate
	vtCsiEntry
	vtCsiParam
	vtCsiIntermediate
	vtCsiIgnore
	vtOscString
	vtOscEsc            // OSC 中收到 ESC，等待 '\' 组成 ST
	vtStringPassthrough // DCS/SOS/PM/APC：吞到 ST/BEL
)

const maxCSIParams = 16

// vtParser 把 PTY 输出字节流解析为 termSink 指令。
// 状态机覆盖 VT420/xterm 常用子集：ESC 序列、CSI（含私有序列）、OSC、
// DCS/SOS/PM/APC 直通串；无法识别的序列被安全吞掉，绝不阻塞输出流。
// vtParser 非并发安全：仅允许引擎读 goroutine 单线程调用。
type vtParser struct {
	sink  termSink
	state vtState

	private     byte    // CSI '?' '>' '=' '<'
	inter       [2]byte // 中间字节 0x20-0x2F
	interN      int
	params      [maxCSIParams]int
	paramN      int
	curHasDigit bool // 当前参数段是否出现过数字
	osc         []byte
	utf8Buf     []byte // 多字节 UTF-8 残余收集
}

// NewVTParser 创建绑定 sink 的解析器。
func NewVTParser(sink termSink) *vtParser {
	p := &vtParser{sink: sink}
	p.resetSequence()
	return p
}

func (p *vtParser) resetSequence() {
	p.state = vtGround
	p.private = 0
	p.interN = 0
	p.paramN = 1
	for i := range p.params {
		p.params[i] = -1
	}
	p.curHasDigit = false
}

// Feed 喂入任意长度的输出字节流。
func (p *vtParser) Feed(data []byte) {
	for i := 0; i < len(data); i++ {
		p.step(data[i])
	}
}

func (p *vtParser) setParam(idx, val int) {
	if idx < len(p.params) {
		p.params[idx] = val
	}
}

func (p *vtParser) pushParam() {
	if p.paramN < maxCSIParams {
		if p.curHasDigit {
			// 当前段已有数字。
		} else if p.params[p.paramN-1] == -1 {
			p.setParam(p.paramN-1, 0) // 空段视为 0
		}
	}
	p.paramN++
	if p.paramN > maxCSIParams {
		// 参数个数没有上限，计数器却必须夹住：params 是 [16]int，而 paramN 一旦涨到
		// 17，下一个数字字节就读 params[16]、终结字节就切 params[:17]，越界 panic 直接
		// 带走进程。字节流来自远端（且 HostKeyCallback 不校验主机键），17 段以上的
		// CSI 是任何人都能发出来的。超出部分按上面那条既有语义丢掉。
		p.paramN = maxCSIParams
	}
	p.curHasDigit = false
}

func (p *vtParser) step(b byte) {
	switch p.state {
	case vtGround:
		p.ground(b)
	case vtEscape:
		p.escape(b)
	case vtEscapeIntermediate:
		p.escapeIntermediate(b)
	case vtCsiEntry, vtCsiParam, vtCsiIntermediate:
		p.csiCollect(b)
	case vtCsiIgnore:
		switch {
		case b == 0x9C || b == 0x07: // ST / BEL 兜底
			p.resetSequence()
		case b == 0x1B:
			p.state = vtEscape
		}
	case vtOscString:
		p.oscString(b)
	case vtOscEsc:
		if b == '\\' { // ESC \ = ST
			p.dispatchOSC()
		} else {
			// 非 ST：丢弃整个串（保守处理）。
			p.osc = p.osc[:0]
			p.resetSequence()
			p.ground(b)
		}
	case vtStringPassthrough:
		switch b {
		case 0x07:
			p.resetSequence()
		case 0x1B:
			p.state = vtOscEsc // 复用两字节 ST 结尾判定
		}
	}
}

// ground 处理地面态字符与 C0 控制字符。
func (p *vtParser) ground(b byte) {
	switch {
	case b == 0x1B:
		p.utf8Buf = p.utf8Buf[:0]
		p.resetSequence()
		p.state = vtEscape
	case b == 0x07:
		p.sink.Bell()
	case b == 0x08:
		p.sink.Backspace()
	case b == 0x09:
		p.sink.HorizontalTab()
	case b == '\r':
		p.utf8Buf = p.utf8Buf[:0]
		p.sink.CarriageReturn()
	case b == '\n', b == 0x0B, b == 0x0C: // LF/VT/FF
		p.utf8Buf = p.utf8Buf[:0]
		p.sink.LineFeed()
	case b < 0x20:
		// 其余 C0（SO/SI/NAK 等）忽略。
	default:
		p.printByte(b)
	}
}

// printByte 处理可打印字节，聚合多字节 UTF-8 后输出完整 rune。
func (p *vtParser) printByte(b byte) {
	if b < 0x80 {
		p.sink.Print(rune(b))
		return
	}
	const maxUTF8 = utf8.UTFMax // 4
	p.utf8Buf = append(p.utf8Buf, b)
	r, size := utf8.DecodeRune(p.utf8Buf)
	switch {
	case r != utf8.RuneError && size > 0:
		p.sink.Print(r)
		p.utf8Buf = p.utf8Buf[:0]
	case size == 0 && len(p.utf8Buf) < maxUTF8:
		// 需要更多字节。
	case r == utf8.RuneError && size <= 1 && len(p.utf8Buf) >= maxUTF8:
		// 非法序列：丢弃并以替换符占位，避免错位。
		p.sink.Print(utf8.RuneError)
		p.utf8Buf = p.utf8Buf[:0]
	}
}

// escape 处理 ESC 后的第一个字节。
func (p *vtParser) escape(b byte) {
	switch b {
	case '[':
		p.resetSequence()
		p.state = vtCsiEntry
	case ']': // OSC
		p.resetSequence()
		p.osc = p.osc[:0]
		p.state = vtOscString
	case 'P', 'X', '^', '_': // DCS/SOS/PM/APC：直通吞掉
		p.resetSequence()
		p.state = vtStringPassthrough
	case '7':
		p.sink.SaveCursor()
		p.toGround()
	case '8':
		p.sink.RestoreCursor()
		p.toGround()
	case 'D':
		p.sink.Index()
		p.toGround()
	case 'E':
		p.sink.NextLine()
		p.toGround()
	case 'M':
		p.sink.ReverseIndex()
		p.toGround()
	case 'c':
		p.sink.FullReset()
		p.toGround()
	case '\\': // 独立 ST
		p.toGround()
	case '=', '>': // 数字小键盘模式，忽略
		p.toGround()
	case '(', ')', '*', '+', '#', '%', '/': // 字符集/行属性：吞一个后续字节
		p.state = vtEscapeIntermediate
	case 0x1B:
		p.resetSequence()
		p.state = vtEscape
	default:
		p.toGround()
	}
}

func (p *vtParser) escapeIntermediate(b byte) {
	if b >= 0x20 && b <= 0x2F {
		return // 继续收中间字节
	}
	p.toGround()
	p.ground(b)
}

func (p *vtParser) toGround() { p.state = vtGround }

// csiCollect 收集 CSI 参数/中间字节并在终结字节处派发。
func (p *vtParser) csiCollect(b byte) {
	switch {
	case b >= '0' && b <= '9':
		p.state = vtCsiParam
		cur := p.params[p.paramN-1]
		if cur < 0 {
			cur = 0
		}
		if nv := cur*10 + int(b-'0'); nv <= 32767 {
			p.setParam(p.paramN-1, nv)
		}
		p.curHasDigit = true
	case b == ';':
		p.pushParam()
		if p.state == vtCsiEntry {
			p.state = vtCsiParam
		}
	case b == ':':
		// 子参数（SGR 38:5:x 冒号形式）：并入当前段按 ';' 同等对待。
		p.pushParam()
	case b == '?', b == '>', b == '=', b == '<':
		if p.state == vtCsiEntry && p.paramN == 1 && !p.curHasDigit && p.private == 0 {
			p.private = b
			p.state = vtCsiParam
		} else {
			p.state = vtCsiIgnore
		}
	case b >= 0x20 && b <= 0x2F: // 中间字节
		if p.interN < len(p.inter) {
			p.inter[p.interN] = b
			p.interN++
		}
		p.state = vtCsiIntermediate
	case b >= 0x40 && b <= 0x7E: // 终结字节
		final := b
		params := make([]int, p.paramN)
		copy(params, p.params[:p.paramN])
		priv := p.private
		p.resetSequence()
		p.dispatchCSI(priv, params, final)
	case b == 0x1B:
		p.resetSequence()
		p.state = vtEscape
	case b == 0x18 || b == 0x1A: // CAN/SUB 中止
		p.resetSequence()
	case b < 0x20:
		// C0 控制字符在 CSI 中照常执行（VT 规范行为）。
		p.controlInSequence(b)
	case b >= 0x80:
		// 高位字节出现在 CSI 中：忽略。
	}
}

// controlInSequence 让 BS/TAB/CR/LF 在序列收集期间照常生效。
func (p *vtParser) controlInSequence(b byte) {
	switch b {
	case 0x08:
		p.sink.Backspace()
	case 0x09:
		p.sink.HorizontalTab()
	case '\r':
		p.sink.CarriageReturn()
	case '\n':
		p.sink.LineFeed()
	}
}

// dispatchCSI 将终结的 CSI 分发给 sink：DEC 私有序列走 SetMode，
// 其余进入 CSI 回调。
func (p *vtParser) dispatchCSI(private byte, params []int, final byte) {
	if private == '?' && (final == 'h' || final == 'l') {
		enable := final == 'h'
		for _, m := range params {
			if m >= 0 {
				p.sink.SetMode(m, enable)
			}
		}
		return
	}
	p.sink.CSI(private, params, final)
}

// oscString 收集 OSC 串直到 BEL 或 ESC\。
func (p *vtParser) oscString(b byte) {
	switch b {
	case 0x07:
		p.dispatchOSC()
	case 0x1B:
		p.state = vtOscEsc
	default:
		const maxOSCLen = 1024
		if len(p.osc) < maxOSCLen {
			p.osc = append(p.osc, b)
		}
	}
}

// dispatchOSC 解析已收集的 OSC 串：仅支持 0/2（窗口标题）。
func (p *vtParser) dispatchOSC() {
	defer func() {
		p.osc = p.osc[:0]
		p.resetSequence()
	}()
	if len(p.osc) < 2 {
		return
	}
	if p.osc[0] != '0' && p.osc[0] != '2' {
		return
	}
	if p.osc[1] != ';' {
		return
	}
	p.sink.SetTitle(string(p.osc[2:]))
}

// paramOr 返回 params[idx]，缺省时返回 def（VT 参数惯例）。
func paramOr(params []int, idx, def int) int {
	if idx < len(params) && params[idx] > 0 {
		return params[idx]
	}
	return def
}
