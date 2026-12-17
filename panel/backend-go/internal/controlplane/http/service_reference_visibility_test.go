package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// A restricted actor sees only the services in its scope where other
// resources list the services that use them: certificate usage and the
// resource-in-use refusals of listener and agent deletion. Services in other
// groups are counted at most, never named.
func TestServiceReferencesAreFilteredForRestrictedActor(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed router scenarios run in the full test tier")
	}
	handler, store, _ := newT7TestRouter(t, "", nil)
	ctx := service.WithSystemMutationPrincipal(context.Background(), "system:test")
	if err := store.EnsureServicesSchema(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"visible-edge", "hidden-edge"} {
		if err := store.SaveAgent(ctx, storage.AgentRow{ID: id, Name: id}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SaveRelayListeners(ctx, "visible-edge", []storage.RelayListenerRow{{
		ID: 9, AgentID: "visible-edge", Name: "shared", ListenHost: "0.0.0.0", ListenPort: 9443,
		PublicHost: "203.0.113.9", PublicPort: 9443, Enabled: true, TLSMode: "pin_or_ca", TransportMode: "tls_tcp",
		BindHostsJSON: `["0.0.0.0"]`,
	}}); err != nil {
		t.Fatal(err)
	}
	newService := func(id int, name, agentID, frontendURL string) storage.Service {
		return storage.Service{
			ID: id, Name: name, Kind: storage.ServiceKindWeb, EntryAgentID: agentID, Enabled: true,
			Entry:     storage.ServiceEntryPoint{FrontendURL: frontendURL},
			Backends:  []storage.ServiceBackend{{URL: "http://10.0.0.8:8096"}},
			Routing:   storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{9}}},
			UpdatedAt: "2026-12-17T00:00:00Z",
		}
	}
	for _, svc := range []storage.Service{
		newService(1, "Visible Media", "visible-edge", "https://visible.example.com"),
		newService(2, "Secret Media", "hidden-edge", "https://secret.example.com"),
	} {
		if err := store.SaveService(ctx, svc); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SaveManagedCertificates(ctx, []storage.ManagedCertificateRow{{
		ID: 3, Domain: "*.example.com", Enabled: true, Scope: "domain", IssuerMode: "local_http01",
		TargetAgentIDs: `["visible-edge"]`, Status: "active", Usage: "https", CertificateType: "acme",
	}}); err != nil {
		t.Fatal(err)
	}

	manager := authz.NewManager(store, authz.Options{})
	admin := authz.BootstrapActor()
	visible, err := manager.CreateResourceGroup(ctx, "visible-group", "")
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := manager.CreateResourceGroup(ctx, "hidden-group", "")
	if err != nil {
		t.Fatal(err)
	}
	role, err := manager.CreateRole(ctx, "scoped-writer", "", []string{authz.PermissionResourceRead, authz.PermissionResourceWrite})
	if err != nil {
		t.Fatal(err)
	}
	user, err := manager.CreateUser(ctx, "scoped-user", "", "correct-horse-battery", []string{role.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.GrantResourceGroup(ctx, admin, "user", user.ID, visible.ID); err != nil {
		t.Fatal(err)
	}
	for _, binding := range []struct{ kind, id, group string }{
		{"agent", "visible-edge", visible.ID},
		{"agent", "hidden-edge", hidden.ID},
		{"certificate", "3", visible.ID},
	} {
		if err := manager.BindResource(ctx, admin, binding.kind, binding.id, binding.group); err != nil {
			t.Fatal(err)
		}
	}
	login, err := manager.Login(ctx, user.Username, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}

	do := func(method, path, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		if token != "" {
			req.Header.Set("X-Panel-Token", token)
		} else {
			req.Header.Set("X-Panel-Session", login.Token)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	assertNoHidden := func(label, body string) {
		t.Helper()
		for _, leak := range []string{"Secret Media", "hidden-edge", "secret.example.com", `"id":2`, "#2"} {
			if strings.Contains(body, leak) {
				t.Fatalf("%s leaked %q: %s", label, leak, body)
			}
		}
	}
	type certList struct {
		Certificates []service.ManagedCertificate `json:"certificates"`
	}
	usage := func(label string, rec *httptest.ResponseRecorder) []service.ServiceReference {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", label, rec.Code, rec.Body.String())
		}
		var body certList
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Certificates) != 1 || body.Certificates[0].ID != 3 {
			t.Fatalf("%s certificates = %+v", label, body.Certificates)
		}
		return body.Certificates[0].UsedByServices
	}

	// The administrator sees every service that uses the certificate.
	if refs := usage("admin list", do(http.MethodGet, "/panel-api/certificates", "panel-admin-secret-token-123")); len(refs) != 2 {
		t.Fatalf("admin certificate usage = %+v", refs)
	}
	// The restricted actor sees only its own service, on both list forms.
	for _, path := range []string{"/panel-api/certificates", "/panel-api/certificates?page=1&page_size=20", "/api/agents/visible-edge/certificates"} {
		rec := do(http.MethodGet, path, "")
		refs := usage("scoped "+path, rec)
		if len(refs) != 1 || refs[0].ID != 1 || refs[0].Name != "Visible Media" || refs[0].EntryAgentID != "visible-edge" {
			t.Fatalf("scoped %s certificate usage = %+v", path, refs)
		}
		assertNoHidden("scoped "+path, rec.Body.String())
	}

	// Deleting the shared listener is refused; the hidden user is counted.
	type refusal struct {
		Code                string                     `json:"code"`
		Message             string                     `json:"message"`
		Error               string                     `json:"error"`
		Services            []service.ServiceReference `json:"services"`
		HiddenServicesCount int                        `json:"hidden_services_count"`
	}
	decodeRefusal := func(label string, rec *httptest.ResponseRecorder) refusal {
		t.Helper()
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status=%d body=%s", label, rec.Code, rec.Body.String())
		}
		var body refusal
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		assertNoHidden(label, rec.Body.String())
		return body
	}
	listener := decodeRefusal("listener delete", do(http.MethodDelete, "/panel-api/agents/visible-edge/relay-listeners/9", ""))
	if listener.Code != "resource_in_use" || len(listener.Services) != 1 || listener.Services[0].ID != 1 || listener.HiddenServicesCount != 1 {
		t.Fatalf("listener refusal = %+v", listener)
	}
	text := listener.Message + listener.Error
	if !strings.Contains(text, "Visible Media (#1)") || !strings.Contains(text, "and 1 other service not visible to you") {
		t.Fatalf("listener refusal message = %q", text)
	}

	// Deleting the listener's agent is refused because a service entered on
	// another agent relays through it; that service is not visible.
	agent := decodeRefusal("agent delete", do(http.MethodDelete, "/panel-api/agents/visible-edge", ""))
	if agent.Code != "resource_in_use" || len(agent.Services) != 0 || agent.HiddenServicesCount != 1 {
		t.Fatalf("agent refusal = %+v", agent)
	}
	if text := agent.Message + agent.Error; !strings.Contains(text, "1 service not visible to you") {
		t.Fatalf("agent refusal message = %q", text)
	}

	// The administrator's refusal still names every service.
	adminRec := do(http.MethodDelete, "/panel-api/agents/visible-edge/relay-listeners/9", "panel-admin-secret-token-123")
	if adminRec.Code != http.StatusBadRequest || !strings.Contains(adminRec.Body.String(), "Secret Media (#2)") {
		t.Fatalf("admin listener refusal status=%d body=%s", adminRec.Code, adminRec.Body.String())
	}
	if strings.Contains(adminRec.Body.String(), "hidden_services_count") {
		t.Fatalf("admin refusal counted hidden services: %s", adminRec.Body.String())
	}
}
