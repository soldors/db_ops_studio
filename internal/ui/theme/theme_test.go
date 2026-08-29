package theme

import (
	"testing"

	"gioui.org/font"
)

func TestCurrentUIFontUsesNormalRegularStyle(t *testing.T) {
	f := CurrentUIFont()
	if f.Typeface == "" {
		t.Fatal("UI typeface is empty")
	}
	if f.Style != font.Regular {
		t.Fatalf("UI font style = %v, want Regular", f.Style)
	}
	if f.Weight != font.Normal {
		t.Fatalf("UI font weight = %v, want Normal", f.Weight)
	}
}

func TestNewThemeUsesCurrentUIFontTypeface(t *testing.T) {
	th := New()
	if th.Face != CurrentUIFont().Typeface {
		t.Fatalf("theme face = %q, want %q", th.Face, CurrentUIFont().Typeface)
	}
}
