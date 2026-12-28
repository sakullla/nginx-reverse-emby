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
  it('shows four key numbers and links the ones that have a page', () => {
    const wrapper = mountHero()
    expect(wrapper.findAll('li')).toHaveLength(4)
    expect(['services', 'nodes', 'certs', 'traffic'].map((key) => value(wrapper, key))).toEqual(['12', '28 / 33', '6', '3.00 GiB'])
    expect(['services', 'nodes', 'certs', 'traffic'].map((key) => stat(wrapper, key).attributes('href')))
      .toEqual(['/services', '/agents', '/certs', undefined])
  })

  it('counts connected nodes as online and only mentions syncing ones in the hint', () => {
    const wrapper = mountHero()
    // 33 nodes: 20 healthy, 5 offline, 3 sync failed, 5 pending sync.
    expect(stat(wrapper, 'nodes').attributes('title')).toBe('5 个节点正在同步')
    // Problems are reported by the attention list, not repeated here.
    expect(wrapper.text()).not.toContain('离线')
    expect(wrapper.text()).not.toContain('失败')
    expect(stat(mountHero({ nodes: { all: 2, online: 2, offline: 0, pending: 0 } }), 'nodes').attributes('title')).toBeUndefined()
  })

  it('leaves the traffic number out when traffic statistics are off', () => {
    const wrapper = mountHero({ showTraffic: false })
    expect(wrapper.findAll('li')).toHaveLength(3)
    expect(wrapper.find('[data-testid="health-stat-traffic"]').exists()).toBe(false)
  })

  it('shows a dash for numbers that are not known', () => {
    const wrapper = mountHero({ services: null, nodes: null, certs: null, traffic: null })
    expect(['services', 'nodes', 'certs', 'traffic'].map((key) => value(wrapper, key))).toEqual(['—', '—', '—', '—'])
    expect(value(mountHero({ services: 0, traffic: 0 }), 'services')).toBe('0')
    expect(value(mountHero({ traffic: 0 }), 'traffic')).toBe('0 B')
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountHero()
    expect(wrapper.text()).toContain('Traffic this cycle')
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
    expect(stat(allHealthy, 'nodes').find('.health-stat__dot').exists()).toBe(false)
  })
})
