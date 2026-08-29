package oracle_profiler

import (
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

func TestDecodeOracleTextGBK(t *testing.T) {
	want := "SELECT name FROM dict_number WHERE name='患者'"
	raw, _, err := transform.String(simplifiedchinese.GB18030.NewEncoder(), want)
	if err != nil {
		t.Fatalf("encode GB18030 sample: %v", err)
	}
	if got := decodeOracleText(raw); got != want {
		t.Fatalf("decodeOracleText() = %q, want %q", got, want)
	}
}

func TestDecodeOracleTextKeepsUTF8(t *testing.T) {
	want := "SELECT name FROM dict_number WHERE name='患者'"
	if got := decodeOracleText(want); got != want {
		t.Fatalf("decodeOracleText() changed valid UTF-8: %q", got)
	}
}

func TestParseTTCBindRecordsFromHIS6Shape(t *testing.T) {
	area := []byte{
		0x99, 0x00, 0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x07, 0x02, 's', 'a',
		0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x06, '7', '0', '0', '0', '0', '2',
		0x01, 0x00,
	}
	got := parseTTCBindRecords(area, 2)
	if len(got) != 2 || got[0] != `"sa"` || got[1] != "700002" {
		t.Fatalf("parseTTCBindRecords() = %#v", got)
	}
}

func TestExtractTTCBindParametersFromSQLPayload(t *testing.T) {
	sql := "select func_get_param(:p_param_id,:p_dept_id) from dual"
	payload := append([]byte("prefix "+sql), 0x00)
	payload = append(payload,
		0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x07, 0x02, 's', 'a',
		0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x06, '7', '0', '0', '0', '0', '2',
		0x01, 0x00,
	)
	want := `:p_param_id="sa"; :p_dept_id=700002`
	if got := extractTTCBindParameters(sql, payload); got != want {
		t.Fatalf("extractTTCBindParameters() = %q, want %q", got, want)
	}
}

func TestExtractTTCBindParametersWithMetadataBetweenBinds(t *testing.T) {
	sql := "select * from dict_file_function_button where file_name=:p_file_name and function_id=:p_function_id"
	payload := append([]byte("prefix "+sql), 0x00,
		0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x01, 0x00, 0x00, 0x00, 0x10,
		0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x07, 0x0b, 'i', 'c', 's', '.', 'h', 'i', 's', '.', 'd', 'l', 'l',
		0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x06, '7', '0', '0', '0', '0', '2',
	)
	want := `:p_file_name="ics.his.dll"; :p_function_id=700002`
	if got := extractTTCBindParameters(sql, payload); got != want {
		t.Fatalf("extractTTCBindParameters() = %q, want %q", got, want)
	}
}

func TestExtractTTCBindParametersKeepsPartialValues(t *testing.T) {
	sql := "select * from dict_file_function_button where file_name=:p_file_name and function_id=:p_function_id"
	payload := append([]byte("prefix "+sql), 0x00,
		0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x01, 0x00, 0x00, 0x00,
		0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x07, 0x0b, 'i', 'c', 's', '.', 'h', 'i', 's', '.', 'd', 'l', 'l',
	)
	got := extractTTCBindParameters(sql, payload)
	want := `:p_file_name="ics.his.dll"; :p_function_id=<未解析>`
	if got != want {
		t.Fatalf("extractTTCBindParameters() = %q, want %q", got, want)
	}
}

func TestExtractTTCBindParametersMarksOutBind(t *testing.T) {
	sql := "begin :Result := SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA'); end;"
	payload := append([]byte(sql), 0x00,
		0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x01, 0x00,
	)
	want := ":Result=<OUT参数，服务端返回值未解析>"
	if got := extractTTCBindParameters(sql, payload); got != want {
		t.Fatalf("extractTTCBindParameters() = %q, want %q", got, want)
	}
}

func TestProcedureCallTreatsLastBindAsOutCursor(t *testing.T) {
	sql := "begin proc_get_file(:p_user_id, :p_dept_id, :p_out_cur); end;"
	payload := append([]byte(sql), 0x00,
		0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x07, 0x04, 'u', 's', 'e', 'r',
		0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00,
		0x07, 0x06, '7', '0', '0', '0', '0', '2',
	)
	want := `:p_user_id="user"; :p_dept_id=700002; :p_out_cur=<OUT参数，服务端返回值未解析>`
	if got := extractTTCBindParameters(sql, payload); got != want {
		t.Fatalf("extractTTCBindParameters() = %q, want %q", got, want)
	}
}

func TestParseTTCBindRecordsSkipsMetadataBetweenInputBinds(t *testing.T) {
	marker := []byte{0x54, 0x03, 0x01, 0x00, 0x00, 0x00, 0x00}
	area := append([]byte{}, marker...)
	area = append(area, 0x01, 0x00, 0x02, 0x00, 0x00)
	area = append(area, marker...)
	area = append(area, 0x07, 0x04, 'd', 'a', 't', 'a')
	values := parseTTCBindRecords(area, 1)
	if len(values) != 1 || values[0] != `"data"` {
		t.Fatalf("parseTTCBindRecords() = %#v, want one data value", values)
	}
}
