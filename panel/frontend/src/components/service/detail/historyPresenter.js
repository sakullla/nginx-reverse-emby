// Labels of a change record, shared by the history tab and the overview.
import { TRACKED_PATHS } from '../editor/serviceDiff.js'

const FIELD_LABELS = {
  options: 'serviceCenter.history.advancedSettingsField',
  kind: 'serviceCenter.fields.kind',
  client_check: 'serviceCenter.history.clientCheckField',
  cutover: 'serviceCenter.history.cutoverField',
  deletion: 'serviceCenter.history.deletionField'
}

export function historyText(key, fallback, t) {
  const translated = t(key)
  return translated === key ? fallback : translated
}

export function historyStatusLabel(status, t) {
  return status ? historyText(`serviceCenter.history.statuses.${status}`, status, t) : '—'
}

export function historyStatusTone(status) {
  if (['applied', 'succeeded', 'completed'].includes(status)) return 'success'
  if (status === 'failed') return 'danger'
  if (['forced', 'degraded', 'partial', 'partially_applied'].includes(status)) return 'warning'
  if (['pending', 'running', 'queued', 'accepted'].includes(status)) return 'info'
  return 'neutral'
}

export function historySourceLabel(source, t) {
  if (source === 'panel') return t('serviceCenter.history.panel')
  if (source === 'system') return t('serviceCenter.history.system')
  if (source === 'mcp' || source === 'api') return source.toUpperCase()
  return source
}

export function historyActionLabel(action, t, english = false) {
  if (!action) return t('serviceCenter.history.configuration')
  const fallback = english ? action.replace(/^service\./, '').replace(/[_.]/g, ' ') : action
  return historyText(`serviceCenter.history.actions.${action}`, fallback, t)
}

export function historyFieldLabel(key, t) {
  if (FIELD_LABELS[key]) return t(FIELD_LABELS[key])
  const field = TRACKED_PATHS.find(item => item.key === key)
  return field ? t(field.labelKey) : key
}
