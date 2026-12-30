import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { computed, nextTick, ref } from 'vue'
import TrafficTrendModal from './TrafficTrendModal.vue'

const trafficTrendCalls = []

vi.mock('../../hooks/useTraffic.js', () => ({
  useTrafficTrend: vi.fn((agentId, params) => {
    const query = { data: ref([]), isLoading: ref(false), isError: ref(false), refetch: vi.fn() }
    trafficTrendCalls.push({ agentId, params, ...query })
    return query
  })
}))

vi.mock('./TrafficTrendChart.vue', () => ({
  default: {
    name: 'TrafficTrendChart',
    props: ['points', 'prevPoints'],
    template: '<div class="chart-stub"></div>'
  }
}))

vi.mock('../base/BaseModal.vue', () => ({
  default: {
    name: 'BaseModal',
    props: ['modelValue', 'title', 'size'],
    emits: ['update:modelValue'],
    template: '<div v-if="modelValue" class="modal-stub"><slot /></div>'
  }
}))

describe('TrafficTrendModal', () => {
  it('does not enable previous-period traffic query without a complete range', async () => {
    trafficTrendCalls.length = 0
    const wrapper = mount(TrafficTrendModal, {
      props: {
        visible: true,
        agentId: 'edge-1',
        scopeType: 'http_rule',
        scopeId: '7',
        scopeLabel: 'Rule 7'
      }
    })

    const previousCall = trafficTrendCalls[1]
    expect(computed(() => previousCall.agentId.value).value).toBeNull()

    await wrapper.find('.traffic-trend-modal__compare input').setValue(true)
    await nextTick()
    expect(computed(() => previousCall.agentId.value).value).toBeNull()

    const inputs = wrapper.findAll('.traffic-trend-modal__date-input')
    await inputs[0].setValue('2026-05-04')
    await inputs[1].setValue('2026-05-10')
    await nextTick()

    expect(computed(() => previousCall.agentId.value).value).toBe('edge-1')
    expect(computed(() => previousCall.params.value.from).value).toBe('2026-04-27T00:00:00.000Z')
    expect(wrapper.text()).toContain('2026-04-27')

    await inputs[1].setValue('2026-05-01')
    expect(wrapper.get('[role="alert"]').text()).toContain('结束日期')
    expect(trafficTrendCalls[0].agentId.value).toBeNull()
    expect(previousCall.agentId.value).toBeNull()
    await wrapper.get('[data-testid="trend-last-7"]').trigger('click')
    expect(previousCall.agentId.value).toBe('edge-1')
    const start = Date.parse(trafficTrendCalls[0].params.value.from)
    const end = Date.parse(trafficTrendCalls[0].params.value.to)
    expect(end - start + 1).toBe(7 * 86400000)
    await wrapper.get('[data-testid="trend-reset"]').trigger('click')
    expect(trafficTrendCalls[0].params.value.from).toBeUndefined()
    expect(previousCall.agentId.value).toBeNull()
    wrapper.unmount()
  })

  it('retries failed comparisons independently and keeps the primary series available', async () => {
    trafficTrendCalls.length = 0
    const wrapper = mount(TrafficTrendModal, {
      props: { visible: true, agentId: 'edge-2', scopeType: 'service', scopeId: '3' }
    })
    const [current, previous] = trafficTrendCalls
    current.data.value = [{ bucket_start: '2026-05-01T00:00:00Z', accounted_bytes: 1024 }]
    await wrapper.get('[data-testid="trend-last-30"]').trigger('click')
    await wrapper.get('.traffic-trend-modal__compare input').setValue(true)
    previous.isError.value = true
    await nextTick()
    expect(wrapper.text()).toContain('1.00 KiB')
    await wrapper.get('[data-testid="trend-previous-error"] button').trigger('click')
    expect(previous.refetch).toHaveBeenCalledOnce()
    expect(current.refetch).not.toHaveBeenCalled()

    previous.isError.value = false
    current.isError.value = true
    await nextTick()
    expect(wrapper.find('.traffic-trend-modal__stats').exists()).toBe(false)
    await wrapper.get('[data-testid="trend-current-error"] button').trigger('click')
    expect(current.refetch).toHaveBeenCalledOnce()
    expect(previous.refetch).toHaveBeenCalledOnce()
    wrapper.unmount()
  })
})
