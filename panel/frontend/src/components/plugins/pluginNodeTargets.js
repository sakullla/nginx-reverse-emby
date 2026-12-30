// Node targets for plugin deploy and instance config without the full
// /agents list. NodePicker searches nodes server-side; these helpers answer
// the few fleet facts the dialogs need from small /agents/options requests:
// whether any node exists (and the only one when there is exactly one), and
// the rows of the bounded set of ids the dialog already holds.
import * as api from '../../api'

// Strict module mocks throw on missing exports; treat that as unavailable.
function agentOptionsFn() {
  try {
    return typeof api.fetchAgentOptions === 'function' ? api.fetchAgentOptions : null
  } catch {
    return null
  }
}

/**
 * One 2-row /agents/options page: { total, items }. `excludeId` (the
 * canonical local target of a dual-face plugin) is not counted.
 */
export async function probePluginNodes({ excludeId = '' } = {}) {
  const fetchAgentOptions = agentOptionsFn()
  if (!fetchAgentOptions) return { total: null, items: [] }
  try {
    const page = await fetchAgentOptions({ page: 1, pageSize: 2 })
    const raw = Array.isArray(page?.items) ? page.items : []
    const excluded = excludeId ? raw.filter((item) => String(item?.id || '') === excludeId).length : 0
    const items = raw.filter((item) => item?.id && String(item.id) !== excludeId)
    const total = Number.isFinite(Number(page?.total)) ? Math.max(0, Number(page.total) - excluded) : items.length
    return { total, items }
  } catch {
    // Unknown fleet: never block the dialog on the probe.
    return { total: null, items: [] }
  }
}

// Limit each id query both for the option page cap and the encoded URL.
// A failing batch can reuse known labels without retaining stale online states.
export async function lookupPluginNodes(ids = [], previous = []) {
  const wanted = [...new Set((ids || []).map(id => String(id || '').trim()).filter(Boolean))]
  const fetchAgentOptions = agentOptionsFn()
  if (!wanted.length || !fetchAgentOptions) return []
  const batches = []
  const size = 100
  for (let offset = 0; offset < wanted.length; offset += size) batches.push(wanted.slice(offset, offset + size))
  const pages = await Promise.all(batches.map(async ids => {
    try {
      const page = await fetchAgentOptions({ ids, pageSize: ids.length })
      return Array.isArray(page?.items) ? page.items : []
    } catch {
      const failed = new Set(ids)
      return previous.filter(item => failed.has(item.id)).map(({ id, name }) => ({ id, name }))
    }
  }))
  return pages.flat()
}
