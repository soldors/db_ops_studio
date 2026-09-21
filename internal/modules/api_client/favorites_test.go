package api_client

import (
	"bytes"
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

func TestFavoriteNameForCollapsesWhitespace(t *testing.T) {
	if got := favoriteNameFor(" GET ", "  https://x/a   ?b=1 "); got != "GET https://x/a ?b=1" {
		t.Fatalf("favoriteNameFor = %q", got)
	}
	if got := favoriteNameFor("GET", "   "); got != "GET" {
		t.Fatalf("空 URL 的名字 = %q", got)
	}
}

func TestUpsertFavoriteOverwritesAndEvicts(t *testing.T) {
	var items []SavedRequest
	for i := 0; i < 5; i++ {
		items = upsertFavorite(items, SavedRequest{Name: string(rune('a' + i)), At: time.Unix(int64(i), 0)}, 3)
	}
	if len(items) != 3 || items[0].Name != "c" || items[2].Name != "e" {
		t.Fatalf("超上限后应保留最新的 3 条: %#v", namesOf(items))
	}

	items = upsertFavorite(items, SavedRequest{Name: "d", At: time.Unix(99, 0)}, 3)
	if len(items) != 3 || items[1].Name != "d" || !items[1].At.Equal(time.Unix(99, 0)) {
		t.Fatalf("同名应原位覆盖而不是追加: %#v", namesOf(items))
	}

	if got := upsertFavorite(items, SavedRequest{}, 3); len(got) != 3 {
		t.Fatalf("无名收藏不应入列表: %#v", namesOf(got))
	}

	items = removeFavorite(items, "c")
	if indexOfName(items, "c") != -1 || len(items) != 2 {
		t.Fatalf("删除后 = %#v", namesOf(items))
	}
	if got := removeFavorite(items, "missing"); len(got) != 2 {
		t.Fatalf("删除不存在的条目不应改变列表: %#v", namesOf(got))
	}
}

func TestBodyAndAuthModeIndexRoundTrip(t *testing.T) {
	for _, mode := range []BodyMode{BodyNone, BodyJSON, BodyXML, BodyText, BodyForm, BodyMulti} {
		if idx := bodyModeIndex(mode); idx < 0 || idx >= len(bodyModeOptions) || bodyModeFor(bodyModeOptions[idx]) != mode {
			t.Fatalf("bodyModeIndex(%q)=%d 与选项 %q 不一致", mode, idx, safeLabel(bodyModeOptions, idx))
		}
	}
	for _, mode := range []AuthMode{AuthInherit, AuthNone, AuthBearer, AuthBasic, AuthAPIKey} {
		if idx := authModeIndex(mode); idx < 0 || idx >= len(authModeOptions) {
			t.Fatalf("authModeIndex(%q)=%d 越界", mode, idx)
		}
	}
	if idx := bodyModeIndex("unknown"); idx != 0 {
		t.Fatalf("未知 BodyMode 应回落到 None, got %d", idx)
	}
	if idx := authModeIndex("unknown"); idx != 0 {
		t.Fatalf("未知 AuthMode 应回落到 Inherit, got %d", idx)
	}
}

func TestViewFavoritesPersistEncrypted(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)

	v := NewView()
	defer v.Shutdown(context.Background())
	page := v.currentTab()
	page.EnvName = "本地环境"
	page.Method = "POST"
	page.URL.SetText("https://api.test/orders")
	page.BodyMode.Selected = 1 // JSON
	page.Body.SetText(`{"id":1}`)
	page.AuthMode.Selected = 2 // Bearer Token
	page.AuthToken.SetText("tok-abc")
	page.Params = append(page.Params, newKVRowWith(KV{Enabled: true, Key: "trace", Value: "1"}, v.removeParam))
	page.Headers = append(page.Headers, newKVRowWith(KV{Enabled: true, Key: "X-Tenant", Value: "acme"}, v.removeHeader))

	v.toggleFavorite()
	if v.favoritesErr != "" {
		t.Fatalf("收藏失败: %v", v.favoritesErr)
	}
	if len(v.favorites) != 1 {
		t.Fatalf("favorites = %d, want 1", len(v.favorites))
	}

	raw, err := os.ReadFile(filepath.Join(dir, config.AppDirName, favoritesFileName))
	if err != nil {
		t.Fatalf("收藏未落盘: %v", err)
	}
	if bytes.Contains(raw, []byte("tok-abc")) {
		t.Fatal("Token 以明文写进了磁盘")
	}

	// 另一个实例（模拟重启）应能从密文恢复并完整回填到标签页。
	v2 := NewView()
	defer v2.Shutdown(context.Background())
	v2.ensureFavorites()
	if v2.favoritesErr != "" || len(v2.favorites) != 1 {
		t.Fatalf("重启后收藏 = %d 条, err=%v", len(v2.favorites), v2.favoritesErr)
	}
	target := v2.currentTab()
	v2.applyFavorite(v2.favorites[0])
	if target.Method != "POST" || target.URL.Text() != "https://api.test/orders" || target.EnvName != "本地环境" {
		t.Fatalf("回填请求行失败: %s %s %s", target.Method, target.URL.Text(), target.EnvName)
	}
	if target.Body.Text() != `{"id":1}` || target.BodyMode.Current() != "JSON" {
		t.Fatalf("回填 Body 失败: %q / %q", target.Body.Text(), target.BodyMode.Current())
	}
	if target.AuthMode.Current() != "Bearer Token" || target.AuthToken.Text() != "tok-abc" {
		t.Fatalf("回填鉴权失败: %q / %q", target.AuthMode.Current(), target.AuthToken.Text())
	}
	if len(target.Params) != 1 || target.Params[0].key.Text() != "trace" || !target.Params[0].enabled.Value {
		t.Fatalf("回填参数失败: %d 行", len(target.Params))
	}
	if len(target.Headers) != 1 || target.Headers[0].key.Text() != "X-Tenant" || target.Headers[0].value.Text() != "acme" {
		t.Fatalf("回填请求头失败: %d 行", len(target.Headers))
	}
	if v2.historyOpen {
		t.Fatal("载入收藏后应收起抽屉")
	}
	if !v2.Star.Active {
		t.Fatal("当前请求已在收藏里，星标应显示为已收藏")
	}

	// 再点一次星标：取消收藏，并同步写回磁盘。
	v2.toggleFavorite()
	if len(v2.favorites) != 0 || v2.favoritesErr != "" {
		t.Fatalf("取消收藏失败: %d 条, err=%v", len(v2.favorites), v2.favoritesErr)
	}
	again, err := loadFavorites()
	if err != nil {
		t.Fatalf("loadFavorites: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("磁盘上仍有 %d 条收藏", len(again))
	}
}

func TestViewFavoriteRejectsEmptyURL(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	defer v.Shutdown(context.Background())
	v.toggleFavorite()
	if len(v.favorites) != 0 {
		t.Fatalf("空 URL 不应生成收藏: %#v", namesOf(v.favorites))
	}
	if v.status != "请先填写请求 URL 再收藏" {
		t.Fatalf("status = %q", v.status)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("APPDATA"), config.AppDirName, favoritesFileName)); err == nil {
		t.Fatal("没有收藏时不应创建密文文件")
	}
}

func TestViewDrawerLayoutKeepsBothSections(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	defer v.Shutdown(context.Background())
	th := theme.New()
	v.currentTab().URL.SetText("https://api.test/a")
	v.toggleFavorite()
	v.history = append(v.history, sessionHistory{At: time.Now(), Method: "GET", URL: "https://api.test/b", StatusCode: 200})
	v.historyOpen = true

	gtx := gio.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: gio.Exact(image.Pt(1200, 700)),
	}
	if dims := v.Layout(gtx, th); dims.Size.X != 1200 || dims.Size.Y != 700 {
		t.Fatalf("整窗布局 = %+v, want 1200x700", dims.Size)
	}

	box := gio.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: gio.Exact(image.Pt(210, 340)),
	}
	if dims := v.layoutFavorites(box, th); dims.Size.Y == 0 {
		t.Fatal("收藏分区没有高度，抽屉会被压扁")
	}
	if dims := v.layoutRecentHistory(box, th); dims.Size.Y == 0 {
		t.Fatal("最近请求分区没有高度")
	}
	if dims := v.layoutDrawerDivider(box); dims.Size.Y != 1 || dims.Size.X != 210 {
		t.Fatalf("分隔线尺寸 = %+v, want 210x1", dims.Size)
	}

	v.favoritesErr = "主密钥不匹配"
	if dims := v.layoutFavorites(box, th); dims.Size.Y == 0 {
		t.Fatal("收藏读取失败时也应渲染出提示")
	}
}

func namesOf(items []SavedRequest) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Name)
	}
	return out
}

func safeLabel(options []string, index int) string {
	if index < 0 || index >= len(options) {
		return "(越界)"
	}
	return options[index]
}
