import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import AgentFilterBar from './AgentFilterBar.vue'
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
  sortField: 'status',
  sortOrder: 'asc',
  counts: { all: 9, online: 4, offline: 2, failed: 1, pending: 2, upgrade: 3 },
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

async function openMore(w) {
  await w.get('[data-testid="list-more-trigger"]').trigger('click')
  await nextTick()
  return document.body.querySelector('[data-testid="list-more-panel"]')
}

async function chooseMore(w, entry) {
  const panel = await openMore(w)
  panel.querySelector(`[data-testid="list-more-${entry}"]`).click()
  await nextTick()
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

  it('sets status from its counts, mode and tag through the filter panel', async () => {
    const w = mountBar()
    const panel = await openPanel(w)
    expect(panel).not.toBeNull()

    expect(panel.querySelector('[data-field-key="status"]')).toBeNull()
    await w.get('[data-testid="agents-status-offline"]').trigger('click')
    fieldButton(panel, 'mode', 'pull').click()
    fieldButton(panel, 'tag', 'hk').click()
    await nextTick()

    expect(w.emitted('update:statusFilter')?.at(-1)).toEqual(['offline'])
    expect(w.emitted('update:modeFilter')?.at(-1)).toEqual(['pull'])
    expect(w.emitted('update:tagFilter')?.at(-1)).toEqual(['hk'])
  })

  it('marks the active option with aria-pressed and clears the status by pressing it again', async () => {
    const w = mountBar({ statusFilter: 'online', modeFilter: 'pull' })
    expect(w.get('[data-testid="agents-status-online"]').attributes('aria-pressed')).toBe('true')
    expect(w.get('[data-testid="agents-status-all"]').attributes('aria-pressed')).toBe('false')
    await w.get('[data-testid="agents-status-online"]').trigger('click')
    expect(w.emitted('update:statusFilter')?.at(-1)).toEqual([''])
    const panel = await openPanel(w)
    expect(fieldButton(panel, 'mode', 'pull').getAttribute('aria-pressed')).toBe('true')
    expect(fieldButton(panel, 'mode', '').getAttribute('aria-pressed')).toBe('false')
  })

  it('names and colours the counts like the node statuses', async () => {
    const w = mountBar()
    const tones = () => Object.fromEntries(w.findAll('[data-testid^="agents-status-"]').map((item) => [item.get('.node-states__label').text(), item.attributes('data-tone')]))
    expect(tones()).toEqual({ 全部: undefined, 未报异常: undefined, 离线: 'danger', 同步失败: 'warning', 同步中: undefined, 需升级: 'warning' })
    await w.setProps({ counts: { all: 4, online: 4, offline: 0, failed: 0, pending: 0, upgrade: 0 } })
    expect(Object.values(tones()).every((tone) => tone === undefined)).toBe(true)
    // The online facet leaves out nodes that are syncing or failed to sync.
    expect(w.get('[data-testid="agents-status-online"]').attributes('title')).toContain('已同步请用筛选')
  })

  it('shows active filters as removable chips and clears them all', async () => {
    const w = mountBar({ statusFilter: 'online', modeFilter: 'pull', tagFilter: 'edge' })

    const chips = w.findAll('.filter-toolbar__chip')
    expect(chips.map((c) => c.find('.filter-toolbar__chip-label').text())).toEqual(['模式: 拉取', '标签: edge'])
    expect(w.get('.filter-toolbar__count').text()).toBe('2')

    await w.get('[data-testid="filter-chip-mode"] button').trigger('click')
    expect(w.emitted('update:modeFilter')?.at(-1)).toEqual([''])

    await w.get('[data-testid="filter-toolbar-chips-clear"]').trigger('click')
    expect(w.emitted('clear-filters')).toHaveLength(1)
  })

  it('omits the tag field when no tags exist', async () => {
    const w = mountBar({ availableTags: [] })
    const panel = await openPanel(w)
    expect(panel.querySelector('[data-field-key="tag"]')).toBeNull()
    expect(panel.querySelector('[data-field-key="mode"]')).not.toBeNull()
  })

  it('offers the needs-upgrade status so links from the overview read as a filter', async () => {
    const w = mountBar({ statusFilter: 'upgrade' })
    expect(w.get('[data-testid="agents-status-upgrade"]').text()).toMatch(/需升级\s*3/)
    expect(w.get('[data-testid="agents-status-upgrade"]').attributes('aria-pressed')).toBe('true')
  })

  it('keeps the layout switch and More menu in sync without changing filters', async () => {
    const w = mountBar({ canBulk: true, statusFilter: 'offline' })
    await w.get('[data-testid="agents-view-list"]').trigger('click')
    expect(w.emitted('update:view')?.at(-1)).toEqual(['list'])
    await w.setProps({ view: 'list' })
    const panel = await openMore(w)
    expect(panel.querySelector('[data-testid="list-more-view-list"]').getAttribute('aria-checked')).toBe('true')
    panel.querySelector('[data-testid="list-more-view-monitor"]').click()
    await w.setProps({ view: 'monitor' })
    expect(w.get('[data-testid="agents-view-cards"]').attributes('aria-pressed')).toBe('true')
    expect(w.emitted('update:statusFilter')).toBeUndefined()
    expect(w.emitted('clear-filters')).toBeUndefined()
  })

  it('switches sort field, sort direction and view from the More menu', async () => {
    const w = mountBar()
    await chooseMore(w, 'sort-name')
    expect(w.emitted('update:sortField')?.at(-1)).toEqual(['name'])
    expect(w.emitted('update:sortOrder')?.at(-1)).toEqual(['asc'])
    await chooseMore(w, 'order-desc')
    expect(w.emitted('update:sortOrder')?.at(-1)).toEqual(['desc'])
    // A new field starts with its useful direction: latest activity first.
    await chooseMore(w, 'sort-last_seen_at')
    expect(w.emitted('update:sortField')?.at(-1)).toEqual(['last_seen_at'])
    expect(w.emitted('update:sortOrder')?.at(-1)).toEqual(['desc'])

    await chooseMore(w, 'view-list')
    expect(w.emitted('update:view')?.at(-1)).toEqual(['list'])
    await w.setProps({ view: 'list' })
    await chooseMore(w, 'view-monitor')
    expect(w.emitted('update:view')?.at(-1)).toEqual(['monitor'])
  })

  it('offers service-count sort options instead of legacy rule counts', async () => {
    const w = mountBar()
    const panel = await openMore(w)
    expect([...panel.querySelectorAll('[data-testid^="list-more-sort-"]')].map((item) => item.dataset.testid.replace('list-more-sort-', '')))
      .toEqual(['status', 'last_seen_at', 'name', 'services_count', 'web_services_count', 'port_services_count'])
  })

  it('shows a non-default sort as a chip without counting it as a filter', async () => {
    const w = mountBar({ sortField: 'name', sortOrder: 'asc' })
    expect(w.get('[data-testid="filter-chip-sort"]').text()).toContain('排序: 名称')
    expect(w.find('.filter-toolbar__count').exists()).toBe(false)

    await w.get('[data-testid="filter-chip-sort"] button').trigger('click')
    expect(w.emitted('update:sortField')?.at(-1)).toEqual(['status'])
    expect(w.emitted('update:sortOrder')?.at(-1)).toEqual(['asc'])

    await w.setProps({ sortField: 'status', sortOrder: 'asc' })
    expect(w.find('[data-testid="filter-chip-sort"]').exists()).toBe(false)
  })

  it('resets the sort together with the filters on clear all', async () => {
    const w = mountBar({ statusFilter: 'online', tagFilter: 'edge', sortField: 'name' })
    await w.get('[data-testid="filter-toolbar-chips-clear"]').trigger('click')
    expect(w.emitted('clear-filters')).toHaveLength(1)
    expect(w.emitted('update:sortField')?.at(-1)).toEqual(['status'])
  })

  it('offers bulk mode only when nodes can be selected, and refresh always', async () => {
    const w = mountBar({ canBulk: true })
    await chooseMore(w, 'bulk')
    expect(w.emitted('toggle-bulk')).toHaveLength(1)
    await chooseMore(w, 'item-refresh')
    expect(w.emitted('refresh')).toHaveLength(1)

    await w.setProps({ canBulk: false, refreshing: true })
    const panel = await openMore(w)
    expect(panel.querySelector('[data-testid="list-more-bulk"]')).toBeNull()
    expect(panel.querySelector('[data-testid="list-more-item-refresh"]').disabled).toBe(true)
  })
})

describe('AgentFilterBar en-US zero-leak', () => {
  useEnglishLocale()

  it('renders the toolbar, chips, filter panel and view controls without leaking Chinese', async () => {
    const w = mountBar({ statusFilter: 'online', modeFilter: 'pull', tagFilter: 'hk' })
    expect(collectLeakedChinese(w.element)).toEqual([])
    expect(w.get('input[type="search"]').attributes('placeholder')).toContain('Search name, IP or tag')
    const panel = await openPanel(w)
    expect(collectLeakedChinese(panel)).toEqual([])
    await w.setProps({ sortField: 'name' })
    expect(collectLeakedChinese(w.element)).toEqual([])
    expect(collectLeakedChinese(await openMore(w))).toEqual([])
  })

})
