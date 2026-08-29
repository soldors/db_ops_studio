package home

import (
	"image"
	"testing"

	"gioui.org/io/input"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

func newHomeTest(t *testing.T) (*View, *input.Router, func()) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	var r input.Router
	gtx := gio.Context{Ops: new(op.Ops), Source: r.Source(), Metric: unit.Metric{}}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, theme.New())
		r.Frame(gtx.Ops)
	}
	return v, &r, frame
}

func TestLayoutDashboardWithProfiles(t *testing.T) {
	config.SetProfiles([]config.ConnectionProfile{{ID: "p1", Name: "核心-账务库", Type: config.ProfileMSSQL}, {ID: "p2", Name: "Oracle-账务", Type: config.ProfileOracle}})
	v, _, frame := newHomeTest(t)
	frame()
	if got := v.StatusText(); got != "工作台 | 连接资产 2 个 · 已连接会话 0 个" {
		t.Fatalf("StatusText() = %q", got)
	}
}

func TestLayoutDashboardWithoutProfiles(t *testing.T) {
	config.SetProfiles(nil)
	v, _, frame := newHomeTest(t)
	frame()
	if got := v.StatusText(); got == "" {
		t.Fatal("empty dashboard status")
	}
}
