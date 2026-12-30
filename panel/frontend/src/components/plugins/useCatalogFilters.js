import { computed, ref, watch } from 'vue'
import { useListFilterUrl } from '../../composables/useListFilterUrl'

export const CATALOG_PAGE_SIZE = 20

export function useCatalogFilters({ route, router, schema }) {
  const { values, setValue } = useListFilterUrl({
    route,
    router,
    schema: {
      ...schema,
      page: { key: 'page', type: 'string', validate: value => /^[1-9]\d{0,6}$/.test(value), baseline: '1' }
    }
  })
  const page = computed(() => Number(values.page))
  const catalogRef = ref(null)

  // Reset pagination only for a local edit. Browser Back supplies the
  // complete previous query, including the page the user was looking at.
  function setUrlFilter(key, value, options) {
    values.page = '1'
    setValue(key, value, options)
  }

  function changePage(next) {
    setValue('page', next, { immediate: true })
    catalogRef.value?.scrollIntoView?.({ block: 'start' })
  }

  function paginate(rows, pending) {
    const last = computed(() => Math.max(1, Math.ceil(rows.value.length / CATALOG_PAGE_SIZE)))
    watch([last, page, pending], ([max, current, busy]) => {
      if (!busy && current > max) setValue('page', max, { immediate: true })
    })
    return computed(() => {
      const start = (Math.min(last.value, page.value) - 1) * CATALOG_PAGE_SIZE
      return rows.value.slice(start, start + CATALOG_PAGE_SIZE)
    })
  }

  return { urlFilters: values, setUrlFilter, page, catalogRef, changePage, paginate }
}
