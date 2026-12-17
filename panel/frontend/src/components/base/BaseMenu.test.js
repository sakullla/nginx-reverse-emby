import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import BaseMenu from './BaseMenu.vue'

const items = [
  { id: 'open', label: '打开' },
  { id: 'disable', label: '停用', disabled: true },
  { id: 'diagnose', label: '诊断' },
  { id: 'delete', label: '删除', danger: true, separatorBefore: true },
]

let wrapper
afterEach(() => {
  wrapper?.unmount()
  document.body.innerHTML = ''
})

function mountMenu() {
  wrapper = mount(BaseMenu, { attachTo: document.body, props: { items, label: '更多操作' } })
  return wrapper.get('.base-menu__trigger')
}

describe('BaseMenu', () => {
  it('opens from the keyboard, roves over enabled items and restores focus on Escape', async () => {
    const trigger = mountMenu()
    expect(trigger.attributes('aria-haspopup')).toBe('menu')
    trigger.element.focus()
    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await flushPromises()

    expect(trigger.attributes('aria-expanded')).toBe('true')
    const menu = wrapper.get('[role="menu"]')
    expect(trigger.attributes('aria-controls')).toBe(menu.attributes('id'))
    expect(document.activeElement.dataset.menuItem).toBe('open')

    await menu.trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement.dataset.menuItem).toBe('diagnose')
    await menu.trigger('keydown', { key: 'End' })
    expect(document.activeElement.dataset.menuItem).toBe('delete')
    await menu.trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement.dataset.menuItem).toBe('open')

    await menu.trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
  })

  it('emits the chosen item and ignores disabled ones', async () => {
    const trigger = mountMenu()
    await trigger.trigger('click')
    await flushPromises()
    await wrapper.get('[data-menu-item="disable"]').trigger('click')
    expect(wrapper.emitted('select')).toBeUndefined()
    await wrapper.get('[data-menu-item="delete"]').trigger('click')
    expect(wrapper.emitted('select')[0][0].id).toBe('delete')
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })

  it('opens on ArrowUp with the last item focused and closes on outside pointer', async () => {
    const trigger = mountMenu()
    await trigger.trigger('keydown', { key: 'ArrowUp' })
    await flushPromises()
    expect(document.activeElement.dataset.menuItem).toBe('delete')
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })
})
