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
import { describePluginPermission } from '../../utils/pluginPermissions'
import PluginPublishedEntry from '../../components/plugins/PluginPublishedEntry.vue'
import PluginPermissionList from '../../components/plugins/PluginPermissionList.vue'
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
import { executionState, executionTone, uniqueAgentStatuses } from '../../components/plugins/pluginAgentStatus'
import PluginAgentStatusTable from '../../components/plugins/PluginAgentStatusTable.vue'
import PluginDeployModal from '../../components/plugins/PluginDeployModal.vue'
import PluginInstanceConfigModal from '../../components/plugins/PluginInstanceConfigModal.vue'
import PluginLogViewer from '../../components/plugins/PluginLogViewer.vue'
import PluginOperationTimeline from '../../components/operations/PluginOperationTimeline.vue'

const WORKBENCH_TAB_IDS = ['overview', 'nodes', 'logs', 'audit', 'maintenance']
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

function formatVersionTag(version) {
  const text = String(version || '').trim()
  if (!text) return ''
  return /^v/i.test(text) ? text : `v${text}`
}

const abnormalAgentCount = computed(() => uniqueAgentStatuses(detail.value?.agent_statuses).filter(status => {
  const agent = agentsById.value.get(String(status.agent_id || '').trim())
  return executionTone(executionState(status, agent)) === 'danger'
}).length)

const pendingOperations = computed(() => operations.value.filter(operation =>
  IN_PROGRESS_OPERATION_STATUSES.has(String(operation?.status || '').trim().toLowerCase())
))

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
    dataTest: 'plugin-tab-logs'
  })
  tabs.push({
    id: 'audit',
    label: t('plugins.detail.tabs.audit'),
    badge: !hasPendingOperation.value && pendingOperations.value.length ? pendingOperations.value.length : undefined,
    badgeTone: 'warning',
    dataTest: 'plugin-tab-audit'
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
  servicesCache = { kind: null, at: 0, request: null }
  selectedInstanceID.value = ''
  selectedFaceID.value = ''
  agentStatusScope.value = 'instance'
  activeTab.value = normalizeWorkbenchTab(route.query?.tab)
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
      const options = await fetchVisibleServices({ kind })
      if (disposed || servicesCache.request !== request) return
      services.value = options
      servicesCache = { kind, at: Date.now(), request: null }
    } catch {
      if (disposed || servicesCache.request !== request) return
      services.value = []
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
      fetchPluginOperations(pluginID),
      fetchResourceGroups().catch(() => []),
      loadPluginUIRoutes()
    ])
    if (stale()) return false
    // Node names and states only for the nodes this plugin mentions (one
    // /agents/options?ids= request), never the full node list.
    const [nextAgents] = await Promise.all([
      loadReferencedAgents(nextDetail, nextOperations),
      refreshServices(nextDetail?.package)
    ])
    if (stale()) return false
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
    return true
  } catch (cause) {
    if (stale()) return false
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

const logViewerAgents = computed(() => instanceTargetIDs(selectedInstance.value)
  .map((id) => {
    const key = String(id || '').trim()
    if (!key) return null
    const match = agentsById.value.get(key)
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
  if (!confirmDialog.value.visible || confirmDialog.value.loading || busy.value) return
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
          <RouterLink
            to="/plugins"
            class="back-link"
            :aria-label="t('plugins.detail.backToListBtn')"
            :title="t('plugins.detail.backToListBtn')"
          >
            <span class="i-ph-arrow-left" aria-hidden="true"></span>
          </RouterLink>
        </template>
        <template #meta>
          <div class="plugin-detail-summary">
            <span :data-tone="lifecycleTone">{{ lifecycleLabel }}</span>
            <span v-if="pluginVersion">{{ pluginVersion }}</span>
            <span :class="{ 'is-unofficial': source.kind !== 'official' }">{{ sourceLabel }}</span>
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
            <BaseButton
              variant="ghost"
              class="plugin-detail-refresh"
              data-test="plugin-detail-refresh"
              :title="t('plugins.common.refresh')"
              :aria-label="t('plugins.common.refresh')"
              :loading="manualRefreshing"
              :disabled="manualRefreshing || !!busy"
              @click="handleManualRefresh"
            >
              <span v-if="!manualRefreshing" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
            </BaseButton>
            <template v-if="admin && !hasPendingOperation">
              <BaseButton
                v-if="!isAlreadyEnabled"
                variant="secondary"
                data-test="plugin-lifecycle-enable"
                :loading="busy === 'enable'"
                :disabled="Boolean(busy)"
                :title="t('plugins.detail.enableTitle')"
                @click="handleLifecycleAction('enable')"
              >
                {{ t('plugins.common.enable') }}
              </BaseButton>
              <BaseButton
                v-if="!isAlreadyDisabled && (isAlreadyEnabled || desiredLifecycle === 'enabled')"
                variant="secondary"
                data-test="plugin-lifecycle-disable"
                :loading="busy === 'disable'"
                :disabled="Boolean(busy)"
                :title="t('plugins.detail.disableTitle')"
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
        <div class="plugin-section-heading">
          <h2>{{ t('plugins.detail.pendingProgressTitle') }}</h2>
          <span class="plugin-task__hint" role="status">{{ t('plugins.detail.pendingProgressDesc') }}</span>
        </div>
        <PluginOperationTimeline v-if="pendingOperations.length" compact :operations="pendingOperations" :agents="agents" />
      </section>

      <div class="plugin-workbench">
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
          class="plugin-workbench__panel"
          role="tabpanel"
          data-test="plugin-overview-panel"
        >
          <section class="plugin-task" data-test="plugin-task-center" :aria-label="t('plugins.detail.taskAria')">
            <div class="plugin-task__head">
              <div class="plugin-task__body">
                <h2 data-test="plugin-task-status" :data-tone="taskStateTone(taskState)">{{ taskStateLabel }}</h2>
                <p v-if="pluginPurpose" class="plugin-task__purpose">{{ pluginPurpose }}</p>
                <p v-if="taskHint" class="plugin-task__hint">{{ taskHint }}</p>
                <p v-if="!admin && showPrimaryTask" class="plugin-task__hint">{{ t('plugins.detail.readonlyNextHint') }}</p>
              </div>
              <div v-if="manageHref || showPrimaryTask" class="plugin-task__actions">
                <div v-if="manageHref" data-test="plugin-manage-open">
                  <a
                    class="btn"
                    :class="showPrimaryTask ? 'btn--secondary' : 'btn--primary'"
                    data-test="plugin-open-manage"
                    :href="manageHref"
                  >{{ t('plugins.common.openManagePage') }}</a>
                </div>
                <BaseButton
                  v-if="showPrimaryTask"
                  variant="primary"
                  data-test="plugin-task-primary"
                  :disabled="!!busy || !admin || hasPendingOperation"
                  @click="startPrimaryTask"
                >
                  {{ primaryTaskLabel }}
                </BaseButton>
              </div>
            </div>

            <div v-if="publishedEntries.length" class="plugin-http-entries" data-test="plugin-published-entries">
              <header class="plugin-section-heading">
                <h2>{{ t('plugins.detail.httpEntriesTitle') }}</h2>
                <BaseButton
                  v-if="admin && hasHTTPBackend"
                  variant="secondary"
                  size="sm"
                  data-test="plugin-publish-entry"
                  :disabled="!!busy"
                  @click="startExtraDomain"
                >
                  <span class="i-ph-plus" aria-hidden="true"></span>
                  {{ t('plugins.detail.addEntry') }}
                </BaseButton>
              </header>
              <ul class="plugin-http-entries__list">
                <PluginPublishedEntry
                  v-for="entry in publishedEntries"
                  :key="publishedEntryKey(entry)"
                  :entry="entry"
                  :agent="agentLabel(entry.agent_id)"
                  :service-id="publishedEntryServiceID(entry)"
                  :editable="admin"
                  :busy="!!busy"
                  @edit="startEditEntry"
                  @remove="startDeleteEntry"
                />
              </ul>
            </div>
          </section>

          <section v-if="hasInstances || hasLocalManagementFace" class="plugin-section plugin-instances" data-test="plugin-instances">
            <div v-if="hasInstances" class="plugin-section-heading">
              <h2>
                {{ t('plugins.detail.instancesTitle') }}
                <span v-if="!showInstanceTabs && selectedInstance">{{ instanceTabLabel(selectedInstance) }}</span>
              </h2>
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
              <div class="instance-facts__details">
                <span v-if="selectedInstance.config_version != null">{{ t('plugins.detail.configVersionLabel', { version: selectedInstance.config_version }) }}</span>
                <template v-if="!hasDeclaredFaceProjection">
                  <span>{{ t('plugins.detail.targetLabel', { targets: instanceTargetLabels(selectedInstance) }) }}</span>
                  <span>{{ t('plugins.detail.statusLabel', { status: localManagementStateLabel(selectedInstance) }) }}</span>
                </template>
                <span v-if="selectedInstance.bindings?.length" class="instance-facts__bindings" data-test="plugin-instance-bindings-count">
                  {{ t('plugins.detail.boundServicesLabel', { count: selectedInstance.bindings.length }) }}
                </span>
              </div>
              <div v-if="canWrite" class="instance-actions">
                <BaseButton v-if="!formEmpty" variant="secondary" size="sm" @click="openConfigModal">{{ t('plugins.detail.editConfig') }}</BaseButton>
                <BaseButton
                  variant="ghost"
                  size="sm"
                  class="plugin-delete-instance"
                  :aria-label="t('plugins.detail.deleteInstance')"
                  :title="t('plugins.detail.deleteInstance')"
                  data-test="plugin-delete-instance"
                  :disabled="!!busy"
                  @click="confirmDialog = { visible: true, loading: false, action: 'delete-instance', entry: selectedInstance }"
                >
                  <span class="i-ph-trash" aria-hidden="true"></span>
                </BaseButton>
              </div>
            </div>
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
          :aria-label="t('plugins.detail.tabs.logs')"
          class="plugin-workbench__panel"
          role="tabpanel"
          data-test="plugin-logs-panel"
        >
          <section class="plugin-ops-panel" data-test="plugin-instance-logs-panel">
            <h2>{{ t('plugins.detail.logsPanelTitle') }}</h2>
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
        </div>

        <section
          v-else-if="activeTab === 'audit'"
          id="tab-panel-audit"
          class="plugin-ops-panel"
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
          <section class="plugin-ops-panel" data-test="plugin-maintenance-panel">
            <div class="plugin-section-heading">
              <h2>{{ t('plugins.detail.maintenanceTitle') }}</h2>
              <BaseButton variant="secondary" size="sm" @click="exportSafeDiagnostics">{{ t('plugins.detail.exportDiagnostics') }}</BaseButton>
            </div>
            <div v-if="admin" class="plugin-rollback">
              <div>
                <strong>{{ t('plugins.common.rollback') }}</strong>
                <p v-if="!detail.plugin.rollback_package_digest">{{ t('plugins.detail.noRollback') }}</p>
                <details v-else class="plugin-rollback-preview" data-test="plugin-rollback-permissions">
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
.plugin-detail-page,
.plugin-workbench,
.plugin-workbench__panel {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
}

.plugin-detail-page {
  width: 100%;
  max-width: min(1120px, var(--page-max-width));
  margin: 0 auto;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
  container: plugin-page / inline-size;
}

.plugin-detail-header { margin-bottom: 0; }

.back-link {
  display: inline-grid;
  place-items: center;
  flex: none;
  width: 1.75rem;
  height: 2.5rem;
  color: var(--color-text-secondary);
  font-size: 1.125rem;
  text-decoration: none;
}

.back-link:hover { color: var(--color-primary); }
.plugin-detail-empty-actions,
.plugin-detail-summary,
.plugin-lifecycle-controls,
.plugin-task__actions,
.instance-actions,
.plugin-scope-toggle {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.plugin-detail-summary {
  gap: var(--space-1) var(--space-3);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.plugin-detail-summary a { color: var(--color-primary); font-weight: var(--font-medium); text-decoration: none; }
.plugin-detail-summary a:hover { text-decoration: underline; text-underline-offset: 3px; }
.plugin-detail-summary [data-tone="success"] { color: var(--color-success); }
.plugin-detail-summary .is-unofficial,
.plugin-detail-summary [data-tone="warning"] { color: var(--color-warning); }
.plugin-detail-summary [data-tone="danger"], .plugin-task h2[data-tone="danger"] { color: var(--color-danger); }
.plugin-detail-refresh, .plugin-delete-instance { font-size: 1.125rem; padding-inline: var(--space-2); min-width: var(--control-height-md); }
.plugin-delete-instance { color: var(--color-text-secondary); }
.plugin-delete-instance:hover { color: var(--color-danger); }

.plugin-workbench {
  container: plugin-content / inline-size;
}

.plugin-workbench__panel,
.plugin-ops-panel,
.plugin-status-section {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  box-shadow: none;
  min-width: 0;
  padding: clamp(1rem, 2cqi, 1.5rem);
}

.plugin-workbench__panel > .plugin-ops-panel { padding: 0; border: 0; box-shadow: none; border-radius: 0; }
.plugin-workbench__panel { gap: var(--space-5); }
.plugin-ops-panel,
.plugin-section {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: var(--space-4);
  min-width: 0;
}

.plugin-detail-page h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  line-height: 1.45;
}

.plugin-section-heading h2 span {
  margin-inline-start: var(--space-2);
  font-size: var(--text-sm);
  font-weight: var(--font-normal);
  color: var(--color-text-secondary);
}

.plugin-section-heading,
.plugin-task__head,
.plugin-ops-panel__head,
.plugin-face__heading,
.instance-facts,
.plugin-rollback,
.plugin-danger-zone {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  min-width: 0;
}

.plugin-task__body { display: grid; gap: var(--space-1-5); flex: 1 1 17rem; }
.plugin-task__head h2 { font-size: var(--text-lg); }
.plugin-task__actions { flex: 0 1 auto; }
.plugin-task__hint,
.plugin-task p,
.plugin-face p,
.plugin-danger-zone p,
.plugin-rollback p,
.plugin-config-empty {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.plugin-http-entries { margin-top: var(--space-5); }
.plugin-http-entries__list { padding: 0; margin: 0; list-style: none; }
.plugin-instances, .plugin-rollback, .plugin-danger-zone {
  border-top: 1px solid var(--color-border-subtle);
  padding-top: var(--space-4);
}

.plugin-face { display: grid; gap: var(--space-2); }
.plugin-face small { color: var(--color-text-secondary); margin-inline-start: var(--space-2); font-size: var(--text-xs); }
.instance-facts__details {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5) var(--space-4);
  color: var(--color-text-secondary);
  line-height: 1.6;
}
.instance-actions { margin-inline-start: auto; }
.plugin-scope-toggle { gap: var(--space-1); }
.plugin-scope-toggle__btn {
  font: inherit;
  color: var(--color-text-secondary);
  background: transparent;
  border: 0;
  min-height: 2.25rem;
  padding-inline: var(--space-3);
  border-radius: var(--radius-control);
  cursor: pointer;
}
.plugin-scope-toggle__btn:hover { background: var(--color-bg-hover); }
.plugin-scope-toggle__btn.is-active { background: var(--color-primary-50); color: var(--color-primary); font-weight: var(--font-medium); }

.plugin-rollback > div, .plugin-danger-zone__copy {
  display: grid;
  min-width: 0;
  gap: var(--space-1-5);
  flex: 1 1 14rem;
}

.plugin-rollback .btn, .plugin-danger-zone .btn { min-width: 5rem; }
.plugin-rollback-preview { max-width: 38rem; }
.plugin-rollback-preview summary { cursor: pointer; color: var(--color-text-secondary); line-height: 1.7; }
.plugin-rollback-preview summary:hover { color: var(--color-primary); }
.plugin-rollback-preview[open] summary { margin-bottom: var(--space-3); }

@container plugin-page (max-width: 640px) {
  .plugin-lifecycle-controls { gap: var(--space-1); }
  .plugin-lifecycle-controls .btn { padding-inline: var(--space-2-5); }
  .plugin-workbench__tabs :deep(.base-tabs__tab) { padding-inline: var(--space-2); }
  .plugin-workbench__tabs :deep(.base-tabs__badge) { padding-inline: var(--space-1); }
  .plugin-task__actions { flex-basis: 100%; }
  .plugin-task__actions > * { flex: 1; }
  .plugin-task__actions a { width: 100%; }
}

@container plugin-page (max-width: 380px) {
  .plugin-workbench__tabs :deep(.base-tabs__tab) { padding-inline: var(--space-1-5); }
  .plugin-workbench__tabs:lang(en) :deep(.base-tabs__tab) { font-size: 0.8125rem; }
  .plugin-scope-toggle__btn { padding-inline: var(--space-2); }
}
</style>
