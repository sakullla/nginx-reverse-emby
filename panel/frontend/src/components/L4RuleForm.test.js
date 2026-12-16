import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import { routerKey } from 'vue-router'
import L4RuleForm from './L4RuleForm.vue'
import { setLocale } from '../i18n'
import { getSelectOptions, getSelectValue, selectOption } from '../test/selectHelpers'

const mountedWrappers = []

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  document.body.innerHTML = ''
  egressProfilesRef.value = [...DEFAULT_EGRESS_PROFILES]
  setLocale('zh-CN', { persist: false })
})

const mocks = vi.hoisted(() => ({
  createMutateAsync: vi.fn(),
  updateMutateAsync: vi.fn(),
  fetchPluginCapabilitiesStatus: vi.fn(),
  fetchPluginPackageDetail: vi.fn(),
  installPlugin: vi.fn(),
  enablePlugin: vi.fn()
}))

vi.mock('../api/plugins', () => ({
  fetchPluginCapabilitiesStatus: mocks.fetchPluginCapabilitiesStatus,
  fetchPluginPackageDetail: mocks.fetchPluginPackageDetail,
  installPlugin: mocks.installPlugin,
  enablePlugin: mocks.enablePlugin
}))

vi.mock('../hooks/useL4Rules', () => ({
  useCreateL4Rule: () => ({
    isPending: { value: false },
    mutateAsync: mocks.createMutateAsync
  }),
  useUpdateL4Rule: () => ({
    isPending: { value: false },
    mutateAsync: mocks.updateMutateAsync
  })
}))

vi.mock('../hooks/useRelayListeners', () => ({
  useAllRelayListeners: () => ({
    data: {
      value: [
        { id: 7, name: 'relay-a', agent_id: 'local', transport_mode: 'tls_tcp' },
        { id: 8, name: 'relay-b', agent_id: 'local', transport_mode: 'tls_tcp' },
        { id: 9, name: 'relay-c', agent_id: 'local', transport_mode: 'tls_tcp' }
      ]
    }
  })
}))

const DEFAULT_EGRESS_PROFILES = [
  { id: 31, name: 'tcp http proxy', type: 'http', enabled: true },
  { id: 32, name: 'udp socks proxy', type: 'socks', enabled: true },
  { id: 33, name: 'disabled socks', type: 'socks', enabled: false }
]

const egressProfilesRef = ref([...DEFAULT_EGRESS_PROFILES])

vi.mock('../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({
    data: egressProfilesRef
  })
}))

function mountForm(extraGlobal = {}) {
  const wrapper = mount(L4RuleForm, {
    attachTo: document.body,
    props: { agentId: 'local' },
    global: {
      stubs: {
        RouterLink: true
      },
      ...extraGlobal
    }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

function mountFormWithRules(l4Rules = []) {
  const wrapper = mount(L4RuleForm, {
    attachTo: document.body,
    props: { agentId: 'local', l4Rules },
    global: {
      stubs: {
        RouterLink: true
      }
    }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

function mountEditForm(initialData, l4Rules = []) {
  const wrapper = mount(L4RuleForm, {
    attachTo: document.body,
    props: { agentId: 'local', initialData, l4Rules },
    global: {
      stubs: {
        RouterLink: true
      }
    }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

const EGRESS_SELECT = '[data-name="egress-profile"]'

function listenPortInput(wrapper) {
  return wrapper.get('.protocol-input-group__port')
}

function backendInput(wrapper) {
  return wrapper.get('[data-test="backend-address"]')
}

async function selectProtocol(wrapper, proto) {
  await wrapper.get(`[data-test="l4-protocol-${proto}"]`).trigger('click')
  await flushPromises()
}

async function selectMode(wrapper, mode) {
  await wrapper.get(`[data-test="l4-mode-card-${mode}"]`).trigger('click')
  await flushPromises()
}

async function openSection(wrapper, sectionTestId) {
  const section = wrapper.get(`[data-test="${sectionTestId}"]`)
  const trigger = section.get('.workbench-section__trigger')
  if (trigger.attributes('aria-expanded') !== 'true') {
    await trigger.trigger('click')
    await flushPromises()
  }
  return section
}

async function closeSection(wrapper, sectionTestId) {
  const section = wrapper.get(`[data-test="${sectionTestId}"]`)
  const trigger = section.get('.workbench-section__trigger')
  if (trigger.attributes('aria-expanded') === 'true') {
    await trigger.trigger('click')
    await flushPromises()
  }
  return section
}

describe('L4RuleForm egress profile and relay path', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    mocks.fetchPluginCapabilitiesStatus.mockReset().mockResolvedValue({ capabilities: [] })
  })

  it('keeps egress profile in the routing workbench section and removes old egress mode controls', async () => {
    const wrapper = mountForm()

    await openSection(wrapper, 'section-routing')

    expect(wrapper.findAll('select')).toHaveLength(0)
    expect(wrapper.get(EGRESS_SELECT).exists()).toBe(true)
    expect(wrapper.text()).toContain('出口 Profile')
    expect(wrapper.text()).not.toContain('出口模式')
    expect(wrapper.find('input[placeholder="socks://user:pass@127.0.0.1:1080"]').exists()).toBe(false)
  })

  it('submits relay layers and egress profile id together', async () => {
    const wrapper = mountForm()

    await listenPortInput(wrapper).setValue('25565')
    await backendInput(wrapper).setValue('upstream.local:25565')
    await openSection(wrapper, 'section-routing')
    await selectOption(wrapper, EGRESS_SELECT, '32')
    await wrapper.findComponent({ name: 'RelayChainInput' }).vm.$emit('update:modelValue', [[7], [8, 9]])
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    const payload = mocks.createMutateAsync.mock.calls[0][0]
    expect(payload).toMatchObject({
      protocol: 'tcp',
      egress_profile_id: 32,
      relay_layers: [[7], [8, 9]]
    })
    expect(payload).not.toHaveProperty('proxy_egress_mode')
    expect(payload).not.toHaveProperty('proxy_egress_url')
  })

  it('preserves relay layers and egress profile id when editing proxy entry rules', async () => {
    const wrapper = mountEditForm({
      id: 9,
      protocol: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: 1080,
      listen_mode: 'proxy',
      egress_profile_id: 32,
      relay_layers: [[7], [8, 9]],
      backends: []
    })

    await flushPromises()
    expect(wrapper.get('[data-test="l4-mode-card-proxy"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.find('[data-test="l4-backends-section"]').exists()).toBe(false)

    await openSection(wrapper, 'section-routing')
    expect(wrapper.text()).not.toContain('出口模式')
    expect(getSelectValue(wrapper, EGRESS_SELECT)).toBe('32')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    const payload = mocks.updateMutateAsync.mock.calls[0][0]
    expect(payload).toMatchObject({
      id: 9,
      listen_mode: 'proxy',
      egress_profile_id: 32,
      relay_layers: [[7], [8, 9]]
    })
    expect(payload).not.toHaveProperty('proxy_egress_mode')
    expect(payload).not.toHaveProperty('proxy_egress_url')
  })

  it('sends explicit clear value when direct egress is selected while editing', async () => {
    const wrapper = mountEditForm({
      id: 10,
      protocol: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: 9443,
      listen_mode: 'tcp',
      egress_profile_id: 32,
      backends: [{ host: '127.0.0.1', port: 443 }]
    })

    await flushPromises()
    await openSection(wrapper, 'section-routing')
    await selectOption(wrapper, EGRESS_SELECT, '0')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.updateMutateAsync.mock.calls[0][0]).toMatchObject({
      id: 10,
      egress_profile_id: 0
    })
  })

  it('surfaces mode-first visual selector cards and safely converges TCP/UDP with tls_sni', async () => {
    const wrapper = mountForm()

    expect(wrapper.get('[data-test="l4-mode-card-tcp"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-test="l4-mode-card-tls_sni"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="l4-mode-card-proxy"]').exists()).toBe(true)

    // Switch to TLS SNI -> inline SNI panel appears, port range hidden
    await selectMode(wrapper, 'tls_sni')
    expect(wrapper.find('[data-test="l4-sni-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="l4-port-range-panel"]').exists()).toBe(false)

    // Switch protocol to UDP -> TLS SNI safely converges back to port forward (tcp mode) and hides PROXY Protocol section
    await selectProtocol(wrapper, 'udp')
    expect(wrapper.get('[data-test="l4-mode-card-tcp"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.find('[data-test="l4-sni-panel"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="section-proxy-protocol"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="l4-mode-card-tls_sni"]').text()).toContain('仅 TCP')

    // Clicking TLS SNI card while on UDP automatically switches protocol back to TCP
    await selectMode(wrapper, 'tls_sni')
    expect(wrapper.get('[data-test="l4-protocol-tcp"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-test="l4-mode-card-tls_sni"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.find('[data-test="section-proxy-protocol"]').exists()).toBe(true)
  })

  it('defaults listen port to empty string on create so placeholder 25565 is visible', () => {
    const wrapper = mountForm()
    const portInput = listenPortInput(wrapper)
    expect(portInput.element.value).toBe('')
    expect(portInput.attributes('placeholder')).toBe('25565')
  })

  it('rejects port 0 for ordinary forward rules', async () => {
    const wrapper = mountForm()

    await listenPortInput(wrapper).setValue('0')
    await backendInput(wrapper).setValue('upstream.local:9000')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain('监听端口必须在 1-65535 之间')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
  })

  it('rejects UDP proxy entry without same-port TCP SOCKS5 rule and displays UDP hint inline', async () => {
    const wrapper = mountFormWithRules([
      {
        id: 2,
        protocol: 'tcp',
        listen_mode: 'proxy',
        listen_host: '0.0.0.0',
        listen_port: 2080
      }
    ])

    await selectMode(wrapper, 'proxy')
    await selectProtocol(wrapper, 'udp')
    await listenPortInput(wrapper).setValue('1080')

    expect(wrapper.find('[data-test="l4-backends-section"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="l4-udp-proxy-hint"]').exists()).toBe(true)

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain('需要先维护同端口 TCP SOCKS5 入口规则')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
  })

  it('allows UDP proxy entry when a same-port TCP SOCKS5 rule exists', async () => {
    const wrapper = mountFormWithRules([
      {
        id: 3,
        protocol: 'tcp',
        listen_mode: 'proxy',
        listen_host: '0.0.0.0',
        listen_port: 1080
      }
    ])

    await selectMode(wrapper, 'proxy')
    await selectProtocol(wrapper, 'udp')
    await listenPortInput(wrapper).setValue('1080')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).not.toContain('需要先维护同端口 TCP SOCKS5 入口规则')
    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0]).toMatchObject({
      protocol: 'udp',
      listen_mode: 'proxy',
      listen_host: '0.0.0.0',
      listen_port: 1080,
      backends: []
    })
  })

  it('does not duplicate UDP direct mode auto tags', async () => {
    const wrapper = mountForm()

    await selectProtocol(wrapper, 'udp')
    await listenPortInput(wrapper).setValue('5353')
    await backendInput(wrapper).setValue('upstream.local:5353')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    const tags = mocks.createMutateAsync.mock.calls[0][0].tags
    expect(tags.filter((tag) => tag === 'UDP转发')).toHaveLength(1)
  })

  it('filters HTTP egress profiles from UDP rules', async () => {
    const wrapper = mountForm()

    await selectProtocol(wrapper, 'udp')
    await openSection(wrapper, 'section-routing')

    const options = (await getSelectOptions(wrapper, EGRESS_SELECT)).map((option) => option.label)

    expect(options).toContain('Direct')
    expect(options.join('\n')).toContain('udp socks proxy')
    expect(options.join('\n')).not.toContain('tcp http proxy')
    expect(options.join('\n')).not.toContain('disabled socks')
  })

  it('links the listen port error to the port input for screen readers', async () => {
    const wrapper = mountForm()

    await backendInput(wrapper).setValue('upstream.local:9000')
    await listenPortInput(wrapper).setValue('0')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const port = listenPortInput(wrapper)
    expect(port.attributes('aria-invalid')).toBe('true')
    expect(port.attributes('aria-describedby')).toBe('l4-listen-port-error')
    expect(wrapper.get('#l4-listen-port-error').text()).toContain('监听端口必须在 1-65535 之间')
  })

  it('clears the per-field port error once the port is corrected', async () => {
    const wrapper = mountForm()

    await backendInput(wrapper).setValue('upstream.local:9000')
    await listenPortInput(wrapper).setValue('0')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await listenPortInput(wrapper).setValue('25565')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('#l4-listen-port-error').exists()).toBe(false)
    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
  })

  it('marks invalid backends per row with an associated field error', async () => {
    const wrapper = mountForm()

    await listenPortInput(wrapper).setValue('25565')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const backend = backendInput(wrapper)
    expect(backend.attributes('aria-invalid')).toBe('true')
    expect(backend.attributes('aria-describedby')).toBe('l4-backend-0-error')
    expect(wrapper.get('#l4-backend-0-error').text()).toContain('IP:端口')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
  })
})

describe('L4RuleForm usability, live flow preview, and auto-expand validation', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    mocks.fetchPluginCapabilitiesStatus.mockReset().mockResolvedValue({ capabilities: [] })
  })

  it('places the add-backend action below the backend list and appends a row', async () => {
    const wrapper = mountForm()
    const list = wrapper.get('.backends-list')
    const add = wrapper.get('[data-test="add-backend"]')
    expect(wrapper.get('.backends-header').text()).not.toContain('添加后端')
    expect(list.element.compareDocumentPosition(add.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

    await add.trigger('click')
    expect(wrapper.findAll('[data-test="backend-address"]')).toHaveLength(2)
  })

  it('focuses the first invalid field after a failed submit', async () => {
    const wrapper = mountForm()
    await listenPortInput(wrapper).setValue('25565')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(document.activeElement).toBe(backendInput(wrapper).element)
  })

  it('focuses the active proxy mode card when the same-port TCP rule is missing', async () => {
    const wrapper = mountFormWithRules([])
    await selectMode(wrapper, 'proxy')
    await selectProtocol(wrapper, 'udp')
    await listenPortInput(wrapper).setValue('1080')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const proxyCard = wrapper.get('[data-test="l4-mode-card-proxy"]')
    expect(proxyCard.attributes('aria-invalid')).toBe('true')
    expect(proxyCard.attributes('aria-describedby')).toBe('l4-listen-mode-error')
    expect(document.activeElement).toBe(proxyCard.element)
  })

  it('auto-expands a collapsed WorkbenchSection with validation errors and focuses the invalid input', async () => {
    const wrapper = mountForm()
    await listenPortInput(wrapper).setValue('25565')
    await backendInput(wrapper).setValue('10.0.0.5:25565')

    // Open PROXY Protocol section, enable decode, enter an invalid CIDR, then collapse it
    await openSection(wrapper, 'section-proxy-protocol')
    await wrapper.get('[data-test="proxy-protocol-decode"]').setValue(true)
    await wrapper.get('[data-test="proxy-protocol-trusted-peers"]').setValue('not-an-ip-cidr')
    await closeSection(wrapper, 'section-proxy-protocol')

    expect(
      wrapper.get('[data-test="section-proxy-protocol"] .workbench-section__trigger').attributes('aria-expanded')
    ).toBe('false')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    const section = wrapper.get('[data-test="section-proxy-protocol"]')
    expect(section.get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(section.find('[data-test="workbench-section-error"]').exists()).toBe(true)
    const peersInput = wrapper.get('[data-test="proxy-protocol-trusted-peers"]')
    expect(peersInput.attributes('aria-invalid')).toBe('true')
    expect(document.activeElement).toBe(peersInput.element)
  })

  it('supports keyboard navigation across mode cards and guards dirty 管理监听器 link', async () => {
    const routerPush = vi.fn()
    const wrapper = mountForm({
      provide: {
        [routerKey]: {
          push: routerPush,
          resolve: (to) => ({ href: to })
        }
      }
    })
    await flushPromises()

    // Clean link click navigates immediately before any edits.
    await openSection(wrapper, 'section-routing')
    await wrapper.get('[data-test="manage-relay-listeners"]').trigger('click')
    await flushPromises()
    expect(routerPush).toHaveBeenCalledWith('/relay-listeners')
    routerPush.mockClear()

    // Keyboard navigation across mode cards.
    const tcpCard = wrapper.get('[data-test="l4-mode-card-tcp"]')
    const sniCard = wrapper.get('[data-test="l4-mode-card-tls_sni"]')
    const proxyCard = wrapper.get('[data-test="l4-mode-card-proxy"]')

    await tcpCard.trigger('keydown', { key: 'ArrowRight' })
    await flushPromises()
    expect(sniCard.attributes('aria-checked')).toBe('true')
    expect(document.activeElement).toBe(sniCard.element)

    await sniCard.trigger('keydown', { key: 'End' })
    await flushPromises()
    expect(proxyCard.attributes('aria-checked')).toBe('true')
    expect(document.activeElement).toBe(proxyCard.element)

    await proxyCard.trigger('keydown', { key: 'Home' })
    await flushPromises()
    expect(tcpCard.attributes('aria-checked')).toBe('true')
    expect(document.activeElement).toBe(tcpCard.element)

    // Dirty link click prompts ConfirmDialog.
    await listenPortInput(wrapper).setValue('25565')
    await wrapper.get('[data-test="manage-relay-listeners"]').trigger('click')
    await flushPromises()

    expect(routerPush).not.toHaveBeenCalled()
    expect(document.body.querySelector('[data-test="l4-rule-form-leave-confirm"]')).not.toBeNull()

    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(routerPush).toHaveBeenCalledWith('/relay-listeners')
  })

  it('updates live L4FlowPreview in real time and jumps to collapsed modules on pipeline chip click', async () => {
    const wrapper = mountEditForm({
      id: 88,
      protocol: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: 9000,
      listen_port_end: 9010,
      backend_port_mode: 'offset',
      listen_mode: 'tcp',
      backends: [
        { host: '10.0.0.1', port: 9000 },
        { host: '10.0.0.2', port: 9000 }
      ],
      tuning: { proxy_protocol: { decode: true, send: true, trusted_peers: ['10.0.0.0/8'] } },
      relay_layers: [[7], [8]],
      egress_profile_id: 32,
      enabled: true
    })
    await flushPromises()

    const preview = wrapper.get('[data-test="l4-flow-preview"]')
    expect(preview.get('[data-test="l4-flow-listen"]').text()).toContain('0.0.0.0:9000-9010')
    expect(preview.get('[data-test="l4-flow-target"]').text()).toContain('10.0.0.1:9000')
    expect(preview.get('[data-test="l4-flow-target"]').text()).toContain('2 个后端')
    expect(preview.get('[data-test="l4-flow-chip-proxy-protocol"]').exists()).toBe(true)
    expect(preview.get('[data-test="l4-flow-chip-relay"]').text()).toContain('Relay 2 跳')

    // All advanced sections start collapsed, with configured badges visible
    expect(
      wrapper.get('[data-test="section-proxy-protocol"] .workbench-section__trigger').attributes('aria-expanded')
    ).toBe('false')
    expect(
      wrapper.get('[data-test="section-proxy-protocol"] [data-test="workbench-section-configured"]').exists()
    ).toBe(true)

    // Clicking the PROXY Protocol flow chip expands the section
    await preview.get('[data-test="l4-flow-chip-proxy-protocol"]').trigger('click')
    await flushPromises()
    expect(
      wrapper.get('[data-test="section-proxy-protocol"] .workbench-section__trigger').attributes('aria-expanded')
    ).toBe('true')
  })

  it('shows the API rejection in the footer and keeps the form open', async () => {
    mocks.createMutateAsync.mockRejectedValue({ response: { data: { message: '端口 25565 已被占用' } } })
    const wrapper = mountForm()
    await backendInput(wrapper).setValue('upstream.local:9000')
    await listenPortInput(wrapper).setValue('25565')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('.rule-form__footer .rule-form__submit-error').text()).toContain('端口 25565 已被占用')
    expect(wrapper.emitted('success')).toBeUndefined()
    expect(wrapper.get('.rule-form__submit').attributes('disabled')).toBeUndefined()
  })

  it('disables the submit button and shows a spinner while saving', async () => {
    let resolveCreate
    mocks.createMutateAsync.mockImplementation(() => new Promise((resolve) => { resolveCreate = resolve }))
    const wrapper = mountForm()
    await backendInput(wrapper).setValue('upstream.local:9000')
    await listenPortInput(wrapper).setValue('25565')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const submit = wrapper.get('.rule-form__submit')
    expect(submit.attributes('disabled')).toBeDefined()
    expect(submit.find('.spinner').exists()).toBe(true)

    await wrapper.get('form').trigger('submit')
    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)

    resolveCreate({})
    await flushPromises()
    expect(wrapper.get('.rule-form__submit').find('.spinner').exists()).toBe(false)
    expect(wrapper.emitted('success')).toHaveLength(1)
  })
})

describe('L4RuleForm R1 port ranges, TLS SNI, and tuning cleanup', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    mocks.fetchPluginCapabilitiesStatus.mockReset().mockResolvedValue({ capabilities: [] })
  })

  it('submits bounded port ranges with offset/fixed backend port mapping and validates bounds', async () => {
    const wrapper = mountForm()

    await listenPortInput(wrapper).setValue('10000')
    // Port range starts collapsed behind toggle on create
    expect(wrapper.find('[data-test="listen-port-end"]').exists()).toBe(false)
    await wrapper.get('[data-test="port-range-toggle"]').setValue(true)
    await flushPromises()

    await wrapper.get('[data-test="listen-port-end"]').setValue('11500')
    await backendInput(wrapper).setValue('10.0.0.1:20000')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain('端口段最多支持 1000 个连续端口')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()

    await wrapper.get('[data-test="listen-port-end"]').setValue('10010')
    await selectOption(wrapper, '[data-name="backend-port-mode"]', 'fixed')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    const payload = mocks.createMutateAsync.mock.calls[0][0]
    expect(payload).toMatchObject({
      protocol: 'tcp',
      listen_port: 10000,
      listen_port_end: 10010,
      backend_port_mode: 'fixed',
      backends: [{ host: '10.0.0.1', port: 20000 }],
    })
    expect(payload.backends[0]).not.toHaveProperty('resolve')
    expect(payload.backends[0]).not.toHaveProperty('backup')
    expect(payload.backends[0]).not.toHaveProperty('max_conns')
    expect(payload.tags).toContain(':10000-10010')
  })

  it('supports TCP tls_sni mode with sni_hosts and sni_default validation and submission', async () => {
    const wrapper = mountForm()

    await selectMode(wrapper, 'tls_sni')
    await listenPortInput(wrapper).setValue('443')
    await backendInput(wrapper).setValue('10.0.0.2:8443')

    // Submitting without sni_hosts or sni_default fails validation
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('#l4-sni-hosts-error').text()).toContain('SNI')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()

    await wrapper.get('[data-test="sni-hosts"]').setValue('App.Example.com\n*.media.example.com')
    await wrapper.get('[data-test="sni-default"]').setValue(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    const payload = mocks.createMutateAsync.mock.calls[0][0]
    expect(payload).toMatchObject({
      protocol: 'tcp',
      listen_port: 443,
      listen_port_end: 0,
      listen_mode: 'tls_sni',
      sni_hosts: ['app.example.com', '*.media.example.com'],
      sni_default: true,
    })
    expect(payload.tags).toContain('TLS SNI')
  })

  it('exposes proxy_protocol.trusted_peers and omits legacy nginx tuning blocks on submit', async () => {
    const wrapper = mountEditForm({
      id: 42,
      protocol: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: 9000,
      listen_mode: 'tcp',
      backends: [{ host: '10.0.0.5', port: 9001 }],
      tuning: {
        listen: { reuseport: true },
        proxy: { idle_timeout: '10m' },
        upstream: { max_fails: 3 },
        limit_conn: { count: 10 },
        proxy_protocol: {
          decode: true,
          send: false,
          trusted_peers: ['10.0.0.0/8'],
        },
      },
    })

    await flushPromises()
    await openSection(wrapper, 'section-proxy-protocol')
    const peersInput = wrapper.get('[data-test="proxy-protocol-trusted-peers"]')
    expect(peersInput.element.value).toBe('10.0.0.0/8')

    await peersInput.setValue('10.0.0.0/8, 127.0.0.1/32')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    const payload = mocks.updateMutateAsync.mock.calls[0][0]
    expect(payload.tuning).toEqual({
      proxy_protocol: {
        decode: true,
        send: false,
        trusted_peers: ['10.0.0.0/8', '127.0.0.1/32'],
      },
    })
    expect(payload.tuning).not.toHaveProperty('listen')
    expect(payload.tuning).not.toHaveProperty('proxy')
    expect(payload.tuning).not.toHaveProperty('upstream')
    expect(payload.tuning).not.toHaveProperty('limit_conn')
  })

  it('supports tri-state per-rule access_log_enabled on L4 rules', async () => {
    const createWrapper = mountForm()
    await listenPortInput(createWrapper).setValue('15000')
    await backendInput(createWrapper).setValue('10.0.0.9:15001')
    await openSection(createWrapper, 'section-routing')
    await selectOption(createWrapper, '[data-name="l4-access-log-mode"]', 'disabled')
    await createWrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0].access_log_enabled).toBe(false)

    const editWrapper = mountEditForm({
      id: 77,
      protocol: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: 15000,
      backends: [{ host: '10.0.0.9', port: 15001 }],
      access_log_enabled: false,
      enabled: true,
    })
    await flushPromises()
    await openSection(editWrapper, 'section-routing')
    await selectOption(editWrapper, '[data-name="l4-access-log-mode"]', 'inherit')
    await editWrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.updateMutateAsync.mock.calls[0][0].access_log_enabled).toBeNull()
  })

  it('surfaces IP-policy and rate-limit shortcuts, binds policy_ref, and never blocks saves when unavailable', async () => {
    mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({
      marketplace_available: true,
      capabilities: [
        {
          plugin_id: 'ip-policy',
          display_name: 'IP 策略',
          state: 'enabled',
          installed: true,
          enabled: true,
          ui_href: '/panel-api/plugins/ip-policy/',
          detail_route: '/plugins/ip-policy',
          marketplace_route: '/plugins/marketplace/ip-policy',
          policies: [{ policy_id: 'ip-allow-cn', label: 'ip-allow-cn' }]
        },
        {
          plugin_id: 'rate-limit',
          display_name: '速率限制',
          state: 'marketplace_unavailable',
          installed: false,
          enabled: false,
          marketplace_available: false,
          marketplace_installable: false,
          detail_route: '/plugins/rate-limit',
          marketplace_route: '/plugins/marketplace/rate-limit'
        }
      ]
    })

    const wrapper = mountForm()
    await flushPromises()
    await listenPortInput(wrapper).setValue('25565')
    await backendInput(wrapper).setValue('10.0.0.8:25565')
    await openSection(wrapper, 'section-security')

    expect(mocks.fetchPluginCapabilitiesStatus).toHaveBeenCalledWith({
      ids: ['ip-policy', 'rate-limit'],
      agentId: 'local',
      extensionPoint: 'l4.accept'
    })
    expect(wrapper.get('[data-test="l4-plugin-capabilities"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="plugin-capability-state-rate-limit"]').text()).toContain('市场暂不可用')

    await wrapper.get('[data-test="plugin-capability-bind-ip-policy"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0].policy_ref).toEqual({ id: 'ip-allow-cn' })

    // API failure never blocks saving
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    mocks.fetchPluginCapabilitiesStatus.mockRejectedValueOnce(new Error('offline'))
    const offlineWrapper = mountForm()
    await flushPromises()
    await listenPortInput(offlineWrapper).setValue('25566')
    await backendInput(offlineWrapper).setValue('10.0.0.8:25566')
    await offlineWrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0]).not.toHaveProperty('policy_ref')
  })

  it('preserves bound policy_ref and overlay when copying an L4 rule without an id', async () => {
    mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({
      marketplace_available: true,
      capabilities: [
        {
          plugin_id: 'ip-policy',
          display_name: 'IP 策略',
          state: 'enabled',
          installed: true,
          enabled: true,
          detail_route: '/plugins/ip-policy',
          marketplace_route: '/plugins/marketplace/ip-policy',
          policies: [
            { policy_id: 'ip-allow-cn', label: 'ip-allow-cn' },
            { policy_id: 'ip-strict', label: 'ip-strict' }
          ]
        }
      ]
    })

    const copyWrapper = mountEditForm({
      protocol: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: 25570,
      backends: [{ host: '10.0.0.8', port: 25570 }],
      policy_ref: { id: 'ip-allow-cn', overlay: { mode: 'observe' } },
      enabled: true
    })
    await flushPromises()
    await copyWrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0].policy_ref).toEqual({
      id: 'ip-allow-cn',
      overlay: { mode: 'observe' }
    })

    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    await openSection(copyWrapper, 'section-security')
    await selectOption(copyWrapper, '[data-name="inline-policy-ref"]', 'ip-strict')
    await copyWrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0].policy_ref).toEqual({ id: 'ip-strict' })
  })

  it('renders cleanly in en-US with zero leaked Chinese text across all modes, expanded sections, and validation errors', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountForm({
      stubs: {
        RouterLink: true,
        RelayChainInput: true
      }
    })
    await flushPromises()
    await nextTick()

    await openSection(wrapper, 'section-proxy-protocol')
    await openSection(wrapper, 'section-security')
    await openSection(wrapper, 'section-routing')
    await wrapper.get('[data-test="port-range-toggle"]').setValue(true)
    await wrapper.get('[data-test="proxy-protocol-decode"]').setValue(true)
    await wrapper.get('[data-test="proxy-protocol-trusted-peers"]').setValue('bad-cidr')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await nextTick()

    expect(wrapper.text()).toContain('Operating Mode')
    expect(wrapper.text()).toContain('Port Forward')
    expect(wrapper.text()).toContain('TLS SNI Routing')
    expect(wrapper.text()).toContain('Proxy Entry')
    expect(wrapper.text()).toContain('Decode PROXY Protocol')
    expect(wrapper.text()).toContain('Relay Chain')
    expect(wrapper.text()).toContain('Listen port must be between 1 and 65535')
    expect(wrapper.text().match(/[\u4e00-\u9fff]+/g) || []).toEqual([])

    await selectMode(wrapper, 'tls_sni')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await nextTick()
    expect(wrapper.text()).toContain('TLS SNI mode requires at least one SNI hostname')
    expect(wrapper.text().match(/[\u4e00-\u9fff]+/g) || []).toEqual([])

    await selectMode(wrapper, 'proxy')
    await wrapper.get('[data-test="proxy-auth-toggle"]').setValue(true)
    await selectProtocol(wrapper, 'udp')
    await flushPromises()
    await nextTick()
    expect(wrapper.text()).toContain('UDP SOCKS5 entry requires a matching TCP SOCKS5 proxy rule')
    expect(wrapper.text().match(/[\u4e00-\u9fff]+/g) || []).toEqual([])
  })

  it('guards redacted proxy_entry_auth password changes with inline validation error and preserves unchanged auth on edit', async () => {
    const wrapper = mountEditForm({
      id: 55,
      protocol: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: 1080,
      listen_mode: 'proxy',
      proxy_entry_auth: { enabled: true, username: 'alice', password: '' },
      backends: []
    })
    await flushPromises()

    // Submitting unchanged redacted auth omits proxy_entry_auth so server retains stored secret
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.updateMutateAsync.mock.calls[0][0]).not.toHaveProperty('proxy_entry_auth')

    // Changing username without re-entering password triggers inline error on password input
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    await wrapper.get('[data-test="proxy-auth-username"]').setValue('bob')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).not.toHaveBeenCalled()
    const passInput = wrapper.get('[data-test="proxy-auth-password"]')
    expect(passInput.attributes('aria-invalid')).toBe('true')
    expect(wrapper.get('#l4-proxy-auth-password-error').exists()).toBe(true)
    expect(document.activeElement).toBe(passInput.element)

    // Re-entering password allows submission
    await passInput.setValue('new-secret')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.updateMutateAsync.mock.calls[0][0].proxy_entry_auth).toEqual({
      enabled: true,
      username: 'bob',
      password: 'new-secret'
    })
  })

  it('resets incompatible HTTP egress profile to 0 when editing a TCP rule and switching to UDP', async () => {
    const wrapper = mountEditForm({
      id: 61,
      protocol: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: 8443,
      listen_mode: 'tcp',
      egress_profile_id: 31,
      backends: [{ host: '10.0.0.1', port: 443 }]
    })
    await flushPromises()

    await selectProtocol(wrapper, 'udp')
    await openSection(wrapper, 'section-routing')
    expect(getSelectValue(wrapper, EGRESS_SELECT)).toBe('0')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.updateMutateAsync.mock.calls[0][0]).toMatchObject({
      id: 61,
      protocol: 'udp',
      egress_profile_id: 0
    })
  })

  it('converges incompatible HTTP egress profile when egressProfiles load asynchronously while protocol is udp', async () => {
    egressProfilesRef.value = []
    const wrapper = mountEditForm({
      id: 62,
      protocol: 'udp',
      listen_host: '0.0.0.0',
      listen_port: 5353,
      listen_mode: 'tcp',
      egress_profile_id: 31,
      backends: [{ host: '10.0.0.1', port: 5353 }]
    })
    await flushPromises()

    egressProfilesRef.value = [...DEFAULT_EGRESS_PROFILES]
    await flushPromises()

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.updateMutateAsync.mock.calls[0][0]).toMatchObject({
      id: 62,
      protocol: 'udp',
      egress_profile_id: 0
    })
  })

  it('preserves tuning when initialData switches from UDP to TCP without remounting and sets novalidate on form', async () => {
    const wrapper = mountEditForm({
      id: 70,
      protocol: 'udp',
      listen_host: '0.0.0.0',
      listen_port: 5353,
      listen_mode: 'tcp',
      backends: [{ host: '10.0.0.2', port: 5353 }]
    })
    await flushPromises()

    expect(wrapper.get('form').attributes('novalidate')).toBeDefined()

    await wrapper.setProps({
      initialData: {
        id: 71,
        protocol: 'tcp',
        listen_host: '0.0.0.0',
        listen_port: 9000,
        listen_mode: 'tcp',
        backends: [{ host: '10.0.0.2', port: 9001 }],
        tuning: {
          proxy_protocol: {
            decode: true,
            send: true,
            trusted_peers: ['10.0.0.0/8']
          }
        }
      }
    })
    await flushPromises()

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.updateMutateAsync.mock.calls[0][0]).toMatchObject({
      id: 71,
      protocol: 'tcp',
      tuning: {
        proxy_protocol: {
          decode: true,
          send: true,
          trusted_peers: ['10.0.0.0/8']
        }
      }
    })
  })
})
