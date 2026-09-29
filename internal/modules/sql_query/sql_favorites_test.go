package sql_query

import (
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/db"
	"db_ops_studio/internal/ui/theme"
)

// §6.26「SQL 侧查询收藏」的闸门，四层：
//   ① 纯函数：判重键、增删的写时复制、自动命名、预览与作用域/时间文案、星标三档；
//   ② 真密文往返：落盘的是密文、字段一个不丢、文件不存在算「还没有数据」，
//      以及那条最重要的**读失败即冻结写入**——三个写入口都要量到（负对照）；
//   ③ 跨帧点击（`input.Router` 合成事件）：见 `favorites_interaction_test.go`；
//   ④ 对比度：收藏档那颗星必须比未收藏档更醒目，且在亮暗两档都成立。
//
// 三条口径闸门（写在 §6.26 正文里的那三条）分别落在：
//   - **参数值一次都不落盘** ⇒ `TestSQLFavoritesRoundTripIsEncrypted` 断正文里那句
//     占位符脚本原样往返，且密文里搜不到任何值；
//   - **读失败即冻结写入** ⇒ `TestBrokenFavoriteStoreRefusesToOverwrite`；
//   - **不自动换资产** ⇒ 交互层的 `TestFavoriteMissingAssetStillOpensThatTab`。

// ---------- 夹具 ----------

func favoritesFilePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(os.Getenv("APPDATA"), config.AppDirName, sqlFavoritesFileName)
}

// favoriteFixture 是三条能覆盖全部列形态的收藏：带库不带 Schema（MSSQL 那一档）、
// 库与 Schema 都带（PG 那一档，待拍 ⑥ 要断的就是这一条）、三格只带资产名。
// 时间用 time.Date 而不是 time.Now：Now 带单调读数，JSON 往返之后会丢，
// 用 == 比结构体会红在「往返前后不等」上而与代码无关（本机时钟粒度粗是另一回事）。
func favoriteFixture() []SQLFavorite {
	at := time.Date(2026, 9, 29, 14, 5, 0, 0, time.Local)
	return []SQLFavorite{
		{
			Name:       "住院明细",
			Body:       "SELECT TOP 100 * FROM dbo.orders WHERE mrn = $1",
			Connection: "HIS 主库",
			Database:   "his",
			At:         at,
		},
		{
			Name:       "在院人数",
			Body:       "SELECT COUNT(*) FROM ipa.inpatients WHERE status = 'A'",
			Connection: "HIS PG",
			Database:   "hisdb",
			Schema:     "ipa",
			At:         at.Add(-time.Minute),
		},
		{
			Name:       "SlowQuery",
			Body:       "SHOW FULL PROCESSLIST",
			Connection: "HIS MySQL",
			At:         at.Add(-2 * time.Minute),
		},
	}
}

// equalFavorites 逐字段比两条收藏，时间按 At.Equal 比（理由见 favoriteFixture）。
func equalFavorites(t *testing.T, got, want SQLFavorite, where string) {
	t.Helper()
	if got.Name != want.Name || got.Body != want.Body ||
		got.Connection != want.Connection || got.Database != want.Database || got.Schema != want.Schema {
		t.Fatalf("%s = %+v, want %+v", where, got, want)
	}
	if !got.At.Equal(want.At) {
		t.Fatalf("%s 的时间 = %v, want %v（往返没对上）", where, got.At, want.At)
	}
}

// ---------- 层①：判重键、增删与校验 ----------

func TestValidateSQLFavorite(t *testing.T) {
	base := favoriteFixture()
	const dupTail = " 已经存在，换一个名字再存（同名不覆盖）"
	tests := []struct {
		name      string
		items     []SQLFavorite
		candidate SQLFavorite
		want      string
	}{
		{"通过", base, SQLFavorite{Name: "新的一条", Body: "SELECT 1"}, ""},
		{"同正文不同名允许", base, SQLFavorite{Name: "另一份", Body: base[0].Body}, ""},
		{"名字为空", base, SQLFavorite{Name: "  ", Body: "SELECT 1"}, "收藏名不能为空"},
		{"正文为空", base, SQLFavorite{Name: "新的一条", Body: "  \n\t "},
			"脚本正文不能为空：先在编辑器里写一段，或从查询历史里点那一行的 ☆"},
		// 待拍 ④：重名**拒绝并说明**，不是静默覆盖。同名不同正文是最容易被实现成
		// 「按正文判重」的一种走样，这里把它钉在拒绝这一档。
		{"同名不同正文仍然拒绝", base, SQLFavorite{Name: "住院明细", Body: "SELECT 2"}, "收藏名 住院明细" + dupTail},
		{"重名按大小写不敏感", base, SQLFavorite{Name: "slowquery", Body: "SELECT 2"}, "收藏名 slowquery" + dupTail},
		{"名字两侧空白算同名", base, SQLFavorite{Name: "  住院明细  ", Body: "SELECT 2"}, "收藏名 住院明细" + dupTail},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := validateSQLFavorite(test.items, test.candidate); got != test.want {
				t.Fatalf("validateSQLFavorite = %q, want %q", got, test.want)
			}
		})
	}

	// 待拍 ⑤：到上限**拒绝新增**而不是淘汰最旧。
	full := make([]SQLFavorite, maxSQLFavorites)
	for i := range full {
		full[i] = SQLFavorite{Name: "k" + strconv.Itoa(i), Body: "SELECT 1"}
	}
	if msg := validateSQLFavorite(full, SQLFavorite{Name: "第 201 条", Body: "SELECT 2"}); msg !=
		"收藏最多 200 条，请先删除不用的" {
		t.Fatalf("到上限时新增的答复 = %q", msg)
	}
	// 判重排在限额之前：满了时报「名字已存在」才是那条的真问题，
	// 报「满了」会把用户支去删别的收藏，而他删完仍撞在同一个名字上。
	if msg := validateSQLFavorite(full, SQLFavorite{Name: "k0", Body: "SELECT 2"}); !strings.Contains(msg, "已经存在") {
		t.Fatalf("满了且重名时应先报重名, got %q", msg)
	}
	// 少一条就必须放行，否则这条闸门量的不是「上限」而是「恒拒绝」。
	if msg := validateSQLFavorite(full[:maxSQLFavorites-1], SQLFavorite{Name: "第 200 条", Body: "SELECT 2"}); msg != "" {
		t.Fatalf("限额内被拒: %q", msg)
	}
}

func TestAddAndRemoveFavoriteCopyOnWrite(t *testing.T) {
	original := favoriteFixture()
	// 别名切片头：帧中被排版闭包拿着的那一份。原地前移会让它读到错位的一行。
	alias := original[:3]
	namesOf := func(items []SQLFavorite) string {
		parts := make([]string, 0, len(items))
		for _, item := range items {
			parts = append(parts, item.Name)
		}
		return strings.Join(parts, ",")
	}

	added := addSQLFavorite(original, SQLFavorite{Name: "最新", Body: "SELECT 9"})
	// 前置而不是追加：这就是「列表按收藏时间倒序」的实现（见 addSQLFavorite 的注释），
	// 改成 append 到末尾这里第一个红，且不需要任何排序函数就能验出。
	if added[0].Name != "最新" || len(added) != len(original)+1 {
		t.Fatalf("新增没有排到最前: %s", namesOf(added))
	}
	if namesOf(original) != "住院明细,在院人数,SlowQuery" {
		t.Fatalf("add 改了入参: %s", namesOf(original))
	}

	removed := removeSQLFavorite(added, "在院人数")
	if namesOf(removed) != "最新,住院明细,SlowQuery" {
		t.Fatalf("删除结果 = %s", namesOf(removed))
	}
	// 按名字（大小写不敏感）定位：判重用的那把尺子与删除用的必须是同一把，
	// 否则「重名拒绝」放不进去的那条会删不掉。
	if namesOf(removeSQLFavorite(added, "slowquery")) != "最新,住院明细,在院人数" {
		t.Fatal("按不同大小写删不到那条收藏")
	}
	if namesOf(original) != "住院明细,在院人数,SlowQuery" {
		t.Fatalf("remove 改了入参: %s", namesOf(original))
	}
	if alias[0].Name != "住院明细" || alias[1].Name != "在院人数" || alias[2].Name != "SlowQuery" {
		t.Fatalf("别名切片被搬动了: %+v", alias)
	}
	untouched := removeSQLFavorite(original, "没有这个名字")
	if len(untouched) != len(original) || &untouched[0] != &original[0] {
		t.Fatalf("删不存在的名字应原样返回, got %+v", untouched)
	}
}

func TestUniqueSQLFavoriteName(t *testing.T) {
	// 只有自动命名走这里（历史那颗 ☆）：用户没机会改一个字，加后缀而不是把死路留给他。
	if got := uniqueSQLFavoriteName(nil, "住院明细"); got != "住院明细" {
		t.Fatalf("不冲突时改了名字: %q", got)
	}
	items := []SQLFavorite{{Name: "住院明细"}}
	if got := uniqueSQLFavoriteName(items, "住院明细"); got != "住院明细 2" {
		t.Fatalf("重名时 = %q, want 「住院明细 2」", got)
	}
	for i := 2; i <= sqlFavoriteNameSuffixMax; i++ {
		items = append(items, SQLFavorite{Name: "住院明细 " + strconv.Itoa(i)})
	}
	// 试到 sqlFavoriteNameSuffixMax 号还撞就退回原名，让上层照常用它并报「已经存在」：
	// 这里是「放弃并交回」而不是「造一个第 10 号」。
	if got := uniqueSQLFavoriteName(items, "住院明细"); got != "住院明细" {
		t.Fatalf("后缀用尽时 = %q, want 原名（交回上层报错）", got)
	}
	if got := uniqueSQLFavoriteName(nil, "   "); got != "" {
		t.Fatalf("空白名 = %q, want 空串", got)
	}
	// 判重按大小写不敏感，加后缀的判定也用同一把尺子。
	if got := uniqueSQLFavoriteName([]SQLFavorite{{Name: "SlowQuery"}}, "slowquery"); got != "slowquery 2" {
		t.Fatalf("大小写不同名时 = %q", got)
	}
}

// ---------- 层①：文案（预览、作用域、时间、正文指示器） ----------

func TestFavoriteDefaultNameIsFirstNonEmptyLine(t *testing.T) {
	if got := favoriteDefaultName("  \n\t\n SELECT 1\nSELECT 2"); got != "SELECT 1" {
		t.Fatalf("默认名 = %q，want 第一条非空行", got)
	}
	if got := favoriteDefaultName("中文语句很长很长很长"); got != "中文语句很长很长很长" {
		t.Fatalf("40 个 rune 以内的名字被动过: %q", got)
	}
	long := strings.Repeat("查", sqlFavoriteNameRunes+10)
	got := favoriteDefaultName(long)
	// 按 rune 切：劈出半个中文序列的名字进唯一键里，判重就成了一份看不懂的字节。
	// 长度是「上限那 40 个 rune ＋省略号这一个」：预览算法把省略号算在上限之外
	// （与历史那一格同一份函数，见 historyStatementPreview）。
	if utf8.RuneCountInString(got) != sqlFavoriteNameRunes+1 {
		t.Fatalf("截断后 %d 个 rune, want %d", utf8.RuneCountInString(got), sqlFavoriteNameRunes+1)
	}
	if !strings.HasSuffix(got, "…") || strings.ContainsRune(got, utf8.RuneError) {
		t.Fatalf("截断把中文劈成了半个序列: %q", got)
	}
	// 与历史那一格共用同一份预览算法（不在这里抄第二份）。
	if want := historyStatementPreview(long, sqlFavoriteNameRunes); got != want {
		t.Fatalf("默认名与历史预览不是同一算法: %q vs %q", got, want)
	}
}

func TestFavoritePreviewKeepsOtherLinesOut(t *testing.T) {
	got := favoritePreview("SELECT 1\nFROM dbo.orders\nWHERE mrn = $1")
	if got != "SELECT 1" {
		t.Fatalf("正文预览 = %q，want 只有第一条非空行", got)
	}
	// 与 snippetPreview 的分别就断在这里：整段折成一行的话 FROM/WHERE 会被挤成
	// 一条看不见尾巴的长串，而列表那一格只有一行的宽度。
	if strings.Contains(got, "FROM") {
		t.Fatalf("正文被折成了一行: %q", got)
	}
	if favoritePreview("") != "（空语句）" {
		t.Fatal("空正文的预览没有兜底文案")
	}
}

func TestFavoriteScopeAndTimeLabels(t *testing.T) {
	tests := []struct {
		name  string
		item  SQLFavorite
		scope string
		time  string
	}{
		{"三格齐", favoriteFixture()[1], "HIS PG · hisdb · ipa", "09-29 14:04"},
		{"只到库", favoriteFixture()[0], "HIS 主库 · his", "09-29 14:05"},
		{"只有资产", favoriteFixture()[2], "HIS MySQL", "09-29 14:03"},
		{"三格全空", SQLFavorite{Name: "无作用域"}, "—", "—"},
		{"空白格不占位", SQLFavorite{Connection: "  ", Database: "d"}, "d", "—"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := favoriteScopeText(test.item); got != test.scope {
				t.Fatalf("作用域 = %q, want %q", got, test.scope)
			}
			if got := favoriteTimeLabel(test.item); got != test.time {
				t.Fatalf("时间 = %q, want %q", got, test.time)
			}
		})
	}
	// 零值时间不许画成 01-01 00:00（那读起来像一条真记录）。
	if got := favoriteTimeLabel(SQLFavorite{At: time.Time{}}); got != "—" {
		t.Fatalf("零值时间 = %q", got)
	}
}

func TestSQLFavoriteBodyIndexIsExactNotFold(t *testing.T) {
	items := favoriteFixture()
	if i := sqlFavoriteBodyIndex(items, "  SELECT COUNT(*) FROM ipa.inpatients WHERE status = 'A' "); i != 1 {
		t.Fatalf("去首尾空白后没命中: index=%d", i)
	}
	// 刻意不走大小写不敏感：这两段确实是两条不同的脚本，用户可以各起一个名字收进来，
	// 用 fold 判会让两颗星一起亮（而其中一条根本没被收过）。
	if i := sqlFavoriteBodyIndex(items, "select count(*) from ipa.inpatients where status = 'A'"); i >= 0 {
		t.Fatalf("大小写不同被判成同一段（星标会一起亮）: index=%d", i)
	}
	if i := sqlFavoriteBodyIndex(items, "SELECT 1"); i != -1 {
		t.Fatalf("没收过的脚本返回了 index=%d", i)
	}
	// 空正文不许「匹配」到某条正文为空的收藏：那是把没输入读成已存在。
	if i := sqlFavoriteBodyIndex(append(items, SQLFavorite{Name: "空", Body: "   "}), "  "); i != -1 {
		t.Fatalf("空白脚本命中了 index=%d", i)
	}
	// 两段相同正文时报第一条：星标只问「收过没有」，而重复提示报哪条都读得通。
	dup := append(append([]SQLFavorite{}, items...), SQLFavorite{Name: "重复", Body: items[0].Body})
	if i := sqlFavoriteBodyIndex(dup, items[0].Body); i != 0 {
		t.Fatalf("重复正文返回了 index=%d, want 0", i)
	}
}

// ---------- 层①＋④：星标三档与对比度 ----------

func TestFavoriteStarTierUsesTheLoudToken(t *testing.T) {
	// 三档互不相同（同一字形下「收过没有」必须看得出来），且收藏档走主色**墨**档。
	plainBg, plainInk := favoriteStarTier(false, false)
	hoverBg, hoverInk := favoriteStarTier(true, false)
	collectedBg, collectedInk := favoriteStarTier(false, true)
	hoverCollectedBg, hoverCollectedInk := favoriteStarTier(true, true)

	if plainBg != (color.NRGBA{}) || collectedBg != (color.NRGBA{}) {
		t.Fatalf("非悬停档不该有底色: (%v, %v)", plainBg, collectedBg)
	}
	if hoverBg != theme.ColorHoverControl || hoverCollectedBg != theme.ColorHoverControl {
		t.Fatalf("悬停底色 = (%v, %v), want ColorHoverControl", hoverBg, hoverCollectedBg)
	}
	if plainInk != theme.ColorOutline || hoverInk != theme.ColorOutline {
		t.Fatalf("未收藏的墨色 = (%v, %v), want ColorOutline", plainInk, hoverInk)
	}
	if collectedInk != theme.ColorOnPrimaryContainer || hoverCollectedInk != theme.ColorOnPrimaryContainer {
		t.Fatalf("收藏档的墨色 = (%v, %v), want ColorOnPrimaryContainer", collectedInk, hoverCollectedInk)
	}
	// 工作台的 `starTier` 当年就是在这里读反的：同一个 IconStar 下 ColorPrimary
	// 在容器底上比未收藏的灰档还暗。墨档与灰档必须真是两个颜色，否则「实心/空心」
	// 只是一个说法。
	if collectedInk == plainInk {
		t.Fatal("收藏档与未收藏档同色")
	}
}

// TestFavoriteStarTierContrast 是层④：把三档墨色摆在实际的行底色上算 WCAG 对比度，
// 断「收藏那一档比未收藏更醒目」在亮暗两档都成立。
//
// 为什么不在这里断一个绝对阈值：色板的绝对对比度由 `theme/palette_test.go` 逐档钉着，
// 这一条只管**两颗星之间的相对顺序**——顺序错了，界面就把「已经留住」画成「还没留」，
// 而那正是工作台收藏那颗星犯过的错。
func TestFavoriteStarTierContrast(t *testing.T) {
	modes := []struct {
		name string
		mode theme.Mode
	}{
		{"暗色", theme.ModeDark},
		{"浅色", theme.ModeLight},
	}
	want := theme.CurrentMode()
	t.Cleanup(func() { theme.SetMode(want) })

	for _, mode := range modes {
		theme.SetMode(mode.mode)
		_, plainInk := favoriteStarTier(false, false)
		_, collectedInk := favoriteStarTier(false, true)
		hoverBg, _ := favoriteStarTier(true, false)

		// 行底色就是历史那一行的容器底；悬停时星底下先铺一层半透明 HoverControl，
		// 所以有效的底要先把它合成上去。
		rowBg := opaque(theme.ColorSurfaceContainer)
		hoveredBg := composite(hoverBg, rowBg)

		plainOnRow := contrast(plainInk, rowBg)
		collectedOnRow := contrast(collectedInk, rowBg)
		plainOnHover := contrast(plainInk, hoveredBg)
		collectedOnHover := contrast(collectedInk, hoveredBg)

		if collectedOnRow <= plainOnRow {
			t.Errorf("%s：收藏档 %.2f 没有比未收藏档 %.2f 更醒目（星标读反了）",
				mode.name, collectedOnRow, plainOnRow)
		}
		if collectedOnHover <= plainOnHover {
			t.Errorf("%s：悬停时收藏档 %.2f 没有比未收藏档 %.2f 更醒目",
				mode.name, collectedOnHover, plainOnHover)
		}
		t.Logf("%s：未收藏 %.2f / 收藏 %.2f（行底）；悬停 %.2f / %.2f",
			mode.name, plainOnRow, collectedOnRow, plainOnHover, collectedOnHover)
	}
}

// ---------- 层②：真密文往返与「读失败即冻结写入」 ----------

// TestSQLFavoritesRoundTripIsEncrypted 存进去读得出来，且落盘的是密文：
// 收藏正文里是病历号级别的表名与条件，这些是数据不是偏好。
// （0600 权限不在这里断言：Windows 的 Stat 不还原 POSIX 位，测了只能恒绿。）
func TestSQLFavoritesRoundTripIsEncrypted(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)
	want := favoriteFixture()
	if err := saveSQLFavorites(want); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	path := favoritesFilePath(t)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"dbo.orders", "inpatients", "住院明细", "PROCESSLIST", "HIS PG", "hisdb"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("密文里搜得到明文片段 %q", leak)
		}
	}
	got, err := loadSQLFavorites()
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("读回 %d 条, want %d 条", len(got), len(want))
	}
	for i := range want {
		equalFavorites(t, got[i], want[i], "第 "+strconv.Itoa(i)+" 条")
	}
	// 占位符原样往返这一句是「参数值不落盘」的实现形状：存的是编辑器里那段带 $1
	// 的原文，值从没进过这个结构体（同一口径见 §6.20.14／§6.20.19）。
	if !strings.Contains(got[0].Body, "$1") {
		t.Fatalf("占位符没原样存下来: %q", got[0].Body)
	}

	// 文件不存在是「还没有数据」而不是「数据坏了」：不许置错，
	// 否则第一次保存会被自己的冻结闸拦下。
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	missing, err := loadSQLFavorites()
	if err != nil {
		t.Fatalf("文件不存在不该报错: %v", err)
	}
	if len(missing) != 0 {
		t.Fatalf("文件不存在时读到 %d 条", len(missing))
	}
	v := NewView()
	v.addPage()
	items := v.favoriteItemsForStars()
	if len(items) != 0 || v.favoritesErr != "" {
		t.Fatalf("空目录下的首次读取 = (%d 条, err=%q)", len(items), v.favoritesErr)
	}
	v.favorites = addSQLFavorite(v.favorites, SQLFavorite{Name: "zz", Body: "SELECT 1"})
	if !v.persistSQLFavorites() {
		t.Fatalf("首次保存被拒: %v", v.favoritesErr)
	}
	reread, err := loadSQLFavorites()
	if err != nil || len(reread) != 1 {
		t.Fatalf("首次保存后读回 (%#v, %v)", reread, err)
	}
}

// TestBrokenFavoriteStoreRefusesToOverwrite 是本项最重的一条负对照：
// 撤掉 persistSQLFavorites 里那道「读失败就不写」，本条会红在「坏文件被覆盖」上，
// 而用户的全部收藏就此没了——那是不可恢复的数据丢失，所以三个写入口都要量到。
func TestBrokenFavoriteStoreRefusesToOverwrite(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	closeLoggersForTest(t)
	if err := saveSQLFavorites(favoriteFixture()); err != nil {
		t.Fatal(err)
	}
	path := favoritesFilePath(t)
	garbage := []byte("这不是密文")
	if err := os.WriteFile(path, garbage, 0o600); err != nil {
		t.Fatal(err)
	}

	v := NewView()
	v.addPage()
	if items := v.favoriteItemsForStars(); items != nil {
		t.Fatal("解密失败后还交出内存副本")
	}
	if v.favoritesErr == "" {
		t.Fatal("解密失败没记下原因")
	}
	// 入口不放行：弹窗打不开，表单里也就没有「确认」可按（状态栏在这一步报原因）。
	v.openFavoriteDialog()
	if v.favoritesOpen {
		t.Fatal("收藏读不出来时弹窗还能打开")
	}
	if !strings.Contains(v.status, "查询收藏不可用") {
		t.Fatalf("状态栏没报「查询收藏不可用」: %q", v.status)
	}
	// 写入口 ①：直接调 persist（模拟调用方漏了 favoriteUnavailable 那道守卫）。
	if v.persistSQLFavorites() {
		t.Fatal("读失败期间居然写盘成功")
	}
	assertFileBytes(t, path, garbage)

	// 写入口 ②：弹窗表单那条路（绕过 openFavoriteDialog 的入口闸，直接置开态）。
	v.favoritesOpen = true
	v.favoriteName.Editor.SetText("zz")
	v.favoriteBody.SetText("SELECT 1")
	v.saveFavoriteFromForm()
	assertFileBytes(t, path, garbage)
	if len(v.favorites) != 0 {
		t.Fatalf("冻结期间表单还是往内存副本里加了一条: %+v", v.favorites)
	}

	// 写入口 ③：历史行内那颗 ☆。它是最容易被漏掉的一路——它没有弹窗可挡，
	// 点了就写，且入参是 db.HistoryEntry 而不是表单。
	v.collectHistoryFavorite(db.HistoryEntry{Statement: "SELECT * FROM ipa.inpatients", ConnectionID: "HIS 主库"})
	assertFileBytes(t, path, garbage)
	if len(v.favorites) != 0 {
		t.Fatalf("冻结期间 ☆ 还是收进了一条: %+v", v.favorites)
	}
	// 这一路的星必须一律空心：读不出来时不猜「收过」。
	if i := sqlFavoriteBodyIndex(v.favoriteItemsForStars(), "SELECT * FROM ipa.inpatients"); i >= 0 {
		t.Fatal("读失败期间星标还能命中")
	}
}

// ---------- 对比度小工具（theme 包里那颗是私有函数，测不到） ----------

// opaque 把色板里的档位按「落在容器底上之前先假定不透明」处理：
// 这几档本来就是不透明墨色，只有底色档带 alpha。
func opaque(c color.NRGBA) color.NRGBA {
	c.A = 255
	return c
}

// composite 把带 alpha 的 src 合成到不透明的 dst 上，返回看得见的颜色。
func composite(src, dst color.NRGBA) color.NRGBA {
	if src.A == 0 {
		return dst
	}
	a := float64(src.A) / 255
	mix := func(s, d uint8) uint8 {
		return uint8(math.Round(float64(s)*a + float64(d)*(1-a)))
	}
	return color.NRGBA{R: mix(src.R, dst.R), G: mix(src.G, dst.G), B: mix(src.B, dst.B), A: 255}
}

// contrast 返回两色之间的 WCAG 对比度（1..21）。
func contrast(a, b color.NRGBA) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(c color.NRGBA) float64 {
	channel := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}
