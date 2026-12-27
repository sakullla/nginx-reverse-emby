<script setup>
import { computed, onBeforeUnmount, provide, ref, useId, watch } from 'vue'
import { configurePlugin, invokePluginDynamicAction, publishPlugin } from '../../api/plugins'
import { sanitizePluginText, stripReadOnlyConfigValues } from '../../api/pluginSecurity'
import { buildFrontendURL, parseFrontendURL } from '../../utils/frontendURL'
import { messageStore } from '../../stores/messages'
import { useDirtySnapshot, useUnsavedGuard } from '../../composables/useUnsavedGuard'
import { useOptionalSystemInfo } from '../../hooks/useSystemInfo'
import { useI18n } from '../../i18n'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseModal from '../base/BaseModal.vue'
import BaseTabs from '../base/BaseTabs.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import FieldError from '../base/FieldError.vue'
import NodePicker from '../pickers/NodePicker.vue'
import PluginDeclarativeUI from './PluginDeclarativeUI.vue'
import {
  bindServiceOptionsToDocument,
  documentHasEmptyServiceSelect,
  documentNeedsServiceOptions,
  fetchVisibleServices,
  filterAndNormalizeBindings,
  hasMissingRequiredService,
  packageExtensionPoints,
  packageRuntime,
  packageSupportedBindingKinds,
  packageSupportsAgentRPCBindings,
  runtimeDeclaresHostScope,
  serviceEntrySummary,
  serviceToBinding,
  PLUGIN_SERVICE_PICKER_KEY,
  documentServiceKind,
  mergeServiceRows
} from './pluginServiceSelection.js'

const { t } = useI18n()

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
  services: { type: Array, default: null },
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
const editingServiceID = ref(0)
const loadedServices = ref([])
const boundServiceIds = ref([])
const boundServicesTouched = ref(false)
const activeFace = ref('')
const activeSection = ref('config')
const publishHostTouched = ref(false)
const saveError = ref('')
const publishError = ref('')
const declarativeDirty = ref(false)
const declarativeWrapRef = ref(null)
const declarativeUIRef = ref(null)
const publishHostInputId = `plugin-publish-host-${useId()}`
const publishHostErrorId = `plugin-publish-host-error-${useId()}`
const editableTargets = ref([...new Set((props.instance?.targets || []).map((target) => String(target || '').trim()).filter(Boolean))])
const anyBusy = computed(() => busy.value || publishBusy.value || actionBusy.value)

const httpBackendDeclared = computed(() => {
  if (props.hasHTTPBackend) return true
  return packageDeclaresHTTPBackend(props.packageDetail)
})
const resolvedRuntime = computed(() => packageRuntime(props.packageDetail))
const runtimeKind = computed(() => String(
  resolvedRuntime.value?.kind
  || props.packageDetail?.runtime_kind
  || ''
).trim().toLowerCase())
const isProcessSandboxPlugin = computed(() => runtimeKind.value === 'rpc-service')
const systemInfoQuery = useOptionalSystemInfo()
const panelPlatform = computed(() => String(systemInfoQuery?.data?.value?.platform || '').trim())
const panelProcessSandboxUnavailable = computed(() => (
  systemInfoQuery?.data?.value?.process_plugin_sandbox_available === false
))
function isWindowsNodePlatform(platform) {
  return String(platform || '').trim().toLowerCase().startsWith('windows')
}
function isWindowsTargetItem(item) {
  const platform = String(item?.platform || '').trim()
  if (platform) return isWindowsNodePlatform(platform)
  const id = String(item?.id || '').trim()
  if (item?.is_local || (id && id === canonicalLocalTargetID.value)) {
    return panelProcessSandboxUnavailable.value || isWindowsNodePlatform(panelPlatform.value)
  }
  return false
}
const usesCanonicalLocalTarget = computed(() => props.targetEligibility?.agent_targets_allowed === false)
const usesAgentExecutionTargets = computed(() => props.targetEligibility?.agent_targets_allowed === true)
const canonicalLocalTargetID = computed(() => String(props.targetEligibility?.canonical_local_target_id || '').trim())
const hasLocalManagementFace = computed(() => props.faces.some((face) => face?.face_id === 'local-management'))
const hasAgentExecutionFace = computed(() => props.faces.some((face) => face?.face_id === 'agent-execution'))
const dualFaceRuntime = computed(() => hasLocalManagementFace.value && hasAgentExecutionFace.value)
const canEditExecutionTargets = computed(() => usesAgentExecutionTargets.value && !httpBackendDeclared.value)
const showingAgentExecutionFace = computed(() => !dualFaceRuntime.value || activeFace.value === 'agent-execution')
const declaresControlPlaneHostScope = computed(() => (
  runtimeDeclaresHostScope(resolvedRuntime.value, 'control-plane')
  || usesCanonicalLocalTarget.value
  || hasLocalManagementFace.value
))
// Execution targets are searched server-side (NodePicker); the canonical
// local target of a dual-face plugin is fixed and not offered here.
function executionTargetReason(item) {
  const id = String(item?.id || '').trim()
  if (dualFaceRuntime.value && id && id === canonicalLocalTargetID.value) return t('plugins.deploy.localFaceReason')
  if (isProcessSandboxPlugin.value && isWindowsTargetItem(item)) return t('plugins.deploy.windowsSandboxReason')
  return ''
}
const targetAuthorityBlocker = computed(() => {
  if (usesCanonicalLocalTarget.value && !canonicalLocalTargetID.value) return t('plugins.deploy.blockers.localTargetMissing')
  if (isProcessSandboxPlugin.value && panelProcessSandboxUnavailable.value && declaresControlPlaneHostScope.value) {
    return t('plugins.deploy.windowsLocalSandboxBlocker')
  }
  return ''
})
const instanceTargets = computed(() => {
  if (usesCanonicalLocalTarget.value) return canonicalLocalTargetID.value ? [canonicalLocalTargetID.value] : []
  return editableTargets.value
})
const instanceEntries = computed(() => (Array.isArray(props.publishedEntries) ? props.publishedEntries : []).filter((entry) => {
  if (!entry || typeof entry !== 'object') return false
  const serviceID = Number(entry.service_id ?? entry.rule_id)
  const agentID = String(entry.agent_id || '').trim()
  const frontendURL = String(entry.frontend_url || '').trim()
  if (!Number.isInteger(serviceID) || serviceID <= 0 || !frontendURL) return false
  const entryInstanceID = String(entry.instance_id || '').trim()
  if (entryInstanceID) return entryInstanceID === String(props.instance?.id || '').trim()
  if (!instanceTargets.value.length) return true
  return !agentID || instanceTargets.value.includes(agentID)
}))
const needsPublish = computed(() => httpBackendDeclared.value && !instanceEntries.value.length)
const showPublishForm = computed(() => httpBackendDeclared.value)
const hasConfigSection = computed(() => Boolean(props.instance))
const showSectionTabs = computed(() => httpBackendDeclared.value && hasConfigSection.value)
const sectionTabs = computed(() => [
  {
    id: 'config',
    label: t('plugins.instanceConfig.tabConfig'),
    dataTest: 'plugin-config-section-tab-config'
  },
  {
    id: 'publish',
    label: t('plugins.instanceConfig.tabPublish'),
    badge: needsPublish.value ? t('plugins.instanceConfig.tabPublishPending') : (instanceEntries.value.length ? instanceEntries.value.length : undefined),
    badgeTone: needsPublish.value ? 'warning' : 'neutral',
    dataTest: 'plugin-config-section-tab-publish'
  }
])
const isPublishSectionActive = computed(() => (
  httpBackendDeclared.value && (!showSectionTabs.value || activeSection.value === 'publish')
))
const modalTitle = computed(() => {
  if (isPublishSectionActive.value) return t('plugins.common.publish')
  return t('plugins.instanceConfig.titleEdit', { id: props.instance?.id || '' })
})
const modalSubtitle = computed(() => {
  if (isPublishSectionActive.value) {
    return t('plugins.instanceConfig.subtitlePublish')
  }
  return props.instance
    ? t('plugins.instanceConfig.subtitleMeta', { group: props.instance.resource_group_id, version: props.instance.config_version })
    : ''
})
const publishSubmitLabel = computed(() => {
  if (publishBusy.value) return editingServiceID.value > 0 ? t('plugins.instanceConfig.savingEntry') : t('plugins.common.publishing')
  return editingServiceID.value > 0 ? t('plugins.instanceConfig.saveEntry') : t('plugins.common.publish')
})
const publishBlocked = computed(() => {
  if (!httpBackendDeclared.value) return ''
  if (targetAuthorityBlocker.value) return targetAuthorityBlocker.value
  if (!instanceTargets.value.length) return t('plugins.instanceConfig.noPublishTargets')
  if (!String(publishTarget.value || '').trim()) return t('plugins.instanceConfig.choosePublishTarget')
  if (!buildFrontendURL(publishHost.value, publishHTTPS.value)) return t('plugins.deploy.blockers.enterEntryUrl')
  return ''
})
const publishHostError = computed(() => {
  if (!httpBackendDeclared.value) return ''
  if (publishHostTouched.value && !buildFrontendURL(publishHost.value, publishHTTPS.value)) {
    return t('plugins.deploy.blockers.enterValidEntryUrl')
  }
  return ''
})
const configSubmitLabel = computed(() => {
  const submitAction = (props.document?.actions || []).find((item) => item?.type === 'submit')
  return String(submitAction?.label || '').trim() || t('plugins.detail.saveConfig')
})
const hasNonSubmitDeclarativeActions = computed(() => (
  (props.document?.actions || []).some((item) => item?.type && item.type !== 'submit')
))
const footerPrimaryAction = computed(() => {
  if (dualFaceRuntime.value && !httpBackendDeclared.value && activeFace.value === 'agent-execution') {
    if (!props.canWrite) return null
    return {
      kind: 'agent-face',
      label: busy.value ? t('plugins.common.saving') : t('plugins.instanceConfig.saveAgentFace'),
      testId: 'plugin-save-agent-face',
      loading: busy.value,
      disabled: busy.value || actionBusy.value || !!targetAuthorityBlocker.value,
      reason: targetAuthorityBlocker.value,
      reasonTestId: 'plugin-config-disabled-reason'
    }
  }
  if (isPublishSectionActive.value) {
    if (!props.canPublish) return null
    return {
      kind: 'publish',
      label: publishSubmitLabel.value,
      testId: 'plugin-publish-submit',
      loading: publishBusy.value,
      disabled: publishBusy.value || !!publishBlocked.value,
      reason: publishBlocked.value,
      reasonTestId: 'plugin-publish-disabled-reason'
    }
  }
  if (!props.instance || !props.canWrite) return null
  return {
    kind: 'config',
    label: busy.value ? t('plugins.common.saving') : configSubmitLabel.value,
    testId: 'plugin-config-submit',
    loading: busy.value,
    disabled: busy.value || actionBusy.value || !!targetAuthorityBlocker.value,
    reason: targetAuthorityBlocker.value,
    reasonTestId: 'plugin-config-disabled-reason'
  }
})
const hasFooterConfigSubmit = computed(() => (
  Boolean(props.instance)
  && props.canWrite
  && (!dualFaceRuntime.value || activeFace.value === 'local-management')
))
const needsServiceOptions = computed(() => documentNeedsServiceOptions(props.document))
const supportedBindingKinds = computed(() => packageSupportedBindingKinds(props.packageDetail))
const packageEligibleForServiceBindings = computed(() => (
  !httpBackendDeclared.value
  && !usesCanonicalLocalTarget.value
  && packageSupportsAgentRPCBindings(props.packageDetail)
  && supportedBindingKinds.value.size > 0
  && !needsServiceOptions.value
))
const supportsPolicyServiceBindings = computed(() => (
  packageEligibleForServiceBindings.value
  && showingAgentExecutionFace.value
  && instanceTargets.value.length > 0
))
const rawServicesSource = computed(() => {
  if (Array.isArray(props.services)) return props.services
  if (Array.isArray(props.httpRules)) return props.httpRules
  return loadedServices.value
})
// Services picked through PluginServicePicker beyond the seeded page join
// the bound document's options, so the picked value passes option checks.
const pickedServices = ref([])
provide(PLUGIN_SERVICE_PICKER_KEY, {
  remember(service) {
    if (service && typeof service === 'object') pickedServices.value = mergeServiceRows(pickedServices.value, [service])
  }
})
const documentServicesSource = computed(() => mergeServiceRows(rawServicesSource.value, pickedServices.value))
const boundDocument = computed(() => bindServiceOptionsToDocument(props.document || {}, documentServicesSource.value, {
  config: props.config,
  emptyDescription: t('plugins.detail.noVisibleServices')
}))
const serviceOptionsBlocker = computed(() => {
  if (!needsServiceOptions.value) return ''
  if (!documentHasEmptyServiceSelect(boundDocument.value)) return ''
  return t('plugins.instanceConfig.noVisibleServices')
})
const bindableServices = computed(() => {
  if (!supportsPolicyServiceBindings.value) return []
  const targetSet = new Set(instanceTargets.value)
  if (targetSet.size === 0) return []
  const kinds = supportedBindingKinds.value
  return (Array.isArray(rawServicesSource.value) ? rawServicesSource.value : []).filter((service) => {
    const id = Number(service?.id ?? service?.service_id)
    if (!Number.isInteger(id) || id <= 0) return false
    const kind = String(service?.kind || 'web').trim().toLowerCase()
    if (kinds.size && !kinds.has(kind)) return false
    const agentID = String(service?.entry_agent_id || service?.agent_id || '').trim()
    return Boolean(agentID) && targetSet.has(agentID)
  })
})

const { isDirty: localDirty, markClean } = useDirtySnapshot(() => ({
  editableTargets: [...(editableTargets.value || [])].map((id) => String(id || '').trim()).filter(Boolean).sort(),
  publishHost: publishHost.value,
  publishHTTPS: publishHTTPS.value,
  publishTarget: publishTarget.value,
  editingServiceID: editingServiceID.value,
  boundServiceIds: [...(boundServiceIds.value || [])].map(Number).filter((id) => id > 0).sort((a, b) => a - b)
}))
const isDirty = computed(() => localDirty.value || declarativeDirty.value)
const {
  confirmOpen,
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

function resolveInitialSection() {
  if (!showSectionTabs.value) return 'config'
  if (props.intent === 'publish') return 'publish'
  if (!props.canWrite && props.canPublish) return 'publish'
  return 'config'
}

watch(() => props.modelValue, (open) => {
  if (!open) {
    loadedServices.value = []
    resetUnsavedGuard()
    return
  }
  activeFace.value = dualFaceRuntime.value && !httpBackendDeclared.value
    ? (props.initialFace === 'agent-execution' ? 'agent-execution' : 'local-management')
    : 'local-management'
  activeSection.value = resolveInitialSection()
  publishHostTouched.value = false
  saveError.value = ''
  publishError.value = ''
  declarativeDirty.value = false
  boundServicesTouched.value = false
  editableTargets.value = [...new Set((props.instance?.targets || [])
    .map((target) => String(target || '').trim())
    .filter((target) => target && (!dualFaceRuntime.value || target !== canonicalLocalTargetID.value)))]
  boundServiceIds.value = [...new Set(
    (Array.isArray(props.instance?.bindings) ? props.instance.bindings : [])
      .map((binding) => Number(binding?.consumer?.id))
      .filter((id) => Number.isInteger(id) && id > 0)
  )]
  resetPublishForm()
  resetUnsavedGuard()
  markClean()
  void loadVisibleServices()
}, { immediate: true })

watch(publishHost, (value) => {
  if (/^https:\/\//i.test(value)) publishHTTPS.value = true
  else if (/^http:\/\//i.test(value)) publishHTTPS.value = false
  if (publishError.value) publishError.value = ''
})

watch(editableTargets, () => {
  if (saveError.value) saveError.value = ''
}, { deep: true })

watch(activeFace, () => {
  if (saveError.value) saveError.value = ''
})

function agentLabel(agentID) {
  const id = String(agentID || '').trim()
  const agent = (props.agents || []).find((item) => item.id === id)
  return agent?.name || id
}

function entryServiceID(entry) {
  return Number(entry?.service_id ?? entry?.rule_id) || 0
}

function entryStatus(entry) {
  if (!entry?.enabled) return t('plugins.common.disabled')
  return entry.accessible ? t('plugins.common.accessible') : t('plugins.instanceConfig.publishNotAccessible')
}

function packageDeclaresHTTPBackend(pkg) {
  if (!pkg || typeof pkg !== 'object') return false
  const manifest = pkg.manifest && typeof pkg.manifest === 'object' ? pkg.manifest : pkg
  const providers = manifest.http_backend_providers || pkg.http_backend_providers
  return Array.isArray(providers) && providers.some((provider) => String(provider?.id || provider || '').trim())
}

async function loadVisibleServices() {
  loadedServices.value = []
  pickedServices.value = []
  if ((!needsServiceOptions.value && !packageEligibleForServiceBindings.value) || Array.isArray(props.services) || Array.isArray(props.httpRules)) return
  try {
    loadedServices.value = await fetchVisibleServices({ kind: needsServiceOptions.value ? documentServiceKind(props.document) : '' })
  } catch {
    loadedServices.value = []
  }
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
      || button.matches('[data-test="save-config"]')
      || button.closest('.base-select')
      || button.classList.contains('base-select__trigger')
      || button.classList.contains('declarative-section__toggle')
      || button.classList.contains('declarative-secret__toggle')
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
  if (typeof declarativeUIRef.value?.submit === 'function') {
    declarativeUIRef.value.submit()
    return
  }
  const submitBtn = declarativeWrapRef.value?.querySelector?.('.declarative-actions [data-test="declarative-submit"], .declarative-actions .btn--primary, [data-test="save-config"]')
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

function persistableConfigureBindings(instance, pkg, httpBackendHint, configureTargets = instanceTargets.value) {
  const activeTargets = [...new Set((configureTargets || []).map((id) => String(id || '').trim()).filter(Boolean))]
  const targetSet = new Set(activeTargets)
  if (!targetSet.size) return []

  const baseBindings = Array.isArray(instance?.bindings) ? instance.bindings : []
  if (supportsPolicyServiceBindings.value && boundServicesTouched.value) {
    const selectedIdSet = new Set(boundServiceIds.value.map(Number).filter((id) => Number.isInteger(id) && id > 0))
    const nextBindings = []
    const handled = new Set()
    for (const service of bindableServices.value) {
      const id = Number(service?.id ?? service?.service_id)
      if (!selectedIdSet.has(id)) continue
      const binding = serviceToBinding(service, activeTargets[0])
      if (binding && targetSet.has(binding.target_agent_id)) {
        nextBindings.push(binding)
        handled.add(id)
      }
    }
    for (const binding of baseBindings) {
      const id = Number(binding?.consumer?.id)
      if (Number.isInteger(id) && selectedIdSet.has(id) && !handled.has(id)) {
        nextBindings.push(binding)
      }
    }
    return filterAndNormalizeBindings(nextBindings, targetSet)
  }
  const points = packageExtensionPoints(pkg)
  const canOwnHTTPRule = points.includes('http.request') || points.includes('http.response')
  const dropProjectedHTTPRule = (httpBackendHint || packageDeclaresHTTPBackend(pkg)) && !canOwnHTTPRule
  const eligible = baseBindings.filter((binding) => {
    if (!binding?.consumer) return false
    const kind = String(binding.consumer.kind || '').trim().toLowerCase()
    if (kind === 'http_rule' && dropProjectedHTTPRule) return false
    if (kind === 'l4_rule' && points.length && !points.includes('l4.accept')) return false
    return true
  })
  return filterAndNormalizeBindings(eligible, targetSet)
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
  editingServiceID.value = entryServiceID(entry)
  publishTarget.value = String(entry?.agent_id || instanceTargets.value[0] || '').trim()
}

function startNewPublish() {
  publishHost.value = ''
  publishHTTPS.value = true
  editingServiceID.value = 0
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
  if (serviceOptionsBlocker.value && hasMissingRequiredService(props.document?.components, payload?.config)) {
    saveError.value = serviceOptionsBlocker.value
    messageStore.error(serviceOptionsBlocker.value)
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
      bindings: persistableConfigureBindings(instance, props.packageDetail, props.hasHTTPBackend, configureTargets),
      config: stripReadOnlyConfigValues(props.configSchema, payload.config),
      secret_replacements: payload.secret_replacements || {}
    })
    messageStore.success(t('plugins.instanceConfig.toast.configSaved'))
    declarativeDirty.value = false
    markClean()
    resetUnsavedGuard()
    emit('saved')
    emit('update:modelValue', false)
  } catch (cause) {
    const message = sanitizePluginText(cause?.message || t('plugins.instanceConfig.toast.configSaveFailed'))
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
    if (editingServiceID.value > 0) payload.service_id = editingServiceID.value
    await publishPlugin(props.pluginId, payload)
    messageStore.success(editingServiceID.value > 0 ? t('plugins.instanceConfig.toast.entrySaved') : t('plugins.instanceConfig.toast.entryPublished'))
    declarativeDirty.value = false
    markClean()
    resetUnsavedGuard()
    emit('saved')
    emit('update:modelValue', false)
  } catch (cause) {
    const fallback = editingServiceID.value > 0
      ? t('plugins.instanceConfig.toast.entrySaveFailed')
      : t('plugins.instanceConfig.toast.publishFailed')
    const message = sanitizePluginText(cause?.message || fallback)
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
    messageStore.success(t('plugins.instanceConfig.toast.dynamicActionDone', { label: action.label }))
    emit('refreshed')
  } catch (cause) {
    messageStore.error(sanitizePluginText(cause?.message || t('plugins.instanceConfig.toast.dynamicActionFailed', { label: action.label })))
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
    <section class="plugin-instance-config" :aria-label="isPublishSectionActive ? t('plugins.common.publish') : t('plugins.instanceConfig.ariaEditConfig')">
      <BaseTabs
        v-if="showSectionTabs"
        v-model="activeSection"
        :tabs="sectionTabs"
        :aria-label="t('plugins.instanceConfig.sectionTabsAria')"
        data-test="plugin-config-section-tabs"
      />
      <div v-if="dualFaceRuntime && !httpBackendDeclared" class="plugin-face-switch" role="tablist" :aria-label="t('plugins.deploy.faceSwitchAria')" data-test="plugin-config-face-switch">
        <button
          type="button"
          role="tab"
          data-test="plugin-config-face-local"
          :aria-selected="activeFace === 'local-management'"
          :class="{ 'plugin-face-switch__button--active': activeFace === 'local-management' }"
          :disabled="busy"
          @click="activeFace = 'local-management'"
        >{{ t('plugins.detail.localManagementFace') }}</button>
        <button
          type="button"
          role="tab"
          data-test="plugin-config-face-agent"
          :aria-selected="activeFace === 'agent-execution'"
          :class="{ 'plugin-face-switch__button--active': activeFace === 'agent-execution' }"
          :disabled="busy"
          @click="activeFace = 'agent-execution'"
        >{{ t('plugins.detail.agentExecutionFace') }}</button>
      </div>
      <p
        v-if="usesCanonicalLocalTarget"
        class="plugin-target-authority"
        data-test="plugin-config-local-target"
      >
        {{ t('plugins.instanceConfig.localTargetNotice', { id: canonicalLocalTargetID || t('plugins.deploy.unavailable') }) }}
      </p>
      <fieldset
        v-else-if="canEditExecutionTargets && showingAgentExecutionFace"
        class="plugin-execution-targets"
        data-test="plugin-config-agent-targets"
      >
        <legend>{{ t('plugins.instanceConfig.executionTargetsLegend') }}</legend>
        <p v-if="dualFaceRuntime" class="plugin-execution-targets__hint" data-test="plugin-config-dual-face-note">
          {{ t('plugins.deploy.dualFaceNote') }}
        </p>
        <p v-else class="plugin-execution-targets__hint">{{ t('plugins.instanceConfig.executionTargetsHint') }}</p>
        <BaseCallout
          v-if="isProcessSandboxPlugin"
          tone="info"
          compact
          data-test="plugin-config-windows-sandbox-notice"
        >
          {{ t('plugins.deploy.windowsSandboxNotice') }}
        </BaseCallout>
        <NodePicker
          v-model="editableTargets"
          kind="plugin_target"
          multiple
          :disabled="!canWrite || busy"
          :disabled-item="executionTargetReason"
          :aria-label="t('plugins.instanceConfig.executionTargetsLegend')"
          :placeholder="t('plugins.deploy.blockers.chooseMultiNode')"
          :search-placeholder="t('plugins.deploy.searchNodePlaceholder')"
          data-test="plugin-config-agent-picker"
          data-item-test="plugin-config-agent-target"
        />
      </fieldset>
      <fieldset
        v-if="supportsPolicyServiceBindings && bindableServices.length"
        class="plugin-execution-targets"
        data-test="plugin-config-bound-services"
      >
        <legend>{{ t('plugins.deploy.boundServicesLegend') }}</legend>
        <p class="plugin-execution-targets__hint">{{ t('plugins.deploy.boundServicesHint') }}</p>
        <div class="plugin-service-picker">
          <label
            v-for="service in bindableServices"
            :key="service.id"
            class="plugin-service-picker__item"
            :class="{ 'plugin-service-picker__item--selected': boundServiceIds.includes(Number(service.id)) }"
          >
            <input
              v-model="boundServiceIds"
              type="checkbox"
              :value="Number(service.id)"
              data-test="plugin-config-service"
              :disabled="!canWrite || busy"
              @change="boundServicesTouched = true"
            >
            <div class="plugin-service-picker__copy">
              <strong>{{ service.name || t('plugins.common.servicePrefix', { id: service.id }) }}</strong>
              <small v-if="serviceEntrySummary(service)">{{ serviceEntrySummary(service) }}</small>
            </div>
            <BaseBadge tone="neutral" size="sm">
              {{ service.kind === 'port' ? t('plugins.deploy.boundServicesKindPort') : t('plugins.deploy.boundServicesKindWeb') }}
            </BaseBadge>
          </label>
        </div>
      </fieldset>
      <FieldError v-if="targetAuthorityBlocker" block data-test="plugin-target-authority-error">{{ targetAuthorityBlocker }}</FieldError>
      <FieldError v-if="!isPublishSectionActive && saveError && saveError !== targetAuthorityBlocker" block data-test="plugin-config-save-error">{{ saveError }}</FieldError>

      <section
        v-if="httpBackendDeclared"
        v-show="!showSectionTabs || activeSection === 'publish'"
        :id="showSectionTabs ? 'tab-panel-publish' : undefined"
        :role="showSectionTabs ? 'tabpanel' : undefined"
        class="plugin-publish"
        :aria-label="t('plugins.instanceConfig.entryAria')"
        data-test="plugin-publish-section"
      >
        <p v-if="needsPublish" class="plugin-next-step" data-test="plugin-publish-needed">
          {{ t('plugins.instanceConfig.publishNeeded') }}
        </p>
        <p v-else-if="!canPublish" class="plugin-next-step">{{ t('plugins.instanceConfig.readonlyPublish') }}</p>

        <ul v-if="instanceEntries.length" class="plugin-published-entries" data-test="plugin-published-entries">
          <li v-for="entry in instanceEntries" :key="`${entry.agent_id}:${entryServiceID(entry)}`" class="plugin-published-entry" data-test="plugin-published-entry">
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
                {{ t('plugins.detail.editEntry') }}
              </BaseButton>
              <BaseButton
                v-if="canPublish"
                variant="danger-soft"
                size="sm"
                data-test="plugin-delete-entry"
                :disabled="publishBusy"
                @click="emit('delete-entry', entry)"
              >
                {{ t('plugins.detail.deleteEntry') }}
              </BaseButton>
            </div>
          </li>
        </ul>

        <div v-if="showPublishForm" class="plugin-publish__form">
          <fieldset v-if="instanceTargets.length > 1 && editingServiceID <= 0" class="plugin-publish__targets">
            <legend>{{ t('plugins.instanceConfig.publishTargetLegend') }}</legend>
            <label v-for="target in instanceTargets" :key="target" class="plugin-publish__target" :class="{ 'plugin-publish__target--selected': publishTarget === target }">
              <input v-model="publishTarget" type="radio" name="plugin-publish-target" :value="target" :disabled="!canPublish || publishBusy">
              <span>{{ agentLabel(target) }}</span>
            </label>
          </fieldset>
          <p v-else-if="publishTarget" class="plugin-publish__node">{{ t('plugins.common.nodePrefix', { name: agentLabel(publishTarget) }) }}</p>

          <label :for="publishHostInputId" class="plugin-publish__host">
            <span>{{ t('plugins.deploy.entryLegend') }}</span>
            <input
              :id="publishHostInputId"
              v-model="publishHost"
              type="text"
              autocomplete="off"
              :placeholder="t('plugins.deploy.hostPlaceholder')"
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
            <span>{{ t('plugins.deploy.useHttps') }}</span>
          </label>
          <FieldError v-if="publishError" block data-test="plugin-publish-error">{{ publishError }}</FieldError>

          <div v-if="canPublish && instanceEntries.length" class="plugin-publish__actions">
            <BaseButton
              variant="secondary"
              size="sm"
              data-test="plugin-publish-another"
              :disabled="publishBusy"
              @click="startNewPublish"
            >
              {{ t('plugins.detail.addEntry') }}
            </BaseButton>
          </div>
        </div>
      </section>

      <div
        v-if="instance && (!dualFaceRuntime || activeFace === 'local-management')"
        v-show="!showSectionTabs || activeSection === 'config'"
        :id="showSectionTabs ? 'tab-panel-config' : undefined"
        :role="showSectionTabs ? 'tabpanel' : undefined"
        class="plugin-config-section"
        data-test="plugin-config-section"
      >
        <p v-if="serviceOptionsBlocker" class="plugin-next-step" role="status" data-test="plugin-service-empty">{{ serviceOptionsBlocker }}</p>
        <div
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
            ref="declarativeUIRef"
            :document="boundDocument"
            :config="config"
            :secret-fields="secretFields"
            :saving="busy"
            :action-busy="actionBusy"
            :can-configure="canWrite"
            :can-act="canWrite"
            :hide-submit-action="hasFooterConfigSubmit"
            @submit="save"
            @dynamic="runDynamicAction"
          />
        </div>
      </div>
    </section>
    <template #footer>
      <div class="plugin-modal-footer">
        <span
          v-if="footerPrimaryAction?.disabled && footerPrimaryAction?.reason"
          class="plugin-modal-footer__reason"
          :data-test="footerPrimaryAction.reasonTestId || 'plugin-config-disabled-reason'"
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
            {{ t('plugins.common.cancel') }}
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
    :title="t('plugins.unsaved.title')"
    :message="t('plugins.unsaved.message')"
    :confirm-text="t('plugins.unsaved.confirm')"
    :cancel-text="t('plugins.unsaved.cancel')"
    tone="danger"
    data-test="plugin-unsaved-confirm"
    @confirm="confirmLeave"
    @cancel="cancelLeave"
  />
</template>

<style scoped>
.plugin-instance-config { display: grid; gap: var(--space-4); min-width: 0; }
.plugin-face-switch { display: grid; grid-template-columns: 1fr 1fr; gap: .3rem; padding: 3px; border: 1px solid var(--color-border-subtle); border-radius: var(--radius-lg); background: var(--color-bg-subtle); }
.plugin-face-switch button { min-height: 2.25rem; border: 1px solid transparent; border-radius: var(--radius-md); background: transparent; color: var(--color-text-secondary); font: inherit; font-weight: var(--font-medium); cursor: pointer; }
.plugin-face-switch__button--active { background: var(--color-segment-active-bg, var(--color-bg-surface)) !important; color: var(--color-text-primary) !important; border-color: var(--color-segment-active-border, var(--color-border-default)) !important; font-weight: var(--font-semibold); box-shadow: none; }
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
.plugin-service-picker {
  display: grid;
  max-height: 11.5rem;
  overflow: auto;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
}
.plugin-service-picker__item {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
  cursor: pointer;
}
.plugin-service-picker__item:last-child { border-bottom: 0; }
.plugin-service-picker__item:hover { background: var(--color-bg-hover); }
.plugin-service-picker__item--selected { background: color-mix(in srgb, var(--color-primary) 8%, transparent); }
.plugin-service-picker__item input { flex-shrink: 0; accent-color: var(--color-primary); }
.plugin-service-picker__copy { display: grid; gap: 0.1rem; min-width: 0; flex: 1; }
.plugin-service-picker__copy strong { color: var(--color-text-primary); font-size: var(--text-sm); font-weight: var(--font-medium); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.plugin-service-picker__copy small { color: var(--color-text-tertiary); font-family: var(--font-mono); font-size: var(--text-xs); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.plugin-config-section { display: grid; gap: var(--space-4); min-width: 0; }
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
