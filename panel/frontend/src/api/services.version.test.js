import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from './client'
import {
  updateService, patchService, deleteService, retryService, completeServiceCutover, cancelServiceCutover,
  previewService, batchServices, fetchServiceHistory, restoreService, createService
} from './services'
import { batchInput } from '../components/service/editor/serviceChanges'

vi.mock('./client', () => ({
  longRunningRequest: { timeout: 0 },
  api: { get: vi.fn(), put: vi.fn(), patch: vi.fn(), delete: vi.fn(), post: vi.fn() }
}))

const headers = { 'If-Match': '"original"', 'If-Service-Plan': 'plan', 'Idempotency-Key': 'fixed' }
const options = { version: 'original', planToken: 'plan', idempotencyKey: 'fixed' }

describe('service version HTTP contract', () => {
  beforeEach(() => {
    for (const request of Object.values(api)) request.mockReset().mockResolvedValue({ data: { service: { id: 7, version: 'next' } } })
  })

  it('binds version and plan to partial and full writes, retries, cutovers and deletion', async () => {
    await updateService(7, { name: 'site' }, options)
    await patchService(7, { enabled: false }, options)
    await deleteService(7, options)
    await retryService(7, options)
    await completeServiceCutover(7, options)
    await cancelServiceCutover(7, options)
    for (const method of ['put', 'patch', 'delete', 'post']) {
      for (const call of api[method].mock.calls) expect(call.at(-1).headers).toEqual(headers)
    }
    await createService({}, { planToken: 'plan' })
    expect(api.post.mock.calls.at(-1).at(-1).headers).toEqual({ 'If-Service-Plan': 'plan' })
  })

  it('binds the action preview without writing or sending a plan token', async () => {
    api.post.mockResolvedValueOnce({ data: { preview: { valid: true, version: 'v', plan_token: 'token', impact: { connection_impact: true } } } })
    const preview = await previewService({}, { id: 7, version: 'v', action: 'cutover/complete' })
    expect(preview).toMatchObject({ version: 'v', plan_token: 'token', impact: { connection_impact: true } })
    expect(api.post).toHaveBeenCalledWith('/services/preview', {}, { timeout: 0, params: { id: 7, action: 'cutover/complete' }, headers: { 'If-Match': '"v"' } })
  })

  it('keeps individual batch versions and mixed outcomes', async () => {
    api.post.mockResolvedValueOnce({ data: { batch: { items: [{ id: 7, ok: true }, { id: 8, ok: false, error: 'conflict' }] } } })
    const input = batchInput('disable', [{ id: 7, version: 'A' }, { id: 8, version: 'B' }], { 7: 'P1', 8: 'P2' })
    const result = await batchServices(input.action, input.ids, input)
    expect(api.post.mock.calls[0][1]).toEqual({ ids: [7, 8], action: 'disable', versions: { 7: 'A', 8: 'B' }, plan_tokens: { 7: 'P1', 8: 'P2' } })
    expect(result.items[1]).toMatchObject({ id: 8, ok: false, error: 'conflict' })
  })

  it('does not confuse a historical restore target with the current version', async () => {
    api.get.mockResolvedValueOnce({ data: { history: { current_version: 'original', items: [] }, can_restore: true } })
    expect(await fetchServiceHistory(7)).toMatchObject({ current_version: 'original', can_restore: true })
    await restoreService(7, 'prior', { version: 'original', preview: true })
    const result = await restoreService(7, 'prior', options)
    expect(api.post.mock.calls[0][1]).toEqual({ version: 'prior', preview: true })
    expect(api.post.mock.calls[1]).toEqual(['/services/7/restore', { version: 'prior', preview: false }, { timeout: 0, headers }])
    expect(result.service.version).toBe('next')
  })
})
