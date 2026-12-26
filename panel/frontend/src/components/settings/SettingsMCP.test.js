// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import SettingsMCP from './SettingsMCP.vue'
import {
  AUDIT_ADMIN_ACTION_KEYS,
  AUDIT_STATUS_KEYS,
  DEFAULT_TOOL_CATALOG,
  WIZARD_CLIENTS,
  auditStatusTone,
  buildClientConfig,
  buildEnvExportCommand,
  checkMcp,
  grantDraft,
  grantInput,
  isGrantNarrowing,
  mcpTemplate,
  validateGrant
} from './mcpModel'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

const admin = vi.hoisted(() => vi.fn())
const fetchServicesPage = vi.hoisted(() => vi.fn())
const fetchAgentOptions = vi.hoisted(() => vi.fn())
const permission = vi.hoisted(() => vi.fn())

vi.mock('../../api', () => ({
  mcpAdmin: admin,
  fetchServicesPage,
  fetchAgentOptions
}))
vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({ actor: { value: {} }, can: permission })
}))

const ALL_ACTIONS = ['read', 'logs', 'diagnose', 'preview', 'create', 'update', 'enable', 'disable', 'retry', 'cutover', 'restore']

const SAMPLE_SERVICES = [
  {
    id: 1,
    kind: 'web',
    name: 'Emby Media',
    status: 'active',
    entry_agent_id: 'local',
    service_agent_id: 'edge-1',
    resource_group_id: 'media-grp',
    entry: { frontend_url: 'https://media.example.com:8443' },
    backends: [
      { url: 'http://127.0.0.1:8096' },
      { url: 'http://[2001:db8::1]:8096' }
    ]
  },
  {
    id: 2,
    kind: 'port',
    name: 'Minecraft Relay',
    status: 'active',
    entry_agent_id: 'edge-1',
    entry: { protocol: 'tcp', listen_port: 25565, listen_port_end: 25570 },
    backends: [{ host: '10.0.0.15', port: 25565 }]
  }
]

const SAMPLE_AGENTS = [
  { id: 'local', name: 'Local Node', status: 'online', address: '127.0.0.1' },
  { id: 'edge-1', name: 'HK Edge', status: 'online', address: '203.0.113.10' }
]

const SAMPLE_AUDIT = [
  {
    id: 'aud_1',
    created_at: '2026-12-22T10:00:00Z',
    actor_id: 'admin',
    client_id: 'cli_demo',
    service_id: 1,
    tool: 'service_update',
    action: 'update',
    receipt_id: 'rcpt_abc123',
    operation_id: 'op_456',
    source_receipt_id: 'rcpt_plan_789',
    decision: 'allowed',
    status: 'accepted',
    fields: 'backends, strategy',
    before: 'strategy=round_robin',
    after: 'strategy=adaptive'
  }
]

function stubPickerDefaults() {
  fetchServicesPage.mockResolvedValue({ items: SAMPLE_SERVICES, total: SAMPLE_SERVICES.length })
  fetchAgentOptions.mockResolvedValue({ items: SAMPLE_AGENTS, total: SAMPLE_AGENTS.length })
}

const RouterLinkStub = {
  template: '<a :href="typeof to === \'string\' ? to : \'#\'"><slot /></a>',
  props: ['to']
}

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  vi.useRealTimers()
  vi.resetAllMocks()
  vi.unstubAllGlobals()
  document.body.innerHTML = ''
})

describe('MCP access', () => {
  it('never requests administration data for a restricted actor', async () => {
    permission.mockReturnValue(false)
    wrapper = mount(SettingsMCP, { global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()
    expect(admin).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="mcp-add"]').exists()).toBe(false)
  })

  it('lets a scoped system administrator manage clients but not the global switch', async () => {
    permission.mockImplementation((key) => key === 'system.admin')
    admin.mockImplementation(async (path) => (
      path === 'settings'
        ? { enabled: true, actions: ['read'], tools: DEFAULT_TOOL_CATALOG }
        : { items: [], total: 0 }
    ))
    wrapper = mount(SettingsMCP, { global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()
    const control = wrapper.get('[data-testid="mcp-switch"] button')
    expect(control.element.disabled).toBe(true)
    expect(wrapper.text()).toContain('*')
    control.element.click()
    expect(admin).not.toHaveBeenCalledWith('settings', expect.objectContaining({ method: 'PUT' }))
    expect(wrapper.get('[data-testid="mcp-add"]').element.disabled).toBe(false)
  })

  it('issues a read-only grant, verifies tool discovery, forgets the one-time credential and revokes after confirmation', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    let client = null
    admin.mockImplementation(async (path, options) => {
      if (path === 'settings') return { enabled: true, actions: ALL_ACTIONS, tools: DEFAULT_TOOL_CATALOG }
      if (path === 'clients' && options?.method === 'POST') {
        client = { ...options.data, id: 'cli_demo', effective_actions: ['read'] }
        return { token: 'fake-value-for-this-test', client }
      }
      if (path === 'clients/cli_demo/revoke') {
        client = { ...client, revoked_at: new Date().toISOString() }
        return { client }
      }
      if (path === 'clients') return { items: client ? [client] : [] }
      return { items: [], total: 0 }
    })

    const fetchMock = vi.fn(async (_, options) => {
      const { id } = JSON.parse(options.body)
      return {
        ok: true,
        json: async () => ({
          id,
          result: id === 1
            ? { protocolVersion: '2025-11-25' }
            : { tools: [{ name: 'services_list' }, { name: 'alerts_list' }, { name: 'nodes_list' }] }
        })
      }
    })
    vi.stubGlobal('fetch', fetchMock)

    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    await flushPromises()

    // Verify fixed BaseInput input-type="number" on quota inputs
    expect(document.querySelector('[data-testid="mcp-rpm"] input').getAttribute('type')).toBe('number')
    expect(document.querySelector('[data-testid="mcp-max-diagnostics"] input').getAttribute('type')).toBe('number')

    const enter = (key, value) => {
      const input = document.querySelector('[data-testid="mcp-' + key + '"] input')
      input.value = value
      input.dispatchEvent(new Event('input'))
    }
    enter('name', 'Local Codex')
    document.querySelector('[data-testid="mcp-preset-readonly"]').click()
    document.querySelector('[data-testid="mcp-grant-save"]').click()
    await flushPromises()

    expect(client).toMatchObject({ name: 'Local Codex', actions: ['read'], resource_scope: 'all', service_ids: [] })
    expect(document.body.textContent).not.toContain('fake-value-for-this-test')
    document.querySelector('[data-testid="mcp-toggle-token"]').click()
    await flushPromises()
    expect(document.querySelector('[data-testid="mcp-issued-token"]').textContent).toBe('fake-value-for-this-test')
    expect(wrapper.text()).not.toContain('fake-value-for-this-test')
    expect(document.querySelector('[data-testid="mcp-issued-config"]').textContent).not.toContain('fake-value-for-this-test')
    expect(document.querySelector('[data-testid="mcp-issued-env"]').textContent).toContain('NRE_MCP_TOKEN')

    document.querySelector('[data-testid="mcp-toggle-token"]').click()
    await flushPromises()
    expect(document.body.textContent).not.toContain('fake-value-for-this-test')

    // Run live tool discovery inside the issued modal
    document.querySelector('[data-testid="mcp-verify-tools"]').click()
    await flushPromises()
    const verifyText = document.querySelector('[data-testid="mcp-verify-result"]').textContent
    expect(verifyText).toContain('2025-11-25')
    expect(verifyText).toContain('alerts_list')
    expect(verifyText).toContain('nodes_list')

    document.querySelector('[data-testid="mcp-forget"]').click()
    await flushPromises()
    expect(document.body.textContent).not.toContain('fake-value-for-this-test')

    await wrapper.get('[data-testid="mcp-client-menu"] button').trigger('click')
    document.querySelector('[data-testid="base-action-menu-item-revoke"]').click()
    await flushPromises()
    expect(client.revoked_at).toBeUndefined()
    document.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(client.revoked_at).toBeTruthy()
    expect(wrapper.find('[data-testid="mcp-client-menu"]').exists()).toBe(false)
  })

  it('supports client setup, catalog filtering, multi-select across searches and resource restrictions', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    let submitted = null
    admin.mockImplementation(async (path, options) => {
      if (path === 'settings') return { enabled: true, actions: ALL_ACTIONS, tools: DEFAULT_TOOL_CATALOG }
      if (path === 'clients' && options?.method === 'POST') {
        submitted = options.data
        return { token: 'demo-tok', client: { ...options.data, id: 'cli_diag', effective_actions: options.data.actions } }
      }
      if (path === 'clients') return { items: [] }
      return { items: SAMPLE_AUDIT, total: 1 }
    })

    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()

    expect(admin.mock.calls.some(([path]) => path === 'audit')).toBe(false)
    await wrapper.get('[data-testid="mcp-connect-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="mcp-connect-toggle"]').attributes('aria-selected')).toBe('true')

    // A denied clipboard write leaves a visible, manually selectable snippet.
    await wrapper.get('[data-testid="mcp-template-copy"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-connect-wizard"] [role="alert"]').text()).toMatch(/手动复制|manually/)
    expect(wrapper.get('[data-testid="mcp-template"]').text()).toContain('/mcp')

    // Switch through wizard client tabs
    for (const spec of WIZARD_CLIENTS) {
      await wrapper.get('[data-testid="mcp-wizard-client"] button').trigger('click')
      await flushPromises()
      document.querySelector('[role="option"][data-value="' + spec.id + '"]').click()
      await flushPromises()
      if (spec.id !== WIZARD_CLIENTS[0].id) expect(wrapper.find('[data-testid="mcp-connect-wizard"] [role="alert"]').exists()).toBe(false)
      const snippet = wrapper.get('[data-testid="mcp-template"]').text()
      expect(snippet).toContain('/mcp')
    }

    await wrapper.get('[data-testid="mcp-catalog-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="mcp-template"]').text()).toContain('curl')
    // Verify 23-tool catalog renders alerts_list, nodes_list, certificates_list and new Telegram/Alert channel tools
    expect(wrapper.find('[data-testid="mcp-tool-alerts_list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-tool-alert_channels_list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-tool-telegram_bots_list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-tool-telegram_bot_test"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-tool-nodes_list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-tool-certificates_list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-prompt-inspectNotifications"]').exists()).toBe(true)

    // Filter catalog by search
    const catalogSearch = wrapper.get('[data-testid="mcp-catalog-search"] input')
    await catalogSearch.setValue('telegram')
    expect(wrapper.find('[data-testid="mcp-tool-telegram_bots_list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-tool-telegram_bot_test"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-tool-alerts_list"]').exists()).toBe(false)
    await catalogSearch.setValue('certificates')
    await wrapper.get('[data-testid="mcp-clients-toggle"]').trigger('click')
    await wrapper.get('[data-testid="mcp-catalog-toggle"]').trigger('click')
    expect(catalogSearch.element.value).toBe('certificates')
    await wrapper.get('[data-testid="mcp-clients-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="mcp-tool-certificates_list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-tool-alerts_list"]').exists()).toBe(false)

    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    await flushPromises()

    const nameInput = document.querySelector('[data-testid="mcp-name"] input')
    nameInput.value = 'Diag Bot'
    nameInput.dispatchEvent(new Event('input'))

    const get = (id) => document.querySelector(`[data-testid="mcp-${id}"]`)
    get('preset-custom').click()
    await flushPromises()
    get('scope-selected').click()
    await flushPromises()
    get('grant-save').click()
    await flushPromises()
    expect(submitted).toBeNull()
    const search = get('service_ids').querySelector('input')
    for (const value of ['Emby', 'Minecraft']) {
      search.value = value
      search.dispatchEvent(new Event('input'))
      await flushPromises()
      get('service_ids').querySelector('[data-testid="mcp-picker-select-all"]').click()
      await flushPromises()
    }
    const services = get('service_ids')
    services.querySelector('[data-testid="mcp-picker-selected"]').click()
    await flushPromises()
    expect(search.value).toBe('')
    expect(services.querySelectorAll('.mcp-picker__option input:checked')).toHaveLength(2)
    services.querySelector('.mcp-picker__option input[value="2"]').click()
    await flushPromises()
    expect(services.querySelectorAll('.mcp-picker__option')).toHaveLength(1)
    get('agent_ids').querySelector('[data-testid="mcp-picker-select-all"]').click()
    get('actions').querySelector('[data-testid="mcp-picker-select-all"]').click()
    await flushPromises()
    get('actions').querySelector('.mcp-picker__option').click()
    await flushPromises()
    expect(get('actions').querySelectorAll('.mcp-picker__option input:checked')).toHaveLength(1)

    // Choose 7d expiry preset
    document.querySelector('[data-testid="mcp-expiry-presets"] [data-value="d7"]').click()
    await flushPromises()

    document.querySelector('[data-testid="mcp-grant-save"]').click()
    await flushPromises()

    expect(submitted).toMatchObject({
      name: 'Diag Bot',
      actions: ['read'],
      resource_scope: 'selected',
      service_ids: [1],
      agent_ids: ['local', 'edge-1']
    })
    expect(submitted.expires_at).toBeTruthy()
  })

  it('opens structured audit detail drawer even when MCP global switch is disabled', async () => {
    permission.mockReturnValue(true)
    admin.mockImplementation(async (path) => {
      if (path === 'settings') return { enabled: false, actions: ALL_ACTIONS, tools: DEFAULT_TOOL_CATALOG }
      if (path === 'clients') return { items: [{ id: 'cli_demo', name: 'Claude Ops', actions: ['read'], effective_actions: [] }] }
      if (path === 'audit') return { items: SAMPLE_AUDIT, total: 1 }
      return { items: [], total: 0 }
    })

    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()

    expect(wrapper.get('[data-testid="mcp-add"]').element.disabled).toBe(true)
    await wrapper.get('[data-testid="mcp-audit-toggle"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="mcp-audit-inspect"]').trigger('click')
    await flushPromises()

    const drawer = document.querySelector('[data-testid="mcp-audit-detail-drawer"]')
    expect(drawer).toBeTruthy()
    expect(drawer.textContent).toContain('rcpt_abc123')
    expect(drawer.textContent).toContain('op_456')
    expect(drawer.textContent).toContain('rcpt_plan_789')
    expect(drawer.textContent).toContain('strategy=round_robin')
    expect(drawer.textContent).toContain('strategy=adaptive')
    expect(drawer.querySelector('[data-testid="mcp-audit-detail-restore"]')).toBeTruthy()
  })

  it('issues all permitted actions by default with no resource lookups and preserves a failed draft', async () => {
    permission.mockReturnValue(true)
    const attempts = []
    admin.mockImplementation(async (path, options) => {
      if (path === 'settings') return { enabled: true, actions: ALL_ACTIONS }
      if (path === 'clients' && options?.method === 'POST') {
        attempts.push(options.data)
        if (attempts.length === 1) throw new Error('try again')
        return { token: 'example-only' }
      }
      return { items: [], total: 0 }
    })
    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    await flushPromises()
    const save = document.querySelector('[data-testid="mcp-grant-save"]')
    save.click()
    save.click()
    await flushPromises()
    expect(attempts).toHaveLength(1)
    expect(attempts[0]).toMatchObject({ actions: ALL_ACTIONS, resource_scope: 'all', service_ids: [], agent_ids: [] })
    expect(attempts[0].name).toBeTruthy()
    expect(attempts[0]).not.toHaveProperty('resource_groups')
    expect(fetchServicesPage).not.toHaveBeenCalled()
    expect(fetchAgentOptions).not.toHaveBeenCalled()
    expect(document.querySelector('[data-testid="mcp-name"] input').value).toBe(attempts[0].name)
    save.click()
    await flushPromises()
    expect(attempts[1]).toEqual(attempts[0])
    expect(document.querySelector('[data-testid="mcp-issued"]')).toBeTruthy()
  })

  it('keeps selected resources when changing permissions and requires explicit selection of all service nodes', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    const post = vi.fn()
    admin.mockImplementation(async (path, options) => {
      if (path === 'settings') return { enabled: true, actions: ALL_ACTIONS }
      if (options?.method === 'POST') post(options.data)
      return { items: [] }
    })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    const get = id => document.querySelector('[data-testid="mcp-' + id + '"]')
    get('scope-selected').click()
    await flushPromises()
    get('service_ids').querySelector('input[value="1"]').click()
    get('agent_ids').querySelector('input[value="local"]').click()
    await flushPromises()
    get('preset-readonly').click()
    await flushPromises()
    expect(get('scope-selected').getAttribute('aria-checked')).toBe('true')
    expect(get('service_ids').querySelector('input[value="1"]').checked).toBe(true)
    expect(fetchServicesPage).toHaveBeenCalledTimes(1)
    get('grant-save').click()
    await flushPromises()
    expect(post).not.toHaveBeenCalled()
    expect(get('agent_ids').querySelector('input[value="edge-1"]').checked).toBe(false)
    get('include-nodes').click()
    await flushPromises()
    get('preset-full').click()
    await flushPromises()
    get('grant-save').click()
    await flushPromises()
    expect(post).toHaveBeenCalledWith(expect.objectContaining({
      resource_scope: 'selected',
      service_ids: [1],
      agent_ids: ['local', 'edge-1'],
      actions: ALL_ACTIONS.filter(action => action !== 'create')
    }))
    expect(get('grant-drawer')).toBeNull()
    expect(get('issued')).toBeNull()
    const warning = wrapper.get('[role="alert"]')
    expect(warning.text()).toContain('未收到新凭据')
    await warning.get('button').trigger('click')
    await flushPromises()
    expect(post).toHaveBeenCalledTimes(1)
  })

  it('returns focus to invalid fields and does not submit an empty or expired custom date', async () => {
    permission.mockReturnValue(true)
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: ['read'] } : { items: [] })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    const get = id => document.querySelector('[data-testid="mcp-' + id + '"]')
    get('expiry-presets').querySelector('[data-value="custom"]').click()
    await flushPromises()
    get('grant-save').click()
    await flushPromises()
    expect(document.activeElement).toBe(get('expires-at'))
    get('expires-at').value = '2001-01-01T10:00'
    get('expires-at').dispatchEvent(new Event('input'))
    get('grant-save').click()
    await flushPromises()
    expect(get('expires-at').getAttribute('aria-invalid')).toBe('true')
    get('expiry-presets').querySelector('[data-value="never"]').click()
    const rpm = get('rpm').querySelector('input')
    rpm.value = '0'
    rpm.dispatchEvent(new Event('input'))
    await flushPromises()
    get('grant-save').click()
    await flushPromises()
    expect(rpm.closest('details').open).toBe(true)
    expect(document.activeElement).toBe(rpm)
    expect(admin).not.toHaveBeenCalledWith('clients', expect.objectContaining({ method: 'POST' }))
  })

  it('stops requesting further resource pages once the grant is closed', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    let finish
    fetchServicesPage.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: ['read'] } : { items: [] })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    document.querySelector('[data-testid="mcp-scope-selected"]').click()
    await flushPromises()
    document.querySelector('[data-testid="mcp-grant-drawer"] .drawer__close').click()
    await flushPromises()
    finish({ total: 100, items: [SAMPLE_SERVICES[0]] })
    await flushPromises()
    expect(fetchServicesPage).toHaveBeenCalledTimes(1)
  })

  it('keeps the new client audit result if an older query finishes after it', async () => {
    permission.mockReturnValue(true)
    let finish
    admin.mockImplementation(async (path, options) => {
      if (path === 'settings') return { enabled: true, actions: ['read'] }
      if (path === 'clients') return { items: [{ id: 'cli_demo', name: 'My client', actions: ['read'] }] }
      if (path === 'audit' && options.params.client_id === 'cli_demo') return { items: SAMPLE_AUDIT, total: 1 }
      return new Promise(resolve => { finish = resolve })
    })
    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-audit-toggle"]').trigger('click')
    await wrapper.get('[data-testid="mcp-clients-toggle"]').trigger('click')
    await wrapper.get('[data-testid="mcp-client-audit"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-audit-inspect"]').text()).toContain('service_update')
    finish({ items: [{ tool: 'other_tool', client_id: 'cli_other' }], total: 1 })
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-audit-inspect"]').text()).toContain('service_update')
    expect(wrapper.text()).not.toContain('other_tool')
  })

  it('finds clients by issuer or ID and removes unavailable actions when a credential expires', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
    const items = Array.from({ length: 7 }, (_, index) => ({
      id: 'client-' + index, name: 'Client ' + index, issuer_id: 'owner-' + index,
      resource_scope: 'all', actions: ['read'], effective_actions: ['read'],
      expires_at: new Date(Date.now() + 5000).toISOString()
    }))
    permission.mockReturnValue(true)
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: ['read'] } : { items })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    const search = wrapper.get('[data-testid="mcp-client-search"] input')
    await search.setValue(' OWNER-4 ')
    expect(wrapper.findAll('[data-testid="mcp-client-details"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="mcp-client-details"]').text()).toBe('Client 4')
    await search.setValue('client-2')
    expect(wrapper.get('[data-testid="mcp-client-details"]').text()).toBe('Client 2')
    expect(wrapper.get('[data-testid="mcp-restrict"]').exists()).toBe(true)
    await vi.advanceTimersByTimeAsync(16000)
    expect(wrapper.text()).toContain('已到期')
    expect(wrapper.find('[data-testid="mcp-restrict"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="mcp-client-menu"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="mcp-client-audit"]').exists()).toBe(true)
  })

  it('distinguishes dynamic scope, pinned services, selected nodes and narrowing', () => {
    const draft = grantDraft()
    draft.name = 'Test'
    expect(validateGrant(grantInput(draft), true)).toBe('')
    draft.resource_scope = 'selected'
    expect(validateGrant(grantInput(draft), true)).toMatch(/Select/)
    draft.agent_ids = ['local']
    expect(validateGrant(grantInput(draft), true)).toBe('')
    draft.service_ids = ['1']
    expect(validateGrant(grantInput(draft), true)).toMatch(/creation/)
    expect(mcpTemplate('https://panel.example.com/mcp')).toContain('bearer_token_env_var = "NRE_MCP_TOKEN"')

    const baseClient = {
      name: 'Ops',
      actions: ['read', 'diagnose'],
      service_ids: [1, 2],
      resource_scope: 'selected',
      agent_ids: ['local', 'edge-1'],
      domains: ['media.example.com'],
      ports: [],
      destinations: ['127.0.0.1:8096'],
      requests_per_minute: 120,
      max_diagnostics: 4
    }
    expect(isGrantNarrowing({ ...baseClient, actions: ['read'], service_ids: [1], requests_per_minute: 60 }, baseClient)).toBe(true)
    expect(isGrantNarrowing({ ...baseClient, actions: ['read', 'update'] }, baseClient)).toBe(false)
    expect(isGrantNarrowing({ ...baseClient, requests_per_minute: 200 }, baseClient)).toBe(false)

    expect(buildEnvExportCommand("tok'1")).toBe("export NRE_MCP_TOKEN='tok'\"'\"'1'")
    for (const client of WIZARD_CLIENTS) {
      const cfg = buildClientConfig(client.id, 'https://panel.example.com/mcp')
      expect(cfg).toContain('https://panel.example.com/mcp')
      expect(cfg).toMatch(/NRE_MCP_TOKEN|nre-mcp-token/)
      expect(cfg).not.toContain("tok'1")
    }
  })

  it('aligns audit status/action filters and badge tones with real Go mcpserver audit values', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    const realAuditRows = [
      {
        id: 'aud_committed',
        created_at: '2026-12-22T10:00:00Z',
        actor_id: 'admin',
        client_id: 'cli_demo',
        tool: 'service_update',
        action: 'update',
        decision: 'allowed',
        status: 'committed'
      },
      {
        id: 'aud_denied',
        created_at: '2026-12-22T09:50:00Z',
        actor_id: 'admin',
        client_id: 'cli_demo',
        tool: 'service_disable',
        action: 'disable',
        decision: 'denied',
        status: 'permission_denied'
      },
      {
        id: 'aud_issued',
        created_at: '2026-12-22T09:40:00Z',
        actor_id: 'admin',
        client_id: 'cli_demo',
        tool: '',
        action: 'issue',
        decision: 'allowed',
        status: 'issued'
      }
    ]
    admin.mockImplementation(async (path) => {
      if (path === 'settings') return { enabled: true, actions: ALL_ACTIONS, tools: DEFAULT_TOOL_CATALOG }
      if (path === 'clients') return { items: [{ id: 'cli_demo', name: 'Claude Ops', actions: ['read'], effective_actions: ['read'] }] }
      return { items: realAuditRows, total: realAuditRows.length }
    })

    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()

    await wrapper.get('[data-testid="mcp-audit-toggle"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="mcp-audit-filter-toggle"]').trigger('click')
    await wrapper.get('[data-testid="mcp-query-status"] .base-select__trigger').trigger('click')
    await flushPromises()
    const statusOptionValues = [...document.querySelectorAll('.base-select__list [role="option"]')].map((el) => el.getAttribute('data-value'))
    expect(statusOptionValues).toEqual(['', ...AUDIT_STATUS_KEYS])
    expect(statusOptionValues).toContain('permission_denied')
    expect(statusOptionValues).toContain('invalid_arguments')
    expect(statusOptionValues).toContain('committed')
    expect(statusOptionValues).toContain('issued')
    expect(statusOptionValues).toContain('completed')
    expect(statusOptionValues).not.toContain('denied')
    expect(statusOptionValues).not.toContain('error')
    // Close status dropdown and open action dropdown
    await wrapper.get('[data-testid="mcp-query-status"] .base-select__trigger').trigger('click')
    await wrapper.get('[data-testid="mcp-query-action"] .base-select__trigger').trigger('click')
    await flushPromises()
    const actionOptionValues = [...document.querySelectorAll('.base-select__list [role="option"]')].map((el) => el.getAttribute('data-value'))
    for (const adminAction of AUDIT_ADMIN_ACTION_KEYS) {
      expect(actionOptionValues).toContain(adminAction)
    }
    await wrapper.get('[data-testid="mcp-query-action"] .base-select__trigger').trigger('click')

    expect(auditStatusTone('committed')).toBe('success')
    expect(auditStatusTone('completed')).toBe('success')
    expect(auditStatusTone('issued')).toBe('success')
    expect(auditStatusTone('valid')).toBe('success')
    expect(auditStatusTone('replayed')).toBe('success')
    expect(auditStatusTone('permission_denied')).toBe('danger')
    expect(auditStatusTone('invalid_arguments')).toBe('danger')
    expect(auditStatusTone('conflict')).toBe('danger')
    expect(auditStatusTone('unavailable')).toBe('danger')
    expect(auditStatusTone('result_unknown')).toBe('danger')

    expect(wrapper.get('[data-testid="mcp-audit-row-aud_committed"] [data-tone]').text()).toBe('已提交')
    expect(wrapper.get('[data-testid="mcp-audit-row-aud_denied"] [data-tone]').text()).toBe('权限拒绝')
    expect(wrapper.get('[data-testid="mcp-audit-row-aud_issued"] [data-tone]').text()).toBe('已签发')
  })

  it('reports targeted diagnostics for endpoint check timeout, 401, 403, 404 and network errors', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    admin.mockImplementation(async (path) => {
      if (path === 'settings') return { enabled: true, actions: ALL_ACTIONS, tools: DEFAULT_TOOL_CATALOG }
      return { items: [], total: 0 }
    })

    const responses = [
      () => Promise.resolve({ ok: false, status: 401, headers: new Headers() }),
      () => Promise.resolve({ ok: false, status: 403, headers: new Headers() }),
      () => Promise.resolve({ ok: false, status: 404, headers: new Headers() }),
      () => Promise.reject(new TypeError('Failed to fetch')),
      () => Promise.reject(Object.assign(new Error('Aborted'), { name: 'AbortError' }))
    ]
    let idx = 0
    vi.stubGlobal('fetch', vi.fn(() => responses[idx++]()))

    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()

    await wrapper.get('[data-testid="mcp-check"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-hero-card"]').text()).toContain('401')

    await wrapper.get('[data-testid="mcp-check"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-hero-card"]').text()).toContain('403')

    await wrapper.get('[data-testid="mcp-check"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-hero-card"]').text()).toContain('404')

    await wrapper.get('[data-testid="mcp-check"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-hero-card"]').text()).toMatch(/网络|Network/)

    await wrapper.get('[data-testid="mcp-check"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-hero-card"]').text()).toMatch(/10 秒|10s/)

    // Verify 10-second timer abort triggers timeout diagnostic
    vi.useFakeTimers()
    try {
      vi.stubGlobal('fetch', vi.fn((_, opts) => new Promise((_, reject) => {
        opts.signal.addEventListener('abort', () => reject(Object.assign(new Error('Aborted'), { name: 'AbortError' })))
      })))
      await wrapper.get('[data-testid="mcp-check"]').trigger('click')
      await vi.advanceTimersByTimeAsync(10000)
      await flushPromises()
      expect(wrapper.get('[data-testid="mcp-hero-card"]').text()).toMatch(/10 秒|10s/)
    } finally {
      vi.useRealTimers()
    }
  })

  it('handles partial picker load failures, agent.online status, and empty agent_ids restriction in grant builder', async () => {
    permission.mockReturnValue(true)
    fetchServicesPage.mockRejectedValue(new Error('services api down'))
    fetchAgentOptions.mockResolvedValue({
      items: [
        { id: 'edge-sync', name: 'Edge Syncing', status: 'pending', online: true, host: '198.51.100.2' },
        { id: 'edge-off', name: 'Edge Offline', status: 'offline', online: false, host: '198.51.100.3' }
      ],
      total: 2
    })

    const readOnlyClient = {
      id: 'cli_ro_empty_agents',
      name: 'RO Client',
      issuer_id: 'admin',
      actions: ['read'],
      effective_actions: ['read'],
      service_ids: [],
      resource_scope: 'all',
      agent_ids: [],
      domains: [],
      ports: [],
      destinations: [],
      requests_per_minute: 60,
      max_diagnostics: 2
    }
    admin.mockImplementation(async (path) => {
      if (path === 'settings') return { enabled: true, actions: ALL_ACTIONS, tools: DEFAULT_TOOL_CATALOG }
      if (path === 'clients') return { items: [readOnlyClient] }
      return { items: [], total: 0 }
    })

    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()

    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    await flushPromises()
    const drawer = document.querySelector('[data-testid="mcp-grant-drawer"]')
    drawer.querySelector('[data-testid="mcp-preset-custom"]').click()
    await flushPromises()
    drawer.querySelector('[data-testid="mcp-scope-selected"]').click()
    await flushPromises()
    expect(drawer.querySelector('[data-testid="mcp-reload"]')).toBeTruthy()
    expect(drawer.querySelector('[data-testid="mcp-grant-save"]').disabled).toBe(true)
    const agentOptions = [...drawer.querySelectorAll('.mcp-picker__option')]
    const syncingOption = agentOptions.find((el) => el.textContent.includes('Edge Syncing'))
    expect(syncingOption).toBeTruthy()
    expect(syncingOption.textContent).toMatch(/在线|Online/)

    // Close create drawer, open restrict drawer on client with agent_ids: []
    drawer.querySelector('.drawer__close').click()
    await flushPromises()
    await wrapper.get('[data-testid="mcp-restrict"]').trigger('click')
    await flushPromises()
    const restrictDrawer = document.querySelector('[data-testid="mcp-grant-drawer"]')
    restrictDrawer.querySelector('[data-testid="mcp-scope-selected"]').click()
    await flushPromises()
    fetchServicesPage.mockResolvedValue({ items: SAMPLE_SERVICES, total: 2 })
    restrictDrawer.querySelector('[data-testid="mcp-reload"]').click()
    await flushPromises()
    const agentPickerWrap = restrictDrawer.querySelector('[data-testid="mcp-agent_ids"]')
    expect(agentPickerWrap.querySelectorAll('.mcp-picker__option')).toHaveLength(2)
    expect(restrictDrawer.querySelector('[data-testid="mcp-grant-save"]').disabled).toBe(false)
  })

  it('loads all pages and blocks stale or empty selections without widening access', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    const pinned = { id: 'cli_pinned', name: 'Pinned', resource_scope: 'selected', service_ids: [2, 99], actions: ['read'] }
    fetchServicesPage.mockImplementation(async ({ page }) => ({ total: 2, items: [SAMPLE_SERVICES[page - 1]] }))
    admin.mockImplementation(async (path) => path === 'settings'
      ? { enabled: true, actions: ALL_ACTIONS }
      : { items: path === 'clients' ? [pinned] : [], total: 0 })
    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-restrict"]').trigger('click')
    await flushPromises()
    const save = document.querySelector('[data-testid="mcp-grant-save"]')
    const picker = document.querySelector('[data-testid="mcp-service_ids"]')
    expect(fetchServicesPage).toHaveBeenCalledTimes(2)
    expect(document.querySelector('[data-testid="mcp-scope-all"]').disabled).toBe(true)
    expect(picker.textContent).toContain('Minecraft')
    expect(save.disabled).toBe(true)
    document.querySelector('[data-testid="mcp-remove-stale"]').click()
    await flushPromises()
    expect(save.disabled).toBe(false)
    picker.querySelector('.mcp-picker__option input').click()
    await flushPromises()
    save.click()
    await flushPromises()
    expect(admin).not.toHaveBeenCalledWith('clients/cli_pinned', expect.objectContaining({ method: 'PATCH' }))
  })

  it('blocks expanding scope in restrict mode and validates audit filters', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    const existing = {
      id: 'cli_narrow',
      name: 'Narrow Client',
      issuer_id: 'admin',
      actions: ['read'],
      effective_actions: ['read'],
      service_ids: [1],
      resource_scope: 'selected',
      agent_ids: ['local'],
      domains: ['media.example.com'],
      ports: [],
      destinations: ['127.0.0.1:8096'],
      requests_per_minute: 60,
      max_diagnostics: 2
    }
    admin.mockImplementation(async (path) => {
      if (path === 'settings') return { enabled: true, actions: ALL_ACTIONS, tools: DEFAULT_TOOL_CATALOG }
      if (path === 'clients') return { items: [existing] }
      return { items: SAMPLE_AUDIT, total: 1 }
    })

    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()

    // Open restrict drawer and try increasing RPM above 60
    await wrapper.get('[data-testid="mcp-restrict"]').trigger('click')
    await flushPromises()
    const rpmInput = document.querySelector('[data-testid="mcp-rpm"] input')
    rpmInput.value = '120'
    rpmInput.dispatchEvent(new Event('input'))
    document.querySelector('[data-testid="mcp-grant-save"]').click()
    await flushPromises()
    expect(admin).not.toHaveBeenCalledWith('clients/cli_narrow', expect.objectContaining({ method: 'PATCH' }))
    expect(document.querySelector('[data-testid="mcp-grant-drawer"]').textContent).toContain('不能扩大')

    // Close drawer and test audit filter validation for invalid service_id on both submit and quick time preset
    document.querySelector('[data-testid="mcp-grant-drawer"] .drawer__close').click()
    await flushPromises()
    await wrapper.get('[data-testid="mcp-audit-toggle"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="mcp-audit-filter-toggle"]').trigger('click')
    const auditCallsBefore = admin.mock.calls.filter(([p]) => p === 'audit').length
    const svcFilter = wrapper.get('[data-testid="mcp-query-service_id"] input')
    await svcFilter.setValue('abc')
    await wrapper.get('[data-testid="mcp-audit-search"]').trigger('submit')
    await flushPromises()
    expect(admin.mock.calls.filter(([p]) => p === 'audit').length).toBe(auditCallsBefore)

    // Quick time preset must also run validateFilters() and NOT bypass with invalid service_id
    await wrapper.get('[data-testid="mcp-audit-time-presets"] [data-value="h24"]').trigger('click')
    await flushPromises()
    expect(admin.mock.calls.filter(([p]) => p === 'audit').length).toBe(auditCallsBefore)

    // Test quick time preset triggers search with ISO `from` when filters are valid
    await svcFilter.setValue('')
    await wrapper.get('[data-testid="mcp-audit-time-presets"] [data-value="h24"]').trigger('click')
    await flushPromises()
    const lastAuditCall = admin.mock.calls.filter(([p]) => p === 'audit').at(-1)
    expect(lastAuditCall[1].params.from).toBeTruthy()
    expect(wrapper.get('[data-testid="mcp-audit-time-presets"] [data-value="h24"]').attributes('aria-checked')).toBe('true')

    // Jumping from client card's Audit button resets params and syncs timePreset back to 'all'
    await wrapper.get('[data-testid="mcp-clients-toggle"]').trigger('click')
    await wrapper.get('[data-testid="mcp-client-audit"]').trigger('click')
    await flushPromises()
    const clientAuditCall = admin.mock.calls.filter(([p]) => p === 'audit').at(-1)
    expect(clientAuditCall[1].params.client_id).toBe('cli_narrow')
    expect(clientAuditCall[1].params.from).toBeUndefined()
    expect(wrapper.get('[data-testid="mcp-audit-time-presets"] [data-value="all"]').attributes('aria-checked')).toBe('true')
  })

  it('serves 23 tools, seeded clients, and paginated/filtered audit from devMocks', async () => {
    const { mcpAdmin: mockAdmin } = await import('../../api/devMocks/areas/mcp.js')
    const settings = await mockAdmin('settings')
    expect(settings.tools).toHaveLength(23)
    expect(DEFAULT_TOOL_CATALOG).toHaveLength(23)
    expect(settings.tools.map((tool) => tool.name)).toEqual(
      expect.arrayContaining([
        'alert_channels_list',
        'alerts_list',
        'nodes_list',
        'certificates_list',
        'telegram_bots_list',
        'telegram_bot_test'
      ])
    )
    const botTestTool = settings.tools.find((tool) => tool.name === 'telegram_bot_test')
    expect(botTestTool).toMatchObject({ action: 'diagnose', write: false, network: true })

    const clientList = await mockAdmin('clients')
    expect(clientList.items.length).toBeGreaterThanOrEqual(3)

    const byReceipt = await mockAdmin('audit', { params: { operation_id: 'rcpt_9f2a1c04', page: 1, page_size: 20 } })
    expect(byReceipt.total).toBe(1)
    expect(byReceipt.items[0].tool).toBe('service_update')

    const byPermissionDenied = await mockAdmin('audit', { params: { status: 'permission_denied', page: 1, page_size: 20 } })
    expect(byPermissionDenied.total).toBeGreaterThanOrEqual(1)
    expect(byPermissionDenied.items[0].decision).toBe('denied')

    const page1 = await mockAdmin('audit', { params: { page: 1, page_size: 2 } })
    expect(page1.items).toHaveLength(2)
    expect(page1.total).toBeGreaterThan(2)
  })

  it('uses only an explicit MCP bearer for discovery, with no cookies or redirects', async () => {
    const fetch = vi.fn(async (_, options) => {
      const { id } = JSON.parse(options.body)
      return { ok: true, json: async () => ({ id, result: id === 1 ? { protocolVersion: '2025-11-25' } : { tools: [{ name: 'service_get' }] } }) }
    })
    vi.stubGlobal('fetch', fetch)
    const result = await checkMcp('example')
    expect(result.tools).toEqual(['service_get'])
    expect(fetch).toHaveBeenCalledTimes(3)
    for (const [url, options] of fetch.mock.calls) {
      expect(url).toBe('/mcp')
      expect(options).toMatchObject({ credentials: 'omit', redirect: 'error', headers: { Authorization: 'Bearer example' } })
    }
  })
})

describe('SettingsMCP en-US zeroLeak', () => {
  useEnglishLocale()

  it('renders MCP center, grant builder, issued modal and audit drawer without any leaked Chinese in en-US', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    admin.mockImplementation(async (path, options) => {
      if (path === 'settings') return { enabled: true, actions: ALL_ACTIONS, tools: DEFAULT_TOOL_CATALOG }
      if (path === 'clients' && options?.method === 'POST') {
        return {
          token: 'test-token-en',
          client: { ...options.data, id: 'cli_en', effective_actions: options.data.actions }
        }
      }
      if (path === 'clients') {
        return {
          items: [
            {
              id: 'cli_demo',
              name: 'Claude Ops',
              issuer_id: 'admin',
              actions: ['read', 'diagnose'],
              effective_actions: ['read', 'diagnose'],
              service_ids: [1],
              resource_scope: 'selected',
              agent_ids: ['local'],
              domains: ['media.example.com'],
              ports: [],
              destinations: ['127.0.0.1:8096'],
              requests_per_minute: 60,
              max_diagnostics: 2
            }
          ]
        }
      }
      return { items: SAMPLE_AUDIT, total: 1 }
    })

    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    // Open Audit detail drawer and check zeroLeak
    await wrapper.get('[data-testid="mcp-audit-toggle"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="mcp-audit-inspect"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(document.body)).toEqual([])

    // Close audit drawer, open Grant drawer and check zeroLeak
    document.querySelector('[data-testid="mcp-audit-detail-drawer"] .drawer__close').click()
    await flushPromises()
    await wrapper.get('[data-testid="mcp-clients-toggle"]').trigger('click')
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(document.body)).toEqual([])

    // Submit grant to open Issued modal and check zeroLeak
    const nameInput = document.querySelector('[data-testid="mcp-name"] input')
    nameInput.value = 'En Bot'
    nameInput.dispatchEvent(new Event('input'))
    document.querySelector('[data-testid="mcp-grant-save"]').click()
    await flushPromises()
    expect(collectLeakedChinese(document.body)).toEqual([])
  })
})
