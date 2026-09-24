package home

import (
	"strings"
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
		config.ProfileMSSQL:    "MSSQL",
		config.ProfileOracle:   "ORACLE",
		config.ProfileMySQL:    "MYSQL",
		config.ProfilePostgres: "POSTGRESQL",
		config.ProfileSSH:      "SSH",
		config.ProfileAPI:      "API",
	}
	for kind, text := range want {
		if got := EngineBadge(kind); got != text {
			t.Fatalf("EngineBadge(%q) = %q，期望 %q", kind, got, text)
		}
	}
	// 「CoversAllProfileTypes」不能只靠这张表自己说了算：新加一档连接类型时，
	// 漏了 switch 会掉进 default 拿到原始小写值，而 assetOrder 按字符串排序，
	// 小写徽章会整排跑到所有大写徽章前面——列表顺序莫名其妙，却没人报错。
	for _, kind := range config.AllProfileTypes {
		text, ok := want[kind]
		if !ok {
			t.Fatalf("连接类型 %q 没有登记引擎徽章", kind)
		}
		if got := EngineBadge(kind); got != text || text != strings.ToUpper(text) {
			t.Fatalf("EngineBadge(%q) = %q，徽章要和登记表一致且全大写", kind, got)
		}
	}
}

// 卡片角标那行小字按类型给全，认不出的类型宁可退回监控状态，
// 也不要在 PostgreSQL 卡上写「MySQL 实例」。
func TestAssetFootNotePerType(t *testing.T) {
	cases := map[config.ProfileType]string{
		config.ProfileSSH:      "SSH 主机",
		config.ProfileAPI:      "API 端点",
		config.ProfileOracle:   "Oracle 实例",
		config.ProfileMySQL:    "MySQL 实例",
		config.ProfilePostgres: "PostgreSQL 实例",
		config.ProfileMSSQL:    "SQL Server 实例",
	}
	for kind, text := range cases {
		if got := assetFootNote(AssetCard{Type: kind, Monitored: true}); got != text {
			t.Fatalf("%s 角标 = %q, want %q", kind, got, text)
		}
	}
	if got := assetFootNote(AssetCard{Type: config.ProfileType("db2")}); got != "未监控" {
		t.Fatalf("未知类型角标 = %q, want 退回监控状态", got)
	}

	pg := CardFromProfile(config.ConnectionProfile{
		ID: "p", Name: "仓库", Type: config.ProfilePostgres, Host: "pg01", Port: 5432, Database: "analytics",
	}, false, false, "")
	if pg.Address != "pg01:5432 · analytics" {
		t.Fatalf("PostgreSQL 卡地址 = %q", pg.Address)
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

// TestFeedWindowAccounting 盯的是事件流那句「另有 N 条」的算术。
// 外层已经整页滚动，这一带刻意不做内滚，所以画不完的那部分只能报数——报少了就是
// 把事件吞了，报多了就是虚报。shown+hidden 恒等于 total 是这一条的唯一不变量。
func TestFeedWindowAccounting(t *testing.T) {
	for _, tc := range []struct{ total, rows, shown, hidden int }{
		{total: 0, rows: 6, shown: 0, hidden: 0},
		{total: -3, rows: 6, shown: 0, hidden: 0},
		{total: 6, rows: 6, shown: 6, hidden: 0},
		{total: 7, rows: 6, shown: 6, hidden: 1},
		{total: 50, rows: 6, shown: 6, hidden: 44},
		{total: 3, rows: 0, shown: 3, hidden: 0}, // 屏高没配出来也要画，不能一条不剩
		{total: 3, rows: -1, shown: 3, hidden: 0},
	} {
		shown, hidden := feedWindow(tc.total, tc.rows)
		if shown != tc.shown || hidden != tc.hidden {
			t.Fatalf("feedWindow(%d,%d) = %d/%d，期望 %d/%d",
				tc.total, tc.rows, shown, hidden, tc.shown, tc.hidden)
		}
		if tc.total > 0 {
			if shown+hidden != tc.total {
				t.Fatalf("feedWindow(%d,%d) 画 %d 报 %d，对不上总数 %d", tc.total, tc.rows, shown, hidden, tc.total)
			}
			if shown > tc.total {
				t.Fatalf("feedWindow(%d,%d) 画得比有的还多", tc.total, tc.rows)
			}
		}
	}
}

// TestPostureNoteAlwaysCarriesSnapshotTime 回归的是「快照时刻只在点过刷新之后才有」：
// 旧写法把时刻塞进一个只有 reload 才写的字符串字段，于是刚进工作台的那一屏没有时间。
// 现在时刻与计数同源同一次求值，所以这里不需要任何「先点一下」的前置。
func TestPostureNoteAlwaysCarriesSnapshotTime(t *testing.T) {
	taken := time.Date(2026, 9, 23, 13, 41, 7, 0, time.UTC)
	note := postureNote(Snapshot{
		TakenAt: taken,
		Assets:  []AssetCard{{ID: "a", Favorite: true}, {ID: "b", Favorite: true}, {ID: "c"}},
	})
	want := "资产 3 个 · 收藏 2 个 · 快照 13:41:07"
	if note != want {
		t.Fatalf("态势注 = %q，期望 %q", note, want)
	}
	// 零值时刻印成「00:00:00」会被读成「折过一次午夜的老快照」，那是假证据。
	if empty := postureNote(Snapshot{}); empty != "资产 0 个 · 收藏 0 个 · 快照 时刻未知" {
		t.Fatalf("空快照的态势注 = %q", empty)
	}
}

func names(cards []AssetCard) []string {
	out := make([]string, 0, len(cards))
	for _, c := range cards {
		out = append(out, c.Name)
	}
	return out
}
