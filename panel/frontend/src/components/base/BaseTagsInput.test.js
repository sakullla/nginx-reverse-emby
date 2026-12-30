import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import BaseTagsInput from './BaseTagsInput.vue'

let wrapper

function start(modelValue = []) {
  wrapper = mount(BaseTagsInput, {
    attachTo: document.body,
    props: {
      modelValue,
      'onUpdate:modelValue': (value) => wrapper.setProps({ modelValue: value })
    }
  })
  return wrapper.get('input')
}

afterEach(() => wrapper.unmount())

describe('BaseTagsInput', () => {
  it('includes the last tag on save before blur and supports comma-separated paste without changing existing labels', async () => {
    const input = start(['team,one'])
    await input.setValue('edge，hk, edge')
    await input.setValue('test ')
    expect(wrapper.props('modelValue')).toEqual(['team,one', 'edge', 'hk', 'test'])
    await input.trigger('blur')
    expect(input.element.value).toBe('')
    expect(wrapper.findAll('[data-testid="tag-chip"]')).toHaveLength(4)
    await wrapper.get('button').trigger('click')
    expect(wrapper.props('modelValue')).toEqual(['edge', 'hk', 'test'])
    expect(document.activeElement).toBe(input.element)
  })

  it('preserves pasted lines and replaces the current selection before deduplicating', async () => {
    const input = start(['lab'])
    await input.setValue('eu-west')
    input.element.setSelectionRange(3, 7)
    await input.trigger('paste', { clipboardData: { getData: () => 'east\r\nlab\nParis，edge' } })
    expect(wrapper.props('modelValue')).toEqual(['lab', 'eu-east', 'Paris', 'edge'])
    expect(input.element.value).toBe('')
  })

  it('does not consume IME composition keys as tag shortcuts', async () => {
    const input = start()
    input.element.value = 'bj'
    await input.trigger('input', { isComposing: true })
    await input.trigger('keydown', { key: 'Enter', isComposing: true })
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    input.element.value = '北京'
    await input.trigger('compositionend')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.props('modelValue')).toEqual(['北京'])
    await input.trigger('keydown', { key: 'Backspace', isComposing: true })
    expect(wrapper.props('modelValue')).toEqual(['北京'])
    await input.trigger('keydown', { key: 'Backspace' })
    expect(wrapper.props('modelValue')).toEqual([])
  })

  it('keeps service string values compatible and resets the draft when the parent changes records', async () => {
    const input = start('edge, hk')
    await input.setValue('local')
    expect(wrapper.props('modelValue')).toBe('edge, hk, local')
    await wrapper.setProps({ modelValue: 'prod' })
    expect(input.element.value).toBe('')
    await input.setValue('api')
    await input.trigger('keydown', { key: ',' })
    expect(wrapper.props('modelValue')).toBe('prod, api')
  })
})
