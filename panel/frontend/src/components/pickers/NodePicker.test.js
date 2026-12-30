import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'

const api = vi.hoisted(() => ({
  fetchAgentOptions: vi.fn(),
  fetchRelayListenerOptions: vi.fn()
}))

vi.mock('../../api', () => api)
vi.mock('../../context/useAuthState', () => ({ useAuthState: () => ({ hasToken: ref(true) }) }))

import NodePicker from './NodePicker.vue'
import { recentStorageKey, resetRecentPicksCache } from './recentPicks.js'
import { resetPickerStack } from './pickerStack.js'

const TOTAL = 120

function node(index) {
  const offline = index % 5 === 1
  return {
    id: `n-${index}`,
    name: `Node ${index}`,
    status: offline ? 'offline' : 'online',
    online: !offline,
    mode: 'pull',
    tags: index % 2 ? ['hk', 'edge', 'cn2'] : ['jp'],
    host: `10.0.${Math.floor(index / 250)}.${index % 250}`,
    last_seen: ''
  }
}

function page(params, total = TOTAL) {
  const pageNumber = params.page || 1
  const size = params.pageSize || 50
  const start = (pageNumber - 1) * size
  const count = Math.max(0, Math.min(size, total - start))
  return { items: Array.from({ length: count }, (_, i) => node(start + i)), total, page: pageNumber, page_size: size }
}

let wrapper

function mountPicker(props = {}) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 30_000 } } })
  wrapper = mount(NodePicker, {
    attachTo: document.body,
    props: {
      'onUpdate:modelValue': (value) => wrapper.setProps({ modelValue: value }),
      ...props
    },
    global: { plugins: [[VueQueryPlugin, { queryClient }]] }
  })
  return wrapper
}

const options = () => Array.from(document.body.querySelectorAll('[role="option"]'))
const optionByKey = (key) => document.body.querySelector(`[role="option"][data-key="${key}"]:not([data-pinned])`)
const listCalls = () => api.fetchAgentOptions.mock.calls.map(([params]) => params).filter((params) => !params.ids && !params.idsOnly)

async function settle() {
  await vi.advanceTimersByTimeAsync(0)
  await nextTick()
  await vi.advanceTimersByTimeAsync(0)
  await nextTick()
}

async function openPicker() {
  await wrapper.get('.resource-picker__trigger').trigger('click')
  await settle()
}

async function typeSearch(value) {
  const input = document.body.querySelector('.resource-picker__search-input')
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
}

beforeEach(() => {
  vi.useFakeTimers()
  localStorage.clear()
  resetRecentPicksCache()
  resetPickerStack()
  api.fetchAgentOptions.mockReset()
  api.fetchAgentOptions.mockImplementation(async (params) => {
    if (params.idsOnly) return { ids: ['n-0', 'n-2', 'n-3'], total: 3, truncated: false }
    if (params.ids) return { items: params.ids.map((id) => node(Number(String(id).slice(2)))), total: params.ids.length, page: 1, page_size: params.ids.length }
    return page(params, params.q ? 3 : TOTAL)
  })
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  vi.useRealTimers()
})

describe('NodePicker', () => {
  it('does not query until opened, then lists name, status, host and tags', async () => {
    mountPicker({ modelValue: '' })
    await settle()
    expect(listCalls()).toHaveLength(0)

    await openPicker()
    expect(listCalls()).toHaveLength(1)
    expect(listCalls()[0]).toMatchObject({ page: 1, pageSize: 50 })
    const row = optionByKey('n-3')
    expect(row.textContent).toContain('Node 3')
    expect(row.textContent).toContain('10.0.0.3')
    expect(row.textContent).toContain('hk')
    expect(row.textContent).toContain('+1')
    expect(row.querySelector('.status-mark').getAttribute('data-shape')).toBe('dot')
    expect(optionByKey('n-1').querySelector('.status-mark').getAttribute('data-shape')).toBe('square')
    expect(document.body.querySelector('.resource-picker__footer').textContent).toContain('已加载 50 / 共 120 项')
  })

  it('debounces the server-side search by 250ms', async () => {
    mountPicker({ modelValue: '' })
    await openPicker()
    await typeSearch('n')
    await vi.advanceTimersByTimeAsync(100)
    await typeSearch('no')
    await vi.advanceTimersByTimeAsync(100)
    await typeSearch('nod')
    await vi.advanceTimersByTimeAsync(200)
    expect(listCalls().filter((params) => params.q)).toHaveLength(0)
    await vi.advanceTimersByTimeAsync(60)
    await settle()
    const searched = listCalls().filter((params) => params.q)
    expect(searched).toHaveLength(1)
    expect(searched[0]).toMatchObject({ q: 'nod', page: 1 })
    expect(options()).toHaveLength(3)
  })

  it('loads the next page when the list scrolls near its end', async () => {
    mountPicker({ modelValue: '' })
    await openPicker()
    const viewport = document.body.querySelector('[role="listbox"]')
    viewport.scrollTop = 50 * 48 - 320
    viewport.dispatchEvent(new Event('scroll'))
    await settle()
    expect(listCalls().map((params) => params.page)).toEqual([1, 2])
    expect(document.body.querySelector('.resource-picker__footer').textContent).toContain('已加载 100 / 共 120 项')
  })

  it('disables offline nodes with a reason when requireOnline is set', async () => {
    mountPicker({ modelValue: '', requireOnline: true })
    await openPicker()
    const offline = optionByKey('n-1')
    expect(offline.getAttribute('aria-disabled')).toBe('true')
    expect(offline.textContent).toContain('节点离线')
    offline.click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()

    optionByKey('n-2').click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['n-2'])
    expect(JSON.parse(localStorage.getItem(recentStorageKey('node')))).toEqual(['n-2'])
  })

  it('sends the status chip as a server filter', async () => {
    mountPicker({ modelValue: '' })
    await openPicker()
    document.body.querySelector('[data-filter="status:offline"]').click()
    await settle()
    expect(listCalls().at(-1)).toMatchObject({ status: 'offline', page: 1 })
  })

  it('selects all matching through ids_only with the active filters', async () => {
    api.fetchAgentOptions.mockImplementation(async (params) => {
      if (params.idsOnly) return { ids: ['n-0', 'n-2', 'n-3'], total: 3, truncated: false }
      if (params.ids) return { items: params.ids.map((id) => node(Number(String(id).slice(2)))), total: params.ids.length, page: 1, page_size: params.ids.length }
      return page(params)
    })
    mountPicker({ modelValue: [], multiple: true })
    await openPicker()
    const button = document.body.querySelector('[data-action="select-all-matching"]')
    expect(button.textContent).toContain('(120)')
    button.click()
    await settle()
    const idsOnlyCall = api.fetchAgentOptions.mock.calls.map(([params]) => params).find((params) => params.idsOnly)
    expect(idsOnlyCall).toEqual({ idsOnly: true })
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([['n-0', 'n-2', 'n-3']])
    await settle()
    expect(wrapper.findAll('.resource-picker__chip').map((chip) => chip.text())).toEqual(['Node 0', 'Node 2', 'Node 3'])
  })

  it('with requireOnline selects every non-offline match, failed and pending included, and counts them', async () => {
    const status = (index) => (index % 5 === 1 ? 'offline' : index % 5 === 2 ? 'failed' : index % 5 === 3 ? 'pending' : 'online')
    api.fetchAgentOptions.mockImplementation(async (params) => {
      const all = Array.from({ length: TOTAL }, (_, index) => ({ ...node(index), status: status(index), online: status(index) !== 'offline' }))
      const matched = params.status ? all.filter((item) => item.status === params.status) : all
      if (params.idsOnly) return { ids: matched.map((item) => item.id), total: matched.length, truncated: false }
      const size = params.pageSize || 50
      const start = ((params.page || 1) - 1) * size
      return { items: matched.slice(start, start + size), total: matched.length, page: params.page || 1, page_size: size }
    })
    mountPicker({ modelValue: [], multiple: true, requireOnline: true })
    await openPicker()
    await settle()
    // 120 matches, 24 of them offline.
    const button = document.body.querySelector('[data-action="select-all-matching"]')
    expect(button.textContent).toContain('(96)')
    // Failed and pending nodes are online and stay pickable.
    expect(optionByKey('n-2').getAttribute('aria-disabled')).toBeNull()
    expect(optionByKey('n-3').getAttribute('aria-disabled')).toBeNull()
    expect(optionByKey('n-1').getAttribute('aria-disabled')).toBe('true')
    button.click()
    await settle()
    const idsOnlyCalls = api.fetchAgentOptions.mock.calls.map(([params]) => params).filter((params) => params.idsOnly)
    expect(idsOnlyCalls).toEqual(expect.arrayContaining([{ idsOnly: true }, { idsOnly: true, status: 'offline' }]))
    const picked = wrapper.emitted('update:modelValue').at(-1)[0]
    expect(picked).toHaveLength(96)
    expect(picked).toContain('n-2')
    expect(picked).toContain('n-3')
    expect(picked).not.toContain('n-1')

    // The offline chip has nothing to select.
    document.body.querySelector('[data-filter="status:offline"]').click()
    await settle()
    expect(document.body.querySelector('[data-action="select-all-matching"]')).toBeNull()
  })

  it('pins only recent nodes inside the fixed tag scope', async () => {
    localStorage.setItem(recentStorageKey('node'), JSON.stringify(['n-4', 'n-5']))
    mountPicker({ modelValue: '', tag: 'jp' })
    await openPicker()
    await settle()
    expect(listCalls()[0]).toMatchObject({ tag: 'jp' })
    // n-4 carries jp, n-5 only hk/edge/cn2.
    const pinned = Array.from(document.body.querySelectorAll('[data-pinned="true"]')).map((row) => row.getAttribute('data-key'))
    expect(pinned).toEqual(['n-4'])
  })

  it('shows an error with retry and recovers', async () => {
    api.fetchAgentOptions.mockRejectedValueOnce(new Error('agents unavailable'))
    mountPicker({ modelValue: '' })
    await openPicker()
    const alert = document.body.querySelector('[role="alert"]')
    expect(alert.textContent).toContain('agents unavailable')
    alert.querySelector('[data-action="retry"]').click()
    await settle()
    expect(document.body.querySelector('[role="alert"]')).toBeNull()
    expect(options().length).toBeGreaterThan(0)
  })

  it('resolves the selected node label through the ids lookup without opening', async () => {
    mountPicker({ modelValue: 'n-7' })
    await settle()
    expect(api.fetchAgentOptions.mock.calls.map(([params]) => params).find((params) => params.ids)).toMatchObject({ ids: ['n-7'] })
    expect(wrapper.get('.resource-picker__trigger').text()).toContain('Node 7')
    expect(listCalls()).toHaveLength(0)
  })

  it('keeps the DOM bounded with 5000 nodes loaded', async () => {
    api.fetchAgentOptions.mockImplementation(async (params) => page({ ...params, pageSize: 5000 }, 5000))
    mountPicker({ modelValue: [], multiple: true })
    await openPicker()
    expect(document.body.querySelector('.resource-picker__footer').textContent).toContain('已加载 5000 / 共 5000 项')
    expect(options().length).toBeLessThanOrEqual(20)
    const viewport = document.body.querySelector('[role="listbox"]')
    viewport.scrollTop = 4990 * 48
    viewport.dispatchEvent(new Event('scroll'))
    await nextTick()
    expect(options().length).toBeLessThanOrEqual(20)
    expect(optionByKey('n-4999')).not.toBeNull()
  })

  it('filters status and search locally with zero extra requests when the full fleet fits in page 1, and reuses cache on pick', async () => {
    const smallFleet = Array.from({ length: 10 }, (_, index) => node(index))
    api.fetchAgentOptions.mockImplementation(async (params) => {
      if (params.ids) return { items: smallFleet.filter((item) => params.ids.includes(item.id)), total: params.ids.length, page: 1, page_size: params.ids.length }
      return { items: smallFleet, total: smallFleet.length, page: 1, page_size: params.pageSize || 50 }
    })

    mountPicker({ modelValue: '' })
    await openPicker()
    expect(api.fetchAgentOptions).toHaveBeenCalledTimes(1)
    expect(options()).toHaveLength(10)

    // Switching status chip filters instantly without another network request.
    document.body.querySelector('[data-filter="status:offline"]').click()
    await nextTick()
    expect(api.fetchAgentOptions).toHaveBeenCalledTimes(1)
    expect(options().map((el) => el.getAttribute('data-key'))).toEqual(['n-1', 'n-6'])

    // Back to all, then search filters immediately (no 250ms debounce, no extra fetch).
    document.body.querySelector('[data-filter="status:all"]').click()
    await nextTick()
    await typeSearch('Node 7')
    expect(api.fetchAgentOptions).toHaveBeenCalledTimes(1)
    expect(options().map((el) => el.getAttribute('data-key'))).toEqual(['n-7'])

    // Picking a loaded node reuses the fresh cache with zero ?ids= round-trip.
    optionByKey('n-7').click()
    await settle()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['n-7'])
    expect(wrapper.get('.resource-picker__trigger').text()).toContain('Node 7')
    expect(api.fetchAgentOptions).toHaveBeenCalledTimes(1)
  })

  it('prefetches page 1 on pointerenter intent without querying on mount', async () => {
    mountPicker({ modelValue: '' })
    await settle()
    expect(listCalls()).toHaveLength(0)

    await wrapper.get('.resource-picker__control').trigger('pointerenter')
    await settle()
    expect(listCalls()).toHaveLength(1)
    expect(listCalls()[0]).toMatchObject({ page: 1, pageSize: 50 })

    // Opening right after intent reuses the prefetched page without a second request.
    await openPicker()
    expect(listCalls()).toHaveLength(1)
    expect(options().length).toBeGreaterThan(0)
  })
})
