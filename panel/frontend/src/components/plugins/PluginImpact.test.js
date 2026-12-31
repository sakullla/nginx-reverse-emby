import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { ref } from 'vue'
import PluginImpact from './PluginImpact.vue'
import { pluginImpact } from './pluginImpact'

const { fetchPluginDetail } = vi.hoisted(() => ({ fetchPluginDetail: vi.fn() }))
const actor = ref({ permissions: ['*'] })

vi.mock('../../api/plugins', () => ({ fetchPluginDetail }))
vi.mock('../../context/useAccessControl', async (importOriginal) => ({
  ...await importOriginal(),
  useAccessControl: () => ({ actor, can: permission => actor.value.permissions.includes(permission) })
}))

const binding = (id, node) => ({ consumer: { kind: 'http_rule', id: String(id) }, target_agent_id: node })
function detail(id) {
  return {
    plugin: { plugin_id: id },
    instances: [
      { id: id + '-first', targets: ['edge-a'], bindings: [binding(1, 'edge-a')], pending_bindings: [binding(2, 'edge-b')] },
      { id: id + '-second', targets: ['edge-b'], bindings: [binding(1, 'edge-b')] }
    ],
    policy_services: [],
    published_entries: [{ service_id: 1, agent_id: 'edge-a' }, { rule_id: 3, agent_id: 'edge-b' }]
  }
}

const global = { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } }
beforeEach(() => {
  actor.value = { permissions: ['*'] }
  fetchPluginDetail.mockReset()
})

describe('plugin change scope', () => {
  it('deduplicates bindings, pending changes and published entries, including IDs outside the current page', async () => {
    const wrapper = mount(PluginImpact, { global, props: { detail: detail('one'), services: [{ id: 2, name: 'Media' }] } })
    expect(wrapper.get('summary').text()).toContain('2 个实例 · 2 个节点')
    expect(wrapper.get('summary').text()).toContain('3 个关联服务')
    expect(wrapper.findAll('a').map(link => link.attributes('href'))).toEqual(['/services/1', '/services/2', '/services/3'])
    expect(wrapper.text()).toContain('Media')
    expect(fetchPluginDetail).not.toHaveBeenCalled()
    await wrapper.setProps({ instanceId: 'one-first', agentId: 'edge-a' })
    expect(wrapper.findAll('a').map(link => link.attributes('href'))).toEqual(['/services/1'])
    expect(wrapper.text()).not.toContain('edge-b')
    wrapper.unmount()
  })

  it('includes ordinary sites that use a policy, counting each service once across both entries', () => {
    const all = {
      instances: [{ id: 'waf' }, { id: 'other' }],
      policy_services: [
        { instance_id: 'waf', service_id: 18, name: 'Site', agent_id: 'new' },
        { instance_id: 'waf', service_id: 18, name: 'Site', agent_id: 'old' },
        { instance_id: 'other', service_id: 9, agent_id: 'new' },
        { instance_id: 'hidden', service_id: 10, agent_id: 'outside' }
      ]
    }
    const scope = pluginImpact(all, { instanceId: 'waf' })
    expect(scope.nodes).toEqual(['new', 'old'])
    expect(scope.services).toEqual([{ id: 18, name: 'Site' }])
    expect(scope.partial).toBe(false)
    expect(pluginImpact(all, { agentId: 'old' })).toEqual({
      instances: ['waf', 'other'], nodes: ['old'], services: scope.services, partial: false
    })
    expect(pluginImpact(all).services.map(row => row.id)).toEqual([18, 9])
  })

  it('marks confirmed references as partial when implicit entry policies may also apply', () => {
    const current = detail('waf')
    current.policy_services_partial = true
    const scope = pluginImpact(current)
    expect(scope.services.map(row => row.id)).toEqual([1, 2, 3])
    expect(scope.partial).toBe(true)
  })

  it('does not report zero sites from a legacy response, and refreshes the policy scope on demand', async () => {
    const detail = { plugin: { plugin_id: 'waf' }, instances: [{ id: 'one', targets: ['edge'] }] }
    fetchPluginDetail.mockResolvedValueOnce({ ...detail, policy_services: [] })
    const wrapper = mount(PluginImpact, { global, props: { detail } })
    expect(wrapper.text()).toContain('仅列出已核实')
    expect(wrapper.text()).not.toContain('0 个关联服务')
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(fetchPluginDetail).toHaveBeenCalledWith('waf')
    expect(wrapper.get('summary').text()).toContain('0 个关联服务')
    expect(wrapper.text()).not.toContain('仅列出已核实')
    wrapper.unmount()
  })

  it('uses fresh authorized policy rows instead of labels left over from a different account', async () => {
    const detail = {
      plugin: { plugin_id: 'waf' },
      instances: [{ id: 'one', resource_group_id: 'visible' }],
      policy_services: [{ instance_id: 'one', service_id: 42, agent_id: 'a', name: 'Private' }]
    }
    const pending = Promise.withResolvers()
    fetchPluginDetail.mockReturnValueOnce(pending.promise)
    const wrapper = mount(PluginImpact, { global, props: { detail, services: [{ id: 42, name: 'Private' }] } })
    expect(wrapper.text()).toContain('Private')
    actor.value = { permissions: ['resource.read'], visible_resource_groups: ['visible'] }
    await flushPromises()
    expect(wrapper.text()).not.toContain('Private')
    pending.resolve({ ...detail, policy_services: [{ instance_id: 'one', service_id: 155, agent_id: 'b', name: 'Public' }] })
    await flushPromises()
    expect(wrapper.text()).toContain('Public')
    expect(wrapper.text()).not.toContain('Private')
    expect(wrapper.findAll('a').map(link => link.attributes('href'))).toEqual(['/services/155'])
    wrapper.unmount()
  })

  it('finds the last service across a long list without extra requests or changing the impact total', async () => {
    const detail = {
      instances: [{ id: 'waf-a' }],
      policy_services: Array.from({ length: 501 }, (_, i) => ({
        instance_id: 'waf-a', agent_id: 'edge', service_id: i + 1, name: 'Home ' + (i + 1)
      }))
    }
    const wrapper = mount(PluginImpact, { global, props: { detail } })
    const search = wrapper.get('input[type=search]')
    await search.setValue('home 501')
    expect(wrapper.findAll('a').map(link => link.attributes('href'))).toEqual(['/services/501'])
    expect(wrapper.get('summary').text()).toContain('501 个关联服务')
    await search.setValue('does not exist')
    expect(wrapper.get('[role=status]').text()).toContain('匹配 0 项')
    await search.setValue('waf-a')
    expect(wrapper.get('li').text()).toContain('waf-a')
    await search.setValue('')
    expect(wrapper.findAll('a')).toHaveLength(501)
    expect(fetchPluginDetail).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('never discloses unknown service IDs for a restricted account', () => {
    const scope = pluginImpact(detail('one'), { restricted: true, services: [{ id: 2, name: 'Media' }] })
    expect(scope.services).toEqual([{ id: 2, name: 'Media' }])
    expect(scope.partial).toBe(true)
    expect(pluginImpact({}, {})).toBeNull()
    expect(pluginImpact(detail('one'), { instanceId: 'removed' })).toBeNull()
  })

  it('clears the previous scope on sign out and ignores late responses after read access is revoked', async () => {
    const pending = Promise.withResolvers()
    fetchPluginDetail.mockReturnValueOnce(pending.promise)
    const wrapper = mount(PluginImpact, { global, props: { pluginId: 'one' } })
    actor.value = { permissions: [] }
    await flushPromises()
    pending.resolve(detail('one'))
    await flushPromises()
    expect(wrapper.findAll('a')).toHaveLength(0)
    expect(wrapper.text()).not.toContain('edge-a')
    expect(wrapper.find('button').exists()).toBe(false)
    await wrapper.setProps({ pluginId: 'two' })
    expect(fetchPluginDetail).toHaveBeenCalledTimes(1)
    actor.value = null
    await wrapper.setProps({ detail: detail('one') })
    expect(wrapper.text()).not.toContain('one-first')
    wrapper.unmount()
  })

  it('discards the old selection, shows an unavailable scope on error and retries the chosen plugin', async () => {
    const first = Promise.withResolvers()
    fetchPluginDetail.mockReturnValueOnce(first.promise).mockRejectedValueOnce(new Error('unavailable')).mockResolvedValueOnce(detail('second'))
    const wrapper = mount(PluginImpact, { global, props: { pluginId: 'first' } })
    await wrapper.setProps({ pluginId: 'second' })
    await flushPromises()
    expect(wrapper.get('[role=alert]').text()).toContain('无法核对')
    expect(wrapper.text()).not.toContain('没有部署实例')
    await wrapper.get('button').trigger('click')
    await flushPromises()
    first.resolve(detail('first'))
    await flushPromises()
    expect(fetchPluginDetail.mock.calls.map(call => call[0])).toEqual(['first', 'second', 'second'])
    expect(wrapper.text()).toContain('second-first')
    expect(wrapper.text()).not.toContain('first-first')
    wrapper.unmount()
  })
})
