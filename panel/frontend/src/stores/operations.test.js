// @vitest-environment node

import { beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({ fetch: vi.fn(), retry: vi.fn(), rollback: vi.fn(), dismiss: vi.fn() }))
vi.mock('../api/operations', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchOperationStatus: api.fetch,
    retryRevision: api.retry,
    rollbackRevision: api.rollback,
    dismissOperationStatus: api.dismiss
  }
})

const storeModule = await import('./operations.js')

describe('operation store', () => {
  beforeEach(() => {
    localStorage.clear()
    storeModule.resetOperations()
    api.fetch.mockReset()
    api.retry.mockReset()
    api.rollback.mockReset()
    api.dismiss.mockReset()
  })

  it('recovers from stream loss by querying the persisted status URL', async () => {
    storeModule.recordAcceptedOperation({
      operation_id: 'op-2', status_url: '/panel-api/operations/op-2', apply_status: 'pending'
    })
    api.fetch.mockResolvedValueOnce({ operation_id: 'op-2', apply_status: 'applied', ui_status: 'applied', terminal: true })
    const result = await storeModule.refreshOperation('op-2')
    expect(api.fetch).toHaveBeenCalledWith('/panel-api/operations/op-2')
    expect(result.ui_status).toBe('applied')
  })

  it('does not restore an operation from an in-flight response after identity reset', async () => {
    storeModule.recordAcceptedOperation({
      operation_id: 'op-old-identity', status_url: '/panel-api/operations/op-old-identity', apply_status: 'pending'
    })
    let resolveStatus
    api.fetch.mockImplementationOnce(() => new Promise(resolve => { resolveStatus = resolve }))

    const refresh = storeModule.refreshOperation('op-old-identity')
    storeModule.resetOperations()
    resolveStatus({ operation_id: 'op-old-identity', apply_status: 'failed', error_message: 'private failure' })

    await expect(refresh).resolves.toBeNull()
    expect(storeModule.useOperationsStore().get('op-old-identity')).toBeNull()
    expect(localStorage.getItem('nre.operations.v1')).toBeNull()
  })
})
