import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import AgentDetailOverviewTab from './AgentDetailOverviewTab.vue'

function mountTab(props) {
  return mount(AgentDetailOverviewTab, {
    props: { agent: { id: 'edge-1', status: 'online' }, traffic: { enabled: false }, ...props },
    global: { stubs: { RouterLink: true } }
  })
}

describe('AgentDetailOverviewTab', () => {
  it('uses the shared node status colours for the sync state', () => {
    const pill = (syncTone, syncLabel) => mountTab({ syncTone, syncLabel }).get('[data-testid="detail-zone-system"] .status-pill')
    expect(pill('warning', '同步失败').classes()).toContain('status-pill--warning')
    expect(pill('warning', '同步失败').text()).toBe('同步失败')
    expect(pill('info', '待同步').classes()).toContain('status-pill--info')
    expect(pill('success', '已同步').classes()).toContain('status-pill--success')
  })

  it('says an offline node has no resource data and marks a single missing metric', () => {
    const offline = mountTab({ agent: { id: 'edge-1', status: 'offline' }, showOfflinePanel: true, offlineTitle: '节点离线' })
    expect(offline.get('[data-testid="detail-offline"]').text()).toContain('无数据')
    expect(offline.find('.base-metric-bar__track').exists()).toBe(false)

    const partial = mountTab({ metrics: { cpu_usage_percent: 0, memory_usage_percent: 40 } })
    expect(partial.get('[data-testid="detail-metric-cpu"]').text()).toContain('0%')
    expect(partial.get('[data-testid="detail-metric-cpu"]').find('.base-metric-bar__track').exists()).toBe(true)
    expect(partial.get('[data-testid="detail-metric-disk"]').text()).toContain('无数据')
    expect(partial.get('[data-testid="detail-metric-disk"]').find('.base-metric-bar__track').exists()).toBe(false)
  })
})
