// @vitest-environment node

import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'

let timeoutSpy

beforeAll(() => {
  timeoutSpy = vi.spyOn(globalThis, 'setTimeout').mockImplementation((callback, _delay, ...args) => {
    callback(...args)
    return 0
  })
})

afterAll(() => timeoutSpy.mockRestore())

vi.stubGlobal('localStorage', {
  getItem: vi.fn(() => null),
  setItem: vi.fn(),
  removeItem: vi.fn()
})

async function loadDevMocks() {
  vi.resetModules()
  return import('./data.js')
}

describe('dev mock list search', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.stubEnv('DEV', true)
  })

  it('filters port services by the protocol tag without matching every entry', async () => {
    const api = await loadDevMocks()
    const all = await api.fetchServicesPage({ kind: 'port', page: 1, pageSize: 100 })
    const tcp = await api.fetchServicesPage({ kind: 'port', page: 1, pageSize: 100, tag: 'TCP' })
    const udp = await api.fetchServicesPage({ kind: 'port', page: 1, pageSize: 100, tag: 'UDP' })

    expect(all.total).toBeGreaterThan(0)
    expect(tcp.total).toBeGreaterThan(0)
    expect(tcp.total).toBeLessThan(all.total)
    expect(tcp.items.every((service) => service.entry.protocol === 'tcp')).toBe(true)

    expect(udp.total).toBeGreaterThan(0)
    expect(udp.total).toBeLessThan(all.total)
    expect(udp.items.every((service) => service.entry.protocol === 'udp')).toBe(true)
  })

  it('matches listen port, name, frontend URL and tags in the q search', async () => {
    const api = await loadDevMocks()
    const byPort = await api.fetchServicesPage({ kind: 'port', page: 1, pageSize: 50, q: '25565' })
    expect(byPort.total).toBeGreaterThan(0)
    expect(byPort.items.some((service) => Number(service.entry.listen_port) === 25565)).toBe(true)

    const byTag = await api.fetchServicesPage({ page: 1, pageSize: 50, q: 'game' })
    expect(byTag.total).toBeGreaterThan(0)

    const byURL = await api.fetchServicesPage({ kind: 'web', page: 1, pageSize: 50, q: 'media.example.com' })
    expect(byURL.items.some((service) => service.entry.frontend_url === 'https://media.example.com')).toBe(true)
  })

  it('indexes node display names, backend host:port, port ranges, protocol, listen mode, and supports multi-token AND search', async () => {
    const api = await loadDevMocks()

    // Node display name ("边缘节点-01" is edge-1's display name)
    const byNodeName = await api.fetchServicesPage({ page: 1, pageSize: 50, q: '边缘节点-01' })
    expect(byNodeName.total).toBeGreaterThan(0)
    expect(byNodeName.items.every((service) => service.nodes.some((n) => n.name === '边缘节点-01'))).toBe(true)

    // Multi-token AND search combining node display name + service name
    const byNodeAndName = await api.fetchServicesPage({ page: 1, pageSize: 50, q: '边缘节点-01 jellyfin' })
    expect(byNodeAndName.total).toBeGreaterThan(0)
    expect(byNodeAndName.items.some((service) => service.entry.frontend_url === 'https://jf.example.com')).toBe(true)

    // Non-matching second token yields zero results (AND semantics)
    const byMismatchedTokens = await api.fetchServicesPage({ page: 1, pageSize: 50, q: '边缘节点-01 nonexistent-token-xyz' })
    expect(byMismatchedTokens.total).toBe(0)

    // Backend host:port search
    const byBackendHostPort = await api.fetchServicesPage({ page: 1, pageSize: 50, q: '192.168.1.20:25565' })
    expect(byBackendHostPort.items.some((service) => service.name === 'Minecraft 服务器')).toBe(true)

    // Port range end + protocol multi-token search
    const byPortEndAndProto = await api.fetchServicesPage({ page: 1, pageSize: 50, q: 'udp 30100' })
    expect(byPortEndAndProto.items.some((service) => service.entry.listen_port_end === 30100)).toBe(true)

    const byRangeLiteral = await api.fetchServicesPage({ page: 1, pageSize: 50, q: '30000-30100' })
    expect(byRangeLiteral.items.some((service) => service.entry.listen_port === 30000 && service.entry.listen_port_end === 30100)).toBe(true)

    // Listen mode search (tls_sni, proxy)
    const bySniMode = await api.fetchServicesPage({ page: 1, pageSize: 50, q: 'tls_sni 8443' })
    expect(bySniMode.items.some((service) => service.entry.listen_mode === 'tls_sni')).toBe(true)

    const byProxyMode = await api.fetchServicesPage({ page: 1, pageSize: 50, q: 'proxy 1080' })
    expect(byProxyMode.items.some((service) => service.entry.listen_mode === 'proxy')).toBe(true)
  })
})
