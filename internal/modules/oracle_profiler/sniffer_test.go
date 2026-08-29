package oracle_profiler

import (
	"testing"
	"time"
)

func TestTCPReassemblerAdvancesSequence(t *testing.T) {
	events := make(chan TraceEvent, 4)
	s := &Sniffer{
		cfg:     SnifferConfig{ServerPort: 1521, Events: events},
		parsers: make(map[tcpStreamKey]*tnsParser),
	}
	r := newTCPReassembler(s)
	key := tcpStreamKey{src: "192.0.2.10", sport: 49152, dst: "192.0.2.20", dport: 1521}

	packet := tnsDataPacket("SELECT * FROM HIS_PATIENT WHERE ID = 100")
	r.feed(key, 1000, packet[:len(packet)/2])
	r.feed(key, 1000+uint32(len(packet)/2), packet[len(packet)/2:])
	s.flowResponse(tcpStreamKey{src: key.dst, sport: key.dport, dst: key.src, dport: key.sport})

	select {
	case ev := <-events:
		if ev.SQLText == "" {
			t.Fatal("captured SQL is empty")
		}
	case <-time.After(time.Second):
		t.Fatal("reassembler did not deliver the complete TNS packet")
	}

	select {
	case ev := <-events:
		t.Fatalf("unexpected duplicate event: %q", ev.SQLText)
	default:
	}
}
