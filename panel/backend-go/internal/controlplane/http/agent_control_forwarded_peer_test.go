package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWithForwardedPeerUsesTrustedClientAddress(t *testing.T) {
	var got string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.RemoteAddr })
	cases := []struct {
		name  string
		trust bool
		xff   string
		want  string
	}{
		{"trusted ipv4", true, "203.0.113.7, 10.0.0.1", "203.0.113.7:54321"},
		{"trusted ipv6", true, "2001:db8::7", "[2001:db8::7]:54321"},
		{"untrusted", false, "203.0.113.7", "127.0.0.1:54321"},
		{"invalid forwarded value", true, "not-an-ip", "127.0.0.1:54321"},
		{"missing header", true, "", "127.0.0.1:54321"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got = ""
			req := httptest.NewRequest(http.MethodPost, "/api/agent-control/tunnel", nil)
			req.RemoteAddr = "127.0.0.1:54321"
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			withForwardedPeer(next, tc.trust).ServeHTTP(httptest.NewRecorder(), req)
			if got != tc.want {
				t.Fatalf("RemoteAddr = %q, want %q", got, tc.want)
			}
			if ip := remoteIPFromRequest(&http.Request{RemoteAddr: got}, false); tc.xff != "" && tc.trust && tc.name != "invalid forwarded value" && ip == "127.0.0.1" {
				t.Fatalf("inner request still resolves proxy address")
			}
		})
	}
}
