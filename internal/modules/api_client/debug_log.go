package api_client

import (
	"time"

	"db_ops_studio/internal/diagnostics"
)

// logAPIDebug 把一次请求的收发摘要写成一条 API 调试日志（按月、默认关闭）。
//
// 两条边界都在这里：① 授权头走 redactHeader，键名含 authorization / token / secret /
// password / cookie / api-key 的值一律换成 ********，凭据不进磁盘；② 正文由 diagnostics
// 截到 16KB。开了这一档就意味着请求体与响应体以明文落在本机，而接口返回里可能带患者
// 数据，所以它是默认关闭的排障工具，不是常开的审计通道。
func logAPIDebug(data ResponseData) {
	if !diagnostics.APIDebugLogEnabled() {
		return
	}
	at := data.ReceivedAt
	if at.IsZero() {
		at = time.Now()
	}
	diagnostics.APIDebugLog(diagnostics.APIDebugEntry{
		At:           at,
		Method:       data.RequestMethod,
		URL:          data.RequestURL,
		Status:       data.StatusCode,
		Duration:     data.Timing.Total,
		RequestHead:  HeaderText(redactHeader(data.RequestHeader)),
		RequestBody:  data.RequestBody,
		ResponseHead: HeaderText(redactHeader(data.Headers)),
		ResponseBody: data.Body,
		Error:        data.Error,
	})
}
