package service

import (
	"reflect"
	"testing"
)

// The agent tag facet counts the agents matching every filter except tag.
func TestFilterAgentListTagFacetFollowsEveryFilterExceptTag(t *testing.T) {
	agents := agentListFixture()
	for _, tc := range []struct {
		name  string
		query AgentListQuery
		want  map[string]int
	}{
		{"whole list", AgentListQuery{}, map[string]int{"hk": 2, "edge": 2, "us": 1}},
		{"tag is ignored", AgentListQuery{Tag: "us"}, map[string]int{"hk": 2, "edge": 2, "us": 1}},
		{"status applies", AgentListQuery{Status: "online", Tag: "hk"}, map[string]int{"hk": 1, "edge": 1}},
		{"mode applies", AgentListQuery{Mode: "pull"}, map[string]int{"hk": 1, "edge": 2, "us": 1}},
		{"q applies", AgentListQuery{Q: "charlie"}, map[string]int{"hk": 1}},
		{"ids apply", AgentListQuery{IDs: []string{"b2", "d4"}}, map[string]int{"us": 1, "edge": 1}},
		{"no match is empty", AgentListQuery{Q: "nothing"}, map[string]int{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.query.TagFacet = true
			tc.query.PageSize = 1
			page := FilterAgentList(agents, tc.query)
			if got := page.Facets[ServiceFacetTags]; !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("tag facet = %v, want %v", got, tc.want)
			}
		})
	}
	if page := FilterAgentList(agents, AgentListQuery{}); page.Facets != nil {
		t.Fatalf("facets without TagFacet = %v", page.Facets)
	}
	// The facet does not change the page.
	with := FilterAgentList(agents, AgentListQuery{Tag: "hk", TagFacet: true})
	without := FilterAgentList(agents, AgentListQuery{Tag: "hk"})
	if agentIDs(with.Agents) != agentIDs(without.Agents) || with.Total != without.Total || !reflect.DeepEqual(with.Counts, without.Counts) {
		t.Fatalf("facet changed the page: %s/%d vs %s/%d", agentIDs(with.Agents), with.Total, agentIDs(without.Agents), without.Total)
	}
}

func TestTagFacetCountsEachTagOncePerItem(t *testing.T) {
	items := [][]string{{"a", "b", "a"}, {"b"}, {}, nil, {"", "c"}}
	got := TagFacet(items, func(tags []string) []string { return tags })
	if want := map[string]int{"a": 1, "b": 2, "c": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("TagFacet = %v, want %v", got, want)
	}
	kept := FilterByAnyTag(items, []string{"c", "a"}, func(tags []string) []string { return tags })
	if len(kept) != 2 {
		t.Fatalf("FilterByAnyTag = %v", kept)
	}
	if all := FilterByAnyTag(items, nil, func(tags []string) []string { return tags }); len(all) != len(items) {
		t.Fatalf("FilterByAnyTag without tags = %v", all)
	}
}
