import { describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import BaseActionMenu from './BaseActionMenu.vue'

const items = [
  { id: 'edit', label: '编辑' },
  { id: 'copy', label: '复制', disabled: true },
  { id: 'delete', label: '删除', tone: 'danger' }
]

function panelItems() {
  return Array.from(document.querySelectorAll('.base-action-menu__item'))
}

// openMenu awaits two nextTicks (position + paint passes) before focusing
async function openMenu(wrapper) {
  await wrapper.get('.base-action-menu__trigger').trigger('click')
  await nextTick()
  await nextTick()
}

async function keydownOn(el, key) {
  el.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }))
  await nextTick()
}

describe('BaseActionMenu keyboard support', () => {
  it('ignores a queued scroll from before opening and closes when the trigger moves', async () => {
    const host = document.createElement('div')
    document.body.appendChild(host)
    const wrapper = mount(BaseActionMenu, { props: { items }, attachTo: host })
    const trigger = wrapper.get('.base-action-menu__trigger')
    let top = 200
    trigger.element.getBoundingClientRect = () => ({ top, bottom: top + 32, left: 50, right: 82, height: 32 })
    await openMenu(wrapper)
    host.dispatchEvent(new Event('scroll'))
    await nextTick()
    expect(document.activeElement).toBe(panelItems()[0])
    top = 180
    host.dispatchEvent(new Event('scroll'))
    await nextTick()
    expect(trigger.attributes('aria-expanded')).toBe('false')
    wrapper.unmount()
    host.remove()
  })

  it('opens with the trigger, focuses the first enabled item and supports arrow keys', async () => {
    const wrapper = mount(BaseActionMenu, { props: { items }, attachTo: document.body })
    const trigger = wrapper.get('.base-action-menu__trigger')
    expect(trigger.attributes('aria-haspopup')).toBe('menu')
    expect(trigger.attributes('aria-expanded')).toBe('false')

    await openMenu(wrapper)
    expect(trigger.attributes('aria-expanded')).toBe('true')
    const menuItems = panelItems()
    expect(menuItems).toHaveLength(3)
    expect(document.activeElement).toBe(menuItems[0])

    await keydownOn(menuItems[0], 'ArrowDown')
    expect(document.activeElement).toBe(menuItems[2])

    await keydownOn(menuItems[2], 'ArrowDown')
    expect(document.activeElement).toBe(menuItems[0])

    await keydownOn(menuItems[0], 'End')
    expect(document.activeElement).toBe(menuItems[2])

    wrapper.unmount()
  })

  it('Escape closes the menu and returns focus to the trigger', async () => {
    const wrapper = mount(BaseActionMenu, { props: { items }, attachTo: document.body })
    const trigger = wrapper.get('.base-action-menu__trigger')
    await openMenu(wrapper)
    expect(document.activeElement).toBe(panelItems()[0])

    await keydownOn(panelItems()[0], 'Escape')
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(trigger.element)

    wrapper.unmount()
  })

  it('localizes the trigger title and accessible name (no Chinese in English mode)', () => {
    setLocale('en-US', { persist: false })
    try {
      const wrapper = mount(BaseActionMenu, { props: { items }, attachTo: document.body })
      const trigger = wrapper.get('.base-action-menu__trigger')
      expect(trigger.attributes('title')).toBe('More actions')
      expect(trigger.attributes('aria-label')).toBe('More actions')
      wrapper.unmount()
    } finally {
      setLocale('zh-CN', { persist: false })
    }
    const zh = mount(BaseActionMenu, { props: { items }, attachTo: document.body })
    expect(zh.get('.base-action-menu__trigger').attributes('aria-label')).toBe('更多操作')
    zh.unmount()
  })

  it('accepts an explicit trigger label', () => {
    const wrapper = mount(BaseActionMenu, { props: { items, label: 'Row actions' }, attachTo: document.body })
    expect(wrapper.get('.base-action-menu__trigger').attributes('aria-label')).toBe('Row actions')
    wrapper.unmount()
  })
})
