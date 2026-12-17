package l4

import (
	"net"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

func l4ClientIP(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	raw := strings.TrimSpace(addr.String())
	if host, _, err := net.SplitHostPort(raw); err == nil {
		return host
	}
	return raw
}

func recordL4Access(protocol string, ruleID int, accessLogEnabled *bool, clientAddr net.Addr, host, upstream, outcome, errMsg string, bytesIn, bytesOut int64, duration time.Duration) {
	if ruleID > 0 {
		observability.DefaultBusinessMetrics().ObserveL4End(ruleID, protocol, outcome)
	}
	observability.RecordAccessLogForRule(accessLogEnabled, observability.AccessLogEntry{
		Timestamp:  time.Now().UTC(),
		Protocol:   protocol,
		ServiceID:  ruleID,
		ClientIP:   l4ClientIP(clientAddr),
		Host:       host,
		Upstream:   upstream,
		Outcome:    outcome,
		DurationMs: duration.Milliseconds(),
		BytesIn:    bytesIn,
		BytesOut:   bytesOut,
		Error:      errMsg,
	})
}
