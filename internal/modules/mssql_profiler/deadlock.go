package mssql_profiler

import (
	"encoding/xml"
	"strings"
)

// DeadlockNode 是死锁关系图中的进程卡片。
type DeadlockNode struct {
	ID           string
	ProcessID    string
	IsVictim     bool
	WaitResource string
	LoginName    string
	HostName     string
	Database     string
	Statement    string
}

// DeadlockEdge 是锁等待实线箭头（Blocker -> Waiter）。
type DeadlockEdge struct {
	From string
	To   string
}

// DeadlockGraph 是解析后的死锁关系图。
type DeadlockGraph struct {
	Nodes []DeadlockNode
	Edges []DeadlockEdge
}

type deadlockXML struct {
	VictimList struct {
		Victims []struct {
			ID string `xml:"id,attr"`
		} `xml:"victimProcess"`
	} `xml:"victim-list"`
	ProcessList struct {
		Processes []struct {
			ID             string `xml:"id,attr"`
			SPID           string `xml:"spid,attr"`
			WaitResource   string `xml:"waitresource,attr"`
			LoginName      string `xml:"loginname,attr"`
			HostName       string `xml:"hostname,attr"`
			IsolationLevel string `xml:"isolationlevel,attr"`
			InputBuf       string `xml:"inputbuf"`
		} `xml:"process"`
	} `xml:"process-list"`
	ResourceList struct {
		OwnerList []struct {
			Owners []struct {
				Mode    string `xml:"mode,attr"`
				OwnerID string `xml:"owner,attr"` // 指向 process id
			} `xml:"owner"`
		} `xml:"owner-list"`
		WaiterList []struct {
			Waiters []struct {
				Mode     string `xml:"mode,attr"`
				WaiterID string `xml:"waiter,attr"` // 指向 process id
			} `xml:"waiter"`
		} `xml:"waiter-list"`
	} `xml:"resource-list"`
}

// ParseDeadlockReport 解析 xml_deadlock_report 字段，提取 Victim/Survivor 节点。
func ParseDeadlockReport(report string) (*DeadlockGraph, error) {
	start := strings.Index(report, "<deadlock>")
	if start < 0 {
		start = 0
	}
	var dx deadlockXML
	if err := xml.Unmarshal([]byte(report[start:]), &dx); err != nil {
		return nil, err
	}

	victims := make(map[string]bool, len(dx.VictimList.Victims))
	for _, v := range dx.VictimList.Victims {
		victims[v.ID] = true
	}

	g := &DeadlockGraph{}
	for _, p := range dx.ProcessList.Processes {
		g.Nodes = append(g.Nodes, DeadlockNode{
			ID:           p.ID,
			ProcessID:    p.SPID,
			IsVictim:     victims[p.ID],
			WaitResource: p.WaitResource,
			LoginName:    p.LoginName,
			HostName:     p.HostName,
			Database:     "",
			Statement:    strings.TrimSpace(p.InputBuf),
		})
	}

	for _, rl := range dx.ResourceList.OwnerList {
		for _, r := range rl.Owners {
			for _, wl := range dx.ResourceList.WaiterList {
				for _, w := range wl.Waiters {
					if r.OwnerID != "" && w.WaiterID != "" {
						g.Edges = append(g.Edges, DeadlockEdge{From: r.OwnerID, To: w.WaiterID})
					}
				}
			}
		}
	}
	return g, nil
}

// SampleDeadlockReport 返回用于 UI 联调的最小死锁 XML。
func SampleDeadlockReport() string {
	return `<deadlock>
  <victim-list><victimProcess id="process1"/></victim-list>
  <process-list>
    <process id="process1" spid="89" waitresource="KEY: 7:72057594045202432" loginname="ReportWorkerJob" hostname="APP-02"/>
    <process id="process2" spid="54" waitresource="" loginname="OrderSyncService" hostname="APP-01"/>
  </process-list>
  <resource-list>
    <owner-list><owner owner="process2" mode="X"/></owner-list>
    <waiter-list><waiter waiter="process1" mode="S"/></waiter-list>
  </resource-list>
</deadlock>`
}
