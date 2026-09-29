package sql_query

import (
	"image/color"
	"strconv"
	"strings"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// §6.26「SQL 侧查询收藏」的数据层：结构、判重键、校验、密文读写、懒加载与冻结。
//
// 三条纪律抄 §6.19 模板那份（`snippets.go:10-14`），不自己发明：① 条数上限且满了
// **拒绝新增**；② `ensureSQLFavorites` 懒加载＋内存副本；③ **读失败即冻结写入**——
// 解密失败后用空列表存一次，就把用户手挑的收藏全清了，那是不可恢复的数据丢失。
//
// 仓里三份「收藏」各存各的，本件是第三份：工作台收藏的是**资产**（明文
// `AppSettings.Favorites`），API 收藏的是**请求**（`api_favorites.enc`），这一份收藏的是
// **一段带作用域的脚本**。名字一律带 `sql`／`favorite` 前缀，不复用 HTTP 那一族。
//
// 两条写在脸上的口径：
//  1. **参数值一次都不落盘**：正文存的是编辑器里那段带占位符的原文，与 §6.20.14／
//     §6.20.19 同一条隐私口径。
//  2. **只存资产名，不存 DSN**：连接串里有口令，收藏里没有那一格（§6.20.8 同档）。

const (
	// sqlFavoritesFileName 是收藏的密文文件名。里面是病历号级别的表名与条件，
	// 这些是数据不是偏好，所以走 AES-256-GCM 而不是明文 settings.json。
	sqlFavoritesFileName = "sql_favorites.enc"
	// maxSQLFavorites 是条数上限。满了拒绝新增而不是淘汰最旧（见 validateSQLFavorite）：
	// 收藏是手挑的资产，静默吃掉最早那一条就是数据丢失。
	maxSQLFavorites = 200
	// sqlFavoriteNameRunes 是「从历史一键收进来」那条默认名的长度上限。
	// 手填的名字不限长：列表那一格用省略号收，撑不坏布局。
	sqlFavoriteNameRunes = 40
	// sqlFavoritePreviewRunes 是收藏列表里正文那一格的预览长度。
	sqlFavoritePreviewRunes = 72
	// sqlFavoriteNameSuffixMax 是重名时自动后缀试到第几号就放弃（"名字 2"…"名字 9"）。
	sqlFavoriteNameSuffixMax = 9
)

// SQLFavorite 是一条查询收藏。
type SQLFavorite struct {
	// Name 是唯一键（大小写不敏感判重，见 sqlFavoriteIndexOf）。
	Name string
	// Body 是脚本原文：编辑器里的选区或全文，或历史里那条语句，带占位符原样存。
	Body string
	// Connection 是**资产名**（用户在设置里认得的那个名字），不是 DSN。
	Connection string
	// Database 是页签的目标库（PG 之外就是工具栏那一格下拉的值）。
	Database string
	// Schema 只对 PG 有值（search_path，§6.14.1 ③）。从历史收进来的收藏它恒空——
	// `db.HistoryEntry` 里没有这一格，那是如实而不是漏填。
	Schema string
	// At 是收藏时刻，只用于列表上那一格读数。
	At time.Time
}

// sqlFavoriteIndexOf 按收藏名定位（大小写不敏感），找不到返回 -1。
//
// 与 `sqlSnippetIndexOf` 同一把尺子：判重用的比较必须与查找用的是同一个，
// 否则放两条只差大小写的收藏进去，第二条永远命中不了，等于存了条死数据。
func sqlFavoriteIndexOf(items []SQLFavorite, name string) int {
	for i := range items {
		if equalFoldASCII(items[i].Name, name) {
			return i
		}
	}
	return -1
}

// sqlFavoriteBodyIndex 回答「这段脚本是不是已经收过了」——历史行上那颗星要的是实心
// 还是空心。按**正文原文**（去过首尾空白）精确匹配，返回第一个命中的下标或 -1。
//
// 这里刻意不走大小写不敏感：判重键是收藏名，这一格只是「收过没有」的指示器。
// 用 fold 比较会把 "select 1" 与 "SELECT 1" 判成同一条，两颗星一起亮，
// 而它们确实是两段不同的脚本，用户可以各起一个名字收进来。
func sqlFavoriteBodyIndex(items []SQLFavorite, body string) int {
	want := strings.TrimSpace(body)
	if want == "" {
		return -1
	}
	for i := range items {
		if strings.TrimSpace(items[i].Body) == want {
			return i
		}
	}
	return -1
}

// validateSQLFavorite 检查一条待保存的收藏，返回要显示给用户的错误文案（"" 表示通过）。
//
// 四条各对应一种真会发生的坏掉：
//   - 名字空 ⇒ 列表第一格读不出这是哪一条，而它是唯一键；
//   - 正文空 ⇒ 打开成一个空页签，看着像 bug；
//   - 重名 ⇒ 待拍 ④ 的口径：**拒绝并说明，不静默覆盖**。HTTP 那份按 `method+URL`
//     覆盖（`api_client/favorites.go:34-39`），在 SQL 这一侧不成立——同一条脚本改一行
//     注释再收藏，用户要的是两个名字；
//   - 到上限 ⇒ 拒绝而不是淘汰最旧（与模板同档，`snippets.go:218-219`）。
func validateSQLFavorite(items []SQLFavorite, candidate SQLFavorite) string {
	name := strings.TrimSpace(candidate.Name)
	if name == "" {
		return "收藏名不能为空"
	}
	if strings.TrimSpace(candidate.Body) == "" {
		return "脚本正文不能为空：先在编辑器里写一段，或从查询历史里点那一行的 ☆"
	}
	if sqlFavoriteIndexOf(items, name) >= 0 {
		return "收藏名 " + name + " 已经存在，换一个名字再存（同名不覆盖）"
	}
	if len(items) >= maxSQLFavorites {
		return "收藏最多 " + strconv.Itoa(maxSQLFavorites) + " 条，请先删除不用的"
	}
	return ""
}

// addSQLFavorite 把一条新收藏放到**最前面**，返回新切片（不改入参）。
//
// 前置而不是追加：列表要按收藏时间倒序，而唯一的写入路径就是「新增」，
// 所以「新增排在最前」这一条不变量就等于倒序——不需要一个排序函数，也就没有
// 「同秒两条谁在前」这种读得出的抖动（本机时钟粒度粗，撞秒是常态）。
func addSQLFavorite(items []SQLFavorite, candidate SQLFavorite) []SQLFavorite {
	next := make([]SQLFavorite, 0, len(items)+1)
	next = append(next, candidate)
	return append(next, items...)
}

// removeSQLFavorite 按名字删掉一条，返回新切片；没有这个名字时原样返回。
//
// 与 `removeSQLSnippet`（`snippets.go:241-249`）同一条理由：不许原地前移。
// 内存副本会被别处（每帧的排版闭包、历史弹窗那份行快照）在帧中引用，
// `append(items[:i], items[i+1:]...)` 搬元素会让另一份切片头读到错位的一行。
func removeSQLFavorite(items []SQLFavorite, name string) []SQLFavorite {
	i := sqlFavoriteIndexOf(items, name)
	if i < 0 {
		return items
	}
	next := make([]SQLFavorite, 0, len(items)-1)
	next = append(next, items[:i]...)
	return append(next, items[i+1:]...)
}

// uniqueSQLFavoriteName 给自动起的收藏名找一个不冲突的写法："住院明细" →
// "住院明细 2" → "住院明细 3"…
//
// 只有**自动**命名走这里（从历史点 ☆ 那一路，用户没有机会填名字）。手填那一路是
// `validateSQLFavorite` 直接拒绝重名——那是用户自己写的字，替他改一个字等于把他
// 要找的那条改没了。试到 sqlFavoriteNameSuffixMax 号还撞（同一段首行收进十条以上）
// 就退回原名，让上层照常用它并报出「已经存在」。
func uniqueSQLFavoriteName(items []SQLFavorite, base string) string {
	name := strings.TrimSpace(base)
	if name == "" {
		return name
	}
	if sqlFavoriteIndexOf(items, name) < 0 {
		return name
	}
	for i := 2; i <= sqlFavoriteNameSuffixMax; i++ {
		candidate := name + " " + strconv.Itoa(i)
		if sqlFavoriteIndexOf(items, candidate) < 0 {
			return candidate
		}
	}
	return name
}

// favoriteDefaultName 从一段脚本现推一个收藏名：第一条非空行、截到 sqlFavoriteNameRunes。
//
// 预览算法**不在这里重抄一份**：`historyStatementPreview` 已经把「跳空行／去空白／
// 按 rune 切不劈半个中文」这三件事做对了（`history.go:197-211`），收藏与历史要的
// 是同一种「首行」，两处各写一份必然 someday 走样。
func favoriteDefaultName(body string) string {
	return historyStatementPreview(body, sqlFavoriteNameRunes)
}

// favoriteScopeText 是列表里「作用域」那一格：资产 · 库 · Schema，缺的不占位。
// 三格全空时给 "—"，不给一个孤零零的分隔符。
func favoriteScopeText(favorite SQLFavorite) string {
	parts := make([]string, 0, 3)
	for _, part := range []string{favorite.Connection, favorite.Database, favorite.Schema} {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " · ")
}

// favoriteTimeLabel 是列表上的时间格。零值不画成 01-01 00:00（那读起来像一条真记录）。
func favoriteTimeLabel(favorite SQLFavorite) string {
	if favorite.At.IsZero() {
		return "—"
	}
	return favorite.At.Format("01-02 15:04")
}

// favoritePreview 是列表里正文那一格。与 `snippetPreview`（把整段折成一行）不同，
// 这里要的仍是「第一条非空行」：收藏的正文常常是多行脚本，折成一行会把
// FROM/WHERE 那几行挤成一条看不见尾巴的长串。
func favoritePreview(body string) string {
	return historyStatementPreview(body, sqlFavoritePreviewRunes)
}

// favoriteStarTier 是历史行上那颗星的墨色与底色三档（普通 / 悬停 / 已收藏）。
//
// 形状照抄工作台的 `starTier`（`home/view.go:583-597`），包括那条**读反过**的教训：
// 同一个 IconStar 字形下 `ColorPrimary` 在容器底上只有 5.00/4.72 对比度，比未收藏的
// 灰档（5.74/5.58）还暗，收藏与否就画反了。所以收藏档走主色**墨**档
// `ColorOnPrimaryContainer`，而不是主色本身。抽成纯函数是为了让闸门能直接断
// 「三档互不相同、且收藏档是更醒目的那一档」，而不是只断「颜色非空」。
func favoriteStarTier(hovered, collected bool) (bg, ink color.NRGBA) {
	ink = theme.ColorOutline
	if collected {
		ink = theme.ColorOnPrimaryContainer
	}
	if hovered {
		bg = theme.ColorHoverControl
	}
	return bg, ink
}

// loadSQLFavorites 读密文文件；不存在时返回空列表（`LoadEncryptedJSON` 区分了
// 「还没有数据」与「数据损坏」，这里把前者咽掉）。
func loadSQLFavorites() ([]SQLFavorite, error) {
	var items []SQLFavorite
	if _, err := config.LoadEncryptedJSON(sqlFavoritesFileName, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// saveSQLFavorites 整体加密写回。
func saveSQLFavorites(items []SQLFavorite) error {
	return config.SaveEncryptedJSON(sqlFavoritesFileName, items)
}

// ensureSQLFavorites 在第一次需要时才解密读取，之后只用内存副本；
// 读取失败记进 favoritesErr，后续写入一律冻结。
//
// 不在 NewView 里读：那会让「打开 SQL 查询页」这一次就碰上主密钥
// （LoadOrCreateMasterKey 在密钥不存在时要写盘），而大多数用户没用过收藏。
// 第一次读可能来自历史弹窗排版那颗星的判定——那是一次性的、内存副本之后的
// 每一帧都只读内存。
func (v *View) ensureSQLFavorites() {
	if v.favoritesLoaded {
		return
	}
	v.favoritesLoaded = true
	items, err := loadSQLFavorites()
	if err != nil {
		v.favoritesErr = err.Error()
		return
	}
	v.favorites = items
}

// favoriteItemsForStars 给历史弹窗那颗星用：读不出来时是 nil（一律空心，不猜）。
func (v *View) favoriteItemsForStars() []SQLFavorite {
	v.ensureSQLFavorites()
	if v.favoritesErr != "" {
		return nil
	}
	return v.favorites
}

// persistSQLFavorites 把内存副本整体写回，返回 false 表示这次没写成。
//
// 这道 favoritesErr 守卫是最后一道闸，与 `persistSQLSnippets`（`snippets.go:297-301`）
// 同一条理由：调用方各自的 favoriteUnavailable() 已经拦过一层，但漏掉任何一层的
// 结果都是**用空列表覆盖掉用户的全部收藏**。写盘这一头必须自己认得
// 「我读到的东西是坏的」。
func (v *View) persistSQLFavorites() bool {
	if v.favoritesErr != "" {
		v.favoriteUnavailable()
		return false
	}
	if err := saveSQLFavorites(v.favorites); err != nil {
		v.favoritesErr = err.Error()
		v.setStatus("查询收藏保存失败：" + err.Error())
		return false
	}
	return true
}

// favoriteUnavailable 在收藏读不出来时给出提示，返回是否确实不可用。
func (v *View) favoriteUnavailable() bool {
	if v.favoritesErr == "" {
		return false
	}
	v.setStatus("查询收藏不可用：" + v.favoritesErr)
	return true
}
