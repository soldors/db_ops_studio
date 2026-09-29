package oracle_profiler

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/exportio"
)

// §6.27 口径 ③ 说「JSON 改成逐条流式，但落盘字节必须逐字节不变」。这句话有两个方向的坏改动：
// 一是把内容改跑样（分隔符、收尾换行差一个字节，下游按这份 JSON 做二次处理就断了），
// 二是把两格边界合并（`if events == nil` 与 `len(events) == 0` 看着等价，实际是两种读数）。
//
// 判据不抄生产代码的形状，交回 stdlib 做**独立读法**：改动前这一家整片写出的那一句是
// `json.NewEncoder(w).Encode(events)`——**不带 SetIndent**，所以参照物就是 `json.Marshal(events)`
// 再加一个换行。Oracle 与 SQL 跟踪那两家的历史落盘形状本来就不同（那一家缩进、这一家压缩），
// 参照物各按各的旧调用取，别抄串。

func jsonShapedEvents() []TraceEvent {
	stamp := time.Date(2026, 9, 29, 10, 20, 30, 0, time.Local)
	return []TraceEvent{
		{Seq: 1, Timestamp: stamp, EventClass: "sqlplus", Status: "ok", DurationMS: 12.5, SID: 41, Serial: 7, SQLID: "3qa9f3m0v7z2c", Username: "SYSTEM", SQLText: "SELECT 1 FROM DUAL"},
		{Seq: 2, Timestamp: stamp, EventClass: "cursor", Status: "error", CPUMS: 4.5, Reads: 5000, SID: 42, Serial: 9, SQLID: `8mn2"m0v7z`, Username: "SYSTEM", Program: "sqlplus@HIS01 (TNS V1-V3)", WaitEvent: "SQL*Net message from client", SQLText: "SELECT \"X\" FROM V$SESSION\r\n中文与 <tag>", Parameters: "a=1"},
	}
}

// 四种形状：nil / 非 nil 零长 / 一条 / 多条（第二条带引号、换行、中文与尖角号，专门压转义与 HTML 逃逸）。
func TestOracleJSONExportIsByteIdentical(t *testing.T) {
	many := jsonShapedEvents()
	shapes := []struct {
		name   string
		events []TraceEvent
	}{
		{"nil 切片", nil},
		{"非 nil 零长", []TraceEvent{}},
		{"一条", many[:1]},
		{"两条", many},
	}
	outs := map[string]string{}
	for _, tc := range shapes {
		var got bytes.Buffer
		if err := ExportJSON(&got, tc.events, nil); err != nil {
			t.Fatalf("%s ExportJSON 交回错: %v", tc.name, err)
		}
		ref, err := json.Marshal(tc.events)
		if err != nil {
			t.Fatalf("%s 参照物编码失败: %v", tc.name, err)
		}
		ref = append(ref, '\n')
		if got.String() != string(ref) {
			t.Fatalf("%s 落盘字节与整片 Encode 不同：\n 流式：%q\n 参照：%q",
				tc.name, got.String(), string(ref))
		}
		outs[tc.name] = got.String()
	}
	// 两格边界各自有主：把它们合并成一条 `len(events) == 0` 是最顺手的"简化"，而那不是等价改写。
	// 这一页尤其吃这一格：`v.Events` 从没捕获过时是 nil，点过「清空」之后是 `v.Events[:0]`。
	if outs["nil 切片"] == outs["非 nil 零长"] {
		t.Fatalf("nil 与非 nil 零长落成了同一份（%q）——两格是两种读数，不许合并", outs["nil 切片"])
	}
	if outs["nil 切片"] != "null\n" || outs["非 nil 零长"] != "[]\n" {
		t.Fatalf("边界两档 = %q / %q，期望 \"null\\n\" 与 \"[]\\n\"", outs["nil 切片"], outs["非 nil 零长"])
	}
}

// 逐行进度：三格式都要每条数据行报一次、序号从 1 连到 N；nil／零长一次都不报
// （分母是 0 时页脚走「正在导出…」那一档，不该出现 0% 的假读数）。
func TestOracleWritersReportEveryRow(t *testing.T) {
	many := jsonShapedEvents()
	cases := []struct {
		name string
		call func(b *bytes.Buffer, events []TraceEvent, progress exportio.ProgressFunc) error
	}{
		{"JSON", func(b *bytes.Buffer, e []TraceEvent, p exportio.ProgressFunc) error { return ExportJSON(b, e, p) }},
		{"CSV", func(b *bytes.Buffer, e []TraceEvent, p exportio.ProgressFunc) error { return ExportCSV(b, e, p) }},
		{"TRC", func(b *bytes.Buffer, e []TraceEvent, p exportio.ProgressFunc) error { return ExportTRC(b, e, p) }},
	}
	for _, tc := range cases {
		var seen []int
		var buf bytes.Buffer
		if err := tc.call(&buf, many, func(rowsDone int) { seen = append(seen, rowsDone) }); err != nil {
			t.Fatalf("%s 写出交回错: %v", tc.name, err)
		}
		if got := intsToString(seen); got != "1,2" {
			t.Fatalf("%s 进度回报序列 = %s，期望 1,2（表头或收尾多报一次都是假进度）", tc.name, got)
		}
		for _, empty := range [][]TraceEvent{nil, {}} {
			seen = nil
			var b2 bytes.Buffer
			if err := tc.call(&b2, empty, func(rowsDone int) { seen = append(seen, rowsDone) }); err != nil {
				t.Fatalf("%s 空表写出交回错: %v", tc.name, err)
			}
			if len(seen) != 0 {
				t.Fatalf("%s 空表（len=%d）却报了 %d 次进度: %s", tc.name, len(empty), len(seen), intsToString(seen))
			}
		}
	}
}

// 快照那一颗必须保住 nil（口径 ③ 的边界格）：`append([]TraceEvent(nil), evs...)` 在 evs 是
// 非 nil 零长时交回 **nil**，顺手那么写就把「清空之后」的 `[]` 变成了「从没捕获过」的 `null`——
// 那是改文件内容，而本件只改「什么时候不再往下写」。
func TestSnapshotEventsKeepsNilApart(t *testing.T) {
	if got := snapshotEvents(nil); got != nil {
		t.Fatalf("nil 进去之后不是 nil（%#v）", got)
	}
	empty := []TraceEvent{}
	got := snapshotEvents(empty)
	if got == nil {
		t.Fatal("非 nil 零长被拷成了 nil——两格又被合并了")
	}
	if len(got) != 0 {
		t.Fatalf("零长拷出来 %d 条", len(got))
	}
	// 拷的那一份必须与原件独立（改界面不能改在飞的那一份）。
	src := []TraceEvent{{Seq: 1, SQLText: "A"}}
	cp := snapshotEvents(src)
	src[0].SQLText = "B"
	if cp[0].SQLText != "A" {
		t.Fatalf("副本跟着原件动了（%q）", cp[0].SQLText)
	}
}

func intsToString(vals []int) string {
	parts := make([]string, 0, len(vals))
	for _, v := range vals {
		parts = append(parts, strconv.Itoa(v))
	}
	return strings.Join(parts, ",")
}
