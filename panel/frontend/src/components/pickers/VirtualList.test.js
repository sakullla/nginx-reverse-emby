import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { h, nextTick } from 'vue'
import VirtualList from './VirtualList.vue'

const ITEMS = Array.from({ length: 5000 }, (_, index) => ({ id: `row-${index}`, label: `Row ${index}` }))

let wrapper

function mountList(props = {}) {
  wrapper = mount(VirtualList, {
    attachTo: document.body,
    props: { items: ITEMS, itemHeight: 40, height: 320, overscan: 4, itemKey: 'id', ...props },
    slots: {
      default: ({ item, index }) => h('div', { class: 'row', 'data-index': index }, item.label)
    }
  })
  return wrapper
}

function renderedIndexes() {
  return wrapper.findAll('.row').map((row) => Number(row.attributes('data-index')))
}

async function scrollTo(top) {
  const viewport = wrapper.element
  viewport.scrollTop = top
  await wrapper.trigger('scroll')
  await nextTick()
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
})

describe('VirtualList', () => {
  it('renders only the viewport window plus overscan for 5000 items', () => {
    mountList()
    const indexes = renderedIndexes()
    // 320 / 40 = 8 visible rows + 4 overscan below (none above at the top).
    expect(indexes.length).toBe(12)
    expect(indexes[0]).toBe(0)
    expect(wrapper.element.style.height).toBe('320px')
    expect(wrapper.find('.virtual-list__spacer').element.style.height).toBe(`${5000 * 40}px`)
  })

  it('moves the window with the scroll position and keeps the DOM bounded', async () => {
    mountList()
    await scrollTo(40 * 2500)
    const indexes = renderedIndexes()
    expect(indexes.length).toBeLessThanOrEqual(8 + 2 * 4)
    expect(indexes[0]).toBe(2500 - 4)
    expect(indexes).toContain(2500)
    expect(wrapper.find('.virtual-list__window').element.style.transform).toBe(`translateY(${(2500 - 4) * 40}px)`)
  })

  it('emits reach-end near the bottom only', async () => {
    mountList({ endThreshold: 5 })
    await nextTick()
    expect(wrapper.emitted('reach-end')).toBeUndefined()
    await scrollTo(40 * 4996 - 320)
    expect(wrapper.emitted('reach-end')).toBeTruthy()
  })

  it('asks for more when the list is too short to scroll', async () => {
    mountList({ items: ITEMS.slice(0, 3) })
    await nextTick()
    expect(wrapper.emitted('reach-end')).toBeTruthy()
    expect(wrapper.element.style.height).toBe('120px')
  })

  it('scrolls the active index into view by the minimum distance', async () => {
    mountList()
    await wrapper.setProps({ activeIndex: 20 })
    // Row 20 bottom edge (840) aligned with the viewport bottom: 840 - 320.
    expect(wrapper.element.scrollTop).toBe(520)
    expect(renderedIndexes()).toContain(20)

    await wrapper.setProps({ activeIndex: 5 })
    expect(wrapper.element.scrollTop).toBe(200)

    await wrapper.setProps({ activeIndex: 4999 })
    expect(wrapper.element.scrollTop).toBe(5000 * 40 - 320)
    expect(renderedIndexes()).toContain(4999)
  })

  it('clamps the scroll position when the list shrinks', async () => {
    mountList()
    await scrollTo(40 * 3000)
    await wrapper.setProps({ items: ITEMS.slice(0, 10) })
    await nextTick()
    expect(wrapper.element.scrollTop).toBe(10 * 40 - 320)
    expect(renderedIndexes()).toEqual([0, 1, 2, 3, 4, 5, 6, 7, 8, 9])
  })
})
