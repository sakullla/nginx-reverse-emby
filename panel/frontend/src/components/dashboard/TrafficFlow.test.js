import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import TrafficFlow from './TrafficFlow.vue'
import { buildTrafficFlow } from './flowModel'
import { serviceHeadline } from '../service/list/servicePresenter'
import { setLocale, t } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const RouterLinkStub = { name: 'RouterLink', props: ['to'], template: '<a :href="to"><slot /></a>' }

function service(id, agent, bytes, extra = {}) {
  return { id, name: `service-${id}`, status: 'active', entry_agent_id: agent, nodes: [{ agent_id: agent, name: `node-${agent}`, online: true }], traffic: { used_bytes: bytes }, ...extra }
}

const services = [
  service(1, 'a', 4096, { status: 'failed' }),
  service(2, 'b', 3072, { nodes: [{ agent_id: 'b', name: 'node-b', online: false }] }),
  service(3, 'hidden', 1024, { nodes: [] })
]

function mountFlow(props = {}) {
  return mount(TrafficFlow, {
    props: { status: 'ready', flow: buildTrafficFlow({ services, total: 3 }), ...props },
    global: { components: { RouterLink: RouterLinkStub }, stubs: { RouterLink: RouterLinkStub } }
  })
}

const activeRibbons = (wrapper) => wrapper.findAll('[data-testid="traffic-flow-ribbon"]').map((ribbon) => ribbon.classes().includes('is-active'))

afterEach(() => setLocale('zh-CN', { persist: false }))

describe('TrafficFlow', () => {
  it('links nodes and services, and failing services to their diagnostics', () => {
    const wrapper = mountFlow()
    const nodes = wrapper.findAll('[data-testid="traffic-flow-node"]')
    expect(nodes.map((node) => node.find('a').exists() && node.get('a').attributes('href'))).toEqual(['/agents/a', '/agents/b', false])
    expect(nodes[1].text()).toContain('离线')
    expect(nodes[1].get('.status-mark').attributes('data-tone')).toBe('danger')
    expect(wrapper.findAll('[data-testid="traffic-flow-service"]').map((row) => row.get('a').attributes('href')))
      .toEqual(['/services/1', '/services/2', '/services/3'])
    const diagnose = wrapper.findAll('[data-testid="traffic-flow-diagnose"]')
    expect(diagnose).toHaveLength(1)
    expect(diagnose[0].attributes()).toMatchObject({ href: '/services/1?tab=diagnostics', 'aria-label': '诊断 service-1' })
    expect(wrapper.findAll('.traffic-flow__ribbon--danger')).toHaveLength(1)
    expect(wrapper.get('[data-note="unnamed"]').text()).toContain('1 个节点的名称不可见')
  })

  it('highlights the routes of the node or service under the pointer or focus', async () => {
    const wrapper = mountFlow()
    const [first] = wrapper.findAll('[data-testid="traffic-flow-node"]')
    await first.trigger('mouseenter')
    expect(activeRibbons(wrapper)).toEqual([true, false, false])
    await first.trigger('mouseleave')
    expect(activeRibbons(wrapper)).toEqual([false, false, false])
    await wrapper.findAll('[data-testid="traffic-flow-service"]')[1].trigger('focusin')
    expect(activeRibbons(wrapper)).toEqual([false, true, false])
  })

  it('keeps "other nodes" and "other services" apart when highlighting', async () => {
    // Nodes 0-3 and services 0-6 are listed, the rest is folded.
    const many = Array.from({ length: 9 }, (_, index) => service(index + 1, `n${index}`, 900 - index * 100 + 50))
    const wrapper = mountFlow({ flow: buildTrafficFlow({ services: many, total: 9 }) })
    const count = () => activeRibbons(wrapper).filter(Boolean).length
    await wrapper.findAll('[data-testid="traffic-flow-node"]').at(-1).trigger('mouseenter')
    expect(count()).toBe(4)
    await wrapper.findAll('[data-testid="traffic-flow-service"]').at(-1).trigger('mouseenter')
    expect(count()).toBe(1)
  })

  it('tells services with the same name apart by node, address or ID', async () => {
    const entry = (host) => ({ kind: 'web', name: 'emby', entry: { frontend_url: host && `https://${host}` } })
    const texts = (list) => mountFlow({ flow: buildTrafficFlow({ services: list, total: list.length }) })
      .findAll('[data-testid="traffic-flow-service"] .traffic-flow__name').map((link) => link.text())
    expect(texts([service(1, 'a', 30, entry('one.test')), service(2, 'b', 20, entry('two.test')), service(3, 'c', 10)]))
      .toEqual(['emby · node-a', 'emby · node-b', 'service-3'])
    expect(texts([service(1, 'a', 30, entry('one.test')), service(2, 'a', 20, entry('two.test'))]))
      .toEqual(['emby · one.test', 'emby · two.test'])
    expect(texts([service(1, 'a', 30, entry('')), service(2, 'a', 20, entry(''))])).toEqual(['emby · #1', 'emby · #2'])

    // Also for a service whose node is folded into "other nodes".
    const many = Array.from({ length: 6 }, (_, index) => service(index + 1, `n${index}`, 900 - index * 100, { name: 'emby', status: 'failed' }))
    const wrapper = mountFlow({ flow: buildTrafficFlow({ services: many, total: 6 }) })
    expect(wrapper.findAll('[data-testid="traffic-flow-diagnose"]').map((link) => link.attributes('aria-label'))).toContain('诊断 emby · node-n5')
    await wrapper.get('[data-testid="traffic-flow-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="traffic-flow-table"]').text()).toContain('emby · node-n5')
  })

  it('offers the same numbers as a table', async () => {
    const wrapper = mountFlow()
    await wrapper.get('[data-testid="traffic-flow-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="traffic-flow-chart"]').exists()).toBe(false)
    const rows = wrapper.findAll('[data-testid="traffic-flow-table"] tbody tr').map((row) => row.findAll('td').map((cell) => cell.text()))
    expect(rows).toEqual([
      ['node-a', `service-1${serviceHeadline(services[0], t).label} 诊断`, '4.00 KiB', '50%'],
      ['node-b离线', 'service-2', '3.00 KiB', '38%'],
      ['hidden', 'service-3', '1.00 KiB', '13%']
    ])
  })

  it('explains every state without a chart and retries a failed load', async () => {
    const text = (props) => mountFlow(props).text()
    expect(text({ status: 'off', flow: null })).toContain('流量统计已关闭')
    expect(text({ flow: null })).toContain('还没有服务')
    expect(text({ flow: buildTrafficFlow({ services: [service(1, 'a', 0)] }) })).toContain('本期暂无流量')
    expect(text({ flow: buildTrafficFlow({ services: [{ id: 1 }] }) })).toContain('暂时没有服务流量数据')
    const failed = mountFlow({ status: 'error', flow: null, error: 'network down' })
    expect(failed.text()).toContain('network down')
    await failed.get('button').trigger('click')
    expect(failed.emitted('retry')).toHaveLength(1)
  })

  it('renders cleanly in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountFlow({ stale: true })
    expect(wrapper.text()).toContain('Traffic flow')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    await wrapper.get('[data-testid="traffic-flow-toggle"]').trigger('click')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    for (const props of [{ status: 'off', flow: null }, { status: 'error', flow: null }, { status: 'loading', flow: null }, { flow: null }]) {
      expect(collectLeakedChinese(mountFlow(props).element)).toEqual([])
    }
  })
})
