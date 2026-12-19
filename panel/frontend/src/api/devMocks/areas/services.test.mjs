// @vitest-environment node

import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { serviceInputFromView } from '../../serviceModel.js'

let timeoutSpy
let deferred = []

beforeAll(() => {
  // Mock latency resolves immediately; settle timers (agent apply) are
  // collected so tests can observe the pending state first.
  timeoutSpy = vi.spyOn(globalThis, 'setTimeout').mockImplementation((callback, delay, ...args) => {
    if (Number(delay) >= 2000) {
      deferred.push(() => callback(...args))
      return 0
    }
    callback(...args)
    return 0
  })
  vi.stubGlobal('window', { setTimeout: globalThis.setTimeout })
})

afterAll(() => {
  timeoutSpy.mockRestore()
  vi.unstubAllGlobals()
})

vi.stubGlobal('localStorage', { getItem: vi.fn(() => null), setItem: vi.fn(), removeItem: vi.fn() })

async function loadMocks() {
  vi.resetModules()
  vi.stubEnv('DEV', true)
  deferred = []
  return import('../index.js')
}

function settle() {
  const pending = deferred
  deferred = []
  pending.forEach((run) => run())
}

describe('dev mock service center', () => {
  let mocks
  beforeEach(async () => {
    mocks = await loadMocks()
  })

  it('lists both kinds with counts, filters and paging', async () => {
    const all = await mocks.fetchServicesPage({ page: 1, pageSize: 10 })
    const web = await mocks.fetchServicesPage({ kind: 'web', page: 1, pageSize: 10 })
    const port = await mocks.fetchServicesPage({ kind: 'port', agentId: 'local', page: 1, pageSize: 100 })

    expect(all.items).toHaveLength(10)
    expect(all.counts.all).toBe(all.counts.web + all.counts.port)
    expect(all.counts.web).toBeGreaterThan(0)
    expect(all.counts.port).toBeGreaterThan(0)
    expect(web.items.every((service) => service.kind === 'web')).toBe(true)
    expect(web.counts).toEqual(all.counts)
    expect(port.items.every((service) => service.kind === 'port')).toBe(true)
    expect(port.items.map((service) => service.entry.listen_mode)).toEqual(expect.arrayContaining(['tcp', 'tls_sni', 'proxy']))
  })

  it('filters relay_listener_id by any of a comma list', async () => {
    const usesListener = (service, id) => (service.routing?.relay_layers || []).some((layer) => layer.some((item) => Number(item) === id))
      || Number(service.routing?.managed_listener_id) === id
    const one = await mocks.fetchServicesPage({ relayListenerId: 1, page: 1, pageSize: 100 })
    const two = await mocks.fetchServicesPage({ relayListenerId: 2, page: 1, pageSize: 100 })
    const both = await mocks.fetchServicesPage({ relayListenerIds: [1, 2], page: 1, pageSize: 100 })

    expect(one.items.length).toBeGreaterThan(0)
    expect(two.items.length).toBeGreaterThan(0)
    expect(one.items.every((service) => usesListener(service, 1))).toBe(true)
    expect(both.items.every((service) => usesListener(service, 1) || usesListener(service, 2))).toBe(true)
    expect(new Set(both.items.map((service) => service.id))).toEqual(new Set([...one.items, ...two.items].map((service) => service.id)))
    expect(both.total).toBe(both.items.length)
  })

  it('covers every observable status', async () => {
    const statuses = new Set((await mocks.fetchAllServices()).map((service) => service.status))
    for (const status of ['active', 'pending', 'degraded', 'failed', 'disabled', 'blocked', 'deleting']) {
      expect(statuses.has(status), status).toBe(true)
    }
    const cutover = (await mocks.fetchAllServices()).find((service) => service.cutover)
    expect(cutover.cutover).toMatchObject({ mode: 'parallel', awaiting_completion: true })
  })

  it('creates a web service and a port service that become active after apply', async () => {
    const web = await mocks.createService({
      kind: 'web',
      entry_agent_id: 'local',
      entry: { frontend_url: 'https://new-site.example.com' },
      backends: [{ url: 'http://127.0.0.1:8096' }]
    })
    const port = await mocks.createService({
      kind: 'port',
      entry_agent_id: 'local',
      entry: { protocol: 'tcp', listen_port: 40123 },
      backends: [{ host: '10.0.0.9', port: 22 }]
    })

    expect(web.service).toMatchObject({ kind: 'web', status: 'pending' })
    expect(web.plan.certificate).toMatchObject({ action: 'issue', domain: 'new-site.example.com' })
    expect(port.service).toMatchObject({ kind: 'port', status: 'pending' })
    settle()
    expect((await mocks.fetchService(web.service.id)).status).toBe('active')
    const listed = await mocks.fetchServicesPage({ q: 'new-site', page: 1, pageSize: 20 })
    expect(listed.items.map((service) => service.id)).toEqual([web.service.id])
  })

  it('rejects field errors and entry conflicts like the backend', async () => {
    const invalid = await mocks.createService({ kind: 'web', entry_agent_id: 'local', entry: { frontend_url: 'ftp://x' }, backends: [] })
      .catch((error) => error)
    const conflict = await mocks.createService({
      kind: 'port', entry_agent_id: 'local', entry: { protocol: 'tcp', listen_port: 25565 }, backends: [{ host: '10.0.0.1', port: 1 }]
    }).catch((error) => error)
    const range = await mocks.previewService({
      kind: 'port', entry_agent_id: 'local', entry: { protocol: 'udp', listen_port: 1000, listen_port_end: 3000, listen_mode: 'tls_sni' }, backends: [{ host: 'a', port: 1 }]
    })

    expect(invalid).toMatchObject({ status: 400, code: 'validation_failed' })
    expect(Object.keys(invalid.fieldErrors)).toEqual(expect.arrayContaining(['entry.frontend_url', 'backends']))
    expect(conflict).toMatchObject({ status: 409, code: 'service_conflict', conflict: true })
    expect(conflict.fieldErrors['entry.listen_port']).toContain('25565')
    expect(range.valid).toBe(false)
    expect(range.errors.map((item) => item.field)).toEqual(expect.arrayContaining(['entry.listen_port_end', 'entry.listen_mode']))
  })

  it('previews a relay path without persisting', async () => {
    const before = (await mocks.fetchAllServices()).length
    const preview = await mocks.previewService({
      kind: 'web',
      entry_agent_id: 'edge-1',
      service_agent_id: 'local',
      entry: { frontend_url: 'http://relay.example.com' },
      backends: [{ url: 'http://192.168.1.10:80' }]
    })

    expect(preview.valid).toBe(true)
    expect(preview.plan.path).toMatchObject({ mode: 'relay', dial_agent_id: 'local' })
    expect(preview.plan.listener).toMatchObject({ action: 'create', agent_id: 'local', shared: false })
    expect((await mocks.fetchAllServices()).length).toBe(before)
  })

  it('replays an idempotent create', async () => {
    const input = { kind: 'web', entry_agent_id: 'local', entry: { frontend_url: 'http://once.example.com' }, backends: [{ url: 'http://127.0.0.1:1' }] }
    const first = await mocks.createService(input, { idempotencyKey: 'k-1' })
    const second = await mocks.createService(input, { idempotencyKey: 'k-1' })

    expect(second.service.id).toBe(first.service.id)
    expect(second.replayed).toBe(true)
  })

  it('moves an entry with a parallel cutover that waits for completion', async () => {
    const created = await mocks.createService({
      kind: 'web',
      entry_agent_id: 'local',
      entry: { frontend_url: 'http://move.example.com' },
      backends: [{ url: 'http://127.0.0.1:2' }],
      options: { legacy_unmapped: { custom_flag: 'preserved' } }
    })
    settle()
    const view = await mocks.fetchService(created.service.id)
    const input = serviceInputFromView(view)
    const updated = await mocks.updateService(view.id, { ...input, entry_agent_id: 'edge-1', cutover_mode: 'parallel' })

    expect(updated.plan.cutover).toMatchObject({ mode: 'parallel', from_agent_id: 'local', to_agent_id: 'edge-1' })
    expect(updated.service.cutover).toMatchObject({ awaiting_completion: true })
    expect(updated.service.options.legacy_unmapped).toEqual({ custom_flag: 'preserved' })
    settle()
    expect((await mocks.fetchService(view.id)).cutover).toBeTruthy()
    expect((await mocks.fetchService(view.id)).options.legacy_unmapped).toEqual({ custom_flag: 'preserved' })
    await mocks.completeServiceCutover(view.id)
    settle()
    expect((await mocks.fetchService(view.id)).cutover).toBeUndefined()
    await expect(mocks.cancelServiceCutover(view.id)).rejects.toMatchObject({ status: 400 })
  })

  it('patches metadata without a revision and toggles enabled with one', async () => {
    const [first] = await mocks.fetchAllServices({ kind: 'web', agentId: 'local' })
    const renamed = await mocks.patchService(first.id, { name: 'Renamed', tags: ['x'] })
    const disabled = await mocks.patchService(first.id, { enabled: false })

    expect(renamed.service_operation).toBeNull()
    expect(renamed.service).toMatchObject({ name: 'Renamed', tags: ['x'] })
    expect(disabled.service_operation).toBeTruthy()
    expect(disabled.service.status).toBe('disabled')
  })

  it('deletes through the deleting state and batches per item', async () => {
    const services = await mocks.fetchAllServices({ kind: 'port', agentId: 'local' })
    const deleting = await mocks.deleteService(services[0].id)
    expect(deleting.service.status).toBe('deleting')
    settle()
    await expect(mocks.fetchService(services[0].id)).rejects.toMatchObject({ status: 404, notFound: true })

    const batch = await mocks.batchServices('disable', [services[1].id, 999999])
    expect(batch).toMatchObject({ action: 'disable', succeeded: 1, failed: 1 })
    expect(batch.items[1]).toMatchObject({ id: 999999, ok: false })
  })

  it('diagnoses tcp services on the entry node and rejects udp', async () => {
    const services = await mocks.fetchAllServices({ kind: 'port' })
    const tcp = services.find((service) => service.entry.protocol === 'tcp' && service.enabled)
    const udp = services.find((service) => service.entry.protocol === 'udp' && service.enabled)

    const task = await mocks.diagnoseService(tcp.id)
    expect(task).toMatchObject({ agent_id: tcp.entry_agent_id })
    expect((await mocks.fetchAgentTask(task.agent_id, task.task_id)).ok).toBe(true)
    await expect(mocks.diagnoseService(udp.id)).rejects.toMatchObject({ status: 400 })
  })
})
