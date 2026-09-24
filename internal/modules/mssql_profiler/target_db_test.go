package mssql_profiler

import (
	"reflect"
	"strings"
	"testing"

	"gioui.org/f32"

	"db_ops_studio/internal/ui/theme"
)

// 2026-09-25 实机报回：「sql查询的全库事件是什么功能，下拉只有一个，根据下拉的筛选增加
// 下条件」。查清的根因是这颗控件**天生改不动结果**：NewView 写死一项「全库事件」，而
// 那串字面量恰好就是旧 filter.go 里「不按库筛」的哨兵——唯一可选项等于「不筛选」，
// 于是下拉展开只有孤零零一行，选它和不选它一点区别都没有。
//
// 这一轮把候选换成「当前这批留存事件里真的出现过的库」。三层各钉一件事：
// databaseOptions 钉候选怎么长出来，databaseMatch 钉这一档的判据，
// 夹具钉屏幕上真点得到、点下去真的换了作用域。

// localEvents 造几条能过默认「本机」档的合成事件：那一档默认勾着（见 §6.6.2），
// 种子事件不带主机名虽然也被豁免放行，但混在中间就分不清「谁把谁筛掉了」。
func localEvents(host string, evs ...TraceEvent) []TraceEvent {
	out := append([]TraceEvent(nil), evs...)
	for i := range out {
		if out[i].Hostname == "" {
			out[i].Hostname = host
		}
	}
	return out
}

func TestDatabaseOptionsFromEvents(t *testing.T) {
	cases := []struct {
		name   string
		events []TraceEvent
		want   []string
	}{
		{"没有事件时只剩哨兵", nil, []string{allDatabasesLabel}},
		{"全是无库字段的事件（死锁图）也只剩哨兵",
			[]TraceEvent{{Database: ""}, {Database: "   "}, {Database: "\x00"}}, []string{allDatabasesLabel}},
		{"乱序进来也要按库名排，哨兵恒在第一行",
			[]TraceEvent{{Database: "ORDERS"}, {Database: "HIS"}, {Database: "LIS"}},
			[]string{allDatabasesLabel, "HIS", "LIS", "ORDERS"}},
		{"大小写不同的同一个库只留第一次出现的拼写",
			[]TraceEvent{{Database: "master"}, {Database: "MASTER"}, {Database: "Master"}},
			[]string{allDatabasesLabel, "master"}},
		{"XEvents 的 NUL 填充与零宽字符裁掉后才入列",
			[]TraceEvent{{Database: "HIS" + zwsp + " \x00"}, {Database: "HIS"}},
			[]string{allDatabasesLabel, "HIS"}},
		// 中文库名走的是 UTF-8 码位序，不是拼音序（归 U+5F52 在登 U+767B 前）。
		// 这里刻意不引 collate：候选只列「这一批事件里出现过的库」，通常三五条，
		// 眼睛扫得过来，而「同一份事件永远排出同一个顺序」这件事比贴拼音更值钱。
		{"中文库名按码位定序，ASCII 名排在前面",
			[]TraceEvent{{Database: "急诊-归档"}, {Database: "急诊-登记"}, {Database: "his"}},
			[]string{allDatabasesLabel, "his", "急诊-归档", "急诊-登记"}},
	}
	for _, tc := range cases {
		got := databaseOptions(tc.events)
		if strings.Join(got, "\x00") != strings.Join(tc.want, "\x00") {
			t.Fatalf("%s: databaseOptions = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestTargetDatabaseMatchRules(t *testing.T) {
	cases := []struct {
		name     string
		eventDB  string
		picked   string
		wantPass bool
	}{
		{"哨兵放行一切", "HIS", allDatabasesLabel, true},
		{"空值等于没启用这一档", "HIS", "", true},
		{"整名相等（大小写不同）", "HIS", "his", true},
		{"另一个库", "LIS", "HIS", false},
		{"前缀不算命中", "HIS-ARCHIVE", "HIS", false},
		{"没有库字段的事件被收窄条件请出去", "", "HIS", false},
		{"XEvents 的 NUL 填充不影响命中", "HIS" + zwsp + " \x00", "HIS", true},
		{"下拉里的显示名带填充也筛得着", "HIS", "HIS\x00", true},
	}
	for _, tc := range cases {
		if got := databaseMatch(tc.eventDB, tc.picked); got != tc.wantPass {
			t.Fatalf("%s: eventDb=%q 选=%q 判定 %t, want %t", tc.name, tc.eventDB, tc.picked, got, tc.wantPass)
		}
	}
}

// TestTargetDatabaseAndAdvancedCompose 钉两格的合取口径。这里与 §6.6.2 的「本机 /
// 手填主机名」相反，是**两条都要满足**：下拉与高级筛选都是用户当场显式选下的条件，
// 不存在「一个是默认值、不该偷偷生效」那种不对称，所以谁也不该盖掉谁。
func TestTargetDatabaseAndAdvancedCompose(t *testing.T) {
	f := FilterState{Database: "HIS", DatabaseFilter: "his"}
	if !f.Match(TraceEvent{Database: "HIS"}) {
		t.Fatal("两格都指向 HIS 时把唯一该留的行筛掉了")
	}
	if f.Match(TraceEvent{Database: "LIS"}) {
		t.Fatal("高级筛选的子串条件被下拉放过了：两格变成了一条或")
	}
	if (FilterState{Database: "HIS", DatabaseFilter: "LIS"}).Match(TraceEvent{Database: "HIS"}) {
		t.Fatal("下拉选 HIS、文本格填 LIS 却放行了 HIS：合取没生效")
	}
}

// TestMSSQLTargetDBOptionsFollowEventsAndClick 是这一轮的主闸门：候选跟着采集到的
// 事件长出来，展开后真点得着某一行的库，点下去只剩那个库的行，点回哨兵又全回来。
func TestMSSQLTargetDBOptionsFollowEventsAndClick(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	if v.TargetDB.Current() != allDatabasesLabel {
		t.Fatalf("默认档不是「不按库筛」（当前 %q）", v.TargetDB.Current())
	}
	v.Events = localEvents(v.localHostName,
		TraceEvent{Seq: 1, Database: "HIS", Statement: "a"},
		TraceEvent{Seq: 2, Database: "LIS", Statement: "b"},
		TraceEvent{Seq: 3, Database: "HIS", Statement: "c"},
		TraceEvent{Seq: 4, Database: "LIS", Statement: "d"},
	)
	v.rowsDirty = true
	h.frame()

	if got := strings.Join(v.TargetDB.Options, ","); got != allDatabasesLabel+",HIS,LIS" {
		t.Fatalf("候选没跟上事件: %q, want %q", got, allDatabasesLabel+",HIS,LIS")
	}
	if got := visibleSeqs(v); !equalSeqs(got, []int64{1, 2, 3, 4}) {
		t.Fatalf("默认可见行 = %v, want [1 2 3 4]", got)
	}

	at := revealTargetDB(h)
	pickTargetDatabase(h, at, "LIS")
	if v.TargetDB.Current() != "LIS" {
		t.Fatalf("点过弹层里那一行之后值仍是 %q", v.TargetDB.Current())
	}
	if got := visibleSeqs(v); !equalSeqs(got, []int64{2, 4}) {
		t.Fatalf("选了 LIS 之后可见行 = %v, want [2 4]", got)
	}

	pickTargetDatabase(h, at, allDatabasesLabel)
	if got := visibleSeqs(v); !equalSeqs(got, []int64{1, 2, 3, 4}) {
		t.Fatalf("选回「%s」之后可见行 = %v, want [1 2 3 4]", allDatabasesLabel, got)
	}
}

// TestMSSQLTargetDBPickSurvivesNewDatabase 钉「按名字恢复选中」这一笔：新库流进来会
// 插到正在过滤的那一档**前面**，按下标恢复就会把条件悄悄换掉——用户视角是「我没动它，
// 筛出来的库却变了」。
func TestMSSQLTargetDBPickSurvivesNewDatabase(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	v.Events = localEvents(v.localHostName,
		TraceEvent{Seq: 1, Database: "HIS"}, TraceEvent{Seq: 2, Database: "LIS"})
	v.rowsDirty = true
	h.frame()
	v.TargetDB.Selected = 2 // LIS
	h.frame()
	if v.TargetDB.Current() != "LIS" {
		t.Fatalf("夹具没铺好: 选中 = %q", v.TargetDB.Current())
	}

	v.Events = append(v.Events, localEvents(v.localHostName, TraceEvent{Seq: 3, Database: "AAA"})...)
	v.rowsDirty = true
	h.frame()
	if v.TargetDB.Current() != "LIS" {
		t.Fatalf("新库 AAA 插到前面后，过滤条件被换成了 %q（要按名字恢复，不是按下标）", v.TargetDB.Current())
	}
	if got := visibleSeqs(v); !equalSeqs(got, []int64{2}) {
		t.Fatalf("恢复后可见行 = %v, want [2]", got)
	}
}

// TestMSSQLTargetDBFallsBackWhenDatabaseVanishes 钉另一半：正在过滤的那个库从留存窗口
// 里消失了（清空 / 窗口滚动裁掉），不能留一条永远筛不出东西的条件，回到「不按库筛」。
func TestMSSQLTargetDBFallsBackWhenDatabaseVanishes(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	v.Events = localEvents(v.localHostName,
		TraceEvent{Seq: 1, Database: "HIS"}, TraceEvent{Seq: 2, Database: "LIS"})
	v.rowsDirty = true
	h.frame()
	v.TargetDB.Selected = 2 // LIS
	h.frame()

	// 走清空按钮的回调：这一档要钉的是「事件空了候选也跟着空」，而那颗按钮在工具栏
	// 左半区（h.reveal 只扫右半区），它点得着与否不是这里的课题。
	v.Clear.OnClick()
	h.frame()
	if got := strings.Join(v.TargetDB.Options, ","); got != allDatabasesLabel {
		t.Fatalf("清空后候选 = %q, want 只剩哨兵", got)
	}
	if v.TargetDB.Current() != allDatabasesLabel {
		t.Fatalf("清空后仍留着按 %q 的过滤条件", v.TargetDB.Current())
	}
}

// TestMSSQLTargetDBRebuildIsCheap 钉住 sameOptions 那道早退：候选集合没变就不许重建
// 选项表。流式跟踪每秒重排三十帧，每帧换掉一次 Options 会让下拉里正悬着的那行漂移，
// 也让 filterWrapKey 之外的调用方拿到一份新切片。
func TestMSSQLTargetDBRebuildIsCheap(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	v.Events = localEvents(v.localHostName, TraceEvent{Seq: 1, Database: "HIS"})
	v.rowsDirty = true
	h.frame()
	before := reflect.ValueOf(v.TargetDB.Options).Pointer()

	for i := 2; i <= 6; i++ {
		v.Events = append(v.Events, localEvents(v.localHostName, TraceEvent{Seq: int64(i), Database: "HIS"})...)
		v.rowsDirty = true
		h.frame()
		if got := reflect.ValueOf(v.TargetDB.Options).Pointer(); got != before {
			t.Fatal("候选内容没变却重建了一遍选项表（sameOptions 那道早退被撤了）")
		}
	}
	if got := strings.Join(v.TargetDB.Options, ","); got != allDatabasesLabel+",HIS" {
		t.Fatalf("候选 = %q, want %q", got, allDatabasesLabel+",HIS")
	}
}

// TestMSSQLTargetDBVanishedPickHealsSameFrame 钉住 syncTargetDatabases 的**落点**。
// 两笔都要靠它压在 Layout 里那句 filter 比较之前：
//   - rowsDirty 是 refreshRows 清掉的，放在它之后就再也进不来（对照 N7 就是这个死法：
//     候选表整个不再跟着事件走，Selected = 2 越界，Current() 退回哨兵）。
//   - 正在过滤的库被留存窗口裁掉时，本帧就得改回「不按库筛」；晚一帧就是列表先空一下
//     再自己治好，用户视角是「点了清空之后闪一黑」。
func TestMSSQLTargetDBVanishedPickHealsSameFrame(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	v.Events = localEvents(v.localHostName,
		TraceEvent{Seq: 1, Database: "HIS"}, TraceEvent{Seq: 2, Database: "LIS"})
	v.rowsDirty = true
	h.frame()
	v.TargetDB.Selected = 2 // LIS
	h.frame()
	if v.TargetDB.Current() != "LIS" {
		t.Fatalf("夹具没铺好: 选中 = %q", v.TargetDB.Current())
	}

	// 模拟环形窗口往下滚，把 LIS 那行裁了出去：只剩一帧时间治它。
	v.Events = localEvents(v.localHostName, TraceEvent{Seq: 1, Database: "HIS"})
	v.rowsDirty = true
	h.frame()
	if got := visibleSeqs(v); !equalSeqs(got, []int64{1}) {
		t.Fatalf("正在过滤的库消失后本帧可见行 = %v, want [1]（本帧就该退回「不按库筛」）", got)
	}
	if v.TargetDB.Current() != allDatabasesLabel {
		t.Fatalf("本帧没退回哨兵，仍是 %q", v.TargetDB.Current())
	}
}

// revealTargetDB 扫出筛选带里那颗目标库下拉的命中点。SelectBox 不像 Button 那样
// 交出 Clickable 的电平（这一轮补了 Clicked()，见 select_box.go），但仍要自己扫：
// 控件宽度随字号与 UIScale 移动，硬编码坐标不可取（同一口径见 export_menu_test.go 的 reveal）。
// PxPerDp 在夹具里是 1，所以 dp 数值直接当像素用。
func revealTargetDB(h *toolbarHarness) f32.Point {
	h.t.Helper()
	band := int(h.v.planFilters(h.gtx, h.th).height)
	top, bottom := int(theme.ToolbarHeight)+1, int(theme.ToolbarHeight)+band-1
	for y := top; y <= bottom; y += 3 {
		for x := menuWindow - int(theme.Pad12) - 2; x >= 2; x -= 6 {
			p := f32.Pt(float32(x), float32(y))
			h.move(p)
			if h.v.TargetDB.Clicked().Hovered() {
				return p
			}
		}
	}
	h.t.Fatalf("筛选带（y∈[%d,%d]）里扫不到目标库下拉的命中区", top, bottom)
	return f32.Point{}
}

// pickTargetDatabase 用真点击把下拉里名为 name 的那一档选上。
// 弹层从主选择框正下方往下展开（layoutDropdownOverlay 的 offsetY 就是主框高度），
// 行高 DropdownRowHeight——但命中点落在框内哪一像素是扫描定的，按公式算首行中心会
// 跟着偏，所以逐格往下探到「值变成要选的那一档」为止。每格之前都补一次「没开着就点开」。
func pickTargetDatabase(h *toolbarHarness, at f32.Point, name string) {
	h.t.Helper()
	if h.v.TargetDB.Current() == name {
		h.t.Fatalf("夹具没铺好：还没点值就已经是 %q，这条断言会恒绿", name)
	}
	options := len(h.v.TargetDB.Options)
	last := at.Y + float32(theme.InputHeight+2*theme.Pad4) + float32(options)*float32(theme.DropdownRowHeight)
	for y := at.Y + 10; y <= last; y += 6 {
		if !h.v.TargetDB.Open() {
			h.click(at)
			if !h.v.TargetDB.Open() {
				h.t.Fatalf("点 (%v) 打不开目标库下拉", at)
			}
		}
		h.click(f32.Pt(at.X, y))
		if h.v.TargetDB.Current() == name {
			if h.v.TargetDB.Open() {
				h.t.Fatal("落定之后下拉没收起来")
			}
			return
		}
	}
	h.t.Fatalf("在 x=%.0f、y∈[%.0f,%.0f] 内点不到候选 %q（共 %d 行）", at.X, at.Y+10, last, name, options)
}
