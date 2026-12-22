// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import SettingsMCP from './SettingsMCP.vue'
import {
  DEFAULT_TOOL_CATALOG,
  WIZARD_CLIENTS,
  buildClientConfig,
  buildEnvExportCommand,
  checkMcp,
  deriveBoundariesFromServices,
  grantDraft,
  grantInput,
  isGrantNarrowing,
  mcpTemplate,
  validateDestinationEntry,
  validateDomainEntry,
  validateGrant,
  validatePortEntry
} from './mcpModel'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

const admin = vi.hoisted(() => vi.fn())
const fetchServicesPage = vi.hoisted(() => vi.fn())
const fetchAgentOptions = vi.hoisted(() => vi.fn())
const fetchResourceGroups = vi.hoisted(() => vi.fn())
const permission = vi.hoisted(() => vi.fn())

vi.mock('../../api', () => ({
  mcpAdmin: admin,
  fetchServicesPage,
  fetchAgentOptions
}))
vi.mock('../../api/access', () => ({
  fetchResourceGroups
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

const SAMPLE_GROUPS = [
  { id: 'default', name: 'Default Group', description: 'Primary resources' },
  { id: 'media-grp', name: 'Media Group', description: 'Media services' }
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
  fetchResourceGroups.mockResolvedValue(SAMPLE_GROUPS)
}

const RouterLinkStub = {
  template: '<a :href="typeof to === \'string\' ? to : \'#\'"><slot /></a>',
  props: ['to']
}

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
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
    enter('service_ids', '2, 3')
    document.querySelector('[data-testid="mcp-grant-save"]').click()
    await flushPromises()

    expect(client).toMatchObject({ name: 'Local Codex', actions: ['read'], service_ids: [2, 3] })
    expect(document.body.textContent).toContain('fake-value-for-this-test')
    expect(wrapper.get('[data-testid="mcp-template"]').text()).not.toContain('fake-value-for-this-test')
    expect(document.querySelector('[data-testid="mcp-issued-config"]').textContent).not.toContain('fake-value-for-this-test')
    expect(document.querySelector('[data-testid="mcp-issued-env"]').textContent).toContain('NRE_MCP_TOKEN')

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

    await wrapper.get('[data-testid="mcp-revoke"]').trigger('click')
    expect(client.revoked_at).toBeUndefined()
    document.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(client.revoked_at).toBeTruthy()
    expect(wrapper.find('[data-testid="mcp-revoke"]').exists()).toBe(false)
  })

  it('supports 7-client setup wizard, 20-tool catalog filtering and auto-filling grant boundaries from services', async () => {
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

    // Switch through wizard client tabs
    for (const spec of WIZARD_CLIENTS) {
      await wrapper.get(`[data-test="mcp-wizard-tab-${spec.id}"]`).trigger('click')
      const snippet = wrapper.get('[data-testid="mcp-template"]').text()
      expect(snippet).toContain('/mcp')
    }

    // Verify 20-tool catalog renders alerts_list, nodes_list, certificates_list
    expect(wrapper.find('[data-testid="mcp-tool-alerts_list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-tool-nodes_list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-tool-certificates_list"]').exists()).toBe(true)

    // Filter catalog by search
    const catalogSearch = wrapper.get('[data-testid="mcp-catalog-search"] input')
    await catalogSearch.setValue('certificates')
    expect(wrapper.find('[data-testid="mcp-tool-certificates_list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mcp-tool-alerts_list"]').exists()).toBe(false)

    // Open grant builder, apply diagnostics preset, select service 1, auto-fill boundaries, choose 7d expiry
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    await flushPromises()

    const nameInput = document.querySelector('[data-testid="mcp-name"] input')
    nameInput.value = 'Diag Bot'
    nameInput.dispatchEvent(new Event('input'))

    document.querySelector('[data-testid="mcp-preset-diagnostics"]').click()
    await flushPromises()

    const svcInput = document.querySelector('[data-testid="mcp-service_ids"] input')
    svcInput.value = '1'
    svcInput.dispatchEvent(new Event('input'))
    await flushPromises()

    document.querySelector('[data-testid="mcp-autofill-boundaries"]').click()
    await flushPromises()

    // Choose 7d expiry preset
    document.querySelector('[data-testid="mcp-expiry-presets"] [data-value="d7"]').click()
    await flushPromises()

    document.querySelector('[data-testid="mcp-grant-save"]').click()
    await flushPromises()

    expect(submitted).toMatchObject({
      name: 'Diag Bot',
      actions: ['read', 'logs', 'diagnose', 'preview'],
      service_ids: [1],
      agent_ids: ['local', 'edge-1'],
      domains: ['media.example.com'],
      ports: ['8443'],
      destinations: ['127.0.0.1:8096', '[2001:db8::1]:8096']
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

  it('requires explicit groups, nodes, targets and domains or ports for creation', () => {
    const draft = grantDraft()
    Object.assign(draft, { name: 'Test', service_ids: '2', actions: ['create'] })
    expect(validateGrant(grantInput(draft), true)).toMatch(/group/)
    draft.resource_groups = 'default'
    expect(validateGrant(grantInput(draft), true)).toMatch(/nodes/)
    Object.assign(draft, { agent_ids: 'edge-1', domains: '*.example.com', destinations: '127.0.0.1:8080' })
    expect(validateGrant(grantInput(draft), true)).toBe('')
    expect(mcpTemplate('https://panel.example.com/mcp')).toContain('bearer_token_env_var = "NRE_MCP_TOKEN"')
  })

  it('validates domain, port, destination syntax, service boundary derivation, and restriction narrowing', () => {
    expect(validateDomainEntry('media.example.com')).toBe(true)
    expect(validateDomainEntry('*.example.com')).toBe(true)
    expect(validateDomainEntry('127.0.0.1')).toBe(false)

    expect(validatePortEntry('8096')).toBe(true)
    expect(validatePortEntry('8000-8100')).toBe(true)
    expect(validatePortEntry('9000-8000')).toBe(false)
    expect(validatePortEntry('70000')).toBe(false)

    expect(validateDestinationEntry('127.0.0.1:8096')).toBe(true)
    expect(validateDestinationEntry('10.0.0.0/24:8000-8100')).toBe(true)
    expect(validateDestinationEntry('[2001:db8::1]:8096')).toBe(true)
    expect(validateDestinationEntry('not-a-dest')).toBe(false)

    const derived = deriveBoundariesFromServices(SAMPLE_SERVICES)
    expect(derived.agent_ids).toEqual(['local', 'edge-1'])
    expect(derived.resource_groups).toEqual(['media-grp'])
    expect(derived.domains).toEqual(['media.example.com'])
    expect(derived.ports).toEqual(['8443', '25565-25570'])
    expect(derived.destinations).toEqual(['127.0.0.1:8096', '[2001:db8::1]:8096', '10.0.0.15:25565'])

    const baseClient = {
      name: 'Ops',
      actions: ['read', 'diagnose'],
      service_ids: [1, 2],
      resource_groups: ['default'],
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
      resource_groups: ['default'],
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

    // Close drawer and test audit filter validation for invalid service_id
    document.querySelector('[data-testid="mcp-grant-drawer"] .drawer__close').click()
    await flushPromises()
    const auditCallsBefore = admin.mock.calls.filter(([p]) => p === 'audit').length
    const svcFilter = wrapper.get('[data-testid="mcp-query-service_id"] input')
    await svcFilter.setValue('abc')
    await wrapper.get('[data-testid="mcp-audit-search"]').trigger('submit')
    await flushPromises()
    const auditCallsAfter = admin.mock.calls.filter(([p]) => p === 'audit').length
    expect(auditCallsAfter).toBe(auditCallsBefore)

    // Test quick time preset triggers search with ISO `from`
    await svcFilter.setValue('')
    await wrapper.get('[data-testid="mcp-audit-time-presets"] [data-value="h24"]').trigger('click')
    await flushPromises()
    const lastAuditCall = admin.mock.calls.filter(([p]) => p === 'audit').at(-1)
    expect(lastAuditCall[1].params.from).toBeTruthy()
  })

  it('serves 20 tools, seeded clients, and paginated/filtered audit from devMocks', async () => {
    const { mcpAdmin: mockAdmin } = await import('../../api/devMocks/areas/mcp.js')
    const settings = await mockAdmin('settings')
    expect(settings.tools).toHaveLength(20)
    expect(settings.tools.map((tool) => tool.name)).toEqual(
      expect.arrayContaining(['alerts_list', 'nodes_list', 'certificates_list'])
    )

    const clientList = await mockAdmin('clients')
    expect(clientList.items.length).toBeGreaterThanOrEqual(3)

    const byReceipt = await mockAdmin('audit', { params: { operation_id: 'rcpt_9f2a1c04', page: 1, page_size: 20 } })
    expect(byReceipt.total).toBe(1)
    expect(byReceipt.items[0].tool).toBe('service_update')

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
              resource_groups: ['default'],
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
    await wrapper.get('[data-testid="mcp-audit-inspect"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(document.body)).toEqual([])

    // Close audit drawer, open Grant drawer and check zeroLeak
    document.querySelector('[data-testid="mcp-audit-detail-drawer"] .drawer__close').click()
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(document.body)).toEqual([])

    // Submit grant to open Issued modal and check zeroLeak
    const nameInput = document.querySelector('[data-testid="mcp-name"] input')
    nameInput.value = 'En Bot'
    nameInput.dispatchEvent(new Event('input'))
    const svcInput = document.querySelector('[data-testid="mcp-service_ids"] input')
    svcInput.value = '1'
    svcInput.dispatchEvent(new Event('input'))
    document.querySelector('[data-testid="mcp-grant-save"]').click()
    await flushPromises()
    expect(collectLeakedChinese(document.body)).toEqual([])
  })
})
