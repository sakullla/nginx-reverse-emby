<template>
  <div class="svc-editor" data-testid="service-settings-editor">
    <div v-if="mode === 'edit'" class="svc-editor__header">
      <div class="svc-editor__heading">
        <h3 class="svc-editor__title">{{ t('serviceFields.editor.title') }}</h3>
        <p class="svc-editor__subtitle">{{ t('serviceFields.editor.subtitle') }}</p>
      </div>
    </div>

    <BaseCallout v-if="submitError" tone="danger" live data-testid="editor-submit-error">
      {{ submitError }}
    </BaseCallout>

    <div v-if="mode === 'edit'" class="svc-editor__identity" data-testid="editor-basic-identity">
      <div class="svc-editor__identity-head">
        <h4 class="svc-editor__identity-title">{{ t('serviceFields.editor.basicTitle') }}</h4>
        <p class="svc-editor__identity-desc">{{ t('serviceFields.editor.basicDesc') }}</p>
      </div>

      <div class="svc-editor__identity-grid">
        <BaseField
          :label="t('serviceFields.editor.nameLabel')"
          :error="mergedErrors.name"
          optional
        >
          <BaseInput
            v-model="activeDraft.name"
            :placeholder="t('serviceFields.editor.namePlaceholder')"
            data-testid="editor-service-name-input"
          />
        </BaseField>

        <BaseField
          :label="t('serviceFields.editor.entryNodeLabel')"
          :error="mergedErrors.entry_agent_id"
          required
        >
          <BaseSelect
            v-if="hasAgentsList"
            v-model="activeDraft.entry_agent_id"
            :options="entryAgentOptions"
            :aria-label="t('serviceFields.editor.entryNodeLabel')"
            :invalid="Boolean(mergedErrors.entry_agent_id)"
            name="editor-entry-agent"
            data-testid="editor-entry-agent-select"
          />
          <BaseInput
            v-else
            v-model="activeDraft.entry_agent_id"
            mono
            :invalid="Boolean(mergedErrors.entry_agent_id)"
            data-testid="editor-entry-agent-input"
          />
        </BaseField>

        <BaseField
          :label="t('serviceFields.editor.serviceNodeLabel')"
          :error="mergedErrors.service_agent_id"
          optional
        >
          <BaseSelect
            v-if="hasAgentsList"
            v-model="activeDraft.service_agent_id"
            :options="serviceAgentOptions"
            :aria-label="t('serviceFields.editor.serviceNodeLabel')"
            :invalid="Boolean(mergedErrors.service_agent_id)"
            name="editor-service-agent"
            data-testid="editor-service-agent-select"
          />
          <BaseInput
            v-else
            v-model="activeDraft.service_agent_id"
            mono
            :placeholder="t('serviceFields.editor.serviceNodeSameAsEntry')"
            :invalid="Boolean(mergedErrors.service_agent_id)"
            data-testid="editor-service-agent-input"
          />
        </BaseField>
      </div>
    </div>

    <div class="svc-editor__sections">
      <!-- WEB SERVICE ADVANCED GROUPS -->
      <template v-if="activeDraft.kind === 'web'">
        <WorkbenchSection
          section-id="access-security"
          data-test="editor-section-access-security"
          :model-value="Boolean(openSections['access-security'])"
          :title="t('serviceFields.editor.sections.accessSecurity.title')"
          :summary="sectionSummary('accessSecurity', t('serviceFields.editor.sections.accessSecurity.desc'))"
          :configured="customizations.accessSecurity > 0"
          :configured-text="configuredLabel(customizations.accessSecurity)"
          :has-error="sectionHasError('access-security')"
          :default-open="false"
          @update:model-value="(val) => { openSections['access-security'] = val }"
        >
          <ServiceBasicAuthField :draft="activeDraft" :errors="mergedErrors" />
          <div class="svc-divider" />
          <ServiceSecurityHeadersField :draft="activeDraft" :errors="mergedErrors" />
          <div class="svc-divider" />
          <ServiceUpstreamField
            :draft="activeDraft"
            :errors="mergedErrors"
            :show-proxy-behavior="false"
            :show-trusted-proxies="true"
            :show-tls-and-timeouts="false"
          />
          <div class="svc-divider" />
          <ServicePolicyLoggingField
            :draft="activeDraft"
            :errors="mergedErrors"
            :show-policy="true"
            :show-access-log="false"
            :show-tags="false"
            :show-legacy-unmapped="false"
          />
        </WorkbenchSection>

        <WorkbenchSection
          section-id="headers-cors"
          data-test="editor-section-headers-cors"
          :model-value="Boolean(openSections['headers-cors'])"
          :title="t('serviceFields.editor.sections.headersCors.title')"
          :summary="sectionSummary('headersCors', t('serviceFields.editor.sections.headersCors.desc'))"
          :configured="customizations.headersCors > 0"
          :configured-text="configuredLabel(customizations.headersCors)"
          :has-error="sectionHasError('headers-cors')"
          :default-open="false"
          @update:model-value="(val) => { openSections['headers-cors'] = val }"
        >
          <ServiceHeadersField :draft="activeDraft" :errors="mergedErrors" />
          <div class="svc-divider" />
          <ServiceCorsField :draft="activeDraft" :errors="mergedErrors" />
        </WorkbenchSection>

        <WorkbenchSection
          section-id="protocol-perf"
          data-test="editor-section-protocol-perf"
          :model-value="Boolean(openSections['protocol-perf'])"
          :title="t('serviceFields.editor.sections.protocolPerf.title')"
          :summary="sectionSummary('protocolPerf', t('serviceFields.editor.sections.protocolPerf.desc'))"
          :configured="customizations.protocolPerf > 0"
          :configured-text="configuredLabel(customizations.protocolPerf)"
          :has-error="sectionHasError('protocol-perf')"
          :default-open="false"
          @update:model-value="(val) => { openSections['protocol-perf'] = val }"
        >
          <ServiceWebEntryField
            :draft="activeDraft"
            :errors="mergedErrors"
            :show-frontend-url="mode === 'edit'"
            :show-https-options="true"
          />
          <div class="svc-divider" />
          <ServiceUpstreamField
            :draft="activeDraft"
            :errors="mergedErrors"
            :show-proxy-behavior="true"
            :show-trusted-proxies="false"
            :show-tls-and-timeouts="false"
          />
        </WorkbenchSection>

        <WorkbenchSection
          section-id="upstream-timeouts"
          data-test="editor-section-upstream-timeouts"
          :model-value="Boolean(openSections['upstream-timeouts'])"
          :title="t('serviceFields.editor.sections.upstreamTimeouts.title')"
          :summary="sectionSummary('upstreamTimeouts', t('serviceFields.editor.sections.upstreamTimeouts.desc'))"
          :configured="customizations.upstreamTimeouts > 0"
          :configured-text="configuredLabel(customizations.upstreamTimeouts)"
          :has-error="sectionHasError('upstream-timeouts')"
          :default-open="false"
          @update:model-value="(val) => { openSections['upstream-timeouts'] = val }"
        >
          <ServiceBackendsField
            :draft="activeDraft"
            :errors="mergedErrors"
            :allow-multiple="true"
            :show-mode-switch="true"
            :show-load-balancing="true"
          />
          <div class="svc-divider" />
          <ServiceUpstreamField
            :draft="activeDraft"
            :errors="mergedErrors"
            :show-proxy-behavior="false"
            :show-trusted-proxies="false"
            :show-tls-and-timeouts="true"
          />
        </WorkbenchSection>
      </template>

      <!-- PORT SERVICE ADVANCED GROUPS -->
      <template v-else>
        <WorkbenchSection
          v-if="mode === 'edit'"
          section-id="port-entry-mode"
          data-test="editor-section-port-entry-mode"
          :model-value="Boolean(openSections['port-entry-mode'])"
          :title="t('serviceFields.editor.sections.portEntryMode.title')"
          :summary="sectionSummary('portEntryMode', t('serviceFields.editor.sections.portEntryMode.desc'))"
          :configured="customizations.portEntryMode > 0"
          :configured-text="configuredLabel(customizations.portEntryMode)"
          :has-error="sectionHasError('port-entry-mode')"
          :default-open="false"
          @update:model-value="(val) => { openSections['port-entry-mode'] = val }"
        >
          <ServicePortEntryField
            :draft="activeDraft"
            :errors="mergedErrors"
            :is-edit="mode === 'edit'"
          />
        </WorkbenchSection>

        <WorkbenchSection
          v-if="activeDraft.listen_mode !== 'proxy'"
          section-id="port-backends"
          data-test="editor-section-port-backends"
          :model-value="Boolean(openSections['port-backends'])"
          :title="t('serviceFields.editor.sections.portBackends.title')"
          :summary="sectionSummary('portBackends', t('serviceFields.editor.sections.portBackends.desc'))"
          :configured="customizations.portBackends > 0"
          :configured-text="configuredLabel(customizations.portBackends)"
          :has-error="sectionHasError('port-backends')"
          :default-open="false"
          @update:model-value="(val) => { openSections['port-backends'] = val }"
        >
          <ServiceBackendsField
            :draft="activeDraft"
            :errors="mergedErrors"
            :allow-multiple="true"
            :show-load-balancing="true"
          />
        </WorkbenchSection>

        <WorkbenchSection
          section-id="proxy-protocol"
          data-test="editor-section-proxy-protocol"
          :model-value="Boolean(openSections['proxy-protocol'])"
          :title="t('serviceFields.editor.sections.proxyProtocol.title')"
          :summary="sectionSummary('proxyProtocol', t('serviceFields.editor.sections.proxyProtocol.desc'))"
          :configured="customizations.proxyProtocol > 0"
          :configured-text="configuredLabel(customizations.proxyProtocol)"
          :has-error="sectionHasError('proxy-protocol')"
          :default-open="false"
          @update:model-value="(val) => { openSections['proxy-protocol'] = val }"
        >
          <ServiceProxyProtocolField :draft="activeDraft" :errors="mergedErrors" />
        </WorkbenchSection>
      </template>

      <!-- SHARED GROUPS (BOTH WEB & PORT) -->
      <WorkbenchSection
        section-id="routing-relay"
        data-test="editor-section-routing-relay"
        :model-value="Boolean(openSections['routing-relay'])"
        :title="t('serviceFields.editor.sections.routingRelay.title')"
        :summary="sectionSummary('routingRelay', t('serviceFields.editor.sections.routingRelay.desc'))"
        :configured="customizations.routingRelay > 0"
        :configured-text="configuredLabel(customizations.routingRelay)"
        :has-error="sectionHasError('routing-relay')"
        :default-open="false"
        @update:model-value="(val) => { openSections['routing-relay'] = val }"
      >
        <ServiceRoutingField
          :draft="activeDraft"
          :errors="mergedErrors"
          :relay-listeners="relayListeners"
          :egress-profiles="egressProfiles"
          :show-advanced-options="true"
        />
      </WorkbenchSection>

      <WorkbenchSection
        section-id="logging-meta"
        data-test="editor-section-logging-meta"
        :model-value="Boolean(openSections['logging-meta'])"
        :title="t('serviceFields.editor.sections.loggingMeta.title')"
        :summary="sectionSummary('loggingMeta', t('serviceFields.editor.sections.loggingMeta.desc'))"
        :configured="customizations.loggingMeta > 0"
        :configured-text="configuredLabel(customizations.loggingMeta)"
        :has-error="sectionHasError('logging-meta')"
        :default-open="false"
        @update:model-value="(val) => { openSections['logging-meta'] = val }"
      >
        <ServicePolicyLoggingField
          :draft="activeDraft"
          :errors="mergedErrors"
          :show-policy="activeDraft.kind === 'port'"
          :show-access-log="true"
          :show-tags="true"
          :show-legacy-unmapped="true"
        />
      </WorkbenchSection>
    </div>

    <div v-if="mode === 'edit'" class="svc-editor__footer" data-testid="editor-footer">
      <span
        class="svc-editor__status"
        :class="{ 'svc-editor__status--error': hasLocalValidationErrors }"
        data-testid="editor-footer-status"
      >
        <template v-if="hasLocalValidationErrors">
          {{ t('serviceFields.editor.validationBlocked') }}
        </template>
        <template v-else>
          {{ diff.hasChanges ? t('serviceFields.common.customizedCount', { count: diff.changes.length }) : t('serviceFields.common.noChanges') }}
        </template>
      </span>
      <div class="svc-editor__actions">
        <BaseButton
          variant="secondary"
          :disabled="(!diff.hasChanges && !hasLocalValidationErrors) || loading"
          data-testid="editor-reset-btn"
          @click="resetDraft"
        >
          {{ t('serviceFields.common.reset') }}
        </BaseButton>
        <BaseButton
          variant="primary"
          :disabled="!diff.hasChanges || hasLocalValidationErrors || loading"
          :loading="loading"
          data-testid="editor-review-diff-btn"
          @click="openDiffModal"
        >
          {{ t('serviceFields.common.reviewDiff') }}
        </BaseButton>
      </div>
    </div>

    <ServiceDiffModal
      v-if="mode === 'edit'"
      v-model="diffOpen"
      :diff="diff"
      :cutover-mode="activeDraft.cutover_mode"
      :loading="loading"
      @update:cutover-mode="(val) => { activeDraft.cutover_mode = val }"
      @confirm="confirmSave"
    />
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { BaseButton, BaseCallout, BaseField, BaseInput, BaseSelect, WorkbenchSection } from '../../base'
import {
  ServiceBackendsField,
  ServiceBasicAuthField,
  ServiceCorsField,
  ServiceHeadersField,
  ServicePolicyLoggingField,
  ServicePortEntryField,
  ServiceProxyProtocolField,
  ServiceRoutingField,
  ServiceSecurityHeadersField,
  ServiceUpstreamField,
  ServiceWebEntryField,
  computeEditorCustomizations,
  createEmptyDraft,
  draftFromServiceView,
  draftToServiceInput,
  hasInvalidPolicyOverlay
} from '../fields'
import ServiceDiffModal from './ServiceDiffModal.vue'
import { computeServiceDiff } from './serviceDiff'
import { useI18n } from '../../../i18n'

const props = defineProps({
  /** "edit" renders standalone save/diff flow for ServiceDetailPage; "embedded" edits an external wizard draft. */
  mode: {
    type: String,
    default: 'edit',
    validator: (value) => ['edit', 'embedded'].includes(value)
  },
  /** Existing ServiceView (used when mode === 'edit'). */
  service: { type: Object, default: null },
  /** External reactive draft (used when mode === 'embedded'). */
  draft: { type: Object, default: null },
  /** Optional list of agents for entry/service node pickers in edit mode. */
  agents: { type: Array, default: () => [] },
  relayListeners: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] },
  errors: { type: Object, default: () => ({}) },
  loading: { type: Boolean, default: false },
  submitError: { type: String, default: '' }
})

const emit = defineEmits(['save', 'reset'])

const { t } = useI18n()

const internalDraft = reactive(createEmptyDraft(props.service?.kind || 'web'))
const diffOpen = ref(false)
const openSections = reactive({})

function syncFromService(view) {
  if (!view) return
  const next = draftFromServiceView(view)
  Object.keys(internalDraft).forEach((key) => {
    delete internalDraft[key]
  })
  Object.assign(internalDraft, next)
}

watch(
  () => props.service,
  (next) => {
    if (props.mode === 'edit' && next) {
      syncFromService(next)
    }
  },
  { immediate: true }
)

const activeDraft = computed(() => (props.mode === 'embedded' && props.draft ? props.draft : internalDraft))

const hasAgentsList = computed(() => Array.isArray(props.agents) && props.agents.length > 0)

function formatAgentLabel(agent) {
  const parts = [agent.name || agent.id]
  if (agent.config_blocked === 'needs_upgrade') parts.push(t('serviceFields.editor.nodeNeedsUpgrade'))
  else if (agent.status && agent.status !== 'online') parts.push(t('serviceFields.editor.nodeOffline'))
  else if (agent.status === 'online') parts.push(t('serviceFields.editor.nodeOnline'))
  return parts.length > 1 ? `${parts[0]} (${parts.slice(1).join(', ')})` : parts[0]
}

const entryAgentOptions = computed(() => {
  const list = (props.agents || []).map((agent) => ({
    value: agent.id,
    label: formatAgentLabel(agent)
  }))
  const current = String(activeDraft.value.entry_agent_id || '').trim()
  if (current && !list.some((item) => item.value === current)) {
    list.unshift({ value: current, label: current })
  }
  return list
})

const serviceAgentOptions = computed(() => {
  const list = [
    { value: '', label: t('serviceFields.editor.serviceNodeSameAsEntry') },
    ...(props.agents || []).map((agent) => ({
      value: agent.id,
      label: formatAgentLabel(agent)
    }))
  ]
  const current = String(activeDraft.value.service_agent_id || '').trim()
  if (current && !list.some((item) => item.value === current)) {
    list.push({ value: current, label: current })
  }
  return list
})

const originalInput = computed(() => (
  props.service ? draftToServiceInput(draftFromServiceView(props.service)) : null
))

const candidateInput = computed(() => (
  draftToServiceInput(activeDraft.value, { includeCutover: false })
))

const diff = computed(() => {
  if (props.mode !== 'edit' || !originalInput.value) {
    return { changes: [], hasChanges: false, hasEntryChange: false, hasNodeMove: false, isMetaOnly: false }
  }
  return computeServiceDiff(originalInput.value, candidateInput.value)
})

const customizations = computed(() => computeEditorCustomizations(activeDraft.value))

const localValidationErrors = computed(() => {
  const errs = {}
  if (hasInvalidPolicyOverlay(activeDraft.value)) {
    errs.policy_ref = t('serviceFields.policyLogging.policyOverlayInvalid')
  }
  return errs
})

const hasLocalValidationErrors = computed(() => Object.keys(localValidationErrors.value).length > 0)

const mergedErrors = computed(() => ({
  ...localValidationErrors.value,
  ...(props.errors || {})
}))

const sectionErrorKeys = computed(() => ({
  'access-security': ['options.basic_auth', 'options.security_headers', 'options.trusted_proxy_ranges', 'policy_ref'],
  'headers-cors': ['options.custom_headers', 'options.response_headers', 'options.cors'],
  'protocol-perf': ['entry.frontend_url', 'entry.redirect_http_to_https', 'entry.redirect_http_status', 'entry.http3_enabled', 'options.user_agent', 'options.proxy_redirect', 'options.pass_proxy_headers', 'options.rillight_acceleration'],
  'upstream-timeouts': ['backends', 'options.upstream_tls', 'options.timeouts'],
  'port-entry-mode': ['entry.protocol', 'entry.listen_host', 'entry.listen_port', 'entry.listen_port_end', 'entry.listen_mode', 'entry.sni_hosts', 'entry.proxy_entry_auth'],
  'port-backends': ['backends'],
  'proxy-protocol': ['options.tuning'],
  'routing-relay': ['routing.path_mode', 'routing.relay_layers', 'routing.relay_listen_port', 'routing.relay_public_host', 'routing.relay_obfs', 'egress_profile_id'],
  'logging-meta': activeDraft.value.kind === 'port' ? ['policy_ref'] : []
}))

function hasAnyError(keys) {
  return keys.some((key) => Boolean(mergedErrors.value[key]) || Object.keys(mergedErrors.value).some((k) => Boolean(mergedErrors.value[k]) && (k.startsWith(`${key}[`) || k.startsWith(`${key}.`))))
}

function sectionHasError(sectionId) {
  return hasAnyError(sectionErrorKeys.value[sectionId] || [])
}

watch(
  mergedErrors,
  () => {
    for (const [sectionId, keys] of Object.entries(sectionErrorKeys.value)) {
      if (hasAnyError(keys)) {
        openSections[sectionId] = true
      }
    }
  },
  { immediate: true, deep: true }
)

function configuredLabel(count) {
  if (!count) return ''
  return count === 1
    ? t('serviceFields.common.customized')
    : t('serviceFields.common.customizedCount', { count })
}

function sectionSummary(sectionKey, fallbackDesc) {
  const count = customizations.value[sectionKey] || 0
  if (count > 0) {
    return `${t('serviceFields.common.customizedCount', { count })} · ${fallbackDesc}`
  }
  return fallbackDesc
}

function resetDraft() {
  if (props.service) syncFromService(props.service)
  emit('reset')
}

function openDiffModal() {
  if (!diff.value.hasChanges || hasLocalValidationErrors.value) return
  diffOpen.value = true
}

function confirmSave() {
  if (hasLocalValidationErrors.value) return
  const input = draftToServiceInput(activeDraft.value, { includeCutover: diff.value.hasNodeMove })
  const payload = {
    input,
    diff: diff.value,
    isMetaOnly: diff.value.isMetaOnly,
    patch: diff.value.isMetaOnly ? { name: input.name, tags: input.tags } : null
  }
  diffOpen.value = false
  emit('save', payload)
}

defineExpose({
  draft: activeDraft,
  diff,
  customizations,
  hasLocalValidationErrors,
  getInput: () => draftToServiceInput(activeDraft.value, { includeCutover: diff.value.hasNodeMove }),
  resetDraft
})
</script>

<style scoped>
.svc-editor {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  overflow-anchor: none;
}

.svc-editor__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}

.svc-editor__heading {
  display: grid;
  gap: var(--space-1);
}

.svc-editor__title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-editor__subtitle {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-editor__identity {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  min-width: 0;
}

.svc-editor__identity-head {
  display: grid;
  gap: 2px;
}

.svc-editor__identity-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-editor__identity-desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-editor__identity-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

.svc-editor__sections {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
  overflow-anchor: none;
}

.svc-divider {
  height: 1px;
  background: var(--color-border-subtle);
}

.svc-editor__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.svc-editor__status {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-editor__status--error {
  color: var(--color-danger);
  font-weight: var(--font-medium);
}

.svc-editor__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

@media (max-width: 760px) {
  .svc-editor__identity-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
