<script setup>
import { computed, onBeforeUnmount, reactive, ref, useId, watch } from 'vue'
import * as hostApi from '../../api'
import { configurePlugin, enablePlugin, publishPlugin, waitForPluginOperation } from '../../api/plugins'
import { sanitizePluginText, stripReadOnlyConfigValues } from '../../api/pluginSecurity'
import { pickDefaultResourceGroupID, resourceGroupDisplayName } from '../../context/useAccessControl'
import { useDirtySnapshot, useUnsavedGuard } from '../../composables/useUnsavedGuard'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import BaseSelect from '../base/BaseSelect.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import FieldError from '../base/FieldError.vue'
import PluginDeclarativeUI from './PluginDeclarativeUI.vue'
import { getAgentStatus, getAgentStatusLabel } from '../../utils/agentHelpers'
import { buildFrontendURL, parseFrontendURL } from '../../utils/frontendURL'
import { messageStore } from '../../stores/messages'

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  pluginId: { type: String, required: true },
  instances: { type: Array, default: () => [] },
  agents: { type: Array, default: () => [] },
  resourceGroups: { type: Array, default: () => [] },
  configSchema: { type: Object, default: null },
  document: { type: Object, required: true },
  formEmpty: { type: Boolean, default: false },
  desiredLifecycle: { type: String, default: '' },
  currentLifecycle: { type: String, default: '' },
  declaresHTTPBackend: { type: Boolean, required: false },
  packageDetail: { type: Object, default: null },
  faces: { type: Array, default: () => [] },
  initialFace: { type: String, default: '' },
  targetEligibility: { type: Object, default: null },
  instance: { type: Object, default: null },
  publishedEntry: { type: Object, default: null },
  intent: { type: String, default: '' },
  canSubmit: { type: Boolean, default: true },
  httpRules: { type: Array, default: null }
})
const emit = defineEmits(['update:modelValue', 'deployed'])

const busy = ref(false)
const httpRulesLoading = ref(false)
const loadedHttpRules = ref([])
const agentQuery = ref('')
const agentStatusFilter = ref('')
const activeFace = ref('')
const deployment = reactive({ resourceGroupID: '', targets: [], host: '', https: true })
const hostTouched = ref(false)
const targetsTouched = ref(false)
const submitAttempted = ref(false)
const submitError = ref('')
const declarativeDirty = ref(false)
const declarativeWrapRef = ref(null)
const resourceGroupSelectId = `deployment-resource-group-${useId()}`
const hostInputId = `deployment-host-${useId()}`
const hostErrorId = `deployment-host-error-${useId()}`
const agentStatusOptions = [
  { value: '', label: '全部' },
  { value: 'online', label: '在线' },
  { value: 'offline', label: '离线' },
  { value: 'failed', label: '失败' }
]
const resourceGroupOptions = computed(() => {
  if (!props.resourceGroups.length) {
    return [{ value: '', label: '暂无可见资源组', disabled: true }]
  }
  return props.resourceGroups.map((group) => ({
    value: group.id,
    label: resourceGroupDisplayName(group)
  }))
})

const hasHTTPBackend = computed(() => {
  if (props.declaresHTTPBackend === true) return true
  if (props.declaresHTTPBackend === false) return false
  return packageDeclaresHTTPBackend(props.packageDetail)
})
const usesCanonicalLocalTarget = computed(() => props.targetEligibility?.agent_targets_allowed === false)
const canonicalLocalTargetID = computed(() => String(props.targetEligibility?.canonical_local_target_id || '').trim())
const hasLocalManagementFace = computed(() => props.faces.some((face) => face?.face_id === 'local-management'))
const hasAgentExecutionFace = computed(() => props.faces.some((face) => face?.face_id === 'agent-execution'))
const dualFaceRuntime = computed(() => hasLocalManagementFace.value && hasAgentExecutionFace.value)
const showingAgentExecutionFace = computed(() => !dualFaceRuntime.value || activeFace.value === 'agent-execution')
const deploymentTargetLegend = computed(() => {
  if (usesCanonicalLocalTarget.value) return '本地管理面'
  if (dualFaceRuntime.value) return 'Agent 执行面目标'
  return '部署节点'
})
const localTargetAuthorityBlocker = computed(() => usesCanonicalLocalTarget.value && !canonicalLocalTargetID.value
  ? '本地管理面部署目标不可用，请刷新详情后重试。'
  : '')
const publishedRuleID = computed(() => {
  const ruleID = Number(props.publishedEntry?.rule_id)
  return Number.isInteger(ruleID) && ruleID > 0 ? ruleID : 0
})
const mode = computed(() => {
  if (props.intent === 'deploy' || props.intent === 'publish' || props.intent === 'update') return props.intent
  if (publishedRuleID.value) return 'update'
  if (props.instance?.id && hasHTTPBackend.value) return 'publish'
  return 'deploy'
})
const sortedAgents = computed(() => {
  const installedTargets = new Set()
  // Publishing an additional domain must stay within the nodes that already
  // host this instance.  The publish API can create another entry for those
  // nodes, but it must not make an uninstalled node look eligible.
  if (mode.value === 'publish') {
    for (const target of props.instance?.targets || []) {
      const id = String(target || '').trim()
      if (id) installedTargets.add(id)
    }
    for (const binding of props.instance?.bindings || []) {
      const id = String(binding?.target_agent_id || '').trim()
      if (id) installedTargets.add(id)
    }
    const publishedAgentID = String(props.publishedEntry?.agent_id || '').trim()
    if (publishedAgentID) installedTargets.add(publishedAgentID)
  }
  return props.agents
    .filter((agent) => !dualFaceRuntime.value || String(agent?.id || '') !== canonicalLocalTargetID.value)
    .filter((agent) => mode.value !== 'publish' || installedTargets.has(String(agent?.id || '').trim()))
    .sort((left, right) => String(left.name || left.id).localeCompare(String(right.name || right.id)))
})
const visibleAgents = computed(() => {
  const query = agentQuery.value.trim().toLowerCase()
  return sortedAgents.value.filter((agent) => {
    if (agentStatusFilter.value && getAgentStatus(agent) !== agentStatusFilter.value) return false
    if (!query) return true
    return String(agent.name || '').toLowerCase().includes(query) || String(agent.id || '').toLowerCase().includes(query)
  })
})
const singleAgent = computed(() => hasHTTPBackend.value)
const selectedTargets = computed(() => {
  if (usesCanonicalLocalTarget.value) return canonicalLocalTargetID.value ? [canonicalLocalTargetID.value] : []
  if (dualFaceRuntime.value && !showingAgentExecutionFace.value) return []
  if (lockedScope.value) {
    const pinned = String((mode.value === 'update' ? props.publishedEntry?.agent_id : '') || props.instance?.targets?.[0] || '').trim()
    return pinned ? [pinned] : []
  }
  const ids = [...new Set((deployment.targets || []).map((id) => String(id || '').trim()).filter(Boolean))]
  return singleAgent.value ? ids.slice(0, 1) : ids
})
const selectedTargetID = computed({
  get() {
    return selectedTargets.value[0] || ''
  },
  set(id) {
    const next = String(id || '').trim()
    deployment.targets = next ? [next] : []
  }
})
const selectedAgent = computed(() => sortedAgents.value.find((agent) => agent.id === selectedTargets.value[0]) || null)
const allVisibleSelected = computed(() => (
  visibleAgents.value.length > 0 && visibleAgents.value.every((agent) => selectedTargets.value.includes(agent.id))
))
const submitLabel = computed(() => {
  if (busy.value) return hasHTTPBackend.value ? '发布中…' : '部署中…'
  if (dualFaceRuntime.value) return showingAgentExecutionFace.value ? '部署 Agent 执行面' : '部署本地管理面'
  return hasHTTPBackend.value ? '发布到域名' : '部署'
})
const modalTitle = computed(() => {
  if (mode.value === 'update') return '修改入口域名'
  if (mode.value === 'publish') return '发布到域名'
  return dualFaceRuntime.value ? '部署插件运行面' : (hasHTTPBackend.value ? '部署并发布' : '部署插件实例')
})
const modalSubtitle = computed(() => {
  if (mode.value === 'update') return '更新已发布入口的地址或是否 HTTPS，不会新建入口。'
  if (mode.value === 'publish') return '填写一条入口地址，把已部署的插件发布到所选节点。'
  if (usesCanonicalLocalTarget.value) return '选择资源组并填写配置；部署目标固定为本地管理面。'
  if (dualFaceRuntime.value) return showingAgentExecutionFace.value
    ? '本地管理面保持不变；为 Agent 执行面选择节点。'
    : '先部署本地管理面；Agent 执行面可稍后单独部署。'
  if (hasHTTPBackend.value) return '选择一个节点并填写入口地址，一次完成部署和发布。'
  return '选择资源组和节点，把插件部署到当前身份可见的范围。'
})
const showConfig = computed(() => mode.value === 'deploy' && !props.formEmpty)
const lockedScope = computed(() => mode.value === 'update')
const needsHttpRuleOptions = computed(() => documentNeedsHttpRuleOptions(props.document))
const visibleHttpRuleOptions = computed(() => httpRuleSelectOptions(
  Array.isArray(props.httpRules) ? props.httpRules : loadedHttpRules.value
))
const persistentBlocker = computed(() => {
  if (!props.resourceGroups.length) return '当前身份没有可见的资源组，无法部署。'
  if (localTargetAuthorityBlocker.value) return localTargetAuthorityBlocker.value
  if (showingAgentExecutionFace.value && !usesCanonicalLocalTarget.value && !sortedAgents.value.length) return '当前没有可选择的节点。'
  if (needsHttpRuleOptions.value && !httpRulesLoading.value && !visibleHttpRuleOptions.value.length) {
    return '当前身份没有可见的 HTTP 规则，无法绑定规则。'
  }
  return ''
})
const submitBlocker = computed(() => {
  if (persistentBlocker.value) return persistentBlocker.value
  if (showingAgentExecutionFace.value && !selectedTargets.value.length) return singleAgent.value ? '请选择一个节点。' : '请选择至少一个节点。'
  if (hasHTTPBackend.value && !buildFrontendURL(deployment.host, deployment.https)) return '请填写一条入口地址。'
  return ''
})
const submitDisabled = computed(() => busy.value || httpRulesLoading.value || !!submitBlocker.value || !props.canSubmit)
const disabledReason = computed(() => {
  if (busy.value) return ''
  if (!props.canSubmit) return '当前身份只能查看下一步，不能提交。'
  if (httpRulesLoading.value) return '正在加载可见 HTTP 规则…'
  return submitBlocker.value
})
const resourceGroupError = computed(() => {
  if (!props.resourceGroups.length) return '当前身份没有可见的资源组，无法部署。'
  if (submitAttempted.value && !props.resourceGroups.some((group) => group.id === String(deployment.resourceGroupID || '').trim())) {
    return '请选择一个可见的资源组。'
  }
  return ''
})
const targetsError = computed(() => {
  if (localTargetAuthorityBlocker.value) return localTargetAuthorityBlocker.value
  if (!showingAgentExecutionFace.value || usesCanonicalLocalTarget.value) return ''
  if (!sortedAgents.value.length) return '当前没有可选择的节点。'
  if ((targetsTouched.value || submitAttempted.value) && !selectedTargets.value.length) {
    return singleAgent.value ? '请选择一个节点。' : '请选择至少一个节点。'
  }
  return ''
})
const hostError = computed(() => {
  if (!hasHTTPBackend.value) return ''
  if ((hostTouched.value || submitAttempted.value) && !buildFrontendURL(deployment.host, deployment.https)) {
    return '请填写一条有效的入口地址。'
  }
  return ''
})
const submitDocument = computed(() => bindHttpRuleOptions({
  ...(props.document || {}),
  title: props.document?.title || '插件配置',
  actions: [{ type: 'submit', id: 'deploy', label: submitLabel.value }]
}, visibleHttpRuleOptions.value))

const { isDirty: formDirty, markClean } = useDirtySnapshot(() => ({
  resourceGroupID: deployment.resourceGroupID,
  targets: [...(deployment.targets || [])].map((id) => String(id || '').trim()).filter(Boolean).sort(),
  host: deployment.host,
  https: deployment.https,
  activeFace: activeFace.value
}))
const isDirty = computed(() => formDirty.value || declarativeDirty.value)
const {
  confirmOpen,
  confirmTitle,
  confirmMessage,
  confirmText,
  cancelText,
  requestLeave,
  confirmLeave,
  cancelLeave,
  guardBeforeClose,
  reset: resetUnsavedGuard
} = useUnsavedGuard({ isDirty })

let declarativeObserver = null
function stopDeclarativeObserver() {
  if (declarativeObserver) {
    declarativeObserver.disconnect()
    declarativeObserver = null
  }
}
function startDeclarativeObserver(el) {
  stopDeclarativeObserver()
  if (!el || typeof MutationObserver === 'undefined') return
  declarativeObserver = new MutationObserver((records) => {
    if (!props.modelValue) return
    const changed = records.some((record) => record.oldValue !== record.target?.getAttribute?.('data-value'))
    if (changed) declarativeDirty.value = true
  })
  declarativeObserver.observe(el, {
    subtree: true,
    attributes: true,
    attributeOldValue: true,
    attributeFilter: ['data-value']
  })
}

watch(declarativeWrapRef, (el) => {
  if (el) startDeclarativeObserver(el)
  else stopDeclarativeObserver()
})
onBeforeUnmount(stopDeclarativeObserver)

watch(() => props.modelValue, (open) => {
  if (!open) {
    resetUnsavedGuard()
    return
  }
  resetForm()
  void loadVisibleHttpRules()
})

watch(() => deployment.host, (value) => {
  if (/^https:\/\//i.test(value)) deployment.https = true
  else if (/^http:\/\//i.test(value)) deployment.https = false
  if (submitError.value) submitError.value = ''
})

watch(() => [deployment.resourceGroupID, deployment.targets, activeFace.value], () => {
  if (submitError.value) submitError.value = ''
}, { deep: true })

function walkUIComponents(components, visit) {
  for (const component of components || []) {
    if (!component || typeof component !== 'object' || Array.isArray(component)) continue
    visit(component)
    if (Array.isArray(component.children)) walkUIComponents(component.children, visit)
  }
}

function documentNeedsHttpRuleOptions(document) {
  let needed = false
  walkUIComponents(document?.components, (component) => {
    if (component.options_source === 'http_rule') needed = true
  })
  return needed
}

function bindHttpRuleOptions(document, options) {
  const next = JSON.parse(JSON.stringify(document || {}))
  walkUIComponents(next.components, (component) => {
    if (component.options_source !== 'http_rule') return
    component.type = 'select'
    component.options = options
  })
  return next
}

function httpRuleOptionValue(rule) {
  if (rule.value != null) return String(rule.value).trim()
  const frontend = String(rule.frontend_url || '').trim()
  if (frontend && frontend.length <= 128) return frontend
  const id = String(rule.id ?? '').trim()
  const agentID = String(rule.agent_id || rule.agentId || '').trim()
  const compact = agentID && id ? `${agentID}:${id}` : id
  return compact.length <= 128 ? compact : ''
}

function httpRuleOptionLabel(rule, value) {
  if (rule.label != null && String(rule.label).trim()) return String(rule.label).trim()
  const named = String(rule.name || '').trim()
  if (named) return named
  const tag = Array.isArray(rule.tags) ? String(rule.tags[0] || '').trim() : ''
  if (tag) return tag
  const frontend = String(rule.frontend_url || '').trim()
  if (frontend) {
    try { return new URL(frontend).host || frontend } catch { return frontend.replace(/^https?:\/\//i, '') }
  }
  const agentName = String(rule.agent_name || rule.agentName || '').trim()
  if (agentName) return `${agentName} · ${value}`
  return value
}

function httpRuleSelectOptions(rules) {
  const seen = new Set()
  const options = []
  for (const rule of Array.isArray(rules) ? rules : []) {
    if (!rule || typeof rule !== 'object') continue
    const value = httpRuleOptionValue(rule)
    if (!value || seen.has(value)) continue
    seen.add(value)
    options.push({ value, label: httpRuleOptionLabel(rule, value) })
  }
  return options
}

function hostApiFn(name) {
  try {
    const fn = hostApi[name]
    return typeof fn === 'function' ? fn : null
  } catch {
    return null
  }
}

async function fetchVisibleHttpRules(agentIds) {
  const fetchPage = hostApiFn('fetchHttpRulesPage')
  if (fetchPage) {
    const collected = []
    let page = 1
    const pageSize = 100
    while (page <= 5) {
      const result = await fetchPage({ agentFilter: '__all__', page, pageSize })
      const items = Array.isArray(result?.items) ? result.items : (Array.isArray(result) ? result : [])
      collected.push(...items)
      const total = Number(result?.total)
      if (!Number.isFinite(total) || collected.length >= total || items.length < pageSize) break
      page += 1
    }
    return collected
  }
  const fetchGrouped = hostApiFn('fetchAllAgentsRules')
  if (fetchGrouped && agentIds.length) {
    const groups = await fetchGrouped(agentIds)
    return (Array.isArray(groups) ? groups : []).flatMap((group) => {
      const agentID = group?.agentId || group?.agent_id || ''
      return (Array.isArray(group?.rules) ? group.rules : []).map((rule) => ({
        ...rule,
        agent_id: rule?.agent_id || agentID
      }))
    })
  }
  return []
}

async function loadVisibleHttpRules() {
  loadedHttpRules.value = []
  if (!documentNeedsHttpRuleOptions(props.document) || Array.isArray(props.httpRules)) return
  httpRulesLoading.value = true
  try {
    loadedHttpRules.value = await fetchVisibleHttpRules(sortedAgents.value.map((agent) => agent.id))
  } catch {
    loadedHttpRules.value = []
  } finally {
    httpRulesLoading.value = false
  }
}

function packageDeclaresHTTPBackend(pkg) {
  if (!pkg || typeof pkg !== 'object') return false
  const manifest = pkg.manifest && typeof pkg.manifest === 'object' ? pkg.manifest : pkg
  const providers = manifest.http_backend_providers || pkg.http_backend_providers
  if (!Array.isArray(providers) || !providers.length) return false
  const extensions = manifest.extension_points || pkg.extension_points
  if (!Array.isArray(extensions) || !extensions.length) return true
  return extensions.includes('http.backend-provider')
}

function resetForm() {
  agentQuery.value = ''
  agentStatusFilter.value = ''
  activeFace.value = dualFaceRuntime.value
    ? (hasHTTPBackend.value || props.initialFace === 'agent-execution' ? 'agent-execution' : 'local-management')
    : (hasAgentExecutionFace.value ? 'agent-execution' : 'local-management')
  const instance = props.instance
  const pending = Boolean(String(instance?.pending_operation_id || '').trim())
  const published = mode.value === 'update' ? parseFrontendURL(props.publishedEntry?.frontend_url) : { href: '', host: '', https: true }
  const preferredGroup = String((pending ? instance?.pending_resource_group_id : '') || instance?.resource_group_id || '').trim()
  deployment.resourceGroupID = props.resourceGroups.some((group) => group.id === preferredGroup)
    ? preferredGroup
    : pickDefaultResourceGroupID(props.resourceGroups)
  const pinned = String(props.publishedEntry?.agent_id || '').trim()
  if (usesCanonicalLocalTarget.value) {
    deployment.targets = canonicalLocalTargetID.value ? [canonicalLocalTargetID.value] : []
  } else if (mode.value === 'update' && sortedAgents.value.some((agent) => agent.id === pinned)) {
    deployment.targets = [pinned]
  } else if (instance) {
    const localID = canonicalLocalTargetID.value
    const targets = pending && Array.isArray(instance.pending_targets) ? instance.pending_targets : instance.targets
    deployment.targets = [...new Set((targets || [])
      .map((id) => String(id || '').trim())
      .filter((id) => id && id !== localID))]
  } else if (sortedAgents.value.length === 1) {
    deployment.targets = [sortedAgents.value[0].id]
  } else {
    deployment.targets = []
  }
  deployment.host = published.href || published.host || ''
  deployment.https = published.host ? published.https : true
  hostTouched.value = false
  targetsTouched.value = false
  submitAttempted.value = false
  submitError.value = ''
  declarativeDirty.value = false
  resetUnsavedGuard()
  markClean()
}

function markDeclarativeDirty(event) {
  if (!event) {
    declarativeDirty.value = true
    return
  }
  if (event.type === 'click') {
    const button = event.target?.closest?.('button')
    if (
      !button
      || button.closest('.declarative-actions')
      || button.closest('.base-select')
      || button.classList.contains('base-select__trigger')
      || button.classList.contains('declarative-section__toggle')
    ) {
      return
    }
  }
  declarativeDirty.value = true
  if (submitError.value) submitError.value = ''
}

async function requestCancel() {
  if (busy.value) return
  const allowed = await requestLeave()
  if (allowed) emit('update:modelValue', false)
}

function handleFooterSubmit() {
  if (submitDisabled.value) return
  submitAttempted.value = true
  submitError.value = ''
  if (!showConfig.value) {
    void deploy({ config: props.instance?.config || {}, secret_replacements: {} })
    return
  }
  const hiddenSubmit = declarativeWrapRef.value?.querySelector?.('.declarative-actions .btn--primary')
  if (hiddenSubmit) {
    hiddenSubmit.click()
    return
  }
  void deploy({ config: props.instance?.config || {}, secret_replacements: {} })
}

function defaultInstanceID() {
  const normalized = String(props.pluginId || 'plugin').toLowerCase().replace(/[^a-z0-9._:/-]+/g, '-').replace(/^[^a-z0-9]+/, '') || 'plugin'
  const used = new Set(props.instances.map((instance) => instance.id))
  const first = `${normalized}-default`.slice(0, 128)
  if (!used.has(first)) return first
  for (let index = 2; index < 10000; index += 1) {
    const suffix = `-${index}`
    const candidate = `${normalized.slice(0, 128 - suffix.length)}${suffix}`
    if (!used.has(candidate)) return candidate
  }
  return first
}

function resolveInstanceID() {
  const existing = String(props.instance?.id || '').trim()
  if (mode.value !== 'deploy') return existing
  return existing || defaultInstanceID()
}

function resolveConfig(payload) {
  if (payload?.config) return stripReadOnlyConfigValues(props.configSchema, payload.config)
  if (props.instance?.config) return stripReadOnlyConfigValues(props.configSchema, props.instance.config)
  return mode.value === 'deploy' ? {} : undefined
}

function toggleVisibleAgents() {
  if (!props.canSubmit || usesCanonicalLocalTarget.value || lockedScope.value || busy.value || singleAgent.value) return
  targetsTouched.value = true
  const ids = visibleAgents.value.map((agent) => agent.id)
  if (allVisibleSelected.value) {
    deployment.targets = deployment.targets.filter((id) => !ids.includes(id))
    return
  }
  const next = new Set(deployment.targets)
  for (const id of ids) next.add(id)
  deployment.targets = [...next]
}

async function deploy(payload) {
  if (busy.value || httpRulesLoading.value || !props.canSubmit) return
  submitAttempted.value = true
  submitError.value = ''
  if (submitBlocker.value) {
    submitError.value = submitBlocker.value
    messageStore.error(submitBlocker.value)
    return
  }
  const instanceID = resolveInstanceID()
  const resourceGroupID = String(deployment.resourceGroupID || '').trim()
  const targets = selectedTargets.value
  const frontendURL = hasHTTPBackend.value ? buildFrontendURL(deployment.host, deployment.https) : ''
  if (mode.value !== 'deploy' && !instanceID) {
    submitError.value = '缺少已部署实例，无法发布入口。'
    messageStore.error(submitError.value)
    return
  }
  if (!props.resourceGroups.some((group) => group.id === resourceGroupID)) {
    submitError.value = props.resourceGroups.length ? '请选择一个可见的资源组。' : '当前身份没有可见的资源组，无法部署。'
    messageStore.error(submitError.value)
    return
  }
  if (showingAgentExecutionFace.value && !targets.length) {
    submitError.value = singleAgent.value ? '请选择一个节点。' : '请选择至少一个节点。'
    messageStore.error(submitError.value)
    return
  }
  if (hasHTTPBackend.value && targets.length !== 1) {
    submitError.value = '有入口地址的插件每次只能发布到一个节点。'
    messageStore.error(submitError.value)
    return
  }
  if (hasHTTPBackend.value && !frontendURL) {
    submitError.value = '请填写一条入口地址。'
    messageStore.error(submitError.value)
    return
  }
  const request = {
    instance_id: instanceID,
    resource_group_id: resourceGroupID,
    targets,
    policy_chains: Array.isArray(props.instance?.policy_chains) ? props.instance.policy_chains : [],
    secret_replacements: payload?.secret_replacements || {}
  }
  const config = resolveConfig(payload)
  if (config !== undefined) request.config = config
  busy.value = true
  let configured = false
  try {
    if (hasHTTPBackend.value) {
      let published = null
      for (const target of targets) {
        const next = { ...request, targets: [target], frontend_url: frontendURL }
        if (mode.value === 'update' && publishedRuleID.value) next.rule_id = publishedRuleID.value
        published = await publishPlugin(props.pluginId, next)
      }
      messageStore.success(mode.value === 'update' ? '入口已更新' : mode.value === 'publish' ? '入口已发布' : '插件已部署并发布')
      declarativeDirty.value = false
      markClean()
      resetUnsavedGuard()
      emit('deployed', published?.instance?.id || published?.id || instanceID)
      emit('update:modelValue', false)
      return
    }
    const created = await configurePlugin(props.pluginId, {
      ...request,
      bindings: Array.isArray(props.instance?.bindings) ? props.instance.bindings : []
    })
    if (props.desiredLifecycle !== 'enabled' && props.currentLifecycle !== 'active') {
      const operationID = String(created?.pending_operation_id || '').trim()
      if (operationID) await waitForPluginOperation(props.pluginId, operationID)
      configured = true
      await enablePlugin(props.pluginId)
    }
    configured = true
    messageStore.success('插件已部署')
    declarativeDirty.value = false
    markClean()
    resetUnsavedGuard()
    emit('deployed', created?.id || instanceID)
    emit('update:modelValue', false)
  } catch (cause) {
    const message = sanitizePluginText(cause?.message || (hasHTTPBackend.value ? '发布插件入口失败' : '部署插件实例失败'))
    const display = configured ? `配置已提交，但启用失败：${message}` : message
    submitError.value = display
    messageStore.error(display)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseModal
    :model-value="modelValue"
    :title="modalTitle"
    :subtitle="modalSubtitle"
    size="lg"
    :close-on-click-modal="false"
    :prevent-close="busy"
    :before-close="guardBeforeClose"
    :show-footer="true"
    data-test="plugin-deploy-modal"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <section class="plugin-deployment" :aria-label="modalTitle">
      <div v-if="dualFaceRuntime" class="plugin-face-switch" role="tablist" aria-label="选择插件运行面" data-test="plugin-deployment-face-switch">
        <button
          type="button"
          role="tab"
          data-test="plugin-deployment-face-local"
          :aria-selected="activeFace === 'local-management'"
          :class="{ 'plugin-face-switch__button--active': activeFace === 'local-management' }"
          :disabled="busy"
          @click="activeFace = 'local-management'"
        >本地管理面</button>
        <button
          type="button"
          role="tab"
          data-test="plugin-deployment-face-agent"
          :aria-selected="activeFace === 'agent-execution'"
          :class="{ 'plugin-face-switch__button--active': activeFace === 'agent-execution' }"
          :disabled="busy"
          @click="activeFace = 'agent-execution'"
        >Agent 执行面</button>
      </div>
      <div class="plugin-deployment__metadata">
        <div class="plugin-deployment__field">
          <label :for="resourceGroupSelectId">资源组</label>
          <BaseSelect
            :id="resourceGroupSelectId"
            v-model="deployment.resourceGroupID"
            :options="resourceGroupOptions"
            :disabled="!resourceGroups.length || !canSubmit || lockedScope || busy"
            :invalid="Boolean(resourceGroupError)"
            aria-label="资源组"
            data-test="deployment-resource-group"
          />
          <FieldError v-if="resourceGroupError" data-test="deployment-resource-group-error">{{ resourceGroupError }}</FieldError>
        </div>
      </div>
      <div v-if="dualFaceRuntime && !showingAgentExecutionFace" class="plugin-deployment__local-target" data-test="plugin-deployment-management-only">
        <span class="plugin-deployment__local-target-dot" aria-hidden="true" />
        <span><strong>本地管理面</strong><small>固定在当前控制面，不创建 Agent target。</small></span>
      </div>
      <fieldset v-else class="plugin-deployment__agents">
        <legend>{{ deploymentTargetLegend }}</legend>
        <div
          v-if="usesCanonicalLocalTarget"
          class="plugin-deployment__local-target"
          data-test="plugin-deployment-local-target"
        >
          <span class="plugin-deployment__local-target-dot" aria-hidden="true" />
          <span>
            <strong>本地管理面</strong>
            <small>固定目标 {{ canonicalLocalTargetID || '不可用' }}，不会提交远端 Agent</small>
          </span>
        </div>
        <p v-if="dualFaceRuntime" class="plugin-deployment__agent-hint" data-test="plugin-deployment-dual-face-note">
          本地管理面自动固定在当前控制面；这里只选择承载执行面的 Agent。
        </p>
        <p v-else-if="!usesCanonicalLocalTarget" class="plugin-deployment__agent-hint">{{ singleAgent ? '发布入口只选一个节点。' : '可同时选多个节点。' }}</p>
        <div v-if="!usesCanonicalLocalTarget && lockedScope && selectedAgent" class="plugin-deployment__picker">
          <div class="plugin-deployment__agent plugin-deployment__agent--locked">
            <span
              class="plugin-deployment__agent-dot"
              :class="`plugin-deployment__agent-dot--${getAgentStatus(selectedAgent)}`"
              aria-hidden="true"
            />
            <span class="plugin-deployment__agent-copy">
              <strong>{{ selectedAgent.name || selectedAgent.id }}</strong>
              <small>将更新该节点上的原入口</small>
            </span>
          </div>
        </div>
        <div v-else-if="!usesCanonicalLocalTarget && sortedAgents.length" class="plugin-deployment__picker">
          <div class="plugin-deployment__picker-toolbar">
            <label class="plugin-deployment__agent-search">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <circle cx="11" cy="11" r="7" />
                <path d="M20 20l-3.5-3.5" />
              </svg>
              <input
                v-model="agentQuery"
                type="search"
                placeholder="搜索节点"
                aria-label="搜索节点"
                :disabled="!canSubmit || busy"
              >
            </label>
            <div class="plugin-deployment__agent-filters" role="group" aria-label="节点状态">
              <button
                v-for="option in agentStatusOptions"
                :key="option.value || 'all'"
                type="button"
                class="plugin-deployment__agent-filter"
                :class="{ 'plugin-deployment__agent-filter--active': agentStatusFilter === option.value }"
                :disabled="!canSubmit || busy"
                @click="agentStatusFilter = option.value"
              >{{ option.label }}</button>
            </div>
            <button
              v-if="!singleAgent"
              type="button"
              class="plugin-deployment__agent-filter"
              :class="{ 'plugin-deployment__agent-filter--active': allVisibleSelected }"
              :disabled="!canSubmit || busy || !visibleAgents.length"
              @click="toggleVisibleAgents"
            >{{ allVisibleSelected ? '取消全选' : '全选' }}</button>
          </div>
          <div
            v-if="visibleAgents.length"
            class="plugin-deployment__agent-list"
            role="group"
            aria-label="选择节点"
            :aria-multiselectable="singleAgent ? 'false' : 'true'"
          >
            <label
              v-for="agent in visibleAgents"
              :key="agent.id"
              class="plugin-deployment__agent"
              :class="{
                'plugin-deployment__agent--selected': selectedTargets.includes(agent.id),
                [`plugin-deployment__agent--${getAgentStatus(agent)}`]: true
              }"
            >
              <input
                v-if="singleAgent"
                v-model="selectedTargetID"
                type="radio"
                name="plugin-deployment-target"
                :value="agent.id"
                data-test="deployment-agent"
                :disabled="!canSubmit || lockedScope || busy"
                @change="targetsTouched = true"
              >
              <input
                v-else
                v-model="deployment.targets"
                type="checkbox"
                name="plugin-deployment-target"
                :value="agent.id"
                data-test="deployment-agent"
                :disabled="!canSubmit || lockedScope || busy"
                @change="targetsTouched = true"
              >
              <span
                class="plugin-deployment__agent-dot"
                :class="`plugin-deployment__agent-dot--${getAgentStatus(agent)}`"
                aria-hidden="true"
              />
              <span class="plugin-deployment__agent-copy">
                <strong>{{ agent.name || agent.id }}</strong>
                <small>{{ getAgentStatusLabel(getAgentStatus(agent)) }}</small>
              </span>
            </label>
          </div>
          <p v-else class="plugin-deployment__picker-empty">没有匹配的节点。</p>
        </div>
        <p v-else-if="!usesCanonicalLocalTarget" class="plugin-deployment__empty">当前没有可选择的节点。</p>
        <FieldError v-if="targetsError" data-test="deployment-targets-error">{{ targetsError }}</FieldError>
      </fieldset>
      <fieldset v-if="hasHTTPBackend" class="plugin-deployment__entry">
        <legend>入口地址</legend>
        <div class="plugin-deployment__entry-fields">
          <label :for="hostInputId">
            <span>域名或完整 URL</span>
            <input
              :id="hostInputId"
              v-model="deployment.host"
              type="text"
              data-test="deployment-domain"
              autocomplete="off"
              spellcheck="false"
              placeholder="例如 media.example.com 或 https://doh.example.com:9998/token"
              :aria-invalid="hostError ? 'true' : undefined"
              :aria-describedby="hostError ? hostErrorId : undefined"
              :disabled="!canSubmit || busy"
              @blur="hostTouched = true"
            >
          </label>
          <label class="plugin-deployment__https">
            <input v-model="deployment.https" type="checkbox" data-test="deployment-https" :disabled="!canSubmit || busy">
            <span>使用 HTTPS</span>
          </label>
        </div>
        <FieldError v-if="hostError" :id="hostErrorId" data-test="deployment-host-error">{{ hostError }}</FieldError>
        <p class="plugin-deployment__empty">可带端口和路径。HTTPS 开启后按该入口的主机名申请托管证书。</p>
      </fieldset>
      <FieldError v-if="submitError" block data-test="plugin-deploy-submit-error">{{ submitError }}</FieldError>
      <p v-if="!canSubmit" class="plugin-deployment__readonly">当前身份只能查看下一步，不能提交。</p>
      <p v-else-if="persistentBlocker && !resourceGroupError && !targetsError" class="plugin-deployment__empty">{{ persistentBlocker }}</p>
      <div v-if="formEmpty && mode === 'deploy'" class="plugin-deployment__empty-config">
        <p class="plugin-config-empty">此插件没有需要先填写的配置，可直接{{ hasHTTPBackend ? '发布到域名' : '部署' }}。</p>
      </div>
      <div
        v-else-if="showConfig"
        ref="declarativeWrapRef"
        class="plugin-deployment__declarative"
        @input="markDeclarativeDirty"
        @change="markDeclarativeDirty"
        @click="markDeclarativeDirty"
      >
        <PluginDeclarativeUI
          :document="submitDocument"
          :config="instance?.config || {}"
          :secret-fields="[]"
          :saving="submitDisabled"
          :can-configure="true"
          :can-act="false"
          @submit="deploy"
        />
      </div>
    </section>
    <template #footer>
      <div class="plugin-modal-footer">
        <span v-if="disabledReason" class="plugin-modal-footer__reason" data-test="plugin-deploy-disabled-reason">
          {{ disabledReason }}
        </span>
        <div class="plugin-modal-footer__actions">
          <BaseButton
            variant="secondary"
            data-test="plugin-modal-cancel"
            :disabled="busy"
            @click="requestCancel"
          >
            取消
          </BaseButton>
          <BaseButton
            variant="primary"
            data-test="plugin-deploy-submit"
            :loading="busy"
            :disabled="submitDisabled"
            @click="handleFooterSubmit"
          >
            {{ submitLabel }}
          </BaseButton>
        </div>
      </div>
    </template>
  </BaseModal>

  <ConfirmDialog
    v-model="confirmOpen"
    :title="confirmTitle"
    :message="confirmMessage"
    :confirm-text="confirmText"
    :cancel-text="cancelText"
    tone="danger"
    data-test="plugin-unsaved-confirm"
    @confirm="confirmLeave"
    @cancel="cancelLeave"
  />
</template>

<style scoped>
.plugin-deployment { display: grid; gap: var(--space-5); min-width: 0; }
.plugin-face-switch { display: grid; grid-template-columns: 1fr 1fr; gap: .35rem; padding: .3rem; border-radius: var(--radius-lg); background: var(--color-bg-subtle); }
.plugin-face-switch button { min-height: 2.35rem; border: 0; border-radius: var(--radius-md); background: transparent; color: var(--color-text-secondary); font: inherit; font-weight: 600; cursor: pointer; }
.plugin-face-switch__button--active { background: var(--color-bg-surface) !important; color: var(--color-primary) !important; box-shadow: var(--shadow-sm); }
.plugin-deployment__metadata { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-4); }
.plugin-deployment__field, .plugin-deployment__entry-fields label { display: grid; gap: var(--space-2); color: var(--color-text-secondary); font-size: var(--text-sm); }
.plugin-deployment__field :deep(.base-select) { width: 100%; }
.plugin-deployment__entry-fields input[type="text"] { min-width: 0; padding: var(--space-2-5) var(--space-3); border: 1px solid var(--color-border-default); border-radius: var(--radius-md); background: var(--color-bg-surface); color: var(--color-text-primary); font: inherit; }
.plugin-deployment__entry-fields input[type="text"]:focus-visible { outline: none; border-color: var(--color-primary); box-shadow: var(--shadow-focus, 0 0 0 3px var(--color-primary-subtle)); }
.plugin-deployment__entry-fields input[aria-invalid="true"] { border-color: var(--color-danger); }
.plugin-deployment__declarative :deep(.declarative-actions) { display: none; }
.plugin-modal-footer { width: 100%; display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2) var(--space-3); }
.plugin-modal-footer__reason { margin-right: auto; font-size: var(--text-xs); color: var(--color-text-muted); line-height: 1.4; }
.plugin-modal-footer__actions { display: flex; align-items: center; gap: var(--space-2); }
.plugin-deployment__agents, .plugin-deployment__entry { display: grid; gap: var(--space-2); min-width: 0; margin: 0; padding: 0; border: 0; }
.plugin-deployment__agents legend, .plugin-deployment__entry legend { margin-bottom: var(--space-1); color: var(--color-text-primary); font-weight: 600; font-size: var(--text-sm); }
.plugin-deployment__local-target {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}
.plugin-deployment__local-target > span:last-child { display: grid; gap: 0.15rem; min-width: 0; }
.plugin-deployment__local-target strong { color: var(--color-text-primary); font-size: var(--text-sm); }
.plugin-deployment__local-target small { color: var(--color-text-muted); font-size: var(--text-xs); overflow-wrap: anywhere; }
.plugin-deployment__local-target-dot { width: var(--space-2); height: var(--space-2); flex-shrink: 0; border-radius: 50%; background: var(--color-success); }
.plugin-deployment__agent-hint { margin: 0; color: var(--color-text-muted); font-size: var(--text-xs); }
.plugin-deployment__picker {
  min-width: 0; overflow: hidden;
  border: 1px solid var(--color-border-default); border-radius: var(--radius-md);
  background: var(--color-bg-surface);
}
.plugin-deployment__picker-toolbar {
  display: flex; flex-wrap: wrap; align-items: center; gap: .5rem .65rem;
  padding: .45rem .6rem; border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}
.plugin-deployment__agent-search {
  display: flex; align-items: center; gap: .4rem; flex: 1 1 11rem; min-width: 0;
  color: var(--color-text-muted);
}
.plugin-deployment__agent-search input {
  flex: 1; min-width: 0; padding: .2rem 0; border: 0; background: transparent;
  color: var(--color-text-primary); font: inherit; font-size: var(--text-sm); outline: none;
}
.plugin-deployment__agent-search input::-webkit-search-cancel-button { appearance: none; }
.plugin-deployment__agent-filters { display: flex; flex-wrap: wrap; gap: .25rem; }
.plugin-deployment__agent-filter {
  padding: var(--space-0-5) var(--space-2); border: 0; border-radius: var(--radius-md);
  background: var(--color-bg-surface); color: var(--color-text-secondary);
  font: inherit; font-size: var(--text-xs); cursor: pointer;
}
.plugin-deployment__agent-filter--active { background: var(--color-primary); color: var(--color-text-inverse); }
.plugin-deployment__agent-filter:disabled { cursor: not-allowed; opacity: .6; }
.plugin-deployment__agent-list { max-height: 12.75rem; overflow: auto; min-width: 0; }
.plugin-deployment__agent {
  display: flex; align-items: center; gap: .55rem; margin: 0; min-height: 2.25rem;
  padding: 0 .7rem; border: 0; border-bottom: 1px solid var(--color-border-subtle);
  background: transparent; cursor: pointer;
}
.plugin-deployment__agent:last-child { border-bottom: 0; }
.plugin-deployment__agent:hover { background: var(--color-bg-hover); }
.plugin-deployment__agent--selected { background: color-mix(in srgb, var(--color-primary) 8%, transparent); }
.plugin-deployment__agent--locked { cursor: default; }
.plugin-deployment__agent input {
  flex-shrink: 0; width: .9rem; height: .9rem; margin: 0;
  accent-color: var(--color-primary);
}
.plugin-deployment__agent-dot { width: 7px; height: 7px; border-radius: 50%; flex-shrink: 0; background: var(--color-text-muted); }
.plugin-deployment__agent-dot--online { background: var(--color-success); }
.plugin-deployment__agent-dot--offline { background: var(--color-text-muted); }
.plugin-deployment__agent-dot--failed { background: var(--color-danger); }
.plugin-deployment__agent-dot--pending { background: var(--color-warning); }
.plugin-deployment__agent-copy {
  min-width: 0; flex: 1; display: flex; align-items: center; justify-content: space-between; gap: .75rem;
}
.plugin-deployment__agent strong, .plugin-deployment__agent small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.plugin-deployment__agent strong { font-size: .8125rem; font-weight: 600; }
.plugin-deployment__agent small, .plugin-deployment__empty, .plugin-deployment__readonly, .plugin-deployment__picker-empty { color: var(--color-text-muted); }
.plugin-deployment__picker-empty { margin: 0; padding: .85rem .75rem; font-size: var(--text-sm); }
.plugin-deployment__empty, .plugin-deployment__readonly { margin: 0; font-size: var(--text-sm); }
.plugin-deployment__entry-fields { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--space-4); align-items: end; }
.plugin-deployment__https { display: flex !important; align-items: center; gap: var(--space-2); min-height: 2.6rem; }
.plugin-deployment__https input { accent-color: var(--color-primary); }
.plugin-deployment__empty-config { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); }
.plugin-deployment__empty-config p { margin: 0; }
.plugin-config-empty { color: var(--color-text-muted); font-size: var(--text-xs); }

@media (max-width: 640px) {
  .plugin-deployment__entry-fields { grid-template-columns: 1fr; }
  .plugin-deployment__empty-config { align-items: stretch; flex-direction: column; }
  .plugin-modal-footer__actions { width: 100%; }
  .plugin-modal-footer__actions :deep(.btn) { flex: 1; justify-content: center; }
}
</style>
