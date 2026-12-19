package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

// queryRecordingServiceCenter records the list query /services built.
type queryRecordingServiceCenter struct {
	ServiceCenterAPI
	queries []service.ServiceListQuery
}

func (c *queryRecordingServiceCenter) ListPage(_ context.Context, query service.ServiceListQuery) (service.ServiceListPage, error) {
	c.queries = append(c.queries, query)
	return service.ServiceListPage{Page: 1, PageSize: 20}, nil
}

// relay_listener_id takes one id or a comma list (any of the listeners);
// invalid and duplicate entries are dropped.
func TestListServicesRelayListenerIDList(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want []int
	}{
		{"", nil},
		{"7", []int{7}},
		{"7,9,12", []int{7, 9, 12}},
		{"9, 9,abc,0,-3,4", []int{9, 4}},
		{"abc", nil},
	} {
		center := &queryRecordingServiceCenter{}
		deps := Dependencies{ServiceService: center}
		target := "/panel-api/services"
		if tc.raw != "" {
			target += "?relay_listener_id=" + url.QueryEscape(tc.raw)
		}
		recorder := httptest.NewRecorder()
		deps.listServices(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		if recorder.Code != http.StatusOK || len(center.queries) != 1 {
			t.Fatalf("relay_listener_id=%q: status %d, %d queries", tc.raw, recorder.Code, len(center.queries))
		}
		query := center.queries[0]
		got := query.RelayListenerIDs
		if len(got) == 0 {
			got = nil
		}
		if !reflect.DeepEqual(got, tc.want) || query.RelayListenerID != 0 {
			t.Fatalf("relay_listener_id=%q: ids %v (single %d), want %v", tc.raw, query.RelayListenerIDs, query.RelayListenerID, tc.want)
		}
	}
}
