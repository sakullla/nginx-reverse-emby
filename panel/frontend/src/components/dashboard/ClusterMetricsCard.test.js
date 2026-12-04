import { describe, expect, it } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import ClusterMetricsCard from './ClusterMetricsCard.vue'
import clusterMetricsSource from './ClusterMetricsCard.vue?raw'

function mountCard(props = {}) {
  return mount(ClusterMetricsCard, {
    props: {
      agents: [
        { id: 'a', status: 'online', http_rules_count: 10, l4_rules_count: 2 },
        { id: 'b', status: 'online', http_rules_count: 6, l4_rules_count: 3 },
        { id: 'c', status: 'offline', http_rules_count: 0, l4_rules_count: 0 }
      ],
      certsTotal: 3,
      certsExpiring: 1,
      defaultAgentId: 'a',
      ...props
    },
    global: {
      stubs: { RouterLink: RouterLinkStub }
    }
  })
}

describe('ClusterMetricsCard', () => {
  it('shows node health ring with online ratio and marks SVG aria-hidden', () => {
    const wrapper = mountCard()
    const ring = wrapper.find('[data-testid="metric-nodes"]')
    expect(ring.text()).toContain('2')
    expect(ring.text()).toContain('3')
    const svg = wrapper.get('[data-testid="metric-ring"]')
    expect(svg.attributes('aria-hidden')).toBe('true')
  })

  it('draws a full visible danger ring when all agents are offline', () => {
    const wrapper = mountCard({
      agents: [
        { id: 'a', status: 'offline', http_rules_count: 0, l4_rules_count: 0 },
        { id: 'b', status: 'offline', http_rules_count: 0, l4_rules_count: 0 }
      ]
    })
    const valueCircle = wrapper.get('.cluster-metrics__ring-value')
    expect(valueCircle.classes()).toContain('cluster-metrics__ring-value--danger')
    expect(Number(valueCircle.attributes('stroke-dashoffset'))).toBe(0)
  })

  it('shows http/l4/cert metric rows with totals and links', () => {
    const wrapper = mountCard()

    const http = wrapper.find('[data-testid="metric-http"]')
    expect(http.text()).toContain('16')
    expect(wrapper.findComponent('[data-testid="metric-http"]').props('to')).toBe('/rules')

    const l4 = wrapper.find('[data-testid="metric-l4"]')
    expect(l4.text()).toContain('5')
    expect(wrapper.findComponent('[data-testid="metric-l4"]').props('to')).toBe('/l4')

    const certs = wrapper.find('[data-testid="metric-certs"]')
    expect(certs.text()).toContain('3')
    expect(certs.text()).toContain('1 个即将过期')
    expect(wrapper.findComponent('[data-testid="metric-certs"]').props('to')).toBe('/certs?agentId=a')
  })

  it('marks cert row healthy when nothing expires', () => {
    const wrapper = mountCard({ certsExpiring: 0 })
    const certs = wrapper.find('[data-testid="metric-certs"]')
    expect(certs.text()).toContain('证书正常')
    expect(certs.classes()).not.toContain('cluster-metrics__row--danger')
  })

  it('renders themed per-agent distribution bars and preserves top divider on row hover', () => {
    const wrapper = mountCard()
    const segs = wrapper.findAll('[data-testid="metric-http"] .cluster-metrics__bar-seg')
    expect(segs.length).toBe(2)
    expect(segs[0].attributes('style')).toContain('var(--color-chart-1')
    expect(clusterMetricsSource).toContain('.cluster-metrics__row:hover {\n  background-color: var(--color-bg-hover);\n}')
  })
})
