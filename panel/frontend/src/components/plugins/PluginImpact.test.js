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
