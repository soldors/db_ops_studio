package diagnostics

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// useAPIDebugLog 把开关与目录切到测试自己的临时目录，并在用例结束后复原：
// 开关是进程内的 atomic，目录是全局真值，不复原会污染同一包里的后续用例。
func useAPIDebugLog(t *testing.T, enabled bool) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		SetAPIDebugLog(false)
		SetLogDir("")
	})
	SetAPIDebugLog(enabled)
	SetLogDir(dir)
	return dir
}

// TestAPIDebugLogDisabledWritesNothing 钉 §6.17.6 闸门 4 的字面要求：关掉时断言
// 「路径不存在」而不是「文件为空」。开关若被搬进 OpenLogAppend、或日志句柄改成
// 常驻，就会先建目录再留一个空文件——这条会红，而"内容为空"那条不会。
func TestAPIDebugLogDisabledWritesNothing(t *testing.T) {
	dir := useAPIDebugLog(t, false)
	APIDebugLog(APIDebugEntry{
		At:     time.Date(2026, 9, 20, 10, 0, 0, 0, time.Local),
		Method: "GET",
		URL:    "https://api.test/patients/1",
		Status: 200,
	})
	if _, err := os.Stat(dir); err == nil {
		entries, _ := os.ReadDir(dir)
		if len(entries) > 0 {
			t.Fatalf("开关关着却写出了东西：%v", entries)
		}
	}
	if _, err := os.Stat(APIDebugLogPath()); !os.IsNotExist(err) {
		t.Fatalf("开关关着但 %s 的 stat 返回 %v，期望不存在", APIDebugLogPath(), err)
	}
}

// TestAPIDebugLogRotatesByMonth 是「按月」这条的可断言形式：月份取自记录自己的时间，
// 所以同一进程里能同时造出两个月的文件，不需要改时钟。
func TestAPIDebugLogRotatesByMonth(t *testing.T) {
	dir := useAPIDebugLog(t, true)
	january := time.Date(2026, 1, 5, 8, 30, 0, 0, time.Local)
	september := time.Date(2026, 9, 20, 10, 0, 0, 0, time.Local)
	APIDebugLog(APIDebugEntry{At: january, Method: "GET", URL: "https://api.test/jan", Status: 200, Duration: 1200 * time.Millisecond})
	APIDebugLog(APIDebugEntry{At: september, Method: "POST", URL: "https://api.test/sep", Status: 500, Error: "connection reset"})

	janPath := filepath.Join(dir, "api-debug-202601.log")
	sepPath := filepath.Join(dir, "api-debug-202609.log")
	janBody := readAPILog(t, janPath)
	sepBody := readAPILog(t, sepPath)

	if !strings.Contains(janBody, "https://api.test/jan") || strings.Contains(janBody, "https://api.test/sep") {
		t.Fatalf("1 月的文件串月了：%s", janBody)
	}
	if !strings.Contains(sepBody, "https://api.test/sep") || strings.Contains(sepBody, "https://api.test/jan") {
		t.Fatalf("9 月的文件串月了：%s", sepBody)
	}
	// 记录头部要能直接读出结论，省得排查时还要人肉算时间。
	if !strings.Contains(janBody, "GET https://api.test/jan -> 200 (1200ms)") {
		t.Fatalf("1 月记录头部不对：%s", janBody)
	}
	if !strings.Contains(sepBody, "POST https://api.test/sep -> 500 (0ms)") || !strings.Contains(sepBody, "错误:") {
		t.Fatalf("9 月记录没带上错误：%s", sepBody)
	}
	// 这份日志也在「日志存放位置」的跟随范围内（logPath 一条真值）。
	if got := APIDebugLogPath(); filepath.Dir(got) != dir {
		t.Fatalf("当前月份的路径=%s，期望目录 %s", got, dir)
	}
}

// TestAPIDebugLogTruncatesBody 钉两处：① 上限是 16KB 这个量而不是 8MiB
// （复用了 defaultMaxBodyBytes 就等于每次请求往磁盘写十几 MiB）；
// ② 截断要退到 UTF-8 码位边界，中文正文截半截会在日志里留乱码。
func TestAPIDebugLogTruncatesBody(t *testing.T) {
	t.Run("ascii 正文截在 16384", func(t *testing.T) {
		dir := useAPIDebugLog(t, true)
		body := strings.Repeat("A", apiDebugMaxBodyBytes+4096)
		APIDebugLog(APIDebugEntry{
			At:           time.Date(2026, 9, 20, 10, 0, 0, 0, time.Local),
			Method:       "GET",
			URL:          "https://api.test/report",
			ResponseBody: body,
		})
		content := readAPILog(t, filepath.Join(dir, "api-debug-202609.log"))
		if !strings.Contains(content, "本条只写前 16384 字节") {
			t.Fatalf("截断说明不对，正文长度=%d", len(content))
		}
		if strings.Contains(content, strings.Repeat("A", 16385)) {
			t.Fatal("正文没被截住")
		}
	})

	t.Run("中文正文退到码位边界", func(t *testing.T) {
		dir := useAPIDebugLog(t, true)
		// 每个汉字 3 字节：16384 落在第 5462 个字的中间，必须退回 16383。
		body := strings.Repeat("患者记录", (apiDebugMaxBodyBytes/3)+8)
		APIDebugLog(APIDebugEntry{
			At:           time.Date(2026, 9, 20, 10, 0, 0, 0, time.Local),
			Method:       "GET",
			URL:          "https://api.test/patients",
			ResponseBody: body,
		})
		content := readAPILog(t, filepath.Join(dir, "api-debug-202609.log"))
		if !strings.Contains(content, "本条只写前 16383 字节") {
			t.Fatalf("截断点没退到码位边界，日志总长=%d，截断说明=%q", len(content), truncationNote(content))
		}
		if !utf8.ValidString(content) {
			t.Fatal("日志里留下了半个汉字（非法 UTF-8 字节序列）")
		}
	})

	t.Run("空正文写占位而不是漏掉小节", func(t *testing.T) {
		dir := useAPIDebugLog(t, true)
		APIDebugLog(APIDebugEntry{
			At:     time.Date(2026, 9, 20, 10, 0, 0, 0, time.Local),
			Method: "GET",
			URL:    "https://api.test/ping",
			Status: 204,
		})
		content := readAPILog(t, filepath.Join(dir, "api-debug-202609.log"))
		for _, section := range []string{"请求头:", "请求体:", "响应头:", "响应体:"} {
			if !strings.Contains(content, section+"\n(空)") {
				t.Fatalf("缺了 %s 小节或空值没写占位：%s", section, content)
			}
		}
	})
}

func readAPILog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s: %v", path, err)
	}
	return string(data)
}

// truncationNote 取出日志里那行「…（正文共 N 字节，本条只写前 M 字节）」，
// 断言失败时直接给出实测的截断点，不用再去数偏移。
func truncationNote(content string) string {
	index := strings.Index(content, "…（正文共")
	if index < 0 {
		return "(没有截断说明)"
	}
	if end := strings.IndexByte(content[index:], '\n'); end >= 0 {
		return content[index : index+end]
	}
	return content[index:]
}
