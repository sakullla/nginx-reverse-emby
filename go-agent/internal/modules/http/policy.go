package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	stdhttp "net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
)

// Keep room inside the total policy input budget for canonical request fields.
// The original request body is rebuilt from this prefix and its unread tail, so
// policy inspection never requires whole-body buffering.
const (
	httpPolicyBodyWindowBytes  = policy.MaxWAFHTTPBodyWindowBytes
	httpPolicyFieldValueBytes  = policy.MaxWAFHTTPFieldValueBytes
	httpPolicyHeaderValueBytes = httpPolicyFieldValueBytes
	httpPolicyHeadersBytes     = policy.MaxWAFHTTPHeadersBytes
)

type httpPolicyRequestIDContextKey struct{}

type httpRemoteAddr struct {
	network string
	address string
}

func (a httpRemoteAddr) Network() string { return a.network }
func (a httpRemoteAddr) String() string  { return a.address }

func withHTTPPolicyRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, httpPolicyRequestIDContextKey{}, strings.TrimSpace(requestID))
}

func httpPolicyRequestID(ctx context.Context) string {
	requestID, _ := ctx.Value(httpPolicyRequestIDContextKey{}).(string)
	return requestID
}

func (s *Server) allowPolicyRequest(req *stdhttp.Request, rule model.HTTPRule) (policy.Decision, bool) {
	if rule.PolicyRef == nil {
		return policy.Decision{Action: policy.ActionAllow}, true
	}
	if s == nil || s.policyEvaluator == nil || req == nil {
		return policy.Decision{Action: policy.ActionDeny, StatusCode: stdhttp.StatusServiceUnavailable, Reason: "runtime-unavailable", Degraded: true}, false
	}

	failed := func(reason string) (policy.Decision, bool) {
		decision := policy.AdmissionFailure(req.Context(), s.policyEvaluator, rule.PolicyRef, policy.ExtensionHTTP, strconv.Itoa(rule.ID), reason)
		return decision, decision.Action == policy.ActionAllow || decision.Action == policy.ActionObserve
	}
	network := "tcp"
	if req.ProtoMajor == 3 {
		network = "udp"
	}
	metadata, err := httpPolicyMetadata(req, network, rule.TrustedProxyRanges)
	if err != nil {
		return failed("source-unavailable")
	}
	body, err := prepareHTTPPolicyBodyWindow(req)
	if err != nil {
		return failed("invalid-result")
	}
	fields, err := httpPolicyFields(req)
	if err != nil {
		return failed("budget-exceeded")
	}
	input, err := policy.NewInput(policy.ExtensionHTTP, httpPolicyRequestID(req.Context()), metadata, fields, body)
	if err != nil {
		return failed("invalid-result")
	}
	decision := s.policyEvaluator.Evaluate(req.Context(), rule.PolicyRef, input.WithEntryID(strconv.Itoa(rule.ID)))
	return decision, decision.Action == policy.ActionAllow || decision.Action == policy.ActionObserve
}

func httpPolicyMetadata(req *stdhttp.Request, network string, trustedProxyRanges []string) (policy.CanonicalMetadata, error) {
	physicalPeer := httpRemoteAddr{network: network, address: req.RemoteAddr}
	direct, err := policy.NewDirectMetadata(physicalPeer)
	if err != nil {
		return policy.CanonicalMetadata{}, err
	}
	allowlist, err := policy.NewTrustedPeerAllowlist(trustedProxyRanges)
	if err != nil {
		return policy.CanonicalMetadata{}, err
	}
	forwardedValues := req.Header.Values("X-Forwarded-For")
	if len(forwardedValues) == 0 || !allowlist.Contains(physicalPeer) {
		return direct, nil
	}

	hops := strings.Split(strings.Join(forwardedValues, ","), ",")
	var canonicalSource net.Addr
	currentHop := net.Addr(physicalPeer)
	for index := len(hops) - 1; index >= 0 && allowlist.Contains(currentHop); index-- {
		hop := strings.TrimSpace(hops[index])
		address, parseErr := netip.ParseAddr(hop)
		if parseErr != nil || !address.IsValid() || address.IsUnspecified() {
			return policy.CanonicalMetadata{}, fmt.Errorf("invalid trusted X-Forwarded-For hop %q", hop)
		}
		address = address.Unmap()
		canonicalSource = &net.TCPAddr{IP: net.IP(address.AsSlice())}
		currentHop = canonicalSource
	}
	if canonicalSource == nil {
		return policy.CanonicalMetadata{}, errors.New("trusted X-Forwarded-For chain is empty")
	}
	return policy.NewAuthenticatedMetadata(policy.SourceTrustedProxy, physicalPeer, canonicalSource)
}

func prepareHTTPPolicyBodyWindow(req *stdhttp.Request) (policy.BodyWindow, error) {
	if req == nil || req.Body == nil || req.Body == stdhttp.NoBody {
		return policy.NewBodyWindow(nil, true, policy.BodyNotSkipped)
	}
	if req.ContentLength == 0 {
		return policy.NewBodyWindow(nil, true, policy.BodyNotSkipped)
	}

	source := req.Body
	limit := int64(httpPolicyBodyWindowBytes)
	if req.ContentLength > 0 && req.ContentLength <= limit {
		prefix, err := io.ReadAll(io.LimitReader(source, req.ContentLength))
		if err != nil {
			_ = source.Close()
			return policy.BodyWindow{}, err
		}
		req.Body = &closeWrappedReader{
			Reader: io.MultiReader(bytes.NewReader(prefix), source),
			Closer: source,
		}
		return policy.NewBodyWindow(prefix, true, policy.BodyNotSkipped)
	}

	// Read up to httpPolicyBodyWindowBytes+1 bytes for chunked (ContentLength < 0)
	// and oversized (> 64 KiB) bodies so prefix attacks are inspectable while
	// restoring the exact byte stream (including the probe byte) for upstream.
	allRead, err := io.ReadAll(io.LimitReader(source, limit+1))
	if err != nil {
		_ = source.Close()
		return policy.BodyWindow{}, err
	}
	req.Body = &closeWrappedReader{
		Reader: io.MultiReader(bytes.NewReader(allRead), source),
		Closer: source,
	}
	if int64(len(allRead)) <= limit {
		return policy.NewBodyWindow(allRead, true, policy.BodyNotSkipped)
	}
	skipReason := policy.BodyLimitExceeded
	if req.ContentLength < 0 {
		skipReason = policy.BodyStreaming
	}
	return policy.NewBodyWindow(allRead[:httpPolicyBodyWindowBytes], false, skipReason)
}

func httpPolicyFields(req *stdhttp.Request) (map[string][]byte, error) {
	if req == nil {
		return nil, nil
	}
	method, err := exactHTTPPolicyField(req.Method, 32, "method")
	if err != nil {
		return nil, err
	}
	host, err := exactHTTPPolicyField(req.Host, httpPolicyFieldValueBytes, "host")
	if err != nil {
		return nil, err
	}
	scheme, err := exactHTTPPolicyField(requestScheme(req), 16, "scheme")
	if err != nil {
		return nil, err
	}
	fields := map[string][]byte{
		policy.FieldRequestMethod: method,
		policy.FieldRequestHost:   host,
		policy.FieldRequestScheme: scheme,
		policy.FieldFlowNew:       []byte("true"),
	}
	if req.URL != nil {
		fields[policy.FieldRequestPath], err = exactHTTPPolicyField(req.URL.EscapedPath(), httpPolicyFieldValueBytes, "path")
		if err != nil {
			return nil, err
		}
		fields[policy.FieldRequestQuery], err = exactHTTPPolicyField(req.URL.RawQuery, httpPolicyFieldValueBytes, "query")
		if err != nil {
			return nil, err
		}
	}
	if err := projectHTTPPolicyHeaders(fields, req.Header); err != nil {
		return nil, err
	}
	return fields, nil
}

func projectHTTPPolicyHeaders(fields map[string][]byte, headers stdhttp.Header) error {
	if len(headers) == 0 {
		return nil
	}
	rawNames := make([]string, 0, len(headers))
	for name := range headers {
		rawNames = append(rawNames, name)
	}
	sort.Strings(rawNames)
	valuesByField := make(map[string][]string, len(rawNames))
	for _, rawName := range rawNames {
		field, ok := policy.CanonicalHTTPHeaderField(rawName)
		if !ok {
			return fmt.Errorf("header name %q cannot be projected completely", rawName)
		}
		valuesByField[field] = append(valuesByField[field], headers[rawName]...)
	}

	canonicalNames := make([]string, 0, len(valuesByField))
	for name := range valuesByField {
		canonicalNames = append(canonicalNames, name)
	}
	sort.Strings(canonicalNames)
	remaining := httpPolicyHeadersBytes
	for _, name := range canonicalNames {
		value := strings.Join(valuesByField[name], "\n")
		if len(value) > httpPolicyHeaderValueBytes {
			return fmt.Errorf("header %q exceeds the policy value projection bound", name)
		}
		projectedBytes := len(name) + len(value)
		if projectedBytes > remaining {
			return errors.New("aggregate headers exceed the policy projection bound")
		}
		fields[name] = []byte(value)
		remaining -= projectedBytes
	}
	return nil
}

func exactHTTPPolicyField(value string, limit int, name string) ([]byte, error) {
	if limit < 0 {
		limit = 0
	}
	if len(value) > limit {
		return nil, fmt.Errorf("%s exceeds the policy projection bound", name)
	}
	return []byte(value), nil
}

type httpPolicyBlockJSONResponse struct {
	Error      string `json:"error"`
	Status     int    `json:"status"`
	Message    string `json:"message"`
	EventID    string `json:"event_id,omitempty"`
	RetryAfter int    `json:"retry_after,omitempty"`
}

func writeHTTPPolicyDecision(w stdhttp.ResponseWriter, req *stdhttp.Request, decision policy.Decision) {
	status := decision.StatusCode
	if status < 400 || status > 599 {
		status = stdhttp.StatusForbidden
	}
	header := w.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "no-store")
	eventID := sanitizeSingleLineHeaderValue(decision.EventID)
	if eventID != "" {
		header.Set("X-WAF-Event-ID", eventID)
	}
	retryAfter := decision.RetryAfterSec
	if retryAfter > 0 {
		header.Set("Retry-After", strconv.Itoa(retryAfter))
	} else {
		retryAfter = 0
	}
	message := strings.TrimSpace(decision.ResponseMessage)
	if message == "" {
		switch status {
		case stdhttp.StatusTooManyRequests:
			message = "Too many requests. Please try again later."
		case stdhttp.StatusServiceUnavailable:
			message = "Service temporarily unavailable."
		default:
			message = "Request blocked by security policy."
		}
	}
	if prefersHTMLResponse(req) {
		header.Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, renderHTTPPolicyBlockHTML(status, message, eventID, retryAfter))
		return
	}
	header.Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	body, err := json.Marshal(httpPolicyBlockJSONResponse{
		Error:      "request_blocked",
		Status:     status,
		Message:    message,
		EventID:    eventID,
		RetryAfter: retryAfter,
	})
	if err != nil {
		_, _ = io.WriteString(w, `{"error":"request_blocked","status":403,"message":"Request blocked by security policy."}`)
		return
	}
	_, _ = w.Write(body)
}

func sanitizeSingleLineHeaderValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
}

func prefersHTMLResponse(req *stdhttp.Request) bool {
	if req == nil {
		return false
	}
	acceptValues := req.Header.Values("Accept")
	if len(acceptValues) == 0 {
		return false
	}
	accept := strings.Join(acceptValues, ",")
	var (
		htmlFound bool
		htmlQ     float64
		jsonFound bool
		jsonQ     float64
	)
	for _, rawRange := range strings.Split(accept, ",") {
		part := strings.TrimSpace(rawRange)
		if part == "" {
			continue
		}
		segments := strings.Split(part, ";")
		mediaType := strings.ToLower(strings.TrimSpace(segments[0]))
		if mediaType != "text/html" && mediaType != "application/json" {
			continue
		}
		q := 1.0
		for _, param := range segments[1:] {
			kv := strings.SplitN(strings.TrimSpace(param), "=", 2)
			if len(kv) != 2 || !strings.EqualFold(strings.TrimSpace(kv[0]), "q") {
				continue
			}
			parsed, err := strconv.ParseFloat(strings.TrimSpace(kv[1]), 64)
			if err != nil || parsed < 0 || parsed > 1 {
				q = 0
			} else {
				q = parsed
			}
			break
		}
		switch mediaType {
		case "text/html":
			if !htmlFound || q > htmlQ {
				htmlFound = true
				htmlQ = q
			}
		case "application/json":
			if !jsonFound || q > jsonQ {
				jsonFound = true
				jsonQ = q
			}
		}
	}
	return htmlFound && htmlQ > 0 && (!jsonFound || htmlQ > jsonQ)
}

func renderHTTPPolicyBlockHTML(status int, message, eventID string, retryAfter int) string {
	titleZH := "请求已被安全策略拦截"
	titleEN := "Request Blocked"
	hintZH := "当前请求触发了站点的安全防护策略，已被阻止。"
	if status == stdhttp.StatusTooManyRequests {
		titleZH = "请求过于频繁"
		titleEN = "Too Many Requests"
		hintZH = "当前请求频率超出安全限制，请稍后重试。"
	} else if status == stdhttp.StatusServiceUnavailable {
		titleZH = "安全检查服务暂不可用"
		titleEN = "Service Unavailable"
		hintZH = "安全防护组件暂时不可用，请稍后再试。"
	}

	var b strings.Builder
	b.Grow(1800)
	b.WriteString(`<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>`)
	b.WriteString(strconv.Itoa(status))
	b.WriteString(` `)
	b.WriteString(html.EscapeString(titleEN))
	b.WriteString(`</title><style>:root{color-scheme:light dark;--bg:#f6f7f9;--card:#ffffff;--fg:#171923;--muted:#5a6475;--border:#e2e6ee;--accent:#c53030;--code-bg:#f0f2f6}@media (prefers-color-scheme:dark){:root{--bg:#0f1117;--card:#181b23;--fg:#edf2f7;--muted:#9aa5b5;--border:#2b3140;--accent:#fc8181;--code-bg:#222735}}*{box-sizing:border-box}body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:24px;background:var(--bg);color:var(--fg);font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif}.card{width:100%;max-width:520px;background:var(--card);border:1px solid var(--border);border-radius:12px;padding:28px}.code{display:inline-block;font-size:13px;font-weight:700;color:var(--accent);border:1px solid var(--accent);border-radius:999px;padding:2px 10px;margin-bottom:12px}h1{margin:0 0 8px;font-size:22px;line-height:1.35}p{margin:8px 0;color:var(--muted);font-size:14px;line-height:1.6}.meta{margin-top:18px;padding-top:14px;border-top:1px solid var(--border);display:flex;flex-direction:column;gap:8px;font-size:13px}.trace{display:flex;align-items:center;gap:8px;flex-wrap:wrap}.trace code{background:var(--code-bg);padding:4px 8px;border-radius:6px;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;word-break:break-all;color:var(--fg)}.copy{cursor:pointer;background:transparent;color:var(--fg);border:1px solid var(--border);border-radius:6px;padding:4px 10px;font-size:12px}</style></head><body><main class="card"><span class="code">HTTP `)
	b.WriteString(strconv.Itoa(status))
	b.WriteString(`</span><h1>`)
	b.WriteString(html.EscapeString(titleZH))
	b.WriteString(` / `)
	b.WriteString(html.EscapeString(titleEN))
	b.WriteString(`</h1><p>`)
	b.WriteString(html.EscapeString(hintZH))
	b.WriteString(`</p><p>`)
	b.WriteString(html.EscapeString(message))
	b.WriteString(`</p>`)
	if retryAfter > 0 || eventID != "" {
		b.WriteString(`<div class="meta">`)
		if retryAfter > 0 {
			b.WriteString(`<div>请在 `)
			b.WriteString(strconv.Itoa(retryAfter))
			b.WriteString(` 秒后重试 / Retry after `)
			b.WriteString(strconv.Itoa(retryAfter))
			b.WriteString(`s</div>`)
		}
		if eventID != "" {
			escapedID := html.EscapeString(eventID)
			b.WriteString(`<div class="trace"><span>追踪编号 / Event ID:</span><code id="waf-event-id">`)
			b.WriteString(escapedID)
			b.WriteString(`</code><button type="button" class="copy" onclick="var el=document.getElementById('waf-event-id');if(el&&navigator.clipboard){navigator.clipboard.writeText(el.textContent).catch(function(){});}">复制 / Copy</button></div>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</main></body></html>`)
	return b.String()
}
