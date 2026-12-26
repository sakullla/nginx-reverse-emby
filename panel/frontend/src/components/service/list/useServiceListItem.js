import { computed } from 'vue'
import { useI18n } from '../../../i18n'
import {
  formatShortDate,
  serviceAgentRoute,
  serviceAttentionSummary,
  serviceBackendsSummary,
  serviceCanRetry,
  serviceCertificateDisplay,
  serviceCycleTraffic,
  serviceDisplayName,
  serviceKindLabel,
  serviceNeedsUpgradeNodes,
  serviceNodeName,
  serviceNodesRouteText,
  servicePathBadge
} from './servicePresenter.js'

export const serviceListItemProps = {
  service: { type: Object, required: true },
  entryAgents: { type: Array, default: () => [] },
  singleNode: { type: Boolean, default: false },
  trafficStatsEnabled: { type: Boolean, default: true },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
  toggling: { type: Boolean, default: false },
  retrying: { type: Boolean, default: false }
}

export const serviceListItemEvents = [
  'toggle-select',
  'toggle-enabled',
  'edit',
  'clone',
  'diagnose',
  'retry',
  'delete',
  'select-tag',
  'select-node',
  'open-traffic'
]

export function useServiceListItem(props, emit) {
  const { t } = useI18n()
  const detailRoute = computed(() => ({ name: 'service-detail', params: { id: String(props.service.id) } }))
  const displayName = computed(() => serviceDisplayName(props.service, t))
  const kindLabel = computed(() => serviceKindLabel(props.service, t))
  const pathBadge = computed(() => servicePathBadge(props.service, t))
  const backendsSummary = computed(() => serviceBackendsSummary(props.service, t))
  const certDisplay = computed(() => serviceCertificateDisplay(props.service, t))
  const canRetry = computed(() => serviceCanRetry(props.service))
  const attention = computed(() => serviceAttentionSummary(props.service, t))
  const traffic = computed(() => serviceCycleTraffic(props.service))

  const isSimpleDirect = computed(() => {
    const sameNode = !props.service?.service_agent_id || props.service.service_agent_id === props.service?.entry_agent_id
    return sameNode && !pathBadge.value.relay
  })

  // Single-node direct services hide the redundant node name and 直连 badge.
  const showRouteInfo = computed(() => !(props.singleNode && isSimpleDirect.value))

  const entryAgentLabel = computed(() => serviceNodeName(props.service, props.service?.entry_agent_id, props.entryAgents) || '—')
  const nodesText = computed(() => serviceNodesRouteText(props.service, props.entryAgents))
  const nodesTitle = computed(() => (
    props.service?.entry_agent_id
      ? `${nodesText.value} · ${t('serviceCenter.filters.filterByNode', { node: entryAgentLabel.value })}`
      : nodesText.value
  ))

  const upgradeNodeLink = computed(() => {
    const nodes = serviceNeedsUpgradeNodes(props.service)
    const targetId = nodes[0]?.agent_id || props.service?.entry_agent_id
    return targetId ? serviceAgentRoute(props.service, targetId) : '/agents'
  })

  const trafficTitle = computed(() => {
    const range = [formatShortDate(traffic.value?.cycleStart), formatShortDate(traffic.value?.cycleEnd)].filter(Boolean).join(' – ')
    return range ? `${t('serviceCenter.fields.cycleTraffic')}: ${range}` : t('serviceCenter.fields.cycleTraffic')
  })

  const attentionRoute = computed(() => {
    const tab = attention.value?.action?.tab
    return tab ? { ...detailRoute.value, query: { tab } } : detailRoute.value
  })

  const menuItems = computed(() => {
    const deleting = props.service?.status === 'deleting'
    const items = [
      { id: 'edit', label: t('serviceCenter.actions.edit'), disabled: deleting },
      { id: 'clone', label: t('serviceCenter.actions.clone'), disabled: deleting },
      { id: 'diagnose', label: t('serviceCenter.actions.diagnose'), disabled: deleting }
    ]
    if (canRetry.value) {
      items.push({ id: 'retry', label: props.retrying ? t('serviceCenter.list.retrying') : t('serviceCenter.actions.retry'), disabled: props.retrying })
    }
    items.push({ id: 'delete', label: t('serviceCenter.actions.delete'), danger: true, separatorBefore: true })
    return items
  })

  function handleMenuSelect(item) {
    const id = typeof item === 'string' ? item : item?.id
    if (id) emit(id, props.service)
  }

  return {
    t, detailRoute, displayName, kindLabel, pathBadge, backendsSummary, certDisplay, attention,
    traffic, showRouteInfo, nodesText, nodesTitle, upgradeNodeLink, trafficTitle, attentionRoute,
    menuItems, handleMenuSelect
  }
}
