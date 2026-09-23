package oracle_profiler

import (
	"sort"

	"db_ops_studio/internal/config"
)

// 工作台（home 模块）只读这几个访问器，捕获引擎、代理与嗅探器的内部状态仍归
// 本模块自己管。这些方法都在 UI 线程上调用，和 Layout 读的是同一批字段。

// UseProfile 把实例下拉拨到指定资产，供工作台「卡上点跟踪」时带上上下文。
// 只改选择：不启动、不停止、不碰引擎——替用户按下开始才是越权。
// 名字不在列表里时什么都不动并返回 false，避免把用户原本选中的那台顶掉。
func (v *View) UseProfile(name string) bool {
	if name == "" {
		return false
	}
	names := config.ProfileNames(config.ProfilesByType(config.ProfileOracle))
	for i, n := range names {
		if n != name {
			continue
		}
		// Options 一并写：下拉框的 Current() 读的是它，而本帧的 syncProfiles 还没跑。
		v.Instance.Options = names
		v.Instance.Selected = i
		return true
	}
	return false
}

// Running 报告三路捕获里是否有任何一路还活着：轮询、TNS 代理、网络嗅探。
// 模式切换会把 v.seq 归零，所以「在跑」与「本次会话捕到多少」是两件事。
func (v *View) Running() bool {
	return v.engine != nil || v.proxy != nil || v.sniff != nil
}

// ProfileName 是实例下拉框当前选中的资产名。
func (v *View) ProfileName() string { return v.Instance.Current() }

// CapturedCount 是本次会话累计落成事件的数量（三条捕获路径共用同一个序号）。
func (v *View) CapturedCount() int64 { return v.seq }

// RecentEvents 返回事件窗口尾部最多 limit 条，按时间正序。窗口上限是 maxEvents，
// 一次全拷会把两兆字节搬进只画六条的界面。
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

// SessionSnapshot 返回最近一次轮询拿到的会话行，供工作台折成阻塞链。
// 只有方案 A（轮询 GV$/V$）会产会话快照，代理与嗅探模式只有 SQL 文本，
// 所以那时这里为空——链看板据此显示「未采集」，不猜。
// 行序按 (InstID, SID, Serial) 固定：map 的遍历顺序是随机的，不排序的话同一个
// SID 被回收复用时「留哪一行」会帧帧不同。
func (v *View) SessionSnapshot() []SessionRow {
	if len(v.previous) == 0 {
		return nil
	}
	out := make([]SessionRow, 0, len(v.previous))
	for _, row := range v.previous {
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.InstID != b.InstID {
			return a.InstID < b.InstID
		}
		if a.SID != b.SID {
			return a.SID < b.SID
		}
		return a.Serial < b.Serial
	})
	return out
}
