package sql_query

import (
	"context"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// 本文件是 §6.20 第 2 项后半「查询超时」的闸门族。
//
// 钉住的状态：§6.20.3 量过的那张驱动表里，MSSQL 与 PG 对黑洞端口的预登录拨号 5 秒
// 都不响应 ctx，也就是说「页签永远停在执行中」在真库上是可达的，而界面上没有任何一条
// 路能自己走出来。这一族要证的就是**超时落在自己的等待上**：到点是本工具放人，
// 不是等驱动撒手。
//
// 「还在跑」照 §6.20.3 的做法用黑洞端口造（只 Listen 不 Accept），不连真库、不猜凭据；
// 方言按每条闸门要的形状挑，两边的用途不一样，注释里各自写明。

// newTimeoutHarness 起一页签的模块，资产指向黑洞端口，并把超时档设成 sec。
// 走 newPlanHarness 而不是 newRunningHarness：它按测试名给资产起名（config.SetProfiles
// 是进程级全局，本族留下的后台执行比别族多，撞名就会串到别的闸门身上），
// 且方言由调用方给——超时这一族必须能造出「驱动不认取消」那一档。
func newTimeoutHarness(t *testing.T, profileType config.ProfileType, sec int, sqlText string) (*resultPanelHarness, *QueryPage) {
	t.Helper()
	h, page := newPlanHarness(t, profileType, blackholePort(t), sqlText)
	h.v.SetQueryTimeoutSec(sec)
	// 收尾必关：黑洞上那条执行不会自己结束，看门狗却是挂在时间上的——
	// 不 Shutdown 的话测试结束后它还会往一条没人消费的队列里塞回调。
	t.Cleanup(func() { _ = h.v.Shutdown(context.Background()) })
	return h, page
}

// TestQueryTimeoutTextShape 是文案的纯函数闸门：一句里三样都要在——等了多久、
// 这一页现在的处境、去哪儿改这个数。缺任何一条，用户读到的就只剩「没反应」。
func TestQueryTimeoutTextShape(t *testing.T) {
	for _, tc := range []struct {
		sec  int
		want []string
	}{
		{60, []string{"执行超时", "60 秒", "服务端可能仍在跑", "设置中心", "执行超时」"}},
		{1, []string{"等待 1 秒"}},
		{900, []string{"900 秒"}},
	} {
		got := queryTimeoutText(time.Duration(tc.sec) * time.Second)
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Errorf("超时文案 %q 缺 %q", got, want)
			}
		}
		if strings.Contains(got, "%!") {
			t.Errorf("超时文案里有没填上的格式动词: %q", got)
		}
	}
}

// TestTimedOutTabReleasesWithoutDriverCooperation 是这一族的主闸门。
//
// 方言选 MSSQL 是承重的一部分：go-mssqldb 的预登录拨号不响应 ctx（§6.20.3 实测 5 秒
// 仍在跑），所以这条执行在测试里**根本不会自己回来**。能在 1 秒后把这一页放回可用的
// 只有看门狗自己。换成 MySQL，这条会退化成「驱动认账时取消能用吗」——那是 §6.20.3
// 那一族已经问过的问题。
//
// 负对照（源码上实跑，见 §6.20.7）：摘掉 beginTabRun 里那条 time.AfterFunc，
// 这一页在 8 秒的 settle 窗口里一直停在执行中，当场红。
func TestTimedOutTabReleasesWithoutDriverCooperation(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMSSQL, 1, "SELECT 1;")
	v := h.v

	epochBefore := page.Epoch
	started := time.Now()
	h.clickAt(executePoint(t, h))
	if !page.Running {
		t.Fatalf("点「执行」没让这一页进入执行中，status=%q", v.status)
	}
	if page.Cancel == nil {
		t.Fatal("这一页没登记取消句柄，超时与「停止」就没有共用的那条通路")
	}
	if !h.settle(func() bool { return !page.Running }) {
		t.Fatalf("黑洞端口上这一页到 %v 仍停在执行中：看门狗没把它放回来（status=%q）",
			time.Since(started), v.status)
	}
	waited := time.Since(started)

	// 先问「是谁放的」，再问「放了多久」：顺序反了的话，一条快速失败的回投
	// （DSN 拼错、端口没人监听）也会满足时间下界，把看门狗没生效这件事糊过去。
	if !strings.Contains(v.status, "执行超时") {
		t.Fatalf("放回这一页的不是超时的话，而是 %q（等了 %v）", v.status, waited)
	}
	if waited < 900*time.Millisecond {
		t.Fatalf("只等了 %v 就结束，不像 1 秒档看门狗放的，更像驱动自己回了", waited)
	}
	if !strings.Contains(v.status, "等待 1 秒") || !strings.Contains(v.status, "设置中心") {
		t.Fatalf("超时文案没交代档位或出路: %q", v.status)
	}
	// 放回来要放干净：留着 cancel 就会被下一次「停止」打到这条死执行上。
	if page.Cancel != nil {
		t.Fatal("超时放回后页签仍留着 cancel")
	}
	// 迟到的那份回投靠代际挡掉，所以这里必须已经换过一代。
	if page.Epoch == epochBefore {
		t.Fatal("超时没推进执行代际，那条没结束的执行回来后照样会写这一页")
	}
	// Duration 不写是刻意的：屏幕上还留着上一次的结果，页脚那句「耗时」仍指着它。
	if page.Duration != 0 {
		t.Fatalf("超时写进了耗时 %v，会让页脚那句「耗时」指错对象", page.Duration)
	}
	if len(page.ResultSets) != 0 {
		t.Fatalf("超时不该落结果集，got %d 份", len(page.ResultSets))
	}
	if !strings.Contains(page.Status, "执行超时") {
		t.Fatalf("页内状态 = %q，应与状态栏同一句话", page.Status)
	}

	// 这一页要能再用：守卫不再拦住第二次点击（这才是「放回可用」的可观察形状）。
	second := time.Now()
	h.clickAt(executePoint(t, h))
	if !page.Running {
		t.Fatalf("超时后同页再点「执行」被挡住了（status=%q，等了 %v）", v.status, time.Since(second))
	}
	if strings.Contains(v.status, "还在执行中") {
		t.Fatalf("超时后这一页仍被当成在跑: %q", v.status)
	}
}

// TestTimeoutDoesNotSpeakForAFinishedTab 守「超时不补刀」：执行在档位之前自己回来时，
// 到点的看门狗不许改口。
//
// 方言选 MySQL（黑洞上取消约 10ms 就回，§6.20.3 那张表），因为这里要的正是
// 「回投先落地」这一侧；档位给 1 秒，「停止」在那之前按下。
//
// 负对照要**两条一起摘**才红，这一点是实跑出来的（不是推的）：这条端到端路径上挡着补刀的
// 有两道各自独立的防御——协程收尾的 run.finish() 会 Stop 掉还没到点的看门狗，
// releaseTimedOutRun 开头又按 Running 让路。单独摘掉任何一道，另一道都还挡得住；
// 两条一起摘，跨过档位后状态就被改成超时。摘掉 Running 判据这一道单独由
// TestReleaseSkipsTabThatAlreadyFinished 钉住（那条白盒，红得不靠竞态）。
func TestTimeoutDoesNotSpeakForAFinishedTab(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMySQL, 1, "SELECT 1;")
	v := h.v
	h.clickAt(executePoint(t, h))
	if !page.Running {
		t.Fatal("前置：这一页没跑起来")
	}
	h.clickAt(cancelPoint(t, h))
	if !h.settle(func() bool { return !page.Running && page.Duration > 0 }) {
		t.Fatal("「停止」没停掉这一页（黑洞上的 MySQL 应当约 10ms 回投）")
	}
	if !strings.Contains(v.status, "查询失败") {
		t.Fatalf("取消后的反馈 = %q", v.status)
	}
	finished := v.status

	// 跨过档位：看门狗此刻到点，但它排的队在那份回投之后，就该一句话都不说。
	settleQuiet(h)
	time.Sleep(1200 * time.Millisecond)
	settleQuiet(h)
	if v.status != finished {
		t.Fatalf("已经结束的页签被到点的看门狗改口了: %q -> %q", finished, v.status)
	}
	if strings.Contains(v.status, "执行超时") {
		t.Fatalf("不该出现的超时文案出现了: %q", v.status)
	}
}

// TestReleaseSkipsTabThatAlreadyFinished 白盒钉 releaseTimedOutRun 的那条让路判据：
// 「只有还欠在这一轮执行上的那一页，才由超时来放人」。
//
// 为什么要有这条：真实竞态窗口（看门狗已经挤进队列、回投排在它前面）在跨帧夹具里造不出来——
// 回投早于档位落地时，协程收尾的 run.finish() 先把看门狗 Stop 掉了，于是端到端那条
// （TestTimeoutDoesNotSpeakForAFinishedTab）摘掉 Running 判据也不红。这里不经过计时器，
// 按调用次序直接喂这一句函数，判据就是唯一的变量。
//
// 负对照：删掉 releaseTimedOutRun 开头 `if !page.Running || ...` 里的 `!page.Running ||`，
// 这一条当场红（实跑撞在「代际被推进」那一句：没了 Running 判据，让路那两步就一起跑了）。
func TestReleaseSkipsTabThatAlreadyFinished(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMySQL, config.QueryTimeoutUnlimited, "SELECT 1;")
	v := h.v
	// 档位给「不超时」：beginTabRun 因此不挂计时器，两条回调都由本条闸门按顺序喂。
	run := v.beginTabRun(page, "查询执行中...")
	defer run.finish()

	// 正对照：这一页还欠着这一轮执行，到点的 release 就该说话。
	// 没有这一句，下面的「什么都没变」可能只是因为函数压根没干活。
	v.releaseTimedOutRun(run)
	if !strings.Contains(page.Status, "执行超时") {
		t.Fatalf("还欠着执行的那一页没被超时放回，页内状态=%q", page.Status)
	}

	// 再开一轮，并按真实次序重放「回投先到、看门狗后到」：回投把 Running 清掉、
	// 但**不**推进代际（代际只有关页签和超时自己会动），所以这里挡下补刀的只有 Running 判据。
	next := v.beginTabRun(page, "查询执行中...")
	defer next.finish()
	page.Running = false
	page.Cancel = nil
	page.Duration = 5 * time.Millisecond
	v.setStatus("查询完成：1 行")
	page.Status = v.status
	epoch, status, duration := page.Epoch, page.Status, page.Duration

	v.releaseTimedOutRun(next)
	if page.Epoch != epoch {
		t.Fatalf("已结束的一页被推进了代际: %d -> %d", epoch, page.Epoch)
	}
	if page.Status != status || v.status != status {
		t.Fatalf("已结束的一页被到点的看门狗改口: %q -> 页内 %q / 状态栏 %q", status, page.Status, v.status)
	}
	if page.Duration != duration {
		t.Fatalf("超时把已完成那轮的耗时 %v 改成了 %v", duration, page.Duration)
	}
}

// TestReleaseSkipsTabOfSupersededRun 白盒钉 releaseTimedOutRun 的**另一半**判据（代际）：
// 上一轮执行的看门狗不许对"已经换了一代"的这一页说话。
//
// 为什么上一条钉不到它：上一条重放的是"回投先到"，而回投**不**推进代际（代际只有关页签、
// 超时自己与新一轮 beginTabRun 会动），所以那一条里两道判据只有 Running 那道是变量。
// 这一条把代际那道单独拎出来：先跑一轮、再开一轮（新一轮把代际推进过），旧的 run 交给
// release 时必须一字不动。真实路径上"换代"就是 §6.20.3 的 closePage/重跑——
// 那只没到点的旧计时器若还活着（Stop 被摘掉），撞上的正是这里。
//
// 负对照：删掉开头 `if !page.Running || run.epoch != page.Epoch {` 里的 `run.epoch != page.Epoch ||`，
// 这一条当场红在"正在跑的这一轮被放回可用"。
func TestReleaseSkipsTabOfSupersededRun(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMySQL, config.QueryTimeoutUnlimited, "SELECT 1;")
	v := h.v
	stale := v.beginTabRun(page, "查询执行中...")
	defer stale.finish()
	// 新一轮：等价于"上一轮已被代际作废"，且这一轮仍然欠着一次执行（Running 为真）。
	next := v.beginTabRun(page, "查询执行中...")
	defer next.finish()
	if next.epoch == stale.epoch {
		t.Fatal("前置不成立：两轮领到同一个代际，代际判据没被当成变量")
	}
	epoch, status := page.Epoch, page.Status

	v.releaseTimedOutRun(stale)
	if page.Epoch != epoch {
		t.Fatalf("上一轮看门狗推进了新一代的代际: %d -> %d", epoch, page.Epoch)
	}
	if !page.Running {
		t.Fatalf("上一轮看门狗把正在跑的这一轮放回了可用: 页内状态=%q", page.Status)
	}
	if page.Status != status {
		t.Fatalf("上一轮看门狗改写了新一代的页内状态: %q -> %q", status, page.Status)
	}
	if strings.Contains(v.status, "执行超时") {
		t.Fatalf("上一轮看门狗替新一代说了话: %q", v.status)
	}
}

// TestOldWatchdogCannotReleaseANewerRun 端到端钉"谁创建谁撤销"那一步（run.finish 里的
// watchdog.Stop()）：第一轮结束得比档位早，它的计时器必须在收尾时停掉，否则它会去放掉
// 第二轮——第二轮用的是另一份 deadline，屏幕上表现为"才点下去一秒多就说超时"。
//
// 两道防御在这里是一对冗余：`Stop()` 让那只计时器根本不响，代际判据让它响了也不说话。
// **单摘任何一道本条都绿**（实跑：M4 只摘 Stop → 绿；M6 只摘代际判据 → 绿，因为这一轮
// 的 Running 为真、旧 run 的代际又不匹配），两条一起摘才红。所以这条闸门钉的是
// "Stop 与代际判据不许同时不在"，而代际判据单独由上一条白盒钉住。
//
// 负对照：同时把 `r.watchdog.Stop()` 换成 `_ = r.watchdog`、把 release 的代际判据删掉，
// 这一条红在"1.5 秒后这一页已不在执行中"。
func TestOldWatchdogCannotReleaseANewerRun(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMySQL, 1, "SELECT 1;")
	v := h.v
	h.clickAt(executePoint(t, h))
	h.clickAt(cancelPoint(t, h))
	if !h.settle(func() bool { return !page.Running && page.Duration > 0 }) {
		t.Fatal("前置：第一轮没被「停止」放回来")
	}
	// 档位改深再点第二轮：beginTabRun 取的是启动那一刻的快照，所以第二轮该等 60 秒。
	v.SetQueryTimeoutSec(60)
	h.clickAt(executePoint(t, h))
	if !page.Running {
		t.Fatalf("前置：第二轮没跑起来（status=%q）", v.status)
	}
	settleQuiet(h)
	time.Sleep(1500 * time.Millisecond)
	settleQuiet(h)
	if !page.Running {
		t.Fatalf("上一轮那只 1 秒看门狗放掉了正在跑的第二轮（status=%q）", v.status)
	}
	if strings.Contains(v.status, "执行超时") {
		t.Fatalf("第二轮才开始 1.5 秒就被判超时: %q", v.status)
	}
}

// TestLateResultAfterTimeoutStaysSilent 守另一半：看门狗先说话，之后那条迟到的回投
// 一个字都不许写。这一页的状态由代际挡下，而**同一条回投路径**在另一页上必须照常
// 落话——否则「没写」可能只是回投根本没发生。
//
// 方言选 MySQL：超时那一刻看门狗调 cancel（约 10ms 后驱动回），迟到的回投就真的会来，
// 这才测得到「来了但被丢掉」。MSSQL 那条永远不来，测了是空断言。
//
// 负对照：删掉 releaseTimedOutRun 里那句 `page.Epoch++`，页 0 的话会被迟到的
// 「查询失败: context canceled」顶掉。
func TestLateResultAfterTimeoutStaysSilent(t *testing.T) {
	h, first := newTimeoutHarness(t, config.ProfileMySQL, 1, "SELECT 1;")
	v := h.v
	v.addPage()
	h.frame()
	// 取新页要经 currentPage，不能按 v.pages 的下标：newPage 把新页签插到**队首**
	// （view.go:2522），末位是刚被超时放回的那一页，两条闸门会读写同一个结构体。
	second := v.currentPage()
	if second == first {
		t.Fatal("夹具交出的是同一个页签，「另一页上的正对照」这条断言不成立")
	}
	second.Connection = first.Connection
	second.Database = first.Database
	second.Editor.SetText("SELECT 2;")
	h.frame()

	v.switchPage(first.ID)
	h.frame()
	h.clickAt(executePoint(t, h))
	if !h.settle(func() bool { return !first.Running }) {
		t.Fatal("页 0 没被看门狗放回来")
	}
	lateStatus := first.Status
	lateEpoch := first.Epoch
	if !strings.Contains(lateStatus, "执行超时") {
		t.Fatalf("页 0 该被超时放回，got %q", lateStatus)
	}

	// 正对照：同一条回投路径、同样被取消，页 1 由「停止」掐掉就必须落话。
	v.switchPage(second.ID)
	h.frame()
	h.clickAt(executePoint(t, h))
	h.clickAt(cancelPoint(t, h))
	if !h.settle(func() bool { return !second.Running && second.Duration > 0 }) {
		t.Fatal("正对照不亮：取消的回投没写页 1，那下面那条「页 0 没被改写」就是空断言")
	}
	if !strings.Contains(second.Status, "查询失败") {
		t.Fatalf("正对照的页 1 状态 = %q，应含取消原因", second.Status)
	}

	// 负对照：页 0 那份迟到的回投此刻早已到账（正对照那一轮就给了它时间），却一个字没写。
	settleQuiet(h)
	if first.Status != lateStatus {
		t.Fatalf("页 0 被迟到的回投改写: %q -> %q", lateStatus, first.Status)
	}
	if first.Epoch != lateEpoch {
		t.Fatalf("页 0 的代际被迟到的回推动: %d -> %d", lateEpoch, first.Epoch)
	}
	if first.Duration != 0 {
		t.Fatalf("页 0 留下了迟到的耗时 %v", first.Duration)
	}
	if v.status == lateStatus {
		t.Fatal("正对照没生效：状态栏还停在页 0 那句话")
	}
}

// TestNoQueryTimeoutKeepsWaiting 钉「不超时」那一档是真的不挂看门狗：
// 同样的黑洞、同样的等待时长，只是档位给 0，这一页就该一直等在执行中。
//
// 这一条同时是上一条的时间对照——两条共用夹具与端口，只差档位。
// 负对照：把 beginTabRun 的判断从 `sec > 0` 改成 `sec >= 0`，这条红。
func TestNoQueryTimeoutKeepsWaiting(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMSSQL, config.QueryTimeoutUnlimited, "SELECT 1;")
	v := h.v
	h.clickAt(executePoint(t, h))
	if !page.Running {
		t.Fatalf("点「执行」没跑起来: %q", v.status)
	}
	// 等过主闸门用来放人的那一档（1 秒）再多一些：0 档不该有任何东西在中间说话。
	settleQuiet(h)
	time.Sleep(1200 * time.Millisecond)
	settleQuiet(h)
	if !page.Running {
		t.Fatalf("选了「不超时」却被放回来: status=%q", v.status)
	}
	if page.Status != "查询执行中..." {
		t.Fatalf("页内状态 = %q, want 查询执行中...", page.Status)
	}
	if strings.Contains(v.status, "超时") {
		t.Fatalf("不超时档位说出了超时: %q", v.status)
	}
}

// TestPlanTabAlsoTimesOut 钉第二条路径共用同一份簿记：「执行计划」那颗按钮走的
// 是另一个入口（runPlan），只看 runQuery 的话，这一条就还是那句「点了计划、页签永远转圈」。
//
// 方言仍是 MSSQL（取计划的那条连接同样不认取消），档位 1 秒。
// 负对照：runPlan 改回自己 context.WithCancel、不调 beginTabRun，这条红。
func TestPlanTabAlsoTimesOut(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMSSQL, 1, "SELECT 1;")
	v := h.v
	started := time.Now()
	h.clickAt(planPoint(t, h))
	if !page.Running {
		t.Fatalf("点「执行计划」没跑起来: %q", v.status)
	}
	if page.Status != "执行计划中..." {
		t.Errorf("页内状态 = %q, want 执行计划中...", page.Status)
	}
	if !h.settle(func() bool { return !page.Running }) {
		t.Fatalf("取计划这一页到 %v 仍停在执行中：这条路径没挂上看门狗", time.Since(started))
	}
	if !strings.Contains(v.status, "执行超时") {
		t.Fatalf("放回来的不是超时那句话: %q", v.status)
	}
	if page.Cancel != nil {
		t.Fatal("取计划超时后页签仍留着 cancel")
	}
}

// TestTimeoutSettingOnlyAffectsNextRun 钉快照口径：改档位不影响已经在跑的那一次。
// 与熔断行数同一条纪律（SetQueryRowLimit 那句注释写的就是这个），而它的形状是
// 「点下去之后 1 秒改档位」——如果执行读的是活字段，这一页会按新档位更早放回，
// 那条低界就守不住。
func TestTimeoutSettingOnlyAffectsNextRun(t *testing.T) {
	h, page := newTimeoutHarness(t, config.ProfileMSSQL, 3, "SELECT 1;")
	v := h.v
	h.clickAt(executePoint(t, h))
	if !page.Running {
		t.Fatal("前置：这一页没跑起来")
	}
	started := time.Now()
	// 执行已经在黑洞上挂着，这里把档位降到 1 秒。
	v.SetQueryTimeoutSec(1)
	settleQuiet(h)
	time.Sleep(300 * time.Millisecond)
	if !page.Running {
		t.Fatalf("档位改到了正在跑的那一次（等了 %v 就放回，应按启动时的 3 秒档）", time.Since(started))
	}
	// 收尾交给 t.Cleanup 里的 Shutdown：这条执行还会挂很久，不用等它。
}

// TestNewViewTakesTimeoutFromPreferences 钉启动那一次读盘：新建模块时档位从偏好来，
// 三种取值各有归宿——没设置过→默认档，显式 0→不超时，手改成的负数→回落到默认档。
//
// 这一条不看点击，只看 v.queryTimeoutSec 起手是什么：view.go:407 那一行没接上的话
// 下面第一段就红。而它恰好是「用户从没打开过设置中心」这条主路径的唯一证据——
// 设置侧那两格回调只在注册与改档时才下发。
//
// 负对照：删掉 view.go:407，起手读数停在 0（等价于「不超时」，保险静默失效）。
func TestNewViewTakesTimeoutFromPreferences(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)

	if got := NewView().queryTimeoutSec; got != config.DefaultQueryTimeoutSec {
		t.Fatalf("无偏好文件时起手档位=%d，期望默认 %d", got, config.DefaultQueryTimeoutSec)
	}
	if err := config.SaveAppSettings(config.AppSettings{QueryTimeoutSec: config.IntPtr(config.QueryTimeoutUnlimited)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	if got := NewView().queryTimeoutSec; got != config.QueryTimeoutUnlimited {
		t.Fatalf("显式「不超时」没读进来，起手档位=%d", got)
	}
	if err := config.SaveAppSettings(config.AppSettings{QueryTimeoutSec: config.IntPtr(-5)}); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	if got := NewView().queryTimeoutSec; got != config.DefaultQueryTimeoutSec {
		t.Fatalf("手改的负数应回落到默认档，起手档位=%d", got)
	}
}
