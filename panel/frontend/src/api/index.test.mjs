// @vitest-environment node

import { beforeEach, describe, expect, it, vi } from 'vitest'
import { buildAgentListParams } from './listContracts.js'

it('keeps independent agent filters in the server query including explicit false upgrade', () => {
  const filters = { connection: 'offline', sync: 'failed', upgrade: false, offlineFor: 86400, q: 'branch', tag: 'west' }
  const params = buildAgentListParams(filters)
  expect(params).toEqual({ connection: 'offline', sync: 'failed', upgrade: '0', offline_for: '86400', q: 'branch', tag: 'west', page: 1, page_size: 20 })
  expect(buildAgentListParams(params)).toEqual(params)
  expect(buildAgentListParams({ ...filters, connection: 'unknown', sync: 'bad', offlineFor: -1, upgrade: undefined }))
    .toEqual({ page: 1, page_size: 20, q: 'branch', tag: 'west' })
})

const runtimeVerifyToken = vi.fn(async () => true)
const devRuntimeVerifyToken = vi.fn(async () => true)
const runtimeFetchTrafficPolicy = vi.fn(async () => ({ direction: 'both' }))
const devRuntimeFetchTrafficPolicy = vi.fn(async () => ({ direction: 'both' }))
const runtimeUpdateTrafficPolicy = vi.fn(async () => ({ direction: 'rx' }))
const devRuntimeUpdateTrafficPolicy = vi.fn(async () => ({ direction: 'rx' }))
const runtimeFetchTrafficSummary = vi.fn(async () => ({ used_bytes: 0 }))
const devRuntimeFetchTrafficSummary = vi.fn(async () => ({ used_bytes: 0 }))
const runtimeFetchTrafficTrend = vi.fn(async () => [])
const devRuntimeFetchTrafficTrend = vi.fn(async () => [])
const runtimeCalibrateTraffic = vi.fn(async () => ({ used_bytes: 100 }))
const devRuntimeCalibrateTraffic = vi.fn(async () => ({ used_bytes: 100 }))
const runtimeCleanupTraffic = vi.fn(async () => ({ deleted_rows: 1 }))
const devRuntimeCleanupTraffic = vi.fn(async () => ({ deleted_rows: 1 }))
const runtimeFetchTrafficAggregate = vi.fn(async () => ({ agents: [] }))
const devRuntimeFetchTrafficAggregate = vi.fn(async () => ({ agents: [] }))

vi.mock('./runtime.js', () => ({
  verifyToken: runtimeVerifyToken,
  fetchTrafficPolicy: runtimeFetchTrafficPolicy,
  updateTrafficPolicy: runtimeUpdateTrafficPolicy,
  fetchTrafficSummary: runtimeFetchTrafficSummary,
  fetchTrafficTrend: runtimeFetchTrafficTrend,
  calibrateTraffic: runtimeCalibrateTraffic,
  cleanupTraffic: runtimeCleanupTraffic,
  fetchTrafficAggregate: runtimeFetchTrafficAggregate
}))

vi.mock('./devRuntime.js', () => ({
  verifyToken: devRuntimeVerifyToken,
  fetchTrafficPolicy: devRuntimeFetchTrafficPolicy,
  updateTrafficPolicy: devRuntimeUpdateTrafficPolicy,
  fetchTrafficSummary: devRuntimeFetchTrafficSummary,
  fetchTrafficTrend: devRuntimeFetchTrafficTrend,
  calibrateTraffic: devRuntimeCalibrateTraffic,
  cleanupTraffic: devRuntimeCleanupTraffic,
  fetchTrafficAggregate: devRuntimeFetchTrafficAggregate
}))

describe('api facade', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('delegates verifyToken to the selected runtime implementation', async () => {
    const api = await import('./index.js')

    const result = await api.verifyToken('panel-secret')

    expect(result).toBe(true)
    if (import.meta.env.DEV) {
      expect(devRuntimeVerifyToken).toHaveBeenCalledWith('panel-secret')
      expect(runtimeVerifyToken).not.toHaveBeenCalled()
      return
    }
    expect(runtimeVerifyToken).toHaveBeenCalledWith('panel-secret')
    expect(devRuntimeVerifyToken).not.toHaveBeenCalled()
  })

  it('does not expose the legacy token ref bridge', async () => {
    const api = await import('./index.js')

    expect('setApiTokenRef' in api).toBe(false)
  })

  it('exports traffic API helpers through the selected runtime implementation', async () => {
    const api = await import('./index.js')

    await api.fetchTrafficPolicy('edge/1')
    await api.updateTrafficPolicy('edge/1', { direction: 'rx' })
    await api.fetchTrafficSummary('edge/1')
    await api.fetchTrafficTrend('edge/1', { granularity: 'day' })
    await api.calibrateTraffic('edge/1', { used_bytes: 123 })
    await api.cleanupTraffic('edge/1')
    await api.fetchTrafficAggregate('edge/1', 'day')

    const selected = import.meta.env.DEV
      ? {
          fetchTrafficPolicy: devRuntimeFetchTrafficPolicy,
          updateTrafficPolicy: devRuntimeUpdateTrafficPolicy,
          fetchTrafficSummary: devRuntimeFetchTrafficSummary,
          fetchTrafficTrend: devRuntimeFetchTrafficTrend,
          calibrateTraffic: devRuntimeCalibrateTraffic,
          cleanupTraffic: devRuntimeCleanupTraffic,
          fetchTrafficAggregate: devRuntimeFetchTrafficAggregate
        }
      : {
          fetchTrafficPolicy: runtimeFetchTrafficPolicy,
          updateTrafficPolicy: runtimeUpdateTrafficPolicy,
          fetchTrafficSummary: runtimeFetchTrafficSummary,
          fetchTrafficTrend: runtimeFetchTrafficTrend,
          calibrateTraffic: runtimeCalibrateTraffic,
          cleanupTraffic: runtimeCleanupTraffic,
          fetchTrafficAggregate: runtimeFetchTrafficAggregate
        }

    expect(selected.fetchTrafficPolicy).toHaveBeenCalledWith('edge/1')
    expect(selected.updateTrafficPolicy).toHaveBeenCalledWith('edge/1', { direction: 'rx' })
    expect(selected.fetchTrafficSummary).toHaveBeenCalledWith('edge/1')
    expect(selected.fetchTrafficTrend).toHaveBeenCalledWith('edge/1', { granularity: 'day' })
    expect(selected.calibrateTraffic).toHaveBeenCalledWith('edge/1', { used_bytes: 123 })
    expect(selected.cleanupTraffic).toHaveBeenCalledWith('edge/1')
    expect(selected.fetchTrafficAggregate).toHaveBeenCalledWith('edge/1', 'day')
  })

  it('exports traffic aggregate from the actual development runtime', async () => {
    const devRuntime = await vi.importActual('./devRuntime.js')

    expect(devRuntime.fetchTrafficAggregate).toEqual(expect.any(Function))
  })

  it('exposes the service center and no rule-era writes from both runtimes', async () => {
    const api = await import('./index.js')
    const devRuntime = await vi.importActual('./devRuntime.js')
    const runtime = await vi.importActual('./runtime.js')
    const serviceFunctions = [
      'fetchServicesPage', 'fetchAllServices', 'fetchService', 'previewService', 'preflightService', 'createService', 'updateService',
      'patchService', 'deleteService', 'retryService', 'diagnoseService', 'completeServiceCutover',
      'cancelServiceCutover', 'batchServices'
    ]
    const removed = [
      'createRule', 'updateRule', 'deleteRule', 'diagnoseRule', 'createL4Rule', 'updateL4Rule', 'deleteL4Rule',
      'diagnoseL4Rule', 'fetchAccessServices', 'fetchAccessService', 'createAccessService', 'updateAccessService',
      'correctAccessService', 'retryAccessService', 'deleteAccessService', 'confirmAccessServiceClient',
      'retireAccessService', 'abandonAccessService'
    ]

    for (const name of serviceFunctions) {
      expect(api[name], `facade ${name}`).toEqual(expect.any(Function))
      expect(devRuntime[name], `dev ${name}`).toEqual(expect.any(Function))
      expect(runtime[name], `runtime ${name}`).toEqual(expect.any(Function))
    }
    for (const name of removed) {
      expect(name in api, `facade ${name}`).toBe(false)
      expect(name in devRuntime, `dev ${name}`).toBe(false)
      expect(name in runtime, `runtime ${name}`).toBe(false)
    }
  })
})

describe('runtime traffic APIs', () => {
  it('calls traffic backend routes with encoded agent ids and query params', async () => {
    vi.resetModules()
    const { api: runtimeClient } = await vi.importActual('./client.js')
    const calls = []
    runtimeClient.defaults.adapter = async (config) => {
      calls.push({
        method: config.method,
        url: config.url,
        data: config.data
      })
      if (config.url.includes('traffic-policy') && config.method === 'get') {
        return { data: { policy: { direction: 'both' } }, status: 200, statusText: 'OK', headers: {}, config }
      }
      if (config.url.includes('traffic-policy') && config.method === 'patch') {
        return { data: { policy: { direction: 'rx' } }, status: 200, statusText: 'OK', headers: {}, config }
      }
      if (config.url.includes('traffic-summary')) {
        return { data: { summary: { used_bytes: 10 } }, status: 200, statusText: 'OK', headers: {}, config }
      }
      if (config.url.includes('traffic-trend')) {
        return { data: { points: [{ bucket_start: '2026-05-03T00:00:00Z' }] }, status: 200, statusText: 'OK', headers: {}, config }
      }
      if (config.url.includes('traffic-calibration')) {
        return { data: { summary: { used_bytes: 123 } }, status: 200, statusText: 'OK', headers: {}, config }
      }
      return { data: { result: { deleted_rows: 1 } }, status: 200, statusText: 'OK', headers: {}, config }
    }

    const runtime = await vi.importActual('./runtime.js')

    await runtime.fetchTrafficPolicy('edge/1')
    await runtime.updateTrafficPolicy('edge/1', { direction: 'rx' })
    await runtime.fetchTrafficSummary('edge/1')
    await runtime.fetchTrafficTrend('edge/1', {
      granularity: 'day',
      from: '2026-05-01T00:00:00Z',
      to: '',
      scope_type: 'http_rule',
      scope_id: '7'
    })
    await runtime.calibrateTraffic('edge/1', { used_bytes: 123 })
    await runtime.cleanupTraffic('edge/1')

    expect(calls.map((call) => `${call.method} ${call.url}`)).toEqual([
      'get /agents/edge%2F1/traffic-policy',
      'patch /agents/edge%2F1/traffic-policy',
      'get /agents/edge%2F1/traffic-summary',
      'get /agents/edge%2F1/traffic-trend?granularity=day&from=2026-05-01T00%3A00%3A00Z&scope_type=http_rule&scope_id=7',
      'post /agents/edge%2F1/traffic-calibration',
      'post /agents/edge%2F1/traffic-cleanup'
    ])
    expect(JSON.parse(calls[1].data)).toEqual({ direction: 'rx' })
    expect(JSON.parse(calls[4].data)).toEqual({ used_bytes: 123 })
    expect(calls[5].data == null || calls[5].data === '').toBe(true)
  })
})
