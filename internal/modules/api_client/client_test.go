package api_client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestResolveVariables(t *testing.T) {
	got := ResolveVariables("{{BASE_URL}}/users/{{ user_id }}", map[string]string{"base_url": "https://example.test", "user_id": "42"})
	if want := "https://example.test/users/42"; got != want {
		t.Fatalf("ResolveVariables() = %q, want %q", got, want)
	}
	if got := ResolveVariables("/{{missing}}", nil); got != "/{{missing}}" {
		t.Fatalf("unknown variable was changed: %q", got)
	}
}

func TestBuildRequest(t *testing.T) {
	spec := RequestSpec{
		Method:   http.MethodPost,
		URL:      "{{base_url}}/login",
		Params:   []KV{{Enabled: true, Key: "page", Value: "1"}},
		Headers:  []KV{{Enabled: true, Key: "X-Test", Value: "{{token}}"}},
		BodyMode: BodyJSON,
		Body:     `{"name":"demo"}`,
		Auth:     AuthConfig{Mode: AuthBearer, Token: "{{token}}"},
	}
	req, err := BuildRequest(spec, map[string]string{"base_url": "https://example.test", "token": "abc"})
	if err != nil {
		t.Fatal(err)
	}
	if req.URL.String() != "https://example.test/login?page=1" {
		t.Fatalf("URL = %s", req.URL)
	}
	if req.Header.Get("X-Test") != "abc" || req.Header.Get("Authorization") != "Bearer abc" {
		t.Fatalf("headers = %#v", req.Header)
	}
	if req.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type = %q", req.Header.Get("Content-Type"))
	}
}

func TestBuildXMLRequest(t *testing.T) {
	req, err := BuildRequest(RequestSpec{
		Method:   http.MethodPost,
		URL:      "https://example.test/xml",
		BodyMode: BodyXML,
		Body:     `<request><name>demo</name></request>`,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := req.Header.Get("Content-Type"); got != "application/xml" {
		t.Fatalf("Content-Type = %q, want application/xml", got)
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `<request><name>demo</name></request>` {
		t.Fatalf("body = %q", body)
	}
}

func TestClientDoRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "hello" {
			t.Errorf("query q = %q", r.URL.Query().Get("q"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Add("Set-Cookie", "session=secret")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := NewClient()
	data, err := client.DoRequest(context.Background(), RequestSpec{
		Method:  http.MethodGet,
		URL:     server.URL,
		Params:  []KV{{Enabled: true, Key: "q", Value: "hello"}},
		Timeout: time.Second,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if data.StatusCode != http.StatusCreated || data.Size == 0 || !strings.Contains(data.Body, `"ok"`) {
		t.Fatalf("unexpected response: %#v", data)
	}
	if data.Timing.Total <= 0 {
		t.Fatal("total timing was not recorded")
	}
}
