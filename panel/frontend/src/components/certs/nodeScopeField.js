import { markRaw } from 'vue'
import NodePicker from '../pickers/NodePicker.vue'
import { ALL_AGENTS_FILTER, isAllAgentsFilter, normalizeAgentFilter } from '../../utils/agentFilter.js'

// The node scope as a regular list filter: it sits in the Filters panel, gets
// a chip, counts as a condition and is reset by "clear all".
export const NODE_SCOPE_KEY = 'agentId'

// `agent` is the chosen node ({ id, name }) and labels the chip. Recent picks
// are kept per list (nre_picker_recent_<kind>).
export function nodeScopeField(t, kind, agent) {
  return {
    key: NODE_SCOPE_KEY,
    label: t('infra.common.nodeScopeLabel'),
    type: 'component',
    component: markRaw(NodePicker),
    props: { kind, placeholder: t('infra.common.allNodes'), 'data-testid': 'infra-toolbar-node' },
    options: agent ? [{ value: agent.id, label: agent.name || agent.id }] : []
  }
}

// Clearing the scope writes the all-nodes value to the URL. Dropping the
// parameter would bring the remembered node back on the next load.
export function nodeScopeQuery(value) {
  const next = normalizeAgentFilter(value)
  return next && !isAllAgentsFilter(next) ? next : ALL_AGENTS_FILTER
}
