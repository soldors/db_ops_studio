package textformat

import (
	"strings"
	"testing"
)

func TestFormatXMLBasicIndent(t *testing.T) {
	out, err := FormatXML("<root><a>1</a><b/><c t=\"x\"/></root>", "  ")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	want := strings.Join([]string{
		"<root>",
		"  <a>1</a>",
		"  <b/>",
		`  <c t="x"/>`,
		"</root>",
	}, "\n")
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestFormatXMLPreservesCommentsAndPI(t *testing.T) {
	in := "<?xml version=\"1.0\"?><!-- note --><root><!-- inner --><a>1</a></root>"
	out, err := FormatXML(in, "  ")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	for _, frag := range []string{
		`<?xml version="1.0"?>`,
		"<!-- note -->",
		"  <!-- inner -->",
		"  <a>1</a>",
	} {
		if !strings.Contains(out, frag) {
			t.Fatalf("missing %q in:\n%s", frag, out)
		}
	}
}

func TestFormatXMLCDATAVerbatim(t *testing.T) {
	in := "<r><data><![CDATA[  <not-a-tag> & raw ]]></data></r>"
	out, err := FormatXML(in, "  ")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !strings.Contains(out, "<![CDATA[  <not-a-tag> & raw ]]>") {
		t.Fatalf("CDATA altered:\n%s", out)
	}
}

func TestFormatXMLMultilineReindent(t *testing.T) {
	in := "<config>\n    <server>\n            <host>db01</host>\n    </server>\n</config>"
	out, err := FormatXML(in, "  ")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	want := strings.Join([]string{
		"<config>",
		"  <server>",
		"    <host>db01</host>",
		"  </server>",
		"</config>",
	}, "\n")
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestFormatXMLInvalidReportsLine(t *testing.T) {
	in := "<root>\n<a></root>\n<b>\n</c>"
	_, err := FormatXML(in, "  ")
	if err == nil {
		t.Fatal("非法 XML 应返回错误")
	}
	if !strings.Contains(err.Error(), "第") {
		t.Fatalf("错误应包含行号: %v", err)
	}
}

func TestFormatXMLAttributeFolding(t *testing.T) {
	in := `<connection host="prod-db-01.internal.corp.local" port="1433" database="ERP_MAIN" user="svc_erp_readwrite" app="DBOpsStudio2026" failoverPartner="prod-db-02.internal.corp.local" encrypt="true"/>`
	out, err := FormatXML(in, "  ")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	lines := strings.Split(out, "\n")
	if len(lines) < 5 {
		t.Fatalf("长属性应折行:\n%s", out)
	}
	for _, attr := range []string{`host="prod-db-01.internal.corp.local"`, `port="1433"`, `encrypt="true"`} {
		found := false
		for _, l := range lines {
			if strings.Contains(l, attr) {
				found = true
			}
		}
		if !found {
			t.Fatalf("属性丢失 %q:\n%s", attr, out)
		}
	}
	if !strings.HasSuffix(out, "/>") {
		t.Fatalf("自闭合应保留:\n%s", out)
	}
}

func TestFormatXMLMixedContentKeepsText(t *testing.T) {
	in := "<p>hello <b>world</b> tail</p>"
	out, err := FormatXML(in, "  ")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	for _, frag := range []string{"hello", "<b>world</b>", "tail"} {
		if !strings.Contains(out, frag) {
			t.Fatalf("mixed content 丢文本 %q:\n%s", frag, out)
		}
	}
}

func TestFormatXMLEmptyPairStaysInline(t *testing.T) {
	in := "<root><a></a><b>1</b></root>"
	out, err := FormatXML(in, "  ")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	want := strings.Join([]string{
		"<root>",
		"  <a></a>",
		"  <b>1</b>",
		"</root>",
	}, "\n")
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}
