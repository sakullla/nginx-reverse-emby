import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import ResourcePicker from './ResourcePicker.vue'
import { recentStorageKey, resetRecentPicksCache } from './recentPicks.js'
import { resetPickerStack } from './pickerStack.js'

function makeItems(count, offset = 0) {
  return Array.from({ length: count }, (_, index) => ({ id: `n-${offset + index}`, name: `Node ${offset + index}` }))
}

let wrapper

function mountPicker(props = {}) {
  wrapper = mount(ResourcePicker, {
    attachTo: document.body,
    props: {
      kind: 'test',
      items: makeItems(10),
      total: 10,
      'onUpdate:modelValue': (value) => wrapper.setProps({ modelValue: value }),
      ...props
    }
  })
  return wrapper
}

const panel = () => document.body.querySelector('.resource-picker__panel')
const search = () => document.body.querySelector('.resource-picker__search-input')
const list = () => document.body.querySelector('[role="listbox"]')
const options = () => Array.from(document.body.querySelectorAll('[role="option"]'))
const optionByKey = (key) => document.body.querySelector(`[role="option"][data-key="${key}"]:not([data-pinned])`)

async function openPicker() {
  await wrapper.get('.resource-picker__trigger').trigger('click')
  await nextTick()
  await nextTick()
}

async function key(name, target = search()) {
  target.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true }))
  await nextTick()
  await nextTick()
}

function activeKey() {
  const id = search().getAttribute('aria-activedescendant')
  return id ? document.getElementById(id)?.getAttribute('data-key') : null
}

beforeEach(() => {
  localStorage.clear()
  resetRecentPicksCache()
  resetPickerStack()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('ResourcePicker single mode', () => {
  it('returns focus and keeps selected rows when Done closes the multi-select sheet', async () => {
    mountPicker({ multiple: true, modelValue: [], sheetBreakpoint: 2000, total: 2, items: makeItems(2) })
    await openPicker()
    optionByKey('n-1').click()
    await nextTick()
    expect(panel().querySelector('.resource-picker__footer')).toBeNull()
    panel().querySelector('.resource-picker__done').click()
    await nextTick()
    expect(panel()).toBeNull()
    expect(wrapper.props('modelValue')).toEqual(['n-1'])
    expect(document.activeElement).toBe(wrapper.get('.resource-picker__trigger').element)
  })

  it('opens a listbox popover, selects one item, closes and remembers it as recent', async () => {
    mountPicker({ modelValue: '' })
    const trigger = wrapper.get('.resource-picker__trigger')
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(trigger.text()).toContain('请选择')
    expect(panel()).toBeNull()

    await openPicker()
    expect(trigger.attributes('aria-expanded')).toBe('true')
    expect(search().getAttribute('role')).toBe('combobox')
    expect(search().getAttribute('aria-controls')).toBe(list().id)
    expect(document.activeElement).toBe(search())
    expect(options().length).toBe(10)

    optionByKey('n-3').click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['n-3'])
    expect(wrapper.emitted('change').at(-1)[0]).toMatchObject({ id: 'n-3' })
    expect(panel()).toBeNull()
    expect(wrapper.get('.resource-picker__trigger').text()).toContain('Node 3')
    expect(JSON.parse(localStorage.getItem(recentStorageKey('test')))).toEqual(['n-3'])
  })

  it('clears the single value to emptyValue', async () => {
    mountPicker({ modelValue: 'n-1', emptyValue: '' })
    await wrapper.get('.resource-picker__clear').trigger('click')
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([''])
  })

  it('shows the selected label from knownItems before the list is loaded', () => {
    mountPicker({ modelValue: 'x-9', items: [], total: 0, knownItems: [{ id: 'x-9', name: 'Tokyo edge' }] })
    expect(wrapper.get('.resource-picker__trigger').text()).toContain('Tokyo edge')
  })
})

describe('ResourcePicker multi mode', () => {
  it('toggles items without closing and collapses chips to +N', async () => {
    mountPicker({ multiple: true, modelValue: [], maxChips: 2 })
    await openPicker()
    expect(list().getAttribute('aria-multiselectable')).toBe('true')

    optionByKey('n-1').click()
    await nextTick()
    optionByKey('n-2').click()
    await nextTick()
    optionByKey('n-4').click()
    await nextTick()
    expect(panel()).not.toBeNull()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([['n-1', 'n-2', 'n-4']])
    expect(optionByKey('n-2').getAttribute('aria-selected')).toBe('true')

    const chips = wrapper.findAll('.resource-picker__chip')
    expect(chips.map((chip) => chip.text())).toEqual(['Node 1', 'Node 2', '+1'])

    optionByKey('n-2').click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([['n-1', 'n-4']])

    document.body.querySelector('[data-action="clear"]').click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([[]])
  })

  it('selects all matching ids through fetchAllIds and keeps existing picks', async () => {
    const fetchAllIds = vi.fn().mockResolvedValue({ ids: ['n-1', 'm-1', 'm-2'], total: 3, truncated: false })
    mountPicker({ multiple: true, modelValue: ['k-0', 'n-1'], total: 4321, fetchAllIds })
    await openPicker()
    const button = document.body.querySelector('[data-action="select-all-matching"]')
    expect(button.textContent).toContain('全选当前筛选结果 (4321)')
    button.click()
    await flushPromises()
    expect(fetchAllIds).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([['k-0', 'n-1', 'm-1', 'm-2']])

    // Esc still closes while focus sits on a panel button.
    const clear = document.body.querySelector('[data-action="clear"]')
    clear.focus()
    await key('Escape', clear)
    expect(panel()).toBeNull()
    expect(document.activeElement).toBe(wrapper.get('.resource-picker__trigger').element)
  })

  it('reports a truncated or failed select-all', async () => {
    const fetchAllIds = vi.fn()
      .mockResolvedValueOnce({ ids: ['a', 'b'], total: 20000, truncated: true })
      .mockRejectedValueOnce(new Error('boom'))
    mountPicker({ multiple: true, modelValue: [], total: 20000, fetchAllIds })
    await openPicker()
    document.body.querySelector('[data-action="select-all-matching"]').click()
    await flushPromises()
    expect(document.body.querySelector('.resource-picker__notice').textContent).toContain('仅选择了前 2 项')
    document.body.querySelector('[data-action="select-all-matching"]').click()
    await flushPromises()
    expect(document.body.querySelector('.resource-picker__notice--error').textContent).toContain('全选失败')
  })
})

describe('ResourcePicker keyboard and ARIA', () => {
  const disabledReason = (item) => (item.id === 'n-1' ? 'offline' : '')

  it('supports arrows, Home/End, Enter and Esc and skips disabled options', async () => {
    mountPicker({ modelValue: '', disabledReason })
    const trigger = wrapper.get('.resource-picker__trigger')
    await key('ArrowDown', trigger.element)
    expect(panel()).not.toBeNull()
    expect(document.activeElement).toBe(search())
    expect(activeKey()).toBe('n-0')

    await key('ArrowDown')
    expect(activeKey()).toBe('n-2')
    await key('ArrowUp')
    expect(activeKey()).toBe('n-0')
    await key('End')
    expect(activeKey()).toBe('n-9')
    await key('Home')
    expect(activeKey()).toBe('n-0')

    const active = document.getElementById(search().getAttribute('aria-activedescendant'))
    expect(active.classList.contains('resource-picker__option--active')).toBe(true)

    await key('ArrowDown')
    await key('Enter')
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['n-2'])
    expect(panel()).toBeNull()
    expect(document.activeElement).toBe(trigger.element)

    await key('ArrowDown', trigger.element)
    expect(panel()).not.toBeNull()
    expect(activeKey()).toBe('n-2')
    await key('Escape')
    expect(panel()).toBeNull()
    expect(document.activeElement).toBe(trigger.element)
    expect(wrapper.emitted('update:modelValue').length).toBe(1)
  })

  it('opens with type-ahead into the search', async () => {
    mountPicker({ modelValue: '' })
    await key('e', wrapper.get('.resource-picker__trigger').element)
    expect(panel()).not.toBeNull()
    expect(search().value).toBe('e')
    expect(wrapper.emitted('update:search').at(-1)).toEqual(['e'])
  })

  it('marks disabled options with a reason and ignores clicks on them', async () => {
    mountPicker({ modelValue: '', disabledReason })
    await openPicker()
    const disabled = optionByKey('n-1')
    expect(disabled.getAttribute('aria-disabled')).toBe('true')
    expect(disabled.getAttribute('title')).toBe('offline')
    expect(disabled.textContent).toContain('offline')
    disabled.click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    expect(panel()).not.toBeNull()
  })

  it('closes on an outside mousedown without stealing focus', async () => {
    const outside = document.createElement('button')
    document.body.appendChild(outside)
    mountPicker({ modelValue: '' })
    await openPicker()
    outside.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await nextTick()
    expect(panel()).toBeNull()
    expect(wrapper.emitted('close')).toBeTruthy()
  })
})

describe('ResourcePicker data states', () => {
  it('does not send partial input or pick the previous option while composing text', async () => {
    mountPicker()
    await openPicker()
    const input = search()
    input.dispatchEvent(new Event('compositionstart'))
    input.value = 'bei'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, isComposing: true }))
    expect(wrapper.emitted('update:search')).toBeUndefined()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    input.value = '北'
    input.dispatchEvent(new Event('compositionend'))
    await nextTick()
    expect(wrapper.emitted('update:search')).toEqual([['北']])
    expect(panel()).not.toBeNull()
  })

  it.each(['clear', 'close', 'search'])('discards a slow select-all response after %s', async (action) => {
    let resolve
    mountPicker({
      modelValue: ['n-1'],
      multiple: true,
      fetchAllIds: () => new Promise(done => { resolve = done })
    })
    await openPicker()
    panel().querySelector('[data-action=select-all-matching]').click()
    if (action === 'clear') panel().querySelector('[data-action=clear]').click()
    if (action === 'close') await key('Escape')
    if (action === 'search') {
      search().value = 'n-2'
      search().dispatchEvent(new Event('input', { bubbles: true }))
    }
    resolve({ ids: ['n-2', 'n-3'] })
    await flushPromises()
    expect(wrapper.emitted('update:modelValue')).toEqual(action === 'clear' ? [[[]]] : undefined)
  })

  it('shows loading, empty and error states with retry', async () => {
    mountPicker({ items: [], total: 0, loading: true })
    await openPicker()
    expect(document.body.querySelector('.resource-picker__state[role="status"]')).not.toBeNull()

    await wrapper.setProps({ loading: false })
    expect(document.body.querySelector('.resource-picker__state').textContent).toContain('没有匹配的结果')

    await wrapper.setProps({ error: new Error('network down') })
    const alert = document.body.querySelector('[role="alert"]')
    expect(alert.textContent).toContain('加载失败')
    expect(alert.textContent).toContain('network down')
    alert.querySelector('[data-action="retry"]').click()
    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('offers retry in the footer when a later page fails', async () => {
    mountPicker({ items: makeItems(50), total: 120, hasMore: true, error: new Error('page 2 failed') })
    await openPicker()
    expect(options().length).toBeGreaterThan(0)
    document.body.querySelector('.resource-picker__footer [data-action="retry"]').click()
    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('emits search and filter updates for the server-side query', async () => {
    const filterGroups = [{ key: 'status', label: 'Status', options: [{ value: 'all', label: '全部' }, { value: 'online', label: '在线' }] }]
    mountPicker({ filterGroups, filters: { status: 'all' } })
    await openPicker()
    const input = search()
    input.value = 'tok'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(wrapper.emitted('update:search').at(-1)).toEqual(['tok'])

    const chip = document.body.querySelector('[data-filter="status:online"]')
    expect(chip.getAttribute('aria-pressed')).toBe('false')
    chip.click()
    expect(wrapper.emitted('update:filters').at(-1)).toEqual([{ status: 'online' }])

    await wrapper.setProps({ filters: { status: 'online' } })
    expect(document.body.querySelector('[data-filter="status:online"]').getAttribute('aria-pressed')).toBe('true')
  })
})

describe('ResourcePicker at scale', () => {
  it('keeps the rendered option count bounded with 5000 items and loads more near the end', async () => {
    mountPicker({ items: makeItems(5000), total: 6000, hasMore: true, multiple: true, modelValue: [] })
    await openPicker()
    expect(options().length).toBeLessThanOrEqual(Math.ceil(320 / 48) + 2 * 6)
    expect(wrapper.emitted('load-more')).toBeUndefined()

    const viewport = list()
    viewport.scrollTop = 5000 * 48 - 320
    viewport.dispatchEvent(new Event('scroll'))
    await nextTick()
    expect(options().length).toBeLessThanOrEqual(Math.ceil(320 / 48) + 2 * 6)
    expect(optionByKey('n-4999')).not.toBeNull()
    expect(wrapper.emitted('load-more')).toHaveLength(1)

    // A pending page does not ask again; End on the last loaded row does once it settles.
    await wrapper.setProps({ loadingMore: true })
    viewport.dispatchEvent(new Event('scroll'))
    expect(wrapper.emitted('load-more')).toHaveLength(1)
    expect(document.body.querySelector('.resource-picker__footer').textContent).toContain('正在加载更多')
    await wrapper.setProps({ loadingMore: false })
    await key('End')
    expect(activeKey()).toBe('n-4999')
    expect(wrapper.emitted('load-more').length).toBeGreaterThanOrEqual(2)
  })

  it('renders the selected option in view when keyboard navigation jumps far', async () => {
    mountPicker({ items: makeItems(5000), total: 5000, modelValue: 'n-2500' })
    await openPicker()
    expect(activeKey()).toBe('n-2500')
    expect(optionByKey('n-2500')).not.toBeNull()
  })
})

describe('ResourcePicker recent items', () => {
  it('pins recent picks while the search and filters are at their defaults', async () => {
    localStorage.setItem(recentStorageKey('test'), JSON.stringify(['n-7', 'gone']))
    mountPicker({ modelValue: '' })
    await openPicker()
    const pinned = document.body.querySelectorAll('[role="option"][data-pinned="true"]')
    expect(pinned).toHaveLength(1)
    expect(pinned[0].getAttribute('data-key')).toBe('n-7')
    expect(document.body.querySelector('.resource-picker__group-label').textContent).toContain('最近使用')

    const input = search()
    input.value = 'x'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(document.body.querySelectorAll('[data-pinned="true"]')).toHaveLength(0)
  })

  it('keeps at most 8 recent picks, newest first', async () => {
    mountPicker({ multiple: true, modelValue: [] })
    await openPicker()
    for (let index = 0; index < 10; index += 1) {
      optionByKey(`n-${index}`)?.click()
      await nextTick()
    }
    const stored = JSON.parse(localStorage.getItem(recentStorageKey('test')))
    expect(stored).toHaveLength(8)
    expect(stored[0]).toBe('n-9')
  })
})

describe('ResourcePicker bottom sheet', () => {
  let width
  beforeEach(() => {
    width = window.innerWidth
  })
  afterEach(() => {
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: width })
  })

  it('becomes a bottom sheet below 640px', async () => {
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 390 })
    mountPicker({ modelValue: '' })
    await openPicker()
    expect(panel().classList.contains('resource-picker__panel--sheet')).toBe(true)
    expect(document.body.querySelector('.resource-picker__backdrop')).not.toBeNull()
  })

  it('keeps a live search above a soft keyboard and releases viewport listeners on close', async () => {
    const viewport = Object.assign(new EventTarget(), { height: 780, scale: 1, offsetTop: 0 })
    const remove = vi.spyOn(viewport, 'removeEventListener')
    vi.stubGlobal('visualViewport', viewport)
    try {
      Object.defineProperty(window, 'innerWidth', { configurable: true, value: 390 })
      mountPicker()
      await openPicker()
      viewport.height = 335
      viewport.offsetTop = 22
      viewport.dispatchEvent(new Event('resize'))
      await nextTick()
      expect(parseFloat(panel().style.bottom)).toBe(window.innerHeight - 357)
      expect(parseFloat(panel().style.maxHeight)).toBeLessThanOrEqual(335)
      expect(document.activeElement).toBe(search())
      await key('Escape')
      expect(remove).toHaveBeenCalledWith('resize', expect.any(Function))
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('stays a popover at desktop widths', async () => {
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1360 })
    mountPicker({ modelValue: '' })
    await openPicker()
    expect(panel().classList.contains('resource-picker__panel--sheet')).toBe(false)
    expect(panel().style.position).toBe('fixed')
  })
})

describe('ResourcePicker panel keyboard reach', () => {
  const filterGroups = [{ key: 'status', label: 'Status', options: [{ value: 'all', label: '全部' }, { value: 'online', label: '在线' }] }]

  // Vue drops a bubbling event stamped in the same millisecond its listener was
  // attached, so let the clock move past the panel opening before pressing Tab.
  async function tab(shift = false) {
    const before = Date.now()
    await vi.waitUntil(() => Date.now() > before, { interval: 1 })
    const target = document.activeElement
    const event = new KeyboardEvent('keydown', { key: 'Tab', shiftKey: shift, bubbles: true, cancelable: true })
    target.dispatchEvent(event)
    await nextTick()
    return event
  }

  it('keeps Tab inside the open panel so filters, select all and clear are reachable', async () => {
    const documentKeys = vi.fn()
    document.addEventListener('keydown', documentKeys)
    const fetchAllIds = vi.fn().mockResolvedValue({ ids: ['n-1'], total: 1, truncated: false })
    mountPicker({ multiple: true, modelValue: ['n-0'], filterGroups, filters: { status: 'all' }, fetchAllIds })
    await openPicker()
    expect(document.activeElement).toBe(search())

    const event = await tab()
    expect(event.defaultPrevented).toBe(true)
    expect(panel()).not.toBeNull()
    expect(document.activeElement.getAttribute('data-filter')).toBe('status:all')
    await tab()
    expect(document.activeElement.getAttribute('data-filter')).toBe('status:online')
    document.activeElement.click()
    expect(wrapper.emitted('update:filters').at(-1)).toEqual([{ status: 'online' }])
    await tab()
    expect(document.activeElement.getAttribute('data-action')).toBe('select-all-matching')
    await tab()
    expect(document.activeElement.getAttribute('data-action')).toBe('clear')
    // Wraps back to the search, and Shift+Tab wraps the other way.
    await tab()
    expect(document.activeElement).toBe(search())
    await tab(true)
    expect(document.activeElement.getAttribute('data-action')).toBe('clear')
    // An enclosing drawer's document-level Tab trap never sees these keys.
    expect(documentKeys.mock.calls.filter(([e]) => e.key === 'Tab')).toHaveLength(0)
    document.removeEventListener('keydown', documentKeys)

    await key('Escape', document.activeElement)
    expect(panel()).toBeNull()
    expect(document.activeElement).toBe(wrapper.get('.resource-picker__trigger').element)
  })

  it('reaches the retry button of the error state from the keyboard', async () => {
    mountPicker({ items: [], total: 0, error: new Error('down') })
    await openPicker()
    await tab()
    expect(document.activeElement.getAttribute('data-action')).toBe('retry')
    document.activeElement.click()
    expect(wrapper.emitted('retry')).toHaveLength(1)
    expect(panel()).not.toBeNull()
  })
})

describe('ResourcePicker removable chips', () => {
  const removeButtons = () => wrapper.findAll('.resource-picker__chip-remove')

  it('removes a single chip by click or Backspace and keeps focus in the chip row', async () => {
    mountPicker({ multiple: true, modelValue: ['n-1', 'n-2', 'n-3', 'n-4'], maxChips: 3, ariaLabel: '节点' })
    expect(removeButtons()).toHaveLength(3)
    expect(removeButtons()[1].attributes('aria-label')).toBe('移除 Node 2')
    expect(wrapper.get('.resource-picker__trigger').attributes('aria-label')).toBe('节点: 已选 4 项')
    expect(wrapper.get('.resource-picker__chip--more').text()).toBe('+1')

    await removeButtons()[1].trigger('click')
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([['n-1', 'n-3', 'n-4']])
    expect(panel()).toBeNull()
    await nextTick()
    expect(document.activeElement).toBe(removeButtons()[1].element)
    expect(document.activeElement.getAttribute('data-remove-key')).toBe('n-3')

    await removeButtons()[0].trigger('keydown', { key: 'Backspace' })
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([['n-3', 'n-4']])
  })

  it('moves focus to the trigger when the last chip goes, and offers no remove when disabled', async () => {
    mountPicker({ multiple: true, modelValue: ['n-1'] })
    await removeButtons()[0].trigger('click')
    await nextTick()
    await nextTick()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([[]])
    expect(document.activeElement).toBe(wrapper.get('.resource-picker__trigger').element)

    await wrapper.setProps({ modelValue: ['n-1', 'n-2'], disabled: true })
    expect(wrapper.findAll('.resource-picker__chip').length).toBe(2)
    expect(removeButtons()).toHaveLength(0)
  })

  it('opens from a click on the chip area', async () => {
    mountPicker({ multiple: true, modelValue: ['n-1'] })
    await wrapper.get('.resource-picker__chip-label').trigger('click')
    await nextTick()
    expect(panel()).not.toBeNull()
  })
})

describe('ResourcePicker scope and counts', () => {
  it('drops recent picks outside the fixed scope through recentFilter', async () => {
    localStorage.setItem(recentStorageKey('test'), JSON.stringify(['n-2', 'n-3']))
    mountPicker({ recentFilter: (item) => item.id !== 'n-2' })
    await openPicker()
    const pinned = Array.from(document.body.querySelectorAll('[data-pinned="true"]')).map((row) => row.getAttribute('data-key'))
    expect(pinned).toEqual(['n-3'])
  })

  it('labels select all with selectAllCount and hides it at zero', async () => {
    mountPicker({ multiple: true, modelValue: [], total: 120, selectAllCount: 96, fetchAllIds: vi.fn() })
    await openPicker()
    expect(document.body.querySelector('[data-action="select-all-matching"]').textContent).toContain('(96)')
    await wrapper.setProps({ selectAllCount: 0 })
    expect(document.body.querySelector('[data-action="select-all-matching"]')).toBeNull()
  })
})

describe('ResourcePicker layering and scroll', () => {
  it('repositions on page scroll but not on scrolls inside its own list', async () => {
    mountPicker({ items: makeItems(500), total: 500 })
    const rect = vi.spyOn(wrapper.element, 'getBoundingClientRect')
    await openPicker()
    const calls = rect.mock.calls.length
    const style = panel().getAttribute('style')
    list().scrollTop = 960
    list().dispatchEvent(new Event('scroll'))
    await nextTick()
    expect(rect.mock.calls.length).toBe(calls)
    expect(panel().getAttribute('style')).toBe(style)
    document.dispatchEvent(new Event('scroll'))
    expect(rect.mock.calls.length).toBe(calls + 1)
  })

  it('puts the bottom sheet in the popover layer, above stacked modals', async () => {
    const width = window.innerWidth
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 390 })
    try {
      mountPicker({ modelValue: '' })
      await openPicker()
      expect(panel().style.zIndex).toBe('calc(var(--z-popover) + 1)')
      expect(document.body.querySelector('.resource-picker__backdrop').style.zIndex).toBe('var(--z-popover)')
    } finally {
      Object.defineProperty(window, 'innerWidth', { configurable: true, value: width })
    }
  })
})
