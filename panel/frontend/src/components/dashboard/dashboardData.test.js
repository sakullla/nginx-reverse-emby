import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { fetchDashboardAttention as fetchFixture } from '../../api/devMocks/areas/dashboard.js'
import { fetchServicesPage } from '../../api/devMocks/areas/services.js'
import { fetchDashboardAttention } from '../../api'
import { useAttention } from '../../hooks/useAttention'
import { buildAttentionItems, relatedServices } from './attentionItems'

vi.mock('../../api', () => ({ fetchDashboardAttention: vi.fn() }))

afterEach(() => vi.clearAllMocks())

describe('overview service membership', () => {
  it('opens exactly the 49 failed and one degraded service across pages and sorts, independently of 36 held changes', async () => {
    const snapshot = await fetchFixture()
    const { impaired, blocked, attention } = snapshot.services
    const rows = buildAttentionItems(snapshot)
    const ids = refs => new Set(refs.map(ref => ref.id))
    const open = async (key, sort) => {
      const row = rows.find(item => item.key === key)
      const query = new URL(row.to, 'https://panel.test').searchParams
      const items = []
      for (let page = 1; items.length < row.count; page++) {
        const result = await fetchServicesPage({ status: query.get('status'), page, pageSize: 20, sort })
        expect(result.total).toBe(row.count)
        expect(result.items.length).toBeGreaterThan(0)
        items.push(...result.items)
      }
      return items
    }
    const issues = await open('services', 'name')
    expect(issues.filter(item => item.status === 'failed')).toHaveLength(49)
    expect(issues.filter(item => item.status === 'degraded')).toHaveLength(1)
    expect(ids(issues)).toEqual(ids(impaired))
    expect(ids(await open('services', '-name'))).toEqual(ids(impaired))
    const held = await open('undelivered', '-name')
    expect(held).toHaveLength(36)
    expect(ids(held)).toEqual(ids(blocked))
    expect(held.every(item => item.status === 'blocked')).toBe(true)
    expect(attention.length).toBeGreaterThan(impaired.length + blocked.length)
    const other = rows.find(item => item.key === 'review')
    expect(other.to).toBe('/services/1')
    const all = await fetchServicesPage({ status: 'attention', pageSize: 100, page: 1 })
    expect(ids(all.items)).toEqual(ids(attention))
    expect(all.items.find(item => item.id === 1)?.health.targets[1].status_code).toBe(503)
    expect(relatedServices(rows)).toHaveLength(ids([
      ...impaired, ...other.references, ...snapshot.offline.affected_services, ...snapshot.blocked.affected_services
    ]).size)
  })

  it('does not join a newer node page with different IDs to an older affected set', () => {
    const rows = buildAttentionItems({
      offline: { count: 1, agent_ids: ['old'], affected_services: [{ id: 8 }] },
      blocked: { count: 1, agent_ids: ['quota'], affected_services: [{ id: 9 }] }
    }, { offline: { count: 1, nodes: [{ id: 'new' }] } })
    expect(rows[0]).toMatchObject({ to: '/agents/new', affected: null })
    expect(relatedServices(rows)).toEqual([])
  })

  it('retains the last good snapshot and timestamp on a failed refresh, then replaces it on recovery', async () => {
    const original = { ok: true, services: { total: 4 } }
    const changed = { ok: true, services: { total: 3 } }
    fetchDashboardAttention.mockResolvedValueOnce(original).mockResolvedValueOnce({ ok: false }).mockResolvedValueOnce(changed)
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    let query
    const wrapper = mount({
      setup() { query = useAttention() },
      render() { return null }
    }, { global: { plugins: [[VueQueryPlugin, { queryClient }]] } })
    try {
      await flushPromises()
      const time = query.dataUpdatedAt.value
      expect(time).toBeGreaterThan(0)
      await query.refetch()
      expect(query.isError.value).toBe(true)
      expect(query.data.value).toEqual(original)
      expect(query.dataUpdatedAt.value).toBe(time)
      await query.refetch()
      expect(query.isError.value).toBe(false)
      expect(query.data.value).toEqual(changed)
    } finally {
      wrapper.unmount()
      queryClient.clear()
    }
  })
})
