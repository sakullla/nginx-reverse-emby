import { redactText } from '../../../utils/redactText'
import { parseServiceConflict } from '../../service/serviceConflict'

// The backup API currently returns free-text reasons, including for older archives.
const reasonKeys = new Map([
  ['agent name already exists', 'agentName'],
  ['agent id already exists', 'agentId'],
  ['local agent remapped to target', 'local'],
  ['certificate material missing from backup', 'certMissing'],
  ['certificate domain already exists', 'certDomain'],
  ['certificate references unknown agent', 'certAgent'],
  ['relay listener already exists', 'relay'],
  ['relay listener references unknown agent', 'relayAgent'],
  ['referenced certificate was not imported', 'relayCert'],
  ['referenced trusted CA certificate was not imported', 'relayCa'],
  ['version policy already exists', 'version'],
  ['traffic policy references unknown agent', 'trafficPolicy'],
  ['traffic baseline references unknown agent', 'trafficBaseline'],
  ['frontend_url already exists', 'frontend'],
  ['http rule references unknown agent', 'httpAgent'],
  ['l4 rule references unknown agent', 'l4Agent'],
  ['service references unknown entry agent', 'entryAgent'],
  ['service references unknown service agent', 'serviceAgent'],
  ['egress profile was not imported', 'egress'],
  ['relay listener reference not available', 'relayReference'],
  ['alert rule id already exists', 'alertId'],
  ['alert rule name already exists', 'alertName'],
  ['kept in options.legacy_unmapped', 'unmapped'],
  ['missing target agent', 'missingTarget'],
  ['fallback public host inferred', 'host'],
  ['the entry cutover in progress was not restored; the service is imported with its target entry only', 'cutover'],
  ['preserved in options.legacy_unmapped', 'unmapped']
])

export function backupReason(reason, t) {
  const safe = redactText(reason).trim()
  if (safe.startsWith('service conflict: ')) {
    const conflict = parseServiceConflict(safe.slice('service conflict: '.length))
    if (conflict) return t('settings.backup.reasons.conflicts.' + conflict.key, conflict)
  }
  const key = reasonKeys.get(safe.toLowerCase())
  return key ? t('settings.backup.reasons.' + key) : safe
}
