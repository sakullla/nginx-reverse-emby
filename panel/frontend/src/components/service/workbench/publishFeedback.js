import { copyText } from '../../../utils/clipboard'
import { messageStore } from '../../../stores/messages'
import { serviceDetailLocation } from '../detail/serviceContext.js'
import { safeHttpHref, serviceEntrySummary, serviceListAccess } from '../list/servicePresenter.js'

export function resolvePublishedAddress(service, input, agents = []) {
  const candidate = {
    ...(service || {}),
    kind: service?.kind || input?.kind || 'web',
    entry_agent_id: service?.entry_agent_id || input?.entry_agent_id || '',
    entry: { ...(input?.entry || {}), ...(service?.entry || {}) }
  }
  if (candidate.kind !== 'port') {
    const url = safeHttpHref(candidate.entry?.frontend_url) || String(candidate.entry?.frontend_url || '').trim()
    return { display: url, copy: url }
  }
  const access = serviceListAccess(candidate, agents)
  const fallback = serviceEntrySummary(candidate)
  return {
    display: access.display || fallback,
    copy: access.copy || fallback
  }
}

export function notifyServicePublished({ service, input, agents = [], t, onViewService } = {}) {
  const { display, copy } = resolvePublishedAddress(service, input, agents)
  const actions = []
  if (copy) {
    actions.push({
      id: 'copy-address',
      label: t('serviceWizard.actions.copyAddress'),
      variant: 'primary',
      dismissOnClick: false,
      testId: 'toast-copy-service-address',
      onClick: async () => {
        const result = await copyText(copy)
        if (result.ok) {
          messageStore.success(t('ui.copy.copied'))
        } else {
          messageStore.error(result.error || t('ui.copy.failed'), t('ui.copy.errorTitle'))
        }
      }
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
  return messageStore.success(
    display || t('serviceWizard.workbench.publishedWithoutAddress'),
    t('serviceWizard.workbench.publishedTitle'),
    {
      actions,
      keepAcrossModalClose: true
    }
  )
}
