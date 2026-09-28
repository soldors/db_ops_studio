package settings

import (
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

// 资产 ID 是设置中心唯一的定位键：保存回写、删除、以及上面那组同名判定都按 ID
// 找第一个匹配。这组用例钉住两条会造出「两个定位键相同」的路径——
// 一是本机实测的粗时钟（连续 time.Now().UnixNano() 返回同一个数），
// 二是历史文件里从版本控制之外进来的空 ID。

// TestProfileIDsStayUniqueWithinATick 连点八次「新建」，ID 与占位别名都必须两两不同。
// 这条用例不是假想的：写它之前本机实测三次 newProfile() 拿到的是同一个
// prof_1790480597830632900，粗时钟把「只靠时间戳」这条路直接证伪了。
func TestProfileIDsStayUniqueWithinATick(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.store = nil // 只看内存里的身份，落盘由别的用例管。
	v.switchCategory(CategoryDB)

	for i := 0; i < 8; i++ {
		v.newProfile()
	}
	if len(v.profiles) != 8 {
		t.Fatalf("新建 8 次后剩 %d 条", len(v.profiles))
	}
	seen := make(map[string]int, 8)
	for i, p := range v.profiles {
		if p.ID == "" {
			t.Fatalf("第 %d 条 ID 为空", i)
		}
		if dup, ok := seen[p.ID]; ok {
			t.Fatalf("第 %d 条与第 %d 条同 ID（%s）：粗时钟下同一次新建会互相顶掉", i, dup, p.ID)
		}
		seen[p.ID] = i
	}
	if dup := len(seen); dup != 8 {
		t.Fatalf("去重后只剩 %d 个 ID", dup)
	}
	// 名字唯一是 ID 唯一的结果：freeProfileName 靠 ID 把自己排除在冲突之外，
	// ID 撞了它就会跟着撞，从而把两条同名资产一起写进 app_config.enc。
	names := make(map[string]bool, 8)
	for _, p := range v.profiles {
		if names[p.Name] {
			t.Fatalf("占位别名 %q 重复，新建没避开已有名字", p.Name)
		}
		names[p.Name] = true
	}
}

// TestLoadBackfillsMissingProfileID 覆盖迁移路径：手改过的 app_config.enc 里躺着两条
// 空 ID 资产。Load 不跑 Validate，它们原本会原样进内存，于是「保存」按 ID 找不到自己、
// 改成追加第三条，而「删除」会把两条空 ID 一起带走。现在加载时就补上互不相同的 ID。
func TestLoadBackfillsMissingProfileID(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)

	seed := []config.ConnectionProfile{
		{ID: "prof_keep", Name: "有身份", Type: config.ProfileMSSQL, Host: "10.0.0.1", Port: 1433},
		{ID: "", Name: "孤儿A", Type: config.ProfileMSSQL, Host: "10.0.0.2", Port: 1433},
		{ID: "", Name: "孤儿B", Type: config.ProfileMSSQL, Host: "10.0.0.3", Port: 1433},
	}
	key, err := config.LoadOrCreateMasterKey()
	if err != nil {
		t.Fatalf("LoadOrCreateMasterKey: %v", err)
	}
	store, err := config.NewProfileStore(key)
	if err != nil {
		t.Fatalf("NewProfileStore: %v", err)
	}
	if err := store.Save(seed); err != nil {
		t.Fatalf("写入夹具: %v", err)
	}

	v := NewView()
	if v.profilesErr != "" {
		t.Fatalf("夹具被当成读取失败: %q", v.profilesErr)
	}
	if len(v.profiles) != 3 {
		t.Fatalf("加载到 %d 条: %+v", len(v.profiles), v.profiles)
	}
	if v.profiles[0].ID != "prof_keep" {
		t.Fatalf("已有 ID 被动过了: %q", v.profiles[0].ID)
	}
	idA, idB := v.profiles[1].ID, v.profiles[2].ID
	if idA == "" || idB == "" {
		t.Fatalf("空 ID 没补上: %q / %q", idA, idB)
	}
	if idA == idB {
		t.Fatalf("补出来的两条 ID 又撞了: %s", idA)
	}

	// 有了身份，「编辑第二条」才真的落在第二条上：既不追加第三条，也不改写第一条。
	v.switchCategory(CategoryDB)
	v.selected = 1
	v.loadSelectedIntoForm()
	v.Host.Editor.SetText("10.0.0.88")
	v.saveSelected()

	if len(v.profiles) != 3 {
		t.Fatalf("编辑空 ID 资产后变成 %d 条: %+v", len(v.profiles), v.profiles)
	}
	if v.profiles[1].Host != "10.0.0.88" {
		t.Fatalf("改的位置不对: %+v", v.profiles)
	}
	if v.profiles[0].Host != "10.0.0.1" {
		t.Fatalf("第一条被顶掉了: %+v", v.profiles[0])
	}
	if !strings.Contains(v.status, "已加密保存") {
		t.Fatalf("状态栏 = %q", v.status)
	}
	if got := diskProfiles(t); len(got) != 3 || got[1].Host != "10.0.0.88" {
		t.Fatalf("磁盘回读 = %+v", got)
	}
	for _, p := range diskProfiles(t) {
		if p.ID == "" {
			t.Fatalf("落盘还把空 ID 写了回去: %+v", p)
		}
	}

	// 删除同样只减一条（旧的「按 ID 匹配」在这里会把孤儿A、孤儿B 一起带走）。
	v.selected = 2
	v.loadSelectedIntoForm()
	v.performDelete()
	if len(v.profiles) != 2 {
		t.Fatalf("删除后剩 %d 条: %+v", len(v.profiles), v.profiles)
	}
	if v.profiles[1].Name != "孤儿A" {
		t.Fatalf("删错了对象: %+v", v.profiles)
	}
}

// TestBackfilledIDsRoundTripThroughStore 补出来的 ID 必须能经 store 落盘再读回来还是同一
// 个数，否则「这一次会话内不撞」并不等于「下一次启动还能定位到它」。
func TestBackfilledIDsRoundTripThroughStore(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	key, err := config.LoadOrCreateMasterKey()
	if err != nil {
		t.Fatalf("LoadOrCreateMasterKey: %v", err)
	}
	store, err := config.NewProfileStore(key)
	if err != nil {
		t.Fatalf("NewProfileStore: %v", err)
	}
	if err := store.Save([]config.ConnectionProfile{
		{ID: "", Name: "孤儿", Type: config.ProfilePostgres, Host: "127.0.0.1", Port: 5432, Database: "his"},
	}); err != nil {
		t.Fatalf("写入夹具: %v", err)
	}

	v := NewView()
	v.switchCategory(CategoryDB)
	if len(v.profiles) != 1 || v.profiles[0].ID == "" {
		t.Fatalf("加载结果 = %+v", v.profiles)
	}
	idBefore := v.profiles[0].ID
	if !v.persist() {
		t.Fatalf("合法保存被拒: %q", v.status)
	}
	after, err := store.Load()
	if err != nil {
		t.Fatalf("回读: %v", err)
	}
	if len(after) != 1 || after[0].ID != idBefore {
		t.Fatalf("补出来的 ID 没能过 store 一圈：落盘前 %s、回读 %+v", idBefore, after)
	}
	// 重启一次（新建视图）后仍定位得到同一条：ID 若每次加载都变，删除与保存就会指向
	// 别的行，等于没修。
	reopened := NewView()
	if len(reopened.profiles) != 1 || reopened.profiles[0].ID != idBefore {
		t.Fatalf("重开之后 ID 变了: %+v", reopened.profiles)
	}
}
