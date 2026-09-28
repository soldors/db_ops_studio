package settings

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

// 这组用例守的是设置中心的一条写入口：SQL 查询页签绑的是资产的**名字**
// （sql_query/view.go:742 的 profileByName 取首个匹配），所以同名资产一旦落盘，
// 「这一页连的是哪台服务器」就没有唯一答案——下拉里两行显示文字不同（带引擎后缀），
// 选中第二行解析到的还是第一台，SQL 于是发到另一台机器上。
//
// 为什么用真加密文件而不是桩：要断言的是「歧义没进 app_config.enc」。只查内存里
// 的条数，「拒绝保存但顺手改了内存」和「拒绝保存且落盘」两种实现都能过。

// gateProfiles 是本组用例的种子：两条同引擎的 MSSQL、目标地址不同，
// 名字刻意取现场常见的写法（HIS 主库 / HIS 灾备）。
func gateProfiles() []config.ConnectionProfile {
	return []config.ConnectionProfile{
		{ID: "prof_a", Name: "HIS 主库", Type: config.ProfileMSSQL, Host: "10.0.0.1", Port: 1433, User: "sa", Password: "p@ss-a"},
		{ID: "prof_b", Name: "HIS 灾备", Type: config.ProfileMSSQL, Host: "10.0.0.2", Port: 1433, User: "sa", Password: "p@ss-b"},
	}
}

// diskProfiles 把 app_config.enc 真解一遍。走 config 自己的密钥与 store，
// 不在这儿另抄一份加解密口径。
func diskProfiles(t *testing.T) []config.ConnectionProfile {
	t.Helper()
	key, err := config.LoadOrCreateMasterKey()
	if err != nil {
		t.Fatalf("LoadOrCreateMasterKey: %v", err)
	}
	store, err := config.NewProfileStore(key)
	if err != nil {
		t.Fatalf("NewProfileStore: %v", err)
	}
	profiles, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return profiles
}

// seededView 开一个干净配置目录，把种子列表真落一次盘，返回视图与落盘后的密文字节。
// 先落盘是必需的：文件不存在时「字节没变」这条断言拿不到任何信息。
func seededView(t *testing.T, category Category, profiles []config.ConnectionProfile) (*View, []byte) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	if v.profilesErr != "" {
		t.Fatalf("全新配置目录被当成读取失败: %q", v.profilesErr)
	}
	v.profiles = profiles
	if !v.persist() {
		t.Fatalf("种子数据没能落盘: %q", v.status)
	}
	v.switchCategory(category)
	return v, readEncFile(t)
}

// TestSaveRejectsDuplicateProfileName 把第二条资产改名成第一条的名字，保存必须被拒：
// 内存不动、磁盘不写、状态栏说清是「同名」而不是泛泛的失败，并且要走报错那一档的措辞。
func TestSaveRejectsDuplicateProfileName(t *testing.T) {
	v, before := seededView(t, CategoryDB, gateProfiles())

	v.selected = 1
	v.loadSelectedIntoForm()
	v.Alias.Editor.SetText("HIS 主库")
	v.saveSelected()

	if !strings.Contains(v.status, "已有同名资产") {
		t.Fatalf("状态栏 = %q，未报出同名被拒", v.status)
	}
	// 这一条钉的不是文案而是**上色规则**：layoutStatus 按状态串里的关键字挑墨色，
	// 少了「保存失败」这一头，拒绝会走中性蓝，而同一个函数里另一条校验失败是红的。
	// 闸门量得到串、量不到屏幕上的颜色，颜色那一半仍只有实机判得了（见 §10.3）。
	if !strings.HasPrefix(v.status, "保存失败") {
		t.Fatalf("状态栏 = %q，拒绝没走 layoutStatus 的报错档", v.status)
	}
	if got := v.profiles[1].Name; got != "HIS 灾备" {
		t.Fatalf("内存里第二条已改名 = %q，拒绝保存不该动内存", got)
	}
	if after := readEncFile(t); !bytes.Equal(after, before) {
		t.Fatalf("同名保存仍覆写了 app_config.enc（%d → %d 字节），歧义已经进了配置文件",
			len(before), len(after))
	}
	if got := diskProfiles(t); !reflect.DeepEqual(got, gateProfiles()) {
		t.Fatalf("磁盘回读 = %+v，期望保持种子两条不变", got)
	}
	// 拒绝不能把用户刚打的名字抹掉，否则他得从头再打一遍。
	if got := v.Alias.Editor.Text(); got != "HIS 主库" {
		t.Fatalf("被拒后别名输入框 = %q，表单内容被回滚了", got)
	}
}

// TestSaveRejectsDuplicateAcrossDatabaseEngines 钉的是「按消费方分组」而不是
// 「按引擎类型」：MSSQL 与 PostgreSQL 同名只骗到跟踪页那两个单型下拉，
// SQL 查询那一张表（ProfilesByTypes(DatabaseProfileTypes...)）照样撞名。
// 少了这一条，把判据改成 ProfilesByType(p.Type) 也能把上一条用例喂绿。
func TestSaveRejectsDuplicateAcrossDatabaseEngines(t *testing.T) {
	profiles := []config.ConnectionProfile{
		{ID: "prof_m", Name: "HIS", Type: config.ProfileMSSQL, Host: "10.0.0.1", Port: 1433},
		// 历史文件里已经同名的两条会被 Load 原样带进来，这里先把第二条改成别的写法，
		// 让「把它改回同名」这一步真的走在保存路径上。
		{ID: "prof_p", Name: "HIS 备用", Type: config.ProfilePostgres, Host: "10.0.0.9", Port: 5432, Database: "his"},
	}
	v, before := seededView(t, CategoryDB, profiles)

	v.selected = 1
	v.loadSelectedIntoForm()
	v.Alias.Editor.SetText("HIS")
	v.saveSelected()

	if !strings.Contains(v.status, "已有同名资产") {
		t.Fatalf("跨引擎同名保存成功，状态栏 = %q", v.status)
	}
	if v.profiles[1].Type != config.ProfilePostgres {
		t.Fatalf("被拒后 PG 那条被改写成了 %q", v.profiles[1].Type)
	}
	if after := readEncFile(t); !bytes.Equal(after, before) {
		t.Fatalf("跨引擎同名仍落了盘（%d → %d 字节）", len(before), len(after))
	}
}

// TestSameGroupNameMatchesConsumerLookups 把分组判据钉在消费方自己的那张表上：
// 数据库组的成员取自 config.DatabaseProfileTypes（新增引擎会自动进组），
// 非数据库型只与自身同组。判据只抄一次语义，不抄类型清单。
func TestSameGroupNameMatchesConsumerLookups(t *testing.T) {
	inDBGroup := func(typ config.ProfileType) bool {
		for _, member := range config.DatabaseProfileTypes {
			if member == typ {
				return true
			}
		}
		return false
	}
	// DatabaseProfileTypes 非空是这条用例的前提：它空了的话下面的循环什么都不同组，
	// 「一律同组」与「一律不同组」两种坏实现都能过关。
	if len(config.DatabaseProfileTypes) == 0 {
		t.Fatal("DatabaseProfileTypes 为空，本用例的判据退化成常量")
	}

	types := append([]config.ProfileType{}, config.AllProfileTypes...)
	types = append(types, "sqlfire", "") // 认不出的型与零值型
	for _, a := range types {
		for _, b := range types {
			want := (inDBGroup(a) && inDBGroup(b)) || (a == b && !inDBGroup(a))
			if got := sameProfileNameGroup(a, b); got != want {
				t.Errorf("sameProfileNameGroup(%q, %q) = %v，期望 %v", a, b, got, want)
			}
			if got := sameProfileNameGroup(b, a); got != want {
				t.Errorf("判据不对称：sameProfileNameGroup(%q, %q) = %v，期望 %v", b, a, got, want)
			}
		}
	}
	// 三处具体档位单独点名，防止上面的表被改成常量真/假后仍全绿。
	if !sameProfileNameGroup(config.ProfileMSSQL, config.ProfileOracle) {
		t.Error("MSSQL 与 Oracle 不同组：SQL 查询那张共用表里的撞名将漏判")
	}
	if sameProfileNameGroup(config.ProfileSSH, config.ProfileAPI) {
		t.Error("SSH 与 API 同组：两页各自的下拉互不影响，不该互相挡名")
	}
	if sameProfileNameGroup(config.ProfileMSSQL, config.ProfileSSH) {
		t.Error("数据库型与 SSH 同组：跟踪页与终端页各走单型表")
	}
}

// TestSSHAndAPICanShareAName 是「过度严格的全球唯一」那条实现的负对照：
// SSH 终端与 API 调试各走 ProfilesByType 的单型表（ssh_terminal/view.go:652、
// api_client/view.go:354），同名不会互相解析错，所以必须照常能存。
func TestSSHAndAPICanShareAName(t *testing.T) {
	ssh := []config.ConnectionProfile{
		{ID: "prof_ssh", Name: "关口机", Type: config.ProfileSSH, Host: "10.0.0.7", Port: 22, User: "ops"},
	}
	v, _ := seededView(t, CategoryAPI, ssh)

	v.Alias.Editor.SetText("关口机")
	v.BaseURL.Editor.SetText("http://10.0.0.7:8080/api")
	v.saveSelected()

	if strings.Contains(v.status, "同名") {
		t.Fatalf("SSH 与 API 同名被误拒: %q", v.status)
	}
	if !strings.Contains(v.status, "已加密保存") {
		t.Fatalf("跨组保存被拒，状态栏 = %q", v.status)
	}
	got := diskProfiles(t)
	if len(got) != 2 {
		t.Fatalf("磁盘回读 %d 条: %+v", len(got), got)
	}
	if got[0].Type != config.ProfileSSH || got[1].Type != config.ProfileAPI {
		t.Fatalf("回读类型串了: %+v", got)
	}
	if got[1].Name != "关口机" {
		t.Fatalf("API 那条名字 = %q", got[1].Name)
	}
}

// TestNewProfilePlaceholderStaysUnique 连点「新建」不该留下一堆同名占位项：
// 它们会随下一次保存整体写进 app_config.enc。
func TestNewProfilePlaceholderStaysUnique(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.store = nil // 本用例只看内存里的占位名，落盘由别的用例管。
	v.switchCategory(CategoryDB)

	want := []string{"新建数据库连接", "新建数据库连接 2", "新建数据库连接 3"}
	for i, w := range want {
		v.newProfile()
		if got := v.profiles[0].Name; got != w {
			t.Fatalf("第 %d 次新建得到 %q，期望 %q", i+1, got, w)
		}
	}
	for i := range v.profiles {
		if other := v.profileNameConflict(v.profiles[i]); other != nil {
			t.Fatalf("第 %d 条占位项与 %q（ID %q）同名，新建没避开已有名字", i, other.Name, other.ID)
		}
	}

	// 换一页签要从各自的前缀重新起算：SSH 那页不该被数据库页的占位项挤到 4。
	v.switchCategory(CategorySSH)
	v.newProfile()
	if got := v.profiles[0].Name; got != "新建 SSH 主机" {
		t.Fatalf("SSH 首条占位名 = %q，期望 %q", got, "新建 SSH 主机")
	}
}

// TestSaveStillAcceptsEditingUnrelatedField 正对照：只改目标地址、名字照旧，
// 保存必须照常落盘。少了这条，「一律拒绝保存」的实现能喂绿上面所有用例。
func TestSaveStillAcceptsEditingUnrelatedField(t *testing.T) {
	v, before := seededView(t, CategoryDB, gateProfiles())

	v.selected = 1
	v.loadSelectedIntoForm()
	v.Host.Editor.SetText("10.0.0.99")
	v.Port.Editor.SetText("1434")
	v.saveSelected()

	if !strings.Contains(v.status, "已加密保存") {
		t.Fatalf("合法保存被拒: %q", v.status)
	}
	after := readEncFile(t)
	if bytes.Equal(after, before) {
		t.Fatal("改了目标地址却没写盘：app_config.enc 一个字节都没变")
	}
	got := diskProfiles(t)
	if len(got) != 2 || got[1].Host != "10.0.0.99" || got[1].Port != 1434 {
		t.Fatalf("磁盘回读 = %+v，期望第二条改成 10.0.0.99:1434", got)
	}
	if got[1].Name != "HIS 灾备" || got[1].Password != "p@ss-b" {
		t.Fatalf("回读丢了名字或口令: %+v", got[1])
	}
}

// TestLegacyDuplicateUnblocksAfterRename 覆盖现场迁移路径：老文件里已经躺着两条同名
// 数据库资产。此时改它们的地址会被拒（歧义还在），改成不重名的写法必须马上能存——
// 否则操作员面对的是一个「怎么保存都说不」的界面。
func TestLegacyDuplicateUnblocksAfterRename(t *testing.T) {
	dup := []config.ConnectionProfile{
		{ID: "prof_a", Name: "HIS", Type: config.ProfileMSSQL, Host: "10.0.0.1", Port: 1433},
		{ID: "prof_b", Name: "HIS", Type: config.ProfileMSSQL, Host: "10.0.0.2", Port: 1433},
	}
	v, before := seededView(t, CategoryDB, dup)

	v.selected = 1
	v.loadSelectedIntoForm()
	v.Host.Editor.SetText("10.0.0.3")
	v.saveSelected()
	if !strings.Contains(v.status, "改名") {
		t.Fatalf("状态栏 = %q，没告诉操作员要靠改名解开", v.status)
	}
	if after := readEncFile(t); !bytes.Equal(after, before) {
		t.Fatalf("改地址这一次仍写了盘（%d → %d 字节）", len(before), len(after))
	}

	v.Alias.Editor.SetText("HIS 备")
	v.saveSelected()
	if !strings.Contains(v.status, "已加密保存") {
		t.Fatalf("改名后仍存不下: %q", v.status)
	}
	got := diskProfiles(t)
	if len(got) != 2 || got[1].Name != "HIS 备" || got[1].Host != "10.0.0.3" {
		t.Fatalf("磁盘回读 = %+v", got)
	}
}
