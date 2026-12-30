import { computed, ref, watch } from 'vue'
import { useListFilterUrl } from '../../composables/useListFilterUrl'
import { useDebouncedRef } from '../../hooks/useDebouncedRef'
import { parseIdQuery } from '../../hooks/useIdSearch'
import { NODE_SCOPE_KEY, nodeScopeQuery } from './nodeScopeField'

// Keep a shareable page and sort order alongside the server filters. A search
// typed on page N should request page 1 only once, after the normal debounce.
export function useInfraListFilters({ route, router, fields, sortFields }) {
  const { values: urlFilters, setValue } = useListFilterUrl({
    route,
    router,
    schema: {
      search: { key: 'search', type: 'string', baseline: '' },
      agentId: { key: 'agentId', type: 'string', baseline: '' },
      page: { key: 'page', type: 'string', baseline: '1', validate: raw => /^[1-9]\d{0,6}$/.test(raw) },
      sort: { key: 'sort', type: 'enum', values: sortFields, baseline: '' },
      ...fields
    }
  })
  const resultsStart = ref(null)
  const page = computed(() => Number(urlFilters.page))
  const pageSize = 20
  const sort = computed({
    get: () => urlFilters.sort,
    set: value => setUrlFilter('sort', value, { immediate: true })
  })
  const searchQuery = computed({
    get: () => urlFilters.search,
    set: value => setValue('search', value)
  })
  const listQ = useDebouncedRef(() => searchQuery.value.trim())
  const idSearch = computed(() => Boolean(parseIdQuery(listQ.value)))
  const typing = computed(() => searchQuery.value.trim() !== listQ.value)

  function setUrlFilter(key, value, options) {
    if (page.value > 1) setValue('page', '1')
    setValue(key, value, options)
  }

  function onFilterUpdate({ key, value }) {
    setUrlFilter(key, key === NODE_SCOPE_KEY ? nodeScopeQuery(value) : value, { immediate: true })
  }

  watch(listQ, () => {
    if (page.value > 1) setValue('page', '1', { immediate: true })
  })

  function changePage(next) {
    if (typing.value || next === page.value) return
    setValue('page', next, { immediate: true })
    const target = resultsStart.value
    if (!target) return
    target.focus({ preventScroll: true })
    if (target.getBoundingClientRect().top < 0) target.scrollIntoView({ block: 'start' })
  }

  function followTotal(total, pending) {
    watch([total, pending], ([count, waiting]) => {
      if (waiting || count == null || typing.value) return
      const last = Math.max(1, Math.ceil(count / pageSize))
      if (page.value > last) changePage(last)
    }, { immediate: true })
  }

  return {
    urlFilters, setUrlFilter, onFilterUpdate, sort, page, pageSize, changePage,
    resultsStart, followTotal, searchQuery, listQ, idSearch, typing
  }
}
