package oracle_profiler

import (
	"net"
	"strconv"
	"strings"
)

type FilterState struct {
	Search        string
	LocalOnly     bool
	LocalMachine  string
	LocalMachines []string
	Username      string
	Machine       string
	Program       string
	Service       string
	SQLID         string
	OnlyActive    bool
	OnlyBlocked   bool
	SlowSeconds   float64
}

func (f FilterState) Match(ev TraceEvent) bool {
	contains := func(value, needle string) bool {
		return needle == "" || strings.Contains(strings.ToLower(value), strings.ToLower(strings.TrimSpace(needle)))
	}
	if !contains(ev.Username, f.Username) || !contains(ev.Machine, f.Machine) || !contains(ev.Program, f.Program) || !contains(ev.Service, f.Service) || !contains(ev.SQLID, f.SQLID) {
		return false
	}
	if f.LocalOnly && !sameMachineAny(ev.Machine, f.LocalMachines) {
		// Completed statements read from GV$SQL no longer have a live
		// GV$SESSION row, so MACHINE is empty. Keep these rows visible: they
		// are otherwise impossible to attribute after the session goes idle.
		if strings.TrimSpace(ev.Machine) != "" {
			return false
		}
	}
	if f.OnlyActive && !strings.EqualFold(ev.Status, "ACTIVE") && !strings.EqualFold(ev.Status, "BLOCKED") {
		return false
	}
	if f.OnlyBlocked && ev.BlockingSID == 0 {
		return false
	}
	if f.SlowSeconds > 0 && ev.DurationMS < f.SlowSeconds*1000 {
		return false
	}
	if q := strings.TrimSpace(strings.ToLower(f.Search)); q != "" {
		all := strings.Join([]string{ev.SQLText, ev.Parameters, ev.SQLID, ev.Username, ev.Machine, ev.Program, ev.Service, ev.WaitEvent, ev.Status, strconv.Itoa(ev.SID)}, " ")
		if !strings.Contains(strings.ToLower(all), q) {
			return false
		}
	}
	return true
}

func sameMachine(value, host string) bool {
	value = normalizeMachine(value)
	host = normalizeMachine(host)
	if value == "" || host == "" {
		return false
	}
	if value == host {
		return true
	}
	// Oracle may expose a FQDN while os.Hostname returns the short name.
	return strings.TrimSuffix(value, ".") == strings.TrimSuffix(host, ".") ||
		strings.SplitN(value, ".", 2)[0] == strings.SplitN(host, ".", 2)[0]
}

func normalizeMachine(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.Trim(value, "[]")
	// UNC 前缀（\\host\...）：先剥掉开头两个反斜杠，否则下面会截出空串。
	value = strings.TrimPrefix(value, `\\`)
	// DOMAIN\host、user@host、路径样式：保留最后一个分隔符之后的主机主体。
	// 旧实现取分隔符之前的部分，导致 WORKGROUP\PC-01 被归一化成
	// "workgroup"，与本机别名永远不相等，「本机」过滤因此看不到
	// 本机程序（如 HIS6.exe）的会话。
	if idx := strings.LastIndexAny(value, `\@/`); idx >= 0 {
		value = value[idx+1:]
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	} else if colon := strings.LastIndexByte(value, ':'); colon > 0 && strings.Count(value, ":") == 1 {
		value = value[:colon]
	}
	return strings.TrimSuffix(strings.TrimSpace(value), ".")
}

func sameMachineAny(value string, hosts []string) bool {
	if strings.TrimSpace(value) == "" {
		return false
	}
	for _, host := range hosts {
		if sameMachine(value, host) {
			return true
		}
	}
	return false
}

func localMachineAliases(host string) []string {
	seen := make(map[string]struct{})
	add := func(value string) {
		value = strings.TrimSpace(strings.ToLower(value))
		if value != "" {
			seen[value] = struct{}{}
		}
	}
	add(host)
	if fqdn, err := net.LookupHost(host); err == nil {
		for _, value := range fqdn {
			add(value)
		}
	}
	if interfaces, err := net.Interfaces(); err == nil {
		for _, iface := range interfaces {
			if iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addresses, _ := iface.Addrs()
			for _, address := range addresses {
				text := address.String()
				if hostPart, _, err := net.SplitHostPort(text); err == nil {
					text = hostPart
				} else if slash := strings.IndexByte(text, '/'); slash >= 0 {
					text = text[:slash]
				}
				add(text)
			}
		}
	}
	aliases := make([]string, 0, len(seen))
	for value := range seen {
		aliases = append(aliases, value)
	}
	return aliases
}

func eventStatus(ev TraceEvent) (string, string) {
	if ev.BlockingSID != 0 || strings.EqualFold(ev.Status, "BLOCKED") {
		return "BLOCKED", "error"
	}
	if ev.DurationMS >= 1000 {
		return "SLOW", "warning"
	}
	if strings.EqualFold(ev.Status, "ACTIVE") {
		return "ACTIVE", "success"
	}
	return ev.Status, "info"
}
