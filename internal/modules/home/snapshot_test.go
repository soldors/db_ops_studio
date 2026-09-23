package home

import (
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// 这一组闸门盯的是「工作台只画真拿得到的数」这条口径的底层排序/计数/取值规则。
// 数字本身由 layout.Shell 折好喂进来，所以这里全部用手工构造的输入。

func TestAssetOrderPutsFavoritesFirst(t *testing.T) {
	cards := []AssetCard{
		{Name: "zeta", Engine: "SSH"},
		{Name: "核心-账务库", Engine: "MSSQL"},
		{Name: "别名-收藏", Engine: "API", Favorite: true},
		{Name: "alpha", Engine: "MSSQL"},
	}
	got := assetOrder(cards)
	if got[0].Name != "别名-收藏" {
		t.Fatalf("收藏的资产没有置顶：%v", names(got))
	}
	// 非收藏部分先按引擎再按名字：API < MSSQL < SSH 是引擎字典序，不是类型枚举序。
	want := []string{"别名-收藏", "alpha", "核心-账务库", "zeta"}
	for i, w := range want {
		if got[i].Name != w {
			t.Fatalf("排序第 %d 位 = %q，期望 %q（全部：%v）", i, got[i].Name, w, names(got))
		}
	}
	if len(cards) != 4 || cards[0].Name != "zeta" {
		t.Fatalf("assetOrder 改动了入参：%v", names(cards))
	}
}

func TestHealthCountsHasNoOfflineTier(t *testing.T) {
	monitored, idle := healthCounts([]AssetCard{
		{Monitored: true}, {Monitored: false}, {Monitored: true},
	})
	if monitored != 2 || idle != 1 {
		t.Fatalf("监控中/未监控 = %d/%d，期望 2/1", monitored, idle)
	}
	// 没有探针就没有「离线」：三档计数在这一层根本不存在，界面不许造出第三档。
	if monitored+idle != 3 {
		t.Fatalf("两档加起来不等于卡片总数，说明有第三种状态被吞掉了")
	}
}

func TestMergeFeedSortsNewestFirstAndCaps(t *testing.T) {
	base := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)
	events := []FeedEvent{
		{At: base.Add(2 * time.Minute), Badge: "old"},
		{At: base.Add(5 * time.Minute), Badge: "new"},
		{At: base.Add(4 * time.Minute), Badge: "mid"},
	}
	got := MergeFeed(events, 2)
	if len(got) != 2 {
		t.Fatalf("截断失败，长度=%d", len(got))
	}
	if got[0].Badge != "new" || got[1].Badge != "mid" {
		t.Fatalf("顺序不是时间倒序：%s → %s", got[0].Badge, got[1].Badge)
	}
	if len(events) != 3 {
		t.Fatalf("MergeFeed 改动了入参")
	}
	if out := MergeFeed(nil, 6); len(out) != 0 {
		t.Fatalf("空输入应给空输出，得到 %d 条", len(out))
	}
}

func TestChainOrderWaitDescending(t *testing.T) {
	got := ChainOrder([]Chain{
		{Root: "b", Wait: 3},
		{Root: "a", Wait: 12},
		{Root: "c", Wait: 7},
	})
	if got[0].Root != "a" || got[1].Root != "c" || got[2].Root != "b" {
		t.Fatalf("阻塞链没按等待时长降序排：%s %s %s", got[0].Root, got[1].Root, got[2].Root)
	}
}

func TestEngineBadgeCoversAllProfileTypes(t *testing.T) {
	want := map[config.ProfileType]string{
		config.ProfileMSSQL:  "MSSQL",
		config.ProfileOracle: "ORACLE",
		config.ProfileMySQL:  "MYSQL",
		config.ProfileSSH:    "SSH",
		config.ProfileAPI:    "API",
	}
	for kind, text := range want {
		if got := EngineBadge(kind); got != text {
			t.Fatalf("EngineBadge(%q) = %q，期望 %q", kind, got, text)
		}
	}
}

// TestCardFromProfileAddress 盯的是三类资产各自「真正有意义的定位信息」。
// 写串了就会指着一个小提琴：API 没有 host/port，Oracle 认 Service 不认 Database。
func TestCardFromProfileAddress(t *testing.T) {
	api := CardFromProfile(config.ConnectionProfile{
		ID: "a", Name: "网关", Type: config.ProfileAPI, BaseURL: "https://api.example.com/v1",
	}, false, false, "")
	if api.Address != "https://api.example.com/v1" {
		t.Fatalf("API 卡地址 = %q", api.Address)
	}
	if api.Engine != "API" {
		t.Fatalf("API 卡引擎徽章 = %q", api.Engine)
	}

	ora := CardFromProfile(config.ConnectionProfile{
		ID: "o", Name: "Oracle-账务", Type: config.ProfileOracle, Host: "db01", Port: 1521,
		Database: "ORCLPDB", Service: "PROD",
	}, true, true, "TNS 跟踪运行中")
	if ora.Address != "db01:1521 · PROD" {
		t.Fatalf("Oracle 卡地址 = %q，期望带 Service 而不是 Database", ora.Address)
	}
	if !ora.Favorite || !ora.Monitored || ora.Status != "TNS 跟踪运行中" {
		t.Fatalf("Oracle 卡状态位丢失：%+v", ora)
	}
	if ora.Type != config.ProfileOracle {
		t.Fatalf("卡上没带 ProfileType，布局层只好回头读盘：%q", ora.Type)
	}

	mssql := CardFromProfile(config.ConnectionProfile{
		ID: "m", Name: "核心-账务库", Type: config.ProfileMSSQL, Host: "10.0.0.5", Port: 1433, Database: "ERP",
	}, false, false, "")
	if mssql.Address != "10.0.0.5:1433 · ERP" {
		t.Fatalf("MSSQL 卡地址 = %q", mssql.Address)
	}

	// 端口没填就只留主机；名字没填退回地址，两者都没有也绝不显示空白卡。
	bare := CardFromProfile(config.ConnectionProfile{ID: "s", Type: config.ProfileSSH, Host: "node01"}, false, false, "")
	if bare.Address != "node01" {
		t.Fatalf("无端口地址 = %q", bare.Address)
	}
	if bare.Name != "node01" {
		t.Fatalf("未命名资产没有回落到地址：%q", bare.Name)
	}
}

func names(cards []AssetCard) []string {
	out := make([]string, 0, len(cards))
	for _, c := range cards {
		out = append(out, c.Name)
	}
	return out
}
