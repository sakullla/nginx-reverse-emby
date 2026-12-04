import { describe, expect, it } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import AttentionBar from './AttentionBar.vue'

function mountBar(props) {
  return mount(AttentionBar, {
    props,
    global: {
      stubs: { RouterLink: RouterLinkStub }
    }
  })
}

const emptyAttention = {
  offline: { count: 0, agent_ids: [] },
  blocked: { count: 0, agent_ids: [] },
  expiring_certs: { count: 0, items: [] },
  sync_failed: { count: 0, agent_ids: [] }
}

describe('AttentionBar', () => {
  it('renders clickable chips for each active signal with jump targets', () => {
    const wrapper = mountBar({
      attention: {
        offline: { count: 2, agent_ids: ['edge-1', 'edge-2'] },
        blocked: { count: 1, agent_ids: ['edge-b'] },
        expiring_certs: { count: 3, items: [] },
        sync_failed: { count: 2, agent_ids: ['edge-1', 'edge-3'] }
      }
    })

    const links = wrapper.findAllComponents(RouterLinkStub)
    expect(links).toHaveLength(4)

    const offline = wrapper.find('[data-testid="attention-offline"]')
    expect(offline.text()).toContain('2')
    expect(offline.text()).toContain('离线')
    expect(wrapper.findComponent('[data-testid="attention-offline"]').props('to')).toBe('/agents?status=offline')

    const blocked = wrapper.find('[data-testid="attention-blocked"]')
    expect(blocked.text()).toContain('1')
    expect(blocked.text()).toContain('阻断')
    expect(wrapper.findComponent('[data-testid="attention-blocked"]').props('to')).toBe('/agents/edge-b')

    const certs = wrapper.find('[data-testid="attention-certs"]')
    expect(certs.text()).toContain('3')
    expect(certs.text()).toContain('证书')
    expect(wrapper.findComponent('[data-testid="attention-certs"]').props('to')).toBe('/certs?expiring=true')

    const sync = wrapper.find('[data-testid="attention-sync"]')
    expect(sync.text()).toContain('2')
    expect(sync.text()).toContain('同步失败')
    expect(wrapper.findComponent('[data-testid="attention-sync"]').props('to')).toBe('/agents?status=failed')
    expect(wrapper.get('.attention-bar__label svg').attributes('aria-hidden')).toBe('true')
  })

  it('links a single-agent signal directly to the agent detail page', () => {
    const wrapper = mountBar({
      attention: {
        ...emptyAttention,
        sync_failed: { count: 1, agent_ids: ['edge-9'] }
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

  it('prefers recovered attention data over a stale error flag', () => {
    const wrapper = mountBar({ attention: emptyAttention, error: true })
    expect(wrapper.find('[data-testid="attention-ok"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="attention-error"]').exists()).toBe(false)
  })
})
