import { softBreakParts } from '../../utils/softBreak.js'
import { safeChangeText } from '../../utils/safeChangeText.js'
import { certExpiryInfo } from '../../utils/certExpiry'
import { formatPanelDateTime } from '../../utils/panelDateTime.js'
import { isSystemManagedRelayListenerCertificate, isSystemRelayCA } from '../../utils/certificateTemplates'
import { resolveCertificateServiceLinks } from '../relay/serviceReferences'

const statusKeys = {
  active: ['active', 'statusActive'],
  pending: ['pending', 'statusPending'],
  issuing: ['pending', 'statusIssuing'],
  error: ['failed', 'statusError']
}

// State and validity read as one fact: an active certificate shows the time it
// has left, every other state shows its name with the validity as a detail.
function statusOf(cert, expiry, t) {
  if (!cert.enabled) return { status: 'disabled', label: t('infra.certs.statusDisabled') }
  if (cert.status === 'active' && expiry?.expired) {
    return { status: 'danger', label: expiry.remainingLabel }
  }
  const [status, key] = statusKeys[cert.status] || ['unknown']
  const label = key ? t(`infra.certs.${key}`) : t('infra.common.unknown')
  if (cert.status !== 'active' || !expiry) {
    return { status, label, validity: expiry?.remainingLabel || '', validityTone: expiry?.tone }
  }
  return {
    status: expiry.tone === 'warning' ? 'warning' : status,
    label: expiry.remainingLabel,
    state: label
  }
}

export function usageLabel(cert, t) {
  if (isSystemRelayCA(cert)) return t('infra.certs.systemRelayCaBadge')
  const key = { https: 'usageHttps', relay_tunnel: 'usageRelay', relay_ca: 'usageRelayCa', mixed: 'usageMixed' }[cert.usage]
  return key ? t(`infra.certs.${key}`) : cert.usage
}

function sourceLabel(cert, t) {
  if (isSystemManagedRelayListenerCertificate(cert)) return t('infra.certs.issuerSystem')
  const key = { acme: 'issuerAcme', uploaded: 'issuerUpload', internal_ca: 'issuerInternal' }[cert.certificate_type]
  return key ? t(`infra.certs.${key}`) : cert.certificate_type
}

function formatTime(timestamp) {
  if (!Number.isFinite(new Date(timestamp).getTime())) return ''
  return formatPanelDateTime(timestamp).slice(0, 16)
}

function retryLabel(cert, t) {
  const seconds = Number(cert.next_retry_at_unix)
  if (!(seconds > 0)) return ''
  const time = formatTime(seconds * 1000)
  if (!time) return ''
  const count = Number(cert.retry_count)
  return count > 0 ? t('infra.certs.nextRetryCount', { time, count }) : t('infra.certs.nextRetry', { time })
}

function expiryProgressPercent(cert, expiry, now) {
  if (!expiry || cert.status !== 'active' || !cert.enabled) return null
  if (expiry.expired) return 0
  if (!Number.isFinite(expiry.daysLeft)) return null
  // Compare all certificates on one scale, including short-lived IP certificates.
  const remaining = new Date(cert.not_after).getTime() - now
  const days = remaining / 86400000
  return Math.max(1, Math.min(100, Math.round(days / 90 * 100)))
}

// The same API endpoint re-distributes existing PEM material on uploaded certificates.
export function canSyncCertificate(cert) {
  return Boolean(cert?.enabled && !isSystemRelayCA(cert) && cert.status !== 'issuing'
    && cert.certificate_type === 'uploaded' && (!cert.issuer_mode || cert.issuer_mode === 'local_http01'))
}

export function canIssueCertificate(cert) {
  return Boolean(cert?.enabled && !isSystemRelayCA(cert) && cert.status !== 'issuing' && cert.certificate_type !== 'uploaded')
}

// The list and the card must agree on ownership, validity and available actions.
export function presentCertificate(cert, t, now = Date.now()) {
  const expiry = certExpiryInfo(cert.not_after, now)
  const services = resolveCertificateServiceLinks(cert)
  const usageText = usageLabel(cert, t)
  const validation = cert.certificate_type === 'acme'
    ? { local_http01: 'http', master_cf_dns: 'dns' }[cert.issuer_mode] : undefined
  const validationText = cert.certificate_type === 'acme'
    ? t(`infra.impact.${validation || 'missingIssuer'}`) : ''
  const sourceText = [sourceLabel(cert, t), validationText].filter(Boolean).join(' · ')
  const meta = [usageText, sourceText]
  if (cert.self_signed && cert.certificate_type !== 'internal_ca') meta.push(t('infra.certs.selfSignedBadge'))
  const isRelay = isSystemRelayCA(cert) || cert.usage === 'relay_tunnel' || cert.usage === 'relay_ca'
  const category = isRelay ? 'relay' : (cert.usage === 'mixed' ? 'mixed' : 'public')
  const tags = Array.isArray(cert.tags) ? cert.tags.filter(tag => tag && !String(tag).startsWith('system:')) : []
  const status = statusOf(cert, expiry, t)
  const canDelete = !isSystemRelayCA(cert)
  const canRenew = cert.status === 'active' && cert.certificate_type === 'acme' && ['danger', 'warning'].includes(expiry?.tone)
  const canIssue = canIssueCertificate(cert) && (cert.status === 'error' || cert.status === 'pending' || canRenew)
  // Nobody renews an uploaded certificate but its owner, so an outdated or
  // failed one offers the replacement right where it is reported.
  const needsReplacement = cert.enabled && canDelete && cert.certificate_type === 'uploaded'
    && (cert.status === 'error' || ['danger', 'warning'].includes(expiry?.tone))
  const retry = retryLabel(cert, t)
  const reason = String(cert.last_error || '').replace(/https?:\/\/[^\s]+/gi, safeChangeText)
  const actions = []
  const failed = cert.enabled && cert.status === 'error'
  if (canIssue) {
    const key = failed ? 'infra.common.retry' : canRenew ? 'infra.certs.canRenew' : 'infra.certs.actionIssue'
    actions.push({ id: 'issue', label: t(key) })
  }
  if (canSyncCertificate(cert)) actions.push({ id: 'issue', label: t('infra.certs.resync') })
  actions.push({ id: 'edit', label: canDelete ? t('infra.common.edit') : t('infra.certs.details') })
  if (canDelete) actions.push({ id: 'delete', label: t('infra.common.delete'), tone: 'danger' })

  return {
    cert,
    nameParts: softBreakParts(cert.domain || '#' + cert.id),
    ...status,
    category,
    isRelay,
    usageText,
    sourceText,
    expiryProgress: expiryProgressPercent(cert, expiry, now),
    expiryDay: expiry ? expiry.dateLabel.slice(0, 10).replaceAll('/', '-') : '',
    meta: meta.filter(Boolean).join(' · '),
    expiry,
    issued: cert.last_issue_at ? formatTime(Date.parse(cert.last_issue_at)) : '',
    retry,
    reason,
    problem: Boolean(cert.last_error || retry || (canIssue && failed) || needsReplacement),
    needsReplacement,
    tags,
    services,
    showUsage: services.length > 0 || !['relay_ca', 'relay_tunnel'].includes(cert.usage),
    canRetry: canIssue && failed,
    checkValidation: failed && cert.certificate_type === 'acme' && canDelete,
    canDelete,
    actions
  }
}
