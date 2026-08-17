package oracle_profiler

// BlockerNode 是锁阻塞树节点。
type BlockerNode struct {
	Session  SessionRow
	Children []*BlockerNode
}

// BuildBlockerTree 根据 BLOCKING_SESSION 推导锁阻塞链。
// 返回森林根节点（阻塞源会话）。
func BuildBlockerTree(sessions []SessionRow) []*BlockerNode {
	nodes := make(map[int]*BlockerNode, len(sessions))
	for _, s := range sessions {
		sess := s
		nodes[s.SID] = &BlockerNode{Session: sess}
	}

	blocked := make(map[int]bool)
	var roots []*BlockerNode
	for sid, node := range nodes {
		blocker := node.Session.BlockingSID
		parent, ok := nodes[blocker]
		if !ok || blocker == sid {
			roots = append(roots, node)
			continue
		}
		parent.Children = append(parent.Children, node)
		blocked[sid] = true
	}
	// 处理被阻塞但父节点确实存在的节点不会出现在 roots。
	_ = blocked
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
