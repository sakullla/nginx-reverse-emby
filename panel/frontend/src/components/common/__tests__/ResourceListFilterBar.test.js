import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import ResourceListFilterBar from '../ResourceListFilterBar.vue'

const AGENTS = [
  { id: 1, name: 'master' },
  { id: 2, name: 'edge-1' }
]

const FILTER_FIELDS = [
  {
    key: 'enabled',
    label: '启用状态',
    type: 'chip',
    options: [
      { value: '', label: '全部' },
      { value: '1', label: '启用' },
      { value: '0', label: '停用' }
    ]
  },
  {
    key: 'sync',
    label: '同步状态',
    type: 'chip',
    options: [
      { value: '', label: '全部' },
      { value: 'applied', label: '已同步' },
      { value: 'pending', label: '待同步' }
    ]
  },
  {
    key: 'certificate_id',
    label: '证书',
    type: 'select',
    options: [
      { value: '', label: '全部' },
      { value: '7', label: 'example.com' }
    ]
  },
  {
    key: 'tags',
    label: '标签',
    type: 'multi',
    options: [
      { value: 'emby', label: 'emby' },
      { value: 'web', label: 'web' },
      { value: 'media', label: 'media' },
      { value: 'archive', label: 'archive' }
    ]
  }
]

const mountedWrappers = []
const initialViewport = {
  width: window.innerWidth,
  height: window.innerHeight
}

function setViewport(width, height) {
  Object.defineProperty(window, 'innerWidth', { configurable: true, value: width })
  Object.defineProperty(window, 'innerHeight', { configurable: true, value: height })
}

function mountBar(props = {}, slots = {}) {
  const wrapper = mount(ResourceListFilterBar, {
    attachTo: document.body,
    slots,
    props: {
      agentId: '',
      agents: AGENTS,
      q: '',
      filterFields: FILTER_FIELDS,
      filterValues: {},
      ...props
    },
    global: {
      stubs: {
        // Keep panel open/close synchronous in jsdom (no CSS transitionend).
        // Teleport stays real so the panel mounts on document.body.
        Transition: true,
        AgentSearchSelect: {
          props: ['modelValue', 'agents'],
          template: '<div class="agent-search-select-stub" />'
        }
      }
    }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

function panelRoot() {
  return document.body.querySelector('.resource-list-filter-bar__panel')
}

function panelQuery(selector) {
  const root = panelRoot()
  return root ? root.querySelector(selector) : null
}

function panelQueryAll(selector) {
  const root = panelRoot()
  return root ? Array.from(root.querySelectorAll(selector)) : []
}

async function openPanel(wrapper) {
  await wrapper.find('.resource-list-filter-bar__filter-trigger').trigger('click')
  await nextTick()
  await nextTick()
}

afterEach(() => {
  while (mountedWrappers.length) {
    const wrapper = mountedWrappers.pop()
    wrapper.unmount()
  }
  setViewport(initialViewport.width, initialViewport.height)
  document.body.innerHTML = ''
})

describe('ResourceListFilterBar', () => {
  it('exposes status fields via the filter panel and emits their values', async () => {
    const wrapper = mountBar({ filterFields: FILTER_FIELDS.filter((f) => f.type === 'chip') })
    await openPanel(wrapper)
    panelQuery('[data-field-key="enabled"] .resource-list-filter-bar__segment[data-value="1"]').click()
    await nextTick()
    expect(wrapper.emitted('update:filter')).toEqual([[{ key: 'enabled', value: '1' }]])
  })

  it('clears a status field when the active segment is clicked again', async () => {
    const wrapper = mountBar({ filterValues: { enabled: '1' } })
    await openPanel(wrapper)
    panelQuery('[data-field-key="enabled"] .resource-list-filter-bar__segment[data-value="1"]').click()
    await nextTick()
    expect(wrapper.emitted('update:filter')).toEqual([[{ key: 'enabled', value: '' }]])
  })

  it('picks a single-select option in the panel and clears it on a second click', async () => {
    const wrapper = mountBar()
    await openPanel(wrapper)
    panelQuery('[data-field-key="certificate_id"] button[data-value="7"]').click()
    await nextTick()
    expect(wrapper.emitted('update:filter')).toEqual([[{ key: 'certificate_id', value: '7' }]])

    await wrapper.setProps({ filterValues: { certificate_id: '7' } })
    const active = panelQuery('[data-field-key="certificate_id"] button[data-value="7"]')
    expect(active.getAttribute('aria-pressed')).toBe('true')
    active.click()
    await nextTick()
    expect(wrapper.emitted('update:filter').at(-1)).toEqual([{ key: 'certificate_id', value: '' }])
  })

  it('searches long single-select option lists while keeping the active choice visible', async () => {
    const domains = ['a.example', 'b.example', 'c.example', 'd.example', 'e.example', 'f.example', 'emby.media']
    const certificateField = {
      key: 'certificate_id',
      label: '证书',
      type: 'select',
      options: [{ value: '', label: '全部' }, ...domains.map((label, index) => ({ value: String(index + 1), label }))]
    }
    const wrapper = mountBar({ filterFields: [certificateField], filterValues: { certificate_id: '1' } })
    await openPanel(wrapper)

    const search = panelQuery('[data-field-key="certificate_id"] input[type="search"]')
    search.value = 'emby'
    search.dispatchEvent(new Event('input'))
    await nextTick()

    const labels = panelQueryAll('[data-field-key="certificate_id"] button[data-value]')
      .map((button) => button.textContent.trim())
    expect(labels).toEqual(['a.example', 'emby.media'])

    search.value = 'nothing'
    search.dispatchEvent(new Event('input'))
    await wrapper.setProps({ filterValues: {} })
    expect(panelQuery('[data-field-key="certificate_id"] .resource-list-filter-bar__multi-empty').textContent)
      .toContain('无匹配项')
  })

  it('toggles multi options and emits arrays', async () => {
    const wrapper = mountBar({ filterValues: { tags: ['emby'] } })
    await openPanel(wrapper)
    const candidates = panelQueryAll('.resource-list-filter-bar__multi-candidates .resource-list-filter-bar__chip')
    candidates.find((chip) => chip.textContent.trim() === 'web').click()
    await nextTick()
    expect(wrapper.emitted('update:filter')).toEqual([[{ key: 'tags', value: ['emby', 'web'] }]])
  })

  it('removes a selected multi value from the selected strip', async () => {
    const wrapper = mountBar({ filterValues: { tags: ['emby', 'web'] } })
    await openPanel(wrapper)
    const selected = panelQueryAll('.resource-list-filter-bar__multi-selected .resource-list-filter-bar__chip')
    expect(selected.map((chip) => chip.textContent.replace(/\s+/g, ''))).toEqual(
      expect.arrayContaining(['emby', 'web'].map((label) => expect.stringContaining(label)))
    )
    selected.find((chip) => chip.textContent.includes('emby')).click()
    await nextTick()
    expect(wrapper.emitted('update:filter')).toEqual([[{ key: 'tags', value: ['web'] }]])
  })

  it('filters multi candidates by search without mixing selected into the candidate list', async () => {
    const wrapper = mountBar({ filterValues: { tags: ['archive'] } })
    await openPanel(wrapper)
    const search = panelQuery('.resource-list-filter-bar__multi-search')
    search.value = 'web'
    search.dispatchEvent(new Event('input'))
    await nextTick()

    const selectedLabels = panelQueryAll('.resource-list-filter-bar__multi-selected .resource-list-filter-bar__chip')
      .map((chip) => chip.textContent)
    expect(selectedLabels.some((text) => text.includes('archive'))).toBe(true)

    const candidateLabels = panelQueryAll('.resource-list-filter-bar__multi-candidates .resource-list-filter-bar__chip')
      .map((chip) => chip.textContent.trim())
    expect(candidateLabels).toEqual(['web'])
  })

  it('shows no multi candidates when search has no match', async () => {
    mountBar()
    const wrapper = mountedWrappers[mountedWrappers.length - 1]
    await openPanel(wrapper)
    const search = panelQuery('.resource-list-filter-bar__multi-search')
    search.value = 'zzz-no-match'
    search.dispatchEvent(new Event('input'))
    await nextTick()
    expect(
      panelQueryAll('.resource-list-filter-bar__multi-candidates .resource-list-filter-bar__chip')
    ).toHaveLength(0)
  })

  it('resolves condition tags from active filters and agents', () => {
    const wrapper = mountBar({
      agentId: '2',
      agentBaseline: '',
      filterValues: { enabled: '1', tags: ['emby', 'web'] }
    })
    const texts = wrapper.findAll('.resource-list-filter-bar__condition').map((tag) => tag.text())
    expect(texts.some((text) => text.includes('节点: edge-1'))).toBe(true)
    expect(texts.some((text) => text.includes('启用状态: 启用'))).toBe(true)
    expect(texts.some((text) => text.includes('标签: emby'))).toBe(true)
    expect(texts.some((text) => text.includes('标签: web'))).toBe(true)
    expect(texts.some((text) => text.includes('emby、web'))).toBe(false)
  })

  it('renders the agent selector by default', () => {
    const wrapper = mountBar()
    expect(wrapper.find('.agent-search-select-stub').exists()).toBe(true)
  })

  it('omits the agent selector and its condition tag when showAgentSelect is false', () => {
    const wrapper = mountBar({ showAgentSelect: false, agentId: '2', filterValues: { enabled: '1' } })
    expect(wrapper.find('.agent-search-select-stub').exists()).toBe(false)
    expect(wrapper.find('.resource-list-filter-bar__field--agent').exists()).toBe(false)
    const texts = wrapper.findAll('.resource-list-filter-bar__condition').map((tag) => tag.text())
    expect(texts.some((text) => text.includes('节点'))).toBe(false)
    expect(texts.some((text) => text.includes('启用状态: 启用'))).toBe(true)
  })

  it('renders trailing slot content at the end of the toolbar', () => {
    const wrapper = mountBar({}, { trailing: '<button class="view-toggle-probe">视图</button>' })
    const toolbar = wrapper.find('.resource-list-filter-bar__toolbar')
    const last = toolbar.element.lastElementChild
    expect(last.classList.contains('resource-list-filter-bar__trailing')).toBe(true)
    expect(last.querySelector('.view-toggle-probe')).not.toBeNull()
  })

  it('removes a single-value condition tag by emitting its baseline', async () => {
    const wrapper = mountBar({ filterValues: { enabled: '1' } })
    await wrapper.find('.resource-list-filter-bar__condition').trigger('click')
    expect(wrapper.emitted('update:filter')).toEqual([[{ key: 'enabled', value: '' }]])
  })

  it('removes one multi condition tag without clearing other selected values', async () => {
    const wrapper = mountBar({ filterValues: { tags: ['emby', 'web'] } })
    const tags = wrapper.findAll('.resource-list-filter-bar__condition')
    const embyTag = tags.find((tag) => tag.text().includes('标签: emby'))
    await embyTag.trigger('click')
    expect(wrapper.emitted('update:filter')).toEqual([[{ key: 'tags', value: ['web'] }]])
  })

  it('removes the agent condition by emitting the agent baseline', async () => {
    const wrapper = mountBar({ agentId: '2', agentBaseline: '__all__' })
    await wrapper.find('.resource-list-filter-bar__condition').trigger('click')
    expect(wrapper.emitted('update:agentId')).toEqual([['__all__']])
  })

  it('does not emit an agent condition at baseline', () => {
    const wrapper = mountBar({ agentId: '__all__', agentBaseline: '__all__' })
    expect(wrapper.find('.resource-list-filter-bar__condition').exists()).toBe(false)
  })

  it('resets all active filters to their baselines', async () => {
    const wrapper = mountBar({ filterValues: { enabled: '1', tags: ['emby'], certificate_id: '7' } })
    await wrapper.find('.resource-list-filter-bar__reset--inline').trigger('click')
    const emitted = wrapper.emitted('update:filter')
    expect(emitted).toContainEqual([{ key: 'enabled', value: '' }])
    expect(emitted).toContainEqual([{ key: 'tags', value: [] }])
    expect(emitted).toContainEqual([{ key: 'certificate_id', value: '' }])
    expect(emitted).toHaveLength(3)
  })

  it('emits search updates and clears the query', async () => {
    const wrapper = mountBar({ q: 'emby' })
    await wrapper.find('.resource-list-filter-bar__input').setValue('web')
    expect(wrapper.emitted('update:q')).toEqual([['web']])

    await wrapper.find('.resource-list-filter-bar__clear').trigger('click')
    expect(wrapper.emitted('update:q')[1]).toEqual([''])
  })

  it('opens a grouped filter panel and closes it from the header control', async () => {
    const wrapper = mountBar()
    expect(panelRoot()).toBeNull()

    await openPanel(wrapper)
    const panel = panelRoot()
    expect(panel).not.toBeNull()
    expect(panel.getAttribute('aria-label')).toBe('筛选条件')
    expect(panelQuery('[data-group="enabled"]')).not.toBeNull()
    expect(panelQuery('[data-group="certificate_id"]')).not.toBeNull()
    expect(panelQuery('[data-group="tags"]')).not.toBeNull()

    panelQuery('.resource-list-filter-bar__panel-close').click()
    await nextTick()
    expect(panelRoot()).toBeNull()
    expect(wrapper.find('.resource-list-filter-bar__filter-trigger').attributes('aria-expanded')).toBe('false')
  })

  it('renders each chip/select/multi field as its own group titled with the field label', async () => {
    const wrapper = mountBar()
    await openPanel(wrapper)
    const groups = panelQueryAll('.resource-list-filter-bar__panel-group')
    const titles = groups.map((group) =>
      group.querySelector('.resource-list-filter-bar__panel-group-title').textContent.trim()
    )
    // single-value fields first (chip, then select), tags last
    expect(titles).toEqual(['启用状态', '同步状态', '证书', '标签'])
    expect(groups.map((group) => group.dataset.group)).toEqual(['enabled', 'sync', 'certificate_id', 'tags'])
    for (const group of groups) {
      expect(group.querySelectorAll('[data-field-key]')).toHaveLength(1)
      const titleId = group.getAttribute('aria-labelledby')
      expect(titleId).toBeTruthy()
      expect(group.querySelector('.resource-list-filter-bar__panel-group-title').id).toBe(titleId)
    }
  })

  it('gives same-type chip fields (e.g. agent status/mode) separate titles', async () => {
    const wrapper = mountBar({
      showAgentSelect: false,
      filterFields: [
        { key: 'status', label: '状态', type: 'chip', options: [{ value: '', label: '全部' }, { value: 'online', label: '在线' }] },
        { key: 'mode', label: '模式', type: 'chip', options: [{ value: '', label: '全部' }, { value: 'pull', label: '拉取' }] }
      ]
    })
    await openPanel(wrapper)
    const titles = panelQueryAll('.resource-list-filter-bar__panel-group-title').map((node) => node.textContent.trim())
    expect(titles).toEqual(['状态', '模式'])
  })

  it('layers the desktop panel above the sidebar and right-aligns it to a right-side trigger', async () => {
    setViewport(1360, 900)
    const wrapper = mountBar()
    const main = document.createElement('main')
    main.id = 'main-content'
    main.getBoundingClientRect = () => ({ left: 240, right: 1360, top: 0, bottom: 900, width: 1120, height: 900 })
    document.body.appendChild(main)
    main.appendChild(wrapper.element)
    wrapper.find('.resource-list-filter-bar__filter-trigger').element.getBoundingClientRect = () => (
      { left: 1220, right: 1300, top: 100, bottom: 134, width: 80, height: 34 }
    )

    await openPanel(wrapper)
    const style = panelRoot().style
    expect(style.zIndex).toBe('var(--z-popover, 600)')
    expect(style.width).toBe('608px')
    expect(style.left).toBe(`${1300 - 608}px`)
  })

  it('left-aligns the panel to a left-side trigger so it never crosses the content left edge', async () => {
    setViewport(1360, 900)
    const wrapper = mountBar({ showAgentSelect: false })
    const main = document.createElement('main')
    main.id = 'main-content'
    main.getBoundingClientRect = () => ({ left: 240, right: 1360, top: 0, bottom: 900, width: 1120, height: 900 })
    document.body.appendChild(main)
    main.appendChild(wrapper.element)
    // Trigger sits right after the search box near the sidebar edge.
    wrapper.find('.resource-list-filter-bar__filter-trigger').element.getBoundingClientRect = () => (
      { left: 560, right: 640, top: 100, bottom: 134, width: 80, height: 34 }
    )

    await openPanel(wrapper)
    const style = panelRoot().style
    expect(style.left).toBe('560px')
    expect(Number.parseInt(style.left, 10)).toBeGreaterThanOrEqual(240)
    expect(style.transformOrigin.split(' ').sort()).toEqual(['left', 'top'])
  })

  it('clamps the panel inside the content area and the viewport right edge', async () => {
    setViewport(1024, 800)
    const wrapper = mountBar()
    const main = document.createElement('main')
    main.id = 'main-content'
    main.getBoundingClientRect = () => ({ left: 240, right: 1024, top: 0, bottom: 800, width: 784, height: 800 })
    document.body.appendChild(main)
    main.appendChild(wrapper.element)
    wrapper.find('.resource-list-filter-bar__filter-trigger').element.getBoundingClientRect = () => (
      { left: 260, right: 340, top: 100, bottom: 134, width: 80, height: 34 }
    )

    await openPanel(wrapper)
    const style = panelRoot().style
    const left = Number.parseInt(style.left, 10)
    const width = Number.parseInt(style.width, 10)
    expect(left).toBeGreaterThanOrEqual(240)
    expect(left + width).toBeLessThanOrEqual(1024 - 16)
  })

  it('docks the compact panel full width inside a 390px viewport', async () => {
    setViewport(390, 844)
    const wrapper = mountBar()
    await openPanel(wrapper)
    const style = panelRoot().style
    expect(style.left).toBe('12px')
    expect(style.width).toBe(`${390 - 24}px`)
    expect(style.zIndex).toBe('var(--z-popover, 600)')
  })

  it('caps a compact panel to the viewport space above the bottom navigation', async () => {
    setViewport(375, 250)
    const wrapper = mountBar()

    await openPanel(wrapper)

    expect(panelRoot().style.maxHeight).toBe('162px')
  })
})
