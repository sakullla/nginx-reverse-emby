<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { fetchAgents, fetchHttpRulesPage, fetchPluginUIRoutes } from '../../api'
import { fetchResourceGroups } from '../../api/access'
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
import BaseBadge from '../../components/base/BaseBadge.vue'
import BaseButton from '../../components/base/BaseButton.vue'
import BaseTabs from '../../components/base/BaseTabs.vue'
import DeleteConfirmDialog from '../../components/DeleteConfirmDialog.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import PluginAgentStatusTable from '../../components/plugins/PluginAgentStatusTable.vue'
import PluginDeployModal from '../../components/plugins/PluginDeployModal.vue'
import PluginInstanceConfigModal from '../../components/plugins/PluginInstanceConfigModal.vue'
import PluginLogViewer from '../../components/plugins/PluginLogViewer.vue'
import PluginOperationTimeline from '../../components/operations/PluginOperationTimeline.vue'

const route = useRoute()
const router = useRouter()
const { actor, can, refreshActor } = useAccessControl()
const loading = ref(true)
const busy = ref('')
const error = ref('')
const detail = ref(null)
const operations = ref([])
const agents = ref([])
const uiRoutes = ref([])
const resourceGroups = ref([])
const httpRules = ref([])
const selectedInstanceID = ref('')
const selectedFaceID = ref('')
const retryingAgent = ref('')
const deployModalOpen = ref(false)
const configModalOpen = ref(false)
const deployIntent = ref('deploy')
const deployPublishedEntry = ref(null)

const admin = computed(() => can('*'))
const canWrite = computed(() => admin.value || can('resource.write'))
const selectedInstance = computed(() => detail.value?.instances.find((instance) => instance.id === selectedInstanceID.value) || null)
const selectedConfig = computed(() => selectedInstance.value?.pending_operation_id ? (selectedInstance.value.pending_config || {}) : (selectedInstance.value?.config || {}))
const selectedSecretFields = computed(() => selectedInstance.value?.pending_operation_id
  ? (selectedInstance.value.pending_secret_fields || [])
  : (selectedInstance.value?.secret_fields || []))
const source = computed(() => ({ kind: detail.value?.plugin.active_source_kind, risk_label: detail.value?.plugin.active_source_risk_label }))
const visibleResourceGroups = computed(() => visibleResourceGroupsForActor(resourceGroups.value, actor.value))
const sourceLabel = computed(() => source.value.kind === 'official' ? '官方来源' : '非官方来源')
const lifecycleLabel = computed(() => {
  const labels = { installed: '已安装', active: '生效中', degraded: '已降级', disabled: '已停用', upgrading: '升级中', applying: '应用中', rolling_back: '回滚中' }
  return labels[detail.value?.plugin?.current_lifecycle] || detail.value?.plugin?.current_lifecycle || '未知'
})
const deploymentStatusLabel = computed(() => (detail.value?.instances || []).length ? '已部署' : '尚未部署')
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
  label: face.face_id === 'local-management' ? '本地管理面' : face.face_id === 'agent-execution' ? 'Agent 执行面' : face.face_id
})))

const httpRuleOptions = computed(() => {
  const options = []
  const seen = new Set()
  for (const rule of httpRules.value) {
    const value = String(rule?.frontend_url || rule?.frontend || '').trim()
    if (!value || seen.has(value)) continue
    seen.add(value)
    options.push({ value, label: String(rule?.name || value) })
  }
  return options
})

const isDeclarativeUI = computed(() => !!detail.value?.package?.declarative_ui)
const uiDocument = computed(() => {
  const pkg = detail.value?.package
  if (!pkg) return null
  if (pkg.declarative_ui) return bindHttpRuleOptions(enrichDeclarativeUIDocument(pkg.declarative_ui, pkg.config_schema))
  const components = bindHttpRuleOptions({ components: schemaToUIComponents(pkg.config_schema) }).components
  return {
    schema_version: 1,
    title: '',
    components,
    actions: [{ type: 'submit', id: 'save', label: busy.value === 'configure' ? '保存中…' : '保存配置' }]
  }
})
const deploymentDocument = computed(() => ({
  ...(uiDocument.value || {}),
  title: uiDocument.value?.title || '插件配置',
  actions: [{ type: 'submit', id: 'deploy', label: busy.value === 'deploy' ? '部署中…' : '部署' }]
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
const rollbackPermissionCopy = computed(() => rollbackPermissions.value.length
  ? `回滚包将请求这些宿主能力：${rollbackPermissions.value.join('、')}。`
  : '回滚包不请求宿主能力。')
const pluginName = computed(() => detail.value?.package?.manifest?.name || detail.value?.plugin?.plugin_id || '')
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
const taskStateLabel = computed(() => ({
  upgrading: '正在升级',
  undeployed: '还没部署',
  unpublished: '还没发布域名',
  'published-unavailable': '已发布但还不能访问',
  available: '已可用',
  deployed: '已部署'
}[taskState.value] || ''))
const manageHref = computed(() => {
  const pluginID = String(detail.value?.plugin?.plugin_id || '').trim()
  const routeID = String(detail.value?.package?.manifest?.ui_route_id || '').trim()
  const route = (uiRoutes.value || []).find((item) => {
    const id = String(item?.id || '').trim()
    return id && ((pluginID && id === pluginID) || (routeID && id === routeID))
  })
  return String(route?.href || '').trim()
})
const pluginPurpose = computed(() => {
  const description = String(detail.value?.package?.manifest?.description || '').trim()
  if (description) return description
  return hasHTTPBackend.value
    ? '把插件部署到所选节点，再填写一条入口域名即可发布。'
    : '把插件部署到所选节点后即可在这些节点上使用。'
})
const taskHint = computed(() => {
  switch (taskState.value) {
    case 'upgrading':
      return '新版本正在应用到节点。完成前请等待，不要重复提交升级。'
    case 'undeployed':
      return ownsSingletonControlPlaneSurface.value
        ? '安装后控制面会自动启用管理面，请打开管理页。'
        : '下一步：选择节点开始部署。'
    case 'unpublished':
      return '还差发布：填写一条入口域名。'
    case 'published-unavailable':
      return '入口已发布，但现在还不能访问。请在下方查看节点执行状态并重试。'
    case 'deployed':
      return ''
    default:
      return ''
  }
})
const primaryTaskLabel = computed(() => (taskState.value === 'unpublished' ? '发布到域名' : '开始部署'))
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
      return { title: '确认停用插件', message: '停用后该插件将停止处理流量，依赖其防护的流量可能中断；可随时重新启用。', confirmText: '确认停用' }
    case 'rollback':
      return { title: '确认回滚插件', message: `回滚将把插件恢复到上一版本。${rollbackPermissionCopy.value}请确认这是你要恢复的权限边界。`, confirmText: '确认回滚' }
    case 'delete-instance':
      return { title: '确认删除部署实例', message: '该实例会从所有目标 Agent 下线，配置、插件密钥及其发布的入口规则将一并清理。', confirmText: '确认删除实例' }
    case 'delete-entry':
      return { title: '确认删除入口', message: '删除后该域名将不再指向此插件，已发布的访问会立即失效。插件实例仍保留，需要时可以再发布。', confirmText: '确认删除入口' }
    case 'uninstall-agent':
      return { title: '确认卸载节点执行面', message: '将从此节点移除该插件的 Agent 执行面。插件实例和本地管理面会保留，不会卸载整个插件。', confirmText: '确认卸载执行面' }
    case 'uninstall':
      return {
        title: '确认卸载插件',
        message: uninstallNeedsDisable.value
          ? '插件还在运行。确认后会先停用，再卸载并移除配置。此操作不可撤销。'
          : hasPendingOperation.value
            ? '这个插件还有未完成的操作。确认后会继续卸载；若仍被占用，等当前操作结束后再试。'
            : '卸载将移除插件及其配置，此操作不可撤销。',
        confirmText: uninstallNeedsDisable.value ? '停用并卸载' : '确认卸载'
      }
    default:
      return { title: '确认卸载插件', message: '卸载将移除插件及其配置，此操作不可撤销。', confirmText: '确认卸载' }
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
})

function bindHttpRuleOptions(document) {
  if (!document || typeof document !== 'object') return document
  const options = httpRuleOptions.value
  const walk = (components) => (Array.isArray(components) ? components : []).map((component) => {
    if (!component || typeof component !== 'object') return component
    const next = { ...component }
    if (Array.isArray(component.children)) next.children = walk(component.children)
    if (component.options_source === 'http_rule') {
      next.options = options
      if (!options.length) next.description = '当前没有可见的 HTTP 规则'
    }
    return next
  })
  if (Array.isArray(document)) return walk(document)
  return { ...document, components: walk(document.components) }
}

async function refreshHttpRules() {
  if (typeof fetchHttpRulesPage !== 'function') {
    httpRules.value = []
    return
  }
  try {
    const page = await fetchHttpRulesPage({ page: 1, page_size: 200 })
    httpRules.value = Array.isArray(page?.items) ? page.items : []
  } catch {
    httpRules.value = []
  }
}

async function loadPluginUIRoutes() {
  if (typeof fetchPluginUIRoutes !== 'function') return []
  try {
    const routes = await fetchPluginUIRoutes()
    return Array.isArray(routes) ? routes : []
  } catch {
    return []
  }
}

async function load({ background = false } = {}) {
  if (refreshInFlight) return
  refreshInFlight = true
  if (!background) {
    loading.value = true
    error.value = ''
  }
  try {
    if (!actor.value) await refreshActor()
    const pluginID = String(route.params.id || '')
    const [nextDetail, nextOperations, nextAgents, nextGroups, nextRoutes] = await Promise.all([
      fetchPluginDetail(pluginID),
      fetchPluginOperations(pluginID),
      fetchAgents(),
      fetchResourceGroups().catch(() => []),
      loadPluginUIRoutes()
    ])
    await refreshHttpRules()
    const visibleDetail = filterPluginDetailForActor(nextDetail, actor.value)
    if (!visibleDetail) throw new Error('当前身份无权查看此插件')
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
  } catch (cause) {
    error.value = humanLoadError(cause, '读取插件详情失败')
    if (detail.value) messageStore.error(error.value)
  } finally {
    refreshInFlight = false
    if (!background) loading.value = false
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
  await refreshHttpRules()
}

async function openConfigModal() {
  configModalOpen.value = true
  await refreshHttpRules()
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

function publishedEntryHref(entry) {
  const url = String(entry?.frontend_url || '').trim()
  return /^https?:\/\//i.test(url) ? url : ''
}

function agentLabel(agentID) {
  const id = String(agentID || '').trim()
  const agent = agents.value.find((item) => String(item?.id || '') === id)
  const name = String(agent?.name || '').trim()
  return name || id
}

function instanceTargetLabels(instance) {
  if (usesCanonicalLocalTarget.value) return canonicalLocalTargetID.value ? `本地（${canonicalLocalTargetID.value}）` : '本地'
  const ids = instanceTargetIDs(instance)
  if (!ids.length) return '—'
  return ids.map((id) => agentLabel(id)).join('、')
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

const LOCAL_MANAGEMENT_STATE_LABELS = {
  active: '管理面就绪',
  applying: '配置生效中',
  degraded: '管理面降级',
  disabled: '已停用',
  failed: '执行失败',
  crashed: '执行崩溃',
  pending: '等待生效',
  undeployed: '尚未部署'
}

function localManagementState(instance) {
  const state = String(instance?.current_state || '').trim().toLowerCase()
  return state || 'undeployed'
}

function localManagementStateLabel(instance) {
  const state = localManagementState(instance)
  return LOCAL_MANAGEMENT_STATE_LABELS[state] || state
}

function taskStateTone(state) {
  if (state === 'available' || state === 'deployed') return 'success'
  if (state === 'upgrading' || state === 'unpublished' || state === 'undeployed') return 'warning'
  if (state === 'published-unavailable') return 'danger'
  return 'neutral'
}

function agentExecutionTargetLabels(instance) {
  if (!instance) return '尚未部署'
  const labels = instanceTargetLabels(instance)
  return labels === '—' ? '尚未选择 Agent' : labels
}

const lifecycleSuccess = {
  enable: '插件已启用',
  disable: '插件已停用',
  rollback: '插件已回滚'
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
    messageStore.success(lifecycleSuccess[action] || '插件操作已完成')
  } catch (cause) {
    messageStore.error(humanPluginError(cause, `插件 ${action} 失败`))
  } finally {
    busy.value = ''
  }
}

function handleLifecycleAction(action) {
  if (!admin.value || busy.value) return
  if (action === 'enable') {
    lifecycle('enable')
    return
  }
  confirmDialog.value = { visible: true, loading: false, action }
}

function cancelConfirm() {
  confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
}

function humanPluginError(cause, fallback) {
  const raw = sanitizePluginText(cause?.message || fallback || '').trim()
  if (/control-plane application already has an instance/i.test(raw)) {
    return '这个控制面应用已经有一个实例，请编辑现有实例。'
  }
  if (/already pending|plugin state conflict/i.test(raw)) {
    return '这个插件还有未完成的操作，所以这次没有提交。等当前停用/升级结束后再试。'
  }
  if (/must be disabled and drained|runtime_not_drained/i.test(raw)) {
    return '请先停用插件，等节点完成停用后再卸载。'
  }
  if (/still used by .* bound rule/i.test(raw)) {
    return '还有 HTTP 规则绑定这个实例。先改入口或删掉绑定规则，再删除实例。'
  }
  return raw || fallback || '操作失败'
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
      messageStore.success('插件已卸载')
      await router.push('/plugins')
    } else if (action === 'delete-instance') {
      await deletePluginInstance(detail.value.plugin.plugin_id, selectedInstance.value.id)
      confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
      await load()
      messageStore.success('插件实例已删除')
    } else if (action === 'delete-entry') {
      const entry = confirmDialog.value.entry
      const ruleID = Number(entry?.rule_id)
      const agentID = String(entry?.agent_id || '').trim()
      if (!Number.isInteger(ruleID) || ruleID <= 0 || !agentID) throw new Error('入口规则无效')
      await unpublishPlugin(detail.value.plugin.plugin_id, { rule_id: ruleID, targets: [agentID] })
      confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
      configModalOpen.value = false
      await load()
      messageStore.success('入口已删除')
    } else if (action === 'uninstall-agent') {
      await uninstallAgentExecutionFace(confirmDialog.value.entry)
      confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
      await load()
      messageStore.success('已从此节点卸载执行面')
    } else {
      await lifecycle(action)
      confirmDialog.value = { visible: false, loading: false, action: '', entry: null }
    }
  } catch (cause) {
    const fallback = action === 'delete-instance'
      ? '删除插件实例失败'
      : action === 'delete-entry'
        ? '删除入口失败'
        : action === 'uninstall-agent'
          ? '卸载节点执行面失败'
          : action === 'uninstall' ? '卸载插件失败' : `插件 ${action} 失败`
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
    return '暂时连不上服务，请稍后重试。'
  }
  return raw || fallback || '读取失败'
}

function startUninstallAgentExecution(status) {
  if (!admin.value || busy.value || !status) return
  confirmDialog.value = { visible: true, loading: false, action: 'uninstall-agent', entry: status }
}

async function uninstallAgentExecutionFace(status) {
  const agentID = String(status?.agent_id || '').trim()
  const instanceID = String(status?.instance_id || '').trim()
  const instance = (detail.value?.instances || []).find((item) => item.id === instanceID) || selectedInstance.value
  if (!instance?.id || !agentID) throw new Error('Agent 执行面目标无效')
  const remaining = [...new Set((instance.targets || [])
    .map((id) => String(id || '').trim())
    .filter((id) => id && id !== agentID))]
  await configurePlugin(detail.value.plugin.plugin_id, {
    instance_id: instance.id,
    resource_group_id: instance.resource_group_id,
    targets: remaining,
    policy_chains: instance.policy_chains || [],
    bindings: instance.bindings || [],
    config: stripReadOnlyConfigValues(detail.value?.package?.config_schema, instance.config || {})
  })
}

async function retryAgent(status) {
  if (!admin.value || retryingAgent.value) return
  retryingAgent.value = status.agent_id
  try {
    const revision = Math.max(Number(status.desired_revision) || 0, Number(status.target_revision) || 0)
    if (!revision) throw new Error('Agent revision 无效')
    await retryRevision({ agent_id: status.agent_id, desired_revision: revision, agents: [] }, { agent_id: status.agent_id, desired_revision: revision })
    await load()
    messageStore.success('已提交重试')
  } catch (cause) {
    messageStore.error(sanitizePluginText(cause?.message || '重试 Agent revision 失败'))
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
      label="正在读取插件详情…"
    />

    <ErrorState
      v-else-if="error && !detail"
      title="读取失败"
      :message="error"
      @retry="load()"
    >
      <template #action>
        <div class="plugin-detail-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="load()">重试</BaseButton>
          <RouterLink class="btn btn--secondary btn--sm" to="/plugins">返回已安装插件</RouterLink>
        </div>
      </template>
    </ErrorState>

    <template v-else-if="detail">
      <header class="page-header">
        <div class="page-header__left">
          <RouterLink to="/plugins" class="back-link">← 已安装插件</RouterLink>
          <h1 class="page-title">{{ detail.package.manifest?.name || detail.plugin.plugin_id }}</h1>
          <p class="page-subtitle">{{ sourceLabel }} · {{ lifecycleLabel }} · {{ deploymentStatusLabel }}</p>
        </div>
        <div v-if="admin" class="page-header__right plugin-lifecycle-controls" data-test="plugin-lifecycle-controls">
          <BaseButton
            variant="secondary"
            size="sm"
            data-test="plugin-lifecycle-enable"
            :disabled="!!busy"
            @click="handleLifecycleAction('enable')"
          >
            启用
          </BaseButton>
          <BaseButton
            variant="secondary"
            size="sm"
            data-test="plugin-lifecycle-disable"
            :disabled="!!busy"
            @click="handleLifecycleAction('disable')"
          >
            停用
          </BaseButton>
        </div>
      </header>

      <section v-if="hasPendingOperation" class="plugin-ops-panel" data-test="plugin-pending-progress" aria-label="进行中的操作">
        <header class="plugin-ops-panel__head">
          <div><h2>操作进度</h2><p>有操作尚未结束，节点执行结果会自动刷新。</p></div>
          <button class="btn btn-secondary" type="button" @click="load({ background: true })">刷新状态</button>
        </header>
        <PluginOperationTimeline :operations="operations" />
      </section>

      <section class="plugin-task" data-test="plugin-task-center" aria-label="插件任务">
        <div class="plugin-task__head">
          <p class="plugin-task__purpose">{{ pluginPurpose }}</p>
          <p class="plugin-task__status" data-test="plugin-task-status">
            <BaseBadge :tone="taskStateTone(taskState)" dot>{{ taskStateLabel }}</BaseBadge>
          </p>
        </div>
        <p v-if="taskHint" class="plugin-task__hint">{{ taskHint }}</p>
        <p v-if="!admin && showPrimaryTask" class="plugin-task__hint">
          当前身份可以看懂下一步，但不能提交部署或发布。
        </p>

        <div v-if="manageHref" class="plugin-task__cta" data-test="plugin-manage-open">
          <a class="btn btn-primary" data-test="plugin-open-manage" :href="manageHref">打开管理页</a>
          <p>在当前窗口打开此插件的站内管理页。</p>
        </div>

        <div v-if="publishedEntries.length" class="plugin-http-entries" data-test="plugin-published-entries">
          <header class="plugin-http-entries__head">
            <div>
              <h2>HTTP 入口</h2>
              <p>已发布的访问域名。点域名可直接打开，状态一眼可扫。</p>
            </div>
            <span class="plugin-http-entries__count">{{ publishedEntries.length }} 条</span>
          </header>
          <ul class="plugin-http-entries__list">
            <li
              v-for="entry in publishedEntries"
              :key="`${entry.agent_id}:${entry.rule_id}`"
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
                >{{ sanitizePluginText(entry.frontend_url) }}</a>
                <strong v-else class="plugin-http-entry__url">{{ sanitizePluginText(entry.frontend_url) }}</strong>
                <div class="plugin-http-entry__meta">
                  <BaseBadge :tone="entry.enabled ? 'success' : 'neutral'" size="sm" dot>
                    {{ entry.enabled ? '已启用' : '未启用' }}
                  </BaseBadge>
                  <BaseBadge :tone="entry.accessible ? 'success' : 'warning'" size="sm" dot>
                    {{ entry.accessible ? '可访问' : '还不能访问' }}
                  </BaseBadge>
                  <span class="plugin-http-entry__node">节点 {{ agentLabel(entry.agent_id) }}</span>
                </div>
              </div>
              <div class="plugin-http-entry__actions">
                <button
                  v-if="admin"
                  class="btn btn-secondary btn-sm"
                  type="button"
                  :disabled="!!busy"
                  @click="startEditEntry(entry)"
                >
                  修改入口
                </button>
                <button
                  v-if="admin"
                  class="btn btn--danger-soft btn--sm"
                  type="button"
                  data-test="plugin-delete-entry"
                  :disabled="!!busy"
                  @click="startDeleteEntry(entry)"
                >
                  删除入口
                </button>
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
            再发布一条域名
          </button>
        </div>

        <div v-if="showPrimaryTask || showUninstallOnTask" class="plugin-task__actions">
          <button
            v-if="showPrimaryTask"
            class="btn btn-primary"
            type="button"
            data-test="plugin-task-primary"
            :disabled="!!busy || !admin"
            @click="startPrimaryTask"
          >
            {{ primaryTaskLabel }}
          </button>
          <button
            v-if="showUninstallOnTask"
            class="btn btn--danger-soft"
            type="button"
            data-test="plugin-task-uninstall"
            :disabled="!!busy"
            @click="handleLifecycleAction('uninstall')"
          >
            卸载
          </button>
        </div>
      </section>

      <section class="plugin-section plugin-instances" data-test="plugin-instances">
        <div class="plugin-section-heading">
          <div>
            <h2>实例</h2>
            <p v-if="showInstanceTabs">查看实例状态；部署与配置编辑在弹窗中完成。</p>
            <p v-else-if="selectedInstance">{{ instanceTabLabel(selectedInstance) }}</p>
            <p v-else>尚未部署实例。</p>
          </div>
          <button v-if="admin && canCreateInstance" class="btn btn-secondary" type="button" :disabled="!!busy" @click="openDeployModal('deploy')">
            部署
          </button>
          <button
            v-if="admin && canDeployExecutionFace"
            class="btn btn-secondary"
            type="button"
            data-test="plugin-deploy-execution-face"
            :disabled="!!busy || !!selectedInstance?.pending_operation_id"
            :title="selectedInstance?.pending_operation_id ? '当前节点变更仍在应用，请等待完成后再修改目标。' : ''"
            @click="openDeployModal('deploy')"
          >
            {{ selectedInstance?.pending_operation_id ? '节点变更应用中…' : '部署到节点' }}
          </button>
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
        <div v-if="hasDeclaredFaceProjection" class="plugin-face-list" aria-label="插件运行面">
          <section
            v-if="hasLocalManagementFace && selectedFaceID === 'local-management'"
            class="plugin-face"
            data-test="plugin-face-local-management"
          >
            <div class="plugin-face__heading">
              <div>
                <strong>本地管理面</strong>
                <small v-if="faceHostScope('local-management')">{{ faceHostScope('local-management') }}</small>
              </div>
              <BaseBadge :tone="faceStateTone(localManagementState(selectedInstance))" size="sm" dot>
                {{ localManagementStateLabel(selectedInstance) }}
              </BaseBadge>
            </div>
            <p>目标固定为 {{ canonicalLocalTargetID || '本地' }}；配置与管理状态只归属当前控制面。</p>
          </section>
          <section
            v-if="hasAgentExecutionFace && selectedFaceID === 'agent-execution'"
            class="plugin-face"
            data-test="plugin-face-agent-execution"
          >
            <div class="plugin-face__heading">
              <div>
                <strong>Agent 执行面</strong>
                <small v-if="faceHostScope('agent-execution')">{{ faceHostScope('agent-execution') }}</small>
              </div>
              <BaseBadge tone="neutral" size="sm">{{ instanceTargetIDs(selectedInstance).length }} 个目标</BaseBadge>
            </div>
            <p>Agent：{{ agentExecutionTargetLabels(selectedInstance) }}。同步、离线与执行错误在此运行面单独展示。</p>
          </section>
        </div>
        <div v-if="selectedInstance" class="instance-facts">
          <span>配置版本 {{ selectedInstance.config_version }}</span>
          <template v-if="!hasDeclaredFaceProjection">
            <span>目标 {{ instanceTargetLabels(selectedInstance) }}</span>
            <span>状态 {{ localManagementStateLabel(selectedInstance) }}</span>
          </template>
          <div v-if="canWrite" class="instance-actions">
            <button v-if="!formEmpty" class="btn btn--secondary btn--sm" type="button" @click="openConfigModal">编辑配置</button>
            <button class="btn btn--danger-soft btn--sm" type="button" data-test="plugin-delete-instance" :disabled="!!busy" @click="confirmDialog = { visible: true, loading: false, action: 'delete-instance', entry: null }">删除实例</button>
          </div>
        </div>
        <p v-else class="plugin-config-empty">尚未部署。</p>
        <p v-if="selectedInstance && !canWrite" class="plugin-config-empty">当前身份只有只读权限。</p>
      </section>

      <section v-if="showAgentExecutionStatus" class="plugin-section plugin-status-section" data-test="plugin-agent-status-panel" aria-label="Agent 执行面状态">
        <header class="plugin-ops-panel__head">
          <div>
            <h2>Agent 执行面状态、预算与故障</h2>
            <p>generation、同步、离线与执行故障只归属 Agent 执行面；失败时可重试。</p>
          </div>
        </header>
        <PluginAgentStatusTable :statuses="detail.agent_statuses" :agents="agents" :actionable="admin" :busy-agent="retryingAgent" @retry="retryAgent" @uninstall="startUninstallAgentExecution" />
      </section>

      <details class="plugin-ops" data-test="plugin-more">
        <summary>
          <span class="plugin-ops__summary-copy">
            <span>更多</span>
            <small>日志、审计、诊断与危险操作</small>
          </span>
        </summary>
        <div class="plugin-ops__stack">
          <section class="plugin-ops-panel" data-test="plugin-maintenance-panel">
            <header class="plugin-ops-panel__head">
              <div>
                <h2>维护与危险操作</h2>
                <p>导出脱敏诊断、回滚到上一版本，或在危险操作区卸载插件。还在运行的插件卸载时会先停用。</p>
              </div>
            </header>
            <div class="plugin-detail-actions">
              <button class="btn btn--secondary" type="button" @click="exportSafeDiagnostics">导出脱敏诊断</button>
              <button v-if="admin" class="btn btn--secondary" type="button" :disabled="!!busy || !detail.plugin.rollback_package_digest" @click="handleLifecycleAction('rollback')">回滚</button>
            </div>
            <div v-if="admin" class="plugin-danger-zone" data-test="plugin-danger-zone">
              <div class="plugin-danger-zone__copy">
                <strong>卸载插件</strong>
                <p>卸载将移除插件及其配置，此操作不可撤销。</p>
              </div>
              <button
                class="btn btn--danger"
                type="button"
                data-test="plugin-uninstall"
                :disabled="!!busy"
                :title="uninstallNeedsDisable ? '将先停用再卸载' : (hasPendingOperation ? '有未完成操作时仍可尝试卸载' : '卸载插件')"
                @click="handleLifecycleAction('uninstall')"
              >卸载</button>
            </div>
          </section>

          <section v-if="selectedInstance" class="plugin-ops-panel">
            <header class="plugin-ops-panel__head">
              <div>
                <h2>实例 / Agent 运行日志</h2>
                <p>最近 5 条宿主持久化日志，按时间从新到旧。</p>
              </div>
            </header>
            <PluginLogViewer :key="selectedInstance.id" :plugin-id="detail.plugin.plugin_id" :instance-id="selectedInstance.id" :agents="logViewerAgents" />
          </section>

          <section v-if="!hasPendingOperation" class="plugin-ops-panel">
            <header class="plugin-ops-panel__head">
              <div>
                <h2>生命周期操作与审计</h2>
                <p>最近 5 条操作记录，失败项会保留脱敏后的原因。</p>
              </div>
            </header>
            <PluginOperationTimeline :operations="operations" />
          </section>
        </div>
      </details>

      <PluginDeployModal
        v-model="deployModalOpen"
        :plugin-id="detail.plugin.plugin_id"
        :instances="detail.instances"
        :instance="deployModalInstance"
        :published-entry="deployPublishedEntry"
        :intent="deployIntent"
        :can-submit="admin"
        :agents="agents"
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
.plugin-detail-page { max-width: var(--page-max-width); display: grid; gap: var(--space-6); margin: 0 auto; }

.page-header__left {
  flex: 1 1 auto;
  min-width: 0;
}

.plugin-lifecycle-controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

@media (max-width: 390px) {
  .page-header__left { flex: none; }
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
  text-decoration: none;
}
.back-link:hover { color: var(--color-primary); }

.plugin-detail-actions { display: flex; flex-wrap: wrap; gap: var(--space-2); }

.plugin-status-section {
  padding: var(--space-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-2xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
}

.plugin-danger-zone {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  border: 1px solid color-mix(in srgb, var(--color-danger) 28%, var(--color-border-subtle));
  border-radius: var(--radius-lg);
  background: color-mix(in srgb, var(--color-danger-50, var(--color-danger)) 45%, var(--color-bg-surface));
}

.plugin-danger-zone__copy {
  display: grid;
  gap: 0.15rem;
  min-width: 0;
}

.plugin-danger-zone__copy strong {
  color: var(--color-danger);
  font-size: var(--text-sm);
}

.plugin-danger-zone__copy p {
  margin: 0;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.plugin-ops {
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-2xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  overflow: hidden;
}
.plugin-ops > summary {
  list-style: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: 0.9rem 1.05rem;
  cursor: pointer;
  color: var(--color-text-primary);
  font-size: 0.9375rem;
  font-weight: 700;
}
.plugin-ops__summary-copy {
  display: grid;
  gap: 0.15rem;
  min-width: 0;
}
.plugin-ops__summary-copy small {
  color: var(--color-text-muted);
  font-size: 0.75rem;
  font-weight: 500;
}
.plugin-ops > summary::-webkit-details-marker { display: none; }
.plugin-ops > summary::after {
  content: '';
  width: 0.45rem;
  height: 0.45rem;
  border-right: 2px solid var(--color-text-tertiary);
  border-bottom: 2px solid var(--color-text-tertiary);
  transform: rotate(45deg);
  transition: transform 160ms var(--ease-default, cubic-bezier(0.4, 0, 0.2, 1));
}
.plugin-ops[open] > summary {
  border-bottom: 1px solid var(--color-border-subtle);
}
.plugin-ops[open] > summary::after {
  transform: rotate(225deg);
}
.plugin-ops__stack {
  display: grid;
  gap: var(--space-4);
  padding: 1rem 1.05rem 1.15rem;
}
.plugin-ops-panel {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
  overflow: hidden;
  padding: 0.95rem 1rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
  background: color-mix(in srgb, var(--color-bg-canvas) 55%, var(--color-bg-surface));
}
.plugin-ops-panel__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}
.plugin-ops-panel__head h2 {
  margin: 0;
  font-size: 0.9375rem;
  letter-spacing: -0.01em;
}
.plugin-ops-panel__head p {
  margin: 0.2rem 0 0;
  color: var(--color-text-muted);
  font-size: 0.75rem;
  line-height: 1.45;
}
.plugin-config-empty { margin: 0; color: var(--color-text-muted); font-size: var(--text-xs); }

.plugin-task {
  display: grid;
  gap: var(--space-4);
  padding: var(--space-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-2xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
}
.plugin-task__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}
.plugin-task__purpose,
.plugin-task__hint { margin: 0; color: var(--color-text-muted); font-size: var(--text-sm); line-height: 1.5; }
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
  font-size: 0.8125rem;
  font-weight: 700;
  letter-spacing: 0.02em;
  color: var(--color-text-secondary);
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
  gap: 0.5rem;
  margin: 0;
  padding: 0;
  list-style: none;
}
.plugin-http-entry {
  display: flex;
  align-items: center;
  gap: 0.75rem 1rem;
  min-width: 0;
  padding: 0.85rem 1rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
  background: color-mix(in srgb, var(--color-bg-canvas) 72%, var(--color-bg-surface));
}
.plugin-http-entry__main {
  display: grid;
  gap: 0.4rem;
  min-width: 0;
  flex: 1 1 16rem;
}
.plugin-http-entry__url {
  min-width: 0;
  overflow-wrap: anywhere;
  font-family: var(--font-mono);
  font-size: 0.875rem;
  font-weight: 650;
  color: var(--color-text-primary);
  text-decoration: none;
  line-height: 1.35;
}
a.plugin-http-entry__url:hover {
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
  border: 1px dashed color-mix(in srgb, var(--color-border-default) 80%, var(--color-primary) 20%);
  border-radius: var(--radius-xl);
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

.plugin-section { display: grid; gap: var(--space-4); padding-top: var(--space-5); border-top: 1px solid var(--color-border-subtle); }
.plugin-instances {
  padding: var(--space-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-2xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
}
.plugin-section h2 { margin: 0; font-size: var(--text-lg); }
.plugin-section-heading { display: flex; align-items: start; justify-content: space-between; gap: var(--space-4); }
.plugin-section-heading > div { display: grid; gap: var(--space-1); }
.plugin-section-heading p { margin: 0; color: var(--color-text-muted); font-size: var(--text-sm); }
.instance-facts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); color: var(--color-text-muted); font-size: var(--text-sm); }
.instance-actions__danger { color: var(--color-danger); }
.plugin-face-list { display: grid; grid-template-columns: repeat(auto-fit, minmax(15rem, 1fr)); gap: var(--space-3); width: 100%; }
.plugin-face {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
}
.plugin-face__heading { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--space-3); }
.plugin-face__heading > div { display: grid; gap: 0.15rem; min-width: 0; }
.plugin-face__heading strong { color: var(--color-text-primary); font-size: var(--text-sm); }
.plugin-face__heading small { color: var(--color-text-tertiary); font-family: var(--font-mono); font-size: var(--text-xs); }
.plugin-face p { margin: 0; color: var(--color-text-muted); font-size: var(--text-xs); line-height: 1.5; }
.instance-actions { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-left: auto; }

@media (max-width: 640px) {
  .plugin-task__head,
  .plugin-task__cta { align-items: stretch; flex-direction: column; }
  .plugin-task__cta .btn { width: 100%; }
  .plugin-section-heading { align-items: stretch; flex-direction: column; }
  .plugin-section-heading .btn { width: 100%; }
  .instance-actions { margin-left: 0; }
  .plugin-ops > summary,
  .plugin-ops__stack { padding-left: 0.85rem; padding-right: 0.85rem; }
  .plugin-ops-panel { padding: 0.8rem 0.85rem; }
  .plugin-detail-actions .btn { flex: 1 1 auto; }
  .plugin-http-entry { align-items: stretch; flex-direction: column; }
  .plugin-http-entry__actions { margin-left: 0; }
  .plugin-http-entry__actions .btn { width: 100%; }
}
</style>
