import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { routerKey } from 'vue-router'
import RuleForm from './RuleForm.vue'
import { getSelectOptions, getSelectValue, selectOption } from '../test/selectHelpers'
import { setLocale } from '../i18n'

const mocks = vi.hoisted(() => ({
  createMutateAsync: vi.fn(),
  updateMutateAsync: vi.fn(),
  query: null,
  queryOptions: null,
  relayListeners: null,
  fetchPluginCapabilitiesStatus: vi.fn(),
  fetchPluginPackageDetail: vi.fn(),
  installPlugin: vi.fn(),
  enablePlugin: vi.fn()
}))

vi.mock('@tanstack/vue-query', async () => {
  const { ref } = await import('vue')
  mocks.query = {
    data: ref(),
    isLoading: ref(false),
    isFetching: ref(false),
    isError: ref(false),
    isSuccess: ref(true),
    error: ref(null),
    refetch: vi.fn()
  }
  return {
    useQuery: (options) => {
      mocks.queryOptions = options
      return mocks.query
    }
  }
})

vi.mock('../api', () => ({ fetchHTTPBackendProviders: vi.fn() }))
vi.mock('../api/plugins', () => ({
  fetchPluginCapabilitiesStatus: mocks.fetchPluginCapabilitiesStatus,
  fetchPluginPackageDetail: mocks.fetchPluginPackageDetail,
  installPlugin: mocks.installPlugin,
  enablePlugin: mocks.enablePlugin
}))

vi.mock('../hooks/useRules', () => ({
  formatRuleMutationError: (error) => error,
  useCreateRule: () => ({ isPending: { value: false }, mutateAsync: mocks.createMutateAsync }),
  useUpdateRule: () => ({ isPending: { value: false }, mutateAsync: mocks.updateMutateAsync })
}))

vi.mock('../hooks/useRelayListeners', async () => {
  const { ref } = await import('vue')
  mocks.relayListeners = ref([])
  return {
    useAllRelayListeners: () => ({ data: mocks.relayListeners })
  }
})

vi.mock('../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({ data: { value: [] } })
}))

vi.mock('../context/AgentContext', () => ({
  useAgent: () => ({ systemInfo: { value: {} } })
}))

const mountedWrappers = []

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  document.body.innerHTML = ''
  setLocale('zh-CN', { persist: false })
})

function sectionTrigger(wrapper, sectionId) {
  return wrapper.get(`[data-test="workbench-section-${sectionId}"] .workbench-section__trigger`)
}

async function openSection(wrapper, sectionId) {
  const trigger = sectionTrigger(wrapper, sectionId)
  if (trigger.attributes('aria-expanded') !== 'true') {
    await trigger.trigger('click')
    await flushPromises()
  }
  return wrapper.get(`[data-test="workbench-section-${sectionId}"]`)
}

function mountForm(initialData = null, agentId = 'edge-a', extraGlobal = {}) {
  const wrapper = mount(RuleForm, {
    attachTo: document.body,
    props: { agentId, initialData },
    global: {
      stubs: { RelayChainInput: true, RouterLink: true },
      ...extraGlobal
    }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

const PROVIDER_SELECT = '[data-name="http-backend-provider"]'

async function fillFrontend(wrapper, value = 'media.example.com') {
  await wrapper.get('#frontend-url').setValue(value)
}

async function switchToProvider(wrapper) {
  const button = wrapper.findAll('.backend-mode__option').find((item) => item.text() === '插件提供商')
  await button.trigger('click')
  await flushPromises()
}

describe('RuleForm HTTP backend provider', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    mocks.query.data.value = { agentId: 'edge-a', providers: [providerFixture('edge-a')] }
    mocks.query.isLoading.value = false
    mocks.query.isFetching.value = false
    mocks.query.isError.value = false
    mocks.query.isSuccess.value = true
    mocks.query.error.value = null
    mocks.query.refetch.mockReset().mockResolvedValue({})
    mocks.relayListeners.value = []
  })

  it('uses a picker-specific cache key instead of the rules-page catalog shape', () => {
    mountForm()

    expect(mocks.queryOptions.queryKey.value).toEqual(['rule-form-http-backend-providers', 'edge-a'])
  })

  it('publishes one canonical provider reference without internal runtime fields', async () => {
    const wrapper = mountForm()
    await fillFrontend(wrapper)
    await switchToProvider(wrapper)
    expect(wrapper.findAll('select')).toHaveLength(0)
    await selectOption(wrapper, PROVIDER_SELECT, 'accelerator-installed:default')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    const payload = mocks.createMutateAsync.mock.calls[0][0]
    expect(payload.frontend_url).toBe('https://media.example.com')
    expect(payload.backends).toEqual([{
      kind: 'plugin_provider',
      plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' }
    }])
    expect(JSON.stringify(payload)).not.toMatch(/socket|credential|sandbox|resource_limit/)
  })

  it('round-trips an existing provider reference while editing', async () => {
    const wrapper = mountForm({
      id: 41,
      frontend_url: 'https://media.example.com',
      backends: [{
        kind: 'plugin_provider',
        plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' }
      }]
    })
    await flushPromises()

    expect(getSelectValue(wrapper, PROVIDER_SELECT)).toBe('accelerator-installed:default')
    expect(wrapper.text()).toContain('已就绪')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync.mock.calls[0][0].backends).toEqual([{
      kind: 'plugin_provider',
      plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' }
    }])
  })

  it('keeps ordinary URL backends in the historical untagged wire shape', async () => {
    const wrapper = mountForm()
    await fillFrontend(wrapper)
    await wrapper.get('#backend-url').setValue('origin.example.net:8096')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync.mock.calls[0][0].backends).toEqual([
      { url: 'https://origin.example.net:8096' }
    ])
  })

  it('refuses to publish a provider that is no longer active', async () => {
    mocks.query.data.value = { agentId: 'edge-a', providers: [] }
    const wrapper = mountForm({
      id: 42,
      frontend_url: 'https://media.example.com',
      backends: [{
        kind: 'plugin_provider',
        plugin_provider: { instance_id: 'missing-instance', provider_id: 'default' }
      }]
    })
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain('请选择当前可用的后端')
    expect(mocks.updateMutateAsync).not.toHaveBeenCalled()
  })

  it('distinguishes a rejected catalog from an empty catalog and recovers through retry', async () => {
    mocks.query.data.value = undefined
    mocks.query.isSuccess.value = false
    mocks.query.isError.value = true
    mocks.query.error.value = new Error('network unavailable')
    mocks.query.refetch.mockImplementation(async () => {
      mocks.query.isError.value = false
      mocks.query.error.value = null
      mocks.query.data.value = { agentId: 'edge-a', providers: [providerFixture('edge-a')] }
      mocks.query.isSuccess.value = true
    })
    const wrapper = mountForm()
    await fillFrontend(wrapper)
    await switchToProvider(wrapper)

    expect(wrapper.text()).toContain('插件列表加载失败')
    expect(wrapper.text()).not.toContain('当前节点没有可用的插件提供商')
    expect(wrapper.get(PROVIDER_SELECT).attributes('disabled')).toBeDefined()
    await wrapper.get('form').trigger('submit')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()

    await wrapper.get('.provider-picker__error button').trigger('click')
    await flushPromises()
    expect(mocks.query.refetch).toHaveBeenCalledTimes(1)
    expect(wrapper.get(PROVIDER_SELECT).attributes('disabled')).toBeUndefined()
    const options = await getSelectOptions(wrapper, PROVIDER_SELECT)
    expect(options.map((option) => option.label).join('\n')).toContain('加速源')
  })

  it('keeps the original URL backend layout when the provider catalog is empty', async () => {
    mocks.query.data.value = { agentId: 'edge-a', providers: [] }
    const wrapper = mountForm()
    await flushPromises()

    expect(wrapper.text()).not.toContain('插件提供商')
    expect(wrapper.find('.backend-mode').exists()).toBe(false)
    expect(wrapper.get('#backend-url').exists()).toBe(true)
  })

  it('rejects an old Agent catalog response until the current Agent succeeds', async () => {
    const wrapper = mountForm()
    await fillFrontend(wrapper)
    await switchToProvider(wrapper)
    mocks.query.isFetching.value = true
    await wrapper.setProps({ agentId: 'edge-b' })
    await flushPromises()

    expect(wrapper.get(PROVIDER_SELECT).attributes('disabled')).toBeDefined()
    expect(wrapper.text()).not.toContain('accelerator-installed')
    await wrapper.get('form').trigger('submit')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()

    mocks.query.data.value = { agentId: 'edge-b', providers: [providerFixture('edge-b')] }
    mocks.query.isFetching.value = false
    await flushPromises()
    const select = wrapper.get(PROVIDER_SELECT)
    expect(select.attributes('disabled')).toBeUndefined()
    const options = await getSelectOptions(wrapper, PROVIDER_SELECT)
    expect(options.map((option) => option.label).join('\n')).toContain('accelerator-edge-b')
    await selectOption(wrapper, PROVIDER_SELECT, 'accelerator-edge-b:default')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.createMutateAsync.mock.calls[0][0].backends[0].plugin_provider.instance_id).toBe('accelerator-edge-b')
  })

  it('copies a provider rule through the create path without changing its reference', async () => {
    const wrapper = mountForm({
      frontend_url: 'https://copy.example.com',
      backends: [{
        kind: 'plugin_provider',
        plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' }
      }]
    })
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0].backends).toEqual([{
      kind: 'plugin_provider',
      plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' }
    }])
  })

  it.each([
    {
      action: 'edit',
      id: 71,
      backends: [
        { url: 'https://origin.example.net' },
        { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' } }
      ]
    },
    {
      action: 'copy',
      backends: [
        { url: 'https://origin.example.net' },
        { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' } }
      ]
    },
    {
      action: 'edit',
      id: 72,
      backends: [
        { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' } },
        { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator-mirror', provider_id: 'mirror' } }
      ]
    },
    {
      action: 'copy',
      backends: [
        { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' } },
        { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator-mirror', provider_id: 'mirror' } }
      ]
    }
  ])('round-trips every canonical backend during $action', async ({ action, id, backends }) => {
    mocks.query.data.value = {
      agentId: 'edge-a',
      providers: [
        providerFixture('edge-a'),
        {
          ...providerFixture('edge-a'),
          instance_id: 'accelerator-mirror',
          provider_id: 'mirror',
          display_name: '镜像加速源'
        }
      ]
    }
    const initialData = { frontend_url: 'https://roundtrip.example.com', backends }
    if (id) initialData.id = id
    const wrapper = mountForm(initialData)
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const mutation = action === 'edit' ? mocks.updateMutateAsync : mocks.createMutateAsync
    expect(mutation).toHaveBeenCalledTimes(1)
    const payload = mutation.mock.calls[0][0]
    expect(payload.backends).toEqual(backends)
  })

  it('replaces the backend list only after an explicit provider selection change', async () => {
    mocks.query.data.value = {
      agentId: 'edge-a',
      providers: [
        providerFixture('edge-a'),
        {
          ...providerFixture('edge-a'),
          instance_id: 'accelerator-mirror',
          provider_id: 'mirror',
          display_name: '镜像加速源'
        }
      ]
    }
    const wrapper = mountForm({
      id: 73,
      frontend_url: 'https://replace.example.com',
      backends: [
        { url: 'https://origin.example.net' },
        { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' } }
      ]
    })
    await flushPromises()
    await selectOption(wrapper, PROVIDER_SELECT, 'accelerator-mirror:mirror')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync.mock.calls[0][0].backends).toEqual([{
      kind: 'plugin_provider',
      plugin_provider: { instance_id: 'accelerator-mirror', provider_id: 'mirror' }
    }])
  })

  it('preserves a mixed edit after changing provider and reverting to the initial selection', async () => {
    mocks.query.data.value = {
      agentId: 'edge-a',
      providers: [
        providerFixture('edge-a'),
        {
          ...providerFixture('edge-a'),
          instance_id: 'accelerator-mirror',
          provider_id: 'mirror',
          display_name: '镜像加速源'
        }
      ]
    }
    const backends = [
      { url: 'https://origin.example.net' },
      { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' } }
    ]
    const wrapper = mountForm({ id: 74, frontend_url: 'https://revert-edit.example.com', backends })
    await flushPromises()
    await selectOption(wrapper, PROVIDER_SELECT, 'accelerator-mirror:mirror')
    await selectOption(wrapper, PROVIDER_SELECT, 'accelerator-installed:default')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync.mock.calls[0][0].backends).toEqual(backends)
  })

  it('preserves a multi-provider copy after switching to URL mode and back', async () => {
    const backends = [
      { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator-installed', provider_id: 'default' } },
      { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator-mirror', provider_id: 'mirror' } }
    ]
    const wrapper = mountForm({ frontend_url: 'https://revert-copy.example.com', backends })
    await flushPromises()
    const modeButtons = wrapper.findAll('.backend-mode__option')
    await modeButtons.find((button) => button.text() === '后端地址').trigger('click')
    await modeButtons.find((button) => button.text() === '插件提供商').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync.mock.calls[0][0].backends).toEqual(backends)
  })

  it('lists published-port offers in the same picker and submits a host URL backend', async () => {
    mocks.query.data.value = {
      agentId: 'edge-a',
      providers: [
        providerFixture('edge-a'),
        publishedPortFixture('edge-a', { resource_id: 'hubproxy', port: 5000, display_name: 'hubproxy' }),
        publishedPortFixture('edge-a', { resource_id: 'hubproxy', port: 5001, display_name: 'hubproxy', state: 'unavailable' })
      ]
    }
    const wrapper = mountForm()
    await fillFrontend(wrapper)
    await switchToProvider(wrapper)

    const options = await getSelectOptions(wrapper, PROVIDER_SELECT)
    const optionText = options.map((option) => option.label).join('\n')
    expect(optionText).toContain('hubproxy · 5000')
    expect(optionText).toContain('hubproxy · 5001')
    expect(optionText).toContain('（当前不可用）')
    const unavailable = options.find((option) => option.label.includes('5001'))
    expect(unavailable.disabled).toBe(true)

    await selectOption(wrapper, PROVIDER_SELECT, 'port:control-1:hubproxy:5000')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    const payload = mocks.createMutateAsync.mock.calls[0][0]
    expect(payload.frontend_url).toBe('https://media.example.com')
    expect(payload.backends).toEqual([{ url: 'http://127.0.0.1:5000' }])
    expect(JSON.stringify(payload.backends)).not.toMatch(/plugin_provider/)
  })

  it('drops the previous Agent published-port offers after switching nodes', async () => {
    mocks.query.data.value = {
      agentId: 'edge-a',
      providers: [publishedPortFixture('edge-a', { resource_id: 'hubproxy', port: 5000, display_name: 'hubproxy' })]
    }
    const wrapper = mountForm()
    await fillFrontend(wrapper)
    await switchToProvider(wrapper)
    expect((await getSelectOptions(wrapper, PROVIDER_SELECT)).map((o) => o.label).join('\n')).toContain('hubproxy · 5000')

    mocks.query.isFetching.value = true
    await wrapper.setProps({ agentId: 'edge-b' })
    await flushPromises()
    expect(wrapper.get(PROVIDER_SELECT).attributes('disabled')).toBeDefined()
    await wrapper.get('form').trigger('submit')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()

    mocks.query.data.value = {
      agentId: 'edge-b',
      providers: [publishedPortFixture('edge-b', { resource_id: 'other', port: 8080, display_name: 'other', instance_id: 'control-2' })]
    }
    mocks.query.isFetching.value = false
    await flushPromises()
    const nextLabels = (await getSelectOptions(wrapper, PROVIDER_SELECT)).map((o) => o.label).join('\n')
    expect(nextLabels).toContain('other · 8080')
    expect(nextLabels).not.toContain('hubproxy · 5000')
    await selectOption(wrapper, PROVIDER_SELECT, 'port:control-2:other:8080')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.createMutateAsync.mock.calls[0][0].backends).toEqual([{ url: 'http://127.0.0.1:8080' }])
  })

  it('does not submit an unavailable published-port offer', async () => {
    mocks.query.data.value = {
      agentId: 'edge-a',
      providers: [publishedPortFixture('edge-a', { resource_id: 'hubproxy', port: 5000, display_name: 'hubproxy', state: 'unavailable' })]
    }
    const wrapper = mountForm()
    await fillFrontend(wrapper)
    await switchToProvider(wrapper)
    const options = await getSelectOptions(wrapper, PROVIDER_SELECT)
    const unavailable = options.find((o) => o.value === 'port:control-1:hubproxy:5000')
    expect(unavailable.disabled).toBe(true)
    unavailable.element.click()
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('请选择当前可用的后端')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
  })
})

describe('RuleForm usability', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    mocks.query.data.value = { agentId: 'edge-a', providers: [] }
    mocks.query.isLoading.value = false
    mocks.query.isFetching.value = false
    mocks.query.isError.value = false
    mocks.query.isSuccess.value = true
    mocks.query.error.value = null
    mocks.relayListeners.value = []
  })

  function mountAttached() {
    const wrapper = mount(RuleForm, {
      props: { agentId: 'edge-a', initialData: null },
      attachTo: document.body,
      global: { stubs: { RelayChainInput: true, RouterLink: true } }
    })
    mountedWrappers.push(wrapper)
    return wrapper
  }

  it.each([undefined, true])('edits Rillight acceleration from its stored value %s', async (stored) => {
    const wrapper = mountForm({
      id: 41,
      frontend_url: 'https://media.example.com',
      backends: [{ url: 'https://origin.example.net' }],
      rillight_acceleration: stored
    })
    await openSection(wrapper, 'upstream')
    const toggle = wrapper.get('input[name="rillight_acceleration"]')
    expect(toggle.element.checked).toBe(stored === true)

    await toggle.setValue(stored !== true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.updateMutateAsync.mock.calls[0][0].rillight_acceleration).toBe(stored !== true)
  })

  it('places the add-backend action below the backend list and appends a row', async () => {
    const wrapper = mountForm()
    await flushPromises()
    const list = wrapper.get('.backends-list')
    const add = wrapper.findAll('button').find((button) => button.text() === '+ 添加后端')
    expect(add).toBeTruthy()
    expect(wrapper.get('.backends-header').text()).not.toContain('添加后端')
    expect(list.element.compareDocumentPosition(add.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

    await add.trigger('click')
    expect(wrapper.findAll('.backends-list .protocol-input-group__host')).toHaveLength(2)
  })

  it('focuses the first invalid core field on empty submit and clears errors once filled', async () => {
    const wrapper = mountAttached()
    await flushPromises()

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('#frontend-url').attributes('aria-invalid')).toBe('true')
    expect(document.activeElement).toBe(wrapper.get('#frontend-url').element)
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()

    await wrapper.get('#frontend-url').setValue('media.example.com')
    await wrapper.get('#backend-url').setValue('192.168.1.10:8096')
    expect(wrapper.get('#frontend-url').attributes('aria-invalid')).toBeUndefined()
    wrapper.unmount()
  })

  it('auto-expands a collapsed upstream section and focuses an invalid custom header on submit', async () => {
    const wrapper = mountAttached()
    await flushPromises()
    await fillFrontend(wrapper)
    await wrapper.get('#backend-url').setValue('192.168.1.10:8096')

    await openSection(wrapper, 'upstream')
    await wrapper.get('[data-test="add-custom-header"]').trigger('click')
    // Collapse upstream section before submitting
    await sectionTrigger(wrapper, 'upstream').trigger('click')
    expect(sectionTrigger(wrapper, 'upstream').attributes('aria-expanded')).toBe('false')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const upstreamSection = wrapper.get('[data-test="workbench-section-upstream"]')
    expect(sectionTrigger(wrapper, 'upstream').attributes('aria-expanded')).toBe('true')
    expect(upstreamSection.classes()).toContain('workbench-section--error')
    expect(document.activeElement).toBe(wrapper.get('input[placeholder="X-Custom-Header"]').element)
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('shows the API rejection in the footer and keeps the form open', async () => {
    mocks.createMutateAsync.mockRejectedValue({ response: { data: { message: '前端地址已被其它规则使用' } } })
    const wrapper = mountForm()
    await flushPromises()
    await fillFrontend(wrapper)
    await wrapper.get('#backend-url').setValue('192.168.1.10:8096')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(wrapper.get('.rule-form__footer .rule-form__submit-error').text()).toContain('前端地址已被其它规则使用')
    expect(wrapper.emitted('success')).toBeUndefined()
  })

  it('prompts via ConfirmDialog before following 管理监听器 when dirty, and navigates immediately when clean', async () => {
    mocks.relayListeners.value = [{ id: 1, name: 'relay-hk', transport_mode: 'tls_tcp' }]
    const routerPush = vi.fn()
    const wrapper = mountForm(null, 'edge-a', {
      provide: {
        [routerKey]: {
          push: routerPush,
          resolve: (to) => ({ href: to })
        }
      }
    })
    await flushPromises()

    // Clean state: navigates immediately.
    await openSection(wrapper, 'routing')
    await wrapper.get('[data-test="manage-relay-listeners"]').trigger('click')
    await flushPromises()
    expect(routerPush).toHaveBeenCalledWith('/relay-listeners')
    routerPush.mockClear()

    // Dirty state: opens ConfirmDialog and only navigates if confirmed.
    await fillFrontend(wrapper, 'dirty.example.com')
    await wrapper.get('[data-test="manage-relay-listeners"]').trigger('click')
    await flushPromises()

    expect(routerPush).not.toHaveBeenCalled()
    expect(document.body.querySelector('[data-test="rule-form-leave-confirm"]')).not.toBeNull()

    // Cancel keeps user in form.
    document.body.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await flushPromises()
    expect(routerPush).not.toHaveBeenCalled()
    expect(document.body.querySelector('[data-test="rule-form-leave-confirm"]')).toBeNull()

    // Confirm proceeds with navigation.
    await wrapper.get('[data-test="manage-relay-listeners"]').trigger('click')
    await flushPromises()
    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(routerPush).toHaveBeenCalledWith('/relay-listeners')
  })
})

describe('RuleForm R1 HTTP proxy features', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    mocks.query.data.value = { agentId: 'edge-a', providers: [] }
    mocks.query.isLoading.value = false
    mocks.query.isFetching.value = false
    mocks.query.isError.value = false
    mocks.query.isSuccess.value = true
    mocks.query.error.value = null
    mocks.relayListeners.value = []
  })

  it('submits HTTPS redirect, HTTP/3 toggle, Basic Auth, security/CORS/response headers, and upstream TLS/timeouts', async () => {
    const wrapper = mountForm()
    await flushPromises()
    await fillFrontend(wrapper, 'media.example.com')
    await wrapper.get('#backend-url').setValue('10.0.0.5:8920')

    // HTTPS options in core section
    await wrapper.get('input[name="redirect_http_to_https"]').setValue(true)
    await selectOption(wrapper, '[data-name="redirect-http-status"]', '308')
    await selectOption(wrapper, '[data-name="http3-mode"]', 'enabled')

    expect(wrapper.findAll('select')).toHaveLength(0)

    // Module 1: Access Security -> Basic Auth
    await openSection(wrapper, 'security')
    await wrapper.get('input[name="basic_auth_enabled"]').setValue(true)
    await wrapper.get('#basic-auth-realm').setValue('Private Media')
    await wrapper.get('[data-test="add-basic-auth-user"]').trigger('click')
    await wrapper.get('[data-test="basic-auth-username"]').setValue('alice')
    await wrapper.get('[data-test="basic-auth-password"]').setValue('secret123')

    // Module 2: Security headers, CORS, Response headers
    await openSection(wrapper, 'headers')
    await wrapper.get('input[name="security_hsts"]').setValue(true)
    await wrapper.get('input[name="hsts_include_subdomains"]').setValue(true)
    await selectOption(wrapper, '[data-name="security-x-frame-options"]', 'DENY')
    await selectOption(wrapper, '[data-name="security-referrer-policy"]', 'strict-origin-when-cross-origin')

    await wrapper.get('input[name="cors_enabled"]').setValue(true)
    await wrapper.get('#cors-allow-origins').setValue('https://app.example.com, https://web.example.com')
    await wrapper.get('#cors-allow-methods').setValue('GET, POST')
    await wrapper.get('#cors-allow-headers').setValue('Authorization, Content-Type')
    await wrapper.get('#cors-expose-headers').setValue('X-Request-Id')
    await wrapper.get('input[name="cors_allow_credentials"]').setValue(true)
    await wrapper.get('#cors-max-age').setValue('600')

    await wrapper.get('[data-test="add-response-header"]').trigger('click')
    await selectOption(wrapper, '[data-name="response-header-op-0"]', 'delete')
    await wrapper.get('[data-test="response-header-name"]').setValue('X-Powered-By')

    // Module 3: Upstream TLS & timeouts
    await openSection(wrapper, 'upstream')
    await wrapper.get('input[name="upstream_tls_insecure"]').setValue(true)
    await wrapper.get('#upstream-tls-server-name').setValue('origin.internal')
    await wrapper.get('#timeout-dial-ms').setValue('2000')
    await wrapper.get('#timeout-tls-ms').setValue('3000')
    await wrapper.get('#timeout-response-header-ms').setValue('15000')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    const payload = mocks.createMutateAsync.mock.calls[0][0]
    expect(payload.redirect_http_to_https).toBe(true)
    expect(payload.redirect_http_status).toBe(308)
    expect(payload.http3_enabled).toBe(true)
    expect(payload.basic_auth).toEqual({
      enabled: true,
      realm: 'Private Media',
      users: [{ username: 'alice', password: 'secret123' }]
    })
    expect(payload.security_headers).toEqual({
      hsts: true,
      hsts_max_age: 31536000,
      hsts_include_subdomains: true,
      hsts_preload: false,
      x_frame_options: 'DENY',
      referrer_policy: 'strict-origin-when-cross-origin'
    })
    expect(payload.cors).toEqual({
      enabled: true,
      allow_origins: ['https://app.example.com', 'https://web.example.com'],
      allow_methods: ['GET', 'POST'],
      allow_headers: ['Authorization', 'Content-Type'],
      expose_headers: ['X-Request-Id'],
      allow_credentials: true,
      max_age: 600
    })
    expect(payload.response_headers).toEqual([
      { operation: 'delete', name: 'X-Powered-By', value: '' }
    ])
    expect(payload.upstream_tls).toEqual({
      insecure_skip_verify: true,
      server_name: 'origin.internal'
    })
    expect(payload.timeouts).toEqual({
      dial_ms: 2000,
      tls_handshake_ms: 3000,
      response_header_ms: 15000
    })
  })

  it('preserves existing Basic Auth users without requiring password re-entry on edit and resets HTTP/3 to inherit', async () => {
    const wrapper = mountForm({
      id: 88,
      frontend_url: 'https://auth.example.com',
      backends: [{ url: 'http://127.0.0.1:8096' }],
      http3_enabled: true,
      basic_auth: {
        enabled: true,
        realm: 'Vault',
        users: [{ username: 'alice', has_password: true }]
      }
    })
    await flushPromises()

    // Reset HTTP/3 from enabled back to inherit (null)
    await selectOption(wrapper, '[data-name="http3-mode"]', 'inherit')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    const payload = mocks.updateMutateAsync.mock.calls[0][0]
    expect(payload.http3_enabled).toBeNull()
    expect(payload.basic_auth).toEqual({
      enabled: true,
      realm: 'Vault',
      users: [{ username: 'alice' }]
    })
  })

  it('supports tri-state per-rule access_log_enabled (inherit/enabled/disabled)', async () => {
    const createWrapper = mountForm()
    await flushPromises()
    await fillFrontend(createWrapper, 'quiet-http.example.com')
    await createWrapper.get('#backend-url').setValue('10.0.0.5:8096')
    await openSection(createWrapper, 'routing')
    await selectOption(createWrapper, '[data-name="access-log-mode"]', 'disabled')
    await createWrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0].access_log_enabled).toBe(false)

    const editWrapper = mountForm({
      id: 91,
      frontend_url: 'https://quiet-http.example.com',
      backends: [{ url: 'http://10.0.0.5:8096' }],
      access_log_enabled: false
    })
    await flushPromises()
    await openSection(editWrapper, 'routing')
    await selectOption(editWrapper, '[data-name="access-log-mode"]', 'inherit')
    await editWrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.updateMutateAsync.mock.calls[0][0].access_log_enabled).toBeNull()
  })

  it('validates Basic Auth empty users and CORS wildcard with credentials and auto-expands both sections', async () => {
    const wrapper = mountForm()
    await flushPromises()
    await fillFrontend(wrapper, 'validate.example.com')
    await wrapper.get('#backend-url').setValue('10.0.0.5:8096')

    await openSection(wrapper, 'security')
    await wrapper.get('input[name="basic_auth_enabled"]').setValue(true)
    await sectionTrigger(wrapper, 'security').trigger('click')

    await openSection(wrapper, 'headers')
    await wrapper.get('input[name="cors_enabled"]').setValue(true)
    await wrapper.get('#cors-allow-origins').setValue('*')
    await wrapper.get('input[name="cors_allow_credentials"]').setValue(true)
    await sectionTrigger(wrapper, 'headers').trigger('click')

    expect(sectionTrigger(wrapper, 'security').attributes('aria-expanded')).toBe('false')
    expect(sectionTrigger(wrapper, 'headers').attributes('aria-expanded')).toBe('false')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    expect(sectionTrigger(wrapper, 'security').attributes('aria-expanded')).toBe('true')
    expect(sectionTrigger(wrapper, 'headers').attributes('aria-expanded')).toBe('true')
    expect(wrapper.text()).toContain('启用 Basic Auth 时至少需要一个用户')
    expect(wrapper.text()).toContain('启用 Allow Credentials 时不能使用通配符 * 来源')
  })

  it('hides HTTPS entry card for plain http:// frontends', async () => {
    const wrapper = mountForm({
      id: 89,
      frontend_url: 'http://plain.example.com',
      backends: [{ url: 'http://127.0.0.1:8096' }]
    })
    await flushPromises()
    expect(wrapper.find('[data-test="https-entry-card"]').exists()).toBe(false)
  })

  it('requires password entry when copying a Basic Auth rule or renaming an existing Basic Auth user', async () => {
    // Case 1: Copy mode (no id in initialData) must NOT claim password can stay blank and must fail client validation.
    const copyWrapper = mountForm({
      frontend_url: 'https://copy-auth.example.com',
      backends: [{ url: 'http://127.0.0.1:8096' }],
      basic_auth: {
        enabled: true,
        realm: 'Vault',
        users: [{ username: 'alice', has_password: true }]
      }
    })
    await flushPromises()
    await openSection(copyWrapper, 'security')
    expect(copyWrapper.get('[data-test="basic-auth-password"]').attributes('placeholder')).toBe('设置密码')

    await copyWrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    expect(copyWrapper.text()).toContain('用户 alice 需要设置密码')

    // Case 2: Edit mode renaming an existing user clears stored-password eligibility and requires a password.
    const editWrapper = mountForm({
      id: 90,
      frontend_url: 'https://rename-auth.example.com',
      backends: [{ url: 'http://127.0.0.1:8096' }],
      basic_auth: {
        enabled: true,
        realm: 'Vault',
        users: [{ username: 'alice', has_password: true }]
      }
    })
    await flushPromises()
    await openSection(editWrapper, 'security')
    expect(editWrapper.get('[data-test="basic-auth-password"]').attributes('placeholder')).toBe('留空保持原密码')

    await editWrapper.get('[data-test="basic-auth-username"]').setValue('bob')
    expect(editWrapper.get('[data-test="basic-auth-password"]').attributes('placeholder')).toBe('设置密码')

    await editWrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.updateMutateAsync).not.toHaveBeenCalled()
    expect(editWrapper.text()).toContain('用户 bob 需要设置密码')
  })
})

describe('RuleForm inline plugin capability shortcuts', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    mocks.fetchPluginCapabilitiesStatus.mockReset()
    mocks.fetchPluginPackageDetail.mockReset()
    mocks.installPlugin.mockReset()
    mocks.enablePlugin.mockReset()
    mocks.query.data.value = { agentId: 'edge-a', providers: [] }
    mocks.query.isLoading.value = false
    mocks.query.isFetching.value = false
    mocks.query.isError.value = false
    mocks.query.isSuccess.value = true
    mocks.query.error.value = null
    mocks.relayListeners.value = []
  })

  it('surfaces WAF/IP-policy/rate-limit status and submits bound policy_ref on create and clear on edit', async () => {
    mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({
      marketplace_available: true,
      capabilities: [
        {
          plugin_id: 'waf',
          display_name: 'Web 防火墙',
          state: 'enabled',
          installed: true,
          enabled: true,
          ui_href: '/panel-api/plugins/waf/',
          detail_route: '/plugins/waf',
          marketplace_route: '/plugins/marketplace/waf',
          policies: [{ policy_id: 'waf-default', label: 'waf-default' }]
        },
        {
          plugin_id: 'ip-policy',
          display_name: 'IP 策略',
          state: 'installed_disabled',
          installed: true,
          enabled: false,
          detail_route: '/plugins/ip-policy',
          marketplace_route: '/plugins/marketplace/ip-policy'
        },
        {
          plugin_id: 'rate-limit',
          display_name: '速率限制',
          state: 'not_installed',
          installed: false,
          enabled: false,
          marketplace_available: true,
          marketplace_installable: true,
          install_candidate: { source_id: 'official', source_kind: 'official', plugin_id: 'rate-limit', version: '0.1.1', digest: 'a'.repeat(64) },
          detail_route: '/plugins/rate-limit',
          marketplace_route: '/plugins/marketplace/rate-limit'
        }
      ]
    })

    const wrapper = mountForm()
    await fillFrontend(wrapper, 'secure.example.com')
    await wrapper.get('#backend-url').setValue('10.0.0.2:8080')
    await openSection(wrapper, 'security')

    expect(mocks.fetchPluginCapabilitiesStatus).toHaveBeenCalledWith({
      ids: ['waf', 'ip-policy', 'rate-limit'],
      agentId: 'edge-a',
      extensionPoint: 'http.request'
    })
    expect(wrapper.get('[data-test="rule-plugin-capabilities"]').exists()).toBe(true)
    await wrapper.get('[data-test="plugin-capability-bind-waf"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0].policy_ref).toEqual({ id: 'waf-default' })

    // Clearing an existing policy_ref during edit sends { id: '' }
    const editWrapper = mountForm({
      id: 41,
      frontend_url: 'https://secure.example.com',
      backends: [{ url: 'http://10.0.0.2:8080' }],
      policy_ref: { id: 'waf-default' }
    })
    await openSection(editWrapper, 'security')
    await editWrapper.get('[data-test="inline-policy-binding-clear"]').trigger('click')
    await editWrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.updateMutateAsync.mock.calls[0][0].policy_ref).toEqual({ id: '' })
  })

  it('shows non-blocking guidance when plugin status fails and still saves HTTP rules', async () => {
    mocks.fetchPluginCapabilitiesStatus.mockRejectedValue(new Error('marketplace offline'))

    const wrapper = mountForm()
    await fillFrontend(wrapper, 'offline-ok.example.com')
    await wrapper.get('#backend-url').setValue('10.0.0.3:8080')
    await openSection(wrapper, 'security')

    expect(wrapper.get('[data-test="plugin-capability-load-error"]').text()).toContain('不影响保存当前配置')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0]).not.toHaveProperty('policy_ref')
  })

  it('preserves bound policy_ref and overlay when copying an HTTP rule without an id', async () => {
    mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({
      marketplace_available: true,
      capabilities: [
        {
          plugin_id: 'waf',
          display_name: 'Web 防火墙',
          state: 'enabled',
          installed: true,
          enabled: true,
          detail_route: '/plugins/waf',
          marketplace_route: '/plugins/marketplace/waf',
          policies: [
            { policy_id: 'waf-default', label: 'waf-default' },
            { policy_id: 'waf-strict', label: 'waf-strict' }
          ]
        }
      ]
    })

    const copyWrapper = mountForm({
      frontend_url: 'https://copy-policy.example.com',
      backends: [{ url: 'http://10.0.0.5:8080' }],
      policy_ref: { id: 'waf-default', overlay: { mode: 'deny' } }
    })
    await flushPromises()
    await copyWrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0].policy_ref).toEqual({
      id: 'waf-default',
      overlay: { mode: 'deny' }
    })

    // Switching policy_ref on a copied rule submits the newly selected policy without stale overlay
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    await openSection(copyWrapper, 'security')
    await selectOption(copyWrapper, '[data-name="inline-policy-ref"]', 'waf-strict')
    await copyWrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0].policy_ref).toEqual({ id: 'waf-strict' })
  })
})

describe('RuleForm progressive workbench UX', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    mocks.fetchPluginCapabilitiesStatus.mockReset().mockResolvedValue({ marketplace_available: false, capabilities: [] })
    mocks.query.data.value = { agentId: 'edge-a', providers: [] }
    mocks.query.isLoading.value = false
    mocks.query.isFetching.value = false
    mocks.query.isError.value = false
    mocks.query.isSuccess.value = true
    mocks.query.error.value = null
    mocks.relayListeners.value = []
  })

  it('updates RuleFlowPreview in real time and jumps to collapsed modules when clicking capability badges', async () => {
    const wrapper = mountForm({
      id: 51,
      frontend_url: 'https://app.example.com',
      backends: [{ url: 'http://10.0.0.1:8080' }, { url: 'http://10.0.0.2:8080' }],
      redirect_http_to_https: true,
      redirect_http_status: 308,
      http3_enabled: true,
      basic_auth: { enabled: true, realm: 'Admin', users: [{ username: 'root', has_password: true }] },
      security_headers: { hsts: true, x_frame_options: 'SAMEORIGIN', referrer_policy: '' },
      cors: { enabled: true, allow_origins: ['https://web.example.com'] },
      relay_layers: [[1], [2]]
    })
    await flushPromises()

    const preview = wrapper.get('[data-test="rule-flow-preview"]')
    expect(preview.text()).toContain('app.example.com')
    expect(preview.text()).toContain('HTTP→HTTPS 308')
    expect(preview.text()).toContain('HTTP/3')
    expect(preview.text()).toContain('Basic Auth')
    expect(preview.text()).toContain('安全头')
    expect(preview.text()).toContain('CORS')
    expect(preview.text()).toContain('Relay 2 跳')
    expect(preview.text()).toContain('2 个后端')

    // All 4 advanced modules start collapsed even when configured, showing configured count badges
    expect(sectionTrigger(wrapper, 'security').attributes('aria-expanded')).toBe('false')
    expect(sectionTrigger(wrapper, 'headers').attributes('aria-expanded')).toBe('false')
    expect(sectionTrigger(wrapper, 'routing').attributes('aria-expanded')).toBe('false')

    // Clicking the Basic Auth capability badge expands the security module
    await wrapper.get('[data-test="rule-flow-cap-basic-auth"]').trigger('click')
    await flushPromises()
    expect(sectionTrigger(wrapper, 'security').attributes('aria-expanded')).toBe('true')

    // Clicking the Relay badge expands the routing module
    await wrapper.get('[data-test="rule-flow-cap-relay"]').trigger('click')
    await flushPromises()
    expect(sectionTrigger(wrapper, 'routing').attributes('aria-expanded')).toBe('true')
  })

  it('shows direct-forward indicator in RuleFlowPreview when no policies or relay are configured', async () => {
    const wrapper = mountForm()
    await flushPromises()
    expect(wrapper.get('[data-test="rule-flow-direct"]').text()).toContain('直连转发')
  })

  it('applies create-mode scene presets without overwriting entered domain or backend and hides presets on edit/copy', async () => {
    const wrapper = mountForm()
    await flushPromises()
    expect(wrapper.find('[data-test="rule-presets"]').exists()).toBe(true)

    await fillFrontend(wrapper, 'emby.myhome.io')
    await wrapper.get('#backend-url').setValue('192.168.10.8:8096')

    // Apply HTTPS Site preset
    await wrapper.get('[data-preset="https-site"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('#frontend-url').element.value).toBe('emby.myhome.io')
    expect(wrapper.get('#backend-url').element.value).toBe('192.168.10.8:8096')
    expect(wrapper.get('input[name="redirect_http_to_https"]').element.checked).toBe(true)
    expect(wrapper.get('[data-test="rule-flow-cap-security-headers"]').exists()).toBe(true)

    // Apply Emby / Media Server preset
    await wrapper.get('[data-preset="media-server"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('#frontend-url').element.value).toBe('emby.myhome.io')
    expect(wrapper.get('#backend-url').element.value).toBe('192.168.10.8:8096')
    expect(wrapper.get('input[name="rillight_acceleration"]').element.checked).toBe(true)

    // Apply Intranet HTTP preset -> switches to HTTP and hides HTTPS options
    await wrapper.get('[data-preset="intranet-http"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('#frontend-url').element.value).toBe('emby.myhome.io')
    expect(wrapper.get('#backend-url').element.value).toBe('192.168.10.8:8096')
    expect(wrapper.find('[data-test="https-entry-card"]').exists()).toBe(false)

    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0].frontend_url).toBe('http://emby.myhome.io')
    expect(mocks.createMutateAsync.mock.calls[0][0].backends).toEqual([{ url: 'https://192.168.10.8:8096' }])

    // Hidden on edit and copy
    const editWrapper = mountForm({ id: 52, frontend_url: 'https://edit.example.com', backends: [{ url: 'http://10.0.0.1:80' }] })
    expect(editWrapper.find('[data-test="rule-presets"]').exists()).toBe(false)

    const copyWrapper = mountForm({ frontend_url: 'https://copy.example.com', backends: [{ url: 'http://10.0.0.1:80' }] })
    expect(copyWrapper.find('[data-test="rule-presets"]').exists()).toBe(false)
  })

  it('renders RuleForm in en-US across core and all 4 expanded workbench modules with zero Chinese leaks', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountForm()
    await flushPromises()

    await openSection(wrapper, 'security')
    await openSection(wrapper, 'headers')
    await openSection(wrapper, 'upstream')
    await openSection(wrapper, 'routing')
    await flushPromises()

    expect(wrapper.text()).toContain('Core Configuration')
    expect(wrapper.text()).toContain('Access Security & Protection')
    expect(wrapper.text()).toContain('Security Headers, CORS & Response Headers')
    expect(wrapper.text()).toContain('Upstream & Proxy Tuning')
    expect(wrapper.text()).toContain('Relay Chain, Egress & Logging')
    expect(wrapper.text()).not.toMatch(/[\u4E00-\u9FFF]/)
  })

  it('uses novalidate so collapsed keepMounted number inputs validate via handleSubmit, auto-expand, and focus', async () => {
    const wrapper = mountForm()
    await flushPromises()

    expect(wrapper.get('form').attributes('novalidate')).toBeDefined()

    await fillFrontend(wrapper, 'nums.example.com')
    await wrapper.get('#backend-url').setValue('10.0.0.10:8080')

    // Set negative HSTS max-age and negative CORS max-age, then collapse headers section
    await openSection(wrapper, 'headers')
    await wrapper.get('input[name="security_hsts"]').setValue(true)
    await wrapper.get('#hsts-max-age').setValue('-10')
    await wrapper.get('input[name="cors_enabled"]').setValue(true)
    await wrapper.get('#cors-max-age').setValue('-5')
    await sectionTrigger(wrapper, 'headers').trigger('click')
    expect(sectionTrigger(wrapper, 'headers').attributes('aria-expanded')).toBe('false')

    // Set negative dial timeout, then collapse upstream section
    await openSection(wrapper, 'upstream')
    await wrapper.get('#timeout-dial-ms').setValue('-1')
    await sectionTrigger(wrapper, 'upstream').trigger('click')
    expect(sectionTrigger(wrapper, 'upstream').attributes('aria-expanded')).toBe('false')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    expect(sectionTrigger(wrapper, 'headers').attributes('aria-expanded')).toBe('true')
    expect(sectionTrigger(wrapper, 'upstream').attributes('aria-expanded')).toBe('true')
    expect(wrapper.text()).toContain('HSTS Max-Age 必须为不小于 0 的整数秒')
    expect(wrapper.text()).toContain('CORS Preflight Max-Age 必须为不小于 0 的整数秒')
    expect(wrapper.text()).toContain('超时必须为 0 ~ 3600000 之间的整数毫秒')
    expect(document.activeElement).toBe(wrapper.get('#hsts-max-age').element)

    // Fix HSTS max-age -> next submit focuses #cors-max-age
    await wrapper.get('#hsts-max-age').setValue('31536000')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(wrapper.get('#cors-max-age').element)

    // Fix CORS max-age and dial timeout -> submits cleanly
    await wrapper.get('#cors-max-age').setValue('600')
    await wrapper.get('#timeout-dial-ms').setValue('2000')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
  })
})

function publishedPortFixture(agentId, extra = {}) {
  return {
    kind: 'published_port',
    instance_id: extra.instance_id || 'control-1',
    plugin_id: extra.plugin_id || 'sample.plugin',
    display_name: extra.display_name || 'hubproxy',
    agent_id: agentId,
    state: extra.state || 'active',
    resource_id: extra.resource_id || 'hubproxy',
    port: extra.port || 5000
  }
}

function providerFixture(agentId) {
  return {
    instance_id: agentId === 'edge-a' ? 'accelerator-installed' : `accelerator-${agentId}`,
    plugin_id: 'accelerator-sources',
    provider_id: 'default',
    display_name: '加速源',
    agent_id: agentId,
    ready_generation: `generation-${agentId}`,
    state: 'active'
  }
}
