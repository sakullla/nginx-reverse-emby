import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import AgentJoinModal from './AgentJoinModal.vue'

const actor = ref(null)
vi.mock('../../context/useAccessControl.js', () => ({
  useAccessControl: () => ({ actor })
}))

const createPkiEnrollmentToken = vi.fn()
const fetchSystemInfo = vi.fn()
const fetchAgentOptions = vi.fn()
const fetchAgent = vi.fn()
const routerPush = vi.fn().mockResolvedValue()

vi.mock('../../api', () => ({
  fetchSystemInfo: (...args) => fetchSystemInfo(...args),
  fetchAgent: (...args) => fetchAgent(...args),
  fetchAgentOptions: (...args) => fetchAgentOptions(...args)
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPush })
}))

vi.mock('../../api/pki', () => ({
  createPkiEnrollmentToken: (...args) => createPkiEnrollmentToken(...args)
}))

vi.mock('../../stores/messages', () => ({
  messageStore: { success: vi.fn(), error: vi.fn(), warning: vi.fn() }
}))

const BaseModalStub = {
  name: 'BaseModal',
  props: ['modelValue', 'title', 'subtitle', 'closeOnClickModal'],
  emits: ['update:modelValue'],
  template: '<div v-if="modelValue" class="modal-stub"><div class="modal-title">{{ title }}</div><div class="modal-sub">{{ subtitle }}</div><slot /></div>'
}

const mounted = []

function mountModal(props = {}) {
  const wrapper = mount(AgentJoinModal, {
    props: { modelValue: false, ...props },
    global: { stubs: { BaseModal: BaseModalStub } }
  })
  mounted.push(wrapper)
  return wrapper
}

async function open(wrapper) {
  await wrapper.setProps({ modelValue: true })
  await flushPromises()
}

async function commandText(wrapper) {
  if (!wrapper.find('.cmd-snippet__code').exists()) {
    await wrapper.get('[data-testid="command-snippet-toggle"]').trigger('click')
  }
  return wrapper.get('.cmd-snippet__code').text()
}

beforeEach(() => {
  actor.value = null
  createPkiEnrollmentToken.mockReset()
  createPkiEnrollmentToken.mockReturnValue(new Promise(() => {}))
  fetchSystemInfo.mockReset()
  fetchSystemInfo.mockResolvedValue({ master_register_token: 'fixed-token' })
  fetchAgent.mockReset().mockImplementation(async id => ({ id, status: 'online', current_revision: 1 }))
  fetchAgentOptions.mockReset()
  fetchAgentOptions.mockResolvedValue({ items: [{ id: 'local', name: 'Local', online: true, status: 'online' }], total: 1 })
  routerPush.mockReset().mockResolvedValue()
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
})

describe('AgentJoinModal', () => {
  it('requires admin to enroll and wildcard access for the fixed token, including in-flight changes', async () => {
    let finish
    fetchSystemInfo.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    createPkiEnrollmentToken.mockResolvedValue({ token: 'example-once' })
    actor.value = { permissions: ['resource.read', 'resource.write'] }
    const wrapper = mountModal()
    await open(wrapper)
    expect(createPkiEnrollmentToken).not.toHaveBeenCalled()
    expect(wrapper.find('.modal-stub').exists()).toBe(false)
    actor.value = { permissions: ['resource.read', 'system.admin'] }
    await flushPromises()
    expect(createPkiEnrollmentToken).toHaveBeenCalledOnce()
    expect(wrapper.find('[data-testid="agents-join-one-time"]').exists()).toBe(false)
    expect(fetchSystemInfo).not.toHaveBeenCalled()
    actor.value = { permissions: ['*'] }
    await nextTick()
    await wrapper.get('[data-testid="agents-join-one-time"]').setValue(false)
    await flushPromises()
    expect(fetchSystemInfo).toHaveBeenCalledOnce()
    actor.value = { permissions: ['resource.read', 'system.admin'] }
    await nextTick()
    finish({ master_register_token: 'example-fixed' })
    await flushPromises()
    expect(await commandText(wrapper)).toContain('example-once')
    expect(wrapper.html()).not.toContain('example-fixed')
    actor.value = { permissions: ['resource.read'] }
    await nextTick()
    expect(wrapper.find('.modal-stub').exists()).toBe(false)
  })
})

describe('AgentJoinModal credential and discovery lifetime', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    createPkiEnrollmentToken.mockResolvedValue({ token: 'sample-only' })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  async function manualCheck(wrapper) {
    await wrapper.get('[data-testid="agents-join-start-waiting"]').trigger('click')
    await vi.advanceTimersByTimeAsync(3100)
    await flushPromises()
  }

  it('hides credential material, retires expired commands and reissues only on request', async () => {
    createPkiEnrollmentToken.mockResolvedValueOnce({
      token: 'first-test-token', expires_at: new Date(Date.now() + 2000).toISOString(),
      control_master_url: 'https://a:b@example.test/edge?token=other-test-token',
      control_ca_sha256: 'a'.repeat(64)
    })
    const wrapper = mountModal()
    await open(wrapper)
    expect(wrapper.html()).not.toContain('test-token')
    expect(wrapper.html()).not.toContain('a:b@')
    expect(wrapper.text()).toContain('https://example.test')
    expect(await commandText(wrapper)).toContain('first-test-token')
    await vi.advanceTimersByTimeAsync(2001)
    expect(wrapper.html()).not.toContain('test-token')
    expect(wrapper.find('[data-testid="command-snippet-copy"]').exists()).toBe(false)
    expect(createPkiEnrollmentToken).toHaveBeenCalledOnce()
    await wrapper.get('[data-testid="agents-join-regenerate"]').trigger('click')
    await flushPromises()
    expect(await commandText(wrapper)).toContain('sample-only')
    await wrapper.setProps({ modelValue: false })
    expect(wrapper.html()).not.toContain('sample-only')
  })

  it('retries transient failures, ignores returning nodes and allows a choice of multiple new nodes', async () => {
    const one = { id: 'a', online: true }
    const two = { id: 'b', online: true }
    fetchAgentOptions
      .mockResolvedValueOnce({ ids: ['old', 'local'], total: 2 })
      .mockRejectedValueOnce(new Error('temporary'))
      .mockResolvedValueOnce({ items: [{ id: 'old', online: true }, { id: 'offline', online: false }, one, two] })
    const wrapper = mountModal()
    await open(wrapper)
    await manualCheck(wrapper)
    expect(wrapper.get('[data-testid="agents-join-waiting"]').text()).toContain('重试')
    await vi.advanceTimersByTimeAsync(3000)
    const candidates = wrapper.findAll('[data-testid="agents-join-candidate"]')
    expect(candidates).toHaveLength(2)
    expect(wrapper.emitted('node-joined')).toBeUndefined()
    await candidates[1].trigger('click')
    expect(wrapper.emitted('node-joined')).toEqual([[two]])
    expect(wrapper.find('[data-testid="command-snippet"]').exists()).toBe(false)
    await wrapper.get('[data-testid="agents-join-another"]').trigger('click')
    await flushPromises()
    expect(createPkiEnrollmentToken).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-testid="agents-join-online-success"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="command-snippet-copy"]').exists()).toBe(true)
  })
})
