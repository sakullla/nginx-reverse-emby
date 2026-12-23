<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { fetchAgentOptions } from '../../api'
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
import { copyText } from '../../utils/clipboard.js'
import { describePluginPermission } from '../../utils/pluginPermissions'
import { pluginVisual } from '../../utils/pluginPresentation.js'
import {
  bindServiceOptionsToDocument,
  documentNeedsServiceOptions,
  documentServiceKind,
  fetchVisibleServices,
  filterAndNormalizeBindings
} from '../../components/plugins/pluginServiceSelection.js'
import BaseBadge from '../../components/base/BaseBadge.vue'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import BaseTabs from '../../components/base/BaseTabs.vue'
import DeleteConfirmDialog from '../../components/DeleteConfirmDialog.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import PageHeader from '../../components/base/PageHeader.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import PluginAgentStatusTable from '../../components/plugins/PluginAgentStatusTable.vue'
import PluginDeployModal from '../../components/plugins/PluginDeployModal.vue'
import PluginInstanceConfigModal from '../../components/plugins/PluginInstanceConfigModal.vue'
import PluginLogViewer from '../../components/plugins/PluginLogViewer.vue'
import PluginOperationTimeline from '../../components/operations/PluginOperationTimeline.vue'

const WORKBENCH_TAB_IDS = ['overview', 'nodes', 'logs', 'maintenance']
const FAILED_OPERATION_STATUSES = new Set(['failed', 'error', 'cancelled', 'canceled', 'rejected'])
const IN_PROGRESS_OPERATION_STATUSES = new Set(['pending', 'running', 'applying', 'in_progress', 'queued'])
const KNOWN_LIFECYCLES = new Set(['installed', 'active', 'enabled', 'degraded', 'disabled', 'upgrading', 'applying', 'rolling_back'])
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
const selectedInstanceID = ref('')
const selectedFaceID = ref('')
const agentStatusScope = ref('instance')
const retryingAgent = ref('')
const copiedEntryKey = ref('')
const deployModalOpen = ref(false)
const configModalOpen = ref(false)
const deployIntent = ref('deploy')
const deployPublishedEntry = ref(null)

let copiedEntryTimer = 0

function normalizeWorkbenchTab(raw, allowNodes = true) {
  const value = String(Array.isArray(raw) ? raw[0] : (raw ?? '')).trim()
  if (value === 'nodes' && !allowNodes) return 'overview'
  return WORKBENCH_TAB_IDS.includes(value) ? value : 'overview'
}

const activeTab = ref(normalizeWorkbenchTab(route?.query?.tab, true))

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
const lifecycleLabel = computed(() => {
  if (KNOWN_LIFECYCLES.has(currentLifecycle.value)) {
    return t(`plugins.detail.lifecycle.${currentLifecycle.value}`)
  }
  return detail.value?.plugin?.current_lifecycle || t('plugins.common.unknown')
})
const lifecycleTone = computed(() => {
  if (['active', 'enabled'].includes(currentLifecycle.value)) return 'success'
  if (['degraded', 'failed', 'crashed'].includes(currentLifecycle.value)) return 'danger'
  if (['upgrading', 'applying', 'rolling_back'].includes(currentLifecycle.value)) return 'warning'
  return 'neutral'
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

const deploymentStatusLabel = computed(() => (
  (detail.value?.instances || []).length ? t('plugins.detail.deployed') : t('plugins.detail.undeployed')
))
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

function formatVersionTag(version) {
  const text = String(version || '').trim()
  if (!text) return ''
  return /^v/i.test(text) ? text : `v${text}`
}

function isAgentStatusFailure(value) {
  const normalized = String(value || '').trim().toLowerCase()
  return ['failed', 'degraded', 'crashed'].includes(normalized) || /(?:fail|error|crash)/.test(normalized)
}

function isAgentStatusAbnormal(status) {
  const agent = agents.value.find((item) => String(item?.id || '') === String(status?.agent_id || '').trim())
  const agentState = String(agent?.status || '').trim().toLowerCase()
  if (status?.available === false || ['offline', 'unreachable', 'disconnected'].includes(agentState)) return true
  if (isAgentStatusFailure(status?.runtime_state)) return true
  if (isAgentStatusFailure(status?.operation_status)) return true
  if (isAgentStatusFailure(status?.last_apply_status)) return true
  return false
}

const abnormalAgentCount = computed(() => {
  const byTarget = new Map()
  for (const status of detail.value?.agent_statuses || []) {
    const key = `${String(status?.instance_id || '').trim()}\u0000${String(status?.agent_id || '').trim()}`
    const current = byTarget.get(key)
    const priority = String(status?.target_scope || '').trim().toLowerCase() === 'pending' ? 1 : 0
    const currentPriority = String(current?.target_scope || '').trim().toLowerCase() === 'pending' ? 1 : 0
    if (!current || priority >= currentPriority) byTarget.set(key, status)
  }
  let count = 0
  for (const status of byTarget.values()) {
    if (isAgentStatusAbnormal(status)) count += 1
  }
  return count
})

const logsTabBadge = computed(() => {
  let inProgress = 0
  let failed = 0
  for (const op of operations.value || []) {
    const status = String(op?.status || '').trim().toLowerCase()
    if (IN_PROGRESS_OPERATION_STATUSES.has(status)) inProgress += 1
    else if (FAILED_OPERATION_STATUSES.has(status)) failed += 1
  }
  if (inProgress > 0) return { text: t('plugins.detail.tabs.inProgressBadge', { count: inProgress }), tone: 'warning' }
  if (failed > 0) return { text: t('plugins.detail.tabs.failedBadge', { count: failed }), tone: 'danger' }
  return null
})

const workbenchTabs = computed(() => {
  const tabs = [
    { id: 'overview', label: t('plugins.detail.tabs.overview'), dataTest: 'plugin-tab-overview' }
  ]
  if (showAgentExecutionStatus.value) {
    tabs.push({
      id: 'nodes',
      label: t('plugins.detail.tabs.nodes'),
      badge: abnormalAgentCount.value > 0 ? abnormalAgentCount.value : undefined,
      badgeTone: 'danger',
      dataTest: 'plugin-tab-nodes'
    })
  }
  tabs.push({
    id: 'logs',
    label: t('plugins.detail.tabs.logs'),
    badge: logsTabBadge.value?.text,
    badgeTone: logsTabBadge.value?.tone,
    dataTest: 'plugin-tab-logs'
  })
  tabs.push({
    id: 'maintenance',
    label: t('plugins.detail.tabs.maintenance'),
    dataTest: 'plugin-tab-maintenance'
  })
  return tabs
})

function selectWorkbenchTab(tabId) {
  const normalized = normalizeWorkbenchTab(tabId, showAgentExecutionStatus.value)
  if (activeTab.value !== normalized) {
    activeTab.value = normalized
  }
  if (typeof router?.replace === 'function') {
    const rawCurrent = route?.query?.tab
    const currentQueryTab = String(Array.isArray(rawCurrent) ? rawCurrent[0] : (rawCurrent ?? '')).trim()
    const targetQueryTab = normalized === 'overview' ? '' : normalized
    if (currentQueryTab !== targetQueryTab) {
      const nextQuery = { ...(route?.query || {}) }
      if (targetQueryTab) nextQuery.tab = targetQueryTab
      else delete nextQuery.tab
      router.replace({ query: nextQuery })
    }
  }
}

watch(
  () => route?.query?.tab,
  (nextTab) => {
    const normalized = normalizeWorkbenchTab(nextTab, showAgentExecutionStatus.value)
    if (activeTab.value !== normalized) {
      activeTab.value = normalized
    }
  }
)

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
const showInstanceTabs = computed(() => instanceTabs.value.length > 1)
const faceTabs = computed(() => declaredFaces.value.map((face) => ({
  id: face.face_id,
  label: face.face_id === 'local-management'
    ? t('plugins.detail.localManagementFace')
    : face.face_id === 'agent-execution'
      ? t('plugins.detail.agentExecutionFace')
      : face.face_id
})))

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
const detailVisual = computed(() => pluginVisual(detail.value))
const confirmName = computed(() => {
  if (confirmDialog.value.action === 'delete-instance') return selectedInstance.value?.id || ''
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
const isUpgrading = computed(() => {
  const plugin = detail.value?.plugin
  if (!plugin) return false
  if (String(plugin.current_lifecycle || '').trim() === 'upgrading') return true
  return String(plugin.pending_kind || '').trim() === 'upgrade' && Boolean(String(plugin.pending_operation_id || '').trim())
})
const taskState = computed(() => {
  if (isUpgrading.value) return 'upgrading'
  if (!(detail.value?.instances || []).length) return 'undeployed'
  if (!hasHTTPBackend.value) return 'deployed'
  if (!publishedEntries.value.length) return 'unpublished'
  if (!publishedEntries.value.some((entry) => entry.enabled && entry.accessible)) return 'published-unavailable'
  return 'available'
})
const taskStateLabel = computed(() => t(`plugins.detail.taskStates.${taskState.value}`))
const manageHref = computed(() => {
  const pluginID = String(detail.value?.plugin?.plugin_id || '').trim()
  const routeID = String(detail.value?.package?.manifest?.ui_route_id || '').trim()
  const routeMatch = (uiRoutes.value || []).find((item) => {
    const id = String(item?.id || '').trim()
    return id && ((pluginID && id === pluginID) || (routeID && id === routeID))
  })
  return String(routeMatch?.href || '').trim()
})
const pluginPurpose = computed(() => {
  const description = String(detail.value?.package?.manifest?.description || '').trim()
  if (description) return description
  return hasHTTPBackend.value
    ? t('plugins.detail.purposeDefaultHttp')
    : t('plugins.detail.purposeDefaultOther')
})
const taskHint = computed(() => {
  switch (taskState.value) {
    case 'upgrading':
      return t('plugins.detail.taskHints.upgrading')
    case 'undeployed':
      return ownsSingletonControlPlaneSurface.value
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
const showUninstallOnTask = computed(() => admin.value && !hasInstances.value)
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

onMounted(() => {
  void load()
  refreshTimer = window.setInterval(() => {
    if (busy.value || configModalOpen.value || deployModalOpen.value || confirmDialog.value.visible) return
    void load({ background: true })
  }, refreshIntervalMs)
})

onBeforeUnmount(() => {
  if (refreshTimer) window.clearInterval(refreshTimer)
  if (copiedEntryTimer) window.clearTimeout(copiedEntryTimer)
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
      services.value = await fetchVisibleServices({ kind })
      if (servicesCache.request === request) servicesCache = { kind, at: Date.now(), request: null }
    } catch {
      services.value = []
      if (servicesCache.request === request) servicesCache = { kind: null, at: 0, request: null }
    }
  })()
  servicesCache = { kind, at: 0, request }
  return request
}

// Shared with the Sidebar's cached ['plugin-ui-routes'] query.
const loadPluginUIRoutes = usePluginUIRoutesLoader()

async function load({ background = false, notifyOnError = false } = {}) {
  if (refreshInFlight) return
  refreshInFlight = true
  if (!background) {
    loading.value = true
    error.value = ''
  }
  try {
    if (!actor.value) await refreshActor()
    const pluginID = String(route.params.id || '')
    const [nextDetail, nextOperations, nextGroups, nextRoutes] = await Promise.all([
      fetchPluginDetail(pluginID),
      fetchPluginOperations(pluginID),
      fetchResourceGroups().catch(() => []),
      loadPluginUIRoutes()
    ])
    // Node names and states only for the nodes this plugin mentions (one
    // /agents/options?ids= request), never the full node list.
    const [nextAgents] = await Promise.all([
      loadReferencedAgents(nextDetail, nextOperations),
      refreshServices(nextDetail?.package)
    ])
    const visibleDetail = filterPluginDetailForActor(nextDetail, actor.value)
    if (!visibleDetail) throw new Error(t('plugins.detail.noPermissionView'))
    const previousInstanceID = selectedInstanceID.value
    detail.value = visibleDetail
    operations.value = nextOperations
    agents.value = (Array.isArray(nextAgents) ? nextAgents : []).filter((agent) => String(agent?.id || '').trim())
    uiRoutes.value = Array.isArray(nextRoutes) ? nextRoutes : []
    resourceGroups.value = Array.isArray(nextGroups) ? nextGroups : []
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
  } catch (cause) {
    const message = humanLoadError(cause, t('plugins.detail.loadErrorDefault'))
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
    refreshInFlight = false
    if (!background) loading.value = false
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

function publishedEntryHref(entry) {
  const url = String(entry?.frontend_url || '').trim()
  return /^https?:\/\//i.test(url) ? url : ''
}

async function copyPublishedEntry(entry) {
  const url = sanitizePluginText(entry?.frontend_url || '').trim()
  if (!url) return
  const result = await copyText(url)
  if (result.ok) {
    copiedEntryKey.value = publishedEntryKey(entry)
    if (copiedEntryTimer) window.clearTimeout(copiedEntryTimer)
    copiedEntryTimer = window.setTimeout(() => { copiedEntryKey.value = '' }, 2000)
    messageStore.success(t('plugins.detail.entryCopied'))
  } else {
    messageStore.error(result.error || t('plugins.detail.entryCopyFailed'))
  }
}

// Node ids the plugin's detail and operations mention.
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

async function loadReferencedAgents(nextDetail, nextOperations) {
  const ids = referencedAgentIDs(nextDetail, nextOperations)
  if (!ids.length) return []
  try {
    const page = await fetchAgentOptions({ ids, pageSize: Math.min(ids.length, 200) })
    return Array.isArray(page?.items) ? page.items : []
  } catch {
    // Names fall back to ids.
    return agents.value
  }
}

function agentLabel(agentID) {
  const id = String(agentID || '').trim()
  const agent = agents.value.find((item) => String(item?.id || '') === id)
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

const logViewerAgents = computed(() => instanceTargetIDs(selectedInstance.value)
  .map((id) => {
    const key = String(id || '').trim()
    if (!key) return null
    const match = agents.value.find((item) => String(item?.id || '').trim() === key)
    return { id: key, name: String(match?.name || '').trim() }
  })
  .filter(Boolean))

function faceHostScope(faceID) {
  const face = declaredFaces.value.find((item) => item?.face_id === faceID)
  return sanitizePluginText(face?.host_scope || '')
}

function faceStateTone(state) {
  const value = String(state || '').trim().toLowerCase()
  if (['failed', 'degraded', 'crashed'].includes(value)) return 'danger'
  if (['active', 'ready', 'applied', 'enabled'].includes(value)) return 'success'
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
  if (state === 'available' || state === 'deployed') return 'success'
  if (state === 'upgrading' || state === 'unpublished' || state === 'undeployed') return 'warning'
  if (state === 'published-unavailable') return 'danger'
  return 'neutral'
}

function agentExecutionTargetLabels(instance) {
  if (!instance) return t('plugins.detail.undeployed')
  const labels = instanceTargetLabels(instance)
  return labels === '—' ? t('plugins.detail.noAgentSelected') : labels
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
  if (action === 'delete-instance' ? !canWrite.value : !admin.value) return
  confirmDialog.value.loading = true
  try {
    if (action === 'uninstall') {
      await uninstallPluginWithPrep()
      confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
      messageStore.success(t('plugins.detail.toast.uninstalled'))
      await router.push('/plugins')
    } else if (action === 'delete-instance') {
      await deletePluginInstance(detail.value.plugin.plugin_id, selectedInstance.value.id)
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

function humanLoadError(cause, fallback) {
  const raw = sanitizePluginText(cause?.message || fallback || '').trim()
  if (/status code 5\d\d|network error|failed to fetch|502/i.test(raw)) {
    return t('plugins.common.serviceUnavailable')
  }
  return raw || fallback || t('plugins.common.loadFailed')
}

function startUninstallAgentExecution(status) {
  if (!admin.value || busy.value || !status) return
  confirmDialog.value = { visible: true, loading: false, action: 'uninstall-agent', entry: status }
}

async function uninstallAgentExecutionFace(status) {
  const agentID = String(status?.agent_id || '').trim()
  const instanceID = String(status?.instance_id || '').trim()
  const instance = (detail.value?.instances || []).find((item) => item.id === instanceID) || selectedInstance.value
  if (!instance?.id || !agentID) throw new Error(t('plugins.detail.toast.invalidAgentTarget'))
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
      <PageHeader class="plugin-detail-header" :title="pluginName">
        <template #eyebrow>
          <RouterLink to="/plugins" class="back-link">{{ t('plugins.detail.backToList') }}</RouterLink>
        </template>
        <template #leading>
          <span
            class="plugin-detail-icon"
            :class="`plugin-detail-icon--${detailVisual.tone}`"
            aria-hidden="true"
          ><span :class="detailVisual.icon"></span></span>
        </template>
        <template #badge>
          <BaseBadge :tone="lifecycleTone" size="sm" dot>{{ lifecycleLabel }}</BaseBadge>
        </template>
        <template #meta>
          <div class="plugin-detail-summary">
            <span v-if="pluginVersion" class="plugin-detail-summary__version">{{ pluginVersion }}</span>
            <span>{{ sourceLabel }}</span>
            <span>{{ deploymentStatusLabel }}</span>
            <RouterLink
              v-if="availableUpdate && availableUpdateHref"
              class="plugin-upgrade-pill"
              data-test="plugin-available-update"
              :to="availableUpdateHref"
            >
              {{ t('plugins.common.updateToArrow', { version: formatVersionTag(availableUpdate.version) }) }}
            </RouterLink>
          </div>
        </template>
        <template #actions>
          <div class="plugin-lifecycle-controls" data-test="plugin-lifecycle-controls">
            <BaseButton
              variant="secondary"
              size="sm"
              data-test="plugin-detail-refresh"
              :loading="manualRefreshing"
              :disabled="manualRefreshing"
              @click="handleManualRefresh"
            >
              <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
              <span>{{ t('plugins.common.refresh') }}</span>
            </BaseButton>
            <template v-if="admin">
              <BaseButton
                variant="secondary"
                size="sm"
                data-test="plugin-lifecycle-enable"
                :loading="busy === 'enable'"
                :disabled="Boolean(busy) || isAlreadyEnabled"
                :title="isAlreadyEnabled ? t('plugins.detail.alreadyEnabledTitle') : t('plugins.detail.enableTitle')"
                @click="handleLifecycleAction('enable')"
              >
                {{ t('plugins.common.enable') }}
              </BaseButton>
              <BaseButton
                variant="secondary"
                size="sm"
                data-test="plugin-lifecycle-disable"
                :loading="busy === 'disable'"
                :disabled="Boolean(busy) || isAlreadyDisabled"
                :title="isAlreadyDisabled ? t('plugins.detail.alreadyDisabledTitle') : t('plugins.detail.disableTitle')"
                @click="handleLifecycleAction('disable')"
              >
                {{ t('plugins.common.disable') }}
              </BaseButton>
            </template>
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

      <section
        v-if="hasPendingOperation"
        class="plugin-ops-panel"
        data-test="plugin-pending-progress"
        :aria-label="t('plugins.detail.pendingProgressAria')"
      >
        <header class="plugin-ops-panel__head">
          <div>
            <h2>{{ t('plugins.detail.pendingProgressTitle') }}</h2>
            <p>{{ t('plugins.detail.pendingProgressDesc') }}</p>
          </div>
          <BaseButton
            variant="secondary"
            size="sm"
            :loading="manualRefreshing"
            :disabled="manualRefreshing"
            @click="handleManualRefresh"
          >
            {{ t('plugins.common.refreshStatus') }}
          </BaseButton>
        </header>
        <PluginOperationTimeline :operations="operations" :agents="agents" />
      </section>

      <div class="plugin-workbench">
        <BaseTabs
          class="plugin-workbench__tabs"
          :tabs="workbenchTabs"
          :model-value="activeTab"
          :aria-label="t('plugins.detail.workbenchTabsAria')"
          data-test="plugin-workbench-tabs"
          @update:model-value="selectWorkbenchTab"
        />

        <div
          v-if="activeTab === 'overview'"
          id="tab-panel-overview"
          class="plugin-workbench__panel"
          role="tabpanel"
          data-test="plugin-overview-panel"
        >
          <section class="plugin-task" data-test="plugin-task-center" :aria-label="t('plugins.detail.taskAria')">
            <div class="plugin-task__head">
              <p class="plugin-task__purpose">{{ pluginPurpose }}</p>
              <p class="plugin-task__status" data-test="plugin-task-status">
                <BaseBadge :tone="taskStateTone(taskState)" dot>{{ taskStateLabel }}</BaseBadge>
              </p>
            </div>
            <p v-if="taskHint" class="plugin-task__hint">{{ taskHint }}</p>
            <p v-if="!admin && showPrimaryTask" class="plugin-task__hint">
              {{ t('plugins.detail.readonlyNextHint') }}
            </p>

            <div v-if="manageHref" class="plugin-task__cta" data-test="plugin-manage-open">
              <a class="btn btn--primary" data-test="plugin-open-manage" :href="manageHref">{{ t('plugins.common.openManagePage') }}</a>
              <p>{{ t('plugins.detail.openManageDesc') }}</p>
            </div>

            <div v-if="publishedEntries.length" class="plugin-http-entries" data-test="plugin-published-entries">
              <header class="plugin-http-entries__head">
                <div>
                  <h2>{{ t('plugins.detail.httpEntriesTitle') }}</h2>
                  <p>{{ t('plugins.detail.httpEntriesDesc') }}</p>
                </div>
                <span class="plugin-http-entries__count">{{ t('plugins.detail.httpEntriesCount', { count: publishedEntries.length }) }}</span>
              </header>
              <ul class="plugin-http-entries__list">
                <li
                  v-for="entry in publishedEntries"
                  :key="publishedEntryKey(entry)"
                  class="plugin-http-entry"
                  data-test="plugin-published-entry"
                >
                  <div class="plugin-http-entry__main">
                    <a
                      v-if="publishedEntryHref(entry)"
                      class="plugin-http-entry__url"
                      :href="publishedEntryHref(entry)"
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      <span>{{ sanitizePluginText(entry.frontend_url) }}</span>
                      <span class="i-ph-arrow-square-out plugin-http-entry__url-icon" aria-hidden="true"></span>
                    </a>
                    <strong v-else class="plugin-http-entry__url">{{ sanitizePluginText(entry.frontend_url) }}</strong>
                    <div class="plugin-http-entry__meta">
                      <BaseBadge :tone="entry.enabled ? 'success' : 'neutral'" size="sm" dot>
                        {{ entry.enabled ? t('plugins.common.enabled') : t('plugins.common.disabled') }}
                      </BaseBadge>
                      <BaseBadge :tone="entry.accessible ? 'success' : 'warning'" size="sm" dot>
                        {{ entry.accessible ? t('plugins.common.accessible') : t('plugins.common.notAccessible') }}
                      </BaseBadge>
                      <span class="plugin-http-entry__node">{{ t('plugins.common.nodePrefix', { name: agentLabel(entry.agent_id) }) }}</span>
                      <RouterLink
                        v-if="publishedEntryServiceID(entry)"
                        :to="`/services/${publishedEntryServiceID(entry)}`"
                        class="plugin-http-entry__service-link"
                        data-test="plugin-entry-service-link"
                      >
                        {{ t('plugins.common.servicePrefix', { id: publishedEntryServiceID(entry) }) }}
                      </RouterLink>
                    </div>
                  </div>
                  <div class="plugin-http-entry__actions">
                    <BaseButton
                      variant="ghost"
                      size="sm"
                      data-test="plugin-copy-entry"
                      @click="copyPublishedEntry(entry)"
                    >
                      {{ copiedEntryKey === publishedEntryKey(entry) ? t('plugins.common.copied') : t('plugins.common.copyLink') }}
                    </BaseButton>
                    <BaseButton
                      v-if="admin"
                      variant="secondary"
                      size="sm"
                      :disabled="!!busy"
                      @click="startEditEntry(entry)"
                    >
                      {{ t('plugins.detail.editEntry') }}
                    </BaseButton>
                    <BaseButton
                      v-if="admin"
                      variant="danger-soft"
                      size="sm"
                      data-test="plugin-delete-entry"
                      :disabled="!!busy"
                      @click="startDeleteEntry(entry)"
                    >
                      {{ t('plugins.detail.deleteEntry') }}
                    </BaseButton>
                  </div>
                </li>
              </ul>
              <button
                v-if="admin && hasHTTPBackend"
                class="plugin-http-entries__add"
                type="button"
                :disabled="!!busy"
                @click="startExtraDomain"
              >
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <line x1="12" y1="5" x2="12" y2="19" />
                  <line x1="5" y1="12" x2="19" y2="12" />
                </svg>
                {{ t('plugins.detail.addEntry') }}
              </button>
            </div>

            <div v-if="showPrimaryTask || showUninstallOnTask" class="plugin-task__actions">
              <BaseButton
                v-if="showPrimaryTask"
                variant="primary"
                data-test="plugin-task-primary"
                :disabled="!!busy || !admin"
                @click="startPrimaryTask"
              >
                {{ primaryTaskLabel }}
              </BaseButton>
              <BaseButton
                v-if="showUninstallOnTask"
                variant="danger-soft"
                data-test="plugin-task-uninstall"
                :disabled="!!busy"
                @click="handleLifecycleAction('uninstall')"
              >
                {{ t('plugins.common.uninstall') }}
              </BaseButton>
            </div>
          </section>

          <section class="plugin-section plugin-instances" data-test="plugin-instances">
            <div class="plugin-section-heading">
              <div>
                <h2>{{ t('plugins.detail.instancesTitle') }}</h2>
                <p v-if="showInstanceTabs">{{ t('plugins.detail.instancesSubtitleMulti') }}</p>
                <p v-else-if="selectedInstance">{{ instanceTabLabel(selectedInstance) }}</p>
                <p v-else>{{ t('plugins.detail.instancesEmptySubtitle') }}</p>
              </div>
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
            <BaseTabs
              v-if="faceTabs.length > 1"
              :tabs="faceTabs"
              :model-value="selectedFaceID"
              data-test="plugin-face-switch"
              @update:model-value="selectedFaceID = $event"
            />
            <div v-if="hasDeclaredFaceProjection" class="plugin-face-list" :aria-label="t('plugins.detail.facesAria')">
              <section
                v-if="hasLocalManagementFace && selectedFaceID === 'local-management'"
                class="plugin-face"
                data-test="plugin-face-local-management"
              >
                <div class="plugin-face__heading">
                  <div>
                    <strong>{{ t('plugins.detail.localManagementFace') }}</strong>
                    <small v-if="faceHostScope('local-management')">{{ faceHostScope('local-management') }}</small>
                  </div>
                  <BaseBadge :tone="faceStateTone(localManagementState(selectedInstance))" size="sm" dot>
                    {{ localManagementStateLabel(selectedInstance) }}
                  </BaseBadge>
                </div>
                <p>{{ t('plugins.detail.localManagementDesc', { target: canonicalLocalTargetID || t('plugins.detail.localTargetDefault') }) }}</p>
              </section>
              <section
                v-if="hasAgentExecutionFace && selectedFaceID === 'agent-execution'"
                class="plugin-face"
                data-test="plugin-face-agent-execution"
              >
                <div class="plugin-face__heading">
                  <div>
                    <strong>{{ t('plugins.detail.agentExecutionFace') }}</strong>
                    <small v-if="faceHostScope('agent-execution')">{{ faceHostScope('agent-execution') }}</small>
                  </div>
                  <BaseBadge tone="neutral" size="sm">{{ t('plugins.detail.agentTargetsCount', { count: instanceTargetIDs(selectedInstance).length }) }}</BaseBadge>
                </div>
                <p>{{ t('plugins.detail.agentExecutionDesc', { targets: agentExecutionTargetLabels(selectedInstance) }) }}</p>
              </section>
            </div>
            <div v-if="selectedInstance" class="instance-facts">
              <div class="instance-facts__chips">
                <span class="instance-facts__chip">{{ t('plugins.detail.configVersionLabel', { version: selectedInstance.config_version }) }}</span>
                <template v-if="!hasDeclaredFaceProjection">
                  <span class="instance-facts__chip">{{ t('plugins.detail.targetLabel', { targets: instanceTargetLabels(selectedInstance) }) }}</span>
                  <span class="instance-facts__chip instance-facts__chip--status">{{ t('plugins.detail.statusLabel', { status: localManagementStateLabel(selectedInstance) }) }}</span>
                </template>
                <span v-if="selectedInstance.bindings?.length" class="instance-facts__bindings" data-test="plugin-instance-bindings-count">
                  {{ t('plugins.detail.boundServicesLabel', { count: selectedInstance.bindings.length }) }}
                </span>
              </div>
              <div v-if="canWrite" class="instance-actions">
                <BaseButton v-if="!formEmpty" variant="secondary" size="sm" @click="openConfigModal">{{ t('plugins.detail.editConfig') }}</BaseButton>
                <BaseButton
                  variant="danger-soft"
                  size="sm"
                  data-test="plugin-delete-instance"
                  :disabled="!!busy"
                  @click="confirmDialog = { visible: true, loading: false, action: 'delete-instance', entry: null }"
                >
                  {{ t('plugins.detail.deleteInstance') }}
                </BaseButton>
              </div>
            </div>
            <p v-else class="plugin-config-empty">{{ t('plugins.detail.notDeployed') }}</p>
            <p v-if="selectedInstance && !canWrite" class="plugin-config-empty">{{ t('plugins.detail.readonlyInstance') }}</p>
          </section>
        </div>

        <section
          v-else-if="activeTab === 'nodes' && showAgentExecutionStatus"
          id="tab-panel-nodes"
          class="plugin-section plugin-status-section"
          role="tabpanel"
          data-test="plugin-agent-status-panel"
          :aria-label="t('plugins.detail.nodesPanelAria')"
        >
          <header class="plugin-ops-panel__head plugin-status-section__head">
            <div>
              <h2>{{ t('plugins.detail.nodesPanelTitle') }}</h2>
              <p>{{ t('plugins.detail.nodesPanelDesc') }}</p>
            </div>
            <div
              v-if="showInstanceTabs"
              class="plugin-scope-toggle"
              role="group"
              :aria-label="t('plugins.detail.nodesScopeAria')"
              data-test="plugin-agent-scope-toggle"
            >
              <button
                type="button"
                class="plugin-scope-toggle__btn"
                :class="{ 'is-active': agentStatusScope === 'instance' }"
                :aria-pressed="agentStatusScope === 'instance'"
                data-test="plugin-agent-scope-instance"
                @click="agentStatusScope = 'instance'"
              >
                {{ t('plugins.detail.nodesScopeInstance') }}
              </button>
              <button
                type="button"
                class="plugin-scope-toggle__btn"
                :class="{ 'is-active': agentStatusScope === 'all' }"
                :aria-pressed="agentStatusScope === 'all'"
                data-test="plugin-agent-scope-all"
                @click="agentStatusScope = 'all'"
              >
                {{ t('plugins.detail.nodesScopeAll') }}
              </button>
            </div>
          </header>
          <BaseTabs
            v-if="showInstanceTabs && agentStatusScope === 'instance'"
            :tabs="instanceTabs"
            :model-value="selectedInstanceID"
            data-test="plugin-nodes-instance-tabs"
            @update:model-value="selectedInstanceID = $event"
          />
          <PluginAgentStatusTable
            :statuses="filteredAgentStatuses"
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
          class="plugin-workbench__panel"
          role="tabpanel"
          data-test="plugin-logs-panel"
        >
          <section class="plugin-ops-panel" data-test="plugin-instance-logs-panel">
            <header class="plugin-ops-panel__head">
              <div>
                <h2>{{ t('plugins.detail.logsPanelTitle') }}</h2>
                <p>{{ t('plugins.detail.logsPanelDesc') }}</p>
              </div>
            </header>
            <BaseTabs
              v-if="showInstanceTabs"
              :tabs="instanceTabs"
              :model-value="selectedInstanceID"
              data-test="plugin-logs-instance-tabs"
              @update:model-value="selectedInstanceID = $event"
            />
            <PluginLogViewer
              v-if="selectedInstance"
              :key="selectedInstance.id"
              :plugin-id="detail.plugin.plugin_id"
              :instance-id="selectedInstance.id"
              :agents="logViewerAgents"
            />
            <p v-else class="plugin-config-empty">{{ t('plugins.detail.logsNoInstance') }}</p>
          </section>

          <section class="plugin-ops-panel" data-test="plugin-audit-panel">
            <header class="plugin-ops-panel__head">
              <div>
                <h2>{{ t('plugins.detail.auditPanelTitle') }}</h2>
                <p>{{ t('plugins.detail.auditPanelDesc') }}</p>
              </div>
            </header>
            <PluginOperationTimeline :operations="operations" :agents="agents" />
          </section>
        </div>

        <div
          v-else-if="activeTab === 'maintenance'"
          id="tab-panel-maintenance"
          class="plugin-workbench__panel"
          role="tabpanel"
          data-test="plugin-maintenance-tab-panel"
        >
          <section class="plugin-ops-panel" data-test="plugin-maintenance-panel">
            <header class="plugin-ops-panel__head">
              <div>
                <h2>{{ t('plugins.detail.maintenanceTitle') }}</h2>
                <p>{{ t('plugins.detail.maintenanceDesc') }}</p>
              </div>
            </header>
            <div class="plugin-detail-actions">
              <BaseButton variant="secondary" size="sm" @click="exportSafeDiagnostics">{{ t('plugins.detail.exportDiagnostics') }}</BaseButton>
              <BaseButton
                v-if="admin"
                variant="secondary"
                size="sm"
                :loading="busy === 'rollback'"
                :disabled="!!busy || !detail.plugin.rollback_package_digest"
                @click="handleLifecycleAction('rollback')"
              >
                {{ t('plugins.common.rollback') }}
              </BaseButton>
            </div>

            <div
              v-if="admin && detail.plugin.rollback_package_digest"
              class="plugin-rollback-preview"
              data-test="plugin-rollback-permissions"
            >
              <strong>{{ t('plugins.detail.rollbackPermissionsTitle') }}</strong>
              <ul v-if="rollbackPermissionItems.length" class="plugin-rollback-preview__list">
                <li v-for="item in rollbackPermissionItems" :key="item.code">
                  <span>{{ item.label }}</span>
                  <code>{{ item.code }}</code>
                </li>
              </ul>
              <p v-else>{{ t('plugins.detail.rollbackNoPermissions') }}</p>
            </div>

            <div v-if="admin" class="plugin-danger-zone" data-test="plugin-danger-zone">
              <div class="plugin-danger-zone__copy">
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
        @confirm="confirmAction"
        @cancel="cancelConfirm"
      />
    </template>
  </div>
</template>

<style scoped>
.plugin-detail-page { max-width: var(--page-max-width); display: grid; gap: var(--space-4); margin: 0 auto; min-width: 0; }

.plugin-detail-page :deep(.page-header) {
  margin-bottom: 0;
}

.plugin-detail-icon {
  display: grid;
  place-items: center;
  width: 2.5rem;
  height: 2.5rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
  background: var(--gradient-accent-soft, var(--color-primary-50));
  color: var(--color-primary);
  font-size: 1.375rem;
}

.plugin-detail-icon--warning {
  background: var(--color-warning-50, var(--color-warning-subtle));
  color: var(--color-warning-text, var(--color-warning));
}

.plugin-detail-icon--success {
  background: var(--color-success-50, var(--color-success-subtle));
  color: var(--color-success-text, var(--color-success));
}

.plugin-detail-icon--info {
  background: color-mix(in srgb, var(--color-info, var(--color-primary)) 12%, transparent);
  color: var(--color-info, var(--color-primary));
}

.plugin-detail-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2-5);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.plugin-detail-summary > span:not(:last-of-type)::after {
  content: '·';
  margin-left: var(--space-2-5);
  color: var(--color-text-muted);
}

.plugin-detail-summary__version {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.plugin-upgrade-pill {
  display: inline-flex;
  align-items: center;
  padding: 0.125rem var(--space-2);
  border-radius: var(--radius-pill);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  text-decoration: none;
}

.plugin-upgrade-pill:hover {
  background: var(--color-primary-100);
}

.plugin-upgrade-pill:focus-visible,
.back-link:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus);
}

.plugin-lifecycle-controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.plugin-workbench {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.plugin-workbench__panel {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.plugin-scope-toggle {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 0.25rem;
  padding: 0.2rem;
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
}

.plugin-scope-toggle__btn {
  min-height: 1.9rem;
  padding: 0.25rem 0.7rem;
  border: none;
  border-radius: var(--radius-full);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
}

.plugin-scope-toggle__btn.is-active {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  box-shadow: var(--shadow-xs);
}

.plugin-scope-toggle__btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.plugin-detail-empty-actions {
  display: flex;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.back-link {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  transition: color var(--duration-fast) var(--ease-default);
}
.back-link:hover { color: var(--color-primary); }

.plugin-detail-actions { display: flex; flex-wrap: wrap; gap: var(--space-2); }

.plugin-rollback-preview {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.plugin-rollback-preview strong {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.plugin-rollback-preview p {
  margin: 0;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.plugin-rollback-preview__list {
  display: grid;
  gap: 0.4rem;
  margin: 0;
  padding: 0;
  list-style: none;
}

.plugin-rollback-preview__list li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.35rem 0.75rem;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.plugin-rollback-preview__list code {
  padding: 0.1rem 0.4rem;
  border-radius: var(--radius-sm);
  background: var(--color-bg-subtle);
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: 0.72rem;
}

.plugin-status-section {
  padding: var(--space-5);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
}

.plugin-danger-zone {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-danger-50);
}

.plugin-danger-zone__copy {
  display: grid;
  gap: 0.15rem;
  min-width: 0;
}

.plugin-danger-zone__copy strong {
  color: var(--color-danger-text, var(--color-danger));
  font-size: var(--text-sm);
}

.plugin-danger-zone__copy p {
  margin: 0;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.plugin-ops-panel {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  overflow: hidden;
  padding: var(--space-5);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
}
.plugin-ops-panel__head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}
.plugin-ops-panel__head h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
}
.plugin-ops-panel__head p {
  margin: 0.2rem 0 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
}
.plugin-config-empty { margin: 0; color: var(--color-text-muted); font-size: var(--text-xs); }

.plugin-task {
  display: grid;
  gap: var(--space-4);
  padding: var(--space-5);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
}
.plugin-task__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}
.plugin-task__purpose,
.plugin-task__hint { margin: 0; color: var(--color-text-secondary); font-size: var(--text-sm); line-height: 1.5; }
.plugin-task__status { margin: 0; flex-shrink: 0; }
.plugin-task__cta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-3);
}
.plugin-task__cta p {
  margin: 0;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}
.plugin-task__actions { display: flex; flex-wrap: wrap; gap: var(--space-2); }

.plugin-http-entries {
  display: grid;
  gap: 0.75rem;
  padding-top: 0.15rem;
}
.plugin-http-entries__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}
.plugin-http-entries__head h2 {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}
.plugin-http-entries__head p {
  margin: 0.2rem 0 0;
  color: var(--color-text-muted);
  font-size: 0.75rem;
  line-height: 1.45;
}
.plugin-http-entries__count {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  font-size: 0.75rem;
  line-height: 1.6;
}
.plugin-http-entries__list {
  display: grid;
  margin: 0;
  padding: 0;
  list-style: none;
  border-radius: var(--radius-lg);
  box-shadow: inset 0 0 0 1px var(--color-border-subtle);
  overflow: hidden;
}
.plugin-http-entry {
  display: flex;
  align-items: center;
  gap: 0.75rem 1rem;
  min-width: 0;
  padding: var(--space-3) var(--space-4);
}
.plugin-http-entry + .plugin-http-entry {
  border-top: 1px solid var(--color-border-subtle);
}
.plugin-http-entry__main {
  display: grid;
  gap: 0.4rem;
  min-width: 0;
  flex: 1 1 16rem;
}
.plugin-http-entry__url {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  overflow-wrap: anywhere;
  font-family: var(--font-mono);
  font-size: 0.875rem;
  font-weight: 650;
  color: var(--color-text-primary);
  text-decoration: none;
  line-height: 1.35;
}
.plugin-http-entry__url-icon {
  flex-shrink: 0;
  font-size: 0.85rem;
  color: var(--color-text-tertiary);
}
a.plugin-http-entry__url:hover,
a.plugin-http-entry__url:hover .plugin-http-entry__url-icon {
  color: var(--color-primary);
}
.plugin-http-entry__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem 0.5rem;
}
.plugin-http-entry__node {
  color: var(--color-text-tertiary);
  font-size: 0.75rem;
}
.plugin-http-entry__service-link {
  display: inline-flex;
  align-items: center;
  padding: 0.1rem 0.45rem;
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-family: var(--font-mono);
  font-size: 0.7rem;
  font-weight: var(--font-medium);
  text-decoration: none;
}
.plugin-http-entry__service-link:hover {
  background: var(--color-primary-100);
}
.plugin-http-entry__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
  margin-left: auto;
}
.plugin-http-entries__add {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.4rem;
  width: 100%;
  min-height: 2.5rem;
  padding: 0.55rem 1rem;
  border: 1px dashed var(--color-border-default);
  border-radius: var(--radius-lg);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: 0.8125rem;
  font-weight: 600;
  cursor: pointer;
}
.plugin-http-entries__add:hover:not(:disabled) {
  border-color: var(--color-primary);
  color: var(--color-primary);
  background: color-mix(in srgb, var(--color-primary-subtle) 55%, transparent);
}
.plugin-http-entries__add:disabled {
  opacity: 0.48;
  cursor: not-allowed;
}

.plugin-section { display: grid; gap: var(--space-4); }
.plugin-instances {
  padding: var(--space-5);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
}
.plugin-section h2 { margin: 0; font-size: var(--text-lg); }
.plugin-section-heading { display: flex; align-items: start; justify-content: space-between; gap: var(--space-4); }
.plugin-section-heading > div { display: grid; gap: var(--space-1); }
.plugin-section-heading p { margin: 0; color: var(--color-text-secondary); font-size: var(--text-sm); }
.instance-facts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-3-5, 0.875rem);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.instance-facts__chips {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}
.instance-facts__chip {
  display: inline-flex;
  align-items: center;
  padding: 0.18rem 0.6rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}
.instance-facts__chip--status {
  color: var(--color-text-primary);
}
.instance-facts__bindings {
  padding: 0.18rem 0.6rem;
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}
.plugin-face-list { display: grid; grid-template-columns: repeat(auto-fit, minmax(15rem, 1fr)); gap: var(--space-3); width: 100%; }
.plugin-face {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}
.plugin-face__heading { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--space-3); }
.plugin-face__heading > div { display: grid; gap: 0.15rem; min-width: 0; }
.plugin-face__heading strong { color: var(--color-text-primary); font-size: var(--text-sm); }
.plugin-face__heading small { color: var(--color-text-tertiary); font-family: var(--font-mono); font-size: var(--text-xs); }
.plugin-face p { margin: 0; color: var(--color-text-muted); font-size: var(--text-xs); line-height: 1.5; }
.instance-actions { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-left: auto; }

@media (max-width: 640px) {
  .plugin-workbench__tabs {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-1-5);
    overflow-x: visible;
    border-bottom: none;
  }
  .plugin-workbench__tabs :deep(.base-tabs__tab) {
    min-width: 0;
    padding: 0.5rem 0.55rem;
    border-radius: var(--radius-lg);
    background: var(--color-bg-surface);
    box-shadow: var(--shadow-xs);
    font-size: var(--text-xs);
    white-space: normal;
    line-height: 1.3;
  }
  .plugin-workbench__tabs :deep(.base-tabs__tab--active) {
    background: var(--color-primary-50);
    color: var(--color-primary);
  }
  .plugin-workbench__tabs :deep(.base-tabs__tab--active::after) {
    display: none;
  }
  .plugin-task__head,
  .plugin-task__cta { align-items: stretch; flex-direction: column; }
  .plugin-task__cta .btn { width: 100%; }
  .plugin-section-heading { align-items: stretch; flex-direction: column; }
  .plugin-section-heading .btn { width: 100%; }
  .instance-actions { margin-left: 0; }
  .plugin-ops-panel,
  .plugin-task,
  .plugin-instances,
  .plugin-status-section { padding: var(--space-4); }
  .plugin-lifecycle-controls { width: 100%; }
  .plugin-lifecycle-controls .btn { flex: 1 1 auto; }
  .plugin-detail-actions .btn { flex: 1 1 auto; }
  .plugin-http-entry { align-items: stretch; flex-direction: column; }
  .plugin-http-entry__main { flex: 0 0 auto; width: 100%; }
  .plugin-http-entry__actions { margin-left: 0; }
  .plugin-http-entry__actions .btn { flex: 1 1 auto; }
}
</style>
