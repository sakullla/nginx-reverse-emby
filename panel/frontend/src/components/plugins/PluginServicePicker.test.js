import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, provide, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'

const api = vi.hoisted(() => ({ fetchServicesPage: vi.fn() }))
vi.mock('../../api', () => api)

import PluginServicePicker from './PluginServicePicker.vue'
import PluginDeclarativeUI from './PluginDeclarativeUI.vue'
import {
  PLUGIN_SERVICE_OPTIONS_LIMIT,
  PLUGIN_SERVICE_PICKER_KEY,
  bindServiceOptionsToDocument,
  documentServiceKind,
  fetchVisibleServices,
  mergeServiceRows
} from './pluginServiceSelection.js'
import { resetPickerStack } from '../pickers/pickerStack.js'

// 1000 services, name-sorted; the server caps page_size at 100.
const TOTAL = 1000
function service(index) {
  return {
    id: index + 1,
    name: `svc-${String(index + 1).padStart(4, '0')}`,
    kind: index % 4 === 0 ? 'port' : 'web',
    entry_agent_id: 'edge-a',
    entry: { frontend_url: `https://s${index + 1}.example.com` }
  }
}
function servePage(params = {}) {
  const size = Math.min(Number(params.pageSize) || 20, 100)
  let rows = Array.from({ length: TOTAL }, (_, index) => service(index))
  if (params.kind) rows = rows.filter((row) => row.kind === params.kind)
  if (params.q) rows = rows.filter((row) => row.name.includes(params.q))
  const page = Number(params.page) || 1
  return { items: rows.slice((page - 1) * size, page * size), total: rows.length, page, page_size: size }
}

let wrapper
const listCalls = () => api.fetchServicesPage.mock.calls.map(([params]) => params)
const optionByKey = (key) => document.body.querySelector(`[role="option"][data-key="${key}"]`)

async function settle() {
  await vi.advanceTimersByTimeAsync(0)
  await nextTick()
  await vi.advanceTimersByTimeAsync(0)
  await nextTick()
}

function queryPlugin() {
  return [VueQueryPlugin, { queryClient: new QueryClient({ defaultOptions: { queries: { retry: false } } }) }]
}

beforeEach(() => {
  vi.useFakeTimers()
  resetPickerStack()
  api.fetchServicesPage.mockReset()
  api.fetchServicesPage.mockImplementation(async (params) => servePage(params))
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  vi.useRealTimers()
})

describe('PluginServicePicker', () => {
  it('searches and pages every service server-side within the page_size cap', async () => {
    wrapper = mount(PluginServicePicker, {
      attachTo: document.body,
      props: { modelValue: '', mode: 'service_id', kind: 'web' },
      global: { plugins: [queryPlugin()] }
    })
    await settle()
    expect(listCalls()).toHaveLength(0)

    await wrapper.get('.resource-picker__trigger').trigger('click')
    await settle()
    expect(listCalls()[0]).toMatchObject({ kind: 'web', page: 1, pageSize: 50, sort: 'name' })
    expect(listCalls().every((params) => params.pageSize <= 100)).toBe(true)

    const viewport = document.body.querySelector('[role="listbox"]')
    viewport.scrollTop = 50 * 48 - 320
    viewport.dispatchEvent(new Event('scroll'))
    await settle()
    expect(listCalls().map((params) => params.page)).toEqual([1, 2])

    const input = document.body.querySelector('.resource-picker__search-input')
    input.value = 'svc-0999'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await vi.advanceTimersByTimeAsync(300)
    await settle()
    expect(listCalls().at(-1)).toMatchObject({ q: 'svc-0999', kind: 'web', page: 1 })

    // A service far beyond the first page: numeric id and the service row.
    optionByKey('999').click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([999])
    expect(wrapper.emitted('pick').at(-1)[0]).toMatchObject({ id: 999, name: 'svc-0999' })
  })

  it('shows the label of an already chosen service from the known options', async () => {
    wrapper = mount(PluginServicePicker, {
      attachTo: document.body,
      props: { modelValue: 640, options: [{ value: 640, label: 'svc-0640 · s640.example.com' }] },
      global: { plugins: [queryPlugin()] }
    })
    await settle()
    expect(wrapper.text()).toContain('svc-0640')
    expect(listCalls()).toHaveLength(0)
  })
})

describe('declarative service selects with a picker host', () => {
  it('lets a form pick and submit a service outside the seeded page', async () => {
    vi.useRealTimers()
    const document_ = {
      schema_version: 1,
      components: [{ type: 'select', id: 'service_id', label: '目标服务', binding: '/service_id', options_source: 'service', required: true }],
      actions: [{ type: 'submit', id: 'save', label: '保存' }]
    }
    const seeded = servePage({ pageSize: 100 }).items
    const submitted = []
    const Host = defineComponent({
      setup() {
        const picked = ref([])
        provide(PLUGIN_SERVICE_PICKER_KEY, { remember: (row) => { picked.value = mergeServiceRows(picked.value, [row]) } })
        return () => h(PluginDeclarativeUI, {
          document: bindServiceOptionsToDocument(document_, mergeServiceRows(seeded, picked.value)),
          canConfigure: true,
          onSubmit: (payload) => submitted.push(payload)
        })
      }
    })
    wrapper = mount(Host, { attachTo: document.body, global: { plugins: [queryPlugin()] } })
    await flushPromises()
    expect(wrapper.find('[data-test="declarative-service-picker"]').exists(), wrapper.html()).toBe(true)

    await wrapper.get('.resource-picker__trigger').trigger('click')
    await flushPromises()
    const input = document.body.querySelector('.resource-picker__search-input')
    input.value = 'svc-0750'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await new Promise((resolve) => setTimeout(resolve, 300))
    await flushPromises()
    optionByKey('750').click()
    await flushPromises()

    expect(wrapper.text()).toContain('svc-0750')
    await wrapper.get('[data-test="declarative-submit"]').trigger('click')
    await flushPromises()
    expect(submitted.at(-1)?.config).toMatchObject({ service_id: 750 })
  })
})

describe('plugin service seeding', () => {
  it('reads one page within the 100 cap and filters by the document kind', async () => {
    expect(PLUGIN_SERVICE_OPTIONS_LIMIT).toBe(100)
    await fetchVisibleServices({ kind: 'port' })
    expect(listCalls().at(-1)).toMatchObject({ kind: 'port', page: 1, pageSize: 100, sort: 'name' })
    expect(documentServiceKind({ components: [{ type: 'select', options_source: 'port_service' }] })).toBe('port')
    expect(documentServiceKind({ components: [{ options_source: 'web_service' }, { options_source: 'service' }] })).toBe('')
  })

  it('marks bound service selects for the picker', () => {
    const bound = bindServiceOptionsToDocument({ components: [{ type: 'select', id: 'rule', options_source: 'http_rule' }] }, [service(1)])
    expect(bound.components[0].service_picker).toEqual({ mode: 'http_rule', kind: 'web' })
  })
})
