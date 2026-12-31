package service

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func pageNames(page ServiceListPage) string {
	names := []string{}
	for _, item := range page.Items {
		names = append(names, item.Name)
	}
	return strings.Join(names, ",")
}

// Counts follow every filter except kind; tag facets follow every filter
// except tag; Visible hides services before anything is counted.
func TestServiceListCountsFacetsAndVisibility(t *testing.T) {
	h := newServiceCenterHarness(t)
	add := func(input ServiceInput, name string, tags ...string) int {
		input.Name = name
		input.Tags = tags
		return h.create(input).Service.ID
	}
	add(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.1:8096"), "media", "media", "home")
	add(webInput("edge-a", "", "http://books.example.com", "http://10.0.0.2:8096"), "books", "media", "books")
	add(portInput("edge-a", "", 2222, "10.0.0.3", 22), "ssh", "ops")
	hidden := add(webInput("edge-b", "", "http://other.example.com", "http://10.0.0.4:8096"), "other", "media")
	h.applyAll()
	h.fail("edge-b", "bind: address already in use")

	count := func(query ServiceListQuery) ServiceListPage {
		t.Helper()
		page, err := h.svc.ListPage(context.Background(), query)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	wantCounts := func(label string, page ServiceListPage, all, web, port, attention int) {
		t.Helper()
		got := page.Counts
		if got["all"] != all || got[storage.ServiceKindWeb] != web || got[storage.ServiceKindPort] != port || got[ServiceStatusAttention] != attention {
			t.Fatalf("%s counts = %v, want all=%d web=%d port=%d attention=%d", label, got, all, web, port, attention)
		}
	}
	wantCounts("unfiltered", count(ServiceListQuery{}), 4, 3, 1, 1)
	wantCounts("kind=port keeps counts", count(ServiceListQuery{Kind: storage.ServiceKindPort}), 4, 3, 1, 1)
	wantCounts("tag=media", count(ServiceListQuery{Tag: "media"}), 3, 3, 0, 1)
	wantCounts("q=books", count(ServiceListQuery{Q: "books"}), 1, 1, 0, 0)
	wantCounts("status=attention", count(ServiceListQuery{Status: ServiceStatusAttention}), 1, 1, 0, 1)
	wantCounts("status=active", count(ServiceListQuery{Status: ServiceStatusActive}), 3, 2, 1, 0)
	wantCounts("agent_id=edge-b", count(ServiceListQuery{AgentID: "edge-b"}), 1, 1, 0, 1)
	wantCounts("no match", count(ServiceListQuery{Q: "zzz"}), 0, 0, 0, 0)

	facets := count(ServiceListQuery{Facets: []string{ServiceFacetTags}, Tag: "books", Kind: storage.ServiceKindWeb})
	tags := facets.Facets[ServiceFacetTags]
	if !reflect.DeepEqual(tags, map[string]int{"media": 3, "home": 1, "books": 1}) || pageNames(facets) != "books" {
		t.Fatalf("tag facets (web, tag excluded) = %v items %s", tags, pageNames(facets))
	}
	if page := count(ServiceListQuery{}); page.Facets != nil {
		t.Fatalf("facets returned without being requested: %v", page.Facets)
	}

	visible := func(view ServiceView) (bool, error) { return view.ID != hidden, nil }
	restricted := count(ServiceListQuery{Visible: visible, Facets: []string{ServiceFacetTags}})
	wantCounts("restricted", restricted, 3, 2, 1, 0)
	if restricted.Total != 3 || restricted.Facets[ServiceFacetTags]["media"] != 2 {
		t.Fatalf("restricted page = total %d facets %v", restricted.Total, restricted.Facets)
	}
	for _, item := range restricted.Items {
		if item.ID == hidden {
			t.Fatal("restricted list returned a hidden service")
		}
	}
	if _, err := h.svc.ListPage(context.Background(), ServiceListQuery{Visible: func(ServiceView) (bool, error) {
		return false, fmt.Errorf("visibility unavailable")
	}}); err == nil {
		t.Fatal("visibility errors are not reported")
	}

	// Paging boundaries.
	paged := count(ServiceListQuery{Sort: "name", PageSize: 2, Page: 2})
	if pageNames(paged) != "other,ssh" || paged.Total != 4 {
		t.Fatalf("page 2 = %s total %d", pageNames(paged), paged.Total)
	}
	if beyond := count(ServiceListQuery{PageSize: 2, Page: 1 << 30}); len(beyond.Items) != 0 || beyond.Total != 4 {
		t.Fatalf("page beyond the end = %#v", beyond)
	}
	if desc := count(ServiceListQuery{Sort: "-name"}); pageNames(desc) != "ssh,other,media,books" {
		t.Fatalf("sort -name = %s", pageNames(desc))
	}
}
