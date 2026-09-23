package layout

import (
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/modules/api_client"
	"db_ops_studio/internal/modules/home"
	"db_ops_studio/internal/modules/mssql_profiler"
	"db_ops_studio/internal/modules/oracle_profiler"
)

// 本文件守的是工作台的数据口径，不是像素：拍板说定「只画真拿得到的数」，
// 所以这里逐条钉住「什么东西能上屏、上屏长什么样、什么东西一律不许编」。

func TestBuildWorkbenchSnapshotWithoutInputs(t *testing.T) {
	at := time.Now()
	snap := buildWorkbenchSnapshot(workbenchInputs{}, at)
	if !snap.TakenAt.Equal(at) {
		t.Fatalf("快照时间没带出来： %+v != %v", snap.TakenAt, at)
	}
	if len(snap.Assets) != 0 || len(snap.Chains) != 0 || len(snap.Feed) != 0 {
		t.Fatalf("没有输入却凭空造出了内容：资产 %d 链 %d 事件 %d",
			len(snap.Assets), len(snap.Chains), len(snap.Feed))
	}
	if snap.Sessions != 0 || snap.MSSQLRunning || snap.OracleRunning {
		t.Fatalf("空输入的态势位不该是 true： %+v", snap)
	}
}

func TestAssetCardsCarryFavoriteAndMonitoredSource(t *testing.T) {
	in := workbenchInputs{
		Profiles: []config.ConnectionProfile{
			{ID: "m1", Name: "核心账务库", Type: config.ProfileMSSQL},
			{ID: "o1", Name: "Oracle-账务", Type: config.ProfileOracle},
			{ID: "s1", Name: "跳板机", Type: config.ProfileSSH},
			{ID: "s2", Name: "没人连的跳板机", Type: config.ProfileSSH},
			{ID: "a1", Name: "网关接口", Type: config.ProfileAPI},
		},
		Prefs:     config.AppSettings{Favorites: []string{"a1"}},
		Terminals: []string{"跳板机"},
		MSSQL:     traceState{running: true, profile: "核心账务库", captured: 7},
	}
	cards := assetCards(in)
	byID := map[string]home.AssetCard{}
	for _, c := range cards {
		byID[c.ID] = c
		// 卡片身份必须带上 Type，视图靠它决定第二个动作按钮跳哪儿。
		if c.Type == "" {
			t.Fatalf("资产 %q 没有 Type，卡片动作无法按类型分派", c.ID)
		}
	}
	if got := byID["m1"].Status; got != "SQL 跟踪运行中" || !byID["m1"].Monitored {
		t.Fatalf("跟踪绑定的 MSSQL 资产状态 = %q monitored=%v", got, byID["m1"].Monitored)
	}
	if got := byID["s1"].Status; got != "终端会话在线" || !byID["s1"].Monitored {
		t.Fatalf("在线 SSH 资产状态 = %q monitored=%v", got, byID["s1"].Monitored)
	}
	// 同名不代表同一条：另一台没连上的 SSH 不能跟着亮。
	if byID["s2"].Monitored || byID["s2"].Status != "" {
		t.Fatalf("未连接的资产被误标成监控中：%q", byID["s2"].Status)
	}
	// 程序不主动探测数据库连通性，所以 API 资产只会是「未监控」，绝不会是「离线」。
	if byID["a1"].Monitored || byID["a1"].Favorite != true {
		t.Fatalf("API 资产应「未监控 + 已收藏」，实际 monitored=%v favorite=%v",
			byID["a1"].Monitored, byID["a1"].Favorite)
	}
	// 跟踪跑着但绑的是别的名字，Oracle 卡不能跟着亮。
	if byID["o1"].Monitored {
		t.Fatal("跟踪名与资产名不符时也标了监控中")
	}
}

// TestOrphanFavoriteProducesNoCard 守的是「收藏 ID 先于资产存在」这一格：删掉一个
// profile 不会去清理 AppSettings.Favorites，于是收藏表里会留下孤儿。卡列表以 profile
// 为准，孤儿连一张卡都换不出来，也就不会被「收藏 N 个」报出去——反过来，如果哪天
// 有人为了让星号亮而按收藏表造卡，界面上就会多出一张点开哪都无效的资产。
func TestOrphanFavoriteProducesNoCard(t *testing.T) {
	in := workbenchInputs{
		Profiles: []config.ConnectionProfile{
			{ID: "m1", Name: "核心账务库", Type: config.ProfileMSSQL},
		},
		Prefs: config.AppSettings{Favorites: []string{"gone", "m1"}},
	}
	cards := assetCards(in)
	if len(cards) != 1 {
		t.Fatalf("卡片数 = %d，孤儿收藏也造了卡：%+v", len(cards), cards)
	}
	if !cards[0].Favorite || cards[0].ID != "m1" {
		t.Fatalf("在世的收藏没被标出来：%+v", cards[0])
	}
	// 「收藏 N 个」是按卡列表数出来的，所以这里数一遍就等于数了那句文案。
	favorites := 0
	for _, c := range buildWorkbenchSnapshot(in, time.Now()).Assets {
		if c.Favorite {
			favorites++
		}
	}
	if favorites != 1 {
		t.Fatalf("快照里有 %d 张收藏卡，孤儿也跟着亮了", favorites)
	}
}

func TestOracleChainShowsRootAndVictims(t *testing.T) {
	rows := []oracle_profiler.SessionRow{
		{InstID: 1, SID: 5, Serial: 1, Username: "ORDER_APP", Program: "jdbc@APP-01"},
		{
			InstID: 1, SID: 8, Serial: 2, Username: "REPORT_APP", Program: "cron@APP-02",
			WaitEvent: "enq: TX - row lock contention", SecondsInWait: 90, BlockingSID: 5,
		},
		{
			InstID: 1, SID: 9, Serial: 3, Program: "sqlplus@DEV-07",
			WaitEvent: "log file sync", SecondsInWait: 7, BlockingSID: 5,
		},
		// 没有孩子的会话只是「没挡住谁」，不是阻塞源，不该占看板一行。
		{InstID: 1, SID: 42, Serial: 9, Username: "SCOTT", Program: "sqldev"},
	}
	chains := oracleChains("PROD", rows, workbenchChainLimit)
	if len(chains) != 1 {
		t.Fatalf("链数 = %d，期望 1（只有真挡住了人的会话才算链）", len(chains))
	}
	chain := chains[0]
	if chain.Source != home.ChainOracle || chain.Instance != "PROD" {
		t.Fatalf("链的来源/实例不对： %+v", chain)
	}
	if want := "SID 5 · ORDER_APP · jdbc@APP-01"; chain.Root != want {
		t.Fatalf("阻塞源 = %q，期望 %q", chain.Root, want)
	}
	if len(chain.Victims) != 2 {
		t.Fatalf("被阻塞会话数 = %d，期望 2：%q", len(chain.Victims), chain.Victims)
	}
	if chain.Wait != 90 || chain.WaitText != "最长挂起 90 s" {
		t.Fatalf("等待时长 = %.0f（%q），期望 90", chain.Wait, chain.WaitText)
	}
	// 挂最久的那条排在前面：看板要先回答「谁被挂得最久」。
	if !strings.HasPrefix(chain.Victims[0], "SID 8 ") {
		t.Fatalf("被阻塞会话未按等待时长降序：%q", chain.Victims)
	}
}

func TestMSSQLDeadlockReportBecomesChain(t *testing.T) {
	// ParseDeadlockReport 写完一直没有调用方，这条链就是它的新调用点。
	events := []mssql_profiler.TraceEvent{{
		Timestamp:  time.Date(2026, 9, 23, 10, 30, 0, 0, time.Local),
		EventClass: "xml_deadlock_report",
		Database:   "ERP",
		RawXML:     mssql_profiler.SampleDeadlockReport(),
	}}
	chains := mssqlDeadlockChains("实例丢失", events, workbenchChainLimit)
	if len(chains) != 1 {
		t.Fatalf("示例死锁没折成链：%+v", chains)
	}
	chain := chains[0]
	if chain.Source != home.ChainMSSQL {
		t.Fatalf("来源 = %v，期望 MSSQL", chain.Source)
	}
	if chain.Instance != "ERP" {
		t.Fatalf("实例名应回落报告里的数据库名，实际 %q", chain.Instance)
	}
	if want := "SID 54 · OrderSyncService · APP-01"; chain.Root != want {
		t.Fatalf("持锁方 = %q，期望 %q", chain.Root, want)
	}
	if len(chain.Victims) != 1 || chain.Victims[0] != "SID 89 · ReportWorkerJob · APP-02" {
		t.Fatalf("等锁方 = %q", chain.Victims)
	}
	if chain.WaitText != "死锁 10:30:00" {
		t.Fatalf("死锁链的时间标注 = %q", chain.WaitText)
	}
}

func TestChainBudgetKeepsBothSources(t *testing.T) {
	// 两条来源各有一份额度：合并后统一按等待时长截断的话，死锁链恒为 0 秒，
	// 会在 Oracle 链一多时被整个挤出看板。
	var rows []oracle_profiler.SessionRow
	// 四颗各有孩子的根 = 四条链，超过一份额度。挂在同一颗根上的多个孩子只会
	// 折成一条链，撑不出额度上限。
	for i := 1; i <= 4; i++ {
		rows = append(rows,
			oracle_profiler.SessionRow{InstID: 1, SID: 10 + i, Serial: i, Program: "holder"},
			oracle_profiler.SessionRow{InstID: 1, SID: 100 + i, Serial: 10 + i, Program: "waiter",
				SecondsInWait: float64(i), BlockingSID: 10 + i},
		)
	}
	snap := buildWorkbenchSnapshot(workbenchInputs{
		Oracle:         traceState{running: true, profile: "PROD"},
		OracleSessions: rows,
		MSSQLEvents: []mssql_profiler.TraceEvent{{
			EventClass: "xml_deadlock_report",
			RawXML:     mssql_profiler.SampleDeadlockReport(),
		}},
	}, time.Now())
	var oracle, mssql int
	for _, c := range snap.Chains {
		if c.Source == home.ChainOracle {
			oracle++
			continue
		}
		mssql++
	}
	if oracle != workbenchChainLimit || mssql != 1 {
		t.Fatalf("额度分配 = Oracle %d / MSSQL %d，期望 %d / 1", oracle, mssql, workbenchChainLimit)
	}
	if ordered := home.ChainOrder(snap.Chains); ordered[0].Source != home.ChainOracle {
		t.Fatal("合并后没有按等待时长排：0 秒的死锁跑到了最前")
	}
}

func TestWorkbenchFeedMixesSourcesAndDropsRoutineBatches(t *testing.T) {
	base := time.Date(2026, 9, 23, 10, 0, 0, 0, time.Local)
	in := workbenchInputs{
		MSSQLEvents: []mssql_profiler.TraceEvent{
			{Timestamp: base.Add(3 * time.Minute), EventClass: "sql_batch_completed", DurationMS: 12},
			{Timestamp: base.Add(2 * time.Minute), EventClass: "xml_deadlock_report", Database: "ERP"},
			{Timestamp: base.Add(1 * time.Minute), EventClass: "error_reported", ErrorNo: 2627, Message: "违反 PRIMARY KEY 约束", DurationMS: 40},
		},
		OracleEvents: []oracle_profiler.TraceEvent{
			{Timestamp: base, EventClass: "cursor", SID: 8, Status: "ACTIVE"},
			{Timestamp: base.Add(90 * time.Second), EventClass: "session", SID: 8, BlockingSID: 5, WaitEvent: "enq: TX", Status: "BLOCKED", SQLID: "9abc"},
		},
		Requests: []api_client.RequestRecord{
			{At: base.Add(4 * time.Minute), Method: "GET", URL: "https://api.local/health", StatusCode: 200, Duration: 15 * time.Millisecond},
			{At: base.Add(5 * time.Minute), Method: "POST", URL: "https://api.local/tokens", StatusCode: 500, Duration: 900 * time.Millisecond},
		},
	}
	feed := workbenchFeed(in)
	if len(feed) != 5 {
		t.Fatalf("事件数 = %d，期望 5（普通 batch 与 ACTIVE 会话不入选）：%q", len(feed), textsOf(feed))
	}
	for i := 1; i < len(feed); i++ {
		if feed[i-1].At.Before(feed[i].At) {
			t.Fatalf("第 %d 条比上一条更早：%q", i, textsOf(feed))
		}
	}
	if feed[0].Badge != "API" || feed[0].OK {
		t.Fatalf("最新一条应是失败的 API 请求：%+v", feed[0])
	}
	if feed[0].Detail != "500 · 900 ms" {
		t.Fatalf("API 详情 = %q", feed[0].Detail)
	}
	if feed[1].Badge != "API" || !feed[1].OK || feed[1].Detail != "200 · 15 ms" {
		t.Fatalf("200 的 API 请求没被标成成功：%+v", feed[1])
	}
	if feed[2].Badge != "MSSQL" || feed[2].Text != "捕获死锁" || feed[2].Detail != "ERP" {
		t.Fatalf("死锁条目 = %+v", feed[2])
	}
	if feed[3].Badge != "ORACLE" || feed[3].Text != "SID 8 被 SID 5 挡住 · enq: TX" {
		t.Fatalf("阻塞条目 = %+v", feed[3])
	}
	if feed[4].Detail != "Msg 2627 · 40 ms" {
		t.Fatalf("报错条目详情 = %q", feed[4].Detail)
	}
	// 事件流的额度来自内存上限，不是「一屏画几条」；超出的部分由视图报数。
	if len(home.MergeFeed(feed, 2)) != 2 {
		t.Fatal("MergeFeed 没有截断")
	}
}

func TestWorkbenchSnapshotFeedsChainsAndFeedTogether(t *testing.T) {
	snap := buildWorkbenchSnapshot(workbenchInputs{
		Terminals: []string{"跳板机", "构建机"},
		MSSQL:     traceState{running: true, profile: "核心账务库", captured: 3},
	}, time.Now())
	if snap.Sessions != 2 {
		t.Fatalf("已连接会话 = %d，期望 2", snap.Sessions)
	}
	if snap.MSSQLEvents != 3 || !snap.MSSQLRunning {
		t.Fatalf("跟踪读数没进快照：%+v", snap)
	}
	if len(snap.Chains) != 0 || len(snap.Feed) != 0 {
		t.Fatalf("只给了计数器就给链/事件编出了内容：%+v", snap)
	}
}

func TestWorkbenchTextUtils(t *testing.T) {
	if got := clipRunes("一二三四五六七八九十", 5); got != "一二三四…" {
		t.Fatalf("clipRunes 按字节截了中文：%q", got)
	}
	if got := clipRunes("abc", 10); got != "abc" {
		t.Fatalf("clipRunes 动了短文本：%q", got)
	}
	if got := joinNonEmpty(" · ", "", "  ", "jdbc@APP-01"); got != "jdbc@APP-01" {
		t.Fatalf("joinNonEmpty 留下了空段：%q", got)
	}
	if got := sessionLabel(0, "", "cron@APP-02"); got != "cron@APP-02" {
		t.Fatalf("无 SID 时不该写「SID 0」：%q", got)
	}
	if got := sessionLabel(0, "", ""); got != "未知会话" {
		t.Fatalf("全空时应给占位而不是空串：%q", got)
	}
	if got := orDefault("  ", "回落"); got != "回落" {
		t.Fatalf("orDefault 把空白当有值：%q", got)
	}
}

// TestSyncWorkbenchOnlyRebuildsWhenVisible 守的是限流：config.LoadAppSettings 每次
// 调用都要读盘，逐帧折快照等于把文件 IO 摊进每一帧。
func TestSyncWorkbenchOnlyRebuildsWhenVisible(t *testing.T) {
	shell := NewShell()
	at := time.Now()

	shell.Active = ModuleMSSQL
	shell.benchAt = time.Time{}
	shell.syncWorkbench(at, false)
	if !shell.benchAt.IsZero() {
		t.Fatal("停在别的页签也重算了快照")
	}

	shell.Active = ModuleHome
	shell.benchAt = at
	shell.syncWorkbench(at.Add(time.Second), false)
	if !shell.benchAt.Equal(at) {
		t.Fatalf("没过限流窗口就重算了：benchAt=%v", shell.benchAt)
	}

	later := at.Add(workbenchReloadGap + time.Second)
	shell.syncWorkbench(later, false)
	if got := shell.homeView.SnapshotForTest().TakenAt; !got.Equal(later) {
		t.Fatalf("过了限流窗口却没重算：快照时间 = %v，期望 %v", got, later)
	}

	// 力推（刷新按钮、切页签）要绕开限流窗口，哪怕距上次只过了 1 秒。
	forced := later.Add(time.Second)
	shell.syncWorkbench(forced, true)
	if got := shell.homeView.SnapshotForTest().TakenAt; !got.Equal(forced) {
		t.Fatalf("force 没绕开限流窗口：快照时间 = %v，期望 %v", got, forced)
	}
}

// TestNewShellPublishesSnapshot 验证装配现场：NewShell 自己就把第一份快照交出去，
// 并把刷新与收藏两条回调接上——工作台不许反过来向 Shell 要数据（依赖方向是
// Shell → home，反向会成环）。刻意不断言资产条数：Shell 构时会拉起设置视图，
// 它按自己的存储重建 profile 缓存，测试里塞进去的资产不一定活得过这一程。
func TestNewShellPublishesSnapshot(t *testing.T) {
	shell := NewShell()
	snap := shell.homeView.SnapshotForTest()
	if snap.TakenAt.IsZero() {
		t.Fatal("NewShell 没有交出第一份快照")
	}
	if shell.homeView.OnReload == nil || shell.homeView.OnToggleFavorite == nil {
		t.Fatal("刷新或收藏回调没接线")
	}
	if got := shell.homeView.StatusText(); !strings.HasPrefix(got, "工作台 | ") {
		t.Fatalf("状态栏文案没走工作台口径：%q", got)
	}
}

func textsOf(feed []home.FeedEvent) []string {
	out := make([]string, 0, len(feed))
	for _, ev := range feed {
		out = append(out, ev.Badge+" "+ev.Text+" | "+ev.Detail)
	}
	return out
}
