import { computed, reactive, ref } from 'vue'
import { localLogTime, serviceTimeContext } from '../service/detail/serviceContext.js'
import { resolveTimeWindow } from './logHelpers.js'

export function logNeighborhood(timestamp) {
  if (!timestamp) return null
  const instant = Date.parse(timestamp)
  const margin = 5 * 60 * 1000
  if (!Number.isFinite(instant) || Math.abs(instant) > 8.64e15 - margin) return null
  return { since: new Date(instant - margin).toISOString(), until: new Date(instant + margin).toISOString() }
}

// Views live for the lifetime of the Logs page only. Don't put user-entered
// addresses, search terms or a copy of the rows into history or storage.
export function useLogView(props, defaults) {
  const saved = props.savedView
  const window = serviceTimeContext(saved?.window || props.initialTime)
  const since = localLogTime(window.since)
  const until = localLogTime(window.until)
  const filter = reactive({
    ...defaults,
    q: '',
    timeRange: since ? 'custom' : '',
    since,
    until,
    ...saved?.filter
  })
  const page = ref(saved?.page || 1)
  const pageSize = ref(saved?.pageSize || 50)
  const originalTime = computed(() => Boolean(since && filter.timeRange === 'custom' && filter.since === since && filter.until === until))

  // Keep original instants intact, even during the repeated hour of a DST
  // change or when the source provided subsecond timestamps.
  function timeWindow() {
    if (originalTime.value) return { since: window.since, until: window.until }
    return resolveTimeWindow(filter)
  }

  const fixedWindow = computed(() => filter.timeRange === 'custom' ? timeWindow() : {})

  function captureView() {
    return {
      filter: { ...filter },
      page: page.value,
      pageSize: pageSize.value,
      window: fixedWindow.value
    }
  }

  return { filter, page, pageSize, timeWindow, originalTime, captureView, fixedWindow }
}
