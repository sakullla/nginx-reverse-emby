import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import NodeHealthPanel from './NodeHealthPanel.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const RouterLinkStub = { props: ['to'], template: '<a :href="to"><slot /></a>' }

function mountPanel(props = {}) {
  return mount(NodeHealthPanel, {
    props,
    global: { components: { RouterLink: RouterLinkStub }, stubs: { RouterLink: RouterLinkStub } }
  })
}

const healthy = (id) => ({ id, name: id, status: 'online', last_apply_status: 'success', desired_revision: 2, current_revision: 2, last_apply_revision: 2 })
const offline = (id) => ({ id, name: id, status: 'offline' })
const failed = (id) => ({ id, name: id, status: 'online', last_apply_status: 'error', desired_revision: 2, current_revision: 2, last_apply_revision: 2 })
const upgrade = (id) => ({ ...healthy(id), config_blocked: 'needs_upgrade' })

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('NodeHealthPanel', () => {
  it('lists only nodes needing attention (offline > sync failed > upgrade) and links to all nodes', () => {
    const wrapper = mountPanel({ agents: [healthy('ok-1'), upgrade('up-1'), failed('fail-1'), offline('off-1'), healthy('ok-2')] })
    const tiles = wrapper.findAll('[data-testid="agent-tile"]')
    expect(tiles.map((tile) => tile.attributes('href'))).toEqual(['/agents/off-1', '/agents/fail-1', '/agents/up-1'])
    expect(wrapper.get('[data-testid="dashboard-view-all-nodes"]').attributes('href')).toBe('/agents')
    expect(wrapper.find('[data-testid="dashboard-nodes-healthy"]').exists()).toBe(false)
  })

  it('caps the list at 6 and says how many more need attention', () => {
    const agents = Array.from({ length: 9 }, (_, index) => offline(`off-${index}`))
    const wrapper = mountPanel({ agents })
    expect(wrapper.findAll('[data-testid="agent-tile"]')).toHaveLength(6)
    expect(wrapper.get('[data-testid="dashboard-nodes-more"]').text()).toContain('还有 3 个需要关注的节点')
  })

  it('shows only a summary when every node is healthy', () => {
    const wrapper = mountPanel({ agents: [healthy('a'), healthy('b')] })
    expect(wrapper.find('[data-testid="agent-tile"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="dashboard-nodes-healthy"]').text()).toContain('2 个节点全部在线并已同步')
  })

  it('handles empty, loading and failed states on its own', async () => {
    const empty = mountPanel({ agents: [] })
    expect(empty.get('[data-testid="dashboard-empty-nodes"]').text()).toContain('还没有节点')
    expect(empty.find('[data-illustration="nodes"]').exists()).toBe(true)

    const loading = mountPanel({ agents: [], loading: true })
    expect(loading.find('[data-testid="dashboard-empty-nodes"]').exists()).toBe(false)

    const failedLoad = mountPanel({ agents: [], error: true, errorMessage: 'network down' })
    const error = failedLoad.get('[data-testid="dashboard-agents-error"]')
    expect(error.text()).toContain('节点列表加载失败')
    expect(error.text()).toContain('network down')
    await error.get('button').trigger('click')
    expect(failedLoad.emitted('retry')).toHaveLength(1)
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    for (const props of [
      { agents: [offline('a'), upgrade('b')] },
      { agents: [healthy('a')] },
      { agents: [] },
      { agents: [], error: true }
    ]) {
      expect(collectLeakedChinese(mountPanel(props).element)).toEqual([])
    }
  })
})
