import { afterEach, describe, expect, it } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import AttentionBar from './AttentionBar.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

function mountBar(props) {
  return mount(AttentionBar, {
    props,
    global: {
      stubs: { RouterLink: RouterLinkStub }
    }
  })
}

const emptyAttention = {
  offline: { count: 0, agent_ids: [], affected_services: [] },
  blocked: { count: 0, agent_ids: [], affected_services: [] },
  expiring_certs: { count: 0, items: [] },
  sync_failed: { count: 0, agent_ids: [], affected_services: [] },
  services: { total: 2, web: 1, port: 1, by_status: { active: 2 }, attention: [] }
}

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('AttentionBar', () => {
  it('renders clickable chips for service, upgrade, node, and certificate signals with jump targets', () => {
    const wrapper = mountBar({
      agents: [
        { id: 'edge-hk', status: 'online', config_blocked: 'needs_upgrade', needs_upgrade: true }
      ],
      attention: {
        offline: { count: 2, agent_ids: ['edge-1', 'edge-2'], affected_services: [{ id: 10, name: 'Emby', kind: 'web' }] },
        blocked: { count: 1, agent_ids: ['edge-b'], affected_services: [] },
        expiring_certs: { count: 3, items: [{ id: 1, domain: 'media.example.com', affected_services: [{ id: 10, name: 'Emby', kind: 'web' }] }] },
        sync_failed: { count: 2, agent_ids: ['edge-1', 'edge-3'], affected_services: [] },
        services: {
          total: 4,
          web: 3,
          port: 1,
          by_status: { active: 2, failed: 1, blocked: 1 },
          attention: [{ id: 10, name: 'Emby', kind: 'web' }, { id: 11, name: 'MC', kind: 'port' }]
        }
      }
    })

    const links = wrapper.findAllComponents(RouterLinkStub)
    expect(links).toHaveLength(6)

    const services = wrapper.get('[data-testid="attention-services"]')
    expect(services.text()).toContain('2')
    expect(wrapper.findComponent('[data-testid="attention-services"]').props('to')).toBe('/services')

    const upgrade = wrapper.get('[data-testid="attention-upgrade"]')
    expect(upgrade.text()).toContain('1')
    expect(upgrade.text()).toContain('需升级')
    expect(wrapper.findComponent('[data-testid="attention-upgrade"]').props('to')).toBe('/agents/edge-hk')

    const offline = wrapper.get('[data-testid="attention-offline"]')
    expect(offline.text()).toContain('2')
    expect(offline.text()).toContain('离线')
    expect(offline.text()).toContain('影响 1 个服务')
    expect(wrapper.findComponent('[data-testid="attention-offline"]').props('to')).toBe('/agents?status=offline')

    const blocked = wrapper.get('[data-testid="attention-blocked"]')
    expect(blocked.text()).toContain('1')
    expect(blocked.text()).toContain('阻断')
    expect(wrapper.findComponent('[data-testid="attention-blocked"]').props('to')).toBe('/agents/edge-b')

    const certs = wrapper.get('[data-testid="attention-certs"]')
    expect(certs.text()).toContain('3')
    expect(certs.text()).toContain('证书')
    expect(wrapper.findComponent('[data-testid="attention-certs"]').props('to')).toBe('/certs?expiring=true')

    const sync = wrapper.get('[data-testid="attention-sync"]')
    expect(sync.text()).toContain('2')
    expect(sync.text()).toContain('同步失败')
    expect(wrapper.findComponent('[data-testid="attention-sync"]').props('to')).toBe('/agents?status=failed')
    expect(wrapper.get('.attention-bar__label svg').attributes('aria-hidden')).toBe('true')
  })

  it('links a single-service attention signal directly to its service detail page', () => {
    const wrapper = mountBar({
      attention: {
        ...emptyAttention,
        services: { total: 1, web: 1, port: 0, by_status: { failed: 1 }, attention: [{ id: 42, name: 'Media', kind: 'web' }] }
      }
    })
    expect(wrapper.findComponent('[data-testid="attention-services"]').props('to')).toBe('/services/42')
  })

  it('derives multi-service attention link from non-zero status keys in by_status', () => {
    const twoItems = [{ id: 10, name: 'A', kind: 'web' }, { id: 11, name: 'B', kind: 'port' }]

    const blockedOnly = mountBar({
      attention: {
        ...emptyAttention,
        services: { total: 4, web: 2, port: 2, by_status: { active: 2, blocked: 2 }, attention: twoItems }
      }
    })
    expect(blockedOnly.findComponent('[data-testid="attention-services"]').props('to')).toBe('/services?status=blocked')

    const degradedOnly = mountBar({
      attention: {
        ...emptyAttention,
        services: { total: 4, web: 2, port: 2, by_status: { active: 2, degraded: 2 }, attention: twoItems }
      }
    })
    expect(degradedOnly.findComponent('[data-testid="attention-services"]').props('to')).toBe('/services?status=degraded')

    const failedOnly = mountBar({
      attention: {
        ...emptyAttention,
        services: { total: 4, web: 2, port: 2, by_status: { active: 2, failed: 2 }, attention: twoItems }
      }
    })
    expect(failedOnly.findComponent('[data-testid="attention-services"]').props('to')).toBe('/services?status=failed')

    const mixedDegradedBlocked = mountBar({
      attention: {
        ...emptyAttention,
        services: { total: 4, web: 2, port: 2, by_status: { active: 2, degraded: 1, blocked: 1 }, attention: twoItems }
      }
    })
    expect(mixedDegradedBlocked.findComponent('[data-testid="attention-services"]').props('to')).toBe('/services')
  })

  it('links a single-agent signal directly to the agent detail page', () => {
    const wrapper = mountBar({
      attention: {
        ...emptyAttention,
        sync_failed: { count: 1, agent_ids: ['edge-9'], affected_services: [] }
      }
    })
    expect(wrapper.findComponent('[data-testid="attention-sync"]').props('to')).toBe('/agents/edge-9')
  })

  it('shows the all-clear state with proper Chinese punctuation and decorative icon aria-hidden', () => {
    const wrapper = mountBar({ attention: emptyAttention })
    expect(wrapper.find('[data-testid="attention-ok"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('一切正常，没有需要关注的异常')
    expect(wrapper.get('.attention-bar__ok svg').attributes('aria-hidden')).toBe('true')
    expect(wrapper.findAllComponents(RouterLinkStub)).toHaveLength(0)
  })

  it('renders nothing conclusive while attention data is missing', () => {
    const wrapper = mountBar({ attention: null })
    expect(wrapper.find('[data-testid="attention-ok"]').exists()).toBe(false)
    expect(wrapper.findAllComponents(RouterLinkStub)).toHaveLength(0)
  })

  it('surfaces a request failure with standard retry button styling instead of the eternal loading line', async () => {
    const wrapper = mountBar({ attention: null, error: true })
    expect(wrapper.find('[data-testid="attention-error"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('集群状态获取失败')
    expect(wrapper.text()).not.toContain('检查集群状态')

    const retryBtn = wrapper.get('[data-testid="attention-retry"]')
    expect(retryBtn.classes()).toEqual(expect.arrayContaining(['btn', 'btn--secondary', 'btn--sm']))
    await retryBtn.trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('keeps the load error notice and retry button visible even when agent-derived needs_upgrade signals exist', async () => {
    const wrapper = mountBar({
      agents: [{ id: 'edge-hk', status: 'online', config_blocked: 'needs_upgrade', needs_upgrade: true }],
      attention: null,
      error: true
    })
    expect(wrapper.find('[data-testid="attention-upgrade"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="attention-error"]').exists()).toBe(true)
    const retryBtn = wrapper.get('[data-testid="attention-retry"]')
    await retryBtn.trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('prefers recovered attention data over a stale error flag', () => {
    const wrapper = mountBar({ attention: emptyAttention, error: true })
    expect(wrapper.find('[data-testid="attention-ok"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="attention-error"]').exists()).toBe(false)
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountBar({
      agents: [{ id: 'edge-hk', status: 'online', config_blocked: 'needs_upgrade' }],
      attention: {
        ...emptyAttention,
        offline: { count: 1, agent_ids: ['edge-2'], affected_services: [{ id: 1, name: 'App', kind: 'web' }] }
      }
    })
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
