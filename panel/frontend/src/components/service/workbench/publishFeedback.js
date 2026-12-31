import { shallowRef } from 'vue'
import { onCredentialIdentityChange } from '../../../api/authState'
import { copyText } from '../../../utils/clipboard'
import { messageStore } from '../../../stores/messages'
import { serviceDetailLocation } from '../detail/serviceContext.js'
import { isLoopbackEntry } from '../serviceHosts.js'
import { parseWebClientAddress } from '../fields/serviceAddress'
import { serviceBackendEntries, serviceCertificateInfo, serviceClientAddress, servicePublicationState } from '../list/servicePresenter.js'

// Only the latest accepted object lives in memory. Never retain a draft,
// proxy credentials or backend addresses in a list-session record.
export const recentPublish = shallowRef(null)
export const manualCopyAddress = shallowRef('')
const SESSION_MS = 10 * 60 * 1000
const FINISHED_MS = 45 * 1000
let expiryTimer
let copyFailure
let copySequence = 0

export function dismissPublishToast() {
  if (recentPublish.value?.toastId) messageStore.remove(recentPublish.value.toastId)
}

export function clearPublishCopy() {
  copySequence += 1
  if (copyFailure) messageStore.remove(copyFailure)
  copyFailure = null
  manualCopyAddress.value = ''
}

export function dismissRecentPublish() {
  clearTimeout(expiryTimer)
  dismissPublishToast()
  clearPublishCopy()
  recentPublish.value = null
}

onCredentialIdentityChange(dismissRecentPublish)

export function schedulePublishExpiry(finished) {
  const record = recentPublish.value
  if (!record) return
  clearTimeout(expiryTimer)
  const remaining = record.createdAt + SESSION_MS - Date.now()
  expiryTimer = setTimeout(dismissRecentPublish, finished ? Math.min(remaining, FINISHED_MS) : remaining)
}

export function resolvePublishedAddress(service, input, agents = []) {
  const candidate = {
    ...(service || {}),
    kind: service?.kind || input?.kind || 'web',
    entry_agent_id: service?.entry_agent_id || input?.entry_agent_id || '',
    entry: { ...(input?.entry || {}), ...(service?.entry || {}) }
  }
  if (candidate.kind !== 'port') {
    const value = String(candidate.entry.frontend_url || '').trim()
    const url = parseWebClientAddress(value) ? value : ''
    return { display: url, copy: url }
  }
  const access = serviceClientAddress(candidate, agents)
  if (!access.copy || !access.host) return { display: '', copy: '' }
  // A client needs one concrete port, even when a range is displayed.
  const range = candidate.entry.listen_port_end > candidate.entry.listen_port
  return { display: access.display, copy: range ? `${access.host}:${candidate.entry.listen_port}` : access.copy, range }
}

export function publishProgress(service, t, locale) {
  const { guide } = servicePublicationState(service, t, locale)
  const certificate = serviceCertificateInfo(service, t)
  const waiting = ['waiting', 'saved'].includes(guide.key)
  const synced = ['confirmed', 'unverified', 'stale'].includes(guide.key)
  const issue = ['danger', 'warning'].includes(guide.tone)
  const pending = waiting || Boolean(guide.firstSample) || guide.key === 'certificate' || (service.status === 'pending' && !issue)
  const title = waiting ? t('serviceWizard.publication.waiting')
    : synced ? t('serviceWizard.publication.synced')
      : guide.key === 'unknown' ? t('serviceWizard.publication.saved') : guide.title
  const details = []
  if ((issue || guide.firstSample) && guide.text) details.push(guide.text)
  if (certificate.applicable && !['certificate', 'certError'].includes(guide.key)) {
    details.push(certificate.label)
  }
  const targets = serviceBackendEntries(service, t)
  const checked = targets.filter(row => row.state === 'healthy' && row.source === 'health' && !row.unexpected).length
  const failed = targets.filter(row => row.state === 'unhealthy').length
  if (failed) details.push(t('serviceWizard.publication.backendFailed', { count: failed, total: targets.length }))
  else if (checked) details.push(t('serviceWizard.publication.backendPassed', { count: checked, total: targets.length }))
  if (synced && isLoopbackEntry(service)) {
    details.push(t(guide.key === 'confirmed' ? 'serviceCenter.clientCheck.confirmed' : 'serviceCenter.guide.loopbackHint'))
  } else if (guide.key === 'stale') details.push(t('serviceWizard.publication.stale'))
  else if (guide.key === 'confirmed') details.push(t('serviceWizard.publication.confirmed'))
  else if (synced) details.push(t('serviceWizard.publication.unverified'))
  return { title, ...(guide.firstSample ? { firstSample: true } : {}), detail: details.join(' · '), pending, issue, finished: !pending && !issue && guide.key !== 'unknown' }
}

export async function copyPublishedAddress(address, t) {
  if (!address) return
  clearPublishCopy()
  const current = copySequence
  const result = await copyText(address).catch(() => null)
  if (current !== copySequence) return
  if (result?.ok) {
    messageStore.success(t('ui.copy.copied'))
  } else {
    manualCopyAddress.value = address
    copyFailure = messageStore.error(address, t('serviceWizard.publication.selectManually'))
  }
}

export function notifyServicePublished({ service, input, agents = [], t, onViewService } = {}) {
  const address = resolvePublishedAddress(service, input, agents)
  const { display, copy } = address
  const progress = publishProgress(service, t)
  const actions = []
  if (copy) {
    actions.push({
      id: 'copy-address',
      label: t(address.range ? 'serviceWizard.publication.copyFirst' : 'serviceWizard.actions.copyAddress'),
      variant: 'primary',
      dismissOnClick: false,
      testId: 'toast-copy-service-address',
      onClick: () => copyPublishedAddress(copy, t)
    })
  }
  if (service?.id != null && service.id !== '') {
    actions.push({
      id: 'view-detail',
      label: t('serviceWizard.actions.viewService'),
      variant: 'secondary',
      dismissOnClick: true,
      testId: 'toast-view-service-detail',
      to: onViewService ? null : serviceDetailLocation(service.id),
      onClick: onViewService ? () => onViewService(service.id) : null
    })
  }
  dismissRecentPublish()
  const notify = progress.issue ? messageStore.warning : messageStore.success
  const toastId = notify(
    display || t('serviceWizard.workbench.publishedWithoutAddress'),
    progress.title,
    { actions, keepAcrossModalClose: true }
  )
  const { id, name, entry_agent_id } = service
  const entry = agents.find(agent => agent.id === entry_agent_id)
  recentPublish.value = {
    id, name, address, progress, toastId, createdAt: Date.now(),
    agents: entry ? [{ id: entry.id, public_host: entry.public_host }] : []
  }
  schedulePublishExpiry(progress.finished)
  return toastId
}
