package oracle_profiler

import "sort"

// BlockerNode 是锁阻塞树节点。
type BlockerNode struct {
	Session  SessionRow
	Children []*BlockerNode
}

// blockerID 是阻塞链语境下的会话身份：实例 + SID。
// 这里刻意不用 SessionRow.Key()——那个键带 Serial，而 GV$SESSION 的
// BLOCKING_SESSION 只给 SID、不给 Serial。按 Key() 找父节点永远找不到，
// 整棵树就退化成一堆没有孩子的根；这函数此前没有调用方，所以没人撞上。
type blockerID struct {
	inst int
	sid  int
}

// BuildBlockerTree 根据 BLOCKING_SESSION 推导锁阻塞链，返回森林的根节点。
// 输入要同时包含正在等待的会话和挡住它们的会话，否则链条会在中间断开。
// 没有 SID 的合成行（SQL 缓存视图）不是会话，跳过。
// 根与每个根的孩子都是稳定序：界面因此不会在两帧之间看到同一份快照换一种排法。
func BuildBlockerTree(sessions []SessionRow) []*BlockerNode {
	nodes := make(map[blockerID]*BlockerNode, len(sessions))
	for _, s := range sessions {
		sess := s
		if sess.SID <= 0 {
			continue
		}
		id := blockerID{inst: sess.InstID, sid: sess.SID}
		if _, ok := nodes[id]; !ok {
			nodes[id] = &BlockerNode{Session: sess}
		}
	}
	ids := make([]blockerID, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if ids[i].inst != ids[j].inst {
			return ids[i].inst < ids[j].inst
		}
		return ids[i].sid < ids[j].sid
	})

	parents := make(map[blockerID]blockerID, len(nodes))
	for _, id := range ids {
		node := nodes[id]
		blocker := node.Session.BlockingSID
		if blocker <= 0 {
			continue
		}
		inst := node.Session.BlockingInstance
		if inst == 0 {
			inst = node.Session.InstID
		}
		up := blockerID{inst: inst, sid: blocker}
		// 阻塞者不在本次快照里时只能把这条等待当作链头，不能凭空造一个节点。
		if _, known := nodes[up]; up == id || !known {
			continue
		}
		if createsCycle(up, id, parents, len(nodes)) {
			continue
		}
		parents[id] = up
	}

	kids := make(map[blockerID][]*BlockerNode, len(parents))
	for _, id := range ids {
		up, ok := parents[id]
		if !ok {
			continue
		}
		kids[up] = append(kids[up], nodes[id])
	}
	for _, list := range kids {
		sort.SliceStable(list, func(i, j int) bool {
			return list[i].Session.SecondsInWait > list[j].Session.SecondsInWait
		})
	}

	var roots []*BlockerNode
	for _, id := range ids {
		if _, blocked := parents[id]; !blocked {
			roots = append(roots, nodes[id])
		}
	}
	// 下面这趟递归靠上面的环检测保证图是森林。少了检测，两个会话互指时
	// 它就没有回头路了。
	var attach func(*BlockerNode)
	attach = func(node *BlockerNode) {
		node.Children = kids[blockerID{inst: node.Session.InstID, sid: node.Session.SID}]
		for _, kid := range node.Children {
			attach(kid)
		}
	}
	for _, root := range roots {
		attach(root)
	}
	return roots
}

// createsCycle 判断「把 id 挂到 up 之下」会不会闭合出一个环：沿 up 的祖先链往上，
// 走回 id 就是环。GV$SESSION 里的真死锁正是两个会话互指，所以这一步不能省——
// 省掉之后环上的会话在 Flatten 里永远走不到头。
func createsCycle(up, id blockerID, parents map[blockerID]blockerID, size int) bool {
	for cur, guard := up, size+1; guard > 0; guard-- {
		if cur == id {
			return true
		}
		next, ok := parents[cur]
		if !ok {
			return false
		}
		cur = next
	}
	return true
}

// Flatten 先序遍历阻塞树，返回缩进层级。
func (n *BlockerNode) Flatten(level int, out *[]SessionRow) {
	if n == nil {
		return
	}
	s := n.Session
	s.Machine = ""
	*out = append(*out, s)
	for _, c := range n.Children {
		c.Flatten(level+1, out)
	}
}
