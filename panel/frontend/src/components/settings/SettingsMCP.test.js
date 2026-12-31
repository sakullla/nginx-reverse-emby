// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import SettingsMCP from './SettingsMCP.vue'
import * as clipboard from '../../utils/clipboard'
import { tools as DEFAULT_TOOL_CATALOG } from '../../api/devMocks/areas/mcp'
import {
  AUDIT_ADMIN_ACTION_KEYS,
  AUDIT_STATUS_KEYS,
  OPS_ACTIONS,
  WIZARD_CLIENTS,
  auditStatusTone,
  buildClientConfig,
  buildEnvExportCommand,
  checkMcp,
  grantDraft,
  grantInput,
  isGrantNarrowing,
  mcpTemplate,
  toolCatalogList,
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

async function discardGrant() {
  document.querySelector('[data-testid="mcp-grant-drawer"] .drawer__close').click()
  await flushPromises()
  document.querySelector('[data-test="mcp-unsaved-confirm"] [data-test="confirm-dialog-confirm"]').click()
  await flushPromises()
  expect(document.querySelector('[data-testid="mcp-grant-drawer"]')).toBeNull()
}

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
    expect(wrapper.find('[data-testid="mcp-manage"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="mcp-enable"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('*')
    expect(admin).not.toHaveBeenCalledWith('settings', expect.objectContaining({ method: 'PUT' }))
    expect(wrapper.get('[data-testid="mcp-add"]').element.disabled).toBe(false)
  })

  it('starts a separate, read-only seven-day grant for an expired client without changing old credentials', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    const expired = {
      id: 'expired-api', name: 'Media stats', resource_scope: 'selected',
      actions: ['read', 'preview', 'update'], effective_actions: [], service_ids: [2], agent_ids: ['edge-1'],
      requests_per_minute: 15, max_diagnostics: 1, expires_at: '2025-01-01T00:00:00Z'
    }
    const revoked = { ...expired, id: 'revoked-api', revoked_at: '2025-01-01T00:00:00Z' }
    const writes = []
    admin.mockImplementation(async (path, options) => {
      if (options?.method) {
        writes.push([path, options])
        return { token: 'only-shown-on-demand' }
      }
      if (path === 'settings') return { enabled: true, actions: ALL_ACTIONS }
      return { items: [expired, revoked] }
    })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-toggle-inactive"]').trigger('click')
    expect(wrapper.findAll('[data-testid="mcp-reissue"]')).toHaveLength(1)
    await wrapper.get('[data-testid="mcp-reissue"]').trigger('click')
    await flushPromises()
    expect(document.querySelector('[data-testid="mcp-reissue-note"]').textContent).toContain('Media stats')
    expect(writes).toHaveLength(0)
    document.querySelector('[data-testid="mcp-grant-save"]').click()
    await flushPromises()
    expect(writes).toHaveLength(1)
    const [path, { method, data }] = writes[0]
    expect([path, method]).toEqual(['clients', 'POST'])
    expect(data).toMatchObject({
      name: 'Media stats', actions: ['read'], resource_scope: 'selected', service_ids: [2], agent_ids: ['edge-1'],
      requests_per_minute: 15, max_diagnostics: 1
    })
    expect(Math.abs(Date.parse(data.expires_at) - Date.now() - 7 * 86400000)).toBeLessThan(61000)
    expect(data).not.toHaveProperty('id')
    expect(expired.actions).toEqual(['read', 'preview', 'update'])
    expect(document.body.textContent).not.toContain('only-shown-on-demand')
    const copy = vi.spyOn(clipboard, 'copyText').mockResolvedValue({ ok: false, error: 'Permission denied' })
    for (const id of ['mcp-copy-token', 'mcp-copy-env']) {
      const button = document.querySelector('[data-testid="' + id + '"]')
      button.focus()
      button.click()
      await flushPromises()
      expect(document.querySelector('.copy-button__manual')).toBeNull()
      expect(document.body.textContent).not.toContain('only-shown-on-demand')
    }
    expect(copy).toHaveBeenCalledTimes(2)
    copy.mockRestore()
    document.querySelector('[data-testid="mcp-toggle-token"]').click()
    await flushPromises()
    expect(document.body.textContent).toContain('only-shown-on-demand')
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
    document.dispatchEvent(new Event('visibilitychange'))
    hidden.mockRestore()
    await flushPromises()
    expect(document.body.textContent).not.toContain('only-shown-on-demand')
  })

  it('clears client details and a just-issued token if the refresh loses permission', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    let signed = false
    admin.mockImplementation(async (path, options) => {
      if (options?.method) {
        signed = true
        return { token: 'newly-issued' }
      }
      if (signed) throw Object.assign(new Error('denied'), { response: { status: 403 } })
      if (path === 'settings') return { enabled: true, actions: ['read'] }
      return { items: [{ id: 'cli_a', name: 'Private client', resource_scope: 'all', actions: ['read'] }] }
    })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    expect(wrapper.text()).toContain('Private client')
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    await flushPromises()
    document.querySelector('[data-testid="mcp-grant-save"]').click()
    await flushPromises()
    expect(signed).toBe(true)
    expect(document.body.textContent).not.toContain('Private client')
    expect(document.querySelector('[data-testid="mcp-issued"]')).toBeNull()
    expect(wrapper.find('[data-testid="mcp-add"]').exists()).toBe(false)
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
      const { id, method } = JSON.parse(options.body)
      if (method === 'server/discover') {
        return { ok: true, json: async () => ({ jsonrpc: '2.0', id, error: { code: -32601 } }) }
      }
      return {
        ok: true,
        json: async () => ({
          jsonrpc: '2.0',
          id,
          result: method === 'initialize'
            ? { protocolVersion: '2025-11-25' }
            : { tools: [{ name: 'services' }, { name: 'notifications', inputSchema: { properties: { operation: { enum: ['alerts'] } } } }] }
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
    expect(verifyText).toContain('notifications')
    expect(verifyText).toContain('operation = alerts')
    expect(verifyText).not.toContain('channels')
    expect(fetchMock.mock.calls.map(([, options]) => JSON.parse(options.body).method))
      .toEqual(['server/discover', 'initialize', 'notifications/initialized', 'tools/list'])

    document.querySelector('[data-testid="mcp-forget"]').click()
    await flushPromises()
    expect(document.body.textContent).not.toContain('fake-value-for-this-test')

    await wrapper.get('[data-testid="mcp-client-details"]').trigger('click')
    await wrapper.get('[data-testid="mcp-revoke"]').trigger('click')
    await flushPromises()
    expect(client.revoked_at).toBeUndefined()
    document.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(client.revoked_at).toBeTruthy()
    expect(wrapper.find('[data-testid="mcp-revoke"]').exists()).toBe(false)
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
    expect(document.activeElement).toBe(wrapper.get('[data-testid="mcp-template"]').element)
    expect(window.getSelection().toString()).toEqual(wrapper.get('[data-testid="mcp-template"]').text())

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
    expect(wrapper.find('[data-testid="mcp-template"]').exists()).toBe(false)
    expect(wrapper.findAll('.catalog-item')).toHaveLength(8)
    expect(wrapper.findAll('details.catalog-item[open]')).toHaveLength(0)
    expect(wrapper.find('[data-testid="mcp-prompt-inspectNotifications"]').exists()).toBe(true)
    const item = id => wrapper.find('[data-testid="mcp-' + id + '"]')
    const notifications = item('tool-notifications')
    await notifications.get('summary').trigger('click')
    expect(notifications.element.open).toBe(true)
    expect(item('operation-notifications-alerts').exists()).toBe(true)
    expect(item('operation-notifications-channels').exists()).toBe(true)
    expect(item('operation-notifications-bots').exists()).toBe(true)
    expect(item('operation-diagnose-telegram').exists()).toBe(true)
    expect(item('operation-infrastructure-certificates').exists()).toBe(true)
    expect(item('operation-apply-service_update').exists()).toBe(true)
    expect(item('operation-apply-telegram_bot_sync').exists()).toBe(false)
    const catalogSearch = wrapper.get('[data-testid="mcp-catalog-search"] input')
    await item('prompt-toggle').trigger('click')
    expect(item('prompt-toggle').attributes('aria-expanded')).toBe('true')
    await catalogSearch.setValue('配置变更')
    expect(item('prompt-toggle').attributes('aria-expanded')).toBe('false')
    expect(item('tool-apply').exists()).toBe(true)
    expect(item('tool-ops_overview').exists()).toBe(false)
    await catalogSearch.setValue('telegram')
    expect(item('operation-notifications-bots').exists()).toBe(true)
    expect(item('operation-diagnose-telegram').exists()).toBe(true)
    expect(item('operation-notifications-alerts').exists()).toBe(false)
    expect(item('tool-diagnose').element.open).toBe(true)
    await catalogSearch.setValue('certificates')
    await wrapper.get('[data-testid="mcp-clients-toggle"]').trigger('click')
    await wrapper.get('[data-testid="mcp-catalog-toggle"]').trigger('click')
    expect(catalogSearch.element.value).toBe('certificates')
    await wrapper.get('[data-testid="mcp-clients-toggle"]').trigger('click')
    expect(item('operation-infrastructure-certificates').exists()).toBe(true)
    expect(item('tool-notifications').exists()).toBe(false)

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

  it('traces a receipt from a service change and retries the requested results page without disclosing credentials', async () => {
    permission.mockReturnValue(true)
    let failNextPage = true
    admin.mockImplementation(async (path, options) => {
      if (path === 'settings') return { enabled: true, actions: ['read'] }
      if (path === 'clients') return { items: [] }
      if (options.params.page === 2 && failNextPage) {
        failNextPage = false
        throw new Error('failed to load')
      }
      return { items: [{ ...SAMPLE_AUDIT[0], before: 'token=example-only', after: 'nre_mcp_test-value' }], total: 42 }
    })
    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()
    const control = id => wrapper.get('[data-testid="mcp-' + id + '"]')
    await control('audit-toggle').trigger('click')
    await flushPromises()
    await control('audit-filter-toggle').trigger('click')
    await control('query-service_id').get('input').setValue('1')
    await control('audit-filter-toggle').trigger('click')
    await flushPromises()
    await control('audit-inspect').trigger('click')
    await flushPromises()
    const drawer = document.querySelector('[data-testid="mcp-audit-detail-drawer"]')
    expect(drawer.textContent).not.toContain('example-only')
    expect(drawer.textContent).not.toContain('nre_mcp_test-value')
    drawer.querySelector('[data-testid="mcp-trace-sourceReceiptId"]').click()
    await flushPromises()
    const params = { operation_id: 'rcpt_plan_789', page: 1, page_size: 20 }
    expect(admin).toHaveBeenLastCalledWith('audit', { params })
    await control('audit-next-page').trigger('click')
    await flushPromises()
    await control('audit-retry').trigger('click')
    await flushPromises()
    expect(admin).toHaveBeenLastCalledWith('audit', { params: { ...params, page: 2 } })
    await control('clear-operation_id').trigger('click')
    expect(admin).toHaveBeenLastCalledWith('audit', { params: { page: 1, page_size: 20 } })
  })

  it('preserves a partial resource selection during retry and reviews it without signing or losing the draft', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    fetchServicesPage.mockRejectedValueOnce(new Error('Service list unavailable'))
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: ALL_ACTIONS } : { items: [] })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    await flushPromises()
    const get = id => document.querySelector('[data-testid="mcp-' + id + '"]')
    get('scope-selected').click()
    await flushPromises()
    get('agent_ids').querySelector('.mcp-picker__option').click()
    await flushPromises()
    expect(get('grant-save').disabled).toBe(true)
    get('reload').click()
    await flushPromises()
    expect(fetchServicesPage).toHaveBeenCalledTimes(2)
    expect(fetchAgentOptions).toHaveBeenCalledTimes(1)
    expect(get('agent_ids').querySelector('.mcp-picker__option input').checked).toBe(true)
    expect(get('grant-review').textContent).toContain('节点 1')
    get('grant-review').querySelectorAll('button')[2].click()
    expect(document.activeElement.closest('[data-testid="mcp-expiry-presets"]')).toBeTruthy()
    get('expiry-presets').querySelector('[data-value="d7"]').click()
    await flushPromises()
    expect(get('grant-review').textContent).toContain('7 天')
    expect(get('expiry-time').textContent).toContain(Intl.DateTimeFormat().resolvedOptions().timeZone)
    get('grant-cancel').click()
    await flushPromises()
    document.querySelector('[data-test="mcp-unsaved-confirm"] [data-test="confirm-dialog-cancel"]').click()
    await flushPromises()
    expect(get('agent_ids').querySelector('.mcp-picker__option input').checked).toBe(true)
    await discardGrant()
    expect(admin.mock.calls.every(([, options]) => !options?.method)).toBe(true)
  })

  it('opens structured audit detail drawer even when MCP global switch is disabled', async () => {
    permission.mockReturnValue(true)
    admin.mockImplementation(async (path) => {
      if (path === 'settings') return { enabled: false, actions: ALL_ACTIONS, tools: DEFAULT_TOOL_CATALOG }
      if (path === 'clients') return { items: [{ id: 'cli_demo', name: 'Claude Ops', actions: ['read'], effective_actions: [] }] }
      if (path === 'audit') return { items: [{ ...SAMPLE_AUDIT[0], fields: 'agent_id, entry_agent_id, service_agent_id, strategy' }], total: 1 }
      return { items: [], total: 0 }
    })

    wrapper = mount(SettingsMCP, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()

    expect(wrapper.find('[data-testid="mcp-add"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="mcp-enable"]').element.disabled).toBe(false)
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
    expect(drawer.textContent).toContain('入口节点')
    expect(drawer.textContent).toContain('服务侧节点')
    expect(drawer.textContent).not.toContain('agent_id')
    expect(fetchAgentOptions).not.toHaveBeenCalled()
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
    await discardGrant()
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
    await wrapper.get('[data-testid="mcp-client-details"]').trigger('click')
    await wrapper.get('[data-testid="mcp-client-audit"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-audit-inspect"]').text()).toContain('service_update')
    finish({ items: [{ tool: 'other_tool', client_id: 'cli_other' }], total: 1 })
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-audit-inspect"]').text()).toContain('service_update')
    expect(wrapper.text()).not.toContain('other_tool')
  })

  it('filters by live write access and expiry without including revoked credentials, then confirms server-wide pause', async () => {
    permission.mockReturnValue(true)
    const upcoming = new Date(Date.now() + 2 * 86400000).toISOString()
    const items = [
      { id: 'one', name: 'Client', effective_actions: ['read', 'update'], expires_at: upcoming },
      { id: 'two', name: 'Client', effective_actions: ['read', 'diagnose'], expires_at: null },
      { id: 'old', name: 'Old', effective_actions: ['delete'], expires_at: upcoming, revoked_at: '2026-01-01T00:00:00Z' },
      { id: 'gone', name: 'Gone', effective_actions: ['delete'], expires_at: null, revoked_at: '2026-01-01T00:00:00Z' }
    ]
    let enabled = true
    admin.mockImplementation(async (path, options) => {
      if (path === 'settings') {
        if (options?.method === 'PUT') enabled = options.data.enabled
        return { enabled, actions: ALL_ACTIONS }
      }
      return { items }
    })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    const filter = id => wrapper.get('[data-testid="mcp-client-filters"] [data-filter="' + id + '"]')
    const ids = () => wrapper.findAll('[data-testid="mcp-client-details"] code').map(row => row.text())
    await filter('writing').trigger('click')
    expect(ids()).toEqual(['one'])
    await filter('expiring').trigger('click')
    expect(ids()).toEqual(['one'])
    await filter('unlimited').trigger('click')
    expect(ids()).toEqual(['two'])
    const requestPause = async () => {
      await wrapper.get('[data-testid="mcp-manage"] button').trigger('click')
      document.querySelector('[data-testid="base-action-menu-item-pause"]').click()
      await flushPromises()
    }
    await requestPause()
    expect(document.querySelector('[data-test="confirm-dialog"]').textContent).toContain('2')
    document.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await flushPromises()
    expect(enabled).toBe(true)
    expect(admin).not.toHaveBeenCalledWith('settings', expect.objectContaining({ method: 'PUT' }))
    await requestPause()
    document.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(enabled).toBe(false)
    expect(filter('writing').element.disabled).toBe(true)
    expect(ids()).toEqual(['one', 'two'])
    expect(wrapper.find('[data-testid="mcp-add"]').exists()).toBe(false)
    await wrapper.get('[data-testid="mcp-enable"]').trigger('click')
    expect(enabled).toBe(false)
    expect(document.querySelector('[data-test="confirm-dialog"]').textContent).toContain('2')
    document.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(enabled).toBe(true)
    expect(wrapper.get('[data-testid="mcp-add"]').element.disabled).toBe(false)
  })

  it('keeps long service grants navigable and retries failed node labels without editing the client', async () => {
    permission.mockReturnValue(true)
    const client = {
      id: 'pinned', name: 'Audit', resource_scope: 'selected', agent_ids: ['edge-1'],
      service_ids: Array.from({ length: 18 }, (_, i) => i + 1)
    }
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: ['read'] } : { items: [client] })
    fetchAgentOptions.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ items: [SAMPLE_AGENTS[1]] })
    wrapper = mount(SettingsMCP)
    await flushPromises()
    await wrapper.get('[data-testid="mcp-client-details"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('a[href="/services/18"]').exists()).toBe(false)
    await wrapper.get('[data-testid="mcp-client-service-toggle"]').trigger('click')
    expect(wrapper.get('a[href="/services/18"]').attributes('target')).toBe('_blank')
    expect(wrapper.text()).not.toContain('edge-1')
    await wrapper.get('[data-testid="mcp-node-retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('.client-node bdi').text()).toBe('HK Edge')
    expect(fetchServicesPage).not.toHaveBeenCalled()
    expect(admin.mock.calls.every(([, options]) => !options?.method)).toBe(true)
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
    expect(wrapper.get('[data-testid="mcp-client-details"] bdi').text()).toBe('Client 4')
    await search.setValue('client-2')
    expect(wrapper.get('[data-testid="mcp-client-details"] bdi').text()).toBe('Client 2')
    await wrapper.get('[data-testid="mcp-client-details"]').trigger('click')
    expect(wrapper.get('[data-testid="mcp-restrict"]').exists()).toBe(true)
    await vi.advanceTimersByTimeAsync(16000)
    expect(wrapper.text()).toContain('已到期')
    expect(wrapper.find('[data-testid="mcp-restrict"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="mcp-revoke"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="mcp-client-audit"]').exists()).toBe(true)
  })

  it('keeps inactive clients searchable while requiring confirmation to rotate an active credential', async () => {
    permission.mockReturnValue(true)
    const items = Array.from({ length: 7 }, (_, index) => ({
      id: 'client-' + index, name: 'Client ' + index, resource_scope: 'all',
      effective_actions: ['read'], revoked_at: index ? '2026-01-01T00:00:00Z' : null
    }))
    admin.mockImplementation(async path => {
      if (path === 'settings') return { enabled: true, actions: ['read'] }
      if (path === 'clients') return { items }
      return { token: 'one-time-example' }
    })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    const count = () => wrapper.findAll('[data-testid="mcp-client-details"]').length
    expect(count()).toBe(1)
    await wrapper.get('[data-testid="mcp-toggle-inactive"]').trigger('click')
    expect(count()).toBe(7)
    await wrapper.get('[data-testid="mcp-toggle-inactive"]').trigger('click')
    const search = wrapper.get('[data-testid="mcp-client-search"] input')
    await search.setValue('client-3')
    await wrapper.get('[data-testid="mcp-client-details"]').trigger('click')
    expect(wrapper.find('[data-testid="mcp-rotate"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="mcp-client-audit"]').exists()).toBe(true)
    await search.setValue('')
    await wrapper.get('[data-testid="mcp-client-details"]').trigger('click')
    const rotate = wrapper.get('[data-testid="mcp-rotate"]')
    await rotate.trigger('click')
    document.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await flushPromises()
    expect(admin).not.toHaveBeenCalledWith('clients/client-0/rotate', expect.anything())
    await rotate.trigger('click')
    document.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(admin).toHaveBeenCalledWith('clients/client-0/rotate', { method: 'POST' })
    expect(document.querySelector('[data-testid="mcp-issued"]')).toBeTruthy()
    expect(document.body.textContent).not.toContain('one-time-example')
  })

  it('applies advanced filters on collapse and lets duplicate or historical clients be identified precisely', async () => {
    permission.mockReturnValue(true)
    const items = [{ id: 'alpha', name: 'Bot' }, { id: 'beta', name: 'Bot' }, { id: 'gamma', name: 'Assistant' }]
    admin.mockImplementation(async path => path === 'settings'
      ? { enabled: true, actions: ['read'] }
      : { items: path === 'clients' ? items : [] })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    const control = id => wrapper.get('[data-testid="mcp-' + id + '"]')
    await control('audit-toggle').trigger('click')
    await flushPromises()
    await control('query-client_id-select').get('button').trigger('click')
    await flushPromises()
    const option = value => document.querySelector('[role="option"][data-value="' + value + '"]')
    expect(option('beta').textContent).toContain('Bot · beta')
    expect(option('gamma').textContent.trim()).toBe('Assistant')
    option('__manual__').click()
    await flushPromises()
    expect(control('audit-filter-toggle').attributes('aria-expanded')).toBe('true')
    await control('query-client_id').get('input').setValue('former')
    await control('query-operation_id').get('input').setValue('rcpt_test')
    await control('query-service_id').get('input').setValue('bad')
    await control('audit-filter-toggle').trigger('click')
    expect(control('audit-filter-toggle').attributes('aria-expanded')).toBe('true')
    await control('query-service_id').get('input').setValue('1')
    await control('audit-filter-toggle').trigger('click')
    await flushPromises()
    expect(control('audit-filter-toggle').attributes('aria-expanded')).toBe('false')
    expect(control('query-client_id-select').text()).toContain('former')
    expect(admin).toHaveBeenLastCalledWith('audit', { params: {
      client_id: 'former', operation_id: 'rcpt_test', service_id: '1', page: 1, page_size: 20
    } })
    await control('audit-reset').trigger('click')
    await flushPromises()
    expect(admin).toHaveBeenLastCalledWith('audit', { params: { page: 1, page_size: 20 } })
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
    expect(auditStatusTone('permission_denied')).toBe('warning')
    expect(auditStatusTone('running')).toBe('info')
    expect(auditStatusTone('revoked')).toBe('neutral')
    expect(auditStatusTone('failed')).toBe('danger')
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
    expect(wrapper.find('[data-testid="mcp-check"]').exists()).toBe(false)
    await wrapper.get('[data-testid="mcp-connect-toggle"]').trigger('click')
    await wrapper.get('[data-testid="mcp-check"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-connect-wizard"]').text()).toContain('401')

    await wrapper.get('[data-testid="mcp-check"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-connect-wizard"]').text()).toContain('403')

    await wrapper.get('[data-testid="mcp-check"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-connect-wizard"]').text()).toContain('404')

    await wrapper.get('[data-testid="mcp-check"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-connect-wizard"]').text()).toMatch(/网络|Network/)

    await wrapper.get('[data-testid="mcp-check"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-connect-wizard"]').text()).toMatch(/10 秒|10s/)

    // Verify 10-second timer abort triggers timeout diagnostic
    vi.useFakeTimers()
    try {
      vi.stubGlobal('fetch', vi.fn((_, opts) => new Promise((_, reject) => {
        opts.signal.addEventListener('abort', () => reject(Object.assign(new Error('Aborted'), { name: 'AbortError' })))
      })))
      await wrapper.get('[data-testid="mcp-check"]').trigger('click')
      await vi.advanceTimersByTimeAsync(10000)
      await flushPromises()
      expect(wrapper.get('[data-testid="mcp-connect-wizard"]').text()).toMatch(/10 秒|10s/)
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
    await discardGrant()
    await wrapper.get('[data-testid="mcp-client-details"]').trigger('click')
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

  it('resolves only expanded client node grants and ignores stale responses and missing names', async () => {
    permission.mockReturnValue(true)
    const ids = ['node-A', 'node-B', 'removed-node', 'unnamed-node', 'local']
    const client = { id: 'demo', name: 'Read', resource_scope: 'selected', actions: ['read'], agent_ids: ids }
    admin.mockImplementation(async path => path === 'settings'
      ? { enabled: true, actions: ['read'] }
      : { items: path === 'clients' ? [client] : [] })
    let resolveOld
    fetchAgentOptions.mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve }))
      .mockResolvedValueOnce({ items: [
        { id: ids[1], name: 'Relay', host: 'relay2.test' },
        { id: ids[0], name: 'Relay', host: 'relay1.test' },
        { id: ids[3], name: ids[3] },
        { id: 'local', name: 'local', mode: 'local' }
      ] })
      .mockRejectedValueOnce(new Error('nodes unavailable'))
    wrapper = mount(SettingsMCP)
    await flushPromises()
    const details = wrapper.get('[data-testid="mcp-client-details"]')
    expect(fetchAgentOptions).not.toHaveBeenCalled()
    await details.trigger('click')
    expect(fetchAgentOptions).toHaveBeenCalledWith({ ids, pageSize: ids.length })
    await details.trigger('click')
    await details.trigger('click')
    await flushPromises()
    resolveOld({ items: [{ id: ids[0], name: 'Old' }] })
    await flushPromises()
    const names = () => wrapper.findAll('.client-node bdi').map(item => item.text())
    expect(names()).toEqual(['Relay (relay1.test)', 'Relay (relay2.test)', '节点名称不可用', '节点名称不可用', '本机节点'])
    for (const id of ids) expect(wrapper.get('.client-details').text()).not.toContain(id)
    expect(fetchServicesPage).not.toHaveBeenCalled()
    await details.trigger('click')
    await details.trigger('click')
    await flushPromises()
    expect(names()).toEqual(ids.map(id => id === 'local' ? '本机节点' : '节点名称不可用'))
  })

  it('uses service node names for unnamed options and missing hops without exposing raw or shortened IDs', async () => {
    permission.mockReturnValue(true)
    const entry = 'abcdef1234567890abcdef'
    const relay = 'relay-id'
    const hidden = 'missing-id'
    const service = {
      id: 1, name: 'Media', entry_agent_id: entry, service_agent_id: relay,
      nodes: [{ agent_id: entry, name: 'Main gate' }, { agent_id: relay, name: 'Backup gate' }, { agent_id: hidden }, { agent_id: 'local', name: 'local' }]
    }
    fetchServicesPage.mockResolvedValue({ items: [service], total: 1 })
    fetchAgentOptions.mockResolvedValue({ items: [
      { id: entry, name: entry, host: entry },
      { id: relay, name: ' ' },
      { id: 'local', mode: 'local', name: 'local' }
    ], total: 3 })
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: ['read'] } : { items: [] })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    const get = id => document.querySelector('[data-testid="mcp-' + id + '"]')
    get('scope-selected').click()
    await flushPromises()
    expect(get('service_ids').textContent).toContain('Main gate、Backup gate、节点名称不可用、本机节点')
    expect(get('agent_ids').textContent).toContain('本机节点')
    const option = get('agent_ids').querySelector('.mcp-picker__title')
    expect(option.textContent).toBe('Main gate')
    expect(option.title).toBe('Main gate')
    get('service_ids').querySelector('input[value="1"]').click()
    get('agent_ids').querySelector('input[value="' + entry + '"]').click()
    await flushPromises()
    const text = get('grant-drawer').textContent
    expect(text).toContain('还需 3 个节点（Backup gate、节点名称不可用、本机节点）')
    for (const id of [entry, 'abcdef…bcdef', relay, hidden, 'local']) expect(text).not.toContain(id)
    expect(get('include-nodes')).toBeNull()
  })

  it('deduplicates addresses, resolves node names and keeps paginated selections across service and node tabs', async () => {
    permission.mockReturnValue(true)
    const nodes = Array.from({ length: 11 }, (_, i) => ({
      id: (100 + i).toString().padStart(32, 'a'),
      name: 'Region ' + i,
      online: true,
      host: 'edge-' + i + '.regional.example.test'
    }))
    const services = Array.from({ length: 32 }, (_, i) => ({
      id: i + 1,
      name: 'media-' + i + '.example.test:443',
      entry: { frontend_url: 'https://media-' + i + '.example.test:443/' },
      entry_agent_id: nodes[i % nodes.length].id
    }))
    services[1] = {
      id: 2,
      name: 'Game relay',
      entry: { protocol: 'tcp_udp', listen_port: 26001, listen_port_end: 26003 },
      entry_agent_id: nodes[1].id
    }
    fetchServicesPage.mockResolvedValue({ items: services, total: services.length })
    fetchAgentOptions.mockResolvedValue({ items: nodes, total: nodes.length })
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: ['read'] } : { items: [] })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    const get = id => document.querySelector('[data-testid="mcp-' + id + '"]')
    const click = async element => {
      element.click()
      await flushPromises()
    }
    await click(get('scope-selected'))
    const serviceList = get('service_ids')
    const nodeList = get('agent_ids')
    const options = () => [...serviceList.querySelectorAll('.mcp-picker__option')]
    expect(options()).toHaveLength(6)
    expect(options()[0].textContent.match(/media-0\.example\.test:443/g)).toHaveLength(1)
    expect(options()[0].textContent).toContain('HTTPS · Region 0')
    expect(options()[1].textContent).toContain('TCP+UDP :26001-26003')
    expect(serviceList.textContent).not.toContain(nodes[0].id)
    expect(nodeList.textContent).not.toContain(nodes[0].id)
    await click(options()[0])
    await click(serviceList.querySelector('[data-testid="mcp-picker-next-page"]'))
    await click(options()[1])
    await click(serviceList.querySelector('[data-testid="mcp-picker-selected"]'))
    expect(options().map(row => row.querySelector('input').value)).toEqual(['1', '8'])
    await click(options()[1])
    expect(options()).toHaveLength(1)
    await click(get('tab-agent_ids'))
    expect(get('tab-agent_ids').getAttribute('aria-selected')).toBe('true')
    expect(serviceList.closest('[role="tabpanel"]').style.display).toBe('none')
    const search = nodeList.querySelector('input[type="search"]')
    search.value = nodes[10].id
    search.dispatchEvent(new Event('input'))
    await flushPromises()
    expect(nodeList.querySelectorAll('.mcp-picker__option')).toHaveLength(1)
    expect(nodeList.textContent).toContain('Region 10')
    await click(nodeList.querySelector('.mcp-picker__option'))
    await click(get('grant-save'))
    expect(get('tab-agent_ids').getAttribute('aria-selected')).toBe('true')
    await click(get('include-nodes'))
    await click(get('grant-save'))
    expect(admin).toHaveBeenCalledWith('clients', expect.objectContaining({
      data: expect.objectContaining({ service_ids: [1], agent_ids: [nodes[10].id, nodes[0].id] })
    }))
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
    await wrapper.get('[data-testid="mcp-client-details"]').trigger('click')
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
    await wrapper.get('[data-testid="mcp-client-details"]').trigger('click')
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
    await discardGrant()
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

  it('offers only authorized entries and operations, requiring preview plus the corresponding permission for site-wide previews', () => {
    const visible = (...actions) => toolCatalogList({ tools: DEFAULT_TOOL_CATALOG, actions })
    const read = visible('read')
    expect(read.map(tool => tool.name)).toEqual(['ops_overview', 'services', 'infrastructure', 'notifications', 'operation_get'])
    expect(read.find(tool => tool.name === 'services').operations.map(op => op.name)).toEqual(['list', 'get', 'history'])
    expect(visible('logs').map(tool => tool.name)).toEqual(['services'])
    expect(visible('logs')[0].operations.map(op => op.name)).toEqual(['logs'])
    expect(visible('update').map(tool => tool.name)).toEqual(['apply', 'operation_get'])
    const preview = visible('preview').find(tool => tool.name === 'preview')
    expect(preview.operations).toHaveLength(9)
    expect(preview.operations.every(op => op.action === 'preview')).toBe(true)
    const grants = visible('read', 'preview', 'alert_send')
    expect(grants.find(tool => tool.name === 'preview').operations).toHaveLength(11)
    expect(grants.find(tool => tool.name === 'apply').operations.map(op => op.name)).toEqual(['alert_channel_test', 'alert_delivery_retry'])
    expect(visible('alert_send')).toEqual([])
    expect(visible('read', 'alert_send').some(tool => tool.name === 'apply')).toBe(false)
  })

  it('matches a client catalog to effective permissions, pinned services and node-only grants', async () => {
    permission.mockReturnValue(true)
    const actions = [...ALL_ACTIONS, ...OPS_ACTIONS]
    const settings = { enabled: true, actions, tools: DEFAULT_TOOL_CATALOG }
    const clients = [
      { id: 'cli_service', name: 'Media', resource_scope: 'selected', service_ids: [1], effective_actions: ['read', 'preview', 'diagnose', 'logs', 'update'] },
      { id: 'cli_node', name: 'Local', resource_scope: 'selected', agent_ids: ['local'], effective_actions: ALL_ACTIONS },
      { id: 'cli_all', name: 'Observer', resource_scope: 'all', effective_actions: ['read'] },
      { id: 'cli_none', name: 'Inactive', resource_scope: 'all', effective_actions: [] }
    ]
    admin.mockImplementation(async path => path === 'settings' ? settings : { items: clients })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-catalog-toggle"]').trigger('click')
    const select = async id => {
      await wrapper.get('[data-testid="mcp-catalog-client"] button').trigger('click')
      document.querySelector('[role="option"][data-value="' + id + '"]').click()
      await flushPromises()
    }
    const visible = id => wrapper.find('[data-testid="mcp-' + id + '"]').exists()
    expect(visible('operation-apply-node_retry')).toBe(true)
    await select('cli_service')
    expect(visible('operation-notifications-alerts')).toBe(true)
    expect(visible('operation-diagnose-service')).toBe(true)
    expect(visible('prompt-diagnoseBackend')).toBe(true)
    expect(visible('prompt-safeChange')).toBe(true)
    for (const id of ['notifications-bots', 'notifications-channels', 'notifications-mute', 'diagnose-telegram', 'preview-service_create', 'apply-node_retry']) {
      expect(visible('operation-' + id)).toBe(false)
    }
    expect(visible('prompt-inspectNotifications')).toBe(false)
    await select('cli_node')
    expect(visible('operation-preview-service_create')).toBe(true)
    expect(visible('operation-apply-service_create')).toBe(true)
    expect(visible('operation-notifications-bots')).toBe(false)
    await select('cli_all')
    expect(visible('operation-notifications-bots')).toBe(true)
    expect(visible('tool-diagnose')).toBe(false)
    expect(visible('tool-apply')).toBe(false)
    expect(visible('prompt-inspectNotifications')).toBe(false)
    await select('cli_none')
    expect(wrapper.findAll('.catalog-item')).toHaveLength(0)
    await select('')
    expect(wrapper.findAll('.catalog-item')).toHaveLength(8)

    const category = key => wrapper.get('[data-testid="mcp-catalog-categories"] [data-filter="' + key + '"]')
    await category('mutations').trigger('click')
    expect(visible('tool-apply')).toBe(true)
    expect(visible('tool-services')).toBe(false)
    const search = wrapper.get('[data-testid="mcp-catalog-search"] input')
    await search.setValue('update')
    await wrapper.get('[data-testid="mcp-clients-toggle"]').trigger('click')
    const card = wrapper.get('[data-testid="mcp-client-card-cli_all"]')
    await card.get('[data-testid="mcp-client-details"]').trigger('click')
    await card.get('[data-testid="mcp-client-tools"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="mcp-catalog-toggle"]').attributes('aria-selected')).toBe('true')
    expect(search.element.value).toBe('')
    expect(category('all').attributes('aria-pressed')).toBe('true')
    expect(visible('tool-apply')).toBe(false)
    expect(visible('tool-services')).toBe(true)
    expect(category('mutations').element.disabled).toBe(true)
  })

  it('rejects control characters and overlong UTF-8 names before submitting credentials', async () => {
    permission.mockReturnValue(true)
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: ['read'] } : { items: [] })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    const input = document.querySelector('[data-testid="mcp-name"] input')
    const save = document.querySelector('[data-testid="mcp-grant-save"]')
    const issue = async name => {
      input.value = name
      input.dispatchEvent(new Event('input'))
      save.click()
      await flushPromises()
    }
    for (const name of ['中'.repeat(43), 'client\u007Fname', 'left\tright']) {
      await issue(name)
      expect(input.getAttribute('aria-invalid')).toBe('true')
      expect(admin).not.toHaveBeenCalledWith('clients', expect.objectContaining({ method: 'POST' }))
    }
    const boundary = '中'.repeat(42) + '01'
    await issue(boundary)
    expect(admin).toHaveBeenCalledWith('clients', { method: 'POST', data: expect.objectContaining({ name: boundary }) })
  })

  it('serves the complete site operations catalog, seeded clients and filtered audit from devMocks', async () => {
    const { mcpAdmin: mockAdmin } = await import('../../api/devMocks/areas/mcp.js')
    const settings = await mockAdmin('settings')
    expect(settings.protocol_versions).toContain('2026-07-28')
    expect(toolCatalogList({ actions: ['read'], tools: [] })).toEqual([])
    expect(toolCatalogList({ actions: ['read'] })).toEqual([])
    expect(settings.tools.map(tool => tool.name)).toEqual([
      'ops_overview', 'services', 'infrastructure', 'notifications',
      'diagnose', 'preview', 'apply', 'operation_get'
    ])
    expect(settings).not.toHaveProperty('legacy_tools')
    const operations = name => settings.tools.find(tool => tool.name === name).operations
    const names = name => operations(name).map(op => op.name)
    expect(names('services')).toEqual(['list', 'get', 'history', 'logs'])
    expect(names('infrastructure')).toEqual(['nodes', 'node', 'certificates', 'certificate'])
    expect(names('notifications')).toEqual(['alerts', 'channels', 'mute', 'bots'])
    expect(names('diagnose')).toEqual(['service', 'result', 'telegram'])
    expect(names('preview')).toEqual(names('apply'))
    expect(names('apply')).toHaveLength(19)
    expect(names('apply')).toEqual(expect.arrayContaining(['certificate_create', 'certificate_update']))
    expect(names('apply')).toContain('service_delete')
    expect(operations('preview').every(op => !op.write && !op.network)).toBe(true)
    expect(operations('apply').every(op => op.write && op.network)).toBe(true)
    expect(operations('diagnose').find(op => op.name === 'telegram')).toMatchObject({ action: 'diagnose', write: false, network: true })
    expect(new Set(settings.tools.flatMap(tool => tool.actions))).toEqual(new Set([...ALL_ACTIONS, 'delete', ...OPS_ACTIONS]))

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

  it('verifies pasted credentials separately from the anonymous challenge, clearing the field and aborting on navigation', async () => {
    permission.mockReturnValue(true)
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: ALL_ACTIONS } : { items: [] })
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    fetch.mockResolvedValueOnce({ ok: false, status: 401, headers: new Headers({ 'WWW-Authenticate': 'Bearer' }) })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-connect-toggle"]').trigger('click')
    await wrapper.get('[data-testid="mcp-check"]').trigger('click')
    await flushPromises()
    expect(fetch.mock.calls[0][1].headers).not.toHaveProperty('Authorization')
    await wrapper.get('[data-testid="mcp-open-verify"]').trigger('click')
    await flushPromises()
    const input = wrapper.get('[data-testid="mcp-verify-input"]')
    expect(document.activeElement).toBe(input.element)
    await input.setValue('not-an-mcp-token')
    await input.trigger('keydown.enter')
    expect(input.element.value).toBe('')
    expect(fetch).toHaveBeenCalledTimes(1)
    fetch.mockResolvedValueOnce({ ok: false, status: 403 })
    await input.setValue('Bearer nre_mcp_example')
    await wrapper.get('[data-testid="mcp-verify-tools"]').trigger('click')
    await flushPromises()
    expect(input.element.value).toBe('')
    expect(wrapper.get('[data-testid="mcp-connect-wizard"] [role="alert"]').text()).toContain('403')
    expect(document.body.textContent).not.toContain('nre_mcp_example')
    expect(fetch).toHaveBeenLastCalledWith('/mcp', expect.objectContaining({
      credentials: 'omit',
      redirect: 'error',
      headers: expect.objectContaining({ Authorization: 'Bearer nre_mcp_example' })
    }))
    fetch.mockImplementationOnce((_, { signal }) => new Promise((_, reject) => {
      signal.addEventListener('abort', () => reject(new Error('cancelled')))
    }))
    await input.setValue('nre_mcp_again')
    await input.trigger('keydown.enter')
    const signal = fetch.mock.calls.at(-1)[1].signal
    await wrapper.get('[data-testid="mcp-clients-toggle"]').trigger('click')
    await flushPromises()
    expect(signal.aborted).toBe(true)
    expect(wrapper.find('[data-testid="mcp-verify-input"]').exists()).toBe(false)
  })

  it('grants deletion only by explicit choice and keeps it dependent on read and preview', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    const offered = [...ALL_ACTIONS, 'delete', ...OPS_ACTIONS]
    const settings = { enabled: true, actions: offered, tools: DEFAULT_TOOL_CATALOG }
    admin.mockImplementation(async path => path === 'settings' ? settings : { items: [] })
    expect(grantDraft(null, offered).actions).toEqual(ALL_ACTIONS)
    const visible = toolCatalogList(settings, { resource_scope: 'all', effective_actions: ALL_ACTIONS })
    expect(visible.flatMap(tool => tool.operations).some(op => op.name === 'service_delete')).toBe(false)
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    const get = id => document.querySelector('[data-testid="mcp-' + id + '"]')
    const click = async id => {
      get(id).click()
      await flushPromises()
    }
    await click('add')
    await click('preset-managed')
    await click('preset-custom')
    expect(get('delete').checked).toBe(false)
    await click('delete')
    await click('scope-selected')
    expect(get('delete').checked).toBe(true)
    get('actions').querySelector('input[value="preview"]').click()
    await flushPromises()
    expect(get('delete').checked).toBe(false)
    await click('delete')
    expect(get('actions').querySelector('input[value="preview"]').checked).toBe(true)
    await click('scope-all')
    await click('grant-save')
    expect(admin).toHaveBeenCalledWith('clients', expect.objectContaining({
      data: expect.objectContaining({ actions: expect.arrayContaining(['read', 'preview', 'delete']) })
    }))
  })

  it('requires explicit site-wide opt-in and never re-adds global actions after changing scope or dropping dependencies', async () => {
    permission.mockReturnValue(true)
    stubPickerDefaults()
    const submitted = []
    const offered = [...ALL_ACTIONS, ...OPS_ACTIONS]
    admin.mockImplementation(async (path, options) => {
      if (path === 'settings') return { enabled: true, actions: offered, tools: DEFAULT_TOOL_CATALOG }
      if (options?.method === 'POST') {
        submitted.push(options.data)
        return { token: 'example-only' }
      }
      return { items: [] }
    })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    const get = id => document.querySelector('[data-testid="mcp-' + id + '"]')
    const click = async id => {
      get(id).click()
      await flushPromises()
    }
    await click('add')
    await click('grant-save')
    expect(submitted[0].actions).toEqual(ALL_ACTIONS)
    await click('forget')
    await click('add')
    await click('preset-managed')
    expect(get('ops-alert_mute').checked).toBe(false)
    await click('grant-save')
    expect(submitted[1].actions).toEqual(offered.filter(id => !['alert_mute', 'certificate_create', 'certificate_update'].includes(id)))
    await click('forget')
    await click('add')
    await click('preset-managed')
    for (const id of ['certificate_create', 'certificate_update']) {
      expect(get('ops-' + id).checked).toBe(false)
      await click('ops-' + id)
      expect(get('ops-' + id).checked).toBe(true)
    }
    await click('ops-alert_mute')
    await click('scope-selected')
    expect(get('preset-managed').disabled).toBe(true)
    await click('scope-all')
    await click('preset-custom')
    for (const id of OPS_ACTIONS) expect(get('ops-' + id).checked).toBe(false)
    await click('ops-telegram_sync')
    get('actions').querySelector('input[value="preview"]').click()
    await flushPromises()
    expect(get('ops-telegram_sync').checked).toBe(false)
    await click('ops-alert_mute')
    expect(get('actions').querySelector('input[value="preview"]').checked).toBe(true)
    await click('grant-save')
    expect(submitted[2].actions).toEqual([...ALL_ACTIONS.filter(id => id !== 'preview'), 'preview', 'alert_mute'])
  })

  it('keeps site-wide writes out of scoped administrator grants and rejects invalid scope combinations', async () => {
    permission.mockImplementation(key => key !== '*')
    const offered = [...ALL_ACTIONS, ...OPS_ACTIONS]
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: offered } : { items: [] })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    expect(document.querySelector('[data-testid="mcp-preset-managed"]')).toBeNull()
    document.querySelector('[data-testid="mcp-preset-custom"]').click()
    await flushPromises()
    expect(document.querySelector('[data-testid="mcp-ops-node_retry"]')).toBeNull()
    const grant = grantInput({ ...grantDraft(null, offered), name: 'Ops' })
    expect(grant.actions).toEqual(ALL_ACTIONS)
    expect(validateGrant({ ...grant, actions: ['read', 'node_retry'] }, true)).toMatch(/preview/)
    expect(validateGrant({ ...grant, actions: offered, resource_scope: 'selected', agent_ids: ['edge'] }, true)).toMatch(/all resources/)
  })

  it('warns before removing site-wide rights when a former wildcard administrator narrows an existing grant', async () => {
    permission.mockImplementation(key => key !== '*')
    const client = {
      id: 'cli_site',
      name: 'Ops',
      actions: ['read', 'preview', 'telegram_sync', 'update', 'diagnose'],
      effective_actions: ['read', 'preview'],
      resource_scope: 'all'
    }
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: client.effective_actions } : { items: [client] })
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-client-details"]').trigger('click')
    await wrapper.get('[data-testid="mcp-restrict"]').trigger('click')
    await flushPromises()
    expect(document.querySelector('[data-testid="mcp-grant-drawer"]').textContent).toMatch(/移除|remove/)
    expect(document.querySelector('[data-testid="mcp-ops-telegram_sync"]')).toBeNull()
    document.querySelector('[data-testid="mcp-grant-save"]').click()
    await flushPromises()
    expect(admin).toHaveBeenCalledWith('clients/cli_site', {
      method: 'PATCH',
      data: expect.objectContaining({ actions: ['read', 'preview'] })
    })
  })

  it('uses per-request metadata and only an explicit bearer for discovery and every page of tools', async () => {
    const fetch = vi.fn(async (_, options) => {
      const { id, method, params } = JSON.parse(options.body)
      const result = method === 'server/discover'
        ? { supportedVersions: ['2025-11-25', '2026-07-28'] }
        : params.cursor
          ? { tools: [{ name: 'infrastructure', inputSchema: { properties: { operation: { enum: ['node', 'nodes'] } } } }] }
          : { tools: [{ name: 'ops_overview' }], nextCursor: 'next-page' }
      return { ok: true, json: async () => ({ jsonrpc: '2.0', id, result }) }
    })
    vi.stubGlobal('fetch', fetch)
    const result = await checkMcp('example')
    expect(result).toEqual({
      version: '2026-07-28',
      tools: [{ name: 'ops_overview', operations: [] }, { name: 'infrastructure', operations: ['node', 'nodes'] }]
    })
    expect(fetch.mock.calls.map(([, options]) => JSON.parse(options.body).method))
      .toEqual(['server/discover', 'tools/list', 'tools/list'])
    for (const [url, options] of fetch.mock.calls) {
      expect(url).toBe('/mcp')
      const { method, params } = JSON.parse(options.body)
      expect(options).toMatchObject({
        credentials: 'omit',
        cache: 'no-store',
        redirect: 'error',
        headers: { Authorization: 'Bearer example', 'MCP-Method': method, 'MCP-Protocol-Version': '2026-07-28' }
      })
      expect(params._meta).toMatchObject({
        'io.modelcontextprotocol/protocolVersion': '2026-07-28',
        'io.modelcontextprotocol/clientInfo': { name: 'nre-panel', version: '1' },
        'io.modelcontextprotocol/clientCapabilities': {}
      })
    }
    const config = buildClientConfig('generic-http', 'https://panel.example.com/mcp')
    expect(config).toContain('MCP-Method: server/discover')
    expect(config).toContain('MCP-Protocol-Version: 2026-07-28')
    expect(config).toContain(fetch.mock.calls[0][1].body)
  })

  it.each(['2025-11-25', '2024-11-05'])('negotiates %s on explicit rejection without sending a speculative version header', async version => {
    const fetch = vi.fn(async (_, options) => {
      const { id, method, params } = JSON.parse(options.body)
      if (method === 'server/discover') {
        const error = { code: -32022, data: { supported: [version] } }
        return Response.json({ jsonrpc: '2.0', id, error }, { status: 400 })
      }
      if (method === 'initialize') {
        expect(options.headers).not.toHaveProperty('MCP-Protocol-Version')
        expect(params.protocolVersion).toBe('2025-11-25')
        return Response.json({ jsonrpc: '2.0', id, result: { protocolVersion: version } })
      }
      expect(options.headers['MCP-Protocol-Version']).toBe(version)
      expect(params).not.toHaveProperty('_meta')
      if (method === 'notifications/initialized') {
        expect(id).toBeUndefined()
        return new Response(null, { status: 202 })
      }
      return Response.json({ jsonrpc: '2.0', id, result: { tools: [] } })
    })
    vi.stubGlobal('fetch', fetch)
    expect(await checkMcp('example')).toEqual({ version, tools: [] })
    expect(fetch).toHaveBeenCalledTimes(4)
  })

  it('stops on a repeated tools cursor instead of reporting partial discovery', async () => {
    const fetch = vi.fn(async (_, options) => {
      const { id, method } = JSON.parse(options.body)
      const result = method === 'server/discover'
        ? { supportedVersions: ['2026-07-28'] }
        : { tools: [], nextCursor: 'repeat' }
      return Response.json({ jsonrpc: '2.0', id, result })
    })
    vi.stubGlobal('fetch', fetch)
    await expect(checkMcp('example')).rejects.toMatchObject({ protocol: true })
    expect(fetch).toHaveBeenCalledTimes(3)
  })

  it('does not retry discovery after an access failure, malformed response, mismatched ID or unrelated protocol error', async () => {
    for (const response of [
      new Response(null, { status: 401 }),
      new Response(null, { status: 403 }),
      new Response('missing required Mcp-Method header', { status: 400 }),
      Response.json({ jsonrpc: '2.0', id: 1, error: { code: -32602 } }),
      Response.json({ jsonrpc: '2.0', id: 7, error: { code: -32601 } }),
      Response.json({ jsonrpc: '2.0', id: 1, result: {} })
    ]) {
      const fetch = vi.fn().mockResolvedValue(response)
      vi.stubGlobal('fetch', fetch)
      await expect(checkMcp('example')).rejects.toThrow()
      expect(fetch).toHaveBeenCalledTimes(1)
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
