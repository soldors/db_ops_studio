package mssql_profiler

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ExportJSON writes a stable machine-readable event dump.
func ExportJSON(w io.Writer, events []TraceEvent) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(events)
}

// ExportCSV writes a spreadsheet-friendly UTF-8 CSV with a fixed header.
func ExportCSV(w io.Writer, events []TraceEvent) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"序号", "时间戳", "事件类型", "状态", "耗时(ms)", "逻辑读", "SPID", "数据库", "客户端主机", "客户端应用", "SQL/错误"}); err != nil {
		return err
	}
	for _, ev := range events {
		row := []string{
			strconv.FormatInt(ev.Seq, 10), ev.Timestamp.Format("2006-01-02 15:04:05.000"), ev.EventClass,
			ev.Status, strconv.FormatFloat(ev.DurationMS, 'f', 3, 64), strconv.FormatInt(ev.Reads, 10),
			strconv.Itoa(ev.SPID), ev.Database, ev.Hostname, ev.App, eventText(ev),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ExportTRC writes a simple line-oriented trace exchange format. It is not the
// legacy SQL Trace binary; the explicit text format is portable and can be
// imported by this tool without native profiler dependencies.
func ExportTRC(w io.Writer, events []TraceEvent) error {
	bw := bufio.NewWriter(w)
	if _, err := bw.WriteString("DBOPS-TRC/1\n"); err != nil {
		return err
	}
	for _, ev := range events {
		fields := []string{
			strconv.FormatInt(ev.Seq, 10), ev.Timestamp.Format(timeLayout), ev.EventClass,
			ev.Status, strconv.FormatFloat(ev.DurationMS, 'f', 3, 64), strconv.FormatInt(ev.Reads, 10),
			strconv.Itoa(ev.SPID), ev.Database, ev.Hostname, ev.App, eventText(ev),
		}
		for i := range fields {
			fields[i] = strings.ReplaceAll(strings.ReplaceAll(fields[i], "\\", "\\\\"), "\t", "\\t")
		}
		if _, err := bw.WriteString(strings.Join(fields, "\t") + "\n"); err != nil {
			return err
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
