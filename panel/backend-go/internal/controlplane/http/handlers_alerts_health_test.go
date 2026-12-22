package http

import (
	"context"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type backendAlertFixture struct{ AlertService }

func (backendAlertFixture) ListDeliveries(context.Context, service.AlertDeliveryQuery) ([]service.AlertDelivery, error) {
	return []service.AlertDelivery{
		{EventType: service.AlertEventBackendUnhealthy, Summary: "hidden failure", TargetID: "101"},
		{EventType: service.AlertEventBackendRecovered, Summary: "hidden recovery", TargetID: "101"},
		{EventType: service.AlertEventNodeRecovered, Summary: "existing alert"},
	}, nil
}

func TestServiceHealthAlertScope(t *testing.T) {
	d := Dependencies{AlertService: backendAlertFixture{}, AccessManager: &authz.Manager{}}
	for _, bootstrap := range []bool{true, false} {
		req := httptest.NewRequest(http.MethodGet, "/panel-api/alerts/deliveries", nil)
		req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, authz.Actor{ID: "caller", Bootstrap: bootstrap}))
		rec := httptest.NewRecorder()
		d.handleAlertDeliveries(rec, req)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || strings.Contains(body, "hidden failure") != bootstrap || strings.Contains(body, "hidden recovery") != bootstrap || !strings.Contains(body, "existing alert") {
			t.Fatal(body)
		}
	}
}
