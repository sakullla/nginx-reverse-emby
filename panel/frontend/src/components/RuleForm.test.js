import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import RuleForm from './RuleForm.vue'

const mocks = vi.hoisted(() => ({
  createMutateAsync: vi.fn(),
  updateMutateAsync: vi.fn(),
  query: null,
  queryOptions: null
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

vi.mock('../hooks/useRules', () => ({
  formatRuleMutationError: (error) => error,
  useCreateRule: () => ({ isPending: { value: false }, mutateAsync: mocks.createMutateAsync }),
  useUpdateRule: () => ({ isPending: { value: false }, mutateAsync: mocks.updateMutateAsync })
}))

vi.mock('../hooks/useRelayListeners', () => ({
  useAllRelayListeners: () => ({ data: { value: [] } })
}))

vi.mock('../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({ data: { value: [] } })
}))

vi.mock('../context/AgentContext', () => ({
  useAgent: () => ({ systemInfo: { value: {} } })
}))

function mountForm(initialData = null, agentId = 'edge-a') {
  return mount(RuleForm, {
    props: { agentId, initialData },
    global: { stubs: { RelayChainInput: true, RouterLink: true } }
  })
}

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
  })

  it('uses a picker-specific cache key instead of the rules-page catalog shape', () => {
    mountForm()

    expect(mocks.queryOptions.queryKey.value).toEqual(['rule-form-http-backend-providers', 'edge-a'])
  })

  it('publishes one canonical provider reference without internal runtime fields', async () => {
    const wrapper = mountForm()
    await fillFrontend(wrapper)
    await switchToProvider(wrapper)
    await wrapper.get('select[name="http-backend-provider"]').setValue('accelerator-installed:default')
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

    expect(wrapper.get('select[name="http-backend-provider"]').element.value).toBe('accelerator-installed:default')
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
    expect(wrapper.get('select[name="http-backend-provider"]').attributes('disabled')).toBeDefined()
    await wrapper.get('form').trigger('submit')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()

    await wrapper.get('.provider-picker__error button').trigger('click')
    await flushPromises()
    expect(mocks.query.refetch).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('加速源')
    expect(wrapper.get('select[name="http-backend-provider"]').attributes('disabled')).toBeUndefined()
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

    expect(wrapper.get('select[name="http-backend-provider"]').attributes('disabled')).toBeDefined()
    expect(wrapper.text()).not.toContain('accelerator-installed')
    await wrapper.get('form').trigger('submit')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()

    mocks.query.data.value = { agentId: 'edge-b', providers: [providerFixture('edge-b')] }
    mocks.query.isFetching.value = false
    await flushPromises()
    const select = wrapper.get('select[name="http-backend-provider"]')
    expect(select.attributes('disabled')).toBeUndefined()
    expect(wrapper.text()).toContain('accelerator-edge-b')
    await select.setValue('accelerator-edge-b:default')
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
    await wrapper.get('select[name="http-backend-provider"]').setValue('accelerator-mirror:mirror')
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
    const select = wrapper.get('select[name="http-backend-provider"]')
    await select.setValue('accelerator-mirror:mirror')
    await select.setValue('accelerator-installed:default')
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

    expect(wrapper.text()).toContain('hubproxy · 5000')
    expect(wrapper.text()).toContain('hubproxy · 5001')
    expect(wrapper.text()).toContain('（当前不可用）')
    const select = wrapper.get('select[name="http-backend-provider"]')
    const unavailable = select.findAll('option').find((option) => option.text().includes('5001'))
    expect(unavailable.attributes('disabled')).toBeDefined()

    await select.setValue('port:control-1:hubproxy:5000')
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
    expect(wrapper.text()).toContain('hubproxy · 5000')

    mocks.query.isFetching.value = true
    await wrapper.setProps({ agentId: 'edge-b' })
    await flushPromises()
    expect(wrapper.text()).not.toContain('hubproxy · 5000')
    await wrapper.get('form').trigger('submit')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()

    mocks.query.data.value = {
      agentId: 'edge-b',
      providers: [publishedPortFixture('edge-b', { resource_id: 'other', port: 8080, display_name: 'other', instance_id: 'control-2' })]
    }
    mocks.query.isFetching.value = false
    await flushPromises()
    expect(wrapper.text()).toContain('other · 8080')
    expect(wrapper.text()).not.toContain('hubproxy · 5000')
    await wrapper.get('select[name="http-backend-provider"]').setValue('port:control-2:other:8080')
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
    await wrapper.get('select[name="http-backend-provider"]').setValue('port:control-1:hubproxy:5000')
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
  })

  function mountAttached() {
    return mount(RuleForm, {
      props: { agentId: 'edge-a', initialData: null },
      attachTo: document.body,
      global: { stubs: { RelayChainInput: true, RouterLink: true } }
    })
  }

  function tabButton(wrapper, tab) {
    return wrapper.get(`.form-tabs__btn[data-tab="${tab}"]`)
  }

  it.each([undefined, true])('edits Rillight acceleration from its stored value %s', async (stored) => {
    const wrapper = mountForm({
      id: 41,
      frontend_url: 'https://media.example.com',
      backends: [{ url: 'https://origin.example.net' }],
      rillight_acceleration: stored
    })
    await tabButton(wrapper, 'headers').trigger('click')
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

  it('returns to the basic tab, marks it and focuses the first invalid field', async () => {
    const wrapper = mountAttached()
    await flushPromises()
    await tabButton(wrapper, 'headers').trigger('click')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const basic = tabButton(wrapper, 'basic')
    expect(basic.attributes('aria-selected')).toBe('true')
    expect(basic.find('.form-tabs__dot--error').exists()).toBe(true)
    expect(basic.attributes('aria-describedby')).toBe('rule-form-tab-error-hint')
    expect(document.activeElement).toBe(wrapper.get('#frontend-url').element)
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()

    await wrapper.get('#frontend-url').setValue('media.example.com')
    await wrapper.get('#backend-url').setValue('192.168.1.10:8096')
    expect(tabButton(wrapper, 'basic').find('.form-tabs__dot--error').exists()).toBe(false)
    wrapper.unmount()
  })

  it('switches to the advanced tab and focuses an invalid custom header', async () => {
    const wrapper = mountAttached()
    await flushPromises()
    await fillFrontend(wrapper)
    await wrapper.get('#backend-url').setValue('192.168.1.10:8096')
    await tabButton(wrapper, 'headers').trigger('click')
    await wrapper.get('.more-toggle').trigger('click')
    const addHeader = wrapper.findAll('.more-panel button').find((button) => button.text() === '添加')
    await addHeader.trigger('click')
    await tabButton(wrapper, 'basic').trigger('click')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const headers = tabButton(wrapper, 'headers')
    expect(headers.attributes('aria-selected')).toBe('true')
    expect(headers.find('.form-tabs__dot--error').exists()).toBe(true)
    expect(tabButton(wrapper, 'basic').find('.form-tabs__dot--error').exists()).toBe(false)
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
