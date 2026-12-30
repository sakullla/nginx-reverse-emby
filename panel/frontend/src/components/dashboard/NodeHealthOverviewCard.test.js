import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import NodeHealthOverviewCard from './NodeHealthOverviewCard.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const RouterLinkStub = {
  name: 'RouterLink',
  props: ['to'],
  template: '<a :href="typeof to === \'string\' ? to : JSON.stringify(to)"><slot /></a>'
}

function mountCard(props = {}) {
  return mount(NodeHealthOverviewCard, {
    props: {
      counts: { all: 4, online: 2, offline: 1, failed: 1, pending: 0, upgrade: 0 },
      offlineNodes: [{ id: 'n-off', name: 'Tokyo Edge' }],
      failedNodes: [{ id: 'n-fail', name: 'SG Relay' }],
      upgradeNodes: [],
      trafficAgents: [
        { agent_id: 'n-hot', name: 'HK Core', used_bytes: 900 * 1024 ** 2, quota_bytes: 1024 ** 3, blocked: false },
        { agent_id: 'n-low', name: 'Local NAS', used_bytes: 50 * 1024 ** 2, quota_bytes: null, blocked: false },
        { agent_id: 'n-off', name: 'Tokyo Edge', used_bytes: 200 * 1024 ** 2, quota_bytes: 500 * 1024 ** 2, blocked: false }
      ],
      showTraffic: true,
      ...props
    },
    global: { components: { RouterLink: RouterLinkStub }, stubs: { RouterLink: RouterLinkStub } }
  })
}

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('NodeHealthOverviewCard', () => {
  it('prioritizes offline and failed nodes ahead of high-traffic online nodes with deep links', () => {
    const wrapper = mountCard()
    const rows = wrapper.findAll('[data-testid="node-snapshot-row"]')
    expect(rows.map((row) => row.attributes('href'))).toEqual([
      '/agents/n-off',
      '/agents/n-fail',
      '/agents/n-hot',
      '/agents/n-low'
    ])
    expect(rows.map((row) => row.attributes('data-status'))).toEqual(['offline', 'failed', 'online', 'online'])
    expect(wrapper.get('[data-testid="node-health-view-all"]').attributes('href')).toBe('/agents')
    expect(rows[2].text()).toContain('900.0 MiB')
    expect(rows[2].text()).toContain('1.00 GiB')
  })

  it('can rank known usage without losing incident status, then returns to priority order when traffic is hidden', async () => {
    const wrapper = mountCard()
    await wrapper.get('[role="radio"][data-value="traffic"]').trigger('click')
    const rows = () => wrapper.findAll('[data-testid="node-snapshot-row"]')
    expect(rows().map(row => row.attributes('href'))).toEqual(['/agents/n-hot', '/agents/n-off', '/agents/n-low'])
    expect(rows()[1].attributes('data-status')).toBe('offline')
    await wrapper.setProps({ showTraffic: false })
    expect(wrapper.find('[role="radiogroup"]').exists()).toBe(false)
    expect(rows()[0].attributes('href')).toBe('/agents/n-off')
    expect(rows()[0].text()).not.toContain('MiB')
  })

  it('does not show a ranking or zero bytes for missing node measurements', () => {
    const wrapper = mountCard({ trafficAgents: [{ agent_id: 'n-off', used_bytes: null }] })
    expect(wrapper.find('[role="radiogroup"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="node-snapshot-row"]').text()).not.toContain('0 B')
  })

  it('shows a positive all-online card when traffic is disabled and all nodes are healthy', () => {
    const wrapper = mountCard({
      counts: { all: 3, online: 3, offline: 0, failed: 0, pending: 0, upgrade: 0 },
      offlineNodes: [],
      failedNodes: [],
      upgradeNodes: [],
      trafficAgents: [],
      showTraffic: false
    })
    const healthy = wrapper.get('[data-testid="node-health-all-online"]')
    expect(healthy.text()).toContain('全部 3 台节点在线')
  })

  it('surfaces load errors with retry and empty states cleanly', async () => {
    const errored = mountCard({
      counts: null,
      offlineNodes: [],
      failedNodes: [],
      trafficAgents: [],
      error: 'timeout'
    })
    expect(errored.get('[data-testid="node-health-error"]').text()).toContain('timeout')
    await errored.get('[data-testid="node-health-error"] button').trigger('click')
    expect(errored.emitted('retry')).toHaveLength(1)

    const empty = mountCard({
      counts: { all: 0, online: 0, offline: 0, failed: 0, pending: 0, upgrade: 0 },
      offlineNodes: [],
      failedNodes: [],
      trafficAgents: []
    })
    expect(empty.get('[data-testid="node-health-empty"]').exists()).toBe(true)
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountCard()
    expect(wrapper.text()).toContain('Node Health')
    expect(wrapper.text()).toContain('All nodes')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
