import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({ fetchServicesPage: vi.fn() }))

vi.mock('../../api', () => ({ fetchServicesPage: mocks.fetchServicesPage }))

import { SHARED_LOOKUP_MAX_PAGES, SHARED_LOOKUP_PAGE_SIZE, fetchServicesSharingListeners } from './serviceRelayFacts.js'

function servicesPage(total, page, pageSize = SHARED_LOOKUP_PAGE_SIZE) {
  const start = (page - 1) * pageSize
  const count = Math.max(0, Math.min(pageSize, total - start))
  return { items: Array.from({ length: count }, (_, index) => ({ id: start + index + 1 })), total, page, page_size: pageSize }
}

describe('fetchServicesSharingListeners', () => {
  beforeEach(() => {
    mocks.fetchServicesPage.mockReset()
  })

  it('looks up every listener with one batched request', async () => {
    mocks.fetchServicesPage.mockImplementation(async ({ page }) => servicesPage(3, page))

    const result = await fetchServicesSharingListeners([4, 9, 12, 30, 41])

    expect(mocks.fetchServicesPage).toHaveBeenCalledTimes(1)
    expect(mocks.fetchServicesPage).toHaveBeenCalledWith({ relayListenerIds: [4, 9, 12, 30, 41], page: 1, pageSize: SHARED_LOOKUP_PAGE_SIZE })
    expect(result.items.map((item) => item.id)).toEqual([1, 2, 3])
    expect(result.complete).toBe(true)
  })

  it('sends nothing without listeners', async () => {
    const result = await fetchServicesSharingListeners([])
    expect(mocks.fetchServicesPage).not.toHaveBeenCalled()
    expect(result).toEqual({ items: [], total: 0, complete: true })
  })

  it('pages through only while more services match than were read', async () => {
    mocks.fetchServicesPage.mockImplementation(async ({ page }) => servicesPage(SHARED_LOOKUP_PAGE_SIZE + 5, page))

    const result = await fetchServicesSharingListeners([1, 2])

    expect(mocks.fetchServicesPage.mock.calls.map(([params]) => params.page)).toEqual([1, 2])
    expect(result.items).toHaveLength(SHARED_LOOKUP_PAGE_SIZE + 5)
    expect(result.complete).toBe(true)
  })

  it('stops at the page bound and reports the lookup as incomplete', async () => {
    const total = SHARED_LOOKUP_PAGE_SIZE * (SHARED_LOOKUP_MAX_PAGES + 2)
    mocks.fetchServicesPage.mockImplementation(async ({ page }) => servicesPage(total, page))

    const result = await fetchServicesSharingListeners([1])

    expect(mocks.fetchServicesPage).toHaveBeenCalledTimes(SHARED_LOOKUP_MAX_PAGES)
    expect(result.items).toHaveLength(SHARED_LOOKUP_PAGE_SIZE * SHARED_LOOKUP_MAX_PAGES)
    expect(result.complete).toBe(false)
  })

  it('reports cut-off listener ids as incomplete', async () => {
    mocks.fetchServicesPage.mockImplementation(async ({ page }) => servicesPage(1, page))
    const result = await fetchServicesSharingListeners([1], { idsTruncated: true })
    expect(result.complete).toBe(false)
  })
})
