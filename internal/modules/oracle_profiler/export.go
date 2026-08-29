package oracle_profiler

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

func ExportJSON(w io.Writer, events []TraceEvent) error { return json.NewEncoder(w).Encode(events) }

func ExportCSV(w io.Writer, events []TraceEvent) error {
	c := csv.NewWriter(w)
	if err := c.Write([]string{"序号", "时间", "事件", "状态", "耗时(ms)", "CPU(ms)", "逻辑读", "SID", "SERIAL#", "SQL_ID", "用户名", "程序", "等待事件", "SQL", "Bind参数"}); err != nil {
		return err
	}
	for _, e := range events {
		if err := c.Write([]string{strconv.FormatInt(e.Seq, 10), e.Timestamp.Format("2006-01-02 15:04:05.000"), e.EventClass, e.Status, fmt.Sprintf("%.1f", e.DurationMS), fmt.Sprintf("%.1f", e.CPUMS), strconv.FormatInt(e.Reads, 10), strconv.Itoa(e.SID), strconv.Itoa(e.Serial), e.SQLID, e.Username, e.Program, e.WaitEvent, e.SQLText, e.Parameters}); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

// ExportTRC writes a portable line-oriented trace file. It intentionally does
// not pretend to be Oracle's binary trace format; it is safe to exchange and
// re-import without an Oracle Client installation.
func ExportTRC(w io.Writer, events []TraceEvent) error {
	b := bufio.NewWriter(w)
	if _, err := b.WriteString("DBOPS-ORACLE-TRC/1\n"); err != nil {
		return err
	}
	for _, e := range events {
		fields := []string{e.Timestamp.Format(time.RFC3339Nano), e.EventClass, e.Status,
			strconv.Itoa(e.InstID), strconv.Itoa(e.SID), strconv.Itoa(e.Serial), e.SQLID,
			e.Username, e.Program, e.WaitEvent, e.SQLText, e.Parameters}
		for i := range fields {
			fields[i] = strings.ReplaceAll(strings.ReplaceAll(fields[i], "\\", "\\\\"), "\t", "\\t")
		}
		if _, err := b.WriteString(strings.Join(fields, "\t") + "\n"); err != nil {
			return err
		}
	}
	return b.Flush()
}
