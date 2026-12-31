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
    attachTo: document.body,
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
  expiring_certs: {
    count: 3,
    items: [
      { id: 1, domain: 'media.example.com', not_after: '2030-06-30T12:00:00', affected_services: [{ id: 10, name: 'Emby', kind: 'web' }] },
      { id: 2, domain: 'b.example.com', not_after: '2030-05-11T10:00:00' },
      { id: 3, domain: 'c.example.com' }
    ]
  },
  sync_failed: { count: 2, agent_ids: ['edge-1', 'edge-3'], affected_services: [{ id: 12 }] },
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
const byKey = (items) => Object.fromEntries(items.map((item) => [item.key, item]))

afterEach(() => {
  setLocale('zh-CN', { persist: false })
  document.body.innerHTML = ''
})

describe('buildAttentionItems', () => {
  it('separates what affects access now from what needs planning', () => {
    const items = buildAttentionItems(busyAttention, upgradeFleet)
    expect(items.map((item) => [item.key, item.group, item.tone])).toEqual([
      ['services', 'impact', 'danger'],
      ['offline', 'impact', 'danger'],
      ['blocked', 'impact', 'danger'],
      ['undelivered', 'plan', 'warning'],
      ['sync', 'plan', 'warning'],
      ['certs', 'plan', 'warning'],
      ['upgrade', 'plan', 'warning']
    ])
    const rows = byKey(items)
    expect(rows.services).toMatchObject({ count: 1, to: '/services?status=failed' })
    expect(rows.undelivered).toMatchObject({ count: 1, to: '/services?status=blocked' })
    expect(rows.offline).toMatchObject({ count: 2, affected: 2, to: '/agents?status=offline' })
    expect(rows.blocked).toMatchObject({ count: 1, to: '/agents/edge-b?tab=traffic', cta: 'quota' })
    expect(rows.sync).toMatchObject({ count: 2, to: '/agents?status=failed' })
    expect(rows.upgrade).toMatchObject({ count: 1, to: '/agents/edge-hk' })
    expect(rows.certs).toMatchObject({ count: 3, affected: 1, to: '/certs?agentId=__all__', expiresAt: Date.parse('2030-05-11T10:00:00') })
  })

  it('names services only when their state is known, and then links a single one directly', () => {
    const unknown = byKey(buildAttentionItems(busyAttention))
    expect(unknown.services.links).toEqual([])
    const known = byKey(buildAttentionItems(busyAttention, { statuses: new Map([[10, 'failed'], [11, 'blocked']]) }))
    expect(known.services).toMatchObject({ to: '/services/10', links: [{ label: 'Emby', to: '/services/10' }] })
    expect(known.undelivered).toMatchObject({ to: '/services/11', links: [{ label: 'MC' }] })
    // Only one kind of problem: every listed service has it.
    const single = byKey(buildAttentionItems({ ...emptyAttention, services: { by_status: { failed: 1 }, attention: [{ id: 42, name: 'Media' }] } }))
    expect(single.services.to).toBe('/services/42')
  })

  it('names the rest once every service of one kind is known, and never guesses', () => {
    const attention = [{ id: 1, name: 'A' }, { id: 2, name: 'B' }, { id: 3, name: 'C' }]
    const names = (statuses, listed = attention) => {
      const rows = byKey(buildAttentionItems(
        { ...emptyAttention, services: { by_status: { failed: 1, blocked: 2 }, attention: listed } },
        { statuses: new Map(statuses) }
      ))
      return [rows.services, rows.undelivered].map((row) => row.links.map((link) => link.label))
    }
    expect(names([[1, 'failed']])).toEqual([['A'], ['B', 'C']])
    expect(names([[2, 'blocked'], [3, 'blocked']])).toEqual([['A'], ['B', 'C']])
    expect(names([])).toEqual([[], []])
    expect(names([[2, 'blocked']])).toEqual([[], ['B']])
    // The references do not add up to the counts: only known states count.
    expect(names([[1, 'failed']], attention.slice(0, 2))).toEqual([['A'], []])
  })

  it('opens a list that holds exactly the counted services', () => {
    const services = (byStatus) => byKey(buildAttentionItems({ ...emptyAttention, services: { by_status: byStatus, attention: [] } })).services
    expect(services({ failed: 2 })).toMatchObject({ to: '/services?status=failed', tone: 'danger' })
    expect(services({ degraded: 2 })).toMatchObject({ to: '/services?status=degraded', tone: 'warning' })
    expect(services({ failed: 2, degraded: 3 })).toMatchObject({ count: 5, to: '/services?status=impaired', cta: 'services' })
    // "attention" would also list the undelivered ones.
    const mixed = services({ failed: 2, degraded: 3, blocked: 4 })
    expect(mixed).toMatchObject({ count: 5, to: '/services?status=impaired', cta: 'services' })
    expect(mixed.parts.map((part) => [part.key, part.count, part.to])).toEqual([
      ['failed', 2, '/services?status=failed'], ['degraded', 3, '/services?status=degraded']
    ])
    expect(services({ blocked: 4 })).toBeUndefined()
  })

  it('still reports listed services when the summary has no counts', () => {
    const [item] = buildAttentionItems({ services: { attention: [{ id: 1, name: 'A' }, { id: 2, name: 'B' }] } })
    expect(item).toMatchObject({ key: 'review', count: 2, to: '/services?status=attention' })
  })

  it('links every blocked node because the node list has no such filter', () => {
    const ids = ['b1', 'b2', 'b3', 'b4', 'b5']
    const [item] = buildAttentionItems({ ...emptyAttention, blocked: { count: 5, agent_ids: ids } }, { names: new Map([['b1', '上海']]) })
    expect(item.to).toBe('')
    expect(item.links.map((link) => [link.label, link.to])).toEqual([
      ['上海', '/agents/b1?tab=traffic'], ...ids.slice(1).map((id) => [id, `/agents/${id}?tab=traffic`])
    ])
  })

  it('returns nothing when healthy and keeps node rows without attention data', () => {
    expect(buildAttentionItems(emptyAttention, {})).toEqual([])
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

  it('names nodes from the node list and falls back to known names for the reported ids', () => {
    const rows = byKey(buildAttentionItems(busyAttention, {
      offline: { count: 2, nodes: [{ id: 'edge-1', name: '北京' }, { id: 'edge-2' }] },
      names: new Map([['edge-3', '广州']])
    }))
    expect(rows.offline.links.map((link) => link.label)).toEqual(['北京', 'edge-2'])
    expect(rows.sync.links.map((link) => link.label)).toEqual(['广州'])
  })
})

describe('AttentionList', () => {
  it('expands an ID union without counting duplicate names, shared nodes or future maintenance twice', async () => {
    const refs = Array.from({ length: 16 }, (_, index) => ({ id: index + 1, name: 'Emby' }))
    const snapshot = {
      services: {
        by_status: { failed: 1, blocked: 1 }, impaired: [refs[0]], blocked: [{ id: 200 }],
        attention: [refs[0], { id: 200 }, { id: '1' }]
      },
      offline: { count: 1, agent_ids: ['A'], affected_services: refs },
      blocked: { count: 1, agent_ids: ['B'], affected_services: [{ id: '1' }, refs[1]] },
      sync_failed: { count: 1, agent_ids: ['C'], affected_services: [{ id: 201 }] }
    }
    const wrapper = mountList({ items: buildAttentionItems(snapshot) })
    const scope = wrapper.get('[data-testid="attention-scope"]')
    expect(scope.text()).toBe('关联 16 个服务')
    await scope.trigger('click')
    const links = () => wrapper.findAll('[data-testid="attention-related"]')
    expect(links()).toHaveLength(12)
    await wrapper.get('[data-testid="attention-related-more"]').trigger('click')
    await wrapper.vm.$nextTick()
    expect(document.activeElement.textContent).toBe('Emby · #13')
    expect(links().map(link => link.attributes('href'))).toEqual(refs.map(ref => `/services/${ref.id}`))
    await scope.trigger('click')
    expect(links()).toHaveLength(0)
  })

  it('opens the exact expiring certificate without applying the broader list expiry filter', async () => {
    const items = buildAttentionItems({ ...busyAttention, expiring_certs: {
      count: 1, items: [{ id: 17, domain: 'media.example', affected_services: [{ id: 10 }] }]
    } })
    const wrapper = mountList({ items })
    const action = () => wrapper.get('[data-testid="attention-action-certs"]')
    expect(action().attributes('href')).toBe('/certs?search=%23id%3D17')
    await wrapper.get('[data-testid="attention-toggle-plan"]').trigger('click')
    expect(action().attributes('href')).toBe('/certs?search=%23id%3D17')
    const link = wrapper.get('[data-testid="attention-certs"] [data-testid="attention-link"]')
    expect(link.text()).toContain('media.example')
    expect(link.attributes('href')).toBe(action().attributes('href'))
  })

  it('opens exact certificate links in batches and distinguishes shared domains from the whole inventory', async () => {
    const certs = Array.from({ length: 18 }, (_, i) => ({ id: i + 1, domain: 'same.example' }))
    const items = buildAttentionItems({ ...busyAttention, expiring_certs: { count: 18, items: certs } })
    const wrapper = mountList({ items })
    const row = () => wrapper.get('[data-testid="attention-certs"]')
    const links = () => row().findAll('[data-testid="attention-link"]')
    await row().get('[data-testid="attention-action-certs"]').trigger('click')
    await wrapper.vm.$nextTick()
    expect(links()).toHaveLength(3)
    expect(document.activeElement).toBe(links()[0].element)
    expect(links()[1].text()).toContain('same.example · #2')
    expect(row().get('[data-testid="attention-action-certs"]').text()).toBe('全部证书')
    expect(row().get('[data-testid="attention-action-certs"]').attributes('href')).toBe('/certs?agentId=__all__')
    await row().get('[data-testid="attention-expand-certs"]').trigger('click')
    await wrapper.vm.$nextTick()
    expect(links()).toHaveLength(15)
    expect(document.activeElement).toBe(links()[3].element)
    await row().get('[data-testid="attention-expand-certs"]').trigger('click')
    await wrapper.vm.$nextTick()
    expect(links().map(link => link.attributes('href'))).toEqual(certs.map(({ id }) => '/certs?search=%23id%3D' + id))
    expect(document.activeElement).toBe(links()[15].element)
  })

  it('uses no guessed links for incomplete certificate summaries or malformed IDs', async () => {
    const items = buildAttentionItems({ expiring_certs: {
      count: 6, items: [{ id: 11 }, { id: '11' }, {}, { id: '4&secret=bad' }, { id: -1 }, { id: 0 }]
    } })
    const wrapper = mountList({ items })
    const row = wrapper.get('[data-testid="attention-certs"]')
    expect(row.findAll('[data-testid="attention-link"]').map(link => link.text())).toEqual(['#11'])
    expect(row.find('[data-testid="attention-expand-certs"]').exists()).toBe(false)
    expect(row.text()).toContain('5 张证书缺少编号')
    expect(row.text()).not.toContain('secret')
  })

  it('keeps counted links reachable when maintenance is collapsed, then explains each item', async () => {
    const wrapper = mountList({ items: buildAttentionItems(busyAttention, upgradeFleet) })
    const toggle = wrapper.get('[data-testid="attention-toggle-plan"]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.text()).toContain('4 类')
    expect(wrapper.get('[data-testid="attention-action-undelivered"]').attributes('href')).toBe('/services?status=blocked')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    const offline = wrapper.get('[data-testid="attention-offline"]')
    expect(offline.get('.status-mark').attributes('data-shape')).toBe('square')
    expect(offline.text()).toContain('2 个节点离线')
    expect(offline.text()).toContain('涉及 2 个服务')
    const sync = wrapper.get('[data-testid="attention-sync"]')
    expect(sync.get('.status-mark').attributes('data-shape')).toBe('triangle')
    expect(sync.text()).toContain('涉及 1 个服务')
    expect(wrapper.get('[data-testid="attention-certs"]').text()).toContain('最早 5月11日到期')
    expect(wrapper.get('[data-testid="attention-certs"]').text()).toContain('不含已过期证书')

    const actions = wrapper.findAll('[data-testid^="attention-action-"]').map((action) => [action.text(), action.attributes('href')])
    expect(actions).toEqual([
      ['查看服务', '/services?status=failed'],
      ['查看节点', '/agents?status=offline'],
      ['查看流量额度', '/agents/edge-b?tab=traffic'],
      ['查看服务', '/services?status=blocked'],
      ['查看节点', '/agents?status=failed'],
      ['全部证书', '/certs?agentId=__all__'],
      ['查看节点', '/agents/edge-hk']
    ])
    expect(wrapper.get('[data-testid="attention-action-offline"]').attributes('aria-label')).toBe('查看节点：2 个节点离线')
  })

  it('leaves a focused maintenance link in place when an impact arrives during a refresh', async () => {
    const wrapper = mountList({ items: buildAttentionItems(emptyAttention, upgradeFleet) })
    const link = wrapper.get('[data-testid="attention-action-upgrade"]')
    link.element.focus()
    await wrapper.setProps({ items: buildAttentionItems(busyAttention, upgradeFleet) })
    expect(document.activeElement).toBe(link.element)
    expect(wrapper.get('[data-testid="attention-toggle-plan"]').attributes('aria-expanded')).toBe('true')
  })

  it('names service states like the rest of the panel', () => {
    const services = { by_status: { failed: 2, degraded: 3 }, attention: [] }
    const parts = () => mountList({ items: buildAttentionItems({ ...emptyAttention, services }) })
      .findAll('[data-testid^="attention-part-"]').map((part) => part.text())
    expect(parts()).toEqual(['2 个失败', '3 个部分生效'])
    setLocale('en-US', { persist: false })
    expect(parts()).toEqual(['2 Failed', '3 Degraded'])
  })

  it('links up to three names per row and counts the rest', () => {
    const nodes = Array.from({ length: 6 }, (_, index) => ({ id: `n/${index}`, name: `node-${index}` }))
    const wrapper = mountList({ items: buildAttentionItems(emptyAttention, { offline: { count: 9, nodes } }) })
    const links = wrapper.findAll('[data-testid="attention-link"]')
    expect(links.map((link) => link.text())).toEqual(['node-0', 'node-1', 'node-2'])
    expect(links[0].attributes('href')).toBe('/agents/n%2F0')
    expect(wrapper.get('[data-testid="attention-more-offline"]').text()).toBe('另有 6 个')
  })

  it('expands several blocked nodes in place and moves the focus to the first new one', async () => {
    const blocked = { count: 5, agent_ids: ['b1', 'b2', 'b3', 'b4', 'b5'] }
    const wrapper = mountList({ items: buildAttentionItems({ ...emptyAttention, blocked }) })
    expect(wrapper.find('[data-testid="attention-action-blocked"]').exists()).toBe(false)
    const expand = wrapper.get('[data-testid="attention-expand-blocked"]')
    expect(expand.text()).toBe('显示其余 2 个')
    await expand.trigger('click')
    await wrapper.vm.$nextTick()
    expect(wrapper.findAll('[data-testid="attention-link"]')).toHaveLength(5)
    expect(wrapper.find('[data-testid="attention-expand-blocked"]').exists()).toBe(false)
    expect(document.activeElement.textContent).toBe('b4')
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

  it('surfaces a load failure with retry, next to node rows', async () => {
    const wrapper = mountList({ items: buildAttentionItems(null, upgradeFleet), error: true })
    expect(wrapper.find('[data-testid="attention-upgrade"]').exists()).toBe(true)
    const error = wrapper.get('[data-testid="attention-error"]')
    expect(error.attributes('role')).toBe('alert')
    expect(error.text()).toContain('无法获取集群状态')
    await wrapper.get('[data-testid="attention-retry"]').trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('offers to add a node when there is none', () => {
    const empty = mountList({ noNodes: true }).get('[data-testid="dashboard-empty-nodes"]')
    expect(empty.text()).toContain('还没有节点')
    expect(empty.get('a').attributes('href')).toBe('/agents')
  })

  it('shows one status line when nothing needs attention and a placeholder while loading', () => {
    const clear = mountList({ items: [] })
    expect(clear.get('.attention-clear__title').text()).toBe('当前未发现需处理的异常')
    expect(clear.get('[data-testid="attention-alerts-link"]').attributes('href')).toBe('/notifications')
    expect(clear.find('[data-testid="attention-list"]').exists()).toBe(false)
    const loading = mountList({ items: [], loading: true })
    expect(loading.get('[data-testid="attention-loading"]').attributes('role')).toBe('status')
    expect(loading.find('[data-testid="attention-clear"]').exists()).toBe(false)
  })

  it('renders cleanly in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const fleet = { upgrade: { count: 5, nodes: [{ ...upgradeAgent, name: 'Hong Kong' }] } }
    const wrapper = mountList({ items: buildAttentionItems(busyAttention, fleet) })
    expect(wrapper.text()).toContain('2 nodes offline')
    expect(wrapper.text()).toContain('Involves 2 services')
    await wrapper.get('[data-testid="attention-toggle-plan"]').trigger('click')
    expect(wrapper.text()).toContain('Traffic blocked on 1 node')
    expect(wrapper.get('[data-testid="attention-certs"]').text()).toContain('First expires May 11')
    expect(wrapper.get('[data-testid="attention-more-upgrade"]').text()).toBe('and 4 more')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    for (const props of [{ error: true }, { nodesError: 'x' }, { noNodes: true }, { loading: true }, {}]) {
      expect(collectLeakedChinese(mountList(props).element)).toEqual([])
    }
  })
})
