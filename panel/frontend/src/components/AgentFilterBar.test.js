import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import AgentFilterBar from './AgentFilterBar.vue'
import AgentPicker from './AgentPicker.vue'
import QuickAgentSelect from './QuickAgentSelect.vue'
import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'

vi.mock('../context/AgentContext.js', () => ({
  useAgent: () => ({ recordAgentUsage: vi.fn() })
}))

const baseProps = {
  view: 'monitor',
  searchQuery: '',
  statusFilter: '',
  modeFilter: '',
  tagFilter: '',
  sortField: 'last_seen_at',
  sortOrder: 'desc',
  availableTags: ['edge', 'hk']
}

let wrapper

function mountBar(props = {}) {
  wrapper = mount(AgentFilterBar, {
    props: { ...baseProps, ...props },
    attachTo: document.body
  })
  return wrapper
}

async function openPanel(w) {
  await w.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
  await nextTick()
  return document.body.querySelector('[data-testid="filter-toolbar-panel"]')
}

function fieldButton(panel, key, value) {
  return panel.querySelector(`[data-field-key="${key}"] button[data-value="${value}"]`)
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
})

describe('AgentFilterBar', () => {
  it('renders the shared filter toolbar search first and emits search updates', async () => {
    const w = mountBar({ availableTags: [] })

    expect(w.find('[data-testid="filter-toolbar"]').exists()).toBe(true)
    const search = w.get('[data-testid="filter-toolbar-search"]')
    expect(search.attributes('placeholder')).toContain('搜索节点')

    await search.setValue('edge')
    expect(w.emitted('update:searchQuery')?.at(-1)).toEqual(['edge'])
  })

  it('sets status, mode and tag through the filter panel with unchanged emits', async () => {
    const w = mountBar()
    const panel = await openPanel(w)
    expect(panel).not.toBeNull()

    fieldButton(panel, 'status', 'offline').click()
    fieldButton(panel, 'mode', 'pull').click()
    fieldButton(panel, 'tag', 'hk').click()
    await nextTick()

    expect(w.emitted('update:statusFilter')?.at(-1)).toEqual(['offline'])
    expect(w.emitted('update:modeFilter')?.at(-1)).toEqual(['pull'])
    expect(w.emitted('update:tagFilter')?.at(-1)).toEqual(['hk'])
  })

  it('marks the active option with aria-pressed', async () => {
    const w = mountBar({ statusFilter: 'online' })
    const panel = await openPanel(w)
    expect(fieldButton(panel, 'status', 'online').getAttribute('aria-pressed')).toBe('true')
    expect(fieldButton(panel, 'status', '').getAttribute('aria-pressed')).toBe('false')
  })

  it('shows active filters as removable chips and clears them all', async () => {
    const w = mountBar({ statusFilter: 'online', tagFilter: 'edge' })

    const chips = w.findAll('.filter-toolbar__chip')
    expect(chips.map((c) => c.find('.filter-toolbar__chip-label').text())).toEqual(['状态: 在线', '标签: edge'])
    expect(w.get('.filter-toolbar__count').text()).toBe('2')

    await w.get('[data-testid="filter-chip-status"] button').trigger('click')
    expect(w.emitted('update:statusFilter')?.at(-1)).toEqual([''])

    await w.get('[data-testid="filter-toolbar-chips-clear"]').trigger('click')
    expect(w.emitted('clear-filters')).toHaveLength(1)
  })

  it('omits the tag field when no tags exist', async () => {
    const w = mountBar({ availableTags: [] })
    const panel = await openPanel(w)
    expect(panel.querySelector('[data-field-key="tag"]')).toBeNull()
    expect(panel.querySelector('[data-field-key="status"]')).not.toBeNull()
  })

  it('keeps sort field, sort direction and view toggle controls', async () => {
    const w = mountBar()
    const panel = await openPanel(w)

    fieldButton(panel, 'sort', 'name').click()
    expect(w.emitted('update:sortField')?.at(-1)).toEqual(['name'])

    panel.querySelector('.sort-order-btn').click()
    expect(w.emitted('toggle-sort-order')).toHaveLength(1)

    await w.get('button[aria-label="列表视图"]').trigger('click')
    expect(w.emitted('update:view')?.at(-1)).toEqual(['list'])
    await w.get('button[aria-label="卡片视图"]').trigger('click')
    expect(w.emitted('update:view')?.at(-1)).toEqual(['monitor'])
  })

  it('offers service-count sort options instead of legacy rule counts', async () => {
    const w = mountBar()
    const panel = await openPanel(w)

    fieldButton(panel, 'sort', 'services_count').click()
    expect(w.emitted('update:sortField')?.at(-1)).toEqual(['services_count'])
    fieldButton(panel, 'sort', 'web_services_count').click()
    expect(w.emitted('update:sortField')?.at(-1)).toEqual(['web_services_count'])
    fieldButton(panel, 'sort', 'port_services_count').click()
    expect(w.emitted('update:sortField')?.at(-1)).toEqual(['port_services_count'])
    expect(fieldButton(panel, 'sort', 'http_rules_count')).toBeNull()
  })

  it('renders an extra actions slot next to the view toggle', () => {
    wrapper = mount(AgentFilterBar, {
      props: baseProps,
      slots: { actions: '<button data-testid="extra-action">bulk</button>' },
      attachTo: document.body
    })
    expect(wrapper.find('[data-testid="extra-action"]').exists()).toBe(true)
  })
})

describe('AgentFilterBar en-US zero-leak', () => {
  useEnglishLocale()

  it('renders the toolbar, chips, filter panel and view controls without leaking Chinese', async () => {
    const w = mountBar({ statusFilter: 'online', modeFilter: 'pull', tagFilter: 'hk' })
    expect(collectLeakedChinese(w.element)).toEqual([])
    expect(w.get('input[type="search"]').attributes('placeholder')).toContain('Search node')
    const panel = await openPanel(w)
    expect(collectLeakedChinese(panel)).toEqual([])
  })

  it('renders AgentPicker and QuickAgentSelect without leaking Chinese', async () => {
    const sampleAgents = Array.from({ length: 7 }, (_, i) => ({
      id: `node-${i + 1}`,
      name: `Node ${i + 1}`,
      status: i === 0 ? 'online' : 'offline',
      config_blocked: i === 1 ? 'needs_upgrade' : '',
      last_seen_at: new Date().toISOString()
    }))

    const picker = mount(AgentPicker, {
      attachTo: document.body,
      props: { agents: sampleAgents, showAllOption: true }
    })
    await picker.get('.agent-picker__trigger').trigger('click')
    await nextTick()
    expect(collectLeakedChinese(picker.element)).toEqual([])
    expect(collectLeakedChinese(document.body)).toEqual([])
    picker.unmount()

    const quick = mount(QuickAgentSelect, {
      attachTo: document.body,
      props: { agents: sampleAgents, agentId: '__all__' }
    })
    await quick.get('.quick-agent-select__chip--more').trigger('click')
    await nextTick()
    expect(collectLeakedChinese(quick.element)).toEqual([])
    quick.unmount()
  })
})
