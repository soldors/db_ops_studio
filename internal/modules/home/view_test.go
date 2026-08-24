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

// newHomeTest 搭建带输入路由的视图测试环境（%APPDATA% 重定向）。
func newHomeTest(t *testing.T) (*View, *input.Router, func()) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()

	var r input.Router
	gtx := gio.Context{
		Ops:    new(op.Ops),
		Source: r.Source(),
		Metric: unit.Metric{},
	}
	frame := func() {
		gtx.Reset()
		gtx.Constraints = gio.Exact(image.Pt(1180, 760))
		v.Layout(gtx, theme.New())
		r.Frame(gtx.Ops)
	}
	return v, &r, frame
}

// TestLayoutWithProfilesRendersCards 有资产时应渲染连接卡片（不 panic、非空状态）。
func TestLayoutWithProfilesRendersCards(t *testing.T) {
	config.SetProfiles([]config.ConnectionProfile{
		{ID: "p1", Name: "核心-账务库", Type: config.ProfileMSSQL, Host: "127.0.0.1", Port: 1433, Database: "ERP"},
		{ID: "p2", Name: "Oracle-账务", Type: config.ProfileOracle, User: "scott", Service: "ORCL"},
	})
	v, _, frame := newHomeTest(t)
	frame() // 不 panic 即通过
	if len(v.cardClicks) != 2 {
		t.Fatalf("卡片点击器数量 = %d, want 2", len(v.cardClicks))
	}
}

// TestLayoutEmptyStateWhenNoProfiles 无资产时渲染空状态引导。
func TestLayoutEmptyStateWhenNoProfiles(t *testing.T) {
	config.SetProfiles(nil)
	v, _, frame := newHomeTest(t)
	frame()
	if len(v.cardClicks) != 0 {
		t.Fatalf("空状态不应有卡片点击器: %d", len(v.cardClicks))
	}
}

// TestFavoriteTogglePersists 收藏切换应写盘并更新缓存。
func TestFavoriteTogglePersists(t *testing.T) {
	config.SetProfiles([]config.ConnectionProfile{
		{ID: "p1", Name: "核心-账务库", Type: config.ProfileMSSQL},
	})
	v, _, frame := newHomeTest(t)
	frame()

	if v.favs.IsFavorite("p1") {
		t.Fatal("初始不应已收藏")
	}
	v.favs = v.favs.ToggleFavorite("p1")
	if err := config.SaveAppSettings(v.favs); err != nil {
		t.Fatalf("save: %v", err)
	}
	frame()

	loaded := config.LoadAppSettings()
	if !loaded.IsFavorite("p1") {
		t.Fatal("收藏未持久化")
	}
	// 再切一次应取消收藏。
	loaded = loaded.ToggleFavorite("p1")
	if err := config.SaveAppSettings(loaded); err != nil {
		t.Fatalf("save: %v", err)
	}
	if config.LoadAppSettings().IsFavorite("p1") {
		t.Fatal("二次切换后仍为收藏")
	}
}
