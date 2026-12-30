import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import HealthHero from './HealthHero.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const RouterLinkStub = { props: ['to'], template: '<a :href="to"><slot /></a>' }

function mountHero(props = {}) {
  return mount(HealthHero, {
    props: {
      services: 12,
      nodes: { all: 33, online: 20, offline: 5, failed: 3, pending: 5 },
      certs: 6,
      traffic: 3 * 1024 ** 3,
      showTraffic: true,
      ...props
    },
    global: { components: { RouterLink: RouterLinkStub }, stubs: { RouterLink: RouterLinkStub } }
  })
}

const stat = (wrapper, key) => wrapper.get(`[data-testid="health-stat-${key}"]`)
const value = (wrapper, key) => stat(wrapper, key).get('.health-stat__value').text()

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('HealthHero', () => {
  it('shows four key numbers and links healthy cards to their main pages', () => {
    const wrapper = mountHero({
      serviceSummary: { total: 12, web: 9, port: 3, by_status: { active: 12 }, attention: [] },
      nodes: { all: 5, online: 5, offline: 0, failed: 0, pending: 0, upgrade: 0 },
      certs: 6,
      expiringCerts: 0
    })
    expect(wrapper.findAll('li')).toHaveLength(4)
    expect(['services', 'nodes', 'certs', 'traffic'].map((key) => value(wrapper, key))).toEqual(['12', '5 / 5', '6', '3.00 GiB'])
    expect(['services', 'nodes', 'certs', 'traffic'].map((key) => stat(wrapper, key).attributes('href')))
      .toEqual(['/services', '/agents', '/certs', undefined])
    expect(['services', 'nodes', 'certs', 'traffic'].map((key) => stat(wrapper, key).classes().includes(`health-stat--${key}`)))
      .toEqual([true, true, true, true])
    // Precision v8 KPI cards drop bulky icon boxes and hidden spacer arrows so 390px titles never truncate.
    expect(wrapper.findAll('.health-stat__icon-badge')).toHaveLength(0)
    expect(wrapper.findAll('.health-stat__arrow')).toHaveLength(0)
    expect(wrapper.findAll('[data-testid="health-badge"]')).toHaveLength(0)
    expect(stat(wrapper, 'services').find('.health-stat__dot--success').exists()).toBe(true)
    expect(stat(wrapper, 'traffic').find('.health-stat__dot--accent').exists()).toBe(true)
    expect(stat(wrapper, 'services').text()).toContain('9 网站 · 3 端口')
    expect(stat(wrapper, 'nodes').text()).toContain('全部节点在线')
    expect(stat(wrapper, 'certs').text()).toContain('暂无临期证书')
    // One whole share each; traffic without a quota has nothing to compare with.
    expect(wrapper.findAll('.health-stat__bar-fill--success')).toHaveLength(3)
    expect(wrapper.findAll('.health-stat__bar-fill')).toHaveLength(3)
  })

  it('drills down to filtered pages and shows concise issue breakdowns when problems exist', () => {
    const wrapper = mountHero({
      serviceSummary: { total: 12, web: 10, port: 2, by_status: { active: 10, failed: 2 }, attention: [{ id: 1 }, { id: 2 }] },
      nodes: { all: 33, online: 20, offline: 5, failed: 3, pending: 5, upgrade: 2 },
      certs: 6,
      expiringCerts: 2,
      trafficSummary: { used: 3 * 1024 ** 3, quota: 4 * 1024 ** 3, percent: 75, exceeded: 0 }
    })
    expect(['services', 'nodes', 'certs', 'traffic'].map((key) => value(wrapper, key))).toEqual(['12', '28 / 33', '6', '3.00 GiB'])
    expect(['services', 'nodes', 'certs', 'traffic'].map((key) => stat(wrapper, key).attributes('href')))
      .toEqual(['/services?status=attention', '/agents?status=offline', '/certs?expiring=true', undefined])
    expect(stat(wrapper, 'services').attributes('data-tone')).toBe('danger')
    expect(stat(wrapper, 'services').get('[data-testid="health-badge"]').text()).toBe('2 异常')
    expect(stat(wrapper, 'services').text()).toContain('10 正常运行')
    // The bar splits healthy and failing shares instead of painting all of it red.
    expect(stat(wrapper, 'services').findAll('.health-stat__bar-fill').map((el) => [el.classes()[1], el.attributes('style')])).toEqual([
      ['health-stat__bar-fill--success', 'width: 83%;'],
      ['health-stat__bar-fill--danger', 'width: 17%;']
    ])
    expect(stat(wrapper, 'nodes').attributes('title')).toBe('5 个节点正在同步')
    expect(stat(wrapper, 'nodes').get('[data-testid="health-badge"]').text()).toBe('5 离线')
    expect(stat(wrapper, 'nodes').text()).toContain('3 同步异常')
    expect(stat(wrapper, 'nodes').text()).toContain('2 需升级')
    expect(stat(wrapper, 'certs').attributes('data-tone')).toBe('warning')
    expect(stat(wrapper, 'certs').get('[data-testid="health-badge"]').text()).toBe('2 临期')
    expect(stat(wrapper, 'certs').text()).toContain('4 张未临期')
    expect(stat(wrapper, 'traffic').attributes('data-tone')).toBe('warning')
    expect(stat(wrapper, 'traffic').text()).toContain('75%')
    expect(stat(mountHero({ nodes: { all: 2, online: 2, offline: 0, pending: 0 } }), 'nodes').attributes('title')).toBeUndefined()
  })

  it('drills down node card to failed or upgrade filters when no node is offline', () => {
    const failed = mountHero({ nodes: { all: 4, online: 2, offline: 0, failed: 2, pending: 0, upgrade: 0 } })
    expect(stat(failed, 'nodes').attributes('href')).toBe('/agents?status=failed')
    expect(stat(failed, 'nodes').attributes('data-tone')).toBe('warning')

    const upgrade = mountHero({ nodes: { all: 4, online: 4, offline: 0, failed: 0, pending: 0, upgrade: 1 } })
    expect(stat(upgrade, 'nodes').attributes('href')).toBe('/agents?status=upgrade')
    expect(stat(upgrade, 'nodes').attributes('data-tone')).toBe('warning')
  })

  it('excludes disabled and transitional services from the number running', () => {
    const hero = mountHero({ serviceSummary: { total: 12, by_status: { active: 3, failed: 2, pending: 3, disabled: 3, deleting: 1 } } })
    expect(stat(hero, 'services').text()).toContain('3 正常运行')
    expect(stat(hero, 'services').get('[data-testid="health-badge"]').text()).toBe('2 异常')
    const legacy = mountHero({ serviceSummary: { total: 12, by_status: { disabled: 12 } } })
    expect(stat(legacy, 'services').text()).toContain('0 正常运行')
  })

  it('uses the earliest known expiry and distinguishes capped nodes from total traffic', () => {
    const hero = mountHero({
      expiringCerts: 3,
      expiringItems: [{ not_after: '2030-06-30T12:00:00' }, {}, { not_after: '2030-05-11T10:00:00' }],
      trafficSummary: { mixed: true, limited: 2, percent: 26, quota: 4096 }
    })
    expect(stat(hero, 'certs').text()).toContain('5月11日')
    expect(stat(hero, 'traffic').text()).toContain('2 台已用配额 26%')
  })

  it('leaves the traffic number out when traffic statistics are off', () => {
    const wrapper = mountHero({ showTraffic: false })
    expect(wrapper.findAll('li')).toHaveLength(3)
    expect(wrapper.find('[data-testid="health-stat-traffic"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="health-hero"]').classes()).toContain('health-hero--three')
  })

  it('shows a dash for numbers that are not known', () => {
    const wrapper = mountHero({ services: null, nodes: null, certs: null, traffic: null })
    expect(['services', 'nodes', 'certs', 'traffic'].map((key) => value(wrapper, key))).toEqual(['—', '—', '—', '—'])
    expect(value(mountHero({ services: 0, traffic: 0 }), 'services')).toBe('0')
    expect(value(mountHero({ traffic: 0 }), 'traffic')).toBe('0 B')
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountHero({
      serviceSummary: { total: 12, web: 10, port: 2, by_status: { active: 11, degraded: 1 }, attention: [{ id: 1 }] },
      expiringCerts: 1,
      trafficSummary: { used: 3 * 1024 ** 3, quota: 4 * 1024 ** 3, percent: 75, exceeded: 1 }
    })
    expect(wrapper.text()).toContain('Traffic this cycle')
    expect(stat(wrapper, 'services').get('[data-testid="health-badge"]').text()).toBe('1 issue')
    expect(stat(wrapper, 'services').text()).toContain('11 healthy')
    expect(stat(wrapper, 'certs').get('[data-testid="health-badge"]').text()).toBe('1 expiring')
    expect(stat(wrapper, 'certs').text()).toContain('5 not expiring soon')
    expect(stat(wrapper, 'traffic').get('[data-testid="health-badge"]').text()).toBe('1 over quota')
    expect(stat(wrapper, 'traffic').text()).toContain('75% of 4.00 GiB quota')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('renders traffic as a semantic button that emits open-traffic and marks offline nodes subtly', async () => {
    const wrapper = mountHero()
    const trafficBtn = stat(wrapper, 'traffic')
    expect(trafficBtn.element.tagName).toBe('BUTTON')
    expect(trafficBtn.attributes('type')).toBe('button')
    expect(trafficBtn.attributes('href')).toBeUndefined()
    expect(trafficBtn.attributes('title')).toBe('查看流量排行')

    await trafficBtn.trigger('click')
    expect(wrapper.emitted('open-traffic')).toHaveLength(1)

    expect(stat(wrapper, 'nodes').attributes('data-tone')).toBe('warning')
    expect(stat(wrapper, 'nodes').find('.health-stat__dot--warning').exists()).toBe(true)

    const allOffline = mountHero({ nodes: { all: 3, online: 0, offline: 3, pending: 0 } })
    expect(stat(allOffline, 'nodes').attributes('data-tone')).toBe('danger')
    expect(stat(allOffline, 'nodes').find('.health-stat__dot--danger').exists()).toBe(true)

    const allHealthy = mountHero({ nodes: { all: 3, online: 3, offline: 0, pending: 0 } })
    expect(stat(allHealthy, 'nodes').attributes('data-tone')).toBeUndefined()
    expect(stat(allHealthy, 'nodes').find('.health-stat__dot--success').exists()).toBe(true)
    expect(stat(allHealthy, 'nodes').find('[data-testid="health-badge"]').exists()).toBe(false)
  })
})
