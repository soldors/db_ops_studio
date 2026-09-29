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

	"db_ops_studio/internal/exportio"
)

// ExportJSON writes the compact event dump（与 SQL 跟踪那一家同一条改造：§6.27 口径 ③）。
//
// 逐条流式，落盘字节与改动前那一次整片 `Encode` **逐字节相同**（闸门按档比：nil／空非 nil／单条／多条）。
// 本包的调用方传的是页面里那份 `v.Events`，从没捕获过时是 **nil** ⇒ 今天落 `null`、点过「清空」之后是
// `v.Events[:0]`（非 nil 零长，见 `Clear.OnClick`）⇒ 落 `[]`。两格是两种读数，改造时不许合并。
func ExportJSON(w io.Writer, events []TraceEvent, progress exportio.ProgressFunc) error {
	if events == nil {
		_, err := io.WriteString(w, "null\n")
		return err
	}
	if _, err := io.WriteString(w, "["); err != nil {
		return err
	}
	for i, ev := range events {
		compact, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		sep := ""
		if i > 0 {
			sep = ","
		}
		if _, err := io.WriteString(w, sep+string(compact)); err != nil {
			return err
		}
		if progress != nil {
			progress(i + 1)
		}
	}
	_, err := io.WriteString(w, "]\n")
	return err
}

func ExportCSV(w io.Writer, events []TraceEvent, progress exportio.ProgressFunc) error {
	c := csv.NewWriter(w)
	if err := c.Write([]string{"序号", "时间", "事件", "状态", "耗时(ms)", "CPU(ms)", "逻辑读", "SID", "SERIAL#", "SQL_ID", "用户名", "程序", "等待事件", "SQL", "Bind参数"}); err != nil {
		return err
	}
	for i, e := range events {
		if err := c.Write([]string{strconv.FormatInt(e.Seq, 10), e.Timestamp.Format("2006-01-02 15:04:05.000"), e.EventClass, e.Status, fmt.Sprintf("%.1f", e.DurationMS), fmt.Sprintf("%.1f", e.CPUMS), strconv.FormatInt(e.Reads, 10), strconv.Itoa(e.SID), strconv.Itoa(e.Serial), e.SQLID, e.Username, e.Program, e.WaitEvent, e.SQLText, e.Parameters}); err != nil {
			return err
		}
		if progress != nil {
			progress(i + 1)
		}
	}
	c.Flush()
	return c.Error()
}

// ExportTRC writes a portable line-oriented trace file. It intentionally does
// not pretend to be Oracle's binary trace format; it is safe to exchange and
// re-import without an Oracle Client installation.
func ExportTRC(w io.Writer, events []TraceEvent, progress exportio.ProgressFunc) error {
	b := bufio.NewWriter(w)
	if _, err := b.WriteString("DBOPS-ORACLE-TRC/1\n"); err != nil {
		return err
	}
	for i, e := range events {
		fields := []string{e.Timestamp.Format(time.RFC3339Nano), e.EventClass, e.Status,
			strconv.Itoa(e.InstID), strconv.Itoa(e.SID), strconv.Itoa(e.Serial), e.SQLID,
			e.Username, e.Program, e.WaitEvent, e.SQLText, e.Parameters}
		for j := range fields {
			fields[j] = strings.ReplaceAll(strings.ReplaceAll(fields[j], "\\", "\\\\"), "\t", "\\t")
		}
		if _, err := b.WriteString(strings.Join(fields, "\t") + "\n"); err != nil {
			return err
		}
		if progress != nil {
			progress(i + 1)
		}
	}
	return b.Flush()
}
