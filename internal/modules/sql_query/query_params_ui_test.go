package sql_query

import (
	"context"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/widget"

	"db_ops_studio/internal/config"
)

// 本文件是 §6.20.14「参数化查询」第三层闸门：弹窗在**真点击链路**上的样子。
//
// 前两层各自量一段：第一层量纯函数（认格子、备参数），第二层量交给驱动的那一份。
// 这一层量的是它们都不覆盖的两头：
//
//  1. 「点「执行」→ 认出格子 → 弹窗」这一步，以及**停下来问的时候一次都没派发**。
//     这一步红了的症状不是报错而是页签永远转圈：openQueryParamDialog 一旦排到
//     beginTabRun 之后，用户取消就没人把 Running 放回来（view.go:967 那段注释钉的就是它）。
//  2. 点「确认」/「取消」/Esc/回车这些**控件本身**的归宿：读的是编辑器现值还是上一帧的
//     model、回车只做一件事、取消什么都不做。
//
// 判据用 `page.Epoch`，**不用端口计数**——这一条是实测定下来的：这一族的夹具起手那两帧
// （syncProfiles 认资产、目标库下拉刷候选）自己就拨了一次号，不点执行也数得到 1，
// 于是"取消之后一次都没发出去"用端口计数归不到点击身上（那个数与点没点无关）。
// Epoch 只有一处会 +1（beginTabRun），而 beginTabRun 只有派发执行才走到，
// 所以它就是"这一页被派发了几次执行"的直读：协程、拨号、会话都在它后面。
// 配套的另两样读数各挡一半：page.Running 挡"标了执行中却没人放回来"，
// page.sess 挡"没派发却先占了服务端一条连接"。

// paramHarness 起「一页签 + 一段带占位符的脚本」，资产指向黑洞端口。
//
// 走 newPlanHarness 而不是自己搭：那一格把「注册资产 → 绑页签 → 编辑器落文本 →
// 两帧让 syncProfiles 认账」这条现场一次做完了。自己再搭一份就会有两套"点击链路起点"，
// 而这一族量的恰恰是点击链路。
// 黑洞端口是承重的：确认之后那条执行卡在握手里回不来，所以收尾必须 Shutdown，
// 否则看门狗与协程在测试结束之后还活着。
func paramHarness(t *testing.T, typ config.ProfileType, sqlText string) (*resultPanelHarness, *QueryPage) {
	t.Helper()
	h, page := newPlanHarness(t, typ, blackholePort(t), sqlText)
	t.Cleanup(func() { _ = h.v.Shutdown(context.Background()) })
	return h, page
}

// revealFooter 从窗口下沿由右往左扫，回第一个能命中那个按钮的坐标。
// 动作按钮排在右下角，反向扫比整窗遍历快一个量级；坐标写死会随任何一次布局改动失效。
func (h *resultPanelHarness) revealFooter(click *widget.Clickable) f32.Point {
	h.t.Helper()
	for y := float32(resultWinH - 10); y >= float32(resultWinH)-260; y -= 8 {
		for x := float32(resultWinW - 200); x >= 200; x -= 10 {
			if h.hover(click, f32.Pt(x, y)) {
				return f32.Pt(x, y)
			}
		}
	}
	h.t.Fatal("弹窗底部扫不到那个按钮的命中点")
	return f32.Point{}
}

// revealDialogHeader 扫标题栏右端那颗 ×。它和底部动作按钮隔着整张参数表，
// 上面那条自下而上的扫描窗够不到；纵向窗口按「卡片顶再往上一些」到「表头之下」铺，
// 不写死卡片边长（弹窗尺寸一改，写死的窗口就变成"扫不到"这个假缺陷）。
func (h *resultPanelHarness) revealDialogHeader(click *widget.Clickable) f32.Point {
	h.t.Helper()
	pt, ok := h.revealIn(click, 520, 120, 908, 320)
	if !ok {
		h.t.Fatal("弹窗标题栏扫不到那颗 ×")
	}
	return pt
}

// setParamKind 用真点击把第 index 行的值档改成 want 那一档。
//
// 不能直接写 `row.kind.Selected = want`：layoutQueryParamRow 每一帧开头都拿
// `row.model.Kind` 反推一次 Selected（query_params_view.go:318），Layout 之后才把控件
// 现值折回 model（:322）。model 才是真值，绕开点击去写控件会被下一帧盖回去——测试里
// 那一格看着改了、弹窗读到的仍是默认档，于是"填错数值该拦下来"永远测不到。
func setParamKind(t *testing.T, h *resultPanelHarness, v *View, index, want int) {
	t.Helper()
	row := dialogRow(t, v, index)
	if row.model.Kind == want {
		t.Fatalf("前置：第 %d 行本来就是 %q，这条改档不会动任何东西", index, queryParamKindLabels[want])
	}
	at, ok := h.revealIn(row.kind.Clicked(), 300, 200, 900, 620)
	if !ok {
		t.Fatal("扫不到那一行的值档下拉")
	}
	h.clickAt(at)
	if !row.kind.Open() {
		t.Fatalf("点值档主框没展开下拉（落点 %v）", at)
	}
	last := at.Y + 22 + float32(len(queryParamKindLabels))*30
	for y := at.Y + 8; y <= last; y += 5 {
		p := f32.Pt(at.X, y)
		h.hover(row.kind.Clicked(), p)
		if !row.kind.Open() {
			t.Fatalf("移到 (%v) 之前下拉自己收了", p)
		}
		if row.kind.Active() != want {
			continue
		}
		h.clickAt(p)
		if got := row.model.Kind; got != want {
			t.Fatalf("点了 %q 那一行之后 model.Kind = %q，没跟着落定",
				queryParamKindLabels[want], queryParamKindLabels[got])
		}
		return
	}
	t.Fatalf("在 x=%.0f、y∈[%.0f,%.0f] 内点不到 %q 那一档", at.X, at.Y+8, last, queryParamKindLabels[want])
}

// dialogRow 取弹窗第 index 行（0 基）。行数不对就直接红，不让后面的断言在 nil 上找原因。
func dialogRow(t *testing.T, v *View, index int) *queryParamRow {
	t.Helper()
	if index >= len(v.queryParamsRows) {
		t.Fatalf("弹窗只有 %d 行，取第 %d 行", len(v.queryParamsRows), index)
	}
	return v.queryParamsRows[index]
}

// typeRowValue 往那一行的值框里打字：先把键盘焦点移进那个编辑器，落一帧，写缓冲区，
// 再落一帧。走编辑器本体而不是 row.model：真打字落到的是编辑器缓冲区，model 只是它
// 上一帧的副本（下面有一条闸门量的就是这份差别）。
//
// 那两帧都不是客套：
//   - 前面一帧——bindQueryParamRow 只在**本帧不持焦**时拿 model 盖回编辑器
//     （query_params_view.go:189-194）。点过值档下拉之后焦点已经不在编辑器上，不聚焦
//     就写缓冲区的话，下一帧就被空 model 抹掉：测试里那一格看着填了，弹窗读到的是空串。
//     真用户踩不到这一条，他没聚焦就打不了字。
//   - 后面一帧——把这一笔同步进 model。少了它，下一行再聚焦就会把本行未同步的编辑器
//     当成"上一帧没改过"而盖回去。要量"刚打完字那一帧"的，是下面那条专门造分岔的闸门，
//     它绕开这个助手直接写编辑器。
func typeRowValue(t *testing.T, h *resultPanelHarness, v *View, index int, text string) {
	t.Helper()
	row := dialogRow(t, v, index)
	h.gtx.Source.Execute(key.FocusCmd{Tag: &row.value.Editor})
	h.frame()
	row.value.Editor.SetText(text)
	h.frame()
}

// openParamDialogByClick 按用户点一次「执行」的样子把弹窗叫出来。
// 顺带钉下零位：弹窗拦住的那一刻派发次数必须是 0。后面各条"= 1""仍 = 0"的断言
// 全靠这一句才不是恒绿——零位没钉过的计数器，读什么数都不说明问题。
func openParamDialogByClick(t *testing.T, h *resultPanelHarness, page *QueryPage) *View {
	t.Helper()
	v := h.v
	h.clickAt(executePoint(t, h))
	if !v.queryParamsOpen {
		t.Fatalf("点「执行」没弹出填值弹窗，status=%q", v.status)
	}
	if got := page.Epoch; got != 0 {
		t.Fatalf("弹窗还没填值就已经派发了 %d 次执行", got)
	}
	return v
}

// ---------------------------------------------------------------------------
// 点击 → 弹窗（发出去之前先停下来）
// ---------------------------------------------------------------------------

// TestClickExecuteAsksValuesBeforeRunning 是本项在真实点击链路上的主闸门：
// 认出格子就停下来问，而停下来的那一次什么都没派发。
//
// 三样读数各挡一半：Epoch 说"没派发"，page.Running 说"没把页签标成执行中"
// （那句话排到弹窗之后的话，用户取消就没人放回来），page.sess 说"连会话都没认领"。
// 少任一条，另外两条都可能因为别的原因仍然是绿的。
func TestClickExecuteAsksValuesBeforeRunning(t *testing.T) {
	h, page := paramHarness(t, config.ProfileMySQL,
		"SELECT n FROM patients WHERE mrn = ? AND seen > ?")
	v := openParamDialogByClick(t, h, page)

	if got := len(v.queryParamsRows); got != 2 {
		t.Errorf("弹窗行数 = %d, want 2（一条语句两格）", got)
	}
	if page.Running {
		t.Error("弹窗还没填值就把页签标成执行中：用户取消之后这一页永远转圈")
	}
	if page.sess != nil {
		t.Error("弹窗期间已经认领了页签会话（会话只在 startQueryRun 里取）")
	}
	// 两格都要有唯一坐标：同一句里两格都只写 "?" 的话，用户分不清填的是哪个。
	first, second := dialogRow(t, v, 0).slot.dialogLabel(), dialogRow(t, v, 1).slot.dialogLabel()
	if first == second {
		t.Errorf("两行的标签一模一样: %q", first)
	}
}

// TestClickExecuteOnPlainScriptNeverAsksValues 钉那条分叉的**另一半**：认不出格子就直接跑，
// 一格弹窗都不该有。
//
// 这一条不是顺手加的对照。第一版闸门族喂给点击的全是带占位符的脚本，于是"把 `> 0` 写成
// `>= 0`"（每次都问一遍）这颗变异**没有任何闸门变红**——而它的症状落在最普通的那批脚本上：
// 点「执行」变成弹出一张空窗，老脚本从此跑不动，看着就是"点了没反应"（§6.20 第 2 项修掉的
// 那个静默丢弃同形）。三样读数各挡一半：`queryParamsOpen` 挡"多问了一次"，`Epoch` 挡
// "因为多问而一次都没派发"，`Status` 挡"派发的是查询那一条路"。
func TestClickExecuteOnPlainScriptNeverAsksValues(t *testing.T) {
	h, page := paramHarness(t, config.ProfileMySQL, "SELECT n FROM patients WHERE id = 1")
	v := h.v

	h.clickAt(executePoint(t, h))

	if v.queryParamsOpen {
		t.Errorf("不带占位符的脚本弹出了填值窗（%d 行）：不带参数的那条老路被改道了", len(v.queryParamsRows))
	}
	if got := page.Epoch; got != 1 {
		t.Errorf("点「执行」派发 %d 次, want 1（认不出格子就该直接跑）", got)
	}
	if page.Status != "查询执行中..." {
		t.Errorf("页内状态 = %q, want 查询执行中...（这一路走的应是 startQueryRun）", page.Status)
	}
}

// TestClickPlanOnPlainScriptNeverAsksValues 是同一颗分叉的**第二处**。
//
// 「执行」与「执行计划」各有一条 `if len(req.slots) > 0`（view.go:966 与 exec_plan.go:268），
// 上一条只挡得住前一处：把后一处改成"每次都问"，取计划那条路一样被改道而闸门全绿。
// 两条各钉一处，缺一条就有一处坏法没人报警。`Status` 读的是"执行计划中..."而不是
// "查询执行中..."——这一格顺带钉住"确认后分流没串门"（同一判据在 TestPlanClickAlsoAsksValues
// 里量的是带占位符那一档）。
func TestClickPlanOnPlainScriptNeverAsksValues(t *testing.T) {
	h, page := paramHarness(t, config.ProfileMySQL, "SELECT n FROM patients WHERE id = 1")
	v := h.v

	h.clickAt(planPoint(t, h))

	if v.queryParamsOpen {
		t.Errorf("不带占位符的脚本点「执行计划」弹出了填值窗（%d 行）", len(v.queryParamsRows))
	}
	if got := page.Epoch; got != 1 {
		t.Errorf("点「执行计划」派发 %d 次, want 1", got)
	}
	if page.Status != "执行计划中..." {
		t.Errorf("页内状态 = %q, want 执行计划中...（这一路走的应是 startPlanRun）", page.Status)
	}
}

// TestPlanClickAlsoAsksValues 钉取计划那一路（§6.20.5 × §6.20.14）：点「执行计划」
// 同样先问值，且问完要留给 startPlanRun 而不是 startQueryRun。
// req.plan 非空就是那一条分流依据（confirmQueryParams 按它挑路）。
func TestPlanClickAlsoAsksValues(t *testing.T) {
	h, page := paramHarness(t, config.ProfileMySQL, "SELECT * FROM orders WHERE x = ?")
	v := h.v

	h.clickAt(planPoint(t, h))
	if !v.queryParamsOpen {
		t.Fatalf("点「执行计划」没弹出填值弹窗，status=%q", v.status)
	}
	if v.queryParamsReq.plan == nil {
		t.Error("弹窗带的是执行请求而不是取计划请求：确认之后会真把那条语句跑一遍")
	}
	if page.Running || page.Epoch != 0 {
		t.Errorf("取计划的弹窗期间已经开跑（running=%t epoch=%d）", page.Running, page.Epoch)
	}
	// 再落两帧：弹窗不许被排版弄关（每帧开头都要认 queryParamsOpen 那一句）。
	h.frame()
	h.frame()
	if !v.queryParamsOpen {
		t.Error("落两帧之后取计划的弹窗自己收了")
	}
}

// ---------------------------------------------------------------------------
// 确认 / 取消 / 键盘
// ---------------------------------------------------------------------------

// TestDialogConfirmDispatchesTheRun 点「确认」：弹窗收起、值记在页签上、这一次真的派发了。
func TestDialogConfirmDispatchesTheRun(t *testing.T) {
	h, page := paramHarness(t, config.ProfileMySQL, "SELECT n FROM patients WHERE mrn = ?")
	v := openParamDialogByClick(t, h, page)
	typeRowValue(t, h, v, 0, "M-9")

	h.clickAt(h.revealFooter(v.queryParamsOK.Clicked()))

	if v.queryParamsOpen {
		t.Errorf("点确认没收起弹窗，错误行=%q", v.queryParamsError)
	}
	if got, ok := page.paramValue("p1:1"); !ok || got.Text != "M-9" {
		t.Errorf("页签上记的值 = %+v (ok=%t), want M-9", got, ok)
	}
	if page.Epoch != 1 {
		t.Errorf("确认后派发次数 = %d, want 1（填完值没派发就等于这一下白点）", page.Epoch)
	}
	if !page.Running {
		t.Fatalf("确认后没开跑，status=%q", v.status)
	}
}

// TestDialogConfirmReadsTheEditorNotThePreviousFrame 钉 confirmQueryParams 里
// 那句「从控件现读」：最后一格刚打完字就按回车，那一个字不能丢。
//
// 分岔造得出来靠的是排版次序：processQueryParamKeys 在一帧的开头（view.go:3433），
// 行内那次 bindQueryParamRow 在它后面。于是"上一帧之后新改的那一笔"只在编辑器里，
// model 还停在上一帧的值——读错的那一格就是 row.model。
func TestDialogConfirmReadsTheEditorNotThePreviousFrame(t *testing.T) {
	h, page := paramHarness(t, config.ProfileMySQL, "SELECT n FROM patients WHERE mrn = ?")
	v := openParamDialogByClick(t, h, page)
	// 先落一帧：这一帧把值同时带进编辑器与 model（=用户打完了、手离开了一会儿）。
	typeRowValue(t, h, v, 0, "M-1")
	// 紧接着再改一笔并立刻回车：这一笔**只在编辑器里**。故意绕开 typeRowValue 的收尾那一帧，
	// 否则 model 也跟着同步，这条闸门就变成"读哪一份都对"的恒绿。
	dialogRow(t, v, 0).value.Editor.SetText("M-2")
	if got := dialogRow(t, v, 0).model.Text; got != "M-1" {
		t.Fatalf("前置：model 已经是 %q，这一格没有「刚打完、还没落帧」的分岔，闸门会恒绿", got)
	}
	h.pressKey(key.NameEnter, 0)

	if got, ok := page.paramValue("p1:1"); !ok || got.Text != "M-2" {
		t.Errorf("回车确认读到的值 = %+v (ok=%t), want 刚打进去的 M-2（丢掉最后一笔）", got, ok)
	}
	if v.queryParamsOpen {
		t.Error("回车没确认弹窗")
	}
}

// TestDialogEnterConfirmsOnlyOnce 钉一次回车只做一件事（§6.20.3 那族「重复触发」的形状）。
//
// 一帧里塞两颗键：processQueryParamKeys 处理完第一颗就 return，弹窗跟着收起，第二颗没有宿主。
// 判据是 Epoch——派发两次就是两次 beginTabRun，第二次的 page.Cancel 会盖掉第一次的，
// 于是「停止」只能取消后那一条，前那一条留在服务端没人管。
// 零位由 openParamDialogByClick 钉过，所以这里"= 1"不是恒绿。
func TestDialogEnterConfirmsOnlyOnce(t *testing.T) {
	h, page := paramHarness(t, config.ProfileMySQL, "SELECT n FROM patients WHERE mrn = ?")
	v := openParamDialogByClick(t, h, page)
	typeRowValue(t, h, v, 0, "M-9")
	h.frame()

	h.r.Queue(key.Event{Name: key.NameEnter, State: key.Press})
	h.r.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	h.frame()
	h.frame()

	if v.queryParamsOpen {
		t.Fatal("两下回车都没确认弹窗")
	}
	if got := page.Epoch; got != 1 {
		t.Errorf("这一页被派发了 %d 次执行, want 1（第二次会覆盖掉第一次的取消句柄）", got)
	}
	if page.Cancel == nil {
		t.Error("派发之后页签没登记取消句柄：那一条执行停不下来")
	}
}

// TestDialogCancelSendsNothing 点「取消」=这一次点击当作没发生：弹窗收起、
// 页签不转圈、没派发、值也不记（回填下次弹窗的不该是没提交过的那一份）。
func TestDialogCancelSendsNothing(t *testing.T) {
	h, page := paramHarness(t, config.ProfileMySQL, "SELECT n FROM patients WHERE mrn = ?")
	v := openParamDialogByClick(t, h, page)
	typeRowValue(t, h, v, 0, "M-9")

	h.clickAt(h.revealFooter(v.queryParamsCancel.Clicked()))

	if v.queryParamsOpen {
		t.Error("点取消没收起弹窗")
	}
	if page.Running {
		t.Error("取消之后页签还停在执行中")
	}
	if page.Epoch != 0 {
		t.Errorf("取消却派发了 %d 次执行", page.Epoch)
	}
	if page.sess != nil {
		t.Error("取消之后页签上挂着一条会话")
	}
	if _, ok := page.paramValue("p1:1"); ok {
		t.Error("取消却把值记进了页签（下次弹窗回填的是没提交过的那一份）")
	}
}

// TestDialogEscapeAndHeaderCloseAreInert 键盘 Esc 与标题栏那颗 × 走的是同一条
// 「只收窗不执行」的路（closeQueryParamDialog）。两条一起测是因为它们共用回调，
// 坏的时候一起坏，但入口是两个控件。
func TestDialogEscapeAndHeaderCloseAreInert(t *testing.T) {
	t.Run("Esc", func(t *testing.T) {
		h, page := paramHarness(t, config.ProfileMySQL, "SELECT n FROM patients WHERE mrn = ?")
		v := openParamDialogByClick(t, h, page)
		typeRowValue(t, h, v, 0, "M-9")
		h.pressKey(key.NameEscape, 0)
		if v.queryParamsOpen {
			t.Error("按 Esc 没收起弹窗")
		}
		if page.Running || page.Epoch != 0 {
			t.Errorf("按 Esc 却跑了起来（running=%t epoch=%d）", page.Running, page.Epoch)
		}
	})
	t.Run("标题栏 ×", func(t *testing.T) {
		h, page := paramHarness(t, config.ProfileMySQL, "SELECT n FROM patients WHERE mrn = ?")
		v := openParamDialogByClick(t, h, page)
		typeRowValue(t, h, v, 0, "M-9")
		h.clickAt(h.revealDialogHeader(v.queryParamsHeaderClose.Clicked()))
		if v.queryParamsOpen {
			t.Error("点标题栏 × 没收起弹窗")
		}
		if page.Running || page.Epoch != 0 {
			t.Errorf("点 × 却跑了起来（running=%t epoch=%d）", page.Running, page.Epoch)
		}
		if _, ok := page.paramValue("p1:1"); ok {
			t.Error("点 × 收起却把值记下了：× 与取消同一条路，不该有副作用")
		}
	})
}

// TestDialogRefusesToRunAnUnparsableValue 校验不过就停在这一次执行之前：
// 弹窗不关（用户要改的就是那一行）、错误行有话、一次都没派发。
//
// 三样都要断。只断"有错误文案"守不住"其实已经跑了"；只断"没跑"守不住"报了个没用的错"。
// 后半段是正对照：改对了就该派发，否则前面那三句红的绿的都说不清。
func TestDialogRefusesToRunAnUnparsableValue(t *testing.T) {
	h, page := paramHarness(t, config.ProfileMySQL, "SELECT n FROM t WHERE id = ?")
	v := openParamDialogByClick(t, h, page)
	// 值档换成「数值」：走真点击，理由见 setParamKind（直接写控件会被下一帧从 model 盖回去）。
	setParamKind(t, h, v, 0, queryParamKindNumber)
	typeRowValue(t, h, v, 0, "abc")
	h.clickAt(h.revealFooter(v.queryParamsOK.Clicked()))

	if !v.queryParamsOpen {
		t.Error("值填错了却收起弹窗：用户没地方改")
	}
	if v.queryParamsError == "" {
		t.Error("值填错了却没报出错在哪一格")
	}
	if page.Running || page.Epoch != 0 {
		t.Errorf("值没备齐仍然派发了（running=%t epoch=%d）", page.Running, page.Epoch)
	}

	typeRowValue(t, h, v, 0, "12")
	h.clickAt(h.revealFooter(v.queryParamsOK.Clicked()))
	if v.queryParamsOpen {
		t.Errorf("改成合法值后仍被拦着，错误行=%q", v.queryParamsError)
	}
	if page.Epoch != 1 {
		t.Errorf("改成合法值之后派发次数 = %d, want 1（那三条否定断言红的绿的都不作数了）", page.Epoch)
	}
}

// ---------------------------------------------------------------------------
// 行表与回填
// ---------------------------------------------------------------------------

// TestDialogDrawsOneRowPerPlaceholder 钉弹窗那张表就是格子的表：
// 同名占位符跨语句只画一行（一个键喂两格），不同格子各一行且标签两两不同。
func TestDialogDrawsOneRowPerPlaceholder(t *testing.T) {
	cases := []struct {
		name  string
		typ   config.ProfileType
		text  string
		rows  int
		slots int
	}{
		{"同名跨语句只一行", config.ProfileOracle,
			"SELECT * FROM p WHERE mrn = :mrn; UPDATE p SET x = 1 WHERE mrn = :mrn", 1, 2},
		{"两格两行", config.ProfileMySQL, "SELECT ?, ?", 2, 2},
		// PG 的重复编号只算**一个**格子：$1 出现两次是同一个参数读两遍，服务器那侧
		// 只要两个值（按编号对位）。认成两格就会多发一个值，而 PG 的报错是
		// "bind message supplies 3 parameters"——用户看到的是一句自己没写错的 SQL。
		{"重复编号只算一格", config.ProfilePostgres, "SELECT $1, $2, $1", 2, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := paramHarness(t, tc.typ, tc.text)
			v := h.v
			h.clickAt(executePoint(t, h))
			if !v.queryParamsOpen {
				t.Fatalf("没弹出弹窗，status=%q", v.status)
			}
			if got := len(v.queryParamsReq.slots); got != tc.slots {
				t.Errorf("认出 %d 个格子, want %d", got, tc.slots)
			}
			if got := len(v.queryParamsRows); got != tc.rows {
				t.Errorf("弹窗画了 %d 行, want %d（同名格子共用一行，多画的那行填了也不生效）", got, tc.rows)
			}
			for i := 1; i < len(v.queryParamsRows); i++ {
				if v.queryParamsRows[i-1].slot.dialogLabel() == v.queryParamsRows[i].slot.dialogLabel() {
					t.Errorf("第 %d、%d 行标签相同: %q", i-1, i, v.queryParamsRows[i].slot.dialogLabel())
				}
			}
		})
	}
}

// TestDialogBackfillsLastValues 钉第二次打开时把上次填的带回来：
// 同一段脚本反复执行是现场读数据的常态，每回重打一遍 MRN 与日期区间不可接受。
// 值档也要一起回来——只回文本、档位掉回默认档，数值那一格就又被当成文本发出去了。
func TestDialogBackfillsLastValues(t *testing.T) {
	h, page := paramHarness(t, config.ProfileMySQL, "SELECT n FROM t WHERE id = ? AND note = ?")
	v := openParamDialogByClick(t, h, page)
	setParamKind(t, h, v, 0, queryParamKindNumber)
	typeRowValue(t, h, v, 0, "12")
	typeRowValue(t, h, v, 1, "")
	h.clickAt(h.revealFooter(v.queryParamsOK.Clicked()))
	if v.queryParamsOpen {
		t.Fatalf("第一次确认没走掉，错误行=%q", v.queryParamsError)
	}
	if _, ok := page.paramValue("p1:2"); !ok {
		t.Fatal("空文本那一格没被记下来：回填时它会掉回默认档")
	}

	// 同一段脚本再点一次执行。这一页还在执行中（黑洞端口），所以先按界面上那颗「停止」
	// 把它放回来——执行中的守卫会吞掉第二下，那是 §6.20 第 2 项的口径，不在测试里绕过去。
	stopParamRun(t, h, page)
	h.clickAt(executePoint(t, h))
	if !v.queryParamsOpen {
		t.Fatalf("第二次点执行没弹弹窗，status=%q", v.status)
	}
	if got := dialogRow(t, v, 0).model; got.Kind != queryParamKindNumber || got.Text != "12" {
		t.Errorf("第一行回填 = %+v, want 数值档 12", got)
	}
	if got := dialogRow(t, v, 1).model; got.Kind != queryParamKindText || got.Text != "" {
		t.Errorf("第二行回填 = %+v, want 文本档空串", got)
	}
}

// stopParamRun 按界面上那颗「停止」把这一页放回来，并等它真的放回。
func stopParamRun(t *testing.T, h *resultPanelHarness, page *QueryPage) {
	t.Helper()
	if !page.Running {
		return
	}
	pt, ok := h.revealIn(h.v.CancelQuery.Clicked(), 8, 40, 360, 260)
	if !ok {
		t.Fatal("工具栏上扫不到「停止」的命中点")
	}
	h.clickAt(pt)
	if !h.settle(func() bool { return !page.Running }) {
		t.Fatal("按停止没把这一页放回来")
	}
}

// TestScrimGoesWithDialog 弹窗收起后不许留下遮罩：遮罩留着而弹窗没了，
// 症状是"整个界面点不动"，而这一族在存储过程那块已经栽过一次（同一判据）。
func TestScrimGoesWithDialog(t *testing.T) {
	h, page := paramHarness(t, config.ProfileMySQL, "SELECT n FROM patients WHERE mrn = ?")
	v := openParamDialogByClick(t, h, page)
	h.frame()
	if !v.queryParamsModal.Visible {
		t.Fatal("弹窗开着而遮罩不可见")
	}
	h.clickAt(h.revealFooter(v.queryParamsCancel.Clicked()))
	h.frame()
	if v.queryParamsOpen {
		t.Fatal("前置：弹窗没关掉")
	}
	if v.queryParamsModal.Visible {
		t.Error("弹窗收起后遮罩还在（界面点不动）")
	}
}
