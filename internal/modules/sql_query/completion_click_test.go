package sql_query

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/ui/theme"
)

// completionPopupHarness 用真实 input.Router 逐帧驱动模块布局，再注入指针事件。
// 离屏 layout.Context 没有事件源，按下/松开如何派发、焦点落在谁身上都测不出来，
// 而这三点正是补全浮层鼠标交互的全部关键。
type completionPopupHarness struct {
	t     *testing.T
	v     *View
	page  *QueryPage
	r     input.Router
	gtx   gio.Context
	frame func()
}

func newCompletionPopupHarness(t *testing.T) *completionPopupHarness {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	v := newTestView()
	v.addPage()
	page := v.currentPage()
	// SetText 会把光标退回开头，而补全按「光标处的标识符」取前缀，必须把光标放到词尾。
	page.Editor.SetText("SEL")
	page.Editor.SetCaret(3, 3)

	h := &completionPopupHarness{t: t, v: v, page: page, gtx: gio.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{},
	}}
	// 命中树与焦点队列都长在 Router 身上，Source 与 Frame 必须是同一个实例。
	h.gtx.Source = h.r.Source()
	th := theme.New()
	h.frame = func() {
		h.gtx.Reset()
		h.gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(h.gtx, th)
		h.r.Frame(h.gtx.Ops)
	}
	// 两帧：第一帧让 addPage 挂起的 pendingEditorFocus 落地，第二帧由 refreshCompletion
	// 按「文本变了」触发候选。编辑器失焦会直接被规则收起浮层，所以焦点必须先落地。
	h.frame()
	h.frame()
	if st := &page.Completion; !st.visible || st.count == 0 {
		t.Fatalf("候选浮层未打开: visible=%v count=%d", st.visible, st.count)
	}
	return h
}

// revealRow 用 Move 事件扫出第 row 行真正可点的窗口坐标。浮层锚在光标下，而编辑器
// 工作区在窗口里被侧栏与工具栏推移，把命中坐标硬编码进断言必然随布局改动而失效。
func (h *completionPopupHarness) revealRow(row int) f32.Point {
	h.t.Helper()
	clicks := &h.page.Completion.clicks
	for x := float32(240); x <= 700; x += 20 {
		for y := float32(0); y <= 400; y += 6 {
			p := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
			h.frame()
			if clicks[row].Hovered() {
				return p
			}
		}
	}
	h.t.Fatalf("第 %d 行候选词没有任何可命中的坐标", row)
	return f32.Point{}
}

// TestClickingCompletionRowInsertsCandidate 鼠标点击候选词必须把它写进编辑器。
// 行的 Clickable 在**按下**时就抢走键盘焦点，而本模块「编辑器失焦即收起浮层」的规则
// 会在 Release 到来前连行的命中区一起撤掉浮层，于是点击永远完不成。
func TestClickingCompletionRowInsertsCandidate(t *testing.T) {
	h := newCompletionPopupHarness(t)
	st := &h.page.Completion
	hit := h.revealRow(0)

	h.r.Queue(pointer.Event{Kind: pointer.Press, Position: hit, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	h.frame()
	if !st.visible {
		t.Fatalf("按下候选行后浮层就被收起，Release 无处可落: hit=%v text=%q", hit, h.page.Editor.Text())
	}
	if !h.gtx.Focused(&h.page.Editor) {
		t.Fatalf("按下候选行后键盘焦点被行抢走，浮层下一帧必被收起: hit=%v", hit)
	}

	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: hit, Source: pointer.Mouse})
	h.frame()
	if got := h.page.Editor.Text(); got != "SELECT" {
		t.Fatalf("点击候选词后编辑器文本 = %q, want %q", got, "SELECT")
	}
	if st.visible {
		t.Fatal("接受候选后浮层未收起")
	}
	// 点完要能直接接着打字：焦点必须还在编辑器上，而不是停在那个行控件里。
	if !h.gtx.Focused(&h.page.Editor) {
		t.Fatal("接受候选后键盘焦点不在编辑器上")
	}
}

// TestPressOutsideCompletionPopupStillDismissesIt 修焦点不能修过头：浮层以外的按下
// 仍要收起候选，否则编辑器会被一块赖在那里的浮层盖住。
func TestPressOutsideCompletionPopupStillDismissesIt(t *testing.T) {
	h := newCompletionPopupHarness(t)
	st := &h.page.Completion
	hit := h.revealRow(0)
	// 首行往下 300px 早已越过 8 行浮层，但仍在编辑器工作区内。
	outside := hit.Add(f32.Pt(0, 300))

	h.r.Queue(
		pointer.Event{Kind: pointer.Press, Position: outside, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
		pointer.Event{Kind: pointer.Release, Position: outside, Source: pointer.Mouse},
	)
	h.frame()
	if st.visible {
		t.Fatalf("点击浮层以外区域后候选仍打开: hit=%v outside=%v", hit, outside)
	}
	if got := h.page.Editor.Text(); got != "SEL" {
		t.Fatalf("浮层以外的按下不应改动文本: got %q", got)
	}
}
