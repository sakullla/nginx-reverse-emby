import { certExpiryInfo } from '../../utils/certExpiry'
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
    status: { danger: 'danger', warning: 'warning' }[expiry.tone] || status,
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

function formatTime(timestamp, locale, includeYear = true) {
  if (!Number.isFinite(timestamp)) return ''
  const value = new Date(timestamp)
  if (Number.isNaN(value.getTime())) return ''
  return value.toLocaleString(locale, {
    year: includeYear ? 'numeric' : undefined,
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  })
}

function retryLabel(cert, locale, t) {
  const seconds = Number(cert.next_retry_at_unix)
  if (!(seconds > 0)) return ''
  const time = formatTime(seconds * 1000, locale, false)
  if (!time) return ''
  const count = Number(cert.retry_count)
  return count > 0 ? t('infra.certs.nextRetryCount', { time, count }) : t('infra.certs.nextRetry', { time })
}

function expiryProgressPercent(cert, expiry) {
  if (!expiry || cert.status !== 'active' || !cert.enabled) return null
  if (expiry.expired) return 0
  if (!Number.isFinite(expiry.daysLeft)) return null
  // Compute percentage remaining relative to actual issue window when available, else 90-day ACME standard.
  const endMs = Date.parse(cert.not_after)
  const startMs = cert.last_issue_at ? Date.parse(cert.last_issue_at) : NaN
  const totalDays = Number.isFinite(endMs) && Number.isFinite(startMs) && endMs > startMs
    ? Math.max(1, (endMs - startMs) / (24 * 60 * 60 * 1000))
    : 90
  return Math.max(2, Math.min(100, Math.round((expiry.daysLeft / totalDays) * 100)))
}

// The list and the card must agree on ownership, validity and available actions.
export function presentCertificate(cert, locale, t) {
  const expiry = certExpiryInfo(cert.not_after)
  const services = resolveCertificateServiceLinks(cert)
  const usageText = usageLabel(cert, t)
  const sourceText = sourceLabel(cert, t)
  const meta = [usageText, sourceText]
  if (cert.self_signed && cert.certificate_type !== 'internal_ca') meta.push(t('infra.certs.selfSignedBadge'))
  const isRelay = isSystemRelayCA(cert) || cert.usage === 'relay_tunnel' || cert.usage === 'relay_ca'
  const category = isRelay ? 'relay' : (cert.usage === 'mixed' ? 'mixed' : 'public')
  const tags = Array.isArray(cert.tags) ? cert.tags.filter(tag => tag && !String(tag).startsWith('system:')) : []
  const status = statusOf(cert, expiry, t)
  const canDelete = !isSystemRelayCA(cert)
  const canIssue = canDelete && cert.certificate_type !== 'uploaded' && (cert.status === 'error' || cert.status === 'pending')
  // Nobody renews an uploaded certificate but its owner, so an outdated or
  // failed one offers the replacement right where it is reported.
  const needsReplacement = cert.enabled && canDelete && cert.certificate_type === 'uploaded'
    && (cert.status === 'error' || ['danger', 'warning'].includes(expiry?.tone))
  const retry = retryLabel(cert, locale, t)
  const actions = []
  const failed = cert.enabled && cert.status === 'error'
  if (canIssue) actions.push({ id: 'issue', label: t(failed ? 'infra.common.retry' : 'infra.certs.actionIssue') })
  actions.push({ id: 'edit', label: canDelete ? t('infra.common.edit') : t('infra.certs.details') })
  if (canDelete) actions.push({ id: 'delete', label: t('infra.common.delete'), tone: 'danger' })

  return {
    cert,
    ...status,
    category,
    isRelay,
    usageText,
    sourceText,
    expiryProgress: expiryProgressPercent(cert, expiry),
    meta: meta.filter(Boolean).join(' · '),
    expiry,
    issued: cert.last_issue_at ? formatTime(Date.parse(cert.last_issue_at), locale) : '',
    retry,
    problem: Boolean(cert.last_error || retry || (canIssue && failed) || needsReplacement),
    needsReplacement,
    tags,
    services,
    showUsage: services.length > 0 || !['relay_ca', 'relay_tunnel'].includes(cert.usage),
    canRetry: canIssue && failed,
    canDelete,
    actions
  }
}
