package oracle_profiler

// BlockerNode 是锁阻塞树节点。
type BlockerNode struct {
	Session  SessionRow
	Children []*BlockerNode
}

// BuildBlockerTree 根据 BLOCKING_SESSION 推导锁阻塞链。
// 返回森林根节点（阻塞源会话）。
func BuildBlockerTree(sessions []SessionRow) []*BlockerNode {
	nodes := make(map[SessionKey]*BlockerNode, len(sessions))
	for _, s := range sessions {
		sess := s
		nodes[s.Key()] = &BlockerNode{Session: sess}
	}

	var roots []*BlockerNode
	for key, node := range nodes {
		blocker := node.Session.BlockingSID
		inst := node.Session.BlockingInstance
		if inst == 0 {
			inst = node.Session.InstID
		}
		parent, ok := nodes[SessionKey{InstID: inst, SID: blocker}]
		if !ok || parent.Session.Key() == key {
			roots = append(roots, node)
			continue
		}
		parent.Children = append(parent.Children, node)
	}
	return roots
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
