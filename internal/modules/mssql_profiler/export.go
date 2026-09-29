package mssql_profiler

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"db_ops_studio/internal/exportio"
)

// ExportJSON writes a stable machine-readable event dump.
//
// 逐条流式（§6.27 口径 ③）：改动前这里是整片一次 `enc.Encode(events)`，一万条只有一次写接缝，
// 「逐行进度」在这一档就是假的。改成每条一次 `Marshal`＋`Indent` 之后，每落一条都过一道
// `Sink.Write` 的 ctx 检查，取消的粒度从「整份」变成「一条」。
//
// **落盘字节与改动前逐字节相同**：改动前那一次是 `enc.SetIndent("", "  ")`，所以参照物就是
// `json.MarshalIndent(events, "", "  ")` 再加一个换行（闸门逐形状比过：nil／空非 nil／单条／多条）。
// 逐条这一侧用 `json.Indent(compact, "  ", "  ")`：`Indent` 不给**首行**加 prefix，所以元素首行由
// 循环补那两个空格（`"  "`，第二条起前面再多一个逗号与换行），元素内部缩进 prefix+indent 正好四格，
// 收尾"}"回到 prefix 那一层——与整片那一份逐格对齐。
// 两格边界条件照旧分开走，不许合并：nil 切片落 `null`、非 nil 零长落 `[]`——
// 本包的调用方（`startExport`）传的是 `make([]TraceEvent, 0, …)`，恒非 nil，但这一格由闸门钉住。
func ExportJSON(w io.Writer, events []TraceEvent, progress exportio.ProgressFunc) error {
	if events == nil {
		_, err := io.WriteString(w, "null\n")
		return err
	}
	if len(events) == 0 {
		_, err := io.WriteString(w, "[]\n")
		return err
	}
	if _, err := io.WriteString(w, "[\n"); err != nil {
		return err
	}
	for i, ev := range events {
		compact, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		var ind bytes.Buffer
		if err := json.Indent(&ind, compact, "  ", "  "); err != nil {
			return err
		}
		sep := "  "
		if i > 0 {
			sep = ",\n  "
		}
		if _, err := io.WriteString(w, sep+ind.String()); err != nil {
			return err
		}
		if progress != nil {
			progress(i + 1)
		}
	}
	_, err := io.WriteString(w, "\n]\n")
	return err
}

// ExportCSV writes a spreadsheet-friendly UTF-8 CSV with a fixed header.
//
// progress 排在每一**数据行**写出去之后（表头不算一行，与 SQL 结果导出同口径）。
func ExportCSV(w io.Writer, events []TraceEvent, progress exportio.ProgressFunc) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"序号", "时间戳", "事件类型", "状态", "耗时(ms)", "逻辑读", "SPID", "数据库", "客户端主机", "客户端应用", "SQL/错误"}); err != nil {
		return err
	}
	for i, ev := range events {
		row := []string{
			strconv.FormatInt(ev.Seq, 10), ev.Timestamp.Format("2006-01-02 15:04:05.000"), ev.EventClass,
			ev.Status, strconv.FormatFloat(ev.DurationMS, 'f', 3, 64), strconv.FormatInt(ev.Reads, 10),
			strconv.Itoa(ev.SPID), ev.Database, ev.Hostname, ev.App, eventText(ev),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
		if progress != nil {
			progress(i + 1)
		}
	}
	cw.Flush()
	return cw.Error()
}

// ExportTRC writes a simple line-oriented trace exchange format. It is not the
// legacy SQL Trace binary; the explicit text format is portable and can be
// imported by this tool without native profiler dependencies.
func ExportTRC(w io.Writer, events []TraceEvent, progress exportio.ProgressFunc) error {
	bw := bufio.NewWriter(w)
	if _, err := bw.WriteString("DBOPS-TRC/1\n"); err != nil {
		return err
	}
	for i, ev := range events {
		fields := []string{
			strconv.FormatInt(ev.Seq, 10), ev.Timestamp.Format(timeLayout), ev.EventClass,
			ev.Status, strconv.FormatFloat(ev.DurationMS, 'f', 3, 64), strconv.FormatInt(ev.Reads, 10),
			strconv.Itoa(ev.SPID), ev.Database, ev.Hostname, ev.App, eventText(ev),
		}
		for j := range fields {
			fields[j] = strings.ReplaceAll(strings.ReplaceAll(fields[j], "\\", "\\\\"), "\t", "\\t")
		}
		if _, err := bw.WriteString(strings.Join(fields, "\t") + "\n"); err != nil {
			return err
		}
		if progress != nil {
			progress(i + 1)
		}
	}
	return bw.Flush()
}

const timeLayout = "2006-01-02T15:04:05.999999999Z07:00"

func eventText(ev TraceEvent) string {
	if strings.TrimSpace(ev.Message) != "" {
		return fmt.Sprintf("%s | %s", ev.Message, ev.Statement)
	}
	return ev.Statement
}
