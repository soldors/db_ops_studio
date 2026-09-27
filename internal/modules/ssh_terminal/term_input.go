package ssh_terminal

import (
	"image"
	"image/color"
	"io"
	"strings"

	"gioui.org/f32"
	fontpkg "gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/theme"
)

// keyAction 是单个按键的翻译结果。
type keyAction struct {
	bytes     []byte // 发送到 PTY 的字节
	localPage int    // 非 0 时本地回滚翻页（±页）
	copySel   bool   // 复制当前选区
	paste     bool   // 请求系统剪贴板粘贴
}

// handleInput 注册并处理终端区全部输入：键盘翻译、鼠标选区、滚轮、剪贴板。
// 必须在度量完成后、绘制前调用（过滤器注册同时为下一帧武装输入路由）。
func (v *View) handleInput(gtx gio.Context) {
	v.handlePointer(gtx)
	v.handleClipboardRead(gtx)

	connected := v.phase == phaseConnected
	appCursor := v.gridAppCursorKeys()
	inAlt := v.gridInAlt()

	filters := v.keyFilters()
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.Event:
			act := translateKey(e, appCursor, v.selActive, inAlt)
			switch {
			case act.copySel:
				if v.copySelection(gtx) {
					v.setTransient("已复制选区")
					v.invalidateFrame()
				}
			case act.paste:
				gtx.Execute(clipboard.ReadCmd{Tag: &v.pasteTag})
			case act.localPage != 0:
				v.scrollBy(-act.localPage * v.termRows)
			case len(act.bytes) > 0:
				if connected {
					v.sendRaw(act.bytes)
				}
			}
		case key.EditEvent:
			// IME 提交 / 普通字符输入。Ctrl 组合产生的控制字符
			// （0x00-0x1F、0x7F）由命名键过滤器处理，这里只转发
			// 可打印文本，避免同一按键双发。
			txt := strings.Map(func(r rune) rune {
				if r < 0x20 || r == 0x7F {
					return -1
				}
				return r
			}, e.Text)
			if txt != "" && connected {
				v.sendRaw([]byte(txt))
			}
		}
	}
}

// keyFilters 构建本帧注册的按键过滤器集合。
// FocusFilter 使本标签可聚焦（接收 EditEvent，含中文 IME 提交）；
// 命名过滤器拦截功能键与 Ctrl 组合；其余字符以 EditEvent 到达。
func (v *View) keyFilters() []event.Filter {
	focus := &v.inputTag
	mk := func(name key.Name) key.Filter {
		return key.Filter{Focus: focus, Name: name}
	}
	ctrl := func(name key.Name) key.Filter {
		return key.Filter{Focus: focus, Required: key.ModCtrl, Name: name}
	}
	shiftPg := func(name key.Name) key.Filter {
		return key.Filter{Focus: focus, Required: key.ModShift, Name: name}
	}
	return []event.Filter{
		key.FocusFilter{Target: focus},
		mk(key.NameReturn),
		mk(key.NameEnter),
		mk(key.NameTab),
		mk(key.NameDeleteBackward),
		mk(key.NameDeleteForward),
		mk(key.NameEscape),
		mk(key.NameUpArrow),
		mk(key.NameDownArrow),
		mk(key.NameLeftArrow),
		mk(key.NameRightArrow),
		mk(key.NameHome),
		mk(key.NameEnd),
		mk(key.NamePageUp),
		mk(key.NamePageDown),
		mk("F1"), mk("F2"), mk("F3"), mk("F4"),
		mk("F5"), mk("F6"), mk("F7"), mk("F8"),
		ctrl("C"), ctrl("V"), ctrl("D"), ctrl("Z"),
		ctrl("L"), ctrl("U"), ctrl("A"), ctrl("E"),
		ctrl("K"), ctrl("W"), ctrl("R"), ctrl("S"), ctrl("T"),
		ctrl(key.NameLeftArrow), ctrl(key.NameRightArrow),
		shiftPg(key.NamePageUp), shiftPg(key.NamePageDown),
	}
}

// translateKey 把按键事件翻译为动作或字节序列。
// appCursor 为 DECSET 1（应用光标键）模式：方向键发送 SS3 序列；
// inAlt 为备用屏激活状态（Shift+PgUp/PgDn 仅主屏做本地翻页）。
func translateKey(e key.Event, appCursor, hasSelection, inAlt bool) keyAction {
	if e.State != key.Press {
		return keyAction{}
	}
	ctrl := e.Modifiers.Contain(key.ModCtrl)
	shift := e.Modifiers.Contain(key.ModShift)
	alt := e.Modifiers.Contain(key.ModAlt)

	esc := func(s string) keyAction { return keyAction{bytes: []byte(s)} }

	if ctrl {
		switch e.Name {
		case "C":
			if hasSelection {
				return keyAction{copySel: true} // Xshell 语义：有选区时复制优先
			}
			return esc("\x03")
		case "V":
			return keyAction{paste: true}
		case "D":
			return esc("\x04")
		case "Z":
			return esc("\x1a")
		case "L":
			return esc("\x0c")
		case "U":
			return esc("\x15")
		case "A":
			return esc("\x01")
		case "E":
			return esc("\x05")
		case "K":
			return esc("\x0b")
		case "W":
			return esc("\x17")
		case "R":
			return esc("\x12")
		case "S":
			return esc("\x13")
		case "T":
			return esc("\x14")
		case key.NameLeftArrow:
			return esc("\x1bb") // bash 词跳转
		case key.NameRightArrow:
			return esc("\x1bf")
		}
		return keyAction{}
	}

	if alt && len(e.Name) == 1 {
		r := []rune(strings.ToLower(string(e.Name)))[0]
		return keyAction{bytes: []byte{0x1b, byte(r)}}
	}

	switch e.Name {
	case key.NameReturn, key.NameEnter:
		return esc("\r")
	case key.NameTab:
		return esc("\t")
	case key.NameEscape:
		return esc("\x1b")
	case key.NameDeleteBackward:
		return esc("\x7f")
	case key.NameDeleteForward:
		return esc("\x1b[3~")
	case key.NameUpArrow:
		if appCursor {
			return esc("\x1bOA")
		}
		return esc("\x1b[A")
	case key.NameDownArrow:
		if appCursor {
			return esc("\x1bOB")
		}
		return esc("\x1b[B")
	case key.NameRightArrow:
		if appCursor {
			return esc("\x1bOC")
		}
		return esc("\x1b[C")
	case key.NameLeftArrow:
		if appCursor {
			return esc("\x1bOD")
		}
		return esc("\x1b[D")
	case key.NameHome:
		if appCursor {
			return esc("\x1bOH")
		}
		return esc("\x1b[H")
	case key.NameEnd:
		if appCursor {
			return esc("\x1bOF")
		}
		return esc("\x1b[F")
	case key.NamePageUp:
		if shift && !inAlt {
			return keyAction{localPage: -1}
		}
		return esc("\x1b[5~")
	case key.NamePageDown:
		if shift && !inAlt {
			return keyAction{localPage: 1}
		}
		return esc("\x1b[6~")
	case "F1":
		return esc("\x1bOP")
	case "F2":
		return esc("\x1bOQ")
	case "F3":
		return esc("\x1bOR")
	case "F4":
		return esc("\x1bOS")
	case "F5":
		return esc("\x1b[15~")
	case "F6":
		return esc("\x1b[17~")
	case "F7":
		return esc("\x1b[18~")
	case "F8":
		return esc("\x1b[19~")
	}
	return keyAction{}
}

// gridAltSafe 已移除：备用屏判断由调用方以 inAlt 参数传入 translateKey。

// ---------- 鼠标：选区 / 右键粘贴 / 滚轮 ----------

func (v *View) handlePointer(gtx gio.Context) {
	// A pointer filter only matches tags declared in the operation list. Keep
	// the hit area local to the terminal viewport so clicks can focus the PTY
	// and selection coordinates remain relative to the terminal surface.
	area := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	event.Op(gtx.Ops, &v.selTag)
	// FocusCmd requires the keyboard target to have an event.Op reference in
	// the current frame, even though it does not receive pointer events.
	event.Op(gtx.Ops, &v.inputTag)
	components.KeepFocusHome(gtx, &v.inputTag)
	area.Pop()

	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &v.selTag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Scroll,
		})
		if !ok {
			break
		}
		e, isPointer := ev.(pointer.Event)
		if !isPointer {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			v.focusWant = true
			gtx.Execute(key.FocusCmd{Tag: &v.inputTag})
			if e.Buttons.Contain(pointer.ButtonSecondary) {
				// 右键：直接粘贴（Xshell 语义）。
				gtx.Execute(clipboard.ReadCmd{Tag: &v.pasteTag})
				continue
			}
			if e.Buttons.Contain(pointer.ButtonPrimary) {
				cell := v.cellAt(e.Position)
				v.selActive = false
				v.selAX, v.selAY = cell.X, cell.Y
				v.selFX, v.selFY = cell.X, cell.Y
				v.selDragging = true
			}
		case pointer.Drag:
			if v.selDragging && e.Buttons.Contain(pointer.ButtonPrimary) {
				cell := v.cellAt(e.Position)
				v.selFX, v.selFY = cell.X, cell.Y
				if cell != (image_Point{X: v.selAX, Y: v.selAY}) {
					v.selActive = true
				}
			}
		case pointer.Release:
			if v.selDragging {
				v.selDragging = false
				cell := v.cellAt(e.Position)
				v.selFX, v.selFY = cell.X, cell.Y
				if v.selActive {
					if v.copySelection(gtx) {
						v.setTransient("已复制选区")
					}
					v.invalidateFrame()
				}
			}
		case pointer.Scroll:
			// 仅主屏支持本地回滚滚动；备用屏交给远端程序处理。
			if !v.gridInAlt() {
				v.scrollBy(int(e.Scroll.Y) * 3)
			}
		}
	}
}

func (v *View) gridInAlt() bool {
	v.outputMu.Lock()
	defer v.outputMu.Unlock()
	return v.grid.InAltScreen()
}

// scrollBy 把滚动偏移推进 delta 行，并夹进当前可回滚范围。整段都要在 outputMu
// 里做：夹取读的是 grid.rows 与 scrollback 的长度，而引擎协程正拿着这把锁往里
// append、甚至从头部重切那段切片。
func (v *View) scrollBy(delta int) {
	v.outputMu.Lock()
	defer v.outputMu.Unlock()
	v.scrollOffset = clampInt(v.scrollOffset+delta, 0, v.maxScrollOffset())
}

func (v *View) cellAt(pos f32.Point) image_Point {
	return image_Point{
		X: clampInt(int(pos.X)/maxInt(v.cellW, 1), 0, v.termCols-1),
		Y: clampInt(int(pos.Y)/maxInt(v.lineH, 1), 0, v.termRows-1),
	}
}

// copySelection 提取可视区选中文本并写入系统剪贴板。
func (v *View) copySelection(gtx gio.Context) bool {
	text := v.selectedText()
	if strings.TrimSpace(text) == "" {
		return false
	}
	gtx.Execute(clipboard.WriteCmd{
		Type: "text/plain",
		Data: io.NopCloser(strings.NewReader(text)),
	})
	return true
}

// selectedText 截取可视坐标空间中的选中文本（跨行 \n 连接）。
func (v *View) selectedText() string {
	v.outputMu.Lock()
	defer v.outputMu.Unlock()

	rows := v.grid.VisibleRows(clampInt(v.scrollOffset, 0, v.maxScrollOffset()), v.grid.Rows())
	ax, ay := v.selAX, v.selAY
	bx, by := v.selFX, v.selFY
	if ay > by || (ay == by && ax > bx) {
		ax, ay, bx, by = bx, by, ax, ay
	}
	var sb strings.Builder
	for r := ay; r <= by && r < len(rows); r++ {
		sb.WriteString(sliceRunsByCols(rows[r], ax, bx))
		if r != by {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// sliceRunsByCols 按 [fromCol,toCol] 列范围拼接 run 文本。
// 列宽按 rune 数近似（CJK 双宽存在偏差，属已知取舍）。
func sliceRunsByCols(runs []Run, fromCol, toCol int) string {
	if toCol < fromCol {
		fromCol, toCol = toCol, fromCol
	}
	var b strings.Builder
	for _, run := range runs {
		start := run.StartCol
		rs := []rune(run.Text)
		end := start + len(rs)
		if end <= fromCol {
			continue
		}
		if start > toCol {
			break
		}
		s := maxInt(start, fromCol) - start
		e := minInt(end, toCol+1) - start
		if s < len(rs) && e > s {
			b.WriteString(string(rs[s:e]))
		}
	}
	return b.String()
}

// ---------- 剪贴板读取 ----------

func (v *View) handleClipboardRead(gtx gio.Context) {
	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: &v.pasteTag, Type: "text/plain"})
		if !ok {
			break
		}
		de, ok := ev.(transfer.DataEvent)
		if !ok {
			continue
		}
		rc := de.Open()
		if rc == nil {
			continue
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil || len(data) == 0 {
			continue
		}
		// 规范换行并按括号粘贴模式包裹。
		text := strings.ReplaceAll(string(data), "\r\n", "\r")
		text = strings.ReplaceAll(text, "\n", "\r")
		if v.gridBracketedPaste() {
			text = "\x1b[200~" + text + "\x1b[201~"
		}
		v.sendRaw([]byte(text))
	}
}

func (v *View) gridAppCursorKeys() bool {
	v.outputMu.Lock()
	defer v.outputMu.Unlock()
	return v.grid.AppCursorKeys()
}

func (v *View) gridBracketedPaste() bool {
	v.outputMu.Lock()
	defer v.outputMu.Unlock()
	return v.grid.BracketedPaste()
}

// ---------- 绘制辅助 ----------

// paintSelectionRects 以半透明主色覆盖选中的单元格区域。
func (v *View) paintSelectionRects(gtx gio.Context, rowsCount int) {
	ax, ay, bx, by := v.selAX, v.selAY, v.selFX, v.selFY
	if ay > by || (ay == by && ax > bx) {
		ax, ay, bx, by = bx, by, ax, ay
	}
	y0 := maxInt(ay, 0)
	y1 := minInt(by, rowsCount-1)
	if y1 < y0 {
		return
	}
	cw := maxInt(v.cellW, 1)
	linePitch := maxInt(v.lineH, 6)
	sel := color.NRGBA{R: theme.ColorPrimary.R, G: theme.ColorPrimary.G, B: theme.ColorPrimary.B, A: 0x40}
	for r := y0; r <= y1; r++ {
		x0 := 0
		x1 := v.termCols
		if r == ay {
			x0 = ax
		}
		if r == by {
			x1 = bx + 1
		}
		w := (x1 - x0) * cw
		if w <= 0 {
			continue
		}
		macro := op.Record(gtx.Ops)
		trans := op.Offset(image.Pt(x0*cw, r*linePitch)).Push(gtx.Ops)
		fillRect(gtx, sel, w, linePitch)
		trans.Pop()
		macro.Stop().Add(gtx.Ops)
	}
}

// drawCursor 在网格逻辑光标处绘制细竖线光标（跟随底部时可见）。
// 光标状态由 renderScreen 在锁内快照后传入，避免文字布局期间长期持有
// v.outputMu，保证终端持续输出时大视图切换仍能及时响应。
func (v *View) drawCursor(gtx gio.Context, linePitch int, show bool, cx, cy int) gio.Dimensions {
	if !show {
		return gio.Dimensions{}
	}
	if !v.cursorBlinkOn(gtx) {
		return gio.Dimensions{}
	}
	cw := maxInt(v.cellW, 1)
	// 光标只占一个 dp 宽，避免把整个等宽字符单元格画成方块。
	barWidth := maxInt(gtx.Dp(unit.Dp(1)), 1)
	// 行间距包含字体上下留白；使用字号作为光标高度，并在行内居中，
	// 让竖线与终端文字的可见高度一致。
	barHeight := clampInt(gtx.Sp(v.effectiveTerminalFontSize()), 1, linePitch)
	x := clampInt(cx, 0, v.termCols-1) * cw
	y := clampInt(cy, 0, v.termRows-1)*linePitch + maxInt((linePitch-barHeight)/2, 0)

	macro := op.Record(gtx.Ops)
	trans := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	cur := v.terminalForegroundColor()
	fillRect(gtx, cur, barWidth, barHeight)
	trans.Pop()
	macro.Stop().Add(gtx.Ops)
	return gio.Dimensions{}
}

// terminalCursorColor follows the theme foreground so the caret remains
// visible on both dark and light terminal surfaces.
func terminalCursorColor() color.NRGBA {
	return theme.ColorOnSurface
}

// drawTermRow 绘制单行样式 runs。
func drawTermRow(gtx gio.Context, th *theme.Theme, runs []Run, typeface string, textSize unit.Sp) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, rowRunChildren(gtx, th, runs, typeface, textSize)...)
}

func rowRunChildren(gtx gio.Context, th *theme.Theme, runs []Run, typeface string, textSize unit.Sp) []gio.FlexChild {
	children := make([]gio.FlexChild, 0, len(runs))
	for i := range runs {
		run := runs[i]
		if run.Text == "" {
			continue
		}
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, run.Text)
			lbl.Font = fontpkg.Font{Typeface: fontpkg.Typeface(typeface)}
			lbl.TextSize = textSize
			lbl.Color = run.Fg
			return lbl.Layout(gtx)
		}))
	}
	return children
}

// overlayHint 断开状态下的居中提示卡。
func (v *View) overlayHint(gtx gio.Context, th *theme.Theme) {
	card := func(gtx gio.Context) gio.Dimensions {
		return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(20), Right: unit.Dp(20), Top: unit.Dp(14), Bottom: unit.Dp(14)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				lbl := material.Body1(th.Theme, "未连接 —— 选择主机后点击「连接」建立 SSH 会话")
				lbl.Color = theme.ColorOnSurfaceVariant
				lbl.TextSize = unit.Sp(12)
				return lbl.Layout(gtx)
			})
		})
	}
	macro := op.Record(gtx.Ops)
	dims := card(gtx)
	call := macro.Stop()
	offset := op.Offset(image.Pt(
		maxInt((gtx.Constraints.Max.X-dims.Size.X)/2, 0),
		maxInt((gtx.Constraints.Max.Y-dims.Size.Y)/2, 0),
	)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}

// fillRect 在当前变换下填充矩形。
func fillRect(gtx gio.Context, col color.NRGBA, w, h int) {
	defer clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, col)
}
