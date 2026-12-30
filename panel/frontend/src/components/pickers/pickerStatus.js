import { nodeStatusTone, statusTone } from '../../utils/statusSemantics.js'
import { pickerText } from './pickerMessages.js'

const NODE_STATUS_LABELS = Object.freeze({
  online: 'statusOnline',
  offline: 'statusOffline',
  failed: 'statusSyncFailed',
  error: 'statusSyncFailed',
  pending: 'statusSyncing',
  upgrade: 'statusUpgrade'
})

// Row states that the shared status vocabulary names differently.
const NODE_STATUS_ALIASES = Object.freeze({ error: 'failed', upgrade: 'needs_upgrade' })

/** Shared tone (see statusSemantics) and label of a node status. */
export function nodeStatus(item) {
  const raw = String(item?.status || '').toLowerCase()
  const key = Object.hasOwn(NODE_STATUS_LABELS, raw) ? raw : (item?.online === false ? 'offline' : 'online')
  return { key, tone: nodeStatusTone(NODE_STATUS_ALIASES[key] || key), label: pickerText(NODE_STATUS_LABELS[key]) }
}

/** Tone and label of a relay listener: disabled wins, then the server status. */
export function listenerStatus(item) {
  if (item?.enabled === false) return { key: 'disabled', tone: statusTone('disabled'), label: pickerText('statusDisabled') }
  const raw = String(item?.status || '').toLowerCase()
  if (raw === 'failed' || raw === 'error') return { key: raw, tone: statusTone('failed'), label: pickerText('statusFailed') }
  if (raw === 'pending') return { key: raw, tone: statusTone('pending'), label: pickerText('statusPending') }
  return { key: 'enabled', tone: statusTone('active'), label: pickerText('statusEnabled') }
}
