package oracle_profiler

import (
	"os"
	"strings"
	"testing"
)

func TestNormalizeMachine(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"PC-01", "pc-01"},
		{" PC-01 ", "pc-01"},
		{"[PC-01]", "pc-01"},
		// OCI 类客户端最常见的 DOMAIN\machine 形态：必须取主机主体，
		// 而不是域名（回归：WORKGROUP\PC-01 曾被归一化成 "workgroup"）。
		{"WORKGROUP\\PC-01", "pc-01"},
		{"CORP.HOSPITAL.LOCAL\\PC01", "pc01"},
		{"\\\\PC-01", "pc-01"},
		{"his_user@PC-01", "pc-01"},
		{"PC-01.corp.local", "pc-01.corp.local"},
		{"PC-01.", "pc-01"},
		{"192.168.1.50", "192.168.1.50"},
		{"PC-01:1521", "pc-01"},
	}
	for _, c := range cases {
		if got := normalizeMachine(c.in); got != c.want {
			t.Errorf("normalizeMachine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSameMachineVariants(t *testing.T) {
	host := "PC-01"
	variants := []string{
		"PC-01",
		"WORKGROUP\\PC-01",
		"pc-01.corp.local",
		"his@PC-01",
		`\\PC-01`,
	}
	for _, v := range variants {
		if !sameMachine(v, host) {
			t.Errorf("sameMachine(%q, %q) = false, want true", v, host)
		}
	}
	if sameMachine("", host) {
		t.Error("empty machine must never match")
	}
	if sameMachine("OTHER-PC", host) {
		t.Error("unrelated machine must not match")
	}
}

// TestLocalOnlyFilterKeepsLocalProgramSessions 锁定核心场景：
// 「本机」勾选时，HIS6.exe 这类本机程序（MACHINE 为 DOMAIN\host 形态）
// 的会话必须可见；远端机器被过滤；无 MACHINE 的 SQL 缓存行保持可见。
func TestLocalOnlyFilterKeepsLocalProgramSessions(t *testing.T) {
	f := FilterState{LocalOnly: true, LocalMachine: "PC-01", LocalMachines: []string{"PC-01"}}

	local := TraceEvent{Program: "HIS6.exe", Machine: `WORKGROUP\PC-01`, Status: "ACTIVE"}
	if !f.Match(local) {
		t.Fatal("domain-prefixed local machine (HIS6.exe) must pass the 本机 filter")
	}

	remote := TraceEvent{Program: "sqlplus.exe", Machine: "REMOTE-APP-SRV", Status: "ACTIVE"}
	if f.Match(remote) {
		t.Fatal("remote machine rows must be filtered when 本机 is on")
	}

	cacheOnly := TraceEvent{Program: "HIS6.exe", Machine: "", Status: "COMPLETED"}
	if !f.Match(cacheOnly) {
		t.Fatal("empty-machine (GV$SQL cache) rows must stay visible")
	}
}

func TestLocalMachineAliasesContainHostname(t *testing.T) {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		t.Skip("hostname unavailable")
	}
	aliases := localMachineAliases(host)
	want := strings.ToLower(strings.TrimSpace(host))
	for _, alias := range aliases {
		if alias == want {
			return
		}
	}
	t.Fatalf("localMachineAliases(%q) = %v, missing the hostname itself", host, aliases)
}

// TestSessionVisibilityLimited 锁定「目录权限缺失」判定阈值：
// GV$SESSION 零行且 GV$SQL 缓存可观时才告警，避免夜间空库误报。
func TestSessionVisibilityLimited(t *testing.T) {
	cases := []struct {
		primary, recent int
		want            bool
	}{
		{0, 0, false},
		{0, 5, false},
		{0, 21, true},
		{0, 806, true},
		{1, 806, false},
		{50, 0, false},
	}
	for _, c := range cases {
		if got := sessionVisibilityLimited(c.primary, c.recent); got != c.want {
			t.Errorf("sessionVisibilityLimited(%d, %d) = %t, want %t", c.primary, c.recent, got, c.want)
		}
	}
}
