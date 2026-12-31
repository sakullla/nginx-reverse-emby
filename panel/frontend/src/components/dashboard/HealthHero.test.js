import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import HealthHero from './HealthHero.vue'
import { setLocale, t } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const RouterLinkStub = { props: ['to'], template: '<a :href="to"><slot /></a>' }

function mountHero(props = {}) {
  return mount(HealthHero, {
    props: {
      services: 12,
      serviceSummary: { total: 12, by_status: { active: 12 } },
      nodes: { all: 33, online: 20, offline: 5, failed: 3, pending: 5 },
      certs: 6,
      traffic: 3 * 1024 ** 3,
      ...props
    },
    global: { components: { RouterLink: RouterLinkStub }, stubs: { RouterLink: RouterLinkStub } }
  })
}

const KEYS = ['services', 'nodes', 'certs', 'traffic']
const stat = (wrapper, key) => wrapper.get(`[data-testid="health-stat-${key}"]`)
const value = (wrapper, key) => stat(wrapper, key).get('.health-stat__value').text()
const legend = (wrapper, key) => stat(wrapper, key).findAll('[data-part]')
  .map((part) => [part.text(), part.find('.status-mark').exists() ? part.get('.status-mark').attributes('data-tone') : ''])
const bar = (wrapper, key) => stat(wrapper, key).findAll('.health-stat__fill')
  .map((part) => [part.classes().at(-1).replace('health-stat__fill--', ''), Number(part.element.style.flexGrow)])

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('HealthHero', () => {
  it('shows four totals that open the matching unfiltered page', () => {
    const wrapper = mountHero()
    expect(wrapper.findAll('[data-testid="health-hero"] > li')).toHaveLength(4)
    expect(KEYS.map((key) => value(wrapper, key))).toEqual(['12', '28 / 33 在线', '6', '3.00 GiB'])
    expect(KEYS.map((key) => stat(wrapper, key).attributes('href'))).toEqual(['/services', '/agents', '/certs?agentId=__all__', undefined])
  })

  it('opens the status breakdown without claiming that an active config proves service health', async () => {
    const wrapper = mountHero({
      serviceSummary: { by_status: { active: 3, failed: 2, blocked: 1, degraded: 1, pending: 2, disabled: 2, deleting: 1 } },
      expiringCerts: 2
    })
    const toggle = wrapper.get('[data-testid="health-toggle"]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(legend(wrapper, 'services')).toEqual([
      ['3 配置已生效', 'neutral'], ['2 待生效', 'info'], ['1 删除中', 'info'], ['1 变更未下发', 'warning'],
      ['1 部分生效', 'warning'], ['2 失败', 'danger'], ['2 已停用', 'neutral']
    ])
    expect(legend(wrapper, 'nodes')).toEqual([[`20 ${t('agents.impact.normal')}`, 'neutral'], ['5 同步中', 'info'], ['3 同步失败', 'warning'], ['5 离线', 'danger']])
    expect(legend(wrapper, 'certs')).toEqual([['2 即将过期', 'warning'], ['4 其他（可能含已过期）', 'neutral']])
    expect(bar(wrapper, 'nodes')).toEqual([['neutral', 20], ['info', 5], ['warning', 3], ['danger', 5]])
    expect(bar(wrapper, 'services').reduce((sum, [, count]) => sum + count, 0)).toBe(12)
  })

  it('never reports services of an unlisted state as normal', () => {
    expect(legend(mountHero({ serviceSummary: { by_status: { failed: 2 } } }), 'services'))
      .toEqual([['2 失败', 'danger'], ['10 其他', 'neutral']])
    expect(legend(mountHero({ serviceSummary: null }), 'services')).toEqual([['12 其他', 'neutral']])
  })

  it('never shows a certificate the summary says nothing about as normal', () => {
    // One expired certificate: total 1, expiring 0.
    const wrapper = mountHero({ certs: 1, expiringCerts: 0 })
    expect(legend(wrapper, 'certs')).toEqual([['1 其他（可能含已过期）', 'neutral']])
    expect(bar(wrapper, 'certs')).toEqual([['neutral', 1]])
  })

  it('compares traffic with the quota only when there is one', () => {
    const none = mountHero({ trafficSummary: { quota: null, percent: null, limited: 0, exceeded: 0 } })
    expect(bar(none, 'traffic')).toEqual([])
    expect(legend(none, 'traffic')).toEqual([['未设置额度', '']])

    const capped = mountHero({ trafficSummary: { quota: 4096, percent: 26, limited: 2, exceeded: 1 } })
    expect(bar(capped, 'traffic')).toEqual([['meter', 26], ['track', 74]])
    expect(legend(capped, 'traffic')).toEqual([['1 台超额', 'danger'], ['2 台设了额度，已用 26%', '']])
    expect(bar(mountHero({ trafficSummary: { quota: 4096, percent: 100, limited: 1 } }), 'traffic')).toEqual([['danger', 100]])
  })

  it('opens the traffic ranking, except when statistics are off', async () => {
    const wrapper = mountHero()
    expect(stat(wrapper, 'traffic').element.tagName).toBe('BUTTON')
    await stat(wrapper, 'traffic').trigger('click')
    expect(wrapper.emitted('open-traffic')).toHaveLength(1)

    const off = mountHero({ trafficOff: true, traffic: null })
    expect(stat(off, 'traffic').element.tagName).toBe('DIV')
    expect(stat(off, 'traffic').text()).toContain('流量统计已关闭')
    await stat(off, 'traffic').trigger('click')
    expect(off.emitted('open-traffic')).toBeUndefined()
  })

  it('shows a dash for numbers that are not known and says which failed to load', () => {
    const wrapper = mountHero({ services: null, nodes: null, certs: null, traffic: null, failed: ['nodes'] })
    expect(KEYS.map((key) => value(wrapper, key))).toEqual(['—', '—', '—', '—'])
    expect(KEYS.map((key) => stat(wrapper, key).text().includes('加载失败'))).toEqual([false, true, false, false])
    const zero = mountHero({ services: 0, traffic: 0, certs: 0, nodes: { all: 0, online: 0, offline: 0 } })
    expect(KEYS.map((key) => value(zero, key))).toEqual(['0', '0', '0', '0 B'])
    expect(stat(zero, 'services').text()).toContain('尚未发布服务')
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountHero({
      serviceSummary: { by_status: { active: 11, degraded: 1 } },
      expiringCerts: 1,
      trafficSummary: { quota: 4096, percent: 75, limited: 1, exceeded: 1 }
    })
    expect(wrapper.text()).toContain('Traffic this cycle')
    expect(stat(wrapper, 'services').text()).toContain('1 Degraded')
    expect(stat(wrapper, 'nodes').text()).toContain('28 / 33 online')
    expect(stat(wrapper, 'traffic').text()).toContain('75% used on 1 capped node')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    expect(collectLeakedChinese(mountHero({ trafficOff: true, failed: KEYS, services: null }).element)).toEqual([])
  })
})
