import { pickerText } from './pickerMessages.js'

const NODE_STATUS = Object.freeze({
  online: { tone: 'success', label: 'statusOnline' },
  offline: { tone: 'muted', label: 'statusOffline' },
  failed: { tone: 'danger', label: 'statusFailed' },
  error: { tone: 'danger', label: 'statusFailed' },
  pending: { tone: 'warning', label: 'statusPending' },
  upgrade: { tone: 'warning', label: 'statusUpgrade' }
})

/** Tone (success | muted | danger | warning) and label of a node status. */
export function nodeStatus(item) {
  const raw = String(item?.status || '').toLowerCase()
  const key = NODE_STATUS[raw] ? raw : (item?.online === false ? 'offline' : 'online')
  const entry = NODE_STATUS[key]
  return { key, tone: entry.tone, label: pickerText(entry.label) }
}

/** Tone and label of a relay listener: disabled wins, then the server status. */
export function listenerStatus(item) {
  if (item?.enabled === false) return { key: 'disabled', tone: 'muted', label: pickerText('statusDisabled') }
  const raw = String(item?.status || '').toLowerCase()
  if (raw === 'failed' || raw === 'error') return { key: raw, tone: 'danger', label: pickerText('statusFailed') }
  if (raw === 'pending') return { key: raw, tone: 'warning', label: pickerText('statusPending') }
  return { key: 'enabled', tone: 'success', label: pickerText('statusEnabled') }
}
