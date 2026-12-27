<script setup>
import { computed, onBeforeUnmount, provide, reactive, ref, useId, watch } from 'vue'
import { configurePlugin, enablePlugin, publishPlugin, waitForPluginOperation } from '../../api/plugins'
import { sanitizePluginText, stripReadOnlyConfigValues } from '../../api/pluginSecurity'
import { pickDefaultResourceGroupID, resourceGroupDisplayName } from '../../context/useAccessControl'
import { useDirtySnapshot, useUnsavedGuard } from '../../composables/useUnsavedGuard'
import { useOptionalSystemInfo } from '../../hooks/useSystemInfo'
import { useI18n } from '../../i18n'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseModal from '../base/BaseModal.vue'
import BaseSelect from '../base/BaseSelect.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import FieldError from '../base/FieldError.vue'
import NodePicker from '../pickers/NodePicker.vue'
import { lookupPluginNodes, probePluginNodes } from './pluginNodeTargets.js'
import PluginDeclarativeUI from './PluginDeclarativeUI.vue'
import {
  bindServiceOptionsToDocument,
  documentHasEmptyServiceSelect,
  documentNeedsServiceOptions,
  fetchVisibleServices,
  filterAndNormalizeBindings,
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
import { getAgentStatus } from '../../utils/agentHelpers'
import { buildFrontendURL, parseFrontendURL } from '../../utils/frontendURL'
import { messageStore } from '../../stores/messages'

const { t } = useI18n()

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  pluginId: { type: String, required: true },
  instances: { type: Array, default: () => [] },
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
  services: { type: Array, default: null },
  httpRules: { type: Array, default: null }
})
const emit = defineEmits(['update:modelValue', 'deployed'])

const busy = ref(false)
const servicesLoading = ref(false)
const loadedServices = ref([])
const activeFace = ref('')
const deployment = reactive({ resourceGroupID: '', targets: [], host: '', https: true, boundServiceIds: [] })
const boundServicesTouched = ref(false)
const hostTouched = ref(false)
const targetsTouched = ref(false)
const submitAttempted = ref(false)
const submitError = ref('')
const declarativeDirty = ref(false)
const declarativeWrapRef = ref(null)
const declarativeUIRef = ref(null)
// Fleet facts from small /agents/options requests (see pluginNodeTargets).
const nodeProbe = ref({ total: null, items: [] })
const lockedAgentRow = ref(null)
const resourceGroupSelectId = `deployment-resource-group-${useId()}`
const hostInputId = `deployment-host-${useId()}`
const hostErrorId = `deployment-host-error-${useId()}`

const resourceGroupOptions = computed(() => {
  if (!props.resourceGroups.length) {
    return [{ value: '', label: t('plugins.deploy.noResourceGroups'), disabled: true }]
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
const canonicalLocalTargetID = computed(() => String(props.targetEligibility?.canonical_local_target_id || '').trim())
const hasLocalManagementFace = computed(() => props.faces.some((face) => face?.face_id === 'local-management'))
const hasAgentExecutionFace = computed(() => props.faces.some((face) => face?.face_id === 'agent-execution'))
const dualFaceRuntime = computed(() => hasLocalManagementFace.value && hasAgentExecutionFace.value)
const showingAgentExecutionFace = computed(() => !dualFaceRuntime.value || activeFace.value === 'agent-execution')
const declaresControlPlaneHostScope = computed(() => (
  runtimeDeclaresHostScope(resolvedRuntime.value, 'control-plane')
  || usesCanonicalLocalTarget.value
  || hasLocalManagementFace.value
))
const deploymentTargetLegend = computed(() => {
  if (usesCanonicalLocalTarget.value) return t('plugins.deploy.legendLocal')
  if (dualFaceRuntime.value) return t('plugins.deploy.legendAgentFace')
  return t('plugins.deploy.legendNodes')
})
const localTargetAuthorityBlocker = computed(() => usesCanonicalLocalTarget.value && !canonicalLocalTargetID.value
  ? t('plugins.deploy.blockers.localTargetMissing')
  : '')
const publishedServiceID = computed(() => {
  const id = Number(props.publishedEntry?.service_id ?? props.publishedEntry?.rule_id)
  return Number.isInteger(id) && id > 0 ? id : 0
})
const mode = computed(() => {
  if (props.intent === 'deploy' || props.intent === 'publish' || props.intent === 'update') return props.intent
  if (publishedServiceID.value) return 'update'
  if (props.instance?.id && hasHTTPBackend.value) return 'publish'
  return 'deploy'
})
// Publish offers only the nodes the instance is installed on.
const installedTargets = computed(() => {
  const ids = new Set()
  if (mode.value !== 'publish') return ids
  for (const target of props.instance?.targets || []) {
    const id = String(target || '').trim()
    if (id) ids.add(id)
  }
  for (const binding of props.instance?.bindings || []) {
    const id = String(binding?.target_agent_id || '').trim()
    if (id) ids.add(id)
  }
  const publishedAgentID = String(props.publishedEntry?.agent_id || '').trim()
  if (publishedAgentID) ids.add(publishedAgentID)
  return ids
})
// No selectable node: the fleet is known empty, or publish has no installed node.
const noSelectableNodes = computed(() => (
  mode.value === 'publish' ? installedTargets.value.size === 0 : nodeProbe.value.total === 0
))
function targetUnavailableReason(item) {
  const id = String(item?.id || '').trim()
  if (dualFaceRuntime.value && id && id === canonicalLocalTargetID.value) return t('plugins.deploy.localFaceReason')
  if (mode.value === 'publish' && !installedTargets.value.has(id)) return t('plugins.deploy.notInstalledReason')
  if (isProcessSandboxPlugin.value && isWindowsTargetItem(item)) return t('plugins.deploy.windowsSandboxReason')
  return ''
}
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
const selectedAgent = computed(() => {
  const id = selectedTargets.value[0]
  if (!id) return null
  return lockedAgentRow.value?.id === id ? lockedAgentRow.value : { id, name: id }
})
const submitLabel = computed(() => {
  if (busy.value) return hasHTTPBackend.value ? t('plugins.common.publishing') : t('plugins.common.deploying')
  if (dualFaceRuntime.value) return showingAgentExecutionFace.value ? t('plugins.deploy.submitDualAgent') : t('plugins.deploy.submitDualLocal')
  return hasHTTPBackend.value ? t('plugins.common.publish') : t('plugins.common.deploy')
})
const modalTitle = computed(() => {
  if (mode.value === 'update') return t('plugins.deploy.modalTitleUpdate')
  if (mode.value === 'publish') return t('plugins.deploy.modalTitlePublish')
  return dualFaceRuntime.value
    ? t('plugins.deploy.modalTitleDualFace')
    : (hasHTTPBackend.value ? t('plugins.deploy.modalTitleDeployPublish') : t('plugins.deploy.modalTitleDeployInstance'))
})
const modalSubtitle = computed(() => {
  if (mode.value === 'update') return t('plugins.deploy.modalSubtitleUpdate')
  if (mode.value === 'publish') return t('plugins.deploy.modalSubtitlePublish')
  if (usesCanonicalLocalTarget.value) return t('plugins.deploy.modalSubtitleLocalOnly')
  if (dualFaceRuntime.value) {
    return showingAgentExecutionFace.value
      ? t('plugins.deploy.modalSubtitleDualAgent')
      : t('plugins.deploy.modalSubtitleDualLocal')
  }
  if (hasHTTPBackend.value) return t('plugins.deploy.modalSubtitleHttp')
  return t('plugins.deploy.modalSubtitleDefault')
})
const showConfig = computed(() => mode.value === 'deploy' && !props.formEmpty)
const lockedScope = computed(() => mode.value === 'update')
const needsServiceOptions = computed(() => documentNeedsServiceOptions(props.document))
const supportedBindingKinds = computed(() => packageSupportedBindingKinds(props.packageDetail))
const packageEligibleForServiceBindings = computed(() => (
  mode.value === 'deploy'
  && !hasHTTPBackend.value
  && !usesCanonicalLocalTarget.value
  && packageSupportsAgentRPCBindings(props.packageDetail)
  && supportedBindingKinds.value.size > 0
  && !needsServiceOptions.value
))
const supportsPolicyServiceBindings = computed(() => (
  packageEligibleForServiceBindings.value
  && showingAgentExecutionFace.value
  && selectedTargets.value.length > 0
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
const submitDocument = computed(() => bindServiceOptionsToDocument({
  ...(props.document || {}),
  title: props.document?.title || t('plugins.detail.pluginConfigTitle'),
  actions: [{ type: 'submit', id: 'deploy', label: submitLabel.value }]
}, documentServicesSource.value, {
  config: props.instance?.config || null,
  emptyDescription: t('plugins.detail.noVisibleServices')
}))
const bindableServices = computed(() => {
  if (!supportsPolicyServiceBindings.value) return []
  const targetSet = new Set(selectedTargets.value)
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
const showBoundServicesPicker = computed(() => (
  supportsPolicyServiceBindings.value
  && (servicesLoading.value || bindableServices.value.length > 0)
))

const persistentBlocker = computed(() => {
  if (!props.resourceGroups.length) return t('plugins.deploy.blockers.noResourceGroups')
  if (localTargetAuthorityBlocker.value) return localTargetAuthorityBlocker.value
  if (isProcessSandboxPlugin.value && panelProcessSandboxUnavailable.value && declaresControlPlaneHostScope.value) {
    return t('plugins.deploy.windowsLocalSandboxBlocker')
  }
  if (showingAgentExecutionFace.value && !usesCanonicalLocalTarget.value && noSelectableNodes.value) return t('plugins.deploy.blockers.noAgents')
  if (needsServiceOptions.value && !servicesLoading.value && documentHasEmptyServiceSelect(submitDocument.value)) {
    return t('plugins.deploy.blockers.noServices')
  }
  return ''
})
const submitBlocker = computed(() => {
  if (persistentBlocker.value) return persistentBlocker.value
  if (showingAgentExecutionFace.value && !selectedTargets.value.length) {
    return singleAgent.value ? t('plugins.deploy.blockers.chooseSingleNode') : t('plugins.deploy.blockers.chooseMultiNode')
  }
  if (hasHTTPBackend.value && !buildFrontendURL(deployment.host, deployment.https)) return t('plugins.deploy.blockers.enterEntryUrl')
  return ''
})
const submitDisabled = computed(() => busy.value || (needsServiceOptions.value && servicesLoading.value) || !!submitBlocker.value || !props.canSubmit)
const disabledReason = computed(() => {
  if (busy.value) return ''
  if (!props.canSubmit) return t('plugins.deploy.readonlyHint')
  if (needsServiceOptions.value && servicesLoading.value) return t('plugins.deploy.blockers.loadingServices')
  return submitBlocker.value
})
const resourceGroupError = computed(() => {
  if (!props.resourceGroups.length) return t('plugins.deploy.blockers.noResourceGroups')
  if (submitAttempted.value && !props.resourceGroups.some((group) => group.id === String(deployment.resourceGroupID || '').trim())) {
    return t('plugins.deploy.blockers.chooseResourceGroup')
  }
  return ''
})
const targetsError = computed(() => {
  if (localTargetAuthorityBlocker.value) return localTargetAuthorityBlocker.value
  if (!showingAgentExecutionFace.value || usesCanonicalLocalTarget.value) return ''
  if (noSelectableNodes.value) return t('plugins.deploy.blockers.noAgents')
  if ((targetsTouched.value || submitAttempted.value) && !selectedTargets.value.length) {
    return singleAgent.value ? t('plugins.deploy.blockers.chooseSingleNode') : t('plugins.deploy.blockers.chooseMultiNode')
  }
  return ''
})
const hostError = computed(() => {
  if (!hasHTTPBackend.value) return ''
  if ((hostTouched.value || submitAttempted.value) && !buildFrontendURL(deployment.host, deployment.https)) {
    return t('plugins.deploy.blockers.enterValidEntryUrl')
  }
  return ''
})
const { isDirty: formDirty, markClean } = useDirtySnapshot(() => ({
  resourceGroupID: deployment.resourceGroupID,
  targets: [...(deployment.targets || [])].map((id) => String(id || '').trim()).filter(Boolean).sort(),
  host: deployment.host,
  https: deployment.https,
  activeFace: activeFace.value,
  boundServiceIds: [...(deployment.boundServiceIds || [])].map(Number).filter((id) => id > 0).sort((a, b) => a - b)
}))
const isDirty = computed(() => formDirty.value || declarativeDirty.value)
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

watch(() => props.modelValue, (open) => {
  if (!open) {
    resetUnsavedGuard()
    return
  }
  resetForm()
  void loadVisibleServices()
  void loadNodeFacts()
})

let nodeFactsRequest = 0
async function loadNodeFacts() {
  const request = ++nodeFactsRequest
  const pinned = lockedScope.value ? selectedTargets.value[0] : ''
  const [probe, rows] = await Promise.all([
    usesCanonicalLocalTarget.value || mode.value === 'publish'
      ? Promise.resolve({ total: null, items: [] })
      : probePluginNodes({ excludeId: dualFaceRuntime.value ? canonicalLocalTargetID.value : '' }),
    pinned ? lookupPluginNodes([pinned]) : Promise.resolve([])
  ])
  if (request !== nodeFactsRequest) return
  nodeProbe.value = probe
  lockedAgentRow.value = rows[0] || null
  // Exactly one node: preselect it for a fresh deployment.
  if (!props.instance && !lockedScope.value && !usesCanonicalLocalTarget.value
    && probe.total === 1 && probe.items[0]?.id && !(deployment.targets || []).length) {
    deployment.targets = [String(probe.items[0].id)]
    markClean()
  }
}

watch(() => deployment.host, (value) => {
  if (/^https:\/\//i.test(value)) deployment.https = true
  else if (/^http:\/\//i.test(value)) deployment.https = false
  if (submitError.value) submitError.value = ''
})

watch(() => [deployment.resourceGroupID, deployment.targets, activeFace.value, deployment.boundServiceIds], () => {
  if (submitError.value) submitError.value = ''
}, { deep: true })

async function loadVisibleServices() {
  loadedServices.value = []
  pickedServices.value = []
  if ((!needsServiceOptions.value && !packageEligibleForServiceBindings.value) || Array.isArray(props.services) || Array.isArray(props.httpRules)) return
  servicesLoading.value = true
  try {
    loadedServices.value = await fetchVisibleServices({ kind: needsServiceOptions.value ? documentServiceKind(props.document) : '' })
  } catch {
    loadedServices.value = []
  } finally {
    servicesLoading.value = false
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

function setDeploymentTargets(value) {
  deployment.targets = Array.isArray(value) ? [...value] : (value ? [String(value)] : [])
  targetsTouched.value = true
}

function resetForm() {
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
  } else if (mode.value === 'update' && pinned) {
    deployment.targets = [pinned]
  } else if (instance) {
    const localID = canonicalLocalTargetID.value
    const targets = pending && Array.isArray(instance.pending_targets) ? instance.pending_targets : instance.targets
    deployment.targets = [...new Set((targets || [])
      .map((id) => String(id || '').trim())
      .filter((id) => id && id !== localID))]
  } else {
    deployment.targets = []
  }
  deployment.host = published.href || published.host || ''
  deployment.https = published.host ? published.https : true
  deployment.boundServiceIds = [...new Set(
    (Array.isArray(instance?.bindings) ? instance.bindings : [])
      .map((binding) => Number(binding?.consumer?.id))
      .filter((id) => Number.isInteger(id) && id > 0)
  )]
  boundServicesTouched.value = false
  hostTouched.value = false
  targetsTouched.value = false
  submitAttempted.value = false
  submitError.value = ''
  declarativeDirty.value = false
  resetUnsavedGuard()
  markClean()
}

function resolveSubmitBindings(targets = selectedTargets.value) {
  const activeTargets = [...new Set((targets || []).map((id) => String(id || '').trim()).filter(Boolean))]
  const targetSet = new Set(activeTargets)
  if (!targetSet.size) return []

  const existingBindings = Array.isArray(props.instance?.bindings) ? props.instance.bindings : []
  if (!supportsPolicyServiceBindings.value || (!boundServicesTouched.value && !bindableServices.value.length)) {
    return filterAndNormalizeBindings(existingBindings, targetSet)
  }

  const selectedIdSet = new Set(deployment.boundServiceIds.map(Number).filter((id) => Number.isInteger(id) && id > 0))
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
  for (const existing of existingBindings) {
    const id = Number(existing?.consumer?.id)
    if (Number.isInteger(id) && selectedIdSet.has(id) && !handled.has(id)) {
      nextBindings.push(existing)
    }
  }
  return filterAndNormalizeBindings(nextBindings, targetSet)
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
      || button.classList.contains('declarative-secret__toggle')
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
  if (typeof declarativeUIRef.value?.submit === 'function') {
    declarativeUIRef.value.submit()
    return
  }
  const hiddenSubmit = declarativeWrapRef.value?.querySelector?.('.declarative-actions [data-test="declarative-submit"], .declarative-actions .btn--primary')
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

async function deploy(payload) {
  if (busy.value || (needsServiceOptions.value && servicesLoading.value) || !props.canSubmit) return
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
    submitError.value = t('plugins.deploy.blockers.missingInstance')
    messageStore.error(submitError.value)
    return
  }
  if (!props.resourceGroups.some((group) => group.id === resourceGroupID)) {
    submitError.value = props.resourceGroups.length
      ? t('plugins.deploy.blockers.chooseResourceGroup')
      : t('plugins.deploy.blockers.noResourceGroups')
    messageStore.error(submitError.value)
    return
  }
  if (showingAgentExecutionFace.value && !targets.length) {
    submitError.value = singleAgent.value ? t('plugins.deploy.blockers.chooseSingleNode') : t('plugins.deploy.blockers.chooseMultiNode')
    messageStore.error(submitError.value)
    return
  }
  if (hasHTTPBackend.value && targets.length !== 1) {
    submitError.value = t('plugins.deploy.blockers.singleNodeOnly')
    messageStore.error(submitError.value)
    return
  }
  if (hasHTTPBackend.value && !frontendURL) {
    submitError.value = t('plugins.deploy.blockers.enterEntryUrl')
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
        if (mode.value === 'update' && publishedServiceID.value) next.service_id = publishedServiceID.value
        published = await publishPlugin(props.pluginId, next)
      }
      messageStore.success(
        mode.value === 'update'
          ? t('plugins.deploy.toast.entryUpdated')
          : mode.value === 'publish'
            ? t('plugins.deploy.toast.entryPublished')
            : t('plugins.deploy.toast.deployedAndPublished')
      )
      declarativeDirty.value = false
      markClean()
      resetUnsavedGuard()
      emit('deployed', published?.instance?.id || published?.id || instanceID)
      emit('update:modelValue', false)
      return
    }
    const created = await configurePlugin(props.pluginId, {
      ...request,
      bindings: resolveSubmitBindings(targets)
    })
    if (props.desiredLifecycle !== 'enabled' && props.currentLifecycle !== 'active') {
      const operationID = String(created?.pending_operation_id || '').trim()
      if (operationID) await waitForPluginOperation(props.pluginId, operationID)
      configured = true
      await enablePlugin(props.pluginId)
    }
    configured = true
    messageStore.success(t('plugins.deploy.toast.deployed'))
    declarativeDirty.value = false
    markClean()
    resetUnsavedGuard()
    emit('deployed', created?.id || instanceID)
    emit('update:modelValue', false)
  } catch (cause) {
    const fallback = hasHTTPBackend.value ? t('plugins.deploy.toast.publishFailed') : t('plugins.deploy.toast.deployFailed')
    const message = sanitizePluginText(cause?.message || fallback)
    const display = configured ? t('plugins.deploy.toast.enableAfterConfigFailed', { message }) : message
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
      <div v-if="dualFaceRuntime" class="plugin-face-switch" role="tablist" :aria-label="t('plugins.deploy.faceSwitchAria')" data-test="plugin-deployment-face-switch">
        <button
          type="button"
          role="tab"
          data-test="plugin-deployment-face-local"
          :aria-selected="activeFace === 'local-management'"
          :class="{ 'plugin-face-switch__button--active': activeFace === 'local-management' }"
          :disabled="busy"
          @click="activeFace = 'local-management'"
        >{{ t('plugins.detail.localManagementFace') }}</button>
        <button
          type="button"
          role="tab"
          data-test="plugin-deployment-face-agent"
          :aria-selected="activeFace === 'agent-execution'"
          :class="{ 'plugin-face-switch__button--active': activeFace === 'agent-execution' }"
          :disabled="busy"
          @click="activeFace = 'agent-execution'"
        >{{ t('plugins.detail.agentExecutionFace') }}</button>
      </div>
      <div class="plugin-deployment__metadata">
        <div class="plugin-deployment__field">
          <label :for="resourceGroupSelectId">{{ t('plugins.deploy.resourceGroup') }}</label>
          <BaseSelect
            :id="resourceGroupSelectId"
            v-model="deployment.resourceGroupID"
            :options="resourceGroupOptions"
            :disabled="!resourceGroups.length || !canSubmit || lockedScope || busy"
            :invalid="Boolean(resourceGroupError)"
            :aria-label="t('plugins.deploy.resourceGroup')"
            data-test="deployment-resource-group"
          />
          <FieldError v-if="resourceGroupError" data-test="deployment-resource-group-error">{{ resourceGroupError }}</FieldError>
        </div>
      </div>
      <div v-if="dualFaceRuntime && !showingAgentExecutionFace" class="plugin-deployment__local-target" data-test="plugin-deployment-management-only">
        <span class="plugin-deployment__local-target-dot" aria-hidden="true" />
        <span><strong>{{ t('plugins.detail.localManagementFace') }}</strong><small>{{ t('plugins.deploy.managementOnlyNote') }}</small></span>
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
            <strong>{{ t('plugins.detail.localManagementFace') }}</strong>
            <small>{{ t('plugins.deploy.localTargetNote', { id: canonicalLocalTargetID || t('plugins.deploy.unavailable') }) }}</small>
          </span>
        </div>
        <p v-if="dualFaceRuntime" class="plugin-deployment__agent-hint" data-test="plugin-deployment-dual-face-note">
          {{ t('plugins.deploy.dualFaceNote') }}
        </p>
        <p v-else-if="!usesCanonicalLocalTarget" class="plugin-deployment__agent-hint">{{ singleAgent ? t('plugins.deploy.singleNodeHint') : t('plugins.deploy.multiNodeHint') }}</p>
        <BaseCallout
          v-if="isProcessSandboxPlugin && !usesCanonicalLocalTarget"
          tone="info"
          compact
          data-test="plugin-windows-sandbox-notice"
        >
          {{ t('plugins.deploy.windowsSandboxNotice') }}
        </BaseCallout>
        <div v-if="!usesCanonicalLocalTarget && lockedScope && selectedAgent" class="plugin-deployment__picker">
          <div class="plugin-deployment__locked-agent">
            <span
              class="plugin-deployment__agent-dot"
              :class="`plugin-deployment__agent-dot--${getAgentStatus(selectedAgent)}`"
              aria-hidden="true"
            />
            <span class="plugin-deployment__agent-copy">
              <strong>{{ selectedAgent.name || selectedAgent.id }}</strong>
              <small>{{ t('plugins.deploy.lockedAgentHint') }}</small>
            </span>
          </div>
        </div>
        <div v-else-if="!usesCanonicalLocalTarget" class="plugin-deployment__agent">
          <NodePicker
            :model-value="singleAgent ? (deployment.targets[0] || '') : deployment.targets"
            kind="plugin_target"
            :multiple="!singleAgent"
            :disabled="!canSubmit || lockedScope || busy || noSelectableNodes"
            :disabled-item="targetUnavailableReason"
            :clearable="!singleAgent"
            :aria-label="t('plugins.deploy.selectNodeAria')"
            :placeholder="singleAgent ? t('plugins.deploy.blockers.chooseSingleNode') : t('plugins.deploy.blockers.chooseMultiNode')"
            :search-placeholder="t('plugins.deploy.searchNodePlaceholder')"
            data-test="deployment-targets"
            data-item-test="deployment-agent"
            @update:model-value="setDeploymentTargets"
          />
        </div>
        <FieldError v-if="targetsError" data-test="deployment-targets-error">{{ targetsError }}</FieldError>
      </fieldset>
      <fieldset v-if="showBoundServicesPicker" class="plugin-deployment__services" data-test="deployment-bound-services">
        <legend>{{ t('plugins.deploy.boundServicesLegend') }}</legend>
        <p class="plugin-deployment__agent-hint">{{ t('plugins.deploy.boundServicesHint') }}</p>
        <p v-if="servicesLoading" class="plugin-deployment__empty">{{ t('plugins.deploy.boundServicesLoading') }}</p>
        <div v-else-if="bindableServices.length" class="plugin-service-picker">
          <label
            v-for="service in bindableServices"
            :key="service.id"
            class="plugin-service-picker__item"
            :class="{ 'plugin-service-picker__item--selected': deployment.boundServiceIds.includes(Number(service.id)) }"
          >
            <input
              v-model="deployment.boundServiceIds"
              type="checkbox"
              :value="Number(service.id)"
              data-test="deployment-service"
              :disabled="!canSubmit || busy"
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
        <p v-else class="plugin-deployment__empty">{{ t('plugins.deploy.boundServicesEmpty') }}</p>
      </fieldset>
      <fieldset v-if="hasHTTPBackend" class="plugin-deployment__entry">
        <legend>{{ t('plugins.deploy.entryLegend') }}</legend>
        <div class="plugin-deployment__entry-fields">
          <label :for="hostInputId">
            <span>{{ t('plugins.deploy.hostLabel') }}</span>
            <input
              :id="hostInputId"
              v-model="deployment.host"
              type="text"
              data-test="deployment-domain"
              autocomplete="off"
              spellcheck="false"
              :placeholder="t('plugins.deploy.hostPlaceholder')"
              :aria-invalid="hostError ? 'true' : undefined"
              :aria-describedby="hostError ? hostErrorId : undefined"
              :disabled="!canSubmit || busy"
              @blur="hostTouched = true"
            >
          </label>
          <label class="plugin-deployment__https">
            <input v-model="deployment.https" type="checkbox" data-test="deployment-https" :disabled="!canSubmit || busy">
            <span>{{ t('plugins.deploy.useHttps') }}</span>
          </label>
        </div>
        <FieldError v-if="hostError" :id="hostErrorId" data-test="deployment-host-error">{{ hostError }}</FieldError>
        <p class="plugin-deployment__empty">{{ t('plugins.deploy.entryHint') }}</p>
      </fieldset>
      <FieldError v-if="submitError" block data-test="plugin-deploy-submit-error">{{ submitError }}</FieldError>
      <p v-if="!canSubmit" class="plugin-deployment__readonly">{{ t('plugins.deploy.readonlyHint') }}</p>
      <p v-else-if="persistentBlocker && !resourceGroupError && !targetsError" class="plugin-deployment__empty">{{ persistentBlocker }}</p>
      <div v-if="formEmpty && mode === 'deploy'" class="plugin-deployment__empty-config">
        <p class="plugin-config-empty">{{ t('plugins.deploy.noConfigNeeded', { action: hasHTTPBackend ? t('plugins.common.publish') : t('plugins.common.deploy') }) }}</p>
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
          ref="declarativeUIRef"
          :document="submitDocument"
          :config="instance?.config || {}"
          :secret-fields="[]"
          :saving="submitDisabled"
          :can-configure="true"
          :can-act="false"
          :hide-submit-action="true"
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
            {{ t('plugins.common.cancel') }}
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
.plugin-deployment { display: grid; gap: var(--space-5); min-width: 0; }
.plugin-face-switch { display: grid; grid-template-columns: 1fr 1fr; gap: .3rem; padding: 3px; border: 1px solid var(--color-border-subtle); border-radius: var(--radius-lg); background: var(--color-bg-subtle); }
.plugin-face-switch button { min-height: 2.25rem; border: 1px solid transparent; border-radius: var(--radius-md); background: transparent; color: var(--color-text-secondary); font: inherit; font-weight: var(--font-medium); cursor: pointer; }
.plugin-face-switch__button--active { background: var(--color-segment-active-bg, var(--color-bg-surface)) !important; color: var(--color-text-primary) !important; border-color: var(--color-segment-active-border, var(--color-border-default)) !important; font-weight: var(--font-semibold); box-shadow: none; }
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
.plugin-deployment__agents, .plugin-deployment__entry, .plugin-deployment__services { display: grid; gap: var(--space-2); min-width: 0; margin: 0; padding: 0; border: 0; }
.plugin-deployment__agents legend, .plugin-deployment__entry legend, .plugin-deployment__services legend { margin-bottom: var(--space-1); color: var(--color-text-primary); font-weight: 600; font-size: var(--text-sm); }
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
.plugin-deployment__agent { min-width: 0; }
.plugin-deployment__picker {
  min-width: 0; overflow: hidden;
  border: 1px solid var(--color-border-default); border-radius: var(--radius-md);
  background: var(--color-bg-surface);
}
.plugin-deployment__locked-agent {
  display: flex; align-items: center; gap: .55rem; margin: 0; min-height: 2.25rem;
  padding: 0 .7rem; background: transparent; cursor: default;
}
.plugin-deployment__agent-dot { width: 7px; height: 7px; border-radius: 50%; flex-shrink: 0; background: var(--color-text-muted); }
.plugin-deployment__agent-dot--online { background: var(--color-success); }
.plugin-deployment__agent-dot--offline { background: var(--color-text-muted); }
.plugin-deployment__agent-dot--failed { background: var(--color-danger); }
.plugin-deployment__agent-dot--pending { background: var(--color-warning); }
.plugin-deployment__agent-copy {
  min-width: 0; flex: 1; display: flex; align-items: center; justify-content: space-between; gap: .75rem;
}
.plugin-deployment__locked-agent strong, .plugin-deployment__locked-agent small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.plugin-deployment__locked-agent strong { font-size: .8125rem; font-weight: 600; }
.plugin-deployment__locked-agent small, .plugin-deployment__empty, .plugin-deployment__readonly { color: var(--color-text-muted); }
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
