package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// serviceReferenceFixture is a store with two resource groups: the scoped
// user sees visible-edge and its service "Visible Media" (#1); "Secret
// Media" (#2, entered on hidden-edge, relaying through listener 9 on
// visible-edge) and "Shadow Media" (#3, entered on visible-edge but bound to
// the hidden group) belong to the other group.
type serviceReferenceFixture struct {
	handler http.Handler
	store   *storage.SQLiteStore
	ctx     context.Context
	session string
}

func newServiceReferenceFixture(t *testing.T) serviceReferenceFixture {
	t.Helper()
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
	newService := func(id int, name, agentID, frontendURL string, relay bool) storage.Service {
		svc := storage.Service{
			ID: id, Name: name, Kind: storage.ServiceKindWeb, EntryAgentID: agentID, Enabled: true,
			Entry:     storage.ServiceEntryPoint{FrontendURL: frontendURL},
			Backends:  []storage.ServiceBackend{{URL: "http://10.0.0.8:8096"}},
			Routing:   storage.ServiceRouting{PathMode: storage.ServicePathDirect},
			UpdatedAt: "2026-12-17T00:00:00Z",
		}
		if relay {
			svc.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{9}}}
		}
		return svc
	}
	for _, svc := range []storage.Service{
		newService(1, "Visible Media", "visible-edge", "https://visible.example.com", true),
		newService(2, "Secret Media", "hidden-edge", "https://secret.example.com", true),
		newService(3, "Shadow Media", "visible-edge", "http://shadow.internal.test", false),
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
	// Shadow Media runs on the visible agent but belongs to the hidden group.
	if err := store.BindResource(ctx, storage.ResourceBindingRow{
		ID: "res-shadow", ResourceKind: "http_rule", ResourceID: "visible-edge:3", ResourceGroupID: hidden.ID, UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	login, err := manager.Login(ctx, user.Username, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	return serviceReferenceFixture{handler: handler, store: store, ctx: ctx, session: login.Token}
}

// do sends a request as the scoped user, or with the panel token when token
// is set.
func (f serviceReferenceFixture) do(t *testing.T, method, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("X-Panel-Token", token)
	} else {
		req.Header.Set("X-Panel-Session", f.session)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

const serviceReferenceAdminToken = "panel-admin-secret-token-123"

// assertNoHiddenServices fails when a response names a service of the hidden
// group or the hidden agent.
func assertNoHiddenServices(t *testing.T, label, body string) {
	t.Helper()
	for _, leak := range []string{"Secret Media", "Shadow Media", "hidden-edge", "secret.example.com", "shadow.internal.test", `"id":2`, `"id":3,"name"`, "#2", "#3"} {
		if strings.Contains(body, leak) {
			t.Fatalf("%s leaked %q: %s", label, leak, body)
		}
	}
}

// A restricted actor sees only the services in its scope where other
// resources list the services that use them: certificate usage and the
// resource-in-use refusals of listener and agent deletion. Services in other
// groups are counted at most, never named.
func TestServiceReferencesAreFilteredForRestrictedActor(t *testing.T) {
	f := newServiceReferenceFixture(t)
	do := func(method, path, token string) *httptest.ResponseRecorder {
		t.Helper()
		return f.do(t, method, path, token)
	}
	assertNoHidden := func(label, body string) {
		t.Helper()
		assertNoHiddenServices(t, label, body)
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
	if refs := usage("admin list", do(http.MethodGet, "/panel-api/certificates", serviceReferenceAdminToken)); len(refs) != 2 {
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
	adminRec := do(http.MethodDelete, "/panel-api/agents/visible-edge/relay-listeners/9", serviceReferenceAdminToken)
	if adminRec.Code != http.StatusBadRequest || !strings.Contains(adminRec.Body.String(), "Secret Media (#2)") {
		t.Fatalf("admin listener refusal status=%d body=%s", adminRec.Code, adminRec.Body.String())
	}
	if strings.Contains(adminRec.Body.String(), "hidden_services_count") {
		t.Fatalf("admin refusal counted hidden services: %s", adminRec.Body.String())
	}
}

// Alert deliveries, per-service traffic and access log queries follow the
// caller's scope: node and certificate events name only the caller's
// services, traffic breakdowns omit other groups' services, and a service
// filter on another group's service is refused.
func TestServiceProjectionsAreFilteredForRestrictedActor(t *testing.T) {
	f := newServiceReferenceFixture(t)
	now := time.Now().UTC()
	for _, row := range []storage.AlertDeliveryRow{
		{ChannelID: "ch-1", ChannelName: "ops", ChannelType: "webhook", EventType: "node.offline", TargetID: "visible-edge",
			DedupKey: "node.offline:visible-edge", Severity: "critical", Title: "offline", Status: "sent", Attempts: 1, CreatedAt: now.Add(-3 * time.Second)},
		{ChannelID: "ch-1", ChannelName: "ops", ChannelType: "webhook", EventType: "node.offline", TargetID: "hidden-edge",
			DedupKey: "node.offline:hidden-edge", Severity: "critical", Title: "offline", Status: "sent", Attempts: 1, CreatedAt: now.Add(-2 * time.Second)},
		{ChannelID: "ch-1", ChannelName: "ops", ChannelType: "webhook", EventType: "cert.expiring", TargetID: "3",
			DedupKey: "cert.expiring:3", Severity: "warning", Title: "expiring", Status: "sent", Attempts: 1, CreatedAt: now.Add(-time.Second)},
	} {
		if _, err := f.store.RecordAlertDelivery(f.ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	type deliveryList struct {
		Deliveries []service.AlertDelivery `json:"deliveries"`
	}
	affected := func(label string, rec *httptest.ResponseRecorder) map[string][]int {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", label, rec.Code, rec.Body.String())
		}
		var body deliveryList
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		result := map[string][]int{}
		for _, delivery := range body.Deliveries {
			ids := []int{}
			for _, ref := range delivery.AffectedServices {
				ids = append(ids, ref.ID)
			}
			result[delivery.EventType+":"+delivery.TargetID] = ids
		}
		return result
	}
	same := func(got, want []int) bool {
		if len(got) != len(want) {
			return false
		}
		for index := range got {
			if got[index] != want[index] {
				return false
			}
		}
		return true
	}

	// The administrator sees every affected service.
	adminAffected := affected("admin deliveries", f.do(t, http.MethodGet, "/panel-api/alerts/deliveries", serviceReferenceAdminToken))
	for key, want := range map[string][]int{
		"node.offline:visible-edge": {1, 3},
		"node.offline:hidden-edge":  {2},
		"cert.expiring:3":           {1, 2},
	} {
		if !same(adminAffected[key], want) {
			t.Fatalf("admin %s affected = %v, want %v", key, adminAffected[key], want)
		}
	}
	// The restricted actor sees only its own service in every event.
	rec := f.do(t, http.MethodGet, "/panel-api/alerts/deliveries", "")
	scopedAffected := affected("scoped deliveries", rec)
	for key, want := range map[string][]int{
		"node.offline:visible-edge": {1},
		"node.offline:hidden-edge":  {},
		"cert.expiring:3":           {1},
	} {
		if !same(scopedAffected[key], want) {
			t.Fatalf("scoped %s affected = %v, want %v", key, scopedAffected[key], want)
		}
	}
	for _, leak := range []string{"Secret Media", "Shadow Media", "secret.example.com", "shadow.internal.test"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Fatalf("scoped deliveries leaked %q: %s", leak, rec.Body.String())
		}
	}

	// Per-service traffic on the shared agent: Visible Media and Shadow Media.
	bucket := now.Truncate(time.Hour)
	for _, scopeID := range []string{"1", "3"} {
		if err := f.store.IncrementTrafficBuckets(f.ctx, storage.TrafficDelta{
			AgentID: "visible-edge", ScopeType: storage.ServiceTrafficScopeType, ScopeID: scopeID,
			BucketStart: bucket, RXBytes: 4096, TXBytes: 1024,
		}); err != nil {
			t.Fatal(err)
		}
	}
	summaryServices := func(label, token string) []string {
		t.Helper()
		rec := f.do(t, http.MethodGet, "/panel-api/agents/visible-edge/traffic-summary", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", label, rec.Code, rec.Body.String())
		}
		var body struct {
			Summary service.TrafficSummary `json:"summary"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, row := range body.Summary.Services {
			ids = append(ids, row.ScopeID)
		}
		return ids
	}
	if ids := summaryServices("admin summary", serviceReferenceAdminToken); len(ids) != 2 {
		t.Fatalf("admin traffic summary services = %v", ids)
	}
	if ids := summaryServices("scoped summary", ""); len(ids) != 1 || ids[0] != "1" {
		t.Fatalf("scoped traffic summary services = %v", ids)
	}
	topRules := func(label, token string) []service.TrafficAggregateRule {
		t.Helper()
		rec := f.do(t, http.MethodGet, "/panel-api/traffic-aggregate?granularity=hour", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", label, rec.Code, rec.Body.String())
		}
		var body struct {
			TopRules []service.TrafficAggregateRule `json:"top_rules"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.TopRules
	}
	if rules := topRules("admin aggregate", serviceReferenceAdminToken); len(rules) != 2 {
		t.Fatalf("admin top rules = %+v", rules)
	}
	scopedRules := topRules("scoped aggregate", "")
	if len(scopedRules) != 1 || scopedRules[0].ScopeID != "1" || !strings.Contains(scopedRules[0].Label, "Visible Media") {
		t.Fatalf("scoped top rules = %+v", scopedRules)
	}
	trend := func(scopeID, token string) int {
		return f.do(t, http.MethodGet, "/panel-api/agents/visible-edge/traffic-trend?granularity=hour&scope_type=service&scope_id="+scopeID, token).Code
	}
	if code := trend("3", ""); code != http.StatusForbidden {
		t.Fatalf("scoped trend of hidden service status = %d", code)
	}
	if code := f.do(t, http.MethodGet, "/panel-api/agents/visible-edge/traffic-trend?granularity=hour&scope_type=http_rule&scope_id=3", "").Code; code != http.StatusForbidden {
		t.Fatalf("scoped trend of hidden service by rule-era scope status = %d", code)
	}
	if code := trend("1", ""); code != http.StatusOK {
		t.Fatalf("scoped trend of own service status = %d", code)
	}
	if code := trend("3", serviceReferenceAdminToken); code != http.StatusOK {
		t.Fatalf("admin trend of service 3 status = %d", code)
	}

	// Filtering access logs by another group's service is refused before
	// the agent is queried; the caller's own service passes the check.
	if rec := f.do(t, http.MethodGet, "/panel-api/agents/visible-edge/access-logs?service_id=3", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("scoped access logs of hidden service status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := f.do(t, http.MethodGet, "/panel-api/agents/visible-edge/access-logs?rule_id=3", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("scoped access logs of hidden rule alias status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := f.do(t, http.MethodGet, "/panel-api/agents/visible-edge/access-logs?service_id=1", ""); rec.Code == http.StatusForbidden {
		t.Fatalf("scoped access logs of own service refused: %s", rec.Body.String())
	}
}

// Access log entries of services outside the caller's scope are dropped;
// entries without a service stay.
func TestFilterAccessLogEntriesKeepsVisibleServices(t *testing.T) {
	entries := []any{
		map[string]any{"service_id": float64(1), "host": "visible.example.com"},
		map[string]any{"service_id": float64(3), "host": "shadow.internal.test"},
		map[string]any{"rule_id": float64(3), "service_id": "3", "host": "shadow.internal.test"},
		map[string]any{"service_id": float64(0), "host": "unmatched"},
		map[string]any{"host": "no-service"},
	}
	kept, dropped := filterAccessLogEntries(entries, map[int]struct{}{1: {}})
	if dropped != 2 || len(kept) != 3 {
		t.Fatalf("kept=%v dropped=%d", kept, dropped)
	}
	for _, raw := range kept {
		if strings.Contains(raw.(map[string]any)["host"].(string), "shadow") {
			t.Fatalf("hidden entry kept: %v", kept)
		}
	}
}
