package home

import (
	"fmt"
	"image"
	"image/color"
	"sort"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// ---------------------------------------------------------------------------
// 夹具：真布局 + 跨帧合成点击。可点坐标一律由命中区扫出来，不写死。
// ---------------------------------------------------------------------------

type benchHarness struct {
	v    *View
	th   *theme.Theme
	gtx  gio.Context
	r    *input.Router
	size image.Point

	hits map[string][]image.Point
	at   image.Point
	tick time.Duration
}

func newBenchHarness(t *testing.T, snap Snapshot, size image.Point) *benchHarness {
	t.Helper()
	h := &benchHarness{
		v:    NewView(),
		th:   theme.New(),
		size: size,
		hits: map[string][]image.Point{},
	}
	h.v.SetSnapshot(snap)
	h.v.OnNewQuery = func() { h.hit("new_query") }
	h.v.OnOpenQueryProfile = func(name string) { h.hit("query:" + name) }
	h.v.OnGoSSH = func() { h.hit("ssh") }
	h.v.OnGoSettings = func() { h.hit("settings") }
	h.v.OnGoTrace = func(name string) { h.hit("mssql_trace:" + name) }
	h.v.OnGoOracleTrace = func(name string) { h.hit("oracle_trace:" + name) }
	h.v.OnGoFormat = func() { h.hit("format") }
	h.v.OnToggleFavorite = func(id string) { h.hit("favorite:" + id) }
	h.v.OnReload = func() { h.hit("reload") }

	var r input.Router
	h.r = &r
	h.gtx = gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		// 1:1 而不是零值：Metric 全零时每档字号都塌成 0 像素，整屏没有可点区。
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	return h
}

// layout 走一次真布局；h.gtx.Reset() 其实是内嵌 *op.Ops 的 Reset，
// Source/Metric/Constraints 都得自己按帧摆好。
func (h *benchHarness) layout() gio.Dimensions {
	h.gtx.Reset()
	h.gtx.Now = time.Now()
	h.gtx.Constraints = gio.Exact(h.size)
	return h.v.Layout(h.gtx, h.th)
}

func (h *benchHarness) frame() {
	h.layout()
	h.r.Frame(h.gtx.Ops)
}

func (h *benchHarness) hit(key string) {
	h.hits[key] = append(h.hits[key], h.at)
}

// click 把按下与抬起分派到两个帧周期里，各自前后都要走一次 Frame。
//
// 两件事都得靠帧来交代，缺一件就有假故障：
//
// 其一，路由器要到 r.Frame 才把队列里的事件派发进本帧注册的输入区，Clicked 得在
// 下一帧才读得到；只走一帧会把每一击都记到上一个坐标上。
//
// 其二，按下与抬起**不能挤在同一次 Queue 里**。同帧排队时两者是对着同一份区域快照
// 派发的，指头从上一个可点区挪过来时，抬起事件找不到落点，目标 Clickable 就停在
// pressed=true 上出不来：下一次按下被 `if c.pressed { break }` 吞掉，用户看到的是
// 「点第一下没反应，第二下才 toggle」。真机不会走到这条路上——app 的事件循环是一条
// 事件一次 Queue，抬起总在下一个渲染周期到。窄窗口那条格距闸门就是这么被假故障绊住的：
// 整片扫描时每个星带会撞上好几个采样点，毒害只废掉第一个，扫别的地方也就察觉不到。
func (h *benchHarness) click(x, y int) {
	h.at = image.Pt(x, y)
	pt := f32.Pt(float32(x), float32(y))
	// 事件时间必须是单调递增的时长，手势靠它判双击；每次试击推一格。
	h.tick += 30 * time.Millisecond
	h.r.Queue(pointer.Event{Kind: pointer.Press, Time: h.tick, Position: pt,
		Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	h.frame()
	h.r.Queue(pointer.Event{Kind: pointer.Release, Time: h.tick + 30*time.Millisecond, Position: pt,
		Source: pointer.Mouse})
	h.frame()
	h.frame()
}

// scan 从上到下、从左到右逐点试击，直到 want 全部被点着或扫完整个窗口。
// 步长 20x16：小于窗内最小的目标（22dp 见方的收藏星），保证任何连续命中区
// 至少落进一个采样点。
func (h *benchHarness) scan(want []string) {
	covered := func() bool {
		for _, key := range want {
			if len(h.hits[key]) == 0 {
				return false
			}
		}
		return true
	}
	for y := 2; y < h.size.Y; y += 16 {
		for x := 2; x < h.size.X; x += 20 {
			h.click(x, y)
			if covered() {
				return
			}
		}
	}
}

func (h *benchHarness) missing(want []string) []string {
	var out []string
	for _, key := range want {
		if len(h.hits[key]) == 0 {
			out = append(out, key)
		}
	}
	return out
}

func (h *benchHarness) inventory() string {
	keys := make([]string, 0, len(h.hits))
	for key := range h.hits {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s@%v", key, h.hits[key][0]))
	}
	return strings.Join(parts, " ")
}

// benchSnapshot 是四种资产各一张卡的工作台：够测出「动作有没有接错人」。
func benchSnapshot() Snapshot {
	card := func(id, name string, kind config.ProfileType, favorite, monitored bool) AssetCard {
		out := AssetCard{
			ID: id, Name: name, Type: kind, Engine: EngineBadge(kind),
			Address: "10.0.0.5:1433 · ERP", Favorite: favorite, Monitored: monitored,
		}
		if monitored {
			out.Status = "SQL 跟踪运行中"
		}
		return out
	}
	return Snapshot{
		Assets: []AssetCard{
			card("a1", "核心账务库", config.ProfileMSSQL, true, true),
			card("a2", "归档库", config.ProfileMSSQL, false, false),
			card("a3", "Oracle-账务", config.ProfileOracle, false, false),
			card("a4", "跳板机", config.ProfileSSH, false, false),
		},
		Sessions:     2,
		MSSQLRunning: true,
		MSSQLEvents:  5,
		Chains: []Chain{
			{Source: ChainOracle, Instance: "PROD", Root: "SID 5 · ORDER_APP · jdbc", Wait: 90,
				WaitText: "最长挂起 90 s", Victims: []string{"SID 8 等待 enq: TX · 90 s"}},
			{Source: ChainMSSQL, Instance: "ERP", Root: "SID 54 · OrderSyncService",
				WaitText: "死锁 10:30:00", Victims: []string{"SID 89 · ReportWorkerJob"}},
		},
		Feed: []FeedEvent{
			{At: time.Now(), Badge: "MSSQL", Text: "捕获死锁", Detail: "ERP"},
			{At: time.Now(), Badge: "API", Text: "GET https://api.local/health", Detail: "200 · 15 ms", OK: true},
		},
		TakenAt: time.Now(),
	}
}

// ---------------------------------------------------------------------------
// 文案与「未采集」口径
// ---------------------------------------------------------------------------

func TestStatusTextFollowsSnapshot(t *testing.T) {
	v := NewView()
	if got := v.StatusText(); got != "工作台 | 尚未配置资产，前往设置中心添加" {
		t.Fatalf("空快照的状态栏 = %q", got)
	}
	snap := benchSnapshot()
	v.SetSnapshot(snap)
	want := "工作台 | 纳管资产 4 个（监控中 1 · 未监控 3）· 已连接会话 2 个"
	if got := v.StatusText(); got != want {
		t.Fatalf("StatusText() = %q，期望 %q", got, want)
	}
	// 状态栏说的是快照里的数，不是资产存储里的数：换了快照必须跟着换。
	snap.Assets = snap.Assets[:2]
	v.SetSnapshot(snap)
	if got := v.StatusText(); !strings.Contains(got, "纳管资产 2 个") {
		t.Fatalf("状态栏没跟着快照走：%q", got)
	}
}

// TestMetricCardsNeverInventNumbers 钉住拍板口径 ①：没有采集器的地方一律显示
// 「未采集 · 原因」，既不许编演示数字，也不许只甩一个没有解释的「未采集」。
func TestMetricCardsNeverInventNumbers(t *testing.T) {
	byLabel := func(snap Snapshot) map[string]metricSpec {
		out := map[string]metricSpec{}
		for _, spec := range benchViewWith(snap).metricSpecs() {
			out[spec.label] = spec
		}
		return out
	}

	// 什么都没跑：事件数与阻塞链两格都没有数字，副行只解释原因。
	nothing := byLabel(Snapshot{})
	for _, label := range []string{"本次会话捕获事件", "活跃阻塞与死锁"} {
		spec := nothing[label]
		if spec.value != "" {
			t.Fatalf("%s 在没跑跟踪时被编出了数字：%+v", label, spec)
		}
		if spec.sub == "" || strings.Contains(spec.sub, "未采集") {
			t.Fatalf("%s 的副行没只写原因（「未采集」只该出现在大数字位那一处）：%+v", label, spec)
		}
	}
	for label, spec := range nothing {
		if strings.Contains(spec.value, "未采集") {
			t.Fatalf("%s 把「未采集」写进了大数字位，跟真数字混在一起", label)
		}
	}

	// 跟踪在跑但一条没捕到：0 是一句真话。
	running := byLabel(Snapshot{MSSQLRunning: true, OracleRunning: true})
	if got := running["本次会话捕获事件"]; got.value != "0" {
		t.Fatalf("跟踪在跑、计数为 0 时显示 %q，期望 \"0\"", got.value)
	}
	if got := running["活跃阻塞与死锁"]; got.value != "0" || got.alert {
		t.Fatalf("两路都在跑、暂无链时应亮 0 且不报警：%+v", got)
	}

	// 捕到了东西就报数；有链就报警。
	captured := byLabel(Snapshot{
		MSSQLRunning: true, MSSQLEvents: 5, OracleEvents: 2,
		Chains: []Chain{{Wait: 90}, {Wait: 3}},
	})
	if got := captured["本次会话捕获事件"]; got.value != "7" {
		t.Fatalf("两路事件没有相加：%+v", got)
	}
	if got := captured["活跃阻塞与死锁"]; got.value != "2" || !got.alert {
		t.Fatalf("有阻塞链却没报警：%+v", got)
	}
	// 会话与资产两格永远有数（0 也是真话），不需要未采集态；但资产为 0 时要说清为什么。
	if got := nothing["已连接终端会话"]; got.value != "0" {
		t.Fatalf("终端会话格不该是未采集：%+v", got)
	}
	if got := nothing["纳管资产"]; got.value != "0" || got.sub != "设置中心里还没有资产" {
		t.Fatalf("没有资产时该说明为什么是 0：%+v", got)
	}
}

func benchViewWith(snap Snapshot) *View {
	v := NewView()
	v.SetSnapshot(snap)
	return v
}

// TestMetricCardsShareOneHeight 量四张指标卡在同样约束下各自回报的高度。这一排是一条
// 横向 Flex，卡片量多高就占多高：只要有一档行高不同，整排的下沿就错开，用户看到的不是
// 「这一格没数据」而是「四个卡片高度不一致」（实机报的就是这个）。
// 空快照那一屏是这条断言的正面证据：它同时含「未采集」与有数字两种卡，所以逐档计数也钉住
// 了「两种都在」——四种全有数字时，比高度就成了空话。
func TestMetricCardsShareOneHeight(t *testing.T) {
	for _, tc := range []struct {
		name      string
		snap      Snapshot
		wantBlank int
	}{
		{"什么都没跑", Snapshot{}, 2},
		{"四格都有数字", benchSnapshot(), 0},
	} {
		h := newBenchHarness(t, tc.snap, image.Pt(1180, 760))
		specs := h.v.metricSpecs()
		blank := 0
		heights := make([]int, 0, len(specs))
		for _, spec := range specs {
			if spec.value == "" {
				blank++
			}
			h.gtx.Reset()
			h.gtx.Now = time.Now()
			// 列宽按 Flexed(1) 在 1180 宽窗口里分到的那一档给，四张卡共用同一约束。
			h.gtx.Constraints = gio.Constraints{Max: image.Pt(280, 400)}
			heights = append(heights, h.v.metricCard(h.gtx, h.th, spec).Size.Y)
		}
		if blank != tc.wantBlank {
			t.Fatalf("%s：未采集态的卡有 %d 张，期望 %d 张（这一屏的档位构成变了，"+
				"等高断言也就失去了意义）", tc.name, blank, tc.wantBlank)
		}
		for i, got := range heights {
			if got != heights[0] {
				t.Fatalf("%s：第 %d 张卡高 %d，首卡高 %d，四张不等高：%v", tc.name, i, got, heights[0], heights)
			}
		}
		// 整排的高度必须正好等于一张卡：等高却被交叉轴对齐推到不同纵向位置的排布，
		// 上面那圈比的是各自回报的高度、看不出来，这里比整排才看得见。
		// 约束只给 Max 不给 Min——Flex 会把自己的回报夹进 Min，Exact 会让整排恒等于窗口高。
		h.gtx.Reset()
		h.gtx.Now = time.Now()
		h.gtx.Constraints = gio.Constraints{Max: image.Pt(1180, 760)}
		if band := h.v.layoutMetrics(h.gtx, h.th); band.Size.Y != heights[0] {
			t.Fatalf("%s：指标带高 %d，单卡高 %d——这一排里还有别的东西在顶高度",
				tc.name, band.Size.Y, heights[0])
		}
	}
}

// ---------------------------------------------------------------------------
// 卡片动作：按资产身份缓存，按类型分派
// ---------------------------------------------------------------------------

// TestAssetActionsAreCachedAndRoutedByType 守两件容易写错的事：动作控件必须按资产
// ID 稳定复用（地址一变 Clickable 就点不动），以及每张卡的动作要认得自己那张卡
// ——缓存按索引复用就会串到邻居身上。
func TestAssetActionsAreCachedAndRoutedByType(t *testing.T) {
	v := NewView()
	var routed []string
	v.OnGoTrace = func(name string) { routed = append(routed, "mssql:"+name) }
	v.OnGoOracleTrace = func(name string) { routed = append(routed, "oracle:"+name) }
	v.OnGoSSH = func() { routed = append(routed, "ssh") }
	v.OnOpenQueryProfile = func(name string) { routed = append(routed, "query:"+name) }

	oracle := AssetCard{ID: "o1", Name: "Oracle-账务", Type: config.ProfileOracle}
	mssql := AssetCard{ID: "m1", Name: "核心账务库", Type: config.ProfileMSSQL}
	ssh := AssetCard{ID: "s1", Name: "跳板机", Type: config.ProfileSSH}
	v.SetSnapshot(Snapshot{Assets: []AssetCard{oracle, mssql, ssh}})

	o := v.assetWidgets(oracle)
	if again := v.assetWidgets(AssetCard{ID: "o1", Name: "同一张卡改了显示名", Type: config.ProfileOracle}); again != o {
		t.Fatal("同一资产 ID 每帧拿到的是新控件：点击会点不动")
	}
	o.trace.OnClick()
	v.assetWidgets(ssh).terminal.OnClick()
	o.query.OnClick()
	m := v.assetWidgets(mssql)
	m.trace.OnClick()
	m.query.OnClick()

	want := []string{"oracle:Oracle-账务", "ssh", "query:Oracle-账务", "mssql:核心账务库", "query:核心账务库"}
	if fmt.Sprint(routed) != fmt.Sprint(want) {
		t.Fatalf("动作路由 = %v，期望 %v", routed, want)
	}
	if o.star == m.star {
		t.Fatal("两张卡共用同一个收藏星：星号会串到别人身上")
	}
	if o.query == m.query {
		t.Fatal("两张卡共用同一个查询按钮：跳转会把查询开在别的库上")
	}

	// 改名之后 ID 不变、控件也不变，但动作必须跟着新名字走：把名字烘焙进闭包的
	// 写法在这里会红。
	v.SetSnapshot(Snapshot{Assets: []AssetCard{
		{ID: "o1", Name: "Oracle-账务二库", Type: config.ProfileOracle}, mssql, ssh,
	}})
	if again := v.assetWidgets(oracle); again != o {
		t.Fatal("改名把控件换掉了：手势状态会丢")
	}
	routed = routed[:0]
	o.query.OnClick()
	o.trace.OnClick()
	if want := []string{"query:Oracle-账务二库", "oracle:Oracle-账务二库"}; fmt.Sprint(routed) != fmt.Sprint(want) {
		t.Fatalf("改名后动作还送到旧名字：%v，期望 %v", routed, want)
	}

	// 资产被删掉之后（快照里已经没有它），缓存里那颗控件点下去不该再送任何东西：
	// 送出去就是一个指向不存在资产的页签。
	v.SetSnapshot(Snapshot{Assets: []AssetCard{mssql}})
	routed = routed[:0]
	o.query.OnClick()
	o.trace.OnClick()
	if len(routed) != 0 {
		t.Fatalf("已删除的资产还能跳出去：%v", routed)
	}
}

// TestStarTierKeepsTheTwoAxesIndependent 钉住收藏星的四档：悬停只加底、收藏只换墨。
// 合在一起的写法（用同一个 if/else 链决定 bg 和 ink）会漏掉「悬停未收藏」那一档，
// 于是鼠标划过一颗空星什么反应都没有——正是被点过名要统一修的那类不一致。
// 底走 ColorHoverControl 而不是自造一档，是为了和列表行、标题栏按钮同一深浅。
func TestStarTierKeepsTheTwoAxesIndependent(t *testing.T) {
	var none color.NRGBA
	for _, tc := range []struct{ hovered, favorite bool }{
		{false, false}, {true, false}, {false, true}, {true, true},
	} {
		bg, ink := starTier(tc.hovered, tc.favorite)
		wantBg, wantInk := none, theme.ColorOutline
		if tc.hovered {
			wantBg = theme.ColorHoverControl
		}
		if tc.favorite {
			wantInk = theme.ColorOnPrimaryContainer
		}
		if bg != wantBg || ink != wantInk {
			t.Fatalf("starTier(hovered=%v, favorite=%v) = bg%v ink%v，期望 bg%v ink%v",
				tc.hovered, tc.favorite, bg, ink, wantBg, wantInk)
		}
	}
	// 收藏档必须是**更醒目**的那一档，不能只是「颜色不同」：2026-09-23 抬弱化档之后
	// 曾反转成「未收藏 5.74 > 已收藏 5.00」，同一个 IconStar 字形下收藏与否读反了。
	// 对比度关系本身由 theme 包的 TestPrimaryInkOutranksPlainInk 守，这里只钉 token 选择。
	if theme.ColorOnPrimaryContainer == theme.ColorOutline {
		t.Fatal("主色墨与弱化墨同色，这一档分不出收藏与否")
	}
}

// ---------------------------------------------------------------------------
// 全窗可点性扫描
// ---------------------------------------------------------------------------
// TestEveryWorkbenchActionIsClickable 在 1180x900 的离屏窗口里逐点合成真按下/抬起，
// 要求工作台每一个动作都能被点着。回归的是 themeCard 那一类事故：Clickable 按值
// 传递或逐帧重建，输入 tag 帧帧变化，界面看着正常但整片点不动。
func TestEveryWorkbenchActionIsClickable(t *testing.T) {
	h := newBenchHarness(t, benchSnapshot(), image.Pt(1180, 900))
	h.frame() // 第一帧只注册输入区
	want := []string{
		"new_query", "format", "ssh", "settings", "reload",
		// 看板级那两枚图标按钮跨两个来源，没有「这一条链属于哪台」可带，因此带空名；
		// 卡上的「跟踪」必须各自带上自己那张卡的名字，否则「跳转带上下文」就是空话。
		"mssql_trace:", "oracle_trace:",
		"mssql_trace:核心账务库", "mssql_trace:归档库", "oracle_trace:Oracle-账务",
		"query:核心账务库", "query:归档库", "query:Oracle-账务", "query:跳板机",
		"favorite:a1", "favorite:a2", "favorite:a3", "favorite:a4",
	}
	h.scan(want)
	if missing := h.missing(want); len(missing) > 0 {
		t.Fatalf("这些动作在整个窗口里都点不着：%v（已点到的：%s）", missing, h.inventory())
	}
	// 「管理全部资产」必须被推到这一带的最右端。`Flexed` 占位若回报 0 宽，Gio 按
	// 回报值推进，按钮会静默贴回左边那句「(N 个资产 · M 个已接入监控)」——点得到、
	// 位置却是错的，只有这条坐标断言抓得住（截图走查是另一张网）。
	if hits := h.hits["settings"]; len(hits) > 0 && hits[0].X < 900 {
		t.Fatalf("「管理全部资产」没被推到最右：首个命中点 x=%d，窗口宽 1180", hits[0].X)
	}
	// 每个动作只该被它的第一个命中点认出来一次以上才有意义：这里要的是
	// 收藏星按卡认领——一个坐标只会点亮它自己那张卡。
	seen := map[image.Point]string{}
	for _, id := range []string{"a1", "a2", "a3", "a4"} {
		hits := h.hits["favorite:"+id]
		if len(hits) == 0 {
			continue
		}
		if other, dup := seen[hits[0]]; dup {
			t.Fatalf("%s 与 %s 的收藏星是同一个坐标 %v：星号命中区重叠", id, other, hits[0])
		}
		seen[hits[0]] = id
	}
}

func absDiff(a, b int) int {
	if a < b {
		return b - a
	}
	return a - b
}

// TestNarrowWindowKeepsAssetColumnsEqual 在 880 宽的窄窗口里量资产矩阵的格距。
// 一行四张是原型的 grid-cols-4；末行不足四张时靠补位弹簧撑住格宽，抽掉弹簧的那一张
// 会被 Flexed 摊成整行宽。量的仍是命中区坐标而不是 Dimensions：Flex 把自己的回报夹进
// 约束，外层 Dimensions 对这种走形完全无感（见 3.12 起的那几条 Flex 记录）。
// 容差 42 ≈ 扫描步长 20 的两倍：命中点落在格子的哪一格像素是不确定的，而弹簧缺失带来
// 的偏差是一整张卡的宽度（>150 像素），不会埋进噪声里。
func TestNarrowWindowKeepsAssetColumnsEqual(t *testing.T) {
	cards := make([]AssetCard, 0, 5)
	for i := 1; i <= 5; i++ {
		cards = append(cards, AssetCard{
			ID: fmt.Sprintf("n%d", i), Name: fmt.Sprintf("库-%d", i),
			Type: config.ProfileMSSQL, Engine: EngineBadge(config.ProfileMSSQL),
			Address: "10.0.0.5:1433 · ERP",
		})
	}
	// 不给链也不给事件流：这一屏只测格距，别的带子留出自己的高度。
	h := newBenchHarness(t, Snapshot{Assets: cards, TakenAt: time.Now()}, image.Pt(880, 1200))
	h.frame()
	ordered := assetOrder(cards) // 行序由生产代码排，测试只负责量它落点的位置
	want := make([]string, 0, 10)
	for _, c := range ordered {
		want = append(want, "favorite:"+c.ID, "mssql_trace:"+c.Name)
	}
	h.scan(want)
	if missing := h.missing(want); len(missing) > 0 {
		t.Fatalf("窄窗口里有动作点不着：%v（%s）", missing, h.inventory())
	}
	starX := func(c AssetCard) int { return h.hits["favorite:"+c.ID][0].X }
	footX := func(c AssetCard) int { return h.hits["mssql_trace:"+c.Name][0].X }

	row1 := ordered[:assetCols]
	pitch := starX(row1[1]) - starX(row1[0])
	if pitch < 60 {
		t.Fatalf("相邻两张卡的星号只差 %d 像素，四列根本没摊开", pitch)
	}
	for i := 1; i < assetCols-1; i++ {
		got := starX(row1[i+1]) - starX(row1[i])
		if absDiff(got, pitch) > 42 {
			t.Fatalf("第一行第 %d、%d 列间距 = %d，与首间距 %d 不符：四列不等宽", i, i+1, got, pitch)
		}
	}
	// 末行那张必须和满行的一样宽：这正是补位弹簧的存在理由。卡宽用「星号到右侧动作」
	// 这段内跨来量，两者之差比的是同一张卡内部的同一段，不用去猜列间距与内缩。
	last := ordered[assetCols]
	if got := starX(last); absDiff(got, starX(row1[0])) > 42 {
		t.Fatalf("末行卡片没落在第一列：星号 x=%d，满行首卡 x=%d", got, starX(row1[0]))
	}
	inner := footX(row1[0]) - starX(row1[0])
	for i, c := range ordered {
		if got := absDiff(footX(c)-starX(c), inner); got > 42 {
			t.Fatalf("第 %d 张卡的内跨 = %d，与首卡 %d 相差 %d：格宽不等", i, footX(c)-starX(c), inner, got)
		}
	}
}

// TestWorkbenchBandsRenderWithoutPanic 空快照那一屏没有任何数据，但不能炸、也不能
// 交出零尺寸：布局阶段炸一次就是整个程序起不来。
func TestWorkbenchBandsRenderWithoutPanic(t *testing.T) {
	for _, tc := range []struct {
		name string
		snap Snapshot
	}{
		{"全空", Snapshot{}},
		{"只有资产", Snapshot{Assets: benchSnapshot().Assets}},
		{"只有链", Snapshot{Chains: benchSnapshot().Chains}},
		{"只有事件流", Snapshot{Feed: benchSnapshot().Feed}},
		{"超出屏幕的事件流", Snapshot{Feed: manyFeed(40)}},
		{"窄窗口", Snapshot{Assets: benchSnapshot().Assets, Chains: benchSnapshot().Chains}},
	} {
		size := image.Pt(1180, 760)
		if tc.name == "窄窗口" {
			size = image.Pt(820, 620)
		}
		h := newBenchHarness(t, tc.snap, size)
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("%s（%v）布局阶段炸了：%v", tc.name, size, r)
				}
			}()
			for frame := 0; frame < 2; frame++ {
				dims := h.layout()
				if dims.Size.X <= 0 || dims.Size.Y <= 0 {
					t.Fatalf("%s 交出空尺寸：%v", tc.name, dims.Size)
				}
				h.r.Frame(h.gtx.Ops)
			}
		}()
	}
}

func manyFeed(n int) []FeedEvent {
	out := make([]FeedEvent, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, FeedEvent{
			At: time.Now(), Badge: "API", Text: fmt.Sprintf("GET /x/%d", i),
			Detail: "200 · 1 ms", OK: true,
		})
	}
	return out
}
