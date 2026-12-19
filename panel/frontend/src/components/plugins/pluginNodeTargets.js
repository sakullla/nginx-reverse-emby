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

/** Rows for a bounded set of node ids (one /agents/options?ids= request). */
export async function lookupPluginNodes(ids = []) {
  const wanted = [...new Set((ids || []).map((id) => String(id || '').trim()).filter(Boolean))]
  const fetchAgentOptions = agentOptionsFn()
  if (!wanted.length || !fetchAgentOptions) return []
  try {
    const page = await fetchAgentOptions({ ids: wanted, pageSize: Math.min(wanted.length, 200) })
    return Array.isArray(page?.items) ? page.items : []
  } catch {
    return []
  }
}
