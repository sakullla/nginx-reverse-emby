package pluginsdk

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTTPBackendProviderMiddlewareAuthenticatesAndHidesCapability(t *testing.T) {
	endpoint := HTTPBackendProviderEndpoint{InstanceID: "instance-1", ProviderID: "default", Generation: "generation-1", Endpoint: filepath.Join(t.TempDir(), "provider.sock"), Credential: strings.Repeat("a", 64)}
	called := 0
	handler := authenticatedHTTPBackendProvider(endpoint, http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		called++
		for _, header := range []string{HeaderHTTPBackendProviderCredential, HeaderHTTPBackendProviderInstance, HeaderHTTPBackendProviderID, HeaderHTTPBackendProviderGeneration, HeaderHTTPBackendProviderProbe} {
			if request.Header.Get(header) != "" {
				t.Fatalf("handler observed internal header %s", header)
			}
		}
		response.WriteHeader(http.StatusAccepted)
	}))

	business := httptest.NewRequest(http.MethodGet, HTTPBackendProviderReadyPath, nil)
	setSDKProviderHeaders(business.Header, endpoint, false)
	businessResult := httptest.NewRecorder()
	handler.ServeHTTP(businessResult, business)
	if businessResult.Code != http.StatusAccepted || called != 1 {
		t.Fatalf("reserved path without probe = %d/called %d, want handler", businessResult.Code, called)
	}
	if businessResult.Header().Get(HeaderHTTPBackendProviderGeneration) != "" {
		t.Fatal("business request exposed readiness identity")
	}

	probe := httptest.NewRequest(http.MethodGet, HTTPBackendProviderReadyPath, nil)
	setSDKProviderHeaders(probe.Header, endpoint, true)
	probeResult := httptest.NewRecorder()
	handler.ServeHTTP(probeResult, probe)
	if probeResult.Code != http.StatusNoContent || probeResult.Header().Get(HeaderHTTPBackendProviderGeneration) != endpoint.Generation || called != 1 {
		t.Fatalf("probe = %d/%q/called %d", probeResult.Code, probeResult.Header().Get(HeaderHTTPBackendProviderGeneration), called)
	}

	wrong := httptest.NewRequest(http.MethodGet, "/", nil)
	setSDKProviderHeaders(wrong.Header, endpoint, false)
	wrong.Header.Set(HeaderHTTPBackendProviderCredential, strings.Repeat("b", 64))
	wrongResult := httptest.NewRecorder()
	handler.ServeHTTP(wrongResult, wrong)
	if wrongResult.Code != http.StatusUnauthorized || called != 1 {
		t.Fatalf("wrong credential = %d/called %d", wrongResult.Code, called)
	}
}

func setSDKProviderHeaders(header http.Header, endpoint HTTPBackendProviderEndpoint, probe bool) {
	header.Set(HeaderHTTPBackendProviderCredential, endpoint.Credential)
	header.Set(HeaderHTTPBackendProviderInstance, endpoint.InstanceID)
	header.Set(HeaderHTTPBackendProviderID, endpoint.ProviderID)
	header.Set(HeaderHTTPBackendProviderGeneration, endpoint.Generation)
	if probe {
		header.Set(HeaderHTTPBackendProviderProbe, "ready-v1")
	}
}
