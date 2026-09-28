package sql_query

import (
	"context"
	"database/sql"
	"strings"
	"sync"

	gio "gioui.org/layout"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/ui/theme"
)

// 四期第三件：搜索范围（§6.21.24）。
//
// 背景（取证结论，订正了 §6.21.17 原来的假设）：今天的搜索本来就是**全部连接 × 全部库**——
// 未加载的连接／库／schema 会被递归一路展开到底、逐个分类下发名字查询。所以这一件是
// **收窄**：把"从哪一层开始搜"交给用户，默认仍取最接近今天的那一档（当前连接内全部库）。
//
// 实现口径：不给搜索另写一套遍历，而是把范围折成**一条谓词**交给现有递归——
// 收 targets 时过滤、**下探孩子时也过滤**。后者才是省钱的那一步：连接节点被放行
// （它上面没有库名，不能凭空格判出局）→ 取回库列表 → 只对命中的那个库继续下探，
// 其余库一条查询都不发。

// schemaSearchScope 是搜索范围。空字段表示**不限制**：
//   - 第三档「连接内全部库」只钉 Connection；
//   - 第二档「当前库」再钉 Database（MySQL 的库即 schema，就到此为止）；
//   - 第一档「当前 Schema」再钉 Schema（MSSQL/PG 才有这一层）。
type schemaSearchScope struct {
	Connection string
	Database   string
	Schema     string
}

// allows 报告某个节点是否落在范围内。
//
// **节点该格为空就放行**：连接节点上没有库名、库节点上没有 Schema 名，信息不全时
// 不能凭空格把它判出局（否则"当前库"这一档会把连接节点连同它下面的目标一起剪掉，
// 结果是搜不到——而不是少搜）。非空则必须与范围相等，这一条同时管住"别的连接、
// 别的库、别的 Schema"三种越界。
func (s schemaSearchScope) allows(n *SchemaNode) bool {
	if n == nil {
		return false
	}
	if s.Connection != "" && n.Connection != "" && n.Connection != s.Connection {
		return false
	}
	if s.Database != "" && n.Database != "" && n.Database != s.Database {
		return false
	}
	if s.Schema != "" && n.Schema != "" && n.Schema != s.Schema {
		return false
	}
	return true
}

// allowAllSearchScope 是全放行谓词：不做任何范围过滤（"没有范围"那一档与闸门里当默认用）。
func allowAllSearchScope(*SchemaNode) bool { return true }

// isSchemaSearchContainerNode 报告某个 NodeType 是不是搜索会顺手物化的**容器**层
// （连接／库／schema）。只有这三类在清空搜索时按 SearchOnly 退回；`table` 那一层
// 搜索不下钻（见 schemaSearchLoadable 的名单），真被物化了也是用户自己展开的，不许退。
func isSchemaSearchContainerNode(nodeType string) bool {
	switch nodeType {
	case "connection", "database", "schema":
		return true
	}
	return false
}

// schemaSearchScopeLevel 是范围选择器的三档（按方言裁剪后剩下的那一批，见 options）。
type schemaSearchScopeLevel int

const (
	schemaScopeCurrentSchema schemaSearchScopeLevel = iota
	schemaScopeCurrentDatabase
	schemaScopeAllDatabases
)

// schemaSearchScopeOptions 交回这台方言下**可用**的档位（拍板 ②③：按方言裁剪，不画选不动的档）。
//
//   - Oracle 没有"库"这一层（连接 → 全部 Schema），所以第二档不出现、第三档在界面上
//     写「连接内全部 Schema」；
//   - MySQL 没有 Schema 这一层（库即 schema），所以第一档与第二档同义，只留第二档；
//   - hasSelection 为假（用户还没在树上点过任何一行）时，一二档没有可钉的库/Schema
//     ⇒ 只留第三档。这是"置灰"在本仓的既有做法：不可用的档不出现在选项里。
func schemaSearchScopeOptions(typ config.ProfileType, hasSelection bool) []schemaSearchScopeLevel {
	all := []schemaSearchScopeLevel{schemaScopeCurrentSchema, schemaScopeCurrentDatabase, schemaScopeAllDatabases}
	switch typ {
	case config.ProfileOracle:
		all = []schemaSearchScopeLevel{schemaScopeCurrentSchema, schemaScopeAllDatabases}
	case config.ProfileMySQL:
		all = []schemaSearchScopeLevel{schemaScopeCurrentDatabase, schemaScopeAllDatabases}
	}
	if !hasSelection {
		kept := make([]schemaSearchScopeLevel, 0, 1)
		for _, level := range all {
			if level == schemaScopeAllDatabases {
				kept = append(kept, level)
			}
		}
		return kept
	}
	return all
}

// schemaSearchScopeLabel 是档位在界面上那句话。compact 为真时用两三个字的窄档文案
// （面板窄到放不下全称，见 §6.21.24 第一节），语义不变：
//   - Oracle 的第三档写「全部 Schema」——那台服务器上"库"这一层不存在；
//   - 窄档下「当前 Schema」写「Schema」，其余写「库」「全部库」。
func schemaSearchScopeLabel(level schemaSearchScopeLevel, typ config.ProfileType, compact bool) string {
	if compact {
		switch level {
		case schemaScopeCurrentSchema:
			return "Schema"
		case schemaScopeCurrentDatabase:
			return "库"
		default:
			if typ == config.ProfileOracle {
				return "全部 Schema"
			}
			return "全部库"
		}
	}
	switch level {
	case schemaScopeCurrentSchema:
		return "当前 Schema"
	case schemaScopeCurrentDatabase:
		return "当前库"
	default:
		if typ == config.ProfileOracle {
			return "连接内全部 Schema"
		}
		return "连接内全部库"
	}
}

// schemaSearchScopeFor 把档位与"当前"（activeScope）折成那条谓词要的三个字段。
// 方言不成立的那一格**主动清空**：Oracle 上没有库可钉、MySQL 上没有 Schema 可钉，
// 留着会让第三档的语义漂移（"库"在 Oracle 上恒为空，钉了等于没钉）。
func schemaSearchScopeFor(level schemaSearchScopeLevel, typ config.ProfileType, cur activeScope) schemaSearchScope {
	scope := schemaSearchScope{Connection: strings.TrimSpace(cur.Connection)}
	switch level {
	case schemaScopeCurrentSchema:
		scope.Database = strings.TrimSpace(cur.Database)
		scope.Schema = strings.TrimSpace(cur.Schema)
	case schemaScopeCurrentDatabase:
		scope.Database = strings.TrimSpace(cur.Database)
	default:
		// 第三档只钉连接。
	}
	if typ == config.ProfileMySQL {
		scope.Schema = ""
	}
	if typ == config.ProfileOracle {
		scope.Database = ""
	}
	return scope
}

// schemaSearchScopeDefault 是默认档（拍板 ①）：连接内全部库——最接近今天的命中范围
// （今天还多一层"跨全部连接"），换档位是优化而不是行为变更。
func schemaSearchScopeDefault() schemaSearchScopeLevel { return schemaScopeAllDatabases }

// schemaSearchDialCache 是**一轮搜索之内**的跨库连接缓存（拍板 ⑤）。
//
// PG 的目录是每库一份，跨库节点每次加载都会现拨一条（`metadataNeedsScopedDial`），
// 而一轮"连接内全部库"的搜索在 12 库 × 3 schema 的服务器上要发几十条目录查询 ⇒
// 每库拨号一次、一轮之内复用，登录次数从 N×5 降到 N。**刻意不进热池**：热池的键里
// 没有库名（进去就是"库数 × MaxOpenConns"的常驻后端，撞 <500MB 那条红线），
// 这份缓存只活一轮、轮次收尾（含被取代取消）时统一关。
//
// 只在本轮那条协程里用；加锁只是为了让"收尾关库"与"仍在途的查询"不撞在一起。
type schemaSearchDialCache struct {
	mu  sync.Mutex
	dbs map[string]*sql.DB
}

type schemaSearchDialCacheKey struct{}

func newSchemaSearchDialCache() *schemaSearchDialCache {
	return &schemaSearchDialCache{dbs: make(map[string]*sql.DB)}
}

// db 取出（必要时新建）某条连接 + 某个库的连接。open 只在没命中时调。
func (c *schemaSearchDialCache) db(key string, open func() (*sql.DB, error)) (*sql.DB, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if db := c.dbs[key]; db != nil {
		diagnostics.Schemaf("db.search_dial_hit key=%q", key)
		return db, nil
	}
	db, err := open()
	if err != nil {
		return nil, err
	}
	c.dbs[key] = db
	diagnostics.Schemaf("db.search_dial_open key=%q held=%d", key, len(c.dbs))
	return db, nil
}

func (c *schemaSearchDialCache) close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	held := len(c.dbs)
	for key, db := range c.dbs {
		_ = db.Close()
		delete(c.dbs, key)
	}
	c.mu.Unlock()
	if held > 0 {
		diagnostics.Schemaf("db.search_dial_close held=%d", held)
	}
}

// schemaSearchDialCacheFrom 取出本轮搜索的连接缓存；没有这一格（展开路径、补全路径）
// 就交回 nil，调用方照旧现拨现关。
func schemaSearchDialCacheFrom(ctx context.Context) *schemaSearchDialCache {
	if ctx == nil {
		return nil
	}
	cache, _ := ctx.Value(schemaSearchDialCacheKey{}).(*schemaSearchDialCache)
	return cache
}

// withSchemaSearchDialCache 把一轮搜索的连接缓存挂进 ctx。
func withSchemaSearchDialCache(ctx context.Context, cache *schemaSearchDialCache) context.Context {
	if cache == nil {
		return ctx
	}
	return context.WithValue(ctx, schemaSearchDialCacheKey{}, cache)
}

// ---------- 界面侧：档位选择器（只在 UI 线程读写） ----------

// schemaScopeHasSelection 报告「当前」是不是来自树上的一次选中（拍板 ⑧）。
func (v *View) schemaScopeHasSelection() bool {
	return strings.TrimSpace(v.activeScope.Connection) != ""
}

// schemaScopeProfile 交回"决定方言"的那份资产：范围里那条连接优先（用户点的是别人家的
// 节点时不能拿当前资产当尺子），没有就退回当前资产。
func (v *View) schemaScopeProfile() *config.ConnectionProfile {
	if name := strings.TrimSpace(v.activeScope.Connection); name != "" {
		if p := v.profileByName(name); p != nil {
			return p
		}
	}
	return v.selectedProfile()
}

// currentSchemaSearchScope 把档位与"当前"折成取数要的那条谓词。
func (v *View) currentSchemaSearchScope() schemaSearchScope {
	cur := v.activeScope
	typ := config.ProfileType("")
	if p := v.schemaScopeProfile(); p != nil {
		typ = p.Type
		if !v.schemaScopeHasSelection() {
			// 没在树上点过任何一行：只拿得到"当前资产"，库与 Schema 留空 ⇒
			// 一、二档这时不出现在选项里（见 options），这里折出来的就是第三档。
			cur.Connection = p.Name
		}
	}
	return schemaSearchScopeFor(v.schemaScopeLevel, typ, cur)
}

func schemaSearchScopeIndexOf(levels []schemaSearchScopeLevel, want schemaSearchScopeLevel) int {
	for i, level := range levels {
		if level == want {
			return i
		}
	}
	return -1
}

// syncSchemaScopeSelector 每帧对一次选项表：方言、可用档位、宽窄文案变了才重建。
// 重建时若档位不在新表里（换方言、或"当前"被清空导致一、二档消失）就落回默认档。
func (v *View) syncSchemaScopeSelector(compact bool) {
	p := v.schemaScopeProfile()
	typ := config.ProfileType("")
	if p != nil {
		typ = p.Type
	}
	levels := schemaSearchScopeOptions(typ, v.schemaScopeHasSelection())
	labels := make([]string, 0, len(levels))
	for _, level := range levels {
		labels = append(labels, schemaSearchScopeLabel(level, typ, compact))
	}
	if !v.schemaScopeInit {
		v.schemaScopeInit = true
		v.schemaScopeLevel = schemaSearchScopeDefault()
	} else {
		unchanged := len(labels) == len(v.schemaScope.Options)
		if unchanged {
			for i := range labels {
				if labels[i] != v.schemaScope.Options[i] {
					unchanged = false
					break
				}
			}
		}
		if unchanged {
			return
		}
	}
	v.schemaScope.Options = labels
	v.schemaScopeOptions = levels
	selected := schemaSearchScopeIndexOf(levels, v.schemaScopeLevel)
	if selected < 0 {
		v.schemaScopeLevel = schemaSearchScopeDefault()
		selected = schemaSearchScopeIndexOf(levels, v.schemaScopeLevel)
	}
	if selected < 0 {
		selected = len(levels) - 1
		if len(levels) > 0 {
			v.schemaScopeLevel = levels[selected]
		}
	}
	v.schemaScope.Selected = selected
	v.schemaScope.OnChange = v.onSchemaScopeChanged
	if v.schemaScopeHasSelection() {
		v.schemaScope.OnOpen = nil
	} else {
		// 一二档这时根本不在选项里：打开下拉时说清为什么只有一档。
		v.schemaScope.OnOpen = func() {
			v.setStatus("先在树上点一个库或 Schema，才能把搜索范围收窄到它")
		}
	}
	if v.schemaSearchLast != "" {
		// 档位表变了而同一查询串还在：下一帧按新档重搜一轮。
		v.schemaScopeDirty = true
	}
	diagnostics.Schemaf("search.scope_options levels=%d compact=%t selection=%t", len(levels), compact, v.schemaScopeHasSelection())
}

// onSchemaScopeChanged 是选择器的落定回调：换档 ⇒ 旧范围的结果与树上的摊开全部作废，
// 下一帧按新档重搜同一查询串。
func (v *View) onSchemaScopeChanged(index int) {
	if index < 0 || index >= len(v.schemaScopeOptions) {
		return
	}
	level := v.schemaScopeOptions[index]
	v.schemaScope.Selected = index
	if level == v.schemaScopeLevel {
		return
	}
	v.schemaScopeLevel = level
	v.dropSearchBranches()
	v.schemaSearchBumpGeneration()
	v.schemaScopeDirty = true
	diagnostics.Schemaf("search.scope level=%d", int(level))
}

// layoutSchemaScopeSelector 画那一格选择器。宽度取主题令牌（常规／紧凑两档），
// 窄面板下只换文案不换行——行的纵向位置不动，listOriginY 与右击坐标都不受影响。
func (v *View) layoutSchemaScopeSelector(gtx gio.Context, th *theme.Theme, compact bool) gio.Dimensions {
	v.syncSchemaScopeSelector(compact)
	if compact {
		v.schemaScope.Width = theme.ScopeSelectorWidthCompact
	} else {
		v.schemaScope.Width = theme.ScopeSelectorWidth
	}
	return v.schemaScope.Layout(gtx, th)
}
