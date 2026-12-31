// @vitest-environment node

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const requests = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  patch: vi.fn(),
  delete: vi.fn(),
  recorded: []
}))

vi.mock('./client', () => ({
  api: {
    get: requests.get,
    post: requests.post,
    put: requests.put,
    patch: requests.patch,
    delete: requests.delete
  },
  longRunningRequest: { timeout: 0 }
}))

vi.mock('../stores/operations', () => ({
  recordAcceptedOperation: (operation) => {
    if (operation) requests.recorded.push(operation)
    return operation
  }
}))

const services = await import('./services.js')

const webView = {
  id: 12,
  kind: 'web',
  name: 'Emby',
  entry_agent_id: 'edge',
  enabled: true,
  tags: ['media'],
  entry: { frontend_url: 'https://media.example.com' },
  backends: [{ url: 'http://127.0.0.1:8096' }],
  load_balancing: { strategy: 'adaptive' },
  routing: { path_mode: 'auto', managed_listener_id: 4, relay_layers: [[4]] },
  options: { proxy_redirect: true, basic_auth: { enabled: true, realm: 'R', users: [{ username: 'ops', password_hash: 'x' }] }, legacy_unmapped: { a: 1 } },
  revision: 3,
  state: { last_error: '' },
  status: 'pending',
  nodes: [{ agent_id: 'edge', roles: ['entry'], state: 'pending' }, { agent_id: 'local', roles: ['service'], state: 'applied' }],
  checks: [{ kind: 'apply', agent_id: 'edge', status: 'pending' }]
}

function httpError(status, data) {
  const error = new Error(data?.message || 'request failed')
  error.status = status
  error.code = data?.code
  error.response = { status, data }
  return error
}

beforeEach(() => {
  for (const method of ['get', 'post', 'put', 'patch', 'delete']) requests[method].mockReset()
  requests.recorded.length = 0
})

describe('service list queries', () => {
  it('sends kind, agent, status, tag, q, sort and paging; clamps page_size to the backend maximum', async () => {
    requests.get.mockResolvedValueOnce({ data: { ok: true, services: [webView], total: 41, page: 2, page_size: 100, counts: { all: 50, web: 41, port: 9 } } })

    const page = await services.fetchServicesPage({
      kind: 'web', agentId: 'edge', status: 'pending', tag: 'media', q: ' emby ', page: 2, pageSize: 500, sort: '-updated_at'
    })

    expect(requests.get).toHaveBeenCalledWith('/services', {
      params: { kind: 'web', agent_id: 'edge', status: 'pending', tag: 'media', q: 'emby', sort: '-updated_at', page: 2, page_size: 100 }
    })
    expect(page).toMatchObject({ total: 41, page: 2, page_size: 100, counts: { all: 50, web: 41, port: 9 } })
    expect(page.items[0]).toMatchObject({ id: 12, kind: 'web', status: 'pending', tags: ['media'] })
  })

  it.each([
    { ok: true }, { services: [], total: null }, { services: [], total: -1 },
    { services: [], total: '0' }, { services: [], total: 1 }, { services: {}, total: 0 },
    { services: [webView], total: 0 }, { services: [], total: 0, ok: false }
  ])('requires an explicit page and total when checking dependencies: %j', async data => {
    requests.get.mockResolvedValueOnce({ data })
    await expect(services.fetchServicesPage({ relayListenerId: '7' }, { requireComplete: true })).rejects.toThrow()
  })

  it('accepts only an explicit zero for an unused profile and keeps regular legacy listings compatible', async () => {
    requests.get.mockResolvedValueOnce({ data: { services: [], total: 0 } })
      .mockResolvedValueOnce({ data: { services: [webView] } })
    await expect(services.fetchServicesPage({ egressProfileId: 3 }, { requireComplete: true })).resolves.toMatchObject({ total: 0, items: [] })
    expect(requests.get).toHaveBeenCalledWith('/services', { params: { egress_profile_id: '3', page: 1, page_size: 20 } })
    await expect(services.fetchServicesPage()).resolves.toMatchObject({ total: 1 })
  })

  it('treats kind "all", the all-agents filter and unknown sort keys as no filter while allowing traffic sort', () => {
    expect(services.buildServiceListParams({ kind: 'all', agentFilter: '__all__', sort: 'bogus' })).toEqual({ page: 1, page_size: 20 })
    expect(services.buildServiceListParams({ sort: 'traffic', page: 1, pageSize: 20 })).toEqual({ sort: 'traffic', page: 1, page_size: 20 })
    expect(services.buildServiceListParams({ sort: '-traffic', page: 2, pageSize: 10 })).toEqual({ sort: '-traffic', page: 2, page_size: 10 })
    expect(services.buildServiceListParams({ tags: ['', 'edge'], all: true })).toEqual({ tag: 'edge' })
  })

  it('sends relay listener ids as one comma list (any of the listeners)', () => {
    expect(services.buildServiceListParams({ relayListenerId: 7, all: true })).toEqual({ relay_listener_id: '7' })
    expect(services.buildServiceListParams({ relayListenerIds: [9, '12', 9, 0, 'x'], all: true })).toEqual({ relay_listener_id: '9,12' })
    expect(services.buildServiceListParams({ relayListenerId: 3, relayListenerIds: [3, 4], all: true })).toEqual({ relay_listener_id: '3,4' })
    expect(services.buildServiceListParams({ relayListenerIds: [], all: true })).toEqual({})
  })

  it('lists every service without paging params', async () => {
    requests.get.mockResolvedValueOnce({ data: { services: [webView] } })

    const items = await services.fetchAllServices({ kind: 'port', agentId: 'local' })

    expect(requests.get).toHaveBeenCalledWith('/services', { params: { kind: 'port', agent_id: 'local' } })
    expect(items).toHaveLength(1)
  })

  it('reads one service by encoded id', async () => {
    requests.get.mockResolvedValueOnce({ data: { ok: true, service: webView } })

    const view = await services.fetchService('12')

    expect(requests.get).toHaveBeenCalledWith('/services/12')
    expect(view.nodes[1].roles).toEqual(['service'])
  })
})

describe('service writes', () => {
  const envelope = {
    ok: true,
    operation_id: 'op-12',
    status_url: '/panel-api/operations/op-12',
    agent_id: 'edge',
    desired_revision: 9,
    apply_status: 'pending',
    agents: [{ agent_id: 'edge', desired_revision: 9 }],
    service: webView,
    plan: { path: { mode: 'direct' } },
    service_operation: { id: 'op-12', kind: 'service' }
  }

  it('creates with an Idempotency-Key and records the accepted revision operation', async () => {
    requests.post.mockResolvedValueOnce({ data: envelope })

    const result = await services.createService({ kind: 'web' }, { idempotencyKey: 'create-1' })

    expect(requests.post).toHaveBeenCalledWith('/services', { kind: 'web' }, { timeout: 0, headers: { 'Idempotency-Key': 'create-1' } })
    expect(result.service).toMatchObject({ id: 12, kind: 'web' })
    expect(result.operation).toMatchObject({ operation_id: 'op-12', ui_status: 'pending', desired_revision: 9 })
    expect(result.plan).toEqual({ path: { mode: 'direct' } })
    expect(requests.recorded.map((operation) => operation.operation_id)).toEqual(['op-12'])
    expect(requests.recorded[0].service_id).toBe('12')
  })

  it('keeps metadata-only writes without an operation', async () => {
    requests.patch.mockResolvedValueOnce({ data: { ok: true, service: { ...webView, name: 'New' } } })

    const result = await services.patchService(12, { name: 'New' })

    expect(requests.patch).toHaveBeenCalledWith('/services/12', { name: 'New' }, { timeout: 0 })
    expect(result.operation).toBeNull()
    expect(result.service.name).toBe('New')
    expect(requests.recorded).toEqual([])
  })

  it('uses the PUT, DELETE, retry and cutover endpoints', async () => {
    requests.put.mockResolvedValue({ data: envelope })
    requests.delete.mockResolvedValue({ data: envelope })
    requests.post.mockResolvedValue({ data: envelope })

    await services.updateService(12, { kind: 'web' }, { idempotencyKey: 'k1' })
    await services.deleteService(12, { idempotencyKey: 'k2' })
    await services.retryService(12)
    await services.completeServiceCutover(12)
    await services.cancelServiceCutover('12')

    expect(requests.put.mock.calls[0]).toEqual(['/services/12', { kind: 'web' }, { timeout: 0, headers: { 'Idempotency-Key': 'k1' } }])
    expect(requests.delete.mock.calls[0]).toEqual(['/services/12', { timeout: 0, headers: { 'Idempotency-Key': 'k2' } }])
    expect(requests.post.mock.calls.map((call) => call[0])).toEqual([
      '/services/12/retry',
      '/services/12/cutover/complete',
      '/services/12/cutover/cancel'
    ])
  })

  it('previews without persisting and passes the id of the service being edited', async () => {
    requests.post.mockResolvedValueOnce({ data: { ok: true, preview: { valid: false, errors: [{ field: 'entry.frontend_url', message: 'bad' }] } } })
    requests.post.mockResolvedValueOnce({ data: { ok: true, preview: { valid: true, errors: [], plan: { path: { mode: 'relay' } } } } })

    const invalid = await services.previewService({ kind: 'web' })
    const valid = await services.previewService({ kind: 'web' }, { id: 12 })

    expect(requests.post.mock.calls[0]).toEqual(['/services/preview', { kind: 'web' }, { timeout: 0 }])
    expect(requests.post.mock.calls[1]).toEqual(['/services/preview', { kind: 'web' }, { timeout: 0, params: { id: 12 } }])
    expect(invalid).toEqual({ valid: false, errors: [{ field: 'entry.frontend_url', message: 'bad' }], plan: null })
    expect(valid).toMatchObject({ valid: true, plan: { path: { mode: 'relay' } } })
  })

  it('starts a diagnose task on the entry node', async () => {
    requests.post.mockResolvedValueOnce({ data: { ok: true, task_id: 't-1', task: { id: 't-1', agent_id: 'edge', state: 'pending' } } })

    const result = await services.diagnoseService(12)

    expect(requests.post).toHaveBeenCalledWith('/services/12/diagnose', {}, { timeout: 0 })
    expect(result).toMatchObject({ task_id: 't-1', agent_id: 'edge' })
  })

  it('validates and posts a batch, reporting each item', async () => {
    requests.post.mockResolvedValueOnce({ data: { ok: true, batch: { action: 'disable', items: [
      { id: 3, ok: true, service: { ...webView, id: 3 } },
      { id: 4, ok: false, error: 'service not found' }
    ] } } })

    const result = await services.batchServices('DISABLE', [3, '4', 4, 0, 'x'])

    expect(requests.post).toHaveBeenCalledWith('/services/batch', { action: 'disable', ids: [3, 4] }, { timeout: 0 })
    expect(result).toMatchObject({ action: 'disable', succeeded: 1, failed: 1 })
    expect(result.items[1]).toMatchObject({ id: 4, ok: false, error: 'service not found' })
    await expect(services.batchServices('archive', [1])).rejects.toThrow('service batch action is invalid')
    await expect(services.batchServices('delete', [])).rejects.toThrow('service ids are required')
  })
})

describe('service error mapping', () => {
  it('maps 409 service_conflict with field locations', async () => {
    requests.post.mockRejectedValueOnce(httpError(409, {
      ok: false,
      code: 'service_conflict',
      message: 'entry conflict',
      fields: [{ field: 'entry.listen_port', message: 'tcp/443 is used by service #3' }]
    }))

    const error = await services.createService({ kind: 'port' }).catch((value) => value)

    expect(error).toMatchObject({
      status: 409,
      code: 'service_conflict',
      conflict: true,
      fields: [{ field: 'entry.listen_port', message: 'tcp/443 is used by service #3' }],
      fieldErrors: { 'entry.listen_port': 'tcp/443 is used by service #3' }
    })
  })

  it('maps validation_failed, forbidden and missing services', async () => {
    requests.put.mockRejectedValueOnce(httpError(400, { code: 'validation_failed', message: 'invalid', fields: [{ field: 'backends', message: 'required' }] }))
    requests.get.mockRejectedValueOnce(httpError(403, { message: 'forbidden' }))
    requests.get.mockRejectedValueOnce(httpError(404, { message: 'service not found' }))

    const invalid = await services.updateService(1, {}).catch((value) => value)
    const forbidden = await services.fetchService(2).catch((value) => value)
    const missing = await services.fetchService(3).catch((value) => value)

    expect(invalid).toMatchObject({ code: 'validation_failed', conflict: false, fieldErrors: { backends: 'required' } })
    expect(forbidden).toMatchObject({ status: 403, forbidden: true, fields: [] })
    expect(missing).toMatchObject({ status: 404, notFound: true })
  })

  it('keeps the services that block a resource (resource_in_use)', () => {
    const error = services.normalizeServiceError(httpError(400, {
      code: 'resource_in_use',
      message: 'relay listener 4 is used by services',
      services: [{ id: 12, name: 'Emby', kind: 'web', entry_agent_id: 'edge' }],
      hidden_services_count: 2
    }))

    expect(error.services).toEqual([{ id: 12, name: 'Emby', kind: 'web', entry_agent_id: 'edge' }])
    expect(error.hiddenServicesCount).toBe(2)
  })

  it('rejects a missing service id before any request', async () => {
    await expect(services.fetchService('')).rejects.toThrow('service id is required')
    expect(requests.get).not.toHaveBeenCalled()
  })
})

describe('service model helpers', () => {
  it('builds a PUT input from a view without control-plane state or password hashes while preserving legacy_unmapped', () => {
    const input = services.serviceInputFromView(webView)

    expect(input).toEqual({
      kind: 'web',
      name: 'Emby',
      entry_agent_id: 'edge',
      enabled: true,
      tags: ['media'],
      entry: { frontend_url: 'https://media.example.com' },
      backends: [{ url: 'http://127.0.0.1:8096' }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'auto', relay_layers: [[4]] },
      options: {
        proxy_redirect: true,
        pass_proxy_headers: false,
        basic_auth: { enabled: true, realm: 'R', users: [{ username: 'ops' }] },
        legacy_unmapped: { a: 1 }
      }
    })
    expect(input.options.legacy_unmapped).not.toBe(webView.options.legacy_unmapped)

    const withoutLegacy = services.serviceInputFromView({ ...webView, options: { proxy_redirect: false } })
    expect('legacy_unmapped' in withoutLegacy.options).toBe(false)

    const portInput = services.serviceInputFromView({
      kind: 'port',
      name: 'Game',
      entry_agent_id: 'local',
      enabled: true,
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25565, listen_mode: 'tcp' },
      backends: [{ host: '10.0.0.2', port: 25565 }],
      routing: { path_mode: 'auto' },
      options: { tuning: { proxy_protocol: { decode: true } }, legacy_unmapped: { proxy_egress_mode: 'socks' } }
    })
    expect(portInput.options.legacy_unmapped).toEqual({ proxy_egress_mode: 'socks' })
    expect(portInput.options.tuning).toEqual({ proxy_protocol: { decode: true } })
  })

  it('labels entries and lists the nodes a service runs on', () => {
    expect(services.serviceEntryLabel(webView)).toBe('https://media.example.com')
    expect(services.serviceEntryLabel({ kind: 'port', entry: { protocol: 'udp', listen_port: 30000, listen_port_end: 30100 } }))
      .toBe('UDP 0.0.0.0:30000-30100')
    expect(services.serviceAgentIds({ ...webView, service_agent_id: 'local' })).toEqual(['edge', 'local'])
  })

  it('creates distinct idempotency keys', () => {
    const first = services.newServiceIdempotencyKey()
    const second = services.newServiceIdempotencyKey()
    expect(first).toMatch(/^svc:/)
    expect(first).not.toBe(second)
  })
})

describe('dev mock traffic sorting and certificate agent_name parity', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    vi.unstubAllEnvs()
  })

  async function loadAreaMocks(flags = {}) {
    vi.resetModules()
    vi.stubEnv('DEV', true)
    vi.spyOn(globalThis, 'setTimeout').mockImplementation((callback, delay, ...args) => {
      if (Number(delay) < 2000) callback(...args)
      return 0
    })
    vi.stubGlobal('window', { setTimeout: globalThis.setTimeout })
    vi.stubGlobal('localStorage', {
      getItem: vi.fn((key) => (key === 'panel_dev_mock_flags' ? JSON.stringify(flags) : null)),
      setItem: vi.fn(),
      removeItem: vi.fn()
    })
    const [servicesMock, certsMock] = await Promise.all([
      import('./devMocks/areas/services.js'),
      import('./devMocks/areas/certs.js')
    ])
    return { servicesMock, certsMock }
  }

  it('sorts all matched mock services by cycle traffic with ID ascending tie-breaker before paging', async () => {
    const { servicesMock } = await loadAreaMocks({ trafficStatsEnabled: true })
    const allDesc = await servicesMock.fetchServicesPage({ sort: '-traffic', all: true })
    const page1 = await servicesMock.fetchServicesPage({ sort: '-traffic', page: 1, pageSize: 5 })
    const page2 = await servicesMock.fetchServicesPage({ sort: '-traffic', page: 2, pageSize: 5 })
    const allAsc = await servicesMock.fetchServicesPage({ sort: 'traffic', all: true })

    expect(allDesc.items.length).toBeGreaterThan(10)
    for (let i = 1; i < allDesc.items.length; i += 1) {
      const prev = allDesc.items[i - 1]
      const curr = allDesc.items[i]
      const prevBytes = prev.traffic?.used_bytes ?? 0
      const currBytes = curr.traffic?.used_bytes ?? 0
      expect(prevBytes).toBeGreaterThanOrEqual(currBytes)
      if (prevBytes === currBytes) expect(prev.id).toBeLessThan(curr.id)
    }
    expect(page1.items.map((item) => item.id)).toEqual(allDesc.items.slice(0, 5).map((item) => item.id))
    expect(page2.items.map((item) => item.id)).toEqual(allDesc.items.slice(5, 10).map((item) => item.id))

    for (let i = 1; i < allAsc.items.length; i += 1) {
      const prev = allAsc.items[i - 1]
      const curr = allAsc.items[i]
      const prevBytes = prev.traffic?.used_bytes ?? 0
      const currBytes = curr.traffic?.used_bytes ?? 0
      expect(prevBytes).toBeLessThanOrEqual(currBytes)
      if (prevBytes === currBytes) expect(prev.id).toBeLessThan(curr.id)
    }
  })

  it('falls back to default id ascending order and omits traffic when trafficStatsEnabled=false', async () => {
    const { servicesMock } = await loadAreaMocks({ trafficStatsEnabled: false })
    const page = await servicesMock.fetchServicesPage({ sort: '-traffic', page: 1, pageSize: 10 })
    const defaultPage = await servicesMock.fetchServicesPage({ page: 1, pageSize: 10 })

    expect(page.items.map((item) => item.id)).toEqual(defaultPage.items.map((item) => item.id))
    expect(page.items.every((item) => item.traffic === undefined)).toBe(true)
  })

  it('populates agent_name on mock certificates and supports agent_name sorting', async () => {
    const { certsMock } = await loadAreaMocks()
    const localCerts = await certsMock.fetchCertificates('local')
    const allPage = await certsMock.fetchCertificatesPage({ page: 1, pageSize: 50 })
    const ascPage = await certsMock.fetchCertificatesPage({ sort: 'agent_name', page: 1, pageSize: 50 })
    const descPage = await certsMock.fetchCertificatesPage({ sort: '-agent_name', page: 1, pageSize: 50 })

    expect(localCerts.length).toBeGreaterThan(0)
    expect(localCerts.every((cert) => cert.agent_id === 'local' && cert.agent_name === '本机 Agent')).toBe(true)
    expect(allPage.items.length).toBeGreaterThan(0)
    for (const cert of allPage.items) {
      expect(cert.agent_id).toBeTruthy()
      expect(cert.agent_name).toBeTruthy()
      if (cert.agent_id === 'local') expect(cert.agent_name).toBe('本机 Agent')
      if (cert.agent_id === 'edge-1') expect(cert.agent_name).toBe('边缘节点-01')
    }
    const ascNames = ascPage.items.map((cert) => cert.agent_name)
    const descNames = descPage.items.map((cert) => cert.agent_name)
    expect(ascNames).toEqual([...ascNames].sort((a, b) => a.toLowerCase().localeCompare(b.toLowerCase())))
    expect(descNames).toEqual([...descNames].sort((a, b) => b.toLowerCase().localeCompare(a.toLowerCase())))
  })
})
