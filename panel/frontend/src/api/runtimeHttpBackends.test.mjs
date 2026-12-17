import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createService, fetchHTTPBackendProviders, fetchRules } from './runtime.js'

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }))
vi.mock('./client', () => ({ api: mocks, longRunningRequest: { timeout: 0 } }))
vi.mock('../stores/operations', () => ({ recordAcceptedOperation: vi.fn() }))

describe('HTTP backend API wire contract', () => {
  beforeEach(() => {
    mocks.get.mockReset()
    mocks.post.mockReset()
  })

  it('preserves URL entries and canonical provider references in the deprecated rule projection', async () => {
    mocks.get.mockResolvedValue({
      data: {
        services: [{
          id: 7,
          kind: 'web',
          entry_agent_id: 'edge-a',
          entry: { frontend_url: 'https://media.example.com' },
          backends: [
            { url: ' https://origin.example.net ' },
            { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator', provider_id: 'default' } }
          ]
        }]
      }
    })

    const rules = await fetchRules('edge-a')
    expect(rules[0].backends).toEqual([
      { url: 'https://origin.example.net' },
      {
        kind: 'plugin_provider',
        plugin_provider: { instance_id: 'accelerator', provider_id: 'default' }
      }
    ])
    expect(rules[0].backends[0]).not.toHaveProperty('kind')
  })

  it('does not retag URL entries while sending a provider backend in a web service', async () => {
    mocks.post.mockResolvedValue({ data: { service: { id: 8, kind: 'web', backends: [] } } })
    const backends = [
      { url: 'https://origin.example.net' },
      { kind: 'plugin_provider', plugin_provider: { instance_id: 'accelerator', provider_id: 'default' } }
    ]
    await createService({
      kind: 'web',
      entry_agent_id: 'edge-a',
      entry: { frontend_url: 'https://media.example.com' },
      backends
    })

    expect(mocks.post.mock.calls[0][0]).toBe('/services')
    expect(mocks.post.mock.calls[0][1].backends).toEqual(backends)
  })

  it('loads only the safe provider catalog projection for the selected Agent', async () => {
    const providers = [{
      instance_id: 'accelerator', provider_id: 'default', display_name: '加速源',
      agent_id: 'edge/a', ready_generation: 'generation-3', state: 'active'
    }]
    mocks.get.mockResolvedValue({ data: { providers } })

    await expect(fetchHTTPBackendProviders('edge/a')).resolves.toEqual(providers)
    expect(mocks.get).toHaveBeenCalledWith('/agents/edge%2Fa/http-backend-providers')
  })
})
