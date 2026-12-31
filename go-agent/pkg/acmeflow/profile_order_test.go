//go:build integration

package acmeflow

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

type testJWSEnvelope struct {
	Protected string `json:"protected"`
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
}

func TestIntegrationProfileOrderRetriesBadNonce(t *testing.T) {
	key := mustTestRSAKey(t)
	var orderRequests atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/directory":
			w.Header().Set("Replay-Nonce", "first-nonce")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"newNonce": server.URL + "/nonce",
				"newOrder": server.URL + "/new-order",
				"meta":     map[string]any{"profiles": map[string]string{"shortlived": "short"}},
			})
		case "/new-order":
			n := orderRequests.Add(1)
			var envelope testJWSEnvelope
			_ = json.NewDecoder(r.Body).Decode(&envelope)
			var protected map[string]any
			_ = json.Unmarshal(decodeBase64URL(t, envelope.Protected), &protected)
			if n == 1 {
				if protected["nonce"] != "first-nonce" {
					t.Errorf("first nonce = %v", protected["nonce"])
				}
				w.Header().Set("Replay-Nonce", "replacement-nonce")
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"type":"urn:ietf:params:acme:error:badNonce","detail":"token-canary"}`))
				return
			}
			if protected["nonce"] != "replacement-nonce" {
				t.Errorf("retry nonce = %v, want replacement-nonce", protected["nonce"])
			}
			w.Header().Set("Location", server.URL+"/order/1")
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"status":"pending","profile":"shortlived","identifiers":[{"type":"ip","value":"192.0.2.12"}],"authorizations":[%q],"finalize":%q}`,
				server.URL+"/authz/1", server.URL+"/order/1/finalize")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	_, err := (ProfileOrderStarter{MaxBadNonceRetries: 2}).StartOrder(context.Background(), OrderStartRequest{
		DirectoryURL: server.URL + "/directory",
		AccountURI:   server.URL + "/account/1",
		AccountKey:   key,
		HTTPClient:   server.Client(),
		Identifiers:  []Identifier{{Type: IdentifierIP, Value: "192.0.2.12"}},
		Profile:      "shortlived",
	})
	if err != nil {
		t.Fatalf("StartOrder() error = %v", err)
	}
	if orderRequests.Load() != 2 {
		t.Fatalf("new-order requests = %d, want 2", orderRequests.Load())
	}
}

func decodeBase64URL(t *testing.T, encoded string) []byte {
	t.Helper()
	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode base64url: %v", err)
	}
	return decoded
}
