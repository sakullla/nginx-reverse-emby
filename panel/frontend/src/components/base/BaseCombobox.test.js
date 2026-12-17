import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import BaseCombobox from './BaseCombobox.vue'

const options = [
  { value: 'local', label: '本机', description: 'local' },
  { value: 'edge-1', label: 'edge-1 香港' },
  { value: 'edge-2', label: 'edge-2 东京', disabled: true },
  { value: 'edge-3', label: 'edge-3 新加坡' },
]

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
})

function mountCombobox(props = {}) {
  wrapper = mount(BaseCombobox, {
    attachTo: document.body,
    props: {
      modelValue: '',
      options,
      ariaLabel: '入口节点',
      'onUpdate:modelValue': (value) => wrapper.setProps({ modelValue: value }),
      ...props,
    },
  })
  return wrapper.get('input[role="combobox"]')
}

const listbox = () => document.body.querySelector('[role="listbox"]')
const visibleOptions = () => [...listbox().querySelectorAll('[role="option"]')].map((el) => el.textContent.trim())

describe('BaseCombobox', () => {
  it('filters options while typing and selects the active option with the keyboard', async () => {
    const input = mountCombobox()
    expect(input.attributes('aria-expanded')).toBe('false')
    expect(input.attributes('aria-controls')).toBe(listbox().id)

    await input.setValue('edge')
    expect(input.attributes('aria-expanded')).toBe('true')
    expect(visibleOptions().map((text) => text.split(' ')[0])).toEqual(['edge-1', 'edge-2', 'edge-3'])
    const activeId = input.attributes('aria-activedescendant')
    expect(document.getElementById(activeId).getAttribute('data-value')).toBe('edge-1')

    await input.trigger('keydown', { key: 'ArrowDown' })
    // edge-2 is disabled and skipped
    expect(document.getElementById(input.attributes('aria-activedescendant')).getAttribute('data-value')).toBe('edge-3')
    await input.trigger('keydown', { key: 'Enter' })

    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['edge-3'])
    expect(input.attributes('aria-expanded')).toBe('false')
    expect(input.element.value).toBe('edge-3 新加坡')
  })

  it('restores the selected label on Escape and blur when free text is not allowed', async () => {
    const input = mountCombobox({ modelValue: 'local' })
    expect(input.element.value).toBe('本机')
    await input.setValue('zzz')
    expect(document.body.querySelector('.base-combobox__empty').textContent).toBe('没有匹配项')
    await input.trigger('keydown', { key: 'Escape' })
    expect(input.attributes('aria-expanded')).toBe('false')
    expect(input.element.value).toBe('本机')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it('emits typed text immediately in free-text mode and offers a clear button', async () => {
    const input = mountCombobox({ allowCustom: true, clearable: true })
    await input.setValue('10.0.0.9')
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['10.0.0.9'])
    await nextTick()
    await wrapper.get('button[aria-label="清除"]').trigger('click')
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([''])
  })

  it('selects an option by pointer', async () => {
    const input = mountCombobox()
    await input.trigger('click')
    listbox().querySelector('[data-value="edge-1"]').click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['edge-1'])
    expect(wrapper.emitted('select')[0][0].value).toBe('edge-1')
  })
})
