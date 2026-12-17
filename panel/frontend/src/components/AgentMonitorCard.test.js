import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import AgentMonitorCard from './AgentMonitorCard.vue'
import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'

describe('AgentMonitorCard', () => {
  it('does not display DDNS status in the agent list', () => {
    const wrapper = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'edge-1',
          name: 'edge-1',
          status: 'online',
          last_seen_ip: '203.0.113.10',
          last_seen_at: '2026-07-22T00:00:00Z',
          ddns_status: { status: 'idle' }
        }
      }
    })

    expect(wrapper.get('[data-testid="monitor-card-endpoint"]').text()).toBe('203.0.113.10')
    expect(wrapper.find('[data-testid="monitor-card-ddns-status"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('待解析')
  })

  it('prefers configured ddns_domain over agent_url IP hostname', () => {
    const wrapper = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'edge-1',
          name: 'edge-1',
          status: 'online',
          agent_url: 'http://192.0.2.115:8080',
          ddns_domain: 'nosla-sjc.example.com',
          last_seen_ip: '192.0.2.115',
          last_seen_at: '2026-07-22T00:00:00Z'
        }
      }
    })

    expect(wrapper.get('[data-testid="monitor-card-endpoint"]').text()).toBe('nosla-sjc.example.com')
  })

  it('collapses multi-domain ddns configs to the first domain plus an overflow badge', () => {
    const wrapper = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'dmit-us',
          name: 'dmit-us',
          status: 'online',
          ddns_domain: '*.dmit.sakullla.cyou, sub.sakullla.cyou',
          last_seen_at: '2026-07-22T00:00:00Z'
        }
      }
    })

    const endpoint = wrapper.get('[data-testid="monitor-card-endpoint"]')
    expect(endpoint.text()).toBe('*.dmit.sakullla.cyou')

    const more = wrapper.get('[data-testid="monitor-card-endpoint-more"]')
    expect(more.text()).toBe('+1')
    // Full list stays reachable via tooltip on both the value and the badge.
    expect(more.attributes('title')).toBe('*.dmit.sakullla.cyou, sub.sakullla.cyou')
    expect(endpoint.attributes('title')).toBe('*.dmit.sakullla.cyou, sub.sakullla.cyou')
  })

  it('hides the overflow badge for single-domain or IP endpoints', () => {
    const wrapper = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'edge-1',
          name: 'edge-1',
          status: 'online',
          ddns_domain: 'edge.example.com',
          last_seen_at: '2026-07-22T00:00:00Z'
        }
      }
    })

    expect(wrapper.find('[data-testid="monitor-card-endpoint-more"]').exists()).toBe(false)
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
      expect(tile.find('[data-testid="agent-metric-tile-metric-ring"]').exists()).toBe(true)
      expect(tile.find('[data-testid="agent-metric-tile-metric-bar"]').exists()).toBe(false)
    }

    const cpuValue = wrapper
      .get('[data-testid="monitor-card-cpu"]')
      .get('[data-testid="agent-metric-tile-ring-value"]')
      .text()
    expect(cpuValue).toBe('1.4/8核')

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
    expect(panel.get('[data-testid="monitor-card-offline-title"]').text()).toBe('节点离线')
    expect(panel.get('[data-testid="monitor-card-offline-last-seen"]').text()).toBe('最后在线 3 小时前')
    expect(wrapper.find('[data-testid="monitor-card-cpu"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="monitor-card-network"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('— —')
    expect(wrapper.get('[data-testid="monitor-card-last-seen"]').text()).toBe('3 小时前')
  })

  it('reports never-seen offline nodes instead of a placeholder time', () => {
    const wrapper = mount(AgentMonitorCard, {
      props: { agent: { id: 'new', name: 'new', status: 'offline' } }
    })

    expect(wrapper.get('[data-testid="monitor-card-offline-last-seen"]').text()).toBe('从未上报')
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
    expect(wrapper.get('[data-testid="monitor-card-offline-last-seen"]').text()).toBe('最后在线 5 分钟前')
    expect(wrapper.find('[data-testid="monitor-card-cpu"]').exists()).toBe(false)
  })

  it('shows needs_upgrade badge, hint, and services_count summary', () => {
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
    expect(wrapper.get('[data-testid="monitor-card-upgrade-hint"]').text()).toContain('需升级')
    expect(wrapper.get('[data-testid="monitor-card-services-count"]').text()).toContain('4 网站 · 2 端口')
  })
})

describe('AgentMonitorCard en-US zero-leak', () => {
  useEnglishLocale()

  it('renders online, offline, and needs_upgrade states without leaking Chinese', () => {
    const online = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'edge-1',
          name: 'Edge 01',
          status: 'online',
          config_blocked: 'needs_upgrade',
          services_count: { web: 3, port: 1 },
          last_seen_ip: '203.0.113.10',
          last_seen_at: new Date().toISOString(),
          tags: ['edge'],
          metrics: {
            cpu_used_cores: 1.5,
            cpu_total_cores: 4,
            cpu_usage_percent: 37,
            memory_used_bytes: 2 * 1024 ** 3,
            memory_total_bytes: 8 * 1024 ** 3,
            memory_usage_percent: 25,
            disk_used_bytes: 20 * 1024 ** 3,
            disk_total_bytes: 100 * 1024 ** 3,
            disk_usage_percent: 20,
            network: { rx_bytes_per_second: 1024, tx_bytes_per_second: 512 }
          }
        }
      }
    })
    expect(collectLeakedChinese(online.element)).toEqual([])

    const offline = mount(AgentMonitorCard, {
      props: {
        agent: {
          id: 'edge-2',
          name: 'Edge 02',
          status: 'offline',
          services_count: { web: 1, port: 0 },
          last_seen_ip: '203.0.113.11',
          last_seen_at: new Date(Date.now() - 3 * 3600 * 1000).toISOString()
        }
      }
    })
    expect(collectLeakedChinese(offline.element)).toEqual([])
  })
})
