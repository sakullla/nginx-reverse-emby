import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'

const api = vi.hoisted(() => ({
  fetchCertificatesPage: vi.fn()
}))

vi.mock('../../api', () => api)
vi.mock('../../context/useAuthState', () => ({ useAuthState: () => ({ hasToken: ref(true) }) }))

import CertificatePicker from './CertificatePicker.vue'
import { resetPickerStack } from './pickerStack.js'

const TOTAL = 130

function certificate(id) {
  return { id, domain: `cert-${String(id).padStart(3, '0')}.example.com`, usage: 'https', agent_id: `edge-${id % 3}`, agent_name: `Edge ${id % 3}`, tags: [] }
}

let wrapper

function mountPicker(props = {}) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 30_000 } } })
  wrapper = mount(CertificatePicker, {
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
const listCalls = () => api.fetchCertificatesPage.mock.calls.map(([params]) => params).filter((params) => !String(params.q || '').startsWith('#id='))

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
  resetPickerStack()
  api.fetchCertificatesPage.mockReset()
  api.fetchCertificatesPage.mockImplementation(async (params) => {
    const exact = /^#id=(\d+)$/.exec(String(params.q || ''))
    let items = Array.from({ length: TOTAL }, (_, index) => certificate(index + 1))
    if (exact) items = items.filter((item) => item.id === Number(exact[1]))
    else if (params.q) items = items.filter((item) => item.domain.includes(params.q))
    if (params.agentId) items = items.filter((item) => item.agent_id === params.agentId)
    const page = params.page || 1
    const pageSize = params.pageSize || 20
    return { items: items.slice((page - 1) * pageSize, page * pageSize), total: items.length, page, page_size: pageSize }
  })
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  vi.useRealTimers()
})

describe('CertificatePicker', () => {
  it('loads nothing until opened, then pages /certificates by domain', async () => {
    mountPicker()
    await settle()
    expect(api.fetchCertificatesPage).not.toHaveBeenCalled()

    await openPicker()
    expect(listCalls()[0]).toEqual({ page: 1, pageSize: 50, sort: 'domain' })
    const row = optionByKey('3')
    expect(row.textContent).toContain('#3')
    expect(row.textContent).toContain('cert-003.example.com')
    expect(row.textContent).toContain('Edge 0')
  })

  it('searches on the server and scopes to the node', async () => {
    mountPicker({ agentId: 'edge-1' })
    await openPicker()
    expect(listCalls()[0]).toMatchObject({ agentId: 'edge-1' })
    const input = document.body.querySelector('.resource-picker__search-input')
    input.value = 'cert-10'
    input.dispatchEvent(new Event('input'))
    await vi.advanceTimersByTimeAsync(300)
    await settle()
    expect(listCalls().at(-1)).toMatchObject({ q: 'cert-10', agentId: 'edge-1', page: 1 })
  })

  it('emits the picked id as a string', async () => {
    mountPicker({ modelValue: '' })
    await openPicker()
    optionByKey('7').click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['7'])
  })

  it('resolves the selected certificate by exact id for its label', async () => {
    mountPicker({ modelValue: '120' })
    await settle()
    expect(api.fetchCertificatesPage).toHaveBeenCalledWith({ q: '#id=120', page: 1, pageSize: 1 })
    expect(wrapper.get('.resource-picker__trigger').text()).toContain('cert-120.example.com')
    expect(listCalls()).toHaveLength(0)
  })

  it('retains multiple certificate ids across pages and only looks up visible chips', async () => {
    mountPicker({ multiple: true, modelValue: [120, 121, 122, 123, 124] })
    await settle()
    expect(api.fetchCertificatesPage).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).toContain('cert-120.example.com')
    expect(wrapper.text()).toContain('+2')
    await openPicker()
    optionByKey('8').click()
    await settle()
    expect(wrapper.props('modelValue')).toEqual(['120', '121', '122', '123', '124', '8'])
    optionByKey('8').click()
    await settle()
    expect(wrapper.props('modelValue')).toEqual(['120', '121', '122', '123', '124'])
    await wrapper.get('[data-remove-key="120"]').trigger('click')
    await settle()
    expect(wrapper.text()).toContain('cert-123.example.com')
    await wrapper.get('.resource-picker__clear').trigger('click')
    expect(wrapper.props('modelValue')).toEqual([])
  })
})
