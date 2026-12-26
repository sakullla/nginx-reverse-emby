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

const upgradeAgent = { id: 'edge-hk', status: 'online', config_blocked: 'needs_upgrade', needs_upgrade: true }

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('buildAttentionItems', () => {
  it('keeps the six sources and their deep links, sorted danger > warning', () => {
    const items = buildAttentionItems(busyAttention, [upgradeAgent])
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
    expect(buildAttentionItems(emptyAttention, [])).toEqual([])
    expect(buildAttentionItems(null, [upgradeAgent]).map((item) => item.key)).toEqual(['upgrade'])
  })
})

describe('AttentionList', () => {
  it('keeps a selected severity while it exists and shows the remaining alerts after it clears', async () => {
    const items = buildAttentionItems(busyAttention, [upgradeAgent])
    const wrapper = mountList({ items })
    await wrapper.get('[data-testid="attention-filter-warning"]').trigger('click')
    expect(wrapper.findAll('[data-severity]').map(row => row.attributes('data-testid'))).toEqual([
      'attention-certs', 'attention-upgrade'
    ])
    await wrapper.setProps({ items: items.filter(item => item.key !== 'certs') })
    expect(wrapper.findAll('[data-severity]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="attention-filter-warning"]').attributes('aria-pressed')).toBe('true')
    await wrapper.setProps({ items: items.filter(item => item.severity === 'danger') })
    expect(wrapper.findAll('[data-severity]')).toHaveLength(4)
    expect(wrapper.find('[data-testid="attention-filter-warning"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('renders one row per item with icon, one-line impact and a direct action', () => {
    const wrapper = mountList({ items: buildAttentionItems(busyAttention, [upgradeAgent]) })
    const rows = wrapper.findAll('[data-testid^="attention-"][data-severity]')
    expect(rows.map((row) => row.attributes('data-testid'))).toEqual([
      'attention-services', 'attention-offline', 'attention-blocked', 'attention-sync', 'attention-certs', 'attention-upgrade'
    ])

    const offline = wrapper.get('[data-testid="attention-offline"]')
    expect(offline.find('.attention-row__icon').attributes('aria-hidden')).toBe('true')
    expect(offline.text()).toContain('2 个节点离线')
    expect(offline.text()).toContain('影响 2 个服务')
    expect(offline.text()).toContain('严重')
    const action = offline.get('[data-testid="attention-action-offline"]')
    expect(action.attributes('href')).toBe('/agents?status=offline')
    expect(action.text()).toContain('查看节点')

    const upgrade = wrapper.get('[data-testid="attention-upgrade"]')
    expect(upgrade.text()).toContain('1 个节点需要升级')
    expect(upgrade.text()).toContain('升级前会继续运行上次生效的配置')
    expect(upgrade.get('[data-testid="attention-action-upgrade"]').attributes('href')).toBe('/agents/edge-hk')

    expect(wrapper.get('[data-testid="attention-action-certs"]').attributes('href')).toBe('/certs?expiring=true')
    expect(wrapper.get('[data-testid="attention-action-services"]').attributes('href')).toBe('/services?status=attention')
  })

  it('renders nothing for an empty, loaded list', () => {
    const wrapper = mountList({ items: [] })
    expect(wrapper.find('li').exists()).toBe(false)
    expect(wrapper.find('[data-testid="attention-error"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="attention-loading"]').exists()).toBe(false)
  })

  it('shows a loading placeholder while nothing is known yet', () => {
    const wrapper = mountList({ items: [], loading: true })
    expect(wrapper.get('[data-testid="attention-loading"]').attributes('role')).toBe('status')
  })

  it('surfaces a load failure with retry, next to agent-derived rows', async () => {
    const wrapper = mountList({ items: buildAttentionItems(null, [upgradeAgent]), error: true })
    expect(wrapper.find('[data-testid="attention-upgrade"]').exists()).toBe(true)
    const error = wrapper.get('[data-testid="attention-error"]')
    expect(error.attributes('role')).toBe('alert')
    expect(error.text()).toContain('无法获取集群状态')
    await wrapper.get('[data-testid="attention-retry"]').trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountList({ items: buildAttentionItems(busyAttention, [upgradeAgent]), error: false })
    expect(wrapper.text()).toContain('2 nodes offline')
    expect(wrapper.text()).toContain('Affects 2 services')
    expect(wrapper.text()).toContain('Traffic blocked on 1 node')
    expect(wrapper.get('[data-testid="attention-certs"]').text()).toContain('Affects 1 service')
    expect(wrapper.get('[data-testid="attention-action-upgrade"]').attributes('aria-label')).toBe('1 node needs an upgrade · Upgrade guide')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    const failed = mountList({ items: [], error: true })
    expect(collectLeakedChinese(failed.element)).toEqual([])
  })
})
