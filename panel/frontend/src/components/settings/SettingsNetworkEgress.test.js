// @vitest-environment jsdom

import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import SettingsNetworkEgress from './SettingsNetworkEgress.vue'

const egressState = vi.hoisted(() => ({
  data: null,
  isLoading: null,
  isError: null,
  error: null,
  isFetching: null,
  refetch: vi.fn(),
  createMutateAsync: vi.fn(),
  updateMutateAsync: vi.fn(),
  deleteMutate: vi.fn()
}))

vi.mock('../../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({
    data: egressState.data,
    isLoading: egressState.isLoading,
    isError: egressState.isError,
    error: egressState.error,
    isFetching: egressState.isFetching,
    refetch: egressState.refetch
  }),
  useCreateEgressProfile: () => ({
    isPending: ref(false),
    mutateAsync: egressState.createMutateAsync
  }),
  useUpdateEgressProfile: () => ({
    isPending: ref(false),
    mutateAsync: egressState.updateMutateAsync
  }),
  useDeleteEgressProfile: () => ({
    isPending: ref(false),
    mutate: egressState.deleteMutate
  })
}))

function mountEgress() {
  document.body.innerHTML = '<div id="app"></div>'
  return mount(SettingsNetworkEgress, {
    attachTo: document.getElementById('app'),
    global: {
      stubs: {
        EgressProfileForm: true
      }
    }
  })
}

describe('SettingsNetworkEgress', () => {
  beforeEach(() => {
    egressState.data = ref([])
    egressState.isLoading = ref(false)
    egressState.isError = ref(false)
    egressState.error = ref(null)
    egressState.isFetching = ref(false)
    egressState.refetch.mockReset()
    egressState.createMutateAsync.mockReset()
    egressState.updateMutateAsync.mockReset()
    egressState.deleteMutate.mockReset()
  })

  it('does not mount a duplicate OperationStatusList', () => {
    const wrapper = mountEgress()
    expect(wrapper.find('.operation-status-list').exists()).toBe(false)
  })

  it('shows SkeletonList while loading', () => {
    egressState.isLoading.value = true
    const wrapper = mountEgress()

    expect(wrapper.find('[data-testid="egress-loading"]').exists()).toBe(true)
    expect(wrapper.find('.spinner').exists()).toBe(false)
    expect(wrapper.find('.task-header__stats').exists()).toBe(false)
  })

  it('renders ErrorState with retry on API failure', async () => {
    egressState.isError.value = true
    egressState.error.value = new Error('egress api offline')

    const wrapper = mountEgress()
    const errorEl = wrapper.get('[data-testid="egress-error"]')

    expect(errorEl.attributes('role')).toBe('alert')
    expect(errorEl.text()).toContain('网络出口加载失败')
    expect(errorEl.text()).toContain('egress api offline')
    expect(wrapper.find('.task-header__stats').exists()).toBe(false)

    await errorEl.get('button').trigger('click')
    expect(egressState.refetch).toHaveBeenCalledTimes(1)
  })

  it('displays delete errors inline inside DeleteConfirmDialog and clears them on close', async () => {
    egressState.data.value = [
      { id: 7, name: '日本出口', type: 'socks5', enabled: true, description: '东京节点' }
    ]
    egressState.deleteMutate.mockImplementation((_id, options) => {
      options?.onError?.({ response: { data: { message: '该出口正被规则 #3 引用' } } })
    })

    const wrapper = mountEgress()
    await flushPromises()

    const deleteBtn = wrapper.findAll('button').find((btn) => btn.text().trim() === '删除')
    await deleteBtn.trigger('click')
    await flushPromises()

    const confirmBtn = document.body.querySelector('.delete-dialog__btn--confirm')
    expect(confirmBtn).toBeTruthy()
    confirmBtn.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    const dialogError = document.body.querySelector('.delete-dialog__error')
    expect(dialogError).toBeTruthy()
    expect(dialogError.textContent).toContain('该出口正被规则 #3 引用')

    const cancelBtn = document.body.querySelector('.delete-dialog__btn--cancel')
    cancelBtn.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()
    expect(document.body.querySelector('.delete-dialog')).toBeFalsy()

    await deleteBtn.trigger('click')
    await flushPromises()
    expect(document.body.querySelector('.delete-dialog__error')).toBeFalsy()
  })
})
