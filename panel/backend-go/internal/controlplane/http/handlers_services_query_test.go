package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sort"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// queryRecordingServiceCenter records the list query /services built.
type queryRecordingServiceCenter struct {
	ServiceCenterAPI
	queries []service.ServiceListQuery
	views   []service.ServiceView
	counts  map[string]int
	facets  map[string]map[string]int
}

func (c *queryRecordingServiceCenter) ListPage(_ context.Context, query service.ServiceListQuery) (service.ServiceListPage, error) {
	c.queries = append(c.queries, query)
	if len(c.views) == 0 {
		return service.ServiceListPage{Page: 1, PageSize: 20}, nil
	}
	filtered := make([]service.ServiceView, 0, len(c.views))
	for _, view := range c.views {
		if query.Kind != "" && query.Kind != "all" && view.Kind != query.Kind {
			continue
		}
		if query.Tag != "" {
			matched := false
			for _, tag := range view.Tags {
				if tag == query.Tag {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		filtered = append(filtered, view)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if query.Sort == "-id" {
			return filtered[i].ID > filtered[j].ID
		}
		return filtered[i].ID < filtered[j].ID
	})
	page, pageSize := query.Page, query.PageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = len(filtered)
		if pageSize == 0 {
			pageSize = 1
		}
	}
	start, end := len(filtered), len(filtered)
	if len(filtered) > 0 {
		if pageIndex := page - 1; pageIndex <= (len(filtered)-1)/pageSize {
			start = pageIndex * pageSize
			end = start + pageSize
			if end > len(filtered) {
				end = len(filtered)
			}
		}
	}
	out := service.ServiceListPage{
		Items:    append([]service.ServiceView(nil), filtered[start:end]...),
		Total:    len(filtered),
		Page:     page,
		PageSize: pageSize,
		Counts:   c.counts,
	}
	for _, facet := range query.Facets {
		if facet == service.ServiceFacetTags && c.facets != nil {
			out.Facets = c.facets
		}
	}
	return out, nil
}

type countingTrafficSource struct {
	TrafficService
	calls   int
	results map[int]service.ServiceTraffic
	err     error
}

func (s *countingTrafficSource) ServiceTraffic(_ context.Context, _ []service.ServiceTrafficRef) (map[int]service.ServiceTraffic, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return s.results, nil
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

func TestListServicesTrafficSortAndPaging(t *testing.T) {
	views := []service.ServiceView{
		{Service: storage.Service{ID: 1, Kind: storage.ServiceKindWeb, Name: "svc-1", EntryAgentID: "local", Tags: []string{"media"}}},
		{Service: storage.Service{ID: 2, Kind: storage.ServiceKindWeb, Name: "svc-2", EntryAgentID: "local", Tags: []string{"media"}}},
		{Service: storage.Service{ID: 3, Kind: storage.ServiceKindWeb, Name: "svc-3", EntryAgentID: "local", Tags: []string{"media"}}},
		{Service: storage.Service{ID: 4, Kind: storage.ServiceKindWeb, Name: "svc-4", EntryAgentID: "local", Tags: []string{"media"}}},
		{Service: storage.Service{ID: 5, Kind: storage.ServiceKindWeb, Name: "svc-5", EntryAgentID: "local", Tags: []string{"media"}}},
		{Service: storage.Service{ID: 6, Kind: storage.ServiceKindPort, Name: "svc-6", EntryAgentID: "local", Tags: []string{"game"}}},
	}
	// ID 1 absent (0), ID 3 explicit 0, ID 2 & 4 tied at 500, ID 5 highest (1000), ID 6 filtered out by kind=web.
	trafficMap := map[int]service.ServiceTraffic{
		2: {UsedBytes: 500, CycleStart: "2026-12-01T00:00:00Z", CycleEnd: "2027-01-01T00:00:00Z"},
		3: {UsedBytes: 0, CycleStart: "2026-12-01T00:00:00Z", CycleEnd: "2027-01-01T00:00:00Z"},
		4: {UsedBytes: 500, CycleStart: "2026-12-01T00:00:00Z", CycleEnd: "2027-01-01T00:00:00Z"},
		5: {UsedBytes: 1000, CycleStart: "2026-12-01T00:00:00Z", CycleEnd: "2027-01-01T00:00:00Z"},
		6: {UsedBytes: 9999, CycleStart: "2026-12-01T00:00:00Z", CycleEnd: "2027-01-01T00:00:00Z"},
	}

	type listPayload struct {
		OK       bool `json:"ok"`
		Services []struct {
			ID      int                     `json:"id"`
			Traffic *service.ServiceTraffic `json:"traffic"`
		} `json:"services"`
		Total    int                       `json:"total"`
		Page     int                       `json:"page"`
		PageSize int                       `json:"page_size"`
		Counts   map[string]int            `json:"counts"`
		Facets   map[string]map[string]int `json:"facets"`
	}

	run := func(target string) (listPayload, *queryRecordingServiceCenter, *countingTrafficSource) {
		center := &queryRecordingServiceCenter{
			views:  views,
			counts: map[string]int{"all": 6, "web": 5, "port": 1, "attention": 0},
			facets: map[string]map[string]int{"tags": {"media": 5, "game": 1}},
		}
		traffic := &countingTrafficSource{results: trafficMap}
		deps := Dependencies{
			Config:         config.Config{TrafficStatsEnabled: true},
			ServiceService: center,
			TrafficService: traffic,
		}
		rec := httptest.NewRecorder()
		deps.listServices(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, body = %s", target, rec.Code, rec.Body.String())
		}
		var payload listPayload
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("%s: decode error = %v", target, err)
		}
		return payload, center, traffic
	}

	for _, tc := range []struct {
		name         string
		target       string
		wantIDs      []int
		wantTotal    int
		wantPage     int
		wantPageSize int
	}{
		{
			name:         "desc page 1 with filter and facets",
			target:       "/panel-api/services?kind=web&facets=tags&sort=-traffic&page=1&page_size=2",
			wantIDs:      []int{5, 2},
			wantTotal:    5,
			wantPage:     1,
			wantPageSize: 2,
		},
		{
			name:         "desc page 2 keeps ID ascending for tied and zero traffic",
			target:       "/panel-api/services?kind=web&sort=-traffic&page=2&page_size=2",
			wantIDs:      []int{4, 1},
			wantTotal:    5,
			wantPage:     2,
			wantPageSize: 2,
		},
		{
			name:         "desc page 3 final zero item",
			target:       "/panel-api/services?kind=web&sort=-traffic&page=3&page_size=2",
			wantIDs:      []int{3},
			wantTotal:    5,
			wantPage:     3,
			wantPageSize: 2,
		},
		{
			name:         "desc page out of range returns empty slice",
			target:       "/panel-api/services?kind=web&sort=-traffic&page=4&page_size=2",
			wantIDs:      []int{},
			wantTotal:    5,
			wantPage:     4,
			wantPageSize: 2,
		},
		{
			name:         "asc all items keeps ID ascending for zero and tied traffic",
			target:       "/panel-api/services?kind=web&sort=traffic",
			wantIDs:      []int{1, 3, 2, 4, 5},
			wantTotal:    5,
			wantPage:     1,
			wantPageSize: 5,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, center, traffic := run(tc.target)
			gotIDs := make([]int, 0, len(payload.Services))
			for _, item := range payload.Services {
				gotIDs = append(gotIDs, item.ID)
			}
			if !reflect.DeepEqual(gotIDs, tc.wantIDs) {
				t.Fatalf("ids = %v, want %v", gotIDs, tc.wantIDs)
			}
			if payload.Total != tc.wantTotal || payload.Page != tc.wantPage || payload.PageSize != tc.wantPageSize {
				t.Fatalf("paging = (total=%d page=%d page_size=%d), want (%d,%d,%d)",
					payload.Total, payload.Page, payload.PageSize, tc.wantTotal, tc.wantPage, tc.wantPageSize)
			}
			if traffic.calls != 1 {
				t.Fatalf("ServiceTraffic calls = %d, want 1 (reuse traffic map)", traffic.calls)
			}
			if len(center.queries) != 1 || center.queries[0].Page != 1 || center.queries[0].PageSize != 0 || center.queries[0].Sort != "" {
				t.Fatalf("allQuery = %+v, want Page=1 PageSize=0 Sort=\"\"", center.queries)
			}
			if payload.Counts["web"] != 5 || payload.Counts["port"] != 1 {
				t.Fatalf("counts = %+v", payload.Counts)
			}
		})
	}

	t.Run("desc page 1 carries traffic payload and facets", func(t *testing.T) {
		payload, _, _ := run("/panel-api/services?kind=web&facets=tags&sort=-traffic&page=1&page_size=2")
		if payload.Services[0].Traffic == nil || payload.Services[0].Traffic.UsedBytes != 1000 {
			t.Fatalf("first service traffic = %+v, want 1000", payload.Services[0].Traffic)
		}
		if payload.Services[1].Traffic == nil || payload.Services[1].Traffic.UsedBytes != 500 {
			t.Fatalf("second service traffic = %+v, want 500", payload.Services[1].Traffic)
		}
		if payload.Facets["tags"]["media"] != 5 {
			t.Fatalf("facets = %+v", payload.Facets)
		}
	})
}

func TestListServicesTrafficSortFallbacks(t *testing.T) {
	views := []service.ServiceView{
		{Service: storage.Service{ID: 1, Kind: storage.ServiceKindWeb, Name: "a", EntryAgentID: "local"}},
		{Service: storage.Service{ID: 2, Kind: storage.ServiceKindWeb, Name: "b", EntryAgentID: "local"}},
		{Service: storage.Service{ID: 3, Kind: storage.ServiceKindWeb, Name: "c", EntryAgentID: "local"}},
	}

	decodeIDs := func(t *testing.T, rec *httptest.ResponseRecorder) ([]int, bool) {
		t.Helper()
		var payload struct {
			OK       bool `json:"ok"`
			Services []struct {
				ID      int                     `json:"id"`
				Traffic *service.ServiceTraffic `json:"traffic"`
			} `json:"services"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if !payload.OK {
			t.Fatalf("payload ok=false: %s", rec.Body.String())
		}
		ids := make([]int, 0, len(payload.Services))
		hasTraffic := false
		for _, item := range payload.Services {
			ids = append(ids, item.ID)
			if item.Traffic != nil {
				hasTraffic = true
			}
		}
		return ids, hasTraffic
	}

	t.Run("traffic stats disabled clears sort and falls back to default id ascending", func(t *testing.T) {
		center := &queryRecordingServiceCenter{views: views}
		traffic := &countingTrafficSource{results: map[int]service.ServiceTraffic{3: {UsedBytes: 999}}}
		deps := Dependencies{
			Config:         config.Config{TrafficStatsEnabled: false},
			ServiceService: center,
			TrafficService: traffic,
		}
		rec := httptest.NewRecorder()
		deps.listServices(rec, httptest.NewRequest(http.MethodGet, "/panel-api/services?sort=-traffic&page=1&page_size=2", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		ids, hasTraffic := decodeIDs(t, rec)
		if !reflect.DeepEqual(ids, []int{1, 2}) || hasTraffic {
			t.Fatalf("ids=%v hasTraffic=%v, want [1 2] false", ids, hasTraffic)
		}
		if traffic.calls != 0 {
			t.Fatalf("traffic calls = %d, want 0", traffic.calls)
		}
		if len(center.queries) != 1 || center.queries[0].Sort != "" {
			t.Fatalf("queries = %+v, want cleared Sort", center.queries)
		}
	})

	t.Run("nil traffic source clears sort and falls back to default id ascending", func(t *testing.T) {
		center := &queryRecordingServiceCenter{views: views}
		deps := Dependencies{
			Config:         config.Config{TrafficStatsEnabled: true},
			ServiceService: center,
			TrafficService: nil,
		}
		rec := httptest.NewRecorder()
		deps.listServices(rec, httptest.NewRequest(http.MethodGet, "/panel-api/services?sort=-traffic&page=1&page_size=2", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		ids, hasTraffic := decodeIDs(t, rec)
		if !reflect.DeepEqual(ids, []int{1, 2}) || hasTraffic {
			t.Fatalf("ids=%v hasTraffic=%v, want [1 2] false", ids, hasTraffic)
		}
		if len(center.queries) != 1 || center.queries[0].Sort != "" {
			t.Fatalf("queries = %+v, want cleared Sort", center.queries)
		}
	})

	t.Run("traffic source error falls back cleanly to default id ascending and pages", func(t *testing.T) {
		center := &queryRecordingServiceCenter{views: views}
		traffic := &countingTrafficSource{err: errors.New("traffic store unavailable")}
		deps := Dependencies{
			Config:         config.Config{TrafficStatsEnabled: true},
			ServiceService: center,
			TrafficService: traffic,
		}
		rec := httptest.NewRecorder()
		deps.listServices(rec, httptest.NewRequest(http.MethodGet, "/panel-api/services?sort=-traffic&page=2&page_size=2", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		ids, hasTraffic := decodeIDs(t, rec)
		if !reflect.DeepEqual(ids, []int{3}) || hasTraffic {
			t.Fatalf("ids=%v hasTraffic=%v, want [3] false", ids, hasTraffic)
		}
	})

	t.Run("empty filtered result does not query traffic source", func(t *testing.T) {
		center := &queryRecordingServiceCenter{views: views}
		traffic := &countingTrafficSource{results: map[int]service.ServiceTraffic{}}
		deps := Dependencies{
			Config:         config.Config{TrafficStatsEnabled: true},
			ServiceService: center,
			TrafficService: traffic,
		}
		rec := httptest.NewRecorder()
		deps.listServices(rec, httptest.NewRequest(http.MethodGet, "/panel-api/services?kind=port&sort=-traffic&page=1&page_size=20", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		ids, _ := decodeIDs(t, rec)
		if len(ids) != 0 {
			t.Fatalf("ids=%v, want empty", ids)
		}
		if traffic.calls != 0 {
			t.Fatalf("traffic calls = %d, want 0", traffic.calls)
		}
	})
}
