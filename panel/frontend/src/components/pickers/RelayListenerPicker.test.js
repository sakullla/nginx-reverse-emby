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
import { recentStorageKey, resetRecentPicksCache } from './recentPicks.js'
import { resetPickerStack } from './pickerStack.js'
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
    tags: id % 2 ? ['hk'] : ['jp']
  }
}

function agent(index) {
  return { id: `edge-${index}`, name: `Edge ${index}`, status: 'online', online: true, mode: 'pull', tags: [], host: `10.0.0.${index}`, last_seen: '' }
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
  resetPickerStack()
  api.fetchAgentOptions.mockReset()
  api.fetchAgentOptions.mockImplementation(async (params) => {
    if (params.ids) return { items: params.ids.map((id) => agent(Number(String(id).split('-')[1]))), total: params.ids.length, page: 1, page_size: params.ids.length }
    const items = [0, 1, 2].map(agent)
    return { items, total: items.length, page: 1, page_size: 50 }
  })
  api.fetchRelayListenerOptions.mockReset()
  api.fetchRelayListenerOptions.mockImplementation(async (params) => {
    if (params.idsOnly) return { ids: [1, 2, 3, 5], total: 4, truncated: false }
    if (params.ids) return { items: params.ids.map((id) => listener(Number(id))), total: params.ids.length, page: 1, page_size: params.ids.length }
    const items = Array.from({ length: 8 }, (_, index) => listener(index + 1))
      .filter((item) => !params.agentId || item.agent_id === params.agentId)
      .filter((item) => !params.tag || params.tag.split(',').some((tag) => item.tags.includes(tag)))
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

  it('filters by node through the nested node picker without closing the listener panel', async () => {
    mountPicker()
    await openPicker()
    const outerPanel = document.body.querySelector('.resource-picker__panel')
    const nodeTrigger = outerPanel.querySelector('.node-picker .resource-picker__trigger')
    expect(nodeTrigger.textContent).toContain('全部节点')
    nodeTrigger.click()
    await settle()
    const panels = document.body.querySelectorAll('.resource-picker__panel')
    expect(panels).toHaveLength(2)
    const inner = panels[1]
    // Pointer and focus inside the nested panel keep the listener panel open.
    inner.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await nextTick()
    expect(document.body.querySelectorAll('.resource-picker__panel')).toHaveLength(2)
    // The nested panel stacks above its parent.
    expect(inner.style.zIndex).toBe('calc(var(--z-popover) + 3)')
    inner.querySelector('[role="option"][data-key="edge-1"]').click()
    await settle()
    expect(document.body.querySelectorAll('.resource-picker__panel')).toHaveLength(1)
    expect(listCalls().at(-1)).toMatchObject({ agentId: 'edge-1' })
    expect(optionByKey('1')).not.toBeNull()
    expect(optionByKey('2')).toBeNull()

    // Esc on the closed nested trigger closes the listener panel.
    const trigger = document.body.querySelector('.node-picker .resource-picker__trigger')
    trigger.focus()
    // Vue drops events stamped no later than its listener was attached;
    // let the fake clock move past the listener panel's re-render.
    await vi.advanceTimersByTimeAsync(5)
    trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(document.body.querySelectorAll('.resource-picker__panel')).toHaveLength(0)
  })

  it('hides the node filter when the node is fixed', async () => {
    mountPicker({ agentId: 'edge-1' })
    await openPicker()
    expect(document.body.querySelector('.relay-listener-picker__node-filter')).toBeNull()
  })

  it('offers tag chips and sends the tag filter to options and select all', async () => {
    mountPicker({ multiple: true, modelValue: [], tags: ['hk', 'jp'] })
    await openPicker()
    document.body.querySelector('[data-filter="tag:jp"]').click()
    await settle()
    expect(listCalls().at(-1)).toMatchObject({ tag: 'jp' })
    expect(optionByKey('2')).not.toBeNull()
    expect(optionByKey('1')).toBeNull()
    document.body.querySelector('[data-action="select-all-matching"]').click()
    await settle()
    const idsOnly = api.fetchRelayListenerOptions.mock.calls.map(([params]) => params).find((params) => params.idsOnly)
    expect(idsOnly).toMatchObject({ tag: 'jp' })
  })

  it('pins only recent listeners on the scoped node', async () => {
    localStorage.setItem(recentStorageKey('relay_listener'), JSON.stringify([2, 1]))
    mountPicker({ agentId: 'edge-1' })
    await openPicker()
    await settle()
    // Listener 1 lives on edge-1, listener 2 on edge-2.
    const pinned = Array.from(document.body.querySelectorAll('[data-pinned="true"]')).map((row) => row.getAttribute('data-key'))
    expect(pinned).toEqual(['1'])
    expect(document.body.querySelector('[data-pinned="true"][data-key="2"]')).toBeNull()
  })
})
