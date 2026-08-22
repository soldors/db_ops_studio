package api_client

import (
	"net/http"
	"time"
)

// KV 是请求参数或请求头的一行。
type KV struct {
	Enabled bool
	Key     string
	Value   string
}

type BodyMode string

const (
	BodyNone  BodyMode = "none"
	BodyJSON  BodyMode = "json"
	BodyXML   BodyMode = "xml"
	BodyText  BodyMode = "text"
	BodyForm  BodyMode = "form"
	BodyMulti BodyMode = "multipart"
)

type AuthMode string

const (
	AuthInherit AuthMode = "inherit"
	AuthNone    AuthMode = "none"
	AuthBearer  AuthMode = "bearer"
	AuthBasic   AuthMode = "basic"
	AuthAPIKey  AuthMode = "api_key"
)

type AuthConfig struct {
	Mode     AuthMode
	Token    string
	Username string
	Password string
	Key      string
	Value    string
	InHeader bool
}

// RequestSpec 是脱离 UI 的可执行请求快照。
type RequestSpec struct {
	Method          string
	URL             string
	Params          []KV
	Headers         []KV
	BodyMode        BodyMode
	Body            string
	Auth            AuthConfig
	Timeout         time.Duration
	FollowRedirects bool
	AllowInsecure   bool
}

type Timing struct {
	DNS      time.Duration
	TCP      time.Duration
	TLS      time.Duration
	TTFB     time.Duration
	Download time.Duration
	Total    time.Duration
}

type ResponseData struct {
	StatusCode    int
	Status        string
	Headers       http.Header
	Cookies       []*http.Cookie
	Body          string
	RawBody       []byte
	ContentType   string
	Size          int64
	Timing        Timing
	RequestURL    string
	RequestMethod string
	RequestHeader http.Header
	RequestBody   string
	ReceivedAt    time.Time
	Error         string
}

func (r ResponseData) OK() bool { return r.StatusCode >= 200 && r.StatusCode < 400 && r.Error == "" }
