package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
)

// ProfileType 枚举 6 大模块中的连接类型。
type ProfileType string

const (
	ProfileMSSQL    ProfileType = "mssql"
	ProfileOracle   ProfileType = "oracle"
	ProfileMySQL    ProfileType = "mysql"
	ProfilePostgres ProfileType = "postgresql"
	ProfileAPI      ProfileType = "api"
	ProfileSSH      ProfileType = "ssh"

	// InternalMSSQLAppName identifies SQL connections opened by DB & Ops Studio.
	// The SQL tracker uses it to hide the tool's own metadata and polling SQL.
	InternalMSSQLAppName = "DBOpsStudio2026"
	// InternalOracleProgramName is sent to Oracle as the client program name
	// so the Oracle profiler can exclude its own monitoring SQL.
	InternalOracleProgramName = "DBOpsStudio2026"
	// InternalPostgresAppName is sent to PostgreSQL as application_name so it
	// can be recognised in pg_stat_activity the same way as the other engines.
	InternalPostgresAppName = "DBOpsStudio2026"
)

// DatabaseProfileTypes lists the SQL-server profile types in UI order.
// It is the single source of truth for the settings engine dropdown, the
// "database" asset filter and every ProfilesByTypes call, so adding a dialect
// means appending here only. Existing indexes must stay stable: the dropdown
// writes the value it points at, not the row the user saw.
var DatabaseProfileTypes = []ProfileType{
	ProfileMSSQL,
	ProfileOracle,
	ProfileMySQL,
	ProfilePostgres,
}

// AllProfileTypes lists every accepted Profile.Type, in UI order.
var AllProfileTypes = append(append([]ProfileType{}, DatabaseProfileTypes...),
	ProfileAPI, ProfileSSH)

// Known reports whether the type is one this build understands.
// A profile loaded from a newer config file fails here rather than silently
// falling into a dialect-specific default branch.
func (t ProfileType) Known() bool {
	for _, known := range AllProfileTypes {
		if t == known {
			return true
		}
	}
	return false
}

// IsDatabase reports whether the type is a SQL engine that the query,
// profiler and settings "database" tabs all treat as one family.
func (t ProfileType) IsDatabase() bool {
	for _, db := range DatabaseProfileTypes {
		if t == db {
			return true
		}
	}
	return false
}

// profileCache 是全局 Profile 缓存，供设置中心与其他模块共享已保存的资产。
var profileCache struct {
	mu       sync.RWMutex
	profiles []ConnectionProfile
	loaded   bool
}

// LoadProfiles 返回当前已保存的全部 Profile。
// 首次调用会从 %APPDATA%\DBOpsStudio2026\app_config.enc 解密加载。
func LoadProfiles() []ConnectionProfile {
	profileCache.mu.RLock()
	if profileCache.loaded {
		out := cloneProfiles(profileCache.profiles)
		profileCache.mu.RUnlock()
		return out
	}
	profileCache.mu.RUnlock()

	key, err := LoadOrCreateMasterKey()
	if err != nil {
		return nil
	}
	store, err := NewProfileStore(key)
	if err != nil {
		return nil
	}
	profiles, err := store.Load()
	if err != nil {
		return nil
	}
	SetProfiles(profiles)
	return profiles
}

// SetProfiles 更新全局 Profile 缓存。
func SetProfiles(profiles []ConnectionProfile) {
	profileCache.mu.Lock()
	defer profileCache.mu.Unlock()
	profileCache.profiles = cloneProfiles(profiles)
	profileCache.loaded = true
}

func cloneProfiles(profiles []ConnectionProfile) []ConnectionProfile {
	out := append([]ConnectionProfile(nil), profiles...)
	for i := range out {
		if profiles[i].Options != nil {
			out[i].Options = make(map[string]string, len(profiles[i].Options))
			for key, value := range profiles[i].Options {
				out[i].Options[key] = value
			}
		}
	}
	return out
}

// ProfilesByType 返回指定类型的 Profile 列表。
func ProfilesByType(typ ProfileType) []ConnectionProfile {
	return ProfilesByTypes(typ)
}

// ProfilesByTypes 返回匹配任意类型的 Profile 列表。
func ProfilesByTypes(types ...ProfileType) []ConnectionProfile {
	all := LoadProfiles()
	if len(types) == 0 {
		return all
	}
	want := make(map[ProfileType]bool, len(types))
	for _, t := range types {
		want[t] = true
	}
	var out []ConnectionProfile
	for _, p := range all {
		if want[p.Type] {
			out = append(out, p)
		}
	}
	return out
}

// ProfileNames 返回 Profile 名称列表，供各模块 SelectBox 使用。
func ProfileNames(profiles []ConnectionProfile) []string {
	names := make([]string, 0, len(profiles))
	for _, p := range profiles {
		if p.Name != "" {
			names = append(names, p.Name)
		}
	}
	return names
}

// ConnectionProfile 是保存在 app_config.enc 中的实例配置。
// Password 仅在内存中明文存在；落盘前会经过 AES-256-GCM 加密。
type ConnectionProfile struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Type     ProfileType       `json:"type"`
	Host     string            `json:"host"`
	Port     int               `json:"port"`
	User     string            `json:"user,omitempty"`
	Password string            `json:"password,omitempty"`
	Database string            `json:"database,omitempty"`
	Service  string            `json:"service,omitempty"`
	BaseURL  string            `json:"base_url,omitempty"`
	Token    string            `json:"token,omitempty"`
	Options  map[string]string `json:"options,omitempty"`
}

// Option 读一个连接级附加参数。SSL 那几个键全都可能整键缺席（缺席与空串在两家的
// 驱动里语义不同，见 dsn.go），所以取值统一走这里，不在各处重复判空。
func (p ConnectionProfile) Option(key string) string {
	return p.Options[key]
}

// OracleService returns the configured Oracle service name, accepting legacy
// profiles that stored it in Database or in Options.
func (p ConnectionProfile) OracleService() string {
	if p.Service != "" {
		return p.Service
	}
	if p.Database != "" {
		return p.Database
	}
	if p.Options != nil {
		if s := p.Options["service_name"]; s != "" {
			return s
		}
		return p.Options["service"]
	}
	return ""
}

func (p ConnectionProfile) OracleSID() string {
	if p.Options != nil {
		return p.Options["sid"]
	}
	return ""
}

// Validate 执行最小合法性校验。
func (p *ConnectionProfile) Validate() error {
	if p == nil {
		return errors.New("config: profile 为空")
	}
	if p.ID == "" {
		return errors.New("config: profile.id 不能为空")
	}
	if p.Name == "" {
		return errors.New("config: profile.name 不能为空")
	}
	if p.Type == "" {
		return errors.New("config: profile.type 不能为空")
	}
	if !p.Type.Known() {
		return fmt.Errorf("config: profile.type 未知连接类型 %q", string(p.Type))
	}
	return nil
}

// ProfileStore 负责 app_config.enc 的加密读写。
type ProfileStore struct {
	key []byte
}

// NewProfileStore 创建 ProfileStore；key 通常来自 LoadOrCreateMasterKey。
func NewProfileStore(key []byte) (*ProfileStore, error) {
	if len(key) != 32 {
		return nil, errors.New("config: 主密钥必须为 32 字节")
	}
	return &ProfileStore{key: key}, nil
}

// Save 将 profiles 整体加密写入 app_config.enc。
func (s *ProfileStore) Save(profiles []ConnectionProfile) error {
	if s == nil || s.key == nil {
		return errors.New("config: ProfileStore 未初始化")
	}
	if err := guardSharedWrite(encFileName); err != nil {
		return err
	}
	path, err := EncFilePath()
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(profiles, "", "  ")
	if err != nil {
		return err
	}
	enc, err := EncryptSecret(s.key, raw)
	if err != nil {
		return err
	}
	return writeAtomicFile(path, enc)
}

// Load 从 app_config.enc 解密并反序列化全部 profiles。
func (s *ProfileStore) Load() ([]ConnectionProfile, error) {
	if s == nil || s.key == nil {
		return nil, errors.New("config: ProfileStore 未初始化")
	}
	path, err := EncFilePath()
	if err != nil {
		return nil, err
	}
	enc, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []ConnectionProfile{}, nil
		}
		return nil, err
	}
	raw, err := DecryptSecret(s.key, enc)
	if err != nil {
		return nil, err
	}
	var profiles []ConnectionProfile
	if err := json.Unmarshal(raw, &profiles); err != nil {
		return nil, err
	}
	return profiles, nil
}

// Upsert 新增或按 ID 更新单个 profile 并保存。
func (s *ProfileStore) Upsert(p ConnectionProfile) error {
	if err := p.Validate(); err != nil {
		return err
	}
	profiles, err := s.Load()
	if err != nil {
		return err
	}
	found := false
	for i := range profiles {
		if profiles[i].ID == p.ID {
			profiles[i] = p
			found = true
			break
		}
	}
	if !found {
		profiles = append(profiles, p)
	}
	return s.Save(profiles)
}

// Delete 按 ID 删除 profile 并保存。
func (s *ProfileStore) Delete(id string) error {
	profiles, err := s.Load()
	if err != nil {
		return err
	}
	out := profiles[:0]
	for _, p := range profiles {
		if p.ID != id {
			out = append(out, p)
		}
	}
	return s.Save(out)
}
