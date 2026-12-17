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
})
