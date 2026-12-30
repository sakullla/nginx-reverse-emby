import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import TrafficCalibrateModal from './TrafficCalibrateModal.vue'
import { getSelectValue, selectOption } from '../../test/selectHelpers'

vi.mock('../base/BaseModal.vue', () => ({
  default: {
    name: 'BaseModal',
    props: ['modelValue', 'title', 'size'],
    emits: ['update:modelValue'],
    template: '<div v-if="modelValue" class="modal-stub"><div class="modal-title">{{ title }}</div><slot /></div>'
  }
}))

describe('TrafficCalibrateModal', () => {
  const mounted = []

  function mountModal(props) {
    const wrapper = mount(TrafficCalibrateModal, { props })
    mounted.push(wrapper)
    return wrapper
  }

  afterEach(() => {
    while (mounted.length) {
      mounted.pop().unmount()
    }
    document.body.innerHTML = ''
  })

  it('renders when visible is true without native select controls', async () => {
    const wrapper = mountModal({
      visible: true,
      agentId: 'edge-1',
      currentUsedBytes: 1073741824,
      cycleStart: '2026-05-01T00:00:00Z',
      cycleEnd: '2026-06-01T00:00:00Z'
    })
    expect(wrapper.find('.traffic-calibrate-modal').exists()).toBe(true)
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.text()).toContain('校准当前周期已用流量')
    expect(wrapper.text()).toContain('2026/5/1')
  })

  it('emits confirm with parsed bytes on submit', async () => {
    const wrapper = mountModal({
      visible: true,
      agentId: 'edge-1',
      currentUsedBytes: 1073741824,
      cycleStart: '2026-05-01T00:00:00Z',
      cycleEnd: '2026-06-01T00:00:00Z'
    })
    const input = wrapper.find('.traffic-calibrate-modal__input')
    await input.setValue('1.5')
    await selectOption(wrapper, '.traffic-calibrate-modal__unit', 'GiB')
    await wrapper.find('.traffic-calibrate-modal__confirm').trigger('click')
    await nextTick()
    expect(wrapper.emitted('confirm')).toHaveLength(1)
    expect(wrapper.emitted('confirm')[0]).toEqual([1610612736])
  })

  it('defaults the unit select to GiB and applies it to bare numeric values', async () => {
    const wrapper = mountModal({
      visible: true,
      agentId: 'edge-1',
      currentUsedBytes: 0,
      cycleStart: '2026-05-01T00:00:00Z',
      cycleEnd: '2026-06-01T00:00:00Z'
    })
    expect(getSelectValue(wrapper, '.traffic-calibrate-modal__unit')).toBe('GiB')

    const input = wrapper.find('.traffic-calibrate-modal__input')
    await input.setValue('1.5')
    await wrapper.find('.traffic-calibrate-modal__confirm').trigger('click')
    await nextTick()
    expect(wrapper.emitted('confirm')).toHaveLength(1)
    expect(wrapper.emitted('confirm')[0]).toEqual([1610612736])
  })

  it('treats bare numeric values as bytes when the unit select is B', async () => {
    const wrapper = mountModal({
      visible: true,
      agentId: 'edge-1',
      currentUsedBytes: 0,
      cycleStart: '2026-05-01T00:00:00Z',
      cycleEnd: '2026-06-01T00:00:00Z'
    })
    await selectOption(wrapper, '.traffic-calibrate-modal__unit', 'B')
    const input = wrapper.find('.traffic-calibrate-modal__input')
    await input.setValue('1610612736')
    await wrapper.find('.traffic-calibrate-modal__confirm').trigger('click')
    await nextTick()
    expect(wrapper.emitted('confirm')).toHaveLength(1)
    expect(wrapper.emitted('confirm')[0]).toEqual([1610612736])
  })

  it('keeps invalid and unsafe quantities editable without sending a calibration', async () => {
    const wrapper = mountModal({ visible: true, agentId: 'edge-1' })
    const input = wrapper.get('.traffic-calibrate-modal__input')
    for (const value of ['', '-2', 'x', '0.1 B', '9999999999999 TiB']) {
      await input.setValue(value)
      await wrapper.get('.traffic-calibrate-modal__confirm').trigger('click')
      expect(input.attributes('aria-invalid')).toBe('true')
      expect(wrapper.get('[role="alert"]').text()).toContain('非负')
    }
    expect(wrapper.emitted('confirm')).toBeUndefined()
    await input.setValue('1.5 KiB')
    await input.trigger('keydown.enter')
    expect(wrapper.emitted('confirm')).toEqual([[1536]])
    expect(wrapper.emitted('update:visible')).toBeUndefined()
    await wrapper.setProps({ saving: true })
    await input.trigger('keydown.enter')
    expect(wrapper.emitted('confirm')).toHaveLength(1)
    await wrapper.setProps({ saving: false, visible: false })
    await wrapper.setProps({ visible: true })
    expect(wrapper.get('.traffic-calibrate-modal__input').element.value).toBe('')
  })

  it('emits update:visible false on cancel', async () => {
    const wrapper = mountModal({
      visible: true,
      agentId: 'edge-1',
      currentUsedBytes: 0,
      cycleStart: '',
      cycleEnd: ''
    })
    await wrapper.find('.traffic-calibrate-modal__cancel').trigger('click')
    await nextTick()
    expect(wrapper.emitted('update:visible')).toHaveLength(1)
    expect(wrapper.emitted('update:visible')[0]).toEqual([false])
  })
})
