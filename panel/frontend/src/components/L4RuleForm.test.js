import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { routerKey } from 'vue-router'
import L4RuleForm from './L4RuleForm.vue'
import { getSelectOptions, getSelectValue, selectOption } from '../test/selectHelpers'

const mountedWrappers = []

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  document.body.innerHTML = ''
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


vi.mock('../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({
    data: {
      value: [
        { id: 31, name: 'tcp http proxy', type: 'http', enabled: true },
        { id: 32, name: 'udp socks proxy', type: 'socks', enabled: true },
        { id: 33, name: 'disabled socks', type: 'socks', enabled: false }
      ]
    }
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

const PROTOCOL_SELECT = '[data-name="protocol"]'
const MODE_SELECT = '[data-name="listen-mode"]'
const EGRESS_SELECT = '[data-name="egress-profile"]'

function listenPortInput(wrapper) {
  return wrapper.get('.protocol-input-group__port')
}

async function switchTab(wrapper, name) {
  const tab = wrapper.findAll('.form-tabs__btn').find((btn) => btn.text().includes(name))
  if (!tab) throw new Error(`Missing tab: ${name}`)
  await tab.trigger('click')
  await flushPromises()
}

async function openAdvancedMore(wrapper) {
  if (wrapper.find(EGRESS_SELECT).exists()) return
  const toggle = wrapper.find('.more-toggle')
  if (!toggle.exists()) throw new Error('Missing more toggle')
  await toggle.trigger('click')
  await flushPromises()
}

describe('L4RuleForm egress profile and relay path', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset()
    mocks.updateMutateAsync.mockReset()
    mocks.createMutateAsync.mockResolvedValue({})
    mocks.updateMutateAsync.mockResolvedValue({})
  })

  it('keeps egress profile in the 转发设置 tab and removes old egress mode controls', async () => {
    const wrapper = mountForm()

    await switchTab(wrapper, '转发设置')
    await openAdvancedMore(wrapper)

    expect(wrapper.findAll('select')).toHaveLength(0)
    expect(wrapper.get(EGRESS_SELECT).exists()).toBe(true)
    expect(wrapper.text()).toContain('出口 Profile')
    expect(wrapper.text()).not.toContain('出口模式')
    expect(wrapper.find('input[placeholder="socks://user:pass@127.0.0.1:1080"]').exists()).toBe(false)
  })

  it('submits relay layers and egress profile id together', async () => {
    const wrapper = mountForm()

    await listenPortInput(wrapper).setValue('25565')
    await wrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('upstream.local:25565')
    await switchTab(wrapper, '转发设置')
    await openAdvancedMore(wrapper)
    await selectOption(wrapper, EGRESS_SELECT, '32')
    await switchTab(wrapper, 'Relay 配置')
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
    await switchTab(wrapper, '转发设置')
    await openAdvancedMore(wrapper)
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
    await switchTab(wrapper, '转发设置')
    await openAdvancedMore(wrapper)
    await selectOption(wrapper, EGRESS_SELECT, '0')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.updateMutateAsync.mock.calls[0][0]).toMatchObject({
      id: 10,
      egress_profile_id: 0
    })
  })



  it('offers forwarding, tls_sni, and proxy modes for TCP, and hides tls_sni for UDP', async () => {
    const wrapper = mountForm()

    await switchTab(wrapper, '转发设置')
    const tcpOptions = await getSelectOptions(wrapper, MODE_SELECT)
    expect(tcpOptions.map((option) => option.value)).toEqual([
      'tcp',
      'tls_sni',
      'proxy'
    ])

    await switchTab(wrapper, '基础配置')
    await selectOption(wrapper, PROTOCOL_SELECT, 'udp')
    await switchTab(wrapper, '转发设置')
    const udpOptions = await getSelectOptions(wrapper, MODE_SELECT)
    expect(udpOptions.map((option) => option.value)).toEqual([
      'tcp',
      'proxy'
    ])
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
    await wrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('upstream.local:9000')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain('监听端口必须在 1-65535 之间')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
  })

  it('rejects UDP proxy entry without same-port TCP SOCKS5 rule', async () => {
    const wrapper = mountFormWithRules([
      {
        id: 2,
        protocol: 'tcp',
        listen_mode: 'proxy',
        listen_host: '0.0.0.0',
        listen_port: 2080
      }
    ])

    await selectOption(wrapper, PROTOCOL_SELECT, 'udp')
    await listenPortInput(wrapper).setValue('1080')
    await switchTab(wrapper, '转发设置')
    await selectOption(wrapper, MODE_SELECT, 'proxy')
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

    await selectOption(wrapper, PROTOCOL_SELECT, 'udp')
    await listenPortInput(wrapper).setValue('1080')
    await switchTab(wrapper, '转发设置')
    await selectOption(wrapper, MODE_SELECT, 'proxy')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).not.toContain('需要先维护同端口 TCP SOCKS5 入口规则')
    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0]).toMatchObject({
      protocol: 'udp',
      listen_mode: 'proxy',
      listen_host: '0.0.0.0',
      listen_port: 1080
    })
  })

  it('does not duplicate UDP direct mode auto tags', async () => {
    const wrapper = mountForm()

    await selectOption(wrapper, PROTOCOL_SELECT, 'udp')
    await flushPromises()
    await listenPortInput(wrapper).setValue('5353')
    await wrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('upstream.local:5353')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    const tags = mocks.createMutateAsync.mock.calls[0][0].tags
    expect(tags.filter((tag) => tag === 'UDP转发')).toHaveLength(1)
  })

  it('filters HTTP egress profiles from UDP rules', async () => {
    const wrapper = mountForm()

    await selectOption(wrapper, PROTOCOL_SELECT, 'udp')
    await switchTab(wrapper, '转发设置')
    await openAdvancedMore(wrapper)

    const options = (await getSelectOptions(wrapper, EGRESS_SELECT)).map((option) => option.label)

    expect(options).toContain('Direct')
    expect(options.join('\n')).toContain('udp socks proxy')
    expect(options.join('\n')).not.toContain('tcp http proxy')
    expect(options.join('\n')).not.toContain('disabled socks')
  })

  it('links the listen port error to the port input for screen readers', async () => {
    const wrapper = mountForm()

    await wrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('upstream.local:9000')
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

    await wrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('upstream.local:9000')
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

    const backend = wrapper.get('input[placeholder="IP:端口 或 域名:端口"]')
    expect(backend.attributes('aria-invalid')).toBe('true')
    expect(backend.attributes('aria-describedby')).toBe('l4-backend-0-error')
    expect(wrapper.get('#l4-backend-0-error').text()).toContain('IP:端口')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
  })
})

describe('L4RuleForm usability', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
  })

  function tabButton(wrapper, tab) {
    return wrapper.get(`.form-tabs__btn[data-tab="${tab}"]`)
  }

  it('places the add-backend action below the backend list and appends a row', async () => {
    const wrapper = mountForm()
    const list = wrapper.get('.backends-list')
    const add = wrapper.findAll('button').find((button) => button.text() === '+ 添加后端')
    expect(add).toBeTruthy()
    expect(wrapper.get('.backends-header').text()).not.toContain('添加后端')
    expect(list.element.compareDocumentPosition(add.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

    await add.trigger('click')
    expect(wrapper.findAll('input[placeholder="IP:端口 或 域名:端口"]')).toHaveLength(2)
  })

  it('marks the basic tab and focuses the first invalid field after a failed submit', async () => {
    const wrapper = mount(L4RuleForm, {
      props: { agentId: 'local' },
      attachTo: document.body,
      global: { stubs: { RouterLink: true } }
    })
    await listenPortInput(wrapper).setValue('25565')
    await switchTab(wrapper, '转发设置')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const basic = tabButton(wrapper, 'basic')
    expect(basic.attributes('aria-selected')).toBe('true')
    expect(basic.find('.form-tabs__dot--error').exists()).toBe(true)
    expect(basic.attributes('aria-describedby')).toBe('l4-rule-form-tab-error-hint')
    expect(tabButton(wrapper, 'protocol').find('.form-tabs__dot--error').exists()).toBe(false)
    expect(document.activeElement).toBe(wrapper.get('input[placeholder="IP:端口 或 域名:端口"]').element)
    wrapper.unmount()
  })

  it('switches to the forwarding tab and focuses the mode select when the same-port TCP rule is missing', async () => {
    const wrapper = mountFormWithRules([])
    await selectOption(wrapper, PROTOCOL_SELECT, 'udp')
    await listenPortInput(wrapper).setValue('1080')
    await switchTab(wrapper, '转发设置')
    await selectOption(wrapper, MODE_SELECT, 'proxy')
    await switchTab(wrapper, 'Relay')

    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const protocolTab = tabButton(wrapper, 'protocol')
    expect(protocolTab.attributes('aria-selected')).toBe('true')
    expect(protocolTab.find('.form-tabs__dot--error').exists()).toBe(true)
    const mode = wrapper.get(MODE_SELECT)
    expect(mode.attributes('aria-invalid')).toBe('true')
    expect(document.activeElement).toBe(mode.element)
  })

  it('validates all tabs on submit so both basic and forwarding tab error dots appear together', async () => {
    const wrapper = mountFormWithRules([])
    await selectOption(wrapper, PROTOCOL_SELECT, 'udp')
    await switchTab(wrapper, '转发设置')
    await selectOption(wrapper, MODE_SELECT, 'proxy')

    // listen_port is empty (basic tab error) AND same-port TCP proxy rule is missing (protocol tab error)
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(tabButton(wrapper, 'basic').find('.form-tabs__dot--error').exists()).toBe(true)
    expect(tabButton(wrapper, 'protocol').find('.form-tabs__dot--error').exists()).toBe(true)
    expect(tabButton(wrapper, 'basic').attributes('aria-selected')).toBe('true')
    expect(document.activeElement).toBe(listenPortInput(wrapper).element)
  })

  it('supports Left/Right/Home/End keyboard navigation across tabs and guards dirty 管理监听器 link', async () => {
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

    const basicTab = tabButton(wrapper, 'basic')
    const protocolTab = tabButton(wrapper, 'protocol')
    const relayTab = tabButton(wrapper, 'relay')
    expect(basicTab.attributes('aria-controls')).toBeTruthy()

    await basicTab.trigger('keydown', { key: 'ArrowRight' })
    await flushPromises()
    expect(protocolTab.attributes('aria-selected')).toBe('true')
    expect(document.activeElement).toBe(protocolTab.element)

    await protocolTab.trigger('keydown', { key: 'End' })
    await flushPromises()
    expect(relayTab.attributes('aria-selected')).toBe('true')
    expect(document.activeElement).toBe(relayTab.element)

    // Clean link click navigates immediately.
    await wrapper.get('[data-test="manage-relay-listeners"]').trigger('click')
    await flushPromises()
    expect(routerPush).toHaveBeenCalledWith('/relay-listeners')
    routerPush.mockClear()

    // Dirty link click prompts ConfirmDialog.
    await relayTab.trigger('keydown', { key: 'Home' })
    await flushPromises()
    await listenPortInput(wrapper).setValue('25565')
    await switchTab(wrapper, 'Relay')
    await wrapper.get('[data-test="manage-relay-listeners"]').trigger('click')
    await flushPromises()

    expect(routerPush).not.toHaveBeenCalled()
    expect(document.body.querySelector('[data-test="l4-rule-form-leave-confirm"]')).not.toBeNull()

    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(routerPush).toHaveBeenCalledWith('/relay-listeners')
  })

  it('shows the API rejection in the footer and keeps the form open', async () => {
    mocks.createMutateAsync.mockRejectedValue({ response: { data: { message: '端口 25565 已被占用' } } })
    const wrapper = mountForm()
    await wrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('upstream.local:9000')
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
    await wrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('upstream.local:9000')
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
  })

  it('submits bounded port ranges with offset/fixed backend port mapping and validates bounds', async () => {
    const wrapper = mountForm()

    await listenPortInput(wrapper).setValue('10000')
    await wrapper.get('[data-test="listen-port-end"]').setValue('11500')
    await wrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('10.0.0.1:20000')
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

    await listenPortInput(wrapper).setValue('443')
    await wrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('10.0.0.2:8443')
    await switchTab(wrapper, '转发设置')
    await selectOption(wrapper, MODE_SELECT, 'tls_sni')

    // Submitting without sni_hosts or sni_default fails validation on protocol tab.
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
    await switchTab(wrapper, '转发设置')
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
    await createWrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('10.0.0.9:15001')
    await switchTab(createWrapper, '转发设置')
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
    await switchTab(editWrapper, '转发设置')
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
    await wrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('10.0.0.8:25565')
    await switchTab(wrapper, '转发设置')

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
    await offlineWrapper.get('input[placeholder="IP:端口 或 域名:端口"]').setValue('10.0.0.8:25566')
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
    await switchTab(copyWrapper, '转发设置')
    await selectOption(copyWrapper, '[data-name="inline-policy-ref"]', 'ip-strict')
    await copyWrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
    expect(mocks.createMutateAsync.mock.calls[0][0].policy_ref).toEqual({ id: 'ip-strict' })
  })
})
