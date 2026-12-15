package observability

import (
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

const (
	RedactedPlaceholder   = "[REDACTED]"
	maxAccessLogPathBytes = 1024
	maxAccessLogTextBytes = 2048
)

var (
	sensitiveHeaderExact = map[string]struct{}{
		"authorization":       {},
		"proxy-authorization": {},
		"cookie":              {},
		"set-cookie":          {},
		"x-api-key":           {},
		"x-auth-token":        {},
		"x-panel-token":       {},
		"x-panel-session":     {},
		"x-register-token":    {},
		"x-metrics-token":     {},
		"x-agent-token":       {},
	}

	sensitiveKeyFragments = []string{
		"token",
		"secret",
		"password",
		"passwd",
		"pwd",
		"credential",
		"authorization",
		"auth",
		"cookie",
		"session",
		"apikey",
		"api_key",
		"api-key",
		"private_key",
		"private-key",
		"signature",
		"passphrase",
	}

	reBearerOrBasic = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{4,}`)
	reURLUserInfo   = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/\s@:]+):([^/\s@]+)@`)
	reInlineSecret  = regexp.MustCompile(`(?i)\b(authorization|cookie|set-cookie|x-panel-token|x-register-token|x-metrics-token|x-agent-token|x-api-key|api[_-]?key|access[_-]?token|bot[_-]?token|register[_-]?token|metrics[_-]?token|panel[_-]?token|webhook[_-]?secret|password|passwd|pwd|secret|token)\s*([:=])\s*([^\s,&;"]+)`)
)

// IsSensitiveHeader reports whether a header name must be redacted from logs.
func IsSensitiveHeader(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	if _, ok := sensitiveHeaderExact[lower]; ok {
		return true
	}
	for _, fragment := range sensitiveKeyFragments {
		if strings.Contains(lower, fragment) {
			return true
		}
	}
	return false
}

// IsSensitiveParam reports whether a query parameter or metadata key must be redacted.
func IsSensitiveParam(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	switch lower {
	case "key", "sig", "jwt", "sid", "session_id", "sessionid", "cf_token", "smtp_pass":
		return true
	}
	for _, fragment := range sensitiveKeyFragments {
		if strings.Contains(lower, fragment) {
			return true
		}
	}
	return false
}

// RedactPath returns a safe, redacted path + query string truncated to a bounded length.
func RedactPath(rawPath, rawQuery string) string {
	path := strings.TrimSpace(rawPath)
	if path == "" {
		path = "/"
	}
	path = reURLUserInfo.ReplaceAllString(path, "${1}"+RedactedPlaceholder+"@")
	if rawQuery == "" {
		if idx := strings.IndexByte(path, '?'); idx >= 0 {
			rawQuery = path[idx+1:]
			path = path[:idx]
		}
	}
	var result string
	if rawQuery == "" {
		result = path
	} else {
		redactedQuery := redactRawQuery(rawQuery)
		if redactedQuery != "" {
			result = path + "?" + redactedQuery
		} else {
			result = path
		}
	}
	if len(result) > maxAccessLogPathBytes {
		result = result[:maxAccessLogPathBytes]
	}
	return result
}

func redactRawQuery(rawQuery string) string {
	parts := strings.Split(rawQuery, "&")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		key, value, hasEq := strings.Cut(part, "=")
		decodedKey, err := url.QueryUnescape(key)
		if err != nil {
			decodedKey = key
		}
		if IsSensitiveParam(decodedKey) || IsSensitiveParam(key) {
			out = append(out, key+"="+RedactedPlaceholder)
			continue
		}
		if hasEq {
			decodedVal, err := url.QueryUnescape(value)
			if err == nil && (reBearerOrBasic.MatchString(decodedVal) || reURLUserInfo.MatchString(decodedVal)) {
				out = append(out, key+"="+RedactedPlaceholder)
				continue
			}
			out = append(out, key+"="+value)
		} else {
			out = append(out, key)
		}
	}
	return strings.Join(out, "&")
}

// RedactHeaders returns a redacted copy of selected headers suitable for structured logging.
func RedactHeaders(headers http.Header) map[string]string {
	if len(headers) == 0 {
		return nil
	}
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if IsSensitiveHeader(k) {
			out[k] = RedactedPlaceholder
			continue
		}
		vals := headers.Values(k)
		if len(vals) == 0 {
			continue
		}
		out[k] = RedactText(strings.Join(vals, ", "))
	}
	return out
}

// RedactText scrubs Authorization tokens, Basic auth userinfo, cookies, and inline key=value secrets.
func RedactText(input string) string {
	if input == "" {
		return ""
	}
	out := reURLUserInfo.ReplaceAllString(input, "${1}"+RedactedPlaceholder+"@")
	out = reBearerOrBasic.ReplaceAllString(out, "${1} "+RedactedPlaceholder)
	out = reInlineSecret.ReplaceAllString(out, "${1}${2}"+RedactedPlaceholder)
	if len(out) > maxAccessLogTextBytes {
		out = out[:maxAccessLogTextBytes]
	}
	return out
}
