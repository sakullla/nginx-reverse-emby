import { certExpiryInfo } from '../../utils/certExpiry'
import { isSystemManagedRelayListenerCertificate, isSystemRelayCA } from '../../utils/certificateTemplates'
import { resolveCertificateServiceLinks } from '../relay/serviceReferences'

const statusKeys = {
  active: ['active', 'statusActive'],
  pending: ['pending', 'statusPending'],
  issuing: ['pending', 'statusIssuing'],
  error: ['failed', 'statusError']
}

function statusOf(cert, expiry, t) {
  if (!cert.enabled) return { status: 'disabled', label: t('infra.certs.statusDisabled') }
  if (cert.status === 'active' && expiry?.expired) {
    return { status: 'danger', label: t('infra.certs.statusExpired') }
  }
  const [status, label] = statusKeys[cert.status] || ['unknown']
  return { status, label: label ? t(`infra.certs.${label}`) : t('infra.common.unknown') }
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

// The list and the card must agree on ownership, validity and available actions.
export function presentCertificate(cert, locale, t) {
  const expiry = certExpiryInfo(cert.not_after)
  const services = resolveCertificateServiceLinks(cert)
  const meta = [usageLabel(cert, t), sourceLabel(cert, t)]
  if (cert.self_signed && cert.certificate_type !== 'internal_ca') meta.push(t('infra.certs.selfSignedBadge'))
  const tags = Array.isArray(cert.tags) ? cert.tags.filter(tag => tag && !String(tag).startsWith('system:')) : []
  const status = statusOf(cert, expiry, t)
  const canDelete = !isSystemRelayCA(cert)
  const canIssue = canDelete && cert.certificate_type !== 'uploaded' && (cert.status === 'error' || cert.status === 'pending')
  const actions = []
  if (canIssue) actions.push({ id: 'issue', label: t('infra.certs.actionIssue') })
  actions.push({ id: 'edit', label: canDelete ? t('infra.common.edit') : t('infra.certs.details') })
  if (canDelete) actions.push({ id: 'delete', label: t('infra.common.delete'), tone: 'danger' })

  return {
    cert,
    ...status,
    meta: meta.filter(Boolean).join(' · '),
    expiry,
    remaining: expiry?.expired && cert.enabled && cert.status === 'active'
      ? new Date(cert.not_after).toLocaleDateString(locale)
      : expiry?.remainingLabel,
    issued: cert.last_issue_at ? formatTime(Date.parse(cert.last_issue_at), locale) : '',
    retry: retryLabel(cert, locale, t),
    tags,
    services,
    showUsage: services.length > 0 || !['relay_ca', 'relay_tunnel'].includes(cert.usage),
    canIssue,
    canDelete,
    actions
  }
}
