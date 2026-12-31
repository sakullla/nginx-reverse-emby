import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const hooks = vi.hoisted(() => ({
  agentsData: { value: [] },
  namesIds: [],
  detailIds: [],
  detailQueries: []
}))
// Only the agents the operations target are looked up: names through
// /agents/options?ids= and applied revisions through GET /agents/{id}.
vi.mock('../../hooks/useAgentOptions', async () => {
  const { computed, unref } = await import('vue')
  return {
    useAgentOptionsByIds: (ids) => ({
      data: computed(() => {
        hooks.namesIds = [...unref(ids)]
        return { items: hooks.agentsData.value.filter((agent) => hooks.namesIds.includes(agent.id)) }
      })
    })
  }
})
vi.mock('@tanstack/vue-query', async () => {
  const { computed, unref } = await import('vue')
  return {
    useQueries: ({ queries }) => computed(() => {
      const list = unref(queries)
      hooks.detailIds = list.map((query) => query.queryKey[2])
      hooks.detailQueries = list
      return list.map((query) => ({ data: hooks.agentsData.value.find((agent) => agent.id === query.queryKey[2]) }))
    })
  }
})

import { recordAcceptedOperation, resetOperations, useOperationsStore } from '../../stores/operations'
import { resetModalStack } from '../../composables/useModalStack'
import OperationStatusList from './OperationStatusList.vue'

describe('OperationStatusList', () => {
  beforeEach(() => {
    resetOperations()
    resetModalStack()
    hooks.agentsData.value = []
    hooks.namesIds = []
    hooks.detailIds = []
    hooks.detailQueries = []
  })

  afterEach(() => {
    resetModalStack()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('keeps tracking a pending service while inline progress is visible and immediately shows failures', async () => {
    recordAcceptedOperation({ operation_id: 'publish', service_id: '11', agent_id: 'edge-one', apply_status: 'pending' })
    recordAcceptedOperation({ operation_id: 'unrelated', agent_id: 'edge-two', apply_status: 'pending' })
    const wrapper = mount(OperationStatusList, { props: { inlineServiceId: '11' } })
    expect(wrapper.text()).not.toContain('edge-one')
    expect(wrapper.text()).toContain('edge-two')
    recordAcceptedOperation({ operation_id: 'publish', apply_status: 'applying' })
    await nextTick()
    expect(wrapper.text()).not.toContain('edge-one')
    await wrapper.setProps({ inlineServiceId: '12' })
    expect(wrapper.text()).toContain('edge-one')
    await wrapper.setProps({ inlineServiceId: '11' })
    recordAcceptedOperation({ operation_id: 'publish', apply_status: 'failed', error_message: 'apply failed' })
    await nextTick()
    expect(wrapper.text()).toContain('edge-one')
    wrapper.unmount()
  })

  it('shows at most five operations while global tracking runs in the app shell', async () => {
    for (let index = 1; index <= 6; index += 1) {
      recordAcceptedOperation({
        operation_id: `op-${index}`,
        status_url: `/panel-api/operations/op-${index}`,
        apply_status: 'pending'
      })
    }

    const wrapper = mount(OperationStatusList)
    await nextTick()

    expect(wrapper.findAll('.operation-status')).toHaveLength(5)
    wrapper.unmount()
  })

  it('hides successfully completed operations but keeps failures actionable', async () => {
    recordAcceptedOperation({
      operation_id: 'op-drained',
      agent_id: 'edge-drained',
      apply_status: 'applied',
      agents: [{ agent_id: 'edge-drained', apply_status: 'applied', drain_status: 'drained' }]
    })
    recordAcceptedOperation({
      operation_id: 'op-failed',
      agent_id: 'edge-failed',
      apply_status: 'failed',
      error_message: 'apply failed'
    })
    recordAcceptedOperation({
      operation_id: 'op-pending',
      agent_id: 'edge-pending',
      status_url: '/panel-api/operations/op-pending',
      apply_status: 'pending'
    })

    const wrapper = mount(OperationStatusList)
    await nextTick()

    expect(wrapper.findAll('.operation-status')).toHaveLength(2)
    expect(wrapper.text()).toContain('edge-pending')
    expect(wrapper.text()).toContain('edge-failed')
    expect(wrapper.text()).not.toContain('edge-drained')
    wrapper.unmount()
  })

  it('shows the agent name in operation metadata and falls back to the id', async () => {
    hooks.agentsData.value = [{ id: 'opaque-agent-id', name: '新加坡节点' }]
    recordAcceptedOperation({
      operation_id: 'op-named',
      agent_id: 'opaque-agent-id',
      desired_revision: 390,
      apply_status: 'applying'
    })
    recordAcceptedOperation({
      operation_id: 'op-fallback',
      agent_id: 'unknown-agent-id',
      apply_status: 'pending'
    })

    const wrapper = mount(OperationStatusList)
    await nextTick()

    expect(wrapper.text()).toContain('新加坡节点')
    expect(wrapper.text()).not.toContain('opaque-agent-id')
    expect(wrapper.text()).toContain('unknown-agent-id')
    wrapper.unmount()
  })

  it('removes a cached failure after another client applies a newer revision', async () => {
    recordAcceptedOperation({ operation_id: 'old-failure', agent_id: 'local', desired_revision: 4, apply_status: 'failed' })
    recordAcceptedOperation({ operation_id: 'current-failure', agent_id: 'edge-a', desired_revision: 8, apply_status: 'failed' })
    hooks.agentsData.value = [
      { id: 'local', current_revision: 25, desired_revision: 25 },
      { id: 'edge-a', current_revision: 7, desired_revision: 9 }
    ]
    const wrapper = mount(OperationStatusList)
    await nextTick()
    expect(wrapper.findAll('.operation-status')).toHaveLength(1)
    expect(wrapper.text()).toContain('edge-a')
    expect(useOperationsStore().get('old-failure')).toBeNull()
    expect(JSON.parse(localStorage.getItem('nre.operations.v1')).map((item) => item.operation_id)).toEqual(['current-failure'])
    // No full agent list: only the operation targets were looked up.
    expect(hooks.namesIds).toEqual(['edge-a'])
    wrapper.unmount()
  })

  it('bounds revision lookups for restored multi-node failures and never polls them', async () => {
    // Many failed multi-node operations restored from localStorage.
    for (let index = 1; index <= 12; index += 1) {
      recordAcceptedOperation({
        operation_id: `op-fail-${index}`,
        apply_status: 'failed',
        desired_revision: 5,
        agents: Array.from({ length: 30 }, (_, n) => ({ agent_id: `edge-${index}-${n}`, apply_status: 'failed', desired_revision: 5 }))
      })
    }
    recordAcceptedOperation({ operation_id: 'op-small-fail', agent_id: 'edge-small', desired_revision: 3, apply_status: 'failed' })

    const wrapper = mount(OperationStatusList)
    await nextTick()

    // No per-node fan-out: at most four GET /agents/{id}, none polled.
    expect(hooks.detailIds.length).toBeLessThanOrEqual(4)
    expect(hooks.detailIds).toEqual(['edge-small'])
    expect(hooks.detailQueries.every((query) => query.refetchInterval === false)).toBe(true)
    // Names only for the shown banners, in one ids lookup.
    expect(wrapper.findAll('.operation-status')).toHaveLength(5)
    wrapper.unmount()
  })

  it('polls only the targets of unfinished operations', async () => {
    recordAcceptedOperation({ operation_id: 'op-run', agent_id: 'edge-run', status_url: '/panel-api/operations/op-run', desired_revision: 9, apply_status: 'applying' })
    recordAcceptedOperation({ operation_id: 'op-old', agent_id: 'edge-old', desired_revision: 4, apply_status: 'failed' })

    const wrapper = mount(OperationStatusList)
    await nextTick()

    const byId = Object.fromEntries(hooks.detailQueries.map((query) => [query.queryKey[2], query.refetchInterval]))
    expect(byId).toEqual({ 'edge-run': 10_000, 'edge-old': false })
    wrapper.unmount()
  })

  it('sends no agent request when no operation is stored', async () => {
    const wrapper = mount(OperationStatusList)
    await nextTick()
    expect(hooks.detailIds).toEqual([])
    expect(hooks.namesIds).toEqual([])
    expect(wrapper.find('.operation-list').exists()).toBe(false)
    wrapper.unmount()
  })

  it('only renders operations for the selected agent', async () => {
    recordAcceptedOperation({
      operation_id: 'op-edge-a',
      agent_id: 'edge-a',
      apply_status: 'applying'
    })
    recordAcceptedOperation({
      operation_id: 'op-edge-b',
      agent_id: 'edge-b',
      apply_status: 'pending'
    })

    const wrapper = mount(OperationStatusList, { props: { agentId: 'edge-a' } })
    await nextTick()

    expect(wrapper.text()).toContain('edge-a')
    expect(wrapper.text()).not.toContain('edge-b')
    wrapper.unmount()
  })

  it('hides a completed apply banner while continuing to track its drain', async () => {
    recordAcceptedOperation({
      operation_id: 'op-draining',
      status_url: '/panel-api/operations/op-draining',
      agent_id: 'edge-a',
      apply_status: 'applied',
      completed_at: '2026-07-23T00:12:15Z',
      agents: [{ agent_id: 'edge-a', apply_status: 'applied', drain_status: 'draining' }]
    })

    const wrapper = mount(OperationStatusList)
    await nextTick()

    expect(wrapper.find('.operation-status').exists()).toBe(false)
    wrapper.unmount()
  })

  it('sends a progress banner dismissal through the operation store', async () => {
    recordAcceptedOperation({
      operation_id: 'op-dismiss',
      status_url: '/panel-api/operations/op-dismiss',
      agent_id: 'edge-test-1',
      desired_revision: 8,
      apply_status: 'applying'
    })
    const dismiss = vi.spyOn(useOperationsStore(), 'dismiss').mockResolvedValue({
      operation_id: 'op-dismiss', completed_at: '2026-07-25T02:00:00Z'
    })
    const wrapper = mount(OperationStatusList)

    await wrapper.find('[data-action="dismiss"]').trigger('click')

    expect(dismiss).toHaveBeenCalledWith('op-dismiss')
    dismiss.mockRestore()
    wrapper.unmount()
  })

  it('uses ConfirmDialog instead of window.confirm for retry and rollback without raw revision copy', async () => {
    hooks.agentsData.value = [{ id: 'edge-hk', name: '香港节点' }]
    recordAcceptedOperation({
      operation_id: 'op-failed',
      agent_id: 'edge-hk',
      desired_revision: 42,
      apply_status: 'failed',
      error_message: 'reload failed',
      agents: [{
        agent_id: 'edge-hk',
        apply_status: 'failed',
        desired_revision: 42,
        error_message: 'reload failed'
      }]
    })

    const nativeConfirm = vi.spyOn(window, 'confirm')
    const retrySpy = vi.spyOn(useOperationsStore(), 'retry').mockResolvedValue({})
    const rollbackSpy = vi.spyOn(useOperationsStore(), 'rollback').mockResolvedValue({})

    const wrapper = mount(OperationStatusList, { attachTo: document.body })
    await nextTick()

    // Click Retry -> opens in-app alertdialog
    await wrapper.find('.operation-status__btn--solid').trigger('click')
    await nextTick()
    expect(nativeConfirm).not.toHaveBeenCalled()

    const retryDialog = document.body.querySelector('[data-test="operation-confirm-dialog"] [role="alertdialog"]')
    expect(retryDialog).not.toBeNull()
    expect(retryDialog.textContent).toContain('确认重试配置下发')
    expect(retryDialog.textContent).toContain('香港节点')
    expect(retryDialog.textContent).not.toMatch(/revision/i)

    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await nextTick()
    await Promise.resolve()
    expect(retrySpy).toHaveBeenCalledWith('op-failed', 'edge-hk')

    // Click Rollback -> opens danger alertdialog and surfaces errors inline
    rollbackSpy.mockRejectedValueOnce(new Error('回滚接口超时'))
    const rollbackBtn = wrapper.findAll('.operation-status__btn').find((btn) => btn.text().includes('回滚'))
    await rollbackBtn.trigger('click')
    await nextTick()
    expect(nativeConfirm).not.toHaveBeenCalled()

    const rollbackDialog = document.body.querySelector('[data-test="operation-confirm-dialog"] [role="alertdialog"]')
    expect(rollbackDialog).not.toBeNull()
    expect(rollbackDialog.textContent).toContain('确认回滚到上次可用配置')
    expect(rollbackDialog.textContent).not.toMatch(/revision/i)

    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await nextTick()
    await Promise.resolve()
    await nextTick()

    expect(rollbackSpy).toHaveBeenCalledWith('op-failed', 'edge-hk')
    expect(document.body.querySelector('.confirm-dialog__error')?.textContent).toContain('回滚接口超时')
    // Banner remains actionable after error
    expect(wrapper.find('.operation-status').exists()).toBe(true)

    wrapper.unmount()
  })
})
