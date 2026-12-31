package http

import (
	"context"
	"encoding/json"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type alertBindingFixture struct {
	authz.Store
	batches int
}

func (s *alertBindingFixture) ListResourceBindingsForKinds(context.Context, []string) ([]storage.ResourceBindingRow, error) {
	s.batches++
	return []storage.ResourceBindingRow{
		{ResourceKind: "agent", ResourceID: "edge", ResourceGroupID: "visible"},
		{ResourceKind: "agent", ResourceID: "remote", ResourceGroupID: "hidden"},
		{ResourceKind: "http_rule", ResourceID: "edge:12", ResourceGroupID: "visible"},
	}, nil
}

type backendAlertFixture struct {
	AlertService
	retryCalled bool
}

func (*backendAlertFixture) ListDeliveries(context.Context, service.AlertDeliveryQuery) ([]service.AlertDelivery, error) {
	return []service.AlertDelivery{
		{ID: 1, EventType: service.AlertEventBackendUnhealthy, Summary: "hidden failure", TargetID: "101"},
		{ID: 2, EventType: service.AlertEventBackendRecovered, Summary: "hidden recovery", TargetID: "101"},
		{ID: 3, EventType: service.AlertEventNodeRecovered, TargetID: "edge", Summary: "existing alert 1"},
		{ID: 4, EventType: service.AlertEventNodeOffline, TargetID: "edge", Summary: "existing alert 2"},
		{ID: 5, EventType: service.AlertEventNodeOffline, TargetID: "remote", AgentName: "private node"},
		{ID: 6, EventType: service.AlertEventTrafficQuotaBlocked, TargetID: "remote", AgentName: "private node"},
		{ID: 7, EventType: service.AlertEventNodeOffline, AgentName: "private node"},
	}, nil
}

func (f *backendAlertFixture) QueryDeliveries(ctx context.Context, q service.AlertDeliveryQuery) (service.AlertDeliveryPage, error) {
	items, err := f.ListDeliveries(ctx, q)
	if err != nil {
		return service.AlertDeliveryPage{}, err
	}
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	return service.AlertDeliveryPage{
		Deliveries: items,
		Total:      int64(len(items)),
		Page:       page,
		PageSize:   pageSize,
		HasMore:    false,
	}, nil
}

func (f *backendAlertFixture) GetDelivery(_ context.Context, id uint64) (service.AlertDelivery, error) {
	if id == 1 {
		return service.AlertDelivery{ID: 1, EventType: service.AlertEventBackendUnhealthy, Summary: "hidden failure", TargetID: "101"}, nil
	}
	return service.AlertDelivery{}, service.ErrAlertDeliveryNotFound
}

func (f *backendAlertFixture) RetryDelivery(_ context.Context, id uint64) (service.AlertDelivery, error) {
	f.retryCalled = true
	return service.AlertDelivery{ID: 99, Status: "sent"}, nil
}

func TestServiceHealthAlertScope(t *testing.T) {
	d := Dependencies{AlertService: &backendAlertFixture{}, AccessManager: authz.NewManager(&alertBindingFixture{}, authz.Options{})}
	for _, bootstrap := range []bool{true, false} {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/alerts/deliveries", nil)
		req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, authz.Actor{ID: "caller", VisibleResourceGroups: []string{"visible"}, Bootstrap: bootstrap}))
		rec := httptest.NewRecorder()
		d.handleAlertDeliveries(rec, req)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || strings.Contains(body, "hidden failure") != bootstrap || strings.Contains(body, "hidden recovery") != bootstrap || strings.Contains(body, "private node") != bootstrap || !strings.Contains(body, "existing alert") {
			t.Fatal(body)
		}
	}
}

func TestServiceHealthAlertScopePaginationAndRetryVisibility(t *testing.T) {
	fixture := &backendAlertFixture{}
	bindings := &alertBindingFixture{}
	d := Dependencies{AlertService: fixture, AccessManager: authz.NewManager(bindings, authz.Options{})}
	restrictedCtx := context.WithValue(context.Background(), actorContextKey{}, authz.Actor{ID: "caller", VisibleResourceGroups: []string{"visible"}, Bootstrap: false})

	// Restricted caller sees 2 visible deliveries (IDs 3 and 4); page_size=1 must paginate accurately
	req1 := httptest.NewRequest(http.MethodGet, "/panel-api/alerts/deliveries?page=1&page_size=1", nil).WithContext(restrictedCtx)
	rec1 := httptest.NewRecorder()
	d.handleAlertDeliveries(rec1, req1)
	if bindings.batches != 1 {
		t.Fatalf("expected one permissions batch, got %d", bindings.batches)
	}
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}
	var p1 struct {
		Deliveries []service.AlertDelivery `json:"deliveries"`
		Total      int64                   `json:"total"`
		Page       int                     `json:"page"`
		PageSize   int                     `json:"page_size"`
		HasMore    bool                    `json:"has_more"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &p1); err != nil || p1.Total != 2 || len(p1.Deliveries) != 1 || p1.Deliveries[0].ID != 3 || !p1.HasMore {
		t.Fatalf("unexpected restricted page 1: %s", rec1.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodGet, "/panel-api/alerts/deliveries?page=2&page_size=1", nil).WithContext(restrictedCtx)
	rec2 := httptest.NewRecorder()
	d.handleAlertDeliveries(rec2, req2)
	var p2 struct {
		Deliveries []service.AlertDelivery `json:"deliveries"`
		Total      int64                   `json:"total"`
		HasMore    bool                    `json:"has_more"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &p2); err != nil || p2.Total != 2 || len(p2.Deliveries) != 1 || p2.Deliveries[0].ID != 4 || p2.HasMore {
		t.Fatalf("unexpected restricted page 2: %s", rec2.Body.String())
	}

	// Restricted caller cannot retry hidden backend delivery (ID 1)
	retryReq := httptest.NewRequest(http.MethodPost, "/panel-api/alerts/deliveries/1/retry", nil).WithContext(restrictedCtx)
	retryReq.SetPathValue("id", "1")
	retryRec := httptest.NewRecorder()
	d.handleAlertDeliveryRetry(retryRec, retryReq)
	if retryRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on hidden delivery retry, got %d: %s", retryRec.Code, retryRec.Body.String())
	}
	if fixture.retryCalled {
		t.Fatalf("expected RetryDelivery not to be called for unauthorized delivery")
	}
}

type movedServiceAlerts struct{ AlertService }

func (m movedServiceAlerts) GetDelivery(_ context.Context, id uint64) (service.AlertDelivery, error) {
	return service.AlertDelivery{
		ID: id, EventType: service.AlertEventBackendUnhealthy, TargetID: "12", AgentID: "remote",
		OccurredAt:       "2026-12-31T06:32:00Z",
		AffectedServices: []service.ServiceReference{{ID: 12, EntryAgentID: "edge"}},
	}, nil
}

func (m movedServiceAlerts) QueryDeliveries(ctx context.Context, _ service.AlertDeliveryQuery) (service.AlertDeliveryPage, error) {
	failure, _ := m.GetDelivery(ctx, 1)
	recovery, _ := m.GetDelivery(ctx, 2)
	recovery.EventType, recovery.AgentID = service.AlertEventBackendRecovered, "edge"
	return service.AlertDeliveryPage{Page: 1, PageSize: 50, Total: 2, Deliveries: []service.AlertDelivery{failure, recovery}}, nil
}

func (m movedServiceAlerts) RetryDelivery(ctx context.Context, id uint64) (service.AlertDelivery, error) {
	d, _ := m.GetDelivery(ctx, 3)
	d.RetryOfDeliveryID = id
	return d, nil
}

func TestServiceHealthAlertOriginalNodeVisibility(t *testing.T) {
	for _, groups := range [][]string{{"visible"}, {"visible", "hidden"}} {
		bindings := &alertBindingFixture{}
		d := Dependencies{AlertService: movedServiceAlerts{}, AccessManager: authz.NewManager(bindings, authz.Options{})}
		ctx := context.WithValue(t.Context(), actorContextKey{}, authz.Actor{ID: "caller", VisibleResourceGroups: groups})
		wantOriginal := ""
		if len(groups) > 1 {
			wantOriginal = "remote"
		}
		check := func(item service.AlertDelivery) {
			t.Helper()
			if item.AgentID != wantOriginal || item.OccurredAt != "2026-12-31T06:32:00Z" ||
				len(item.AffectedServices) != 1 || item.AffectedServices[0].EntryAgentID != "edge" {
				t.Fatalf("wrong projection for %v: %+v", groups, item)
			}
		}
		list := httptest.NewRecorder()
		d.handleAlertDeliveries(list, httptest.NewRequest(http.MethodGet, "/panel-api/alerts/deliveries", nil).WithContext(ctx))
		var page service.AlertDeliveryPage
		if list.Code != 200 || json.Unmarshal(list.Body.Bytes(), &page) != nil || len(page.Deliveries) != 2 ||
			page.Deliveries[1].AgentID != "edge" || bindings.batches != 1 {
			t.Fatalf("invalid scoped list %d batches: %s", bindings.batches, list.Body.String())
		}
		check(page.Deliveries[0])
		retryReq := httptest.NewRequest(http.MethodPost, "/panel-api/alerts/deliveries/1/retry", nil).WithContext(ctx)
		retryReq.SetPathValue("id", "1")
		retry := httptest.NewRecorder()
		d.handleAlertDeliveryRetry(retry, retryReq)
		var response struct {
			Delivery service.AlertDelivery `json:"delivery"`
		}
		if retry.Code != 200 || json.Unmarshal(retry.Body.Bytes(), &response) != nil || response.Delivery.RetryOfDeliveryID != 1 {
			t.Fatal(retry.Body.String())
		}
		check(response.Delivery)
		if wantOriginal == "" && strings.Contains(list.Body.String()+retry.Body.String(), "remote") {
			t.Fatal("restricted agent leaked")
		}
	}
}
