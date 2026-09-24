package config

import (
	"strings"
	"testing"
)

// 引擎下拉框存的是「类型」而不是「下标」，前提是所有读写点都查同一张表。
// 下标一旦错位，postgresql 会被静默改写成 mssql，所以顺序本身要锁住。
func TestDatabaseProfileTypesOrder(t *testing.T) {
	want := []ProfileType{ProfileMSSQL, ProfileOracle, ProfileMySQL, ProfilePostgres}
	if len(DatabaseProfileTypes) != len(want) {
		t.Fatalf("DatabaseProfileTypes 长度 = %d，期望 %d", len(DatabaseProfileTypes), len(want))
	}
	for i, w := range want {
		if DatabaseProfileTypes[i] != w {
			t.Errorf("DatabaseProfileTypes[%d] = %q，期望 %q（已有下标不可变动）", i, DatabaseProfileTypes[i], w)
		}
	}
}

func TestProfileTypePredicates(t *testing.T) {
	cases := []struct {
		typ      ProfileType
		known    bool
		database bool
	}{
		{ProfileMSSQL, true, true},
		{ProfileOracle, true, true},
		{ProfileMySQL, true, true},
		{ProfilePostgres, true, true},
		{ProfileAPI, true, false},
		{ProfileSSH, true, false},
		{ProfileType(""), false, false},
		{ProfileType("db2"), false, false},
		// 大小写敏感：落盘的是 "postgresql"，"PostgreSQL" 必须是未知类型而不是新枚举。
		{ProfileType("PostgreSQL"), false, false},
	}
	for _, c := range cases {
		if got := c.typ.Known(); got != c.known {
			t.Errorf("%q.Known() = %v，期望 %v", c.typ, got, c.known)
		}
		if got := c.typ.IsDatabase(); got != c.database {
			t.Errorf("%q.IsDatabase() = %v，期望 %v", c.typ, got, c.database)
		}
	}
}

func TestConnectionProfileValidateType(t *testing.T) {
	for _, typ := range AllProfileTypes {
		p := ConnectionProfile{ID: "p1", Name: "资产", Type: typ}
		if err := p.Validate(); err != nil {
			t.Errorf("类型 %q 应通过校验，得到 %v", typ, err)
		}
	}
	// 负对照：未知类型必须报错，否则它会穿过设置中心、在下游 default 分支里
	// 被当成 MSSQL 处理（界面照常工作，只是查询永远打在错误的方言上）。
	for _, typ := range []ProfileType{"", "db2", "mssql "} {
		p := ConnectionProfile{ID: "p1", Name: "资产", Type: typ}
		err := p.Validate()
		if err == nil {
			t.Fatalf("类型 %q 应被拒绝，却通过了校验", typ)
		}
		if typ != "" && !strings.Contains(err.Error(), string(typ)) {
			t.Errorf("错误信息应包含被拒绝的类型 %q，得到 %v", typ, err)
		}
	}
}

// 未知类型不能落盘：Upsert 是设置中心唯一的写入口。
func TestProfileStoreUpsertRejectsUnknownType(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	key, err := LoadOrCreateMasterKey()
	if err != nil {
		t.Fatalf("LoadOrCreateMasterKey: %v", err)
	}
	store, err := NewProfileStore(key)
	if err != nil {
		t.Fatalf("NewProfileStore: %v", err)
	}
	if err := store.Upsert(ConnectionProfile{ID: "bad", Name: "未知类型", Type: ProfileType("db2")}); err == nil {
		t.Fatal("Upsert 接受了未知类型 db2")
	}
	profiles, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(profiles) != 0 {
		t.Fatalf("被拒绝的 profile 仍写进了存储，得到 %d 条", len(profiles))
	}
	// postgresql 是已知类型，同一条路径必须写得进去。
	if err := store.Upsert(ConnectionProfile{ID: "pg", Name: "PG", Type: ProfilePostgres, Host: "localhost", Port: 5432}); err != nil {
		t.Fatalf("Upsert postgresql: %v", err)
	}
	profiles, err = store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(profiles) != 1 || profiles[0].Type != ProfilePostgres {
		t.Fatalf("读回 = %+v，期望 1 条 postgresql", profiles)
	}
}
