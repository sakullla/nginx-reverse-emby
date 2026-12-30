import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import AgentEditModal from './AgentEditModal.vue'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

const mutateAsync = vi.fn()
const options = vi.hoisted(() => vi.fn())

vi.mock('../../api', () => ({ fetchRelayListenerOptions: options }))
vi.mock('../../context/useAuthState', () => ({ useAuthState: () => ({ hasToken: ref(true) }) }))

vi.mock('../../hooks/useAgents', () => ({
  useUpdateAgent: () => ({ mutateAsync: (...args) => mutateAsync(...args), isPending: ref(false) })
}))

const BaseModalStub = {
  name: 'BaseModal',
  props: ['modelValue', 'title', 'subtitle', 'showFooter', 'beforeClose', 'preventClose', 'dataTest', 'size'],
  emits: ['update:modelValue', 'confirm'],
  template: '<div v-if="modelValue" class="modal-stub" :data-test="dataTest"><div class="modal-title">{{ title }}</div><slot /><div v-if="showFooter"><slot name="footer" /></div></div>'
}

const mounted = []

function mountModal(agent, testidPrefix = 'agents-edit') {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = mount(AgentEditModal, {
    props: { agent, testidPrefix },
    global: { plugins: [[VueQueryPlugin, { queryClient }]], stubs: { BaseModal: BaseModalStub } },
    attachTo: document.body
  })
  mounted.push(wrapper)
  return wrapper
}

const remote = () => ({
  id: 'edge-1',
  name: 'Edge 1',
  is_local: false,
  outbound_proxy_url: 'socks://user:xxxxx@127.0.0.1:1080',
  tags: ['edge']
})

beforeEach(() => {
  options.mockReset().mockResolvedValue({
    items: [{ id: 12, name: 'Relay A', agent_name: 'Tokyo', agent_id: 'bridge', host: 'bridge.example', port: 443 }],
    total: 1
  })
  mutateAsync.mockReset()
  mutateAsync.mockResolvedValue({})
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  document.body.innerHTML = ''
})

describe('AgentEditModal', () => {
  it('pins exactly the package shown when editing and never saves on a background refresh', async () => {
    const sha = 'ab'.repeat(32)
    const node = { ...remote(), version_lock_supported: true, desired_version: '', runtime_package_sha256: sha.toUpperCase() }
    const wrapper = mountModal(node)
    const control = wrapper.get('[data-testid="agents-edit-version-lock"] [role="switch"]')
    expect(control.attributes('aria-checked')).toBe('false')
    await control.trigger('click')
    expect(control.attributes('aria-checked')).toBe('true')
    expect(wrapper.text()).toContain('abababab')
    await wrapper.setProps({ agent: { ...node, runtime_package_sha256: 'c'.repeat(64) } })
    expect(mutateAsync).not.toHaveBeenCalled()
    mutateAsync.mockRejectedValueOnce(new Error('package changed'))
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()
    expect(mutateAsync).toHaveBeenCalledWith({ agentId: node.id, payload: {
      desired_version: 'sha256:' + sha, expected_desired_version: ''
    } })
    expect(wrapper.emitted('close')).toBeUndefined()
  })

  it.each(['v2.0', 'sha256:' + 'a'.repeat(64)])('preserves %s until explicitly unlocked', async (desired) => {
    const node = { ...remote(), version_lock_supported: true, desired_version: desired }
    const wrapper = mountModal(node)
    const toggle = wrapper.get('[data-testid="agents-edit-version-lock"] button')
    expect(toggle.attributes('aria-checked')).toBe('true')
    await toggle.trigger('click')
    expect(wrapper.text()).toContain('热重启')
    expect(mutateAsync).not.toHaveBeenCalled()
    await toggle.trigger('click')
    await wrapper.get('[data-testid="agents-edit-name"]').setValue('Renamed')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()
    expect(mutateAsync).toHaveBeenCalledWith({ agentId: node.id, payload: { name: 'Renamed' } })
    const reopened = mountModal(node)
    await reopened.get('[data-testid="agents-edit-version-lock"] button').trigger('click')
    const save = reopened.get('[data-testid="agents-edit-save"]')
    expect(save.text()).toBe('保存并解锁')
    await save.trigger('click')
    await flushPromises()
    expect(mutateAsync).toHaveBeenLastCalledWith({ agentId: node.id, payload: {
      desired_version: '', expected_desired_version: desired
    } })
  })

  it('explains an unavailable version and preserves the lock on a rename', async () => {
    const wrapper = mountModal({ ...remote(), version_lock_supported: true, desired_version: 'v2.1', package_sync_status: 'unavailable' })
    expect(wrapper.text()).toContain('v2.1 不可用')
    await wrapper.get('[data-testid="agents-edit-name"]').setValue('Renamed')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()
    expect(mutateAsync).toHaveBeenCalledWith({ agentId: 'edge-1', payload: { name: 'Renamed' } })
  })

  it('requires a supported remote node and an actual reported package to lock', () => {
    const selector = '[data-testid="agents-edit-version-lock"]'
    expect(mountModal({ ...remote(), is_local: true, version_lock_supported: true }).find(selector).exists()).toBe(false)
    expect(mountModal(remote()).find(selector).exists()).toBe(false)
    expect(mountModal({ ...remote(), version_lock_supported: true, runtime_package_sha256: 'abcdef' })
      .get(selector + ' button').element.disabled).toBe(true)
  })

  it('stays closed without an agent and uses the given test id prefix', () => {
    const closed = mountModal(null)
    expect(closed.find('.modal-stub').exists()).toBe(false)

    const open = mountModal(remote(), 'detail-edit')
    expect(open.find('[data-test="detail-edit-modal"]').exists()).toBe(true)
    expect(open.find('[data-testid="detail-edit-modal-body"]').exists()).toBe(true)
    expect(open.get('[data-testid="detail-edit-name"]').element.value).toBe('Edge 1')
  })

  it('hides outbound proxy and tags for the local node and saves only the name', async () => {
    const wrapper = mountModal({ id: 'local', name: 'Local', is_local: true, tags: ['x'] })
    expect(wrapper.find('[data-testid="agents-edit-outbound"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="agents-edit-download-relay"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="agents-edit-tag-input"]').exists()).toBe(false)

    await wrapper.get('[data-testid="agents-edit-name"]').setValue('Local 2')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()
    expect(mutateAsync).toHaveBeenCalledWith({ agentId: 'local', payload: { name: 'Local 2' } })
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('adds and removes tags, then submits name, proxy and tags', async () => {
    const wrapper = mountModal(remote())
    const tagInput = wrapper.get('[data-testid="agents-edit-tag-input"]')
    await tagInput.setValue('hk')
    await tagInput.trigger('keydown', { key: 'Enter' })
    await tagInput.setValue('hk')
    await tagInput.trigger('keydown', { key: 'Enter' })
    expect(wrapper.findAll('[data-testid="tag-chip"]')).toHaveLength(2)

    await wrapper.get('[data-testid="tag-remove"]').trigger('click')
    await wrapper.get('[data-testid="agents-edit-name"]').setValue('Edge One')
    await wrapper.get('[data-testid="agents-edit-outbound"]').setValue('http://proxy.example:8080')
    await tagInput.setValue('sg')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()

    expect(mutateAsync).toHaveBeenCalledWith({
      agentId: 'edge-1',
      payload: expect.objectContaining({
        name: 'Edge One',
        outbound_proxy_url: 'http://proxy.example:8080',
        tags: ['hk', 'sg']
      })
    })
    expect(wrapper.emitted('saved')).toHaveLength(1)
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it.each(['', 'socks://user:xxxxx@127.0.0.1:1080'])('closes without a request when nothing changed (%s)', async (proxy) => {
    const wrapper = mountModal({ ...remote(), outbound_proxy_url: proxy })
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()
    expect(mutateAsync).not.toHaveBeenCalled()
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('picks a relay for this node, guards the draft and retries only the changed setting', async () => {
    const wrapper = mountModal({ ...remote(), outbound_proxy_url: '', capabilities: ['panel_download_relay_v1'] })
    const trigger = wrapper.get('[data-testid="agents-edit-download-relay"] .resource-picker__trigger')
    expect(trigger.text()).toContain('直连控制面板')
    expect(options).not.toHaveBeenCalled()
    await trigger.trigger('click')
    await vi.waitFor(() => expect(document.querySelector('[role="option"][data-key="12"]')).toBeTruthy())
    expect(options).toHaveBeenCalledWith(expect.objectContaining({ downloadForAgent: 'edge-1', page: 1 }))
    document.querySelector('[role="option"][data-key="12"]').click()
    await nextTick()
    expect(trigger.text()).toContain('Tokyo · Relay A')
    expect(wrapper.text()).not.toContain('升级后生效')
    await wrapper.get('[data-testid="agents-edit-cancel"]').trigger('click')
    await wrapper.get('[data-test="agents-edit-unsaved-confirm"] [data-test="confirm-dialog-cancel"]').trigger('click')
    await flushPromises()
    mutateAsync.mockRejectedValueOnce(new Error('failed'))
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('close')).toBeUndefined()
    expect(trigger.text()).toContain('Tokyo · Relay A')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()
    expect(mutateAsync).toHaveBeenLastCalledWith({ agentId: 'edge-1', payload: { download_relay_listener_id: 12 } })
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('resolves the saved route, explains pending support and clears it to direct', async () => {
    const wrapper = mountModal({ ...remote(), download_relay_listener_id: 12 }, 'detail-edit')
    await vi.waitFor(() => expect(wrapper.text()).toContain('Tokyo · Relay A'))
    expect(options).toHaveBeenCalledWith(expect.objectContaining({ downloadForAgent: 'edge-1', ids: ['12'] }))
    expect(wrapper.text()).toContain('升级后生效')
    await wrapper.get('[data-testid="detail-edit-download-relay"] .resource-picker__clear').trigger('click')
    expect(wrapper.text()).toContain('直连控制面板')
    await wrapper.get('[data-testid="detail-edit-save"]').trigger('click')
    await flushPromises()
    expect(mutateAsync).toHaveBeenCalledWith({ agentId: 'edge-1', payload: { download_relay_listener_id: 0 } })
  })

  it('preserves an unavailable or restricted relay on an unrelated edit', async () => {
    options.mockResolvedValue({ items: [], total: 0 })
    const wrapper = mountModal({ ...remote(), download_relay_listener_id: 48 })
    await flushPromises()
    expect(wrapper.text()).toContain('Relay #48')
    await wrapper.get('[data-testid="agents-edit-name"]').setValue('Renamed')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()
    expect(mutateAsync).toHaveBeenCalledWith({ agentId: 'edge-1', payload: { name: 'Renamed' } })
  })

  it('submits only user edits when a background refresh changes the saved proxy and tags', async () => {
    const wrapper = mountModal(remote())
    const input = wrapper.get('[data-testid="agents-edit-name"]')
    await input.setValue('Office')
    await input.trigger('keydown', { key: 'Enter', isComposing: true })
    expect(mutateAsync).not.toHaveBeenCalled()
    await wrapper.setProps({ agent: { ...remote(), tags: ['added'], outbound_proxy_url: 'http://example.test:8080' } })
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    expect(mutateAsync).toHaveBeenCalledWith({ agentId: 'edge-1', payload: { name: 'Office' } })
  })

  it('conceals a proxy with credentials again when switching records', async () => {
    const wrapper = mountModal(remote())
    const input = () => wrapper.get('[data-testid="agents-edit-outbound"]')
    expect(input().attributes('type')).toBe('password')
    await wrapper.get('[data-testid="agents-edit-show-proxy"]').trigger('click')
    expect(input().attributes('type')).toBe('text')
    await wrapper.setProps({ agent: { ...remote(), id: 'edge-2' } })
    expect(input().attributes('type')).toBe('password')
    await input().setValue('socks://user:xxxxx@host.test:1080')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    expect(mutateAsync).not.toHaveBeenCalled()
    expect(input().attributes('aria-invalid')).toBe('true')
  })

  it('validates inline and keeps the draft open when the update fails', async () => {
    const wrapper = mountModal(remote())
    await wrapper.get('[data-testid="agents-edit-name"]').setValue('  ')
    await wrapper.get('[data-testid="agents-edit-outbound"]').setValue('ftp://bad:21')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()
    expect(mutateAsync).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="agents-edit-name-error"]').text()).toContain('节点名称不能为空')
    expect(wrapper.get('[data-testid="agents-edit-outbound-error"]').text()).toContain('仅支持')
    expect(wrapper.get('[data-testid="agents-edit-name"]').attributes('aria-invalid')).toBe('true')

    mutateAsync.mockRejectedValueOnce(new Error('rejected'))
    await wrapper.get('[data-testid="agents-edit-name"]').setValue('Renamed')
    await wrapper.get('[data-testid="agents-edit-outbound"]').setValue('')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()
    expect(mutateAsync).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('close')).toBeUndefined()
    expect(wrapper.get('[data-testid="agents-edit-name"]').element.value).toBe('Renamed')
  })

  it('asks before discarding a dirty draft', async () => {
    const wrapper = mountModal(remote())
    await wrapper.get('[data-testid="agents-edit-name"]').setValue('Draft')
    await wrapper.get('[data-testid="agents-edit-cancel"]').trigger('click')
    await nextTick()

    const confirm = wrapper.find('[data-test="agents-edit-unsaved-confirm"]')
    expect(confirm.exists()).toBe(true)
    await confirm.get('[data-test="confirm-dialog-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('close')).toBeUndefined()

    await wrapper.get('[data-testid="agents-edit-cancel"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-test="agents-edit-unsaved-confirm"] [data-test="confirm-dialog-confirm"]').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('close')).toHaveLength(1)
  })
})

describe('AgentEditModal en-US zero-leak', () => {
  useEnglishLocale()

  it('renders labels, hints and errors without Chinese', async () => {
    const wrapper = mountModal({ ...remote(), version_lock_supported: true, desired_version: 'v2.1' })
    await wrapper.get('[data-testid="agents-edit-version-lock"] button').trigger('click')
    await wrapper.get('[data-testid="agents-edit-name"]').setValue('')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
