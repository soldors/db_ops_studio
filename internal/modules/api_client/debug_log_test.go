package api_client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/diagnostics"
)

// useAPIDebugDir 把「API 调试日志」那一档和日志目录切到本用例自己的临时目录。
// 开关是进程内真值，不复原会带着下一用例走。
func useAPIDebugDir(t *testing.T, enabled bool) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		diagnostics.SetAPIDebugLog(false)
		diagnostics.SetLogDir("")
	})
	diagnostics.SetAPIDebugLog(enabled)
	diagnostics.SetLogDir(dir)
	return dir
}

// onlyAPIDebugLog 返回目录里那一份 api-debug-*.log。月份按运行时的钟点命名，
// 所以这里不拼月份名，改成「有且只有一份」——顺带钉住一个月一个文件。
func onlyAPIDebugLog(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读日志目录: %v", err)
	}
	var found []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "api-debug-") && strings.HasSuffix(entry.Name(), ".log") {
			found = append(found, filepath.Join(dir, entry.Name()))
		}
	}
	if len(found) != 1 {
		t.Fatalf("api-debug 日志份数=%d（%v），期望恰好 1 份", len(found), found)
	}
	return found[0]
}

// TestAPIDebugLogKeepsBearerTokenOffDisk 是 §6.17.6 闸门 3，本批最重要的一条。
//
// 走真实的 BuildRequest + DoRequest 而不是手拼一份 http.Header：redactHeader 红的是
// 「驱动真正发出去的那一份」，自己拼头就验不到 BuildRequest 注入的 Authorization。
// 服务端回调里记下收到的原值，是为了挡「请求其实没带凭据、于是日志里当然没有」这种
// 空转的绿灯。
func TestAPIDebugLogKeepsBearerTokenOffDisk(t *testing.T) {
	dir := useAPIDebugDir(t, true)
	const secret = "eyJhbGciOi-ui-gate-secret"
	var sawAuthorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuthorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Set-Cookie", "session=server-side-secret-value; Path=/")
		fmt.Fprint(w, `{"patient":"张三","note":"随访记录"}`)
	}))
	defer server.Close()

	spec := RequestSpec{Method: http.MethodGet, URL: server.URL + "/patients/1", Auth: AuthConfig{Mode: AuthBearer, Token: secret}, Timeout: 5 * time.Second}
	data, err := NewClient().DoRequest(context.Background(), spec, nil)
	if err != nil {
		t.Fatalf("DoRequest: %v", err)
	}
	logAPIDebug(data)
	if sawAuthorization != "Bearer "+secret {
		t.Fatalf("用例本身没跑对：服务端收到的 Authorization=%q，期望带 Bearer 明文", sawAuthorization)
	}

	path := onlyAPIDebugLog(t, dir)
	content := readFile(t, path)
	if strings.Contains(content, secret) {
		t.Fatalf("Bearer token 明文落盘了，文件=%s\n%s", path, content)
	}
	if !strings.Contains(content, "Authorization: ********") {
		t.Fatalf("请求头里的 Authorization 没被换成 ********：\n%s", content)
	}
	// 响应头也走同一份脱敏：Set-Cookie 的会话值不能进日志。
	if strings.Contains(content, "server-side-secret-value") {
		t.Fatalf("Set-Cookie 的会话值落盘了：\n%s", content)
	}
	if !strings.Contains(content, "Set-Cookie: ********") {
		t.Fatalf("Set-Cookie 没被脱敏：\n%s", content)
	}
	// 待拍 ⑤ 的选择：响应体要落盘，否则排查接口问题时信息不够。
	if !strings.Contains(content, "随访记录") {
		t.Fatalf("响应体没写进日志（这一条是明文落盘的取舍，副标题已明写）：\n%s", content)
	}
	if !strings.Contains(content, "GET "+server.URL+"/patients/1 -> 200") {
		t.Fatalf("记录头部没有 method/url/status：\n%s", content)
	}

	// 即时生效：关掉之后同进程再发一次并照常走到写日志那一行，文件一个字节都不该多。
	// 日志是追加式的，所以断言「本次追加的字节」而不是整份内容。
	diagnostics.SetAPIDebugLog(false)
	before := fileSize(t, path)
	data2, err := NewClient().DoRequest(context.Background(), spec, nil)
	if err != nil {
		t.Fatalf("第二次 DoRequest: %v", err)
	}
	logAPIDebug(data2)
	if after := fileSize(t, path); after != before {
		t.Fatalf("关掉后仍写入了 %d 字节（%d→%d），开关不是在调用点判的", after-before, before, after)
	}
}

// TestRedactValueCoversEveryCredentialKey 钉住 redactValue 的那七种键名。
// 日志侧的脱敏全靠它，少一种就是往磁盘上写明文；顺手改掉某一种键名也会在这里红。
func TestRedactValueCoversEveryCredentialKey(t *testing.T) {
	cases := []struct {
		key   string
		input string
		want  string
	}{
		{key: "Authorization", input: "Bearer plain-secret", want: "********"},
		{key: "X-Auth-Token", input: "plain-secret", want: "********"},
		{key: "client-secret", input: "plain-secret", want: "********"},
		{key: "X-User-Password", input: "plain-secret", want: "********"},
		{key: "Set-Cookie", input: "session=plain-secret", want: "********"},
		{key: "Api-Key", input: "plain-secret", want: "********"},
		{key: "X-API-Key", input: "plain-secret", want: "********"},
		{key: "Content-Type", input: "application/json", want: "application/json"},
	}
	for _, testCase := range cases {
		if got := redactValue(testCase.key, testCase.input); got != testCase.want {
			t.Fatalf("%s 的脱敏结果=%q，期望=%q", testCase.key, got, testCase.want)
		}
	}
	// 空值不参与脱敏：留一个空的敏感头不该在日志里凭空多出 ********，
	// 那会让排查的人以为发了个凭据。
	if got := redactValue("Authorization", ""); got != "" {
		t.Fatalf("空 Authorization 被写成 %q", got)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s: %v", path, err)
	}
	return string(data)
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return info.Size()
}
