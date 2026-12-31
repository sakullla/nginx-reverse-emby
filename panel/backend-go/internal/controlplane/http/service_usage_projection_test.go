package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type scopedRelayStore struct{ storage.Store }

func (scopedRelayStore) ListAgents(context.Context) ([]storage.AgentRow, error) {
	return []storage.AgentRow{{ID: "gateway", Name: "gateway"}}, nil
}

func (scopedRelayStore) ListRelayListeners(context.Context, string) ([]storage.RelayListenerRow, error) {
	a, b := 1, 2
	return []storage.RelayListenerRow{
		{ID: 10, AgentID: "gateway", Name: "service-2", ManagedByServiceID: &b, TransportMode: "tls_tcp"},
		{ID: 20, AgentID: "gateway", Name: "service-1", ManagedByServiceID: &a, TransportMode: "tls_tcp"},
		{ID: 30, AgentID: "gateway", Name: "custom", ManagedByServiceID: &b, TransportMode: "tls_tcp"},
	}, nil
}

func TestScopedRelayOwnerBeforeSearchAndPaging(t *testing.T) {
	d, inventory := usageDependencies()
	d.RelayListenerService = service.NewRelayListenerService(config.Config{EnableLocalAgent: true, LocalAgentID: "gateway"}, scopedRelayStore{})
	type page struct {
		Listeners []panelRelayListener
		Items     []service.RelayListenerOption
		Total     int
		IDs       []int
	}
	for path, handler := range map[string]http.HandlerFunc{
		"agents/gateway/relay-listeners":    d.handleRelayListeners,
		"relay-listeners?ownership=managed": d.handleRelayListenersList,
		"relay-listeners/options":           d.handleRelayListenerOptions,
	} {
		var out page
		raw := scopedUsageGet(t, path, handler, &out)
		if strings.Contains(raw, "service-2") || !strings.Contains(raw, "service-1") || !strings.Contains(raw, "custom") || !strings.Contains(raw, "relay-10") {
			t.Errorf("%s wrong projected names: %s", path, raw)
		}
		if len(out.Listeners) > 0 && (len(out.Listeners) != 3 || out.Listeners[0].ManagedByServiceID != nil ||
			!out.Listeners[0].ManagedByService || out.Listeners[1].ManagedByServiceID == nil || *out.Listeners[1].ManagedByServiceID != 1) {
			t.Errorf("unexpected ownership: %+v", out.Listeners)
		}
	}
	for path, handler := range map[string]http.HandlerFunc{
		"relay-listeners?":                    d.handleRelayListenersList,
		"relay-listeners/options?":            d.handleRelayListenerOptions,
		"relay-listeners/options?ids_only=1&": d.handleRelayListenerOptions,
	} {
		for query, want := range map[string]int{"q=service-2": 0, "q=service-1": 1, "q=relay-10": 1, "q=service-&page_size=1": 1} {
			var out page
			scopedUsageGet(t, path+query, handler, &out)
			if out.Total != want || want == 0 && len(out.IDs)+len(out.Items)+len(out.Listeners) != 0 {
				t.Errorf("%s%s total %d, want %d", path, query, out.Total, want)
			}
		}
		var out page
		scopedUsageGet(t, path+"sort=name&page_size=1&page=2", handler, &out)
		if len(out.Items) > 0 && out.Items[0].ID != 10 || len(out.Listeners) > 0 && out.Listeners[0].ID != 10 || len(out.IDs) > 1 && out.IDs[1] != 10 {
			t.Errorf("%s sorted by hidden name: %+v", path, out)
		}
	}
	if inventory.reads != 1 {
		t.Fatalf("expected one cached service inventory, got %d", inventory.reads)
	}
	inventory.err = context.Canceled
	var out page
	if raw := scopedUsageGet(t, "relay-listeners/options", d.handleRelayListenerOptions, &out); strings.Contains(raw, "service-") {
		t.Error("missing inventory exposed an owner", raw)
	}
	admin := httptest.NewRecorder()
	d.handleRelayListenerOptions(admin, httptest.NewRequest(http.MethodGet, "/panel-api/relay-listeners/options?q=service-2", nil))
	if !strings.Contains(admin.Body.String(), "service-2") {
		t.Fatal("admin lost the original listener name", admin.Body.String())
	}
}

type managedMutationRelay struct{ RelayListenerService }

func (managedMutationRelay) Update(context.Context, string, int, service.RelayListenerInput) (service.RelayListener, error) {
	owner := 2
	return service.RelayListener{ID: 10, Name: "service-2", AgentID: "gateway", ManagedByServiceID: &owner}, nil
}

func (s managedMutationRelay) Delete(ctx context.Context, id string, listener int) (service.RelayListener, error) {
	return s.Update(ctx, id, listener, service.RelayListenerInput{})
}

func TestScopedRelayMutationHidesGeneratedNameAndOwner(t *testing.T) {
	d, _ := usageDependencies()
	d.RelayListenerService = managedMutationRelay{}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		ctx := context.WithValue(t.Context(), actorContextKey{}, authz.Actor{ID: "caller", VisibleResourceGroups: []string{"visible"}})
		req := httptest.NewRequest(method, "/panel-api/agents/gateway/relay-listeners/10", strings.NewReader("{}")).WithContext(ctx)
		req.SetPathValue("agentID", "gateway")
		req.SetPathValue("id", "10")
		rec := httptest.NewRecorder()
		d.handleRelayListener(rec, req)
		raw := rec.Body.String()
		if rec.Code != http.StatusOK || strings.Contains(raw, "managed_by_service_id") || strings.Contains(raw, "service-2") ||
			!strings.Contains(raw, `"managed_by_service":true`) || !strings.Contains(raw, "relay-10") {
			t.Errorf("%s unfiltered mutation %d %s", method, rec.Code, raw)
		}
	}
}

type usageReplayStore struct {
	RevisionService
	body []byte
}

func (s *usageReplayStore) LoadMutationResponseByKey(context.Context, string, string) (map[string]any, bool, error) {
	var payload map[string]any
	err := json.Unmarshal(s.body, &payload)
	return payload, true, err
}

func (s *usageReplayStore) SaveMutationResponse(_ context.Context, _, _, _ string, body []byte) error {
	s.body = body
	return nil
}

func TestScopedReplayProjectsUsageBeforeAndAfterReceipt(t *testing.T) {
	d, _ := usageDependencies()
	ctx := context.WithValue(t.Context(), actorContextKey{}, authz.Actor{ID: "caller", VisibleResourceGroups: []string{"visible"}})
	for _, tc := range []struct{ field, path, resource string }{
		{"agent", "agents/edge", `{"id":"edge","services_count":{"web":99}}`},
		{"listener", "agents/gateway/relay-listeners/10", `{"id":10,"name":"service-2","managed_by_service_id":2}`},
	} {
		req := httptest.NewRequest(http.MethodPut, "/panel-api/"+tc.path, strings.NewReader("{}")).WithContext(ctx)
		req.Header.Set("Idempotency-Key", "test-key")
		fingerprint, err := panelMutationRequestFingerprint(req)
		if err != nil {
			t.Fatal(err)
		}
		result := revision.MutationResult{Operation: storage.OperationRow{ID: "op1"}, HTTPRequestFingerprint: fingerprint,
			ReplayResourceField: tc.field, ReplayResource: json.RawMessage(tc.resource)}
		store := &usageReplayStore{}
		d.RevisionService = store
		store.body, err = json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		for _, stage := range []string{"recovered", "cached", "legacy"} {
			if stage == "legacy" {
				store.body, err = json.Marshal(map[string]any{"http_request_fingerprint": fingerprint, "operation_id": "op1",
					"status_url": "/panel-api/operations/op1", tc.field: result.ReplayResource})
				if err != nil {
					t.Fatal(err)
				}
			}
			rec := httptest.NewRecorder()
			if !d.replayPanelMutation(rec, req) || rec.Code != http.StatusAccepted || rec.Header().Get("Idempotency-Replayed") != "true" {
				t.Fatalf("%s %s failed to replay: %d %s", tc.field, stage, rec.Code, rec.Body)
			}
			raw := rec.Body.String()
			if !strings.Contains(raw, `"operation_id":"op1"`) || !strings.Contains(raw, `"`+tc.field+`":{`) ||
				strings.Contains(raw, "services_count") || strings.Contains(raw, "managed_by_service_id") || strings.Contains(raw, "service-2") ||
				tc.field == "listener" && (!strings.Contains(raw, `"managed_by_service":true`) || !strings.Contains(raw, "relay-10")) {
				t.Errorf("%s %s leaked hidden usage or lost the resource: %s", tc.field, stage, raw)
			}
		}
	}
}
