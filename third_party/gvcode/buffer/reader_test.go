package buffer

import (
	"testing"
	"unicode/utf8"
)

func TestRuneOffset(t *testing.T) {
	src := NewTextSource()
	src.Insert(0, "hello,world.")
	if src.RuneOffset(12) != 12 {
		t.Fail()
	}

	src.Insert(12, "你好，世界")

	_, size := utf8.DecodeRuneInString("你好，世界")
	t.Log(size)
	if src.RuneOffset(13) != 15 {
		t.Fail()
	}
}

func TestReadAt(t *testing.T) {
	src := NewTextSource()
	src.Insert(0, "hello,world.")

	if src.Len() != 12 {
		t.Fail()
	}

	buf := make([]byte, 5)
	n, err := src.ReadAt(buf, 0)
	if err != nil {
		t.Fail()
	}

	if n != 5 || string(buf) != "hello" {
		t.Fail()
	}

	content := src.Text(buf)
	if string(content) != "hello,world." {
		t.Fail()
	}
}

func TestReadLineUsesOffsetBeforeTargetLine(t *testing.T) {
	src := NewTextSource()
	src.Insert(0, "first\n第二行\nthird")

	cases := []struct {
		line int
		text string
		off  int
	}{
		{line: 0, text: "first\n", off: 0},
		{line: 1, text: "第二行\n", off: 6},
		{line: 2, text: "third", off: 10},
	}
	for _, tc := range cases {
		got, off, err := src.ReadLine(tc.line)
		if err != nil {
			t.Fatalf("ReadLine(%d) returned error: %v", tc.line, err)
		}
		if string(got) != tc.text || off != tc.off {
			t.Errorf("ReadLine(%d) = (%q, %d), want (%q, %d)", tc.line, got, off, tc.text, tc.off)
		}
	}
}
