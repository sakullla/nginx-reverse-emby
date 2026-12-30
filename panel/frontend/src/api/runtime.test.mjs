// @vitest-environment node

import { beforeEach, describe, expect, it, vi } from 'vitest'

const requests = vi.hoisted(() => ({
  get: vi.fn(),
  patch: vi.fn(),
  post: vi.fn(),
  put: vi.fn()
}))

vi.mock('./client', () => ({
  api: {
    get: requests.get,
    patch: requests.patch,
    post: requests.post,
    put: requests.put
  },
  longRunningRequest: { timeout: 0 }
}))

vi.mock('../stores/operations', () => ({ recordAcceptedOperation: vi.fn() }))

const runtime = await import('./runtime.js')

describe('runtime service references', () => {
  beforeEach(() => {
    requests.get.mockReset()
    requests.patch.mockReset()
  })

  it.each([true, false])('confirms a lost version change response with one read and no retry (lock=%s)', async (lock) => {
    const digest = 'sha256:' + 'ab'.repeat(32)
    const payload = { desired_version: lock ? digest : '', expected_desired_version: lock ? '' : digest }
    requests.patch.mockRejectedValueOnce(lock ? new Error('Network Error') : { status: 504 })
    const agent = { id: 'edge', version_lock_supported: true, desired_version: payload.desired_version }
    requests.get.mockResolvedValueOnce({ data: { agent } })
    await expect(runtime.updateAgent('edge', payload)).resolves.toMatchObject(agent)
    expect(requests.patch).toHaveBeenCalledTimes(1)
    expect(requests.patch).toHaveBeenCalledWith('/agents/edge', payload, { timeout: 90_000 })
    expect(requests.get).toHaveBeenCalledTimes(1)
    expect(requests.get).toHaveBeenCalledWith('/agents/edge', { timeout: 30_000 })
  })

  it.each([
    [403, {}, {}, 0],
    [409, {}, {}, 0],
    [504, { name: 'Edited' }, {}, 0],
    [504, {}, { id: 'other', version_lock_supported: true, desired_version: '' }, 1],
    [504, {}, { id: 'edge', desired_version: '' }, 1],
    [504, {}, { id: 'edge', version_lock_supported: true, desired_version: 'v1' }, 1],
    [504, {}, { id: 'edge', version_lock_supported: true }, 1],
    [504, {}, null, 1]
  ])('does not claim success for an unconfirmed unlock (status=%s, extras=%j, agent=%j)', async (status, extra, agent, reads) => {
    const error = { status, message: 'timeout' }
    requests.patch.mockRejectedValueOnce(error)
    if (agent) requests.get.mockResolvedValueOnce({ data: { agent } })
    else requests.get.mockRejectedValueOnce(new Error('Network Error'))
    const payload = { desired_version: '', expected_desired_version: 'v1', ...extra }
    const update = runtime.updateAgent('edge', payload)
    if (reads) await expect(update).rejects.toMatchObject({ code: 'agent_version_unconfirmed', cause: error })
    else await expect(update).rejects.toBe(error)
    expect(requests.patch).toHaveBeenCalledTimes(1)
    expect(requests.get).toHaveBeenCalledTimes(reads)
  })

  it('normalizes agent service counts, the needs_upgrade gate and the deprecated rule count aliases', async () => {
    requests.get.mockResolvedValueOnce({ data: { agents: [
      { id: 'edge', services_count: { web: 3, port: 2 }, config_blocked: 'needs_upgrade' },
      { id: 'local', services_count: { web: 1, port: 0 } }
    ] } })

    const agents = await runtime.fetchAgents()

    expect(requests.get).toHaveBeenCalledWith('/agents')
    expect(agents[0]).toMatchObject({
      services_count: { web: 3, port: 2 },
      services_total: 5,
      config_blocked: 'needs_upgrade',
      needs_upgrade: true,
      http_rules_count: 3,
      l4_rules_count: 2
    })
    expect(agents[1]).toMatchObject({ config_blocked: '', needs_upgrade: false, services_total: 1 })
  })

  it('keeps the per-service traffic bucket', async () => {
    requests.get.mockResolvedValueOnce({ data: { summary: {
      agent_id: 'edge',
      services: [{ scope_type: 'service', scope_id: '12', rx_bytes: 1, tx_bytes: 2, accounted_bytes: 3 }]
    } } })

    const summary = await runtime.fetchTrafficSummary('edge')

    expect(requests.get).toHaveBeenCalledWith('/agents/edge/traffic-summary')
    expect(summary.services).toEqual([{ scope_type: 'service', scope_id: '12', rx_bytes: 1, tx_bytes: 2, accounted_bytes: 3 }])
    expect(summary.relay_listeners).toEqual([])
  })

  it('lists the services a certificate is used by', async () => {
    requests.get.mockResolvedValueOnce({ data: { certificates: [
      { id: 4, domain: 'media.example.com', used_by_services: [{ id: 12, name: 'Emby', kind: 'web', entry_agent_id: 'edge' }, { id: 0 }] },
      { id: 5, domain: 'other.example.com' }
    ] } })

    const certificates = await runtime.fetchCertificates('edge')

    expect(certificates[0].used_by_services).toEqual([{ id: 12, name: 'Emby', kind: 'web', entry_agent_id: 'edge' }])
    expect(certificates[1].used_by_services).toEqual([])
  })

  it('normalizes the v2 backup report sections and counts', async () => {
    requests.get.mockResolvedValueOnce({ data: { ok: true, counts: { agents: 2, services: 7, relay_listeners: 1 } } })
    requests.post.mockResolvedValueOnce({ data: {
      ok: true,
      manifest: { package_version: 1, counts: { agents: 1, http_rules: 2, l4_rules: 1 } },
      summary: { converted: 3, unconvertible: 1 },
      report: {
        converted: [{ source_kind: 'http_rule', source_id: 4, service_id: 4 }],
        notes: [{ code: 'v1_no_access_services', message: 'no grouping' }]
      }
    } })

    const counts = await runtime.fetchBackupResourceCounts()
    const preview = await runtime.importBackupPreview(new Blob(['x']))

    expect(counts.counts).toMatchObject({ agents: 2, services: 7, relay_listeners: 1, certificates: 0 })
    expect(preview.package_version).toBe(1)
    expect(preview.summary).toMatchObject({ converted: 3, unconvertible: 1 })
    expect(preview.report).toMatchObject({
      converted: [{ source_kind: 'http_rule', source_id: 4, service_id: 4 }],
      unconvertible: [],
      skipped_conflict: [],
      notes: [{ code: 'v1_no_access_services', message: 'no grouping' }]
    })
    expect(preview.manifest.counts).toMatchObject({ http_rules: 2, l4_rules: 1, services: 0 })
  })

  it('exports only alert rules and never treats an empty selection as a full archive', async () => {
    requests.get.mockResolvedValueOnce({ data: new Blob(['x']), headers: {} })
    await runtime.exportBackupSelective(['alert_rules', 'alert_rules'])
    expect(requests.get.mock.calls[0][0]).toBe('/system/backup/export?include=alert_rules')
    await expect(runtime.exportBackupSelective(['unknown'])).rejects.toThrow()
    expect(requests.get).toHaveBeenCalledTimes(1)
  })

  it('exports services instead of the rule-era selections', async () => {
    requests.get.mockResolvedValueOnce({ data: new Blob(['x']), headers: { 'content-disposition': 'attachment; filename="b.tar.gz"' } })

    const result = await runtime.exportBackupSelective(['agents', 'http_rules', 'l4_rules', 'certificates', 'bogus'])

    expect(requests.get.mock.calls[0][0]).toBe('/system/backup/export?include=agents%2Cservices%2Ccertificates')
    expect(result.filename).toBe('b.tar.gz')
  })
})

describe('runtime rule-era API removal', () => {
  it('no longer exposes rule or access service writes', () => {
    for (const name of [
      'createRule', 'updateRule', 'deleteRule', 'diagnoseRule',
      'createL4Rule', 'updateL4Rule', 'deleteL4Rule', 'diagnoseL4Rule',
      'fetchAccessServices', 'createAccessService', 'correctAccessService', 'retireAccessService'
    ]) {
      expect(runtime[name], name).toBeUndefined()
    }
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

  it('fetchHttpRulesPage (deprecated) projects web services from /services into the rule shape', async () => {
    requests.get.mockResolvedValueOnce({
      data: {
        ok: true,
        services: [{
          id: 1,
          kind: 'web',
          name: 'Edge',
          entry_agent_id: 'edge',
          enabled: true,
          entry: { frontend_url: 'https://edge.example.test' },
          backends: [{ url: 'http://origin:8096' }],
          routing: { relay_layers: [[3]] }
        }],
        total: 1,
        page: 1,
        page_size: 20,
        counts: { all: 4, web: 1, port: 3 }
      }
    })

    const result = await runtime.fetchHttpRulesPage({ agentId: 'edge', page: 1, pageSize: 20, status: 'pending' })

    expect(requests.get).toHaveBeenCalledWith('/services', {
      params: { kind: 'web', agent_id: 'edge', status: 'pending', page: 1, page_size: 20 }
    })
    expect(result).toMatchObject({ total: 1, page: 1, page_size: 20 })
    expect(result.items[0]).toMatchObject({
      id: 1,
      service_id: 1,
      agent_id: 'edge',
      frontend_url: 'https://edge.example.test',
      relay_layers: [[3]],
      enabled: true
    })
    expect(result.items[0].backends).toEqual([{ url: 'http://origin:8096' }])
  })

  it('fetchHttpRulesPage (deprecated) omits agent_id and rule-era statuses when listing all agents', async () => {
    requests.get.mockResolvedValueOnce({
      data: { ok: true, services: [], total: 0, page: 1, page_size: 20 }
    })

    await runtime.fetchHttpRulesPage({ agentFilter: '__all__', page: 1, pageSize: 20, q: 'emby', status: 'synced' })

    expect(requests.get).toHaveBeenCalledWith('/services', {
      params: { kind: 'web', page: 1, page_size: 20, q: 'emby' }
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

  it('fetchL4RulesPage (deprecated) uses port services and relay keeps its collection key', async () => {
    requests.get
      .mockResolvedValueOnce({
        data: { ok: true, services: [{ id: 2, kind: 'port', entry_agent_id: 'local', entry: { protocol: 'tcp', listen_port: 22 }, backends: [] }], total: 1, page: 1, page_size: 20 }
      })
      .mockResolvedValueOnce({
        data: { ok: true, listeners: [{ id: 3, agent_id: 'edge', name: 'r1' }], total: 1, page: 1, page_size: 20 }
      })

    const l4 = await runtime.fetchL4RulesPage({ agentId: 'local' })
    const relay = await runtime.fetchRelayListenersPage({ agentId: 'edge' })

    expect(requests.get.mock.calls[0]).toEqual(['/services', { params: { kind: 'port', agent_id: 'local', page: 1, page_size: 20 } }])
    expect(requests.get.mock.calls[1][0]).toBe('/relay-listeners')
    expect(l4.items[0]).toMatchObject({ agent_id: 'local', protocol: 'tcp', listen_port: 22 })
    expect(relay.items[0].agent_id).toBe('edge')
  })

  it('preserves tls_sni listen_mode, sni_hosts and sni_default in the deprecated L4 projection', async () => {
    requests.get.mockResolvedValueOnce({
      data: {
        ok: true,
        services: [
          {
            id: 11,
            kind: 'port',
            entry_agent_id: 'local',
            entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 8443, listen_mode: 'tls_sni', sni_hosts: ['stream.example.com', '*.media.example.com'], sni_default: true },
            backends: [{ host: '10.0.0.2', port: 443 }]
          },
          {
            id: 12,
            kind: 'port',
            entry_agent_id: 'local',
            entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25565, listen_mode: 'tcp', sni_hosts: ['ignored.example.com'], sni_default: true },
            backends: [{ host: '10.0.0.3', port: 25565 }]
          }
        ],
        total: 2,
        page: 1,
        page_size: 20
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
  })

  it('fetchRules and fetchAllAgentsRules (deprecated) keep only services whose entry is on the agent', async () => {
    const services = [
      { id: 1, kind: 'web', entry_agent_id: 'edge', entry: { frontend_url: 'https://a.test' }, backends: [] },
      { id: 2, kind: 'web', entry_agent_id: 'local', service_agent_id: 'edge', entry: { frontend_url: 'https://b.test' }, backends: [] }
    ]
    requests.get
      .mockResolvedValueOnce({ data: { services } })
      .mockResolvedValueOnce({ data: { services } })

    const rules = await runtime.fetchRules('edge')
    const grouped = await runtime.fetchAllAgentsRules(['edge', 'local'])

    expect(requests.get.mock.calls[0]).toEqual(['/services', { params: { kind: 'web', agent_id: 'edge' } }])
    expect(rules.map((rule) => rule.id)).toEqual([1])
    expect(grouped).toEqual([
      { agentId: 'edge', rules: [expect.objectContaining({ id: 1 })] },
      { agentId: 'local', rules: [expect.objectContaining({ id: 2, agent_id: 'local' })] }
    ])
    expect(await runtime.fetchAllAgentsRules([])).toEqual([])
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
