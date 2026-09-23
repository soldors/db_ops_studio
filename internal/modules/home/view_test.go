package home

import (
	"fmt"
	"image"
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
	h.v.OnGoTrace = func() { h.hit("mssql_trace") }
	h.v.OnGoOracleTrace = func() { h.hit("oracle_trace") }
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

// click 走两帧：路由器要到 r.Frame 才把队列里的事件派发进本帧注册的输入区，
// Clicked 得在下一帧才读得到。只走一帧会把每一击都记到上一个坐标上。
func (h *benchHarness) click(x, y int) {
	h.at = image.Pt(x, y)
	pt := f32.Pt(float32(x), float32(y))
	// 事件时间必须是单调递增的时长，手势靠它判双击；每次试击推一格。
	h.tick += 2 * time.Millisecond
	h.r.Queue(
		pointer.Event{Kind: pointer.Press, Time: h.tick, Position: pt,
			Source: pointer.Mouse, Buttons: pointer.ButtonPrimary},
		pointer.Event{Kind: pointer.Release, Time: h.tick + time.Millisecond, Position: pt,
			Source: pointer.Mouse},
	)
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

// ---------------------------------------------------------------------------
// 卡片动作：按资产身份缓存，按类型分派
// ---------------------------------------------------------------------------

// TestAssetActionsAreCachedAndRoutedByType 守两件容易写错的事：动作控件必须按资产
// ID 稳定复用（地址一变 Clickable 就点不动），以及每张卡的动作要认得自己那张卡
// ——缓存按索引复用就会串到邻居身上。
func TestAssetActionsAreCachedAndRoutedByType(t *testing.T) {
	v := NewView()
	var routed []string
	v.OnGoTrace = func() { routed = append(routed, "mssql") }
	v.OnGoOracleTrace = func() { routed = append(routed, "oracle") }
	v.OnGoSSH = func() { routed = append(routed, "ssh") }
	v.OnOpenQueryProfile = func(name string) { routed = append(routed, "query:"+name) }

	oracle := v.assetWidgets(AssetCard{ID: "o1", Name: "Oracle-账务", Type: config.ProfileOracle})
	if again := v.assetWidgets(AssetCard{ID: "o1", Name: "同一张卡改了显示名", Type: config.ProfileOracle}); again != oracle {
		t.Fatal("同一资产 ID 每帧拿到的是新控件：点击会点不动")
	}
	oracle.trace.OnClick()
	oracle.terminal.OnClick()
	// 名字在建好时绑定，之后不逐帧重赋：逐帧重新赋值正是 themeCard 点不动的成因。
	oracle.query.OnClick()

	mssql := v.assetWidgets(AssetCard{ID: "m1", Name: "核心账务库", Type: config.ProfileMSSQL})
	mssql.trace.OnClick()
	mssql.query.OnClick()

	want := []string{"oracle", "ssh", "query:Oracle-账务", "mssql", "query:核心账务库"}
	if fmt.Sprint(routed) != fmt.Sprint(want) {
		t.Fatalf("动作路由 = %v，期望 %v", routed, want)
	}
	if oracle.star == mssql.star {
		t.Fatal("两张卡共用同一个收藏星：星号会串到别人身上")
	}
	if oracle.query == mssql.query {
		t.Fatal("两张卡共用同一个查询按钮：跳转会把查询开在别的库上")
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
		"mssql_trace", "oracle_trace",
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
