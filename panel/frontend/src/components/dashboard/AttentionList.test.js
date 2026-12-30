import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import AttentionList from './AttentionList.vue'
import { buildAttentionItems } from './attentionItems'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const RouterLinkStub = {
  name: 'RouterLink',
  props: ['to'],
  template: '<a :href="typeof to === \'string\' ? to : JSON.stringify(to)"><slot /></a>'
}

function mountList(props) {
  return mount(AttentionList, {
    props,
    global: { components: { RouterLink: RouterLinkStub }, stubs: { RouterLink: RouterLinkStub } }
  })
}

const emptyAttention = {
  offline: { count: 0, agent_ids: [], affected_services: [] },
  blocked: { count: 0, agent_ids: [], affected_services: [] },
  expiring_certs: { count: 0, items: [] },
  sync_failed: { count: 0, agent_ids: [], affected_services: [] },
  services: { total: 2, web: 1, port: 1, by_status: { active: 2 }, attention: [] }
}

const busyAttention = {
  offline: { count: 2, agent_ids: ['edge-1', 'edge-2'], affected_services: [{ id: 10, name: 'Emby', kind: 'web' }, { id: 10 }, { id: 12 }] },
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

const upgradeAgent = { id: 'edge-hk', name: '香港', status: 'online', config_blocked: 'needs_upgrade', needs_upgrade: true }
const upgradeFleet = { upgrade: { count: 1, nodes: [upgradeAgent] } }

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('buildAttentionItems', () => {
  it('keeps the six sources and their deep links, sorted danger > warning', () => {
    const items = buildAttentionItems(busyAttention, upgradeFleet)
    expect(items.map((item) => [item.key, item.severity])).toEqual([
      ['services', 'danger'],
      ['offline', 'danger'],
      ['blocked', 'danger'],
      ['sync', 'danger'],
      ['certs', 'warning'],
      ['upgrade', 'warning']
    ])
    const byKey = Object.fromEntries(items.map((item) => [item.key, item]))
    expect(byKey.offline).toMatchObject({ count: 2, affected: 2, to: '/agents?status=offline' })
    expect(byKey.blocked).toMatchObject({ count: 1, to: '/agents/edge-b' })
    expect(byKey.sync).toMatchObject({ count: 2, to: '/agents?status=failed' })
    expect(byKey.services).toMatchObject({ count: 2, to: '/services?status=attention' })
    expect(byKey.upgrade).toMatchObject({ count: 1, to: '/agents/edge-hk' })
    expect(byKey.certs).toMatchObject({ count: 3, affected: 1, to: '/certs?expiring=true' })
  })

  it('links a single service or agent directly to its detail page', () => {
    const single = buildAttentionItems({
      ...emptyAttention,
      sync_failed: { count: 1, agent_ids: ['edge-9'], affected_services: [] },
      services: { total: 1, web: 1, port: 0, by_status: { failed: 1 }, attention: [{ id: 42, name: 'Media', kind: 'web' }] }
    })
    expect(single.find((item) => item.key === 'services').to).toBe('/services/42')
    expect(single.find((item) => item.key === 'sync').to).toBe('/agents/edge-9')
  })

  it('uses the aggregate issue count if the summary only includes one example', () => {
    const [item] = buildAttentionItems({
      services: { total: 8, by_status: { failed: 2, degraded: 3 }, attention: [{ id: 10 }] }
    })
    expect(item).toMatchObject({ count: 5, to: '/services?status=attention' })
  })

  it('derives the multi-service link from the single non-zero problem status', () => {
    const twoItems = [{ id: 10 }, { id: 11 }]
    const target = (byStatus) => buildAttentionItems({
      ...emptyAttention,
      services: { total: 4, web: 2, port: 2, by_status: byStatus, attention: twoItems }
    })[0].to
    expect(target({ active: 2, blocked: 2 })).toBe('/services?status=blocked')
    expect(target({ active: 2, degraded: 2 })).toBe('/services?status=degraded')
    expect(target({ active: 2, failed: 2 })).toBe('/services?status=failed')
    expect(target({ active: 2, degraded: 1, blocked: 1 })).toBe('/services?status=attention')
  })

  it('returns nothing when healthy and keeps agent upgrade rows without attention data', () => {
    expect(buildAttentionItems(emptyAttention, {})).toEqual([])
    expect(buildAttentionItems(null, upgradeFleet).map((item) => item.key)).toEqual(['upgrade'])
  })

  it('names nodes from the node list and falls back to known names for the reported ids', () => {
    const items = buildAttentionItems(busyAttention, {
      offline: { count: 2, nodes: [{ id: 'edge-1', name: '北京' }, { id: 'edge-2' }] },
      names: new Map([['edge-b', '上海'], ['edge-3', '广州']])
    })
    const nodes = Object.fromEntries(items.map((item) => [item.key, item.nodes]))
    expect(nodes.offline).toEqual([{ id: 'edge-1', name: '北京' }, { id: 'edge-2', name: 'edge-2' }])
    expect(nodes.blocked).toEqual([{ id: 'edge-b', name: '上海' }])
    expect(nodes.sync).toEqual([{ id: 'edge-3', name: '广州' }])
    expect(nodes.certs).toEqual([])
  })

  it('still reports offline and failed nodes when the attention summary is missing', () => {
    const items = buildAttentionItems(null, {
      offline: { count: 9, nodes: [{ id: 'a' }] },
      sync: { count: 1, nodes: [{ id: 'b' }] },
      upgrade: { count: 4, nodes: [upgradeAgent] }
    })
    expect(items.map((item) => [item.key, item.count, item.to])).toEqual([
      ['offline', 9, '/agents?status=offline'],
      ['sync', 1, '/agents/b'],
      ['upgrade', 4, '/agents?status=upgrade']
    ])
  })
})

describe('AttentionList', () => {
  it('links up to three node names per row, then the filtered node list', () => {
    const nodes = Array.from({ length: 6 }, (_, index) => ({ id: `n/${index}`, name: `node-${index}` }))
    const wrapper = mountList({ items: buildAttentionItems(emptyAttention, { offline: { count: 9, nodes } }) })
    const row = wrapper.get('[data-testid="attention-offline"]')
    const links = row.findAll('[data-testid="attention-node"]')
    expect(links.map((link) => link.text())).toEqual(['node-0', 'node-1', 'node-2'])
    expect(links[0].attributes('href')).toBe('/agents/n%2F0')
    const more = row.get('[data-testid="attention-more-offline"]')
    expect(more.text()).toBe('还有 6 个')
    expect(more.attributes('href')).toBe('/agents?status=offline')
  })

  it('explains a failed node lookup and retries it apart from the summary', async () => {
    const wrapper = mountList({ nodesError: 'network down' })
    const error = wrapper.get('[data-testid="dashboard-agents-error"]')
    expect(error.attributes('role')).toBe('alert')
    expect(error.text()).toContain('节点列表加载失败')
    expect(error.text()).toContain('network down')
    await error.get('button').trigger('click')
    expect(wrapper.emitted('retry-nodes')).toHaveLength(1)
    expect(wrapper.emitted('retry')).toBeUndefined()
    expect(wrapper.find('[data-testid="attention-clear"]').exists()).toBe(false)
  })

  it('offers to add a node when there is none', () => {
    const empty = mountList({ noNodes: true }).get('[data-testid="dashboard-empty-nodes"]')
    expect(empty.text()).toContain('还没有节点')
    expect(empty.get('a').attributes('href')).toBe('/agents')
  })

  it('renders one row per item with status dot, impact and an inline action', () => {
    const wrapper = mountList({ items: buildAttentionItems(busyAttention, upgradeFleet) })
    const rows = wrapper.findAll('[data-testid^="attention-"][data-severity]')
    expect(rows.map((row) => row.attributes('data-testid'))).toEqual([
      'attention-services', 'attention-offline', 'attention-blocked', 'attention-sync', 'attention-certs', 'attention-upgrade'
    ])

    const offline = wrapper.get('[data-testid="attention-offline"]')
    expect(offline.classes()).toContain('attention-row--interactive')
    expect(offline.classes()).toContain('attention-row--danger')
    expect(offline.get('.attention-row__dot').classes()).toContain('attention-row__dot--danger')
    expect(offline.get('.attention-row__dot').attributes('aria-hidden')).toBe('true')
    expect(offline.find('.attention-row__icon-box').exists()).toBe(false)
    expect(offline.get('[data-testid="attention-row-cta"]').text()).toBe('查看')
    expect(wrapper.get('[data-testid="attention-services"] [data-testid="attention-row-cta"]').text()).toBe('排查')
    expect(wrapper.get('[data-testid="attention-sync"] [data-testid="attention-row-cta"]').text()).toBe('重试')
    expect(wrapper.get('[data-testid="attention-blocked"] [data-testid="attention-row-cta"]').text()).toBe('校准')
    expect(wrapper.get('[data-testid="attention-certs"] [data-testid="attention-row-cta"]').text()).toBe('续签')
    expect(wrapper.get('[data-testid="attention-upgrade"] [data-testid="attention-row-cta"]').text()).toBe('升级')
    expect(wrapper.get('.attention-list__count').text()).toBe('6')
    expect(wrapper.get('.attention-list__count').classes()).toContain('attention-list__count--danger')
    expect(offline.text()).toContain('2 个节点离线')
    expect(offline.text()).toContain('影响 2 个服务')
    expect(offline.text()).toContain('严重')
    const action = offline.get('[data-testid="attention-action-offline"]')
    expect(action.attributes('href')).toBe('/agents?status=offline')
    expect(action.attributes('title')).toBe('查看节点')

    const upgrade = wrapper.get('[data-testid="attention-upgrade"]')
    expect(upgrade.text()).toContain('1 个节点需要升级')
    expect(upgrade.get('[data-testid="attention-node"]').text()).toBe('香港')
    expect(upgrade.get('[data-testid="attention-action-upgrade"]').attributes('href')).toBe('/agents/edge-hk')

    expect(wrapper.get('[data-testid="attention-action-certs"]').attributes('href')).toBe('/certs?expiring=true')
    expect(wrapper.get('[data-testid="attention-action-services"]').attributes('href')).toBe('/services?status=attention')
  })

  it('renders a refined positive status strip when nothing needs attention', () => {
    const wrapper = mountList({ items: [] })
    expect(wrapper.get('.attention-clear__title').text()).toBe('运行正常')
    expect(wrapper.get('[data-testid="attention-alerts-link"]').attributes('href')).toBe('/notifications')
    expect(wrapper.find('[data-testid="attention-list"]').exists()).toBe(false)
    expect(wrapper.find('li').exists()).toBe(false)
    expect(wrapper.find('[data-testid="attention-error"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="attention-loading"]').exists()).toBe(false)
  })

  it('shows a loading placeholder while nothing is known yet', () => {
    const wrapper = mountList({ items: [], loading: true })
    const loading = wrapper.get('[data-testid="attention-loading"]')
    expect(loading.attributes('role')).toBe('status')
    const shimmers = loading.findAll('.attention-list__shimmer')
    expect(shimmers).toHaveLength(2)
    expect(shimmers.every((el) => el.classes().includes('skeleton'))).toBe(true)
  })

  it('surfaces a load failure with retry, next to agent-derived rows', async () => {
    const wrapper = mountList({ items: buildAttentionItems(null, upgradeFleet), error: true })
    expect(wrapper.find('[data-testid="attention-upgrade"]').exists()).toBe(true)
    const error = wrapper.get('[data-testid="attention-error"]')
    expect(error.attributes('role')).toBe('alert')
    expect(error.text()).toContain('无法获取集群状态')
    await wrapper.get('[data-testid="attention-retry"]').trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const fleet = { upgrade: { count: 5, nodes: [{ ...upgradeAgent, name: 'Hong Kong' }] } }
    const wrapper = mountList({ items: buildAttentionItems(busyAttention, fleet) })
    expect(wrapper.text()).toContain('2 nodes offline')
    expect(wrapper.text()).toContain('Affects 2 services')
    expect(wrapper.text()).toContain('Traffic blocked on 1 node')
    expect(wrapper.get('[data-testid="attention-certs"]').text()).toContain('Affects 1 service')
    expect(wrapper.get('[data-testid="attention-action-upgrade"]').attributes('title')).toBe('Upgrade guide')
    expect(wrapper.get('[data-testid="attention-services"] [data-testid="attention-row-cta"]').text()).toBe('Inspect')
    expect(wrapper.get('[data-testid="attention-certs"] [data-testid="attention-row-cta"]').text()).toBe('Renew')
    expect(wrapper.get('[data-testid="attention-more-upgrade"]').text()).toBe('4 more')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    for (const props of [{ error: true }, { nodesError: 'x' }, { noNodes: true }, { loading: true }, {}]) {
      expect(collectLeakedChinese(mountList(props).element)).toEqual([])
    }
    expect(mountList({}).get('.attention-clear__title').text()).toBe('All healthy')
  })
})
