package api_client

import (
	"regexp"
	"strings"
)

var variablePattern = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.-]+)\s*\}\}`)

// ResolveVariables replaces {{name}} tokens. Unknown variables are retained so
// a malformed request remains inspectable instead of silently changing URL data.
func ResolveVariables(input string, values map[string]string) string {
	return variablePattern.ReplaceAllStringFunc(input, func(token string) string {
		match := variablePattern.FindStringSubmatch(token)
		if len(match) != 2 {
			return token
		}
		name := strings.ToLower(strings.TrimSpace(match[1]))
		for key, value := range values {
			if strings.ToLower(strings.TrimSpace(key)) == name {
				return value
			}
		}
		return token
	})
}

func profileVariables(baseURL, token string) map[string]string {
	return map[string]string{
		"base_url": strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		"token":    token,
	}
}

func redactValue(key, value string) string {
	k := strings.ToLower(key)
	if strings.Contains(k, "authorization") || strings.Contains(k, "token") || strings.Contains(k, "secret") || strings.Contains(k, "password") || strings.Contains(k, "cookie") || strings.Contains(k, "api-key") || strings.Contains(k, "x-api-key") {
		if value == "" {
			return ""
		}
		return "********"
	}
	return value
}
