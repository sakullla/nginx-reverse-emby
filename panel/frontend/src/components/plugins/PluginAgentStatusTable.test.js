// @vitest-environment jsdom

import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { countPluginNodes } from './pluginAgentStatus'
import PluginAgentStatusTable from './PluginAgentStatusTable.vue'
import { chooseMenuAction } from './pluginTestHelpers.js'
import { setPanelTimeZone } from '../../utils/panelDateTime.js'

describe('PluginAgentStatusTable', () => {
  afterEach(() => setPanelTimeZone('UTC'))

  it('does not count expired heartbeats or unknown connectivity as a ready deployment', () => {
    const statuses = [
      { instance_id: 'pro', agent_id: 'east', runtime_state: 'active', connection_status: 'offline' },
      { instance_id: 'pro', agent_id: 'west', runtime_state: 'active', connection_status: 'unknown' },
      { instance_id: 'pro', agent_id: 'north', runtime_state: 'active', connection_status: 'online' }
    ]
    expect(countPluginNodes(statuses)).toMatchObject({ total: 3, ready: 1, waiting: 1, abnormal: 1 })
    const latest = new Map([['east', { status: 'online' }], ['north', { status: 'offline' }]])
    expect(countPluginNodes(statuses, latest).issues).toEqual([statuses[2]])
  })

  it('shows the agent name instead of the raw id when a matching agent is provided', () => {
    const wrapper = mount(PluginAgentStatusTable, {
      props: {
        agents: [{ id: 'a4ae8a0d7d39f1f94d0dd862196784a8', name: 'nosla-hk' }],
        statuses: [{
          face_id: 'agent-execution', instance_id: 'waf-a', agent_id: 'a4ae8a0d7d39f1f94d0dd862196784a8', target_scope: 'active', runtime_state: 'active',
          operation_kind: 'configure', operation_status: 'succeeded'
        }]
      }
    })
    expect(wrapper.text()).toContain('nosla-hk')
    expect(wrapper.find('.agent-status__name').text()).not.toContain('a4ae8a0d7d39f1f94d0dd862196784a8')
  })

  it('formats the last report time in the panel timezone', () => {
    setPanelTimeZone('Asia/Shanghai')
    const wrapper = mount(PluginAgentStatusTable, {
      props: {
        agents: [{ id: 'edge-a', name: 'zouter-hk' }],
        statuses: [{
          face_id: 'agent-execution', instance_id: 'docker-app-default', agent_id: 'edge-a', target_scope: 'active',
          runtime_state: 'active', reported_at: '2026-08-24T12:06:27.499614715Z'
        }]
      }
    })
    expect(wrapper.text()).toContain('2026/08/24 20:06:27')
    expect(wrapper.text()).not.toContain('2026-08-24T12:06:27')
  })

  it('re-renders the last report time after /info applies NRE_TIMEZONE', async () => {
    setPanelTimeZone('UTC')
    const wrapper = mount(PluginAgentStatusTable, {
      props: {
        agents: [{ id: 'edge-a', name: 'zouter-hk' }],
        statuses: [{
          face_id: 'agent-execution', instance_id: 'docker-app-default', agent_id: 'edge-a', target_scope: 'active',
          runtime_state: 'active', reported_at: '2026-08-24T12:06:27.499614715Z'
        }]
      }
    })
    expect(wrapper.text()).toContain('2026/08/24 12:06:27')
    setPanelTimeZone('Asia/Shanghai')
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toContain('2026/08/24 20:06:27')
    expect(wrapper.get('dd[data-timezone]').attributes('data-timezone')).toBe('Asia/Shanghai')
  })

  it('shows per-Agent runtime, budget and crash state without credential material', () => {
    const wrapper = mount(PluginAgentStatusTable, {
      props: {
        statuses: [{
          face_id: 'agent-execution', instance_id: 'waf-a', agent_id: 'edge-a', target_scope: 'active', runtime_state: 'degraded',
          operation_kind: 'configure', operation_status: 'failed', desired_revision: 8, current_revision: 7,
          generation_id: 'generation-edge-a-8',
          runtime_error_code: 'budget_exceeded', last_apply_message: 'authorization=raw-token',
          runtime_budget: { memory_bytes: 1024 }, runtime_details: { crash_count: 2, token: 'runtime-token', restart_count: 3 }
        }]
      }
    })
    expect(wrapper.text()).toMatch(/edge-a|执行降级|budget_exceeded|崩溃与重试/)
    expect(wrapper.text()).toContain('generation-edge-a-8')
    expect(wrapper.text()).toContain('运行时世代')
    expect(wrapper.text()).toContain('配置修订')
    expect(wrapper.text()).toContain('当前生效')
    expect(wrapper.text()).toContain('配置更新 · 失败')
    expect(wrapper.text()).toContain('同步或启动失败')
    // The reason and its code are readable without opening the details.
    const problem = wrapper.get('[data-test="plugin-agent-problem"]')
    expect(problem.attributes('role')).toBe('alert')
    expect(problem.text()).toContain('budget_exceeded')
    const summary = wrapper.get('[data-test="plugin-agent-runtime-summary"]')
    expect(summary.text()).toContain('内存预算1.0 KiB')
    expect(summary.text()).toContain('崩溃次数2 次')
    expect(summary.text()).toContain('重启次数3 次')
    expect(summary.text()).not.toContain('runtime-token')
    expect(wrapper.text()).not.toContain('raw-token')
    expect(wrapper.text()).not.toContain('runtime-token')
    expect(wrapper.text()).toContain('[REDACTED]')
  })

  it('offers an explicit revision retry only for actionable failed targets', async () => {
    const wrapper = mount(PluginAgentStatusTable, { props: { actionable: true, statuses: [{ face_id: 'agent-execution', instance_id: 'rpc', agent_id: 'edge', runtime_state: 'failed', desired_revision: 8, target_revision: 9 }] } })
    expect(wrapper.text()).toContain('0 / 9')
    await wrapper.get('[data-test="plugin-agent-retry"]').trigger('click')
    expect(wrapper.emitted('retry')[0][0]).toMatchObject({ agent_id: 'edge', desired_revision: 8, target_revision: 9 })
  })

  it('attributes offline and unsynced state to the Agent execution face', () => {
    const wrapper = mount(PluginAgentStatusTable, {
      props: {
        agents: [
          { id: 'edge-offline', name: 'Edge Offline', status: 'offline' },
          { id: 'edge-syncing', name: 'Edge Syncing', status: 'online' }
        ],
        statuses: [
          { face_id: 'agent-execution', instance_id: 'rpc', agent_id: 'edge-offline', available: true, current_revision: 4, desired_revision: 4 },
          { face_id: 'agent-execution', instance_id: 'rpc', agent_id: 'edge-syncing', available: true, runtime_state: 'active', current_revision: 3, desired_revision: 5 }
        ]
      }
    })
    const cards = wrapper.findAll('[data-test="plugin-agent-execution-status"]')
    expect(cards).toHaveLength(2)
    expect(cards[0].text()).toContain('Agent 离线')
    expect(cards[1].text()).toContain('配置未同步')
    expect(wrapper.text()).not.toContain('本地管理面失败')
  })

  it('only offers retries for affected agents when the batch failed', async () => {
    const shared = { instance_id: 'rpc', operation_status: 'failed', current_state: 'degraded', desired_revision: 5 }
    const wrapper = mount(PluginAgentStatusTable, {
      props: {
        actionable: true,
        statuses: [
          { ...shared, agent_id: 'healthy', runtime_state: 'active', current_revision: 5 },
          { ...shared, agent_id: 'affected', runtime_state: 'prepare_failed', current_revision: 4 },
          { ...shared, agent_id: 'waiting', runtime_state: 'active', current_revision: 4 }
        ]
      }
    })
    const cards = wrapper.findAll('[data-test="plugin-agent-execution-status"]')
    expect(cards[0].text()).toContain('affected')
    expect(cards[1].text()).toContain('配置未同步')
    expect(cards[2].text()).toContain('运行正常')
    const retries = wrapper.findAll('[data-test="plugin-agent-retry"]')
    expect(retries).toHaveLength(1)
    await retries[0].trigger('click')
    expect(wrapper.emitted('retry')[0][0].agent_id).toBe('affected')
  })

  it('shows one card per Agent and prefers the pending projection while targets are applying', () => {
    const wrapper = mount(PluginAgentStatusTable, {
      props: {
        agents: [{ id: 'edge-a', name: 'Edge A', status: 'online' }],
        statuses: [
          {
            face_id: 'agent-execution', instance_id: 'rpc', agent_id: 'edge-a', target_scope: 'active',
            current_state: 'applying', current_revision: 7, desired_revision: 2
          },
          {
            face_id: 'agent-execution', instance_id: 'rpc', agent_id: 'edge-a', target_scope: 'pending',
            current_state: 'applying', runtime_state: 'active', generation_id: 'generation-8',
            current_revision: 8, target_revision: 8, operation_kind: 'configure', operation_status: 'applying'
          }
        ]
      }
    })

    const cards = wrapper.findAll('[data-test="plugin-agent-execution-status"]')
    expect(cards).toHaveLength(1)
    expect(cards[0].text()).toContain('generation-8')
    expect(cards[0].text()).toContain('运行正常')
    expect(cards[0].text()).toContain('待生效')
  })

  it('treats prepare and activation error states as execution failures', () => {
    const wrapper = mount(PluginAgentStatusTable, {
      props: {
        actionable: true,
        statuses: [{
          face_id: 'agent-execution', instance_id: 'rpc', agent_id: 'edge', runtime_state: 'activation_failed',
          current_revision: 6, desired_revision: 6, generation_id: 'generation-6'
        }]
      }
    })
    expect(wrapper.text()).toContain('激活失败')
    expect(wrapper.text()).toContain('同步或启动失败')
    expect(wrapper.get('[data-test="plugin-agent-retry"]').text()).toContain('重试节点同步')
    expect(wrapper.find('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm').exists()).toBe(false)
  })

  it('renders custom emptyText when no statuses match', () => {
    const wrapper = mount(PluginAgentStatusTable, {
      props: { statuses: [], emptyText: '当前实例暂无运行状态' }
    })
    expect(wrapper.text()).toContain('当前实例暂无运行状态')
  })

  it('emits uninstall for an actionable agent execution target', async () => {
    const status = {
      face_id: 'agent-execution', instance_id: 'rpc', agent_id: 'edge', runtime_state: 'active',
      current_revision: 4, desired_revision: 4
    }
    const wrapper = mount(PluginAgentStatusTable, { props: { actionable: true, statuses: [status] } })
    await chooseMenuAction(wrapper, 'plugin-agent-menu', 'uninstall')
    expect(wrapper.emitted('uninstall')[0][0]).toMatchObject({ agent_id: 'edge', instance_id: 'rpc' })
  })

  it('keeps a healthy node to one line until its details are opened', async () => {
    const wrapper = mount(PluginAgentStatusTable, {
      attachTo: document.body,
      props: {
        agents: [{ id: 'edge', name: 'Edge' }],
        statuses: [{
          face_id: 'agent-execution', instance_id: 'rpc', agent_id: 'edge', runtime_state: 'active',
          current_revision: 4, desired_revision: 4, generation_id: 'generation-4', runtime_budget: { memory_bytes: 1024 }
        }]
      }
    })
    const details = wrapper.get('[data-test="plugin-agent-details"]')
    const toggle = wrapper.get('[data-test="plugin-agent-details-toggle"]')
    expect(details.element.style.display).toBe('none')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.attributes('aria-controls')).toBe(details.attributes('id'))
    expect(wrapper.find('[data-test="plugin-agent-problem"]').exists()).toBe(false)
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(details.element.style.display).toBe('')
    expect(details.text()).toContain('generation-4')
    wrapper.unmount()
  })
})
