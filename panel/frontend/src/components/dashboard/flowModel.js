// Where the traffic of the current cycle goes: entry node -> service, summed
// from one GET /services page sorted by traffic. Pure functions, no requests.
//
// Service traffic is counted at the entry node only. Node totals are measured
// at the network interface (and can be calibrated), so the two are never
// subtracted from each other: "other" always means other listed services.

export const FLOW_MAX_NODES = 4
export const FLOW_MAX_SERVICES = 7
// Distinct from each other: the page highlights rows and ribbons by key.
const OTHER_NODES = 'node:*other'
const OTHER_SERVICES = 'service:*other'
// Same states as the "attention" filter of the service list.
const ATTENTION_STATUSES = new Set(['failed', 'degraded', 'blocked'])

function text(value) {
  return value == null ? '' : String(value).trim()
}

// null = the service carries no usable traffic field, which is not zero.
function trafficBytes(service) {
  const value = service?.traffic?.used_bytes
  if (value == null || value === '') return null
  const bytes = Number(value)
  return Number.isFinite(bytes) && bytes >= 0 ? bytes : null
}

// Traffic of the previous entry is not part of `traffic` while a service
// moves to another entry node.
function movesEntry(service) {
  const cutover = service?.cutover
  if (!cutover) return false
  const from = text(cutover.from_agent_id)
  return !from || from !== text(service.entry_agent_id)
}

const byBytes = (left, right) => right.bytes - left.bytes || (left.key < right.key ? -1 : 1)

// The first `max` rows stay; the rest becomes one row with the same total.
function foldRows(rows, max, otherKey) {
  const sorted = [...rows].sort(byBytes)
  const rest = sorted.slice(max)
  if (!rest.length) return sorted
  return [...sorted.slice(0, max), {
    key: otherKey,
    other: true,
    count: rest.length,
    offlineCount: rest.filter((row) => row.offline).length,
    bytes: rest.reduce((sum, row) => sum + row.bytes, 0)
  }]
}

/**
 * @param {object} input
 * @param {Array} input.services items of GET /services?sort=-traffic
 * @param {number} input.total services matching on the server
 * @param {Map} input.names known node names by id
 * @param {Iterable<string>} input.offlineIds nodes known to be offline
 * @returns {{ state, total, nodes, services, links, notes }}
 *   state: none (no services) | unavailable (no traffic fields) | empty (all
 *   zero) | ready. The node, service and link rows each add up to `total`.
 */
export function buildTrafficFlow({
  services = [],
  total = 0,
  names = new Map(),
  offlineIds = [],
  maxNodes = FLOW_MAX_NODES,
  maxServices = FLOW_MAX_SERVICES
} = {}) {
  const items = Array.isArray(services) ? services : []
  const offline = new Set(offlineIds)
  const nodeById = new Map()
  const serviceRows = []
  let missing = 0
  let moving = 0

  for (const service of items) {
    const bytes = trafficBytes(service)
    if (movesEntry(service)) moving += 1
    if (bytes == null) {
      missing += 1
      continue
    }
    if (bytes === 0) continue
    const nodeId = text(service.entry_agent_id)
    const record = (service.nodes || []).find((node) => text(node?.agent_id) === nodeId)
    const node = nodeById.get(nodeId) || {
      key: `node:${nodeId}`, id: nodeId, name: '', offline: offline.has(nodeId), bytes: 0, cycles: new Set()
    }
    node.name ||= text(names.get(nodeId)) || text(record?.name)
    node.offline ||= record?.online === false
    node.bytes += bytes
    node.cycles.add(`${text(service.traffic.cycle_start)}/${text(service.traffic.cycle_end)}`)
    nodeById.set(nodeId, node)
    serviceRows.push({
      key: `service:${service.id}`,
      id: service.id,
      service,
      status: text(service.status),
      attention: ATTENTION_STATUSES.has(text(service.status)),
      nodeId,
      bytes
    })
  }

  const cycles = new Set()
  const nodeRows = [...nodeById.values()].map(({ cycles: own, ...node }) => {
    for (const cycle of own) cycles.add(cycle)
    // Without a name the id is all there is, e.g. for a node outside the
    // caller's permissions; it is not linked.
    return { ...node, unnamed: !node.name, name: node.name || node.id }
  })

  // Kept on the service: its node may be folded into "other nodes".
  const nameById = new Map(nodeRows.map((node) => [node.id, node.name]))
  for (const row of serviceRows) row.nodeName = nameById.get(row.nodeId)

  const nodes = foldRows(nodeRows, maxNodes, OTHER_NODES)
  const flowServices = foldRows(serviceRows, maxServices, OTHER_SERVICES)
  const nodeByKey = new Map(nodes.map((node) => [node.key, node]))
  const shownServices = new Set(flowServices.map((service) => service.key))
  const linkByKey = new Map()
  for (const row of serviceRows) {
    const node = nodeByKey.get(`node:${row.nodeId}`) || nodeByKey.get(OTHER_NODES)
    const service = shownServices.has(row.key) ? row.key : OTHER_SERVICES
    const key = `${node.key}>${service}`
    const link = linkByKey.get(key) || { key, node: node.key, service, offline: Boolean(node.offline), bytes: 0 }
    link.bytes += row.bytes
    linkByKey.set(key, link)
  }

  const sum = serviceRows.reduce((bytes, row) => bytes + row.bytes, 0)
  const count = Math.max(Number(total) || 0, items.length)
  // Sorted by traffic: once the last listed service has none, neither do the
  // services after it.
  const truncated = count > items.length && items.length > 0 && trafficBytes(items.at(-1)) !== 0
  const unnamed = nodeRows.filter((node) => node.unnamed).length
  const notes = []
  if (truncated) notes.push({ key: 'truncated', count: items.length, total: count })
  if (cycles.size > 1) notes.push({ key: 'cycles' })
  if (moving) notes.push({ key: 'moving', count: moving })
  if (unnamed) notes.push({ key: 'unnamed', count: unnamed })
  if (missing && missing < items.length) notes.push({ key: 'missing', count: missing })

  return {
    state: !items.length ? 'none' : missing === items.length ? 'unavailable' : sum === 0 ? 'empty' : 'ready',
    total: sum,
    nodes,
    services: flowServices,
    links: [...linkByKey.values()].sort(byBytes),
    notes
  }
}

/**
 * Vertical positions for the drawing. Both sides share one scale (pixels per
 * byte), and every row gets at least `rowGap` so its label fits.
 * Ribbon paths use x from 0 to 100.
 */
export function layoutTrafficFlow(flow, { rowGap = 38, flowHeight = 132 } = {}) {
  const height = rowGap * Math.max(flow.nodes.length, flow.services.length, 1) + flowHeight
  const scale = flow.total > 0 ? flowHeight / flow.total : 0
  const place = (rows) => {
    const gap = (height - flowHeight) / Math.max(rows.length, 1)
    let top = 0
    return rows.map((row) => {
      const size = row.bytes * scale
      const placed = { ...row, top, slot: size + gap, barTop: gap / 2, size }
      top += size + gap
      return placed
    })
  }

  const nodes = place(flow.nodes)
  // Services next to their node: fewer crossing ribbons.
  const nodeIndex = new Map(nodes.map((node, index) => [node.key, index]))
  const owner = new Map(flow.links.map((link) => [link.service, nodeIndex.get(link.node)]))
  const services = place([...flow.services].sort((left, right) =>
    Boolean(left.other) - Boolean(right.other) || owner.get(left.key) - owner.get(right.key) || byBytes(left, right)))

  const linkByKey = new Map(flow.links.map((link) => [link.key, link]))
  const leftY = new Map(nodes.map((node) => [node.key, node.top + node.barTop]))
  const ribbons = []
  for (const service of services) {
    let right = service.top + service.barTop
    for (const node of nodes) {
      const link = linkByKey.get(`${node.key}>${service.key}`)
      if (!link) continue
      const left = leftY.get(node.key)
      const size = link.bytes * scale
      ribbons.push({
        ...link,
        size,
        path: `M0 ${left}C50 ${left} 50 ${right} 100 ${right}V${right + size}C50 ${right + size} 50 ${left + size} 0 ${left + size}Z`
      })
      leftY.set(node.key, left + size)
      right += size
    }
  }
  return { height, nodes, services, ribbons }
}
