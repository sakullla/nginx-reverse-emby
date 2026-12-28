import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import FieldHint from './FieldHint.vue'

// Hand-written form markup, as used by forms that do not build on BaseField.
const Form = {
  components: { FieldHint },
  data: () => ({ error: false }),
  template: `
    <form>
      <div class="field">
        <input id="domain" aria-describedby="domain-hint" />
        <FieldHint id="domain-hint" text="通配符域名需要 DNS-01" :show="error" />
      </div>
      <button type="button" class="save">保存</button>
    </form>`,
}

let wrapper
beforeEach(() => {
  vi.useFakeTimers()
  wrapper = mount(Form, { attachTo: document.body })
})
afterEach(() => {
  wrapper.unmount()
  vi.useRealTimers()
})

const hint = () => wrapper.get('[data-testid="field-hint"]')
const pointer = (type, target) => target.dispatchEvent(new Event(type, { bubbles: true }))

describe('FieldHint', () => {
  it('follows focus inside its parent element and stays referenced while hidden', async () => {
    const input = wrapper.get('input')
    const target = document.getElementById(input.attributes('aria-describedby'))
    expect(target.textContent).toBe('通配符域名需要 DNS-01')
    expect(hint().isVisible()).toBe(false)
    input.element.focus()
    await nextTick()
    expect(hint().isVisible()).toBe(true)
    wrapper.get('.save').element.focus()
    await nextTick()
    expect(hint().isVisible()).toBe(false)
    expect(document.getElementById('domain-hint')).toBe(target)
  })

  it('stays visible while `show` is set', async () => {
    await wrapper.setData({ error: true })
    expect(hint().isVisible()).toBe(true)
    wrapper.get('input').element.focus()
    wrapper.get('input').element.blur()
    await nextTick()
    expect(hint().isVisible()).toBe(true)
  })

  it('does not collapse under a pressed pointer, so a click below the field still lands', async () => {
    const save = wrapper.get('.save').element
    wrapper.get('input').element.focus()
    await nextTick()
    pointer('pointerdown', save)
    save.focus()
    await nextTick()
    expect(hint().isVisible()).toBe(true)
    pointer('pointerup', save)
    await nextTick()
    expect(hint().isVisible()).toBe(true)
    vi.runAllTimers()
    await nextTick()
    expect(hint().isVisible()).toBe(false)
  })

  it('keeps the hint when the pointer is released back inside the field', async () => {
    const input = wrapper.get('input').element
    input.focus()
    await nextTick()
    pointer('pointerdown', input)
    pointer('pointerup', input)
    vi.runAllTimers()
    await nextTick()
    expect(hint().isVisible()).toBe(true)
  })

  it('waits for the click before it opens, so the first press on a control lands', async () => {
    const input = wrapper.get('input').element
    pointer('pointerdown', input)
    input.focus()
    await nextTick()
    expect(hint().isVisible()).toBe(false)
    pointer('pointerup', input)
    pointer('click', input)
    await nextTick()
    expect(hint().isVisible()).toBe(false)
    vi.advanceTimersByTime(0)
    await nextTick()
    expect(hint().isVisible()).toBe(true)
  })

  it('does not move the page between pointerup and click on touch, where focus moves late', async () => {
    const input = wrapper.get('input').element
    const save = wrapper.get('.save').element
    pointer('pointerdown', input)
    pointer('pointerup', input)
    vi.advanceTimersByTime(50)
    input.focus()
    await nextTick()
    expect(hint().isVisible()).toBe(false)
    pointer('click', input)
    vi.advanceTimersByTime(0)
    await nextTick()
    expect(hint().isVisible()).toBe(true)

    pointer('pointerdown', save)
    pointer('pointerup', save)
    vi.advanceTimersByTime(50)
    save.focus()
    await nextTick()
    expect(hint().isVisible()).toBe(true)
    pointer('click', save)
    vi.advanceTimersByTime(0)
    await nextTick()
    expect(hint().isVisible()).toBe(false)
  })

  it('stays as it is while the option list of the field is open', async () => {
    const input = wrapper.get('input').element
    const list = document.body.appendChild(document.createElement('ul'))
    list.tabIndex = -1
    input.setAttribute('aria-haspopup', 'listbox')
    input.focus()
    await nextTick()
    expect(hint().isVisible()).toBe(true)

    // Pressing the trigger again opens the list, which takes the focus.
    pointer('pointerdown', input)
    pointer('pointerup', input)
    pointer('click', input)
    input.setAttribute('aria-expanded', 'true')
    list.focus()
    vi.runAllTimers()
    await nextTick()
    expect(hint().isVisible()).toBe(true)

    // Tabbing on from the list closes it and leaves the field.
    input.setAttribute('aria-expanded', 'false')
    wrapper.get('.save').element.focus()
    vi.runAllTimers()
    await nextTick()
    expect(hint().isVisible()).toBe(false)
    list.remove()
  })

  it('still opens when a press ends without a click', async () => {
    const input = wrapper.get('input').element
    pointer('pointerdown', input)
    input.focus()
    pointer('pointerup', document.body)
    vi.runAllTimers()
    await nextTick()
    expect(hint().isVisible()).toBe(true)
  })

  it('removes its document listeners with the field', async () => {
    const remove = vi.spyOn(document, 'removeEventListener')
    wrapper.get('input').element.focus()
    wrapper.unmount()
    expect(remove.mock.calls.map(([type]) => type)).toEqual(expect.arrayContaining(['pointerdown', 'pointerup', 'pointercancel']))
    remove.mockRestore()
    wrapper = mount(Form, { attachTo: document.body })
  })
})
