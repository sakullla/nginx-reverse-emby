import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import HealthHero from './HealthHero.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const RouterLinkStub = { props: ['to'], template: '<a :href="to"><slot /></a>' }

function mountHero(props = {}, slots = {}) {
  return mount(HealthHero, {
    props: {
      services: { total: 12, web: 9, port: 3 },
      nodes: { online: 4, total: 5 },
      certs: { total: 6, expiring: 2 },
      ...props
    },
    slots,
    global: { components: { RouterLink: RouterLinkStub }, stubs: { RouterLink: RouterLinkStub } }
  })
}

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('HealthHero', () => {
  it('says how many things need attention, toned by the top severity', () => {
    const wrapper = mountHero({ state: 'attention', attentionCount: 3, severity: 'danger' })
    expect(wrapper.get('[data-testid="health-hero-headline"]').text()).toBe('有 3 件事需要处理')
    expect(wrapper.classes()).toContain('health-hero--danger')
    expect(mountHero({ state: 'attention', attentionCount: 1, severity: 'warning' }).classes()).toContain('health-hero--warning')
  })

  it.each([
    ['clear', '一切正常', 'health-hero--success'],
    ['empty', '还没有发布服务', 'health-hero--accent'],
    ['error', '暂时无法获取运行状况', 'health-hero--warning'],
    ['loading', '正在检查运行状况…', 'health-hero--neutral'],
  ])('renders the %s state', (state, headline, toneClass) => {
    const wrapper = mountHero({ state })
    expect(wrapper.attributes('data-state')).toBe(state)
    expect(wrapper.get('[data-testid="health-hero-headline"]').text()).toBe(headline)
    expect(wrapper.classes()).toContain(toneClass)
  })

  it('shows the service, node and certificate numbers as links', () => {
    const wrapper = mountHero({ state: 'clear' })
    const services = wrapper.get('[data-testid="health-stat-services"]')
    expect(services.attributes('href')).toBe('/services')
    expect(services.text()).toContain('12')
    expect(services.text()).toContain('网站 9 · 端口 3')

    const nodes = wrapper.get('[data-testid="health-stat-nodes"]')
    expect(nodes.text()).toContain('4 / 5')
    expect(nodes.text()).toContain('1 个离线')
    expect(nodes.attributes('href')).toBe('/agents?status=offline')

    const certs = wrapper.get('[data-testid="health-stat-certs"]')
    expect(certs.text()).toContain('6')
    expect(certs.text()).toContain('2 个即将过期')
    expect(certs.attributes('href')).toBe('/certs?expiring=true')
  })

  it('counts only offline nodes as offline, like the attention list, and names sync-failed nodes apart', () => {
    // 33 nodes: 20 healthy, 5 offline, 3 sync failed, 5 pending sync.
    const wrapper = mountHero({ state: 'attention', attentionCount: 2, nodes: { online: 20, total: 33, offline: 5, failed: 3, pending: 5 } })
    const nodes = wrapper.get('[data-testid="health-stat-nodes"]')
    expect(nodes.text()).toContain('28 / 33')
    expect(nodes.get('[data-testid="health-stat-detail"]').text()).toBe('5 个离线 · 3 个同步失败')
    expect(nodes.text()).not.toContain('13 个离线')
    expect(nodes.attributes('href')).toBe('/agents?status=offline')
    expect(nodes.classes()).toContain('health-stat--warn')
  })

  it('links to the failed nodes when none is offline', () => {
    const nodes = mountHero({ state: 'attention', nodes: { online: 4, total: 5, offline: 0, failed: 1, pending: 0 } }).get('[data-testid="health-stat-nodes"]')
    expect(nodes.text()).toContain('5 / 5')
    expect(nodes.text()).toContain('1 个同步失败')
    expect(nodes.text()).not.toContain('离线')
    expect(nodes.attributes('href')).toBe('/agents?status=failed')
  })

  it('shows a dash for numbers that failed to load and positive details when healthy', () => {
    const wrapper = mountHero({
      state: 'clear',
      services: { total: null, web: 0, port: 0 },
      nodes: { online: 3, total: 3 },
      certs: { total: 4, expiring: 0 }
    })
    expect(wrapper.get('[data-testid="health-stat-services"]').text()).toContain('—')
    expect(wrapper.get('[data-testid="health-stat-nodes"]').text()).toContain('全部在线')
    expect(wrapper.get('[data-testid="health-stat-nodes"]').attributes('href')).toBe('/agents')
    expect(wrapper.get('[data-testid="health-stat-certs"]').text()).toContain('均在有效期内')
  })

  it('keeps each part of a multi-part detail on one line so narrow cells never break inside "网站 420"', () => {
    const wrapper = mountHero({ state: 'clear', services: { total: 559, web: 420, port: 139 } })
    const detail = wrapper.get('[data-testid="health-stat-services"] [data-testid="health-stat-detail"]')
    expect(detail.text()).toBe('网站 420 · 端口 139')
    const parts = detail.findAll('.health-stat__detail-part')
    expect(parts.map((part) => part.text())).toEqual(['网站 420', '端口 139'])

    // Single-part details keep normal wrapping (no nowrap part).
    const certs = wrapper.get('[data-testid="health-stat-certs"] [data-testid="health-stat-detail"]')
    expect(certs.findAll('.health-stat__detail-part')).toHaveLength(0)

    setLocale('en-US', { persist: false })
    const en = mountHero({ state: 'clear', services: { total: 559, web: 420, port: 139 } })
    const enParts = en.get('[data-testid="health-stat-services"]').findAll('.health-stat__detail-part')
    expect(enParts.map((part) => part.text())).toEqual(['Web 420', 'Port 139'])
  })

  it('renders the attention list slot under the summary', () => {
    const wrapper = mountHero({ state: 'attention', attentionCount: 1 }, { default: '<ul data-testid="slot-list"></ul>' })
    expect(wrapper.find('.health-hero__body [data-testid="slot-list"]').exists()).toBe(true)
    expect(mountHero({ state: 'clear' }).find('.health-hero__body').exists()).toBe(false)
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    for (const state of ['attention', 'clear', 'empty', 'error', 'loading']) {
      const wrapper = mountHero({ state, attentionCount: 2, severity: 'warning' })
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    }
    expect(mountHero({ state: 'clear' }).text()).toContain('All clear')
  })
})
