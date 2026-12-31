import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import RelayListenerForm from './RelayListenerForm.vue'
import { getSelectOptions, selectOption } from '../test/selectHelpers'
import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'

const mountedWrappers = []

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  document.body.innerHTML = ''
})

const mocks = vi.hoisted(() => ({
  createMutateAsync: vi.fn(),
  updateMutateAsync: vi.fn()
}))

vi.mock('../hooks/useRelayListeners', () => ({
  useCreateRelayListener: () => ({
    isPending: { value: false },
    mutateAsync: mocks.createMutateAsync
  }),
  useUpdateRelayListener: () => ({
    isPending: { value: false },
    mutateAsync: mocks.updateMutateAsync
  })
}))

function mountForm(props = {}) {
  const wrapper = mount(RelayListenerForm, {
    attachTo: document.body,
    global: { plugins: [[VueQueryPlugin, { queryClient: new QueryClient() }]] },
    props: {
      agentId: 'local',
      ...props
    }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

function selectGroupByLabel(wrapper, labelText) {
  const group = wrapper
    .findAll('.form-group')
    .find((item) => item.find('.form-label').exists() && item.find('.form-label').text() === labelText)
  if (!group) throw new Error(`Missing form group: ${labelText}`)
  return group
}

async function chooseByLabel(wrapper, labelText, value) {
  const group = selectGroupByLabel(wrapper, labelText)
  const section = group.element.closest('.workbench-section')
  const trigger = section?.querySelector('.workbench-section__trigger')
  if (trigger?.getAttribute('aria-expanded') === 'false') {
    trigger.click()
    await flushPromises()
  }
  return selectOption(group, '.base-select__trigger', value)
}

async function fillRequiredFields(wrapper) {
  await wrapper.get('#relay-name').setValue('relay-main')
  await wrapper.get('input[type="number"]').setValue(7443)
  await wrapper.get('#relay-endpoint').setValue('relay.example.com:7443')
}

async function submit(wrapper) {
  await wrapper.get('form').trigger('submit')
  await flushPromises()
}

function baseInitialData(overrides = {}) {
  return {
    id: 7,
    related_services_count: 0,
    name: 'relay-existing',
    bind_hosts: ['0.0.0.0'],
    listen_port: 7443,
    public_host: 'relay.example.com',
    public_port: 7443,
    transport_mode: 'tls_tcp',
    enabled: true,
    certificate_source: 'auto_relay_ca',
    trust_mode_source: 'auto',
    ...overrides
  }
}

describe('RelayListenerForm transport behavior', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset()
    mocks.updateMutateAsync.mockReset()
    mocks.createMutateAsync.mockResolvedValue({})
    mocks.updateMutateAsync.mockResolvedValue({})
  })

  it('starts with an empty listen port instead of zero', () => {
    const wrapper = mountForm()
    const portInput = wrapper.get('input[type="number"]')
    expect(portInput.element.value).toBe('')
    expect(wrapper.get('[data-test="relay-form-advanced"] .workbench-section__trigger').attributes('aria-expanded')).toBe('false')
  })

  it('associates field errors with their inputs for screen readers', async () => {
    const wrapper = mountForm()

    await wrapper.get('input[type="number"]').setValue(7443)
    await wrapper.get('#relay-endpoint').setValue('relay.example.com:7443')
    await submit(wrapper)

    const nameInput = wrapper.get('#relay-name')
    expect(nameInput.attributes('aria-invalid')).toBe('true')
    expect(nameInput.attributes('aria-describedby')).toBe('relay-name-error')
    expect(wrapper.get('#relay-name-error').text()).toContain('请输入监听器名称')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
  })

  it('submits the default TLS/TCP transport with automatic trust', async () => {
    const wrapper = mountForm()

    await fillRequiredFields(wrapper)
    await submit(wrapper)

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0]).toMatchObject({
      name: 'relay-main',
      relay_acceleration: false,
      transport_mode: 'tls_tcp',
      allow_transport_fallback: true,
      obfs_mode: 'off',
      certificate_source: 'auto_relay_ca',
      trust_mode_source: 'auto',
      tls_mode: 'pin_and_ca'
    })
  })

  it('loads and clears node acceleration independently of the transport', async () => {
    const wrapper = mountForm({ initialData: baseInitialData({ relay_acceleration: true }) })
    await wrapper.get('[data-test="relay-form-advanced"] .workbench-section__trigger').trigger('click')
    const toggle = wrapper.get('#relay-acceleration')

    expect(toggle.attributes('aria-checked')).toBe('true')
    await chooseByLabel(wrapper, '传输协议', 'quic')
    await toggle.trigger('click')
    await submit(wrapper)

    expect(mocks.updateMutateAsync).not.toHaveBeenCalled()
    expect(document.querySelector('[role="alertdialog"]').textContent).toContain('quic')
    document.querySelector('.delete-dialog__btn--confirm').click()
    await flushPromises()
    expect(mocks.updateMutateAsync.mock.calls[0][0]).toMatchObject({
      relay_acceleration: false,
      transport_mode: 'quic',
      allow_transport_fallback: true
    })
  })

  it('offers only TLS/TCP and QUIC transports via BaseSelect', async () => {
    const wrapper = mountForm()
    expect(wrapper.findAll('select')).toHaveLength(0)

    const options = await getSelectOptions(selectGroupByLabel(wrapper, '传输协议'), '.base-select__trigger')
    expect(options.map((option) => option.value)).toEqual([
      'tls_tcp',
      'quic'
    ])
  })

  it('maps bind hosts and the public endpoint into QUIC submissions', async () => {
    const wrapper = mountForm()

    await fillRequiredFields(wrapper)
    await chooseByLabel(wrapper, '传输协议', 'quic')
    await wrapper.get('textarea.textarea--hosts').setValue('0.0.0.0\n127.0.0.1')
    await wrapper.get('#relay-endpoint').setValue('relay.example.com:7443')
    await submit(wrapper)

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0]).toMatchObject({
      transport_mode: 'quic',
      allow_transport_fallback: true,
      obfs_mode: 'off',
      listen_port: 7443,
      bind_hosts: ['0.0.0.0', '127.0.0.1'],
      public_host: 'relay.example.com',
      public_port: 7443
    })
  })

  it('offers a pasted public port but preserves an intentional mapping and pending tag', async () => {
    const wrapper = mountForm()
    await wrapper.get('#relay-name').setValue('relay')
    await wrapper.get('#relay-endpoint').setValue('[2001:db8::12]:443')
    expect(wrapper.get('#relay-port').element.value).toBe('')
    await wrapper.get('.relay-listener-form__use-port').trigger('click')
    expect(wrapper.get('#relay-port').element.value).toBe('443')
    expect(document.activeElement).toBe(wrapper.get('#relay-port').element)
    await wrapper.get('#relay-port').setValue(9443)
    await wrapper.get('#relay-tags').setValue('edge')
    expect(wrapper.text()).toContain('公网端口 443 → 节点监听端口 9443')
    await submit(wrapper)
    expect(mocks.createMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      public_host: '2001:db8::12', public_port: 443, listen_port: 9443, tags: ['edge']
    }))
  })

  it('offers just the host and explicit port from a web URL and previews the actual route', async () => {
    const wrapper = mountForm()
    await wrapper.get('#relay-name').setValue('proxy')
    await wrapper.get('#relay-port').setValue(7443)
    const endpoint = wrapper.get('#relay-endpoint')
    await endpoint.setValue('https://someone:secret@host.example.org:443')
    expect(wrapper.find('[data-testid="relay-use-endpoint"]').exists()).toBe(false)
    await endpoint.setValue('https://[2001:db8::9]:443/admin?token=hidden')
    const useAddress = wrapper.get('[data-testid="relay-use-endpoint"]')
    expect(useAddress.text()).toContain('[2001:db8::9]:443')
    expect(useAddress.text()).not.toContain('hidden')
    await useAddress.trigger('click')
    expect(endpoint.element.value).toBe('[2001:db8::9]:443')
    expect(document.activeElement).toBe(endpoint.element)
    const preview = wrapper.get('[data-testid="relay-path-preview"]')
    expect(preview.text()).toContain('0.0.0.0:7443')
    expect(preview.text()).toContain('[2001:db8::9]:443')
    await chooseByLabel(wrapper, '传输协议', 'quic')
    expect(preview.text()).toContain('QUIC')
    await submit(wrapper)
    expect(mocks.createMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      public_host: '2001:db8::9', public_port: 443, listen_port: 7443, transport_mode: 'quic'
    }))
  })

  it('can remove redundant addresses while preserving an implicitly selected public host', async () => {
    const wrapper = mountForm()
    await wrapper.get('#relay-name').setValue('edge')
    await wrapper.get('#relay-port').setValue(8443)
    await wrapper.get('[data-test="relay-form-advanced"] .workbench-section__trigger').trigger('click')
    await wrapper.get('#relay-bind-hosts').setValue('0.0.0.0\n::')
    expect(wrapper.find('[data-testid="relay-bind-overlap"]').exists()).toBe(false)
    await wrapper.get('#relay-bind-hosts').setValue('0.0.0.0\n203.0.113.21\n::')
    await wrapper.get('[data-testid="relay-bind-overlap"] button').trigger('click')
    expect(wrapper.get('#relay-bind-hosts').element.value).toBe('0.0.0.0\n::')
    expect(wrapper.get('#relay-endpoint').element.value).toBe('203.0.113.21')
    expect(wrapper.find('[data-testid="relay-bind-overlap"]').exists()).toBe(false)
    await submit(wrapper)
    expect(mocks.createMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      public_host: '203.0.113.21', bind_hosts: ['0.0.0.0', '::']
    }))
  })

  it('keeps malformed addresses and ports out of the preview and the request', async () => {
    const wrapper = mountForm()
    await fillRequiredFields(wrapper)
    for (const invalid of ['[invalid]', 'missing]', 'example.org:65536', '192.168.0.999']) {
      await wrapper.get('#relay-endpoint').setValue(invalid)
      expect(wrapper.find('[data-testid="relay-path-preview"]').exists()).toBe(false)
      await submit(wrapper)
      expect(mocks.createMutateAsync).not.toHaveBeenCalled()
      expect(wrapper.get('#relay-endpoint').attributes('aria-invalid')).toBe('true')
    }
  })

  it('explicitly replaces a previously saved public host and port when reverting to the local endpoint', async () => {
    const wrapper = mountForm({ initialData: baseInitialData({ bind_hosts: ['203.0.113.5'], public_port: 443 }) })
    await wrapper.get('#relay-endpoint').setValue('')
    await wrapper.get('#relay-port').setValue(8443)
    await submit(wrapper)
    expect(mocks.updateMutateAsync).not.toHaveBeenCalled()
    document.querySelector('.delete-dialog__btn--confirm').click()
    await flushPromises()
    expect(mocks.updateMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      public_host: '203.0.113.5', public_port: 8443, listen_port: 8443
    }))
  })

  it('only submits the chosen trust fields and preserves drafts across mode changes', async () => {
    const wrapper = mountForm()
    await fillRequiredFields(wrapper)
    await chooseByLabel(wrapper, '信任策略', 'custom')
    await wrapper.get('#relay-pin-set').setValue('spki_sha256:sample')
    wrapper.findComponent({ name: 'CertificatePicker' }).vm.$emit('update:modelValue', ['3', '11'])
    await chooseByLabel(wrapper, '信任策略', 'auto')
    expect(wrapper.find('#relay-pin-set').exists()).toBe(false)
    await chooseByLabel(wrapper, '信任策略', 'custom')
    expect(wrapper.get('#relay-pin-set').element.value).toBe('spki_sha256:sample')
    await chooseByLabel(wrapper, 'TLS 模式', 'ca_only')
    expect(wrapper.find('#relay-pin-set').exists()).toBe(false)
    await submit(wrapper)
    expect(mocks.createMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      tls_mode: 'ca_only', pin_set: [], trusted_ca_certificate_ids: [3, 11]
    }))
  })

  it('focuses the CA picker when the required pin is present but the CA is missing', async () => {
    const wrapper = mountForm()
    await fillRequiredFields(wrapper)
    await chooseByLabel(wrapper, '信任策略', 'custom')
    await wrapper.get('#relay-pin-set').setValue('spki_sha256:')
    await submit(wrapper)
    expect(document.activeElement).toBe(wrapper.get('#relay-pin-set').element)
    expect(wrapper.get('#relay-trust-material-error').text()).toContain('格式')
    await wrapper.get('#relay-pin-set').setValue('spki_sha256:sample')
    await submit(wrapper)
    expect(document.activeElement).toBe(wrapper.get('#relay-trusted-ca').element)
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
  })

  it('preserves an explicitly disabled QUIC fallback while editing', async () => {
    const wrapper = mountForm({
      initialData: baseInitialData({
        transport_mode: 'quic',
        allow_transport_fallback: false
      })
    })

    await submit(wrapper)

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.updateMutateAsync.mock.calls[0][0]).toMatchObject({
      id: 7,
      transport_mode: 'quic',
      allow_transport_fallback: false,
      obfs_mode: 'off'
    })
  })

  it.each(['tls_tcp', 'quic'])('edits a PKI listener over %s without requiring a legacy certificate', async (transportMode) => {
    const wrapper = mountForm({
      initialData: baseInitialData({
        certificate_source: undefined,
        trust_mode_source: undefined,
        certificate_id: null,
        tls_mode: 'pki_mtls',
        pin_set: null,
        trusted_ca_certificate_ids: null,
        allow_self_signed: false,
        transport_mode: transportMode
      })
    })

    await wrapper.get('#relay-name').setValue('relay-renamed')
    await submit(wrapper)

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    const payload = mocks.updateMutateAsync.mock.calls[0][0]
    expect(payload).toMatchObject({ id: 7, name: 'relay-renamed', transport_mode: transportMode })
    for (const field of ['certificate_id', 'certificate_source', 'trust_mode_source', 'tls_mode', 'pin_set', 'trusted_ca_certificate_ids', 'allow_self_signed']) {
      expect(payload).not.toHaveProperty(field)
    }
    expect(wrapper.text()).toContain('内部 PKI（双向 TLS）')
    expect(wrapper.find('#relay-cert').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('绑定监听证书')
    expect(wrapper.text()).not.toContain('信任策略')
    expect(wrapper.find('[data-test="relay-form-trust"]').exists()).toBe(false)
    expect(wrapper.emitted('success')).toHaveLength(1)
  })

  it('still validates the endpoint when editing a PKI listener', async () => {
    const wrapper = mountForm({ initialData: baseInitialData({ tls_mode: 'pki_mtls' }) })
    await wrapper.get('#relay-endpoint').setValue('')
    await submit(wrapper)

    expect(mocks.updateMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('使用通配绑定地址时必须填写公网入口')
  })

  it('still requires a bound certificate for an enabled legacy listener', async () => {
    const wrapper = mountForm({
      initialData: baseInitialData({
        certificate_source: 'existing_certificate',
        tls_mode: 'pin_only'
      })
    })
    await submit(wrapper)

    expect(mocks.updateMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('启用监听器时必须绑定监听证书')
  })

  it('rejects empty bind hosts and zero ports before submit', async () => {
    const wrapper = mountForm()

    await wrapper.get('#relay-name').setValue('relay-main')
    await wrapper.get('textarea.textarea--hosts').setValue('   \n  ')
    await wrapper.get('input[type="number"]').setValue(0)
    await submit(wrapper)

    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('请至少填写一个绑定地址')
    expect(wrapper.text()).toContain('监听端口必须在 1-65535 之间')
  })

  it('requires a public endpoint when every bind host is unspecified', async () => {
    const wrapper = mountForm()

    await wrapper.get('#relay-name').setValue('relay-main')
    await wrapper.get('input[type="number"]').setValue(7443)
    await submit(wrapper)

    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('使用通配绑定地址时必须填写公网入口')
  })

  it('allows a concrete bind host to serve as the certificate endpoint', async () => {
    const wrapper = mountForm()

    await wrapper.get('#relay-name').setValue('relay-main')
    await wrapper.get('input[type="number"]').setValue(7443)
    await wrapper.get('textarea.textarea--hosts').setValue('127.0.0.1')
    await submit(wrapper)

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0]).toMatchObject({ bind_hosts: ['127.0.0.1'] })
    expect(mocks.createMutateAsync.mock.calls[0][0]).not.toHaveProperty('public_host')
  })

  it('rejects an unspecified public endpoint', async () => {
    const wrapper = mountForm()

    await wrapper.get('#relay-name').setValue('relay-main')
    await wrapper.get('input[type="number"]').setValue(7443)
    await wrapper.get('#relay-endpoint').setValue('0.0.0.0:7443')
    await submit(wrapper)

    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('公网入口必须是具体的 DNS 名称或 IP 地址')
  })

  it.each(['*', 'bad..name', '-bad.example.test', 'bad_.example.test'])(
    'rejects invalid certificate endpoint %s',
    async (endpoint) => {
      const wrapper = mountForm()

      await wrapper.get('#relay-name').setValue('relay-main')
      await wrapper.get('input[type="number"]').setValue(7443)
      await wrapper.get('#relay-endpoint').setValue(endpoint)
      await submit(wrapper)

      expect(mocks.createMutateAsync).not.toHaveBeenCalled()
      expect(wrapper.text()).toContain('公网入口必须是具体的 DNS 名称或 IP 地址')
    }
  )

  it('expands advanced settings when switching trust mode to custom', async () => {
    const wrapper = mountForm()

    expect(wrapper.find('.advanced-panel').exists()).toBe(false)
    await chooseByLabel(wrapper, '信任策略', 'custom')
    await flushPromises()

    expect(wrapper.find('.advanced-panel').exists()).toBe(true)
    expect(wrapper.get('#relay-pin-set').exists()).toBe(true)
  })

  it('auto-expands advanced settings and focuses pin set when custom trust material is missing', async () => {
    const wrapper = mountForm()
    await fillRequiredFields(wrapper)
    await chooseByLabel(wrapper, '信任策略', 'custom')
    await flushPromises()
    // Collapse advanced panel manually before submit.
    await wrapper.get('[data-test="relay-form-advanced"] .workbench-section__trigger').trigger('click')
    expect(wrapper.find('.advanced-panel').exists()).toBe(false)

    await submit(wrapper)
    expect(wrapper.find('.advanced-panel').exists()).toBe(true)
    expect(wrapper.get('#relay-trust-material-error').text()).toContain('Pin')
    expect(document.activeElement).toBe(wrapper.get('#relay-pin-set').element)
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
  })

  it('surfaces API submit errors inline and shows loading spinner while submitting', async () => {
    let rejectCreate
    mocks.createMutateAsync.mockImplementation(() => new Promise((_, reject) => { rejectCreate = reject }))
    const wrapper = mountForm()
    await fillRequiredFields(wrapper)

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const submitBtn = wrapper.get('.relay-listener-form__submit')
    expect(submitBtn.attributes('disabled')).toBeDefined()
    expect(submitBtn.find('.spinner').exists()).toBe(true)

    rejectCreate({ response: { data: { message: '监听端口已被占用' } } })
    await flushPromises()

    expect(wrapper.get('.relay-listener-form__submit-error').text()).toContain('监听端口已被占用')
    expect(wrapper.get('.relay-listener-form__submit').find('.spinner').exists()).toBe(false)
    expect(wrapper.emitted('success')).toBeUndefined()
  })
})

describe('RelayListenerForm default fields', () => {
  const isFolded = (wrapper, selector) => {
    const panel = wrapper.get(selector).element.closest('.workbench-section__body')
    return Boolean(panel?.hasAttribute('hidden'))
  }

  it('asks only for name, port and public entry and keeps the rest in advanced settings', async () => {
    const wrapper = mountForm()
    for (const selector of ['#relay-name', '#relay-port', '#relay-endpoint']) expect(isFolded(wrapper, selector)).toBe(false)
    for (const selector of ['#relay-tags', '#relay-bind-hosts', '#relay-transport-mode', '[data-test="relay-enabled"]']) {
      expect(isFolded(wrapper, selector)).toBe(true)
    }
    expect(wrapper.find('[data-testid="info-tip-trigger"]').exists()).toBe(false)
    // Defaults are not worth a summary.
    expect(wrapper.find('.workbench-section__summary').exists()).toBe(false)
  })

  it('shows the switch of a disabled listener up front and names non-default settings', async () => {
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    const wrapper = mountForm({ initialData: baseInitialData({ enabled: false, transport_mode: 'quic', tags: ['hk'] }) })
    expect(wrapper.findAll('[data-test="relay-enabled"]')).toHaveLength(1)
    expect(isFolded(wrapper, '[data-test="relay-enabled"]')).toBe(false)
    expect(wrapper.get('.workbench-section__summary').text()).toBe('QUIC · #hk')
    await wrapper.get('[data-test="relay-enabled"] [role="switch"]').trigger('click')
    expect(isFolded(wrapper, '[data-test="relay-enabled"]')).toBe(false)
    await submit(wrapper)
    expect(mocks.updateMutateAsync.mock.calls[0][0]).toMatchObject({ enabled: true })
  })

  it('explains a field while it has focus or an error and always to screen readers', async () => {
    const wrapper = mountForm()
    const port = wrapper.get('#relay-port')
    const hint = wrapper.get('#relay-port-hint').element.closest('p')
    expect(port.attributes('aria-describedby')).toBe('relay-port-hint')
    expect(hint.style.display).toBe('none')
    port.element.focus()
    await flushPromises()
    expect(hint.style.display).toBe('')
    port.element.blur()
    await submit(wrapper)
    expect(port.attributes('aria-describedby')).toBe('relay-port-hint relay-port-error')
    expect(hint.style.display).toBe('')
  })
})

describe('RelayListenerForm en-US zero-leak', () => {
  useEnglishLocale()

  it('renders Basic and WorkbenchSection Advanced disclosures without Chinese leaks', async () => {
    const wrapper = mountForm()
    await flushPromises()
    expect(wrapper.find('[data-test="relay-form-advanced"]').exists()).toBe(true)
    await wrapper.get('[data-test="relay-form-advanced"] .workbench-section__trigger').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
