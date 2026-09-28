package sql_query

import (
	"context"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// §6.20.12 第三批②「对象树搜索限流」的闸门。取证第 3 条说的是这条路径原本**一条闸门都没有**：
// maybeStartGlobalSchemaSearch 的调用者只有排版里那一处，删掉整段协程套件仍然全绿。
// 所以这一族的判据全落在三处可离线量到的接缝上——发轮次的时机（schemaSearchAdvance）、
// 一轮里发几条查询（collectSchemaSearchUpdates）、旧轮的结果要不要（applySchemaSearchUpdates）。
// 唯一的接缝是排版里那一句 go，它只能由这三处间接证到，见文件末了那条覆盖面边界。

// 一格一秒的基准时刻：窗口判据只吃两刻之差，所以基准本身取哪天都行，
// 但要**避开**零值——time.Time{} 与「窗口没到」用的是同一格，混在里面就读不出因果。
var searchT0 = time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)

// searchTick 把「按键＋走到某一刻」这两件事摆成生产里的样子：先改编辑框，再问一次判据。
// 时钟是注入的（schemaSearchClock），所以整条闸门不需要睡墙钟。
type searchTick struct {
	t   *testing.T
	v   *View
	now time.Time
}

func newSearchTick(t *testing.T, text string) *searchTick {
	t.Helper()
	f := &searchTick{t: t, v: &View{}, now: searchT0}
	f.v.schemaSearchClock = func() time.Time { return f.now }
	f.v.schemaSearch.Editor.SetText(text)
	return f
}

// key 打一个字。它 produces 的是「值变了」这一档，与窗口到点是两件事。
func (f *searchTick) key(text string, at time.Time) bool {
	f.t.Helper()
	f.v.schemaSearch.Editor.SetText(text)
	f.now = at
	return f.v.schemaSearchAdvance(f.now)
}

// at 不打字，只让排版再问一次（生产里就是下一个 100ms tick）。
func (f *searchTick) at(at time.Time) bool {
	f.t.Helper()
	f.now = at
	return f.v.schemaSearchAdvance(f.now)
}

// ①：连打五个按键只发一轮查询（防抖生效）。
func TestSchemaSearchAdvanceHoldsTheDebounceWindow(t *testing.T) {
	// 窗口取多少不在这里钉（钉成「常量==150ms」的断言恒绿，理由写错了也发现不了），
	// 只钉它两侧的**行为**：差一纳秒不发，到点才发。
	const w = schemaSearchDebounce

	t.Run("第一个按键不立刻发查询", func(t *testing.T) {
		f := newSearchTick(t, "ord")
		if f.key("ord", searchT0) {
			t.Fatal("第一个按键就把轮次发出去了：窗口整条没有生效")
		}
		if !f.v.schemaSearchPending {
			t.Error("pending 没立起来：排版循环不会为这一刻再醒一次，这一档永远发不出去")
		}
		if !f.v.schemaSearchLoading {
			t.Error("窗口期 loading 要为真——转圈说的是「用户在等这一轮」，不是「协程在跑」")
		}
	})

	t.Run("连打五个按键只发一轮", func(t *testing.T) {
		f := newSearchTick(t, "")
		fires := 0
		for i, text := range []string{"o", "or", "ord", "orde", "order"} {
			if f.key(text, searchT0.Add(time.Duration(i)*30*time.Millisecond)) {
				fires++
			}
		}
		// 最后一次按键落在 t0+120ms，窗口到点 t0+270ms；排版这一刻问一次，恰好一轮。
		if f.at(searchT0.Add(270 * time.Millisecond)) {
			fires++
		}
		if fires != 1 {
			t.Fatalf("五个按键发了 %d 轮查询，want 1（这一条就是「每个改变过的按键起一条协程」那个形状）", fires)
		}
		if f.v.schemaSearchLast != "order" {
			t.Errorf("交出去的是 %q，want order：窗口里改的值要被最新那个覆盖，不是第一个", f.v.schemaSearchLast)
		}
	})

	t.Run("窗口差一纳秒与恰好到点", func(t *testing.T) {
		f := newSearchTick(t, "ord")
		f.key("ord", searchT0)
		if f.at(searchT0.Add(w - 1)) {
			t.Error("窗口还差 1ns 就发了：判据用的是 After 而不是 Before 一类的做歪写法")
		}
		if !f.at(searchT0.Add(w)) {
			t.Error("窗口到点仍然没发：用户在界面上等不到结果")
		}
	})

	t.Run("同一刻重复问不再发第二轮", func(t *testing.T) {
		f := newSearchTick(t, "ord")
		f.key("ord", searchT0)
		if !f.at(searchT0.Add(w)) {
			t.Fatal("前置：到点该发一轮")
		}
		// 值没变、窗口也没重挂，此时再发就是「每个排版帧一轮」，比不做防抖更糟。
		if f.at(searchT0.Add(w)) || f.at(searchT0.Add(10*w)) {
			t.Error("pending 没被清掉：没有新值也一再发轮次")
		}
	})

	t.Run("改值重新起窗而不是接着走完", func(t *testing.T) {
		f := newSearchTick(t, "ord")
		f.key("ord", searchT0)
		if f.at(searchT0.Add(w / 2)) {
			t.Fatal("前置：半个窗口时不该发")
		}
		// 用户在窗口中途又打了一个字：起算点要挪到新按键那一刻，否则就是「边打边发」。
		if f.key("order", searchT0.Add(w/2+1)) {
			t.Error("改值当刻就把轮次发了")
		}
		if f.at(searchT0.Add(w)) {
			t.Error("窗口没有随新值重挂：距最后一次按键还不满一个窗口就发了")
		}
		if !f.at(searchT0.Add(w/2 + 1 + w)) {
			t.Error("距最后一次按键满一个窗口后仍然没发")
		}
	})
}

// 代际簿记：作废一轮要把那一轮的取消闭包调掉（②的前半，「只改判据不 cancel」留的那一半洞）。
func TestSchemaSearchAdvanceSupersedesByGeneration(t *testing.T) {
	const w = schemaSearchDebounce
	f := newSearchTick(t, "")
	v := f.v
	// 生产里入口是在 advance 交回 true **之后**才把这一轮的取消闭包挂上（view.go:1865），
	// 这里按同样的形状换成计数器：这一条要证的是「作废一轮必须调掉那一轮的闭包」，
	// 闭包从哪儿来不是这一条的内容。
	var cancelled []uint64
	fire := func(at time.Time) uint64 {
		f.t.Helper()
		if !f.at(at) {
			f.t.Fatalf("距基准 %s 这一刻窗口已到却没发轮次", at.Sub(searchT0))
		}
		seq := v.schemaSearchSeq
		v.schemaSearchCancel = func() { cancelled = append(cancelled, seq) }
		return seq
	}

	f.key("A", searchT0)
	first := fire(searchT0.Add(w))

	// 窗口之后又改值：第一代仍在途，此刻该被作废的是它。
	f.key("B", searchT0.Add(2*w))
	second := fire(searchT0.Add(3 * w))

	// A→B→A：搜索串又回到 "A"，与第一代**值相等**。这就是取证第 1 条的形状——
	// 按值判据第一条协程会重新通过，按代际判它过不了（过不了的那一条由回投闸门③钉）。
	f.key("A", searchT0.Add(4*w))
	third := fire(searchT0.Add(5 * w))

	if !(first < second && second < third) {
		t.Fatalf("代际没有单调推进：%d / %d / %d", first, second, third)
	}
	if first == third {
		t.Fatal("A→B→A 之后代际回到了同一个数，取代判据退化成按值比")
	}
	if len(cancelled) != 2 || cancelled[0] != first || cancelled[1] != second {
		t.Fatalf("取消记录 %v，want [%d %d]：被作废的两代各调一次，当代那一代不该被调",
			cancelled, first, second)
	}
}

func TestSchemaSearchAdvanceEmptyQueryVoidInFlight(t *testing.T) {
	f := newSearchTick(t, "ord")
	const w = schemaSearchDebounce
	f.key("ord", searchT0)
	if !f.at(searchT0.Add(w)) {
		t.Fatal("前置：窗口到点该发一轮")
	}
	seq := f.v.schemaSearchSeq
	cancelled := false
	f.v.schemaSearchCancel = func() { cancelled = true }

	if f.key("", searchT0.Add(w+1)) {
		t.Error("清空输入框还交回一轮：没有查询串可发")
	}
	if !cancelled {
		t.Error("清空没作废在途那一次：框里已经没字了，树还在被旧串一路灌结果")
	}
	if f.v.schemaSearchLoading {
		t.Error("清空后转圈没收：界面上一直挂着「还在搜」的假话")
	}
	if f.v.schemaSearchSeq == seq {
		t.Error("清空没推进代际：那条协程已经发出去的查询回来时仍会落进树")
	}
}

// searchTargets 摆 n 个待加载分支出来。NodeType 用 "database"：它既在可加载集合里，
// 又**不在** registerCompletionEntities 的 tables/views 分派里，于是回投那一段不会
// 顺带去建补全目录——这一族判据要量的是「发几条、落不落树」，不是补全。
func searchTargets(n int) []schemaSearchTarget {
	out := make([]schemaSearchTarget, 0, n)
	prof := config.ConnectionProfile{Name: "闸门库", Type: config.ProfileMSSQL}
	for i := 0; i < n; i++ {
		out = append(out, schemaSearchTarget{node: schemaNodeFor("database", false), profile: prof})
	}
	return out
}

// ②：取消之后剩余分支一条查询都不发（计数判据，不吃时序）。
func TestCollectSchemaSearchUpdatesStopsIssuingAfterCancel(t *testing.T) {
	t.Run("正对照：不取消时每个分支都发一条", func(t *testing.T) {
		calls := 0
		got := collectSchemaSearchUpdates(context.Background(), searchTargets(3),
			func(context.Context, *SchemaNode, *config.ConnectionProfile) ([]*SchemaNode, bool) {
				calls++
				return []*SchemaNode{schemaNodeFor("table", false, schemaNodeFor("column", false))}, true
			}, allowAllSearchScope)
		if calls != 3 {
			t.Fatalf("发了 %d 条查询，want 3（正对照不成立时下面那条「少发」的断言就是恒绿）", calls)
		}
		if len(got) != 3 {
			t.Fatalf("交回 %d 份更新，want 3", len(got))
		}
	})

	t.Run("取消之后剩下的分支一条都不发", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		calls := 0
		got := collectSchemaSearchUpdates(ctx, searchTargets(3),
			func(context.Context, *SchemaNode, *config.ConnectionProfile) ([]*SchemaNode, bool) {
				calls++
				if calls == 2 {
					cancel() // 这一刻起这一轮作废，模拟 UI 线程调 schemaSearchBumpGeneration
				}
				return []*SchemaNode{schemaNodeFor("table", false)}, true
			}, allowAllSearchScope)
		if calls != 2 {
			t.Errorf("取消后一共发了 %d 条，want 2（第三条分支不该再发）", calls)
		}
		if len(got) != 2 {
			t.Errorf("交回 %d 份更新，want 2", len(got))
		}
	})

	t.Run("取消也拦得住递归进去的那一层", func(t *testing.T) {
		// 只在最外层循环查 ctx 是不够的：一棵分支能递归好几层，取消落在递归里
		// 才是「少发查询」，落在循环外只是「少收结果」。
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		calls := 0
		prof := config.ConnectionProfile{Name: "闸门库", Type: config.ProfileMSSQL}
		targets := []schemaSearchTarget{{node: schemaNodeFor("database", false), profile: prof}}
		collectSchemaSearchUpdates(ctx, targets,
			func(context.Context, *SchemaNode, *config.ConnectionProfile) ([]*SchemaNode, bool) {
				calls++
				switch calls {
				case 1:
					// 第一层取回来的子节点自己又是一棵未加载的分支 ⇒ 递归会继续往下发。
					return []*SchemaNode{schemaNodeFor("schema", false)}, true
				case 2:
					cancel()
					return []*SchemaNode{schemaNodeFor("tables", false)}, true
				}
				return nil, false
			}, allowAllSearchScope)
		if calls != 2 {
			t.Errorf("递归里发了 %d 条，want 2（第三层该被 ctx 拦住）", calls)
		}
	})
}

// ③：旧那轮已经发出去的结果回投时不落树、也不清转圈。这一条专门吃取证第 1 条那个缺陷。
func TestApplySchemaSearchUpdatesIgnoresSupersededGeneration(t *testing.T) {
	child := schemaNodeFor("table", false)
	child.Name = "闸门表"
	target := schemaNodeFor("database", false)
	prof := config.ConnectionProfile{Name: "闸门库", Type: config.ProfileMSSQL}
	updates := []schemaSearchUpdate{{node: target, children: []*SchemaNode{child}, profile: prof}}
	root := schemaNodeFor("connection", true, target)

	v := &View{schemaRoot: root, schemaSearchLoading: true}
	current := uint64(7)
	v.schemaSearchSeq = current
	// 框里就是这一轮正在搜的串：把回投判据换回值相等时，这一格恰好让旧那一条**通过**，
	// 于是下面两条断言同时红——这一行就是那条变异会撞上的位置。
	v.schemaSearchLast = "order"
	v.schemaSearch.Editor.SetText("order")

	// 旧那一条（A→B→A 里的第一条）：结果不落树，转圈也不许它撤。
	v.applySchemaSearchUpdates(current-1, root, updates, false, false)
	if target.Loaded || len(target.Children) != 0 {
		t.Error("已被取代的那一轮把结果写进了树")
	}
	if !v.schemaSearchLoading {
		t.Error("已被取代的那一轮撤了转圈：当前那一轮还在跑，界面读到的是一句假话")
	}

	// 正对照：同一份更新、同一个 root，代际对上才该落地。
	v.applySchemaSearchUpdates(current, root, updates, false, false)
	if !target.Loaded || len(target.Children) != 1 || target.Count != 1 || !target.Expanded {
		t.Errorf("当代那一条没落树：loaded=%t children=%d count=%d expanded=%t",
			target.Loaded, len(target.Children), target.Count, target.Expanded)
	}
	if v.schemaSearchLoading {
		t.Error("当代那一条结束了却没撤转圈")
	}
}

func TestApplySchemaSearchUpdatesClearsSpinnerWhenTreeReplaced(t *testing.T) {
	// root 换了（整份换资产、原地刷新）时结果不落树，但转圈照撤：那一份协程确实结束了，
	// 此时再留着 loading 就没人清——界面上是一根永远不掉的转圈。
	target := schemaNodeFor("database", false)
	prof := config.ConnectionProfile{Name: "闸门库", Type: config.ProfileMSSQL}
	updates := []schemaSearchUpdate{{node: target, children: []*SchemaNode{schemaNodeFor("table", false)}, profile: prof}}
	oldRoot := schemaNodeFor("connection", true, target)
	v := &View{schemaRoot: schemaNodeFor("connection", true), schemaSearchLoading: true}

	v.applySchemaSearchUpdates(v.schemaSearchSeq, oldRoot, updates, false, false)

	if v.schemaSearchLoading {
		t.Error("树换了之后转圈没撤")
	}
	if target.Loaded {
		t.Error("结果写进了旧树的那一份节点")
	}
}

// 覆盖面边界，写在代码旁边而不是只写在文档里：
//   - 排版里那一句 `go func(...)` 本身没有闸门。三处接缝各自有判据，但「入口把这三处
//     串起来了」这一条只能读代码确认。要钉它得让真实入口起一轮协程，而那一条协程会去
//     拨号——本包既有的做法是把 driver/dsn 直接递给内层函数（session_test.go 的
//     newSessFixture 那一档），搜索这条路上没有那个入口，故留到 §10.3 实机项。
//   - `view.go:3331` 唤醒条件里新加的 `|| v.schemaSearchPending` 同理：它吃的是
//     `gtx.Execute(op.InvalidateCmd{At:})`，离线没有排版循环。闸门只钉 pending 这一格
//     该不该立起来（①第一项），「立起来之后真的会再醒一次」留实机。
//   - context.WithCancel 挂在 lifecycleContext 的 children 表上，**只有 cancel 能解绑**。
//     这一条靠协程尾部那一句 defer cancel() 兜住，而那条 defer 只有真起协程才会执行，
//     所以「每搜一次净漏一个节点」这件事离线证不到，只能实机连着敲看内存。
