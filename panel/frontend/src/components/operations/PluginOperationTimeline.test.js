import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PluginOperationTimeline from './PluginOperationTimeline.vue'
import { setPanelTimeZone } from '../../utils/panelDateTime.js'

describe('PluginOperationTimeline', () => {
  afterEach(() => setPanelTimeZone('UTC'))

  it('renders lifecycle audit and Agent results through the redaction boundary', () => {
    const wrapper = mount(PluginOperationTimeline, {
      props: {
        agents: [{ id: 'edge', name: '边缘节点 A' }],
        operations: [{
          id: 'op-1',
          kind: 'rollback',
          status: 'failed',
          actor_id: 'admin',
          target_revision: 9,
          error: 'password=hunter2',
          agent_results: {
            edge: { state: 'failed', secret: 'raw-secret' },
            'control-plane': { state: 'succeeded' }
          }
        }]
      }
    })
    expect(wrapper.text()).toContain('回滚')
    expect(wrapper.text()).toContain('失败')
    expect(wrapper.text()).toContain('admin')
    expect(wrapper.text()).toContain('配置修订 9')
    expect(wrapper.text()).not.toContain('revision 9')
    const summary = wrapper.get('[data-test="plugin-operation-agent-summary"]')
    expect(summary.text()).toContain('共 2 个')
    expect(summary.text()).toContain('成功 1')
    expect(summary.text()).toContain('失败 1')
    expect(summary.text()).toContain('边缘节点 A · 失败')
    expect(summary.text()).toContain('控制面 · 成功')
    expect(wrapper.text()).not.toContain('hunter2')
    expect(wrapper.text()).not.toContain('raw-secret')
    expect(wrapper.text()).toContain('[REDACTED]')
  })

  it('filters operations by status and resets from empty filtered state', async () => {
    const operations = [
      { id: 'op-1', kind: 'configure', status: 'succeeded', actor_id: 'system', created_at: '2026-08-03T00:00:00Z' },
      { id: 'op-2', kind: 'upgrade', status: 'failed', actor_id: 'admin', created_at: '2026-08-02T00:00:00Z' },
      { id: 'op-3', kind: 'enable', status: 'running', actor_id: 'admin', created_at: '2026-08-01T00:00:00Z' }
    ]
    const wrapper = mount(PluginOperationTimeline, { props: { operations } })
    expect(wrapper.findAll('li')).toHaveLength(3)
    expect(wrapper.text()).toContain('系统')

    await wrapper.get('[data-testid="plugin-operation-filter-failed"]').trigger('click')
    expect(wrapper.findAll('li')).toHaveLength(1)
    expect(wrapper.text()).toContain('升级')

    await wrapper.get('[data-testid="plugin-operation-filter-in_progress"]').trigger('click')
    expect(wrapper.findAll('li')).toHaveLength(1)
    expect(wrapper.text()).toContain('启用')

    await wrapper.get('[data-testid="plugin-operation-filter-succeeded"]').trigger('click')
    expect(wrapper.findAll('li')).toHaveLength(1)
    expect(wrapper.text()).toContain('配置更新')

    await wrapper.get('[data-testid="plugin-operation-filter-all"]').trigger('click')
    expect(wrapper.findAll('li')).toHaveLength(3)
    expect(wrapper.find('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm').exists()).toBe(false)
  })

  it('shows a reset action when a status filter matches no operations', async () => {
    const wrapper = mount(PluginOperationTimeline, {
      props: {
        operations: [
          { id: 'op-1', kind: 'configure', status: 'succeeded', created_at: '2026-08-03T00:00:00Z' },
          { id: 'op-2', kind: 'upgrade', status: 'failed', created_at: '2026-08-02T00:00:00Z' }
        ]
      }
    })
    await wrapper.get('[data-testid="plugin-operation-filter-failed"]').trigger('click')
    expect(wrapper.findAll('li')).toHaveLength(1)
    // A reload can drop the last match while its filter is still on.
    await wrapper.setProps({ operations: [{ id: 'op-1', kind: 'configure', status: 'succeeded', created_at: '2026-08-03T00:00:00Z' }] })
    expect(wrapper.findAll('li')).toHaveLength(0)
    expect(wrapper.text()).toContain('当前筛选条件下暂无操作记录')
    await wrapper.get('[data-test="plugin-operation-filter-reset"]').trigger('click')
    expect(wrapper.findAll('li')).toHaveLength(1)
  })

  it('classifies superseded/runtime-failure/drained statuses accurately and resolves composite agentID/instanceID keys', async () => {
    const wrapper = mount(PluginOperationTimeline, {
      props: {
        agents: [
          { id: 'edge-a', name: '香港节点' },
          { id: 'edge-b', name: '东京节点' }
        ],
        operations: [
          { id: 'op-running', kind: 'enable', status: 'running', created_at: '2026-08-04T00:00:00Z' },
          {
            id: 'op-superseded',
            kind: 'upgrade',
            status: 'superseded',
            actor_id: 'admin',
            created_at: '2026-08-05T00:00:00Z',
            agent_results: {
              'edge-a/waf-a': { state: 'activation_failed' },
              'edge-b/waf-a': { state: 'prepare_failed' },
              'edge-c/waf-a': { state: 'crashed' },
              'edge-d/waf-a': { state: 'degraded' },
              'edge-e/waf-a': { state: 'superseded' },
              'control-plane/waf-a': { state: 'drained' }
            }
          }
        ]
      }
    })

    // Superseded operation must NOT appear under 进行中, and MUST appear under 失败.
    await wrapper.get('[data-testid="plugin-operation-filter-in_progress"]').trigger('click')
    expect(wrapper.findAll('li')).toHaveLength(1)
    expect(wrapper.get('li').text()).toContain('启用')

    await wrapper.get('[data-testid="plugin-operation-filter-failed"]').trigger('click')
    expect(wrapper.findAll('li')).toHaveLength(1)

    const summary = wrapper.get('[data-test="plugin-operation-agent-summary"]').text()
    expect(summary).toContain('共 6 个')
    expect(summary).toContain('成功 1')
    expect(summary).toContain('失败 5')
    expect(summary).not.toContain('进行中')
    expect(summary).toContain('香港节点（waf-a） · 激活失败')
    expect(summary).toContain('东京节点（waf-a） · 准备失败')
    expect(summary).toContain('edge-c（waf-a） · 已崩溃')
    expect(summary).toContain('edge-d（waf-a） · 已降级')
    expect(summary).toContain('edge-e（waf-a） · 已被替代')
    expect(summary).toContain('控制面（waf-a） · 已排空')
    expect(summary).not.toContain('activation_failed')
    expect(summary).not.toContain('prepare_failed')
  })

  it('finds older operations by node, operator, id and revision without matching a secret', async () => {
    const operations = Array.from({ length: 8 }, (_, index) => ({
      id: 'op-' + index,
      target_revision: index + 80,
      status: index ? 'succeeded' : 'failed',
      actor_id: index ? 'admin' : 'operator-zhang',
      agent_results: index ? {} : { 'hk-01/media': { state: 'failed', token: 'never-match' } }
    }))
    const wrapper = mount(PluginOperationTimeline, {
      props: { operations, agents: [{ id: 'hk-01', name: 'Edge East' }] }
    })
    const search = wrapper.get('input[type="search"]')
    for (const term of ['edge EAST', 'operator-zhang', 'op-0', '80', 'hk-01', 'media']) {
      await search.setValue(term)
      expect(wrapper.findAll('li')).toHaveLength(1)
      expect(wrapper.get('li').text()).toContain('operator-zhang')
    }
    await search.setValue('never-match')
    expect(wrapper.find('li').exists()).toBe(false)
    await wrapper.get('[data-test="plugin-operation-filter-reset"]').trigger('click')
    expect(search.element.value).toBe('')
    expect(wrapper.findAll('li')).toHaveLength(5)
  })

  it('shows only the five newest lifecycle operations', () => {
    const operations = Array.from({ length: 7 }, (_, index) => ({
      id: `op-${index + 1}`,
      kind: `kind-${index + 1}`,
      status: 'succeeded',
      created_at: `2026-08-${String(index + 1).padStart(2, '0')}T00:00:00Z`
    }))
    const wrapper = mount(PluginOperationTimeline, { props: { operations } })
    const items = wrapper.findAll('li')
    expect(items).toHaveLength(5)
    expect(items.map((item) => item.text())).toEqual([
      expect.stringContaining('kind-7'),
      expect.stringContaining('kind-6'),
      expect.stringContaining('kind-5'),
      expect.stringContaining('kind-4'),
      expect.stringContaining('kind-3')
    ])
    expect(wrapper.text()).not.toContain('kind-2')
  })

  it('expands and collapses older operations with the show-more entry', async () => {
    const operations = Array.from({ length: 7 }, (_, index) => ({
      id: `op-${index + 1}`,
      kind: `kind-${index + 1}`,
      status: 'succeeded',
      created_at: `2026-08-${String(index + 1).padStart(2, '0')}T00:00:00Z`
    }))
    const wrapper = mount(PluginOperationTimeline, { props: { operations } })
    const toggle = wrapper.get('[data-test="plugin-operation-toggle"]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.text()).toContain('还有 2 条')
    await toggle.trigger('click')
    expect(wrapper.findAll('li')).toHaveLength(7)
    expect(wrapper.text()).toContain('kind-2')
    expect(wrapper.get('[data-test="plugin-operation-toggle"]').attributes('aria-expanded')).toBe('true')
    await wrapper.get('[data-test="plugin-operation-toggle"]').trigger('click')
    expect(wrapper.findAll('li')).toHaveLength(5)
    expect(wrapper.text()).not.toContain('kind-2')
  })

  it('hides the show-more entry when all operations already fit', () => {
    const wrapper = mount(PluginOperationTimeline, {
      props: { operations: [{ id: 'op-1', kind: 'configure', status: 'succeeded', created_at: '2026-08-24T06:55:53Z' }] }
    })
    expect(wrapper.find('[data-test="plugin-operation-toggle"]').exists()).toBe(false)
  })

  it('formats operation times in the panel timezone after /info loads NRE_TIMEZONE', async () => {
    setPanelTimeZone('UTC')
    const wrapper = mount(PluginOperationTimeline, {
      props: {
        operations: [{ id: 'op-1', kind: 'configure', status: 'succeeded', created_at: '2026-08-24T06:55:53Z' }]
      }
    })
    expect(wrapper.get('time').text()).toBe('2026/08/24 06:55:53')
    setPanelTimeZone('Asia/Shanghai')
    await wrapper.vm.$nextTick()
    expect(wrapper.get('time').text()).toBe('2026/08/24 14:55:53')
    expect(wrapper.get('time').attributes('data-timezone')).toBe('Asia/Shanghai')
  })

  it('offers no filter for a single outcome and names failed nodes without opening details', () => {
    const wrapper = mount(PluginOperationTimeline, {
      props: {
        agents: [{ id: 'edge-a', name: 'Edge A' }, { id: 'edge-b', name: 'Edge B' }],
        operations: [{
          id: 'op-1', kind: 'upgrade', status: 'failed', created_at: '2026-08-03T00:00:00Z',
          agent_results: { 'edge-a': { state: 'failed' }, 'edge-b': { state: 'succeeded' } }
        }]
      }
    })
    expect(wrapper.find('[data-test="plugin-operation-filter"]').exists()).toBe(false)
    const open = wrapper.get('[data-test="plugin-operation-open-results"]').text()
    expect(open).toContain('Edge A · 失败')
    expect(open).not.toContain('Edge B')
  })
})
