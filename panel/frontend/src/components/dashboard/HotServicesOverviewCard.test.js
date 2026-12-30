import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import HotServicesOverviewCard from './HotServicesOverviewCard.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const RouterLinkStub = {
  name: 'RouterLink',
  props: ['to'],
  template: '<a :href="typeof to === \'string\' ? to : JSON.stringify(to)"><slot /></a>'
}

function mountCard(props = {}) {
  return mount(HotServicesOverviewCard, {
    props: {
      services: [
        { id: 10, kind: 'web', name: 'Emby', status: 'active', entry: { frontend_url: 'https://emby.example.com' }, traffic: { used_bytes: 5 * 1024 ** 3 } },
        { id: 12, kind: 'port', name: 'Minecraft', status: 'degraded', entry: { protocol: 'tcp', listen_port: 25565 }, traffic: { used_bytes: 2 * 1024 ** 3 } }
      ],
      attentionServices: [
        { id: 99, kind: 'web', name: 'NAS Photo', status: 'failed' }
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

describe('HotServicesOverviewCard', () => {
  it('merges attention services first alongside top traffic services and links to detail and diagnostics', () => {
    const wrapper = mountCard()
    const rows = wrapper.findAll('[data-testid="hot-service-row"]')
    expect(rows).toHaveLength(3)
    expect(rows[0].get('[data-testid="hot-service-link"]').attributes('href')).toBe('/services/99')
    expect(rows[0].get('[data-testid="hot-service-diagnose"]').attributes('href')).toBe('/services/99?tab=diagnostics')
    expect(rows[1].get('[data-testid="hot-service-link"]').attributes('href')).toBe('/services/10')
    expect(rows[1].text()).toContain('5.00 GiB')
    expect(rows[1].find('[data-testid="hot-service-diagnose"]').exists()).toBe(false)
    expect(rows[2].get('[data-testid="hot-service-diagnose"]').attributes('href')).toBe('/services/12?tab=diagnostics')
  })

  it('does not fabricate TCP entry or failed status for bare attention service references', () => {
    const wrapper = mountCard({
      services: [
        { id: 20, kind: 'port', name: 'Bedrock', status: 'degraded', entry: { protocol: 'udp', listen_port: 19132 }, traffic: { used_bytes: 512 } }
      ],
      attentionServices: [
        { id: 77, kind: 'port', name: 'Zero-Traffic UDP', entry_agent_id: 'a1' },
        { id: 20, kind: 'port', name: 'Bedrock', entry_agent_id: 'a1' }
      ]
    })
    const rows = wrapper.findAll('[data-testid="hot-service-row"]')
    expect(rows).toHaveLength(2)

    // Bare attention reference without full service payload: no fabricated TCP entry, neutral attention label.
    expect(rows[0].attributes('data-status')).toBe('attention')
    expect(rows[0].find('.hot-services__entry').exists()).toBe(false)
    expect(rows[0].text()).not.toContain('TCP')
    expect(rows[0].text()).toContain('异常')
    expect(rows[0].text()).not.toContain('失败')
    expect(rows[0].get('.status-pill').classes()).toContain('status-pill--warning')
    expect(rows[0].get('[data-testid="hot-service-diagnose"]').attributes('href')).toBe('/services/77?tab=diagnostics')

    // Matched attention service keeps its real status and UDP entry from the full list.
    expect(rows[1].attributes('data-status')).toBe('degraded')
    expect(rows[1].get('.hot-services__entry').text()).toContain('UDP')
    expect(rows[1].get('.hot-services__entry').text()).toContain('19132')

    setLocale('en-US', { persist: false })
    const enWrapper = mountCard({
      services: [],
      attentionServices: [{ id: 77, kind: 'port', name: 'Zero-Traffic UDP', entry_agent_id: 'a1' }]
    })
    const enRow = enWrapper.get('[data-testid="hot-service-row"]')
    expect(enRow.text()).toContain('Needs attention')
    expect(enRow.text()).not.toContain('Failed')
    expect(enRow.text()).not.toContain('TCP')
    expect(collectLeakedChinese(enWrapper.element)).toEqual([])
  })

  it('switches from a full queue of issues to the highest measured traffic without duplicating services', async () => {
    const attentionServices = [41, 42, 43, 44, 45, 46, 42].map(id => ({ id, name: 'service-' + id }))
    const wrapper = mountCard({
      attentionServices,
      services: [
        { id: 90, name: 'unknown', traffic: { used_bytes: null } },
        { id: '42', name: 'measured', traffic: { used_bytes: 3000 } },
        { id: 16, name: 'hot', traffic: { used_bytes: 5000 } },
        { id: 81, name: 'idle', traffic: { used_bytes: 0 } }
      ]
    })
    const ids = () => wrapper.findAll('[data-testid="hot-service-link"]').map(link => link.attributes('href'))
    const initial = [41, 42, 43, 44, 45].map(id => '/services/' + id)
    expect(ids()).toEqual(initial)
    await wrapper.get('[role="radio"][data-value="priority"]').trigger('keydown', { key: 'ArrowRight' })
    expect(ids()).toEqual(['/services/16', '/services/42', '/services/81'])
    expect(wrapper.get('[data-testid="hot-service-diagnose"]').attributes('aria-label')).toContain('measured')
    await wrapper.get('[role="radio"][data-value="priority"]').trigger('click')
    expect(ids()).toEqual(initial)
    await wrapper.setProps({ showTraffic: false })
    expect(wrapper.find('[role="radiogroup"]').exists()).toBe(false)
  })

  it('handles loading, error retry, and empty states cleanly', async () => {
    const loading = mountCard({ services: [], attentionServices: [], loading: true })
    expect(loading.find('.skeleton-list').exists()).toBe(true)

    const errored = mountCard({ services: [], attentionServices: [], error: 'service api down' })
    expect(errored.get('[data-testid="hot-services-error"]').text()).toContain('service api down')
    await errored.get('[data-testid="hot-services-error"] button').trigger('click')
    expect(errored.emitted('retry')).toHaveLength(1)

    const empty = mountCard({ services: [], attentionServices: [] })
    expect(empty.get('[data-testid="hot-services-empty"]').exists()).toBe(true)
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountCard()
    expect(wrapper.text()).toContain('Service Activity')
    expect(wrapper.text()).toContain('Diagnose')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
