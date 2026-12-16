// @vitest-environment node

import { beforeEach, describe, expect, it, vi } from 'vitest'

const requests = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn()
}))

vi.mock('./client', () => ({
  api: {
    get: requests.get,
    post: requests.post,
    put: requests.put
  },
  longRunningRequest: { timeout: 0 }
}))

const runtime = await import('./runtime.js')

describe('runtime egress profile payload normalization', () => {
  it('keeps explicit direct HTTP egress selection on rule updates', async () => {
    requests.put.mockResolvedValueOnce({ data: { rule: { id: 7, frontend_url: 'https://app.example.test' } } })

    await runtime.updateRule('local', 7, {
      frontend_url: 'https://app.example.test',
      backends: [{ url: 'http://origin.example.test:8096' }],
      egress_profile_id: 0
    })

    expect(requests.put.mock.calls[0][1]).toMatchObject({
      egress_profile_id: 0
    })
  })

  it('keeps explicit direct L4 egress selection on rule updates', async () => {
    requests.put.mockResolvedValueOnce({ data: { rule: { id: 9, protocol: 'tcp', backends: [] } } })

    await runtime.updateL4Rule('local', 9, {
      protocol: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: 25565,
      backends: [{ host: 'origin.example.test', port: 25565 }],
      egress_profile_id: 0
    })

    expect(requests.put.mock.calls[0][1]).toMatchObject({
      egress_profile_id: 0
    })
  })
})

describe('runtime accepted mutation envelopes', () => {
  it('keeps normalized resource fields and operation metadata', async () => {
    requests.post.mockResolvedValueOnce({ data: {
      rule: { id: 12, frontend_url: 'https://accepted.example.test', backends: [{ url: 'http://origin:8096' }] },
      operation_id: 'operation-12',
      status_url: '/panel-api/operations/operation-12',
      agent_id: 'edge-1',
      desired_revision: 12,
      apply_status: 'pending'
    } })

    const result = await runtime.createRule('edge-1', {
      frontend_url: 'https://accepted.example.test',
      backends: [{ url: 'http://origin:8096' }]
    })

    expect(result).toMatchObject({
      id: 12,
      backends: [{ url: 'http://origin:8096' }],
      operation: { operation_id: 'operation-12', ui_status: 'pending' }
    })
  })
})

describe('buildListQueryParams', () => {
  it('omits agent_id for blank and all-agents filters', () => {
    expect(runtime.buildListQueryParams({})).toEqual({ page: 1, page_size: 20 })
    expect(runtime.buildListQueryParams({ agentId: '' })).toEqual({ page: 1, page_size: 20 })
    expect(runtime.buildListQueryParams({ agentFilter: '__all__' })).toEqual({ page: 1, page_size: 20 })
    expect(runtime.buildListQueryParams({ agentId: 'all' })).toEqual({ page: 1, page_size: 20 })
    expect(runtime.buildListQueryParams({ agentId: '*' })).toEqual({ page: 1, page_size: 20 })
  })

  it('includes concrete agent_id, page, page_size, and q', () => {
    expect(runtime.buildListQueryParams({
      agentId: 'edge',
      page: 2,
      pageSize: 50,
      q: ' app '
    })).toEqual({
      agent_id: 'edge',
      page: 2,
      page_size: 50,
      q: 'app'
    })
  })

  it('defaults invalid page/pageSize', () => {
    expect(runtime.buildListQueryParams({ page: 0, pageSize: -1 })).toEqual({
      page: 1,
      page_size: 20
    })
  })

  it('includes enabled/status only when set', () => {
    expect(runtime.buildListQueryParams({ enabled: true })).toEqual({
      page: 1,
      page_size: 20,
      enabled: true
    })
    expect(runtime.buildListQueryParams({ enabled: false, status: ' pending ' })).toEqual({
      page: 1,
      page_size: 20,
      enabled: false,
      status: 'pending'
    })
    expect(runtime.buildListQueryParams({ enabled: 'true', status: '' })).toEqual({
      page: 1,
      page_size: 20
    })
  })
})

describe('normalizeListPageResponse', () => {
  it('maps collection key items and pagination meta', () => {
    const page = runtime.normalizeListPageResponse({
      ok: true,
      rules: [{ id: 1, agent_id: 'local', frontend_url: 'https://a.test' }],
      total: 3,
      page: 2,
      page_size: 1
    }, 'rules')

    expect(page).toEqual({
      items: [{ id: 1, agent_id: 'local', frontend_url: 'https://a.test' }],
      total: 3,
      page: 2,
      page_size: 1
    })
  })

  it('applies item normalizer for HTTP rules', () => {
    const page = runtime.normalizeListPageResponse({
      rules: [{ id: 1, agent_id: 'edge', frontend_url: 'https://x.test', backends: [{ url: 'http://b' }] }],
      total: 1,
      page: 1,
      page_size: 20
    }, 'rules', (rule) => ({ ...rule, normalized: true }))

    expect(page.items[0]).toMatchObject({
      id: 1,
      agent_id: 'edge',
      normalized: true
    })
  })
})

describe('paginated list fetchers', () => {
  beforeEach(() => {
    requests.get.mockReset()
  })

  it('fetchHttpRulesPage sends query params and normalizes envelope', async () => {
    requests.get.mockResolvedValueOnce({
      data: {
        ok: true,
        rules: [{
          id: 1,
          agent_id: 'edge',
          agent_name: 'Edge',
          frontend_url: 'https://edge.example.test',
          backends: [{ url: 'http://origin:8096' }]
        }],
        total: 1,
        page: 1,
        page_size: 20
      }
    })

    const result = await runtime.fetchHttpRulesPage({ agentId: 'edge', page: 1, pageSize: 20 })

    expect(requests.get).toHaveBeenCalledWith('/http-rules', {
      params: { agent_id: 'edge', page: 1, page_size: 20 }
    })
    expect(result.total).toBe(1)
    expect(result.page).toBe(1)
    expect(result.page_size).toBe(20)
    expect(result.items).toHaveLength(1)
    expect(result.items[0]).toMatchObject({
      id: 1,
      agent_id: 'edge',
      agent_name: 'Edge'
    })
    expect(result.items[0].backends).toEqual([{ url: 'http://origin:8096' }])
  })

  it('fetchHttpRulesPage omits agent_id when listing all agents', async () => {
    requests.get.mockResolvedValueOnce({
      data: { ok: true, rules: [], total: 0, page: 1, page_size: 20 }
    })

    await runtime.fetchHttpRulesPage({ agentFilter: '__all__', page: 1, pageSize: 20, q: 'emby' })

    expect(requests.get).toHaveBeenCalledWith('/http-rules', {
      params: { page: 1, page_size: 20, q: 'emby' }
    })
  })

  it('fetchCertificatesPage always includes page so backend uses ListPage path', async () => {
    requests.get.mockResolvedValueOnce({
      data: {
        ok: true,
        certificates: [{ id: 9, domain: 'a.test', agent_id: 'local' }],
        total: 1,
        page: 1,
        page_size: 10
      }
    })

    const result = await runtime.fetchCertificatesPage({ page: 1, pageSize: 10 })

    expect(requests.get).toHaveBeenCalledWith('/certificates', {
      params: { page: 1, page_size: 10 }
    })
    expect(result.items[0]).toMatchObject({ id: 9, agent_id: 'local' })
  })

  it('fetchL4RulesPage and relay use their collection keys', async () => {
    requests.get
      .mockResolvedValueOnce({
        data: { ok: true, rules: [{ id: 2, agent_id: 'local', protocol: 'tcp', backends: [] }], total: 1, page: 1, page_size: 20 }
      })
      .mockResolvedValueOnce({
        data: { ok: true, listeners: [{ id: 3, agent_id: 'edge', name: 'r1' }], total: 1, page: 1, page_size: 20 }
      })

    const l4 = await runtime.fetchL4RulesPage({ agentId: 'local' })
    const relay = await runtime.fetchRelayListenersPage({ agentId: 'edge' })

    expect(requests.get.mock.calls[0][0]).toBe('/l4-rules')
    expect(requests.get.mock.calls[1][0]).toBe('/relay-listeners')
    expect(l4.items[0].agent_id).toBe('local')
    expect(relay.items[0].agent_id).toBe('edge')
  })

  it('preserves tls_sni listen_mode, trimmed sni_hosts, and sni_default across L4 fetch and mutations', async () => {
    requests.get.mockResolvedValueOnce({
      data: {
        ok: true,
        rules: [
          {
            id: 11,
            agent_id: 'local',
            protocol: 'tcp',
            listen_host: '0.0.0.0',
            listen_port: 8443,
            listen_mode: ' TLS_SNI ',
            sni_hosts: [' stream.example.com ', '', '  *.media.example.com  '],
            sni_default: true,
            backends: [{ host: '10.0.0.2', port: 443 }]
          },
          {
            id: 12,
            agent_id: 'local',
            protocol: 'tcp',
            listen_host: '0.0.0.0',
            listen_port: 25565,
            listen_mode: 'tcp',
            sni_hosts: ['ignored.example.com'],
            sni_default: true,
            backends: [{ host: '10.0.0.3', port: 25565 }]
          }
        ],
        total: 2,
        page: 1,
        page_size: 20
      }
    })
    requests.post.mockResolvedValueOnce({
      data: {
        rule: {
          id: 13,
          protocol: 'tcp',
          listen_host: '0.0.0.0',
          listen_port: 443,
          listen_mode: 'tls_sni',
          sni_hosts: [' app.example.com ', '   '],
          sni_default: false,
          backends: [{ host: '10.0.0.4', port: 8443 }]
        }
      }
    })

    const page = await runtime.fetchL4RulesPage({ agentId: 'local' })
    expect(page.items[0]).toMatchObject({
      id: 11,
      listen_mode: 'tls_sni',
      sni_hosts: ['stream.example.com', '*.media.example.com'],
      sni_default: true,
      proxy_entry_auth: { enabled: false, username: '', password: '' }
    })
    expect(page.items[1]).toMatchObject({
      id: 12,
      listen_mode: 'tcp',
      sni_hosts: [],
      sni_default: false
    })

    const created = await runtime.createL4Rule('local', {
      protocol: 'tcp',
      listen_host: '0.0.0.0',
      listen_port: 443,
      listen_mode: 'tls_sni',
      sni_hosts: ['app.example.com'],
      sni_default: false,
      backends: [{ host: '10.0.0.4', port: 8443 }]
    })
    expect(created).toMatchObject({
      id: 13,
      listen_mode: 'tls_sni',
      sni_hosts: ['app.example.com'],
      sni_default: false
    })
  })
})

describe('runtime plugin resource group catalog', () => {
  beforeEach(() => {
    requests.get.mockReset()
  })

  it('maps plugin-declared resource groups and drops incomplete rows', async () => {
    requests.get.mockResolvedValueOnce({
      data: {
        groups: [
          {
            id: 'cloudflare-dns',
            plugin_id: 'cloudflare-dns',
            ref: 'resource-group/cloudflare-dns',
            label: 'Cloudflare DNS',
            description: '按域名后缀隔离 Token 映射',
            status: 'registered',
            ui_route_id: 'cloudflare-dns',
            ui_href: '/panel-api/cloudflare-dns/'
          },
          { id: 'broken', label: 'missing ref' }
        ]
      }
    })

    const groups = await runtime.fetchPluginResourceGroups()
    expect(requests.get).toHaveBeenCalledWith('/plugin-resource-groups')
    expect(groups).toEqual([{
      id: 'cloudflare-dns',
      plugin_id: 'cloudflare-dns',
      ref: 'resource-group/cloudflare-dns',
      label: 'Cloudflare DNS',
      description: '按域名后缀隔离 Token 映射',
      status: 'registered',
      ui_route_id: 'cloudflare-dns',
      ui_href: '/panel-api/cloudflare-dns/'
    }])
  })
})
