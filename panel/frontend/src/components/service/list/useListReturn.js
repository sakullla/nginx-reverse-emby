import { nextTick, onMounted, onBeforeUnmount, watch } from 'vue'
import { messageStore } from '../../../stores/messages.js'
import { viewQueryFromRoute } from './savedViews.js'

// The route owns filters and pagination. Only retain a position in memory
// while visiting this service's details, logs or related resources.
const origins = new WeakMap()

function serviceId(route) {
  const id = route.name === 'service-detail' ? route.params?.id : route.query?.service_id
  return typeof id === 'string' && /^[1-9]\d*$/.test(id) ? id : ''
}

function listQuery(query) {
  const result = viewQueryFromRoute(query)
  if (typeof query.page === 'string' && /^[1-9]\d*$/.test(query.page)) result.page = query.page
  return result
}

function clearOrigin(router) {
  origins.get(router)?.stop()
  origins.delete(router)
}

export function returningToServiceList(router, route) {
  const origin = origins.get(router)
  return Boolean(origin && JSON.stringify(origin.query) === JSON.stringify(listQuery(route.query)))
}

export function rememberServiceList(router, from, to, position) {
  clearOrigin(router)
  const id = serviceId(to)
  if (!id || from.path !== '/services' || position.index < 0) return
  const origin = { ...position, id, query: listQuery(from.query) }
  origin.stop = router.afterEach((next, previous, failure) => {
    if (failure || next.path === '/services' || serviceId(next) === id) return
    clearOrigin(router)
  })
  origins.set(router, origin)
}

export function serviceListLocation(router, route) {
  const origin = origins.get(router)
  return origin && origin.id === serviceId(route) ? { name: 'services', query: origin.query } : null
}

export function useListReturn({ router, route, items, pageRef, viewMode, itemElement, ready, t }) {
  const saved = origins.get(router)
  let pending = returningToServiceList(router, route)
  clearOrigin(router)
  if (pending) viewMode.value = saved.mode

  const stop = router.afterEach?.((to, from, failure) => {
    if (failure || from.path !== '/services' || to.path === from.path) return
    const index = items.value.findIndex(item => String(item.id) === serviceId(to))
    const row = itemElement(index)
    const focused = document.activeElement
    const title = Boolean(focused?.matches('.svc-row__name, .svc-card__name'))
    const anchor = title && row?.contains(focused) ? focused : row
    rememberServiceList(router, from, to, { mode: viewMode.value, index, top: anchor?.getBoundingClientRect().top, title })
  })

  const cancel = () => { pending = false }
  let frame
  let scheduled = false
  async function restore() {
    if (!pending || scheduled || !ready.value) return
    scheduled = true
    await nextTick()
    frame = requestAnimationFrame(() => {
      scheduled = false
      if (!pending || !ready.value || !pageRef.value) return
      cancel()
      const index = items.value.findIndex(item => String(item.id) === saved.id)
      const row = itemElement(index < 0 ? Math.min(saved.index, items.value.length - 1) : index)
      const area = pageRef.value.closest('main')
      if (index < 0) messageStore.info(t('serviceCenter.list.returnMissing'))
      const target = row?.querySelector(saved.title ? '.svc-row__name, .svc-card__name' : '.svc-row__inspect, .svc-card__inspect')
        || pageRef.value.querySelector('[data-testid="filter-toolbar-search"], [data-testid="services-empty"] button')
        || area
      if (row && area && Number.isFinite(saved.top)) {
        const anchor = saved.title && row.contains(target) ? target : row
      area.scrollTop += anchor.getBoundingClientRect().top - saved.top
      }
      target?.focus({ preventScroll: true })
      target?.scrollIntoView?.({ block: 'nearest' })
    })
  }
  watch(ready, restore, { flush: 'post' })
  const events = ['keydown', 'wheel', 'touchstart', 'pointerdown']
  onMounted(() => {
    if (!pending) return
    for (const event of events) window.addEventListener(event, cancel, { passive: true, once: true })
    restore()
  })
  onBeforeUnmount(() => {
    cancel()
    stop?.()
    if (frame) cancelAnimationFrame(frame)
    for (const event of events) window.removeEventListener(event, cancel)
  })
}
