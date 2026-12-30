import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import BaseSelect from './BaseSelect.vue'
import BaseModal from './BaseModal.vue'
import { resetModalStack } from '../../composables/useModalStack'
import { getSelectLabel, getSelectListbox, getSelectOptions, getSelectValue, selectOption } from '../../test/selectHelpers'

const OPTIONS = [
  { value: 'last_seen_at', label: '最后活跃' },
  { value: 'name', label: '名称' },
  { value: 'http_rules_count', label: 'HTTP 规则' }
]

let wrapper

function mountSelect(props = {}) {
  wrapper = mount(BaseSelect, {
    attachTo: document.body,
    props: { modelValue: 'last_seen_at', options: OPTIONS, ariaLabel: '排序字段', ...props }
  })
  return wrapper
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  resetModalStack()
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('BaseSelect', () => {
  it('matches typed prefixes, skips disabled choices and ignores composition keys', async () => {
    const w = mountSelect({
      options: [
        { value: 'bg', label: 'Bergen' },
        { value: 'bn', label: 'Berlin', disabled: true },
        { value: 'ba', label: 'Basel' },
        { value: 'bc', label: 'Barcelona' }
      ]
    })
    const trigger = w.get('button')
    await trigger.trigger('keydown', { key: 'b', isComposing: true })
    expect(getSelectListbox(trigger)).toBeNull()
    await trigger.trigger('keydown', { key: 'b' })
    const list = getSelectListbox(trigger)
    const active = () => document.getElementById(list.getAttribute('aria-activedescendant')).textContent.trim()
    expect(active()).toBe('Bergen')
    for (const key of ['b', 'a', 'r']) {
      list.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }))
      await nextTick()
      if (key === 'b') expect(active()).toBe('Basel')
    }
    expect(active()).toBe('Barcelona')
    list.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }))
    await nextTick()
    expect(document.activeElement).toBe(trigger.element)
    expect(w.emitted('update:modelValue')).toBeUndefined()
  })

  it('shows the selected label and picks an option with the mouse (teleported by default)', async () => {
    const w = mountSelect()
    const trigger = w.get('button[aria-haspopup="listbox"]')
    expect(trigger.text()).toBe('最后活跃')
    expect(trigger.attributes('aria-label')).toBe('排序字段 · 最后活跃')
    expect(trigger.attributes('aria-expanded')).toBe('false')

    await trigger.trigger('click')
    await nextTick()
    expect(trigger.attributes('aria-expanded')).toBe('true')

    const listbox = getSelectListbox(trigger)
    expect(listbox).not.toBeNull()
    expect(document.body.contains(listbox)).toBe(true)
    expect(w.element.contains(listbox)).toBe(false)
    expect(listbox.style.position).toBe('fixed')
    expect(listbox.style.zIndex).toContain('var(--z-popover')

    const options = Array.from(listbox.querySelectorAll('[role="option"]'))
    const selected = options.filter((option) => option.getAttribute('aria-selected') === 'true')
    expect(selected.map((option) => option.textContent.trim())).toEqual(['最后活跃'])

    options[1].click()
    await nextTick()
    expect(w.emitted('update:modelValue')).toEqual([['name']])
    await w.setProps({ modelValue: 'name' })
    expect(trigger.attributes('aria-label')).toBe('排序字段 · 名称')
    expect(document.body.querySelector('[role="listbox"]')).toBeNull()
  })

  it('supports keyboard selection starting from the current value', async () => {
    const w = mountSelect({ modelValue: 'name' })
    const trigger = w.get('button[aria-haspopup="listbox"]')

    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await nextTick()
    const list = getSelectListbox(trigger)
    const options = Array.from(list.querySelectorAll('[role="option"]'))
    expect(document.activeElement).toBe(list)
    expect(list.getAttribute('aria-activedescendant')).toBe(options[1].getAttribute('id'))

    list.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }))
    await nextTick()
    list.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }))
    await nextTick()
    expect(w.emitted('update:modelValue')).toEqual([['http_rules_count']])
    expect(document.activeElement).toBe(trigger.element)
  })

  it('closes without emitting on Escape or an outside click', async () => {
    const w = mountSelect()
    const trigger = w.get('button[aria-haspopup="listbox"]')

    await trigger.trigger('click')
    await nextTick()
    const list = getSelectListbox(trigger)
    list.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(document.body.querySelector('[role="listbox"]')).toBeNull()
    expect(document.activeElement).toBe(trigger.element)

    await trigger.trigger('click')
    await nextTick()
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await nextTick()
    expect(document.body.querySelector('[role="listbox"]')).toBeNull()
    expect(w.emitted('update:modelValue')).toBeUndefined()
  })

  it('supports form props, disabled options, inline teleport=false mode, and selectHelpers', async () => {
    const w = mountSelect({
      modelValue: 'a',
      id: 'proto-select',
      name: 'protocol',
      invalid: true,
      ariaDescribedby: 'proto-error',
      size: 'sm',
      variant: 'embedded',
      teleport: false,
      options: [
        { value: 'a', label: '选项 A' },
        { value: 'b', label: '选项 B（禁用）', disabled: true },
        { value: 'c', label: '选项 C' },
      ],
    })

    const trigger = w.get('#proto-select')
    expect(trigger.attributes('data-name')).toBe('protocol')
    expect(trigger.attributes('data-value')).toBe('a')
    expect(trigger.attributes('aria-invalid')).toBe('true')
    expect(trigger.attributes('aria-describedby')).toBe('proto-error')
    expect(w.classes()).toContain('base-select--sm')
    expect(w.classes()).toContain('base-select--embedded')
    expect(w.classes()).toContain('base-select--invalid')
    expect(getSelectValue(w, '#proto-select')).toBe('a')
    expect(getSelectLabel(w, '#proto-select')).toBe('选项 A')

    const options = await getSelectOptions(w, '#proto-select')
    expect(options[1].disabled).toBe(true)
    expect(w.find('[role="listbox"]').exists()).toBe(true)

    // Clicking disabled option does nothing.
    options[1].element.click()
    await nextTick()
    expect(w.emitted('update:modelValue')).toBeUndefined()
    expect(w.find('[role="listbox"]').exists()).toBe(true)

    // ArrowDown skips disabled option B and lands on C.
    const list = w.get('[role="listbox"]')
    await list.trigger('keydown', { key: 'ArrowDown' })
    expect(list.attributes('aria-activedescendant')).toBe(options[2].element.getAttribute('id'))

    await selectOption(w, '#proto-select', 'c')
    expect(w.emitted('update:modelValue')).toEqual([['c']])

    // Disabled select cannot open.
    await w.setProps({ disabled: true })
    await trigger.trigger('click')
    await nextTick()
    expect(w.find('[role="listbox"]').exists()).toBe(false)
  })

  it('stops Escape propagation inside BaseModal so closing the dropdown does not close the modal', async () => {
    const onModalUpdate = vi.fn()
    wrapper = mount({
      components: { BaseModal, BaseSelect },
      data: () => ({
        value: 'name',
        options: OPTIONS,
      }),
      methods: {
        onModalUpdate,
      },
      template: `
        <BaseModal :model-value="true" title="编辑规则" @update:model-value="onModalUpdate">
          <BaseSelect v-model="value" :options="options" name="sort" aria-label="排序字段" />
        </BaseModal>
      `,
    }, { attachTo: document.body })
    await nextTick()

    const trigger = document.body.querySelector('button[data-name="sort"]')
    trigger.click()
    await nextTick()

    const listbox = getSelectListbox(trigger)
    expect(listbox).not.toBeNull()

    listbox.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()

    expect(document.body.querySelector('[role="listbox"]')).toBeNull()
    expect(onModalUpdate).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(trigger)
  })
})
