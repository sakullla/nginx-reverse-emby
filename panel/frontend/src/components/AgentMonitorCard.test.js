import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import AgentMetricTile from './AgentMetricTile.vue'
import agentMetricTileSource from './AgentMetricTile.vue?raw'
import AgentMonitorCard from './AgentMonitorCard.vue'
import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'

describe('AgentMonitorCard', () => {
  it('shows endpoint/version metadata in header and services summary in footer while omitting DDNS status', () => {
    const wrapper = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'edge-1',
          name: 'edge-1',
          status: 'online',
          version: '1.4.0',
          platform: 'linux',
          runtime_package_arch: 'amd64',
          ddns_domain: 'a.example.com, b.example.com',
          ddns_status: { status: 'idle' },
          services_count: { web: 4, port: 2 },
          last_seen_at: '2026-07-22T00:00:00Z',
          metrics: { cpu_usage_percent: 12 }
        }
      }
    })

    expect(wrapper.get('[data-testid="monitor-card-name"]').attributes('title')).toBe('edge-1 · a.example.com, b.example.com')
    const meta = wrapper.get('[data-testid="monitor-card-meta"]')
    expect(meta.text()).toContain('a.example.com +1')
    expect(meta.text()).toContain('v1.4.0')
    expect(meta.text()).toContain('linux/amd64')
    expect(wrapper.find('[data-testid="monitor-card-last-seen"]').exists()).toBe(false)

    const services = wrapper.get('[data-testid="monitor-card-services"]')
    expect(services.text()).toContain('6')
    expect(services.text()).toContain('个服务')
    expect(services.attributes('title')).toBe('4 网站 · 2 端口')
    expect(wrapper.find('[data-testid="monitor-card-traffic"]').exists()).toBe(false)
    for (const text of ['待解析', '需升级']) expect(wrapper.text()).not.toContain(text)
  })

  it('renders cycle traffic and quota progress bar in the footer and degrades gracefully when omitted', () => {
    const gib = 1024 ** 3
    const baseAgent = {
      id: 'edge-1',
      name: 'edge-1',
      status: 'online',
      services_count: { web: 3, port: 1 },
      metrics: { cpu_usage_percent: 24 }
    }

    // Limited quota
    const limited = mount(AgentMonitorCard, {
      props: {
        agent: baseAgent,
        trafficSummary: { used_bytes: 250 * gib, quota_bytes: 500 * gib, blocked: false }
      }
    })
    const traffic = limited.get('[data-testid="monitor-card-traffic"]')
    expect(traffic.text()).toContain('250.0 GiB')
    expect(traffic.text()).toContain('/ 500.0 GiB')
    expect(limited.get('[data-testid="monitor-card-quota-track"] .agent-monitor-card__quota-fill').attributes('style')).toContain('width: 50%')
    expect(limited.get('[data-testid="monitor-card-quota-track"] .agent-monitor-card__quota-fill').classes()).toContain('agent-monitor-card__quota-fill--success')

    // Unlimited quota
    const unlimited = mount(AgentMonitorCard, {
      props: {
        agent: baseAgent,
        trafficSummary: { used_bytes: 80 * gib, quota_bytes: null, blocked: false }
      }
    })
    expect(unlimited.get('[data-testid="monitor-card-traffic"]').text()).toContain('80.0 GiB')
    expect(unlimited.get('[data-testid="monitor-card-traffic"]').text()).toContain('无限制')
    expect(unlimited.find('[data-testid="monitor-card-quota-track"]').exists()).toBe(false)

    // Blocked quota
    const blocked = mount(AgentMonitorCard, {
      props: {
        agent: baseAgent,
        trafficSummary: { used_bytes: 600 * gib, quota_bytes: 500 * gib, blocked: true }
      }
    })
    expect(blocked.get('[data-testid="monitor-card-traffic-blocked"]').text()).toBe('已阻断')
    expect(blocked.get('[data-testid="monitor-card-quota-track"] .agent-monitor-card__quota-fill').classes()).toContain('agent-monitor-card__quota-fill--danger')

    // Traffic disabled hides traffic cleanly
    const disabled = mount(AgentMonitorCard, {
      props: {
        agent: baseAgent,
        showTraffic: false,
        trafficSummary: { used_bytes: 100 * gib, quota_bytes: 500 * gib, blocked: false }
      }
    })
    expect(disabled.find('[data-testid="monitor-card-traffic"]').exists()).toBe(false)
    expect(disabled.find('[data-testid="monitor-card-services"]').exists()).toBe(true)

    // Minimal agent with neither services nor traffic omits footer
    const minimal = mount(AgentMonitorCard, {
      props: { agent: { id: 'min-1', name: 'min-1', status: 'online', metrics: { cpu_usage_percent: 10 } } }
    })
    expect(minimal.find('[data-testid="monitor-card-footer"]').exists()).toBe(false)
  })

  it('shows full network rates without truncating KiB/s values', () => {
    const wrapper = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'agent-42',
          name: 'agent-42',
          status: 'online',
          last_seen_ip: '203.0.113.42',
          last_seen_at: '2026-07-22T00:00:00Z',
          metrics: {
            network: {
              rx_bytes_per_second: 838.1 * 1024,
              tx_bytes_per_second: 869.9 * 1024
            }
          }
        }
      }
    })

    const network = wrapper.get('[data-testid="monitor-card-network"]')
    const down = network.get('[data-testid="agent-metric-tile-network-down"]').text()
    const up = network.get('[data-testid="agent-metric-tile-network-up"]').text()

    expect(down).toContain('838.1 KiB/s')
    expect(up).toContain('869.9 KiB/s')
    expect(down).not.toMatch(/…|\.\.\./)
    expect(up).not.toMatch(/…|\.\.\./)

    // Stacked layout keeps each rate on its own row so long values fit.
    expect(network.attributes('data-display-mode')).toBe('network')
    const networkRoot = network.find('.agent-metric-tile__network')
    expect(networkRoot.classes()).toContain('agent-metric-tile__network--stacked')
  })

  it('unifies list metrics as compact rings with full memory/disk byte pairs', () => {
    const gib = 1024 * 1024 * 1024
    const wrapper = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'agent-7',
          name: 'agent-7',
          status: 'online',
          last_seen_ip: '203.0.113.7',
          last_seen_at: '2026-07-22T00:00:00Z',
          metrics: {
            cpu_used_cores: 1.4,
            cpu_total_cores: 8,
            cpu_usage_percent: 18,
            memory_used_bytes: 4 * gib,
            memory_total_bytes: 16 * gib,
            memory_usage_percent: 42,
            disk_used_bytes: 80 * gib,
            disk_total_bytes: 512 * gib,
            disk_usage_percent: 35,
            network: {
              rx_bytes_per_second: 8 * 1024,
              tx_bytes_per_second: 3 * 1024
            }
          }
        }
      }
    })

    for (const key of ['cpu', 'memory', 'disk']) {
      const tile = wrapper.get(`[data-testid="monitor-card-${key}"]`)
      expect(tile.attributes('data-display-mode')).toBe('ring')
      expect(tile.attributes('data-variant')).toBe('compact')
      expect(tile.attributes('data-metric')).toBe(key)
      expect(tile.find('[data-testid="agent-metric-tile-metric-ring"]').exists()).toBe(true)
      expect(tile.get('[data-testid="agent-metric-tile-ring-progress"]').attributes('stroke')).toMatch(/^url\(#/)
      expect(tile.find('[data-testid="agent-metric-tile-metric-bar"]').exists()).toBe(false)
    }

    const cpuValue = wrapper
      .get('[data-testid="monitor-card-cpu"]')
      .get('[data-testid="agent-metric-tile-ring-value"]')
      .text()
    expect(cpuValue).toBe('1.4/8核')
    expect(wrapper.get('[data-testid="monitor-card-cpu"] [data-testid="agent-metric-tile-metric-ring"]').attributes('title')).toBe('1.4/8核')

    const memoryValue = wrapper
      .get('[data-testid="monitor-card-memory"]')
      .get('[data-testid="agent-metric-tile-ring-value"]')
      .text()
    expect(memoryValue).toBe('4.00/16.0 GiB')

    const diskValue = wrapper
      .get('[data-testid="monitor-card-disk"]')
      .get('[data-testid="agent-metric-tile-ring-value"]')
      .text()
    expect(diskValue).toBe('80.0/512.0 GiB')

    const network = wrapper.get('[data-testid="monitor-card-network"]')
    expect(network.attributes('data-display-mode')).toBe('network')
    expect(network.attributes('data-variant')).toBe('compact')
    expect(network.get('[data-testid="agent-metric-tile-network-down"]').text()).toContain('8.00 KiB/s')
    expect(network.get('[data-testid="agent-metric-tile-network-up"]').text()).toContain('3.00 KiB/s')
  })

  it('replaces the metric grid with an offline panel showing the long last-seen time', () => {
    const threeHoursAgo = new Date(Date.now() - 3 * 3600 * 1000).toISOString()
    const wrapper = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'edge-off',
          name: 'edge-off',
          status: 'offline',
          last_seen_at: threeHoursAgo,
          metrics: { disk_usage_percent: 40, disk_used_bytes: 10, disk_total_bytes: 100 }
        }
      }
    })

    const panel = wrapper.get('[data-testid="monitor-card-offline"]')
    // The status badge already says offline; the panel adds the time only.
    const badge = wrapper.get('.agent-status-badge')
    expect(badge.text()).toBe('离线')
    expect(badge.classes()).toContain('agent-status-badge--danger')
    expect(wrapper.get('.agent-monitor-card').classes()).toContain('agent-monitor-card--danger')
    expect(panel.text()).toBe('最后在线 3 小时前')
    expect(wrapper.find('[data-testid="monitor-card-cpu"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="monitor-card-network"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('— —')
  })

  it('applies semantic glow tones to status badge and card across online, offline, failed, and pending states', () => {
    const cases = [
      { name: 'online', agent: { id: 'a1', name: 'a1', status: 'online' }, tone: 'success' },
      { name: 'offline', agent: { id: 'a2', name: 'a2', status: 'offline' }, tone: 'danger' },
      {
        name: 'failed',
        agent: { id: 'a3', name: 'a3', status: 'online', last_apply_status: 'failed' },
        tone: 'danger',
      },
      {
        name: 'pending',
        agent: { id: 'a4', name: 'a4', status: 'online', desired_revision: 5, current_revision: 3 },
        tone: 'warning',
      },
    ]

    for (const item of cases) {
      const wrapper = mount(AgentMonitorCard, { props: { agent: item.agent } })
      expect(wrapper.get('.agent-status-badge').classes(), item.name).toContain(`agent-status-badge--${item.tone}`)
      expect(wrapper.get('.agent-monitor-card').classes(), item.name).toContain(`agent-monitor-card--${item.tone}`)
    }
  })

  it('binds SVG linearGradient strokes for success, warning, and danger rings without CSS stroke shadowing', () => {
    const progressRuleMatch = agentMetricTileSource.match(/\.agent-metric-tile__ring-progress\s*\{([^}]*)\}/)
    expect(progressRuleMatch).toBeTruthy()
    expect(progressRuleMatch[1]).not.toMatch(/(?:^|[\s;])stroke\s*:/)
    expect(agentMetricTileSource).toMatch(/\.agent-metric-tile__ring\[data-tone='neutral'\]\s+\.agent-metric-tile__ring-progress\s*\{[^}]*stroke\s*:\s*var\(--ring-start\)/)

    for (const [tone, percent] of [['success', 28], ['warning', 76], ['danger', 93]]) {
      const wrapper = mount(AgentMetricTile, {
        props: { label: 'CPU', metricKind: 'cpu', displayMode: 'ring', value: `${percent}%`, percent, tone },
      })
      const ring = wrapper.get('[data-testid="agent-metric-tile-metric-ring"]')
      expect(ring.attributes('data-tone')).toBe(tone)
      const grad = wrapper.get('linearGradient')
      const gradId = grad.attributes('id')
      expect(gradId).toBeTruthy()
      expect(wrapper.findAll('linearGradient stop')).toHaveLength(2)
      expect(wrapper.get('[data-testid="agent-metric-tile-ring-progress"]').attributes('stroke')).toBe(`url(#${gradId})`)
    }

    const neutral = mount(AgentMetricTile, {
      props: { label: 'CPU', metricKind: 'cpu', displayMode: 'ring', value: '—', percent: null, tone: 'neutral' },
    })
    expect(neutral.get('[data-testid="agent-metric-tile-ring-progress"]').attributes('stroke')).toBeUndefined()
  })

  it('reports never-seen offline nodes instead of a placeholder time', () => {
    const wrapper = mount(AgentMonitorCard, {
      props: { agent: { id: 'new', name: 'new', status: 'offline' } }
    })

    expect(wrapper.get('[data-testid="monitor-card-last-seen"]').text()).toBe('从未上报')
  })

  it('uses the panel instead of empty tiles when an online node reports no metrics', () => {
    const wrapper = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'quiet',
          name: 'quiet',
          status: 'online',
          last_seen_at: new Date(Date.now() - 5 * 60000).toISOString(),
          metrics: { cpu_usage_percent: null, network: {} }
        }
      }
    })

    expect(wrapper.find('[data-testid="monitor-card-offline"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="monitor-card-offline-title"]').text()).toBe('暂无监控数据')
    expect(wrapper.get('[data-testid="monitor-card-last-seen"]').text()).toBe('最后在线 5 分钟前')
    expect(wrapper.find('[data-testid="monitor-card-cpu"]').exists()).toBe(false)
  })

  it('shows the needs_upgrade hint', () => {
    const wrapper = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'edge-hk',
          name: 'HK Edge',
          status: 'online',
          config_blocked: 'needs_upgrade',
          services_count: { web: 4, port: 2 },
          last_seen_ip: '203.0.113.8',
          last_seen_at: new Date().toISOString(),
          tags: ['hk']
        }
      }
    })

    expect(wrapper.get('[data-testid="monitor-card-needs-upgrade"]').text()).toContain('需升级')
  })
})

describe('AgentMonitorCard en-US zero-leak', () => {
  useEnglishLocale()

  it('renders online, offline, and needs_upgrade states without leaking Chinese', () => {
    const gib = 1024 ** 3
    const online = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'edge-1',
          name: 'Edge 01',
          is_local: true,
          status: 'online',
          version: '1.4.0',
          platform: 'linux',
          runtime_package_arch: 'amd64',
          config_blocked: 'needs_upgrade',
          services_count: { web: 3, port: 1 },
          last_seen_ip: '203.0.113.10',
          last_seen_at: new Date().toISOString(),
          tags: ['edge'],
          metrics: {
            cpu_used_cores: 1.5,
            cpu_total_cores: 4,
            cpu_usage_percent: 37,
            memory_used_bytes: 2 * gib,
            memory_total_bytes: 8 * gib,
            memory_usage_percent: 25,
            disk_used_bytes: 20 * gib,
            disk_total_bytes: 100 * gib,
            disk_usage_percent: 20,
            network: { rx_bytes_per_second: 1024, tx_bytes_per_second: 512 }
          }
        },
        trafficSummary: {
          used_bytes: 120 * gib,
          quota_bytes: 500 * gib,
          blocked: false
        }
      }
    })
    expect(online.get('[data-testid="monitor-card-services"]').text()).toContain('4')
    expect(online.get('[data-testid="monitor-card-traffic"]').text()).toContain('120.0 GiB')
    expect(collectLeakedChinese(online.element)).toEqual([])

    const blocked = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'edge-3',
          name: 'Edge 03',
          status: 'online',
          services_count: { web: 1, port: 0 },
          metrics: { cpu_usage_percent: 90 }
        },
        trafficSummary: { used_bytes: 200 * gib, quota_bytes: 100 * gib, blocked: true }
      }
    })
    expect(blocked.get('[data-testid="monitor-card-traffic-blocked"]').text()).toBe('Blocked')
    expect(collectLeakedChinese(blocked.element)).toEqual([])

    const offline = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'edge-2',
          name: 'Edge 02',
          status: 'offline',
          services_count: { web: 1, port: 0 },
          last_seen_ip: '203.0.113.11',
          last_seen_at: new Date(Date.now() - 3 * 3600 * 1000).toISOString()
        },
        trafficSummary: { used_bytes: 10 * gib, quota_bytes: null, blocked: false }
      }
    })
    expect(collectLeakedChinese(offline.element)).toEqual([])
  })
})
