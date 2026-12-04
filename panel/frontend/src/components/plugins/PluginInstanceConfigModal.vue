<script setup>
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { fetchAllAgentsRules, fetchHttpRulesPage } from '../../api'
import { configurePlugin, invokePluginDynamicAction, publishPlugin } from '../../api/plugins'
import { resolvePointer } from '../../api/pluginCondition'
import { sanitizePluginText, stripReadOnlyConfigValues } from '../../api/pluginSecurity'
import { buildFrontendURL, parseFrontendURL } from '../../utils/frontendURL'
import { getAgentStatus, getAgentStatusLabel } from '../../utils/agentHelpers'
import { messageStore } from '../../stores/messages'
import { useDirtySnapshot, useUnsavedGuard } from '../../composables/useUnsavedGuard'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import FieldError from '../base/FieldError.vue'
import PluginDeclarativeUI from './PluginDeclarativeUI.vue'

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  pluginId: { type: String, required: true },
  instance: { type: Object, default: null },
  document: { type: Object, required: true },
  config: { type: Object, default: () => ({}) },
  secretFields: { type: Array, default: () => [] },
  configSchema: { type: Object, default: null },
  canWrite: { type: Boolean, default: false },
  canPublish: { type: Boolean, default: false },
  hasHTTPBackend: { type: Boolean, default: false },
  packageDetail: { type: Object, default: null },
  publishedEntries: { type: Array, default: () => [] },
  agents: { type: Array, default: () => [] },
  faces: { type: Array, default: () => [] },
  initialFace: { type: String, default: '' },
  targetEligibility: { type: Object, default: null },
  httpRules: { type: Array, default: null },
  intent: { type: String, default: 'configure' }
})
const emit = defineEmits(['update:modelValue', 'saved', 'refreshed', 'delete-entry'])

const busy = ref(false)
const actionBusy = ref(false)
const publishBusy = ref(false)
const publishHost = ref('')
const publishHTTPS = ref(true)
const publishTarget = ref('')
const editingRuleID = ref(0)
const loadedHttpRules = ref([])
const activeFace = ref('')
const agentQuery = ref('')
const agentStatusFilter = ref('')
const publishHostTouched = ref(false)
const saveError = ref('')
const publishError = ref('')
const declarativeDirty = ref(false)
const declarativeWrapRef = ref(null)
const publishHostInputId = `plugin-publish-host-${useId()}`
const publishHostErrorId = `plugin-publish-host-error-${useId()}`
const agentStatusOptions = [
  { value: '', label: '全部' },
  { value: 'online', label: '在线' },
  { value: 'offline', label: '离线' },
  { value: 'failed', label: '失败' }
]
const editableTargets = ref([...new Set((props.instance?.targets || []).map((target) => String(target || '').trim()).filter(Boolean))])
const anyBusy = computed(() => busy.value || publishBusy.value || actionBusy.value)

const httpBackendDeclared = computed(() => {
  if (props.hasHTTPBackend) return true
  return packageDeclaresHTTPBackend(props.packageDetail)
})
const usesCanonicalLocalTarget = computed(() => props.targetEligibility?.agent_targets_allowed === false)
const usesAgentExecutionTargets = computed(() => props.targetEligibility?.agent_targets_allowed === true)
const canonicalLocalTargetID = computed(() => String(props.targetEligibility?.canonical_local_target_id || '').trim())
const hasLocalManagementFace = computed(() => props.faces.some((face) => face?.face_id === 'local-management'))
const hasAgentExecutionFace = computed(() => props.faces.some((face) => face?.face_id === 'agent-execution'))
const dualFaceRuntime = computed(() => hasLocalManagementFace.value && hasAgentExecutionFace.value)
const canEditExecutionTargets = computed(() => usesAgentExecutionTargets.value && !httpBackendDeclared.value)
const showingAgentExecutionFace = computed(() => !dualFaceRuntime.value || activeFace.value === 'agent-execution')
const sortedAgents = computed(() => props.agents
  .filter((agent) => !dualFaceRuntime.value || String(agent?.id || '') !== canonicalLocalTargetID.value)
  .sort((left, right) => String(left.name || left.id).localeCompare(String(right.name || right.id))))
const visibleAgents = computed(() => {
  const query = agentQuery.value.trim().toLowerCase()
  return sortedAgents.value.filter((agent) => {
    if (agentStatusFilter.value && getAgentStatus(agent) !== agentStatusFilter.value) return false
    if (!query) return true
    return String(agent.name || '').toLowerCase().includes(query) || String(agent.id || '').toLowerCase().includes(query)
  })
})
const allVisibleSelected = computed(() => (
  visibleAgents.value.length > 0 && visibleAgents.value.every((agent) => editableTargets.value.includes(agent.id))
))
const targetAuthorityBlocker = computed(() => {
  if (usesCanonicalLocalTarget.value && !canonicalLocalTargetID.value) return '本地管理面部署目标不可用，请刷新详情后重试。'
  return ''
})
const instanceTargets = computed(() => {
  if (usesCanonicalLocalTarget.value) return canonicalLocalTargetID.value ? [canonicalLocalTargetID.value] : []
  return editableTargets.value
})
const instanceEntries = computed(() => (Array.isArray(props.publishedEntries) ? props.publishedEntries : []).filter((entry) => {
  if (!entry || typeof entry !== 'object') return false
  const ruleID = Number(entry.rule_id)
  const agentID = String(entry.agent_id || '').trim()
  const frontendURL = String(entry.frontend_url || '').trim()
  if (!Number.isInteger(ruleID) || ruleID <= 0 || !frontendURL) return false
  const entryInstanceID = String(entry.instance_id || '').trim()
  if (entryInstanceID) return entryInstanceID === String(props.instance?.id || '').trim()
  // Older control planes did not project instance_id. Keep their Agent-based
  // fallback, while modern responses use the authoritative instance identity.
  if (!instanceTargets.value.length) return true
  return !agentID || instanceTargets.value.includes(agentID)
}))
const needsPublish = computed(() => httpBackendDeclared.value && !instanceEntries.value.length)
const showPublishForm = computed(() => httpBackendDeclared.value)
const modalTitle = computed(() => {
  if (httpBackendDeclared.value && (props.intent === 'publish' || needsPublish.value)) return '发布到域名'
  return `编辑配置 · ${props.instance?.id || ''}`
})
const modalSubtitle = computed(() => {
  if (httpBackendDeclared.value && (props.intent === 'publish' || needsPublish.value)) {
    return '只选一个节点，填写一条入口域名，并选择是否使用 HTTPS。'
  }
  return props.instance ? `资源组 ${props.instance.resource_group_id} · 版本 ${props.instance.config_version}` : ''
})
const publishSubmitLabel = computed(() => {
  if (publishBusy.value) return editingRuleID.value > 0 ? '保存入口中…' : '发布中…'
  return editingRuleID.value > 0 ? '保存入口' : '发布到域名'
})
const publishBlocked = computed(() => {
  if (!httpBackendDeclared.value) return ''
  if (targetAuthorityBlocker.value) return targetAuthorityBlocker.value
  if (!instanceTargets.value.length) return '当前实例没有可发布的节点。'
  if (!String(publishTarget.value || '').trim()) return '请选择一个节点后再发布。'
  if (!buildFrontendURL(publishHost.value, publishHTTPS.value)) return '请填写一条入口地址。'
  return ''
})
const publishHostError = computed(() => {
  if (!httpBackendDeclared.value) return ''
  if (publishHostTouched.value && !buildFrontendURL(publishHost.value, publishHTTPS.value)) {
    return '请填写一条有效的入口地址。'
  }
  return ''
})
const isPublishPrimaryMode = computed(() => httpBackendDeclared.value && (props.intent === 'publish' || needsPublish.value))
const configSubmitLabel = computed(() => {
  const submitAction = (props.document?.actions || []).find((item) => item?.type === 'submit')
  return String(submitAction?.label || '').trim() || '保存配置'
})
const hasNonSubmitDeclarativeActions = computed(() => (
  (props.document?.actions || []).some((item) => item?.type && item.type !== 'submit')
))
const footerPrimaryAction = computed(() => {
  if (dualFaceRuntime.value && !httpBackendDeclared.value && activeFace.value === 'agent-execution') {
    if (!props.canWrite) return null
    return {
      kind: 'agent-face',
      label: busy.value ? '保存中…' : '保存 Agent 执行面',
      testId: 'plugin-save-agent-face',
      loading: busy.value,
      disabled: busy.value || actionBusy.value || !!targetAuthorityBlocker.value,
      reason: targetAuthorityBlocker.value
    }
  }
  if (isPublishPrimaryMode.value && props.canPublish) {
    return {
      kind: 'publish',
      label: publishSubmitLabel.value,
      testId: 'plugin-publish-submit',
      loading: publishBusy.value,
      disabled: publishBusy.value || !!publishBlocked.value,
      reason: publishBlocked.value
    }
  }
  if (!props.instance || !props.canWrite) return null
  return {
    kind: 'config',
    label: busy.value ? '保存中…' : configSubmitLabel.value,
    testId: 'plugin-config-submit',
    loading: busy.value,
    disabled: busy.value || actionBusy.value || !!targetAuthorityBlocker.value,
    reason: targetAuthorityBlocker.value
  }
})
const showSecondaryConfigSave = computed(() => (
  footerPrimaryAction.value?.kind === 'publish'
  && Boolean(props.instance)
  && props.canWrite
  && (!dualFaceRuntime.value || activeFace.value === 'local-management')
))
const hasFooterConfigSubmit = computed(() => (
  footerPrimaryAction.value?.kind === 'config' || showSecondaryConfigSave.value
))
const needsHttpRuleOptions = computed(() => documentNeedsHttpRuleOptions(props.document))
const visibleHttpRuleOptions = computed(() => mergeRuleOptions(
  httpRuleSelectOptions(Array.isArray(props.httpRules) ? props.httpRules : loadedHttpRules.value),
  collectBoundHttpRuleValues(props.document?.components, props.config).map((value) => ({ value, label: value }))
))
const boundDocument = computed(() => bindHttpRuleOptions(props.document || {}, visibleHttpRuleOptions.value))
const httpRuleBlocker = computed(() => {
  if (!needsHttpRuleOptions.value) return ''
  if (httpRuleSelectOptions(Array.isArray(props.httpRules) ? props.httpRules : loadedHttpRules.value).length) return ''
  return '当前没有可见的 HTTP 规则。'
})

const { isDirty: localDirty, markClean } = useDirtySnapshot(() => ({
  editableTargets: [...(editableTargets.value || [])].map((id) => String(id || '').trim()).filter(Boolean).sort(),
  publishHost: publishHost.value,
  publishHTTPS: publishHTTPS.value,
  publishTarget: publishTarget.value,
  editingRuleID: editingRuleID.value
}))
const isDirty = computed(() => localDirty.value || declarativeDirty.value)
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
    loadedHttpRules.value = []
    resetUnsavedGuard()
    return
  }
  activeFace.value = dualFaceRuntime.value && !httpBackendDeclared.value
    ? (props.initialFace === 'agent-execution' ? 'agent-execution' : 'local-management')
    : 'local-management'
  agentQuery.value = ''
  agentStatusFilter.value = ''
  publishHostTouched.value = false
  saveError.value = ''
  publishError.value = ''
  declarativeDirty.value = false
  editableTargets.value = [...new Set((props.instance?.targets || [])
    .map((target) => String(target || '').trim())
    .filter((target) => target && (!dualFaceRuntime.value || target !== canonicalLocalTargetID.value)))]
  resetPublishForm()
  resetUnsavedGuard()
  markClean()
  void loadVisibleHttpRules()
}, { immediate: true })

watch(publishHost, (value) => {
  if (/^https:\/\//i.test(value)) publishHTTPS.value = true
  else if (/^http:\/\//i.test(value)) publishHTTPS.value = false
  if (publishError.value) publishError.value = ''
})

watch(editableTargets, () => {
  if (saveError.value) saveError.value = ''
}, { deep: true })

function agentLabel(agentID) {
  const id = String(agentID || '').trim()
  const agent = (props.agents || []).find((item) => item.id === id)
  return agent?.name || id
}

function entryStatus(entry) {
  if (!entry?.enabled) return '未启用'
  return entry.accessible ? '可访问' : '已发布但还不能访问'
}

function packageDeclaresHTTPBackend(pkg) {
  if (!pkg || typeof pkg !== 'object') return false
  const manifest = pkg.manifest && typeof pkg.manifest === 'object' ? pkg.manifest : pkg
  const providers = manifest.http_backend_providers || pkg.http_backend_providers
  return Array.isArray(providers) && providers.some((provider) => String(provider?.id || provider || '').trim())
}

function packageExtensionPoints(pkg) {
  if (!pkg || typeof pkg !== 'object') return []
  const manifest = pkg.manifest && typeof pkg.manifest === 'object' ? pkg.manifest : {}
  const raw = manifest.extension_points || pkg.extension_points
  if (!Array.isArray(raw)) return []
  return raw.map((point) => String(point || '').trim()).filter(Boolean)
}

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

function hasMissingRequiredHttpRule(components, model, base = '') {
  for (const component of components || []) {
    if (!component || typeof component !== 'object') continue
    const pointer = base + (component.binding || '')
    if (component.options_source === 'http_rule' && component.required) {
      const current = resolvePointer(model, pointer)
      if (typeof current !== 'string' || !current.trim()) return true
    }
    if (component.type === 'array') {
      const items = resolvePointer(model, pointer)
      if (Array.isArray(items) && Array.isArray(component.children)) {
        for (const index of items.keys()) {
          if (hasMissingRequiredHttpRule(component.children, model, `${pointer}/${index}`)) return true
        }
      }
    } else if (Array.isArray(component.children) && hasMissingRequiredHttpRule(component.children, model, base)) {
      return true
    }
  }
  return false
}

function collectBoundHttpRuleValues(components, model, base = '', acc = []) {
  for (const component of components || []) {
    if (!component || typeof component !== 'object') continue
    const pointer = base + (component.binding || '')
    if (component.options_source === 'http_rule') {
      const current = resolvePointer(model, pointer)
      if (typeof current === 'string' && current.trim()) acc.push(current.trim())
    }
    if (component.type === 'array') {
      const items = resolvePointer(model, pointer)
      if (Array.isArray(items) && Array.isArray(component.children)) {
        items.forEach((_, index) => collectBoundHttpRuleValues(component.children, model, `${pointer}/${index}`, acc))
      }
    } else if (Array.isArray(component.children)) {
      collectBoundHttpRuleValues(component.children, model, base, acc)
    }
  }
  return acc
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

function mergeRuleOptions(primary, extras) {
  const seen = new Set()
  const options = []
  for (const option of [...primary, ...extras]) {
    const value = String(option?.value || '').trim()
    if (!value || seen.has(value)) continue
    seen.add(value)
    options.push({ value, label: String(option.label || value) })
  }
  return options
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

async function fetchVisibleHttpRules(agentIds) {
  if (typeof fetchHttpRulesPage === 'function') {
    const collected = []
    let page = 1
    const pageSize = 100
    while (page <= 5) {
      const result = await fetchHttpRulesPage({ agentFilter: '__all__', page, pageSize })
      const items = Array.isArray(result?.items)
        ? result.items
        : (Array.isArray(result?.rules) ? result.rules : (Array.isArray(result) ? result : []))
      collected.push(...items)
      const total = Number(result?.total)
      if (!Number.isFinite(total) || collected.length >= total || items.length < pageSize) break
      page += 1
    }
    return collected
  }
  if (typeof fetchAllAgentsRules === 'function' && agentIds.length) {
    const groups = await fetchAllAgentsRules(agentIds)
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
  try {
    loadedHttpRules.value = await fetchVisibleHttpRules((props.agents || []).map((agent) => agent.id).filter(Boolean))
  } catch {
    loadedHttpRules.value = []
  }
}

function toggleVisibleAgents() {
  if (!props.canWrite || busy.value) return
  const ids = visibleAgents.value.map((agent) => agent.id)
  if (allVisibleSelected.value) {
    editableTargets.value = editableTargets.value.filter((id) => !ids.includes(id))
    return
  }
  const next = new Set(editableTargets.value)
  for (const id of ids) next.add(id)
  editableTargets.value = [...next]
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
  if (saveError.value) saveError.value = ''
}

async function closeWithoutSaving() {
  if (anyBusy.value) return
  const allowed = await requestLeave()
  if (allowed) emit('update:modelValue', false)
}

function triggerDeclarativeSubmit() {
  if (busy.value || actionBusy.value || !!targetAuthorityBlocker.value || !props.canWrite) return
  const submitBtn = declarativeWrapRef.value?.querySelector?.('.declarative-actions .btn--primary, [data-test="save-config"]')
  if (submitBtn) {
    submitBtn.click()
    return
  }
  void save({ config: props.config, secret_replacements: {} })
}

function handleFooterPrimaryAction() {
  const action = footerPrimaryAction.value
  if (!action || action.disabled) return
  if (action.kind === 'agent-face') {
    void saveExecutionFace()
    return
  }
  if (action.kind === 'publish') {
    void publish()
    return
  }
  triggerDeclarativeSubmit()
}

// Configure can only persist bindings the package owns. Publish overlays
// plugin_provider HTTP rules as http_rule projections that http.backend-provider cannot store.
function persistableConfigureBindings(instance, pkg, httpBackendHint) {
  const bindings = Array.isArray(instance?.bindings) ? instance.bindings : []
  const points = packageExtensionPoints(pkg)
  const canOwnHTTPRule = points.includes('http.request') || points.includes('http.response')
  const dropProjectedHTTPRule = (httpBackendHint || packageDeclaresHTTPBackend(pkg)) && !canOwnHTTPRule
  return bindings
    .filter((binding) => {
      if (!binding?.consumer) return false
      const kind = String(binding.consumer.kind || '').trim()
      if (kind === 'http_rule' && dropProjectedHTTPRule) return false
      if (kind === 'l4_rule' && points.length && !points.includes('l4.accept')) return false
      return true
    })
    .map((binding) => ({
      consumer: { kind: binding.consumer.kind, id: binding.consumer.id },
      target_agent_id: binding.target_agent_id
    }))
}

function resetPublishForm() {
  const preferred = props.intent === 'publish' ? null : instanceEntries.value[0]
  if (preferred) {
    applyEntry(preferred)
    return
  }
  startNewPublish()
}

function applyEntry(entry) {
  const parsed = parseFrontendURL(entry?.frontend_url)
  publishHost.value = parsed.href || parsed.host || ''
  publishHTTPS.value = parsed.host ? parsed.https : true
  editingRuleID.value = Number(entry?.rule_id) || 0
  publishTarget.value = String(entry?.agent_id || instanceTargets.value[0] || '').trim()
}

function startNewPublish() {
  publishHost.value = ''
  publishHTTPS.value = true
  editingRuleID.value = 0
  publishTarget.value = instanceTargets.value.length === 1 ? instanceTargets.value[0] : ''
}

async function save(payload) {
  if (!props.canWrite || !props.instance || busy.value) return
  saveError.value = ''
  if (targetAuthorityBlocker.value) {
    saveError.value = targetAuthorityBlocker.value
    messageStore.error(targetAuthorityBlocker.value)
    return
  }
  if (httpRuleBlocker.value && hasMissingRequiredHttpRule(props.document?.components, payload?.config)) {
    saveError.value = httpRuleBlocker.value
    messageStore.error(httpRuleBlocker.value)
    return
  }
  busy.value = true
  try {
    const instance = props.instance
    const persistedTargets = [...new Set((instance.targets || []).map((target) => String(target || '').trim()).filter(Boolean))]
    const configureTargets = httpBackendDeclared.value || (dualFaceRuntime.value && activeFace.value === 'local-management')
      ? persistedTargets
      : instanceTargets.value
    await configurePlugin(props.pluginId, {
      instance_id: instance.id,
      resource_group_id: instance.resource_group_id,
      targets: configureTargets,
      policy_chains: instance.policy_chains || [],
      bindings: persistableConfigureBindings(instance, props.packageDetail, props.hasHTTPBackend),
      config: stripReadOnlyConfigValues(props.configSchema, payload.config),
      secret_replacements: payload.secret_replacements || {}
    })
    messageStore.success('插件配置已保存')
    declarativeDirty.value = false
    markClean()
    resetUnsavedGuard()
    emit('saved')
    emit('update:modelValue', false)
  } catch (cause) {
    const message = sanitizePluginText(cause?.message || '保存插件配置失败')
    saveError.value = message
    messageStore.error(message)
  } finally {
    busy.value = false
  }
}

async function saveExecutionFace() {
  await save({ config: props.config, secret_replacements: {} })
}

async function publish() {
  if (!props.canPublish || !props.instance || !httpBackendDeclared.value || publishBusy.value) return
  publishHostTouched.value = true
  publishError.value = ''
  const blocker = publishBlocked.value
  if (blocker) {
    publishError.value = blocker
    messageStore.error(blocker)
    return
  }
  const target = String(publishTarget.value || '').trim()
  const frontendURL = buildFrontendURL(publishHost.value, publishHTTPS.value)
  publishBusy.value = true
  try {
    const payload = {
      instance_id: props.instance.id,
      resource_group_id: props.instance.resource_group_id,
      targets: [target],
      policy_chains: props.instance.policy_chains || [],
      frontend_url: frontendURL,
      config: stripReadOnlyConfigValues(props.configSchema, props.config),
      secret_replacements: {}
    }
    if (editingRuleID.value > 0) payload.rule_id = editingRuleID.value
    await publishPlugin(props.pluginId, payload)
    messageStore.success(editingRuleID.value > 0 ? '入口已保存' : '入口已发布')
    declarativeDirty.value = false
    markClean()
    resetUnsavedGuard()
    emit('saved')
    emit('update:modelValue', false)
  } catch (cause) {
    const message = sanitizePluginText(cause?.message || (editingRuleID.value > 0 ? '保存入口失败' : '发布到域名失败'))
    publishError.value = message
    messageStore.error(message)
  } finally {
    publishBusy.value = false
  }
}

async function runDynamicAction({ action, target_id, confirmed }) {
  if (!props.canWrite || !props.instance || actionBusy.value) return
  actionBusy.value = true
  try {
    await invokePluginDynamicAction(props.pluginId, props.instance.id, action.id, target_id, confirmed)
    messageStore.success(`${action.label} 已完成`)
    emit('refreshed')
  } catch (cause) {
    messageStore.error(sanitizePluginText(cause?.message || `动态操作 ${action.label} 失败`))
  } finally {
    actionBusy.value = false
  }
}
</script>

<template>
  <BaseModal
    :model-value="modelValue"
    :title="modalTitle"
    :subtitle="modalSubtitle"
    size="lg"
    :show-footer="true"
    :close-on-click-modal="false"
    :prevent-close="anyBusy"
    :before-close="guardBeforeClose"
    data-test="plugin-instance-config-modal"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <section class="plugin-instance-config" :aria-label="httpBackendDeclared && (intent === 'publish' || needsPublish) ? '发布到域名' : '编辑实例配置'">
      <div v-if="dualFaceRuntime && !httpBackendDeclared" class="plugin-face-switch" role="tablist" aria-label="选择插件运行面" data-test="plugin-config-face-switch">
        <button
          type="button"
          role="tab"
          data-test="plugin-config-face-local"
          :aria-selected="activeFace === 'local-management'"
          :class="{ 'plugin-face-switch__button--active': activeFace === 'local-management' }"
          :disabled="busy"
          @click="activeFace = 'local-management'"
        >本地管理面</button>
        <button
          type="button"
          role="tab"
          data-test="plugin-config-face-agent"
          :aria-selected="activeFace === 'agent-execution'"
          :class="{ 'plugin-face-switch__button--active': activeFace === 'agent-execution' }"
          :disabled="busy"
          @click="activeFace = 'agent-execution'"
        >Agent 执行面</button>
      </div>
      <p
        v-if="usesCanonicalLocalTarget"
        class="plugin-target-authority"
        data-test="plugin-config-local-target"
      >
        本地管理面 · 目标固定为 {{ canonicalLocalTargetID || '不可用' }}，不会提交远端 Agent。
      </p>
      <fieldset
        v-else-if="canEditExecutionTargets && showingAgentExecutionFace"
        class="plugin-execution-targets"
        data-test="plugin-config-agent-targets"
      >
        <legend>Agent 执行面目标</legend>
        <p v-if="dualFaceRuntime" class="plugin-execution-targets__hint" data-test="plugin-config-dual-face-note">
          本地管理面自动固定在当前控制面；这里只选择承载执行面的 Agent。
        </p>
        <p v-else class="plugin-execution-targets__hint">选择承载插件执行面的 Agent。</p>
        <div v-if="sortedAgents.length" class="plugin-execution-targets__picker">
          <div class="plugin-execution-targets__toolbar">
            <label class="plugin-execution-targets__search">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <circle cx="11" cy="11" r="7" />
                <path d="M20 20l-3.5-3.5" />
              </svg>
              <input
                v-model="agentQuery"
                type="search"
                placeholder="搜索节点"
                aria-label="搜索节点"
                data-test="plugin-config-agent-search"
                :disabled="!canWrite || busy"
              >
            </label>
            <div class="plugin-execution-targets__filters" role="group" aria-label="节点状态">
              <button
                v-for="option in agentStatusOptions"
                :key="option.value || 'all'"
                type="button"
                class="plugin-execution-targets__filter"
                :class="{ 'plugin-execution-targets__filter--active': agentStatusFilter === option.value }"
                :aria-pressed="agentStatusFilter === option.value"
                :data-test="`plugin-config-agent-filter-${option.value || 'all'}`"
                :disabled="!canWrite || busy"
                @click="agentStatusFilter = option.value"
              >{{ option.label }}</button>
            </div>
            <button
              type="button"
              class="plugin-execution-targets__filter"
              :class="{ 'plugin-execution-targets__filter--active': allVisibleSelected }"
              data-test="plugin-config-agent-select-all"
              :disabled="!canWrite || busy || !visibleAgents.length"
              @click="toggleVisibleAgents"
            >{{ allVisibleSelected ? '取消全选' : '全选' }}</button>
          </div>
          <div v-if="visibleAgents.length" class="plugin-execution-targets__list" role="group" aria-label="Agent 执行面目标">
            <label
              v-for="agent in visibleAgents"
              :key="agent.id"
              class="plugin-execution-targets__item"
              :class="{ 'plugin-execution-targets__item--selected': editableTargets.includes(agent.id) }"
            >
              <input
                v-model="editableTargets"
                type="checkbox"
                :value="agent.id"
                data-test="plugin-config-agent-target"
                :disabled="!canWrite || busy"
              >
              <span
                class="plugin-execution-targets__dot"
                :class="`plugin-execution-targets__dot--${getAgentStatus(agent)}`"
                aria-hidden="true"
              />
              <span class="plugin-execution-targets__copy">
                <strong>{{ agent.name || agent.id }}</strong>
                <small>{{ getAgentStatusLabel(getAgentStatus(agent)) }}</small>
              </span>
            </label>
          </div>
          <p v-else class="plugin-execution-targets__empty">没有匹配的节点。</p>
        </div>
        <p v-else class="plugin-execution-targets__hint">当前没有可选择的 Agent。</p>
      </fieldset>
      <p v-if="httpRuleBlocker" class="plugin-next-step" role="status" data-test="plugin-http-rule-empty">{{ httpRuleBlocker }}</p>
      <FieldError v-if="targetAuthorityBlocker" block data-test="plugin-target-authority-error">{{ targetAuthorityBlocker }}</FieldError>
      <FieldError v-if="saveError && saveError !== targetAuthorityBlocker" block data-test="plugin-config-save-error">{{ saveError }}</FieldError>

      <section v-if="httpBackendDeclared" class="plugin-publish" aria-label="入口域名">
        <p v-if="needsPublish" class="plugin-next-step" data-test="plugin-publish-needed">
          还差发布：填写一条入口域名后，就能用这个地址访问。
        </p>
        <p v-else-if="!canPublish" class="plugin-next-step">当前身份只能查看下一步，不能提交发布或改入口。</p>

        <ul v-if="instanceEntries.length" class="plugin-published-entries" data-test="plugin-published-entries">
          <li v-for="entry in instanceEntries" :key="`${entry.agent_id}:${entry.rule_id}`" class="plugin-published-entry" data-test="plugin-published-entry">
            <div>
              <strong>{{ entry.frontend_url }}</strong>
              <small>{{ agentLabel(entry.agent_id) }} · {{ entry.frontend_url.startsWith('https:') ? 'HTTPS' : 'HTTP' }} · {{ entryStatus(entry) }}</small>
            </div>
            <div class="plugin-published-entry__actions">
              <BaseButton
                v-if="canPublish"
                variant="secondary"
                size="sm"
                :disabled="publishBusy"
                @click="applyEntry(entry)"
              >
                修改入口
              </BaseButton>
              <BaseButton
                v-if="canPublish"
                variant="danger-soft"
                size="sm"
                data-test="plugin-delete-entry"
                :disabled="publishBusy"
                @click="emit('delete-entry', entry)"
              >
                删除入口
              </BaseButton>
            </div>
          </li>
        </ul>

        <div v-if="showPublishForm" class="plugin-publish__form">
          <fieldset v-if="instanceTargets.length > 1 && editingRuleID <= 0" class="plugin-publish__targets">
            <legend>发布节点</legend>
            <label v-for="target in instanceTargets" :key="target" class="plugin-publish__target" :class="{ 'plugin-publish__target--selected': publishTarget === target }">
              <input v-model="publishTarget" type="radio" name="plugin-publish-target" :value="target" :disabled="!canPublish || publishBusy">
              <span>{{ agentLabel(target) }}</span>
            </label>
          </fieldset>
          <p v-else-if="publishTarget" class="plugin-publish__node">节点：{{ agentLabel(publishTarget) }}</p>

          <label :for="publishHostInputId" class="plugin-publish__host">
            <span>入口地址</span>
            <input
              :id="publishHostInputId"
              v-model="publishHost"
              type="text"
              autocomplete="off"
              placeholder="例如 media.example.com 或 https://doh.example.com:9998/token"
              data-test="plugin-publish-domain"
              :aria-invalid="publishHostError ? 'true' : undefined"
              :aria-describedby="publishHostError ? publishHostErrorId : undefined"
              :disabled="!canPublish || publishBusy"
              @blur="publishHostTouched = true"
            >
          </label>
          <FieldError v-if="publishHostError" :id="publishHostErrorId" data-test="plugin-publish-host-error">{{ publishHostError }}</FieldError>
          <label class="plugin-publish__https">
            <input v-model="publishHTTPS" type="checkbox" data-test="plugin-publish-https" :disabled="!canPublish || publishBusy">
            <span>使用 HTTPS</span>
          </label>
          <FieldError v-if="publishError" block data-test="plugin-publish-error">{{ publishError }}</FieldError>

          <div v-if="canPublish && (!isPublishPrimaryMode || instanceEntries.length)" class="plugin-publish__actions">
            <BaseButton
              v-if="!isPublishPrimaryMode"
              variant="secondary"
              size="sm"
              data-test="plugin-publish-submit"
              :loading="publishBusy"
              :disabled="publishBusy || !!publishBlocked"
              @click="publish"
            >
              {{ publishSubmitLabel }}
            </BaseButton>
            <BaseButton
              v-if="instanceEntries.length"
              variant="secondary"
              size="sm"
              data-test="plugin-publish-another"
              :disabled="publishBusy"
              @click="startNewPublish"
            >
              再发布一条域名
            </BaseButton>
            <span v-if="!isPublishPrimaryMode && publishBlocked" class="plugin-publish__reason" data-test="plugin-publish-disabled-reason">
              {{ publishBlocked }}
            </span>
          </div>
        </div>
      </section>

      <div
        v-if="instance && (!dualFaceRuntime || activeFace === 'local-management')"
        ref="declarativeWrapRef"
        class="plugin-instance-config__declarative"
        :class="{
          'plugin-instance-config__declarative--footer-submit': hasFooterConfigSubmit,
          'plugin-instance-config__declarative--hide-actions': hasFooterConfigSubmit && !hasNonSubmitDeclarativeActions
        }"
        @input="markDeclarativeDirty"
        @change="markDeclarativeDirty"
        @click="markDeclarativeDirty"
      >
        <PluginDeclarativeUI
          :document="boundDocument"
          :config="config"
          :secret-fields="secretFields"
          :saving="busy"
          :action-busy="actionBusy"
          :can-configure="canWrite"
          :can-act="canWrite"
          @submit="save"
          @dynamic="runDynamicAction"
        />
      </div>
    </section>
    <template #footer>
      <div class="plugin-modal-footer">
        <span
          v-if="footerPrimaryAction?.disabled && footerPrimaryAction?.reason"
          class="plugin-modal-footer__reason"
          data-test="plugin-config-disabled-reason"
        >
          {{ footerPrimaryAction.reason }}
        </span>
        <div class="plugin-modal-footer__actions">
          <BaseButton
            variant="secondary"
            data-test="plugin-modal-cancel"
            :disabled="anyBusy"
            @click="closeWithoutSaving"
          >
            取消
          </BaseButton>
          <BaseButton
            v-if="showSecondaryConfigSave"
            variant="secondary"
            data-test="plugin-config-submit"
            :loading="busy"
            :disabled="busy || actionBusy || !!targetAuthorityBlocker"
            @click="triggerDeclarativeSubmit"
          >
            {{ busy ? '保存中…' : configSubmitLabel }}
          </BaseButton>
          <BaseButton
            v-if="footerPrimaryAction"
            variant="primary"
            :data-test="footerPrimaryAction.testId"
            :loading="footerPrimaryAction.loading"
            :disabled="footerPrimaryAction.disabled"
            @click="handleFooterPrimaryAction"
          >
            {{ footerPrimaryAction.label }}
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
.plugin-instance-config { display: grid; gap: var(--space-4); min-width: 0; }
.plugin-face-switch { display: grid; grid-template-columns: 1fr 1fr; gap: .35rem; padding: .3rem; border-radius: var(--radius-lg); background: var(--color-bg-subtle); }
.plugin-face-switch button { min-height: 2.35rem; border: 0; border-radius: var(--radius-md); background: transparent; color: var(--color-text-secondary); font: inherit; font-weight: 600; cursor: pointer; }
.plugin-face-switch__button--active { background: var(--color-bg-surface) !important; color: var(--color-primary) !important; box-shadow: var(--shadow-sm); }
.plugin-target-authority {
  margin: 0;
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.plugin-execution-targets { display: grid; gap: var(--space-2); margin: 0; padding: 0; border: 0; min-width: 0; }
.plugin-execution-targets legend { color: var(--color-text-primary); font-weight: 600; font-size: var(--text-sm); }
.plugin-execution-targets__hint { margin: 0; color: var(--color-text-muted); font-size: var(--text-xs); }
.plugin-execution-targets__picker {
  min-width: 0; overflow: hidden;
  border: 1px solid var(--color-border-default); border-radius: var(--radius-md);
  background: var(--color-bg-surface);
}
.plugin-execution-targets__toolbar {
  display: flex; flex-wrap: wrap; align-items: center; gap: .5rem .65rem;
  padding: .45rem .6rem; border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}
.plugin-execution-targets__search {
  display: flex; align-items: center; gap: .4rem; flex: 1 1 11rem; min-width: 0;
  color: var(--color-text-muted);
}
.plugin-execution-targets__search input {
  flex: 1; min-width: 0; padding: .2rem 0; border: 0; background: transparent;
  color: var(--color-text-primary); font: inherit; font-size: var(--text-sm); outline: none;
}
.plugin-execution-targets__search input::-webkit-search-cancel-button { appearance: none; }
.plugin-execution-targets__filters { display: flex; flex-wrap: wrap; gap: .25rem; }
.plugin-execution-targets__filter {
  padding: var(--space-0-5) var(--space-2); border: 0; border-radius: var(--radius-md);
  background: var(--color-bg-surface); color: var(--color-text-secondary);
  font: inherit; font-size: var(--text-xs); cursor: pointer;
}
.plugin-execution-targets__filter--active { background: var(--color-primary); color: var(--color-text-inverse); }
.plugin-execution-targets__filter:disabled { cursor: not-allowed; opacity: .6; }
.plugin-execution-targets__list { display: grid; max-height: 12.75rem; overflow: auto; }
.plugin-execution-targets__empty { margin: 0; padding: .85rem .75rem; color: var(--color-text-muted); font-size: var(--text-sm); }
.plugin-execution-targets__item {
  display: flex; align-items: center; gap: .55rem; min-height: 2.25rem; padding: 0 .7rem;
  border-bottom: 1px solid var(--color-border-subtle); background: transparent; cursor: pointer;
}
.plugin-execution-targets__item:last-child { border-bottom: 0; }
.plugin-execution-targets__item:hover { background: var(--color-bg-hover); }
.plugin-execution-targets__item--selected { background: color-mix(in srgb, var(--color-primary) 8%, transparent); }
.plugin-execution-targets__item input { flex-shrink: 0; width: .9rem; height: .9rem; margin: 0; accent-color: var(--color-primary); }
.plugin-execution-targets__dot { width: 7px; height: 7px; border-radius: 50%; flex-shrink: 0; background: var(--color-text-muted); }
.plugin-execution-targets__dot--online { background: var(--color-success); }
.plugin-execution-targets__dot--offline { background: var(--color-text-muted); }
.plugin-execution-targets__dot--failed { background: var(--color-danger); }
.plugin-execution-targets__dot--pending { background: var(--color-warning); }
.plugin-execution-targets__copy { min-width: 0; display: flex; flex: 1; align-items: center; justify-content: space-between; gap: var(--space-3); }
.plugin-execution-targets__item strong, .plugin-execution-targets__item small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.plugin-execution-targets__item strong { font-size: .8125rem; font-weight: 600; }
.plugin-execution-targets__item small { color: var(--color-text-muted); font-size: var(--text-xs); }
.plugin-publish { display: grid; gap: var(--space-4); min-width: 0; }
.plugin-next-step { margin: 0; color: var(--color-text-secondary); font-size: var(--text-sm); }
.plugin-published-entries { display: grid; gap: var(--space-3); margin: 0; padding: 0; list-style: none; }
.plugin-published-entry {
  display: flex; align-items: center; justify-content: space-between; gap: var(--space-3);
  padding: var(--space-3); border: 1px solid var(--color-border-subtle); border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
}
.plugin-published-entry div { min-width: 0; display: grid; gap: 2px; }
.plugin-published-entry strong, .plugin-published-entry small { overflow-wrap: anywhere; }
.plugin-published-entry small { color: var(--color-text-muted); }
.plugin-published-entry__actions { display: flex; flex-wrap: wrap; gap: 0.4rem; flex-shrink: 0; }
.plugin-publish__form { display: grid; gap: var(--space-3); min-width: 0; }
.plugin-publish__targets { display: grid; gap: var(--space-2); margin: 0; padding: 0; border: 0; }
.plugin-publish__targets legend { margin-bottom: var(--space-1); color: var(--color-text-primary); font-weight: 600; font-size: var(--text-sm); }
.plugin-publish__target {
  display: flex; align-items: center; gap: var(--space-2); padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-subtle); border-radius: var(--radius-md);
  background: var(--color-bg-surface); cursor: pointer;
}
.plugin-publish__target--selected { border-color: var(--color-primary); background: color-mix(in srgb, var(--color-primary) 6%, var(--color-bg-surface)); }
.plugin-publish__node, .plugin-publish__host { margin: 0; color: var(--color-text-secondary); font-size: var(--text-sm); }
.plugin-publish__host { display: grid; gap: var(--space-2); }
.plugin-publish__host input {
  min-width: 0; padding: var(--space-2-5) var(--space-3); border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md); background: var(--color-bg-surface); color: var(--color-text-primary); font: inherit;
}
.plugin-publish__host input:focus-visible { outline: none; border-color: var(--color-primary); box-shadow: var(--shadow-focus, 0 0 0 3px var(--color-primary-subtle)); }
.plugin-publish__host input[aria-invalid="true"] { border-color: var(--color-danger); }
.plugin-publish__https { display: flex; align-items: center; gap: var(--space-2); color: var(--color-text-secondary); font-size: var(--text-sm); }
.plugin-publish__actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
.plugin-publish__reason { font-size: var(--text-xs); color: var(--color-text-muted); }
.plugin-instance-config__declarative--footer-submit :deep(.declarative-actions .btn--primary) { display: none; }
.plugin-instance-config__declarative--hide-actions :deep(.declarative-actions) { display: none; }
.plugin-modal-footer { width: 100%; display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2) var(--space-3); }
.plugin-modal-footer__reason { margin-right: auto; font-size: var(--text-xs); color: var(--color-text-muted); line-height: 1.4; }
.plugin-modal-footer__actions { display: flex; align-items: center; gap: var(--space-2); }

@media (max-width: 640px) {
  .plugin-published-entry { align-items: stretch; flex-direction: column; }
  .plugin-published-entry__actions .btn { width: 100%; }
  .plugin-modal-footer__actions { width: 100%; }
  .plugin-modal-footer__actions :deep(.btn) { flex: 1; justify-content: center; }
}
</style>
