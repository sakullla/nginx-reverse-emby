import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'
import ListMoreMenu from '../common/ListMoreMenu.vue'
import ResourcePicker from '../pickers/ResourcePicker.vue'
import FilterToolbar from './FilterToolbar.vue'

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
  setLocale('zh-CN', { persist: false })
})

const segments = [
  { value: 'all', label: '全部', count: 12 },
  { value: 'web', label: '网站', count: 9 },
  { value: 'port', label: '端口', count: 3 },
]

function mountToolbar(props = {}, slots = {}) {
  wrapper = mount(FilterToolbar, {
    attachTo: document.body,
    props: { search: '', segment: 'all', segments, segmentLabel: '服务类型', mode: 'popover', ...props },
    slots: {
      filters: '<label>节点<select data-testid="node-filter"><option value="">不限</option></select></label>',
      ...slots,
    },
  })
  return wrapper
}

describe('FilterToolbar', () => {
  it('waits for an IME selection before searching and leaves Escape to the input method', async () => {
    mountToolbar({ search: '节点' })
    const input = wrapper.get('[data-testid="filter-toolbar-search"]')
    await input.trigger('compositionstart')
    input.element.value = '节点bei'
    await input.trigger('input', { isComposing: true })
    await input.trigger('keydown', { key: 'Escape', isComposing: true })
    expect(wrapper.emitted('update:search')).toBeUndefined()
    input.element.value = '节点北京'
    await input.trigger('compositionend')
    expect(wrapper.emitted('update:search')).toEqual([['节点北京']])
  })

  it('emits search updates and clears the search with the clear button or Escape', async () => {
    mountToolbar({ search: 'emby' })
    const input = wrapper.get('[data-testid="filter-toolbar-search"]')
    expect(input.element.value).toBe('emby')

    await input.setValue('jelly')
    expect(wrapper.emitted('update:search').at(-1)).toEqual(['jelly'])

    await wrapper.get('[data-testid="filter-toolbar-search-clear"]').trigger('click')
    expect(wrapper.emitted('update:search').at(-1)).toEqual([''])

    await input.trigger('keydown', { key: 'Escape' })
    expect(wrapper.emitted('update:search').at(-1)).toEqual([''])
  })

  it('renders the segmented switch with counts and emits the chosen segment', async () => {
    mountToolbar()
    const group = wrapper.get('[role="radiogroup"]')
    expect(group.attributes('aria-label')).toBe('服务类型')
    expect(group.text()).toContain('9')
    await wrapper.findAll('[role="radio"]')[1].trigger('click')
    expect(wrapper.emitted('update:segment')).toEqual([['web']])
  })

  it('opens the filter popover with the #filters content, closes on Escape and returns focus', async () => {
    mountToolbar()
    const trigger = wrapper.get('[data-testid="filter-toolbar-trigger"]')
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(trigger.attributes('aria-haspopup')).toBe('dialog')

    await trigger.trigger('click')
    await flushPromises()
    const panel = wrapper.get('[data-testid="filter-toolbar-panel"]')
    expect(panel.attributes('role')).toBe('dialog')
    expect(trigger.attributes('aria-expanded')).toBe('true')
    expect(trigger.attributes('aria-controls')).toBe(panel.attributes('id'))
    expect(panel.find('[data-testid="node-filter"]').exists()).toBe(true)

    await panel.trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-panel"]').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
  })

  it('closes the popover on an outside pointer press but not on presses inside it', async () => {
    mountToolbar()
    await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
    await flushPromises()
    wrapper.get('[data-testid="node-filter"]').element.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-panel"]').exists()).toBe(true)

    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-panel"]').exists()).toBe(false)
  })

  it('stays open while an option is picked from a field list rendered in body', async () => {
    mountToolbar()
    await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
    await flushPromises()
    for (const className of ['resource-picker__panel', 'resource-picker__backdrop', 'base-select__list', 'base-combobox__popup']) {
      const layer = document.createElement('div')
      layer.className = className
      const option = layer.appendChild(document.createElement('button'))
      document.body.appendChild(layer)
      option.dispatchEvent(new Event('pointerdown', { bubbles: true }))
      await flushPromises()
      expect(wrapper.find('[data-testid="filter-toolbar-panel"]').exists(), className).toBe(true)
    }
  })

  it('shows active conditions as removable chips with a count badge and clear-all', async () => {
    mountToolbar({ chips: [{ key: 'node', label: '节点：edge-1' }, { key: 'status', label: '状态：失败' }] })
    const trigger = wrapper.get('[data-testid="filter-toolbar-trigger"]')
    expect(trigger.text()).toContain('2')
    expect(trigger.classes()).toContain('filter-toolbar__trigger--active')

    const chip = wrapper.get('[data-testid="filter-chip-node"]')
    expect(chip.text()).toContain('节点：edge-1')
    const remove = chip.get('button')
    expect(remove.attributes('aria-label')).toBe('移除筛选：节点：edge-1')
    await remove.trigger('click')
    expect(wrapper.emitted('remove-chip')).toEqual([['node']])

    await wrapper.get('[data-testid="filter-toolbar-chips-clear"]').trigger('click')
    expect(wrapper.emitted('clear-all')).toHaveLength(1)
  })

  it('keeps the More entry last and leaves chips, count and clear-all working', async () => {
    wrapper = mount({
      components: { FilterToolbar, ListMoreMenu },
      data: () => ({ view: 'list', chips: [{ key: 'node', label: '节点：edge-1' }, { key: 'sort', label: '排序：名称' }] }),
      template: `
        <FilterToolbar search="" mode="popover" :segments="[{ value: 'all', label: '全部' }]" segment="all" :chips="chips" @clear-all="chips = []">
          <template #filters><label>节点<input /></label></template>
          <template #more><ListMoreMenu can-bulk v-model:view="view" /></template>
        </FilterToolbar>`,
    }, { attachTo: document.body })
    const tools = wrapper.get('.filter-toolbar__tools')
    expect(tools.findAll('button').map((button) => button.attributes('data-testid'))).toEqual(['filter-toolbar-trigger', 'list-more-trigger'])
    expect(wrapper.get('[data-testid="filter-toolbar-trigger"]').text()).toContain('2')

    await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')
    await flushPromises()
    document.body.querySelector('[data-testid="list-more-view-card"]').click()
    await flushPromises()
    expect(wrapper.vm.view).toBe('card')
    expect(wrapper.findAll('[data-testid^="filter-chip-"]')).toHaveLength(2)

    await wrapper.get('[data-testid="filter-toolbar-chips-clear"]').trigger('click')
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="list-more-trigger"]').exists()).toBe(true)
  })

  it('renders the More entry without filters', () => {
    wrapper = mount(FilterToolbar, { slots: { more: '<button type="button" class="only-more">更多</button>' } })
    expect(wrapper.find('.filter-toolbar__tools .only-more').exists()).toBe(true)
    expect(wrapper.find('[data-testid="filter-toolbar-trigger"]').exists()).toBe(false)
  })

  it('uses an explicit filterCount for the badge', () => {
    mountToolbar({ filterCount: 3, chips: [] })
    expect(wrapper.get('[data-testid="filter-toolbar-trigger"]').text()).toContain('3')
  })

  it('opens the filters in a bottom drawer in drawer mode', async () => {
    mountToolbar({ mode: 'drawer', chips: [{ key: 'node', label: '节点：edge-1' }] })
    await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-panel"]').exists()).toBe(false)
    const drawer = document.body.querySelector('[data-testid="filter-toolbar-drawer"]')
    expect(drawer).not.toBeNull()
    expect(drawer.querySelector('[data-testid="node-filter"]')).not.toBeNull()

    drawer.querySelector('[data-testid="filter-toolbar-clear"]').click()
    expect(wrapper.emitted('clear-all')).toHaveLength(1)

    drawer.querySelector('[data-testid="filter-toolbar-done"]').click()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="filter-toolbar-drawer"]')).toBeNull()
  })

  it.each(['width', 'height'])('uses the drawer when available screen %s is limited', async (axis) => {
    vi.stubGlobal('matchMedia', vi.fn((query) => ({
      matches: query.startsWith('(max-' + axis + ':'),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })))
    mountToolbar({ mode: 'auto' })
    await flushPromises()
    await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="filter-toolbar-drawer"]')).not.toBeNull()
  })

  it('renders an optional searchShortcut kbd hint that auto-hides when focused or non-empty', async () => {
    mountToolbar({ search: '' })
    expect(wrapper.find('[data-testid="filter-toolbar-search-shortcut"]').exists()).toBe(false)
    wrapper.unmount()

    mountToolbar({ search: '', searchShortcut: '/' })
    const input = wrapper.get('[data-testid="filter-toolbar-search"]')
    expect(input.attributes('aria-keyshortcuts')).toBe('/')
    expect(wrapper.get('[data-testid="filter-toolbar-search-shortcut"]').text()).toBe('/')

    await input.trigger('focus')
    expect(wrapper.find('[data-testid="filter-toolbar-search-shortcut"]').exists()).toBe(false)

    await input.trigger('blur')
    expect(wrapper.find('[data-testid="filter-toolbar-search-shortcut"]').exists()).toBe(true)

    await wrapper.setProps({ search: 'emby' })
    expect(wrapper.find('[data-testid="filter-toolbar-search-shortcut"]').exists()).toBe(false)
  })

  it('hides the filter button without #filters content and renders zero leaked Chinese in English', async () => {
    setLocale('en-US', { persist: false })
    wrapper = mount(FilterToolbar, {
      attachTo: document.body,
      props: { search: 'x', chips: [{ key: 'tag', label: 'Tag: media' }, { key: 'node', label: 'Node: local' }] },
    })
    expect(wrapper.find('[data-testid="filter-toolbar-trigger"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="filter-toolbar-search"]').attributes('placeholder')).toBe('Search…')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('constrains an embedded desktop ResourcePicker list height within available space, aligns width, and keeps the filter popover open on pick', async () => {
    const originalWidth = window.innerWidth
    const originalHeight = window.innerHeight
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 900 })
    Object.defineProperty(window, 'innerHeight', { configurable: true, value: 700 })
    try {
      const items = Array.from({ length: 12 }, (_, idx) => ({ id: `edge-${idx}`, name: `Edge ${idx}` }))
      const filterGroups = [{ key: 'status', label: 'Status', options: [{ value: 'all', label: '全部' }, { value: 'online', label: '在线' }] }]
      wrapper = mount({
        components: { FilterToolbar, ResourcePicker },
        data: () => ({ selected: '', items, filterGroups }),
        template: `
          <FilterToolbar search="" mode="popover">
            <template #filters>
              <ResourcePicker
                v-model="selected"
                kind="test_embedded_node"
                :items="items"
                :total="items.length"
                :filter-groups="filterGroups"
                :item-height="48"
                :list-height="320"
              />
            </template>
          </FilterToolbar>`,
      }, { attachTo: document.body })

      await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
      await flushPromises()
      const pickerRoot = wrapper.get('.resource-picker').element
      vi.spyOn(pickerRoot, 'getBoundingClientRect').mockReturnValue({
        top: 300,
        bottom: 336,
        left: 520,
        right: 812,
        width: 292,
        height: 36,
      })

      await wrapper.get('.resource-picker__trigger').trigger('click')
      await nextTick()
      await nextTick()

      const pickerPanel = document.body.querySelector('.resource-picker__panel')
      expect(pickerPanel).not.toBeNull()
      // Matches the field width inside the filter popover instead of overhanging to 320px.
      expect(parseFloat(pickerPanel.style.width)).toBe(292)
      const maxHeight = parseFloat(pickerPanel.style.maxHeight)
      expect(maxHeight).toBeLessThanOrEqual(700 - 336)

      // VirtualList shrinks below 320px so options and footer fit inside maxHeight without clipping.
      const virtualList = pickerPanel.querySelector('.virtual-list')
      const listHeight = parseFloat(virtualList.style.height)
      expect(listHeight).toBeGreaterThanOrEqual(48)
      expect(listHeight).toBeLessThan(320)
      expect(listHeight).toBeLessThan(maxHeight - 90)
      expect(pickerPanel.querySelector('.resource-picker__footer')).not.toBeNull()

      // Picking a node inside the teleported panel keeps the outer filter popover open.
      const option = pickerPanel.querySelector('[role="option"][data-key="edge-2"]')
      option.dispatchEvent(new Event('pointerdown', { bubbles: true }))
      option.click()
      await flushPromises()
      expect(wrapper.vm.selected).toBe('edge-2')
      expect(document.body.querySelector('.resource-picker__panel')).toBeNull()
      expect(wrapper.find('[data-testid="filter-toolbar-panel"]').exists()).toBe(true)
    } finally {
      Object.defineProperty(window, 'innerWidth', { configurable: true, value: originalWidth })
      Object.defineProperty(window, 'innerHeight', { configurable: true, value: originalHeight })
    }
  })
})
