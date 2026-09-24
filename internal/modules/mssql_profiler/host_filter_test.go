package mssql_profiler

import (
	"strings"
	"testing"
)

// 2026-09-24 实机报回：「sql跟踪的获取主机名，设置成按钮，本机按钮。默认勾选，查看本机
// 的数据，去掉勾选查询所有的。」工具栏那一格预填了主机名的文本框因此换成「本机」勾选框。
//
// 三层各钉一件事：hostFilters 钉两颗控件的优先关系，Match 钉「本机」这一档的匹配口径
// （尤其是两条豁免——少一条就变成「默认档把死锁筛没了，而且不报错」），交互闸门钉
// 「屏幕上真点得到，点下去真的换了作用域」。

// zwsp 是零宽空格：SQL Server 把 client_hostname 序列化进 XEvents XML 时会带上它
// 与 NUL 填充（见 filter.go 的 stripInvisible）。用码点构造而不是行内字面量，
// 是为了让这个不可见字符在源文件里看得出来。
const zwsp = string(rune(0x200b))

func TestHostFiltersPrecedence(t *testing.T) {
	const local = "DESKTOP-7D8BT"
	cases := []struct {
		name      string
		localOnly bool
		localName string
		advanced  string
		wantLocal string
		wantHost  string
	}{
		{"勾选且没手填", true, local, "", local, ""},
		{"取消勾选且没手填", false, local, "", "", ""},
		{"勾选且手填了主机名", true, local, `HIS\APP-02`, "", `HIS\APP-02`},
		{"手填那格只有空格等于没填", true, local, "   ", local, ""},
		{"拿不到本机名时不启用这一档", true, "", "", "", ""},
	}
	for _, tc := range cases {
		localHost, host := hostFilters(tc.localOnly, tc.localName, tc.advanced)
		if localHost != tc.wantLocal || host != tc.wantHost {
			t.Fatalf("%s: hostFilters = (%q, %q), want (%q, %q)",
				tc.name, localHost, host, tc.wantLocal, tc.wantHost)
		}
	}
}

// TestLocalHostFilterMatchRules 钉「本机」这一档到底怎么算命中。采样点挑的是
// 两条算法分岔的地方：旧的子串口径会把「DESKTOP-7D8BT2」这台撞名前缀的机器放进来，
// 而纯相等口径会把 FQDN 与带 XEvents 填充的那两条判掉——只有取主机主体相等才三条都对。
func TestLocalHostFilterMatchRules(t *testing.T) {
	const local = "DESKTOP-7D8BT"
	f := FilterState{LocalHost: local}
	cases := []struct {
		name      string
		eventHost string
		want      bool
	}{
		{"本机名（大小写不同）", "desktop-7d8bt", true},
		{"本机 FQDN", "DESKTOP-7D8BT.hospital.local", true},
		{"XEvents 的 NUL 填充与零宽字符", "DESKTOP-7D8BT" + zwsp + " \x00", true},
		{"别的工作站", "APP-02", false},
		{"别的工作站的 FQDN", "app-02.hospital.local", false},
		{"前缀撞名的另一台", "DESKTOP-7D8BT2", false},
		{"没有主机字段（会话里未带 ACTION 的事件，如死锁图）", "", true},
	}
	for _, tc := range cases {
		if got := f.Match(TraceEvent{Hostname: tc.eventHost}); got != tc.want {
			t.Fatalf("%s: client_hostname=%q 判定 %t, want %t", tc.name, tc.eventHost, got, tc.want)
		}
	}
	// 本机名拿不到时不启用这一档：远端事件照样可见，而不是整张列表被判空。
	if !(FilterState{LocalHost: "   "}).Match(TraceEvent{Hostname: "APP-02"}) {
		t.Fatal("本机名为空时把远端事件筛掉了，列表会直接空掉")
	}
	// 未启用「本机」= 与旧行为同形，任何主机都放行。
	if !(FilterState{}).Match(TraceEvent{Hostname: "ANY-PC"}) {
		t.Fatal("没勾「本机」却仍在过滤主机")
	}
}

// visibleSeqs 把网格当前真正画出来的行还原成事件序号，用来比对作用域切换的效果。
func visibleSeqs(v *View) []int64 {
	out := make([]int64, 0, len(v.rowToEvent))
	for _, i := range v.rowToEvent {
		if i >= 0 && i < len(v.Events) {
			out = append(out, v.Events[i].Seq)
		}
	}
	return out
}

func equalSeqs(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestMSSQLLocalOnlyCheckboxScopesTheGrid 走真实 input.Router：默认勾着时只看得到
// 本机与无主事件，点一下取消勾选远端工作站那行进来了，再点回去又出去。
// 直接调 v.LocalOnly.Value = false 证明不了屏幕上真有一颗点得到的勾选框。
func TestMSSQLLocalOnlyCheckboxScopesTheGrid(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	if !v.LocalOnly.Value {
		t.Fatal("「本机」默认没勾上——报回的原话是「默认勾选，查看本机的数据」")
	}
	if strings.TrimSpace(v.localHostName) == "" {
		t.Fatalf("os.Hostname() 在这个环境里返回空串，这一档测不出东西")
	}
	v.Events = []TraceEvent{
		{Seq: 1, Hostname: strings.ToUpper(v.localHostName), Statement: "本机"},
		{Seq: 2, Hostname: "APP-02", Statement: "别的工作站"},
		{Seq: 3, Statement: "无主机字段"},
	}
	// 种子事件是直接塞进 v.Events 的（没有会话可 drain），而 Layout 只在
	// rowsDirty / 筛选变了 / 选中项变了时才重排行——所以要自己排一次。
	// 下面两次点击之后就不用再手动排了：勾选态一变，Layout 自己就会重排。
	v.refreshRows()
	if got := visibleSeqs(v); !equalSeqs(got, []int64{1, 3}) {
		t.Fatalf("默认档可见行 = %v, want [1 3]（本机 + 无主机字段，且不含别的工作站）", got)
	}

	box := h.reveal("本机", v.LocalOnly.Hovered)
	h.click(box)
	if v.LocalOnly.Value {
		t.Fatalf("点 (%v) 之后「本机」还勾着：Press/Release 没配成一次点击", box)
	}
	if local := v.filter().LocalHost; local != "" {
		t.Fatalf("取消勾选后 filter 仍带着本机名 %q", local)
	}
	if got := visibleSeqs(v); !equalSeqs(got, []int64{1, 2, 3}) {
		t.Fatalf("去掉勾选后可见行 = %v, want [1 2 3]（报回的那句「去掉勾选查询所有的」）", got)
	}

	h.click(box)
	if !v.LocalOnly.Value {
		t.Fatal("第二下没把勾加回去")
	}
	if got := visibleSeqs(v); !equalSeqs(got, []int64{1, 3}) {
		t.Fatalf("勾回本机后可见行 = %v, want [1 3]", got)
	}
}

// TestMSSQLAdvancedHostStillWins 钉两格同时有值时不变成一条必空的合取：
// 高级筛选里手填的主机名单独生效。
func TestMSSQLAdvancedHostStillWins(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	v.Events = []TraceEvent{
		{Seq: 1, Hostname: strings.ToUpper(v.localHostName), Statement: "本机"},
		{Seq: 2, Hostname: "APP-02", Statement: "别的工作站"},
	}
	v.advancedHostname = "app-02"
	h.frame()
	if got := visibleSeqs(v); !equalSeqs(got, []int64{2}) {
		t.Fatalf("勾着「本机」又手填了主机名，可见行 = %v, want [2]（手填的说了算）", got)
	}
}
