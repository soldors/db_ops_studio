package api_client

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
)

func BuildRequest(spec RequestSpec, vars map[string]string) (*http.Request, error) {
	method := strings.ToUpper(strings.TrimSpace(spec.Method))
	if method == "" {
		method = http.MethodGet
	}
	rawURL := ResolveVariables(strings.TrimSpace(spec.URL), vars)
	if rawURL == "" {
		return nil, fmt.Errorf("URL 不能为空")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("URL 无效: %w", err)
	}
	q := u.Query()
	for _, item := range spec.Params {
		if item.Enabled && strings.TrimSpace(item.Key) != "" {
			q.Set(ResolveVariables(item.Key, vars), ResolveVariables(item.Value, vars))
		}
	}
	u.RawQuery = q.Encode()

	body, contentType, err := buildBody(spec, vars)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(method, u.String(), body)
	if err != nil {
		return nil, err
	}
	for _, item := range spec.Headers {
		if item.Enabled && strings.TrimSpace(item.Key) != "" {
			req.Header.Set(ResolveVariables(item.Key, vars), ResolveVariables(item.Value, vars))
		}
	}
	if contentType != "" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", contentType)
	}
	applyAuth(req, spec.Auth, vars)
	return req, nil
}

func buildBody(spec RequestSpec, vars map[string]string) (*bytes.Reader, string, error) {
	body := ResolveVariables(spec.Body, vars)
	switch spec.BodyMode {
	case BodyNone, "":
		return bytes.NewReader(nil), "", nil
	case BodyJSON:
		return bytes.NewReader([]byte(body)), "application/json", nil
	case BodyXML:
		return bytes.NewReader([]byte(body)), "application/xml", nil
	case BodyText:
		return bytes.NewReader([]byte(body)), "text/plain; charset=utf-8", nil
	case BodyForm:
		values, err := url.ParseQuery(body)
		if err != nil {
			return nil, "", fmt.Errorf("表单内容无效: %w", err)
		}
		return bytes.NewReader([]byte(values.Encode())), "application/x-www-form-urlencoded", nil
	case BodyMulti:
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for _, line := range strings.Split(body, "\n") {
			parts := strings.SplitN(line, "=", 2)
			if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
				continue
			}
			if err := mw.WriteField(strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])); err != nil {
				return nil, "", err
			}
		}
		if err := mw.Close(); err != nil {
			return nil, "", err
		}
		return bytes.NewReader(buf.Bytes()), mw.FormDataContentType(), nil
	default:
		return nil, "", fmt.Errorf("不支持的 Body 类型 %q", spec.BodyMode)
	}
}

func applyAuth(req *http.Request, auth AuthConfig, vars map[string]string) {
	switch auth.Mode {
	case AuthBearer, AuthInherit:
		token := ResolveVariables(auth.Token, vars)
		if token != "" && req.Header.Get("Authorization") == "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	case AuthBasic:
		req.SetBasicAuth(ResolveVariables(auth.Username, vars), ResolveVariables(auth.Password, vars))
	case AuthAPIKey:
		key := ResolveVariables(auth.Key, vars)
		value := ResolveVariables(auth.Value, vars)
		if key != "" {
			if auth.InHeader {
				req.Header.Set(key, value)
			} else {
				q := req.URL.Query()
				q.Set(key, value)
				req.URL.RawQuery = q.Encode()
			}
		}
	}
}
