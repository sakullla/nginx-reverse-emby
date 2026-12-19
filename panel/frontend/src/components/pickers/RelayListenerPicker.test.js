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

import RelayListenerPicker from './RelayListenerPicker.vue'
import { resetRecentPicksCache } from './recentPicks.js'
import { setLocale } from '../../i18n'

function listener(id) {
  return {
    id,
    name: `relay-${id}`,
    agent_id: `edge-${id % 3}`,
    agent_name: `Edge ${id % 3}`,
    host: `relay-${id}.example.com`,
    port: 7000 + id,
    enabled: id !== 4,
    status: '',
    tags: []
  }
}

let wrapper

function mountPicker(props = {}) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 30_000 } } })
  wrapper = mount(RelayListenerPicker, {
    attachTo: document.body,
    props: {
      'onUpdate:modelValue': (value) => wrapper.setProps({ modelValue: value }),
      ...props
    },
    global: { plugins: [[VueQueryPlugin, { queryClient }]] }
  })
  return wrapper
}

const optionByKey = (key) => document.body.querySelector(`[role="option"][data-key="${key}"]:not([data-pinned])`)
const listCalls = () => api.fetchRelayListenerOptions.mock.calls.map(([params]) => params).filter((params) => !params.ids && !params.idsOnly)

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

beforeEach(() => {
  vi.useFakeTimers()
  localStorage.clear()
  resetRecentPicksCache()
  api.fetchRelayListenerOptions.mockReset()
  api.fetchRelayListenerOptions.mockImplementation(async (params) => {
    if (params.idsOnly) return { ids: [1, 2, 3, 5], total: 4, truncated: false }
    if (params.ids) return { items: params.ids.map((id) => listener(Number(id))), total: params.ids.length, page: 1, page_size: params.ids.length }
    const items = Array.from({ length: 8 }, (_, index) => listener(index + 1))
    return { items, total: items.length, page: 1, page_size: 50 }
  })
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  setLocale('zh-CN', { persist: false })
  vi.useRealTimers()
})

describe('RelayListenerPicker', () => {
  it('shows #id, name, host:port, node name and status per row', async () => {
    mountPicker()
    await openPicker()
    expect(listCalls()[0]).toMatchObject({ page: 1, pageSize: 50 })
    const row = optionByKey('3')
    expect(row.textContent).toContain('#3')
    expect(row.textContent).toContain('relay-3')
    expect(row.textContent).toContain('relay-3.example.com:7003')
    expect(row.textContent).toContain('Edge 0')
    expect(row.textContent).toContain('已启用')
    expect(optionByKey('4').textContent).toContain('已停用')
  })

  it('disables listeners used by other hops with the hop number as reason', async () => {
    mountPicker({ modelValue: 6, excludeIds: [5, null, 7, 6] })
    await openPicker()
    const hop1 = optionByKey('5')
    expect(hop1.getAttribute('aria-disabled')).toBe('true')
    expect(hop1.textContent).toContain('已在第 1 跳使用')
    expect(optionByKey('7').textContent).toContain('已在第 3 跳使用')
    // The current value of this hop stays pickable.
    expect(optionByKey('6').getAttribute('aria-disabled')).toBeNull()
    expect(optionByKey('2').getAttribute('aria-disabled')).toBeNull()

    hop1.click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    optionByKey('2').click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([2])
  })

  it('accepts { id, hop } entries and translates the reason', async () => {
    setLocale('en-US', { persist: false })
    mountPicker({ excludeIds: [{ id: 3, hop: 2 }] })
    await openPicker()
    expect(optionByKey('3').textContent).toContain('Already used in hop 2')
  })

  it('does not ask the server to hide used listeners, but filters them from select-all', async () => {
    mountPicker({ multiple: true, modelValue: [], excludeIds: [5] })
    await openPicker()
    expect(listCalls()[0].excludeIds).toBeUndefined()
    document.body.querySelector('[data-action="select-all-matching"]').click()
    await settle()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([[1, 2, 3]])
  })

  it('passes the node and enabled filters to the options endpoint', async () => {
    mountPicker({ agentId: 'edge-1' })
    await openPicker()
    expect(listCalls()[0]).toMatchObject({ agentId: 'edge-1' })
    document.body.querySelector('[data-filter="enabled:enabled"]').click()
    await settle()
    expect(listCalls().at(-1)).toMatchObject({ agentId: 'edge-1', enabled: true })
  })

  it('shows an error with retry', async () => {
    api.fetchRelayListenerOptions.mockRejectedValueOnce(new Error('listeners unavailable'))
    mountPicker()
    await openPicker()
    const alert = document.body.querySelector('[role="alert"]')
    expect(alert.textContent).toContain('listeners unavailable')
    alert.querySelector('[data-action="retry"]').click()
    await settle()
    expect(optionByKey('1')).not.toBeNull()
  })
})
