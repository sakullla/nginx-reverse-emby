import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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

vi.mock('../hooks/useCertificates', () => ({
  useCertificates: () => ({
    data: { value: [] }
  })
}))

function mountForm(props = {}) {
  const wrapper = mount(RelayListenerForm, {
    attachTo: document.body,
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
  return selectOption(group, '.base-select__trigger', value)
}

async function fillRequiredFields(wrapper) {
  await wrapper.get('input[placeholder="例如 hk-edge-1"]').setValue('relay-main')
  await wrapper.get('input[type="number"]').setValue(7443)
  await wrapper.get('input[placeholder="relay.example.com:7443"]').setValue('relay.example.com:7443')
}

async function submit(wrapper) {
  await wrapper.get('form').trigger('submit')
  await flushPromises()
}

function baseInitialData(overrides = {}) {
  return {
    id: 7,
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
    expect(wrapper.find('.settings-card').exists()).toBe(true)
  })

  it('associates field errors with their inputs for screen readers', async () => {
    const wrapper = mountForm()

    await wrapper.get('input[type="number"]').setValue(7443)
    await wrapper.get('input[placeholder="relay.example.com:7443"]').setValue('relay.example.com:7443')
    await submit(wrapper)

    const nameInput = wrapper.get('input[placeholder="例如 hk-edge-1"]')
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
    const toggle = wrapper.get('input[name="relay_acceleration"]')

    expect(toggle.element.checked).toBe(true)
    await chooseByLabel(wrapper, 'Relay Transport', 'quic')
    await toggle.setValue(false)
    await submit(wrapper)

    expect(mocks.updateMutateAsync.mock.calls[0][0]).toMatchObject({
      relay_acceleration: false,
      transport_mode: 'quic',
      allow_transport_fallback: true
    })
  })

  it('offers only TLS/TCP and QUIC transports via BaseSelect', async () => {
    const wrapper = mountForm()
    expect(wrapper.findAll('select')).toHaveLength(0)

    const options = await getSelectOptions(selectGroupByLabel(wrapper, 'Relay Transport'), '.base-select__trigger')
    expect(options.map((option) => option.value)).toEqual([
      'tls_tcp',
      'quic'
    ])
  })

  it('maps bind hosts and the public endpoint into QUIC submissions', async () => {
    const wrapper = mountForm()

    await fillRequiredFields(wrapper)
    await chooseByLabel(wrapper, 'Relay Transport', 'quic')
    await wrapper.get('textarea.textarea--hosts').setValue('0.0.0.0\n127.0.0.1')
    await wrapper.get('input[placeholder="relay.example.com:7443"]').setValue('relay.example.com:7443')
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

    await wrapper.get('input[placeholder="例如 hk-edge-1"]').setValue('relay-renamed')
    await submit(wrapper)

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    const payload = mocks.updateMutateAsync.mock.calls[0][0]
    expect(payload).toMatchObject({ id: 7, name: 'relay-renamed', transport_mode: transportMode })
    for (const field of ['certificate_id', 'certificate_source', 'trust_mode_source', 'tls_mode', 'pin_set', 'trusted_ca_certificate_ids', 'allow_self_signed']) {
      expect(payload).not.toHaveProperty(field)
    }
    expect(wrapper.text()).toContain('内部 PKI（双向 TLS）')
    expect(wrapper.text()).toContain('证书中心 → 内部 PKI')
    expect(wrapper.text()).not.toContain('绑定监听证书')
    expect(wrapper.text()).not.toContain('信任策略')
    expect(wrapper.find('[data-test="relay-form-trust-section"]').exists()).toBe(false)
    expect(wrapper.emitted('success')).toHaveLength(1)
  })

  it('still validates the endpoint when editing a PKI listener', async () => {
    const wrapper = mountForm({ initialData: baseInitialData({ tls_mode: 'pki_mtls' }) })
    await wrapper.get('input[placeholder="relay.example.com:7443"]').setValue('')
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

    await wrapper.get('input[placeholder="例如 hk-edge-1"]').setValue('relay-main')
    await wrapper.get('textarea.textarea--hosts').setValue('   \n  ')
    await wrapper.get('input[type="number"]').setValue(0)
    await submit(wrapper)

    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('请至少填写一个绑定地址')
    expect(wrapper.text()).toContain('监听端口必须在 1-65535 之间')
  })

  it('requires a public endpoint when every bind host is unspecified', async () => {
    const wrapper = mountForm()

    await wrapper.get('input[placeholder="例如 hk-edge-1"]').setValue('relay-main')
    await wrapper.get('input[type="number"]').setValue(7443)
    await submit(wrapper)

    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('使用通配绑定地址时必须填写公网入口')
  })

  it('allows a concrete bind host to serve as the certificate endpoint', async () => {
    const wrapper = mountForm()

    await wrapper.get('input[placeholder="例如 hk-edge-1"]').setValue('relay-main')
    await wrapper.get('input[type="number"]').setValue(7443)
    await wrapper.get('textarea.textarea--hosts').setValue('127.0.0.1')
    await submit(wrapper)

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0]).toMatchObject({ bind_hosts: ['127.0.0.1'] })
    expect(mocks.createMutateAsync.mock.calls[0][0]).not.toHaveProperty('public_host')
  })

  it('rejects an unspecified public endpoint', async () => {
    const wrapper = mountForm()

    await wrapper.get('input[placeholder="例如 hk-edge-1"]').setValue('relay-main')
    await wrapper.get('input[type="number"]').setValue(7443)
    await wrapper.get('input[placeholder="relay.example.com:7443"]').setValue('0.0.0.0:7443')
    await submit(wrapper)

    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('公网入口必须是具体的 DNS 名称或 IP 地址')
  })

  it.each(['*', 'bad..name', '-bad.example.test', 'bad_.example.test'])(
    'rejects invalid certificate endpoint %s',
    async (endpoint) => {
      const wrapper = mountForm()

      await wrapper.get('input[placeholder="例如 hk-edge-1"]').setValue('relay-main')
      await wrapper.get('input[type="number"]').setValue(7443)
      await wrapper.get('input[placeholder="relay.example.com:7443"]').setValue(endpoint)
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
    expect(wrapper.text()).toContain('自定义信任')
  })

  it('auto-expands advanced settings and focuses pin set when custom trust material is missing', async () => {
    const wrapper = mountForm()
    await fillRequiredFields(wrapper)
    await chooseByLabel(wrapper, '信任策略', 'custom')
    await flushPromises()
    // Collapse advanced panel manually before submit.
    await wrapper.get('[data-test="relay-form-trust-section"] .workbench-section__trigger').trigger('click')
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

describe('RelayListenerForm en-US zero-leak', () => {
  useEnglishLocale()

  it('renders Basic and WorkbenchSection Advanced disclosures without Chinese leaks', async () => {
    const wrapper = mountForm()
    await flushPromises()
    expect(wrapper.find('[data-test="relay-form-transport-section"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="relay-form-trust-section"]').exists()).toBe(true)
    await wrapper.get('[data-test="relay-form-trust-section"] .workbench-section__trigger').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
