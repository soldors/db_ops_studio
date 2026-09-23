package layout

import (
	"fmt"
	"strings"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/modules/api_client"
	"db_ops_studio/internal/modules/home"
	"db_ops_studio/internal/modules/mssql_profiler"
	"db_ops_studio/internal/modules/oracle_profiler"
)

const (
	// workbenchReloadGap 是重算快照的最短间隔。config.LoadAppSettings 每次调用都
	// 要读一遍磁盘，逐帧折快照等于把文件 IO 摊进每一帧。
	workbenchReloadGap = 2 * time.Second
	// workbenchChainLimit 是一个来源一次最多列几条阻塞关系。两条来源各留这份额度，
	// 而不是合并后再截：死锁链没有等待秒数、排序恒在末位，统一截断会让 Oracle
	// 链一多就把 MSSQL 死锁整个挤出看板。
	workbenchChainLimit = 3
	// workbenchEventScan 是事件流往下翻多少个最近事件。翻窗口尾部而不是全表：
	// 跟踪窗口上限是一万条。
	workbenchEventScan = 40
)

// syncWorkbench 把各模块的只读状态折成一份 home.Snapshot 交给工作台。
// force 用于首次装配和「刷新」按钮；其余时候只在首页可见、且过了限流窗口才动手。
func (s *Shell) syncWorkbench(at time.Time, force bool) {
	if s.homeView == nil {
		return
	}
	if !force {
		if s.Active != ModuleHome {
			return
		}
		if !s.benchAt.IsZero() && at.Sub(s.benchAt) < workbenchReloadGap {
			return
		}
	}
	s.benchAt = at
	s.homeView.SetSnapshot(s.buildWorkbench(at))
}

// toggleAssetFavorite 落实 config.AppSettings.Favorites 那句注释写了很久却没人消费的
// 「工作台置顶展示」。写盘失败时不动快照：星号留在原样就是「没存上」的可见证据，
// 比先亮起来再下一帧自己灭掉诚实。
func (s *Shell) toggleAssetFavorite(id string) {
	if id == "" {
		return
	}
	prefs := config.LoadAppSettings()
	if err := config.SaveAppSettings(prefs.ToggleFavorite(id)); err != nil {
		diagnostics.Runtimef("workbench.favorite_save_error id=%q error=%q", id, err.Error())
		return
	}
	s.syncWorkbench(time.Now(), true)
	if s.invalidate != nil {
		s.invalidate()
	}
}

// traceState 是一个跟踪模块的三个只读数：跑没跑、绑的哪台、本次会话捕到多少。
type traceState struct {
	running  bool
	profile  string
	captured int64
}

// workbenchInputs 是折一次快照要读的全部原料。之所以摊成一个具名结构而不是
// 一串位置参数：这样闸门能直接构造输入，不必为了造一个 Shell 先把五个模块拉起来。
type workbenchInputs struct {
	Profiles       []config.ConnectionProfile
	Prefs          config.AppSettings
	Terminals      []string
	MSSQL          traceState
	Oracle         traceState
	MSSQLEvents    []mssql_profiler.TraceEvent
	OracleEvents   []oracle_profiler.TraceEvent
	OracleSessions []oracle_profiler.SessionRow
	Requests       []api_client.RequestRecord
}

func (s *Shell) buildWorkbench(at time.Time) home.Snapshot {
	return buildWorkbenchSnapshot(workbenchInputs{
		Profiles:       config.LoadProfiles(),
		Prefs:          config.LoadAppSettings(),
		Terminals:      s.sshWorkspace.ConnectedTargets(),
		MSSQL:          traceState{s.mssqlView.Running(), s.mssqlView.ProfileName(), s.mssqlView.CapturedCount()},
		Oracle:         traceState{s.oracleView.Running(), s.oracleView.ProfileName(), s.oracleView.CapturedCount()},
		MSSQLEvents:    s.mssqlView.RecentEvents(workbenchEventScan),
		OracleEvents:   s.oracleView.RecentEvents(workbenchEventScan),
		OracleSessions: s.oracleView.SessionSnapshot(),
		Requests:       s.apiView.RecentRequests(workbenchEventScan),
	}, at)
}

// buildWorkbenchSnapshot 是纯函数：给定原料，产出与工作台上屏的内容一一对应。
// 它只画真拿得到的数；没有数据源的地方一律留空，由 home 那一层显式落到「未采集」。
func buildWorkbenchSnapshot(in workbenchInputs, at time.Time) home.Snapshot {
	snap := home.Snapshot{
		Assets:        assetCards(in),
		Sessions:      len(in.Terminals),
		MSSQLRunning:  in.MSSQL.running,
		OracleRunning: in.Oracle.running,
		MSSQLEvents:   in.MSSQL.captured,
		OracleEvents:  in.Oracle.captured,
		TakenAt:       at,
	}
	snap.Chains = append(
		oracleChains(in.Oracle.profile, in.OracleSessions, workbenchChainLimit),
		mssqlDeadlockChains(in.MSSQL.profile, in.MSSQLEvents, workbenchChainLimit)...,
	)
	snap.Feed = workbenchFeed(in)
	return snap
}

// assetCards 把连接资产落成工作台卡片。「监控中」只有一个含义：这一屏此刻有人
// 在用这条资产——终端连着它，或者跟踪正绑着它。程序不主动探活，所以没有「离线」，
// 也没有原型上那两条 CPU / 内存水位（本期没有任何实例指标采集器）。
func assetCards(in workbenchInputs) []home.AssetCard {
	cards := make([]home.AssetCard, 0, len(in.Profiles))
	for _, p := range in.Profiles {
		status := ""
		switch {
		case in.MSSQL.running && p.Type == config.ProfileMSSQL && p.Name == in.MSSQL.profile:
			status = "SQL 跟踪运行中"
		case in.Oracle.running && p.Type == config.ProfileOracle && p.Name == in.Oracle.profile:
			status = "TNS 跟踪运行中"
		case p.Type == config.ProfileSSH && containsName(in.Terminals, p.Name):
			status = "终端会话在线"
		}
		cards = append(cards, home.CardFromProfile(p, in.Prefs.IsFavorite(p.ID), status != "", status))
	}
	return cards
}

func containsName(names []string, want string) bool {
	if want == "" {
		return false
	}
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}

// oracleChains 把最近一次轮询快照折成「谁挡住谁」。链只取阻塞源和它直接挂住的会话：
// 更深的级联在数据里就是下一颗根，画成两行比画成一棵树读得快。
func oracleChains(instance string, rows []oracle_profiler.SessionRow, limit int) []home.Chain {
	var chains []home.Chain
	for _, root := range oracle_profiler.BuildBlockerTree(rows) {
		// 没有孩子的根只是「没被谁挡住」的普通会话，不是阻塞源。
		if len(root.Children) == 0 {
			continue
		}
		var wait float64
		victims := make([]string, 0, len(root.Children))
		for _, kid := range root.Children {
			if kid.Session.SecondsInWait > wait {
				wait = kid.Session.SecondsInWait
			}
			victims = append(victims, fmt.Sprintf("SID %d 等待 %s · %.0f s",
				kid.Session.SID, orDefault(kid.Session.WaitEvent, "未知等待"), kid.Session.SecondsInWait))
		}
		chains = append(chains, home.Chain{
			Source:   home.ChainOracle,
			Instance: instance,
			Root:     sessionLabel(root.Session.SID, root.Session.Username, root.Session.Program),
			Wait:     wait,
			WaitText: fmt.Sprintf("最长挂起 %.0f s", wait),
			Victims:  victims,
		})
	}
	return topChains(chains, limit)
}

// mssqlDeadlockChains 把最近捕到的 xml_deadlock_report 解成链。解析器
// ParseDeadlockReport 早就写完了却一直没有调用方，这里就是那个调用点。
func mssqlDeadlockChains(instance string, events []mssql_profiler.TraceEvent, limit int) []home.Chain {
	var chains []home.Chain
	for _, ev := range events {
		if ev.EventClass != "xml_deadlock_report" {
			continue
		}
		graph, err := mssql_profiler.ParseDeadlockReport(ev.RawXML)
		if err != nil || graph == nil {
			continue
		}
		if chain, ok := deadlockChain(instance, ev, graph); ok {
			chains = append(chains, chain)
		}
	}
	return topChains(chains, limit)
}

// deadlockChain 从死锁图里取一条「持锁者 → 等锁者」。有边就按边说话；报告里没给
// resource-list 时退回到 victim-list：被终止的那个是等锁方，活下来的算阻塞源。
func deadlockChain(instance string, ev mssql_profiler.TraceEvent, graph *mssql_profiler.DeadlockGraph) (home.Chain, bool) {
	byID := make(map[string]mssql_profiler.DeadlockNode, len(graph.Nodes))
	for _, node := range graph.Nodes {
		byID[node.ID] = node
	}
	label := func(id string) string {
		node := byID[id]
		return sessionLabel(nodeProcessSID(node), node.LoginName, node.HostName)
	}
	blockers := make(map[string][]string, len(graph.Edges))
	for _, edge := range graph.Edges {
		if _, ok := byID[edge.From]; !ok {
			continue
		}
		blockers[edge.From] = append(blockers[edge.From], edge.To)
	}
	victims := make([]string, 0, len(graph.Nodes))
	roots := make([]string, 0, 2)
	for id, waiters := range blockers {
		kept := make([]string, 0, len(waiters))
		for _, waiter := range waiters {
			if _, ok := byID[waiter]; ok && waiter != id {
				kept = append(kept, label(waiter))
			}
		}
		if len(kept) == 0 {
			continue
		}
		roots = append(roots, label(id))
		victims = append(victims, kept...)
	}
	if len(roots) == 0 {
		var survivors []string
		victims = victims[:0]
		for _, node := range graph.Nodes {
			if node.IsVictim {
				victims = append(victims, label(node.ID))
				continue
			}
			survivors = append(survivors, label(node.ID))
		}
		if len(survivors) == 0 || len(victims) == 0 {
			return home.Chain{}, false
		}
		roots = append(roots, strings.Join(survivors, "、"))
	}
	name := instance
	if ev.Database != "" {
		name = ev.Database
	}
	return home.Chain{
		Source:   home.ChainMSSQL,
		Instance: name,
		Root:     strings.Join(roots, "、"),
		WaitText: "死锁 " + ev.Timestamp.Format("15:04:05"),
		Victims:  victims,
	}, true
}

func nodeProcessSID(node mssql_profiler.DeadlockNode) int {
	spid := 0
	for _, r := range node.ProcessID {
		if r < '0' || r > '9' {
			return spid
		}
		spid = spid*10 + int(r-'0')
	}
	return spid
}

// workbenchFeed 汇三路本次会话事件：跟踪里的阻塞与死锁、报错、以及 API 请求。
// 刻意不把每条 batch_completed 都倒进来——那会把这六行刷成日志滚屏。
func workbenchFeed(in workbenchInputs) []home.FeedEvent {
	var events []home.FeedEvent
	for _, ev := range in.MSSQLEvents {
		switch {
		case ev.EventClass == "xml_deadlock_report":
			events = append(events, home.FeedEvent{
				At: ev.Timestamp, Badge: "MSSQL", Text: "捕获死锁",
				Detail: orDefault(ev.Database, ev.App), OK: false,
			})
		case ev.EventClass == "error_reported" || ev.ErrorNo != 0:
			events = append(events, home.FeedEvent{
				At: ev.Timestamp, Badge: "MSSQL",
				Text:   clipRunes(orDefault(ev.Message, ev.Statement), 80),
				Detail: fmt.Sprintf("Msg %d · %.0f ms", ev.ErrorNo, ev.DurationMS), OK: false,
			})
		}
	}
	for _, ev := range in.OracleEvents {
		if ev.Status != "BLOCKED" {
			continue
		}
		events = append(events, home.FeedEvent{
			At: ev.Timestamp, Badge: "ORACLE",
			Text:   fmt.Sprintf("SID %d 被 SID %d 挡住 · %s", ev.SID, ev.BlockingSID, orDefault(ev.WaitEvent, "未知等待")),
			Detail: clipRunes(orDefault(ev.SQLID, ev.Program), 24), OK: false,
		})
	}
	for _, req := range in.Requests {
		events = append(events, home.FeedEvent{
			At: req.At, Badge: "API",
			Text:   clipRunes(req.Method+" "+req.URL, 80),
			Detail: fmt.Sprintf("%d · %d ms", req.StatusCode, req.Duration.Milliseconds()),
			OK:     req.StatusCode > 0 && req.StatusCode < 400,
		})
	}
	return home.MergeFeed(events, home.FeedLimit)
}

// topChains 先按等待时长排序再截断：留下面的是挡得最久的那几条，而不是
// 采集器恰好先扫到的那几条。
func topChains(chains []home.Chain, limit int) []home.Chain {
	ordered := home.ChainOrder(chains)
	if limit > 0 && len(ordered) > limit {
		return ordered[:limit]
	}
	return ordered
}

func sessionLabel(sid int, user, program string) string {
	who := joinNonEmpty(" · ", user, program)
	if who == "" {
		who = "未知会话"
	}
	if sid <= 0 {
		return who
	}
	return fmt.Sprintf("SID %d · %s", sid, who)
}

func joinNonEmpty(sep string, parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}

func orDefault(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

// clipRunes 按 rune 截断并补省略号。不是为了「让 Gio 会截」——vendored
// widget/label.go 的 MaxLines=1 本来就带默认 Truncator「…」——而是为了**决定留哪一头**：
// 整条 SQL 或者长 URL 混在六行事件里时，Gio 的省略号留尾、把方法名和主机一起抹掉，
// 而这六行要读的正是开头那一截。
func clipRunes(text string, max int) string {
	runes := []rune(text)
	if max <= 0 || len(runes) <= max {
		return text
	}
	return string(runes[:max-1]) + "…"
}
