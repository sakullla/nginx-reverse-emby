import { computed, unref } from 'vue'
import { tagFacetEntries } from '../api/listContracts.js'
import { useResourceListQuery } from './useResourceListQuery'

/**
 * Tag facet of a paged resource list (GET /certificates or /relay-listeners
 * with facets=tags and a one-item page): [{ tag, count }] over every active
 * filter except tags, most used first. Pass the list's own filters (scope,
 * q, enabled, status and the extended filters); the tags filter is dropped
 * here. Cached under [resourceKey, ...], so list invalidations refresh it.
 * @param {{ resourceKey: string, fetcher: Function, agentFilter?, q?, enabledFilter?, status?, filters?, enabled? }} options
 */
export function useListTagFacets(options = {}) {
  const facetFilters = computed(() => {
    const raw = unref(options.filters)
    const rest = { ...(raw && typeof raw === 'object' ? raw : {}) }
    delete rest.tags
    return { ...rest, facets: ['tags'] }
  })
  const query = useResourceListQuery({
    resourceKey: options.resourceKey,
    agentFilter: options.agentFilter,
    page: 1,
    pageSize: 1,
    q: options.q,
    enabledFilter: options.enabledFilter,
    status: options.status,
    filters: facetFilters,
    fetcher: options.fetcher,
    enabled: options.enabled
  })
  const tags = computed(() => tagFacetEntries(query.data.value?.facets))
  return Object.assign(query, { tags })
}

/**
 * Multi-select options for a tag filter: every faceted tag (sorted by name)
 * plus the selected tags the facet no longer lists, so they stay removable.
 */
export function tagFilterOptions(entries, selected = []) {
  const tags = new Set((entries || []).map((entry) => entry.tag))
  for (const tag of selected || []) tags.add(String(tag))
  return [...tags].sort().map((tag) => ({ value: tag, label: tag }))
}
