package textformat

import (
	"strings"
	"testing"
)

// ---------- 类型探测 ----------

func TestDetectKind(t *testing.T) {
	cases := []struct {
		text string
		want Kind
	}{
		{"<root><a/></root>", XML},
		{"  \n <!-- c --> <a/>", XML},
		{`{"k":1}`, JSON},
		{"[1,2,3]", JSON},
		{"\t {\"k\":1}", JSON},
		{"SELECT 1", SQL},
		{"", SQL},
		{"   ", SQL},
	}
	for _, c := range cases {
		if got := DetectKind(c.text); got != c.want {
			t.Fatalf("DetectKind(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

// ---------- SQL 美化 ----------

func TestFormatSQLBasicSelect(t *testing.T) {
	in := "select a,b from t where x=1 and y=2 order by a desc"
	got := FormatSQL(in, SQLDialectGeneric)
	want := "SELECT a,\n  b\nFROM t\nWHERE x = 1\n  AND y = 2\nORDER BY a DESC"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFormatSQLPreservesStringCase(t *testing.T) {
	in := "select 'select From where' as tag from t"
	got := FormatSQL(in, SQLDialectGeneric)
	if !strings.Contains(got, "'select From where'") {
		t.Fatalf("字符串字面量被改写: %s", got)
	}
	if !strings.Contains(got, "SELECT") || !strings.Contains(got, "FROM") {
		t.Fatalf("关键字未大写: %s", got)
	}
}

func TestFormatSQLCommentUntouched(t *testing.T) {
	in := "select 1 -- select from where\nfrom t"
	got := FormatSQL(in, SQLDialectGeneric)
	if !strings.Contains(got, "-- select from where") {
		t.Fatalf("注释被改写: %q", got)
	}
}

func TestFormatSQLEmpty(t *testing.T) {
	if got := FormatSQL("   ", SQLDialectGeneric); got != "" {
		t.Fatalf("empty => %q", got)
	}
}

// ---------- JSON 格式化 ----------

func TestFormatJSONValidPretty(t *testing.T) {
	out, err := FormatJSON(`{"b":1,"a":[1,2]}`, "  ")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	want := "{\n  \"b\": 1,\n  \"a\": [\n    1,\n    2\n  ]\n}"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestFormatJSONInvalid(t *testing.T) {
	if _, err := FormatJSON("{not-json", "  "); err == nil {
		t.Fatal("非法 JSON 应返回错误")
	}
	if _, err := FormatJSON("   ", "  "); err == nil {
		t.Fatal("空内容应返回错误")
	}
}

// ---------- 统一入口 ----------

func TestFormatAutoDetects(t *testing.T) {
	out, used, err := Format(Auto, `{"a":1}`, "  ")
	if err != nil || used != JSON || !strings.Contains(out, "\"a\": 1") {
		t.Fatalf("auto json: out=%q used=%v err=%v", out, used, err)
	}
	out, used, err = Format(Auto, "<r><a>1</a></r>", "  ")
	if err != nil || used != XML || !strings.Contains(out, "<a>1</a>") {
		t.Fatalf("auto xml: out=%q used=%v err=%v", out, used, err)
	}
	out, used, err = Format(Auto, "select 1", "  ")
	if err != nil || used != SQL || !strings.Contains(out, "SELECT") {
		t.Fatalf("auto sql: out=%q used=%v err=%v", out, used, err)
	}
}

func TestFormatJSONErrorHasLine(t *testing.T) {
	_, _, err := Format(JSON, "{\n  \"a\": oops\n}", "  ")
	if err == nil {
		t.Fatal("非法 JSON 应报错")
	}
	if !strings.Contains(err.Error(), "第") {
		t.Fatalf("应带行号: %v", err)
	}
}

func TestFormatEmpty(t *testing.T) {
	if _, _, err := Format(Auto, "   ", "  "); err == nil {
		t.Fatal("空内容应报错")
	}
}
