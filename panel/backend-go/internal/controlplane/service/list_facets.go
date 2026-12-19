package service

// TagFacet counts, for every tag, the items carrying it (each tag once per
// item). It is the facets=tags aggregate of the paged lists: callers pass
// the items matching every filter except the tag filter.
func TagFacet[T any](items []T, tags func(T) []string) map[string]int {
	facet := map[string]int{}
	for _, item := range items {
		values := tags(item)
		for index, value := range values {
			if value == "" || containsString(values[:index], value) {
				continue
			}
			facet[value]++
		}
	}
	return facet
}

// FilterByAnyTag keeps the items carrying any of the requested tags (the
// tags list filter: exact match, any of); no requested tag keeps every item.
func FilterByAnyTag[T any](items []T, requested []string, tags func(T) []string) []T {
	if len(requested) == 0 {
		return items
	}
	kept := make([]T, 0, len(items))
	for _, item := range items {
		if matchesTagsFilter(requested, tags(item)) {
			kept = append(kept, item)
		}
	}
	return kept
}

// AgentTags, CertificateTags and RelayListenerTags read the tags of a list
// item (TagFacet, FilterByAnyTag).
func AgentTags(agent AgentSummary) []string             { return agent.Tags }
func CertificateTags(cert ManagedCertificate) []string  { return cert.Tags }
func RelayListenerTags(listener RelayListener) []string { return listener.Tags }
