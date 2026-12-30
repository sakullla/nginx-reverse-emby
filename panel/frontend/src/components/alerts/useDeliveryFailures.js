import { onBeforeUnmount, ref } from 'vue'
import { extractDeliveriesPage, fetchAlertDeliveries } from '../../api/alerts'
import { computeTimeRangeBounds } from './alertModel'

// The overview follows the service in a service deep link. Other history
// filters shouldn't change it, and one page cannot describe all failures.
export function useDeliveryFailures(enabled) {
  const count = ref(null)
  const loading = ref(false)
  const error = ref(false)
  let scope = ''
  let request = 0

  function setCount(value) {
    request++
    count.value = value
    error.value = false
    loading.value = false
  }

  async function refresh() {
    const seq = ++request
    error.value = false
    loading.value = true
    try {
      const from = computeTimeRangeBounds('24h').from
      const result = await fetchAlertDeliveries({
        status: 'failed', from, limit: 1,
        ...(scope ? { service_id: scope } : {})
      })
      if (seq !== request) return
      setCount(extractDeliveriesPage(result, 1, 1).total)
    } catch {
      if (seq === request) {
        loading.value = false
        count.value = null
        error.value = true
      }
    }
  }

  function forQuery(query, timeRange, force = false) {
    if (!enabled) return null
    const service = query.service_id || ''
    if (service !== scope) {
      scope = service
      setCount(null)
    }
    const restricts = Boolean(query.channel_id || query.event_type || query.rule_id || query.q)
    const all = !restricts && !query.status && !timeRange
    const failures = !restricts && query.status === 'failed' && timeRange === '24h'
    if (!all && !failures) {
      if (force || (count.value == null && !loading.value && !error.value)) refresh()
      return null
    }
    return page => {
      if (scope !== service) return
      if (failures) {
        setCount(page.total)
        return
      }
      if (page.page === 1 && !page.has_more && page.deliveries.length === page.total) {
        const failed = page.deliveries.filter(item => item.status === 'failed')
        const times = failed.map(item => Date.parse(item.created_at))
        if (times.every(Number.isFinite)) {
          const from = Date.now() - 24 * 60 * 60 * 1000
          setCount(times.filter(time => time >= from).length)
          return
        }
      }
      if (force || (!loading.value && (page.page === 1 || count.value == null))) refresh()
    }
  }

  onBeforeUnmount(() => { request++ })
  return { count, error, loading, setCount, forQuery, refresh }
}
