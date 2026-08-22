package api_client

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"html"
	"io"
	"net/http"
	"sort"
	"strings"
)

func PrettyBody(body, contentType string) string {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return ""
	}
	if strings.Contains(strings.ToLower(contentType), "json") || strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var out bytes.Buffer
		if json.Indent(&out, []byte(trimmed), "", "  ") == nil {
			return out.String()
		}
	}
	if strings.Contains(strings.ToLower(contentType), "xml") || strings.HasPrefix(trimmed, "<") {
		var out bytes.Buffer
		decoder := xml.NewDecoder(strings.NewReader(trimmed))
		encoder := xml.NewEncoder(&out)
		encoder.Indent("", "  ")
		for {
			token, err := decoder.Token()
			if err != nil {
				if err == io.EOF {
					if encoder.Flush() == nil {
						return out.String()
					}
				}
				break
			}
			if err := encoder.EncodeToken(token); err != nil {
				break
			}
		}
		if encoder.Flush() == nil && out.Len() > 0 {
			return out.String()
		}
	}
	return html.UnescapeString(body)
}

func HeaderText(headers http.Header) string {
	keys := make([]string, 0, len(headers))
	for key := range headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, key := range keys {
		for _, value := range headers.Values(key) {
			b.WriteString(key)
			b.WriteString(": ")
			b.WriteString(value)
			b.WriteByte('\n')
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func CookieText(cookies []*http.Cookie) string {
	var b strings.Builder
	for _, cookie := range cookies {
		if cookie == nil {
			continue
		}
		b.WriteString(cookie.Name)
		b.WriteString("=")
		b.WriteString(redactValue("cookie", cookie.Value))
		if cookie.Domain != "" {
			b.WriteString("  Domain=")
			b.WriteString(cookie.Domain)
		}
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}
