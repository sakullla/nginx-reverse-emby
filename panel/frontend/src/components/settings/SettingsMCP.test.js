// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import SettingsMCP from './SettingsMCP.vue'
import { checkMcp, grantDraft, grantInput, mcpTemplate, validateGrant } from './mcpModel'

const admin = vi.hoisted(() => vi.fn())
const permission = vi.hoisted(() => vi.fn())
vi.mock('../../api', () => ({ mcpAdmin: admin }))
vi.mock('../../context/useAccessControl', () => ({ useAccessControl: () => ({ actor: { value: {} }, can: permission }) }))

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
    wrapper = mount(SettingsMCP)
    await flushPromises()
    expect(admin).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="mcp-add"]').exists()).toBe(false)
  })

  it('lets a scoped system administrator manage clients but not the global switch', async () => {
    permission.mockImplementation(key => key === 'system.admin')
    admin.mockImplementation(async path => path === 'settings' ? { enabled: true, actions: ['read'] } : { items: [], total: 0 })
    wrapper = mount(SettingsMCP)
    await flushPromises()
    const control = wrapper.get('[data-testid="mcp-switch"] button')
    expect(control.element.disabled).toBe(true)
    expect(wrapper.text()).toContain('*')
    control.element.click()
    expect(admin).not.toHaveBeenCalledWith('settings', expect.objectContaining({ method: 'PUT' }))
    expect(wrapper.get('[data-testid="mcp-add"]').element.disabled).toBe(false)
  })

  it('issues a read-only grant, forgets the one-time credential and revokes after confirmation', async () => {
    permission.mockReturnValue(true)
    let client = null
    admin.mockImplementation(async (path, options) => {
      if (path === 'settings') return { enabled: true, actions: ['read', 'update'] }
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
    wrapper = mount(SettingsMCP, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('[data-testid="mcp-add"]').trigger('click')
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
