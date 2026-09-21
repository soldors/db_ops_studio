package api_client

import (
	"strings"
	"time"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
)

// favoritesFileName 是请求收藏的密文文件名。收藏里带着 Token、Basic 口令与 API Key，
// 因此按敏感数据走 AES-256-GCM，而不是 app_settings.json。
const favoritesFileName = "api_favorites.enc"

// maxFavorites 收藏条数上限，超出时淘汰最靠前的（最早收藏的）一条。
const maxFavorites = 200

// bodyModeOptions / authModeOptions 是下拉框的显示项，
// 与 addTab 共用，保证「按名字回填选中项」和「按模式算出下标」不会各自漂移。
var (
	bodyModeOptions = []string{"None", "JSON", "XML", "Text", "Form URL Encoded", "Multipart"}
	authModeOptions = []string{"Inherit", "None", "Bearer Token", "Basic Auth", "API Key"}
)

// SavedRequest 是一条持久化的请求收藏：请求快照 + 所属环境 + 展示名。
type SavedRequest struct {
	Name    string
	At      time.Time
	EnvName string
	Spec    RequestSpec
}

// favoriteNameFor 由方法与 URL 生成默认收藏名，也用作去重键：
// 同一条请求再次收藏时覆盖而不是追加。
func favoriteNameFor(method, rawURL string) string {
	s := strings.Join(strings.Fields(method+" "+rawURL), " ")
	return strings.TrimSpace(s)
}

// upsertFavorite 按 Name 覆盖已有条目，否则追加；超过 limit 时截断最前部的条目。
func upsertFavorite(items []SavedRequest, item SavedRequest, limit int) []SavedRequest {
	if item.Name == "" || limit <= 0 {
		return items
	}
	for i, existing := range items {
		if existing.Name == item.Name {
			items[i] = item
			return items
		}
	}
	items = append(items, item)
	if len(items) > limit {
		items = items[len(items)-limit:]
	}
	return items
}

// removeFavorite 按 Name 删除一条收藏。
func removeFavorite(items []SavedRequest, name string) []SavedRequest {
	for i, existing := range items {
		if existing.Name == name {
			return append(items[:i], items[i+1:]...)
		}
	}
	return items
}

// indexOfName 返回收藏在列表中的位置，未收藏时返回 -1。
func indexOfName(items []SavedRequest, name string) int {
	for i, existing := range items {
		if existing.Name == name {
			return i
		}
	}
	return -1
}

// loadFavorites 从密文文件读取收藏；文件不存在时返回空列表。
func loadFavorites() ([]SavedRequest, error) {
	var items []SavedRequest
	if _, err := config.LoadEncryptedJSON(favoritesFileName, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// saveFavorites 整体加密写回密文文件。
func saveFavorites(items []SavedRequest) error {
	return config.SaveEncryptedJSON(favoritesFileName, items)
}

// bodyModeIndex 返回 BodyMode 在下拉框中的下标，未知值回落到 None。
func bodyModeIndex(mode BodyMode) int {
	for i, label := range bodyModeOptions {
		if bodyModeFor(label) == mode {
			return i
		}
	}
	return 0
}

// authModeIndex 返回 AuthMode 在下拉框中的下标，未知值回落到 Inherit。
func authModeIndex(mode AuthMode) int {
	for i, candidate := range []AuthMode{AuthInherit, AuthNone, AuthBearer, AuthBasic, AuthAPIKey} {
		if candidate == mode {
			return i
		}
	}
	return 0
}

// Summary 是收藏条目第二行的简短描述。
func (s SavedRequest) Summary() string {
	parts := []string{s.Spec.Method}
	if s.EnvName != "" {
		parts = append(parts, s.EnvName)
	}
	if !s.At.IsZero() {
		parts = append(parts, s.At.Format("01-02 15:04"))
	}
	return strings.Join(parts, " · ")
}

// ensureFavorites 在第一次需要时解密读取收藏文件，之后只使用内存副本。
// 读取失败会记录到 favoritesErr，后续写入一律跳过，免得用空列表覆盖掉旧数据。
func (v *View) ensureFavorites() {
	if v.favoritesLoaded {
		return
	}
	v.favoritesLoaded = true
	items, err := loadFavorites()
	if err != nil {
		v.favoritesErr = err.Error()
		return
	}
	v.favorites = items
}

// toggleFavorite 收藏或取消当前请求。方法 + URL 相同视为同一条，
// 重复收藏时覆盖而不是追加。
func (v *View) toggleFavorite() {
	page := v.currentTab()
	if page == nil {
		return
	}
	v.ensureFavorites()
	if v.favoritesErr != "" {
		v.status = "请求收藏不可用：" + v.favoritesErr
		return
	}
	if strings.TrimSpace(page.URL.Text()) == "" {
		v.status = "请先填写请求 URL 再收藏"
		return
	}
	name := favoriteNameFor(page.Method, page.URL.Text())
	if indexOfName(v.favorites, name) >= 0 {
		v.favorites = removeFavorite(v.favorites, name)
		v.status = "已取消收藏 " + name
	} else {
		v.favorites = upsertFavorite(v.favorites, SavedRequest{
			Name:    name,
			At:      time.Now(),
			EnvName: page.EnvName,
			Spec:    v.buildSpec(page),
		}, maxFavorites)
		v.status = "已收藏 " + name
	}
	v.persistFavorites()
}

// deleteFavorite 删除一条收藏并写回密文文件。
func (v *View) deleteFavorite(name string) {
	v.ensureFavorites()
	if v.favoritesErr != "" {
		v.status = "请求收藏不可用：" + v.favoritesErr
		return
	}
	before := len(v.favorites)
	v.favorites = removeFavorite(v.favorites, name)
	if len(v.favorites) == before {
		return
	}
	v.status = "已删除收藏 " + name
	v.persistFavorites()
}

// persistFavorites 把内存副本整体加密写回；失败时冻结收藏功能并报出原因。
func (v *View) persistFavorites() {
	if err := saveFavorites(v.favorites); err != nil {
		v.favoritesErr = err.Error()
		v.status = "请求收藏保存失败：" + err.Error()
	}
}

// ensureFavRows 让行控件数量跟上收藏条数。
func (v *View) ensureFavRows(n int) {
	for len(v.favRows) < n {
		remove := components.NewIconButton(icons.IconTrash, "删除这条收藏")
		remove.Ghost = true
		v.favRows = append(v.favRows, &favoriteRow{remove: remove})
	}
	if len(v.favRows) > n {
		v.favRows = v.favRows[:n]
	}
}

// applyFavorite 把收藏的请求快照回填到当前标签页。
func (v *View) applyFavorite(item SavedRequest) {
	page := v.currentTab()
	if page == nil {
		return
	}
	page.Method = item.Spec.Method
	page.URL.SetText(item.Spec.URL)
	page.EnvName = item.EnvName
	page.Params = kvRowsFrom(item.Spec.Params, v.removeParam)
	page.Headers = kvRowsFrom(item.Spec.Headers, v.removeHeader)
	page.Body.SetText(item.Spec.Body)
	page.BodyMode.Selected = bodyModeIndex(item.Spec.BodyMode)
	page.AuthMode.Selected = authModeIndex(item.Spec.Auth.Mode)
	page.Auth = item.Spec.Auth
	page.AuthToken.SetText(item.Spec.Auth.Token)
	page.AuthUser.SetText(item.Spec.Auth.Username)
	page.AuthPass.SetText(item.Spec.Auth.Password)
	page.AuthKey.SetText(item.Spec.Auth.Key)
	page.AuthValue.SetText(item.Spec.Auth.Value)
	v.historyOpen = false
	v.status = "已载入收藏 " + item.Name
	v.syncToolbar()
}

// kvRowsFrom 按保存的 KV 重建一行行编辑器。
func kvRowsFrom(kvs []KV, remove func(*kvEditorRow)) []*kvEditorRow {
	rows := make([]*kvEditorRow, 0, len(kvs))
	for _, kv := range kvs {
		rows = append(rows, newKVRowWith(kv, remove))
	}
	return rows
}
