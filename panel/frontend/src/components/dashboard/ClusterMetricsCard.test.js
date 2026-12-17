import { afterEach, describe, expect, it } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import ClusterMetricsCard from './ClusterMetricsCard.vue'
import clusterMetricsSource from './ClusterMetricsCard.vue?raw'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

function mountCard(props = {}) {
  return mount(ClusterMetricsCard, {
    props: {
      agents: [
        { id: 'a', status: 'online', services_count: { web: 10, port: 2 } },
        { id: 'b', status: 'online', services_count: { web: 6, port: 3 } },
        { id: 'c', status: 'offline', services_count: { web: 0, port: 0 } }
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

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('ClusterMetricsCard', () => {
  it('shows node health ring with online ratio and marks SVG aria-hidden', () => {
    const wrapper = mountCard()
    const ring = wrapper.get('[data-testid="metric-nodes"]')
    expect(ring.text()).toContain('2')
    expect(ring.text()).toContain('3')
    const svg = wrapper.get('[data-testid="metric-ring"]')
    expect(svg.attributes('aria-hidden')).toBe('true')
  })

  it('draws a full visible danger ring when all agents are offline', () => {
    const wrapper = mountCard({
      agents: [
        { id: 'a', status: 'offline', services_count: { web: 0, port: 0 } },
        { id: 'b', status: 'offline', services_count: { web: 0, port: 0 } }
      ]
    })
    const valueCircle = wrapper.get('.cluster-metrics__ring-value')
    expect(valueCircle.classes()).toContain('cluster-metrics__ring-value--danger')
    expect(Number(valueCircle.attributes('stroke-dashoffset'))).toBe(0)
  })

  it('shows web services, port services, status pills, and cert metric rows with links', () => {
    const wrapper = mountCard({
      serviceSummary: {
        total: 21,
        web: 16,
        port: 5,
        by_status: { active: 18, pending: 2, failed: 1 },
        attention: []
      }
    })

    const web = wrapper.get('[data-testid="metric-web"]')
    expect(web.text()).toContain('16')
    expect(wrapper.findComponent('[data-testid="metric-web"]').props('to')).toEqual({
      path: '/services',
      query: { kind: 'web' }
    })

    const port = wrapper.get('[data-testid="metric-port"]')
    expect(port.text()).toContain('5')
    expect(wrapper.findComponent('[data-testid="metric-port"]').props('to')).toEqual({
      path: '/services',
      query: { kind: 'port' }
    })

    const statuses = wrapper.get('[data-testid="metric-service-statuses"]')
    expect(statuses.text()).toContain('18 运行中')
    expect(statuses.text()).toContain('2 待生效')
    expect(statuses.text()).toContain('1 异常')
    expect(wrapper.findComponent('[data-testid="metric-status-active"]').props('to')).toBe('/services?status=active')
    expect(wrapper.findComponent('[data-testid="metric-status-pending"]').props('to')).toBe('/services?status=pending')
    expect(wrapper.findComponent('[data-testid="metric-status-issue"]').props('to')).toBe('/services?status=failed')

    const certs = wrapper.get('[data-testid="metric-certs"]')
    expect(certs.text()).toContain('3')
    expect(certs.text()).toContain('1 个即将过期')
    expect(wrapper.findComponent('[data-testid="metric-certs"]').props('to')).toBe('/certs?agentId=a')
  })

  it('derives status pill jump links from single vs multiple non-zero status keys in by_status', () => {
    const singleBlockedAndDeleting = mountCard({
      serviceSummary: {
        total: 6,
        web: 4,
        port: 2,
        by_status: { active: 2, deleting: 2, blocked: 2 },
        attention: []
      }
    })
    expect(singleBlockedAndDeleting.findComponent('[data-testid="metric-status-pending"]').props('to')).toBe('/services?status=deleting')
    expect(singleBlockedAndDeleting.findComponent('[data-testid="metric-status-issue"]').props('to')).toBe('/services?status=blocked')

    const singleDegraded = mountCard({
      serviceSummary: {
        total: 4,
        web: 4,
        port: 0,
        by_status: { active: 2, degraded: 2 },
        attention: []
      }
    })
    expect(singleDegraded.findComponent('[data-testid="metric-status-issue"]').props('to')).toBe('/services?status=degraded')

    const mixedGroups = mountCard({
      serviceSummary: {
        total: 8,
        web: 6,
        port: 2,
        by_status: { active: 2, pending: 1, deleting: 1, failed: 1, degraded: 2, blocked: 1 },
        attention: []
      }
    })
    expect(mixedGroups.findComponent('[data-testid="metric-status-pending"]').props('to')).toBe('/services')
    expect(mixedGroups.findComponent('[data-testid="metric-status-issue"]').props('to')).toBe('/services')
  })

  it('marks cert row healthy when nothing expires', () => {
    const wrapper = mountCard({ certsExpiring: 0 })
    const certs = wrapper.get('[data-testid="metric-certs"]')
    expect(certs.text()).toContain('证书正常')
    expect(certs.classes()).not.toContain('cluster-metrics__row--danger')
  })

  it('renders themed per-agent distribution bars and preserves top divider on row hover regardless of line endings', () => {
    const wrapper = mountCard()
    const segs = wrapper.findAll('[data-testid="metric-web"] .cluster-metrics__bar-seg')
    expect(segs.length).toBe(2)
    expect(segs[0].attributes('style')).toContain('var(--color-chart-1')
    const normalizedSource = clusterMetricsSource.replace(/\r\n/g, '\n')
    expect(normalizedSource).toContain('.cluster-metrics__row:hover {\n  background-color: var(--color-bg-hover);\n}')
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountCard({
      serviceSummary: { total: 5, web: 3, port: 2, by_status: { active: 4, pending: 1 } }
    })
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
