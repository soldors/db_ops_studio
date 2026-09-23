package mssql_profiler

// 工作台（home 模块）只读这几个访问器，其余状态一概不暴露：捕获引擎、
// 视口窗口和筛选状态仍然只归本模块自己管。这些方法都在 UI 线程上调用，
// 和 Layout 读的是同一批字段，因此不加锁也不引入新的竞争。

// Running 报告 XEvents 会话是否还活着。视图上的「暂停」只是冻结列表刷新，
// 服务端会话仍在跑，所以这里不算停。
func (v *View) Running() bool {
	return v.engine != nil && v.engine.Running()
}

// ProfileName 是当前绑定的 SQL Server 资产名，未绑定时为空。
func (v *View) ProfileName() string { return v.profileName }

// CapturedCount 是本次会话累计落进视图的事件数。「清空列表」只清列表，
// 序号不回退，所以这个数可以用来判断「这次到底捕到过东西没有」。
func (v *View) CapturedCount() int64 { return v.seq }

// RecentEvents 返回事件窗口尾部最多 limit 条，按时间正序。
// 只拷尾部而不是把整个窗口交出去：窗口上限是一万条，工作台只看最近几条。
func (v *View) RecentEvents(limit int) []TraceEvent {
	if limit <= 0 || len(v.Events) == 0 {
		return nil
	}
	if limit > len(v.Events) {
		limit = len(v.Events)
	}
	out := make([]TraceEvent, limit)
	copy(out, v.Events[len(v.Events)-limit:])
	return out
}
