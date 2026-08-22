// Package api_client implements the lightweight REST debugger.
package api_client

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"time"
)

const defaultMaxBodyBytes int64 = 8 << 20

// TraceResult is retained for callers of the original API client surface.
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

type Client struct {
	hc            *http.Client
	MaxBodyBytes  int64
	AllowInsecure bool
}

func NewClient() *Client {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // 内网调试器允许自签名证书
		Proxy:           http.ProxyFromEnvironment,
	}
	return &Client{
		hc:            &http.Client{Transport: transport},
		MaxBodyBytes:  defaultMaxBodyBytes,
		AllowInsecure: true,
	}
}

func (c *Client) DoRequest(ctx context.Context, spec RequestSpec, vars map[string]string) (ResponseData, error) {
	if c == nil {
		c = NewClient()
	}
	if spec.Timeout <= 0 {
		spec.Timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, spec.Timeout)
	defer cancel()
	req, err := BuildRequest(spec, vars)
	if err != nil {
		return ResponseData{Error: err.Error()}, err
	}
	req = req.WithContext(ctx)
	start := time.Now()
	var dnsStart, tcpStart, tlsStart, firstByte time.Time
	var timing Timing
	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { dnsStart = time.Now() },
		DNSDone: func(httptrace.DNSDoneInfo) {
			if !dnsStart.IsZero() {
				timing.DNS = time.Since(dnsStart)
			}
		},
		ConnectStart: func(network, addr string) {
			if tcpStart.IsZero() {
				tcpStart = time.Now()
			}
		},
		ConnectDone: func(network, addr string, connectErr error) {
			if connectErr == nil && !tcpStart.IsZero() {
				timing.TCP = time.Since(tcpStart)
			}
		},
		TLSHandshakeStart: func() { tlsStart = time.Now() },
		TLSHandshakeDone: func(tls.ConnectionState, error) {
			if !tlsStart.IsZero() {
				timing.TLS = time.Since(tlsStart)
			}
		},
		GotFirstResponseByte: func() {
			firstByte = time.Now()
			timing.TTFB = time.Since(start)
		},
	}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	hc := c.hc
	if !spec.FollowRedirects {
		copyClient := *c.hc
		copyClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		}
		hc = &copyClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		message := err.Error()
		if ctx.Err() != nil {
			message = ctx.Err().Error()
		}
		return ResponseData{Error: message, RequestURL: req.URL.String(), RequestMethod: req.Method, RequestHeader: cloneHeader(req.Header), RequestBody: spec.Body}, err
	}
	defer resp.Body.Close()
	maxBody := c.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = defaultMaxBodyBytes
	}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if int64(len(data)) > maxBody {
		data = data[:maxBody]
		readErr = fmt.Errorf("响应体超过 %d MB，已截断", maxBody/(1<<20))
	}
	if readErr != nil && len(data) == 0 {
		return ResponseData{StatusCode: resp.StatusCode, Status: resp.Status, Headers: cloneHeader(resp.Header), Error: readErr.Error(), RequestURL: req.URL.String(), RequestMethod: req.Method, RequestHeader: cloneHeader(req.Header), RequestBody: spec.Body}, readErr
	}
	if firstByte.IsZero() {
		firstByte = start
	}
	timing.Download = time.Since(firstByte)
	timing.Total = time.Since(start)
	result := ResponseData{
		StatusCode:    resp.StatusCode,
		Status:        resp.Status,
		Headers:       cloneHeader(resp.Header),
		Cookies:       append([]*http.Cookie(nil), resp.Cookies()...),
		Body:          string(data),
		RawBody:       append([]byte(nil), data...),
		ContentType:   resp.Header.Get("Content-Type"),
		Size:          int64(len(data)),
		Timing:        timing,
		RequestURL:    req.URL.String(),
		RequestMethod: req.Method,
		RequestHeader: cloneHeader(req.Header),
		RequestBody:   spec.Body,
		ReceivedAt:    time.Now(),
	}
	if readErr != nil {
		result.Error = readErr.Error()
	}
	return result, readErr
}

// Do executes the original simple request contract used by earlier UI code.
func (c *Client) Do(ctx context.Context, method, rawURL string, body []byte, headers map[string]string) (*TraceResult, error) {
	spec := RequestSpec{Method: method, URL: rawURL, BodyMode: BodyText, Body: string(body), Timeout: 30 * time.Second}
	for key, value := range headers {
		spec.Headers = append(spec.Headers, KV{Enabled: true, Key: key, Value: value})
	}
	result, err := c.DoRequest(ctx, spec, nil)
	return &TraceResult{DNS: result.Timing.DNS, TCP: result.Timing.TCP, TLS: result.Timing.TLS, TTFB: result.Timing.TTFB, Download: result.Timing.Download, Total: result.Timing.Total, Status: result.StatusCode, Size: result.Size, Body: result.Body}, err
}

func cloneHeader(input http.Header) http.Header {
	if input == nil {
		return nil
	}
	out := make(http.Header, len(input))
	for key, values := range input {
		out[key] = append([]string(nil), values...)
	}
	return out
}
