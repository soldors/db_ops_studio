package api_client

// 工作台只读这一个访问器：它要的是「这次会话里发过哪些请求」，
// 请求页、响应体和收藏管理一概不过去。在 UI 线程上调用，和 Layout 同源。

// RequestRecord 是工作台事件流用的一条请求记录。它是 sessionHistory 的别名而不是
// 第二个结构：同一份数据不需要再拷一遍字段，导出名只是给读代码的人一个能用的入口。
type RequestRecord = sessionHistory

// RecentRequests 返回最近 limit 条请求，最新的排在前面。
func (v *View) RecentRequests(limit int) []RequestRecord {
	if limit <= 0 || len(v.history) == 0 {
		return nil
	}
	start := len(v.history) - limit
	if start < 0 {
		start = 0
	}
	out := make([]RequestRecord, 0, len(v.history)-start)
	for i := len(v.history) - 1; i >= start; i-- {
		out = append(out, v.history[i])
	}
	return out
}
