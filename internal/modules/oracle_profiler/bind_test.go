package oracle_profiler

import (
	"encoding/binary"
	"testing"
)

func TestExtractBindParametersWithoutTTCValueArea(t *testing.T) {
	sql := "select func_get_param(:p_param_id,:p_dept_id) from dual"
	got := extractBindParameters(sql, nil)
	want := ":p_param_id=<未解析>; :p_dept_id=<未解析>"
	if got != want {
		t.Fatalf("extractBindParameters() = %q, want %q", got, want)
	}
}

func TestExtractBindParametersKeepsRepeatedBindOccurrences(t *testing.T) {
	sql := "select :p_id from dual where :p_id is not null"
	got := extractBindParameters(sql, nil)
	want := ":p_id=<未解析>"
	if got != want {
		t.Fatalf("extractBindParameters() = %q, want %q", got, want)
	}
}

func TestScanBindOccurrencesIgnoresDateFormatAndComments(t *testing.T) {
	sql := "select * from t where created_at >= to_date('2026-08-27 15:00:40', 'yyyy-MM-dd HH24:mi:ss') and id=:P_ID -- :COMMENTED\n"
	got := scanBindOccurrences(sql)
	if len(got) != 1 || got[0].name != "P_ID" {
		t.Fatalf("scanBindOccurrences() = %#v, want only P_ID", got)
	}
}

func TestScanBindOccurrencesDetectsOutBind(t *testing.T) {
	got := scanBindOccurrences("begin :Result := SYS_CONTEXT('USERENV','CURRENT_SCHEMA'); end;")
	if len(got) != 1 || !got[0].out || got[0].name != "Result" {
		t.Fatalf("scanBindOccurrences() = %#v, want OUT Result", got)
	}
}

func TestScanBindOccurrencesDetectsSelectIntoOutBinds(t *testing.T) {
	got := scanBindOccurrences("begin select count(*) into :MaxCharLength, :MinCharLength from dual; end;")
	if len(got) != 2 || !got[0].out || !got[1].out {
		t.Fatalf("scanBindOccurrences() = %#v, want two INTO OUT binds", got)
	}
}

func TestUniqueBindOccurrencesCollapsesRepeatedNames(t *testing.T) {
	got := uniqueBindOccurrences(scanBindOccurrences("select :p_id from t where a=:p_id and b=:p_dept_id"))
	if len(got) != 2 || got[0].name != "p_id" || got[1].name != "p_dept_id" {
		t.Fatalf("uniqueBindOccurrences() = %#v", got)
	}
}

func TestParseTTCBindValuesTextEnvelope(t *testing.T) {
	var payload []byte
	for _, value := range []string{"123", "dept"} {
		var prefix [2]byte
		binary.BigEndian.PutUint16(prefix[:], uint16(len(value)))
		payload = append(payload, prefix[:]...)
		payload = append(payload, value...)
	}
	got := parseTTCBindValues(payload, 2)
	if len(got) != 2 || got[0] != "123" || got[1] != `"dept"` {
		t.Fatalf("parseTTCBindValues() = %#v", got)
	}
}
