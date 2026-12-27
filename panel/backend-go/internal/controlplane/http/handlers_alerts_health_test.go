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
