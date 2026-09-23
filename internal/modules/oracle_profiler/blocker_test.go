package oracle_profiler

import (
	"math/rand"
	"testing"
)

// 阻塞链以前没有任何调用方，所以下面这些性质一次都没被执行过。工作台把它接上之后，
// 每一条都是这一屏会不会说谎的关键。

func session(sid, serial, blocker, inst, blockerInst int, wait float64) SessionRow {
	return SessionRow{
		InstID: inst, SID: sid, Serial: serial, BlockingSID: blocker, BlockingInstance: blockerInst,
		SecondsInWait: wait, Username: "APP", Program: "jdbc@node01", WaitEvent: "enq: TX - row lock contention",
	}
}

// TestBuildBlockerTreeLinksBySIDNotSerial 盯的是这函数最容易踩空的一处：
// GV$SESSION 的 BLOCKING_SESSION 只有 SID、没有 Serial，若按带 Serial 的键去找父节点，
// 永远找不到，整棵树会安静地退化成一堆没有孩子的根——界面就变成「永远没有阻塞」。
func TestBuildBlockerTreeLinksBySIDNotSerial(t *testing.T) {
	rows := []SessionRow{
		session(5, 9, 0, 1, 0, 0),  // 阻塞源：自己没在等人
		session(7, 3, 5, 1, 0, 42), // 被 5 挡住，Serial 与阻塞者的键无关
	}
	roots := BuildBlockerTree(rows)
	if len(roots) != 1 {
		t.Fatalf("根节点数 = %d，期望 1（只有阻塞源当根）", len(roots))
	}
	root := roots[0]
	if root.Session.SID != 5 {
		t.Fatalf("根是 SID %d，期望 SID 5", root.Session.SID)
	}
	if len(root.Children) != 1 || root.Children[0].Session.SID != 7 {
		t.Fatalf("孩子列表 = %d 条，期望挂着 SID 7", len(root.Children))
	}
}

func TestBuildBlockerTreeIgnoresRowsWithoutSID(t *testing.T) {
	// SQL 缓存视图的行没有 SID，它们不是会话，进不了阻塞关系。
	synthetic := SessionRow{InstID: 1, SQLID: "89fca801nmm3z", SyntheticKey: "sql:89fca801nmm3z"}
	roots := BuildBlockerTree([]SessionRow{synthetic, session(7, 3, 0, 1, 0, 1)})
	for _, root := range roots {
		if root.Session.SID <= 0 {
			t.Fatalf("无 SID 的合成行进了树：%+v", root.Session)
		}
	}
	if len(roots) != 1 {
		t.Fatalf("根节点数 = %d，期望 1", len(roots))
	}
}

func TestBuildBlockerTreeTreatsUnknownBlockerAsChainHead(t *testing.T) {
	// 阻塞者不在这次快照里（跨实例、或那一帧没扫到）：等待方只能当链头，
	// 不能凭空造一个节点出来——造出来的就是界面上一个点不动的幽灵会话。
	rows := []SessionRow{session(7, 3, 5, 1, 0, 10)}
	roots := BuildBlockerTree(rows)
	if len(roots) != 1 || len(roots[0].Children) != 0 {
		t.Fatalf("未知阻塞者被当成了链上的一环：%d 根", len(roots))
	}
}

// TestBuildBlockerTreeSurvivesMutualBlock 是真死锁的形状：两个会话互相指。
// 不切断环的话，先序遍历就没有回头路（这里靠 recursion 的深度撑爆测试超时来暴露）。
func TestBuildBlockerTreeSurvivesMutualBlock(t *testing.T) {
	rows := []SessionRow{
		session(50, 1, 60, 1, 0, 3),
		session(60, 1, 50, 1, 0, 5),
	}
	roots := BuildBlockerTree(rows)
	if len(roots) != 1 {
		t.Fatalf("互指的两个会话产生了 %d 条根，期望恰好断开一条边", len(roots))
	}
	root := roots[0]
	if len(root.Children) != 1 {
		t.Fatalf("环没被折成一条链：根 SID %d 挂了 %d 个孩子", root.Session.SID, len(root.Children))
	}
	child := root.Children[0]
	if child.Session.SID == root.Session.SID || len(child.Children) != 0 {
		t.Fatalf("环还在：SID %d → SID %d → %d 个孩子", root.Session.SID, child.Session.SID, len(child.Children))
	}
}

func TestBuildBlockerTreeIsStableAcrossInputOrder(t *testing.T) {
	base := []SessionRow{
		session(5, 9, 0, 1, 0, 0),
		session(7, 3, 5, 1, 0, 42),
		session(8, 3, 5, 1, 0, 90),
		session(9, 3, 5, 1, 0, 7),
	}
	// 期望顺序：等待久的排前面，因为看板要先读「谁被挂得最久」。
	wantIDs := []int{8, 7, 9}

	shuffled := append([]SessionRow(nil), base...)
	rng := rand.New(rand.NewSource(7))
	for round := 0; round < 8; round++ {
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		roots := BuildBlockerTree(shuffled)
		if len(roots) != 1 || roots[0].Session.SID != 5 {
			t.Fatalf("第 %d 轮乱序后根变了：%d 条根", round, len(roots))
		}
		if len(roots[0].Children) != len(wantIDs) {
			t.Fatalf("第 %d 轮孩子数 = %d，期望 %d", round, len(roots[0].Children), len(wantIDs))
		}
		for i, want := range wantIDs {
			if got := roots[0].Children[i].Session.SID; got != want {
				t.Fatalf("第 %d 轮第 %d 个孩子 = SID %d，期望 %d（输入顺序不该影响输出）", round, i, got, want)
			}
		}
	}
}

// TestSessionSnapshotSorted 保证交给工作台的行序是固定的：map 的遍历顺序每帧都不同，
// 不排序的话同一个 SID 被回收复用时「留哪一行」会帧帧变。
func TestSessionSnapshotSorted(t *testing.T) {
	v := &View{previous: map[SessionKey]SessionRow{}}
	for _, sid := range []int{30, 10, 20} {
		row := session(sid, 1, 0, 1, 0, 0)
		v.previous[row.Key()] = row
	}
	got := v.SessionSnapshot()
	if len(got) != 3 {
		t.Fatalf("快照行数 = %d，期望 3", len(got))
	}
	for i, want := range []int{10, 20, 30} {
		if got[i].SID != want {
			t.Fatalf("第 %d 行 SID = %d，期望 %d", i, got[i].SID, want)
		}
	}
	if (&View{}).SessionSnapshot() != nil {
		t.Fatal("没轮询过时 SessionSnapshot 应给 nil，好让链看板落到「未采集」")
	}
}
