import { describe, expect, it } from 'vitest'
import { buildTrafficFlow, layoutTrafficFlow } from './flowModel'

const MAY = { cycle_start: '2026-05-01T00:00:00Z', cycle_end: '2026-06-01T00:00:00Z' }

function service(id, agent, bytes, extra = {}) {
  return {
    id,
    name: `service-${id}`,
    status: 'active',
    entry_agent_id: agent,
    nodes: [{ agent_id: agent, name: `node ${agent}`, online: true }],
    traffic: { used_bytes: bytes, ...MAY },
    ...extra
  }
}

const sum = (rows) => rows.reduce((total, row) => total + row.bytes, 0)
const noteKeys = (flow) => flow.notes.map((note) => note.key)
// 12 services on 6 nodes, sorted by traffic like the server page.
const many = Array.from({ length: 12 }, (_, index) => service(index + 1, `n${index % 6}`, (12 - index) * 100))

describe('buildTrafficFlow', () => {
  it('keeps the four busiest nodes and seven busiest services and conserves the total', () => {
    const flow = buildTrafficFlow({ services: many, total: 12 })
    expect(flow.state).toBe('ready')
    expect(flow.nodes.map((node) => node.key)).toEqual(['node:n0', 'node:n1', 'node:n2', 'node:n3', 'node:*other'])
    expect(flow.nodes.at(-1)).toMatchObject({ other: true, count: 2 })
    expect(flow.services.map((row) => row.id ?? row.key)).toEqual([1, 2, 3, 4, 5, 6, 7, 'service:*other'])
    expect(flow.services.at(-1)).toMatchObject({ other: true, count: 5 })
    expect([flow.total, sum(flow.nodes), sum(flow.services), sum(flow.links)]).toEqual([7800, 7800, 7800, 7800])
    // Every row is exactly the sum of its links.
    for (const node of flow.nodes) expect(sum(flow.links.filter((link) => link.node === node.key))).toBe(node.bytes)
    for (const row of flow.services) expect(sum(flow.links.filter((link) => link.service === row.key))).toBe(row.bytes)
    expect(flow.notes).toEqual([])
  })

  it('has no "other" rows when everything fits', () => {
    const flow = buildTrafficFlow({ services: many.slice(0, 4), total: 4 })
    expect([...flow.nodes, ...flow.services].some((row) => row.other)).toBe(false)
  })

  it('says when only the first 100 services are covered', () => {
    const page = Array.from({ length: 100 }, (_, index) => service(index + 1, 'n1', 1000 - index))
    expect(buildTrafficFlow({ services: page, total: 250 }).notes).toEqual([{ key: 'truncated', count: 100, total: 250 }])
    expect(buildTrafficFlow({ services: page, total: 100 }).notes).toEqual([])
    // Sorted by traffic: behind a service without traffic there is none.
    page[99] = service(100, 'n1', 0)
    expect(buildTrafficFlow({ services: page, total: 250 }).notes).toEqual([])
  })

  it('tells no services, no traffic and no traffic data apart', () => {
    expect(buildTrafficFlow().state).toBe('none')
    expect(buildTrafficFlow({ services: [service(1, 'a', 0)], total: 1 }))
      .toMatchObject({ state: 'empty', total: 0, nodes: [], services: [], links: [] })
    expect(buildTrafficFlow({ services: [service(1, 'a', 0, { traffic: undefined })], total: 1 }).state).toBe('unavailable')
  })

  it('leaves out services without a usable traffic field and counts them', () => {
    const flow = buildTrafficFlow({
      services: [service(1, 'a', 50), service(2, 'a', 0, { traffic: undefined }), service(3, 'a', 0, { traffic: { used_bytes: 'x' } })],
      total: 3
    })
    expect(flow.total).toBe(50)
    expect(flow.notes).toEqual([{ key: 'missing', count: 2 }])
  })

  it('uses the ID of a node without a visible name', () => {
    const hidden = service(1, 'n-1', 50, { nodes: [{ agent_id: 'n-1', online: true }] })
    const flow = buildTrafficFlow({ services: [hidden], total: 1 })
    expect(flow.nodes[0]).toMatchObject({ name: 'n-1', unnamed: true })
    expect(flow.notes).toEqual([{ key: 'unnamed', count: 1 }])
    const named = buildTrafficFlow({ services: [hidden], total: 1, names: new Map([['n-1', 'Tokyo']]) })
    expect(named.nodes[0]).toMatchObject({ name: 'Tokyo', unnamed: false })
    expect(named.notes).toEqual([])
  })

  it('mentions differing billing cycles of nodes that have traffic', () => {
    const other = { cycle_start: '2026-05-15T00:00:00Z', cycle_end: '2026-06-15T00:00:00Z' }
    const services = (bytes) => [service(1, 'a', 50), service(2, 'b', 0, { traffic: { used_bytes: bytes, ...other } })]
    expect(noteKeys(buildTrafficFlow({ services: services(20), total: 2 }))).toEqual(['cycles'])
    expect(noteKeys(buildTrafficFlow({ services: services(0), total: 2 }))).toEqual([])
  })

  it('counts a service in a parallel cutover at its current entry only and says so', () => {
    const cutover = { mode: 'parallel', from_agent_id: 'old', to_agent_id: 'a', old_entry_serving: true }
    const flow = buildTrafficFlow({ services: [service(1, 'a', 50, { cutover })], total: 1 })
    expect(flow.nodes.map((node) => node.id)).toEqual(['a'])
    expect(flow.notes).toEqual([{ key: 'moving', count: 1 }])
    const same = { ...cutover, from_agent_id: 'a' }
    expect(buildTrafficFlow({ services: [service(1, 'a', 50, { cutover: same })], total: 1 }).notes).toEqual([])
  })

  it('marks offline nodes and their links from either source', () => {
    const flow = buildTrafficFlow({
      services: [service(1, 'a', 50), service(2, 'b', 40, { nodes: [{ agent_id: 'b', name: 'B', online: false }] }), service(3, 'c', 30)],
      total: 3,
      offlineIds: ['a']
    })
    expect(flow.nodes.map((node) => node.offline)).toEqual([true, true, false])
    expect(flow.links.map((link) => link.offline)).toEqual([true, true, false])
    const folded = buildTrafficFlow({ services: many, total: 12, offlineIds: ['n5'] })
    expect(folded.nodes.at(-1)).toMatchObject({ offlineCount: 1 })
    expect(folded.links.some((link) => link.offline)).toBe(false)
  })
})

describe('layoutTrafficFlow', () => {
  it('uses one scale on both sides and keeps room for the labels', () => {
    const flow = buildTrafficFlow({ services: many, total: 12 })
    const layout = layoutTrafficFlow(flow, { rowGap: 40, flowHeight: 100 })
    expect(layout.height).toBe(40 * 8 + 100)
    for (const rows of [layout.nodes, layout.services]) {
      for (const row of rows) {
        expect(row.size).toBeCloseTo(row.bytes * 100 / flow.total)
        expect(row.slot - row.size).toBeGreaterThanOrEqual(40 - 1e-6)
      }
      expect(rows.at(-1).top + rows.at(-1).slot).toBeCloseTo(layout.height)
      expect(rows.at(-1).other).toBe(true)
    }
    expect(layout.ribbons).toHaveLength(flow.links.length)
    expect(layout.ribbons.reduce((total, ribbon) => total + ribbon.size, 0)).toBeCloseTo(100)
    expect(layout.ribbons.every((ribbon) => !ribbon.path.includes('NaN'))).toBe(true)
  })
})
