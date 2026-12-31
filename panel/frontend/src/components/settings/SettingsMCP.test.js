// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import SettingsMCP from './SettingsMCP.vue'
import { tools as DEFAULT_TOOL_CATALOG } from '../../api/devMocks/areas/mcp'
import { OPS_ACTIONS, grantDraft, grantInput, validateGrant } from './mcpModel'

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
})
