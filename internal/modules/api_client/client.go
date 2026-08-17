// Package api_client 实现模块 4：REST API 调试器。
// 底层栈：Go 标准库 net/http + net/http/httptrace。
package api_client

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"regexp"
	"strings"
	"time"
)

// Env 是 API 环境注入变量。
type Env struct {
	BaseURL string
	Token   string
}

var (
	baseURLPattern = regexp.MustCompile(`\{\{\s*BASE_URL\s*\}\}`)
	tokenPattern   = regexp.MustCompile(`\{\{\s*TOKEN\s*\}\}`)
)

// InjectEnv 请求发送前自动替换 {{BASE_URL}} 与 {{TOKEN}}。
func InjectEnv(input string, env Env) string {
	input = baseURLPattern.ReplaceAllString(input, env.BaseURL)
	return tokenPattern.ReplaceAllString(input, env.Token)
}

// TraceResult 是性能瀑布流输出。
type TraceResult struct {
	DNS      time.Duration
	TCP      time.Duration
	TLS      time.Duration
	TTFB     time.Duration
	Download time.Duration
	Total    time.Duration
	Status   int
	Size     int64
	Body     string
}

// Client 默认开启 InsecureSkipVerify，适配内网自签名证书。
type Client struct {
	hc *http.Client
}

// NewClient 创建 API 调试客户端。
func NewClient() *Client {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // 内网自签名场景
	}
	return &Client{hc: &http.Client{Transport: tr}}
}

// Do 执行请求并输出 DNS / TCP / TLS / TTFB / Download 阶段耗时。
func (c *Client) Do(ctx context.Context, method, rawURL string, body []byte, headers map[string]string) (*TraceResult, error) {
	start := time.Now()
	res := &TraceResult{}
	var (
		dnsStart, tcpStart, tlsStart, firstByte time.Time
	)

	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { dnsStart = time.Now() },
		DNSDone:  func(httptrace.DNSDoneInfo) { res.DNS = time.Since(dnsStart) },
		ConnectStart: func(network, addr string) {
			if tcpStart.IsZero() {
				tcpStart = time.Now()
			}
		},
		ConnectDone: func(network, addr string, err error) {
			if err == nil && !tcpStart.IsZero() {
				res.TCP = time.Since(tcpStart)
			}
		},
		TLSHandshakeStart: func() { tlsStart = time.Now() },
		TLSHandshakeDone:  func(tls.ConnectionState, error) { res.TLS = time.Since(tlsStart) },
		GotFirstResponseByte: func() {
			firstByte = time.Now()
			res.TTFB = time.Since(start)
		},
	}
	ctx = httptrace.WithClientTrace(ctx, trace)

	req, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	downloadStart := firstByte
	if downloadStart.IsZero() {
		downloadStart = start
	}
	res.Download = time.Since(downloadStart)
	res.Total = time.Since(start)
	res.Status = resp.StatusCode
	res.Size = int64(len(data))
	res.Body = string(data)
	return res, nil
}

// CompactJSON 做最小 JSON 缩进，便于原型展示。
func CompactJSON(s string) string {
	return strings.TrimSpace(s)
}

// PrettyHeaders 格式化响应头字符串。
func PrettyHeaders(h http.Header) string {
	var b strings.Builder
	for k, vv := range h {
		fmt.Fprintf(&b, "%s: %s\n", k, strings.Join(vv, "; "))
	}
	return b.String()
}
