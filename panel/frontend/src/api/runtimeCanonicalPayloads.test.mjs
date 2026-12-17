// @vitest-environment node

import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'

describe('runtime canonical payloads', () => {
  let timeoutSpy

  beforeAll(() => {
    timeoutSpy = vi.spyOn(globalThis, 'setTimeout').mockImplementation((callback, _delay, ...args) => {
      callback(...args)
      return 0
    })
  })

  afterAll(() => {
    timeoutSpy.mockRestore()
  })

  it('calls egress profile CRUD endpoints', async () => {
    const { api } = await vi.importActual('./client.js')
    const requests = []
    const originalAdapter = api.defaults.adapter
    api.defaults.adapter = async (config) => {
      requests.push(config)
      if (config.method === 'get') {
        return {
          data: { profiles: [{ id: 17, name: 'office socks', type: 'socks', proxy_url: 'socks5://127.0.0.1:1080', enabled: true }] },
          status: 200,
          statusText: 'OK',
          headers: {},
          config
        }
      }
      return {
        data: { profile: { id: 17, ...(config.data ? JSON.parse(config.data) : {}) } },
        status: config.method === 'post' ? 201 : 200,
        statusText: 'OK',
        headers: {},
        config
      }
    }

    try {
      const runtime = await vi.importActual('./runtime.js')

      const profiles = await runtime.fetchEgressProfiles()
      const created = await runtime.createEgressProfile({
        name: 'office socks',
        type: 'socks',
        proxy_url: ' socks5://127.0.0.1:1080 ',
        enabled: true
      })
      const updated = await runtime.updateEgressProfile(17, {
        name: 'direct',
        type: 'direct',
        proxy_url: 'socks5://127.0.0.1:1080',
        enabled: false
      })
      await runtime.deleteEgressProfile(17)

      expect(profiles).toHaveLength(1)
      expect(created.proxy_url).toBe('socks5://127.0.0.1:1080')
      expect(updated.proxy_url).toBe('')
      expect(requests.map((request) => [request.method, request.url])).toEqual([
        ['get', '/egress-profiles'],
        ['post', '/egress-profiles'],
        ['put', '/egress-profiles/17'],
        ['delete', '/egress-profiles/17']
      ])
    } finally {
      api.defaults.adapter = originalAdapter
    }
  })

  it('dev mock egress profile CRUD preserves ordinary profile contracts', async () => {
    const devData = await vi.importActual('./devMocks/data.js')

    const before = await devData.fetchEgressProfiles()
    const created = await devData.createEgressProfile({
      name: 'office http',
      type: 'http',
      proxy_url: ' http://127.0.0.1:8080 ',
      enabled: true
    })
    const updated = await devData.updateEgressProfile(created.id, {
      name: 'direct',
      type: 'direct',
      proxy_url: 'http://127.0.0.1:8080',
      enabled: false
    })
    const deleted = await devData.deleteEgressProfile(created.id)
    const after = await devData.fetchEgressProfiles()

    expect(before.some((profile) => profile.id === created.id)).toBe(false)
    expect(created.type).toBe('http')
    expect(created.proxy_url).toBe('http://127.0.0.1:8080')
    expect(updated.type).toBe('direct')
    expect(updated.proxy_url).toBe('')
    expect(deleted.id).toBe(created.id)
    expect(after.some((profile) => profile.id === created.id)).toBe(false)
  })
})
