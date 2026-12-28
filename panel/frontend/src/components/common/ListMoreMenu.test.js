import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'
import ListMoreMenu from './ListMoreMenu.vue'

const sortOptions = [
  { value: 'name', label: '名称' },
  { value: '-updated_at', label: '最近更新' },
]

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  setLocale('zh-CN', { persist: false })
})

function mountMenu(props = {}) {
  wrapper = mount(ListMoreMenu, {
    attachTo: document.body,
    props: {
      canBulk: true,
      view: 'list',
      cardValue: 'cards',
      sort: 'name',
      sortOptions,
      items: [
        { id: 'saved-views', label: '已保存视图' },
        { id: 'export', label: '导出', disabled: true },
      ],
      ...props,
    },
  })
  return wrapper.get('[data-testid="list-more-trigger"]')
}

const panel = () => document.body.querySelector('[data-testid="list-more-panel"]')
const item = (key) => document.body.querySelector(`[data-testid="list-more-${key}"]`)
const focused = () => document.activeElement.dataset.testid?.replace('list-more-', '')
async function press(key) {
  document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
  await flushPromises()
}
async function openMenu(trigger) {
  await trigger.trigger('click')
  await flushPromises()
}

describe('ListMoreMenu', () => {
  it('groups bulk, layout, sorting and extras with readable selection states', async () => {
    const trigger = mountMenu()
    expect(trigger.attributes('aria-label')).toBe('更多')
    expect(trigger.attributes('aria-haspopup')).toBe('menu')
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(panel()).toBeNull()

    await openMenu(trigger)
    expect(trigger.attributes('aria-expanded')).toBe('true')
    expect(trigger.attributes('aria-controls')).toBe(panel().id)
    expect(panel().getAttribute('role')).toBe('menu')
    expect([...panel().querySelectorAll('[role="group"]')].map((group) => group.getAttribute('aria-label'))).toEqual(['显示方式', '排序'])
    expect(item('bulk').getAttribute('role')).toBe('menuitem')
    expect(item('bulk').hasAttribute('aria-checked')).toBe(false)

    const radios = [...panel().querySelectorAll('[role="menuitemradio"]')]
    expect(radios.map((radio) => [radio.dataset.testid, radio.getAttribute('aria-checked')])).toEqual([
      ['list-more-view-list', 'true'],
      ['list-more-view-cards', 'false'],
      ['list-more-sort-name', 'true'],
      ['list-more-sort--updated_at', 'false'],
    ])
  })

  it('emits each choice once, closes and returns focus to the trigger first', async () => {
    const trigger = mountMenu()
    const pick = async (key) => {
      await openMenu(trigger)
      item(key).click()
      await flushPromises()
      expect(panel()).toBeNull()
      expect(document.activeElement).toBe(trigger.element)
    }
    await pick('bulk')
    await pick('view-cards')
    await pick('sort--updated_at')
    await pick('item-saved-views')
    expect(wrapper.emitted('toggle-bulk')).toHaveLength(1)
    expect(wrapper.emitted('update:view')).toEqual([['cards']])
    expect(wrapper.emitted('update:sort')).toEqual([['-updated_at']])
    expect(wrapper.emitted('select')).toEqual([['saved-views']])

    // The current choice only closes the menu.
    await pick('view-list')
    await pick('sort-name')
    expect(wrapper.emitted('update:view')).toHaveLength(1)
    expect(wrapper.emitted('update:sort')).toHaveLength(1)
  })

  it('moves over radios and plain items with the arrow keys, skips disabled ones and restores focus on Escape', async () => {
    const trigger = mountMenu()
    trigger.element.focus()
    await press('ArrowDown')
    expect(focused()).toBe('bulk')
    await press('ArrowDown')
    expect(focused()).toBe('view-list')
    await press('ArrowDown')
    await press('ArrowDown')
    expect(focused()).toBe('sort-name')
    await press('End')
    expect(focused()).toBe('item-saved-views')
    await press('ArrowDown')
    expect(focused()).toBe('bulk')
    await press('ArrowUp')
    expect(focused()).toBe('item-saved-views')
    await press('Home')
    expect(focused()).toBe('bulk')
    await press('Escape')
    expect(panel()).toBeNull()
    expect(document.activeElement).toBe(trigger.element)
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('closes on an outside press without moving focus', async () => {
    const trigger = mountMenu()
    await openMenu(trigger)
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await flushPromises()
    expect(panel()).toBeNull()
  })

  it('offers leaving bulk mode, a separate direction and on/off extras', async () => {
    const trigger = mountMenu({
      canBulk: false,
      bulkMode: true,
      sortOrder: 'desc',
      items: [{ id: 'table', label: '数据表', checked: true }],
    })
    await openMenu(trigger)
    expect(item('bulk').textContent).toContain('退出批量')
    expect(item('order-desc').getAttribute('aria-checked')).toBe('true')
    expect(item('item-table').getAttribute('role')).toBe('menuitemcheckbox')
    expect(item('item-table').getAttribute('aria-checked')).toBe('true')
    item('order-asc').click()
    await flushPromises()
    expect(wrapper.emitted('update:sortOrder')).toEqual([['asc']])
  })

  it('accepts another single choice in place of list and cards', async () => {
    const trigger = mountMenu({
      canBulk: false,
      sortOptions: [],
      items: [],
      view: 'total',
      viewLabel: '查看方式',
      viewOptions: [{ value: 'total', label: '总用量' }, { value: 'service', label: '按服务' }],
    })
    await openMenu(trigger)
    expect(panel().querySelector('[role="group"]').getAttribute('aria-label')).toBe('查看方式')
    item('view-service').click()
    await flushPromises()
    expect(wrapper.emitted('update:view')).toEqual([['service']])
  })

  it('stays inside a phone viewport', async () => {
    const original = window.innerWidth
    window.innerWidth = 390
    try {
      const trigger = mountMenu()
      trigger.element.getBoundingClientRect = () => ({ left: 4, right: 44, top: 100, bottom: 140, width: 40, height: 40 })
      await openMenu(trigger)
      expect(Number.parseInt(panel().style.left, 10)).toBeGreaterThanOrEqual(8)
      expect(Number.parseInt(panel().style.maxHeight, 10)).toBeGreaterThan(0)
    } finally {
      window.innerWidth = original
    }
  })

  it('renders nothing without entries and no Chinese in English', async () => {
    wrapper = mount(ListMoreMenu)
    expect(wrapper.find('button').exists()).toBe(false)
    wrapper.unmount()

    setLocale('en-US', { persist: false })
    const trigger = mountMenu({ sortOrder: 'asc', sortOptions: [{ value: 'name', label: 'Name' }], items: [] })
    await openMenu(trigger)
    expect(trigger.attributes('aria-label')).toBe('More')
    expect(collectLeakedChinese(document.body)).toEqual([])
  })
})
