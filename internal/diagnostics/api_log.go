package diagnostics

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// apiDebugMaxBodyBytes 是 API 调试日志里每段正文的截断上限。
//
// 刻意不复用 api_client 的 defaultMaxBodyBytes：那是「从网络读回多少」的量级（8 MiB），
// 一条日志里有请求体 + 响应体两段，跟着它走等于每次请求往磁盘写十几 MiB。
const apiDebugMaxBodyBytes = 16 << 10

// apiDebugMu 串行化同进程内的记录写：一次请求一条记录，整条一次 Fprint，
// 所以并发请求不会把两条记录的正文咬在一起。跨进程靠 O_APPEND。
var apiDebugMu sync.Mutex

// apiDebugOn 是「API 调试日志」开关的进程内真值。调用点每次请求读一次，
// 所以这一档即时生效，不需要重启；关掉也不会留下空文件——文件是每条记录开一次。
var apiDebugOn atomic.Bool

func SetAPIDebugLog(enabled bool) { apiDebugOn.Store(enabled) }

func APIDebugLogEnabled() bool { return apiDebugOn.Load() }

// APIDebugLogName 是「按月」的落点：api-debug-202609.log。
// 月份取自记录本身的时间而不是当前时钟，这样轮转边界在闸门里可钉。
func APIDebugLogName(at time.Time) string {
	return fmt.Sprintf("api-debug-%s.log", at.Format("200601"))
}

// APIDebugLogPath 返回当前月份那条日志的路径（供界面显示与实机核对）。
func APIDebugLogPath() string {
	return logPath(APIDebugLogName(time.Now()))
}

// APIDebugEntry 是一条请求记录的最小面。文本由调用方备好——脱敏需要知道哪些头名算
// 凭据，那是 api_client 那一侧的知识；本包只管按月、截断与并发。
type APIDebugEntry struct {
	At           time.Time
	Method       string
	URL          string
	Status       int
	Duration     time.Duration
	RequestHead  string
	RequestBody  string
	ResponseHead string
	ResponseBody string
	Error        string
}

// APIDebugLog 追加一条请求记录。开关关着时直接返回：不建目录、不开文件，
// 所以「没开就没有这份文件」是可以断言的。写失败与其余七份一样静默——
// 诊断通道不能把自身的失败写进自己。
func APIDebugLog(entry APIDebugEntry) {
	if !APIDebugLogEnabled() {
		return
	}
	at := entry.At
	if at.IsZero() {
		at = time.Now()
	}
	requestBody, requestNote := truncateAPIBody(entry.RequestBody)
	responseBody, responseNote := truncateAPIBody(entry.ResponseBody)

	var b strings.Builder
	fmt.Fprintf(&b, "--- %s pid=%d build=%s %s %s -> %d (%dms) ---\n",
		at.Format(time.RFC3339Nano), os.Getpid(), buildTag, entry.Method, entry.URL, entry.Status, entry.Duration.Milliseconds())
	writeAPIBlock(&b, "请求头", entry.RequestHead)
	writeAPIBlock(&b, "请求体", requestBody+requestNote)
	writeAPIBlock(&b, "响应头", entry.ResponseHead)
	writeAPIBlock(&b, "响应体", responseBody+responseNote)
	if entry.Error != "" {
		writeAPIBlock(&b, "错误", entry.Error)
	}

	file, _, err := OpenLogAppend(APIDebugLogName(at))
	if err != nil {
		return
	}
	defer file.Close()
	apiDebugMu.Lock()
	defer apiDebugMu.Unlock()
	_, _ = fmt.Fprint(file, b.String())
}

func writeAPIBlock(b *strings.Builder, title, body string) {
	fmt.Fprintf(b, "%s:\n", title)
	if strings.TrimSpace(body) == "" {
		b.WriteString("(空)\n")
		return
	}
	b.WriteString(body)
	b.WriteByte('\n')
}

// truncateAPIBody 把正文压到上限内，并按 UTF-8 首字节退回到完整码位边界，
// 免得截出来的尾巴是个乱码字符；返回保留的部分与一句截断说明。
func truncateAPIBody(body string) (string, string) {
	if len(body) <= apiDebugMaxBodyBytes {
		return body, ""
	}
	cut := apiDebugMaxBodyBytes
	for cut > 0 && !utf8.RuneStart(body[cut]) {
		cut--
	}
	return body[:cut], fmt.Sprintf("\n…（正文共 %d 字节，本条只写前 %d 字节）", len(body), cut)
}
