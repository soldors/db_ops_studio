package oracle_profiler

import (
	"fmt"
	"testing"
	"time"
)

// pushEvents 按生产路径同样的方式编号：Seq 由 v.seq 单调发号，flushPending 负责
// 把超过 maxEvents 的队首裁掉。
func pushEvents(v *View, n int) {
	for i := 0; i < n; i++ {
		v.seq++
		v.pending = append(v.pending, TraceEvent{
			Seq:        v.seq,
			Timestamp:  time.Now(),
			EventClass: "SQL:BatchCompleted",
			SQLText:    fmt.Sprintf("SELECT %d FROM DUAL", v.seq),
		})
	}
	v.flushPending()
}

func TestSelectedEventSurvivesWindowTrim(t *testing.T) {
	v := NewView()
	pushEvents(v, 40)
	if len(v.Events) != 40 {
		t.Fatalf("准备了 %d 条事件，想要 40", len(v.Events))
	}
	// 点第 6 行（下标 5），记住它到底是哪一条。rowToEvent 是排版时建的，所以先补
	// 一次 refreshRows，模拟「已经画过一帧」再点。
	v.refreshRows()
	v.Grid.OnRowClick(5)
	want := *v.selectedEvent()
	if want.Seq != 6 {
		t.Fatalf("点第 6 行选中的是 seq=%d，想要 6", want.Seq)
	}

	// 再来一整窗，把原来的 40 条全部裁出队列。
	pushEvents(v, maxEvents)
	got := v.selectedEvent()
	if got != nil && got.Seq != want.Seq {
		t.Fatalf("队首裁剪把选中悄悄挪到了另一条事件：seq %d → %d", want.Seq, got.Seq)
	}
	if got != nil {
		t.Fatalf("被裁掉的事件还在窗口里，闸门没构造出裁剪场景")
	}
	// 高亮也不能留在原来那一行的位置上：它跟着事件走，事件没了就整条不画。
	v.refreshRows()
	for i, row := range v.Grid.Rows {
		if row.Selected {
			t.Fatalf("详情已经空了，第 %d 行还亮着选中", i)
		}
	}
}

func TestSelectedEventStaysWithItsRow(t *testing.T) {
	// 正向对照：没触发裁剪时，选中必须稳稳跟着那条事件，且高亮就在点的那一行。
	// 少了这条，上面那个断言会因为「永远选不中」而恒绿。
	v := NewView()
	pushEvents(v, 20)
	v.refreshRows()
	v.Grid.OnRowClick(7)
	ev := v.selectedEvent()
	if ev == nil {
		t.Fatal("点了第 8 行却取不到选中事件")
	}
	if ev.Seq != 8 {
		t.Fatalf("选中的是 seq=%d，想要 8", ev.Seq)
	}
	pushEvents(v, 5) // 只往后追加，队首不动
	after := v.selectedEvent()
	if after == nil || after.Seq != 8 {
		t.Fatalf("追加事件后选中变了: %+v", after)
	}
	v.refreshRows()
	if !v.Grid.Rows[7].Selected {
		t.Fatal("选中的高亮不在第 8 行上")
	}
	for i, row := range v.Grid.Rows {
		if row.Selected && i != 7 {
			t.Fatalf("第 %d 行也亮着，选中画重了", i)
		}
	}
}
