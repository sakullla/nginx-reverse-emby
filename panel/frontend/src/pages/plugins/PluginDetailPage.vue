<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { lookupPluginNodes } from '../../components/plugins/pluginNodeTargets.js'
import { usePluginUIRoutesLoader } from '../../components/plugins/pluginUIRoutesCache.js'
import { fetchResourceGroups } from '../../api/access'
import { PANEL_QUERY_DEFAULTS } from '../../api/queryClient.js'
import { useI18n } from '../../i18n/index.js'
import {
  configurePlugin,
  deletePluginInstance,
  disablePlugin,
  enablePlugin,
  fetchPluginDetail,
  fetchPluginOperations,
  rollbackPlugin,
  uninstallPlugin,
  unpublishPlugin,
  waitForPluginOperation
} from '../../api/plugins'
import { enrichDeclarativeUIDocument, safePluginExport, sanitizePluginText, schemaToUIComponents, stripReadOnlyConfigValues, stripWriteOnlyConfigValues } from '../../api/pluginSecurity'
import { retryRevision } from '../../api/operations'
import { filterPluginDetailForActor, resourceGroupDisplayName, useAccessControl, visibleResourceGroupsForActor } from '../../context/useAccessControl'
import { messageStore } from '../../stores/messages'
import { formatVersionTag, pluginLoadError } from '../../utils/pluginPresentation'
import { describePluginPermission } from '../../utils/pluginPermissions'
import PluginImpact from '../../components/plugins/PluginImpact.vue'
import PluginPublishedEntry from '../../components/plugins/PluginPublishedEntry.vue'
import PluginPermissionList from '../../components/plugins/PluginPermissionList.vue'
import {
  bindServiceOptionsToDocument,
  documentNeedsServiceOptions,
  documentServiceKind,
  fetchVisibleServicePage,
  filterAndNormalizeBindings
} from '../../components/plugins/pluginServiceSelection.js'
import BaseActionMenu from '../../components/base/BaseActionMenu.vue'
import BaseBadge from '../../components/base/BaseBadge.vue'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import BaseSegmented from '../../components/base/BaseSegmented.vue'
import BaseTabs from '../../components/base/BaseTabs.vue'
import ListBackLink from '../../components/common/ListBackLink.vue'
import DeleteConfirmDialog from '../../components/DeleteConfirmDialog.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import PageHeader from '../../components/base/PageHeader.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import { countPluginNodes, executionState, pluginChange, pluginCondition } from '../../components/plugins/pluginAgentStatus'
import PluginAgentStatusTable from '../../components/plugins/PluginAgentStatusTable.vue'
import PluginDeployModal from '../../components/plugins/PluginDeployModal.vue'
import PluginInstanceConfigModal from '../../components/plugins/PluginInstanceConfigModal.vue'
import PluginLogViewer from '../../components/plugins/PluginLogViewer.vue'
import PluginOperationTimeline from '../../components/operations/PluginOperationTimeline.vue'

const WORKBENCH_TAB_IDS = ['overview', 'nodes', 'logs', 'audit', 'maintenance']
const IN_PROGRESS_OPERATION_STATUSES = new Set(['pending', 'running', 'applying', 'in_progress', 'queued'])
const KNOWN_LOCAL_STATES = new Set(['active', 'ready', 'applying', 'degraded', 'disabled', 'failed', 'crashed', 'pending', 'undeployed'])

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const { actor, can, refreshActor } = useAccessControl()
const loading = ref(true)
const manualRefreshing = ref(false)
const busy = ref('')
const error = ref('')
const pollError = ref('')
const detail = ref(null)
const operations = ref([])
const agents = ref([])
const uiRoutes = ref([])
const resourceGroups = ref([])
const services = ref([])
const serviceSeed = ref(null)
const selectedInstanceID = ref('')
const selectedFaceID = ref('')
const agentStatusScope = ref('instance')
const agentStatusFilter = ref('all')
const logTarget = ref(null)
const workbench = ref(null)
const operationsFailed = ref(false)
const groupsFailed = ref(false)
const retryingAgent = ref('')
const deployModalOpen = ref(false)
const configModalOpen = ref(false)
const deployIntent = ref('deploy')
const deployPublishedEntry = ref(null)

const agentsById = computed(() => new Map(agents.value.map(agent => [String(agent.id).trim(), agent])))

function normalizeWorkbenchTab(raw, allowNodes = true) {
  const value = String(Array.isArray(raw) ? raw[0] : (raw ?? '')).trim()
  if (value === 'nodes' && !allowNodes) return 'overview'
  return WORKBENCH_TAB_IDS.includes(value) ? value : 'overview'
}

const activeTab = ref('overview')

const admin = computed(() => can('*'))
const canWrite = computed(() => admin.value || can('resource.write'))
const selectedInstance = computed(() => detail.value?.instances.find((instance) => instance.id === selectedInstanceID.value) || null)
const selectedConfig = computed(() => selectedInstance.value?.pending_operation_id ? (selectedInstance.value.pending_config || {}) : (selectedInstance.value?.config || {}))
const selectedSecretFields = computed(() => selectedInstance.value?.pending_operation_id
  ? (selectedInstance.value.pending_secret_fields || [])
  : (selectedInstance.value?.secret_fields || []))
const source = computed(() => ({ kind: detail.value?.plugin.active_source_kind, risk_label: detail.value?.plugin.active_source_risk_label }))
const visibleResourceGroups = computed(() => visibleResourceGroupsForActor(resourceGroups.value, actor.value))
const sourceLabel = computed(() => source.value.kind === 'official'
  ? t('plugins.common.officialSource')
  : t('plugins.common.unofficialSource'))
const currentLifecycle = computed(() => String(detail.value?.plugin?.current_lifecycle || '').trim().toLowerCase())
const desiredLifecycle = computed(() => String(detail.value?.plugin?.desired_lifecycle || '').trim().toLowerCase())
// The header carries the one status of the plugin, under the name the plugin
// list uses. A change in progress, a problem or being disabled explains more
// than the deployment step, so it wins.
const change = computed(() => pluginChange({
  lifecycle: currentLifecycle.value,
  desiredLifecycle: desiredLifecycle.value,
  pendingKind: String(detail.value?.plugin?.pending_kind || '').trim(),
  pendingOperationId: String(detail.value?.plugin?.pending_operation_id || '').trim()
}))
const isUpgrading = computed(() => change.value === 'upgrading')
const rollout = computed(() => countPluginNodes(detail.value?.agent_statuses, agentsById.value))
const condition = computed(() => {
  if (!hasInstances.value) return ''
  const nodes = rollout.value
  return pluginCondition({
    lifecycle: currentLifecycle.value,
    desiredLifecycle: desiredLifecycle.value,
    nodes: nodes.total,
    abnormalNodes: nodes.abnormal
  })
})
const headerStatus = computed(() => {
  if (change.value === 'upgrading') return { state: 'upgrading', label: t('plugins.detail.taskStates.upgrading'), tone: 'info' }
  if (change.value) return { state: 'pending', label: t('plugins.list.pending'), tone: 'info' }
  if (condition.value === 'abnormal') return { state: 'abnormal', label: t('plugins.list.statuses.abnormal'), tone: 'danger' }
  if (condition.value) {
    return { state: condition.value, label: t(`plugins.detail.lifecycle.${condition.value}`), tone: condition.value === 'degraded' ? 'warning' : 'neutral' }
  }
  if (rollout.value.waiting) return { state: 'pending', label: t('plugins.rollout.pending'), tone: 'info' }
  return { state: taskState.value, label: taskStateLabel.value, tone: taskStateTone(taskState.value) }
})
const isAlreadyEnabled = computed(() => (
  ['active', 'enabled'].includes(currentLifecycle.value) && desiredLifecycle.value !== 'disabled'
))
const isAlreadyDisabled = computed(() => (
  currentLifecycle.value === 'disabled' && (!desiredLifecycle.value || desiredLifecycle.value === 'disabled')
))
const pluginVersion = computed(() => {
  const raw = String(
    detail.value?.package?.version
    || detail.value?.plugin?.active_version
    || detail.value?.plugin?.version
    || ''
  ).trim()
  return formatVersionTag(raw)
})
const availableUpdate = computed(() => {
  const raw = detail.value?.available_update || detail.value?.plugin?.summary?.available_update || detail.value?.plugin?.available_update
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return null
  const version = String(raw.version || '').trim()
  if (!version) return null
  return {
    version,
    source_id: String(raw.source_id || '').trim(),
    source_kind: String(raw.source_kind || '').trim(),
    digest: String(raw.digest || '').trim()
  }
})
const availableUpdateHref = computed(() => {
  const update = availableUpdate.value
  const pluginID = String(detail.value?.plugin?.plugin_id || '').trim()
  if (!update?.version || !pluginID) return ''
  const base = `/plugins/marketplace/${encodeURIComponent(pluginID)}`
  const sourceID = String(update.source_id || detail.value?.plugin?.active_source_id || '').trim()
  return sourceID ? `${base}?source=${encodeURIComponent(sourceID)}` : base
})

const declaredFaces = computed(() => Array.isArray(detail.value?.faces) ? detail.value.faces : [])
const hasDeclaredFaceProjection = computed(() => declaredFaces.value.length > 0)
const hasLocalManagementFace = computed(() => declaredFaces.value.some((face) => face?.face_id === 'local-management'))
const hasAgentExecutionFace = computed(() => declaredFaces.value.some((face) => face?.face_id === 'agent-execution'))
const showAgentExecutionStatus = computed(() => hasAgentExecutionFace.value || !hasDeclaredFaceProjection.value)
const dualFaceRuntime = computed(() => hasLocalManagementFace.value && hasAgentExecutionFace.value)
const targetEligibility = computed(() => detail.value?.target_eligibility || null)
const usesCanonicalLocalTarget = computed(() => targetEligibility.value?.agent_targets_allowed === false)
const canonicalLocalTargetID = computed(() => String(targetEligibility.value?.canonical_local_target_id || '').trim())
const refreshIntervalMs = 5000
let refreshTimer = 0
let refreshInFlight = false
let requestId = 0
let disposed = false

const abnormalAgentCount = computed(() => rollout.value.abnormal)
const firstIssue = computed(() => rollout.value.issues.find(status => status.agent_id && status.instance_id))
const firstIssueReason = computed(() => {
  const status = firstIssue.value
  if (!status) return ''
  const state = executionState(status, agentsById.value.get(status.agent_id))
  const reason = state === 'offline'
    ? t('plugins.agentStatus.states.offline')
    : sanitizePluginText(status.last_apply_message || status.runtime_error_code || state)
  return t('plugins.rollout.issueDetail', { node: agentLabel(status.agent_id), reason })
})

function showRollout() {
  setNodeView('all', abnormalAgentCount.value ? 'issues' : rollout.value.waiting ? 'pending' : 'all')
  focusWorkbench()
}

const pendingOperations = computed(() => operations.value.filter(operation =>
  IN_PROGRESS_OPERATION_STATUSES.has(String(operation?.status || '').trim().toLowerCase())
))

const workbenchTabs = computed(() => {
  const tabs = [
    { id: 'overview', label: t('plugins.detail.tabs.overview'), iconClass: 'i-ph-squares-four', dataTest: 'plugin-tab-overview' }
  ]
  if (showAgentExecutionStatus.value) {
    tabs.push({
      id: 'nodes',
      label: t('plugins.detail.tabs.nodes'), iconClass: 'i-ph-hard-drives',
      badge: abnormalAgentCount.value > 0 ? abnormalAgentCount.value : undefined,
      badgeTone: 'danger',
      dataTest: 'plugin-tab-nodes'
    })
  }
  tabs.push({
    id: 'logs',
    label: t('plugins.detail.tabs.logs'), iconClass: 'i-ph-scroll',
    dataTest: 'plugin-tab-logs'
  })
  tabs.push({
    id: 'audit',
    label: t('plugins.detail.tabs.audit'), iconClass: 'i-ph-clock-counter-clockwise',
    badge: !hasPendingOperation.value && pendingOperations.value.length ? pendingOperations.value.length : undefined,
    badgeTone: 'warning',
    dataTest: 'plugin-tab-audit'
  })
  tabs.push({
    id: 'maintenance',
    label: t('plugins.detail.tabs.maintenance'),
    shortLabel: locale.value === 'en-US' ? t('plugins.detail.tabs.tools') : '',
    iconClass: 'i-ph-wrench',
    dataTest: 'plugin-tab-maintenance'
  })
  return tabs
})

function nodeQuery(query) {
  if (agentStatusScope.value === 'all') query.scope = 'all'
  else delete query.scope
  if (agentStatusFilter.value !== 'all') query.state = agentStatusFilter.value
  else delete query.state
}

function selectWorkbenchTab(tabId) {
  const normalized = normalizeWorkbenchTab(tabId, showAgentExecutionStatus.value)
  activeTab.value = normalized
  if (normalized !== 'logs') logTarget.value = null
  const query = { ...route.query }
  if (normalized === 'overview') delete query.tab
  else query.tab = normalized
  if (normalized === 'nodes') {
    nodeQuery(query)
  } else {
    delete query.scope
    delete query.state
  }
  router?.replace?.({ query })
}

function setNodeView(scope, filter) {
  agentStatusScope.value = scope
  agentStatusFilter.value = filter
  selectWorkbenchTab('nodes')
}

function applyTabQuery() {
  const { tab, scope, state } = route.query || {}
  activeTab.value = normalizeWorkbenchTab(tab, showAgentExecutionStatus.value)
  if (activeTab.value === 'nodes') {
    agentStatusScope.value = scope === 'all' ? 'all' : 'instance'
    agentStatusFilter.value = ['issues', 'pending'].includes(state) ? state : 'all'
  }
  if (activeTab.value !== 'logs') logTarget.value = null
}

watch(() => [route.query?.tab, route.query?.scope, route.query?.state], applyTabQuery, { immediate: true })

function focusWorkbench() {
  nextTick(() => {
    const tab = workbench.value?.querySelector('.plugin-workbench__tabs [aria-selected="true"]')
    tab?.focus({ preventScroll: true })
    workbench.value?.scrollIntoView?.({ block: 'start' })
  })
}

function reviewTargets(issues = false) {
  setNodeView(issues ? 'all' : 'instance', issues ? 'issues' : 'all')
  focusWorkbench()
}

function viewAgentLogs(status) {
  const instance = detail.value?.instances?.find(item => item.id === status.instance_id)
  const id = String(status.agent_id || '').trim()
  if (!instance || !id) return
  selectedInstanceID.value = instance.id
  logTarget.value = { id, instance: instance.id }
  selectWorkbenchTab('logs')
  focusWorkbench()
}

watch(showAgentExecutionStatus, (allowed) => {
  if (!allowed && activeTab.value === 'nodes') {
    selectWorkbenchTab('overview')
  }
})

function instanceGroupLabel(instance) {
  const groupID = String(instance?.resource_group_id || '').trim()
  const group = visibleResourceGroups.value.find((item) => item.id === groupID)
  return resourceGroupDisplayName(group || { id: groupID }) || groupID || instance?.id || ''
}

function instanceTabLabel(instance) {
  const groupName = instanceGroupLabel(instance)
  const instances = detail.value?.instances || []
  const sameGroup = instances.filter((item) => item.resource_group_id === instance.resource_group_id).length > 1
  if (sameGroup && instance?.id) return `${groupName} · ${instance.id}`
  return groupName
}

const instanceTabs = computed(() => (detail.value?.instances || []).map((instance) => ({
  id: instance.id,
  label: instanceTabLabel(instance)
})))
const nodeScopeOptions = computed(() => [
  { value: 'instance', label: t('plugins.detail.nodesScopeInstance'), testId: 'plugin-agent-scope-instance' },
  { value: 'all', label: t('plugins.detail.nodesScopeAll'), testId: 'plugin-agent-scope-all' }
])
const showInstanceTabs = computed(() => instanceTabs.value.length > 1)

// Deployment targets of the selected instance, one line per runtime face. The
// state is only named while it is neither simply working nor what the header says.
const READY_STATES = new Set(['active', 'ready'])
const targetRows = computed(() => {
  const instance = selectedInstance.value
  if (!instance) return []
  const state = localManagementState(instance)
  const stateLabel = READY_STATES.has(state) || state === headerStatus.value.state ? '' : localManagementStateLabel(instance)
  if (!hasDeclaredFaceProjection.value) {
    return [{ id: 'targets', targets: targetSummary(instance), title: instanceTargetLabels(instance), stateLabel, tone: faceStateTone(state) }]
  }
  const rows = []
  if (hasLocalManagementFace.value) {
    rows.push({
      id: 'local-management',
      label: t('plugins.detail.localManagementFace'),
      targets: '',
      stateLabel,
      tone: faceStateTone(state)
    })
  }
  if (hasAgentExecutionFace.value) {
    rows.push({
      id: 'agent-execution',
      label: t('plugins.detail.agentExecutionFace'),
      targets: instanceTargetIDs(instance).length ? targetSummary(instance) : t('plugins.detail.noAgentSelected'),
      title: instanceTargetLabels(instance),
      stateLabel: hasLocalManagementFace.value ? '' : stateLabel,
      tone: faceStateTone(state)
    })
  }
  return rows
})
// The plugin version is known without any instance; the rest describes the
// selected one.
const detailFacts = computed(() => {
  const instance = selectedInstance.value
  return [
    [t('plugins.detail.factPluginVersion'), pluginVersion.value],
    ...(instance ? [
      [t('plugins.detail.factInstance'), instance.id],
      [t('plugins.detail.factResourceGroup'), instanceGroupLabel(instance)],
      [t('plugins.detail.factConfigVersion'), instance.config_version],
      [t('plugins.detail.factBoundServices'), instance.bindings?.length]
    ] : [])
  ].filter(([, value]) => value != null && value !== '' && value !== 0)
})
const instanceMenuItems = computed(() => [
  { id: 'delete', label: t('plugins.detail.deleteInstance'), tone: 'danger', disabled: Boolean(busy.value) }
])
// Several nodes: an entry has to say which one serves it.
const showsEntryNode = computed(() => new Set([
  ...publishedEntries.value.map((entry) => entry.agent_id),
  ...(detail.value?.instances || []).flatMap(instanceTargetIDs)
]).size > 1)
const headerMenuItems = computed(() => {
  const items = [{ id: 'refresh', label: t('plugins.common.refresh'), disabled: manualRefreshing.value || Boolean(busy.value) }]
  if (admin.value && !hasPendingOperation.value && !isAlreadyDisabled.value && (isAlreadyEnabled.value || desiredLifecycle.value === 'enabled')) {
    items.push({ id: 'disable', label: t('plugins.detail.disableTitle'), tone: 'danger', disabled: Boolean(busy.value) })
  }
  return items
})
const showsTask = computed(() => Boolean(taskHint.value || showPrimaryTask.value))

function onHeaderMenu(item) {
  if (item.id === 'refresh') void handleManualRefresh()
  else handleLifecycleAction(item.id)
}

function startDeleteInstance() {
  confirmDialog.value = { visible: true, loading: false, action: 'delete-instance', entry: selectedInstance.value }
}

const filteredAgentStatuses = computed(() => {
  const list = Array.isArray(detail.value?.agent_statuses) ? detail.value.agent_statuses : []
  if (agentStatusScope.value === 'instance' && selectedInstance.value?.id) {
    const id = selectedInstance.value.id
    return list.filter((status) => String(status?.instance_id || '').trim() === id)
  }
  return list
})

const agentStatusEmptyText = computed(() => {
  if (agentStatusScope.value === 'instance' && selectedInstance.value?.id && (detail.value?.agent_statuses || []).length > 0) {
    return t('plugins.detail.nodesEmptyInstance')
  }
  return t('plugins.detail.nodesEmptyAll')
})

const isDeclarativeUI = computed(() => !!detail.value?.package?.declarative_ui)
const uiDocument = computed(() => {
  const pkg = detail.value?.package
  if (!pkg) return null
  const emptyDescription = t('plugins.detail.noVisibleServices')
  if (pkg.declarative_ui) {
    return bindServiceOptionsToDocument(
      enrichDeclarativeUIDocument(pkg.declarative_ui, pkg.config_schema),
      services.value,
      { config: selectedConfig.value, emptyDescription }
    )
  }
  const components = bindServiceOptionsToDocument(
    { components: schemaToUIComponents(pkg.config_schema) },
    services.value,
    { config: selectedConfig.value, emptyDescription }
  ).components
  return {
    schema_version: 1,
    title: '',
    components,
    actions: [{ type: 'submit', id: 'save', label: busy.value === 'configure' ? t('plugins.common.saving') : t('plugins.detail.saveConfig') }]
  }
})
const deploymentDocument = computed(() => ({
  ...(uiDocument.value || {}),
  title: uiDocument.value?.title || t('plugins.detail.pluginConfigTitle'),
  actions: [{ type: 'submit', id: 'deploy', label: busy.value === 'deploy' ? t('plugins.common.deploying') : t('plugins.common.deploy') }]
}))
const formConfig = computed(() => {
  const pkg = detail.value?.package
  if (!pkg) return {}
  if (pkg.declarative_ui) return selectedConfig.value
  return stripWriteOnlyConfigValues(pkg.config_schema, selectedConfig.value)
})
const formEmpty = computed(() => !isDeclarativeUI.value && !(uiDocument.value?.components?.length))

const impactReview = ref(null)
const confirmDialog = ref({ visible: false, loading: false, action: '', entry: null })
const rollbackPermissions = computed(() => {
  const permissions = detail.value?.plugin?.rollback_permissions
  if (!Array.isArray(permissions)) return []
  return [...new Set(permissions.map((permission) => String(permission || '').trim()).filter(Boolean))]
})
const rollbackPermissionItems = computed(() => rollbackPermissions.value.map((code) => ({
  code,
  label: describePluginPermission(code)
})))
const rollbackPermissionCopy = computed(() => rollbackPermissionItems.value.length
  ? t('plugins.detail.rollbackPermissionsCopy', {
    list: rollbackPermissionItems.value.map((item) => `${item.label} [${item.code}]`).join(' / ')
  })
  : t('plugins.detail.rollbackNoPermissions'))
const pluginName = computed(() => detail.value?.package?.manifest?.name || detail.value?.plugin?.plugin_id || '')
const confirmName = computed(() => {
  if (confirmDialog.value.action === 'delete-instance') return confirmDialog.value.entry?.id || ''
  if (confirmDialog.value.action === 'delete-entry') return sanitizePluginText(confirmDialog.value.entry?.frontend_url || '')
  if (confirmDialog.value.action === 'uninstall-agent') return agentLabel(confirmDialog.value.entry?.agent_id)
  return pluginName.value
})
const hasHTTPBackend = computed(() => {
  const pkg = detail.value?.package
  const providers = pkg?.manifest?.http_backend_providers || pkg?.http_backend_providers
  return Array.isArray(providers) && providers.some((provider) => String(provider?.id || '').trim())
})
const publishedEntries = computed(() => {
  const entries = Array.isArray(detail.value?.published_entries) ? detail.value.published_entries : []
  if (admin.value) return entries
  const visibleAgents = new Set()
  for (const instance of detail.value?.instances || []) {
    for (const target of instance.targets || []) {
      if (target) visibleAgents.add(target)
    }
    for (const binding of instance.bindings || []) {
      if (binding?.target_agent_id) visibleAgents.add(binding.target_agent_id)
    }
  }
  return entries.filter((entry) => visibleAgents.has(entry.agent_id))
})
const taskState = computed(() => {
  if (isUpgrading.value) return 'upgrading'
  if (!(detail.value?.instances || []).length) return 'undeployed'
  if (!hasHTTPBackend.value) return 'available'
  if (!publishedEntries.value.length) return 'unpublished'
  if (!publishedEntries.value.some((entry) => entry.enabled && entry.accessible)) return 'published-unavailable'
  return 'available'
})
// The list only says "abnormal" here; the detail page has room for the cause.
const taskStateLabel = computed(() => (taskState.value === 'published-unavailable'
  ? t('plugins.detail.taskStates.published-unavailable')
  : t(`plugins.list.statuses.${taskState.value}`)))
const manageHref = computed(() => {
  const pluginID = String(detail.value?.plugin?.plugin_id || '').trim()
  const routeID = String(detail.value?.package?.manifest?.ui_route_id || '').trim()
  const routeMatch = (uiRoutes.value || []).find((item) => {
    const id = String(item?.id || '').trim()
    return id && ((pluginID && id === pluginID) || (routeID && id === routeID))
  })
  return String(routeMatch?.href || '').trim()
})
const pluginPurpose = computed(() => sanitizePluginText(detail.value?.package?.manifest?.description).trim())
const taskHint = computed(() => {
  switch (taskState.value) {
    case 'upgrading':
      return t('plugins.detail.taskHints.upgrading')
    case 'undeployed':
      return ownsSingletonControlPlaneSurface.value || !canCreateInstance.value
        ? t('plugins.detail.taskHints.undeployedSingleton')
        : t('plugins.detail.taskHints.undeployedDefault')
    case 'unpublished':
      return t('plugins.detail.taskHints.unpublished')
    case 'published-unavailable':
      return t('plugins.detail.taskHints.publishedUnavailable')
    default:
      return ''
  }
})
const primaryTaskLabel = computed(() => (
  taskState.value === 'unpublished' ? t('plugins.common.publish') : t('plugins.detail.startDeploy')
))
const showPrimaryTask = computed(() => {
  if (ownsSingletonControlPlaneSurface.value && taskState.value !== 'unpublished') return false
  if (!canCreateInstance.value && taskState.value !== 'unpublished') return false
  return taskState.value === 'undeployed' || taskState.value === 'unpublished'
})
const deployModalInstance = computed(() => (
  deployIntent.value === 'deploy' && !canDeployExecutionFace.value ? null : selectedInstance.value
))
const deployModalInitialFace = computed(() => {
  if (deployIntent.value === 'deploy' && selectedInstance.value) return 'agent-execution'
  return selectedFaceID.value
})

const hasPendingOperation = computed(() => Boolean(String(detail.value?.plugin?.pending_operation_id || '').trim()))
const hasInstances = computed(() => (detail.value?.instances || []).length > 0)
const ownsSingletonControlPlaneSurface = computed(() => {
  const points = detail.value?.package?.manifest?.extension_points
  return Array.isArray(points) && (points.includes('ui.route') || points.includes('resource.group'))
})
const runtimeHostScope = computed(() => String(
  detail.value?.package?.manifest?.runtime?.host_scope || detail.value?.package?.runtime?.host_scope || ''
).trim().toLowerCase())
const canDeployExecutionFace = computed(() => ownsSingletonControlPlaneSurface.value && dualFaceRuntime.value && hasInstances.value)
// Keep a deploy action after the first instance for ordinary execution-face
// plugins. Dual-face plugins that own a control-plane management surface keep
// one default instance and add Agent targets from that instance instead.
const canCreateInstance = computed(() => {
  if (ownsSingletonControlPlaneSurface.value) return false
  return hasAgentExecutionFace.value || (
    !hasDeclaredFaceProjection.value &&
    runtimeHostScope.value !== 'control-plane'
  )
})
const uninstallNeedsDisable = computed(() => hasInstances.value && detail.value?.plugin?.current_lifecycle !== 'disabled' && detail.value?.plugin?.desired_lifecycle !== 'disabled')

const confirmCopy = computed(() => {
  switch (confirmDialog.value.action) {
    case 'disable':
      return {
        title: t('plugins.detail.confirm.disableTitle'),
        message: t('plugins.detail.confirm.disableMessage'),
        confirmText: t('plugins.detail.confirm.disableConfirm')
      }
    case 'rollback':
      return {
        title: t('plugins.detail.confirm.rollbackTitle'),
        message: t('plugins.detail.confirm.rollbackMessage', { permissions: rollbackPermissionCopy.value }),
        confirmText: t('plugins.detail.confirm.rollbackConfirm')
      }
    case 'delete-instance':
      return {
        title: t('plugins.detail.confirm.deleteInstanceTitle'),
        message: t('plugins.detail.confirm.deleteInstanceMessage'),
        confirmText: t('plugins.detail.confirm.deleteInstanceConfirm')
      }
    case 'delete-entry':
      return {
        title: t('plugins.detail.confirm.deleteEntryTitle'),
        message: t('plugins.detail.confirm.deleteEntryMessage'),
        confirmText: t('plugins.detail.confirm.deleteEntryConfirm')
      }
    case 'uninstall-agent':
      return {
        title: t('plugins.detail.confirm.uninstallAgentTitle'),
        message: t('plugins.detail.confirm.uninstallAgentMessage'),
        confirmText: t('plugins.detail.confirm.uninstallAgentConfirm')
      }
    case 'uninstall':
      return {
        title: t('plugins.detail.confirm.uninstallTitle'),
        message: uninstallNeedsDisable.value
          ? t('plugins.detail.confirm.uninstallRunningMessage')
          : hasPendingOperation.value
            ? t('plugins.detail.confirm.uninstallPendingMessage')
            : t('plugins.detail.confirm.uninstallDefaultMessage'),
        confirmText: uninstallNeedsDisable.value
          ? t('plugins.detail.confirm.uninstallDisableConfirm')
          : t('plugins.detail.confirm.uninstallConfirm')
      }
    default:
      return {
        title: t('plugins.detail.confirm.uninstallTitle'),
        message: t('plugins.detail.confirm.uninstallDefaultMessage'),
        confirmText: t('plugins.detail.confirm.uninstallConfirm')
      }
  }
})

function editingOrConfirming() {
  return configModalOpen.value || deployModalOpen.value || confirmDialog.value.visible
}

function poll() {
  if (document.hidden || !detail.value || busy.value || retryingAgent.value || editingOrConfirming()) return
  void load({ background: true })
}

async function enterPlugin() {
  if (await load()) openRequestedAction()
}

// Different plugin URLs can reuse this same router view.
watch(() => route.params.id, id => {
  if (!id || disposed) return
  detail.value = null
  operations.value = []
  agents.value = []
  services.value = []
  serviceSeed.value = null
  servicesCache = { kind: null, at: 0, request: null }
  selectedInstanceID.value = ''
  selectedFaceID.value = ''
  agentStatusScope.value = 'instance'
  agentStatusFilter.value = 'all'
  logTarget.value = null
  operationsFailed.value = false
  groupsFailed.value = false
  applyTabQuery()
  configModalOpen.value = false
  deployModalOpen.value = false
  cancelConfirm()
  void enterPlugin()
}, { flush: 'post' })

onMounted(() => {
  void enterPlugin()
  refreshTimer = window.setInterval(poll, refreshIntervalMs)
  document.addEventListener('visibilitychange', poll)
})

onBeforeUnmount(() => {
  disposed = true
  requestId++
  if (refreshTimer) window.clearInterval(refreshTimer)
  document.removeEventListener('visibilitychange', poll)
})

// The kind the package's service selects filter on, so the seeded page holds
// services of that kind ('' when mixed, unfiltered or no service select).
function serviceSeedKind(pkg) {
  if (!pkg) return ''
  try {
    const document = pkg.declarative_ui
      ? enrichDeclarativeUIDocument(pkg.declarative_ui, pkg.config_schema)
      : { components: schemaToUIComponents(pkg.config_schema) }
    return documentNeedsServiceOptions(document) ? documentServiceKind(document) : ''
  } catch {
    return ''
  }
}

// The service options (GET /services?page_size=100) are shared by the page,
// the deploy modal and the config modal. Like a cached query they stay fresh
// for the panel staleTime, so opening a modal right after the page (or a
// background poll) loaded them sends no second request.
let servicesCache = { kind: null, at: 0, request: null }
async function refreshServices(pkg = detail.value?.package) {
  const kind = serviceSeedKind(pkg)
  const cached = servicesCache
  if (cached.kind === kind) {
    if (cached.request) return cached.request
    if (Date.now() - cached.at < PANEL_QUERY_DEFAULTS.staleTime) return
  }
  const request = (async () => {
    try {
      const options = await fetchVisibleServicePage({ kind })
      if (disposed || servicesCache.request !== request) return
      services.value = options.items
      serviceSeed.value = { more: options.more }
      servicesCache = { kind, at: Date.now(), request: null }
    } catch {
      if (disposed || servicesCache.request !== request) return
      services.value = []
      serviceSeed.value = { failed: true }
      servicesCache = { kind: null, at: 0, request: null }
    }
  })()
  servicesCache = { kind, at: 0, request }
  return request
}

// Shared with the Sidebar's cached ['plugin-ui-routes'] query.
const loadPluginUIRoutes = usePluginUIRoutesLoader()

async function load({ background = false, notifyOnError = false } = {}) {
  if (disposed || (refreshInFlight && background && !notifyOnError)) return false
  const request = ++requestId
  const pluginID = String(route.params.id || '')
  const stale = () => disposed || request !== requestId || pluginID !== String(route.params.id || '')
    || (background && (editingOrConfirming() || busy.value))
  refreshInFlight = true
  if (!background) {
    loading.value = !detail.value
    error.value = ''
  }
  try {
    if (!actor.value) await refreshActor()
    if (stale()) return false
    const [nextDetail, nextOperations, nextGroups, nextRoutes] = await Promise.all([
      fetchPluginDetail(pluginID),
      fetchPluginOperations(pluginID).catch(() => null),
      fetchResourceGroups().catch(() => null),
      loadPluginUIRoutes()
    ])
    if (stale()) return false
    const visibleDetail = filterPluginDetailForActor(nextDetail, actor.value)
    if (!visibleDetail) throw new Error(t('plugins.detail.noPermissionView'))
    const [nextAgents] = await Promise.all([
      lookupPluginNodes(referencedAgentIDs(visibleDetail, nextOperations ?? operations.value), agents.value),
      refreshServices(nextDetail?.package)
    ])
    if (stale()) return false
    const previousInstanceID = selectedInstanceID.value
    detail.value = visibleDetail
    operationsFailed.value = !Array.isArray(nextOperations)
    groupsFailed.value = !Array.isArray(nextGroups)
    if (!operationsFailed.value) operations.value = nextOperations
    agents.value = (Array.isArray(nextAgents) ? nextAgents : []).filter((agent) => String(agent?.id || '').trim())
    uiRoutes.value = Array.isArray(nextRoutes) ? nextRoutes : []
    if (!groupsFailed.value) resourceGroups.value = nextGroups
    selectedInstanceID.value = visibleDetail.instances.some((instance) => instance.id === previousInstanceID)
      ? previousInstanceID
      : visibleDetail.instances[0]?.id || ''
    const faceIDs = visibleDetail.faces?.map((face) => face.face_id) || []
    selectedFaceID.value = faceIDs.includes(selectedFaceID.value)
      ? selectedFaceID.value
      : (faceIDs.includes('local-management') ? 'local-management' : faceIDs[0] || '')
    error.value = ''
    pollError.value = ''
    if (!showAgentExecutionStatus.value && activeTab.value === 'nodes') {
      selectWorkbenchTab('overview')
    }
    return true
  } catch (cause) {
    if (stale()) return false
    const message = pluginLoadError(cause, t('plugins.detail.loadErrorDefault'), t)
    if (!detail.value) {
      error.value = message
    } else if (background) {
      pollError.value = message
      if (notifyOnError) messageStore.error(message)
    } else {
      pollError.value = message
      messageStore.error(message)
    }
  } finally {
    if (request === requestId) {
      refreshInFlight = false
      loading.value = false
    }
  }
}

async function handleManualRefresh() {
  if (manualRefreshing.value) return
  manualRefreshing.value = true
  try {
    await load({ background: true, notifyOnError: true })
  } finally {
    manualRefreshing.value = false
  }
}

async function handleDeployed(instanceID) {
  await load()
  selectedInstanceID.value = instanceID
  deployModalOpen.value = false
  deployPublishedEntry.value = null
}

async function openDeployModal(intent = 'deploy', entry = null) {
  deployIntent.value = intent
  deployPublishedEntry.value = entry
  deployModalOpen.value = true
  await refreshServices()
}

async function openConfigModal() {
  configModalOpen.value = true
  await refreshServices()
}

function openRequestedAction() {
  const action = route.query?.action
  if (action !== 'deploy' && action !== 'publish') return
  const query = { ...route.query }
  delete query.action
  router.replace({ query })
  if (!detail.value || !admin.value || busy.value || hasPendingOperation.value || !showPrimaryTask.value) return
  const expected = taskState.value === 'unpublished' ? 'publish' : 'deploy'
  if (action === expected) startPrimaryTask()
}

function startPrimaryTask() {
  if (taskState.value === 'unpublished') {
    void openDeployModal('publish')
    return
  }
  void openDeployModal('deploy')
}

function startEditEntry(entry) {
  if (!admin.value) return
  void openDeployModal('update', entry)
}

function startDeleteEntry(entry) {
  if (!admin.value || !entry) return
  confirmDialog.value = { visible: true, loading: false, action: 'delete-entry', entry }
}

function startExtraDomain() {
  if (!admin.value) return
  void openDeployModal('publish')
}

function publishedEntryServiceID(entry) {
  const id = Number(entry?.service_id ?? entry?.rule_id)
  return Number.isInteger(id) && id > 0 ? id : 0
}

function publishedEntryKey(entry) {
  return `${entry?.agent_id || ''}:${publishedEntryServiceID(entry) || ''}`
}

function referencedAgentIDs(nextDetail, nextOperations) {
  const ids = new Set()
  const add = (value) => {
    const id = String(value || '').trim()
    if (id && id !== 'control-plane') ids.add(id)
  }
  for (const status of nextDetail?.agent_statuses || []) add(status?.agent_id)
  for (const instance of nextDetail?.instances || []) {
    for (const id of instance?.targets || []) add(id)
    for (const id of instance?.pending_targets || []) add(id)
    for (const binding of instance?.bindings || []) add(binding?.target_agent_id)
  }
  for (const entry of nextDetail?.published_entries || []) add(entry?.agent_id)
  for (const operation of Array.isArray(nextOperations) ? nextOperations : []) {
    const results = operation?.agent_results
    if (results && typeof results === 'object') {
      for (const key of Object.keys(results)) add(String(key).split('/')[0])
    }
  }
  return [...ids]
}

function agentLabel(agentID) {
  const id = String(agentID || '').trim()
  const agent = agentsById.value.get(id)
  const name = String(agent?.name || '').trim()
  return name || id
}

function instanceTargetLabels(instance) {
  if (usesCanonicalLocalTarget.value) {
    return canonicalLocalTargetID.value
      ? t('plugins.detail.localTargetWithId', { id: canonicalLocalTargetID.value })
      : t('plugins.detail.localTargetDefault')
  }
  const ids = instanceTargetIDs(instance)
  if (!ids.length) return '—'
  return ids.map((id) => agentLabel(id)).join(locale.value === 'en-US' ? ', ' : '、')
}

function instanceTargetIDs(instance) {
  const pending = Boolean(String(instance?.pending_operation_id || '').trim())
  const targets = pending && Array.isArray(instance?.pending_targets) ? instance.pending_targets : instance?.targets
  return Array.isArray(targets) ? targets : []
}

function selectLogInstance(id) {
  logTarget.value = null
  selectedInstanceID.value = id
}

const logViewerAgents = computed(() => {
  const targets = new Set(instanceTargetIDs(selectedInstance.value))
  if (logTarget.value?.instance === selectedInstanceID.value) targets.add(logTarget.value.id)
  return [...targets]
    .map((id) => {
      const key = String(id || '').trim()
      if (!key) return null
      const match = agentsById.value.get(key)
      return { id: key, name: String(match?.name || '').trim() }
    })
    .filter(Boolean)
})

function faceStateTone(state) {
  const value = String(state || '').trim().toLowerCase()
  if (['failed', 'crashed'].includes(value)) return 'danger'
  if (['active', 'ready', 'applied', 'enabled'].includes(value)) return 'success'
  if (['pending', 'applying', 'upgrading', 'rolling_back'].includes(value)) return 'info'
  if (value === 'disabled') return 'neutral'
  return 'warning'
}

function localManagementState(instance) {
  const state = String(instance?.current_state || '').trim().toLowerCase()
  return state || 'undeployed'
}

function localManagementStateLabel(instance) {
  const state = localManagementState(instance)
  if (KNOWN_LOCAL_STATES.has(state)) {
    return t(`plugins.detail.localStates.${state}`)
  }
  return state
}

function taskStateTone(state) {
  if (state === 'available') return 'success'
  if (state === 'unpublished' || state === 'undeployed') return 'warning'
  if (state === 'published-unavailable') return 'danger'
  return 'neutral'
}

// Long target lists name the first nodes; the nodes tab lists all of them.
function targetSummary(instance) {
  const ids = instanceTargetIDs(instance)
  if (usesCanonicalLocalTarget.value || ids.length <= 4) return instanceTargetLabels(instance)
  const names = ids.slice(0, 3).map((id) => agentLabel(id)).join(locale.value === 'en-US' ? ', ' : '、')
  return t('plugins.detail.targetsMore', { names, count: ids.length })
}

function lifecycleSuccessMessage(action) {
  if (action === 'enable') return t('plugins.detail.lifecycle.enableSuccess')
  if (action === 'disable') return t('plugins.detail.lifecycle.disableSuccess')
  if (action === 'rollback') return t('plugins.detail.lifecycle.rollbackSuccess')
  return t('plugins.detail.lifecycle.actionDone')
}

async function lifecycle(action) {
  if (!admin.value || busy.value) return
  busy.value = action
  try {
    const pluginID = detail.value.plugin.plugin_id
    if (action === 'enable') await enablePlugin(pluginID)
    else if (action === 'disable') await disablePlugin(pluginID)
    else if (action === 'rollback') await rollbackPlugin(pluginID, rollbackPermissions.value)
    await load()
    messageStore.success(lifecycleSuccessMessage(action))
  } catch (cause) {
    messageStore.error(humanPluginError(cause, t('plugins.detail.lifecycle.actionFailed', { action })))
  } finally {
    busy.value = ''
  }
}

function handleLifecycleAction(action) {
  if (!admin.value || busy.value) return
  if (action === 'enable') {
    if (isAlreadyEnabled.value) return
    lifecycle('enable')
    return
  }
  if (action === 'disable' && isAlreadyDisabled.value) return
  confirmDialog.value = { visible: true, loading: false, action }
}

function cancelConfirm() {
  confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
}

function humanPluginError(cause, fallback) {
  const raw = sanitizePluginText(cause?.message || fallback || '').trim()
  if (/control-plane application already has an instance/i.test(raw)) {
    return t('plugins.detail.errors.singletonExists')
  }
  if (/already pending|plugin state conflict/i.test(raw)) {
    return t('plugins.detail.errors.pendingConflict')
  }
  if (/must be disabled and drained|runtime_not_drained/i.test(raw)) {
    return t('plugins.detail.errors.notDrained')
  }
  if (/still used by .* bound rule/i.test(raw)) {
    return t('plugins.detail.errors.boundInUse')
  }
  return raw || fallback || t('plugins.common.operationFailed')
}

async function uninstallPluginWithPrep() {
  const pluginID = detail.value.plugin.plugin_id
  if (uninstallNeedsDisable.value) {
    const disabled = await disablePlugin(pluginID)
    const operationID = String(disabled?.pending_operation_id || '').trim()
    if (operationID) await waitForPluginOperation(pluginID, operationID)
    await load()
  }
  await uninstallPlugin(pluginID)
}

async function confirmAction() {
  const action = confirmDialog.value.action
  if (!confirmDialog.value.visible || confirmDialog.value.loading || busy.value || impactReview.value?.loading) return
  if (action === 'delete-instance' ? !canWrite.value : !admin.value) return
  confirmDialog.value.loading = true
  try {
    if (action === 'uninstall') {
      await uninstallPluginWithPrep()
      confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
      messageStore.success(t('plugins.detail.toast.uninstalled'))
      await router.push('/plugins')
    } else if (action === 'delete-instance') {
      await deletePluginInstance(detail.value.plugin.plugin_id, confirmDialog.value.entry.id)
      confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
      await load()
      messageStore.success(t('plugins.detail.toast.instanceDeleted'))
    } else if (action === 'delete-entry') {
      const entry = confirmDialog.value.entry
      const serviceID = publishedEntryServiceID(entry)
      const agentID = String(entry?.agent_id || '').trim()
      if (!serviceID || !agentID) throw new Error(t('plugins.detail.toast.invalidEntry'))
      await unpublishPlugin(detail.value.plugin.plugin_id, { service_id: serviceID, targets: [agentID] })
      confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
      configModalOpen.value = false
      await load()
      messageStore.success(t('plugins.detail.toast.entryDeleted'))
    } else if (action === 'uninstall-agent') {
      await uninstallAgentExecutionFace(confirmDialog.value.entry)
      confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
      await load()
      messageStore.success(t('plugins.detail.toast.agentUninstalled'))
    } else {
      await lifecycle(action)
      confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
    }
  } catch (cause) {
    const fallback = action === 'delete-instance'
      ? t('plugins.detail.toast.deleteInstanceFailed')
      : action === 'delete-entry'
        ? t('plugins.detail.toast.deleteEntryFailed')
        : action === 'uninstall-agent'
          ? t('plugins.detail.toast.uninstallAgentFailed')
          : action === 'uninstall'
            ? t('plugins.detail.toast.uninstallFailed')
            : t('plugins.detail.lifecycle.actionFailed', { action })
    messageStore.error(humanPluginError(cause, fallback))
    confirmDialog.value = { ...confirmDialog.value, loading: false }
  }
}

async function handleConfigSaved() {
  await load()
  configModalOpen.value = false
}

async function handleConfigRefreshed() {
  await load()
}

function exportSafeDiagnostics() {
  const payload = safePluginExport(detail.value, operations.value)
  const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = `plugin-${detail.value.plugin.plugin_id}-redacted.json`
  anchor.click()
  URL.revokeObjectURL(url)
}

function startUninstallAgentExecution(status) {
  if (!admin.value || busy.value || !status) return
  confirmDialog.value = { visible: true, loading: false, action: 'uninstall-agent', entry: status }
}

async function uninstallAgentExecutionFace(status) {
  const agentID = String(status?.agent_id || '').trim()
  const instanceID = String(status?.instance_id || '').trim()
  const instance = instanceID
    ? (detail.value?.instances || []).find((item) => item.id === instanceID)
    : selectedInstance.value
  if (!instance?.id || !agentID || !(instance.targets || []).includes(agentID)) {
    throw new Error(t('plugins.detail.toast.invalidAgentTarget'))
  }
  const remaining = [...new Set((instance.targets || [])
    .map((id) => String(id || '').trim())
    .filter((id) => id && id !== agentID))]
  await configurePlugin(detail.value.plugin.plugin_id, {
    instance_id: instance.id,
    resource_group_id: instance.resource_group_id,
    targets: remaining,
    policy_chains: instance.policy_chains || [],
    bindings: filterAndNormalizeBindings(instance.bindings, remaining),
    config: stripReadOnlyConfigValues(detail.value?.package?.config_schema, instance.config || {})
  })
}

async function retryAgent(status) {
  if (!admin.value || retryingAgent.value) return
  retryingAgent.value = status.agent_id
  try {
    const revision = Math.max(Number(status.desired_revision) || 0, Number(status.target_revision) || 0)
    if (!revision) throw new Error(t('plugins.detail.toast.invalidRevision'))
    await retryRevision({ agent_id: status.agent_id, desired_revision: revision, agents: [] }, { agent_id: status.agent_id, desired_revision: revision })
    await load()
    messageStore.success(t('plugins.detail.toast.retrySubmitted'))
  } catch (cause) {
    messageStore.error(sanitizePluginText(cause?.message || t('plugins.detail.toast.retryAgentFailed')))
  } finally {
    retryingAgent.value = ''
  }
}
</script>

<template>
  <div class="plugin-detail-page">
    <SkeletonList
      v-if="loading"
      variant="rows"
      :count="5"
      :label="t('plugins.detail.loading')"
    />

    <ErrorState
      v-else-if="error && !detail"
      :title="t('plugins.common.loadFailed')"
      :message="error"
      @retry="load()"
    >
      <template #action>
        <div class="plugin-detail-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="load()">{{ t('plugins.common.retry') }}</BaseButton>
          <BaseButton variant="secondary" size="sm" to="/plugins">{{ t('plugins.detail.backToListBtn') }}</BaseButton>
        </div>
      </template>
    </ErrorState>

    <template v-else-if="detail">
      <PageHeader class="plugin-detail-header" :title="pluginName" inline-actions>
        <template #leading>
          <ListBackLink to="/plugins" :label="t('plugins.detail.backToListBtn')" />
        </template>
        <template #meta>
          <div class="plugin-detail-summary">
            <BaseBadge :tone="headerStatus.tone" dot data-test="plugin-task-status">{{ headerStatus.label }}</BaseBadge>
            <span v-if="source.kind !== 'official'" class="is-unofficial">{{ sourceLabel }}</span>
            <RouterLink
              v-if="availableUpdate && availableUpdateHref && !isUpgrading"
              data-test="plugin-available-update"
              :to="availableUpdateHref"
            >
              {{ t('plugins.common.updateToArrow', { version: formatVersionTag(availableUpdate.version) }) }}
            </RouterLink>
          </div>
        </template>
        <template #actions>
          <div class="plugin-lifecycle-controls" data-test="plugin-lifecycle-controls">
            <a
              v-if="manageHref"
              class="btn"
              :class="showPrimaryTask ? 'btn--secondary' : 'btn--primary'"
              data-test="plugin-open-manage"
              :href="manageHref"
            >{{ t('plugins.common.openManagePage') }}</a>
            <BaseButton
              v-if="admin && !hasPendingOperation && !isAlreadyEnabled"
              variant="secondary"
              data-test="plugin-lifecycle-enable"
              :loading="busy === 'enable'"
              :disabled="Boolean(busy)"
              :title="t('plugins.detail.enableTitle')"
              @click="handleLifecycleAction('enable')"
            >
              {{ t('plugins.common.enable') }}
            </BaseButton>
            <BaseActionMenu :items="headerMenuItems" data-test="plugin-header-menu" @select="onHeaderMenu" />
          </div>
        </template>
      </PageHeader>

      <BaseCallout
        v-if="pollError"
        tone="warning"
        compact
        live
        data-test="plugin-poll-error"
      >
        {{ t('plugins.detail.pollError', { error: pollError }) }}
        <template #actions>
          <BaseButton
            variant="secondary"
            size="sm"
            data-test="plugin-poll-retry"
            :loading="manualRefreshing"
            :disabled="manualRefreshing"
            @click="handleManualRefresh"
          >
            {{ t('plugins.common.retryRefresh') }}
          </BaseButton>
        </template>
      </BaseCallout>

      <BaseCallout
        v-if="!pollError && (operationsFailed || (admin && groupsFailed))"
        tone="warning"
        compact
        live
        data-test="plugin-partial-error"
      >
        <div v-if="operationsFailed">{{ t('plugins.agentStatus.loadOperationsError') }}</div>
        <div v-if="admin && groupsFailed">{{ t('plugins.agentStatus.loadGroupsError') }}</div>
        <template #actions>
          <BaseButton variant="secondary" size="sm" :loading="manualRefreshing" @click="handleManualRefresh">
            {{ t('plugins.agentStatus.retryProgress') }}
          </BaseButton>
        </template>
      </BaseCallout>

      <section
        v-if="hasPendingOperation"
        class="plugin-section plugin-progress"
        data-test="plugin-pending-progress"
        :aria-label="t('plugins.detail.pendingProgressAria')"
      >
        <header class="plugin-section-heading">
          <h2><span class="i-ph-clock-countdown" aria-hidden="true"></span>{{ t('plugins.detail.pendingProgressTitle') }}</h2>
          <span role="status">{{ t('plugins.detail.pendingProgressDesc') }}</span>
        </header>
        <PluginOperationTimeline v-if="pendingOperations.length" compact :operations="pendingOperations" :agents="agents" />
      </section>

      <div ref="workbench" class="plugin-workbench">
        <BaseTabs
          class="plugin-workbench__tabs"
          page-navigation
          :tabs="workbenchTabs"
          :model-value="activeTab"
          :aria-label="t('plugins.detail.workbenchTabsAria')"
          data-test="plugin-workbench-tabs"
          @update:model-value="selectWorkbenchTab"
        />

        <div
          v-if="activeTab === 'overview'"
          id="tab-panel-overview"
          :aria-label="t('plugins.detail.tabs.overview')"
          class="plugin-workbench__panel plugin-overview"
          :class="{ 'plugin-overview--paired': publishedEntries.length && hasInstances }"
          role="tabpanel"
          data-test="plugin-overview-panel"
        >
          <section
            v-if="showAgentExecutionStatus && rollout.total && !isAlreadyDisabled"
            class="plugin-rollout"
            :class="{ 'plugin-rollout--issues': abnormalAgentCount }"
            data-test="plugin-rollout"
          >
            <div>
              <strong>{{ t('plugins.rollout.ready', { ready: rollout.ready, total: rollout.total }) }}</strong>
              <span v-if="rollout.waiting">{{ t('plugins.rollout.waiting', { count: rollout.waiting }) }}</span>
              <p v-if="firstIssueReason" :title="firstIssueReason">{{ firstIssueReason }}</p>
            </div>
            <BaseButton v-if="firstIssue" variant="secondary" size="sm" data-test="plugin-first-issue-logs" @click="viewAgentLogs(firstIssue)">
              {{ t('plugins.agentStatus.viewLogs') }}
            </BaseButton>
            <BaseButton
              v-if="abnormalAgentCount || rollout.waiting"
              variant="secondary"
              size="sm"
              :data-test="abnormalAgentCount ? 'plugin-view-issues' : 'plugin-view-progress'"
              @click="showRollout"
            >
              {{ abnormalAgentCount ? t('plugins.agentStatus.seeIssues', { count: abnormalAgentCount }) : t('plugins.rollout.nodeProgress') }}
            </BaseButton>
          </section>

          <section v-if="showsTask" class="plugin-task" data-test="plugin-task-center" :aria-label="t('plugins.detail.taskAria')">
            <span
              class="plugin-task__icon"
              :class="taskState === 'unpublished' || taskState === 'published-unavailable' ? 'i-ph-globe' : 'i-ph-rocket-launch'"
              aria-hidden="true"
            ></span>
            <div class="plugin-task__body">
              <p v-if="taskState === 'undeployed' && pluginPurpose" class="plugin-task__purpose">{{ pluginPurpose }}</p>
              <p v-if="taskHint" class="plugin-task__hint">{{ taskHint }}</p>
              <p v-if="!admin && showPrimaryTask" class="plugin-task__hint">{{ t('plugins.detail.readonlyNextHint') }}</p>
            </div>
            <BaseButton
              v-if="taskState === 'published-unavailable' && showAgentExecutionStatus && !abnormalAgentCount && !rollout.waiting"
              variant="secondary"
              @click="reviewTargets(Boolean(abnormalAgentCount))"
            >{{ t('plugins.agentStatus.showNodes') }}</BaseButton>
            <BaseButton
              v-if="showPrimaryTask"
              variant="primary"
              data-test="plugin-task-primary"
              :disabled="!!busy || !admin || hasPendingOperation"
              @click="startPrimaryTask"
            >
              {{ primaryTaskLabel }}
            </BaseButton>
          </section>

          <section v-if="publishedEntries.length" class="plugin-section plugin-entries" data-test="plugin-published-entries">
            <header class="plugin-section-heading">
              <h2><span class="i-ph-globe" aria-hidden="true"></span>{{ t('plugins.detail.httpEntriesTitle') }}</h2>
              <BaseButton
                v-if="admin && hasHTTPBackend"
                variant="secondary"
                size="sm"
                data-test="plugin-publish-entry"
                :disabled="!!busy"
                @click="startExtraDomain"
              >
                {{ t('plugins.detail.addEntry') }}
              </BaseButton>
            </header>
            <ul class="plugin-http-entries__list">
              <PluginPublishedEntry
                v-for="entry in publishedEntries"
                :key="publishedEntryKey(entry)"
                :entry="entry"
                :agent="showsEntryNode ? agentLabel(entry.agent_id) : ''"
                :service-id="publishedEntryServiceID(entry)"
                :editable="admin"
                :busy="!!busy"
                @edit="startEditEntry"
                @remove="startDeleteEntry"
              />
            </ul>
          </section>

          <section v-if="hasInstances" class="plugin-section plugin-instances" data-test="plugin-instances">
            <div class="plugin-section-heading">
              <h2><span class="i-ph-hard-drives" aria-hidden="true"></span>{{ t('plugins.detail.targetsTitle') }}</h2>
              <BaseButton
                v-if="admin && canCreateInstance"
                variant="secondary"
                size="sm"
                :disabled="!!busy"
                @click="openDeployModal('deploy')"
              >
                {{ t('plugins.common.deploy') }}
              </BaseButton>
              <BaseButton
                v-if="admin && canDeployExecutionFace"
                variant="secondary"
                size="sm"
                data-test="plugin-deploy-execution-face"
                :disabled="!!busy || !!selectedInstance?.pending_operation_id"
                :title="selectedInstance?.pending_operation_id ? t('plugins.detail.deployToNodesPendingTitle') : ''"
                @click="openDeployModal('deploy')"
              >
                {{ selectedInstance?.pending_operation_id ? t('plugins.detail.deployToNodesPending') : t('plugins.detail.deployToNodes') }}
              </BaseButton>
            </div>

            <BaseTabs
              v-if="showInstanceTabs"
              :tabs="instanceTabs"
              :model-value="selectedInstanceID"
              data-test="plugin-instance-tabs"
              @update:model-value="selectedInstanceID = $event"
            />
            <div class="plugin-target">
              <ul class="plugin-target__list">
                <li v-for="row in targetRows" :key="row.id" :data-test="row.label ? `plugin-face-${row.id}` : 'plugin-targets'">
                  <strong v-if="row.label">{{ row.label }}</strong>
                  <button
                    v-if="row.targets && showAgentExecutionStatus && instanceTargetIDs(selectedInstance).length"
                    class="plugin-target__jump"
                    type="button"
                    :title="row.title"
                    :aria-label="t('plugins.agentStatus.showNodes') + ' · ' + row.title"
                    data-test="plugin-view-targets"
                    @click="reviewTargets()"
                  >
                    {{ row.targets }}
                    <span class="i-ph-arrow-right" aria-hidden="true"></span>
                  </button>
                  <component v-else-if="row.targets" :is="row.label ? 'span' : 'strong'" :title="row.title">{{ row.targets }}</component>
                  <span v-if="row.stateLabel" :data-tone="row.tone" data-test="plugin-target-state">{{ row.stateLabel }}</span>
                </li>
              </ul>
              <div v-if="selectedInstance && canWrite" class="instance-actions">
                <BaseButton v-if="!formEmpty" variant="secondary" size="sm" @click="openConfigModal">{{ t('plugins.detail.editConfig') }}</BaseButton>
                <BaseActionMenu :items="instanceMenuItems" data-test="plugin-instance-menu" @select="startDeleteInstance" />
              </div>
            </div>
            <p v-if="selectedInstance && !canWrite" class="plugin-config-empty">{{ t('plugins.detail.readonlyInstance') }}</p>
          </section>

          <details v-if="detailFacts.length" class="plugin-disclosure plugin-details" data-test="plugin-details">
            <summary>{{ t('plugins.detail.detailsTitle') }}<span class="i-ph-caret-down" aria-hidden="true"></span></summary>
            <dl>
              <div v-for="[label, value] in detailFacts" :key="label">
                <dt>{{ label }}</dt>
                <dd>{{ value }}</dd>
              </div>
            </dl>
          </details>
        </div>

        <section
          v-else-if="activeTab === 'nodes' && showAgentExecutionStatus"
          id="tab-panel-nodes"
          class="plugin-section"
          role="tabpanel"
          data-test="plugin-agent-status-panel"
          :aria-label="t('plugins.detail.nodesPanelAria')"
        >
          <h2 class="visually-hidden">{{ t('plugins.detail.nodesPanelTitle') }}</h2>
          <BaseSegmented
            v-if="showInstanceTabs"
            :model-value="agentStatusScope"
            @update:model-value="setNodeView($event, 'all')"
            class="plugin-scope-toggle"
            size="sm"
            :options="nodeScopeOptions"
            :aria-label="t('plugins.detail.nodesScopeAria')"
            data-test="plugin-agent-scope-toggle"
          />
          <BaseTabs
            v-if="showInstanceTabs && agentStatusScope === 'instance'"
            :tabs="instanceTabs"
            :model-value="selectedInstanceID"
            data-test="plugin-nodes-instance-tabs"
            @update:model-value="selectedInstanceID = $event"
          />
          <PluginAgentStatusTable
            :key="agentStatusScope === 'all' ? 'all' : 'instance:' + selectedInstanceID"
            :statuses="filteredAgentStatuses"
            :filter="agentStatusFilter"
            show-logs
            @update:filter="setNodeView(agentStatusScope, $event)"
            @logs="viewAgentLogs"
            :agents="agents"
            :actionable="admin"
            :busy-agent="retryingAgent"
            :empty-text="agentStatusEmptyText"
            @retry="retryAgent"
            @uninstall="startUninstallAgentExecution"
          />
        </section>

        <div
          v-else-if="activeTab === 'logs'"
          id="tab-panel-logs"
          :aria-label="t('plugins.detail.tabs.logs')"
          class="plugin-workbench__panel"
          role="tabpanel"
          data-test="plugin-logs-panel"
        >
          <section class="plugin-section" data-test="plugin-instance-logs-panel">
            <h2 class="visually-hidden">{{ t('plugins.detail.logsPanelTitle') }}</h2>
            <BaseTabs
              v-if="showInstanceTabs"
              :tabs="instanceTabs"
              :model-value="selectedInstanceID"
              data-test="plugin-logs-instance-tabs"
              @update:model-value="selectLogInstance"
            />
            <PluginLogViewer
              v-if="selectedInstance"
              :key="selectedInstance.id"
              :plugin-id="detail.plugin.plugin_id"
              :instance-id="selectedInstance.id"
              :agents="logViewerAgents"
              :initial-agent-id="logTarget?.instance === selectedInstance.id ? logTarget.id : ''"
            />
            <p v-else class="plugin-config-empty">{{ t('plugins.detail.logsNoInstance') }}</p>
          </section>
        </div>

        <section
          v-else-if="activeTab === 'audit'"
          id="tab-panel-audit"
          class="plugin-section"
          role="tabpanel"
          :aria-label="t('plugins.detail.auditPanelTitle')"
          data-test="plugin-audit-panel"
        >
          <PluginOperationTimeline :operations="operations" :agents="agents" />
        </section>

        <div
          v-else-if="activeTab === 'maintenance'"
          id="tab-panel-maintenance"
          :aria-label="t('plugins.detail.tabs.maintenance')"
          class="plugin-workbench__panel"
          role="tabpanel"
          data-test="plugin-maintenance-tab-panel"
        >
          <section class="plugin-maintenance" data-test="plugin-maintenance-panel">
            <h2 class="visually-hidden">{{ t('plugins.detail.maintenanceTitle') }}</h2>
            <div class="plugin-maintenance__row">
              <strong>{{ t('plugins.detail.diagnosticsTitle') }}</strong>
              <BaseButton variant="secondary" size="sm" @click="exportSafeDiagnostics">{{ t('plugins.detail.exportDiagnostics') }}</BaseButton>
            </div>
            <div v-if="admin" class="plugin-maintenance__row">
              <div>
                <strong>{{ t('plugins.detail.rollbackTitle') }}</strong>
                <p v-if="!detail.plugin.rollback_package_digest">{{ t('plugins.detail.noRollback') }}</p>
                <details v-else class="plugin-disclosure plugin-rollback-preview" data-test="plugin-rollback-permissions">
                  <summary>{{ t('plugins.detail.rollbackPermissionsTitle') }}</summary>
                  <PluginPermissionList v-if="rollbackPermissions.length" :permissions="rollbackPermissions" />
                  <p v-else>{{ t('plugins.detail.rollbackNoPermissions') }}</p>
                </details>
              </div>
              <BaseButton
                variant="secondary"
                size="sm"
                :loading="busy === 'rollback'"
                :disabled="!!busy || !detail.plugin.rollback_package_digest"
                @click="handleLifecycleAction('rollback')"
              >
                {{ t('plugins.common.rollback') }}
              </BaseButton>
            </div>

            <div v-if="admin" class="plugin-maintenance__row" data-test="plugin-danger-zone">
              <div>
                <strong>{{ t('plugins.detail.dangerUninstallTitle') }}</strong>
                <p>{{ t('plugins.detail.dangerUninstallDesc') }}</p>
              </div>
              <BaseButton
                variant="danger"
                size="sm"
                data-test="plugin-uninstall"
                :disabled="!!busy"
                :title="uninstallNeedsDisable
                  ? t('plugins.detail.uninstallNeedsDisableTitle')
                  : (hasPendingOperation ? t('plugins.detail.uninstallPendingTitle') : t('plugins.detail.uninstallTitle'))"
                @click="handleLifecycleAction('uninstall')"
              >
                {{ t('plugins.common.uninstall') }}
              </BaseButton>
            </div>
          </section>
        </div>
      </div>

      <PluginDeployModal
        v-model="deployModalOpen"
        :plugin-id="detail.plugin.plugin_id"
        :instances="detail.instances"
        :instance="deployModalInstance"
        :published-entry="deployPublishedEntry"
        :intent="deployIntent"
        :can-submit="admin"
        :services="services"
        :service-seed="serviceSeed"
        :resource-groups="visibleResourceGroups"
        :config-schema="detail.package?.config_schema || null"
        :document="deploymentDocument"
        :form-empty="formEmpty"
        :desired-lifecycle="detail.plugin.desired_lifecycle"
        :current-lifecycle="detail.plugin.current_lifecycle"
        :package-detail="detail.package"
        :declaresHTTPBackend="hasHTTPBackend"
        :faces="declaredFaces"
        :initial-face="deployModalInitialFace"
        :target-eligibility="targetEligibility"
        @deployed="handleDeployed"
      />

      <PluginInstanceConfigModal
        v-model="configModalOpen"
        :plugin-id="detail.plugin.plugin_id"
        :instance="selectedInstance"
        :document="uiDocument"
        :config="formConfig"
        :secret-fields="selectedSecretFields"
        :config-schema="detail.package?.config_schema || null"
        :package-detail="detail.package"
        :hasHTTPBackend="hasHTTPBackend"
        :published-entries="publishedEntries"
        :agents="agents"
        :services="services"
        :service-seed="serviceSeed"
        :faces="declaredFaces"
        :initial-face="selectedFaceID"
        :can-write="canWrite"
        :can-publish="admin"
        :target-eligibility="targetEligibility"
        @saved="handleConfigSaved"
        @refreshed="handleConfigRefreshed"
        @delete-entry="startDeleteEntry"
      />

      <DeleteConfirmDialog
        :show="confirmDialog.visible"
        :title="confirmCopy.title"
        :message="confirmCopy.message"
        :name="confirmName"
        :confirm-text="confirmCopy.confirmText"
        :loading="confirmDialog.loading"
        :confirm-disabled="impactReview?.loading"
        :irreversible="!['disable', 'rollback'].includes(confirmDialog.action)"
        @confirm="confirmAction"
        @cancel="cancelConfirm"
      >
        <template #details>
          <PluginImpact
            v-if="confirmDialog.action !== 'delete-entry'"
            ref="impactReview"
            :detail="{ ...detail, published_entries: publishedEntries }"
            :instance-id="confirmDialog.action === 'delete-instance' ? confirmDialog.entry?.id : confirmDialog.entry?.instance_id"
            :agent-id="confirmDialog.action === 'uninstall-agent' ? confirmDialog.entry?.agent_id : ''"
            :services="services"
          />
        </template>
      </DeleteConfirmDialog>
    </template>
  </div>
</template>

<style scoped>
.plugin-detail-page,
.plugin-workbench,
.plugin-workbench__panel,
.plugin-section {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: var(--space-4);
  min-width: 0;
}

.plugin-detail-page {
  width: 100%;
  max-width: min(1120px, var(--page-max-width));
  margin: 0 auto;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  overflow-wrap: break-word;
  word-break: normal;
  container: plugin-page / inline-size;
}

.plugin-detail-header { margin-bottom: 0; }
.plugin-workbench { container: plugin-content / inline-size; scroll-margin-top: var(--space-2); }
.plugin-workbench__panel { gap: var(--space-4); }

@media (min-height: 36rem) {
  .plugin-workbench :deep(:is(button, a, input, select, summary)) { scroll-margin-top: 4rem; }
}

.plugin-entries,
.plugin-instances,
.plugin-maintenance,
.plugin-details {
  padding-block: var(--space-3);
  min-width: 0;
}
.plugin-details { border-top: 1px solid var(--color-border-subtle); }
.plugin-progress,
.plugin-task {
  min-width: 0;
  padding: var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}
.plugin-rollout {
  grid-column: 1 / -1;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
  min-width: 0;
  padding-block: var(--space-2) var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
}
.plugin-rollout > div { min-width: 0; flex: 1 1 17rem; }
.plugin-rollout strong { font-size: var(--text-base); font-weight: var(--font-semibold); }
.plugin-rollout span { color: var(--color-text-secondary); margin-inline-start: var(--space-3); }
.plugin-rollout p { margin: var(--space-1) 0 0; color: var(--color-danger-text); overflow-wrap: anywhere; }
.plugin-rollout--issues { padding: var(--space-4); border: 0; border-radius: var(--radius-lg); background: var(--color-danger-50); }
.plugin-progress { border-color: var(--color-info-border); }
.plugin-progress [role="status"] { color: var(--color-text-secondary); font-size: var(--text-xs); }
.plugin-task { background: var(--color-primary-50); border-color: color-mix(in srgb, var(--color-primary) 20%, transparent); }
.plugin-task__icon { color: var(--color-primary); font-size: 1.625rem; flex: none; }
.plugin-target__jump {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1) 0;
  min-width: 0;
  max-width: 100%;
  background: none;
  border: 0;
  cursor: pointer;
  text-align: start;
  color: var(--color-primary);
  font: inherit;
  font-weight: var(--font-medium);
  overflow-wrap: anywhere;
}
.plugin-target__jump { font-size: var(--text-base); }
.plugin-target__jump:hover { text-decoration: underline; text-underline-offset: 3px; }
.plugin-target__jump span { flex: none; }
.plugin-overview--paired .plugin-task, .plugin-details { grid-column: 1 / -1; }
@container plugin-page (min-width: 880px) {
  .plugin-overview--paired .plugin-instances { padding-inline-start: var(--space-6); border-inline-start: 1px solid var(--color-border-subtle); }
  .plugin-overview--paired { grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr); align-items: start; }
}
@container plugin-page (max-width: 720px) {
  .plugin-workbench__tabs :deep(.base-tabs__icon) { display: none; }
  .plugin-task, .plugin-progress { padding: var(--space-3-5); }
  .plugin-instances .plugin-section-heading, .plugin-entries .plugin-section-heading { gap: var(--space-2); }
}
.plugin-section { gap: var(--space-3); }

.plugin-detail-empty-actions,
.plugin-detail-summary,
.plugin-lifecycle-controls,
.instance-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.plugin-detail-summary {
  min-width: 0;
  gap: var(--space-1) var(--space-3);
  color: var(--color-text-secondary);
  line-height: 1.5;
}
.plugin-detail-summary > * { min-width: 0; max-width: 100%; }

.plugin-detail-summary a { color: var(--color-primary); font-weight: var(--font-medium); text-decoration: none; }
.plugin-detail-summary a:hover { text-decoration: underline; text-underline-offset: 3px; }
.plugin-detail-summary .is-unofficial,
.plugin-detail-page [data-tone="warning"] { color: var(--color-warning-text); }
.plugin-detail-page [data-tone="info"] { color: var(--color-info-text); }
.plugin-detail-page [data-tone="danger"] { color: var(--color-danger-text); }

.plugin-detail-page h2:not(.visually-hidden) {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  line-height: var(--leading-tight);
}

.plugin-section-heading,
.plugin-task,
.plugin-target,
.plugin-maintenance__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  min-width: 0;
}

.plugin-section-heading { min-height: var(--control-height-sm); }
.plugin-section-heading h2 {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
}
.plugin-section-heading h2 span { color: var(--color-primary); font-size: 1.1875rem; }
.plugin-instances .plugin-section-heading, .plugin-entries .plugin-section-heading {
  padding-bottom: var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
}
.plugin-instances .plugin-target { min-height: 2.875rem; }
.plugin-entries .plugin-http-entries__list :deep(.plugin-http-entry:first-child) { padding-top: 0; }
.plugin-entries .plugin-http-entries__list :deep(.plugin-http-entry:last-child) { padding-bottom: 0; }
.plugin-task__body { display: grid; grid-template-columns: minmax(0, 1fr); min-width: 0; gap: var(--space-1); flex: 1 1 17rem; }
.plugin-task p,
.plugin-maintenance p,
.plugin-config-empty {
  margin: 0;
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.plugin-task .plugin-task__purpose { color: var(--color-text-primary); }
.plugin-http-entries__list, .plugin-target__list { padding: 0; margin: 0; list-style: none; }
.plugin-target__list { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-2); flex: 1 1 14rem; min-width: 0; color: var(--color-text-secondary); }
.plugin-target__list li { display: flex; flex-wrap: wrap; align-items: baseline; min-width: 0; gap: var(--space-0-5) var(--space-3); }
.plugin-target__list li > * { min-width: 0; max-width: 100%; }
.plugin-target__list strong { color: var(--color-text-primary); font-size: var(--text-base); font-weight: var(--font-medium); }
.instance-actions { margin-inline-start: auto; }

.plugin-disclosure summary { width: fit-content; cursor: pointer; color: var(--color-text-secondary); line-height: 1.7; }
.plugin-disclosure summary:hover { color: var(--color-primary); }
.plugin-disclosure[open] > summary { margin-bottom: var(--space-3); }
.plugin-details { padding-block: 0; }
.plugin-details[open] { padding-bottom: var(--space-4); }
.plugin-details > summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: auto;
  min-height: 3rem;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  list-style: none;
}
.plugin-details > summary::-webkit-details-marker { display: none; }
.plugin-details > summary > span { color: var(--color-text-tertiary); }
.plugin-details[open] > summary { margin-bottom: 0; }
.plugin-details[open] > summary > span { transform: rotate(180deg); }
.plugin-disclosure dl { display: grid; grid-template-columns: minmax(0, 1fr); min-width: 0; gap: var(--space-2); margin: 0; }
.plugin-disclosure dl > div { display: grid; grid-template-columns: 6.5rem minmax(0, 1fr); gap: var(--space-3); }
.plugin-disclosure dt { color: var(--color-text-secondary); }
.plugin-disclosure dd { min-width: 0; margin: 0; }
.plugin-scope-toggle { justify-self: start; }

.plugin-maintenance__row { padding-block: var(--space-4); }
.plugin-maintenance__row:first-of-type { padding-top: 0; }
.plugin-maintenance__row:last-of-type { padding-bottom: 0; }
.plugin-maintenance__row:last-of-type .btn--danger { min-height: var(--control-height-md); }
.plugin-maintenance__row + .plugin-maintenance__row { border-top: 1px solid var(--color-border-subtle); }
.plugin-maintenance__row > div { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-1); flex: 1 1 14rem; min-width: 0; }
.plugin-maintenance strong { font-weight: var(--font-medium); }
.plugin-maintenance .btn { min-width: 5rem; }
.plugin-rollback-preview { max-width: 38rem; }

@container plugin-page (max-width: 640px) {
  .plugin-lifecycle-controls { gap: var(--space-1); }
  .plugin-lifecycle-controls .btn { padding-inline: var(--space-2-5); }
  .plugin-workbench__tabs :deep(.base-tabs__tab) { padding-inline: var(--space-2); }
  .plugin-workbench__tabs :deep(.base-tabs__badge) { padding-inline: var(--space-1); }
  .plugin-task > .btn { flex: 1 1 100%; }
  .plugin-maintenance__row > div { flex: 1 1 0; }
}

@container plugin-page (max-width: 380px) {
  .plugin-workbench__tabs :deep(.base-tabs__tab) { padding-inline: var(--space-1-5); }
  .plugin-workbench__tabs:lang(en) :deep(.base-tabs__tab) { font-size: var(--text-xs); padding-inline: 3px; }
  .plugin-target__list { flex-basis: 9rem; }
  .plugin-task__icon { display: none; }
}
</style>
