//go:build !integration

package pluginhost

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPluginUIRouteCutoverKeepsOldInflightRequest(t *testing.T) {
	oldEntered := make(chan struct{})
	oldRelease := make(chan struct{})
	oldServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		close(oldEntered)
		<-oldRelease
		_, _ = io.WriteString(writer, "old")
	}))
	defer oldServer.Close()
	defer func() {
		select {
		case <-oldRelease:
		default:
			close(oldRelease)
		}
	}()
	newServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, "new")
	}))
	defer newServer.Close()

	declaration := testDeclaration()
	oldInstance := testPluginUIInstance("generation-old", declaration, oldServer.Listener.Addr().String())
	newInstance := testPluginUIInstance("generation-new", declaration, newServer.Listener.Addr().String())
	host := &Host{active: map[string]*Instance{oldInstance.ID: oldInstance}}
	t.Cleanup(func() {
		host.unpublishPluginUI(oldInstance)
		host.unpublishPluginUI(newInstance)
		oldInstance.closePluginUIIdleConnections()
		newInstance.closePluginUIIdleConnections()
	})
	host.publishPluginUI(oldInstance)
	oldHandler, _, ok := Lookup(declaration.UIRouteID)
	if !ok {
		t.Fatal("old plugin UI route was not published")
	}

	oldResponse := httptest.NewRecorder()
	oldDone := make(chan struct{})
	go func() {
		defer close(oldDone)
		oldHandler.ServeHTTP(oldResponse, httptest.NewRequest(http.MethodGet, "http://panel/", nil))
	}()
	select {
	case <-oldEntered:
	case <-time.After(time.Second):
		t.Fatal("old generation request did not enter")
	}

	host.mu.Lock()
	host.active[oldInstance.ID] = newInstance
	host.mu.Unlock()
	host.publishPluginUI(newInstance)
	host.unpublishPluginUI(oldInstance)

	newHandler, _, ok := Lookup(declaration.UIRouteID)
	if !ok {
		t.Fatal("old generation unpublish removed the new generation route")
	}
	newResponse := httptest.NewRecorder()
	newHandler.ServeHTTP(newResponse, httptest.NewRequest(http.MethodGet, "http://panel/", nil))
	if newResponse.Code != http.StatusOK || newResponse.Body.String() != "new" {
		t.Fatalf("new generation response = status %d body %q", newResponse.Code, newResponse.Body.String())
	}

	close(oldRelease)
	select {
	case <-oldDone:
	case <-time.After(time.Second):
		t.Fatal("old in-flight request did not drain")
	}
	if oldResponse.Code != http.StatusOK || oldResponse.Body.String() != "old" {
		t.Fatalf("old generation response = status %d body %q", oldResponse.Code, oldResponse.Body.String())
	}
}

func testPluginUIInstance(generation string, declaration Declaration, address string) *Instance {
	instance := &Instance{ID: "sample-plugin", Generation: generation}
	instance.candidate = Candidate{
		Identity:    Identity{PluginID: declaration.PluginID, Generation: generation},
		Declaration: declaration,
		uiEndpoint:  Endpoint{Network: "tcp", Address: address, Cookie: "cookie"},
	}
	return instance
}

func TestResolveAndMutateRecordsForGeneralizedNonCloudflareProviders(t *testing.T) {
	t.Parallel()
	const leakedSecret = "provider-secret-must-not-escape"
	domainProviders := map[string]string{
		"edge.route53.example":    "route53",
		"edge.do.example":         "digitalocean",
		"edge.hetzner.example":    "hetzner",
		"edge.porkbun.example":    "porkbun",
		"edge.webhook.example":    "webhook",
		"edge.custom.example":     "custom_dns.v1",
		"edge.invalid.example":    "bad/provider",
		"edge.cloudflare.example": DNSProviderCloudflare,
	}
	var ensured []string
	var deleted []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(internalDNSProviderVersionHeader, "1")
		var body struct {
			Domain  string `json:"domain"`
			Type    string `json:"type"`
			Name    string `json:"name"`
			Content string `json:"content"`
			TTL     int    `json:"ttl"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			http.Error(writer, "bad request", http.StatusBadRequest)
			return
		}
		switch request.URL.Path {
		case internalDNSResolvePath:
			provider, ok := domainProviders[body.Domain]
			if !ok {
				http.NotFound(writer, request)
				return
			}
			if provider == DNSProviderCloudflare {
				_ = json.NewEncoder(writer).Encode(struct {
					Token    []byte `json:"token"`
					Provider string `json:"provider"`
				}{Token: []byte("cf-mapped-token"), Provider: provider})
				return
			}
			_ = json.NewEncoder(writer).Encode(struct {
				Token    []byte `json:"token"`
				Provider string `json:"provider"`
			}{Token: []byte(leakedSecret), Provider: provider})
		case internalDNSEnsurePath:
			ensured = append(ensured, body.Domain+":"+body.Type+":"+body.Name+":"+body.Content)
			writer.WriteHeader(http.StatusNoContent)
		case internalDNSDeletePath:
			deleted = append(deleted, body.Domain+":"+body.Type+":"+body.Name+":"+body.Content)
			writer.WriteHeader(http.StatusOK)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	host := dnsProviderTestHost(t, server)
	for _, tc := range []struct {
		domain   string
		provider string
	}{
		{"edge.route53.example", "route53"},
		{"edge.do.example", "digitalocean"},
		{"edge.hetzner.example", "hetzner"},
		{"edge.porkbun.example", "porkbun"},
		{"edge.webhook.example", "webhook"},
		{"edge.custom.example", "custom_dns.v1"},
	} {
		resolved, err := host.ResolveDNSProvider(t.Context(), "*."+strings.ToUpper(tc.domain)+".")
		if err != nil {
			t.Fatalf("ResolveDNSProvider(%s) err = %v", tc.domain, err)
		}
		if resolved.Provider != tc.provider || resolved.Token != "" {
			t.Fatalf("ResolveDNSProvider(%s) = %+v, want provider=%s empty token", tc.domain, resolved, tc.provider)
		}
		if _, err := host.ResolveDNSToken(t.Context(), tc.domain); !errors.Is(err, ErrDNSProviderNotCloudflare) || strings.Contains(err.Error(), leakedSecret) {
			t.Fatalf("ResolveDNSToken(%s) err = %v", tc.domain, err)
		}
		if err := host.EnsureDNSRecord(t.Context(), tc.domain, "A", tc.domain, "203.0.113.10", 120); err != nil {
			t.Fatalf("EnsureDNSRecord(A, %s) err = %v", tc.domain, err)
		}
		if err := host.EnsureDNSRecord(t.Context(), tc.domain, "TXT", "_acme-challenge."+tc.domain, "digest", 120); err != nil {
			t.Fatalf("EnsureDNSRecord(TXT, %s) err = %v", tc.domain, err)
		}
		if err := host.DeleteDNSRecord(t.Context(), tc.domain, "TXT", "_acme-challenge."+tc.domain, "digest"); err != nil {
			t.Fatalf("DeleteDNSRecord(TXT, %s) err = %v", tc.domain, err)
		}
	}
	if len(ensured) != 12 || len(deleted) != 6 {
		t.Fatalf("ensured=%d deleted=%d, want 12 and 6", len(ensured), len(deleted))
	}

	if _, err := host.ResolveDNSProvider(t.Context(), "edge.invalid.example"); err == nil || !strings.Contains(err.Error(), "invalid provider") {
		t.Fatalf("invalid provider err = %v", err)
	}
	if err := host.EnsureDNSRecord(t.Context(), "unmapped.example", "A", "unmapped.example", "203.0.113.10", 120); !errors.Is(err, ErrDNSTokenNotMapped) {
		t.Fatalf("unmapped EnsureDNSRecord err = %v, want ErrDNSTokenNotMapped", err)
	}
	token, err := host.ResolveDNSToken(t.Context(), "edge.cloudflare.example")
	if err != nil || token != "cf-mapped-token" {
		t.Fatalf("cloudflare token=%q err=%v", token, err)
	}
	if err := host.EnsureDNSRecord(t.Context(), "edge.cloudflare.example", "A", "edge.cloudflare.example", "203.0.113.10", 120); !errors.Is(err, ErrDNSProviderNotCloudflare) {
		t.Fatalf("cloudflare EnsureDNSRecord err = %v, want ErrDNSProviderNotCloudflare", err)
	}
}

func dnsProviderTestHost(t *testing.T, server *httptest.Server) *Host {
	t.Helper()
	instance := dnsProviderInstance("domestic-main", server)
	return &Host{active: map[string]*Instance{instance.ID: instance}}
}

func dnsProviderInstance(id string, server *httptest.Server) *Instance {
	address := server.Listener.Addr().String()
	if host, port, err := net.SplitHostPort(address); err == nil && host == "" {
		address = net.JoinHostPort("127.0.0.1", port)
	}
	instance := &Instance{ID: id, Generation: "generation-1"}
	instance.candidate = Candidate{
		Identity:    Identity{Generation: "generation-1"},
		Declaration: Declaration{ExtensionPoints: []string{extensionDNSProvider}},
		uiEndpoint:  Endpoint{Network: "tcp", Address: address, Cookie: "private-cookie"},
	}
	return instance
}

func testDeclaration() Declaration {
	return Declaration{
		PluginID:        "sample-plugin",
		ExtensionPoints: []string{extensionUIRoute, extensionResourceGroup},
		UIRouteID:       "sample-plugin",
		ResourceGroupID: "sample-plugin",
		Metadata: map[string]string{
			"ui.nav.group":               "基础设施",
			"ui.nav.label":               "域名 Token",
			"resource.group.ref":         "resource-group/sample-plugin",
			"resource.group.label":       "示例资源",
			"resource.group.description": "用于验证插件声明的资源组",
		},
	}
}
