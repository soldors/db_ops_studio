package mssql_profiler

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
// 一是把内容改跑样（缩进、分隔、收尾换行差一个字节，下游按这份 JSON 做二次处理就断了），
// 二是把两格边界合并（`if events == nil` 与 `len(events) == 0` 看着等价，实际是两种读数）。
//
// 判据不抄生产代码的形状，交回 stdlib 做**独立读法**：改动前这一家整片写出的那一句是
// `enc := json.NewEncoder(w); enc.SetIndent("", "  "); enc.Encode(events)`，而它与
// `json.MarshalIndent(events, "", "  ")` 加一个换行是同一套字节（Encode 只在末尾多写那个换行）。
// 于是拿 stdlib 那份当参照物——参照物里没有一个字来自本包，重构搬不走这条判据。
// （Oracle 那一家参照的是**不带 indent 的** `Encode`，所以那边的期望是压缩单行；两家的形状本来就不同。）

func jsonShapedEvents() []TraceEvent {
	stamp := time.Date(2026, 9, 29, 10, 20, 30, 0, time.Local)
	return []TraceEvent{
		{Seq: 1, Timestamp: stamp, EventClass: "sql_batch_completed", Status: "ok", DurationMS: 12.5, SPID: 54, Database: "HIS", Statement: "SELECT 1"},
		{Seq: 2, Timestamp: stamp, EventClass: "rpc_completed", Status: "error", Reads: 5000, SPID: 55, Database: "HIS", Hostname: `N A M E`, App: "dbo", Statement: "EXEC dbo.Sp_Ping\r\nwith \"quotes\" and 中文"},
	}
}

// 四种形状：nil / 非 nil 零长 / 一条 / 多条（第二条带引号、换行与中文，专门压转义与 HTML 逃逸）。
func TestMSSQLProfilerJSONExportIsByteIdentical(t *testing.T) {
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
		ref, err := json.MarshalIndent(tc.events, "", "  ")
		if err != nil {
			t.Fatalf("%s 参照物编码失败: %v", tc.name, err)
		}
		ref = append(ref, '\n')
		if got.String() != string(ref) {
			t.Fatalf("%s 落盘字节与整片 MarshalIndent 不同：\n 流式：%q\n 参照：%q",
				tc.name, got.String(), string(ref))
		}
		outs[tc.name] = got.String()
	}
	// 两格边界各自有主：把它们合并成一条 `len(events) == 0` 是最顺手的"简化"，而那不是等价改写。
	if outs["nil 切片"] == outs["非 nil 零长"] {
		t.Fatalf("nil 与非 nil 零长落成了同一份（%q）——两格是两种读数，不许合并", outs["nil 切片"])
	}
	if outs["nil 切片"] != "null\n" || outs["非 nil 零长"] != "[]\n" {
		t.Fatalf("边界两档 = %q / %q，期望 \"null\\n\" 与 \"[]\\n\"", outs["nil 切片"], outs["非 nil 零长"])
	}
}

// 逐行进度：三格式都要每条**数据行**报一次、序号从 1 连到 N（表头不算一行，与 SQL 结果导出同口径），
// 而 nil／零长两种形状一次都不报——分母是 0 时页脚走「正在导出…」那一档，不该出现 0% 的假读数。
func TestMSSQLProfilerWritersReportEveryRow(t *testing.T) {
	many := jsonShapedEvents()
	type writerCase struct {
		name string
		call func(io *bytes.Buffer, events []TraceEvent, progress exportio.ProgressFunc) error
	}
	cases := []writerCase{
		{"JSON", func(b *bytes.Buffer, e []TraceEvent, p exportio.ProgressFunc) error { return ExportJSON(b, e, p) }},
		{"CSV", func(b *bytes.Buffer, e []TraceEvent, p exportio.ProgressFunc) error { return ExportCSV(b, e, p) }},
		{"TRC", func(b *bytes.Buffer, e []TraceEvent, p exportio.ProgressFunc) error { return ExportTRC(b, e, p) }},
	}
	for _, tc := range cases {
		var seen []int
		var buf bytes.Buffer
		err := tc.call(&buf, many, func(rowsDone int) { seen = append(seen, rowsDone) })
		if err != nil {
			t.Fatalf("%s 写出交回错: %v", tc.name, err)
		}
		got := intsToString(seen)
		if got != "1,2" {
			t.Fatalf("%s 进度回报序列 = %s，期望 1,2（每条数据行一次；表头或收尾多报一次都是假进度）", tc.name, got)
		}
		// 零长与 nil：一次都不许报。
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

func intsToString(vals []int) string {
	parts := make([]string, 0, len(vals))
	for _, v := range vals {
		parts = append(parts, strconv.Itoa(v))
	}
	return strings.Join(parts, ",")
}
