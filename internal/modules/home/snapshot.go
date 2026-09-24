package home

import (
	"sort"
	"strconv"
	"time"

	"db_ops_studio/internal/config"
)

// 工作台的四带都只读别的模块，所以它需要的数据类型全部落在这里，
// 由 layout.Shell 在装配时把各模块的原生状态映射进来——home 不 import 业务模块。

// FeedLimit 是快照最多带几条事件，和「一屏画几条」是两回事：前者给内存设上限，
// 后者是布局的排布参数（feedRows）。
const FeedLimit = 50

// AssetCard 是一张纳管资产卡。Monitored 为真当且仅当本次快照里它身上有活着的
// 会话或正在跑的跟踪；没有的卡片不猜它是「正常」，只写「未监控」。
type AssetCard struct {
	ID        string
	Name      string
	Type      config.ProfileType
	Engine    string
	Address   string
	Favorite  bool
	Monitored bool
	Status    string
}

// ChainSource 是阻塞链来自哪个引擎。
type ChainSource uint8

const (
	ChainOracle ChainSource = iota
	ChainMSSQL
)

// Chain 是一条阻塞 / 死锁事件的只读摘要。Root 与 Victims 已经是给人看的文本，
// 布局层不再回读会话结构体。Wait 只用来排序（挡得最久的那条排最前），
// 上屏的是 WaitText——各引擎的等待单位不同，换算留给产出方。
type Chain struct {
	Source   ChainSource
	Instance string
	Root     string
	Wait     float64
	WaitText string
	Victims  []string
}

// FeedEvent 是本次会话里的一条真实事件（跟踪捕获、API 请求）。
// Badge 就是来源标签（MSSQL / ORACLE / API），不再另设一个同义的 Source 字段。
type FeedEvent struct {
	At     time.Time
	Badge  string
	Text   string
	Detail string
	OK     bool
}

// Snapshot 是 Shell 喂给工作台的只读快照。TakenAt 是装配时刻，界面把它当
// 「最近刷新」报出来，而不是假装有一个每秒推一次的采集器。
// Sessions 只数 SSH 终端里连着的会话：程序不主动探测数据库连通性，所以没有
// 「数据库在线数」这一项可报。
type Snapshot struct {
	Assets        []AssetCard
	Sessions      int
	MSSQLRunning  bool
	OracleRunning bool
	MSSQLEvents   int64
	OracleEvents  int64
	Chains        []Chain
	Feed          []FeedEvent
	TakenAt       time.Time
}

// assetOrder 把收藏的资产排在前面，其余按名字排。收藏顺序本身不保留：
// Favorites 是个集合而不是有序列表，保留它等于给用户一个看不见的排序规则。
func assetOrder(cards []AssetCard) []AssetCard {
	out := append([]AssetCard(nil), cards...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Favorite != out[j].Favorite {
			return out[i].Favorite
		}
		if out[i].Engine != out[j].Engine {
			return out[i].Engine < out[j].Engine
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// ChainOrder 按等待时长降序：看板最该先看到的是挡得最久的那条，而不是恰好
// 被采集器先扫到的那条。Shell 截取前几条时也用它，两边因此不会给出两种顺序。
func ChainOrder(chains []Chain) []Chain {
	out := append([]Chain(nil), chains...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Wait > out[j].Wait })
	return out
}

// healthCounts 给出「监控中 / 未监控」两档计数。没有探针就没有「离线」这一说，
// 所以这里刻意不返回第三个数。
func healthCounts(cards []AssetCard) (monitored, idle int) {
	for _, c := range cards {
		if c.Monitored {
			monitored++
			continue
		}
		idle++
	}
	return
}

// MergeFeed 按时间倒序合并多路事件并截断到 limit。各模块只交自己那一份切片，
// 排序与截断集中在这一处，避免「谁后 append 谁显示在前面」这种看起来像 bug 的顺序。
// limit 是整条流的硬上限（内存版事件流不该无界增长），一屏画几条由布局自己定。
func MergeFeed(events []FeedEvent, limit int) []FeedEvent {
	out := append([]FeedEvent(nil), events...)
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// feedWindow 算「本次会话」这条流一屏画几条、以及「另有 N 条更早的事件」里的 N。
// 之所以把这道算术从布局里摘出来：它是这条内存流唯一的截断口径，界面上那一行
// 「另有 N 条」对不对只取决于它，真机只需判观感。rows<=0 表示不设一屏上限。
func feedWindow(total, rows int) (shown, hidden int) {
	if total <= 0 {
		return 0, 0
	}
	if rows <= 0 || total <= rows {
		return total, 0
	}
	return rows, total - rows
}

// EngineBadge 是资产卡上那枚引擎徽章的文本。放在展示层而不是 config，是因为
// 「ORACLE」这种写法只服务于界面，config 里的枚举值一旦被别处当 key 用就改不动了。
func EngineBadge(t config.ProfileType) string {
	switch t {
	case config.ProfileMSSQL:
		return "MSSQL"
	case config.ProfileOracle:
		return "ORACLE"
	case config.ProfileMySQL:
		return "MYSQL"
	case config.ProfilePostgres:
		// 显式列出而不是落到 default：default 返回原始小写值，
		// 而 assetOrder 按字符串排序，小写徽章会整排跑到所有大写徽章前面。
		return "POSTGRESQL"
	case config.ProfileSSH:
		return "SSH"
	case config.ProfileAPI:
		return "API"
	default:
		return string(t)
	}
}

// CardFromProfile 把一个资产 Profile 落成一张卡。地址行按类型取各自真正有意义的
// 定位信息：API 没有 host/port 只有 BaseURL，Oracle 认 Service 而不是 Database
// （见 config.OracleService 那条兼容旧数据的注释），这两处写串了卡片就会指着
// 一个不存在的端口。
func CardFromProfile(p config.ConnectionProfile, favorite, monitored bool, status string) AssetCard {
	card := AssetCard{
		ID:        p.ID,
		Name:      p.Name,
		Type:      p.Type,
		Engine:    EngineBadge(p.Type),
		Favorite:  favorite,
		Monitored: monitored,
		Status:    status,
	}
	switch p.Type {
	case config.ProfileAPI:
		card.Address = p.BaseURL
	case config.ProfileOracle:
		card.Address = joinHostPort(p.Host, p.Port)
		if svc := p.OracleService(); svc != "" {
			card.Address = joinAddr(card.Address, svc)
		}
	case config.ProfileMySQL, config.ProfileMSSQL, config.ProfilePostgres:
		card.Address = joinHostPort(p.Host, p.Port)
		if p.Database != "" {
			card.Address = joinAddr(card.Address, p.Database)
		}
	default:
		card.Address = joinHostPort(p.Host, p.Port)
	}
	if card.Name == "" {
		card.Name = card.Address
	}
	return card
}

func joinHostPort(host string, port int) string {
	if host == "" {
		return ""
	}
	if port <= 0 {
		return host
	}
	return host + ":" + strconv.Itoa(port)
}

func joinAddr(left, right string) string {
	if left == "" {
		return right
	}
	if right == "" {
		return left
	}
	return left + " · " + right
}
